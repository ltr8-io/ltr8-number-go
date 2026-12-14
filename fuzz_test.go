package number_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	number "github.com/ltr8-io/ltr8-number-go"
)

// FuzzRead asks every read of any bytes, and holds the answers to each other and to math/big.
func FuzzRead(f *testing.F) {
	for _, text := range append(longTexts(), "", "42", "-1_0.50e+0_3", "+0xFF", "0b1", ".5", "1.", "-.inf",
		".nan", "0x1.8p3", "3/4", "3-4i", "1e-400", "-0", "\x00", "\xed\xa0\x80", "1é") {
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
		single, singleErr := grammar.ParseFloat32(text)
		hex, hexErr := grammar.ParseHexFloat(text)
		for name, wrong := range map[string]bool{
			"Scan": scanErr != nil && end != 0, "Parse": err != nil && form.String()+string(form.Kind()) != "",
			"int64": intErr != nil && i != 0, "big.Int": bigErr != nil && b != nil,
			"float64": floatErr != nil && v != 0, "Decimal": decimalErr != nil && (d.Sign() != 0 || d.Exponent() != 0),
			"float32": singleErr != nil && single != 0, "hexadecimal": hexErr != nil && hex != 0,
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
		if floatErr == nil && v != nearest || floatErr != nil && !math.IsInf(nearest, 0) {
			t.Fatalf("the float64 is %v, %v, and the nearest %v", v, floatErr, nearest)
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

func checkRefusal(t *testing.T, name, text string, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if refusal, ok := errors.AsType[*number.ParseError](err); ok {
		atEnd := refusal.Index == len(text)
		if refusal.Index < 0 || refusal.Index > len(text) || (refusal.Reason == number.ReasonEnd) != atEnd {
			t.Fatalf("%s: %v, of a text of %d bytes", name, err, len(text))
		}
	} else if _, ok := errors.AsType[*number.ConstraintError](err); !ok {
		t.Fatalf("%s: an error of another type: %v", name, err)
	}
	if len(text) > 8 && strings.Contains(err.Error(), text) {
		t.Fatalf("%s: the error holds the text: %v", name, err)
	}
}
