# ltr8-number-go

`number` is a Go package that reads a number's text in full, under options the caller sets, and
writes a number's text that it reads back. Its plainest reading is exactly the `number` of
[RFC 8259](https://www.rfc-editor.org/rfc/rfc8259), JSON's. Its wider options read forms other
standards define: the hexadecimal floating constant of C99, ISO/IEC 9899:1999
([WG14](https://www.open-std.org/jtc1/sc22/wg14/www/standards)), which
[IEEE 754-2019](https://standards.ieee.org/ieee/754/6210/) names for a hexadecimal significand,
and the special values `.nan` and `.inf` of the core schema of
[YAML 1.2.2](https://yaml.org/spec/1.2.2/).

It is the Go port of the ltr8-number project, one library in several languages, whose hub is
[ltr8-io/ltr8-number](https://github.com/ltr8-io/ltr8-number). This port's page is
https://ltr8.io/number/go. The documentation of the ltr8 libraries is published at
https://ltr8.io.

```
go get ltr8.io/number@v1.0.0
```

This README describes the module's `main`, which is not released. Version 1.0.0 has a `Parser`
in place of the formats: From 1.0.0, below, gives the call that replaces each of its reads.

## Use

The package's name is `number`, the last element of its import path:

```
import number "ltr8.io/number"
```

A **format** reads one kind of number from a text, and writes one, under the options it was made
of. It never changes, and many goroutines may use one at once. Each kind has a standard format,
which reads JSON's numbers:

| Format | Reads and writes | Standard |
|---|---|---|
| `IntegerFormat` | an integer: a `*big.Int`, an `int64` or a `uint64` | `StandardInteger` |
| `DecimalFormat` | an exact decimal, `Decimal`, the package's own | `StandardDecimal` |
| `FloatFormat` | the nearest `float64`, or `float32` | `StandardFloat` |
| `RationalFormat` | a rational, `3/4`: a `*big.Rat`, or its two terms | `StandardRational` |
| `ComplexFormat` | a complex number, `1.5-2i`: its two parts, each a `Decimal` | `StandardComplex` |

```go
count, err := number.StandardInteger.ParseInt64("42")
fmt.Println(count, err)
tenth, err := number.StandardFloat.Parse("0.1") // the nearest float64
fmt.Println(tenth, err)
wide, err := number.StandardInteger.Parse("123456789012345678901234567890")
fmt.Println(wide, err)
price, err := number.StandardDecimal.Parse("1.50") // exact: 150, and a power of ten of -2
fmt.Println(price, price.Unscaled(), price.Exponent(), err)
written, err := number.StandardFloat.Append(nil, 1e21)
fmt.Println(string(written), err)
// Output:
// 42 <nil>
// 0.1 <nil>
// 123456789012345678901234567890 <nil>
// 1.50 150 -2 <nil>
// 1e+21 <nil>
```

An integer and a decimal are exact, and a format refuses what the type does not hold. A float is
the nearest there is (A float).

`NewIntegerFormat` and its like make a format of other options, and refuse options that admit
nothing, such as a `Min` above the `Max`:

```go
cents, err := number.NewFloatFormat(number.FloatOptions{
	AllowSeparators: true,
	Min:             new(number.NewDecimal(0, 0)),
	MultipleOf:      new(number.NewDecimal(1, -2)), // 1 × 10^-2
})
if err != nil {
	panic(err)
}
fmt.Println(cents.Parse("1_000.30"))
fmt.Println(cents.Parse("0.305"))
fmt.Println(cents.Parse("-1"))
// Output:
// 1000.3 <nil>
// 0 number: the value is refused by MultipleOf
// 0 number: the value is refused by Min
```

Every format takes the options of a text:

| Option | Admits |
|---|---|
| `AllowPlusSign` | `+1` |
| `AllowLeadingPoint` | `.5` |
| `AllowSeparators` | `1_000`, a `_` between two digits |
| `AllowRadixPrefixes` | `0xFF`, `0o17`, `0b101` |
| `AllowSpecialValues` | `.nan`, `.inf`, `.infinity` and the last two signed |
| `AllowLeadingZeros` | `007`, and `00.5` |
| `RefuseExponent` | no `1e3`: a number is written out whole |
| `MinLength`, `MaxLength` | texts of that many code points (How long a text may be) |
| `MaxIntegerDigits` | at most that many digits before the point, of any number |
| `MaxDecimalIntegerDigits` | at most that many digits before the point, of a number with a point or an exponent |
| `MaxFractionDigits` | at most that many digits after the point |

A digit bound is 1 to `MaxDigitsLimit`, 1,024, and refuses the first digit past it as
`CHARACTER`. The integer, the decimal and the float take the bounds of a value besides:

| Option | Admits |
|---|---|
| `Min` or `ExclusiveMin`, `Max` or `ExclusiveMax` | values within the bounds |
| `MultipleOf` | whole multiples of it |
| `AllowIntegralDecimals`, of an integer | `1.0` and `1e3` |
| `Size`, of an integer | values of that many `Bits`, `Signed` or not (The size of an integer); a decimal and a float take it, and read as with none |
| `Width`, of a float | `WidthBinary64`, a `float64`, or `WidthBinary32`, a `float32` |
| `RefuseOverflow`, of a float | only a number whose nearest float is finite (A float) |

A figure, a bound and a size are pointers, so that one of 0 is one that is set. A method named for
each option answers what holds in a format, the defaults among it; one of a figure or a bound
answers a second value, false where it is not set. The zero value of a format panics, and names its
constructor.

### The reads

Each read takes a whole `string`, a range of one, or a range of a `[]byte`:

| Read | Of a string | Of a range | Of octets |
|---|---|---|---|
| the value, and an error | `Parse` | `ParseRange` | `ParseBytes` |
| the value, and false where the read refuses | `TryParse` | `TryParseRange` | `TryParseBytes` |
| the text as given, judged so | `ParseString` | `ParseStringRange` | `ParseStringBytes` |
| whether the read succeeds | `Valid` | `ValidRange` | `ValidBytes` |

`ParseInt64` and `ParseUint64` of an integer, and `ParseFloat32` of a float, have the same forms. A
range is `from` and `to` in octets, and an index counts from the start of the text given. A range
out of order, or past the text's length, panics. A read of octets judges them where they are, and
copies none.

`TryParse`, `Valid` and their forms make no error. `ParseRationalValue` and `ParseComplexValue`,
with their forms, hand the parts read to a function of the caller's, once the text is judged, so
that a caller makes its own type of a rational or a complex number.

### The writes

Each write appends to a `[]byte`, and a check beside it answers whether it writes:

| Write | Check | Of |
|---|---|---|
| `Append` | `Writable` | the format's type: a `*big.Int`, a `Decimal`, a `float64` or a `*big.Rat` |
| `AppendInt64`, `AppendUint64` | `WritableInt64`, `WritableUint64` | an integer |
| `AppendFloat32` | `WritableFloat32` | a float |
| `AppendTerms` | `WritableTerms` | a rational's numerator and denominator, as given |
| `AppendParts` | `WritableParts` | a complex number's real and imaginary parts |
| `AppendString` | `WritableString` | a text, written as it is where the format reads it |

What a format writes, its read reads back as the same value. What its read would refuse of the
text it would write, the write refuses alike, but for an index, which is of the text written. A
refused write answers the `[]byte` it was given, and writes nothing past its length. A check makes
no error, and nothing at all.

```go
for _, value := range []float64{0.1, math.Copysign(0, -1), 100, 1e21, 1.5e-7} {
	out, _ := number.StandardFloat.Append(nil, value)
	fmt.Println(string(out))
}
decimals := []number.Decimal{
	number.NewDecimal(150, -2), number.NewDecimal(15, 2), number.NewDecimal(0, 3),
}
for _, value := range decimals {
	out, _ := number.StandardDecimal.Append(nil, value)
	fmt.Println(string(out))
}
// Output:
// 0.1
// -0
// 100
// 1e+21
// 1.5e-7
// 1.50
// 1.5e+3
// 0
```

A float is written in the layout of ECMAScript's `Number.prototype.toString`, the shortest text
that reads back, with `-0` kept and a lowercase `e`; under `RefuseExponent` it is written out
whole. A decimal is written with its scale, as the General Decimal Arithmetic's scientific string,
or written out whole under `RefuseExponent`. A zero whose scale no read gives back is rewritten:
`0e3` is written `0`, and a zero below the least exponent `0e-6176`. A rational is written as its
terms, `6/4` of 6 and 4, which `AppendTerms` keeps and a `*big.Rat` does not, since it holds them
reduced. A complex number is written `42+0i`, its imaginary part always. `.nan` and the infinities
are written `.nan`, `.inf` and `-.inf`, where the format reads them.

```go
terms, err := number.StandardRational.AppendTerms(nil, big.NewInt(6), big.NewInt(4))
fmt.Println(string(terms), err)
half, err := number.StandardRational.Parse("6/4")
fmt.Println(half, err)
pair := func(re, im number.Decimal) [2]number.Decimal { return [2]number.Decimal{re, im} }
parts, err := number.ParseComplexValue(number.StandardComplex, "1.5-2i", pair)
fmt.Println(parts, err)
z, err := number.StandardComplex.AppendParts(nil, number.NewDecimal(42, 0), number.Decimal{})
fmt.Println(string(z), err)
// Output:
// 6/4 <nil>
// 3/2 <nil>
// [1.5 -2] <nil>
// 42+0i <nil>
```

A complex number's imaginary part is optional on a read: `1.5` is read as `1.5+0i`.

`DecimalWriter`, made by `NewDecimalWriter`, writes a decimal out whole, rounded once to
`MaxFractionDigits`, by `RoundHalfEven` unless `Rounding` says `RoundHalfAwayFromZero`, padded to
`MinFractionDigits`, and refused past `MaxIntegerDigits`. A text longer than 2^29 - 24 code points,
of a vast exponent where the bound on that side is unset, is refused before any of it is built. No
option moves that figure, so it is no constraint: the error is a plain one, of no refusal type of
the library, whose message holds the text's length and the figure and nothing of the value.
`Writable` answers false for such a value, and makes no error:

```go
places := new(int64(2))
rounded, err := number.NewDecimalWriter(number.DecimalWriterOptions{MaxFractionDigits: places})
if err != nil {
	panic(err)
}
for _, value := range []number.Decimal{
	number.NewDecimal(125, -3), number.NewDecimal(135, -3), number.NewDecimal(15, 2),
} {
	out, _ := rounded.Append(nil, value)
	fmt.Printf("%s ", out)
}
fmt.Println()
// Output:
// 0.12 0.14 1500
```

### A float

`FloatFormat` reads to a `float64`, by `Parse`, and to a `float32`, by `ParseFloat32`. A format of
`WidthBinary32` rounds once from the exact value to a `float32`, ties to even, so that it reads
`16777217` as 16777216, and its `Parse` answers the `float32` as a `float64`. A format of
`WidthBinary64` rounds to a `float64`, and its `ParseFloat32` refuses a value that no `float32`
holds as `LimitWidth`: `16777217` and `0.1` are refused, and `0.5` is read.

**A format reads an infinity only where it reads `.inf`.** With `AllowSpecialValues` set, `1e999`
is `+Inf` to a `float64`, as `1e40` is to a `float32`, unless `RefuseOverflow` is set too. Without
it, a finite number that rounds to an infinity is refused as `RefuseOverflow`, since the format
reads no infinity. `ParseHexFloat` reads no infinity under any switch, and refuses `0x1p1024` as
`RefuseOverflow` whatever the options. No text is refused for rounding to a zero:

```go
fmt.Println(number.StandardFloat.Parse("1e999"))

infinite, err := number.NewFloatFormat(number.FloatOptions{AllowSpecialValues: true})
if err != nil {
	panic(err)
}
fmt.Println(infinite.Parse("1e999"))
fmt.Println(infinite.Parse("1e-400"))
// Output:
// 0 number: the value rounds to an infinity, which the read does not answer
// +Inf <nil>
// 0 <nil>
```

A float's bounds are rounded once to the width when the format is made, and judge the float read:
under a `Max` of 0.3, `0.30000000000000000001` is read, since it rounds to the float that 0.3
does. A bound that rounds to an infinity, and bounds with no float between them, are refused when
the format is made. A `MultipleOf` judges the exact value the text writes, never the float it
rounds to. A NaN is refused as `NAN` under a bound or a step, which judge no NaN.

A hexadecimal float is no `number` under any switch, so a format's methods read none, and
`ParseHexFloat` reads one alone, under the format: its width, its switches of the text, its
lengths, bounds and step, and its `ReadRefusal`. `ParseHexFloat32` is its `ParseFloat32`, and each
has the `Range` and `Bytes` forms, a `TryParse` and, of the `float64`, a `Valid`. `1.5` is
`CHARACTER` at 0 to it, `0x1` is `END` at 3, and `0xFF` is `END` at 4, which a format's `Parse`
reads as 255 under `AllowRadixPrefixes`. A special value whole is refused `NAN` or `INFINITY` at its
start, and `SPECIAL_VALUE` under `AllowSpecialValues`. Its `p` is no exponent of a number, so
`RefuseExponent` does not refuse `0x1p3`, and no bound on digits holds its digits. They are
functions of the package that take the format first, and not methods, so that a format has one read
of each shape for a type (Binding one read and one write). A write is of a number whatever the
switches are, in the layout above, so that what a format writes its read reads back: no
hexadecimal float is written.

```go
f, err := number.NewFloatFormat(number.FloatOptions{Width: number.WidthBinary32})
if err != nil {
	panic(err)
}
fmt.Println(number.ParseHexFloat32(f, "0x1.8p3"))
fmt.Println(number.ParseHexFloat(f, "1.5"))
// Output:
// 12 <nil>
// 0 number: unexpected character at index 0
```

The library reads to a binary64 and to a binary32, and to no other format of IEEE 754. A binary128
and a binary256, `float128` and `float256`, are not supported. That is a decision on what the
library is for. Both are rare in data interchange, and call for handling of the caller's own. None
of the languages that the library is written in, or is next to be, has a stable built-in type for
either: Java, TypeScript, Rust, Go and Python. In place of them, a `DecimalFormat` holds the exact
value, whose exponent covers a binary128's range, which goes to about 1.19e4932, and not a
binary256's (How long a text may be).

### The size of an integer

`Size` holds an integer to a two's complement of that many `Bits`, from 1 to `MaxSizeBits`, 3,401,
or to an unsigned one where `Signed` is false. A value outside it is refused as `ConstraintSize`,
before the bounds. A `DecimalFormat` and a `FloatFormat` take a size, and judge it where they are
made as an `IntegerFormat` does, a float's bounds as they round: bits outside 1 to 3,401, a bound
outside the size, or bounds and a step that with it leave no value make none. They read and write
as with none, since the size of an integer judges an integer alone. `ParseUint64` reads an
unsigned integer of 64 bits, and refuses a negative one as `LimitRange`, of a `Bound` of 0, and one
past 2^64 - 1 as the same, of a `Bound` of -1, the raw bits of the greatest:

```go
octet, err := number.NewIntegerFormat(number.IntegerOptions{Size: &number.IntegerSize{Bits: 8}})
if err != nil {
	panic(err)
}
fmt.Println(octet.ParseUint64("255"))
fmt.Println(octet.ParseUint64("256"))
fmt.Println(octet.ParseInt64("-1"))
// Output:
// 255 <nil>
// 0 number: the value is outside the unsigned size of 8 bits
// 0 number: the value is outside the unsigned size of 8 bits
```

### Bytes, and a number within a larger text

A read of a range takes a number from within a larger text, and copies nothing. `Grammar.Scan`
finds where a number ends, and `ScanBytes` does in a `[]byte`:

```go
document := []byte(`{"size": 12.5, "name": "a"}`)
at := 9 // where a number opens

end, err := number.Grammar{}.ScanBytes(document[at:])
if err != nil {
	panic(err)
}
size, err := number.StandardFloat.ParseBytes(document, at, at+end)
fmt.Println(end, size, err)
// Output:
// 4 12.5 <nil>
```

### The form of a number

A `Grammar`, made by `NewGrammar` from `GrammarOptions`, takes a text apart into the parts as they
are written, and judges no value. Its options are those of a text, each digit bound an `int` of
which 0 is not set, as its `MaxLength` is:

```go
switch form.Kind() {
case number.KindInteger, number.KindBasedInteger:
	value, err := form.Int64()
	fmt.Println(form.Radix(), form.Digits(), value, err)
case number.KindFloat:
	fmt.Println(form.Sign(), form.Digits(), form.Fraction(), form.Exponent())
}
```

A form shares its text's memory, and a value does not. A form gives the values that a format of no
option but its grammar's reads: `Int64`, `BigInt`, `Float64` and `Decimal`. So `Float64` is an
infinity for a number past the greatest, whatever format the caller has. Beside `Parse`, a grammar
reads two forms that no `number` is: `ParseRational`, whose `Rat` is a `*big.Rat`, and
`ParseComplex`, which gives the parts as written and no value. `Valid` answers whether a text is a
number. `FormatFloat64` writes a `float64` as 1.0.0 did, the shortest text that reads back with an
exponent of two digits or more, `1e-07`, and `.nan`, `.inf` and `-.inf`.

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

It is written to JSON as a number, as a `*big.Int` is, and not as a string, and as 1.0.0 wrote it,
with an uppercase `E`. It is read from JSON under a `MaxLength` of 1,024, since `encoding/json` has
no place for an option. A field that takes untrusted text under a lower limit is a `json.Number`,
which a `DecimalFormat` then reads.

Not every `Decimal` that is written by `String` reads back, since none whose leading digit is past
decimal128's exponents, -6176 to 6144, is read, and no text of more than 1,024 code points. A
program may make `1e6145`, which `String` writes so, and which a format's `Append` refuses as its
read does, `LimitExponent`. A hexadecimal integer of some 850 digits or more is read, and is past
the length of any text a format writes.

## What it refuses

A read that refuses gives one of three errors, which `errors.AsType` or `errors.As` finds:

| | What it holds |
|---|---|
| `*SyntaxError` | a `Reason`, and an `Index` in octets |
| `*ConstraintError` | the `Constraint`, which is the option broken; for a length its `Count`, the text's length in code points, and its `Bound`, the figure the text was held to; for a size its `Bound`, the bits, and `Signed`; and a `Count` and `Bound` of -1 for any other constraint |
| `*LimitError` | the `Limit`, `Bound`, its figure as an `int64`, and an `Index`, -1 where it names none |

The three are each a `ParserError`, an interface that these three types alone implement, so
`errors.As` with a `ParserError` finds any, and a type switch over one has a `default`: a later
version may add a kind. A limit is a bound that no option moves: a caller who needs the value stores
it another way, or reads it with another reader. A write refuses as its read would, and refuses a
value that no text writes with a `*TextError`, of a `TextReason`: `WIDTH`, a `float64` that a
binary32 format does not hold, and `NIL`, a nil. Terms whose denominator is not above 0 are refused
as the read of their text refuses it: `6/0` and `6/-4` are `CHARACTER` at 2.

| `Reason` | What is wrong |
|---|---|
| `ReasonCharacter` | a character no text of the form continues with, or a digit past a digit bound |
| `ReasonEnd` | the text ends before its form is complete: `-`, `1.`, `0x` |
| `ReasonDecimal` | a decimal read to an integer |
| `ReasonSpecialValue` | `.nan` or an infinity read to a type that has none |
| `ReasonNaN`, `ReasonInfinity` | `.nan` or an infinity, whole, where the format does not admit it; its index is its start |

| `Limit` | What is past it | `Bound` |
|---|---|---|
| `LimitRange`, `RANGE` | a value an `int64` or a `uint64` does not hold | `math.MinInt64` or `math.MaxInt64` by the sign, of an `int64`; 0 or -1, of a `uint64`; its index is the number's first octet |
| `LimitExponent`, `EXPONENT` | a decimal whose leading digit's power of ten is outside decimal128's | -6176 or 6144, by the side; its index is -1 |
| `LimitWidth`, `WIDTH` | a value no `float32` holds, read by `ParseFloat32` under `WidthBinary64` | 32; its index is the number's first octet |

A value that rounds to an infinity, where the format reads none, is refused as
`ConstraintRefuseOverflow` and no limit: the caller sets `AllowSpecialValues`. A minor version may
add a reason, a constraint, a limit or a kind of refusal; a caller that matches every one keeps a
default arm. An error holds nothing of the text, so it is safe to log. No text panics.

```go
_, err := number.StandardInteger.ParseInt64("1.5")

if refusal, ok := errors.AsType[*number.SyntaxError](err); ok {
	fmt.Println(refusal.Reason, refusal.Index)
}
// Output:
// DECIMAL 1
```

### A caller's own refusal

Each format's options take a `ReadRefusal` and a `WriteRefusal`, `IntegerReadRefusal` and
`IntegerWriteRefusal` and their like, whose methods make the error a refused read or write returns.
Each is handed the format and why: a reason and an index, a constraint, a length's count and bound,
a size, or a limit and its figure. A read's method is handed the very string read and its range, or
of octets a string of them to the range's end; a write's, the text it spelt, and never the value.
A `Length` of a write is handed no text, and `Unwritable` a `TextReason`. A nil interface is the
library's errors. A typed nil pointer in one is the caller's, and its methods are called, as Go
calls a method of any value in an interface. A method that answers a nil error panics, and names
itself.

### How long a text may be

| What is read | Default | At most | Counted in |
|---|---|---|---|
| A number, rational, complex number or hexadecimal float | 128 | 1,024 | code points of the text |
| The value of a decimal, read to a `*big.Int` | 128 | 1,024 | digits of the value written out with no exponent, its sign and its point aside |

An exponent makes a long integer of a short text. `1e127` has 128 digits written out and is read,
and `1e128` is refused, with a `Count` of -1, since the text is within the bound. An `int64`, a
`uint64`, a float and an integer in base 16, 8 or 2 are held to the length of the text alone.

A `Decimal` is held to a size instead, IEEE 754 decimal128's exponents. The power of ten of a
value's leading digit lies from -6176 to 6144, subnormals included, and a value past either end is
refused with a `*LimitError` of `LimitExponent`, whatever the length. So `1e200`, `1e1024` and
`1e-6176` are read at the default length, and `1e6145` and `1e-6177` are not. `LimitExponent` is a
rule of the format and no option, so `MaxLength` does not move it. It is judged from the text's
digits and exponent, before the value is made, after the length and the form and before the bounds
and the step, so an exponent of any size costs nothing: `1e1000000000` is refused as `1e6145` is. A
zero is read whatever its exponent, which is held to -6176 to 0: `0e9` is read as 0, `0.00` keeps
its two places, and `0e-9999` has an exponent of -6176. The range bounds what a program can do with
a value: the sum of `9e6144` and `9e-6176` has 12,321 digits. A complex number's parts are held to
it too, on a read and on a write.

These limits are this library's and no standard's, but for the exponent's, which is decimal128's.
Every integer of 256 bits fits the default, in decimal or hexadecimal, with the usual separators. A
format takes a longer text, up to 1,024:

```go
digits := strings.Repeat("9", 617) // as many as an integer of 2,048 bits

_, err := number.StandardInteger.Parse(digits)
if refusal, ok := errors.AsType[*number.ConstraintError](err); ok {
	fmt.Println(refusal.Constraint, refusal.Count, refusal.Bound)
}

long, err := number.NewIntegerFormat(number.IntegerOptions{MaxLength: new(int64(1000))})
if err != nil {
	panic(err)
}
modulus, err := long.Parse(digits)
fmt.Println(modulus.BitLen(), err)
// Output:
// MaxLength 617 128
// 2050 <nil>
```

The library does not read a text past 1,024 code points, which takes a parser of one's own. The
limit bounds the work that a text and its value cost. A `Max` bounds the value. A `MaxLength` of a
`GrammarOptions` is an `int`, and 0 is one that is not set, which means 128; a format's is an
`*int64`, and 0 is refused, as in every port.

A text past the limit is refused before any of it is read as a number, so it may be one or not. A
text of at most the limit in octets is not counted, since a code point is an octet or more; one of
more than four times the limit in octets is refused unread by `Valid` and `TryParse`; one between
is counted, in code points, as far as the limit and no further, by ltr8-unicode-units. A refusal's
`Count` counts the whole text, once it is refused. An octet that is no UTF-8 counts one code point
for each maximal subpart of such octets, so `E2 82` is one and `ED A0 80` is three. `Scan` holds no
length, since it makes nothing and takes time in line with the text. `MinLength` refuses a shorter
text in the same way, and one above 128 needs a `MaxLength` beside it.

A bound or a `MultipleOf` has at most 1,024 digits, and a power of ten of -8,192 to 8,192.

### From 1.0.0

| 1.0.0 | Now |
|---|---|
| `parser.ParseInt64(text)` | `integer.ParseInt64(text)`, of an `IntegerFormat` |
| `parser.ParseBigInt(text)` | `integer.Parse(text)` |
| `parser.ParseDecimal(text)` | `decimal.Parse(text)`, of a `DecimalFormat` |
| `parser.ParseFloat64(text)` | `float.Parse(text)`, of a `FloatFormat` |
| `parser.ParseFloat32(text)` | `float.ParseFloat32(text)`, of a `FloatFormat` under `WidthBinary32`; under `WidthBinary64` it refuses a value no `float32` holds |
| `parser.ParseHexFloat(text)`, `ParseHexFloat32` | `number.ParseHexFloat(float, text)` and `number.ParseHexFloat32(float, text)`, of a `FloatFormat` |
| `number.Parser{}` | `StandardInteger`, `StandardDecimal` and `StandardFloat` |
| `NewParser(grammar, ParserOptions{...})` | `NewIntegerFormat(IntegerOptions{...})` and its like, which take the grammar's options themselves |
| `parser.ParseInt64(string(b))`, which made no copy | `integer.ParseInt64Bytes(b, 0, len(b))` |
| `ConstraintError.Bound`, an `int` | an `int64`, beside `Count` |
| `FormatFloat64(math.Inf(1))`, `+.inf` | `.inf` |

A format of the same options answers as the parser did, but where the hub's rules move an answer,
which `CHANGELOG.md` lists: a special value whole that the format leaves out is refused `NAN` or
`INFINITY` at its start; a float format that reads no infinity refuses a number that rounds to one;
a NaN under a bound is refused `NAN`; and a float's bounds are rounded to the width. To
`ParseHexFloat` a special value whole is `NAN` or `INFINITY`, or `SPECIAL_VALUE` with the switch,
where 1.0.0 gave `CHARACTER`.

### Binding one read and one write

A method value is a function: `f.Parse` of an `IntegerFormat` is a `func(string) (*big.Int,
error)`, `f.ParseRange` a `func(string, int, int) (*big.Int, error)` and `f.Append` a
`func([]byte, *big.Int) ([]byte, error)`. A format has one read of each of those shapes and one
write for each type it answers, so a caller that binds a field's type finds them by signature. A
caller's own type of a rational or a complex number binds through a value function closed over
when the binding is made and `AppendTerms` or `AppendParts`. The test `tie/tie_test.go` binds so.
`ParseHexFloat` and the functions beside it are of the package, and not methods, so that a
`FloatFormat`'s one read of a `float64` is `Parse`.

## Cost

Measured on an Apple M3 Max with Go 1.27.5, by `go test -run '^$' -bench .` and
`testing.AllocsPerRun` (`TestWhatAllocates`):

| Call | Allocations |
|---|---|
| `Valid`, `TryParse` and their forms, of a text refused | none |
| `Parse` of a text refused | the error, once |
| `Valid`, and `ParseInt64`, `ParseUint64` and a float's `Parse`, of a text read, under bounds, a step and a size | none, of a value of 64 bits or fewer, but `ParseHexFloat` and its forms under a step |
| `ParseHexFloat` and its forms, of a text read, under bounds and a size | none |
| `ParseHexFloat` and its forms, under a step | what `math/big` makes to judge the step, whatever the value: 4 to 18, by the value, the step, the Go version and the word; `0x1.8p3` under a step of 0.5 makes 12, and 11 on Go 1.26, and 14 and 13 on 386 |
| `Valid` of an integer past 64 bits, or of a decimal of any digits, under no size, bound or step | none |
| `Parse` of a decimal | its digits, once |
| `Parse` of an integer, and of a rational | what `math/big` makes of the `*big.Int` or the `*big.Rat` it answers |
| a float of more than 32 octets, read from octets or with a separator | its digits, once |
| `Valid` and a read of an integer past 64 bits under a size, a bound or a step, 23 digits to 30 | what `math/big` makes to judge it: 5 |
| `Valid` and a read of a decimal or a float of more than 19 digits under a step, or a write of one | what `math/big` makes to judge it: 11 of 23 digits, and 10 on Go 1.26 |
| `Writable` and its like, of a decimal, a float, a complex number and a `DecimalWriter`, and `Append` into a buffer that holds what it writes | none, of a step of 19 digits or fewer and a value of as many |
| `WritableTerms` and a rational's `Append`, of a term past 64 bits | the text of each term, which counts it: 4, and 2 on 386 |
| a refused write | the error alone |
| a refusal through a caller's refusal | none, but the string it is handed of a read of octets, or of a write's text |

A read of a string made by `string(b)` makes that string on the heap, since the read hands it to
a caller's refusal: a caller who holds octets reads them by `ParseBytes` and its like, which copy
none.

A text refused for its length is counted whole for its error's `Count`, and `Valid` counts it no
further than the bound. Of a text of about 1,000 code points past the default bound, 128:

| Text | `ParseInt64`, refused | `Valid` |
|---|---|---|
| 1,000 octets, ASCII | 0.45 us, and the 48 B of the error | 0.10 us |
| 2,331 octets, characters of 2 to 4 octets | 3.0 us, and the 48 B of the error | 0.07 us |
| 999 octets, ill-formed | 3.1 us, and the 48 B of the error | 0.07 us |

## Requirements

Go 1.26 or later, and one module beside the standard library: `ltr8.io/unicode-units` v1.0.1, which
counts a text's code points against a limit.

## Building

```sh
./scripts/fetch-references.sh    # the conformance suite the tests read, from the hub
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -race -run 'TestAFormatIsSharedByGoroutines' .
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...         # where an int has 32 bits; it runs on x86 alone
```

`go test ./...` asks every case of the hub's suite at the commit the script pins, through the
reader of version 3 of the case format in `hubsuite/`. Its tests of the reader run the hub's own
tool on `python3`, of 3.13 or later.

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

This port is written from the hub's documents: its
[`docs/surface.md`](https://github.com/ltr8-io/ltr8-number/blob/main/docs/surface.md), which
names each question in each language, its
[`docs/differences.md`](https://github.com/ltr8-io/ltr8-number/blob/main/docs/differences.md), and
its conformance suite, whose grammar is in
[`conformance/cases/README.md`](https://github.com/ltr8-io/ltr8-number/blob/main/conformance/cases/README.md),
and from the standards they name: RFC 8259, C99 and IEEE 754-2019, and YAML 1.2.2.

ltr8-number is written for [TSON](https://tson.io) (Typed Schema Object Notation), whose values
include numbers. It knows nothing of TSON and is useful without it.

## Licence

Copyright (c) 2026, [Litterat Pty Ltd](https://litterat.io).

Apache License 2.0; see [LICENSE](LICENSE).
