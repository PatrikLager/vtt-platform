package rules_test

import (
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// overTargets is one lap of steps for each target of the use.
func overTargets(steps ...rules.Step) []rules.Step {
	return []rules.Step{rules.EachStep{Each: rules.EachTarget, Steps: steps}}
}

// contest is the steps of one lap that roll rollSrc, compare it at_least
// with vsSrc, state the outcome, and run hit's steps or miss's.
func contest(t *testing.T, rollSrc, vsSrc string, hit, miss []rules.Step) []rules.Step {
	t.Helper()
	return []rules.Step{
		rules.RollStep{Roll: mustParse(t, rollSrc), As: "attack"},
		rules.CompareStep{Compare: "attack", Is: rules.AtLeast, Against: mustParse(t, vsSrc),
			Then: "hit", Else: "miss", As: "struck"},
		rules.OutcomeStep{Outcome: "struck", From: "attack"},
		rules.BranchStep{Branch: "struck", Arms: []rules.Arm{
			{Label: "hit", Steps: hit}, {Label: "miss", Steps: miss}}},
	}
}

// change is the steps that change the target's resource by src, which is
// rolled first when it holds a die.
func change(t *testing.T, resource, src string) []rules.Step {
	t.Helper()
	by := mustParse(t, src)
	if !by.HasDice() {
		return []rules.Step{rules.EffectStep{Effect: rules.EffectResourceChange,
			Resource: resource, By: by, On: rules.ScopeTarget}}
	}
	name := "amount_" + resource
	return []rules.Step{
		rules.RollStep{Roll: by, As: name},
		rules.EffectStep{Effect: rules.EffectResourceChange, Resource: resource,
			By: mustParse(t, "$"+name), On: rules.ScopeTarget},
	}
}

// marking applies condition to the target, or removes it.
func marking(effect, condition string) rules.Step {
	return rules.EffectStep{Effect: effect, Condition: condition, On: rules.ScopeTarget}
}

// everyStep is every step of steps in the order written, with the steps of
// each lap, each arm and each called procedure after the step holding them.
func everyStep(steps []rules.Step) []rules.Step {
	var out []rules.Step
	for _, s := range steps {
		out = append(out, s)
		if each, ok := s.(rules.EachStep); ok {
			out = append(out, everyStep(each.Steps)...)
		}
		if call, ok := s.(rules.CallStep); ok {
			out = append(out, everyStep(call.Steps)...)
		}
		if branch, ok := s.(rules.BranchStep); ok {
			for _, arm := range branch.Arms {
				out = append(out, everyStep(arm.Steps)...)
			}
		}
	}
	return out
}

// stepsOf is every step of kind T the power holds, in the order written.
func stepsOf[T rules.Step](cp *rules.CompiledPower) []T {
	var out []T
	for _, s := range everyStep(cp.Procedure) {
		if st, ok := s.(T); ok {
			out = append(out, st)
		}
	}
	return out
}

// firstStep is the first step of kind T the power holds.
func firstStep[T rules.Step](t *testing.T, cp *rules.CompiledPower) T {
	t.Helper()
	all := stepsOf[T](cp)
	if len(all) == 0 {
		var none T
		t.Fatalf("%s holds no %T", cp.ID, none)
	}
	return all[0]
}
