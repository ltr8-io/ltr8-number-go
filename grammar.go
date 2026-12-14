package number

import (
	"errors"
	"fmt"
	"math"
	"strconv"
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

	// MaxLength is the greatest length of a text, in bytes. It is also the most digits that a text
	// with an exponent may have when it is written out without it, where it is read to a [Decimal]
	// or a [math/big.Int]. It is at most [MaxLengthLimit]. A 0 is not set, and means
	// [DefaultMaxLength].
	MaxLength int

	// MinLength is the least length of a text, in bytes.
	MinLength int
}

// A Grammar reads the text of a number to its form. Its zero value reads RFC 8259's number, JSON's,
// of at most [DefaultMaxLength] bytes. A Grammar never changes, and may be used by many goroutines
// at once.
//
// Every read but [Grammar.Scan] refuses a text whose length the grammar does not admit, with a
// [*ConstraintError], before it reads any of it. A text that is not of the form asked for is a
// [*ParseError], whose index is the end of the longest part of the text that some text of the form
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
	if len(text) < g.options.MinLength {
		return scanner[string]{}, &ConstraintError{ConstraintMinLength, g.options.MinLength, false}
	}
	if limit := orDefault(g.options.MaxLength); len(text) > limit {
		return scanner[string]{}, &ConstraintError{ConstraintMaxLength, limit, false}
	}
	return scanner[string]{options: g.options, text: text}, nil
}

// Parse reads a number to its form as written, which shares the memory of text.
func (g Grammar) Parse(text string) (Form, error) {
	return g.parse(text, false)
}

func (g Grammar) parse(text string, hexFloat bool) (Form, error) {
	s, err := g.scanner(text)
	if err != nil {
		return Form{}, err
	}
	p, ok := s.number(hexFloat)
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
	if _, ok := s.number(false); !ok {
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

// ParseHexFloat reads a hexadecimal floating constant of C, "0x1.8p3", to the nearest float64, ties
// to even. It needs no AllowRadixPrefixes. It refuses no value for its range: one too large is an
// infinity, and one too small a zero, each of the text's sign.
func (g Grammar) ParseHexFloat(text string) (float64, error) {
	s, err := g.scanner(text)
	if err != nil {
		return 0, err
	}
	p, ok := s.hexFloat()
	if err := s.whole(ok); err != nil {
		return 0, err
	}
	return Form{text: text, maxLength: g.options.MaxLength, parts: p}.round(64), nil
}

// ParseFloat32 reads a number, or a hexadecimal floating constant, to the nearest float32, ties to
// even, rounded once from the exact value. It refuses no value for its range, as
// [Grammar.ParseHexFloat] refuses none.
func (g Grammar) ParseFloat32(text string) (float32, error) {
	f, err := g.parse(text, true)
	if err != nil {
		return 0, err
	}
	return float32(f.round(32)), nil
}

// FormatFloat64 writes a value as a token that a grammar of every switch reads back to the same
// value, and one of no switch where the value is finite. A NaN is ".nan", and an infinity "+.inf" or
// "-.inf".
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
