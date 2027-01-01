package rules

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func compiledIn(dir string, rs *Ruleset) (map[string]*CompiledPower, map[string]*itemScope, map[string]string, error) {
	all, err := compileProcedures(dir, rs)
	if err != nil {
		return nil, nil, nil, err
	}
	return all.abilities, all.scopes, all.files, nil
}

// procedureRuleset is what the fixtures below are compiled against: numbers
// alfa and bravo, resources victor and whiskey, conditions hotel and india,
// and a form zulu, listing quebec and reach, that the place mike holds.
func procedureRuleset() *Ruleset {
	return &Ruleset{
		Properties: []Property{
			{Key: "alfa", Type: PropertyNumber}, {Key: "bravo", Type: PropertyNumber},
			{Key: "quebec", Type: PropertyNumber}, {Key: "reach", Type: PropertyNumber},
			{Key: "victor", Type: PropertyResource, Resource: &ResourceDef{}},
			{Key: "whiskey", Type: PropertyResource, Resource: &ResourceDef{}},
		},
		Conditions: map[string]*Condition{"hotel": {ID: "hotel"}, "india": {ID: "india"}},
		Forms:      []Form{{Key: "zulu", Properties: []string{"quebec", "reach"}}},
		Places:     []Place{{Key: "mike", Forms: []string{"zulu"}}},
	}
}

const (
	golfFile  = "abilities/golf.json"
	oscarFile = "procedures/oscar.json"
	papaFile  = "procedures/papa.json"
)

// golf is the ability golf holding procedure, a JSON list of steps.
func golf(procedure string) string {
	return `{"id": "golf", "name": "Golf", "usage": "at_will",
		"targeting": {"range": 1, "max_targets": 2}, "procedure": ` + procedure + `}`
}

// lap is steps, written with no brackets, inside an each over targets.
func lap(steps string) string {
	return `[{"each": "target", "steps": [` + steps + `]}]`
}

// called is a procedure file of id, its params and steps as written.
func called(id, params, steps, rest string) string {
	return fmt.Sprintf(`{"id": %q, "params": %s, "steps": [%s]%s}`, id, params, steps, rest)
}

const (
	letKilo   = `{"let": "1", "as": "kilo"}`
	rollKilo  = `{"roll": "1d20", "as": "kilo"}`
	labelLima = `{"compare": "kilo", "is": "at_least", "against": "10",
		"then": "yes", "else": "no", "as": "lima"}`
	noArms = `"arms": {"yes": [], "no": []}`
)

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func compiledFixture(t *testing.T, files map[string]string) map[string]*CompiledPower {
	t.Helper()
	compiled, _, _, err := compiledIn(writeFixture(t, files), procedureRuleset())
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

// refusal is a fixture that does not compile: the file and the field its
// refusal names, and its words.
type refusal struct {
	files       map[string]string
	file, field string
	words       string
}

// in is a refusal of golf holding procedure, naming golf's file.
func in(procedure, field, words string) refusal {
	return refusal{files: map[string]string{golfFile: golf(procedure)},
		file: golfFile, field: field, words: words}
}

func (r refusal) with(file, body string) refusal {
	r.files[file] = body
	return r
}

func (r refusal) naming(file string) refusal {
	r.file = file
	return r
}

func expectRefusals(t *testing.T, cases map[string]refusal) {
	t.Helper()
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := writeFixture(t, c.files)
			_, _, _, err := compiledIn(dir, procedureRuleset())
			if err == nil {
				t.Fatalf("the fixture compiled; want a refusal saying %q", c.words)
			}
			want := fmt.Sprintf("rules: %s: field %q: %s",
				filepath.Join(dir, c.file), c.field, c.words)
			if err.Error() != want {
				t.Errorf("refusal =\n  %s\nwant\n  %s", err, want)
			}
		})
	}
}

func expectCompiles(t *testing.T, cases map[string]map[string]string) {
	t.Helper()
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			compiledFixture(t, files)
		})
	}
}

func TestAnAbilityHoldingEachOfTheNineStepsCompilesIntoThem(t *testing.T) {
	compiled := compiledFixture(t, map[string]string{
		oscarFile: called("oscar", `{"stat": "number", "more": "expr", "pool": "resource",
			"mark": "condition"}`, `
			{"roll": "1d20 + @caster.{stat} + {more}", "as": "sierra"},
			{"effect": "resource_change", "resource": "{pool}", "by": "0 - 1", "on": "caster"},
			{"effect": "apply_condition", "condition": "{mark}", "on": "target"}`,
			`, "result": "sierra"`),
		golfFile: `{"id": "golf", "name": "Golf", "description": "Words.",
			"usage": {"limited": {"resource": "whiskey", "cost": 2}},
			"item": {"place": "mike", "form": "zulu"},
			"targeting": {"range": "@item.reach", "max_targets": 3},
			"procedure": [
			{"let": "@caster.alfa + @item.quebec", "as": "kilo"},
			{"each": "count", "times": "$kilo", "ceiling": 4, "steps": [
				{"effect": "remove_condition", "condition": "hotel", "on": "caster"}]},
			{"each": "target", "steps": [
				{"call": "oscar", "with": {"stat": "bravo", "more": "@target.alfa * 2",
					"pool": "victor", "mark": "india"}, "as": "lima"},
				{"compare": "lima", "is": "more_than", "against": "#target.victor",
					"then": "yes", "else": "no", "as": "tango"},
				{"bands": [{"up_to": 5, "label": "low"}, {"up_to": 9, "label": "mid"},
					{"label": "high"}], "of": "lima", "as": "uniform"},
				{"outcome": "tango", "from": "lima"},
				{"branch": "tango", "arms": {
					"yes": [{"branch": "uniform", "arms": {"mid": [], "high": [], "low": []}}],
					"no": []}}]}]}`,
	})
	got := compiled["golf"]
	if got.ID != "golf" || got.Name != "Golf" || got.Description != "Words." ||
		got.Usage.Limited == nil || got.Usage.Limited.Resource != "whiskey" ||
		got.Item == nil || got.Item.Place != "mike" {
		t.Errorf("the compiled ability's head = %+v", got)
	}
	if want := (Targeting{MaxTargets: 3, RangeFrom: "reach"}); got.Targeting.MaxTargets !=
		want.MaxTargets || got.Targeting.RangeFrom != want.RangeFrom || got.Targeting.Range != 0 {
		t.Errorf("targeting = %+v, want %+v", got.Targeting, want)
	}
	if len(got.Procedure) != 3 {
		t.Fatalf("the procedure holds %d steps, want 3", len(got.Procedure))
	}
	first := got.Procedure[0].(LetStep)
	if first.As != "kilo" || first.Let.String() != "@caster.alfa + @item.quebec" {
		t.Errorf("let = %+v", first)
	}
	count := got.Procedure[1].(EachStep)
	if count.Each != EachCount || count.Ceiling != 4 || count.Times.String() != "$kilo" {
		t.Errorf("each over a count = %+v", count)
	}
	removal := count.Steps[0].(EffectStep)
	if removal != (EffectStep{Effect: EffectRemoveCondition, Condition: "hotel", On: ScopeCaster}) {
		t.Errorf("remove_condition = %+v", removal)
	}
	laps := got.Procedure[2].(EachStep)
	if laps.Each != EachTarget || len(laps.Steps) != 5 {
		t.Fatalf("each over targets = %+v", laps)
	}
	call := laps.Steps[0].(CallStep)
	if call.Call != "oscar" || call.Result != "sierra" || call.As != "lima" || len(call.Steps) != 3 {
		t.Fatalf("call = %+v", call)
	}
	rolled := call.Steps[0].(RollStep)
	if want := "1d20 + @caster.bravo + (@target.alfa * 2)"; rolled.Roll.String() != want ||
		rolled.As != "sierra" {
		t.Errorf("the called roll = %q as %q, want %q", rolled.Roll, rolled.As, want)
	}
	spent := call.Steps[1].(EffectStep)
	if spent.Effect != EffectResourceChange || spent.Resource != "victor" ||
		spent.By.String() != "0 - 1" || spent.On != ScopeCaster {
		t.Errorf("resource_change = %+v", spent)
	}
	marked := call.Steps[2].(EffectStep)
	if marked != (EffectStep{Effect: EffectApplyCondition, Condition: "india", On: ScopeTarget}) {
		t.Errorf("apply_condition = %+v", marked)
	}
	compared := laps.Steps[1].(CompareStep)
	if compared.Compare != "lima" || compared.Is != MoreThan || compared.Then != "yes" ||
		compared.Else != "no" || compared.As != "tango" ||
		compared.Against.String() != "#target.victor" {
		t.Errorf("compare = %+v", compared)
	}
	banded := laps.Steps[2].(BandsStep)
	if len(banded.Bands) != 2 || banded.Bands[0] != (Band{UpTo: 5, Label: "low"}) ||
		banded.Bands[1] != (Band{UpTo: 9, Label: "mid"}) || banded.Last != "high" ||
		banded.Of != "lima" || banded.As != "uniform" {
		t.Errorf("bands = %+v", banded)
	}
	if stated := laps.Steps[3].(OutcomeStep); stated != (OutcomeStep{Outcome: "tango", From: "lima"}) {
		t.Errorf("outcome = %+v", stated)
	}
	branch := laps.Steps[4].(BranchStep)
	if branch.Branch != "tango" || len(branch.Arms) != 2 || branch.Arms[0].Label != "yes" ||
		branch.Arms[1].Label != "no" || len(branch.Arms[1].Steps) != 0 {
		t.Fatalf("branch = %+v", branch)
	}
	inner := branch.Arms[0].Steps[0].(BranchStep)
	labels := []string{}
	for _, arm := range inner.Arms {
		labels = append(labels, arm.Label)
	}
	if strings.Join(labels, " ") != "low mid high" {
		t.Errorf("the inner branch's arms are %q, want them in the order of the bands", labels)
	}
}

func TestACompiledProcedureRunsAsItIsWritten(t *testing.T) {
	compiled := compiledFixture(t, map[string]string{
		oscarFile: called("oscar", `{"stat": "number"}`, `
			{"roll": "1d20 + @caster.{stat}", "as": "sierra"},
			{"compare": "sierra", "is": "at_least", "against": "@target.bravo",
				"then": "over", "else": "under", "as": "tango"},
			{"outcome": "tango", "from": "sierra"}`, `, "result": "tango"`),
		golfFile: golf(lap(`
			{"call": "oscar", "with": {"stat": "alfa"}, "as": "first"},
			{"roll": "1d6", "as": "kilo"},
			{"branch": "first", "arms": {
				"over": [{"effect": "resource_change", "resource": "victor",
					"by": "0 - $kilo", "on": "target"}],
				"under": [{"effect": "resource_change", "resource": "victor",
					"by": "0 - half($kilo)", "on": "target"}]}}`)),
	})
	r := stepUse(t, []int{9, 4, 11, 5}, "delta", "echo")
	done := performed(t, r, compiled["golf"].Procedure...)
	expectLines(t, "rolls", brief(done.rolls), []string{
		"delta|1d20 + @caster.alfa|[9]|[20]|12", "delta|1d6|[4]|[6]|4",
		"echo|1d20 + @caster.alfa|[11]|[20]|14", "echo|1d6|[5]|[6]|5",
	})
	expectLines(t, "events", told(done.events), []string{
		"changed delta victor -4 4 ability:mike:over",
		"changed echo victor -2 4 ability:mike:under",
	})
	if len(done.outcomes) != 2 || len(done.compared) != 2 {
		t.Errorf("outcomes %v and compared %v, want two of each", done.outcomes, done.compared)
	}
}

// VTT-1317
func TestAnAbilityWithNoProcedureIsRefused(t *testing.T) {
	bare := `{"id": "golf", "name": "Golf", "usage": "at_will",
		"targeting": {"range": 1, "max_targets": 2}`
	expectRefusals(t, map[string]refusal{
		"none":         {map[string]string{golfFile: bare + `}`}, golfFile, "procedure", "must not be empty"},
		"an empty one": in(`[]`, "procedure", "must not be empty"),
	})
}

// VTT-1321
func TestAnAbilityWithNoTargetingIsRefused(t *testing.T) {
	bare := `{"id": "golf", "name": "Golf", "usage": "at_will", "procedure": [` + letKilo + `]}`
	expectRefusals(t, map[string]refusal{
		"none": {map[string]string{golfFile: bare}, golfFile, "targeting", "must be set"},
	})
}

func TestATargetingRangeWrittenNullIsRefused(t *testing.T) {
	c := targeted(`{"range": null, "max_targets": 1}`, "")
	c.field, c.words = "targeting.range", reachWords
	expectRefusals(t, map[string]refusal{"null": c})
}

func targeted(targeting, item string) refusal {
	body := `{"id": "golf", "name": "Golf", "usage": "at_will", ` + item +
		`"targeting": ` + targeting + `, "procedure": [` + letKilo + `]}`
	return refusal{files: map[string]string{golfFile: body}, file: golfFile}
}

func (r refusal) saying(field, words string) refusal {
	r.field, r.words = field, words
	return r
}

func TestATargetingIsHeldToAReachAndANumberOfTargets(t *testing.T) {
	const item = `"item": {"place": "mike", "form": "zulu"}, `
	const reach = `must be a whole number, or "@item.<key>" in an ability that names an item`
	expectRefusals(t, map[string]refusal{
		"no range": targeted(`{"max_targets": 1}`, "").saying("targeting.range", "must be set"),
		"a negative range": targeted(`{"range": -1, "max_targets": 1}`, "").
			saying("targeting.range", "must not be negative"),
		"a range in words": targeted(`{"range": "far", "max_targets": 1}`, "").
			saying("targeting.range", reach),
		"a fraction": targeted(`{"range": 1.5, "max_targets": 1}`, "").
			saying("targeting.range", reach),
		"the item's with a key that is no name": targeted(`{"range": "@item.re ach",
			"max_targets": 1}`, item).saying("targeting.range", reach),
		"the item's with no item": targeted(`{"range": "@item.reach", "max_targets": 1}`, "").
			saying("targeting.range", "binds @item.reach, and the ability names no item"),
		"a key the form does not list": targeted(`{"range": "@item.alfa", "max_targets": 1}`, item).
			saying("targeting.range", `binds @item.alfa, which form "zulu" does not list`),
		"no max_targets": targeted(`{"range": 1}`, "").
			saying("targeting.max_targets", "must be set"),
		"no target": targeted(`{"range": 1, "max_targets": 0}`, "").
			saying("targeting.max_targets", "must be at least 1"),
		"another field": targeted(`{"range": 1, "max_targets": 1, "area": 2}`, "").
			saying("targeting", `json: unknown field "area"`),
	})
	got := compiledFixture(t, targeted(`{"range": 0, "max_targets": 1}`, "").files)["golf"]
	if got.Targeting.Range != 0 || got.Targeting.MaxTargets != 1 || got.Targeting.RangeFrom != "" {
		t.Errorf("targeting = %+v, want a reach of 0 and one target", got.Targeting)
	}
}

// VTT-1319
func TestAnAbilityWithComposeIsRefused(t *testing.T) {
	dir := writeFixture(t, map[string]string{golfFile: `{"id": "golf", "name": "Golf",
		"usage": "at_will", "targeting": {"range": 1, "max_targets": 2},
		"procedure": [` + letKilo + `], "compose": []}`})
	_, _, _, err := compiledIn(dir, procedureRuleset())
	want := fmt.Sprintf(`rules: %s: json: unknown field "compose"`, filepath.Join(dir, golfFile))
	if err == nil || err.Error() != want {
		t.Errorf("refusal = %v, want %s", err, want)
	}
}

// VTT-1439
func TestAStepThatIsNotOneOfTheElevenIsRefused(t *testing.T) {
	const none = "holds no step: a step is one of roll, let, compare, bands, outcome, " +
		"effect, branch, each, call, lookup, input"
	cases := map[string]refusal{
		"no step word":  in(`[{"as": "kilo"}]`, "procedure[0]", none),
		"an empty step": in(`[`+letKilo+`, {}]`, "procedure[1]", none),
		"no object":     in(`["roll"]`, "procedure[0]", "must be an object holding one step"),
		"two step words": in(`[{"roll": "1d6", "let": "1", "as": "kilo"}]`, "procedure[0]",
			`holds two steps, "roll" and "let": a step is one`),
		"inside a lap": in(lap(letKilo+`, {"wait": 1}`), "procedure[0].steps[1]", none),
		"inside an arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima",
			"arms": {"yes": [{"wait": 1}], "no": []}}]`, "procedure[2].arms.yes[0]", none),
		"in a procedure": in(`[{"call": "oscar", "with": {}}]`, "steps[1]", none).
			with(oscarFile, called("oscar", `{}`, letKilo+`, {"wait": 1}`, "")).naming(oscarFile),
	}
	for _, word := range []string{"opposed", "emit", "delayed", "commit", "area"} {
		cases[word] = in(`[{"`+word+`": "x", "as": "kilo"}]`, "procedure[0]",
			`holds step "`+word+`", which this loader does not run`)
	}
	expectRefusals(t, cases)
}

// VTT-1364
func TestAStepIsHeldToTheFieldsOfItsWord(t *testing.T) {
	const set = "must be set"
	const text = "must be a non-empty string"
	expectRefusals(t, map[string]refusal{
		"a field of another step": in(`[{"roll": "1d6", "as": "kilo", "of": "lima"}]`,
			"procedure[0].of", `is not a field of step "roll"`),
		"a roll with no as":               in(`[{"roll": "1d6"}]`, "procedure[0].as", set),
		"a let with no as":                in(`[{"let": "1"}]`, "procedure[0].as", set),
		"an empty as":                     in(`[{"let": "1", "as": ""}]`, "procedure[0].as", text),
		"an expression that is no string": in(`[{"let": 1, "as": "kilo"}]`, "procedure[0].let", text),
		"a compare with no against": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"then": "yes", "else": "no", "as": "lima"}]`, "procedure[1].against", set),
		"a comparison it does not know": in(`[`+letKilo+`, {"compare": "kilo", "is": "near",
			"against": "1", "then": "yes", "else": "no", "as": "lima"}]`, "procedure[1].is",
			`unknown comparison "near": must be one of at_least, more_than, at_most, `+
				`less_than, equal`),
		"then and else alike": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"against": "1", "then": "yes", "else": "yes", "as": "lima"}]`, "procedure[1].else",
			`must differ from then: both are "yes"`),
		"an empty label": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"against": "1", "then": "", "else": "no", "as": "lima"}]`, "procedure[1].then", text),
		"a reserved label": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"against": "1", "then": "yes", "else": "usage", "as": "lima"}]`, "procedure[1].else",
			`"usage" is reserved (it is the reason of a use's cost) and cannot be a label`),
		"the other reserved label": in(`[`+letKilo+`, {"bands": [{"label": "effect"}],
			"of": "kilo", "as": "lima"}]`, "procedure[1].bands[0].label",
			`"effect" is reserved (it is the reason of an effect in no arm) and cannot be a label`),
		"a reserved then": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"against": "1", "then": "effect", "else": "no", "as": "lima"}]`, "procedure[1].then",
			`"effect" is reserved (it is the reason of an effect in no arm) and cannot be a label`),
		"a label too long": in(`[`+letKilo+`, {"bands": [{"label": "`+strings.Repeat("x", 129)+
			`"}], "of": "kilo", "as": "lima"}]`, "procedure[1].bands[0].label",
			"must be at most 128 bytes, got 129"),
		"an outcome with no from": in(lap(rollKilo+`, `+labelLima+`, {"outcome": "lima"}`),
			"procedure[0].steps[2].from", set),
		"an effect it does not know": in(`[{"effect": "mend", "on": "caster"}]`,
			"procedure[0].effect", `unknown effect "mend": must be one of resource_change, `+
				`apply_condition, remove_condition, change_item, move_item, remove_item, add_item`),
		"a resource_change with a condition": in(`[{"effect": "resource_change",
			"resource": "victor", "by": "1", "on": "caster", "condition": "hotel"}]`,
			"procedure[0].condition", `is not a field of effect "resource_change"`),
		"a resource_change with no by": in(`[{"effect": "resource_change",
			"resource": "victor", "on": "caster"}]`, "procedure[0].by", set),
		"an apply_condition with a by": in(`[{"effect": "apply_condition", "by": "1",
			"condition": "hotel", "on": "caster"}]`, "procedure[0].by",
			`is not a field of effect "apply_condition"`),
		"a remove_condition with no on": in(`[{"effect": "remove_condition",
			"condition": "hotel"}]`, "procedure[0].on", set),
		"an on it does not know": in(`[{"effect": "remove_condition", "condition": "hotel",
			"on": "item"}]`, "procedure[0].on", `must be "caster" or "target"`),
		"a branch with no arms": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima"}]`,
			"procedure[2].arms", set),
		"arms that are no object": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima",
			"arms": []}]`, "procedure[2].arms",
			"must be an object holding a list of steps for each label"),
		"an each it does not know": in(`[{"each": "pair", "steps": [`+letKilo+`]}]`,
			"procedure[0].each", `unknown each "pair": must be "target", "count" or "chosen"`),
		"an each over targets with times": in(`[{"each": "target", "times": "2",
			"steps": [`+letKilo+`]}]`, "procedure[0].times", `is not a field of each "target"`),
		"an each with no steps": in(`[{"each": "target"}]`, "procedure[0].steps", set),
		"an each with empty steps": in(`[{"each": "target", "steps": []}]`,
			"procedure[0].steps", "must not be empty"),
		"steps that are no list": in(`[{"each": "target", "steps": {}}]`,
			"procedure[0].steps", "must be a list of steps"),
		"a count with no times": in(`[{"each": "count", "ceiling": 2, "steps": [`+letKilo+`]}]`,
			"procedure[0].times", set),
		"a call with no with": in(`[{"call": "oscar"}]`, "procedure[0].with", set).
			with(oscarFile, called("oscar", `{}`, letKilo, "")),
		"a with that is no object": in(`[{"call": "oscar", "with": ["alfa"]}]`,
			"procedure[0].with", "must be an object holding a string for each parameter").
			with(oscarFile, called("oscar", `{}`, letKilo, "")),
	})
}

// VTT-1361
func TestBandsAreAscendingAndTheLastIsUnbounded(t *testing.T) {
	bands := func(list string) string {
		return `[` + letKilo + `, {"bands": ` + list + `, "of": "kilo", "as": "lima"}]`
	}
	const whole = "must be a whole number written in the file"
	expectRefusals(t, map[string]refusal{
		"no band": in(bands(`[]`), "procedure[1].bands", "must not be empty"),
		"no list": in(bands(`"low"`), "procedure[1].bands", "must be a list of bands"),
		"a bounded last band": in(bands(`[{"up_to": 5, "label": "low"}]`),
			"procedure[1].bands[0].up_to",
			"must not be set: the last band holds every number above the others"),
		"an unbounded band before the last": in(bands(`[{"label": "low"}, {"label": "high"}]`),
			"procedure[1].bands[0].up_to", "must be set: only the last band has none"),
		"a band not above the one before": in(bands(`[{"up_to": 5, "label": "low"},
			{"up_to": 5, "label": "mid"}, {"label": "high"}]`),
			"procedure[1].bands[1].up_to", "must be above the up_to before it"),
		"an up_to in words": in(bands(`[{"up_to": "5", "label": "low"}, {"label": "high"}]`),
			"procedure[1].bands[0].up_to", whole),
		"a band with no label": in(bands(`[{"up_to": 5}, {"label": "high"}]`),
			"procedure[1].bands[0].label", "must be a non-empty string"),
		"a band with another field": in(bands(`[{"label": "high", "from": 2}]`),
			"procedure[1].bands[0].from", "is not a field of a band"),
	})
	expectCompiles(t, map[string]map[string]string{
		"a negative band and one label twice": {golfFile: golf(bands(
			`[{"up_to": -1, "label": "low"}, {"up_to": 0, "label": "mid"}, {"label": "low"}]`))},
		"a label at the bound": {golfFile: golf(bands(
			`[{"label": "` + strings.Repeat("x", 128) + `"}]`))},
	})
}

// VTT-1322
func TestADieOutsideARollStepIsRefused(t *testing.T) {
	const dice = "holds dice, and only a roll step rolls"
	expectRefusals(t, map[string]refusal{
		"a let": in(`[{"let": "1d6 + 2", "as": "kilo"}]`, "procedure[0].let", dice),
		"an against": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal", "against": "2d4",
			"then": "yes", "else": "no", "as": "lima"}]`, "procedure[1].against", dice),
		"a by": in(`[{"effect": "resource_change", "resource": "victor",
			"by": "0 - 1d8", "on": "caster"}]`, "procedure[0].by", dice),
		"a times": in(`[{"each": "count", "times": "1d2", "ceiling": 2,
			"steps": [`+letKilo+`]}]`, "procedure[0].times", dice),
		"an expr handed to a let": in(`[{"call": "oscar", "with": {"more": "(1)d(@caster.alfa)"}}]`,
			"procedure[0].call(oscar).steps[0].let", dice).
			with(oscarFile, called("oscar", `{"more": "expr"}`, `{"let": "{more}", "as": "kilo"}`, "")),
	})
}

// VTT-1323
func TestARollStepHoldingNoDieIsRefused(t *testing.T) {
	const none = "holds no die: write let"
	expectRefusals(t, map[string]refusal{
		"a number": in(`[{"roll": "@caster.alfa + 2", "as": "kilo"}]`, "procedure[0].roll", none),
		"an expr handed to a roll": in(`[{"call": "oscar", "with": {"more": "3"}}]`,
			"procedure[0].call(oscar).steps[0].roll", none).
			with(oscarFile, called("oscar", `{"more": "expr"}`, `{"roll": "{more}", "as": "kilo"}`, "")),
	})
}

const branchLima = `{"branch": "lima", "arms": {"yes": [{"let": "2", "as": "tango"}], "no": []}}`

// VTT-1324
func TestANameBoundTwiceOnOnePathIsRefused(t *testing.T) {
	bound := func(name string) string {
		return fmt.Sprintf("binds %q, which an earlier step on this path bound", name)
	}
	oscar := called("oscar", `{}`, rollKilo, `, "result": "kilo"`)
	expectRefusals(t, map[string]refusal{
		"two steps": in(`[`+letKilo+`, `+rollKilo+`]`, "procedure[1].as", bound("kilo")),
		"a label over a number": in(`[`+letKilo+`, {"compare": "kilo", "is": "equal",
			"against": "1", "then": "yes", "else": "no", "as": "kilo"}]`,
			"procedure[1].as", bound("kilo")),
		"bands over a label": in(`[`+letKilo+`, `+labelLima+`, {"bands": [{"label": "high"}],
			"of": "kilo", "as": "lima"}]`, "procedure[2].as", bound("lima")),
		"inside an arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima",
			"arms": {"yes": [`+letKilo+`], "no": []}}]`, "procedure[2].arms.yes[0].as", bound("kilo")),
		"after an arm that bound it": in(`[`+letKilo+`, `+labelLima+`, `+branchLima+`,
			{"let": "3", "as": "tango"}]`, "procedure[3].as", bound("tango")),
		"after a lap that bound it": in(`[{"each": "target", "steps": [`+letKilo+`]}, `+
			letKilo+`]`, "procedure[1].as", bound("kilo")),
		"inside a lap": in(`[`+letKilo+`, {"each": "count", "times": "2", "ceiling": 2,
			"steps": [`+letKilo+`]}]`, "procedure[1].steps[0].as", bound("kilo")),
		"two calls under one name": in(`[{"call": "oscar", "with": {}, "as": "first"},
			{"call": "oscar", "with": {}, "as": "first"}]`, "procedure[1].as", bound("first")).
			with(oscarFile, oscar),
		"inside a called procedure": in(`[{"call": "oscar", "with": {}}]`,
			"procedure[0].call(oscar).steps[1].as", bound("kilo")).
			with(oscarFile, called("oscar", `{}`, letKilo+`, `+rollKilo, "")),
	})
	expectCompiles(t, map[string]map[string]string{
		"two arms binding one name": {golfFile: golf(`[` + letKilo + `, ` + labelLima + `,
			{"branch": "lima", "arms": {"yes": [{"let": "2", "as": "tango"}],
			"no": [{"let": "3", "as": "tango"}]}}, {"let": "$tango", "as": "uniform"}]`)},
		"one procedure called twice under two names": {oscarFile: oscar, golfFile: golf(`[
			{"call": "oscar", "with": {}, "as": "first"},
			{"call": "oscar", "with": {}, "as": "second"},
			{"let": "$first + $second", "as": "tango"}]`)},
	})
}

// VTT-1325
func TestANameReadWhereNotEveryPathBoundItIsRefused(t *testing.T) {
	const lapTango = `{"each": "count", "times": "1", "ceiling": 1,
		"steps": [{"let": "2", "as": "tango"}]}`
	never := func(name string) string {
		return fmt.Sprintf("reads %q, which no earlier step on this path bound", name)
	}
	some := func(name string) string {
		return fmt.Sprintf("reads %q, which not every path to this step bound", name)
	}
	expectRefusals(t, map[string]refusal{
		"in an expression": in(`[{"let": "$kilo + 1", "as": "lima"}]`, "procedure[0].let", never("kilo")),
		"its own name":     in(`[{"roll": "1d6 + $kilo", "as": "kilo"}]`, "procedure[0].roll", never("kilo")),
		"a compare": in(`[{"compare": "kilo", "is": "equal", "against": "1",
			"then": "yes", "else": "no", "as": "lima"}]`, "procedure[0].compare", never("kilo")),
		"bands": in(`[{"bands": [{"label": "high"}], "of": "kilo", "as": "lima"}]`,
			"procedure[0].of", never("kilo")),
		"a branch": in(`[{"branch": "lima", `+noArms+`}]`, "procedure[0].branch", never("lima")),
		"an outcome": in(lap(rollKilo+`, {"outcome": "lima", "from": "kilo"}`),
			"procedure[0].steps[1].outcome", never("lima")),
		"a from": in(lap(letKilo+`, `+labelLima+`, {"outcome": "lima", "from": "tango"}`),
			"procedure[0].steps[2].from", never("tango")),
		"a step before the one that binds": in(`[{"let": "$kilo", "as": "lima"}, `+letKilo+`]`,
			"procedure[0].let", never("kilo")),
		"bound in one arm": in(`[`+letKilo+`, `+labelLima+`, `+branchLima+`,
			{"let": "$tango", "as": "uniform"}]`, "procedure[3].let", some("tango")),
		"bound in the other arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima", "arms": {
			"yes": [{"let": "2", "as": "tango"}], "no": [{"let": "$tango", "as": "uniform"}]}}]`,
			"procedure[2].arms.no[0].let", never("tango")),
		"bound in a lap": in(`[{"each": "target", "steps": [`+rollKilo+`]},
			{"let": "$kilo", "as": "lima"}]`, "procedure[1].let", some("kilo")),
		"bound in a lap over a count": in(`[{"each": "count", "times": "1", "ceiling": 1,
			"steps": [`+letKilo+`]}, {"let": "$kilo", "as": "lima"}]`, "procedure[1].let", some("kilo")),
		"bound in an arm of an arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima", "arms": {
			"yes": [`+branchLima+`], "no": [`+branchLima+`]}}, {"let": "$tango", "as": "uniform"}]`,
			"procedure[3].let", some("tango")),
		"bound in a lap of one arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima", "arms": {
			"yes": [{"let": "3", "as": "tango"}], "no": [`+lapTango+`]}}, {"let": "$tango", "as": "uniform"}]`,
			"procedure[3].let", some("tango")),
		"a number where a label is read": in(`[`+letKilo+`, {"branch": "kilo", "arms": {}}]`,
			"procedure[1].branch", `reads "kilo" as a label, and it holds a number`),
		"a label where a number is read": in(`[`+letKilo+`, `+labelLima+`,
			{"let": "$lima", "as": "tango"}]`, "procedure[2].let",
			`reads "lima" as a number, and it holds a label`),
		"a label in bands": in(`[`+letKilo+`, `+labelLima+`, {"bands": [{"label": "high"}],
			"of": "lima", "as": "tango"}]`, "procedure[2].of",
			`reads "lima" as a number, and it holds a label`),
		"a name that is none": in(`[{"let": "1", "as": "9lives"}]`, "procedure[0].as",
			`"9lives" is not a name: a name matches ^[A-Za-z_][A-Za-z0-9_]*$`),
	})
	expectCompiles(t, map[string]map[string]string{
		"bound in every arm, one of them nested": {golfFile: golf(`[` + letKilo + `, ` +
			labelLima + `, {"branch": "lima", "arms": {"yes": [{"branch": "lima", "arms": {
			"yes": [{"let": "2", "as": "tango"}], "no": [{"let": "3", "as": "tango"}]}}],
			"no": [{"let": "4", "as": "tango"}]}}, {"let": "$tango", "as": "uniform"}]`)},
	})
}

// VTT-1326
func TestABranchOnANameThatHoldsNoLabelIsRefused(t *testing.T) {
	expectRefusals(t, map[string]refusal{
		"a number": in(`[`+letKilo+`, {"branch": "kilo", `+noArms+`}]`, "procedure[1].branch",
			`reads "kilo" as a label, and it holds a number`),
		"a rolled number": in(`[`+rollKilo+`, {"branch": "kilo", `+noArms+`}]`,
			"procedure[1].branch", `reads "kilo" as a label, and it holds a number`),
	})
}

// VTT-1327
func TestABranchWhoseArmsAreNotExactlyItsNamesLabelsIsRefused(t *testing.T) {
	head := `[` + letKilo + `, ` + labelLima + `, `
	bands := `{"bands": [{"up_to": 1, "label": "low"}, {"label": "high"}], "of": "kilo", "as": "tango"}`
	expectRefusals(t, map[string]refusal{
		"an arm for a label it cannot hold": in(head+`{"branch": "lima",
			"arms": {"yes": [], "no": [], "maybe": []}}]`, "procedure[2].arms.maybe",
			`is an arm for "maybe", which "lima" cannot hold: it holds "yes", "no"`),
		"a label with no arm": in(head+`{"branch": "lima", "arms": {"yes": []}}]`,
			"procedure[2].arms", `holds no arm for "no", which "lima" can hold`),
		"no arm at all": in(head+`{"branch": "lima", "arms": {}}]`,
			"procedure[2].arms", `holds no arm for "yes", which "lima" can hold`),
		"the labels of bands": in(head+bands+`, {"branch": "tango", "arms": {"low": []}}]`,
			"procedure[3].arms", `holds no arm for "high", which "tango" can hold`),
		"the labels two arms gave a name": in(head+`{"branch": "lima", "arms": {
			"yes": [`+bands+`],
			"no": [{"compare": "kilo", "is": "equal", "against": "1", "then": "low",
				"else": "odd", "as": "tango"}]}},
			{"branch": "tango", "arms": {"low": [], "high": []}}]`,
			"procedure[3].arms", `holds no arm for "odd", which "tango" can hold`),
		"a reserved arm": in(head+`{"branch": "lima", "arms": {"yes": [], "no": [], "usage": []}}]`,
			"procedure[2].arms.usage",
			`"usage" is reserved (it is the reason of a use's cost) and cannot be a label`),
	})
	expectCompiles(t, map[string]map[string]string{
		"the union of two arms' labels": {golfFile: golf(head + `{"branch": "lima", "arms": {
			"yes": [` + bands + `],
			"no": [{"compare": "kilo", "is": "equal", "against": "1", "then": "low",
				"else": "odd", "as": "tango"}]}},
			{"branch": "tango", "arms": {"low": [], "high": [], "odd": []}}]`)},
	})
}

// VTT-1397
func TestAnOutcomeFromANumberThatWasNotRolledIsRefused(t *testing.T) {
	const unrolled = `reads "kilo", which neither a roll step nor a let holding a reading bound`
	oscar := func(step string) string {
		return called("oscar", `{}`, step, `, "result": "kilo"`)
	}
	handed := lap(`{"call": "oscar", "with": {}, "as": "kilo"}, ` + labelLima +
		`, {"outcome": "lima", "from": "kilo"}`)
	expectRefusals(t, map[string]refusal{
		"a let": in(lap(letKilo+`, `+labelLima+`, {"outcome": "lima", "from": "kilo"}`),
			"procedure[0].steps[2].from", unrolled),
		"a label": in(lap(rollKilo+`, `+labelLima+`, {"outcome": "lima", "from": "lima"}`),
			"procedure[0].steps[2].from", `reads "lima" as a number, and it holds a label`),
		"a call's result that was not rolled": in(handed, "procedure[0].steps[2].from", unrolled).
			with(oscarFile, oscar(letKilo)),
		"rolled in one arm and not in the other": in(lap(letKilo+`, `+labelLima+`,
			{"branch": "lima", "arms": {"yes": [{"roll": "1d6", "as": "tango"}],
			"no": [{"let": "1", "as": "tango"}]}}, {"outcome": "lima", "from": "tango"}`),
			"procedure[0].steps[3].from", `reads "tango", which the arms before this step bound as different kinds`),
	})
	expectCompiles(t, map[string]map[string]string{
		"a roll": {golfFile: golf(lap(rollKilo + `, ` + labelLima +
			`, {"outcome": "lima", "from": "kilo"}`))},
		"a call's result that was rolled": {golfFile: golf(handed), oscarFile: oscar(rollKilo)},
		"a rolled number read in an expression": {golfFile: golf(`[` + rollKilo +
			`, {"let": "$kilo * 2", "as": "lima"}]`)},
	})
}

// VTT-1485
func TestTheTargetOutsideAnEachOverTargetsIsRefused(t *testing.T) {
	reads := func(ref string) string {
		return "reads " + ref + " outside an each over targets"
	}
	oscar := called("oscar", `{}`, `{"let": "@target.alfa", "as": "kilo"}`, "")
	expectRefusals(t, map[string]refusal{
		"a number of the target": in(`[{"let": "@target.alfa", "as": "kilo"}]`,
			"procedure[0].let", reads("@target.alfa")),
		"a resource of the target": in(`[{"roll": "1d6 + #target.victor", "as": "kilo"}]`,
			"procedure[0].roll", reads("#target.victor")),
		"a maximum of the target": in(`[{"each": "count", "times": "^target.victor",
			"ceiling": 2, "steps": [`+letKilo+`]}]`, "procedure[0].times", reads("^target.victor")),
		"after the each": in(`[{"each": "target", "steps": [`+letKilo+`]},
			{"let": "@target.alfa", "as": "lima"}]`, "procedure[1].let", reads("@target.alfa")),
		"an effect on the target": in(`[{"effect": "apply_condition", "condition": "hotel",
			"on": "target"}]`, "procedure[0].on", "names the target outside an each over targets"),
		"a change on the target": in(`[{"effect": "resource_change", "resource": "victor",
			"by": "1", "on": "target"}]`, "procedure[0].on",
			"names the target outside an each over targets"),
		"an outcome": in(`[`+rollKilo+`, `+labelLima+`, {"outcome": "lima", "from": "kilo"}]`,
			"procedure[2].outcome", "stands outside an each over targets"),
		"a called procedure's read": in(`[{"call": "oscar", "with": {}}]`,
			"procedure[0].call(oscar).steps[0].let", reads("@target.alfa")).with(oscarFile, oscar),
		"an each over targets in another": in(lap(`{"each": "target", "steps": [`+letKilo+`]}`),
			"procedure[0].steps[0].each",
			"stands inside an each over targets, and an each over targets stands in no other"),
		"a called procedure's each over targets": in(lap(`{"call": "oscar", "with": {}}`),
			"procedure[0].steps[0].call(oscar).steps[0].each",
			"stands inside an each over targets, and an each over targets stands in no other").
			with(oscarFile, called("oscar", `{}`, `{"each": "target", "steps": [`+letKilo+`]}`, "")),
	})
	expectCompiles(t, map[string]map[string]string{
		"the same procedure called inside one": {oscarFile: oscar,
			golfFile: golf(lap(`{"call": "oscar", "with": {}}`))},
		"inside a count inside the each": {golfFile: golf(lap(`{"each": "count", "times": "1",
			"ceiling": 1, "steps": [{"effect": "remove_condition", "condition": "hotel",
			"on": "target"}]}`))},
	})
}

// VTT-1330
func TestAnEachOverACountWithoutALiteralCeilingOfAtLeastOneIsRefused(t *testing.T) {
	count := func(ceiling string) string {
		return `[{"each": "count", "times": "2", ` + ceiling + `"steps": [` + letKilo + `]}]`
	}
	const whole = "must be a whole number written in the file"
	expectRefusals(t, map[string]refusal{
		"none":          in(count(``), "procedure[0].ceiling", whole),
		"a string":      in(count(`"ceiling": "3", `), "procedure[0].ceiling", whole),
		"an expression": in(count(`"ceiling": "@caster.alfa", `), "procedure[0].ceiling", whole),
		"a fraction":    in(count(`"ceiling": 2.5, `), "procedure[0].ceiling", whole),
		"null":          in(count(`"ceiling": null, `), "procedure[0].ceiling", whole),
		"zero":          in(count(`"ceiling": 0, `), "procedure[0].ceiling", "must be at least 1"),
		"below zero":    in(count(`"ceiling": -2, `), "procedure[0].ceiling", "must be at least 1"),
	})
	got := compiledFixture(t, map[string]string{golfFile: golf(count(`"ceiling": 1, `))})
	if each := got["golf"].Procedure[0].(EachStep); each.Ceiling != 1 {
		t.Errorf("ceiling = %d, want 1", each.Ceiling)
	}
}

// VTT-1331
func TestACallToAProcedureTheRulesetDoesNotDeclareIsRefused(t *testing.T) {
	const undeclared = `calls procedure "papa", which the ruleset does not declare`
	expectRefusals(t, map[string]refusal{
		"an ability's": in(`[{"call": "papa", "with": {}}]`, "procedure[0].call", undeclared),
		"an ability's, in an arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima", "arms": {
			"yes": [], "no": [{"call": "papa", "with": {}}]}}]`,
			"procedure[2].arms.no[0].call", undeclared),
		"a procedure's, which nothing calls": in(`[`+letKilo+`]`, "steps[0].steps[0].call", undeclared).
			with(oscarFile, called("oscar", `{}`,
				`{"each": "target", "steps": [{"call": "papa", "with": {}}]}`, "")).
			naming(oscarFile),
	})
}

// VTT-1332
func TestACallThatReachesItselfIsRefused(t *testing.T) {
	cycle := func(ids string) string {
		return "is in a cycle of procedures calling each other: " + ids
	}
	calls := func(id string) string {
		return `{"call": "` + id + `", "with": {}}`
	}
	expectRefusals(t, map[string]refusal{
		"itself": in(`[`+letKilo+`]`, "steps", cycle(`["oscar"]`)).
			with(oscarFile, called("oscar", `{}`, calls("oscar"), "")).naming(oscarFile),
		"through another, inside an arm": in(`[`+calls("papa")+`]`, "steps", cycle(`["oscar" "papa"]`)).
			with(papaFile, called("papa", `{}`, letKilo+`, `+labelLima+`, {"branch": "lima",
				"arms": {"yes": [`+calls("oscar")+`], "no": []}}`, "")).
			with(oscarFile, called("oscar", `{}`, calls("papa"), "")).naming(oscarFile),
		"past one that leads there, and with one it leads to": in(`[`+letKilo+`]`, "steps", cycle(`["papa" "quebec"]`)).
			with(oscarFile, called("oscar", `{}`, calls("papa"), "")).
			with(papaFile, called("papa", `{}`, calls("quebec"), "")).
			with("procedures/quebec.json", called("quebec", `{}`,
				calls("romeo")+`, `+calls("papa"), "")).
			with("procedures/romeo.json", called("romeo", `{}`, letKilo, "")).
			naming(papaFile),
	})
}

// VTT-1333
func TestACallMustBindExactlyTheParametersItsProcedureDeclares(t *testing.T) {
	oscar := called("oscar", `{"stat": "number", "more": "expr"}`,
		`{"let": "@caster.{stat} + {more}", "as": "kilo"}`, "")
	call := func(with string) string {
		return `[{"call": "oscar", "with": {` + with + `}}]`
	}
	expectRefusals(t, map[string]refusal{
		"one left unbound": in(call(`"stat": "alfa"`), "procedure[0].with.more",
			`must be set: procedure "oscar" declares parameter "more"`).with(oscarFile, oscar),
		"none bound": in(call(``), "procedure[0].with.more",
			`must be set: procedure "oscar" declares parameter "more"`).with(oscarFile, oscar),
		"one it does not declare": in(call(`"stat": "alfa", "more": "1", "less": "2"`),
			"procedure[0].with.less", `procedure "oscar" declares no parameter "less"`).
			with(oscarFile, oscar),
		"one undeclared and one unbound": in(call(`"stat": "alfa", "less": "2"`),
			"procedure[0].with.less", `procedure "oscar" declares no parameter "less"`).
			with(oscarFile, oscar),
	})
	expectCompiles(t, map[string]map[string]string{
		"exactly those": {oscarFile: oscar, golfFile: golf(call(`"more": "1", "stat": "alfa"`))},
	})
}

// VTT-1373
func TestAParameterIsHeldToItsKind(t *testing.T) {
	oscar := called("oscar", `{"more": "expr", "stat": "number", "pool": "resource",
		"mark": "condition"}`, `{"let": "@caster.{stat} + {more}", "as": "kilo"},
		{"effect": "resource_change", "resource": "{pool}", "by": "1", "on": "caster"},
		{"effect": "apply_condition", "condition": "{mark}", "on": "caster"}`, "")
	call := func(more, stat, pool, mark string) refusal {
		return in(fmt.Sprintf(`[{"call": "oscar", "with": {"more": %q, "stat": %q,
			"pool": %q, "mark": %q}}]`, more, stat, pool, mark), "", "").with(oscarFile, oscar)
	}
	const ident = " must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$"
	expectRefusals(t, map[string]refusal{
		"an expr that does not parse": call("1 +", "alfa", "victor", "hotel").saying(
			"procedure[0].with.more", "invalid expression: rules: expr: parse error at "+
				"position 3: expected expression, found end of input"),
		"an empty expr": call("", "alfa", "victor", "hotel").saying(
			"procedure[0].with.more", "must be a non-empty string"),
		"an expr holding a sum": call("sum(mike, quebec)", "alfa", "victor", "hotel").saying(
			"procedure[0].with.more",
			"holds sum(mike, quebec), and only a derived property's part holds a sum"),
		"a number that is a resource": call("1", "victor", "victor", "hotel").saying(
			"procedure[0].with.stat", `reads resource property "victor" as a number`),
		"a number that is no property": call("1", "xray", "victor", "hotel").saying(
			"procedure[0].with.stat", `references undeclared property "xray"`),
		"a number that is no name": call("1", "alfa + 1", "victor", "hotel").saying(
			"procedure[0].with.stat", `"alfa + 1"`+ident),
		"a resource that is a number": call("1", "alfa", "alfa", "hotel").saying(
			"procedure[0].with.pool", `reads number property "alfa" as a resource`),
		"a condition the ruleset does not declare": call("1", "alfa", "victor", "juliett").saying(
			"procedure[0].with.mark", `references undeclared condition "juliett"`),
		"a condition that is no name": call("1", "alfa", "victor", "ho tel").saying(
			"procedure[0].with.mark", `"ho tel"`+ident),
	})
	expectCompiles(t, map[string]map[string]string{
		"each of its kind": call("@caster.bravo * 2", "alfa", "victor", "hotel").files,
	})
}

// VTT-1334
func TestACallHoldsAsExactlyWhenItsProcedureStatesAResult(t *testing.T) {
	expectRefusals(t, map[string]refusal{
		"as with no result": in(`[{"call": "oscar", "with": {}, "as": "lima"}]`,
			"procedure[0].as", `binds "lima", and procedure "oscar" hands back no result`).
			with(oscarFile, called("oscar", `{}`, letKilo, "")),
		"a result with no as": in(`[{"call": "oscar", "with": {}}]`,
			"procedure[0].as", `must bind the result of procedure "oscar"`).
			with(oscarFile, called("oscar", `{}`, letKilo, `, "result": "kilo"`)),
	})
}

// VTT-1369
func TestAResultIsBoundOnEveryPathOfItsProcedure(t *testing.T) {
	unbound := func(name string) string {
		return fmt.Sprintf(`result %q is not bound on every path of procedure "oscar"`, name)
	}
	call := `[{"call": "oscar", "with": {}, "as": "first"}]`
	expectRefusals(t, map[string]refusal{
		"bound by no step": in(call, "procedure[0].call(oscar).result", unbound("tango")).
			with(oscarFile, called("oscar", `{}`, letKilo, `, "result": "tango"`)),
		"bound in one arm": in(call, "procedure[0].call(oscar).result", unbound("tango")).
			with(oscarFile, called("oscar", `{}`, letKilo+`, `+labelLima+`, `+branchLima,
				`, "result": "tango"`)),
		"bound in a lap": in(lap(`{"each": "count", "times": "1", "ceiling": 1, "steps": `+call+`}`),
			"procedure[0].steps[0].steps[0].call(oscar).result", unbound("kilo")).
			with(oscarFile, called("oscar", `{}`,
				`{"each": "count", "times": "1", "ceiling": 1, "steps": [`+letKilo+`]}`,
				`, "result": "kilo"`)),
	})
}

// VTT-1356
func TestACompareWhoseAgainstReadsABoundNameIsRefused(t *testing.T) {
	const tango = `{"let": "3", "as": "tango"}`
	against := func(expr string) string {
		return `{"compare": "kilo", "is": "at_least", "against": "` + expr + `",
			"then": "yes", "else": "no", "as": "lima"}`
	}
	sheetOnly := func(name string) string {
		return fmt.Sprintf("reads $%s, and against reads a sheet's numbers and literals only", name)
	}
	expectRefusals(t, map[string]refusal{
		"a computed number": in(`[`+rollKilo+`, `+tango+`, `+against("$tango")+`]`,
			"procedure[2].against", sheetOnly("tango")),
		"a rolled number": in(`[`+rollKilo+`, {"roll": "1d4", "as": "tango"}, `+against("@caster.alfa + $tango")+`]`,
			"procedure[2].against", sheetOnly("tango")),
		"the number it compares": in(`[`+rollKilo+`, `+against("$kilo")+`]`,
			"procedure[1].against", sheetOnly("kilo")),
		"in a procedure's own step": in(`[{"call": "oscar", "with": {}}]`,
			"procedure[0].call(oscar).steps[2].against", sheetOnly("tango")).
			with(oscarFile, called("oscar", `{}`, rollKilo+`, `+tango+`, `+against("$tango"), "")),
	})
	expectCompiles(t, map[string]map[string]string{
		"a let reads the name and against the sheet": {golfFile: golf(`[` + rollKilo + `,
			{"let": "$kilo + 1", "as": "tango"}, ` + against("@caster.alfa + 1") + `]`)},
	})
}

// VTT-1370
func TestAProcedureNoAbilityCallsIsHeldToItsShapeAndItsCallsAlone(t *testing.T) {
	alone := func(steps string) map[string]string {
		return map[string]string{golfFile: golf(`[` + letKilo + `]`),
			oscarFile: called("oscar", `{}`, steps, "")}
	}
	expectCompiles(t, map[string]map[string]string{
		"a die in a let":                  alone(`{"let": "1d6", "as": "kilo"}`),
		"an expression that never parses": alone(`{"let": "1 +", "as": "kilo"}`),
		"a name no step bound":            alone(`{"let": "$tango", "as": "kilo"}`),
		"a property never declared":       alone(`{"let": "@caster.xray", "as": "kilo"}`),
	})
	uncalled := func(steps, field, words string) refusal {
		return refusal{files: alone(steps), file: oscarFile, field: field, words: words}
	}
	expectRefusals(t, map[string]refusal{
		"a step of no word": uncalled(`{"as": "kilo"}`, "steps[0]",
			"holds no step: a step is one of "+strings.Join(stepWords, ", ")),
		"a field of no step": uncalled(`{"let": "1", "as": "kilo", "note": "x"}`,
			"steps[0].note", `is not a field of step "let"`),
		"a placeholder it does not declare": uncalled(`{"let": "{more}", "as": "kilo"}`,
			"steps[0].let", "placeholder {more} does not name a declared param"),
		"a call of a procedure never declared": uncalled(`{"call": "papa", "with": {}}`,
			"steps[0].call", undeclaredCall("papa")),
		"a call of itself": uncalled(`{"call": "oscar", "with": {}}`,
			"steps", `is in a cycle of procedures calling each other: ["oscar"]`),
	})
}

// VTT-1371
func TestALabelHoldingAPlaceholderIsRefused(t *testing.T) {
	const words = "holds a {placeholder}, and a label is written as it is"
	compare := func(then, otherwise string) string {
		return `{"compare": "kilo", "is": "equal", "against": "1", "then": "` + then +
			`", "else": "` + otherwise + `", "as": "lima"}`
	}
	in := func(steps, field string) refusal {
		return refusal{files: map[string]string{
			golfFile:  golf(`[{"call": "oscar", "with": {"side": "alfa"}}]`),
			oscarFile: called("oscar", `{"side": "number"}`, letKilo+`, `+steps, ""),
		}, file: oscarFile, field: field, words: words}
	}
	expectRefusals(t, map[string]refusal{
		"a then":  in(compare("{side}", "no"), "steps[1].then"),
		"an else": in(compare("yes", "not_{side}"), "steps[1].else"),
		"a band's label": in(`{"bands": [{"up_to": 1, "label": "{side}"},
			{"label": "high"}], "of": "kilo", "as": "lima"}`, "steps[1].bands[0].label"),
		"an arm": in(compare("yes", "no")+`, {"branch": "lima",
			"arms": {"yes": [], "{side}": []}}`, "steps[2].arms.{side}"),
	})
}

// VTT-1343
func TestALabelOverTheBoundIsRefusedWhereverALabelIsWritten(t *testing.T) {
	at, over := strings.Repeat("l", maxIDBytes), strings.Repeat("l", maxIDBytes+1)
	words := fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, maxIDBytes+1)
	then := func(label string) string {
		return `[` + letKilo + `, {"compare": "kilo", "is": "equal", "against": "1",
			"then": "` + label + `", "else": "no", "as": "lima"}]`
	}
	band := func(label string) string {
		return `[` + letKilo + `, {"bands": [{"up_to": 1, "label": "` + label + `"},
			{"label": "high"}], "of": "kilo", "as": "lima"}]`
	}
	arm := func(label string) string {
		return `[` + letKilo + `, {"compare": "kilo", "is": "equal", "against": "1",
			"then": "` + at + `", "else": "no", "as": "lima"},
			{"branch": "lima", "arms": {"` + label + `": [], "no": []}}]`
	}
	expectRefusals(t, map[string]refusal{
		"a then":         in(then(over), "procedure[1].then", words),
		"a band's label": in(band(over), "procedure[1].bands[0].label", words),
		"an arm":         in(arm(over), "procedure[2].arms."+over, words),
	})
	expectCompiles(t, map[string]map[string]string{
		"a then at the bound":         {golfFile: golf(then(at))},
		"a band's label at the bound": {golfFile: golf(band(at))},
		"an arm at the bound":         {golfFile: golf(arm(at))},
	})
}

// VTT-1372
func TestAnArmOrAStepsFieldWrittenTwiceIsRefused(t *testing.T) {
	expectRefusals(t, map[string]refusal{
		"an arm": in(`[`+letKilo+`, `+labelLima+`, {"branch": "lima",
			"arms": {"yes": [], "no": [], "yes": [`+`{"let": "2", "as": "tango"}`+`]}}]`,
			"procedure[2].arms.yes", "is written twice: an arm is written once"),
		"a step's field": in(`[{"let": "1", "as": "kilo", "let": "2"}]`,
			"procedure[0].let", "is written twice: a step holds a field once"),
		"a band's field": in(`[`+letKilo+`, {"bands": [{"up_to": 1, "label": "low",
			"up_to": 2}, {"label": "high"}], "of": "kilo", "as": "lima"}]`,
			"procedure[1].bands[0].up_to", "is written twice: a band holds a field once"),
		"a call's parameter": in(`[{"call": "oscar", "with": {"side": "alfa",
			"side": "bravo"}}]`, "procedure[0].with.side",
			"is written twice: a call binds a parameter once").
			with(oscarFile, called("oscar", `{"side": "number"}`, letKilo, "")),
	})
}

// VTT-1325
func TestANameEveryArmBoundAsDifferentKindsSaysSoWhenRead(t *testing.T) {
	arms := `[` + letKilo + `, ` + labelLima + `, {"branch": "lima", "arms": {
		"yes": [{"let": "2", "as": "tango"}],
		"no": [{"compare": "kilo", "is": "equal", "against": "1", "then": "low",
			"else": "odd", "as": "tango"}]}}, `
	expectRefusals(t, map[string]refusal{
		"read as a number": in(arms+`{"let": "$tango", "as": "sierra"}]`, "procedure[3].let",
			`reads "tango", which the arms before this step bound as different kinds`),
		"read as a label": in(arms+`{"branch": "tango", "arms": {"low": [], "odd": []}}]`,
			"procedure[3].branch",
			`reads "tango", which the arms before this step bound as different kinds`),
	})
}

// VTT-1335
func TestACalledProceduresStepsAndItsCallersReadNoneOfEachOthersNames(t *testing.T) {
	never := func(name string) string {
		return fmt.Sprintf("reads %q, which no earlier step on this path bound", name)
	}
	expectRefusals(t, map[string]refusal{
		"the procedure reads its caller's": in(`[`+letKilo+`, {"call": "oscar", "with": {}}]`,
			"procedure[1].call(oscar).steps[0].let", never("kilo")).
			with(oscarFile, called("oscar", `{}`, `{"let": "$kilo", "as": "lima"}`, "")),
		"the caller reads the procedure's": in(`[{"call": "oscar", "with": {}, "as": "first"},
			{"let": "$kilo + $first", "as": "tango"}]`, "procedure[1].let", never("kilo")).
			with(oscarFile, called("oscar", `{}`, letKilo, `, "result": "kilo"`)),
		"a procedure's caller's caller's": in(`[`+letKilo+`, {"call": "oscar", "with": {}}]`,
			"procedure[1].call(oscar).steps[0].call(papa).steps[0].let", never("kilo")).
			with(oscarFile, called("oscar", `{}`, `{"call": "papa", "with": {}}`, "")).
			with(papaFile, called("papa", `{}`, `{"let": "$kilo", "as": "lima"}`, "")),
		"an expr handed in reads a name": in(`[`+letKilo+`,
			{"call": "oscar", "with": {"more": "$kilo + 1"}}]`, "procedure[1].with.more",
			"reads $kilo, and a procedure reads none of its caller's names").
			with(oscarFile, called("oscar", `{"more": "expr"}`, `{"let": "{more}", "as": "lima"}`, "")),
	})
	expectCompiles(t, map[string]map[string]string{
		"one name bound on both sides": {
			oscarFile: called("oscar", `{}`, letKilo, `, "result": "kilo"`),
			golfFile: golf(`[` + letKilo + `, {"call": "oscar", "with": {}, "as": "first"},
				{"let": "$kilo + $first", "as": "tango"}]`)},
		"a parameter handed on to a second procedure": {
			oscarFile: called("oscar", `{"stat": "number", "more": "expr"}`,
				`{"call": "papa", "with": {"stat": "{stat}", "more": "{more} + 1"}, "as": "kilo"}`,
				`, "result": "kilo"`),
			papaFile: called("papa", `{"stat": "number", "more": "expr"}`,
				`{"roll": "1d20 + @caster.{stat} + {more}", "as": "sierra"}`, `, "result": "sierra"`),
			golfFile: golf(`[{"call": "oscar", "with": {"stat": "bravo", "more": "@caster.alfa"},
				"as": "first"}]`)},
	})
}

func TestAParameterHandedOnIsSplicedWhereTheSecondProcedureReadsIt(t *testing.T) {
	compiled := compiledFixture(t, map[string]string{
		oscarFile: called("oscar", `{"stat": "number", "more": "expr"}`,
			`{"call": "papa", "with": {"stat": "{stat}", "more": "{more} + 1"}, "as": "kilo"},
			{"let": "$kilo + {more}", "as": "tango"}`, `, "result": "kilo"`),
		papaFile: called("papa", `{"stat": "number", "more": "expr"}`,
			`{"roll": "1d20 + @caster.{stat} + {more}", "as": "sierra"}`, `, "result": "sierra"`),
		golfFile: golf(`[{"call": "oscar", "with": {"stat": "bravo", "more": "@caster.alfa"},
			"as": "first"}]`),
	})
	outer := compiled["golf"].Procedure[0].(CallStep)
	inner := outer.Steps[0].(CallStep)
	got := inner.Steps[0].(RollStep).Roll.String()
	if want := "1d20 + @caster.bravo + ((@caster.alfa) + 1)"; got != want {
		t.Errorf("the roll reads %q, want %q", got, want)
	}
	after := outer.Steps[1].(LetStep).Let.String()
	if want := "$kilo + (@caster.alfa)"; after != want {
		t.Errorf("the step after the call reads %q, want %q", after, want)
	}
}

func TestACallBindsALabelResultAndABranchOnItIsHeldToItsLabels(t *testing.T) {
	oscar := called("oscar", `{}`, rollKilo+`, `+labelLima, `, "result": "lima"`)
	call := `{"call": "oscar", "with": {}, "as": "first"}, `
	expectRefusals(t, map[string]refusal{
		"a label with no arm": in(`[`+call+`{"branch": "first", "arms": {"yes": []}}]`,
			"procedure[1].arms", `holds no arm for "no", which "first" can hold`).
			with(oscarFile, oscar),
		"read as a number": in(`[`+call+`{"let": "$first", "as": "tango"}]`,
			"procedure[1].let", `reads "first" as a number, and it holds a label`).
			with(oscarFile, oscar),
	})
	expectCompiles(t, map[string]map[string]string{
		"an arm for each": {oscarFile: oscar,
			golfFile: golf(`[` + call + `{"branch": "first", ` + noArms + `}]`)},
	})
}

func TestAProcedureFileIsHeldToItsShape(t *testing.T) {
	unused := `[` + letKilo + `]`
	file := func(body, field, words string) refusal {
		return in(unused, field, words).with(oscarFile, body).naming(oscarFile)
	}
	long := strings.Repeat("x", 129)
	cases := map[string]refusal{
		"no id": file(`{"params": {}, "steps": [`+letKilo+`]}`, "id", "must not be empty"),
		"an id too long": file(called(long, `{}`, letKilo, ""), "id",
			"must be at most 128 bytes, got 129"),
		"no params": file(`{"id": "oscar", "steps": [`+letKilo+`]}`, "params",
			"must be set (use {} for a procedure with no parameters)"),
		"a kind it does not know": file(called("oscar", `{"more": "int"}`, letKilo, ""),
			"params.more", `unknown parameter kind "int" (want one of: expr, number, `+
				`resource, condition, roll)`),
		"a parameter that is no name": file(called("oscar", `{"mo re": "expr"}`, letKilo, ""),
			"params.mo re", `parameter name "mo re" must match the expression IDENT `+
				`charset ^[A-Za-z_][A-Za-z0-9_]*$`),
		"no steps":    file(`{"id": "oscar", "params": {}}`, "steps", "must not be empty"),
		"empty steps": file(called("oscar", `{}`, ``, ""), "steps", "must not be empty"),
		"an empty result": file(called("oscar", `{}`, letKilo, `, "result": ""`), "result",
			"must not be empty"),
		"a result that is no name": file(called("oscar", `{}`, letKilo, `, "result": "ki lo"`),
			"result", `"ki lo" is not a name: a name matches ^[A-Za-z_][A-Za-z0-9_]*$`),
		"a placeholder of no parameter": file(called("oscar", `{"stat": "number"}`,
			`{"let": "@caster.{stat} + {more}", "as": "kilo"}`, ""), "steps[0].let",
			"placeholder {more} does not name a declared param"),
		"a placeholder of no parameter, handed on": file(called("oscar", `{}`,
			`{"each": "target", "steps": [{"call": "papa", "with": {"stat": "{stat}"}}]}`, ""),
			"steps[0].steps[0].with.stat", "placeholder {stat} does not name a declared param"),
	}
	cases["a second file of one id"] = in(unused, "id", `duplicate procedure id "oscar"`).
		with(oscarFile, called("oscar", `{}`, letKilo, "")).
		with(papaFile, called("oscar", `{}`, letKilo, "")).naming(papaFile)
	cases["a placeholder in an ability's own procedure"] = in(
		`[{"let": "@caster.{stat}", "as": "kilo"}]`, "procedure[0].let",
		"placeholder {stat} does not name a declared param")
	expectRefusals(t, cases)

	dir := writeFixture(t, map[string]string{golfFile: golf(unused),
		oscarFile: called("oscar", `{}`, letKilo, `, "reads": "kilo"`)})
	_, _, _, err := compiledIn(dir, procedureRuleset())
	want := fmt.Sprintf(`rules: %s: json: unknown field "reads"`, filepath.Join(dir, oscarFile))
	if err == nil || err.Error() != want {
		t.Errorf("refusal = %v, want %s", err, want)
	}
}

func TestAPlaceholderInAScopePositionIsRefused(t *testing.T) {
	dir := writeFixture(t, map[string]string{golfFile: golf(`[` + letKilo + `]`),
		oscarFile: called("oscar", `{"who": "number"}`, `{"let": "@{who}.alfa", "as": "kilo"}`, "")})
	_, _, _, err := compiledIn(dir, procedureRuleset())
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, oscarFile)) ||
		!strings.Contains(err.Error(), `field "steps[0].let"`) ||
		!strings.Contains(err.Error(), "occupies a reference's scope position") {
		t.Errorf("refusal = %v, want one naming oscar's steps[0].let and the scope position", err)
	}
}

func TestAPlaceholderInAnArmsScopePositionIsRefused(t *testing.T) {
	arms := `{"branch": "lima", "arms": {"no": [], ` +
		`"yes": [{"let": "@{who}.alfa", "as": "tango"}]}}`
	dir := writeFixture(t, map[string]string{golfFile: golf(`[` + letKilo + `]`),
		oscarFile: called("oscar", `{"who": "number"}`,
			letKilo+`, `+labelLima+`, `+arms, "")})
	_, _, _, err := compiledIn(dir, procedureRuleset())
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, oscarFile)) ||
		!strings.Contains(err.Error(), `field "steps[2].arms.yes[0].let"`) ||
		!strings.Contains(err.Error(), "occupies a reference's scope position") {
		t.Errorf("refusal = %v, want one naming the arm's let and the scope position", err)
	}
}

// VTT-1345 VTT-1346 VTT-1347 VTT-1373
func TestAStepsExpressionIsHeldToWhatTheRulesetDeclares(t *testing.T) {
	const item = `"item": {"place": "mike", "form": "zulu"}, `
	itemed := func(procedure string) string {
		return `{"id": "golf", "name": "Golf", "usage": "at_will", ` + item +
			`"targeting": {"range": 1, "max_targets": 2}, "procedure": ` + procedure + `}`
	}
	expectRefusals(t, map[string]refusal{
		"one that does not parse": in(`[{"let": "1 +", "as": "kilo"}]`, "procedure[0].let",
			"rules: expr: parse error at position 3: expected expression, found end of input"),
		"a sum": in(`[{"let": "sum(mike, quebec)", "as": "kilo"}]`, "procedure[0].let",
			"holds sum(mike, quebec), and only a derived property's part holds a sum"),
		"a bare reference": in(`[{"let": "@alfa", "as": "kilo"}]`, "procedure[0].let",
			"bare reference @alfa not allowed here: this is a two-actor position, "+
				"write @caster.alfa or @target.alfa"),
		"a bare reference in a count": in(`[{"each": "count", "times": "@alfa",
			"ceiling": 2, "steps": [`+letKilo+`]}]`, "procedure[0].times",
			"bare reference @alfa not allowed here: this is a two-actor position, "+
				"write @caster.alfa or @target.alfa"),
		"an item's value with no item": in(`[{"let": "@item.quebec", "as": "kilo"}]`,
			"procedure[0].let", "reads @item.quebec, and the ability names no item"),
		"an item's value its form does not list": {map[string]string{golfFile: itemed(
			`[{"let": "@item.alfa", "as": "kilo"}]`)}, golfFile, "procedure[0].let",
			`reads @item.alfa, which form "zulu" does not list`},
		"a property the ruleset does not declare": in(`[{"roll": "1d6 + @caster.xray",
			"as": "kilo"}]`, "procedure[0].roll", `references undeclared property "xray"`),
		"a resource read as a number": in(`[{"let": "@caster.victor", "as": "kilo"}]`,
			"procedure[0].let", `reads resource property "victor" as a number`),
		"a let of a property the ruleset does not declare": in(`[{"let": "@caster.xray",
			"as": "kilo"}]`, "procedure[0].let", `references undeclared property "xray"`),
		"a count of a property the ruleset does not declare": in(`[{"each": "count",
			"times": "@caster.xray", "ceiling": 2, "steps": [`+letKilo+`]}]`,
			"procedure[0].times", `references undeclared property "xray"`),
		"a count of a resource read as a number": in(`[{"each": "count",
			"times": "@caster.victor", "ceiling": 2, "steps": [`+letKilo+`]}]`,
			"procedure[0].times", `reads resource property "victor" as a number`),
		"a number read as a resource": in(lap(`{"let": "^target.alfa", "as": "kilo"}`),
			"procedure[0].steps[0].let", `reads number property "alfa" as a resource`),
		"an effect on a number": in(`[{"effect": "resource_change", "resource": "alfa",
			"by": "1", "on": "caster"}]`, "procedure[0].resource",
			`reads number property "alfa" as a resource`),
		"an effect of an undeclared condition": in(`[{"effect": "remove_condition",
			"condition": "juliett", "on": "caster"}]`, "procedure[0].condition",
			`references undeclared condition "juliett"`),
		"a cost in a number": {map[string]string{golfFile: `{"id": "golf", "name": "Golf",
			"usage": {"limited": {"resource": "alfa", "cost": 1}},
			"targeting": {"range": 1, "max_targets": 2}, "procedure": [` + letKilo + `]}`},
			golfFile, "usage.limited.resource", `reads number property "alfa" as a resource`},
	})
}

func TestAnAbilitysItemReadsAreHeldToEveryEntryOfItsForm(t *testing.T) {
	files := map[string]string{
		oscarFile: called("oscar", `{}`, `{"let": "@item.quebec", "as": "kilo"}`, ""),
		golfFile: `{"id": "golf", "name": "Golf", "usage": "at_will",
			"item": {"place": "mike", "form": "zulu"},
			"targeting": {"range": "@item.reach", "max_targets": 2},
			"procedure": [{"each": "target", "steps": [{"call": "oscar", "with": {}}]}]}`,
	}
	dir := writeFixture(t, files)
	_, scopes, paths, err := compiledIn(dir, procedureRuleset())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, golfFile)
	if paths["golf"] != path {
		t.Errorf("golf's file = %q, want %q", paths["golf"], path)
	}
	for name, c := range map[string]struct {
		values map[string]int
		want   string
	}{
		"no value for a key a called step reads": {map[string]int{"reach": 1},
			fmt.Sprintf(`rules: %s: field "procedure[0].steps[0].call(oscar).steps[0].let": `+
				`reads @item.quebec, and entry "crate" of form "zulu" holds no value for it`, path)},
		"no value for the reach": {map[string]int{"quebec": 1},
			fmt.Sprintf(`rules: %s: field "targeting.range": reads @item.reach, and entry `+
				`"crate" of form "zulu" holds no value for it`, path)},
		"a negative reach": {map[string]int{"quebec": 1, "reach": -1},
			fmt.Sprintf(`rules: %s: field "targeting.range": binds @item.reach as the reach, `+
				`and entry "crate" of form "zulu" holds -1 for it: a reach must not be negative`, path)},
		"every value": {map[string]int{"quebec": 1, "reach": 0}, ""},
	} {
		entries := map[string]*Entry{"crate": {ID: "crate", Form: "zulu", Values: c.values}}
		err := checkItemEntries(entries, scopes)
		if got := fmt.Sprint(err); (c.want == "" && err != nil) || (c.want != "" && got != c.want) {
			t.Errorf("%s: refusal = %v, want %q", name, err, c.want)
		}
	}
}

func TestAnAbilityFileKeepsTheHeadItHadAndItsRelations(t *testing.T) {
	head := func(fields string) refusal {
		return refusal{files: map[string]string{golfFile: `{` + fields +
			`"targeting": {"range": 1, "max_targets": 2}, "procedure": [` + letKilo + `]}`},
			file: golfFile}
	}
	expectRefusals(t, map[string]refusal{
		"no id": head(`"name": "Golf", "usage": "at_will", `).saying("id", "must not be empty"),
		"an id too long": head(`"id": "`+strings.Repeat("x", 129)+`", "name": "Golf",
			"usage": "at_will", `).saying("id", "must be at most 128 bytes, got 129"),
		"no name": head(`"id": "golf", "usage": "at_will", `).saying("name", "must not be empty"),
		"an empty description": head(`"id": "golf", "name": "Golf", "description": "",
			"usage": "at_will", `).saying("description", "must not be empty"),
		"no usage": head(`"id": "golf", "name": "Golf", `).saying("usage",
			`must be set ("at_will", {"limited": {...}} or {"tally": {...}})`),
		"a relation under a ruleset that sorts no aim": head(`"id": "golf", "name": "Golf",
			"usage": "at_will", "aim_at": ["enemy"], `).saying("aim_at",
			`must not be set: the ruleset's manifest does not say "aim_by_team": true`),
		"a place the ruleset does not declare": head(`"id": "golf", "name": "Golf",
			"usage": "at_will", "item": {"place": "xray", "form": "zulu"}, `).saying("item.place",
			`names place "xray", which the ruleset does not declare`),
	})
	second := head(`"id": "golf", "name": "Golf", "usage": "at_will", `).
		with("abilities/hotel.json", golf(`[`+letKilo+`]`)).naming("abilities/hotel.json").
		saying("id", `duplicate ability id "golf"`)
	expectRefusals(t, map[string]refusal{"a second file of one id": second})

	sorting := procedureRuleset()
	sorting.AimByTeam = true
	dir := writeFixture(t, head(`"id": "golf", "name": "Golf", "usage": "at_will",
		"aim_at": ["enemy", "own_team"], `).files)
	compiled, _, _, err := compiledIn(dir, sorting)
	if err != nil {
		t.Fatal(err)
	}
	if got := compiled["golf"].Targeting.AimAt; len(got) != 2 || got[0] != OwnTeam || got[1] != Enemy {
		t.Errorf("aim_at = %v, want own_team then enemy", got)
	}
}

// VTT-1439
func TestTheSchemaListsTheStepWordsTheLoaderRuns(t *testing.T) {
	data, err := fs.ReadFile(Schemas, "schema/procedure.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs map[string]struct {
			OneOf []struct {
				Ref string `json:"$ref"`
			} `json:"oneOf"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, step := range schema.Defs["step"].OneOf {
		got = append(got, strings.TrimPrefix(step.Ref, "#/$defs/"))
	}
	if !slices.Equal(got, stepWords) {
		t.Errorf("the schema lists the steps %q, the loader runs %q", got, stepWords)
	}
}
