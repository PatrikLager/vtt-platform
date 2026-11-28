package adventure_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// abilityReferenceRuleset is referenceRuleset with a resource tango, a place
// november holding abilities, and abilities india, which spends tango, and
// hotel, which spends nothing.
func abilityReferenceRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/ruleset")
	editJSONFile(t, filepath.Join(dir, "ruleset.json"), func(m map[string]any) {
		m["properties"] = append(m["properties"].([]any), map[string]any{"key": "tango", "type": "resource",
			"name": "Tango", "description": "What india spends.", "thresholds": []any{}})
		m["forms"] = []any{map[string]any{"key": "yankee", "name": "Yankee", "description": "An invented form."}}
		m["places"] = []any{
			map[string]any{"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": []any{"yankee"}},
			map[string]any{"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true},
		}
	})
	if err := os.MkdirAll(filepath.Join(dir, "catalogue"), 0o755); err != nil {
		t.Fatal(err)
	}
	delta := `{"id": "delta", "name": "Delta", "description": "An invented entry.", "form": "yankee"}`
	if err := os.WriteFile(filepath.Join(dir, "catalogue", "delta.json"), []byte(delta), 0o644); err != nil {
		t.Fatal(err)
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	rs.Compiled["india"] = &rules.CompiledPower{ID: "india", Usage: rules.Usage{Limited: &rules.LimitedUsage{Resource: "tango", Cost: 1}}}
	rs.Compiled["hotel"] = &rules.CompiledPower{ID: "hotel", Usage: rules.Usage{AtWill: true}}
	return rs
}

// braceGuardHolding is testdata/valid with its brace guard holding focus and
// tango when tango is set, attributes and refs as written, and the rest of
// its file as rest; and the brace guard's file.
func braceGuardHolding(t *testing.T, attributes string, tango bool, refs, rest string) (dir, path string) {
	t.Helper()
	resources := `{"focus": {"current": 10, "max": 10}}`
	if tango {
		resources = `{"focus": {"current": 10, "max": 10}, "tango": {"current": 0, "max": 2}}`
	}
	dir = copyFixtureDirExcluding(t, "testdata/valid")
	path = filepath.Join(dir, "actors", "brace-guard.json")
	body := `{"actor_id": "brace-guard", "name": "Brace Guard", "kind": "non_party", "attributes": ` + attributes +
		`, "resources": ` + resources + `, "references": ` + refs + rest + `}`
	if !json.Valid([]byte(body)) {
		t.Fatalf("test input is not JSON: %s", body)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

const holdsIndia = `{"r-india": {"entry_id": "india", "place": "november"}}`

func loadRefused(t *testing.T, dir string, rs *rules.Ruleset, want string) {
	t.Helper()
	if _, err := adventure.Load(dir, rs); err == nil || err.Error() != want {
		t.Fatalf("Load = %v, want %q", err, want)
	}
}

// VTT-1117
func TestAnActorFileHoldingByReferenceALimitedAbilityWithoutItsResourceIsRefused(t *testing.T) {
	dir, path := braceGuardHolding(t, braceGuardFits, false, holdsIndia, ``)
	loadRefused(t, dir, abilityReferenceRuleset(t), `adventure: `+path+`: field "references": `+
		`reference "r-india" names ability "india", which spends resource "tango" the sheet does not hold`)
}

// VTT-1117
func TestAnActorFileHoldingAResourceNoAbilityItHoldsByReferenceSpendsIsRefused(t *testing.T) {
	for name, refs := range map[string]string{
		"an ability that spends nothing": `{"r-hotel": {"entry_id": "hotel", "place": "november"}}`,
		"an entry":                       `{"r-delta": {"entry_id": "delta", "place": "kilo"}}`,
		"nothing":                        `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir, path := braceGuardHolding(t, braceGuardFits, true, refs, ``)
			loadRefused(t, dir, abilityReferenceRuleset(t),
				`adventure: `+path+`: field "resources": holds resource "tango", which no ability the sheet holds spends`)
		})
	}
}

// VTT-1117
func TestAnActorFileHoldingByReferenceALimitedAbilityBesideItsResourceLoads(t *testing.T) {
	dir, _ := braceGuardHolding(t, braceGuardFits, true,
		`{"r-india": {"entry_id": "india", "place": "november"}, "r-hotel": {"entry_id": "hotel", "place": "november"}}`, ``)
	if _, err := adventure.Load(dir, abilityReferenceRuleset(t)); err != nil {
		t.Fatalf("an actor holding india beside tango was refused: %v", err)
	}
}

// VTT-1115 VTT-1116 VTT-1117 VTT-1073
func TestAnActorFilesReferencesAreReadInD9sOrder(t *testing.T) {
	for _, c := range []struct {
		name, attributes, refs string
		field, reason          string
	}{
		{"its keys before an empty reference id", `{"vim": 10, "vigor": 10, "nope": 1}`, `{"": {"entry_id": "india", "place": "november"}}`,
			"attributes", `references undeclared property "nope"`},
		{"its values before an empty reference id", `{"vim": 10, "vigor": 10, "brace": null}`, `{"": {"entry_id": "india", "place": "november"}}`,
			"attributes.brace", `must be a number, 0 included, not null`},
		{"an empty reference id before a reference written null", braceGuardFits, `{"": {"entry_id": "india", "place": "november"}, "r": null}`,
			"references", `must not hold an empty id`},
		{"an empty reference id before the spend rule", braceGuardFits, `{"": {"entry_id": "hotel", "place": "november"}}`,
			"references", `must not hold an empty id`},
		{"a reference written null before the spend rule", braceGuardFits, `{"r": null}`,
			"references", `reference "r" must be an object giving its entry_id and place, not null`},
		{"a reference naming an ability the ruleset does not hold before the spend rule", braceGuardFits,
			`{"r-india": {"entry_id": "indya", "place": "november"}}`,
			"references", `reference "r-india" names ability "indya", which the ruleset does not hold`},
		{"a second reference to an ability its place holds once before the spend rule", braceGuardFits,
			`{"r-b": {"entry_id": "hotel", "place": "november"}, "r-a": {"entry_id": "hotel", "place": "november"}}`,
			"references", `reference "r-b" names ability "hotel", which reference "r-a" holds in place "november" already, ` +
				`and that place holds an ability once`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, path := braceGuardHolding(t, c.attributes, true, c.refs, ``)
			loadRefused(t, dir, abilityReferenceRuleset(t), `adventure: `+path+`: field "`+c.field+`": `+c.reason)
		})
	}
}

func TestAnActorFileHoldingAbilityIdsIsRefusedAsAnUnknownField(t *testing.T) {
	dir, path := braceGuardHolding(t, braceGuardFits, true, holdsIndia, `, "ability_ids": ["india"]`)
	loadRefused(t, dir, abilityReferenceRuleset(t), `adventure: `+path+`: json: unknown field "ability_ids"`)
}

// VTT-1042
func TestCompileGivesAnActorHoldingAbilitiesByReferenceNoAbilityIds(t *testing.T) {
	dir, _ := braceGuardHolding(t, braceGuardFits, true, holdsIndia, ``)
	adv, err := adventure.Load(dir, abilityReferenceRuleset(t))
	if err != nil {
		t.Fatal(err)
	}
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range envs {
		a := e.GetActorAdded().GetActor()
		if a == nil {
			continue
		}
		if ids := a.GetAbilityIds(); len(ids) != 0 {
			t.Errorf("%s's ActorAdded names ability ids %q, want none", a.GetActorId(), ids)
		}
		if a.GetActorId() == "brace-guard" && a.GetReferences()["r-india"].GetEntryId() != "india" {
			t.Errorf("brace-guard's ActorAdded holds %v, want r-india naming india", a.GetReferences())
		}
	}
}
