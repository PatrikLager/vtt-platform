package perceive

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// worded is a with the category golf at word and quebec as one number over
// base for each of two values.
func worded(a *vttv1.Actor, word string, base int32) *vttv1.Actor {
	a.Attributes = map[string]int32{"kilo": 4}
	a.Categories = map[string]string{"golf": word}
	a.PerValue = map[string]*vttv1.PerValue{"quebec": {Numbers: map[string]int32{"alfa": base, "bravo": base + 1}}}
	return a
}

func rogueAs(word string, base int32) *vttv1.Actor {
	return worded(&vttv1.Actor{ActorId: "rogue", Name: "Rogue", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}, word, base)
}

// wordedLog is sheetLog with the rogue and the goblin holding a category and
// a number per value of it.
func wordedLog() []*vttv1.Envelope {
	log := sheetLog()
	for _, env := range log {
		a := env.GetActorAdded().GetActor()
		if a.GetActorId() == "rogue" {
			worded(a, "alfa", 1).Resources = nil
		}
		if a.GetActorId() == "goblin" {
			worded(a, "bravo", 7)
		}
	}
	return log
}

// sentThrough folds log for eyes as a seat does, and answers what the seat
// holds, what the world holds, and the frames of the last event, each as its
// payload's type and the actor it names.
func sentThrough(t *testing.T, eyes Eyes, log []*vttv1.Envelope) (shown, world *engine.State, last []string) {
	t.Helper()
	world, shown = engine.NewState(), engine.NewState()
	pr := New(eyes, nil)
	for _, env := range log {
		if err := engine.Apply(world, env); err != nil {
			t.Fatalf("the world refuses seq %d: %v", env.GetSequence(), err)
		}
		last = nil
		for _, f := range pr.Event(eyes, env, shown, world) {
			if err := engine.Apply(shown, f); err != nil {
				t.Fatalf("frame %T of seq %d does not fold: %v", f.GetPayload(), env.GetSequence(), err)
			}
			last = append(last, fmt.Sprintf("%T %s%s", f.GetPayload(), f.GetActorRemoved().GetActorId(),
				f.GetActorAdded().GetActor().GetActorId()))
		}
	}
	return shown, world, last
}

func sameNumbers(a, b map[string]*vttv1.PerValue) bool {
	return maps.EqualFunc(a, b, func(x, y *vttv1.PerValue) bool { return maps.Equal(x.GetNumbers(), y.GetNumbers()) })
}

// VTT-1525, VTT-1423
func TestACategoryIsSentAsThatActorsNumbersAre(t *testing.T) {
	for _, eyes := range everyLog {
		shown, world, _ := sentThrough(t, eyes, wordedLog())
		got, whole := shown.Actors["rogue"], world.Actors["rogue"]
		if !maps.Equal(got.GetCategories(), whole.GetCategories()) || !sameNumbers(got.GetPerValue(), whole.GetPerValue()) ||
			!maps.Equal(got.GetAttributes(), whole.GetAttributes()) || len(got.GetCategories())*len(got.GetPerValue()) == 0 {
			t.Errorf("%+v holds the rogue as %v, want its numbers and both maps as the world's: %v", eyes, got, whole)
		}
		seen := shown.Actors["goblin"]
		if seen == nil || len(seen.GetAttributes())+len(seen.GetCategories())+len(seen.GetPerValue()) != 0 {
			t.Errorf("%+v holds the goblin, a creature in sight, as %v, want none of its numbers or of either map", eyes, seen)
		}
	}
	afresh := []string{"*vttv1.Envelope_ActorRemoved rogue", "*vttv1.Envelope_ActorAdded rogue"}
	for name, c := range map[string]struct {
		again *vttv1.Actor
		want  []string
	}{
		"as it was":                         {rogueAs("alfa", 1), nil},
		"with another category":             {rogueAs("bravo", 1), afresh},
		"with another number per value":     {rogueAs("alfa", 2), afresh},
		"with no category":                  {func() *vttv1.Actor { a := rogueAs("alfa", 1); a.Categories = nil; return a }(), afresh},
		"with no number per value":          {func() *vttv1.Actor { a := rogueAs("alfa", 1); a.PerValue = nil; return a }(), afresh},
		"with a number for one value fewer": {func() *vttv1.Actor { a := rogueAs("alfa", 1); delete(a.PerValue["quebec"].Numbers, "bravo"); return a }(), afresh},
	} {
		log := append(wordedLog(), stamped(30,
			&vttv1.Envelope{Payload: &vttv1.Envelope_TokenRemoved{TokenRemoved: &vttv1.TokenRemoved{TokenId: "t-rogue"}}},
			&vttv1.Envelope{Payload: &vttv1.Envelope_ActorRemoved{ActorRemoved: &vttv1.ActorRemoved{ActorId: "rogue"}}},
			&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: c.again}}})...)
		_, _, last := sentThrough(t, Eyes{Shoulder: "hero"}, log)
		if !slices.Equal(last, c.want) {
			t.Errorf("the rogue added again %s is sent %q, want %q", name, last, c.want)
		}
		shown, world, _ := sentThrough(t, Eyes{Shoulder: "hero"}, append(log, stamped(40,
			&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "t-rogue-2", SceneId: "near", ActorId: "rogue", Position: &vttv1.GridPosition{X: 1}}}})...))
		got, whole := shown.Actors["rogue"], world.Actors["rogue"]
		if !maps.Equal(got.GetCategories(), whole.GetCategories()) || !sameNumbers(got.GetPerValue(), whole.GetPerValue()) {
			t.Errorf("the rogue added again %s and seen is held as %v, want both maps as the world's: %v", name, got, whole)
		}
	}
}
