# ltr8-number-go — a number's text and its value

A Go package, `number`, that reads a number's text in full and gives its exact value: RFC 8259's
`number`, and the forms other standards define.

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
- **The value's type is the language's, where it has one**: `int64`, `float64`, `float32`,
  `*big.Int` and `*big.Rat`. Go has none for an exact decimal, so `Decimal` is this package's own.
  The package reads the text itself, and uses the standard library's parsers only to make a value of
  text it has already judged.
- **A read refuses with a typed error** that carries a stable reason and an index, or the option
  broken. They are the contract between ports; the message is this port's own. No read panics.
- **A change starts from an issue at the hub**, which a commit and a pull request name as
  `Refs ltr8-io/ltr8-number#N` and never close: an issue that names ports is closed at the hub, when
  its fix is released in every port it names. No issue is opened here, and no pull request is
  taken from outside the project (`CONTRIBUTING.md`): a change is made in every port at once.
- **The version is the project's**, the same in every port. No file here holds one: a Go module's
  version is its tag, and the owner agrees one first.

## Build

**This list is the CI job, in order** (`.github/workflows/ci.yml`).

```bash
./scripts/fetch-references.sh      # the hub's suite, at its pinned commit
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test -race ./...
GOARCH=386 go test ./...           # where an int has 32 bits; it runs on x86 alone
```

CI runs the job on Go 1.26.0, the oldest `go.mod` admits, and on the newest 1.27.
`GOTOOLCHAIN=go1.26.0 go test ./...` runs another Go than the one installed.

The suite is pinned by its commit in `scripts/fetch-references.sh`, and moving it is a change like
any other.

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

A release waits for the owner's word. **A tag `vX.Y.Z` is the release**: there is no registry to
hold it for a review, and Go's module proxy keeps for good the first copy it is asked for. So no tag
is made here before that word, and nothing asks the proxy or pkg.go.dev for this module: no
`go get`, `go install` or `go list -m` of its path. The steps are not written yet.

## Conventions

- No dependency, for the tests too. No `unsafe`.
- **A comment says why, never what.** Present tense, current contract: no dates, no "used to", no
  "no longer". An edit deletes the comments it makes untrue. A doc comment of the public surface is
  the one place a comment says what.
- A behaviour is pinned by a test that asserts results exactly.
- No literal control, BOM, NEL, LS or PS character in source or tests: an escape.
- Prose wraps at 100 columns, tables and URLs apart.

## Invariants

Each is easy to break silently; the test that holds it is named.

None yet: there is no code to hold one.
