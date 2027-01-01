package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const qaAimShipped = "../../../rulesets"

var qaAimIDs = []string{"fists", "chair-swing", "sober-up", "splash-of-water", "mug-volley", "barge", "tackle"}

// qaAimCopy copies the shipped tavern-brawl, less its goldens, to a temp dir.
func qaAimCopy(t *testing.T) string {
	t.Helper()
	src := filepath.Join(qaAimShipped, "tavern-brawl")
	dst := filepath.Join(t.TempDir(), "tavern-brawl")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "goldens" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), raw, 0o644)
	})
	if err != nil {
		t.Fatalf("copy ruleset: %v", err)
	}
	return dst
}

func qaAimEdit(t *testing.T, path string, edit func(doc map[string]any)) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc := map[string]any{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	edit(doc)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func qaAimAbility(dir, id string) string {
	return filepath.Join(dir, "abilities", id+".json")
}

func qaAimSetList(t *testing.T, dir, id string, list ...string) {
	t.Helper()
	qaAimEdit(t, qaAimAbility(dir, id), func(doc map[string]any) {
		doc["aim_at"] = list
	})
}

// qaAimUnsorted is the copy with no aim_by_team and no aim_at anywhere.
func qaAimUnsorted(t *testing.T) string {
	t.Helper()
	dir := qaAimCopy(t)
	qaAimEdit(t, filepath.Join(dir, "ruleset.json"), func(doc map[string]any) {
		delete(doc, "aim_by_team")
	})
	for _, id := range qaAimIDs {
		qaAimEdit(t, qaAimAbility(dir, id), func(doc map[string]any) {
			delete(doc, "aim_at")
		})
	}
	return dir
}

// item 1
func TestQAAimDumpWritesTheListWhenThereIsOne(t *testing.T) {
	dir := qaAimCopy(t)
	qaAimSetList(t, dir, "fists", "enemy")
	qaAimSetList(t, dir, "sober-up", "own_team", "allied")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	fists, err := conformance.DumpCompiledPower(rs.Compiled["fists"])
	if err != nil {
		t.Fatalf("dump fists: %v", err)
	}
	if !strings.Contains(string(fists), `"enemy"`) ||
		strings.Contains(string(fists), `"own_team"`) {
		t.Errorf("the dump of a list of enemy alone reads:\n%s", fists)
	}
	sober, err := conformance.DumpCompiledPower(rs.Compiled["sober-up"])
	if err != nil {
		t.Fatalf("dump sober-up: %v", err)
	}
	for _, word := range []string{`"own_team"`, `"allied"`} {
		if !strings.Contains(string(sober), word) {
			t.Errorf("the dump lacks %s:\n%s", word, sober)
		}
	}
	if strings.Contains(string(sober), `"enemy"`) {
		t.Errorf("the dump holds a word the list does not:\n%s", sober)
	}

	plain, err := rules.Load(qaAimUnsorted(t))
	if err != nil {
		t.Fatalf("load unsorted: %v", err)
	}
	out, err := conformance.DumpCompiledPower(plain.Compiled["fists"])
	if err != nil {
		t.Fatalf("dump unsorted fists: %v", err)
	}
	for _, word := range []string{"aim", "own_team", `"enemy"`} {
		if strings.Contains(string(out), word) {
			t.Errorf("the dump of an ability with no list holds %q:\n%s", word, out)
		}
	}
}
