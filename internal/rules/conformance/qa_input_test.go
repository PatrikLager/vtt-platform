package conformance_test

// D1 to D12 are decisions of
// docs/superpowers/plans/2026-12-31-an-ability-stops-to-ask-and-the-table-waits.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const qainManifest = `{ "id": "qain", "name": "QA input", "format_version": "6", "version": "1", SORT
  "properties": [
    { "key": "golf", "type": "number", "name": "Golf", "description": "A number." },
    { "key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.",
      "default_max_expr": "20", "thresholds": [] } ],
  "places": [ { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true } ] }`

// qainRun writes a ruleset of one ability, pins its compiled form as loaded, and
// runs it.
func qainRun(t *testing.T, sorted bool, steps string, goldens ...string) error {
	t.Helper()
	sort, aim := "", ""
	if sorted {
		sort, aim = `"aim_by_team": true,`, `"aim_at": ["own_team", "allied", "neutral", "enemy"],`
	}
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("ruleset.json", strings.Replace(qainManifest, "SORT", sort, 1))
	write("guide.md", "# QA input\n")
	write("conditions/foxed.json", `{ "id": "foxed", "name": "Foxed", "description": "A marker." }`)
	write("abilities/delta.json", `{ "id": "delta", "name": "Delta", "description": "A move.", "usage": "at_will", `+aim+`
  "targeting": { "range": 3, "max_targets": 1 }, "procedure": [ `+steps+` ] }`)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	compiled, err := conformance.DumpCompiledPower(rs.Compiled["delta"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/delta.json", string(compiled))
	for i, g := range goldens {
		write("goldens/g"+string(rune('a'+i))+".json", g)
	}
	return conformance.Run(dir)
}

const qainActors = `"actors": [
    { "id": "ada", "x": 0, "y": 0, TEAMA "attributes": { "golf": 2 }, "resources": { "kilo": { "current": 3, "max": 20 } } },
    { "id": "bo", "x": 1, "y": 0, TEAMB "attributes": { "golf": 5 }, "resources": { "kilo": { "current": 4, "max": 20 } } },
    { "id": "cy", "x": 2, "y": 0, TEAMC "attributes": { "golf": 7 }, "resources": { "kilo": { "current": 6, "max": 20 } } } ]`

// qainGolden is one golden of ada using delta on bo; rest is its rolls, replies
// and wants.
func qainGolden(rest string) string {
	return `{ "name": "g", "ability_id": "delta", ` +
		strings.NewReplacer("TEAMA ", "", "TEAMB ", "", "TEAMC ", "").Replace(qainActors) +
		`, "actor_id": "ada", "target_ids": ["bo"], ` + rest + ` }`
}

func qainWant(rolls, summary, effects string) string {
	chosen := ""
	if strings.Contains(summary, "on cy") {
		chosen = `"chosen_target_ids": ["cy"], `
	}
	return `"want_events": [ { "type": "AbilityUsed", "actor_id": "ada", "ability_id": "delta", "target_ids": ["bo"], ` + chosen + `
    "rolls": [ ` + rolls + ` ], "outcome_summary": "` + summary + `" }` + effects + ` ]`
}

func qainKilo(actor, delta, after, reason string) string {
	return `, { "type": "ResourceChanged", "actor_id": "` + actor + `", "resource": "kilo", "delta": ` + delta +
		`, "new_value": ` + after + `, "reason": "ability:delta:` + reason + `" }`
}

const (
	qainRoll     = `{ "expression": "1d6", "results": [4], "total": 4 }`
	qainAllKinds = `{ "roll": "1d6", "as": "swing" },
  { "input": "one", "ask": "caster", "question": "Which?", "as": "way", "options": [
    { "label": "papa", "name": "Papa" }, { "label": "tango", "name": "Tango" } ] },
  { "input": "several", "ask": "caster", "question": "Spend.", "budget": "2", "options": [
    { "as": "oscar", "name": "Oscar", "cost": "1" }, { "as": "zulu", "name": "Zulu", "cost": "2" } ] },
  { "input": "number", "ask": "caster", "question": "How many?", "at_least": "0", "at_most": "3", "as": "many" },
  { "input": "target", "ask": "caster", "question": "Who?", "range": 3, "among": "others", "as": "next" },
  { "input": "ruling", "ask": "dm", "question": "So?", "as": "ruled", "options": [
    { "label": "yes", "name": "Yes" }, { "label": "no", "name": "No" } ] },
  { "input": "text", "ask": "caster", "question": "Say?", "as": "said" },
  { "branch": "way", "arms": { "papa": [ { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "caster" } ], "tango": [] } },
  { "branch": "zulu", "arms": { "chosen": [ { "effect": "resource_change", "resource": "kilo", "by": "2", "on": "caster" } ], "left": [] } },
  { "effect": "resource_change", "resource": "kilo", "by": "$many + $swing", "on": "caster" },
  { "each": "chosen", "from": "next", "steps": [ { "effect": "resource_change", "resource": "kilo", "by": "5", "on": "target" } ] },
  { "branch": "ruled", "arms": { "yes": [], "no": [ { "effect": "resource_change", "resource": "kilo", "by": "6", "on": "caster" } ] } }`
	qainAllReplies = `{ "option": "papa" }, { "options": ["zulu"] }, { "number": 3 }, { "target_id": "cy" }, { "option": "no" }, { "text": "x" }`
)

// On goldens that hold replies; D11.
func TestQAINAGoldenRepliesInEachKind(t *testing.T) {
	effects := qainKilo("ada", "1", "4", "papa") + qainKilo("ada", "2", "6", "chosen") +
		qainKilo("ada", "7", "13", "effect") + qainKilo("cy", "5", "11", "effect") + qainKilo("ada", "6", "19", "no")
	golden := func(replies, effects string) string {
		return qainGolden(`"rolls": [ { "results": [4] } ], "replies": [ ` + replies + ` ], ` +
			qainWant(qainRoll, "Delta on bo; Delta on cy", effects))
	}
	if err := qainRun(t, false, qainAllKinds, golden(qainAllReplies, effects)); err != nil {
		t.Errorf("a golden of every kind of reply fails: %v", err)
	}
	none := `{ "option": "tango" }, { "options": [] }, { "number": 0 }, { "target_id": "cy" }, { "option": "yes" }, { "text": "x" }`
	if err := qainRun(t, false, qainAllKinds,
		golden(none, qainKilo("ada", "4", "7", "effect")+qainKilo("cy", "5", "11", "effect"))); err != nil {
		t.Errorf("a golden of the other replies fails: %v", err)
	}
	for name, g := range map[string]string{
		"an effect the reply does not give": golden(strings.Replace(qainAllReplies, "papa", "tango", 1), effects),
		"a reply too few":                   golden(strings.Replace(qainAllReplies, `, { "text": "x" }`, "", 1), effects),
		"no reply at all":                   golden("", effects),
		"a reply too many":                  golden(qainAllReplies+`, { "text": "y" }`, effects),
		"a reply the question refuses":      golden(strings.Replace(qainAllReplies, "3", "4", 1), effects),
		"a reply of another kind":           golden(strings.Replace(qainAllReplies, `"option": "no"`, `"number": 1`, 1), effects),
	} {
		t.Run(name, func(t *testing.T) {
			err := qainRun(t, false, qainAllKinds, g)
			if err == nil {
				t.Fatal("conformance passes")
			}
			t.Log(err)
			if !strings.Contains(err.Error(), "ga.json") && !strings.Contains(err.Error(), `"g"`) {
				t.Errorf("the failure does not name the golden: %v", err)
			}
		})
	}
}

// D11: what the last reply answers may be its refusal.
func TestQAINAGoldenMayEndInARefusedReply(t *testing.T) {
	steps := `{ "input": "number", "ask": "caster", "question": "How many?", "at_least": "0", "at_most": "3", "as": "many" },
		{ "effect": "resource_change", "resource": "kilo", "by": "$many", "on": "caster" }`
	good := qainGolden(`"rolls": [], "replies": [ { "number": 3 } ], ` + qainWant("", "Delta on bo", qainKilo("ada", "3", "6", "effect")))
	refused := func(n, words string) string {
		return qainGolden(`"rolls": [], "replies": [ { "number": ` + n + ` } ], "want_error": "` + words + `"`)
	}
	if err := qainRun(t, false, steps, good, refused("4", "Choose a number from 0 to 3.")); err != nil {
		t.Errorf("a golden of a refused reply fails: %v", err)
	}
	if qainRun(t, false, steps, good, refused("3", "Choose a number from 0 to 3.")) == nil {
		t.Error("a golden wanting a refusal passes on a reply that is taken")
	}
	if qainRun(t, false, steps, good, refused("4", "Write something.")) == nil {
		t.Error("a golden passes on other words than it wants")
	}
}

// On team and stances.
func TestQAINAGoldenHoldsTeamsAndStances(t *testing.T) {
	steps := `{ "input": "target", "ask": "caster", "question": "Who?", "range": 3, "among": "others", "aim_at": ["enemy"], "as": "next" },
		{ "each": "chosen", "from": "next", "steps": [ { "effect": "resource_change", "resource": "kilo", "by": "5", "on": "target" } ] }`
	golden := func(stance, rest string) string {
		return `{ "name": "g", "ability_id": "delta", ` +
			strings.NewReplacer("TEAMA", `"team": "crew",`, "TEAMB", `"team": "crew",`, "TEAMC", `"team": "rivals",`).Replace(qainActors) +
			`, "stances": [ { "team": "crew", "toward": "rivals", "is": "` + stance + `" } ],
			"actor_id": "ada", "target_ids": ["bo"], "rolls": [], ` + rest + ` }`
	}
	struck := `"replies": [ { "target_id": "cy" } ], ` + qainWant("", "Delta on bo; Delta on cy", qainKilo("cy", "5", "11", "effect"))
	if err := qainRun(t, true, steps, golden("enemy", struck)); err != nil {
		t.Errorf("a golden that replies with an enemy fails: %v", err)
	}
	if qainRun(t, true, steps, golden("allied", struck)) == nil {
		t.Error("the golden passes though the stance is another")
	}
	silent := qainWant("", "Delta on bo", "")
	if err := qainRun(t, true, steps, golden("allied", silent)); err != nil {
		t.Errorf("a golden with nobody to choose fails: %v", err)
	}
}

// VTT-1457
func TestQAINTheSmokePassRunsWhatFollowsEveryOption(t *testing.T) {
	bad := `{ "each": "count", "times": "2", "ceiling": 1, "steps": [ { "effect": "apply_condition", "condition": "foxed", "on": "caster" } ] }`
	option := func(label string) string { return `{ "label": "` + label + `", "name": "N" }` }
	one := `{ "input": "one", "ask": "caster", "question": "Which?", "as": "way", "options": [ ` +
		option("papa") + `,` + option("tango") + `,` + option("oscar") + ` ] }`
	arms := func(at string) string {
		out := []string{}
		for _, l := range []string{"papa", "tango", "oscar"} {
			body := ""
			if l == at {
				body = bad
			}
			out = append(out, `"`+l+`": [ `+body+` ]`)
		}
		return `, { "branch": "way", "arms": { ` + strings.Join(out, ", ") + ` } }`
	}
	golden := func(label string) string {
		return qainGolden(`"rolls": [], "replies": [ { "option": "` + label + `" } ], ` + qainWant("", "Delta on bo", ""))
	}
	if err := qainRun(t, false, one+arms(""), golden("papa")); err != nil {
		t.Errorf("the ruleset with no fault fails: %v", err)
	}
	for _, at := range []string{"papa", "tango", "oscar"} {
		taken := "papa"
		if at == "papa" {
			taken = "tango"
		}
		err := qainRun(t, false, one+arms(at), golden(taken))
		if err == nil {
			t.Errorf("a fault behind %q, which no golden takes, passes", at)
		} else if !strings.Contains(err.Error(), "delta") || !strings.Contains(err.Error(), "each count") {
			t.Errorf("the failure does not name the fault: %v", err)
		}
	}
}

// VTT-1457 D11: "A chosen target is the fixture's target", and a choice left is
// run as one made.
func TestQAINTheSmokePassEntersWhatItsFixtureWouldNotBeOffered(t *testing.T) {
	fault := func(ceiling string) string {
		return `{ "each": "count", "times": "2", "ceiling": ` + ceiling + `, "steps": [ { "effect": "apply_condition", "condition": "foxed", "on": "caster" } ] }`
	}
	target := func(aim, rest string) string {
		return `{ "input": "target", "ask": "caster", "question": "Who?", "range": 0, "among": "others", ` + aim + ` "as": "next" },
			{ "each": "chosen", "from": "next", "steps": [ ` + rest + ` ] }`
	}
	silent := qainGolden(`"rolls": [], ` + qainWant("", "Delta on bo", ""))
	several := func(rest string) string {
		return `{ "input": "several", "ask": "caster", "question": "Spend.", "budget": "0", "options": [
			{ "as": "papa", "name": "Papa", "cost": "9" } ] },
			{ "branch": "papa", "arms": { "chosen": [ ` + rest + ` ], "left": [] } }`
	}
	number := func(ceiling string) string {
		return `{ "input": "number", "ask": "caster", "question": "How many?", "at_least": "0", "at_most": "@caster.golf * 0 + 3", "none": 0, "as": "many" },
			{ "each": "count", "times": "$many", "ceiling": ` + ceiling + `, "steps": [ { "effect": "remove_condition", "condition": "foxed", "on": "caster" } ] }`
	}
	reply := func(r string) string {
		return qainGolden(`"rolls": [], "replies": [ ` + r + ` ], ` + qainWant("", "Delta on bo", ""))
	}
	for name, tc := range map[string]struct {
		sorted      bool
		good, fault string
		golden      string
	}{
		"a chosen target out of reach":    {false, target("", fault("2")), target("", fault("1")), silent},
		"a chosen target of no team":      {true, target(`"aim_at": ["enemy"],`, fault("2")), target(`"aim_at": ["enemy"],`, fault("1")), silent},
		"a choice dearer than its budget": {false, several(fault("2")), several(fault("1")), reply(`{ "options": [] }`)},
		"a number's high end":             {false, number("3"), number("2"), reply(`{ "number": 0 }`)},
	} {
		t.Run(name, func(t *testing.T) {
			if err := qainRun(t, tc.sorted, tc.good, tc.golden); err != nil {
				t.Errorf("the ruleset with no fault fails: %v", err)
			}
			if err := qainRun(t, tc.sorted, tc.fault, tc.golden); err == nil {
				t.Error("the fault passes")
			} else if !strings.Contains(err.Error(), "each count") {
				t.Errorf("the failure is another: %v", err)
			}
		})
	}
}
