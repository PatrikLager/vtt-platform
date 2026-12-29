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

// qadrdWorld holds two party members, papa and quebec, and two that are not,
// romeo and sierra, side by side on one open scene.
func qadrdWorld() *engine.State {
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
	return st
}

func qadrdOperand(
	scope vttv1.AbilityUsed_Operand_Scope, kind vttv1.AbilityUsed_Operand_Kind,
	key string,
) *vttv1.AbilityUsed_Operand {
	return &vttv1.AbilityUsed_Operand{Scope: scope, Kind: kind, Key: key, Value: 3}
}

var (
	qadrdOfCaster = qadrdOperand(vttv1.AbilityUsed_Operand_SCOPE_CASTER,
		vttv1.AbilityUsed_Operand_KIND_NUMBER, "alfa")
	qadrdOfCasterNow = qadrdOperand(vttv1.AbilityUsed_Operand_SCOPE_CASTER,
		vttv1.AbilityUsed_Operand_KIND_CURRENT, "echo")
	qadrdOfTarget = qadrdOperand(vttv1.AbilityUsed_Operand_SCOPE_TARGET,
		vttv1.AbilityUsed_Operand_KIND_NUMBER, "bravo")
	qadrdOfItem = qadrdOperand(vttv1.AbilityUsed_Operand_SCOPE_ITEM,
		vttv1.AbilityUsed_Operand_KIND_NUMBER, "golf")
	qadrdOfName = qadrdOperand(vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED,
		vttv1.AbilityUsed_Operand_KIND_UNSPECIFIED, "kilo")
)

func qadrdReading(
	name, target string, operands ...*vttv1.AbilityUsed_Operand,
) *vttv1.AbilityUsed_Reading {
	return &vttv1.AbilityUsed_Reading{
		Expression: name, Value: 2, TargetId: target, Operands: operands,
	}
}

// qadrdUse is a use by user on targets with one roll made for no target,
// holding readings, and one roll made for each target, holding each of
// perTarget made for that target.
func qadrdUse(
	user string, targets []string, shared []*vttv1.AbilityUsed_Reading,
	perTarget func(target string) []*vttv1.AbilityUsed_Reading,
) *vttv1.Envelope {
	u := &vttv1.AbilityUsed{
		ActorId: user, AbilityId: "victor", TargetIds: targets,
		OutcomeSummary: "victor on them",
	}
	u.Rolls = append(u.Rolls, &vttv1.AbilityUsed_Roll{
		Expression: "4d6", Results: []int32{6, 2, 5, 3},
		Sides: []int32{6, 6, 6, 6}, Total: 16, Readings: shared,
	})
	for _, target := range targets {
		var readings []*vttv1.AbilityUsed_Reading
		if perTarget != nil {
			readings = perTarget(target)
		}
		u.Rolls = append(u.Rolls, &vttv1.AbilityUsed_Roll{
			Expression: "2d8", Results: []int32{7, 1}, Sides: []int32{8, 8},
			Total: 8, TargetId: target, Readings: readings,
		})
	}
	return &vttv1.Envelope{
		EventId: "e-use", Sequence: 50, SessionId: "sess",
		Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: u},
	}
}

// qadrdSent is the AbilityUsed a viewer through eyes is sent for env.
func qadrdSent(
	t *testing.T, eyes perceive.Eyes, env *vttv1.Envelope,
) *vttv1.AbilityUsed {
	t.Helper()
	world := qadrdWorld()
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

var qadrdViewers = map[string]perceive.Eyes{
	"player":    {Controller: "p1"},
	"spectator": {Shoulder: "papa"},
}

// qadrdNames is each reading of r as its expression and its target.
func qadrdNames(r *vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, g := range r.GetReadings() {
		out = append(out, g.GetExpression()+"@"+g.GetTargetId())
	}
	return out
}

func qadrdCheck(
	t *testing.T, what string, r *vttv1.AbilityUsed_Roll, want ...string,
) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := qadrdNames(r); !slices.Equal(got, want) {
		t.Errorf("%s: readings sent\n got %q\nwant %q", what, got, want)
	}
	if len(r.GetResults()) == 0 || r.GetTotal() == 0 {
		t.Errorf("%s: the roll lost its dice or its total: %v", what, r)
	}
}

// qadrdShared is one reading of each kind made for no target, in an order
// that puts a withheld one between two that are sent.
func qadrdShared() []*vttv1.AbilityUsed_Reading {
	return []*vttv1.AbilityUsed_Reading{
		qadrdReading("dice", ""),
		qadrdReading("name", "", qadrdOfName),
		qadrdReading("caster", "", qadrdOfCaster),
		qadrdReading("caster and name", "", qadrdOfCaster, qadrdOfName),
		qadrdReading("item", "", qadrdOfItem),
		qadrdReading("current", "", qadrdOfCasterNow),
		qadrdReading("last", ""),
	}
}

// VTT-1398
func TestQADRDAReadingOfDiceAloneIsSentAndOneOfABoundNumberNever(t *testing.T) {
	for viewer, eyes := range qadrdViewers {
		for _, user := range []string{"papa", "quebec", "romeo"} {
			env := qadrdUse(user, []string{"sierra"}, qadrdShared(), nil)
			got := qadrdSent(t, eyes, env)
			if len(got.GetRolls()) != 2 {
				t.Fatalf("%s: sent %d rolls, want 2", viewer, len(got.GetRolls()))
			}
			names := qadrdNames(got.GetRolls()[0])
			if !slices.Contains(names, "dice@") ||
				!slices.Contains(names, "last@") {
				t.Errorf("%s, %s uses: a reading of dice alone is withheld: %q",
					viewer, user, names)
			}
			if slices.Contains(names, "name@") ||
				slices.Contains(names, "caster and name@") {
				t.Errorf("%s, %s uses: a reading of a bound number is sent: %q",
					viewer, user, names)
			}
		}
	}
}

// VTT-1398
func TestQADRDAReadingOfTheUsersSheetIsSentOfAPartyMembersUse(t *testing.T) {
	for viewer, eyes := range qadrdViewers {
		for _, user := range []string{"papa", "quebec"} {
			env := qadrdUse(user, []string{"romeo"}, qadrdShared(), nil)
			got := qadrdSent(t, eyes, env)
			qadrdCheck(t, viewer+", "+user+" uses", got.GetRolls()[0],
				"dice@", "caster@", "item@", "current@", "last@")
		}
		env := qadrdUse("romeo", []string{"papa"}, qadrdShared(), nil)
		got := qadrdSent(t, eyes, env)
		qadrdCheck(t, viewer+", romeo uses", got.GetRolls()[0], "dice@", "last@")
	}
}

// VTT-1398
func TestQADRDAReadingOfATargetsSheetGoesByTheReadingsOwnTarget(t *testing.T) {
	targets := []string{"romeo", "papa", "sierra", "quebec"}
	var shared []*vttv1.AbilityUsed_Reading
	for _, target := range targets {
		shared = append(shared,
			qadrdReading("target", target, qadrdOfTarget),
			qadrdReading("dice", target),
			qadrdReading("both", target, qadrdOfCaster, qadrdOfTarget))
	}
	perTarget := func(target string) []*vttv1.AbilityUsed_Reading {
		return []*vttv1.AbilityUsed_Reading{
			qadrdReading("target", target, qadrdOfTarget),
			qadrdReading("name", target, qadrdOfTarget, qadrdOfName),
		}
	}
	for viewer, eyes := range qadrdViewers {
		got := qadrdSent(t, eyes, qadrdUse("quebec", targets, shared, perTarget))
		if len(got.GetRolls()) != 5 {
			t.Fatalf("%s: sent %d rolls, want 5", viewer, len(got.GetRolls()))
		}
		qadrdCheck(t, viewer+", a party member uses", got.GetRolls()[0],
			"dice@romeo",
			"target@papa", "dice@papa", "both@papa",
			"dice@sierra",
			"target@quebec", "dice@quebec", "both@quebec")
		qadrdCheck(t, viewer+", roll for romeo", got.GetRolls()[1])
		qadrdCheck(t, viewer+", roll for papa", got.GetRolls()[2], "target@papa")
		qadrdCheck(t, viewer+", roll for sierra", got.GetRolls()[3])
		qadrdCheck(t, viewer+", roll for quebec", got.GetRolls()[4],
			"target@quebec")

		got = qadrdSent(t, eyes, qadrdUse("romeo", targets, shared, perTarget))
		qadrdCheck(t, viewer+", one that is no party member uses",
			got.GetRolls()[0],
			"dice@romeo",
			"target@papa", "dice@papa",
			"dice@sierra",
			"target@quebec", "dice@quebec")
	}
}

// VTT-1398
func TestQADRDASentReadingIsSentWhole(t *testing.T) {
	for viewer, eyes := range qadrdViewers {
		shared := []*vttv1.AbilityUsed_Reading{
			qadrdReading("both", "papa", qadrdOfCaster, qadrdOfTarget),
		}
		env := qadrdUse("quebec", []string{"papa"}, shared, nil)
		got := qadrdSent(t, eyes, env).GetRolls()[0].GetReadings()
		if len(got) != 1 || !proto.Equal(got[0], shared[0]) {
			t.Errorf("%s: sent %v, want the reading as recorded", viewer, got)
		}
	}
}

// VTT-1398
func TestQADRDWithholdingAReadingLeavesTheSharedEventWhole(t *testing.T) {
	for viewer, eyes := range qadrdViewers {
		env := qadrdUse("romeo", []string{"sierra"}, qadrdShared(), nil)
		whole := proto.Clone(env)
		got := qadrdSent(t, eyes, env)
		if n := len(got.GetRolls()[0].GetReadings()); n != 2 {
			t.Fatalf("%s: sent %d readings, want the two of dice alone: %s",
				viewer, n, fmt.Sprint(qadrdNames(got.GetRolls()[0])))
		}
		if !proto.Equal(env, whole) {
			t.Errorf("%s: making the copy changed the shared event:\n%v", viewer,
				env)
		}
	}
}
