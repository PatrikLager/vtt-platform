package conformance_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

func dumpedTargeting(t *testing.T, cp *rules.CompiledPower) map[string]any {
	t.Helper()
	b, err := conformance.DumpCompiledPower(cp)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Targeting map[string]any `json:"targeting"`
	}
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	return back.Targeting
}

// VTT-1316
func TestTheDumpOfACompiledAbilityWritesTheRelationsItMayBeAimedAt(t *testing.T) {
	rs, err := rules.Load(fixture("minimal-v2"))
	if err != nil {
		t.Fatal(err)
	}
	cp := *rs.Compiled["poke"]
	if got, ok := dumpedTargeting(t, &cp)["aim_at"]; ok {
		t.Errorf("aim_at = %v for an ability holding no relation, want the field left out", got)
	}
	cp.Targeting.AimAt = []rules.Relation{rules.OwnTeam, rules.Enemy}
	want := []any{"own_team", "enemy"}
	if got := dumpedTargeting(t, &cp)["aim_at"]; !reflect.DeepEqual(got, want) {
		t.Errorf("aim_at = %v, want %v", got, want)
	}
}
