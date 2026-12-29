package number_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	number "ltr8.io/number"
)

const allSwitches = 31

// ratOf is the exact value of a text that a grammar has accepted, by math/big alone.
func ratOf(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(strings.ReplaceAll(text, "_", ""))
	if !ok {
		t.Fatalf("math/big reads no number in %q", text)
	}
	return value
}

// A decimal of up to 60 digits, whose exponent takes it past both ends of a float64's range and
// keeps it near them, with and without what the switches admit.
func randomDecimal(r *rand.Rand) string {
	digits := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteByte(byte('0' + r.IntN(10)))
		}
		return b.String()
	}
	text := []string{"", "-", "+"}[r.IntN(3)]
	if r.IntN(4) > 0 {
		text += strconv.Itoa(1+r.IntN(9)) + digits(r.IntN(30))
	} else {
		text += "0"
	}
	if r.IntN(2) == 0 {
		text += "." + digits(1+r.IntN(30))
	}
	switch r.IntN(4) {
	case 0:
		text += "e" + strconv.Itoa(r.IntN(720)-360)
	case 1:
		text += "E+" + strconv.Itoa(r.IntN(40))
	case 2:
		text += "e-" + strconv.Itoa(r.IntN(40))
	}
	return text
}

func TestFloatsAgainstTheStandardLibrary(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 100_000 {
		text := randomDecimal(r)
		if direct, _ := strconv.ParseFloat(text, 64); checkFloats(t, text, testParser.ParseFloat64, testParser.ParseFloat32, false) != direct {
			t.Errorf("%q: strconv has %v", text, direct)
		}
	}
}

var (
	plainFloats  = must(newParser(grammarOf(allSwitches, 0), parserOptions{}))
	finiteFloats = must(newParser(grammarOf(allSwitches, 0), parserOptions{RefuseOverflow: true}))
)

// checkFloats holds the two floats of a text to math/big, and answers the nearest float64. A parser
// that refuses an overflow refuses where the nearest is an infinity, and there alone. A read of a
// hexadecimal float reads no infinity, and refuses an overflow under every switch.
func checkFloats(t *testing.T, text string, double func(testParser, string) (float64, error),
	single func(testParser, string) (float32, error), hex bool) float64 {
	t.Helper()
	exact := ratOf(t, text)
	nearest, _ := exact.Float64()
	nearestSingle, _ := exact.Float32()
	if strings.HasPrefix(text, "-") && exact.Sign() == 0 {
		nearest, nearestSingle = math.Copysign(0, -1), float32(math.Copysign(0, -1))
	}
	overflow := number.ConstraintError{Constraint: number.ConstraintRefuseOverflow, Count: -1, Bound: -1}
	got, err := double(plainFloats, text)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); hex && math.IsInf(nearest, 0) {
		if !ok || *refusal != overflow || got != 0 {
			t.Errorf("%q: got %v, %v, want %v", text, got, err, &overflow)
		}
	} else if err != nil || bits64(got) != bits64(nearest) {
		t.Errorf("%q: got %v, %v, want %v", text, got, err, nearest)
	}
	finite, err := double(finiteFloats, text)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); math.IsInf(nearest, 0) {
		if !ok || *refusal != overflow || finite != 0 {
			t.Errorf("%q: got %v, %v, want %v", text, finite, err, &overflow)
		}
	} else if err != nil || bits64(finite) != bits64(nearest) {
		t.Errorf("%q, no overflow: got %v, %v, want %v", text, finite, err, nearest)
	}
	gotSingle, err := single(plainFloats, text)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); hex && math.IsInf(float64(nearestSingle), 0) {
		if !ok || *refusal != overflow || gotSingle != 0 {
			t.Errorf("%q: got the float32 %v, %v, want %v", text, gotSingle, err, &overflow)
		}
	} else if err != nil || bits32(gotSingle) != bits32(nearestSingle) {
		t.Errorf("%q: got the float32 %v, %v, want %v", text, gotSingle, err, nearestSingle)
	}
	finiteSingle, err := single(finiteFloats, text)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); math.IsInf(float64(nearestSingle), 0) {
		if !ok || *refusal != overflow || finiteSingle != 0 {
			t.Errorf("%q: got the float32 %v, %v, want %v", text, finiteSingle, err, &overflow)
		}
	} else if err != nil || bits32(finiteSingle) != bits32(nearestSingle) {
		t.Errorf("%q, no overflow: got the float32 %v, %v, want %v", text, finiteSingle, err, nearestSingle)
	}
	return nearest
}

// A hexadecimal float of up to 30 digits. Half of them are digits that are nearly all zeros or all
// ones at a power of two near an end of a float's range, so that they are at and beside the points
// where a float rounds.
func randomHexFloat(r *rand.Rand) string {
	digits := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteByte("0123456789abcdefABCDEF"[r.IntN(22)])
		}
		return b.String()
	}
	text := []string{"", "-", "+"}[r.IntN(3)] + "0x"
	if r.IntN(2) == 0 {
		ends := []int{-1075, -1074, -1022, 1023, -150, -149, -126, 127, 0}
		power := ends[r.IntN(len(ends))] + r.IntN(3) - 1
		run := strings.Repeat([]string{"0", "f"}[r.IntN(2)], []int{0, 4, 5, 12, 13}[r.IntN(5)])
		return fmt.Sprintf("%s1.%s%s1p%d", text, run, []string{"", "7", "8", "e", "f"}[r.IntN(5)], power)
	}
	switch whole := 1 + r.IntN(15); r.IntN(3) {
	case 0:
		text += digits(whole)
	case 1:
		text += digits(whole) + "." + digits(1+r.IntN(15))
	case 2:
		text += "." + digits(whole)
	}
	return text + []string{"p", "P+", "p-"}[r.IntN(3)] + strconv.Itoa(r.IntN([]int{10, 200, 1200}[r.IntN(3)]))
}

func TestHexFloatsAgainstMathBig(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14))
	infinities, zeros := 0, 0
	for range 100_000 {
		text := randomHexFloat(r)
		switch value := checkFloats(t, text, testParser.ParseHexFloat, testParser.ParseHexFloat32, true); {
		case math.IsInf(value, 0):
			infinities++
		case value == 0:
			zeros++
		}
	}
	if infinities < 1000 || zeros < 1000 {
		t.Errorf("%d infinities and %d zeros: too few to show much", infinities, zeros)
	}
}

// A form takes no option, so there is nothing to refuse an overflow by. No case of the hub asks it.
func TestAFormPastTheGreatestFloat(t *testing.T) {
	grammar := grammarOf(allSwitches, 1024)
	for text, want := range map[string]float64{
		"1e999": math.Inf(1), "-1e999": math.Inf(-1), "0x" + strings.Repeat("f", 300): math.Inf(1),
		"1.7976931348623158e308": math.MaxFloat64, "1.7976931348623159e308": math.Inf(1),
		"-1e-999": math.Copysign(0, -1), "-.inf": math.Inf(-1),
	} {
		if got, err := must(grammar.Parse(text)).Float64(); err != nil || bits64(got) != bits64(want) {
			t.Errorf("%.30q: got %v, %v, want %v", text, got, err, want)
		}
	}
}

// An integer of a base is rounded once, its last bits included.
func TestBasedIntegersAreRoundedOnce(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	grammar := grammarOf(allSwitches, 1024)
	parser := must(newParser(grammar, parserOptions{}))
	for range 20_000 {
		// Bits that are nearly all zeros or ones are at and beside the halfway points.
		value := new(big.Int).Lsh(big.NewInt(1), uint(r.IntN(140)))
		for range r.IntN(3) {
			value.Xor(value, new(big.Int).Lsh(big.NewInt(1), uint(r.IntN(140))))
		}
		value.Sub(value, big.NewInt(int64(r.IntN(2))))
		if r.IntN(2) == 0 {
			value.Neg(value)
		}
		exact := new(big.Rat).SetInt(value)
		nearest, _ := exact.Float64()
		single, _ := exact.Float32()
		for _, base := range []struct {
			prefix string
			radix  int
		}{{"0x", 16}, {"0o", 8}, {"0b", 2}} {
			sign, digits := "", value.Text(base.radix)
			if strings.HasPrefix(digits, "-") {
				sign, digits = "-", digits[1:]
			}
			text := sign + base.prefix + digits
			if got, err := parser.ParseFloat64(text); err != nil || got != nearest {
				t.Errorf("%s: got %v, %v, want %v", text, got, err, nearest)
			}
			if got, err := parser.ParseFloat32(text); err != nil || got != single {
				t.Errorf("%s: got the float32 %v, %v, want %v", text, got, err, single)
			}
			if got, err := parser.ParseBigInt(text); err != nil || got.Cmp(value) != 0 {
				t.Errorf("%s: got %v, %v, want %v", text, got, err, value)
			}
		}
	}
}

func TestDecimalsAgainstMathBig(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	parser := must(newParser(grammarOf(allSwitches, 1024), parserOptions{}))
	previous, previousExact := number.Decimal{}, new(big.Rat)
	for range 50_000 {
		text := randomDecimal(r)
		if r.IntN(8) == 0 {
			// One that is equal to the last, or near it, as two of these seldom are.
			text = previous.String()
			if !strings.ContainsAny(text, ".e") {
				text += "."
			}
			if !strings.Contains(text, "e") {
				text += strings.Repeat("0", 1+r.IntN(3)) + strconv.Itoa(r.IntN(2))
			}
		}
		exact := ratOf(t, text)
		d, err := parser.ParseDecimal(text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if ratOf(t, d.String()).Cmp(exact) != 0 {
			t.Errorf("%q is read as %v", text, d)
		}
		tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(d.Exponent(), -d.Exponent()))), nil)
		value := new(big.Rat).SetInt(d.Unscaled())
		if d.Exponent() < 0 {
			value.Quo(value, new(big.Rat).SetInt(tens))
		} else {
			value.Mul(value, new(big.Rat).SetInt(tens))
		}
		if value.Cmp(exact) != 0 {
			t.Errorf("%q is %v × 10^%d", text, d.Unscaled(), d.Exponent())
		}
		if d.Sign() != exact.Sign() {
			t.Errorf("%q: its sign is %d", text, d.Sign())
		}
		if got, want := d.Cmp(previous), exact.Cmp(previousExact); got != want || previous.Cmp(d) != -want {
			t.Errorf("%v compared with %v: got %d, want %d", d, previous, got, want)
		}
		again := must(parser.ParseDecimal(d.String()))
		if again.Unscaled().Cmp(d.Unscaled()) != 0 || again.Exponent() != d.Exponent() {
			t.Errorf("%q is written %q, and is read back as another", text, d)
		}
		previous, previousExact = d, exact
	}
}

// The bounds and the step are held to exact fractions, for every type of value.
func TestBoundsAgainstMathBig(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	small := func() string {
		text := strconv.Itoa(r.IntN(61) - 30)
		if r.IntN(2) == 0 {
			text += "e" + strconv.Itoa(r.IntN(5)-2)
		}
		return text
	}
	made, refused, broken := 0, 0, map[number.Constraint]int{}
	for range 60_000 {
		var options parserOptions
		var lower, upper, step *big.Rat
		lowerExclusive, upperExclusive := r.IntN(2) == 0, r.IntN(2) == 0
		bound := func() (*number.Decimal, *big.Rat) {
			text := small()
			return new(must(decimalOf(text))), ratOf(t, text)
		}
		if r.IntN(3) > 0 {
			var d *number.Decimal
			d, lower = bound()
			if lowerExclusive {
				options.ExclusiveMin = d
			} else {
				options.Min = d
			}
		}
		if r.IntN(3) > 0 {
			var d *number.Decimal
			d, upper = bound()
			if upperExclusive {
				options.ExclusiveMax = d
			} else {
				options.Max = d
			}
		}
		if r.IntN(2) == 0 {
			options.MultipleOf, step = bound()
		}

		broke := func(v *big.Rat) number.Constraint {
			if lower != nil {
				if order := v.Cmp(lower); order < 0 || order == 0 && lowerExclusive {
					if lowerExclusive {
						return number.ConstraintExclusiveMin
					}
					return number.ConstraintMin
				}
			}
			if upper != nil {
				if order := v.Cmp(upper); order > 0 || order == 0 && upperExclusive {
					if upperExclusive {
						return number.ConstraintExclusiveMax
					}
					return number.ConstraintMax
				}
			}
			if step != nil && !new(big.Rat).Quo(v, step).IsInt() {
				return number.ConstraintMultipleOf
			}
			return ""
		}
		coherent := step == nil || step.Sign() > 0
		if coherent && lower != nil && upper != nil {
			unit := step
			if unit == nil {
				// Between two numbers there is always another.
				coherent = lower.Cmp(upper) < 0 || lower.Cmp(upper) == 0 && !lowerExclusive && !upperExclusive
			} else {
				// The first few multiples from the lower bound up.
				coherent = false
				quotient := new(big.Rat).Quo(lower, unit)
				count := new(big.Int).Div(quotient.Num(), quotient.Denom())
				for i := range int64(3) {
					multiple := new(big.Rat).SetInt(new(big.Int).Add(count, big.NewInt(i)))
					coherent = coherent || broke(multiple.Mul(multiple, unit)) == ""
				}
			}
		}
		parser, err := newParser(grammar{}, options)
		if (err == nil) != coherent {
			t.Errorf("%v: got %v, want a parser: %t", options, err, coherent)
		}
		if err != nil {
			refused++
			continue
		}
		made++
		for range 4 {
			text := small()
			want := broke(ratOf(t, text))
			broken[want]++
			_, asDecimal := parser.ParseDecimal(text)
			_, asFloat := parser.ParseFloat64(text)
			_, asSingle := parser.ParseFloat32(text)
			for _, err := range []error{asDecimal, asFloat, asSingle} {
				var got number.Constraint
				if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
					got = refusal.Constraint
				} else if err != nil {
					t.Errorf("%q: %v", text, err)
				}
				if got != want {
					t.Errorf("%v, %q: refused by %q, want %q", options, text, got, want)
				}
			}
		}
	}
	if made < 1000 || refused < 1000 || len(broken) != 6 {
		t.Errorf("%d parsers made, %d refused, broken %v: too few to show much", made, refused, broken)
	}
}

// A bound of a float is rounded to the width, and the float the text rounds to is judged against
// it (ltr8-io/ltr8-number#93). A bound far below the least float64 is 0, and an ExclusiveMax of 0
// refuses every text that rounds to 0, however far below the bound its exact value is. The least
// bound is 1e-8192, and the digits of a text stand up to 1,023 places above its exponent. Under an
// ExclusiveMax of 1, the same texts are read.
func TestFarExponentsUnderABound(t *testing.T) {
	long := "1" + strings.Repeat("0", 1014)
	for _, c := range []struct {
		text     string
		below    int32
		admitted bool
	}{
		{"1e-5000", -4500, false},
		{"1e-4500", -4500, false},
		{"1e-4000", -4500, false},
		{"1e-8193", -8192, false},
		{"1e-8192", -8192, false},
		{long + "e-9207", -8192, false},
		{long + "e-9206", -8192, false},
		{"1e-5000", 0, true},
		{"1e-8193", 0, true},
		{long + "e-9206", 0, true},
	} {
		options := parserOptions{ExclusiveMax: new(number.NewDecimal(1, c.below))}
		parser := must(newParser(grammarOf(0, 1024), options))
		value, err := parser.ParseFloat64(c.text)
		refusal, refused := errors.AsType[*number.ConstraintError](err)
		if value != 0 || refused == c.admitted || refused && refusal.Constraint != number.ConstraintExclusiveMax {
			t.Errorf("%.8s…, %d bytes, below 1e%d: got %v, %v", c.text, len(c.text), c.below, value, err)
		}
	}
}

// A hexadecimal float is held to exact fractions at a bound and beside it, of every size a bound
// may have and of exponents past them all, and so are its multiples.
func TestHexFloatsUnderABoundAgainstMathBig(t *testing.T) {
	r := rand.New(rand.NewPCG(15, 16))
	grammar := grammarOf(allSwitches, 1024)
	broken, kept := map[number.Constraint]int{}, 0
	for range 20_000 {
		// The text is one of a few digits, or one whose value is within a part in 2^60 of the
		// bound.
		power := []int{3, 40, 400, 8192}[r.IntN(4)]
		unscaled, exponent := 1+r.Int64N([]int64{9, 1000, math.MaxInt64}[r.IntN(3)]), r.IntN(2*power+1)-power
		bound := number.NewDecimal(unscaled, int32(exponent))
		exact := ratOf(t, bound.String())
		near := new(big.Float).SetPrec(64).SetRat(exact)
		text := near.Text('p', 0)
		switch r.IntN(4) {
		case 0:
			text = new(big.Float).SetPrec(64).Mul(near, big.NewFloat(1+0x1p-50)).Text('p', 0)
		case 1:
			text = fmt.Sprintf("0x%x.%xp%d", r.IntN(99), r.IntN(99), r.IntN(60)-30)
		case 2:
			text = fmt.Sprintf("0x%xp%d", r.IntN(99), (r.IntN(2)*2-1)*(28000+r.IntN(9000)))
		}
		value := ratOf(t, text)
		if r.IntN(2) == 0 {
			text, value = "-"+text, value.Neg(value)
			if r.IntN(2) == 0 {
				bound, exact = number.NewDecimal(-unscaled, int32(exponent)), exact.Neg(exact)
			}
		}
		// The four bounds judge the float of the text against the bound rounded to a binary64, and
		// the step the exact value (ltr8-io/ltr8-number#93). A bound that rounds to an infinity
		// makes no format, and a text that rounds to one is refused for RefuseOverflow first, since
		// a hexadecimal float reads no infinity.
		float, _ := value.Float64()
		rounded, _ := exact.Float64()
		order := 0
		switch {
		case float < rounded:
			order = -1
		case float > rounded:
			order = 1
		}
		for constraint, c := range map[number.Constraint]struct {
			options parserOptions
			breaks  bool
		}{
			number.ConstraintMin:          {parserOptions{Min: &bound}, order < 0},
			number.ConstraintExclusiveMin: {parserOptions{ExclusiveMin: &bound}, order <= 0},
			number.ConstraintMax:          {parserOptions{Max: &bound}, order > 0},
			number.ConstraintExclusiveMax: {parserOptions{ExclusiveMax: &bound}, order >= 0},
			number.ConstraintMultipleOf: {parserOptions{MultipleOf: &bound},
				!new(big.Rat).Quo(value, exact).IsInt()},
		} {
			if constraint == number.ConstraintMultipleOf && bound.Sign() < 0 {
				continue
			}
			parser := must(newParser(grammar, c.options))
			if constraint != number.ConstraintMultipleOf && math.IsInf(rounded, 0) {
				if parser.floatErr[2] == nil {
					t.Errorf("a %s of %v, an infinity rounded, makes a format", constraint, bound)
				}
				continue
			}
			want := constraint
			if math.IsInf(float, 0) {
				want, c.breaks = number.ConstraintRefuseOverflow, true
			}
			_, err := parser.ParseHexFloat(text)
			refusal, refused := errors.AsType[*number.ConstraintError](err)
			if refused != c.breaks || refused && refusal.Constraint != want || !refused && err != nil {
				t.Errorf("%s under a %s of %v: got %v, want it refused: %t", text, constraint, bound, err, c.breaks)
			}
			if want != constraint {
				continue
			}
			if c.breaks {
				broken[constraint]++
			} else if constraint == number.ConstraintMultipleOf {
				kept++
			}
		}
	}
	if len(broken) != 5 || kept < 200 {
		t.Errorf("broken %v, and %d multiples: too few to show much", broken, kept)
	}
}

// A power of two or of five that the text and the step share is taken from both, and counts once.
func TestMultiplesOfAStep(t *testing.T) {
	for _, c := range []struct {
		text     string
		unscaled int64
		exponent int32
		multiple bool
	}{
		{"0x4p-2", 2, 0, false}, // 1
		{"0x4p-1", 2, 0, true},  // 2
		{"0x1p-1", 5, -1, true}, // 0.5
		{"0x1p-2", 5, -1, false},
		{"0x14p0", 5, 1, false}, // 20, and steps of 50
		{"0x32p0", 5, 1, true},
		{"-0x1.9p6", 1, 2, true}, // -100
		{"0x1p2", 1, 1, false},
		{"0x0p5", 7, 3, true},
	} {
		parser := must(newParser(grammar{}, parserOptions{
			MultipleOf: new(number.NewDecimal(c.unscaled, c.exponent)),
		}))
		if _, err := parser.ParseHexFloat(c.text); (err == nil) != c.multiple {
			t.Errorf("%s in steps of %de%d: %v", c.text, c.unscaled, c.exponent, err)
		}
	}
}

// What stands in the text for an exponent that no integer holds rounds as the exponent does: past
// the greatest float it is refused for RefuseOverflow, which a hexadecimal float always refuses,
// and below the least it is a zero, which the bounds judge as one. The bounds round to the width:
// 1e-8192 is 0, and 1e8192 an infinity, which makes no format. The step judges the exact value.
func TestFarBinaryExponentsUnderABound(t *testing.T) {
	far := strings.Repeat("9", 30)
	least, most := number.NewDecimal(1, -8192), number.NewDecimal(1, 8192)
	if _, err := newParser(grammar{}, parserOptions{Max: &most}); err != nil {
		t.Fatal(err)
	} else if p := must(newParser(grammar{}, parserOptions{Max: &most})); p.floatErr[2] == nil {
		t.Error("a Max of 1e8192 makes a hexadecimal float format")
	}
	for text, want := range map[string]string{
		"0x1p" + far: "RefuseOverflow RefuseOverflow", "-0x1p" + far: "RefuseOverflow RefuseOverflow",
		"0x1p-" + far: "MultipleOf", "0x0p" + far: "", "-0x1p-" + far: "MultipleOf",
	} {
		got := ""
		for _, options := range []parserOptions{{Min: &least}, {Max: &most}, {MultipleOf: &least}} {
			_, err := must(newParser(grammar{}, options)).ParseHexFloat(text)
			if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
				got += " " + string(refusal.Constraint)
			}
		}
		if got = strings.TrimSpace(got); got != want {
			t.Errorf("%s: refused by %q, want %q", text, got, want)
		}
	}
}

// What is beside a refusal is the zero value, and never the value refused.
func TestNoValueIsBesideARefusal(t *testing.T) {
	parser := must(newParser(grammar{}, parserOptions{Max: new(number.NewDecimal(4, 0))}))
	i, intErr := parser.ParseInt64("5")
	b, bigErr := parser.ParseBigInt("5")
	v, floatErr := parser.ParseFloat64("5")
	d, decimalErr := parser.ParseDecimal("5")
	single, singleErr := parser.ParseFloat32("5")
	hex, hexErr := parser.ParseHexFloat("0x5p0")
	hexSingle, hexSingleErr := parser.ParseHexFloat32("0x5p0")
	for _, err := range []error{intErr, bigErr, floatErr, decimalErr, singleErr, hexErr, hexSingleErr} {
		if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || refusal.Constraint != number.ConstraintMax {
			t.Errorf("got %v", err)
		}
	}
	if i != 0 || b != nil || v != 0 || d.Sign() != 0 || single != 0 || hex != 0 || hexSingle != 0 {
		t.Errorf("got %d, %v, %v, %v, %v, %v, %v", i, b, v, d, single, hex, hexSingle)
	}
}

// The digits of an integer are counted before a zero of its exponent is written out. A decimal is
// held to its exponent and not to its digits.
func TestIntegersAreHeldToTheirDigits(t *testing.T) {
	grammar := grammarWith(number.GrammarOptions{MaxLength: 10})
	parser := must(newParser(grammar, parserOptions{AllowIntegralDecimals: true}))
	tooLong := number.ConstraintError{Constraint: number.ConstraintMaxLength, Count: -1, Bound: 10, Digits: true}
	for _, c := range []struct {
		text    string
		integer bool
	}{
		{"1e9", true},
		{"1e10", false},
		{"12e8", true},
		{"12e9", false},
		{"0e99", true},
		{"1e99999999", false},
		{"10e-1", true},
		{"0e-9", true},
		{"0e-10", true},
		{"100e-10", true}, // No integer at all, so the refusal is another.
	} {
		_, err := parser.ParseBigInt(c.text)
		refusal, refused := errors.AsType[*number.ConstraintError](err)
		if refused == c.integer || refused && *refusal != tooLong {
			t.Errorf("ParseBigInt of %q: %v", c.text, err)
		}
		// The decimal of the same text is read, or is refused for its exponent alone.
		_, err = parser.ParseDecimal(c.text)
		if c.text == "1e99999999" {
			if limit, ok := errors.AsType[*number.LimitError](err); !ok || *limit != (number.LimitError{Limit: number.LimitExponent, Bound: 6144, Index: -1}) {
				t.Errorf("ParseDecimal of %q: %v", c.text, err)
			}
		} else if err != nil {
			t.Errorf("ParseDecimal of %q: %v", c.text, err)
		}
	}
}

func TestAFormAndWhatItIsWrittenOf(t *testing.T) {
	form := must(grammarOf(allSwitches, 0).Parse("-1_0.50e+0_3"))
	got := [...]string{form.Sign(), form.Digits(), form.Fraction(), form.ExponentSign(), form.Exponent()}
	want := [...]string{"-", "1_0", "50", "+", "0_3"}
	if got != want || form.Kind() != number.KindFloat || form.Radix() != 10 {
		t.Errorf("got %q, kind %s, radix %d", got, form.Kind(), form.Radix())
	}
	if d := must(form.Decimal()); d.String() != "-1050e1" {
		t.Errorf("its value is %v", d)
	}
	if _, err := form.Int64(); err == nil || err.Error() != "number: decimal where an integer is wanted, at index 4" {
		t.Errorf("as an integer: %v", err)
	}
}

// A form gives what a parser of its grammar reads, a refusal and the zero beside it among them.
func TestAFormReadsAsAParser(t *testing.T) {
	grammar := grammarWith(number.GrammarOptions{AllowRadixPrefixes: true, AllowSpecialValues: true, MaxLength: 30})
	parser := must(newParser(grammar, parserOptions{}))
	for _, text := range []string{"42", "-0xFF", "1.5", "1e29", "1e30", "1e-30", "1e999", "99999999999999999999", ".nan", "-.inf"} {
		form := must(grammar.Parse(text))
		i, intErr := form.Int64()
		b, bigErr := form.BigInt()
		v, floatErr := form.Float64()
		d, decimalErr := form.Decimal()
		got := fmt.Sprint(i, intErr, b, bigErr, v, floatErr, d, decimalErr)
		i, intErr = parser.ParseInt64(text)
		b, bigErr = parser.ParseBigInt(text)
		v, floatErr = parser.ParseFloat64(text)
		d, decimalErr = parser.ParseDecimal(text)
		if want := fmt.Sprint(i, intErr, b, bigErr, v, floatErr, d, decimalErr); got != want {
			t.Errorf("%q:\n got %s\nwant %s", text, got, want)
		}
	}
}

// The zero value of each type is of use, or refuses as the empty text does.
func TestZeroValues(t *testing.T) {
	if v, err := standardParser.ParseInt64("42"); v != 42 || err != nil {
		t.Errorf("the zero Parser: %v, %v", v, err)
	}
	var d number.Decimal
	if d.String() != "0" || d.Sign() != 0 || d.Unscaled().Sign() != 0 || d.Cmp(number.NewDecimal(0, -3)) != 0 {
		t.Errorf("the zero Decimal: %v", d)
	}
	var form number.Form
	i, asInt := form.Int64()
	b, asBig := form.BigInt()
	v, asFloat := form.Float64()
	_, asDecimal := form.Decimal()
	if i != 0 || b != nil || v != 0 {
		t.Errorf("the zero Form has a value: %d, %v, %v", i, b, v)
	}
	for _, err := range []error{asInt, asBig, asFloat, asDecimal} {
		refusal, ok := errors.AsType[*number.SyntaxError](err)
		if !ok || *refusal != (number.SyntaxError{Reason: number.ReasonEnd}) {
			t.Errorf("the zero Form: %v", err)
		}
	}
	parts := form.String() + form.Sign() + form.Digits() + form.Fraction() + form.ExponentSign() + form.Exponent()
	if parts != "" || form.Kind() != "" || form.Radix() != 10 {
		t.Errorf("the zero Form: %v", form)
	}
	if v := (number.RationalForm{}).Rat(); v.Sign() != 0 {
		t.Errorf("the zero RationalForm: %v", v)
	}
}

func TestAFormIsPrintedAsItsText(t *testing.T) {
	grammar := grammarOf(allSwitches, 0)
	form, rational, complex := must(grammar.Parse("1_0")), must(grammar.ParseRational("3/4")), must(grammar.ParseComplex("2i"))
	if got := fmt.Sprint(form, rational, complex); got != "1_0 3/4 2i" {
		t.Errorf("got %s", got)
	}
}

func TestRat(t *testing.T) {
	for text, want := range map[string]string{"-6/4": "-3/2", "+1_0/5": "2/1", "-0/5": "0/1", "3/4": "3/4"} {
		form, err := grammarOf(allSwitches, 0).ParseRational(text)
		if err != nil || form.Rat().String() != want {
			t.Errorf("%q: got %v, %v, want %s", text, form.Rat(), err, want)
		}
	}
}

func TestDecimalText(t *testing.T) {
	for _, c := range []struct {
		unscaled int64
		exponent int32
		want     string
	}{
		{150, -2, "1.50"},
		{-5, -1, "-0.5"},
		{1, -6, "0.000001"},
		{1, -7, "1e-7"},
		{-12, -7, "-0.0000012"},
		{12, -8, "12e-8"},
		{0, -2, "0.00"},
		{0, -7, "0e-7"},
		{1, 3, "1e3"},
		{0, 3, "0e3"},
		{math.MinInt64, 0, "-9223372036854775808"},
		{1, math.MaxInt32, "1e2147483647"},
		{1, math.MinInt32, "1e-2147483648"},
	} {
		d := number.NewDecimal(c.unscaled, c.exponent)
		if d.String() != c.want || d.Exponent() != c.exponent || d.Unscaled().Int64() != c.unscaled {
			t.Errorf("%d × 10^%d is written %q, want %q", c.unscaled, c.exponent, d, c.want)
		}
		if other := number.NewDecimalFromBigInt(big.NewInt(c.unscaled), c.exponent); other.String() != c.want {
			t.Errorf("of a big.Int: %q, want %q", other, c.want)
		}
	}
	if d := number.NewDecimalFromBigInt(nil, 0); d.String() != "0" {
		t.Errorf("of no big.Int: %v", d)
	}
}

func TestDecimalJSON(t *testing.T) {
	type order struct {
		Price number.Decimal  `json:"price"`
		Tip   *number.Decimal `json:"tip"`
	}
	in := order{Price: number.NewDecimal(150, -2)}
	raw, err := json.Marshal(in)
	if want := `{"price":1.50,"tip":null}`; err != nil || string(raw) != want {
		t.Fatalf("got %s, %v, want %s", raw, err, want)
	}
	var out order
	if err := json.Unmarshal(raw, &out); err != nil || out.Price.String() != "1.50" || out.Tip != nil {
		t.Errorf("got %v, %v", out, err)
	}
	if err := json.Unmarshal([]byte(`{"price":null}`), &out); err != nil || out.Price.String() != "1.50" {
		t.Errorf("a null changed %v, %v", out, err)
	}
	for _, text := range []string{`"1.50"`, `true`, `[1]`, `1e6145`} {
		if err := json.Unmarshal([]byte(text), &out.Price); err == nil || out.Price.String() != "1.50" {
			t.Errorf("%s: %v, %v", text, out.Price, err)
		}
	}
	if err := json.Unmarshal([]byte("1e6144"), &out.Price); err != nil || out.Price.String() != "1e6144" {
		t.Errorf("a value of 6,145 digits written out: %v, %v", out.Price, err)
	}
	keys, err := json.Marshal(map[string]number.Decimal{"a": {}})
	if err != nil || string(keys) != `{"a":0}` {
		t.Errorf("got %s, %v", keys, err)
	}
}

// A read holds a text to 1,024 code points and a value to decimal128's exponents, and a write
// neither.
func TestNotEveryDecimalReadsBack(t *testing.T) {
	hexadecimal := must(newParser(grammarOf(allSwitches, 1024), parserOptions{}))
	long := must(hexadecimal.ParseDecimal("0x" + strings.Repeat("f", 900)))
	if len(long.String()) != 1084 {
		t.Errorf("900 hexadecimal digits are written in %d", len(long.String()))
	}
	for _, c := range []struct {
		decimal number.Decimal
		want    number.LimitError
	}{
		{number.NewDecimal(1, 6145), number.LimitError{Limit: number.LimitExponent, Bound: 6144, Index: -1}},
		{number.NewDecimal(1, -6177), number.LimitError{Limit: number.LimitExponent, Bound: -6176, Index: -1}},
		{number.NewDecimal(1, 1024), number.LimitError{}},
		{number.NewDecimal(1, -6176), number.LimitError{}},
		{number.NewDecimal(1, 6144), number.LimitError{}},
	} {
		var again number.Decimal
		err := json.Unmarshal(must(json.Marshal(c.decimal)), &again)
		refusal, refused := errors.AsType[*number.LimitError](err)
		if c.want == (number.LimitError{}) {
			if err != nil || again.Cmp(c.decimal) != 0 {
				t.Errorf("%.20s: got %v, %v", c.decimal, again, err)
			}
		} else if !refused || *refusal != c.want {
			t.Errorf("%.20s: got %v, want %v", c.decimal, err, &c.want)
		}
	}
	// A text of more than 1,024 code points is refused for its length.
	var again number.Decimal
	err := json.Unmarshal([]byte(strings.Repeat("9", 1025)), &again)
	want := number.ConstraintError{Constraint: number.ConstraintMaxLength, Count: 1025, Bound: 1024}
	if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || *refusal != want {
		t.Errorf("got %v, want %v", err, &want)
	}
}

// Packages such as encoding/xml and flag give UnmarshalText a text that no JSON parser has read.
func TestDecimalFromText(t *testing.T) {
	var d number.Decimal
	if err := d.UnmarshalText([]byte("-1.50")); err != nil || d.String() != "-1.50" {
		t.Errorf("got %v, %v", d, err)
	}
	for text, index := range map[string]int{
		"+5": 0, ".5": 0, "1_0": 1, "0x1": 1, ".nan": 0, " 5": 0, "5 ": 1, "null": 0, ".inf": 0, "-.inf": 0,
	} {
		// A special value that the switches leave out is refused for what it is.
		reason := number.ReasonCharacter
		switch text {
		case ".nan":
			reason = number.ReasonNaN
		case ".inf", "-.inf":
			reason = number.ReasonInfinity
		}
		refusal, ok := errors.AsType[*number.SyntaxError](d.UnmarshalText([]byte(text)))
		if !ok || *refusal != (number.SyntaxError{Reason: reason, Index: index}) {
			t.Errorf("%q: got %v, want %s at %d", text, refusal, reason, index)
		}
		if d.String() != "-1.50" {
			t.Errorf("%q changed the decimal to %v", text, d)
		}
	}
}

func TestWhatCannotBeCompared(t *testing.T) {
	for _, value := range []reflect.Type{reflect.TypeFor[number.Grammar](), reflect.TypeFor[number.IntegerFormat](),
		reflect.TypeFor[number.DecimalFormat](), reflect.TypeFor[number.FloatFormat](),
		reflect.TypeFor[number.RationalFormat](), reflect.TypeFor[number.ComplexFormat](),
		reflect.TypeFor[number.Form](), reflect.TypeFor[number.Decimal]()} {
		if value.Comparable() {
			t.Errorf("a %v can be compared", value)
		}
	}
}

// What a caller does to a big.Int or to a bound after it is given changes nothing.
func TestNothingIsShared(t *testing.T) {
	unscaled := big.NewInt(5)
	d := number.NewDecimalFromBigInt(unscaled, 0)
	options := parserOptions{Max: &d, MultipleOf: &d}
	parser := must(newParser(grammar{}, options))
	unscaled.SetInt64(7)
	d.Unscaled().SetInt64(8)
	if d.String() != "5" {
		t.Errorf("the decimal is now %v", d)
	}
	d = number.NewDecimal(1000, 0)
	if _, err := parser.ParseInt64("10"); err == nil {
		t.Error("the bound has moved")
	}
	first := must(parser.ParseBigInt("5"))
	first.SetInt64(9)
	if second := must(parser.ParseBigInt("5")); second.Int64() != 5 {
		t.Errorf("a second read is %v", second)
	}
}

func TestFormatFloat64ReadsBack(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	plain, every := standardParser, must(newParser(grammarOf(allSwitches, 0), parserOptions{}))
	for text, value := range map[string]float64{
		"0": 0, "-0": math.Copysign(0, -1), "1": 1, "0.1": 0.1, "100000000": 1e8, "1e+21": 1e21,
		"0.000001": 1e-6, "1e-07": 1e-7,
	} {
		if got := number.FormatFloat64(value); got != text {
			t.Errorf("got %q, want %q", got, text)
		}
	}
	for range 100_000 {
		value := math.Float64frombits(r.Uint64())
		text := number.FormatFloat64(value)
		parser := plain
		if math.IsNaN(value) || math.IsInf(value, 0) {
			parser = every
		}
		got, err := parser.ParseFloat64(text)
		if err != nil || got != value && !math.IsNaN(value) || math.IsNaN(value) != math.IsNaN(got) {
			t.Errorf("%v is written %q, and read back as %v, %v", value, text, got, err)
		}
	}
}

// A read of octets judges them where they are, and a read of a string, of a part of it, and neither
// allocates. A string made by string(b) for a read is made on the heap, since the read hands the
// text to a caller's refusal, so a caller who holds octets reads them by the Bytes form.
func TestReadsOfBytesAllocateNothing(t *testing.T) {
	document, hexadecimal := []byte(`[1234567890.25,0.1]`), []byte(`[0x1.8p-3]`)
	text, hexText := string(document), string(hexadecimal)
	least := number.NewDecimal(0, 0)
	boundedInteger := must(number.NewIntegerFormat(number.IntegerOptions{Min: &least, AllowIntegralDecimals: true}))
	boundedFloat := must(number.NewFloatFormat(number.FloatOptions{Min: &least}))
	single := must(number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32}))
	hex := must(number.NewFloatFormat(number.FloatOptions{AllowHexFloats: true}))
	for name, read := range map[string]func(){
		"Scan":  func() { must(number.Grammar{}.ScanBytes(document[1:])) },
		"Parse": func() { must(number.Grammar{}.Parse(text[1:14])) },
		"Int64": func() { must(number.StandardInteger.ParseInt64(text[1:11])) },
		"Int64 of a decimal, bounded": func() {
			must(boundedInteger.ParseInt64Range(text, 1, 11))
		},
		"Float64": func() { must(number.StandardFloat.ParseRange(text, 15, 18)) },
		"Float32": func() { must(single.ParseFloat32Bytes(document, 15, 18)) },
		"Float64, bounded": func() {
			must(boundedFloat.ParseBytes(document, 1, 11))
		},
		"HexFloat":          func() { must(hex.Parse(hexText[1:9])) },
		"HexFloat of bytes": func() { must(hex.ParseBytes(hexadecimal, 1, 9)) },
		"Int64 of bytes":    func() { must(number.StandardInteger.ParseInt64Bytes(document, 1, 11)) },
		"Float64 of bytes": func() {
			must(number.StandardFloat.ParseBytes(document, 15, 18))
		},
		"Valid of a decimal of bytes":  func() { number.StandardDecimal.ValidBytes(document, 1, 14) },
		"Valid of a rational of bytes": func() { number.StandardRational.ValidBytes(rationalOctets, 0, 4) },
	} {
		if n := testing.AllocsPerRun(100, read); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

var rationalOctets = []byte("-3/4")

// A decimal read from a part of a document keeps none of the document.
func TestAValueKeepsNoText(t *testing.T) {
	const megabyte = 1 << 20
	heap := func() uint64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	before := heap()
	var kept []number.Decimal
	for range 50 {
		document := "12.5" + strings.Repeat(" ", megabyte)
		kept = append(kept, must(standardParser.ParseDecimal(document[:2])), must(standardParser.ParseDecimal(document[:4])))
	}
	if after := heap(); after > before+10*megabyte {
		t.Errorf("%d decimals keep %d bytes", len(kept), after-before)
	}
	runtime.KeepAlive(kept)
}

// longTexts are of the greatest length, each the slowest of its kind, or a short text that stands
// for a long value.
func longTexts() []string {
	sevens := strings.Repeat("7", 1024)
	return []string{
		sevens,
		sevens[:1017] + "0e-1",
		sevens[:1017] + "e99999",
		"0x" + strings.Repeat("F", 1022),
		"0b" + strings.Repeat("1", 1022),
		"0x." + sevens[:1000] + "p-99999999",
		"0x" + sevens[:1000] + "p99999999", "0x1p-99999999999999999999999", "0x1p99999999999999999999999",
		// Beside 1e-8192 and 1e8192.
		"0x" + sevens[:1000] + "p-31212", "0x" + sevens[:1000] + "p23214", "0x1p-27214", "0x1p27214",
		"1" + strings.Repeat("_0", 511),
		"0." + strings.Repeat("0", 323) + "2470328229206232720" + sevens[:680],
		"0." + strings.Repeat("0", 1021) + "1",
		"1e1023", "1e-1023", "1e1024", "1e-1024", "1e308", "1e6144", "9e6144", "1e-6176", "9e-6176",
		"0e-9999", "1e6145", "1e-6177", "1e1000000000", "1e-1000000000", "1e-99999999999999999999999",
		"1e700000000", "1e-700000000", "1e99999999999999999999999", "0e99999999999999999999999",
		"0." + sevens[:500] + "e" + sevens[:500],
		"0." + sevens[:500] + "e-" + sevens[:500],
		sevens[:511] + "/" + sevens[:512],
		sevens[:500] + "e" + sevens[:10] + "+" + sevens[:500] + "i",
		sevens + "7",
	}
}

// No text costs more than its length says: not in time, and not in memory.
func TestNoTextIsCostly(t *testing.T) {
	grammar := grammarOf(allSwitches, 1024)
	step := must(must(newParser(grammar, parserOptions{})).ParseDecimal(strings.Repeat("7", 1024)))
	parsers := []testParser{
		must(newParser(grammar, parserOptions{AllowIntegralDecimals: true})),
		must(newParser(grammar, parserOptions{AllowIntegralDecimals: true, MultipleOf: &step,
			Min: new(number.NewDecimal(-1, 8192)), Max: new(number.NewDecimal(1, 8192))})),
		must(newParser(grammar, parserOptions{AllowIntegralDecimals: true,
			MultipleOf: new(number.NewDecimal(7, -8192)), Min: new(number.NewDecimal(1, -8192))})),
	}
	for _, text := range append(longTexts(), strings.Repeat("x", 1_000_000)) {
		reads := map[string]func(){
			"the grammar": func() {
				for _, read := range readers(grammar) {
					read(text)
				}
				if form, err := grammar.ParseRational(text); err == nil {
					form.Rat()
				}
			},
		}
		for i, parser := range parsers {
			suffix := " of parser " + strconv.Itoa(i)
			reads["int64"+suffix] = func() { parser.ParseInt64(text) }
			reads["BigInt"+suffix] = func() { parser.ParseBigInt(text) }
			reads["float64"+suffix] = func() { parser.ParseFloat64(text) }
			reads["hexadecimal"+suffix] = func() { parser.ParseHexFloat(text) }
			reads["Decimal"+suffix] = func() {
				if d, err := parser.ParseDecimal(text); err == nil {
					_, _ = d.String(), d.Cmp(step)
				}
			}
		}
		for name, read := range reads {
			const runs = 20
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			for range runs {
				read()
			}
			took := time.Since(start) / runs
			runtime.ReadMemStats(&after)
			// Far above what each takes, and far below what a power of ten written out would: the
			// slowest is some 0.1 ms, and the largest some 30 KB.
			if took > 20*time.Millisecond {
				t.Errorf("%s of %.40q, %d bytes, takes %v", name, text, len(text), took)
			}
			if used := (after.TotalAlloc - before.TotalAlloc) / runs; used > 100_000 {
				t.Errorf("%s of %.40q, %d bytes, allocates %d bytes", name, text, len(text), used)
			}
		}
	}
}

// A comparison of two decimals that a program makes writes out no power of ten.
func TestFarExponentsAreCompared(t *testing.T) {
	far, near := number.NewDecimal(1, math.MaxInt32), number.NewDecimal(math.MaxInt64, math.MinInt32)
	if far.Cmp(near) != 1 || near.Cmp(far) != -1 || far.Cmp(number.NewDecimal(10, math.MaxInt32-1)) != 0 {
		t.Error("far exponents are compared wrongly")
	}
}

// decimal128's range is read at its ends, and refused one past them, whatever the length.
func TestDecimalExponentEnds(t *testing.T) {
	parser := must(newParser(grammarOf(allSwitches, 1024), parserOptions{}))
	nines := strings.Repeat("9", 40)
	for _, c := range []struct {
		text      string
		unscaled  string
		exponent  int32
		exceeding bool
	}{
		{text: "1e6144", unscaled: "1", exponent: 6144},
		{text: "-9.99e6144", unscaled: "-999", exponent: 6142},
		{text: "10e6143", unscaled: "10", exponent: 6143},
		{text: "1e-6176", unscaled: "1", exponent: -6176},
		{text: "0.1e-6175", unscaled: "1", exponent: -6176},
		{text: nines + "e-6215", unscaled: nines, exponent: -6215},
		{text: "1e200", unscaled: "1", exponent: 200},
		{text: "1e1024", unscaled: "1", exponent: 1024},
		{text: "1e4932", unscaled: "1", exponent: 4932},
		{text: "1e6145", exceeding: true},
		{text: "-1e6145", exceeding: true},
		{text: "10e6144", exceeding: true},
		{text: "1e-6177", exceeding: true},
		{text: "0.1e-6176", exceeding: true},
		{text: nines + "e-6216", exceeding: true},
		{text: nines + "e6106", exceeding: true},
		{text: "1e9007199254740993", exceeding: true},
		{text: "1e-9007199254740993", exceeding: true},
		{text: "1e" + strings.Repeat("9", 500), exceeding: true},
		{text: "1e-" + strings.Repeat("9", 500), exceeding: true},
		// A zero is read whatever its exponent, its places held to 0 to 6,176.
		{text: "0e6144", unscaled: "0", exponent: 0},
		{text: "0e1000000000", unscaled: "0", exponent: 0},
		{text: "0.00", unscaled: "0", exponent: -2},
		{text: "0e-6176", unscaled: "0", exponent: -6176},
		{text: "0e-6177", unscaled: "0", exponent: -6176},
		{text: "-0.000e-9999", unscaled: "0", exponent: -6176},
		{text: "0e-9223372036854775808", unscaled: "0", exponent: -6176},
		{text: "0e-" + strings.Repeat("9", 500), unscaled: "0", exponent: -6176},
	} {
		d, err := parser.ParseDecimal(c.text)
		form := must(grammarOf(allSwitches, 1024).Parse(c.text))
		formValue, formErr := form.Decimal()
		if c.exceeding {
			refusal, ok := errors.AsType[*number.LimitError](err)
			if !ok || refusal.Limit != number.LimitExponent || refusal.Index != -1 ||
				refusal.Bound != 6144 && refusal.Bound != -6176 {
				t.Errorf("%.30q: got %v, %v", c.text, d, err)
			}
			if refusal, ok := errors.AsType[*number.LimitError](formErr); !ok || refusal.Limit != number.LimitExponent {
				t.Errorf("the form of %.30q: %v", c.text, formErr)
			}
			continue
		}
		if err != nil || d.Unscaled().String() != c.unscaled || d.Exponent() != c.exponent || formErr != nil || formValue.Cmp(d) != 0 {
			t.Errorf("%.30q: got %v, %v", c.text, d, err)
		}
	}
	// Under the default length too: it moves neither end.
	for text, want := range map[string]bool{"1e200": true, "1e1024": true, "1e6144": true, "1e6145": false} {
		_, err := standardParser.ParseDecimal(text)
		if (err == nil) != want {
			t.Errorf("%s by default: %v", text, err)
		}
	}
}

// The exponent is judged after the length and the form, and before the bounds and the step.
func TestDecimalExponentIsJudgedInOrder(t *testing.T) {
	grammar := grammarWith(number.GrammarOptions{MinLength: 3, MaxLength: 8})
	parser := must(newParser(grammar, parserOptions{
		Min: new(number.NewDecimal(1, 0)), Max: new(number.NewDecimal(100, 0)),
		MultipleOf: new(number.NewDecimal(5, 0)),
	}))
	constraint := func(text string) string {
		_, err := parser.ParseDecimal(text)
		if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
			return string(refusal.Constraint)
		}
		if refusal, ok := errors.AsType[*number.LimitError](err); ok {
			return string(refusal.Limit)
		}
		if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
			return fmt.Sprintf("%s at %d", refusal.Reason, refusal.Index)
		}
		return fmt.Sprint(err)
	}
	for text, want := range map[string]string{
		"1e100000000": "MaxLength", // Eleven code points.
		"1e":          "MinLength",
		"1e6145":      "EXPONENT",
		"-1e-6177":    "EXPONENT",
		"9e-6176":     "Min",
		"1e6144":      "Max",
		"1.5e0":       "MultipleOf",
		"0e-9999":     "Min",
	} {
		if got := constraint(text); got != want {
			t.Errorf("%s: got %s, want %s", text, got, want)
		}
	}
	// A text that is no number is refused for its form, whatever its exponent.
	wide := must(newParser(grammarOf(0, 128), parserOptions{}))
	for text, want := range map[string]number.SyntaxError{
		"1e6145x": {Reason: number.ReasonCharacter, Index: 6},
		"+1e6145": {Reason: number.ReasonCharacter, Index: 0},
	} {
		_, err := wide.ParseDecimal(text)
		if refusal, ok := errors.AsType[*number.SyntaxError](err); !ok || *refusal != want {
			t.Errorf("%s: got %v, want %v", text, err, want)
		}
	}
}

// A decimal's exponent is judged from the text, so one of any size costs what a short one does.
func TestAFarExponentCostsNothing(t *testing.T) {
	parser := must(newParser(grammarOf(allSwitches, 1024), parserOptions{}))
	far := strings.Repeat("9", 500)
	texts := []string{
		"1e1000000000", "1e-1000000000", "1e9223372036854775807", "-1e-9223372036854775808",
		"1e" + far, "1e-" + far, far + "e" + far, "0." + strings.Repeat("0", 400) + "1e" + far,
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	const runs = 1000
	for range runs {
		for _, text := range texts {
			if _, err := parser.ParseDecimal(text); err == nil {
				t.Fatalf("%.30q was read", text)
			}
		}
	}
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if took > 2*time.Second {
		t.Errorf("takes %v", took)
	}
	if used := (after.TotalAlloc - before.TotalAlloc) / (runs * uint64(len(texts))); used > 2048 {
		t.Errorf("a refusal allocates %d bytes", used)
	}
}
