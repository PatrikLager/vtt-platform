package rules_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1507
func TestQACHLoadReadsFormatSevenAndRefusesEveryOther(t *testing.T) {
	rs := qachLoad(t, qachBase())
	if rs.FormatVersion != "7" {
		t.Errorf("format version = %q, want 7", rs.FormatVersion)
	}
	for _, v := range []string{`"4"`, `"5"`, `"3"`, `"6"`, `"07"`, `"7.0"`, `" 7"`, `""`, `7`} {
		manifest := strings.Replace(qachManifest(qachAllProperties()), `"format_version": "7"`, `"format_version": `+v, 1)
		_, err := rules.Load(qachWrite(t, qachWith(qachBase(), "ruleset.json", manifest)))
		if err == nil {
			t.Errorf("format_version %s loads", v)
			continue
		}
		if !strings.Contains(err.Error(), "ruleset.json") || !strings.Contains(err.Error(), "format_version") {
			t.Errorf("format_version %s: refusal %q does not name the file and the field", v, err)
		}
		if v != `"4"` {
			continue
		}
		for _, word := range []string{`"4"`, `"7"`, "categor", "chart", "visibility"} {
			if !strings.Contains(err.Error(), word) {
				t.Errorf("format_version 4: refusal %q does not say %s", err, word)
			}
		}
	}
}

// VTT-1439
func TestQACHAStepTheLoaderDoesNotRunIsStillRefused(t *testing.T) {
	for _, word := range []string{"opposed", "emit", "delayed", "commit", "area", "table", "chart", "cell"} {
		files := qachWith(qachCharts(), "abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "`+word+`": "two", "keys": { "n": "1", "q": "~target.quebec" }, "word": "w", "numbers": {} } ] }`))
		qachRefused(t, files, "m.json")
	}
	rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" },
      { "bands": [ { "up_to": 9, "label": "lo" }, { "label": "hi" } ], "of": "r", "as": "band" },
      { "compare": "r", "is": "more_than", "against": "@target.golf", "then": "over", "else": "under", "as": "side" },
      { "branch": "band", "arms": {
        "lo": [ { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" } ],
        "hi": [ { "effect": "resource_change", "resource": "kilo", "by": "10", "on": "target" } ] } },
      { "branch": "side", "arms": {
        "over": [ { "effect": "resource_change", "resource": "kilo", "by": "100", "on": "target" } ],
        "under": [] } } ] }`)))
	for face, want := range map[int]int32{2: 1, 3: 101, 9: 101, 10: 110} {
		st := qachState(t, qachActor("a", nil), qachActor("b", nil))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{face}})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := qachDelta(batch, "b"); got != want {
			t.Errorf("face %d changed kilo by %d, want %d", face, got, want)
		}
	}
}

// VTT-1432
func TestQACHARulesetWithNoChartsHoldsNone(t *testing.T) {
	if rs := qachLoad(t, qachBase()); len(rs.Charts) != 0 {
		t.Errorf("a ruleset with no charts/ holds %d charts", len(rs.Charts))
	}
	rs := qachLoad(t, qachCharts())
	var ids []string
	for id, c := range rs.Charts {
		if c.ID != id {
			t.Errorf("chart %q is held under %q", c.ID, id)
		}
		ids = append(ids, id)
	}
	if len(ids) != 3 {
		t.Errorf("the ruleset holds charts %v, want ent, own and two", ids)
	}
}

func qachShipped(t *testing.T, id string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "rulesets", id))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// VTT-1429
func TestQACHShippedTavernBrawlHoldsWhatItsGuideSays(t *testing.T) {
	rs, err := rules.Load(qachShipped(t, "tavern-brawl"))
	if err != nil {
		t.Fatal(err)
	}
	build := rs.Property("build")
	want := []rules.CategoryValue{
		{Key: "slight", Name: "Slight"}, {Key: "sturdy", Name: "Sturdy"}, {Key: "hulking", Name: "Hulking"},
	}
	if build == nil || build.Type != rules.PropertyCategory || !build.Ordered || !reflect.DeepEqual(build.Values, want) {
		t.Fatalf("build = %+v, want an ordered category of %v", build, want)
	}
	shoving := rs.Charts["shoving"]
	if shoving == nil {
		t.Fatal("tavern-brawl holds no chart shoving")
	}
	wantKeys := []rules.ChartKey{{Name: "push", Number: true}, {Name: "build", Category: "build"}}
	if !reflect.DeepEqual(shoving.Keys, wantKeys) {
		t.Errorf("shoving keys = %+v, want %+v", shoving.Keys, wantKeys)
	}
	cases := []struct {
		push    int
		build   string
		word    string
		spilled int
	}{
		{-40, "slight", "held", 0}, {9, "slight", "held", 0}, {9, "sturdy", "held", 0}, {9, "hulking", "held", 0},
		{10, "slight", "sprawled", 2}, {15, "slight", "sprawled", 2}, {10, "sturdy", "held", 0},
		{15, "hulking", "held", 0}, {16, "slight", "sprawled", 2}, {16, "sturdy", "sprawled", 2},
		{23, "sturdy", "sprawled", 9}, {16, "hulking", "staggered", 1}, {900, "hulking", "staggered", 1},
		{900, "slight", "sprawled", 886},
	}
	for _, c := range cases {
		got := qachAnswer(t, shoving, qachN(c.push), qachW(c.build))
		if w := (rules.Answer{Word: c.word, Numbers: []int{c.spilled}}); !reflect.DeepEqual(got, w) {
			t.Errorf("shoving(%d, %s) = %+v, want %+v", c.push, c.build, got, w)
		}
	}
	barge := rs.Compiled["barge"]
	if barge == nil {
		t.Fatal("tavern-brawl holds no ability barge")
	}
	var looked *rules.LookupStep
	var branched *rules.BranchStep
	var walk func(steps []rules.Step)
	walk = func(steps []rules.Step) {
		for _, s := range steps {
			switch v := s.(type) {
			case *rules.EachStep:
				walk(v.Steps)
			case *rules.LookupStep:
				looked = v
			case *rules.BranchStep:
				branched = v
			case rules.EachStep:
				walk(v.Steps)
			case rules.LookupStep:
				looked = &v
			case rules.BranchStep:
				branched = &v
			}
		}
	}
	walk(barge.Procedure)
	if looked == nil || looked.Chart != "shoving" {
		t.Fatalf("barge looks up %+v, want shoving", looked)
	}
	if branched == nil || branched.Branch != looked.Word {
		t.Errorf("barge branches on %+v, want on the word %q of its lookup", branched, looked.Word)
	}
}

// VTT-1429
func TestQACHBothShippedGuidesSayHowTheFormsAreWritten(t *testing.T) {
	said := []string{
		"## Categories and charts", `"type": "category"`, `"ordered": true`, `"per": "spill"`,
		`"perValue"`, "`per_value`", `"up_to": "sturdy", "value": 1`, "`charts/<id>.json`",
		`"number": true`, "`\"category\"`", "`\"words\"`", `"lookup": "shoving"`,
		`"visibility": "seen"`, "`visibility`", "`\"dm\"`",
		"lookup(<chart>, <number>,", "`~target.build`", "`@item.die[~target.build]`",
		`"compare": "~target.build"`, "`default_max_expr`", "under `lookups`",
	}
	for _, id := range []string{"tavern-brawl", "dnd45e-minimal"} {
		guide, err := os.ReadFile(filepath.Join(qachShipped(t, id), "guide.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range said {
			if !strings.Contains(string(guide), s) {
				t.Errorf("%s's guide does not say %s", id, s)
			}
		}
		rs, err := rules.Load(qachShipped(t, id))
		if err != nil {
			t.Fatal(err)
		}
		if rs.Guide != string(guide) || rs.FormatVersion != "7" {
			t.Errorf("%s loads with format %q and a guide of %d bytes", id, rs.FormatVersion, len(rs.Guide))
		}
	}
}

// VTT-1432, VTT-1408
func TestQACHTheGuidesOwnExamplesLoadAsWritten(t *testing.T) {
	properties := `
    { "key": "brawn", "type": "number", "name": "Brawn", "description": "d" },
    { "key": "drink", "type": "resource", "name": "Drink", "description": "d", "thresholds": [] },
    { "key": "build", "type": "category", "ordered": true,
      "name": "Build", "description": "How much patron there is to move.",
      "values": [
        { "key": "slight", "name": "Slight" },
        { "key": "sturdy", "name": "Sturdy" },
        { "key": "hulking", "name": "Hulking" } ] },
    { "key": "spill", "type": "category", "ordered": false, "name": "Spill", "description": "d",
      "values": [ { "key": "ale", "name": "Ale" }, { "key": "water", "name": "Water" } ] },
    { "key": "soak", "type": "number", "per": "spill",
      "name": "Soak", "description": "How much of each kind of spill a patron shrugs off." },
    { "key": "reach", "type": "number", "name": "Reach", "description": "d" },
    { "key": "kind", "type": "category", "ordered": false, "name": "Kind", "description": "d",
      "values": [ { "key": "ale", "name": "Ale" }, { "key": "water", "name": "Water" } ] },
    { "key": "die", "type": "number", "per": "build", "name": "Die", "description": "d" },
    { "key": "heft", "type": "number", "per": "build", "name": "Heft", "description": "d" }`
	manifest := `{ "id": "qach", "name": "QA", "format_version": "7", "version": "1",
  "properties": [` + properties + `],
  "forms": [ { "key": "mug", "name": "Mug", "description": "d",
    "properties": ["reach", "kind", "die", "heft"] } ],
  "places": [ { "key": "moves", "name": "Moves", "description": "d", "abilities": true },
    { "key": "hand", "name": "Hand", "description": "d", "forms": ["mug"], "others_may_choose": false } ] }`
	files := map[string]string{
		"ruleset.json": manifest,
		"guide.md":     "# g\n",
		"catalogue/tankard.json": `{ "id": "tankard", "name": "Tankard", "description": "d", "form": "mug",
  "values": {
    "reach": 1,
    "kind": "ale",
    "die": { "slight": 6, "sturdy": 8, "hulking": 12 },
    "heft": [ { "up_to": "sturdy", "value": 1 }, { "value": 3 } ] } }`,
		"charts/shoving.json": `{ "id": "shoving", "name": "Shoving",
  "description": "What a shove does, by how hard it lands and how much patron it lands on.",
  "visibility": "seen",
  "keys": [
    { "name": "push", "number": true },
    { "name": "build", "category": "build" } ],
  "answer": { "word": true, "numbers": ["spilled"] },
  "rows": [
    { "up_to": 9, "answers": [
        { "word": "held", "spilled": "0" } ] },
    { "up_to": 15, "answers": [
        { "up_to": "slight", "word": "sprawled", "spilled": "2" },
        { "word": "held", "spilled": "0" } ] },
    { "answers": [
        { "up_to": "sturdy", "word": "sprawled", "spilled": "$push - 14" },
        { "word": "staggered", "spilled": "1" } ] } ] }`,
		"abilities/heave.json": `{ "id": "heave", "name": "Heave", "description": "d", "usage": "at_will",
  "item": { "place": "hand", "form": "mug" },
  "targeting": { "range": "@item.reach", "max_targets": 1 },
  "procedure": [ { "each": "target", "steps": [
    { "compare": "~target.build", "is": "at_least", "against": "sturdy",
      "then": "solid", "else": "light", "as": "frame" },
    { "roll": "1d(@item.die[~target.build]) + @target.soak[ale] + @item.heft[~target.build]", "as": "shove" },
    { "lookup": "shoving",
      "keys": { "push": "$shove", "build": "~target.build" },
      "word": "result",
      "numbers": { "spilled": "spill" } },
    { "outcome": "result", "from": "shove" },
    { "effect": "resource_change", "resource": "drink",
      "by": "$spill + lookup(shoving, spilled, push: @caster.brawn + 10, build: ~target.build)", "on": "target" } ] } ] }`,
	}
	rs := qachLoad(t, files)
	tankard := rs.Catalogue["tankard"]
	if tankard.Values["reach"] != 1 || tankard.Categories["kind"] != "ale" ||
		!reflect.DeepEqual(tankard.PerValue["die"], map[string]int{"slight": 6, "sturdy": 8, "hulking": 12}) ||
		!reflect.DeepEqual(tankard.PerValue["heft"], map[string]int{"slight": 1, "sturdy": 1, "hulking": 3}) {
		t.Errorf("the guide's entry loads as %+v", tankard)
	}
}
