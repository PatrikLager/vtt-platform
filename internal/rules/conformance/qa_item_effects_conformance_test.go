package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const qfxConformanceManifest = `{
  "id": "qa-items", "name": "QA Items", "format_version": "7", "version": "1",
  "properties": [{"key": "mass", "type": "number", "name": "Mass", "description": "M."}],
  "forms": [{"key": "golf", "name": "Golf", "description": "G.", "properties": ["mass"],
    "tally": {"name": "Charge", "description": "C."}}],
  "places": [
    {"key": "mike", "name": "Mike", "description": "M.", "forms": ["golf"],
      "states": ["up", "down"], "others_may_choose": true},
    {"key": "zulu", "name": "Zulu", "description": "Z.", "forms": ["golf"],
      "others_may_choose": true},
    {"key": "victor", "name": "Victor", "description": "V.", "forms": ["golf"],
      "states": ["far"], "others_may_choose": true}
  ]
}`

const qfxConformanceMoves = `
  {"effect": "change_item", "item": "used", "by": "0 - 1"},
  {"each": "target", "steps": [
    {"effect": "move_item", "item": "used", "to": "target", "place": "zulu"},
    {"effect": "change_item", "item": "used", "place": "mike", "state": "down"}
  ]},
  {"effect": "add_item", "entry": "whiskey", "place": "zulu", "tally": "#item.tally",
    "on": "caster"}`

const qfxConformanceEvents = `
  {"type": "AbilityUsed", "actor_id": "alpha", "ability_id": "tango",
    "target_ids": ["bravo"], "outcome_summary": "Tango on bravo"},
  {"type": "ReferenceChanged", "actor_id": "alpha", "reference_id": "ref",
    "place": "mike", "state": "up", "tally": 4},
  {"type": "ReferenceChanged", "actor_id": "alpha", "reference_id": "ref",
    "place": "mike", "state": "up", "tally": 3},
  {"type": "ReferenceRemoved", "actor_id": "alpha", "reference_id": "ref"},
  {"type": "ReferenceAdded", "actor_id": "bravo", "reference_id": "ref-2",
    "entry_id": "whiskey", "place": "zulu", "tally": 3},
  {"type": "ReferenceChanged", "actor_id": "bravo", "reference_id": "ref-2",
    "place": "mike", "state": "down", "tally": 3},
  {"type": "ReferenceAdded", "actor_id": "alpha", "reference_id": "whiskey",
    "entry_id": "whiskey", "place": "zulu", "tally": 3}`

// qfxConform runs a ruleset of one ability and its one golden.
func qfxConform(t *testing.T, cost int, steps, want string) error {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entry := `{"id": "%s", "name": "%s", "description": "E.", "form": "golf",
  "values": {"mass": 1}}`
	write("guide.md", "Guide.\n")
	write("ruleset.json", qfxConformanceManifest)
	write("catalogue/whiskey.json", fmt.Sprintf(entry, "whiskey", "Whiskey"))
	write("catalogue/xray.json", fmt.Sprintf(entry, "xray", "Xray"))
	write("abilities/tango.json", fmt.Sprintf(`{"id": "tango", "name": "Tango",
  "usage": {"tally": {"cost": %d}}, "item": {"place": "mike", "form": "golf"},
  "targeting": {"range": 3, "max_targets": 1}, "procedure": [%s]}`, cost, steps))
	write("goldens/tango.json", fmt.Sprintf(`{"name": "tango", "ability_id": "tango",
  "actors": [
    {"id": "alpha", "x": 0, "y": 0, "references": {
      "ref": {"entry_id": "whiskey", "place": "mike", "state": "up", "tally": 6}}},
    {"id": "bravo", "x": 1, "y": 0, "references": {
      "ref": {"entry_id": "xray", "place": "mike", "state": "up", "tally": 1}}}
  ],
  "actor_id": "alpha", "reference_id": "ref", "target_ids": ["bravo"], %s}`, want))
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	compiled, err := conformance.DumpCompiledPower(rs.Compiled["tango"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/tango.json", string(compiled))
	return conformance.Run(dir)
}

func qfxEvents(events string) string { return `"want_events": [` + events + `]` }

// VTT-1500
func TestQAItemEffectsAGoldenHoldsTheThreeReferenceEvents(t *testing.T) {
	if err := qfxConform(t, 2, qfxConformanceMoves, qfxEvents(qfxConformanceEvents)); err != nil {
		t.Errorf("Run: %v", err)
	}
}

// VTT-1500
func TestQAItemEffectsAGoldenThatMisstatesAReferenceEventFails(t *testing.T) {
	removed := `
  {"type": "ReferenceRemoved", "actor_id": "alpha", "reference_id": "ref"},`
	for name, c := range map[string][2]string{
		"another tally on a change":   {`"up", "tally": 4`, `"up", "tally": 5`},
		"no tally on a change":        {`"state": "up", "tally": 4`, `"state": "up"`},
		"another state on a change":   {`"down", "tally": 3`, `"up", "tally": 3`},
		"another place on a change":   {`"mike", "state": "down"`, `"zulu", "state": "down"`},
		"another id on a removal":     {`"alpha", "reference_id": "ref"},` + "\n" + `  {"type": "ReferenceAdded"`, `"alpha", "reference_id": "no"},` + "\n" + `  {"type": "ReferenceAdded"`},
		"another actor on a removal":  {`"ReferenceRemoved", "actor_id": "alpha"`, `"ReferenceRemoved", "actor_id": "bravo"`},
		"another id on an add":        {`"reference_id": "whiskey"`, `"reference_id": "whiskey-2"`},
		"another entry on an add":     {`"entry_id": "whiskey"`, `"entry_id": "xray"`},
		"another place on an add":     {`"place": "zulu"`, `"place": "mike"`},
		"a state on an add":           {`"place": "zulu", "tally"`, `"place": "zulu", "state": "up", "tally"`},
		"another tally on an add":     {`"zulu", "tally": 3`, `"zulu", "tally": 2`},
		"another actor on an add":     {`"ReferenceAdded", "actor_id": "bravo"`, `"ReferenceAdded", "actor_id": "alpha"`},
		"a removal left out":          {removed, ""},
		"a change taken for a remove": {`"ReferenceRemoved"`, `"ReferenceChanged"`},
	} {
		t.Run(name, func(t *testing.T) {
			wrong := strings.Replace(qfxConformanceEvents, c[0], c[1], 1)
			if wrong == qfxConformanceEvents {
				t.Fatalf("the golden does not hold %q", c[0])
			}
			if err := qfxConform(t, 2, qfxConformanceMoves, qfxEvents(wrong)); err == nil {
				t.Error("the golden passes")
			}
		})
	}
}

// VTT-1501
func TestQAItemEffectsTheSmokePassRunsAnAbilityWhoseChangesDoNotFit(t *testing.T) {
	const (
		change = `{"effect": "change_item", "item": "used", `
		add    = `{"effect": "add_item", "entry": "whiskey", "place": "zulu",
      "tally": "1", "on": "caster"}`
	)
	for name, c := range map[string]struct {
		steps, want string
	}{
		"more than any item has": {
			change + `"by": "0 - 5000"}`, "Whiskey does not have that much left.",
		},
		"one entry added twice": {add + "," + add, "Whiskey cannot be put there."},
		"a state of another place": {
			change + `"state": "far"}`, "Whiskey cannot be put there.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := qfxConform(t, 1, c.steps, `"want_error": "`+c.want+`"`); err != nil {
				t.Errorf("Run: %v", err)
			}
			if err := qfxConform(t, 1, c.steps, `"want_error": "Another word."`); err == nil {
				t.Error("a golden that wants another refusal passes")
			}
		})
	}
}
