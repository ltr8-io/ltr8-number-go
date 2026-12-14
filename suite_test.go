package number_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// This file reads the conformance suite of an ltr8 hub, by the contract its
// conformance/cases/README.md states, and knows nothing of numbers. hub_test.go asks the cases.

const suiteVersion = "2"

// A suiteFormat is what a hub's README lists for one of its formats.
type suiteFormat struct {
	options     []string
	reasons     []string
	constraints []string // Those of an option or a rule.
	defaults    []string // Of the constraints, those that hold where the case does not set them.
	writes      bool     // Whether an accepted text states what its value is written as.
}

type suiteCase struct {
	id      string
	format  string
	options map[string]json.RawMessage

	// The bytes of the input or of the octets.
	text    string
	hasText bool

	// Whether a text of the case holds a lone surrogate, which no bytes do. Those in text are then of
	// another text, and the case is not asked.
	loneSurrogate bool

	value    json.RawMessage
	accepted json.RawMessage
	written  *string

	reason        string
	index         int // In bytes of the text. -1 where the case states none.
	constraint    string
	refusesOption bool
}

// readSuite reads every case of a hub's suite. What the contract does not describe is a fault, and
// is in the error beside the cases that are well formed.
func readSuite(hub string, formats map[string]suiteFormat) ([]suiteCase, error) {
	dir := filepath.Join(hub, "conformance", "cases")
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return nil, err
	}
	contract, _, _ := strings.Cut(string(readme), "<!-- common: begin -->")
	version := regexp.MustCompile(`(?m)^The cases are written to version (\d+) of the case format\.$`).
		FindStringSubmatch(contract)
	if version == nil {
		return nil, errors.New("the hub's README does not state the version of its cases")
	}
	if version[1] != suiteVersion {
		return nil, fmt.Errorf("the suite is of version %s, and this reads version %s", version[1], suiteVersion)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cases []suiteCase
	var faults []error
	ids := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			faults = append(faults, fmt.Errorf("%s: no regular file", name))
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		family := strings.TrimSuffix(name, ".json")
		lines, err := readFamily(raw, family)
		if err != nil {
			faults = append(faults, fmt.Errorf("%s: %w", name, err))
			continue
		}
		for i, line := range lines {
			c, err := readCase(line, family, formats)
			if err == nil && ids[c.id] {
				err = errors.New("an id that appears twice")
			}
			if err != nil {
				faults = append(faults, fmt.Errorf("%s: case %d, %q: %w", name, i+1, c.id, err))
				continue
			}
			ids[c.id] = true
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		faults = append(faults, errors.New("the suite holds no case"))
	}
	return cases, errors.Join(faults...)
}

func readFamily(raw []byte, family string) ([]json.RawMessage, error) {
	for i, c := range raw {
		if c != '\n' && (c < 0x20 || c > 0x7e) {
			return nil, fmt.Errorf("byte %d is neither printable ASCII nor a line feed", i)
		}
	}
	if err := refuseNull(raw); err != nil {
		return nil, err
	}
	file, err := object(raw, []string{"family", "about", "cases"}, nil)
	if err != nil {
		return nil, err
	}
	var name, about string
	var cases []json.RawMessage
	if err := errors.Join(json.Unmarshal(file["family"], &name), json.Unmarshal(file["about"], &about),
		json.Unmarshal(file["cases"], &cases)); err != nil {
		return nil, err
	}
	if name != family {
		return nil, fmt.Errorf("its family is %q", name)
	}
	return cases, nil
}

func refuseNull(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	for {
		token, err := decoder.Token()
		switch {
		case err != nil:
			return nil // The end, or a breach of JSON that the reading of the object finds.
		case token == nil:
			return errors.New("it holds a null")
		}
	}
}

// object reads a JSON object that holds every key required, and no key but those and the optional.
// encoding/json would take a key of another case for a field of a struct.
func object(raw json.RawMessage, required, optional []string) (map[string]json.RawMessage, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, err
	}
	for _, key := range required {
		if _, ok := members[key]; !ok {
			return nil, fmt.Errorf("no key %q", key)
		}
	}
	for key := range members {
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			return nil, fmt.Errorf("a key %q, which the contract does not name", key)
		}
	}
	return members, nil
}

var caseName = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*$`)

func readCase(raw json.RawMessage, family string, formats map[string]suiteFormat) (suiteCase, error) {
	c := suiteCase{index: -1}
	members, err := object(raw, []string{"id", "format"},
		[]string{"options", "input", "octets", "value", "refused", "accepted", "written"})
	if err != nil {
		return c, err
	}
	var content any
	if err := errors.Join(json.Unmarshal(members["id"], &c.id),
		json.Unmarshal(members["format"], &c.format), json.Unmarshal(raw, &content)); err != nil {
		return c, err
	}
	c.loneSurrogate = holdsLoneSurrogate(content)
	if name, ok := strings.CutPrefix(c.id, family+"."); !ok || !caseName.MatchString(name) {
		return c, errors.New("an id that is not of its family")
	}
	format, ok := formats[c.format]
	if !ok {
		return c, fmt.Errorf("a format %q, which the hub does not list", c.format)
	}
	if options, ok := members["options"]; ok {
		if c.options, err = object(options, nil, format.options); err != nil {
			return c, fmt.Errorf("options: %w", err)
		}
	}

	has := func(key string) bool { _, ok := members[key]; return ok }
	count := func(keys ...string) (n int) {
		for _, key := range keys {
			if has(key) {
				n++
			}
		}
		return n
	}
	subjects := count("input", "octets", "value")
	if subjects > 1 || count("refused", "accepted") > 1 || has("refused") && has("written") {
		return c, errors.New("two keys of which one is allowed")
	}
	if has("value") && (has("accepted") || !has("refused") && !has("written")) ||
		!has("value") && count("refused", "accepted") != 1 {
		return c, errors.New("the keys of no case")
	}
	if has("accepted") && has("written") != format.writes {
		return c, errors.New("an accepted text with a written that its format does not write, or without one that it does")
	}

	var points []rune
	switch {
	case has("input"):
		if points, err = readText(members["input"]); err != nil {
			return c, fmt.Errorf("input: %w", err)
		}
		c.text, c.hasText = string(points), true
	case has("octets"):
		var digits string
		if err := json.Unmarshal(members["octets"], &digits); err != nil {
			return c, err
		}
		octets, err := hex.DecodeString(digits)
		if err != nil || strings.ToLower(digits) != digits {
			return c, errors.New("octets that are not lower-case base16")
		}
		c.text, c.hasText = string(octets), true
	}
	c.value, c.accepted = members["value"], members["accepted"]
	if has("written") {
		points, err := readText(members["written"])
		if err != nil {
			return c, fmt.Errorf("written: %w", err)
		}
		written := string(points)
		c.written = &written
	}
	if has("refused") {
		if err := c.readRefusal(members["refused"], format, points, has("input")); err != nil {
			return c, fmt.Errorf("refused: %w", err)
		}
	}
	if subjects == 0 && !c.refusesOption {
		return c, errors.New("nothing is asked")
	}
	return c, nil
}

func (c *suiteCase) readRefusal(raw json.RawMessage, format suiteFormat, points []rune, ofPoints bool) error {
	members, err := object(raw, nil, []string{"reason", "index", "constraint", "options"})
	if err != nil {
		return err
	}
	if options, ok := members["options"]; ok {
		if string(options) != "true" || len(members) != 1 || c.hasText || c.value != nil {
			return errors.New("options refused beside something else")
		}
		c.refusesOption = true
		return nil
	}
	if constraint, ok := members["constraint"]; ok {
		if err := json.Unmarshal(constraint, &c.constraint); err != nil {
			return err
		}
		_, set := c.options[c.constraint]
		if len(members) != 1 || !slices.Contains(format.constraints, c.constraint) ||
			!set && !slices.Contains(format.defaults, c.constraint) {
			return fmt.Errorf("a constraint %q that does not hold here", c.constraint)
		}
		return nil
	}
	if err := json.Unmarshal(members["reason"], &c.reason); err != nil {
		return err
	}
	if !slices.Contains(format.reasons, c.reason) {
		return fmt.Errorf("a reason %q, which the hub does not list for the format", c.reason)
	}
	raw, ok := members["index"]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, &c.index); err != nil {
		return err
	}
	// An index counts code points where the case states the text by them, and Go counts bytes.
	length := len(c.text)
	if ofPoints {
		length = len(points)
	}
	if !c.hasText || c.index < 0 || c.index > length {
		return fmt.Errorf("an index, %d, outside the text", c.index)
	}
	if ofPoints {
		c.index = len(string(points[:c.index]))
	}
	return nil
}

func isSurrogate(r rune) bool { return 0xd800 <= r && r <= 0xdfff }

// The contract lets nothing but such a text be an array that holds an integer of that range.
func holdsLoneSurrogate(content any) bool {
	switch v := content.(type) {
	case []any:
		return slices.ContainsFunc(v, func(member any) bool {
			point, ok := member.(float64)
			return ok && 0xd800 <= point && point <= 0xdfff || holdsLoneSurrogate(member)
		})
	case map[string]any:
		return slices.ContainsFunc(slices.Collect(maps.Values(v)), holdsLoneSurrogate)
	}
	return false
}

// readText reads a text value: a string, or an array of code points one of which is a lone surrogate.
func readText(raw json.RawMessage) ([]rune, error) {
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		// encoding/json reads the escape of a lone surrogate as U+FFFD.
		escapes := strings.Count(strings.ReplaceAll(string(raw), `\\`, ""), `\ufffd`)
		if strings.Count(s, "\ufffd") != escapes {
			return nil, errors.New("a string that holds a lone surrogate")
		}
		return []rune(s), nil
	}
	var points []rune
	if err := json.Unmarshal(raw, &points); err != nil {
		return nil, err
	}
	for i, r := range points {
		if r < 0 || r > utf8.MaxRune {
			return nil, fmt.Errorf("%d is no code point", r)
		}
		if i > 0 && 0xd800 <= points[i-1] && points[i-1] <= 0xdbff && 0xdc00 <= r && r <= 0xdfff {
			return nil, errors.New("an array that holds a surrogate pair")
		}
	}
	if !slices.ContainsFunc(points, isSurrogate) {
		return nil, errors.New("an array that holds no lone surrogate")
	}
	return points, nil
}

// hubDirectory is the hub's checkout that scripts/fetch-references.sh makes, or the one that an
// environment variable names, so that a change to a suite can be tried before its commit is pinned.
func hubDirectory(t *testing.T, name, variable string) string {
	t.Helper()
	if dir := os.Getenv(variable); dir != "" {
		return dir
	}
	dir := filepath.Join(".references", "hubs", name)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the hub's suite is not here; ./scripts/fetch-references.sh fetches it: %v", err)
	}
	return dir
}

// A reader that took a breach of the contract for a case would hold the library to nothing there.
func TestTextValues(t *testing.T) {
	const backslash = "\x5c"
	for raw, want := range map[string][]rune{
		`"1"`:                      {'1'},
		`"` + backslash + `ufffd"`: {0xfffd},
		`[49, 55296]`:              {'1', 0xd800},
		`[56320, 55296]`:           {0xdc00, 0xd800},
		`"` + backslash + `ud83d` + backslash + `ude00"`: {0x1f600},
	} {
		if points, err := readText(json.RawMessage(raw)); err != nil || !slices.Equal(points, want) {
			t.Errorf("%s: got %U, %v, want %U", raw, points, err, want)
		}
	}
	for _, raw := range []string{`"` + backslash + `ud800"`, `[49]`, `[]`, `[55296, 56320]`, `[1114112, 55296]`, `[-1, 55296]`, `1`} {
		if points, err := readText(json.RawMessage(raw)); err == nil {
			t.Errorf("%s: got %U, want a fault", raw, points)
		}
	}
}
