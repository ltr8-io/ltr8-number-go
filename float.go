package number

import (
	"fmt"
	"math"
)

// A Width is the IEEE 754 format that a [FloatFormat] reads to and writes.
type Width uint8

const (
	WidthBinary64 Width = iota // binary64, a float64
	WidthBinary32              // binary32, a float32
)

func (w Width) bits() int {
	if w == WidthBinary32 {
		return 32
	}
	return 64
}

// FloatOptions says what a [FloatFormat] reads and writes. Its zero value is RFC 8259's number,
// JSON's, read to the nearest float64.
type FloatOptions struct {
	AllowPlusSign      bool // "+1"
	AllowLeadingPoint  bool // ".5"
	AllowSeparators    bool // "1_000", a '_' between two digits
	AllowRadixPrefixes bool // "0xFF", "0o17" and "0b101"
	// AllowSpecialValues reads ".nan", ".inf" and ".infinity", the last two signed, and with it a
	// finite text that rounds to an infinity is read as one. A write spells them ".nan", ".inf" and
	// "-.inf", and refuses them without it.
	AllowSpecialValues bool
	AllowLeadingZeros  bool // "007"
	RefuseExponent     bool // no "1e5"; a write spells no exponent either

	MinLength *int64 // The least length of a text, in code points.
	MaxLength *int64 // The greatest, from 1 to [MaxLengthLimit], and [DefaultMaxLength] where nil.

	// The bounds on runs of digits, as [GrammarOptions] has them, each from 1 to [MaxDigitsLimit].
	MaxIntegerDigits        *int64
	MaxDecimalIntegerDigits *int64
	MaxFractionDigits       *int64

	// Width is the float read and written: binary64 unless it is set.
	Width Width
	// AllowHexFloats reads C's hexadecimal floating constant, "0x1.8p3", its 'p' exponent required,
	// beside a number: a text that opens with "0x" after its sign is read as one, and refused as
	// one. Its 'p' is no exponent of a number, which RefuseExponent does not refuse, and a run of
	// its digits is held to no bound on digits. A write is of a number whatever this is.
	AllowHexFloats bool
	// RefuseOverflow refuses a finite text that rounds to an infinity, which AllowSpecialValues
	// reads as one. A format without that switch refuses it whatever this is.
	RefuseOverflow bool

	// The bounds, each rounded once to the width when the format is made, judge the float a text
	// rounds to; the step judges the text's exact value.
	Min          *Decimal // The least value.
	ExclusiveMin *Decimal // What every value is above. It is not set with Min.
	Max          *Decimal // The greatest value.
	ExclusiveMax *Decimal // What every value is below. It is not set with Max.
	MultipleOf   *Decimal // What every value is a whole number of. It is above zero.

	// Size is taken and judged where the format is made, as [IntegerOptions] has it, and a read and
	// a write are as with none: the size of an integer judges an integer alone.
	Size *IntegerSize

	// ReadRefusal and WriteRefusal make the errors of a refused read and write. A nil interface is
	// the library's own errors. A typed nil pointer in one is the caller's, and is called, as Go
	// calls a method of any value in an interface; the library does not look inside it.
	ReadRefusal  FloatReadRefusal
	WriteRefusal FloatWriteRefusal
}

// A FloatFormat reads the text of a number to the nearest float of its width, ties to even, rounded
// once from the exact value, and writes a float as ECMAScript's Number::toString does, of the
// fewest digits that read back to the same float of the width, a negative zero kept as "-0": 1e21
// is "1e+21", 1.5 "1.5", and 1e-7 "1e-7". With RefuseExponent it writes no exponent at all. A
// format never changes, and may be used by many goroutines at once. Its zero value panics wherever
// it is used: [NewFloatFormat] makes one, and [StandardFloat] is that of no option.
//
// A text is refused for its length, then its form, a NaN under a bound or a step, an overflow, and
// then the bounds: the lower, the upper, then the step. A NaN is compared with no bound: under one,
// it is refused [ReasonNaN].
type FloatFormat struct {
	_ [0]func() // A format is compared by its identity.
	textFormat
	boundFormat
	width    Width
	hex      bool
	overflow bool
	size     *sizeRange
	fb       floatBounds
	read     FloatReadRefusal
	write    FloatWriteRefusal
}

// StandardFloat is the FloatFormat of no option.
var StandardFloat = mustFormat(NewFloatFormat(FloatOptions{}))

// NewFloatFormat makes a format. It refuses options that no text can satisfy, as
// [NewIntegerFormat] does, and judges the bounds as they round: a bound that rounds to an infinity,
// and bounds that leave no float of the width between them, or no multiple of the step whose float
// is between them, make none.
func NewFloatFormat(options FloatOptions) (*FloatFormat, error) {
	if options.Width > WidthBinary32 {
		return nil, fmt.Errorf("number: the Width %d is neither binary64 nor binary32", options.Width)
	}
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
	fb, err := newFloatBounds(b, options.Width.bits())
	if err != nil {
		return nil, err
	}
	size, err := takeSize(options.Size, b, options.Width.bits())
	if err != nil {
		return nil, err
	}
	return &FloatFormat{textFormat: textFormat{r: r, made: true}, boundFormat: boundFormat{b},
		width: options.Width, hex: options.AllowHexFloats, overflow: options.RefuseOverflow,
		size: size, fb: fb, read: options.ReadRefusal, write: options.WriteRefusal}, nil
}

func (f *FloatFormat) check() {
	if f == nil || !f.made {
		panic("number: the zero FloatFormat reads and writes nothing; NewFloatFormat makes one")
	}
}

// Width answers the option of that name.
func (f *FloatFormat) Width() Width { f.check(); return f.width }

// AllowHexFloats answers the option of that name.
func (f *FloatFormat) AllowHexFloats() bool { f.check(); return f.hex }

// Size answers the size, and false where none is set.
func (f *FloatFormat) Size() (IntegerSize, bool) { f.check(); return f.size.answer() }

// RefuseOverflow answers the option of that name.
func (f *FloatFormat) RefuseOverflow() bool { f.check(); return f.overflow }

// Whether a read answers an infinity for a finite text that rounds to one, a hexadecimal float's
// too: the format reads an infinity, so it answers one.
func (f *FloatFormat) readsInfinity() bool { return f.r.special && !f.overflow }

// Whether the format reads a text as a hexadecimal float: it reads them, and the text opens with
// "0x" after a sign, as the hexadecimal float's own production does.
func hexPrefixed[T text](f *FloatFormat, text T, from, to int) bool {
	if !f.hex {
		return false
	}
	i := from
	if i < to && (text[i] == '-' || text[i] == '+') {
		i++
	}
	return i+1 < to && text[i] == '0' && text[i+1] == 'x'
}

func judgeFloat[T text](f *FloatFormat, text T, from, to int) (float64, fault) {
	f.check()
	p, flt := readNumber(&f.r, text, from, to, hexPrefixed(f, text, from, to))
	if flt.kind != noFault {
		return 0, flt
	}
	if p.kind == KindNaN && f.b.set() {
		return 0, syntaxFault(ReasonNaN, from)
	}
	value := nearest(text, from, to, p, f.width.bits())
	if math.IsInf(value, 0) && p.kind != KindInfinity && !f.readsInfinity() {
		return 0, constraintFault(ConstraintRefuseOverflow)
	}
	if f.b.set() {
		if flt := f.fb.judge(value, func(step Decimal) bool {
			return exactMultiple(text, from, to, p, step)
		}); flt.kind != noFault {
			return 0, flt
		}
	}
	return value, fault{}
}

// Whether the exact value of a text is a whole number of steps. An infinity is none.
func exactMultiple[T text](text T, from, to int, p parts, step Decimal) bool {
	switch p.kind {
	case KindInfinity, KindNaN:
		return false
	case kindHexFloat:
		form := Form{text: string(text[from:to])}
		form.parts = shifted(p, -from)
		return form.binary().isMultipleOf(step)
	case KindBasedInteger:
		var v integer
		setRun(&v, text, p.digits, radixOf(text, p), false)
		return NewDecimalFromBigInt(v.asBig(), 0).isMultipleOf(step)
	}
	return significandOf(text, p).isMultipleOf(step)
}

// The parts of a text moved by an offset, as a part of a larger text has them.
func shifted(p parts, by int) parts {
	move := func(s span) span {
		if s == (span{}) {
			return s // A part not reached.
		}
		return span{s.from + by, s.to + by}
	}
	p.sign, p.digits, p.fraction = move(p.sign), move(p.digits), move(p.fraction)
	p.exponentSign, p.exponent = move(p.exponentSign), move(p.exponent)
	return p
}

func readFloat64[T text](f *FloatFormat, text T, from, to int, _ bool) (float64, fault) {
	return judgeFloat(f, text, from, to)
}

func readFloat32[T text](f *FloatFormat, text T, from, to int, _ bool) (float32, fault) {
	value, flt := judgeFloat(f, text, from, to)
	if flt.kind != noFault {
		return 0, flt
	}
	if single := float32(value); float64(single) != value && !math.IsNaN(value) {
		return 0, limitFault(LimitWidth, 32, from)
	}
	return float32(value), fault{}
}

func refuseFloat[T text](f *FloatFormat, text T, from, to int, flt fault) error {
	if f.read == nil {
		return readErr(flt, text, from, to)
	}
	h := handed(text, to)
	const name = "FloatReadRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.read.Syntax(h, from, to, f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		return answered(f.read.Length(h, from, to, f, flt.constraint, codePoints(text[from:to]),
			flt.bound), name, "Length")
	case constraintKind:
		return answered(f.read.Constraint(h, from, to, f, flt.constraint), name, "Constraint")
	}
	return answered(f.read.Limit(h, from, to, f, flt.limit, flt.bound, flt.index), name, "Limit")
}

// judgeWrite spells a float and judges its text as its read would: its lengths, its runs of
// digits, a special value, the bounds on the float, and the step on the text's exact value.
func (f *FloatFormat) judgeWrite(value float64, s *spelt) fault {
	f.check()
	s.n = len(appendFloat(s.buf[:0], value, f.width.bits(), f.r.noExponent))
	p, flt := readNumber(&f.r, s.text(), 0, s.n, false)
	if flt.kind != noFault {
		return flt
	}
	if p.kind == KindNaN && f.b.set() {
		return syntaxFault(ReasonNaN, 0)
	}
	if !f.b.set() {
		return fault{}
	}
	text := s.text()
	return f.fb.judge(value, func(step Decimal) bool {
		return exactMultiple(text, 0, len(text), p, step)
	})
}

func (f *FloatFormat) appendFloat(dst []byte, value float64) ([]byte, error) {
	var s spelt
	if flt := f.judgeWrite(value, &s); flt.kind != noFault {
		return dst, f.refuseWrite(flt, func() string { return string(s.text()) },
			int64(len(s.text())))
	}
	return append(dst, s.text()...), nil
}

// Append writes a float, and refuses one whose text the format's Parse refuses, as it refuses it.
// The lengths and the runs of digits judge the text written. A float64 that no float32 holds is
// refused, by a format of binary32, as [TextReasonWidth]. A refused write answers dst as it is.
func (f *FloatFormat) Append(dst []byte, value float64) ([]byte, error) {
	f.check()
	if f.width == WidthBinary32 && float64(float32(value)) != value && !math.IsNaN(value) {
		return dst, f.refuseWrite(fault{kind: unwritableKind, text: TextReasonWidth}, nil, -1)
	}
	return f.appendFloat(dst, value)
}

// AppendFloat32 writes a float32 as [FloatFormat.Append] writes the float64 that holds it.
func (f *FloatFormat) AppendFloat32(dst []byte, value float32) ([]byte, error) {
	f.check()
	return f.appendFloat(dst, float64(value))
}

// Writable reports whether [FloatFormat.Append] writes a value. It makes no error.
func (f *FloatFormat) Writable(value float64) bool {
	f.check()
	if f.width == WidthBinary32 && float64(float32(value)) != value && !math.IsNaN(value) {
		return false
	}
	var s spelt
	return f.judgeWrite(value, &s).kind == noFault
}

// WritableFloat32 reports whether [FloatFormat.AppendFloat32] writes a value. It makes no error.
func (f *FloatFormat) WritableFloat32(value float32) bool {
	f.check()
	var s spelt
	return f.judgeWrite(float64(value), &s).kind == noFault
}

// refuseWrite makes the refusal of a write, of the text it would have written, which is spelt only
// where a caller's refusal is handed it, and of its count in code points.
func (f *FloatFormat) refuseWrite(flt fault, spelt func() string, count int64) error {
	if f.write == nil {
		return flt.errCounted(count)
	}
	const name = "FloatWriteRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.write.Syntax(spelt(), f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		return answered(f.write.Length(f, flt.constraint, count, flt.bound), name, "Length")
	case constraintKind:
		return answered(f.write.Constraint(spelt(), f, flt.constraint), name, "Constraint")
	}
	return answered(f.write.Unwritable(f, flt.text), name, "Unwritable")
}

func (f *FloatFormat) refuseText(text string, flt fault) error {
	if flt.kind == limitKind {
		// No read of the text as given answers a limit: it is read to a float64.
		panic("number: a limit of a text written as given")
	}
	return f.refuseWrite(flt, func() string { return text }, codePoints(text))
}

// AppendString writes a text as it is, where [FloatFormat.Parse] reads it, and refuses it as that
// read does.
func (f *FloatFormat) AppendString(dst []byte, text string) ([]byte, error) {
	f.check()
	return appendStringWith(f, dst, text, readFloat64[string], (*FloatFormat).refuseText)
}

// WritableString reports whether [FloatFormat.AppendString] writes a text. It makes no error.
func (f *FloatFormat) WritableString(text string) bool {
	f.check()
	return writableStringWith(f, text, readFloat64[string])
}
