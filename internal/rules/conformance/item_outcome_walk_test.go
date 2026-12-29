package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const golfHit = `{"roll": "(@item.quebec)d(@item.romeo)", "as": "dealt"},
  {"effect": "resource_change", "resource": "pool", "by": "$dealt", "on": "target"}`

func golfOf(usage, hit, miss, after string) string {
	return fmt.Sprintf(`{"id": "golf", "name": "Golf", "usage": %s, "item": {"place": "mike", "form": "zulu"},
  "targeting": {"range": 1, "max_targets": 1}, "procedure": [{"each": "target", "steps": [
  {"call": "item-roll", "with": {}, "as": "strike"},
  {"branch": "strike", "arms": {"hit": [%s], "miss": [%s]}}%s]}]}`, usage, hit, miss, after)
}

func poolBy(amount string) string {
	return fmt.Sprintf(`{"effect": "resource_change", "resource": "pool", "by": %q, "on": "target"}`, amount)
}

const golfThroughEcho = `ability "golf" failed to resolve against the generated fixture actor through entry "echo": ` +
	`rules: resolve: ability "golf" resource_change on "pool"`

func grazing(usage, amount string) map[string]string {
	return map[string]string{"abilities/golf.json": golfOf(usage, golfHit, poolBy(amount), "")}
}

func smokeWith(t *testing.T, files map[string]string) error {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "minimal-item"))); err != nil {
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

// VTT-1349
func TestTheSmokePassWalksABranchWithTheCastersResourcesAfterTheCost(t *testing.T) {
	for _, amount := range []string{"@item.romeo / (#caster.tango - 2)", "@item.romeo / (#caster.tango - 3)"} {
		t.Run(amount, func(t *testing.T) {
			if err := smokeWith(t, grazing(`{"limited": {"resource": "tango", "cost": 1}}`, amount)); err != nil {
				t.Fatalf("smokeTest = %v, want nil: a use of golf has spent one tango of two", err)
			}
		})
	}
	err := smokeWith(t, grazing(`{"limited": {"resource": "tango", "cost": 1}}`, "@item.romeo / (#caster.tango - 1)"))
	want := golfThroughEcho + `: rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q: one tango is left after the cost", err, want)
	}
}

// VTT-1349
func TestTheSmokePassFailsABranchsOutcomeThatEvaluatesOutsideThe32BitRange(t *testing.T) {
	for _, c := range []struct{ amount, value string }{
		{"2147483648 + @item.quebec - 2", "2147483648"},
		{"0 - 2147483649 + @item.quebec - 2", "-2147483649"},
	} {
		t.Run(c.amount, func(t *testing.T) {
			err := smokeWith(t, grazing(`"at_will"`, c.amount))
			want := golfThroughEcho + ` delta value ` + c.value +
				` is outside the int32 wire range [-2147483648, 2147483647]`
			if err == nil || err.Error() != want {
				t.Fatalf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1349
func TestTheSmokePassPassesABranchsOutcomeAtEitherEndOfThe32BitRange(t *testing.T) {
	for _, amount := range []string{"2147483647 + @item.quebec - 2", "0 - 2147483648 + @item.quebec - 2"} {
		t.Run(amount, func(t *testing.T) {
			if err := smokeWith(t, grazing(`"at_will"`, amount)); err != nil {
				t.Fatalf("smokeTest = %v, want nil", err)
			}
		})
	}
}

// VTT-1349
func TestTheSmokePassFailsAnUntakenArmThatReadsNoItem(t *testing.T) {
	err := smokeWith(t, grazing(`"at_will"`, "10 / (#target.pool - 5)"))
	want := golfThroughEcho + `: rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q", err, want)
	}
}

// VTT-1349
func TestTheSmokePassLeavesAnEffectThatReadsTheItemToResolve(t *testing.T) {
	hit := `{"roll": "(@item.quebec)d(@item.romeo)", "as": "dealt"}, ` + poolBy("0 - $dealt")
	err := smokeWith(t, map[string]string{"abilities/golf.json": golfOf(`"at_will"`, hit, "",
		", "+poolBy("@item.romeo / (#target.pool - 5)"))})
	if err != nil {
		t.Fatalf("smokeTest = %v, want nil: Resolve evaluates the effect after the hit lowers pool", err)
	}
}
