package engine_test

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// sheetTable holds a1 with a value in every field an event can set, beside
// a2, a token, a condition and a note.
func sheetTable(t *testing.T) *engine.State {
	t.Helper()
	st := seedScene(t)
	lore, err := structpb.NewStruct(map[string]any{"lore": "an old oath"})
	must(t, err)
	must(t, engine.Apply(st, env(3, &vttv1.ActorAdded{Actor: &vttv1.Actor{
		ActorId: "a1", Name: "Ada", ModuleId: "m", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		Attributes: map[string]int32{"brawn": 2},
		Resources:  map[string]*vttv1.Resource{"stamina": {Current: 3, Max: 5}},
		ModuleData: lore,
		References: map[string]*vttv1.Reference{
			"r1": {EntryId: "echo", Place: "mike", State: "lima"},
			"r2": {EntryId: "delta", Place: "kilo"}}}})))
	must(t, engine.Apply(st, env(4, &vttv1.ActorAdded{Actor: &vttv1.Actor{
		ActorId: "a2", Name: "Bo", Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY}})))
	must(t, engine.Apply(st, env(5, &vttv1.TokenPlaced{TokenId: "t1", SceneId: "scn", ActorId: "a1",
		Position: &vttv1.GridPosition{X: 1, Y: 1}, Name: "a cloaked shape"})))
	must(t, engine.Apply(st, env(6, &vttv1.ActorControlGranted{ActorId: "a1", ParticipantId: "p1",
		Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})))
	must(t, engine.Apply(st, env(7, &vttv1.ConditionApplied{ActorId: "a1", ConditionId: "marked", Source: "trap"})))
	must(t, engine.Apply(st, env(8, &vttv1.NoteUpserted{Key: "k", Title: "T", Text: "x",
		Visibility: vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC})))
	return st
}

// sameExcept fails unless after is before but for a1's field skip, in every
// actor field and state map. Compare snapshots alone: they make nil maps empty.
func sameExcept(t *testing.T, before, after *engine.State, skip protoreflect.Name) {
	t.Helper()
	if len(after.Actors) != len(before.Actors) {
		t.Fatalf("the state holds %d actors, want the %d it held", len(after.Actors), len(before.Actors))
	}
	for id, was := range before.Actors {
		now, ok := after.Actors[id]
		if !ok {
			t.Fatalf("actor %q left the state", id)
		}
		fields := was.ProtoReflect().Descriptor().Fields()
		for i := range fields.Len() {
			fd := fields.Get(i)
			if id == "a1" && fd.Name() == skip {
				continue
			}
			if !proto.Equal(only(was, fd), only(now, fd)) {
				t.Errorf("actor %q's %s changed: was %v, now %v", id, fd.Name(),
					was.ProtoReflect().Get(fd), now.ProtoReflect().Get(fd))
			}
		}
	}
	for name, pair := range map[string][2]any{
		"Scenes":     {before.Scenes, after.Scenes},
		"Tokens":     {before.Tokens, after.Tokens},
		"Sessions":   {before.Sessions, after.Sessions},
		"Conditions": {before.Conditions, after.Conditions},
		"Notes":      {before.Notes, after.Notes},
		"Teams":      {before.Teams, after.Teams},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("the state's %s changed: was %v, now %v", name, pair[0], pair[1])
		}
	}
}

// only is a copy of a holding fd alone.
func only(a *vttv1.Actor, fd protoreflect.FieldDescriptor) proto.Message {
	c := proto.Clone(a)
	m := c.ProtoReflect()
	m.Range(func(f protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
		if f != fd {
			m.Clear(f)
		}
		return true
	})
	return c
}
