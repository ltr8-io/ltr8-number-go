package number

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ltr8.io/unicode-units"
)

const (
	// DefaultMaxLength is the MaxLength of a grammar that sets none.
	DefaultMaxLength = 128
	// MaxLengthLimit is the greatest MaxLength a grammar may set. A longer text is read under no
	// option.
	MaxLengthLimit = 1024
)

// GrammarOptions says what a [Grammar] admits. Its zero value is RFC 8259's number, JSON's.
type GrammarOptions struct {
	AllowPlusSign      bool // "+1"
	AllowLeadingPoint  bool // ".5"
	AllowSeparators    bool // "1_000", a '_' between two digits
	AllowRadixPrefixes bool // "0xFF", "0o17" and "0b101"
	AllowSpecialValues bool // ".nan", ".inf" and ".infinity", and the last two signed

	// MaxLength is the greatest length of a text, in code points. It is also the most digits that a
	// text with an exponent may have when it is written out without it, where it is read to a
	// [math/big.Int]. A [Decimal] is held to the exponent of its leading digit instead
	// ([ConstraintExponent]). It is at most [MaxLengthLimit]. A 0 is not set, and means
	// [DefaultMaxLength].
	MaxLength int

	// MinLength is the least length of a text, in code points.
	MinLength int
}

// A Grammar reads the text of a number to its form. Its zero value reads RFC 8259's number, JSON's,
// of at most [DefaultMaxLength] code points. A Grammar never changes, and may be used by many
// goroutines at once.
//
// Every read but [Grammar.Scan] refuses a text whose length the grammar does not admit, with a
// [*ConstraintError], before it reads any of it. A text that is not of the form asked for is a
// [*SyntaxError], whose index is the end of the longest part of the text that some text of the form
// begins with.
type Grammar struct {
	_       [0]func() // Two that behave alike may differ: a MaxLength of 128 is one not set.
	options GrammarOptions
}

// NewGrammar makes a grammar. It refuses a length below zero, a MaxLength above [MaxLengthLimit],
// and a MinLength above the MaxLength, set or by default.
func NewGrammar(options GrammarOptions) (Grammar, error) {
	switch {
	case options.MaxLength < 0 || options.MaxLength > MaxLengthLimit:
		return Grammar{}, fmt.Errorf("number: MaxLength is %d, not from 1 to %d, or 0 for %d",
			options.MaxLength, MaxLengthLimit, DefaultMaxLength)
	case options.MinLength < 0:
		return Grammar{}, errors.New("number: MinLength is below zero")
	case options.MinLength > orDefault(options.MaxLength):
		return Grammar{}, fmt.Errorf("number: MinLength is above MaxLength, %d",
			orDefault(options.MaxLength))
	}
	return Grammar{options: options}, nil
}

func orDefault(maxLength int) int {
	if maxLength == 0 {
		return DefaultMaxLength
	}
	return maxLength
}

func (g Grammar) scanner(text string) (scanner[string], error) {
	if shorter(text, g.options.MinLength) {
		return scanner[string]{}, &ConstraintError{ConstraintMinLength, g.options.MinLength, false}
	}
	if limit := orDefault(g.options.MaxLength); longer(text, limit) {
		return scanner[string]{}, &ConstraintError{ConstraintMaxLength, limit, false}
	}
	return scanner[string]{options: g.options, text: text}, nil
}

// Whether text has more than limit code points. A text that is no UTF-8 counts one for each maximal
// subpart of its ill-formed octets, as ltr8-unicode-units counts, which is asked where the octets
// do not settle it: a code point is one to four octets here, so a text of no more octets than the
// limit is no longer than it, and one of more than four times as many is longer, unread.
//
// The call is made for a text of 129 to 512 octets by default, and reads no more than the limit of
// it, but it is made on a copy of the whole text. ltr8-unicode-units' count is generic, and Go
// takes a text given to one to escape (ltr8-io/ltr8-unicode-units#31), so the number's text,
// which a caller may have made on its stack by string(b), would be moved to the heap for every read
// that the call is written in, made or not. The copy is made only where the call is.
func longer(text string, limit int) bool {
	switch {
	case len(text) <= limit:
		return false
	case (len(text)+3)/4 > limit:
		return true
	}
	return units.LongerThanCodePoints(strings.Clone(text), int64(limit))
}

// Whether text has fewer than limit code points, as longer asks it.
func shorter(text string, limit int) bool {
	switch {
	case limit <= 0:
		return false
	case len(text) < limit:
		return true
	case (len(text)+3)/4 >= limit:
		return false
	}
	return units.ShorterThanCodePoints(strings.Clone(text), int64(limit))
}

// Parse reads a number to its form as written, which shares the memory of text.
func (g Grammar) Parse(text string) (Form, error) {
	return g.parse(text, false)
}

// A number's form, or a hexadecimal float's, which no caller is given.
func (g Grammar) parse(text string, hexFloat bool) (Form, error) {
	s, err := g.scanner(text)
	if err != nil {
		return Form{}, err
	}
	var p parts
	var ok bool
	if hexFloat {
		p, ok = s.hexFloat()
	} else {
		p, ok = s.number()
	}
	if err := s.whole(ok); err != nil {
		return Form{}, err
	}
	return Form{text: text, maxLength: g.options.MaxLength, parts: p}, nil
}

// Valid reports whether text is a number that [Grammar.Parse] reads.
func (g Grammar) Valid(text string) bool {
	_, err := g.Parse(text)
	return err == nil
}

// Scan finds where the number that opens a text ends, whatever follows it. It is held to no length,
// and takes time in line with the length of the number.
//
// It reads as far as a number can go, and never gives back what it took: the number that opens
// "12,3" ends at 2, and "1.x" is refused at 2, not read as "1".
func (g Grammar) Scan(text string) (end int, err error) { return scan(g, text) }

// ScanBytes is [Grammar.Scan] of a text held as bytes. It copies nothing.
func (g Grammar) ScanBytes(text []byte) (end int, err error) { return scan(g, text) }

func scan[T string | []byte](g Grammar, text T) (int, error) {
	s := scanner[T]{options: g.options, text: text}
	if _, ok := s.number(); !ok {
		return 0, s.refusal()
	}
	return s.pos, nil
}

// ParseRational reads a fraction of two integers, "3/4", whose lower one is above zero.
func (g Grammar) ParseRational(text string) (RationalForm, error) {
	s, err := g.scanner(text)
	if err != nil {
		return RationalForm{}, err
	}
	f, ok := s.rational()
	if err := s.whole(ok); err != nil {
		return RationalForm{}, err
	}
	f.text = text
	return f, nil
}

// ParseComplex reads a complex number, "3+4i" or "4i", whose unit is i or j.
func (g Grammar) ParseComplex(text string) (ComplexForm, error) {
	s, err := g.scanner(text)
	if err != nil {
		return ComplexForm{}, err
	}
	f, ok := s.complex()
	if err := s.whole(ok); err != nil {
		return ComplexForm{}, err
	}
	f.text = text
	return f, nil
}

// FormatFloat64 writes a value as a token that a grammar of every switch reads back to the same
// value, and one of no switch where the value is finite. A NaN is ".nan", and an infinity "+.inf"
// or "-.inf".
func FormatFloat64(value float64) string {
	switch size := math.Abs(value); {
	case math.IsNaN(value):
		return ".nan"
	case math.IsInf(value, 1):
		return "+.inf"
	case math.IsInf(value, -1):
		return "-.inf"
	case size != 0 && (size < 1e-6 || size >= 1e21):
		return strconv.FormatFloat(value, 'e', -1, 64)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
