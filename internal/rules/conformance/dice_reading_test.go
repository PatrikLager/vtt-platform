package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const shippedBrawl = "../../../rulesets/tavern-brawl"

// brawlWith is a copy of the shipped tavern-brawl whose golden of a soaking
// volley has old written as fresh.
func brawlWith(t *testing.T, old, fresh string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(shippedBrawl)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "goldens", "mug-volley-soaked.json")
	golden, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(golden), old) != 1 {
		t.Fatalf("the golden holds %q %d times, want once", old, strings.Count(string(golden), old))
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(golden), old, fresh, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// VTT-1399
func TestTheShippedPoolAbilityCountsItsDice(t *testing.T) {
	if err := conformance.Run(shippedBrawl); err != nil {
		t.Fatalf("the shipped ruleset: %v", err)
	}
	const reading = `"readings": [{ "expression": "count($thrown where face at_least 5)", "value": 2 }]`
	for name, c := range map[string]struct{ old, fresh, want string }{
		"another value of the reading": {`"value": 2 }]`, `"value": 3 }]`,
			"AbilityUsed.Rolls[0].Readings = [{Expression:count($thrown where face at_least 5) Value:2}]"},
		"no reading": {reading, `"readings": []`,
			"AbilityUsed.Rolls[0].Readings = [{Expression:count($thrown where face at_least 5) Value:2}], want []"},
		"another reading": {"face at_least 5)\", \"value\"", "face at_least 6)\", \"value\"",
			"AbilityUsed.Rolls[0].Readings"},
		"another change of drink": {`"delta": 2, "new_value": 2`, `"delta": 3, "new_value": 3`,
			"ResourceChanged"},
	} {
		err := conformance.Run(brawlWith(t, c.old, c.fresh))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "mug-volley-soaked") {
			t.Errorf("%s: Run = %v, want a refusal of mug-volley-soaked holding %q", name, err, c.want)
		}
	}
}
