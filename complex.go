package number

// ComplexOptions says what a [ComplexFormat] reads and writes. Its zero value reads "3+4i", "4i"
// and "3" of RFC 8259's numbers, unsigned but for a '-' that opens the text.
type ComplexOptions struct {
	AllowPlusSign      bool // "+3+4i"
	AllowLeadingPoint  bool // ".5+.5i"
	AllowSeparators    bool // "1_000+1i", a '_' between two digits
	AllowRadixPrefixes bool // Of no part; it reads as with none.
	AllowSpecialValues bool // Of no part: a special value is refused as [ReasonSpecialValue].
	AllowLeadingZeros  bool // "007+1i"
	RefuseExponent     bool // no "1e5i"; a write spells no exponent either

	MinLength *int64 // The least length of a text, in code points.
	MaxLength *int64 // The greatest, from 1 to [MaxLengthLimit], and [DefaultMaxLength] where nil.

	// The bounds on runs of digits, each from 1 to [MaxDigitsLimit], which hold no complex number:
	// a format takes them so that it takes the options of a number, and reads as with none.
	MaxIntegerDigits        *int64
	MaxDecimalIntegerDigits *int64
	MaxFractionDigits       *int64

	// ReadRefusal and WriteRefusal make the errors of a refused read and write. A nil interface is
	// the library's own errors. A typed nil pointer in one is the caller's, and is called, as Go
	// calls a method of any value in an interface; the library does not look inside it.
	ReadRefusal  ComplexReadRefusal
	WriteRefusal ComplexWriteRefusal
}

// A ComplexFormat reads a complex number, "3+4i" or "4i", whose unit is i or j, or a real alone,
// "42", whose imaginary part is zero, to its two parts, each a [Decimal] as a [DecimalFormat] reads
// it, by [ParseComplexValue]. It writes both parts always, the real as a [DecimalFormat] writes it,
// then the imaginary part's sign, its magnitude, and 'i': "42+0i", "0-2i" and "1e+3+1.50e-7i". Each
// part is held to the exponents of decimal128, and a write is judged by its text's length and
// those. A format never changes, and may be used by many goroutines at once. Its zero value panics
// wherever it is used: [NewComplexFormat] makes one, and [StandardComplex] is that of no option.
type ComplexFormat struct {
	_ [0]func() // A format is compared by its identity.
	textFormat
	read  ComplexReadRefusal
	write ComplexWriteRefusal
}

// StandardComplex is the ComplexFormat of no option.
var StandardComplex = mustFormat(NewComplexFormat(ComplexOptions{}))

// NewComplexFormat makes a format. It refuses a length or a bound on digits outside its range.
func NewComplexFormat(options ComplexOptions) (*ComplexFormat, error) {
	r, err := newRules(textOptions{
		options.AllowPlusSign, options.AllowLeadingPoint, options.AllowSeparators,
		options.AllowRadixPrefixes, options.AllowSpecialValues, options.AllowLeadingZeros,
		options.RefuseExponent, options.MinLength, options.MaxLength, options.MaxIntegerDigits,
		options.MaxDecimalIntegerDigits, options.MaxFractionDigits,
	})
	if err != nil {
		return nil, err
	}
	return &ComplexFormat{textFormat: textFormat{r: r, made: true}, read: options.ReadRefusal,
		write: options.WriteRefusal}, nil
}

func (f *ComplexFormat) check() {
	if f == nil || !f.made {
		panic("number: the zero ComplexFormat reads and writes nothing; NewComplexFormat makes one")
	}
}

// The significand of a part of a complex number, of its magnitude and the sign before it.
func partOf[T text](r *rules, text T, sign, magnitude span) (significand[T], bool) {
	if magnitude.to == magnitude.from {
		return significand[T]{}, false
	}
	free := *r
	free.maxInteger, free.maxDecimalInteger, free.maxFraction = 0, 0, 0
	s := scannerOf(&free, text, magnitude.from, magnitude.to)
	p, _ := s.number()
	p.sign = sign
	return significandOf(text, p), true
}

func judgeComplex[T text](f *ComplexFormat, text T, from, to int) (real, imaginary significand[T], flt fault) {
	f.check()
	form, flt := readComplex(&f.r, text, from, to)
	if flt.kind != noFault {
		return real, imaginary, flt
	}
	real, _ = partOf(&f.r, text, form.realSign, form.real)
	imaginary, _ = partOf(&f.r, text, form.imaginarySign, form.imaginary)
	if flt := real.limit(); flt.kind != noFault {
		return real, imaginary, flt
	}
	return real, imaginary, imaginary.limit()
}

func readComplexParts[T text](f *ComplexFormat, text T, from, to int, _ bool) (struct{}, fault) {
	_, _, flt := judgeComplex(f, text, from, to)
	return struct{}{}, flt
}

func refuseComplex[T text](f *ComplexFormat, text T, from, to int, flt fault) error {
	if f.read == nil {
		return readErr(flt, text, from, to)
	}
	h := handed(text, to)
	const name = "ComplexReadRefusal"
	switch flt.kind {
	case syntaxKind:
		return answered(f.read.Syntax(h, from, to, f, flt.reason, flt.index), name, "Syntax")
	case lengthKind:
		return answered(f.read.Length(h, from, to, f, flt.constraint, codePoints(text[from:to]),
			flt.bound), name, "Length")
	}
	return answered(f.read.Limit(h, from, to, f, flt.limit, flt.bound, flt.index), name, "Limit")
}

// Valid reports whether [ParseComplexValue] reads a text. It makes no error.
func (f *ComplexFormat) Valid(text string) bool {
	return validWith(f, text, 0, len(text), readComplexParts[string])
}

// ValidRange is [ComplexFormat.Valid] of the range [from, to) of a text.
func (f *ComplexFormat) ValidRange(text string, from, to int) bool {
	return validWith(f, text, from, to, readComplexParts[string])
}

// ValidBytes is [ComplexFormat.Valid] of the range [from, to) of octets.
func (f *ComplexFormat) ValidBytes(text []byte, from, to int) bool {
	return validWith(f, text, from, to, readComplexParts[[]byte])
}

// ParseString answers the text as it is where [ParseComplexValue] reads it, and refuses it as that
// read does.
func (f *ComplexFormat) ParseString(text string) (string, error) {
	return parseStringWith(f, text, 0, len(text), readComplexParts[string], refuseComplex[string])
}

// ParseStringRange is [ComplexFormat.ParseString] of the range [from, to) of a text.
func (f *ComplexFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readComplexParts[string], refuseComplex[string])
}

// ParseStringBytes is [ComplexFormat.ParseString] of the range [from, to) of octets.
func (f *ComplexFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readComplexParts[[]byte], refuseComplex[[]byte])
}

// TryParseString is [ComplexFormat.ParseString] that answers false in place of an error.
func (f *ComplexFormat) TryParseString(text string) (string, bool) {
	return tryParseStringWith(f, text, 0, len(text), readComplexParts[string])
}

// TryParseStringRange is [ComplexFormat.ParseStringRange] that answers false in place of an error.
func (f *ComplexFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readComplexParts[string])
}

// TryParseStringBytes is [ComplexFormat.ParseStringBytes] that answers false in place of an error.
func (f *ComplexFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readComplexParts[[]byte])
}

// ParseComplexValue reads a complex number, and answers what fn makes of its two parts, each a
// [Decimal] as a [DecimalFormat] reads it: a part not written is the zero of exponent 0, so that
// "42" is 42 and 0, and "-2.5j" 0 and -25 × 10^-1. It calls fn once, for a text it reads.
func ParseComplexValue[V any](f *ComplexFormat, text string, fn func(real, imaginary Decimal) V) (V, error) {
	return parseComplexValue(f, text, 0, len(text), fn)
}

// ParseComplexValueRange is [ParseComplexValue] of the range [from, to) of a text.
func ParseComplexValueRange[V any](f *ComplexFormat, text string, from, to int, fn func(real, imaginary Decimal) V) (V, error) {
	return parseComplexValue(f, text, from, to, fn)
}

// ParseComplexValueBytes is [ParseComplexValue] of the range [from, to) of octets.
func ParseComplexValueBytes[V any](f *ComplexFormat, text []byte, from, to int, fn func(real, imaginary Decimal) V) (V, error) {
	return parseComplexValue(f, text, from, to, fn)
}

// TryParseComplexValue is [ParseComplexValue] that answers false in place of an error.
func TryParseComplexValue[V any](f *ComplexFormat, text string, fn func(real, imaginary Decimal) V) (V, bool) {
	return tryComplexValue(f, text, 0, len(text), fn)
}

// TryParseComplexValueRange is [ParseComplexValueRange] that answers false in place of an error.
func TryParseComplexValueRange[V any](f *ComplexFormat, text string, from, to int, fn func(real, imaginary Decimal) V) (V, bool) {
	return tryComplexValue(f, text, from, to, fn)
}

// TryParseComplexValueBytes is [ParseComplexValueBytes] that answers false in place of an error.
func TryParseComplexValueBytes[V any](f *ComplexFormat, text []byte, from, to int, fn func(real, imaginary Decimal) V) (V, bool) {
	return tryComplexValue(f, text, from, to, fn)
}

func parseComplexValue[T text, V any](f *ComplexFormat, text T, from, to int, fn func(real, imaginary Decimal) V) (V, error) {
	checkRange(len(text), from, to)
	real, imaginary, flt := judgeComplex(f, text, from, to)
	if flt.kind != noFault {
		var zero V
		return zero, refuseComplex(f, text, from, to, flt)
	}
	return fn(partDecimal(real), partDecimal(imaginary)), nil
}

func tryComplexValue[T text, V any](f *ComplexFormat, text T, from, to int, fn func(real, imaginary Decimal) V) (V, bool) {
	checkRange(len(text), from, to)
	real, imaginary, flt := judgeComplex(f, text, from, to)
	if flt.kind != noFault {
		var zero V
		return zero, false
	}
	return fn(partDecimal(real), partDecimal(imaginary)), true
}

// The decimal of a part, and the zero of exponent 0 of a part not written.
func partDecimal[T text](s significand[T]) Decimal {
	if s.p.kind == "" {
		return Decimal{}
	}
	return s.decimal()
}

// The length of a complex number's text, and why it cannot be written, where it cannot.
func (f *ComplexFormat) judgeWrite(real, imaginary Decimal) (int64, fault) {
	f.check()
	magnitude := imaginary
	magnitude.negative = false
	length := decimalLength(real, f.r.noExponent) + 1 + decimalLength(magnitude, f.r.noExponent) + 1
	switch {
	case length < f.r.minLength:
		return length, lengthFault(ConstraintMinLength, f.r.minLength)
	case length > f.r.maxLength:
		return length, lengthFault(ConstraintMaxLength, f.r.maxLength)
	}
	if flt := decimalLimit(real); flt.kind != noFault {
		return length, flt
	}
	return length, decimalLimit(imaginary)
}

func (f *ComplexFormat) spell(dst []byte, real, imaginary Decimal) []byte {
	dst = appendDecimal(dst, real, f.r.noExponent)
	if imaginary.Sign() < 0 {
		dst = append(dst, '-')
	} else {
		dst = append(dst, '+')
	}
	imaginary.negative = false
	dst = appendDecimal(dst, imaginary, f.r.noExponent)
	return append(dst, 'i')
}

// AppendParts writes a complex number of two parts, and refuses one whose text is not of a length
// the format admits, or whose part is past the exponents of decimal128. A refused write answers dst
// as it is.
func (f *ComplexFormat) AppendParts(dst []byte, real, imaginary Decimal) ([]byte, error) {
	length, flt := f.judgeWrite(real, imaginary)
	if flt.kind == noFault {
		return f.spell(dst, real, imaginary), nil
	}
	if f.write == nil {
		return dst, flt.errCounted(length)
	}
	const name = "ComplexWriteRefusal"
	if flt.kind == lengthKind {
		return dst, answered(f.write.Length(f, flt.constraint, length, flt.bound), name, "Length")
	}
	return dst, answered(f.write.Limit(string(f.spell(nil, real, imaginary)), f, flt.limit,
		flt.bound, flt.index), name, "Limit")
}

// WritableParts reports whether [ComplexFormat.AppendParts] writes two parts. It makes no error.
func (f *ComplexFormat) WritableParts(real, imaginary Decimal) bool {
	_, flt := f.judgeWrite(real, imaginary)
	return flt.kind == noFault
}

func (f *ComplexFormat) refuseText(text string, flt fault) error {
	if f.write == nil {
		return readErr(flt, text, 0, len(text))
	}
	const name = "ComplexWriteRefusal"
	switch flt.kind {
	case lengthKind:
		return answered(f.write.Length(f, flt.constraint, codePoints(text), flt.bound), name,
			"Length")
	case syntaxKind:
		return answered(f.write.Syntax(text, f, flt.reason, flt.index), name, "Syntax")
	}
	return answered(f.write.Limit(text, f, flt.limit, flt.bound, flt.index), name, "Limit")
}

// AppendString writes a text as it is, where [ParseComplexValue] reads it, and refuses it as that
// read does.
func (f *ComplexFormat) AppendString(dst []byte, text string) ([]byte, error) {
	f.check()
	return appendStringWith(f, dst, text, readComplexParts[string], (*ComplexFormat).refuseText)
}

// WritableString reports whether [ComplexFormat.AppendString] writes a text. It makes no error.
func (f *ComplexFormat) WritableString(text string) bool {
	f.check()
	return writableStringWith(f, text, readComplexParts[string])
}
