package number

// DecimalOptions says what a [DecimalFormat] reads and writes. Its zero value is RFC 8259's number,
// JSON's, of the exponents of decimal128.
type DecimalOptions struct {
	AllowPlusSign      bool // "+1"
	AllowLeadingPoint  bool // ".5"
	AllowSeparators    bool // "1_000", a '_' between two digits
	AllowRadixPrefixes bool // "0xFF", "0o17" and "0b101"
	AllowSpecialValues bool // ".nan" and the infinities, which a decimal read refuses for what they are
	AllowLeadingZeros  bool // "007"
	RefuseExponent     bool // no "1e5"; a write spells no exponent either

	MinLength *int64 // The least length of a text, in code points.
	MaxLength *int64 // The greatest, from 1 to [MaxLengthLimit], and [DefaultMaxLength] where nil.

	// The bounds on runs of digits, as [GrammarOptions] has them, each from 1 to [MaxDigitsLimit].
	MaxIntegerDigits        *int64
	MaxDecimalIntegerDigits *int64
	MaxFractionDigits       *int64

	// Size is taken and judged where the format is made, as [IntegerOptions] has it, and a read and
	// a write are as with none: the size of an integer judges an integer alone.
	Size *IntegerSize

	Min          *Decimal // The least value.
	ExclusiveMin *Decimal // What every value is above. It is not set with Min.
	Max          *Decimal // The greatest value.
	ExclusiveMax *Decimal // What every value is below. It is not set with Max.
	MultipleOf   *Decimal // What every value is a whole number of. It is above zero.

	// ReadRefusal and WriteRefusal make the errors of a refused read and write. A nil interface is
	// the library's own errors. A typed nil pointer in one is the caller's, and is called, as Go
	// calls a method of any value in an interface; the library does not look inside it.
	ReadRefusal  DecimalReadRefusal
	WriteRefusal DecimalWriteRefusal
}

// A DecimalFormat reads the text of a number to its exact value, a [Decimal], and writes one as the
// General Decimal Arithmetic's scientific string, its scale kept: 1 and 3 is "1e+3", 150 and -2
// "1.50", and 123 and -9 "1.23e-7". With RefuseExponent it writes no exponent, and 1 and 3 is
// "1000". A zero of a power of ten above 0 is written "0", and one below -6176 at -6176, since no
// read gives either back. A format never changes, and may be used by many goroutines at once. Its
// zero value panics wherever it is used: [NewDecimalFormat] makes one, and [StandardDecimal] is
// that of no option.
//
// The power of ten of a value's leading digit is from -6176 to 6144, IEEE 754 decimal128's with its
// subnormals, or the value is refused as [LimitExponent]: "1e6144" is read, and "1e6145" refused. A
// zero is read whatever its exponent, which is held to -6176 to 0. A text is refused for its
// length, then its form, a special value, the exponent, and then the bounds: the lower, the upper,
// then the step.
type DecimalFormat struct {
	_ [0]func() // A format is compared by its identity.
	textFormat
	boundFormat
	size  *sizeRange
	read  DecimalReadRefusal
	write DecimalWriteRefusal
}

// StandardDecimal is the DecimalFormat of no option.
var StandardDecimal = mustFormat(NewDecimalFormat(DecimalOptions{}))

// NewDecimalFormat makes a format. It refuses options that no text can satisfy, as
// [NewIntegerFormat] does.
func NewDecimalFormat(options DecimalOptions) (*DecimalFormat, error) {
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
	size, err := takeSize(options.Size, b, 0)
	if err != nil {
		return nil, err
	}
	return &DecimalFormat{textFormat: textFormat{r: r, made: true}, boundFormat: boundFormat{b},
		size: size, read: options.ReadRefusal, write: options.WriteRefusal}, nil
}

// Size answers the size, and false where none is set.
func (f *DecimalFormat) Size() (IntegerSize, bool) { f.check(); return f.size.answer() }

func (f *DecimalFormat) check() {
	if f == nil || !f.made {
		panic("number: the zero DecimalFormat reads and writes nothing; NewDecimalFormat makes one")
	}
}

func readDecimal[T text](f *DecimalFormat, text T, from, to int, build bool) (Decimal, fault) {
	f.check()
	p, flt := readNumber(&f.r, text, from, to, false)
	if flt.kind != noFault {
		return Decimal{}, flt
	}
	switch p.kind {
	case KindNaN, KindInfinity:
		return Decimal{}, syntaxFault(ReasonSpecialValue, from)
	case KindBasedInteger:
		// Its text bounds its value, which no limit holds.
		var v integer
		setRun(&v, text, p.digits, radixOf(text, p), p.sign.to > p.sign.from && text[p.sign.from] == '-')
		d := NewDecimalFromBigInt(v.asBig(), 0)
		return d, f.b.judge(d.Cmp, d.isMultipleOf)
	}
	s := significandOf(text, p)
	if flt := s.limit(); flt.kind != noFault {
		return Decimal{}, flt
	}
	if f.b.set() {
		if flt := f.b.judge(s.cmp, func(step Decimal) bool {
			return s.isMultipleOf(step)
		}); flt.kind != noFault {
			return Decimal{}, flt
		}
	}
	if !build {
		return Decimal{}, fault{}
	}
	return s.decimal(), fault{}
}

// The radix of a based integer's parts.
func radixOf[T text](text T, p parts) uint64 {
	switch text[p.digits.from-1] {
	case 'o':
		return 8
	case 'b':
		return 2
	}
	return 16
}

func refuseDecimal[T text](f *DecimalFormat, text T, from, to int, flt fault) error {
	if f.read == nil {
		return readErr(flt, text, from, to)
	}
	h := handed(text, to)
	const name = "DecimalReadRefusal"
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

// A text that a write spells, of at most the greatest length that a format admits.
type spelt struct {
	buf [MaxLengthLimit + 32]byte
	n   int
}

func (s *spelt) text() []byte { return s.buf[:s.n] }

// judgeWrite judges the text of a decimal as its read would: its lengths, its runs of digits, the
// exponent, and then the bounds and the step. It answers the text, where it is spelt.
func (f *DecimalFormat) judgeWrite(d Decimal, s *spelt) fault {
	f.check()
	plain := f.r.noExponent
	length := decimalLength(d, plain)
	if length < f.r.minLength {
		return lengthFault(ConstraintMinLength, f.r.minLength)
	}
	if length > f.r.maxLength {
		return lengthFault(ConstraintMaxLength, f.r.maxLength)
	}
	s.n = len(appendDecimal(s.buf[:0], d, plain))
	if _, flt := readNumber(&f.r, s.text(), 0, s.n, false); flt.kind != noFault {
		return flt
	}
	if flt := decimalLimit(d); flt.kind != noFault {
		return flt
	}
	return f.b.judge(d.Cmp, d.isMultipleOf)
}

// Append writes a decimal, and refuses one whose text the format's Parse refuses, as it refuses it.
// The lengths and the runs of digits judge the text written. A refused write answers dst as it is.
func (f *DecimalFormat) Append(dst []byte, value Decimal) ([]byte, error) {
	var s spelt
	if flt := f.judgeWrite(value, &s); flt.kind != noFault {
		return dst, f.refuseWrite(flt, func() string {
			return string(appendDecimal(nil, value, f.r.noExponent))
		}, decimalLength(value, f.r.noExponent))
	}
	return append(dst, s.text()...), nil
}

// Writable reports whether [DecimalFormat.Append] writes a value. It makes no error.
func (f *DecimalFormat) Writable(value Decimal) bool {
	var s spelt
	return f.judgeWrite(value, &s).kind == noFault
}

func (f *DecimalFormat) refuseWrite(flt fault, text func() string, count int64) error {
	if f.write == nil {
		return flt.errCounted(count)
	}
	const name = "DecimalWriteRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.write.Syntax(text(), f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		return answered(f.write.Length(f, flt.constraint, count, flt.bound), name, "Length")
	case constraintKind:
		return answered(f.write.Constraint(text(), f, flt.constraint), name, "Constraint")
	}
	return answered(f.write.Limit(text(), f, flt.limit, flt.bound, flt.index), name, "Limit")
}

func (f *DecimalFormat) refuseText(text string, flt fault) error {
	count := int64(-1)
	if flt.kind == lengthKind {
		count = codePoints(text)
	}
	return f.refuseWrite(flt, func() string { return text }, count)
}

// AppendString writes a text as it is, where [DecimalFormat.Parse] reads it, and refuses it as
// that read does.
func (f *DecimalFormat) AppendString(dst []byte, text string) ([]byte, error) {
	f.check()
	return appendStringWith(f, dst, text, readDecimal[string], (*DecimalFormat).refuseText)
}

// WritableString reports whether [DecimalFormat.AppendString] writes a text. It makes no error.
func (f *DecimalFormat) WritableString(text string) bool {
	f.check()
	return writableStringWith(f, text, readDecimal[string])
}

// The limit of decimal128's exponent that a decimal passes, as a fault. A zero passes none.
func decimalLimit(d Decimal) fault {
	if d.digits == "" {
		return fault{}
	}
	switch a := int64(len(d.digits)) - 1 + d.exponent; {
	case a < leastExponent:
		return limitFault(LimitExponent, leastExponent, -1)
	case a > greatestExponent:
		return limitFault(LimitExponent, greatestExponent, -1)
	}
	return fault{}
}
