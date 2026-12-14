# Changelog

What each version of `github.com/ltr8-io/ltr8-number-go` changed. The versions are the project's,
the same in every port.

## Unreleased

- Added: a number's text read in full, against a grammar the caller sets, from the `number` of RFC
  8259 to wider forms other standards define. It gives the form as written, and the value as an
  `int64`, a `float64`, a `*big.Int` or an exact `Decimal`, held to bounds and a step.
