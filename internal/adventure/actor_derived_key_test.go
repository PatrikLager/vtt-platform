package adventure_test

import (
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func derivedKeyRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/ruleset")
	editJSONFile(t, filepath.Join(dir, "ruleset.json"), func(m map[string]any) {
		m["properties"] = append(m["properties"].([]any), map[string]any{
			"key": "uniform", "type": "derived", "name": "Uniform", "description": "A computed value.",
			"parts": []any{map[string]any{"name": "Vim", "expression": "@vim"}}})
	})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

// VTT-1202
func TestAnActorFileHoldingADerivedKeyIsRefused(t *testing.T) {
	for field, value := range map[string]any{"attributes": 2, "resources": map[string]any{"current": 1, "max": 1}} {
		t.Run(field, func(t *testing.T) {
			dir := copyFixtureDirExcluding(t, "testdata/valid")
			path := filepath.Join(dir, "actors", "brace-guard.json")
			editJSONFile(t, path, func(m map[string]any) {
				m[field].(map[string]any)["uniform"] = value
			})
			_, err := adventure.Load(dir, derivedKeyRuleset(t))
			want := `adventure: ` + path + `: field "` + field +
				`": holds derived property "uniform", which is computed and never set on a sheet`
			if err == nil || err.Error() != want {
				t.Fatalf("Load = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1202
func TestAnAdventureWhoseActorFilesHoldNoDerivedKeyLoads(t *testing.T) {
	if _, err := adventure.Load(copyFixtureDirExcluding(t, "testdata/valid"), derivedKeyRuleset(t)); err != nil {
		t.Fatalf("Load: %v", err)
	}
}
