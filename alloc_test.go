package number_test

import (
	"math"
	"math/big"
	"strings"
	"testing"

	number "ltr8.io/number"
)

// What each read, check and write allocates, held to the README's table.
func TestWhatAllocates(t *testing.T) {
	bounded, _ := number.NewIntegerFormat(number.IntegerOptions{Min: decimal(-1000), Max: decimal(1000),
		MultipleOf: decimal(7), Size: &number.IntegerSize{Bits: 16, Signed: true}})
	decimals, _ := number.NewDecimalFormat(number.DecimalOptions{Min: decimal(-1000), Max: decimal(1000)})
	floats, _ := number.NewFloatFormat(number.FloatOptions{Min: decimal(-1000), Max: decimal(1000)})
	long := strings.Repeat("1", 200)
	short, _ := number.NewFloatFormat(number.FloatOptions{MaxLength: figure(3)})
	for _, c := range []struct {
		name string
		want float64
		f    func()
	}{
		// Of a text refused, nothing.
		{"Valid of a text refused", 0, func() { number.StandardInteger.Valid("1x") }},
		{"Valid of a long text refused", 0, func() { number.StandardInteger.Valid(long) }},
		{"ValidBytes of a text refused", 0, func() { number.StandardInteger.ValidBytes(octetsRefused, 0, 2) }},
		{"TryParseInt64 of a text refused", 0, func() { number.StandardInteger.TryParseInt64("1.5") }},
		{"TryParse of a float refused", 0, func() { number.StandardFloat.TryParse("1e999") }},
		{"TryParse of a decimal refused", 0, func() { decimals.TryParse("1e6145") }},
		{"Valid of a complex refused", 0, func() { number.StandardComplex.Valid("1+2") }},
		{"Valid of a rational refused", 0, func() { number.StandardRational.Valid("1/0") }},
		{"Parse refused, the library's refusal", 1, func() { number.StandardInteger.ParseInt64("1x") }},
		// Of a text read, nothing of a value of 64 bits.
		{"Valid of an integer read", 0, func() { number.StandardInteger.Valid("-12345") }},
		{"ParseInt64 under a size, bounds and a step", 0, func() { bounded.ParseInt64("-693") }},
		{"ParseUint64", 0, func() { number.StandardInteger.ParseUint64("18446744073709551615") }},
		{"ParseInt64Bytes", 0, func() { number.StandardInteger.ParseInt64Bytes(octetsRead, 0, 5) }},
		{"Parse of a float", 0, func() { number.StandardFloat.Parse("1.25e-7") }},
		{"Parse of a float under bounds", 0, func() { floats.Parse("-999.5") }},
		{"Valid of a decimal under bounds", 0, func() { decimals.Valid("-999.5") }},
		{"Valid of a complex", 0, func() { number.StandardComplex.Valid("1.5e3-2.25i") }},
		{"Valid of a rational", 0, func() { number.StandardRational.Valid("-3/4") }},
		// The checks and the writes.
		{"WritableInt64", 0, func() { bounded.WritableInt64(-693) }},
		{"WritableUint64", 0, func() { number.StandardInteger.WritableUint64(math.MaxUint64) }},
		{"Writable of a big.Int of 64 bits", 0, func() { number.StandardInteger.Writable(big64) }},
		{"Writable of a float", 0, func() { floats.Writable(-999.5) }},
		{"Writable of a decimal", 0, func() { decimals.Writable(aDecimal) }},
		{"WritableParts", 0, func() { number.StandardComplex.WritableParts(aDecimal, aDecimal) }},
		{"WritableTerms", 0, func() { number.StandardRational.WritableTerms(big64, big64) }},
		{"AppendInt64", 0, func() { number.StandardInteger.AppendInt64(buffer[:0], -693) }},
		{"Append of a float", 0, func() { number.StandardFloat.Append(buffer[:0], 1.25e-7) }},
		{"Append of a decimal", 0, func() { decimals.Append(buffer[:0], aDecimal) }},
		{"AppendInt64 refused", 1, func() { bounded.AppendInt64(buffer[:0], 1001) }},
		{"ValidBytes of a text read", 0, func() { number.StandardFloat.ValidBytes(octetsFloat, 0, 3) }},
		{"Parse of a float of 40 digits", 0, func() { number.StandardFloat.Parse(fortyDigits) }},
		{"ParseBytes of a float of 40 digits, its digits", 1, func() { number.StandardFloat.ParseBytes(fortyOctets, 0, 40) }},
		{"Parse of a decimal, its digits", 1, func() { decimals.Parse("-999.5") }},
		{"Parse of an integer, its big.Int", 2, func() { number.StandardInteger.Parse("1234") }},
		{"Writable of a big.Int past 64 bits", 0, func() { number.StandardInteger.Writable(big100) }},
		{"a read refused through a caller's refusal", 0, func() { quietInteger.ParseInt64("12345") }},
		{"a read of octets refused through a caller's refusal, their string", 1, func() { quietInteger.ParseInt64Bytes(octetsLong, 0, 5) }},
		{"a write refused through a caller's refusal, its text", 2, func() { quietInteger.AppendInt64(buffer[:0], 10000) }},
		{"a write refused for its length through a caller's refusal", 0, func() { quietInteger.AppendInt64(buffer[:0], -12345) }},
		{"a float's write refused", 1, func() { floats.Append(buffer[:0], 1001) }},
		{"a float's write refused for its length", 1, func() { short.Append(buffer[:0], 1.25) }},
	} {
		if got := testing.AllocsPerRun(100, c.f); got != c.want {
			t.Errorf("%s: %v allocations, want %v", c.name, got, c.want)
		}
	}
}

// A caller's refusal that answers one error, and makes nothing.
type quietRead struct{}

func (quietRead) Syntax(string, int, int, *number.IntegerFormat, number.Reason, int) error {
	return errHeld
}
func (quietRead) Length(string, int, int, *number.IntegerFormat, number.Constraint, int64, int64) error {
	return errHeld
}
func (quietRead) Size(string, int, int, *number.IntegerFormat, int64, bool) error { return errHeld }
func (quietRead) Constraint(string, int, int, *number.IntegerFormat, number.Constraint) error {
	return errHeld
}
func (quietRead) Limit(string, int, int, *number.IntegerFormat, number.Limit, int64, int) error {
	return errHeld
}

type quietWrite struct{}

func (quietWrite) Syntax(string, *number.IntegerFormat, number.Reason, int) error { return errHeld }
func (quietWrite) Length(*number.IntegerFormat, number.Constraint, int64, int64) error {
	return errHeld
}
func (quietWrite) Size(string, *number.IntegerFormat, int64, bool) error { return errHeld }
func (quietWrite) Constraint(string, *number.IntegerFormat, number.Constraint) error {
	return errHeld
}
func (quietWrite) Unwritable(*number.IntegerFormat, number.TextReason) error { return errHeld }

var quietInteger = must(number.NewIntegerFormat(number.IntegerOptions{MaxLength: figure(5),
	Max: decimal(9999), ReadRefusal: quietRead{}, WriteRefusal: quietWrite{}}))

var (
	fortyDigits   = strings.Repeat("1", 40)
	fortyOctets   = []byte(strings.Repeat("1", 40))
	octetsLong    = []byte("12345")
	big100        = new(big.Int).Lsh(big.NewInt(1), 100)
	octetsRefused = []byte("1x")
	octetsRead    = []byte("-1234")
	octetsFloat   = []byte("1.5")
	big64         = big.NewInt(math.MinInt64)
	aDecimal      = number.NewDecimal(-9995, -1)
	buffer        = make([]byte, 0, 64)
)
