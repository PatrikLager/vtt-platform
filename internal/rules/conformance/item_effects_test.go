package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const itemEffects = "testdata/minimal-item-effects"

// VTT-1096 VTT-1500 VTT-1501
func TestRunHoldsARulesetThatChangesItemsToItsGoldens(t *testing.T) {
	if err := Run(itemEffects); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ file, was, is, want string }{
		"another tally":       {"goldens/golf-spends.json", `"tally": 4`, `"tally": 3`, "tally:4}, want ReferenceChanged{actor:caster reference:r entry: place:mike state: tally:3}"},
		"no tally":            {"goldens/golf-spends.json", ",\n      \"tally\": 4", "", "tally:none}"},
		"another state":       {"goldens/golf-spends.json", `"state": "down"`, `"state": "up"`, "state:up"},
		"another id":          {"goldens/hotel-hands-over.json", `"reference_id": "r-2"`, `"reference_id": "r-3"`, "reference:r-3"},
		"another entry":       {"goldens/india-makes.json", `"entry_id": "echo",` + "\n      \"place\": \"papa\"", `"entry_id": "whiskey",` + "\n      \"place\": \"papa\"", "entry:whiskey"},
		"another event":       {"goldens/hotel-hands-over.json", `"type": "ReferenceRemoved"`, `"type": "ReferenceChanged"`, "want ReferenceChanged{"},
		"no such event":       {"goldens/golf-spends.json", `"type": "ResourceChanged"`, `"type": "ReferenceAdded"`, "ResourceChanged, want ReferenceAdded"},
		"a compiled by":       {"goldens/compiled/golf.json", `"by": "0 - 2"`, `"by": "0 - 3"`, "golf"},
		"a compiled to":       {"goldens/compiled/hotel.json", `"to": "target"`, `"to": "caster"`, "hotel"},
		"a compiled put":      {"goldens/compiled/india.json", `"tally": "2 + 1"`, `"tally": "2"`, "india"},
		"another item chosen": {"goldens/juliet-takes.json", `"reference_id": "r"` + "\n    }", `"reference_id": "x"` + "\n    }", "That is not one of the choices."},
		"a compiled noticed":  {"goldens/compiled/juliet.json", `"noticed": false`, `"noticed": true`, "juliet"},
		"a compiled sheet":    {"goldens/compiled/juliet.json", `"sheet": "target"`, `"sheet": "caster"`, "juliet"},
		"a compiled place":    {"goldens/compiled/juliet.json", `"mike"`, `"papa"`, "juliet"},
		"a compiled form":     {"goldens/compiled/juliet.json", `"zulu"`, `"xray"`, "juliet"},
		"a compiled use":      {"goldens/compiled/golf.json", `"cost": 1`, `"cost": 2`, "golf"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(itemEffects)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, c.file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), c.was) {
				t.Fatalf("%s holds no %q", c.file, c.was)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(raw), c.was, c.is, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Run(dir); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Run = %v, want it to say %q", err, c.want)
			}
		})
	}
}

// VTT-1349 VTT-1498
func TestTheSmokePassNamesTheStepThatReadsAnItemGone(t *testing.T) {
	const which = `{"let": "1", "as": "n"},
  {"compare": "n", "is": "equal", "against": "1", "then": "one", "else": "other", "as": "which"},`
	const remove, read = `{"effect": "remove_item", "item": "used"}`, `{"effect": "resource_change", "resource": "pool", "by": "#item.tally", "on": "target"}`
	gone := `{"branch": "which", "arms": {"one": [` + remove + `], "other": []}},`
	for name, steps := range map[string]string{
		"lost before, both in one":  which + gone + `{"branch": "which", "arms": {"one": [], "other": [` + remove + "," + read + `]}}`,
		"both in one arm not taken": which + `{"branch": "which", "arms": {"one": [], "other": [` + remove + "," + read + `]}}`,
		"gone before the branch":    which + remove + `,{"branch": "which", "arms": {"one": [], "other": [` + read + `]}}`,
		"after the arm taken":       which + `{"branch": "which", "arms": {"one": [` + remove + `], "other": []}},` + read,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(itemEffects)); err != nil {
				t.Fatal(err)
			}
			hotel := `{"id": "hotel", "name": "Hotel", "usage": "at_will", "item": {"place": "mike", "form": "zulu"},
  "targeting": {"range": 1, "max_targets": 1}, "procedure": [{"each": "target", "steps": [` + steps + `]}]}`
			if err := os.WriteFile(filepath.Join(dir, "abilities", "hotel.json"), []byte(hotel), 0o600); err != nil {
				t.Fatal(err)
			}
			rs, err := rules.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			want := `ability "hotel" failed to resolve against the generated fixture actor through entry "echo": ` +
				`rules: resolve: ability "hotel" resource_change on "pool": Echo is no longer there.`
			if err := smokeTest(rs); err == nil || err.Error() != want {
				t.Errorf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}
