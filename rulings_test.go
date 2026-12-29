package number_test

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"runtime"
	"strconv"
	"strings"
	"testing"

	number "ltr8.io/number"
)

// A decimal and a float take a size, judge it where the format is made as an integer does, and
// read and write as with none.
func TestADecimalAndAFloatTakeASize(t *testing.T) {
	unsigned8 := &number.IntegerSize{Bits: 8}
	decimals := must(number.NewDecimalFormat(number.DecimalOptions{Size: unsigned8}))
	floats := must(number.NewFloatFormat(number.FloatOptions{Size: unsigned8}))
	singles := must(number.NewFloatFormat(number.FloatOptions{Size: unsigned8, Width: number.WidthBinary32}))
	hex := must(number.NewFloatFormat(number.FloatOptions{Size: unsigned8, AllowHexFloats: true}))
	for _, text := range []string{"300", "-1", "1e9", "0.5"} {
		if _, err := decimals.Parse(text); err != nil {
			t.Errorf("the decimal of %q: %v", text, err)
		}
		if _, err := floats.Parse(text); err != nil {
			t.Errorf("the float of %q: %v", text, err)
		}
		if _, err := singles.ParseFloat32(text); err != nil {
			t.Errorf("the float32 of %q: %v", text, err)
		}
	}
	if v, err := hex.Parse("0x1p9"); err != nil || v != 512 {
		t.Errorf("the hexadecimal float under a size: %v, %v", v, err)
	}
	if got, err := decimals.Append(nil, number.NewDecimal(-3, 2)); err != nil || string(got) != "-3e+2" {
		t.Errorf("the decimal written under a size: %q, %v", got, err)
	}
	if got, err := floats.Append(nil, 1e300); err != nil || string(got) != "1e+300" {
		t.Errorf("the float written under a size: %q, %v", got, err)
	}
	special := must(number.NewFloatFormat(number.FloatOptions{Size: unsigned8, AllowSpecialValues: true}))
	if v, err := special.Parse(".nan"); err != nil || !math.IsNaN(v) {
		t.Errorf("a NaN under a size alone: %v, %v", v, err)
	}

	makesNone := map[string]struct {
		size  number.IntegerSize
		lower *number.Decimal
		upper *number.Decimal
		step  *number.Decimal
	}{
		"bits of 0":              {size: number.IntegerSize{}},
		"bits past the ceiling":  {size: number.IntegerSize{Bits: number.MaxSizeBits + 1, Signed: true}},
		"a min below the size":   {size: *unsigned8, lower: decimal(-1)},
		"a max above the size":   {size: *unsigned8, upper: decimal(256)},
		"no multiple within":     {size: *unsigned8, lower: decimal(201), step: decimal(100)},
		"no multiple of 256":     {size: *unsigned8, lower: decimal(1), step: decimal(256)},
		"a max of 2.56e2":        {size: *unsigned8, upper: boundOf("2.56e2")},
		"no value below 0":       {size: *unsigned8, upper: boundOf("-0.5")},
		"bits of 3,402, signed":  {size: number.IntegerSize{Bits: 3402, Signed: true}},
		"bits of 3,402 unsigned": {size: number.IntegerSize{Bits: 3402}},
	}
	for name, o := range makesNone {
		size := o.size
		if _, err := number.NewDecimalFormat(number.DecimalOptions{Size: &size, Min: o.lower, Max: o.upper,
			MultipleOf: o.step}); err == nil {
			t.Errorf("%s: a decimal format is made", name)
		}
		for _, width := range []number.Width{number.WidthBinary64, number.WidthBinary32} {
			if _, err := number.NewFloatFormat(number.FloatOptions{Size: &size, Min: o.lower, Max: o.upper,
				MultipleOf: o.step, Width: width}); err == nil {
				t.Errorf("%s: a float format of width %d is made", name, width)
			}
		}
	}
	// A float's bounds are judged as they round: both of these are 1, which a size of 8 bits holds.
	if _, err := number.NewFloatFormat(number.FloatOptions{Size: unsigned8,
		Min: boundOf("1.00000000000000000002"), Max: boundOf("1.00000000000000000001")}); err != nil {
		t.Errorf("a float's bounds that round to one value under a size: %v", err)
	}
	if _, err := number.NewDecimalFormat(number.DecimalOptions{Size: unsigned8,
		Min: boundOf("1.00000000000000000002"), Max: boundOf("1.00000000000000000001")}); err == nil {
		t.Error("a decimal's bounds are judged as they are, and these leave no value")
	}
	// A size past every float's ends leaves every float within it.
	if _, err := number.NewFloatFormat(number.FloatOptions{Size: &number.IntegerSize{Bits: number.MaxSizeBits},
		MultipleOf: decimal(3)}); err != nil {
		t.Errorf("the ceiling's size and a step: %v", err)
	}
}

func boundOf(text string) *number.Decimal {
	d := must(number.StandardDecimal.Parse(text))
	return &d
}

// A format of AllowHexFloats reads a hexadecimal float beside a number: a text that opens with "0x"
// after its sign is read as one and refused as one. It reads an infinity where it reads one, and a
// hexadecimal text that overflows reads as one there. Every write is of a number.
func TestAHexadecimalFloatIsReadBesideANumber(t *testing.T) {
	plain := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true}))
	for text, want := range map[string]float64{"0x1.8p3": 12, "-0x1p-1": -0.5, "1.5": 1.5, "15": 15, "-0": math.Copysign(0, -1)} {
		if v, err := plain.Parse(text); err != nil || v != want || math.Signbit(v) != math.Signbit(want) {
			t.Errorf("%q: %v, %v", text, v, err)
		}
	}
	for text, want := range map[string]struct {
		reason number.Reason
		index  int
	}{
		"0x1":     {number.ReasonEnd, 3},
		"0x1.8":   {number.ReasonEnd, 5},
		"+0x1p0":  {number.ReasonCharacter, 0},
		"0X1p0":   {number.ReasonCharacter, 1},
		"00x1p0":  {number.ReasonCharacter, 1},
		"0x1e3":   {number.ReasonEnd, 5},
		".inf":    {number.ReasonInfinity, 0},
		"0x.infp": {number.ReasonCharacter, 3},
	} {
		if _, err := plain.Parse(text); !isSyntax(err, want.reason, want.index) {
			t.Errorf("%q: %v, want %s at %d", text, err, want.reason, want.index)
		}
	}
	// A text that opens with "0x" is a hexadecimal float whatever AllowRadixPrefixes is.
	prefixed := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, AllowRadixPrefixes: true}))
	if _, err := prefixed.Parse("0xFF"); !isSyntax(err, number.ReasonEnd, 4) {
		t.Errorf("0xFF under both switches: %v", err)
	}
	if v, err := prefixed.Parse("0b101"); err != nil || v != 5 {
		t.Errorf("0b101 under both switches: %v, %v", v, err)
	}
	// The p of a hexadecimal float is no exponent of a number.
	noExponent := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, RefuseExponent: true}))
	if v, err := noExponent.Parse("0x1p3"); err != nil || v != 8 {
		t.Errorf("0x1p3 under RefuseExponent: %v, %v", v, err)
	}
	if _, err := noExponent.Parse("1e3"); !isSyntax(err, number.ReasonCharacter, 1) {
		t.Errorf("1e3 under RefuseExponent: %v", err)
	}

	special := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, AllowSpecialValues: true}))
	refusing := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, AllowSpecialValues: true,
		RefuseOverflow: true}))
	single := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, AllowSpecialValues: true,
		Width: number.WidthBinary32}))
	for _, text := range []string{"0x1p1024", "1e999", "0x1.fffffffffffff8p1023"} {
		if v, err := special.Parse(text); err != nil || !math.IsInf(v, 1) {
			t.Errorf("%q with the special values: %v, %v", text, v, err)
		}
		if v, err := special.Parse("-" + text); err != nil || !math.IsInf(v, -1) {
			t.Errorf("-%q with the special values: %v, %v", text, v, err)
		}
		for name, f := range map[string]*number.FloatFormat{"no special value": plain, "RefuseOverflow": refusing} {
			_, err := f.Parse(text)
			if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok ||
				refusal.Constraint != number.ConstraintRefuseOverflow {
				t.Errorf("%q under %s: %v", text, name, err)
			}
		}
	}
	if v, err := single.ParseFloat32("0x1p128"); err != nil || !math.IsInf(float64(v), 1) {
		t.Errorf("0x1p128 to binary32 with the special values: %v, %v", v, err)
	}
	if v, err := special.Parse(".inf"); err != nil || !math.IsInf(v, 1) {
		t.Errorf(".inf with the special values: %v, %v", v, err)
	}
	bounded := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true, AllowSpecialValues: true,
		Max: decimal(10)}))
	if _, err := bounded.Parse("0x1p1100"); !hasConstraint(err, number.ConstraintMax) {
		t.Errorf("0x1p1100 under a max read as an infinity: %v", err)
	}
	if _, err := plain.Parse("0x1p1100"); !hasConstraint(err, number.ConstraintRefuseOverflow) {
		t.Errorf("0x1p1100 with no special value: %v", err)
	}

	// Whatever the switches, a write is of a number, and its own read reads it back.
	for _, f := range []*number.FloatFormat{plain, special, refusing, single, prefixed, noExponent} {
		for _, v := range []float64{12, 0.1, 1e21, 5e-324, math.MaxFloat64, -0.5} {
			if f.Width() == number.WidthBinary32 {
				if v = float64(float32(v)); math.IsInf(v, 0) {
					v = math.MaxFloat32
				}
			}
			written, err := f.Append(nil, v)
			if f.RefuseExponent() && hasConstraint(err, number.ConstraintMaxLength) && (v < 1e-6 || v > 1e127) {
				continue // Its digits written out are past the length.
			}
			if err != nil {
				t.Errorf("%v: %v", v, err)
				continue
			}
			if want := must(number.StandardFloat.Append(nil, v)); f.RefuseExponent() == false &&
				f.Width() == number.WidthBinary64 && string(written) != string(want) {
				t.Errorf("%v is written %q, and %q with no switch", v, written, want)
			}
			if back, err := f.Parse(string(written)); err != nil || back != v {
				t.Errorf("%q reads back as %v, %v", written, back, err)
			}
		}
	}
	if got := must(plain.Append(nil, 12)); string(got) != "12" {
		t.Errorf("12 is written %q", got)
	}
}

func hasConstraint(err error, c number.Constraint) bool {
	refusal, ok := errors.AsType[*number.ConstraintError](err)
	return ok && refusal.Constraint == c
}

// A DecimalWriter refuses a text longer than 2^29 - 24 code points before it builds any of it, as a
// length constraint of the text's length and that figure, and writes one of that length.
func TestADecimalWriterRefusesATextPastItsLimit(t *testing.T) {
	const limit = 1<<29 - 24
	w := must(number.NewDecimalWriter(number.DecimalWriterOptions{}))
	for name, c := range map[string]struct {
		at, past number.Decimal
	}{
		"a positive exponent": {number.NewDecimal(1, limit-1), number.NewDecimal(1, limit)},
		"a negative one":      {number.NewDecimal(-1, -(limit - 3)), number.NewDecimal(-1, -(limit - 2))},
		"digits and zeros":    {number.NewDecimal(-12345, limit-6), number.NewDecimal(-12345, limit-5)},
	} {
		if !w.Writable(c.at) {
			t.Errorf("%s: the text at the limit is not writable", name)
		}
		if w.Writable(c.past) {
			t.Errorf("%s: the text past the limit is writable", name)
		}
		var err error
		dst := []byte("x")
		var got []byte
		grown := allocated(func() { got, err = w.Append(dst, c.past) })
		refusal, ok := errors.AsType[*number.ConstraintError](err)
		if !ok || refusal.Constraint != number.ConstraintMaxLength || refusal.Count != limit+1 ||
			refusal.Bound != limit || refusal.Digits || string(got) != "x" {
			t.Errorf("%s: %v, %q", name, err, got)
		}
		if grown > 1<<16 {
			t.Errorf("%s: the refusal allocated %d bytes", name, grown)
		}
	}
	if math.MaxInt == math.MaxInt32 || testing.Short() {
		return // The text at the limit is half a gigabyte.
	}
	var got []byte
	var err error
	grown := allocated(func() { got, err = w.Append(nil, number.NewDecimal(-1, -(limit-3))) })
	if err != nil || len(got) != limit || string(got[:4]) != "-0.0" || got[len(got)-1] != '1' {
		t.Errorf("the text at the limit: %d octets, %v", len(got), err)
	}
	if grown > 2*limit {
		t.Errorf("the text at the limit allocated %d bytes", grown)
	}
}

// allocated is the bytes that f allocates on the heap.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A decimal's refused write counts the text it would have written, of an exponent of any number of
// digits, with no exponent and with one.
func TestADecimalsRefusedWriteCountsItsText(t *testing.T) {
	for _, plain := range []bool{false, true} {
		short := must(number.NewDecimalFormat(number.DecimalOptions{MaxLength: figure(1), RefuseExponent: plain}))
		long := must(number.NewDecimalFormat(number.DecimalOptions{MaxLength: figure(number.MaxLengthLimit),
			RefuseExponent: plain}))
		for _, d := range []number.Decimal{number.NewDecimal(1, 9), number.NewDecimal(1, 10),
			number.NewDecimal(1, 11), number.NewDecimal(-1, 99), number.NewDecimal(1, 100),
			number.NewDecimal(15, -11), number.NewDecimal(-12345, -20), number.NewDecimal(7, 999),
			number.NewDecimal(7, 1000), number.NewDecimal(1, 6144), number.NewDecimal(0, -6176),
			number.NewDecimal(-25, -7), number.NewDecimal(25, -6)} {
			written, err := long.Append(nil, d)
			if err != nil {
				continue // Past the longest length, or past decimal128's exponents.
			}
			_, err = short.Append(nil, d)
			if len(written) == 1 {
				if err != nil {
					t.Errorf("%v, of one code point: %v", d, err)
				}
				continue
			}
			if !hasCount(err, int64(len(written))) {
				t.Errorf("%v, plain %v, is %q: %v", d, plain, written, err)
			}
		}
	}
}

// A step is judged of a value of any number of digits as math/big judges it, of a text read and of
// a decimal written: of 19 digits and fewer in 64 bits, and of more through math/big.
func TestAStepIsJudgedOfEveryNumberOfDigits(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 21))
	for range 3000 {
		digits := 1 + r.IntN(24)
		text := strconv.Itoa(1 + r.IntN(9))
		for range digits - 1 {
			text += strconv.Itoa(r.IntN(10))
		}
		if r.IntN(3) == 0 {
			text += strings.Repeat("0", r.IntN(4))
		}
		if r.IntN(3) == 0 && len(text) > 1 {
			text = text[:len(text)/2] + "." + text[len(text)/2:]
		}
		step := strconv.FormatUint(1+r.Uint64N(1<<uint(1+r.IntN(62))), 10)
		if r.IntN(2) == 0 {
			step = "0." + strings.Repeat("0", r.IntN(3)) + step
		}
		value, _ := new(big.Rat).SetString(text)
		size, _ := new(big.Rat).SetString(step)
		want := new(big.Rat).Quo(value, size).IsInt()
		f := must(number.NewDecimalFormat(number.DecimalOptions{MultipleOf: boundOf(step)}))
		if got := f.Valid(text); got != want {
			t.Fatalf("%s under a step of %s: %v, want %v", text, step, got, want)
		}
		if got := f.Writable(must(number.StandardDecimal.Parse(text))); got != want {
			t.Fatalf("%s written under a step of %s: %v, want %v", text, step, got, want)
		}
	}
}
