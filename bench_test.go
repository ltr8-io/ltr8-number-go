package number_test

import (
	"errors"
	"strings"
	"testing"

	number "ltr8.io/number"
)

func long() grammar {
	return grammarWith(number.GrammarOptions{MaxLength: number.MaxLengthLimit})
}

func BenchmarkRead(b *testing.B) {
	step := must(long().Parse(strings.Repeat("7", 1024)))
	options := parserOptions{Min: new(number.NewDecimal(-1, 0)), MultipleOf: new(must(step.Decimal()))}
	plain, stepped := must(newParser(long(), parserOptions{})), must(newParser(long(), options))
	hex := grammarWith(number.GrammarOptions{MaxLength: 1024, AllowRadixPrefixes: true})
	hexadecimal := must(newParser(hex, parserOptions{}))
	digits := strings.Repeat("7", 1024)
	// Beside half of the least float64, where strconv takes its slowest way.
	halfway := "0." + strings.Repeat("0", 323) + "2470328229206232720" + strings.Repeat("7", 680)

	run := func(name, text string, read func(string) error) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := read(text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	integer64 := func(text string) error { _, err := plain.ParseInt64(text); return err }
	float := func(text string) error { _, err := plain.ParseFloat64(text); return err }
	integer := func(text string) error { _, err := plain.ParseBigInt(text); return err }
	decimal := func(text string) error { _, err := plain.ParseDecimal(text); return err }
	run("int64/42", "42", integer64)
	run("float64/0.1", "0.1", float)
	run("decimal/1.50", "1.50", decimal)
	run("float64/1024", "1."+digits[:1022], float)
	run("float64/halfway", halfway, float)
	run("integer/1024", digits, integer)
	run("decimal/1024", digits, decimal)
	run("decimal/hexadecimal", "0x"+strings.Repeat("F", 1022), func(text string) error {
		_, err := hexadecimal.ParseDecimal(text)
		return err
	})
	run("decimal/step", "0e-1023", func(text string) error { _, err := stepped.ParseDecimal(text); return err })
	run("decimal/step-digits", digits, func(text string) error { _, err := stepped.ParseDecimal(text); return err })
	run("form/1024", digits, func(text string) error { _, err := long().Parse(text); return err })
	run("float32/0.1", "0.1", func(text string) error { _, err := plain.ParseFloat32(text); return err })
	run("hex/0x1.8p-3", "0x1.8p-3", func(text string) error { _, err := plain.ParseHexFloat(text); return err })
	bounded := func(bound number.Decimal) func(string) error {
		parser := must(newParser(long(), parserOptions{Min: &bound, MultipleOf: &bound}))
		return func(text string) error {
			_, err := parser.ParseHexFloat(text)
			if _, ok := errors.AsType[*number.ConstraintError](err); ok {
				return nil
			}
			return err
		}
	}
	run("hex/cents", "0x1.8p3", bounded(number.NewDecimal(1, -2)))
	run("hex/far", "0x1p-99999999999999999999", bounded(number.NewDecimal(1, -2)))
	run("hex/beside-the-least-bound", "0x1p-27213", bounded(number.NewDecimal(1, -8192)))
	// A bound that rounds to an infinity makes no format, and a text past the greatest float is
	// refused for RefuseOverflow before the step (ltr8-io/ltr8-number#93), so the step of many
	// digits and of a great power is judged alone, of the greatest and the least power of two.
	stepOnly := func(bound number.Decimal) func(string) error {
		parser := must(newParser(long(), parserOptions{MultipleOf: &bound}))
		return func(text string) error {
			_, err := parser.ParseHexFloat(text)
			if _, ok := errors.AsType[*number.ConstraintError](err); ok {
				return nil
			}
			return err
		}
	}
	run("hex/a-step-of-many-digits", "0x1p1023", stepOnly(must(step.Decimal())))
	run("hex/a-step-of-a-great-power", "0x1p-1074", stepOnly(number.NewDecimal(1, 8192)))
	b.Run("bounds", func(b *testing.B) {
		most := must(step.BigInt())
		options := parserOptions{
			Min:        new(number.NewDecimalFromBigInt(most, -8192)),
			Max:        new(number.NewDecimalFromBigInt(most, 8192)),
			MultipleOf: new(number.NewDecimalFromBigInt(most, -2048)),
		}
		for b.Loop() {
			must(newParser(long(), options))
		}
	})
}

// What a refusal's count costs: a text past MaxLength is counted whole for the error, in code
// points, and Valid counts it no further than the bound.
func BenchmarkTheCount(b *testing.B) {
	for _, c := range []struct{ name, text string }{
		{"ASCII", strings.Repeat("1", 1000)},
		{"characters of 2 to 4 octets", strings.Repeat("é一\U0001F600", 1000/3)},
		{"ill-formed octets", strings.Repeat("\xe2\x82\xff", 1000/3)},
	} {
		b.Run("Parse/"+c.name, func(b *testing.B) {
			for b.Loop() {
				number.StandardInteger.ParseInt64(c.text)
			}
		})
		b.Run("Valid/"+c.name, func(b *testing.B) {
			for b.Loop() {
				number.StandardInteger.Valid(c.text)
			}
		})
	}
}
