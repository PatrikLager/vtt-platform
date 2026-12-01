package conformance

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// derivedAs is the item fixture's manifest with uniform derived from parts.
func derivedAs(t *testing.T, parts ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "minimal-v2-item", "ruleset.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	listed := []any{}
	for i, e := range parts {
		listed = append(listed, map[string]any{"name": fmt.Sprintf("part %d", i), "expression": e})
	}
	m["properties"] = append(m["properties"].([]any), map[string]any{
		"key": "uniform", "type": "derived", "name": "Uniform", "description": "A computed value.", "parts": listed})
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func itemRoll(roll, vs string) string {
	return fmt.Sprintf(`{"id": "item-roll", "params": [], "provides": ["strike"], "consumes": ["delivery"],
  "contributes": [{"kind": "resolution", "key": "strike", "roll": %q, "vs": %q, "branches": ["hit", "miss"]}]}`, roll, vs)
}

func hotelSoaking(amount string) string {
	return fmt.Sprintf(`{"id": "hotel", "name": "Hotel", "usage": "at_will", "compose": [
  {"atom": "melee-delivery", "bind": {"reach": 1}}, {"atom": "soak", "bind": {"amount": %q}}]}`, amount)
}

// VTT-1216
func TestTheSmokePassResolvesAnAbilityReadingADerivedValue(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
	}{
		{"in the roll", map[string]string{
			"atoms/item-roll.json": itemRoll("1d20 + @item.quebec + @caster.uniform", "@target.def")}},
		{"in the vs", map[string]string{
			"atoms/item-roll.json": itemRoll("1d20 + @item.quebec + @caster.str", "@target.uniform")}},
		{"in an effect", map[string]string{"abilities/hotel.json": hotelSoaking("@caster.uniform - @target.uniform")}},
		{"in a branch's outcome", grazing(`"at_will"`, "@caster.uniform + @target.uniform")},
		{"in a branch's outcome that reads the item", grazing(`"at_will"`, "@item.romeo + @caster.uniform + @target.uniform")},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.files["ruleset.json"] = derivedAs(t, "@str", "#pool + 1")
			if err := smokeWith(t, c.files); err != nil {
				t.Fatalf("smokeTest = %v, want nil: both fixture actors compute uniform", err)
			}
		})
	}
}

// VTT-1216
func TestTheSmokePassWalksABranchWithTheDerivedValuesAfterTheCost(t *testing.T) {
	limited := `{"limited": {"resource": "tango", "cost": 1}}`
	walk := func(part, amount string) error {
		files := grazing(limited, amount)
		files["ruleset.json"] = derivedAs(t, part)
		return smokeWith(t, files)
	}
	if err := walk("#tango", "@item.romeo / (@caster.uniform - 2)"); err != nil {
		t.Fatalf("smokeTest = %v, want nil: uniform is one after the cost", err)
	}
	err := walk("#tango", "@item.romeo / (@caster.uniform - 1)")
	want := `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q: uniform is one after the cost", err, want)
	}
	err = walk("10 / (#tango - 1)", "@item.romeo + @caster.uniform")
	want = `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: ` +
		`derived property "uniform" has no value on the generated fixture caster after the cost of ability "golf": ` +
		`part "part 0" of "uniform": rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q: the cost leaves uniform absent", err, want)
	}
}

// VTT-1216
func TestTheSmokePassNamesAnAbsentDerivedValueAnUntakenBranchReads(t *testing.T) {
	for _, c := range []struct{ name, usage, part, amount, role string }{
		{"of the target", `"at_will"`, "10 / sum(mike, quebec)", "@item.romeo + @target.uniform", "target"},
		{"of the caster", `"at_will"`, "10 / (@str - 10)", "@item.romeo + @caster.uniform", "caster"},
		{"of the caster, absent before a cost", `{"limited": {"resource": "tango", "cost": 1}}`,
			"10 / (@str - 10)", "@item.romeo + @caster.uniform", "caster"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := grazing(c.usage, c.amount)
			files["ruleset.json"] = derivedAs(t, c.part)
			err := smokeWith(t, files)
			want := `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: ` +
				`derived property "uniform" has no value on the generated fixture ` + c.role +
				`: part "part 0" of "uniform": rules: expr: division by zero`
			if err == nil || err.Error() != want {
				t.Fatalf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1216
func TestTheSmokePassWordsAValueAbsentBeforeTheCostFromItsFaultThen(t *testing.T) {
	files := grazing(`{"limited": {"resource": "tango", "cost": 1}}`, "@item.romeo + @caster.uniform")
	files["ruleset.json"] = derivedAs(t, "10 / (#tango - 1)", "10 / (#tango - 2)")
	err := smokeWith(t, files)
	want := `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: ` +
		`derived property "uniform" has no value on the generated fixture caster: ` +
		`part "part 1" of "uniform": rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q: with two tango, part 1 is the one at fault", err, want)
	}
}

// VTT-1066 VTT-1216
func TestTheSmokePassNamesAnAbilityThatFailsBeforeAnAbsentDerivedValue(t *testing.T) {
	err := smokeWith(t, map[string]string{
		"ruleset.json":         derivedAs(t, "10 / (@str - 10)"),
		"abilities/hotel.json": hotelSoaking("@caster.quebec"),
	})
	want := `ability "hotel" failed to resolve against the generated fixture actor: ` +
		`the effect reads attribute "quebec" from the caster, which form "zulu" lists: no sheet holds it`
	if err == nil || err.Error() != want {
		t.Fatalf("smokeTest = %v, want %q", err, want)
	}
}

// VTT-1216
func TestTheSmokePassFailsARulesetWhoseDerivedValueIsAbsentOnTheFixture(t *testing.T) {
	for _, c := range []struct{ name, part, role string }{
		{"on both actors", "10 / (@str - 10)", "caster"},
		{"on the target alone", "10 / sum(mike, quebec)", "target"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := smokeWith(t, map[string]string{"ruleset.json": derivedAs(t, "@def", c.part)})
			want := `derived property "uniform" has no value on the generated fixture ` + c.role +
				`: part "part 1" of "uniform": rules: expr: division by zero`
			if err == nil || err.Error() != want {
				t.Fatalf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1216
func TestRunFailsOnlyARulesetWhoseDerivedValueIsAbsentOnTheFixture(t *testing.T) {
	dirWith := func(parts ...string) string {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "minimal-v2-item"))); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ruleset.json"), []byte(derivedAs(t, parts...)), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	if err := Run(dirWith("@str", "#pool + ^tango", "sum(mike, quebec)")); err != nil {
		t.Fatalf("Run = %v, want nil: both fixture actors compute uniform", err)
	}
	dir := dirWith("@str", "10 / (@def - 10)")
	err := Run(dir)
	want := "conformance: " + dir + `: derived property "uniform" has no value on the generated fixture caster: ` +
		`part "part 1" of "uniform": rules: expr: division by zero`
	if err == nil || err.Error() != want {
		t.Fatalf("Run = %v, want %q", err, want)
	}
}

func TestTheSmokePassEvaluatesABranchsOutcomeThatReadsAMaximum(t *testing.T) {
	for _, amount := range []string{
		"@item.romeo + ^caster.pool + ^target.tango",
		"@item.romeo / (^caster.pool - 4)", "@item.romeo / (^target.tango - 1)",
	} {
		t.Run(amount, func(t *testing.T) {
			if err := smokeWith(t, grazing(`"at_will"`, amount)); err != nil {
				t.Fatalf("smokeTest = %v, want nil: a fixture actor's pool has a maximum of five, its tango of two", err)
			}
		})
	}
	for _, amount := range []string{"@item.romeo / (^caster.pool - 5)", "@item.romeo / (^target.tango - 2)"} {
		t.Run(amount, func(t *testing.T) {
			err := smokeWith(t, grazing(`"at_will"`, amount))
			want := `ability "golf" fails through entry "echo": the miss outcome cannot be evaluated: rules: expr: division by zero`
			if err == nil || err.Error() != want {
				t.Fatalf("smokeTest = %v, want %q", err, want)
			}
		})
	}
}

// Keep the walk reading a maximum as a use does: none unless above zero.
func TestEvalContextOfHandsNoMaximumForAResourceHeldWithNone(t *testing.T) {
	actor := &vttv1.Actor{Resources: map[string]*vttv1.Resource{
		"tango":  {Current: 3},
		"sierra": {Current: 3, Max: 5},
	}}
	got := evalContextOf(&rules.Ruleset{}, actor).Maxima
	if want := map[string]int{"sierra": 5}; !maps.Equal(got, want) {
		t.Errorf("Maxima = %v, want %v", got, want)
	}
}
