# Changelog

What each version of `ltr8.io/number` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## 1.0.0 - 2026-12-17

The first release (ltr8-io/ltr8-number#24). It reads a number's text in full, against a grammar the
caller sets, from the `number` of RFC 8259 to wider forms other standards define, and gives its
form as written and its exact value. It needs Go 1.26 or later, and depends on
`ltr8.io/unicode-units` v1.0.1 alone, by which it counts a text's code points.

- `NewGrammar(GrammarOptions{...})` makes a grammar of five switches, each off until set:
  `AllowPlusSign`, `AllowLeadingPoint`, `AllowSeparators`, `AllowRadixPrefixes` and
  `AllowSpecialValues`. The zero `Grammar` reads exactly RFC 8259's `number`. A grammar reads a
  `number` to its `Form` (`Parse`, `Valid`), a `RationalForm` (`ParseRational`) and a
  `ComplexForm` (`ParseComplex`), and answers where the number that opens a text ends (`Scan`, and
  `ScanBytes` of a `[]byte`). A text is a `string`, and an index counts its bytes.
- A text is held to `MinLength` and `MaxLength`, in code points, before it is read:
  `DefaultMaxLength`, 128, unless the grammar sets another, and `MaxLengthLimit`, 1,024, at most. A
  `MaxLength` of 0 is one not set. A scan is held to neither.
- `NewParser(grammar, ParserOptions{...})` makes a parser, and the zero `Parser` is one of no
  option. It reads a text to an `int64` (`ParseInt64`), a `*big.Int` (`ParseBigInt`), the nearest
  `float64` or `float32` (`ParseFloat64`, `ParseFloat32`), a hexadecimal float to either
  (`ParseHexFloat`, `ParseHexFloat32`), and an exact `Decimal` with its digits as written
  (`ParseDecimal`). A float is rounded once from the exact value, ties to even, and may be an
  infinity or a zero.
- The parser's options: `AllowIntegralDecimals`, which reads `1.0` and `1e3` as integers;
  `RefuseOverflow`, which refuses a finite text that rounds to an infinity; and `Min`,
  `ExclusiveMin`, `Max`, `ExclusiveMax` and `MultipleOf`, each a `*Decimal`, each judging the
  exact value the text writes.
- `ParseBigInt` holds `MaxLength` on its value's digits written out too. `ParseDecimal` holds the
  power of ten of a value's leading digit to IEEE 754 decimal128's, -6176 to 6144, subnormals
  included, and reads a zero whatever its exponent, which is held to -6176 to 0.
- A refusal is a `ParserError`, which `*SyntaxError`, `*ConstraintError` and `*LimitError` alone
  implement: a `*SyntaxError` has a `Reason`, `ReasonCharacter`, `ReasonEnd`, `ReasonDecimal` or
  `ReasonSpecialValue`, and an `Index`; a `*ConstraintError` has the `Constraint` broken, the
  `Bound` of a length or -1, and `Digits` where it counts an integer's; and a `*LimitError` has the
  `Limit`, `LimitExponent` or `LimitRange`, its `Bound` and an `Index`, or -1. A message holds
  nothing of the text.
- A `Form` reads on to a value (`Int64`, `BigInt`, `Float64`, `Decimal`), and a `RationalForm` to a
  `*big.Rat` (`Rat`). `Form.Decimal` refuses an exponent past decimal128's as `ParseDecimal` does.
- `Decimal`, made by `NewDecimal` or `NewDecimalFromBigInt`, is exact and never changes. `Cmp`
  orders two, `String` and `MarshalText` write one as RFC 8259's number, `MarshalJSON` as a JSON
  number, and `UnmarshalText` and `UnmarshalJSON` read one under a `MaxLength` of 1,024.
  `FormatFloat64` writes a `float64` as a token the grammar reads.
