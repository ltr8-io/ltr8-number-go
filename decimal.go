package number

import (
	"cmp"
	"math/big"
	"math/bits"
	"strconv"
	"strings"
)

// A Decimal is an exact decimal: a whole number, its unscaled value, times a power of ten. It keeps
// the two as they are written, so "1.50" is 150 and -2, and is not "1.5", though [Decimal.Cmp]
// finds them equal. It cannot be compared with ==. Its zero value is 0.
//
// A Decimal never changes, and shares nothing with a caller that could change it. It has no
// arithmetic: [Decimal.Unscaled] and [Decimal.Exponent] give what math/big needs for it.
//
// One that a [DecimalFormat] reads has the power of ten of its leading digit from -6176 to 6144,
// the range of IEEE 754 decimal128 with its subnormals, and a zero has an exponent from -6176 to 0.
// One that a program makes may have any power of ten.
type Decimal struct {
	_ [0]func() // Two equal numbers may differ in their fields.

	digits   string // Those of the unscaled value, with no zero before them. A zero has none.
	exponent int64  // Wider than an int32, for a text not yet held to its length.
	negative bool
}

// NewDecimal makes the decimal unscaled × 10^exponent.
func NewDecimal(unscaled int64, exponent int32) Decimal {
	return newDecimal(strconv.FormatInt(unscaled, 10), exponent)
}

// NewDecimalFromBigInt makes the decimal unscaled × 10^exponent. It keeps no hold of unscaled,
// which may be changed after. A nil is 0.
func NewDecimalFromBigInt(unscaled *big.Int, exponent int32) Decimal {
	if unscaled == nil {
		return newDecimal("0", exponent)
	}
	return newDecimal(unscaled.String(), exponent)
}

func newDecimal(integer string, exponent int32) Decimal {
	digits, negative := strings.CutPrefix(integer, "-")
	if digits == "0" {
		digits = ""
	}
	return Decimal{digits: digits, exponent: int64(exponent), negative: negative}
}

// Unscaled is the whole number that the power of ten multiplies. The caller may change it.
func (d Decimal) Unscaled() *big.Int {
	value := integerOf(d.digits)
	if d.negative {
		value.Neg(value)
	}
	return value
}

// Exponent is the power of ten. It is the count of digits after the point, below zero, where the
// text has no exponent of its own.
func (d Decimal) Exponent() int32 { return int32(d.exponent) }

// Sign is -1, 0 or 1, as the number is below, at or above zero.
func (d Decimal) Sign() int {
	switch {
	case d.digits == "":
		return 0
	case d.negative:
		return -1
	}
	return 1
}

// Cmp is -1, 0 or 1, as d is below, equal to or above other. It takes no longer for a great
// exponent.
func (d Decimal) Cmp(other Decimal) int {
	sign := d.Sign()
	if order := cmp.Compare(sign, other.Sign()); order != 0 {
		return order
	}
	// Where the digits open at the same power of ten, the first that differs decides, and the zeros
	// after the last say nothing. Two zeros are equal whatever their digits, since the sign is 0.
	top, otherTop := int64(len(d.digits))+d.exponent, int64(len(other.digits))+other.exponent
	if order := cmp.Compare(top, otherTop); order != 0 {
		return sign * order
	}
	return sign * cmp.Compare(strings.TrimRight(d.digits, "0"), strings.TrimRight(other.digits, "0"))
}

// String writes the decimal as RFC 8259's number, of the same unscaled value and exponent: "1.50",
// "1e3" or "1e-9". It writes the point in place for up to five zeros after it, and an exponent past
// that, so the text is never much longer than the digits.
//
// A read under a MaxLength that admits the text gives the same decimal back, but for a zero of a
// power of ten above 0, which reads back as the plain 0, and one below -6176, which reads back as
// that. No read admits a value past decimal128's range, so "1e6145" is written and never read back,
// nor a text of more than [MaxLengthLimit] code points.
func (d Decimal) String() string {
	digits := d.digits
	if digits == "" {
		digits = "0"
	}
	sign := ""
	if d.negative {
		sign = "-"
	}
	switch point := int64(len(digits)) + d.exponent; {
	case d.exponent == 0:
		return sign + digits
	case d.exponent > 0 || point <= -6:
		return sign + digits + "e" + strconv.FormatInt(d.exponent, 10)
	case point > 0:
		return sign + digits[:point] + "." + digits[point:]
	default:
		return sign + "0." + strings.Repeat("0", int(-point)) + digits
	}
}

// MarshalText writes what [Decimal.String] writes.
func (d Decimal) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads RFC 8259's number, as a [DecimalFormat] does that sets a MaxLength of
// [MaxLengthLimit] and no other option. So it refuses what [Decimal.String] writes of a longer text
// or of an exponent outside decimal128's.
func (d *Decimal) UnmarshalText(text []byte) error {
	value, err := unmarshalled.ParseBytes(text, 0, len(text))
	if err != nil {
		return err
	}
	*d = value
	return nil
}

// The format that UnmarshalText reads by.
var unmarshalled = mustFormat(NewDecimalFormat(DecimalOptions{MaxLength: figure(MaxLengthLimit)}))

func figure(n int64) *int64 { return &n }

// MarshalJSON writes a JSON number, as [math/big.Int] does, and not a string.
func (d Decimal) MarshalJSON() ([]byte, error) { return d.MarshalText() }

// UnmarshalJSON reads a JSON number as [Decimal.UnmarshalText] does, and refuses a string. A null
// changes nothing, as is usual in encoding/json.
func (d *Decimal) UnmarshalJSON(text []byte) error {
	if string(text) == "null" {
		return nil
	}
	return d.UnmarshalText(text)
}

// The least and the greatest power of ten of a non-zero decimal's leading digit that a read takes:
// IEEE 754 decimal128's, its subnormals among them, so that every finite decimal128 is read.
const (
	leastExponent          = -6176
	leastExponentMagnitude = -leastExponent
	greatestExponent       = 6144
)

// Whether the decimal is not zero and its leading digit is at a power of ten outside decimal128's.
// It is judged from the digits and the exponent, which a text's length bounds, and writes nothing
// out.
func (d Decimal) exponentOutOfRange() bool {
	if d.digits == "" {
		return false
	}
	leading := int64(len(d.digits)) - 1 + d.exponent
	return leading < leastExponent || leading > greatestExponent
}

// exponentLimit is the refusal of a decimal whose leading digit is outside decimal128's powers of
// ten, with the bound on the side it passed, and nil where it is not outside.
func (d Decimal) exponentLimit() *LimitError {
	if !d.exponentOutOfRange() {
		return nil
	}
	if int64(len(d.digits))-1+d.exponent < leastExponent {
		return &LimitError{Limit: LimitExponent, Bound: leastExponent, Index: -1}
	}
	return &LimitError{Limit: LimitExponent, Bound: greatestExponent, Index: -1}
}

// How many digits the number has when it is written out with no exponent, its sign and its point
// aside.
func (d Decimal) length() int64 {
	digits := max(int64(len(d.digits)), 1)
	if d.exponent < 0 {
		return max(digits, 1-d.exponent)
	}
	return digits + d.exponent
}

// Appends a decimal that has no digit after its point, as an integer written out.
func (d Decimal) appendInteger(b []byte) []byte {
	if d.digits == "" {
		return append(b, '0')
	}
	if d.negative {
		b = append(b, '-')
	}
	b = append(b, d.digits...)
	for range d.exponent {
		b = append(b, '0')
	}
	return b
}

// The digits without their last n, where those are all zeros.
func (d Decimal) dividedByTen(n int64) (string, bool) {
	if d.digits == "" {
		return "", true
	}
	if n >= int64(len(d.digits)) {
		return "", false
	}
	end := len(d.digits) - int(n)
	return d.digits[:end], strings.Trim(d.digits[end:], "0") == ""
}

// Whether the decimal is a whole number of steps, for a step above zero. It writes out no power of
// ten, so an exponent of any size costs little, and makes nothing where the two unscaled values
// have 19 digits or fewer.
func (d Decimal) isMultipleOf(step Decimal) bool {
	if n, ok := uint64Of(d.digits); ok {
		if multiple, ok := multiple64(n, d.exponent, step); ok {
			return multiple
		}
	}
	digits, power := d.digits, d.exponent-step.exponent
	if power < 0 {
		var ok bool
		if digits, ok = d.dividedByTen(-power); !ok {
			return false
		}
		power = 0
	}
	modulus := integerOf(step.digits)
	tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(power), modulus)
	rest := integerOf(digits)
	return rest.Mod(rest.Mul(rest, tens), modulus).Sign() == 0
}

// The value of at most 19 decimal digits, and false of more. It makes nothing.
func uint64Of(digits string) (uint64, bool) {
	if len(digits) > 19 {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(digits); i++ {
		n = n*10 + uint64(digits[i]-'0')
	}
	return n, true
}

// Whether n × 10^e is a whole number of a step above zero, and false in ok where the step's
// unscaled value has more than 19 digits. It makes nothing.
func multiple64(n uint64, e int64, step Decimal) (multiple, ok bool) {
	m, ok := uint64Of(step.digits)
	if !ok {
		return false, false
	}
	if n == 0 {
		return true, true
	}
	// n × 10^e over m × 10^k is whole where m × 10^(k-e) divides n, or m divides n × 10^(e-k).
	power := e - step.exponent
	if power < 0 {
		if power < -19 {
			return false, true // n has fewer than 20 digits, and is no multiple of 10^20.
		}
		tens := pow10[-power]
		if n%tens != 0 {
			return false, true
		}
		return (n/tens)%m == 0, true
	}
	// n × 10^power mod m, by squaring 10 modulo m; Rem64 reduces each product.
	rest, base := n%m, uint64(10)
	for ; power > 0; power >>= 1 {
		if power&1 == 1 {
			hi, lo := bits.Mul64(rest, base)
			rest = bits.Rem64(hi, lo, m)
		}
		hi, lo := bits.Mul64(base, base)
		base = bits.Rem64(hi, lo, m)
	}
	return rest == 0, true
}

func integerOf(digits string) *big.Int {
	value := new(big.Int)
	if digits != "" {
		// A copy, for the reason that Form.writtenInteger has.
		value.SetString(strings.Clone(digits), 10)
	}
	return value
}
