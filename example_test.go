package number_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"

	number "ltr8.io/number"
)

func Example() {
	var parser number.Parser // JSON's number, of at most 128 code points

	count, err := parser.ParseInt64("42")
	fmt.Println(count, err)
	tenth, err := parser.ParseFloat64("0.1") // the nearest float64
	fmt.Println(tenth, err)
	wide, err := parser.ParseBigInt("123456789012345678901234567890")
	fmt.Println(wide, err)
	price, err := parser.ParseDecimal("1.50") // exact: 150, and a power of ten of -2
	fmt.Println(price, price.Unscaled(), price.Exponent(), err)

	_, err = parser.ParseInt64("4x")
	fmt.Println(err)
	// Output:
	// 42 <nil>
	// 0.1 <nil>
	// 123456789012345678901234567890 <nil>
	// 1.50 150 -2 <nil>
	// number: unexpected character at index 1
}

func ExampleNewParser() {
	grammar, err := number.NewGrammar(number.GrammarOptions{AllowSeparators: true})
	if err != nil {
		panic(err)
	}
	cents, err := number.NewParser(grammar, number.ParserOptions{
		Min:        new(number.NewDecimal(0, 0)),
		MultipleOf: new(number.NewDecimal(1, -2)), // 1 × 10^-2
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(cents.ParseFloat64("1_000.30"))
	fmt.Println(cents.ParseFloat64("0.305"))
	fmt.Println(cents.ParseFloat64("-1"))
	// Output:
	// 1000.3 <nil>
	// 0 number: value is refused by MultipleOf
	// 0 number: value is refused by Min
}

func ExampleParser_ParseFloat64() {
	fmt.Println(number.Parser{}.ParseFloat64("1e999"))

	finite, err := number.NewParser(number.Grammar{}, number.ParserOptions{RefuseOverflow: true})
	if err != nil {
		panic(err)
	}
	fmt.Println(finite.ParseFloat64("1e999"))
	fmt.Println(finite.ParseFloat64("1e-400"))
	// Output:
	// +Inf <nil>
	// 0 number: the value is past the greatest float, and RefuseOverflow is set
	// 0 <nil>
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

func ExampleGrammar_ScanBytes() {
	document := []byte(`{"size": 12.5, "name": "a"}`)
	at := 9 // where a number opens

	end, err := number.Grammar{}.ScanBytes(document[at:])
	if err != nil {
		panic(err)
	}
	size, err := number.Parser{}.ParseFloat64(string(document[at : at+end]))
	fmt.Println(end, size, err)
	// Output:
	// 4 12.5 <nil>
}

func ExampleGrammar_ParseRational() {
	form, err := number.Grammar{}.ParseRational("-6/4")
	fmt.Println(form.Sign(), form.Numerator(), form.Denominator(), form.Rat(), err)
	// Output:
	// - 6 4 -3/2 <nil>
}

func ExampleParseError() {
	_, err := number.Parser{}.ParseInt64("1.5")

	if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
		fmt.Println(refusal.Reason, refusal.Index)
	}
	// Output:
	// DECIMAL 1
}

func ExampleConstraintError() {
	digits := strings.Repeat("9", 617) // as many as an integer of 2,048 bits

	_, err := number.Parser{}.ParseBigInt(digits)
	if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
		fmt.Println(refusal.Constraint, refusal.Bound)
	}

	grammar, err := number.NewGrammar(number.GrammarOptions{MaxLength: 1000})
	if err != nil {
		panic(err)
	}
	long, err := number.NewParser(grammar, number.ParserOptions{})
	if err != nil {
		panic(err)
	}
	modulus, err := long.ParseBigInt(digits)
	fmt.Println(modulus.BitLen(), err)
	// Output:
	// MaxLength 128
	// 2050 <nil>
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

// Every example of the README is one of these, so that it is run.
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
