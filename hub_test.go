package number_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	number "ltr8.io/number"
)

var (
	switchOptions = []string{"allow_plus_sign", "allow_leading_point", "allow_separators",
		"allow_radix_prefixes", "allow_special_values"}
	lengthOptions  = []string{"min_length", "max_length"}
	boundOptions   = []string{"min", "exclusive_min", "max", "exclusive_max", "multiple_of"}
	grammarOptions = slices.Concat(switchOptions, lengthOptions)
	parserOptions  = slices.Concat(grammarOptions, boundOptions)
)

func grammarFormat(constraints ...string) suiteFormat {
	return suiteFormat{grammarOptions, []string{"CHARACTER", "END"}, constraints, []string{"max_length"}, false}
}

func parserFormat(options []string, reasons ...string) suiteFormat {
	return suiteFormat{
		slices.Concat(parserOptions, options),
		slices.Concat([]string{"CHARACTER", "END"}, reasons),
		slices.Concat(lengthOptions, boundOptions),
		[]string{"max_length"},
		false,
	}
}

// withConstraint is a format that an option of its own refuses a text for.
func withConstraint(format suiteFormat, constraint string) suiteFormat {
	format.constraints = append(slices.Clone(format.constraints), constraint)
	return format
}

// listedLimits are the refusals that the hub's README lists under "The limits", each a reason or a
// constraint, with the formats it reads. A case refused for one is a *number.LimitError.
var listedLimits = map[string][]string{}

// readLimits reads the README's table of Refusal, Reads, What it holds and Bound.
func readLimits(readme string) map[string][]string {
	limits := map[string][]string{}
	_, after, ok := strings.Cut(readme, "\n## The limits\n")
	if !ok {
		return limits
	}
	section, _, _ := strings.Cut(after, "\n## ")
	for _, m := range regexp.MustCompile("(?m)^\\| `([A-Za-z_]+)` \\| ([^|]+) \\| [^|]+ \\| [^|]+ \\|$").FindAllStringSubmatch(section, -1) {
		for _, name := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(m[2], -1) {
			limits[m[1]] = append(limits[m[1]], name[1])
		}
	}
	return limits
}

// A rule is no option, and holds whatever a case sets.
func withRule(format suiteFormat, rule string) suiteFormat {
	format.constraints = append(slices.Clone(format.constraints), rule)
	format.defaults = append(slices.Clone(format.defaults), rule)
	return format
}

var formats = map[string]suiteFormat{
	"number":        grammarFormat(lengthOptions...),
	"scan":          grammarFormat(),
	"rational":      grammarFormat(lengthOptions...),
	"complex":       grammarFormat(lengthOptions...),
	"int64":         parserFormat([]string{"allow_integral_decimals"}, "SPECIAL_VALUE", "DECIMAL", "RANGE"),
	"integer":       parserFormat([]string{"allow_integral_decimals"}, "SPECIAL_VALUE", "DECIMAL"),
	"binary64":      withConstraint(parserFormat([]string{"refuse_overflow"}), "refuse_overflow"),
	"binary32":      withConstraint(parserFormat([]string{"refuse_overflow"}), "refuse_overflow"),
	"hex-float":     withConstraint(parserFormat([]string{"refuse_overflow"}), "refuse_overflow"),
	"hex-float32":   withConstraint(parserFormat([]string{"refuse_overflow"}), "refuse_overflow"),
	"decimal":       withRule(parserFormat(nil, "SPECIAL_VALUE"), "exponent"),
	"binary64-text": {writes: true},
}

// The cases of the suite at the commit that scripts/fetch-references.sh pins. A moved pin changes
// them, and shows here what it brings.
var wantCases = map[string]int{
	"number": 1671, "scan": 292, "rational": 240, "complex": 395, "int64": 734, "integer": 776,
	"decimal": 890, "binary64": 866, "binary32": 749, "hex-float": 707, "hex-float32": 679,
	"binary64-text": 3,
}

// The cases that docs/differences.md of the hub answers otherwise for this port: those of a
// max_length of 0, which here is one not set.
const wantZeroMaxLength = 11

// The cases that this port skips, for lone_surrogates, the one capability it declares that it lacks:
// its text is bytes, and a lone surrogate has none. TestBytesThatAreNoUTF8 asks for the three that
// look like one.
const wantLoneSurrogates = 7

func TestHub(t *testing.T) {
	hub := hubDirectory(t, "ltr8-number", "LTR8_HUB_NUMBER")
	differences, err := os.ReadFile(filepath.Join(hub, "docs", "differences.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(differences, []byte("**The Go port reads a `max_length` of 0 as one not set**")) {
		t.Error("the hub no longer lists this port's difference, a max_length of 0")
	}
	if !bytes.Contains(differences, []byte("\n| Go | `lone_surrogates`: ")) {
		t.Error("the hub no longer lists what this port declares that it lacks, lone_surrogates")
	}
	readme, err := os.ReadFile(filepath.Join(hub, "conformance", "cases", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	listedLimits = readLimits(string(readme))
	want := map[string][]string{"exponent": {"decimal"}, "RANGE": {"int64"}}
	if !maps.EqualFunc(listedLimits, want, slices.Equal) {
		t.Errorf("the README's limits are %v, want %v", listedLimits, want)
	}
	cases, err := readSuite(hub, formats)
	if err != nil {
		t.Errorf("the suite is at fault:\n%v", err)
	}
	counts, zeros, skipped, failed := map[string]int{}, 0, 0, 0
	for _, c := range cases {
		counts[c.format]++
		if c.loneSurrogate {
			skipped++
			continue
		}
		var err error
		if c.refusesOption && string(c.options["max_length"]) == "0" {
			zeros++
			err = askZeroMaxLength(c)
		} else {
			err = ask(c)
		}
		if err != nil {
			failed++
			t.Errorf("%s: %v", c.id, err)
		}
	}
	if !maps.Equal(counts, wantCases) {
		t.Errorf("the cases by format:\n got %v\nwant %v", counts, wantCases)
	}
	if len(cases) != 8002 {
		t.Errorf("%d cases, want 8002", len(cases))
	}
	if zeros != wantZeroMaxLength {
		t.Errorf("%d cases of a max_length of 0, want %d", zeros, wantZeroMaxLength)
	}
	if skipped != wantLoneSurrogates {
		t.Errorf("%d cases of a lone surrogate, want %d", skipped, wantLoneSurrogates)
	}
	ran := len(cases) - skipped
	t.Logf("%d cases ran, %d passed, and %d were skipped for lone_surrogates", ran, ran-failed, skipped)
}

// An answer is what a read gives, in the suite's shapes: a value, as its members or under "" alone,
// or an error.
type answer struct {
	by    string
	value map[string]string
	err   error
}

func scalar(by, value string, err error) answer {
	return answer{by, map[string]string{"": value}, err}
}

func ask(c suiteCase) error {
	if c.format == "binary64-text" {
		return askWrite(c)
	}
	options, err := optionsOf(c)
	if err != nil {
		return err
	}
	grammar, err := number.NewGrammar(options.grammar)
	var parser number.Parser
	if err == nil {
		parser, err = number.NewParser(grammar, options.parser)
	}
	if c.refusesOption {
		if err == nil {
			return errors.New("the options are admitted, and the case refuses them")
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("the options are refused: %w", err)
	}
	answers := read(c, grammar, parser)
	if len(c.options) == 0 {
		answers = append(answers, read(c, number.Grammar{}, number.Parser{})...)
	}
	// The same bytes as a slice of a longer text are read as if they were all there is.
	longer := "9" + c.text + "9"
	slice := c
	slice.text = longer[1 : 1+len(c.text)]
	for _, a := range read(slice, grammar, parser) {
		a.by += " of a slice"
		answers = append(answers, a)
	}
	for _, a := range answers {
		if err := judge(c, a); err != nil {
			return fmt.Errorf("%s: %w", a.by, err)
		}
	}
	return nil
}

// read asks a case of every read there is for its format.
func read(c suiteCase, grammar number.Grammar, parser number.Parser) []answer {
	// The values of a form are those of a parser with no option.
	plain := !slices.ContainsFunc(append(boundOptions, "allow_integral_decimals", "refuse_overflow"), func(name string) bool {
		_, ok := c.options[name]
		return ok
	})
	form, formErr := grammar.Parse(c.text)
	var answers []answer
	switch c.format {
	case "number":
		answers = append(answers, answer{"Parse", formMembers(form), formErr})
		if valid := grammar.Valid(c.text); valid != (c.accepted != nil) {
			answers = append(answers, scalar("Valid", strconv.FormatBool(valid), nil))
		}
	case "scan":
		end, err := grammar.Scan(c.text)
		answers = append(answers, answer{"Scan", map[string]string{"end": strconv.Itoa(end)}, err})
		end, err = grammar.ScanBytes([]byte(c.text))
		answers = append(answers, answer{"ScanBytes", map[string]string{"end": strconv.Itoa(end)}, err})
	case "rational":
		f, err := grammar.ParseRational(c.text)
		answers = append(answers, answer{"ParseRational", written(map[string]string{
			"sign": f.Sign(), "numerator": f.Numerator(), "denominator": f.Denominator()}), err})
	case "complex":
		f, err := grammar.ParseComplex(c.text)
		answers = append(answers, answer{"ParseComplex", written(map[string]string{
			"real_sign": f.RealSign(), "real": f.Real(),
			"imaginary_sign": f.ImaginarySign(), "imaginary": f.Imaginary()}), err})
	case "int64":
		v, err := parser.ParseInt64(c.text)
		answers = append(answers, scalar("ParseInt64", strconv.FormatInt(v, 10), err))
		if plain && formErr == nil {
			v, err := form.Int64()
			answers = append(answers, scalar("Form.Int64", strconv.FormatInt(v, 10), err))
		}
	case "integer":
		v, err := parser.ParseBigInt(c.text)
		answers = append(answers, scalar("ParseBigInt", v.String(), err))
		if plain && formErr == nil {
			v, err := form.BigInt()
			answers = append(answers, scalar("Form.BigInt", v.String(), err))
		}
	case "binary64":
		v, err := parser.ParseFloat64(c.text)
		answers = append(answers, scalar("ParseFloat64", bits64(v), err))
		if plain && formErr == nil {
			v, err := form.Float64()
			answers = append(answers, scalar("Form.Float64", bits64(v), err))
		}
	case "binary32":
		v, err := parser.ParseFloat32(c.text)
		answers = append(answers, scalar("ParseFloat32", bits32(v), err))
	case "hex-float":
		v, err := parser.ParseHexFloat(c.text)
		answers = append(answers, scalar("ParseHexFloat", bits64(v), err))
	case "hex-float32":
		v, err := parser.ParseHexFloat32(c.text)
		answers = append(answers, scalar("ParseHexFloat32", bits32(v), err))
	case "decimal":
		v, err := parser.ParseDecimal(c.text)
		answers = append(answers, answer{"ParseDecimal", decimalMembers(v), err})
		if plain && formErr == nil {
			v, err := form.Decimal()
			answers = append(answers, answer{"Form.Decimal", decimalMembers(v), err})
		}
	}
	return answers
}

func judge(c suiteCase, a answer) error {
	if c.accepted != nil {
		if a.err != nil {
			return fmt.Errorf("refused, %w; want %s", a.err, c.accepted)
		}
		want, err := members(c.accepted)
		if err != nil {
			return err
		}
		if !maps.Equal(a.value, want) {
			return fmt.Errorf("got %v, want %v", a.value, want)
		}
		return nil
	}
	if c.constraint != "" && slices.Contains(listedLimits[c.constraint], c.format) {
		refusal, ok := errors.AsType[*number.LimitError](a.err)
		if !ok || string(refusal.Limit) != strings.ToUpper(c.constraint) || refusal.Index != -1 || refusal.Bound == 0 {
			return fmt.Errorf("got %v, %v, want a limit, %s", a.value, a.err, c.constraint)
		}
		return nil
	}
	if c.constraint != "" {
		refusal, ok := errors.AsType[*number.ConstraintError](a.err)
		if !ok || string(refusal.Constraint) != goName(c.constraint) {
			return fmt.Errorf("got %v, %v, want a refusal by %s", a.value, a.err, c.constraint)
		}
		return nil
	}
	if slices.Contains(listedLimits[c.reason], c.format) {
		refusal, ok := errors.AsType[*number.LimitError](a.err)
		bound := int64(math.MaxInt64)
		if strings.HasPrefix(c.text, "-") {
			bound = math.MinInt64
		}
		if !ok || string(refusal.Limit) != c.reason || refusal.Index != c.index || refusal.Bound != bound {
			return fmt.Errorf("got %v, %v, want a limit, %s at %d, bound %d", a.value, a.err, c.reason, c.index, bound)
		}
		return nil
	}
	refusal, ok := errors.AsType[*number.SyntaxError](a.err)
	if !ok || string(refusal.Reason) != c.reason || refusal.Index != c.index {
		return fmt.Errorf("got %v, %v, want %s at %d", a.value, a.err, c.reason, c.index)
	}
	return nil
}

// askZeroMaxLength holds a case of a max_length of 0 to the rule of the hub's Allowed differences.
func askZeroMaxLength(c suiteCase) error {
	options, err := optionsOf(c)
	if err != nil {
		return err
	}
	if len(c.options) != 1 {
		return errors.New("a max_length of 0 beside another option, which the hub's rule does not cover")
	}
	grammar, err := number.NewGrammar(options.grammar)
	if err != nil {
		return fmt.Errorf("the grammar is refused: %w", err)
	}
	if c.format == "scan" {
		return nil
	}
	for length, constraint := range map[int]string{128: "", 129: "max_length"} {
		c := c
		c.text = strings.Repeat("1", length)
		for _, a := range read(c, grammar, must(number.NewParser(grammar, number.ParserOptions{}))) {
			refusal, refused := errors.AsType[*number.ConstraintError](a.err)
			if refused != (constraint != "") || refused && string(refusal.Constraint) != goName(constraint) {
				return fmt.Errorf("%s of %d bytes: %v", a.by, length, a.err)
			}
		}
	}
	return nil
}

func askWrite(c suiteCase) error {
	var digits string
	if err := json.Unmarshal(c.value, &digits); err != nil {
		return err
	}
	value, err := strconv.ParseUint(digits, 16, 64)
	if err != nil {
		return err
	}
	if got := number.FormatFloat64(math.Float64frombits(value)); got != *c.written {
		return fmt.Errorf("FormatFloat64: got %q, want %q", got, *c.written)
	}
	return nil
}

type caseOptions struct {
	grammar number.GrammarOptions
	parser  number.ParserOptions
}

func optionsOf(c suiteCase) (caseOptions, error) {
	var o caseOptions
	for name, raw := range c.options {
		var target any
		switch name {
		case "allow_plus_sign":
			target = &o.grammar.AllowPlusSign
		case "allow_leading_point":
			target = &o.grammar.AllowLeadingPoint
		case "allow_separators":
			target = &o.grammar.AllowSeparators
		case "allow_radix_prefixes":
			target = &o.grammar.AllowRadixPrefixes
		case "allow_special_values":
			target = &o.grammar.AllowSpecialValues
		case "max_length":
			target = &o.grammar.MaxLength
		case "min_length":
			target = &o.grammar.MinLength
		case "allow_integral_decimals":
			target = &o.parser.AllowIntegralDecimals
		case "refuse_overflow":
			target = &o.parser.RefuseOverflow
		default:
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				return o, err
			}
			bound, err := decimalOf(text)
			if err != nil {
				return o, err
			}
			switch name {
			case "min":
				o.parser.Min = &bound
			case "exclusive_min":
				o.parser.ExclusiveMin = &bound
			case "max":
				o.parser.Max = &bound
			case "exclusive_max":
				o.parser.ExclusiveMax = &bound
			case "multiple_of":
				o.parser.MultipleOf = &bound
			}
			continue
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return o, err
		}
	}
	return o, nil
}

// decimalOf makes a decimal of RFC 8259's form, of any size, and not by the library's own read.
func decimalOf(text string) (number.Decimal, error) {
	digits, power, _ := strings.Cut(text, "e")
	whole, fraction, _ := strings.Cut(digits, ".")
	unscaled, ok := new(big.Int).SetString(whole+fraction, 10)
	if !ok {
		return number.Decimal{}, fmt.Errorf("a bound %q", text)
	}
	exponent := 0
	if power != "" {
		var err error
		if exponent, err = strconv.Atoi(power); err != nil {
			return number.Decimal{}, err
		}
	}
	return number.NewDecimalFromBigInt(unscaled, int32(exponent-len(fraction))), nil
}

// members reads an object of the suite, whose values are strings and integers, or a string, which is
// then under "".
func members(raw json.RawMessage) (map[string]string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		object = map[string]any{"": value}
	}
	texts := map[string]string{}
	for key, member := range object {
		texts[key] = fmt.Sprint(member)
	}
	return texts, nil
}

// written takes away the parts that are not written, which the suite leaves out.
func written(parts map[string]string) map[string]string {
	maps.DeleteFunc(parts, func(_, part string) bool { return part == "" })
	return parts
}

func formMembers(f number.Form) map[string]string {
	parts := map[string]string{"kind": string(f.Kind()), "sign": f.Sign()}
	switch f.Kind() {
	case number.KindInteger, number.KindBasedInteger:
		parts["digits"] = f.Digits()
		if f.Kind() == number.KindBasedInteger {
			parts["radix"] = strconv.Itoa(f.Radix())
		}
		value, err := f.BigInt()
		if err != nil {
			parts["error"] = err.Error()
		}
		parts["value"] = value.String()
	case number.KindFloat:
		parts["integer"], parts["fraction"] = f.Digits(), f.Fraction()
		parts["exponent_sign"], parts["exponent"] = f.ExponentSign(), f.Exponent()
		// The suite states the exact value of a form that is past the digits a Decimal may have, so it
		// is made here of the parts, and a Decimal is held to it below.
		plain := strings.NewReplacer("_", "")
		unscaled, _ := new(big.Int).SetString(plain.Replace(f.Digits()+f.Fraction()), 10)
		if f.Sign() == "-" {
			unscaled.Neg(unscaled)
		}
		exponent, _ := strconv.Atoi(f.ExponentSign() + plain.Replace(f.Exponent()))
		scale := len(plain.Replace(f.Fraction())) - exponent
		parts["unscaled"], parts["scale"] = unscaled.String(), strconv.Itoa(scale)
		if d, err := f.Decimal(); err == nil {
			if unscaled.Sign() == 0 {
				scale = max(scale, 0)
			}
			if d.Unscaled().Cmp(unscaled) != 0 || int(d.Exponent()) != -scale {
				parts["decimal"] = d.String()
			}
		}
	case number.KindNaN, number.KindInfinity:
		parts["kind"], parts["special"] = "special-value", parts["kind"]
	}
	return written(parts)
}

func decimalMembers(d number.Decimal) map[string]string {
	return map[string]string{"unscaled": d.Unscaled().String(), "exponent": strconv.Itoa(int(d.Exponent()))}
}

func bits64(v float64) string { return fmt.Sprintf("%016x", math.Float64bits(v)) }
func bits32(v float32) string { return fmt.Sprintf("%08x", math.Float32bits(v)) }

// goName is an option's name as Go spells it: MaxLength of max_length.
func goName(name string) string {
	var b strings.Builder
	for word := range strings.SplitSeq(name, "_") {
		b.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return b.String()
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
