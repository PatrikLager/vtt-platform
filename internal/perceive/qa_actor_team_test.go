package perceive_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

const (
	qaatSun  = "qa-sun"
	qaatMoon = "qa-moon"
	qaatTide = "qa-tide"
)

// qaatWorld folds a world of three teams; hero, far (sun) and stray (moon)
// and loner (tide) are party members, gob (moon) and hound (sun) creatures.
// hero, gob and hound stand on one tile-less scene.
func qaatWorld(t *testing.T) (*engine.State, int64) {
	t.Helper()
	st := engine.NewState()
	var seq int64
	add := func(e *vttv1.Envelope) {
		t.Helper()
		seq++
		e.Sequence = seq
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("seed %d: %v", seq, err)
		}
	}
	team := func(id, name string, st ...*vttv1.TeamStance) {
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: id, Name: name, Stances: st}}})
	}
	team(qaatSun, "Sunward")
	team(qaatMoon, "Moonbound", &vttv1.TeamStance{TeamId: qaatSun, Stance: vttv1.Stance_STANCE_ENEMY})
	team(qaatTide, "Tidewatch", &vttv1.TeamStance{TeamId: qaatSun, Stance: vttv1.Stance_STANCE_NEUTRAL},
		&vttv1.TeamStance{TeamId: qaatMoon, Stance: vttv1.Stance_STANCE_ALLIED})
	add(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{SceneId: "scn", Name: "Yard", GridWidth: 10, GridHeight: 10}}})
	actor := func(id string, kind vttv1.ActorKind, tm string) {
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: id, Name: "N " + id, Kind: kind, TeamId: tm}}}})
	}
	pm, np := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	actor("hero", pm, qaatSun)
	actor("far", pm, qaatSun)
	actor("stray", pm, qaatMoon)
	actor("loner", pm, qaatTide)
	actor("gob", np, qaatMoon)
	actor("hound", np, qaatSun)
	place := func(tok, a string, x int32) {
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: tok, SceneId: "scn", ActorId: a, Position: &vttv1.GridPosition{X: x, Y: 2}}}})
	}
	place("t-hero", "hero", 1)
	place("t-gob", "gob", 2)
	place("t-hound", "hound", 3)
	return st, seq
}

func qaatFold(t *testing.T, st *engine.State, envs []*vttv1.Envelope) *engine.State {
	t.Helper()
	if st == nil {
		st = engine.NewState()
	}
	for _, e := range envs {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("a projected frame does not fold: %v\n%s", err, protojson.Format(e))
		}
	}
	return st
}

func qaatRaw(envs []*vttv1.Envelope) string {
	var b strings.Builder
	for _, e := range envs {
		b.WriteString(protojson.MarshalOptions{}.Format(e))
	}
	return b.String()
}

// An opening introduces each unseen party member with its team when that is
// the log's team and with none otherwise, whichever team the log's is.
//
// VTT-1288 VTT-1289
func TestQAATAnOpeningCarriesOnlyTheLogsTeam(t *testing.T) {
	world, _ := qaatWorld(t)
	teams := map[string]string{"hero": qaatSun, "far": qaatSun, "stray": qaatMoon, "loner": qaatTide}
	for _, logTeam := range []string{qaatSun, qaatMoon, qaatTide} {
		envs := perceive.Opening(world, logTeam)
		st := qaatFold(t, nil, envs)
		for id, team := range teams {
			a, ok := st.Actors[id]
			if !ok {
				t.Errorf("log team %s: the opening does not introduce party member %s", logTeam, id)
				continue
			}
			want := ""
			if team == logTeam {
				want = logTeam
			}
			if a.GetTeamId() != want {
				t.Errorf("log team %s: the opening carries %s on team %q, want %q", logTeam, id, a.GetTeamId(), want)
			}
		}
		raw := qaatRaw(envs)
		for _, other := range []string{qaatSun, qaatMoon, qaatTide} {
			if other != logTeam && strings.Contains(raw, other) {
				t.Errorf("log team %s: the opening carries the id of team %s", logTeam, other)
			}
		}
		for _, w := range []string{"teamAdded", "stanceChanged", "Sunward", "Moonbound", "Tidewatch"} {
			if strings.Contains(raw, w) {
				t.Errorf("log team %s: the opening carries %q", logTeam, w)
			}
		}
	}
	// The world the opening was written from is not altered by it.
	for id, team := range teams {
		if world.Actors[id].GetTeamId() != team {
			t.Errorf("writing an opening changed the world's %s to team %q", id, world.Actors[id].GetTeamId())
		}
	}
}
