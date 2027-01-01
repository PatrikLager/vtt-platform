package rules

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// lineRoller hands out its dice in order, and fails the test when it runs dry.
type lineRoller struct {
	t    *testing.T
	dice []int
}

func (l *lineRoller) Roll(n, _ int) ([]int, int) {
	l.t.Helper()
	if len(l.dice) < n {
		l.t.Fatalf("the roller was asked for %d dice and holds %d", n, len(l.dice))
	}
	out, total := slices.Clone(l.dice[:n]), 0
	l.dice = l.dice[n:]
	for _, d := range out {
		total += d
	}
	return out, total
}

func stepActor(alfa, bravo, victor int32) *vttv1.Actor {
	return &vttv1.Actor{
		Attributes: map[string]int32{"alfa": alfa, "bravo": bravo},
		Resources: map[string]*vttv1.Resource{
			"victor":  {Current: victor, Max: 10},
			"whiskey": {Current: 4},
		},
	}
}

// stepUse is a use of mike by charlie at targets, of delta and echo, in a
// state where delta holds the condition hotel.
func stepUse(t *testing.T, dice []int, targets ...string) *resolveState {
	t.Helper()
	st := engine.NewState()
	st.Actors["charlie"] = stepActor(3, 2, 5)
	st.Actors["delta"] = stepActor(1, 12, 8)
	st.Actors["echo"] = stepActor(4, 15, 6)
	st.Conditions["delta"] = []engine.ActorCondition{{ID: "hotel"}}
	return &resolveState{
		rs: &Ruleset{}, st: st, rng: &lineRoller{t: t, dice: dice},
		running: map[resKey]int{}, condOverride: map[string]map[string]bool{},
		abilityID: "mike", casterID: "charlie", targetIDs: targets,
	}
}

func ex(t *testing.T, src string) *Expr {
	t.Helper()
	e, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func let(t *testing.T, src, as string) LetStep {
	t.Helper()
	return LetStep{Let: ex(t, src), As: as}
}

func roll(t *testing.T, src, as string) RollStep {
	t.Helper()
	return RollStep{Roll: ex(t, src), As: as}
}

func eachTarget(steps ...Step) EachStep {
	return EachStep{Each: EachTarget, Steps: steps}
}

func change(t *testing.T, resource, by string, on Scope) EffectStep {
	t.Helper()
	return EffectStep{Effect: EffectResourceChange, Resource: resource, By: ex(t, by), On: on}
}

func mark(effect, condition string, on Scope) EffectStep {
	return EffectStep{Effect: effect, Condition: condition, On: on}
}

func performed(t *testing.T, r *resolveState, steps ...Step) record {
	t.Helper()
	done, err := r.perform(steps)
	if err != nil {
		t.Fatal(err)
	}
	return done
}

// expectRefused runs steps, and wants the whole error want and no record.
func expectRefused(t *testing.T, r *resolveState, want string, steps ...Step) {
	t.Helper()
	done, err := r.perform(steps)
	if err == nil {
		t.Fatalf("the steps ran; want the refusal %q", want)
	}
	if err.Error() != want {
		t.Errorf("refusal = %q\n   want   %q", err, want)
	}
	if len(done.events)+len(done.rolls)+len(done.compared)+len(done.outcomes) != 0 {
		t.Errorf("a refused run answered %+v, want nothing", done)
	}
}

// brief writes each roll as target|expression|results|sides|total.
func brief(rolls []*vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, r := range rolls {
		out = append(out, fmt.Sprintf("%s|%s|%v|%v|%d",
			r.GetTargetId(), r.GetExpression(), r.GetResults(), r.GetSides(), r.GetTotal()))
	}
	return out
}

// told writes each event as its kind, actor, subject, numbers and reason.
func told(events []*vttv1.Envelope) []string {
	out := []string{}
	for _, e := range events {
		if c := e.GetResourceChanged(); c != nil {
			out = append(out, fmt.Sprintf("changed %s %s %d %d %s",
				c.GetActorId(), c.GetResource(), c.GetDelta(), c.GetNewValue(), c.GetReason()))
		}
		if c := e.GetConditionApplied(); c != nil {
			out = append(out, fmt.Sprintf("applied %s %s %s",
				c.GetActorId(), c.GetConditionId(), c.GetSource()))
		}
		if c := e.GetConditionRemoved(); c != nil {
			out = append(out, fmt.Sprintf("removed %s %s %s",
				c.GetActorId(), c.GetConditionId(), c.GetReason()))
		}
	}
	return out
}

func expectLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s =\n  %s\nwant\n  %s", what,
			strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// VTT-1340
func TestEachRollStepRunIsOneEntryOfRollsInTheOrderRun(t *testing.T) {
	r := stepUse(t, []int{11, 2, 3, 17, 4, 5, 6}, "delta", "echo")
	done := performed(t, r,
		eachTarget(
			roll(t, "1d20 + @caster.alfa", "golf"),
			roll(t, "2d6 + @target.alfa", "kilo"),
		),
		roll(t, "1d8", "lima"),
	)
	expectLines(t, "rolls", brief(done.rolls), []string{
		"delta|1d20 + @caster.alfa|[11]|[20]|14",
		"delta|2d6 + @target.alfa|[2 3]|[6 6]|6",
		"echo|1d20 + @caster.alfa|[17]|[20]|20",
		"echo|2d6 + @target.alfa|[4 5]|[6 6]|13",
		"|1d8|[6]|[8]|6",
	})
	want := &vttv1.AbilityUsed_Operand{
		Scope: vttv1.AbilityUsed_Operand_SCOPE_TARGET,
		Kind:  vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "alfa", Value: 4,
	}
	if got := done.rolls[3].GetOperands(); len(got) != 1 || !proto.Equal(got[0], want) {
		t.Errorf("the fourth roll's operands = %v, want %v alone", got, want)
	}
	if len(done.compared)+len(done.outcomes)+len(done.events) != 0 {
		t.Errorf("rolls alone recorded %+v beside the rolls", done)
	}
}

func TestARollStepBindsItsTotalToItsName(t *testing.T) {
	r := stepUse(t, []int{11})
	done := performed(t, r,
		roll(t, "1d20 + @caster.alfa", "golf"),
		let(t, "$golf + 100", "kilo"),
	)
	expectLines(t, "compared", brief(done.compared), []string{"|$golf + 100|[]|[]|114"})
}

// VTT-1342
func TestEachLetAndEachCompareRunIsOneEntryOfComparedInTheOrderRun(t *testing.T) {
	r := stepUse(t, nil, "delta", "echo")
	done := performed(t, r,
		let(t, "@caster.alfa * 2", "golf"),
		eachTarget(
			CompareStep{Compare: "golf", Is: AtLeast, Against: ex(t, "@target.bravo - 6"),
				Then: "yes", Else: "no", As: "kilo"},
			let(t, "#target.victor", "lima"),
		),
	)
	expectLines(t, "compared", brief(done.compared), []string{
		"|@caster.alfa * 2|[]|[]|6",
		"delta|@target.bravo - 6|[]|[]|6",
		"delta|#target.victor|[]|[]|8",
		"echo|@target.bravo - 6|[]|[]|9",
		"echo|#target.victor|[]|[]|6",
	})
	want := &vttv1.AbilityUsed_Operand{
		Scope: vttv1.AbilityUsed_Operand_SCOPE_TARGET,
		Kind:  vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "bravo", Value: 15,
	}
	if got := done.compared[3].GetOperands(); len(got) != 1 || !proto.Equal(got[0], want) {
		t.Errorf("the second compare's operands = %v, want %v alone", got, want)
	}
	if len(done.rolls) != 0 {
		t.Errorf("a let and a compare recorded the rolls %v, want none", brief(done.rolls))
	}
}

// VTT-1336
func TestCompareBindsThenOrElseByEachOfItsFiveComparisons(t *testing.T) {
	for is, want := range map[string][3]string{
		AtLeast:  {"no", "yes", "yes"},
		MoreThan: {"no", "no", "yes"},
		AtMost:   {"yes", "yes", "no"},
		LessThan: {"yes", "no", "no"},
		Equal:    {"no", "yes", "no"},
	} {
		for i, left := range []string{"9", "10", "11"} {
			r := stepUse(t, nil)
			performed(t, r, let(t, left, "golf"), CompareStep{
				Compare: "golf", Is: is, Against: ex(t, "@caster.alfa + 7"),
				Then: "yes", Else: "no", As: "kilo"})
			if got := r.labels["kilo"]; got != want[i] {
				t.Errorf("%s is %s 10: bound %q, want %q", left, is, got, want[i])
			}
		}
	}
}

func TestCompareRefusesAComparisonItDoesNotKnow(t *testing.T) {
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" compare "kilo": unknown comparison "near"`,
		let(t, "1", "golf"),
		CompareStep{Compare: "golf", Is: "near", Against: ex(t, "1"),
			Then: "yes", Else: "no", As: "kilo"})
}

// VTT-1337
func TestBandsBindsTheLabelOfTheFirstBandItsNumberFallsIn(t *testing.T) {
	bands := BandsStep{
		Bands: []Band{{UpTo: 5, Label: "low"}, {UpTo: 10, Label: "mid"}},
		Last:  "high", Of: "golf", As: "kilo",
	}
	for number, want := range map[string]string{
		"0 - 3": "low", "4": "low", "5": "low", "6": "mid", "10": "mid",
		"11": "high", "400": "high",
	} {
		r := stepUse(t, nil)
		performed(t, r, let(t, number, "golf"), bands)
		if got := r.labels["kilo"]; got != want {
			t.Errorf("bands of %s bound %q, want %q", number, got, want)
		}
	}
}

// VTT-1341
func TestEachOutcomeStepRunIsOneEntryOfOutcomesInTheOrderRun(t *testing.T) {
	r := stepUse(t, []int{15, 3, 9, 20}, "echo", "delta")
	twice := []Step{
		roll(t, "1d20", "golf"),
		CompareStep{Compare: "golf", Is: AtLeast, Against: ex(t, "@target.bravo"),
			Then: "over", Else: "under", As: "kilo"},
		OutcomeStep{Outcome: "kilo", From: "golf"},
	}
	done := performed(t, r, eachTarget(append(twice, twice...)...))
	got := []string{}
	for _, o := range done.outcomes {
		got = append(got, fmt.Sprintf("%s %s %d", o.GetTargetId(), o.GetResult(), o.GetTotal()))
	}
	expectLines(t, "outcomes", got,
		[]string{"echo over 15", "echo under 3", "delta under 9", "delta over 20"})
}

func TestEachEffectLandsOnTheCasterAndOnTheTarget(t *testing.T) {
	r := stepUse(t, nil, "delta")
	done := performed(t, r, eachTarget(
		change(t, "victor", "0 - @caster.alfa", ScopeTarget),
		change(t, "victor", "@target.alfa + 1", ScopeCaster),
		mark(EffectApplyCondition, "india", ScopeTarget),
		mark(EffectApplyCondition, "india", ScopeCaster),
		mark(EffectRemoveCondition, "hotel", ScopeTarget),
		mark(EffectRemoveCondition, "india", ScopeCaster),
	))
	expectLines(t, "events", told(done.events), []string{
		"changed delta victor -3 5 ability:mike:effect",
		"changed charlie victor 2 7 ability:mike:effect",
		"applied delta india ability:mike:effect",
		"applied charlie india ability:mike:effect",
		"removed delta hotel ability:mike:effect",
		"removed charlie india ability:mike:effect",
	})
	if len(done.rolls)+len(done.compared) != 0 {
		t.Errorf("effects recorded rolls %v and compared %v, want none",
			brief(done.rolls), brief(done.compared))
	}
}

func TestAConditionAlreadyAsAnEffectAsksAppendsNothing(t *testing.T) {
	r := stepUse(t, nil, "delta")
	done := performed(t, r, eachTarget(
		mark(EffectApplyCondition, "hotel", ScopeTarget),
		mark(EffectRemoveCondition, "hotel", ScopeCaster),
	))
	expectLines(t, "events", told(done.events), []string{})
}

func TestAnEffectIsRefusedForAResourceItsActorDoesNotHoldOrAWordItDoesNotKnow(t *testing.T) {
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: actor "delta" has no resource "xray" required by ability "mike"`,
		eachTarget(change(t, "xray", "1", ScopeTarget)))
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" effect: unknown effect "mend"`,
		mark("mend", "hotel", ScopeCaster))
}

func labelled(t *testing.T, number, as string) []Step {
	t.Helper()
	return []Step{let(t, number, as+"_n"), BandsStep{
		Bands: []Band{{UpTo: 0, Label: "none"}}, Last: "some", Of: as + "_n", As: as}}
}

func TestAnEffectNamesTheInnermostArmAroundItAsItsReason(t *testing.T) {
	inner := BranchStep{Branch: "lima", Arms: []Arm{
		{Label: "none", Steps: []Step{mark(EffectApplyCondition, "papa", ScopeCaster)}},
		{Label: "some", Steps: nil},
	}}
	called := append(labelled(t, "0", "lima"), inner,
		mark(EffectApplyCondition, "quebec", ScopeCaster))
	steps := append(labelled(t, "1", "golf"),
		mark(EffectApplyCondition, "india", ScopeCaster),
		BranchStep{Branch: "golf", Arms: []Arm{
			{Label: "none", Steps: []Step{mark(EffectApplyCondition, "never", ScopeCaster)}},
			{Label: "some", Steps: []Step{
				mark(EffectApplyCondition, "juliett", ScopeCaster),
				CallStep{Call: "oscar", Steps: called},
				change(t, "victor", "1", ScopeCaster),
			}},
		}},
		mark(EffectRemoveCondition, "india", ScopeCaster),
	)
	done := performed(t, stepUse(t, nil), steps...)
	expectLines(t, "events", told(done.events), []string{
		"applied charlie india ability:mike:effect",
		"applied charlie juliett ability:mike:some",
		"applied charlie papa ability:mike:none",
		"applied charlie quebec ability:mike:some",
		"changed charlie victor 1 6 ability:mike:some",
		"removed charlie india ability:mike:effect",
	})
}

// VTT-1335
func TestACalledProcedureRunsWithNamesOfItsOwnAndBindsItsResult(t *testing.T) {
	r := stepUse(t, nil)
	done := performed(t, r,
		let(t, "1", "golf"),
		CallStep{Call: "oscar", Result: "golf", As: "kilo", Steps: []Step{
			let(t, "7", "golf"), let(t, "$golf + 1", "lima")}},
		CallStep{Call: "papa", Result: "sierra", As: "tango",
			Steps: labelled(t, "5", "sierra")},
		CallStep{Call: "romeo", Steps: []Step{let(t, "9", "uniform")}},
		let(t, "$golf * 10 + $kilo", "november"),
	)
	if got := done.compared[len(done.compared)-1].GetTotal(); got != 17 {
		t.Errorf("the caller read $golf * 10 + $kilo as %d, want 17", got)
	}
	if got := r.labels["tango"]; got != "some" {
		t.Errorf("the call bound the label %q, want %q", got, "some")
	}
	for _, name := range []string{"lima", "sierra_n", "uniform"} {
		if _, bound := r.numbers[name]; bound {
			t.Errorf("the caller holds %q, a name its called procedure bound", name)
		}
	}
	if _, bound := r.labels["sierra"]; bound {
		t.Error("the caller holds the label sierra, which its called procedure bound")
	}
}

// VTT-1335
func TestACalledProcedureReadsNoneOfItsCallersNames(t *testing.T) {
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" let "kilo": rules: expr: $golf holds no number`,
		let(t, "1", "golf"),
		CallStep{Call: "oscar", Steps: []Step{let(t, "$golf", "kilo")}})
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" branch "golf": name "golf" holds no label`,
		append(labelled(t, "1", "golf"), CallStep{Call: "oscar", Steps: []Step{
			BranchStep{Branch: "golf", Arms: []Arm{{Label: "some"}}}}})...)
}

func TestACallIsRefusedWhenItsResultIsNotBound(t *testing.T) {
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" call "oscar": result "lima" is not bound`,
		CallStep{Call: "oscar", Result: "lima", As: "kilo",
			Steps: []Step{let(t, "1", "golf")}})
}

func TestOneProcedureCalledTwiceOnAPathRunsTwiceAndLeavesTwoOutcomes(t *testing.T) {
	steps := []Step{
		roll(t, "1d20", "golf"),
		CompareStep{Compare: "golf", Is: MoreThan, Against: ex(t, "@target.bravo"),
			Then: "over", Else: "under", As: "kilo"},
		OutcomeStep{Outcome: "kilo", From: "golf"},
	}
	r := stepUse(t, []int{13, 12}, "delta")
	done := performed(t, r, eachTarget(
		CallStep{Call: "oscar", Steps: steps, Result: "kilo", As: "first"},
		CallStep{Call: "oscar", Steps: steps, Result: "kilo", As: "second"},
		BranchStep{Branch: "first", Arms: []Arm{
			{Label: "over", Steps: []Step{mark(EffectApplyCondition, "india", ScopeTarget)}},
			{Label: "under"}}},
		BranchStep{Branch: "second", Arms: []Arm{
			{Label: "over", Steps: []Step{mark(EffectApplyCondition, "juliett", ScopeTarget)}},
			{Label: "under"}}},
	))
	expectLines(t, "rolls", brief(done.rolls),
		[]string{"delta|1d20|[13]|[20]|13", "delta|1d20|[12]|[20]|12"})
	if len(done.outcomes) != 2 || done.outcomes[0].GetResult() != "over" ||
		done.outcomes[1].GetResult() != "under" {
		t.Errorf("outcomes = %v, want over then under for delta", done.outcomes)
	}
	expectLines(t, "events", told(done.events), []string{"applied delta india ability:mike:over"})
}

func TestABranchRunsTheArmOfTheLabelItsNameHoldsAndNoOther(t *testing.T) {
	arms := []Arm{
		{Label: "none", Steps: []Step{mark(EffectApplyCondition, "india", ScopeCaster)}},
		{Label: "some", Steps: []Step{mark(EffectApplyCondition, "juliett", ScopeCaster)}},
	}
	for number, want := range map[string]string{
		"0": "applied charlie india ability:mike:none",
		"3": "applied charlie juliett ability:mike:some",
	} {
		done := performed(t, stepUse(t, nil),
			append(labelled(t, number, "golf"), BranchStep{Branch: "golf", Arms: arms})...)
		expectLines(t, "events of "+number, told(done.events), []string{want})
	}
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" branch "golf": holds "some", and no arm is for it`,
		append(labelled(t, "3", "golf"), BranchStep{Branch: "golf", Arms: arms[:1]})...)
}

// VTT-1521
func TestARehearsalInsideAnArmRunsOnlyThatArmOfABranchOnTheSameName(t *testing.T) {
	faulty := change(t, "whiskey", "1 / (#caster.whiskey - #caster.whiskey)", ScopeCaster)
	inner := func(none, some []Step) BranchStep {
		return BranchStep{Branch: "golf", Arms: []Arm{
			{Label: "none", Steps: none}, {Label: "some", Steps: some}}}
	}
	for _, number := range []string{"0", "3"} {
		r := stepUse(t, nil)
		r.rehearsing = true
		performed(t, r, append(labelled(t, number, "golf"), BranchStep{Branch: "golf", Arms: []Arm{
			{Label: "none", Steps: []Step{inner(nil, []Step{faulty})}},
			{Label: "some", Steps: []Step{inner([]Step{faulty}, nil)}},
		}})...)
	}
	r := stepUse(t, nil)
	r.rehearsing = true
	other := append(labelled(t, "0", "lima"), BranchStep{Branch: "lima", Arms: []Arm{
		{Label: "none", Steps: nil}, {Label: "some", Steps: []Step{faulty}}}})
	expectRefused(t, r,
		`rules: resolve: ability "mike" resource_change on "whiskey": rules: expr: division by zero`,
		append(labelled(t, "3", "golf"), BranchStep{Branch: "golf", Arms: []Arm{
			{Label: "none", Steps: nil}, {Label: "some", Steps: other}}})...)
	const refusal = `rules: resolve: ability "mike" resource_change on "whiskey": ` +
		"rules: expr: division by zero"
	after := stepUse(t, nil)
	after.rehearsing = true
	expectRefused(t, after, refusal, append(labelled(t, "3", "golf"),
		inner(nil, nil), inner([]Step{faulty}, nil))...)
	calling := stepUse(t, nil)
	calling.rehearsing = true
	own := CallStep{Call: "oscar", Steps: append(labelled(t, "3", "golf"),
		inner([]Step{faulty}, nil))}
	expectRefused(t, calling, refusal, append(labelled(t, "3", "golf"),
		inner(nil, []Step{own}))...)
}

func TestAnEachOverTargetsRunsOncePerTargetInTheUsesOrder(t *testing.T) {
	r := stepUse(t, nil, "echo", "delta")
	done := performed(t, r,
		eachTarget(change(t, "victor", "1", ScopeTarget)),
		change(t, "victor", "1", ScopeCaster),
	)
	expectLines(t, "events", told(done.events), []string{
		"changed echo victor 1 7 ability:mike:effect",
		"changed delta victor 1 9 ability:mike:effect",
		"changed charlie victor 1 6 ability:mike:effect",
	})
}

func TestTheTargetIsRefusedOutsideAnEachOverTargets(t *testing.T) {
	const outside = "names the target outside an each over targets"
	after := eachTarget(let(t, "1", "golf"))
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" resource_change: `+outside,
		after, change(t, "victor", "1", ScopeTarget))
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" apply_condition: `+outside,
		mark(EffectApplyCondition, "india", ScopeTarget))
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" outcome "kilo": `+outside,
		append(labelled(t, "1", "kilo"), OutcomeStep{Outcome: "kilo", From: "kilo_n"})...)
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" let "golf": `+
			`rules: expr: unknown attribute "alfa" for target`,
		let(t, "@target.alfa", "golf"))
}

func TestAnEachOverACountRunsItsStepsThatManyTimes(t *testing.T) {
	for times, want := range map[string]int{"0": 0, "1": 1, "@caster.alfa": 3} {
		r := stepUse(t, nil)
		done := performed(t, r, EachStep{Each: EachCount, Times: ex(t, times), Ceiling: 3,
			Steps: []Step{change(t, "whiskey", "1", ScopeCaster)}})
		if got := len(done.events); got != want {
			t.Errorf("a count of %s ran %d laps, want %d", times, got, want)
		}
		if len(done.rolls)+len(done.compared) != 0 {
			t.Errorf("a count of %s recorded a roll or a compared roll", times)
		}
	}
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" each: unknown each "pair"`,
		EachStep{Each: "pair", Times: ex(t, "1"), Ceiling: 1})
}

// VTT-1338
func TestACountOutsideZeroToItsCeilingRefusesTheUse(t *testing.T) {
	count := func(times string) EachStep {
		return EachStep{Each: EachCount, Times: ex(t, times), Ceiling: 3,
			Steps: []Step{change(t, "whiskey", "1", ScopeCaster)}}
	}
	first := change(t, "victor", "1", ScopeCaster)
	expectRefused(t, stepUse(t, []int{6}),
		`rules: resolve: ability "mike" each count: the count is above the ceiling of 3`,
		first, roll(t, "1d6", "golf"), count("@caster.alfa + 1"))
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" each count: the count is below zero`,
		first, count("@caster.alfa - 4"))
}

// VTT-1338
func TestACountsRefusalDoesNotStateTheCountItRead(t *testing.T) {
	for _, times := range []string{"@target.alfa", "0 - @target.alfa"} {
		r := stepUse(t, nil, "delta")
		r.st.Actors["delta"].Attributes["alfa"] = 7919
		_, err := r.perform([]Step{eachTarget(EachStep{Each: EachCount,
			Times: ex(t, times), Ceiling: 3})})
		if err == nil || strings.Contains(err.Error(), "7919") {
			t.Errorf("a count of %s: refusal %v, want one that does not state 7919", times, err)
		}
	}
}

// VTT-1339
func TestALaterStepReadsWhatAnEarlierOneChanged(t *testing.T) {
	r := stepUse(t, nil, "delta")
	done := performed(t, r, eachTarget(
		change(t, "victor", "0 - 3", ScopeTarget),
		let(t, "#target.victor", "golf"),
		change(t, "victor", "$golf", ScopeTarget),
		let(t, "#target.victor", "kilo"),
		mark(EffectRemoveCondition, "hotel", ScopeTarget),
		mark(EffectRemoveCondition, "hotel", ScopeTarget),
		mark(EffectApplyCondition, "hotel", ScopeTarget),
	))
	expectLines(t, "compared", brief(done.compared),
		[]string{"delta|#target.victor|[]|[]|5", "delta|#target.victor|[]|[]|10"})
	expectLines(t, "events", told(done.events), []string{
		"changed delta victor -3 5 ability:mike:effect",
		"changed delta victor 5 10 ability:mike:effect",
		"removed delta hotel ability:mike:effect",
		"applied delta hotel ability:mike:effect",
	})
}

// VTT-1339
func TestASecondLapReadsWhatTheFirstDid(t *testing.T) {
	r := stepUse(t, nil)
	done := performed(t, r, EachStep{Each: EachCount, Times: ex(t, "2"), Ceiling: 2,
		Steps: []Step{
			let(t, "#caster.victor", "golf"),
			change(t, "victor", "0 - 2", ScopeCaster),
			mark(EffectApplyCondition, "india", ScopeCaster),
		}})
	expectLines(t, "compared", brief(done.compared),
		[]string{"|#caster.victor|[]|[]|5", "|#caster.victor|[]|[]|3"})
	expectLines(t, "events", told(done.events), []string{
		"changed charlie victor -2 3 ability:mike:effect",
		"applied charlie india ability:mike:effect",
		"changed charlie victor -2 1 ability:mike:effect",
	})
}

func TestABoundNameReadIsAnOperandWithNoScopeAndNoKind(t *testing.T) {
	r := stepUse(t, []int{4, 2})
	done := performed(t, r,
		roll(t, "1d6 + @caster.bravo", "golf"),
		roll(t, "1d6 + $golf", "kilo"),
	)
	want := &vttv1.AbilityUsed_Operand{Key: "golf", Value: 6}
	if got := done.rolls[1].GetOperands(); len(got) != 1 || !proto.Equal(got[0], want) {
		t.Errorf("operands = %v, want %v alone", got, want)
	}
	if got := done.rolls[1].GetTotal(); got != 8 {
		t.Errorf("1d6 + $golf = %d, want 8", got)
	}
}

func TestAStepIsRefusedForANumberTheSheetItReadsDoesNotHold(t *testing.T) {
	const lacks = `has no value for number property "zulu": its sheet does not hold it`
	expectRefused(t, stepUse(t, []int{1}, "delta"),
		`rules: resolve: ability "mike" roll "golf": actor "charlie" `+lacks,
		roll(t, "1d20 + @caster.zulu", "golf"))
	expectRefused(t, stepUse(t, nil, "delta", "echo"),
		`rules: resolve: ability "mike" let "golf": actor "delta" `+lacks,
		eachTarget(let(t, "@target.zulu", "golf")))
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" compare "kilo": actor "delta" `+lacks,
		let(t, "1", "golf"),
		eachTarget(CompareStep{Compare: "golf", Is: Equal, Against: ex(t, "@target.zulu"),
			Then: "yes", Else: "no", As: "kilo"}))
	expectRefused(t, stepUse(t, nil, "delta"),
		`rules: resolve: ability "mike" resource_change on "victor": actor "charlie" `+lacks,
		eachTarget(change(t, "victor", "@caster.zulu", ScopeTarget)))

	untaken := append(labelled(t, "1", "golf"), BranchStep{Branch: "golf", Arms: []Arm{
		{Label: "none", Steps: []Step{let(t, "@caster.zulu", "kilo")}},
		{Label: "some"},
	}})
	performed(t, stepUse(t, nil), untaken...)
}

func TestAStepIsRefusedForAValueTheWireCannotHold(t *testing.T) {
	big := fmt.Sprintf("%d + 1", math.MaxInt32)
	const outside = ` value 2147483648 is outside the int32 wire range ` +
		`[-2147483648, 2147483647]`
	expectRefused(t, stepUse(t, []int{1}),
		`rules: resolve: ability "mike" roll "golf" total`+outside,
		roll(t, big+" + 1d1 - 1", "golf"))
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" let "golf" total`+outside,
		let(t, big, "golf"))
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" compare "kilo" total`+outside,
		let(t, "1", "golf"),
		CompareStep{Compare: "golf", Is: Equal, Against: ex(t, big),
			Then: "yes", Else: "no", As: "kilo"})
	expectRefused(t, stepUse(t, nil),
		`rules: resolve: ability "mike" resource_change on "whiskey" delta`+outside,
		change(t, "whiskey", big, ScopeCaster))
	st := stepUse(t, nil)
	st.st.Actors["charlie"].Resources["whiskey"].Current = math.MaxInt32
	expectRefused(t, st,
		`rules: resolve: ability "mike" resource_change on "whiskey" new_value`+outside,
		change(t, "whiskey", "1", ScopeCaster))
}

func TestAStepIsRefusedForANameThatHoldsNoNumberOrNoLabel(t *testing.T) {
	number := `name "golf" holds no number`
	label := `name "golf" holds no label`
	for want, step := range map[string]Step{
		`compare "kilo": ` + number: CompareStep{Compare: "golf", Is: Equal,
			Against: ex(t, "1"), Then: "yes", Else: "no", As: "kilo"},
		`bands "kilo": ` + number:   BandsStep{Last: "high", Of: "golf", As: "kilo"},
		`outcome "golf": ` + label:  eachTarget(OutcomeStep{Outcome: "golf", From: "golf"}),
		`outcome "lima": ` + number: eachTarget(OutcomeStep{Outcome: "lima", From: "golf"}),
		`branch "golf": ` + label:   BranchStep{Branch: "golf"},
	} {
		expectRefused(t, stepUse(t, nil, "delta"), `rules: resolve: ability "mike" `+want,
			append(labelled(t, "1", "lima"), step)...)
	}
}
