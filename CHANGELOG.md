# Changelog

What each version of `ltr8.io/number` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## Unreleased

- Changed: a value past a limit no option moves is refused as a `*LimitError`, which holds the
  `Limit`, its `Bound` as an `int64` and its `Index`. `LimitRange` is an `int64` that does not hold
  the value, which was `ReasonRange`, and `LimitExponent` is a decimal past decimal128's powers of
  ten, which was `ConstraintExponent`, with an index of -1. `ReasonRange` and `ConstraintExponent`
  are gone. A switch over the kinds of refusal keeps a default arm. (`Refs ltr8-io/ltr8-number#59`)
- Changed: a float that rounds to an infinity with `RefuseOverflow` set is refused as the constraint
  `ConstraintRefuseOverflow`, with a `Bound` of -1, and no longer as `ReasonRange`. (`Refs
  ltr8-io/ltr8-number#59`)
- Changed: `*ParseError` is `*SyntaxError`, and `ConstraintError.Limit` is `Bound`, the figure a
  length was held to, -1 for any other constraint. `ParserError` is an interface that
  `*SyntaxError`, `*ConstraintError` and `*LimitError` alone implement, the target of `errors.As`
  for any. The conformance suite is pinned to the hub's `main` of 2026-12-16, whose cases refuse
  overflow as `refuse_overflow` and whose README lists the two limits. (`Refs
  ltr8-io/ltr8-number#59`)
An exact decimal is bounded by IEEE 754 decimal128's exponents, not by its digits written out
(ltr8-io/ltr8-number#50). A caller that switches over `Constraint` adds a case for the new one; one
that relied on `ParseDecimal` refusing a value of many digits written out bounds the value itself.

- Added: `ConstraintExponent`, which a `*ConstraintError` names when a `Decimal` is read whose value
  is not zero and whose leading digit's power of ten is outside -6176 to 6144, subnormals included.
  `Limit` is 0 and `Digits` false, and no option moves it. It is judged from the text's digits and
  exponent, so `1e1000000000` is refused as `1e6145` is, after `MaxLength` and before `Min`.
- Changed: `Parser.ParseDecimal` and `Form.Decimal` no longer hold `MaxLength` on the value's digits
  written out. `1e200`, `1e1024` and `1e-6176` are read at the default length, and `1e6145` and
  `1e-6177` are refused as `ConstraintExponent`. A zero is read whatever its exponent, which is held
  to -6176 to 0: `0e-9999` has an exponent of -6176. `ParseBigInt` keeps `MaxLength` on its digits
  written out, so `Digits` is of an integer alone and `1e128` is still refused there.
- Changed: `Decimal.UnmarshalText` and `UnmarshalJSON` read `1e1024`, which they refused, and refuse
  `1e6145`.

- Changed: a text's length counts code points, as every port's does, where it counted bytes.
  `MinLength` and `MaxLength` keep their figures, 128 by default and 1,024 at most, and the messages
  of a `*ConstraintError` say "code points". A text of 100 two-byte characters, over the limit
  before, is within it now. Each maximal subpart of ill-formed UTF-8 counts one code point, so
  `E2 82` is one. `*SyntaxError.Index` still counts bytes
  ([#41](https://github.com/ltr8-io/ltr8-number/issues/41)).
- Added: the module depends on `ltr8.io/unicode-units` v1.0.0, for the count.
- Changed: the messages of a `*SyntaxError` of `ReasonSpecialValue` and of `ReasonRange` state the
  index, as the others do: `number: value out of range at index 0`
  ([#45](https://github.com/ltr8-io/ltr8-number/issues/45)).
- Added: a number's text read in full, against a grammar the caller sets, from the `number` of RFC
  8259 to wider forms other standards define. It gives the form as written, and the value as an
  `int64`, a `*big.Int`, an exact `Decimal`, or the nearest `float64` or `float32`, held to bounds
  and a step.
- Added: a hexadecimal float, `0x1.8p3`, read to the nearest `float64` or `float32`, held to the
  same bounds and step.
- Added: `RefuseOverflow`, for the four reads of a float. Without it, a number past the greatest
  float is read as an infinity.
