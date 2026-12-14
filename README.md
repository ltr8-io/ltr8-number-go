# ltr8-number-go

`number` is a Go package that reads a number's text in full, against a grammar the caller sets, and
gives the number's form as written and its exact value.

It is the Go port of the ltr8-number project, one library in several languages, whose hub is
[ltr8-io/ltr8-number](https://github.com/ltr8-io/ltr8-number). The documentation of the ltr8
libraries is published at https://ltr8.io.

Nothing is released yet.

## Requirements

Go 1.26 or later, and nothing else.

## Issues and contributions

Every port of the project answers the same questions, and the same version number means the same
answers in each, but for the
[differences the hub lists](https://github.com/ltr8-io/ltr8-number/blob/main/docs/differences.md).

A problem with this library, or with the project, is reported at the hub's
[issues](https://github.com/ltr8-io/ltr8-number/issues), whichever port it concerns. Pull requests
are not accepted here: the ports must answer alike, so a change is made by the project across
every port at once, from an issue at the hub, which a pull request to one port cannot do. The
hub's [CONTRIBUTING.md](https://github.com/ltr8-io/ltr8-number/blob/main/CONTRIBUTING.md) gives the
policy in full.

## Origin

ltr8-number is written for [TSON](https://tson.io) (Typed Schema Object Notation), whose values
include numbers. It knows nothing of TSON and is useful without it.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).
