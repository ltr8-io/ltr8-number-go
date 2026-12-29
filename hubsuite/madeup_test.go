package hubsuite_test

// One of the shared files of the reader (reader_test.go names them): a made-up library of the
// reader's own tests, which needs no port. This file is the library alone, and the source the
// made-up adapter names, so that each of its exported functions and variables is asked or set
// aside (own_test.go holds its hub and its adapter). Its formats:
//
//   - count: a run of ASCII digits, a "+" before it where AllowPlus is set, read as a Count. A
//     text is held to MinLength and MaxLength (by default 8, at most 64), counted in code points,
//     its digits to MaxDigits, its count to the limit RANGE, 2^31 - 1, and to Max. A leading zero
//     is read: the one answer of the library the made-up suite states otherwise, an allowed
//     difference. A count is written by Append and AppendInt, and a text by AppendString.
//   - code-points and code-points-more-than: functions of the package and of no format, which
//     count a text's code points and judge them against a bound, and refuse nothing.
//   - word: a run of ASCII lower-case letters, read and written as a string, and taking no
//     caller's refusal; its TryParse has no form of octets. word-text is the same format, whose
//     value is its text as given, written by the write of the text alone.
//   - pair: two words joined by "=", read by a function of the package and of no format, and
//     written by a function and by a method of the value. Its refusal of a word holds the word's
//     refusal inside it.
//   - digit-name: reads no text, and names a digit.
//
// madeBugs names the faults planted in it, each a wrong answer of one kind, which a test turns on.

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"
)

var (
	madeBugs = map[string]bool{}
	// What a refusal planted to show the text shows, by the refusal, outside its fields.
	madeHidden = map[any]string{}
)

func madeBug(name string) bool { return madeBugs[name] }

// CountRange is the limit of a count, 2^31 - 1.
const CountRange = 1<<31 - 1

const (
	countDefaultLength = 8
	countCeiling       = 64
)

type CountReason string
type CountConstraint string
type CountLimit string
type CountTextReason string

const (
	CountCharacter CountReason     = "CHARACTER"
	CountEmpty     CountReason     = "EMPTY"
	CountMinLength CountConstraint = "MIN_LENGTH"
	CountMaxLength CountConstraint = "MAX_LENGTH"
	CountMax       CountConstraint = "MAX"
	CountRangeOf   CountLimit      = "RANGE"
	CountNegative  CountTextReason = "NEGATIVE"
	CountTooLarge  CountTextReason = "RANGE"
)

// A Count is the value of the format count.
type Count struct{ N int64 }

// Digits is how many digits the count is written in.
func (c Count) Digits() int { return len(strconv.FormatInt(c.N, 10)) }

// Int is the count as an integer.
func (c Count) Int() int64 { return c.N }

// ── the refusals ────────────────────────────────────────────────────────────────────────────

type CountSyntaxError struct {
	Reason CountReason
	Index  int
	held   any
}

func (e *CountSyntaxError) Error() string {
	message := fmt.Sprintf("count: refused for %s at %d", e.Reason, e.Index)
	return message + madeHidden[e]
}

func (e *CountSyntaxError) GoString() string {
	if madeBug("leak-gostring") {
		return fmt.Sprintf("&CountSyntaxError{%q}", madeHidden[&e.Index])
	}
	return fmt.Sprintf("&CountSyntaxError{Reason:%q, Index:%d}", e.Reason, e.Index)
}

// OtherSyntaxError is a refusal of the library no kind of it is, which a plant answers.
type OtherSyntaxError struct {
	Reason CountReason
	Index  int
}

func (e *OtherSyntaxError) Error() string { return "count: refused" }

type CountConstraintError struct {
	Constraint CountConstraint
	Count      int64
	Bound      int64
	held       any
}

func (e *CountConstraintError) Error() string {
	return fmt.Sprintf("count: refused for %s of %d", e.Constraint, e.Bound) + madeHidden[e]
}

type CountLimitError struct {
	Limit CountLimit
	Bound int64
	Index int
}

func (e *CountLimitError) Error() string {
	return fmt.Sprintf("count: past the limit %s of %d at %d", e.Limit, e.Bound, e.Index)
}

type CountTextError struct {
	Reason CountTextReason
	held   any
}

func (e *CountTextError) Error() string { return "count: no text for " + string(e.Reason) }

// The caller's refusals of a read and of a write.
type CountReadRefusal interface {
	Syntax(text string, from, to int, f *CountFormat, reason CountReason, index int) error
	Length(text string, from, to int, f *CountFormat, constraint CountConstraint, count, bound int64) error
	Bound(text string, from, to int, f *CountFormat, constraint CountConstraint, bound int64) error
	Limit(text string, from, to int, f *CountFormat, limit CountLimit, bound int64, index int) error
}

type CountWriteRefusal interface {
	Syntax(text string, f *CountFormat, reason CountReason, index int) error
	Length(f *CountFormat, constraint CountConstraint, count, bound int64) error
	Bound(text string, f *CountFormat, constraint CountConstraint, bound int64) error
	Unwritable(f *CountFormat, reason CountTextReason) error
	Limit(text string, f *CountFormat, limit CountLimit, bound int64, index int) error
}

// ── the format ──────────────────────────────────────────────────────────────────────────────

type CountOptions struct {
	MinLength, MaxLength, MaxDigits, Max *int64
	AllowPlus                            bool
	ReadRefusal                          CountReadRefusal
	WriteRefusal                         CountWriteRefusal
}

type CountFormat struct {
	o                    CountOptions
	minLength, maxLength int64
}

func NewCountFormat(o CountOptions) (*CountFormat, error) {
	f := &CountFormat{o: o, maxLength: countDefaultLength}
	if o.MaxLength != nil {
		f.maxLength = *o.MaxLength
	}
	if o.MinLength != nil {
		f.minLength = *o.MinLength
	}
	refuse := errors.New
	if madeBug("options-type") {
		refuse = func(s string) error { return fmt.Errorf("count: %w", errors.New(s)) }
	}
	if madeBug("factory-panics") && f.maxLength > countCeiling {
		panic("count: the length is past the ceiling")
	}
	if madeBug("factory-step-type") && f.maxLength > countCeiling {
		return nil, &OtherSyntaxError{CountEmpty, 0}
	}
	if f.maxLength < 1 || f.maxLength > countCeiling || f.minLength < 0 || f.minLength > f.maxLength {
		if madeBug("factory-beside") {
			return f, refuse("count: the lengths admit nothing")
		}
		return nil, refuse("count: the lengths admit nothing")
	}
	if o.MaxDigits != nil && *o.MaxDigits < 1 {
		return nil, refuse("count: max_digits is below 1")
	}
	if o.Max != nil && *o.Max < 0 {
		return nil, refuse("count: max is below 0")
	}
	return f, nil
}

var StandardCount = func() *CountFormat { f, _ := NewCountFormat(CountOptions{}); return f }()

// A read: of what it was given, the text, the range, and whether it was of octets.
type madeCountRead struct {
	f       *CountFormat
	str     string
	octets  []byte
	isBytes bool
	from    int
	to      int
	refusal CountReadRefusal
}

func (r *madeCountRead) text() string {
	if !r.isBytes {
		return r.str
	}
	if madeBug("handed-octets-whole") {
		return string(r.octets)
	}
	return string(r.octets[:r.to])
}

func (r *madeCountRead) handedFormat() *CountFormat {
	if madeBug("handed-fmt") {
		return StandardCount
	}
	return r.f
}

func (r *madeCountRead) handedRange() (int, int) {
	if madeBug("handed-range") {
		return 0, len(r.text())
	}
	return r.from, r.to
}

func (r *madeCountRead) handedText() string {
	if madeBug("handed-copy") {
		return strings.Clone(r.text())
	}
	return r.text()
}

// shown is the text as a plant shows it: the part read.
func (r *madeCountRead) shown() string {
	if r.isBytes {
		return string(r.octets[r.from:r.to])
	}
	return r.str[r.from:r.to]
}

func (r *madeCountRead) syntax(reason CountReason, index int) error {
	if madeBug("index") {
		index++
	}
	if madeBug("reason") {
		if reason == CountCharacter {
			reason = CountEmpty
		} else {
			reason = CountCharacter
		}
	}
	if r.refusal != nil && !madeBug("caller-ignored") {
		from, to := r.handedRange()
		return r.refusal.Syntax(r.handedText(), from, to, r.handedFormat(), reason, index)
	}
	if madeBug("foreign") {
		return errors.New("count: refused")
	}
	if madeBug("subclass") {
		return &OtherSyntaxError{reason, index}
	}
	e := &CountSyntaxError{Reason: reason, Index: index}
	shown := r.shown()
	switch {
	case madeBug("leak-message"):
		madeHidden[e] = ": " + shown
	case madeBug("leak-char"):
		for _, c := range shown {
			if c >= 0x80 {
				madeHidden[e] = string(c)
				break
			}
		}
	case madeBug("message-varies"):
		sum := 0
		for _, c := range shown {
			sum += int(c)
		}
		madeHidden[e] = fmt.Sprintf(" (%d)", sum%7)
	case madeBug("leak-gostring"):
		madeHidden[&e.Index] = shown
	case madeBug("leak-field"):
		e.held = shown
	case madeBug("leak-copy"):
		e.held = strings.Clone(shown)
	case madeBug("leak-runes"):
		e.held = []rune(shown)
	case madeBug("leak-interface"):
		e.held = []any{0, shown}
	case madeBug("leak-map-key"):
		e.held = map[string]int{shown: 1}
	case madeBug("leak-deep"):
		type box struct{ in any }
		var held any = shown
		for range 5 {
			held = &box{held}
		}
		e.held = held
	case madeBug("leak-slice") && r.isBytes:
		e.held = r.octets
	case madeBug("leak-octets-copy") && r.isBytes:
		e.held = bytes.Clone(r.octets[r.from:r.to])
	case madeBug("leak-hex"):
		madeHidden[e] = fmt.Sprintf(" %x", shown)
	case madeBug("leak-hex-run") && len(shown) >= 4:
		madeHidden[e] = fmt.Sprintf(" %X", shown[1:4])
	case madeBug("leak-run-bytes") && len(shown) >= 4:
		e.held = []byte(shown[1:4])
	case madeBug("leak-ints"):
		var ints []int
		for _, b := range []byte(shown) {
			ints = append(ints, int(b))
		}
		e.held = ints
	case madeBug("leak-map-value"):
		e.held = map[string]string{"k": strings.Clone(shown)}
	case madeBug("fixed-digits"):
		madeHidden[e] = " (1234)"
	case madeBug("leak-octets-three") && r.isBytes && r.to-r.from >= 3:
		madeHidden[e] = ": " + string(r.octets[r.from:r.from+3])
	case madeBug("leak-around") && !r.isBytes && r.from >= 1 && r.to-r.from >= 2:
		madeHidden[e] = ": " + r.str[r.from-1:r.from+2]
	}
	return e
}

func (r *madeCountRead) length(constraint CountConstraint, count, bound int64) error {
	if madeBug("count-wrong") {
		count++
	}
	if madeBug("count-missing") {
		count = -1
	}
	if madeBug("bound-missing") {
		bound = -1
	}
	if r.refusal != nil && !madeBug("caller-ignored") {
		from, to := r.handedRange()
		return r.refusal.Length(r.handedText(), from, to, r.handedFormat(), constraint, count, bound)
	}
	return &CountConstraintError{Constraint: constraint, Count: count, Bound: bound}
}

func (r *madeCountRead) bound(constraint CountConstraint, bound int64) error {
	if r.refusal != nil && !madeBug("caller-ignored") {
		from, to := r.handedRange()
		if madeBug("count-handed-bound") {
			bound++
		}
		return r.refusal.Bound(r.handedText(), from, to, r.handedFormat(), constraint, bound)
	}
	return &CountConstraintError{Constraint: constraint, Count: -1, Bound: bound}
}

func (r *madeCountRead) limit(bound int64, index int) error {
	if madeBug("limit-bound") {
		bound++
	}
	if r.refusal != nil && !madeBug("caller-ignored") {
		from, to := r.handedRange()
		return r.refusal.Limit(r.handedText(), from, to, r.handedFormat(), CountRangeOf, bound, index)
	}
	return &CountLimitError{Limit: CountRangeOf, Bound: bound, Index: index}
}

// scan reads the part of a text in its range: the count, and where its digits start.
func (f *CountFormat) scan(r *madeCountRead) (int64, int, error) {
	if madeBug("numerror") {
		return 0, 0, &strconv.NumError{Func: "CHARACTER", Num: strconv.Itoa(r.from), Err: strconv.ErrSyntax}
	}
	if madeBug("ignores-from") {
		r.from = 0
	}
	if madeBug("looks-past-ffff") && !r.isBytes && r.to < len(r.str) {
		if next, _ := utf8.DecodeRuneInString(r.str[r.to:]); next > 0xFFFF {
			return 0, 0, r.syntax(CountCharacter, r.to-r.from)
		}
	}
	if madeBug("past-end") {
		if r.isBytes {
			r.to = len(r.octets)
		} else {
			r.to = len(r.str)
		}
	}
	var unit func(int) byte
	var part []byte
	if r.isBytes {
		part = r.octets[r.from:r.to]
		unit = func(at int) byte { return r.octets[at] }
	} else {
		part = []byte(r.str[r.from:r.to])
		unit = func(at int) byte { return r.str[at] }
	}
	count := int64(utf8.RuneCount(part))
	if count > f.maxLength {
		return 0, 0, r.length(CountMaxLength, count, f.maxLength)
	}
	if count < f.minLength {
		return 0, 0, r.length(CountMinLength, count, f.minLength)
	}
	at := r.from
	if f.o.AllowPlus && at < r.to && unit(at) == '+' {
		at++
	}
	start := at
	for ; at < r.to; at++ {
		if c := unit(at); c < '0' || c > '9' {
			index := at
			if madeBug("octet-index") && r.isBytes {
				index = utf8.RuneCount(r.octets[:at])
			}
			if madeBug("octet-index") && !r.isBytes {
				index = utf8.RuneCountInString(r.str[:at])
			}
			return 0, 0, r.syntax(CountCharacter, index)
		}
		if f.o.MaxDigits != nil && int64(at-start) == *f.o.MaxDigits {
			return 0, 0, r.syntax(CountCharacter, at)
		}
	}
	if at == start {
		return 0, 0, r.syntax(CountEmpty, r.to)
	}
	if madeBug("no-difference") && r.to-start > 1 && unit(start) == '0' {
		return 0, 0, r.syntax(CountCharacter, start+1)
	}
	digits := string(part[start-r.from:])
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n > CountRange {
		return 0, 0, r.limit(CountRange, start)
	}
	if f.o.Max != nil && n > *f.o.Max {
		return 0, 0, r.bound(CountMax, *f.o.Max)
	}
	if madeBug("value") {
		n++
	}
	if madeBug("read-back") && f.o.AllowPlus && unit(r.from) != '+' {
		n++
	}
	return n, start, nil
}

func (f *CountFormat) ofString(text string, from, to int, quiet bool) *madeCountRead {
	r := &madeCountRead{f: f, str: text, from: from, to: to}
	if !quiet || madeBug("quiet-calls-refusal") {
		r.refusal = f.o.ReadRefusal
	}
	if !quiet && r.refusal == nil && f.o.WriteRefusal != nil && madeBug("read-asks-write") {
		r.refusal = madeWriteRead{f, f.o.WriteRefusal}
	}
	return r
}

func (f *CountFormat) ofBytes(text []byte, from, to int, quiet bool) *madeCountRead {
	r := &madeCountRead{f: f, octets: text, isBytes: true, from: from, to: to}
	if !quiet || madeBug("quiet-calls-refusal") {
		r.refusal = f.o.ReadRefusal
	}
	return r
}

func (f *CountFormat) read(r *madeCountRead) (Count, error) {
	n, _, err := f.scan(r)
	if err != nil {
		return Count{}, err
	}
	return Count{n}, nil
}

// A CountGrammar is the grammar of a format count, whose read is the format's.
type CountGrammar struct{ f *CountFormat }

// Grammar is the format's grammar.
func (f *CountFormat) Grammar() CountGrammar {
	if madeBug("grammar-no-caller") {
		g := *f
		g.o.ReadRefusal = nil
		return CountGrammar{&g}
	}
	return CountGrammar{f}
}

// ParseCount reads a count by the grammar.
func (g CountGrammar) ParseCount(text string) (Count, error) {
	n, err := g.f.Parse(text)
	if e, ok := err.(*CountSyntaxError); ok && madeBug("grammar-index") {
		e.Index++
	}
	return n, err
}

func (f *CountFormat) Parse(text string) (Count, error) {
	return f.read(f.ofString(text, 0, len(text), false))
}

func (f *CountFormat) ParseRange(text string, from, to int) (Count, error) {
	return f.read(f.ofString(text, from, to, false))
}

func (f *CountFormat) ParseBytes(text []byte, from, to int) (Count, error) {
	return f.read(f.ofBytes(text, from, to, false))
}

func (f *CountFormat) try(r *madeCountRead) (Count, bool) {
	c, err := f.read(r)
	if err != nil {
		if madeBug("try-answers") {
			return Count{1}, false
		}
		return Count{}, false
	}
	return c, true
}

func (f *CountFormat) TryParse(text string) (Count, bool) {
	return f.try(f.ofString(text, 0, len(text), true))
}

func (f *CountFormat) TryParseRange(text string, from, to int) (Count, bool) {
	return f.try(f.ofString(text, from, to, true))
}

func (f *CountFormat) TryParseBytes(text []byte, from, to int) (Count, bool) {
	return f.try(f.ofBytes(text, from, to, true))
}

func (f *CountFormat) Valid(text string) bool {
	_, ok := f.try(f.ofString(text, 0, len(text), true))
	return ok || madeBug("valid-lies")
}

func (f *CountFormat) ValidRange(text string, from, to int) bool {
	_, ok := f.try(f.ofString(text, from, to, true))
	return ok || madeBug("valid-lies")
}

func (f *CountFormat) ValidBytes(text []byte, from, to int) bool {
	_, ok := f.try(f.ofBytes(text, from, to, true))
	return ok || madeBug("valid-lies")
}

// ParseString is the text of the count read, as it was given.
func (f *CountFormat) ParseString(text string) (string, error) {
	return f.ParseStringRange(text, 0, len(text))
}

func (f *CountFormat) ParseStringRange(text string, from, to int) (string, error) {
	if _, _, err := f.scan(f.ofString(text, from, to, false)); err != nil {
		return "", err
	}
	return text[from:to], nil
}

func (f *CountFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	if _, _, err := f.scan(f.ofBytes(text, from, to, false)); err != nil {
		return "", err
	}
	if madeBug("aliases") && to > from {
		return unsafe.String(&text[from], to-from), nil
	}
	return string(text[from:to]), nil
}

// ParseCountValue is the count read, as value makes it.
func ParseCountValue[V any](f *CountFormat, text string, value func(n int64) V) (V, error) {
	return madeCountValue(f, f.ofString(text, 0, len(text), false), value)
}

func ParseCountValueRange[V any](f *CountFormat, text string, from, to int, value func(n int64) V) (V, error) {
	return madeCountValue(f, f.ofString(text, from, to, false), value)
}

func ParseCountValueBytes[V any](f *CountFormat, text []byte, from, to int, value func(n int64) V) (V, error) {
	return madeCountValue(f, f.ofBytes(text, from, to, false), value)
}

func madeCountValue[V any](f *CountFormat, r *madeCountRead, value func(n int64) V) (V, error) {
	n, _, err := f.scan(r)
	if err != nil {
		var zero V
		if madeBug("value-fn-refused") {
			value(0)
		}
		return zero, err
	}
	if madeBug("value-fn-twice") {
		value(n)
	}
	return value(n), nil
}

// ── a write ─────────────────────────────────────────────────────────────────────────────────

func (f *CountFormat) handedWriteFormat() *CountFormat {
	if madeBug("handed-fmt-write") {
		return StandardCount
	}
	return f
}

// refused is the answer of a refused write: dst as it was given, or as a plant leaves it.
func madeRefusedWrite(dst []byte, err error) ([]byte, error) {
	switch {
	case madeBug("write-refused-dst"):
		return dst[:0], err
	case madeBug("write-spare"):
		_ = append(dst, '9')
	}
	return dst, err
}

// spell is the text of a count, or the refusal of it.
func (f *CountFormat) spell(n int64) (string, error) {
	w := f.o.WriteRefusal
	if madeBug("caller-ignored") {
		w = nil
	}
	if n < 0 || n > CountRange {
		reason := CountNegative
		if n > CountRange {
			reason = CountTooLarge
		}
		if madeBug("write-range-as-limit") && reason == CountTooLarge {
			if w != nil {
				return "", w.Limit(strconv.FormatInt(n, 10), f.handedWriteFormat(), CountRangeOf, CountRange, -1)
			}
			return "", &CountLimitError{Limit: CountRangeOf, Bound: CountRange, Index: -1}
		}
		if w != nil {
			return "", w.Unwritable(f.handedWriteFormat(), reason)
		}
		return "", &CountTextError{Reason: reason}
	}
	text := strconv.FormatInt(n, 10)
	if madeBug("write-wrong") {
		text += "0"
	}
	count := int64(utf8.RuneCountInString(text))
	if !madeBug("write-no-length") {
		for _, broken := range []struct {
			name  CountConstraint
			bound int64
			by    bool
		}{{CountMaxLength, f.maxLength, count > f.maxLength}, {CountMinLength, f.minLength, count < f.minLength}} {
			if !broken.by {
				continue
			}
			if w != nil {
				return "", w.Length(f.handedWriteFormat(), broken.name, count, broken.bound)
			}
			e := &CountConstraintError{Constraint: broken.name, Count: count, Bound: broken.bound}
			switch {
			case madeBug("write-leak"):
				madeHidden[e] = " " + text
			case madeBug("write-leak-octets") && len(text) >= 4:
				e.held = []byte(text[1:4])
			case madeBug("write-run-spelt") && len(text) >= 4:
				madeHidden[e] = " " + text[1:4]
			}
			return "", e
		}
	}
	if f.o.MaxDigits != nil && count > *f.o.MaxDigits {
		index := int(*f.o.MaxDigits)
		if w != nil {
			return "", w.Syntax(text, f.handedWriteFormat(), CountCharacter, index)
		}
		return "", &CountSyntaxError{Reason: CountCharacter, Index: index}
	}
	if f.o.Max != nil && n > *f.o.Max {
		if w != nil {
			return "", w.Bound(text, f.handedWriteFormat(), CountMax, *f.o.Max)
		}
		return "", &CountConstraintError{Constraint: CountMax, Count: -1, Bound: *f.o.Max}
	}
	return text, nil
}

func (f *CountFormat) appendCount(dst []byte, n int64) ([]byte, error) {
	text, err := f.spell(n)
	if err != nil {
		if e, ok := err.(*CountTextError); ok && madeBug("write-holds-dst") {
			e.held = dst[:cap(dst)]
		}
		return madeRefusedWrite(dst, err)
	}
	if madeBug("write-drops-dst") {
		out := append(dst, text...)
		clear(out[:len(dst)])
		return out, nil
	}
	return append(dst, text...), nil
}

func (f *CountFormat) Append(dst []byte, c Count) ([]byte, error) { return f.appendCount(dst, c.N) }

func (f *CountFormat) AppendInt(dst []byte, n int64) ([]byte, error) { return f.appendCount(dst, n) }

func (f *CountFormat) writable(n int64) bool {
	if madeBug("writable-lies") {
		return true
	}
	g := *f
	g.o.WriteRefusal = nil
	_, err := g.spell(n)
	return err == nil
}

func (f *CountFormat) Writable(c Count) bool { return f.writable(c.N) }

// CountOctets is the text of a count as octets, a function of the package.
// CountText is the text of a count, by the standard format.
func CountText(n int64) (string, error) {
	if madeBug("text-by-options") {
		return "", nil
	}
	if madeBug("text-wrong-41") && n == 41 {
		return "14", nil
	}
	b, err := StandardCount.AppendInt(nil, n)
	return string(b), err
}

func CountOctets(f *CountFormat, n int64) ([]byte, error) {
	text, err := f.spell(n)
	if err != nil {
		return nil, err
	}
	if madeBug("count-octets-wrong") {
		text = "+" + text
	}
	return []byte(text), nil
}

func (f *CountFormat) WritableInt(n int64) bool {
	writable := f.writable(n)
	if !writable && madeBug("check-calls-refusal") && f.o.WriteRefusal != nil {
		_ = f.o.WriteRefusal.Unwritable(f, CountNegative)
	}
	return writable
}

// madeWriteRead is a read's refusal of a text written, handed to the caller's refusal of a write.
type madeWriteRead struct {
	f *CountFormat
	w CountWriteRefusal
}

func (h madeWriteRead) Syntax(text string, from, to int, f *CountFormat, reason CountReason, index int) error {
	return h.w.Syntax(text, h.f, reason, index)
}

func (h madeWriteRead) Length(text string, from, to int, f *CountFormat, constraint CountConstraint, count, bound int64) error {
	return h.w.Length(h.f, constraint, count, bound)
}

func (h madeWriteRead) Bound(text string, from, to int, f *CountFormat, constraint CountConstraint, bound int64) error {
	return h.w.Bound(text, h.f, constraint, bound)
}

func (h madeWriteRead) Limit(text string, from, to int, f *CountFormat, limit CountLimit, bound int64, index int) error {
	return h.w.Limit(text, h.f, limit, bound, index)
}

// AppendString appends a text of the format as it is given.
func (f *CountFormat) AppendString(dst []byte, text string) ([]byte, error) {
	r := &madeCountRead{f: f, str: text, from: 0, to: len(text)}
	if f.o.WriteRefusal != nil {
		r.refusal = madeWriteRead{f, f.o.WriteRefusal}
	} else if madeBug("write-asks-read") {
		r.refusal = f.o.ReadRefusal
	}
	if _, _, err := f.scan(r); err != nil {
		if e, ok := err.(*CountSyntaxError); ok && madeBug("write-str-leak") {
			madeHidden[e] = ": " + text
		}
		return madeRefusedWrite(dst, err)
	}
	return append(dst, text...), nil
}

func (f *CountFormat) WritableString(text string) bool {
	_, _, err := f.scan(&madeCountRead{f: f, str: text, from: 0, to: len(text)})
	return err == nil
}

// ── the format word ─────────────────────────────────────────────────────────────────────────

type WordSyntaxError struct {
	Reason CountReason
	Index  int
	held   any
}

func (e *WordSyntaxError) Error() string {
	return fmt.Sprintf("word: refused for %s at %d", e.Reason, e.Index) + madeHidden[e]
}

type WordOptions struct{}

type WordFormat struct{}

func NewWordFormat(WordOptions) (*WordFormat, error) { return &WordFormat{}, nil }

var StandardWord = &WordFormat{}

func (f *WordFormat) why(part string, from int) error {
	if part == "" {
		return &WordSyntaxError{Reason: CountEmpty, Index: from}
	}
	for at := range len(part) {
		if c := part[at]; c < 'a' || c > 'z' {
			e := &WordSyntaxError{Reason: CountCharacter, Index: from + at}
			if madeBug("word-leak-one") {
				e.held = strings.Clone(part[:1])
			}
			return e
		}
	}
	return nil
}

func (f *WordFormat) Parse(text string) (string, error) { return f.ParseRange(text, 0, len(text)) }

func (f *WordFormat) ParseRange(text string, from, to int) (string, error) {
	if err := f.why(text[from:to], from); err != nil {
		return "", err
	}
	return text[from:to], nil
}

func (f *WordFormat) ParseBytes(text []byte, from, to int) (string, error) {
	if err := f.why(string(text[from:to]), from); err != nil {
		return "", err
	}
	return string(text[from:to]), nil
}

func (f *WordFormat) Valid(text string) bool { return f.why(text, 0) == nil }

func (f *WordFormat) TryParse(text string) (string, bool) { return f.TryParseRange(text, 0, len(text)) }

func (f *WordFormat) TryParseRange(text string, from, to int) (string, bool) {
	if madeBug("word-try-range") {
		from = 0
	}
	if f.why(text[from:to], from) != nil {
		return "", false
	}
	return text[from:to], true
}

func (f *WordFormat) ValidRange(text string, from, to int) bool {
	return f.why(text[from:to], from) == nil
}

func (f *WordFormat) ValidBytes(text []byte, from, to int) bool {
	return f.why(string(text[from:to]), from) == nil
}

func (f *WordFormat) Append(dst []byte, word string) ([]byte, error) {
	if err := f.why(word, 0); err != nil && !madeBug("word-append-accepts") {
		if madeBug("leak-value") {
			madeHidden[err] = ": " + word
		}
		return dst, err
	}
	if madeBug("word-append-wrong") {
		return append(append(dst, word...), 's'), nil
	}
	return append(dst, word...), nil
}

func (f *WordFormat) Writable(word string) bool { return f.why(word, 0) == nil }

// ── the format pair ─────────────────────────────────────────────────────────────────────────

type PairReason string

const (
	PairSeparator PairReason = "SEPARATOR"
	PairWord      PairReason = "WORD"
)

// A Pair is a key and its value, each a word.
type Pair struct{ Key, Value string }

// PairSyntaxError is the refusal of a pair; of a word, it holds the word's refusal inside it.
type PairSyntaxError struct {
	Reason PairReason
	Index  int
	word   error
	held   []byte
}

func (e *PairSyntaxError) Error() string {
	return fmt.Sprintf("pair: refused for %s at %d", e.Reason, e.Index) + madeHidden[e]
}

func (e *PairSyntaxError) Unwrap() error { return e.word }

// madeWord is the refusal of a pair's word at from of its text, holding the word's own.
func madeWord(word string, from int) error {
	err := (&WordFormat{}).why(word, from)
	if err == nil {
		return nil
	}
	if madeBug("pair-inner-leak") {
		err.(*WordSyntaxError).held = strings.Clone(word)
	}
	var inner error = err
	if madeBug("unwrap-foreign") {
		inner = errors.New("pair: a word")
	}
	e := &PairSyntaxError{Reason: PairWord, Index: from, word: inner}
	if madeBug("pair-message-three") && len(word) >= 3 {
		madeHidden[e] = " in " + word[:3]
	}
	if at := strings.Index(word, "=="); madeBug("pair-punctuation-three") && at >= 0 {
		// The separator before the word and the two the word begins with: the grammar's alone.
		madeHidden[e] = " after " + "=" + word[at:at+2]
	}
	return e
}

// ParsePair reads a pair.
func ParsePair(text string) (Pair, error) {
	at := strings.IndexByte(text, '=')
	if at < 0 {
		return Pair{}, &PairSyntaxError{Reason: PairSeparator, Index: len(text)}
	}
	if err := madeWord(text[:at], 0); err != nil {
		return Pair{}, err
	}
	if err := madeWord(text[at+1:], at+1); err != nil {
		return Pair{}, err
	}
	return Pair{text[:at], text[at+1:]}, nil
}

// ParsePairRange reads a pair in text[from:to]: its refusal's index, and that of the word's refusal
// inside it, of the whole text.
func ParsePairRange(text string, from, to int) (Pair, error) {
	p, err := ParsePair(text[from:to])
	if e, ok := err.(*PairSyntaxError); ok {
		e.Index += from
		if w, ok := e.word.(*WordSyntaxError); ok && !madeBug("pair-inner-unmoved") {
			w.Index += from
			if madeBug("pair-inner-name") {
				w.Reason = CountEmpty
			}
		}
		if madeBug("pair-inner-fewer") {
			e.word = nil
		}
	}
	return p, err
}

// PairText is the text of a key and its value.
func PairText(key, value string) (string, error) {
	for at, word := range []string{key, value} {
		if err := madeWord(word, at*(len(key)+1)); err != nil {
			if madeBug("pair-write-octets") {
				err.(*PairSyntaxError).held, _ = hex.DecodeString(key)
			}
			if madeBug("pair-write-octets-message") {
				octets, _ := hex.DecodeString(key)
				madeHidden[err] = ": " + string(octets)
			}
			if madeBug("pair-write-leak") {
				madeHidden[err] = ": " + value
			}
			if madeBug("pair-write-char") && value != "" {
				madeHidden[err] = " of " + value[:1]
			}
			if w, ok := err.(*PairSyntaxError).word.(*WordSyntaxError); ok && madeBug("pair-write-memory") {
				w.held = value
			}
			if madeBug("pair-write-beside") {
				return key + "=", err
			}
			return "", err
		}
	}
	if madeBug("pair-write-wrong") {
		return key + ":" + value, nil
	}
	return key + "=" + value, nil
}

// Text is the pair's text.
func (p Pair) Text() (string, error) {
	text, err := PairText(p.Key, p.Value)
	if err == nil && madeBug("pair-method-wrong") {
		return p.Value + "=" + p.Key, nil
	}
	return text, err
}

// ── the functions of no format ──────────────────────────────────────────────────────────────

// CodePoints is how many code points a text holds, each octet of no UTF-8 one.
func CodePoints(text string) int64 {
	n := int64(utf8.RuneCountInString(text))
	if madeBug("code-points") {
		n++
	}
	return n
}

func CodePointsBytes(text []byte) int64 { return CodePoints(string(text)) }

// CodePointsMoreThan is whether a text holds more than max code points.
func CodePointsMoreThan(text string, max int64) bool {
	n := CodePoints(text)
	if madeBug("more-than") {
		return n >= max
	}
	return n > max
}

func CodePointsMoreThanBytes(text []byte, max int64) bool {
	return CodePointsMoreThan(string(text), max)
}

// DigitName is the English name of a digit, and false where it has none.
func DigitName(digit int64) (string, bool) {
	names := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	if digit < 0 || digit > 9 {
		return "", false
	}
	if madeBug("name") {
		return names[digit] + "s", true
	}
	return names[digit], true
}
