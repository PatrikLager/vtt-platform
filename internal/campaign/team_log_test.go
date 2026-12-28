package campaign_test

import (
	"reflect"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func teamEnv(payload any) *vttv1.Envelope {
	e := &vttv1.Envelope{EventId: nextID(), SessionId: "sess-1", ActorRole: "dm"}
	switch p := payload.(type) {
	case *vttv1.TeamAdded:
		e.Payload = &vttv1.Envelope_TeamAdded{TeamAdded: p}
	case *vttv1.StanceChanged:
		e.Payload = &vttv1.Envelope_StanceChanged{StanceChanged: p}
	case *vttv1.ActorTeamChanged:
		e.Payload = &vttv1.Envelope_ActorTeamChanged{ActorTeamChanged: p}
	}
	return e
}

func onTeam(id, team string) *vttv1.ActorAdded {
	a := partyMember(id)
	a.Actor.TeamId = team
	return a
}

// teamsIn folds a character log and returns the team it holds for each actor,
// failing on a team or a stance among its entries.
func teamsIn(t *testing.T, c *campaign.Campaign, actorID string) map[string]string {
	t.Helper()
	fold := engine.NewState()
	for _, e := range logOf(t, c, actorID) {
		if e.Env.GetTeamAdded() != nil || e.Env.GetStanceChanged() != nil {
			t.Errorf("%s's log holds %s", actorID, describe(e.Env))
		}
		if err := engine.Apply(fold, e.Env); err != nil {
			t.Fatalf("%s's log does not fold: %v", actorID, err)
		}
	}
	if len(fold.Teams) != 0 {
		t.Errorf("%s's log folds the teams %v, want none", actorID, fold.Teams)
	}
	out := map[string]string{}
	for id, a := range fold.Actors {
		out[id] = a.GetTeamId()
	}
	return out
}

// VTT-1286 VTT-1287 VTT-1288 VTT-1289 VTT-1292
func TestACharacterLogOpensAndStaysHoldingItsOwnTeamAlone(t *testing.T) {
	c := openTemp(t)
	must(t, c, cenv(nextID(), &vttv1.SessionStarted{Name: "Night one"}))
	must(t, c, teamEnv(&vttv1.TeamAdded{TeamId: "band", Name: "The Band"}))
	must(t, c, teamEnv(&vttv1.TeamAdded{TeamId: "pack", Name: "The Pack",
		Stances: []*vttv1.TeamStance{{TeamId: "band", Stance: vttv1.Stance_STANCE_ENEMY}}}))
	must(t, c, cenv(nextID(), onTeam("asme", "band")))
	must(t, c, cenv(nextID(), onTeam("bard", "pack")))
	must(t, c, cenv(nextID(), onTeam("cole", "band")))
	must(t, c, teamEnv(&vttv1.StanceChanged{TeamA: "band", TeamB: "pack", Stance: vttv1.Stance_STANCE_NEUTRAL}))

	for id, want := range map[string]map[string]string{
		"asme": {"asme": "band", "bard": "", "cole": "band"},
		"bard": {"asme": "", "bard": "pack", "cole": ""},
		"cole": {"asme": "band", "bard": "", "cole": "band"},
	} {
		if got := teamsIn(t, c, id); !reflect.DeepEqual(got, want) {
			t.Errorf("%s's log holds the teams %v, want %v", id, got, want)
		}
	}

	// Nobody stands on a board, so each sees itself alone: cole is told its own
	// change, and holds the unseen others as it was last sent them.
	must(t, c, teamEnv(&vttv1.ActorTeamChanged{ActorId: "cole", TeamId: "pack"}))
	for id, want := range map[string]map[string]string{
		"asme": {"asme": "band", "bard": "", "cole": "band"},
		"bard": {"asme": "", "bard": "pack", "cole": ""},
		"cole": {"asme": "band", "bard": "", "cole": "pack"},
	} {
		if got := teamsIn(t, c, id); !reflect.DeepEqual(got, want) {
			t.Errorf("after cole's change %s's log holds the teams %v, want %v", id, got, want)
		}
	}

	// A log that opens now is sent the party on its own team as the world holds it.
	must(t, c, cenv(nextID(), onTeam("dane", "pack")))
	want := map[string]string{"asme": "", "bard": "pack", "cole": "pack", "dane": "pack"}
	if got := teamsIn(t, c, "dane"); !reflect.DeepEqual(got, want) {
		t.Errorf("dane's log opens holding the teams %v, want %v", got, want)
	}
}
