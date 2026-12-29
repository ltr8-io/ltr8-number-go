package hubsuite_test

// One of the shared files of the reader (reader_test.go names them). It asks a case of the
// library and judges each answer against it.

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// ── the tally ───────────────────────────────────────────────────────────────────────────────

// A tally is what the reader asked: of the case judged, and over the run.
type tally struct {
	cased    map[string]bool
	run      map[string]int
	on       bool
	declined map[string]int
	// Of each format and entry under no option, the cases of options it was held to the
	// standard format's answer in.
	underNoOption map[string]int
	// The names the adapter's FieldsAsk asked through the Asker.
	byFields map[string]bool
	cut      map[string]int
	// Where a walk of a refusal stopped at its depth.
	deep   map[string]int
	called []string
	// Each refusal's type with the type of one it held inside it, as the adapter allows.
	wrapped map[string]int
	// What no hold judged, by its words under NOT HELD, with {n} for its count.
	unheld map[string]int
	// Of each format, the accepted texts read again with the adapter's Continues beside them,
	// and how many of each side changed the answer (continuesHeld).
	continued map[string]*[3]int
	// Each type of the library's package a call answered, whose exported methods are each asked
	// or set aside (answeredFaults).
	answered map[reflect.Type]bool
	// Of each format, each refusal of a step of its options a case's step returned, by its type.
	steps map[string]bool
}

// answer notes the types of the library's package among a call's results, but its refusals.
func (t *tally) answer(o outcome, library string) {
	if t.answered == nil {
		t.answered = map[reflect.Type]bool{}
	}
	for _, v := range o.results {
		if v == nil {
			continue
		}
		if _, isErr := v.(error); isErr {
			continue
		}
		if pkgPath(v) == library && library != "" {
			t.answered[reflect.TypeOf(v)] = true
		}
	}
}

func (t *tally) unjudged(words string) {
	if t.on {
		t.unheld[words]++
	}
}

func newTally() *tally {
	return &tally{cased: map[string]bool{}, run: map[string]int{}, on: true,
		declined: map[string]int{}, underNoOption: map[string]int{}, byFields: map[string]bool{}, cut: map[string]int{}, deep: map[string]int{}, wrapped: map[string]int{},
		unheld: map[string]int{}, continued: map[string]*[3]int{}, steps: map[string]bool{}}
}

func (t *tally) note(name string) {
	if t.on {
		t.cased[name] = true
		t.run[name]++
	}
}

// An outcome is what a call answered: its results, or the panic it raised.
type outcome struct {
	results []any
	panic   string
}

func (o outcome) failed() bool { return o.panic != "" }

// err is the error a call of (V, error) answered.
func (o outcome) err() error {
	if o.failed() || len(o.results) == 0 {
		return nil
	}
	e, _ := o.results[len(o.results)-1].(error)
	return e
}

func (o outcome) first() any {
	if len(o.results) == 0 {
		return nil
	}
	return o.results[0]
}

// A panicked is a panic that capture recovered: a type of the reader's own, which no refusal of a
// library is and no adapter states, so that a panic is never taken for a refusal.
type panicked struct{ why string }

func (p *panicked) Error() string { return "panicked: " + p.why }

func capture(call func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &panicked{fmt.Sprint(r)}
		}
	}()
	call()
	return nil
}

// isPanic says whether an error is, or holds, a panic capture recovered.
func isPanic(err error) bool {
	var p *panicked
	return errors.As(err, &p)
}

// invoke calls a function value with arguments, a nil argument the zero of its parameter's type,
// and answers its results or the panic.
// noReceiver is what a read's Receiver made where it panicked, and why; invoke calls nothing with
// it.
type noReceiver struct{ why string }

func invoke(fn reflect.Value, args []any) outcome {
	t := fn.Type()
	if t.NumIn() != len(args) && (!t.IsVariadic() || len(args) < t.NumIn()-1) {
		return outcome{panic: fmt.Sprintf("called with %d arguments, and it takes %d", len(args), t.NumIn())}
	}
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		if n, ok := a.(noReceiver); ok {
			return outcome{panic: n.why}
		}
		// Of a variadic function, each argument from the last parameter on is one element of its
		// slice, which Call gathers.
		want := t.In(min(i, t.NumIn()-1))
		if t.IsVariadic() && i >= t.NumIn()-1 {
			want = want.Elem()
		}
		if a == nil {
			in[i] = reflect.Zero(want)
			continue
		}
		v := reflect.ValueOf(a)
		if !v.Type().AssignableTo(want) {
			return outcome{panic: fmt.Sprintf("handed a %s where it takes a %s", v.Type(), want)}
		}
		in[i] = v
	}
	var out []reflect.Value
	if err := capture(func() { out = fn.Call(in) }); err != nil {
		return outcome{panic: err.Error()}
	}
	results := make([]any, len(out))
	for i, v := range out {
		results[i] = v.Interface()
	}
	return outcome{results: results}
}

// callEntry calls a member of a format by its name, or a function of the package, noting the
// question to the tally; a plant may give it other arguments or another answer.
func (h *Hub) callEntry(recv any, fn any, member string, args []any, tallied string) outcome {
	h.tally.note(tallied)
	if h.plant.args != nil {
		args = h.plant.args(member, tallied, args)
	}
	var o outcome
	if fn != nil && recv == nil {
		o = invoke(reflect.ValueOf(fn), args)
	} else if fn != nil {
		o = invoke(reflect.ValueOf(fn), append([]any{recv}, args...))
	} else if m := reflect.ValueOf(recv).MethodByName(member); m.IsValid() {
		o = invoke(m, args)
	} else {
		o = outcome{panic: "the format has no method " + member}
	}
	if h.plant.answer != nil {
		o = h.plant.answer(member, tallied, o)
	}
	h.tally.answer(o, h.libraryPath())
	return o
}

// quietly calls a member with the tally off.
func (h *Hub) quietly(recv any, member string, args ...any) outcome {
	m := reflect.ValueOf(recv).MethodByName(member)
	if !m.IsValid() {
		return outcome{panic: "the format has no method " + member}
	}
	return invoke(m, args)
}

func (h *Hub) planted(name string, o outcome) outcome {
	if h.plant.answer != nil {
		return h.plant.answer(name, name, o)
	}
	return o
}

// An Asker asks the library what an adapter's More asks of it, noting each call to the tally by
// the function's name, a method as Type.Method.
type Asker struct {
	h *Hub
	// Whether it asks for the adapter's FieldsAsk, whose calls no shape asks: they are counted,
	// and held by the run's figures alone.
	fields bool
}

// Call calls a function of the package, or a method expression, with the arguments.
func (a *Asker) Call(fn any, args ...any) ([]any, error) {
	name := qualifiedName(fn)
	if !a.h.plant.drop[name] {
		a.h.tally.note(name)
	}
	if a.fields {
		a.h.tally.byFields[name] = true
	}
	o := invoke(reflect.ValueOf(fn), args)
	if a.h.plant.answer != nil {
		o = a.h.plant.answer(name, name, o)
	}
	a.h.tally.answer(o, a.h.libraryPath())
	if o.failed() {
		return nil, &panicked{strings.TrimPrefix(o.panic, "panicked: ")}
	}
	return o.results, nil
}

// qualifiedName is a function's name as the tally gives it: a function of the package by its
// name, a method expression as Type.Method.
func qualifiedName(fn any) string {
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return "no function"
	}
	name := strings.TrimSuffix(runtimeName(v), "-fm")
	if at := strings.LastIndex(name, "/"); at >= 0 {
		name = name[at+1:]
	}
	_, name, _ = strings.Cut(name, ".")
	name = strings.NewReplacer("(*", "", "(", "", ")", "").Replace(name)
	if at := strings.Index(name, "["); at >= 0 {
		name = name[:at]
	}
	return name
}

func described(o outcome) string {
	if o.failed() {
		return o.panic
	}
	if err := o.err(); err != nil {
		if c, ok := err.(*CallerRefused); ok {
			return "refused by the reader's " + c.Side + " " + c.Method
		}
		return fmt.Sprintf("refused with a %T", err)
	}
	return "answered " + answerText(o.first())
}

func answerText(v any) string {
	text := fmt.Sprintf("%#v", v)
	if b, ok := v.([]byte); ok {
		text = strconv.QuoteToASCII(string(b))
	} else if s, ok := v.(string); ok {
		text = strconv.QuoteToASCII(s)
	}
	if len(text) > 120 {
		text = text[:117] + "..."
	}
	return text
}

// ── the expected refusal ────────────────────────────────────────────────────────────────────

// The rule of a count: absent, is a figure, breaks a length's bound, or free.
type countRule struct {
	kind   string
	is     int64
	length string
	bound  int64
}

var (
	countAbsent = countRule{kind: "absent"}
	countFree   = countRule{kind: "free"}
)

// expected is the refusal the contract asks: its kind and name; its index, -1 where it names
// none, or -2 where none is compared; its count rule; and the figures its bound may be.
type expected struct {
	kind          Kind
	name          string
	index         int
	count         countRule
	bounds        []any
	boundRequired bool
	// Why no figure of the bound is known (figureOf), listed under NOT HELD where the refusal
	// holds a bound or a caller's refusal is handed one.
	unheld string
}

const noIndex, unjudged = -1, -2

func (e expected) text() string {
	at := ""
	switch {
	case e.index == noIndex:
		at = " at no index"
	case e.index >= 0:
		at = fmt.Sprintf(" at %d", e.index)
	}
	count := ""
	switch e.count.kind {
	case "is":
		count = fmt.Sprintf(" of the count %d", e.count.is)
	case "breaks":
		count = fmt.Sprintf(" of a count that breaks %s %d", e.count.length, e.count.bound)
	}
	return fmt.Sprintf("%s %s%s%s", e.kind, e.name, at, count)
}

func (h *Hub) limitFigures(c *Case, limit string) []any {
	if f := h.adapter.LimitBounds; f != nil {
		if stated := f(c.Format, limit, c); len(stated) > 0 {
			out := make([]any, len(stated))
			for i, s := range stated {
				out[i] = big.NewInt(s)
			}
			return out
		}
	}
	if h.readme == nil {
		return nil
	}
	for _, row := range h.readme.limits {
		if row.refusal == limit && slices.Contains(row.reads, c.Format) && row.low != nil {
			text := string(c.Input)
			if c.HasOctets {
				text = string(c.Octets)
			}
			if row.low.Cmp(row.high) != 0 && strings.HasPrefix(text, "-") {
				return []any{row.low}
			}
			return []any{row.high}
		}
	}
	return nil
}

// figureOf is the port's value of an option's figure, as the case sets it or by default: the
// adapter's Figure, or an integer option as set, or OptionDefault of one unset; false where none
// is stated, and the reason is left in figureNote for the refusal expected, which counts it under
// NOT HELD only where the refusal holds a bound or is handed one (boundUnheld).
func (h *Hub) figureOf(c *Case, name string) (any, bool) {
	fa := h.adapter.Formats[c.Format]
	if fa.Figure != nil {
		if f, ok := fa.Figure(name, c); ok {
			return f, true
		}
	}
	set, ok := c.Options[name]
	if n, isInt := set.(int64); ok && isInt {
		return big.NewInt(n), true
	}
	if !ok && fa.OptionDefault != nil {
		if d, ok := fa.OptionDefault(name); ok {
			return big.NewInt(d), true
		}
	}
	if ok {
		h.figureNote = fmt.Sprintf("%s: {n} refusals for %s, as a case sets it, whose figure the adapter states no value of, so that no bound they hold or are handed is held", c.Format, name)
	} else {
		h.figureNote = fmt.Sprintf("%s: {n} refusals for %s, which the case does not set, whose default the adapter states no figure of, so that no bound they hold or are handed is held", c.Format, name)
	}
	return nil, false
}

func (h *Hub) valueBounds(c *Case, name string) []any {
	if f, ok := h.figureOf(c, name); ok {
		return []any{f}
	}
	return nil
}

// digitBounds is the figure of the digit bound whose reason a syntax refusal names, where the
// README's table of digit bounds gives the format one by that reason.
func (h *Hub) digitBounds(c *Case, reason string) []any {
	if h.readme == nil {
		return nil
	}
	for _, row := range h.readme.digitBounds {
		if row.reason != reason || !slices.Contains(row.formats, c.Format) {
			continue
		}
		// A digit bound may have no default, and a refusal for its reason may be of another fault:
		// one unset is held where the adapter states its figure, and counted under NOT HELD where
		// it does not and the refusal holds a bound (figureOf).
		if f, ok := h.figureOf(c, row.option); ok {
			return []any{f}
		}
	}
	return nil
}

func (h *Hub) constraintBounds(c *Case, name string, e *expected) {
	if slices.Contains(lengthNames, name) && h.readme != nil {
		if bound, ok := h.readme.lengthBound(c.Format, c.Options, name); ok {
			e.bounds, e.boundRequired = []any{big.NewInt(bound)}, true
		}
		return
	}
	e.bounds = h.valueBounds(c, name)
}

func countRuleOf(refused map[string]any) countRule {
	if n, ok := refused["count"].(int64); ok {
		return countRule{kind: "is", is: n}
	}
	return countAbsent
}

// readExpected is the refusal a read of the case is asked to give.
func (h *Hub) readExpected(c *Case, refused map[string]any) expected {
	h.figureNote = ""
	e := h.readExpectedOf(c, refused)
	e.unheld = h.figureNote
	return e
}

func (h *Hub) readExpectedOf(c *Case, refused map[string]any) expected {
	f := h.formats[c.Format]
	at := noIndex
	if n, ok := refused["index"].(int64); ok {
		at = int(n)
	}
	if reason, ok := refused["reason"].(string); ok {
		if slices.Contains(f.limits, reason) {
			return expected{kind: KindLimit, name: reason, index: at, count: countAbsent,
				bounds: h.limitFigures(c, reason), boundRequired: true}
		}
		return expected{kind: KindSyntax, name: reason, index: at, count: countAbsent, bounds: h.digitBounds(c, reason)}
	}
	name := refused["constraint"].(string)
	count := countRuleOf(refused)
	if _, ok := h.adapter.Declared[capCount]; ok {
		count = countFree
	}
	if slices.Contains(f.limits, name) {
		return expected{kind: KindLimit, name: name, index: noIndex, count: count,
			bounds: h.limitFigures(c, name), boundRequired: true}
	}
	e := expected{kind: KindConstraint, name: name, index: noIndex, count: count}
	h.constraintBounds(c, name, &e)
	return e
}

// writeExpected is the refusal a write is asked to give (The kind of a write's refusal); no
// index compared, but of a writer's reason the port gives by its limit refusal, which names none.
func (h *Hub) writeExpected(c *Case, refused map[string]any, count countRule) expected {
	h.figureNote = ""
	e := h.writeExpectedOf(c, refused, count)
	e.unheld = h.figureNote
	return e
}

func (h *Hub) writeExpectedOf(c *Case, refused map[string]any, count countRule) expected {
	f := h.formats[c.Format]
	fa := h.adapter.Formats[c.Format]
	if reason, ok := refused["reason"].(string); ok {
		if slices.Contains(f.writerReasons, reason) {
			if limit, ok := fa.WriterLimits[reason]; ok {
				return expected{kind: KindLimit, name: limit, index: noIndex, count: countAbsent,
					bounds: h.limitFigures(c, limit), boundRequired: true}
			}
			if slices.Contains(fa.WriterSyntax, reason) {
				return expected{kind: KindSyntax, name: reason, index: unjudged, count: countAbsent}
			}
			return expected{kind: KindUnwritable, name: reason, index: unjudged, count: countAbsent}
		}
		if slices.Contains(f.limits, reason) {
			return expected{kind: KindLimit, name: reason, index: unjudged, count: countAbsent, bounds: h.limitFigures(c, reason)}
		}
		return expected{kind: KindSyntax, name: reason, index: unjudged, count: countAbsent, bounds: h.digitBounds(c, reason)}
	}
	name := refused["constraint"].(string)
	if _, ok := h.adapter.Declared[capCount]; ok {
		count = countFree
	}
	if slices.Contains(f.limits, name) {
		return expected{kind: KindLimit, name: name, index: unjudged, count: count,
			bounds: h.limitFigures(c, name), boundRequired: true}
	}
	e := expected{kind: KindConstraint, name: name, index: unjudged, count: count}
	h.constraintBounds(c, name, &e)
	return e
}

// ── a refusal held ──────────────────────────────────────────────────────────────────────────

// namesConstraint says whether a port's name of a constraint is the case's, in the port's own
// casing: max_length is max_length, MAX_LENGTH, maxLength or MaxLength, and nothing else.
func namesConstraint(named, stated string) bool {
	if named == stated || named == strings.ToUpper(stated) {
		return true
	}
	parts := strings.Split(stated, "_")
	var b strings.Builder
	for i, p := range parts {
		if i > 0 && p != "" {
			p = strings.ToUpper(p[:1]) + p[1:]
		}
		b.WriteString(p)
	}
	camel := b.String()
	return named == camel || (camel != "" && named == strings.ToUpper(camel[:1])+camel[1:])
}

// libraryPath is the import path of the library, which every refusal's type is of.
func (h *Hub) libraryPath() string {
	for _, name := range sortedKeys(h.adapter.Formats) {
		if t := reflect.TypeOf(h.adapter.Formats[name].Factory); t != nil && t.Kind() == reflect.Func && t.NumOut() > 0 {
			out := t.Out(0)
			for out.Kind() == reflect.Pointer {
				out = out.Elem()
			}
			return out.PkgPath()
		}
	}
	for _, name := range sortedKeys(h.adapter.Formats) {
		for _, r := range h.adapter.Formats[name].Reads {
			for _, fn := range r.Func {
				if fn != nil {
					full := runtimeName(reflect.ValueOf(fn))
					if at := strings.Index(full, "["); at >= 0 {
						full = full[:at]
					}
					slash := strings.LastIndex(full, "/")
					return full[:slash+1+strings.Index(full[slash+1:], ".")]
				}
			}
		}
	}
	return ""
}

// portRefusal is what an error is as the reader holds it, and what in it departs from the
// library's own: the reader's caller refusal, read by the reader; or the library's, of the type
// the adapter states for its kind and format, of the library's package, holding inside it no
// error but a refusal the adapter states it may (wrappedFaults).
func (h *Hub) portRefusal(fa *FormatAdapter, err error) (*PortRefusal, []string) {
	if c, ok := err.(*CallerRefused); ok {
		if c.fault != "" {
			return nil, []string{c.fault}
		}
		if fa.Handed == nil {
			return nil, []string{"the adapter reads no caller refusal"}
		}
		p := fa.Handed(c.Method, c.Handed)
		p.Caller, p.Handed, p.Method = c.Side, c.Handed, c.Method
		return &p, nil
	}
	// A type may be the library's refusal of several kinds, as one type of one library serves a
	// syntax refusal and a constraint: the kind is the one the adapter reads it as, of those.
	var stated []Kind
	for _, k := range kinds {
		if t := fa.RefusalTypes[k]; t != nil && reflect.TypeOf(err) == t {
			stated = append(stated, k)
		}
	}
	if len(stated) == 0 {
		return nil, nil
	}
	p, ok := h.adapter.Refusal(err)
	if !ok {
		return nil, []string{fmt.Sprintf("the adapter reads no refusal of its type %T", err)}
	}
	var faults []string
	kind := p.Kind
	if !slices.Contains(stated, kind) {
		kind = stated[0]
		faults = append(faults, fmt.Sprintf("the adapter reads a %T as %s, and the adapter states it of %v", err, p.Kind, stated))
	}
	faults = append(faults, h.methodFaults(reflect.TypeOf(err))...)
	faults = append(faults, h.wrappedFaults(err, 0)...)
	if path := pkgPath(err); path != h.libraryPath() {
		faults = append(faults, fmt.Sprintf("the refusal %T is of %s, no package of the library", err, path))
	}
	p.Kind = kind
	return &p, faults
}

func pkgPath(v any) string {
	t := reflect.TypeOf(v)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.PkgPath()
}

// unwrapped is the errors an error holds inside it, by an Unwrap of one or of several.
func unwrapped(err error) []error {
	var out []error
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		out = e.Unwrap()
	case interface{ Unwrap() error }:
		out = []error{e.Unwrap()}
	}
	return slices.DeleteFunc(out, func(e error) bool { return e == nil })
}

// seeThrough is the methods by which errors.Is, errors.As and errors.Unwrap see into an error.
var seeThrough = []string{"Unwrap", "Is", "As"}

// methodFaults is each method of a refusal's type by which errors.Is, errors.As or errors.Unwrap
// see into it or match another error, by reflection: an Unwrap of either form where the adapter
// does not state (Wraps) what the type may hold, and an Is or an As always.
func (h *Hub) methodFaults(t reflect.Type) []string {
	var faults []string
	for _, name := range seeThrough {
		if _, ok := t.MethodByName(name); !ok || (name == "Unwrap" && len(h.adapter.Wraps[t]) > 0) {
			continue
		}
		faults = append(faults, fmt.Sprintf("the refusal %s has a method %s, by which errors.Is and errors.As see into it, and the adapter does not state what it may hold", t, name))
	}
	return faults
}

// The depth of refusals inside refusals the reader follows.
const wrapDepth = 8

// wrappedFaults holds each error a library's refusal holds inside it: of a type the adapter states
// the refusal's type may hold, of the library's package, read by the adapter's Refusal, and holding
// in turn only what the adapter states. Any other error inside it is a fault. What each holds of
// the input is held of the whole refusal, which the walk of leakFaults reads through.
func (h *Hub) wrappedFaults(err error, depth int) []string {
	var faults []string
	for _, inner := range unwrapped(err) {
		outer, it := reflect.TypeOf(err), reflect.TypeOf(inner)
		switch {
		case !slices.Contains(h.adapter.Wraps[outer], it):
			faults = append(faults, fmt.Sprintf("the refusal %T holds an error inside it, a %T, which the adapter does not state it may", err, inner))
			continue
		case depth >= wrapDepth:
			faults = append(faults, fmt.Sprintf("the refusal %T holds refusals inside it deeper than %d", err, wrapDepth))
			continue
		}
		h.tally.wrapped[outer.String()+" holds a "+it.String()]++
		faults = append(faults, h.methodFaults(it)...)
		if path := pkgPath(inner); path != h.libraryPath() {
			faults = append(faults, fmt.Sprintf("the refusal %T inside a %T is of %s, no package of the library", inner, err, path))
		}
		if _, ok := h.adapter.Refusal(inner); !ok {
			faults = append(faults, fmt.Sprintf("the adapter reads no refusal of its type %T, which a %T holds inside it", inner, err))
		}
		faults = append(faults, h.wrappedFaults(inner, depth+1)...)
	}
	return faults
}

// sameFigure says whether a figure a refusal holds is one the contract allows: a number of any
// Go type, an integer or a float, compared exactly by its value, or another value by equality.
func sameFigure(held, want any) bool {
	if a, ok := asRat(held); ok {
		b, ok := asRat(want)
		return ok && a.Cmp(b) == 0
	}
	return reflect.DeepEqual(held, want)
}

// asRat is a number's exact value: of an integer, a finite float, a *big.Int, *big.Float or
// *big.Rat; false of anything else.
func asRat(v any) (*big.Rat, bool) {
	if n, ok := asBig(v); ok {
		return new(big.Rat).SetInt(n), true
	}
	switch x := v.(type) {
	case *big.Rat:
		return x, x != nil
	case *big.Float:
		if x == nil || x.IsInf() {
			return nil, false
		}
		r, _ := x.Rat(nil)
		return r, true
	}
	r := reflect.ValueOf(v)
	if r.Kind() == reflect.Float32 || r.Kind() == reflect.Float64 {
		q := new(big.Rat).SetFloat64(r.Float())
		return q, q != nil
	}
	return nil, false
}

func asBig(v any) (*big.Int, bool) {
	switch x := v.(type) {
	case *big.Int:
		return x, true
	case nil, bool:
		return nil, false
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return big.NewInt(r.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return new(big.Int).SetUint64(r.Uint()), true
	}
	return nil, false
}

// handedWant is what a caller refusal must have been handed: of each key its value, and whether
// a string is compared by identity.
type handedWant struct {
	values   map[string]any
	identity map[string]bool
}

// untextedWrites are the methods of a write's caller refusal handed no text (the shape): a length
// is handed the format, the constraint, the count and the bound; a value that cannot be written,
// the format and the reason.
var untextedWrites = []string{"Length", "Unwritable"}

// requiredHanded is the keys a caller refusal must be handed, as the shape names them.
func requiredHanded(side, method string) []string {
	if side == "read" {
		return []string{"text", "from", "to", "f"}
	}
	if slices.Contains(untextedWrites, method) {
		return []string{"f"}
	}
	return []string{"text", "f"}
}

func sameString(a, b string) bool {
	return len(a) == len(b) && (len(a) == 0 || unsafe.StringData(a) == unsafe.StringData(b))
}

// refusalDiffers is what differs between the port's refusal and the one the contract asks.
// boundUnheld counts a refusal that holds a bound, or a caller's refusal handed one, where no
// option, no default and no table of the README gives its figure, as a figure the library takes
// from the value or one the adapter states no value of: it is not held, and is listed under NOT
// HELD. A refusal that holds no bound is listed nowhere.
func (h *Hub) boundUnheld(c *Case, p *PortRefusal, e expected) {
	_, handed := p.Handed["bound"]
	switch {
	case e.bounds != nil || p.Kind != e.kind || (p.Bound == nil && !handed):
	case e.unheld != "":
		h.tally.unjudged(e.unheld)
	default:
		h.tally.unjudged(fmt.Sprintf("%s: {n} refusals of %s hold a bound that no option and no table of the README gives, which is not held", c.Format, p.Name))
	}
}

func refusalDiffers(p *PortRefusal, e expected, caller string, index func(int) (int, error), handed *handedWant) string {
	named := p.Name == e.name
	if p.Kind == KindConstraint || p.Kind == KindLimit {
		named = namesConstraint(p.Name, e.name)
	}
	if p.Kind != e.kind || !named {
		return "another kind or name"
	}
	if p.Caller != caller {
		switch {
		case caller == "":
			return "the reader's caller refusal, and not the library's"
		case p.Caller == "":
			return "the library's refusal, and not the reader's caller refusal"
		}
		return fmt.Sprintf("the reader's caller refusal of a %s, and not of a %s", p.Caller, caller)
	}
	if b, ok := p.Handed["bound"]; ok && p.Caller != "" && e.bounds != nil && !slices.ContainsFunc(e.bounds, func(w any) bool { return sameFigure(b, w) }) {
		return fmt.Sprintf("the caller refusal was handed the bound %v", answerText(b))
	}
	if handed != nil && p.Caller != "" {
		for _, key := range requiredHanded(p.Caller, p.Method) {
			if _, ok := p.Handed[key]; !ok {
				return fmt.Sprintf("the caller refusal %s was handed no %s", p.Method, key)
			}
		}
		for _, key := range sortedKeys(handed.values) {
			got, ok := p.Handed[key]
			if !ok {
				continue
			}
			want := handed.values[key]
			same := reflect.DeepEqual(got, want)
			if s, isString := got.(string); isString && handed.identity[key] {
				w, _ := want.(string)
				same = sameString(s, w)
			} else if key == "f" {
				same = got == want
			}
			if !same {
				return fmt.Sprintf("the caller refusal was handed another %s, %s", key, answerText(got))
			}
		}
	}
	if e.index == noIndex && p.Index >= 0 {
		return "an index, where the refusal names no position"
	}
	if e.index >= 0 {
		if p.Index < 0 {
			return "no index"
		}
		at := p.Index
		if index != nil {
			var err error
			if at, err = index(p.Index); err != nil {
				return "an index at no place: " + err.Error()
			}
		}
		if at != e.index {
			return fmt.Sprintf("the index %d", at)
		}
	}
	switch rule := e.count; rule.kind {
	case "absent":
		if p.Count >= 0 {
			return "a count, where the refusal holds none"
		}
	case "is":
		if p.Count != rule.is {
			return fmt.Sprintf("the count %d", p.Count)
		}
	case "breaks":
		if p.Count < 0 || !breaks(rule.length, rule.bound, p.Count) {
			return fmt.Sprintf("the count %d, which breaks no %s of %d", p.Count, rule.length, rule.bound)
		}
	}
	if p.Bound == nil && e.boundRequired && len(e.bounds) > 0 {
		return fmt.Sprintf("no bound, where the bound is %v", e.bounds[0])
	}
	if p.Bound != nil && e.bounds != nil && !slices.ContainsFunc(e.bounds, func(b any) bool { return sameFigure(p.Bound, b) }) {
		return fmt.Sprintf("the bound %v", p.Bound)
	}
	return ""
}

// ── a refusal holds nothing of the input ────────────────────────────────────────────────────

// A source is what the caller gave that a refusal must not hold: each text whole with what it
// is, the octets whole and in part, and the caller's own memory, which no field may point into.
type source struct {
	texts    [][2]string
	octets   [][]byte
	memory   []memory
	fixedRun func(run string) bool
	// Texts held whole and by their octets, and by no run of their code points: the text a write
	// writes, or would, which the reader spells and the caller does not give.
	wholes [][2]string
}

// A memory is a span of the caller's own memory: a string's or an array's.
type memory struct {
	start, end uintptr
	what       string
}

func memoryOfString(s, what string) memory {
	p := uintptr(unsafe.Pointer(unsafe.StringData(s)))
	return memory{p, p + uintptr(len(s)), what}
}

func memoryOfBytes(b []byte, what string) memory {
	b = b[:cap(b)]
	p := uintptr(unsafe.Pointer(unsafe.SliceData(b)))
	return memory{p, p + uintptr(len(b)), what}
}

// input is what a refusal must not hold: the characters outside printable ASCII of each text,
// each whole text of three code points or more, and each run of three code points of each text,
// in any string; each run of three octets of what the caller gave, in octets or integers; and the
// caller's memory. The figures it may write whole, the bound and the count and the options set,
// are taken out of a string before its runs are looked for.
type input struct {
	wholes     [][2]string
	characters []rune
	stated     string
	figures    map[string]bool
	exempt     []string
	windows    [][2]string
	hexRuns    []string
	runs       map[string]bool
	octets     map[string]bool
	codePoints map[string]bool
	memory     []memory
	// Whether a run of the input that a refusal's words hold is of the library's own words, and
	// no copy of the input (movesBy, aroundMoves); nil where no run is.
	fixedRun func(run string) bool
}

// fixed says whether a run of the input that a refusal's words hold is of the library's own words,
// and no copy of the input (fixedRun).
func (in input) fixed(run string) bool {
	return in.fixedRun != nil && in.fixedRun(run)
}

func windows[T any](s []T, size int) [][]T {
	var out [][]T
	for at := 0; at+size <= len(s); at++ {
		out = append(out, s[at:at+size])
	}
	return out
}

func (h *Hub) inputOf(c *Case, p *PortRefusal, src source) input {
	in := input{figures: map[string]bool{}, runs: map[string]bool{}, octets: map[string]bool{},
		codePoints: map[string]bool{}, memory: src.memory, fixedRun: src.fixedRun}
	seen := map[rune]bool{}
	for _, t := range append(slices.Clone(src.texts), src.wholes...) {
		for _, r := range t[0] {
			if (r < 0x20 || r > 0x7E) && !seen[r] {
				seen[r] = true
				in.characters = append(in.characters, r)
			}
		}
	}
	slices.Sort(in.characters)
	in.stated = layout(anyOrEmpty(c.Options), nil)
	for _, held := range []any{p.Bound, p.Count} {
		if n, ok := asBig(held); ok {
			in.figures[n.String()] = true
		}
	}
	if h.readme != nil {
		for _, row := range h.readme.limits {
			if row.low != nil && (row.refusal == p.Name || namesConstraint(p.Name, row.refusal)) {
				in.figures[row.low.String()], in.figures[row.high.String()] = true, true
			}
		}
		for _, length := range lengthNames {
			if namesConstraint(p.Name, length) {
				if b, ok := h.readme.lengthBound(c.Format, c.Options, length); ok {
					in.figures[strconv.FormatInt(b, 10)] = true
				}
				if b, ok := h.readme.lengthCeiling(c.Format, c.Options); ok {
					in.figures[strconv.FormatInt(b, 10)] = true
				}
			}
		}
	}
	octets := slices.Clone(src.octets)
	for _, t := range append(slices.Clone(src.texts), src.wholes...) {
		octets = append(octets, []byte(t[0]))
	}
	seenWhole := map[string]bool{}
	add := func(text, what string) {
		if utf8.RuneCountInString(text) >= 3 && !seenWhole[text] {
			seenWhole[text] = true
			in.wholes = append(in.wholes, [2]string{text, what})
		}
	}
	for _, t := range append(slices.Clone(src.texts), src.wholes...) {
		add(t[0], t[1])
	}
	for _, o := range src.octets {
		add(string(o), "the octets the caller gave")
	}
	for _, o := range octets {
		if len(o) > 0 {
			in.octets[string(o)] = true
		}
		for _, w := range windows(o, 3) {
			if !in.runs[string(w)] {
				in.hexRuns = append(in.hexRuns, fmt.Sprintf("%x", w), fmt.Sprintf("%X", w))
			}
			in.runs[string(w)] = true
		}
	}
	for _, t := range src.texts {
		for _, w := range windows([]rune(t[0]), 3) {
			if !in.codePoints[string(w)] {
				in.windows = append(in.windows, [2]string{string(w), t[1]})
			}
			in.codePoints[string(w)] = true
		}
	}
	exempt := map[string]bool{}
	for f := range in.figures {
		exempt[f] = true
	}
	if p.Bound != nil {
		exempt[fmt.Sprint(p.Bound)] = true
	}
	for _, n := range []int64{int64(p.Index), p.Count} {
		if n >= 0 {
			exempt[strconv.FormatInt(n, 10)] = true
		}
	}
	for _, v := range c.Options {
		switch x := v.(type) {
		case string:
			exempt[x] = true
		case int64:
			exempt[strconv.FormatInt(x, 10)] = true
		}
	}
	delete(exempt, "")
	in.exempt = sortedKeys(exempt)
	// The longest first, so that a figure is not cut by one it holds.
	slices.SortStableFunc(in.exempt, func(a, b string) int { return len(b) - len(a) })
	return in
}

// escapes is the forms a character takes in Go's quoting.
func escapes(r rune) []string {
	out := []string{string(r)}
	q := strconv.QuoteRuneToASCII(r)
	out = append(out, q[1:len(q)-1])
	if r < 0x10000 {
		out = append(out, fmt.Sprintf(`\u%04x`, r), fmt.Sprintf(`\u%04X`, r))
	} else {
		out = append(out, fmt.Sprintf(`\U%08x`, r), fmt.Sprintf(`\U%08X`, r))
	}
	return out
}

var pointerText = regexp.MustCompile(`0x[0-9a-f]+`)

func wordsFaults(what, words string, given input, invariant bool) []string {
	var faults []string
	for _, r := range given.characters {
		if strings.ContainsRune(given.stated, r) {
			continue
		}
		if slices.ContainsFunc(escapes(r), func(e string) bool { return strings.Contains(words, e) }) {
			faults = append(faults, what+" holds a character of the input outside printable ASCII")
			break
		}
	}
	for _, w := range given.wholes {
		text := w[0]
		q, a := strconv.Quote(text), strconv.QuoteToASCII(text)
		forms := []string{text, q[1 : len(q)-1], a[1 : len(a)-1], fmt.Sprintf("%x", text)}
		if !slices.ContainsFunc(forms, func(f string) bool { return strings.Contains(words, f) }) || given.figures[text] {
			continue
		}
		if strings.Contains(given.stated, text) && invariant || given.fixed(text) {
			continue
		}
		faults = append(faults, what+" holds "+w[1])
	}
	// An address fmt writes of a pointer is of no input, and may spell a run of base16 digits.
	rest := pointerText.ReplaceAllString(words, "\x00")
	for _, f := range given.exempt {
		rest = strings.ReplaceAll(rest, f, "\x00")
	}
	for _, w := range given.windows {
		if strings.Contains(rest, w[0]) && !given.fixed(w[0]) {
			faults = append(faults, what+" holds a run of three code points of "+w[1])
			break
		}
	}
	for _, w := range given.hexRuns {
		if strings.Contains(rest, w) {
			faults = append(faults, what+" holds a run of three octets of the input in base16")
			break
		}
	}
	for _, o := range sortedKeys(given.octets) {
		if utf8.ValidString(o) || len(o) < 3 {
			continue
		}
		// Octets that are no UTF-8, as a quotation writes them.
		if strings.Contains(words, fmt.Sprintf("%q", o)[1:len(fmt.Sprintf("%q", o))-1]) {
			faults = append(faults, what+" holds the octets the caller gave")
			break
		}
	}
	return faults
}

const walkDepth, walkBound = 24, 4096

func (m memory) holds(p uintptr, n int) bool {
	return n > 0 && p < m.end && p+uintptr(n) > m.start
}

// heldFaults is what every value a refusal holds holds of the input, found by reflection to a
// depth of walkDepth, unexported fields among them: a string or a []byte that is the caller's own
// memory; octets that are, or hold a run of three of, what the caller gave; a slice of integers
// that spells such a run, as octets or as code points; and of a string, its words (wordsFaults).
func (h *Hub) heldFaults(what string, root reflect.Value, given input, invariant bool) []string {
	var faults []string
	seen := map[uintptr]bool{}
	var walk func(at string, v reflect.Value, depth int)
	walk = func(at string, v reflect.Value, depth int) {
		if !v.IsValid() {
			return
		}
		if depth > walkDepth {
			h.tally.deep[at]++
			return
		}
		switch v.Kind() {
		case reflect.Interface:
			walk(at, v.Elem(), depth)
		case reflect.Pointer:
			if v.IsNil() || seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
			walk(at, v.Elem(), depth+1)
		case reflect.String:
			s := v.String()
			if len(s) >= 3 {
				p := uintptr(unsafe.Pointer(unsafe.StringData(s)))
				for _, m := range given.memory {
					if m.holds(p, len(s)) {
						faults = append(faults, fmt.Sprintf("%s is %s itself, the caller's own memory", at, m.what))
					}
				}
			}
			faults = append(faults, wordsFaults(at, s, given, invariant)...)
		case reflect.Struct:
			for i := range v.NumField() {
				walk(at+"."+v.Type().Field(i).Name, v.Field(i), depth+1)
			}
		case reflect.Map:
			iter := v.MapRange()
			n := 0
			for iter.Next() {
				if n++; n > walkBound {
					h.tally.cut[fmt.Sprintf("a %s at %s", v.Type(), at)]++
					break
				}
				walk(at+"[key]", iter.Key(), depth+1)
				walk(at+"[value]", iter.Value(), depth+1)
			}
		case reflect.Slice, reflect.Array:
			if v.Kind() == reflect.Slice && v.IsNil() {
				return
			}
			n := v.Len()
			if n > walkBound {
				h.tally.cut[fmt.Sprintf("a %s at %s", v.Type(), at)]++
				n = walkBound
			}
			elem := v.Type().Elem().Kind()
			if v.Kind() == reflect.Slice && n >= 3 {
				p := v.Pointer()
				size := n * int(v.Type().Elem().Size())
				for _, m := range given.memory {
					if m.holds(p, size) {
						faults = append(faults, fmt.Sprintf("%s is %s itself, the caller's own memory", at, m.what))
					}
				}
			}
			if elem == reflect.Uint8 {
				octets := make([]byte, n)
				for i := range n {
					octets[i] = byte(v.Index(i).Uint())
				}
				if given.octets[string(octets)] || slices.ContainsFunc(windows(octets, 3), func(w []byte) bool { return given.runs[string(w)] }) {
					faults = append(faults, fmt.Sprintf("%s holds octets of the input", at))
				}
				return
			}
			if n >= 3 && (elem >= reflect.Int && elem <= reflect.Uint64) {
				ints := make([]int64, n)
				for i := range n {
					e := v.Index(i)
					if elem >= reflect.Uint {
						ints[i] = int64(e.Uint())
					} else {
						ints[i] = e.Int()
					}
				}
				for _, w := range windows(ints, 3) {
					octets, runes := []byte{}, []rune{}
					small := true
					for _, x := range w {
						small = small && x >= 0 && x <= 0xFF
						octets = append(octets, byte(x))
						runes = append(runes, rune(x))
					}
					if small && given.runs[string(octets)] {
						faults = append(faults, fmt.Sprintf("%s holds a run of the input's octets as integers", at))
						return
					}
					if given.codePoints[string(runes)] {
						faults = append(faults, fmt.Sprintf("%s holds a run of the input's code points as integers", at))
						return
					}
				}
				return
			}
			for i := range n {
				walk(fmt.Sprintf("%s[%d]", at, i), v.Index(i), depth+1)
			}
		}
	}
	walk(what, root, 0)
	return faults
}

// leakFaults is what the library's refusal holds of the input, each a fault: its Error() and
// each of fmt's forms of it, of words that hold a character of the input outside printable ASCII
// or a whole text of it; every value it holds, found by reflection (heldFaults); an error inside
// it; and a message that changes where the text is altered and the refusal is not.
func (h *Hub) leakFaults(fa *FormatAdapter, c *Case, name string, err error, p *PortRefusal, src source, again func() *outcome) []string {
	var faults []string
	said := func(what string) { faults = append(faults, name+"'s refusal "+what) }
	message := ""
	if e := capture(func() { message = err.Error() }); e != nil {
		said("Error() " + e.Error())
		return faults
	}
	invariant := false
	if again != nil {
		if other := again(); other != nil {
			if e := other.err(); e != nil {
				op, _ := h.portRefusal(fa, e)
				same := op != nil && op.Kind == p.Kind && op.Name == p.Name && op.Index == p.Index &&
					op.Count == p.Count && reflect.DeepEqual(op.Bound, p.Bound)
				if same {
					if e.Error() != message {
						said("message changes with the text where the refusal does not")
					} else {
						invariant = true
					}
				}
			}
		}
	}
	given := h.inputOf(c, p, src)
	for _, form := range [][2]string{{"Error()", message}, {"%v", fmt.Sprintf("%v", err)},
		{"%+v", fmt.Sprintf("%+v", err)}, {"%#v", fmt.Sprintf("%#v", err)}, {"%s", fmt.Sprintf("%s", err)}} {
		for _, f := range wordsFaults(form[0], form[1], given, invariant) {
			said(f)
		}
	}
	for _, f := range h.heldFaults("the error", reflect.ValueOf(err), given, invariant) {
		said(f)
	}
	return slices.Compact(faults)
}

// readText is a read of another text, whole, as the read r of the form g by the format a reads
// the case, untallied.
func (h *Hub) readText(r Read, g given, a asked, c *Case, text string) *outcome {
	h.tally.on = false
	defer func() { h.tally.on = true }()
	member, fn := r.member(g)
	args := r.args(given{str: text, from: -1, to: -1}, &Calls{}, c.Options)
	var o outcome
	if fn != nil && a.f == nil {
		o = invoke(reflect.ValueOf(fn), args)
	} else if fn != nil {
		o = invoke(reflect.ValueOf(fn), append([]any{r.receiver(a.f)}, args...))
	} else {
		o = h.quietly(a.f, member, args...)
	}
	return &o
}

// continuesHeld reads an accepted text again whole with the adapter's Continues before it and
// after it, each alone, and counts each side whose answer changes, a refusal or another value:
// a format whose reads no such text changes on a side does not read the characters, and they
// cannot show a read that strays past its range (continuesUnseen). Once both sides have changed
// an answer, no more is read.
func (h *Hub) continuesHeld(fa *FormatAdapter, c *Case, r Read, g given, a asked, value any) {
	if g.kind != formString || a.name != factoryName(fa) || c.HasOctets || !r.hasForm(FormRange) || !h.tally.on {
		return
	}
	seen := h.tally.continued[c.Format]
	if seen == nil {
		seen = &[3]int{}
		h.tally.continued[c.Format] = seen
	}
	if seen[1] > 0 && seen[2] > 0 {
		return
	}
	seen[0]++
	for side, text := range []string{fa.Continues[0] + string(c.Input), string(c.Input) + fa.Continues[1]} {
		o := h.readText(r, g, a, c, text)
		if o.failed() || o.err() != nil || !reflect.DeepEqual(o.first(), value) {
			seen[side+1]++
		}
	}
}

// movedPart is a part with each ASCII digit and letter moved to the next of its kind, and the rest
// kept, as alteredText moves one.
func movedPart(part string) string {
	var b strings.Builder
	for _, r := range part {
		switch {
		case r == '9':
			r = '0'
		case r == 'z':
			r = 'a'
		case r == 'Z':
			r = 'A'
		case r < 0x80 && (unicode.IsDigit(r) || unicode.IsLetter(r)):
			r++
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hiddenFaults holds a refusal to the parts of the input the adapter names (HiddenParts): the
// text read again with each part moved (movedPart) must, where its refusal is the same of kind,
// name, index, count and bound, give the same words, in Error(), in fmt's %v and %+v and in each
// string the refusal holds, since they may hold nothing else of the input. Where the refusal is
// another, or no part can be moved, nothing is held, and the read is counted under NOT HELD.
func (h *Hub) hiddenFaults(fa *FormatAdapter, c *Case, name string, err error, p *PortRefusal, reread func(string) *outcome) []string {
	text := string(c.Input)
	var parts []string
	for _, part := range fa.HiddenParts(c) {
		if part != "" && strings.Contains(text, part) && !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	slices.SortStableFunc(parts, func(a, b string) int { return len(b) - len(a) })
	altered := text
	for _, part := range parts {
		altered = strings.ReplaceAll(altered, part, movedPart(part))
	}
	if altered == text {
		h.tally.unjudged(fmt.Sprintf("%s: the parts of the input the adapter names, in {n} reads whose refusal holds them, could not be moved, and are not held", c.Format))
		return nil
	}
	other := reread(altered).err()
	var op *PortRefusal
	if other != nil {
		op, _ = h.portRefusal(fa, other)
	}
	if op == nil || op.Kind != p.Kind || op.Name != p.Name || op.Index != p.Index || op.Count != p.Count || !reflect.DeepEqual(op.Bound, p.Bound) {
		h.tally.unjudged(fmt.Sprintf("%s: the parts of the input the adapter names, in {n} reads whose refusal changes where they are moved, are not held", c.Format))
		return nil
	}
	if !slices.Equal(wordsOfRefusal(err), wordsOfRefusal(other)) {
		return []string{name + "'s refusal changes with a part of the input the adapter names"}
	}
	return nil
}

// wordsOfRefusal is a refusal's words: Error(), fmt's %v and %+v, and each string it holds, found
// by reflection as heldFaults finds them.
func wordsOfRefusal(err error) []string {
	words := []string{err.Error(), fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err)}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value, depth int)
	walk = func(v reflect.Value, depth int) {
		if !v.IsValid() || depth > walkDepth {
			return
		}
		switch v.Kind() {
		case reflect.Interface:
			walk(v.Elem(), depth)
		case reflect.Pointer:
			if !v.IsNil() && !seen[v.Pointer()] {
				seen[v.Pointer()] = true
				walk(v.Elem(), depth+1)
			}
		case reflect.String:
			words = append(words, v.String())
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i), depth+1)
			}
		case reflect.Slice, reflect.Array:
			for i := range min(v.Len(), walkBound) {
				walk(v.Index(i), depth+1)
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				walk(k, depth+1)
				walk(v.MapIndex(k), depth+1)
			}
		}
	}
	walk(reflect.ValueOf(err), 0)
	return words
}

// base16Octets is the octets a string of a value spells in base16, as a case writes octets: an
// even count of base16 digits, at least six, of one case.
func base16Octets(s string) ([]byte, bool) {
	if len(s) < 6 || len(s)%2 != 0 || (strings.ToLower(s) != s && strings.ToUpper(s) != s) {
		return nil, false
	}
	o, err := hex.DecodeString(s)
	return o, err == nil
}

// alteredText is text with its last code point, past index, an ASCII digit or letter, moved to
// the next of its kind, where a refusal at index does not look; false where there is none.
func alteredText(text []rune, index int) ([]rune, bool) {
	if len(text) == 0 || (index >= 0 && len(text)-1 <= index) {
		return nil, false
	}
	last := text[len(text)-1]
	var moved rune
	switch {
	case last == '9':
		moved = '0'
	case last == 'z':
		moved = 'a'
	case last == 'Z':
		moved = 'A'
	case last < 0x80 && (last >= '0' && last <= '9' || last >= 'a' && last <= 'z' || last >= 'A' && last <= 'Z'):
		moved = last + 1
	default:
		return nil, false
	}
	return append(slices.Clone(text[:len(text)-1]), moved), true
}

// ── the forms of a text ─────────────────────────────────────────────────────────────────────

// A given is one form a read is given the case's text in: its kind; a string or a []byte; the
// range, or -1 for the whole; the map of a port's index into what it was given to the case's
// index; and the text read, which a refusal must not hold.
type given struct {
	kind     string
	str      string
	octets   []byte
	isOctets bool
	from, to int
	index    func(int) (int, error)
	asGiven  string
	// The array the octets are of, to be overwritten after the read, and what it held.
	array, orig []byte
}

func (g given) ranged() bool { return g.from >= 0 }

// The forms, by the names the tally gives them.
const (
	formString     = "a string"
	formNoUTF8     = "among no UTF-8"
	formPastFFFF   = "among characters past U+FFFF"
	formReads      = "among what it reads"
	formBytes      = "whole"
	formRoom       = "with room past it"
	formCut        = "cut at its end"
	formOctetsNone = "among octets of no UTF-8"
)

// within is a port's index within what it read, less the range's start.
func within(at, start, length int) (int, error) {
	if at < start || at > start+length {
		return 0, fmt.Errorf("the port's index %d is outside %d to %d", at, start, start+length)
	}
	return at - start, nil
}

// codePointOfOctet is the code-point index of the octet index at of text's UTF-8, which stands
// before a character or at the end.
func codePointOfOctet(text string, at int) (int, error) {
	if at > len(text) || at < 0 {
		return 0, fmt.Errorf("the octet index %d is past the text's %d octets", at, len(text))
	}
	if at < len(text) && !utf8.RuneStart(text[at]) {
		return 0, fmt.Errorf("the octet index %d is inside a character", at)
	}
	return utf8.RuneCountInString(text[:at]), nil
}

// givens is each form each read of a case is given its text in: a string whole, and a range of
// one among no UTF-8 and characters past U+FFFF, the octets of no UTF-8 next to the range and
// then the characters, and among characters the format reads; and its
// octets whole, in a range among octets of no UTF-8, among characters the format reads, with room
// past their end that holds such characters, and cut at their end. The octets of a case are read
// as a string too, which in Go holds any octets.
func givens(c *Case, fa *FormatAdapter) []given {
	if c.InputLone || (!c.HasInput && !c.HasOctets) {
		return nil
	}
	text := string(c.Input)
	toCase := func(start, length int) func(int) (int, error) {
		return func(at int) (int, error) {
			local, err := within(at, start, length)
			if err != nil || c.HasOctets {
				return local, err
			}
			return codePointOfOctet(text, local)
		}
	}
	if c.HasOctets {
		text = string(c.Octets)
	}
	ranged := fa.RangedCase == nil || fa.RangedCase(c)
	n := len(text)
	out := []given{{kind: formString, str: text, from: -1, to: -1, index: toCase(0, n), asGiven: text}}
	if ranged {
		for _, sides := range []struct {
			kind          string
			before, after string
		}{{formNoUTF8, fa.Around[0], fa.Around[1]}, {formPastFFFF, pastFFFFLast(fa.Around[0]), pastFFFFFirst(fa.Around[1])},
			{formReads, fa.Continues[0], fa.Continues[1]}} {
			larger := sides.before + text + sides.after
			start := len(sides.before)
			out = append(out, given{kind: sides.kind, str: larger, from: start, to: start + n,
				index: toCase(start, n), asGiven: text})
		}
	}
	whole := []byte(text)
	whole = whole[:len(whole):len(whole)]
	out = append(out, given{kind: formBytes, octets: whole, isOctets: true, from: 0, to: n,
		index: toCase(0, n), asGiven: text, array: whole, orig: slices.Clone(whole)})
	if ranged {
		for _, sides := range []struct {
			kind          string
			before, after []byte
		}{{formOctetsNone, fa.AroundOctets[0], fa.AroundOctets[1]},
			{formReads, []byte(fa.Continues[0]), []byte(fa.Continues[1])}} {
			larger := slices.Concat(sides.before, whole, sides.after)
			start := len(sides.before)
			out = append(out, given{kind: sides.kind, octets: larger, isOctets: true, from: start,
				to: start + n, index: toCase(start, n), asGiven: text, array: larger, orig: slices.Clone(larger)})
		}
		before, after := []byte(fa.Continues[0]), []byte(fa.Continues[1])
		larger := slices.Concat(before, whole, after)
		start := len(before)
		out = append(out, given{kind: formRoom, octets: larger[:start+n], isOctets: true, from: start,
			to: start + n, index: toCase(start, n), asGiven: text, array: larger, orig: slices.Clone(larger)})
		cut := slices.Concat(before, whole, after)
		out = append(out, given{kind: formCut, octets: cut[: start+n : start+n], isOctets: true,
			from: start, to: start + n, index: toCase(start, n), asGiven: text, array: cut, orig: slices.Clone(cut)})
	}
	return out
}

// formFault says whether a form is what it says: holding the case's text, with surroundings of
// the kind it names on each side.
func formFault(g given, c *Case) string {
	want := string(c.Input)
	if c.HasOctets {
		want = string(c.Octets)
	}
	held := g.str
	if g.isOctets {
		held = string(g.octets)
	}
	part := held
	if g.ranged() {
		if g.to > len(held) {
			return "the form " + g.kind + " has a range past its text"
		}
		part = held[g.from:g.to]
	}
	if part != want {
		return "the form " + g.kind + " holds another text"
	}
	if !g.ranged() || g.kind == formBytes {
		return ""
	}
	full := held
	if g.isOctets {
		full = string(g.octets[:cap(g.octets)])
	}
	before, after := full[:g.from], full[g.to:]
	switch {
	case g.kind == formCut:
		if cap(g.octets) != g.to || len(before) == 0 {
			return "the form " + g.kind + " is not cut at its end"
		}
	case len(before) == 0 || len(after) == 0:
		return "the form " + g.kind + " has nothing on a side of its range"
	case g.kind == formNoUTF8 && (!illFormedAt(before, true) || !illFormedAt(after, false) || !slices.ContainsFunc([]rune(before+after), func(r rune) bool { return r > 0xFFFF })):
		return "the form " + g.kind + " is not among no UTF-8 next to its range and characters past U+FFFF"
	case g.kind == formPastFFFF && (!pastFFFFAt(before, true) || !pastFFFFAt(after, false)):
		return "the form " + g.kind + " has no character past U+FFFF next to its range"
	case g.kind == formOctetsNone && (!neverUTF8(before[len(before)-1]) || !neverUTF8(after[0])):
		return "the form " + g.kind + " has octets about it that may be UTF-8 at an edge"
	}
	return ""
}

// illFormedAt says whether a text ends, or begins, with an octet of no UTF-8; pastFFFFAt, with a
// character past U+FFFF.
func illFormedAt(s string, end bool) bool {
	r, size := utf8.DecodeRuneInString(s)
	if end {
		r, size = utf8.DecodeLastRuneInString(s)
	}
	return r == utf8.RuneError && size == 1
}

func pastFFFFAt(s string, end bool) bool {
	r, _ := utf8.DecodeRuneInString(s)
	if end {
		r, _ = utf8.DecodeLastRuneInString(s)
	}
	return r > 0xFFFF && r != utf8.RuneError
}

// pastFFFFLast is the surroundings before a range with its characters past U+FFFF moved next to
// the range, and pastFFFFFirst the surroundings after it: a read that looks one character past
// its range finds one, as the other form finds an octet of no UTF-8 there.
func pastFFFFLast(s string) string { past, rest := pastFFFFApart(s); return rest + past }

func pastFFFFFirst(s string) string { past, rest := pastFFFFApart(s); return past + rest }

func pastFFFFApart(s string) (string, string) {
	var past, rest strings.Builder
	for at := 0; at < len(s); {
		r, size := utf8.DecodeRuneInString(s[at:])
		if r > 0xFFFF && size == 4 {
			past.WriteString(s[at : at+size])
		} else {
			rest.WriteString(s[at : at+size])
		}
		at += size
	}
	return past.String(), rest.String()
}

// charactersOf is the characters of a text, each octet of no UTF-8 as itself, past U+10FFFF.
func charactersOf(s string) []rune {
	var out []rune
	for at := 0; at < len(s); {
		r, size := utf8.DecodeRuneInString(s[at:])
		if r == utf8.RuneError && size == 1 {
			r = 0x110000 + rune(s[at])
		}
		out = append(out, r)
		at += size
	}
	return out
}

// neverUTF8 says whether an octet is never found in UTF-8 (the Unicode Standard, table 3-7).
func neverUTF8(b byte) bool { return b == 0xC0 || b == 0xC1 || b >= 0xF5 }

// aroundFaults holds the adapter's surroundings of a range, so that a refusal that holds any of
// them is found and a read that strays into them is wrong: of each side, never empty; the
// surroundings of no UTF-8 hold octets that are no UTF-8 and a character past U+FFFF, no octet of
// ASCII and no octet on both sides, and none of a case's input or options; the octets at each
// edge never found in UTF-8; and the characters the format reads, printable ASCII.
func (h *Hub) aroundFaults() []string {
	var faults []string
	for _, name := range sortedKeys(h.adapter.Formats) {
		fa := h.adapter.Formats[name]
		if fa.Listing.NoText {
			continue
		}
		before, after := fa.Around[0], fa.Around[1]
		if before == "" || after == "" {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s is empty on a side", name))
			continue
		}
		if utf8.ValidString(before) || utf8.ValidString(after) {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s is UTF-8 on a side", name))
		}
		if !slices.ContainsFunc([]rune(before), func(r rune) bool { return r > 0xFFFF && r != utf8.RuneError }) ||
			!slices.ContainsFunc([]rune(after), func(r rune) bool { return r > 0xFFFF && r != utf8.RuneError }) {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s holds no character past U+FFFF on a side", name))
		}
		if !illFormedAt(before, true) || !illFormedAt(after, false) {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s has no octet of no UTF-8 next to the range on a side", name))
		}
		if strings.ContainsFunc(before+after, func(r rune) bool { return r < 0x80 }) {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s holds an octet of ASCII", name))
		}
		if slices.ContainsFunc(charactersOf(before), func(r rune) bool { return slices.Contains(charactersOf(after), r) }) {
			faults = append(faults, fmt.Sprintf("the adapter's Around of %s holds a character on both sides", name))
		}
		low, high := fa.AroundOctets[0], fa.AroundOctets[1]
		switch {
		case len(low) == 0 || len(high) == 0:
			faults = append(faults, fmt.Sprintf("the adapter's AroundOctets of %s is empty on a side", name))
		case !neverUTF8(low[len(low)-1]) || !neverUTF8(high[0]):
			faults = append(faults, fmt.Sprintf("the adapter's AroundOctets of %s may be UTF-8 at an edge", name))
		}
		if bytes.ContainsFunc(slices.Concat(low, high), func(r rune) bool { return r < 0x80 }) {
			faults = append(faults, fmt.Sprintf("the adapter's AroundOctets of %s holds an octet of ASCII", name))
		}
		for _, b := range low {
			if bytes.IndexByte(high, b) >= 0 {
				faults = append(faults, fmt.Sprintf("the adapter's AroundOctets of %s holds an octet on both sides", name))
				break
			}
		}
		cb, ca := fa.Continues[0], fa.Continues[1]
		if cb == "" || ca == "" || strings.ContainsFunc(cb+ca, func(r rune) bool { return r < 0x20 || r > 0x7E }) {
			faults = append(faults, fmt.Sprintf("the adapter's Continues of %s is not printable ASCII on each side", name))
		} else if ranged := slices.ContainsFunc(fa.Reads, func(r Read) bool { return r.hasForm(FormRange) }); ranged {
			// Each is a character the format reads: one an accepted text of it holds.
			for _, side := range []string{cb, ca} {
				if !slices.ContainsFunc(h.cases(), func(c *Case) bool {
					return c.Format == name && c.Refused == nil && !c.HasValue && !c.HasOctets && strings.Contains(string(c.Input), side)
				}) {
					faults = append(faults, fmt.Sprintf("the adapter's Continues of %s, %q, is in no text of it a case accepts, and is no character it reads", name, side))
				}
			}
		}
		runs := map[string]bool{}
		for _, side := range [][]byte{low, high, []byte(before), []byte(after)} {
			for _, w := range windows(side, 3) {
				runs[string(w)] = true
			}
		}
		for _, c := range h.cases() {
			if c.Format != name {
				continue
			}
			stated := string(c.Input) + layout(anyOrEmpty(c.Options), nil)
			if slices.ContainsFunc(charactersOf(before+after), func(r rune) bool { return r >= 0x80 && strings.ContainsRune(stated, r) }) {
				faults = append(faults, fmt.Sprintf("the adapter's Around of %s shares a character with %s", name, c.ID))
			}
			octets := []byte(string(c.Input))
			if c.HasOctets {
				octets = c.Octets
			}
			if slices.ContainsFunc(windows(octets, 3), func(w []byte) bool { return runs[string(w)] }) {
				faults = append(faults, fmt.Sprintf("the adapter's surroundings of %s share a run with %s", name, c.ID))
			}
		}
	}
	return faults
}

// ── judging a case ──────────────────────────────────────────────────────────────────────────

// An asked is a format a case is asked of: the name a difference states, the format, whether it
// was made with the reader's caller refusals, and what it is asked: its reads, its writes, or
// both. A format made with one of the reader's caller refusals alone is asked what the other
// refuses, and gives the library's refusal there; whether it is one, alone.
type asked struct {
	name          string
	f             any
	caller        bool
	reads, writes bool
	alone         bool
}

func callersName(fa *FormatAdapter) string {
	return factoryName(fa) + " with the reader's refusals"
}

// The names of the formats made with one of the reader's caller refusals alone: the read's, whose
// writes are asked, and the write's, whose reads are.
func readAloneName(fa *FormatAdapter) string {
	return factoryName(fa) + " with the reader's read refusal alone"
}

func writeAloneName(fa *FormatAdapter) string {
	return factoryName(fa) + " with the reader's write refusal alone"
}

// make is the format of the options, with the library's refusals or the reader's.
func (h *Hub) make(fa *FormatAdapter, options map[string]any, caller bool) (any, error) {
	return h.makeWith(fa, options, caller, caller)
}

// makeWith is the format of the options with the reader's caller refusal of a read, of a write,
// of both or of neither.
func (h *Hub) makeWith(fa *FormatAdapter, options map[string]any, read, write bool) (any, error) {
	var callers *Callers
	if (read || write) && fa.Refusals[0] != nil && !h.plant.callerAsLibrary {
		r, w := fa.Callers(&Caller{side: "read", iface: fa.Refusals[0], params: h.params[fa.Refusals[0]], called: &h.tally.called},
			&Caller{side: "write", iface: fa.Refusals[1], params: h.params[fa.Refusals[1]], called: &h.tally.called})
		for i, v := range []any{r, w} {
			if v == nil || !reflect.TypeOf(v).Implements(fa.Refusals[i]) {
				return nil, fmt.Errorf("the adapter's caller refusal %T is no %s", v, fa.Refusals[i])
			}
		}
		callers = &Callers{}
		if read {
			callers.Read = r
		}
		if write {
			callers.Write = w
		}
	}
	return h.makeFormat(fa, options, callers)
}

// askedFormats is the formats a question is asked of: the one the options make, the standard
// where they set none, the one made with the reader's caller refusals, and the two made with one
// of them alone.
func (h *Hub) askedFormats(fa *FormatAdapter, options map[string]any, out *[]string, standard bool) []asked {
	factory := factoryName(fa)
	made, err := h.make(fa, options, false)
	if err != nil {
		*out = append(*out, fmt.Sprintf("%s refused the options (%v), and the case makes a format", factory, err))
		return nil
	}
	list := []asked{{name: factory, f: made, reads: true, writes: true}}
	if standard && options == nil && fa.StandardName != "" && !h.plant.skip["standard"] {
		list = append(list, asked{name: fa.StandardName, f: fa.Standard, reads: true, writes: true})
	}
	if fa.Refusals[0] == nil || h.plant.skip["callers"] {
		return list
	}
	caller, err := h.make(fa, options, true)
	if err != nil {
		*out = append(*out, fmt.Sprintf("%s: %v", callersName(fa), err))
		return list
	}
	list = append(list, asked{name: callersName(fa), f: caller, caller: true, reads: true, writes: true})
	if h.plant.skip["one caller"] {
		return list
	}
	for _, side := range []struct {
		name        string
		read, write bool
	}{{readAloneName(fa), true, false}, {writeAloneName(fa), false, true}} {
		f, err := h.makeWith(fa, options, side.read, side.write)
		if err != nil {
			*out = append(*out, fmt.Sprintf("%s: %v", side.name, err))
			continue
		}
		list = append(list, asked{name: side.name, f: f, reads: side.write, writes: side.read, alone: true})
	}
	return list
}

// formOf is the form a given is of.
func formOf(g given) Form {
	switch {
	case g.isOctets:
		return FormBytes
	case g.ranged():
		return FormRange
	}
	return FormString
}

// member is the method or function a read is asked by in a form.
func (r Read) member(g given) (string, any) {
	at := formOf(g)
	if r.function() {
		return r.formName(at), r.Func[at]
	}
	return r.Name + formSuffixes[at], nil
}

// receiver is what a read that is a function is called with first: its Receiver of the format,
// where the adapter states one, and the format otherwise.
func (r Read) receiver(f any) any {
	if r.Receiver != nil && f != nil {
		var made any
		if err := capture(func() { made = r.Receiver(f) }); err != nil {
			return noReceiver{fmt.Sprintf("the adapter's Receiver made no receiver of the %T: %v", f, err)}
		}
		return made
	}
	return f
}

// function says whether a read is a function of the package, and no method.
func (r Read) function() bool { return r.Func[0] != nil || r.Func[1] != nil || r.Func[2] != nil }

// hasForm says whether a read has a form: a function where Func gives it, and a method where its
// Forms state it, or state none.
func (r Read) hasForm(f Form) bool {
	if r.function() {
		return r.Func[f] != nil
	}
	return r.Forms == nil || slices.Contains(r.Forms, f)
}

// asks says whether a read is asked of a given: of each form it has, and of its octets alone
// where it takes no range of them.
func (r Read) asks(g given) bool {
	return r.hasForm(formOf(g)) && (!g.isOctets || !r.BytesAlone || g.kind == formBytes)
}

func (r Read) args(g given, calls *Calls, options map[string]any) []any {
	var args []any
	switch {
	case g.isOctets && r.BytesAlone:
		args = []any{g.octets}
	case g.isOctets:
		args = []any{g.octets, g.from, g.to}
	case g.ranged():
		args = []any{g.str, g.from, g.to}
	default:
		args = []any{g.str}
	}
	if r.Options != nil {
		args = append(args, r.Options(options)...)
	}
	if r.Extra != nil {
		args = append(args, r.Extra(calls)...)
	}
	return args
}

// judgeRead holds one read of one form, by one format, to the case.
func (h *Hub) judgeRead(fa *FormatAdapter, c *Case, r Read, g given, a asked, out *[]string) {
	member, fn := r.member(g)
	if h.plant.drop[r.Name] || !r.asks(g) || !a.reads {
		return
	}
	tallied := member + "(" + g.kind + ")"
	name := a.name + "." + tallied
	calls := &Calls{}
	args := r.args(g, calls, c.Options)
	h.tally.called = nil
	h.tally.note("by " + a.name)
	o := h.callEntry(r.receiver(a.f), fn, member, args, tallied)
	if r.Kind != Raising && len(h.tally.called) > 0 {
		*out = append(*out, fmt.Sprintf("%s called the caller's refusal %s, and it calls none", name, h.tally.called[0]))
	}
	if o.failed() {
		*out = append(*out, fmt.Sprintf("%s %s", name, o.panic))
		return
	}
	if h.underNoOption(fa, c, r.Name, name, o, func(std any) outcome {
		return h.callEntry(r.receiver(std), fn, member, r.args(g, &Calls{}, c.Options), tallied)
	}, out) {
		return
	}
	listing := h.formats[c.Format].listing
	refused := c.Refused
	if listing.AnswersWhether {
		refused = nil
	}
	var e *expected
	if refused != nil {
		x := h.readExpected(c, refused)
		e = &x
	}
	switch r.Kind {
	case Raising:
		err := o.err()
		if e != nil && len(calls.Of) > 0 {
			*out = append(*out, name+" called the value function of a text it refused")
		}
		if e == nil {
			if err != nil {
				*out = append(*out, fmt.Sprintf("%s %s, expected accepted", name, described(o)))
			} else {
				h.accepted(fa, c, r, g, name, o.first(), calls, out)
				h.continuesHeld(fa, c, r, g, a, o.first())
			}
			return
		}
		if err == nil {
			*out = append(*out, fmt.Sprintf("%s accepted, expected %s", name, e.text()))
			return
		}
		h.refusedWith(fa, c, r, g, a, name, err, *e, out)
	case Quiet:
		ok, _ := o.results[len(o.results)-1].(bool)
		if e != nil {
			if len(calls.Of) > 0 {
				*out = append(*out, name+" called the value function of a text it refused")
			}
			if ok {
				*out = append(*out, fmt.Sprintf("%s accepted, expected %s", name, e.text()))
			} else if v := reflect.ValueOf(o.first()); v.IsValid() && !v.IsZero() {
				*out = append(*out, fmt.Sprintf("%s refused, and answered %s beside false, not the zero value", name, answerText(o.first())))
			}
		} else if !ok {
			*out = append(*out, name+" refused, expected accepted")
		} else {
			h.accepted(fa, c, r, g, name, o.first(), calls, out)
		}
	case Whether:
		want := e == nil
		if listing.AnswersWhether {
			want = c.Accepted == true
		}
		if got, isBool := o.first().(bool); !isBool || got != want {
			*out = append(*out, fmt.Sprintf("%s answered %s, expected %v", name, answerText(o.first()), want))
		}
	case Plain:
		if e != nil {
			*out = append(*out, fmt.Sprintf("%s answered %s, and refuses nothing, expected %s", name, answerText(o.first()), e.text()))
		} else {
			h.accepted(fa, c, r, g, name, o.first(), calls, out)
		}
	}
}

// answerOf is a read's answer as a case states it.
func (h *Hub) answerOf(fa *FormatAdapter, r Read, v any, calls *Calls) (any, error) {
	if r.Answer != nil {
		return r.Answer(v, calls)
	}
	return h.fieldsOf(fa, v)
}

// accepted holds an accepted read's answer to the case, and of octets, holds that the answer
// stays when the array read is overwritten: no answer keeps the caller's memory.
func (h *Hub) accepted(fa *FormatAdapter, c *Case, r Read, g given, name string, v any, calls *Calls, out *[]string) {
	if !c.HasAccepted {
		return
	}
	want := c.Accepted
	if r.Expected != nil {
		want = r.Expected(c.Accepted, g.asGiven)
	}
	got, err := h.answerOf(fa, r, v, calls)
	if err != nil {
		*out = append(*out, fmt.Sprintf("%s answered what is no answer of the case: %v", name, err))
		return
	}
	got = h.planted("answer of "+name, outcome{results: []any{got}}).first()
	if !sameJSON(got, want) {
		*out = append(*out, fmt.Sprintf("%s read %s, expected %s", name, shown(got), shown(want)))
		return
	}
	if g.array != nil && !h.plant.skip["overwrite"] {
		for i := range g.array[:cap(g.array)] {
			g.array[:cap(g.array)][i] = 0xFF
		}
		again, err := h.answerOf(fa, r, v, calls)
		if err != nil || !sameJSON(again, want) {
			*out = append(*out, fmt.Sprintf("%s answered what changes when the octets read are overwritten", name))
		}
		copy(g.array[:cap(g.array)], g.orig)
	}
}

func (h *Hub) refusedWith(fa *FormatAdapter, c *Case, r Read, g given, a asked, name string, err error, e expected, out *[]string) {
	p, faults := h.portRefusal(fa, err)
	for _, f := range faults {
		*out = append(*out, name+": "+f)
	}
	if p == nil {
		*out = append(*out, fmt.Sprintf("%s refused with a %T, no refusal the adapter states, expected %s", name, err, e.text()))
		return
	}
	from, to := 0, len(g.str)
	text := g.str
	if g.ranged() {
		from, to = g.from, g.to
	}
	want := &handedWant{values: map[string]any{"from": from, "to": to, "f": a.f}, identity: map[string]bool{"text": true}}
	if g.isOctets {
		text = string(g.octets[:g.to])
		want.identity["text"] = false
	}
	want.values["text"] = text
	caller := ""
	if a.caller && r.NoCaller == "" {
		caller = "read"
	}
	h.boundUnheld(c, p, e)
	if d := refusalDiffers(p, e, caller, g.index, want); d != "" {
		*out = append(*out, fmt.Sprintf("%s refused with %s %s: %s, expected %s", name, p.Kind, p.Name, d, e.text()))
	}
	if p.Caller != "" || a.caller || a.alone || h.plant.skip["leaks"] {
		return
	}
	var again func() *outcome
	var reread func(text string) *outcome
	at := noIndex
	if n, ok := c.Refused["index"].(int64); ok {
		at = int(n)
	}
	if g.kind == formString && a.name == factoryName(fa) && !c.HasOctets {
		reread = func(text string) *outcome { return h.readText(r, g, a, c, text) }
		if altered, ok := alteredText(c.Input, at); ok {
			again = func() *outcome { return reread(string(altered)) }
		}
	}
	if g.ranged() && !c.HasOctets && r.hasForm(FormString) && (len(unwrapped(err)) > 0 || len(h.adapter.Wraps) > 0) {
		*out = append(*out, h.innerFaults(r, g, a, c, name, err)...)
	}
	src := sourceOf(g)
	var inner func(string) (bool, bool)
	switch {
	case !c.HasOctets && r.hasForm(FormString):
		inner = h.runMoves(r, a, c)
	case c.HasOctets && r.hasForm(FormBytes):
		inner = h.runMovesOctets(r, a, c)
	case c.HasOctets && r.hasForm(FormString):
		str := given{kind: formString, from: -1, to: -1}
		inner = h.movesBy(c, a.name+"\x00"+r.Name+"\x00octets as a string", string(c.Octets), func(text string) *outcome { return h.readText(r, str, a, c, text) })
	}
	around := h.aroundMoves(r, g, a, c, err, p)
	src.fixedRun = func(run string) bool {
		if strings.Contains(string(c.Input), run) || (c.HasOctets && strings.Contains(string(c.Octets), run)) {
			if inner == nil {
				return false
			}
			judged, moved := inner(run)
			return h.runFixed(c, judged, moved)
		}
		judged, moved := around()
		return h.runFixed(c, judged, moved)
	}
	*out = append(*out, h.leakFaults(fa, c, name, err, p, src, again)...)
	if reread != nil && fa.HiddenParts != nil {
		*out = append(*out, h.hiddenFaults(fa, c, name, err, p, reread)...)
	}
	if g.array != nil && !h.plant.skip["overwrite"] {
		message := err.Error()
		for i := range g.array[:cap(g.array)] {
			g.array[:cap(g.array)][i] = 0xFF
		}
		if err.Error() != message {
			*out = append(*out, name+"'s refusal changes when the octets read are overwritten")
		}
		copy(g.array[:cap(g.array)], g.orig)
	}
}

// sourceOf is what the caller gave a read: the case's text, and the whole text the range is of,
// its surroundings with it; of octets, the octets whole and the part read; and the memory itself.
// runMoves judges whether a run of a case's text moves the words of its refusal, by the read r of
// the format a of the text as a string (movesBy).
func (h *Hub) runMoves(r Read, a asked, c *Case) func(string) (bool, bool) {
	str := given{kind: formString, from: -1, to: -1}
	return h.movesBy(c, a.name+"\x00"+r.Name, string(c.Input), func(text string) *outcome { return h.readText(r, str, a, c, text) })
}

// runMovesOctets is runMoves of an octets case: the run is moved in the case's octets, which are
// read whole as a []byte.
func (h *Hub) runMovesOctets(r Read, a asked, c *Case) func(string) (bool, bool) {
	return h.movesBy(c, a.name+"\x00"+r.Name+"\x00octets", string(c.Octets), func(text string) *outcome {
		h.tally.on = false
		defer func() { h.tally.on = true }()
		b := []byte(text)
		g := given{kind: formBytes, octets: b, isOctets: true, from: 0, to: len(b)}
		member, fn := r.member(g)
		args := r.args(g, &Calls{}, c.Options)
		var o outcome
		switch {
		case fn != nil && a.f == nil:
			o = invoke(reflect.ValueOf(fn), args)
		case fn != nil:
			o = invoke(reflect.ValueOf(fn), append([]any{r.receiver(a.f)}, args...))
		default:
			o = h.quietly(a.f, member, args...)
		}
		return &o
	})
}

// movesBy judges whether a run of text, a case's text or its octets, moves the words of its
// refusal, by do, a read or a write of a text. The text and the text with each place of the run
// moved (movedPart) are given to
// do: where both are refused alike, of kind, name, index, count and bound, the run moves the words
// where they differ, in Error() or in any value the refusal holds (wordsOf). Where the moved text
// is refused otherwise, and its words hold the moved run where the first held the run, the words
// move with the input, whatever the refusal became. Otherwise another text of a case of the format
// that does not hold the run is sought whose refusal by do has the same words, or words that hold
// the run: the run is then the library's own words, and where none is it is not judged. A run of
// no letter and no digit, which the move cannot change (punctuation that is the grammar), is a
// copy of the input where the words hold it and no such other text is found. Each run is judged
// once a case and a do, named by label, for every form.
func (h *Hub) movesBy(c *Case, label, text string, do func(text string) *outcome) func(string) (bool, bool) {
	return func(run string) (bool, bool) {
		key := c.ID + "\x00" + label + "\x00" + run
		if v, ok := h.moved[key]; ok {
			return v[0], v[1]
		}
		judged, moved := false, false
		before := do(text)
		other := movedPart(run)
		if !utf8.ValidString(run) {
			// A run of octets of no UTF-8 is moved octet by octet, and keeps them.
			other = string(movedOctets([]byte(run)))
		}
		altered := strings.ReplaceAll(text, run, other)
		if altered != text && run != "" {
			after := do(altered)
			p, q := h.refusalOf(before), h.refusalOf(after)
			switch {
			case p != nil && q != nil && sameRefusal(p, q):
				judged, moved = true, wordsOf(before.err()) != wordsOf(after.err())
			case p != nil && q != nil && holdsRun(wordsOf(after.err()), other) && !holdsRun(wordsOf(before.err()), other):
				judged, moved = true, true
			}
		}
		switch {
		case judged || h.refusalOf(before) == nil:
		case altered != text:
			// Moved, and refused otherwise in words that do not hold the run moved: the library's
			// own words where another case's text without the run is refused in words that hold
			// it, and not judged where none is.
			judged = h.wordsElsewhere(c, label, run, wordsOf(before.err()), do)
		default:
			// A run of no letter and no digit, which cannot be moved (punctuation of the grammar):
			// a copy of the input where the words hold it and no other case's text without it is
			// refused in words that hold it.
			judged = true
			moved = holdsRun(wordsOf(before.err()), run) && !h.wordsElsewhere(c, label, run, wordsOf(before.err()), do)
		}
		if !judged {
			h.runUnjudged(c)
		}
		if h.moved == nil {
			h.moved = map[string][2]bool{}
		}
		h.moved[key] = [2]bool{judged, moved}
		return judged, moved
	}
}

// holdsRun says whether the words of a refusal hold a run, in any form fmt spells it or in any
// value the refusal holds.
func holdsRun(words [2]string, run string) bool {
	return strings.Contains(words[0], run) || strings.Contains(words[1], run)
}

// runFixed is whether a run judged (movesBy, aroundMoves) is the library's own words: one whose
// move leaves the words as they are, and one that cannot be judged, which is counted under NOT
// HELD; and not one whose move moves them, which is a copy of the input.
func (h *Hub) runFixed(c *Case, judged, moved bool) bool {
	return !moved
}

// runUnjudged counts a run that cannot be judged under NOT HELD, once a case and a read or write.
func (h *Hub) runUnjudged(c *Case) {
	h.tally.unjudged(fmt.Sprintf("%s: {n} runs of three code points of a text that a refusal's words hold, where the text with the run moved is refused otherwise and no other case's text is refused in the same words, are taken as the library's own words, and not held", c.Format))
}

// aroundMoves judges whether the surroundings of a range move the words of its refusal, for a run
// of the text about the range that is not of the case's text: the form is read again with each
// ASCII digit and letter of the surroundings moved (movedOctets), and where it is refused alike its
// words must be the same for the run to be the library's own. A form of no range, or a read again
// refused otherwise, is not judged. It is read once, for every run.
func (h *Hub) aroundMoves(r Read, g given, a asked, c *Case, err error, p *PortRefusal) func() (bool, bool) {
	done, judged, moved := false, false, false
	return func() (bool, bool) {
		if done || !g.ranged() {
			return judged, moved
		}
		done = true
		other := g
		if g.isOctets {
			whole := slices.Clone(g.octets[:cap(g.octets)])
			copy(whole[:g.from], movedOctets(whole[:g.from]))
			copy(whole[g.to:], movedOctets(whole[g.to:]))
			other.octets = whole[:len(g.octets)]
		} else {
			other.str = string(movedOctets([]byte(g.str[:g.from]))) + g.str[g.from:g.to] + string(movedOctets([]byte(g.str[g.to:])))
		}
		h.tally.on = false
		member, fn := r.member(g)
		args := r.args(other, &Calls{}, c.Options)
		var o outcome
		switch {
		case fn != nil && a.f == nil:
			o = invoke(reflect.ValueOf(fn), args)
		case fn != nil:
			o = invoke(reflect.ValueOf(fn), append([]any{r.receiver(a.f)}, args...))
		default:
			o = h.quietly(a.f, member, args...)
		}
		h.tally.on = true
		if q := h.refusalOf(&o); q != nil && sameRefusal(p, q) {
			judged, moved = true, wordsOf(err) != wordsOf(o.err())
		} else {
			h.runUnjudged(c)
		}
		return judged, moved
	}
}

// movedOctets is octets with each ASCII digit and letter moved to the next of its kind, as
// movedPart moves them, and every other octet kept.
func movedOctets(b []byte) []byte {
	out := slices.Clone(b)
	for i, o := range out {
		switch {
		case o == '9':
			out[i] = '0'
		case o == 'z':
			out[i] = 'a'
		case o == 'Z':
			out[i] = 'A'
		case o >= '0' && o <= '8' || o >= 'a' && o <= 'y' || o >= 'A' && o <= 'Y':
			out[i] = o + 1
		}
	}
	return out
}

// wordsElsewhere says whether a text of another case of c's format, which does not hold the run,
// is refused by do in the same words, or in words that hold the run: the words, or the run, are
// then of no input.
func (h *Hub) wordsElsewhere(c *Case, label, run string, words [2]string, do func(string) *outcome) bool {
	key := c.Format + "\x00" + label + "\x00" + run + "\x00" + words[0] + "\x00" + words[1]
	if v, ok := h.elsewhere[key]; ok {
		return v
	}
	found := false
	for _, other := range h.cases() {
		if other.Format != c.Format || other.ID == c.ID || !other.HasInput || other.InputLone || other.Refused == nil {
			continue
		}
		text := string(other.Input)
		if strings.Contains(text, run) {
			continue
		}
		if o := do(text); h.refusalOf(o) != nil && (wordsOf(o.err()) == words || holdsRun(wordsOf(o.err()), run)) {
			found = true
			break
		}
	}
	if h.elsewhere == nil {
		h.elsewhere = map[string]bool{}
	}
	h.elsewhere[key] = found
	return found
}

// innerFaults holds the refusals a ranged read's refusal holds inside it to those of the same text
// read whole as a string: of each, in order, the same kind and name, and an index of the same place
// of the case's text, or none in both.
func (h *Hub) innerFaults(r Read, g given, a asked, c *Case, name string, err error) []string {
	text := string(c.Input)
	o := h.readText(r, given{kind: formString, from: -1, to: -1}, a, c, text)
	if h.refusalOf(o) == nil {
		return nil
	}
	wants, gots := h.innerRefusals(o.err(), 0), h.innerRefusals(err, 0)
	if len(wants) != len(gots) {
		return []string{fmt.Sprintf("%s's refusal holds %d refusals inside it, and %d of the text read whole", name, len(gots), len(wants))}
	}
	var faults []string
	for i, got := range gots {
		want := wants[i]
		at, atWhole := got.Index, want.Index
		if at >= 0 {
			if n, err := g.index(at); err == nil {
				at = n
			} else {
				at = -2
			}
		}
		if atWhole >= 0 {
			if n, err := codePointOfOctet(text, atWhole); err == nil {
				atWhole = n
			}
		}
		if got.Kind != want.Kind || got.Name != want.Name || at != atWhole {
			faults = append(faults, fmt.Sprintf("%s's refusal holds %s %s at %d inside it, and the text read whole %s %s at %d", name, got.Kind, got.Name, at, want.Kind, want.Name, atWhole))
		}
	}
	return faults
}

// innerRefusals is each refusal of the library an error holds inside it, depth first, as the
// adapter reads it.
func (h *Hub) innerRefusals(err error, depth int) []PortRefusal {
	var out []PortRefusal
	for _, inner := range unwrapped(err) {
		if p, ok := h.adapter.Refusal(inner); ok {
			out = append(out, p)
		}
		if depth < wrapDepth {
			out = append(out, h.innerRefusals(inner, depth+1)...)
		}
	}
	return out
}

// refusalOf is the port's refusal of an outcome, or nil.
func (h *Hub) refusalOf(o *outcome) *PortRefusal {
	if o == nil || o.failed() || o.err() == nil {
		return nil
	}
	p, ok := h.adapter.Refusal(o.err())
	if !ok {
		return nil
	}
	return &p
}

func sameRefusal(p, q *PortRefusal) bool {
	return p.Kind == q.Kind && p.Name == q.Name && p.Index == q.Index && p.Count == q.Count && reflect.DeepEqual(p.Bound, q.Bound)
}

// wordsOf is an error's words: Error() and each form fmt spells it in, and every value it holds,
// to a depth of walkDepth, with no address (dumpOf).
func wordsOf(err error) [2]string {
	var w [2]string
	spelt := func() string {
		forms := fmt.Sprintf("%s\x00%v\x00%+v\x00%#v\x00%s", err.Error(), err, err, err, err)
		return addresses.ReplaceAllString(forms, "0x")
	}
	if f := capture(func() { w = [2]string{spelt(), dumpOf(reflect.ValueOf(err))} }); f != nil {
		return [2]string{f.Error()}
	}
	return w
}

// addresses is a pointer as fmt spells it, which no two reads share.
var addresses = regexp.MustCompile(`0x[0-9a-f]+`)

// dumpOf spells every value v holds, its unexported fields among them, through pointers and
// interfaces to a depth of walkDepth, and no address.
func dumpOf(v reflect.Value) string {
	var b strings.Builder
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value, depth int)
	walk = func(v reflect.Value, depth int) {
		if !v.IsValid() || depth > walkDepth {
			b.WriteString("_")
			return
		}
		switch v.Kind() {
		case reflect.Interface:
			walk(v.Elem(), depth)
		case reflect.Pointer:
			if v.IsNil() || seen[v.Pointer()] {
				b.WriteString("nil")
				return
			}
			seen[v.Pointer()] = true
			walk(v.Elem(), depth+1)
		case reflect.Struct:
			b.WriteString(v.Type().String() + "{")
			for i := range v.NumField() {
				b.WriteString(v.Type().Field(i).Name + ":")
				walk(v.Field(i), depth)
				b.WriteString(" ")
			}
			b.WriteString("}")
		case reflect.Slice, reflect.Array:
			b.WriteString("[")
			for i := range v.Len() {
				walk(v.Index(i), depth)
				b.WriteString(" ")
			}
			b.WriteString("]")
		case reflect.Map:
			keys := v.MapKeys()
			parts := make([]string, 0, len(keys))
			for _, k := range keys {
				parts = append(parts, dumpOf(k)+":"+dumpOf(v.MapIndex(k)))
			}
			slices.Sort(parts)
			b.WriteString("map[" + strings.Join(parts, " ") + "]")
		case reflect.String:
			b.WriteString(strconv.Quote(v.String()))
		case reflect.Func, reflect.Chan, reflect.UnsafePointer:
			b.WriteString(v.Type().String())
		default:
			fmt.Fprint(&b, v)
		}
	}
	walk(v, 0)
	return b.String()
}

func sourceOf(g given) source {
	src := source{texts: [][2]string{{g.asGiven, "the whole text"}}}
	if g.isOctets {
		whole := g.octets[:cap(g.octets)]
		src.octets = [][]byte{whole, g.octets[g.from:g.to]}
		src.texts = append(src.texts, [2]string{strings.ToValidUTF8(string(whole), "\uFFFD"), "the octets about the range"})
		src.memory = []memory{memoryOfBytes(g.octets, "the octets read")}
		return src
	}
	if g.ranged() {
		src.texts = append(src.texts, [2]string{strings.ToValidUTF8(g.str, "\uFFFD"), "the text about the range"})
	}
	src.memory = []memory{memoryOfString(g.str, "the text read")}
	return src
}

// ── writes ──────────────────────────────────────────────────────────────────────────────────

// The destinations a write appends to: one with room past its length, one cut at it. Each holds
// octets below its length that a write keeps, and octets past it that a refused write leaves.
const (
	dstRoom = "into room"
	dstFull = "into a full slice"
)

var dstPrefix = []byte{0xFE, 0xFD}

func destination(kind string) []byte {
	if kind == dstFull {
		dst := slices.Clone(dstPrefix)
		return dst[:len(dst):len(dst)]
	}
	dst := make([]byte, len(dstPrefix), len(dstPrefix)+96)
	copy(dst, dstPrefix)
	spare := dst[len(dst):cap(dst)]
	for i := range spare {
		spare[i] = 0xFC
	}
	return dst
}

// appended is the text a write appended, held to what an append answers: the octets below dst's
// length kept; of a refusal, dst as given, the same array, length and capacity, and nothing past
// its length written.
func appended(name string, dst []byte, o outcome, refused bool) (string, string) {
	got, _ := o.first().([]byte)
	if refused {
		switch {
		case len(got) != len(dst) || cap(got) != cap(dst):
			return "", fmt.Sprintf("%s refused, and answered a slice of length %d and capacity %d, not dst's %d and %d", name, len(got), cap(got), len(dst), cap(dst))
		case cap(got) > 0 && unsafe.SliceData(got) != unsafe.SliceData(dst):
			return "", name + " refused, and answered another array than dst's"
		}
		for _, b := range dst[len(dst):cap(dst)] {
			if b != 0xFC {
				return "", name + " refused, and wrote past dst's length"
			}
		}
		return "", ""
	}
	if len(got) < len(dst) || !bytes.Equal(got[:len(dst)], dstPrefix) {
		return "", name + " did not keep the octets below dst's length"
	}
	return string(got[len(dst):]), ""
}

// judgeWrites is the writes of one value by every format of writers, into each destination, and
// their checks, each held to the text want or to the refusal e.
func (h *Hub) judgeWrites(fa *FormatAdapter, c *Case, writers []asked, fields, held any, want *string, e *expected, out *[]string, again bool) {
	suffix := ""
	if again {
		suffix = " again"
	}
	_, verdictAlone := h.adapter.Declared[capWriteReasons]
	if len(writers) > 0 {
		for _, w := range fa.Writes {
			_, ok := w.Args(fields, held)
			d, stated := fa.Declines[w.Name]
			cause := stated && d.Of != nil && d.Of(fields, held)
			switch {
			case !ok && !cause:
				*out = append(*out, fmt.Sprintf("%s declines the value %s, which is of no cause the adapter states it declines for", w.Name, shown(fields)))
			case ok && cause:
				*out = append(*out, fmt.Sprintf("%s writes the value %s, which is of the cause the adapter states it declines for, %s", w.Name, shown(fields), d.Why))
			}
			if !ok {
				h.tally.declined[c.Format+": "+w.Name]++
			}
		}
	}
	for _, a := range writers {
		if !a.writes {
			continue
		}
		for _, w := range fa.Writes {
			args, ok := w.Args(fields, held)
			if !ok {
				continue
			}
			if w.Func != nil {
				// A function of the value alone takes no format, and is asked of no format made
				// with the reader's caller refusals.
				if formatOf(w.Func, a.f) == nil && (a.caller || a.alone) {
					continue
				}
				if !h.plant.drop[w.Name] {
					tallied := w.Name + suffix
					h.tally.note("by " + a.name)
					o := h.callEntry(formatOf(w.Func, a.f), w.Func, w.Name, args, tallied)
					if formatOf(w.Func, a.f) == nil && fa.UnderNoOption[w.Name] != "" && len(c.Options) > 0 {
						h.valueAloneHeld(fa, c, w, a.name+"."+tallied, o, fields, held, out)
						continue
					}
					if h.underNoOption(fa, c, w.Name, a.name+"."+tallied, o, func(std any) outcome {
						return h.callEntry(formatOf(w.Func, std), w.Func, w.Name, args, tallied)
					}, out) {
						continue
					}
					h.judgeWrite(fa, c, a, a.name+"."+tallied, o, nil, args, fields, want, e, verdictAlone, out, h.rewrite(fa, w, a, ""))
				}
				continue
			}
			if !h.plant.drop[w.Name] {
				for _, kind := range []string{dstRoom, dstFull} {
					dst := destination(kind)
					tallied := w.Name + "(" + kind + ")" + suffix
					h.tally.note("by " + a.name)
					o := h.callEntry(a.f, nil, w.Name, append([]any{dst}, args...), tallied)
					if h.underNoOption(fa, c, w.Name, a.name+"."+tallied, o, func(std any) outcome {
						return h.callEntry(std, nil, w.Name, append([]any{destination(kind)}, args...), tallied)
					}, out) {
						continue
					}
					h.judgeWrite(fa, c, a, a.name+"."+tallied, o, dst, args, fields, want, e, verdictAlone, out, h.rewrite(fa, w, a, kind))
				}
			}
			if w.Check != "" && !h.plant.drop[w.Check] {
				h.tally.called = nil
				h.tally.note("by " + a.name)
				checked := h.callEntry(a.f, nil, w.Check, args, w.Check+suffix)
				if len(h.tally.called) > 0 {
					*out = append(*out, fmt.Sprintf("%s.%s%s called the caller's refusal", a.name, w.Check, suffix))
				}
				if got, isBool := checked.first().(bool); checked.failed() || !isBool || got != (want != nil) {
					*out = append(*out, fmt.Sprintf("%s.%s%s %s, expected %v", a.name, w.Check, suffix, described(checked), want != nil))
				}
			}
		}
	}
}

// underNoOption holds a read or a write the adapter states is under no option, of a case that sets
// options: its answer o is held to that of the standard format, made of no option, which ask
// gives, and not to the case's; true where it is so held, and the case's answer is not asked.
func (h *Hub) underNoOption(fa *FormatAdapter, c *Case, entry, name string, o outcome, ask func(std any) outcome, out *[]string) bool {
	if fa.UnderNoOption[entry] == "" || len(c.Options) == 0 {
		return false
	}
	std, err := h.make(fa, nil, false)
	if err != nil {
		*out = append(*out, fmt.Sprintf("%s: the standard format is refused: %v", name, err))
		return true
	}
	h.tally.on = false
	planted := h.plant.answer
	h.plant.answer = nil
	other := ask(std)
	h.plant.answer = planted
	h.tally.on = true
	if got, want := described(o), described(other); got != want {
		*out = append(*out, fmt.Sprintf("%s is stated under no option, and %s under the case's options, and %s of the standard format", name, got, want))
	}
	h.tally.underNoOption[c.Format+": "+entry]++
	return true
}

// valueAloneHeld holds a write under no option that is a function of the value alone, of a case
// that sets options, to what is not itself: the standard format's own write of the same value, by
// the adapter's first write that is a method, and the standard format's read of the text written
// back to the case's value. Where neither can be asked, it is counted under NOT HELD.
func (h *Hub) valueAloneHeld(fa *FormatAdapter, c *Case, w Write, name string, o outcome, fields, held any, out *[]string) {
	h.tally.underNoOption[c.Format+": "+w.Name]++
	std, err := h.make(fa, nil, false)
	if err != nil {
		*out = append(*out, fmt.Sprintf("%s: the standard format is refused: %v", name, err))
		return
	}
	on, planted := h.tally.on, h.plant.answer
	h.tally.on, h.plant.answer = false, nil
	defer func() { h.tally.on, h.plant.answer = on, planted }()
	text, refused := writtenText(o)
	judged := false
	for _, m := range fa.Writes {
		if m.Func != nil {
			continue
		}
		h.tally.on = false
		args, ok := m.Args(fields, held)
		if !ok {
			continue
		}
		dst := destination(dstRoom)
		other := h.callEntry(std, nil, m.Name, append([]any{dst}, args...), m.Name)
		if b, ok := other.first().([]byte); ok && len(b) >= len(dst) {
			other.results[0] = b[len(dst):]
		}
		if t, r := writtenText(other); t != text || r != refused {
			*out = append(*out, fmt.Sprintf("%s is stated under no option, and %s a case of options, where the standard format's %s %s", name, described(o), m.Name, described(other)))
		}
		judged = true
		break
	}
	if !refused {
		for _, r := range fa.Reads {
			if r.Kind != Raising || !r.hasForm(FormString) {
				continue
			}
			back := h.readText(r, given{kind: formString, from: -1, to: -1}, asked{name: fa.StandardName, f: std}, c, text)
			h.tally.on = false // readText turns the tally on again as it ends
			if back.failed() || back.err() != nil {
				*out = append(*out, fmt.Sprintf("%s is stated under no option, and wrote %s of a case of options, which the standard format's %s %s", name, strconv.Quote(text), r.Name, described(*back)))
			} else if got, err := h.answerOf(fa, r, back.first(), &Calls{}); err != nil || !sameJSON(got, fields) {
				*out = append(*out, fmt.Sprintf("%s is stated under no option, and wrote %s of a case of options, which the standard format's %s reads as another value", name, strconv.Quote(text), r.Name))
			}
			judged = true
			break
		}
	}
	if !judged {
		h.tally.unjudged(fmt.Sprintf("%s: {n} writes by %s of a case of options, under no option, held to no write and no read of the standard format", c.Format, w.Name))
	}
}

// writtenText is the text a write answered, and whether it refused.
func writtenText(o outcome) (string, bool) {
	if o.failed() || o.err() != nil {
		return "", true
	}
	switch v := o.first().(type) {
	case string:
		return v, false
	case []byte:
		return string(v), false
	}
	return fmt.Sprint(o.first()), false
}

// formatOf is the format a write that is a function is called with first: f, where the function's
// first parameter takes a format of its type, and nil of a function of the value alone, which a
// format of a factory may write by too.
func formatOf(fn, f any) any {
	t := reflect.TypeOf(fn)
	if f == nil || t == nil || t.Kind() != reflect.Func || t.NumIn() == 0 || !reflect.TypeOf(f).AssignableTo(t.In(0)) {
		return nil
	}
	return f
}

// rewrite is the write w of another value, as the case's value is made and written, into a
// destination of kind (none of a function), untallied; nil where the value is not made or the
// write declines it.
func (h *Hub) rewrite(fa *FormatAdapter, w Write, a asked, kind string) func(fields any) *outcome {
	return func(fields any) *outcome {
		h.tally.on = false
		defer func() { h.tally.on = true }()
		held := fields
		if fa.Value != nil {
			var err error
			if held, err = fa.Value(fields); err != nil {
				return nil
			}
		}
		args, ok := w.Args(fields, held)
		if !ok {
			return nil
		}
		var o outcome
		switch {
		case w.Func != nil && formatOf(w.Func, a.f) == nil:
			o = invoke(reflect.ValueOf(w.Func), args)
		case w.Func != nil:
			o = invoke(reflect.ValueOf(w.Func), append([]any{a.f}, args...))
		default:
			o = h.quietly(a.f, w.Name, append([]any{destination(kind)}, args...)...)
		}
		return &o
	}
}

// movedValue is a value with each of its strings and keys that texts holds moved (movedPart);
// false where none moves.
func movedValue(v any, texts []string) (any, bool) {
	moved := false
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case string:
			if slices.Contains(texts, x) && movedPart(x) != x {
				moved = true
				return movedPart(x)
			}
			return x
		case []any:
			out := make([]any, len(x))
			for i, each := range x {
				out[i] = walk(each)
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, each := range x {
				key := k
				if slices.Contains(texts, k) && movedPart(k) != k {
					moved, key = true, movedPart(k)
				}
				out[key] = walk(each)
			}
			return out
		}
		return v
	}
	out := walk(v)
	return out, moved
}

// movedWording writes the value again with each of its strings moved (movedValue). Where the write
// is refused alike, of kind, name, index, count and bound, its words, in Error() and in each value
// it holds (wordsOf), must be the same, and the strings moved are then the library's own wording,
// which the leak hold leaves out: a refusal of a value whose string is a word of the library,
// "text" of a refusal of "the text", holds no string of the value. Where they change, the refusal
// holds what was moved. Where the value moved is refused otherwise, or written, it answers true:
// the value's strings are then held whole, and not by a run of three code points, which may be
// the library's words, nor by a string of one or two characters, and the write is counted under
// NOT HELD.
func (h *Hub) movedWording(fa *FormatAdapter, c *Case, name string, err error, p *PortRefusal, fields any, texts []string, rewrite func(any) *outcome, out *[]string) ([]string, bool) {
	moved, ok := movedValue(fields, texts)
	if !ok || rewrite == nil {
		return nil, false
	}
	other := rewrite(moved)
	var op *PortRefusal
	var e error
	if other != nil && !other.failed() {
		if e = other.err(); e != nil {
			op, _ = h.portRefusal(fa, e)
		}
	}
	if op == nil || op.Kind != p.Kind || op.Name != p.Name || op.Index != p.Index || op.Count != p.Count || !reflect.DeepEqual(op.Bound, p.Bound) {
		h.tally.unjudged(fmt.Sprintf("%s: {n} refusals of a write whose value, its strings moved, is not refused alike, so that its strings are held whole, and neither a run of three code points of them nor a string of one or two characters", c.Format))
		return nil, true
	}
	if wordsOf(e) != wordsOf(err) {
		*out = append(*out, name+"'s refusal words change with the value's strings where the refusal does not")
		return nil, false
	}
	var wording []string
	for _, t := range texts {
		if movedPart(t) != t {
			wording = append(wording, t)
		}
	}
	return wording, false
}

// funcWritten is the text a write that is a function answered, a string or a []byte; of a
// refusal, none beside it.
func funcWritten(name string, o outcome, refused bool) (string, string) {
	var text string
	switch v := o.first().(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		if !refused {
			return "", fmt.Sprintf("%s answered a %T, and no text", name, o.first())
		}
	}
	if refused && text != "" {
		return "", fmt.Sprintf("%s refused, and answered %s beside its refusal", name, strconv.QuoteToASCII(text))
	}
	return text, ""
}

// judgeWrite holds one write of a value to the text want or the refusal e: a write into dst, or
// a function's where dst is nil.
func (h *Hub) judgeWrite(fa *FormatAdapter, c *Case, a asked, name string, o outcome, dst []byte, args []any, fields any, want *string, e *expected, verdictAlone bool, out *[]string, rewrite func(any) *outcome) {
	if o.failed() {
		*out = append(*out, name+" "+o.panic)
		return
	}
	err := o.err()
	text, fault := funcWritten(name, o, err != nil)
	if dst != nil {
		text, fault = appended(name, dst, o, err != nil)
	}
	if fault != "" {
		*out = append(*out, fault)
	}
	if want != nil {
		switch {
		case err != nil:
			*out = append(*out, fmt.Sprintf("%s %s, expected %s", name, described(o), strconv.QuoteToASCII(*want)))
		case fault == "" && text != *want:
			*out = append(*out, fmt.Sprintf("%s wrote %s, expected %s", name, strconv.QuoteToASCII(text), strconv.QuoteToASCII(*want)))
		}
		return
	}
	if err == nil {
		*out = append(*out, fmt.Sprintf("%s wrote %s, expected %s", name, strconv.QuoteToASCII(text), e.text()))
		return
	}
	p, faults := h.portRefusal(fa, err)
	for _, f := range faults {
		*out = append(*out, name+": "+f)
	}
	if p == nil {
		*out = append(*out, fmt.Sprintf("%s refused with a %T, no refusal the adapter states, expected %s", name, err, e.text()))
		return
	}
	if !verdictAlone {
		caller := ""
		if a.caller {
			caller = "write"
		}
		want := &handedWant{values: map[string]any{"f": a.f}}
		h.boundUnheld(c, p, *e)
		if d := refusalDiffers(p, *e, caller, nil, want); d != "" {
			*out = append(*out, fmt.Sprintf("%s refused with %s %s: %s, expected %s", name, p.Kind, p.Name, d, e.text()))
		}
	}
	if p.Caller != "" {
		if t, ok := p.Handed["text"].(string); ok {
			if fa.Spelling == nil {
				h.tally.unjudged(fmt.Sprintf("%s: {n} caller refusals of a write of a value were handed a text, which the adapter states no Spelling of, so that the text is not held", c.Format))
			} else if spelt, ok := fa.Spelling(c, fields); ok && t != spelt {
				*out = append(*out, fmt.Sprintf("%s's caller refusal was handed %s, and not the text it would write", name, strconv.QuoteToASCII(t)))
			}
		}
		return
	}
	if h.plant.skip["leaks"] || a.alone {
		return
	}
	var stated []string
	if fa.ValueTexts != nil {
		stated = fa.ValueTexts(c, fields)
	}
	own := append(stringsOf(fields), keysOf(fields)...)
	for _, each := range stated {
		if !slices.Contains(own, each) {
			*out = append(*out, fmt.Sprintf("%s: ValueTexts states %s, no string or key of the value", name, strconv.QuoteToASCII(each)))
		}
	}
	texts := stringsOf(fields)
	if fa.ValueTexts != nil {
		texts = nil
		for _, each := range own {
			if slices.Contains(stated, each) && !slices.Contains(texts, each) {
				texts = append(texts, each)
			}
		}
		for _, each := range stringsOf(fields) {
			if slices.Contains(stated, each) {
				continue
			}
			h.tally.note("set aside: " + each)
			switch {
			case fa.Aside == nil:
				*out = append(*out, fmt.Sprintf("%s: sets aside %s, and the adapter states no class of it", name, strconv.QuoteToASCII(each)))
			case !fa.Aside.Of(each):
				*out = append(*out, fmt.Sprintf("%s: sets aside %s, which is not %s", name, strconv.QuoteToASCII(each), fa.Aside.What))
			}
		}
	}
	wording, whole := h.movedWording(fa, c, name, err, p, fields, texts, rewrite, out)
	src := source{}
	for _, t := range texts {
		switch {
		case whole:
			src.wholes = append(src.wholes, [2]string{t, "a string of the value"})
		case !slices.Contains(wording, t):
			src.texts = append(src.texts, [2]string{t, "a string of the value"})
		}
		if o, ok := base16Octets(t); ok {
			src.octets = append(src.octets, o)
		}
	}
	if c.HasWritten {
		src.wholes = append(src.wholes, [2]string{string(c.Written), "the text written"})
	}
	if fa.Spelling != nil {
		if spelt, ok := fa.Spelling(c, fields); ok {
			src.wholes = append(src.wholes, [2]string{spelt, "the text the write would write"})
		}
	}
	for _, arg := range args {
		if s, ok := arg.(string); ok {
			src.memory = append(src.memory, memoryOfString(s, "a part of the value written"))
		}
	}
	if dst != nil {
		src.memory = append(src.memory, memoryOfBytes(dst, "dst"))
	}
	*out = append(*out, h.leakFaults(fa, c, name, err, p, src, nil)...)
}

// judgeWriteText is the write of a text, by each format asked, into each destination, held to the
// case's read: the text as given, or the read's refusal.
func (h *Hub) judgeWriteText(fa *FormatAdapter, c *Case, list []asked, out *[]string) {
	w := fa.WriteText
	if !c.HasInput || w == nil {
		return
	}
	text := string(c.Input)
	var e *expected
	if c.Refused != nil {
		x := h.readExpected(c, c.Refused)
		e = &x
	}
	for _, a := range list {
		if !a.writes {
			continue
		}
		if !h.plant.drop[w.Name] {
			for _, kind := range []string{dstRoom, dstFull} {
				dst := destination(kind)
				tallied := w.Name + "(" + kind + ")"
				h.tally.note("by " + a.name)
				o := h.callEntry(a.f, nil, w.Name, []any{dst, text}, tallied)
				*out = append(*out, h.textWritten(fa, c, a, a.name+"."+tallied, o, e, dst, text)...)
			}
		}
		if w.Check != "" && !h.plant.drop[w.Check] {
			h.tally.called = nil
			h.tally.note("by " + a.name)
			checked := h.callEntry(a.f, nil, w.Check, []any{text}, w.Check)
			if len(h.tally.called) > 0 {
				*out = append(*out, fmt.Sprintf("%s.%s called the caller's refusal", a.name, w.Check))
			}
			if got, isBool := checked.first().(bool); checked.failed() || !isBool || got != (e == nil) {
				*out = append(*out, fmt.Sprintf("%s.%s %s, expected %v", a.name, w.Check, described(checked), e == nil))
			}
		}
	}
}

func (h *Hub) textWritten(fa *FormatAdapter, c *Case, a asked, name string, o outcome, e *expected, dst []byte, text string) []string {
	var out []string
	if o.failed() {
		return []string{name + " " + o.panic}
	}
	err := o.err()
	written, fault := appended(name, dst, o, err != nil)
	if fault != "" {
		out = append(out, fault)
	}
	if e == nil {
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf("%s %s, expected %s", name, described(o), strconv.QuoteToASCII(text)))
		case fault == "" && written != text:
			out = append(out, fmt.Sprintf("%s wrote %s, expected %s", name, strconv.QuoteToASCII(written), strconv.QuoteToASCII(text)))
		}
		return out
	}
	if err == nil {
		return append(out, fmt.Sprintf("%s wrote %s, expected %s", name, strconv.QuoteToASCII(written), e.text()))
	}
	p, faults := h.portRefusal(fa, err)
	for _, f := range faults {
		out = append(out, name+": "+f)
	}
	if p == nil {
		return append(out, fmt.Sprintf("%s refused with a %T, no refusal the adapter states, expected %s", name, err, e.text()))
	}
	caller := ""
	if a.caller {
		caller = "write"
	}
	want := &handedWant{values: map[string]any{"text": text, "f": a.f}, identity: map[string]bool{"text": true}}
	index := func(at int) (int, error) {
		local, err := within(at, 0, len(text))
		if err != nil || c.HasOctets {
			return local, err
		}
		return codePointOfOctet(text, local)
	}
	h.boundUnheld(c, p, *e)
	if d := refusalDiffers(p, *e, caller, index, want); d != "" {
		out = append(out, fmt.Sprintf("%s refused with %s %s: %s, expected %s", name, p.Kind, p.Name, d, e.text()))
	}
	if p.Caller == "" && !a.alone && !h.plant.skip["leaks"] {
		src := source{texts: [][2]string{{text, "the whole text"}},
			memory: []memory{memoryOfString(text, "the text written"), memoryOfBytes(dst, "dst")}}
		if !c.HasOctets {
			w := fa.WriteText.Name
			moves := h.movesBy(c, a.name+"\x00"+w, string(c.Input), func(text string) *outcome {
				h.tally.on = false
				defer func() { h.tally.on = true }()
				o := h.quietly(a.f, w, destination(dstRoom), text)
				return &o
			})
			src.fixedRun = func(run string) bool {
				if !strings.Contains(text, run) {
					return false
				}
				judged, moved := moves(run)
				return h.runFixed(c, judged, moved)
			}
		}
		out = append(out, h.leakFaults(fa, c, name, err, p, src, nil)...)
	}
	return out
}

// valueRead is the value of a text the adapter's value read gives, noted to nothing.
func (h *Hub) valueRead(fa *FormatAdapter, f any, text string) (any, error) {
	var r *Read
	for i := range fa.Reads {
		if fa.Reads[i].Name == fa.ValueRead || (fa.ValueRead == "" && fa.Reads[i].Kind == Raising && r == nil) {
			r = &fa.Reads[i]
		}
	}
	if r == nil {
		return nil, errors.New("the adapter names no raising read")
	}
	calls := &Calls{}
	args := r.args(given{str: text, from: -1, to: -1}, calls, nil)
	var o outcome
	if r.Func[0] != nil && f == nil {
		o = invoke(reflect.ValueOf(r.Func[0]), args)
	} else if r.Func[0] != nil {
		o = invoke(reflect.ValueOf(r.Func[0]), append([]any{f}, args...))
	} else {
		o = h.quietly(f, r.Name, args...)
	}
	if o.failed() {
		return nil, errors.New(o.panic)
	}
	if err := o.err(); err != nil {
		return nil, err
	}
	if r.Answer != nil && r.Func[0] != nil {
		return nil, errors.New("the value read answers through a value function, which gives no value")
	}
	return o.first(), nil
}

// fieldsOf is the fields of a value held, as a case states them: by the adapter's FieldsAsk,
// whose accessors the Asker counts, or its Fields, or the value itself.
func (h *Hub) fieldsOf(fa *FormatAdapter, held any) (any, error) {
	switch {
	case fa.FieldsAsk != nil:
		return fa.FieldsAsk(held, &Asker{h: h, fields: true})
	case fa.Fields != nil:
		return fa.Fields(held)
	}
	return held, nil
}

func without(options map[string]any, left []string) map[string]any {
	out := map[string]any{}
	for k, v := range options {
		if !slices.Contains(left, k) {
			out[k] = v
		}
	}
	return out
}

// writtenBySome says whether a write of the port is asked of the value: where none is, the case
// fails, but where the adapter names the host's limit that keeps every write from it, noted.
func (h *Hub) writtenBySome(fa *FormatAdapter, c *Case, fields, held any, out *[]string, again bool) bool {
	for _, w := range fa.Writes {
		if _, ok := w.Args(fields, held); ok {
			return true
		}
	}
	reason := ""
	if fa.Unwritten != nil {
		reason = fa.Unwritten(c)
	}
	if reason == "" {
		*out = append(*out, fmt.Sprintf("no write of %s is asked of the value %s", c.Format, shown(fields)))
	} else if again {
		h.tally.note("held by no write again: " + reason)
	} else {
		h.tally.note("held by no write: " + reason)
	}
	return false
}

// A spelling is a spelling out of bounds: the bounds written breaks, each with whether the case
// sets it, the first first; whether it is past the ceiling; and the refusal of the write of the
// value read under the case's options, nil where it writes written.
type spelling struct {
	broken      [][2]any
	pastCeiling bool
	expected    *expected
}

// add notes a bound broken; the first's refusal is what the write of the value read asks.
func (s *spelling) add(bound string, set bool, e *expected) {
	if len(s.broken) == 0 {
		s.expected = e
	}
	s.broken = append(s.broken, [2]any{bound, set})
}

// spellingOutOfBounds is the bound an accepted case's written breaks, set or by its default, and
// what it asks of the write of the value read: a length first, then a run of digits, then a
// text's exact value. Nil where it is none.
func (h *Hub) spellingOutOfBounds(c *Case) *spelling {
	if !c.HasWritten || h.readme == nil || !c.HasAccepted {
		return nil
	}
	f := h.formats[c.Format]
	fa := h.adapter.Formats[c.Format]
	count := int64(len(c.Written))
	s := &spelling{}
	for _, length := range f.textLengths() {
		bound, ok := h.readme.lengthBound(c.Format, c.Options, length)
		if !ok || !breaks(length, bound, count) {
			continue
		}
		if ceiling, ok := h.readme.lengthCeiling(c.Format, c.Options); ok && length == "max_length" && count > ceiling {
			s.pastCeiling = true
		}
		_, set := c.Options[length]
		e := h.writeExpected(c, map[string]any{"constraint": length}, countRule{kind: "is", is: count})
		s.add(length, set, &e)
	}
	for _, row := range h.readme.digitBounds {
		if !slices.Contains(row.formats, c.Format) {
			continue
		}
		setTo, set := c.Options[row.option].(int64)
		figure, ok := setTo, set
		if !set && fa.OptionDefault != nil {
			figure, ok = fa.OptionDefault(row.option)
		}
		if fa.DigitRun == nil || !ok {
			continue
		}
		if run, ok := fa.DigitRun(row.option, string(c.Written), c.Options); ok && run > figure {
			kind := KindSyntax
			if slices.Contains(f.limits, row.reason) {
				kind = KindLimit
			}
			s.add(row.option, set, &expected{kind: kind, name: row.reason, index: unjudged, count: countAbsent})
		}
	}
	for _, exact := range h.readme.exactBounds {
		if _, set := c.Options[exact.name]; !set || !slices.Contains(exact.formats, c.Format) {
			continue
		}
		var e *expected
		if partner := h.partnerOf(c, exact.name); partner != nil {
			x := h.writeExpected(c, map[string]any{"constraint": exact.name}, countFree)
			e = &x
		}
		s.add(exact.name, true, e)
	}
	if len(s.broken) == 0 {
		return nil
	}
	return s
}

// liftedOptions is the options of the format that writes a spelling out of bounds: each bound
// written breaks lifted, a max_length on the text to the ceiling and any other the case sets left
// out. False where the refused write is all there is to ask.
func (h *Hub) liftedOptions(c *Case, s *spelling) (map[string]any, bool) {
	if s.pastCeiling {
		return nil, false
	}
	var left []string
	lift := false
	for _, b := range s.broken {
		name, set := b[0].(string), b[1].(bool)
		if !set && name != "max_length" {
			return nil, false
		}
		left = append(left, name)
		lift = lift || name == "max_length"
	}
	less := without(c.Options, left)
	if !lift {
		return less, true
	}
	ceiling, ok := h.readme.lengthCeiling(c.Format, c.Options)
	if !ok {
		return nil, false
	}
	less["max_length"] = ceiling
	return less, true
}

// readBack is the text written, read back by a format of the options that wrote it, held as the
// value it was written from.
func (h *Hub) readBack(fa *FormatAdapter, options map[string]any, written string, fields any, out *[]string) {
	if h.plant.drop["read back"] {
		return
	}
	h.tally.note("read back")
	o := outcome{}
	f, err := h.make(fa, options, false)
	if err == nil {
		v, err := h.valueRead(fa, f, written)
		if err == nil {
			got, err := h.fieldsOf(fa, v)
			o.results = []any{got, err}
		} else {
			o.results = []any{nil, err}
		}
	} else {
		o.results = []any{nil, err}
	}
	o = h.planted("read back", o)
	if err := o.err(); err != nil || o.failed() {
		*out = append(*out, "the text written was read back: "+described(o))
	} else if !sameJSON(o.first(), fields) {
		*out = append(*out, fmt.Sprintf("the text written was read back as %s, and not %s", shown(o.first()), shown(fields)))
	}
}

func strp(s string) *string { return &s }

func textOfCase(c *Case) (string, bool) {
	if c.HasOctets {
		return string(c.Octets), true
	}
	return string(c.Input), c.HasInput
}

// judgeWritten is what an accepted text asks of the writes, and a text refused of a format
// written by its text alone.
func (h *Hub) judgeWritten(fa *FormatAdapter, c *Case, out *[]string) {
	f := h.formats[c.Format]
	if f.listing.WritesByText && c.HasInput {
		var fields any = string(c.Input)
		held := fields
		if fa.Value != nil {
			var err error
			if held, err = fa.Value(fields); err != nil {
				*out = append(*out, fmt.Sprintf("the port's value of the text: %v: a value the adapter cannot make is declined by each write", err))
				return
			}
		}
		if !h.writtenBySome(fa, c, fields, held, out, false) {
			return
		}
		var want *string
		var e *expected
		if c.Refused != nil {
			x := h.readExpected(c, c.Refused)
			x.index = unjudged
			e = &x
		} else {
			want = strp(string(c.Input))
		}
		h.judgeWrites(fa, c, h.askedFormats(fa, c.Options, out, true), fields, held, want, e, out, false)
		return
	}
	text, has := textOfCase(c)
	if c.Refused != nil || !c.HasWritten || !has {
		return
	}
	made, err := h.make(fa, c.Options, false)
	if err != nil {
		return
	}
	held, err := h.valueRead(fa, made, text)
	if err != nil {
		return
	}
	fields, err := h.fieldsOf(fa, held)
	if err != nil {
		*out = append(*out, fmt.Sprintf("the value read is no value of the case: %v", err))
		return
	}
	if !h.writtenBySome(fa, c, fields, held, out, false) {
		return
	}
	writers := h.askedFormats(fa, c.Options, out, true)
	s := h.spellingOutOfBounds(c)
	written := string(c.Written)
	if s == nil {
		h.judgeWrites(fa, c, writers, fields, held, &written, nil, out, false)
		h.readBack(fa, c.Options, written, fields, out)
		return
	}
	if s.expected != nil {
		h.judgeWrites(fa, c, writers, fields, held, nil, s.expected, out, false)
	} else {
		h.judgeWrites(fa, c, writers, fields, held, &written, nil, out, false)
	}
	if s.pastCeiling {
		if !h.plant.drop["written past the ceiling"] {
			h.tally.note("written past the ceiling")
		}
		return
	}
	options, ok := h.liftedOptions(c, s)
	if !ok {
		return
	}
	h.judgeWrites(fa, c, h.askedFormats(fa, options, out, false), fields, held, &written, nil, out, false)
	h.readBack(fa, options, written, fields, out)
}

// onValue says whether the constraint a text read is refused for is on the value, so that it is
// read again: one not on the text, or a length of two units the case states no count of.
func onValue(f *format, refused map[string]any) bool {
	constraint, ok := refused["constraint"].(string)
	if !ok {
		return false
	}
	if slices.Contains(f.listing.TwoUnitLengths, constraint) {
		_, counted := refused["count"]
		return !counted
	}
	return !f.onText(constraint)
}

func (h *Hub) againOptions(fa *FormatAdapter, c *Case) map[string]any {
	f := h.formats[c.Format]
	constraint, _ := c.Refused["constraint"].(string)
	var left []string
	for _, each := range f.listing.Constraints {
		kept := f.onText(each) && !(slices.Contains(f.listing.TwoUnitLengths, each) && each == constraint)
		if !kept {
			left = append(left, each)
		}
	}
	again := without(c.Options, left)
	if fa.ReadAgain != nil {
		again = fa.ReadAgain(again)
	}
	return again
}

// judgeConstraint is a text refused for a constraint on the value: read again with the case's
// options but those that name a constraint on the value, and that value written by every format
// of all of them.
func (h *Hub) judgeConstraint(fa *FormatAdapter, c *Case, out *[]string) {
	f := h.formats[c.Format]
	text, has := textOfCase(c)
	if c.Refused == nil || !has || !onValue(f, c.Refused) || h.plant.drop["read again"] {
		return
	}
	h.tally.note("read again")
	o := outcome{}
	made, err := h.make(fa, h.againOptions(fa, c), false)
	if err == nil {
		v, err := h.valueRead(fa, made, text)
		o.results = []any{v, err}
	} else {
		o.results = []any{nil, err}
	}
	o = h.planted("read again", o)
	if o.failed() || o.err() != nil {
		h.tally.note("read again, nothing read")
		return
	}
	held := o.first()
	fields, err := h.fieldsOf(fa, held)
	if err != nil {
		*out = append(*out, fmt.Sprintf("the value read again is no value of the case: %v", err))
		return
	}
	if h.plant.skip["write again"] || !h.writtenBySome(fa, c, fields, held, out, true) {
		return
	}
	e := h.writtenAgain(fa, c, fields, held)
	h.judgeWrites(fa, c, h.askedFormats(fa, c.Options, out, true), fields, held, nil, &e, out, true)
}

// writtenAgain is the refusal of a value read again, written under all a case's options: for a
// length the case sets that the text the write would write breaks, with no count compared; else
// for the case's constraint, with its count, or of a length of two units a count that breaks its
// bound.
func (h *Hub) writtenAgain(fa *FormatAdapter, c *Case, fields, held any) expected {
	f := h.formats[c.Format]
	refused := c.Refused
	constraint := refused["constraint"].(string)
	bare := without(c.Options, f.listing.Constraints)
	if ceiling, ok := h.readme.lengthCeiling(c.Format, c.Options); ok && slices.Contains(f.listing.Constraints, "max_length") {
		bare["max_length"] = ceiling
	}
	if fa.ReadAgain != nil {
		bare = fa.ReadAgain(bare)
	}
	count := int64(-1)
	var past *PortRefusal
	if plain, err := h.make(fa, bare, false); err == nil {
		for _, w := range fa.Writes {
			args, ok := w.Args(fields, held)
			if !ok {
				continue
			}
			var o outcome
			if w.Func == nil {
				o = h.quietly(plain, w.Name, append([]any{[]byte(nil)}, args...)...)
			} else if formatOf(w.Func, plain) == nil {
				o = invoke(reflect.ValueOf(w.Func), args)
			} else {
				o = invoke(reflect.ValueOf(w.Func), append([]any{plain}, args...))
			}
			if err := o.err(); err != nil {
				past, _ = h.portRefusal(fa, err)
			} else if text, fault := funcWritten("", o, false); !o.failed() && fault == "" {
				count = int64(utf8.RuneCountInString(text))
			}
			break
		}
	}
	if past != nil && past.Kind == KindConstraint && namesConstraint(past.Name, "max_length") {
		rule := countFree
		if n, ok := refused["count"].(int64); ok && constraint == "max_length" {
			rule = countRule{kind: "is", is: n}
		}
		return h.writeExpected(c, map[string]any{"constraint": "max_length"}, rule)
	}
	broken := ""
	if count >= 0 {
		for _, length := range f.textLengths() {
			if set, ok := c.Options[length].(int64); ok && breaks(length, set, count) {
				broken = length
				break
			}
		}
	}
	if broken != "" && broken != constraint {
		return h.writeExpected(c, map[string]any{"constraint": broken}, countFree)
	}
	if slices.Contains(f.listing.TwoUnitLengths, constraint) {
		bound, _ := h.readme.lengthBound(c.Format, c.Options, constraint)
		return h.writeExpected(c, refused, countRule{kind: "breaks", length: constraint, bound: bound})
	}
	if broken != "" {
		return h.writeExpected(c, map[string]any{"constraint": broken}, countFree)
	}
	return h.writeExpected(c, refused, countRuleOf(refused))
}

// judgeOptionsRefused is a case of options refused: each way of making a format of them refuses
// them, with the type of a refusal of options the adapter states, exactly.
func (h *Hub) judgeOptionsRefused(fa *FormatAdapter, c *Case, out *[]string) {
	factory := factoryName(fa)
	if h.plant.drop[factory] {
		return
	}
	type way struct {
		name        string
		read, write bool
	}
	ways := []way{{factory, false, false}}
	if fa.Refusals[0] != nil && !h.plant.skip["callers"] {
		ways = append(ways, way{callersName(fa), true, true}, way{readAloneName(fa), true, false},
			way{writeAloneName(fa), false, true})
	}
	for _, w := range ways {
		named := w.name
		h.tally.note(named)
		made, err := h.makeWith(fa, c.Options, w.read, w.write)
		o := h.planted(named, outcome{results: []any{made, err}})
		err = o.err()
		switch {
		case err == nil:
			*out = append(*out, named+" made a format, expected a refusal of the options")
		case errors.Is(err, errNoOptions) || errors.Is(err, errBeside) || isPanic(err):
			*out = append(*out, named+": "+err.Error())
		case !fa.optionsRefusal(err):
			*out = append(*out, fmt.Sprintf("%s refused with a %T, expected a %s%s", named, err, fa.OptionsRefusal, stepsOf(fa)))
		default:
			if s, ok := err.(*stepRefusal); ok {
				h.tally.steps[c.Format+"\x00"+reflect.TypeOf(s.err).String()] = true
			}
		}
	}
}

// stepsOf is the refusals of a step before the factory, as a fault names them beside its own.
func stepsOf(fa *FormatAdapter) string {
	out := ""
	for _, t := range fa.StepRefusals {
		out += " or, of the adapter's Options, a " + t.String()
	}
	return out
}

// stepsUnseen is each refusal of a step the adapter states that no case's step returned.
func (h *Hub) stepsUnseen() []string {
	var faults []string
	for _, name := range sortedKeys(h.adapter.Formats) {
		for _, t := range h.adapter.Formats[name].StepRefusals {
			if !h.tally.steps[name+"\x00"+t.String()] {
				faults = append(faults, fmt.Sprintf("the adapter states %s as a refusal of a step of %s's options, and no case's step refused with it", t, name))
			}
		}
	}
	return faults
}

// judgeOne is every difference between the port and one case, of every question asked of it.
func (h *Hub) judgeOne(c *Case) []string {
	fa := h.adapter.Formats[c.Format]
	if fa == nil {
		return []string{"no format of the adapter is " + c.Format}
	}
	var out []string
	if c.OptionsRefused() {
		h.judgeOptionsRefused(fa, c, &out)
		return out
	}
	if c.HasValue {
		if holdsLone(c.Value) {
			return []string{"a Go string holds no lone surrogate: the port declares " + capLone}
		}
		held := c.Value
		if fa.Value != nil {
			var err error
			if held, err = fa.Value(c.Value); err != nil {
				return []string{fmt.Sprintf("the port's value of %s: %v", shown(c.Value), err)}
			}
		}
		var want *string
		var e *expected
		if c.Refused == nil {
			want = strp(string(c.Written))
		} else {
			x := h.writeExpected(c, c.Refused, countRuleOf(c.Refused))
			e = &x
		}
		if !h.writtenBySome(fa, c, c.Value, held, &out, false) {
			return out
		}
		h.judgeWrites(fa, c, h.askedFormats(fa, c.Options, &out, true), c.Value, held, want, e, &out, false)
		return out
	}
	if c.InputLone {
		return []string{"a Go string holds no lone surrogate: the port declares " + capLone}
	}
	if h.formats[c.Format].listing.NoText {
		h.askedFormats(fa, c.Options, &out, true)
		if fa.More == nil {
			out = append(out, c.Format+" reads no text, and the adapter has no more to judge the case")
		} else {
			out = append(out, fa.More(c, &Asker{h: h})...)
		}
		return out
	}
	list := h.askedFormats(fa, c.Options, &out, true)
	if fa.RangedCase != nil && !fa.RangedCase(c) && (c.HasInput || c.HasOctets) && !c.InputLone {
		h.tally.unjudged(fmt.Sprintf("%s: {n} cases the adapter's RangedCase asks in no range, so that a read that strays past its range is not held of them", c.Format))
	}
	for _, g := range givens(c, fa) {
		if fault := formFault(g, c); fault != "" {
			out = append(out, fault)
		}
		for _, a := range list {
			for _, r := range fa.Reads {
				h.judgeRead(fa, c, r, g, a, &out)
			}
		}
	}
	h.judgeWriteText(fa, c, list, &out)
	h.judgeWritten(fa, c, &out)
	h.judgeConstraint(fa, c, &out)
	if fa.More != nil {
		out = append(out, fa.More(c, &Asker{h: h})...)
	}
	return out
}

// ── what the shape of a case asks ───────────────────────────────────────────────────────────

var steps = []string{"read back", "read again", "read again, nothing read", "written past the ceiling"}

func calls(names map[string]bool) bool {
	for n := range names {
		if !slices.Contains(steps, n) && !strings.HasPrefix(n, "held by no write") {
			return true
		}
	}
	return false
}

// askedNames is the formats a case asks by their tally names: each where it asks anything, and
// the format of the reader's read refusal alone where it asks a write, and of its write refusal
// alone where it asks a read.
func askedNames(fa *FormatAdapter, options map[string]any, reads, writes bool) []string {
	out := []string{"by " + factoryName(fa)}
	if options == nil && fa.StandardName != "" {
		out = append(out, "by "+fa.StandardName)
	}
	if fa.Refusals[0] != nil {
		out = append(out, "by "+callersName(fa))
		if writes {
			out = append(out, "by "+readAloneName(fa))
		}
		if reads {
			out = append(out, "by "+writeAloneName(fa))
		}
	}
	return out
}

// required is what the shape of a case asks of the reader, each entry point as the tally names
// it, stated from the case and the adapter's entries alone, not from what the judge does.
func (h *Hub) required(c *Case) map[string]bool {
	fa := h.adapter.Formats[c.Format]
	if fa == nil {
		return nil
	}
	h.tally.on = false
	defer func() { h.tally.on = true }()
	out := map[string]bool{}
	var more []string
	if fa.MoreRequired != nil {
		more = fa.MoreRequired(c)
	}
	reads, writing := false, false
	finish := func() map[string]bool {
		if calls(out) {
			for _, n := range askedNames(fa, c.Options, reads, writing) {
				out[n] = true
			}
		}
		for _, n := range more {
			out[n] = true
		}
		return out
	}
	if c.OptionsRefused() {
		out[factoryName(fa)] = true
		if fa.Refusals[0] != nil {
			out[callersName(fa)] = true
			out[readAloneName(fa)] = true
			out[writeAloneName(fa)] = true
		}
		for _, n := range more {
			out[n] = true
		}
		return out
	}
	writes := func(fields, held any, suffix string) map[string]bool {
		names := map[string]bool{}
		for _, w := range fa.Writes {
			if _, ok := w.Args(fields, held); ok && w.Func != nil {
				writing = true
				names[w.Name+suffix] = true
			} else if ok {
				writing = true
				names[w.Name+"("+dstRoom+")"+suffix] = true
				names[w.Name+"("+dstFull+")"+suffix] = true
				if w.Check != "" {
					names[w.Check+suffix] = true
				}
			}
		}
		if len(names) == 0 && fa.Unwritten != nil {
			if reason := fa.Unwritten(c); reason != "" {
				names["held by no write"+suffix+": "+reason] = true
			}
		}
		return names
	}
	merge := func(m map[string]bool) {
		for k := range m {
			out[k] = true
		}
	}
	if c.HasValue {
		held := c.Value
		if fa.Value != nil {
			var err error
			if held, err = fa.Value(c.Value); err != nil {
				return finish()
			}
		}
		merge(writes(c.Value, held, ""))
		return finish()
	}
	if h.formats[c.Format].listing.NoText {
		return finish()
	}
	for _, g := range givens(c, fa) {
		for _, r := range fa.Reads {
			if r.asks(g) {
				reads = true
				member, _ := r.member(g)
				out[member+"("+g.kind+")"] = true
			}
		}
	}
	if fa.WriteText != nil && c.HasInput {
		writing = true
		out[fa.WriteText.Name+"("+dstRoom+")"] = true
		out[fa.WriteText.Name+"("+dstFull+")"] = true
		if fa.WriteText.Check != "" {
			out[fa.WriteText.Check] = true
		}
	}
	text, has := textOfCase(c)
	f := h.formats[c.Format]
	if f.listing.WritesByText && c.HasInput {
		var fields any = string(c.Input)
		held := fields
		if fa.Value != nil {
			var err error
			if held, err = fa.Value(fields); err != nil {
				return finish()
			}
		}
		merge(writes(fields, held, ""))
	} else if c.Refused == nil && c.HasWritten && has {
		if made, err := h.make(fa, c.Options, false); err == nil {
			if v, err := h.valueRead(fa, made, text); err == nil {
				if fields, err := h.fieldsOf(fa, v); err == nil {
					written := writes(fields, v, "")
					merge(written)
					if calls(written) {
						s := h.spellingOutOfBounds(c)
						if s != nil && s.pastCeiling {
							out["written past the ceiling"] = true
						} else if _, ok := h.liftedOptionsOf(c, s); s == nil || ok {
							out["read back"] = true
						}
					}
				}
			}
		}
	}
	if c.Refused != nil && has && onValue(f, c.Refused) {
		out["read again"] = true
		made, err := h.make(fa, h.againOptions(fa, c), false)
		var v any
		if err == nil {
			v, err = h.valueRead(fa, made, text)
		}
		if err != nil {
			out["read again, nothing read"] = true
		} else if fields, err := h.fieldsOf(fa, v); err == nil {
			merge(writes(fields, v, " again"))
		}
	}
	return finish()
}

func (h *Hub) liftedOptionsOf(c *Case, s *spelling) (map[string]any, bool) {
	if s == nil {
		return nil, false
	}
	return h.liftedOptions(c, s)
}

// judgeCase is every difference of one case, and every entry point the shape of the case asks
// that the reader did not ask, or asked and the shape does not: the tally held both ways.
func (h *Hub) judgeCase(c *Case) (out []string) {
	h.tally.cased = map[string]bool{}
	if err := capture(func() { out = h.judgeOne(c) }); err != nil {
		return []string{"the judge " + err.Error()}
	}
	shape := h.required(c)
	noted := map[string]bool{}
	for n := range h.tally.cased {
		if !strings.HasPrefix(n, "set aside: ") {
			noted[n] = true
		}
	}
	for _, n := range sortedKeys(shape) {
		if !noted[n] {
			out = append(out, fmt.Sprintf("the shape asks %s, and the reader did not ask it", n))
		}
	}
	for _, n := range sortedKeys(noted) {
		if !shape[n] && !strings.HasPrefix(n, "held by no write") && !h.tally.byFields[n] {
			out = append(out, fmt.Sprintf("the reader asked %s, which the shape does not ask", n))
		}
	}
	return out
}

// judged is a case judged as the run judges it: against its stated answer, or, where the adapter
// lists it as a difference, against the port's answer, and then against the case's own, which
// must fail.
func (h *Hub) judged(c *Case) []string {
	d, ok := h.adapter.Differences[c.ID]
	if !ok {
		return h.judgeCase(c)
	}
	if len(h.judgeCase(c)) == 0 {
		return []string{"listed as a difference, and the port answers as the hub does"}
	}
	stated := *c
	stated.Refused, stated.HasAccepted, stated.Accepted, stated.HasWritten, stated.Written = nil, false, nil, false, nil
	if v, ok := d.Gives["refused"].(map[string]any); ok {
		stated.Refused = v
	}
	if v, ok := d.Gives["accepted"]; ok {
		stated.HasAccepted, stated.Accepted = true, v
	}
	if v, ok := d.Gives["written"].(string); ok {
		stated.HasWritten, stated.Written = true, []rune(v)
	}
	var out []string
	for _, each := range h.judgeCase(&stated) {
		out = append(out, "listed as a difference, and answers otherwise than stated: "+each)
	}
	return out
}
