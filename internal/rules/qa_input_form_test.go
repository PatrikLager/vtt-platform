package rules_test

// D1 to D12 are decisions of
// docs/superpowers/plans/2026-12-31-an-ability-stops-to-ask-and-the-table-waits.md.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qainProperties = `
    { "key": "golf", "type": "number", "name": "Golf", "description": "A number." },
    { "key": "hotel", "type": "number", "name": "Hotel", "description": "An entry's number." },
    { "key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.",
      "thresholds": [] },
    { "key": "lima", "type": "resource", "name": "Lima", "description": "A resource.",
      "thresholds": [] }`

func qainFiles(sorted bool, more ...string) map[string]string {
	sort := ""
	if sorted {
		sort = `"aim_by_team": true,`
	}
	files := map[string]string{
		"ruleset.json": `{ "id": "qain", "name": "QA input", "format_version": "7", "version": "1",
  ` + sort + `
  "properties": [` + qainProperties + `],
  "forms": [ { "key": "widget", "name": "Widget", "description": "A thing held.",
    "properties": ["hotel"] } ],
  "places": [
    { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true },
    { "key": "held", "name": "Held", "description": "What is held.", "forms": ["widget"], "others_may_choose": false } ] }`,
		"guide.md": "# QA input\n",
		"catalogue/e1.json": `{ "id": "e1", "name": "E1", "description": "A widget.",
  "form": "widget", "values": { "hotel": 3 } }`,
		"conditions/foxed.json": `{ "id": "foxed", "name": "Foxed", "description": "A marker." }`,
	}
	for i := 0; i+1 < len(more); i += 2 {
		files[more[i]] = more[i+1]
	}
	return files
}

func qainDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qainLoad(t *testing.T, files map[string]string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qainDir(t, files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

// qainAbility writes one ability; extra is fields of its own, each with its comma.
func qainAbility(id, extra, steps string) string {
	usage := `"usage": "at_will",`
	if strings.Contains(extra, `"usage"`) {
		usage = ""
	}
	return `{ "id": "` + id + `", "name": "Delta", "description": "A move.",
  ` + usage + extra + ` "targeting": { "range": 9, "max_targets": 3 },
  "procedure": [` + steps + `] }`
}

const (
	qainItem   = `"item": { "place": "held", "form": "widget" },`
	qainFoxed  = `{ "effect": "apply_condition", "condition": "foxed", "on": "caster" }`
	qainOneTwo = `"options": [ { "label": "papa", "name": "Papa" }, { "label": "tango", "name": "Tango" } ]`
)

func qainLap(steps string) string { return `{ "each": "target", "steps": [` + steps + `] }` }

type qainForm struct {
	name, extra, steps, field string
	sorted                    bool
}

// load answers the refusal without its directory, whose name holds the subtest's.
func (f qainForm) load(t *testing.T) error {
	t.Helper()
	return qainLoadErr(qainDir(t, qainFiles(f.sorted,
		"abilities/delta.json", qainAbility("delta", f.extra, f.steps))))
}

func qainLoadErr(dir string) error {
	_, err := rules.Load(dir)
	if err == nil {
		return nil
	}
	return errors.New(strings.ReplaceAll(err.Error(), dir, ""))
}

func qainLoads(t *testing.T, forms []qainForm) {
	t.Helper()
	for _, f := range forms {
		t.Run(f.name, func(t *testing.T) {
			if err := f.load(t); err != nil {
				t.Errorf("does not load: %v", err)
			}
		})
	}
}

func qainRefuses(t *testing.T, forms []qainForm) {
	t.Helper()
	for _, f := range forms {
		t.Run(f.name, func(t *testing.T) {
			err := f.load(t)
			if err == nil {
				t.Fatalf("loads, want a refusal naming delta.json and %q", f.field)
			}
			t.Log(err)
			for _, w := range []string{"delta.json", f.field} {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("refusal %q does not name %q", err, w)
				}
			}
		})
	}
}

func qainOne(rest string) string {
	return `{ "input": "one", "ask": "caster", "question": "Which?", ` + rest + ` }`
}

func qainNumber(rest string) string {
	return `{ "input": "number", "ask": "caster", "question": "How many?", "as": "mike", ` + rest + ` }`
}

func qainTarget(rest string) string {
	return `{ "input": "target", "ask": "caster", "question": "Who?", "as": "mike", ` + rest + ` }`
}

func qainSeveral(rest string) string {
	return `{ "input": "several", "ask": "caster", "question": "Spend.", ` + rest + ` }`
}

const (
	qainText   = `{ "input": "text", "ask": "caster", "question": "Say?", "as": "mike" }`
	qainRuling = `{ "input": "ruling", "ask": "dm", "question": "So?", "as": "mike", ` + qainOneTwo + ` }`
	qainIf     = `"if": { "value": "#caster.kilo", "is": "at_least", "against": "1" }`
	qainAimAt  = `"aim_at": ["own_team", "allied", "neutral", "enemy"],`
)

// VTT-1440
func TestQAINEachKindLoads(t *testing.T) {
	long := strings.Repeat("q", 256)
	qainLoads(t, []qainForm{
		{name: "one", steps: qainOne(qainOneTwo + `, "as": "mike"`)},
		{name: "one with an if on one option", steps: qainOne(`"as": "mike", "options": [
			{ "label": "papa", "name": "Papa", ` + qainIf + ` }, { "label": "tango", "name": "Tango" } ]`)},
		{name: "one with every option conditional and a none", steps: qainOne(`"as": "mike", "none": "zulu",
			"options": [ { "label": "papa", "name": "Papa", ` + qainIf + ` } ]`)},
		{name: "one of one option", steps: qainOne(`"as": "mike", "options": [ { "label": "papa", "name": "Papa" } ]`)},
		{name: "several", steps: qainSeveral(`"budget": "3", "options": [
			{ "as": "papa", "name": "Papa", "cost": "1" }, { "as": "tango", "name": "Tango", "cost": "2" } ]`)},
		{name: "several with an as no label may be", steps: qainSeveral(`"budget": "3", "options": [
			{ "as": "usage", "name": "Papa", "cost": "1" } ]`)},
		{name: "several with an if on each", steps: qainSeveral(`"budget": "#caster.kilo", "options": [
			{ "as": "papa", "name": "Papa", "cost": "1", ` + qainIf + ` } ]`)},
		{name: "number of two integers", steps: qainNumber(`"at_least": "0", "at_most": "3"`)},
		{name: "number of two equal integers", steps: qainNumber(`"at_least": "3", "at_most": "3"`)},
		{name: "number read from a sheet", steps: qainNumber(`"at_least": "0", "at_most": "#caster.kilo", "none": 0`)},
		{name: "target others", steps: qainTarget(`"range": 1, "among": "others"`)},
		{name: "target any", steps: qainTarget(`"range": 0, "among": "any"`)},
		{name: "target in the item's range", extra: qainItem, steps: qainTarget(`"range": "@item.hotel", "among": "any"`)},
		{name: "target by team", sorted: true, extra: qainAimAt,
			steps: qainTarget(`"range": 1, "among": "any", "aim_at": ["enemy"]`)},
		{name: "ruling", steps: qainRuling},
		{name: "ruling with every option conditional", steps: `{ "input": "ruling", "ask": "dm", "question": "So?",
			"as": "mike", "none": "zulu", "options": [ { "label": "papa", "name": "Papa", ` + qainIf + ` } ] }`},
		{name: "text", steps: qainText},
		{name: "text asked of the dm", steps: strings.Replace(qainText, `"caster"`, `"dm"`, 1)},
		{name: "text asked of the lap's target", steps: qainLap(strings.Replace(qainText, `"caster"`, `"target"`, 1))},
		{name: "text asked of the chosen target", steps: qainTarget(`"range": 1, "among": "any"`) + `,
			{ "each": "chosen", "from": "mike", "steps": [
			{ "input": "text", "ask": "target", "question": "Say?", "as": "november" } ] }`},
		{name: "question at its bound", steps: strings.Replace(qainText, "Say?", long, 1)},
	})
}

// VTT-1440
func TestQAINAnInputOutsideTheFormIsRefused(t *testing.T) {
	opts := func(o string) string { return qainOne(`"as": "mike", "options": [ ` + o + ` ]`) }
	tango := `, { "label": "tango", "name": "Tango" }`
	drop := func(s, cut string) string {
		if !strings.Contains(s, cut) {
			t.Fatalf("%q holds no %q", s, cut)
		}
		return strings.Replace(s, cut, "", 1)
	}
	several := `"options": [ { "as": "papa", "name": "Papa", "cost": "1" } ]`
	qainRefuses(t, []qainForm{
		{name: "another kind", steps: strings.Replace(qainText, `"text"`, `"order"`, 1), field: "input"},
		{name: "no ask", steps: drop(qainText, `"ask": "caster", `), field: "ask"},
		{name: "another ask", steps: strings.Replace(qainText, `"caster"`, `"player"`, 1), field: "ask"},
		{name: "a target asked outside a lap", steps: strings.Replace(qainText, `"caster"`, `"target"`, 1), field: "ask"},
		{name: "a target asked in a count", steps: `{ "each": "count", "times": "1", "ceiling": 1, "steps": [` +
			strings.Replace(qainText, `"caster"`, `"target"`, 1) + `] }`, field: "ask"},
		{name: "a ruling asked of the caster", steps: strings.Replace(qainRuling, `"dm"`, `"caster"`, 1), field: "ask"},
		{name: "a ruling asked of the target", steps: qainLap(strings.Replace(qainRuling, `"dm"`, `"target"`, 1)), field: "ask"},
		{name: "no question", steps: drop(qainText, `"question": "Say?", `), field: "question"},
		{name: "an empty question", steps: strings.Replace(qainText, "Say?", "", 1), field: "question"},
		{name: "a question over the bound", steps: strings.Replace(qainText, "Say?", strings.Repeat("q", 257), 1), field: "question"},
		{name: "a question over the bound in bytes", steps: strings.Replace(qainText, "Say?", strings.Repeat("å", 129), 1), field: "question"},

		{name: "no as on one", steps: qainOne(qainOneTwo), field: "as"},
		{name: "no as on number", steps: drop(qainNumber(`"at_least": "0", "at_most": "1"`), `"as": "mike", `), field: "as"},
		{name: "no as on target", steps: drop(qainTarget(`"range": 1, "among": "any"`), `"as": "mike", `), field: "as"},
		{name: "no as on ruling", steps: drop(qainRuling, `"as": "mike", `), field: "as"},
		{name: "no as on text", steps: drop(qainText, `, "as": "mike"`), field: "as"},
		{name: "no as on an option of several", steps: qainSeveral(`"budget": "1", "options": [ { "name": "Papa", "cost": "1" } ]`), field: "as"},
		{name: "an as on several", steps: qainSeveral(`"budget": "1", "as": "mike", ` + several), field: "as"},

		{name: "no options on one", steps: qainOne(`"as": "mike"`), field: "options"},
		{name: "empty options on one", steps: opts(``), field: "options"},
		{name: "empty options on ruling", steps: strings.Replace(qainRuling, qainOneTwo, `"options": []`, 1), field: "options"},
		{name: "empty options on several", steps: qainSeveral(`"budget": "1", "options": []`), field: "options"},
		{name: "no name on an option", steps: opts(`{ "label": "papa" }` + tango), field: "name"},
		{name: "an empty name", steps: opts(`{ "label": "papa", "name": "" }` + tango), field: "name"},
		{name: "no name on an option of several", steps: qainSeveral(`"budget": "1", "options": [ { "as": "papa", "cost": "1" } ]`), field: "name"},
		{name: "no label", steps: opts(`{ "name": "Papa" }` + tango), field: "label"},
		{name: "an empty label", steps: opts(`{ "label": "", "name": "Papa" }` + tango), field: "label"},
		{name: "a label twice", steps: opts(`{ "label": "tango", "name": "Papa" }` + tango), field: "options[1]"},
		{name: "a label over the bound", steps: opts(`{ "label": "` + strings.Repeat("l", 129) + `", "name": "Papa" }` + tango), field: "label"},
		{name: "a label a reason holds", steps: opts(`{ "label": "usage", "name": "Papa" }` + tango), field: "label"},
		{name: "the other label a reason holds", steps: opts(`{ "label": "effect", "name": "Papa" }` + tango), field: "label"},
		{name: "a label with a placeholder", steps: opts(`{ "label": "{papa}", "name": "Papa" }` + tango), field: "label"},
		{name: "a cost on an option of one", steps: opts(`{ "label": "papa", "name": "Papa", "cost": "1" }` + tango), field: "cost"},
		{name: "a label on an option of several", steps: qainSeveral(`"budget": "1", "options": [
			{ "as": "papa", "label": "papa", "name": "Papa", "cost": "1" } ]`), field: "label"},
		{name: "one as twice in several", steps: qainSeveral(`"budget": "1", "options": [
			{ "as": "papa", "name": "Papa", "cost": "1" }, { "as": "papa", "name": "Tango", "cost": "1" } ]`), field: "options[1]"},
		{name: "no cost on an option of several", steps: qainSeveral(`"budget": "1", "options": [ { "as": "papa", "name": "Papa" } ]`), field: "cost"},
		{name: "no budget", steps: qainSeveral(several), field: "budget"},

		{name: "a budget on one", steps: qainOne(qainOneTwo + `, "as": "mike", "budget": "1"`), field: "budget"},
		{name: "options on text", steps: strings.Replace(qainText, `"as"`, qainOneTwo+`, "as"`, 1), field: "options"},
		{name: "a range on number", steps: qainNumber(`"at_least": "0", "at_most": "1", "range": 1`), field: "range"},
		{name: "a bound on target", steps: qainTarget(`"range": 1, "among": "any", "at_most": "1"`), field: "at_most"},
		{name: "a none on target", steps: qainTarget(`"range": 1, "among": "any", "none": "zulu"`), field: "none"},
		{name: "a none on text", steps: strings.Replace(qainText, `"as"`, `"none": "zulu", "as"`, 1), field: "none"},
		{name: "a none on several", steps: qainSeveral(`"budget": "1", "none": "zulu", ` + several), field: "none"},
		{name: "a field written twice", steps: strings.Replace(qainText, `"as"`, `"question": "So?", "as"`, 1), field: "question"},
		{name: "an unknown field", steps: strings.Replace(qainText, `"as"`, `"yankee": 1, "as"`, 1), field: "yankee"},
		{name: "a second step word", steps: strings.Replace(qainText, `"as"`, `"roll": "1d6", "as"`, 1), field: "roll"},
	})
}

// VTT-1440
func TestQAINAConditionOutsideTheFormIsRefused(t *testing.T) {
	with := func(cond string) string {
		return qainOne(`"as": "mike", "options": [ { "label": "papa", "name": "Papa", "if": ` + cond + ` },
			{ "label": "tango", "name": "Tango" } ]`)
	}
	qainRefuses(t, []qainForm{
		{name: "another word", steps: with(`{ "value": "1", "is": "near", "against": "1" }`), field: "is"},
		{name: "no word", steps: with(`{ "value": "1", "against": "1" }`), field: "is"},
		{name: "no value", steps: with(`{ "is": "equal", "against": "1" }`), field: "value"},
		{name: "no against", steps: with(`{ "value": "1", "is": "equal" }`), field: "against"},
		{name: "a string", steps: with(`"#caster.kilo"`), field: "if"},
		{name: "another field", steps: with(`{ "value": "1", "is": "equal", "against": "1", "yankee": 1 }`), field: "yankee"},
		{name: "a die in the value", steps: with(`{ "value": "1d6", "is": "equal", "against": "1" }`), field: "if"},
		{name: "a die in the against", steps: with(`{ "value": "1", "is": "equal", "against": "1d6" }`), field: "if"},
		{name: "a reading in the value", steps: `{ "roll": "2d6", "as": "papa" },` +
			with(`{ "value": "max($papa)", "is": "equal", "against": "1" }`), field: "if"},
		{name: "a reading in the against", steps: `{ "roll": "2d6", "as": "papa" },` +
			with(`{ "value": "1", "is": "equal", "against": "max($papa)" }`), field: "if"},
		{name: "an undeclared key", steps: with(`{ "value": "@caster.yankee", "is": "equal", "against": "1" }`), field: "yankee"},
		{name: "the target outside a lap", steps: with(`{ "value": "@target.golf", "is": "equal", "against": "1" }`), field: "if"},
		{name: "a condition on a number", steps: qainNumber(`"at_least": "0", "at_most": "1", ` + qainIf), field: "if"},
	})
	// The same conditions, with every word, a bound number and a lap's target, load.
	for _, is := range []string{"at_least", "more_than", "at_most", "less_than", "equal"} {
		f := qainForm{steps: `{ "roll": "2d6", "as": "papa" },` +
			qainLap(with(`{ "value": "$papa", "is": "`+is+`", "against": "@target.golf" }`))}
		if err := f.load(t); err != nil {
			t.Errorf("%s does not load: %v", is, err)
		}
	}
}

// VTT-1440
func TestQAINANumberOfAnInputHoldsNoDieAndNoReading(t *testing.T) {
	roll := `{ "roll": "2d6", "as": "papa" },`
	for what, bad := range map[string]string{"a die": "1d6", "a reading": "max($papa)"} {
		qainRefuses(t, []qainForm{
			{name: what + " in a budget", field: "budget", steps: roll + qainSeveral(`"budget": "`+bad+`",
				"options": [ { "as": "oscar", "name": "Oscar", "cost": "1" } ]`)},
			{name: what + " in a cost", field: "cost", steps: roll + qainSeveral(`"budget": "1",
				"options": [ { "as": "oscar", "name": "Oscar", "cost": "`+bad+`" } ]`)},
			{name: what + " in at_least", field: "at_least", steps: roll + qainNumber(`"at_least": "`+bad+`", "at_most": "9", "none": 0`)},
			{name: what + " in at_most", field: "at_most", steps: roll + qainNumber(`"at_least": "0", "at_most": "`+bad+`", "none": 0`)},
		})
	}
	qainLoads(t, []qainForm{{name: "a bound number in each", steps: roll +
		qainSeveral(`"budget": "$papa", "options": [ { "as": "oscar", "name": "Oscar", "cost": "$papa" } ]`) + `,` +
		qainNumber(`"at_least": "$papa", "at_most": "$papa + 1", "none": 0`)}})
}

// VTT-1440
func TestQAINANoneStandsExactlyWhereNothingMayBeOffered(t *testing.T) {
	cond := `{ "label": "papa", "name": "Papa", ` + qainIf + ` }`
	free := `{ "label": "tango", "name": "Tango" }`
	ruling := func(rest string) string {
		return `{ "input": "ruling", "ask": "dm", "question": "So?", "as": "mike", ` + rest + ` }`
	}
	qainRefuses(t, []qainForm{
		{name: "one, every option conditional, no none", field: "none", steps: qainOne(`"as": "mike", "options": [` + cond + `]`)},
		{name: "one, a free option, a none", field: "none", steps: qainOne(`"as": "mike", "none": "zulu", "options": [` + cond + `,` + free + `]`)},
		{name: "ruling, every option conditional, no none", field: "none", steps: ruling(`"options": [` + cond + `]`)},
		{name: "ruling, a free option, a none", field: "none", steps: ruling(`"none": "zulu", "options": [` + cond + `,` + free + `]`)},
		{name: "one, an empty none", field: "none", steps: qainOne(`"as": "mike", "none": "", "options": [` + cond + `]`)},
		{name: "one, a number for a none", field: "none", steps: qainOne(`"as": "mike", "none": 0, "options": [` + cond + `]`)},
		{name: "number, a bound read, no none", field: "none", steps: qainNumber(`"at_least": "0", "at_most": "#caster.kilo"`)},
		{name: "number, the low bound read, no none", field: "none", steps: qainNumber(`"at_least": "#caster.kilo", "at_most": "9"`)},
		{name: "number, a word for a none", field: "none", steps: qainNumber(`"at_least": "0", "at_most": "#caster.kilo", "none": "zulu"`)},
		{name: "number, a fraction for a none", field: "none", steps: qainNumber(`"at_least": "0", "at_most": "#caster.kilo", "none": 1.5`)},
		{name: "number, a sum of integers, a none", field: "none", steps: qainNumber(`"at_least": "0", "at_most": "1 + 1", "none": 1`)},
		{name: "number, two integers with nothing between", field: "at_", steps: qainNumber(`"at_least": "3", "at_most": "2"`)},
		{name: "number, no low bound", field: "at_least", steps: qainNumber(`"at_most": "2"`)},
		{name: "number, no high bound", field: "at_most", steps: qainNumber(`"at_least": "2"`)},
	})
}

// VTT-1440
func TestQAINATargetInputOutsideTheFormIsRefused(t *testing.T) {
	qainRefuses(t, []qainForm{
		{name: "no range", field: "range", steps: qainTarget(`"among": "any"`)},
		{name: "a range below zero", field: "range", steps: qainTarget(`"range": -1, "among": "any"`)},
		{name: "a fraction", field: "range", steps: qainTarget(`"range": 1.5, "among": "any"`)},
		{name: "an expression", field: "range", steps: qainTarget(`"range": "1 + 1", "among": "any"`)},
		{name: "the caster's value", field: "range", steps: qainTarget(`"range": "@caster.golf", "among": "any"`)},
		{name: "an item's value with no item", field: "range", steps: qainTarget(`"range": "@item.hotel", "among": "any"`)},
		{name: "a value the item lacks", field: "range", extra: qainItem, steps: qainTarget(`"range": "@item.golf", "among": "any"`)},
		{name: "no among", field: "among", steps: qainTarget(`"range": 1`)},
		{name: "another among", field: "among", steps: qainTarget(`"range": 1, "among": "all"`)},
		{name: "aim_at without the rule", field: "aim_at", steps: qainTarget(`"range": 1, "among": "any", "aim_at": ["enemy"]`)},
		{name: "an empty aim_at without the rule", field: "aim_at", steps: qainTarget(`"range": 1, "among": "any", "aim_at": []`)},
		{name: "no aim_at under the rule", sorted: true, extra: qainAimAt, field: "aim_at", steps: qainTarget(`"range": 1, "among": "any"`)},
		{name: "an empty aim_at under the rule", sorted: true, extra: qainAimAt, field: "aim_at",
			steps: qainTarget(`"range": 1, "among": "any", "aim_at": []`)},
		{name: "another relation", sorted: true, extra: qainAimAt, field: "aim_at",
			steps: qainTarget(`"range": 1, "among": "any", "aim_at": ["stranger"]`)},
		{name: "a relation twice", sorted: true, extra: qainAimAt, field: "aim_at",
			steps: qainTarget(`"range": 1, "among": "any", "aim_at": ["enemy", "enemy"]`)},
	})
}

// VTT-1471
func TestQAINAReadOfTheWrongSortDoesNotLoad(t *testing.T) {
	branch := func(name string, arms ...string) string {
		out := []string{}
		for _, a := range arms {
			out = append(out, `"`+a+`": []`)
		}
		return `,{ "branch": "` + name + `", "arms": { ` + strings.Join(out, ", ") + ` } }`
	}
	let := `,{ "let": "$mike", "as": "november" }`
	one := qainOne(qainOneTwo + `, "as": "mike"`)
	number := qainNumber(`"at_least": "0", "at_most": "3"`)
	target := qainTarget(`"range": 1, "among": "any"`)
	several := qainSeveral(`"budget": "1", "options": [ { "as": "mike", "name": "Papa", "cost": "1" } ]`)
	chosen := `,{ "each": "chosen", "from": "mike", "steps": [ ` + qainFoxed + ` ] }`
	conditional := qainOne(`"as": "mike", "none": "zulu", "options": [ { "label": "papa", "name": "Papa", ` + qainIf + ` } ]`)
	qainLoads(t, []qainForm{
		{name: "one by a branch", steps: one + branch("mike", "papa", "tango")},
		{name: "one's none by a branch", steps: conditional + branch("mike", "papa", "zulu")},
		{name: "ruling by a branch", steps: qainRuling + branch("mike", "papa", "tango")},
		{name: "several by a branch", steps: several + branch("mike", "chosen", "left")},
		{name: "number by a let", steps: number + let},
		{name: "number by a compare", steps: number + `,{ "compare": "mike", "is": "equal", "against": "1", "then": "a", "else": "b", "as": "oscar" }`},
		{name: "number by bands", steps: number + `,{ "bands": [ { "up_to": 1, "label": "a" }, { "label": "b" } ], "of": "mike", "as": "oscar" }`},
		{name: "target by a chosen lap", steps: target + chosen},
		{name: "a chosen lap inside a lap", steps: target + `,` + qainLap(chosen[1:])},
	})
	qainRefuses(t, []qainForm{
		{name: "text by a let", field: "mike", steps: qainText + let},
		{name: "text by a branch", field: "mike", steps: qainText + branch("mike", "papa")},
		{name: "text by a chosen lap", field: "mike", steps: qainText + chosen},
		{name: "text by a compare", field: "mike", steps: qainText + `,{ "compare": "mike", "is": "equal", "against": "1", "then": "a", "else": "b", "as": "oscar" }`},
		{name: "one by a let", field: "mike", steps: one + let},
		{name: "one by a chosen lap", field: "mike", steps: one + chosen},
		{name: "one's none left out of a branch", field: "zulu", steps: conditional + branch("mike", "papa")},
		{name: "a none never bound in a branch", field: "zulu", steps: one + branch("mike", "papa", "tango", "zulu")},
		{name: "several with an arm missing", field: "left", steps: several + branch("mike", "chosen")},
		{name: "number by a branch", field: "mike", steps: number + branch("mike", "papa")},
		{name: "number as an outcome's from", field: "mike", steps: qainLap(number + `,
			{ "compare": "mike", "is": "equal", "against": "1", "then": "a", "else": "b", "as": "oscar" },
			{ "outcome": "oscar", "from": "mike" }`)},
		{name: "number by a reading", field: "mike", steps: number + `,{ "let": "max($mike)", "as": "november" }`},
		{name: "number by a chosen lap", field: "mike", steps: number + chosen},
		{name: "target by a let", field: "mike", steps: target + let},
		{name: "target by a branch", field: "mike", steps: target + branch("mike", "papa")},
		{name: "a chosen lap of nothing bound", field: "mike", steps: chosen[1:]},
		{name: "a chosen lap with no from", field: "from", steps: target + `,{ "each": "chosen", "steps": [ ` + qainFoxed + ` ] }`},
		{name: "a chosen lap with no steps", field: "steps", steps: target + `,{ "each": "chosen", "from": "mike", "steps": [] }`},
		{name: "a from on a target lap", field: "from", steps: target + `,{ "each": "target", "from": "mike", "steps": [ ` + qainFoxed + ` ] }`},
		{name: "the target after a chosen lap", field: "target", steps: target + chosen + `,
			{ "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" }`},
		{name: "a name bound twice", field: "mike", steps: number + `,` + qainText},
		{name: "an as that is no name", field: "as", steps: strings.Replace(qainText, `"mike"`, `"1 mike"`, 1)},
	})
}

// VTT-1439
func TestQAINAStepOfNoWordIsRefused(t *testing.T) {
	qainRefuses(t, []qainForm{
		{name: "no word", field: "procedure[1]", steps: qainText + `,{ "ask": "caster", "question": "So?", "as": "papa" }`},
		{name: "an empty step", field: "procedure[0]", steps: `{}`},
		{name: "a word not built", field: "opposed", steps: `{ "opposed": "1", "as": "papa" }`},
	})
}

// VTT-1440
func TestQAINAFaultInACalledInputNamesTheCallingFile(t *testing.T) {
	files := func(steps string) map[string]string {
		return qainFiles(false,
			"procedures/echo.json", `{ "id": "echo", "params": {}, "steps": [`+steps+`] }`,
			"abilities/delta.json", qainAbility("delta", "", `{ "call": "echo", "with": {} }`))
	}
	qainLoad(t, files(qainText))
	err := qainLoadErr(qainDir(t, files(strings.Replace(qainText, `"caster"`, `"target"`, 1))))
	if err == nil {
		t.Fatal("a target asked outside a lap, through a call, loads")
	}
	for _, w := range []string{"delta.json", "call(echo)", "ask"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("refusal %q does not name %q", err, w)
		}
	}
}
