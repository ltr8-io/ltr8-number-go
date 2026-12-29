package number

import "fmt"

// The options of a text that every format holds.
type textFormat struct {
	r    rules
	made bool
}

func digitBound(n int64) (int64, bool) { return n, n != 0 }

// The bounds and the step of a format.
type boundFormat struct {
	b bounds
}

func optionalOf(b *bound, exclusive bool) (Decimal, bool) {
	if b == nil || b.exclusive != exclusive {
		return Decimal{}, false
	}
	return b.Decimal, true
}

func (b *boundFormat) multipleOf() (Decimal, bool) {
	if b.b.step == nil {
		return Decimal{}, false
	}
	return *b.b.step, true
}

// mustFormat is a standard format, of options that are known to make one.
func mustFormat[F any](f *F, err error) *F {
	if err != nil {
		panic(fmt.Sprintf("number: a standard format is refused: %v", err))
	}
	return f
}

// A function of a read, of a format and a text of either kind, and the error of its refusal.
type readFunc[F any, T text, V any] func(f *F, text T, from, to int, build bool) (V, fault)
type refuseFunc[F any, T text] func(f *F, text T, from, to int, flt fault) error

func parseWith[F any, T text, V any](f *F, text T, from, to int, read readFunc[F, T, V],
	refuse refuseFunc[F, T]) (V, error) {
	checkRange(len(text), from, to)
	v, flt := read(f, text, from, to, true)
	if flt.kind != noFault {
		var zero V
		return zero, refuse(f, text, from, to, flt)
	}
	return v, nil
}

func tryParseWith[F any, T text, V any](f *F, text T, from, to int, read readFunc[F, T, V]) (V, bool) {
	checkRange(len(text), from, to)
	v, flt := read(f, text, from, to, true)
	if flt.kind != noFault {
		var zero V
		return zero, false
	}
	return v, true
}

func validWith[F any, T text, V any](f *F, text T, from, to int, read readFunc[F, T, V]) bool {
	checkRange(len(text), from, to)
	_, flt := read(f, text, from, to, false)
	return flt.kind == noFault
}

func parseStringWith[F any, T text, V any](f *F, text T, from, to int, read readFunc[F, T, V],
	refuse refuseFunc[F, T]) (string, error) {
	checkRange(len(text), from, to)
	if _, flt := read(f, text, from, to, false); flt.kind != noFault {
		return "", refuse(f, text, from, to, flt)
	}
	return string(text[from:to]), nil
}

func tryParseStringWith[F any, T text, V any](f *F, text T, from, to int, read readFunc[F, T, V]) (string, bool) {
	checkRange(len(text), from, to)
	if _, flt := read(f, text, from, to, false); flt.kind != noFault {
		return "", false
	}
	return string(text[from:to]), true
}

// The write of a text as given, judged as the format's read judges it.
func appendStringWith[F any, V any](f *F, dst []byte, text string,
	read readFunc[F, string, V], refuse func(f *F, text string, flt fault) error) ([]byte, error) {
	if _, flt := read(f, text, 0, len(text), false); flt.kind != noFault {
		return dst, refuse(f, text, flt)
	}
	return append(dst, text...), nil
}

func writableStringWith[F any, V any](f *F, text string, read readFunc[F, string, V]) bool {
	_, flt := read(f, text, 0, len(text), false)
	return flt.kind == noFault
}
