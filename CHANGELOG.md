# Changelog

What each version of `ltr8.io/number` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## 1.1.0 - YYYY-MM-DD

The parser becomes five formats, which read and write a number under one set of options each, for
ltr8-io/ltr8-io-standards#99, as the hub's `docs/surface.md` describes them. Against 1.0.0 it
removes released names and moves released answers where the hub's rules move them; each is listed
here.

The suite's pin moves to ltr8-io/ltr8-number at `2d0f2c2`, written to version 3 of the case
format, and the suite is asked by the family's shared reader in `hubsuite/`.

What a caller of 1.0.0 loses:

- `Parser`, `NewParser` and `ParserOptions`, with the reads `ParseInt64`, `ParseBigInt`,
  `ParseDecimal`, `ParseFloat64`, `ParseFloat32`, `ParseHexFloat` and `ParseHexFloat32`.

What it gains:

- `IntegerFormat`, `DecimalFormat`, `FloatFormat`, `RationalFormat` and `ComplexFormat`, each used
  as a pointer: one immutable value that reads a number's text and writes one, made by
  `NewIntegerFormat` and its like from `IntegerOptions` and its like. `StandardInteger`,
  `StandardDecimal`, `StandardFloat`, `StandardRational` and `StandardComplex` are the formats of no
  option. A method named for each option answers what holds in a format, the defaults among it,
  and an optional figure or bound answers a second value, false where it is not set. The zero
  format panics, naming its constructor.
- The options of a text, in every format: the five switches of 1.0.0, `AllowLeadingZeros`, which
  admits `007`, and `RefuseExponent`, which refuses `1e3`; `MinLength` and `MaxLength`, each an
  `*int64`; and the digit bounds `MaxIntegerDigits`, `MaxDecimalIntegerDigits` and
  `MaxFractionDigits`, each an `*int64` of 1 to `MaxDigitsLimit`, 1,024, past which a run of digits
  is refused at its first digit too many, as `CHARACTER`. `GrammarOptions` has the same, the
  bounds as an `int` of which 0 is not set, as its `MaxLength` is.
- The options of a value: `Min`, `ExclusiveMin`, `Max`, `ExclusiveMax` and `MultipleOf` of the
  integer, the decimal and the float; `AllowIntegralDecimals` and `Size`, an `*IntegerSize` of
  `Bits`, 1 to `MaxSizeBits`, 3,401, and `Signed`, of the integer; `Width`, `WidthBinary64` or
  `WidthBinary32`, and `RefuseOverflow` of the float. A size is judged before the bounds, and
  refused as `ConstraintSize`. The decimal and the float take a `Size` too, judged where the format
  is made, and read and write as with none.
- The reads, each of a `string`, a range of one and a range of a `[]byte`: `Parse` and its
  `ParseRange` and `ParseBytes`, to `*big.Int`, `Decimal`, `float64` and `*big.Rat`;
  `ParseInt64` and `ParseUint64` of the integer, and `ParseFloat32` of the float; a `TryParse` of
  each, which answers false and makes no error; `ParseString` and `TryParseString`, which answer
  the text as given; and `Valid`. `ParseUint64` refuses a negative value and one past 2^64 - 1 as
  `LimitRange`, of a `Bound` of 0 and of -1. `ParseFloat32` of a binary64 format refuses a value
  that no `float32` holds as `LimitWidth`, of a `Bound` of 32. `ParseRationalValue` and
  `ParseComplexValue`, and their ranges, octets and `TryParse`s, hand the parts to a function of the
  caller's.
- `ParseHexFloat` and `ParseHexFloat32`, functions of the package that take a `FloatFormat` first,
  with their `Range` and `Bytes` forms, a `TryParse...` of each, and `ValidHexFloat` and its forms.
  They read C's hexadecimal floating constant alone, `0x1.8p3`, under the format's width, switches
  of the text, lengths, bounds, step and `ReadRefusal`: `1.5` is `CHARACTER` at 0. They are not
  methods, so that a format has one read of each shape for a type. A format's methods read a
  number alone, and every float format writes a number.
- The writes, which append to a `[]byte`: `Append` of the format's type, `AppendInt64`,
  `AppendUint64`, `AppendFloat32`, `AppendTerms` of a rational's terms, `AppendParts` of a complex
  number's, and `AppendString` of a text, with a `Writable` of each that makes no error. What a
  format writes its read reads back as the same value, and what its read would refuse of the text
  it would write the write refuses alike, but for an index, which is of the text written. A refused
  write answers the destination as it was. A float is written in the layout of ECMAScript's
  `Number.prototype.toString`, `-0` kept, or written out whole under `RefuseExponent`; a decimal is
  written with its scale and a lowercase `e`, `1.50` and `1.5e+3`; a rational as its terms, not
  reduced; a complex number as `42+0i`. A zero whose scale no read gives back is written `0`, or
  `0e-6176` below the least exponent.
- `DecimalWriter`, made by `NewDecimalWriter` from `DecimalWriterOptions`: `MaxFractionDigits`,
  `MinFractionDigits` and `MaxIntegerDigits`, each an `*int64`, and `Rounding`, `RoundHalfEven` or
  `RoundHalfAwayFromZero`. It writes a decimal's text out whole, rounded once, and refuses one past
  `MaxIntegerDigits` as `ConstraintMaxIntegerDigits`, and a text longer than 2^29 - 24 code points,
  before any of it is built. No option moves that figure, so it is refused by a plain error, of no
  refusal type of the library, whose message holds the text's length and the figure and nothing of
  the value; `Writable` answers false.
- `IntegerReadRefusal` and `IntegerWriteRefusal`, and their like of each format: interfaces whose
  methods make the error a refused read or write returns, each handed the format. A read's method is
  handed the very string read and its range, or the octets to the range's end as a string; a
  write's, the text it spelt and never the value. A nil one is the library's errors. A method that
  answers a nil error panics.
- `ReasonNaN` and `ReasonInfinity`; `ConstraintSize` and `ConstraintMaxIntegerDigits`;
  `LimitWidth`; and `TextError`, of a `TextReason`, `WIDTH` or `NIL`, of a value that no text
  writes: a float that the width does not hold, and a nil. `AppendTerms` refuses terms whose
  denominator is not above zero as the read of their text refuses it, `6/0` and `6/-4`
  `CHARACTER` at 2.
- `ConstraintError.Count`, the text's length in code points, beside its `Bound`, of a read or of
  the text a write would have written, and -1 on every other constraint. `ConstraintError.Digits`,
  whether the bound counted the digits of a value written out; `ConstraintError.Signed`, of a size.

What it must change:

- Each removed read becomes a read of a format: `ParseInt64` of an `IntegerFormat`, `ParseBigInt`
  its `Parse`, `ParseDecimal` a `DecimalFormat`'s `Parse`, `ParseFloat64` and `ParseFloat32` a
  `FloatFormat`'s `Parse` and `ParseFloat32` under `WidthBinary64` and `WidthBinary32`, and
  `ParseHexFloat` and `ParseHexFloat32` the functions `number.ParseHexFloat(f, text)` and
  `number.ParseHexFloat32(f, text)` of such a format.
  The grammar's options are the format's own, and a format is made where a parser was.
- `ConstraintError.Bound` is an `int64`, and was an `int`. A caller that builds one sets `Count`.
- A read of `string(b)` makes the string on the heap, where 1.0.0 made none for a short number,
  since a format's read hands its text to a caller's refusal. A caller who holds octets calls
  `ParseBytes` and its like, which copy none.

Answers that move, each by a rule of the hub:

- A special value whole that the switches leave out is refused `NAN` or `INFINITY` at its start,
  and was `CHARACTER` or `END` further in: `.nan`, `-.inf`. `ParseRational` and `ParseComplex`
  refuse it the same without `AllowSpecialValues`, and `SPECIAL_VALUE` with it, and so do
  `ParseHexFloat` and `ParseHexFloat32`. 1.0.0's `ParseHexFloat` refused `.nan` `CHARACTER` at 0
  and `-.inf` `CHARACTER` at 1, with the switch as without it.
- `ParseComplex` reads a real number alone, with no imaginary part, and refused it at its end.
- `FormatFloat64` writes the positive infinity `.inf`, and wrote `+.inf`.
- A float format without `AllowSpecialValues` refuses a finite text that rounds to an infinity as
  `RefuseOverflow`, since it reads no infinity, and `ParseHexFloat` refuses one under every option,
  since a hexadecimal float holds no infinity. 1.0.0 read `1e999` and `0x1p1024` as `+Inf` unless
  `RefuseOverflow` was set. The overflow is judged before a bound.
- A NaN read under a bound or a step is refused `NAN` at its start, and was refused by the bound.
- A float's bounds are rounded once to the width when the format is made, and judge the float
  read; the step judges the exact value. 1.0.0 judged the exact value against the exact bound, so
  `0.30000000000000000001` was refused under a `Max` of 0.3 and is read now. A bound that rounds to
  an infinity, or bounds with no float between them, are refused when the format is made.
- On 386, a based integer past 53 bits read to a `float32` is rounded once from its exact value,
  ties to even, and was rounded twice, through a `float64`: `0x8000008000000001` under
  `AllowRadixPrefixes` is 2^63 + 2^40, and was 2^63. Every other platform rounded it once.

`RationalForm.Rat` reads each term as decimal digits, whatever zeros it opens with under
`AllowLeadingZeros`: `1/010` is 1/10, `08/09` is 8/9. No released answer moves: the grammar of
1.0.0 read no term that opens with a zero but `0` itself, so no text it read held a prefix of a
base for `math/big` to take.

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
