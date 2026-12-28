package perceive

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// teamSeat is one log's projection beside the world and the log's own fold.
type teamSeat struct {
	t            *testing.T
	eyes         Eyes
	world, shown *engine.State
	pr           *Projection
	seq          int64
}

// see applies env to the world and returns what the log is sent for it, folded
// onto the log.
func (s *teamSeat) see(env *vttv1.Envelope) []*vttv1.Envelope {
	s.t.Helper()
	s.seq++
	stamped(s.seq, env)
	if err := engine.Apply(s.world, env); err != nil {
		s.t.Fatalf("the world refuses %T: %v", env.GetPayload(), err)
	}
	frames := s.pr.Event(s.eyes, env, s.shown, s.world)
	for _, f := range frames {
		if err := engine.Apply(s.shown, f); err != nil {
			s.t.Fatalf("frame %T does not fold onto the log: %v", f.GetPayload(), err)
		}
	}
	return frames
}

func teamChange(actor, team string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorTeamChanged{ActorTeamChanged: &vttv1.ActorTeamChanged{
		ActorId: actor, TeamId: team}}}
}

func moveTo(token, scene string, x int32) []*vttv1.Envelope {
	return []*vttv1.Envelope{
		{Payload: &vttv1.Envelope_TokenRemoved{TokenRemoved: &vttv1.TokenRemoved{TokenId: token}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: token, SceneId: scene, ActorId: token[2:], Position: &vttv1.GridPosition{X: x}}}},
	}
}

// teamTable seats a log on the hero's shoulder: beside it in near stand the
// mate and the hound of its team and the turncoat and the goblin of another,
// and the scout of its team stands in far, unseen.
func teamTable(t *testing.T) *teamSeat {
	t.Helper()
	party, creature := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	s := &teamSeat{t: t, eyes: Eyes{Shoulder: "hero"}, world: engine.NewState(), shown: engine.NewState()}
	s.pr = New(s.eyes, nil)
	s.see(&vttv1.Envelope{Payload: &vttv1.Envelope_SessionStarted{SessionStarted: &vttv1.SessionStarted{Name: "n"}}})
	enemy := vttv1.Stance_STANCE_ENEMY
	s.see(teamAdded("band", "The Band"))
	s.see(teamAdded("pack", "The Pack", &vttv1.TeamStance{TeamId: "band", Stance: enemy}))
	s.see(teamAdded("watch", "The Watch", &vttv1.TeamStance{TeamId: "band", Stance: enemy},
		&vttv1.TeamStance{TeamId: "pack", Stance: enemy}))
	for _, id := range []string{"near", "far"} {
		s.see(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: id, Name: id, GridWidth: 8, GridHeight: 1}}})
	}
	for i, a := range []struct {
		id, team, scene string
		kind            vttv1.ActorKind
	}{
		{"hero", "band", "near", party}, {"mate", "band", "near", party}, {"turncoat", "pack", "near", party},
		{"goblin", "pack", "near", creature}, {"hound", "band", "near", creature}, {"scout", "band", "far", party},
	} {
		s.see(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
			ActorId: a.id, Name: "The " + a.id, Kind: a.kind, TeamId: a.team,
			Attributes: map[string]int32{"brawn": 2}}}}})
		s.see(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "t-" + a.id, SceneId: a.scene, ActorId: a.id, Position: &vttv1.GridPosition{X: int32(i)}}}})
	}
	return s
}

// teamsHeld is the team the log's fold holds for each actor it holds.
func (s *teamSeat) teamsHeld() map[string]string {
	out := map[string]string{}
	for id, a := range s.shown.Actors {
		out[id] = a.GetTeamId()
	}
	return out
}

// teamFrames words each frame that carries a team, failing on any that names
// a team other than want or none.
func teamFrames(t *testing.T, frames []*vttv1.Envelope, want string) []string {
	t.Helper()
	var out []string
	for _, f := range frames {
		var actor, team string
		switch p := f.GetPayload().(type) {
		case *vttv1.Envelope_ActorTeamChanged:
			actor, team = p.ActorTeamChanged.GetActorId(), p.ActorTeamChanged.GetTeamId()
			if f.GetParticipantId() != "" || f.GetActorRole() != "" || f.GetEventId() != "" {
				t.Errorf("the frame for %s names who changed it: %v", actor, f)
			}
			out = append(out, fmt.Sprintf("%s:%s", actor, team))
		case *vttv1.Envelope_ActorAdded:
			actor, team = p.ActorAdded.GetActor().GetActorId(), p.ActorAdded.GetActor().GetTeamId()
		case *vttv1.Envelope_TeamAdded, *vttv1.Envelope_StanceChanged:
			t.Errorf("the log is sent %T", p)
		}
		if team != "" && team != want {
			t.Errorf("a frame carries %s on %q to a log of %q", actor, team, want)
		}
	}
	sort.Strings(out)
	return out
}

// VTT-1288 VTT-1289
func TestALogHoldsATeamOnlyOnTheActorsOfItsOwn(t *testing.T) {
	s := teamTable(t)
	want := map[string]string{"hero": "band", "mate": "band", "turncoat": "", "goblin": "", "hound": "band", "scout": "band"}
	if got := s.teamsHeld(); !reflect.DeepEqual(got, want) {
		t.Errorf("the log holds the teams %v, want %v", got, want)
	}
	if len(s.shown.Teams) != 0 {
		t.Errorf("the log holds the teams %v, want none", s.shown.Teams)
	}
	if s.shown.Actors["scout"].GetAttributes() != nil || s.shown.Actors["goblin"].GetName() != "" {
		t.Error("the fixture's scout is not unseen or its goblin not a creature in sight")
	}

	other := &teamSeat{t: t, eyes: Eyes{Shoulder: "turncoat"}, world: s.world, shown: engine.NewState()}
	other.pr = New(other.eyes, nil)
	frames := other.pr.Perch(other.eyes, other.shown, other.world, 1)
	teamFrames(t, frames, "pack")
	for _, f := range frames {
		if err := engine.Apply(other.shown, f); err != nil {
			t.Fatal(err)
		}
	}
	want = map[string]string{"hero": "", "mate": "", "turncoat": "pack", "goblin": "pack", "hound": "", "scout": ""}
	if got := other.teamsHeld(); !reflect.DeepEqual(got, want) {
		t.Errorf("the turncoat's log holds the teams %v, want %v", got, want)
	}
}

// VTT-1290
func TestAnActorInSightThatJoinsOrLeavesTheLogsTeamIsToldAtOnce(t *testing.T) {
	s := teamTable(t)
	for _, c := range []struct {
		actor, team string
		want        []string
	}{
		{"mate", "pack", []string{"mate:"}},
		{"turncoat", "band", []string{"turncoat:band"}},
		{"goblin", "watch", nil},
		{"goblin", "band", []string{"goblin:band"}},
		{"hound", "", []string{"hound:"}},
		{"mate", "watch", nil},
	} {
		frames := s.see(teamChange(c.actor, c.team))
		if got := teamFrames(t, frames, "band"); !reflect.DeepEqual(got, c.want) || len(frames) != len(c.want) {
			t.Errorf("%s to %q sends %v among %d frames, want %v alone", c.actor, c.team, got, len(frames), c.want)
		}
	}
}

// VTT-1291
func TestAChangeOfTeamOutOfSightIsToldWhenItsActorIsNextSeen(t *testing.T) {
	s := teamTable(t)
	if frames := s.see(teamChange("scout", "pack")); len(frames) != 0 {
		t.Fatalf("a change out of sight sends %v, want nothing", frames)
	}
	if got := s.teamsHeld()["scout"]; got != "band" {
		t.Fatalf("the log holds the unseen scout on %q, want what it was last sent", got)
	}
	// A party member never seen before arrives whole, on no team, by its introduction.
	for _, env := range moveTo("t-scout", "near", 6) {
		teamFrames(t, s.see(env), "band")
	}
	if got := s.teamsHeld()["scout"]; got != "" || s.shown.Actors["scout"].GetAttributes() == nil {
		t.Errorf("the scout, seen, is held on %q, want on no team and whole", got)
	}

	away := func(changes ...string) []string {
		t.Helper()
		for _, env := range moveTo("t-mate", "far", 1) {
			s.see(env)
		}
		for _, team := range changes {
			if frames := s.see(teamChange("mate", team)); len(frames) != 0 {
				t.Errorf("a change out of sight sends %v, want nothing", frames)
			}
		}
		var told []string
		for _, env := range moveTo("t-mate", "near", 7) {
			told = append(told, teamFrames(t, s.see(env), "band")...)
		}
		return told
	}
	if told := away("pack"); !reflect.DeepEqual(told, []string{"mate:"}) {
		t.Errorf("the mate back in sight off the team tells %v, want its leaving", told)
	}
	if told := away("watch"); len(told) != 0 {
		t.Errorf("the mate back in sight on another team not the log's tells %v, want nothing", told)
	}
	if told := away("band"); !reflect.DeepEqual(told, []string{"mate:band"}) {
		t.Errorf("the mate back in sight on the team tells %v, want its joining", told)
	}
	if told := away("pack", "band"); len(told) != 0 {
		t.Errorf("the mate back on the team it was last seen on tells %v, want nothing", told)
	}
}

// VTT-1292
func TestTheLogsOwnActorChangingTeamBringsEachActorInSightToTheNewTeam(t *testing.T) {
	s := teamTable(t)
	got := teamFrames(t, s.see(teamChange("hero", "pack")), "pack")
	want := []string{"goblin:pack", "hero:pack", "hound:", "mate:", "turncoat:pack"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the hero joining the pack tells %v, want %v", got, want)
	}
	if held := s.teamsHeld()["scout"]; held != "band" {
		t.Errorf("the unseen scout is held on %q, want what the log was last sent", held)
	}
	for _, env := range moveTo("t-scout", "near", 6) {
		teamFrames(t, s.see(env), "pack")
	}
	if held := s.teamsHeld()["scout"]; held != "" {
		t.Errorf("the scout, seen, is held on %q, want off the log's team", held)
	}
	if got := teamFrames(t, s.see(teamChange("hero", "")), ""); !reflect.DeepEqual(got, []string{"goblin:", "hero:", "turncoat:"}) {
		t.Errorf("the hero leaving every team tells %v", got)
	}
}

// VTT-1290 VTT-1291
func TestALogResumedHoldingAStaleTeamIsBroughtToThePresent(t *testing.T) {
	s := teamTable(t)
	fresh := Resume(s.eyes, s.shown, s.world)
	if len(fresh.sighted) == 0 {
		t.Fatal("a log that holds the present resumes seeing nothing")
	}
	if err := engine.Apply(s.world, stamped(90, teamChange("mate", "pack"))[0]); err != nil {
		t.Fatal(err)
	}
	s.pr = Resume(s.eyes, s.shown, s.world)
	if len(s.pr.sighted) != 0 {
		t.Fatalf("a log holding a stale team resumes as if it saw %v", s.pr.sighted)
	}
	narration := &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: "x"}}}
	if got := teamFrames(t, s.see(narration), "band"); !reflect.DeepEqual(got, []string{"mate:"}) {
		t.Errorf("the next event tells %v, want the mate's leaving", got)
	}
}

// VTT-1288 VTT-1289
func TestAnOpeningIntroducesThePartyUnseenWithTheLogsTeamAlone(t *testing.T) {
	s := teamTable(t)
	for team, want := range map[string]map[string]string{
		"band": {"hero": "band", "mate": "band", "turncoat": "", "scout": "band"},
		"pack": {"hero": "", "mate": "", "turncoat": "pack", "scout": ""},
		"":     {"hero": "", "mate": "", "turncoat": "", "scout": ""},
	} {
		got := map[string]string{}
		frames := Opening(s.world, team)
		teamFrames(t, frames, team)
		for _, f := range frames {
			a := f.GetActorAdded().GetActor()
			if a == nil {
				continue
			}
			got[a.GetActorId()] = a.GetTeamId()
			if a.GetAttributes() != nil {
				t.Errorf("the opening introduces %s seen", a.GetActorId())
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("an opening for a log of %q introduces %v, want %v", team, got, want)
		}
	}
}
