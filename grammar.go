package number

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"ltr8.io/unicode-units"
)

const (
	// DefaultMaxLength is the MaxLength of a grammar or a format that sets none.
	DefaultMaxLength = 128
	// MaxLengthLimit is the greatest MaxLength a grammar or a format may set. A longer text is read
	// under no option.
	MaxLengthLimit = 1024
	// MaxDigitsLimit is the greatest bound on a run of digits that a grammar or a format may set.
	MaxDigitsLimit = 1024
)

// GrammarOptions says what a [Grammar] admits. Its zero value is RFC 8259's number, JSON's.
type GrammarOptions struct {
	AllowPlusSign      bool // "+1"
	AllowLeadingPoint  bool // ".5"
	AllowSeparators    bool // "1_000", a '_' between two digits
	AllowRadixPrefixes bool // "0xFF", "0o17" and "0b101"
	AllowSpecialValues bool // ".nan", ".inf" and ".infinity", and the last two signed
	AllowLeadingZeros  bool // "007", and "1/007"; "00x1F" is no based integer
	RefuseExponent     bool // no "1e5": a number ends before an exponent's letter

	// MaxLength is the greatest length of a text, in code points. It is also the most digits that a
	// text with an exponent may have when it is written out without it, where it is read to a
	// [math/big.Int]. A [Decimal] is held to the exponent of its leading digit instead
	// ([LimitExponent]). It is at most [MaxLengthLimit]. A 0 is not set, and means
	// [DefaultMaxLength].
	MaxLength int

	// MinLength is the least length of a text, in code points.
	MinLength int

	// MaxIntegerDigits is the most digits of a number with no point and no exponent, and of the
	// integer part of one with either where MaxDecimalIntegerDigits is not set.
	// MaxDecimalIntegerDigits is the most digits before the point or the exponent of a number with
	// one, and MaxFractionDigits the most after its point. Each counts the digits as written,
	// leading and trailing zeros among them, and no separator. None holds a based integer, a
	// special value, a fraction or a complex number. Each is from 1 to [MaxDigitsLimit], and a 0 is
	// one not set.
	MaxIntegerDigits        int
	MaxDecimalIntegerDigits int
	MaxFractionDigits       int
}

// A Grammar reads the text of a number to its form. Its zero value reads RFC 8259's number, JSON's,
// of at most [DefaultMaxLength] code points. A Grammar never changes, and may be used by many
// goroutines at once.
//
// Every read but [Grammar.Scan] refuses a text whose length the grammar does not admit, with a
// [*ConstraintError], before it reads any of it. A text that is not of the form asked for is a
// [*SyntaxError], whose index is the end of the longest part of the text that some text of the form
// begins with.
type Grammar struct {
	_ [0]func() // Two that behave alike may differ: a MaxLength of 128 is one not set.
	r rules
}

// The rules of a text that a grammar or a format reads: its switches, its lengths, and its bounds
// on runs of digits, of which 0 is none.
type rules struct {
	plus, point, separators, radix, special, zeros, noExponent bool

	minLength, maxLength                       int64
	maxInteger, maxDecimalInteger, maxFraction int64
}

// NewGrammar makes a grammar. It refuses a length below zero, a MaxLength above [MaxLengthLimit],
// a MinLength above the MaxLength, set or by default, a bound on digits outside 0 to
// [MaxDigitsLimit], and a MaxDecimalIntegerDigits above a MaxIntegerDigits that is set.
func NewGrammar(options GrammarOptions) (Grammar, error) {
	switch {
	case options.MaxLength < 0 || options.MaxLength > MaxLengthLimit:
		return Grammar{}, fmt.Errorf("number: MaxLength is %d, not from 1 to %d, or 0 for %d",
			options.MaxLength, MaxLengthLimit, DefaultMaxLength)
	case options.MinLength < 0:
		return Grammar{}, errors.New("number: MinLength is below zero")
	}
	maxLength := int64(options.MaxLength)
	if maxLength == 0 {
		maxLength = DefaultMaxLength
	}
	var bound = func(n int) *int64 {
		if n == 0 {
			return nil
		}
		value := int64(n)
		return &value
	}
	r, err := newRules(textOptions{
		options.AllowPlusSign, options.AllowLeadingPoint, options.AllowSeparators,
		options.AllowRadixPrefixes, options.AllowSpecialValues, options.AllowLeadingZeros,
		options.RefuseExponent, bound(options.MinLength), &maxLength,
		bound(options.MaxIntegerDigits), bound(options.MaxDecimalIntegerDigits),
		bound(options.MaxFractionDigits),
	})
	if err != nil {
		return Grammar{}, err
	}
	return Grammar{r: r}, nil
}

// The options of a text that every format and a grammar take, as their fields are named.
type textOptions struct {
	AllowPlusSign, AllowLeadingPoint, AllowSeparators, AllowRadixPrefixes, AllowSpecialValues,
	AllowLeadingZeros, RefuseExponent bool
	MinLength, MaxLength                                         *int64
	MaxIntegerDigits, MaxDecimalIntegerDigits, MaxFractionDigits *int64
}

func newRules(o textOptions) (rules, error) {
	r := rules{
		plus: o.AllowPlusSign, point: o.AllowLeadingPoint, separators: o.AllowSeparators,
		radix: o.AllowRadixPrefixes, special: o.AllowSpecialValues, zeros: o.AllowLeadingZeros,
		noExponent: o.RefuseExponent, maxLength: DefaultMaxLength,
	}
	if o.MaxLength != nil {
		if *o.MaxLength < 1 || *o.MaxLength > MaxLengthLimit {
			return rules{}, fmt.Errorf("number: MaxLength is %d, not from 1 to %d", *o.MaxLength,
				MaxLengthLimit)
		}
		r.maxLength = *o.MaxLength
	}
	if o.MinLength != nil {
		if *o.MinLength < 0 {
			return rules{}, errors.New("number: MinLength is below zero")
		}
		r.minLength = *o.MinLength
	}
	if r.minLength > r.maxLength {
		return rules{}, fmt.Errorf("number: MinLength is above MaxLength, %d", r.maxLength)
	}
	for _, b := range []struct {
		name  string
		value *int64
		into  *int64
	}{
		{"MaxIntegerDigits", o.MaxIntegerDigits, &r.maxInteger},
		{"MaxDecimalIntegerDigits", o.MaxDecimalIntegerDigits, &r.maxDecimalInteger},
		{"MaxFractionDigits", o.MaxFractionDigits, &r.maxFraction},
	} {
		if b.value == nil {
			continue
		}
		if *b.value < 1 || *b.value > MaxDigitsLimit {
			return rules{}, fmt.Errorf("number: %s is %d, not from 1 to %d", b.name, *b.value,
				MaxDigitsLimit)
		}
		*b.into = *b.value
	}
	if r.maxInteger > 0 && r.maxDecimalInteger > r.maxInteger {
		return rules{}, errors.New("number: MaxDecimalIntegerDigits is above MaxIntegerDigits")
	}
	return r, nil
}

// The length that a text breaks, as a fault, and none where it has the length the rules admit.
func judgeLength[T text](r *rules, text T) fault {
	if shorter(text, r.minLength) {
		return lengthFault(ConstraintMinLength, r.minLength)
	}
	if longer(text, r.maxLength) {
		return lengthFault(ConstraintMaxLength, r.maxLength)
	}
	return fault{}
}

// Whether text has more than limit code points. A text that is no UTF-8 counts one for each maximal
// subpart of its ill-formed octets, as ltr8-unicode-units counts, which is asked where the octets
// do not settle it: a code point is one to four octets here, so a text of no more octets than the
// limit is no longer than it, and one of more than four times as many is longer, unread.
func longer[T text](text T, limit int64) bool {
	switch n := int64(len(text)); {
	case n <= limit:
		return false
	case (n+3)/4 > limit:
		return true
	}
	if b, ok := any(text).([]byte); ok {
		return units.LongerThanCodePointsBytes(b, limit)
	}
	return units.LongerThanCodePoints(string(text), limit)
}

// Whether text has fewer than limit code points, as longer asks it.
func shorter[T text](text T, limit int64) bool {
	switch n := int64(len(text)); {
	case limit <= 0:
		return false
	case n < limit:
		return true
	case (n+3)/4 >= limit:
		return false
	}
	if b, ok := any(text).([]byte); ok {
		return units.ShorterThanCodePointsBytes(b, limit)
	}
	return units.ShorterThanCodePoints(string(text), limit)
}

// The code points of a text refused for its length, counted once it is refused.
func codePoints[T text](text T) int64 {
	if b, ok := any(text).([]byte); ok {
		return int64(units.CodePoints(b))
	}
	return int64(units.CodePointsInString(string(text)))
}

// The rules of a grammar, of which the zero Grammar's are the defaults.
func (g Grammar) rules() rules {
	if g.r.maxLength == 0 {
		return rules{maxLength: DefaultMaxLength}
	}
	return g.r
}

// Parse reads a number to its form as written, which shares the memory of text.
func (g Grammar) Parse(text string) (Form, error) {
	r := g.rules()
	p, flt := readNumber(&r, text, 0, len(text), false)
	if flt.kind != 0 {
		return Form{}, readErr(flt, text, 0, len(text))
	}
	return Form{text: text, maxLength: r.maxLength, parts: p}, nil
}

// Valid reports whether text is a number that [Grammar.Parse] reads. It makes no error.
func (g Grammar) Valid(text string) bool {
	r := g.rules()
	_, flt := readNumber(&r, text, 0, len(text), false)
	return flt.kind == 0
}

// Scan finds where the number that opens a text ends, whatever follows it. It is held to no length,
// and takes time in line with the length of the number.
//
// It reads as far as a number can go, and never gives back what it took: the number that opens
// "12,3" ends at 2, and "1.x" is refused at 2, not read as "1". Where a bound on digits stops it
// before a character that the grammar with no bound reads on with, it is refused there, and so is
// a special value that the grammar does not read.
func (g Grammar) Scan(text string) (end int, err error) {
	r := g.rules()
	return scan(&r, text)
}

// ScanBytes is [Grammar.Scan] of a text held as bytes. It copies nothing.
func (g Grammar) ScanBytes(text []byte) (end int, err error) {
	r := g.rules()
	return scan(&r, text)
}

func scan[T text](r *rules, text T) (int, error) {
	if !r.special && specialScan(r, text, 0, len(text)) != "" {
		return 0, &SyntaxError{specialReason(specialScan(r, text, 0, len(text))), 0}
	}
	s := scannerOf(r, text, 0, len(text))
	if _, ok := s.number(); !ok || s.bounded {
		return 0, s.refusal()
	}
	return s.pos, nil
}

// The special value that a scan with AllowSpecialValues would end after, and "" where it is none.
func specialScan[T text](r *rules, text T, from, to int) Kind {
	on := *r
	on.special = true
	s := scannerOf(&on, text, from, to)
	if p, ok := s.number(); ok && (p.kind == KindNaN || p.kind == KindInfinity) {
		return p.kind
	}
	return ""
}

// The parts of a number that a text is whole, or of a hexadecimal float where hexFloat is set, or
// why it is none. A special value the rules leave out is refused for what it is, and a hexadecimal
// float holds none: one whole to it is [ReasonSpecialValue] where the rules read special values.
func readNumber[T text](r *rules, text T, from, to int, hexFloat bool) (parts, fault) {
	if flt := judgeLength(r, text[from:to]); flt.kind != 0 {
		return parts{}, flt
	}
	s := scannerOf(r, text, from, to)
	var p parts
	var ok bool
	if hexFloat {
		p, ok = s.hexFloat()
	} else {
		p, ok = s.number()
	}
	if ok && s.pos == to {
		return p, fault{}
	}
	if hexFloat || !r.special {
		if kind := specialWhole(r, text, from, to); kind != "" {
			if hexFloat && r.special {
				return parts{}, syntaxFault(ReasonSpecialValue, from)
			}
			return parts{}, syntaxFault(specialReason(kind), from)
		}
	}
	reason, index := s.stop()
	return parts{}, syntaxFault(reason, index)
}

// ParseRational reads a fraction of two integers, "3/4", whose lower one is above zero.
func (g Grammar) ParseRational(text string) (RationalForm, error) {
	r := g.rules()
	f, flt := readRational(&r, text, 0, len(text))
	if flt.kind != 0 {
		return RationalForm{}, readErr(flt, text, 0, len(text))
	}
	f.text = text
	return f, nil
}

func readRational[T text](r *rules, text T, from, to int) (RationalForm, fault) {
	if flt := judgeLength(r, text[from:to]); flt.kind != 0 {
		return RationalForm{}, flt
	}
	s := scannerOf(r, text, from, to)
	f, ok := s.rational()
	if ok && s.pos == to {
		return f, fault{}
	}
	return RationalForm{}, wholeFault(r, &s, text, from, to)
}

// The refusal of a text that a rational or a complex number's grammar does not read whole: a
// special value for what it is, and otherwise where the scanner stopped.
func wholeFault[T text](r *rules, s *scanner[T], text T, from, to int) fault {
	if kind := specialWhole(r, text, from, to); kind != "" {
		if r.special {
			return syntaxFault(ReasonSpecialValue, from)
		}
		return syntaxFault(specialReason(kind), from)
	}
	reason, index := s.stop()
	return syntaxFault(reason, index)
}

// ParseComplex reads a complex number, "3+4i" or "4i", whose unit is i or j, or a real alone, "42",
// whose imaginary part is zero.
func (g Grammar) ParseComplex(text string) (ComplexForm, error) {
	r := g.rules()
	f, flt := readComplex(&r, text, 0, len(text))
	if flt.kind != 0 {
		return ComplexForm{}, readErr(flt, text, 0, len(text))
	}
	f.text = text
	return f, nil
}

func readComplex[T text](r *rules, text T, from, to int) (ComplexForm, fault) {
	if flt := judgeLength(r, text[from:to]); flt.kind != 0 {
		return ComplexForm{}, flt
	}
	s := scannerOf(r, text, from, to)
	f, ok := s.complex()
	if ok && s.pos == to {
		return f, fault{}
	}
	return ComplexForm{}, wholeFault(r, &s, text, from, to)
}

// FormatFloat64 writes a value as a token that a grammar of every switch reads back to the same
// value, and one of no switch where the value is finite. A NaN is ".nan", and an infinity ".inf"
// or "-.inf". The positive infinity has no sign, so that a grammar without AllowPlusSign reads it.
func FormatFloat64(value float64) string {
	switch size := math.Abs(value); {
	case math.IsNaN(value):
		return ".nan"
	case math.IsInf(value, 1):
		return ".inf"
	case math.IsInf(value, -1):
		return "-.inf"
	case size != 0 && (size < 1e-6 || size >= 1e21):
		return strconv.FormatFloat(value, 'e', -1, 64)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
