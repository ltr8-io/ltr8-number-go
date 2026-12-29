// Package number reads a number's text in full, under options the caller sets, and writes one that
// it reads back.
//
// A format reads and writes one kind of number: an [IntegerFormat] an int64, a uint64 or a
// [math/big.Int]; a [DecimalFormat] an exact [Decimal]; a [FloatFormat] the nearest float64 or
// float32; a [RationalFormat] a [math/big.Rat] or its terms; and a [ComplexFormat] the parts of a
// complex number. [StandardInteger] and its like read RFC 8259's number, JSON's, and options admit
// wider forms, such as "0xFF" and "1_000", and hold a value to bounds, a step and a size. A format
// never changes, and many goroutines may use one at once.
//
// A text is at most 128 code points long unless a format admits more, and at most 1,024 in any. A
// read refuses with a [*SyntaxError], a [*ConstraintError] or a [*LimitError], each a
// [ParserError], and a write with those or a [*TextError]. No text panics.
//
// A [Grammar] reads a text to its [Form], the parts as written.
//
// This is the Go port of ltr8-number, a library that answers alike in several languages:
// https://github.com/ltr8-io/ltr8-number.
package number
