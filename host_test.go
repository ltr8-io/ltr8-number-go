package number_test

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	number "ltr8.io/number"
)

// A refused write answers dst as it was given, and writes nothing into its spare capacity.
func TestARefusedWriteLeavesDstAsItIs(t *testing.T) {
	small, _ := number.NewIntegerFormat(number.IntegerOptions{MaxLength: figure(3), Max: decimal(100)})
	single, _ := number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32, Max: decimal(1)})
	decimals, _ := number.NewDecimalFormat(number.DecimalOptions{MaxLength: figure(4)})
	rationals, _ := number.NewRationalFormat(number.RationalOptions{MaxLength: figure(3)})
	complexes, _ := number.NewComplexFormat(number.ComplexOptions{MaxLength: figure(4)})
	for name, write := range map[string]func([]byte) ([]byte, error){
		"AppendInt64 past MaxLength": func(d []byte) ([]byte, error) { return small.AppendInt64(d, 1234) },
		"AppendInt64 past Max":       func(d []byte) ([]byte, error) { return small.AppendInt64(d, 101) },
		"AppendUint64":               func(d []byte) ([]byte, error) { return small.AppendUint64(d, math.MaxUint64) },
		"Append of a nil":            func(d []byte) ([]byte, error) { return small.Append(d, nil) },
		"Append of a float past Max": func(d []byte) ([]byte, error) { return single.Append(d, 2) },
		"AppendFloat32 of a NaN":     func(d []byte) ([]byte, error) { return single.AppendFloat32(d, float32(math.NaN())) },
		"Append of a decimal":        func(d []byte) ([]byte, error) { return decimals.Append(d, number.NewDecimal(-12345, -2)) },
		"AppendTerms":                func(d []byte) ([]byte, error) { return rationals.AppendTerms(d, big.NewInt(10), big.NewInt(3)) },
		"AppendParts": func(d []byte) ([]byte, error) {
			return complexes.AppendParts(d, number.NewDecimal(1, 0), number.NewDecimal(-25, -1))
		},
		"AppendString": func(d []byte) ([]byte, error) { return small.AppendString(d, "1.5") },
	} {
		backing := []byte("ab~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~")
		dst := backing[:2]
		got, err := write(dst)
		if err == nil || len(got) != 2 || &got[0] != &dst[0] || cap(got) != cap(dst) ||
			string(backing) != "ab"+strings.Repeat("~", len(backing)-2) {
			t.Errorf("%s: %v, %q, and the buffer %q", name, err, got, backing)
		}
	}
}

// A read answers a value of its own, a write changes nothing it is given, and a format keeps no
// option of the caller's: the figures and the decimals are its own once made.
func TestNothingOfTheCallersIsKept(t *testing.T) {
	f := number.StandardInteger
	a, _ := f.Parse("12345678901234567890123")
	b, _ := f.Parse("12345678901234567890123")
	a.Add(a, big.NewInt(1))
	if b.String() != "12345678901234567890123" {
		t.Error("two reads share an integer")
	}
	x := big.NewInt(-42)
	f.Append(nil, x)
	f.Writable(x)
	if x.Int64() != -42 {
		t.Error("a write changes its integer")
	}
	r := big.NewRat(-3, 6)
	number.StandardRational.Append(nil, r)
	if r.String() != "-1/2" {
		t.Error("a write changes its rational")
	}
	n, d := big.NewInt(-3), big.NewInt(6)
	terms, _ := number.ParseRationalValue(number.StandardRational, "-3/6",
		func(n, d *big.Int) [2]*big.Int { return [2]*big.Int{n, d} })
	terms[0].SetInt64(9)
	if again, _ := number.StandardRational.Parse("-3/6"); again.String() != "-1/2" || n.Int64() != -3 || d.Int64() != 6 {
		t.Error("a read shares its terms")
	}
	length, bound := int64(4), number.NewDecimal(100, 0)
	g, _ := number.NewIntegerFormat(number.IntegerOptions{MaxLength: &length, Max: &bound})
	length, bound = 100, number.NewDecimal(1, 0)
	if g.MaxLength() != 4 || !g.Valid("99") || g.Valid("12345") {
		t.Error("a format follows the caller's options once made")
	}
	if max, _ := g.Max(); max.String() != "100" {
		t.Errorf("Max is %v", max)
	}
}

// Valid and Writable are true exactly where the read and the write succeed, over values and texts
// made at random under formats made at random.
func TestTheChecksAnswerAsTheReadsAndWrites(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	pieces := []string{"0", "1", "9", "-", "+", ".", "e", "E", "-", "_", "x", "0x", "0b", "7",
		"5", "/", "i", ".nan", ".inf", "é", "\U0001F600", "\xff", "000", "3", "p"}
	for round := range 400 {
		o := number.IntegerOptions{
			AllowPlusSign: r.IntN(2) == 0, AllowSeparators: r.IntN(2) == 0,
			AllowRadixPrefixes: r.IntN(2) == 0, AllowLeadingZeros: r.IntN(2) == 0,
			AllowIntegralDecimals: r.IntN(2) == 0, MaxLength: figure(1 + r.Int64N(30)),
		}
		if r.IntN(3) == 0 {
			o.Size = &number.IntegerSize{Bits: 1 + r.Int64N(70), Signed: r.IntN(2) == 0}
		}
		if r.IntN(3) == 0 {
			o.Min, o.Max = decimal(-r.Int64N(1e6)), decimal(r.Int64N(1e6))
		}
		if r.IntN(3) == 0 {
			o.MultipleOf = decimal(1 + r.Int64N(50))
		}
		f, err := number.NewIntegerFormat(o)
		if err != nil {
			continue
		}
		fo := number.FloatOptions{AllowSpecialValues: r.IntN(2) == 0, RefuseExponent: r.IntN(2) == 0,
			Width: number.Width(r.IntN(2)), RefuseOverflow: r.IntN(2) == 0}
		if r.IntN(3) == 0 {
			fo.Min, fo.Max = decimal(-r.Int64N(1e6)), decimal(r.Int64N(1e6))
		}
		g, _ := number.NewFloatFormat(fo)
		d, _ := number.NewDecimalFormat(number.DecimalOptions{RefuseExponent: r.IntN(2) == 0,
			MaxLength: figure(1 + r.Int64N(40)), MaxFractionDigits: figure(1 + r.Int64N(5))})
		for range 250 {
			var text strings.Builder
			for range 1 + r.IntN(8) {
				text.WriteString(pieces[r.IntN(len(pieces))])
			}
			s := text.String()
			if _, err := f.Parse(s); f.Valid(s) != (err == nil) {
				t.Errorf("round %d: %q: Valid is %v and Parse %v", round, s, f.Valid(s), err)
			}
			if _, err := g.Parse(s); g.Valid(s) != (err == nil) {
				t.Errorf("round %d: %q: Valid of a float is %v and Parse %v", round, s, g.Valid(s), err)
			}
			if _, err := d.Parse(s); d.Valid(s) != (err == nil) {
				t.Errorf("round %d: %q: Valid of a decimal is %v and Parse %v", round, s, d.Valid(s), err)
			}
			v := int64(r.Uint64()) >> r.IntN(64)
			if _, err := f.AppendInt64(nil, v); f.WritableInt64(v) != (err == nil) {
				t.Errorf("round %d: %d: WritableInt64 is %v and AppendInt64 %v", round, v, !(err == nil), err)
			}
			u := r.Uint64() >> r.IntN(64)
			if _, err := f.AppendUint64(nil, u); f.WritableUint64(u) != (err == nil) {
				t.Errorf("round %d: %d: WritableUint64 and AppendUint64 %v", round, u, err)
			}
			x := new(big.Int).Lsh(big.NewInt(v), uint(r.IntN(80)))
			if _, err := f.Append(nil, x); f.Writable(x) != (err == nil) {
				t.Errorf("round %d: %v: Writable and Append %v", round, x, err)
			}
			w := math.Float64frombits(r.Uint64())
			if _, err := g.Append(nil, w); g.Writable(w) != (err == nil) {
				t.Errorf("round %d: %v: Writable of a float and Append %v", round, w, err)
			}
			e := number.NewDecimal(v>>r.IntN(64), int32(r.IntN(40)-20))
			if _, err := d.Append(nil, e); d.Writable(e) != (err == nil) {
				t.Errorf("round %d: %v: Writable of a decimal and Append %v", round, e, err)
			}
		}
	}
}

// An index counts octets from the start of the whole text, of a string and of octets alike, and a
// count counts code points, each maximal subpart of ill-formed octets one.
func TestIndexAndCountAreInTheirUnits(t *testing.T) {
	f, _ := number.NewIntegerFormat(number.IntegerOptions{MaxLength: figure(5)})
	// What stands before the range is a character beyond U+FFFF and octets of no UTF-8.
	text := "é\U0001F600\xe2\x82" + "12x"
	from := len("é\U0001F600\xe2\x82")
	for name, err := range map[string]error{
		"a string": func() error { _, err := f.ParseRange(text, from, len(text)); return err }(),
		"octets":   func() error { _, err := f.ParseBytes([]byte(text), from, len(text)); return err }(),
	} {
		var e *number.SyntaxError
		if !errors.As(err, &e) || e.Index != from+2 {
			t.Errorf("%s: %v, want CHARACTER at %d", name, err, from+2)
		}
	}
	long := "\U0001F600\xe2\x82\xff" + "123"
	for name, err := range map[string]error{
		"a string": func() error { _, err := f.Parse(long); return err }(),
		"octets":   func() error { _, err := f.ParseBytes([]byte(long), 0, len(long)); return err }(),
	} {
		var e *number.ConstraintError
		// One for the emoji, one for the subpart \xe2\x82, one for \xff, and three digits.
		if !errors.As(err, &e) || e.Count != 6 || e.Bound != 5 {
			t.Errorf("%s: %v, want a count of 6", name, err)
		}
	}
	short, _ := number.NewIntegerFormat(number.IntegerOptions{MinLength: figure(5)})
	if _, err := short.Parse("\U0001F600" + "1"); !hasCount(err, 2) {
		t.Errorf("MinLength: %v, want a count of 2", err)
	}
}

func hasCount(err error, count int64) bool {
	e, ok := errors.AsType[*number.ConstraintError](err)
	return ok && e.Count == count
}

// A format is used by many goroutines at once, standard and made, with no race.
func TestAFormatIsSharedByGoroutines(t *testing.T) {
	made, _ := number.NewFloatFormat(number.FloatOptions{Min: decimal(-5), MultipleOf: decimal(1)})
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			var buf []byte
			for i := range 500 {
				n := int64(g*1000 + i)
				buf, _ = number.StandardInteger.AppendInt64(buf[:0], n)
				if v, err := number.StandardInteger.ParseInt64Bytes(buf, 0, len(buf)); err != nil || v != n {
					t.Errorf("%d: %d, %v", n, v, err)
				}
				made.Valid("12")
				made.Writable(float64(n))
				number.StandardDecimal.Valid("1.5e3")
				number.StandardRational.Valid("1/3")
				number.StandardComplex.Valid("1+2i")
			}
		})
	}
	wg.Wait()
}

// A write is judged at the edges of its rules: a power of ten past a length, a NaN under a bound,
// and a float32 read of a format of binary64.
func TestTheEdgesOfAWrite(t *testing.T) {
	for k := int64(1); k <= 20; k++ {
		f := must(number.NewIntegerFormat(number.IntegerOptions{MaxLength: figure(k)}))
		power := new(big.Int).Exp(big.NewInt(10), big.NewInt(k), nil)
		below := new(big.Int).Sub(power, big.NewInt(1))
		if got, err := f.Append(nil, below); err != nil || int64(len(got)) != k {
			t.Errorf("10^%d - 1 under a MaxLength of %d: %q, %v", k, k, got, err)
		}
		if _, err := f.Append(nil, power); !hasCount(err, k+1) {
			t.Errorf("10^%d under a MaxLength of %d: %v", k, k, err)
		}
		if f.Writable(power) {
			t.Errorf("10^%d is writable under a MaxLength of %d", k, k)
		}
		if power.IsUint64() {
			if _, err := f.AppendUint64(nil, power.Uint64()); !hasCount(err, k+1) || f.WritableUint64(power.Uint64()) {
				t.Errorf("10^%d as a uint64 under a MaxLength of %d: %v", k, k, err)
			}
		}
	}
	bounded := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true, Max: decimal(1)}))
	if _, err := bounded.Append(nil, math.NaN()); !isSyntax(err, number.ReasonNaN, 0) || bounded.Writable(math.NaN()) {
		t.Errorf("a NaN under a bound: %v", err)
	}
	if got, err := must(number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true})).Append(nil, math.NaN()); err != nil || string(got) != ".nan" {
		t.Errorf("a NaN: %q, %v", got, err)
	}
	for _, c := range []struct {
		text  string
		width bool
	}{{"0.1", true}, {"0.5", false}, {"16777217", true}, {"16777216", false}, {"1e39", true}} {
		_, err := number.StandardFloat.ParseFloat32(c.text)
		e, ok := errors.AsType[*number.LimitError](err)
		if c.width != (ok && e.Limit == number.LimitWidth && e.Bound == 32 && e.Index == 0) || !c.width && err != nil {
			t.Errorf("ParseFloat32 of %q under binary64: %v", c.text, err)
		}
	}
}

func isSyntax(err error, reason number.Reason, index int) bool {
	e, ok := errors.AsType[*number.SyntaxError](err)
	return ok && e.Reason == reason && e.Index == index
}

// A write's MinLength counts the sign, and a complex number's parts are each held to decimal128's
// exponents.
func TestMoreEdgesOfAWrite(t *testing.T) {
	f := must(number.NewIntegerFormat(number.IntegerOptions{MinLength: figure(3)}))
	if got, err := f.AppendInt64(nil, -12); err != nil || string(got) != "-12" {
		t.Errorf("-12 under a MinLength of 3: %q, %v", got, err)
	}
	if _, err := f.AppendInt64(nil, 12); !hasCount(err, 2) {
		t.Errorf("12 under a MinLength of 3: %v", err)
	}
	far := number.NewDecimal(1, 6145)
	for name, parts := range map[string][2]number.Decimal{
		"real": {far, number.NewDecimal(1, 0)}, "imaginary": {number.NewDecimal(1, 0), far},
	} {
		if _, err := number.StandardComplex.AppendParts(nil, parts[0], parts[1]); !isLimit(err, number.LimitExponent) ||
			number.StandardComplex.WritableParts(parts[0], parts[1]) {
			t.Errorf("a complex number of a far %s part: %v", name, err)
		}
	}
}
