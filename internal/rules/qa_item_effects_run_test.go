package rules_test

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func qfxHeld(t *testing.T) *engine.State {
	t.Helper()
	return qfxItemState(t, map[string]qfxRefs{
		"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6)},
	})
}

// VTT-1500
func TestQAItemEffectsRunInOrderAndFollowTheItem(t *testing.T) {
	bravoHolds := func(ids ...string) map[string]qfxRefs {
		refs := qfxRefs{}
		for _, id := range ids {
			refs[id] = qfxRef("xray", "echo", "", 2)
		}
		return map[string]qfxRefs{"bravo": refs}
	}
	crowded := bravoHolds("ref", "ref-2")
	gapped := bravoHolds("ref", "ref-3")
	for name, c := range map[string]struct {
		steps   []any
		targets []string
		sheets  map[string]qfxRefs
		want    []string
	}{
		"a place, a state and a tally in one step": {
			steps: []any{qfxChange(qfxObj{"place": "victor", "state": "far", "by": "2"})},
			want:  []string{"change alpha/ref victor/far 8"},
		},
		"a state alone keeps the place and the tally": {
			steps: []any{qfxChange(qfxObj{"state": "down"})},
			want:  []string{"change alpha/ref mike/down 6"},
		},
		"a tally alone keeps the place and the state": {
			steps: []any{qfxChange(qfxObj{"by": "0 - 2"})},
			want:  []string{"change alpha/ref mike/up 4"},
		},
		"a place with a single state": {
			steps: []any{
				qfxChange(qfxObj{"place": "oscar", "state": "on"}),
				qfxChange(qfxObj{"state": "on", "by": "0 - 5"}),
			},
			want: []string{"change alpha/ref oscar/on 6", "change alpha/ref oscar/on 1"},
		},
		"a place with no states drops the state": {
			steps: []any{qfxChange(qfxObj{"place": "zulu"})},
			want:  []string{"change alpha/ref zulu/ 6"},
		},
		"each change stands on the last": {
			steps: []any{
				qfxChange(qfxObj{"by": "0 - 1"}),
				qfxChange(qfxObj{"state": "down"}),
				qfxChange(qfxObj{"by": "0 - 1"}),
			},
			want: []string{
				"change alpha/ref mike/up 5", "change alpha/ref mike/down 5",
				"change alpha/ref mike/down 4",
			},
		},
		"a tally run down to nothing stays": {
			steps: []any{qfxChange(qfxObj{"by": "0 - 6"})},
			want:  []string{"change alpha/ref mike/up 0"},
		},
		"a move, then a change where it went": {
			steps: []any{qfxEach(
				qfxMove("target", "victor", "up"), qfxChange(qfxObj{"by": "0 - 4"}),
				qfxChange(qfxObj{"state": "far"}),
			)},
			targets: []string{"bravo"},
			want: []string{
				"remove alpha/ref", "add bravo/ref whiskey victor/up 6",
				"change bravo/ref victor/up 2", "change bravo/ref victor/far 2",
			},
		},
		"a change, then a move, keeps the changed tally": {
			steps: []any{qfxEach(
				qfxChange(qfxObj{"by": "0 - 4"}), qfxMove("target", "zulu", ""),
			)},
			targets: []string{"bravo"},
			want: []string{
				"change alpha/ref mike/up 2", "remove alpha/ref",
				"add bravo/ref whiskey zulu/ 2",
			},
		},
		"a move past a held id, and a change after it": {
			steps: []any{qfxEach(
				qfxMove("target", "echo", ""), qfxChange(qfxObj{"by": "1"}),
			)},
			targets: []string{"bravo"}, sheets: bravoHolds("ref"),
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 whiskey echo/ 6",
				"change bravo/ref-2 echo/ 7",
			},
		},
		"the first free number, past two held": {
			steps:   []any{qfxEach(qfxMove("target", "echo", ""))},
			targets: []string{"bravo"}, sheets: crowded,
			want: []string{"remove alpha/ref", "add bravo/ref-3 whiskey echo/ 6"},
		},
		"the first free number, in a gap": {
			steps:   []any{qfxEach(qfxMove("target", "echo", ""))},
			targets: []string{"bravo"}, sheets: gapped,
			want: []string{"remove alpha/ref", "add bravo/ref-2 whiskey echo/ 6"},
		},
		"there and back with the id free": {
			steps: []any{qfxEach(
				qfxMove("target", "echo", ""), qfxMove("caster", "mike", "down"),
			)},
			targets: []string{"bravo"},
			want: []string{
				"remove alpha/ref", "add bravo/ref whiskey echo/ 6",
				"remove bravo/ref", "add alpha/ref whiskey mike/down 6",
			},
		},
		"there and back past a held id keeps the id it took": {
			steps: []any{qfxEach(
				qfxMove("target", "echo", ""), qfxMove("caster", "mike", "up"),
				qfxChange(qfxObj{"by": "0 - 1"}),
			)},
			targets: []string{"bravo"}, sheets: bravoHolds("ref"),
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 whiskey echo/ 6",
				"remove bravo/ref-2", "add alpha/ref-2 whiskey mike/up 6",
				"change alpha/ref-2 mike/up 5",
			},
		},
		"handed along each target in turn": {
			steps:   []any{qfxEach(qfxMove("target", "mike", "down"))},
			targets: []string{"carol", "bravo"}, sheets: bravoHolds("ref"),
			want: []string{
				"remove alpha/ref", "add carol/ref whiskey mike/down 6",
				"remove carol/ref", "add bravo/ref-2 whiskey mike/down 6",
			},
		},
		"a move to the sheet it is on": {
			steps: []any{qfxMove("caster", "victor", "far")},
			want:  []string{"change alpha/ref victor/far 6"},
		},
		"a move to a target that is the caster": {
			steps:   []any{qfxEach(qfxMove("target", "echo", ""))},
			targets: []string{"alpha"},
			want:    []string{"change alpha/ref echo/ 6"},
		},
		"a second move to the sheet it went to": {
			steps: []any{qfxEach(
				qfxMove("target", "echo", ""), qfxMove("target", "zulu", ""),
			)},
			targets: []string{"bravo"}, sheets: bravoHolds("ref"),
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 whiskey echo/ 6",
				"change bravo/ref-2 zulu/ 6",
			},
		},
		"a move and then a removal": {
			steps:   []any{qfxEach(qfxMove("target", "echo", ""), qfxDrop())},
			targets: []string{"bravo"}, sheets: bravoHolds("ref"),
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 whiskey echo/ 6",
				"remove bravo/ref-2",
			},
		},
		"nothing that changes nothing": {
			steps: []any{
				qfxChange(qfxObj{"by": "0"}), qfxChange(qfxObj{"state": "up"}),
				qfxChange(qfxObj{"place": "mike", "state": "up", "by": "1 - 1"}),
				qfxMove("caster", "mike", "up"),
			},
		},
		"only the steps that change something": {
			steps: []any{
				qfxChange(qfxObj{"state": "down"}), qfxChange(qfxObj{"state": "down"}),
				qfxChange(qfxObj{"state": "up"}),
			},
			want: []string{"change alpha/ref mike/down 6", "change alpha/ref mike/up 6"},
		},
		"an id the use freed is free": {
			steps: []any{
				qfxDrop(), qfxAdd("whiskey", "mike", "up", "1", "caster"),
				qfxAdd("xray", "mike", "up", "2", "caster"),
			},
			want: []string{
				"remove alpha/ref", "add alpha/whiskey whiskey mike/up 1",
				"add alpha/xray xray mike/up 2",
			},
		},
		"copies each take the next id": {
			steps: []any{qfxObj{
				"each": "count", "times": "3", "ceiling": 3,
				"steps": []any{qfxAdd("whiskey", "echo", "", "$n", "caster")},
			}},
			want: []string{
				"add alpha/whiskey whiskey echo/ 2", "add alpha/whiskey-2 whiskey echo/ 2",
				"add alpha/whiskey-3 whiskey echo/ 2",
			},
		},
		"an item with no tally is added to each target": {
			steps:   []any{qfxEach(qfxAdd("yankee", "kilo", "in", "", "target"))},
			targets: []string{"carol", "bravo"},
			want: []string{
				"add carol/yankee yankee kilo/in -", "add bravo/yankee yankee kilo/in -",
			},
		},
		"one entry may lie in two places": {
			steps: []any{qfxAdd("whiskey", "zulu", "", "0", "caster")},
			want:  []string{"add alpha/whiskey whiskey zulu/ 0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			sheets := map[string]qfxRefs{
				"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6)},
			}
			for id, refs := range c.sheets {
				sheets[id] = refs
			}
			steps := append([]any{qfxLet("2", "n")}, c.steps...)
			rs := qfxLoadSteps(t, steps...)
			envs, _ := qfxUseItem(t, rs, qfxItemState(t, sheets), qfxTango(c.targets...), nil)
			qfxWantLines(t, envs, append([]string{qfxUsed}, c.want...)...)
		})
	}
}

// VTT-1500
func TestQAItemEffectsAMovedItemWhoseIdEndsInANumberIsNumberedOnFromIt(t *testing.T) {
	rs := qfxLoadSteps(t, qfxEach(qfxMove("target", "echo", "")))
	st := qfxItemState(t, map[string]qfxRefs{
		"alpha": {"ref-2": qfxRef("whiskey", "mike", "up", 6)},
		"bravo": {"ref-2": qfxRef("xray", "echo", "", 1)},
	})
	cmd := qfxTango("bravo")
	cmd.ReferenceId = "ref-2"
	envs, _ := qfxUseItem(t, rs, st, cmd, nil)
	qfxWantLines(t, envs, qfxUsed, "remove alpha/ref-2", "add bravo/ref-2-2 whiskey echo/ 6")
}

// VTT-1500
func TestQAItemEffectsAnAddedIdIsPastOneHeldUnderAnotherEntry(t *testing.T) {
	rs := qfxLoadSteps(t, qfxAdd("xray", "echo", "", "1", "caster"))
	st := qfxItemState(t, map[string]qfxRefs{"alpha": {
		"ref":  qfxRef("whiskey", "mike", "up", 6),
		"xray": qfxPlain("yankee", "zulu", ""),
	}})
	envs, _ := qfxUseItem(t, rs, st, qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "add alpha/xray-2 xray echo/ 1")
}

// VTT-1500
func TestQAItemEffectsOnlyTheArmTakenChangesTheItem(t *testing.T) {
	rs := qfxLoadSteps(t,
		qfxObj{"roll": "1d6", "as": "pool"},
		qfxObj{
			"compare": "pool", "is": "at_least", "against": "4",
			"then": "over", "else": "under", "as": "how",
		},
		qfxObj{"branch": "how", "arms": qfxObj{
			"over":  []any{qfxDrop(), qfxAdd("xray", "mike", "up", "$pool", "caster")},
			"under": []any{qfxChange(qfxObj{"by": "0 - $pool"})},
		}},
	)
	for _, c := range []struct {
		face int
		want []string
	}{
		{2, []string{qfxUsed, "change alpha/ref mike/up 4"}},
		{5, []string{qfxUsed, "remove alpha/ref", "add alpha/xray xray mike/up 5"}},
	} {
		envs, _ := qfxUseItem(t, rs, qfxHeld(t), qfxTango(), qfxFaces{c.face})
		qfxWantLines(t, envs, c.want...)
	}
}

// VTT-1501
func TestQAItemEffectsAnArmNotTakenRefusesNothing(t *testing.T) {
	rs := qfxLoadSteps(t,
		qfxObj{"roll": "1d6", "as": "pool"},
		qfxObj{
			"compare": "pool", "is": "at_least", "against": "4",
			"then": "over", "else": "under", "as": "how",
		},
		qfxObj{"branch": "how", "arms": qfxObj{
			"over": []any{qfxChange(qfxObj{"by": "0 - 7"})}, "under": []any{},
		}},
		qfxChange(qfxObj{"state": "down"}),
	)
	envs, _ := qfxUseItem(t, rs, qfxHeld(t), qfxTango(), qfxFaces{1})
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/down 6")
	qfxRefuse(t, rs, qfxHeld(t), qfxTango(), qfxFaces{6},
		"Whiskey does not have that much left.")
}

// VTT-1501
func TestQAItemEffectsAChangeThatDoesNotFitRefusesTheWholeUse(t *testing.T) {
	const (
		noRoom = "Whiskey cannot be put there."
		gone   = "Whiskey is no longer there."
		less   = "Whiskey does not have that much left."
	)
	bravoHas := func(r *vttv1.Reference) map[string]qfxRefs {
		return map[string]qfxRefs{"bravo": {"held": r}}
	}
	alphaHas := func(r *vttv1.Reference) map[string]qfxRefs {
		return map[string]qfxRefs{"alpha": {
			"ref": qfxRef("whiskey", "mike", "up", 6), "held": r,
		}}
	}
	for name, c := range map[string]struct {
		steps  []any
		sheets map[string]qfxRefs
		want   string
	}{
		"a move where the entry lies already": {
			[]any{qfxEach(qfxMove("target", "mike", "down"))},
			bravoHas(qfxRef("whiskey", "mike", "up", 1)), noRoom,
		},
		"a place that holds the entry already": {
			[]any{qfxChange(qfxObj{"place": "zulu"})},
			alphaHas(qfxRef("whiskey", "zulu", "", 1)), noRoom,
		},
		"a move on its own sheet where the entry lies already": {
			[]any{qfxMove("caster", "zulu", "")},
			alphaHas(qfxRef("whiskey", "zulu", "", 1)), noRoom,
		},
		"an item added where the one used lies": {
			[]any{qfxAdd("whiskey", "mike", "down", "1", "caster")}, nil, noRoom,
		},
		"an entry added twice where it lies once": {
			[]any{
				qfxAdd("xray", "zulu", "", "1", "caster"),
				qfxAdd("xray", "zulu", "", "1", "caster"),
			}, nil, "Xray cannot be put there.",
		},
		"back to a place the use has filled": {
			[]any{qfxEach(
				qfxMove("target", "echo", ""),
				qfxAdd("whiskey", "mike", "up", "1", "caster"),
				qfxMove("caster", "mike", "up"),
			)}, nil, noRoom,
		},
		"a state its present place does not name": {
			[]any{qfxChange(qfxObj{"state": "far"})}, nil, noRoom,
		},
		"a state where its place names another alone": {
			[]any{
				qfxChange(qfxObj{"place": "oscar", "state": "on"}),
				qfxChange(qfxObj{"state": "up"}),
			}, nil, noRoom,
		},
		"a state where its place names none": {
			[]any{
				qfxChange(qfxObj{"place": "zulu"}), qfxChange(qfxObj{"state": "up"}),
			}, nil, noRoom,
		},
		"a change once removed": {
			[]any{qfxDrop(), qfxChange(qfxObj{"by": "1"})}, nil, gone,
		},
		"a change of nothing once removed": {
			[]any{qfxDrop(), qfxChange(qfxObj{"state": "up"})}, nil, gone,
		},
		"a move once removed": {
			[]any{qfxDrop(), qfxMove("caster", "echo", "")}, nil, gone,
		},
		"a removal once removed": {[]any{qfxDrop(), qfxDrop()}, nil, gone},
		"a change once removed where it went": {
			[]any{qfxEach(
				qfxMove("target", "echo", ""), qfxDrop(), qfxMove("target", "zulu", ""),
			)}, nil, gone,
		},
		"a change once removed and added anew": {
			[]any{
				qfxDrop(), qfxAdd("whiskey", "mike", "up", "9", "caster"),
				qfxChange(qfxObj{"by": "1"}),
			}, nil, gone,
		},
		"one more than is left": {
			[]any{qfxChange(qfxObj{"by": "0 - 7"})}, nil, less,
		},
		"two changes that are too much together": {
			[]any{
				qfxChange(qfxObj{"by": "0 - 4"}), qfxChange(qfxObj{"by": "0 - 3"}),
			}, nil, less,
		},
		"an item added below nothing": {
			[]any{qfxAdd("xray", "zulu", "", "0 - 1", "caster")}, nil,
			"Xray does not have that much left.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			sheets := map[string]qfxRefs{
				"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6)},
			}
			for id, refs := range c.sheets {
				sheets[id] = refs
			}
			steps := append([]any{qfxPep("caster", "0 - 1")}, c.steps...)
			rs := qfxLoadSteps(t, steps...)
			qfxRefuse(t, rs, qfxItemState(t, sheets), qfxTango("bravo"), nil, c.want)
		})
	}
}

// VTT-1501
func TestQAItemEffectsAPlaceTheUseEmptiedTakesTheEntry(t *testing.T) {
	rs := qfxLoadSteps(t, qfxEach(
		qfxMove("target", "echo", ""),
		qfxAdd("whiskey", "mike", "down", "1", "caster"),
		qfxMove("caster", "zulu", ""),
	))
	envs, after := qfxUseItem(t, rs, qfxHeld(t), qfxTango("bravo"), nil)
	qfxWantLines(t, envs, qfxUsed, "remove alpha/ref", "add bravo/ref whiskey echo/ 6",
		"add alpha/whiskey whiskey mike/down 1", "remove bravo/ref",
		"add alpha/ref whiskey zulu/ 6")
	if left := after.Actors["bravo"].GetReferences(); len(left) != 0 {
		t.Errorf("bravo is left with %v", left)
	}
}

func qfxTallied(cost int, steps ...any) qfxObj {
	ability := qfxItemAbility(steps...)
	ability["usage"] = qfxObj{"tally": qfxObj{"cost": cost}}
	return ability
}

// VTT-1499
func TestQAItemEffectsACostOfMoreThanIsLeftIsRefusedInWords(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(3, qfxChange(qfxObj{"by": "9"}))))
	for left, want := range map[int32]string{
		0: "Whiskey has 0 Charge left, and Tango takes 3.",
		2: "Whiskey has 2 Charge left, and Tango takes 3.",
	} {
		st := qfxItemState(t, map[string]qfxRefs{
			"alpha": {"ref": qfxRef("whiskey", "mike", "up", left)},
		})
		qfxRefuse(t, rs, st, qfxTango(), nil, want)
	}
}

// VTT-1499
func TestQAItemEffectsACostIsSpentBeforeTheStepsRun(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(6,
		qfxLet("#item.tally", "left"), qfxPep("caster", "1"), qfxDrop(),
	)))
	envs, _ := qfxUseItem(t, rs, qfxHeld(t), qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/up 0", "resource alpha/pep 5",
		"remove alpha/ref")
	if got := qfxCompared(envs); !slices.Equal(got, []int32{0}) {
		t.Errorf("the first step reads %v left, want none", got)
	}
}

// VTT-1499
func TestQAItemEffectsAUseSpendsUntilTooLittleIsLeft(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(2, qfxLet("1", "n"))))
	st := qfxItemState(t, map[string]qfxRefs{
		"alpha": {"ref": qfxRef("whiskey", "mike", "down", 5)},
	})
	envs, st := qfxUseItem(t, rs, st, qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/down 3")
	envs, st = qfxUseItem(t, rs, st, qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/down 1")
	qfxRefuse(t, rs, st, qfxTango(), nil, "Whiskey has 1 Charge left, and Tango takes 2.")
}

// VTT-1501
func TestQAItemEffectsAStepMayNotTakeWhatTheCostTook(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(4, qfxChange(qfxObj{"by": "0 - 3"}))))
	qfxRefuse(t, rs, qfxHeld(t), qfxTango(), nil, "Whiskey does not have that much left.")
}

// VTT-1498
func TestQAItemEffectsTheTallyReadIsWhatTheUseHasLeft(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(1,
		qfxLet("#item.tally", "first"),
		qfxChange(qfxObj{"by": "0 - 2"}),
		qfxLet("#item.tally", "second"),
		qfxEach(
			qfxMove("target", "echo", ""),
			qfxChange(qfxObj{"by": "#item.tally"}),
			qfxLet("#item.tally * 10", "third"),
			qfxPep("target", "0 - #item.tally"),
			qfxAdd("xray", "echo", "", "#item.tally + 1", "target"),
			qfxChange(qfxObj{"by": "0 - #item.tally"}),
			qfxLet("#item.tally", "fourth"),
		),
	)))
	st := qfxItemState(t, map[string]qfxRefs{
		"alpha": {
			"ref":   qfxRef("whiskey", "mike", "up", 4),
			"other": qfxRef("xray", "mike", "up", 40),
		},
		"bravo": {"ref": qfxRef("whiskey", "echo", "", 50)},
	})
	envs, _ := qfxUseItem(t, rs, st, qfxTango("bravo"), nil)
	if got, want := qfxCompared(envs), []int32{3, 1, 20, 0}; !slices.Equal(got, want) {
		t.Errorf("the tallies read are %v, want %v", got, want)
	}
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/up 3",
		"change alpha/ref mike/up 1", "remove alpha/ref",
		"add bravo/ref-2 whiskey echo/ 1", "change bravo/ref-2 echo/ 2",
		"resource bravo/pep 2", "add bravo/xray xray echo/ 3",
		"change bravo/ref-2 echo/ 0")
}

// VTT-1498
func TestQAItemEffectsARolledExpressionReadsTheTally(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(1,
		qfxObj{"roll": "(#item.tally)d6 + #item.tally", "as": "pool"},
		qfxChange(qfxObj{"by": "0 - count($pool where face at_least 5)"}),
	)))
	st := qfxItemState(t, map[string]qfxRefs{
		"alpha": {"ref": qfxRef("whiskey", "mike", "up", 4)},
	})
	envs, _ := qfxUseItem(t, rs, st, qfxTango(), qfxFaces{6, 1, 5})
	roll := envs[0].GetAbilityUsed().GetRolls()[0]
	if len(roll.GetResults()) != 3 || roll.GetTotal() != 15 {
		t.Errorf("rolled %v for %d, want three dice for 15", roll.GetResults(), roll.GetTotal())
	}
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/up 3", "change alpha/ref mike/up 1")
}

// VTT-1498
func TestQAItemEffectsACalledProcedureReadsAndChangesTheItem(t *testing.T) {
	files := qfxItemFiles(qfxItemAbility(
		qfxEach(qfxObj{"call": "papa", "with": qfxObj{"by": "#item.tally"}}),
		qfxLet("#item.tally", "left"),
	))
	files["procedures/papa.json"] = qfxObj{
		"id": "papa", "params": qfxObj{"by": "expr"},
		"steps": []any{
			qfxChange(qfxObj{"by": "{by} - 1"}), qfxMove("target", "echo", ""),
		},
	}
	envs, _ := qfxUseItem(t, qfxMustLoad(t, files), qfxHeld(t), qfxTango("bravo", "carol"), nil)
	qfxWantLines(t, envs, qfxUsed, "change alpha/ref mike/up 11",
		"remove alpha/ref", "add bravo/ref whiskey echo/ 11",
		"change bravo/ref echo/ 21",
		"remove bravo/ref", "add carol/ref whiskey echo/ 21")
	if got := qfxCompared(envs); !slices.Equal(got, []int32{21}) {
		t.Errorf("read %v after the calls, want 21", got)
	}
}

// VTT-1501
func TestQAItemEffectsTheTallyOfARemovedItemIsNotRead(t *testing.T) {
	for name, step := range map[string]qfxObj{
		"let":      qfxLet("#item.tally", "left"),
		"change":   qfxPep("caster", "#item.tally"),
		"an add":   qfxAdd("xray", "echo", "", "#item.tally", "caster"),
		"a roll":   {"roll": "1d6 + #item.tally", "as": "pool"},
		"a repeat": {"each": "count", "times": "#item.tally", "ceiling": 9, "steps": []any{qfxLet("1", "n")}},
	} {
		t.Run(name, func(t *testing.T) {
			rs := qfxLoadSteps(t, qfxDrop(), step)
			qfxRefuse(t, rs, qfxHeld(t), qfxTango(), qfxFaces{1}, "Whiskey is no longer there.")
		})
	}
}

// VTT-1500
func TestQAItemEffectsTheEntryOfARemovedItemIsStillRead(t *testing.T) {
	rs := qfxLoadSteps(t, qfxDrop(), qfxLet("@item.mass", "mass"), qfxPep("caster", "0 - @item.mass"))
	envs, _ := qfxUseItem(t, rs, qfxHeld(t), qfxTango(), nil)
	if got := qfxCompared(envs); !slices.Equal(got, []int32{3}) {
		t.Errorf("read %v of the removed item's entry, want 3", got)
	}
	if got := qfxLines(t, envs); !slices.Contains(got, "resource alpha/pep 1") {
		t.Errorf("the batch is %q, want pep at 1", got)
	}
}

// VTT-1502
func TestQAItemEffectsADerivedValueIsReadAsTheUseHasLeftTheSheets(t *testing.T) {
	both := func(n string) []any {
		return []any{qfxLet("@caster.sway", "own"+n), qfxLet("@target.sway", "their"+n)}
	}
	steps := both("0")
	for i, step := range []any{
		qfxMove("target", "mike", "up"),
		qfxAdd("xray", "mike", "up", "1", "caster"),
		qfxChange(qfxObj{"place": "echo"}),
		qfxMove("caster", "echo", ""),
		qfxMove("target", "mike", "down"),
		qfxDrop(),
	} {
		steps = append(steps, step)
		steps = append(steps, both(string(rune('1'+i)))...)
	}
	rs := qfxLoadSteps(t, qfxEach(steps...))
	st := qfxItemState(t, map[string]qfxRefs{
		"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6)},
		"bravo": {"held": qfxRef("xray", "mike", "up", 6)},
	})
	envs, after := qfxUseItem(t, rs, st, qfxTango("bravo"), nil)
	want := []int32{4, 6, 1, 9, 6, 9, 6, 6, 6, 6, 6, 9, 6, 6}
	if got := qfxCompared(envs); !slices.Equal(got, want) {
		t.Errorf("sway reads %v, want %v", got, want)
	}
	for _, id := range []string{"alpha", "bravo"} {
		if got := rs.Derived(after, id)[0].Total; got != 6 {
			t.Errorf("the folded sway of %s is %d, want 6", id, got)
		}
	}
}

// VTT-1502
func TestQAItemEffectsAThresholdReadsTheSheetsTheUseLeaves(t *testing.T) {
	for name, c := range map[string]struct {
		steps []any
		want  []string
	}{
		"an item added before the change of the resource": {
			[]any{qfxAdd("xray", "mike", "up", "1", "target"), qfxPep("target", "1")},
			[]string{"add bravo/xray xray mike/up 1", "resource bravo/pep 5", "apply bravo/tired"},
		},
		"an item added after the change of the resource": {
			[]any{qfxPep("target", "1"), qfxAdd("xray", "mike", "up", "1", "target")},
			[]string{"resource bravo/pep 5", "add bravo/xray xray mike/up 1", "apply bravo/tired"},
		},
		"an item that came and went": {
			[]any{
				qfxMove("target", "mike", "up"), qfxPep("target", "0 - 1"),
				qfxMove("caster", "mike", "up"),
			},
			[]string{
				"remove alpha/ref", "add bravo/ref whiskey mike/up 6",
				"resource bravo/pep 3", "remove bravo/ref",
				"add alpha/ref whiskey mike/up 6",
			},
		},
		"no resource changed, and none asked": {
			[]any{qfxAdd("xray", "mike", "up", "1", "target")},
			[]string{"add bravo/xray xray mike/up 1"},
		},
		"another sheet's resource changed": {
			[]any{qfxAdd("xray", "mike", "up", "1", "target"), qfxPep("caster", "1")},
			[]string{"add bravo/xray xray mike/up 1", "resource alpha/pep 5"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			envs, _ := qfxUseItem(t, qfxLoadSteps(t, qfxEach(c.steps...)), qfxHeld(t),
				qfxTango("bravo"), nil)
			qfxWantLines(t, envs, append([]string{qfxUsed}, c.want...)...)
		})
	}
}

// VTT-1502
func TestQAItemEffectsAThresholdLiftsWhenTheItemLeaves(t *testing.T) {
	rs := qfxLoadSteps(t, qfxPep("caster", "0 - 1"), qfxDrop())
	st := qfxHeld(t)
	st.Conditions["alpha"] = []engine.ActorCondition{{ID: "tired"}, {ID: "slack"}}
	envs, _ := qfxUseItem(t, rs, st, qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "resource alpha/pep 3", "remove alpha/ref", "lift alpha/tired")
}

// VTT-1500
func TestQAItemEffectsAChangedEventSharesNothingWithTheState(t *testing.T) {
	rs := qfxLoadSteps(t, qfxEach(qfxMove("target", "echo", "")), qfxChange(qfxObj{"by": "1"}))
	st := qfxHeld(t)
	before := qfxDump(t, st)
	first, err := rules.Resolve(rs, st, qfxTango("bravo"), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := rules.Resolve(rs, st, qfxTango("bravo"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(first, second, func(a, b *vttv1.Envelope) bool { return proto.Equal(a, b) }) {
		t.Errorf("one use of one state answers %q and then %q", qfxLines(t, first), qfxLines(t, second))
	}
	added := first[2].GetReferenceAdded().GetReference()
	if got := added.GetTally(); got != 6 {
		t.Errorf("the item arrives with %d, want 6: a later step changed its event", got)
	}
	added.EntryId, *added.Tally = "xray", 99
	if qfxDump(t, st) != before {
		t.Error("writing an event of the batch changed the state given")
	}
}

// VTT-1500
func TestQAItemEffectsATallyIsNeverWrittenOutsideItsRange(t *testing.T) {
	for name, step := range map[string]qfxObj{
		"a change": qfxChange(qfxObj{"by": "2147483647"}),
		"an add":   qfxAdd("xray", "echo", "", "2147483647 + 1", "caster"),
	} {
		_, err := rules.Resolve(qfxLoadSteps(t, step), qfxHeld(t), qfxTango(), nil)
		if err == nil || !strings.Contains(err.Error(), "outside the int32 wire range") {
			t.Errorf("%s past the range answers %v", name, err)
		}
	}
}

// VTT-1500 VTT-1501
func TestQAItemEffectsAUseThatAsksChangesTheItemOnceAfterTheReply(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(2,
		qfxDrop(),
		qfxObj{
			"input": "one", "ask": "caster", "question": "Which?", "as": "pick",
			"options": []any{
				qfxObj{"label": "left", "name": "Left"}, qfxObj{"label": "right", "name": "Right"},
			},
		},
		qfxObj{"branch": "pick", "arms": qfxObj{
			"left":  []any{qfxAdd("whiskey", "mike", "down", "1", "caster")},
			"right": []any{qfxChange(qfxObj{"by": "1"})},
		}},
	)))
	st := qfxHeld(t)
	before := qfxDump(t, st)
	asked, err := rules.Resolve(rs, st, qfxTango(), nil)
	if err != nil {
		t.Fatal(err)
	}
	qfxWantLines(t, asked, "asked")
	waiting := asked[0].GetUseAsked()
	waiting.UseId = "use"
	reply := func(option string) ([]*vttv1.Envelope, error) {
		return rules.Continue(rs, st, waiting, &vttv1.Given{
			Ordinal: waiting.GetQuestion().GetOrdinal(), Option: proto.String(option),
		}, nil, func(string, string) bool { return true }, false)
	}
	envs, err := reply("left")
	if err != nil {
		t.Fatal(err)
	}
	qfxWantLines(t, envs, "replied", qfxUsed, "change alpha/ref mike/up 4",
		"remove alpha/ref", "add alpha/whiskey whiskey mike/down 1")
	envs, err = reply("right")
	if err == nil || !strings.Contains(err.Error(), "Whiskey is no longer there.") {
		t.Errorf("the other reply answers %v, want the item gone", err)
	}
	if len(envs) != 0 {
		t.Errorf("a refused reply answers %q", qfxLines(t, envs))
	}
	if qfxDump(t, st) != before {
		t.Error("a use that asks changed the state given")
	}
}

// VTT-1499
func TestQAItemEffectsACostThatIsNotThereAsksNothing(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(7, qfxObj{
		"input": "one", "ask": "caster", "question": "Which?", "as": "pick",
		"options": []any{qfxObj{"label": "left", "name": "Left"}},
	})))
	qfxRefuse(t, rs, qfxHeld(t), qfxTango(), nil, "Whiskey has 6 Charge left, and Tango takes 7.")
}

// VTT-1500
func TestQAItemEffectsAnItemWithNoTallyMovesWithNone(t *testing.T) {
	ability := qfxItemAbility(qfxEach(
		qfxMove("target", "echo", ""), qfxChange(qfxObj{"place": "kilo", "state": "out"}),
		qfxChange(qfxObj{"state": "in"}),
	))
	ability["item"] = qfxObj{"place": "kilo", "form": "hotel"}
	st := qfxItemState(t, map[string]qfxRefs{"alpha": {"ref": qfxPlain("yankee", "kilo", "in")}})
	envs, _ := qfxUseItem(t, qfxMustLoad(t, qfxItemFiles(ability)), st, qfxTango("bravo"), nil)
	qfxWantLines(t, envs, qfxUsed, "remove alpha/ref", "add bravo/ref yankee echo/ -",
		"change bravo/ref kilo/out -", "change bravo/ref kilo/in -")
}

type qfxFaces []int

func (f qfxFaces) Roll(n, _ int) ([]int, int) {
	total := 0
	for _, face := range f[:n] {
		total += face
	}
	return slices.Clone(f[:n]), total
}

// VTT-1500
func TestQAItemEffectsASheetThatHoldsNothingTakesAnItem(t *testing.T) {
	st := qfxHeld(t)
	st.Actors["bravo"].References = nil
	rs := qfxLoadSteps(t, qfxEach(
		qfxMove("target", "echo", ""), qfxAdd("xray", "echo", "", "1", "target"),
	))
	envs, _ := qfxUseItem(t, rs, st, qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "remove alpha/ref", "add bravo/ref whiskey echo/ 6",
		"add bravo/xray xray echo/ 1")
}

// VTT-1498
func TestQAItemEffectsAQuestionIsBoundedByWhatTheUseHasLeft(t *testing.T) {
	rs := qfxMustLoad(t, qfxItemFiles(qfxTallied(1,
		qfxChange(qfxObj{"by": "0 - 2"}),
		qfxObj{
			"input": "number", "ask": "caster", "question": "How many?", "as": "pick",
			"at_least": "0", "at_most": "#item.tally", "none": 0,
		},
		qfxChange(qfxObj{"by": "0 - $pick"}),
	)))
	st := qfxHeld(t)
	asked, err := rules.Resolve(rs, st, qfxTango(), nil)
	if err != nil {
		t.Fatal(err)
	}
	waiting := asked[0].GetUseAsked()
	waiting.UseId = "use"
	sees := func(string, string) bool { return true }
	give := func(n int32) ([]*vttv1.Envelope, error) {
		return rules.Continue(rs, st, waiting, &vttv1.Given{
			Ordinal: waiting.GetQuestion().GetOrdinal(), Number: proto.Int32(n),
		}, nil, sees, false)
	}
	envs, err := give(3)
	if err != nil {
		t.Fatal(err)
	}
	qfxWantLines(t, envs, "replied", qfxUsed, "change alpha/ref mike/up 5",
		"change alpha/ref mike/up 3", "change alpha/ref mike/up 0")
	if envs, err = give(4); err == nil || len(envs) != 0 {
		t.Errorf("four of three answers %q and %v, want it refused", qfxLines(t, envs), err)
	}
}

// VTT-1500
func TestQAItemEffectsARehearsedArmLeavesTheItemToTheArmTaken(t *testing.T) {
	rs := qfxLoadSteps(t,
		qfxObj{"roll": "1d6", "as": "pool"},
		qfxObj{
			"compare": "pool", "is": "at_least", "against": "4",
			"then": "over", "else": "under", "as": "how",
		},
		qfxEach(qfxObj{"branch": "how", "arms": qfxObj{
			"over":  []any{qfxDrop()},
			"under": []any{qfxLet("1 / #item.tally", "n"), qfxMove("target", "mike", "up")},
		}}),
		qfxObj{"branch": "how", "arms": qfxObj{
			"over":  []any{},
			"under": []any{qfxLet("1 / #item.tally", "m"), qfxChange(qfxObj{"state": "down"})},
		}},
	)
	st := qfxHeld(t)
	before := qfxDump(t, st)
	if err := rules.Rehearse(rs, st, qfxTango(), qfxFaces{1}); err != nil {
		t.Errorf("Rehearse: %v", err)
	}
	if qfxDump(t, st) != before {
		t.Error("a rehearsal changed the state given")
	}
}

// VTT-1501
func TestQAItemEffectsANumberThatCannotBeComputedRefusesTheUse(t *testing.T) {
	for name, step := range map[string]qfxObj{
		"a change": qfxChange(qfxObj{"by": "1 / 0"}),
		"an add":   qfxAdd("xray", "echo", "", "1 / 0", "caster"),
	} {
		rs := qfxLoadSteps(t, step)
		envs, err := rules.Resolve(rs, qfxHeld(t), qfxTango(), nil)
		if err == nil || len(envs) != 0 || !strings.Contains(err.Error(), "division by zero") {
			t.Errorf("%s answers %q and %v, want it refused", name, qfxLines(t, envs), err)
		}
	}
}
