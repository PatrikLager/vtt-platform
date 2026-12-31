package rules_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// sierraChart is keyed by a number, push, then by the ordered category golf.
func sierraChart() propDoc {
	return propDoc{"id": "sierra", "name": "Sierra", "description": "The fixture's sierra.",
		"visibility": "seen",
		"keys":       []any{propDoc{"name": "push", "number": true}, propDoc{"name": "frame", "category": "golf"}},
		"answer":     propDoc{"word": true, "numbers": []any{"tally"}},
		"rows": []any{
			propDoc{"up_to": 9, "answers": []any{propDoc{"word": "held", "tally": "0"}}},
			propDoc{"up_to": 15, "answers": []any{
				propDoc{"up_to": "charlie", "word": "down", "tally": "2"},
				propDoc{"word": "held", "tally": "0"}}},
			propDoc{"answers": []any{
				propDoc{"up_to": "alfa", "word": "down", "tally": "$push - 14"},
				propDoc{"word": "swayed", "tally": "1"}}},
		}}
}

// oneKeyChart is the chart tango of one key, its rows as written.
func oneKeyChart(key propDoc, rows ...any) propDoc {
	return propDoc{"id": "tango", "name": "Tango", "description": "The fixture's tango.",
		"visibility": "seen",
		"keys":       []any{key}, "answer": propDoc{"word": true, "numbers": []any{}}, "rows": rows}
}

func is(value, word string) propDoc { return propDoc{"is": value, "word": word} }

func upTo(bound any, word string) propDoc { return propDoc{"up_to": bound, "word": word} }

// chartRuleset declares golf, ordered, and kilo, not ordered, and holds each
// chart under charts/, in a file named for its place in the list.
func chartRuleset(t *testing.T, charts ...propDoc) string {
	t.Helper()
	dir := wordRuleset(t, nil, golfProp(), kiloProp())
	if err := os.RemoveAll(filepath.Join(dir, "charts")); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"charts", "catalogue"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i, chart := range charts {
		writeJSONFile(t, filepath.Join(dir, "charts", fmt.Sprintf("chart%d.json", i)), chart)
	}
	return dir
}

func loadChart(t *testing.T, chart propDoc) *rules.Chart {
	t.Helper()
	rs, err := rules.Load(chartRuleset(t, chart))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs.Charts[chart["id"].(string)]
}

func refuseChart(t *testing.T, chart propDoc, field, msg string) {
	t.Helper()
	dir := chartRuleset(t, chart)
	_, err := rules.Load(dir)
	want := fmt.Sprintf("rules: %s: field %q: %s", filepath.Join(dir, "charts", "chart0.json"), field, msg)
	if err == nil || err.Error() != want {
		t.Errorf("Load = %v\nwant %s", err, want)
	}
}

// answered is the word c answers given, and its numbers, written "word 1 2".
func answered(t *testing.T, c *rules.Chart, given ...rules.KeyValue) string {
	t.Helper()
	a, err := c.Lookup(given)
	if err != nil {
		t.Fatalf("Lookup(%v): %v", given, err)
	}
	return strings.TrimSpace(a.Word + " " + strings.Trim(fmt.Sprint(a.Numbers), "[]"))
}

// reread is v as JSON writes it and reads it back.
func reread(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func number(n int) rules.KeyValue { return rules.KeyValue{Number: n} }

func word(w string) rules.KeyValue { return rules.KeyValue{Word: w} }

// at is the map m holds under each key of path in turn, a list's by index.
func at(m any, path ...any) propDoc {
	for _, step := range path {
		if key, named := step.(string); named {
			m = m.(propDoc)[key]
			continue
		}
		m = m.([]any)[step.(int)]
	}
	return m.(propDoc)
}

// VTT-1432
func TestAChartLoadsWithItsKeysAndAnswers(t *testing.T) {
	t.Run("two keys, a number and an ordered category", func(t *testing.T) {
		c := loadChart(t, sierraChart())
		want := rules.Chart{ID: "sierra", Name: "Sierra", Description: "The fixture's sierra.", Word: true}
		if c == nil || c.ID != want.ID || c.Name != want.Name || c.Description != want.Description || !c.Word {
			t.Fatalf("chart = %+v, want %+v", c, want)
		}
		keys := []rules.ChartKey{{Name: "push", Number: true}, {Name: "frame", Category: "golf"}}
		if len(c.Keys) != 2 || c.Keys[0].Name != "push" || !c.Keys[0].Number || c.Keys[1].Name != "frame" ||
			c.Keys[1].Category != "golf" || c.Keys[1].Number || len(c.Keys[1].Words)+len(c.Keys[0].Words) != 0 {
			t.Errorf("Keys = %+v, want %+v", c.Keys, keys)
		}
		if !slices.Equal(c.Numbers, []string{"tally"}) || !slices.Equal(c.Labels, []string{"held", "down", "swayed"}) {
			t.Errorf("Numbers = %q and Labels = %q", c.Numbers, c.Labels)
		}
		if got, want := reread(t, c.RowsWritten), reread(t, sierraChart()["rows"]); !reflect.DeepEqual(got, want) {
			t.Errorf("RowsWritten = %v, want the rows as written, %v", got, want)
		}
		for _, row := range []struct {
			push                 int
			charlie, alfa, bravo string
		}{
			{-3, "held 0", "held 0", "held 0"}, {9, "held 0", "held 0", "held 0"},
			{10, "down 2", "held 0", "held 0"}, {15, "down 2", "held 0", "held 0"},
			{16, "down 2", "down 2", "swayed 1"}, {18, "down 4", "down 4", "swayed 1"},
		} {
			got := []string{answered(t, c, number(row.push), word("charlie")),
				answered(t, c, number(row.push), word("alfa")), answered(t, c, number(row.push), word("bravo"))}
			if want := []string{row.charlie, row.alfa, row.bravo}; !slices.Equal(got, want) {
				t.Errorf("push %d answers %q, want %q", row.push, got, want)
			}
		}
	})
	t.Run("one key of each kind", func(t *testing.T) {
		for name, c := range map[string]struct {
			chart propDoc
			want  map[rules.KeyValue]string
		}{
			"a number": {oneKeyChart(propDoc{"name": "push", "number": true}, upTo(0, "low"), upTo(5, "mid"), propDoc{"word": "high"}),
				map[rules.KeyValue]string{number(-1): "low", number(0): "low", number(1): "mid", number(5): "mid", number(6): "high"}},
			"a number, one open row": {oneKeyChart(propDoc{"name": "push", "number": true}, propDoc{"word": "any"}),
				map[rules.KeyValue]string{number(-9): "any", number(9): "any"}},
			"a category that is not ordered": {oneKeyChart(propDoc{"name": "kind", "category": "kilo"}, is("mike", "m"), is("lima", "l")),
				map[rules.KeyValue]string{word("lima"): "l", word("mike"): "m"}},
			"an ordered category, a row for each value": {oneKeyChart(propDoc{"name": "frame", "category": "golf"},
				is("bravo", "b"), is("charlie", "c"), is("alfa", "a")),
				map[rules.KeyValue]string{word("charlie"): "c", word("alfa"): "a", word("bravo"): "b"}},
			"an ordered category in bands": {oneKeyChart(propDoc{"name": "frame", "category": "golf"},
				upTo("charlie", "first"), upTo("alfa", "second"), propDoc{"word": "rest"}),
				map[rules.KeyValue]string{word("charlie"): "first", word("alfa"): "second", word("bravo"): "rest"}},
			"an ordered category, a band of two": {oneKeyChart(propDoc{"name": "frame", "category": "golf"},
				upTo("alfa", "low"), propDoc{"word": "rest"}),
				map[rules.KeyValue]string{word("charlie"): "low", word("alfa"): "low", word("bravo"): "rest"}},
			"an ordered category, one open row": {oneKeyChart(propDoc{"name": "frame", "category": "golf"}, propDoc{"word": "any"}),
				map[rules.KeyValue]string{word("charlie"): "any", word("alfa"): "any", word("bravo"): "any"}},
			"words of its own": {oneKeyChart(propDoc{"name": "mood", "words": []any{"sour", "glad"}}, is("glad", "g"), is("sour", "s")),
				map[rules.KeyValue]string{word("sour"): "s", word("glad"): "g"}},
		} {
			loaded := loadChart(t, c.chart)
			for given, want := range c.want {
				if got := answered(t, loaded, given); got != want {
					t.Errorf("%s: %v answers %q, want %q", name, given, got, want)
				}
			}
		}
	})
	t.Run("two keys of the other kinds", func(t *testing.T) {
		chart := sierraChart()
		chart["keys"] = []any{propDoc{"name": "mood", "words": []any{"sour", "glad"}}, propDoc{"name": "push", "number": true}}
		chart["answer"] = propDoc{"word": false, "numbers": []any{"tally", "twice"}}
		chart["rows"] = []any{
			propDoc{"is": "glad", "answers": []any{propDoc{"up_to": 4, "tally": "1", "twice": "$push * 2"}, propDoc{"tally": "2", "twice": "0"}}},
			propDoc{"is": "sour", "answers": []any{propDoc{"tally": "$push", "twice": "$push + $push"}}}}
		c := loadChart(t, chart)
		if c.Word || len(c.Labels) != 0 || !slices.Equal(c.Numbers, []string{"tally", "twice"}) ||
			!slices.Equal(c.Keys[0].Words, []string{"sour", "glad"}) {
			t.Errorf("chart = %+v", c)
		}
		for given, want := range map[[2]rules.KeyValue]string{
			{word("glad"), number(4)}: "1 8", {word("glad"), number(5)}: "2 0", {word("sour"), number(7)}: "7 14",
		} {
			if got := answered(t, c, given[0], given[1]); got != want {
				t.Errorf("%v answers %q, want %q", given, got, want)
			}
		}
	})
	t.Run("an answer is asked with a value for each key, each one of the key's", func(t *testing.T) {
		c := loadChart(t, sierraChart())
		for want, given := range map[string][]rules.KeyValue{
			`rules: chart "sierra": is looked up by 2 key(s), and 1 value(s) were given`: {number(1)},
			`rules: chart "sierra": "lima" is no value of key "frame"`:                   {number(1), word("lima")},
			`rules: chart "sierra": "" is no value of key "frame"`:                       {number(1), number(1)},
		} {
			if _, err := c.Lookup(given); err == nil || err.Error() != want {
				t.Errorf("Lookup(%v) = %v, want %s", given, err, want)
			}
		}
	})
	t.Run("a ruleset with no chart holds none", func(t *testing.T) {
		rs, err := rules.Load(chartRuleset(t))
		if err != nil || rs.Charts == nil || len(rs.Charts) != 0 {
			t.Errorf("Load = %v, %v: want an empty map of charts", rs, err)
		}
	})
	const ident = ` must match ^[A-Za-z_][A-Za-z0-9_]*$: an expression writes it`
	const exactlyOne = `must state exactly one of "number", "category" and "words"`
	long := strings.Repeat("a", 129)
	cases := map[string]struct {
		edit       func(c propDoc)
		field, msg string
	}{
		"no id":                           {func(c propDoc) { delete(c, "id") }, "id", "must not be empty"},
		"an id no expression could write": {func(c propDoc) { c["id"] = "si-erra" }, "id", `id "si-erra"` + ident},
		"an id past the bound":            {func(c propDoc) { c["id"] = long }, "id", "must be at most 128 bytes, got 129"},
		"no name":                         {func(c propDoc) { c["name"] = "" }, "name", "must not be empty"},
		"no description":                  {func(c propDoc) { delete(c, "description") }, "description", "must not be empty"},
		"no key":                          {func(c propDoc) { c["keys"] = []any{} }, "keys", "must hold one key or two"},
		"no keys field":                   {func(c propDoc) { delete(c, "keys") }, "keys", "must hold one key or two"},
		"three keys": {func(c propDoc) {
			c["keys"] = append(c["keys"].([]any), propDoc{"name": "kind", "category": "kilo"})
		}, "keys", "must hold one key or two"},
		"a key with no name": {func(c propDoc) { delete(at(c, "keys", 0), "name") }, "keys[0].name", `key name ""` + ident},
		"a key name no expression could write": {func(c propDoc) { at(c, "keys", 1)["name"] = "fr-ame" },
			"keys[1].name", `key name "fr-ame"` + ident},
		"a key name past the bound": {func(c propDoc) { at(c, "keys", 1)["name"] = long },
			"keys[1].name", "must be at most 128 bytes, got 129"},
		"a key name twice":        {func(c propDoc) { at(c, "keys", 1)["name"] = "push" }, "keys[1].name", `duplicate key name "push"`},
		"a key of no kind":        {func(c propDoc) { delete(at(c, "keys", 0), "number") }, "keys[0]", exactlyOne},
		"a key of two kinds":      {func(c propDoc) { at(c, "keys", 1)["words"] = []any{"lima"} }, "keys[1]", exactlyOne},
		"a number and a category": {func(c propDoc) { at(c, "keys", 0)["category"] = "golf" }, "keys[0]", exactlyOne},
		"a number and words":      {func(c propDoc) { at(c, "keys", 0)["words"] = []any{"lima"} }, "keys[0]", exactlyOne},
		"number false": {func(c propDoc) { at(c, "keys", 0)["number"] = false }, "keys[0].number",
			`must be true: a key of another kind states its "category" or its "words"`},
		"a category no property declares": {func(c propDoc) { at(c, "keys", 1)["category"] = "zulu" },
			"keys[1].category", `names "zulu", which no property declares`},
		"a category that is a number": {func(c propDoc) { at(c, "keys", 1)["category"] = "heft" },
			"keys[1].category", `names number property "heft"; a key is a category the ruleset declares`},
		"words that hold none": {func(c propDoc) { c["keys"] = []any{at(c, "keys", 0), propDoc{"name": "frame", "words": []any{}}} },
			"keys[1].words", "must hold at least one word"},
		"a word no expression could write": {func(c propDoc) {
			c["keys"] = []any{at(c, "keys", 0), propDoc{"name": "frame", "words": []any{"lima", "mi-ke"}}}
		}, "keys[1].words[1]", `word "mi-ke"` + ident},
		"a word past the bound": {func(c propDoc) {
			c["keys"] = []any{at(c, "keys", 0), propDoc{"name": "frame", "words": []any{long}}}
		}, "keys[1].words[0]", "must be at most 128 bytes, got 129"},
		"a word twice": {func(c propDoc) {
			c["keys"] = []any{at(c, "keys", 0), propDoc{"name": "frame", "words": []any{"lima", "mike", "lima"}}}
		}, "keys[1].words[2]", `duplicate word "lima"`},
		"no answer":      {func(c propDoc) { delete(c, "answer") }, "answer", "must be set"},
		"no answer.word": {func(c propDoc) { delete(at(c, "answer"), "word") }, "answer.word", "must be set, true or false"},
		"no answer.numbers": {func(c propDoc) { delete(at(c, "answer"), "numbers") }, "answer.numbers",
			"must be set, [] for an answer of no number"},
		"an answer of nothing": {func(c propDoc) { c["answer"] = propDoc{"word": false, "numbers": []any{}} },
			"answer", "must hold a word or a number"},
		"a number's name no expression could write": {func(c propDoc) { at(c, "answer")["numbers"] = []any{"ta-lly"} },
			"answer.numbers[0]", `number name "ta-lly"` + ident},
		"a number's name past the bound": {func(c propDoc) { at(c, "answer")["numbers"] = []any{long} },
			"answer.numbers[0]", "must be at most 128 bytes, got 129"},
		"a number's name twice": {func(c propDoc) { at(c, "answer")["numbers"] = []any{"tally", "tally"} },
			"answer.numbers[1]", `duplicate number name "tally"`},
		"no rows":                 {func(c propDoc) { delete(c, "rows") }, "rows", "must hold a row"},
		"an empty rows":           {func(c propDoc) { c["rows"] = []any{} }, "rows", "must hold a row"},
		"a row that is no object": {func(c propDoc) { c["rows"] = []any{"held"} }, "rows[0]", "must be an object holding a row"},
		"a field no row has": {func(c propDoc) { at(c, "rows", 0)["note"] = "x" }, "rows[0].note",
			`is not a field of this row, which holds "up_to", "is" and "answers"`},
		"a word outside the answers": {func(c propDoc) { at(c, "rows", 0)["word"] = "held" }, "rows[0].word",
			`is not a field of this row, which holds "up_to", "is" and "answers"`},
		"a field no answer has": {func(c propDoc) { at(c, "rows", 1, "answers", 1)["note"] = "x" }, "rows[1].answers[1].note",
			`is not a field of this row, which holds "up_to", "is", "word" and "tally"`},
		"a number the chart does not state": {func(c propDoc) { at(c, "rows", 0, "answers", 0)["twice"] = "2" },
			"rows[0].answers[0].twice", `is not a field of this row, which holds "up_to", "is", "word" and "tally"`},
		"answers inside an answer": {func(c propDoc) { at(c, "rows", 0, "answers", 0)["answers"] = []any{} },
			"rows[0].answers[0].answers", `is not a field of this row, which holds "up_to", "is", "word" and "tally"`},
		"a row with no answers": {func(c propDoc) { delete(at(c, "rows", 1), "answers") }, "rows[1].answers",
			"must be set: a row of a chart of two keys holds its answers"},
		"answers that are no list": {func(c propDoc) { at(c, "rows", 1)["answers"] = propDoc{} }, "rows[1].answers",
			"must be a list of answers"},
		"answers that hold none": {func(c propDoc) { at(c, "rows", 1)["answers"] = []any{} }, "rows[1].answers",
			"must hold a row"},
		"a number row written by is": {func(c propDoc) { at(c, "rows", 0)["is"] = "9" }, "rows[0].is",
			`key "push" is a number: its rows are written by "up_to"`},
		"a number row but the last with no up_to": {func(c propDoc) { delete(at(c, "rows", 1), "up_to") }, "rows[1].up_to",
			"must be set: only the last row is open"},
		"a last number row with an up_to": {func(c propDoc) { at(c, "rows", 2)["up_to"] = 20 }, "rows[2].up_to",
			"must not be set: the last row is open"},
		"an up_to that is no whole number": {func(c propDoc) { at(c, "rows", 0)["up_to"] = 1.5 }, "rows[0].up_to",
			"must be a whole number written in the file"},
		"an up_to that is null": {func(c propDoc) { at(c, "rows", 0)["up_to"] = nil }, "rows[0].up_to",
			"must be a whole number written in the file"},
		"an up_to that is a word": {func(c propDoc) { at(c, "rows", 0)["up_to"] = "alfa" }, "rows[0].up_to",
			"must be a whole number written in the file"},
		"an up_to equal to the one before": {func(c propDoc) { at(c, "rows", 1)["up_to"] = 9 }, "rows[1].up_to",
			"must be above the up_to before it"},
		"an up_to below the one before": {func(c propDoc) { at(c, "rows", 1)["up_to"] = 8 }, "rows[1].up_to",
			"must be above the up_to before it"},
		"a band but the last with no up_to": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"word": "down", "tally": "1"}, propDoc{"word": "held", "tally": "1"}}
		}, "rows[2].answers[0].up_to", "must be set: only the last row is open"},
		"a last band with an up_to": {func(c propDoc) { at(c, "rows", 2, "answers", 1)["up_to"] = "bravo" },
			"rows[2].answers[1].up_to", "must not be set: the last row is open"},
		"a band up to a word that is no value": {func(c propDoc) { at(c, "rows", 2, "answers", 0)["up_to"] = "lima" },
			"rows[2].answers[0].up_to", `"lima" is no value of key "frame"`},
		"a band up to a number": {func(c propDoc) { at(c, "rows", 2, "answers", 0)["up_to"] = 2 },
			"rows[2].answers[0].up_to", "must be a non-empty string"},
		"a band up to the value before it": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{upTo("alfa", "down"), upTo("alfa", "held"), propDoc{"word": "held"}}
		}, "rows[2].answers[1].up_to", `"alfa" is not after "alfa" in the order of category "golf"`},
		"bands out of the category's order": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{upTo("alfa", "down"), upTo("charlie", "held"), propDoc{"word": "held"}}
		}, "rows[2].answers[1].up_to", `"charlie" is not after "alfa" in the order of category "golf"`},
		"is and up_to in one row": {func(c propDoc) { at(c, "rows", 2, "answers", 0)["is"] = "alfa" },
			"rows[2].answers[0].up_to", `stands beside "is": a row is for one value, or reaches up to one`},
		"is and up_to in one list": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"up_to": "alfa", "word": "down", "tally": "1"}, propDoc{"is": "bravo", "word": "down", "tally": "1"}}
		}, "rows[2].answers[1].up_to", `stands in a list written by "is": a list is written one way throughout`},
		"a row with no is in a list written by is": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"word": "down", "tally": "1"}}
		}, "rows[2].answers[1].is", `must be set: every row of a list written by "is" names its value`},
		"an is that is no value": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": "lima", "word": "down", "tally": "1"}}
		}, "rows[2].answers[0].is", `"lima" is no value of key "frame"`},
		"an is that is no word": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": 1, "word": "down", "tally": "1"}}
		}, "rows[2].answers[0].is", "must be a non-empty string"},
		"a value given two rows": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"is": "alfa", "word": "down", "tally": "1"}, propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"is": "bravo", "word": "down", "tally": "1"}}
		}, "rows[2].answers[2].is", `gives value "charlie" a second row`},
		"a value of the second key left out": {func(c propDoc) {
			at(c, "rows", 2)["answers"] = []any{propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"is": "bravo", "word": "down", "tally": "1"}}
		}, "rows[2].answers", `holds no row for value "alfa" of key "frame"`},
		"the last value of the second key left out": {func(c propDoc) {
			at(c, "rows", 1)["answers"] = []any{propDoc{"is": "charlie", "word": "down", "tally": "1"},
				propDoc{"is": "alfa", "word": "down", "tally": "1"}}
		}, "rows[1].answers", `holds no row for value "bravo" of key "frame"`},
		"an answer with no word": {func(c propDoc) { delete(at(c, "rows", 0, "answers", 0), "word") },
			"rows[0].answers[0].word", "must be set"},
		"an answer whose word is none": {func(c propDoc) { at(c, "rows", 0, "answers", 0)["word"] = "" },
			"rows[0].answers[0].word", "must be a non-empty string"},
		"an answer whose word a use's reasons hold": {func(c propDoc) { at(c, "rows", 0, "answers", 0)["word"] = "usage" },
			"rows[0].answers[0].word", `"usage" is reserved (it is the reason of a use's cost) and cannot be a label`},
		"an answer lacking a number": {func(c propDoc) { delete(at(c, "rows", 1, "answers", 1), "tally") },
			"rows[1].answers[1].tally", "must be set"},
		"an answer whose number is no expression": {func(c propDoc) { at(c, "rows", 1, "answers", 1)["tally"] = 0 },
			"rows[1].answers[1].tally", "must be a non-empty string"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			chart := sierraChart()
			c.edit(chart)
			refuseChart(t, chart, c.field, c.msg)
		})
	}
	for _, reserved := range []string{"up_to", "is", "word", "answers"} {
		t.Run("a number named "+reserved, func(t *testing.T) {
			chart := sierraChart()
			at(chart, "answer")["numbers"] = []any{"tally", reserved}
			refuseChart(t, chart, "answer.numbers[1]", fmt.Sprintf("%q is a field of a row and names no number", reserved))
		})
	}
	oneKey := map[string]struct {
		chart      propDoc
		field, msg string
	}{
		"a word the chart does not state": {func() propDoc {
			c := oneKeyChart(propDoc{"name": "push", "number": true}, propDoc{"word": "any", "tally": "1"})
			c["answer"] = propDoc{"word": false, "numbers": []any{"tally"}}
			return c
		}(), "rows[0].word", `is not a field of this row, which holds "up_to", "is" and "tally"`},
		"answers in a chart of one key": {oneKeyChart(propDoc{"name": "push", "number": true},
			propDoc{"answers": []any{propDoc{"word": "any"}}}), "rows[0].answers",
			`is not a field of this row, which holds "up_to", "is" and "word"`},
		"a category that is not ordered, in bands": {oneKeyChart(propDoc{"name": "kind", "category": "kilo"},
			upTo("lima", "l"), propDoc{"word": "m"}), "rows",
			`is written by "up_to", and key "kind" is no ordered category: write a row for each value by "is"`},
		"a category that is not ordered, one open row": {oneKeyChart(propDoc{"name": "kind", "category": "kilo"},
			propDoc{"word": "m"}), "rows",
			`writes no row by "is", and key "kind" is no ordered category: a row is written for each value by "is"`},
		"words of its own, one open row": {oneKeyChart(propDoc{"name": "mood", "words": []any{"sour", "glad"}},
			propDoc{"word": "g"}), "rows",
			`writes no row by "is", and key "mood" is no ordered category: a row is written for each value by "is"`},
		"words of its own, in bands": {oneKeyChart(propDoc{"name": "mood", "words": []any{"sour", "glad"}},
			upTo("sour", "s"), propDoc{"word": "g"}), "rows",
			`is written by "up_to", and key "mood" is no ordered category: write a row for each value by "is"`},
		"a word of its own left out": {oneKeyChart(propDoc{"name": "mood", "words": []any{"sour", "glad"}},
			is("glad", "g")), "rows", `holds no row for value "sour" of key "mood"`},
		"a value of a category left out": {oneKeyChart(propDoc{"name": "kind", "category": "kilo"},
			is("lima", "l")), "rows", `holds no row for value "mike" of key "kind"`},
		"a word that is none of its own": {oneKeyChart(propDoc{"name": "mood", "words": []any{"sour", "glad"}},
			is("glad", "g"), is("sour", "s"), is("lima", "l")), "rows[2].is", `"lima" is no value of key "mood"`},
		"a number key written by a category's values": {oneKeyChart(propDoc{"name": "push", "number": true},
			upTo("charlie", "c"), propDoc{"word": "rest"}), "rows[0].up_to", "must be a whole number written in the file"},
		"a category written by numbers": {oneKeyChart(propDoc{"name": "frame", "category": "golf"},
			upTo(3, "c"), propDoc{"word": "rest"}), "rows[0].up_to", "must be a non-empty string"},
	}
	for name, c := range oneKey {
		t.Run(name, func(t *testing.T) { refuseChart(t, c.chart, c.field, c.msg) })
	}
	t.Run("a field no chart has", func(t *testing.T) {
		chart := sierraChart()
		chart["note"] = "x"
		dir := chartRuleset(t, chart)
		want := fmt.Sprintf(`rules: %s: json: unknown field "note"`, filepath.Join(dir, "charts", "chart0.json"))
		if _, err := rules.Load(dir); err == nil || err.Error() != want {
			t.Errorf("Load = %v, want %s", err, want)
		}
	})
	t.Run("a field written twice", func(t *testing.T) {
		dir := chartRuleset(t)
		writeFile(t, filepath.Join(dir, "charts", "chart0.json"), `{"id": "tango", "name": "T", "description": "D", "visibility": "seen",
			"keys": [{"name": "push", "number": true}], "answer": {"word": true, "numbers": []},
			"rows": [{"word": "a", "word": "b"}]}`)
		want := fmt.Sprintf(`rules: %s: field "rows[0].word": is written twice: a row holds a field once`,
			filepath.Join(dir, "charts", "chart0.json"))
		if _, err := rules.Load(dir); err == nil || err.Error() != want {
			t.Errorf("Load = %v, want %s", err, want)
		}
	})
	t.Run("an id another chart has", func(t *testing.T) {
		dir := chartRuleset(t, sierraChart(), sierraChart())
		want := fmt.Sprintf(`rules: %s: field "id": duplicate chart id "sierra", declared by %s`,
			filepath.Join(dir, "charts", "chart1.json"), filepath.Join(dir, "charts", "chart0.json"))
		if _, err := rules.Load(dir); err == nil || err.Error() != want {
			t.Errorf("Load = %v, want %s", err, want)
		}
	})
	const shared = "%q is declared by %s too; an entry, an ability, a condition and a chart never share an id"
	for name, c := range map[string]struct{ id, refused, other string }{
		"an id an ability has":  {"strike", "charts/chart0.json", "abilities/strike.json"},
		"an id a condition has": {"guarded", "conditions/guarded.json", "charts/chart0.json"},
		"an id an entry has":    {"papa", "charts/chart0.json", "catalogue/papa.json"},
	} {
		t.Run(name, func(t *testing.T) {
			chart := sierraChart()
			chart["id"] = c.id
			dir := chartRuleset(t, chart)
			writeFile(t, filepath.Join(dir, "catalogue", "papa.json"),
				`{"id": "papa", "name": "N", "description": "D", "form": "oscar"}`)
			want := fmt.Sprintf("rules: %s: field %q: "+shared, filepath.Join(dir, c.refused), "id", c.id,
				filepath.Join(dir, c.other))
			if _, err := rules.Load(dir); err == nil || err.Error() != want {
				t.Errorf("Load = %v, want %s", err, want)
			}
		})
	}
}

// VTT-1414
func TestAnAnswersNumberIsAnExpressionOfTheKeys(t *testing.T) {
	t.Run("beyond the last row the open row's expression answers", func(t *testing.T) {
		c := loadChart(t, sierraChart())
		for push, want := range map[int]string{16: "down 2", 18: "down 4", 30: "down 16", 1000: "down 986"} {
			if got := answered(t, c, number(push), word("alfa")); got != want {
				t.Errorf("push %d answers %q, want %q", push, got, want)
			}
		}
	})
	t.Run("an expression of both of two number keys", func(t *testing.T) {
		chart := sierraChart()
		chart["keys"] = []any{propDoc{"name": "push", "number": true}, propDoc{"name": "pull", "number": true}}
		chart["rows"] = []any{propDoc{"answers": []any{
			propDoc{"up_to": 3, "word": "near", "tally": "max($push, $pull) * 2 - half($pull)"},
			propDoc{"word": "far", "tally": "$pull / $push"}}}}
		c := loadChart(t, chart)
		for given, want := range map[[2]int]string{{7, 3}: "near 13", {2, 3}: "near 5", {2, 9}: "far 4"} {
			if got := answered(t, c, number(given[0]), number(given[1])); got != want {
				t.Errorf("%v answers %q, want %q", given, got, want)
			}
		}
		_, err := c.Lookup([]rules.KeyValue{number(0), number(9)})
		if want := `rules: chart "sierra": number "tally": rules: expr: division by zero`; err == nil || err.Error() != want {
			t.Errorf("Lookup = %v, want %s", err, want)
		}
	})
	const alone = ": an answer's number reads the chart's number keys, as $name, and nothing else"
	for name, c := range map[string]struct{ expr, msg string }{
		"a die":                     {"1d6", "holds a die" + alone},
		"a die sized by a key":      {"1d($push)", "holds a die" + alone},
		"a sheet's number":          {"@alfa + $push", "reads @alfa" + alone},
		"a scoped number":           {"$push + @target.alfa", "reads @target.alfa" + alone},
		"a resource":                {"#pool_a", "reads #pool_a" + alone},
		"a maximum":                 {"^caster.pool_a", "reads ^caster.pool_a" + alone},
		"a number read with a word": {"@quebec[~golf]", "reads @quebec" + alone},
		"a sum":                     {"sum(shelf, heft)", "holds sum(shelf, heft)" + alone},
		"a reading":                 {"count($push)", "holds count($push)" + alone},
		"a lookup":                  {"lookup(sierra, tally, push: 1, frame: alfa)", "holds lookup(sierra, tally, push: 1, frame: alfa)" + alone},
		"a bound name":              {"$hotel", "reads $hotel, which is no number key of the chart" + alone},
		"a key that is no number":   {"$push + $frame", "reads $frame, which is no number key of the chart" + alone},
		"no expression":             {"1 +", "rules: expr: parse error at position 3: expected expression, found end of input"},
	} {
		t.Run(name, func(t *testing.T) {
			chart := sierraChart()
			at(chart, "rows", 2, "answers", 1)["tally"] = c.expr
			refuseChart(t, chart, "rows[2].answers[1].tally", c.msg)
		})
	}
}

// VTT-1432
func TestAChartLoadsAtTheEdgesOfWhatItMayName(t *testing.T) {
	t.Run("a key name of the bound's length", func(t *testing.T) {
		chart := sierraChart()
		at(chart, "keys", 1)["name"] = strings.Repeat("a", 128)
		if c := loadChart(t, chart); c == nil || len(c.Keys[1].Name) != 128 {
			t.Fatalf("chart = %+v, want its second key named in 128 bytes", c)
		}
	})
	t.Run("a key by the property the ruleset declares first", func(t *testing.T) {
		dir := formsManifest(t, func(m map[string]any) {
			m["properties"] = append([]any{golfProp()}, m["properties"].([]any)...)
		})
		if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, filepath.Join(dir, "charts", "sierra.json"), sierraChart())
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load = %v, want the chart loaded", err)
		}
		if c := rs.Charts["sierra"]; c == nil || c.Keys[1].Category != "golf" {
			t.Fatalf("Charts = %+v, want sierra keyed by golf", rs.Charts)
		}
	})
}

// VTT-1432
func TestAChartStatesItsVisibilityOrIsRefused(t *testing.T) {
	stating := func(visibility any) propDoc {
		chart := sierraChart()
		chart["visibility"] = visibility
		return chart
	}
	for _, word := range []string{"seen", "dm"} {
		if c := loadChart(t, stating(word)); c == nil || c.Visibility != word {
			t.Errorf("a chart stating %q loads as %+v, want that Visibility", word, c)
		}
	}
	if rules.ChartSeen != "seen" || rules.ChartDM != "dm" {
		t.Errorf("ChartSeen = %q and ChartDM = %q", rules.ChartSeen, rules.ChartDM)
	}
	const unset = `must be set, "seen" or "dm": a chart states who reads its rows`
	t.Run("absent", func(t *testing.T) {
		chart := sierraChart()
		delete(chart, "visibility")
		refuseChart(t, chart, "visibility", unset)
	})
	t.Run("null", func(t *testing.T) {
		refuseChart(t, stating(nil), "visibility", unset)
	})
	for _, word := range []string{"public", "", "Seen"} {
		t.Run("the word "+word, func(t *testing.T) {
			refuseChart(t, stating(word), "visibility", fmt.Sprintf(`must be "seen" or "dm", got %q`, word))
		})
	}
	t.Run("another type", func(t *testing.T) {
		dir := chartRuleset(t, stating(true))
		_, err := rules.Load(dir)
		if file := filepath.Join(dir, "charts", "chart0.json"); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("Load = %v, want a refusal naming %s", err, file)
		}
	})
}
