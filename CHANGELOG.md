# Changelog

What each version of `github.com/ltr8-io/ltr8-number-go` changed. The versions are the project's,
the same in every port.

## Unreleased

- Added: a number's text read in full, against a grammar the caller sets, from the `number` of RFC
  8259 to wider forms other standards define. It gives the form as written, and the value as an
  `int64`, a `*big.Int`, an exact `Decimal`, or the nearest `float64` or `float32`, held to bounds
  and a step.
- Added: a hexadecimal float, `0x1.8p3`, read to the nearest `float64` or `float32`, held to the
  same bounds and step.
- Added: `RefuseOverflow`, for the four reads of a float. Without it, a number past the greatest
  float is read as an infinity.
