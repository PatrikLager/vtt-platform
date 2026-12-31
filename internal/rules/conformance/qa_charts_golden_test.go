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

const qachManifest = `{ "id": "qach", "name": "QA charts", "format_version": "6", "version": "1",
  "properties": [
    { "key": "golf", "type": "number", "name": "Golf", "description": "A number." },
    { "key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.",
      "thresholds": [] },
    { "key": "quebec", "type": "category", "ordered": true,
      "name": "Quebec", "description": "An ordered one.",
      "values": [
        { "key": "zulu", "name": "Zulu" },
        { "key": "mike", "name": "Mike" },
        { "key": "alpha", "name": "Alpha" } ] },
    { "key": "sierra", "type": "number", "per": "quebec",
      "name": "Sierra", "description": "A number per quebec." } ],
  "places": [
    { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true } ] }`

const qachChart = `{ "id": "two", "name": "Two", "description": "What it comes to.",
  "visibility": "seen",
  "keys": [ { "name": "n", "number": true }, { "name": "q", "category": "quebec" } ],
  "answer": { "word": true, "numbers": ["x"] },
  "rows": [
    { "up_to": 10, "answers": [
        { "up_to": "zulu", "word": "z1", "x": "$n" },
        { "up_to": "mike", "word": "m1", "x": "$n * 2" },
        { "word": "a1", "x": "$n * 3" } ] },
    { "answers": [ { "word": "all", "x": "$n - 10" } ] } ] }`

const qachAbility = `{ "id": "m", "name": "Em", "description": "A move.",
  "usage": "at_will", "targeting": { "range": 5, "max_targets": 3 },
  "procedure": [ { "each": "target", "steps": [
    { "roll": "1d20 + @caster.golf", "as": "r" },
    { "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" },
      "word": "w", "numbers": { "x": "v" } },
    { "outcome": "w", "from": "r" },
    { "effect": "resource_change", "resource": "kilo",
      "by": "$v + @target.sierra[~target.quebec] + @caster.sierra[~caster.quebec]",
      "on": "target" } ] } ] }`

func qachGolden(name, face, summary, lookups, delta string) string {
	if lookups != "" {
		lookups = `, "lookups": ` + lookups
	}
	return `{ "name": "` + name + `", "ability_id": "m",
  "actors": [
    { "id": "user", "x": 0, "y": 0, "attributes": { "golf": 2 },
      "categories": { "quebec": "zulu" },
      "per_value": { "sierra": { "zulu": 1000, "mike": 2000, "alpha": 3000 } } },
    { "id": "patron", "x": 1, "y": 0, "categories": { "quebec": "mike" },
      "per_value": { "sierra": { "zulu": 100, "mike": 200, "alpha": 300 } },
      "resources": { "kilo": { "current": 0, "max": 5000 } } } ],
  "actor_id": "user", "target_ids": ["patron"],
  "rolls": [ { "results": [` + face + `] } ],
  "want_events": [
    { "type": "AbilityUsed", "actor_id": "user", "ability_id": "m", "target_ids": ["patron"],
      "rolls": [ { "expression": "1d20 + @caster.golf", "results": [` + face + `], "total": ` + summary + ` } ],
      "outcome_summary": "Em on patron: ` + map[string]string{"7": "m1", "17": "all"}[summary] + `, rolled ` + summary + `"` + lookups + ` },
    { "type": "ResourceChanged", "actor_id": "patron", "resource": "kilo",
      "delta": ` + delta + `, "new_value": ` + delta + `, "reason": "ability:m:effect" } ] }`
}

const qachRefusedGolden = `{ "name": "none-held", "ability_id": "m",
  "actors": [
    { "id": "user", "x": 0, "y": 0, "attributes": { "golf": 2 },
      "categories": { "quebec": "zulu" },
      "per_value": { "sierra": { "zulu": 1000, "mike": 2000, "alpha": 3000 } } },
    { "id": "patron", "x": 1, "y": 0,
      "per_value": { "sierra": { "zulu": 100, "mike": 200, "alpha": 300 } },
      "resources": { "kilo": { "current": 0, "max": 5000 } } } ],
  "actor_id": "user", "target_ids": ["patron"],
  "rolls": [ { "results": [5] } ],
  "want_error": "quebec" }`

func qachDir(t *testing.T, goldens map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"ruleset.json":     qachManifest,
		"guide.md":         "# QA charts\n",
		"charts/two.json":  qachChart,
		"abilities/m.json": qachAbility,
	}
	for name, body := range goldens {
		files["goldens/"+name+".json"] = body
	}
	write := func(name, body string) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range files {
		write(name, body)
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	dump, err := conformance.DumpCompiledPower(rs.Compiled["m"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/m.json", string(dump))
	return dir
}

// VTT-1420
func TestQACHAGoldenIsComparedOnItsLookups(t *testing.T) {
	low := `[ { "chart": "two", "word": "m1", "numbers": { "x": 14 } } ]`
	high := `[ { "chart": "two", "word": "all", "numbers": { "x": 7 } } ]`
	truthful := map[string]string{
		"low":       qachGolden("low", "5", "7", low, "1214"),
		"high":      qachGolden("high", "15", "17", high, "1207"),
		"none-held": qachRefusedGolden,
	}
	if err := conformance.Run(qachDir(t, truthful)); err != nil {
		t.Fatalf("goldens that state what the use gives fail: %v", err)
	}
	wrong := map[string]string{
		"another word":          `[ { "chart": "two", "word": "z1", "numbers": { "x": 14 } } ]`,
		"the other answer":      high,
		"another number":        `[ { "chart": "two", "word": "m1", "numbers": { "x": 15 } } ]`,
		"another chart":         `[ { "chart": "one", "word": "m1", "numbers": { "x": 14 } } ]`,
		"a number under a name": `[ { "chart": "two", "word": "m1", "numbers": { "y": 14 } } ]`,
		"no number":             `[ { "chart": "two", "word": "m1", "numbers": {} } ]`,
		"a number too many":     `[ { "chart": "two", "word": "m1", "numbers": { "x": 14, "y": 0 } } ]`,
		"no word":               `[ { "chart": "two", "numbers": { "x": 14 } } ]`,
		"a lookup too many":     `[ { "chart": "two", "word": "m1", "numbers": { "x": 14 } }, { "chart": "two", "word": "m1", "numbers": { "x": 14 } } ]`,
		"no lookup":             `[]`,
		"lookups left out":      ``,
	}
	for name, lookups := range wrong {
		t.Run(name, func(t *testing.T) {
			err := conformance.Run(qachDir(t, map[string]string{
				"low": qachGolden("low", "5", "7", lookups, "1214"), "none-held": qachRefusedGolden,
			}))
			if err == nil {
				t.Fatal("a golden stating another answer than the use gave passes")
			}
			if !strings.Contains(err.Error(), "low") {
				t.Errorf("the failure %q does not name the golden", err)
			}
		})
	}
}

// VTT-1429
func TestQACHTheShippedRulesetsConformAndBargeIsShownForTwoAnswers(t *testing.T) {
	for _, id := range []string{"tavern-brawl", "dnd45e-minimal"} {
		if err := conformance.Run(filepath.Join("..", "..", "..", "rulesets", id)); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "rulesets", "tavern-brawl", "goldens", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]bool{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var golden struct {
			AbilityID  string `json:"ability_id"`
			WantEvents []struct {
				Lookups []struct {
					Chart, Word string
				} `json:"lookups"`
			} `json:"want_events"`
		}
		if err := json.Unmarshal(raw, &golden); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if golden.AbilityID != "barge" {
			continue
		}
		for _, e := range golden.WantEvents {
			for _, l := range e.Lookups {
				if l.Chart == "shoving" {
					words[l.Word] = true
				}
			}
		}
	}
	if len(words) < 2 {
		t.Errorf("barge's goldens show the answers %v, want two different ones", words)
	}
}
