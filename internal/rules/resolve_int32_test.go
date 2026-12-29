package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// int32Ruleset is a minimal fixture for the F2 int32-parity tests: a single
// uncapped resource plus two abilities that drive an out-of-int32 value out
// of a legal, loadable expression.
func int32Ruleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	return &rules.Ruleset{
		ID: "int32-fixture", Name: "Int32 Fixture",
		Properties: append(numberProps("brawn", "guard"), resourceProp("vigor")),
		Conditions: map[string]*rules.Condition{},
		Compiled:   int32FixtureCompiled(t),
	}
}

// int32FixtureCompiled is the abilities whose numbers leave or touch the
// int32 range: exactly-max and exactly-min land on its two bounds, which are
// accepted, and creep's change fits while the value it makes does not.
func int32FixtureCompiled(t *testing.T) map[string]*rules.CompiledPower {
	t.Helper()
	self := func(id, name, by string) *rules.CompiledPower {
		return &rules.CompiledPower{
			ID: id, Name: name, Usage: rules.Usage{AtWill: true},
			Targeting: rules.Targeting{Range: 0, MaxTargets: 1},
			Procedure: overTargets(change(t, "vigor", by)...),
		}
	}
	return map[string]*rules.CompiledPower{
		"overload": self("overload", "Overload", "2000000 * 2000"),
		"bigswing": {
			ID: "bigswing", Name: "Big Swing", Usage: rules.Usage{AtWill: true},
			Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
			Procedure: overTargets(contest(t, "1d20 + @caster.brawn", "@target.guard",
				change(t, "vigor", "1"), nil)...),
		},
		"exactly-max": self("exactly-max", "Exactly Max", "2147483647"),
		"exactly-min": self("exactly-min", "Exactly Min", "0 - 2147483648"),
		"creep":       self("creep", "Creep", "2000000000"),
	}
}

// TestResolveRejectsOverflowDelta is the F2a repro: a loadable, cross-valid
// delta_expr ('2000000 * 2000' = 4e9) must be rejected at Resolve time with a
// clean rules error — NOT emitted as a truncated ResourceChanged the engine
// then rejects with a misleading integrity error.
func TestResolveRejectsOverflowDelta(t *testing.T) {
	rs := int32Ruleset(t)
	st := newTestState()
	// Mirror the repro exactly: vigor current=10, max=20 (delta truncation
	// wrapped to a negative that clamped to the max pre-fix).
	putActor(st, "a", map[string]int32{"brawn": 3}, map[string]*vttv1.Resource{"vigor": res(10, 20)})
	putToken(st, "ta", "s1", "a", 0, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "overload", "a"), &queueRoller{})
	wantErr(t, err, "int32")
	wantNoEvents(t, envs)
}

// TestResolveRejectsOverflowNewValue isolates the new_value bound: the delta
// fits int32 but the resulting value on an uncapped resource does not.
func TestResolveRejectsOverflowNewValue(t *testing.T) {
	rs := int32Ruleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"brawn": 3}, map[string]*vttv1.Resource{"vigor": res(2000000000, 0)})
	putToken(st, "ta", "s1", "a", 0, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "creep", "a"), &queueRoller{})
	wantErr(t, err, "int32")
	wantNoEvents(t, envs)
}

// TestResolveRejectsOverflowRollTotal covers the roll-total bound: an attack
// roll whose total exceeds int32 (a near-max int32 attribute plus a die) must
// be rejected cleanly rather than recording truncated Total testimony.
func TestResolveRejectsOverflowRollTotal(t *testing.T) {
	rs := int32Ruleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"brawn": 2147483647}, nil)
	putActor(st, "b", map[string]int32{"guard": 10}, map[string]*vttv1.Resource{"vigor": res(0, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "bigswing", "b"), &queueRoller{queue: []int{15}})
	wantErr(t, err, "int32")
	wantNoEvents(t, envs)
}

// vsOverflowRuleset holds one ability whose compare step reads a number
// past int32 for any guard of three or more.
func vsOverflowRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	bigvs := &rules.CompiledPower{
		ID: "bigvs", Name: "Big Vs",
		Usage:     rules.Usage{AtWill: true},
		Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
		Procedure: overTargets(contest(t, "1d20 + @caster.brawn",
			"1000000000 * @target.guard", nil, nil)...),
	}
	return &rules.Ruleset{
		ID: "vsoverflow-fixture", Name: "Vs Overflow Fixture",
		Properties: append(numberProps("brawn", "guard"), resourceProp("vigor")),
		Conditions: map[string]*rules.Condition{},
		Compiled:   map[string]*rules.CompiledPower{"bigvs": bigvs},
	}
}

// TestResolveRejectsOverflowVsTotal holds the number a compare step reads to
// int32: guard 5 makes it 5e9, and the refusal names the compare step.
func TestResolveRejectsOverflowVsTotal(t *testing.T) {
	rs := vsOverflowRuleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"brawn": 2}, nil)
	putActor(st, "b", map[string]int32{"guard": 5}, map[string]*vttv1.Resource{"vigor": res(0, 0)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "bigvs", "b"), &queueRoller{queue: []int{10}})
	wantErr(t, err, "int32")
	wantErr(t, err, `compare "struck" total`)
	wantNoEvents(t, envs)
}

// TestResolveAcceptsDeltasExactlyOnTheInt32Bounds pins int32Checked's range as
// INCLUSIVE (resolve.go:626).
//
// Every other test in this file drives a value OUTSIDE the range and asserts
// the rejection, so both comparisons were only ever tested from one side —
// `v < MinInt32` and `v <= MinInt32` agree everywhere except at MinInt32
// itself, and likewise at the top. Both CONDITIONALS_BOUNDARY mutants survived
// the whole suite.
//
// Under either mutant a delta of exactly ±2147483647/8 — a legal int32, the
// widest a resource change can be — is refused as "outside the int32 wire
// range", which is the opposite of true.
func TestResolveAcceptsDeltasExactlyOnTheInt32Bounds(t *testing.T) {
	for _, tc := range []struct {
		ability string
		current int32
		want    int32
	}{
		// current 0 so new_value equals the delta and stays in range too.
		{"exactly-max", 0, 2147483647},
		{"exactly-min", 0, -2147483648},
	} {
		t.Run(tc.ability, func(t *testing.T) {
			rs := int32Ruleset(t)
			st := newTestState()
			putActor(st, "a", map[string]int32{"brawn": 3}, map[string]*vttv1.Resource{"vigor": res(tc.current, 0)})
			putToken(st, "ta", "s1", "a", 0, 0)

			envs, err := rules.Resolve(rs, st, useAbility("a", tc.ability, "a"), &queueRoller{})
			if err != nil {
				t.Fatalf("Resolve(%s) = %v, want it accepted — %d is a legal int32", tc.ability, err, tc.want)
			}
			var got int32
			var saw bool
			for _, e := range envs {
				if rc := e.GetResourceChanged(); rc != nil {
					got, saw = rc.GetDelta(), true
				}
			}
			if !saw {
				t.Fatalf("Resolve(%s) produced no ResourceChanged", tc.ability)
			}
			if got != tc.want {
				t.Errorf("delta = %d, want %d — the bound value must survive the conversion intact", got, tc.want)
			}
		})
	}
}
