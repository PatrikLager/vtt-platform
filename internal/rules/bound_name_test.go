package rules_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func TestParseReadsABoundNameInEveryPosition(t *testing.T) {
	for src, want := range map[string][]string{
		"$golf":                         {"golf"},
		"0 - $golf":                     {"golf"},
		"half($golf) + $kilo":           {"golf", "kilo"},
		"($golf)d($kilo_2)":             {"golf", "kilo_2"},
		"max($kilo, $golf, $kilo) * 2":  {"kilo", "golf"},
		"1d20 + @caster.brawn + $_lima": {"_lima"},
		"@caster.brawn + #target.pool":  nil,
	} {
		e, err := rules.Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		if got := e.Names(); !slices.Equal(got, want) {
			t.Errorf("Parse(%q).Names() = %q, want %q", src, got, want)
		}
		if refs := e.ScopedRefs(); src != "@caster.brawn + #target.pool" &&
			src != "1d20 + @caster.brawn + $_lima" && len(refs) != 0 {
			t.Errorf("Parse(%q).ScopedRefs() = %v, want none: a name is no ref", src, refs)
		}
	}
}

func TestParseRefusesABoundNameWithAKeyOrNoName(t *testing.T) {
	for src, want := range map[string]string{
		"$golf.kilo":   "a bound name is written $golf, with no scope and no key",
		"$caster.golf": "a bound name is written $caster, with no scope and no key",
		"1 + $":        "expected identifier after '$'",
		"$1":           "expected identifier after '$'",
		"$$golf":       "expected identifier after '$'",
	} {
		_, err := rules.Parse(src)
		if err == nil {
			t.Errorf("Parse(%q) accepted it; want a refusal saying %q", src, want)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %q, want it to say %q", src, err, want)
		}
	}
}

func TestEvalRefusesABoundName(t *testing.T) {
	const want = "rules: expr: $golf is a bound name, which is not evaluated here"
	e, err := rules.Parse("1 + $golf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rules.Eval(e, rules.EvalContext{}, nil); err == nil || err.Error() != want {
		t.Errorf("Eval = %v, want %q", err, want)
	}
}

func TestLoadRefusesABoundNameOutsideAStep(t *testing.T) {
	const said = "reads $golf, and only a step of a procedure reads a bound name"
	derived := map[string]any{
		"key": "sierra", "type": "derived", "name": "Sierra", "description": "A sum.",
		"parts": []any{map[string]any{"name": "base", "expression": "@brawn + $golf"}},
	}
	for name, tc := range map[string]struct {
		field string
		edit  func(props []any) []any
	}{
		"a default maximum": {"properties[0].default_max_expr", func(props []any) []any {
			props[0].(map[string]any)["default_max_expr"] = "10 + $golf"
			return props
		}},
		"a threshold's when": {"properties[0].thresholds[0].when", func(props []any) []any {
			th := props[0].(map[string]any)["thresholds"].([]any)[0].(map[string]any)
			th["when"] = "#pool_a + $golf"
			return props
		}},
		"a derived property's part": {"properties[5].parts[0].expression", func(props []any) []any {
			return append(props, derived)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := describedRuleset(t, nil)
			path := filepath.Join(dir, "ruleset.json")
			manifest := readJSONFile(t, path)
			manifest["properties"] = tc.edit(manifest["properties"].([]any))
			writeJSONFile(t, path, manifest)
			_, err := rules.Load(dir)
			if err == nil {
				t.Fatalf("Load accepted a bound name in %s", name)
			}
			msg := err.Error()
			if !strings.Contains(msg, path) || !strings.Contains(msg, fmt.Sprintf("field %q", tc.field)) {
				t.Errorf("refusal %q does not name %s and field %q", msg, path, tc.field)
			}
			if !strings.Contains(msg, said) {
				t.Errorf("refusal %q does not say %q", msg, said)
			}
		})
	}
}
