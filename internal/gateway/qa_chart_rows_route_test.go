package gateway_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaCRGuideMark = "qa-cr-guide-mark-umbrageous"

const qaCRManifest = `{
  "id": "qa-cr",
  "name": "QA CR",
  "format_version": "7",
  "version": "1",
  "properties": [
    { "key": "heft", "type": "number", "name": "Heft", "description": "The fixture's heft." },
    { "key": "golf", "type": "category", "ordered": true, "name": "Golf",
      "description": "The fixture's golf, in order.",
      "values": [
        { "key": "gd", "name": "Gd" }, { "key": "gb", "name": "Gb" },
        { "key": "ga", "name": "Ga" }, { "key": "gc", "name": "Gc" } ] },
    { "key": "kilo", "type": "category", "ordered": false, "name": "Kilo",
      "description": "The fixture's kilo, in no order.",
      "values": [
        { "key": "kb", "name": "Kb" }, { "key": "ka", "name": "Ka" },
        { "key": "kc", "name": "Kc" } ] }
  ]
}`

var qaCRCharts = map[string]string{
	"alfa": `{
  "id": "alfa", "name": "Alfa", "description": "The fixture's alfa.",
  "visibility": "seen",
  "keys": [ { "name": "load", "number": true }, { "name": "golf", "category": "golf" } ],
  "answer": { "word": true, "numbers": ["spill", "extra"] },
  "rows": [
    { "up_to": 7, "answers": [
        { "up_to": "gb", "word": "soft", "spill": "0", "extra": "$load + 3" },
        { "word": "firm", "spill": "1", "extra": "2" } ] },
    { "up_to": 23, "answers": [
        { "up_to": "gd", "word": "firm", "spill": "$load - 7", "extra": "5" },
        { "up_to": "ga", "word": "hard", "spill": "4", "extra": "$load + $load" },
        { "word": "soft", "spill": "6", "extra": "0" } ] },
    { "answers": [
        { "word": "hard", "spill": "$load - 23", "extra": "9" } ] }
  ]
}`,
	"bravo": `{
  "id": "bravo", "name": "Bravo", "description": "The fixture's bravo.",
  "visibility": "seen",
  "keys": [ { "name": "kilo", "category": "kilo" } ],
  "answer": { "word": false, "numbers": ["tally"] },
  "rows": [
    { "is": "kc", "tally": "58" },
    { "is": "kb", "tally": "31" },
    { "is": "ka", "tally": "17" }
  ]
}`,
	"charlie": `{
  "id": "charlie", "name": "Charlie", "description": "The fixture's charlie.",
  "visibility": "seen",
  "keys": [ { "name": "mood", "words": ["sierra", "tango", "uniform"] } ],
  "answer": { "word": true, "numbers": [] },
  "rows": [
    { "is": "tango", "word": "wary" },
    { "is": "uniform", "word": "grim" },
    { "is": "sierra", "word": "calm" }
  ]
}`,
	"delta": `{
  "id": "delta", "name": "Delta", "description": "The fixture's delta.",
  "visibility": "dm",
  "keys": [
    { "name": "zzqmass", "number": true },
    { "name": "yonderkey", "words": ["vexillum", "quorblat", "snarfle"] } ],
  "answer": { "word": true, "numbers": ["plimsoll"] },
  "rows": [
    { "up_to": 137, "answers": [
        { "is": "quorblat", "word": "xyloquartz", "plimsoll": "$zzqmass + 4177" },
        { "is": "snarfle", "word": "brimbleton", "plimsoll": "6841" },
        { "is": "vexillum", "word": "frumentary", "plimsoll": "$zzqmass - 3119" } ] },
    { "up_to": 2749, "answers": [
        { "is": "vexillum", "word": "brimbleton", "plimsoll": "$zzqmass - 5281" },
        { "is": "quorblat", "word": "frumentary", "plimsoll": "9463" },
        { "is": "snarfle", "word": "xyloquartz", "plimsoll": "$zzqmass + 8527" } ] },
    { "answers": [
        { "is": "snarfle", "word": "frumentary", "plimsoll": "$zzqmass - 2749" },
        { "is": "vexillum", "word": "xyloquartz", "plimsoll": "7309" },
        { "is": "quorblat", "word": "brimbleton", "plimsoll": "$zzqmass + $zzqmass" } ] }
  ]
}`,
	"echo": `{
  "id": "echo", "name": "Echo", "description": "The fixture's echo.",
  "visibility": "seen",
  "keys": [ { "name": "tare", "number": true } ],
  "answer": { "word": true, "numbers": ["rest"] },
  "rows": [
    { "up_to": 4, "word": "thin", "rest": "$tare" },
    { "up_to": 19, "word": "even", "rest": "$tare - 4" },
    { "up_to": 60, "word": "thick", "rest": "19 - $tare" },
    { "word": "dense", "rest": "$tare - 60 + 2" }
  ]
}`,
	"foxtrot": `{
  "id": "foxtrot", "name": "Foxtrot", "description": "The fixture's foxtrot.",
  "visibility": "seen",
  "keys": [ { "name": "golf", "category": "golf" }, { "name": "tare", "number": true } ],
  "answer": { "word": false, "numbers": ["cut"] },
  "rows": [
    { "is": "gc", "answers": [
        { "up_to": 11, "cut": "$tare + 1" }, { "cut": "$tare - 11" } ] },
    { "is": "gd", "answers": [
        { "up_to": 26, "cut": "3" }, { "up_to": 52, "cut": "$tare - 26" }, { "cut": "8" } ] },
    { "is": "ga", "answers": [ { "cut": "$tare + 40" } ] },
    { "is": "gb", "answers": [
        { "up_to": 33, "cut": "33 - $tare" }, { "cut": "0" } ] }
  ]
}`,
	"hotel": `{
  "id": "hotel", "name": "Hotel", "description": "The fixture's hotel.",
  "visibility": "seen",
  "keys": [
    { "name": "mood", "words": ["sierra", "tango", "uniform"] },
    { "name": "kilo", "category": "kilo" } ],
  "answer": { "word": true, "numbers": [] },
  "rows": [
    { "is": "uniform", "answers": [
        { "is": "ka", "word": "north" }, { "is": "kb", "word": "south" },
        { "is": "kc", "word": "east" } ] },
    { "is": "sierra", "answers": [
        { "is": "kc", "word": "west" }, { "is": "ka", "word": "south" },
        { "is": "kb", "word": "up" } ] },
    { "is": "tango", "answers": [
        { "is": "kb", "word": "down" }, { "is": "kc", "word": "north" },
        { "is": "ka", "word": "east" } ] }
  ]
}`,
	"india": `{
  "id": "india", "name": "India", "description": "The fixture's india.",
  "visibility": "dm",
  "keys": [ { "name": "wobblekey", "number": true } ],
  "answer": { "word": true, "numbers": [] },
  "rows": [
    { "up_to": 5113, "word": "glimmerfen" },
    { "up_to": 86207, "word": "harrowgate" },
    { "word": "plovercrest" }
  ]
}`,
}

var qaCRHidden = map[string][]string{
	"delta": {
		"zzqmass", "yonderkey", "vexillum", "quorblat", "snarfle", "plimsoll",
		"xyloquartz", "brimbleton", "frumentary", "137", "2749",
		"4177", "6841", "3119", "5281", "9463", "8527", "7309",
	},
	"india": {"wobblekey", "5113", "86207", "glimmerfen", "harrowgate", "plovercrest"},
}

var qaCRShown = []string{"$load + $load", "tally", "uniform", "$tare - 60 + 2", "33 - $tare", "west"}

func qaCRChartsWith(change func(map[string]string)) map[string]string {
	charts := map[string]string{}
	for id, body := range qaCRCharts {
		charts[id] = body
	}
	if change != nil {
		change(charts)
	}
	return charts
}

func qaCRLoad(t *testing.T, charts map[string]string) *rules.Ruleset {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qa-cr")
	if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	files := map[string]string{"ruleset.json": qaCRManifest, "guide.md": "# QA CR\n\n" + qaCRGuideMark + "\n"}
	for id, body := range charts {
		files[filepath.Join("charts", id+".json")] = body
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return qaRRLoad(t, dir)
}

func qaCRDecode(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode: %v in %s", err, raw)
	}
	return v
}

func qaCRBody(t *testing.T, tbl *qaRRTable, role identity.Role) []byte {
	t.Helper()
	code, body := qaRRGet(t, tbl.url+"/api/ruleset", tbl.tokens[role])
	if code != http.StatusOK {
		t.Fatalf("/api/ruleset as %s: status %d: %s", role, code, body)
	}
	return body
}

func qaCRServedCharts(t *testing.T, body []byte) []map[string]json.RawMessage {
	t.Helper()
	raw, ok := qaRRObject(t, body)["charts"]
	if !ok {
		t.Fatalf("body holds no charts: %s", body)
	}
	var charts []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &charts); err != nil || charts == nil {
		t.Fatalf("charts not a list of objects (%v): %s", err, raw)
	}
	return charts
}

func qaCRServedChart(t *testing.T, body []byte, id string) map[string]json.RawMessage {
	t.Helper()
	var found map[string]json.RawMessage
	for _, c := range qaCRServedCharts(t, body) {
		if string(c["id"]) == strconv.Quote(id) {
			if found != nil {
				t.Fatalf("chart %q served twice", id)
			}
			found = c
		}
	}
	if found == nil {
		t.Fatalf("chart %q not served: %s", id, body)
	}
	return found
}

func qaCRRunsTheTable(role identity.Role) bool {
	return role == identity.RoleDM || role == identity.RoleAgent
}

func qaCRVisibility(t *testing.T, file string) string {
	t.Helper()
	var doc struct{ Visibility string }
	if err := json.Unmarshal([]byte(file), &doc); err != nil {
		t.Fatalf("fixture chart: %v", err)
	}
	return doc.Visibility
}

func qaCRByName(t *testing.T, file string) any {
	t.Helper()
	whole, ok := qaCRDecode(t, []byte(file)).(map[string]any)
	if !ok {
		t.Fatalf("fixture chart is no object: %s", file)
	}
	named := map[string]any{}
	for _, f := range []string{"id", "name", "description", "visibility"} {
		named[f] = whole[f]
	}
	return named
}

func TestQACRTheFixtureIsNotDegenerate(t *testing.T) {
	seen, dm := 0, 0
	for id, file := range qaCRCharts {
		if qaCRVisibility(t, file) == rules.ChartDM {
			dm++
		} else {
			seen++
		}
		for other, body := range qaCRCharts {
			if other == id {
				continue
			}
			for _, word := range qaCRHidden[id] {
				if strings.Contains(body, word) {
					t.Errorf("%q of %s also stands in %s", word, id, other)
				}
			}
		}
		for _, word := range qaCRHidden[id] {
			if strings.Contains(qaCRManifest, word) || strings.Contains(qaCRGuideMark, word) {
				t.Errorf("%q of %s also stands in the manifest or the guide", word, id)
			}
			if strings.Count(file, word) == 0 {
				t.Errorf("%q is not in %s", word, id)
			}
			named, err := json.Marshal(qaCRByName(t, file))
			if err != nil || bytes.Contains(named, []byte(word)) {
				t.Errorf("%q stands in what %s is named by (%v)", word, id, err)
			}
		}
	}
	if seen < 2 || dm < 2 || len(qaCRHidden) != dm {
		t.Fatalf("fixture holds %d seen and %d dm charts, %d with hidden words", seen, dm, len(qaCRHidden))
	}
}

// VTT-1433 VTT-1434
func TestQACREveryRoleIsAnsweredEachChartAsItsFileOrByName(t *testing.T) {
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		body := qaCRBody(t, tbl, role)
		served := qaCRServedCharts(t, body)
		if len(served) != len(qaCRCharts) {
			t.Errorf("as %s: %d charts served, the ruleset holds %d", role, len(served), len(qaCRCharts))
		}
		for id, file := range qaCRCharts {
			got, err := json.Marshal(qaCRServedChart(t, body, id))
			if err != nil {
				t.Fatalf("re-encode: %v", err)
			}
			want := qaCRDecode(t, []byte(file))
			whole := qaCRRunsTheTable(role) || qaCRVisibility(t, file) == rules.ChartSeen
			if !whole {
				want = qaCRByName(t, file)
			}
			if !reflect.DeepEqual(qaCRDecode(t, got), want) {
				t.Errorf("as %s: chart %s (whole %t) = %s, want %v", role, id, whole, got, want)
			}
		}
	}
}

// VTT-1434
func TestQACRAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart(t *testing.T) {
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range []identity.Role{identity.RolePlayer, identity.RoleSpectator} {
		body := qaCRBody(t, tbl, role)
		for id, words := range qaCRHidden {
			c := qaCRServedChart(t, body, id)
			fields := []string{}
			for f := range c {
				fields = append(fields, f)
			}
			slices.Sort(fields)
			if want := []string{"description", "id", "name", "visibility"}; !slices.Equal(fields, want) {
				t.Errorf("as %s: chart %s holds %v, want exactly %v", role, id, fields, want)
			}
			if string(c["visibility"]) != `"dm"` {
				t.Errorf("as %s: chart %s visibility = %s, want dm", role, id, c["visibility"])
			}
			for _, word := range words {
				if bytes.Contains(body, []byte(word)) {
					t.Errorf("as %s: the body holds %q of chart %s", role, word, id)
				}
			}
		}
		for _, word := range qaCRShown {
			if !bytes.Contains(body, []byte(word)) {
				t.Errorf("as %s: the body lacks %q of a seen chart", role, word)
			}
		}
	}
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		body := qaCRBody(t, tbl, role)
		for id, words := range qaCRHidden {
			for _, word := range append(slices.Clone(words), qaCRShown...) {
				if !bytes.Contains(body, []byte(word)) {
					t.Errorf("as %s: the body lacks %q (chart %s)", role, word, id)
				}
			}
		}
	}
}

// VTT-1433 VTT-1434
func TestQACRChartsAreServedSortedByID(t *testing.T) {
	want := []string{}
	for id := range qaCRCharts {
		want = append(want, id)
	}
	slices.Sort(want)
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		got := []string{}
		for _, c := range qaCRServedCharts(t, qaCRBody(t, tbl, role)) {
			var id string
			if err := json.Unmarshal(c["id"], &id); err != nil {
				t.Fatalf("as %s: chart id %s: %v", role, c["id"], err)
			}
			got = append(got, id)
		}
		if !slices.Equal(got, want) {
			t.Errorf("as %s: charts served in the order %v, want %v", role, got, want)
		}
	}
}

// VTT-1433 VTT-1434
func TestQACRAnAnswerOfNoNumberServesAnEmptyList(t *testing.T) {
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		body := qaCRBody(t, tbl, role)
		for _, id := range []string{"charlie", "hotel", "india"} {
			if id == "india" && !qaCRRunsTheTable(role) {
				continue
			}
			var answer map[string]json.RawMessage
			raw := qaCRServedChart(t, body, id)["answer"]
			if err := json.Unmarshal(raw, &answer); err != nil || answer == nil {
				t.Errorf("as %s: chart %s answer %s is no object (%v)", role, id, raw, err)
				continue
			}
			if got := string(bytes.TrimSpace(answer["numbers"])); got != "[]" {
				t.Errorf("as %s: chart %s numbers = %q, want []", role, id, got)
			}
			if got := string(bytes.TrimSpace(answer["word"])); got != "true" {
				t.Errorf("as %s: chart %s word = %q, want true", role, id, got)
			}
		}
		var answer map[string]json.RawMessage
		raw := qaCRServedChart(t, body, "bravo")["answer"]
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("as %s: bravo answer %s: %v", role, raw, err)
		}
		if got := string(bytes.TrimSpace(answer["word"])); got != "false" {
			t.Errorf("as %s: chart bravo word = %q, want false", role, got)
		}
	}
}

type qaCRKey struct {
	Name     string
	Number   bool
	Category string
	Words    []string
}

type qaCRRead struct {
	ID     string
	Keys   []qaCRKey
	Answer *struct {
		Word    *bool
		Numbers []string
	}
	Rows []map[string]json.RawMessage
}

type qaCRParser struct {
	src  string
	pos  int
	vars map[string]int
}

func (p *qaCRParser) skip() {
	for p.pos < len(p.src) && p.src[p.pos] == ' ' {
		p.pos++
	}
}

func (p *qaCRParser) word(ok func(byte) bool) string {
	start := p.pos
	for p.pos < len(p.src) && ok(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *qaCRParser) factor() (int, error) {
	p.skip()
	if p.pos < len(p.src) && p.src[p.pos] == '$' {
		p.pos++
		name := p.word(func(b byte) bool { return b == '_' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' })
		v, ok := p.vars[name]
		if !ok {
			return 0, fmt.Errorf("%q reads $%s, no number key", p.src, name)
		}
		return v, nil
	}
	digits := p.word(func(b byte) bool { return b >= '0' && b <= '9' })
	if digits == "" {
		return 0, fmt.Errorf("%q: no number at %d", p.src, p.pos)
	}
	return strconv.Atoi(digits)
}

func (p *qaCRParser) sum() (int, error) {
	total, err := p.factor()
	for err == nil {
		p.skip()
		if p.pos == len(p.src) {
			return total, nil
		}
		op := p.src[p.pos]
		if op != '+' && op != '-' {
			return 0, fmt.Errorf("%q: %q at %d", p.src, op, p.pos)
		}
		p.pos++
		var next int
		if next, err = p.factor(); op == '+' {
			total += next
		} else {
			total -= next
		}
	}
	return 0, err
}

func qaCRPick(rows []map[string]json.RawMessage, key qaCRKey, v rules.KeyValue, order []string) (map[string]json.RawMessage, error) {
	for _, row := range rows {
		is, hasIs := row["is"]
		upTo, hasUpTo := row["up_to"]
		switch {
		case hasIs && hasUpTo:
			return nil, fmt.Errorf("a row holds is and up_to")
		case hasIs:
			if string(is) == strconv.Quote(v.Word) {
				return row, nil
			}
		case !hasUpTo:
			return row, nil
		case key.Number:
			var bound int
			if err := json.Unmarshal(upTo, &bound); err != nil {
				return nil, fmt.Errorf("up_to %s over a number: %w", upTo, err)
			}
			if v.Number <= bound {
				return row, nil
			}
		default:
			var bound string
			if err := json.Unmarshal(upTo, &bound); err != nil {
				return nil, fmt.Errorf("up_to %s over words: %w", upTo, err)
			}
			at, to := slices.Index(order, v.Word), slices.Index(order, bound)
			if at < 0 || to < 0 {
				return nil, fmt.Errorf("%q or %q is not among %v", v.Word, bound, order)
			}
			if at <= to {
				return row, nil
			}
		}
	}
	return nil, fmt.Errorf("no row takes %+v of key %s", v, key.Name)
}

func qaCRAnswer(c *qaCRRead, orders map[string][]string, given []rules.KeyValue) (rules.Answer, error) {
	if c.Answer == nil || c.Answer.Word == nil || c.Answer.Numbers == nil || len(given) != len(c.Keys) {
		return rules.Answer{}, fmt.Errorf("chart %s serves no whole answer shape for %d keys", c.ID, len(given))
	}
	rows, vars := c.Rows, map[string]int{}
	var row map[string]json.RawMessage
	for i, key := range c.Keys {
		if key.Number {
			vars[key.Name] = given[i].Number
		}
		var err error
		if row, err = qaCRPick(rows, key, given[i], orders[key.Category]); err != nil {
			return rules.Answer{}, err
		}
		if i == len(c.Keys)-1 {
			break
		}
		var nested []map[string]json.RawMessage
		if err := json.Unmarshal(row["answers"], &nested); err != nil {
			return rules.Answer{}, fmt.Errorf("answers %s: %w", row["answers"], err)
		}
		rows = nested
	}
	out := rules.Answer{}
	if *c.Answer.Word {
		if err := json.Unmarshal(row["word"], &out.Word); err != nil {
			return out, fmt.Errorf("word %s: %w", row["word"], err)
		}
	}
	for _, name := range c.Answer.Numbers {
		var src string
		if err := json.Unmarshal(row[name], &src); err != nil {
			return out, fmt.Errorf("number %s = %s: %w", name, row[name], err)
		}
		n, err := (&qaCRParser{src: src, vars: vars}).sum()
		if err != nil {
			return out, err
		}
		out.Numbers = append(out.Numbers, n)
	}
	return out, nil
}

func qaCRBounds(rows []map[string]json.RawMessage, depth int) []int {
	out := []int{}
	for _, row := range rows {
		if depth > 0 {
			var nested []map[string]json.RawMessage
			_ = json.Unmarshal(row["answers"], &nested)
			out = append(out, qaCRBounds(nested, depth-1)...)
			continue
		}
		var bound int
		if raw, ok := row["up_to"]; ok && json.Unmarshal(raw, &bound) == nil {
			out = append(out, bound)
		}
	}
	return out
}

func qaCRValues(t *testing.T, rs *rules.Ruleset, c *qaCRRead, i int) []rules.KeyValue {
	t.Helper()
	key, out := c.Keys[i], []rules.KeyValue{}
	switch {
	case key.Number:
		bounds := qaCRBounds(c.Rows, i)
		if len(bounds) < 2 {
			t.Fatalf("chart %s: key %s has %d bounds, a degenerate fixture", c.ID, key.Name, len(bounds))
		}
		for _, b := range bounds {
			out = append(out, rules.KeyValue{Number: b - 2}, rules.KeyValue{Number: b}, rules.KeyValue{Number: b + 1})
		}
		out = append(out, rules.KeyValue{Number: slices.Max(bounds) + 700003})
	case key.Category != "":
		for _, v := range rs.Property(key.Category).Values {
			out = append(out, rules.KeyValue{Word: v.Key})
		}
	default:
		for _, w := range key.Words {
			out = append(out, rules.KeyValue{Word: w})
		}
	}
	if len(out) < 3 {
		t.Fatalf("chart %s: key %s has %d values, a degenerate fixture", c.ID, key.Name, len(out))
	}
	return out
}

func qaCROrders(t *testing.T, body []byte) map[string][]string {
	t.Helper()
	var props []struct {
		Key    string
		Values []struct{ Key string }
	}
	if err := json.Unmarshal(qaRRObject(t, body)["properties"], &props); err != nil {
		t.Fatalf("properties: %v", err)
	}
	orders := map[string][]string{}
	for _, p := range props {
		for _, v := range p.Values {
			orders[p.Key] = append(orders[p.Key], v.Key)
		}
	}
	return orders
}

func qaCRCompare(t *testing.T, rs *rules.Ruleset, body []byte, id string) int {
	t.Helper()
	raw, err := json.Marshal(qaCRServedChart(t, body, id))
	if err != nil {
		t.Fatalf("re-encode: %v", err)
	}
	served := &qaCRRead{}
	if err := json.Unmarshal(raw, served); err != nil {
		t.Fatalf("chart %s: %v in %s", id, err, raw)
	}
	orders := qaCROrders(t, body)
	combos := [][]rules.KeyValue{{}}
	for i := range served.Keys {
		next := [][]rules.KeyValue{}
		for _, head := range combos {
			for _, v := range qaCRValues(t, rs, served, i) {
				next = append(next, append(slices.Clone(head), v))
			}
		}
		combos = next
	}
	words := map[string]bool{}
	for _, given := range combos {
		want, err := rs.Charts[id].Lookup(given)
		if err != nil {
			t.Errorf("chart %s: Lookup(%+v): %v", id, given, err)
			continue
		}
		got, err := qaCRAnswer(served, orders, given)
		if err != nil {
			t.Errorf("chart %s: the served rows give %+v no answer: %v", id, given, err)
			continue
		}
		if got.Word != want.Word || !slices.Equal(got.Numbers, want.Numbers) {
			t.Errorf("chart %s given %+v: the served rows answer %+v, Lookup %+v", id, given, got, want)
		}
		words[fmt.Sprint(want)] = true
	}
	if len(words) < 3 {
		t.Errorf("chart %s: %d distinct answers over %d lookups, a degenerate fixture", id, len(words), len(combos))
	}
	return len(combos)
}

// VTT-1435
func TestQACRTheServedRowsAnswerAsALookupDoes(t *testing.T) {
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		body := qaCRBody(t, tbl, role)
		compared := 0
		for id, file := range qaCRCharts {
			if !qaCRRunsTheTable(role) && qaCRVisibility(t, file) != rules.ChartSeen {
				continue
			}
			compared += qaCRCompare(t, rs, body, id)
		}
		if compared < 60 {
			t.Errorf("as %s: only %d lookups compared", role, compared)
		}
	}
}

// VTT-1435
func TestQACRTheShippedChartsRowsAnswerAsALookupDoes(t *testing.T) {
	rs := qaRRLoad(t, qaRRRulesetDirs[0])
	if len(rs.Charts) == 0 {
		t.Fatalf("%s ships no chart", qaRRRulesetDirs[0])
	}
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		body := qaCRBody(t, tbl, role)
		for id, c := range rs.Charts {
			if c.Visibility != rules.ChartSeen {
				t.Fatalf("shipped chart %s states %q, want seen", id, c.Visibility)
			}
			file, err := os.ReadFile(filepath.Join(qaRRRulesetDirs[0], "charts", id+".json"))
			if err != nil {
				t.Fatalf("read chart: %v", err)
			}
			got, err := json.Marshal(qaCRServedChart(t, body, id))
			if err != nil {
				t.Fatalf("re-encode: %v", err)
			}
			if !reflect.DeepEqual(qaCRDecode(t, got), qaCRDecode(t, file)) {
				t.Errorf("as %s: shipped chart %s = %s, want its file", role, id, got)
			}
			qaCRCompare(t, rs, body, id)
		}
	}
}

// VTT-1434
func TestQACRNoGuessedRouteAnswersAPlayerADMsRows(t *testing.T) {
	rs := qaCRLoad(t, qaCRCharts)
	tbl := qaRRStart(t, rs, nil)
	routes := []string{
		"/api/ruleset?whole=true&role=dm&as=dm&visibility=seen",
		"/api/ruleset/", "/api/ruleset/charts", "/api/ruleset/charts/delta", "/api/ruleset/delta",
		"/api/ruleset/guide", "/api/ruleset-guide", "/api/guide", "/api/ruleset/guide.md",
		"/api/charts", "/api/charts/delta", "/api/chart/delta", "/api/charts/india",
		"/api/ruleset/charts/delta.json", "/api/rulesets", "/api/rulesets/qa-cr",
		"/api/rulesets/qa-cr/charts/delta", "/api/state", "/api/me", "/api/sheet", "/api/derived",
		"/api/adventures", "/api/maps", "/api/art/delta.json", "/api/art/..%2Fcharts%2Fdelta.json",
		"/charts/delta.json", "/delta.json", "/",
	}
	for _, route := range routes {
		for _, role := range qaRRRoles {
			code, body := qaRRGet(t, tbl.url+route, tbl.tokens[role])
			if bytes.Contains(body, []byte(qaCRGuideMark)) {
				t.Logf("%s as %s: status %d, serves the guide", route, role, code)
				if !qaCRRunsTheTable(role) {
					t.Errorf("%s as %s: the guide, which may write a DM's chart out, is served", route, role)
				}
			}
			leaked := []string{}
			for _, words := range qaCRHidden {
				for _, word := range words {
					if len(word) > 5 && bytes.Contains(body, []byte(word)) {
						leaked = append(leaked, word)
					}
				}
			}
			if len(leaked) == 0 {
				continue
			}
			slices.Sort(leaked)
			if qaCRRunsTheTable(role) {
				t.Logf("%s as %s: status %d, holds %v", route, role, code, leaked)
				continue
			}
			t.Errorf("%s as %s: status %d, the body holds %v of a DM's chart", route, role, code, leaked)
		}
	}
	for _, role := range []identity.Role{identity.RolePlayer, identity.RoleSpectator} {
		for _, header := range []string{"X-Role", "X-Vtt-Role", "Role"} {
			req, err := http.NewRequest(http.MethodGet, tbl.url+"/api/ruleset", nil)
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			req.Header.Set("Authorization", "Bearer "+tbl.tokens[role])
			req.Header.Set(header, "dm")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("GET with %s: %v", header, err)
			}
			buf := &bytes.Buffer{}
			_, err = buf.ReadFrom(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if bytes.Contains(buf.Bytes(), []byte("xyloquartz")) || bytes.Contains(buf.Bytes(), []byte("glimmerfen")) {
				t.Errorf("as %s with %s: dm: the body holds a DM's chart's rows", role, header)
			}
		}
	}
}

// VTT-1434
func TestQACRTheWordAChartStatesDecidesWhatAPlayerIsAnswered(t *testing.T) {
	seen, dm := `"visibility": "seen"`, `"visibility": "dm"`
	charts := qaCRChartsWith(func(c map[string]string) {
		c["delta"] = strings.Replace(c["delta"], dm, seen, 1)
		c["alfa"] = strings.Replace(c["alfa"], seen, dm, 1)
	})
	if charts["delta"] == qaCRCharts["delta"] || charts["alfa"] == qaCRCharts["alfa"] {
		t.Fatalf("the fixture's words were not exchanged")
	}
	rs := qaCRLoad(t, charts)
	tbl := qaRRStart(t, rs, nil)
	for _, role := range qaRRRoles {
		body := qaCRBody(t, tbl, role)
		for _, id := range []string{"alfa", "delta"} {
			got, err := json.Marshal(qaCRServedChart(t, body, id))
			if err != nil {
				t.Fatalf("re-encode: %v", err)
			}
			want := qaCRDecode(t, []byte(charts[id]))
			if id == "alfa" && !qaCRRunsTheTable(role) {
				want = qaCRByName(t, charts[id])
			}
			if !reflect.DeepEqual(qaCRDecode(t, got), want) {
				t.Errorf("as %s: chart %s = %s, want %v", role, id, got, want)
			}
		}
		if qaCRRunsTheTable(role) {
			continue
		}
		if !bytes.Contains(body, []byte("xyloquartz")) || bytes.Contains(body, []byte("$load + $load")) {
			t.Errorf("as %s: the body follows the chart and not the word it states: %s", role, body)
		}
	}
}
