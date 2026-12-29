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
		"allow_radix_prefixes", "allow_special_values", "allow_leading_zeros", "refuse_exponent"}
	lengthOptions = []string{"min_length", "max_length"}
	digitOptions  = []string{"max_integer_digits", "max_decimal_integer_digits", "max_fraction_digits"}
	boundOptions  = []string{"min", "exclusive_min", "max", "exclusive_max", "multiple_of"}
	textOptions   = slices.Concat(switchOptions, lengthOptions, digitOptions)
	typedOptions  = slices.Concat(textOptions, boundOptions, []string{"size"})
	grammarReason = []string{"CHARACTER", "END", "NAN", "INFINITY"}
)

func textFormat(reasons ...string) suiteFormat {
	return suiteFormat{textOptions, slices.Concat(grammarReason, reasons), lengthOptions,
		[]string{"max_length"}, false}
}

func typedFormat(options []string, reasons []string, rules ...string) suiteFormat {
	return suiteFormat{
		slices.Concat(typedOptions, options),
		slices.Concat(grammarReason, reasons),
		slices.Concat(lengthOptions, boundOptions, []string{"size"}, options, rules),
		slices.Concat([]string{"max_length"}, rules),
		false,
	}
}

var (
	integerOptions = []string{"allow_integral_decimals"}
	floatOptions   = []string{"refuse_overflow"}
	writerOptions  = []string{"max_fraction_digits", "min_fraction_digits", "rounding", "max_integer_digits"}
)

var formats = map[string]suiteFormat{
	"number":        textFormat(),
	"scan":          textFormat(),
	"rational":      textFormat("SPECIAL_VALUE"),
	"complex":       textFormat("SPECIAL_VALUE"),
	"int64":         typedFormat(integerOptions, []string{"SPECIAL_VALUE", "DECIMAL", "RANGE"}),
	"uint64":        typedFormat(integerOptions, []string{"SPECIAL_VALUE", "DECIMAL", "RANGE"}),
	"integer":       typedFormat(integerOptions, []string{"SPECIAL_VALUE", "DECIMAL"}),
	"binary64":      typedFormat(floatOptions, nil, "refuse_overflow"),
	"binary32":      typedFormat(floatOptions, nil, "refuse_overflow"),
	"hex-float":     typedFormat(floatOptions, []string{"SPECIAL_VALUE"}, "refuse_overflow"),
	"hex-float32":   typedFormat(floatOptions, []string{"SPECIAL_VALUE"}, "refuse_overflow"),
	"decimal":       typedFormat(nil, []string{"SPECIAL_VALUE"}, "exponent"),
	"binary64-text": {writes: true},
	"decimal-text":  {options: writerOptions, constraints: []string{"max_integer_digits"}, writes: true},
}

// The cases of the suite at the commit that scripts/fetch-references.sh pins. A moved pin changes
// them, and shows here what it brings.
var wantCases = map[string]int{
	"number": 9180, "scan": 6251, "rational": 1339, "complex": 1800, "int64": 1581, "uint64": 397,
	"integer": 1411, "decimal": 1390, "binary64": 1608, "binary32": 1281, "hex-float": 1469,
	"hex-float32": 1431, "binary64-text": 3, "decimal-text": 884,
}

// What the runner does not ask, by why, and how many of each there are: the hub's Allowed
// differences of this port, and the capabilities it lacks.
var wantUnasked = map[string]int{
	"lone_surrogates":                          7,
	"exponent_past_int32":                      14,
	"a grammar's 0, which is a figure not set": 8,
}

// A pad of characters beyond ASCII, of one to four octets, that a range is read from within.
const pad = "a\u00e9\u4e00\U0001F600"

func TestHub(t *testing.T) {
	hub := hubDirectory(t, "ltr8-number", "LTR8_HUB_NUMBER")
	readme, err := os.ReadFile(filepath.Join(hub, "conformance", "cases", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	listedLimits = readLimits(string(readme))
	want := map[string][]string{"exponent": {"decimal"}, "RANGE": {"int64", "uint64"}}
	if !maps.EqualFunc(listedLimits, want, slices.Equal) {
		t.Errorf("the README's limits are %v, want %v", listedLimits, want)
	}
	cases, err := readSuite(hub, formats)
	if err != nil {
		t.Errorf("the suite is at fault:\n%v", err)
	}
	counts, unasked, failed := map[string]int{}, map[string]int{}, 0
	for _, c := range cases {
		counts[c.format]++
		if why := unaskedBecause(c); why != "" {
			unasked[why]++
			continue
		}
		if err := ask(c); err != nil {
			failed++
			if failed < 200 {
				t.Errorf("%s: %v", c.id, err)
			}
		}
	}
	if !maps.Equal(counts, wantCases) {
		t.Errorf("the cases by format:\n got %v\nwant %v", counts, wantCases)
	}
	if !maps.Equal(unasked, wantUnasked) {
		t.Errorf("the cases not asked:\n got %v\nwant %v", unasked, wantUnasked)
	}
	ran := len(cases) - sum(unasked)
	t.Logf("%d cases ran, %d passed, %d failed, and %d were not asked: %v", ran, ran-failed, failed,
		sum(unasked), unasked)
	t.Logf("of the cases that ran, these of hex-float and hex-float32 open with no \"0x\" after the "+
		"sign, and are held to their opening (askHex): %v", hexOpening)
}

func sum(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

// unaskedBecause names why the runner does not ask a case, and is "" of a case it asks.
func unaskedBecause(c suiteCase) string {
	switch {
	case c.loneSurrogate:
		return "lone_surrogates"
	case c.format == "decimal-text" && strings.Contains(string(c.value), `"2147483648"`):
		return "exponent_past_int32"
	}
	if slices.Contains([]string{"number", "scan"}, c.format) {
		for _, name := range slices.Concat([]string{"max_length"}, digitOptions) {
			if string(c.options[name]) == "0" {
				return "a grammar's 0, which is a figure not set"
			}
		}
	}
	return ""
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

// An answer is what a read gives, in the suite's shapes: a value, as its members or under "" alone,
// or an error. An offset is what its index counts past the case's own.
type answer struct {
	by     string
	value  map[string]string
	err    error
	offset int
}

func scalar(by, value string, err error) answer {
	return answer{by: by, value: map[string]string{"": value}, err: err}
}

func ask(c suiteCase) error {
	switch c.format {
	case "binary64-text":
		return askFloatText(c)
	case "decimal-text":
		return askWriter(c)
	}
	f, err := build(c)
	if c.refusesOption {
		if err == nil {
			return errors.New("the options are admitted, and the case refuses them")
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("the options are refused: %w", err)
	}
	if isHex(c.format) {
		var done bool
		if c, done, err = askHex(c, f); done {
			return err
		}
	}
	answers := f.read(c.text)
	if len(c.options) == 0 {
		standard, _ := build(suiteCase{format: c.format})
		standard.c, standard.standard = c, true
		for _, a := range standard.read(c.text) {
			a.by = "the standard format's " + a.by
			answers = append(answers, a)
		}
	}
	for _, a := range answers {
		if err := judge(c, a); err != nil {
			return fmt.Errorf("%s: %w", a.by, err)
		}
	}
	return nil
}

func isHex(format string) bool { return strings.HasPrefix(format, "hex-float") }

// hexOpening counts the cases of hex-float and hex-float32, by format, whose text opens with no
// "0x" after its sign, which a format of AllowHexFloats reads as a number.
var hexOpening = map[string]int{}

// askHex asks a case of hex-float or hex-float32 of a format of AllowHexFloats, which takes a
// hexadecimal float beside a number as the Java's FloatFormat does: the hub's docs/surface.md, A
// finite text that rounds to an infinity. The production hex-float holds no special value and no
// based integer, and the format is built with neither. Three kinds of text are asked of it as they
// are:
//
//   - a text that opens with "0x" after its sign, which the format reads as a hexadecimal float,
//     and refuses as one, so that its answer is the case's;
//   - a text refused for its length, which is judged first;
//   - a special value whole, which the format refuses as NAN or INFINITY at 0, and which the case
//     names SPECIAL_VALUE where it sets allow_special_values: that switch changes only the name.
//
// Any other text the production refuses at its opening, the sign's end or the "0" after it, and the
// format reads it as a number. Of such a case askHex holds the case's refusal to that opening, and
// the format's answer to that of the same format without AllowHexFloats; no read of the port gives
// the production's refusal of it.
func askHex(c suiteCase, f *built) (suiteCase, bool, error) {
	text := c.text
	i := 0
	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "+") {
		i = 1
	}
	if strings.HasPrefix(text[i:], "0x") || c.accepted != nil || c.constraint != "" {
		return c, false, nil
	}
	if c.reason == "SPECIAL_VALUE" || c.reason == "NAN" || c.reason == "INFINITY" {
		if c.reason == "SPECIAL_VALUE" {
			c.reason = "INFINITY"
			if strings.Contains(strings.ToLower(text), "nan") {
				c.reason = "NAN"
			}
		}
		return c, false, nil
	}
	hexOpening[c.format]++
	plus := string(c.options["allow_plus_sign"]) == "true"
	at := 0
	if strings.HasPrefix(text, "-") || plus && strings.HasPrefix(text, "+") {
		at = 1
	}
	if at < len(text) && text[at] == '0' {
		at++
	}
	reason := "CHARACTER"
	if at == len(text) {
		reason = "END"
	}
	if c.reason != reason || c.index != at {
		return c, true, fmt.Errorf("the case is refused %s at %d, and its opening %s at %d", c.reason,
			c.index, reason, at)
	}
	number := c
	number.format = strings.Replace(c.format, "hex-float", "binary", 1)
	if number.format == "binary" {
		number.format = "binary64"
	}
	number.options = maps.Clone(c.options)
	delete(number.options, "allow_special_values")
	delete(number.options, "allow_radix_prefixes")
	plain, err := build(number)
	if err != nil {
		return c, true, fmt.Errorf("the options make no format without AllowHexFloats: %w", err)
	}
	got, want := f.float.ParseString, plain.float.ParseString
	gotText, gotErr := got(text)
	wantText, wantErr := want(text)
	if gotText != wantText || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
		return c, true, fmt.Errorf("read %q, %v; without AllowHexFloats %q, %v", gotText, gotErr,
			wantText, wantErr)
	}
	return c, true, nil
}

func judge(c suiteCase, a answer) error {
	if c.accepted != nil {
		if a.err != nil {
			return fmt.Errorf("refused, %w; want %s", a.err, c.accepted)
		}
		if a.value == nil {
			return nil // A check, or a quiet read, that answered as it should.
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
	if a.err == nil {
		return fmt.Errorf("read, %v", a.value)
	}
	if errors.Is(a.err, errQuiet) {
		return nil
	}
	if c.constraint != "" && slices.Contains(listedLimits[c.constraint], c.format) {
		refusal, ok := errors.AsType[*number.LimitError](a.err)
		if !ok || string(refusal.Limit) != strings.ToUpper(c.constraint) || refusal.Index != -1 || refusal.Bound == 0 {
			return fmt.Errorf("got %v, want a limit, %s", a.err, c.constraint)
		}
		return nil
	}
	if c.constraint != "" {
		refusal, ok := errors.AsType[*number.ConstraintError](a.err)
		if !ok || string(refusal.Constraint) != goName(c.constraint) {
			return fmt.Errorf("got %v, want a refusal by %s", a.err, c.constraint)
		}
		return nil
	}
	index := c.index + a.offset
	if slices.Contains(listedLimits[c.reason], c.format) {
		refusal, ok := errors.AsType[*number.LimitError](a.err)
		if !ok || string(refusal.Limit) != c.reason || refusal.Index != index {
			return fmt.Errorf("got %v, want a limit, %s at %d", a.err, c.reason, index)
		}
		return nil
	}
	refusal, ok := errors.AsType[*number.SyntaxError](a.err)
	if !ok || string(refusal.Reason) != c.reason || c.index >= 0 && refusal.Index != index {
		return fmt.Errorf("got %v, want %s at %d", a.err, c.reason, index)
	}
	return nil
}

// errQuiet is the answer of a quiet read or a check that refused, as the case says it should.
var errQuiet = errors.New("refused, and quietly")

// quiet is the answer of a read that answers whether, ok, in place of an error.
func quiet(by string, ok bool) answer {
	if ok {
		return answer{by: by}
	}
	return answer{by: by, err: errQuiet}
}

// A format built of a case's options, and what reads it asks.
type built struct {
	c        suiteCase
	standard bool
	grammar  number.Grammar
	integer  *number.IntegerFormat
	decimal  *number.DecimalFormat
	float    *number.FloatFormat
	rational *number.RationalFormat
	complex  *number.ComplexFormat
}

func build(c suiteCase) (*built, error) {
	b := &built{c: c}
	o, err := optionsOf(c)
	if err != nil {
		return nil, err
	}
	switch c.format {
	case "number", "scan":
		b.grammar, err = number.NewGrammar(o.grammar)
	case "rational":
		b.rational, err = number.NewRationalFormat(number.RationalOptions{
			AllowPlusSign: o.text.AllowPlusSign, AllowLeadingPoint: o.text.AllowLeadingPoint,
			AllowSeparators: o.text.AllowSeparators, AllowRadixPrefixes: o.text.AllowRadixPrefixes,
			AllowSpecialValues: o.text.AllowSpecialValues, AllowLeadingZeros: o.text.AllowLeadingZeros,
			RefuseExponent: o.text.RefuseExponent, MinLength: o.text.MinLength,
			MaxLength: o.text.MaxLength, MaxIntegerDigits: o.text.MaxIntegerDigits,
			MaxDecimalIntegerDigits: o.text.MaxDecimalIntegerDigits,
			MaxFractionDigits:       o.text.MaxFractionDigits,
		})
	case "complex":
		b.complex, err = number.NewComplexFormat(number.ComplexOptions{
			AllowPlusSign: o.text.AllowPlusSign, AllowLeadingPoint: o.text.AllowLeadingPoint,
			AllowSeparators: o.text.AllowSeparators, AllowRadixPrefixes: o.text.AllowRadixPrefixes,
			AllowSpecialValues: o.text.AllowSpecialValues, AllowLeadingZeros: o.text.AllowLeadingZeros,
			RefuseExponent: o.text.RefuseExponent, MinLength: o.text.MinLength,
			MaxLength: o.text.MaxLength, MaxIntegerDigits: o.text.MaxIntegerDigits,
			MaxDecimalIntegerDigits: o.text.MaxDecimalIntegerDigits,
			MaxFractionDigits:       o.text.MaxFractionDigits,
		})
	case "int64", "uint64", "integer":
		b.integer, err = number.NewIntegerFormat(number.IntegerOptions{
			AllowPlusSign: o.text.AllowPlusSign, AllowLeadingPoint: o.text.AllowLeadingPoint,
			AllowSeparators: o.text.AllowSeparators, AllowRadixPrefixes: o.text.AllowRadixPrefixes,
			AllowSpecialValues: o.text.AllowSpecialValues, AllowLeadingZeros: o.text.AllowLeadingZeros,
			RefuseExponent: o.text.RefuseExponent, MinLength: o.text.MinLength,
			MaxLength: o.text.MaxLength, MaxIntegerDigits: o.text.MaxIntegerDigits,
			MaxDecimalIntegerDigits: o.text.MaxDecimalIntegerDigits,
			MaxFractionDigits:       o.text.MaxFractionDigits,
			AllowIntegralDecimals:   o.integral, Size: o.size,
			Min: o.min, ExclusiveMin: o.exclusiveMin, Max: o.max, ExclusiveMax: o.exclusiveMax,
			MultipleOf: o.multipleOf,
		})
	case "decimal":
		b.decimal, err = number.NewDecimalFormat(number.DecimalOptions{
			AllowPlusSign: o.text.AllowPlusSign, AllowLeadingPoint: o.text.AllowLeadingPoint,
			AllowSeparators: o.text.AllowSeparators, AllowRadixPrefixes: o.text.AllowRadixPrefixes,
			AllowSpecialValues: o.text.AllowSpecialValues, AllowLeadingZeros: o.text.AllowLeadingZeros,
			RefuseExponent: o.text.RefuseExponent, MinLength: o.text.MinLength,
			MaxLength: o.text.MaxLength, MaxIntegerDigits: o.text.MaxIntegerDigits,
			MaxDecimalIntegerDigits: o.text.MaxDecimalIntegerDigits,
			MaxFractionDigits:       o.text.MaxFractionDigits, Size: o.size,
			Min: o.min, ExclusiveMin: o.exclusiveMin, Max: o.max, ExclusiveMax: o.exclusiveMax,
			MultipleOf: o.multipleOf,
		})
	case "binary64", "binary32", "hex-float", "hex-float32":
		width := number.WidthBinary64
		if strings.HasSuffix(c.format, "32") {
			width = number.WidthBinary32
		}
		// hex-float and hex-float32 are a format of AllowHexFloats that reads no special value and
		// no based integer: their production holds neither (askHex).
		hex := isHex(c.format)
		b.float, err = number.NewFloatFormat(number.FloatOptions{
			AllowPlusSign: o.text.AllowPlusSign, AllowLeadingPoint: o.text.AllowLeadingPoint,
			AllowSeparators:    o.text.AllowSeparators,
			AllowRadixPrefixes: o.text.AllowRadixPrefixes && !hex,
			AllowSpecialValues: o.text.AllowSpecialValues && !hex,
			AllowLeadingZeros:  o.text.AllowLeadingZeros,
			RefuseExponent:     o.text.RefuseExponent, MinLength: o.text.MinLength,
			MaxLength: o.text.MaxLength, MaxIntegerDigits: o.text.MaxIntegerDigits,
			MaxDecimalIntegerDigits: o.text.MaxDecimalIntegerDigits,
			MaxFractionDigits:       o.text.MaxFractionDigits,
			Width:                   width, AllowHexFloats: hex,
			RefuseOverflow: o.overflow, Size: o.size,
			Min: o.min, ExclusiveMin: o.exclusiveMin, Max: o.max, ExclusiveMax: o.exclusiveMax,
			MultipleOf: o.multipleOf,
		})
	}
	return b, err
}

// read asks a text of every read there is for the case's format: of the text, of a range of it
// within a pad of characters beyond ASCII, and of the octets of that range; each quiet read and
// check; the text as given, and its write as given.
func (b *built) read(text string) []answer {
	padded := pad + text + pad
	from, to := len(pad), len(pad)+len(text)
	octets := []byte(padded)
	var answers []answer
	ranged := func(a answer) answer { a.offset = from; return a }
	type reads struct {
		whole  func(string) answer
		ranged func(string, int, int) answer
		bytes  func([]byte, int, int) answer
	}
	var all []reads
	add := func(name string, parse func(string) (map[string]string, error),
		parseRange func(string, int, int) (map[string]string, error),
		parseBytes func([]byte, int, int) (map[string]string, error)) {
		all = append(all, reads{
			func(s string) answer { v, err := parse(s); return answer{by: name, value: v, err: err} },
			func(s string, i, j int) answer {
				v, err := parseRange(s, i, j)
				return answer{by: name + "Range", value: v, err: err}
			},
			func(s []byte, i, j int) answer {
				v, err := parseBytes(s, i, j)
				return answer{by: name + "Bytes", value: v, err: err}
			},
		})
	}
	checks := func(name string, whole func(string) bool, rangeOf func(string, int, int) bool,
		bytesOf func([]byte, int, int) bool) {
		answers = append(answers, quiet(name, whole(text)),
			ranged(quiet(name+"Range", rangeOf(padded, from, to))),
			ranged(quiet(name+"Bytes", bytesOf(octets, from, to))))
	}
	texts := func(name string, whole func(string) (string, error),
		rangeOf func(string, int, int) (string, error), bytesOf func([]byte, int, int) (string, error),
		appendString func([]byte, string) ([]byte, error), writable func(string) bool) {
		for _, a := range []answer{
			textAnswer(name, text)(whole(text)),
			ranged(textAnswer(name+"Range", text)(rangeOf(padded, from, to))),
			ranged(textAnswer(name+"Bytes", text)(bytesOf(octets, from, to))),
		} {
			answers = append(answers, a)
		}
		dst := []byte("x")
		written, err := appendString(dst, text)
		switch {
		case err == nil && string(written) != "x"+text:
			answers = append(answers, answer{by: "AppendString", err: fmt.Errorf("wrote %q", written)})
		case err != nil && string(written) != "x":
			answers = append(answers, answer{by: "AppendString", err: fmt.Errorf("refused, and wrote %q", written)})
		case err != nil:
			answers = append(answers, answer{by: "AppendString", err: err})
		}
		answers = append(answers, quiet("WritableString", writable(text)))
	}
	switch c := b.c; c.format {
	case "number":
		form, err := b.grammar.Parse(text)
		answers = append(answers, answer{by: "Parse", value: formMembers(form), err: err},
			quiet("Valid", b.grammar.Valid(text)))
	case "scan":
		end, err := b.grammar.Scan(text)
		answers = append(answers, answer{by: "Scan", value: map[string]string{"end": strconv.Itoa(end)}, err: err})
		end, err = b.grammar.ScanBytes([]byte(text))
		answers = append(answers, answer{by: "ScanBytes", value: map[string]string{"end": strconv.Itoa(end)}, err: err})
	case "rational":
		if !b.standard {
			form, err := b.grammar0(c).ParseRational(text)
			answers = append(answers, answer{by: "Grammar.ParseRational", value: written(map[string]string{
				"sign": form.Sign(), "numerator": form.Numerator(), "denominator": form.Denominator()}), err: err})
		}
		f := b.rational
		terms := func(n, d *big.Int) [2]*big.Int { return [2]*big.Int{n, d} }
		judgeTerms := func(t [2]*big.Int, err error) (map[string]string, error) {
			if err != nil {
				return nil, err
			}
			return rationalMembers(c, t)
		}
		add("ParseRationalValue",
			func(s string) (map[string]string, error) { return judgeTerms(number.ParseRationalValue(f, s, terms)) },
			func(s string, i, j int) (map[string]string, error) {
				return judgeTerms(number.ParseRationalValueRange(f, s, i, j, terms))
			},
			func(s []byte, i, j int) (map[string]string, error) {
				return judgeTerms(number.ParseRationalValueBytes(f, s, i, j, terms))
			})
		rat, err := f.Parse(text)
		if t, ok := number.TryParseRationalValue(f, text, terms); err == nil && ok {
			if want := new(big.Rat).SetFrac(t[0], t[1]); want.Cmp(rat) != 0 {
				answers = append(answers, answer{by: "Parse", err: fmt.Errorf("read %v", rat)})
			}
		} else {
			answers = append(answers, answer{by: "Parse", err: err})
		}
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
	case "complex":
		if !b.standard {
			form, err := b.grammar0(c).ParseComplex(text)
			answers = append(answers, answer{by: "Grammar.ParseComplex", value: written(map[string]string{
				"real_sign": form.RealSign(), "real": form.Real(),
				"imaginary_sign": form.ImaginarySign(), "imaginary": form.Imaginary()}), err: err})
		}
		f := b.complex
		parts := func(r, i number.Decimal) [2]number.Decimal { return [2]number.Decimal{r, i} }
		judgeParts := func(p [2]number.Decimal, err error) (map[string]string, error) {
			if err != nil {
				return nil, err
			}
			return complexMembers(c, p)
		}
		add("ParseComplexValue",
			func(s string) (map[string]string, error) { return judgeParts(number.ParseComplexValue(f, s, parts)) },
			func(s string, i, j int) (map[string]string, error) {
				return judgeParts(number.ParseComplexValueRange(f, s, i, j, parts))
			},
			func(s []byte, i, j int) (map[string]string, error) {
				return judgeParts(number.ParseComplexValueBytes(f, s, i, j, parts))
			})
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
	case "int64":
		f := b.integer
		add("ParseInt64", int64Of(f.ParseInt64), rangeOf(f.ParseInt64Range), bytesOf(f.ParseInt64Bytes))
		answers = append(answers, quiet("TryParseInt64", second(f.TryParseInt64(text))))
		if formErr := b.plainForm(text); formErr != nil {
			answers = append(answers, *formErr)
		}
	case "uint64":
		f := b.integer
		add("ParseUint64", uint64Of(f.ParseUint64), rangeOf(f.ParseUint64Range), bytesOf(f.ParseUint64Bytes))
		answers = append(answers, quiet("TryParseUint64", second(f.TryParseUint64(text))))
	case "integer":
		f := b.integer
		add("Parse", bigOf(f.Parse), rangeOf(f.ParseRange), bytesOf(f.ParseBytes))
		answers = append(answers, quiet("TryParse", second(f.TryParse(text))))
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
		if formErr := b.plainForm(text); formErr != nil {
			answers = append(answers, *formErr)
		}
	case "binary64", "hex-float":
		f := b.float
		add("Parse", floatOf(f.Parse), rangeOf(f.ParseRange), bytesOf(f.ParseBytes))
		answers = append(answers, quiet("TryParse", second(f.TryParse(text))))
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
		if formErr := b.plainForm(text); formErr != nil {
			answers = append(answers, *formErr)
		}
	case "binary32", "hex-float32":
		f := b.float
		add("ParseFloat32", float32Of(f.ParseFloat32), rangeOf(f.ParseFloat32Range), bytesOf(f.ParseFloat32Bytes))
		add("Parse", float64As32(f.Parse), rangeOf(as32(f.ParseRange)), bytesOf(as32(f.ParseBytes)))
		answers = append(answers, quiet("TryParseFloat32", second(f.TryParseFloat32(text))))
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
	case "decimal":
		f := b.decimal
		add("Parse", decimalOfRead(f.Parse), rangeOf(f.ParseRange), bytesOf(f.ParseBytes))
		answers = append(answers, quiet("TryParse", second(f.TryParse(text))))
		checks("Valid", f.Valid, f.ValidRange, f.ValidBytes)
		texts("ParseString", f.ParseString, f.ParseStringRange, f.ParseStringBytes, f.AppendString, f.WritableString)
		if formErr := b.plainForm(text); formErr != nil {
			answers = append(answers, *formErr)
		}
	}
	for _, r := range all {
		answers = append(answers, r.whole(text), ranged(r.ranged(padded, from, to)), ranged(r.bytes(octets, from, to)))
	}
	return answers
}

// The grammar of a case's text options, which a form is read by.
func (b *built) grammar0(c suiteCase) number.Grammar {
	o, _ := optionsOf(c)
	g, _ := number.NewGrammar(o.grammar)
	return g
}

// plainForm holds the value of a form, of a case of no option but the text's, to the read's: it
// answers nil where they agree, and where the form has no value to compare.
func (b *built) plainForm(text string) *answer {
	c := b.c
	for name := range c.options {
		if !slices.Contains(textOptions, name) {
			return nil
		}
	}
	o, err := optionsOf(c)
	if err != nil {
		return &answer{by: "Form", err: err}
	}
	g, err := number.NewGrammar(o.grammar)
	if err != nil {
		return nil
	}
	form, err := g.Parse(text)
	if err != nil {
		return nil
	}
	var got, want string
	var gotErr, wantErr error
	switch c.format {
	case "int64":
		v, err := form.Int64()
		w, werr := b.integer.ParseInt64(text)
		got, gotErr, want, wantErr = strconv.FormatInt(v, 10), err, strconv.FormatInt(w, 10), werr
	case "integer":
		v, err := form.BigInt()
		w, werr := b.integer.Parse(text)
		got, gotErr, want, wantErr = fmt.Sprint(v), err, fmt.Sprint(w), werr
	case "binary64":
		v, _ := form.Float64()
		w, werr := b.float.Parse(text)
		if werr != nil {
			return nil // The form reads every special value, and an infinity past the greatest.
		}
		got, want = bits64(v), bits64(w)
	case "decimal":
		v, err := form.Decimal()
		w, werr := b.decimal.Parse(text)
		got, gotErr, want, wantErr = v.String(), err, w.String(), werr
	default:
		return nil
	}
	if (gotErr == nil) != (wantErr == nil) || gotErr == nil && got != want {
		return &answer{by: "Form", err: fmt.Errorf("the form answers %s, %v, and the format %s, %v",
			got, gotErr, want, wantErr)}
	}
	return nil
}

func second[V any](_ V, ok bool) bool { return ok }

func textAnswer(by, text string) func(string, error) answer {
	return func(got string, err error) answer {
		if err == nil && got != text {
			return answer{by: by, err: fmt.Errorf("answered %q", got)}
		}
		return answer{by: by, err: err}
	}
}

func int64Of(f func(string) (int64, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": strconv.FormatInt(v, 10)}, err
	}
}

func uint64Of(f func(string) (uint64, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": strconv.FormatUint(v, 10)}, err
	}
}

func bigOf(f func(string) (*big.Int, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": v.String()}, err
	}
}

func floatOf(f func(string) (float64, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": bits64(v)}, err
	}
}

func float32Of(f func(string) (float32, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": bits32(v)}, err
	}
}

func float64As32(f func(string) (float64, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return map[string]string{"": bits32(float32(v))}, err
	}
}

func decimalOfRead(f func(string) (number.Decimal, error)) func(string) (map[string]string, error) {
	return func(s string) (map[string]string, error) {
		v, err := f(s)
		return decimalMembers(v), err
	}
}

// as32 is a read of a range to a float64 that holds a float32, as one to the float32.
func as32[T any](f func(T, int, int) (float64, error)) func(T, int, int) (float32, error) {
	return func(s T, i, j int) (float32, error) {
		v, err := f(s, i, j)
		return float32(v), err
	}
}

// rangeOf and bytesOf make a read of a range answer as the read of a text does.
func rangeOf[V any](f func(string, int, int) (V, error)) func(string, int, int) (map[string]string, error) {
	return func(s string, i, j int) (map[string]string, error) {
		v, err := f(s, i, j)
		return membersOf(v), err
	}
}

func bytesOf[V any](f func([]byte, int, int) (V, error)) func([]byte, int, int) (map[string]string, error) {
	return func(s []byte, i, j int) (map[string]string, error) {
		v, err := f(s, i, j)
		return membersOf(v), err
	}
}

func membersOf(v any) map[string]string {
	switch v := v.(type) {
	case int64:
		return map[string]string{"": strconv.FormatInt(v, 10)}
	case uint64:
		return map[string]string{"": strconv.FormatUint(v, 10)}
	case *big.Int:
		return map[string]string{"": v.String()}
	case float64:
		return map[string]string{"": bits64(v)}
	case float32:
		return map[string]string{"": bits32(v)}
	case number.Decimal:
		return decimalMembers(v)
	}
	panic(fmt.Sprintf("a value of %T", v))
}

// rationalMembers holds the terms a format reads to the form the case states: the numerator, its
// sign on it, and the denominator, as written.
func rationalMembers(c suiteCase, t [2]*big.Int) (map[string]string, error) {
	want, err := members(c.accepted)
	if err != nil || c.accepted == nil {
		return nil, err
	}
	numerator, _ := new(big.Int).SetString(strings.ReplaceAll(want["numerator"], "_", ""), 10)
	if want["sign"] == "-" {
		numerator.Neg(numerator)
	}
	denominator, _ := new(big.Int).SetString(strings.ReplaceAll(want["denominator"], "_", ""), 10)
	if t[0].Cmp(numerator) != 0 || t[1].Cmp(denominator) != 0 {
		return map[string]string{"numerator": t[0].String(), "denominator": t[1].String()}, nil
	}
	return want, nil
}

// complexMembers holds the parts a format reads to the form the case states, each part as decimal
// reads it.
func complexMembers(c suiteCase, p [2]number.Decimal) (map[string]string, error) {
	want, err := members(c.accepted)
	if err != nil || c.accepted == nil {
		return nil, err
	}
	part := func(sign, magnitude string) (number.Decimal, error) {
		if magnitude == "" {
			return number.Decimal{}, nil
		}
		if sign == "+" {
			sign = ""
		}
		return decimalOf(strings.ReplaceAll(sign+magnitude, "_", ""))
	}
	real, err := part(want["real_sign"], want["real"])
	if err != nil {
		return nil, err
	}
	imaginary, err := part(want["imaginary_sign"], want["imaginary"])
	if err != nil {
		return nil, err
	}
	// As decimal reads a part: a zero keeps no power of ten above 0, and none below -6176.
	same := func(want, got number.Decimal) bool {
		exponent := want.Exponent()
		if want.Sign() == 0 {
			exponent = max(min(exponent, 0), -6176)
		}
		return want.Unscaled().Cmp(got.Unscaled()) == 0 && exponent == got.Exponent()
	}
	if !same(real, p[0]) || !same(imaginary, p[1]) {
		return map[string]string{"real": p[0].String(), "imaginary": p[1].String()}, nil
	}
	return want, nil
}

func askFloatText(c suiteCase) error {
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

func askWriter(c suiteCase) error {
	var o number.DecimalWriterOptions
	for name, raw := range c.options {
		switch name {
		case "rounding":
			var rounding string
			if err := json.Unmarshal(raw, &rounding); err != nil {
				return err
			}
			switch rounding {
			case "half_even":
				o.Rounding = number.RoundHalfEven
			case "half_away_from_zero":
				o.Rounding = number.RoundHalfAwayFromZero
			default:
				o.Rounding = 9
			}
			continue
		}
		var n int64
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		switch name {
		case "max_fraction_digits":
			o.MaxFractionDigits = &n
		case "min_fraction_digits":
			o.MinFractionDigits = &n
		case "max_integer_digits":
			o.MaxIntegerDigits = &n
		}
	}
	w, err := number.NewDecimalWriter(o)
	if c.refusesOption {
		if err == nil {
			return errors.New("the options are admitted, and the case refuses them")
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("the options are refused: %w", err)
	}
	var v struct{ Unscaled, Exponent string }
	if err := json.Unmarshal(c.value, &v); err != nil {
		return err
	}
	unscaled, _ := new(big.Int).SetString(v.Unscaled, 10)
	exponent, err := strconv.ParseInt(v.Exponent, 10, 32)
	if err != nil {
		return err
	}
	d := number.NewDecimalFromBigInt(unscaled, int32(exponent))
	got, err := w.Append([]byte("x"), d)
	if w.Writable(d) != (err == nil) {
		return fmt.Errorf("Writable is %v, and Append answers %v", w.Writable(d), err)
	}
	if c.written != nil {
		if err != nil || string(got) != "x"+*c.written {
			return fmt.Errorf("got %q, %v, want %q", got, err, *c.written)
		}
		return nil
	}
	refusal, ok := errors.AsType[*number.ConstraintError](err)
	if !ok || string(refusal.Constraint) != goName(c.constraint) || string(got) != "x" {
		return fmt.Errorf("got %q, %v, want a refusal by %s", got, err, c.constraint)
	}
	return nil
}

type caseOptions struct {
	grammar                                          number.GrammarOptions
	text                                             textOf
	integral                                         bool
	overflow                                         bool
	size                                             *number.IntegerSize
	min, exclusiveMin, max, exclusiveMax, multipleOf *number.Decimal
}

// The options of a text, as every format's own options open with them.
type textOf struct {
	AllowPlusSign, AllowLeadingPoint, AllowSeparators, AllowRadixPrefixes, AllowSpecialValues,
	AllowLeadingZeros, RefuseExponent bool
	MinLength, MaxLength                                         *int64
	MaxIntegerDigits, MaxDecimalIntegerDigits, MaxFractionDigits *int64
}

func optionsOf(c suiteCase) (caseOptions, error) {
	var o caseOptions
	for name, raw := range c.options {
		var flag *bool
		switch name {
		case "allow_plus_sign":
			flag, o.grammar.AllowPlusSign = &o.text.AllowPlusSign, string(raw) == "true"
		case "allow_leading_point":
			flag, o.grammar.AllowLeadingPoint = &o.text.AllowLeadingPoint, string(raw) == "true"
		case "allow_separators":
			flag, o.grammar.AllowSeparators = &o.text.AllowSeparators, string(raw) == "true"
		case "allow_radix_prefixes":
			flag, o.grammar.AllowRadixPrefixes = &o.text.AllowRadixPrefixes, string(raw) == "true"
		case "allow_special_values":
			flag, o.grammar.AllowSpecialValues = &o.text.AllowSpecialValues, string(raw) == "true"
		case "allow_leading_zeros":
			flag, o.grammar.AllowLeadingZeros = &o.text.AllowLeadingZeros, string(raw) == "true"
		case "refuse_exponent":
			flag, o.grammar.RefuseExponent = &o.text.RefuseExponent, string(raw) == "true"
		case "allow_integral_decimals":
			flag = &o.integral
		case "refuse_overflow":
			flag = &o.overflow
		case "min_length", "max_length", "max_integer_digits", "max_decimal_integer_digits",
			"max_fraction_digits":
			var n int64
			if err := json.Unmarshal(raw, &n); err != nil {
				return o, err
			}
			grammar := map[string]*int{"min_length": &o.grammar.MinLength, "max_length": &o.grammar.MaxLength,
				"max_integer_digits": &o.grammar.MaxIntegerDigits, "max_decimal_integer_digits": &o.grammar.MaxDecimalIntegerDigits,
				"max_fraction_digits": &o.grammar.MaxFractionDigits}
			*grammar[name] = int(max(min(n, math.MaxInt32), math.MinInt32))
			figures := map[string]**int64{"min_length": &o.text.MinLength, "max_length": &o.text.MaxLength,
				"max_integer_digits": &o.text.MaxIntegerDigits, "max_decimal_integer_digits": &o.text.MaxDecimalIntegerDigits,
				"max_fraction_digits": &o.text.MaxFractionDigits}
			*figures[name] = &n
		case "size":
			var size struct {
				Bits   int64
				Signed bool
			}
			if err := json.Unmarshal(raw, &size); err != nil {
				return o, err
			}
			o.size = &number.IntegerSize{Bits: size.Bits, Signed: size.Signed}
		default:
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				return o, err
			}
			bound, err := decimalOf(text)
			if err != nil {
				return o, err
			}
			*map[string]**number.Decimal{"min": &o.min, "exclusive_min": &o.exclusiveMin, "max": &o.max,
				"exclusive_max": &o.exclusiveMax, "multiple_of": &o.multipleOf}[name] = &bound
		}
		if flag != nil {
			if err := json.Unmarshal(raw, flag); err != nil {
				return o, err
			}
		}
	}
	return o, nil
}

// decimalOf makes a decimal of RFC 8259's form, of any size, and not by the library's own read.
func decimalOf(text string) (number.Decimal, error) {
	digits, power, _ := strings.Cut(strings.ToLower(text), "e")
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

// members reads an object of the suite, whose values are strings and integers, or a string, which
// is then under "".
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
		// The suite states the exact value of a form that is past the digits a Decimal may have, so
		// it is made here of the parts, and a Decimal is held to it below.
		plain := strings.NewReplacer("_", "")
		unscaled, _ := new(big.Int).SetString(plain.Replace(f.Digits()+f.Fraction()), 10)
		if f.Sign() == "-" {
			unscaled.Neg(unscaled)
		}
		// An exponent of the suite may be past an int of 32 bits.
		exponent, _ := strconv.ParseInt(f.ExponentSign()+plain.Replace(f.Exponent()), 10, 64)
		scale := int64(len(plain.Replace(f.Fraction()))) - exponent
		parts["unscaled"], parts["scale"] = unscaled.String(), strconv.FormatInt(scale, 10)
		if d, err := f.Decimal(); err == nil {
			if unscaled.Sign() == 0 {
				scale = max(scale, 0)
			}
			if d.Unscaled().Cmp(unscaled) != 0 || int64(d.Exponent()) != -scale {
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
