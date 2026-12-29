package number_test

import (
	"math"
	"math/big"
	"strconv"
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
	steppedDecimal, _ := number.NewDecimalFormat(number.DecimalOptions{Max: &e30, MultipleOf: &half})
	steppedFloat, _ := number.NewFloatFormat(number.FloatOptions{Max: &e30, MultipleOf: &half})
	boundedBig, _ := number.NewIntegerFormat(number.IntegerOptions{Max: &e30})
	sizedBig, _ := number.NewIntegerFormat(number.IntegerOptions{Size: &number.IntegerSize{Bits: 100}})
	writer := must(number.NewDecimalWriter(number.DecimalWriterOptions{}))
	based := must(number.NewIntegerFormat(number.IntegerOptions{AllowRadixPrefixes: true}))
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
		// The checks of a value of 64 bits or fewer, and of one past them that nothing judges.
		{"Valid of an integer of 23 digits", 0, func() { number.StandardInteger.Valid(digits23) }},
		{"Valid of an integer of 30 digits", 0, func() { number.StandardInteger.Valid(digits30) }},
		{"Valid of a based integer of 80 bits", 0, func() { based.Valid("0x123456789abcdef01234") }},
		{"Valid of a decimal of 23 digits", 0, func() { number.StandardDecimal.Valid(digits23) }},
		{"Valid of a decimal under a step", 0, func() { steppedDecimal.Valid("1.5") }},
		{"Valid of a float under a step", 0, func() { steppedFloat.Valid("1.5") }},
		{"Writable of a decimal under a step", 0, func() { steppedDecimal.Writable(onePointFive) }},
		{"Writable of a float under a step", 0, func() { steppedFloat.Writable(1.5) }},
		{"Writable of a decimal of 1e200", 0, func() { number.StandardDecimal.Writable(e200) }},
		{"Writable of a decimal of 1e9999, refused", 0, func() { number.StandardDecimal.Writable(e9999) }},
		{"WritableParts of 1e200", 0, func() { number.StandardComplex.WritableParts(e200, e200) }},
		{"WritableParts of 1e9999, refused", 0, func() { number.StandardComplex.WritableParts(e9999, e9999) }},
		{"Writable of a DecimalWriter", 0, func() { writer.Writable(e9999) }},
		{"Writable of a DecimalWriter past its limit", 0, func() { writer.Writable(pastWriter) }},
		// What a check builds: a value past 64 bits that a size or a bound judges, a value of more
		// than 19 digits that a step judges, and the terms of a rational past 64 bits, which are
		// counted by their text.
		{"Valid of an integer of 23 digits under a bound", 5, func() { boundedBig.Valid(digits23) }},
		{"Valid of an integer of 30 digits under a bound", 5, func() { boundedBig.Valid(digits30) }},
		{"Valid of an integer of 23 digits under a size", 5, func() { sizedBig.Valid(digits23) }},
		{"Valid of a decimal of 23 digits under a step", 10.5, func() { steppedDecimal.Valid(digits23) }},
		{"Valid of a float of 23 digits under a step", 10.5, func() { steppedFloat.Valid(digits23) }},
		{"WritableTerms past 64 bits", termAllocations, func() { number.StandardRational.WritableTerms(big100, big100) }},
	} {
		// A figure with a half is either whole figure beside it: Go 1.26 makes one fewer.
		got := testing.AllocsPerRun(100, c.f)
		if got != c.want && math.Abs(got-c.want) != 0.5 {
			t.Errorf("%s: %v allocations, want %v", c.name, got, c.want)
		}
	}

	// A hexadecimal float under bounds and a size makes nothing, and under a step what math/big makes
	// to judge it, 4 to 18, whatever its value.
	hexBounded := must(number.NewFloatFormat(number.FloatOptions{Min: decimal(-1000), Max: decimal(1000),
		Size: &number.IntegerSize{Bits: 16, Signed: true}}))
	hexStepped := must(number.NewFloatFormat(number.FloatOptions{Max: &e30, MultipleOf: &half}))
	hexCents := must(number.NewFloatFormat(number.FloatOptions{MultipleOf: new(number.NewDecimal(1, -2))}))
	for _, text := range []string{"0x1.8p3", "0x1p-1", "0x1p0", "0x1.1p0", "0x1p60", "0x1.fffffffffffffp52", "0x1p-1074"} {
		reads := map[string]func(f *number.FloatFormat) func(){
			"ValidHexFloat":      func(f *number.FloatFormat) func() { return func() { number.ValidHexFloat(f, text) } },
			"ParseHexFloat":      func(f *number.FloatFormat) func() { return func() { number.ParseHexFloat(f, text) } },
			"TryParseHexFloat32": func(f *number.FloatFormat) func() { return func() { number.TryParseHexFloat32(f, text) } },
		}
		for name, read := range reads {
			if got := testing.AllocsPerRun(100, read(hexBounded)); got != 0 && !strings.HasPrefix(name, "Parse") {
				t.Errorf("%s of %s under bounds and a size: %v allocations, want 0", name, text, got)
			}
			for _, f := range []*number.FloatFormat{hexStepped, hexCents} {
				if got := testing.AllocsPerRun(100, read(f)); got < 4 || got > 18 {
					t.Errorf("%s of %s under a step: %v allocations, want 4 to 18", name, text, got)
				}
			}
		}
	}
	got := testing.AllocsPerRun(100, func() { number.ValidHexFloat(hexStepped, "0x1.8p3") })
	if want := hexStepAllocations; got != want && got != want-1 {
		t.Errorf("ValidHexFloat of 0x1.8p3 under a step of 0.5: %v allocations, want %v, or one fewer on Go 1.26",
			got, want)
	}
}

// What math/big makes to write a term of 101 bits as text: fewer words where a word has 32 bits.
var termAllocations = map[int]float64{64: 4, 32: 2}[strconv.IntSize]

// What math/big makes to judge 0x1.8p3 by a step of 0.5: more where a word has 32 bits.
var hexStepAllocations = map[int]float64{64: 12, 32: 14}[strconv.IntSize]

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
	half          = must(number.StandardDecimal.Parse("0.5"))
	e30           = must(number.StandardDecimal.Parse("1e30"))
	onePointFive  = number.NewDecimal(15, -1)
	e200          = number.NewDecimal(1, 200)
	e9999         = number.NewDecimal(1, 9999)
	pastWriter    = number.NewDecimal(1, 1<<29-24)
	digits23      = "12345678901234567890123"
	digits30      = strings.Repeat("9", 30)
	buffer        = make([]byte, 0, 64)
)
