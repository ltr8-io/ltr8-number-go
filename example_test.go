package number_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"

	number "ltr8.io/number"
)

func Example() {
	count, err := number.StandardInteger.ParseInt64("42")
	fmt.Println(count, err)
	tenth, err := number.StandardFloat.Parse("0.1") // the nearest float64
	fmt.Println(tenth, err)
	wide, err := number.StandardInteger.Parse("123456789012345678901234567890")
	fmt.Println(wide, err)
	price, err := number.StandardDecimal.Parse("1.50") // exact: 150, and a power of ten of -2
	fmt.Println(price, price.Unscaled(), price.Exponent(), err)
	written, err := number.StandardFloat.Append(nil, 1e21)
	fmt.Println(string(written), err)
	// Output:
	// 42 <nil>
	// 0.1 <nil>
	// 123456789012345678901234567890 <nil>
	// 1.50 150 -2 <nil>
	// 1e+21 <nil>
}

func ExampleNewFloatFormat() {
	cents, err := number.NewFloatFormat(number.FloatOptions{
		AllowSeparators: true,
		Min:             new(number.NewDecimal(0, 0)),
		MultipleOf:      new(number.NewDecimal(1, -2)), // 1 × 10^-2
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(cents.Parse("1_000.30"))
	fmt.Println(cents.Parse("0.305"))
	fmt.Println(cents.Parse("-1"))
	// Output:
	// 1000.3 <nil>
	// 0 number: the value is refused by MultipleOf
	// 0 number: the value is refused by Min
}

func ExampleFloatFormat_Append() {
	for _, value := range []float64{0.1, math.Copysign(0, -1), 100, 1e21, 1.5e-7} {
		out, _ := number.StandardFloat.Append(nil, value)
		fmt.Println(string(out))
	}
	decimals := []number.Decimal{
		number.NewDecimal(150, -2), number.NewDecimal(15, 2), number.NewDecimal(0, 3),
	}
	for _, value := range decimals {
		out, _ := number.StandardDecimal.Append(nil, value)
		fmt.Println(string(out))
	}
	// Output:
	// 0.1
	// -0
	// 100
	// 1e+21
	// 1.5e-7
	// 1.50
	// 1.5e+3
	// 0
}

func ExampleRationalFormat_AppendTerms() {
	terms, err := number.StandardRational.AppendTerms(nil, big.NewInt(6), big.NewInt(4))
	fmt.Println(string(terms), err)
	half, err := number.StandardRational.Parse("6/4")
	fmt.Println(half, err)
	pair := func(re, im number.Decimal) [2]number.Decimal { return [2]number.Decimal{re, im} }
	parts, err := number.ParseComplexValue(number.StandardComplex, "1.5-2i", pair)
	fmt.Println(parts, err)
	z, err := number.StandardComplex.AppendParts(nil, number.NewDecimal(42, 0), number.Decimal{})
	fmt.Println(string(z), err)
	// Output:
	// 6/4 <nil>
	// 3/2 <nil>
	// [1.5 -2] <nil>
	// 42+0i <nil>
}

func ExampleDecimalWriter_Append() {
	places := new(int64(2))
	rounded, err := number.NewDecimalWriter(number.DecimalWriterOptions{MaxFractionDigits: places})
	if err != nil {
		panic(err)
	}
	for _, value := range []number.Decimal{
		number.NewDecimal(125, -3), number.NewDecimal(135, -3), number.NewDecimal(15, 2),
	} {
		out, _ := rounded.Append(nil, value)
		fmt.Printf("%s ", out)
	}
	fmt.Println()
	// Output:
	// 0.12 0.14 1500
}

func ExampleFloatFormat_Parse() {
	fmt.Println(number.StandardFloat.Parse("1e999"))

	infinite, err := number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true})
	if err != nil {
		panic(err)
	}
	fmt.Println(infinite.Parse("1e999"))
	fmt.Println(infinite.Parse("1e-400"))
	// Output:
	// 0 number: the value rounds to an infinity, which the read does not answer
	// +Inf <nil>
	// 0 <nil>
}

func ExampleParseHexFloat32() {
	f, err := number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32})
	if err != nil {
		panic(err)
	}
	fmt.Println(number.ParseHexFloat32(f, "0x1.8p3"))
	fmt.Println(number.ParseHexFloat(f, "1.5"))
	// Output:
	// 12 <nil>
	// 0 number: unexpected character at index 0
}

func ExampleIntegerSize() {
	octet, err := number.NewIntegerFormat(number.IntegerOptions{Size: &number.IntegerSize{Bits: 8}})
	if err != nil {
		panic(err)
	}
	fmt.Println(octet.ParseUint64("255"))
	fmt.Println(octet.ParseUint64("256"))
	fmt.Println(octet.ParseInt64("-1"))
	// Output:
	// 255 <nil>
	// 0 number: the value is outside the unsigned size of 8 bits
	// 0 number: the value is outside the unsigned size of 8 bits
}

func ExampleFloatFormat_ParseBytes() {
	document := []byte(`{"size": 12.5, "name": "a"}`)
	at := 9 // where a number opens

	end, err := number.Grammar{}.ScanBytes(document[at:])
	if err != nil {
		panic(err)
	}
	size, err := number.StandardFloat.ParseBytes(document, at, at+end)
	fmt.Println(end, size, err)
	// Output:
	// 4 12.5 <nil>
}

func ExampleDecimal() {
	a, b := number.NewDecimal(150, -2), number.NewDecimal(15, -1)
	fmt.Println(a, b, a.Cmp(b) == 0)

	raw, err := json.Marshal(map[string]number.Decimal{"price": a})
	fmt.Println(string(raw), err)

	// math/big computes with one.
	sum, _ := new(big.Rat).SetString(a.String())
	sum.Add(sum, big.NewRat(1, 3))
	fmt.Println(sum)
	// Output:
	// 1.50 1.5 true
	// {"price":1.50} <nil>
	// 11/6
}

func ExampleSyntaxError() {
	_, err := number.StandardInteger.ParseInt64("1.5")

	if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	// Output:
	// DECIMAL 1
}

func ExampleConstraintError() {
	digits := strings.Repeat("9", 617) // as many as an integer of 2,048 bits

	_, err := number.StandardInteger.Parse(digits)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
		fmt.Println(refusal.Constraint, refusal.Count, refusal.Bound)
	}

	long, err := number.NewIntegerFormat(number.IntegerOptions{MaxLength: new(int64(1000))})
	if err != nil {
		panic(err)
	}
	modulus, err := long.Parse(digits)
	fmt.Println(modulus.BitLen(), err)
	// Output:
	// MaxLength 617 128
	// 2050 <nil>
}

func ExampleGrammar_Parse() {
	grammar, err := number.NewGrammar(number.GrammarOptions{AllowRadixPrefixes: true})
	if err != nil {
		panic(err)
	}
	for _, text := range []string{"0xFF", "-1.50e3"} {
		form, err := grammar.Parse(text)
		if err != nil {
			panic(err)
		}
		switch form.Kind() {
		case number.KindInteger, number.KindBasedInteger:
			value, err := form.Int64()
			fmt.Println(form.Radix(), form.Digits(), value, err)
		case number.KindFloat:
			fmt.Println(form.Sign(), form.Digits(), form.Fraction(), form.Exponent())
		}
	}
	// Output:
	// 16 FF 255 <nil>
	// - 1 50 3
}

func ExampleGrammar_ParseRational() {
	form, err := number.Grammar{}.ParseRational("-6/4")
	fmt.Println(form.Sign(), form.Numerator(), form.Denominator(), form.Rat(), err)
	// Output:
	// - 6 4 -3/2 <nil>
}

func TestReadmeExamplesAreRun(t *testing.T) {
	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(blocks) < 4 {
		t.Errorf("the README has %d examples", len(blocks))
	}
	unindented := regexp.MustCompile(`(?m)^[\t ]+`)
	run := unindented.ReplaceAllString(string(source), "")
	for _, block := range blocks {
		if !strings.Contains(run, unindented.ReplaceAllString(block[1], "")) {
			t.Errorf("no example test has this of the README:\n%s", block[1])
		}
	}
}
