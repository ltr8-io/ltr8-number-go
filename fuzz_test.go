package number_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

	number "ltr8.io/number"
)

// FuzzRead asks every read of any bytes, and holds the answers to each other and to math/big.
func FuzzRead(f *testing.F) {
	for _, text := range append(longTexts(), "", "42", "-1_0.50e+0_3", "+0xFF", "0b1", ".5", "1.", "-.inf",
		".nan", "0x1.8p3", "-0xC_0p-3", "0x.1p1_030", "0x1.ffffffp127", "3/4", "3-4i", "1e-400", "-0", "\x00", "\xed\xa0\x80", "1é") {
		f.Add(text, uint8(allSwitches))
		f.Add(text, uint8(0))
	}
	f.Fuzz(func(t *testing.T, text string, switches uint8) {
		grammar := grammarOf(int(switches), number.MaxLengthLimit)
		parser := must(number.NewParser(grammar, number.ParserOptions{AllowIntegralDecimals: true}))

		form, err := grammar.Parse(text)
		end, scanErr := grammar.Scan(text)
		bytesEnd, bytesErr := grammar.ScanBytes([]byte(text))
		if bytesEnd != end || fmt.Sprint(bytesErr) != fmt.Sprint(scanErr) {
			t.Fatalf("Scan: %d, %v, and ScanBytes: %d, %v", end, scanErr, bytesEnd, bytesErr)
		}
		if scanErr == nil && end <= number.MaxLengthLimit && !grammar.Valid(text[:end]) {
			t.Fatalf("Scan ends at %d, and that is no number", end)
		}
		for name, read := range readers(grammar) {
			checkRefusal(t, name, text, read(text))
		}
		i, intErr := parser.ParseInt64(text)
		b, bigErr := parser.ParseBigInt(text)
		v, floatErr := parser.ParseFloat64(text)
		d, decimalErr := parser.ParseDecimal(text)
		for name, err := range map[string]error{
			"int64": intErr, "big.Int": bigErr, "float64": floatErr, "Decimal": decimalErr,
		} {
			checkRefusal(t, name, text, err)
		}
		// What is beside a refusal is the zero value, as is usual in Go.
		single, singleErr := parser.ParseFloat32(text)
		hex, hexErr := parser.ParseHexFloat(text)
		hexSingle, hexSingleErr := parser.ParseHexFloat32(text)
		if fmt.Sprint(hexSingleErr) != fmt.Sprint(hexErr) || fmt.Sprint(singleErr) != fmt.Sprint(floatErr) {
			t.Fatalf("a text that one float has and another has not: %v, %v, %v, %v", floatErr, singleErr, hexErr, hexSingleErr)
		}
		checkHexFloat(t, text, hex, hexSingle, hexErr)
		for name, wrong := range map[string]bool{
			"Scan": scanErr != nil && end != 0, "Parse": err != nil && form.String()+string(form.Kind()) != "",
			"int64": intErr != nil && i != 0, "big.Int": bigErr != nil && b != nil,
			"float64": floatErr != nil && v != 0, "Decimal": decimalErr != nil && (d.Sign() != 0 || d.Exponent() != 0),
			"float32": singleErr != nil && single != 0, "hexadecimal": hexErr != nil && hex != 0,
			"hexadecimal float32": hexSingleErr != nil && hexSingle != 0,
		} {
			if wrong {
				t.Fatalf("%s: a value beside a refusal", name)
			}
		}
		if err != nil {
			if intErr == nil || bigErr == nil || floatErr == nil || decimalErr == nil {
				t.Fatalf("a value is read of what is no number: %v", err)
			}
			return
		}
		if scanErr != nil || end != len(text) {
			t.Fatalf("a number of %d bytes is scanned to %d, %v", len(text), end, scanErr)
		}
		if form.Kind() == number.KindNaN || form.Kind() == number.KindInfinity {
			if floatErr != nil || math.IsNaN(v) != (form.Kind() == number.KindNaN) || decimalErr == nil {
				t.Fatalf("a special value: %v, %v, %v", v, floatErr, decimalErr)
			}
			return
		}
		if intErr == nil && (bigErr != nil || b.Int64() != i || !b.IsInt64()) {
			t.Fatalf("int64 %d, and big.Int %v, %v", i, b, bigErr)
		}
		if bigErr == nil && intErr != nil && b.IsInt64() {
			t.Fatalf("big.Int %v, and no int64: %v", b, intErr)
		}
		if decimalErr != nil {
			return
		}
		exact := ratOf(t, d.String())
		// math/big reads no exponent past an int64, which a zero may have.
		if strings.Trim(form.Digits()+form.Fraction(), "0_") == "" {
			if d.Sign() != 0 {
				t.Fatalf("a zero is %v", d)
			}
		} else if direct := ratOf(t, text); direct.Cmp(exact) != 0 {
			t.Fatalf("the decimal is %v", d)
		}
		if bigErr == nil && (!exact.IsInt() || exact.Num().Cmp(b) != 0) {
			t.Fatalf("the decimal is %v, and big.Int %v", d, b)
		}
		nearest, _ := exact.Float64()
		if floatErr != nil || v != nearest {
			t.Fatalf("the float64 is %v, %v, and the nearest %v", v, floatErr, nearest)
		}
		if nearest, _ := exact.Float32(); single != nearest {
			t.Fatalf("the float32 is %v, and the nearest %v", single, nearest)
		}
		raw, err := json.Marshal(d)
		if err != nil || string(raw) != d.String() {
			t.Fatalf("the decimal's JSON is %s, %v", raw, err)
		}
		// What is written may be longer than any text that is read: an integer of a base in decimal.
		if len(raw) <= number.MaxLengthLimit {
			var again number.Decimal
			if err := json.Unmarshal(raw, &again); err != nil || again.String() != d.String() {
				t.Fatalf("%v is read back as %v, %v", d, again, err)
			}
		}
	})
}

// A hexadecimal float is held to math/big, and its judgement by a bound and a step to exact
// fractions. The bounds are near the text's own value, so that a comparison is often a near one.
func checkHexFloat(t *testing.T, text string, double float64, single float32, err error) {
	t.Helper()
	_, exponent, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(text), "_", ""), "p")
	if power, powerErr := strconv.Atoi(exponent); err != nil || powerErr != nil || power < -3000 || power > 3000 {
		return // math/big would write out the power of two.
	}
	exact := ratOf(t, text)
	if nearest, _ := exact.Float64(); double != nearest {
		t.Fatalf("the float64 is %v, and the nearest %v", double, nearest)
	}
	if nearest, _ := exact.Float32(); single != nearest {
		t.Fatalf("the float32 is %v, and the nearest %v", single, nearest)
	}
	near := number.NewDecimal(int64(len(text)), 0)
	if digits := new(big.Float).SetRat(exact).Text('e', 3); exact.Sign() != 0 {
		near = must(decimalOf(strings.Replace(digits, "e+", "e", 1)))
	}
	order := exact.Cmp(ratOf(t, near.String()))
	for constraint, broken := range map[number.Constraint]bool{
		number.ConstraintMin: order < 0, number.ConstraintExclusiveMin: order <= 0,
		number.ConstraintMax: order > 0, number.ConstraintExclusiveMax: order >= 0,
		number.ConstraintMultipleOf: !new(big.Rat).Quo(exact, big.NewRat(3, 2000)).IsInt(),
	} {
		var options number.ParserOptions
		switch constraint {
		case number.ConstraintMin:
			options.Min = &near
		case number.ConstraintExclusiveMin:
			options.ExclusiveMin = &near
		case number.ConstraintMax:
			options.Max = &near
		case number.ConstraintExclusiveMax:
			options.ExclusiveMax = &near
		case number.ConstraintMultipleOf:
			options.MultipleOf = new(number.NewDecimal(15, -4))
		}
		parser := must(number.NewParser(grammarOf(allSwitches, number.MaxLengthLimit), options))
		if _, err := parser.ParseHexFloat(text); (err != nil) != broken {
			t.Fatalf("%s of %v, or a step of 15e-4: %v, want it broken: %t", constraint, near, err, broken)
		}
	}
}

func checkRefusal(t *testing.T, name, text string, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
		atEnd := refusal.Index == len(text)
		if refusal.Index < 0 || refusal.Index > len(text) || (refusal.Reason == number.ReasonEnd) != atEnd {
			t.Fatalf("%s: %v, of a text of %d bytes", name, err, len(text))
		}
	} else if _, ok := errors.AsType[*number.ConstraintError](err); !ok {
		if _, ok := errors.AsType[*number.LimitError](err); !ok {
			t.Fatalf("%s: an error of another type: %v", name, err)
		}
	}
	if _, ok := errors.AsType[number.ParserError](err); !ok {
		t.Fatalf("%s: a refusal that is no ParserError: %v", name, err)
	}
	if len(text) > 8 && strings.Contains(err.Error(), text) {
		t.Fatalf("%s: the error holds the text: %v", name, err)
	}
}
