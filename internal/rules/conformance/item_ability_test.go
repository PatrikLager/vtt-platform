package conformance_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

func itemCopy(t *testing.T, romeo map[string]int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(fixture("minimal-item"))); err != nil {
		t.Fatal(err)
	}
	for entry, v := range romeo {
		editJSON(t, filepath.Join(dir, "catalogue", entry+".json"), func(m map[string]any) {
			m["values"].(map[string]any)["romeo"] = v
		})
	}
	return dir
}

func wantRunError(t *testing.T, dir string, wants ...string) {
	t.Helper()
	err := conformance.Run(dir)
	if err == nil {
		t.Fatalf("Run passed, want an error containing %q", wants)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run = %q, want it to contain %q", err.Error(), want)
		}
	}
}

// VTT-1096 VTT-1097
func TestRunPassesARulesetWhoseAbilitiesDrawAnItemThroughReferences(t *testing.T) {
	if err := conformance.Run(fixture("minimal-item")); err != nil {
		t.Fatalf("Run(minimal-item): %v", err)
	}
}

// VTT-1096
func TestRunFailsTheSmokePassThroughTheOneEntryWhoseDieCannotBeRolled(t *testing.T) {
	wantRunError(t, itemCopy(t, map[string]int{"foxtrot": 0}),
		`ability "golf" failed to resolve against the generated fixture actor through entry "foxtrot": `+
			`rules: resolve: ability "golf" roll "dealt": rules: expr: dice sides 0 out of bounds`)
}

// VTT-1096
func TestRunNamesTheFirstEntryInByteOrderOfTwoWhoseDieCannotBeRolled(t *testing.T) {
	dir := itemCopy(t, map[string]int{"echo": 0, "foxtrot": 0})
	// Keep the repeats: map order often names echo first, so one run hides it.
	for range 32 {
		wantRunError(t, dir,
			`ability "golf" failed to resolve against the generated fixture actor through entry "echo": `)
		if t.Failed() {
			return
		}
	}
}

// VTT-1097
func TestRunFailsAGoldenWhoseReferenceResolveRefuses(t *testing.T) {
	dir := itemCopy(t, nil)
	editJSON(t, filepath.Join(dir, "goldens", "golf-hit-through-foxtrot.json"), func(m map[string]any) {
		m["reference_id"] = "r-gone"
	})
	wantRunError(t, dir, `golf-hit-through-foxtrot: unexpected error: rules: resolve: actor "caster" uses ability "golf" `+
		`through reference "r-gone", which the actor's sheet does not hold`)
}

// VTT-1097
func TestRunResolvesAGoldensUseThroughTheReferenceItNames(t *testing.T) {
	dir := itemCopy(t, nil)
	editJSON(t, filepath.Join(dir, "goldens", "juliet-through-foxtrot-reaches.json"), func(m map[string]any) {
		m["reference_id"] = "r-echo"
	})
	wantRunError(t, dir, `juliet-through-foxtrot-reaches: unexpected error: `,
		`out of range for ability "juliet" (distance 7 > range 6)`)
}

func TestTheDumpOfEachItemFixtureAbilityIsItsCompiledGoldenByteForByte(t *testing.T) {
	rs, err := rules.Load(fixture("minimal-item"))
	if err != nil {
		t.Fatal(err)
	}
	for id, cp := range rs.Compiled {
		got, err := conformance.DumpCompiledPower(cp)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(fixture("minimal-item", "goldens", "compiled", id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("DumpCompiledPower(%s):\n%s\nwant:\n%s", id, got, want)
		}
	}
}

// VTT-1349
func TestRunFailsTheSmokePassThroughAnEntryWhoseDieSitsOnABranchItsRollMisses(t *testing.T) {
	dir := itemCopy(t, map[string]int{"foxtrot": 0})
	editJSON(t, filepath.Join(dir, "procedures", "item-roll.json"), func(m map[string]any) {
		m["steps"].([]any)[1].(map[string]any)["against"] = "@target.def + 5"
	})
	wantRunError(t, dir, `ability "golf" failed to resolve against the generated fixture actor through entry "foxtrot": `+
		`rules: resolve: ability "golf" roll "dealt": rules: expr: dice sides 0 out of bounds`)
}
