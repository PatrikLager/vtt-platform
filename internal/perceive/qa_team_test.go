package perceive_test

import (
	"fmt"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

// qatmWorld is a world log applied one event at a time.
type qatmWorld struct {
	t   *testing.T
	st  *engine.State
	seq int64
}

func (w *qatmWorld) apply(env *vttv1.Envelope) *vttv1.Envelope {
	w.t.Helper()
	w.seq++
	env.Sequence = w.seq
	env.EventId = fmt.Sprintf("qatm-%d", w.seq)
	if err := engine.Apply(w.st, env); err != nil {
		w.t.Fatalf("the world refuses %v: %v", env, err)
	}
	return env
}

func qatmTeam(id, name string, stances ...*vttv1.TeamStance) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: id, Name: name, Stances: stances}}}
}

func qatmStance(a, b string, s vttv1.Stance) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_StanceChanged{StanceChanged: &vttv1.StanceChanged{TeamA: a, TeamB: b, Stance: s}}}
}

func qatmSay(text string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: text}}}
}

func qatmNoTeams(t *testing.T, when string, frames []*vttv1.Envelope) {
	t.Helper()
	for _, f := range frames {
		if f.GetTeamAdded() != nil {
			// VTT-1286
			t.Errorf("%s: the character log is sent a TeamAdded: %v", when, f)
		}
		if f.GetStanceChanged() != nil {
			// VTT-1287
			t.Errorf("%s: the character log is sent a StanceChanged: %v", when, f)
		}
	}
}

// qatmSeat is one viewer: its projection and the fold of what it was sent.
type qatmSeat struct {
	t     *testing.T
	eyes  perceive.Eyes
	pr    *perceive.Projection
	shown *engine.State
}

func (s *qatmSeat) take(frames []*vttv1.Envelope) {
	s.t.Helper()
	for _, f := range frames {
		if err := engine.Apply(s.shown, f); err != nil {
			s.t.Fatalf("the viewer's fold refuses a frame it was sent, %v: %v", f, err)
		}
	}
}

// VTT-1286
func TestQATMTheProjectionSendsACharacterLogNoTeamAddedAndNoStanceChanged(t *testing.T) {
	for name, eyes := range map[string]perceive.Eyes{
		"a player":    {Controller: "p-pia"},
		"a spectator": {Shoulder: "hero"},
	} {
		w := &qatmWorld{t: t, st: engine.NewState()}
		w.apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
			ActorId: "hero", Name: "Hero", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		}}}})
		w.apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: "hero", ParticipantId: "p-pia", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		}}})
		w.apply(qatmTeam("t-wolves", "The Wolves"))
		w.apply(qatmTeam("t-ravens", "The Ravens", &vttv1.TeamStance{TeamId: "t-wolves", Stance: vttv1.Stance_STANCE_ENEMY}))
		w.apply(qatmStance("t-ravens", "t-wolves", vttv1.Stance_STANCE_NEUTRAL))

		// At an opening: the viewer holds nothing and is brought to a world
		// that holds two teams.
		seat := &qatmSeat{t: t, eyes: eyes, pr: perceive.New(eyes, nil), shown: engine.NewState()}
		opening := seat.pr.Perch(eyes, seat.shown, w.st, w.seq)
		holdsHero := false
		for _, f := range opening {
			if f.GetActorAdded().GetActor().GetActorId() == "hero" {
				holdsHero = true
			}
		}
		if !holdsHero {
			t.Fatalf("%s: the opening sent no hero (%d frames): the absence of teams proves nothing", name, len(opening))
		}
		qatmNoTeams(t, name+" at an opening", opening)
		seat.take(opening)

		// At any other time: each team event as the world appends it.
		for _, env := range []*vttv1.Envelope{
			qatmTeam("t-otters", "The Otters",
				&vttv1.TeamStance{TeamId: "t-wolves", Stance: vttv1.Stance_STANCE_ALLIED},
				&vttv1.TeamStance{TeamId: "t-ravens", Stance: vttv1.Stance_STANCE_NEUTRAL}),
			qatmStance("t-otters", "t-wolves", vttv1.Stance_STANCE_ENEMY),
		} {
			w.apply(env)
			frames := seat.pr.Event(eyes, env, seat.shown, w.st)
			qatmNoTeams(t, name+" while connected", frames)
			if len(frames) != 0 {
				t.Errorf("%s: the event %v sends %d frames, want none", name, env, len(frames))
			}
			seat.take(frames)
		}
		// The same seat is sent the story.
		said := w.apply(qatmSay("qatm-heard"))
		frames := seat.pr.Event(eyes, said, seat.shown, w.st)
		heard := false
		for _, f := range frames {
			if f.GetNarrationAdded().GetText() == "qatm-heard" {
				heard = true
			}
		}
		if !heard {
			t.Errorf("%s: the seat is not sent a narration either: the absence of teams proves nothing", name)
		}
		seat.take(frames)
		if len(seat.shown.Teams) != 0 {
			t.Errorf("%s: the viewer's fold holds teams: %v", name, seat.shown.Teams)
		}

		// At a resume: a viewer whose fold is shown, against the world as it is.
		resumed := perceive.Resume(eyes, seat.shown, w.st)
		if resumed == nil {
			t.Fatalf("%s: Resume answered nil", name)
		}
		qatmNoTeams(t, name+" at a resume", resumed.Perch(eyes, seat.shown, w.st, w.seq))
		env := w.apply(qatmStance("t-otters", "t-ravens", vttv1.Stance_STANCE_ALLIED))
		after := resumed.Event(eyes, env, seat.shown, w.st)
		qatmNoTeams(t, name+" after a resume", after)
		if len(after) != 0 {
			t.Errorf("%s: after a resume a StanceChanged sends %d frames, want none", name, len(after))
		}
	}
}
