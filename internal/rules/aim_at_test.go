package rules_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var everyRelation = []any{"own_team", "allied", "neutral", "enemy"}

// aimRuleset is testdata/valid saying aim_by_team, each ability listing
// every relation, then edited as edits name.
func aimRuleset(t *testing.T, edits map[string]map[string]any) string {
	t.Helper()
	all := map[string]map[string]any{
		"ruleset.json":                {"aim_by_team": true},
		"abilities/strike.json":       {"aim_at": everyRelation},
		"abilities/guard-stance.json": {"aim_at": everyRelation},
		"abilities/stand-down.json":   {"aim_at": everyRelation},
	}
	for file, fields := range edits {
		for k, v := range fields {
			all[file][k] = v
		}
	}
	return describedRuleset(t, all)
}

// stripAimAt makes the ruleset copied to dir one that does not sort aim by
// team: its manifest says nothing of it and no ability states a relation.
func stripAimAt(t *testing.T, dir string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "abilities", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(paths, filepath.Join(dir, "ruleset.json")) {
		obj := readJSONFile(t, path)
		delete(obj, "aim_at")
		delete(obj, "aim_by_team")
		writeJSONFile(t, path, obj)
	}
}

func expectAimAtRefusal(t *testing.T, dir, want string) {
	t.Helper()
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatalf("Load accepted the ruleset; want a refusal saying %q", want)
	}
	msg := err.Error()
	file := filepath.Join(dir, "abilities", "strike.json")
	if !strings.Contains(msg, file) || !strings.Contains(msg, fmt.Sprintf("field %q", "aim_at")) {
		t.Errorf("refusal %q does not name %s and field \"aim_at\"", msg, file)
	}
	if !strings.Contains(msg, want) {
		t.Errorf("refusal %q does not say %q", msg, want)
	}
}

// VTT-1315
func TestAnAbilityKeepsItsRelationsInOneOrderWhateverOrderItWroteThem(t *testing.T) {
	dir := aimRuleset(t, map[string]map[string]any{
		"abilities/strike.json":       {"aim_at": []any{"enemy", "own_team", "neutral", "allied"}},
		"abilities/guard-stance.json": {"aim_at": []any{"allied", "own_team"}},
		"abilities/stand-down.json":   {"aim_at": []any{"neutral"}},
	})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !rs.AimByTeam {
		t.Error("AimByTeam = false for a manifest saying aim_by_team true")
	}
	for id, want := range map[string][]rules.Relation{
		"strike":       {rules.OwnTeam, rules.Allied, rules.Neutral, rules.Enemy},
		"guard-stance": {rules.OwnTeam, rules.Allied},
		"stand-down":   {rules.Neutral},
	} {
		if got := rs.Compiled[id].Targeting.AimAt; !slices.Equal(got, want) {
			t.Errorf("%s's AimAt = %v, want %v", id, got, want)
		}
	}
}

// VTT-1297
func TestAnAbilityStatingNoRelationIsRefusedUnderARulesetThatSortsAimByTeam(t *testing.T) {
	const want = "must name at least one of"
	t.Run("absent", func(t *testing.T) {
		dir := aimRuleset(t, map[string]map[string]any{"abilities/strike.json": {"aim_at": nil}})
		if _, ok := readJSONFile(t, filepath.Join(dir, "abilities", "strike.json"))["aim_at"]; ok {
			t.Fatal("the fixture still states aim_at")
		}
		expectAimAtRefusal(t, dir, want)
	})
	t.Run("empty", func(t *testing.T) {
		dir := aimRuleset(t, map[string]map[string]any{"abilities/strike.json": {"aim_at": []any{}}})
		expectAimAtRefusal(t, dir, want)
	})
}

// VTT-1298
func TestAnAbilityNamingAnUnknownOrARepeatedRelationIsRefused(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		dir := aimRuleset(t, map[string]map[string]any{"abilities/strike.json": {"aim_at": []any{"enemy", "foe"}}})
		expectAimAtRefusal(t, dir, `unknown relation "foe"`)
	})
	t.Run("repeated", func(t *testing.T) {
		dir := aimRuleset(t, map[string]map[string]any{"abilities/strike.json": {"aim_at": []any{"enemy", "allied", "enemy"}}})
		expectAimAtRefusal(t, dir, `names "enemy" twice`)
	})
}

// VTT-1299
func TestAnAbilityStatingARelationIsRefusedUnderARulesetThatDoesNotSortAimByTeam(t *testing.T) {
	const want = `the ruleset's manifest does not say "aim_by_team": true`
	for name, manifest := range map[string]map[string]any{
		"says nothing": {"aim_by_team": nil},
		"says false":   {"aim_by_team": false},
	} {
		t.Run(name, func(t *testing.T) {
			for _, list := range [][]any{everyRelation, {}} {
				dir := aimRuleset(t, map[string]map[string]any{
					"ruleset.json":                manifest,
					"abilities/guard-stance.json": {"aim_at": nil},
					"abilities/stand-down.json":   {"aim_at": nil},
					"abilities/strike.json":       {"aim_at": list},
				})
				expectAimAtRefusal(t, dir, want)
			}
		})
	}
}

// VTT-1299
func TestARulesetThatDoesNotSortAimByTeamLoadsWithNoAbilityHoldingARelation(t *testing.T) {
	for name, manifest := range map[string]map[string]any{
		"says nothing": {"aim_by_team": nil},
		"says false":   {"aim_by_team": false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := describedRuleset(t, map[string]map[string]any{"ruleset.json": manifest})
			rs, err := rules.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if rs.AimByTeam {
				t.Error("AimByTeam = true for a manifest that does not say so")
			}
			for id, p := range rs.Compiled {
				if len(p.Targeting.AimAt) != 0 {
					t.Errorf("%s's AimAt = %v, want none", id, p.Targeting.AimAt)
				}
			}
		})
	}
}

func TestTheSchemasDescribeAimByTeamAndAimAt(t *testing.T) {
	node, required := schemaField(t, "ruleset.schema.json", "aim_by_team")
	if required {
		t.Error("ruleset.schema.json lists aim_by_team as required")
	}
	if node["type"] != "boolean" {
		t.Errorf("aim_by_team = %v, want a boolean", node)
	}
	node, required = schemaField(t, "ability.schema.json", "aim_at")
	if required {
		t.Error("ability.schema.json lists aim_at as required; the manifest decides, which a schema of one file cannot hold")
	}
	if node["type"] != "array" || node["minItems"] != float64(1) || node["uniqueItems"] != true {
		t.Errorf("aim_at = %v, want an array of minItems 1 and uniqueItems", node)
	}
	items, _ := node["items"].(map[string]any)
	words, _ := items["enum"].([]any)
	if !slices.Equal(words, everyRelation) {
		t.Errorf("aim_at's words = %v, want %v", words, everyRelation)
	}
}
