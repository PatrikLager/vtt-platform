package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure/conformance"
)

func qaitReplace(t *testing.T, path string, pairs ...string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(s, pairs[i]) != 1 {
			t.Fatalf("%s holds %q other than once", path, pairs[i])
		}
		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func qaitTree(t *testing.T, r1, r2 string) (string, string) {
	t.Helper()
	golden := strings.NewReplacer(`"state": "lima"}`, `"state": "lima"`+r1+`}`,
		`"state": "oscar"}`, `"state": "oscar"`+r2+`}`).Replace(qaarGolden(""))
	adv, rulesets := qaarTree(t, golden)
	qaitReplace(t, filepath.Join(rulesets, "qa-ar-rules", "ruleset.json"),
		`"name": "Zulu",`, `"name": "Zulu", "tally": {"name": "Left", "description": "D"},`)
	qaitReplace(t, filepath.Join(adv, "actors", "b-holder.json"),
		`"state": "lima"}`, `"state": "lima", "tally": 0}`,
		`"state": "oscar"}`, `"state": "oscar", "tally": 6}`)
	return adv, rulesets
}

// VTT-1045
func TestQAITTheDumpWritesATallyOnlyWhereThereIsOne(t *testing.T) {
	adv, rulesets := qaitTree(t, "", "")
	refs := qaarDumpedActor(t, qaarDump(t, adv, rulesets), "holder")["references"].(map[string]any)
	for id, want := range map[string]any{"r1": 0.0, "r2": 6.0} {
		if got := refs[id].(map[string]any)["tally"]; got != want {
			t.Errorf("%s dumps tally %v, want %v", id, got, want)
		}
	}
	if v, held := refs["r3"].(map[string]any)["tally"]; held {
		t.Errorf("r3 has no tally and dumps %v", v)
	}
}

// VTT-1045
func TestQAITAGoldenIsReadWithItsTallies(t *testing.T) {
	for _, c := range []struct {
		name, r1, r2 string
		ok           bool
	}{
		{"both as held", `, "tally": 0`, `, "tally": 6`, true},
		{"0 left out", "", `, "tally": 6`, false},
		{"another number", `, "tally": 0`, `, "tally": 5`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			adv, rulesets := qaitTree(t, c.r1, c.r2)
			if err := conformance.Run(adv, rulesets); (err == nil) != c.ok {
				t.Errorf("Run: %v, want a pass: %v", err, c.ok)
			}
		})
	}
}
