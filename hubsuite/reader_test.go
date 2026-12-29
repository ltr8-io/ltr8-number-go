package hubsuite_test

// This file is one of the shared files of the reader, the same bytes in every Go port of the
// family: cases_test.go, reader_test.go, judge_test.go, run_test.go, hub_test.go, madeup_test.go
// and own_test.go. Each port adds adapter_test.go, the one file that names its library, whose
// portAdapter states the library as the reader asks it (adapter.md of the reader's notes is the
// list of what it states). The files are of package hubsuite_test, of tests alone: the module
// gains no exported name and no dependency, and nothing a caller compiles.

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

// The shared files, which hold no word of a library (TestTheSharedFilesNameNoLibrary).
var sharedFiles = []string{"cases_test.go", "reader_test.go", "judge_test.go", "run_test.go",
	"hub_test.go", "madeup_test.go", "own_test.go"}

// ── what an adapter states ──────────────────────────────────────────────────────────────────

// A Kind is the kind of a refusal: the contract's three, and a write the form cannot spell.
type Kind string

const (
	KindSyntax     Kind = "syntax"
	KindConstraint Kind = "constraint"
	KindLimit      Kind = "limit"
	KindUnwritable Kind = "unwritable"
)

var kinds = []Kind{KindSyntax, KindConstraint, KindLimit, KindUnwritable}

// A Shape says whether a JSON value is of the shape an option or a value takes.
type Shape func(v any) bool

// A Listing is what a hub's README lists of one format, as the adapter states it; the reader
// holds it to the README's tables both ways.
type Listing struct {
	// Each option a case of the format may set, with the shape of its value.
	Options map[string]Shape
	// Each reason a read refuses for, and whether a case of it states an index.
	Reasons map[string]bool
	// Each constraint a refusal may name: options, and rules no option sets.
	Constraints []string
	// The shape of accepted and of value.
	Value Shape
	// The options that hold a default where a case does not set them.
	Defaults []string
	// The options in force by a rule where a case does not set them, as a boolean constraint of
	// some forms, each with its rule: a refusal for one is in force, and holds no figure.
	InForce map[string]string
	// Whether an accepted case holds written; whether a case may hold a value; whether the
	// format reads no text at all.
	Writes, WritesValue, NoText bool
	// The constraints on the text, judged whether or not it is of the format; the lengths of two
	// units; the lengths that count the value alone.
	TextConstraints, TwoUnitLengths, ValueLengths []string
	// Whether the format's value is its text as given, written by the write of a text alone; and
	// whether it answers only whether a text is of it.
	WritesByText, AnswersWhether bool
	// What the README's tables give the format, each held to its table both ways.
	WriterReasons, WriterOptions, Limits []string
	DigitBounds                          map[string]string
	ExactBounds, Unbroken                []string
}

// A ReadKind is how a read answers: Raising answers (V, error), Quiet (V, bool), Whether a bool,
// and Plain a V alone, of a format that refuses nothing.
type ReadKind int

const (
	Raising ReadKind = iota
	Quiet
	Whether
	Plain
)

// Calls is what a value function the reader hands a read was handed, a slice a call.
type Calls struct{ Of [][]any }

// A Form is a form a read takes a text in: a string, a range of a string, or a range of a []byte.
type Form int

const (
	FormString Form = iota
	FormRange
	FormBytes
)

// The forms by the names of the run's notes, and by the suffix a method of the form adds.
var (
	formNames    = [3]string{"a string", "a range of a string", "a range of octets"}
	formSuffixes = [3]string{"", "Range", "Bytes"}
)

// A Read is one read of a format: a method of the format by its name, whose forms of a range of
// a string and of a []byte add "Range" and "Bytes" to it; or a function of the package, given as
// its forms, the format its first argument where the library has one.
type Read struct {
	Name string
	// The function's forms: of a string, of a range of one, and of a range of a []byte; a form
	// not given is not asked.
	Func [3]any
	// The name of each form of a function named otherwise than Name and the form's suffix, as the
	// pair CodePointsInString and CodePoints: the form is asked, tallied and held by it. "" where
	// the form's name is Name and its suffix.
	Named [3]string
	// Whether the function's form of a []byte takes the octets alone, and no range.
	BytesAlone bool
	Kind       ReadKind
	// The arguments after the text and the range that the case's options make, where the read
	// takes its options so.
	Options func(options map[string]any) []any
	// The arguments after the text and the range, made for each call: a value function that
	// records into the reader's Calls.
	Extra func(calls *Calls) []any
	// The forms of a method of the format, each stated by its own; all three where nil. A
	// function's forms are those Func gives. A form the read has not is asked of no case, and the
	// run's notes list it under NOT HELD by its name.
	Forms []Form
	// The read's answer as a case states it, given what the value function was handed; the
	// format's Fields of it by default.
	Answer func(v any, calls *Calls) (any, error)
	// What a case's accepted asks of Answer, given the case's text.
	Expected func(accepted any, text string) any
	// Of a read that is a method of another type of the library, given in Func as a method
	// expression (Grammar.ParseRational): its receiver, made of the case's format, which Func is
	// called with in the format's place.
	Receiver func(format any) any
	// Of a read whose Receiver takes no caller's refusal, why: the read is then asked of the format
	// made with the reader's caller refusals for the library's own refusal, and a caller's refusal
	// it hands is a fault.
	NoCaller string
}

// A Write is one write of a format, by the name of its method, and its check; or a function of
// the package, or a method expression of the value's type, in Func.
type Write struct {
	Name string
	// The arguments after dst, of the value as a case states it and as the port holds it; false
	// where the write's type cannot hold the value exactly, which is then no question of it. Of a
	// method expression, the receiver is the first.
	Args  func(fields, held any) ([]any, bool)
	Check string
	// The function in place of a method of the format, called with the format first where the
	// format has a factory and the function's first parameter takes it, then Args, and no
	// destination: a function of the value alone is called with Args alone. Its first result is
	// the text written, a string or a []byte, and its last an error. It takes no check; the holds
	// of a destination are listed under NOT HELD by name.
	Func any
}

// A WriteText is the write of a text as given, and its check.
type WriteText struct{ Name, Check string }

// A Difference is a case the port answers otherwise, on purpose: why, the hub's words that allow
// it, and the port's answer in the case's terms: refused, accepted with written, or written.
type Difference struct {
	Why   string
	Gives map[string]any
}

// A PortRefusal is the library's refusal, or the reader's caller refusal, as the reader holds it.
type PortRefusal struct {
	Kind Kind
	// The reason, or the constraint or the limit as the port names it, in its own casing.
	Name string
	// The index in the port's units of what it was given; -1 where it names none.
	Index int
	// A length's count, or -1, the absent figure, where it carries none.
	Count int64
	// The figure the length or the limit was held to, where it carries one; nil where none.
	Bound any
	// Which of the reader's caller refusals made it, "read" or "write"; "" where the library's.
	Caller string
	// What the library handed the caller refusal, by the names of the interface's parameters,
	// and the method it called.
	Handed map[string]any
	Method string
}

// A FormatAdapter is what one format of a library gives the reader.
type FormatAdapter struct {
	Listing Listing
	// The package's function that makes the format of an options value, NewXFormat; and the
	// options value of a case's options, or of nil, with the reader's caller refusals where
	// callers is not nil. An error is a case's options the adapter cannot state. A library of
	// plain functions has no factory: each read is a function of the package, of no format.
	Factory any
	Options func(options map[string]any, callers *Callers) (any, error)
	// The package's variable of the format of no option, and its value.
	StandardName string
	Standard     any
	Reads        []Read
	Writes       []Write
	WriteText    *WriteText
	// The interfaces of the caller's refusals of a read and of a write, nil where the format
	// takes none; and a value of the adapter's type of each that hands the reader's Caller each
	// call, made of it.
	Refusals [2]reflect.Type
	Callers  func(read, write *Caller) (any, any)
	// The caller refusal's answer, read from its method and what it was handed by name.
	Handed func(method string, handed map[string]any) PortRefusal
	// The type of the library's refusal of each kind, exactly.
	RefusalTypes map[Kind]reflect.Type
	// The type of the refusal of options the factory answers, exactly.
	OptionsRefusal reflect.Type
	// The types of the refusals of options the adapter's Options answers, each exactly, where the
	// library refuses options at a step before the factory (a profile refused where it is made):
	// such a refusal is the case's refusal of options, as the factory's is. A panic is none.
	StepRefusals []reflect.Type
	// The port's value of a case's value, and the value read as a case states one; an error is
	// what the port's type cannot hold.
	Value  func(fields any) (any, error)
	Fields func(v any) (any, error)
	// Fields in place of Fields, where it reads the value by the library's accessors: each is
	// called through the Asker (ask.Call(datetime.Date.Year, d)), so that it is asked, counted in
	// Counts by its name, and needs no SetAside. One of Fields and FieldsAsk is stated.
	FieldsAsk func(v any, ask *Asker) (any, error)
	// The port's value of a case's accepted as a read of it must give it, made without a read,
	// where accepted is not of the shape value takes. Value where nil.
	AcceptedValue func(accepted any) (any, error)
	// Of each writer's reason the port gives by its limit refusal: the limit's name.
	WriterLimits map[string]string
	// The writer's reasons the port gives by its syntax refusal, of the type its reads refuse
	// with, where the hub's docs/surface.md names that type for the write; each by its name.
	WriterSyntax []string
	// The read whose answer is the value written; the first raising read by default.
	ValueRead string
	// The options of a read again, once each that names a constraint on the value is left out.
	ReadAgain func(map[string]any) map[string]any
	// The surroundings of a range (aroundFaults): of a string, octets of no UTF-8 and characters
	// past U+FFFF; of octets, octets never found in UTF-8 at each edge; and characters the format
	// reads, which a read that strays past the range takes in.
	Around       [2]string
	AroundOctets [2][]byte
	Continues    [2]string
	// Whether a case's text is asked in a range; every one where nil.
	RangedCase func(*Case) bool
	// The run of digits an option bounds in a text written, given the case's options; and the
	// figure an option holds by default.
	DigitRun      func(option, text string, options map[string]any) (int64, bool)
	OptionDefault func(option string) (int64, bool)
	// The port's value of an option's figure: of the option as the case sets it, or of its
	// default where the case does not, as the library's refusal holds it and as a caller's
	// refusal is handed it; false where the adapter states none. The bound of a refusal for an
	// option on the value, and of a refusal for a reason of a digit bound, is held to it. Where it
	// is nil or false, an integer option is held as the case sets it or as OptionDefault gives
	// it, and any other is listed under NOT HELD.
	Figure func(option string, c *Case) (any, bool)
	// The parts of a case's input a refusal must not hold whatever their length: each, where the
	// input holds it, is moved to other characters of its kind, the text read again, and where
	// the refusal is the same, its words must be too. A run of three code points of the input is
	// held without it; a shorter one of printable ASCII is held only by it.
	HiddenParts func(c *Case) []string
	// What else a case asks of the library, each difference a line, asked through the Asker;
	// and the names of what it asks.
	More         func(c *Case, ask *Asker) []string
	MoreRequired func(c *Case) []string
	// The strings of a value written that are text a caller gave; every string by default. The
	// others are set aside, each of the class Aside states.
	ValueTexts func(c *Case, fields any) []string
	Aside      *Aside
	// The text a write of the value would write where the library will not.
	Spelling func(c *Case, fields any) (string, bool)
	// Why no write is asked of a value, where none is: a host type that holds less, named.
	Unwritten func(c *Case) string
	// The exported methods of the format no question asks, each with why.
	Unasked map[string]string
	// Of each write whose Args declines a value, by its name, the one cause it declines for: a
	// fraction a count of seconds cannot hold, a NaN's payload a conversion changes. A value Args
	// declines that is not of the cause is a fault, and so is one of the cause it writes; the
	// notes list each cause with its count.
	Declines map[string]Decline
	// Of each read and write that is under no option, by its name, why: a function of the value
	// alone (AddrText(netip.Addr)). Where a case sets options, it is held to the answer of the
	// standard format, made of no option, and not to the case's, and an answer that changes with
	// the options is a fault.
	UnderNoOption map[string]string
}

// A Decline is the cause a write declines a value for: in words, and as a test of the value as a
// case states it and as the port holds it.
type Decline struct {
	Why string
	Of  func(fields, held any) bool
}

// An Aside is the class of the strings of a value written that are no text of a caller.
type Aside struct {
	What string
	Of   func(string) bool
}

// Counts is what a suite comes to at the pin: the cases judged, those each declaration skips,
// and how many times over the suite the reader asks each entry point.
type Counts struct {
	Run     int
	Skipped map[string]int
	Asked   map[string]int
}

// A Section is what the adapter asks of a section of the README the reader does not read by its
// heading: each question by its name with the times the suite asks it, or why it asks nothing.
// The reader names apart a section whose tables of names it reads and holds to the listing.
type Section struct {
	Asks map[string]int
	Why  string
}

// An Adapter is a library as the reader asks it.
type Adapter struct {
	// The hub's name, and the commit of the hub the figures are of, in full.
	Hub, Pin string
	// The repository's root, and where under it the fetch writes the hub's conformance/ and PIN.
	Root, Fetched string
	// The fetch's script, which states the pin it fetches as HUB_PIN.
	Script  string
	Formats map[string]*FormatAdapter
	Counts  Counts
	// The library's directory, or its one file, whose exported functions and variables are asked
	// or set aside, each with why.
	Source   string
	SetAside map[string]string
	// The accessors the formats' FieldsAsk asks through the Asker, as Type.Method: each is asked,
	// held by the run's figures, and by no count of the cases.
	FieldsAsks []string
	// The library's refusal read: its kind, name, index, count and bound; false of what is no
	// refusal of the library.
	Refusal func(err error) (PortRefusal, bool)
	// The capabilities the port lacks, each with why; what marks each capability of the hub's own.
	Declared    map[string]string
	Own         map[string]func(*Case) bool
	Differences map[string]Difference
	// The figures a limit refusal carries, by the format, the limit, and the case.
	LimitBounds func(format, limit string, c *Case) []int64
	// The names of the listing no table of the README states, keyed "kind name", each with the
	// heading of the section whose prose names it.
	Untabled map[string]string
	// Of each format, the reasons, constraints and limits no case of it states, each with why.
	Uncased map[string]map[string]string
	// Each section of the README outside the contract the reader does not read by its heading;
	// one whose tables of names the reader reads may be left out.
	Sections map[string]Section
	// Of each type of the library's refusal, the types of its refusals it may hold inside it, which
	// errors.Unwrap gives; each is held as the refusal is. Any other error inside one is a fault.
	Wraps map[reflect.Type][]reflect.Type
	// Of a type of format that serves several of the hub's formats, each exported method it has by
	// the formats it serves: one is asked of those formats alone, and is set aside of the others
	// by this, with no Unasked of it. A method of no format is in each format's Unasked.
	Members map[reflect.Type]map[string][]string
}

// variable is the environment's name of a checkout of the hub to read in place of the fetch's.
func (a *Adapter) variable() string {
	name := strings.TrimPrefix(a.Hub, "ltr8-")
	return "LTR8_HUB_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// ── the caller's refusals ───────────────────────────────────────────────────────────────────

// A Caller is the reader's caller refusal of one side, which the adapter's type of each
// interface hands each call by the method's name and its arguments in order.
type Caller struct {
	side   string
	iface  reflect.Type
	params map[string][]string
	called *[]string
}

// CallerRefused is what the reader's caller refusal answers: the side, the method, and what it
// was handed by the names of the interface's parameters.
type CallerRefused struct {
	Side, Method string
	Handed       map[string]any
	fault        string
}

func (e *CallerRefused) Error() string { return "the reader's " + e.Side + " " + e.Method }

// Call is the reader's answer to one call of a caller refusal: a *CallerRefused of what it was
// handed, held to the interface's method, its count and the types of its arguments.
func (c *Caller) Call(method string, args ...any) error {
	*c.called = append(*c.called, c.side+" "+method)
	out := &CallerRefused{Side: c.side, Method: method, Handed: map[string]any{}}
	m, ok := c.iface.MethodByName(method)
	params := c.params[method]
	switch {
	case !ok:
		out.fault = fmt.Sprintf("the adapter's %s refusal calls %s, no method of %s", c.side, method, c.iface)
	case m.Type.NumIn() != len(args) || len(params) != len(args):
		out.fault = fmt.Sprintf("%s was handed %d arguments, not %d", method, len(args), m.Type.NumIn())
	default:
		for i, arg := range args {
			if arg != nil && reflect.TypeOf(arg) != m.Type.In(i) {
				out.fault = fmt.Sprintf("%s was handed a %T as %s, not a %s", method, arg, params[i], m.Type.In(i))
			}
			out.Handed[params[i]] = arg
		}
	}
	return out
}

// Callers is the reader's caller refusals of a format, of a read and of a write: the adapter's
// values of the format's interfaces, made of the reader's Callers.
type Callers struct{ Read, Write any }

// interfaceParams is the names of each method's parameters of an interface the library declares,
// read from its source; the reader keys what a caller refusal is handed by them.
func interfaceParams(source string, iface reflect.Type) (map[string][]string, error) {
	files, err := sourceFiles(source)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts := spec.(*ast.TypeSpec)
				it, ok := ts.Type.(*ast.InterfaceType)
				if !ok || ts.Name.Name != iface.Name() {
					continue
				}
				out := map[string][]string{}
				for _, m := range it.Methods.List {
					ft, ok := m.Type.(*ast.FuncType)
					if !ok || len(m.Names) != 1 {
						return nil, fmt.Errorf("the interface %s embeds what the reader reads not", iface.Name())
					}
					var names []string
					for _, p := range ft.Params.List {
						if len(p.Names) == 0 {
							return nil, fmt.Errorf("a parameter of %s.%s has no name", iface.Name(), m.Names[0].Name)
						}
						for _, n := range p.Names {
							names = append(names, n.Name)
						}
					}
					out[m.Names[0].Name] = names
				}
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("the library's source declares no interface %s", iface.Name())
}

// sourceFiles is the library's source: the files of a directory but its tests, or one file.
func sourceFiles(dir string) ([]*ast.File, error) {
	fset := token.NewFileSet()
	if strings.HasSuffix(dir, ".go") {
		f, err := parser.ParseFile(fset, dir, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		return []*ast.File{f}, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*ast.File
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// exportedNames is the exported functions and variables the library's source declares at the
// package's level, generic functions by their names.
func exportedNames(dir string) (map[string]bool, error) {
	files, err := sourceFiles(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() {
					out[d.Name.Name] = true
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					for _, n := range spec.(*ast.ValueSpec).Names {
						if n.IsExported() {
							out[n.Name] = true
						}
					}
				}
			}
		}
	}
	return out, nil
}

// funcName is a function's name as its package declares it: no path, no type arguments.
func funcName(fn any) string {
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return ""
	}
	name := runtimeName(v)
	if at := strings.Index(name, "["); at >= 0 {
		name = name[:at]
	}
	return name[strings.LastIndex(name, ".")+1:]
}

func runtimeName(v reflect.Value) string { return runtime.FuncForPC(v.Pointer()).Name() }

func utf8Valid(b []byte) bool { return utf8.Valid(b) }

// firstInvalid is the octet at which b stops being UTF-8.
func firstInvalid(b []byte) int {
	for at := 0; at < len(b); {
		r, size := utf8.DecodeRune(b[at:])
		if r == utf8.RuneError && size <= 1 {
			return at
		}
		at += size
	}
	return len(b)
}

// ── the hub ─────────────────────────────────────────────────────────────────────────────────

// A format is a format as the reader holds a case to it: its listing, and what the README's
// tables add.
type format struct {
	name                                 string
	listing                              Listing
	writerReasons, writerOptions, limits []string
}

func (f *format) textLengths() []string {
	var out []string
	for _, n := range lengthNames {
		if slices.Contains(f.listing.Constraints, n) && !slices.Contains(f.listing.ValueLengths, n) {
			out = append(out, n)
		}
	}
	return out
}

func (f *format) onText(constraint string) bool {
	return slices.Contains(f.listing.TextConstraints, constraint) || slices.Contains(f.textLengths(), constraint)
}

// A plant is what a test of the reader turns off or plants: an entry the reader does not ask, a
// step it does not take, and a wrong answer or wrong arguments in place of the library's.
type plant struct {
	drop            map[string]bool
	skip            map[string]bool
	answer          func(member, tallied string, o outcome) outcome
	args            func(member, tallied string, args []any) []any
	callerAsLibrary bool
}

// A Hub is a hub opened: its README, its suite, and its formats as the adapter lists them.
type Hub struct {
	adapter  *Adapter
	root     string
	readme   *readme
	families []*family
	faults   []string
	formats  map[string]*format
	plant    plant
	partners map[string][]*Case
	tally    *tally
	// What each interface's methods name their parameters, by the interface.
	params map[reflect.Type]map[string][]string
	// How the checkout was held to the pin (checkoutFaults), a note of the run.
	pinHeld string
	// Why the figure of an option was not found, by the last figureOf, for the expected refusal.
	figureNote string
	// Whether a run of a case's text moves its refusal's words, judged and moved (runMoves).
	moved map[string][2]bool
	// Whether a refusal's words are found of another case's text without a run (wordsElsewhere).
	elsewhere map[string]bool
}

func (h *Hub) cases() []*Case {
	var out []*Case
	for _, f := range h.families {
		out = append(out, f.cases...)
	}
	return out
}

// hubRoot is where the hub is read: the checkout the environment names, or the fetch's.
func hubRoot(a *Adapter) string {
	if other := os.Getenv(a.variable()); other != "" {
		return other
	}
	return filepath.Join(a.Root, a.Fetched)
}

func formatsOf(a *Adapter, r *readme) map[string]*format {
	out := map[string]*format{}
	for name, fa := range a.Formats {
		f := &format{name: name, listing: fa.Listing}
		for _, row := range r.writerReasons {
			if slices.Contains(row.formats, name) {
				f.writerReasons = append(f.writerReasons, row.name)
			}
		}
		for _, row := range r.writerOptions {
			if slices.Contains(row.formats, name) {
				f.writerOptions = append(f.writerOptions, row.name)
			}
		}
		for _, row := range r.limits {
			if slices.Contains(row.reads, name) {
				f.limits = append(f.limits, row.refusal)
			}
		}
		out[name] = f
	}
	return out
}

// openHub is the hub at root, or where hubRoot finds it where root is "", read and held: the pin,
// the README and its sections against the adapter's listing, and every file of the suite.
func openHub(a *Adapter, root string) *Hub {
	if root == "" {
		root = hubRoot(a)
	}
	h := &Hub{adapter: a, root: root, formats: map[string]*format{}, tally: newTally(),
		params: map[reflect.Type]map[string][]string{}}
	h.faults = append(h.faults, h.checkoutFaults()...)
	dir := filepath.Join(root, "conformance", "cases")
	data, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		h.faults = append(h.faults, "README.md: there is none")
		return h
	}
	if !utf8Valid(data) {
		h.faults = append(h.faults, fmt.Sprintf("README.md: it is no UTF-8, at the octet %d", firstInvalid(data)))
		return h
	}
	r, faults := readReadme(string(data))
	if faults != nil {
		for _, f := range faults {
			h.faults = append(h.faults, "README.md: "+f)
		}
		return h
	}
	h.readme = r
	h.formats = formatsOf(a, r)
	for _, f := range readmeFaults(r, a, h.formats) {
		h.faults = append(h.faults, "README.md: "+f)
	}
	h.faults = append(h.faults, h.adapterFaults()...)
	h.readSuite(dir)
	h.findPartners()
	h.faults = append(h.faults, h.suiteFaults()...)
	return h
}

// checkoutFaults holds the checkout to the adapter's pin. Its PIN must state the pin; and where it
// is a git checkout, its HEAD must be the pin, and its conformance/ as that commit holds it, with
// no file changed, added or taken away. A checkout that is no git checkout, as a copy is, is held
// by its PIN alone, which the run's notes say; one with no PIN is a fault.
func (h *Hub) checkoutFaults() []string {
	var faults []string
	root, pinned := h.root, h.adapter.Pin
	_, noGit := os.Stat(filepath.Join(root, ".git"))
	// A clone of the hub, which the environment may name, has no PIN, and is held by git alone.
	pin, err := os.ReadFile(filepath.Join(root, "PIN"))
	switch {
	case err != nil && noGit != nil:
		return []string{fmt.Sprintf("the checkout at %s states no commit in PIN and is no git checkout: fetch the suite", root)}
	case err == nil && strings.TrimSpace(string(pin)) != pinned:
		faults = append(faults, fmt.Sprintf("the checkout is at %s, not %s", strings.TrimSpace(string(pin)), pinned))
	}
	if noGit != nil {
		h.pinHeld = "NOT HELD: the checkout is no git checkout, and its PIN alone is held to the pin"
		return faults
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	head, err := git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return append(faults, fmt.Sprintf("git reads no commit of the checkout at %s: %v", root, err))
	}
	if head != pinned {
		faults = append(faults, fmt.Sprintf("the checkout's HEAD is %s, not %s", head, pinned))
	}
	status, err := git("status", "--porcelain", "--untracked-files=all", "--ignored=no", "--", "conformance")
	switch {
	case err != nil:
		faults = append(faults, fmt.Sprintf("git reads no status of the checkout at %s: %v", root, err))
	case status != "":
		faults = append(faults, fmt.Sprintf("the checkout's conformance/ is not as its HEAD holds it: %d paths differ", len(strings.Split(status, "\n"))))
	}
	h.pinHeld = "HELD: the checkout's HEAD is the pin, and its conformance/ is as that commit holds it"
	return faults
}

// adapterFaults is where the adapter departs from the library it states: an interface's
// parameters the source does not name, an entry point the format has not, and the formats'
// methods, asked or set aside, both ways (exportFaults holds the package's names).
func (h *Hub) adapterFaults() []string {
	var faults []string
	a := h.adapter
	for _, name := range sortedKeys(a.Formats) {
		fa := a.Formats[name]
		for _, iface := range fa.Refusals {
			if iface == nil {
				continue
			}
			params, err := interfaceParams(a.Source, iface)
			if err != nil {
				faults = append(faults, err.Error())
				continue
			}
			h.params[iface] = params
		}
		if (fa.Refusals[0] == nil) != (fa.Callers == nil) {
			faults = append(faults, fmt.Sprintf("the adapter of %s states the caller's refusals in part", name))
		}
		for _, r := range fa.Reads {
			for i, fn := range r.Func {
				n := funcName(fn)
				want := r.formName(Form(i))
				if n != want && fn != nil {
					faults = append(faults, fmt.Sprintf("the adapter's read %s of %s gives %s as its form %s", r.Name, name, n, want))
				}
			}
			faults = append(faults, r.formsFaults(name)...)
		}
		for _, w := range fa.Writes {
			if w.Func == nil {
				continue
			}
			if n := funcName(w.Func); n != w.Name {
				faults = append(faults, fmt.Sprintf("the adapter's write %s of %s is the function %q", w.Name, name, n))
			}
			if w.Check != "" {
				faults = append(faults, fmt.Sprintf("the adapter's write %s of %s is a function, and states the check %s, which the reader asks only of a method", w.Name, name, w.Check))
			}
		}
		if fa.Factory == nil {
			for _, r := range fa.Reads {
				if !r.function() {
					faults = append(faults, fmt.Sprintf("the adapter of %s, of no factory, asks %s of no format", name, r.Name))
				}
			}
			methods := slices.ContainsFunc(fa.Writes, func(w Write) bool { return w.Func == nil })
			if methods || fa.WriteText != nil || fa.Refusals[0] != nil {
				faults = append(faults, fmt.Sprintf("the adapter of %s, of no factory, states a write of a format or a caller's refusal", name))
			}
			continue
		}
		made, err := h.makeFormat(fa, nil, nil)
		if err != nil {
			faults = append(faults, fmt.Sprintf("the format %s of no option is no format: %v", name, err))
			continue
		}
		t := reflect.TypeOf(made)
		methods := map[string]bool{}
		for i := range t.NumMethod() {
			methods[t.Method(i).Name] = true
		}
		used := map[string]bool{}
		need := func(member string) {
			used[member] = true
			if !methods[member] {
				faults = append(faults, fmt.Sprintf("the adapter asks %s.%s, which the format has not", name, member))
			}
		}
		for _, r := range fa.Reads {
			if r.function() {
				continue
			}
			for form := range formSuffixes {
				if r.hasForm(Form(form)) {
					need(r.Name + formSuffixes[form])
				}
			}
		}
		for _, w := range fa.Writes {
			if w.Func != nil {
				continue
			}
			need(w.Name)
			if w.Check != "" {
				need(w.Check)
			}
		}
		if fa.WriteText != nil {
			need(fa.WriteText.Name)
			if fa.WriteText.Check != "" {
				need(fa.WriteText.Check)
			}
		}
		members := h.adapter.Members[t]
		for _, m := range sortedKeys(members) {
			for _, f := range members[m] {
				if g, ok := h.adapter.Formats[f]; !ok || g.Factory == nil || reflect.TypeOf(g.Factory).Out(0) != t {
					faults = append(faults, fmt.Sprintf("the adapter's Members of %s state %s of %s, which is no format of that type", t, m, f))
				}
			}
		}
		for _, m := range sortedKeys(methods) {
			if serves, ok := members[m]; ok && !slices.Contains(serves, name) {
				if used[m] {
					faults = append(faults, fmt.Sprintf("the format %s asks %s, which the adapter's Members state of %v alone", name, m, serves))
				}
				if _, ok := fa.Unasked[m]; ok {
					faults = append(faults, fmt.Sprintf("the adapter sets aside %s.%s, which its Members state of %v", name, m, serves))
				}
				continue
			}
			if !used[m] {
				if _, ok := fa.Unasked[m]; !ok {
					faults = append(faults, fmt.Sprintf("the format %s has the method %s, which no question asks and the adapter does not set aside", name, m))
				}
			}
		}
		for _, m := range sortedKeys(fa.Unasked) {
			switch {
			case !methods[m]:
				faults = append(faults, fmt.Sprintf("the adapter sets aside %s.%s, which the format has not", name, m))
			case used[m]:
				faults = append(faults, fmt.Sprintf("the adapter sets aside %s.%s, which a question asks", name, m))
			case fa.Unasked[m] == "":
				faults = append(faults, fmt.Sprintf("the adapter sets aside %s.%s, and not why", name, m))
			}
		}
	}
	return append(faults, h.wrapsFaults()...)
}

// formsFaults is where a read's forms are stated other than as one by one: of a function, which
// Func states; none; a form twice; or no form of the three.
func (r Read) formsFaults(format string) []string {
	var faults []string
	if r.Forms != nil && r.function() {
		faults = append(faults, fmt.Sprintf("the adapter's read %s of %s is a function, and states Forms beside Func", r.Name, format))
	}
	if r.Forms != nil && len(r.Forms) == 0 {
		faults = append(faults, fmt.Sprintf("the adapter's read %s of %s states no form", r.Name, format))
	}
	for i, f := range r.Forms {
		switch {
		case f < FormString || f > FormBytes:
			faults = append(faults, fmt.Sprintf("the adapter's read %s of %s states a form %d, which is none", r.Name, format, f))
		case slices.Contains(r.Forms[:i], f):
			faults = append(faults, fmt.Sprintf("the adapter's read %s of %s states the form %s twice", r.Name, format, formNames[f]))
		}
	}
	return faults
}

// wrapsFaults is where the adapter's statement of what a refusal holds inside it departs: a type
// that is no refusal of a format, and a refusal said to hold none.
func (h *Hub) wrapsFaults() []string {
	var faults []string
	stated := map[reflect.Type]bool{}
	for _, fa := range h.adapter.Formats {
		for _, t := range fa.RefusalTypes {
			stated[t] = true
		}
	}
	keys := make([]reflect.Type, 0, len(h.adapter.Wraps))
	for t := range h.adapter.Wraps {
		keys = append(keys, t)
	}
	slices.SortFunc(keys, func(a, b reflect.Type) int { return strings.Compare(a.String(), b.String()) })
	for _, t := range keys {
		switch {
		case !stated[t]:
			faults = append(faults, fmt.Sprintf("the adapter states what %s holds inside it, and it is no refusal of a format", t))
		case len(h.adapter.Wraps[t]) == 0:
			faults = append(faults, fmt.Sprintf("the adapter states that %s holds nothing inside it", t))
		}
	}
	return faults
}

var (
	errNoOptions = errors.New("the adapter states no options")
	errBeside    = errors.New("the factory answered a format beside its error")
)

// A stepRefusal is a refusal of options the adapter's Options returned, of a type StepRefusals
// states: a step before the factory refused them.
type stepRefusal struct{ err error }

func (s *stepRefusal) Error() string { return s.err.Error() }
func (s *stepRefusal) Unwrap() error { return s.err }

// optionsRefusal says whether an error is a refusal of options the adapter states: the factory's,
// of OptionsRefusal alone, or a step's that Options returned, of a type StepRefusals states.
func (fa *FormatAdapter) optionsRefusal(err error) bool {
	if isPanic(err) {
		return false
	}
	if s, ok := err.(*stepRefusal); ok {
		return slices.Contains(fa.StepRefusals, reflect.TypeOf(s.err))
	}
	return reflect.TypeOf(err) == fa.OptionsRefusal
}

// formName is the name a read's form is asked and tallied by: the name stated in Named, or the
// read's name and the form's suffix.
func (r Read) formName(f Form) string {
	if r.Named[f] != "" {
		return r.Named[f]
	}
	return r.Name + formSuffixes[f]
}

// factoryName is the name a format is asked by: its factory's, or the package's.
func factoryName(fa *FormatAdapter) string {
	if fa.Factory == nil {
		return "the package"
	}
	return funcName(fa.Factory)
}

// makeFormat is the format the adapter's factory makes of a case's options, through the
// package's own function; nil of a library of plain functions.
func (h *Hub) makeFormat(fa *FormatAdapter, options map[string]any, callers *Callers) (any, error) {
	if fa.Factory == nil {
		return nil, nil
	}
	var given any
	var err error
	if p := capture(func() { given, err = fa.Options(options, callers) }); p != nil {
		err = fmt.Errorf("the adapter's Options %w", p)
	}
	if err != nil && !isPanic(err) && slices.Contains(fa.StepRefusals, reflect.TypeOf(err)) {
		return nil, &stepRefusal{err}
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNoOptions, err)
	}
	var out []reflect.Value
	if err := capture(func() { out = reflect.ValueOf(fa.Factory).Call([]reflect.Value{reflect.ValueOf(given)}) }); err != nil {
		return nil, err
	}
	if len(out) != 2 {
		return nil, errors.New("the factory answers no format and error")
	}
	if e, _ := out[1].Interface().(error); e != nil {
		if !out[0].IsZero() {
			return nil, fmt.Errorf("%w: %v", errBeside, e)
		}
		return nil, e
	}
	return out[0].Interface(), nil
}

// readmeFaults is where the README's tables and the adapter's listing part, both ways.
func readmeFaults(r *readme, a *Adapter, formats map[string]*format) []string {
	var faults []string
	for _, row := range r.lengthProse {
		if row.option != "max_length" || (row.ceiling < 0 && row.def < 0) {
			continue
		}
		if !slices.ContainsFunc(r.lengths, func(l lengthRow) bool {
			return (row.def < 0 || l.def == row.def) && (row.ceiling < 0 || l.ceiling == row.ceiling)
		}) {
			faults = append(faults, fmt.Sprintf("its table of %s under %s gives the default %d and the bound %d, which no row of its lengths gives", row.option, row.heading, row.def, row.ceiling))
		}
	}
	known := func(name, heading string) *format {
		f := formats[name]
		if f == nil {
			faults = append(faults, fmt.Sprintf("its table %s names the format %s, which the adapter lacks", heading, name))
		}
		return f
	}
	for _, row := range r.writerReasons {
		for _, name := range row.formats {
			known(name, writerReasonsHeading)
		}
	}
	for _, pair := range []struct {
		rows    []ofRow
		heading string
	}{{r.writerOptions, writerOptionsHeading}, {r.exactBounds, exactBoundsHeading}} {
		for _, row := range pair.rows {
			for _, name := range row.formats {
				if f := known(name, pair.heading); f != nil {
					if _, ok := f.listing.Options[row.name]; !ok {
						faults = append(faults, fmt.Sprintf("its %s names %s, no option of %s", pair.heading, row.name, name))
					}
				}
			}
		}
	}
	for _, d := range r.digitBounds {
		for _, name := range d.formats {
			f := known(name, digitBoundsHeading)
			if f == nil {
				continue
			}
			if _, ok := f.listing.Options[d.option]; !ok {
				faults = append(faults, fmt.Sprintf("its bound of a run of digits %s is no option of %s", d.option, name))
			}
			if _, ok := f.listing.Reasons[d.reason]; !ok {
				faults = append(faults, fmt.Sprintf("its reason of a run of digits %s is no reason of %s", d.reason, name))
			}
		}
	}
	for _, row := range r.unbroken {
		for _, name := range row.formats {
			f := known(name, unbrokenHeading)
			switch {
			case f == nil:
			case !slices.Contains(f.listing.Constraints, row.name):
				faults = append(faults, fmt.Sprintf("its constraint no write breaks %s is no constraint of %s", row.name, name))
			case !f.listing.WritesValue && !f.listing.WritesByText:
				faults = append(faults, fmt.Sprintf("its format %s writes no value, and has a row of %s", name, unbrokenHeading))
			}
		}
	}
	for _, limit := range r.limits {
		for _, name := range limit.reads {
			f := known(name, limitsHeading)
			if f == nil {
				continue
			}
			_, reason := f.listing.Reasons[limit.refusal]
			if !reason && !slices.Contains(f.listing.Constraints, limit.refusal) {
				faults = append(faults, fmt.Sprintf("its limit %s is neither a reason nor a constraint of %s", limit.refusal, name))
			}
			if !reason && slices.Contains(f.writerReasons, limit.refusal) {
				faults = append(faults, fmt.Sprintf("its limit %s is a writer's reason of %s alone", limit.refusal, name))
			}
		}
	}
	for _, length := range r.lengths {
		for _, name := range length.formats {
			f := known(name, limitsHeading)
			if f != nil && !slices.Contains(f.listing.Constraints, "max_length") {
				faults = append(faults, fmt.Sprintf("its format %s has no max_length, and a row of its ceiling", name))
			}
			for _, need := range length.needs {
				if _, ok := f.listing.Options[need]; f != nil && !ok {
					faults = append(faults, fmt.Sprintf("its ceiling of %s goes on with %s, no option of it", name, need))
				}
			}
		}
	}
	for _, name := range sortedKeys(formats) {
		if slices.Contains(formats[name].listing.Constraints, "max_length") && r.lengthRow(name) == nil {
			faults = append(faults, fmt.Sprintf("its ceilings of max_length have no row of %s", name))
		}
	}
	faults = append(faults, tablesOfNamesFaults(r, formats)...)
	faults = append(faults, writerLimitsFaults(r, a, formats)...)
	faults = append(faults, tabledFaults(r, a, formats)...)
	return append(faults, sectionsFaults(r, a)...)
}

func setOf(names ...[]string) map[string]bool {
	out := map[string]bool{}
	for _, each := range names {
		for _, n := range each {
			out[n] = true
		}
	}
	return out
}

// tablesOfNamesFaults holds each table of names the README states to what the adapter's listing
// states of each format, both ways.
func tablesOfNamesFaults(r *readme, formats map[string]*format) []string {
	var faults []string
	held := func(heading, what string, tabled, listed map[string]bool, name string) {
		for _, each := range sortedKeys(tabled) {
			if !listed[each] {
				faults = append(faults, fmt.Sprintf("its table %s gives %s the %s %s, which the adapter's listing does not state", heading, name, what, each))
			}
		}
		for _, each := range sortedKeys(listed) {
			if !tabled[each] {
				faults = append(faults, fmt.Sprintf("the adapter's listing gives %s the %s %s, which no row of its table %s does", name, what, each, heading))
			}
		}
	}
	of := func(rows []ofRow, name string) map[string]bool {
		out := map[string]bool{}
		for _, row := range rows {
			if slices.Contains(row.formats, name) {
				out[row.name] = true
			}
		}
		return out
	}
	for _, name := range sortedKeys(formats) {
		l := formats[name].listing
		held(writerReasonsHeading, "writer's reason", of(r.writerReasons, name), setOf(l.WriterReasons), name)
		held(writerOptionsHeading, "writer's option", of(r.writerOptions, name), setOf(l.WriterOptions), name)
		held(exactBoundsHeading, "bound of exact value", of(r.exactBounds, name), setOf(l.ExactBounds), name)
		held(unbrokenHeading, "constraint no write breaks", of(r.unbroken, name), setOf(l.Unbroken), name)
		limits := map[string]bool{}
		for _, row := range r.limits {
			if slices.Contains(row.reads, name) {
				limits[row.refusal] = true
			}
		}
		held(limitsHeading, "limit", limits, setOf(l.Limits), name)
		digits, stated := map[string]bool{}, map[string]bool{}
		for _, row := range r.digitBounds {
			if slices.Contains(row.formats, name) {
				digits[row.option+" of "+row.reason] = true
			}
		}
		for option, reason := range l.DigitBounds {
			stated[option+" of "+reason] = true
		}
		held(digitBoundsHeading, "bound of a run of digits", digits, stated, name)
	}
	return faults
}

// writerLimitsFaults holds each writer's reason the adapter gives by a limit refusal: a writer's
// reason of the format, its limit one of the format's, whose figure the README states for it.
func writerLimitsFaults(r *readme, a *Adapter, formats map[string]*format) []string {
	var faults []string
	for _, name := range sortedKeys(a.Formats) {
		f := formats[name]
		for _, reason := range sortedKeys(a.Formats[name].WriterLimits) {
			limit := a.Formats[name].WriterLimits[reason]
			stated := false
			for _, row := range r.limits {
				if row.refusal == limit && slices.Contains(row.reads, name) && row.high != nil {
					stated = true
				}
			}
			switch {
			case f == nil || !slices.Contains(f.writerReasons, reason):
				faults = append(faults, fmt.Sprintf("the adapter gives %s of %s by a limit, and it is no writer's reason of %s", reason, name, name))
			case !slices.Contains(f.limits, limit):
				faults = append(faults, fmt.Sprintf("the adapter gives %s of %s by the limit %s, which %s has not", reason, name, limit, name))
			case !stated:
				faults = append(faults, fmt.Sprintf("the adapter gives %s of %s by the limit %s, whose figure the README's table %s does not state for %s", reason, name, limit, limitsHeading, name))
			}
		}
		for _, reason := range a.Formats[name].WriterSyntax {
			_, limited := a.Formats[name].WriterLimits[reason]
			switch {
			case f == nil || !slices.Contains(f.writerReasons, reason):
				faults = append(faults, fmt.Sprintf("the adapter gives %s of %s by a syntax refusal, and it is no writer's reason of %s", reason, name, name))
			case limited:
				faults = append(faults, fmt.Sprintf("the adapter gives %s of %s by a syntax refusal and by a limit", reason, name))
			}
		}
	}
	return faults
}

// sectionsFaults holds each section outside the contract the reader does not read by its heading
// to the adapter's statement of it, both ways.
func sectionsFaults(r *readme, a *Adapter) []string {
	var faults []string
	var own []string
	for _, h := range r.sections {
		if !slices.Contains(readHeadings, h) {
			own = append(own, h)
		}
	}
	for _, h := range own {
		if _, ok := a.Sections[h]; !ok && len(r.tabledIn[h]) == 0 {
			faults = append(faults, fmt.Sprintf("its section %s is neither read by the reader nor stated by the adapter", h))
		}
	}
	for _, h := range sortedKeys(a.Sections) {
		s := a.Sections[h]
		switch {
		case !slices.Contains(own, h):
			faults = append(faults, fmt.Sprintf("the adapter states the section %s, which the README has not", h))
		case s.Asks == nil && s.Why == "":
			faults = append(faults, fmt.Sprintf("the adapter states the section %s, and not why it asks nothing", h))
		case s.Asks != nil && len(s.Asks) == 0:
			faults = append(faults, fmt.Sprintf("the adapter states the section %s with no question", h))
		}
	}
	return faults
}

func listedOf(formats map[string]*format, kind string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for name, f := range formats {
		l := f.listing
		switch kind {
		case "format":
			out[name] = map[string]bool{name: true}
		case "reason":
			out[name] = setOf(sortedKeys(l.Reasons))
		case "option":
			out[name] = setOf(sortedKeys(l.Options))
		default:
			out[name] = setOf(l.Constraints)
		}
	}
	return out
}

// tabledFaults holds every table outside the contract, read by its columns' headers, to the
// adapter's listing both ways: a name no listing gives, a name a listing gives that no table
// states, and of a table with a column of formats, each format's names.
func tabledFaults(r *readme, a *Adapter, formats map[string]*format) []string {
	var faults []string
	limits := map[string]bool{}
	for _, row := range r.limits {
		limits[row.refusal] = true
	}
	for _, kind := range tabledKinds {
		listed := map[string]bool{}
		for _, names := range listedOf(formats, kind) {
			for n := range names {
				listed[n] = true
			}
		}
		tabled, ok := r.tabled[kind]
		if ok {
			for _, n := range sortedKeys(tabled) {
				if !listed[n] {
					faults = append(faults, fmt.Sprintf("its tables state the %s %s, which the adapter's listing lacks", kind, n))
				}
			}
		}
		if kind == "constraint" {
			options, hasOptions := r.tabled["option"]
			if !ok && !hasOptions {
				continue
			}
			union := map[string]bool{}
			for _, m := range []map[string]bool{tabled, options, limits} {
				for n := range m {
					union[n] = true
				}
			}
			tabled, ok = union, true
		}
		if !ok {
			continue
		}
		for _, n := range sortedKeys(listed) {
			if tabled[n] {
				continue
			}
			heading, placed := a.Untabled[kind+" "+n]
			switch {
			case !placed:
				faults = append(faults, fmt.Sprintf("the adapter lists the %s %s, which no table of the README states", kind, n))
			case !r.named[heading][n]:
				faults = append(faults, fmt.Sprintf("the adapter places the %s %s under %s, which names it not", kind, n, heading))
			}
		}
	}
	for _, kind := range []string{"reason", "option", "constraint"} {
		rows, hasRows := r.ofFormats[kind]
		loose, hasLoose := r.loose[kind]
		if !hasRows && !hasLoose {
			continue
		}
		given := map[string]map[string]bool{}
		listedOfKind := listedOf(formats, kind)
		for _, row := range rows {
			if row.all >= 0 && row.all != len(r.tabled["format"]) {
				faults = append(faults, fmt.Sprintf("its row of %s gives it to all %d, of %d formats", row.name, row.all, len(r.tabled["format"])))
			}
			of := row.formats
			if row.every {
				of = sortedKeys(formats)
			}
			for _, name := range of {
				if formats[name] == nil {
					continue
				}
				if given[name] == nil {
					given[name] = map[string]bool{}
				}
				given[name][row.name] = true
				if !listedOfKind[name][row.name] {
					faults = append(faults, fmt.Sprintf("its tables give %s the %s %s, which its listing lacks", name, kind, row.name))
				}
			}
		}
		if kind == "constraint" {
			continue
		}
		for _, name := range sortedKeys(formats) {
			for _, n := range sortedKeys(listedOfKind[name]) {
				if _, ok := a.Untabled[kind+" "+n]; loose[n] || ok {
					continue
				}
				if !given[name][n] {
					faults = append(faults, fmt.Sprintf("the adapter lists the %s %s of %s, which no row gives it", kind, n, name))
				}
			}
		}
	}
	for _, key := range sortedKeys(a.Untabled) {
		heading := a.Untabled[key]
		kind, name, _ := strings.Cut(key, " ")
		listed := map[string]bool{}
		if slices.Contains(tabledKinds, kind) {
			for _, names := range listedOf(formats, kind) {
				for n := range names {
					listed[n] = true
				}
			}
		}
		switch {
		case !listed[name]:
			faults = append(faults, fmt.Sprintf("the adapter places %s under %s, and its listing has no such name", key, heading))
		case r.tabled[kind][name]:
			faults = append(faults, fmt.Sprintf("the adapter places %s under %s, and a table states it", key, heading))
		}
	}
	return faults
}
