package number_test

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	number "ltr8.io/number"
)

// grammarOf makes the grammar of five switches, a bit each.
func grammarOf(switches int, maxLength int) grammar {
	return grammarWith(number.GrammarOptions{
		AllowPlusSign:      switches&1 != 0,
		AllowLeadingPoint:  switches&2 != 0,
		AllowSeparators:    switches&4 != 0,
		AllowRadixPrefixes: switches&8 != 0,
		AllowSpecialValues: switches&16 != 0,
		MaxLength:          maxLength,
	})
}

// A grammar, and the options it was made of, which the formats of a test parser are made of too.
type grammar struct {
	number.Grammar
	options number.GrammarOptions
}

func grammarWith(o number.GrammarOptions) grammar {
	return grammar{must(number.NewGrammar(o)), o}
}

// parserOptions are the options of a value that the formats take, beside those of the text.
type parserOptions struct {
	AllowIntegralDecimals, RefuseOverflow            bool
	Min, ExclusiveMin, Max, ExclusiveMax, MultipleOf *number.Decimal
}

// A testParser asks the formats of one grammar's options and one set of a value's options: an
// IntegerFormat, a DecimalFormat, and a FloatFormat of each width, whose methods read a number and
// whose ParseHexFloat reads the hub's hex-float. A FloatFormat that the options make none of
// answers the error that refused it.
type testParser struct {
	integer  *number.IntegerFormat
	decimal  *number.DecimalFormat
	floats   [2]*number.FloatFormat
	floatErr [2]error
}

var standardParser = must(newParser(grammar{}, parserOptions{}))

func figureOf(n int) *int64 {
	if n == 0 {
		return nil
	}
	value := int64(n)
	return &value
}

func newParser(g grammar, o parserOptions) (testParser, error) {
	t := g.options
	var p testParser
	var err error
	p.integer, err = number.NewIntegerFormat(number.IntegerOptions{
		AllowPlusSign: t.AllowPlusSign, AllowLeadingPoint: t.AllowLeadingPoint,
		AllowSeparators: t.AllowSeparators, AllowRadixPrefixes: t.AllowRadixPrefixes,
		AllowSpecialValues: t.AllowSpecialValues, AllowLeadingZeros: t.AllowLeadingZeros,
		RefuseExponent: t.RefuseExponent, MinLength: figureOf(t.MinLength),
		MaxLength: figureOf(t.MaxLength), MaxIntegerDigits: figureOf(t.MaxIntegerDigits),
		MaxDecimalIntegerDigits: figureOf(t.MaxDecimalIntegerDigits),
		MaxFractionDigits:       figureOf(t.MaxFractionDigits),
		AllowIntegralDecimals:   o.AllowIntegralDecimals,
		Min:                     o.Min, ExclusiveMin: o.ExclusiveMin, Max: o.Max, ExclusiveMax: o.ExclusiveMax,
		MultipleOf: o.MultipleOf,
	})
	if err != nil {
		return testParser{}, err
	}
	p.decimal, err = number.NewDecimalFormat(number.DecimalOptions{
		AllowPlusSign: t.AllowPlusSign, AllowLeadingPoint: t.AllowLeadingPoint,
		AllowSeparators: t.AllowSeparators, AllowRadixPrefixes: t.AllowRadixPrefixes,
		AllowSpecialValues: t.AllowSpecialValues, AllowLeadingZeros: t.AllowLeadingZeros,
		RefuseExponent: t.RefuseExponent, MinLength: figureOf(t.MinLength),
		MaxLength: figureOf(t.MaxLength), MaxIntegerDigits: figureOf(t.MaxIntegerDigits),
		MaxDecimalIntegerDigits: figureOf(t.MaxDecimalIntegerDigits),
		MaxFractionDigits:       figureOf(t.MaxFractionDigits),
		Min:                     o.Min, ExclusiveMin: o.ExclusiveMin, Max: o.Max, ExclusiveMax: o.ExclusiveMax,
		MultipleOf: o.MultipleOf,
	})
	if err != nil {
		return testParser{}, err
	}
	for i := range p.floats {
		width := number.WidthBinary64
		if i%2 == 1 {
			width = number.WidthBinary32
		}
		p.floats[i], p.floatErr[i] = number.NewFloatFormat(number.FloatOptions{
			AllowPlusSign: t.AllowPlusSign, AllowLeadingPoint: t.AllowLeadingPoint,
			AllowSeparators:    t.AllowSeparators,
			AllowRadixPrefixes: t.AllowRadixPrefixes,
			AllowSpecialValues: t.AllowSpecialValues,
			AllowLeadingZeros:  t.AllowLeadingZeros,
			RefuseExponent:     t.RefuseExponent, MinLength: figureOf(t.MinLength),
			MaxLength: figureOf(t.MaxLength), MaxIntegerDigits: figureOf(t.MaxIntegerDigits),
			MaxDecimalIntegerDigits: figureOf(t.MaxDecimalIntegerDigits),
			MaxFractionDigits:       figureOf(t.MaxFractionDigits),
			Width:                   width, RefuseOverflow: o.RefuseOverflow,
			Min: o.Min, ExclusiveMin: o.ExclusiveMin, Max: o.Max, ExclusiveMax: o.ExclusiveMax,
			MultipleOf: o.MultipleOf,
		})
	}
	return p, nil
}

func (p testParser) ParseInt64(text string) (int64, error)            { return p.integer.ParseInt64(text) }
func (p testParser) ParseBigInt(text string) (*big.Int, error)        { return p.integer.Parse(text) }
func (p testParser) ParseDecimal(text string) (number.Decimal, error) { return p.decimal.Parse(text) }

func (p testParser) float(i int, text string, hexFloat bool) (float64, error) {
	if p.floatErr[i] != nil {
		return 0, p.floatErr[i]
	}
	if hexFloat {
		return number.ParseHexFloat(p.floats[i], text)
	}
	return p.floats[i].Parse(text)
}

func (p testParser) ParseFloat64(text string) (float64, error)  { return p.float(0, text, false) }
func (p testParser) ParseHexFloat(text string) (float64, error) { return p.float(0, text, true) }

func (p testParser) ParseFloat32(text string) (float32, error) {
	v, err := p.float(1, text, false)
	return float32(v), err
}

func (p testParser) ParseHexFloat32(text string) (float32, error) {
	v, err := p.float(1, text, true)
	return float32(v), err
}

// productions is the hub's ABNF as regular expressions, a second reading of it beside the scanner.
func productions(switches int) map[string]*regexp.Regexp {
	when := func(bit int, with, without string) string {
		if switches&bit != 0 {
			return with
		}
		return without
	}
	run := func(first, digit string) string { return first + when(4, "(_?"+digit+")*", digit+"*") }
	lead := when(1, "[-+]?", "-?")
	natural := "(0|" + run("[1-9]", "[0-9]") + ")"
	digits := run("[0-9]", "[0-9]")
	hex := run("[0-9a-fA-F]", "[0-9a-fA-F]")
	exponent := "([eE][-+]?" + digits + ")"
	point := when(2, `|\.`+digits+exponent+"?", "")
	magnitude := "(" + natural + `(\.` + digits + ")?" + exponent + "?" + point + ")"
	based := when(8, "|"+lead+"(0x"+hex+"|0o"+run("[0-7]", "[0-7]")+"|0b"+run("[01]", "[01]")+")", "")
	special := when(16, "|"+lead+`\.(inf|infinity)|\.nan`, "")
	number := "(" + lead + magnitude + based + special + ")"
	hexFloat := lead + "0x(" + hex + `(\.` + hex + `)?|\.` + hex + ")[pP][-+]?" + digits
	texts := map[string]string{
		"number":    number,
		"rational":  lead + natural + "/" + run("[1-9]", "[0-9]"),
		"complex":   lead + magnitude + "(([-+]" + magnitude + ")?[ij])?",
		"hex-float": hexFloat,
	}
	expressions := map[string]*regexp.Regexp{}
	for name, text := range texts {
		expressions[name] = regexp.MustCompile("^(" + text + ")$")
	}
	return expressions
}

// The special values whole, without a plus sign and with one.
var specials = [2]*regexp.Regexp{regexp.MustCompile(`^(-?\.(inf|infinity)|\.nan)$`),
	regexp.MustCompile(`^([-+]?\.(inf|infinity)|\.nan)$`)}

// specialRefusal is the refusal of a text that is, whole, a special value that the grammar of a
// number would read with AllowSpecialValues on: NAN or INFINITY at 0 where the switch is off, and
// SPECIAL_VALUE at 0 where it is on to a form that holds none. It is nil for any other text, and
// for a number with the switch on, which reads it.
func specialRefusal(name string, switches int, text string) *number.SyntaxError {
	if !specials[switches&1].MatchString(text) {
		return nil
	}
	switch {
	case switches&16 != 0 && name == "number":
		return nil
	case switches&16 != 0:
		return &number.SyntaxError{Reason: number.ReasonSpecialValue}
	case strings.HasSuffix(text, "nan"):
		return &number.SyntaxError{Reason: number.ReasonNaN}
	}
	return &number.SyntaxError{Reason: number.ReasonInfinity}
}

func readers(g grammar) map[string]func(string) error {
	parser := must(newParser(g, parserOptions{}))
	return map[string]func(string) error{
		"number":    func(text string) error { _, err := g.Parse(text); return err },
		"rational":  func(text string) error { _, err := g.ParseRational(text); return err },
		"complex":   func(text string) error { _, err := g.ParseComplex(text); return err },
		"hex-float": func(text string) error { _, err := parser.ParseHexFloat(text); return err },
	}
}

// Each text that some text of a form begins with is completed by one of these. Were one missing, a
// read would be told to refuse what it takes, and the test would fail.
var completions = []string{"", "0", "1", "i", "1i", "/1", "1/1", "0x0p0", "x0", "x0p0", "p0", "0p0", ".0p0",
	"nan", "an", "n", "inf", "nf", "f", "finity", "inity", "nity", "ity", "ty", "y"}

// The characters of every form, some twice in kind, and two of none.
const alphabet = "0179_+-.eEpPxobinfatyAF/j ,"

// Whether some text of a form begins with this one.
func begins(production *regexp.Regexp, text string) bool {
	return slices.ContainsFunc(completions, func(rest string) bool {
		return production.MatchString(text + rest)
	})
}

// Every text of up to three characters that some text of a form begins with is asked under every
// setting of the switches, and so is each such text with a character after it that none continues
// with. The regular expressions give the verdict, the reason and the index.
func TestShortTexts(t *testing.T) {
	asked := 0
	for switches := range 32 {
		read := readers(grammarOf(switches, 0))
		for name, production := range productions(switches) {
			expect := func(text string, want *number.SyntaxError) {
				asked++
				err := read[name](text)
				refusal, _ := errors.AsType[*number.SyntaxError](err)
				if want == nil && err != nil || want != nil && (refusal == nil || *refusal != *want) {
					t.Errorf("%s, switches %05b, %q: got %v, want %v", name, switches, text, err, want)
				}
			}
			var extend func(text string)
			extend = func(text string) {
				if special := specialRefusal(name, switches, text); special != nil {
					expect(text, special)
				} else if production.MatchString(text) {
					expect(text, nil)
				} else {
					expect(text, &number.SyntaxError{Reason: number.ReasonEnd, Index: len(text)})
				}
				for _, c := range alphabet {
					longer := text + string(c)
					if !begins(production, longer) {
						want := &number.SyntaxError{Reason: number.ReasonCharacter, Index: len(text)}
						expect(longer, want)
						expect(longer+"1", want)
					} else if len(longer) <= 3 {
						extend(longer)
					}
				}
			}
			extend("")
		}
	}
	if asked < 100_000 {
		t.Errorf("%d texts were asked, too few to show much", asked)
	}
}

// randomText makes a few edits to a text of some form, so that what it makes goes deep into a form
// before it breaks, where it does.
func randomText(r *rand.Rand) string {
	texts := []string{"-1_2.5_0e-7_3", "+90", ".5e1", "0xF_f", "-0o17", "0b1_01", "+.infinity", ".inf", ".nan",
		"-1_2/3_4", "1.5e2+.5e-1i", "4_0j", "0x1_a.b_8p-3_1", "0x.8p1", "-0x1P+10"}
	text := []byte(texts[r.IntN(len(texts))])
	for range r.IntN(4) {
		at, c := r.IntN(len(text)+1), alphabet[r.IntN(len(alphabet))]
		switch {
		case at == len(text) || r.IntN(3) == 0:
			text = slices.Insert(text, at, c)
		case r.IntN(2) == 0:
			text[at] = c
		default:
			text = slices.Delete(text, at, at+1)
		}
	}
	return string(text)
}

func TestRandomTextsAgainstTheABNF(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	accepted := 0
	for switches := range 32 {
		read, expressions := readers(grammarOf(switches, 1024)), productions(switches)
		for range 1500 {
			text := randomText(r)
			for name, production := range expressions {
				err := read[name](text)
				if special := specialRefusal(name, switches, text); special != nil {
					if refusal, ok := errors.AsType[*number.SyntaxError](err); !ok || *refusal != *special {
						t.Errorf("%s, switches %05b, %q: got %v, want %v", name, switches, text, err, special)
					}
					continue
				}
				if err == nil || production.MatchString(text) {
					accepted++
					if err != nil || !production.MatchString(text) {
						t.Errorf("%s, switches %05b, %q: got %v", name, switches, text, err)
					}
					continue
				}
				refusal, ok := errors.AsType[*number.SyntaxError](err)
				if !ok || !begins(production, text[:refusal.Index]) ||
					(refusal.Reason == number.ReasonEnd) != (refusal.Index == len(text)) ||
					refusal.Index < len(text) && begins(production, text[:refusal.Index+1]) {
					t.Errorf("%s, switches %05b, %q: got %v", name, switches, text, err)
				}
			}
		}
	}
	if accepted < 5_000 {
		t.Errorf("%d texts were accepted, too few to show much", accepted)
	}
}

func TestScanEndsWhereTheNumberDoes(t *testing.T) {
	document := `[12,-3.5e1 ,x]`
	for _, c := range []struct{ at, end int }{{1, 2}, {4, 6}} {
		if end, err := (number.Grammar{}).Scan(document[c.at:]); end != c.end || err != nil {
			t.Errorf("from %d: got %d, %v, want %d", c.at, end, err, c.end)
		}
		if end, err := (number.Grammar{}).ScanBytes([]byte(document)[c.at:]); end != c.end || err != nil {
			t.Errorf("bytes from %d: got %d, %v, want %d", c.at, end, err, c.end)
		}
	}
	if end, err := (number.Grammar{}).Scan(strings.Repeat("1", 1_000_000) + "x"); end != 1_000_000 || err != nil {
		t.Errorf("a long number: got %d, %v", end, err)
	}
}

func TestLength(t *testing.T) {
	options := number.GrammarOptions{MinLength: 2, MaxLength: 4}
	for name, read := range readers(grammarWith(options)) {
		for text, want := range map[string]number.ConstraintError{
			"1":                    {Constraint: number.ConstraintMinLength, Count: 1, Bound: 2},
			"":                     {Constraint: number.ConstraintMinLength, Count: 0, Bound: 2},
			"xxxxx":                {Constraint: number.ConstraintMaxLength, Count: 5, Bound: 4},
			"\u00e9\u00e91\u00e91": {Constraint: number.ConstraintMaxLength, Count: 5, Bound: 4},
		} {
			refusal, ok := errors.AsType[*number.ConstraintError](read(text))
			if !ok || *refusal != want {
				t.Errorf("%s of %q: got %v, want %v", name, text, refusal, &want)
			}
		}
	}
	for _, c := range []struct {
		options number.GrammarOptions
		ok      bool
	}{
		{number.GrammarOptions{MaxLength: 1}, true},
		{number.GrammarOptions{MaxLength: 1024}, true},
		{number.GrammarOptions{MaxLength: 1025}, false},
		{number.GrammarOptions{MaxLength: -1}, false},
		{number.GrammarOptions{MinLength: -1}, false},
		{number.GrammarOptions{MinLength: 128}, true},
		{number.GrammarOptions{MinLength: 129}, false},
		{number.GrammarOptions{MinLength: 129, MaxLength: 129}, true},
		{number.GrammarOptions{MinLength: 9, MaxLength: 8}, false},
	} {
		if _, err := number.NewGrammar(c.options); (err == nil) != c.ok {
			t.Errorf("%+v: got %v, want it made: %t", c.options, err, c.ok)
		}
	}
}

// A string of Go may hold bytes that are no UTF-8. Each counts one, and no number has any. The
// three that UTF-8 would give a surrogate, were it to encode one, are no exception.
func TestBytesThatAreNoUTF8(t *testing.T) {
	for _, bad := range []string{"\xed\xa0\x80", "\xff", "\xc3"} {
		for name, read := range readers(grammarOf(allSwitches, 5)) {
			for _, opening := range []string{"", "0", "-0"} {
				err := read(opening + bad)
				want := number.SyntaxError{Reason: number.ReasonCharacter, Index: len(opening)}
				if refusal, ok := errors.AsType[*number.SyntaxError](err); !ok || *refusal != want {
					t.Errorf("%s of %q: got %v, want %v", name, opening+bad, err, &want)
				}
			}
			long := strings.Repeat("0", 6-len(bad)) + bad
			if refusal, ok := errors.AsType[*number.ConstraintError](read(long)); !ok || refusal.Constraint != number.ConstraintMaxLength {
				t.Errorf("%s of %q, 6 code points: got %v", name, long, read(long))
			}
		}
	}
}

func TestErrorsSayWhatIsWrong(t *testing.T) {
	special := grammarWith(number.GrammarOptions{AllowSpecialValues: true, MinLength: 1})
	options := parserOptions{ExclusiveMax: new(number.NewDecimal(5, 2))}
	parser := must(newParser(special, options))
	read := func(text string) error { _, err := parser.ParseInt64(text); return err }
	finite := must(newParser(special, parserOptions{RefuseOverflow: true}))
	float := func(text string) error { _, err := finite.ParseFloat64(text); return err }
	decimal := func(text string) error { _, err := parser.ParseDecimal(text); return err }
	integral := must(newParser(special, parserOptions{AllowIntegralDecimals: true}))
	bigInt := func(text string) error { _, err := integral.ParseBigInt(text); return err }
	for want, err := range map[string]error{
		"number: unexpected character at index 1":                                             read("1x"),
		"number: unexpected end of text at index 2":                                           read("1."),
		"number: decimal where an integer is wanted, at index 2":                              read("-1e3"),
		"number: NaN or infinity where a finite number is wanted, at index 0":                 read(".nan"),
		"number: the value rounds to an infinity, which the read does not answer":             float("1e999"),
		"number: the value is out of the range of its type at index 0":                        &number.LimitError{Limit: number.LimitRange},
		"number: the value is refused by ExclusiveMax":                                        read("500"),
		"number: the text is 0 code points, shorter than MinLength, 1":                        read(""),
		"number: the text is 129 code points, longer than MaxLength, 128":                     read(strings.Repeat("1", 129)),
		"number: the exponent of the value is outside the range of decimal128, -6176 to 6144": decimal("1e6145"),
		"number: the value is longer than MaxLength, 128 digits written out":                  bigInt("1e128"),
		"number: LATER at index 7":                                                            &number.SyntaxError{Reason: "LATER", Index: 7},
	} {
		if fmt.Sprint(err) != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

// A refusal is found through what a caller wraps it in.
func TestErrorsAreFoundByType(t *testing.T) {
	_, err := standardParser.ParseInt64("1.5")
	var refusal *number.SyntaxError
	if !errors.As(fmt.Errorf("line 3: %w", err), &refusal) ||
		*refusal != (number.SyntaxError{Reason: number.ReasonDecimal, Index: 1}) {
		t.Errorf("got %v", refusal)
	}
}

// A length counts code points: the limit, one under it and one over it, for a character of each
// width in UTF-8 and for the octets that are no UTF-8, whose maximal subparts count one each. A
// count of one a bad octet reads E2 82 as two, and ED A0 80 as one.
func TestLengthIsCodePoints(t *testing.T) {
	const limit = 5
	for name, one := range map[string]struct {
		text   string
		points int // What one of them counts.
	}{
		"one octet":                      {"x", 1},
		"two octets":                     {"\u00e9", 1},
		"three octets":                   {"\u20ac", 1},
		"four octets":                    {"\U0001f600", 1},
		"a lead and one continuation":    {"\xe2\x82", 1},
		"a four-octet lead and two":      {"\xf0\x9f\x98", 1},
		"a lead outside Table 3-7":       {"\xff", 1},
		"an encoded surrogate, ED A0 80": {"\xed\xa0\x80", 3},
		"a byte order mark":              {"\ufeff", 1},
	} {
		for around, n := range map[string]int{"under": limit - 1, "at": limit, "over": limit + 1} {
			points := n * one.points
			// A text that holds a character no number holds is refused for it, and not for its
			// length, unless its length is refused first.
			want := number.ConstraintMaxLength
			grammar := grammarWith(number.GrammarOptions{MaxLength: limit})
			for reader, read := range readers(grammar) {
				text := strings.Repeat(one.text, n)
				err := read(text)
				if points > limit {
					if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || refusal.Constraint != want || refusal.Bound != limit {
						t.Errorf("%s of %s %s the limit, %q: got %v, want a refusal for the length", reader, name, around, text, err)
					}
					continue
				}
				if refusal, ok := errors.AsType[*number.SyntaxError](err); !ok || refusal.Reason != number.ReasonCharacter || refusal.Index != 0 {
					t.Errorf("%s of %s %s the limit, %q: got %v, want a character out of place at 0", reader, name, around, text, err)
				}
			}
			min := grammarWith(number.GrammarOptions{MinLength: limit})
			for reader, read := range readers(min) {
				text := strings.Repeat(one.text, n)
				err := read(text)
				if points < limit {
					if refusal, ok := errors.AsType[*number.ConstraintError](err); !ok || refusal.Constraint != number.ConstraintMinLength || refusal.Bound != limit {
						t.Errorf("%s of %s %s the minimum, %q: got %v, want a refusal for the length", reader, name, around, text, err)
					}
					continue
				}
				if _, ok := errors.AsType[*number.SyntaxError](err); !ok {
					t.Errorf("%s of %s %s the minimum, %q: got %v, want a refusal of the text", reader, name, around, text, err)
				}
			}
		}
	}
}

// The default and the upper bound are in code points, and a text of four times as many octets is
// within them.
func TestTheDefaultAndTheUpperBoundAreInCodePoints(t *testing.T) {
	for limit, grammar := range map[int]number.Grammar{
		number.DefaultMaxLength: {},
		number.MaxLengthLimit:   grammarWith(number.GrammarOptions{MaxLength: number.MaxLengthLimit}).Grammar,
	} {
		for _, point := range []string{"1", "\u00e9", "\u20ac", "\U0001f600", "\xe2\x82"} {
			_, atLimit := grammar.Parse(strings.Repeat(point, limit))
			_, overLimit := grammar.Parse(strings.Repeat(point, limit+1))
			if _, ok := errors.AsType[*number.ConstraintError](atLimit); ok {
				t.Errorf("%d of %q are refused for their length: %v", limit, point, atLimit)
			}
			if refusal, ok := errors.AsType[*number.ConstraintError](overLimit); !ok || refusal.Bound != int64(limit) || refusal.Count != int64(limit+1) {
				t.Errorf("%d of %q are not refused for their length: %v", limit+1, point, overLimit)
			}
		}
	}
}

func errOf[T any](_ T, err error) error { return err }

// A refusal holds nothing of the text: its message states the reason, the index and the limit, and
// shows none of the text's characters, its digits among them. Its fields are a reason, an index, a
// constraint, a limit and a flag, so nothing else is held.
func TestARefusalHoldsNothingOfTheText(t *testing.T) {
	wide := grammarWith(number.GrammarOptions{AllowSpecialValues: true, MaxLength: 12})
	short := grammarWith(number.GrammarOptions{MinLength: 8, MaxLength: 12})
	max := new(number.NewDecimal(7654320, 0))
	bounded := must(newParser(wide, parserOptions{Max: max, MultipleOf: new(number.NewDecimal(7654322, 0))}))
	finite := must(newParser(wide, parserOptions{RefuseOverflow: true}))
	special := must(newParser(wide, parserOptions{}))
	type refusal struct {
		text string
		err  error
	}
	var refused []refusal
	// The text beside each refusal, for the characters that its message must not name.
	for _, r := range []refusal{
		{"76QZX\u00e9\u20ac\U0001f600", errOf(wide.Parse("76QZX\u00e9\u20ac\U0001f600"))},
		{"7654321QZX", errOf(wide.Parse("7654321QZX"))},
		{"7654321e", errOf(wide.Parse("7654321e"))},
		{"QZX\xed\xa0\x80", errOf(wide.Parse("QZX\xed\xa0\x80"))},
		{"7654321QZX\u00e9\u20ac\U0001f600", errOf(wide.Parse("7654321QZX\u00e9\u20ac\U0001f600"))},
		{"7654321", errOf(short.Parse("7654321"))},
		{"7654321/QZX", errOf(wide.ParseRational("7654321/QZX"))},
		{"7654321+QZX", errOf(wide.ParseComplex("7654321+QZX"))},
		{"QZX", errOf(wide.Scan("QZX"))},
		{"7654321.5", errOf(standardParser.ParseInt64("7654321.5"))},
		{"76543210000000000000000", errOf(standardParser.ParseInt64("76543210000000000000000"))},
		{"7654321e999", errOf(finite.ParseFloat64("7654321e999"))},
		{"7654321e99", errOf(finite.ParseFloat32("7654321e99"))},
		{"7654321e6140", errOf(standardParser.ParseDecimal("7654321e6140"))},
		{"-.inf", errOf(special.ParseDecimal("-.inf"))},
		{"7654321", errOf(bounded.ParseInt64("7654321"))},
		// Refused at the character itself, of each width, and at octets that are no UTF-8.
		{"1\u00e9", errOf(wide.Parse("1\u00e9"))},
		{"1\u20ac", errOf(wide.Parse("1\u20ac"))},
		{"1\U0001f600", errOf(wide.Parse("1\U0001f600"))},
		{"1\u202e", errOf(wide.Parse("1\u202e"))},
		{"1\xff", errOf(wide.Parse("1\xff"))},
		{"1\xe2\x82", errOf(wide.Parse("1\xe2\x82"))},
		{"1\xed\xa0\x80", errOf(wide.Parse("1\xed\xa0\x80"))},
		{"1$", errOf(wide.Parse("1$"))},
		{"1\u00e9", errOf(standardParser.ParseInt64("1\u00e9"))},
	} {
		if r.err == nil {
			t.Fatal("a text was not refused")
		}
		refused = append(refused, r)
	}
	for _, r := range refused {
		message := r.err.Error()
		held := []string{"QZX", "7654321", "76543", "Q", "Z", "$", "'", "\"", "`"}
		// Each character beyond ASCII as itself, as the escapes that Go writes, and by its code
		// point, and each octet that is no UTF-8 as an escape.
		for _, c := range r.text {
			if c < 0x80 {
				continue
			}
			held = append(held, string(c), fmt.Sprintf("%U", c), fmt.Sprintf("U+%04x", c),
				fmt.Sprintf("%x", c), fmt.Sprintf("%X", c), strings.Trim(strconv.QuoteToASCII(string(c)), `"`),
				strings.Trim(strconv.Quote(string(c)), `"`))
		}
		for _, octet := range []byte(r.text) {
			if octet >= 0x80 {
				held = append(held, fmt.Sprintf("\\x%02x", octet), fmt.Sprintf("\\x%02X", octet))
			}
		}
		for _, piece := range held {
			if strings.Contains(message, piece) {
				t.Errorf("the message %q of %q holds %q", message, r.text, piece)
			}
		}
	}
}

// Every refusal of a read is a ParserError of one of three types, and a limit holds its figure and
// its index. RefuseOverflow is a constraint of its own name and not a limit.
func TestAParserErrorIsOneOfThree(t *testing.T) {
	parser := standardParser
	refuse, _ := newParser(grammar{}, parserOptions{RefuseOverflow: true})
	for _, tc := range []struct {
		read func() error
		want string
	}{
		{func() error { _, err := parser.ParseInt64("x"); return err }, "*number.SyntaxError"},
		{func() error { _, err := parser.ParseInt64(strings.Repeat("1", 129)); return err }, "*number.ConstraintError"},
		{func() error { _, err := refuse.ParseFloat64("1e999"); return err }, "*number.ConstraintError"},
		{func() error { _, err := parser.ParseInt64("9223372036854775808"); return err }, "*number.LimitError"},
		{func() error { _, err := parser.ParseDecimal("1e6145"); return err }, "*number.LimitError"},
	} {
		err := tc.read()
		pe, ok := errors.AsType[number.ParserError](err)
		if !ok || fmt.Sprintf("%T", pe) != tc.want {
			t.Errorf("%v: %T, want %s", err, pe, tc.want)
		}
	}
	for text, want := range map[string]number.LimitError{
		"9223372036854775808":  {Limit: number.LimitRange, Bound: math.MaxInt64},
		"-9223372036854775809": {Limit: number.LimitRange, Bound: math.MinInt64},
	} {
		_, err := parser.ParseInt64(text)
		if got, ok := errors.AsType[*number.LimitError](err); !ok || *got != want {
			t.Errorf("%q: %v, want %+v", text, err, want)
		}
	}
	for text, want := range map[string]int{"1e-6177": -6176, "1e6145": 6144} {
		_, err := parser.ParseDecimal(text)
		if got, ok := errors.AsType[*number.LimitError](err); !ok || got.Bound != int64(want) || got.Index != -1 {
			t.Errorf("%q: %v, want a bound of %d", text, err, want)
		}
	}
	_, err := refuse.ParseFloat64("1e999")
	if got, ok := errors.AsType[*number.ConstraintError](err); !ok || got.Constraint != number.ConstraintRefuseOverflow || got.Bound != -1 {
		t.Errorf("%v", err)
	}
	_, err = parser.ParseInt64(strings.Repeat("1", 129))
	if got, ok := errors.AsType[*number.ConstraintError](err); !ok || got.Bound != 128 {
		t.Errorf("%v", err)
	}
}

// A figure of 0 of GrammarOptions is one not set, where the hub's suite refuses it (the hub's
// docs/differences.md): a MaxLength of 0 is the default 128 code points of a read, a scan answers
// as with none set, and a digit bound of 0 bounds nothing.
func TestAGrammarFigureOfZeroIsOneNotSet(t *testing.T) {
	g, err := number.NewGrammar(number.GrammarOptions{MaxLength: 0})
	if err != nil {
		t.Fatal(err)
	}
	within, past := strings.Repeat("1", 128), strings.Repeat("1", 129)
	if _, err := g.Parse(within); err != nil {
		t.Errorf("128 code points under a MaxLength of 0: %v", err)
	}
	var c *number.ConstraintError
	if _, err := g.Parse(past); !errors.As(err, &c) || c.Constraint != number.ConstraintMaxLength || c.Bound != 128 {
		t.Errorf("129 code points under a MaxLength of 0: %v, want MaxLength of the bound 128", err)
	}
	unset := must(number.NewGrammar(number.GrammarOptions{}))
	for _, text := range []string{within, past} {
		end, err := g.Scan(text)
		wantEnd, wantErr := unset.Scan(text)
		if end != wantEnd || fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Errorf("a scan of %d code points under a MaxLength of 0: %d, %v, want %d, %v as unset",
				len(text), end, err, wantEnd, wantErr)
		}
	}
	bounds := must(number.NewGrammar(number.GrammarOptions{MaxIntegerDigits: 0, MaxDecimalIntegerDigits: 0,
		MaxFractionDigits: 0}))
	for _, text := range []string{"1234567890123456789", "12345678901.23456789", "1.2345678901234567e10"} {
		if _, err := bounds.Parse(text); err != nil {
			t.Errorf("%q under digit bounds of 0: %v", text, err)
		}
	}
}
