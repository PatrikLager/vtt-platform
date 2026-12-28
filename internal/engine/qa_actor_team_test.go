package engine_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func qaatApply(t *testing.T, st *engine.State, env *vttv1.Envelope) {
	t.Helper()
	if err := engine.Apply(st, env); err != nil {
		t.Fatalf("Apply(%v): %v", env, err)
	}
}

func qaatActorAdded(id, team string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{ActorId: id, Name: "N " + id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, TeamId: team}}}}
}

func qaatTeamChanged(id, team string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorTeamChanged{ActorTeamChanged: &vttv1.ActorTeamChanged{ActorId: id, TeamId: team}}}
}

func qaatTeams(t *testing.T) *engine.State {
	t.Helper()
	st := engine.NewState()
	qaatApply(t, st, &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "qa-sun", Name: "Sunward"}}})
	qaatApply(t, st, &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "qa-moon", Name: "Moonbound",
		Stances: []*vttv1.TeamStance{{TeamId: "qa-sun", Stance: vttv1.Stance_STANCE_ENEMY}}}}})
	return st
}

// Ticket item 4: "An accepted one folds the team with the actor."
func TestQAATAnActorAddedFoldsItsTeam(t *testing.T) {
	st := qaatTeams(t)
	qaatApply(t, st, qaatActorAdded("a", "qa-sun"))
	qaatApply(t, st, qaatActorAdded("b", "qa-moon"))
	if got := st.Actors["a"].GetTeamId(); got != "qa-sun" {
		t.Errorf("a's team is %q, want qa-sun", got)
	}
	if got := st.Actors["b"].GetTeamId(); got != "qa-moon" {
		t.Errorf("b's team is %q, want qa-moon", got)
	}
}

// VTT-1271
func TestQAATAnActorTeamChangedReplacesTheTeamOfTheActorItNames(t *testing.T) {
	st := qaatTeams(t)
	qaatApply(t, st, qaatActorAdded("a", "qa-sun"))
	qaatApply(t, st, qaatActorAdded("b", "qa-sun"))
	before := st.Snapshot()
	qaatApply(t, st, qaatTeamChanged("a", "qa-moon"))
	if got := st.Actors["a"].GetTeamId(); got != "qa-moon" {
		t.Errorf("a's team is %q after the change, want qa-moon", got)
	}
	if got := st.Actors["b"].GetTeamId(); got != "qa-sun" {
		t.Errorf("b's team is %q after a's change, want qa-sun", got)
	}
	if got := before.Actors["a"].GetTeamId(); got != "qa-sun" {
		t.Errorf("a snapshot taken before the change reads %q, want qa-sun", got)
	}
	if st.Actors["a"].GetName() != "N a" || st.Actors["a"].GetKind() != vttv1.ActorKind_ACTOR_KIND_NON_PARTY {
		t.Errorf("the change altered more of the actor than its team: %v", st.Actors["a"])
	}
	qaatApply(t, st, qaatTeamChanged("a", "qa-sun"))
	if got := st.Actors["a"].GetTeamId(); got != "qa-sun" {
		t.Errorf("a's team is %q after changing back, want qa-sun", got)
	}
}

// VTT-1272
func TestQAATAnActorTeamChangedNamingAnUnheldActorIsRefused(t *testing.T) {
	st := qaatTeams(t)
	qaatApply(t, st, qaatActorAdded("a", "qa-sun"))
	for _, id := range []string{"nobody", ""} {
		if err := engine.Apply(st, qaatTeamChanged(id, "qa-moon")); err == nil {
			t.Errorf("an ActorTeamChanged naming actor %q folded, want a refusal", id)
		}
	}
	if len(st.Actors) != 1 || st.Actors["a"].GetTeamId() != "qa-sun" {
		t.Errorf("a refused change altered the state: %v", st.Actors)
	}
}

// Ticket "Done looks like": "`engine.Apply` refuses nothing of an actor's
// team: ... the fold accepts an actor naming no team and one naming a team it
// does not hold."
func TestQAATTheFoldRefusesNothingOfAnActorsTeam(t *testing.T) {
	st := engine.NewState() // holds no team at all
	qaatApply(t, st, qaatActorAdded("none", ""))
	qaatApply(t, st, qaatActorAdded("unheld", "qa-sun"))
	if got := st.Actors["none"].GetTeamId(); got != "" {
		t.Errorf("none's team is %q, want none", got)
	}
	if got := st.Actors["unheld"].GetTeamId(); got != "qa-sun" {
		t.Errorf("unheld's team is %q, want qa-sun", got)
	}
	// What a character log is sent: a team the fold does not hold, and no team.
	qaatApply(t, st, qaatTeamChanged("none", "qa-moon"))
	if got := st.Actors["none"].GetTeamId(); got != "qa-moon" {
		t.Errorf("none's team is %q, want qa-moon", got)
	}
	qaatApply(t, st, qaatTeamChanged("unheld", ""))
	if got := st.Actors["unheld"].GetTeamId(); got != "" {
		t.Errorf("unheld's team is %q, want none", got)
	}
	// A change to the team the actor is on folds: only the gateway refuses it.
	qaatApply(t, st, qaatTeamChanged("none", "qa-moon"))
	if len(st.Teams) != 0 {
		t.Errorf("the fold holds teams %v from actors alone", st.Teams)
	}
}
