package harness

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func TestStatesEqualTellsApartTheTeamsAndStancesEachHolds(t *testing.T) {
	mk := func(second string, s vttv1.Stance) *engine.State {
		st := engine.NewState()
		for _, ta := range []*vttv1.TeamAdded{
			{TeamId: "band", Name: "The Band"},
			{TeamId: "pack", Name: second, Stances: []*vttv1.TeamStance{{TeamId: "band", Stance: s}}},
		} {
			if ta.GetName() == "" {
				continue
			}
			if err := engine.Apply(st, &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: ta}}); err != nil {
				t.Fatal(err)
			}
		}
		return st
	}
	held := mk("The Pack", vttv1.Stance_STANCE_ENEMY)
	if !statesEqual(held, mk("The Pack", vttv1.Stance_STANCE_ENEMY)) {
		t.Fatal("statesEqual tells apart two states holding the same teams")
	}
	for what, other := range map[string]*engine.State{
		"one team fewer":   mk("", 0),
		"another name":     mk("The Herd", vttv1.Stance_STANCE_ENEMY),
		"another stance":   mk("The Pack", vttv1.Stance_STANCE_NEUTRAL),
		"no team whatever": engine.NewState(),
	} {
		if statesEqual(held, other) {
			t.Errorf("statesEqual does not tell a state from one holding %s", what)
		}
	}
}
