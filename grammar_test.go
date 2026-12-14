package number_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	number "github.com/ltr8-io/ltr8-number-go"
)

// grammarOf makes the grammar of five switches, a bit each.
func grammarOf(switches int, maxLength int) number.Grammar {
	return must(number.NewGrammar(number.GrammarOptions{
		AllowPlusSign:      switches&1 != 0,
		AllowLeadingPoint:  switches&2 != 0,
		AllowSeparators:    switches&4 != 0,
		AllowRadixPrefixes: switches&8 != 0,
		AllowSpecialValues: switches&16 != 0,
		MaxLength:          maxLength,
	}))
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
		"complex":   lead + magnitude + "([-+]" + magnitude + ")?[ij]",
		"hex-float": hexFloat,
	}
	expressions := map[string]*regexp.Regexp{}
	for name, text := range texts {
		expressions[name] = regexp.MustCompile("^(" + text + ")$")
	}
	return expressions
}

func readers(g number.Grammar) map[string]func(string) error {
	parser := must(number.NewParser(g, number.ParserOptions{}))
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
			expect := func(text string, want *number.ParseError) {
				asked++
				err := read[name](text)
				refusal, _ := errors.AsType[*number.ParseError](err)
				if want == nil && err != nil || want != nil && (refusal == nil || *refusal != *want) {
					t.Errorf("%s, switches %05b, %q: got %v, want %v", name, switches, text, err, want)
				}
			}
			var extend func(text string)
			extend = func(text string) {
				if production.MatchString(text) {
					expect(text, nil)
				} else {
					expect(text, &number.ParseError{Reason: number.ReasonEnd, Index: len(text)})
				}
				for _, c := range alphabet {
					longer := text + string(c)
					if !begins(production, longer) {
						want := &number.ParseError{Reason: number.ReasonCharacter, Index: len(text)}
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
				if err == nil || production.MatchString(text) {
					accepted++
					if err != nil || !production.MatchString(text) {
						t.Errorf("%s, switches %05b, %q: got %v", name, switches, text, err)
					}
					continue
				}
				refusal, ok := errors.AsType[*number.ParseError](err)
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
	for name, read := range readers(must(number.NewGrammar(options))) {
		for text, want := range map[string]number.ConstraintError{
			"1":     {Constraint: number.ConstraintMinLength, Limit: 2},
			"":      {Constraint: number.ConstraintMinLength, Limit: 2},
			"xxxxx": {Constraint: number.ConstraintMaxLength, Limit: 4},
			"éé1":   {Constraint: number.ConstraintMaxLength, Limit: 4},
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
				want := number.ParseError{Reason: number.ReasonCharacter, Index: len(opening)}
				if refusal, ok := errors.AsType[*number.ParseError](err); !ok || *refusal != want {
					t.Errorf("%s of %q: got %v, want %v", name, opening+bad, err, &want)
				}
			}
			long := strings.Repeat("0", 6-len(bad)) + bad
			if refusal, ok := errors.AsType[*number.ConstraintError](read(long)); !ok || refusal.Constraint != number.ConstraintMaxLength {
				t.Errorf("%s of %q, 6 bytes: got %v", name, long, read(long))
			}
		}
	}
}

func TestErrorsSayWhatIsWrong(t *testing.T) {
	special := must(number.NewGrammar(number.GrammarOptions{AllowSpecialValues: true, MinLength: 1}))
	options := number.ParserOptions{ExclusiveMax: new(number.NewDecimal(5, 2))}
	parser := must(number.NewParser(special, options))
	read := func(text string) error { _, err := parser.ParseInt64(text); return err }
	finite := must(number.NewParser(special, number.ParserOptions{RefuseOverflow: true}))
	float := func(text string) error { _, err := finite.ParseFloat64(text); return err }
	decimal := func(text string) error { _, err := parser.ParseDecimal(text); return err }
	for want, err := range map[string]error{
		"number: unexpected character at index 1":                        read("1x"),
		"number: unexpected end of text at index 2":                      read("1."),
		"number: decimal where an integer is wanted, at index 2":         read("-1e3"),
		"number: NaN or infinity where a finite number is wanted":        read(".nan"),
		"number: value out of range":                                     float("1e999"),
		"number: value is refused by ExclusiveMax":                       read("500"),
		"number: text is shorter than MinLength, 1 bytes":                read(""),
		"number: text is longer than MaxLength, 128 bytes":               read(strings.Repeat("1", 129)),
		"number: value is longer than MaxLength, 128 digits written out": decimal("1e128"),
		"number: LATER at index 7":                                       &number.ParseError{Reason: "LATER", Index: 7},
	} {
		if fmt.Sprint(err) != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

// A refusal is found through what a caller wraps it in.
func TestErrorsAreFoundByType(t *testing.T) {
	_, err := number.Parser{}.ParseInt64("1.5")
	var refusal *number.ParseError
	if !errors.As(fmt.Errorf("line 3: %w", err), &refusal) ||
		*refusal != (number.ParseError{Reason: number.ReasonDecimal, Index: 1}) {
		t.Errorf("got %v", refusal)
	}
}
