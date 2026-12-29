package number_test

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"runtime"
	"slices"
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
	if v, err := number.ParseHexFloat(floats, "0x1p9"); err != nil || v != 512 {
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

// A float format reads a hexadecimal float by ParseHexFloat and the functions beside it, under its
// own options, and its methods read a number alone. The hexadecimal read holds no special value and
// reads no infinity. Every write is of a number.
func TestAHexadecimalFloatIsReadByARead(t *testing.T) {
	plain := number.StandardFloat
	for text, want := range map[string]float64{"0x1.8p3": 12, "-0x1p-1": -0.5, "0x.8p1": 1, "-0x0p0": math.Copysign(0, -1)} {
		if v, err := number.ParseHexFloat(plain, text); err != nil || v != want || math.Signbit(v) != math.Signbit(want) {
			t.Errorf("%q: %v, %v", text, v, err)
		}
	}
	refusedAt := func(f *number.FloatFormat, text string, reason number.Reason, index int) {
		t.Helper()
		if _, err := number.ParseHexFloat(f, text); !isSyntax(err, reason, index) {
			t.Errorf("%q: %v, want %s at %d", text, err, reason, index)
		}
	}
	for text, want := range map[string]struct {
		reason number.Reason
		index  int
	}{
		"1.5":     {number.ReasonCharacter, 0},
		"15":      {number.ReasonCharacter, 0},
		"-1":      {number.ReasonCharacter, 1},
		"0":       {number.ReasonEnd, 1},
		"0x1":     {number.ReasonEnd, 3},
		"0x1.8":   {number.ReasonEnd, 5},
		"+0x1p0":  {number.ReasonCharacter, 0},
		"0X1p0":   {number.ReasonCharacter, 1},
		"00x1p0":  {number.ReasonCharacter, 1},
		"0x1e3":   {number.ReasonEnd, 5},
		".inf":    {number.ReasonInfinity, 0},
		"-.inf":   {number.ReasonInfinity, 0},
		".nan":    {number.ReasonNaN, 0},
		"0x.infp": {number.ReasonCharacter, 3},
	} {
		refusedAt(plain, text, want.reason, want.index)
	}
	// The format's methods read no hexadecimal float, and under AllowRadixPrefixes a based integer.
	if _, err := plain.Parse("0x1p3"); !isSyntax(err, number.ReasonCharacter, 1) {
		t.Errorf("Parse of 0x1p3: %v", err)
	}
	prefixed := must(number.NewFloatFormat(number.FloatOptions{AllowRadixPrefixes: true}))
	if v, err := prefixed.Parse("0x1F"); err != nil || v != 31 {
		t.Errorf("0x1F under AllowRadixPrefixes: %v, %v", v, err)
	}
	refusedAt(prefixed, "0x1F", number.ReasonEnd, 4)
	// The format's switches of the text are the hexadecimal read's too.
	plus := must(number.NewFloatFormat(number.FloatOptions{AllowPlusSign: true, AllowSeparators: true}))
	if v, err := number.ParseHexFloat(plus, "+0x1_0p0"); err != nil || v != 16 {
		t.Errorf("+0x1_0p0 under AllowPlusSign and AllowSeparators: %v, %v", v, err)
	}
	// The p of a hexadecimal float is no exponent of a number.
	noExponent := must(number.NewFloatFormat(number.FloatOptions{RefuseExponent: true}))
	if v, err := number.ParseHexFloat(noExponent, "0x1p3"); err != nil || v != 8 {
		t.Errorf("0x1p3 under RefuseExponent: %v, %v", v, err)
	}

	// A special value whole is SPECIAL_VALUE at its start under the switch, and an overflow is
	// refused under every option.
	special := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true}))
	refusing := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true, RefuseOverflow: true}))
	single := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true, Width: number.WidthBinary32}))
	for _, text := range []string{".inf", "-.inf", ".nan", ".infinity"} {
		refusedAt(special, text, number.ReasonSpecialValue, 0)
	}
	refusedAt(special, "-.nan", number.ReasonCharacter, 1)
	for _, text := range []string{"0x1p1024", "-0x1p1024", "0x1.fffffffffffff8p1023"} {
		for name, f := range map[string]*number.FloatFormat{"no special value": plain, "the special values": special,
			"RefuseOverflow": refusing} {
			if _, err := number.ParseHexFloat(f, text); !hasConstraint(err, number.ConstraintRefuseOverflow) {
				t.Errorf("%q under %s: %v", text, name, err)
			}
		}
	}
	if v, err := special.Parse("1e999"); err != nil || !math.IsInf(v, 1) {
		t.Errorf("1e999 by Parse with the special values: %v, %v", v, err)
	}
	if _, err := number.ParseHexFloat32(single, "0x1p128"); !hasConstraint(err, number.ConstraintRefuseOverflow) {
		t.Errorf("0x1p128 to binary32 with the special values: %v", err)
	}
	bounded := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true, Max: decimal(10)}))
	if _, err := number.ParseHexFloat(bounded, "0x1p1100"); !hasConstraint(err, number.ConstraintRefuseOverflow) {
		t.Errorf("0x1p1100 under a max: %v", err)
	}
	if _, err := number.ParseHexFloat(bounded, "0x1p4"); !hasConstraint(err, number.ConstraintMax) {
		t.Errorf("0x1p4 under a max of 10: %v", err)
	}
	stepped := must(number.NewFloatFormat(number.FloatOptions{MultipleOf: boundOf("0.25"), MaxLength: figure(8)}))
	if _, err := number.ParseHexFloat(stepped, "0x1.4p0"); err != nil {
		t.Errorf("0x1.4p0 by a step of 0.25: %v", err)
	}
	if _, err := number.ParseHexFloat(stepped, "0x1.1p0"); !hasConstraint(err, number.ConstraintMultipleOf) {
		t.Errorf("0x1.1p0 by a step of 0.25: %v", err)
	}
	if _, err := number.ParseHexFloat(stepped, "0x1.400p0"); !hasConstraint(err, number.ConstraintMaxLength) {
		t.Errorf("0x1.400p0 past a MaxLength of 8: %v", err)
	}

	// The width is the format's: a float32 of binary64 that no float32 holds is a limit.
	if v, err := number.ParseHexFloat(single, "0x1.000001p0"); err != nil || v != 1 {
		t.Errorf("0x1.000001p0 to binary32: %v, %v", v, err)
	}
	if v, err := number.ParseHexFloat32(single, "0x1p-149"); err != nil || v != math.SmallestNonzeroFloat32 {
		t.Errorf("0x1p-149 to a float32: %v, %v", v, err)
	}
	if _, err := number.ParseHexFloat32(plain, "0x1.000001p0"); err == nil {
		t.Error("0x1.000001p0 to a float32 of binary64 is read")
	} else if e, ok := errors.AsType[*number.LimitError](err); !ok || e.Limit != number.LimitWidth || e.Index != 0 {
		t.Errorf("0x1.000001p0 to a float32 of binary64: %v", err)
	}
	if _, err := number.ParseHexFloat32Range(plain, "é-0x1.000001p0", 2, 15); err == nil {
		t.Error("-0x1.000001p0 to a float32 of binary64 is read")
	} else if e, ok := errors.AsType[*number.LimitError](err); !ok || e.Limit != number.LimitWidth || e.Index != 2 {
		t.Errorf("-0x1.000001p0 of a range to a float32 of binary64: %v", err)
	}

	// Every form answers as the whole text does, and the check and the quiet read with it.
	padded, octets := "é0x1p1é", []byte("é0x1p1é")
	from, to := len("é"), len("é0x1p1")
	v1, e1 := number.ParseHexFloatRange(plain, padded, from, to)
	v2, e2 := number.ParseHexFloatBytes(plain, octets, from, to)
	s1, e3 := number.ParseHexFloat32Range(single, padded, from, to)
	s2, e4 := number.ParseHexFloat32Bytes(single, octets, from, to)
	if v1 != 2 || v2 != 2 || s1 != 2 || s2 != 2 || errors.Join(e1, e2, e3, e4) != nil {
		t.Errorf("the ranges: %v %v %v %v, %v", v1, v2, s1, s2, errors.Join(e1, e2, e3, e4))
	}
	if !number.ValidHexFloat(plain, "0x1p1") || !number.ValidHexFloatRange(plain, padded, from, to) ||
		!number.ValidHexFloatBytes(plain, octets, from, to) || number.ValidHexFloat(plain, "1") ||
		number.ValidHexFloatRange(plain, padded, 0, to) || number.ValidHexFloatBytes(plain, octets, 0, to) {
		t.Error("the checks")
	}
	for name, ok := range map[string]bool{
		"TryParseHexFloat":        second(number.TryParseHexFloat(plain, "0x1p1")),
		"TryParseHexFloatRange":   second(number.TryParseHexFloatRange(plain, padded, from, to)),
		"TryParseHexFloatBytes":   second(number.TryParseHexFloatBytes(plain, octets, from, to)),
		"TryParseHexFloat32":      second(number.TryParseHexFloat32(single, "0x1p1")),
		"TryParseHexFloat32Range": second(number.TryParseHexFloat32Range(single, padded, from, to)),
		"TryParseHexFloat32Bytes": second(number.TryParseHexFloat32Bytes(single, octets, from, to)),
	} {
		if !ok {
			t.Errorf("%s refuses 0x1p1", name)
		}
	}
	if _, ok := number.TryParseHexFloat(plain, "1"); ok {
		t.Error("TryParseHexFloat reads 1")
	}
	if _, ok := number.TryParseHexFloat32(plain, "0x1.000001p0"); ok {
		t.Error("TryParseHexFloat32 reads a float no float32 holds")
	}

	// A caller's refusal is handed the hexadecimal read's refusals, and its error is answered.
	var handed []string
	caller := must(number.NewFloatFormat(number.FloatOptions{ReadRefusal: hexRead{&handed}, Max: decimal(1)}))
	for _, text := range []string{"1.5", "0x1p1", "0x1p1024"} {
		if _, err := number.ParseHexFloatRange(caller, "é"+text, len("é"), len("é")+len(text)); err == nil ||
			err.Error() != "the caller's" {
			t.Errorf("%q: %v", text, err)
		}
	}
	if want := []string{"Syntax CHARACTER 2", "Constraint Max", "Constraint RefuseOverflow"}; !slices.Equal(handed, want) {
		t.Errorf("handed %q, want %q", handed, want)
	}

	// The zero format, and a nil one, panic, with a message that names what makes a format.
	for _, f := range []*number.FloatFormat{{}, nil} {
		func() {
			defer func() {
				if message := fmt.Sprint(recover()); !strings.Contains(message, "NewFloatFormat") {
					t.Errorf("a zero format: %s", message)
				}
			}()
			number.ParseHexFloat(f, "0x1p0")
		}()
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
			if strings.ContainsAny(string(written), "xp") {
				t.Errorf("%v is written %q", v, written)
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
}

// hexRead is a caller's refusal of a float's read that notes what it is handed.
type hexRead struct{ handed *[]string }

func (r hexRead) note(s string) error {
	*r.handed = append(*r.handed, s)
	return errors.New("the caller's")
}
func (r hexRead) Syntax(_ string, _, _ int, _ *number.FloatFormat, reason number.Reason, index int) error {
	return r.note(fmt.Sprintf("Syntax %s %d", reason, index))
}
func (r hexRead) Length(_ string, _, _ int, _ *number.FloatFormat, c number.Constraint, _, _ int64) error {
	return r.note(fmt.Sprintf("Length %s", c))
}
func (r hexRead) Constraint(_ string, _, _ int, _ *number.FloatFormat, c number.Constraint) error {
	return r.note(fmt.Sprintf("Constraint %s", c))
}
func (r hexRead) Limit(_ string, _, _ int, _ *number.FloatFormat, l number.Limit, _ int64, _ int) error {
	return r.note(fmt.Sprintf("Limit %s", l))
}

func hasConstraint(err error, c number.Constraint) bool {
	refusal, ok := errors.AsType[*number.ConstraintError](err)
	return ok && refusal.Constraint == c
}

// A DecimalWriter refuses a text longer than 2^29 - 24 code points before it builds any of it, by
// a plain error of no refusal type of the library, since no option moves the figure, and writes one
// of that length.
func TestADecimalWriterRefusesATextPastItsLimit(t *testing.T) {
	const limit = 1<<29 - 24
	w := must(number.NewDecimalWriter(number.DecimalWriterOptions{}))
	for name, c := range map[string]struct {
		at, past number.Decimal
	}{
		"a positive exponent": {number.NewDecimal(1, limit-1), number.NewDecimal(1, limit)},
		"a negative one":      {number.NewDecimal(-1, -(limit - 3)), number.NewDecimal(-1, -(limit - 2))},
		"digits and zeros":    {number.NewDecimal(-12345, limit-6), number.NewDecimal(-12345, limit-5)},
		"a vast exponent":     {number.NewDecimal(7, limit-1), number.NewDecimal(7, math.MaxInt32)},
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
		count := strconv.FormatInt(limit+1, 10)
		if name == "a vast exponent" {
			count = strconv.FormatInt(math.MaxInt32+1, 10)
		}
		_, constraint := errors.AsType[*number.ConstraintError](err)
		_, syntax := errors.AsType[*number.SyntaxError](err)
		_, limited := errors.AsType[*number.LimitError](err)
		if err == nil || constraint || syntax || limited || string(got) != "x" {
			t.Errorf("%s: %#v, %q", name, err, got)
		} else if message := err.Error(); !strings.Contains(message, " "+count+" ") ||
			!strings.Contains(message, " "+strconv.Itoa(limit)+" ") || strings.Contains(message, "12345") {
			t.Errorf("%s: %q holds no count %s and bound %d, or holds the value", name, message, count, limit)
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
	// The text once, and the zeros slices.Grow appends where the race detector is built in.
	bound := uint64(limit + 1<<16)
	if raced {
		bound *= 2
	}
	if grown > bound {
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
