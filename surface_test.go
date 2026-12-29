package number_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	number "ltr8.io/number"
)

// The formats, each of a zero value and of its constructor's name.
var surfaces = []struct {
	format, zero any
	constructor  string
}{
	{number.StandardInteger, &number.IntegerFormat{}, "NewIntegerFormat"},
	{number.StandardDecimal, &number.DecimalFormat{}, "NewDecimalFormat"},
	{number.StandardFloat, &number.FloatFormat{}, "NewFloatFormat"},
	{number.StandardRational, &number.RationalFormat{}, "NewRationalFormat"},
	{number.StandardComplex, &number.ComplexFormat{}, "NewComplexFormat"},
}

// No two reads or writes of a format share a shape for one type, the checks and the quiet reads
// apart, so that a caller who binds by the signature finds one.
func TestNoTwoReadsShareAShape(t *testing.T) {
	for _, s := range surfaces {
		value := reflect.ValueOf(s.format)
		shapes := map[string][]string{}
		for i := range value.NumMethod() {
			m, name := value.Method(i).Type(), value.Type().Method(i).Name
			if m.NumOut() != 2 || m.Out(1) != reflect.TypeFor[error]() {
				continue
			}
			var in []string
			for j := range m.NumIn() {
				in = append(in, m.In(j).String())
			}
			shape := fmt.Sprintf("(%s) %v", strings.Join(in, ", "), m.Out(0))
			shapes[shape] = append(shapes[shape], name)
		}
		for shape, names := range shapes {
			if len(names) > 1 {
				t.Errorf("%T: %v share the shape %s", s.format, names, shape)
			}
		}
	}
}

// The zero value of a format, and a nil one, panic wherever they are used, with a message that
// names what makes a format.
func TestTheZeroFormatPanics(t *testing.T) {
	for _, s := range surfaces {
		for _, zero := range []any{s.zero, reflect.Zero(reflect.TypeOf(s.zero)).Interface()} {
			value := reflect.ValueOf(zero)
			for i := range value.NumMethod() {
				method, name := value.Method(i), value.Type().Method(i).Name
				in := make([]reflect.Value, method.Type().NumIn())
				for j := range in {
					in[j] = reflect.Zero(method.Type().In(j))
				}
				message := func() (message string) {
					defer func() { message = fmt.Sprint(recover()) }()
					method.Call(in)
					return "no panic"
				}()
				if !strings.Contains(message, s.constructor) {
					t.Errorf("%T.%s of a zero format: %s", zero, name, message)
				}
			}
		}
	}
	if message := func() (message string) {
		defer func() { message = fmt.Sprint(recover()) }()
		(&number.DecimalWriter{}).Writable(number.Decimal{})
		return "no panic"
	}(); !strings.Contains(message, "NewDecimalWriter") {
		t.Errorf("a zero DecimalWriter: %s", message)
	}
}

// Two formats of the same options are two, each compared by its identity, and they answer alike.
func TestTwoFormatsOfTheSameOptions(t *testing.T) {
	a, _ := number.NewIntegerFormat(number.IntegerOptions{})
	b, _ := number.NewIntegerFormat(number.IntegerOptions{})
	if a == b || a == number.StandardInteger {
		t.Error("two formats made apart are one")
	}
	for _, text := range []string{"42", "-0", "1.5", "x", strings.Repeat("9", 200)} {
		x, errA := a.Parse(text)
		y, errB := b.Parse(text)
		if fmt.Sprint(x, errA) != fmt.Sprint(y, errB) {
			t.Errorf("%q: %v, %v and %v, %v", text, x, errA, y, errB)
		}
	}
}
