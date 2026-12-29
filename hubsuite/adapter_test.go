package hubsuite_test

// The adapter of ltr8-number: the one file of the reader that names the library, stating it as
// the shared files ask it (adapter.md of the reader's notes lists what an adapter states).

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	number "ltr8.io/number"
)

// The commit of the hub the figures are of, which scripts/fetch-references.sh fetches.
const hubPin = "2d0f2c2eb0bfdc4a25a1a9d7f129d00ee0328af4"

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func ptr[T any](v T) *T { return &v }

// ── the shapes ──────────────────────────────────────────────────────────────────────────────

func numIsInt(v any) bool  { _, ok := v.(int64); return ok }
func numIsBool(v any) bool { _, ok := v.(bool); return ok }
func numIsText(v any) bool { _, ok := v.(string); return ok }

// numIsSize is a size of an integer as a case gives it: its bits and its signedness.
func numIsSize(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) == 2 && numIsInt(m["bits"]) && numIsBool(m["signed"])
}

// numIsInteger is an integer as a case writes it: a decimal string.
func numIsInteger(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	_, ok = new(big.Int).SetString(s, 10)
	return ok
}

// numIsBits is a float's bits as a case writes them: so many lower-case hexadecimal digits.
func numIsBits(width int) Shape {
	return func(v any) bool {
		s, ok := v.(string)
		if !ok || len(s) != width {
			return false
		}
		_, err := strconv.ParseUint(s, 16, 64)
		return err == nil && strings.ToLower(s) == s
	}
}

// numIsMap is an object of these keys and no other, each of its shape; those of optional may be
// left out.
func numIsMap(required, optional map[string]Shape) Shape {
	return func(v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for k, shape := range required {
			if x, ok := m[k]; !ok || !shape(x) {
				return false
			}
		}
		for k, x := range m {
			if _, ok := required[k]; ok {
				continue
			}
			if shape, ok := optional[k]; !ok || !shape(x) {
				return false
			}
		}
		return true
	}
}

func numEither(shapes ...Shape) Shape {
	return func(v any) bool {
		return slices.ContainsFunc(shapes, func(s Shape) bool { return s(v) })
	}
}

var (
	numDecimalShape = numIsMap(map[string]Shape{"exponent": numIsInteger, "unscaled": numIsInteger}, nil)
	numFormShape    = numIsMap(map[string]Shape{"kind": numIsText}, map[string]Shape{"sign": numIsText,
		"digits": numIsText, "value": numIsText, "radix": numIsInt, "integer": numIsText, "fraction": numIsText,
		"exponent": numIsText, "exponent_sign": numIsText, "unscaled": numIsText, "scale": numIsInt, "special": numIsText})
	numScanShape     = numIsMap(map[string]Shape{"end": numIsInt}, nil)
	numRationalShape = numEither(
		numIsMap(map[string]Shape{"numerator": numIsText, "denominator": numIsText}, map[string]Shape{"sign": numIsText}))
	numComplexShape = numEither(
		numIsMap(nil, map[string]Shape{"real": numIsText, "real_sign": numIsText, "imaginary": numIsText,
			"imaginary_sign": numIsText}),
		numIsMap(map[string]Shape{"real": numDecimalShape, "imaginary": numDecimalShape}, nil))
)

// ── the listings ────────────────────────────────────────────────────────────────────────────

var (
	numSwitches     = []string{"allow_plus_sign", "allow_leading_point", "allow_separators", "allow_radix_prefixes", "allow_special_values", "allow_leading_zeros", "refuse_exponent"}
	numLengths      = []string{"min_length", "max_length"}
	numDigitOptions = []string{"max_integer_digits", "max_decimal_integer_digits", "max_fraction_digits"}
	numBoundNames   = []string{"min", "exclusive_min", "max", "exclusive_max", "multiple_of"}
	numGrammar      = []string{"CHARACTER", "END", "NAN", "INFINITY"}
)

func numShapes(shape Shape, names ...[]string) map[string]Shape {
	out := map[string]Shape{}
	for _, list := range names {
		for _, n := range list {
			out[n] = shape
		}
	}
	return out
}

func numJoined(maps ...map[string]Shape) map[string]Shape {
	out := map[string]Shape{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func numReasons(names ...string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

// numTextOptions is the options of every format that reads a text: the switches, the lengths and
// the bounds on digits.
func numTextOptions() map[string]Shape {
	return numJoined(numShapes(numIsBool, numSwitches), numShapes(numIsInt, numLengths, numDigitOptions))
}

// numTyped is the options of a typed read: those of a text, the bounds on the value and a size.
func numTyped(more map[string]Shape) map[string]Shape {
	return numJoined(numTextOptions(), numShapes(numIsText, numBoundNames), map[string]Shape{"size": numIsSize}, more)
}

func numDigitBounds() map[string]string {
	return map[string]string{"max_integer_digits": "CHARACTER", "max_decimal_integer_digits": "CHARACTER",
		"max_fraction_digits": "CHARACTER"}
}

// numListing is a format that reads a text: its length held, and its constraints those of the
// length and the others named.
func numListing(value Shape, options map[string]Shape, reasons map[string]bool, constraints []string, more func(*Listing)) Listing {
	l := Listing{Options: options, Reasons: reasons, Value: value, Defaults: []string{"max_length"},
		Constraints: slices.Concat(numLengths, constraints), TextConstraints: numLengths, DigitBounds: numDigitBounds()}
	if more != nil {
		more(&l)
	}
	return l
}

var numTypedConstraints = slices.Concat(numBoundNames, []string{"size"})

func numWrites(l *Listing) { l.Writes, l.WritesValue = true, true }

// numOverflowInForce states refuse_overflow as a default: a read of a float refuses a finite text
// that rounds to an infinity where the case does not set it, always of a hexadecimal float and of
// a decimal one where allow_special_values is off (The options).
//
// The step and refuse_overflow judge a float's text, its exact value and its rounding, so that a
// case refused for either is not read again (Writing, A value written again).
func numOverflowInForce(l *Listing) {
	l.InForce = map[string]string{"refuse_overflow": "a hexadecimal read refuses an overflow always, and a decimal read where allow_special_values is off (The options)"}
	l.TextConstraints = append(slices.Clone(l.TextConstraints), "refuse_overflow", "multiple_of")
}

var numListings = map[string]Listing{
	"number": numListing(numFormShape, numTextOptions(), numReasons(numGrammar...), nil, nil),
	"scan": {Options: numTextOptions(), Reasons: numReasons(numGrammar...), Value: numScanShape,
		DigitBounds: numDigitBounds()},
	"rational": numListing(numRationalShape, numTextOptions(), numReasons(append(numGrammar, "SPECIAL_VALUE")...), nil,
		func(l *Listing) { l.WritesValue = true }),
	"complex": numListing(numComplexShape, numTextOptions(), numReasons(append(numGrammar, "SPECIAL_VALUE")...), nil, numWrites),
	"int64": numListing(numIsInteger, numTyped(map[string]Shape{"allow_integral_decimals": numIsBool}),
		numReasons(append(numGrammar, "SPECIAL_VALUE", "DECIMAL", "RANGE")...), numTypedConstraints,
		func(l *Listing) { numWrites(l); l.Limits = []string{"RANGE"} }),
	"uint64": numListing(numIsInteger, numTyped(map[string]Shape{"allow_integral_decimals": numIsBool}),
		numReasons(append(numGrammar, "SPECIAL_VALUE", "DECIMAL", "RANGE")...), numTypedConstraints,
		func(l *Listing) { numWrites(l); l.Limits = []string{"RANGE"} }),
	"integer": numListing(numIsInteger, numTyped(map[string]Shape{"allow_integral_decimals": numIsBool}),
		numReasons(append(numGrammar, "SPECIAL_VALUE", "DECIMAL")...), numTypedConstraints,
		func(l *Listing) { numWrites(l); l.TwoUnitLengths = []string{"max_length"} }),
	"binary64": numListing(numIsBits(16), numTyped(map[string]Shape{"refuse_overflow": numIsBool}),
		numReasons(numGrammar...), append(slices.Clone(numTypedConstraints), "refuse_overflow"),
		func(l *Listing) {
			numWrites(l)
			l.ExactBounds, l.Unbroken = []string{"multiple_of"}, []string{"refuse_overflow"}
			numOverflowInForce(l)
		}),
	"binary32": numListing(numIsBits(8), numTyped(map[string]Shape{"refuse_overflow": numIsBool}),
		numReasons(numGrammar...), append(slices.Clone(numTypedConstraints), "refuse_overflow"),
		func(l *Listing) {
			numWrites(l)
			l.ExactBounds, l.Unbroken = []string{"multiple_of"}, []string{"refuse_overflow"}
			numOverflowInForce(l)
		}),
	"hex-float": numListing(numIsBits(16), numTyped(map[string]Shape{"refuse_overflow": numIsBool}),
		numReasons(append(numGrammar, "SPECIAL_VALUE")...), append(slices.Clone(numTypedConstraints), "refuse_overflow"), numOverflowInForce),
	"hex-float32": numListing(numIsBits(8), numTyped(map[string]Shape{"refuse_overflow": numIsBool}),
		numReasons(append(numGrammar, "SPECIAL_VALUE")...), append(slices.Clone(numTypedConstraints), "refuse_overflow"), numOverflowInForce),
	"decimal": numListing(numDecimalShape, numTyped(nil), numReasons(append(numGrammar, "SPECIAL_VALUE")...),
		append(slices.Clone(numTypedConstraints), "exponent"),
		func(l *Listing) { numWrites(l); l.Limits = []string{"exponent"} }),
	"binary64-text": {Value: numIsBits(16), WritesValue: true, NoText: true},
	"decimal-text": {Options: map[string]Shape{"max_fraction_digits": numIsInt, "min_fraction_digits": numIsInt,
		"max_integer_digits": numIsInt, "rounding": numIsText}, Constraints: []string{"max_integer_digits"},
		Value: numDecimalShape, WritesValue: true, NoText: true,
		WriterOptions: []string{"max_fraction_digits", "min_fraction_digits", "rounding", "max_integer_digits"}},
}

// ── the options ─────────────────────────────────────────────────────────────────────────────

// numOptions is a case's options as the library's options structs hold them.
type numOptions struct {
	plus, point, separators, radix, special, zeros, noExponent       bool
	minLength, maxLength, maxInteger, maxDecimalInteger, maxFraction *int64
	integral, overflow                                               bool
	size                                                             *number.IntegerSize
	min, exclusiveMin, max, exclusiveMax, multipleOf                 *number.Decimal
}

// numDecimalOf is the Decimal of a text of RFC 8259's form, of any size, made of its digits and
// not by the library's read; false where its exponent is past an int32.
func numDecimalOf(text string) (number.Decimal, bool) {
	unscaled, exponent, ok := numExact(text)
	if !ok || !exponent.IsInt64() || exponent.Int64() < math.MinInt32 || exponent.Int64() > math.MaxInt32 {
		return number.Decimal{}, false
	}
	return number.NewDecimalFromBigInt(unscaled, int32(exponent.Int64())), true
}

// numExact is the exact value of a decimal text, its separators left out: its digits and its power
// of ten, both of any size.
func numExact(text string) (*big.Int, *big.Int, bool) {
	t := strings.ReplaceAll(strings.ToLower(text), "_", "")
	sign := ""
	if t != "" && (t[0] == '-' || t[0] == '+') {
		sign, t = t[:1], t[1:]
	}
	digits, power, hasPower := strings.Cut(t, "e")
	whole, fraction, _ := strings.Cut(digits, ".")
	if whole+fraction == "" {
		return nil, nil, false
	}
	unscaled, ok := new(big.Int).SetString(whole+fraction, 10)
	if !ok {
		return nil, nil, false
	}
	if sign == "-" {
		unscaled.Neg(unscaled)
	}
	exponent := new(big.Int)
	if hasPower {
		if _, ok := exponent.SetString(strings.TrimPrefix(power, "+"), 10); !ok {
			return nil, nil, false
		}
	}
	exponent.Sub(exponent, big.NewInt(int64(len(fraction))))
	return unscaled, exponent, true
}

func numOptionsOf(options map[string]any) (numOptions, error) {
	var o numOptions
	for name, v := range options {
		switch name {
		case "allow_plus_sign":
			o.plus = v == true
		case "allow_leading_point":
			o.point = v == true
		case "allow_separators":
			o.separators = v == true
		case "allow_radix_prefixes":
			o.radix = v == true
		case "allow_special_values":
			o.special = v == true
		case "allow_leading_zeros":
			o.zeros = v == true
		case "refuse_exponent":
			o.noExponent = v == true
		case "allow_integral_decimals":
			o.integral = v == true
		case "refuse_overflow":
			o.overflow = v == true
		case "min_length", "max_length", "max_integer_digits", "max_decimal_integer_digits", "max_fraction_digits":
			n, ok := v.(int64)
			if !ok {
				return o, fmt.Errorf("%s is no integer", name)
			}
			*map[string]**int64{"min_length": &o.minLength, "max_length": &o.maxLength,
				"max_integer_digits": &o.maxInteger, "max_decimal_integer_digits": &o.maxDecimalInteger,
				"max_fraction_digits": &o.maxFraction}[name] = &n
		case "size":
			m, _ := v.(map[string]any)
			bits, _ := m["bits"].(int64)
			signed, _ := m["signed"].(bool)
			o.size = &number.IntegerSize{Bits: bits, Signed: signed}
		case "min", "exclusive_min", "max", "exclusive_max", "multiple_of":
			text, _ := v.(string)
			d, ok := numDecimalOf(text)
			if !ok {
				return o, fmt.Errorf("the bound %q is past a Decimal's exponent", text)
			}
			*map[string]**number.Decimal{"min": &o.min, "exclusive_min": &o.exclusiveMin, "max": &o.max,
				"exclusive_max": &o.exclusiveMax, "multiple_of": &o.multipleOf}[name] = &d
		default:
			return o, fmt.Errorf("no option %s", name)
		}
	}
	return o, nil
}

// numInt is a figure as the grammar's int takes it, held within an int32 so that it fits on 386.
func numInt(p *int64) int {
	if p == nil {
		return 0
	}
	return int(max(min(*p, math.MaxInt32), math.MinInt32))
}

func numGrammarOptions(o numOptions) number.GrammarOptions {
	return number.GrammarOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
		AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
		RefuseExponent: o.noExponent, MinLength: numInt(o.minLength), MaxLength: numInt(o.maxLength),
		MaxIntegerDigits: numInt(o.maxInteger), MaxDecimalIntegerDigits: numInt(o.maxDecimalInteger),
		MaxFractionDigits: numInt(o.maxFraction)}
}

func numWidth(kind string) number.Width {
	if strings.HasSuffix(kind, "32") {
		return number.WidthBinary32
	}
	return number.WidthBinary64
}

func numOptionsFor(kind string) func(map[string]any, *Callers) (any, error) {
	return func(options map[string]any, callers *Callers) (any, error) {
		var read, write any
		if callers != nil {
			read, write = callers.Read, callers.Write
		}
		if kind == "decimal-text" {
			return numWriterOptions(options)
		}
		o, err := numOptionsOf(options)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "number", "scan":
			return numGrammarOptions(o), nil
		case "rational":
			r := number.RationalOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
				AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
				RefuseExponent: o.noExponent, MinLength: o.minLength, MaxLength: o.maxLength,
				MaxIntegerDigits: o.maxInteger, MaxDecimalIntegerDigits: o.maxDecimalInteger, MaxFractionDigits: o.maxFraction}
			r.ReadRefusal, _ = read.(number.RationalReadRefusal)
			r.WriteRefusal, _ = write.(number.RationalWriteRefusal)
			return r, nil
		case "complex":
			c := number.ComplexOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
				AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
				RefuseExponent: o.noExponent, MinLength: o.minLength, MaxLength: o.maxLength,
				MaxIntegerDigits: o.maxInteger, MaxDecimalIntegerDigits: o.maxDecimalInteger, MaxFractionDigits: o.maxFraction}
			c.ReadRefusal, _ = read.(number.ComplexReadRefusal)
			c.WriteRefusal, _ = write.(number.ComplexWriteRefusal)
			return c, nil
		case "int64", "uint64", "integer":
			i := number.IntegerOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
				AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
				RefuseExponent: o.noExponent, MinLength: o.minLength, MaxLength: o.maxLength,
				MaxIntegerDigits: o.maxInteger, MaxDecimalIntegerDigits: o.maxDecimalInteger, MaxFractionDigits: o.maxFraction,
				AllowIntegralDecimals: o.integral, Size: o.size, Min: o.min, ExclusiveMin: o.exclusiveMin, Max: o.max,
				ExclusiveMax: o.exclusiveMax, MultipleOf: o.multipleOf}
			i.ReadRefusal, _ = read.(number.IntegerReadRefusal)
			i.WriteRefusal, _ = write.(number.IntegerWriteRefusal)
			return i, nil
		case "decimal":
			d := number.DecimalOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
				AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
				RefuseExponent: o.noExponent, MinLength: o.minLength, MaxLength: o.maxLength,
				MaxIntegerDigits: o.maxInteger, MaxDecimalIntegerDigits: o.maxDecimalInteger, MaxFractionDigits: o.maxFraction,
				Size: o.size, Min: o.min, ExclusiveMin: o.exclusiveMin, Max: o.max, ExclusiveMax: o.exclusiveMax,
				MultipleOf: o.multipleOf}
			d.ReadRefusal, _ = read.(number.DecimalReadRefusal)
			d.WriteRefusal, _ = write.(number.DecimalWriteRefusal)
			return d, nil
		}
		f := number.FloatOptions{AllowPlusSign: o.plus, AllowLeadingPoint: o.point, AllowSeparators: o.separators,
			AllowRadixPrefixes: o.radix, AllowSpecialValues: o.special, AllowLeadingZeros: o.zeros,
			RefuseExponent: o.noExponent, MinLength: o.minLength, MaxLength: o.maxLength,
			MaxIntegerDigits: o.maxInteger, MaxDecimalIntegerDigits: o.maxDecimalInteger, MaxFractionDigits: o.maxFraction,
			Width: numWidth(kind), RefuseOverflow: o.overflow, Size: o.size, Min: o.min, ExclusiveMin: o.exclusiveMin,
			Max: o.max, ExclusiveMax: o.exclusiveMax, MultipleOf: o.multipleOf}
		f.ReadRefusal, _ = read.(number.FloatReadRefusal)
		f.WriteRefusal, _ = write.(number.FloatWriteRefusal)
		return f, nil
	}
}

// numWriterOptions is the options of the writer of an exact decimal to places. A rounding the
// writer has no name for is one past its two, which it refuses.
func numWriterOptions(options map[string]any) (any, error) {
	var o number.DecimalWriterOptions
	for name, v := range options {
		if name == "rounding" {
			switch v {
			case "half_even":
				o.Rounding = number.RoundHalfEven
			case "half_away_from_zero":
				o.Rounding = number.RoundHalfAwayFromZero
			default:
				o.Rounding = number.RoundHalfAwayFromZero + 1
			}
			continue
		}
		n, ok := v.(int64)
		if !ok {
			return nil, fmt.Errorf("%s is no integer", name)
		}
		switch name {
		case "max_fraction_digits":
			o.MaxFractionDigits = &n
		case "min_fraction_digits":
			o.MinFractionDigits = &n
		case "max_integer_digits":
			o.MaxIntegerDigits = &n
		default:
			return nil, fmt.Errorf("no option %s", name)
		}
	}
	return o, nil
}

// ── the values ──────────────────────────────────────────────────────────────────────────────

func numBits64(v float64) string { return fmt.Sprintf("%016x", math.Float64bits(v)) }
func numBits32(v float32) string { return fmt.Sprintf("%08x", math.Float32bits(v)) }

func numDecimalFields(d number.Decimal, call numCaller) map[string]any {
	return map[string]any{"unscaled": call(number.Decimal.Unscaled, d)[0].(*big.Int).String(),
		"exponent": strconv.FormatInt(int64(call(number.Decimal.Exponent, d)[0].(int32)), 10)}
}

// A numCaller calls an accessor of the library: directly, or through the reader's Asker, so that
// it is asked and counted.
type numCaller func(fn any, args ...any) []any

func numDirect(fn any, args ...any) []any {
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.ValueOf(a)
	}
	var out []any
	for _, r := range reflect.ValueOf(fn).Call(in) {
		out = append(out, r.Interface())
	}
	return out
}

func numAsked(ask *Asker) numCaller {
	return func(fn any, args ...any) []any {
		got, err := ask.Call(fn, args...)
		if err != nil {
			panic(err)
		}
		return got
	}
}

// numFieldsAsks is each accessor FieldsAsk asks through the Asker.
var numFieldsAsks = []string{"Form.Kind", "Form.Sign", "Form.Digits", "Form.Radix", "Form.BigInt",
	"Form.Fraction", "Form.Exponent", "Form.ExponentSign", "Decimal.Unscaled", "Decimal.Exponent"}

// numDecimalValue is the Decimal of a case's unscaled and exponent; false where the exponent is
// past an int32, which a Decimal's public exponent is.
func numDecimalValue(v any) (number.Decimal, bool) {
	m, _ := v.(map[string]any)
	unscaled, ok := new(big.Int).SetString(fmt.Sprint(m["unscaled"]), 10)
	if !ok {
		return number.Decimal{}, false
	}
	exponent, err := strconv.ParseInt(fmt.Sprint(m["exponent"]), 10, 32)
	if err != nil {
		return number.Decimal{}, false
	}
	return number.NewDecimalFromBigInt(unscaled, int32(exponent)), true
}

// numFormFields is a form as a case states it, the exact value of a float form made of its parts.
func numFormFields(f number.Form, call numCaller) (map[string]any, error) {
	str := func(fn func(number.Form) string) string { return call(fn, f)[0].(string) }
	kind := call(number.Form.Kind, f)[0].(number.Kind)
	m := map[string]any{"kind": string(kind)}
	if s := str(number.Form.Sign); s != "" {
		m["sign"] = s
	}
	put := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	switch kind {
	case number.KindInteger, number.KindBasedInteger:
		m["digits"] = str(number.Form.Digits)
		if kind == number.KindBasedInteger {
			m["radix"] = int64(call(number.Form.Radix, f)[0].(int))
		}
		got := call(number.Form.BigInt, f)
		v, _ := got[0].(*big.Int)
		err, _ := got[1].(error)
		if err != nil {
			return nil, fmt.Errorf("the form's integer: %w", err)
		}
		m["value"] = v.String()
	case number.KindFloat:
		put("integer", str(number.Form.Digits))
		put("fraction", str(number.Form.Fraction))
		put("exponent", str(number.Form.Exponent))
		put("exponent_sign", str(number.Form.ExponentSign))
		unscaled, exponent, ok := numExact(str(number.Form.Sign) + str(number.Form.Digits) + "." + str(number.Form.Fraction) + "e" + str(number.Form.ExponentSign) + numOrZero(str(number.Form.Exponent)))
		if !ok {
			return nil, errors.New("the form's parts are no decimal")
		}
		if !exponent.IsInt64() {
			return nil, errors.New("the form's scale is past an int64")
		}
		m["unscaled"], m["scale"] = unscaled.String(), -exponent.Int64()
	case number.KindNaN, number.KindInfinity:
		m["kind"], m["special"] = "special-value", string(kind)
	default:
		return nil, fmt.Errorf("a form of the kind %q", kind)
	}
	return m, nil
}

func numOrZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// numFieldsOf is the library's value as a case states it.
func numFieldsOf(kind string) func(v any) (any, error) {
	return func(v any) (any, error) { return numFieldsBy(kind, v, numDirect) }
}

// numFieldsAsk is numFieldsOf with the library's accessors asked through the Asker.
func numFieldsAsk(kind string) func(v any, ask *Asker) (any, error) {
	return func(v any, ask *Asker) (any, error) { return numFieldsBy(kind, v, numAsked(ask)) }
}

func numFieldsBy(kind string, v any, call numCaller) (any, error) {
	{
		switch x := v.(type) {
		case number.Form:
			return numFormFields(x, call)
		case *big.Rat:
			return map[string]any{"numerator": x.Num().String(), "denominator": x.Denom().String()}, nil
		case [2]*big.Int:
			return map[string]any{"numerator": x[0].String(), "denominator": x[1].String()}, nil
		case [2]number.Decimal:
			return map[string]any{"real": numDecimalFields(x[0], call), "imaginary": numDecimalFields(x[1], call)}, nil
		case int64:
			return strconv.FormatInt(x, 10), nil
		case uint64:
			return strconv.FormatUint(x, 10), nil
		case *big.Int:
			return x.String(), nil
		case number.Decimal:
			return numDecimalFields(x, call), nil
		case float32:
			return numBits32(x), nil
		case float64:
			if strings.HasSuffix(kind, "32") {
				single := float32(x)
				if float64(single) != x && !math.IsNaN(x) {
					return nil, fmt.Errorf("a float64 %v that is no binary32", x)
				}
				return numBits32(single), nil
			}
			return numBits64(x), nil
		}
		return nil, fmt.Errorf("a %T, no value of %s", v, kind)
	}
}

// numValueOf is the port's value of a case's value.
func numValueOf(kind string) func(fields any) (any, error) {
	return func(fields any) (any, error) {
		switch kind {
		case "int64":
			return strconv.ParseInt(fmt.Sprint(fields), 10, 64)
		case "uint64":
			return strconv.ParseUint(fmt.Sprint(fields), 10, 64)
		case "integer":
			n, ok := new(big.Int).SetString(fmt.Sprint(fields), 10)
			if !ok {
				return nil, errors.New("no integer")
			}
			return n, nil
		case "binary64", "binary64-text", "hex-float":
			b, err := strconv.ParseUint(fmt.Sprint(fields), 16, 64)
			return math.Float64frombits(b), err
		case "binary32", "hex-float32":
			b, err := strconv.ParseUint(fmt.Sprint(fields), 16, 32)
			return math.Float32frombits(uint32(b)), err
		case "decimal", "decimal-text":
			d, ok := numDecimalValue(fields)
			if !ok {
				return nil, errors.New("an exponent past an int32, which a Decimal's public exponent is")
			}
			return d, nil
		case "rational":
			m, _ := fields.(map[string]any)
			n, ok1 := new(big.Int).SetString(fmt.Sprint(m["numerator"]), 10)
			d, ok2 := new(big.Int).SetString(fmt.Sprint(m["denominator"]), 10)
			if !ok1 || !ok2 {
				return nil, errors.New("no terms")
			}
			return [2]*big.Int{n, d}, nil
		case "complex":
			m, _ := fields.(map[string]any)
			r, ok1 := numDecimalValue(m["real"])
			i, ok2 := numDecimalValue(m["imaginary"])
			if !ok1 || !ok2 {
				return nil, errors.New("a part of an exponent past an int32")
			}
			return [2]number.Decimal{r, i}, nil
		}
		return nil, fmt.Errorf("%s has no value", kind)
	}
}

// numPartOf is a part of a complex form as decimal reads it: its sign applied, a zero of no power
// of ten above 0 and none below -6176, and 0 and 0 where it is not written.
func numPartOf(sign, magnitude any) (map[string]any, bool) {
	s, _ := sign.(string)
	text, written := magnitude.(string)
	if !written {
		return map[string]any{"unscaled": "0", "exponent": "0"}, true
	}
	if s == "+" {
		s = ""
	}
	unscaled, exponent, ok := numExact(s + text)
	if !ok {
		return nil, false
	}
	if unscaled.Sign() == 0 {
		if exponent.Sign() > 0 {
			exponent.SetInt64(0)
		}
		if exponent.Cmp(big.NewInt(-6176)) < 0 {
			exponent.SetInt64(-6176)
		}
	}
	return map[string]any{"unscaled": unscaled.String(), "exponent": exponent.String()}, true
}

// numPartsOf is the value a complex form reads to, as a case states a value.
func numPartsOf(accepted any, _ string) any {
	m, _ := accepted.(map[string]any)
	r, ok1 := numPartOf(m["real_sign"], m["real"])
	i, ok2 := numPartOf(m["imaginary_sign"], m["imaginary"])
	if !ok1 || !ok2 {
		return "no parts"
	}
	return map[string]any{"real": r, "imaginary": i}
}

// numTermsOf is the terms a rational form writes, its sign on the numerator and its separators
// left out; numReducedOf, the same in their lowest.
func numTermsOf(accepted any, _ string) any {
	n, d, ok := numTerms(accepted)
	if !ok {
		return "no terms"
	}
	return map[string]any{"numerator": n.String(), "denominator": d.String()}
}

func numReducedOf(accepted any, _ string) any {
	n, d, ok := numTerms(accepted)
	if !ok || d.Sign() == 0 {
		return "no terms"
	}
	r := new(big.Rat).SetFrac(n, d)
	return map[string]any{"numerator": r.Num().String(), "denominator": r.Denom().String()}
}

func numTerms(accepted any) (*big.Int, *big.Int, bool) {
	m, _ := accepted.(map[string]any)
	clean := func(k string) string { s, _ := m[k].(string); return strings.ReplaceAll(s, "_", "") }
	n, ok1 := new(big.Int).SetString(clean("numerator"), 10)
	d, ok2 := new(big.Int).SetString(clean("denominator"), 10)
	if !ok1 || !ok2 {
		return nil, nil, false
	}
	if m["sign"] == "-" {
		n.Neg(n)
	}
	return n, d, true
}

// ── the reads ───────────────────────────────────────────────────────────────────────────────

func numThroughString(v any, _ *Calls) (any, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	return nil, fmt.Errorf("ParseString answered a %T", v)
}

func numAsGiven(_ any, text string) any { return text }

func numEnd(v any, _ *Calls) (any, error) {
	n, ok := v.(int)
	if !ok {
		return nil, fmt.Errorf("Scan answered a %T", v)
	}
	return map[string]any{"end": int64(n)}, nil
}

// numAnswered marks a value function's answer, which a read through it answers.
type numAnswered struct{}

func numTermsFunction(calls *Calls) []any {
	return []any{func(n, d *big.Int) any {
		calls.Of = append(calls.Of, []any{new(big.Int).Set(n), new(big.Int).Set(d)})
		return numAnswered{}
	}}
}

func numThroughTerms(v any, calls *Calls) (any, error) {
	if _, ok := v.(numAnswered); !ok || len(calls.Of) != 1 {
		return nil, fmt.Errorf("the value function was called %d times", len(calls.Of))
	}
	return numFieldsOf("rational")([2]*big.Int{calls.Of[0][0].(*big.Int), calls.Of[0][1].(*big.Int)})
}

// numPartsFunction is the value function of a complex read, which answers the parts it is handed:
// the read through it is the value read of the format, which has no read of a value of its own.
func numPartsFunction(_ *Calls) []any {
	return []any{func(r, i number.Decimal) any { return [2]number.Decimal{r, i} }}
}

// numAs32 is a read of a float64 under a binary32 format, as a case states a binary32.
func numAs32(v any, _ *Calls) (any, error) { return numFieldsOf("binary32")(v) }

func numStandardReads(value string, expected func(any, string) any) []Read {
	return []Read{
		{Name: "Parse" + value, Kind: Raising, Expected: expected},
		{Name: "TryParse" + value, Kind: Quiet, Expected: expected},
	}
}

func numTextReads() []Read {
	return []Read{
		{Name: "Valid", Kind: Whether},
		{Name: "ParseString", Kind: Raising, Answer: numThroughString, Expected: numAsGiven},
		{Name: "TryParseString", Kind: Quiet, Answer: numThroughString, Expected: numAsGiven},
	}
}

func numReadsOf(kind string) []Read {
	switch kind {
	case "number":
		return []Read{{Name: "Parse", Forms: []Form{FormString}, Kind: Raising},
			{Name: "Valid", Forms: []Form{FormString}, Kind: Whether}}
	case "scan":
		return []Read{{Name: "Scan", Forms: []Form{FormString, FormBytes}, BytesAlone: true, Kind: Raising, Answer: numEnd}}
	case "rational":
		return slices.Concat(numStandardReads("", numReducedOf), numTextReads(), []Read{
			{Name: "ParseRationalValue", Func: [3]any{number.ParseRationalValue[any], number.ParseRationalValueRange[any], number.ParseRationalValueBytes[any]},
				Kind: Raising, Extra: numTermsFunction, Answer: numThroughTerms, Expected: numTermsOf},
			{Name: "TryParseRationalValue", Func: [3]any{number.TryParseRationalValue[any], number.TryParseRationalValueRange[any], number.TryParseRationalValueBytes[any]},
				Kind: Quiet, Extra: numTermsFunction, Answer: numThroughTerms, Expected: numTermsOf},
		})
	case "complex":
		return slices.Concat([]Read{
			{Name: "ParseComplexValue", Func: [3]any{number.ParseComplexValue[any], number.ParseComplexValueRange[any], number.ParseComplexValueBytes[any]},
				Kind: Raising, Extra: numPartsFunction, Expected: numPartsOf},
			{Name: "TryParseComplexValue", Func: [3]any{number.TryParseComplexValue[any], number.TryParseComplexValueRange[any], number.TryParseComplexValueBytes[any]},
				Kind: Quiet, Extra: numPartsFunction, Expected: numPartsOf},
		}, numTextReads())
	case "int64":
		return numStandardReads("Int64", nil)
	case "uint64":
		return numStandardReads("Uint64", nil)
	case "integer", "binary64", "decimal":
		return slices.Concat(numStandardReads("", nil), numTextReads())
	case "binary32":
		return slices.Concat(numStandardReads("Float32", nil), []Read{
			{Name: "Parse", Kind: Raising, Answer: numAs32},
			{Name: "TryParse", Kind: Quiet, Answer: numAs32},
		}, numTextReads())
	case "hex-float":
		return numHexReads(nil)
	case "hex-float32":
		return slices.Concat([]Read{
			{Name: "ParseHexFloat32", Func: [3]any{number.ParseHexFloat32, number.ParseHexFloat32Range, number.ParseHexFloat32Bytes}, Kind: Raising},
			{Name: "TryParseHexFloat32", Func: [3]any{number.TryParseHexFloat32, number.TryParseHexFloat32Range, number.TryParseHexFloat32Bytes}, Kind: Quiet},
		}, numHexReads(numAs32))
	}
	return nil
}

func numHexReads(answer func(any, *Calls) (any, error)) []Read {
	return []Read{
		{Name: "ParseHexFloat", Func: [3]any{number.ParseHexFloat, number.ParseHexFloatRange, number.ParseHexFloatBytes}, Kind: Raising, Answer: answer},
		{Name: "TryParseHexFloat", Func: [3]any{number.TryParseHexFloat, number.TryParseHexFloatRange, number.TryParseHexFloatBytes}, Kind: Quiet, Answer: answer},
		{Name: "ValidHexFloat", Func: [3]any{number.ValidHexFloat, number.ValidHexFloatRange, number.ValidHexFloatBytes}, Kind: Whether},
	}
}

// ── the writes ──────────────────────────────────────────────────────────────────────────────

func numHeld(_ any, v any) ([]any, bool) { return []any{v}, v != nil }

// numLowest is the *big.Rat of terms in their lowest, which a write of a *big.Rat writes; false of
// terms that are not, which only a write of the terms keeps.
func numLowest(_ any, v any) ([]any, bool) {
	t, ok := v.([2]*big.Int)
	if !ok || t[1].Sign() <= 0 {
		return nil, false
	}
	r := new(big.Rat).SetFrac(t[0], t[1])
	if r.Num().Cmp(t[0]) != 0 || r.Denom().Cmp(t[1]) != 0 {
		return nil, false
	}
	return []any{r}, true
}

func numWritesOf(kind string) []Write {
	switch kind {
	case "rational":
		return []Write{{"AppendTerms", func(_, v any) ([]any, bool) {
			t, ok := v.([2]*big.Int)
			return []any{t[0], t[1]}, ok
		}, "WritableTerms", nil}, {"Append", numLowest, "Writable", nil}}
	case "complex":
		return []Write{{"AppendParts", func(_, v any) ([]any, bool) {
			p, ok := v.([2]number.Decimal)
			return []any{p[0], p[1]}, ok
		}, "WritableParts", nil}}
	case "int64":
		return []Write{{"AppendInt64", numHeld, "WritableInt64", nil}}
	case "uint64":
		return []Write{{"AppendUint64", numHeld, "WritableUint64", nil}}
	case "integer", "binary64", "decimal", "decimal-text":
		return []Write{{"Append", numHeld, "Writable", nil}}
	case "binary32":
		return []Write{{"AppendFloat32", numHeld, "WritableFloat32", nil}, {"Append", func(_, v any) ([]any, bool) {
			f, ok := v.(float32)
			if !ok || f != f {
				return nil, false
			}
			return []any{float64(f)}, true
		}, "Writable", nil}}
	case "binary64-text":
		return []Write{{Name: "FormatFloat64", Args: numHeld, Func: number.FormatFloat64}}
	}
	return nil
}

// numSpellingOf is the text a write would write, as the library spells it with no option on the
// value but refuse_exponent, which changes its spelling, and the special values let in.
func numSpellingOf(kind string) func(c *Case, fields any) (string, bool) {
	return func(c *Case, fields any) (string, bool) {
		held, err := numValueOf(kind)(fields)
		if err != nil {
			return "", false
		}
		noExponent := c.Options["refuse_exponent"] == true
		var out []byte
		switch kind {
		case "int64", "uint64", "integer":
			f := must(number.NewIntegerFormat(number.IntegerOptions{MaxLength: ptr(int64(1024))}))
			switch v := held.(type) {
			case int64:
				out, err = f.AppendInt64(nil, v)
			case uint64:
				out, err = f.AppendUint64(nil, v)
			case *big.Int:
				out, err = f.Append(nil, v)
			}
		case "binary64", "binary32":
			f := must(number.NewFloatFormat(number.FloatOptions{MaxLength: ptr(int64(1024)), AllowSpecialValues: true,
				RefuseExponent: noExponent, Width: numWidth(kind)}))
			if v, ok := held.(float32); ok {
				out, err = f.AppendFloat32(nil, v)
			} else {
				out, err = f.Append(nil, held.(float64))
			}
		case "decimal":
			f := must(number.NewDecimalFormat(number.DecimalOptions{MaxLength: ptr(int64(1024)), RefuseExponent: noExponent}))
			out, err = f.Append(nil, held.(number.Decimal))
		case "rational":
			t := held.([2]*big.Int)
			f := must(number.NewRationalFormat(number.RationalOptions{MaxLength: ptr(int64(1024))}))
			out, err = f.AppendTerms(nil, t[0], t[1])
		case "complex":
			p := held.([2]number.Decimal)
			f := must(number.NewComplexFormat(number.ComplexOptions{MaxLength: ptr(int64(1024)), RefuseExponent: noExponent}))
			out, err = f.AppendParts(nil, p[0], p[1])
		default:
			return "", false
		}
		return string(out), err == nil
	}
}

// numDigitRun is the run of digits a bound on digits holds in a text written: of an integer, its
// digits; of a decimal, those before its point or its exponent and those after its point; none of
// a special value.
func numDigitRun(option, text string, options map[string]any) (int64, bool) {
	t := strings.ReplaceAll(strings.ToLower(strings.TrimLeft(text, "+-")), "_", "")
	if t == "" || strings.HasPrefix(t, ".nan") || strings.HasPrefix(t, ".inf") || strings.HasPrefix(t, "0x") ||
		strings.HasPrefix(t, "0o") || strings.HasPrefix(t, "0b") {
		return 0, false
	}
	mantissa, _, hasExponent := strings.Cut(t, "e")
	whole, fraction, hasPoint := strings.Cut(mantissa, ".")
	decimal := hasExponent || hasPoint
	_, decimalBound := options["max_decimal_integer_digits"]
	switch option {
	case "max_integer_digits":
		if !decimal || !decimalBound {
			return int64(len(whole)), true
		}
	case "max_decimal_integer_digits":
		if decimal {
			return int64(len(whole)), true
		}
	case "max_fraction_digits":
		if hasPoint {
			return int64(len(fraction)), true
		}
	}
	return 0, false
}

// ── the refusals ────────────────────────────────────────────────────────────────────────────

func numHanded(method string, h map[string]any) PortRefusal {
	p := PortRefusal{Index: -1, Count: -1}
	at := func(k string) int { n, _ := h[k].(int); return n }
	switch method {
	case "Syntax":
		p.Kind, p.Name, p.Index = KindSyntax, fmt.Sprint(h["reason"]), at("index")
	case "Length":
		count, _ := h["count"].(int64)
		p.Kind, p.Name, p.Count, p.Bound = KindConstraint, fmt.Sprint(h["constraint"]), count, h["bound"]
	case "Size":
		p.Kind, p.Name = KindConstraint, string(number.ConstraintSize)
		p.Bound = map[string]any{"bits": h["bits"], "signed": h["signed"]}
	case "Constraint":
		p.Kind, p.Name = KindConstraint, fmt.Sprint(h["constraint"])
	case "Limit":
		p.Kind, p.Name, p.Index, p.Bound = KindLimit, fmt.Sprint(h["limit"]), at("index"), h["bound"]
	case "Unwritable":
		p.Kind, p.Name = KindUnwritable, fmt.Sprint(h["reason"])
	default:
		p.Kind, p.Name = "no refusal of the library", method
	}
	return p
}

func numRefusal(err error) (PortRefusal, bool) {
	switch e := err.(type) {
	case *number.SyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *number.ConstraintError:
		p := PortRefusal{Kind: KindConstraint, Name: string(e.Constraint), Index: -1, Count: e.Count}
		if e.Constraint == number.ConstraintSize {
			p.Bound = map[string]any{"bits": e.Bound, "signed": e.Signed}
		} else if e.Bound != -1 {
			p.Bound = e.Bound
		}
		return p, true
	case *number.LimitError:
		return PortRefusal{Kind: KindLimit, Name: string(e.Limit), Index: e.Index, Count: -1, Bound: e.Bound}, true
	case *number.TextError:
		return PortRefusal{Kind: KindUnwritable, Name: string(e.Reason), Index: -1, Count: -1}, true
	}
	return PortRefusal{}, false
}

var numRefusalTypes = map[Kind]reflect.Type{
	KindSyntax:     reflect.TypeFor[*number.SyntaxError](),
	KindConstraint: reflect.TypeFor[*number.ConstraintError](),
	KindLimit:      reflect.TypeFor[*number.LimitError](),
	KindUnwritable: reflect.TypeFor[*number.TextError](),
}

// numFigure is the port's value of an option's figure as a refusal holds it: of a size, its bits.
func numFigure(option string, c *Case) (any, bool) {
	if option != "size" {
		return nil, false
	}
	m, ok := c.Options["size"].(map[string]any)
	if !ok {
		return nil, false
	}
	bits, ok := m["bits"].(int64)
	signed, _ := m["signed"].(bool)
	return map[string]any{"bits": bits, "signed": signed}, ok
}

// numLimitBounds is the figure of a limit as the library's refusal holds it: of RANGE, the end of
// the type's range by the value's sign, the greatest uint64 as its raw bits; of exponent, the end
// the value's leading digit is past.
func numLimitBounds(format, limit string, c *Case) []int64 {
	text := string(c.Input)
	if c.HasOctets {
		text = string(c.Octets)
	}
	negative := strings.HasPrefix(text, "-")
	switch {
	case limit == "RANGE" && format == "int64" && negative:
		return []int64{math.MinInt64}
	case limit == "RANGE" && format == "int64":
		return []int64{math.MaxInt64}
	case limit == "RANGE" && negative:
		return []int64{0}
	case limit == "RANGE":
		return []int64{-1}
	case limit == "exponent":
		var unscaled, exponent *big.Int
		if c.HasValue {
			m, _ := c.Value.(map[string]any)
			unscaled, _ = new(big.Int).SetString(fmt.Sprint(m["unscaled"]), 10)
			exponent, _ = new(big.Int).SetString(fmt.Sprint(m["exponent"]), 10)
		} else {
			var ok bool
			if unscaled, exponent, ok = numExact(text); !ok {
				return nil
			}
		}
		if unscaled == nil || exponent == nil {
			return nil
		}
		leading := new(big.Int).Add(exponent, big.NewInt(int64(len(new(big.Int).Abs(unscaled).String())-1)))
		if leading.Sign() < 0 {
			return []int64{-6176}
		}
		return []int64{6144}
	}
	return nil
}

// ── the formats ─────────────────────────────────────────────────────────────────────────────

var numFactories = map[string]any{
	"number": number.NewGrammar, "scan": number.NewGrammar, "rational": number.NewRationalFormat,
	"complex": number.NewComplexFormat, "int64": number.NewIntegerFormat, "uint64": number.NewIntegerFormat,
	"integer": number.NewIntegerFormat, "binary64": number.NewFloatFormat, "binary32": number.NewFloatFormat,
	"hex-float": number.NewFloatFormat, "hex-float32": number.NewFloatFormat, "decimal": number.NewDecimalFormat,
	"decimal-text": number.NewDecimalWriter,
}

// numStandards is the standard format of each, where the format of no option is one: no binary32
// read has one, since the standard float is of the width binary64.
var numStandards = map[string][2]any{
	"rational": {"StandardRational", number.StandardRational}, "complex": {"StandardComplex", number.StandardComplex},
	"int64": {"StandardInteger", number.StandardInteger}, "uint64": {"StandardInteger", number.StandardInteger},
	"integer": {"StandardInteger", number.StandardInteger}, "binary64": {"StandardFloat", number.StandardFloat},
	"hex-float": {"StandardFloat", number.StandardFloat}, "decimal": {"StandardDecimal", number.StandardDecimal},
}

func numRefusalInterfaces(kind string) [2]reflect.Type {
	switch kind {
	case "rational":
		return [2]reflect.Type{reflect.TypeFor[number.RationalReadRefusal](), reflect.TypeFor[number.RationalWriteRefusal]()}
	case "complex":
		return [2]reflect.Type{reflect.TypeFor[number.ComplexReadRefusal](), reflect.TypeFor[number.ComplexWriteRefusal]()}
	case "int64", "uint64", "integer":
		return [2]reflect.Type{reflect.TypeFor[number.IntegerReadRefusal](), reflect.TypeFor[number.IntegerWriteRefusal]()}
	case "binary64", "binary32", "hex-float", "hex-float32":
		return [2]reflect.Type{reflect.TypeFor[number.FloatReadRefusal](), reflect.TypeFor[number.FloatWriteRefusal]()}
	case "decimal":
		return [2]reflect.Type{reflect.TypeFor[number.DecimalReadRefusal](), reflect.TypeFor[number.DecimalWriteRefusal]()}
	}
	return [2]reflect.Type{}
}

func numCallersOf(kind string) func(read, write *Caller) (any, any) {
	switch kind {
	case "rational":
		return func(r, w *Caller) (any, any) { return numRationalRead{r}, numRationalWrite{w} }
	case "complex":
		return func(r, w *Caller) (any, any) { return numComplexRead{r}, numComplexWrite{w} }
	case "int64", "uint64", "integer":
		return func(r, w *Caller) (any, any) { return numIntegerRead{r}, numIntegerWrite{w} }
	case "binary64", "binary32", "hex-float", "hex-float32":
		return func(r, w *Caller) (any, any) { return numFloatRead{r}, numFloatWrite{w} }
	case "decimal":
		return func(r, w *Caller) (any, any) { return numDecimalRead{r}, numDecimalWrite{w} }
	}
	return nil
}

// numAccessors is the methods of a format that answer an option it was made with, which a case
// asks through the format its options make.
var numAccessors = []string{"AllowPlusSign", "AllowLeadingPoint", "AllowSeparators", "AllowRadixPrefixes",
	"AllowSpecialValues", "AllowLeadingZeros", "RefuseExponent", "AllowIntegralDecimals", "RefuseOverflow",
	"MinLength", "MaxLength", "MaxIntegerDigits", "MaxDecimalIntegerDigits", "MaxFractionDigits", "Width", "Size",
	"Min", "ExclusiveMin", "Max", "ExclusiveMax", "MultipleOf", "MinFractionDigits", "Rounding"}

// numUnasked is the methods of a format no question of the kind asks: each accessor of an option,
// and each read or write of another kind of the same type, asked of that kind's cases.
func numUnasked(kind string) map[string]string {
	out := map[string]string{}
	t := reflect.TypeOf(numFactories[kind]).Out(0)
	used := map[string]bool{}
	for _, r := range numReadsOf(kind) {
		if !r.function() {
			for form := range formSuffixes {
				if r.hasForm(Form(form)) {
					used[r.Name+formSuffixes[form]] = true
				}
			}
		}
	}
	for _, w := range numWritesOf(kind) {
		used[w.Name], used[w.Check] = true, true
	}
	if numWriteText[kind] {
		used["AppendString"], used["WritableString"] = true, true
	}
	for i := range t.NumMethod() {
		name := t.Method(i).Name
		if used[name] {
			continue
		}
		if slices.Contains(numAccessors, name) {
			out[name] = "an accessor of an option, which the format the case's options make holds"
			continue
		}
		if _, member := numTypeMembers()[t][name]; member {
			continue
		}
		if _, ok := out[name]; !ok && (name == "ParseRational" || name == "ParseComplex") {
			out[name] = "the form of a rational or a complex number, asked of the cases of rational and complex through More"
		}
	}
	return out
}

// numMembers is the methods a kind asks of its format.
// numTypeMembers is, of each type of format that serves several of the hub's formats, each method
// a format of it asks, by the formats that ask it.
func numTypeMembers() map[reflect.Type]map[string][]string {
	out := map[reflect.Type]map[string][]string{}
	served := map[reflect.Type]int{}
	for _, kind := range sortedKeys(numListings) {
		if numFactories[kind] == nil {
			continue
		}
		t := reflect.TypeOf(numFactories[kind]).Out(0)
		served[t]++
		if out[t] == nil {
			out[t] = map[string][]string{}
		}
		for _, m := range numMembers(kind) {
			if !slices.Contains(out[t][m], kind) {
				out[t][m] = append(out[t][m], kind)
			}
		}
	}
	for t, n := range served {
		if n < 2 {
			delete(out, t)
		}
	}
	return out
}

func numMembers(kind string) []string {
	var out []string
	for _, r := range numReadsOf(kind) {
		if !r.function() {
			for form := range formSuffixes {
				if r.hasForm(Form(form)) {
					out = append(out, r.Name+formSuffixes[form])
				}
			}
		}
	}
	for _, w := range numWritesOf(kind) {
		out = append(out, w.Name, w.Check)
	}
	if numWriteText[kind] {
		out = append(out, "AppendString", "WritableString")
	}
	return out
}

// numWriteText is the kinds whose format's write of a text, as given, is held to the case's read:
// the read of int64 and uint64 is of a narrower value than the format's own.
var numWriteText = map[string]bool{"rational": true, "complex": true, "integer": true, "binary64": true,
	"binary32": true, "decimal": true}

// numGrammarOf is the grammar of a rational or a complex format's options, which the format's
// reads of a form are asked of.
func numGrammarOf(f any) any {
	a := f.(interface {
		AllowPlusSign() bool
		AllowLeadingPoint() bool
		AllowSeparators() bool
		AllowRadixPrefixes() bool
		AllowSpecialValues() bool
		AllowLeadingZeros() bool
		RefuseExponent() bool
		MinLength() int64
		MaxLength() int64
		MaxIntegerDigits() (int64, bool)
		MaxDecimalIntegerDigits() (int64, bool)
		MaxFractionDigits() (int64, bool)
	})
	o := number.GrammarOptions{AllowPlusSign: a.AllowPlusSign(), AllowLeadingPoint: a.AllowLeadingPoint(),
		AllowSeparators: a.AllowSeparators(), AllowRadixPrefixes: a.AllowRadixPrefixes(),
		AllowSpecialValues: a.AllowSpecialValues(), AllowLeadingZeros: a.AllowLeadingZeros(),
		RefuseExponent: a.RefuseExponent(), MinLength: int(a.MinLength()), MaxLength: int(a.MaxLength())}
	if n, ok := a.MaxIntegerDigits(); ok {
		o.MaxIntegerDigits = int(n)
	}
	if n, ok := a.MaxDecimalIntegerDigits(); ok {
		o.MaxDecimalIntegerDigits = int(n)
	}
	if n, ok := a.MaxFractionDigits(); ok {
		o.MaxFractionDigits = int(n)
	}
	g, err := number.NewGrammar(o)
	if err != nil {
		panic(fmt.Sprintf("the grammar of the format's options: %v", err))
	}
	return g
}

func numRationalForm(f number.RationalForm) map[string]any {
	m := map[string]any{"numerator": f.Numerator(), "denominator": f.Denominator()}
	if s := f.Sign(); s != "" {
		m["sign"] = s
	}
	return m
}

func numComplexForm(f number.ComplexForm) map[string]any {
	m := map[string]any{}
	for k, v := range map[string]string{"real": f.Real(), "real_sign": f.RealSign(),
		"imaginary": f.Imaginary(), "imaginary_sign": f.ImaginarySign()} {
		if v != "" {
			m[k] = v
		}
	}
	return m
}

// numNoCaller is why the grammar's reads take no caller's refusal.
const numNoCaller = "a Grammar has the options of a text alone, and refuses by the library's own refusal"

// numGrammarRead is the grammar's read of the form of a rational or a complex number, of the
// grammar the case's format is made of.
func numGrammarRead(kind string) Read {
	if kind == "rational" {
		return Read{Name: "ParseRational", Func: [3]any{number.Grammar.ParseRational}, Receiver: numGrammarOf,
			NoCaller: numNoCaller,
			Answer:   func(v any, _ *Calls) (any, error) { return numRationalForm(v.(number.RationalForm)), nil }}
	}
	return Read{Name: "ParseComplex", Func: [3]any{number.Grammar.ParseComplex}, Receiver: numGrammarOf,
		NoCaller: numNoCaller,
		Answer:   func(v any, _ *Calls) (any, error) { return numComplexForm(v.(number.ComplexForm)), nil }}
}

// numFormOf is the form a case's text reads to under its options, read directly, or nil where
// the case is no accepted text.
func numFormOf(kind string, c *Case) any {
	text, has := textOfCase(c)
	if !has || c.HasValue || c.Refused != nil || c.OptionsRefused() {
		return nil
	}
	o, err := numOptionsOf(c.Options)
	if err != nil {
		return nil
	}
	g, err := number.NewGrammar(numGrammarOptions(o))
	if err != nil {
		return nil
	}
	var f any
	switch kind {
	case "rational":
		f, err = g.ParseRational(text)
	case "complex":
		f, err = g.ParseComplex(text)
	default:
		f, err = g.Parse(text)
	}
	if err != nil {
		return nil
	}
	return f
}

var (
	numFormAccessors = []string{"Form.Kind", "Form.Sign", "Form.Digits", "Form.Fraction", "Form.Exponent",
		"Form.ExponentSign", "Form.Radix", "Form.String", "Form.Int64", "Form.BigInt", "Form.Float64",
		"Form.Decimal"}
	numDecimalMethods = []string{"Decimal.Unscaled", "Decimal.Exponent", "Decimal.Sign", "Decimal.String",
		"Decimal.MarshalText", "Decimal.MarshalJSON", "Decimal.UnmarshalText", "Decimal.UnmarshalJSON",
		"Decimal.Cmp"}
)

// numValueAsked is the methods of the value a read answers that a case asks through the Asker.
func numValueAsked(kind string) func(c *Case) []string {
	return func(c *Case) []string {
		f := numFormOf(kind, c)
		switch f := f.(type) {
		case number.RationalForm:
			return []string{"RationalForm.Numerator", "RationalForm.Denominator", "RationalForm.Sign",
				"RationalForm.String", "RationalForm.Rat"}
		case number.ComplexForm:
			return []string{"ComplexForm.Real", "ComplexForm.RealSign", "ComplexForm.Imaginary",
				"ComplexForm.ImaginarySign", "ComplexForm.String"}
		case number.Form:
			out := slices.Clone(numFormAccessors)
			if f.Kind() == number.KindInteger || f.Kind() == number.KindBasedInteger || f.Kind() == number.KindFloat {
				if _, err := f.Decimal(); err == nil {
					out = append(out, numDecimalMethods...)
				}
			}
			return out
		}
		return nil
	}
}

// numValueMore asks the methods of the value a read answers, through the Asker, and holds each
// to the case: a form's parts to its accepted, its values to the exact value the case states,
// a decimal's text to its read back.
func numValueMore(kind string) func(c *Case, ask *Asker) []string {
	return func(c *Case, ask *Asker) []string {
		form := numFormOf(kind, c)
		if form == nil {
			return nil
		}
		text, _ := textOfCase(c)
		var faults []string
		fault := func(format string, args ...any) { faults = append(faults, fmt.Sprintf(format, args...)) }
		call := func(fn any, args ...any) []any {
			got, err := ask.Call(fn, args...)
			if err != nil {
				fault("%s: %v", qualifiedName(fn), err)
				return nil
			}
			return got
		}
		str := func(fn any, f any) string {
			got := call(fn, f)
			if got == nil {
				return ""
			}
			return got[0].(string)
		}
		switch f := form.(type) {
		case number.RationalForm:
			m := map[string]any{"numerator": str(number.RationalForm.Numerator, f),
				"denominator": str(number.RationalForm.Denominator, f)}
			if s := str(number.RationalForm.Sign, f); s != "" {
				m["sign"] = s
			}
			if !sameJSON(m, c.Accepted) {
				fault("RationalForm's parts are %s, expected %s", shown(m), shown(c.Accepted))
			}
			if s := str(number.RationalForm.String, f); s != text {
				fault("RationalForm.String is %q, expected the text read", s)
			}
			if got := call(number.RationalForm.Rat, f); got != nil {
				r := got[0].(*big.Rat)
				var want *big.Rat
				var err error = errors.New("the case's options make no rational format")
				if opts, e := numOptionsFor("rational")(c.Options, nil); e == nil {
					if rf, e := number.NewRationalFormat(opts.(number.RationalOptions)); e == nil {
						want, err = rf.Parse(text)
					}
				}
				if err != nil {
					fault("RationalForm.Rat: no value to hold it to: %v", err)
				} else if r.Cmp(want) != 0 {
					fault("RationalForm.Rat is %v, expected %v", r, want)
				}
			}
		case number.ComplexForm:
			m := map[string]any{}
			for k, fn := range map[string]any{"real": number.ComplexForm.Real, "real_sign": number.ComplexForm.RealSign,
				"imaginary": number.ComplexForm.Imaginary, "imaginary_sign": number.ComplexForm.ImaginarySign} {
				if v := str(fn, f); v != "" {
					m[k] = v
				}
			}
			if !sameJSON(m, c.Accepted) {
				fault("ComplexForm's parts are %s, expected %s", shown(m), shown(c.Accepted))
			}
			if s := str(number.ComplexForm.String, f); s != text {
				fault("ComplexForm.String is %q, expected the text read", s)
			}
		case number.Form:
			faults = append(faults, numFormMore(f, c, text, call, str)...)
		}
		return faults
	}
}

func numFormMore(f number.Form, c *Case, text string, call func(fn any, args ...any) []any, str func(fn any, f any) string) []string {
	var faults []string
	fault := func(format string, args ...any) { faults = append(faults, fmt.Sprintf(format, args...)) }
	acc, _ := c.Accepted.(map[string]any)
	kindGot := call(number.Form.Kind, f)
	if kindGot == nil {
		return faults
	}
	kind := kindGot[0].(number.Kind)
	sign := str(number.Form.Sign, f)
	digits, fraction := str(number.Form.Digits, f), str(number.Form.Fraction, f)
	exponent, exponentSign := str(number.Form.Exponent, f), str(number.Form.ExponentSign, f)
	var radix int64
	if got := call(number.Form.Radix, f); got != nil {
		radix = int64(got[0].(int))
	}
	if s := str(number.Form.String, f); s != text {
		fault("Form.String is %q, expected the text read", s)
	}
	m := map[string]any{"kind": string(kind)}
	if sign != "" {
		m["sign"] = sign
	}
	put := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	// The exact value as the case states it, and the octet index of a DECIMAL refusal.
	var exact string
	decimalAt := -1
	switch kind {
	case number.KindInteger, number.KindBasedInteger:
		m["digits"] = digits
		if kind == number.KindBasedInteger {
			m["radix"] = radix
		}
		if v, ok := acc["value"].(string); ok {
			m["value"] = v
			exact = v
		}
	case number.KindFloat:
		put("integer", digits)
		put("fraction", fraction)
		put("exponent", exponent)
		put("exponent_sign", exponentSign)
		m["unscaled"], m["scale"] = acc["unscaled"], acc["scale"]
		if u, ok := acc["unscaled"].(string); ok {
			if s, ok := acc["scale"].(int64); ok {
				exact = fmt.Sprintf("%se%d", u, -s)
			}
		}
		if fraction != "" {
			decimalAt = strings.IndexByte(text, '.')
		} else {
			decimalAt = strings.IndexAny(text, "eE")
		}
	case number.KindNaN, number.KindInfinity:
		m["kind"], m["special"] = "special-value", string(kind)
	}
	if !sameJSON(m, c.Accepted) {
		fault("Form's parts are %s, expected %s", shown(m), shown(c.Accepted))
	}
	refusedAs := func(name string, err error, kind Kind, reason string, at int) {
		p, ok := numRefusal(err)
		switch {
		case !ok:
			fault("%s refused with a %T, expected %s %s", name, err, kind, reason)
		case p.Kind != kind || p.Name != reason || (at >= 0 && p.Index != at):
			fault("%s refused with %s %s at %d, expected %s %s at %d", name, p.Kind, p.Name, p.Index, kind, reason, at)
		}
	}
	errOf := func(v any) error { e, _ := v.(error); return e }
	// Int64 and BigInt read an integer as IntegerFormat does, and refuse a decimal as DECIMAL.
	if got := call(number.Form.Int64, f); got != nil {
		err := errOf(got[1])
		want, inRange := new(big.Int).SetString(exact, 10)
		switch {
		case kind == number.KindFloat:
			refusedAs("Form.Int64", err, KindSyntax, "DECIMAL", decimalAt)
		case kind == number.KindNaN || kind == number.KindInfinity:
			refusedAs("Form.Int64", err, KindSyntax, "SPECIAL_VALUE", 0)
		case inRange && want.IsInt64():
			if err != nil || got[0].(int64) != want.Int64() {
				fault("Form.Int64 is %v, %v, expected %s", got[0], err, exact)
			}
		default:
			refusedAs("Form.Int64", err, KindLimit, "RANGE", -1)
		}
	}
	if got := call(number.Form.BigInt, f); got != nil {
		err := errOf(got[1])
		switch kind {
		case number.KindFloat:
			refusedAs("Form.BigInt", err, KindSyntax, "DECIMAL", decimalAt)
		case number.KindNaN, number.KindInfinity:
			refusedAs("Form.BigInt", err, KindSyntax, "SPECIAL_VALUE", 0)
		default:
			if b, _ := got[0].(*big.Int); err != nil || b == nil || b.String() != exact {
				fault("Form.BigInt is %v, %v, expected %s", got[0], err, exact)
			}
		}
	}
	// Float64 is the nearest float64, an infinity past the greatest.
	if got := call(number.Form.Float64, f); got != nil {
		v, err := got[0].(float64), errOf(got[1])
		var want float64
		switch kind {
		case number.KindNaN:
			want = math.NaN()
		case number.KindInfinity:
			want = math.Inf(1)
			if sign == "-" {
				want = math.Inf(-1)
			}
		default:
			want, _ = strconv.ParseFloat(exact, 64)
			if want == 0 && sign == "-" {
				want = math.Copysign(0, -1)
			}
		}
		if err != nil || (math.IsNaN(want) != math.IsNaN(v)) || (!math.IsNaN(want) && math.Float64bits(v) != math.Float64bits(want)) {
			fault("Form.Float64 is %v, %v, expected %v", v, err, want)
		}
	}
	// Decimal is the exact value, as DecimalFormat reads it.
	got := call(number.Form.Decimal, f)
	if got == nil {
		return faults
	}
	err := errOf(got[1])
	if kind == number.KindNaN || kind == number.KindInfinity {
		refusedAs("Form.Decimal", err, KindSyntax, "SPECIAL_VALUE", 0)
		return faults
	}
	if err != nil {
		// A text whose leading digit is past decimal128's exponents is refused for the limit.
		refusedAs("Form.Decimal", err, KindLimit, "EXPONENT", -1)
		return faults
	}
	d := got[0].(number.Decimal)
	unscaled, scale := exact, int64(0)
	if kind == number.KindFloat {
		unscaled, _ = acc["unscaled"].(string)
		scale, _ = acc["scale"].(int64)
	}
	u := call(number.Decimal.Unscaled, d)
	e := call(number.Decimal.Exponent, d)
	if u != nil && e != nil {
		ub := u[0].(*big.Int)
		zero := ub.Sign() == 0 && unscaled == "0" || unscaled == "-0"
		if ub.String() != strings.TrimPrefix(unscaled, "-0") && !zero && ub.String() != unscaled {
			fault("Decimal.Unscaled is %v, expected %s", ub, unscaled)
		}
		// A zero of a power of ten above 0 is read at 0, and one past the clamp at the clamp.
		if int64(e[0].(int32)) != -scale && !(zero && (-scale < -6176 || -scale > 0)) {
			fault("Decimal.Exponent is %v, expected %d", e[0], -scale)
		}
		if s := call(number.Decimal.Sign, d); s != nil && s[0].(int) != ub.Sign() {
			fault("Decimal.Sign is %v, expected %d", s[0], ub.Sign())
		}
	}
	s := str(number.Decimal.String, d)
	if cmp := call(number.Decimal.Cmp, d, d); cmp != nil && cmp[0].(int) != 0 {
		fault("Decimal.Cmp of the decimal with itself is %v, expected 0", cmp[0])
	}
	for _, w := range []struct {
		marshal, unmarshal any
	}{{number.Decimal.MarshalText, (*number.Decimal).UnmarshalText}, {number.Decimal.MarshalJSON, (*number.Decimal).UnmarshalJSON}} {
		mt := call(w.marshal, d)
		if mt == nil {
			continue
		}
		if string(mt[0].([]byte)) != s || errOf(mt[1]) != nil {
			fault("%s wrote %q, expected Decimal.String's %q", qualifiedName(w.marshal), mt[0], s)
		}
		var back number.Decimal
		ut := call(w.unmarshal, &back, mt[0].([]byte))
		if ut == nil {
			continue
		}
		if err := errOf(ut[0]); err != nil {
			if utf8.RuneCountInString(s) <= 1024 {
				fault("%s refused %q: %v", qualifiedName(w.unmarshal), s, err)
			}
			continue
		}
		if back.Exponent() != d.Exponent() || back.Unscaled().Cmp(d.Unscaled()) != 0 {
			fault("%s read back another decimal, %v", qualifiedName(w.unmarshal), back)
		}
	}
	return faults
}

// numFirstTwo is the first two code points of a case's input, which a refusal holds nothing of.
func numFirstTwo(c *Case) []string { return []string{string(c.Input[:min(2, len(c.Input))])} }

func numFormatAdapter(kind string) *FormatAdapter {
	fa := &FormatAdapter{
		Listing:        numListings[kind],
		Factory:        numFactories[kind],
		Options:        numOptionsFor(kind),
		Reads:          numReadsOf(kind),
		Writes:         numWritesOf(kind),
		Refusals:       numRefusalInterfaces(kind),
		Callers:        numCallersOf(kind),
		Handed:         numHanded,
		RefusalTypes:   numRefusalTypes,
		OptionsRefusal: reflect.TypeOf(errors.New("")),
		Value:          numValueOf(kind),
		FieldsAsk:      numFieldsAsk(kind),
		Around:         [2]string{"\U0001F40D\xff", "\xfe\U0001F980"},
		AroundOctets:   [2][]byte{[]byte("\xc2\xa7\xff"), []byte("\xfe\xe2\x80\xa0")},
		Continues:      [2]string{"1", "0"},
		Spelling:       numSpellingOf(kind),
		Figure:         numFigure,
		HiddenParts:    numFirstTwo,
	}
	if s, ok := numStandards[kind]; ok {
		fa.StandardName, fa.Standard = s[0].(string), s[1]
	}
	if numWriteText[kind] {
		fa.WriteText = &WriteText{"AppendString", "WritableString"}
	}
	if fa.Factory != nil {
		fa.Unasked = numUnasked(kind)
	}
	switch kind {
	case "number", "scan", "decimal-text":
		fa.Value, fa.Spelling = nil, nil
		if kind == "decimal-text" {
			fa.Value = numValueOf(kind)
		}
		if kind == "number" {
			fa.More, fa.MoreRequired = numValueMore(kind), numValueAsked(kind)
		}
	case "rational":
		fa.ValueRead = "Parse"
		fa.Reads = append(fa.Reads, numGrammarRead(kind))
		fa.More, fa.MoreRequired = numValueMore(kind), numValueAsked(kind)
		fa.Declines = map[string]Decline{"Append": {Why: "terms not in their lowest, which a *big.Rat cannot hold as given; AppendTerms writes them",
			Of: func(_, held any) bool { _, lowest := numLowest(nil, held); return !lowest }}}
	case "complex":
		fa.ValueRead = "ParseComplexValue"
		fa.AcceptedValue = func(a any) (any, error) { return numValueOf("complex")(numPartsOf(a, "")) }
		fa.Reads = append(fa.Reads, numGrammarRead(kind))
		fa.More, fa.MoreRequired = numValueMore(kind), numValueAsked(kind)
	case "binary32":
		fa.ValueRead = "ParseFloat32"
		fa.Declines = map[string]Decline{"Append": {Why: "a NaN, whose payload the conversion to a float64 changes",
			Of: func(_, held any) bool { f, ok := held.(float32); return ok && f != f }}}
	case "binary64-text":
		fa.UnderNoOption = map[string]string{"FormatFloat64": "a function of the value alone, which writes every float64, the special values among them, of no format's options"}
	case "hex-float", "hex-float32":
		fa.Unwritten = func(*Case) string {
			return "the hub asks no write of a hexadecimal float (The formats), and the library has none"
		}
	}
	switch kind {
	case "int64", "uint64", "integer", "binary64", "binary32", "decimal":
		fa.DigitRun = numDigitRun
	}
	return fa
}

// The cases of a grammar's figure of 0, which the Go reads as one not set: the hub's
// docs/differences.md states it, and its README's Allowed differences holds such a port to the
// grammar made and no more.
var numZeroFigures = []string{
	"choice-digit-bounds.options.zero.1", "choice-digit-bounds.options.zero.2", "choice-digit-bounds.options.zero.3",
	"choice-digit-bounds.options.zero.4", "choice-digit-bounds.options.zero.5", "choice-digit-bounds.options.zero.6",
	"choice-length-limit.refused.1", "choice-length-limit.refused.19",
}

func numDifferences() map[string]Difference {
	out := map[string]Difference{}
	for _, id := range numZeroFigures {
		out[id] = Difference{Why: "a GrammarOptions figure of 0 is one not set, as the hub's Allowed differences allow a port " +
			"whose entry in docs/differences.md says so: the grammar is made, and no more", Gives: map[string]any{}}
	}
	return out
}

func numOptionsGiven(names ...string) func(*Case) bool {
	return func(c *Case) bool {
		return slices.ContainsFunc(names, func(n string) bool { _, ok := c.Options[n]; return ok })
	}
}

var numReadingFormats = []string{"number", "scan", "rational", "complex", "int64", "uint64", "integer", "binary64",
	"binary32", "hex-float", "hex-float32", "decimal"}

// numUntabled is each name of a listing that no table of the README states, with the section
// whose prose names it.
func numUntabled() map[string]string {
	out := map[string]string{}
	for _, n := range []string{"END", "NAN", "INFINITY"} {
		out["reason "+n] = "The formats"
	}
	for _, n := range append(slices.Clone(numSwitches), "allow_integral_decimals", "size") {
		out["option "+n] = "The options"
	}
	out["constraint size"] = "The options"
	out["option refuse_overflow"] = "The options"
	return out
}

// numUncased is the names of a listing no case of a format states.
func numUncased() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, kind := range []string{"decimal", "binary64", "binary32", "hex-float", "hex-float32"} {
		out[kind] = map[string]string{"size": "the format takes a size and reads as with none: the integer reads alone judge it (The size of an integer)"}
	}
	return out
}

func portAdapter() *Adapter {
	formats := map[string]*FormatAdapter{}
	for kind := range numListings {
		formats[kind] = numFormatAdapter(kind)
	}
	return &Adapter{
		Hub: "ltr8-number", Pin: hubPin, Root: "..", Fetched: ".references/hubs/ltr8-number",
		Script: "../scripts/fetch-references.sh", Source: "..",
		Formats:    formats,
		Counts:     numberCounts,
		Members:    numTypeMembers(),
		FieldsAsks: numFieldsAsks,
		SetAside: map[string]string{
			"NewDecimal":           "a maker of a value, which the adapter's Value asks of a case's fields; TestDecimalText",
			"NewDecimalFromBigInt": "a maker of a value of a *big.Int; TestDecimalText",
		},
		Refusal: numRefusal,
		Declared: map[string]string{
			capLone:               "a Go string is of bytes, and holds no lone surrogate; the port reads octets",
			"exponent_past_int32": "a Decimal's public exponent is an int32, so NewDecimal and NewDecimalFromBigInt cannot make the value",
		},
		Own: map[string]func(*Case) bool{
			"allow_leading_zeros": numOptionsGiven("allow_leading_zeros"),
			"refuse_exponent":     numOptionsGiven("refuse_exponent"),
			"digit_bounds": func(c *Case) bool {
				return slices.Contains(numReadingFormats, c.Format) && numOptionsGiven(numDigitOptions...)(c)
			},
			"decimal_writer": func(c *Case) bool { return c.Format == "decimal-text" },
			"exponent_past_int32": func(c *Case) bool {
				if c.Format != "decimal-text" || !c.HasValue {
					return false
				}
				_, ok := numDecimalValue(c.Value)
				return !ok
			},
			"size":   numOptionsGiven("size"),
			"uint64": func(c *Case) bool { return c.Format == "uint64" },
			"special_values_switch": func(c *Case) bool {
				return slices.Contains([]string{"rational", "complex", "hex-float", "hex-float32"}, c.Format) &&
					numOptionsGiven("allow_special_values")(c)
			},
			"rational_terms": func(c *Case) bool {
				if c.Format != "rational" || !c.HasValue {
					return false
				}
				held, err := numValueOf("rational")(c.Value)
				if err != nil {
					return false
				}
				_, lowest := numLowest(nil, held)
				return !lowest
			},
		},
		Differences: numDifferences(),
		LimitBounds: numLimitBounds,
		Untabled:    numUntabled(),
		Uncased:     numUncased(),
		Sections: map[string]Section{
			"Allowed differences": {Why: "the port's differences, a grammar's figure of 0 that is one not set, listed by id and judged both ways"},
			"The choices":         {Why: "the readings this hub chose, asked through the cases that state them"},
			"Disputed cases":      {Why: "no case is disputed, and the reader reads none"},
			"The tools":           {Why: "the hub's tools, of which the shared tests run the plants"},
		},
	}
}

// The figures at the pin: the cases judged, those each declaration skips, and each entry point's
// questions over them.
var numberCounts = Counts{
	Run:     30610,
	Skipped: map[string]int{"exponent_past_int32": 14, capLone: 7},
	Asked: map[string]int{
		"ValidRange(among characters past U+FFFF)":                   26439,
		"ValidHexFloatRange(among characters past U+FFFF)":           8360,
		"TryParseUint64Range(among characters past U+FFFF)":          1127,
		"TryParseStringRange(among characters past U+FFFF)":          26439,
		"TryParseRationalValueRange(among characters past U+FFFF)":   4243,
		"TryParseRange(among characters past U+FFFF)":                20705,
		"TryParseInt64Range(among characters past U+FFFF)":           4704,
		"TryParseHexFloatRange(among characters past U+FFFF)":        8360,
		"TryParseHexFloat32Range(among characters past U+FFFF)":      3984,
		"TryParseFloat32Range(among characters past U+FFFF)":         3477,
		"TryParseComplexValueRange(among characters past U+FFFF)":    5734,
		"RationalForm.String":                                        221,
		"RationalForm.Sign":                                          221,
		"RationalForm.Rat":                                           221,
		"RationalForm.Numerator":                                     221,
		"RationalForm.Denominator":                                   221,
		"ParseUint64Range(among characters past U+FFFF)":             1127,
		"ParseStringRange(among characters past U+FFFF)":             26439,
		"ParseRationalValueRange(among characters past U+FFFF)":      4243,
		"ParseRational(a string)":                                    4243,
		"ParseRange(among characters past U+FFFF)":                   20705,
		"ParseInt64Range(among characters past U+FFFF)":              4704,
		"ParseHexFloatRange(among characters past U+FFFF)":           8360,
		"ParseHexFloat32Range(among characters past U+FFFF)":         3984,
		"ParseFloat32Range(among characters past U+FFFF)":            3477,
		"ParseComplexValueRange(among characters past U+FFFF)":       5734,
		"ParseComplex(a string)":                                     5734,
		"Form.String":                                                2421,
		"Form.Sign":                                                  6068,
		"Form.Radix":                                                 2688,
		"Form.Kind":                                                  4842,
		"Form.Int64":                                                 2421,
		"Form.Fraction":                                              4873,
		"Form.Float64":                                               2421,
		"Form.ExponentSign":                                          4873,
		"Form.Exponent":                                              4873,
		"Form.Digits":                                                5941,
		"Form.Decimal":                                               2421,
		"Form.BigInt":                                                3489,
		"Decimal.Unscaled":                                           145251,
		"Decimal.UnmarshalText":                                      2275,
		"Decimal.UnmarshalJSON":                                      2275,
		"Decimal.String":                                             2275,
		"Decimal.Sign":                                               2275,
		"Decimal.MarshalText":                                        2275,
		"Decimal.MarshalJSON":                                        2275,
		"Decimal.Exponent":                                           145251,
		"Decimal.Cmp":                                                2275,
		"ComplexForm.String":                                         492,
		"ComplexForm.RealSign":                                       492,
		"ComplexForm.Real":                                           492,
		"ComplexForm.ImaginarySign":                                  492,
		"ComplexForm.Imaginary":                                      492,
		"Append(into a full slice)":                                  9110,
		"Append(into a full slice) again":                            2211,
		"Append(into room)":                                          9110,
		"Append(into room) again":                                    2211,
		"AppendFloat32(into a full slice)":                           1875,
		"AppendFloat32(into a full slice) again":                     429,
		"AppendFloat32(into room)":                                   1875,
		"AppendFloat32(into room) again":                             429,
		"AppendInt64(into a full slice)":                             1666,
		"AppendInt64(into a full slice) again":                       603,
		"AppendInt64(into room)":                                     1666,
		"AppendInt64(into room) again":                               603,
		"AppendParts(into a full slice)":                             1634,
		"AppendParts(into room)":                                     1634,
		"AppendString(into a full slice)":                            24957,
		"AppendString(into room)":                                    24957,
		"AppendTerms(into a full slice)":                             80,
		"AppendTerms(into room)":                                     80,
		"AppendUint64(into a full slice)":                            642,
		"AppendUint64(into a full slice) again":                      165,
		"AppendUint64(into room)":                                    642,
		"AppendUint64(into room) again":                              165,
		"FormatFloat64":                                              3,
		"NewComplexFormat":                                           10,
		"NewComplexFormat with the reader's read refusal alone":      10,
		"NewComplexFormat with the reader's refusals":                10,
		"NewComplexFormat with the reader's write refusal alone":     10,
		"NewDecimalFormat":                                           71,
		"NewDecimalFormat with the reader's read refusal alone":      71,
		"NewDecimalFormat with the reader's refusals":                71,
		"NewDecimalFormat with the reader's write refusal alone":     71,
		"NewDecimalWriter":                                           10,
		"NewFloatFormat":                                             513,
		"NewFloatFormat with the reader's read refusal alone":        513,
		"NewFloatFormat with the reader's refusals":                  513,
		"NewFloatFormat with the reader's write refusal alone":       513,
		"NewGrammar":                                                 40,
		"NewIntegerFormat":                                           172,
		"NewIntegerFormat with the reader's read refusal alone":      172,
		"NewIntegerFormat with the reader's refusals":                172,
		"NewIntegerFormat with the reader's write refusal alone":     172,
		"NewRationalFormat":                                          10,
		"NewRationalFormat with the reader's read refusal alone":     10,
		"NewRationalFormat with the reader's refusals":               10,
		"NewRationalFormat with the reader's write refusal alone":    10,
		"Parse(a string)":                                            29857,
		"ParseBytes(among octets of no UTF-8)":                       20705,
		"ParseBytes(among what it reads)":                            20705,
		"ParseBytes(cut at its end)":                                 20705,
		"ParseBytes(whole)":                                          20705,
		"ParseBytes(with room past it)":                              20705,
		"ParseComplexValue(a string)":                                5734,
		"ParseComplexValueBytes(among octets of no UTF-8)":           5734,
		"ParseComplexValueBytes(among what it reads)":                5734,
		"ParseComplexValueBytes(cut at its end)":                     5734,
		"ParseComplexValueBytes(whole)":                              5734,
		"ParseComplexValueBytes(with room past it)":                  5734,
		"ParseComplexValueRange(among no UTF-8)":                     5734,
		"ParseComplexValueRange(among what it reads)":                5734,
		"ParseFloat32(a string)":                                     3477,
		"ParseFloat32Bytes(among octets of no UTF-8)":                3477,
		"ParseFloat32Bytes(among what it reads)":                     3477,
		"ParseFloat32Bytes(cut at its end)":                          3477,
		"ParseFloat32Bytes(whole)":                                   3477,
		"ParseFloat32Bytes(with room past it)":                       3477,
		"ParseFloat32Range(among no UTF-8)":                          3477,
		"ParseFloat32Range(among what it reads)":                     3477,
		"ParseHexFloat(a string)":                                    8360,
		"ParseHexFloat32(a string)":                                  3984,
		"ParseHexFloat32Bytes(among octets of no UTF-8)":             3984,
		"ParseHexFloat32Bytes(among what it reads)":                  3984,
		"ParseHexFloat32Bytes(cut at its end)":                       3984,
		"ParseHexFloat32Bytes(whole)":                                3984,
		"ParseHexFloat32Bytes(with room past it)":                    3984,
		"ParseHexFloat32Range(among no UTF-8)":                       3984,
		"ParseHexFloat32Range(among what it reads)":                  3984,
		"ParseHexFloatBytes(among octets of no UTF-8)":               8360,
		"ParseHexFloatBytes(among what it reads)":                    8360,
		"ParseHexFloatBytes(cut at its end)":                         8360,
		"ParseHexFloatBytes(whole)":                                  8360,
		"ParseHexFloatBytes(with room past it)":                      8360,
		"ParseHexFloatRange(among no UTF-8)":                         8360,
		"ParseHexFloatRange(among what it reads)":                    8360,
		"ParseInt64(a string)":                                       4704,
		"ParseInt64Bytes(among octets of no UTF-8)":                  4704,
		"ParseInt64Bytes(among what it reads)":                       4704,
		"ParseInt64Bytes(cut at its end)":                            4704,
		"ParseInt64Bytes(whole)":                                     4704,
		"ParseInt64Bytes(with room past it)":                         4704,
		"ParseInt64Range(among no UTF-8)":                            4704,
		"ParseInt64Range(among what it reads)":                       4704,
		"ParseRange(among no UTF-8)":                                 20705,
		"ParseRange(among what it reads)":                            20705,
		"ParseRationalValue(a string)":                               4243,
		"ParseRationalValueBytes(among octets of no UTF-8)":          4243,
		"ParseRationalValueBytes(among what it reads)":               4243,
		"ParseRationalValueBytes(cut at its end)":                    4243,
		"ParseRationalValueBytes(whole)":                             4243,
		"ParseRationalValueBytes(with room past it)":                 4243,
		"ParseRationalValueRange(among no UTF-8)":                    4243,
		"ParseRationalValueRange(among what it reads)":               4243,
		"ParseString(a string)":                                      26439,
		"ParseStringBytes(among octets of no UTF-8)":                 26439,
		"ParseStringBytes(among what it reads)":                      26439,
		"ParseStringBytes(cut at its end)":                           26439,
		"ParseStringBytes(whole)":                                    26439,
		"ParseStringBytes(with room past it)":                        26439,
		"ParseStringRange(among no UTF-8)":                           26439,
		"ParseStringRange(among what it reads)":                      26439,
		"ParseUint64(a string)":                                      1127,
		"ParseUint64Bytes(among octets of no UTF-8)":                 1127,
		"ParseUint64Bytes(among what it reads)":                      1127,
		"ParseUint64Bytes(cut at its end)":                           1127,
		"ParseUint64Bytes(whole)":                                    1127,
		"ParseUint64Bytes(with room past it)":                        1127,
		"ParseUint64Range(among no UTF-8)":                           1127,
		"ParseUint64Range(among what it reads)":                      1127,
		"Scan(a string)":                                             6232,
		"ScanBytes(whole)":                                           6232,
		"TryParse(a string)":                                         20705,
		"TryParseBytes(among octets of no UTF-8)":                    20705,
		"TryParseBytes(among what it reads)":                         20705,
		"TryParseBytes(cut at its end)":                              20705,
		"TryParseBytes(whole)":                                       20705,
		"TryParseBytes(with room past it)":                           20705,
		"TryParseComplexValue(a string)":                             5734,
		"TryParseComplexValueBytes(among octets of no UTF-8)":        5734,
		"TryParseComplexValueBytes(among what it reads)":             5734,
		"TryParseComplexValueBytes(cut at its end)":                  5734,
		"TryParseComplexValueBytes(whole)":                           5734,
		"TryParseComplexValueBytes(with room past it)":               5734,
		"TryParseComplexValueRange(among no UTF-8)":                  5734,
		"TryParseComplexValueRange(among what it reads)":             5734,
		"TryParseFloat32(a string)":                                  3477,
		"TryParseFloat32Bytes(among octets of no UTF-8)":             3477,
		"TryParseFloat32Bytes(among what it reads)":                  3477,
		"TryParseFloat32Bytes(cut at its end)":                       3477,
		"TryParseFloat32Bytes(whole)":                                3477,
		"TryParseFloat32Bytes(with room past it)":                    3477,
		"TryParseFloat32Range(among no UTF-8)":                       3477,
		"TryParseFloat32Range(among what it reads)":                  3477,
		"TryParseHexFloat(a string)":                                 8360,
		"TryParseHexFloat32(a string)":                               3984,
		"TryParseHexFloat32Bytes(among octets of no UTF-8)":          3984,
		"TryParseHexFloat32Bytes(among what it reads)":               3984,
		"TryParseHexFloat32Bytes(cut at its end)":                    3984,
		"TryParseHexFloat32Bytes(whole)":                             3984,
		"TryParseHexFloat32Bytes(with room past it)":                 3984,
		"TryParseHexFloat32Range(among no UTF-8)":                    3984,
		"TryParseHexFloat32Range(among what it reads)":               3984,
		"TryParseHexFloatBytes(among octets of no UTF-8)":            8360,
		"TryParseHexFloatBytes(among what it reads)":                 8360,
		"TryParseHexFloatBytes(cut at its end)":                      8360,
		"TryParseHexFloatBytes(whole)":                               8360,
		"TryParseHexFloatBytes(with room past it)":                   8360,
		"TryParseHexFloatRange(among no UTF-8)":                      8360,
		"TryParseHexFloatRange(among what it reads)":                 8360,
		"TryParseInt64(a string)":                                    4704,
		"TryParseInt64Bytes(among octets of no UTF-8)":               4704,
		"TryParseInt64Bytes(among what it reads)":                    4704,
		"TryParseInt64Bytes(cut at its end)":                         4704,
		"TryParseInt64Bytes(whole)":                                  4704,
		"TryParseInt64Bytes(with room past it)":                      4704,
		"TryParseInt64Range(among no UTF-8)":                         4704,
		"TryParseInt64Range(among what it reads)":                    4704,
		"TryParseRange(among no UTF-8)":                              20705,
		"TryParseRange(among what it reads)":                         20705,
		"TryParseRationalValue(a string)":                            4243,
		"TryParseRationalValueBytes(among octets of no UTF-8)":       4243,
		"TryParseRationalValueBytes(among what it reads)":            4243,
		"TryParseRationalValueBytes(cut at its end)":                 4243,
		"TryParseRationalValueBytes(whole)":                          4243,
		"TryParseRationalValueBytes(with room past it)":              4243,
		"TryParseRationalValueRange(among no UTF-8)":                 4243,
		"TryParseRationalValueRange(among what it reads)":            4243,
		"TryParseString(a string)":                                   26439,
		"TryParseStringBytes(among octets of no UTF-8)":              26439,
		"TryParseStringBytes(among what it reads)":                   26439,
		"TryParseStringBytes(cut at its end)":                        26439,
		"TryParseStringBytes(whole)":                                 26439,
		"TryParseStringBytes(with room past it)":                     26439,
		"TryParseStringRange(among no UTF-8)":                        26439,
		"TryParseStringRange(among what it reads)":                   26439,
		"TryParseUint64(a string)":                                   1127,
		"TryParseUint64Bytes(among octets of no UTF-8)":              1127,
		"TryParseUint64Bytes(among what it reads)":                   1127,
		"TryParseUint64Bytes(cut at its end)":                        1127,
		"TryParseUint64Bytes(whole)":                                 1127,
		"TryParseUint64Bytes(with room past it)":                     1127,
		"TryParseUint64Range(among no UTF-8)":                        1127,
		"TryParseUint64Range(among what it reads)":                   1127,
		"Valid(a string)":                                            35591,
		"ValidBytes(among octets of no UTF-8)":                       26439,
		"ValidBytes(among what it reads)":                            26439,
		"ValidBytes(cut at its end)":                                 26439,
		"ValidBytes(whole)":                                          26439,
		"ValidBytes(with room past it)":                              26439,
		"ValidHexFloat(a string)":                                    8360,
		"ValidHexFloatBytes(among octets of no UTF-8)":               8360,
		"ValidHexFloatBytes(among what it reads)":                    8360,
		"ValidHexFloatBytes(cut at its end)":                         8360,
		"ValidHexFloatBytes(whole)":                                  8360,
		"ValidHexFloatBytes(with room past it)":                      8360,
		"ValidHexFloatRange(among no UTF-8)":                         8360,
		"ValidHexFloatRange(among what it reads)":                    8360,
		"ValidRange(among no UTF-8)":                                 26439,
		"ValidRange(among what it reads)":                            26439,
		"Writable":                                                   9110,
		"Writable again":                                             2211,
		"WritableFloat32":                                            1875,
		"WritableFloat32 again":                                      429,
		"WritableInt64":                                              1666,
		"WritableInt64 again":                                        603,
		"WritableParts":                                              1634,
		"WritableString":                                             24957,
		"WritableTerms":                                              80,
		"WritableUint64":                                             642,
		"WritableUint64 again":                                       165,
		"by NewComplexFormat":                                        89369,
		"by NewComplexFormat with the reader's read refusal alone":   6753,
		"by NewComplexFormat with the reader's refusals":             89369,
		"by NewComplexFormat with the reader's write refusal alone":  82616,
		"by NewDecimalFormat":                                        65739,
		"by NewDecimalFormat with the reader's read refusal alone":   6384,
		"by NewDecimalFormat with the reader's refusals":             65739,
		"by NewDecimalFormat with the reader's write refusal alone":  59355,
		"by NewDecimalWriter":                                        2580,
		"by NewFloatFormat":                                          249432,
		"by NewFloatFormat with the reader's read refusal alone":     14838,
		"by NewFloatFormat with the reader's refusals":               249432,
		"by NewFloatFormat with the reader's write refusal alone":    234594,
		"by NewGrammar":                                              30768,
		"by NewIntegerFormat":                                        103302,
		"by NewIntegerFormat with the reader's read refusal alone":   9216,
		"by NewIntegerFormat with the reader's refusals":             103302,
		"by NewIntegerFormat with the reader's write refusal alone":  94086,
		"by NewRationalFormat":                                       89346,
		"by NewRationalFormat with the reader's read refusal alone":  3906,
		"by NewRationalFormat with the reader's refusals":            89346,
		"by NewRationalFormat with the reader's write refusal alone": 85440,
		"by StandardComplex":                                         17002,
		"by StandardDecimal":                                         14784,
		"by StandardFloat":                                           18144,
		"by StandardInteger":                                         11268,
		"by StandardRational":                                        15856,
		"by the package":                                             3,
		"held by no write again: the hub asks no write of a hexadecimal float (The formats), and the library has none": 218,
		"read again":               1467,
		"read again, nothing read": 256,
		"read back":                3260,
		"written past the ceiling": 4,
	},
}

// ── the caller's refusals ───────────────────────────────────────────────────────────────────

type numFloatRead struct{ c *Caller }

func (r numFloatRead) Syntax(text string, from, to int, f *number.FloatFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r numFloatRead) Length(text string, from, to int, f *number.FloatFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r numFloatRead) Constraint(text string, from, to int, f *number.FloatFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, from, to, f, constraint)
}

func (r numFloatRead) Limit(text string, from, to int, f *number.FloatFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, from, to, f, limit, bound, index)
}

type numFloatWrite struct{ c *Caller }

func (r numFloatWrite) Syntax(text string, f *number.FloatFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r numFloatWrite) Length(f *number.FloatFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r numFloatWrite) Constraint(text string, f *number.FloatFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, f, constraint)
}

func (r numFloatWrite) Unwritable(f *number.FloatFormat, reason number.TextReason) error {
	return r.c.Call("Unwritable", f, reason)
}

type numIntegerRead struct{ c *Caller }

func (r numIntegerRead) Syntax(text string, from, to int, f *number.IntegerFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r numIntegerRead) Length(text string, from, to int, f *number.IntegerFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r numIntegerRead) Size(text string, from, to int, f *number.IntegerFormat, bits int64, signed bool) error {
	return r.c.Call("Size", text, from, to, f, bits, signed)
}

func (r numIntegerRead) Constraint(text string, from, to int, f *number.IntegerFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, from, to, f, constraint)
}

func (r numIntegerRead) Limit(text string, from, to int, f *number.IntegerFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, from, to, f, limit, bound, index)
}

type numIntegerWrite struct{ c *Caller }

func (r numIntegerWrite) Syntax(text string, f *number.IntegerFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r numIntegerWrite) Length(f *number.IntegerFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r numIntegerWrite) Size(text string, f *number.IntegerFormat, bits int64, signed bool) error {
	return r.c.Call("Size", text, f, bits, signed)
}

func (r numIntegerWrite) Constraint(text string, f *number.IntegerFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, f, constraint)
}

func (r numIntegerWrite) Unwritable(f *number.IntegerFormat, reason number.TextReason) error {
	return r.c.Call("Unwritable", f, reason)
}

type numDecimalRead struct{ c *Caller }

func (r numDecimalRead) Syntax(text string, from, to int, f *number.DecimalFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r numDecimalRead) Length(text string, from, to int, f *number.DecimalFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r numDecimalRead) Constraint(text string, from, to int, f *number.DecimalFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, from, to, f, constraint)
}

func (r numDecimalRead) Limit(text string, from, to int, f *number.DecimalFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, from, to, f, limit, bound, index)
}

type numDecimalWrite struct{ c *Caller }

func (r numDecimalWrite) Syntax(text string, f *number.DecimalFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r numDecimalWrite) Length(f *number.DecimalFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r numDecimalWrite) Constraint(text string, f *number.DecimalFormat, constraint number.Constraint) error {
	return r.c.Call("Constraint", text, f, constraint)
}

func (r numDecimalWrite) Limit(text string, f *number.DecimalFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, f, limit, bound, index)
}

type numRationalRead struct{ c *Caller }

func (r numRationalRead) Syntax(text string, from, to int, f *number.RationalFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r numRationalRead) Length(text string, from, to int, f *number.RationalFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

type numRationalWrite struct{ c *Caller }

func (r numRationalWrite) Syntax(text string, f *number.RationalFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r numRationalWrite) Length(f *number.RationalFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r numRationalWrite) Unwritable(f *number.RationalFormat, reason number.TextReason) error {
	return r.c.Call("Unwritable", f, reason)
}

type numComplexRead struct{ c *Caller }

func (r numComplexRead) Syntax(text string, from, to int, f *number.ComplexFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r numComplexRead) Length(text string, from, to int, f *number.ComplexFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r numComplexRead) Limit(text string, from, to int, f *number.ComplexFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, from, to, f, limit, bound, index)
}

type numComplexWrite struct{ c *Caller }

func (r numComplexWrite) Syntax(text string, f *number.ComplexFormat, reason number.Reason, index int) error {
	return r.c.Call("Syntax", text, f, reason, index)
}

func (r numComplexWrite) Length(f *number.ComplexFormat, constraint number.Constraint, count, bound int64) error {
	return r.c.Call("Length", f, constraint, count, bound)
}

func (r numComplexWrite) Limit(text string, f *number.ComplexFormat, limit number.Limit, bound int64, index int) error {
	return r.c.Call("Limit", text, f, limit, bound, index)
}
