package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const grazeAtom = `{"id": "graze", "params": [{"name": "amount", "kind": "expr"}], "provides": [],
  "consumes": ["strike"], "contributes": [{"kind": "outcome", "key": "strike", "branch": "miss",
  "effects": [{"resource_change": {"resource": "pool", "delta_expr": "{amount}"}}]}]}`

func golfWith(usage, extra string) string {
	return fmt.Sprintf(`{"id": "golf", "name": "Golf", "usage": %s, "item": {"place": "mike", "form": "zulu"},
  "compose": [{"atom": "melee-delivery", "bind": {"reach": 1}}, {"atom": "item-roll", "bind": {}},
  {"atom": "item-damage", "bind": {}}, %s]}`, usage, extra)
}

func grazing(usage, amount string) map[string]string {
	return map[string]string{"atoms/graze.json": grazeAtom, "abilities/golf.json": golfWith(usage,
		fmt.Sprintf(`{"atom": "graze", "bind": {"amount": %q}}`, amount))}
}

func smokeWith(t *testing.T, files map[string]string) error {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "minimal-v2-item"))); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return smokeTest(rs)
}

// VTT-1156
func TestTheSmokePassWalksABranchWithTheCastersResourcesAfterTheCost(t *testing.T) {
	for _, amount := range []string{"@item.romeo / (#caster.tango - 2)", "@item.romeo / (#caster.tango - 3)"} {
		t.Run(amount, func(t *testing.T) {
			if err := smokeWith(t, grazing(`{"limited": {"resource": "tango", "cost": 1}}`, amount)); err != nil {
				t.Fatalf("smokeTest = %v, want nil: a use of golf has spent one tango of two", err)
			}
		})
	}
	err := smokeWith(t, grazing(`{"limited": {"resource": "tango", "cost": 1}}`, "@item.romeo / (#caster.tango - 1)"))
	want := `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q: one tango is left after the cost", err, want)
	}
}

// VTT-1156
func TestTheSmokePassFailsABranchsOutcomeThatEvaluatesOutsideThe32BitRange(t *testing.T) {
	for _, c := range []struct{ amount, value string }{
		{"2147483648 + @item.quebec - 2", "2147483648"},
		{"0 - 2147483649 + @item.quebec - 2", "-2147483649"},
	} {
		t.Run(c.amount, func(t *testing.T) {
			err := smokeWith(t, grazing(`"at_will"`, c.amount))
			want := `ability "golf" fails through entry "echo": the miss outcome evaluates to ` + c.value +
				`, outside the 32-bit range [-2147483648, 2147483647]`
			if err == nil || err.Error() != want {
				t.Fatalf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1156
func TestTheSmokePassPassesABranchsOutcomeAtEitherEndOfThe32BitRange(t *testing.T) {
	for _, amount := range []string{"2147483647 + @item.quebec - 2", "0 - 2147483648 + @item.quebec - 2"} {
		t.Run(amount, func(t *testing.T) {
			if err := smokeWith(t, grazing(`"at_will"`, amount)); err != nil {
				t.Fatalf("smokeTest = %v, want nil", err)
			}
		})
	}
}

// VTT-1156
func TestTheSmokePassLeavesABranchsOutcomeThatReadsNoItemToResolve(t *testing.T) {
	if err := smokeWith(t, grazing(`"at_will"`, "10 / (#target.pool - 5)")); err != nil {
		t.Fatalf("smokeTest = %v, want nil: no entry is to blame for an outcome that reads no item", err)
	}
}

// VTT-1156
func TestTheSmokePassLeavesAnEffectThatReadsTheItemToResolve(t *testing.T) {
	err := smokeWith(t, map[string]string{
		"atoms/item-damage.json": `{"id": "item-damage", "params": [], "provides": [], "consumes": ["strike"],
  "contributes": [{"kind": "outcome", "key": "strike", "branch": "hit", "effects": [
  {"resource_change": {"resource": "pool", "delta_expr": "0 - (@item.quebec)d(@item.romeo)"}}]}]}`,
		"abilities/golf.json": golfWith(`"at_will"`,
			`{"atom": "soak", "bind": {"amount": "@item.romeo / (#target.pool - 5)"}}`),
	})
	if err != nil {
		t.Fatalf("smokeTest = %v, want nil: Resolve evaluates the effect after the hit lowers pool", err)
	}
}
