// Package number reads a number's text in full, against a grammar the caller sets, and gives the
// number's form as written and its exact value.
//
// The zero [Parser] reads RFC 8259's number, JSON's, to an int64, a [math/big.Int], an exact
// [Decimal], or the nearest float64 or float32, which may be an infinity. [GrammarOptions] admits
// wider forms, such as "0xFF" and "1_000", and [ParserOptions] holds a value to bounds and to a
// step.
//
// A text is at most 128 code points long unless a grammar admits more, and at most 1,024 in any. A
// read refuses with a [*SyntaxError], a [*ConstraintError] or a [*LimitError], each a [ParserError].
// No text panics.
//
// A caller who holds bytes writes string(b), which allocates nothing for a short number.
//
// This is the Go port of ltr8-number, a library that answers alike in several languages:
// https://github.com/ltr8-io/ltr8-number.
package number
