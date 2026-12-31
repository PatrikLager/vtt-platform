package rules_test

import (
	"reflect"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func qachChart(id, keys, answer, rows string) string {
	return `{ "id": "` + id + `", "name": "Chart ` + id + `", "description": "What it comes to.",
  "visibility": "seen", "keys": [` + keys + `], "answer": ` + answer + `, "rows": [` + rows + `] }`
}

const (
	qachKeyN  = `{ "name": "n", "number": true }`
	qachKeyQ  = `{ "name": "q", "category": "quebec" }`
	qachKeyR  = `{ "name": "r", "category": "romeo" }`
	qachKeyW  = `{ "name": "w", "words": ["hi", "lo"] }`
	qachWordX = `{ "word": true, "numbers": ["x"] }`
	qachOnlyX = `{ "word": false, "numbers": ["x"] }`
	qachOnlyW = `{ "word": true, "numbers": [] }`
)

const qachTwoWays = `
    { "up_to": 0, "answers": [
        { "is": "alpha", "word": "a0", "x": "1" },
        { "is": "zulu", "word": "z0", "x": "2" },
        { "is": "mike", "word": "m0", "x": "3" } ] },
    { "up_to": 10, "answers": [
        { "up_to": "zulu", "word": "z1", "x": "$n" },
        { "up_to": "mike", "word": "m1", "x": "$n * 2" },
        { "word": "a1", "x": "$n * 3" } ] },
    { "answers": [ { "word": "all", "x": "$n - 10" } ] }`

func qachAnswer(t *testing.T, c *rules.Chart, given ...rules.KeyValue) rules.Answer {
	t.Helper()
	a, err := c.Lookup(given)
	if err != nil {
		t.Fatalf("Lookup(%v): %v", given, err)
	}
	return a
}

func qachN(n int) rules.KeyValue    { return rules.KeyValue{Number: n} }
func qachW(w string) rules.KeyValue { return rules.KeyValue{Word: w} }

// VTT-1432
func TestQACHAChartOfOneNumberKeyAnswersByItsBands(t *testing.T) {
	rs := qachLoad(t, qachWith(qachBase(), "charts/one.json", qachChart("one", qachKeyN,
		`{ "word": true, "numbers": ["x", "y"] }`, `
    { "up_to": -3, "word": "under", "y": "7", "x": "1" },
    { "up_to": 9, "word": "low", "x": "2", "y": "8" },
    { "up_to": 10, "word": "under", "x": "3", "y": "9" },
    { "word": "high", "x": "$n - 10", "y": "0 - $n" }`)))
	c := rs.Charts["one"]
	if c == nil {
		t.Fatal("the ruleset holds no chart one")
	}
	if c.ID != "one" || c.Name != "Chart one" || c.Description != "What it comes to." {
		t.Errorf("chart = %q %q %q", c.ID, c.Name, c.Description)
	}
	wantKeys := []rules.ChartKey{{Name: "n", Number: true}}
	if !reflect.DeepEqual(c.Keys, wantKeys) {
		t.Errorf("keys = %+v, want %+v", c.Keys, wantKeys)
	}
	if !c.Word || !reflect.DeepEqual(c.Numbers, []string{"x", "y"}) {
		t.Errorf("answer = word %v numbers %v, want true [x y]", c.Word, c.Numbers)
	}
	if want := []string{"under", "low", "high"}; !reflect.DeepEqual(c.Labels, want) {
		t.Errorf("labels = %v, want %v", c.Labels, want)
	}
	want := map[int]rules.Answer{
		-2000000: {Word: "under", Numbers: []int{1, 7}},
		-4:       {Word: "under", Numbers: []int{1, 7}},
		-3:       {Word: "under", Numbers: []int{1, 7}},
		-2:       {Word: "low", Numbers: []int{2, 8}},
		0:        {Word: "low", Numbers: []int{2, 8}},
		9:        {Word: "low", Numbers: []int{2, 8}},
		10:       {Word: "under", Numbers: []int{3, 9}},
		11:       {Word: "high", Numbers: []int{1, -11}},
		2000000:  {Word: "high", Numbers: []int{1999990, -2000000}},
	}
	for n, w := range want {
		if got := qachAnswer(t, c, qachN(n)); !reflect.DeepEqual(got, w) {
			t.Errorf("Lookup(%d) = %+v, want %+v", n, got, w)
		}
	}
}

// VTT-1432, VTT-1414
func TestQACHAChartOfTwoKeysAnswersEveryCombination(t *testing.T) {
	rs := qachLoad(t, qachWith(qachBase(), "charts/two.json",
		qachChart("two", qachKeyN+","+qachKeyQ, qachWordX, qachTwoWays)))
	c := rs.Charts["two"]
	wantKeys := []rules.ChartKey{{Name: "n", Number: true}, {Name: "q", Category: "quebec"}}
	if !reflect.DeepEqual(c.Keys, wantKeys) {
		t.Errorf("keys = %+v, want %+v", c.Keys, wantKeys)
	}
	if want := []string{"a0", "z0", "m0", "z1", "m1", "a1", "all"}; !reflect.DeepEqual(c.Labels, want) {
		t.Errorf("labels = %v, want %v", c.Labels, want)
	}
	cases := []struct {
		n    int
		q    string
		word string
		x    int
	}{
		{-1000000, "mike", "m0", 3}, {-1000000, "zulu", "z0", 2}, {0, "alpha", "a0", 1},
		{0, "zulu", "z0", 2}, {1, "zulu", "z1", 1}, {1, "mike", "m1", 2}, {1, "alpha", "a1", 3},
		{10, "zulu", "z1", 10}, {10, "mike", "m1", 20}, {10, "alpha", "a1", 30},
		{11, "zulu", "all", 1}, {11, "mike", "all", 1}, {2000000, "alpha", "all", 1999990},
	}
	for _, k := range cases {
		got := qachAnswer(t, c, qachN(k.n), qachW(k.q))
		if want := (rules.Answer{Word: k.word, Numbers: []int{k.x}}); !reflect.DeepEqual(got, want) {
			t.Errorf("Lookup(%d, %s) = %+v, want %+v", k.n, k.q, got, want)
		}
	}
}

// VTT-1414
func TestQACHAnOpenRowOnBothKeysReadsBoth(t *testing.T) {
	rs := qachLoad(t, qachWith(qachBase(), "charts/both.json", qachChart("both",
		`{ "name": "first", "number": true }, { "name": "second", "number": true }`,
		`{ "word": false, "numbers": ["x"] }`, `
    { "up_to": 5, "answers": [ { "up_to": 5, "x": "0" }, { "x": "$second" } ] },
    { "answers": [ { "up_to": 5, "x": "$first" }, { "x": "$first * 1000 + $second" } ] }`)))
	c := rs.Charts["both"]
	if c.Word || len(c.Labels) != 0 {
		t.Errorf("a chart stating no word holds word %v and labels %v", c.Word, c.Labels)
	}
	cases := []struct{ first, second, x int }{
		{6, 7, 6007}, {100, 5, 100}, {5, 6, 6}, {5, 5, 0}, {-99, -99, 0},
		{6, 6, 6006}, {70000, 900, 70000900}, {-99, 800, 800}, {800, -99, 800},
	}
	for _, k := range cases {
		got := qachAnswer(t, c, qachN(k.first), qachN(k.second))
		if got.Word != "" || !reflect.DeepEqual(got.Numbers, []int{k.x}) {
			t.Errorf("Lookup(%d, %d) = %+v, want x %d and no word", k.first, k.second, got, k.x)
		}
	}
}

// VTT-1432
func TestQACHAChartIsKeyedByACategoryAndByWordsOfItsOwn(t *testing.T) {
	files := qachWith(qachBase(),
		"charts/byis.json", qachChart("byis", qachKeyQ, qachOnlyW, `
    { "is": "mike", "word": "m" }, { "is": "alpha", "word": "a" }, { "is": "zulu", "word": "z" }`),
		"charts/first.json", qachChart("first", qachKeyQ, qachOnlyW, `
    { "up_to": "zulu", "word": "z" }, { "word": "rest" }`),
		"charts/middle.json", qachChart("middle", qachKeyQ, qachOnlyW, `
    { "up_to": "mike", "word": "zm" }, { "word": "a" }`),
		"charts/noorder.json", qachChart("noorder", qachKeyR, qachOnlyX, `
    { "is": "november", "x": "5" }, { "is": "oscar", "x": "6" }`),
		"charts/entrys.json", qachChart("entrys", `{ "name": "u", "category": "uniform" }`, qachOnlyX, `
    { "is": "lima", "x": "5" }, { "is": "delta", "x": "6" }`),
		"charts/own.json", qachChart("own", qachKeyW+","+qachKeyR, qachWordX, `
    { "is": "lo", "answers": [ { "is": "oscar", "word": "lo_o", "x": "1" }, { "is": "november", "word": "lo_n", "x": "2" } ] },
    { "is": "hi", "answers": [ { "is": "november", "word": "hi_n", "x": "3" }, { "is": "oscar", "word": "hi_o", "x": "4" } ] }`))
	rs := qachLoad(t, files)
	one := map[string]map[string]string{
		"byis":   {"zulu": "z", "mike": "m", "alpha": "a"},
		"first":  {"zulu": "z", "mike": "rest", "alpha": "rest"},
		"middle": {"zulu": "zm", "mike": "zm", "alpha": "a"},
	}
	for id, want := range one {
		for value, word := range want {
			if got := qachAnswer(t, rs.Charts[id], qachW(value)); got.Word != word {
				t.Errorf("%s: Lookup(%s) = %q, want %q", id, value, got.Word, word)
			}
		}
	}
	if got := qachAnswer(t, rs.Charts["noorder"], qachW("oscar")); !reflect.DeepEqual(got.Numbers, []int{6}) {
		t.Errorf("noorder: Lookup(oscar) = %+v, want x 6", got)
	}
	if got := qachAnswer(t, rs.Charts["entrys"], qachW("lima")); !reflect.DeepEqual(got.Numbers, []int{5}) {
		t.Errorf("entrys: Lookup(lima) = %+v, want x 5", got)
	}
	own := rs.Charts["own"]
	wantKeys := []rules.ChartKey{{Name: "w", Words: []string{"hi", "lo"}}, {Name: "r", Category: "romeo"}}
	if !reflect.DeepEqual(own.Keys, wantKeys) {
		t.Errorf("own keys = %+v, want %+v", own.Keys, wantKeys)
	}
	for _, k := range []struct {
		w, r, word string
		x          int
	}{{"lo", "oscar", "lo_o", 1}, {"lo", "november", "lo_n", 2}, {"hi", "november", "hi_n", 3}, {"hi", "oscar", "hi_o", 4}} {
		got := qachAnswer(t, own, qachW(k.w), qachW(k.r))
		if want := (rules.Answer{Word: k.word, Numbers: []int{k.x}}); !reflect.DeepEqual(got, want) {
			t.Errorf("own: Lookup(%s, %s) = %+v, want %+v", k.w, k.r, got, want)
		}
	}
	for _, given := range [][]rules.KeyValue{
		{qachW("mid"), qachW("oscar")}, {qachW("hi"), qachW("zulu")}, {qachW("hi")}, {},
		{qachW("hi"), qachW("oscar"), qachW("oscar")}, {qachW(""), qachW("oscar")},
	} {
		if a, err := own.Lookup(given); err == nil {
			t.Errorf("own: Lookup(%v) = %+v, want a refusal", given, a)
		}
	}
}

// VTT-1432
func TestQACHAChartWrittenWrongDoesNotLoad(t *testing.T) {
	ok := `{ "up_to": 9, "word": "low", "x": "1" }, { "word": "high", "x": "2" }`
	cases := map[string]struct {
		chart string
		words []string
	}{
		"no key":                   {qachChart("c", ``, qachWordX, ok), []string{"keys"}},
		"three keys":               {qachChart("c", qachKeyN+","+qachKeyQ+","+qachKeyR, qachWordX, ok), []string{"keys"}},
		"two keys of one name":     {qachChart("c", qachKeyN+","+qachKeyN, qachWordX, `{ "answers": [ { "word": "a", "x": "1" } ] }`), []string{"n"}},
		"a key of no kind":         {qachChart("c", `{ "name": "n" }`, qachWordX, ok), []string{"n"}},
		"a key of two kinds":       {qachChart("c", `{ "name": "n", "number": true, "category": "quebec" }`, qachWordX, ok), []string{"n"}},
		"a key number false":       {qachChart("c", `{ "name": "n", "number": false }`, qachWordX, ok), []string{"n"}},
		"a key with no name":       {qachChart("c", `{ "number": true }`, qachWordX, ok), []string{"name"}},
		"a key's unknown field":    {qachChart("c", `{ "name": "n", "number": true, "least": 1 }`, qachWordX, ok), []string{"least"}},
		"a category not declared":  {qachChart("c", `{ "name": "q", "category": "nowhere" }`, qachOnlyW, `{ "is": "zulu", "word": "z" }`), []string{"nowhere"}},
		"a category that is none":  {qachChart("c", `{ "name": "q", "category": "golf" }`, qachOnlyW, `{ "is": "zulu", "word": "z" }`), []string{"golf"}},
		"no word of its own":       {qachChart("c", `{ "name": "w", "words": [] }`, qachOnlyW, `{ "is": "hi", "word": "z" }`), []string{"words"}},
		"a word of its own twice":  {qachChart("c", `{ "name": "w", "words": ["hi", "hi"] }`, qachOnlyW, `{ "is": "hi", "word": "z" }`), []string{"hi"}},
		"neither word nor number":  {qachChart("c", qachKeyN, `{ "word": false, "numbers": [] }`, `{ "up_to": 1 }, { }`), []string{"answer"}},
		"answer states no word":    {qachChart("c", qachKeyN, `{ "numbers": ["x"] }`, `{ "x": "1" }`), []string{"word"}},
		"answer states no numbers": {qachChart("c", qachKeyN, `{ "word": true }`, `{ "word": "a" }`), []string{"numbers"}},
		"a number named twice":     {qachChart("c", qachKeyN, `{ "word": false, "numbers": ["x", "x"] }`, `{ "x": "1" }`), []string{"x"}},
		"a number named up_to":     {qachChart("c", qachKeyN, `{ "word": false, "numbers": ["up_to"] }`, `{ "up_to": "1" }`), []string{"up_to"}},
		"a number named word":      {qachChart("c", qachKeyN, `{ "word": false, "numbers": ["word"] }`, `{ "word": "1" }`), []string{"word"}},
		"a number named is":        {qachChart("c", qachKeyN, `{ "word": false, "numbers": ["is"] }`, `{ "is": "1" }`), []string{"is"}},
		"a number named answers":   {qachChart("c", qachKeyN, `{ "word": false, "numbers": ["answers"] }`, `{ "answers": "1" }`), []string{"answers"}},
		"no row":                   {qachChart("c", qachKeyN, qachWordX, ``), []string{"rows"}},
		"no open last row":         {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "1" }, { "up_to": 12, "word": "high", "x": "2" }`), []string{"up_to"}},
		"an open row not last":     {qachChart("c", qachKeyN, qachWordX, `{ "word": "low", "x": "1" }, { "up_to": 12, "word": "high", "x": "2" }`), []string{"up_to"}},
		"two open rows":            {qachChart("c", qachKeyN, qachWordX, `{ "word": "low", "x": "1" }, { "word": "high", "x": "2" }`), []string{"up_to"}},
		"bounds that descend":      {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "a", "x": "1" }, { "up_to": 8, "word": "b", "x": "1" }, { "word": "high", "x": "2" }`), []string{"up_to"}},
		"a bound twice":            {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "a", "x": "1" }, { "up_to": 9, "word": "b", "x": "1" }, { "word": "high", "x": "2" }`), []string{"up_to"}},
		"a bound that is a word":   {qachChart("c", qachKeyN, qachWordX, `{ "up_to": "zulu", "word": "a", "x": "1" }, { "word": "high", "x": "2" }`), []string{"up_to"}},
		"a bound that is half":     {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 1.5, "word": "a", "x": "1" }, { "word": "high", "x": "2" }`), []string{"up_to"}},
		"a number key by is":       {qachChart("c", qachKeyN, qachWordX, `{ "is": "nine", "word": "a", "x": "1" }, { "word": "high", "x": "2" }`), []string{"is"}},
		"a value with no row":      {qachChart("c", qachKeyQ, qachOnlyW, `{ "is": "zulu", "word": "z" }, { "is": "alpha", "word": "a" }`), []string{"mike"}},
		"a value with two rows":    {qachChart("c", qachKeyQ, qachOnlyW, `{ "is": "zulu", "word": "z" }, { "is": "mike", "word": "m" }, { "is": "alpha", "word": "a" }, { "is": "mike", "word": "m2" }`), []string{"mike"}},
		"a row for no value":       {qachChart("c", qachKeyQ, qachOnlyW, `{ "is": "zulu", "word": "z" }, { "is": "mike", "word": "m" }, { "is": "alpha", "word": "a" }, { "is": "oscar", "word": "o" }`), []string{"oscar"}},
		"a row of neither way":     {qachChart("c", qachKeyR, qachOnlyW, `{ "is": "oscar", "word": "z" }, { "word": "m" }`), []string{"c.json"}},
		"rows of both ways":        {qachChart("c", qachKeyQ, qachOnlyW, `{ "is": "zulu", "word": "z" }, { "up_to": "mike", "word": "m" }, { "word": "a" }`), []string{"c.json"}},
		"a row of both ways":       {qachChart("c", qachKeyQ, qachOnlyW, `{ "is": "zulu", "up_to": "zulu", "word": "z" }, { "word": "a" }`), []string{"c.json"}},
		"bands against the order":  {qachChart("c", qachKeyQ, qachOnlyW, `{ "up_to": "mike", "word": "z" }, { "up_to": "zulu", "word": "m" }, { "word": "a" }`), []string{"up_to"}},
		"a band's value twice":     {qachChart("c", qachKeyQ, qachOnlyW, `{ "up_to": "mike", "word": "z" }, { "up_to": "mike", "word": "m" }, { "word": "a" }`), []string{"up_to"}},
		"a band up to no value":    {qachChart("c", qachKeyQ, qachOnlyW, `{ "up_to": "oscar", "word": "z" }, { "word": "a" }`), []string{"oscar"}},
		"a band up to a number":    {qachChart("c", qachKeyQ, qachOnlyW, `{ "up_to": 1, "word": "z" }, { "word": "a" }`), []string{"up_to"}},
		"bands with no open band":  {qachChart("c", qachKeyQ, qachOnlyW, `{ "up_to": "zulu", "word": "z" }, { "up_to": "alpha", "word": "a" }`), []string{"up_to"}},
		"bands over no order":      {qachChart("c", qachKeyR, qachOnlyW, `{ "up_to": "oscar", "word": "z" }, { "word": "a" }`), []string{"up_to"}},
		"one band over no order":   {qachChart("c", qachKeyR, qachOnlyW, `{ "word": "a" }`), []string{"c.json"}},
		"bands over its own words": {qachChart("c", qachKeyW, qachOnlyW, `{ "up_to": "hi", "word": "z" }, { "word": "a" }`), []string{"c.json"}},
		"a word of its own left":   {qachChart("c", qachKeyW, qachOnlyW, `{ "is": "hi", "word": "z" }`), []string{"lo"}},
		"a word it does not write": {qachChart("c", qachKeyW, qachOnlyW, `{ "is": "hi", "word": "z" }, { "is": "lo", "word": "z" }, { "is": "mid", "word": "z" }`), []string{"mid"}},
		"a number it states not":   {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "1" }, { "word": "high", "x": "2", "y": "3" }`), []string{"y"}},
		"a number left out":        {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low" }, { "word": "high", "x": "2" }`), []string{"x"}},
		"a word left out":          {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "1" }, { "x": "2" }`), []string{"word"}},
		"a word it states not":     {qachChart("c", qachKeyN, qachOnlyX, `{ "up_to": 9, "x": "1" }, { "word": "high", "x": "2" }`), []string{"word"}},
		"an empty word":            {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "", "x": "1" }, { "word": "high", "x": "2" }`), []string{"word"}},
		"the word usage":           {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "usage", "x": "1" }, { "word": "high", "x": "2" }`), []string{"usage"}},
		"the word effect":          {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "1" }, { "word": "effect", "x": "2" }`), []string{"effect"}},
		"a number not a string":    {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": 1 }, { "word": "high", "x": "2" }`), []string{"x"}},
		"a number left empty":      {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "" }, { "word": "high", "x": "2" }`), []string{"x"}},
		"a number that parses not": {qachChart("c", qachKeyN, qachWordX, `{ "up_to": 9, "word": "low", "x": "1 +" }, { "word": "high", "x": "2" }`), []string{"x"}},
		"answers on one key":       {qachChart("c", qachKeyN, qachWordX, `{ "answers": [ { "word": "a", "x": "1" } ] }`), []string{"answers"}},
		"no answers on two keys":   {qachChart("c", qachKeyN+","+qachKeyQ, qachWordX, `{ "word": "a", "x": "1" }`), []string{"answers"}},
		"empty answers":            {qachChart("c", qachKeyN+","+qachKeyQ, qachWordX, `{ "answers": [] }`), []string{"answers"}},
		"a second key left short":  {qachChart("c", qachKeyN+","+qachKeyQ, qachWordX, `{ "up_to": 3, "answers": [ { "word": "a", "x": "1" } ] }, { "answers": [ { "is": "zulu", "word": "a", "x": "1" }, { "is": "mike", "word": "a", "x": "1" } ] }`), []string{"alpha"}},
		"a second key given twice": {qachChart("c", qachKeyN+","+qachKeyQ, qachWordX, `{ "answers": [ { "up_to": "mike", "word": "a", "x": "1" }, { "up_to": "mike", "word": "b", "x": "1" }, { "word": "a", "x": "1" } ] }`), []string{"up_to"}},
		"answers three deep":       {qachChart("c", qachKeyN+","+qachKeyQ, qachWordX, `{ "answers": [ { "answers": [ { "word": "a", "x": "1" } ] } ] }`), []string{"answers"}},
		"a field it has not":       {`{ "id": "c", "name": "C", "description": "d", "visibility": "seen", "notes": "n", "keys": [` + qachKeyN + `], "answer": ` + qachWordX + `, "rows": [` + ok + `] }`, []string{"notes"}},
		"no id":                    {`{ "name": "C", "description": "d", "visibility": "seen", "keys": [` + qachKeyN + `], "answer": ` + qachWordX + `, "rows": [` + ok + `] }`, []string{"id"}},
		"no name":                  {`{ "id": "c", "description": "d", "visibility": "seen", "keys": [` + qachKeyN + `], "answer": ` + qachWordX + `, "rows": [` + ok + `] }`, []string{"name"}},
		"no description":           {`{ "id": "c", "name": "C", "visibility": "seen", "keys": [` + qachKeyN + `], "answer": ` + qachWordX + `, "rows": [` + ok + `] }`, []string{"description"}},
		"no rows":                  {`{ "id": "c", "name": "C", "description": "d", "visibility": "seen", "keys": [` + qachKeyN + `], "answer": ` + qachWordX + ` }`, []string{"rows"}},
		"no answer":                {`{ "id": "c", "name": "C", "description": "d", "visibility": "seen", "keys": [` + qachKeyN + `], "rows": [` + ok + `] }`, []string{"answer"}},
		"an id with a hyphen":      {qachChart("c-d", qachKeyN, qachWordX, ok), []string{"c-d"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			qachRefused(t, qachWith(qachBase(), "charts/c.json", c.chart), append(c.words, "c.json")...)
		})
	}
	t.Run("the chart loads as written", func(t *testing.T) {
		qachLoad(t, qachWith(qachBase(), "charts/c.json", qachChart("c", qachKeyN, qachWordX, ok)))
	})
}

// VTT-1432
func TestQACHAChartsIdIsNoOtherThingsId(t *testing.T) {
	ok := `{ "up_to": 9, "word": "low", "x": "1" }, { "word": "high", "x": "2" }`
	others := map[string][2]string{
		"another chart": {"charts/other.json", qachChart("taken", qachKeyN, qachOnlyX, `{ "x": "1" }`)},
		"an entry":      {"catalogue/taken.json", `{ "id": "taken", "name": "T", "description": "d", "form": "widget" }`},
		"an ability": {"abilities/taken.json", qachAbility("taken", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" } ] }`)},
		"a condition": {"conditions/taken.json", `{ "id": "taken", "name": "T", "description": "d" }`},
	}
	for name, other := range others {
		t.Run(name, func(t *testing.T) {
			alone := qachWith(qachBase(), other[0], other[1])
			qachLoad(t, alone)
			qachRefused(t, qachWith(alone, "charts/c.json", qachChart("taken", qachKeyN, qachWordX, ok)), "taken")
		})
	}
}

// VTT-1414
func TestQACHAnAnswersNumberReadsTheChartsNumberKeysAlone(t *testing.T) {
	reads := map[string]string{
		"a sheet's number":       "@golf",
		"a caster's number":      "@caster.golf",
		"a target's number":      "@target.golf + $n",
		"a resource":             "#kilo",
		"a maximum":              "^kilo",
		"a name that is no key":  "$m",
		"a die":                  "1d6",
		"a die sized by the key": "1d($n)",
		"a category":             "~quebec",
		"a number per value":     "@sierra[zulu]",
		"another chart":          "lookup(other, x, n: $n)",
		"itself":                 "lookup(c, x, n: $n, w: hi)",
		"a sum over a place":     "sum(held, hotel)",
		"a reading":              "count($n where face at_least 2)",
		"a key of words":         "$w",
		"a key with a scope":     "$caster.n",
	}
	for name, x := range reads {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachBase(),
				"charts/other.json", qachChart("other", qachKeyN, qachOnlyX, `{ "x": "1" }`),
				"charts/c.json", qachChart("c", qachKeyN+","+qachKeyW, qachOnlyX, `
    { "answers": [ { "is": "hi", "x": "`+x+`" }, { "is": "lo", "x": "$n" } ] }`))
			qachRefused(t, files, "c.json")
		})
	}
	t.Run("a row below the last reads its key", func(t *testing.T) {
		rs := qachLoad(t, qachWith(qachBase(), "charts/c.json", qachChart("c", qachKeyN, qachOnlyX, `
    { "up_to": 4, "x": "($n + 1) * $n" }, { "x": "max(0, 100 - $n)" }`)))
		for n, want := range map[int]int{3: 12, 4: 20, -5: 20, 5: 95, 100: 0, 5000: 0} {
			if got := qachAnswer(t, rs.Charts["c"], qachN(n)); !reflect.DeepEqual(got.Numbers, []int{want}) {
				t.Errorf("Lookup(%d) = %v, want %d", n, got.Numbers, want)
			}
		}
	})
}
