package perceive_test

import (
	"fmt"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

const (
	qaucCaster = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	qaucTarget = vttv1.AbilityUsed_Operand_SCOPE_TARGET
	qaucItem   = vttv1.AbilityUsed_Operand_SCOPE_ITEM
)

// qaucWorld holds two party members, papa and quebec, and four that are not:
// romeo and sierra, whom nobody holds, and uniform and whiskey, whom the
// player holds, whiskey with no kind. All stand side by side on one open scene.
func qaucWorld() *engine.State {
	st := engine.NewState()
	st.Scenes["s"] = engine.Scene{ID: "s", Name: "S", GridWidth: 9, GridHeight: 9}
	add := func(id string, x int32, kind vttv1.ActorKind, holders ...string) {
		a := &vttv1.Actor{
			ActorId: id, Name: "Name of " + id, Kind: kind,
			ControllerIds: holders,
		}
		if len(holders) > 0 {
			a.ControllerId = holders[0]
		}
		st.Actors[id] = a
		st.Tokens["t-"+id] = engine.Token{
			ID: "t-" + id, SceneID: "s", ActorID: id, X: x, Y: 2,
			Name: "Token of " + id,
		}
	}
	add("papa", 1, vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "p1")
	add("quebec", 2, vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "p2")
	add("romeo", 3, vttv1.ActorKind_ACTOR_KIND_NON_PARTY)
	add("sierra", 4, vttv1.ActorKind_ACTOR_KIND_NON_PARTY)
	add("uniform", 5, vttv1.ActorKind_ACTOR_KIND_NON_PARTY, "p1")
	add("whiskey", 6, vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED, "p1")
	return st
}

func qaucOperand(
	scope vttv1.AbilityUsed_Operand_Scope, key string, value int32,
	parts ...*vttv1.AbilityUsed_Operand_Part,
) *vttv1.AbilityUsed_Operand {
	return &vttv1.AbilityUsed_Operand{
		Scope: scope, Kind: vttv1.AbilityUsed_Operand_KIND_NUMBER,
		Key: key, Value: value, Parts: parts,
	}
}

// qaucUse is the whole record of a use by user on targets: each target has a
// roll and a compared roll, and each roll an operand of every scope.
func qaucUse(user string, targets ...string) *vttv1.Envelope {
	u := &vttv1.AbilityUsed{
		ActorId: user, AbilityId: "victor", TargetIds: targets,
		OutcomeSummary: "victor on them: yes, rolled 40",
		ReferenceId:    "r-one", EntryId: "tango",
	}
	for i, target := range targets {
		n := int32(i)
		u.Rolls = append(u.Rolls, &vttv1.AbilityUsed_Roll{
			Expression: "1d20 + 1d4 + @caster.delta + @target.bravo + " +
				"@item.golf + #caster.echo",
			Results: []int32{15 + n, 3}, Sides: []int32{20, 4},
			Total: 99 + n, TargetId: target,
			Operands: []*vttv1.AbilityUsed_Operand{
				qaucOperand(qaucCaster, "delta", 31,
					&vttv1.AbilityUsed_Operand_Part{Name: "Kilo", Value: 20},
					&vttv1.AbilityUsed_Operand_Part{Name: "Lima", Value: 11}),
				qaucOperand(qaucTarget, "bravo", 43+n,
					&vttv1.AbilityUsed_Operand_Part{Name: "Mike", Value: 43 + n}),
				qaucOperand(qaucItem, "golf", 4),
				qaucOperand(qaucCaster, "echo", 7),
			},
		})
		u.Compared = append(u.Compared, &vttv1.AbilityUsed_Roll{
			Expression: "@target.hotel + 1d6", Results: []int32{5},
			Sides: []int32{6}, Total: 70 + n, TargetId: target,
			Operands: []*vttv1.AbilityUsed_Operand{
				qaucOperand(qaucTarget, "hotel", 65+n),
			},
		})
		u.Outcomes = append(u.Outcomes, &vttv1.AbilityUsed_Outcome{
			TargetId: target, Result: "yes", Total: 99 + n,
		})
	}
	return &vttv1.Envelope{
		EventId: "e-use", Sequence: 50, SessionId: "sess",
		Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: u},
	}
}

// qaucSent is the AbilityUsed a viewer through eyes is sent for env.
func qaucSent(
	t *testing.T, eyes perceive.Eyes, env *vttv1.Envelope,
) *vttv1.AbilityUsed {
	t.Helper()
	world := qaucWorld()
	pr := perceive.New(eyes, nil)
	shown := engine.NewState()
	for _, frame := range pr.Perch(eyes, shown, world, 49) {
		if err := engine.Apply(shown, frame); err != nil {
			t.Fatalf("the viewer's fold refuses a frame: %v", err)
		}
	}
	var used *vttv1.AbilityUsed
	for _, frame := range pr.Event(eyes, env, shown, world) {
		if u := frame.GetAbilityUsed(); u != nil {
			if used != nil {
				t.Fatal("the viewer is sent two AbilityUsed")
			}
			used = u
		}
	}
	if used == nil {
		t.Fatal("the viewer is sent no AbilityUsed: the fixture hides the use")
	}
	return used
}

// qaucViewers are a player who holds papa and a spectator at papa's shoulder.
var qaucViewers = map[string]perceive.Eyes{
	"player":    {Controller: "p1"},
	"spectator": {Shoulder: "papa"},
}

// qaucKeys is each operand of r as scope, key, value and its parts' names.
func qaucKeys(r *vttv1.AbilityUsed_Roll) []string {
	var out []string
	for _, o := range r.GetOperands() {
		one := fmt.Sprintf("%s %s %02d", o.GetScope(), o.GetKey(), o.GetValue())
		for _, p := range o.GetParts() {
			one += " " + p.GetName()
		}
		out = append(out, one)
	}
	return out
}

const (
	qaucDelta = "SCOPE_CASTER delta 31 Kilo Lima"
	qaucGolf  = "SCOPE_ITEM golf 04"
	qaucEcho  = "SCOPE_CASTER echo 07"
)

// qaucCheckRoll holds a cut roll to its dice, target and total, to the
// operands wanted, and to its sizes when none of its four was cut (VTT-1251).
func qaucCheckRoll(
	t *testing.T, r *vttv1.AbilityUsed_Roll, n int32, target string,
	want []string,
) {
	t.Helper()
	var sides []int32
	if len(want) == 4 {
		sides = []int32{20, 4}
	}
	if r.GetTargetId() != target || r.GetTotal() != 99+n ||
		!slices.Equal(r.GetResults(), []int32{15 + n, 3}) ||
		!slices.Equal(r.GetSides(), sides) ||
		r.GetExpression() != "1d20 + 1d4 + @caster.delta + @target.bravo + "+
			"@item.golf + #caster.echo" {
		t.Errorf("the roll for %s lost what every viewer is sent: %v", target, r)
	}
	if got := qaucKeys(r); !slices.Equal(got, want) {
		t.Errorf("the roll for %s: operands\n got %q\nwant %q", target, got, want)
	}
}

// VTT-1246
func TestQAUCAPlayerOrASpectatorIsSentNoCompared(t *testing.T) {
	uses := map[string]*vttv1.Envelope{
		"a party member on one that is not": qaucUse("papa", "romeo"),
		"one that is not on a party member": qaucUse("romeo", "papa"),
		"a party member on a party member":  qaucUse("quebec", "papa"),
		"one that is not on another":        qaucUse("romeo", "sierra"),
	}
	for viewer, eyes := range qaucViewers {
		for name, env := range uses {
			got := qaucSent(t, eyes, env)
			if len(got.GetCompared()) != 0 {
				t.Errorf("%s, %s: sent compared %v", viewer, name,
					got.GetCompared())
			}
			if got.GetOutcomeSummary() != "victor on them: yes, rolled 40" ||
				len(got.GetOutcomes()) != 1 || len(got.GetRolls()) != 1 {
				t.Errorf("%s, %s: the copy lost more: %v", viewer, name, got)
			}
		}
	}
}

// VTT-1247 VTT-1248
func TestQAUCAPartyMembersUseOnOneThatIsNotKeepsTheUsersValues(t *testing.T) {
	for viewer, eyes := range qaucViewers {
		for _, user := range []string{"papa", "quebec"} {
			got := qaucSent(t, eyes, qaucUse(user, "romeo", "sierra"))
			if len(got.GetRolls()) != 2 {
				t.Fatalf("%s: sent %d rolls, want 2", viewer, len(got.GetRolls()))
			}
			want := []string{qaucDelta, qaucGolf, qaucEcho}
			qaucCheckRoll(t, got.GetRolls()[0], 0, "romeo", want)
			qaucCheckRoll(t, got.GetRolls()[1], 1, "sierra", want)
			if got.GetReferenceId() != "r-one" || got.GetEntryId() != "tango" {
				t.Errorf("%s, %s uses: reference %q entry %q, want both kept",
					viewer, user, got.GetReferenceId(), got.GetEntryId())
			}
		}
	}
}

// VTT-1247 VTT-1248
func TestQAUCAUseByOneThatIsNoPartyMemberKeepsOnlyAPartyTargetsValues(
	t *testing.T,
) {
	for viewer, eyes := range qaucViewers {
		got := qaucSent(t, eyes, qaucUse("romeo", "sierra", "quebec", "papa"))
		if len(got.GetRolls()) != 3 {
			t.Fatalf("%s: sent %d rolls, want 3", viewer, len(got.GetRolls()))
		}
		qaucCheckRoll(t, got.GetRolls()[0], 0, "sierra", nil)
		qaucCheckRoll(t, got.GetRolls()[1], 1, "quebec",
			[]string{"SCOPE_TARGET bravo 44 Mike"})
		qaucCheckRoll(t, got.GetRolls()[2], 2, "papa",
			[]string{"SCOPE_TARGET bravo 45 Mike"})
		if got.GetReferenceId() != "" || got.GetEntryId() != "" {
			t.Errorf("%s: reference %q entry %q, want neither", viewer,
				got.GetReferenceId(), got.GetEntryId())
		}
	}
}

// VTT-1247
func TestQAUCATargetsValueIsKeptOnlyInTheRollMadeForAPartyMember(t *testing.T) {
	for viewer, eyes := range qaucViewers {
		got := qaucSent(t, eyes, qaucUse("quebec", "romeo", "papa"))
		if len(got.GetRolls()) != 2 {
			t.Fatalf("%s: sent %d rolls, want 2", viewer, len(got.GetRolls()))
		}
		qaucCheckRoll(t, got.GetRolls()[0], 0, "romeo",
			[]string{qaucDelta, qaucGolf, qaucEcho})
		qaucCheckRoll(t, got.GetRolls()[1], 1, "papa", []string{
			qaucDelta, "SCOPE_TARGET bravo 44 Mike", qaucGolf, qaucEcho,
		})
	}
}

// VTT-1246 VTT-1247 VTT-1248
func TestQAUCCuttingAViewersCopyLeavesTheSharedEventWhole(t *testing.T) {
	for viewer, eyes := range qaucViewers {
		env := qaucUse("romeo", "sierra", "papa")
		whole := proto.Clone(env)
		got := qaucSent(t, eyes, env)
		if len(got.GetCompared()) != 0 {
			t.Fatalf("%s: the copy was not cut, so this shows nothing", viewer)
		}
		if !proto.Equal(env, whole) {
			t.Errorf("%s: making the copy changed the shared event:\n%v", viewer,
				env)
		}
	}
}

// VTT-1247 VTT-1248
func TestQAUCHoldingAnActorThatIsNoPartyMemberKeepsNothingOfIt(t *testing.T) {
	for viewer, eyes := range qaucViewers {
		for _, user := range []string{"uniform", "whiskey"} {
			got := qaucSent(t, eyes, qaucUse(user, "romeo", "papa"))
			if len(got.GetRolls()) != 2 {
				t.Fatalf("%s: sent %d rolls, want 2", viewer, len(got.GetRolls()))
			}
			qaucCheckRoll(t, got.GetRolls()[0], 0, "romeo", nil)
			qaucCheckRoll(t, got.GetRolls()[1], 1, "papa",
				[]string{"SCOPE_TARGET bravo 44 Mike"})
			if got.GetReferenceId() != "" || got.GetEntryId() != "" {
				t.Errorf("%s, %s uses: reference %q entry %q, want neither",
					viewer, user, got.GetReferenceId(), got.GetEntryId())
			}
			back := qaucSent(t, eyes, qaucUse("papa", user))
			qaucCheckRoll(t, back.GetRolls()[0], 0, user,
				[]string{qaucDelta, qaucGolf, qaucEcho})
		}
	}
}
