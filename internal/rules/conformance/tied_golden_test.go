package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const tiedGolden = `{ "name": "drained", "ability_id": "golf",
  "actors": [
    { "id": "ada", "x": 0, "y": 0, "attributes": {}, "resources": {} },
    { "id": "bo", "x": 1, "y": 0, "attributes": {}, "resources": {
      "pool": {"current": 1, "max": 9, "min": -2}, "ward": {"current": 2}, "deep": {"current": 5} } } ],
  "actor_id": "ada", "target_ids": ["bo"], "rolls": [],
  "want_events": [
    { "type": "AbilityUsed", "actor_id": "ada", "ability_id": "golf", "target_ids": ["bo"], "rolls": [], "outcome_summary": "Golf on bo" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "ward", "delta": -9, "changed": -2, "new_value": 0, "buffer_of": "pool", "reason": "ability:golf:effect" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "pool", "delta": -7, "changed": -3, "new_value": -2, "reason": "ability:golf:effect" },
    { "type": "ResourceChanged", "actor_id": "bo", "resource": "deep", "delta": -4, "new_value": 1, "spilled_from": "pool", "reason": "ability:golf:effect" } ] }`

func tiedDir(t *testing.T, golden string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tied")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prop := func(key, more string) string {
		return `{"key": "` + key + `", "type": "resource", "name": "N", "description": "D"` + more + `}`
	}
	write("ruleset.json", `{"id": "tied", "name": "Tied", "format_version": "7", "version": "1", "properties": [`+
		prop("pool", `, "buffer": "ward", "spills_into": "deep"`)+`, `+prop("ward", "")+`, `+prop("deep", "")+`]}`)
	write("guide.md", "words")
	write("abilities/golf.json", `{"id": "golf", "name": "Golf", "description": "D", "usage": "at_will",
		"targeting": {"range": 1, "max_targets": 1},
		"procedure": [ {"each": "target", "steps": [ {"effect": "resource_change", "resource": "pool", "by": "0 - 9", "on": "target"} ] } ] }`)
	write("goldens/golf.json", golden)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	dump, err := conformance.DumpCompiledPower(rs.Compiled["golf"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/golf.json", string(dump))
	return dir
}

// VTT-1495 VTT-1493
func TestAGoldenHoldsWhatAChangeCameToAndForWhichOther(t *testing.T) {
	if err := conformance.Run(tiedDir(t, tiedGolden)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, c := range map[string]struct{ old, fresh string }{
		"another change":        {`"changed": -2`, `"changed": -3`},
		"a change left out":     {`"changed": -2, `, ``},
		"no buffer named":       {`"buffer_of": "pool", `, ``},
		"no spill named":        {`"spilled_from": "pool", `, ``},
		"a minimum left out":    {`, "min": -2`, ``},
		"a tie that was no tie": {`"new_value": -2, `, `"new_value": -2, "spilled_from": "ward", `},
	} {
		if !strings.Contains(tiedGolden, c.old) {
			t.Fatalf("%s: the golden holds no %q", name, c.old)
		}
		if err := conformance.Run(tiedDir(t, strings.Replace(tiedGolden, c.old, c.fresh, 1))); err == nil || !strings.Contains(err.Error(), "ResourceChanged = ") {
			t.Errorf("%s: Run = %v, want the entry refused", name, err)
		}
	}
}
