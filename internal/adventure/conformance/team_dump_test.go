package conformance_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure/conformance"
)

func TestDumpRendersATeamAddedWithItsStances(t *testing.T) {
	got, err := conformance.DumpCompiledBatch([]*vttv1.Envelope{
		{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "band", Name: "The Band"}}},
		{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "pack", Name: "The Pack",
			Stances: []*vttv1.TeamStance{{TeamId: "band", Stance: vttv1.Stance_STANCE_ENEMY}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = `[
  {
    "type": "team_added",
    "team_added": {
      "team_id": "band",
      "name": "The Band"
    }
  },
  {
    "type": "team_added",
    "team_added": {
      "team_id": "pack",
      "name": "The Pack",
      "stances": [
        {
          "team_id": "band",
          "stance": "STANCE_ENEMY"
        }
      ]
    }
  }
]
`
	if string(got) != want {
		t.Errorf("dump = %s, want %s", got, want)
	}
}

func TestDumpRendersAnActorsTeamAfterItsKind(t *testing.T) {
	got, err := conformance.DumpCompiledBatch([]*vttv1.Envelope{
		{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
			ActorId: "wraith", Name: "Wraith", Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, TeamId: "pack"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = `[
  {
    "type": "actor_added",
    "actor_added": {
      "actor_id": "wraith",
      "name": "Wraith",
      "kind": "ACTOR_KIND_NON_PARTY",
      "team_id": "pack"
    }
  }
]
`
	if string(got) != want {
		t.Errorf("dump = %s, want %s", got, want)
	}
}
