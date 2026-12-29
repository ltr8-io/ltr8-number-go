package hubsuite_test

// One of the shared files of the reader (reader_test.go names them): the reader's own tests, over
// the made-up library of madeup_test.go, its hub, written here to a directory of the test's, and
// its adapter. Each test plants a fault in the library, the suite or the adapter, and holds that
// the reader fails it by the hold it names; a mutant of the hold then fails the test.

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// ── the made-up hub ─────────────────────────────────────────────────────────────────────────

const madePin = "1111111111111111111111111111111111111111"

type madeFamily struct {
	name  string
	cases []map[string]any
}

func n(v int64) int64 { return v }

var madeCases = []madeFamily{
	{"count-reads", []map[string]any{
		{"id": "count-reads.a.1", "format": "count", "input": "12", "accepted": map[string]any{"n": n(12)}, "written": "12"},
		{"id": "count-reads.a.2", "format": "count", "input": "0", "accepted": map[string]any{"n": n(0)}, "written": "0"},
		{"id": "count-reads.r.1", "format": "count", "input": "1x", "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
		{"id": "count-reads.r.2", "format": "count", "input": "", "refused": map[string]any{"reason": "EMPTY", "index": n(0)}},
		{"id": "count-reads.r.3", "format": "count", "input": "+1", "refused": map[string]any{"reason": "CHARACTER", "index": n(0)}},
		{"id": "count-reads.r.4", "format": "count", "input": "4\u00e9", "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
		{"id": "count-reads.r.5", "format": "count", "input": "2\U0001f600x", "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
		{"id": "count-reads.r.6", "format": "count", "input": "12\u00e9", "refused": map[string]any{"reason": "CHARACTER", "index": n(2)}},
		{"id": "count-reads.lone.1", "format": "count", "input": Lone{55, 0xD800, 56}, "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
		{"id": "count-reads.octets.1", "format": "count", "octets": "31ff32", "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
		{"id": "count-reads.octets.2", "format": "count", "octets": "c3", "refused": map[string]any{"reason": "CHARACTER", "index": n(0)}},
		{"id": "count-reads.limit.1", "format": "count", "input": "2147483648", "options": map[string]any{"max_length": n(10)}, "refused": map[string]any{"reason": "RANGE", "index": n(0)}},
		{"id": "count-reads.differs.1", "format": "count", "input": "007", "refused": map[string]any{"reason": "CHARACTER", "index": n(1)}},
	}},
	{"count-options", []map[string]any{
		{"id": "count-options.plus.1", "format": "count", "input": "+7", "options": map[string]any{"allow_plus": true}, "accepted": map[string]any{"n": n(7)}, "written": "7"},
		{"id": "count-options.long.1", "format": "count", "input": "123456789", "refused": map[string]any{"constraint": "max_length", "count": n(9)}},
		{"id": "count-options.long.2", "format": "count", "input": "12345", "options": map[string]any{"max_length": n(4)}, "refused": map[string]any{"constraint": "max_length", "count": n(5)}},
		{"id": "count-options.short.1", "format": "count", "input": "12", "options": map[string]any{"min_length": n(3)}, "refused": map[string]any{"constraint": "min_length", "count": n(2)}},
		{"id": "count-options.max.1", "format": "count", "input": "42", "options": map[string]any{"max": n(41)}, "refused": map[string]any{"constraint": "max"}},
		{"id": "count-options.max.2", "format": "count", "input": "41", "options": map[string]any{"max": n(41)}, "accepted": map[string]any{"n": n(41)}, "written": "41"},
		{"id": "count-options.digits.1", "format": "count", "input": "123", "options": map[string]any{"max_digits": n(2)}, "refused": map[string]any{"reason": "CHARACTER", "index": n(2)}},
		{"id": "count-options.long.3", "format": "count", "input": "123456789", "options": map[string]any{"max_length": n(9)}, "accepted": map[string]any{"n": n(123456789)}, "written": "123456789"},
		{"id": "count-options.again.1", "format": "count", "input": "+42", "options": map[string]any{"allow_plus": true, "min_length": n(3), "max": n(41)}, "refused": map[string]any{"constraint": "max"}},
		{"id": "count-options.bad.1", "format": "count", "options": map[string]any{"max_length": n(65)}, "refused": map[string]any{"options": true}},
		{"id": "count-options.bad.2", "format": "count", "options": map[string]any{"min_length": n(5), "max_length": n(4)}, "refused": map[string]any{"options": true}},
		{"id": "count-options.spelt.1", "format": "count", "input": "+1234", "options": map[string]any{"allow_plus": true, "max_length": n(5), "min_length": n(5)}, "accepted": map[string]any{"n": n(1234)}, "written": "1234"},
		{"id": "count-options.spelt.2", "format": "count", "input": "+12345678", "options": map[string]any{"allow_plus": true, "max_length": n(9)}, "accepted": map[string]any{"n": n(12345678)}, "written": "12345678"},
	}},
	{"count-writes", []map[string]any{
		{"id": "count-writes.w.1", "format": "count", "value": map[string]any{"n": n(5)}, "written": "5"},
		{"id": "count-writes.w.2", "format": "count", "value": map[string]any{"n": n(-1)}, "refused": map[string]any{"reason": "NEGATIVE"}},
		{"id": "count-writes.w.3", "format": "count", "value": map[string]any{"n": n(123456789)}, "refused": map[string]any{"constraint": "max_length", "count": n(9)}},
		{"id": "count-writes.w.4", "format": "count", "value": map[string]any{"n": n(50)}, "options": map[string]any{"max": n(49)}, "refused": map[string]any{"constraint": "max"}},
		{"id": "count-writes.w.5", "format": "count", "value": map[string]any{"n": n(123)}, "options": map[string]any{"max_digits": n(2)}, "refused": map[string]any{"reason": "CHARACTER"}},
		{"id": "count-writes.w.6", "format": "count", "value": map[string]any{"n": n(2147483648)}, "refused": map[string]any{"reason": "RANGE"}},
	}},
	{"code-points", []map[string]any{
		{"id": "code-points.a.1", "format": "code-points", "input": "", "accepted": n(0)},
		{"id": "code-points.a.2", "format": "code-points", "input": "a\u00e9\U0001f600", "accepted": n(3)},
		{"id": "code-points.octets.1", "format": "code-points", "octets": "31ff32", "accepted": n(3)},
		{"id": "code-points.more.1", "format": "code-points-more-than", "input": "abc", "options": map[string]any{"max": n(2)}, "accepted": true},
		{"id": "code-points.more.2", "format": "code-points-more-than", "input": "abc", "options": map[string]any{"max": n(3)}, "accepted": false},
		{"id": "code-points.more.3", "format": "code-points-more-than", "octets": "c3", "options": map[string]any{"max": n(0)}, "accepted": true},
	}},
	{"words", []map[string]any{
		{"id": "words.a.1", "format": "word", "input": "abc", "accepted": map[string]any{"word": "abc"}, "written": "abc"},
		{"id": "words.r.1", "format": "word", "input": "abC", "refused": map[string]any{"reason": "CHARACTER", "index": n(2)}},
		{"id": "words.r.2", "format": "word", "input": "", "refused": map[string]any{"reason": "EMPTY", "index": n(0)}},
		{"id": "words.r.3", "format": "word", "input": "secret\u00e9", "refused": map[string]any{"reason": "CHARACTER", "index": n(6)}},
		{"id": "words.v.1", "format": "word", "value": map[string]any{"word": "hello"}, "written": "hello"},
		{"id": "words.v.2", "format": "word", "value": map[string]any{"word": "Hidden"}, "refused": map[string]any{"reason": "CHARACTER"}},
	}},
	// The family sorts first, so that the hub's tool plants the reason of a value written on its
	// case of a lone surrogate, which the port skips by two declarations.
	{"choice-pairs", []map[string]any{
		{"id": "choice-pairs.a.1", "format": "pair", "input": "key=val", "accepted": map[string]any{"key": "key", "value": "val"}, "written": "key=val"},
		{"id": "choice-pairs.r.1", "format": "pair", "input": "keyval", "refused": map[string]any{"reason": "SEPARATOR", "index": n(6)}},
		{"id": "choice-pairs.r.2", "format": "pair", "input": "key=vAl", "refused": map[string]any{"reason": "WORD", "index": n(4)}},
		// A run of the grammar's punctuation alone, which no move of a letter or a digit changes.
		{"id": "choice-pairs.r.3", "format": "pair", "input": "a===b", "refused": map[string]any{"reason": "WORD", "index": n(2)}},
		{"id": "choice-pairs.v.1", "format": "pair", "value": map[string]any{"key": "abc", "value": "def"}, "written": "abc=def"},
		{"id": "choice-pairs.v.3", "format": "pair", "value": map[string]any{"key": Lone{0x61, 0x62, 0xD800}, "value": "def"}, "refused": map[string]any{"reason": "SURROGATE"}},
		{"id": "choice-pairs.v.2", "format": "pair", "value": map[string]any{"key": "abcdef", "value": "Cde"}, "refused": map[string]any{"reason": "WORD"}},
	}},
	{"word-texts", []map[string]any{
		{"id": "word-texts.a.1", "format": "word-text", "input": "abc", "accepted": "abc"},
		{"id": "word-texts.r.1", "format": "word-text", "input": "abC", "refused": map[string]any{"reason": "CHARACTER", "index": n(2)}},
		{"id": "word-texts.r.2", "format": "word-text", "input": "", "refused": map[string]any{"reason": "EMPTY", "index": n(0)}},
	}},
	{"digit-names", []map[string]any{
		{"id": "digit-names.n.1", "format": "digit-name", "options": map[string]any{"digit": n(3)}, "input": "", "accepted": "three"},
		{"id": "digit-names.n.2", "format": "digit-name", "options": map[string]any{"digit": n(10)}, "input": "", "refused": map[string]any{"reason": "RANGE"}},
	}},
}

// madeCaps is each capability's figure, counted from the cases as the README states it.
func madeCaps(families []madeFamily) [][2]any {
	count := func(of func(c map[string]any) bool) int {
		total := 0
		for _, f := range families {
			for _, c := range f.cases {
				if of(c) {
					total++
				}
			}
		}
		return total
	}
	refusedFor := func(c map[string]any, reason string) bool {
		r, _ := c["refused"].(map[string]any)
		_, isValue := c["value"]
		return isValue && r["reason"] == reason
	}
	return [][2]any{
		{"octets", count(func(c map[string]any) bool { _, ok := c["octets"]; return ok })},
		{"lone_surrogates", count(func(c map[string]any) bool { _, ok := c["input"].(Lone); return ok || holdsLone(c["value"]) })},
		{"NEGATIVE", count(func(c map[string]any) bool { return refusedFor(c, "NEGATIVE") })},
		{"RANGE", count(func(c map[string]any) bool { return refusedFor(c, "RANGE") })},
		{"SURROGATE", count(func(c map[string]any) bool { return refusedFor(c, "SURROGATE") })},
		{"write_options", count(func(c map[string]any) bool {
			_, v := c["value"]
			o, _ := c["options"].(map[string]any)
			_, plus := o["allow_plus"]
			return v && len(o) > 0 && !(plus && len(o) == 1)
		})},
		{"write_reasons", count(func(c map[string]any) bool { _, v := c["value"]; _, r := c["refused"]; return v && r })},
		{"count", count(func(c map[string]any) bool { r, _ := c["refused"].(map[string]any); _, ok := r["count"]; return ok })},
		{"code_points", count(func(c map[string]any) bool { return strings.HasPrefix(c["format"].(string), "code-points") })},
	}
}

func madeReadme(families []madeFamily) string {
	var caps, rows []string
	for _, c := range madeCaps(families) {
		caps = append(caps, fmt.Sprintf("| `%s` | %d | made up |", c[0], c[1]))
	}
	total := 0
	for _, f := range families {
		rows = append(rows, fmt.Sprintf("| [`%s`](%s.json) | %d | made up |", f.name, f.name, len(f.cases)))
		total += len(f.cases)
	}
	return `# The made-up suite

The cases are written to version 3 of the case format.

` + beginMarker + `
The contract, which this made-up hub does not restate.
` + endMarker + `

## The formats

| Format | Reads | ` + "`accepted`" + ` holds |
|---|---|---|
| ` + "`count`" + ` | ASCII digits | ` + "`n`" + ` |
| ` + "`word`" + ` | ASCII lower-case letters | ` + "`word`" + ` |
| ` + "`code-points`" + ` | a text, and octets | an integer |
| ` + "`code-points-more-than`" + ` | a text, and octets | ` + "`true` or `false`" + ` |
| ` + "`digit-name`" + ` | no text | the name |
| ` + "`pair`" + ` | two words and ` + "`=`" + ` | ` + "`key` and `value`" + ` |
| ` + "`word-text`" + ` | ASCII lower-case letters | the text |

## The writer's reasons

| Reason | Of | What is wrong |
|---|---|---|
| ` + "`NEGATIVE`" + ` | ` + "`count`" + ` | a count below zero |
| ` + "`RANGE`" + ` | ` + "`count`" + ` | a count past 2^31 - 1 |
| ` + "`SURROGATE`" + ` | ` + "`pair`" + ` | a word of a lone surrogate |

## The writer's options

| Option | Of |
|---|---|
| ` + "`allow_plus`" + ` | ` + "`count`" + ` |

## The bounds of a run of digits

| Option | Of | Reason |
|---|---|---|
| ` + "`max_digits`" + ` | ` + "`count`" + ` | ` + "`CHARACTER`" + ` |

## The reasons

| Reason | Format | ` + "`index`" + ` |
|---|---|---|
| ` + "`CHARACTER`" + ` | ` + "`count`, `word`, `word-text`" + ` | that character |
| ` + "`EMPTY`" + ` | ` + "`count`, `word`, `word-text`" + ` | the text's length |
| ` + "`RANGE`" + ` | ` + "`count`, `digit-name`" + ` | the first digit, or none |
| ` + "`SEPARATOR`" + ` | ` + "`pair`" + ` | the text's length |
| ` + "`WORD`" + ` | ` + "`pair`" + ` | the word's start |

## The options

| Option | Of | Admits |
|---|---|---|
| ` + "`min_length`, `max_length`" + ` | ` + "`count`" + ` | a length |
| ` + "`max_digits`" + ` | ` + "`count`" + ` | digits |
| ` + "`max`" + ` | ` + "`count`, `code-points-more-than`" + ` | a count |
| ` + "`allow_plus`" + ` | ` + "`count`" + ` | a ` + "`+`" + ` |
| ` + "`digit`" + ` | ` + "`digit-name`" + ` | a digit |

## The length of a text

| Option | Admits | Where a case does not set it |
|---|---|---|
| ` + "`min_length`" + ` | a text of at least this length, 0 or more | any length |
| ` + "`max_length`" + ` | a text of at most this length, 1 to 64 | 8 |

## The names of digits

A case of ` + "`digit-name`" + ` asks the name of the digit its option ` + "`digit`" + ` sets.

## The capabilities

` + "`code_points`" + ` is the hub's own: a case of a format of code points marks it.

| Capability | Cases | A port lacks it where |
|---|---:|---|
` + strings.Join(caps, "\n") + `

## The families

| Family | Cases | What it aims at |
|---|---:|---|
` + strings.Join(rows, "\n") + `
| Total | ` + strconv.Itoa(total) + ` | |

## The limits

| Refusal | Reads | What it holds | Bound |
|---|---|---|---|
| ` + "`RANGE`" + ` | ` + "`count`" + ` | a count | 2^31 - 1 |

| ` + "`max_length`" + ` of | Default | Ceiling |
|---|---:|---:|
| ` + "`count`" + ` | 8 | 64 |
`
}

// writeMadeHub is the made-up hub, its README and its files, as a fetch leaves one under root.
func writeMadeHub(t testing.TB, root string, families []madeFamily, pin string) string {
	t.Helper()
	dir := filepath.Join(root, "conformance", "cases")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", madeReadme(families))
	for _, f := range families {
		var nodes []node
		for _, c := range f.cases {
			nodes = append(nodes, nodeOf(c))
		}
		write(f.name+".json", fileText(f.name, "The made-up "+f.name+".", nodes))
	}
	if err := os.WriteFile(filepath.Join(root, "PIN"), []byte(pin+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// ── the made-up adapter ─────────────────────────────────────────────────────────────────────

func madeIsInt(v any) bool  { _, ok := v.(int64); return ok }
func madeIsBool(v any) bool { _, ok := v.(bool); return ok }
func madeIsText(v any) bool { _, ok := v.(string); return ok }

func madeIsCount(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) == 1 && madeIsInt(m["n"])
}

type madeAnswered struct{}

func madeValueFunction(calls *Calls) []any {
	return []any{func(n int64) any { calls.Of = append(calls.Of, []any{n}); return madeAnswered{} }}
}

func madeThrough(v any, calls *Calls) (any, error) {
	if _, ok := v.(madeAnswered); !ok || len(calls.Of) != 1 {
		return nil, fmt.Errorf("the value function was called %d times", len(calls.Of))
	}
	return map[string]any{"n": calls.Of[0][0]}, nil
}

func madeString(v any, _ *Calls) (any, error) {
	if s, ok := v.(string); ok {
		return s, nil
	}
	return nil, fmt.Errorf("a %T", v)
}

func madeCountFields(v any) (any, error) {
	c, ok := v.(Count)
	if !ok {
		return nil, fmt.Errorf("a %T, not a Count", v)
	}
	return map[string]any{"n": c.N}, nil
}

// madeCountFieldsAsk is the fields of a count, by its accessor asked through the Asker.
func madeCountFieldsAsk(v any, ask *Asker) (any, error) {
	c, ok := v.(Count)
	if !ok {
		return nil, fmt.Errorf("a %T, not a Count", v)
	}
	out, err := ask.Call(Count.Int, c)
	if err != nil {
		return nil, err
	}
	return map[string]any{"n": out[0]}, nil
}

func madeCountOptions(options map[string]any, callers *Callers) (any, error) {
	o := CountOptions{AllowPlus: options["allow_plus"] == true}
	for name, into := range map[string]**int64{"min_length": &o.MinLength, "max_length": &o.MaxLength,
		"max_digits": &o.MaxDigits, "max": &o.Max} {
		if v, ok := options[name].(int64); ok {
			*into = &v
		}
	}
	if callers != nil {
		o.ReadRefusal, _ = callers.Read.(CountReadRefusal)
		o.WriteRefusal, _ = callers.Write.(CountWriteRefusal)
	}
	return o, nil
}

func madeHanded(method string, h map[string]any) PortRefusal {
	p := PortRefusal{Index: -1, Count: -1}
	index, _ := h["index"].(int)
	bound, _ := h["bound"].(int64)
	switch method {
	case "Syntax":
		p.Kind, p.Name, p.Index = KindSyntax, fmt.Sprint(h["reason"]), index
	case "Length":
		count, _ := h["count"].(int64)
		p.Kind, p.Name, p.Count, p.Bound = KindConstraint, fmt.Sprint(h["constraint"]), count, bound
	case "Bound":
		p.Kind, p.Name, p.Bound = KindConstraint, fmt.Sprint(h["constraint"]), bound
	case "Limit":
		p.Kind, p.Name, p.Index, p.Bound = KindLimit, fmt.Sprint(h["limit"]), index, bound
	case "Unwritable":
		p.Kind, p.Name = KindUnwritable, fmt.Sprint(h["reason"])
	}
	return p
}

func madeRefusal(err error) (PortRefusal, bool) {
	switch e := err.(type) {
	case *CountSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *OtherSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *CountConstraintError:
		p := PortRefusal{Kind: KindConstraint, Name: string(e.Constraint), Index: -1, Count: e.Count}
		if e.Bound != -1 {
			p.Bound = e.Bound
		}
		return p, true
	case *CountLimitError:
		return PortRefusal{Kind: KindLimit, Name: string(e.Limit), Index: e.Index, Count: -1, Bound: e.Bound}, true
	case *CountTextError:
		return PortRefusal{Kind: KindUnwritable, Name: string(e.Reason), Index: -1, Count: -1}, true
	case *WordSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *PairSyntaxError:
		return PortRefusal{Kind: KindSyntax, Name: string(e.Reason), Index: e.Index, Count: -1}, true
	case *strconv.NumError:
		index, _ := strconv.Atoi(e.Num)
		return PortRefusal{Kind: KindSyntax, Name: e.Func, Index: index, Count: -1}, true
	}
	return PortRefusal{}, false
}

type madeCallerRead struct{ c *Caller }

func (r madeCallerRead) Syntax(text string, from, to int, f *CountFormat, reason CountReason, index int) error {
	return r.c.Call("Syntax", text, from, to, f, reason, index)
}

func (r madeCallerRead) Length(text string, from, to int, f *CountFormat, constraint CountConstraint, count, bound int64) error {
	return r.c.Call("Length", text, from, to, f, constraint, count, bound)
}

func (r madeCallerRead) Bound(text string, from, to int, f *CountFormat, constraint CountConstraint, bound int64) error {
	return r.c.Call("Bound", text, from, to, f, constraint, bound)
}

func (r madeCallerRead) Limit(text string, from, to int, f *CountFormat, limit CountLimit, bound int64, index int) error {
	return r.c.Call("Limit", text, from, to, f, limit, bound, index)
}

type madeCallerWrite struct{ c *Caller }

func (w madeCallerWrite) Syntax(text string, f *CountFormat, reason CountReason, index int) error {
	return w.c.Call("Syntax", text, f, reason, index)
}

func (w madeCallerWrite) Length(f *CountFormat, constraint CountConstraint, count, bound int64) error {
	return w.c.Call("Length", f, constraint, count, bound)
}

func (w madeCallerWrite) Bound(text string, f *CountFormat, constraint CountConstraint, bound int64) error {
	return w.c.Call("Bound", text, f, constraint, bound)
}

func (w madeCallerWrite) Unwritable(f *CountFormat, reason CountTextReason) error {
	return w.c.Call("Unwritable", f, reason)
}

func (w madeCallerWrite) Limit(text string, f *CountFormat, limit CountLimit, bound int64, index int) error {
	return w.c.Call("Limit", text, f, limit, bound, index)
}

var madeAround = struct {
	strings   [2]string
	octets    [2][]byte
	continues [2]string
}{[2]string{"\U0001F40D\xff", "\xfe\U0001F980"}, [2][]byte{[]byte("\xc2\xa7\xff"), []byte("\xfe\xe2\x80\xa0")}, [2]string{"1", "0"}}

func madeCountFormat() *FormatAdapter {
	return &FormatAdapter{
		Listing: Listing{
			Options: map[string]Shape{"min_length": madeIsInt, "max_length": madeIsInt, "max_digits": madeIsInt,
				"max": madeIsInt, "allow_plus": madeIsBool},
			Reasons:         map[string]bool{"CHARACTER": true, "EMPTY": true, "RANGE": true},
			Constraints:     []string{"min_length", "max_length", "max"},
			Value:           madeIsCount,
			Defaults:        []string{"max_length"},
			Writes:          true,
			WritesValue:     true,
			TextConstraints: []string{"min_length", "max_length"},
			WriterReasons:   []string{"NEGATIVE", "RANGE"},
			WriterOptions:   []string{"allow_plus"},
			Limits:          []string{"RANGE"},
			DigitBounds:     map[string]string{"max_digits": "CHARACTER"},
		},
		Factory:      NewCountFormat,
		Options:      madeCountOptions,
		StandardName: "StandardCount",
		Standard:     StandardCount,
		Reads: []Read{
			{Name: "Parse", Kind: Raising},
			{Name: "TryParse", Kind: Quiet},
			{Name: "Valid", Kind: Whether},
			{Name: "ParseString", Kind: Raising, Answer: madeString, Expected: func(_ any, text string) any { return text }},
			{Name: "ParseCountValue", Func: [3]any{ParseCountValue[any], ParseCountValueRange[any], ParseCountValueBytes[any]},
				Kind: Raising, Extra: madeValueFunction, Answer: madeThrough},
			{Name: "ParseCount", Func: [3]any{CountGrammar.ParseCount}, Kind: Raising,
				Receiver: func(f any) any { return f.(*CountFormat).Grammar() }},
		},
		Unasked: map[string]string{"Grammar": "the receiver of the read ParseCount, which its Receiver makes"},
		Writes: []Write{
			{"Append", func(_, held any) ([]any, bool) { return []any{held}, true }, "Writable", nil},
			{"AppendInt", func(fields, _ any) ([]any, bool) { return []any{fields.(map[string]any)["n"]}, true }, "WritableInt", nil},
			{Name: "CountOctets", Func: CountOctets, Args: func(fields, _ any) ([]any, bool) { return []any{fields.(map[string]any)["n"]}, true }},
			{Name: "CountText", Func: CountText, Args: func(fields, _ any) ([]any, bool) { return []any{fields.(map[string]any)["n"]}, true }},
		},
		UnderNoOption: map[string]string{"CountText": "a function of the value alone"},
		WriteText:     &WriteText{"AppendString", "WritableString"},
		Refusals:      [2]reflect.Type{reflect.TypeFor[CountReadRefusal](), reflect.TypeFor[CountWriteRefusal]()},
		Callers:       func(r, w *Caller) (any, any) { return madeCallerRead{r}, madeCallerWrite{w} },
		Handed:        madeHanded,
		RefusalTypes: map[Kind]reflect.Type{
			KindSyntax:     reflect.TypeFor[*CountSyntaxError](),
			KindConstraint: reflect.TypeFor[*CountConstraintError](),
			KindLimit:      reflect.TypeFor[*CountLimitError](),
			KindUnwritable: reflect.TypeFor[*CountTextError](),
		},
		OptionsRefusal: reflect.TypeOf(errors.New("")),
		Value:          func(fields any) (any, error) { return Count{fields.(map[string]any)["n"].(int64)}, nil },
		FieldsAsk:      madeCountFieldsAsk,
		Around:         madeAround.strings,
		AroundOctets:   madeAround.octets,
		Continues:      madeAround.continues,
		DigitRun: func(option, text string, _ map[string]any) (int64, bool) {
			return int64(len(text)), option == "max_digits"
		},
		Spelling: func(_ *Case, fields any) (string, bool) {
			v := fields.(map[string]any)["n"].(int64)
			return strconv.FormatInt(v, 10), v >= 0
		},
		ValueTexts: func(*Case, any) []string { return nil },
	}
}

func madeWordFormat() *FormatAdapter {
	isWord := func(v any) bool {
		m, ok := v.(map[string]any)
		return ok && len(m) == 1 && madeIsText(m["word"])
	}
	return &FormatAdapter{
		Listing:      Listing{Options: map[string]Shape{}, Reasons: map[string]bool{"CHARACTER": true, "EMPTY": true}, Value: isWord, Writes: true, WritesValue: true},
		Factory:      NewWordFormat,
		Options:      func(map[string]any, *Callers) (any, error) { return WordOptions{}, nil },
		StandardName: "StandardWord",
		Standard:     StandardWord,
		Reads: []Read{{Name: "Parse", Kind: Raising}, {Name: "Valid", Kind: Whether},
			{Name: "TryParse", Kind: Quiet, Forms: []Form{FormString, FormRange}}},
		Writes:         []Write{{"Append", func(_, held any) ([]any, bool) { return []any{held}, true }, "Writable", nil}},
		RefusalTypes:   map[Kind]reflect.Type{KindSyntax: reflect.TypeFor[*WordSyntaxError]()},
		OptionsRefusal: reflect.TypeOf(errors.New("")),
		Value:          func(fields any) (any, error) { return fields.(map[string]any)["word"], nil },
		Fields: func(v any) (any, error) {
			if s, ok := v.(string); ok {
				return map[string]any{"word": s}, nil
			}
			return nil, fmt.Errorf("a %T, not a string", v)
		},
		Around:       madeAround.strings,
		AroundOctets: madeAround.octets,
		Continues:    [2]string{"a", "c"},
		HiddenParts:  madeFirstTwo,
	}
}

// madeFirstTwo is the first two code points of a case's input.
func madeFirstTwo(c *Case) []string { return []string{string(c.Input[:min(2, len(c.Input))])} }

// madeWordTextFormat is the format word whose value is its text as given, written by the write of
// the text alone.
func madeWordTextFormat() *FormatAdapter {
	fa := madeWordFormat()
	fa.Listing = Listing{Options: map[string]Shape{}, Reasons: map[string]bool{"CHARACTER": true, "EMPTY": true},
		Value: madeIsText, Writes: true, WritesByText: true}
	fa.Value, fa.Fields = nil, nil
	return fa
}

func madePairFormat() *FormatAdapter {
	isWord := func(v any) bool {
		_, lone := v.(Lone)
		return madeIsText(v) || lone
	}
	return &FormatAdapter{
		Listing: Listing{Options: map[string]Shape{}, Reasons: map[string]bool{"SEPARATOR": true, "WORD": true},
			Value: func(v any) bool {
				m, ok := v.(map[string]any)
				return ok && len(m) == 2 && isWord(m["key"]) && isWord(m["value"])
			}, Writes: true, WritesValue: true, WriterReasons: []string{"SURROGATE"}},
		Reads: []Read{{Name: "ParsePair", Func: [3]any{ParsePair, ParsePairRange}, Kind: Raising}},
		Writes: []Write{
			{Name: "PairText", Func: PairText, Args: func(fields, _ any) ([]any, bool) {
				m := fields.(map[string]any)
				key, isKey := m["key"].(string)
				value, isValue := m["value"].(string)
				return []any{key, value}, isKey && isValue
			}},
			{Name: "Text", Func: Pair.Text, Args: func(_, held any) ([]any, bool) { return []any{held}, true }},
		},
		RefusalTypes: map[Kind]reflect.Type{KindSyntax: reflect.TypeFor[*PairSyntaxError]()},
		Value: func(fields any) (any, error) {
			m := fields.(map[string]any)
			key, isKey := m["key"].(string)
			value, isValue := m["value"].(string)
			if !isKey || !isValue {
				return nil, errors.New("a word of a lone surrogate")
			}
			return Pair{key, value}, nil
		},
		Fields: func(v any) (any, error) {
			p, ok := v.(Pair)
			if !ok {
				return nil, fmt.Errorf("a %T, not a Pair", v)
			}
			return map[string]any{"key": p.Key, "value": p.Value}, nil
		},
		Around:       madeAround.strings,
		AroundOctets: madeAround.octets,
		Continues:    [2]string{"k", "v"},
	}
}

func madeFunctionFormat(read Read, options map[string]Shape, value Shape) *FormatAdapter {
	return &FormatAdapter{
		Listing:      Listing{Options: options, Reasons: map[string]bool{}, Value: value},
		Reads:        []Read{read},
		Around:       madeAround.strings,
		AroundOctets: madeAround.octets,
		Continues:    madeAround.continues,
	}
}

func madeDigitName(c *Case, ask *Asker) []string {
	got, err := ask.Call(DigitName, c.Options["digit"])
	if err != nil {
		return []string{"DigitName: " + err.Error()}
	}
	name, named := got[0].(string), got[1].(bool)
	switch {
	case c.Refused != nil && named:
		return []string{fmt.Sprintf("DigitName answered %q, expected none", name)}
	case c.Refused == nil && (!named || name != c.Accepted):
		return []string{fmt.Sprintf("DigitName answered %q, expected %v", name, c.Accepted)}
	}
	return nil
}

func madeAdapter() *Adapter {
	return &Adapter{
		Hub: "ltr8-made-up", Pin: madePin, Source: "madeup_test.go",
		Formats: map[string]*FormatAdapter{
			"count":     madeCountFormat(),
			"word":      madeWordFormat(),
			"word-text": madeWordTextFormat(),
			"pair":      madePairFormat(),
			"code-points": madeFunctionFormat(Read{Name: "CodePoints", Func: [3]any{CodePoints, nil, CodePointsBytes},
				BytesAlone: true, Kind: Plain, Answer: func(v any, _ *Calls) (any, error) { return v, nil }},
				map[string]Shape{}, madeIsInt),
			"code-points-more-than": madeFunctionFormat(Read{Name: "CodePointsMoreThan",
				Func: [3]any{CodePointsMoreThan, nil, CodePointsMoreThanBytes}, BytesAlone: true, Kind: Plain,
				Options: func(o map[string]any) []any { return []any{o["max"]} },
				Answer:  func(v any, _ *Calls) (any, error) { return v, nil }},
				map[string]Shape{"max": madeIsInt}, madeIsBool),
			"digit-name": {
				Listing:      Listing{Options: map[string]Shape{"digit": madeIsInt}, Reasons: map[string]bool{"RANGE": false}, Value: madeIsText, NoText: true},
				More:         madeDigitName,
				MoreRequired: func(*Case) []string { return []string{"DigitName"} },
			},
		},
		Counts:     madeCounts,
		SetAside:   map[string]string{"Count.Digits": "a method of the value a read answers, which no case states; TestEachExportIsAskedOrSetAside"},
		FieldsAsks: []string{"Count.Int"},
		Refusal:    madeRefusal,
		Declared: map[string]string{capLone: "a Go string is of bytes, and holds no lone surrogate",
			"SURROGATE": "a Go string holds no lone surrogate, which a word of the reason holds"},
		Wraps: map[reflect.Type][]reflect.Type{reflect.TypeFor[*PairSyntaxError](): {reflect.TypeFor[*WordSyntaxError]()}},
		Own: map[string]func(*Case) bool{
			"code_points": func(c *Case) bool { return strings.HasPrefix(c.Format, "code-points") },
		},
		Differences: map[string]Difference{
			"count-reads.differs.1": {Why: "the made-up library reads a leading zero",
				Gives: map[string]any{"accepted": map[string]any{"n": int64(7)}, "written": "7"}},
		},
		Sections: map[string]Section{
			"The names of digits": {Asks: map[string]int{"DigitName": 2}},
		},
	}
}

var madeCounts = Counts{Run: 54, Skipped: map[string]int{capLone: 2, "SURROGATE": 1}, Asked: map[string]int{
	"Append(into a full slice)":                               64,
	"Append(into a full slice) again":                         6,
	"Append(into room)":                                       64,
	"Append(into room) again":                                 6,
	"AppendInt(into a full slice)":                            52,
	"AppendInt(into a full slice) again":                      6,
	"AppendInt(into room)":                                    52,
	"AppendInt(into room) again":                              6,
	"AppendString(into a full slice)":                         77,
	"AppendString(into room)":                                 77,
	"CodePoints(a string)":                                    3,
	"CodePointsBytes(whole)":                                  3,
	"CodePointsMoreThan(a string)":                            3,
	"CodePointsMoreThanBytes(whole)":                          3,
	"DigitName":                                               2,
	"NewCountFormat":                                          2,
	"NewCountFormat with the reader's refusals":               2,
	"Parse(a string)":                                         99,
	"ParseBytes(among octets of no UTF-8)":                    99,
	"ParseBytes(among what it reads)":                         99,
	"ParseBytes(cut at its end)":                              99,
	"ParseBytes(whole)":                                       99,
	"ParseBytes(with room past it)":                           99,
	"ParseCountValue(a string)":                               85,
	"ParseCountValueBytes(among octets of no UTF-8)":          85,
	"ParseCountValueBytes(among what it reads)":               85,
	"ParseCountValueBytes(cut at its end)":                    85,
	"ParseCountValueBytes(whole)":                             85,
	"ParseCountValueBytes(with room past it)":                 85,
	"ParseCountValueRange(among no UTF-8)":                    85,
	"ParseCountValueRange(among what it reads)":               85,
	"ParseRange(among no UTF-8)":                              99,
	"ParseRange(among what it reads)":                         99,
	"ParseString(a string)":                                   85,
	"ParseStringBytes(among octets of no UTF-8)":              85,
	"ParseStringBytes(among what it reads)":                   85,
	"ParseStringBytes(cut at its end)":                        85,
	"ParseStringBytes(whole)":                                 85,
	"ParseStringBytes(with room past it)":                     85,
	"ParseStringRange(among no UTF-8)":                        85,
	"ParseStringRange(among what it reads)":                   85,
	"TryParse(a string)":                                      99,
	"TryParseBytes(among octets of no UTF-8)":                 85,
	"TryParseBytes(among what it reads)":                      85,
	"TryParseBytes(cut at its end)":                           85,
	"TryParseBytes(whole)":                                    85,
	"TryParseBytes(with room past it)":                        85,
	"TryParseRange(among no UTF-8)":                           99,
	"TryParseRange(among what it reads)":                      99,
	"Valid(a string)":                                         99,
	"ValidBytes(among octets of no UTF-8)":                    99,
	"ValidBytes(among what it reads)":                         99,
	"ValidBytes(cut at its end)":                              99,
	"ValidBytes(whole)":                                       99,
	"ValidBytes(with room past it)":                           99,
	"ValidRange(among no UTF-8)":                              99,
	"ValidRange(among what it reads)":                         99,
	"Writable":                                                64,
	"Writable again":                                          6,
	"WritableInt":                                             52,
	"WritableInt again":                                       6,
	"WritableString":                                          77,
	"by NewCountFormat":                                       1306,
	"by NewCountFormat with the reader's refusals":            1289,
	"by StandardCount":                                        687,
	"by the package":                                          34,
	"read again":                                              2,
	"read back":                                               10,
	"by NewWordFormat":                                        172,
	"by StandardWord":                                         172,
	"NewCountFormat with the reader's read refusal alone":     2,
	"NewCountFormat with the reader's write refusal alone":    2,
	"by NewCountFormat with the reader's read refusal alone":  185,
	"by NewCountFormat with the reader's write refusal alone": 1104,
	"CountOctets":                                             52,
	"CountOctets again":                                       6,
	"PairText":                                                3,
	"ParsePair(a string)":                                     4,
	"Text":                                                    3,
	"ParseCountValueRange(among characters past U+FFFF)":      85,
	"ParseRange(among characters past U+FFFF)":                99,
	"ParseStringRange(among characters past U+FFFF)":          85,
	"TryParseRange(among characters past U+FFFF)":             99,
	"ValidRange(among characters past U+FFFF)":                99,
	"ParsePairRange(among characters past U+FFFF)":            4,
	"ParsePairRange(among no UTF-8)":                          4,
	"ParsePairRange(among what it reads)":                     4,
	"ParseCount(a string)":                                    85,
	"CountText":                                               22,
	"CountText again":                                         2,
	"Count.Int":                                               801,
}}

// madeHub is the made-up hub written under a directory of the test's, opened by the adapter.
func madeHub(t testing.TB, change ...func(a *Adapter)) *Hub {
	t.Helper()
	a := madeAdapter()
	for _, c := range change {
		c(a)
	}
	return openHub(a, writeMadeHub(t, t.TempDir(), madeCases, madePin))
}

// planted is the made-up library with the faults names planted, until the test ends.
func planted(t testing.TB, names ...string) {
	t.Helper()
	for _, name := range names {
		madeBugs[name] = true
	}
	t.Cleanup(func() {
		for _, name := range names {
			delete(madeBugs, name)
		}
		clear(madeHidden)
	})
}

// ── the tests ───────────────────────────────────────────────────────────────────────────────

func TestTheMadeUpSuitePasses(t *testing.T) {
	l := madeHub(t).run(true, true, nil)
	if !l.ok() {
		t.Fatal(l.text())
	}
	t.Log(l.text())
}

// madeFaults is what a run of the made-up suite gives: each case failed, by its first line, and
// each fault.
func madeFaults(l *Line) []string {
	var out []string
	for _, id := range sortedKeys(l.failed) {
		for _, line := range l.failed[id] {
			out = append(out, id+": "+line)
		}
	}
	return append(out, l.faults...)
}

// The faults planted in the made-up library, each with the words of the hold that fails it,
// grouped by the holds of the reader's brief.
var madePlants = []struct{ hold, bug, words string }{
	{"an answer compared", "value", `Parse(a string) read {"n": 13}, expected {"n": 12}`},
	{"an answer compared", "code-points", "CodePoints(a string) read 1, expected 0"},
	{"an answer compared", "more-than", "CodePointsMoreThan(a string) read true, expected false"},
	{"an answer compared", "name", `DigitName answered "threes", expected three`},
	{"an answer compared", "value-fn-twice", "the value function was called 2 times"},
	{"an answer compared", "value-fn-refused", "called the value function of a text it refused"},
	{"a refusal held whole", "index", "the index 2, expected syntax CHARACTER at 1"},
	{"a refusal held whole", "reason", "refused with syntax EMPTY: another kind or name, expected syntax CHARACTER at 1"},
	{"a refusal held whole", "count-wrong", "the count 10, expected constraint max_length at no index of the count 9"},
	{"a refusal held whole", "count-missing", "the count -1, expected constraint max_length"},
	{"a refusal held whole", "bound-missing", "no bound, where the bound is 8"},
	{"a refusal held whole", "limit-bound", "the bound 2147483648, expected limit RANGE at 0"},
	{"a refusal held whole", "subclass", "refused with a *hubsuite_test.OtherSyntaxError, no refusal the adapter states"},
	{"a refusal held whole", "foreign", "refused with a *errors.errorString, no refusal the adapter states"},
	{"a refusal held whole", "options-type", "NewCountFormat refused with a *fmt.wrapError, expected a *errors.errorString"},
	{"a refusal held whole", "write-range-as-limit", "refused with limit RANGE: another kind or name, expected unwritable RANGE"},
	{"ranges and octets as Go has them", "looks-past-ffff", "NewCountFormat.ParseRange(among characters past U+FFFF) refused"},
	{"a read of another type", "grammar-index", "ParseCount(a string) refused with syntax CHARACTER: the index 2"},
	{"nothing of the input", "leak-around", "count-reads.r.1: NewCountFormat.ParseRange(among what it reads)'s refusal Error() holds a run of three code points of the text about the range"},
	{"nothing of the input", "leak-hex-run", "count-reads.r.5: NewCountFormat.Parse(a string)'s refusal Error() holds a run of three octets of the input in base16"},
	{"nothing of the input", "leak-hex", "count-reads.octets.1: NewCountFormat.ParseBytes(whole)'s refusal Error() holds the whole text"},
	{"nothing of the input", "leak-message", "Parse(a string)'s refusal Error() holds the whole text"},
	{"nothing of the input", "leak-char", "Error() holds a character of the input outside printable ASCII"},
	{"nothing of the input", "message-varies", "refusal message changes with the text where the refusal does not"},
	{"nothing of the input", "leak-gostring", "refusal %#v holds the whole text"},
	{"nothing of the input", "leak-field", "the error.held is the text read itself, the caller's own memory"},
	{"nothing of the input", "leak-copy", "the error.held holds the whole text"},
	{"nothing of the input", "leak-runes", "the error.held holds a run of the input's code points as integers"},
	{"nothing of the input", "leak-interface", "the error.held[1] is the text read itself"},
	{"nothing of the input", "leak-map-key", "the error.held[key] is the text read itself"},
	{"nothing of the input", "leak-deep", "the error.held.in.in.in.in.in is the text read itself"},
	{"nothing of the input", "leak-slice", "ParseBytes(among octets of no UTF-8)'s refusal the error.held is the octets read itself, the caller's own memory"},
	{"nothing of the input", "leak-octets-copy", "ParseBytes(whole)'s refusal the error.held holds octets of the input"},
	{"nothing of the input", "leak-octets-copy", "count-reads.octets.2: NewCountFormat.ParseBytes(whole)'s refusal the error.held holds octets of the input"},
	{"nothing of the input", "write-holds-dst", "count-writes.w.2: NewCountFormat.Append(into room)'s refusal the error.held is dst itself, the caller's own memory"},
	{"nothing of the input", "pair-write-memory", "choice-pairs.v.2: the package.PairText's refusal the error.word.held is a part of the value written itself, the caller's own memory"},
	{"nothing of the input", "pair-write-octets-message", "choice-pairs.v.2: the package.PairText's refusal Error() holds the octets the caller gave"},
	{"nothing of the input", "leak-run-bytes", "count-reads.r.5: NewCountFormat.Parse(a string)'s refusal the error.held holds octets of the input"},
	{"nothing of the input", "leak-ints", "count-reads.octets.1: NewCountFormat.ParseBytes(whole)'s refusal the error.held holds a run of the input's octets as integers"},
	{"nothing of the input", "leak-map-value", "the error.held[value] holds the whole text"},
	{"nothing of the input", "write-leak", "Append(into room)'s refusal Error() holds the text the write would write"},
	{"a write under no option", "text-wrong-41", `count-options.max.2: NewCountFormat.CountText is stated under no option, and answered "14" a case of options, where the standard format's Append answered`},
	{"nothing of the input", "write-leak-octets", "count-writes.w.3: NewCountFormat.Append(into room)'s refusal the error.held holds octets of the input"},
	{"nothing of the input", "leak-value", "Append(into room)'s refusal Error() holds a string of the value"},
	{"nothing of the input", "write-str-leak", "AppendString(into room)'s refusal Error() holds the whole text"},
	{"a caller's refusal", "caller-ignored", "the library's refusal, and not the reader's caller refusal"},
	{"a caller's refusal", "handed-copy", `the caller refusal was handed another text, "123"`},
	{"a caller's refusal", "handed-range", "the caller refusal was handed another from, 0"},
	{"a caller's refusal", "handed-fmt", "the caller refusal was handed another f, "},
	{"a caller's refusal", "handed-octets-whole", `ParseBytes(among octets of no UTF-8) refused with syntax CHARACTER: the caller refusal was handed another text, "\u00a7\xff123\xfe\u2020"`},
	{"a caller's refusal", "handed-fmt-write", "Append(into room) refused with unwritable NEGATIVE: the caller refusal was handed another f, "},
	{"a caller's refusal", "quiet-calls-refusal", "TryParse(a string) called the caller's refusal read Syntax, and it calls none"},
	{"a spelling out of bounds", "write-no-length", `Append(into room) wrote "1234", expected constraint min_length of the count 4`},
	{"a spelling out of bounds", "read-back", `the text written was read back as {"n": 1235}, and not {"n": 1234}`},
	{"ranges and octets", "ignores-from", "an index at no place: the port's index 0 is outside 5 to 8"},
	{"ranges and octets", "past-end", "the caller refusal was handed another to, 13"},
	{"ranges and octets", "octet-index", "an index at no place: the port's index 3 is outside 5 to 7"},
	{"ranges and octets", "aliases", "ParseStringBytes(whole) answered what changes when the octets read are overwritten"},
	{"ranges and octets", "write-wrong", `Append(into room) wrote "410", expected "41"`},
	{"ranges and octets", "write-drops-dst", "Append(into room) did not keep the octets below dst's length"},
	{"ranges and octets", "write-refused-dst", "AppendString(into room) refused, and answered a slice of length 0 and capacity 98, not dst's 2 and 98"},
	{"ranges and octets", "write-spare", "AppendString(into room) refused, and wrote past dst's length"},
	{"checks agree", "valid-lies", "Valid(a string) answered true, expected false"},
	{"checks agree", "try-answers", "TryParse(a string) refused, and answered hubsuite_test.Count{N:1} beside false, not the zero value"},
	{"checks agree", "writable-lies", "Writable answered true, expected false"},
	{"checks agree", "check-calls-refusal", "WritableInt called the caller's refusal"},
	{"an allowed difference", "no-difference", "count-reads.differs.1: listed as a difference, and the port answers as the hub does"},
	{"a run of three code points", "pair-message-three", "choice-pairs.r.2: the package.ParsePair(a string)'s refusal Error() holds a run of three code points of the whole text"},
	{"a refusal of options", "factory-panics", "count-options.bad.1: NewCountFormat: panicked: count: the length is past the ceiling"},
	{"a run of three code points", "pair-punctuation-three", "choice-pairs.r.3: the package.ParsePair(a string)'s refusal Error() holds a run of three code points of the whole text"},
	{"a part the adapter names", "word-leak-one", "words.r.1: NewWordFormat.Parse(a string)'s refusal changes with a part of the input the adapter names"},
	{"a bound handed", "count-handed-bound", "count-options.again.1: NewCountFormat with the reader's refusals.Parse(a string) refused with constraint MAX: the caller refusal was handed the bound 42"},
	{"the octets of a value", "pair-write-octets", "choice-pairs.v.2: the package.PairText's refusal the error.held holds octets of the input"},
	{"a factory's answer", "factory-beside", "count-options.bad.1: NewCountFormat: the factory answered a format beside its error"},
	{"a write that is a function", "pair-write-wrong", `the package.PairText wrote "abc:def", expected "abc=def"`},
	{"a write that is a function", "pair-method-wrong", `the package.Text wrote "def=abc", expected "abc=def"`},
	{"a write that is a function", "pair-write-beside", `the package.PairText refused, and answered "abcdef=" beside its refusal`},
	{"a write that is a function", "pair-write-char", "choice-pairs.v.2: the package.PairText's refusal words change with the value's strings where the refusal does not"},
	{"a write that is a function", "pair-write-leak", "the package.PairText's refusal Error() holds a string of the value"},
	{"a write that is a function", "count-octets-wrong", `NewCountFormat.CountOctets wrote "+5", expected "5"`},
	{"a refusal that wraps", "unwrap-foreign", "the refusal *hubsuite_test.PairSyntaxError holds an error inside it, a *errors.errorString, which the adapter does not state it may"},
	{"a refusal that wraps", "pair-inner-unmoved", "choice-pairs.r.2: the package.ParsePairRange(among no UTF-8)'s refusal holds syntax CHARACTER at 0 inside it, and the text read whole syntax CHARACTER at 5"},
	{"a refusal that wraps", "pair-inner-fewer", "ParsePairRange(among no UTF-8)'s refusal holds 0 refusals inside it, and 1 of the text read whole"},
	{"a refusal that wraps", "pair-inner-name", "ParsePairRange(among no UTF-8)'s refusal holds syntax EMPTY at 5 inside it, and the text read whole syntax CHARACTER at 5"},
	{"a refusal that wraps", "pair-inner-leak", "ParsePair(a string)'s refusal the error.word.held"},
	{"one caller refusal alone", "write-asks-read", "NewCountFormat with the reader's read refusal alone.AppendString(into room) refused with syntax CHARACTER: the reader's caller refusal, and not the library's"},
	{"one caller refusal alone", "read-asks-write", "NewCountFormat with the reader's write refusal alone.Parse(a string) refused with syntax CHARACTER: the reader's caller refusal, and not the library's"},
	{"the forms a read has", "word-try-range", "NewWordFormat.TryParseRange(among no UTF-8) refused, expected accepted"},
	{"a value of its text", "word-append-wrong", `word-texts.a.1: NewWordFormat.Append(into room) wrote "abcs", expected "abc"`},
	{"a value of its text", "word-append-accepts", `word-texts.r.1: NewWordFormat.Append(into room) wrote "abC", expected syntax CHARACTER`},
}

// Each fault planted in the made-up library fails the made-up suite by the hold that names it.
func TestEachFaultOfTheLibraryFailsByItsHold(t *testing.T) {
	root := writeMadeHub(t, t.TempDir(), madeCases, madePin)
	for _, p := range madePlants {
		t.Run(p.bug, func(t *testing.T) {
			planted(t, p.bug)
			l := openHub(madeAdapter(), root).run(true, true, nil)
			faults := madeFaults(l)
			if l.ok() || !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, p.words) }) {
				t.Fatalf("%s: no fault of %q in %d:\n%s", p.hold, p.words, len(faults), strings.Join(faults[:min(len(faults), 6)], "\n"))
			}
		})
	}
}

// The made-up library passes with none planted, and each plant above is of the library's own
// code: a name planted that the library reads not would pass.
func TestEveryPlantIsOfTheLibrary(t *testing.T) {
	source, err := os.ReadFile("madeup_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range madePlants {
		if !strings.Contains(string(source), `madeBug("`+p.bug+`")`) {
			t.Errorf("the library plants no %s", p.bug)
		}
	}
}

// A read whose forms are functions named otherwise than its name and the form's suffix states
// each form's name, and is asked, tallied and held by it; a form stated by a name its function
// does not have is a fault.
func TestAFormIsNamedByItsFunction(t *testing.T) {
	named := func(names [3]string) func(a *Adapter) {
		return func(a *Adapter) {
			r := &a.Formats["code-points"].Reads[0]
			r.Name, r.Named = "Counted", names
		}
	}
	h := madeHub(t, named([3]string{"CodePoints", "", "CodePointsBytes"}))
	if l := h.run(true, true, nil); !l.ok() {
		t.Error(l.text())
	}
	// The figures counted from the cases name each form by its function too.
	if departs := countedDeparts(t, h); len(departs) > 0 {
		t.Error(departs)
	}
	if faults := madeHub(t, named([3]string{"CodePointsBytes", "", "CodePointsBytes"})).faults; !holding(faults, "gives CodePoints as its form CodePointsBytes") {
		t.Error(faults)
	}
}

// A refusal of options at a step before the factory, which the adapter's Options answers, is the
// case's refusal where the adapter states its type, and a fault where it does not; and a panic of
// that step is a fault, stated or not.
func TestARefusalOfOptionsAtAStepIsStated(t *testing.T) {
	step := func(refuse func() error) func(a *Adapter) {
		return func(a *Adapter) {
			fa := a.Formats["count"]
			options := fa.Options
			fa.Options = func(o map[string]any, c *Callers) (any, error) {
				if n, ok := o["max_length"].(int64); ok && n > countCeiling {
					return nil, refuse()
				}
				return options(o, c)
			}
		}
	}
	refused := step(func() error { return &OtherSyntaxError{CountEmpty, 0} })
	panics := step(func() error { panic("count: a step") })
	// The step refuses with the factory's own type, errors.New's.
	factorys := step(func() error { return errors.New("count: a step") })
	stated := func(a *Adapter) {
		a.Formats["count"].StepRefusals = []reflect.Type{reflect.TypeFor[*OtherSyntaxError]()}
	}
	for _, each := range []struct {
		name    string
		bug     string
		changes []func(*Adapter)
		words   string
	}{
		{"stated", "", []func(*Adapter){refused, stated}, ""},
		{"not stated", "", []func(*Adapter){refused}, "count-options.bad.1: NewCountFormat: the adapter states no options"},
		{"a panic", "", []func(*Adapter){panics, stated}, "count-options.bad.1: NewCountFormat: the adapter states no options: the adapter's Options panicked: count: a step"},
		// The factory's refusal is held to OptionsRefusal alone, whatever a step may give.
		{"the factory refuses with the step's type", "factory-step-type", []func(*Adapter){stated},
			"count-options.bad.1: NewCountFormat refused with a *hubsuite_test.OtherSyntaxError, expected a *errors.errorString or, of the adapter's Options, a *hubsuite_test.OtherSyntaxError"},
		// A step's refusal is held to StepRefusals alone: the factory's type from Options is
		// none of them.
		{"a step refuses with the factory's type", "", []func(*Adapter){factorys, stated}, "count-options.bad.1: NewCountFormat: the adapter states no options: count: a step"},
		{"a step's type that no step returned", "", []func(*Adapter){stated}, "the adapter states *hubsuite_test.OtherSyntaxError as a refusal of a step of count's options, and no case's step refused with it"},
	} {
		if each.bug != "" {
			planted(t, each.bug)
		}
		l := madeHub(t, each.changes...).run(true, true, nil)
		delete(madeBugs, each.bug)
		faults := madeFaults(l)
		switch {
		case each.words == "" && !l.ok():
			t.Errorf("%s: %s", each.name, l.text())
		case each.words != "" && !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, each.words) }):
			t.Errorf("%s: no fault of %q in %v", each.name, each.words, faults[:min(len(faults), 6)])
		}
	}
}

// A writer's reason the port gives by a limit is held by the limit's name the adapter states,
// and is a fault where the adapter states none, or the port gives it as the reason.
func TestAWritersReasonGivenAsALimitIsHeldByName(t *testing.T) {
	root := writeMadeHub(t, t.TempDir(), madeCases, madePin)
	limits := func(a *Adapter) { a.Formats["count"].WriterLimits = map[string]string{"RANGE": "RANGE"} }
	a := madeAdapter()
	limits(a)
	if faults := madeFaults(openHub(a, root).run(false, true, nil)); !slices.ContainsFunc(faults, func(f string) bool {
		return strings.Contains(f, "refused with unwritable RANGE: another kind or name, expected limit RANGE")
	}) {
		t.Fatal(faults)
	}
	planted(t, "write-range-as-limit")
	if faults := madeFaults(openHub(a, root).run(false, true, nil)); len(faults) > 0 {
		t.Fatal(faults)
	}
}

// The reader's holds of the entry points, over the made-up suite: each entry planted wrong fails
// its case, each entry left out fails by the shape, and the library's refusal answered by a format
// made with the reader's caller refusals fails each case of the sample.
func TestTheEntriesOfTheMadeUpLibraryAreHeld(t *testing.T) {
	h := madeHub(t)
	if survivors := plantedWrongSurvivors(h); len(survivors) > 0 {
		t.Fatal(survivors)
	}
	if survivors := leftOutSurvivors(h); len(survivors) > 0 {
		t.Fatal(survivors)
	}
	if passed := callerAsLibraryPassed(h); len(passed) > 0 {
		t.Fatal(passed)
	}
	if len(askedFirst(h)) < 40 {
		t.Fatalf("%d entries asked", len(askedFirst(h)))
	}
}

// The made-up adapter's figures are those a count of its case files makes.
func TestTheMadeUpFiguresAreCountedFromTheCases(t *testing.T) {
	if departs := countedDeparts(t, madeHub(t)); len(departs) > 0 {
		t.Fatal(departs)
	}
}

// Each table of the made-up README, planted, is a fault of the hold that reads it; its tables of
// one row are planted by a name renamed.
func TestEachTableOfTheMadeUpReadmeIsHeldBothWays(t *testing.T) {
	h := madeHub(t)
	plants := readmePlants(t, h)
	renamed := 0
	for _, p := range plants {
		if slices.Contains(p.words, plantedName) {
			renamed++
		}
	}
	if missed := unplanted(t, h, plants); len(missed) > 0 || renamed < 2 {
		t.Fatalf("%d plants of the README, %d of a table of one row, none of %v", len(plants), renamed, missed)
	}
	heading := plants[0].heading
	if missed := unplanted(t, h, slices.DeleteFunc(slices.Clone(plants), func(p readmePlant) bool { return p.heading == heading })); !slices.Equal(missed, []string{heading}) {
		t.Fatalf("the plants of %s left out, %v are missed", heading, missed)
	}
	// The default and the bound of max_length each moved, and the index of a reason.
	of := func(words string) int {
		return len(slices.DeleteFunc(slices.Clone(plants), func(p readmePlant) bool { return !holding(p.words, words) }))
	}
	if n, m := of("its table of max_length under The length of a text"), of("the README's table gives the reason "); n != 2 || m != 1 {
		t.Fatalf("%d plants of the length's table, %d of a reason's index", n, m)
	}
	if departs := readmeDeparts(t, h, plants, madeAdapter); len(departs) > 0 {
		t.Fatal(departs)
	}
}

// The README is read, and not restated: a listing of a reason, an option or a constraint no
// table holds is a fault, and a row the listing does not give is one.
func TestTheListingIsHeldToTheReadmeBothWays(t *testing.T) {
	for what, change := range map[string]func(a *Adapter){
		"OTHER":      func(a *Adapter) { a.Formats["count"].Listing.Reasons["OTHER"] = true },
		"EMPTY":      func(a *Adapter) { delete(a.Formats["count"].Listing.Reasons, "EMPTY") },
		"min_digits": func(a *Adapter) { a.Formats["count"].Listing.Options["min_digits"] = madeIsInt },
		"allow_plus": func(a *Adapter) { a.Formats["count"].Listing.WriterOptions = nil },
		"NEGATIVE":   func(a *Adapter) { a.Formats["count"].Listing.WriterReasons = []string{"RANGE"} },
		"max_digits": func(a *Adapter) { a.Formats["count"].Listing.DigitBounds = nil },
	} {
		faults := madeHub(t, change).faults
		if !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, what) }) {
			t.Errorf("%s: %v", what, faults)
		}
	}
}

// A checkout at another commit than the adapter's, or of none, is a fault, and never a skip.
func TestAMadeUpCheckoutAtAnotherCommitIsAFault(t *testing.T) {
	other := writeMadeHub(t, t.TempDir(), madeCases, strings.Repeat("2", 40))
	if l := openHub(madeAdapter(), other).run(true, true, nil); l.ok() || !slices.ContainsFunc(l.faults, func(f string) bool {
		return strings.Contains(f, "the checkout is at 2222")
	}) {
		t.Fatal(l.text())
	}
	os.Remove(filepath.Join(other, "PIN"))
	if l := openHub(madeAdapter(), other).run(true, true, nil); l.ok() {
		t.Fatal(l.text())
	}
}

// Each difference the adapter states is held both ways: the port's answer as the adapter states
// it passes, the hub's fails, and a difference of a case the port answers as the hub does fails.
func TestAMadeUpDifferenceIsHeldBothWays(t *testing.T) {
	stated := func(a *Adapter) {
		a.Differences["count-reads.r.1"] = Difference{Why: "made up", Gives: map[string]any{"accepted": map[string]any{"n": int64(1)}, "written": "1"}}
	}
	if faults := madeFaults(madeHub(t, stated).run(false, true, nil)); !slices.ContainsFunc(faults, func(f string) bool {
		return strings.HasPrefix(f, "count-reads.r.1: ")
	}) {
		t.Fatal(faults)
	}
	none := func(a *Adapter) { a.Differences = map[string]Difference{} }
	if faults := madeFaults(madeHub(t, none).run(false, true, nil)); !slices.ContainsFunc(faults, func(f string) bool {
		return strings.HasPrefix(f, "count-reads.differs.1: ")
	}) {
		t.Fatal(faults)
	}
}

// Every export of the library is asked or set aside with why, both ways.
func TestEachExportIsAskedOrSetAside(t *testing.T) {
	unasked := func(a *Adapter) { a.Formats["code-points-more-than"].Reads[0].Func[2] = nil }
	l := madeHub(t, unasked).run(false, true, nil)
	if !slices.ContainsFunc(l.faults, func(f string) bool {
		return strings.Contains(f, "the export CodePointsMoreThanBytes is neither asked nor set aside")
	}) {
		t.Fatal(l.faults)
	}
	// A method of a value a read answers is an export too.
	l = madeHub(t, func(a *Adapter) { delete(a.SetAside, "Count.Digits") }).run(false, true, nil)
	if !holding(l.faults, "the export Count.Digits is neither asked nor set aside") {
		t.Fatal(l.faults)
	}
	asked := func(a *Adapter) { a.SetAside["CodePoints"] = "made up" }
	l = madeHub(t, asked).run(false, true, nil)
	if !slices.ContainsFunc(l.faults, func(f string) bool { return strings.Contains(f, "sets aside CodePoints, which the run asks") }) {
		t.Fatal(l.faults)
	}
}

// What the reader cannot hold is listed under NOT HELD in the run's notes: each section the
// adapter says asks nothing, with why.
func TestWhatIsNotHeldIsListed(t *testing.T) {
	l := madeHub(t).run(true, true, nil)
	for _, want := range []string{
		"HELD: the section The formats: its tables of each format are read and held to the adapter's listing both ways",
		"NOT HELD: the checkout is no git checkout, and its PIN alone is held to the pin",
		"NOT HELD: pair: the read ParsePair has no form of a range of octets, and no case is asked in it",
		"NOT HELD: pair: the write PairText is a function, which takes no destination",
		"NOT HELD: pair: the adapter names no part of the input a refusal must not hold whatever its length",
		"NOT HELD: word: the parts of the input a refusal must not hold whatever their length are the adapter's, madeFirstTwo",
		"the section The names of digits is asked through DigitName 2 times",
		"NOT HELD: code-points: the read CodePoints of octets takes no range, and no case is asked of octets in a range",
	} {
		if !holding(l.notes, want) {
			t.Errorf("no note %q in %v", want, l.notes)
		}
	}
	// A section whose tables the reader reads, which the adapter says why it asks no more of, is
	// listed apart from the tables it holds.
	l = madeHub(t, func(a *Adapter) {
		a.Sections["The formats"] = Section{Why: "its prose"}
		a.Sections["The names of digits"] = Section{Why: "made up"}
	}).run(true, true, nil)
	for _, want := range []string{"NOT HELD: the section The formats, beside its tables: its prose",
		"HELD: the section The formats: its tables", "NOT HELD: the section The names of digits: made up"} {
		if !holding(l.notes, want) {
			t.Errorf("no note %q in %v", want, l.notes)
		}
	}
	// A format of a ranged read that no accepted text was read of with Continues is listed.
	h := madeHub(t)
	l = h.run(true, true, nil)
	delete(h.tally.continued, "word")
	if notes := h.notes(l); !holding(notes, "NOT HELD: word: no accepted text was read with the adapter's Continues beside it") || holding(notes, "NOT HELD: count: no accepted text") {
		t.Error(notes)
	}
	// A writer's reason the README says has no case is listed with why.
	p := madeSuitePlant{readmeFile, "| `NEGATIVE` | `count` | a count below zero |", "| `NEGATIVE` | `count` | no case: made up |", ""}
	if l := openHub(madeAdapter(), madeSuitePlanted(t, p)).run(true, true, nil); !holding(l.notes, "the writer's reason NEGATIVE has no case: made up") {
		t.Error(l.notes)
	}
}

// A refusal of a type the adapter states, of a package other than the library's, is a fault.
func TestARefusalOfAnotherPackageIsAFault(t *testing.T) {
	planted(t, "numerror")
	foreign := func(a *Adapter) {
		a.Formats["count"].RefusalTypes[KindSyntax] = reflect.TypeFor[*strconv.NumError]()
	}
	faults := madeFaults(madeHub(t, foreign).run(false, true, nil))
	if !slices.ContainsFunc(faults, func(f string) bool {
		return strings.Contains(f, "the refusal *strconv.NumError is of strconv, no package of the library")
	}) {
		t.Fatal(faults[:min(len(faults), 6)])
	}
}

// The surroundings of a range are of the kinds the forms name: a string's of no UTF-8 and past
// U+FFFF on each side, and octets' never found in UTF-8 at the range's edges.
func TestTheSurroundingsOfARangeAreHeld(t *testing.T) {
	for want, change := range map[string]func(a *Adapter){
		"holds no character past U+FFFF on a side": func(a *Adapter) { a.Formats["count"].Around = [2]string{"\xff", "\xfe\U0001F980"} },
		"has no octet of no UTF-8 next to the range on a side": func(a *Adapter) {
			a.Formats["count"].Around = [2]string{"\xff\U0001F40D", "\xfe\U0001F980"}
		},
		"shares a character with count-reads.r.5": func(a *Adapter) { a.Formats["count"].Around = [2]string{"\U0001F600\xff", "\xfe\U0001F980"} },
		"is UTF-8 on a side":                      func(a *Adapter) { a.Formats["count"].Around = [2]string{"\U0001F40D", "\xfe\U0001F980"} },
		"holds an octet of ASCII":                 func(a *Adapter) { a.Formats["count"].AroundOctets = [2][]byte{[]byte("a\xff"), []byte("\xfe")} },
		"may be UTF-8 at an edge":                 func(a *Adapter) { a.Formats["count"].AroundOctets = [2][]byte{[]byte("\xff\xc2"), []byte("\xfe")} },
	} {
		if faults := madeHub(t, change).faults; !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, want) }) {
			t.Errorf("%s: %v", want, faults)
		}
	}
}

// A question the reader asks that the case's shape does not ask is a fault of the case, as one it
// leaves out is: the shape is held both ways.
func TestAQuestionTheShapeDoesNotAskIsAFault(t *testing.T) {
	more := func(a *Adapter) {
		a.Formats["digit-name"].More = func(c *Case, ask *Asker) []string {
			if _, err := ask.Call(CodePoints, ""); err != nil {
				return []string{err.Error()}
			}
			return madeDigitName(c, ask)
		}
	}
	faults := madeFaults(madeHub(t, more).run(false, true, nil))
	if !slices.ContainsFunc(faults, func(f string) bool {
		return strings.Contains(f, "the reader asked CodePoints, which the shape does not ask")
	}) {
		t.Fatal(faults)
	}
}

// A caller refusal is handed each argument the shape names, by the names of the interface's
// parameters: an interface whose parameter is named otherwise hands no text, and fails.
func TestEachArgumentTheShapeNamesIsHanded(t *testing.T) {
	h := madeHub(t)
	read := reflect.TypeFor[CountReadRefusal]()
	params := h.params[read]["Syntax"]
	if len(params) == 0 || params[0] != "text" {
		t.Fatalf("the parameters of Syntax are %v", params)
	}
	renamed := slices.Clone(params)
	renamed[0] = "s"
	h.params[read]["Syntax"] = renamed
	faults := madeFaults(h.run(false, true, nil))
	if !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "the caller refusal Syntax was handed no text") }) {
		t.Fatal(faults[:min(len(faults), 6)])
	}
}

// ── the holds of a format's shape, proved ───────────────────────────────────────────────────

// madeLineFaults is every fault and failure of a run of the made-up hub with the adapter changed
// and the library planted.
func madeLineFaults(t *testing.T, change func(a *Adapter), bugs ...string) (*Line, []string) {
	t.Helper()
	planted(t, bugs...)
	h := madeHub(t, change)
	l := h.run(true, true, nil)
	return l, append(slices.Clone(h.faults), madeFaults(l)...)
}

func holding(faults []string, words string) bool {
	return slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, words) })
}

// A write that is a function is named for it and takes no Check.
func TestAWriteThatIsAFunctionIsNamedForIt(t *testing.T) {
	for words, change := range map[string]func(a *Adapter){
		`the adapter's write PairWrong of pair is the function "PairText"`: func(a *Adapter) { a.Formats["pair"].Writes[0].Name = "PairWrong" },
		"is a function, and states the check Writable":                     func(a *Adapter) { a.Formats["pair"].Writes[0].Check = "Writable" },
	} {
		if faults := madeHub(t, change).faults; !holding(faults, words) {
			t.Errorf("%s: %v", words, faults)
		}
	}
}

type madeWithIs struct{}

func (*madeWithIs) Error() string { return "is" }
func (*madeWithIs) Is(error) bool { return true }

type madeWithAs struct{}

func (*madeWithAs) Error() string { return "as" }
func (*madeWithAs) As(any) bool   { return true }

type madeWithUnwraps struct{}

func (*madeWithUnwraps) Error() string   { return "unwraps" }
func (*madeWithUnwraps) Unwrap() []error { return nil }

// A refusal holds inside it only what the adapter states it may, and has no method by which
// errors.Is and errors.As see into it but the Unwrap of what it may hold; and each statement of
// what it may hold is of a refusal the format raises, and is seen in a whole run.
func TestARefusalThatWrapsIsHeldToWhatTheAdapterStates(t *testing.T) {
	_, faults := madeLineFaults(t, func(a *Adapter) { a.Wraps = nil })
	for _, words := range []string{"holds an error inside it, a *hubsuite_test.WordSyntaxError, which the adapter does not state it may",
		"the refusal *hubsuite_test.PairSyntaxError has a method Unwrap"} {
		if !holding(faults, words) {
			t.Errorf("no fault of %q", words)
		}
	}
	_, faults = madeLineFaults(t, func(a *Adapter) {
		pair := reflect.TypeFor[*PairSyntaxError]()
		a.Wraps[pair] = append(a.Wraps[pair], reflect.TypeFor[*CountSyntaxError]())
	})
	if !holding(faults, "may hold a *hubsuite_test.CountSyntaxError inside it, and no refusal of the run does") {
		t.Error("a wrap stated and unseen, and no fault")
	}
	for words, change := range map[string]func(a *Adapter){
		"holds inside it, and it is no refusal of a format": func(a *Adapter) {
			a.Wraps[reflect.TypeFor[*madeWithIs]()] = []reflect.Type{reflect.TypeFor[*WordSyntaxError]()}
		},
		"PairSyntaxError holds nothing inside it": func(a *Adapter) { a.Wraps[reflect.TypeFor[*PairSyntaxError]()] = nil },
	} {
		if faults := madeHub(t, change).faults; !holding(faults, words) {
			t.Errorf("%s: %v", words, faults)
		}
	}
	h := madeHub(t)
	for _, each := range []struct {
		t     reflect.Type
		fault bool
	}{{reflect.TypeFor[*madeWithIs](), true}, {reflect.TypeFor[*madeWithAs](), true},
		{reflect.TypeFor[*madeWithUnwraps](), true}, {reflect.TypeFor[*PairSyntaxError](), false},
		{reflect.TypeFor[*WordSyntaxError](), false}} {
		if faults := h.methodFaults(each.t); (len(faults) > 0) != each.fault {
			t.Errorf("%s: %v", each.t, faults)
		}
	}
}

// A case two declarations skip is counted once, and the line's figures sum to its cases.
func TestACaseSkippedByTwoDeclarationsIsCountedOnce(t *testing.T) {
	l := madeHub(t).run(true, true, nil)
	sum := 0
	for _, n := range l.skipped {
		sum += n
	}
	if l.skippedCases != 2 || sum != 3 || len(lineDeparts(l)) > 0 {
		t.Fatalf("%d skipped of %d by declaration: %v", l.skippedCases, sum, lineDeparts(l))
	}
	twice := *l
	twice.skippedCases = sum
	if len(lineDeparts(&twice)) == 0 {
		t.Fatal("a case counted twice, and the line departs from nothing")
	}
}

// An answer the hub's tool plants on a case the port skips is planted again on the cases the
// port runs, and each plant then fails by its hold.
func TestAnAnswerPlantedOnASkippedCaseIsPlantedAgain(t *testing.T) {
	departs, skipped, again := hubPlantDeparts(t, madeHub(t), "answer", portHub().root, madeAdapter)
	if !slices.Contains(skipped, "choice-pairs.v.3") || len(again) == 0 || len(departs) > 0 {
		t.Fatalf("skipped %v, planted again %v: %v", skipped, again, departs)
	}
}

// The forms a read states are each a form, once, of a read of the format's methods.
func TestTheFormsOfAReadAreHeld(t *testing.T) {
	read := func(a *Adapter) *Read { return &a.Formats["word"].Reads[2] }
	for words, change := range map[string]func(a *Adapter){
		"states no form":                  func(a *Adapter) { read(a).Forms = []Form{} },
		"states the form a string twice":  func(a *Adapter) { read(a).Forms = []Form{FormString, FormString} },
		"states a form 7, which is none":  func(a *Adapter) { read(a).Forms = []Form{Form(7)} },
		"is a function, and states Forms": func(a *Adapter) { a.Formats["pair"].Reads[0].Forms = []Form{FormString} },
	} {
		if faults := madeHub(t, change).faults; !holding(faults, words) {
			t.Errorf("%s: %v", words, faults)
		}
	}
}

// A bound a caller's refusal is handed is held though the adapter reads it not.
func TestABoundHandedIsHeldThoughTheAdapterReadsItNot(t *testing.T) {
	_, faults := madeLineFaults(t, func(a *Adapter) {
		handed := a.Formats["count"].Handed
		a.Formats["count"].Handed = func(method string, h map[string]any) PortRefusal {
			p := handed(method, h)
			p.Bound = nil
			return p
		}
	}, "count-handed-bound")
	if !holding(faults, "the caller refusal was handed the bound 42") {
		t.Fatal(faults[:min(len(faults), 4)])
	}
}

// An option's figure is held as the adapter states it: a float beside an integer option as its
// value, a wrong figure as a fault, and one stated of no figure listed under NOT HELD.
func TestTheFigureOfAnOptionIsHeld(t *testing.T) {
	figure := func(by func(int64) any) func(a *Adapter) {
		return func(a *Adapter) {
			a.Formats["count"].Figure = func(option string, c *Case) (any, bool) {
				n, ok := c.Options[option].(int64)
				return by(n), ok && option == "max"
			}
		}
	}
	if l, faults := madeLineFaults(t, figure(func(n int64) any { return float64(n) })); !l.ok() {
		t.Errorf("a float figure of an integer: %v", faults[:min(len(faults), 4)])
	}
	if _, faults := madeLineFaults(t, figure(func(n int64) any { return n + 1 })); !holding(faults, "refused with constraint MAX: the bound 41") {
		t.Errorf("a wrong figure: %v", faults[:min(len(faults), 4)])
	}
	h := madeHub(t)
	for _, c := range []*Case{{Format: "count", Options: map[string]any{"max": "41"}}, {Format: "count"}} {
		e := h.writeExpected(c, map[string]any{"constraint": "max"}, countAbsent)
		if e.bounds != nil {
			t.Errorf("a figure of %v", c.Options)
		}
		// A refusal of no bound is listed nowhere; one that holds a bound, and one handed one.
		before := maps.Clone(h.tally.unheld)
		h.boundUnheld(c, &PortRefusal{Kind: KindConstraint, Name: "MAX"}, e)
		if !maps.Equal(before, h.tally.unheld) {
			t.Errorf("a refusal of no bound is listed: %v", h.tally.unheld)
		}
		h.boundUnheld(c, &PortRefusal{Kind: KindConstraint, Name: "MAX", Bound: int64(41)}, e)
		h.boundUnheld(c, &PortRefusal{Kind: KindConstraint, Name: "MAX", Handed: map[string]any{"bound": int64(41)}}, e)
	}
	notes := h.notes(&Line{})
	for _, words := range []string{"NOT HELD: count: 2 refusals for max, as a case sets it, whose figure the adapter states no value of",
		"NOT HELD: count: 2 refusals for max, which the case does not set, whose default the adapter states no figure of"} {
		if !holding(notes, words) {
			t.Errorf("no note %q", words)
		}
	}
}

// Continues are characters the format reads: each is in a text of it a case accepts, and an
// accepted text read again whole with them beside it gives another answer, on each side.
func TestContinuesAreHeldToCharactersTheFormatReads(t *testing.T) {
	_, faults := madeLineFaults(t, func(a *Adapter) { a.Formats["count"].Continues = [2]string{"x", "1"} })
	if !holding(faults, `the adapter's Continues of count, "x", is in no text of it a case accepts`) || holding(faults, `count, "1"`) {
		t.Errorf("one side: %v", faults)
	}
	h := madeHub(t)
	h.run(true, true, nil)
	// The first text read with each side changes its answer, and no more is read.
	if seen := h.tally.continued["count"]; seen == nil || *seen != [3]int{1, 1, 1} {
		t.Fatalf("the texts read with Continues: %v", seen)
	}
	h.tally.continued = map[string]*[3]int{"count": {4, 0, 1}}
	if faults := h.continuesUnseen(); len(faults) != 1 || !strings.Contains(faults[0], `"1" before a text, changes the answer of none of the 4`) {
		t.Fatal(faults)
	}
}

func madeLastTwo(c *Case) []string { return []string{string(c.Input[max(0, len(c.Input)-2):])} }

// The parts of the input a refusal must not hold are held of a read that is a function.
func TestThePartsHiddenAreHeldOfAReadThatIsAFunction(t *testing.T) {
	l, faults := madeLineFaults(t, func(a *Adapter) { a.Formats["pair"].HiddenParts = madeLastTwo })
	if len(faults) > 0 || holding(l.notes, "pair: the adapter names no part") {
		t.Fatal(faults, l.notes)
	}
	if holding(l.notes, "could not be moved") || holding(l.notes, "changes where they are moved") {
		t.Fatal(l.notes)
	}
	// A part no character of which moves is listed, and not held.
	l, _ = madeLineFaults(t, func(a *Adapter) {
		a.Formats["pair"].HiddenParts = func(*Case) []string { return []string{"=", "", "nowhere"} }
	})
	if !holding(l.notes, "pair: the parts of the input the adapter names, in ") || !holding(l.notes, "reads whose refusal holds them, could not be moved") {
		t.Fatal(l.notes)
	}
	if got := movedPart("9zZa1\u00e9-Y"); got != "0aAb2\u00e9-Z" {
		t.Errorf("moved: %q", got)
	}
	_, faults = madeLineFaults(t, func(a *Adapter) { a.Formats["pair"].HiddenParts = madeLastTwo }, "pair-message-three")
	if !holding(faults, "choice-pairs.r.2: the package.ParsePair(a string)'s refusal changes with a part of the input the adapter names") {
		t.Fatal(faults)
	}
}

// A string of a value is octets of base16 where it is an even count of six digits or more, of
// one case.
func TestAStringOfBase16IsReadAsOctets(t *testing.T) {
	for text, want := range map[string]string{"abcdef": "\xab\xcd\xef", "ABCDEF": "\xab\xcd\xef", "abcd": "", "abcde": "", "aBcdef": "", "abcdeg": ""} {
		got, ok := base16Octets(text)
		if ok != (want != "") || ok && string(got) != want {
			t.Errorf("%s: %q %v", text, got, ok)
		}
	}
}

// A write that is a function answers a text, a string or a []byte, and none beside a refusal.
func TestAWriteThatIsAFunctionAnswersAText(t *testing.T) {
	for _, each := range []struct {
		o       outcome
		refused bool
		text    string
		fault   string
	}{{outcome{results: []any{"12", nil}}, false, "12", ""}, {outcome{results: []any{[]byte("12"), nil}}, false, "12", ""},
		{outcome{results: []any{42, nil}}, false, "", "f answered a int, and no text"},
		{outcome{results: []any{42, errors.New("x")}}, true, "", ""},
		{outcome{results: []any{"12", errors.New("x")}}, true, "", `f refused, and answered "12" beside its refusal`}} {
		text, fault := funcWritten("f", each.o, each.refused)
		if text != each.text || fault != each.fault {
			t.Errorf("%v: %q %q", each.o.results, text, fault)
		}
	}
}

// The README's prose table of the lengths is held to its ceilings of max_length alone.
func TestTheProseOfTheLengthsIsHeldOfMaxLengthAlone(t *testing.T) {
	r := &readme{lengthProse: []lengthProseRow{{"min_length", "H", 64, 8}, {"max_length", "H", -1, -1}}}
	if faults := readmeFaults(r, &Adapter{}, map[string]*format{}); holding(faults, "its table of") {
		t.Error(faults)
	}
	r.lengthProse = append(r.lengthProse, lengthProseRow{"max_length", "H", 64, 8})
	if faults := readmeFaults(r, &Adapter{}, map[string]*format{}); !holding(faults, "its table of max_length under H gives the default 8 and the bound 64") {
		t.Error(faults)
	}
}

// The figures counted from the cases hold the adapter's skipped cases by name, and a format of
// the reader's write refusal alone, asked no write, passes no count.
func TestTheCountedFiguresHoldEachName(t *testing.T) {
	h := madeHub(t, func(a *Adapter) { a.Counts.Skipped = map[string]int{capLone: 3, "SURROGATE": 1} })
	if departs := countedDeparts(t, h); !holding(departs, "the cases of lone_surrogates skipped: the adapter states 3, and the cases count 2") {
		t.Error(departs)
	}
	alone := "by count with the reader's write refusal alone"
	if faults := byFaults(map[string]int{alone: 2}, map[string]int{}); !holding(faults, alone+", asked no write, passes its count by 2") {
		t.Error(faults)
	}
}

// A caller's refusal of a write handed a text, where the adapter states no Spelling, is listed.
func TestAWriteWithNoSpellingIsListed(t *testing.T) {
	l := madeHub(t, func(a *Adapter) { a.Formats["count"].Spelling = nil }).run(true, true, nil)
	if !holding(l.notes, "count: ") || !holding(l.notes, "caller refusals of a write of a value were handed a text, which the adapter states no Spelling of") {
		t.Fatal(l.notes)
	}
}

// A figure of the adapter's that the run never asks, stated as 0, is a fault.
func TestAFigureOfNoNameAskedIsAFault(t *testing.T) {
	counts := Counts{Run: 1, Asked: map[string]int{"Nothing": 0}, Skipped: map[string]int{"none": 0}}
	faults := figureFaults(counts, &Line{run: 1})
	for _, name := range []string{"Nothing", "none"} {
		if !holding(faults, "the adapter states "+name+" 0 times") {
			t.Errorf("%s: %v", name, faults)
		}
	}
}

// Octets are counted as the contract counts them, each maximal subpart of an ill-formed
// sequence one (Unicode section 3.9).
func TestOctetsAreCountedByMaximalSubparts(t *testing.T) {
	for octets, n := range map[string]int64{"": 0, "a": 1, "\xe2\x82": 1, "\xe2\x82a": 2, "\xf0\x90\x80": 1,
		"\xed\xa0\x80": 3, "\xc0\x80": 2, "\xff": 1, "\xe2\x82\xac": 1, "\xf4\x90\x80\x80": 4, "\xe0\x80": 2,
		"\xf1\x80\x80\xe2\x82": 2, "\U0001F40D\xff": 2, "\xe0\xa0": 1, "\xf4\x8f\xbf": 1, "\xed\x9f": 1} {
		if got := codePointsOfOctets([]byte(octets)); got != n {
			t.Errorf("% x: %d, and the contract counts %d", octets, got, n)
		}
	}
}

// ── each check of the suite and its README, planted ─────────────────────────────────────────

// A madeSuitePlant is a change to one file of the made-up hub, and the words of the fault the
// reader must find. A new that is "" takes the old away; a file that is a directory's name, or
// that is taken away whole, is said by the plant's kind.
type madeSuitePlant struct {
	file, old, new, words string
}

const (
	madeDelete  = "\x00delete"
	madeDirOf   = "\x00dir"
	readmeFile  = "README.md"
	madeAddedJS = "added.json"
)

var deep = strings.Repeat("[", 70) + strings.Repeat("]", 70)

var madeSuitePlants = []madeSuitePlant{
	// A second table of the formats' section headed Format, of another matter, is read as no
	// table of the formats, and passes.
	{readmeFile, "## The writer's reasons\n", "The forms of a word:\n\n| Format | Form |\n|---|---|\n| `word` | lower case |\n\n## The writer's reasons\n", ""},
	// The contract's word for no index, "absent", is read as "none" is, alone and after an index.
	{readmeFile, "| the first digit, or none |", "| absent |", "the README's table gives the reason RANGE no index, and the case states one"},
	{readmeFile, "| the first digit, or none |", "| the first digit, or absent |", ""},
	// A table of the reasons under a heading that names a format is of that format alone: RANGE
	// has an index of count and none of digit-name.
	{readmeFile, "| `count`, `digit-name` | the first digit, or none |\n", "| `count`, `digit-name` | the first digit |\n\n### Of `digit-name`\n\n| Reason | What is wrong | `index` |\n|---|---|---|\n| `RANGE` | the digit is past nine | absent |\n", ""},
	// A text whose runs the refusal's fixed words share, which do not move with it, passes.
	{"words.json", `"input": "abC", "refused": {"reason": "CHARACTER", "index": 2}`, `"input": "refuseD", "refused": {"reason": "CHARACTER", "index": 6}`, ""},
	// A string of the value that is a word of the library's refusal is its wording, and passes.
	{"choice-pairs.json", `"key": "abcdef", "value": "Cde"`, `"key": "pair", "value": "Cde"`, ""},
	{"count-reads.json", `"id": "count-reads.a.1", "format": "count",`, `"id": "count-reads.a.1", "format": "count", "format": "count",`, `holds the key "format" twice`},
	{"count-reads.json", "]}\n", "]} 0\n", "something follows the value"},
	{"count-reads.json", `"input": "1x", "refused": {"reason": "CHARACTER", "index": 1}}`, `"input": "1x", "refused": {"reason": "CHARACTER", "index": 1.0}}`, "is no integer"},
	{"count-reads.json", `"accepted": {"n": 12}`, `"accepted": {"n": 9007199254740992}`, "past 2^53 - 1"},
	{"count-reads.json", `"accepted": {"n": 12}`, `"accepted": {"n": ` + deep + `}`, "nested past what the reader reads"},
	{"count-reads.json", `"input": "12", "accepted"`, `"input": "1\ud8002", "accepted"`, "a string holds a lone surrogate"},
	{"count-reads.json", `"input": "12", "accepted"`, "\"input\": \"1\n2\", \"accepted\"", "a control character in a string"},
	{"digit-names.json", `"input": "", "accepted": "three"}`, `"input": "", "accepted": "\ud800"}`, "a string holds a lone surrogate, in accepted"},
	{"count-reads.json", `"input": "12", "accepted"`, `"input": [55296, 1114112], "accepted"`, "holds what is no code point"},
	{"count-reads.json", `"input": "12", "accepted"`, `"input": [49, 55357, 56832], "accepted"`, "holds a surrogate pair"},
	{"count-reads.json", `{"family": "count-reads",`, `{"family": "count-readz",`, "the family is"},
	{"count-reads.json", `"about": "The made-up count-reads."`, `"about": "The made-up count-reads"`, "about is no sentence"},
	{"count-reads.json", `"written": "12"}`, `"written": "12", "zzz": 1}`, "keys the contract does not name"},
	{"count-reads.json", `"id": "count-reads.a.1"`, `"id": "count-readz.a.1"`, "is not of its family"},
	{"count-reads.json", `"id": "count-reads.a.1"`, `"id": "count-reads.a!1"`, "is not of its family"},
	{"count-reads.json", `"options": {"max_length": 10}`, `"options": {"max_length": "10"}`, "the option max_length is"},
	{"count-reads.json", `"input": "12", "accepted"`, `"input": "12", "octets": "3132", "accepted"`, `it holds ["input" "octets"]`},
	{"code-points.json", `"input": "", "accepted": 0}`, `"value": 0, "written": ""}`, "its format writes no value"},
	{"count-writes.json", `"value": {"n": 5}, "written": "5"}`, `"value": {"m": 5}, "written": "5"}`, "the value is"},
	{"digit-names.json", `"input": "", "accepted": "three"}`, `"input": "x", "accepted": "three"}`, "holds a text that is not empty"},
	{"count-reads.json", `"octets": "31ff32"`, `"octets": "3132"`, "its octets are UTF-8"},
	{"count-reads.json", `"accepted": {"n": 12}`, `"accepted": {"m": 12}`, "accepted is"},
	{"count-reads.json", `"options": {"max_length": 10}`, `"options": {"max_length": 65}`, "past its ceiling of 64, beside a subject"},
	{"count-options.json", `"options": {"max_length": 65}, "refused": {"options": true}}`, `"options": {"max_length": 65}, "refused": {"options": true, "reason": "EMPTY"}}`, "a refusal of options holds"},
	{"count-options.json", `"options": {"max_length": 65}, "refused": {"options": true}}`, `"options": {"max_length": 65}, "input": "1", "refused": {"options": true}}`, "it refuses its options, and asks something"},
	{"count-options.json", `"input": "42", "refused": {"constraint": "max"}}`, `"input": "42", "refused": {"constraint": "min"}}`, `the format has no constraint "min"`},
	{"count-options.json", `"options": {"min_length": 3}, "input": "12", "refused"`, `"input": "12", "refused"`, "min_length is not in force"},
	{"count-options.json", `"refused": {"constraint": "min_length", "count": 2}}`, `"refused": {"constraint": "min_length", "count": -2}}`, "the count is"},
	{"count-writes.json", `"refused": {"reason": "NEGATIVE"}}`, `"refused": {"reason": "NEGATIVE", "index": 0}}`, "a value's refusal holds an index"},
	{"count-reads.json", `"input": "1x", "refused": {"reason": "CHARACTER", "index": 1}}`, `"input": "1x", "refused": {"reason": "CHARACTER"}}`, "its index is missing, or its reason names no position"},
	{"count-reads.json", `"input": "1x", "refused": {"reason": "CHARACTER", "index": 1}}`, `"input": "1x", "refused": {"reason": "CHARACTER", "index": -1}}`, "the index is"},
	{madeAddedJS, "", madeDirOf, "added.json is no regular file"},
	{"words.json", "", madeDelete, "the README's family words has no file"},
	{readmeFile, "The cases are written to version 3 of the case format.\n", "The cases are written to version 3 of the case format.\nThe cases are written to version 3 of the case format.\n", "states 2 versions"},
	{readmeFile, "\n## The formats", "\r\n## The formats", "carriage return"},
	{readmeFile, "## The names of digits\n", "## The names of digits\n\n## The names of digits\n", "is given 2 times"},
	{readmeFile, "## The limits\n", "## The limitz\n", "it has no section The limits"},
	{readmeFile, "| `max_digits` | `count` | `CHARACTER` |", "| `max_digits` | `count` | `CHARACTER`, `EMPTY` |", "names no one reason"},
	{readmeFile, "| `write_reasons` |", "| `write_reasons` | 0 | made up |\n| `write_reasons` |", "its capability write_reasons has two rows"},
	{readmeFile, "(count-reads.json)", "(count-readz.json)", "links to"},
	{readmeFile, "## The capabilities\n", "## The capabilitiez\n", "it has no section The capabilities"},
	{readmeFile, madeCapRow("count"), "", "its capabilities have no row of count"},
	{readmeFile, "## The writer's options\n\n", "## The writer's options\n\nNo option of this library is a writer's.\n\n", "says none, and lists some"},
	{readmeFile, "| Option | Of |\n|---|---|\n| `allow_plus` | `count` |\n", "No table.\n", "has no table of Option"},
	{readmeFile, "## The reasons\n", "## The bounds of a text's exact value\n\n| Option | Of |\n|---|---|\n\n## The reasons\n", "has a table of no row"},
	{readmeFile, "## The reasons\n", "## The bounds of a text's exact value\n\n| Option | Of |\n|---|---|\n| `max` | `count` |\n| `max` | `count` |\n\n## The reasons\n", "its max has two rows under"},
	{readmeFile, "## The reasons\n", "## The bounds of a text's exact value\n\n| Option | Of |\n|---|---|\n| `max` | `count`, `count` |\n\n## The reasons\n", "its count is named twice in the row of max"},
	{readmeFile, "| `allow_plus` | `count` |\n", "| `allow_plus` | none |\n", "is of no format"},
	{readmeFile, "## The writer's options\n\n| Option | Of |\n|---|---|\n| `allow_plus` | `count` |\n\n", "", "it has no section The writer's options"},
	{readmeFile, "| `count` | 8 | 64 |", "| `count` | 8 | 64 |\n| `count` | 8 | 64 |", "has two rows of the ceilings"},
	{readmeFile, "| a count | 2^31 - 1 |", "| a count | 2^31 - 1 to -2^31 |", "its limit RANGE has the bound"},
	{readmeFile, "| `allow_plus` | `count` |\n", "| `allow_plus` | `count` |\n| `max` | `nope` |\n", "names the format nope, which the adapter lacks"},
	{readmeFile, "| `allow_plus` | `count` |\n", "| `allow_plus` | `count` |\n| `max` | `word` |\n", "names max, no option of word"},
	{readmeFile, "| `max_digits` | `count` | `CHARACTER` |", "| `max_digits` | `count` | `CHARACTER` |\n| `max_digits` | `word` | `CHARACTER` |", "its bound of a run of digits max_digits is no option of word"},
	{readmeFile, "| `max_digits` | `count` | `CHARACTER` |", "| `max_digits` | `count` | `WORD` |", "its reason of a run of digits WORD is no reason of count"},
	{readmeFile, "## The reasons\n", "## The constraints no write breaks\n\n| Constraint | Of | Why |\n|---|---|---|\n| `min_length` | `word` | made up |\n\n## The reasons\n", "its constraint no write breaks min_length is no constraint of word"},
	{readmeFile, "| `RANGE` | `count` | a count | 2^31 - 1 |", "| `RANGE` | `count`, `word` | a count | 2^31 - 1 |", "its limit RANGE is neither a reason nor a constraint of word"},
	{readmeFile, "| `RANGE` | `count` | a count | 2^31 - 1 |", "| `RANGE` | `count` | a count | 2^31 - 1 |\n| `NEGATIVE` | `count` | a count | 2^31 - 1 |", "its limit NEGATIVE is a writer's reason of count alone"},
	{readmeFile, "| `count` | 8 | 64 |", "| `count` | 8 | 64 |\n| `word` | 8 | 64 |", "its format word has no max_length, and a row of its ceiling"},
	{readmeFile, "| `count` | 8 | 64 |", "| `count`, with `nope` | 8 | 64 |", "goes on with nope, no option of it"},
	{readmeFile, "| `count` | 8 | 64 |\n", "", "its ceilings of max_length have no row of count"},
	{readmeFile, "## The names of digits\n", "## The extra\n\nProse alone.\n\n## The names of digits\n", "its section The extra is neither read by the reader nor stated by the adapter"},
	{readmeFile, "| `WORD` | `pair` | the word's start |", "| `WORD` | `pair` | the word's start |\n| `NOPE` | `count` | made up |", "its tables state the reason NOPE, which the adapter's listing lacks"},
	{readmeFile, "| the first digit, or none |", "| the first digit |", "digit-names.n.2: the README's table gives the reason RANGE an index, the first digit, and the case states none"},
	{readmeFile, "| `WORD` | `pair` | the word's start |", "| `WORD` | `pair` | the word's start |\n| `EMPTY` | all two | made up |", "gives it to all 2, of"},
}

// madeCapRow is the row of the made-up README's table of capabilities of one.
func madeCapRow(name string) string {
	for _, c := range madeCaps(madeCases) {
		if c[0] == name {
			return fmt.Sprintf("| `%s` | %d | made up |\n", c[0], c[1])
		}
	}
	return ""
}

// madeSuitePlanted is the made-up hub, under a directory of the test's, with the plant made.
func madeSuitePlanted(t *testing.T, p madeSuitePlant) string {
	t.Helper()
	root := writeMadeHub(t, t.TempDir(), madeCases, madePin)
	path := filepath.Join(root, "conformance", "cases", p.file)
	switch p.new {
	case madeDelete:
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return root
	case madeDirOf:
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return root
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text, news := string(data), strings.Split(p.new, "\x01")
	for at, old := range strings.Split(p.old, "\x01") {
		if n := strings.Count(text, old); n != 1 {
			t.Fatalf("%s holds %q %d times", p.file, old, n)
		}
		text = strings.Replace(text, old, news[at], 1)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Each check of the suite's files and of its README, planted in the made-up hub, finds its fault.
func TestEachFaultOfTheMadeUpSuiteIsFound(t *testing.T) {
	for _, p := range madeSuitePlants {
		t.Run(p.words, func(t *testing.T) {
			l := openHub(madeAdapter(), madeSuitePlanted(t, p)).run(true, true, nil)
			if p.words == "" {
				// A plant the reader reads as the README means it: the run passes.
				if !l.ok() {
					t.Fatalf("%s: %v %v", p.file, l.faults, l.failed)
				}
				return
			}
			if !holding(l.faults, p.words) {
				t.Fatalf("%s: no fault of %q in %d:\n%s", p.file, p.words, len(l.faults), strings.Join(l.faults[:min(len(l.faults), 6)], "\n"))
			}
		})
	}
	// A bound of a limit from a negative end passes.
	p := madeSuitePlant{readmeFile, "| a count | 2^31 - 1 |", "| a count | -2^31 to 2^31 - 1 |", ""}
	if l := openHub(madeAdapter(), madeSuitePlanted(t, p)).run(true, true, nil); slices.ContainsFunc(l.faults, func(f string) bool { return strings.Contains(f, "RANGE") }) {
		t.Fatal(l.faults)
	}
	// A row of the constraints no write breaks, of a format that writes no value.
	p = madeSuitePlant{readmeFile, "## The reasons\n", "## The constraints no write breaks\n\n| Constraint | Of | Why |\n|---|---|---|\n| `max` | `count` | made up |\n\n## The reasons\n", ""}
	noValue := madeAdapter()
	noValue.Formats["count"].Listing.WritesValue = false
	if faults := openHub(noValue, madeSuitePlanted(t, p)).faults; !holding(faults, "its format count writes no value, and has a row of The constraints no write breaks") {
		t.Error(faults)
	}
	// A suite of files that hold no case.
	var none []madeFamily
	for _, f := range madeCases {
		none = append(none, madeFamily{f.name, nil})
	}
	if faults := openHub(madeAdapter(), writeMadeHub(t, t.TempDir(), none, madePin)).faults; !holding(faults, "the suite's files hold no case") {
		t.Fatal(faults)
	}
}

// Each statement of the adapter, made wrong, is a fault of the made-up hub.
func TestEachStatementOfTheMadeUpAdapterIsHeld(t *testing.T) {
	word := func(a *Adapter) *FormatAdapter { return a.Formats["word"] }
	for words, change := range map[string]func(a *Adapter){
		"states the caller's refusals in part":      func(a *Adapter) { a.Formats["count"].Callers = nil },
		"gives CodePointsMoreThanBytes as its form": func(a *Adapter) { a.Formats["code-points"].Reads[0].Func[2] = CodePointsMoreThanBytes },
		"of no factory, asks Parse of no format": func(a *Adapter) {
			a.Formats["pair"].Reads = append(a.Formats["pair"].Reads, Read{Name: "Parse", Kind: Raising})
		},
		"of no factory, states a write of a format": func(a *Adapter) {
			a.Formats["pair"].Writes = append(a.Formats["pair"].Writes, Write{Name: "Append", Args: a.Formats["pair"].Writes[1].Args})
		},
		"of no option is no format": func(a *Adapter) {
			a.Formats["count"].Options = func(map[string]any, *Callers) (any, error) { return CountOptions{MaxLength: ptrTo(int64(0))}, nil }
		},
		"asks word.Nope, which the format has not":       func(a *Adapter) { word(a).Reads = append(word(a).Reads, Read{Name: "Nope", Kind: Raising}) },
		"has the method Valid, which no question asks":   func(a *Adapter) { word(a).Reads = slices.Delete(slices.Clone(word(a).Reads), 1, 2) },
		"sets aside word.Nope, which the format has not": func(a *Adapter) { word(a).Unasked = map[string]string{"Nope": "made up"} },
		"the format word-text asks Valid, which the adapter's Members state of [word] alone": func(a *Adapter) {
			a.Members = map[reflect.Type]map[string][]string{reflect.TypeFor[*WordFormat](): {"Valid": {"word"}, "ValidRange": {"word"}, "ValidBytes": {"word"}}}
		},
		"state Valid of count, which is no format of that type": func(a *Adapter) {
			a.Members = map[reflect.Type]map[string][]string{reflect.TypeFor[*WordFormat](): {"Valid": {"word", "word-text", "count"}}}
		},
		"sets aside word-text.Valid, which its Members state of [word]": func(a *Adapter) {
			a.Formats["word-text"].Reads = slices.Delete(slices.Clone(a.Formats["word-text"].Reads), 1, 2)
			a.Formats["word-text"].Unasked = map[string]string{"Valid": "made up"}
			a.Members = map[reflect.Type]map[string][]string{reflect.TypeFor[*WordFormat](): {"Valid": {"word"}, "ValidRange": {"word"}, "ValidBytes": {"word"}}}
		},
		"sets aside word.Parse, which a question asks": func(a *Adapter) { word(a).Unasked = map[string]string{"Parse": "made up"} },
		"sets aside word.Valid, and not why": func(a *Adapter) {
			word(a).Reads = slices.Delete(slices.Clone(word(a).Reads), 1, 2)
			word(a).Unasked = map[string]string{"Valid": ""}
		},
		"gives CHARACTER of count by a limit, and it is no writer's reason": func(a *Adapter) { a.Formats["count"].WriterLimits = map[string]string{"CHARACTER": "RANGE"} },
		"by the limit NOPE, which count has not":                            func(a *Adapter) { a.Formats["count"].WriterLimits = map[string]string{"NEGATIVE": "NOPE"} },
		"states the section Nope, which the README has not":                 func(a *Adapter) { a.Sections["Nope"] = Section{Why: "made up"} },
		"and not why it asks nothing":                                       func(a *Adapter) { a.Sections["The names of digits"] = Section{} },
		"with no question":                                                  func(a *Adapter) { a.Sections["The names of digits"] = Section{Asks: map[string]int{}} },
		"places the option zzz under The names of digits, which names it not": func(a *Adapter) {
			a.Formats["count"].Listing.Options["zzz"] = madeIsInt
			a.Untabled = map[string]string{"option zzz": "The names of digits"}
		},
		"places option yyy under The names of digits, and its listing has no such name": func(a *Adapter) { a.Untabled = map[string]string{"option yyy": "The names of digits"} },
		"places option max under The options, and a table states it":                    func(a *Adapter) { a.Untabled = map[string]string{"option max": "The options"} },
		"lists the reason WORD of count, which no row gives it":                         func(a *Adapter) { a.Formats["count"].Listing.Reasons["WORD"] = true },
		"the port declares NOPE, which marks no case":                                   func(a *Adapter) { a.Declared["NOPE"] = "made up" },
		"the adapter lists the constraint NOPE, which no table of the README states": func(a *Adapter) {
			a.Formats["count"].Listing.Constraints = append(slices.Clone(a.Formats["count"].Listing.Constraints), "NOPE")
		},
		"the listing gives count NOPE, which no case of it states": func(a *Adapter) {
			a.Formats["count"].Listing.Constraints = append(slices.Clone(a.Formats["count"].Listing.Constraints), "NOPE")
		},
		"says no case of count states CHARACTER, and one does": func(a *Adapter) { a.Uncased = map[string]map[string]string{"count": {"CHARACTER": "made up"}} },
		"says why no case of count states NOPE, no name of it": func(a *Adapter) { a.Uncased = map[string]map[string]string{"count": {"NOPE": "made up"}} },
	} {
		h := madeHub(t, change)
		faults := slices.Clone(h.faults)
		if len(faults) == 0 {
			faults = h.run(true, true, nil).faults
		}
		if !holding(faults, words) {
			t.Errorf("%s: %v", words, faults[:min(len(faults), 4)])
		}
	}
}

// A row of the ceilings of max_length that goes on with an option holds a case that sets it.
func TestALengthRowWithAnOptionHoldsTheCasesThatSetIt(t *testing.T) {
	r := &readme{lengths: []lengthRow{{formats: []string{"count"}, needs: []string{"allow_plus"}, def: 8, ceiling: 64}}}
	if _, ok := r.lengthBound("count", map[string]any{}, "max_length"); ok {
		t.Error("a case that sets no allow_plus is held to the row's default")
	}
	if _, ok := r.lengthCeiling("count", map[string]any{}); ok {
		t.Error("a case that sets no allow_plus is held to the row's ceiling")
	}
	plus := map[string]any{"allow_plus": true}
	if n, ok := r.lengthBound("count", plus, "max_length"); !ok || n != 8 {
		t.Error(n, ok)
	}
	if n, ok := r.lengthCeiling("count", plus); !ok || n != 64 {
		t.Error(n, ok)
	}
}

// A limit of two ends holds a text of a minus sign to its low end, and every other to its high.
func TestALimitOfTwoEndsHoldsATextToTheEndItBreaks(t *testing.T) {
	h := &Hub{adapter: &Adapter{}, readme: &readme{limits: []limitRow{{"RANGE", []string{"count"}, big.NewInt(-9), big.NewInt(9)}}}}
	for text, want := range map[string]int64{"-10": -9, "10": 9} {
		c := &Case{Format: "count", Input: []rune(text), HasInput: true}
		if got := h.limitFigures(c, "RANGE"); len(got) != 1 || got[0].(*big.Int).Int64() != want {
			t.Errorf("%s: %v, expected %d", text, got, want)
		}
	}
	octets := &Case{Format: "count", Octets: []byte("-10"), HasOctets: true}
	if got := h.limitFigures(octets, "RANGE"); len(got) != 1 || got[0].(*big.Int).Int64() != -9 {
		t.Errorf("octets: %v", got)
	}
}

// Two values of JSON are the same only where each key of either is in both.
func TestTwoMapsOfJSONAreTheSameOnlyByEveryKey(t *testing.T) {
	small, large := map[string]any{"a": int64(1)}, map[string]any{"a": int64(1), "b": int64(2)}
	if sameJSON(small, large) || sameJSON(large, small) {
		t.Error("a map is the same as one of a key more")
	}
	if !sameJSON(large, map[string]any{"b": int64(2), "a": int64(1)}) {
		t.Error("a map is not the same as itself")
	}
}

// A length that is neither a least nor a most is broken by any other count.
func TestALengthOfNeitherEndIsBrokenByAnyOtherCount(t *testing.T) {
	for _, each := range []struct {
		length       string
		bound, count int64
		want         bool
	}{{"length", 3, 3, false}, {"length", 3, 2, true}, {"length", 3, 4, true},
		{"min_length", 3, 2, true}, {"min_length", 3, 4, false}, {"max_length", 3, 4, true}, {"max_length", 3, 3, false}} {
		if got := breaks(each.length, each.bound, each.count); got != each.want {
			t.Errorf("%+v: %v", each, got)
		}
	}
}

// The partner of a case, for a bound of a text's exact value, is another case of its format and
// options, whose input is its written, refused for that bound.
func TestThePartnerOfACaseIsOfItsFormatOptionsAndBound(t *testing.T) {
	max5, max7 := map[string]any{"max": int64(5)}, map[string]any{"max": int64(7)}
	text := []rune("6")
	refused := func(id, format string, options map[string]any, constraint string) *Case {
		return &Case{ID: id, Format: format, Options: options, HasInput: true, Input: text, Refused: map[string]any{"constraint": constraint}}
	}
	self := refused("self", "count", max5, "max")
	self.HasWritten, self.Written = true, text
	partner := refused("partner", "count", max5, "max")
	h := &Hub{readme: &readme{exactBounds: []ofRow{{"max", []string{"count", "word"}}, {"min", []string{"count", "word"}}}},
		families: []*family{{cases: []*Case{self, refused("other options", "count", max7, "max"), refused("other format", "word", max5, "max"),
			refused("other bound", "count", max5, "min")}}}}
	h.findPartners()
	if got := h.partnerOf(self, "max"); got != nil {
		t.Errorf("a partner where none is but the case itself: %s", got.ID)
	}
	if got := h.partnerOf(self, "min"); got == nil || got.ID != "other bound" {
		t.Errorf("the partner for min: %v", got)
	}
	h.families[0].cases = append(h.families[0].cases, partner)
	h.findPartners()
	if got := h.partnerOf(self, "max"); got != partner {
		t.Errorf("the partner for max: %v", got)
	}
	none := &Case{ID: "none", Format: "count", Options: max5}
	if got := h.partnerOf(none, "max"); got != nil {
		t.Errorf("a case of no written has the partner %s", got.ID)
	}
}

// The refusal a case asks of a read and of a write: a limit by its kind wherever it is named, a
// count absent but where the case states one, and the index of a writer's limit none.
func TestTheRefusalACaseAsksIsOfItsKind(t *testing.T) {
	h := &Hub{tally: newTally(), readme: &readme{}, formats: map[string]*format{"count": {name: "count", limits: []string{"RANGE", "SIZE"}, writerReasons: []string{"NEGATIVE"}}},
		adapter: &Adapter{Declared: map[string]string{}, Formats: map[string]*FormatAdapter{"count": {WriterLimits: map[string]string{"NEGATIVE": "RANGE"}}}}}
	c := &Case{ID: "c", Format: "count"}
	for what, each := range map[string]struct {
		got  expected
		want expected
	}{
		"a read refused for a limit that is a constraint": {h.readExpected(c, map[string]any{"constraint": "SIZE"}),
			expected{kind: KindLimit, name: "SIZE", index: noIndex, count: countAbsent, boundRequired: true}},
		"a write refused for a writer's reason given by a limit": {h.writeExpected(c, map[string]any{"reason": "NEGATIVE"}, countFree),
			expected{kind: KindLimit, name: "RANGE", index: noIndex, count: countAbsent, boundRequired: true}},
		"a write refused for a limit that is a reason": {h.writeExpected(c, map[string]any{"reason": "SIZE"}, countFree),
			expected{kind: KindLimit, name: "SIZE", index: unjudged, count: countAbsent}},
		"a write refused for a limit that is a constraint": {h.writeExpected(c, map[string]any{"constraint": "SIZE"}, countFree),
			expected{kind: KindLimit, name: "SIZE", index: unjudged, count: countFree, boundRequired: true}},
	} {
		each.got.bounds = nil
		if !reflect.DeepEqual(each.got, each.want) {
			t.Errorf("%s: %+v, expected %+v", what, each.got, each.want)
		}
	}
	if got := countRuleOf(map[string]any{}); got != countAbsent {
		t.Errorf("a refusal of no count: %+v", got)
	}
	if got := countRuleOf(map[string]any{"count": int64(4)}); got != (countRule{kind: "is", is: 4}) {
		t.Errorf("a refusal of a count: %+v", got)
	}
}

// What the reader holds of a refusal: a fault of a caller refusal as it, a figure of any integer
// kind, the keys each caller refusal is handed, and a count that breaks the bound it names.
func TestTheSmallRulesOfAPortsRefusal(t *testing.T) {
	if _, faults := (&Hub{}).portRefusal(&FormatAdapter{}, &CallerRefused{fault: "the fault"}); !slices.Equal(faults, []string{"the fault"}) {
		t.Errorf("a caller refusal's fault: %v", faults)
	}
	for _, v := range []any{uint8(200), uint64(1 << 63), int8(-5)} {
		if n, ok := asBig(v); !ok || n.String() != fmt.Sprint(v) {
			t.Errorf("%T %v: %v", v, v, n)
		}
	}
	for want, got := range map[string][]string{
		"text from to f": requiredHanded("read", "Syntax"),
		"text f":         requiredHanded("write", "Syntax"),
		"f":              requiredHanded("write", "Length"),
	} {
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v", want, got)
		}
	}
	e := expected{kind: KindConstraint, name: "max_length", index: noIndex, count: countRule{kind: "breaks", length: "max_length", bound: 3}}
	for count, want := range map[int64]string{4: "", 3: "the count 3, which breaks no max_length of 3", -1: "the count -1, which breaks no max_length of 3"} {
		if got := refusalDiffers(&PortRefusal{Kind: KindConstraint, Name: "max_length", Index: -1, Count: count}, e, "", nil, nil); got != want {
			t.Errorf("the count %d: %q", count, got)
		}
	}
}

// The words of a refusal hold no character outside printable ASCII in any form Go quotes it in,
// no octets the caller gave as a quotation writes them, and no whole text of the options but
// where the words do not change with it.
func TestTheWordsOfARefusalAreHeldInEachForm(t *testing.T) {
	if got := wordsFaults("w", `refused at "1\t"`, input{characters: []rune{'\t'}}, false); len(got) != 1 {
		t.Errorf("a tab as Go quotes it: %v", got)
	}
	if got := wordsFaults("w", `refused at "\u00e9"`, input{characters: []rune{'é'}}, false); len(got) != 1 {
		t.Errorf("an e acute as Go quotes it: %v", got)
	}
	octets := input{octets: map[string]bool{"\xc3\xa9\xff": true}}
	if got := wordsFaults("w", "refused at "+strconv.Quote("\xc3\xa9\xff"), octets, false); !holding(got, "holds the octets the caller gave") {
		t.Errorf("octets of no UTF-8 quoted: %v", got)
	}
	stated := input{wholes: [][2]string{{"abcd", "the whole text"}}, stated: `{"key": "abcd"}`}
	if got := wordsFaults("w", "refused for abcd", stated, false); !holding(got, "holds the whole text") {
		t.Errorf("a text of the options, in words that change with it: %v", got)
	}
	if got := wordsFaults("w", "refused for abcd", stated, true); len(got) != 0 {
		t.Errorf("a text of the options, in words that do not change: %v", got)
	}
}

// A text is altered at its last code point only past the index a refusal names.
func TestATextIsAlteredOnlyPastTheIndex(t *testing.T) {
	for _, each := range []struct {
		text  string
		index int
		want  string
	}{{"12", 0, "13"}, {"12", 1, ""}, {"12", 5, ""}, {"12", -1, "13"}, {"az", 0, "aa"}, {"a!", 0, ""}} {
		got, ok := alteredText([]rune(each.text), each.index)
		if (each.want == "") == ok || string(got) != each.want {
			t.Errorf("%+v: %q %v", each, string(got), ok)
		}
	}
}

// A capability the README tables is known where the contract, the adapter's own or its
// declarations, or a writer's reason of a format names it.
func TestACapabilityIsKnownByEachThatNamesIt(t *testing.T) {
	h := &Hub{adapter: &Adapter{Own: map[string]func(*Case) bool{"own": nil}, Declared: map[string]string{"declared": "made up"}},
		formats: map[string]*format{"count": {writerReasons: []string{"NEGATIVE"}}, "pair": {listing: Listing{WriterReasons: []string{"SURROGATE"}}}}}
	for name, want := range map[string]bool{capOctets: true, capCount: true, "own": true, "declared": true, "NEGATIVE": true, "SURROGATE": true, "NOPE": false} {
		if h.knownCapability(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

// The figure of a bound is the adapter's, an integer option's as set, or the default of one
// unset; a digit bound is of its reason and format alone; and no README is no figure.
func TestTheFigureOfABoundIsOfItsOptionAndItsRow(t *testing.T) {
	fa := &FormatAdapter{}
	h := &Hub{tally: newTally(), adapter: &Adapter{Formats: map[string]*FormatAdapter{"count": fa}},
		readme: &readme{digitBounds: []digitRow{{"max_digits", []string{"count"}, "CHARACTER"}}}}
	unset, set := &Case{Format: "count"}, &Case{Format: "count", Options: map[string]any{"max_digits": int64(3)}}
	figure := func(got []any) string { return fmt.Sprint(got) }
	if got := figure(h.digitBounds(set, "CHARACTER")); got != "[3]" {
		t.Errorf("set: %s", got)
	}
	if got := h.digitBounds(set, "EMPTY"); got != nil {
		t.Errorf("another reason: %v", got)
	}
	if got := h.digitBounds(&Case{Format: "word", Options: set.Options}, "CHARACTER"); got != nil {
		t.Errorf("another format: %v", got)
	}
	if got := h.digitBounds(unset, "CHARACTER"); got != nil || len(h.tally.unheld) != 0 {
		t.Errorf("unset, of no figure: %v %v", got, h.tally.unheld)
	}
	fa.OptionDefault = func(string) (int64, bool) { return 5, true }
	if got := figure(h.digitBounds(unset, "CHARACTER")); got != "[5]" {
		t.Errorf("unset, of a default: %s", got)
	}
	if got, ok := h.figureOf(unset, "max"); !ok || fmt.Sprint(got) != "5" {
		t.Errorf("the figure of an option unset, of a default: %v", got)
	}
	fa.Figure = func(string, *Case) (any, bool) { return 7, true }
	if got := figure(h.digitBounds(unset, "CHARACTER")); got != "[7]" {
		t.Errorf("unset, of a figure: %s", got)
	}
	h.readme = nil
	if h.digitBounds(set, "CHARACTER") != nil || h.limitFigures(set, "RANGE") != nil {
		t.Error("a figure of no README")
	}
	if sameFigure(big.NewFloat(math.Inf(1)), int64(5)) || !sameFigure(big.NewFloat(2.5), big.NewRat(5, 2)) || sameFigure((*big.Float)(nil), 0) {
		t.Error("a float compared by its value")
	}
}

type madeChain struct{ inner error }

func (*madeChain) Error() string   { return "chain" }
func (e *madeChain) Unwrap() error { return e.inner }

// A refusal held inside another is held to a depth, and to the library's package.
func TestARefusalInsideAnotherIsOfTheLibraryToADepth(t *testing.T) {
	h := madeHub(t)
	chain := reflect.TypeFor[*madeChain]()
	h.adapter.Wraps = map[reflect.Type][]reflect.Type{chain: {chain, reflect.TypeFor[*strconv.NumError]()}}
	var deep error = &madeChain{}
	for range 12 {
		deep = &madeChain{deep}
	}
	if faults := h.wrappedFaults(deep, 0); !holding(faults, "holds refusals inside it deeper than 8") {
		t.Errorf("a chain of 12: %v", faults)
	}
	if faults := h.wrappedFaults(&madeChain{&strconv.NumError{Func: "f", Num: "1", Err: strconv.ErrSyntax}}, 0); !holding(faults, "is of strconv, no package of the library") {
		t.Errorf("a refusal of strconv inside: %v", faults)
	}
	h.adapter.Wraps[chain] = append(h.adapter.Wraps[chain], reflect.TypeFor[*madeWithIs]())
	if faults := h.wrappedFaults(&madeChain{&madeWithIs{}}, 0); !holding(faults, "the adapter reads no refusal of its type *hubsuite_test.madeWithIs, which a *hubsuite_test.madeChain holds inside it") {
		t.Errorf("a refusal the adapter reads not, inside: %v", faults)
	}
}

// One type may be the library's refusal of several kinds: the kind is the one the adapter reads
// it as, of those it states.
func TestOneTypeMayBeTheRefusalOfSeveralKinds(t *testing.T) {
	both := func(a *Adapter) {
		a.Formats["word"].RefusalTypes[KindConstraint] = a.Formats["word"].RefusalTypes[KindSyntax]
	}
	if l, faults := madeLineFaults(t, both); len(faults) > 0 || !l.ok() {
		t.Fatal(faults, l.failed)
	}
	_, faults := madeLineFaults(t, func(a *Adapter) {
		both(a)
		a.Refusal = madeRefusalWith(func(p *PortRefusal) {
			if p.Name == "EMPTY" {
				p.Kind = KindLimit
			}
		})
	})
	if !holding(faults, "the adapter reads a *hubsuite_test.WordSyntaxError as limit, and the adapter states it of [syntax constraint]") {
		t.Fatal(faults)
	}
}

// The note by which the hub's tool says it planted nothing, of a suite of no write, is no plant,
// and its words are the tool's own.
func TestTheToolsNoteOfNoPlantIsNoPlant(t *testing.T) {
	tool, err := os.ReadFile(filepath.Join(portHub().root, "conformance", "tools", "ltr8cases.py"))
	if err != nil {
		t.Fatal(err)
	}
	said := "the suite: no case and no row holds what a fault of a write needs, so none planted"
	if !strings.Contains(string(tool), `"`+said+`"`) {
		t.Fatalf("the hub's tool says no %q", said)
	}
	if notes, none := toolNotes(said + "\n"); len(notes) > 0 || none != said {
		t.Fatal(notes, none)
	}
	if notes, none := toolNotes("count-reads.a.1\n\nREADME.md: the row dropped\n"); len(notes) != 2 || none != "" {
		t.Fatal(notes, none)
	}
}

// A figure of the README is read with its unit and its commas: "128 MiB" is 134217728.
func TestAFigureOfTheReadmeIsReadWithItsUnit(t *testing.T) {
	for cell, want := range map[string]int64{"128 MiB": 128 << 20, "16 KiB": 16 << 10, "1,024": 1024, "64": 64} {
		if n, ok := figureOf(cell); !ok || n != want {
			t.Errorf("%s is %d, %v", cell, n, ok)
		}
	}
	if _, ok := figureOf("many"); ok {
		t.Error("many is a figure")
	}
}

// The bound of a digit bound a write's syntax refusal holds is held to the option's figure, as a
// read's is; a bound no option and no table gives is listed under NOT HELD.
func TestTheDigitBoundOfAWriteIsHeld(t *testing.T) {
	bound := func(b any) func(a *Adapter) {
		return func(a *Adapter) {
			a.Refusal = madeRefusalWith(func(p *PortRefusal) {
				if p.Name == "CHARACTER" {
					p.Bound = b
				}
			})
		}
	}
	_, faults := madeLineFaults(t, bound(int64(3)))
	if !holding(faults, "count-writes.w.5: NewCountFormat.Append(into room) refused with syntax CHARACTER: the bound 3") {
		t.Fatal(faults)
	}
	h := madeHub(t, bound(int64(3)))
	l := h.run(false, true, nil)
	if !slices.ContainsFunc(l.notes, func(n string) bool {
		return strings.Contains(n, "NOT HELD: word: ") && strings.Contains(n, "refusals of CHARACTER hold a bound that no option and no table of the README gives")
	}) {
		t.Fatal(l.notes)
	}
}

// A write that is a function is called with the format first where its first parameter takes
// the format, and with its arguments alone where it is a function of the value alone.
func TestAWriteThatIsAFunctionTakesTheFormatOnlyWhereItsFirstParameterDoes(t *testing.T) {
	f := StandardCount
	if formatOf(CountOctets, f) != any(f) {
		t.Error("CountOctets is not called with its format")
	}
	for _, fn := range []any{PairText, Pair.Text, strconv.Itoa} {
		if formatOf(fn, f) != nil {
			t.Errorf("%s is called with a format", funcName(fn))
		}
	}
	if formatOf(CountOctets, nil) != nil {
		t.Error("a format of none")
	}
}

// A method of a type of format that serves several formats is stated once, by the formats it
// serves, and is set aside of the others with no Unasked; the notes list it once.
func TestAMemberOfATypeOfSeveralFormatsIsStatedOnce(t *testing.T) {
	l, faults := madeLineFaults(t, func(a *Adapter) {
		a.Formats["word-text"].Reads = slices.Delete(slices.Clone(a.Formats["word-text"].Reads), 1, 2)
		a.Members = map[reflect.Type]map[string][]string{reflect.TypeFor[*WordFormat](): {"Valid": {"word"}, "ValidRange": {"word"}, "ValidBytes": {"word"}}}
	})
	// The figures of the reads no longer asked of word-text move; nothing else is a fault.
	faults = slices.DeleteFunc(faults, func(f string) bool { return strings.HasPrefix(f, "the run asked ") })
	if len(faults) > 0 || len(l.failed) > 0 {
		t.Fatal(faults, l.failed)
	}
	if !holding(l.notes, "*hubsuite_test.WordFormat: Valid, ValidBytes, ValidRange asked of word alone, and set aside of its other formats") {
		t.Fatal(l.notes)
	}
}

// A constraint in force by a rule where a case does not set it is stated so, and is then no
// fault of a case that sets it not; the notes list the rule.
func TestAConstraintInForceByARuleIsStated(t *testing.T) {
	p := madeSuitePlant{"count-options.json", `"options": {"min_length": 3}, "input": "12", "refused"`, `"input": "12", "refused"`, ""}
	a := madeAdapter()
	a.Formats["count"].Listing.InForce = map[string]string{"min_length": "made up"}
	l := openHub(a, madeSuitePlanted(t, p)).run(true, true, nil)
	if holding(l.faults, "min_length is not in force") {
		t.Fatal(l.faults)
	}
	if !holding(l.notes, "NOT HELD: count: min_length is in force where a case does not set it, by the adapter's rule: made up") {
		t.Fatal(l.notes)
	}
	// The entry is one claim of the header's count.
	claims := func(l *Line) string {
		for _, n := range l.notes {
			if strings.Contains(n, " claims of the adapter") {
				return n
			}
		}
		return ""
	}
	without := openHub(madeAdapter(), madeSuitePlanted(t, p)).run(true, true, nil)
	var n, m int
	fmt.Sscanf(claims(l), "NOT HELD: %d claims", &n)
	fmt.Sscanf(claims(without), "NOT HELD: %d claims", &m)
	if n != m+1 {
		t.Errorf("%d claims with the entry, and %d without", n, m)
	}
}

// A format whose adapter names no hidden parts is listed under NOT HELD: a copy of every other
// character of the input is held by no hold.
func TestAFormatOfNoHiddenPartsIsListed(t *testing.T) {
	l := madeHub(t, func(a *Adapter) { a.Formats["word"].HiddenParts = nil }).run(true, true, nil)
	if !holding(l.notes, "NOT HELD: word: the adapter names no part of the input a refusal must not hold whatever its length") || !holding(l.notes, "as a copy of every other character") {
		t.Error(l.notes)
	}
}

// A figure of several named values, as a size of bits and signedness, is the same only where each
// value is: the adapter's Figure and its Refusal's Bound give it as one map.
func TestAFigureOfSeveralValuesIsHeldByEach(t *testing.T) {
	size := func(bits int64, signed bool) any { return map[string]any{"bits": bits, "signed": signed} }
	if !sameFigure(size(64, true), size(64, true)) || sameFigure(size(64, true), size(64, false)) || sameFigure(size(64, true), size(32, true)) {
		t.Error("a figure of two values")
	}
	e := expected{kind: KindLimit, name: "SIZE", index: noIndex, count: countAbsent, bounds: []any{size(64, true)}}
	if d := refusalDiffers(&PortRefusal{Kind: KindLimit, Name: "SIZE", Index: -1, Count: -1, Bound: size(64, false)}, e, "", nil, nil); d == "" {
		t.Error("a size of another signedness is held")
	}
}

// The notes of a run are for a person to read: one line of each kind for each format, its count
// within it, and never a line for each refusal, case or method.
func TestTheNotesAreOneLineOfEachKind(t *testing.T) {
	l := madeHub(t).run(true, true, nil)
	figures := regexp.MustCompile(`[0-9]+`)
	seen := map[string]string{}
	for _, n := range l.notes {
		kind := figures.ReplaceAllString(n, "N")
		if other, ok := seen[kind]; ok {
			t.Errorf("two notes of one kind:\n%s\n%s", other, n)
		}
		seen[kind] = n
	}
	if len(l.notes) > 8*len(madeAdapter().Formats)+40 {
		t.Errorf("%d notes", len(l.notes))
	}
	// Two methods not asked for one reason are one note.
	why := madeAdapter().Formats["count"].Unasked["Grammar"]
	l = madeHub(t, func(a *Adapter) { a.Formats["count"].Unasked["Parse"] = why }).run(true, true, nil)
	if !slices.Contains(l.notes, "count: Grammar, Parse not asked: "+why) {
		t.Error(l.notes)
	}
}

// A case the adapter asks in no range is listed under NOT HELD, by its count.
func TestACaseAskedInNoRangeIsListed(t *testing.T) {
	l := madeHub(t, func(a *Adapter) {
		a.Formats["word"].RangedCase = func(c *Case) bool { return c.ID != "words.r.1" }
	}).run(true, true, nil)
	if !holding(l.notes, "NOT HELD: word: 1 cases the adapter's RangedCase asks in no range") {
		t.Fatal(l.notes)
	}
}

// A write declines a value only for the cause the adapter states, and writes every value of no
// such cause: a decline of any other value is a fault, and so is a write of one of the cause.
func TestAWriteDeclinesOnlyForTheCauseStated(t *testing.T) {
	big := func(fields, _ any) bool { return fields.(map[string]any)["n"].(int64) > 100 }
	declines := func(of func(fields, held any) bool) func(a *Adapter) {
		return func(a *Adapter) {
			w := &a.Formats["count"].Writes[1]
			args := w.Args
			w.Args = func(fields, held any) ([]any, bool) {
				if big(fields, held) {
					return nil, false
				}
				return args(fields, held)
			}
			if of != nil {
				a.Formats["count"].Declines = map[string]Decline{"AppendInt": {"made up", of}}
			}
		}
	}
	if _, faults := madeLineFaults(t, declines(nil)); !holding(faults, `AppendInt declines the value {"n": 123456789}, which is of no cause the adapter states it declines for`) {
		t.Error(faults)
	}
	l, faults := madeLineFaults(t, declines(big))
	faults = slices.DeleteFunc(faults, func(f string) bool { return strings.HasPrefix(f, "the run asked ") })
	if len(faults) > 0 || !holding(l.notes, "values declined by the adapter, for made up") {
		t.Error(faults, l.notes)
	}
	all := func(any, any) bool { return true }
	if _, faults := madeLineFaults(t, declines(all)); !holding(faults, `AppendInt writes the value {"n": 5}, which is of the cause the adapter states it declines for, made up`) {
		t.Error(faults)
	}
}

// An answer is the same as a case's only of the same JSON type: no int for an int64, no float, no
// text of a figure, and no other type behind an interface.
func TestAnAnswerIsComparedByItsType(t *testing.T) {
	for _, each := range [][2]any{{int64(1), 1}, {int64(1), float64(1)}, {int64(1), "1"}, {"1", []byte("1")},
		{[]any{int64(1)}, []int64{1}}, {map[string]any{"n": int64(1)}, map[string]int64{"n": 1}}, {true, "true"}} {
		if sameJSON(each[0], each[1]) || sameJSON(each[1], each[0]) {
			t.Errorf("%T and %T are the same", each[0], each[1])
		}
	}
}

// A run of the input that a refusal's words hold is a copy where moving it moves the words, and the
// library's own where it does not. Where the text moved is refused otherwise, the words are the
// library's own if a text of another case of the format, without the run, is refused in them; and
// where none is, the run is not judged, and is counted under NOT HELD.
func TestARunIsJudgedByMovingItAndByTheWordsOfOtherCases(t *testing.T) {
	h := madeHub(t)
	c := &Case{ID: "a run", Format: "word", HasInput: true, Input: []rune("xabC"), Refused: map[string]any{}}
	refused := func(index int, words string) *outcome {
		return &outcome{results: []any{nil, &WordSyntaxError{Reason: CountCharacter, Index: index, held: words}}}
	}
	for _, each := range []struct {
		label          string
		do             func(text string) *outcome
		judged, moved  bool
		unjudgedCounts int
	}{
		{"a copy", func(text string) *outcome { return refused(0, text) }, true, true, 0},
		{"the library's own", func(string) *outcome { return refused(0, "fixed") }, true, false, 0},
		{"found elsewhere", func(text string) *outcome {
			if strings.Contains(text, movedPart("abC")) {
				return &outcome{results: []any{nil, nil}}
			}
			return refused(0, "fixed")
		}, true, false, 0},
		{"the library's own words, which hold the run", func(text string) *outcome {
			if strings.Contains(text, movedPart("abC")) {
				return &outcome{results: []any{nil, nil}}
			}
			return refused(0, "fixed abC")
		}, true, false, 0},
		// The words hold the run, the moved text is accepted, and no text without the run is
		// refused in words that hold it: a run of letters may be the library's word, and it is
		// not judged.
		{"found in a text of the run alone", func(text string) *outcome {
			switch {
			case strings.Contains(text, movedPart("abC")):
				return &outcome{results: []any{nil, nil}}
			case strings.Contains(text, "abC"):
				return refused(0, "with abC")
			}
			return refused(0, "without")
		}, false, false, 1},
		// The moved text is refused otherwise, and its words hold the moved run.
		{"moved into another refusal", func(text string) *outcome {
			if strings.Contains(text, movedPart("abC")) {
				return refused(1, text)
			}
			return refused(0, text)
		}, true, true, 0},
		{"the text read is not refused", func(string) *outcome { return &outcome{results: []any{nil, nil}} }, false, false, 1},
	} {
		before := maps.Clone(h.tally.unheld)
		judged, moved := h.movesBy(c, each.label, string(c.Input), each.do)("abC")
		counted := 0
		for words, n := range h.tally.unheld {
			if strings.Contains(words, "are taken as the library's own words") {
				counted += n - before[words]
			}
		}
		if judged != each.judged || moved != each.moved || counted != each.unjudgedCounts {
			t.Errorf("%s: judged %v, moved %v, counted %d", each.label, judged, moved, counted)
		}
	}
	// A run of octets of no UTF-8 is moved octet by octet, and stays no UTF-8: a library that
	// refuses UTF-8 otherwise refuses the moved octets alike.
	octets := &Case{ID: "a run of octets", Format: "word", HasOctets: true, Octets: []byte("xab\xffC"), Refused: map[string]any{}}
	copied := func(text string) *outcome {
		if utf8.ValidString(text) {
			return refused(9, "valid")
		}
		return refused(0, text)
	}
	if judged, moved := h.movesBy(octets, "octets", string(octets.Octets), copied)("ab\xffC"); !judged || !moved {
		t.Errorf("a run of no UTF-8: judged %v, moved %v", judged, moved)
	}
	// A run of punctuation, which no move changes, held in words no other text's refusal holds.
	punct := &Case{ID: "a run of punctuation", Format: "word", HasInput: true, Input: []rune("x~/%y"), Refused: map[string]any{}}
	if judged, moved := h.movesBy(punct, "punctuation", string(punct.Input), func(text string) *outcome {
		return refused(0, text)
	})("~/%"); !judged || !moved {
		t.Errorf("a run of punctuation: judged %v, moved %v", judged, moved)
	}
}

// A run of three code points of the text a write would write is no leak of the refusal's: the
// reader spells the text, and its runs are not held, which the notes list.
func TestARunOfTheTextAWriteWouldWriteIsListed(t *testing.T) {
	planted(t, "write-run-spelt")
	l := madeHub(t).run(true, true, nil)
	if faults := madeFaults(l); len(faults) > 0 || !holding(l.notes, "a write's refusal is held to no run of three code points of the text it writes") {
		t.Error(faults, l.notes)
	}
}

// Of an octets case, a run of three code points of its octets that a refusal's words hold is
// moved in the octets: fixed words that share it pass, and a copy of three octets of the input
// fails.
func TestARunOfAnOctetsCaseIsMovedInTheOctets(t *testing.T) {
	p := madeSuitePlant{"count-reads.json", `"octets": "c3", "refused": {"reason": "CHARACTER", "index": 0}`, `"octets": "31323334c3", "refused": {"reason": "CHARACTER", "index": 4}`, ""}
	root := madeSuitePlanted(t, p)
	leaks := func(l *Line) []string {
		return slices.DeleteFunc(slices.Clone(l.faults), func(f string) bool {
			return !strings.Contains(f, "count-reads.octets.2") || !strings.Contains(f, "holds")
		})
	}
	if l := openHub(madeAdapter(), root).run(true, true, nil); !l.ok() {
		t.Fatal(l.faults, l.failed)
	}
	t.Run("fixed words", func(t *testing.T) {
		planted(t, "fixed-digits")
		if l := openHub(madeAdapter(), root).run(true, true, nil); len(leaks(l)) > 0 || len(l.failed) > 0 {
			t.Error(leaks(l), l.failed)
		}
	})
	t.Run("a copy", func(t *testing.T) {
		planted(t, "leak-octets-three")
		if l := openHub(madeAdapter(), root).run(true, true, nil); !holding(l.failed["count-reads.octets.2"], "holds a run of three code points") {
			t.Error(l.failed)
		}
	})
}

// A read whose receiver takes no caller's refusal is stated so, and is then held to give the
// library's own refusal of the format with the reader's: one stated so that hands the caller's
// refusal is a fault, and one not stated so that gives the library's is a fault.
func TestAReadWhoseReceiverTakesNoCallerIsStated(t *testing.T) {
	noCaller := func(a *Adapter) {
		for i, r := range a.Formats["count"].Reads {
			if r.Name == "ParseCount" {
				a.Formats["count"].Reads[i].NoCaller = "made up"
			}
		}
	}
	t.Run("not stated", func(t *testing.T) {
		planted(t, "grammar-no-caller")
		if l := madeHub(t).run(true, true, nil); !holding(madeFaults(l), "with the reader's refusals.ParseCount(a string) refused with syntax CHARACTER: the library's refusal, and not the reader's caller refusal") {
			t.Error(madeFaults(l))
		}
	})
	t.Run("stated", func(t *testing.T) {
		planted(t, "grammar-no-caller")
		if l := madeHub(t, noCaller).run(true, true, nil); !l.ok() {
			t.Error(madeFaults(l))
		}
	})
	t.Run("stated wrongly", func(t *testing.T) {
		if l := madeHub(t, noCaller).run(true, true, nil); !holding(madeFaults(l), "with the reader's refusals.ParseCount(a string) refused with syntax CHARACTER: the reader's caller refusal, and not the library's") {
			t.Error(madeFaults(l))
		}
	})
	t.Run("a Receiver that panics", func(t *testing.T) {
		panics := func(a *Adapter) {
			for i, r := range a.Formats["count"].Reads {
				if r.Name == "ParseCount" {
					a.Formats["count"].Reads[i].Receiver = func(any) any { panic("no grammar") }
				}
			}
		}
		if l := madeHub(t, panics).run(true, true, nil); !holding(madeFaults(l), "the adapter's Receiver made no receiver of the *hubsuite_test.CountFormat: panicked: no grammar") {
			t.Error(madeFaults(l)[:min(4, len(madeFaults(l)))])
		}
	})
}

// A read or a write stated under no option is held, of a case that sets options, to the standard
// format's answer and not to the case's: one not stated so fails the cases its options refuse,
// and one stated so whose answer changes with the options is a fault.
func TestAnEntryUnderNoOptionIsHeldToTheStandardFormat(t *testing.T) {
	if l := madeHub(t).run(true, true, nil); !l.ok() || !holding(l.notes, "count: CountText, under no option (a function of the value alone), held to the standard format's answer in") {
		t.Fatal(madeFaults(l), l.notes)
	}
	unstated := func(a *Adapter) { a.Formats["count"].UnderNoOption = nil }
	if l := madeHub(t, unstated).run(true, true, nil); !holding(madeFaults(l), "count-writes.w.4: NewCountFormat.CountText wrote \"50\", expected constraint max") {
		t.Error(madeFaults(l))
	}
	wrong := func(a *Adapter) { a.Formats["count"].UnderNoOption["AppendInt"] = "made up" }
	if l := madeHub(t, wrong).run(true, true, nil); !holding(madeFaults(l), "AppendInt(into room) is stated under no option, and refused with a *hubsuite_test.CountConstraintError under the case's options, and answered") {
		t.Error(madeFaults(l))
	}
}

// An accessor the adapter's FieldsAsk asks through the Asker is asked, and counted: one it no
// longer reaches is a fault of the figures. An export set aside names the port's test that holds
// it, which the port has.
func TestAnAccessorOfFieldsIsCountedAndASetAsideNamesATest(t *testing.T) {
	if l := madeHub(t).run(true, true, nil); !l.ok() || slices.ContainsFunc(l.notes, func(n string) bool { return strings.Contains(n, "Count.Int") && strings.Contains(n, "NOT HELD") }) {
		t.Fatal(madeFaults(l), l.notes)
	}
	unreached := func(a *Adapter) { a.Formats["count"].FieldsAsk, a.Formats["count"].Fields = nil, madeCountFields }
	if l := madeHub(t, unreached).run(true, true, nil); !holding(l.faults, "the adapter states Count.Int asked by FieldsAsk, and the run's FieldsAsk never asked it") {
		t.Error(l.faults)
	}
	unstated := func(a *Adapter) { a.FieldsAsks = nil }
	if l := madeHub(t, unstated).run(true, true, nil); !holding(l.faults, "FieldsAsk asked Count.Int, which the adapter's FieldsAsks does not state") {
		t.Error(l.faults)
	}
	for reason, words := range map[string]string{
		"made up":                      "the adapter sets aside Count.Digits, and names no test of the port that holds it",
		"made up; TestNoSuchTestAtAll": "the adapter sets aside Count.Digits, held by TestNoSuchTestAtAll, which is no test of the port",
	} {
		l := madeHub(t, func(a *Adapter) { a.SetAside["Count.Digits"] = reason }).run(true, true, nil)
		if !holding(l.faults, words) {
			t.Error(reason, l.faults)
		}
	}
}

func ptrTo[T any](v T) *T { return &v }

// A value read with a field more than the case states is a fault, and so is a refusal whose
// count, index or kind departs from what the contract asks.
func TestEachPartOfARefusalAndAValueIsHeld(t *testing.T) {
	for words, change := range map[string]func(a *Adapter){
		"choice-pairs.a.1: the package.ParsePair(a string) read": func(a *Adapter) {
			fields := a.Formats["pair"].Fields
			a.Formats["pair"].Fields = func(v any) (any, error) {
				m, err := fields(v)
				if m, ok := m.(map[string]any); ok {
					m["extra"] = "x"
				}
				return m, err
			}
		},
		"choice-pairs.a.1: the package.ParsePair(a string) read {\"key\": \"key\"}": func(a *Adapter) {
			fields := a.Formats["pair"].Fields
			a.Formats["pair"].Fields = func(v any) (any, error) {
				m, err := fields(v)
				if m, ok := m.(map[string]any); ok {
					delete(m, "value")
				}
				return m, err
			}
		},
		"a count, where the refusal holds none": func(a *Adapter) { a.Refusal = madeRefusalWith(func(p *PortRefusal) { p.Count = 3 }) },
		"an index, where the refusal names no position": func(a *Adapter) {
			a.Refusal = madeRefusalWith(func(p *PortRefusal) {
				if p.Kind == KindConstraint {
					p.Index = 0
				}
			})
		},
		"no index": func(a *Adapter) {
			a.Refusal = madeRefusalWith(func(p *PortRefusal) {
				if p.Kind == KindSyntax {
					p.Index = -1
				}
			})
		},
		"the adapter reads a *hubsuite_test.WordSyntaxError as constraint": func(a *Adapter) {
			a.Refusal = madeRefusalWith(func(p *PortRefusal) {
				if p.Name == "EMPTY" {
					p.Kind = KindConstraint
				}
			})
		},
	} {
		_, faults := madeLineFaults(t, change)
		if !holding(faults, words) {
			t.Errorf("%s: %v", words, faults[:min(len(faults), 4)])
		}
	}
}

// madeRefusalWith is the made-up adapter's Refusal, each refusal it reads changed.
func madeRefusalWith(change func(p *PortRefusal)) func(error) (PortRefusal, bool) {
	return func(err error) (PortRefusal, bool) {
		p, ok := madeRefusal(err)
		if ok {
			change(&p)
		}
		return p, ok
	}
}

// Each plant of the hub's tool of a write fails the made-up reader by its hold: the drop of the row
// of SURROGATE, a writer's reason that is no reason of a read and that the port declares, among
// them, which leaves the declaration marking no case.
func TestEachWritePlantOfTheHubFailsTheMadeUpReaderByItsHold(t *testing.T) {
	h := madeHub(t)
	departs, _, _ := hubPlantDeparts(t, h, "write", portHub().root, madeAdapter)
	if len(departs) > 0 {
		t.Fatal(departs)
	}
	hold, ok := expectedOf(h, "README.md: the row of the writer's reason SURROGATE dropped")
	if !ok || !slices.Contains(hold.words, "the port declares SURROGATE, which marks no case") {
		t.Errorf("the drop of a writer's reason the port declares: %v", hold.words)
	}
}

// A copy of a hub keeps each file's mode: a hub's script of mode 755 copied as 644 is a status git
// sees in the copy.
func TestACopyKeepsTheModeOfEachFile(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	for name, mode := range map[string]os.FileMode{"run.sh": 0o755, "cases.json": 0o644} {
		if err := os.WriteFile(filepath.Join(from, name), []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(from, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	copyTree(t, from, to)
	for name, mode := range map[string]os.FileMode{"run.sh": 0o755, "cases.json": 0o644} {
		info, err := os.Stat(filepath.Join(to, name))
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, %v, expected %v", name, info.Mode().Perm(), err, mode)
		}
	}
}

// A variadic function is called with each argument from its last parameter on as one element of
// its slice, and with none; an argument of another type is no call.
func TestAVariadicFunctionIsCalled(t *testing.T) {
	join := reflect.ValueOf(func(sep string, parts ...string) string { return strings.Join(parts, sep) })
	for _, each := range []struct {
		args []any
		want string
	}{{[]any{"/", "a", "b"}, "a/b"}, {[]any{"/"}, ""}, {[]any{"/", "a"}, "a"}} {
		if o := invoke(join, each.args); o.failed() || o.first() != each.want {
			t.Errorf("%v: %v %q", each.args, o.results, o.panic)
		}
	}
	if o := invoke(join, []any{"/", 1}); !o.failed() {
		t.Errorf("an int as a string: %v", o.results)
	}
	if o := invoke(join, nil); !o.failed() {
		t.Errorf("no argument: %v", o.results)
	}
}

// A writer's reason the adapter states the port gives by its syntax refusal is asked of the write
// as a syntax refusal, and as the refusal of a value it cannot write otherwise; a statement of a
// reason that is no writer's reason of the format is a fault.
func TestAWritersReasonGivenAsASyntaxRefusalIsStated(t *testing.T) {
	c := &Case{ID: "choice-pairs.v.3", Format: "pair", HasValue: true}
	refused := map[string]any{"reason": "SURROGATE"}
	if e := madeHub(t).writeExpected(c, refused, countAbsent); e.kind != KindUnwritable {
		t.Errorf("unstated: %s", e.kind)
	}
	syntax := func(reasons ...string) func(a *Adapter) {
		return func(a *Adapter) { a.Formats["pair"].WriterSyntax = reasons }
	}
	h := madeHub(t, syntax("SURROGATE"))
	if e := h.writeExpected(c, refused, countAbsent); e.kind != KindSyntax || e.name != "SURROGATE" {
		t.Errorf("stated: %s %s", e.kind, e.name)
	}
	if !holding(madeHub(t, syntax("WORD")).faults, "the adapter gives WORD of pair by a syntax refusal, and it is no writer's reason of pair") {
		t.Error("a reason that is no writer's reason, stated, and no fault")
	}
	// The drop of the reason's row from the README leaves the statement of no writer's reason.
	hold, ok := expectedOf(h, "README.md: the row of the writer's reason SURROGATE dropped")
	if !ok || !slices.Contains(hold.words, "the adapter gives SURROGATE of ") {
		t.Errorf("the drop of a writer's reason the adapter gives by a syntax refusal: %v", hold.words)
	}
}

// A plant of one case that names a fault of the suite in it, and no case failed, lets that case
// fail as well; a plant that names a case failed, or no fault, or no case, lets none.
func TestTheCaseOfAPlantThatNamesAFaultMayFail(t *testing.T) {
	h := madeHub(t)
	note := "choice-pairs.v.2: options of a length beside a value that held none"
	words := []string{"the capability write_options marks"}
	if got := mayFail(h, note, nil, words); !maps.Equal(got, map[string]bool{"choice-pairs.v.2": true}) {
		t.Errorf("a plant naming a fault: %v", got)
	}
	for what, got := range map[string]map[string]bool{
		"a case failed": mayFail(h, note, map[string]bool{"choice-pairs.v.2": true}, words),
		"no fault":      mayFail(h, note, nil, nil),
		"no case":       mayFail(h, "README.md: the row dropped", nil, words),
	} {
		if len(got) > 0 {
			t.Errorf("%s: %v", what, got)
		}
	}
	l := &Line{failed: map[string][]string{"choice-pairs.v.2": {"refused"}}, faults: []string{"the capability write_options marks 1 case"}}
	if held := heldBy(l, nil, map[string]bool{"choice-pairs.v.2": true}, words); len(held) > 0 {
		t.Errorf("the case that may fail, failed: %v", held)
	}
	if held := heldBy(l, nil, nil, words); len(held) == 0 {
		t.Error("the case failed, and no case may fail, and nothing departs")
	}
}

// A row of a table of reasons that gives its reason no index already is planted by no index
// taken out: under a heading of its own formats, its reason may be indexed by another format's
// cases, and the plant would change nothing.
func TestARowOfNoIndexIsNoPlantOfAnIndex(t *testing.T) {
	root := writeMadeHub(t, t.TempDir(), madeCases, madePin)
	readme := filepath.Join(root, "conformance", "cases", "README.md")
	data, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	own := "\n### Of `pair`\n\n| Reason | What is wrong | `index` |\n|---|---|---|\n| `WORD` | a word | absent |\n\n## The options\n"
	text := strings.Replace(string(data), "\n## The options\n", own, 1)
	if err := os.WriteFile(readme, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	h := openHub(madeAdapter(), root)
	for _, p := range readmePlants(t, h) {
		if slices.Contains(p.lines, "| `WORD` | a word | none |") {
			t.Errorf("the row of WORD, absent, planted as none: %v", p.words)
		}
	}
}
