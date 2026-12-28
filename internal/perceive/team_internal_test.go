package perceive

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func teamAdded(id, name string, stances ...*vttv1.TeamStance) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
		TeamId: id, Name: name, Stances: stances}}}
}

func stanceChanged(a, b string, s vttv1.Stance) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_StanceChanged{StanceChanged: &vttv1.StanceChanged{
		TeamA: a, TeamB: b, Stance: s}}}
}

// VTT-1286 VTT-1287
func TestNoLogIsSentATeamOrAStanceWhateverItsEyesSee(t *testing.T) {
	far := append(sheetLog(), rogueGoesFar(13)...)
	teams := stamped(20, teamAdded("band", "The Band"),
		teamAdded("pack", "The Pack", &vttv1.TeamStance{TeamId: "band", Stance: vttv1.Stance_STANCE_ENEMY}))
	for name, c := range map[string]struct {
		eyes Eyes
		log  []*vttv1.Envelope
	}{
		"eyes that see nothing":        {Eyes{}, sheetLog()},
		"a controller of no actor":     {Eyes{Controller: "p-9"}, sheetLog()},
		"a party member alone, far":    {Eyes{Shoulder: "rogue"}, far},
		"a party member beside others": {Eyes{Shoulder: "hero"}, sheetLog()},
	} {
		if got := sentAt(t, c.eyes, c.log, teams[0]); len(got) != 0 {
			t.Errorf("%s is sent %v for a team added, want nothing", name, got)
		}
		log := append(append([]*vttv1.Envelope{}, c.log...), teams...)
		change := stamped(30, stanceChanged("band", "pack", vttv1.Stance_STANCE_NEUTRAL))[0]
		if got := sentAt(t, c.eyes, log, change); len(got) != 0 {
			t.Errorf("%s is sent %v for a stance changed, want nothing", name, got)
		}
	}
}
