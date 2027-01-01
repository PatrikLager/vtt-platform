package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// armsRuleset holds one ability, "probe", whose hit arm runs hit and whose
// miss arm runs miss, after brawn is rolled against guard.
func armsRuleset(t *testing.T, usage rules.Usage, hit, miss []rules.Step) *rules.Ruleset {
	t.Helper()
	return &rules.Ruleset{
		ID: "arms-fixture", Name: "Arms Fixture",
		Properties: append(numberProps("brawn", "guard"), resourceProp("vigor")),
		Conditions: map[string]*rules.Condition{},
		Compiled: map[string]*rules.CompiledPower{"probe": {
			ID: "probe", Name: "Probe", Usage: usage,
			Targeting: rules.Targeting{Range: 1, MaxTargets: 2},
			Procedure: overTargets(contest(t, "1d20 + @caster.brawn", "@target.guard", hit, miss)...),
		}},
	}
}

// armsState puts a beside b, whose guard a roll of 15 beats, with vigor 0.
func armsState() *engine.State {
	st := newTestState()
	putActor(st, "a", map[string]int32{"brawn": 3}, map[string]*vttv1.Resource{"vigor": res(0, 0)})
	putActor(st, "b", map[string]int32{"guard": 10}, map[string]*vttv1.Resource{"vigor": res(0, 0)})
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)
	return st
}

const armsZero = `ability "probe" resource_change on "vigor": rules: expr: division by zero`

// VTT-1521
func TestARehearsalRunsTheArmAUseDoesNotTake(t *testing.T) {
	rs := armsRuleset(t, rules.Usage{AtWill: true},
		change(t, "vigor", "1"), change(t, "vigor", "1 / (#target.vigor - #target.vigor)"))
	hit := useAbility("a", "probe", "b")
	if _, err := rules.Resolve(rs, armsState(), hit, &queueRoller{queue: []int{15}}); err != nil {
		t.Fatalf("Resolve of the hit: %v, want the miss arm left unrun", err)
	}
	err := rules.Rehearse(rs, armsState(), hit, &queueRoller{queue: []int{15}})
	wantErr(t, err, armsZero)
}

// VTT-1521
func TestARehearsalRunsTheArmAUseTakes(t *testing.T) {
	rs := armsRuleset(t, rules.Usage{AtWill: true},
		change(t, "vigor", "1 / (#target.vigor - #target.vigor)"), nil)
	err := rules.Rehearse(rs, armsState(), useAbility("a", "probe", "b"), &queueRoller{queue: []int{15}})
	wantErr(t, err, armsZero)
}

// The miss arm leaves vigor at 3, where the hit arm would divide by zero: the
// hit arm must read the vigor the miss arm never touched (VTT-1521).
func TestARehearsedArmLeavesNothingForTheArmTaken(t *testing.T) {
	rs := armsRuleset(t, rules.Usage{AtWill: true},
		change(t, "vigor", "1 / (3 - #target.vigor)"), change(t, "vigor", "3"))
	err := rules.Rehearse(rs, armsState(), useAbility("a", "probe", "b"), &queueRoller{queue: []int{15}})
	if err != nil {
		t.Fatalf("Rehearse = %v, want the taken arm to read a vigor of 0", err)
	}
}

// VTT-1521
func TestARehearsalOfAUseThatIsRefusedIsRefusedTheSame(t *testing.T) {
	rs := armsRuleset(t, rules.Usage{AtWill: true}, nil, nil)
	err := rules.Rehearse(rs, armsState(), useAbility("a", "probe", "ghost"), &queueRoller{})
	wantErr(t, err, `unknown target actor "ghost"`)
}

// VTT-1359
func TestANumberASheetLacksIsRefusedAfterTheCostAndTheReach(t *testing.T) {
	limited := rules.Usage{Limited: &rules.LimitedUsage{Resource: "vigor", Cost: 1}}
	lacking := func() *engine.State {
		st := armsState()
		putActor(st, "a", map[string]int32{}, map[string]*vttv1.Resource{"vigor": res(0, 0)})
		return st
	}
	t.Run("the cost first", func(t *testing.T) {
		rs := armsRuleset(t, limited, nil, nil)
		envs, err := rules.Resolve(rs, lacking(), useAbility("a", "probe", "b"), &queueRoller{})
		wantErr(t, err, `insufficient "vigor"`)
		wantNoEvents(t, envs)
	})
	t.Run("the cost before the reach", func(t *testing.T) {
		rs := armsRuleset(t, limited, nil, nil)
		st := lacking()
		putToken(st, "tb", "s1", "b", 5, 0)
		envs, err := rules.Resolve(rs, st, useAbility("a", "probe", "b"), &queueRoller{})
		wantErr(t, err, `insufficient "vigor"`)
		wantNoEvents(t, envs)
	})
	t.Run("the reach first", func(t *testing.T) {
		rs := armsRuleset(t, rules.Usage{AtWill: true}, nil, nil)
		st := lacking()
		putToken(st, "tb", "s1", "b", 5, 0)
		envs, err := rules.Resolve(rs, st, useAbility("a", "probe", "b"), &queueRoller{})
		wantErr(t, err, "out of range")
		wantNoEvents(t, envs)
	})
	t.Run("then the step that reads it", func(t *testing.T) {
		rs := armsRuleset(t, rules.Usage{AtWill: true}, nil, nil)
		envs, err := rules.Resolve(rs, lacking(), useAbility("a", "probe", "b"), &queueRoller{})
		wantErr(t, err, `rules: resolve: ability "probe" roll "attack": actor "a" has no value for`+
			` number property "brawn": its sheet does not hold it`)
		wantNoEvents(t, envs)
	})
}

// The summary states each target in the use's order: every outcome stated
// for it, and the ability alone for a target with none (VTT-1486).
func TestTheSummaryStatesEachTargetWithEveryOutcomeOrNone(t *testing.T) {
	stated := rules.OutcomeStep{Outcome: "struck", From: "attack"}
	lap := []rules.Step{
		rules.RollStep{Roll: mustParse(t, "1d20 + @caster.brawn"), As: "attack"},
		rules.CompareStep{Compare: "attack", Is: rules.AtLeast, Against: mustParse(t, "@target.guard"),
			Then: "hit", Else: "miss", As: "struck"},
		rules.BranchStep{Branch: "struck", Arms: []rules.Arm{
			{Label: "hit", Steps: []rules.Step{stated, stated}}, {Label: "miss"}}},
	}
	rs := armsRuleset(t, rules.Usage{AtWill: true}, nil, nil)
	rs.Compiled["probe"].Procedure = overTargets(lap...)
	st := armsState()
	putActor(st, "c", map[string]int32{"guard": 30}, nil)
	putToken(st, "tc", "s1", "c", 0, 1)

	envs, err := rules.Resolve(rs, st, useAbility("a", "probe", "c", "b"), &queueRoller{queue: []int{2, 15}})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	const want = "Probe on c; Probe on b: hit, rolled 18; Probe on b: hit, rolled 18"
	if got := envs[0].GetAbilityUsed().GetOutcomeSummary(); got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// Reads answers every expression of the power with the step that holds it,
// in the order written, arms and laps included.
func TestReadsAnswersEveryExpressionWithItsStep(t *testing.T) {
	rs := armsRuleset(t, rules.Usage{AtWill: true},
		change(t, "vigor", "0 - 1d6"), change(t, "vigor", "@caster.brawn"))
	var got []string
	for _, rd := range rs.Compiled["probe"].Reads() {
		got = append(got, rd.Where+" = "+rd.Expr.String())
	}
	want := []string{
		`roll "attack" = 1d20 + @caster.brawn`,
		`compare "struck" = @target.guard`,
		`roll "amount_vigor" = 0 - 1d6`,
		`resource_change on "vigor" = $amount_vigor`,
		`resource_change on "vigor" = @caster.brawn`,
	}
	if len(got) != len(want) {
		t.Fatalf("Reads = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Reads[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
