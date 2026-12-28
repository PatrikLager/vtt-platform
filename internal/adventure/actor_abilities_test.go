package adventure_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// writeBraceGuardSheet writes brace-guard.json in a copy of testdata/valid.
func writeBraceGuardSheet(t *testing.T, attributes, rest string) string {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/valid")
	path := filepath.Join(dir, "actors", "brace-guard.json")
	body := `{"actor_id": "brace-guard", "name": "Brace Guard", "kind": "non_party",
		"team": "pack",
		"attributes": ` + attributes + `, "resources": {"focus": {"current": 10, "max": 10}}` + rest + `}`
	if !json.Valid([]byte(body)) {
		t.Fatalf("test input is not JSON: %s", body)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const braceGuardFits = `{"vim": 10, "vigor": 10, "brace": 14}`

// abilityRuleset is the fixture ruleset holding ids and a place november.
func abilityRuleset(t *testing.T, ids ...string) *rules.Ruleset {
	t.Helper()
	rs := loadFixtureRuleset(t)
	rs.Places = append(rs.Places, rules.Place{Key: "november", Name: "November", Abilities: true})
	for _, id := range ids {
		rs.Compiled[id] = &rules.CompiledPower{}
	}
	return rs
}

func inNovember(ids ...string) string {
	refs := make([]string, len(ids))
	for i, id := range ids {
		refs[i] = `"` + id + `": {"entry_id": "` + id + `", "place": "november"}`
	}
	return `, "references": {` + strings.Join(refs, ", ") + `}`
}

// VTT-1115
func TestAnActorFileNamingAnAbilityTheRulesetDoesNotHoldIsRefused(t *testing.T) {
	cases := []struct {
		name string
		ids  []string
		key  string
	}{
		{"an id the ruleset does not hold", []string{"fists", "nope"}, "nope"},
		{"the first such reference in byte order, upper case before lower", []string{"zz", "b", "B", "fists"}, "B"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := adventure.Load(writeBraceGuardSheet(t, braceGuardFits, inNovember(c.ids...)), abilityRuleset(t, "fists"))
			if err == nil {
				t.Fatal("an actor naming an ability the ruleset does not hold was loaded")
			}
			for _, want := range []string{"brace-guard.json", `field "references"`,
				`reference "` + c.key + `" names ability "` + c.key + `", which the ruleset does not hold`} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err.Error(), want)
				}
			}
		})
	}
}

// VTT-1115
func TestAnActorFilesKeysAreReadBeforeItsAbilities(t *testing.T) {
	_, err := adventure.Load(writeBraceGuardSheet(t, `{"vim": 10, "vigor": 10, "nope": 1}`, inNovember("missing")),
		abilityRuleset(t))
	if err == nil {
		t.Fatal("an actor holding an undeclared key and naming an unheld ability was loaded")
	}
	if !strings.Contains(err.Error(), `field "attributes"`) || strings.Contains(err.Error(), "missing") {
		t.Errorf("error = %q, want the key's refusal and not the ability's", err.Error())
	}
}
