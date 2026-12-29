package hubsuite_test

// One of the shared files of the reader (reader_test.go names them): the tests each port runs of
// its adapter over its hub, the suite's line and the proofs that the reader fails the port where
// the suite or the library is planted wrong. Each test that plants a fault names the hold it
// expects to fail, by the case or the row, and fails on a fault of another hold and on none.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var (
	openedOnce sync.Once
	opened     *Hub
	lineOnce   sync.Once
	theLine    *Line
)

// TestMain refuses a run that leaves out the whole suite's test, TestTheSuitePasses: a -run that
// does not match it, a -skip that does, and -short, which no test of the reader honours. Declared
// here, in a shared file, so that a port's own TestMain, which could skip every test and report
// ok, does not compile. A writer runs one test while working beside the whole suite's:
//
//	go test -run 'TestTheSuitePasses|TestTheOneAtHand' ./hubsuite/
func TestMain(m *testing.M) {
	flag.Parse()
	value := func(name string) string {
		if f := flag.Lookup(name); f != nil {
			return f.Value.String()
		}
		return ""
	}
	if fault := selectionFault(value("test.run"), value("test.skip"), value("test.short") == "true"); fault != "" {
		fmt.Fprintln(os.Stderr, "hubsuite: "+fault)
		os.Exit(2)
	}
	os.Exit(m.Run())
}

// wholeSuiteTest is the test whose run is the suite's line, which no selection leaves out.
const wholeSuiteTest = "TestTheSuitePasses"

// selectionFault is why a selection of the tests leaves out the whole suite's test, or "": a
// -run whose first part does not match it, a -skip whose first part does, or -short.
func selectionFault(run, skip string, short bool) string {
	first := func(pattern string) string {
		if at := strings.Index(pattern, "/"); at >= 0 {
			return pattern[:at]
		}
		return pattern
	}
	matches := func(pattern string) (bool, error) {
		re, err := regexp.Compile(first(pattern))
		return err == nil && re.MatchString(wholeSuiteTest), err
	}
	switch {
	case short:
		return "-short leaves out what the reader holds; no test of it is short"
	case run != "":
		if ok, err := matches(run); err != nil || !ok {
			return fmt.Sprintf("-run %q leaves out %s; run it beside the test at hand, as -run '%s|TestName'", run, wholeSuiteTest, wholeSuiteTest)
		}
	}
	if skip != "" {
		if ok, _ := matches(skip); ok {
			return fmt.Sprintf("-skip %q leaves out %s", skip, wholeSuiteTest)
		}
	}
	return ""
}

func portHub() *Hub {
	openedOnce.Do(func() { opened = openHub(portAdapter(), "") })
	return opened
}

func portLine() *Line {
	lineOnce.Do(func() { theLine = portHub().run(true, true, nil) })
	return theLine
}

// toolsPython is the environment's name of the interpreter the hub's tools run on.
const toolsPython = "LTR8_HUB_TOOLS_PYTHON"

// runTool is the hub's ltr8cases.py run with args, by the interpreter toolsPython names, or
// python3, isolated from the paths about it; a tool that fails fails the test, and never skips it.
func runTool(t testing.TB, root string, args ...string) string {
	t.Helper()
	python := os.Getenv(toolsPython)
	if python == "" {
		python = "python3"
	}
	tool := filepath.Join(root, "conformance", "tools", "ltr8cases.py")
	cmd := exec.Command(python, append([]string{"-I", tool}, args...)...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		t.Fatalf("the hub's tool failed on %s: %v: %s; where it needs a newer Python, %s names one to run it on",
			python, err, strings.TrimSpace(errs.String()), toolsPython)
	}
	return out.String()
}

// copyTree copies a directory, its files' modes as they are.
func copyTree(t testing.TB, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// The mode is kept: a hub's script of mode 755 copied as 644 is a status git sees.
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
}

// copyHub is a copy of the hub's conformance/ and its PIN under out, as a checkout is.
func copyHub(t testing.TB, h *Hub, out string) string {
	t.Helper()
	copyTree(t, filepath.Join(h.root, "conformance"), filepath.Join(out, "conformance"))
	pin, err := os.ReadFile(filepath.Join(h.root, "PIN"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "PIN"), pin, 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

// lineOf is a run of the cases select takes alone, beside the faults of the suite's files and of
// the README; nothing that only a run of every case could clear is held.
func lineOf(h *Hub, sel func(*Case) bool) *Line { return h.run(false, false, sel) }

func none(*Case) bool { return false }

// heldBy is what departs from a plant's named hold: a case failed but those named and those that
// may fail; a case named that passed; a fault of no hold words names; and no fault of each hold it
// names.
func heldBy(l *Line, failed, mayFail map[string]bool, words []string) []string {
	var out []string
	for _, id := range sortedKeys(l.failed) {
		if !failed[id] && !mayFail[id] {
			out = append(out, "failed, and not named: "+id+": "+strings.Join(l.failed[id], "; "))
		}
	}
	for _, id := range sortedKeys(failed) {
		if _, ok := l.failed[id]; !ok {
			out = append(out, "named, and passed: "+id)
		}
	}
	for _, f := range l.faults {
		if !slices.ContainsFunc(words, func(w string) bool { return strings.Contains(f, w) }) {
			out = append(out, "a fault of another hold: "+f)
		}
	}
	for _, w := range words {
		if !slices.ContainsFunc(l.faults, func(f string) bool { return strings.Contains(f, w) }) {
			out = append(out, "no fault of "+strconv.Quote(w))
		}
	}
	return out
}

// ── the plants of the hub's tool ────────────────────────────────────────────────────────────

type plantHold struct {
	failed map[string]bool
	words  []string
	sel    func(*Case) bool
}

func ofID(id string) func(*Case) bool     { return func(c *Case) bool { return c.ID == id } }
func ofFile(file string) func(*Case) bool { return func(c *Case) bool { return c.File == file } }
func ids(names ...string) map[string]bool { return setOf(names) }

// The notes of the hub's tool, by their words: the cases a run of what it planted fails, the
// holds whose faults it gives, and the cases that run judges. A note of no row is a plant the
// reader has not been taught, and fails the test.
var plantNotes = []struct {
	pattern *regexp.Regexp
	hold    func(m []string) plantHold
}{
	{regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*)$`), func(m []string) plantHold { return plantHold{ids(m[1]), nil, ofID(m[1])} }},
	{regexp.MustCompile(`^(\S+\.json): keys out of order in \S+$`), func(m []string) plantHold {
		return plantHold{nil, []string{m[1] + ": its layout departs"}, ofFile(m[1])}
	}},
	{regexp.MustCompile(`^(\S+\.json): a second space after a comma$`), func(m []string) plantHold {
		return plantHold{nil, []string{m[1] + ": its layout departs"}, ofFile(m[1])}
	}},
	{regexp.MustCompile(`^(\S+\.json): the id (\S+) repeated$`), func(m []string) plantHold {
		return plantHold{nil, []string{"the id " + m[2] + " appears 2 times"}, ofFile(m[1])}
	}},
	{regexp.MustCompile(`^(\S+\.json): a byte beyond ASCII in about$`), func(m []string) plantHold {
		return plantHold{nil, []string{m[1] + ": a byte is neither printable ASCII nor a line feed"}, ofFile(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): the count dropped from a refusal for a length$`), func(m []string) plantHold {
		return plantHold{nil, []string{"case " + m[1] + ": a refusal for"}, ofID(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): the count set to the \S+ it names$`), func(m []string) plantHold { return plantHold{ids(m[1]), nil, ofID(m[1])} }},
	{regexp.MustCompile(`^(\S+): the count moved by one from the text's code points$`), func(m []string) plantHold { return plantHold{ids(m[1]), nil, ofID(m[1])} }},
	{regexp.MustCompile(`^(\S+): a count put beside a length of two units the text is within$`), func(m []string) plantHold {
		return plantHold{nil, []string{"case " + m[1] + ": a read's refusal of a length"}, ofID(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): the count dropped where a length of two units needs one$`), func(m []string) plantHold {
		return plantHold{nil, []string{"case " + m[1] + ": a refusal for"}, ofID(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): a count beside (\S+)$`), func(m []string) plantHold {
		return plantHold{nil, []string{"case " + m[1] + ": a refusal for " + m[2] + " holds"}, ofID(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): options of a length beside a value that held none$`), func(m []string) plantHold {
		return plantHold{nil, []string{"the capability write_options marks"}, ofID(m[1])}
	}},
	{regexp.MustCompile(`^(\S+): an accepted text's max_length set below its length$`), func(m []string) plantHold { return plantHold{ids(m[1]), nil, ofID(m[1])} }},
	{regexp.MustCompile(`^README\.md: the row of the writer's reason (\S+) dropped$`), func(m []string) plantHold {
		return plantHold{nil, []string{"the writer's reason " + m[1] + ", which no row of its table The writer's reasons",
			fmt.Sprintf("the format has no reason %q", m[1])}, none}
	}},
	{regexp.MustCompile(`^README\.md: the row of the constraint (\S+) no write breaks dropped$`), func(m []string) plantHold {
		return plantHold{nil, []string{"the constraint no write breaks " + m[1] + ", which no row of its table"}, none}
	}},
}

var (
	unbrokenDropped     = regexp.MustCompile(`^README\.md: the row of the constraint \S+ no write breaks dropped$`)
	writerReasonDropped = regexp.MustCompile(`^README\.md: the row of the writer's reason (\S+) dropped$`)
)

// expectedOf is what a plant of the hub's tool asks of the reader, by its note and the hub it is
// planted in. The table of the constraints no write breaks is one the README states only with a
// row, so the drop of its one row is the fault of a table of no row, exactly. A writer's reason
// that is also a reason of a read is still a reason of the format when its row is dropped, so its
// drop is the fault of the listing alone, and where the README counts it as a capability of its
// own, of that count too. A writer's reason the adapter gives by a limit is then no writer's
// reason, which is a fault of the drop too.
func expectedOf(h *Hub, note string) (plantHold, bool) {
	var hold plantHold
	found := false
	for _, n := range plantNotes {
		if m := n.pattern.FindStringSubmatch(note); m != nil {
			hold, found = n.hold(m), true
			break
		}
	}
	if !found {
		return hold, false
	}
	if unbrokenDropped.MatchString(note) && h.readme != nil && len(h.readme.unbroken) == 1 {
		return plantHold{nil, []string{"its section " + unbrokenHeading + " has a table of no row"}, none}, true
	}
	if m := writerReasonDropped.FindStringSubmatch(note); m != nil && h.readme != nil {
		reason := m[1]
		read := false
		for _, row := range h.readme.writerReasons {
			if row.name != reason {
				continue
			}
			for _, f := range row.formats {
				if fm := h.formats[f]; fm != nil {
					if _, ok := fm.listing.Reasons[reason]; ok {
						read = true
					}
				}
			}
		}
		if read {
			hold.words = hold.words[:1]
			if _, ok := h.readme.capabilities[reason]; ok {
				hold.words = append(hold.words, "the capability "+reason+" marks")
			}
		}
		// A declaration of the writer's reason marks no case once its row is gone.
		if _, ok := h.adapter.Declared[reason]; ok {
			hold.words = append(hold.words, "the port declares "+reason+", which marks no case")
		}
		for _, fa := range h.adapter.Formats {
			if _, ok := fa.WriterLimits[reason]; ok || slices.Contains(fa.WriterSyntax, reason) {
				hold.words = append(hold.words, "the adapter gives "+reason+" of ")
				break
			}
		}
	}
	return hold, true
}

// linesByID is each case's line of the files of a directory, by its id, with its file.
func linesByID(t testing.TB, dir string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	slices.Sort(paths)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		if len(lines) < 3 {
			continue
		}
		for _, line := range lines[1 : len(lines)-2] {
			var c struct{ ID string }
			if json.Unmarshal([]byte(strings.TrimSuffix(line, ",")), &c) != nil || c.ID == "" {
				continue
			}
			if _, ok := out[c.ID]; !ok {
				out[c.ID] = [2]string{filepath.Base(path), line}
			}
		}
	}
	return out
}

// onePlant is a copy of the suite with the one plant note names, of the planted files: the
// README, a file, or a case's line in its file, or the line given in its place.
func onePlant(t testing.TB, h *Hub, planted, note, out, line string) string {
	t.Helper()
	copyHub(t, h, out)
	cases := filepath.Join(out, "conformance", "cases")
	head, _, _ := strings.Cut(note, ": ")
	if head == "README.md" || strings.HasSuffix(head, ".json") {
		data, err := os.ReadFile(filepath.Join(planted, head))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cases, head), data, 0o644); err != nil {
			t.Fatal(err)
		}
		return out
	}
	name, _, _ := strings.Cut(head, ":")
	toolLine := linesByID(t, planted)[name]
	was := linesByID(t, cases)[name][1]
	if line != "" {
		toolLine[1] = line
		if strings.HasSuffix(was, ",") {
			toolLine[1] += ","
		}
	}
	path := filepath.Join(cases, toolLine[0])
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), was) != 1 {
		t.Fatalf("the case %s is not once in %s", name, toolLine[0])
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), was, toolLine[1], 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

type answerPlant struct {
	line   string
	failed map[string]bool
	words  []string
	what   string
}

// answerPlants is what an answer the hub's tool plants asks: the case fails, and each capability
// the plant moves the case into or out of is a fault of the README's count of it. Where the plant
// moves an index past the end of the text, that is a fault of the case alone, and the index is
// planted once more inside the text, where the case fails.
func answerPlants(t testing.TB, original, planted, name string) []answerPlant {
	was, now := linesByID(t, original)[name][1], linesByID(t, planted)[name][1]
	var c map[string]any
	if json.Unmarshal([]byte(strings.TrimSuffix(now, ",")), &c) != nil {
		t.Fatalf("the planted line of %s is no JSON", name)
	}
	refused, _ := c["refused"].(map[string]any)
	index, hasIndex := refused["index"].(float64)
	length := 0
	if o, ok := c["octets"].(string); ok {
		length = len(o) / 2
	} else if s, ok := c["input"].(string); ok {
		length = len([]rune(s))
	}
	if !hasIndex || int(index) <= length {
		return []answerPlant{{"", ids(name), nil, "as planted"}}
	}
	doc, err := parseJSON([]byte(strings.TrimSuffix(was, ",")))
	if err != nil {
		t.Fatal(err)
	}
	r := &doc.items[slices.Index(doc.keys, "refused")]
	at := &r.items[slices.Index(r.keys, "index")]
	if at.num > 0 {
		at.num--
	} else {
		at.num = 1
	}
	return []answerPlant{
		{"", nil, []string{"case " + name + ": its index is past the end of its text"}, "as planted"},
		{laidOut(doc, caseKeys), ids(name), nil, "its index planted inside the text"},
	}
}

// movedMarks is the fault of the README's count of each capability a case planted marks and did
// not, or did and does not, by its name.
func movedMarks(h, there *Hub, name string) []string {
	var before, after *Case
	for _, c := range h.cases() {
		if c.ID == name {
			before = c
		}
	}
	for _, c := range there.cases() {
		if c.ID == name {
			after = c
		}
	}
	if before == nil || after == nil {
		return nil
	}
	a, b := h.marks(before), there.marks(after)
	var out []string
	for _, m := range sortedKeys(union(boolCounts(a), boolCounts(b))) {
		if a[m] != b[m] {
			out = append(out, "the capability "+m+" marks")
		}
	}
	return out
}

func boolCounts(m map[string]bool) map[string]int {
	out := map[string]int{}
	for k := range m {
		out[k] = 1
	}
	return out
}

// ── the README's tables, planted ────────────────────────────────────────────────────────────

type readmePlant struct {
	heading string
	lines   []string
	words   []string
	row     []string
}

const plantedName = "planted_name"

var namedHeads = []string{"format", "reason", "option", "constraint", "writer's reason", "writer's option", "limit", "bound"}

type tableAt struct {
	heading string
	head    []string
	rows    []int
}

func tablesAt(lines []string) []tableAt {
	var out []tableAt
	heading, inside := "", false
	var current *tableAt
	for at, line := range append(slices.Clone(lines), "") {
		if line == beginMarker {
			inside = true
		}
		if inside {
			inside = line != endMarker
			continue
		}
		if strings.HasPrefix(line, "|") {
			if current == nil {
				current = &tableAt{heading: heading, head: cellsOf(line)}
			} else if !isRule(line) {
				current.rows = append(current.rows, at)
			}
			continue
		}
		if current != nil {
			out = append(out, *current)
			current = nil
		}
		if strings.HasPrefix(line, "## ") {
			heading = line[3:]
		}
	}
	return out
}

// readmePlants is each table of the README the reader reads, planted: the first row of names
// dropped, of a table the reader reads by its heading or whose names no other table holds; of a
// table of one row, its first name renamed plantedName; a figure of a capability, a family and the
// families' total, and a ceiling, moved by one; and the version.
func readmePlants(t testing.TB, h *Hub) []readmePlant {
	data, err := os.ReadFile(filepath.Join(h.root, "conformance", "cases", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	tables := tablesAt(lines)
	named := map[string]int{}
	for _, tb := range tables {
		for _, at := range tb.rows {
			var all []string
			for _, cell := range cellsOf(lines[at]) {
				all = append(all, namesIn(cell)...)
			}
			for _, n := range sortedKeys(setOf(all)) {
				named[n]++
			}
		}
	}
	changed := func(at int, line string) []string {
		out := slices.Clone(lines)
		out[at] = line
		return out
	}
	moved := func(at, column int) string {
		cells := cellsOf(lines[at])
		n, ok := figureOf(cells[column])
		if !ok {
			t.Fatalf("the README's %q holds no figure in its column %d", lines[at], column)
		}
		cells[column] = strconv.FormatInt(n+1, 10)
		return "| " + strings.Join(cells, " | ") + " |"
	}
	var out []readmePlant
	for _, tb := range tables {
		if len(tb.rows) == 0 {
			continue
		}
		first := cellsOf(lines[tb.rows[0]])
		switch {
		case tb.heading == capabilitiesHeading:
			name := leadingNames(first[0])[0]
			out = append(out, readmePlant{tb.heading, changed(tb.rows[0], moved(tb.rows[0], 1)), []string{"the capability " + name + " marks"}, nil})
			added := changed(tb.rows[0], lines[tb.rows[0]]+"\n| `"+plantedName+"` | 0 | planted |")
			out = append(out, readmePlant{tb.heading, added, []string{"the README's capability " + plantedName + " marks no case"}, nil})
		case tb.heading == familiesHeading:
			total := slices.IndexFunc(tb.rows, func(at int) bool { return cellsOf(lines[at])[0] == "Total" })
			family := regexp.MustCompile("\\[`([^`]+)`\\]").FindStringSubmatch(first[0])
			both := changed(tb.rows[0], moved(tb.rows[0], 1))
			both[tb.rows[total]] = moved(tb.rows[total], 1)
			out = append(out, readmePlant{tb.heading, both, []string{"the family " + family[1] + " holds"}, nil})
			out = append(out, readmePlant{tb.heading, changed(tb.rows[total], moved(tb.rows[total], 1)), []string{"its families' total is"}, nil})
		case tb.heading == limitsHeading && strings.HasPrefix(tb.head[0], "`max_length`"):
			out = append(out, readmePlant{tb.heading, changed(tb.rows[0], moved(tb.rows[0], len(tb.head)-1)), []string{"not eight times"}, nil})
		case slices.Contains(readHeadings, tb.heading) || slices.Contains(namedHeads, strings.ToLower(tb.head[0])):
			for _, at := range tb.rows {
				names := leadingNames(cellsOf(lines[at])[0])
				unique := !slices.ContainsFunc(names, func(n string) bool { return named[n] != 1 })
				if len(names) == 0 || !(slices.Contains(readHeadings, tb.heading) || unique) {
					continue
				}
				if len(tb.rows) > 1 {
					planted := append(slices.Clone(lines[:at]), lines[at+1:]...)
					out = append(out, readmePlant{tb.heading, planted, names, names})
				} else {
					line := strings.Replace(lines[at], "`"+names[0]+"`", "`"+plantedName+"`", 1)
					out = append(out, readmePlant{tb.heading, changed(at, line), []string{names[0], plantedName}, append(slices.Clone(names), plantedName)})
				}
				break
			}
		}
	}
	// A table of the options of a length, its default and its bound each moved; and a table of
	// reasons, the index of a reason some case states one of said to be none.
	indexed := map[string]bool{}
	for _, c := range h.cases() {
		if reason, ok := c.Refused["reason"].(string); ok && !c.HasValue {
			if _, at := c.Refused["index"]; at {
				indexed[reason] = true
			}
		}
	}
	for _, tb := range tables {
		if slices.Equal(tb.head, lengthProseHead) {
			for _, at := range tb.rows {
				cells := cellsOf(lines[at])
				if !slices.Contains(leadingNames(cells[0]), "max_length") {
					continue
				}
				if _, err := strconv.Atoi(cells[2]); err == nil {
					out = append(out, readmePlant{tb.heading, changed(at, moved(at, 2)), []string{"its table of max_length under " + tb.heading}, nil})
				}
				if m := admitsUpTo.FindStringSubmatch(cells[1]); m != nil {
					n, _ := strconv.Atoi(m[2])
					cells[1] = strings.TrimSuffix(cells[1], m[2]) + strconv.Itoa(n+1)
					out = append(out, readmePlant{tb.heading, changed(at, "| "+strings.Join(cells, " | ")+" |"), []string{"its table of max_length under " + tb.heading}, nil})
				}
			}
		}
		indexAt := slices.IndexFunc(tb.head, func(h string) bool { return strings.Trim(h, "`") == "index" })
		reasonAt := slices.Index(tb.head, "Reason")
		if indexAt < 0 || reasonAt < 0 || tb.heading == writerReasonsHeading {
			continue
		}
		for _, at := range tb.rows {
			cells := cellsOf(lines[at])
			// A row that gives its reason no index already is no plant: its reason may be indexed
			// by the cases of another format, which a table of its own heading names.
			if names := leadingNames(cells[reasonAt]); len(names) == 1 && indexed[names[0]] && !noIndexCell(cells[indexAt]) {
				cells[indexAt] = "none"
				out = append(out, readmePlant{tb.heading, changed(at, "| "+strings.Join(cells, " | ")+" |"), []string{"the README's table gives the reason " + names[0] + " no index"}, nil})
				break
			}
		}
	}
	version := slices.Clone(lines)
	for i, line := range version {
		version[i] = strings.Replace(line, "version 3 of", "version 9 of", 1)
	}
	return append(out, readmePlant{"the version", version, []string{"the suite is of version 9"}, nil})
}

// ── the figures, counted from the cases ─────────────────────────────────────────────────────

// runAlone is what counted leaves to the run alone, beside each name of a write again and each
// held by no write again: a value read again is the library's answer to a text the case states
// refused, and no case states it.
var runAlone = []string{"read again, nothing read"}

func againName(name string) bool { return strings.HasSuffix(name, " again") && name != "read again" }

func isRunAlone(name string) bool {
	return slices.Contains(runAlone, name) || againName(name) || strings.HasPrefix(name, "held by no write again: ")
}

// counted is each question the run asks, counted from the case files read by encoding/json, the
// README and the adapter's entries, asking no entry point: the reads of each form, the write of a
// text, the writes of a value and of each accepted case's accepted (made the port's value by the
// adapter, as a read must give it), each under every format the case is asked of; the spelling
// out of bounds and its read back, a read again, the factory of options refused, and the
// adapter's own questions. A difference is judged twice. Not counted: runAlone and the writes
// again.
func counted(t testing.TB, h *Hub) map[string]int {
	byID := map[string]*Case{}
	for _, c := range h.cases() {
		byID[c.ID] = c
	}
	out := map[string]int{}
	paths, _ := filepath.Glob(filepath.Join(h.root, "conformance", "cases", "*.json"))
	slices.Sort(paths)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file struct{ Cases []map[string]any }
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		for _, raw := range file.Cases {
			c := byID[raw["id"].(string)]
			if c == nil || len(h.skippedBy(c)) > 0 {
				continue
			}
			countCase(h, raw, c, out)
			if d, ok := h.adapter.Differences[c.ID]; ok {
				port := map[string]any{}
				for k, v := range raw {
					if k != "refused" && k != "accepted" && k != "written" {
						port[k] = v
					}
				}
				stated := *c
				stated.Refused, stated.HasAccepted, stated.Accepted, stated.HasWritten = nil, false, nil, false
				for k, v := range d.Gives {
					port[k] = v
					switch k {
					case "refused":
						stated.Refused = v.(map[string]any)
					case "accepted":
						stated.HasAccepted, stated.Accepted = true, v
					case "written":
						stated.HasWritten, stated.Written = true, []rune(v.(string))
					}
				}
				countCase(h, port, &stated, out)
			}
		}
	}
	return out
}

var whole, ranged = []string{formString}, []string{formNoUTF8, formPastFFFF, formReads}
var wholeOctets, rangedOctets = []string{formBytes}, []string{formOctetsNone, formReads, formRoom, formCut}

func countCase(h *Hub, raw map[string]any, c *Case, out map[string]int) {
	fa := h.adapter.Formats[raw["format"].(string)]
	f := h.formats[raw["format"].(string)]
	factory := factoryName(fa)
	lifted := []string{factory}
	if fa.Refusals[0] != nil {
		lifted = append(lifted, callersName(fa))
	}
	_, hasOptions := raw["options"]
	formats := slices.Clone(lifted)
	if !hasOptions && fa.StandardName != "" {
		formats = slices.Insert(formats, 1, fa.StandardName)
	}
	// The formats asked reads, and those asked writes: with one of the reader's caller refusals
	// alone, the other's.
	readers, writers, liftedWriters := formats, formats, lifted
	if fa.Refusals[0] != nil {
		readers = append(slices.Clone(formats), writeAloneName(fa))
		writers = append(slices.Clone(formats), readAloneName(fa))
		liftedWriters = append(slices.Clone(lifted), readAloneName(fa))
	}
	if fa.MoreRequired != nil {
		for _, n := range fa.MoreRequired(c) {
			out[n]++
		}
	}
	refused, _ := raw["refused"].(map[string]any)
	if refused["options"] == true {
		for _, n := range lifted {
			out[n]++
		}
		if fa.Refusals[0] != nil {
			out[readAloneName(fa)]++
			out[writeAloneName(fa)]++
		}
		return
	}
	ask := func(name string, under []string) {
		for _, each := range under {
			out[name]++
			out["by "+each]++
		}
	}
	writes := func(fields, held any, under []string) bool {
		asked := false
		for _, w := range fa.Writes {
			if _, ok := w.Args(fields, held); ok && w.Func != nil {
				asked = true
				ask(w.Name, valueAlone(fa, w.Func, under))
			} else if ok {
				asked = true
				ask(w.Name+"("+dstRoom+")", under)
				ask(w.Name+"("+dstFull+")", under)
				if w.Check != "" {
					ask(w.Check, under)
				}
			}
		}
		if !asked && fa.Unwritten != nil {
			if reason := fa.Unwritten(c); reason != "" {
				out["held by no write: "+reason]++
			}
		}
		return asked
	}
	made := func(fields any, maker func(any) (any, error)) (any, bool) {
		if maker == nil {
			return fields, true
		}
		v, err := maker(fields)
		return v, err == nil
	}
	if _, ok := raw["value"]; ok {
		if held, ok := made(c.Value, fa.Value); ok {
			writes(c.Value, held, writers)
		}
		return
	}
	if f.listing.NoText {
		return
	}
	input, hasInput := raw["input"].(string)
	_, hasOctets := raw["octets"]
	if hasInput || hasOctets {
		isRanged := fa.RangedCase == nil || fa.RangedCase(c)
		forms := [][2]any{}
		for _, k := range whole {
			forms = append(forms, [2]any{k, false})
		}
		if isRanged {
			for _, k := range ranged {
				forms = append(forms, [2]any{k, true})
			}
		}
		for _, k := range wholeOctets {
			forms = append(forms, [2]any{k, false})
		}
		if isRanged {
			for _, k := range rangedOctets {
				forms = append(forms, [2]any{k, true})
			}
		}
		for i, form := range forms {
			kind, isRange := form[0].(string), form[1].(bool)
			octets := i >= len(whole)+len(ranged)*boolInt(isRanged)
			form := FormString
			switch {
			case octets:
				form = FormBytes
			case isRange:
				form = FormRange
			}
			g := given{kind: kind, isOctets: octets, from: -1}
			if isRange || octets {
				g.from = 0
			}
			for _, r := range fa.Reads {
				if r.asks(g) {
					ask(r.formName(form)+"("+kind+")", readers)
				}
			}
		}
	}
	if fa.WriteText != nil && hasInput {
		ask(fa.WriteText.Name+"("+dstRoom+")", writers)
		ask(fa.WriteText.Name+"("+dstFull+")", writers)
		if fa.WriteText.Check != "" {
			ask(fa.WriteText.Check, writers)
		}
	}
	_, hasWritten := raw["written"]
	if f.listing.WritesByText && hasInput {
		if held, ok := made(input, fa.Value); ok {
			writes(input, held, writers)
		}
	} else if refused == nil && hasWritten && (hasInput || hasOctets) {
		maker := fa.AcceptedValue
		if maker == nil {
			maker = fa.Value
		}
		if held, ok := made(c.Accepted, maker); ok && writes(c.Accepted, held, writers) {
			s := h.spellingOutOfBounds(c)
			switch {
			case s == nil:
				out["read back"]++
			case s.pastCeiling:
				out["written past the ceiling"]++
			default:
				if _, ok := h.liftedOptions(c, s); ok {
					writes(c.Accepted, held, liftedWriters)
					out["read back"]++
				}
			}
		}
	}
	if refused != nil && (hasInput || hasOctets) && onValue(f, c.Refused) {
		out["read again"]++
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// byFaults holds the by names: each format's calls are those counted and the writes again asked
// of it, which the run alone states. A write again is asked of each format of its case alike, so
// each format's share beside its count is at least none, the factory's, that of the reader's
// refusals and that of its read refusal alone are the same, that of its write refusal alone, asked
// no write, is none, and all of them sum to the writes again stated.
func byFaults(stated, found map[string]int) []string {
	again := 0
	for name, n := range stated {
		if againName(name) {
			again += n
		}
	}
	over := map[string]int{}
	for name := range union(stated, found) {
		if strings.HasPrefix(name, "by ") {
			over[name] = stated[name] - found[name]
		}
	}
	var faults []string
	sum := 0
	for _, name := range sortedKeys(over) {
		sum += over[name]
		if over[name] < 0 {
			faults = append(faults, fmt.Sprintf("%s is %d below its count", name, -over[name]))
		}
	}
	if sum != again {
		faults = append(faults, fmt.Sprintf("the by names pass their counts by %d, and the writes again are %d", sum, again))
	}
	for _, name := range sortedKeys(over) {
		for _, callers := range []string{name + " with the reader's refusals", name + " with the reader's read refusal alone"} {
			// A write again of a function of the value alone is asked of the factory's format, and
			// of none made with the reader's caller refusals (valueAlone).
			if n, ok := over[callers]; ok && n > over[name] {
				faults = append(faults, fmt.Sprintf("%s passes its count by %d, and %s by %d", name, over[name], callers, n))
			}
		}
		if strings.HasSuffix(name, " with the reader's write refusal alone") && over[name] != 0 {
			faults = append(faults, fmt.Sprintf("%s, asked no write, passes its count by %d", name, over[name]))
		}
	}
	return faults
}

// ── the entry points, planted ───────────────────────────────────────────────────────────────

// flipped is another answer in place of the library's: a refusal in place of a value, and a
// value that is no answer of any case in place of a refusal.
func flipped(o outcome) outcome {
	if o.failed() || len(o.results) == 0 {
		return outcome{results: []any{struct{ planted bool }{true}}}
	}
	out := slices.Clone(o.results)
	last := len(out) - 1
	switch v := out[last].(type) {
	case error:
		if v != nil {
			out[last] = nil
			out[0] = struct{ planted bool }{true}
		} else {
			out[last] = fmt.Errorf("planted")
		}
	case bool:
		out[last] = !v
	case nil:
		out[last] = fmt.Errorf("planted")
	default:
		out[0] = struct{ planted bool }{true}
	}
	return outcome{results: out}
}

// askedFirst is the first case that asks each entry point, found by the tally of a judgment of
// each case the run judges: none that a declaration skips.
func askedFirst(h *Hub) map[string]*Case {
	found := map[string]*Case{}
	for _, c := range h.cases() {
		if len(h.skippedBy(c)) > 0 {
			continue
		}
		h.judged(c)
		for name := range h.tally.cased {
			if _, ok := found[name]; !ok {
				found[name] = c
			}
		}
	}
	return found
}

// leftOut is the entry of a case's format, or the reader's step, that a name of the tally asks:
// a step by its own name, and an entry by the name its form or a value read again adds to; "" of
// a name that is neither, as a by name.
func leftOut(fa *FormatAdapter, c *Case, name string) string {
	members := []string{factoryName(fa), "read back", "read again"}
	for _, r := range fa.Reads {
		members = append(members, r.Name)
	}
	for _, w := range fa.Writes {
		members = append(members, w.Name, w.Check)
	}
	if fa.WriteText != nil {
		members = append(members, fa.WriteText.Name, fa.WriteText.Check)
	}
	if fa.MoreRequired != nil {
		members = append(members, fa.MoreRequired(c)...)
	}
	base, _, _ := strings.Cut(name, "(")
	base = strings.TrimSuffix(base, " again")
	for _, m := range []string{name, base, strings.TrimSuffix(strings.TrimSuffix(base, "Range"), "Bytes")} {
		if m != "" && slices.Contains(members, m) {
			return m
		}
	}
	return ""
}

// callerSample is refused cases a caller's refusal is asked of, and that are run: every one where
// they are few, and a sample of about 64 spread over the suite where they are many.
func callerSample(h *Hub) []*Case {
	var asked []*Case
	for _, c := range h.cases() {
		fa := h.adapter.Formats[c.Format]
		if _, diff := h.adapter.Differences[c.ID]; c.Refused != nil && !c.OptionsRefused() && fa != nil &&
			fa.Refusals[0] != nil && len(h.skippedBy(c)) == 0 && !diff {
			asked = append(asked, c)
		}
	}
	step := max(1, len(asked)/64)
	var out []*Case
	for i := 0; i < len(asked); i += step {
		out = append(out, asked[i])
	}
	return out
}

var noted = []string{"read again, nothing read", "written past the ceiling"}

// ── the tests ───────────────────────────────────────────────────────────────────────────────

// Every case the port does not skip passes, the suite holds no fault, and the run's figures are
// the adapter's exactly.
func TestTheSuitePasses(t *testing.T) {
	l := portLine()
	t.Log(l.text())
	if !l.ok() {
		t.Fatal(l.text())
	}
}

func TestTheLineStatesEveryFigure(t *testing.T) {
	l := portLine()
	text := l.text()
	if !strings.HasPrefix(text, "the suite of "+portAdapter().Pin+": ") {
		t.Fatal(text)
	}
	if departs := lineDeparts(l); len(departs) > 0 {
		t.Fatal(departs)
	}
}

// lineDeparts is where a line's text departs from its figures: each figure stated, and the cases
// run and skipped, each skipped case once however many declarations skip it, all of the cases.
func lineDeparts(l *Line) []string {
	var departs []string
	text := l.text()
	for _, n := range []int{l.files, l.cases, l.run, l.passed, l.skippedCases} {
		if !strings.Contains(text, " "+strconv.Itoa(n)+" ") {
			departs = append(departs, fmt.Sprintf("the line holds no %d: %s", n, text))
		}
	}
	if l.run+l.skippedCases != l.cases {
		departs = append(departs, fmt.Sprintf("%d run and %d skipped of %d cases", l.run, l.skippedCases, l.cases))
	}
	return departs
}

func TestACheckoutAtAnotherCommitOrNoneIsAFault(t *testing.T) {
	h := portHub()
	other := copyHub(t, h, filepath.Join(t.TempDir(), "other"))
	if err := os.WriteFile(filepath.Join(other, "PIN"), []byte(strings.Repeat("0", 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if faults := openHub(portAdapter(), other).faults; !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "is at 0000") }) {
		t.Fatal(faults)
	}
	os.Remove(filepath.Join(other, "PIN"))
	if faults := openHub(portAdapter(), other).faults; !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "states no commit") }) {
		t.Fatal(faults)
	}
	if faults := openHub(portAdapter(), filepath.Join(t.TempDir(), "none")).faults; len(faults) == 0 {
		t.Fatal("no checkout and no fault")
	}
}

// A git checkout is held by its commit and its status: a copy of the fetch's at the pin passes;
// one with a case changed, or a file added, under conformance/, fails; and one whose HEAD is
// another commit fails, whatever its PIN states.
func TestAGitCheckoutIsHeldByItsCommitAndItsStatus(t *testing.T) {
	h := portHub()
	if _, err := os.Stat(filepath.Join(h.root, ".git")); err != nil {
		t.Fatalf("the fetch's checkout at %s is no git checkout", h.root)
	}
	if h.pinHeld != "HELD: the checkout's HEAD is the pin, and its conformance/ is as that commit holds it" {
		t.Fatal(h.pinHeld)
	}
	if !slices.Contains(portLine().notes, h.pinHeld) {
		t.Fatal("the run's notes say not how the checkout was held")
	}
	held := func(dir string) []string { return openHub(portAdapter(), dir).checkoutFaults() }
	same := filepath.Join(t.TempDir(), "same")
	copyTree(t, h.root, same)
	if faults := held(same); len(faults) > 0 {
		t.Fatal(faults)
	}
	readme := filepath.Join(same, "conformance", "cases", "README.md")
	data, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if faults := held(same); !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "is not as its HEAD holds it: 1 paths differ") }) {
		t.Fatal(faults)
	}
	if err := os.WriteFile(readme, data, 0o644); err != nil {
		t.Fatal(err)
	}
	// A clone of the hub holds no PIN, and is held by git alone.
	if err := os.Remove(filepath.Join(same, "PIN")); err != nil {
		t.Fatal(err)
	}
	if faults := held(same); len(faults) > 0 {
		t.Fatalf("a git checkout of no PIN: %v", faults)
	}
	if err := os.RemoveAll(filepath.Join(same, ".git")); err != nil {
		t.Fatal(err)
	}
	if faults := held(same); !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "states no commit in PIN and is no git checkout") }) {
		t.Fatal(faults)
	}
	copyTree(t, h.root, same)
	if err := os.WriteFile(filepath.Join(same, "conformance", "cases", "added.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if faults := held(same); !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "is not as its HEAD holds it") }) {
		t.Fatal(faults)
	}
	other := copyHub(t, h, filepath.Join(t.TempDir(), "other"))
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", other, "-c", "user.name=reader", "-c", "user.email=reader@invalid", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "--quiet")
	git("add", "conformance")
	git("commit", "--quiet", "-m", "another commit")
	if faults := held(other); !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "the checkout's HEAD is ") }) {
		t.Fatal(faults)
	}
}

func TestTheEnvironmentNamesACheckoutHeldToThePin(t *testing.T) {
	a := portAdapter()
	other := copyHub(t, portHub(), filepath.Join(t.TempDir(), "other"))
	t.Setenv(a.variable(), other)
	if hubRoot(a) != other {
		t.Fatal(hubRoot(a))
	}
	if faults := openHub(a, "").faults; len(faults) > 0 {
		t.Fatal(faults)
	}
	if err := os.WriteFile(filepath.Join(other, "PIN"), []byte(strings.Repeat("f", 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if faults := openHub(a, "").faults; len(faults) == 0 {
		t.Fatal("a checkout at another commit, and no fault")
	}
}

// The fetch's script fetches the commit the adapter states, which it writes to PIN.
func TestTheScriptFetchesThePin(t *testing.T) {
	a := portAdapter()
	script, err := os.ReadFile(a.Script)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^HUB_PIN="([0-9a-f]{40})"$`).FindAllStringSubmatch(string(script), -1)
	if len(m) != 1 || m[0][1] != a.Pin {
		t.Fatalf("the script states %v, and the adapter %s", m, a.Pin)
	}
	if !strings.Contains(string(script), `rev-parse HEAD > "$path/PIN"`) {
		t.Fatal("the script writes no PIN")
	}
}

// Each plant of one kind the hub's tool makes, alone in a copy of the suite carrying the pin,
// fails the reader by the hold its note names: the case it planted, or a fault of that hold, and
// nothing else. An answer planted on a case the port skips is planted again (hubPlantDeparts).
func TestEachPlantOfTheHubFailsByItsHold(t *testing.T) {
	for _, kind := range []string{"answer", "layout", "write"} {
		t.Run(kind, func(t *testing.T) {
			h := portHub()
			departs, skipped, again := hubPlantDeparts(t, h, kind, h.root, portAdapter)
			if len(skipped) > 0 {
				t.Logf("planted on cases the port skips: %v; planted again on %v", skipped, again)
			}
			if len(departs) > 0 {
				t.Fatal(departs)
			}
		})
	}
}

// hubPlantDeparts is what departs from each plant of one kind the hub's tool at tools makes in a
// copy of h's suite, opened by the adapter made. An answer the tool plants on a case the port
// skips by a declaration cannot fail; it is named, and the tool plants again on a copy of the
// suite without the cases the port skips, each of whose plants must then fail by its hold. No
// planted case run is a depart.
func hubPlantDeparts(t testing.TB, h *Hub, kind, tools string, made func() *Adapter) (map[string][]string, []string, []string) {
	departs := map[string][]string{}
	var skipped, again []string
	told := false
	byID := map[string]*Case{}
	for _, c := range h.cases() {
		byID[c.ID] = c
	}
	cases := filepath.Join(h.root, "conformance", "cases")
	plantOf := func(from string, round int) int {
		planted := filepath.Join(t.TempDir(), "planted")
		notes, none := toolNotes(runTool(t, tools, "plant", "--kind", kind, "--cases", from, "--out", planted))
		if none != "" {
			t.Logf("the plant of %s: %s", kind, none)
			told = true
		}
		if len(notes) == 0 && none == "" {
			departs["the plant of "+kind] = []string{"planted nothing"}
		}
		run := 0
		for number, note := range notes {
			if c := byID[note]; kind == "answer" && c != nil && len(h.skippedBy(c)) > 0 {
				if round > 0 {
					departs[note] = []string{"planted again on a case the port skips"}
				} else {
					skipped = append(skipped, note)
				}
				continue
			}
			if round > 0 {
				again = append(again, note)
			}
			run++
			hold, ok := expectedOf(h, note)
			if !ok {
				departs[note] = []string{"the reader has no hold of this plant"}
				continue
			}
			plants := []answerPlant{{"", hold.failed, hold.words, "as planted"}}
			if kind == "answer" {
				plants = answerPlants(t, cases, planted, note)
			}
			for at, p := range plants {
				dir := onePlant(t, h, planted, note, filepath.Join(t.TempDir(), fmt.Sprintf("copy-%d-%d-%d", round, number, at)), p.line)
				there := openHub(made(), dir)
				words := p.words
				if kind == "answer" && words == nil {
					words = movedMarks(h, there, note)
				}
				if held := heldBy(lineOf(there, hold.sel), p.failed, mayFail(there, note, p.failed, words), words); len(held) > 0 {
					departs[note+", "+p.what] = held
				}
			}
		}
		return run
	}
	run := plantOf(cases, 0)
	if len(skipped) > 0 {
		run += plantOf(casesRun(t, h, filepath.Join(t.TempDir(), "run")), 1)
	}
	if run == 0 && !told {
		departs["the plant of "+kind] = []string{"no case it planted is run"}
	}
	return departs, skipped, again
}

// mayFail is the case a plant of one case names a fault of the suite in, which may fail as a case
// too: a max_length planted beside a value written in more code points than it fails a port that
// writes the value under its options, beside the fault the reader names. A plant that names a case
// failed, or no fault, lets none fail.
func mayFail(h *Hub, note string, failed map[string]bool, words []string) map[string]bool {
	head, _, _ := strings.Cut(note, ": ")
	if len(failed) > 0 || len(words) == 0 || !slices.ContainsFunc(h.cases(), func(c *Case) bool { return c.ID == head }) {
		return nil
	}
	return map[string]bool{head: true}
}

// toolNotes is each plant the hub's tool printed, a note a line, and the note by which it says it
// planted none, as of a suite of no write: "the suite: ..., so none planted", which is no plant.
func toolNotes(printed string) ([]string, string) {
	var notes []string
	none := ""
	for _, n := range strings.Split(printed, "\n") {
		switch {
		case n == "":
		case strings.HasPrefix(n, "the suite: ") && strings.HasSuffix(n, ", so none planted"):
			none = n
		default:
			notes = append(notes, n)
		}
	}
	return notes, none
}

// casesRun is a copy of the suite's case files under dir without the cases the port skips, each
// file's lines as they are but those.
func casesRun(t testing.TB, h *Hub, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{}
	for _, c := range h.cases() {
		if len(h.skippedBy(c)) > 0 {
			skip[c.ID] = true
		}
	}
	paths, _ := filepath.Glob(filepath.Join(h.root, "conformance", "cases", "*.json"))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		if len(lines) < 3 {
			t.Fatalf("%s is no file of cases", path)
		}
		var kept []string
		for _, line := range lines[1 : len(lines)-2] {
			var c struct{ ID string }
			if json.Unmarshal([]byte(strings.TrimSuffix(line, ",")), &c) == nil && skip[c.ID] {
				continue
			}
			kept = append(kept, strings.TrimSuffix(line, ","))
		}
		text := lines[0] + "\n" + strings.Join(kept, ",\n")
		if len(kept) > 0 {
			text += "\n"
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(path)), []byte(text+strings.Join(lines[len(lines)-2:], "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var capabilityCounts = []string{"README.md: the capability ", "the capability "}

// Each table of the README the reader reads, planted alone in a copy, is a fault of the hold that
// reads it: a row of names dropped is a fault that names it, held to the adapter's listing, and
// every fault names it but a capability's count that the row moves; a figure moved is a fault of
// its figure, and of no other hold.
func TestEachTableOfTheReadmeIsHeldBothWays(t *testing.T) {
	h := portHub()
	plants := readmePlants(t, h)
	if missed := unplanted(t, h, plants); len(missed) > 0 || len(plants) == 0 {
		t.Fatalf("%d plants of the README, and none of a table of %v", len(plants), missed)
	}
	if departs := readmeDeparts(t, h, plants, portAdapter); len(departs) > 0 {
		t.Fatal(departs)
	}
}

// unplanted is each heading the reader reads whose table of rows the README holds, and of which
// no plant is made: a README is planted by its own tables, and by no count of them.
func unplanted(t testing.TB, h *Hub, plants []readmePlant) []string {
	data, err := os.ReadFile(filepath.Join(h.root, "conformance", "cases", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var missed []string
	for _, tb := range tablesAt(strings.Split(string(data), "\n")) {
		if len(tb.rows) == 0 || !slices.Contains(readHeadings, tb.heading) || slices.Contains(missed, tb.heading) {
			continue
		}
		if !slices.ContainsFunc(plants, func(p readmePlant) bool { return p.heading == tb.heading }) {
			missed = append(missed, tb.heading)
		}
	}
	return missed
}

// readmeDeparts is what departs from each plant's hold, of a README planted in a copy of a hub,
// opened by the adapter made.
func readmeDeparts(t testing.TB, h *Hub, plants []readmePlant, made func() *Adapter) map[string][]string {
	departs := map[string][]string{}
	for number, p := range plants {
		dir := copyHub(t, h, filepath.Join(t.TempDir(), fmt.Sprintf("copy-%d", number)))
		if err := os.WriteFile(filepath.Join(dir, "conformance", "cases", "README.md"), []byte(strings.Join(p.lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		faults := lineOf(openHub(made(), dir), none).faults
		var held []string
		for _, w := range p.words {
			if !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, w) }) {
				held = append(held, "no fault of "+strconv.Quote(w))
			}
		}
		for _, f := range faults {
			switch {
			case p.row != nil:
				if !slices.ContainsFunc(p.row, func(n string) bool { return strings.Contains(f, n) }) &&
					!(p.heading == "The formats" && strings.Contains(f, "gives it to all")) &&
					!slices.ContainsFunc(capabilityCounts, func(c string) bool { return strings.HasPrefix(f, c) }) {
					held = append(held, "a fault that names none of "+strings.Join(p.row, ", ")+": "+f)
				}
			case !strings.Contains(f, p.words[0]):
				held = append(held, "a fault of another hold: "+f)
			}
		}
		if len(held) > 0 {
			departs[p.heading+": "+p.words[0]] = held
		}
	}
	return departs
}

// Each entry point the reader asks, its answer put to another in the first case that asks it,
// fails that case: no answer is asked and left unjudged.
func TestEachEntryPlantedWrongFails(t *testing.T) {
	if survivors := plantedWrongSurvivors(openHub(portAdapter(), "")); len(survivors) > 0 {
		t.Fatal(survivors)
	}
}

func plantedWrongSurvivors(h *Hub) []string {
	var survivors []string
	first := askedFirst(h)
	for _, name := range sortedKeys(first) {
		if strings.HasPrefix(name, "held by no write") || strings.HasPrefix(name, "set aside: ") ||
			strings.HasPrefix(name, "by ") || slices.Contains(noted, name) {
			continue
		}
		c := first[name]
		h.plant = plant{answer: func(_, tallied string, o outcome) outcome {
			if tallied == name {
				return flipped(o)
			}
			return o
		}}
		differs := h.judged(c)
		h.plant = plant{}
		if len(differs) == 0 {
			survivors = append(survivors, name+" of "+c.ID)
		}
	}
	return survivors
}

// Each entry point the reader does not ask, in the first case that asks it, fails that case by
// the tally: the shape of a case asks it.
func TestEachEntryLeftOutFails(t *testing.T) {
	if survivors := leftOutSurvivors(openHub(portAdapter(), "")); len(survivors) > 0 {
		t.Fatal(survivors)
	}
}

func leftOutSurvivors(h *Hub) []string {
	var survivors []string
	first := askedFirst(h)
	for _, name := range sortedKeys(first) {
		c := first[name]
		member := leftOut(h.adapter.Formats[c.Format], c, name)
		if member == "" {
			continue
		}
		h.plant = plant{drop: map[string]bool{member: true}}
		differs := h.judged(c)
		h.plant = plant{}
		if !slices.ContainsFunc(differs, func(d string) bool { return strings.HasPrefix(d, "the shape asks ") }) {
			survivors = append(survivors, member+" of "+c.ID)
		}
	}
	return survivors
}

// A format made with the reader's caller refusals that answers the library's refusals fails
// every refused case it is asked, by that hold.
func TestALibraryRefusalInPlaceOfACallersFails(t *testing.T) {
	if passed := callerAsLibraryPassed(openHub(portAdapter(), "")); len(passed) > 0 {
		t.Fatal(passed)
	}
}

// callerAsLibraryPassed is each refused case of the sample that passes where the format made
// with the reader's caller refusals answers the library's refusals.
func callerAsLibraryPassed(h *Hub) []string {
	sample := callerSample(h)
	callers := false
	for _, fa := range h.adapter.Formats {
		callers = callers || fa.Refusals[0] != nil
	}
	if !callers {
		return nil
	}
	if len(sample) == 0 {
		return []string{"no case asks a caller's refusal"}
	}
	h.plant = plant{callerAsLibrary: true}
	defer func() { h.plant = plant{} }()
	var passed []string
	for _, c := range sample {
		if !slices.ContainsFunc(h.judged(c), func(d string) bool {
			return strings.Contains(d, "the library's refusal, and not the reader's caller refusal")
		}) {
			passed = append(passed, c.ID)
		}
	}
	return passed
}

// A run held to figures one off the adapter's has a fault of each, by its name.
func TestTheFiguresOfTheAdapterAreHeld(t *testing.T) {
	a := portAdapter()
	l := portLine()
	for _, name := range sortedKeys(a.Counts.Asked)[:5] {
		wrong := map[string]int{}
		for k, v := range a.Counts.Asked {
			wrong[k] = v
		}
		wrong[name]++
		faults := figureFaults(Counts{a.Counts.Run, a.Counts.Skipped, wrong}, l)
		want := fmt.Sprintf("the run asked %s %d times, and the adapter states %d", name, wrong[name]-1, wrong[name])
		if !slices.Equal(faults, []string{want}) {
			t.Fatal(faults)
		}
	}
	if faults := figureFaults(Counts{a.Counts.Run + 1, a.Counts.Skipped, a.Counts.Asked}, l); !slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(f, "the run judged") }) {
		t.Fatal(faults)
	}
}

// The adapter's figures are those a count of the case files makes, asking no entry point, exactly,
// but the names left to the run alone; the by names are held to the count with the writes again
// beside it.
func TestTheFiguresAreCountedFromTheCases(t *testing.T) {
	if departs := countedDeparts(t, portHub()); len(departs) > 0 {
		t.Fatal(departs)
	}
}

// countedDeparts is where the adapter's figures depart from a count of the case files.
// valueAlone is the formats a write that is a function is asked under: of a function of the value
// alone, none made with one of the reader's caller refusals (judgeWrites).
func valueAlone(fa *FormatAdapter, fn any, under []string) []string {
	t := reflect.TypeOf(fn)
	if fa.Factory == nil || (t.NumIn() > 0 && reflect.TypeOf(fa.Factory).Out(0).AssignableTo(t.In(0))) {
		return under
	}
	return slices.DeleteFunc(slices.Clone(under), func(n string) bool {
		return n == callersName(fa) || n == readAloneName(fa) || n == writeAloneName(fa)
	})
}

func countedDeparts(t testing.TB, h *Hub) []string {
	a := h.adapter
	found := counted(t, h)
	var departs []string
	for _, name := range sortedKeys(union(a.Counts.Asked, found)) {
		if !isRunAlone(name) && !strings.HasPrefix(name, "by ") && !slices.Contains(a.FieldsAsks, name) && a.Counts.Asked[name] != found[name] {
			departs = append(departs, fmt.Sprintf("%s: the adapter states %d, and the cases count %d", name, a.Counts.Asked[name], found[name]))
		}
	}
	departs = append(departs, byFaults(a.Counts.Asked, found)...)
	skipped, by := 0, map[string]int{}
	for _, c := range h.cases() {
		if marks := h.skippedBy(c); len(marks) > 0 {
			skipped++
			for _, m := range marks {
				by[m]++
			}
		}
	}
	for _, name := range sortedKeys(union(by, a.Counts.Skipped)) {
		if by[name] != a.Counts.Skipped[name] {
			departs = append(departs, fmt.Sprintf("the cases of %s skipped: the adapter states %d, and the cases count %d", name, a.Counts.Skipped[name], by[name]))
		}
	}
	if a.Counts.Run+skipped != len(h.cases()) {
		departs = append(departs, fmt.Sprintf("%d run and %d skipped of %d cases", a.Counts.Run, skipped, len(h.cases())))
	}
	return departs
}

// Each difference the adapter states fails where the port answers as the hub does, and no case it
// lists is missing.
func TestAnAllowedDifferenceIsJudgedBothWays(t *testing.T) {
	h := portHub()
	byID := map[string]*Case{}
	for _, c := range h.cases() {
		byID[c.ID] = c
	}
	for _, name := range sortedKeys(h.adapter.Differences) {
		c := byID[name]
		if c == nil {
			t.Fatalf("the difference %s is no case", name)
		}
		if differs := h.judged(c); len(differs) > 0 {
			t.Fatal(differs)
		}
	}
}

// The libraries of the family, by their hubs' names but the prefix.
var libraries = []string{"iregex", "unicode-identifier", "uuid", "bytes", "datetime", "http", "internet",
	"number", "jsonpointer", "unicode-units", "http-structuredfields", "structuredfields"}

// The shared files name no library of the family: a word of one port in them is a word every port
// copies. The adapter is the one file that names its library.
func TestTheSharedFilesNameNoLibrary(t *testing.T) {
	named := regexp.MustCompile(`ltr8[-_.](?:io/)?(?:` + strings.Join(libraries, "|") + `)\b`)
	for _, name := range sharedFiles {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if found := named.FindAllString(string(data), -1); len(found) > 0 {
			t.Errorf("%s names %v", name, found)
		}
	}
	entries, _ := os.ReadDir(".")
	var files []string
	for _, e := range entries {
		files = append(files, e.Name())
	}
	if want := append(slices.Clone(sharedFiles), "adapter_test.go"); !slices.Equal(sortedKeys(setOf(files)), sortedKeys(setOf(want))) {
		t.Fatalf("the reader's directory holds %v, and the reader is %v", files, want)
	}
	if !named.MatchString("as ltr8-" + "internet's length of a text") {
		t.Fatal("the pattern finds no name")
	}
}

// No test of the reader skips: a suite not fetched, a tool that fails and a capability declared
// each fail or are counted, and never pass as skipped.
func TestNoTestIsSkipped(t *testing.T) {
	skip := regexp.MustCompile(`\.Skip` + `(f|Now)?\(`)
	for _, name := range append(slices.Clone(sharedFiles), "adapter_test.go") {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if found := skip.FindAllString(string(data), -1); len(found) > 0 {
			t.Errorf("%s skips: %v", name, found)
		}
	}
	if testing.Short() {
		t.Fatal("the reader runs in full, and -short is no part of it")
	}
}

// A selection of the tests that leaves out the whole suite's is refused before any test runs.
func TestASelectionThatLeavesOutTheSuiteIsRefused(t *testing.T) {
	for _, s := range []struct {
		run, skip string
		short     bool
		refused   bool
	}{
		{"", "", false, false},
		{"TestTheSuitePasses|TestTheMadeUpSuitePasses", "", false, false},
		{"TestTheSuite", "", false, false},
		{"TestTheSuitePasses/none", "", false, false},
		{"", "TestTheMadeUpSuitePasses", false, false},
		{"TestTheMadeUpSuitePasses", "", false, true},
		{"^TestTheSuitePassesNot$", "", false, true},
		{"[", "", false, true},
		{"", "TestTheSuitePasses", false, true},
		{"", "Suite", false, true},
		{"", "", true, true},
		{"TestTheSuitePasses", "", true, true},
	} {
		if fault := selectionFault(s.run, s.skip, s.short); (fault != "") != s.refused {
			t.Errorf("-run %q -skip %q -short %v: %q", s.run, s.skip, s.short, fault)
		}
	}
}
