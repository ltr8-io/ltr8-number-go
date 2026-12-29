// Package tie_test is a caller that binds a field's type to one read and one write of a format by
// their signatures alone, as a schema-backed serializer does, with no table of names. It uses the
// public surface and nothing else.
package tie_test

import (
	"math/big"
	"reflect"
	"testing"

	number "ltr8.io/number"
)

var (
	errorType  = reflect.TypeFor[error]()
	bytesType  = reflect.TypeFor[[]byte]()
	stringType = reflect.TypeFor[string]()
	intType    = reflect.TypeFor[int]()
)

// binding is the read of a whole text, the read of a range and the write of one type.
type binding struct {
	read, readRange, write reflect.Value
}

// bind finds, among a format's methods, the one of each shape for the type: (string) (T, error),
// (string, int, int) (T, error) and ([]byte, T) ([]byte, error). Two of one shape are a fault.
func bind(t *testing.T, format any, typ reflect.Type) binding {
	t.Helper()
	value := reflect.ValueOf(format)
	shapes := map[string]reflect.Type{
		"read":  reflect.FuncOf([]reflect.Type{stringType}, []reflect.Type{typ, errorType}, false),
		"range": reflect.FuncOf([]reflect.Type{stringType, intType, intType}, []reflect.Type{typ, errorType}, false),
		"write": reflect.FuncOf([]reflect.Type{bytesType, typ}, []reflect.Type{bytesType, errorType}, false),
	}
	found := map[string][]reflect.Value{}
	for i := range value.NumMethod() {
		method := value.Method(i)
		for shape, want := range shapes {
			if method.Type() == want {
				found[shape] = append(found[shape], method)
			}
		}
	}
	for shape := range shapes {
		if len(found[shape]) != 1 {
			t.Fatalf("%v has %d methods of the shape %s for %v", value.Type(), len(found[shape]), shape, typ)
		}
	}
	return binding{found["read"][0], found["range"][0], found["write"][0]}
}

func call(f reflect.Value, args ...any) (reflect.Value, error) {
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.ValueOf(a)
	}
	out := f.Call(in)
	err, _ := out[1].Interface().(error)
	return out[0], err
}

func figure(n int64) *int64 { return &n }

// Each host type a format answers binds to one read, one read of a range and one write, which
// round-trip a text of the format.
func TestEachTypeBindsByItsSignature(t *testing.T) {
	integer, _ := number.NewIntegerFormat(number.IntegerOptions{MaxLength: figure(20)})
	decimal, _ := number.NewDecimalFormat(number.DecimalOptions{})
	float32s, _ := number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32})
	for _, c := range []struct {
		format any
		typ    reflect.Type
		text   string
	}{
		{integer, reflect.TypeFor[*big.Int](), "-42"},
		{integer, reflect.TypeFor[int64](), "-42"},
		{integer, reflect.TypeFor[uint64](), "42"},
		{decimal, reflect.TypeFor[number.Decimal](), "1.50e+3"},
		{number.StandardFloat, reflect.TypeFor[float64](), "1.5e+300"},
		{float32s, reflect.TypeFor[float32](), "0.1"},
		{float32s, reflect.TypeFor[float64](), "0.1"},
		{number.StandardRational, reflect.TypeFor[*big.Rat](), "-3/4"},
	} {
		b := bind(t, c.format, c.typ)
		v, err := call(b.read, c.text)
		if err != nil {
			t.Errorf("%v: %v", c.typ, err)
			continue
		}
		padded := "é" + c.text + "é"
		w, err := call(b.readRange, padded, len("é"), len("é")+len(c.text))
		if err != nil || !reflect.DeepEqual(v.Interface(), w.Interface()) {
			t.Errorf("%v: the range reads %v, %v, and the text %v", c.typ, w, err, v)
		}
		out := b.write.Call([]reflect.Value{reflect.ValueOf([]byte(nil)), v})
		if err, _ := out[1].Interface().(error); err != nil || string(out[0].Bytes()) != c.text {
			t.Errorf("%v: writes %q, %v, want %q", c.typ, out[0].Bytes(), err, c.text)
		}
	}
}

// A caller's own type of a complex number binds through a value function closed over when the
// binding is made, and its write by the parts.
func TestAComplexNumberBindsByItsParts(t *testing.T) {
	type pair struct{ re, im number.Decimal }
	f := number.StandardComplex
	read := func(s string) (pair, error) {
		return number.ParseComplexValue(f, s, func(re, im number.Decimal) pair { return pair{re, im} })
	}
	write := func(dst []byte, p pair) ([]byte, error) { return f.AppendParts(dst, p.re, p.im) }
	p, err := read("3-4.5i")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := write(nil, p); err != nil || string(got) != "3-4.5i" {
		t.Errorf("writes %q, %v", got, err)
	}
}
