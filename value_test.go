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

	number "github.com/ltr8-io/ltr8-number-go"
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
	grammar := grammarOf(allSwitches, 0)
	parser := must(number.NewParser(grammar, number.ParserOptions{}))
	for range 100_000 {
		text := randomDecimal(r)
		exact := ratOf(t, text)
		nearest, _ := exact.Float64()
		if strings.HasPrefix(text, "-") && exact.Sign() == 0 {
			nearest = math.Copysign(0, -1)
		}
		got, err := parser.ParseFloat64(text)
		if math.IsInf(nearest, 0) {
			if refusal, ok := errors.AsType[*number.ParseError](err); !ok || refusal.Reason != number.ReasonRange {
				t.Errorf("%q: got %v, %v, want a refusal for its range", text, got, err)
			}
		} else if err != nil || math.Float64bits(got) != math.Float64bits(nearest) {
			t.Errorf("%q: got %v, %v, want %v", text, got, err, nearest)
		}
		if direct, _ := strconv.ParseFloat(text, 64); err == nil && got != direct {
			t.Errorf("%q: got %v, and strconv %v", text, got, direct)
		}
		single, _ := exact.Float32()
		if got, err := grammar.ParseFloat32(text); err != nil || got != single {
			t.Errorf("%q: got the float32 %v, %v, want %v", text, got, err, single)
		}
	}
}

// An integer of a base is rounded once, its last bits included.
func TestBasedIntegersAreRoundedOnce(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	grammar := grammarOf(allSwitches, 1024)
	parser := must(number.NewParser(grammar, number.ParserOptions{}))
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
			if got, err := grammar.ParseFloat32(text); err != nil || got != single {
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
	parser := must(number.NewParser(grammarOf(allSwitches, 1024), number.ParserOptions{}))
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
		var options number.ParserOptions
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
		parser, err := number.NewParser(number.Grammar{}, options)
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
			for _, err := range []error{asDecimal, asFloat} {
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

// A float64 of 0 is judged by the value the text writes, however far below the least float64. The
// least bound is 1e-8192, and the digits of a text stand up to 1,023 places above its exponent.
func TestFarExponentsUnderABound(t *testing.T) {
	long := "1" + strings.Repeat("0", 1014)
	for _, c := range []struct {
		text     string
		below    int32
		admitted bool
	}{
		{"1e-5000", -4500, true},
		{"1e-4500", -4500, false},
		{"1e-4000", -4500, false},
		{"1e-8193", -8192, true},
		{"1e-8192", -8192, false},
		{long + "e-9207", -8192, true},
		{long + "e-9206", -8192, false},
	} {
		options := number.ParserOptions{ExclusiveMax: new(number.NewDecimal(1, c.below))}
		parser := must(number.NewParser(grammarOf(0, 1024), options))
		value, err := parser.ParseFloat64(c.text)
		refusal, refused := errors.AsType[*number.ConstraintError](err)
		if value != 0 || refused == c.admitted || refused && refusal.Constraint != number.ConstraintExclusiveMax {
			t.Errorf("%.8s…, %d bytes, below 1e%d: got %v, %v", c.text, len(c.text), c.below, value, err)
		}
	}
}

// What is beside a refusal is the zero value, and never the value refused.
func TestNoValueIsBesideARefusal(t *testing.T) {
	parser := must(number.NewParser(number.Grammar{}, number.ParserOptions{Max: new(number.NewDecimal(4, 0))}))
	i, intErr := parser.ParseInt64("5")
	b, bigErr := parser.ParseBigInt("5")
	v, floatErr := parser.ParseFloat64("5")
	d, decimalErr := parser.ParseDecimal("5")
	for _, err := range []error{intErr, bigErr, floatErr, decimalErr} {
		if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || refusal.Constraint != number.ConstraintMax {
			t.Errorf("got %v", err)
		}
	}
	if i != 0 || b != nil || v != 0 || d.Sign() != 0 {
		t.Errorf("got %d, %v, %v, %v", i, b, v, d)
	}
}

// The digits of a value are counted before a zero of its exponent is written out.
func TestValuesAreHeldToTheirDigits(t *testing.T) {
	grammar := must(number.NewGrammar(number.GrammarOptions{MaxLength: 10}))
	parser := must(number.NewParser(grammar, number.ParserOptions{AllowIntegralDecimals: true}))
	tooLong := number.ConstraintError{Constraint: number.ConstraintMaxLength, Limit: 10, Digits: true}
	for _, c := range []struct {
		text             string
		integer, decimal bool
	}{
		{"1e9", true, true},
		{"1e10", false, false},
		{"12e8", true, true},
		{"12e9", false, false},
		{"0e99", true, true},
		{"1e99999999", false, false},
		{"10e-1", true, true},
		{"0e-9", true, true},
		{"0e-10", true, false},
		{"100e-10", true, false}, // No integer at all, so the refusal is another.
	} {
		held := func(read string, err error, want bool) {
			refusal, refused := errors.AsType[*number.ConstraintError](err)
			if refused == want || refused && *refusal != tooLong {
				t.Errorf("%s of %q: %v", read, c.text, err)
			}
		}
		_, err := parser.ParseBigInt(c.text)
		held("ParseBigInt", err, c.integer)
		_, err = parser.ParseDecimal(c.text)
		held("ParseDecimal", err, c.decimal)
		form := must(grammar.Parse(c.text))
		if _, formErr := form.Decimal(); (formErr == nil) != c.decimal {
			t.Errorf("the form of %q: %v", c.text, formErr)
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
	grammar := must(number.NewGrammar(number.GrammarOptions{AllowRadixPrefixes: true, AllowSpecialValues: true, MaxLength: 30}))
	parser := must(number.NewParser(grammar, number.ParserOptions{}))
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
	if v, err := (number.Parser{}).ParseInt64("42"); v != 42 || err != nil {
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
		refusal, ok := errors.AsType[*number.ParseError](err)
		if !ok || *refusal != (number.ParseError{Reason: number.ReasonEnd}) {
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
	for _, text := range []string{`"1.50"`, `true`, `[1]`, `1e1024`} {
		if err := json.Unmarshal([]byte(text), &out.Price); err == nil || out.Price.String() != "1.50" {
			t.Errorf("%s: %v, %v", text, out.Price, err)
		}
	}
	if err := json.Unmarshal([]byte("1e1023"), &out.Price); err != nil || out.Price.String() != "1e1023" {
		t.Errorf("a value of 1,024 digits: %v, %v", out.Price, err)
	}
	keys, err := json.Marshal(map[string]number.Decimal{"a": {}})
	if err != nil || string(keys) != `{"a":0}` {
		t.Errorf("got %s, %v", keys, err)
	}
}

// A read holds 1,024 digits at most, and a write none.
func TestNotEveryDecimalReadsBack(t *testing.T) {
	hexadecimal := must(number.NewParser(grammarOf(allSwitches, 1024), number.ParserOptions{}))
	long := must(hexadecimal.ParseDecimal("0x" + strings.Repeat("f", 900)))
	if len(long.String()) != 1084 {
		t.Errorf("900 hexadecimal digits are written in %d", len(long.String()))
	}
	for _, c := range []struct {
		decimal number.Decimal
		digits  bool
	}{
		{number.NewDecimal(1, 1024), true},
		{number.NewDecimal(1, -1024), true},
		{long, false},
	} {
		var again number.Decimal
		err := json.Unmarshal(must(json.Marshal(c.decimal)), &again)
		want := number.ConstraintError{Constraint: number.ConstraintMaxLength, Limit: 1024, Digits: c.digits}
		if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || *refusal != want {
			t.Errorf("%.20s: got %v, want %v", c.decimal, err, &want)
		}
	}
}

// Packages such as encoding/xml and flag give UnmarshalText a text that no JSON parser has read.
func TestDecimalFromText(t *testing.T) {
	var d number.Decimal
	if err := d.UnmarshalText([]byte("-1.50")); err != nil || d.String() != "-1.50" {
		t.Errorf("got %v, %v", d, err)
	}
	for text, index := range map[string]int{
		"+5": 0, ".5": 0, "1_0": 1, "0x1": 1, ".nan": 0, " 5": 0, "5 ": 1, "null": 0,
	} {
		refusal, ok := errors.AsType[*number.ParseError](d.UnmarshalText([]byte(text)))
		if !ok || *refusal != (number.ParseError{Reason: number.ReasonCharacter, Index: index}) {
			t.Errorf("%q: got %v, want %s at %d", text, refusal, number.ReasonCharacter, index)
		}
		if d.String() != "-1.50" {
			t.Errorf("%q changed the decimal to %v", text, d)
		}
	}
}

func TestWhatCannotBeCompared(t *testing.T) {
	for _, value := range []any{number.Grammar{}, number.Parser{}, number.Form{}, number.Decimal{}} {
		if reflect.TypeOf(value).Comparable() {
			t.Errorf("a %T can be compared", value)
		}
	}
}

// What a caller does to a big.Int or to a bound after it is given changes nothing.
func TestNothingIsShared(t *testing.T) {
	unscaled := big.NewInt(5)
	d := number.NewDecimalFromBigInt(unscaled, 0)
	options := number.ParserOptions{Max: &d, MultipleOf: &d}
	parser := must(number.NewParser(number.Grammar{}, options))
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
	plain, every := number.Parser{}, must(number.NewParser(grammarOf(allSwitches, 0), number.ParserOptions{}))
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

// A caller who holds bytes writes string(b). For a short number that is on the stack, as long as no
// read keeps the text.
func TestReadsOfBytesAllocateNothing(t *testing.T) {
	document := []byte(`[1234567890.25,0.1]`)
	options := number.ParserOptions{Min: new(number.NewDecimal(0, 0)), AllowIntegralDecimals: true}
	bounded := must(number.NewParser(number.Grammar{}, options))
	for name, read := range map[string]func(){
		"Scan":  func() { must(number.Grammar{}.ScanBytes(document[1:])) },
		"Parse": func() { must(number.Grammar{}.Parse(string(document[1:14]))) },
		"Int64": func() { must(number.Parser{}.ParseInt64(string(document[1:11]))) },
		"Int64 of a decimal, bounded": func() {
			must(bounded.ParseInt64(string(document[1:11])))
		},
		"Float64": func() { must(number.Parser{}.ParseFloat64(string(document[15:18]))) },
	} {
		if n := testing.AllocsPerRun(100, read); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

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
		kept = append(kept, must(number.Parser{}.ParseDecimal(document[:2])), must(number.Parser{}.ParseDecimal(document[:4])))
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
		"1" + strings.Repeat("_0", 511),
		"0." + strings.Repeat("0", 323) + "2470328229206232720" + sevens[:680],
		"0." + strings.Repeat("0", 1021) + "1",
		"1e1023", "1e-1023", "1e1024", "1e-1024", "1e308", "1e-99999999999999999999999",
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
	step := must(must(number.NewParser(grammar, number.ParserOptions{})).ParseDecimal(strings.Repeat("7", 1024)))
	parsers := []number.Parser{
		must(number.NewParser(grammar, number.ParserOptions{AllowIntegralDecimals: true})),
		must(number.NewParser(grammar, number.ParserOptions{AllowIntegralDecimals: true, MultipleOf: &step,
			Min: new(number.NewDecimal(-1, 8192)), Max: new(number.NewDecimal(1, 8192))})),
		must(number.NewParser(grammar, number.ParserOptions{AllowIntegralDecimals: true,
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
			// slowest is some 0.1 ms, and the largest some 20 KB.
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
