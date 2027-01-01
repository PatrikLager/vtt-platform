package gateway_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Keep golf's values out of key order, or a reader that sorts them passes.
const chartRouteManifest = `{
  "id": "chart-route", "name": "Chart Route", "format_version": "7", "version": "1",
  "properties": [
    {"key": "golf", "type": "category", "ordered": true, "name": "Golf", "description": "An ordered category.",
     "values": [{"key": "kilo", "name": "Kilo"}, {"key": "alfa", "name": "Alfa"}, {"key": "echo", "name": "Echo"}]},
    {"key": "hotel", "type": "category", "ordered": false, "name": "Hotel", "description": "A category in no order.",
     "values": [{"key": "lima", "name": "Lima"}, {"key": "mike", "name": "Mike"}]}
  ]
}`

const chartRouteDM = "whiskey"

// Keep the files in descending id order, or a missing sort passes. Keep every
// key name, word, bound, answer and number of whiskey out of every other field
// of the ruleset: TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart looks
// for each in the whole body.
var chartRouteCharts = map[string]string{
	"a.json": `{"id": "whiskey", "name": "Whiskey", "description": "What the table is not shown.",
	  "visibility": "dm",
	  "keys": [{"name": "victor", "number": true}, {"name": "xray", "words": ["yankee", "zulu"]}],
	  "answer": {"word": true, "numbers": ["november"]},
	  "rows": [
	    {"up_to": 4711, "answers": [
	      {"is": "yankee", "word": "oscar", "november": "27182"},
	      {"is": "zulu", "word": "papa", "november": "$victor + 31337"}]},
	    {"up_to": 8086, "answers": [
	      {"is": "zulu", "word": "quebec", "november": "$victor * 16180"},
	      {"is": "yankee", "word": "papa", "november": "27182"}]},
	    {"answers": [
	      {"is": "yankee", "word": "quebec", "november": "$victor - 31337"},
	      {"is": "zulu", "word": "oscar", "november": "16180"}]}]}`,
	"b.json": `{"id": "tiering", "name": "Tiering", "description": "What a mark comes to.",
	  "visibility": "seen",
	  "keys": [{"name": "mark", "number": true}], "answer": {"word": true, "numbers": []},
	  "rows": [{"up_to": -2, "word": "low"}, {"up_to": 9, "word": "mid"}, {"word": "high"}]}`,
	"c.json": `{"id": "tango", "name": "Tango", "description": "What a mood comes to, by kind.",
	  "visibility": "seen",
	  "keys": [{"name": "mood", "words": ["sour", "glad"]}, {"name": "kind", "category": "hotel"}],
	  "answer": {"word": false, "numbers": ["tally", "twice"]},
	  "rows": [
	    {"is": "glad", "answers": [
	      {"is": "mike", "tally": "1", "twice": "2"}, {"is": "lima", "tally": "3", "twice": "6"}]},
	    {"is": "sour", "answers": [
	      {"is": "lima", "tally": "5", "twice": "10"}, {"is": "mike", "tally": "7", "twice": "14"}]}]}`,
	"d.json": `{"id": "sierra", "name": "Sierra", "description": "What a push comes to, by frame.",
	  "visibility": "seen",
	  "keys": [{"name": "push", "number": true}, {"name": "frame", "category": "golf"}],
	  "answer": {"word": true, "numbers": ["tally"]},
	  "rows": [
	    {"up_to": 9, "answers": [{"word": "held", "tally": "0"}]},
	    {"up_to": 15, "answers": [
	      {"up_to": "kilo", "word": "down", "tally": "2"}, {"word": "held", "tally": "0"}]},
	    {"answers": [
	      {"up_to": "alfa", "word": "down", "tally": "$push - 14"},
	      {"word": "swayed", "tally": "$push * 2 - $push"}]}]}`,
}

func chartRouteRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"ruleset.json": chartRouteManifest, "guide.md": "guide"}
	for name, body := range chartRouteCharts {
		files[filepath.Join("charts", name)] = body
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return qaRRLoad(t, dir)
}

func chartRouteFiles(t *testing.T) map[string]map[string]any {
	t.Helper()
	files := map[string]map[string]any{}
	for _, body := range chartRouteCharts {
		chart := decodedJSON(t, []byte(body)).(map[string]any)
		files[chart["id"].(string)] = chart
	}
	return files
}

func servedCharts(t *testing.T, tbl *qaRRTable, role identity.Role) ([]map[string]any, string) {
	t.Helper()
	code, body := qaRRGet(t, tbl.url+"/api/ruleset", tbl.tokens[role])
	if code != 200 {
		t.Fatalf("/api/ruleset as %s: status %d: %s", role, code, body)
	}
	var charts []map[string]any
	if err := json.Unmarshal(qaRRObject(t, body)["charts"], &charts); err != nil {
		t.Fatal(err)
	}
	return charts, string(body)
}

// VTT-1425 VTT-1433
func TestTheDMAndTheAgentAreAnsweredEveryChartWhole(t *testing.T) {
	tbl := qaRRStart(t, chartRouteRuleset(t), nil)
	files := chartRouteFiles(t)
	want := []map[string]any{files["sierra"], files["tango"], files["tiering"], files[chartRouteDM]}
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		got, body := servedCharts(t, tbl, role)
		if len(got) != len(want) {
			t.Fatalf("%s is answered %d charts, want %d: %s", role, len(got), len(want), body)
		}
		for i := range want {
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("%s is answered, at %d, %v\nwant the chart's file, %v", role, i, got[i], want[i])
			}
		}
	}
}

func writtenOnly(chart map[string]any) []string {
	var out []string
	for _, key := range chart["keys"].([]any) {
		out = append(out, key.(map[string]any)["name"].(string))
		if words, own := key.(map[string]any)["words"].([]any); own {
			for _, w := range words {
				out = append(out, w.(string))
			}
		}
	}
	numbers := chart["answer"].(map[string]any)["numbers"].([]any)
	for _, n := range numbers {
		out = append(out, n.(string))
	}
	var walk func(rows []any)
	walk = func(rows []any) {
		for _, r := range rows {
			row := r.(map[string]any)
			if bound, bounded := row["up_to"]; bounded {
				out = append(out, fmt.Sprint(bound))
			}
			if inner, nested := row["answers"].([]any); nested {
				walk(inner)
				continue
			}
			out = append(out, row["word"].(string))
			for _, n := range numbers {
				out = append(out, row[n.(string)].(string))
			}
		}
	}
	walk(chart["rows"].([]any))
	slices.Sort(out)
	return slices.Compact(out)
}

// VTT-1425 VTT-1434
func TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart(t *testing.T) {
	tbl := qaRRStart(t, chartRouteRuleset(t), nil)
	files := chartRouteFiles(t)
	dms := files[chartRouteDM]
	byName := map[string]any{"id": dms["id"], "name": dms["name"], "description": dms["description"], "visibility": "dm"}
	want := []map[string]any{files["sierra"], files["tango"], files["tiering"], byName}
	withheld := writtenOnly(dms)
	for _, text := range []string{"victor", "yankee", "november", "4711", "oscar", "$victor + 31337"} {
		if !slices.Contains(withheld, text) {
			t.Fatalf("the DM's chart is read as writing %q, which lacks %q", withheld, text)
		}
	}
	_, whole := servedCharts(t, tbl, identity.RoleDM)
	for _, role := range []identity.Role{identity.RolePlayer, identity.RoleSpectator} {
		got, body := servedCharts(t, tbl, role)
		if len(got) != len(want) {
			t.Fatalf("%s is answered %d charts, want %d: %s", role, len(got), len(want), body)
		}
		for i := range want {
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("%s is answered, at %d, %v\nwant %v", role, i, got[i], want[i])
			}
		}
		for _, text := range withheld {
			if !strings.Contains(whole, text) {
				t.Errorf("the DM's body does not hold %q, so its absence from another shows nothing", text)
			}
			if strings.Contains(body, text) {
				t.Errorf("%s is answered %q, which the DM's chart alone writes: %s", role, text, body)
			}
		}
		for _, text := range writtenOnly(files["sierra"]) {
			if !strings.Contains(body, text) {
				t.Errorf("%s is not answered %q, which a seen chart writes: %s", role, text, body)
			}
		}
	}
}

type chartReader struct {
	t *testing.T
	// places is each category's values, in the order properties served them.
	places map[string][]string
}

func chartReaderOver(t *testing.T, body string) chartReader {
	t.Helper()
	var props []struct {
		Key    string
		Values []struct{ Key string }
	}
	if err := json.Unmarshal(qaRRObject(t, []byte(body))["properties"], &props); err != nil {
		t.Fatal(err)
	}
	r := chartReader{t: t, places: map[string][]string{}}
	for _, p := range props {
		for _, v := range p.Values {
			r.places[p.Key] = append(r.places[p.Key], v.Key)
		}
	}
	return r
}

func (r chartReader) row(rows []any, key map[string]any, value rules.KeyValue) map[string]any {
	r.t.Helper()
	var open map[string]any
	for _, written := range rows {
		row := written.(map[string]any)
		bound, bounded := row["up_to"]
		named, byIs := row["is"]
		if byIs {
			if named == value.Word {
				return row
			}
			continue
		}
		if !bounded {
			open = row
			continue
		}
		if key["number"] == true {
			if float64(value.Number) <= bound.(float64) {
				return row
			}
			continue
		}
		places := r.places[key["category"].(string)]
		if slices.Index(places, value.Word) <= slices.Index(places, bound.(string)) {
			return row
		}
	}
	if open == nil {
		r.t.Fatalf("no row of %v is for %+v of key %v", rows, value, key)
	}
	return open
}

func (r chartReader) values(rows []any, key map[string]any, depth int) []rules.KeyValue {
	var out []rules.KeyValue
	if key["number"] != true {
		words, _ := key["words"].([]any)
		for _, w := range words {
			out = append(out, rules.KeyValue{Word: w.(string)})
		}
		if category, named := key["category"].(string); named {
			for _, w := range r.places[category] {
				out = append(out, rules.KeyValue{Word: w})
			}
		}
		return out
	}
	last := 0
	var walk func(rows []any, at int)
	walk = func(rows []any, at int) {
		for _, written := range rows {
			row := written.(map[string]any)
			if at < depth {
				walk(row["answers"].([]any), at+1)
				continue
			}
			if bound, bounded := row["up_to"].(float64); bounded {
				out = append(out, rules.KeyValue{Number: int(bound)}, rules.KeyValue{Number: int(bound) + 1})
				last = max(last, int(bound))
			}
		}
	}
	walk(rows, 0)
	return append(out, rules.KeyValue{Number: last + 1000})
}

func (r chartReader) answer(chart map[string]any, given []rules.KeyValue) rules.Answer {
	r.t.Helper()
	keys := chart["keys"].([]any)
	rows := chart["rows"].([]any)
	var row map[string]any
	for i, key := range keys {
		row = r.row(rows, key.(map[string]any), given[i])
		if i < len(keys)-1 {
			rows = row["answers"].([]any)
		}
	}
	var out rules.Answer
	form := chart["answer"].(map[string]any)
	if form["word"] == true {
		out.Word = row["word"].(string)
	}
	for _, name := range form["numbers"].([]any) {
		text := row[name.(string)].(string)
		for i, key := range keys {
			if key.(map[string]any)["number"] != true {
				continue
			}
			named := regexp.MustCompile(`\$` + regexp.QuoteMeta(key.(map[string]any)["name"].(string)) + `\b`)
			value := fmt.Sprintf("(0 + %d)", given[i].Number)
			if given[i].Number < 0 {
				value = fmt.Sprintf("(0 - %d)", -given[i].Number)
			}
			text = named.ReplaceAllLiteralString(text, value)
		}
		e, err := rules.Parse(text)
		if err != nil {
			r.t.Fatalf("%q: %v", text, err)
		}
		n, err := rules.Eval(e, rules.EvalContext{}, nil)
		if err != nil {
			r.t.Fatalf("%q: %v", text, err)
		}
		out.Numbers = append(out.Numbers, n)
	}
	return out
}

// VTT-1435
func TestTheServedRowsAnswerAsTheChartDoes(t *testing.T) {
	asked := map[string]int{}
	for _, served := range []struct {
		rs  *rules.Ruleset
		ids []string
	}{
		{chartRouteRuleset(t), []string{"sierra", "tango", "tiering"}},
		{qaRRLoad(t, "../../rulesets/tavern-brawl"), []string{"shoving"}},
	} {
		rs, ids := served.rs, served.ids
		tbl := qaRRStart(t, rs, nil)
		charts, body := servedCharts(t, tbl, identity.RolePlayer)
		reader := chartReaderOver(t, body)
		for _, id := range ids {
			at := slices.IndexFunc(charts, func(c map[string]any) bool { return c["id"] == id })
			if at < 0 {
				t.Fatalf("chart %s is not served: %s", id, body)
			}
			chart, loaded := charts[at], rs.Charts[id]
			keys := chart["keys"].([]any)
			given := [][]rules.KeyValue{{}}
			for depth, key := range keys {
				var longer [][]rules.KeyValue
				for _, v := range reader.values(chart["rows"].([]any), key.(map[string]any), depth) {
					for _, g := range given {
						longer = append(longer, append(slices.Clone(g), v))
					}
				}
				given = longer
			}
			for _, g := range given {
				want, err := loaded.Lookup(g)
				if err != nil {
					t.Fatalf("%s: Lookup(%+v): %v", id, g, err)
				}
				if got := reader.answer(chart, g); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: the served rows answer %+v with %+v, and a lookup with %+v", id, g, got, want)
				}
				asked[id]++
			}
		}
	}
	// A reader given no value to try agrees with anything.
	for _, id := range []string{"sierra", "tango", "tiering", "shoving"} {
		if asked[id] == 0 {
			t.Errorf("chart %s was asked nothing", id)
		}
	}
}
