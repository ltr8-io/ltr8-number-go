package number_test

import (
	"errors"
	"strings"
	"testing"

	number "github.com/ltr8-io/ltr8-number-go"
)

func long() number.Grammar {
	return must(number.NewGrammar(number.GrammarOptions{MaxLength: number.MaxLengthLimit}))
}

func BenchmarkRead(b *testing.B) {
	step := must(long().Parse(strings.Repeat("7", 1024)))
	options := number.ParserOptions{Min: new(number.NewDecimal(-1, 0)), MultipleOf: new(must(step.Decimal()))}
	plain, stepped := must(number.NewParser(long(), number.ParserOptions{})), must(number.NewParser(long(), options))
	hex := must(number.NewGrammar(number.GrammarOptions{MaxLength: 1024, AllowRadixPrefixes: true}))
	hexadecimal := must(number.NewParser(hex, number.ParserOptions{}))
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
		parser := must(number.NewParser(long(), number.ParserOptions{Min: &bound, MultipleOf: &bound}))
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
	run("hex/a-step-of-many-digits", "0x1p27213", bounded(must(step.Decimal())))
	run("hex/a-step-of-a-great-power", "0x1p27214", bounded(number.NewDecimal(1, 8192)))
	b.Run("bounds", func(b *testing.B) {
		most := must(step.BigInt())
		options := number.ParserOptions{
			Min:        new(number.NewDecimalFromBigInt(most, -8192)),
			Max:        new(number.NewDecimalFromBigInt(most, 8192)),
			MultipleOf: new(number.NewDecimalFromBigInt(most, -2048)),
		}
		for b.Loop() {
			must(number.NewParser(long(), options))
		}
	})
}
