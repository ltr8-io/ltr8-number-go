package hubsuite_test

// One of the shared files of the reader (reader_test.go names them). It runs a suite and
// reports its line.

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A Line is the suite's line: what the run read and judged, and what it found.
type Line struct {
	commit                    string
	files, cases, run, passed int
	failed                    map[string][]string
	differences               int
	// The cases each declaration skips, and the cases skipped, each once however many skip it.
	skipped      map[string]int
	skippedCases int
	faults       []string
	asked        map[string]int
	notes        []string
	// Each string of a value set aside as no caller's text, with the cases that hold it.
	aside map[string][]string
}

func (l *Line) ok() bool { return len(l.failed) == 0 && len(l.faults) == 0 }

func (l *Line) text() string {
	var skipped []string
	for _, n := range sortedKeys(l.skipped) {
		skipped = append(skipped, fmt.Sprintf("%s %d", n, l.skipped[n]))
	}
	if skipped == nil {
		skipped = []string{"none"}
	}
	lines := []string{fmt.Sprintf("the suite of %s: %d files, %d cases, %d run, %d passed, %d failed, %d listed as differences; %d skipped, by declaration: %s; %d faults",
		l.commit, l.files, l.cases, l.run, l.passed, len(l.failed), l.differences, l.skippedCases, strings.Join(skipped, ", "), len(l.faults))}
	for _, f := range l.faults {
		lines = append(lines, "fault: "+f)
	}
	for _, name := range sortedKeys(l.failed) {
		differs := l.failed[name]
		for i, d := range differs {
			if i == 8 {
				lines = append(lines, fmt.Sprintf("failed: %s: and %d more", name, len(differs)-8))
				break
			}
			lines = append(lines, "failed: "+name+": "+d)
		}
	}
	for _, n := range l.notes {
		lines = append(lines, "note: "+n)
	}
	return strings.Join(lines, "\n")
}

// skippedBy is the declarations that skip a case: each capability it marks that the adapter
// declares the port lacks, but those of an answer, which the case is still run for.
func (h *Hub) skippedBy(c *Case) []string {
	var out []string
	for m := range h.marks(c) {
		if _, ok := h.adapter.Declared[m]; ok && !slices.Contains(answerCapabilities, m) {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// run judges every case of the hub that no declaration skips, and reports; figures holds the run
// to the adapter's counts. A run of some of the cases alone (whole false) holds nothing that only
// every case could clear: the figures, the names of the package asked, the differences listed and
// the questions of the README's own sections.
func (h *Hub) run(figures, whole bool, only func(*Case) bool) *Line {
	a := h.adapter
	l := &Line{commit: a.Pin, failed: map[string][]string{}, skipped: map[string]int{},
		asked: map[string]int{}, aside: map[string][]string{}}
	l.faults = append(l.faults, h.faults...)
	l.files = len(h.families)
	h.tally = newTally()
	for _, f := range h.families {
		for _, fault := range f.faults {
			l.faults = append(l.faults, f.name+": "+fault)
		}
		for _, c := range f.cases {
			if only != nil && !only(c) {
				continue
			}
			l.cases++
			if skip := h.skippedBy(c); len(skip) > 0 {
				for _, s := range skip {
					l.skipped[s]++
				}
				l.skippedCases++
				continue
			}
			l.run++
			differs := h.judged(c)
			for _, name := range sortedKeys(h.tally.cased) {
				if each, ok := strings.CutPrefix(name, "set aside: "); ok {
					l.aside[each] = append(l.aside[each], c.ID)
				}
			}
			if _, ok := a.Differences[c.ID]; ok {
				l.differences++
			}
			if len(differs) > 0 {
				l.failed[c.ID] = differs
			} else {
				l.passed++
			}
		}
	}
	for k, v := range h.tally.run {
		if !strings.HasPrefix(k, "set aside: ") {
			l.asked[k] = v
		}
	}
	clean := h.readme != nil
	for _, f := range h.families {
		clean = clean && len(f.faults) == 0
	}
	if whole && clean {
		ids := map[string]bool{}
		for _, c := range h.cases() {
			ids[c.ID] = true
		}
		for _, name := range sortedKeys(a.Differences) {
			if !ids[name] {
				l.faults = append(l.faults, fmt.Sprintf("the adapter lists %s as a difference, and the suite has no such case", name))
			}
		}
		if figures {
			l.faults = append(l.faults, figureFaults(a.Counts, l)...)
			l.faults = append(l.faults, sectionFaults(a, l)...)
		}
		l.faults = append(l.faults, h.exportFaults(l)...)
		l.faults = append(l.faults, h.wrapsUnseen()...)
		l.faults = append(l.faults, h.continuesUnseen()...)
		l.faults = append(l.faults, h.stepsUnseen()...)
	}
	l.notes = append(l.notes, h.notes(l)...)
	return l
}

// sectionFaults is where the questions the adapter states of a section of the README were asked
// other times than it states.
func sectionFaults(a *Adapter, l *Line) []string {
	var faults []string
	for _, heading := range sortedKeys(a.Sections) {
		for _, name := range sortedKeys(a.Sections[heading].Asks) {
			if times := a.Sections[heading].Asks[name]; l.asked[name] != times {
				faults = append(faults, fmt.Sprintf("the run asked %s, of the section %s, %d times, and the adapter states %d", name, heading, l.asked[name], times))
			}
		}
	}
	return faults
}

// figureFaults is where a run's figures are not the adapter's: the cases run, those each
// declaration skips, and each entry point asked, exactly.
func figureFaults(counts Counts, l *Line) []string {
	var faults []string
	if l.run != counts.Run {
		faults = append(faults, fmt.Sprintf("the run judged %d cases, and the adapter states %d", l.run, counts.Run))
	}
	for _, name := range sortedKeys(union(l.skipped, counts.Skipped)) {
		if l.skipped[name] != counts.Skipped[name] {
			faults = append(faults, fmt.Sprintf("the run skipped %d cases of %s, and the adapter states %d", l.skipped[name], name, counts.Skipped[name]))
		}
	}
	for _, name := range sortedKeys(union(l.asked, counts.Asked)) {
		if l.asked[name] != counts.Asked[name] {
			faults = append(faults, fmt.Sprintf("the run asked %s %d times, and the adapter states %d", name, l.asked[name], counts.Asked[name]))
		}
	}
	for _, figures := range []map[string]int{counts.Skipped, counts.Asked} {
		for _, name := range sortedKeys(figures) {
			if n, ok := figures[name]; ok && n == 0 {
				faults = append(faults, fmt.Sprintf("the adapter states %s 0 times: a name the run does not ask is left out", name))
			}
		}
	}
	return faults
}

func union(a, b map[string]int) map[string]int {
	out := map[string]int{}
	for k := range a {
		out[k] = 0
	}
	for k := range b {
		out[k] = 0
	}
	return out
}

// wrapsUnseen is each refusal the adapter states a refusal may hold inside it that no refusal of
// the run held.
// continuesUnseen is a fault of each format whose accepted texts, read again with the adapter's
// Continues before or after them, never changed an answer on that side (continuesHeld): the
// characters are none the format reads.
func (h *Hub) continuesUnseen() []string {
	var faults []string
	for _, name := range sortedKeys(h.tally.continued) {
		seen := h.tally.continued[name]
		for side, where := range []string{"before", "after"} {
			if seen[side+1] == 0 {
				faults = append(faults, fmt.Sprintf("the adapter's Continues of %s, %q %s a text, changes the answer of none of the %d accepted texts read with it, and is no character the format reads", name, h.adapter.Formats[name].Continues[side], where, seen[0]))
			}
		}
	}
	return faults
}

func (h *Hub) wrapsUnseen() []string {
	var faults []string
	for t, inner := range h.adapter.Wraps {
		for _, i := range inner {
			if h.tally.wrapped[t.String()+" holds a "+i.String()] == 0 {
				faults = append(faults, fmt.Sprintf("the adapter states that a %s may hold a %s inside it, and no refusal of the run does", t, i))
			}
		}
	}
	slices.Sort(faults)
	return faults
}

// askedName is the name of the package a name of the tally asks: a function noted by the Asker,
// a method of a format with its form, or a function asked with its form.
func askedName(tallied string) string {
	name, _, _ := strings.Cut(tallied, "(")
	name, _, _ = strings.Cut(name, " ")
	return name
}

// exportFaults holds the package's exported functions and variables to the run both ways: each
// asked, as a factory, a standard format, a read, or a function the Asker noted, or set aside
// with why; each set aside an export the run does not ask; and each entry point the adapter
// states asked by some case.
func (h *Hub) exportFaults(l *Line) []string {
	a := h.adapter
	names, err := exportedNames(a.Source)
	if err != nil {
		return []string{"the library's source: " + err.Error()}
	}
	var fieldsFaults []string
	for _, n := range a.FieldsAsks {
		if !h.tally.byFields[n] {
			fieldsFaults = append(fieldsFaults, fmt.Sprintf("the adapter states %s asked by FieldsAsk, and the run's FieldsAsk never asked it", n))
		}
	}
	for _, n := range sortedKeys(h.tally.byFields) {
		if !slices.Contains(a.FieldsAsks, n) {
			fieldsFaults = append(fieldsFaults, fmt.Sprintf("FieldsAsk asked %s, which the adapter's FieldsAsks does not state", n))
		}
	}
	asked := map[string]bool{}
	for _, fa := range a.Formats {
		asked[factoryName(fa)] = true
		if fa.StandardName != "" {
			asked[fa.StandardName] = true
		}
	}
	for n, times := range l.asked {
		if times > 0 {
			asked[askedName(n)] = true
			if t, _, ok := strings.Cut(askedName(n), "."); ok && names[t] {
				asked[t] = true
			}
		}
	}
	// A write that is a method expression is asked by its type's name too.
	for _, fa := range a.Formats {
		for _, w := range fa.Writes {
			if w.Func != nil && asked[w.Name] {
				asked[qualifiedName(w.Func)] = true
			}
		}
	}
	// The exported methods of each type of the library a call answered, but a format's, which its
	// Unasked holds: as Type.Method.
	formats := map[reflect.Type]bool{}
	for _, fa := range a.Formats {
		if t := reflect.TypeOf(fa.Factory); t != nil && t.Kind() == reflect.Func && t.NumOut() > 0 {
			formats[t.Out(0)] = true
		}
	}
	for t := range h.tally.answered {
		if formats[t] || formats[reflect.PointerTo(t)] {
			continue
		}
		base := t
		for base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		set := t
		if t.Kind() != reflect.Pointer {
			set = reflect.PointerTo(t)
		}
		for i := range set.NumMethod() {
			names[base.Name()+"."+set.Method(i).Name] = true
		}
	}
	var faults []string
	for _, n := range sortedKeys(names) {
		if _, set := a.SetAside[n]; !asked[n] && !set {
			faults = append(faults, fmt.Sprintf("the export %s is neither asked nor set aside", n))
		}
	}
	tests := portTests(a.Source)
	for _, n := range sortedKeys(a.SetAside) {
		named := testName.FindString(a.SetAside[n])
		switch {
		case !names[n]:
			faults = append(faults, fmt.Sprintf("the adapter sets aside %s, which the package does not export", n))
		case asked[n]:
			faults = append(faults, fmt.Sprintf("the adapter sets aside %s, which the run asks", n))
		case a.SetAside[n] == "":
			faults = append(faults, fmt.Sprintf("the adapter sets aside %s, and not why", n))
		case named == "":
			faults = append(faults, fmt.Sprintf("the adapter sets aside %s, and names no test of the port that holds it", n))
		case !tests[named]:
			faults = append(faults, fmt.Sprintf("the adapter sets aside %s, held by %s, which is no test of the port", n, named))
		}
	}
	for _, name := range sortedKeys(a.Formats) {
		fa := a.Formats[name]
		var entries []string
		for _, r := range fa.Reads {
			if !r.function() {
				entries = append(entries, r.Name)
				continue
			}
			// A function is asked by the name of each form it gives.
			for form, fn := range r.Func {
				if fn != nil {
					entries = append(entries, r.formName(Form(form)))
				}
			}
		}
		for _, w := range fa.Writes {
			entries = append(entries, w.Name, w.Check)
		}
		if fa.WriteText != nil {
			entries = append(entries, fa.WriteText.Name, fa.WriteText.Check)
		}
		for _, e := range entries {
			if e != "" && !asked[e] && !slices.ContainsFunc(sortedKeys(l.asked), func(n string) bool { return strings.HasPrefix(n, e) }) {
				faults = append(faults, fmt.Sprintf("the adapter's entry %s of %s is asked by no case", e, name))
			}
		}
	}
	return append(faults, fieldsFaults...)
}

// notes is what the adapter leaves unset or unasked, each a line a reader of the run can check.
// First, under a heading of their own, what no reader can hold, for the port's assessor to read
// against the hub's README and its capability declarations: the sections the adapter says ask a
// port nothing, the forms a read has not, the holds of a destination a write that is a function
// is not asked, the values each write's Args declined, and each container a refusal held that the
// walk read in part. Then, apart, the sections whose tables the reader reads and holds.
// testName is the name of a test of the port, as a reason for an export set aside names it.
var testName = regexp.MustCompile(`\bTest[A-Z0-9_]\w*`)

// portTests is the names of the tests of the port: of the test files of the library's directory
// and those within it, or of the directory of its one file.
func portTests(source string) map[string]bool {
	tests := map[string]bool{}
	root := source
	if info, err := os.Stat(source); err == nil && !info.IsDir() {
		root = filepath.Dir(source)
	}
	declared := regexp.MustCompile(`(?m)^func (Test[A-Z0-9_]\w*)\(t \*testing\.T\)`)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && path != root && strings.HasPrefix(d.Name(), "."):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, "_test.go"):
			return nil
		}
		if data, err := os.ReadFile(path); err == nil {
			for _, m := range declared.FindAllStringSubmatch(string(data), -1) {
				tests[m[1]] = true
			}
		}
		return nil
	})
	return tests
}

func (h *Hub) notes(l *Line) []string {
	var out, claimed []string
	a := h.adapter
	tabled := map[string][]string{}
	if h.readme != nil {
		tabled = h.readme.tabledIn
	}
	for _, heading := range sortedKeys(a.Sections) {
		s := a.Sections[heading]
		switch {
		case s.Asks == nil && len(tabled[heading]) > 0:
			claimed = append(claimed, fmt.Sprintf("NOT HELD: the section %s, beside its tables: %s", heading, s.Why))
		case s.Asks == nil:
			claimed = append(claimed, fmt.Sprintf("NOT HELD: the section %s: %s", heading, s.Why))
		}
	}
	for _, name := range sortedKeys(a.Formats) {
		fa := a.Formats[name]
		for _, r := range fa.Reads {
			for form := range formNames {
				if !r.hasForm(Form(form)) {
					claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: the read %s has no form of %s, and no case is asked in it", name, r.Name, formNames[form]))
				}
			}
			if r.BytesAlone && r.hasForm(FormBytes) {
				claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: the read %s of octets takes no range, and no case is asked of octets in a range", name, r.Name))
			}
		}
		if _, read := h.tally.continued[name]; !read && !fa.Listing.NoText && slices.ContainsFunc(fa.Reads, func(r Read) bool { return r.hasForm(FormRange) }) {
			claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: no accepted text was read with the adapter's Continues beside it, so that they are not held to be characters the format reads", name))
		}
		if fa.HiddenParts == nil {
			claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: the adapter names no part of the input a refusal must not hold whatever its length, so that a run of one or two code points of printable ASCII, apart from the whole text, as a copy of every other character, is held by no hold", name))
		} else {
			claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: the parts of the input a refusal must not hold whatever their length are the adapter's, %s, which the reader cannot judge", name, funcName(fa.HiddenParts)))
		}
		if len(fa.Writes) > 0 {
			claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: a write's refusal is held to no run of three code points of the text it writes, or would, which the reader spells, but to the text whole; a run of a string of the value is held where it moves the refusal's words", name))
		}
		for _, w := range fa.Writes {
			if w.Func != nil {
				claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: the write %s is a function, which takes no destination: dst's octets kept, dst given back as it was on a refusal, and nothing written past its length are not asked of it", name, w.Name))
			}
		}
	}
	for _, name := range sortedKeys(h.tally.underNoOption) {
		format, entry, _ := strings.Cut(name, ": ")
		out = append(out, fmt.Sprintf("%s: %s, under no option (%s), held to the standard format's answer in %d asks of a case of options", format, entry, h.adapter.Formats[format].UnderNoOption[entry], h.tally.underNoOption[name]))
	}
	for _, name := range sortedKeys(h.tally.declined) {
		format, write, _ := strings.Cut(name, ": ")
		claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: %d values declined by the adapter, for %s", name, h.tally.declined[name], h.adapter.Formats[format].Declines[write].Why))
	}
	for _, where := range sortedKeys(h.tally.deep) {
		claimed = append(claimed, fmt.Sprintf("NOT HELD: what %s holds lies deeper than %d steps, and was not read, %d times", where, walkDepth, h.tally.deep[where]))
	}
	if strings.HasPrefix(h.pinHeld, "NOT HELD") {
		claimed = append(claimed, h.pinHeld)
	}
	for _, words := range sortedKeys(h.tally.unheld) {
		claimed = append(claimed, "NOT HELD: "+strings.ReplaceAll(words, "{n}", strconv.Itoa(h.tally.unheld[words])))
	}
	for _, where := range sortedKeys(h.tally.cut) {
		claimed = append(claimed, fmt.Sprintf("NOT HELD: %s held more than %d items, and was read to them, %d times", where, walkBound, h.tally.cut[where]))
	}
	for _, name := range sortedKeys(a.Formats) {
		for _, option := range sortedKeys(a.Formats[name].Listing.InForce) {
			claimed = append(claimed, fmt.Sprintf("NOT HELD: %s: %s is in force where a case does not set it, by the adapter's rule: %s", name, option, a.Formats[name].Listing.InForce[option]))
		}
	}
	if len(claimed) > 0 {
		out = append(out, fmt.Sprintf("NOT HELD: %d claims of the adapter and objects the run read in part; no reader can hold them, and an assessor reads each against the hub's README and its capability declarations:", len(claimed)))
		out = append(out, claimed...)
	}
	if strings.HasPrefix(h.pinHeld, "HELD") {
		out = append(out, h.pinHeld)
	}
	if h.readme != nil {
		for _, heading := range h.readme.sections {
			if kinds := tabled[heading]; len(kinds) > 0 && !slices.Contains(readHeadings, heading) {
				out = append(out, fmt.Sprintf("HELD: the section %s: its tables of each %s are read and held to the adapter's listing both ways", heading, strings.Join(kinds, " and each ")))
			}
		}
	}
	for _, name := range sortedKeys(a.Declared) {
		out = append(out, fmt.Sprintf("declared %s: %s", name, a.Declared[name]))
	}
	for _, t := range slices.SortedFunc(maps.Keys(a.Members), func(x, y reflect.Type) int { return strings.Compare(x.String(), y.String()) }) {
		serves := map[string][]string{}
		for m, formats := range a.Members[t] {
			key := strings.Join(formats, ", ")
			serves[key] = append(serves[key], m)
		}
		for _, formats := range sortedKeys(serves) {
			slices.Sort(serves[formats])
			out = append(out, fmt.Sprintf("%s: %s asked of %s alone, and set aside of its other formats", t, strings.Join(serves[formats], ", "), formats))
		}
	}
	for _, name := range sortedKeys(a.Formats) {
		fa := a.Formats[name]
		// The methods set aside, one line for each reason.
		why := map[string][]string{}
		for _, m := range sortedKeys(fa.Unasked) {
			why[fa.Unasked[m]] = append(why[fa.Unasked[m]], m)
		}
		for _, reason := range sortedKeys(why) {
			out = append(out, fmt.Sprintf("%s: %s not asked: %s", name, strings.Join(why[reason], ", "), reason))
		}
		for _, r := range fa.Reads {
			if r.NoCaller != "" {
				out = append(out, fmt.Sprintf("%s: the read %s is held to the library's own refusal of the format with the reader's caller refusals: %s", name, r.Name, r.NoCaller))
			}
		}
		if fa.Refusals[0] == nil {
			out = append(out, name+": takes no caller's refusal")
		}
		if fa.WriteText == nil {
			out = append(out, name+": has no write of a text")
		}
		if fa.Aside != nil {
			out = append(out, fmt.Sprintf("%s: the strings of a value it sets aside are %s", name, fa.Aside.What))
		}
	}
	for _, n := range sortedKeys(a.SetAside) {
		out = append(out, fmt.Sprintf("the export %s is set aside: %s", n, a.SetAside[n]))
	}
	for _, key := range sortedKeys(a.Untabled) {
		out = append(out, fmt.Sprintf("the %s is stated in prose, under %s", key, a.Untabled[key]))
	}
	for _, name := range sortedKeys(a.Uncased) {
		for _, each := range sortedKeys(a.Uncased[name]) {
			out = append(out, fmt.Sprintf("%s: no case states %s: %s", name, each, a.Uncased[name][each]))
		}
	}
	if h.readme != nil {
		for _, reason := range sortedKeys(h.readme.noCase) {
			out = append(out, fmt.Sprintf("the writer's reason %s has no case: %s", reason, h.readme.noCase[reason]))
		}
	}
	for _, each := range sortedKeys(l.aside) {
		out = append(out, fmt.Sprintf("set aside as no caller's text: %s, of %s", strconv.QuoteToASCII(each), strings.Join(l.aside[each], ", ")))
	}
	for _, heading := range sortedKeys(a.Sections) {
		if asks := a.Sections[heading].Asks; asks != nil {
			var parts []string
			for _, n := range sortedKeys(asks) {
				parts = append(parts, fmt.Sprintf("%s %d times", n, asks[n]))
			}
			out = append(out, fmt.Sprintf("the section %s is asked through %s", heading, strings.Join(parts, ", ")))
		}
	}
	for _, name := range sortedKeys(l.asked) {
		if strings.HasPrefix(name, "held by no write") {
			out = append(out, fmt.Sprintf("%d values %s", l.asked[name], name))
		}
	}
	return out
}
