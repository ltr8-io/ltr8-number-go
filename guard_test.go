package number_test

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"
	"unsafe"

	number "ltr8.io/number"
)

// A refusal of a caller's own records what it is handed, and answers one error that it holds.
type handedRecord struct {
	text     string
	data     *byte
	from, to int
	what     string
}

var errHeld = errors.New("held")

type integerRead struct{ last *handedRecord }

func (r integerRead) keep(text string, from, to int, what string) error {
	*r.last = handedRecord{text, unsafe.StringData(text), from, to, what}
	return errHeld
}
func (r integerRead) Syntax(text string, from, to int, _ *number.IntegerFormat, reason number.Reason, index int) error {
	return r.keep(text, from, to, fmt.Sprint("Syntax ", reason, " ", index))
}
func (r integerRead) Length(text string, from, to int, _ *number.IntegerFormat, c number.Constraint, count, bound int64) error {
	return r.keep(text, from, to, fmt.Sprint("Length ", c, " ", count, " ", bound))
}
func (r integerRead) Size(text string, from, to int, _ *number.IntegerFormat, bits int64, signed bool) error {
	return r.keep(text, from, to, fmt.Sprint("Size ", bits, " ", signed))
}
func (r integerRead) Constraint(text string, from, to int, _ *number.IntegerFormat, c number.Constraint) error {
	return r.keep(text, from, to, fmt.Sprint("Constraint ", c))
}
func (r integerRead) Limit(text string, from, to int, _ *number.IntegerFormat, l number.Limit, bound int64, index int) error {
	return r.keep(text, from, to, fmt.Sprint("Limit ", l, " ", bound, " ", index))
}

type integerWrite struct{ last *string }

func (w integerWrite) Syntax(text string, _ *number.IntegerFormat, reason number.Reason, index int) error {
	*w.last = fmt.Sprint("Syntax ", text, " ", reason, " ", index)
	return errHeld
}
func (w integerWrite) Length(_ *number.IntegerFormat, c number.Constraint, count, bound int64) error {
	*w.last = fmt.Sprint("Length ", c, " ", count, " ", bound)
	return errHeld
}
func (w integerWrite) Size(text string, _ *number.IntegerFormat, bits int64, signed bool) error {
	*w.last = fmt.Sprint("Size ", text, " ", bits, " ", signed)
	return errHeld
}
func (w integerWrite) Constraint(text string, _ *number.IntegerFormat, c number.Constraint) error {
	*w.last = fmt.Sprint("Constraint ", text, " ", c)
	return errHeld
}
func (w integerWrite) Unwritable(_ *number.IntegerFormat, reason number.TextReason) error {
	*w.last = fmt.Sprint("Unwritable ", reason)
	return errHeld
}

// A read's refusal is handed the very string read, and the range; a Bytes read's, a copy of the
// octets to the range's end. Each method is handed why, and its figures.
func TestWhatARefusalIsHanded(t *testing.T) {
	var last handedRecord
	var written string
	f, err := number.NewIntegerFormat(number.IntegerOptions{
		MaxLength: figure(6), Size: &number.IntegerSize{Bits: 8, Signed: true}, Max: decimal(100),
		ReadRefusal: integerRead{&last}, WriteRefusal: integerWrite{&written},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ text, want string }{
		{"x", "Syntax CHARACTER 2"},
		{"1234567", "Length MaxLength 7 6"},
		{"\U0001F600" + "123456", "Length MaxLength 7 6"},
		{"300", "Size 8 true"},
		{"101", "Constraint Max"},
		{".nan", "Syntax NAN 2"},
	} {
		// The index counts from the start of the text, past "é", of two octets.
		padded := "é" + c.text + "\U0001F600"
		from, to := len("é"), len("é")+len(c.text)
		if _, err := f.ParseRange(padded, from, to); err != errHeld || last.what != c.want ||
			last.data != unsafe.StringData(padded) || last.text != padded || last.from != from || last.to != to {
			t.Errorf("%q: %v, handed %+v, want %s", c.text, err, last, c.want)
		}
		octets := []byte(padded)
		if _, err := f.ParseBytes(octets, from, to); err != errHeld || last.text != padded[:to] || last.what != c.want {
			t.Errorf("%q of octets: handed %q", c.text, last.text)
		}
	}
	if _, err := f.ParseInt64("1e2"); err != errHeld || !strings.HasPrefix(last.what, "Syntax DECIMAL 1") {
		t.Errorf("a decimal: %v, %s", err, last.what)
	}
	unsigned, _ := number.NewIntegerFormat(number.IntegerOptions{ReadRefusal: integerRead{&last}})
	if _, err := unsigned.ParseUint64("-1"); err != errHeld || last.what != "Limit RANGE 0 0" {
		t.Errorf("a negative uint64: %v, %s", err, last.what)
	}
	for _, c := range []struct {
		value int64
		want  string
	}{
		{-1234567, "Length MaxLength 8 6"},
		{200, "Size 200 8 true"},
		{101, "Constraint 101 Max"},
	} {
		if _, err := f.AppendInt64(nil, c.value); err != errHeld || written != c.want {
			t.Errorf("%d: %v, %s, want %s", c.value, err, written, c.want)
		}
	}
	if _, err := f.Append(nil, nil); err != errHeld || written != "Unwritable NIL" {
		t.Errorf("a nil: %v, %s", err, written)
	}
}

type nilRead struct{ integerRead }

func (nilRead) Syntax(string, int, int, *number.IntegerFormat, number.Reason, int) error { return nil }

// A refusal that answers nil panics, naming its method.
func TestARefusalThatAnswersNilPanics(t *testing.T) {
	f, _ := number.NewIntegerFormat(number.IntegerOptions{ReadRefusal: nilRead{}})
	message := func() (message string) {
		defer func() { message = fmt.Sprint(recover()) }()
		f.Parse("x")
		return "no panic"
	}()
	if !strings.Contains(message, "IntegerReadRefusal's Syntax") {
		t.Errorf("panics %q", message)
	}
}

// A range is judged against the text's length and never its capacity: no read sees an octet the
// caller did not pass.
func TestARangeIsWithinTheLength(t *testing.T) {
	octets := make([]byte, 2, 8)
	copy(octets, "12")
	for _, r := range [][2]int{{0, 3}, {-1, 1}, {2, 1}, {3, 3}} {
		message := func() (message string) {
			defer func() { message = fmt.Sprint(recover()) }()
			number.StandardInteger.ValidBytes(octets, r[0], r[1])
			return "no panic"
		}()
		if !strings.Contains(message, "not within a text of 2 octets") {
			t.Errorf("%v: %s", r, message)
		}
	}
	if !number.StandardInteger.ValidBytes(octets, 0, 2) {
		t.Error("the whole range is refused")
	}
}

// What a caller hands a write is not trusted, and nothing panics but a zero format.
func TestWhatAWriteIsHandedIsNotTrusted(t *testing.T) {
	var typedNil *big.Int
	f := number.StandardInteger
	for _, value := range []*big.Int{nil, typedNil} {
		if _, err := f.Append(nil, value); !isText(err, number.TextReasonNil) || f.Writable(value) {
			t.Errorf("a nil integer: %v", err)
		}
	}
	if got, err := f.Append(nil, new(big.Int)); err != nil || string(got) != "0" {
		t.Errorf("a zero big.Int: %q, %v", got, err)
	}
	r := number.StandardRational
	for _, c := range [][2]*big.Int{{nil, big.NewInt(1)}, {big.NewInt(1), nil}} {
		if _, err := r.AppendTerms(nil, c[0], c[1]); !isText(err, number.TextReasonNil) || r.WritableTerms(c[0], c[1]) {
			t.Errorf("nil terms: %v", err)
		}
	}
	// A denominator not above zero is refused as the read of the text the write would write.
	for _, o := range []number.RationalOptions{{}, {AllowLeadingZeros: true, AllowPlusSign: true,
		AllowSeparators: true, AllowRadixPrefixes: true, AllowSpecialValues: true}, {MaxLength: figure(4)},
		{MinLength: figure(5)}} {
		f := must(number.NewRationalFormat(o))
		for _, n := range []string{"6", "-6", "0", "123456789012345678901234567890"} {
			for _, d := range []string{"0", "-4", "-123456789012345678901234567890"} {
				numerator, _ := new(big.Int).SetString(n, 10)
				denominator, _ := new(big.Int).SetString(d, 10)
				text := n + "/" + d
				_, err := f.AppendTerms(nil, numerator, denominator)
				_, want := f.Parse(text)
				if want == nil || err == nil || err.Error() != want.Error() || f.WritableTerms(numerator, denominator) {
					t.Errorf("%+v, %s: %v, and its read %v", o, text, err, want)
				}
				var handed string
				refusing := must(number.NewRationalFormat(number.RationalOptions{MaxLength: o.MaxLength,
					MinLength: o.MinLength, WriteRefusal: rationalWrite{&handed}}))
				_, err = refusing.AppendTerms(nil, numerator, denominator)
				if s, ok := errors.AsType[*number.SyntaxError](want); ok && (err == nil ||
					err.Error() != "syntax "+string(s.Reason)+" "+fmt.Sprint(s.Index) || handed != text) {
					t.Errorf("%s handed a caller's refusal: %v, %q", text, err, handed)
				}
			}
		}
	}
	if _, err := r.Append(nil, nil); !isText(err, number.TextReasonNil) || r.Writable(nil) {
		t.Errorf("a nil big.Rat: %v", err)
	}
	if got, err := r.Append(nil, new(big.Rat)); err != nil || string(got) != "0/1" {
		t.Errorf("a zero big.Rat: %q, %v", got, err)
	}
	if got, err := number.StandardDecimal.Append(nil, number.Decimal{}); err != nil || string(got) != "0" {
		t.Errorf("a zero Decimal: %q, %v", got, err)
	}
	if got, err := number.StandardComplex.AppendParts(nil, number.Decimal{}, number.Decimal{}); err != nil || string(got) != "0+0i" {
		t.Errorf("a zero complex: %q, %v", got, err)
	}
	far := number.NewDecimal(1, math.MaxInt32)
	if _, err := number.StandardDecimal.Append(nil, far); !isLimit(err, number.LimitExponent) {
		t.Errorf("1e2147483647: %v", err)
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(math.NaN(), -1)} {
		if _, err := number.StandardFloat.Append(nil, v); err == nil {
			t.Errorf("%v is written without AllowSpecialValues", v)
		}
	}
	single, _ := number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32})
	if _, err := single.Append(nil, 0.1); !isText(err, number.TextReasonWidth) || single.Writable(0.1) {
		t.Errorf("0.1 to a binary32: %v", err)
	}
	for _, text := range []string{"\xff", "1\xff", "\xed\xa0\x80"} {
		if _, err := f.AppendString(nil, text); err == nil || f.WritableString(text) {
			t.Errorf("%q is written as given", text)
		}
	}
}

// rationalWrite is a caller's refusal of a rational's write, which keeps the text it is handed.
type rationalWrite struct{ handed *string }

func (w rationalWrite) Syntax(text string, _ *number.RationalFormat, reason number.Reason, index int) error {
	*w.handed = text
	return fmt.Errorf("syntax %s %d", reason, index)
}
func (w rationalWrite) Length(_ *number.RationalFormat, c number.Constraint, count, bound int64) error {
	return fmt.Errorf("length %s %d %d", c, count, bound)
}
func (w rationalWrite) Unwritable(_ *number.RationalFormat, reason number.TextReason) error {
	return fmt.Errorf("unwritable %s", reason)
}

func isText(err error, reason number.TextReason) bool {
	e, ok := errors.AsType[*number.TextError](err)
	return ok && e.Reason == reason
}

func isLimit(err error, limit number.Limit) bool {
	e, ok := errors.AsType[*number.LimitError](err)
	return ok && e.Limit == limit
}

func decimal(n int64) *number.Decimal {
	d := number.NewDecimal(n, 0)
	return &d
}

func figure(n int64) *int64 { return &n }

// A typed nil pointer in a refusal's interface is the caller's, and its methods are called.
type nilPointerRefusal struct{ integerRead }

func (*nilPointerRefusal) Syntax(string, int, int, *number.IntegerFormat, number.Reason, int) error {
	return errHeld
}
func (*nilPointerRefusal) Length(string, int, int, *number.IntegerFormat, number.Constraint, int64, int64) error {
	return errHeld
}
func (*nilPointerRefusal) Size(string, int, int, *number.IntegerFormat, int64, bool) error {
	return errHeld
}
func (*nilPointerRefusal) Constraint(string, int, int, *number.IntegerFormat, number.Constraint) error {
	return errHeld
}
func (*nilPointerRefusal) Limit(string, int, int, *number.IntegerFormat, number.Limit, int64, int) error {
	return errHeld
}

func TestATypedNilRefusalIsTheCallers(t *testing.T) {
	var refusal *nilPointerRefusal
	f, err := number.NewIntegerFormat(number.IntegerOptions{ReadRefusal: refusal})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Parse("x"); err != errHeld {
		t.Errorf("a typed nil refusal: %v", err)
	}
}

// What each format answers of its options is what it was made of, the defaults among them, and a
// figure or a bound not set answers false.
func TestAFormatAnswersItsOptions(t *testing.T) {
	f := number.StandardInteger
	if f.AllowPlusSign() || f.AllowLeadingZeros() || f.RefuseExponent() || f.MinLength() != 0 ||
		f.MaxLength() != 128 || f.AllowIntegralDecimals() {
		t.Error("the standard integer's switches")
	}
	for name, bound := range map[string]func() (int64, bool){
		"MaxIntegerDigits": f.MaxIntegerDigits, "MaxDecimalIntegerDigits": f.MaxDecimalIntegerDigits,
		"MaxFractionDigits": f.MaxFractionDigits,
	} {
		if n, set := bound(); set || n != 0 {
			t.Errorf("%s of the standard integer: %d, %v", name, n, set)
		}
	}
	if _, set := f.Size(); set {
		t.Error("the standard integer has a size")
	}
	for name, bound := range map[string]func() (number.Decimal, bool){
		"Min": f.Min, "ExclusiveMin": f.ExclusiveMin, "Max": f.Max, "ExclusiveMax": f.ExclusiveMax,
		"MultipleOf": f.MultipleOf,
	} {
		if _, set := bound(); set {
			t.Errorf("%s of the standard integer is set", name)
		}
	}
	g := must(number.NewIntegerFormat(number.IntegerOptions{AllowPlusSign: true, AllowLeadingZeros: true,
		MinLength: figure(2), MaxLength: figure(40), MaxIntegerDigits: figure(30),
		MaxDecimalIntegerDigits: figure(20), MaxFractionDigits: figure(5), AllowIntegralDecimals: true,
		Size: &number.IntegerSize{Bits: 70, Signed: true}, ExclusiveMin: decimal(-9), Max: decimal(900),
		MultipleOf: decimal(3)}))
	digits := func(b func() (int64, bool)) int64 { n, _ := b(); return n }
	size, _ := g.Size()
	low, lowSet := g.ExclusiveMin()
	_, minSet := g.Min()
	high, _ := g.Max()
	step, _ := g.MultipleOf()
	if !g.AllowPlusSign() || !g.AllowLeadingZeros() || g.MinLength() != 2 || g.MaxLength() != 40 ||
		digits(g.MaxIntegerDigits) != 30 || digits(g.MaxDecimalIntegerDigits) != 20 ||
		digits(g.MaxFractionDigits) != 5 || !g.AllowIntegralDecimals() || size != (number.IntegerSize{Bits: 70, Signed: true}) ||
		!lowSet || minSet || low.String() != "-9" || high.String() != "900" || step.String() != "3" {
		t.Error("a made integer's options")
	}
	h := must(number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32, AllowHexFloats: true,
		RefuseOverflow: true, AllowSpecialValues: true, Size: &number.IntegerSize{Bits: 8}}))
	hSize, hSized := h.Size()
	_, standardSized := number.StandardFloat.Size()
	if h.Width() != number.WidthBinary32 || !h.AllowHexFloats() || !h.RefuseOverflow() || !h.AllowSpecialValues() ||
		number.StandardFloat.Width() != number.WidthBinary64 || number.StandardFloat.AllowHexFloats() ||
		!hSized || hSize != (number.IntegerSize{Bits: 8}) || standardSized {
		t.Error("a float's options")
	}
	d := must(number.NewDecimalFormat(number.DecimalOptions{Size: &number.IntegerSize{Bits: 3401, Signed: true}}))
	dSize, dSized := d.Size()
	_, standardDecimalSized := number.StandardDecimal.Size()
	if !dSized || dSize != (number.IntegerSize{Bits: 3401, Signed: true}) || standardDecimalSized {
		t.Error("a decimal's size")
	}
}
