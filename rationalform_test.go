package number_test

import (
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"

	"ltr8.io/number"
)

// ratOfTerms is a rational's value from its terms read as decimal digits, separators left out.
func ratOfTerms(sign, numerator, denominator string) *big.Rat {
	n, _ := new(big.Int).SetString(strings.ReplaceAll(numerator, "_", ""), 10)
	d, _ := new(big.Int).SetString(strings.ReplaceAll(denominator, "_", ""), 10)
	if sign == "-" {
		n.Neg(n)
	}
	return new(big.Rat).SetFrac(n, d)
}

// Each term of a RationalForm is read as decimal digits, whatever zeros it opens with: math/big
// takes a leading 0 as octal's prefix.
func TestARationalFormsTermsAreDecimal(t *testing.T) {
	zeros := must(number.NewGrammar(number.GrammarOptions{AllowLeadingZeros: true}))
	all := must(number.NewGrammar(number.GrammarOptions{AllowLeadingZeros: true, AllowPlusSign: true,
		AllowLeadingPoint: true, AllowSeparators: true, AllowRadixPrefixes: true, AllowSpecialValues: true}))
	for _, c := range []struct {
		grammar number.Grammar
		text    string
		want    string
	}{
		// The texts of choice-leading-zeros.rational.{both,zeros}.{json,all-on}.{23,25}.
		{zeros, "1/010", "1/10"},
		{zeros, "1/0010", "1/10"},
		{all, "1/010", "1/10"},
		{all, "1/0010", "1/10"},
		{zeros, "010/3", "10/3"},
		{zeros, "08/09", "8/9"},
		{zeros, "-007/0021", "-1/3"},
		{all, "+0_10/0_3", "10/3"},
		{zeros, "0/07", "0"},
	} {
		form, err := c.grammar.ParseRational(c.text)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		want, _ := new(big.Rat).SetString(c.want)
		if got := form.Rat(); got.Cmp(want) != 0 {
			t.Errorf("%q: Rat is %v, want %v", c.text, got, want)
		}
	}
	// The grammar reads no term of a base's prefix, so none reaches Rat.
	for _, text := range []string{"0x10/3", "1/0x10", "0b1/1", "0o7/1", "1/0b1"} {
		if _, err := all.ParseRational(text); err == nil {
			t.Errorf("%q: the grammar reads a term of a base's prefix", text)
		}
	}
}

// A run of rationals with zeros before the digits of either term, each Rat held to the terms
// read as decimal by big.Int.
func TestRationalFormsWithLeadingZerosAgainstMathBig(t *testing.T) {
	g := must(number.NewGrammar(number.GrammarOptions{AllowLeadingZeros: true, AllowPlusSign: true,
		AllowSeparators: true}))
	r := rand.New(rand.NewPCG(1, 2))
	term := func(nonzero bool) string {
		var b strings.Builder
		for range r.IntN(4) {
			b.WriteByte('0')
		}
		n := 1 + r.IntN(30)
		for i := range n {
			d := byte('0' + r.IntN(10))
			if i == 0 && nonzero && d == '0' {
				d = '1' + byte(r.IntN(9))
			}
			if i > 0 && r.IntN(8) == 0 {
				b.WriteByte('_')
			}
			b.WriteByte(d)
		}
		return b.String()
	}
	const runs = 100_000
	for range runs {
		sign := []string{"", "-", "+"}[r.IntN(3)]
		numerator, denominator := term(false), term(true)
		text := sign + numerator + "/" + denominator
		form, err := g.ParseRational(text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if got, want := form.Rat(), ratOfTerms(sign, numerator, denominator); got.Cmp(want) != 0 {
			t.Fatalf("%q: Rat is %v, want %v", text, got, want)
		}
	}
	t.Logf("%d rationals with leading zeros on either term, each Rat the terms read as decimal", runs)
}
