package rules_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var qasbRulesetFiles = map[string]string{
	"ruleset.json": `{
  "id": "qasb", "name": "QASB", "format_version": "3", "version": "1",
  "properties": [
    {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number."},
    {"key": "whiskey", "type": "number", "name": "Whiskey", "description": "Listed."},
    {"key": "romeo", "type": "resource", "name": "Romeo", "description": "Spent by juliet.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "quebec", "type": "resource", "name": "Quebec", "description": "Spent twice.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "Spent by none.",
     "default_max_expr": "3", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "A form."},
    {"key": "yankee", "name": "Yankee", "description": "A form.", "properties": ["whiskey"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Both forms.",
     "forms": ["zulu", "yankee"], "copies": true},
    {"key": "kilo", "name": "Kilo", "description": "A yankee once.", "forms": ["yankee"]},
    {"key": "victor", "name": "Victor", "description": "A zulu in a state.",
     "forms": ["zulu"], "states": ["uno", "dos"]},
    {"key": "november", "name": "November", "description": "Abilities once.",
     "abilities": true},
    {"key": "papa", "name": "Papa", "description": "Abilities in copies.",
     "abilities": true, "copies": true}
  ]
}`,
	"guide.md": "# QASB\n\nA fixture.\n",
	"atoms/reach.json": `{"id": "reach", "params": [], "provides": [], "consumes": [],
  "contributes": [{"kind": "targeting", "range": 1, "max_targets": 1}]}`,
	"abilities/golf.json": `{"id": "golf", "name": "Golf",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/oscar.json": `{"id": "oscar", "name": "Oscar",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet",
  "usage": {"limited": {"resource": "romeo", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.",
  "form": "zulu"}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.",
  "form": "yankee", "values": {"whiskey": 2}}`,
}

func qasbRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range qasbRulesetFiles {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func qasbRef(entry, place string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place}
}

func qasbWantFault(t *testing.T, got *rules.SheetFault, field, key string) {
	t.Helper()
	if got == nil {
		t.Fatalf("got no fault, want field %q key %q", field, key)
	}
	if got.Field != field || got.Key != key {
		t.Fatalf("got field %q key %q (%s), want field %q key %q",
			got.Field, got.Key, got.Reason, field, key)
	}
}

func qasbWantNoFault(t *testing.T, got *rules.SheetFault) {
	t.Helper()
	if got != nil {
		t.Fatalf("got fault %+v, want none", *got)
	}
}

// VTT-1114, D9.
func TestQASBSpendFaultNamesTheFirstReferenceInByteOrder(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{
		"bravo": qasbRef("golf", "papa"),
		"alpha": qasbRef("juliet", "november"),
		"Zed":   qasbRef("oscar", "november"),
		"AAA":   qasbRef("hotel", "november"),
	}
	qasbWantFault(t, rs.SheetSpendFault(refs, nil), "references", "Zed")
	delete(refs, "Zed")
	qasbWantFault(t, rs.SheetSpendFault(refs, nil), "references", "alpha")
}

// VTT-1114, D9.
func TestQASBSpendFaultReadsReferencesBeforeResources(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{"zz-late": qasbRef("juliet", "november")}
	qasbWantFault(t, rs.SheetSpendFault(refs, []string{"quebec"}), "references", "zz-late")
}

// VTT-1114.
func TestQASBSpendFaultNamesTheFirstUnspentResourceInByteOrder(t *testing.T) {
	rs := qasbRuleset(t)
	resources := []string{"tango", "romeo", "quebec"}
	qasbWantFault(t, rs.SheetSpendFault(nil, resources), "resources", "quebec")
	if !reflect.DeepEqual(resources, []string{"tango", "romeo", "quebec"}) {
		t.Fatalf("the caller's resources were reordered: %v", resources)
	}
	refs := map[string]*vttv1.Reference{"o1": qasbRef("oscar", "papa")}
	qasbWantFault(t, rs.SheetSpendFault(refs, resources), "resources", "romeo")
}

// VTT-1114, VTT-1117, VTT-1118, D9.
func TestQASBSpendFaultCountsOnlyAPlaceThatHoldsAbilities(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{"m1": qasbRef("golf", "mike")}
	qasbWantNoFault(t, rs.SheetSpendFault(refs, nil))
	qasbWantFault(t, rs.SheetSpendFault(refs, []string{"quebec"}), "resources", "quebec")
	if got := rs.AbilitiesOf(refs); got != nil {
		t.Fatalf("AbilitiesOf = %v, want nil for an entry place", got)
	}
}

// VTT-1114.
func TestQASBSpendFaultHoldsAResourceAnyHeldAbilitySpends(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{"o1": qasbRef("oscar", "papa")}
	qasbWantNoFault(t, rs.SheetSpendFault(refs, []string{"quebec"}))
	refs = map[string]*vttv1.Reference{
		"g1": qasbRef("golf", "november"),
		"j1": qasbRef("juliet", "papa"),
		"j2": qasbRef("juliet", "papa"),
		"h1": qasbRef("hotel", "november"),
		"e1": qasbRef("echo", "mike"),
	}
	resources := []string{"tango", "romeo", "quebec"}
	qasbWantNoFault(t, rs.SheetSpendFault(refs, resources))
}

// VTT-1114.
func TestQASBSpendFaultLeavesTheOwnCounterAndAtWillAlone(t *testing.T) {
	rs := qasbRuleset(t)
	qasbWantNoFault(t, rs.SheetSpendFault(nil, []string{"tango"}))
	refs := map[string]*vttv1.Reference{"h1": qasbRef("hotel", "november")}
	qasbWantNoFault(t, rs.SheetSpendFault(refs, nil))
	qasbWantNoFault(t, rs.SheetSpendFault(nil, nil))
}

// VTT-1080, VTT-1114.
func TestQASBAMistypedAbilityIdIsAReferenceFault(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{
		"g-typo": qasbRef("golff", "november"),
		"a-fine": qasbRef("hotel", "november"),
	}
	qasbWantFault(t, rs.SheetReferenceFault(refs), "references", "g-typo")
}

// VTT-1113.
func TestQASBASecondReferenceToOneAbilityHeldOnceNamesTheLater(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{
		"h2": qasbRef("golf", "november"),
		"h1": qasbRef("golf", "november"),
	}
	qasbWantFault(t, rs.SheetReferenceFault(refs), "references", "h2")
	refs = map[string]*vttv1.Reference{
		"h2": qasbRef("golf", "papa"),
		"h1": qasbRef("golf", "papa"),
	}
	qasbWantNoFault(t, rs.SheetReferenceFault(refs))
}

// D9.
func TestQASBAbilitiesOfAnswersTheAbilityPlacesInByteOrderOnce(t *testing.T) {
	rs := qasbRuleset(t)
	refs := map[string]*vttv1.Reference{
		"r1": qasbRef("juliet", "november"),
		"r2": qasbRef("golf", "papa"),
		"r3": qasbRef("golf", "papa"),
		"r4": qasbRef("echo", "mike"),
		"r5": qasbRef("hotel", "papa"),
	}
	want := []string{"golf", "hotel", "juliet"}
	if got := rs.AbilitiesOf(refs); !reflect.DeepEqual(got, want) {
		t.Fatalf("AbilitiesOf = %v, want %v", got, want)
	}
}

// VTT-1145.
func TestQASBUseFaultRefusesAnAbilityNamedOnlyInAbilityIds(t *testing.T) {
	rs := qasbRuleset(t)
	cmd := &vttv1.UseAbility{ActorId: "u1", AbilityId: "hotel", TargetIds: []string{"u1"}}
	byIds := &vttv1.Actor{ActorId: "u1", AbilityIds: []string{"hotel"}}
	if rs.UseFault(byIds, cmd) == nil {
		t.Fatal("UseFault accepted an ability named only in ability_ids")
	}
	inEntries := &vttv1.Actor{ActorId: "u1",
		References: map[string]*vttv1.Reference{"h": qasbRef("hotel", "mike")}}
	if rs.UseFault(inEntries, cmd) == nil {
		t.Fatal("UseFault accepted an ability held in a place of entries")
	}
	byRef := &vttv1.Actor{ActorId: "u1",
		References: map[string]*vttv1.Reference{"h": qasbRef("hotel", "november")}}
	if err := rs.UseFault(byRef, cmd); err != nil {
		t.Fatalf("UseFault refused an ability held by reference: %v", err)
	}
}
