package rules_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// focusBy is the step that changes the target's focus by src.
func focusBy(t *testing.T, src string) rules.Step {
	t.Helper()
	return rules.EffectStep{Effect: rules.EffectResourceChange, Resource: "focus",
		By: mustParse(t, src), On: rules.ScopeTarget}
}

// clashRoll is the call of procedures/clash-roll.json bound to vim and edge.
func clashRoll(t *testing.T, edge string) rules.Step {
	t.Helper()
	return rules.CallStep{Call: "clash-roll", Result: "landed", As: "clash", Steps: []rules.Step{
		rules.RollStep{Roll: mustParse(t, "1d20 + @caster.vim + ("+edge+")"), As: "clash"},
		rules.CompareStep{Compare: "clash", Is: rules.AtLeast, Against: mustParse(t, "@target.brace"),
			Then: "connect", Else: "graze", As: "landed"},
		rules.OutcomeStep{Outcome: "landed", From: "clash"},
	}}
}

// TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps holds each compiled
// power to the steps derived by hand from its ability file and the
// procedures it calls. ward-shift is the only one whose second arm holds
// steps and the only one bound to a condition parameter.
func TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps(t *testing.T) {
	rs, err := rules.Load(fixture(t, "proving-grounds"))
	if err != nil {
		t.Fatalf("Load(proving-grounds): unexpected error: %v", err)
	}
	if rs.FormatVersion != "4" {
		t.Fatalf("FormatVersion = %q, want %q", rs.FormatVersion, "4")
	}
	steadiedOff := marking(rules.EffectRemoveCondition, "steadied")
	want := map[string]*rules.CompiledPower{
		"quick-jab": {
			ID: "quick-jab", Name: "Quick Jab", Usage: rules.Usage{AtWill: true},
			Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
			Procedure: overTargets(
				clashRoll(t, "2"),
				rules.BranchStep{Branch: "clash", Arms: []rules.Arm{
					{Label: "connect", Steps: []rules.Step{
						rules.CallStep{Call: "clash-damage", Steps: []rules.Step{
							focusBy(t, "0 - (@caster.vigor + (3))")}}}},
					{Label: "graze", Steps: []rules.Step{}},
				}}),
		},
		"rally": {
			ID: "rally", Name: "Rally",
			Usage:     rules.Usage{Limited: &rules.LimitedUsage{Resource: "focus", Cost: 1}},
			Targeting: rules.Targeting{Range: 0, MaxTargets: 1},
			Procedure: overTargets(rules.CallStep{Call: "rally-effect",
				Steps: []rules.Step{focusBy(t, "(5)")}}),
		},
		"tag-team": {
			ID: "tag-team", Name: "Tag Team", Usage: rules.Usage{AtWill: true},
			Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
			Procedure: overTargets(
				clashRoll(t, "0"),
				rules.BranchStep{Branch: "clash", Arms: []rules.Arm{
					{Label: "connect", Steps: []rules.Step{focusBy(t, "1"), focusBy(t, "2")}},
					{Label: "graze", Steps: []rules.Step{}},
				}}),
		},
		"ward-shift": {
			ID: "ward-shift", Name: "Ward Shift", Usage: rules.Usage{AtWill: true},
			Targeting: rules.Targeting{Range: 2, MaxTargets: 2},
			Procedure: overTargets(
				rules.CallStep{Call: "guard-check", Result: "held", As: "check", Steps: []rules.Step{
					rules.RollStep{Roll: mustParse(t, "1d20 + @caster.vim"), As: "check"},
					rules.CompareStep{Compare: "check", Is: rules.AtLeast,
						Against: mustParse(t, "@target.brace"), Then: "pass", Else: "fail", As: "held"},
					rules.OutcomeStep{Outcome: "held", From: "check"},
				}},
				rules.BranchStep{Branch: "check", Arms: []rules.Arm{
					{Label: "pass", Steps: []rules.Step{}},
					{Label: "fail", Steps: []rules.Step{
						rules.CallStep{Call: "ward-mark", Steps: []rules.Step{
							marking(rules.EffectApplyCondition, "winded"), steadiedOff}}}},
				}},
				steadiedOff),
		},
	}
	if len(rs.Compiled) != len(want) {
		t.Fatalf("len(Compiled) = %d, want %d", len(rs.Compiled), len(want))
	}
	for id, w := range want {
		t.Run(id, func(t *testing.T) {
			if got := rs.Compiled[id]; !reflect.DeepEqual(got, w) {
				t.Errorf("Compiled[%q] =\n%#v\nwant\n%#v", id, got, w)
			}
		})
	}

	roll := rs.Compiled["quick-jab"].Reads()[0].Expr
	total, err := rules.EvalScoped(roll, rules.EvalContext{Attrs: map[string]int{"vim": 4}},
		rules.EvalContext{}, nil, fixedRoller{result: 15})
	if err != nil {
		t.Fatalf("EvalScoped(quick-jab roll): %v", err)
	}
	if total != 15+4+2 {
		t.Errorf("EvalScoped(quick-jab roll) = %d, want %d (15 + vim 4 + edge 2)", total, 15+4+2)
	}
}

// fixedRoller rolls result whatever the dice.
type fixedRoller struct{ result int }

func (f fixedRoller) Roll(n, sides int) (results []int, total int) {
	return []int{f.result}, f.result
}

// probeLet is the expression the i-th let step of the probe procedure holds.
func probeLet(t *testing.T, rs *rules.Ruleset, i int) *rules.Expr {
	t.Helper()
	cp := rs.Compiled["probe"]
	if cp == nil {
		t.Fatal(`Compiled["probe"]: not present`)
	}
	call := cp.Procedure[0].(rules.EachStep).Steps[0].(rules.CallStep)
	return call.Steps[i].(rules.LetStep).Let
}

// TestCompileHygienicSplice binds the expression "1 + 1" into "2 * {p}": it
// must mean 2 * (1 + 1), which is 4, and never 2 * 1 + 1.
func TestCompileHygienicSplice(t *testing.T) {
	dir := t.TempDir()
	writeSpliceFixture(t, dir, "1 + 1")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	doubled := probeLet(t, rs, 0)
	const wantSrc = "2 * (1 + 1)"
	if got := doubled.String(); got != wantSrc {
		t.Fatalf("compiled source = %q, want %q", got, wantSrc)
	}
	total, err := rules.EvalScoped(doubled, rules.EvalContext{}, rules.EvalContext{}, nil, nil)
	if err != nil {
		t.Fatalf("EvalScoped: %v", err)
	}
	if total != 4 {
		t.Fatalf("EvalScoped(%q) = %d, want 4", wantSrc, total)
	}

	t.Run("a placeholder in a maximum's scope position is refused", func(t *testing.T) {
		dir := t.TempDir()
		writeSpliceFixture(t, dir, "1 + 1")
		rulesetEdit(t, dir, "procedures/probe.json", `"@target.{stat} * 2"`, `"^{stat}.vim * 2"`)
		_, err := rules.Load(dir)
		const want = `placeholder in "^{stat}." occupies a reference's scope position`
		if err == nil || !strings.Contains(err.Error(), "probe.json") || !strings.Contains(err.Error(), want) {
			t.Fatalf("Load = %v, want procedures/probe.json refused with %q", err, want)
		}
	})
}

// TestCompileHygienicSpliceNameKindPrecedence binds the number "vim" into
// "@target.{stat} * 2": a name is spliced bare, so the reference reads vim.
func TestCompileHygienicSpliceNameKindPrecedence(t *testing.T) {
	dir := t.TempDir()
	writeSpliceFixture(t, dir, "1")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	total, err := rules.EvalScoped(probeLet(t, rs, 1), rules.EvalContext{},
		rules.EvalContext{Attrs: map[string]int{"vim": 7}}, nil, nil)
	if err != nil {
		t.Fatalf("EvalScoped: %v", err)
	}
	if total != 14 {
		t.Fatalf("EvalScoped = %d, want 14 (@target.vim 7, times 2)", total)
	}
}

// writeSpliceFixture writes a minimal ruleset at dir: one procedure, "probe",
// with a number parameter "stat" written bare in a reference
// ("@target.{stat} * 2") and an expr parameter "p" written at a value
// ("2 * {p}"); and one ability, "probe" in probe-ability.json, calling it
// with stat "vim" and p pExprSrc.
func writeSpliceFixture(t *testing.T, dir, pExprSrc string) {
	t.Helper()
	mkdirs(t, dir, "procedures", "abilities", "conditions")
	writeFile(t, dir+"/ruleset.json", `{
  "id": "splice-check",
  "name": "Splice Check",
  "format_version": "4",
  "version": "1",
  "properties": [
    {
      "key": "vim",
      "type": "number",
      "name": "Vim",
      "description": "The fixture's vim."
    }
  ]
}`)
	writeFile(t, dir+"/guide.md", "splice check fixture\n")
	writeFile(t, dir+"/procedures/probe.json", `{
  "id": "probe",
  "params": { "stat": "number", "p": "expr" },
  "steps": [
    { "let": "2 * {p}", "as": "doubled" },
    { "let": "@target.{stat} * 2", "as": "against" }
  ]
}`)
	writeFile(t, dir+"/abilities/probe-ability.json", `{
  "id": "probe", "name": "Probe", "usage": "at_will",
  "targeting": { "range": 1, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "call": "probe", "with": { "stat": "vim", "p": "`+pExprSrc+`" } }
    ] }
  ]
}`)
}

// TestCompileInjectionImpossible binds two expressions that would escape a
// splice made of text alone; each is refused before it is spliced.
func TestCompileInjectionImpossible(t *testing.T) {
	t.Run("unbalanced_parens_cannot_escape_the_wrapping_parens", func(t *testing.T) {
		dir := t.TempDir()
		writeSpliceFixture(t, dir, "1) * 1000 + (0")
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatal("Load: want the unbalanced binding refused, got nil")
		}
		if !strings.Contains(err.Error(), "probe-ability.json") || !strings.Contains(err.Error(), "invalid expression") {
			t.Errorf("error = %q, want it to name probe-ability.json and an invalid expression", err.Error())
		}
	})

	t.Run("bare_ref_smuggled_through_an_expr_param_is_still_caught", func(t *testing.T) {
		dir := t.TempDir()
		writeSpliceFixture(t, dir, "@vim")
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatal("Load: want the bare reference refused, got nil")
		}
		if !strings.Contains(err.Error(), "bare reference") {
			t.Errorf("error = %q, want it to mention \"bare reference\"", err.Error())
		}
	})
}

// mkdirs creates the named subdirectories of dir.
func mkdirs(t *testing.T, dir string, sub ...string) {
	t.Helper()
	for _, s := range sub {
		if err := os.MkdirAll(dir+"/"+s, 0o755); err != nil {
			t.Fatalf("mkdirs: %v", err)
		}
	}
}

// TestCompileDeterministic loads one fixture many times in one process: a
// map's order leaking into what is compiled would show as a difference.
func TestCompileDeterministic(t *testing.T) {
	dir := fixture(t, "proving-grounds")
	first, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for i := 0; i < 50; i++ {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load run %d: %v", i, err)
		}
		if !reflect.DeepEqual(rs.Compiled, first.Compiled) {
			t.Fatalf("Load run %d: Compiled differs from run 0", i)
		}
	}
}
