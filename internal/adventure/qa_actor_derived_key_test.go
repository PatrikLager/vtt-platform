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

// qaadCopy copies the committed directory under the repository's kind/name
// into a fresh temp directory and answers the copy's path.
func qaadCopy(t *testing.T, kind, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", kind, name)
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatalf("copy %s: %v", src, err)
	}
	return dst
}

// qaadEdit rewrites the JSON object at path through edit.
func qaadEdit(t *testing.T, path string, edit func(map[string]any)) {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a path under t.TempDir
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	edit(doc)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// qaadRuleset loads the adventure's committed ruleset with one property more,
// quebec, of the type given: derived, number or resource.
func qaadRuleset(t *testing.T, quebecType string) *rules.Ruleset {
	t.Helper()
	dir := qaadCopy(t, "rulesets", "tavern-brawl")
	qaadEdit(t, filepath.Join(dir, "ruleset.json"), func(doc map[string]any) {
		props, _ := doc["properties"].([]any)
		number := ""
		for _, p := range props {
			if m, _ := p.(map[string]any); m["type"] == rules.PropertyNumber {
				number, _ = m["key"].(string)
				break
			}
		}
		if number == "" {
			t.Fatal("fixture: the committed ruleset declares no number")
		}
		quebec := map[string]any{
			"key": "quebec", "type": quebecType,
			"name": "Quebec", "description": "A quebec.",
		}
		if quebecType == rules.PropertyDerived {
			quebec["parts"] = []any{map[string]any{
				"name": "Base", "expression": "@" + number + " + 1",
			}}
		}
		doc["properties"] = append(props, quebec)
	})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	if p := rs.Property("quebec"); p == nil || p.Type != quebecType {
		t.Fatalf("fixture: quebec is not loaded as %s: %+v", quebecType, p)
	}
	return rs
}

// qaadAdventure copies the committed adventure and sets, in its actor file
// at index nth in byte order, each given map's key quebec to its value. It
// answers the copy's path and that file's base name.
func qaadAdventure(t *testing.T, nth int, sets map[string]any) (string, string) {
	t.Helper()
	dir := qaadCopy(t, "adventures", "cellar-rats")
	listed, err := os.ReadDir(filepath.Join(dir, "actors"))
	if err != nil {
		t.Fatalf("list actors: %v", err)
	}
	if len(listed) < 2 {
		t.Fatalf("fixture: %d actor files, want two or more", len(listed))
	}
	file := listed[nth].Name()
	if len(sets) == 0 {
		return dir, file
	}
	qaadEdit(t, filepath.Join(dir, "actors", file), func(doc map[string]any) {
		for field, value := range sets {
			held, _ := doc[field].(map[string]any)
			if held == nil {
				held = map[string]any{}
			}
			held["quebec"] = value
			doc[field] = held
		}
	})
	return dir, file
}

// qaadWantRefused asserts Load refuses dir naming file, field and quebec.
func qaadWantRefused(
	t *testing.T, dir string, rs *rules.Ruleset, file, field string,
) {
	t.Helper()
	adv, err := adventure.Load(dir, rs)
	if err == nil {
		t.Fatalf("adventure.Load = nil, want a refusal of %s %s", file, field)
	}
	if adv != nil {
		t.Errorf("a refused load answered an adventure: %+v", adv)
	}
	for _, want := range []string{file, `field "` + field + `"`, "quebec"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not name %q", err, want)
		}
	}
}

var (
	qaadNumber   any = 3
	qaadResource any = map[string]any{"current": 1, "max": 2}
)

// VTT-1202
func TestQAADAnAdventureHoldingNoDerivedKeyLoads(t *testing.T) {
	dir, _ := qaadAdventure(t, 0, nil)
	adv, err := adventure.Load(dir, qaadRuleset(t, rules.PropertyDerived))
	if err != nil {
		t.Fatalf("adventure.Load = %v, want nil", err)
	}
	if len(adv.Actors) < 2 {
		t.Fatalf("loaded %d actors, want the committed two", len(adv.Actors))
	}
}

// VTT-1202
func TestQAADADerivedKeyUnderAttributesIsRefused(t *testing.T) {
	sets := map[string]any{"attributes": qaadNumber}
	dir, file := qaadAdventure(t, 0, sets)
	qaadWantRefused(t, dir, qaadRuleset(t, rules.PropertyDerived),
		file, "attributes")

	control := qaadRuleset(t, rules.PropertyNumber)
	if _, err := adventure.Load(dir, control); err != nil {
		t.Fatalf("quebec declared a number: Load = %v, want nil", err)
	}
}

// VTT-1202
func TestQAADADerivedKeyUnderResourcesIsRefused(t *testing.T) {
	sets := map[string]any{"resources": qaadResource}
	dir, file := qaadAdventure(t, 0, sets)
	qaadWantRefused(t, dir, qaadRuleset(t, rules.PropertyDerived),
		file, "resources")

	control := qaadRuleset(t, rules.PropertyResource)
	if _, err := adventure.Load(dir, control); err != nil {
		t.Fatalf("quebec declared a resource: Load = %v, want nil", err)
	}
}

// VTT-1202
func TestQAADTheRefusalNamesTheFileThatHoldsTheDerivedKey(t *testing.T) {
	rs := qaadRuleset(t, rules.PropertyDerived)
	dir, file := qaadAdventure(t, 1, map[string]any{"attributes": qaadNumber})
	_, other := qaadAdventure(t, 0, nil)
	if file == other {
		t.Fatal("fixture: the two actor files share a name")
	}
	qaadWantRefused(t, dir, rs, file, "attributes")
	if _, err := adventure.Load(dir, rs); strings.Contains(err.Error(), other) {
		t.Errorf("refusal %q names %s, which holds no derived key", err, other)
	}

	dir, file = qaadAdventure(t, 1, map[string]any{"resources": qaadResource})
	qaadWantRefused(t, dir, rs, file, "resources")
}

// A derived key under both maps is refused under attributes.
func TestQAADADerivedKeyUnderBothMapsIsRefusedUnderAttributes(t *testing.T) {
	sets := map[string]any{"attributes": qaadNumber, "resources": qaadResource}
	dir, file := qaadAdventure(t, 0, sets)
	qaadWantRefused(t, dir, qaadRuleset(t, rules.PropertyDerived),
		file, "attributes")
}
