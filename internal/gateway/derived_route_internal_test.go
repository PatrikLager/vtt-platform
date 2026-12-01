package gateway

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

func TestNoActorIsReadOfACampaignWithNoState(t *testing.T) {
	dm := &identity.Participant{ID: "p-dm", Role: identity.RoleDM}
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{ActorId: "a1"}
	if !actorReadBy(st, dm, "a1") {
		t.Fatal("the DM does not read an actor the state holds")
	}
	if actorReadBy(nil, dm, "a1") {
		t.Error("the DM reads an actor of a campaign with no state")
	}
}
