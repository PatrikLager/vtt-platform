package rules_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type (
	recRoll    = vttv1.AbilityUsed_Roll
	recOperand = vttv1.AbilityUsed_Operand
	recPart    = vttv1.AbilityUsed_Operand_Part
)

const (
	recCaster  = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	recTarget  = vttv1.AbilityUsed_Operand_SCOPE_TARGET
	recItem    = vttv1.AbilityUsed_Operand_SCOPE_ITEM
	recNumber  = vttv1.AbilityUsed_Operand_KIND_NUMBER
	recCurrent = vttv1.AbilityUsed_Operand_KIND_CURRENT
	recMaximum = vttv1.AbilityUsed_Operand_KIND_MAXIMUM
)

// climbRoller shows 1 on its first die, 2 on its second, and so on.
type climbRoller struct{ shown int }

func (r *climbRoller) Roll(n, _ int) ([]int, int) {
	out, total := make([]int, n), 0
	for i := range out {
		r.shown++
		out[i] = r.shown
		total += r.shown
	}
	return out, total
}

// recUse resolves golf by c1 on targets and answers its AbilityUsed. An
// expression an atom binds is recorded in the brackets the binding gives it.
func recUse(t *testing.T, rs *rules.Ruleset, st *engine.State, roller rules.Roller,
	targets ...string) *vttv1.AbilityUsed {
	t.Helper()
	cmd := &vttv1.UseAbility{ActorId: "c1", AbilityId: "golf", TargetIds: targets}
	envs, err := rules.Resolve(rs, st, cmd, roller)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return envs[0].GetAbilityUsed()
}

func wantRolls(t *testing.T, what string, got, want []*recRoll) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d rolls %v, want %d: %v", what, len(got), got, len(want), want)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("%s[%d]:\n got  %v\n want %v", what, i, got[i], want[i])
		}
	}
}

// VTT-1237 VTT-1239
func TestEachRollNamesItsTargetAndEachDiesSize(t *testing.T) {
	rs := useRuleset{deltas: []string{"1d8 + 1d4 + 2d6"}}.load(t)
	st := useState(useActor{id: "c1", victor: -1},
		useActor{id: "t1", victor: 0}, useActor{id: "t2", victor: 0})
	u := recUse(t, rs, st, &climbRoller{}, "t1", "t2")
	wantRolls(t, "rolls", u.GetRolls(), []*recRoll{
		{Expression: "(1d8 + 1d4 + 2d6)", Results: []int32{1, 2, 3, 4},
			Sides: []int32{8, 4, 6, 6}, Total: 10, TargetId: "t1"},
		{Expression: "(1d8 + 1d4 + 2d6)", Results: []int32{5, 6, 7, 8},
			Sides: []int32{8, 4, 6, 6}, Total: 26, TargetId: "t2"},
	})
}

// VTT-1240
func TestARollCarriesEachValueItsExpressionReadInOrder(t *testing.T) {
	src := "1d20 + @caster.alfa + #caster.victor + ^caster.victor" +
		" + @target.bravo + @caster.alfa"
	rs := useRuleset{roll: src, vs: "0"}.load(t)
	st := useState(
		useActor{id: "c1", numbers: map[string]int32{"alfa": 4}, victor: 2, victorMax: 5},
		useActor{id: "t1", numbers: map[string]int32{"bravo": 7}, victor: -1})
	u := recUse(t, rs, st, useRoller{face: 9}, "t1")
	want := []*recOperand{
		{Scope: recCaster, Kind: recNumber, Key: "alfa", Value: 4},
		{Scope: recCaster, Kind: recCurrent, Key: "victor", Value: 2},
		{Scope: recCaster, Kind: recMaximum, Key: "victor", Value: 5},
		{Scope: recTarget, Kind: recNumber, Key: "bravo", Value: 7},
		{Scope: recCaster, Kind: recNumber, Key: "alfa", Value: 4},
	}
	wantRolls(t, "rolls", u.GetRolls(), []*recRoll{{Expression: "(" + src + ")",
		Results: []int32{9}, Sides: []int32{20}, Total: 31, TargetId: "t1",
		Operands: want}})
	parsed, err := rules.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	refs := parsed.ScopedRefs()
	if len(refs) != len(want) {
		t.Fatalf("the fixture's %d operands are not its %d refs", len(want), len(refs))
	}
	for i, ref := range refs {
		if ref.Name != want[i].GetKey() {
			t.Errorf("operand %d is %q, and ScopedRefs walks %q there", i,
				want[i].GetKey(), ref.Name)
		}
	}
}

// VTT-1240
func TestARollReadingNothingCarriesNoOperand(t *testing.T) {
	rs := useRuleset{roll: "1d20", vs: "0"}.load(t)
	st := useState(useActor{id: "c1", victor: -1}, useActor{id: "t1", victor: -1})
	u := recUse(t, rs, st, useRoller{face: 9}, "t1")
	wantRolls(t, "rolls", u.GetRolls(), []*recRoll{{Expression: "(1d20)",
		Results: []int32{9}, Sides: []int32{20}, Total: 9, TargetId: "t1"}})
}

// VTT-1238
func TestAChangeThatRollsNoDiceRecordsARoll(t *testing.T) {
	rs := useRuleset{deltas: []string{"0 - @caster.alfa", "3"}}.load(t)
	st := useState(useActor{id: "c1", numbers: map[string]int32{"alfa": 2}, victor: -1},
		useActor{id: "t1", victor: 6, victorMax: 9})
	u := recUse(t, rs, st, nil, "t1")
	wantRolls(t, "rolls", u.GetRolls(), []*recRoll{
		{Expression: "(0 - @caster.alfa)", Total: -2, TargetId: "t1", Operands: []*recOperand{
			{Scope: recCaster, Kind: recNumber, Key: "alfa", Value: 2}}},
		{Expression: "(3)", Total: 3, TargetId: "t1"},
	})
}

// recDerived is a ruleset whose tango is alfa and twice victor, read by
// golf's roll of the caster and by its vs of the target.
func recDerived(spends string) useRuleset {
	return useRuleset{tango: []string{"@alfa", "#victor * 2"},
		roll: "1d20 + @caster.tango + @caster.alfa", vs: "@target.tango",
		spends: spends, cost: 1}
}

func recParts(t *testing.T, rs *rules.Ruleset, st *engine.State, id string) []*recPart {
	t.Helper()
	var out []*recPart
	for _, d := range rs.Derived(st, id) {
		if d.Key != "tango" {
			continue
		}
		for _, p := range d.Parts {
			out = append(out, &recPart{Name: p.Name, Value: int32(p.Value)})
		}
	}
	if len(out) != 2 {
		t.Fatalf("Derived answers %d parts of %s's tango, want 2", len(out), id)
	}
	return out
}

func recDerivedState(casterVictor int32) *engine.State {
	return useState(
		useActor{id: "c1", numbers: map[string]int32{"alfa": 3},
			victor: casterVictor, victorMax: 9},
		useActor{id: "t1", numbers: map[string]int32{"alfa": 1}, victor: 4, victorMax: 9})
}

// VTT-1241
func TestAnOperandOfADerivedValueCarriesItsPartsAndNoOtherDoes(t *testing.T) {
	rs := recDerived("").load(t)
	u := recUse(t, rs, recDerivedState(5), useRoller{face: 2}, "t1")
	parts := recParts(t, rs, recDerivedState(5), "c1")
	if parts[0].GetValue() != 3 || parts[1].GetValue() != 10 {
		t.Fatalf("the fixture's parts are %v, want 3 and 10", parts)
	}
	wantRolls(t, "rolls", u.GetRolls(), []*recRoll{{
		Expression: "(1d20 + @caster.tango + @caster.alfa)",
		Results:    []int32{2}, Sides: []int32{20}, Total: 18, TargetId: "t1",
		Operands: []*recOperand{
			{Scope: recCaster, Kind: recNumber, Key: "tango", Value: 13, Parts: parts},
			{Scope: recCaster, Kind: recNumber, Key: "alfa", Value: 3},
		}}})
	wantRolls(t, "compared", u.GetCompared(), []*recRoll{{
		Expression: "(@target.tango)", Total: 9, TargetId: "t1",
		Operands: []*recOperand{{Scope: recTarget, Kind: recNumber, Key: "tango",
			Value: 9, Parts: recParts(t, rs, recDerivedState(5), "t1")}}}})
}

// VTT-1241
func TestAnOperandsPartsAreAsTheUsesChangesSoFarLeftThem(t *testing.T) {
	rs := recDerived("victor").load(t)
	u := recUse(t, rs, recDerivedState(5), useRoller{face: 2}, "t1")
	got := u.GetRolls()[0].GetOperands()[0]
	want := &recOperand{Scope: recCaster, Kind: recNumber, Key: "tango", Value: 11,
		Parts: recParts(t, rs, recDerivedState(4), "c1")}
	if !proto.Equal(got, want) {
		t.Fatalf("after a cost of 1 the roll read %v, want %v", got, want)
	}
}

// VTT-1241
func TestAUseWhoseOperandOrPartIsOutsideTheWireRangeIsRefused(t *testing.T) {
	for want, parts := range map[string][]string{
		`part "part a" of operand @caster.tango value 6000000000 is outside`: {
			"@alfa * 2000000000", "0 - @alfa * 2000000000"},
		"operand @caster.tango value 3000000000 is outside": {
			"@alfa * 500000000", "@alfa * 500000000"},
	} {
		u := recDerived("")
		u.tango = parts
		rs := u.load(t)
		_, err := useGolf(rs, recDerivedState(5), 2)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Resolve = %v, want a refusal holding %q", err, want)
		}
	}
}

// VTT-1242 VTT-1243
func TestEachTargetOfAResolutionHasWhatItsRollWasComparedWith(t *testing.T) {
	for _, c := range []struct {
		vs   string
		want []*recRoll
	}{
		{"@target.alfa", []*recRoll{
			{Expression: "(@target.alfa)", Total: 8, TargetId: "t1", Operands: []*recOperand{
				{Scope: recTarget, Kind: recNumber, Key: "alfa", Value: 8}}},
			{Expression: "(@target.alfa)", Total: 46, TargetId: "t2", Operands: []*recOperand{
				{Scope: recTarget, Kind: recNumber, Key: "alfa", Value: 46}}},
		}},
		{"1d4 + @target.alfa", []*recRoll{
			{Expression: "(1d4 + @target.alfa)", Results: []int32{2}, Sides: []int32{4},
				Total: 10, TargetId: "t1", Operands: []*recOperand{
					{Scope: recTarget, Kind: recNumber, Key: "alfa", Value: 8}}},
			{Expression: "(1d4 + @target.alfa)", Results: []int32{4}, Sides: []int32{4},
				Total: 50, TargetId: "t2", Operands: []*recOperand{
					{Scope: recTarget, Kind: recNumber, Key: "alfa", Value: 46}}},
		}},
	} {
		rs := useRuleset{roll: "1d20", vs: c.vs}.load(t)
		st := useState(useActor{id: "c1", victor: -1},
			useActor{id: "t1", numbers: map[string]int32{"alfa": 8}, victor: -1},
			useActor{id: "t2", numbers: map[string]int32{"alfa": 46}, victor: -1})
		u := recUse(t, rs, st, &climbRoller{}, "t1", "t2")
		wantRolls(t, "compared by "+c.vs, u.GetCompared(), c.want)
		if len(u.GetRolls()) != 2 {
			t.Errorf("vs %q: %d rolls %v, want the two targets' own", c.vs,
				len(u.GetRolls()), u.GetRolls())
		}
		for _, r := range u.GetRolls() {
			if r.GetExpression() != "(1d20)" {
				t.Errorf("vs %q: rolls holds %v, want no roll but the resolution's", c.vs, r)
			}
		}
	}
}

// VTT-1242
func TestAnAbilityWithNoResolutionRecordsNothingCompared(t *testing.T) {
	rs := useRuleset{deltas: []string{"1"}}.load(t)
	st := useState(useActor{id: "c1", victor: -1}, useActor{id: "t1", victor: 0})
	if u := recUse(t, rs, st, nil, "t1"); len(u.GetCompared()) != 0 {
		t.Fatalf("compared = %v, want none", u.GetCompared())
	}
}

// VTT-1244
func TestTheSummaryNamesEachBranchAndRollAndNothingCompared(t *testing.T) {
	rs := useRuleset{roll: "1d20", vs: "@target.alfa"}.load(t)
	st := useState(useActor{id: "c1", victor: -1},
		useActor{id: "t1", numbers: map[string]int32{"alfa": 8}, victor: -1},
		useActor{id: "t2", numbers: map[string]int32{"alfa": 46}, victor: -1})
	u := recUse(t, rs, st, useRoller{face: 13}, "t1", "t2")
	want := "Golf on t1: hit, rolled 13; Golf on t2: miss, rolled 13"
	got := u.GetOutcomeSummary()
	if u.GetCompared()[0].GetTotal() != 8 || u.GetCompared()[1].GetTotal() != 46 {
		t.Fatalf("the fixture compares with %v, want 8 and 46", u.GetCompared())
	}
	if strings.Contains(got, "8") || strings.Contains(got, "46") {
		t.Errorf("summary %q holds a compared total", got)
	}
	if got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// VTT-1245 VTT-1240 VTT-1239
func TestAUseThroughAnItemNamesTheReferenceAndTheEntry(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for ref, c := range map[string]struct {
		entry string
		sides int32
	}{"r-echo": {"echo", 6}, "r-foxtrot": {"foxtrot", 8}} {
		envs, err := rules.Resolve(rs, itemState(), itemUse("golf", ref, "bo"),
			&recordingSeqRoller{val: 1})
		if err != nil {
			t.Fatal(err)
		}
		u := envs[0].GetAbilityUsed()
		if u.GetReferenceId() != ref || u.GetEntryId() != c.entry {
			t.Errorf("through %s: reference %q and entry %q, want %q and %q", ref,
				u.GetReferenceId(), u.GetEntryId(), ref, c.entry)
		}
		quebec := &recOperand{Scope: recItem, Kind: recNumber, Key: "quebec", Value: 2}
		wantRolls(t, "rolls through "+ref, u.GetRolls(), []*recRoll{
			{Expression: "1d20 + @item.quebec", Results: []int32{1}, Sides: []int32{20},
				Total: 3, TargetId: "bo", Operands: []*recOperand{quebec}},
			{Expression: "((@item.quebec)d(@item.romeo))", Results: []int32{1, 1},
				Sides: []int32{c.sides, c.sides}, Total: 2, TargetId: "bo",
				Operands: []*recOperand{quebec,
					{Scope: recItem, Kind: recNumber, Key: "romeo", Value: c.sides}}},
		})
	}
}

// VTT-1245
func TestAUseOfAnAbilityThatDrawsNoItemNamesNeither(t *testing.T) {
	rs := useRuleset{deltas: []string{"1"}}.load(t)
	st := useState(useActor{id: "c1", victor: -1,
		refs: map[string]string{"mike": "echo"}}, useActor{id: "t1", victor: 0})
	u := recUse(t, rs, st, nil, "t1")
	if u.GetReferenceId() != "" || u.GetEntryId() != "" {
		t.Fatalf("reference %q and entry %q, want neither", u.GetReferenceId(), u.GetEntryId())
	}
}
