package number

import (
	"math/big"
	"strconv"
)

// RationalOptions says what a [RationalFormat] reads and writes. Its zero value reads "3/4" of
// RFC 8259's integers, with no sign but '-' on the numerator.
type RationalOptions struct {
	AllowPlusSign      bool // "+3/4"
	AllowLeadingPoint  bool // Of no fraction; it reads as with none.
	AllowSeparators    bool // "1_000/3", a '_' between two digits
	AllowRadixPrefixes bool // Of no fraction; it reads as with none.
	AllowSpecialValues bool // Of no fraction: a special value is refused as [ReasonSpecialValue].
	AllowLeadingZeros  bool // "007/010"; a denominator of zeros alone is refused at its start
	RefuseExponent     bool // Of no fraction; it reads as with none.

	MinLength *int64 // The least length of a text, in code points.
	MaxLength *int64 // The greatest, from 1 to [MaxLengthLimit], and [DefaultMaxLength] where nil.

	// The bounds on runs of digits, each from 1 to [MaxDigitsLimit], which hold no fraction: a
	// format takes them so that it takes the options of a number, and reads as with none.
	MaxIntegerDigits        *int64
	MaxDecimalIntegerDigits *int64
	MaxFractionDigits       *int64

	// ReadRefusal and WriteRefusal make the errors of a refused read and write. A nil interface is
	// the library's own errors. A typed nil pointer in one is the caller's, and is called, as Go
	// calls a method of any value in an interface; the library does not look inside it.
	ReadRefusal  RationalReadRefusal
	WriteRefusal RationalWriteRefusal
}

// A RationalFormat reads a fraction of two integers, "3/4", whose denominator is above zero, to a
// [*big.Rat], which holds it in its lowest terms, or by [ParseRationalValue] to the terms as
// written. It writes a fraction as its numerator, '-' before a negative one, then '/' and its
// denominator: [RationalFormat.Append] writes the lowest terms that a [*big.Rat] holds, and
// [RationalFormat.AppendTerms] the terms as given. A write is judged by its text's length alone. A
// format never changes, and may be used by many goroutines at once. Its zero value panics wherever
// it is used: [NewRationalFormat] makes one, and [StandardRational] is that of no option.
type RationalFormat struct {
	_ [0]func() // A format is compared by its identity.
	textFormat
	read  RationalReadRefusal
	write RationalWriteRefusal
}

// StandardRational is the RationalFormat of no option.
var StandardRational = mustFormat(NewRationalFormat(RationalOptions{}))

// NewRationalFormat makes a format. It refuses a length or a bound on digits outside its range.
func NewRationalFormat(options RationalOptions) (*RationalFormat, error) {
	r, err := newRules(textOptions{
		options.AllowPlusSign, options.AllowLeadingPoint, options.AllowSeparators,
		options.AllowRadixPrefixes, options.AllowSpecialValues, options.AllowLeadingZeros,
		options.RefuseExponent, options.MinLength, options.MaxLength, options.MaxIntegerDigits,
		options.MaxDecimalIntegerDigits, options.MaxFractionDigits,
	})
	if err != nil {
		return nil, err
	}
	return &RationalFormat{textFormat: textFormat{r: r, made: true}, read: options.ReadRefusal,
		write: options.WriteRefusal}, nil
}

func (f *RationalFormat) check() {
	if f == nil || !f.made {
		panic("number: the zero RationalFormat reads and writes nothing; NewRationalFormat makes one")
	}
}

// The terms of a fraction as written, its sign on the numerator.
type terms struct {
	numerator, denominator integer
}

func judgeRational[T text](f *RationalFormat, text T, from, to int, t *terms) fault {
	f.check()
	form, flt := readRational(&f.r, text, from, to)
	if flt.kind != noFault || t == nil {
		return flt
	}
	setRun(&t.numerator, text, form.numerator, 10,
		form.sign.to > form.sign.from && text[form.sign.from] == '-')
	setRun(&t.denominator, text, form.denominator, 10, false)
	return fault{}
}

func readRat[T text](f *RationalFormat, text T, from, to int, build bool) (*big.Rat, fault) {
	if !build {
		return nil, judgeRational(f, text, from, to, nil)
	}
	var t terms
	if flt := judgeRational(f, text, from, to, &t); flt.kind != noFault {
		return nil, flt
	}
	return new(big.Rat).SetFrac(t.numerator.bigInt(), t.denominator.bigInt()), fault{}
}

func refuseRational[T text](f *RationalFormat, text T, from, to int, flt fault) error {
	if f.read == nil {
		return readErr(flt, text, from, to)
	}
	h := handed(text, to)
	if flt.kind == lengthKind {
		return answered(f.read.Length(h, from, to, f, flt.constraint, codePoints(text[from:to]),
			flt.bound), "RationalReadRefusal", "Length")
	}
	return answered(f.read.Syntax(h, from, to, f, flt.reason, flt.index), "RationalReadRefusal",
		"Syntax")
}

// ParseRationalValue reads a fraction as [RationalFormat.Parse] does, and answers what fn makes of
// its terms as written: the numerator with its sign, and the denominator, above zero. It calls fn
// once, for a text it reads, with integers of the caller's own.
func ParseRationalValue[V any](f *RationalFormat, text string, fn func(numerator, denominator *big.Int) V) (V, error) {
	return parseRationalValue(f, text, 0, len(text), fn)
}

// ParseRationalValueRange is [ParseRationalValue] of the range [from, to) of a text.
func ParseRationalValueRange[V any](f *RationalFormat, text string, from, to int, fn func(numerator, denominator *big.Int) V) (V, error) {
	return parseRationalValue(f, text, from, to, fn)
}

// ParseRationalValueBytes is [ParseRationalValue] of the range [from, to) of octets.
func ParseRationalValueBytes[V any](f *RationalFormat, text []byte, from, to int, fn func(numerator, denominator *big.Int) V) (V, error) {
	return parseRationalValue(f, text, from, to, fn)
}

// TryParseRationalValue is [ParseRationalValue] that answers false in place of an error.
func TryParseRationalValue[V any](f *RationalFormat, text string, fn func(numerator, denominator *big.Int) V) (V, bool) {
	return tryRationalValue(f, text, 0, len(text), fn)
}

// TryParseRationalValueRange is [ParseRationalValueRange] that answers false in place of an error.
func TryParseRationalValueRange[V any](f *RationalFormat, text string, from, to int, fn func(numerator, denominator *big.Int) V) (V, bool) {
	return tryRationalValue(f, text, from, to, fn)
}

// TryParseRationalValueBytes is [ParseRationalValueBytes] that answers false in place of an error.
func TryParseRationalValueBytes[V any](f *RationalFormat, text []byte, from, to int, fn func(numerator, denominator *big.Int) V) (V, bool) {
	return tryRationalValue(f, text, from, to, fn)
}

func parseRationalValue[T text, V any](f *RationalFormat, text T, from, to int, fn func(numerator, denominator *big.Int) V) (V, error) {
	checkRange(len(text), from, to)
	var t terms
	if flt := judgeRational(f, text, from, to, &t); flt.kind != noFault {
		var zero V
		return zero, refuseRational(f, text, from, to, flt)
	}
	return fn(t.numerator.bigInt(), t.denominator.bigInt()), nil
}

func tryRationalValue[T text, V any](f *RationalFormat, text T, from, to int, fn func(numerator, denominator *big.Int) V) (V, bool) {
	checkRange(len(text), from, to)
	var t terms
	if flt := judgeRational(f, text, from, to, &t); flt.kind != noFault {
		var zero V
		return zero, false
	}
	return fn(t.numerator.bigInt(), t.denominator.bigInt()), true
}

// The length of a fraction's text, and why it cannot be written, where it cannot. The text is
// judged as its read would judge it: its length, and then a denominator that is not above zero,
// which the read of "6/0" and of "6/-4" refuses CHARACTER at the denominator's first character.
func (f *RationalFormat) judgeWrite(numerator, denominator *big.Int) (int64, fault) {
	f.check()
	if numerator == nil || denominator == nil {
		return 0, fault{kind: unwritableKind, text: TextReasonNil}
	}
	before := digitCount(numerator)
	length := before + 1 + digitCount(denominator)
	switch {
	case length < f.r.minLength:
		return length, lengthFault(ConstraintMinLength, f.r.minLength)
	case length > f.r.maxLength:
		return length, lengthFault(ConstraintMaxLength, f.r.maxLength)
	case denominator.Sign() <= 0:
		// The text is ASCII, so its octets are its code points.
		return length, syntaxFault(ReasonCharacter, int(before)+1)
	}
	return length, fault{}
}

// The code points of an integer written, its sign among them. It makes nothing of an int64.
func digitCount(x *big.Int) int64 {
	if x.IsInt64() {
		var b [20]byte
		return int64(len(strconv.AppendInt(b[:0], x.Int64(), 10)))
	}
	return int64(len(x.String()))
}

func (f *RationalFormat) appendTerms(dst []byte, numerator, denominator *big.Int) ([]byte, error) {
	length, flt := f.judgeWrite(numerator, denominator)
	if flt.kind != noFault {
		return dst, f.refuseWrite(flt, length, func() string {
			return numerator.String() + "/" + denominator.String()
		})
	}
	dst = numerator.Append(dst, 10)
	dst = append(dst, '/')
	return denominator.Append(dst, 10), nil
}

// refuseWrite makes the refusal of a write, of its count in code points and of the text it would
// have written, which is spelt only where a caller's refusal is handed it.
func (f *RationalFormat) refuseWrite(flt fault, count int64, spelt func() string) error {
	if f.write == nil {
		return flt.errCounted(count)
	}
	switch flt.kind {
	case lengthKind:
		return answered(f.write.Length(f, flt.constraint, count, flt.bound), "RationalWriteRefusal",
			"Length")
	case syntaxKind:
		return answered(f.write.Syntax(spelt(), f, flt.reason, flt.index), "RationalWriteRefusal",
			"Syntax")
	}
	return answered(f.write.Unwritable(f, flt.text), "RationalWriteRefusal", "Unwritable")
}

// Append writes a fraction in the lowest terms that a [*big.Rat] holds, and refuses one whose text
// is not of a length the format admits. A nil is refused as [TextReasonNil]. A refused write
// answers dst as it is.
func (f *RationalFormat) Append(dst []byte, value *big.Rat) ([]byte, error) {
	f.check()
	if value == nil {
		return dst, f.refuseWrite(fault{kind: unwritableKind, text: TextReasonNil}, -1, nil)
	}
	return f.appendTerms(dst, value.Num(), value.Denom())
}

// AppendTerms writes a fraction of two terms as they are given, "6/4", and refuses it as
// [RationalFormat.Append] does. A denominator that is not above zero is refused as the read of the
// text it would write refuses it: "6/0" and "6/-4" are [ReasonCharacter] at 2, after the length.
func (f *RationalFormat) AppendTerms(dst []byte, numerator, denominator *big.Int) ([]byte, error) {
	return f.appendTerms(dst, numerator, denominator)
}

// Writable reports whether [RationalFormat.Append] writes a value. It makes no error.
func (f *RationalFormat) Writable(value *big.Rat) bool {
	f.check()
	if value == nil {
		return false
	}
	_, flt := f.judgeWrite(value.Num(), value.Denom())
	return flt.kind == noFault
}

// WritableTerms reports whether [RationalFormat.AppendTerms] writes two terms. It makes no error.
func (f *RationalFormat) WritableTerms(numerator, denominator *big.Int) bool {
	_, flt := f.judgeWrite(numerator, denominator)
	return flt.kind == noFault
}

func (f *RationalFormat) refuseText(text string, flt fault) error {
	if f.write == nil {
		return readErr(flt, text, 0, len(text))
	}
	if flt.kind == lengthKind {
		return answered(f.write.Length(f, flt.constraint, codePoints(text), flt.bound),
			"RationalWriteRefusal", "Length")
	}
	return answered(f.write.Syntax(text, f, flt.reason, flt.index), "RationalWriteRefusal", "Syntax")
}

// AppendString writes a text as it is, where [RationalFormat.Parse] reads it, and refuses it as
// that read does.
func (f *RationalFormat) AppendString(dst []byte, text string) ([]byte, error) {
	f.check()
	return appendStringWith(f, dst, text, readRat[string], (*RationalFormat).refuseText)
}

// WritableString reports whether [RationalFormat.AppendString] writes a text. It makes no error.
func (f *RationalFormat) WritableString(text string) bool {
	f.check()
	return writableStringWith(f, text, readRat[string])
}
