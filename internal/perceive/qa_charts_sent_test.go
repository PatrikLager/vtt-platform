package perceive_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

type qachTable struct {
	t     *testing.T
	eyes  perceive.Eyes
	world *engine.State
	shown *engine.State
	pr    *perceive.Projection
	seq   int64
}

func qachSeat(t *testing.T) *qachTable {
	t.Helper()
	eyes := perceive.Eyes{Controller: "p1"}
	tb := &qachTable{t: t, eyes: eyes, world: engine.NewState(), shown: engine.NewState()}
	tb.pr = perceive.New(eyes, nil)
	return tb
}

func (tb *qachTable) send(env *vttv1.Envelope) []*vttv1.Envelope {
	tb.t.Helper()
	tb.seq++
	env.Sequence = tb.seq
	if err := engine.Apply(tb.world, env); err != nil {
		tb.t.Fatalf("the world refuses %v: %v", env, err)
	}
	frames := tb.pr.Event(tb.eyes, env, tb.shown, tb.world)
	for _, f := range frames {
		if err := engine.Apply(tb.shown, f); err != nil {
			tb.t.Fatalf("the seat's fold refuses %v: %v", f, err)
		}
	}
	return frames
}

func (tb *qachTable) add(a *vttv1.Actor) {
	tb.t.Helper()
	tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}}})
}

func (tb *qachTable) place(actor string, x int32) {
	tb.t.Helper()
	tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
		TokenId: "t-" + actor, SceneId: "s", ActorId: actor, Position: &vttv1.GridPosition{X: x, Y: 0},
	}}})
}

func qachSheet(id string, kind vttv1.ActorKind, golf int32, held string, sierra int32) *vttv1.Actor {
	a := &vttv1.Actor{ActorId: id, Name: "N-" + id, Kind: kind}
	if golf != 0 {
		a.Attributes = map[string]int32{"golf": golf}
	}
	if held != "" {
		a.Categories = map[string]string{"quebec": held}
	}
	if sierra != 0 {
		a.PerValue = map[string]*vttv1.PerValue{
			"sierra": {Numbers: map[string]int32{"zulu": sierra, "mike": sierra + 1}},
		}
	}
	return a
}

func qachOpen(t *testing.T) *qachTable {
	t.Helper()
	tb := qachSeat(t)
	tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{SceneId: "s", Name: "S", GridWidth: 9, GridHeight: 3},
	}})
	mine := qachSheet("mine", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, 3, "zulu", 10)
	tb.add(mine)
	tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
		ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: "mine", ParticipantId: "p1", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		},
	}})
	tb.place("mine", 0)
	return tb
}

func qachSentWith(t *testing.T, tb *qachTable, id string, want *vttv1.Actor) {
	t.Helper()
	got := tb.shown.Actors[id]
	if got == nil {
		t.Fatalf("the seat's fold holds no %s", id)
	}
	sent := &vttv1.Actor{
		Attributes: got.GetAttributes(), Categories: got.GetCategories(), PerValue: got.GetPerValue(),
	}
	sheet := &vttv1.Actor{
		Attributes: want.GetAttributes(), Categories: want.GetCategories(), PerValue: want.GetPerValue(),
	}
	if !proto.Equal(sent, sheet) {
		t.Errorf("the seat holds %s as %v, want %v", id, sent, sheet)
	}
}

// VTT-1423
func TestQACHASeatIsSentCategoriesExactlyWithThatActorsNumbers(t *testing.T) {
	party := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	other := vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	none := &vttv1.Actor{}
	tb := qachOpen(t)
	qachSentWith(t, tb, "mine", qachSheet("mine", party, 3, "zulu", 10))

	tb.add(qachSheet("beast", other, 4, "mike", 20))
	tb.place("beast", 1)
	qachSentWith(t, tb, "beast", none)

	tb.add(qachSheet("friend", party, 5, "alpha", 30))
	qachSentWith(t, tb, "friend", none)
	tb.place("friend", 2)
	qachSentWith(t, tb, "friend", qachSheet("friend", party, 5, "alpha", 30))

	tb.add(qachSheet("wordy", party, 0, "mike", 0))
	qachSentWith(t, tb, "wordy", none)
	tb.place("wordy", 3)
	qachSentWith(t, tb, "wordy", qachSheet("wordy", party, 0, "mike", 0))

	tb.add(qachSheet("counted", party, 0, "", 40))
	qachSentWith(t, tb, "counted", none)
	tb.place("counted", 4)
	qachSentWith(t, tb, "counted", qachSheet("counted", party, 0, "", 40))
}

// VTT-1525
func TestQACHAnActorAddedAgainWithAnotherCategoryAloneIsSentAsItNowIs(t *testing.T) {
	party := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	again := map[string]*vttv1.Actor{
		"another category":     qachSheet("friend", party, 5, "mike", 30),
		"another number per":   qachSheet("friend", party, 5, "alpha", 31),
		"no category any more": qachSheet("friend", party, 5, "", 30),
		"no number per value":  qachSheet("friend", party, 5, "alpha", 0),
		"the same sheet":       qachSheet("friend", party, 5, "alpha", 30),
	}
	for name, second := range again {
		t.Run(name, func(t *testing.T) {
			tb := qachOpen(t)
			tb.add(qachSheet("friend", party, 5, "alpha", 30))
			tb.place("friend", 2)
			tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenRemoved{
				TokenRemoved: &vttv1.TokenRemoved{TokenId: "t-friend"},
			}})
			tb.send(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorRemoved{
				ActorRemoved: &vttv1.ActorRemoved{ActorId: "friend"},
			}})
			tb.add(second)
			tb.place("friend", 2)
			qachSentWith(t, tb, "friend", second)
		})
	}
}

func qachLooked(target string, operands ...*vttv1.AbilityUsed_Operand) *vttv1.AbilityUsed_Lookup {
	return &vttv1.AbilityUsed_Lookup{
		Chart: "c-" + target, Word: "w", TargetId: target,
		Numbers: []*vttv1.AbilityUsed_Lookup_Number{{Name: "x", Value: 7}},
		Keys: []*vttv1.AbilityUsed_Lookup_Key{
			{Name: "n", Number: 4},
			{Name: "q", Word: "zulu", Operands: operands},
		},
	}
}

func qachRead(scope vttv1.AbilityUsed_Operand_Scope, kind vttv1.AbilityUsed_Operand_Kind, key string) *vttv1.AbilityUsed_Operand {
	return &vttv1.AbilityUsed_Operand{Scope: scope, Kind: kind, Key: key, Word: "zulu", Value: 1}
}

// VTT-1424
func TestQACHALookupIsSentOnlyWhenEveryValueItReadIs(t *testing.T) {
	caster := vttv1.AbilityUsed_Operand_SCOPE_CASTER
	target := vttv1.AbilityUsed_Operand_SCOPE_TARGET
	item := vttv1.AbilityUsed_Operand_SCOPE_ITEM
	unscoped := vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED
	category := vttv1.AbilityUsed_Operand_KIND_CATEGORY
	number := vttv1.AbilityUsed_Operand_KIND_NUMBER
	unkind := vttv1.AbilityUsed_Operand_KIND_UNSPECIFIED
	type one struct {
		lookup  *vttv1.AbilityUsed_Lookup
		byParty bool
		byOther bool
		what    string
	}
	both := qachLooked("friend", qachRead(target, category, "quebec"))
	both.Keys[0].Operands = []*vttv1.AbilityUsed_Operand{qachRead(caster, number, "golf")}
	named := qachLooked("friend", qachRead(target, category, "quebec"))
	named.Keys[0].Operands = []*vttv1.AbilityUsed_Operand{{Scope: unscoped, Kind: unkind, Key: "r", Value: 4}}
	cases := []one{
		{qachLooked("beast", qachRead(target, category, "quebec")), false, false, "a creature's category"},
		{qachLooked("friend", qachRead(target, category, "quebec")), true, true, "a party member's category"},
		{qachLooked("beast", qachRead(target, number, "sierra")), false, false, "a creature's number per value"},
		{qachLooked("friend", qachRead(target, number, "sierra")), true, true, "a party member's number per value"},
		{qachLooked("beast", qachRead(caster, category, "quebec")), true, false, "the user's category"},
		{qachLooked("beast", qachRead(item, category, "uniform")), true, false, "the item's category"},
		{qachLooked("friend", qachRead(unscoped, unkind, "r")), false, false, "a bound name"},
		{qachLooked("beast"), true, true, "no sheet at all"},
		{qachLooked("friend", qachRead(target, category, "quebec"), qachRead(caster, category, "quebec")), true, false, "a target's and the user's"},
		{both, true, false, "the user's under one key and a target's under the other"},
		{named, false, false, "a bound name under one key and a party member's under the other"},
		{qachLooked("beast", qachRead(caster, category, "quebec"), qachRead(target, number, "sierra")), false, false, "the user's and a creature's"},
	}
	for user, byParty := range map[string]bool{"friend2": true, "beast2": false} {
		tb := qachOpen(t)
		tb.add(qachSheet("beast", vttv1.ActorKind_ACTOR_KIND_NON_PARTY, 4, "zulu", 20))
		tb.place("beast", 1)
		tb.add(qachSheet("friend", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, 5, "zulu", 30))
		tb.place("friend", 2)
		tb.add(qachSheet("friend2", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, 5, "zulu", 30))
		tb.place("friend2", 3)
		tb.add(qachSheet("beast2", vttv1.ActorKind_ACTOR_KIND_NON_PARTY, 4, "zulu", 20))
		tb.place("beast2", 4)
		used := &vttv1.AbilityUsed{
			ActorId: user, AbilityId: "m", TargetIds: []string{"beast", "friend"},
			OutcomeSummary: "m",
		}
		var want []*vttv1.AbilityUsed_Lookup
		for i, c := range cases {
			l := proto.Clone(c.lookup).(*vttv1.AbilityUsed_Lookup)
			l.Chart = l.Chart + "-" + string(rune('a'+i))
			used.Lookups = append(used.Lookups, l)
			if (byParty && c.byParty) || (!byParty && c.byOther) {
				want = append(want, l)
			}
		}
		env := &vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: used}}
		whole := proto.Clone(used).(*vttv1.AbilityUsed)
		frames := tb.send(env)
		var sent *vttv1.AbilityUsed
		for _, f := range frames {
			if u := f.GetAbilityUsed(); u != nil {
				sent = u
			}
		}
		if sent == nil {
			t.Fatalf("a use by %s in sight sent the seat no AbilityUsed among %d frames", user, len(frames))
		}
		if !proto.Equal(used, whole) {
			t.Errorf("the world's own event was changed by the cut")
		}
		got := map[string]bool{}
		for _, l := range sent.GetLookups() {
			got[l.GetChart()] = true
		}
		for i, c := range cases {
			chart := used.GetLookups()[i].GetChart()
			stands := (byParty && c.byParty) || (!byParty && c.byOther)
			if got[chart] != stands {
				t.Errorf("a use by %s: a lookup that read %s is sent = %v, want %v", user, c.what, got[chart], stands)
			}
		}
		if len(sent.GetLookups()) != len(want) {
			t.Fatalf("a use by %s: sent %d lookups, want %d", user, len(sent.GetLookups()), len(want))
		}
		for i := range want {
			if !proto.Equal(sent.GetLookups()[i], want[i]) {
				t.Errorf("a use by %s: lookup %d sent as %v, want %v whole and in order", user, i, sent.GetLookups()[i], want[i])
			}
		}
	}
}
