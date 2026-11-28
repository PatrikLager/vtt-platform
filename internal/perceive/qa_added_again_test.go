package perceive_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type qabcViewer struct {
	name  string
	eyes  perceive.Eyes
	pr    *perceive.Projection
	shown *engine.State
}

type qabcTable struct {
	t       *testing.T
	world   *engine.State
	seq     int64
	viewers []*qabcViewer
}

func qabcNewTable(t *testing.T, shoulders ...string) *qabcTable {
	t.Helper()
	tb := &qabcTable{t: t, world: engine.NewState()}
	for _, s := range shoulders {
		eyes := perceive.Eyes{Shoulder: s}
		tb.viewers = append(tb.viewers, &qabcViewer{
			name:  s,
			eyes:  eyes,
			pr:    perceive.New(eyes, nil),
			shown: engine.NewState(),
		})
	}
	return tb
}

func (tb *qabcTable) viewer(name string) *qabcViewer {
	for _, v := range tb.viewers {
		if v.name == name {
			return v
		}
	}
	tb.t.Fatalf("no viewer %q", name)
	return nil
}

func (tb *qabcTable) stamp(env *vttv1.Envelope) {
	tb.seq++
	env.Sequence = tb.seq
	env.EventId = fmt.Sprintf("ev-%d", tb.seq)
	env.SessionId = "sess-q"
	env.ActorRole = "dm"
	env.ParticipantId = "p-dm"
	env.OccurredAt = timestamppb.New(time.Date(2026, 11, 14, 12, 0, int(tb.seq), 0, time.UTC))
}

func (tb *qabcTable) step(env *vttv1.Envelope) map[string][]*vttv1.Envelope {
	tb.t.Helper()
	tb.stamp(env)
	if err := engine.Apply(tb.world, env); err != nil {
		tb.t.Fatalf("world refuses event %d (%s): %v", env.Sequence, qabcKind(env), err)
	}
	out := map[string][]*vttv1.Envelope{}
	for _, v := range tb.viewers {
		frames := v.pr.Event(v.eyes, env, v.shown, tb.world)
		for i, f := range frames {
			if err := engine.Apply(v.shown, f); err != nil {
				tb.t.Fatalf("viewer %s: frame %d (%s) of event %d (%s) does not fold: %v\nframes: %s",
					v.name, i, qabcKind(f), env.Sequence, qabcKind(env), err, qabcDescribe(frames))
			}
		}
		out[v.name] = frames
	}
	return out
}

func qabcKind(f *vttv1.Envelope) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", f.GetPayload()), "*vttv1.Envelope_")
}

func qabcDescribe(frames []*vttv1.Envelope) string {
	var parts []string
	for _, f := range frames {
		parts = append(parts, qabcKind(f)+"("+qabcSubject(f)+")")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func qabcSubject(f *vttv1.Envelope) string {
	switch p := f.GetPayload().(type) {
	case *vttv1.Envelope_ActorAdded:
		return p.ActorAdded.GetActor().GetActorId()
	case *vttv1.Envelope_ActorRemoved:
		return p.ActorRemoved.GetActorId()
	case *vttv1.Envelope_ConditionApplied:
		return p.ConditionApplied.GetActorId() + ":" + p.ConditionApplied.GetConditionId()
	case *vttv1.Envelope_ConditionRemoved:
		return p.ConditionRemoved.GetActorId() + ":" + p.ConditionRemoved.GetConditionId()
	case *vttv1.Envelope_ActorControlGranted:
		return p.ActorControlGranted.GetActorId() + ":" + p.ActorControlGranted.GetParticipantId()
	case *vttv1.Envelope_ActorControlRevoked:
		return p.ActorControlRevoked.GetActorId() + ":" + p.ActorControlRevoked.GetParticipantId()
	case *vttv1.Envelope_ResourceChanged:
		return p.ResourceChanged.GetActorId() + ":" + p.ResourceChanged.GetResource()
	case *vttv1.Envelope_TokenPlaced:
		return p.TokenPlaced.GetTokenId()
	case *vttv1.Envelope_TokenHidden:
		return p.TokenHidden.GetTokenId()
	case *vttv1.Envelope_TokenMoved:
		return p.TokenMoved.GetTokenId()
	}
	return ""
}

func qabcActorOf(f *vttv1.Envelope) string {
	switch p := f.GetPayload().(type) {
	case *vttv1.Envelope_ActorAdded:
		return p.ActorAdded.GetActor().GetActorId()
	case *vttv1.Envelope_ActorRemoved:
		return p.ActorRemoved.GetActorId()
	case *vttv1.Envelope_ConditionApplied:
		return p.ConditionApplied.GetActorId()
	case *vttv1.Envelope_ConditionRemoved:
		return p.ConditionRemoved.GetActorId()
	case *vttv1.Envelope_ActorControlGranted:
		return p.ActorControlGranted.GetActorId()
	case *vttv1.Envelope_ActorControlRevoked:
		return p.ActorControlRevoked.GetActorId()
	case *vttv1.Envelope_ResourceChanged:
		return p.ResourceChanged.GetActorId()
	case *vttv1.Envelope_TokenPlaced:
		return p.TokenPlaced.GetActorId()
	}
	return ""
}

func qabcCount(frames []*vttv1.Envelope, kind, actor string) int {
	n := 0
	for _, f := range frames {
		if qabcKind(f) == kind && qabcActorOf(f) == actor {
			n++
		}
	}
	return n
}

func qabcScene() *vttv1.Envelope {
	wall := &vttv1.TileRef{Kind: "wall"}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "s1", Name: "Hall", GridWidth: 9, GridHeight: 3,
		Tiles: map[string]*vttv1.TileRef{"4,0": wall, "4,1": wall, "4,2": wall},
	}}}
}

func qabcAdd(id, name string, kind vttv1.ActorKind, attrs map[string]int32,
	res map[string]*vttv1.Resource) *vttv1.Envelope {
	a := &vttv1.Actor{
		ActorId: id, Name: name, ModuleId: "mod-q", Kind: kind,
		Attributes: attrs, Resources: res,
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}}}
}

func (tb *qabcTable) add(id, name string, kind vttv1.ActorKind, controller string, attrs map[string]int32,
	res map[string]*vttv1.Resource) map[string][]*vttv1.Envelope {
	tb.t.Helper()
	out := tb.step(qabcAdd(id, name, kind, attrs, res))
	if controller == "" {
		return out
	}
	grant := qabcGrant(id, controller)
	grant.GetActorControlGranted().Kind = kind
	for name, frames := range tb.step(grant) {
		out[name] = append(out[name], frames...)
	}
	return out
}

func qabcPlace(token, actor string, x, y int32) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
		TokenId: token, SceneId: "s1", ActorId: actor, Position: &vttv1.GridPosition{X: x, Y: y},
	}}}
}

func qabcMove(token string, fx, fy, tx, ty int32) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TokenMoved{TokenMoved: &vttv1.TokenMoved{
		TokenId: token, SceneId: "s1",
		From: &vttv1.GridPosition{X: fx, Y: fy}, To: &vttv1.GridPosition{X: tx, Y: ty},
	}}}
}

func qabcGrant(actor, participant string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
		ActorId: actor, ParticipantId: participant, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
	}}}
}

func qabcNarrate(text string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: text}}}
}

func qabcTokenRemoved(token string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TokenRemoved{TokenRemoved: &vttv1.TokenRemoved{TokenId: token}}}
}

func qabcActorRemoved(actor string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorRemoved{ActorRemoved: &vttv1.ActorRemoved{ActorId: actor}}}
}

const qabcParty = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER

// VTT-1152
func TestQAAddedAgainAHeldMemberWithoutValuesIsWithdrawnOnlyAtItsFirstSight(t *testing.T) {
	tb := qabcNewTable(t, "A")
	tb.step(qabcScene())
	tb.add("A", "Ada", qabcParty, "p1", map[string]int32{"s": 1}, nil)
	tb.step(qabcPlace("tA", "A", 1, 1))
	tb.add("B", "Bo", qabcParty, "p2", map[string]int32{"s": 2}, nil)
	tb.step(qabcPlace("tB", "B", 7, 1))
	if n := qabcCount(tb.step(qabcNarrate("unseen"))["A"], "ActorRemoved", "B"); n != 0 {
		t.Fatalf("an event out of sight sent %d ActorRemoved", n)
	}
	got := tb.step(qabcMove("tB", 7, 1, 2, 1))["A"]
	if n := qabcCount(got, "ActorRemoved", "B"); n != 1 {
		t.Fatalf("first sight of B, held without its sheet, sent %d ActorRemoved, want 1; frames %s", n, qabcDescribe(got))
	}
	if n := qabcCount(got, "ActorAdded", "B"); n != 1 {
		t.Fatalf("first sight of B sent %d ActorAdded, want 1; frames %s", n, qabcDescribe(got))
	}
	if a := tb.viewer("A").shown.Actors["B"]; a.GetAttributes()["s"] != 2 {
		t.Fatalf("B introduced at first sight with attributes %v", a.GetAttributes())
	}

	tb.step(qabcMove("tB", 2, 1, 7, 1))
	tb.step(qabcNarrate("unseen again"))
	got = tb.step(qabcMove("tB", 7, 1, 2, 1))["A"]
	if n := qabcCount(got, "ActorRemoved", "B"); n != 0 {
		t.Fatalf("a second sight sent %d ActorRemoved; frames %s", n, qabcDescribe(got))
	}
}

// VTT-1152
func TestQAAddedAgainAMemberWithoutValuesAddedAgainWithThemIsWithdrawnOnlyAtSight(t *testing.T) {
	tb := qabcNewTable(t, "A")
	tb.step(qabcScene())
	tb.add("A", "Ada", qabcParty, "p1", map[string]int32{"s": 1}, nil)
	tb.step(qabcPlace("tA", "A", 1, 1))
	tb.add("E", "Eli", qabcParty, "p5", nil, nil)
	tb.step(qabcPlace("tE", "E", 2, 1))
	if _, held := tb.viewer("A").shown.Actors["E"]; !held {
		t.Fatalf("A sees E and holds no E")
	}
	tb.step(qabcTokenRemoved("tE"))
	tb.step(qabcActorRemoved("E"))
	got := tb.add("E", "Eli", qabcParty, "p5", map[string]int32{"s": 4}, nil)["A"]
	if n := qabcCount(got, "ActorRemoved", "E"); n != 0 {
		t.Fatalf("E added again with its name and module id sent %d ActorRemoved before sight; frames %s", n, qabcDescribe(got))
	}
	got = tb.step(qabcPlace("tE", "E", 2, 1))["A"]
	if n := qabcCount(got, "ActorRemoved", "E"); n != 1 {
		t.Fatalf("first sight of E added again with values sent %d ActorRemoved, want 1; frames %s", n, qabcDescribe(got))
	}
	if a := tb.viewer("A").shown.Actors["E"]; a.GetAttributes()["s"] != 4 {
		t.Fatalf("E held with attributes %v after its first sight, want s=4", a.GetAttributes())
	}
	got = tb.step(qabcNarrate("in sight"))["A"]
	if n := qabcCount(got, "ActorRemoved", "E"); n != 0 {
		t.Fatalf("an event in sight after the introduction sent %d ActorRemoved", n)
	}
}

// VTT-1152
func TestQAAddedAgainAMemberAddedAgainUnderAnotherNameIsWithdrawnAtOnce(t *testing.T) {
	tb := qabcNewTable(t, "A")
	tb.step(qabcScene())
	tb.add("A", "Ada", qabcParty, "p1", map[string]int32{"s": 1}, nil)
	tb.step(qabcPlace("tA", "A", 1, 1))
	tb.add("E", "Eli", qabcParty, "p5", nil, nil)
	tb.step(qabcPlace("tE", "E", 2, 1))
	tb.step(qabcTokenRemoved("tE"))
	tb.step(qabcActorRemoved("E"))
	got := tb.add("E", "Other", qabcParty, "p5", nil, nil)["A"]
	if n := qabcCount(got, "ActorRemoved", "E"); n != 1 {
		t.Fatalf("E added again under another name sent %d ActorRemoved at the addition, want 1; frames %s", n, qabcDescribe(got))
	}
	if a := tb.viewer("A").shown.Actors["E"]; a.GetName() != "Other" {
		t.Fatalf("A holds E as %q after the addition, want Other", a.GetName())
	}
}

// VTT-1151
func TestQAAddedAgainAMemberAddedAgainWithOtherAttributesIsIntroducedAfresh(t *testing.T) {
	tb := qabcNewTable(t, "A")
	tb.step(qabcScene())
	tb.add("A", "Ada", qabcParty, "p1", map[string]int32{"s": 1}, nil)
	tb.step(qabcPlace("tA", "A", 1, 1))
	tb.add("B", "Bo", qabcParty, "p2", map[string]int32{"s": 2}, nil)
	tb.step(qabcPlace("tB", "B", 2, 1))
	tb.step(qabcTokenRemoved("tB"))
	tb.step(qabcActorRemoved("B"))
	added := 0
	added += qabcCount(tb.add("B", "Bo", qabcParty, "p2", map[string]int32{"s": 5}, nil)["A"], "ActorAdded", "B")
	added += qabcCount(tb.step(qabcPlace("tB", "B", 2, 1))["A"], "ActorAdded", "B")
	if added == 0 {
		t.Fatalf("B added again with other attributes was never introduced afresh")
	}
	if a := tb.viewer("A").shown.Actors["B"]; a.GetAttributes()["s"] != 5 {
		t.Fatalf("A holds B with attributes %v in sight, want s=5", a.GetAttributes())
	}
}
