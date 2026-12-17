# ltr8-number-go

`number` is a Go package that reads a number's text in full, against a grammar the caller sets, and
gives the number's form as written and its exact value. The grammar's plainest setting reads
exactly the `number` of [RFC 8259](https://www.rfc-editor.org/rfc/rfc8259), JSON's. Its wider
settings read forms other standards define: the hexadecimal floating constant of C99, ISO/IEC
9899:1999 ([WG14](https://www.open-std.org/jtc1/sc22/wg14/www/standards)), which
[IEEE 754-2019](https://standards.ieee.org/ieee/754/6210/) names for a hexadecimal significand,
and the special values `.nan` and `.inf` of the core schema of
[YAML 1.2.2](https://yaml.org/spec/1.2.2/).

It is the Go port of the ltr8-number project, one library in several languages, whose hub is
[ltr8-io/ltr8-number](https://github.com/ltr8-io/ltr8-number). This port's page is
https://ltr8.io/number/go/. The documentation of the ltr8 libraries is published at
https://ltr8.io.

```
go get ltr8.io/number@v1.0.0
```

## Use

The package's name is `number`, the last element of its import path:

```
import number "ltr8.io/number"
```

The zero `Parser` reads JSON's numbers:

```go
var parser number.Parser // JSON's number, of at most 128 code points

count, err := parser.ParseInt64("42")
fmt.Println(count, err)
tenth, err := parser.ParseFloat64("0.1") // the nearest float64
fmt.Println(tenth, err)
wide, err := parser.ParseBigInt("123456789012345678901234567890")
fmt.Println(wide, err)
price, err := parser.ParseDecimal("1.50") // exact: 150, and a power of ten of -2
fmt.Println(price, price.Unscaled(), price.Exponent(), err)
```

An integer and a decimal are exact, and a parser refuses what the type does not hold. A float is the
nearest there is, and may be an infinity (A float).

A grammar says which texts are numbers, and a parser which values are admitted:

```go
grammar, err := number.NewGrammar(number.GrammarOptions{AllowSeparators: true})
if err != nil {
	panic(err)
}
cents, err := number.NewParser(grammar, number.ParserOptions{
	Min:        new(number.NewDecimal(0, 0)),
	MultipleOf: new(number.NewDecimal(1, -2)), // 1 × 10^-2
})
if err != nil {
	panic(err)
}
fmt.Println(cents.ParseFloat64("1_000.30"))
fmt.Println(cents.ParseFloat64("0.305"))
fmt.Println(cents.ParseFloat64("-1"))
// Output:
// 1000.3 <nil>
// 0 number: value is refused by MultipleOf
// 0 number: value is refused by Min
```

| Field of `GrammarOptions` | Admits |
|---|---|
| `AllowPlusSign` | `+1` |
| `AllowLeadingPoint` | `.5` |
| `AllowSeparators` | `1_000`, a `_` between two digits |
| `AllowRadixPrefixes` | `0xFF`, `0o17`, `0b101` |
| `AllowSpecialValues` | `.nan`, `.inf`, `.infinity` and the last two signed |
| `MinLength`, `MaxLength` | texts of that many code points (How long a text may be) |

| Field of `ParserOptions` | Admits |
|---|---|
| `AllowIntegralDecimals` | `1.0` and `1e3` where an integer is asked for |
| `RefuseOverflow` | to a float, only a number whose nearest float is finite (A float) |
| `Min` or `ExclusiveMin`, `Max` or `ExclusiveMax` | values within the bounds |
| `MultipleOf` | whole multiples of it |

A bound and a step judge the exact value the text writes, never the float it rounds to. So a `Max`
past the greatest float still admits an infinity: under a `Max` of `1e400`, `1e350` is read as one.
A bound is a pointer, so that a bound of 0 is one that is set. Options that admit nothing, such as a
`Min` above the `Max`, are refused when the parser is made.

A `Grammar` and a `Parser` never change, and many goroutines may use one at once.

### A float

| Read | Of | To |
|---|---|---|
| `ParseFloat64` | a number of the grammar | the nearest `float64` |
| `ParseFloat32` | a number of the grammar | the nearest `float32` |
| `ParseHexFloat` | a hexadecimal float, `0x1.8p3` | the nearest `float64` |
| `ParseHexFloat32` | a hexadecimal float | the nearest `float32` |

Each rounds once from the exact value, ties to even: `ParseFloat32` reads `16777217` as 16777216.

**The nearest float may be an infinity or a zero, and neither is an error.** `1e999` is `+Inf` to a
`float64`, as `1e40` is to a `float32`, where `strconv.ParseFloat` gives an error beside it. With
`RefuseOverflow`, a finite number that rounds to an infinity is refused. `.inf` is not, where the
grammar admits it, and no text is refused for rounding to a zero:

```go
fmt.Println(number.Parser{}.ParseFloat64("1e999"))

finite, err := number.NewParser(number.Grammar{}, number.ParserOptions{RefuseOverflow: true})
if err != nil {
	panic(err)
}
fmt.Println(finite.ParseFloat64("1e999"))
fmt.Println(finite.ParseFloat64("1e-400"))
// Output:
// +Inf <nil>
// 0 number: the value is past the greatest float, and RefuseOverflow is set
// 0 <nil>
```

A hexadecimal float is no `number` under any switch, so only the last two reads take one. They need
no `AllowRadixPrefixes`.

The library reads to a binary64 and to a binary32, and to no other format of IEEE 754. A binary128
and a binary256, `float128` and `float256`, are not supported. That is a decision on what the
library is for. Both are rare in data interchange, and call for handling of the caller's own. None
of the languages that the library is written in, or is next to be, has a stable built-in type for
either: Java, TypeScript, Rust, Go and Python.

In place of them, the form of a number holds its text whole, whatever its exponent. Its exact
decimal covers a binary128's range, which goes to about 1.19e4932, and not a binary256's: its
exponent is held to decimal128's (How long a text may be).

### The form of a number

A grammar takes a text apart into the parts as they are written:

```go
switch form.Kind() {
case number.KindInteger, number.KindBasedInteger:
	value, err := form.Int64()
	fmt.Println(form.Radix(), form.Digits(), value, err)
case number.KindFloat:
	fmt.Println(form.Sign(), form.Digits(), form.Fraction(), form.Exponent())
}
```

A form shares its text's memory, and a value does not. A form gives the values that a parser of no
option reads: `Int64`, `BigInt`, `Float64` and `Decimal`. So `Float64` is an infinity for a number
past the greatest, whatever parser the caller has.

Beside `Parse`, a grammar reads two forms that no `number` is, whatever its switches:
`ParseRational`, whose `Rat` is a `*big.Rat`, and `ParseComplex`, which gives the parts as written
and no value.

`Valid` answers whether a text is a number. `FormatFloat64` writes a `float64` so that it reads back
the same.

### Bytes, and a number within a larger text

A part of a larger text is a slice of it, and nothing is copied. An index counts bytes from the
start of what is given. `Scan` finds where a number ends, and `ScanBytes` does in a `[]byte`. A
caller who holds bytes then writes `string(b)`, which allocates nothing for a short number:

```go
document := []byte(`{"size": 12.5, "name": "a"}`)
at := 9 // where a number opens

end, err := number.Grammar{}.ScanBytes(document[at:])
if err != nil {
	panic(err)
}
size, err := number.Parser{}.ParseFloat64(string(document[at : at+end]))
fmt.Println(end, size, err)
```

### An exact decimal

Go has no type for an exact decimal, so `Decimal` is this package's: a whole number and a power of
ten, both as written. It never changes. `1.50` is not `1.5`, though `Cmp` finds them equal, so `==`
on two of them does not compile.

```go
a, b := number.NewDecimal(150, -2), number.NewDecimal(15, -1)
fmt.Println(a, b, a.Cmp(b) == 0)

raw, err := json.Marshal(map[string]number.Decimal{"price": a})
fmt.Println(string(raw), err)

// math/big computes with one.
sum, _ := new(big.Rat).SetString(a.String())
sum.Add(sum, big.NewRat(1, 3))
fmt.Println(sum)
// Output:
// 1.50 1.5 true
// {"price":1.50} <nil>
// 11/6
```

It is written to JSON as a number, as a `*big.Int` is, and not as a string. It is read from JSON
under a `MaxLength` of 1,024, since `encoding/json` has no place for an option. A field that takes
untrusted text under a lower limit is a `json.Number`, which a `Parser` then reads.

Not every `Decimal` that is written reads back, since none whose leading digit is past decimal128's
exponents, -6176 to 6144, is read, and no text of more than 1,024 code points. A program may make
`1e6145`, which is written so and refused. A hexadecimal integer of some 850 digits or more is read,
and written as a decimal of more than 1,024 code points.

## What it refuses

A read that refuses gives one of three errors, which `errors.AsType` or `errors.As` finds:

| | What it holds |
|---|---|
| `*SyntaxError` | a `Reason`, and an `Index` in bytes |
| `*ConstraintError` | the `Constraint`, which is the option broken, and for a length its `Bound`, the figure the text was held to, and -1 for any other constraint |
| `*LimitError` | the `Limit`, `Bound`, its figure as an `int64`, and an `Index`, -1 where it names none |

The three are each a `ParserError`, an interface that these three types alone implement, so
`errors.As` with a `ParserError` finds any, and a type switch over one has a `default`: a later
version may add a kind. A limit is a bound that no option moves: a caller who needs the value stores
it another way, or reads it with another reader.

| `Reason` | What is wrong |
|---|---|
| `ReasonCharacter` | a character no text of the form continues with |
| `ReasonEnd` | the text ends before its form is complete: `-`, `1.`, `0x` |
| `ReasonDecimal` | a decimal read to an integer |
| `ReasonSpecialValue` | `.nan` or an infinity read to a type that has none |

| `Limit` | What is past it | `Bound` |
|---|---|---|
| `LimitRange`, `RANGE` | a value an `int64` does not hold | `math.MinInt64` or `math.MaxInt64`, by the sign; its index is the number's first byte |
| `LimitExponent`, `EXPONENT` | a decimal whose leading digit's power of ten is outside decimal128's | -6176 or 6144, by the side; its index is -1 |

A value that rounds to an infinity, with `RefuseOverflow` set, is refused as
`ConstraintRefuseOverflow` and no limit: the caller turns the option off. A grammar refuses with the
first two reasons only. A minor version may add a reason, a constraint, a limit or a kind of
refusal; a caller that matches every one keeps a default arm. An error holds nothing of the text, so
it is safe to log. No text panics.

```go
_, err := number.Parser{}.ParseInt64("1.5")

if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
// Output:
// DECIMAL 1
```

### How long a text may be

| What is read | Default | At most | Counted in |
|---|---|---|---|
| A number, rational, complex number or hexadecimal float | 128 | 1,024 | code points of the text |
| The value of a decimal, read to a `*big.Int` | 128 | 1,024 | digits of the value written out with no exponent, its sign and its point aside |

An exponent makes a long integer of a short text. `1e127` has 128 digits written out and is read,
and `1e128` is refused. An `int64`, a `float64`, a `float32` and an integer in base 16, 8 or 2 are
held to the length of the text alone.

A `Decimal` is held to a size instead, IEEE 754 decimal128's exponents. The power of ten of a
value's leading digit lies from -6176 to 6144, subnormals included, and a value past either end is
refused with a `*LimitError` of `LimitExponent`, whatever the length. So `1e200`, `1e1024` and
`1e-6176` are read at the default length, and `1e6145` and `1e-6177` are not. `LimitExponent` is a
rule of the format and no option, so `MaxLength` does not move it. It is judged from the text's
digits and exponent, before the value is made, after the length and the form and before the bounds
and the step, so an exponent of any size costs nothing: `1e1000000000` is refused as `1e6145` is. A
zero is read whatever its exponent, which is held to -6176 to 0: `0e9` is read as 0, `0.00` keeps
its two places, and `0e-9999` has an exponent of -6176. The range bounds what a program can do with
a value: the sum of `9e6144` and `9e-6176` has 12,321 digits.

These limits are this library's and no standard's, but for the exponent's, which is decimal128's.
Every integer of 256 bits fits the default, in decimal or hexadecimal, with the usual separators. A
grammar takes a longer text, up to 1,024:

```go
digits := strings.Repeat("9", 617) // as many as an integer of 2,048 bits

_, err := number.Parser{}.ParseBigInt(digits)
if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
	fmt.Println(refusal.Constraint, refusal.Bound)
}

grammar, err := number.NewGrammar(number.GrammarOptions{MaxLength: 1000})
if err != nil {
	panic(err)
}
long, err := number.NewParser(grammar, number.ParserOptions{})
if err != nil {
	panic(err)
}
modulus, err := long.ParseBigInt(digits)
fmt.Println(modulus.BitLen(), err)
// Output:
// MaxLength 128
// 2050 <nil>
```

A `MaxLength` of 0 is one that is not set, and means 128. The library does not read a text past
1,024 code points, which takes a parser of one's own. The limit bounds the work that a text and its
value cost. A `Max` bounds the value.

A text past the limit is refused before any of it is read as a number, so it may be one or not. A
text of at most the limit in bytes is not counted, since a code point is a byte or more; one of
more than four times the limit in bytes is refused unread; one between is counted, in code points,
as far as the limit and no further, by ltr8-unicode-units. A byte that is no UTF-8 counts
one code point for each maximal subpart of such bytes, so `E2 82` is one and `ED A0 80` is three.
`Scan` holds no length, since it makes nothing and takes time in line with the text. `MinLength`
refuses a shorter text in the same way, and one above 128 needs a `MaxLength` beside it.

A bound or a `MultipleOf` has at most 1,024 digits, and a power of ten of -8,192 to 8,192.

## Requirements

Go 1.26 or later, and one module beside the standard library: `ltr8.io/unicode-units` v1.0.1, which
counts a text's code points against a limit. Until the proxy is asked for this module, every `go` command here sets
`GOPRIVATE=github.com/ltr8-io/*,ltr8.io/*`, so that Go reads the module from GitHub and asks no
proxy.

## Building

```sh
./scripts/fetch-references.sh    # the conformance suite the tests read, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

## Issues and contributions

Every port of the project answers the same questions, and the ports agree on `MAJOR.MINOR`, and the
patch is each port's own: every port at one `MAJOR.MINOR` gives the same answers, but for the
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
