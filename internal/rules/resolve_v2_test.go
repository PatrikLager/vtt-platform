package rules_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Do not add an ability or a procedure to testdata/proving-grounds for a case here:
// TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps pins what it compiles
// to, so a test that needs another ability builds its CompiledPower by hand.

func loadV2Fixture(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(fixture(t, "proving-grounds"))
	if err != nil {
		t.Fatalf("Load(proving-grounds): unexpected error: %v", err)
	}
	return rs
}

// TestResolveV2QuickJabConnect runs quick-jab to its connect arm: the roll
// of 21 meets brace 10, and the target's focus drops by the caster's vigor
// and 3, which the threshold on focus then reads.
func TestResolveV2QuickJabConnect(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 4, "vigor": 5}, nil)
	putActor(st, "b", map[string]int32{"brace": 10}, map[string]*vttv1.Resource{"focus": res(10, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "quick-jab", "b"), &queueRoller{queue: []int{15}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "quick-jab", TargetIds: []string{"b"},
			Rolls: []*vttv1.AbilityUsed_Roll{
				{Expression: "1d20 + @caster.vim + (2)", Results: []int32{15}, Total: 21, TargetId: "b"},
			},
			OutcomeSummary: "Quick Jab on b: connect, rolled 21",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 10)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "connect", Total: 21}},
		}),
		envResourceChanged("b", "focus", -8, 2, "ability:quick-jab:connect"),
		envConditionApplied("b", "winded", "threshold:focus"),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2QuickJabGraze runs quick-jab to its graze arm, which holds
// no step: the use is the AbilityUsed alone.
func TestResolveV2QuickJabGraze(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 4, "vigor": 5}, nil)
	putActor(st, "b", map[string]int32{"brace": 30}, map[string]*vttv1.Resource{"focus": res(10, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "quick-jab", "b"), &queueRoller{queue: []int{2}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "quick-jab", TargetIds: []string{"b"},
			Rolls:          []*vttv1.AbilityUsed_Roll{{Expression: "1d20 + @caster.vim + (2)", Results: []int32{2}, Total: 8, TargetId: "b"}},
			OutcomeSummary: "Quick Jab on b: graze, rolled 8",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 30)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "graze", Total: 8}},
		}),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2RallyNonAttackEffect runs rally, which rolls nothing: its cost
// is spent, then its effect raises the same focus by 5.
func TestResolveV2RallyNonAttackEffect(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 4, "vigor": 5}, map[string]*vttv1.Resource{"focus": res(3, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "rally", "a"), &queueRoller{})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "rally", TargetIds: []string{"a"},
			OutcomeSummary: "Rally on a",
		}),
		envResourceChanged("a", "focus", -1, 2, "ability:rally:usage"),
		envResourceChanged("a", "focus", 5, 7, "ability:rally:effect"),
		envConditionApplied("a", "winded", "threshold:focus"),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2TagTeamOutcomeMergeOrder holds the two changes of tag-team's
// connect arm to the order they are written in: 1, then 2.
func TestResolveV2TagTeamOutcomeMergeOrder(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 5, "vigor": 0}, nil)
	putActor(st, "b", map[string]int32{"brace": 10}, map[string]*vttv1.Resource{"focus": res(0, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	// clash-roll's edge=0 for tag-team (unlike quick-jab's edge=2): 1d20(10) + vim(5) + 0 = 15.
	envs, err := rules.Resolve(rs, st, useAbility("a", "tag-team", "b"), &queueRoller{queue: []int{10}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "tag-team", TargetIds: []string{"b"},
			Rolls: []*vttv1.AbilityUsed_Roll{
				{Expression: "1d20 + @caster.vim + (0)", Results: []int32{10}, Total: 15, TargetId: "b"},
			},
			OutcomeSummary: "Tag Team on b: connect, rolled 15",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 10)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "connect", Total: 15}},
		}),
		envResourceChanged("b", "focus", 1, 1, "ability:tag-team:connect"), // tag-q
		envResourceChanged("b", "focus", 2, 3, "ability:tag-team:connect"), // tag-p, running on top of tag-q's +1
		envConditionApplied("b", "winded", "threshold:focus"),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2WardShiftPassRunsEffectsOnly runs ward-shift to its empty
// pass arm: the step after the branch still removes steadied.
func TestResolveV2WardShiftPassRunsEffectsOnly(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 3}, nil)
	putActor(st, "b", map[string]int32{"brace": 5}, nil)
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 2, 0) // ward-shift's range is 2
	st.Conditions["b"] = []engine.ActorCondition{{ID: "steadied", Source: "test", AppliedSeq: 1}}

	// 1d20(15) + vim(3) = 18 >= brace(5) -> "pass".
	envs, err := rules.Resolve(rs, st, useAbility("a", "ward-shift", "b"), &queueRoller{queue: []int{15}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "ward-shift", TargetIds: []string{"b"},
			Rolls:          []*vttv1.AbilityUsed_Roll{{Expression: "1d20 + @caster.vim", Results: []int32{15}, Total: 18, TargetId: "b"}},
			OutcomeSummary: "Ward Shift on b: pass, rolled 18",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 5)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "pass", Total: 18}},
		}),
		envConditionRemoved("b", "steadied", "ability:ward-shift:effect"),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2WardShiftFailAppliesAndNoOpRemoves runs ward-shift to its
// fail arm: winded is applied, and removing a steadied the target does not
// hold, in the arm and after the branch, appends nothing.
func TestResolveV2WardShiftFailAppliesAndNoOpRemoves(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 3}, nil)
	putActor(st, "b", map[string]int32{"brace": 10}, nil)
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 2, 0)
	// "b" does NOT carry "steadied" here.

	// 1d20(2) + vim(3) = 5 < brace(10) -> "fail".
	envs, err := rules.Resolve(rs, st, useAbility("a", "ward-shift", "b"), &queueRoller{queue: []int{2}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "ward-shift", TargetIds: []string{"b"},
			Rolls:          []*vttv1.AbilityUsed_Roll{{Expression: "1d20 + @caster.vim", Results: []int32{2}, Total: 5, TargetId: "b"}},
			OutcomeSummary: "Ward Shift on b: fail, rolled 5",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 10)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "fail", Total: 5}},
		}),
		envConditionApplied("b", "winded", "ability:ward-shift:fail"),
		// ward-mark's remove_condition(steadied) and ward-clear's
		// unconditional remove_condition(steadied) are BOTH no-ops here
		// (b never had "steadied") — neither emits an event.
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2WardShiftMultiTarget uses ward-shift on two targets, one lap
// each in the use's order.
// VTT-437
func TestResolveV2WardShiftMultiTarget(t *testing.T) {
	rs := loadV2Fixture(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 3}, nil)
	putActor(st, "b", map[string]int32{"brace": 30}, nil) // will fail
	putActor(st, "c", map[string]int32{"brace": 1}, nil)  // will pass
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 2, 0)
	putToken(st, "tc", "s1", "c", -2, 0)

	envs, err := rules.Resolve(rs, st, useAbility("a", "ward-shift", "b", "c"), &queueRoller{queue: []int{2, 15}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	au, ok := envs[0].Payload.(*vttv1.Envelope_AbilityUsed)
	if !ok {
		t.Fatalf("envs[0] = %v, want AbilityUsed", envs[0])
	}
	if got := au.AbilityUsed.TargetIds; len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Errorf("AbilityUsed.TargetIds = %v, want [b c]", got)
	}
	wantSummary := "Ward Shift on b: fail, rolled 5; Ward Shift on c: pass, rolled 18"
	if au.AbilityUsed.OutcomeSummary != wantSummary {
		t.Errorf("OutcomeSummary = %q, want %q", au.AbilityUsed.OutcomeSummary, wantSummary)
	}
	wantCompared := []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.brace", 30), vsOf("c", "@target.brace", 1)}
	for i, w := range wantCompared {
		if got := withoutWhatWasRead(envs[0]).GetAbilityUsed().GetCompared(); len(got) != 2 || !proto.Equal(got[i], w) {
			t.Errorf("Compared = %v, want %v", got, wantCompared)
		}
	}
	// b (fail) gets ConditionApplied(winded); c (pass) gets nothing from
	// its arm and holds no "steadied" for the step after the branch to remove.
	var applied []string
	for _, e := range envs[1:] {
		if p, ok := e.Payload.(*vttv1.Envelope_ConditionApplied); ok {
			applied = append(applied, p.ConditionApplied.ActorId)
		}
	}
	if len(applied) != 1 || applied[0] != "b" {
		t.Errorf("ConditionApplied actors = %v, want [b]", applied)
	}
}

// --- second two-actor outcome-context pin (finding R5) ---

// drainCasterCtxRuleset holds one ability whose hit changes the target's
// pool by the caster's might, where both actors hold a might of their own.
func drainCasterCtxRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	drain := &rules.CompiledPower{
		ID: "drain", Name: "Drain",
		Usage:     rules.Usage{AtWill: true},
		Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
		Procedure: overTargets(contest(t, "1d20 + @caster.might", "@target.guard",
			change(t, "pool", "0 - @caster.might"), nil)...),
	}
	return &rules.Ruleset{
		ID: "drain-fixture", Name: "Drain Fixture",
		Properties: append(numberProps("might", "guard"), resourceProp("pool")),
		Conditions: map[string]*rules.Condition{},
		Compiled:   map[string]*rules.CompiledPower{"drain": drain},
	}
}

// TestResolveV2OutcomeCasterContextAsymmetric holds an effect's @caster to
// the caster: might 7 against the target's 1, so a swap changes the delta.
func TestResolveV2OutcomeCasterContextAsymmetric(t *testing.T) {
	rs := drainCasterCtxRuleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"might": 7}, nil)
	putActor(st, "b", map[string]int32{"might": 1, "guard": 5}, map[string]*vttv1.Resource{"pool": res(10, 10)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	// roll: 1d20 -> 10, + caster might(7) = 17 >= guard(5) -> hit.
	// hit delta = 0 - caster.might(7) = -7; target pool 10 -> 3.
	envs, err := rules.Resolve(rs, st, useAbility("a", "drain", "b"), &queueRoller{queue: []int{10}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "drain", TargetIds: []string{"b"},
			Rolls: []*vttv1.AbilityUsed_Roll{
				{Expression: "1d20 + @caster.might", Results: []int32{10}, Total: 17, TargetId: "b"},
			},
			OutcomeSummary: "Drain on b: hit, rolled 17",
			Compared:       []*vttv1.AbilityUsed_Roll{vsOf("b", "@target.guard", 5)},
			Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "hit", Total: 17}},
		}),
		envResourceChanged("b", "pool", -7, 3, "ability:drain:hit"),
	}
	assertEnvelopes(t, envs, want)
}

// vsDiceFixtureRuleset holds one ability that rolls the number it compares
// its attack against: a die stands in a roll step and nowhere else.
func vsDiceFixtureRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	lap := append([]rules.Step{
		rules.RollStep{Roll: mustParse(t, "@target.brace + 1d4"), As: "defence"}},
		contest(t, "1d20 + @caster.vim", "$defence", change(t, "focus", "1"), nil)...)
	// Swap the first two steps: the attack is rolled before the defence.
	lap[0], lap[1] = lap[1], lap[0]
	feint := &rules.CompiledPower{
		ID: "feint", Name: "Feint",
		Usage:     rules.Usage{AtWill: true},
		Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
		Procedure: overTargets(lap...),
	}
	return &rules.Ruleset{
		ID: "vsdice-fixture", Name: "Vs-Dice Fixture",
		Properties: append(numberProps("vim", "brace"), resourceProp("focus")),
		Conditions: map[string]*rules.Condition{},
		Compiled:   map[string]*rules.CompiledPower{"feint": feint},
	}
}

// TestResolveV2VsExpressionWithDiceRecordsInOrder holds two rolls of one lap
// to the order they were made in, and the compare step to the number bound.
func TestResolveV2VsExpressionWithDiceRecordsInOrder(t *testing.T) {
	rs := vsDiceFixtureRuleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 2}, nil)
	putActor(st, "b", map[string]int32{"brace": 5}, map[string]*vttv1.Resource{"focus": res(0, 0)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	// roll: 1d20 -> 10, total 10+2=12. vs: brace(5) + 1d4 -> 3, total 8.
	// 12 >= 8 -> connect.
	envs, err := rules.Resolve(rs, st, useAbility("a", "feint", "b"), &queueRoller{queue: []int{10, 3}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "feint", TargetIds: []string{"b"},
			Rolls: []*vttv1.AbilityUsed_Roll{
				{Expression: "1d20 + @caster.vim", Results: []int32{10}, Total: 12, TargetId: "b"},
				{Expression: "@target.brace + 1d4", Results: []int32{3}, Total: 8, TargetId: "b"},
			},
			OutcomeSummary: "Feint on b: hit, rolled 12",
			Compared: []*vttv1.AbilityUsed_Roll{
				{Expression: "$defence", Total: 8, TargetId: "b"}},
			Outcomes: []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "hit", Total: 12}},
		}),
		envResourceChanged("b", "focus", 1, 1, "ability:feint:hit"),
	}
	assertEnvelopes(t, envs, want)
}

// TestResolveV2VsExpressionWithDiceGraze holds the arm taken to the defence
// as rolled: 6 beats the bare 5 and loses to the rolled 9.
func TestResolveV2VsExpressionWithDiceGraze(t *testing.T) {
	rs := vsDiceFixtureRuleset(t)
	st := newTestState()
	putActor(st, "a", map[string]int32{"vim": 2}, nil)
	putActor(st, "b", map[string]int32{"brace": 5}, map[string]*vttv1.Resource{"focus": res(0, 0)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)

	// roll: 1d20 -> 4, total 4+2=6. vs: brace(5) + 1d4 -> 4, total 9. 6 < 9 -> graze.
	envs, err := rules.Resolve(rs, st, useAbility("a", "feint", "b"), &queueRoller{queue: []int{4, 4}})
	if err != nil {
		t.Fatalf("Resolve: unexpected error: %v", err)
	}
	want := []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{
			ActorId: "a", AbilityId: "feint", TargetIds: []string{"b"},
			Rolls: []*vttv1.AbilityUsed_Roll{
				{Expression: "1d20 + @caster.vim", Results: []int32{4}, Total: 6, TargetId: "b"},
				{Expression: "@target.brace + 1d4", Results: []int32{4}, Total: 9, TargetId: "b"},
			},
			OutcomeSummary: "Feint on b: miss, rolled 6",
			Compared: []*vttv1.AbilityUsed_Roll{
				{Expression: "$defence", Total: 9, TargetId: "b"}},
			Outcomes: []*vttv1.AbilityUsed_Outcome{{TargetId: "b", Result: "miss", Total: 6}},
		}),
	}
	assertEnvelopes(t, envs, want)
}
