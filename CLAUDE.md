# ltr8-number-go — a number's text and its value

A Go package, `number`, that reads a number's text in full and gives its exact value, and writes
one that it reads back: RFC 8259's `number`, and the forms other standards define.

`grammar.go` holds the options of a grammar and its reads, `scanner.go` the rules, a method each,
and `form.go` what they read and its values. `format.go` holds what every format shares,
`accessors.go` what each answers of its options, and `reads.go` the three forms of each read, which
`refusal.go`'s interfaces refuse. `integer.go`, `decimalformat.go`, `float.go`, `rational.go` and
`complex.go` are the five formats, `writer.go` the decimal writer, and `spell.go` the spelling of a
decimal and a float. `bounds.go` holds the bounds, the step and the size, `value.go` the values a
read makes and judges, `fault.go` a refusal before it is an error, `decimal.go` the exact decimal,
`binary.go` the exact value of a hexadecimal float, and `errors.go` the refusals.

`README.md` is the account a consumer reads.

This repository is the Go port of the ltr8-number project, one library in several languages,
managed from its hub, `../ltr8-number`
([ltr8-io/ltr8-number](https://github.com/ltr8-io/ltr8-number)). The hub holds what every port
shares:

- the issues, for every port: this repository takes none and keeps no list of outstanding work;
- `conformance/` — the suite that says the ports agree;
- `docs/surface.md` — each question's name in each language;
- `docs/differences.md` — the differences that are deliberate;
- `docs/releasing.md` — the rules every release keeps.

Five rules are the project's:

- **No port is the reference.** Where two ports differ is settled by the standard that defines
  the form, and never by what another port answers. What the hub does not answer is asked there.
- **The value's type is the language's, where it has one**: `int64`, `uint64`, `float64`,
  `float32`, `*big.Int` and `*big.Rat`. Go has none for an exact decimal, so `Decimal` is this
  package's own, and none for a complex number of exact parts, so a complex format reads its parts.
  The package reads the text itself, and uses the standard library's parsers only to make a value of
  text it has already judged.
- **A read refuses with a typed error** that carries a stable reason and an index, or the option
  broken. They are the contract between ports; the message is this port's own. No read panics,
  and no write, but of a zero format.
- **A change starts from an issue at the hub**, which a commit and a pull request name as
  `Refs ltr8-io/ltr8-number#N` and never close: an issue that names ports is closed at the hub, when
  its fix is released in every port it names. No issue is opened here, and no pull request is
  taken from outside the project (`CONTRIBUTING.md`): a change is made in every port at once.
- **The `MAJOR.MINOR` is the project's**, the same in every port, and the patch is this port's own.
  No file of the build holds this module's version: a Go module's version is its tag, and the
  owner agrees one first.

## Build

**This list is the CI job, in order** (`.github/workflows/ci.yml`).

```bash
./scripts/fetch-references.sh      # the hub's suite, at its pinned commit
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -race -run 'TestAFormatIsSharedByGoroutines' .
go test -run '^$' -fuzz FuzzRead -fuzztime 30s -fuzzminimizetime 10x .
GOARCH=386 go test ./...           # where an int has 32 bits; it runs on x86 alone
```

CI runs the job on Go 1.26.0, the oldest `go.mod` admits, and on the newest 1.27.
`GOTOOLCHAIN=go1.26.0 go test ./...` runs another Go than the one installed.

The suite is pinned by its commit in `scripts/fetch-references.sh`, which writes it to the
checkout's `PIN`, and moving it is a change like any other. **A suite that is not fetched fails the
tests**, and is never skipped. The reader's plants run the hub's own tool on `python3`, or on the
Python that `LTR8_HUB_TOOLS_PYTHON` names, of 3.13 or later; a tool that fails fails the test.
`LTR8_HUB_NUMBER` names another checkout of the hub, so that this port is tested on a change to the
suite before the pin moves. `go test -bench .` times a read of each kind.

A text that the fuzzing finds at fault is written to `testdata/fuzz/`, and is committed with the
fix: every test run reads it from then on.

## A change

All work goes through a pull request: a branch off `main`, a pull request against `main`, and
nothing committed to `main` directly. A commit to a branch waits for nothing. A pull request of code
is reviewed by someone who did not write it. Whoever writes a change does not merge it.

Before a pull request, run these and report the results:

1. **The CI job, every step and in its order** (Build), on both versions of Go. Count the tests
   that ran, and the suite's cases.
2. **A fix's test fails without the fix.** Undo the change in the working tree, run the new test,
   watch it fail, restore.
3. **Comments in every edited file say why, never what** (Conventions).
4. **`README.md` and `CHANGELOG.md` say what the library now does**, where a caller can see the
   change.
5. **Each invariant below still names the test that holds it.**
6. **A change to the surface** is a change to the hub's `docs/surface.md` too.

A commit ends with `Refs ltr8-io/ltr8-number#N`, where the hub has an issue, then the co-author
line. CI is matched to the head commit: `gh run list --commit "$(git rev-parse HEAD)"`.

## Releasing

A release waits for the owner's word, and the tag is the release: in Go a tag `vX.Y.Z` is public and
lasting the moment it is pushed, there is no registry to hold it for a review, and Go's module proxy
keeps for good the first copy it is asked for. So no tag is made here before that word. A minor or
major version is tagged only when every port of the project is ready to release it; a patch when
this port is ready itself.

1. A pull request, `release/<version>`, gives `CHANGELOG.md`'s `## Unreleased` section its version
   and day, and takes from the README that nothing is released, with the `go get ltr8.io/number`
   line in its place. No file of the build changes, since no file of the build holds the version.
   Nothing in it can be mended after the tag, the day among it.
2. It is merged, and CI is green for its merge commit on `main`, matched by SHA:
   `gh run list --commit <sha>`.
3. On the owner's word, that commit is tagged `v<version>`, and pushing the tag is the owner's own
   act. A tag is never moved or used again.
4. After the tag, the proxy is asked once, `GOPROXY=proxy.golang.org go list -m
   ltr8.io/number@v<version>`, which lists the version and brings it to pkg.go.dev.
   `docs/port-setup.md` of ltr8-io-standards, under Go, Release, lists the rest.

## Conventions

- One dependency, `ltr8.io/unicode-units` v1.0.1, and none for the tests. No `unsafe`, but in a
  test that compares a string's data (`TestWhatARefusalIsHanded`).
- **A comment says why, never what.** Present tense, current contract: no dates, no "used to", no
  "no longer". An edit deletes the comments it makes untrue. A doc comment of the public surface is
  the one place a comment says what.
- A behaviour is pinned by a test that asserts results exactly.
- No literal control, BOM, NEL, LS or PS character in source or tests: an escape.
- Prose wraps at 100 columns, tables and URLs apart.

## Invariants

Each is easy to break silently; the test that holds it is named.

- **Every case of the hub's suite runs and passes** (`TestTheSuitePasses`), but the seven of a lone
  surrogate and the fourteen of `exponent_past_int32`, which are skipped by declaration, and the
  eight of a grammar's digit bound or length of 0, which are allowed differences and judged both
  ways (`TestAnAllowedDifferenceIsJudgedBothWays`). Every case of `hex-float` and `hex-float32` is
  asked of `ParseHexFloat` and its forms, and every case of `hex-float32` of `ParseHexFloat32`. The
  port declares that it lacks `lone_surrogates`: its text is bytes, and a lone surrogate has none.
  The three that look like one are no UTF-8, and are refused as any such are
  (`TestBytesThatAreNoUTF8`). The suite is asked by the reader of case format version 3 in
  `hubsuite/`, of package `hubsuite_test`, of tests alone. Its `adapter_test.go` is the one file of
  it that names this library: it states the library as the reader asks it, and the figures of the
  run at the pin, each entry point's questions exactly. Every other file of `hubsuite/` is the same
  in every Go port of the family, and names no library (`TestTheSharedFilesNameNoLibrary`). The
  figures are those a count of the case files makes (`TestTheFiguresAreCountedFromTheCases`), and a
  run is held to them exactly (`TestTheFiguresOfTheAdapterAreHeld`), so a change of the pin changes
  them. The suite is at its pin, and a checkout at another commit or of none is a fault, never a
  skip (`TestACheckoutAtAnotherCommitOrNoneIsAFault`). The shared `TestMain` refuses a `-run` or a
  `-skip` that leaves out `TestTheSuitePasses`, so that one test is run beside it, as
  `go test -run 'TestTheSuitePasses|TestName' ./hubsuite/`.
- **A `MaxLength` or a digit bound of 0 of `GrammarOptions` is one not set**, where the hub's suite
  refuses it, in the hub's `docs/differences.md`. A format's options are pointers, and refuse a 0
  as every port does (`TestTheSuitePasses`).
- **The scanner is the hub's ABNF, a method a rule, and takes a byte only where some text has it
  there.** Where it stops is then a refusal's index. `TestShortTexts` and
  `TestRandomTextsAgainstTheABNF` read the ABNF a second way, as regular expressions, and ask both.
- **A length counts code points** (`TestLengthIsCodePoints`,
  `TestTheDefaultAndTheUpperBoundAreInCodePoints`, `TestIndexAndCountAreInTheirUnits`), by
  ltr8-unicode-units, and each maximal subpart of ill-formed UTF-8 counts one. A text of more than
  four times the limit in octets is refused unread, and one of no more octets than the limit is not
  counted (`longer` and `shorter`, `grammar.go`). A refusal's count counts the whole text once it
  is refused.
- **A refusal holds nothing of the text** (`TestARefusalHoldsNothingOfTheText`): its message states
  the reason, the index and the limit, and its fields are the same. A caller's refusal is handed the
  very string read, or of octets a string of them to the range's end, and a write's the text spelt
  and never the value (`TestWhatARefusalIsHanded`). One that answers nil panics
  (`TestARefusalThatAnswersNilPanics`).
- **No read does work in proportion to an exponent.** A value is compared, and its step judged, on
  its digits and its power of ten, and the digits are counted before a zero is written out
  (`TestNoTextIsCostly`, `TestIntegersAreHeldToTheirDigits`, `TestAFarExponentCostsNothing`). An
  exponent is capped only far past every bound and its digits (`TestFarExponentsUnderABound`). A
  hexadecimal float is judged in powers of two, and is never made a `Decimal`
  (`TestFarBinaryExponentsUnderABound`).
- **A refusal of a read is a `ParserError`, one of a syntax, a constraint and a limit**
  (`TestAParserErrorIsOneOfThree`, `TestErrorsSayWhatIsWrong`).
- **An exact decimal's size is its exponent, and an integer's is its digits written out.** A
  `Decimal` read holds the power of ten of a non-zero value's leading digit to decimal128's,
  subnormals included, -6176 to 6144, as `LimitExponent`, a `*LimitError` which no
  option moves. It is judged from the digits and the exponent before the value is made, after the
  length and the form and before the bounds (`TestDecimalExponentEnds`,
  `TestDecimalExponentIsJudgedInOrder`). A zero is read with an exponent of -6176 to 0. A
  `*big.Int` read keeps `MaxLength` on its digits written out, counted before a zero is written
  out, and a form holds the limit of the grammar that read it for that
  (`TestIntegersAreHeldToTheirDigits`).
- **No text panics**, and every read of a text agrees with the others (`FuzzRead`). No value a
  write is handed panics, a nil and a zero value among them (`TestWhatAWriteIsHandedIsNotTrusted`).
- **A step judges the exact value of the text, and a float's bounds the float**, rounded once to
  the width when the format is made (`TestTheSuitePasses`, `TestBoundsAgainstMathBig`,
  `TestHexFloatsUnderABoundAgainstMathBig`).
- **A read rounds once**, to a `float64` or a `float32`. `strconv` rounds a decimal and a
  hexadecimal float, and `math/big` an integer of a base past 64 bits; one within them is cut to
  53 bits and a sticky bit before it is made a `float32`, since 386 rounds that conversion twice
  (`TestFloatsAgainstTheStandardLibrary`, `TestHexFloatsAgainstMathBig`,
  `TestBasedIntegersAreRoundedOnce`, `TestAnIntegerIsRoundedToAFloat32Once`). The NaN is the hub's, which
  `math.NaN` is not. An overflow is judged before `strconv` is asked, since its error is made on the
  heap (`TestAnOverflowIsJudgedAsStrconvJudgesIt`).
- **A float format reads an infinity only where it reads `.inf`**, and otherwise refuses one as
  `RefuseOverflow`, and `ParseHexFloat` refuses one under every option (`TestTheSuitePasses`,
  `TestFloatsAgainstTheStandardLibrary`, `TestAHexadecimalFloatIsReadByARead`). Every float
  format writes a number, whatever its switches, so that its read reads it back. A form has no
  options, so its `Float64` never does, and no case of the hub asks that
  (`TestAFormPastTheGreatestFloat`).
- **A `Decimal` never changes, and no `*big.Int` is shared** with a caller, in or out
  (`TestNothingIsShared`, `TestNothingOfTheCallersIsKept`).
- **What a format writes it reads back, and it refuses what its read would refuse of that text**
  (`TestTheSuitePasses`). A refused write answers `dst` as given, and writes nothing past its length
  (`TestARefusedWriteLeavesDstAsItIs`). A check answers as its write does
  (`TestTheChecksAnswerAsTheReadsAndWrites`). Terms whose denominator is not above zero are refused
  as the read of their text refuses them (`TestWhatAWriteIsHandedIsNotTrusted`).
- **A size of a decimal and of a float is judged where the format is made, and read as with none**,
  a float's bounds as they round (`TestADecimalAndAFloatTakeASize`, `TestTheSuitePasses`).
- **A `DecimalWriter` refuses a text past 2^29 - 24 code points before building it**, by a plain
  error of no refusal type of the library, since no option moves the figure
  (`TestADecimalWriterRefusesATextPastItsLimit`).
- **A `FloatFormat` has one read of each shape for a type**: `ParseHexFloat` and its forms are
  functions of the package, and not methods, so that a caller who binds by signature finds `Parse`
  (`TestNoTwoReadsShareAShape`, `tie/tie_test.go`).
- **A `Decimal` is written to a JSON number of the same digits and power of ten**, which reads back
  to them where it is within a read's limits, 1,024 code points and decimal128's exponents
  (`TestDecimalJSON`, `TestDecimalsAgainstMathBig`). One past them is written and not read back
  (`TestNotEveryDecimalReadsBack`). What is written is seen in every caller's documents, so a change
  of it breaks them.
- **A `Decimal` is read from text by RFC 8259's form alone**, whatever calls it
  (`TestDecimalFromText`).
- **`Grammar`, `Form`, `Decimal` and the formats cannot be compared with `==`**, since two that
  behave alike may differ in their fields (`TestWhatCannotBeCompared`). A format is used by its
  pointer, and two made apart are two (`TestTwoFormatsOfTheSameOptions`).
- **A format never changes**, and many goroutines use one at once
  (`TestAFormatIsSharedByGoroutines`, run with `-race`). Its zero value panics, naming its
  constructor (`TestTheZeroFormatPanics`).
- **No two reads or writes of a format share a shape for one type** (`TestNoTwoReadsShareAShape`),
  so a caller binds by signature (`tie/tie_test.go`).
- **What allocates is the README's table** (`TestWhatAllocates`, `TestReadsOfBytesAllocateNothing`):
  `Valid`, a refused `TryParse` and the checks make nothing of a value of 64 bits, and a refused
  `Parse` its error. A step of 19 digits or fewer is judged in 64 bits, as `math/big` would judge it
  (`TestAStepIsJudgedIn64BitsAsThroughMathBig`); a value past them that a size, a bound or a step
  judges is built, and a rational's term past 64 bits is counted by its text.
- **No error and no value holds the text**, so an error is safe to log and a value keeps no
  document alive (`TestAValueKeepsNoText`).
- **The zero value of each type is of use**, or refuses as the empty text does, but a format's,
  which panics (`TestZeroValues`).
- **The README's examples are the example tests** (`TestReadmeExamplesAreRun`).
