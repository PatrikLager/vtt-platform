package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const qartManifest = `{ "id": "qart", "name": "QART", "format_version": "7", "version": "1",
  "properties": [
    { "key": "alfa", "type": "resource", "name": "Alfa", "description": "A pool.",
      "thresholds": [], "buffer": "bravo", "spills_into": "coral" },
    { "key": "bravo", "type": "resource", "name": "Bravo", "description": "A pool.", "thresholds": [] },
    { "key": "coral", "type": "resource", "name": "Coral", "description": "A pool.",
      "thresholds": [ { "when": "#coral - 9", "apply_condition": "foxed", "remove_when_false": true } ] } ],
  "places": [ { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true } ] }`

const qartGolden = `{ "name": "g", "ability_id": "shove",
  "actors": [
    { "id": "ada", "x": 0, "y": 0 },
    { "id": "bo", "x": 1, "y": 0, "resources": {
      "alfa": { "current": 1, "max": 8, "min": -2 },
      "bravo": { "current": 2, "max": 4 },
      "coral": { "current": 9, "max": 9 } } } ],
  "actor_id": "ada", "target_ids": ["bo"], "rolls": [],
  "want_events": [
    { "type": "AbilityUsed", "actor_id": "ada", "ability_id": "shove", "target_ids": ["bo"],
      "rolls": [], "outcome_summary": "Shove on bo" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "bravo", "delta": -9, "changed": -2,
      "new_value": 0, "reason": "ability:shove:effect", "buffer_of": "alfa" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "alfa", "delta": -7, "changed": -3,
      "new_value": -2, "reason": "ability:shove:effect" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "coral", "delta": -4,
      "new_value": 5, "reason": "ability:shove:effect", "spilled_from": "alfa" },
    { "type": "ConditionApplied", "actor_id": "bo", "condition_id": "foxed",
      "source": "threshold:coral" } ] }`

func qartRun(t *testing.T, golden string) error {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("ruleset.json", qartManifest)
	write("guide.md", "# QART\n")
	write("conditions/foxed.json", `{ "id": "foxed", "name": "Foxed", "description": "A marker." }`)
	write("abilities/shove.json", `{ "id": "shove", "name": "Shove", "description": "A move.",
  "usage": "at_will", "targeting": { "range": 3, "max_targets": 1 }, "procedure": [
    { "each": "target", "steps": [
      { "effect": "resource_change", "resource": "alfa", "by": "0 - 9", "on": "target" } ] } ] }`)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	compiled, err := conformance.DumpCompiledPower(rs.Compiled["shove"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/shove.json", string(compiled))
	write("goldens/g.json", golden)
	return conformance.Run(dir)
}

// VTT-1495
func TestQARTAGoldenStatesWhatAUseDidToTiedResources(t *testing.T) {
	if err := qartRun(t, qartGolden); err != nil {
		t.Fatalf("the golden fails: %v", err)
	}
	for name, c := range map[string][2]string{
		"changed":                      {`"changed": -3`, `"changed": -4`},
		"changed of a buffer":          {`"changed": -2`, `"changed": -9`},
		"no changed where it is less":  {`"delta": -7, "changed": -3`, `"delta": -7`},
		"a changed beside the delta":   {`"delta": -4,`, `"delta": -4, "changed": -3,`},
		"changed 0":                    {`"delta": -4,`, `"delta": -4, "changed": 0,`},
		"buffer_of another":            {`"buffer_of": "alfa"`, `"buffer_of": "coral"`},
		"no buffer_of":                 {`, "buffer_of": "alfa"`, ``},
		"buffer_of where there's none": {`"delta": -4,`, `"delta": -4, "buffer_of": "alfa",`},
		"spilled_from another":         {`"spilled_from": "alfa"`, `"spilled_from": "bravo"`},
		"no spilled_from":              {`, "spilled_from": "alfa"`, ``},
		"spilled_from where it's none": {`"delta": -7,`, `"delta": -7, "spilled_from": "bravo",`},
		"another minimum":              {`"min": -2`, `"min": -1`},
		"no minimum":                   {`, "min": -2`, ``},
		"a minimum of the buffer":      {`"max": 4`, `"max": 4, "min": 1`},
	} {
		t.Run(name, func(t *testing.T) {
			bad := strings.Replace(qartGolden, c[0], c[1], 1)
			if bad == qartGolden {
				t.Fatalf("%q is not in the golden", c[0])
			}
			if err := qartRun(t, bad); err == nil {
				t.Error("the golden passes")
			} else {
				t.Log(err)
			}
		})
	}
	stated := strings.Replace(qartGolden, `"delta": -4,`, `"delta": -4, "changed": -4,`, 1)
	if err := qartRun(t, stated); err != nil {
		t.Errorf("a golden that states a whole change fails: %v", err)
	}
}
