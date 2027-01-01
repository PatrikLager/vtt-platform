package rules_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// tangoChart is keyed by words of its own, mood, and answers a word and tally.
func tangoChart() propDoc {
	return propDoc{"id": "tango", "name": "Tango", "description": "The fixture's tango.",
		"visibility": "seen",
		"keys":       []any{propDoc{"name": "mood", "words": []any{"sour", "glad"}}},
		"answer":     propDoc{"word": true, "numbers": []any{"tally"}},
		"rows": []any{propDoc{"is": "sour", "word": "grim", "tally": "1"},
			propDoc{"is": "glad", "word": "fine", "tally": "2"}}}
}

// uniformChart is keyed by the category kilo, and answers tally and no word.
func uniformChart() propDoc {
	return propDoc{"id": "uniform", "name": "Uniform", "description": "The fixture's uniform.",
		"visibility": "seen",
		"keys":       []any{propDoc{"name": "kind", "category": "kilo"}},
		"answer":     propDoc{"word": false, "numbers": []any{"tally"}},
		"rows":       []any{propDoc{"is": "lima", "tally": "1"}, propDoc{"is": "mike", "tally": "2"}}}
}

const papaValues = `{"heft": 2, "kilo": "lima", "quebec": {"charlie": 6, "alfa": 8, "bravo": 12}}`

// lookupRuleset is testdata/valid with, after its own properties, quebec, a
// number per value of golf, the categories golf, ordered, and kilo, and romeo,
// a number per value of kilo; a form oscar listing heft, kilo and quebec, in
// the place mike; one entry of it, papa, holding values; the charts sierra,
// tango and uniform; and the ability probe, whose file is ability.
func lookupRuleset(t *testing.T, ability, values string, edit func(m map[string]any)) string {
	t.Helper()
	dir := formsManifest(t, func(m map[string]any) {
		for _, p := range []propDoc{perProp("quebec", "golf"), golfProp(), kiloProp(), perProp("romeo", "kilo")} {
			m["properties"] = append(m["properties"].([]any), p)
		}
		m["forms"] = []any{formDoc{"key": "oscar", "name": "Oscar", "description": "The fixture's oscar.",
			"properties": []any{"heft", "kilo", "quebec"}}}
		m["places"] = []any{propDoc{"key": "mike", "name": "Mike", "description": "Holds an oscar.",
			"forms": []any{"oscar"}, "others_may_choose": false}}
		back := m["sheet"].([]any)[1].(map[string]any)
		back["sections"] = append(back["sections"].([]any), propDoc{"name": "Stores", "places": []any{"mike"}})
		if edit != nil {
			edit(m)
		}
	})
	for _, sub := range []string{"charts", "catalogue"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, chart := range []propDoc{sierraChart(), tangoChart(), uniformChart()} {
		writeJSONFile(t, filepath.Join(dir, "charts", chart["id"].(string)+".json"), chart)
	}
	writeFile(t, filepath.Join(dir, "catalogue", "papa.json"),
		`{"id": "papa", "name": "N", "description": "D", "form": "oscar", "values": `+values+`}`)
	if ability != "" {
		writeFile(t, filepath.Join(dir, "abilities", "probe.json"), ability)
	}
	return dir
}

const probeFile = "abilities/probe.json"

// probe is the ability probe, used with an oscar of mike, running steps, a
// list written with no brackets, in one lap over its targets.
func probe(steps string) string {
	return probeOf(`"item": {"place": "mike", "form": "oscar"},`, `[{"each": "target", "steps": [`+steps+`]}]`)
}

func probeOf(item, procedure string) string {
	return `{"id": "probe", "name": "Probe", "usage": "at_will", ` + item +
		` "targeting": {"range": 1, "max_targets": 2}, "procedure": ` + procedure + `}`
}

func loadProbe(t *testing.T, ability string) *rules.CompiledPower {
	t.Helper()
	rs, err := rules.Load(lookupRuleset(t, ability, papaValues, nil))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs.Compiled["probe"]
}

// refuseIn loads dir and wants the refusal of file's field in words.
func refuseIn(t *testing.T, dir, file, field, words string) {
	t.Helper()
	_, err := rules.Load(dir)
	want := fmt.Sprintf("rules: %s: field %q: %s", filepath.Join(dir, file), field, words)
	if err == nil || err.Error() != want {
		t.Errorf("Load = %v\nwant %s", err, want)
	}
}

// refuseStep wants the refusal of field, of the step at in probe's lap.
func refuseStep(t *testing.T, steps string, at int, field, words string) {
	t.Helper()
	refuseIn(t, lookupRuleset(t, probe(steps), papaValues, nil), probeFile,
		fmt.Sprintf("procedure[0].steps[%d].%s", at, field), words)
}

const (
	rollShove   = `{"roll": "1d20 + @caster.brawn", "as": "shove"}`
	lookSierra  = `{"lookup": "sierra", "keys": {"push": "$shove", "frame": "~target.golf"}, "word": "result", "numbers": {"tally": "spill"}}`
	spillPool   = `{"effect": "resource_change", "resource": "pool_a", "by": "0 - $spill", "on": "target"}`
	everyResult = `{"branch": "result", "arms": {"held": [], "down": [` + spillPool + `], "swayed": []}}`
)

// temper binds the label temper to then or to otherwise.
func temper(then, otherwise string) string {
	return fmt.Sprintf(`{"compare": "shove", "is": "at_least", "against": "10", "then": %q, "else": %q, "as": "temper"}`,
		then, otherwise)
}

func compareGolf(read, is, against string) string {
	return fmt.Sprintf(`{"compare": %q, "is": %q, "against": %q, "then": "solid", "else": "light", "as": "frame"}`,
		read, is, against)
}

const frameArms = `{"branch": "frame", "arms": {"solid": [], "light": []}}`

// VTT-1409
func TestACompareReadsACategory(t *testing.T) {
	t.Run("the step run", compareRuns)
	t.Run("an ordered category by each of the five words", func(t *testing.T) {
		for _, is := range []string{rules.AtLeast, rules.MoreThan, rules.AtMost, rules.LessThan, rules.Equal} {
			cp := loadProbe(t, probe(compareGolf("~target.golf", is, "alfa")+", "+frameArms))
			got := firstStep[rules.CompareStep](t, cp)
			want := rules.CompareStep{Compare: "~target.golf", Is: is, Then: "solid", Else: "light", As: "frame",
				Scope: rules.ScopeTarget, Category: "golf", Value: "alfa"}
			if got != want {
				t.Errorf("%s: step = %+v, want %+v", is, got, want)
			}
		}
	})
	t.Run("one not ordered by equal, the item's and the caster's", func(t *testing.T) {
		cp := loadProbe(t, probe(compareGolf("~item.kilo", "equal", "mike")+", "+frameArms))
		got := firstStep[rules.CompareStep](t, cp)
		if got.Scope != rules.ScopeItem || got.Category != "kilo" || got.Value != "mike" || got.Against != nil {
			t.Errorf("step = %+v", got)
		}
		cp = loadProbe(t, probeOf("", `[`+compareGolf("~caster.golf", "less_than", "bravo")+`, `+frameArms+`]`))
		if got := firstStep[rules.CompareStep](t, cp); got.Scope != rules.ScopeCaster || got.Value != "bravo" {
			t.Errorf("step = %+v", got)
		}
	})
	t.Run("a compare of a number reads no category", func(t *testing.T) {
		cp := loadProbe(t, probe(rollShove+", "+temper("sour", "glad")))
		got := firstStep[rules.CompareStep](t, cp)
		if got.Scope != rules.ScopeNone || got.Category != "" || got.Value != "" || got.Against.String() != "10" {
			t.Errorf("step = %+v", got)
		}
		reads := cp.Reads()
		if len(reads) != 2 || reads[1].Where != `compare "temper"` {
			t.Errorf("Reads() = %+v", reads)
		}
	})
	const byOrder = `compares category "kilo" by order, and the ruleset does not state it ordered`
	for name, c := range map[string]struct{ step, field, words string }{
		"at_least, not ordered":  {compareGolf("~item.kilo", "at_least", "mike"), "is", byOrder},
		"more_than, not ordered": {compareGolf("~item.kilo", "more_than", "mike"), "is", byOrder},
		"at_most, not ordered":   {compareGolf("~item.kilo", "at_most", "mike"), "is", byOrder},
		"less_than, not ordered": {compareGolf("~item.kilo", "less_than", "mike"), "is", byOrder},
		"a word that is no value": {compareGolf("~target.golf", "equal", "lima"), "against",
			`"lima" is no value of category "golf"`},
		"an expression for a value": {compareGolf("~target.golf", "equal", "1 + 1"), "against",
			`"1 + 1" is no value of category "golf"`},
		"another category's value, not ordered": {compareGolf("~item.kilo", "equal", "alfa"), "against",
			`"alfa" is no value of category "kilo"`},
		"a number": {compareGolf("~target.brawn", "equal", "alfa"), "compare",
			`reads number property "brawn" as a category`},
		"a resource": {compareGolf("~target.pool_a", "equal", "alfa"), "compare",
			`reads resource property "pool_a" as a category`},
		"no property": {compareGolf("~target.zulu", "equal", "alfa"), "compare", `references undeclared property "zulu"`},
		"a bare read": {compareGolf("~golf", "equal", "alfa"), "compare",
			"bare reference ~golf not allowed here: this is a two-actor position, write ~caster.golf or ~target.golf"},
		"a category the form does not list": {compareGolf("~item.golf", "equal", "alfa"), "compare",
			`reads ~item.golf, which form "oscar" does not list`},
		"a number the form lists": {compareGolf("~item.heft", "equal", "alfa"), "compare",
			`reads number property "heft" as a category`},
		"more than a read": {compareGolf("~target.golf + 1", "equal", "alfa"), "compare",
			`rules: expr: parse error at position 13: unexpected trailing input "+"`},
		"no key": {compareGolf("~", "equal", "alfa"), "compare",
			`rules: expr: parse error at position 0: expected identifier after '~'`},
		"then and else alike": {`{"compare": "~target.golf", "is": "equal", "against": "alfa", "then": "x", "else": "x", "as": "frame"}`,
			"else", `must differ from then: both are "x"`},
		"a category read as a number": {`{"let": "@item.kilo", "as": "n"}`, "let",
			`reads category property "kilo" as a number`},
	} {
		t.Run(name, func(t *testing.T) { refuseStep(t, c.step, 0, c.field, c.words) })
	}
	t.Run("the target's outside a lap", func(t *testing.T) {
		ability := probeOf("", `[`+compareGolf("~target.golf", "equal", "alfa")+`]`)
		refuseIn(t, lookupRuleset(t, ability, papaValues, nil), probeFile, "procedure[0].compare",
			"reads ~target.golf outside an each over targets")
	})
	t.Run("the item's with no item", func(t *testing.T) {
		ability := probeOf("", `[`+compareGolf("~item.kilo", "equal", "mike")+`]`)
		refuseIn(t, lookupRuleset(t, ability, papaValues, nil), probeFile, "procedure[0].compare",
			"reads ~item.kilo, and the ability names no item")
	})
	t.Run("the item's, which an entry of the form does not hold", func(t *testing.T) {
		dir := lookupRuleset(t, probe(compareGolf("~item.kilo", "equal", "mike")), `{"heft": 2}`, nil)
		refuseIn(t, dir, probeFile, "procedure[0].steps[0].compare",
			`reads ~item.kilo, and entry "papa" of form "oscar" holds no value for it`)
	})
}

// VTT-1416
func TestALookupStepBindsTheAnswer(t *testing.T) {
	t.Run("the step run", lookupStepRuns)
	t.Run("the word as a label and the number as a number", func(t *testing.T) {
		cp := loadProbe(t, probe(strings.Join([]string{rollShove, lookSierra,
			`{"outcome": "result", "from": "shove"}`, everyResult}, ", ")))
		got := firstStep[rules.LookupStep](t, cp)
		if got.Chart != "sierra" || got.Word != "result" || !maps.Equal(got.Numbers, map[string]string{"tally": "spill"}) {
			t.Errorf("step = %+v", got)
		}
		if len(got.Keys) != 2 || got.Keys[0].Name != "push" || got.Keys[0].Number.String() != "$shove" ||
			got.Keys[0].Category != nil || got.Keys[0].Label != "" || got.Keys[1].Name != "frame" ||
			got.Keys[1].Category.String() != "~target.golf" || got.Keys[1].Number != nil {
			t.Errorf("Keys = %+v", got.Keys)
		}
		var where []string
		for _, read := range cp.Reads() {
			where = append(where, read.Where+": "+read.Expr.String())
		}
		want := []string{`roll "shove": 1d20 + @caster.brawn`, `lookup "sierra": $shove`, `lookup "sierra": ~target.golf`,
			`resource_change on "pool_a": 0 - $spill`}
		if !slices.Equal(where, want) {
			t.Errorf("Reads() = %q, want %q", where, want)
		}
	})
	t.Run("keys of the other kinds, and no number taken", func(t *testing.T) {
		cp := loadProbe(t, probe(strings.Join([]string{rollShove, temper("sour", "glad"),
			`{"lookup": "tango", "keys": {"mood": "temper"}, "word": "how", "numbers": {}}`,
			`{"branch": "how", "arms": {"grim": [], "fine": []}}`,
			`{"lookup": "uniform", "keys": {"kind": "~item.kilo"}, "numbers": {"tally": "n"}}`,
			`{"let": "$n + 1", "as": "m"}`}, ", ")))
		steps := stepsOf[rules.LookupStep](cp)
		if len(steps) != 2 || steps[0].Keys[0].Label != "temper" || steps[0].Keys[0].Number != nil ||
			steps[0].Keys[0].Category != nil || steps[0].Word != "how" || len(steps[0].Numbers) != 0 {
			t.Fatalf("steps = %+v", steps)
		}
		if steps[1].Word != "" || steps[1].Keys[0].Category.String() != "~item.kilo" {
			t.Errorf("the second step = %+v", steps[1])
		}
	})
	t.Run("a label every arm of a branch bound", func(t *testing.T) {
		loadProbe(t, probe(strings.Join([]string{rollShove, compareGolf("~target.golf", "equal", "alfa"),
			`{"branch": "frame", "arms": {"solid": [` + temper("sour", "glad") + `], "light": [` + temper("glad", "sour") + `]}}`,
			`{"lookup": "tango", "keys": {"mood": "temper"}, "word": "how", "numbers": {"tally": "n"}}`}, ", ")))
	})
	t.Run("in a procedure, a key spliced in", func(t *testing.T) {
		dir := lookupRuleset(t, probe(rollShove+`, {"call": "looked", "with": {"amount": "@caster.brawn"}, "as": "got"}`),
			papaValues, nil)
		writeFile(t, filepath.Join(dir, "procedures", "looked.json"), `{"id": "looked", "params": {"amount": "expr"},
			"steps": [{"lookup": "sierra", "keys": {"push": "{amount} + 1", "frame": "~target.golf"},
				"word": "result", "numbers": {}}], "result": "result"}`)
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := firstStep[rules.LookupStep](t, rs.Compiled["probe"]).Keys[0].Number.String(); got != "(@caster.brawn) + 1" {
			t.Errorf("the key reads %q", got)
		}
		writeFile(t, filepath.Join(dir, "procedures", "looked.json"), `{"id": "looked", "params": {"amount": "expr"},
			"steps": [{"lookup": "sierra", "keys": {"push": "{more}", "frame": "~target.golf"},
				"word": "result", "numbers": {}}], "result": "result"}`)
		refuseIn(t, dir, "procedures/looked.json", "steps[0].keys.push", "placeholder {more} does not name a declared param")
	})
	look := func(chart, keys, rest string) string {
		return fmt.Sprintf(`{"lookup": %q, "keys": %s%s}`, chart, keys, rest)
	}
	const sierraKeys = `{"push": "$shove", "frame": "~target.golf"}`
	const took = `, "word": "result", "numbers": {"tally": "spill"}`
	const mood = `, "word": "how", "numbers": {}`
	const noKind = `, "numbers": {"tally": "n"}`
	cases := map[string]struct {
		steps  []string
		field  string
		words  string
		before string
	}{
		"a chart the ruleset does not have": {[]string{look("zulu", sierraKeys, took)}, "lookup",
			`looks up chart "zulu", which the ruleset does not have`, ""},
		"a key the chart does not have": {[]string{look("sierra", `{"push": "$shove", "frame": "~target.golf", "pull": "1"}`, took)},
			"keys.pull", `chart "sierra" has no key "pull"`, ""},
		"a key twice": {[]string{look("sierra", `{"push": "$shove", "frame": "~target.golf", "push": "1"}`, took)},
			"keys.push", "is written twice: a lookup gives a key once", ""},
		"a key not at all": {[]string{look("sierra", `{"push": "$shove"}`, took)},
			"keys.frame", `must be set: chart "sierra" is looked up by key "frame"`, ""},
		"the first key not at all": {[]string{look("sierra", `{"frame": "~target.golf"}`, took)},
			"keys.push", `must be set: chart "sierra" is looked up by key "push"`, ""},
		"a category other than the key's": {[]string{look("sierra", `{"push": "$shove", "frame": "~item.kilo"}`, took)},
			"keys.frame", `reads category "kilo", and key "frame" of chart "sierra" is of category "golf"`, ""},
		"an expression for a category key": {[]string{look("sierra", `{"push": "$shove", "frame": "1"}`, took)},
			"keys.frame", `rules: expr: parse error at position 0: expected a category read, written ~key or ~scope.key, found "1"`, ""},
		"a word for a category key": {[]string{look("uniform", `{"kind": "lima"}`, noKind)},
			"keys.kind", `rules: expr: parse error at position 0: expected a category read, written ~key or ~scope.key, found "lima"`, ""},
		"a category key reading a number": {[]string{look("uniform", `{"kind": "~caster.brawn"}`, noKind)},
			"keys.kind", `reads number property "brawn" as a category`, ""},
		"a category for a number key": {[]string{look("sierra", `{"push": "~target.golf", "frame": "~target.golf"}`, took)},
			"keys.push", "rules: expr: parse error at position 0: a category is no number: it stands in [ ], as a key of a lookup, or in a compare step", ""},
		"a die in a number key": {[]string{look("sierra", `{"push": "1d6", "frame": "~target.golf"}`, took)},
			"keys.push", "holds dice, and only a roll step rolls", ""},
		"a reading in a number key": {[]string{look("sierra", `{"push": "count($shove)", "frame": "~target.golf"}`, took)},
			"keys.push", "holds count($shove), and a reading stands in a let, a by or a times", ""},
		"a number key reading a name not bound": {[]string{look("sierra", `{"push": "$zulu", "frame": "~target.golf"}`, took)},
			"keys.push", `reads "zulu", which no earlier step on this path bound`, ""},
		"a label that can hold a word the key does not list": {[]string{temper("sour", "bitter"), look("tango", `{"mood": "temper"}`, mood)},
			"keys.mood", `reads "temper", which can hold "bitter", and key "mood" of chart "tango" lists no such word`, ""},
		"a label whose first word the key does not list": {[]string{temper("bitter", "glad"), look("tango", `{"mood": "temper"}`, mood)},
			"keys.mood", `reads "temper", which can hold "bitter", and key "mood" of chart "tango" lists no such word`, ""},
		"a number for a key of words": {[]string{look("tango", `{"mood": "shove"}`, mood)},
			"keys.mood", `reads "shove" as a label, and it holds a number`, ""},
		"a name not bound for a key of words": {[]string{look("tango", `{"mood": "temper"}`, mood)},
			"keys.mood", `reads "temper", which no earlier step on this path bound`, ""},
		"an expression for a key of words": {[]string{temper("sour", "glad"), look("tango", `{"mood": "$temper"}`, mood)},
			"keys.mood", `gives "$temper", and a key of the chart's own words is given by the bare name of a label an earlier step bound`, ""},
		"a label one arm of a branch bound": {[]string{compareGolf("~target.golf", "equal", "alfa"),
			`{"branch": "frame", "arms": {"solid": [` + temper("sour", "glad") + `], "light": []}}`, look("tango", `{"mood": "temper"}`, mood)},
			"keys.mood", `reads "temper", which not every path to this step bound`, ""},
		"no word, of a chart that answers one": {[]string{look("sierra", sierraKeys, `, "numbers": {}`)},
			"word", `must be set: chart "sierra" answers a word`, ""},
		"a word, of a chart that answers none": {[]string{look("uniform", `{"kind": "~item.kilo"}`, `, "word": "w", "numbers": {}`)},
			"word", `chart "uniform" answers no word`, ""},
		"a number the chart does not answer": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {"heft": "n"}`)},
			"numbers.heft", `chart "sierra" answers no number "heft"`, ""},
		"no numbers": {[]string{look("sierra", sierraKeys, `, "word": "result"`)}, "numbers", "must be set", ""},
		"no keys":    {[]string{`{"lookup": "sierra", "word": "result", "numbers": {}}`}, "keys", "must be set", ""},
		"numbers that are no object": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": ["tally"]`)},
			"numbers", "must be an object holding a name for each number the step takes", ""},
		"keys that are no object": {[]string{look("sierra", `"$shove"`, took)},
			"keys", "must be an object holding a string for each key of the chart", ""},
		"a number twice": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {"tally": "a", "tally": "b"}`)},
			"numbers.tally", "is written twice: a lookup takes a number once", ""},
		"a word bound already": {[]string{look("sierra", sierraKeys, `, "word": "shove", "numbers": {}`)},
			"word", `binds "shove", which an earlier step on this path bound`, ""},
		"a number bound already": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {"tally": "shove"}`)},
			"numbers.tally", `binds "shove", which an earlier step on this path bound`, ""},
		"the word and a number under one name": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {"tally": "result"}`)},
			"numbers.tally", `binds "result", which an earlier step on this path bound`, ""},
		"a number bound to no name": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {"tally": "a-b"}`)},
			"numbers.tally", `"a-b" is not a name: a name matches ^[A-Za-z_][A-Za-z0-9_]*$`, ""},
		"a field of no lookup": {[]string{look("sierra", sierraKeys, took+`, "as": "x"`)},
			"as", `is not a field of step "lookup"`, ""},
		"an outcome from a number it bound": {[]string{look("sierra", sierraKeys, took), `{"outcome": "result", "from": "spill"}`},
			"from", `reads "spill", which neither a roll step nor a let holding a reading bound`, ""},
		"a branch with no arm for a word of another answer": {[]string{look("sierra", sierraKeys, took),
			`{"branch": "result", "arms": {"held": [], "down": []}}`},
			"arms", `holds no arm for "swayed", which "result" can hold`, ""},
		"a number it did not take": {[]string{look("sierra", sierraKeys, `, "word": "result", "numbers": {}`), `{"let": "$spill", "as": "n"}`},
			"let", `reads "spill", which no earlier step on this path bound`, ""},
		"the word read as a number": {[]string{look("sierra", sierraKeys, took), `{"let": "$result", "as": "n"}`},
			"let", `reads "result" as a number, and it holds a label`, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			steps := append([]string{rollShove}, c.steps...)
			refuseStep(t, strings.Join(steps, ", "), len(steps)-1, c.field, c.words)
		})
	}
}

// partRuleset is lookupRuleset with a derived property, sierra_d, of one part.
func partRuleset(t *testing.T, expression string) string {
	t.Helper()
	return lookupRuleset(t, "", papaValues, func(m map[string]any) {
		m["properties"] = append(m["properties"].([]any), propDoc{"key": "sierra_d", "type": "derived", "name": "S",
			"description": "D", "parts": []any{propDoc{"name": "P", "expression": expression}}})
	})
}

const partField = "properties[9].parts[0].expression"

// VTT-1417
func TestAnExpressionReadsAnAnswersNumber(t *testing.T) {
	t.Run("the read evaluated", answerReadRuns)
	t.Run("in a step, wherever a number stands", func(t *testing.T) {
		const read = "lookup(sierra, tally, push: @caster.brawn + 10, frame: ~target.golf)"
		cp := loadProbe(t, probe(strings.Join([]string{
			`{"roll": "1d20 + ` + read + `", "as": "shove"}`,
			`{"let": "lookup(tango, tally, mood: sour) + lookup(uniform, tally, kind: ~item.kilo)", "as": "n"}`,
			`{"compare": "n", "is": "at_least", "against": "` + read + `", "then": "a", "else": "b", "as": "c"}`,
			`{"effect": "resource_change", "resource": "pool_a", "by": "` + read + `", "on": "target"}`,
			`{"each": "count", "times": "lookup(sierra, tally, push: $n, frame: ~caster.golf)", "ceiling": 3,
				"steps": [{"let": "1", "as": "x"}]}`}, ", ")))
		var got []string
		for _, r := range cp.Reads() {
			got = append(got, rules.Lookups(r.Expr)...)
		}
		want := []string{"sierra.tally push=(expr) frame=~target.golf", "tango.tally mood=sour",
			"uniform.tally kind=~item.kilo", "sierra.tally push=(expr) frame=~target.golf",
			"sierra.tally push=(expr) frame=~target.golf", "sierra.tally push=(expr) frame=~caster.golf"}
		if !slices.Equal(got, want) {
			t.Errorf("the steps look up %q, want %q", got, want)
		}
	})
	t.Run("in a part of a derived property, its reads bare", func(t *testing.T) {
		rs, err := rules.Load(partRuleset(t, "lookup(sierra, tally, push: @brawn + @romeo[lima], frame: ~golf) + lookup(tango, tally, mood: glad)"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		got := rules.Lookups(rs.Property("sierra_d").Parts[0].Expression)
		if want := []string{"sierra.tally push=(expr) frame=~golf", "tango.tally mood=glad"}; !slices.Equal(got, want) {
			t.Errorf("the part looks up %q, want %q", got, want)
		}
	})
	const of = ` of chart "sierra"`
	for name, c := range map[string]struct{ read, words string }{
		"a chart the ruleset does not have": {"lookup(zulu, tally, push: 1)", `looks up chart "zulu", which the ruleset does not have`},
		"a number the answers do not hold": {"lookup(sierra, heft, push: 1, frame: ~target.golf)",
			`reads number "heft"` + of + `, and its answers hold no such number`},
		"a key twice": {"lookup(sierra, tally, push: 1, frame: ~target.golf, push: 2)", `gives key "push"` + of + ` twice`},
		"a key the chart does not have": {"lookup(sierra, tally, push: 1, frame: ~target.golf, pull: 2)",
			`gives key "pull", and chart "sierra" has no such key`},
		"a key not at all":         {"lookup(sierra, tally, push: 1)", `gives no value for key "frame"` + of},
		"the first key not at all": {"lookup(sierra, tally, frame: ~target.golf)", `gives no value for key "push"` + of},
		"a word for a number key": {"lookup(sierra, tally, push: alfa, frame: ~target.golf)",
			`gives key "push"` + of + ` the word "alfa", and the key is a number`},
		"a category for a number key": {"lookup(sierra, tally, push: ~target.golf, frame: ~target.golf)",
			`gives key "push"` + of + ` ~target.golf, and the key is a number`},
		"an expression for a category key": {"lookup(sierra, tally, push: 1, frame: 2)",
			`gives key "frame"` + of + ` an expression, and the key is category "golf"`},
		"a word for a category key": {"lookup(sierra, tally, push: 1, frame: alfa)",
			`gives key "frame"` + of + ` the word "alfa", and the key is category "golf"`},
		"another category for a category key": {"lookup(sierra, tally, push: 1, frame: ~item.kilo)",
			`gives key "frame"` + of + ` ~item.kilo, and the key is category "golf"`},
		"an expression for a key of words": {"lookup(tango, tally, mood: 1)",
			`gives key "mood" of chart "tango" an expression, and the key is one of the words "sour" and "glad"`},
		"a category for a key of words": {"lookup(tango, tally, mood: ~target.golf)",
			`gives key "mood" of chart "tango" ~target.golf, and the key is one of the words "sour" and "glad"`},
		"a word the key does not list": {"lookup(tango, tally, mood: grim)",
			`gives key "mood" of chart "tango" the word "grim", and the key is one of the words "sour" and "glad"`},
		"a die in a key":                       {"lookup(sierra, tally, push: 1d6, frame: ~target.golf)", "holds dice, and only a roll step rolls"},
		"a bare category read":                 {"lookup(sierra, tally, push: 1, frame: ~golf)", "bare reference ~golf not allowed here: this is a two-actor position, write ~caster.golf or ~target.golf"},
		"a key reading no property":            {"lookup(sierra, tally, push: @caster.zulu, frame: ~target.golf)", `references undeclared property "zulu"`},
		"a key reading a number as a category": {"lookup(sierra, tally, push: 1, frame: ~target.brawn)", `reads number property "brawn" as a category`},
		"a lookup in a key, of no chart": {"lookup(sierra, tally, push: lookup(zulu, tally, push: 1), frame: ~target.golf)",
			`looks up chart "zulu", which the ruleset does not have`},
	} {
		t.Run(name, func(t *testing.T) {
			refuseStep(t, `{"let": "1 + `+c.read+`", "as": "n"}`, 0, "let", c.words)
		})
	}
	for name, c := range map[string]struct{ expression, words string }{
		"a chart the ruleset does not have": {"lookup(zulu, tally, push: 1)", `looks up chart "zulu", which the ruleset does not have`},
		"a key not at all":                  {"lookup(sierra, tally, push: 1)", `gives no value for key "frame"` + of},
		"a category a form lists": {"lookup(uniform, tally, kind: ~kilo)",
			`reads category property "kilo", which form "oscar" lists: no sheet holds it`},
		"a number read as a category":     {"lookup(sierra, tally, push: 1, frame: ~brawn)", `reads number property "brawn" as a category`},
		"a category no property declares": {"lookup(sierra, tally, push: 1, frame: ~zulu)", `references undeclared property "zulu"`},
		"a scoped category read": {"lookup(sierra, tally, push: 1, frame: ~target.golf)",
			`property "sierra_d": must not contain a scoped reference (@caster.x / @target.x): a part is a single-actor position, write a bare reference instead`},
		"the item's category": {"lookup(uniform, tally, kind: ~item.kilo)",
			`property "sierra_d": reads ~item.kilo, and a part is a single-actor position, which reads no item`},
		"a die in a key": {"lookup(sierra, tally, push: 1d6, frame: ~golf)",
			`property "sierra_d": must not contain dice (a part is evaluated without recording its rolls)`},
		"a bound name in a key": {"lookup(sierra, tally, push: $shove, frame: ~golf)",
			"reads $shove, and only a step of a procedure reads a bound name"},
	} {
		t.Run("in a part, "+name, func(t *testing.T) {
			refuseIn(t, partRuleset(t, c.expression), "ruleset.json", partField, c.words)
		})
	}
}

// VTT-1418, VTT-1411
func TestASingleActorPositionOutsideAPartReadsNoWord(t *testing.T) {
	const only = ", and only a step of a procedure and a derived property's part "
	for name, c := range map[string]struct{ expression, words string }{
		"a lookup": {"1 + lookup(sierra, tally, push: @brawn, frame: ~golf)",
			"holds lookup(sierra, tally, push: @brawn, frame: ~golf)" + only + "look a chart up"},
		"a lookup keyed by a word":      {"lookup(tango, tally, mood: sour)", "holds lookup(tango, tally, mood: sour)" + only + "look a chart up"},
		"a number read with a word":     {"1 + @romeo[lima]", "reads @romeo[lima]" + only + "read a number by a word"},
		"a number read with a category": {"@brawn + @romeo[~kilo]", "reads @romeo[~kilo]" + only + "read a number by a word"},
	} {
		for field, set := range map[string]func(p map[string]any){
			"properties[0].default_max_expr": func(p map[string]any) { p["default_max_expr"] = c.expression },
			"properties[0].thresholds[0].when": func(p map[string]any) {
				p["thresholds"].([]any)[0].(map[string]any)["when"] = c.expression
			},
		} {
			t.Run(name+", "+field, func(t *testing.T) {
				dir := lookupRuleset(t, "", papaValues, func(m map[string]any) { set(m["properties"].([]any)[0].(map[string]any)) })
				refuseIn(t, dir, "ruleset.json", field, c.words)
			})
		}
	}
	for field, set := range map[string]func(p map[string]any){
		"properties[0].default_max_expr": func(p map[string]any) { p["default_max_expr"] = "@brawn + @romeo" },
		"properties[0].thresholds[0].when": func(p map[string]any) {
			p["thresholds"].([]any)[0].(map[string]any)["when"] = "#pool_a + @romeo"
		},
	} {
		t.Run("a number per value read with no word, "+field, func(t *testing.T) {
			dir := lookupRuleset(t, "", papaValues, func(m map[string]any) { set(m["properties"].([]any)[0].(map[string]any)) })
			_, err := rules.Load(dir)
			want := fmt.Sprintf("rules: ruleset.json: field %q: %s", field,
				`reads @romeo with no word in brackets, and property "romeo" is written per value of category "kilo"`)
			if err == nil || err.Error() != want {
				t.Errorf("Load = %v\nwant %s", err, want)
			}
		})
	}
}

// readWithAWord is the half of TestAnEntryWritesANumberPerValueOfACategory
// that reads the number.
func readWithAWord(t *testing.T) {
	t.Run("the item's for the target's category, and a sheet's for the item's", func(t *testing.T) {
		cp := loadProbe(t, probe(`{"roll": "1d(@item.quebec[~target.golf]) + @item.quebec[alfa]", "as": "shove"}, `+
			`{"let": "@target.romeo[~item.kilo] + @caster.romeo[mike] + @item.heft", "as": "n"}`))
		var got []string
		for _, r := range cp.Reads() {
			got = append(got, rules.WordReads(r.Expr)...)
		}
		want := []string{"@item.quebec[~target.golf]", "@item.quebec[alfa]", "@target.romeo[~item.kilo]", "@caster.romeo[mike]"}
		if !slices.Equal(got, want) {
			t.Errorf("the steps read with a word %q, want %q", got, want)
		}
	})
	t.Run("in a part, bare", func(t *testing.T) {
		if _, err := rules.Load(partRuleset(t, "@romeo[mike] + @brawn")); err != nil {
			t.Fatalf("Load: %v", err)
		}
	})
	const quebec = `, and property "quebec" is written per value of category "golf"`
	for name, c := range map[string]struct{ read, words string }{
		"no word":                      {"@item.quebec", "reads @item.quebec with no word in brackets" + quebec},
		"no word, a sheet's":           {"@target.romeo", `reads @target.romeo with no word in brackets, and property "romeo" is written per value of category "kilo"`},
		"a word on a plain number":     {"@caster.brawn[alfa]", `reads @caster.brawn[alfa], and property "brawn" is not written per value of a category`},
		"a category on a plain number": {"@item.heft[~target.golf]", `reads @item.heft[~target.golf], and property "heft" is not written per value of a category`},
		"another category's read":      {"@item.quebec[~item.kilo]", `reads @item.quebec[~item.kilo] by category "kilo"` + quebec},
		"a word that is no value":      {"@item.quebec[lima]", `reads @item.quebec[lima], and "lima" is no value of category "golf"`},
		"a word that is the category":  {"@item.quebec[golf]", `reads @item.quebec[golf], and "golf" is no value of category "golf"`},
		"a number for the word":        {"@item.quebec[~caster.brawn]", `reads number property "brawn" as a category`},
		"a bare category for the word": {"@item.quebec[~golf]", "bare reference ~golf not allowed here: this is a two-actor position, write ~caster.golf or ~target.golf"},
		"a resource with a word":       {"#caster.pool_a[alfa]", "rules: expr: parse error at position 18: #caster.pool_a takes no word in brackets: only a number, read with '@', is written per value of a category"},
	} {
		t.Run(name, func(t *testing.T) { refuseStep(t, `{"let": "1 + `+c.read+`", "as": "n"}`, 0, "let", c.words) })
	}
	for name, c := range map[string]struct{ expression, words string }{
		"no word":                  {"@romeo + 1", `reads @romeo with no word in brackets, and property "romeo" is written per value of category "kilo"`},
		"a word on a plain number": {"@brawn[lima]", `reads @brawn[lima], and property "brawn" is not written per value of a category`},
		"a word that is no value":  {"@romeo[alfa]", `reads @romeo[alfa], and "alfa" is no value of category "kilo"`},
		"another category's read":  {"@romeo[~golf]", `reads @romeo[~golf] by category "golf", and property "romeo" is written per value of category "kilo"`},
		"a category a form lists":  {"@romeo[~kilo]", `reads category property "kilo", which form "oscar" lists: no sheet holds it`},
		"a number a form lists":    {"@quebec[alfa]", `reads number property "quebec", which form "oscar" lists: no sheet holds it`},
	} {
		t.Run("in a part, "+name, func(t *testing.T) {
			refuseIn(t, partRuleset(t, c.expression), "ruleset.json", partField, c.words)
		})
	}
	t.Run("the item's, which an entry of the form does not hold", func(t *testing.T) {
		dir := lookupRuleset(t, probe(`{"let": "@item.quebec[alfa]", "as": "n"}`), `{"heft": 2}`, nil)
		refuseIn(t, dir, probeFile, "procedure[0].steps[0].let",
			`reads @item.quebec, and entry "papa" of form "oscar" holds no value for it`)
	})
	for key, kind := range map[string]string{"quebec": "a number written per value of category \"golf\"", "kilo": "a category"} {
		t.Run("a reach that is "+key, func(t *testing.T) {
			ability := strings.Replace(probe(`{"let": "1", "as": "n"}`), `"range": 1`, `"range": "@item.`+key+`"`, 1)
			refuseIn(t, lookupRuleset(t, ability, papaValues, nil), probeFile, "targeting.range",
				fmt.Sprintf("binds @item.%s as the reach, and property %q is %s: a reach is one plain number", key, key, kind))
		})
	}
}

// VTT-1457
func TestARehearsalLooksUpEveryLabelOfAnInput(t *testing.T) {
	const ask = `{"input": "one", "ask": "caster", "question": "How?", "none": "sour", "as": "temper",
		"options": [{"label": "glad", "name": "Glad", "if": {"value": "1", "is": "equal", "against": "1"}}]}`
	load := func(divisor string) *rules.Ruleset {
		rs, err := rules.Load(lookupRuleset(t, probeOf("", `[`+ask+`,
			{"lookup": "tango", "keys": {"mood": "temper"}, "word": "how", "numbers": {"tally": "n"}},
			{"let": "1 / (`+divisor+`)", "as": "m"}]`), papaValues, nil))
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	for _, label := range []string{"glad", "sour"} {
		answer, err := load("1").Charts["tango"].Lookup([]rules.KeyValue{word(label)})
		if err != nil {
			t.Fatal(err)
		}
		err = rules.Rehearse(load(fmt.Sprintf("$n - %d", answer.Numbers[0])), armsState(), useAbility("a", "probe", "b"), &queueRoller{})
		if err == nil || !strings.Contains(err.Error(), "division by zero") {
			t.Errorf("a fault the answer to %q alone meets: Rehearse = %v", label, err)
		}
	}
	if err := rules.Rehearse(load("1"), armsState(), useAbility("a", "probe", "b"), &queueRoller{}); err != nil {
		t.Errorf("Rehearse of a use with no fault = %v", err)
	}
}

// VTT-1327
func TestTwoBranchesOverOneChartKeepTheirOwnLabels(t *testing.T) {
	join := func(name, other string) string {
		return fmt.Sprintf(`{"branch": "temper", "arms": {
			"solid": [{"lookup": "sierra", "keys": {"push": "$shove", "frame": "~target.golf"}, "word": %q, "numbers": {}}],
			"light": [{"compare": "shove", "is": "at_least", "against": "5", "then": "held", "else": %q, "as": %q}]}}`,
			name, other, name)
	}
	loadProbe(t, probe(strings.Join([]string{rollShove, temper("solid", "light"),
		join("one", "first"), join("two", "second"),
		`{"branch": "one", "arms": {"held": [], "down": [], "swayed": [], "first": []}}`,
		`{"branch": "two", "arms": {"held": [], "down": [], "swayed": [], "second": []}}`}, ", ")))
}
