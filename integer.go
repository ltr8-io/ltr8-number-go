package number

import (
	"math"
	"math/big"
)

// IntegerOptions says what an [IntegerFormat] reads and writes. Its zero value is RFC 8259's
// number, JSON's, of an integer of any size that [DefaultMaxLength] admits.
//
// A figure that is nil is not set. A bound or a step judges the exact value, and the bounds and a
// size judge it together: a format is not made where a bound is outside the size, or where the
// bounds, the size and the step leave no value between them.
type IntegerOptions struct {
	AllowPlusSign      bool // "+1"
	AllowLeadingPoint  bool // ".5", which an integer read refuses as a decimal
	AllowSeparators    bool // "1_000", a '_' between two digits
	AllowRadixPrefixes bool // "0xFF", "0o17" and "0b101"
	AllowSpecialValues bool // ".nan" and the infinities, which an integer read refuses for what they are
	AllowLeadingZeros  bool // "007"
	RefuseExponent     bool // no "1e5"

	MinLength *int64 // The least length of a text, in code points.
	// MaxLength is the greatest length of a text, in code points, from 1 to [MaxLengthLimit], and
	// [DefaultMaxLength] where it is nil. It holds the digits of the value too, written out, of a
	// text with an exponent that Parse reads.
	MaxLength *int64

	// The bounds on runs of digits, as [GrammarOptions] has them, each from 1 to [MaxDigitsLimit].
	MaxIntegerDigits        *int64
	MaxDecimalIntegerDigits *int64
	MaxFractionDigits       *int64

	// AllowIntegralDecimals reads a decimal whose value is an integer, "1.0" or "1e3", as that
	// integer.
	AllowIntegralDecimals bool
	// Size is the integers a read and a write admit, and every integer where it is nil.
	Size *IntegerSize

	Min          *Decimal // The least value.
	ExclusiveMin *Decimal // What every value is above. It is not set with Min.
	Max          *Decimal // The greatest value.
	ExclusiveMax *Decimal // What every value is below. It is not set with Max.
	MultipleOf   *Decimal // What every value is a whole number of. It is above zero.

	// ReadRefusal and WriteRefusal make the errors of a refused read and write. A nil interface is
	// the library's own errors. A typed nil pointer in one is the caller's, and is called, as Go
	// calls a method of any value in an interface; the library does not look inside it.
	ReadRefusal  IntegerReadRefusal
	WriteRefusal IntegerWriteRefusal
}

// An IntegerFormat reads the text of an integer to a [*big.Int], an int64 or a uint64, and writes
// one as RFC 8259's int: a '-' before a negative one, its digits with no leading zero, and "0" for
// zero. A write uses none of the switches, and is judged as the read of its text would be. A
// format never changes, and may be used by many goroutines at once. Its zero value panics wherever
// it is used: [NewIntegerFormat] makes one, and [StandardInteger] is that of no option.
//
// A text is refused for its length, then its form, a special value, a decimal, the size, the
// digits of its value written out, the range of the type it is read to, and then the bounds: the
// lower, the upper, then the step.
type IntegerFormat struct {
	_ [0]func() // A format is compared by its identity.
	textFormat
	boundFormat
	integral bool
	size     *sizeRange
	ib       integerBounds
	tens     map[int64]*big.Int // The powers of ten that a write's lengths are judged by.
	read     IntegerReadRefusal
	write    IntegerWriteRefusal
}

// StandardInteger is the IntegerFormat of no option.
var StandardInteger = mustFormat(NewIntegerFormat(IntegerOptions{}))

// NewIntegerFormat makes a format. It refuses options that no text can satisfy: a length or a
// bound on digits outside its range, a size outside 1 to [MaxSizeBits] bits, a bound that is both
// inclusive and exclusive, a MultipleOf that is not above zero, a bound or a step past its size,
// a bound outside the size, and bounds that with the size leave no value, or no multiple of the
// step, between them.
func NewIntegerFormat(options IntegerOptions) (*IntegerFormat, error) {
	r, err := newRules(textOptions{
		options.AllowPlusSign, options.AllowLeadingPoint, options.AllowSeparators,
		options.AllowRadixPrefixes, options.AllowSpecialValues, options.AllowLeadingZeros,
		options.RefuseExponent, options.MinLength, options.MaxLength, options.MaxIntegerDigits,
		options.MaxDecimalIntegerDigits, options.MaxFractionDigits,
	})
	if err != nil {
		return nil, err
	}
	b, err := newBounds(options.Min, options.ExclusiveMin, options.Max, options.ExclusiveMax,
		options.MultipleOf)
	if err != nil {
		return nil, err
	}
	if err := b.coherent(); err != nil {
		return nil, err
	}
	f := &IntegerFormat{
		textFormat: textFormat{r: r, made: true}, boundFormat: boundFormat{b},
		integral: options.AllowIntegralDecimals, ib: newIntegerBounds(b),
		read: options.ReadRefusal, write: options.WriteRefusal, tens: map[int64]*big.Int{},
	}
	if f.size, err = takeSize(options.Size, b, 0); err != nil {
		return nil, err
	}
	for _, k := range []int64{r.maxLength, r.maxLength - 1, r.minLength - 1, r.minLength - 2,
		r.maxInteger} {
		if k >= 1 {
			f.tens[k] = new(big.Int).Exp(big.NewInt(10), big.NewInt(k), nil)
		}
	}
	return f, nil
}

func (f *IntegerFormat) check() {
	if f == nil || !f.made {
		panic("number: the zero IntegerFormat reads and writes nothing; NewIntegerFormat makes one")
	}
}

// AllowIntegralDecimals answers the option of that name.
func (f *IntegerFormat) AllowIntegralDecimals() bool { f.check(); return f.integral }

// Size answers the size, and false where none is set.
func (f *IntegerFormat) Size() (IntegerSize, bool) { f.check(); return f.size.answer() }

// The type a read answers, which judges its range.
type integerType uint8

const (
	anyInteger integerType = iota
	int64Type
	uint64Type
)

// judgeInteger reads an integer into v, or answers why it does not. A nil v asks for no value, and
// where no size, bound or step judges one none is built.
func judgeInteger[T text](f *IntegerFormat, text T, from, to int, of integerType, v *integer) fault {
	f.check()
	unjudged := v == nil && of == anyInteger && f.size == nil && !f.b.set()
	var local integer
	if v == nil {
		v = &local
	}
	p, flt := readNumber(&f.r, text, from, to, false)
	if flt.kind != noFault {
		return flt
	}
	negative := p.sign.to > p.sign.from && text[p.sign.from] == '-'
	switch p.kind {
	case KindNaN, KindInfinity:
		return syntaxFault(ReasonSpecialValue, from)
	case KindBasedInteger:
		radix := uint64(16)
		switch text[p.digits.from-1] {
		case 'o':
			radix = 8
		case 'b':
			radix = 2
		}
		if unjudged {
			return fault{}
		}
		setRun(v, text, p.digits, radix, negative)
		if flt := f.judgeSize(*v); flt.kind != noFault {
			return flt
		}
		return f.judgeValue(*v, of, from)
	}
	// The digits of the value written out, and what builds it.
	var count int64
	var s significand[T]
	if p.kind == KindFloat {
		if !f.integral {
			index := p.exponentSign.from - 1
			if p.fraction.to > p.fraction.from {
				index = p.fraction.from - 1
			}
			return syntaxFault(ReasonDecimal, index)
		}
		s = significandOf(text, p)
		if !s.zero() && s.exponent < 0 && s.trailingZeros() < -s.exponent {
			index := p.exponentSign.from - 1
			if p.fraction.to > p.fraction.from {
				index = p.fraction.from - 1
			}
			return syntaxFault(ReasonDecimal, index)
		}
		count = max(s.count+s.exponent, 1)
		if s.zero() {
			count = 1
		}
	} else {
		s = significandOf(text, p)
		count = max(s.count, 1)
	}
	if f.size != nil && count > f.size.digits {
		return sizeFault(&f.size.IntegerSize)
	}
	switch {
	case of == anyInteger && p.kind == KindFloat && count > f.r.maxLength:
		return fault{kind: lengthKind, constraint: ConstraintMaxLength, bound: f.r.maxLength,
			digits: true}
	case of == int64Type && count > 19 && f.size == nil, of == uint64Type && count > 20 && f.size == nil:
		return rangeFault(negative && !s.zero(), of, from)
	}
	if unjudged {
		return fault{}
	}
	setSignificand(v, s, negative)
	if flt := f.judgeSize(*v); flt.kind != noFault {
		return flt
	}
	return f.judgeValue(*v, of, from)
}

func (f *IntegerFormat) judgeSize(x integer) fault {
	if f.size != nil && !f.size.holds(x) {
		return sizeFault(&f.size.IntegerSize)
	}
	return fault{}
}

// The range of the type a value is read to, then the bounds.
func (f *IntegerFormat) judgeValue(x integer, of integerType, index int) fault {
	switch {
	case of == int64Type && !x.isInt64():
		return rangeFault(x.sign() < 0, of, index)
	case of == uint64Type && !x.isUint64():
		return rangeFault(x.sign() < 0, of, index)
	}
	return f.ib.judge(x)
}

func rangeFault(negative bool, of integerType, index int) fault {
	switch {
	case of == uint64Type && negative:
		return limitFault(LimitRange, 0, index)
	case of == uint64Type:
		// The greatest uint64, 2^64 - 1, as the raw bits of an int64.
		return limitFault(LimitRange, -1, index)
	case negative:
		return limitFault(LimitRange, math.MinInt64, index)
	}
	return limitFault(LimitRange, math.MaxInt64, index)
}

func readBigInt[T text](f *IntegerFormat, text T, from, to int, build bool) (*big.Int, fault) {
	if !build {
		return nil, judgeInteger(f, text, from, to, anyInteger, nil)
	}
	var v integer
	if flt := judgeInteger(f, text, from, to, anyInteger, &v); flt.kind != noFault {
		return nil, flt
	}
	return v.bigInt(), fault{}
}

func readInt64[T text](f *IntegerFormat, text T, from, to int, _ bool) (int64, fault) {
	var v integer
	if flt := judgeInteger(f, text, from, to, int64Type, &v); flt.kind != noFault {
		return 0, flt
	}
	return v.int64(), fault{}
}

func readUint64[T text](f *IntegerFormat, text T, from, to int, _ bool) (uint64, fault) {
	var v integer
	if flt := judgeInteger(f, text, from, to, uint64Type, &v); flt.kind != noFault {
		return 0, flt
	}
	return v.mag, fault{}
}

func refuseInteger[T text](f *IntegerFormat, text T, from, to int, flt fault) error {
	if f.read == nil {
		return readErr(flt, text, from, to)
	}
	h := handed(text, to)
	const name = "IntegerReadRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.read.Syntax(h, from, to, f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		count := int64(-1)
		if !flt.digits {
			count = codePoints(text[from:to])
		}
		return answered(f.read.Length(h, from, to, f, flt.constraint, count, flt.bound), name,
			"Length")
	case sizeKind:
		return answered(f.read.Size(h, from, to, f, flt.bound, flt.signed), name, "Size")
	case constraintKind:
		return answered(f.read.Constraint(h, from, to, f, flt.constraint), name, "Constraint")
	}
	return answered(f.read.Limit(h, from, to, f, flt.limit, flt.bound, flt.index), name, "Limit")
}

// judgeWrite judges the text of an integer as its read would: the lengths, by its code points,
// then MaxIntegerDigits, by its digits, then the size, then the bounds and the step. It makes
// nothing.
func (f *IntegerFormat) judgeWrite(x integer) fault {
	f.check()
	negative := int64(0)
	if x.sign() < 0 {
		negative = 1
	}
	if f.r.minLength > 0 && !f.digitsAbove(x, f.r.minLength-negative-1) {
		return lengthFault(ConstraintMinLength, f.r.minLength)
	}
	if f.digitsAbove(x, f.r.maxLength-negative) {
		return lengthFault(ConstraintMaxLength, f.r.maxLength)
	}
	if f.r.maxInteger > 0 && f.digitsAbove(x, f.r.maxInteger) {
		return syntaxFault(ReasonCharacter, int(negative+f.r.maxInteger))
	}
	if flt := f.judgeSize(x); flt.kind != noFault {
		return flt
	}
	return f.ib.judge(x)
}

// Whether x written out has more than k digits, "0" having one.
func (f *IntegerFormat) digitsAbove(x integer, k int64) bool {
	switch {
	case k < 1:
		return true
	case x.big != nil:
		return x.big.CmpAbs(f.tens[k]) >= 0
	case k >= 20:
		return false
	}
	return x.mag >= pow10[k]
}

// The powers of ten that a uint64 holds.
var pow10 = func() (p [20]uint64) {
	p[0] = 1
	for i := 1; i < len(p); i++ {
		p[i] = p[i-1] * 10
	}
	return p
}()

func (f *IntegerFormat) appendInteger(dst []byte, x integer) ([]byte, error) {
	if flt := f.judgeWrite(x); flt.kind != noFault {
		count := x.digits()
		if x.sign() < 0 {
			count++
		}
		return dst, f.refuseWrite(flt, func() string { return string(x.append(nil)) }, count)
	}
	return x.append(dst), nil
}

// refuseWrite makes the refusal of a write, of the text it would have written, which is spelt only
// where a caller's refusal is handed it, and of its count, which an integer's text is in octets.
func (f *IntegerFormat) refuseWrite(flt fault, spelt func() string, count int64) error {
	if f.write == nil {
		if flt.kind == lengthKind {
			return flt.errCounted(count)
		}
		return flt.err()
	}
	const name = "IntegerWriteRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.write.Syntax(spelt(), f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		return answered(f.write.Length(f, flt.constraint, count, flt.bound), name, "Length")
	case sizeKind:
		return answered(f.write.Size(spelt(), f, flt.bound, flt.signed), name, "Size")
	case constraintKind:
		return answered(f.write.Constraint(spelt(), f, flt.constraint), name, "Constraint")
	}
	return answered(f.write.Unwritable(f, flt.text), name, "Unwritable")
}

// refuseText is the refusal of a text that AppendString is given, as the read of it refuses it.
func (f *IntegerFormat) refuseText(text string, flt fault) error {
	if f.write == nil {
		return readErr(flt, text, 0, len(text))
	}
	if flt.kind == lengthKind && !flt.digits {
		return answered(f.write.Length(f, flt.constraint, codePoints(text), flt.bound),
			"IntegerWriteRefusal", "Length")
	}
	if flt.kind == lengthKind {
		return answered(f.write.Length(f, flt.constraint, -1, flt.bound), "IntegerWriteRefusal",
			"Length")
	}
	return f.refuseWrite(flt, func() string { return text }, -1)
}

// Append writes an integer, and refuses one whose text the format's Parse refuses, as it refuses
// it, but for the index of a run of digits past MaxIntegerDigits, which is that of the text
// written. A nil is no integer, and is refused as [TextReasonNil]. A refused write answers dst as
// it is.
func (f *IntegerFormat) Append(dst []byte, value *big.Int) ([]byte, error) {
	f.check()
	if value == nil {
		return dst, f.refuseWrite(fault{kind: unwritableKind, text: TextReasonNil}, nil, -1)
	}
	var v integer
	v.setBig(value)
	return f.appendInteger(dst, v)
}

// AppendInt64 writes an integer as [IntegerFormat.Append] does.
func (f *IntegerFormat) AppendInt64(dst []byte, value int64) ([]byte, error) {
	var v integer
	v.setInt64(value)
	return f.appendInteger(dst, v)
}

// AppendUint64 writes an integer as [IntegerFormat.Append] does.
func (f *IntegerFormat) AppendUint64(dst []byte, value uint64) ([]byte, error) {
	var v integer
	v.setUint64(false, value)
	return f.appendInteger(dst, v)
}

// Writable reports whether [IntegerFormat.Append] writes a value. It makes no error.
func (f *IntegerFormat) Writable(value *big.Int) bool {
	f.check()
	if value == nil {
		return false
	}
	var v integer
	v.setBig(value)
	return f.judgeWrite(v).kind == noFault
}

// WritableInt64 reports whether [IntegerFormat.AppendInt64] writes a value. It makes nothing.
func (f *IntegerFormat) WritableInt64(value int64) bool {
	var v integer
	v.setInt64(value)
	return f.judgeWrite(v).kind == noFault
}

// WritableUint64 reports whether [IntegerFormat.AppendUint64] writes a value. It makes nothing.
func (f *IntegerFormat) WritableUint64(value uint64) bool {
	var v integer
	v.setUint64(false, value)
	return f.judgeWrite(v).kind == noFault
}

// AppendString writes a text as it is, where [IntegerFormat.Parse] reads it, and refuses it as
// that read does.
func (f *IntegerFormat) AppendString(dst []byte, text string) ([]byte, error) {
	f.check()
	return appendStringWith(f, dst, text, readBigInt[string], (*IntegerFormat).refuseText)
}

// WritableString reports whether [IntegerFormat.AppendString] writes a text. It makes no error.
func (f *IntegerFormat) WritableString(text string) bool {
	f.check()
	return writableStringWith(f, text, readBigInt[string])
}
