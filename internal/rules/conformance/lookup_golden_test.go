package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const (
	sierraChart = `{
  "id": "sierra", "name": "Sierra", "description": "A chart of a number and golf.",
  "visibility": "seen",
  "keys": [ { "name": "push", "number": true }, { "name": "frame", "category": "golf" } ],
  "answer": { "word": true, "numbers": ["tally"] },
  "rows": [
    { "up_to": 9, "answers": [ { "word": "low", "tally": "0" } ] },
    { "answers": [
        { "up_to": "alfa", "word": "high", "tally": "$push - 9" },
        { "word": "mid", "tally": "1" } ] } ]
}`

	sierraPoke = `{
  "id": "poke", "name": "Poke", "usage": "at_will",
  "targeting": { "range": 1, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "roll": "1d20 + @caster.str", "as": "attack" },
      { "lookup": "sierra", "keys": { "push": "$attack", "frame": "~target.golf" },
        "word": "struck", "numbers": { "tally": "n" } },
      { "compare": "~caster.golf", "is": "at_least", "against": "bravo",
        "then": "big", "else": "small", "as": "size" },
      { "outcome": "struck", "from": "attack" },
      { "branch": "struck", "arms": {
        "high": [ { "effect": "resource_change", "resource": "pool",
                    "by": "$n + @target.romeo[~target.golf]", "on": "target" } ],
        "mid": [],
        "low": [] } }
    ] }
  ]
}`

	sierraLookups = `"lookups": [{ "chart": "sierra", "word": "high", "numbers": { "tally": 9 } }]`

	sierraHigh = `{
  "name": "poke-high",
  "ability_id": "poke",
  "actors": [
    { "id": "caster", "x": 0, "y": 0, "attributes": { "str": 3 }, "categories": { "golf": "bravo" } },
    { "id": "target", "x": 1, "y": 0, "categories": { "golf": "alfa" },
      "per_value": { "romeo": { "alfa": 2, "bravo": 5 } },
      "resources": { "pool": { "current": 0, "max": 20 } } }
  ],
  "actor_id": "caster",
  "target_ids": ["target"],
  "rolls": [{ "results": [15] }],
  "want_events": [
    { "type": "AbilityUsed", "actor_id": "caster", "ability_id": "poke", "target_ids": ["target"],
      "rolls": [{ "expression": "1d20 + @caster.str", "results": [15], "total": 18 }],
      "outcome_summary": "Poke on target: high, rolled 18",
      "compared": [{ "target_id": "target", "total": 0 }],
      ` + sierraLookups + ` },
    { "type": "ResourceChanged", "actor_id": "target", "resource": "pool", "delta": 11, "new_value": 11, "reason": "ability:poke:high" },
    { "type": "ConditionApplied", "actor_id": "target", "condition_id": "marked", "source": "threshold:pool" }
  ]
}`

	sierraCompiled = `{
  "id": "poke", "name": "Poke", "usage": { "at_will": true },
  "targeting": { "range": 1, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "roll": "1d20 + @caster.str", "as": "attack" },
      { "lookup": "sierra",
        "keys": [ { "name": "push", "number": "$attack" }, { "name": "frame", "category": "~target.golf" } ],
        "word": "struck", "numbers": { "tally": "n" } },
      { "compare": "~caster.golf", "is": "at_least", "then": "big", "else": "small", "as": "size",
        "scope": "caster", "category": "golf", "value": "bravo" },
      { "outcome": "struck", "from": "attack" },
      { "branch": "struck", "arms": {
        "low": [],
        "high": [ { "effect": "resource_change", "resource": "pool",
                    "by": "$n + @target.romeo[~target.golf]", "on": "target" } ],
        "mid": [] } }
    ] }
  ]
}`
)

// chartCopy is a copy of minimal whose poke looks chart sierra up by its roll
// and the target's golf, compares the caster's golf and reads the target's
// romeo, a number per value of golf, with one golden, of the answer high.
func chartCopy(t *testing.T) string {
	t.Helper()
	dir := formListedCopy(t, "str")
	editJSON(t, filepath.Join(dir, "ruleset.json"), func(m map[string]any) {
		m["properties"] = append(m["properties"].([]any),
			map[string]any{"key": "golf", "type": "category", "ordered": true, "name": "Golf", "description": "A category.",
				"values": []any{map[string]any{"key": "alfa", "name": "Alfa"}, map[string]any{"key": "bravo", "name": "Bravo"}}},
			map[string]any{"key": "kilo", "type": "category", "ordered": false, "name": "Kilo", "description": "A category.",
				"values": []any{map[string]any{"key": "lima", "name": "Lima"}}},
			map[string]any{"key": "romeo", "type": "number", "per": "golf", "name": "Romeo", "description": "A number per value of golf."})
	})
	for _, old := range []string{"poke-hit.json", "poke-out-of-range.json"} {
		if err := os.Remove(filepath.Join(dir, "goldens", old)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "charts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"charts/sierra.json":          sierraChart,
		"abilities/poke.json":         sierraPoke,
		"goldens/poke-high.json":      sierraHigh,
		"goldens/compiled/poke.json":  sierraCompiled,
		"procedures/strike-roll.json": "",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if text == "" {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// rewritten writes old as fresh, once, in the file of dir at name.
func rewritten(t *testing.T, dir, name, old, fresh string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(text), old) != 1 {
		t.Fatalf("%s holds %q %d times, want once", name, old, strings.Count(string(text), old))
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), old, fresh, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// VTT-1420
func TestAGoldenStatingAnotherAnswerFails(t *testing.T) {
	if err := conformance.Run(chartCopy(t)); err != nil {
		t.Fatalf("the golden stating the answer the chart gives: %v", err)
	}
	const got = "AbilityUsed.Lookups[0] = {chart:sierra word:high numbers:map[tally:9]}, want "
	for name, c := range map[string]struct{ old, fresh, want string }{
		"another word":   {`"word": "high", "numbers"`, `"word": "mid", "numbers"`, got + "{chart:sierra word:mid numbers:map[tally:9]}"},
		"another number": {`"tally": 9`, `"tally": 8`, got + "{chart:sierra word:high numbers:map[tally:8]}"},
		"another chart":  {`"chart": "sierra"`, `"chart": "tango"`, got + "{chart:tango word:high numbers:map[tally:9]}"},
		"a number the answer does not hold": {`"tally": 9`, `"tally": 9, "uniform": 0`,
			got + "{chart:sierra word:high numbers:map[tally:9 uniform:0]}"},
		"no number":   {`"numbers": { "tally": 9 }`, `"numbers": {}`, got + "{chart:sierra word:high numbers:map[]}"},
		"no lookup":   {sierraLookups, `"lookups": []`, "AbilityUsed.Lookups = [{chart:sierra word:high numbers:map[tally:9]}], want []"},
		"none listed": {",\n      " + sierraLookups, "", "AbilityUsed.Lookups = [{chart:sierra word:high numbers:map[tally:9]}], want []"},
		"a lookup twice": {sierraLookups, strings.Replace(sierraLookups, "]", `, { "chart": "sierra", "word": "high", "numbers": { "tally": 9 } }]`, 1),
			"AbilityUsed.Lookups = [{chart:sierra word:high numbers:map[tally:9]}], want [{chart:sierra word:high numbers:map[tally:9]} {chart:sierra"},
	} {
		err := conformance.Run(rewritten(t, chartCopy(t), "goldens/poke-high.json", c.old, c.fresh))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "poke-high: event[0]") {
			t.Errorf("%s: Run = %v, want a refusal of poke-high's first event holding %q", name, err, c.want)
		}
	}
}

func TestAGoldensActorHoldsACategoryAndANumberPerValue(t *testing.T) {
	for name, c := range map[string]struct{ old, fresh, want string }{
		"the target holds no category": {`"x": 1, "y": 0, "categories": { "golf": "alfa" },`, `"x": 1, "y": 0,`,
			`lookup "sierra": actor "target" has no value for category property "golf"`},
		"the target holds another": {`"categories": { "golf": "alfa" }`, `"categories": { "golf": "bravo" }`,
			`outcome_summary:"Poke on target: mid, rolled 18"`},
		"the target holds no number per value": {`"per_value": { "romeo": { "alfa": 2, "bravo": 5 } },`, "", `"romeo"`},
		"the target holds another number":      {`"alfa": 2`, `"alfa": 3`, "ResourceChanged"},
	} {
		err := conformance.Run(rewritten(t, chartCopy(t), "goldens/poke-high.json", c.old, c.fresh))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "poke-high") {
			t.Errorf("%s: Run = %v, want a refusal of poke-high holding %q", name, err, c.want)
		}
	}
}

// listedByZulu has form zulu of dir list key beside what it lists.
func listedByZulu(t *testing.T, dir, key string) string {
	t.Helper()
	editJSON(t, filepath.Join(dir, "ruleset.json"), func(m map[string]any) {
		form := m["forms"].([]any)[0].(map[string]any)
		form["properties"] = append(form["properties"].([]any), key)
	})
	return dir
}

// VTT-1066
func TestTheSmokePassReadsACategoryAndANumberPerValueOffItsFixtureActors(t *testing.T) {
	const smoke = `ability "poke" failed to resolve against the generated fixture actor: `
	const none = `, which form "zulu" lists: no sheet holds it`
	for name, c := range map[string]struct {
		dir  func() string
		want string
	}{
		"a lookup's key reads a category a form lists": {
			func() string { return listedByZulu(t, chartCopy(t), "golf") },
			smoke + `the lookup "sierra" reads category "golf" from the target` + none},
		"a compare reads a category a form lists": {
			func() string {
				dir := rewritten(t, chartCopy(t), "abilities/poke.json",
					`"compare": "~caster.golf", "is": "at_least", "against": "bravo"`,
					`"compare": "~caster.kilo", "is": "equal", "against": "lima"`)
				rewritten(t, dir, "goldens/compiled/poke.json", `"compare": "~caster.golf", "is": "at_least"`, `"compare": "~caster.kilo", "is": "equal"`)
				rewritten(t, dir, "goldens/compiled/poke.json", `"category": "golf", "value": "bravo"`, `"category": "kilo", "value": "lima"`)
				return listedByZulu(t, dir, "kilo")
			},
			smoke + `the compare "size" reads category "kilo" from the caster` + none},
		"an effect reads a number per value a form lists": {
			func() string { return listedByZulu(t, chartCopy(t), "romeo") },
			smoke + `the resource_change on "pool" reads attribute "romeo" from the target` + none},
	} {
		err := conformance.Run(c.dir())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Run = %v, want an error holding %q", name, err, c.want)
		}
	}
}

func TestACompiledGoldenHoldsALookupAndACategoryCompare(t *testing.T) {
	rs, err := rules.Load(chartCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	dump, err := conformance.DumpCompiledPower(rs.Compiled["poke"])
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(dump, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(sierraCompiled), &want); err != nil {
		t.Fatal(err)
	}
	gotText, _ := json.Marshal(got)
	wantText, _ := json.Marshal(want)
	if string(gotText) != string(wantText) {
		t.Errorf("the dump of poke:\n got  %s\n want %s", gotText, wantText)
	}
	for name, c := range map[string][2]string{
		"another chart":             {`"lookup": "sierra"`, `"lookup": "tango"`},
		"another key":               {`"number": "$attack"`, `"number": "$attack + 1"`},
		"a key read another way":    {`"category": "~target.golf"`, `"label": "~target.golf"`},
		"the keys in another order": {`{ "name": "push", "number": "$attack" }, { "name": "frame", "category": "~target.golf" }`, `{ "name": "frame", "category": "~target.golf" }, { "name": "push", "number": "$attack" }`},
		"another word":              {`"word": "struck"`, `"word": "stuck"`},
		"another number":            {`"numbers": { "tally": "n" }`, `"numbers": { "tally": "m" }`},
		"another scope":             {`"scope": "caster"`, `"scope": "target"`},
		"another category":          {`"category": "golf", "value"`, `"category": "kilo", "value"`},
		"another value":             {`"value": "bravo"`, `"value": "alfa"`},
	} {
		err := conformance.Run(rewritten(t, chartCopy(t), "goldens/compiled/poke.json", c[0], c[1]))
		if err == nil || !strings.Contains(err.Error(), "does not match the compiled power (drift)") {
			t.Errorf("%s: Run = %v, want the compiled golden refused as drift", name, err)
		}
	}
}
