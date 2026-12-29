package number

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// A Kind is what a number's text is.
type Kind string

const (
	KindInteger      Kind = "integer"       // "42"
	KindBasedInteger Kind = "based-integer" // "0xFF", "0o17" or "0b101"
	KindFloat        Kind = "float"         // "1.5" or "1e3", a decimal with a point or an exponent
	KindNaN          Kind = "nan"           // ".nan"
	KindInfinity     Kind = "infinity"      // ".inf" or ".infinity"

	// What ParseHexFloat reads a hexadecimal float as. No Form that a caller has is one.
	kindHexFloat Kind = "hex-float"
)

// A Form is a number as it is written, taken apart. Each part is as in the text, separators and
// all, and shares its memory. A part that is not written is empty.
//
// Its values are those that a format of the grammar's options reads from the text: they refuse
// what it refuses, but that Float64 reads every special value. The zero Form is that of an empty
// text, and has no value.
type Form struct {
	_         [0]func() // Two of one text may differ: each has the MaxLength of its grammar.
	text      string
	maxLength int64 // As the grammar that read it has it, and 0 of the zero Form.
	parts     parts
}

// String is the text.
func (f Form) String() string { return f.text }

func (f Form) part(s span) string { return f.text[s.from:s.to] }

// Kind is what the text is.
func (f Form) Kind() Kind { return f.parts.kind }

// Sign is "+" or "-", or empty where the text opens with neither.
func (f Form) Sign() string { return f.part(f.parts.sign) }

// Radix is 16, 8 or 2 of a based integer, and otherwise 10.
func (f Form) Radix() int {
	if f.parts.kind == KindBasedInteger {
		switch f.text[f.parts.digits.from-1] {
		case 'x':
			return 16
		case 'o':
			return 8
		case 'b':
			return 2
		}
	}
	return 10
}

// Digits is the digits of an integer, without the prefix of a based one, or those of a float before
// its point or its exponent.
func (f Form) Digits() string { return f.part(f.parts.digits) }

// Fraction is the digits of a float after its point.
func (f Form) Fraction() string { return f.part(f.parts.fraction) }

// ExponentSign is the "+" or the "-" of a float's exponent.
func (f Form) ExponentSign() string { return f.part(f.parts.exponentSign) }

// Exponent is the digits of a float's exponent.
func (f Form) Exponent() string { return f.part(f.parts.exponent) }

// Int64 is the value of an integer, as [IntegerFormat.ParseInt64] reads it.
func (f Form) Int64() (int64, error) { return f.int64(false) }

// BigInt is the value of an integer, as [IntegerFormat.Parse] reads it.
func (f Form) BigInt() (*big.Int, error) { return f.bigInt(false) }

// Float64 is the nearest float64, as [FloatFormat.Parse] reads it under AllowSpecialValues: an
// infinity where the number is past the greatest.
func (f Form) Float64() (float64, error) {
	if f.parts.kind == "" {
		return 0, &SyntaxError{ReasonEnd, 0}
	}
	return f.round(64), nil
}

// Decimal is the exact value, as [DecimalFormat.Parse] reads it.
func (f Form) Decimal() (Decimal, error) {
	if err := f.finite(); err != nil {
		return Decimal{}, err
	}
	d := f.exact()
	if limit := d.exponentLimit(); limit != nil {
		return Decimal{}, limit
	}
	// A value outlives its text, and would keep the whole of a document that the text is a part of.
	return Decimal{digits: strings.Clone(d.digits), exponent: d.exponent, negative: d.negative}, nil
}

func (f Form) finite() error {
	switch f.parts.kind {
	case "":
		return &SyntaxError{ReasonEnd, 0}
	case KindNaN, KindInfinity:
		return &SyntaxError{ReasonSpecialValue, 0}
	}
	return nil
}

// Whether an integer has no more digits than the grammar allows, written out. Those of a based
// integer are not counted: its text alone is held to the limit.
func (f Form) admits(d Decimal) error {
	limit := f.maxLength
	if limit == 0 {
		limit = DefaultMaxLength
	}
	if f.parts.kind == KindFloat && d.length() > limit {
		return &ConstraintError{Constraint: ConstraintMaxLength, Count: -1, Bound: limit, Digits: true}
	}
	return nil
}

func (f Form) int64(integralDecimals bool) (int64, error) {
	if err := f.finite(); err != nil {
		return 0, err
	}
	var value int64
	var err error
	if f.parts.kind == KindFloat {
		d, notInteger := f.integral(integralDecimals)
		if notInteger != nil {
			return 0, notInteger
		}
		// The 19 digits of the greatest int64, and a sign. No zero is written out before it is
		// known that the value has no more.
		if d.length() > 19 {
			return 0, rangeError(f.Sign() == "-", 0)
		}
		value, err = strconv.ParseInt(string(d.appendInteger(make([]byte, 0, 20))), 10, 64)
	} else {
		value, err = strconv.ParseInt(f.integerText(), f.base(), 64)
	}
	if err != nil {
		return 0, rangeError(f.Sign() == "-", 0)
	}
	return value, nil
}

func (f Form) bigInt(integralDecimals bool) (*big.Int, error) {
	if err := f.finite(); err != nil {
		return nil, err
	}
	if f.parts.kind != KindFloat {
		return f.writtenInteger(), nil
	}
	d, err := f.integral(integralDecimals)
	if err != nil {
		return nil, err
	}
	if err := f.admits(d); err != nil {
		return nil, err
	}
	value, _ := new(big.Int).SetString(string(d.appendInteger(nil)), 10)
	return value, nil
}

// The value of an integer or a based integer. A base of 0 reads the prefixes and the separators
// that the grammar has judged.
//
// math/big keeps a text on the heap. The copy is here, so that no other read does: a caller's
// string(bytes) of a short number then allocates nothing.
func (f Form) writtenInteger() *big.Int {
	value, _ := new(big.Int).SetString(strings.Clone(f.integerText()), f.base())
	return value
}

// The text of an integer as math/big and strconv read it: a based one whole, which a base of 0
// reads by its prefix, and a decimal one without its separators, since its zeros before its digits
// are no prefix of octal's.
func (f Form) integerText() string {
	if f.parts.kind == KindBasedInteger {
		return f.text
	}
	return withoutSeparators(f.text)
}

func (f Form) base() int {
	if f.parts.kind == KindBasedInteger {
		return 0
	}
	return 10
}

// The value of a float that is an integer, with no digit after its point.
func (f Form) integral(allowed bool) (Decimal, error) {
	if allowed {
		d := f.exact()
		if d.exponent >= 0 {
			return d, nil
		}
		if whole, ok := d.dividedByTen(-d.exponent); ok {
			return Decimal{digits: whole, negative: d.negative}, nil
		}
	}
	// The exponent's sign stands after its letter, written or not.
	index := f.parts.exponentSign.from - 1
	if f.Fraction() != "" {
		index = f.parts.fraction.from - 1
	}
	return Decimal{}, &SyntaxError{ReasonDecimal, index}
}

// The nearest float64, or the nearest float32 in one, of any kind. It rounds once, to an infinity
// where the value is past the greatest.
func (f Form) round(bits int) float64 {
	var value float64
	switch f.parts.kind {
	case KindNaN:
		// The hub's NaN. That of math.NaN has another bit set.
		return math.Float64frombits(0x7ff8000000000000)
	case KindInfinity:
		value = math.Inf(1)
	case KindBasedInteger:
		exact := new(big.Float).SetInt(f.writtenInteger())
		if bits == 32 {
			nearest, _ := exact.Float32()
			value = float64(nearest)
		} else {
			value, _ = exact.Float64()
		}
		value = math.Abs(value)
	default:
		// The grammar has judged the text, so an error is one of range, and the value the infinity.
		value, _ = strconv.ParseFloat(withoutSeparators(f.text), bits)
		return value
	}
	if f.Sign() == "-" {
		return -value
	}
	return value
}

// The exact value of an integer, a based integer or a float. Its digits may share the text's
// memory.
func (f Form) exact() Decimal {
	d := Decimal{negative: f.Sign() == "-"}
	switch digits := withoutSeparators(f.Digits()); f.parts.kind {
	case KindBasedInteger:
		d.digits = new(big.Int).Abs(f.writtenInteger()).String()
	case KindFloat:
		fraction := withoutSeparators(f.Fraction())
		d.digits = digits + fraction
		d.exponent = f.farExponent() - int64(len(fraction))
	default:
		d.digits = digits
	}
	d.digits = strings.TrimLeft(d.digits, "0")
	if d.digits == "" {
		// A zero keeps the places after its point, and neither a sign, nor a power of ten above 0,
		// nor one below decimal128's, so that none is a figure farExponent has cut.
		return Decimal{exponent: max(min(d.exponent, 0), -leastExponentMagnitude)}
	}
	return d
}

// The exponent as written. One too long for an int64 is taken for one that is past every limit.
func (f Form) farExponent() int64 {
	digits := withoutSeparators(f.Exponent())
	var value int64
	for i := range len(digits) {
		value = min(value*10+int64(digits[i]-'0'), 1<<40)
	}
	if f.ExponentSign() == "-" {
		return -value
	}
	return value
}

func withoutSeparators(s string) string { return strings.ReplaceAll(s, "_", "") }

// A RationalForm is a fraction as it is written, taken apart as a [Form] is.
type RationalForm struct {
	text                         string
	sign, numerator, denominator span
}

// String is the text.
func (f RationalForm) String() string { return f.text }

// Sign is "+" or "-", or empty where the text opens with neither.
func (f RationalForm) Sign() string { return f.text[f.sign.from:f.sign.to] }

// Numerator is the digits before the "/".
func (f RationalForm) Numerator() string { return f.text[f.numerator.from:f.numerator.to] }

// Denominator is the digits after the "/".
func (f RationalForm) Denominator() string { return f.text[f.denominator.from:f.denominator.to] }

// Rat is the exact value, in lowest terms. That of the zero RationalForm is 0.
//
// Each term is read as decimal digits, its zeros before its digits and its separators left out:
// math/big's reading of a fraction would take "010" by its leading zero as octal.
func (f RationalForm) Rat() *big.Rat {
	numerator, ok := new(big.Int).SetString(withoutSeparators(f.Numerator()), 10)
	if !ok {
		return new(big.Rat)
	}
	denominator, ok := new(big.Int).SetString(withoutSeparators(f.Denominator()), 10)
	if !ok || denominator.Sign() == 0 {
		return new(big.Rat)
	}
	if f.Sign() == "-" {
		numerator.Neg(numerator)
	}
	return new(big.Rat).SetFrac(numerator, denominator)
}

// A ComplexForm is a complex number as it is written, taken apart as a [Form] is. Each part
// without its sign is a number of its own, which the same switches admit.
type ComplexForm struct {
	text                     string
	realSign, real           span
	imaginarySign, imaginary span
}

// String is the text.
func (f ComplexForm) String() string { return f.text }

// RealSign is the "+" or the "-" that opens a text of two parts.
func (f ComplexForm) RealSign() string { return f.text[f.realSign.from:f.realSign.to] }

// Real is the real part without its sign, and empty where the text has an imaginary part alone.
func (f ComplexForm) Real() string { return f.text[f.real.from:f.real.to] }

// ImaginarySign is the "+" or the "-" before the imaginary part.
func (f ComplexForm) ImaginarySign() string {
	return f.text[f.imaginarySign.from:f.imaginarySign.to]
}

// Imaginary is the imaginary part without its sign and its unit.
func (f ComplexForm) Imaginary() string { return f.text[f.imaginary.from:f.imaginary.to] }
