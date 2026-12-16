# Changelog

What each version of `ltr8.io/number` changed. Its `MAJOR.MINOR` is the project's, the same in every
port; its patch is this port's own.

## Unreleased

- Changed: a text's length counts code points, as every port's does, where it counted bytes.
  `MinLength` and `MaxLength` keep their figures, 128 by default and 1,024 at most, and the messages
  of a `*ConstraintError` say "code points". A text of 100 two-byte characters, over the limit
  before, is within it now. Each maximal subpart of ill-formed UTF-8 counts one code point, so
  `E2 82` is one. `*ParseError.Index` still counts bytes
  ([#41](https://github.com/ltr8-io/ltr8-number/issues/41)).
- Added: the module depends on `ltr8.io/unicode-units` v1.0.0, for the count.
- Changed: the messages of a `*ParseError` of `ReasonSpecialValue` and of `ReasonRange` state the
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
