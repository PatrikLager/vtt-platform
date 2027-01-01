package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

// VTT-1096
func TestQAITARulesetWhoseFormsKeepATallyConforms(t *testing.T) {
	src := filepath.Join("testdata", "minimal-item")
	dir := filepath.Join(t.TempDir(), "minimal-item")
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	edit := func(path, from, to string) int {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		n := strings.Count(string(raw), from)
		out := strings.ReplaceAll(string(raw), from, to)
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		return n
	}
	tally := `"tally": {"name": "Left", "description": "What is left."}, `
	if edit(filepath.Join(dir, "ruleset.json"), `"properties": ["quebec"`,
		tally+`"properties": ["quebec"`) != 2 {
		t.Fatal("the fixture's forms moved")
	}
	goldens, err := filepath.Glob(filepath.Join(dir, "goldens", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	edited := 0
	for _, g := range goldens {
		edited += edit(g, `"place":`, `"tally": 0, "place":`)
	}
	if edited == 0 {
		t.Fatal("no golden holds a reference")
	}
	if err := conformance.Run(dir); err != nil {
		t.Errorf("Run: %v", err)
	}
}
