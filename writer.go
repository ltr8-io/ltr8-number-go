package number

import (
	"errors"
	"fmt"
	"strings"
)

// A Rounding is the rule by which a [DecimalWriter] rounds a value at a tie.
type Rounding uint8

const (
	RoundHalfEven         Rounding = iota // To the even digit: 0.125 to 2 places is 0.12.
	RoundHalfAwayFromZero                 // Away from zero: 0.125 to 2 places is 0.13.
)

// DecimalWriterOptions says how a [DecimalWriter] writes a decimal. Its zero value writes every
// digit of the number, and no trailing zero after the point.
type DecimalWriterOptions struct {
	// MaxFractionDigits is the most places after the point, from 0 to 1,024, to which a value is
	// rounded; where it is nil no value is rounded.
	MaxFractionDigits *int64
	// MinFractionDigits is the least places after the point, written with zeros, from 0 to
	// MaxFractionDigits, or to 1,024 where that is nil.
	MinFractionDigits *int64
	// Rounding is the rule at a tie: half even unless it is set.
	Rounding Rounding
	// MaxIntegerDigits is the most digits before the point, once rounded, from 1 to 1,024. A value
	// of more is refused for [ConstraintMaxIntegerDigits].
	MaxIntegerDigits *int64
}

// A DecimalWriter writes an exact decimal as plain text to a number of places, with no exponent:
// an optional '-', the integer digits with no leading zero, "0" where there are none, and a point
// and the fraction where there is a place to write. It writes the number and not its scale: 150 ×
// 10^-2 is "1.5". A zero has no sign, nor does a value that rounds to one. The text is RFC 8259's
// number, and reads back to the value once rounded. A writer never changes, and may be used by many
// goroutines at once. Its zero value panics wherever it is used: [NewDecimalWriter] makes one.
type DecimalWriter struct {
	_           [0]func() // A writer is compared by its identity.
	made        bool
	maxFraction int64 // -1 where none is set.
	minFraction int64
	rounding    Rounding
	maxInteger  int64 // 0 where none is set.
}

// NewDecimalWriter makes a writer, and refuses options outside their ranges.
func NewDecimalWriter(options DecimalWriterOptions) (*DecimalWriter, error) {
	w := &DecimalWriter{made: true, maxFraction: -1, rounding: options.Rounding}
	if o := options.MaxFractionDigits; o != nil {
		if *o < 0 || *o > 1024 {
			return nil, fmt.Errorf("number: MaxFractionDigits is %d, not from 0 to 1024", *o)
		}
		w.maxFraction = *o
	}
	if o := options.MinFractionDigits; o != nil {
		ceiling := int64(1024)
		if w.maxFraction >= 0 {
			ceiling = w.maxFraction
		}
		if *o < 0 || *o > ceiling {
			return nil, fmt.Errorf("number: MinFractionDigits is %d, not from 0 to %d", *o, ceiling)
		}
		w.minFraction = *o
	}
	if o := options.MaxIntegerDigits; o != nil {
		if *o < 1 || *o > 1024 {
			return nil, fmt.Errorf("number: MaxIntegerDigits is %d, not from 1 to 1024", *o)
		}
		w.maxInteger = *o
	}
	if options.Rounding > RoundHalfAwayFromZero {
		return nil, errors.New("number: the Rounding is none of the two")
	}
	return w, nil
}

func (w *DecimalWriter) check() {
	if w == nil || !w.made {
		panic("number: the zero DecimalWriter writes nothing; NewDecimalWriter makes one")
	}
}

// MaxFractionDigits answers the option of that name, and false where it is not set.
func (w *DecimalWriter) MaxFractionDigits() (int64, bool) {
	w.check()
	return w.maxFraction, w.maxFraction >= 0
}

// MinFractionDigits answers the option of that name.
func (w *DecimalWriter) MinFractionDigits() int64 { w.check(); return w.minFraction }

// Rounding answers the option of that name.
func (w *DecimalWriter) Rounding() Rounding { w.check(); return w.rounding }

// MaxIntegerDigits answers the option of that name, and false where it is not set.
func (w *DecimalWriter) MaxIntegerDigits() (int64, bool) {
	w.check()
	return w.maxInteger, w.maxInteger != 0
}

// A value rounded: its digits, of which the last places are after the point.
type rounded struct {
	digits   string // With no zero before them; "" of a zero.
	places   int64
	negative bool
	carry    bool // Whether a 1 opens the digits, which rounding carried into.
}

func (w *DecimalWriter) round(d Decimal) rounded {
	if d.digits == "" {
		return rounded{}
	}
	if d.exponent >= 0 || w.maxFraction < 0 || -d.exponent <= w.maxFraction {
		return rounded{digits: d.digits, places: max(-d.exponent, 0), negative: d.negative}
	}
	drop := -d.exponent - w.maxFraction // Digits past the last place kept, above zero.
	n := int64(len(d.digits))
	var kept string
	var first byte = '0'
	rest := false
	switch {
	case drop < n:
		kept = d.digits[:n-drop]
		first = d.digits[n-drop]
		rest = strings.Trim(d.digits[n-drop+1:], "0") != ""
	case drop == n:
		first = d.digits[0]
		rest = strings.Trim(d.digits[1:], "0") != ""
	}
	up := false
	switch {
	case first > '5', first == '5' && rest:
		up = true
	case first == '5':
		up = w.rounding == RoundHalfAwayFromZero ||
			kept != "" && (kept[len(kept)-1]-'0')%2 == 1
	}
	r := rounded{digits: kept, places: w.maxFraction, negative: d.negative}
	if up {
		r.digits, r.carry = increment(kept)
	}
	r.digits = strings.TrimLeft(r.digits, "0")
	if r.digits == "" {
		r.negative = false
	}
	return r
}

// The digits one above, and whether a digit was carried out of the first.
func increment(digits string) (string, bool) {
	b := []byte(digits)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != '9' {
			b[i]++
			return string(b), false
		}
		b[i] = '0'
	}
	return "1" + string(b), true
}

// The digits before the point of a value rounded.
func (r rounded) integerDigits() int64 { return max(int64(len(r.digits))-r.places, 0) }

// judge refuses a value of more integer digits, once rounded, than MaxIntegerDigits. It counts them
// from the exponent where that is positive, before any is written.
func (w *DecimalWriter) judge(d Decimal) (rounded, fault) {
	w.check()
	if w.maxInteger != 0 && d.digits != "" && d.exponent >= 0 {
		if int64(len(d.digits))+d.exponent > w.maxInteger {
			return rounded{}, fault{kind: constraintKind, constraint: ConstraintMaxIntegerDigits,
				bound: w.maxInteger}
		}
	}
	r := w.round(d)
	if w.maxInteger != 0 && r.digits != "" && r.integerDigits()+max(d.exponent, 0) > w.maxInteger {
		return rounded{}, fault{kind: constraintKind, constraint: ConstraintMaxIntegerDigits,
			bound: w.maxInteger}
	}
	return r, fault{}
}

// Append writes a decimal, and refuses one of more integer digits, once rounded, than
// MaxIntegerDigits, as a [*ConstraintError] whose Bound is the figure. A refused write answers dst
// as it is.
func (w *DecimalWriter) Append(dst []byte, value Decimal) ([]byte, error) {
	r, flt := w.judge(value)
	if flt.kind != noFault {
		return dst, flt.err()
	}
	if r.negative {
		dst = append(dst, '-')
	}
	tens := max(value.exponent, 0)
	if r.digits == "" {
		tens = 0
	}
	if whole := r.integerDigits(); whole > 0 {
		dst = append(dst, r.digits[:whole]...)
		for range tens {
			dst = append(dst, '0')
		}
	} else {
		dst = append(dst, '0')
	}
	// The fraction: the places of the digits, zeros before them, and no trailing zero past the
	// least.
	fraction := r.places
	written := strings.TrimRight(r.digits[r.integerDigits():], "0")
	leading := fraction - int64(len(r.digits[r.integerDigits():]))
	places := leading + int64(len(written))
	if written == "" {
		places = 0
	}
	if places < w.minFraction {
		places = w.minFraction
	}
	if places == 0 {
		return dst, nil
	}
	dst = append(dst, '.')
	for i := int64(0); i < places; i++ {
		switch at := i - leading; {
		case at < 0 || at >= int64(len(written)):
			dst = append(dst, '0')
		default:
			dst = append(dst, written[at])
		}
	}
	return dst, nil
}

// Writable reports whether [DecimalWriter.Append] writes a value. It makes no error.
func (w *DecimalWriter) Writable(value Decimal) bool {
	_, flt := w.judge(value)
	return flt.kind == noFault
}
