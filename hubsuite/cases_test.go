package hubsuite_test

// This file is one of the shared files of the reader (reader.go names them): the same bytes in
// every Go port. It reads a hub's README and its suite, and holds each to the contract: what it
// finds wrong is a fault of the suite, never a failed case.

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The versions of the case format this reader reads.
var readerVersions = []int{3}

// The constraints that bound a length, beside which alone a refusal holds a count.
var lengthNames = []string{"min_length", "max_length", "length"}

const (
	capOctets       = "octets"
	capLone         = "lone_surrogates"
	capWriteOptions = "write_options"
	capWriteReasons = "write_reasons"
	capCount        = "count"
	largest         = 1<<53 - 1
	beginMarker     = "<!-- common: begin -->"
	endMarker       = "<!-- common: end -->"
	maxDepth        = 64
)

// The capabilities of an answer, which skip no case.
var answerCapabilities = []string{capWriteReasons, capCount}

var (
	caseKeys    = []string{"id", "format", "options", "input", "octets", "value", "refused", "accepted", "written"}
	refusalKeys = []string{"reason", "index", "constraint", "count", "options"}
	fileKeys    = []string{"family", "about", "cases"}
	versionLine = regexp.MustCompile(`^The cases are written to version ([1-9][0-9]*) of the case format\.$`)
	caseName    = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*$`)
	base16      = regexp.MustCompile(`^([0-9a-f]{2})*$`)
)

// ── values ───────────────────────────────────────────────────────────────────────────────────

// A Lone is a text that holds a lone surrogate, as its code points: a case writes one as an array
// of integers, and no Go string holds it. Every other text of a case is a Go string.
type Lone []rune

func isSurrogate(r rune) bool { return r >= 0xD800 && r <= 0xDFFF }

// A JSON value of a case is a string, a Lone, an int64, a bool, a []any or a map[string]any.

// sameJSON is the equality of two values as a case states them: a bool is no number, and a text
// of code points equals no string.
func sameJSON(a, b any) bool {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case Lone:
		y, ok := b.(Lone)
		return ok && slices.Equal(x, y)
	case int64:
		y, ok := b.(int64)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameJSON(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !sameJSON(v, w) {
				return false
			}
		}
		return true
	}
	return false
}

// shown is a value as a failure names it: its JSON, cut short.
func shown(v any) string {
	text := layout(v, nil)
	if len(text) > 120 {
		text = text[:117] + "..."
	}
	return text
}

// stringsOf is every string a value holds, keys aside.
func stringsOf(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case Lone:
		return []string{string(x)}
	case []any:
		var out []string
		for _, each := range x {
			out = append(out, stringsOf(each)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, k := range sortedKeys(x) {
			out = append(out, stringsOf(x[k])...)
		}
		return out
	}
	return nil
}

// keysOf is every key of every object a value holds.
func keysOf(v any) []string {
	switch x := v.(type) {
	case []any:
		var out []string
		for _, each := range x {
			out = append(out, keysOf(each)...)
		}
		return out
	case map[string]any:
		out := sortedKeys(x)
		for _, k := range sortedKeys(x) {
			out = append(out, keysOf(x[k])...)
		}
		return out
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// holdsLone says whether a value holds a text of a lone surrogate, anywhere.
func holdsLone(v any) bool {
	switch x := v.(type) {
	case Lone:
		return true
	case []any:
		return slices.ContainsFunc(x, holdsLone)
	case map[string]any:
		for _, each := range x {
			if holdsLone(each) {
				return true
			}
		}
	}
	return false
}

// ── JSON ─────────────────────────────────────────────────────────────────────────────────────

// A node is a JSON value as a file states it: an object's keys in their order, and a string as
// its code points, an escaped surrogate standing alone where it stands alone.
type node struct {
	kind  byte // 'o', 'a', 's', 'n', 'b'
	keys  []string
	items []node
	runes []rune
	num   int64
	b     bool
}

type jsonReader struct {
	data []byte
	at   int
}

func (p *jsonReader) fault(format string, args ...any) error {
	return fmt.Errorf("at octet %d, "+format, append([]any{p.at}, args...)...)
}

func (p *jsonReader) space() {
	for p.at < len(p.data) && strings.IndexByte(" \t\r\n", p.data[p.at]) >= 0 {
		p.at++
	}
}

// parseJSON reads strict JSON (RFC 8259): no key twice in an object, no null, no number that is
// no integer of at most 2^53 - 1, nothing after the value but space, and no nesting past what the
// reader reads.
func parseJSON(data []byte) (node, error) {
	p := &jsonReader{data: data}
	p.space()
	n, err := p.value(0)
	if err != nil {
		return node{}, err
	}
	p.space()
	if p.at != len(data) {
		return node{}, p.fault("something follows the value")
	}
	return n, nil
}

func (p *jsonReader) value(depth int) (node, error) {
	if depth > maxDepth {
		return node{}, errors.New("its JSON is nested past what the reader reads")
	}
	if p.at >= len(p.data) {
		return node{}, p.fault("the text ends where a value belongs")
	}
	switch c := p.data[p.at]; {
	case c == '{':
		p.at++
		n := node{kind: 'o'}
		seen := map[string]bool{}
		p.space()
		if p.at < len(p.data) && p.data[p.at] == '}' {
			p.at++
			return n, nil
		}
		for {
			p.space()
			if p.at >= len(p.data) || p.data[p.at] != '"' {
				return node{}, p.fault("no key where one belongs")
			}
			key, err := p.str()
			if err != nil {
				return node{}, err
			}
			name := string(key)
			if seen[name] {
				return node{}, fmt.Errorf("an object holds the key %q twice", name)
			}
			seen[name] = true
			p.space()
			if p.at >= len(p.data) || p.data[p.at] != ':' {
				return node{}, p.fault("no colon after a key")
			}
			p.at++
			p.space()
			v, err := p.value(depth + 1)
			if err != nil {
				return node{}, err
			}
			n.keys = append(n.keys, name)
			n.items = append(n.items, v)
			p.space()
			if p.at < len(p.data) && p.data[p.at] == ',' {
				p.at++
				continue
			}
			if p.at < len(p.data) && p.data[p.at] == '}' {
				p.at++
				return n, nil
			}
			return node{}, p.fault("an object goes on with neither a comma nor its end")
		}
	case c == '[':
		p.at++
		n := node{kind: 'a'}
		p.space()
		if p.at < len(p.data) && p.data[p.at] == ']' {
			p.at++
			return n, nil
		}
		for {
			p.space()
			v, err := p.value(depth + 1)
			if err != nil {
				return node{}, err
			}
			n.items = append(n.items, v)
			p.space()
			if p.at < len(p.data) && p.data[p.at] == ',' {
				p.at++
				continue
			}
			if p.at < len(p.data) && p.data[p.at] == ']' {
				p.at++
				return n, nil
			}
			return node{}, p.fault("an array goes on with neither a comma nor its end")
		}
	case c == '"':
		r, err := p.str()
		return node{kind: 's', runes: r}, err
	case c == 't' && bytes.HasPrefix(p.data[p.at:], []byte("true")):
		p.at += 4
		return node{kind: 'b', b: true}, nil
	case c == 'f' && bytes.HasPrefix(p.data[p.at:], []byte("false")):
		p.at += 5
		return node{kind: 'b'}, nil
	case c == 'n' && bytes.HasPrefix(p.data[p.at:], []byte("null")):
		return node{}, errors.New("a null, which no file of the suite holds")
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	}
	return node{}, p.fault("no JSON value")
}

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][-+]?[0-9]+)?`)

func (p *jsonReader) number() (node, error) {
	m := jsonNumber.FindSubmatch(p.data[p.at:])
	if m == nil {
		return node{}, p.fault("no number")
	}
	p.at += len(m[0])
	if len(m[2]) > 0 || len(m[3]) > 0 {
		return node{}, fmt.Errorf("the number %s is no integer", m[0])
	}
	n, err := strconv.ParseInt(string(m[0]), 10, 64)
	if err != nil || n > largest || n < -largest {
		return node{}, fmt.Errorf("the number %s is past 2^53 - 1", m[0])
	}
	return node{kind: 'n', num: n}, nil
}

// str reads a JSON string to its code points: a surrogate pair's escapes are the one code point
// they encode, and a surrogate escaped alone stands as itself, which the reader then faults.
func (p *jsonReader) str() ([]rune, error) {
	p.at++
	var out []rune
	for {
		if p.at >= len(p.data) {
			return nil, p.fault("a string has no end")
		}
		c := p.data[p.at]
		switch {
		case c == '"':
			p.at++
			return out, nil
		case c < 0x20:
			return nil, p.fault("a control character in a string")
		case c == '\\':
			if p.at+1 >= len(p.data) {
				return nil, p.fault("an escape cut short")
			}
			e := p.data[p.at+1]
			p.at += 2
			switch e {
			case '"', '\\', '/':
				out = append(out, rune(e))
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'u':
				r, err := p.hex4()
				if err != nil {
					return nil, err
				}
				if r >= 0xD800 && r <= 0xDBFF && bytes.HasPrefix(p.data[p.at:], []byte(`\u`)) {
					save := p.at
					p.at += 2
					low, err := p.hex4()
					if err == nil && low >= 0xDC00 && low <= 0xDFFF {
						r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
					} else {
						p.at = save
					}
				}
				out = append(out, r)
			default:
				return nil, p.fault("an escape JSON has not")
			}
		default:
			r, size := utf8.DecodeRune(p.data[p.at:])
			if r == utf8.RuneError && size <= 1 {
				return nil, p.fault("a string holds what is no UTF-8")
			}
			out = append(out, r)
			p.at += size
		}
	}
}

func (p *jsonReader) hex4() (rune, error) {
	if p.at+4 > len(p.data) {
		return 0, p.fault("an escape cut short")
	}
	n, err := strconv.ParseUint(string(p.data[p.at:p.at+4]), 16, 32)
	if err != nil {
		return 0, p.fault("an escape of no four hexadecimal digits")
	}
	p.at += 4
	return rune(n), nil
}

// decode turns a node to a value: an object a map, an array a []any but where it is a text of
// code points (an array of integers one of which is a surrogate), a string a string. A string
// that holds a lone surrogate is a fault: only an array writes one.
func decode(n node, where string) (any, error) {
	switch n.kind {
	case 'o':
		out := make(map[string]any, len(n.keys))
		for i, k := range n.keys {
			v, err := decode(n.items[i], where)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case 'a':
		if lone, ok, err := codePoints(n, where); ok || err != nil {
			return lone, err
		}
		out := make([]any, len(n.items))
		for i, item := range n.items {
			v, err := decode(item, where)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case 's':
		if slices.ContainsFunc(n.runes, isSurrogate) {
			return nil, fmt.Errorf("a string holds a lone surrogate, in %s", where)
		}
		return string(n.runes), nil
	case 'n':
		return n.num, nil
	}
	return n.b, nil
}

// codePoints reads an array of integers one of which is a surrogate as a text: no shape a hub
// gives a value holds such an array but as a text. It answers false of any other array.
func codePoints(n node, where string) (Lone, bool, error) {
	if len(n.items) == 0 {
		return nil, false, nil
	}
	any := false
	for _, item := range n.items {
		if item.kind != 'n' {
			return nil, false, nil
		}
		if item.num >= 0xD800 && item.num <= 0xDFFF {
			any = true
		}
	}
	if !any {
		return nil, false, nil
	}
	out := make(Lone, len(n.items))
	for i, item := range n.items {
		if item.num < 0 || item.num > 0x10FFFF {
			return nil, true, fmt.Errorf("an array of code points holds what is no code point, in %s", where)
		}
		out[i] = rune(item.num)
		if i > 0 && out[i-1] >= 0xD800 && out[i-1] <= 0xDBFF && out[i] >= 0xDC00 && out[i] <= 0xDFFF {
			return nil, true, fmt.Errorf("an array of code points holds a surrogate pair, in %s", where)
		}
	}
	return out, true, nil
}

// textOf reads a text value where the contract puts one: a string, or an array of code points
// that holds a lone surrogate.
func textOf(n node, where string) ([]rune, bool, error) {
	switch n.kind {
	case 's':
		if slices.ContainsFunc(n.runes, isSurrogate) {
			return nil, false, fmt.Errorf("a string holds a lone surrogate, in %s", where)
		}
		return n.runes, false, nil
	case 'a':
		lone, ok, err := codePoints(n, where)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return nil, false, fmt.Errorf("an array of code points holds no lone surrogate, in %s", where)
		}
		return lone, true, nil
	}
	return nil, false, fmt.Errorf("a text is neither a string nor an array, in %s", where)
}

// quote is a string as Python's json.dumps writes it with ensure_ascii, which the contract's
// layout is: every character outside U+0020 to U+007E escaped, a supplementary one as the two
// escapes of its surrogate pair.
func quote(runes []rune) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range runes {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			switch {
			case r >= 0x20 && r <= 0x7E:
				b.WriteRune(r)
			case r > 0xFFFF:
				r -= 0x10000
				fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			default:
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// laidOut is a node as the contract lays it out: ", " and ": ", an object's keys in the order
// given and every other object's in ascending order, a case's refusal in the contract's order.
func laidOut(n node, order []string) string {
	switch n.kind {
	case 'o':
		at := map[string]int{}
		for i, k := range n.keys {
			at[k] = i
		}
		var keys []string
		for _, k := range order {
			if _, ok := at[k]; ok {
				keys = append(keys, k)
			}
		}
		var rest []string
		for _, k := range n.keys {
			if !slices.Contains(keys, k) {
				rest = append(rest, k)
			}
		}
		sort.Strings(rest)
		keys = append(keys, rest...)
		parts := make([]string, len(keys))
		for i, k := range keys {
			var inner []string
			if k == "refused" && order != nil {
				inner = refusalKeys
			}
			parts[i] = quote([]rune(k)) + ": " + laidOut(n.items[at[k]], inner)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case 'a':
		parts := make([]string, len(n.items))
		for i, item := range n.items {
			parts[i] = laidOut(item, nil)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case 's':
		return quote(n.runes)
	case 'n':
		return strconv.FormatInt(n.num, 10)
	}
	return strconv.FormatBool(n.b)
}

// layout is a value as the contract lays it out, as laidOut lays out a node.
func layout(v any, order []string) string {
	return laidOut(nodeOf(v), order)
}

func nodeOf(v any) node {
	switch x := v.(type) {
	case string:
		return node{kind: 's', runes: []rune(x)}
	case Lone:
		items := make([]node, len(x))
		for i, r := range x {
			items[i] = node{kind: 'n', num: int64(r)}
		}
		return node{kind: 'a', items: items}
	case int64:
		return node{kind: 'n', num: x}
	case int:
		return node{kind: 'n', num: int64(x)}
	case bool:
		return node{kind: 'b', b: x}
	case []any:
		items := make([]node, len(x))
		for i, each := range x {
			items[i] = nodeOf(each)
		}
		return node{kind: 'a', items: items}
	case map[string]any:
		n := node{kind: 'o'}
		for _, k := range sortedKeys(x) {
			n.keys = append(n.keys, k)
			n.items = append(n.items, nodeOf(x[k]))
		}
		return n
	}
	return node{kind: 's', runes: []rune(fmt.Sprintf("%v", v))}
}

// fileText is a file of a suite as the contract lays it out.
func fileText(family, about string, cases []node) string {
	var b strings.Builder
	b.WriteString(`{"family": ` + quote([]rune(family)) + `, "about": ` + quote([]rune(about)) + `, "cases": [` + "\n")
	for i, c := range cases {
		b.WriteString(laidOut(c, caseKeys))
		if i < len(cases)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]}\n")
	return b.String()
}

// ── the README ───────────────────────────────────────────────────────────────────────────────

const (
	limitsHeading        = "The limits"
	writerReasonsHeading = "The writer's reasons"
	writerOptionsHeading = "The writer's options"
	digitBoundsHeading   = "The bounds of a run of digits"
	exactBoundsHeading   = "The bounds of a text's exact value"
	unbrokenHeading      = "The constraints no write breaks"
	capabilitiesHeading  = "The capabilities"
	familiesHeading      = "The families"
	noLimit              = "No refusal of this library is a limit."
	noWriterReason       = "No format of this library has a writer's reason."
	noWriterOption       = "No option of this library is a writer's."
	noCase               = "no case:"
)

// The sections outside the contract the reader reads by their headings; the adapter states what it
// asks of each other section (Adapter.Sections).
var readHeadings = []string{
	limitsHeading, writerReasonsHeading, writerOptionsHeading, digitBoundsHeading,
	exactBoundsHeading, unbrokenHeading, capabilitiesHeading, familiesHeading,
}

var (
	figureCell    = regexp.MustCompile(`^([0-9]+(?:,[0-9]{3})*)(?: ([KM]iB))?$`)
	capabilityRow = regexp.MustCompile("^\\| `([^`]+)` \\| ([0-9,]+) \\|")
	familyRow     = regexp.MustCompile("^\\| \\[`([^`]+)`\\]\\(([^)]+)\\) \\| ([0-9,]+) \\|")
	totalRow      = regexp.MustCompile(`^\| Total \| ([0-9,]+) \|`)
	backquoted    = regexp.MustCompile("`([^`]+)`")
	leadingName   = regexp.MustCompile("^`([^`]+)`")
	boundEnd      = regexp.MustCompile(`^(-?)(?:([0-9]+(?:,[0-9]{3})*)|2\^([0-9]+)(?: ([-+]) ([0-9]+(?:,[0-9]{3})*))?|([a-z]+))(?: [a-z][a-z ]*)?$`)
	allFormats    = regexp.MustCompile(`^all ([a-z]+)$`)
)

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight",
	"nine", "ten", "eleven", "twelve"}

// The headers of a table's column of names, by the kind of name: a format first in its table.
var tabledHeaders = map[string]string{"Format": "format", "Reason": "reason", "Option": "option",
	"Constraint": "constraint"}

var formatColumns = []string{"Of", "Format", "Formats", "Reads"}

var tabledKinds = []string{"format", "reason", "option", "constraint"}

// A limitRow is a row of ## The limits: the reason or constraint, the formats it is a limit of,
// and the ends of its Bound, the same where it states one, or nil where it states none.
type limitRow struct {
	refusal   string
	reads     []string
	low, high *big.Int
}

// A lengthRow is a row of the table of each max_length's default and ceiling.
type lengthRow struct {
	formats, needs []string
	def, ceiling   int64
}

// An ofRow is a row of a table of names and the formats each is of.
type ofRow struct {
	name    string
	formats []string
}

// A digitRow is a row of ## The bounds of a run of digits.
type digitRow struct {
	option  string
	formats []string
	reason  string
}

// A tabledRow is a name of a table with a column of formats: nil formats where the row is of
// every format, and a count where it says all N.
type tabledRow struct {
	name    string
	formats []string
	every   bool
	all     int
}

// A readme is what the README states outside the contract that a reader reads.
type readme struct {
	version       int
	limits        []limitRow
	lengths       []lengthRow
	writerReasons []ofRow
	noCase        map[string]string
	writerOptions []ofRow
	digitBounds   []digitRow
	exactBounds   []ofRow
	unbroken      []ofRow
	capabilities  map[string]int64
	families      map[string]int64
	total         int64
	// The names each kind of table states, by its column; of each kind but the format, the rows
	// that name their formats, and the names a table states with no column of formats.
	tabled    map[string]map[string]bool
	ofFormats map[string][]tabledRow
	loose     map[string]map[string]bool
	// Of each section outside the contract, every name it gives in backquotes; and the headings.
	named    map[string]map[string]bool
	sections []string
	// Of each section outside the contract, the kinds of name of the tables read in it.
	tabledIn map[string][]string
	// Of each reason a table of reasons gives an index column, the column's cells.
	reasonIndex map[string][]string
	// The same, of each format a table's heading names (### Of `media-type`), and of "", the tables
	// under a heading that names none: a case of the format is held to its own tables where they
	// give the reason, to those of no format otherwise, and to every table where neither does.
	reasonIndexOf map[string]map[string][]string
	// The rows of a table of the options of a length: the option, the section, and the bound
	// and the default it states, -1 of each it states none of.
	lengthProse []lengthProseRow
}

type lengthProseRow struct {
	option, heading string
	ceiling, def    int64
}

// The columns of a table of the options of a length, and the end of the cell of what it admits.
var (
	lengthProseHead = []string{"Option", "Admits", "Where a case does not set it"}
	admitsUpTo      = regexp.MustCompile(`(\d+) to (\d+)$`)
)

// noIndexCell says whether a cell of the index column of a table of reasons says the reason names
// no position.
func noIndexCell(cell string) bool {
	return strings.HasPrefix(cell, "none") || strings.HasPrefix(cell, "absent") || strings.HasPrefix(cell, "no index") ||
		strings.HasPrefix(cell, "no position")
}

func figureOf(cell string) (int64, bool) {
	m := figureCell.FindStringSubmatch(cell)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil {
		return 0, false
	}
	switch m[2] {
	case "KiB":
		n *= 1024
	case "MiB":
		n *= 1024 * 1024
	}
	return n, true
}

func namesIn(cell string) []string {
	var out []string
	for _, m := range backquoted.FindAllStringSubmatch(cell, -1) {
		out = append(out, m[1])
	}
	return out
}

// leadingNames is the name in backquotes that leads each ", "-separated item of a cell.
func leadingNames(cell string) []string {
	var out []string
	for _, item := range strings.Split(cell, ", ") {
		if m := leadingName.FindStringSubmatch(item); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func cellsOf(line string) []string {
	cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func isRule(line string) bool { return strings.Trim(line, "|-: ") == "" }

// sectionOf is the lines under "## heading", to the next section or the contract; false where
// there is no such section.
func sectionOf(lines []string, heading string) ([]string, bool) {
	start := slices.Index(lines, "## "+heading)
	if start < 0 {
		return nil, false
	}
	start++
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") || lines[i] == beginMarker {
			end = i
			break
		}
	}
	return lines[start:end], true
}

// tableRows is the cells of each row of the table in a section whose first header cell is
// header, but its rules; false where there is no such table.
func tableRows(section []string, header string) ([][]string, bool) {
	var rows [][]string
	found := false
	for _, line := range section {
		if !strings.HasPrefix(line, "|") {
			if found {
				break
			}
			continue
		}
		cells := cellsOf(line)
		if !found {
			if cells[0] == header {
				found = true
				rows = [][]string{}
			}
		} else if !isRule(line) {
			rows = append(rows, cells)
		}
	}
	return rows, found
}

type table struct {
	head []string
	rows [][]string
	// The heading of the ### the table is under within its section, "" where none.
	sub string
}

func tablesOf(section []string) []table {
	var out []table
	var current *table
	sub := ""
	for _, line := range section {
		if strings.HasPrefix(line, "### ") {
			sub = line[4:]
		}
		if !strings.HasPrefix(line, "|") {
			current = nil
			continue
		}
		if current == nil {
			out = append(out, table{head: cellsOf(line), sub: sub})
			current = &out[len(out)-1]
		} else if !isRule(line) {
			current.rows = append(current.rows, cellsOf(line))
		}
	}
	return out
}

type section struct {
	heading string
	lines   []string
}

// sectionsOutside is each section of the README outside the contract, the lines before the first
// heading first, under the heading "".
func sectionsOutside(lines []string) []section {
	out := []section{{}}
	inside := false
	for _, line := range lines {
		if line == beginMarker {
			inside = true
		}
		if inside {
			if line == endMarker {
				inside = false
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			out = append(out, section{heading: line[3:]})
		} else {
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		}
	}
	return out
}

func boundEndOf(text string) (*big.Int, bool) {
	m := boundEnd.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return nil, false
	}
	n := new(big.Int)
	switch {
	case m[2] != "":
		n.SetString(strings.ReplaceAll(m[2], ",", ""), 10)
	case m[3] != "":
		power, _ := strconv.Atoi(m[3])
		n.Lsh(big.NewInt(1), uint(power))
		if m[5] != "" {
			by, _ := new(big.Int).SetString(strings.ReplaceAll(m[5], ",", ""), 10)
			if m[4] == "-" {
				n.Sub(n, by)
			} else {
				n.Add(n, by)
			}
		}
	default:
		at := slices.Index(numberWords, m[6])
		if at < 0 {
			return nil, false
		}
		n.SetInt64(int64(at))
	}
	if m[1] == "-" {
		n.Neg(n)
	}
	return n, true
}

// boundOf reads a limit's Bound cell: one end, or "low to high".
func limitBoundOf(cell string) (*big.Int, *big.Int, bool) {
	parts := strings.Split(cell, " to ")
	if len(parts) > 2 {
		return nil, nil, false
	}
	low, ok := boundEndOf(parts[0])
	high, ok2 := boundEndOf(parts[len(parts)-1])
	if !ok || !ok2 || low.Cmp(high) > 0 {
		return nil, nil, false
	}
	return low, high, true
}

func readsList() string {
	parts := make([]string, len(readerVersions))
	for i, v := range readerVersions {
		parts[i] = strconv.Itoa(v)
	}
	return "this reader reads version " + strings.Join(parts, ", ")
}

// versionOf is the version the README states before the contract, or the fault that refuses the
// suite.
func versionOf(text string) (int, error) {
	lines := strings.Split(text, "\n")
	if at := slices.Index(lines, beginMarker); at >= 0 {
		lines = lines[:at]
	}
	var stated []int
	for _, line := range lines {
		if m := versionLine.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			stated = append(stated, n)
		}
	}
	if len(stated) != 1 {
		return 0, fmt.Errorf("the README states %d versions before the contract, and %s", len(stated), readsList())
	}
	if !slices.Contains(readerVersions, stated[0]) {
		return 0, fmt.Errorf("the suite is of version %d, and %s", stated[0], readsList())
	}
	return stated[0], nil
}

type ofTable struct {
	heading, header, none string
	optional, single      bool
	notEmpty              bool
	cells                 int
	row                   func(cells []string, name string, formats []string)
}

func readOfTable(lines []string, spec ofTable, faults *[]string) []ofRow {
	sec, ok := sectionOf(lines, spec.heading)
	if !ok {
		if !spec.optional {
			*faults = append(*faults, "it has no section "+spec.heading)
		}
		return nil
	}
	rows, found := tableRows(sec, spec.header)
	if spec.none != "" && slices.Contains(sec, spec.none) {
		if found {
			*faults = append(*faults, fmt.Sprintf("its section %s says none, and lists some", spec.heading))
		}
		return nil
	}
	if !found {
		*faults = append(*faults, fmt.Sprintf("its section %s has no table of %s", spec.heading, spec.header))
		return nil
	}
	if spec.notEmpty && len(rows) == 0 {
		*faults = append(*faults, fmt.Sprintf("its section %s has a table of no row", spec.heading))
	}
	cells := max(spec.cells, 2)
	var out []ofRow
	seen := map[string]bool{}
	for _, each := range rows {
		names := namesIn(each[0])
		if len(each) < cells || len(names) != 1 {
			*faults = append(*faults, fmt.Sprintf("a row of %s, %s, names no one name or lacks a cell", spec.heading, each[0]))
			continue
		}
		name := names[0]
		formats := leadingNames(each[1])
		if spec.single {
			if seen[name] {
				*faults = append(*faults, fmt.Sprintf("its %s has two rows under %s", name, spec.heading))
			}
			seen[name] = true
			counted := map[string]int{}
			for _, f := range formats {
				counted[f]++
			}
			for _, f := range sortedKeys(counted) {
				if counted[f] > 1 {
					*faults = append(*faults, fmt.Sprintf("its %s is named twice in the row of %s under %s", f, name, spec.heading))
				}
			}
		}
		if len(formats) == 0 {
			*faults = append(*faults, fmt.Sprintf("its %s under %s is of no format", name, spec.heading))
		}
		if spec.row != nil {
			spec.row(each, name, formats)
		}
		out = append(out, ofRow{name, formats})
	}
	return out
}

func readLengths(sec []string, faults *[]string) []lengthRow {
	var out []lengthRow
	listed := map[string]bool{}
	rows, _ := tableRows(sec, "`max_length` of")
	for _, each := range rows {
		formats := leadingNames(each[0])
		if len(each) != 3 || len(formats) == 0 {
			*faults = append(*faults, fmt.Sprintf("a row of the ceilings of max_length, %s, names no format", each[0]))
			continue
		}
		def, ok := figureOf(each[1])
		ceiling, ok2 := figureOf(each[2])
		if !ok || !ok2 {
			*faults = append(*faults, fmt.Sprintf("the row of the ceilings of max_length of %v has no figures", formats))
			continue
		}
		for _, name := range formats {
			if listed[name] {
				*faults = append(*faults, fmt.Sprintf("its format %s has two rows of the ceilings of max_length", name))
			}
			listed[name] = true
		}
		if ceiling != 8*def {
			*faults = append(*faults, fmt.Sprintf("the ceiling of max_length of %s is %s, not eight times its default %s",
				strings.Join(formats, ", "), each[2], each[1]))
		}
		var needs []string
		for _, item := range strings.Split(each[0], ", ") {
			if strings.HasPrefix(item, "with ") {
				needs = append(needs, namesIn(item)...)
			}
		}
		out = append(out, lengthRow{formats, needs, def, ceiling})
	}
	return out
}

// readTabled reads every table outside the contract by the headers of its columns: the names each
// kind of table states, and of each kind but the format the formats each row gives a name to.
func readTabled(lines []string, r *readme) {
	r.tabled = map[string]map[string]bool{}
	r.ofFormats = map[string][]tabledRow{}
	r.loose = map[string]map[string]bool{}
	r.named = map[string]map[string]bool{}
	r.tabledIn = map[string][]string{}
	r.reasonIndex = map[string][]string{}
	r.reasonIndexOf = map[string]map[string][]string{}
	for _, sec := range sectionsOutside(lines) {
		named := r.named[sec.heading]
		if named == nil {
			named = map[string]bool{}
			r.named[sec.heading] = named
		}
		for _, line := range sec.lines {
			if !strings.HasPrefix(line, "```") {
				for _, n := range namesIn(line) {
					named[n] = true
				}
			}
		}
		for _, t := range tablesOf(sec.lines) {
			cellOf := func(each []string, at int) string {
				if at >= 0 && at < len(each) {
					return each[at]
				}
				return ""
			}
			indexAt := slices.IndexFunc(t.head, func(h string) bool { return strings.Trim(h, "`") == "index" })
			if reasonAt := slices.Index(t.head, "Reason"); indexAt >= 0 && reasonAt >= 0 && sec.heading != writerReasonsHeading {
				for _, each := range t.rows {
					for _, n := range leadingNames(cellOf(each, reasonAt)) {
						r.reasonIndex[n] = append(r.reasonIndex[n], cellOf(each, indexAt))
						// A table under a heading that names formats is of those formats alone,
						// and one under a heading that names none, "", of every format.
						of := formatsNamedIn(t.sub)
						if len(of) == 0 {
							of = []string{""}
						}
						for _, f := range of {
							if r.reasonIndexOf[f] == nil {
								r.reasonIndexOf[f] = map[string][]string{}
							}
							r.reasonIndexOf[f][n] = append(r.reasonIndexOf[f][n], cellOf(each, indexAt))
						}
					}
				}
			}
			if slices.Equal(t.head, lengthProseHead) {
				for _, each := range t.rows {
					for _, n := range leadingNames(cellOf(each, 0)) {
						row := lengthProseRow{option: n, heading: sec.heading, ceiling: -1, def: -1}
						if m := admitsUpTo.FindStringSubmatch(cellOf(each, 1)); m != nil {
							row.ceiling, _ = strconv.ParseInt(m[2], 10, 64)
						}
						if d, err := strconv.ParseInt(cellOf(each, 2), 10, 64); err == nil {
							row.def = d
						}
						r.lengthProse = append(r.lengthProse, row)
					}
				}
			}
			for column, header := range t.head {
				kind, ok := tabledHeaders[header]
				if !ok || (kind == "format" && column != 0) {
					continue
				}
				if kind == "reason" && sec.heading == writerReasonsHeading {
					continue
				}
				if !slices.Contains(r.tabledIn[sec.heading], kind) {
					r.tabledIn[sec.heading] = append(r.tabledIn[sec.heading], kind)
				}
				into := r.tabled[kind]
				if into == nil {
					into = map[string]bool{}
					r.tabled[kind] = into
				}
				cell := func(each []string, at int) string {
					if at < len(each) {
						return each[at]
					}
					return ""
				}
				for _, each := range t.rows {
					for _, n := range leadingNames(cell(each, column)) {
						into[n] = true
					}
				}
				if kind == "format" {
					continue
				}
				of := -1
				for at, h := range t.head {
					if at != column && slices.Contains(formatColumns, h) {
						of = at
						break
					}
				}
				if of < 0 {
					loose := r.loose[kind]
					if loose == nil {
						loose = map[string]bool{}
						r.loose[kind] = loose
					}
					for _, each := range t.rows {
						for _, n := range leadingNames(cell(each, column)) {
							loose[n] = true
						}
					}
					continue
				}
				if r.ofFormats[kind] == nil {
					r.ofFormats[kind] = []tabledRow{}
				}
				last := tabledRow{all: -1}
				for _, each := range t.rows {
					c := cell(each, of)
					var read tabledRow
					switch m := allFormats.FindStringSubmatch(c); {
					case c == "":
						read = last
					case strings.HasPrefix(c, "every format"):
						read = tabledRow{every: true, all: -1}
					case m != nil && slices.Contains(numberWords, m[1]):
						read = tabledRow{every: true, all: slices.Index(numberWords, m[1])}
					default:
						read = tabledRow{formats: leadingNames(c), all: -1}
					}
					last = read
					for _, n := range leadingNames(cell(each, column)) {
						row := read
						row.name = n
						r.ofFormats[kind] = append(r.ofFormats[kind], row)
					}
				}
			}
		}
	}
}

// readReadme reads the README: its version first, and nothing more where that is no version this
// reader reads; then each section outside the contract a reader reads. Each fault is the suite's.
func readReadme(text string) (*readme, []string) {
	version, err := versionOf(text)
	if err != nil {
		return nil, []string{err.Error()}
	}
	var faults []string
	if strings.Contains(text, "\r") {
		faults = append(faults, "it holds a carriage return, where a line ends with a line feed alone")
	}
	lines := strings.Split(text, "\n")
	count := func(s string) int {
		n := 0
		for _, line := range lines {
			if line == s {
				n++
			}
		}
		return n
	}
	if count(beginMarker) != 1 || count(endMarker) != 1 || slices.Index(lines, beginMarker) > slices.Index(lines, endMarker) {
		faults = append(faults, "it does not hold the contract once, between its two markers")
	}
	headings := map[string]int{}
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			headings[line[3:]]++
		}
	}
	for _, h := range sortedKeys(headings) {
		if headings[h] > 1 {
			faults = append(faults, fmt.Sprintf("its heading %s is given %d times", h, headings[h]))
		}
	}
	r := &readme{version: version, noCase: map[string]string{}, capabilities: map[string]int64{},
		families: map[string]int64{}, total: -1}
	if sec, ok := sectionOf(lines, limitsHeading); !ok {
		faults = append(faults, "it has no section "+limitsHeading)
	} else {
		var head []string
		for _, t := range tablesOf(sec) {
			if len(t.head) > 0 && t.head[0] == "Refusal" {
				head = t.head
				break
			}
		}
		at := slices.Index(head, "Bound")
		readOfTable(lines, ofTable{heading: limitsHeading, header: "Refusal", none: noLimit,
			row: func(each []string, name string, formats []string) {
				row := limitRow{refusal: name, reads: formats}
				if at >= 0 && at < len(each) {
					low, high, ok := limitBoundOf(each[at])
					if !ok {
						faults = append(faults, fmt.Sprintf("its limit %s has the bound %s, no figure this reader reads", name, each[at]))
					} else {
						row.low, row.high = low, high
					}
				}
				r.limits = append(r.limits, row)
			}}, &faults)
		r.lengths = readLengths(sec, &faults)
	}
	readOfTable(lines, ofTable{heading: digitBoundsHeading, header: "Option", optional: true, cells: 3,
		row: func(each []string, option string, formats []string) {
			reasons := namesIn(each[2])
			if len(reasons) == 1 {
				r.digitBounds = append(r.digitBounds, digitRow{option, formats, reasons[0]})
			} else {
				faults = append(faults, fmt.Sprintf("its bound of a run of digits %s names no one reason", option))
			}
		}}, &faults)
	r.writerReasons = readOfTable(lines, ofTable{heading: writerReasonsHeading, header: "Reason", none: noWriterReason,
		row: func(each []string, reason string, formats []string) {
			last := ""
			if len(each) > 2 {
				last = each[len(each)-1]
			}
			why := ""
			if strings.HasPrefix(last, noCase) {
				why = strings.TrimSpace(last[len(noCase):])
			}
			if why != "" {
				r.noCase[reason] = why
			} else if strings.HasPrefix(last, "no case") {
				faults = append(faults, fmt.Sprintf("the row of the writer's reason %s says no case, and not why", reason))
			}
		}}, &faults)
	r.writerOptions = readOfTable(lines, ofTable{heading: writerOptionsHeading, header: "Option", none: noWriterOption}, &faults)
	r.exactBounds = readOfTable(lines, ofTable{heading: exactBoundsHeading, header: "Option", optional: true,
		single: true, notEmpty: true}, &faults)
	r.unbroken = readOfTable(lines, ofTable{heading: unbrokenHeading, header: "Constraint", optional: true,
		single: true, notEmpty: true, cells: 3, row: func(each []string, name string, _ []string) {
			if each[len(each)-1] == "" {
				faults = append(faults, fmt.Sprintf("its row of %s under %s says not why", name, unbrokenHeading))
			}
		}}, &faults)
	heading := ""
	var familySum int64
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			heading = line[3:]
		}
		if heading == capabilitiesHeading {
			if m := capabilityRow.FindStringSubmatch(line); m != nil {
				if _, ok := r.capabilities[m[1]]; ok {
					faults = append(faults, fmt.Sprintf("its capability %s has two rows", m[1]))
				}
				n, _ := strconv.ParseInt(strings.ReplaceAll(m[2], ",", ""), 10, 64)
				r.capabilities[m[1]] = n
			}
		}
		if heading == familiesHeading {
			if m := familyRow.FindStringSubmatch(line); m != nil {
				if m[2] != m[1]+".json" {
					faults = append(faults, fmt.Sprintf("its family %s links to %s", m[1], m[2]))
				}
				n, _ := strconv.ParseInt(strings.ReplaceAll(m[3], ",", ""), 10, 64)
				r.families[m[1]] = n
				familySum += n
			} else if m := totalRow.FindStringSubmatch(line); m != nil {
				r.total, _ = strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
			}
		}
	}
	if headings[capabilitiesHeading] == 0 {
		faults = append(faults, "it has no section "+capabilitiesHeading)
	}
	for _, a := range answerCapabilities {
		if _, ok := r.capabilities[a]; !ok {
			faults = append(faults, "its capabilities have no row of "+a)
		}
	}
	if headings[familiesHeading] == 0 || len(r.families) == 0 {
		faults = append(faults, "it has no table of "+familiesHeading)
	} else if r.total != familySum {
		faults = append(faults, fmt.Sprintf("its families' total is %d, and its rows sum to %d", r.total, familySum))
	}
	readTabled(lines, r)
	for _, sec := range sectionsOutside(lines) {
		if sec.heading != "" {
			r.sections = append(r.sections, sec.heading)
		}
	}
	if len(faults) > 0 {
		return nil, faults
	}
	return r, nil
}

func (r *readme) lengthRow(format string) *lengthRow {
	for i := range r.lengths {
		if slices.Contains(r.lengths[i].formats, format) {
			return &r.lengths[i]
		}
	}
	return nil
}

func setsEach(options map[string]any, needs []string) bool {
	for _, n := range needs {
		v, ok := options[n]
		if !ok || v == false {
			return false
		}
	}
	return true
}

// lengthBound is the figure a length holds a text of the format to: the option as the case sets
// it, or the README's default of max_length of the format's row, where the case sets each option
// it names after "with"; false where it holds none.
func (r *readme) lengthBound(format string, options map[string]any, length string) (int64, bool) {
	if v, ok := options[length]; ok {
		n, ok := v.(int64)
		return n, ok
	}
	row := r.lengthRow(format)
	if length != "max_length" || row == nil || !setsEach(options, row.needs) {
		return 0, false
	}
	return row.def, true
}

// lengthCeiling is the ceiling of max_length of the format under the options, by its row.
func (r *readme) lengthCeiling(format string, options map[string]any) (int64, bool) {
	row := r.lengthRow(format)
	if row == nil || !setsEach(options, row.needs) {
		return 0, false
	}
	return row.ceiling, true
}

// breaks says whether a count breaks a length's bound.
func breaks(length string, bound, count int64) bool {
	switch length {
	case "min_length":
		return count < bound
	case "max_length":
		return count > bound
	}
	return count != bound
}

// ── a suite ──────────────────────────────────────────────────────────────────────────────────

// A Case is a case of the suite, every key as the contract reads it: Input and Written the text's
// code points, a lone surrogate among them; Octets the octets; Value, Accepted and each option the
// JSON as read. A key the case does not hold is false in its Has field, and Options is nil.
type Case struct {
	ID, Format          string
	Options             map[string]any
	HasInput, InputLone bool
	Input               []rune
	HasOctets           bool
	Octets              []byte
	HasValue            bool
	Value               any
	Refused             map[string]any
	HasAccepted         bool
	Accepted            any
	HasWritten          bool
	Written             []rune
	File                string
}

// Text is the case's input as a Go string: its UTF-8, which no input of a lone surrogate has.
func (c *Case) Text() string { return string(c.Input) }

// OptionsRefused says whether the case refuses its options.
func (c *Case) OptionsRefused() bool { return c.Refused != nil && c.Refused["options"] == true }

func (c *Case) hasSubject() bool { return c.HasInput || c.HasOctets || c.HasValue }

// A family is a file of the suite: its well-formed cases, and its faults.
type family struct {
	name   string
	cases  []*Case
	faults []string
}

// readFamily reads one file and holds it to the contract.
func (h *Hub) readFamily(path string) *family {
	f := &family{name: filepath.Base(path)}
	data, err := os.ReadFile(path)
	if err != nil {
		f.faults = append(f.faults, err.Error())
		return f
	}
	for _, c := range data {
		if c != '\n' && (c < 0x20 || c > 0x7E) {
			f.faults = append(f.faults, "a byte is neither printable ASCII nor a line feed")
			return f
		}
	}
	doc, err := parseJSON(data)
	if err != nil {
		f.faults = append(f.faults, err.Error())
		return f
	}
	name := strings.TrimSuffix(f.name, ".json")
	if doc.kind != 'o' || !slices.Equal(doc.keys, fileKeys) {
		f.faults = append(f.faults, "the keys of the file")
		return f
	}
	if doc.items[0].kind != 's' || string(doc.items[0].runes) != name {
		f.faults = append(f.faults, fmt.Sprintf("the family is %s, not %s", laidOut(doc.items[0], nil), name))
		return f
	}
	about := doc.items[1]
	if about.kind != 's' || !strings.HasSuffix(string(about.runes), ".") {
		f.faults = append(f.faults, "about is no sentence")
		return f
	}
	if doc.items[2].kind != 'a' {
		f.faults = append(f.faults, "cases is no array")
		return f
	}
	laid := fileText(name, string(about.runes), doc.items[2].items)
	if laid != string(data) {
		at := 0
		for at < len(laid) && at < len(data) && laid[at] == data[at] {
			at++
		}
		f.faults = append(f.faults, fmt.Sprintf("its layout departs from the contract's at line %d",
			bytes.Count(data[:at], []byte("\n"))+1))
	}
	for position, raw := range doc.items[2].items {
		c, err := h.readCase(raw, name, f.name)
		if err != nil {
			label := strconv.Itoa(position)
			if raw.kind == 'o' {
				if at := slices.Index(raw.keys, "id"); at >= 0 && raw.items[at].kind == 's' {
					label = string(raw.items[at].runes)
				}
			}
			f.faults = append(f.faults, fmt.Sprintf("case %s: %v", label, err))
			continue
		}
		f.cases = append(f.cases, c)
	}
	return f
}

func member(n node, key string) (node, bool) {
	at := slices.Index(n.keys, key)
	if at < 0 {
		return node{}, false
	}
	return n.items[at], true
}

// readCase reads one case and holds it to the contract and to its format's listing.
func (h *Hub) readCase(raw node, familyName, file string) (*Case, error) {
	if raw.kind != 'o' {
		return nil, errors.New("it is no object")
	}
	var unknown []string
	for _, k := range raw.keys {
		if !slices.Contains(caseKeys, k) {
			unknown = append(unknown, k)
		}
	}
	if unknown != nil {
		return nil, fmt.Errorf("it holds keys the contract does not name, %q", unknown)
	}
	idNode, _ := member(raw, "id")
	id := string(idNode.runes)
	if idNode.kind != 's' || !strings.HasPrefix(id, familyName+".") || !caseName.MatchString(strings.TrimPrefix(id, familyName+".")) {
		return nil, fmt.Errorf("the id %s is not of its family", laidOut(idNode, nil))
	}
	c := &Case{ID: id, File: file}
	formatNode, ok := member(raw, "format")
	if !ok || formatNode.kind != 's' {
		return nil, errors.New("it has no format")
	}
	c.Format = string(formatNode.runes)
	fmtv := h.formats[c.Format]
	if fmtv == nil {
		return nil, fmt.Errorf("the format %q is none the README lists", c.Format)
	}
	listing := fmtv.listing
	if n, ok := member(raw, "options"); ok {
		if n.kind != 'o' {
			return nil, errors.New("options is no object")
		}
		v, err := decode(n, "options")
		if err != nil {
			return nil, err
		}
		c.Options = v.(map[string]any)
		for _, option := range n.keys {
			shape, ok := listing.Options[option]
			if !ok {
				return nil, fmt.Errorf("the format takes no option %q", option)
			}
			if shape == nil || !shape(c.Options[option]) {
				return nil, fmt.Errorf("the option %s is %s", option, shown(c.Options[option]))
			}
		}
	}
	var subjects, answers []string
	for _, k := range []string{"input", "octets", "value"} {
		if slices.Contains(raw.keys, k) {
			subjects = append(subjects, k)
		}
	}
	for _, k := range []string{"refused", "accepted", "written"} {
		if slices.Contains(raw.keys, k) {
			answers = append(answers, k)
		}
	}
	if len(subjects) > 1 {
		return nil, fmt.Errorf("it holds %q", subjects)
	}
	subject := ""
	if len(subjects) == 1 {
		subject = subjects[0]
	}
	switch subject {
	case "":
		if !slices.Equal(answers, []string{"refused"}) {
			return nil, errors.New("it asks nothing, and does not refuse its options")
		}
	case "value":
		if !listing.WritesValue {
			return nil, errors.New("its format writes no value")
		}
		if !slices.Equal(answers, []string{"refused"}) && !slices.Equal(answers, []string{"written"}) {
			return nil, fmt.Errorf("a value holds %q", answers)
		}
		n, _ := member(raw, "value")
		v, err := decode(n, "value")
		if err != nil {
			return nil, err
		}
		if listing.Value == nil || !listing.Value(v) {
			return nil, fmt.Errorf("the value is %s", shown(v))
		}
		c.HasValue, c.Value = true, v
	default:
		if subject == "octets" && listing.NoText {
			return nil, errors.New("its format reads no text")
		}
		accepted := []string{"accepted"}
		if listing.Writes && !listing.WritesByText && !listing.AnswersWhether {
			accepted = []string{"accepted", "written"}
		}
		if !slices.Equal(answers, []string{"refused"}) && !slices.Equal(answers, accepted) {
			return nil, fmt.Errorf("a text holds %q", answers)
		}
	}
	if subject == "input" {
		n, _ := member(raw, "input")
		text, lone, err := textOf(n, "input")
		if err != nil {
			return nil, err
		}
		if listing.NoText && len(text) > 0 {
			return nil, errors.New("a format that reads no text holds a text that is not empty")
		}
		c.HasInput, c.Input, c.InputLone = true, text, lone
	}
	if subject == "octets" {
		n, _ := member(raw, "octets")
		hexText := string(n.runes)
		if n.kind != 's' || !base16.MatchString(hexText) {
			return nil, errors.New("octets is no lower-case base16")
		}
		octets := make([]byte, len(hexText)/2)
		for i := range octets {
			v, _ := strconv.ParseUint(hexText[2*i:2*i+2], 16, 8)
			octets[i] = byte(v)
		}
		if utf8.Valid(octets) {
			return nil, errors.New("its octets are UTF-8, which a case states as its input")
		}
		c.HasOctets, c.Octets = true, octets
	}
	if n, ok := member(raw, "refused"); ok {
		refused, err := h.readRefusal(fmtv, n, c, subject)
		if err != nil {
			return nil, err
		}
		c.Refused = refused
	}
	if n, ok := member(raw, "accepted"); ok {
		v, err := decode(n, "accepted")
		if err != nil {
			return nil, err
		}
		if listing.AnswersWhether {
			if _, ok := v.(bool); !ok {
				return nil, errors.New("accepted is no boolean of a format that answers whether")
			}
		} else if listing.Value == nil || !listing.Value(v) {
			return nil, fmt.Errorf("accepted is %s", shown(v))
		}
		c.HasAccepted, c.Accepted = true, v
	}
	if listing.AnswersWhether && c.Refused != nil && c.Refused["options"] != true {
		return nil, errors.New("a format that answers whether refuses only options")
	}
	if n, ok := member(raw, "written"); ok {
		text, _, err := textOf(n, "written")
		if err != nil {
			return nil, err
		}
		c.HasWritten, c.Written = true, text
	}
	if set, ok := c.Options["max_length"].(int64); ok && c.hasSubject() && h.readme != nil {
		if ceiling, ok := h.readme.lengthCeiling(c.Format, c.Options); ok && set > ceiling {
			return nil, fmt.Errorf("a max_length of %d, past its ceiling of %d, beside a subject", set, ceiling)
		}
	}
	return c, nil
}

func (h *Hub) readRefusal(f *format, n node, c *Case, subject string) (map[string]any, error) {
	if n.kind != 'o' {
		return nil, errors.New("refused is no object")
	}
	for _, k := range n.keys {
		if !slices.Contains(refusalKeys, k) {
			return nil, fmt.Errorf("refused holds keys the contract does not name, %q", n.keys)
		}
	}
	v, err := decode(n, "refused")
	if err != nil {
		return nil, err
	}
	value := v.(map[string]any)
	keys := n.keys
	listing := f.listing
	if _, ok := value["options"]; ok {
		if !slices.Equal(keys, []string{"options"}) {
			return nil, fmt.Errorf("a refusal of options holds %q", keys)
		}
		if value["options"] != true {
			return nil, errors.New("options is not true")
		}
		if subject != "" {
			return nil, errors.New("it refuses its options, and asks something")
		}
		return value, nil
	}
	if subject == "" {
		return nil, errors.New("it asks nothing, and does not refuse its options")
	}
	if raw, ok := value["constraint"]; ok {
		constraint, ok := raw.(string)
		if !ok {
			return nil, errors.New("the constraint is no string")
		}
		if !slices.Contains(listing.Constraints, constraint) && !slices.Contains(f.limits, constraint) {
			return nil, fmt.Errorf("the format has no constraint %q", constraint)
		}
		_, set := c.Options[constraint]
		_, option := listing.Options[constraint]
		_, byRule := listing.InForce[constraint]
		inForce := set || slices.Contains(listing.Defaults, constraint) || byRule || !option
		if !inForce && constraint == "max_length" && h.readme != nil {
			_, inForce = h.readme.lengthBound(f.name, c.Options, constraint)
		}
		if !inForce {
			return nil, fmt.Errorf("%s is not in force: the case sets it not, and it has no default", constraint)
		}
		if !slices.Contains(lengthNames, constraint) {
			if !slices.Equal(keys, []string{"constraint"}) {
				return nil, fmt.Errorf("a refusal for %s holds %q", constraint, keys)
			}
			return value, nil
		}
		// A read's refusal of a length of two units that the text is within holds no count.
		if slices.Contains(listing.TwoUnitLengths, constraint) && subject != "value" && h.readme != nil {
			if bound, ok := h.readme.lengthBound(f.name, c.Options, constraint); ok {
				n := int64(len(c.Input))
				if c.HasOctets {
					n = codePointsOfOctets(c.Octets)
				}
				if !breaks(constraint, bound, n) {
					if !slices.Equal(keys, []string{"constraint"}) {
						return nil, errors.New("a read's refusal of a length of two units the text is within holds a count")
					}
					return value, nil
				}
			}
		}
		if !slices.Equal(keys, []string{"constraint", "count"}) {
			return nil, fmt.Errorf("a refusal for %s holds %q", constraint, keys)
		}
		if n, ok := value["count"].(int64); !ok || n < 0 {
			return nil, fmt.Errorf("the count is %s", shown(value["count"]))
		}
		return value, nil
	}
	if !slices.Equal(keys, []string{"reason"}) && !slices.Equal(keys, []string{"reason", "index"}) {
		return nil, fmt.Errorf("refused holds %q", keys)
	}
	reason, ok := value["reason"].(string)
	if !ok {
		return nil, errors.New("the reason is no string")
	}
	_, ofRead := listing.Reasons[reason]
	if subject == "value" {
		if !ofRead && !slices.Contains(f.writerReasons, reason) {
			return nil, fmt.Errorf("the format has no reason %q", reason)
		}
		if _, ok := value["index"]; ok {
			return nil, errors.New("a value's refusal holds an index")
		}
		return value, nil
	}
	if !ofRead && slices.Contains(f.writerReasons, reason) {
		return nil, fmt.Errorf("the writer's reason %s is no reason of a read, beside %s", reason, subject)
	}
	if !ofRead {
		return nil, fmt.Errorf("the format has no reason %q", reason)
	}
	index, has := value["index"]
	at, isInt := index.(int64)
	if has && (!isInt || at < 0) {
		return nil, fmt.Errorf("the index is %s", shown(index))
	}
	if has != listing.Reasons[reason] {
		return nil, errors.New("its index is missing, or its reason names no position")
	}
	size := int64(len(c.Input))
	if c.HasOctets {
		size = int64(len(c.Octets))
	}
	if has && at > size {
		return nil, errors.New("its index is past the end of its text")
	}
	return value, nil
}

// knownCapability says whether a capability is one the reader marks or the adapter declares or
// marks: of the contract, a writer's reason of a format, by the README or the adapter's listing,
// or the adapter's own.
func (h *Hub) knownCapability(name string) bool {
	if slices.Contains([]string{capOctets, capLone, capWriteOptions, capWriteReasons, capCount}, name) {
		return true
	}
	if _, ok := h.adapter.Own[name]; ok {
		return true
	}
	if _, ok := h.adapter.Declared[name]; ok {
		return true
	}
	// A writer's reason is known by the README's table and by the adapter's listing, so that a row
	// dropped from the table is one fault and leaves the capability known.
	for _, f := range h.formats {
		if slices.Contains(f.writerReasons, name) || slices.Contains(f.listing.WriterReasons, name) {
			return true
		}
	}
	return false
}

// codePointsOfOctets counts octets as the contract counts a length of them: each well-formed
// character one, and each maximal subpart of an ill-formed sequence one (Unicode section 3.9),
// where Go's decoder counts each octet of such a subpart alone.
func codePointsOfOctets(octets []byte) int64 {
	n := int64(0)
	for at := 0; at < len(octets); n++ {
		if r, size := utf8.DecodeRune(octets[at:]); r != utf8.RuneError || size > 1 {
			at += size
		} else {
			at += maximalSubpart(octets[at:])
		}
	}
	return n
}

// maximalSubpart is the length of the maximal subpart at the start of octets that are no
// well-formed character: the longest start of a well-formed sequence, or its first octet alone.
func maximalSubpart(octets []byte) int {
	need, low, high := 0, byte(0x80), byte(0xBF)
	switch lead := octets[0]; {
	case lead >= 0xC2 && lead <= 0xDF:
		need = 1
	case lead == 0xE0:
		need, low = 2, 0xA0
	case lead == 0xED:
		need, high = 2, 0x9F
	case lead >= 0xE1 && lead <= 0xEF:
		need = 2
	case lead == 0xF0:
		need, low = 3, 0x90
	case lead == 0xF4:
		need, high = 3, 0x8F
	case lead >= 0xF1 && lead <= 0xF3:
		need = 3
	default:
		return 1
	}
	at := 1
	for ; at <= need && at < len(octets) && octets[at] >= low && octets[at] <= high; at++ {
		low, high = 0x80, 0xBF
	}
	return at
}

// readSuite reads each file of the suite and holds it to the contract; a fault of no one file is
// the hub's.
func (h *Hub) readSuite(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		h.faults = append(h.faults, fmt.Sprintf("there is no suite at %s", dir))
		return
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			h.faults = append(h.faults, entry.Name()+" is no regular file")
			continue
		}
		h.families = append(h.families, h.readFamily(filepath.Join(dir, entry.Name())))
	}
	if len(h.families) == 0 {
		h.faults = append(h.faults, "the suite has no file")
		return
	}
	anyCase, anyFault := false, false
	ids := map[string]int{}
	for _, f := range h.families {
		anyCase = anyCase || len(f.cases) > 0
		anyFault = anyFault || len(f.faults) > 0
		for _, c := range f.cases {
			ids[c.ID]++
		}
	}
	if !anyCase && !anyFault {
		h.faults = append(h.faults, "the suite's files hold no case")
	}
	for _, id := range sortedKeys(ids) {
		if ids[id] > 1 {
			h.faults = append(h.faults, fmt.Sprintf("the id %s appears %d times", id, ids[id]))
		}
	}
}

// ── the capabilities ─────────────────────────────────────────────────────────────────────────

// marks is the capabilities a case marks: by its content, as the contract says, and by the
// adapter's statement of each of the hub's own.
func (h *Hub) marks(c *Case) map[string]bool {
	f := h.formats[c.Format]
	out := map[string]bool{}
	if c.HasOctets {
		out[capOctets] = true
	}
	writtenLone := c.HasWritten && slices.ContainsFunc(c.Written, isSurrogate)
	if c.InputLone || writtenLone || holdsLone(c.Value) || holdsLone(c.Accepted) || holdsLone(anyOf(c.Options)) {
		out[capLone] = true
	}
	if c.HasValue {
		if reason, ok := c.Refused["reason"].(string); ok && slices.Contains(f.writerReasons, reason) {
			out[reason] = true
		}
		for k := range c.Options {
			if !slices.Contains(f.writerOptions, k) {
				out[capWriteOptions] = true
			}
		}
		if c.Refused != nil {
			out[capWriteReasons] = true
		}
	}
	if _, ok := c.Refused["count"]; ok {
		out[capCount] = true
	}
	for name, marked := range h.adapter.Own {
		if marked(c) {
			out[name] = true
		}
	}
	return out
}

func anyOf(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// suiteFaults is the faults of the suite as a whole: the README's families and capabilities
// against what the files hold, the names a listing gives that no case states, the declarations,
// and the surroundings of a range.
func (h *Hub) suiteFaults() []string {
	var faults []string
	r := h.readme
	if r == nil {
		return faults
	}
	whole := true
	have := map[string]bool{}
	for _, f := range h.families {
		have[strings.TrimSuffix(f.name, ".json")] = true
		if len(f.faults) > 0 {
			whole = false
		}
	}
	for _, f := range h.families {
		name := strings.TrimSuffix(f.name, ".json")
		stated, ok := r.families[name]
		switch {
		case !ok:
			faults = append(faults, fmt.Sprintf("the file %s is no family of the README's table", f.name))
		case len(f.faults) == 0 && int64(len(f.cases)) != stated:
			faults = append(faults, fmt.Sprintf("the family %s holds %d cases, and the README %d", name, len(f.cases), stated))
		}
	}
	for _, name := range sortedKeys(r.families) {
		if !have[name] {
			faults = append(faults, fmt.Sprintf("the README's family %s has no file", name))
		}
	}
	marked := map[string]int64{}
	for _, c := range h.cases() {
		for m := range h.marks(c) {
			marked[m]++
		}
	}
	if whole {
		names := map[string]bool{}
		for k := range marked {
			names[k] = true
		}
		for k := range r.capabilities {
			names[k] = true
		}
		for _, name := range sortedKeys(names) {
			stated, ok := r.capabilities[name]
			if marked[name] != stated {
				row := "no row"
				if ok {
					row = strconv.FormatInt(stated, 10)
				}
				faults = append(faults, fmt.Sprintf("the capability %s marks %d cases, and the README's table %s", name, marked[name], row))
			}
		}
		for _, name := range sortedKeys(r.capabilities) {
			if marked[name] == 0 && !h.knownCapability(name) {
				faults = append(faults, fmt.Sprintf("the README's capability %s marks no case, and is no capability the reader or the adapter knows", name))
			}
		}
	}
	// A reason a table says names no position is stated by no read's case with an index, and one
	// every table of which names a position by none without one.
	for _, c := range h.cases() {
		reason, ok := c.Refused["reason"].(string)
		of := r.reasonIndex[reason]
		if own, ok := r.reasonIndexOf[c.Format][reason]; ok {
			of = own
		} else if every, ok := r.reasonIndexOf[""][reason]; ok {
			of = every
		}
		cells := slices.DeleteFunc(slices.Clone(of), func(s string) bool { return s == "" })
		if !ok || len(cells) == 0 || c.HasValue {
			continue
		}
		_, indexed := c.Refused["index"]
		switch {
		case slices.ContainsFunc(cells, noIndexCell) && indexed:
			faults = append(faults, fmt.Sprintf("%s: the README's table gives the reason %s no index, and the case states one", c.ID, reason))
		case !slices.ContainsFunc(cells, func(s string) bool {
			return strings.Contains(s, "none") || strings.Contains(s, "absent") || noIndexCell(s)
		}) && !indexed:
			faults = append(faults, fmt.Sprintf("%s: the README's table gives the reason %s an index, %s, and the case states none", c.ID, reason, cells[0]))
		}
	}
	for _, name := range sortedKeys(h.adapter.Declared) {
		if !slices.Contains(answerCapabilities, name) && marked[name] == 0 {
			faults = append(faults, fmt.Sprintf("the port declares %s, which marks no case of the suite", name))
		}
	}
	// Each reason, constraint and limit a listing gives a format is stated by a case of it.
	stated := map[string]map[string]bool{}
	for _, c := range h.cases() {
		for _, key := range []string{"reason", "constraint"} {
			if v, ok := c.Refused[key].(string); ok {
				if stated[c.Format] == nil {
					stated[c.Format] = map[string]bool{}
				}
				stated[c.Format][v] = true
			}
		}
	}
	for _, name := range sortedKeys(h.formats) {
		f := h.formats[name]
		uncased := h.adapter.Uncased[name]
		names := map[string]bool{}
		for k := range f.listing.Reasons {
			names[k] = true
		}
		for _, k := range f.listing.Constraints {
			names[k] = true
		}
		for _, k := range f.limits {
			names[k] = true
		}
		for _, k := range f.writerReasons {
			if _, ok := r.noCase[k]; !ok {
				names[k] = true
			}
		}
		for _, each := range sortedKeys(names) {
			if !stated[name][each] && whole {
				if _, ok := uncased[each]; !ok {
					faults = append(faults, fmt.Sprintf("the listing gives %s %s, which no case of it states", name, each))
				}
			}
		}
		for _, each := range sortedKeys(uncased) {
			switch {
			case stated[name][each]:
				faults = append(faults, fmt.Sprintf("the adapter says no case of %s states %s, and one does", name, each))
			case !names[each]:
				faults = append(faults, fmt.Sprintf("the adapter says why no case of %s states %s, no name of it", name, each))
			}
		}
	}
	return append(faults, h.aroundFaults()...)
}

// partnerKey is a case's format, options and text, by which the partner of a bound of a text's
// exact value is found.
func partnerKey(format string, options map[string]any, text []rune) string {
	return format + "\x00" + layout(anyOrEmpty(options), nil) + "\x00" + string(text)
}

func anyOrEmpty(m map[string]any) any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// findPartners is the cases refused for a bound of a text's exact value, by their format, options
// and text.
func (h *Hub) findPartners() {
	h.partners = map[string][]*Case{}
	if h.readme == nil {
		return
	}
	exact := map[string]bool{}
	for _, row := range h.readme.exactBounds {
		exact[row.name] = true
	}
	for _, c := range h.cases() {
		if constraint, ok := c.Refused["constraint"].(string); ok && exact[constraint] && c.HasInput {
			key := partnerKey(c.Format, c.Options, c.Input)
			h.partners[key] = append(h.partners[key], c)
		}
	}
}

// partnerOf is the case of a case's format and options whose input is its written, refused for
// bound alone: never the case itself.
func (h *Hub) partnerOf(c *Case, bound string) *Case {
	if !c.HasWritten {
		return nil
	}
	for _, other := range h.partners[partnerKey(c.Format, c.Options, c.Written)] {
		if other != c && other.Refused["constraint"] == bound {
			return other
		}
	}
	return nil
}

// formatsNamedIn is the names in backquotes of a heading of a ###, as ### Of `accept` and
// `media-range` names two formats.
func formatsNamedIn(heading string) []string {
	var out []string
	parts := strings.Split(heading, "`")
	for i := 1; i < len(parts); i += 2 {
		out = append(out, parts[i])
	}
	return out
}
