package gateway_test

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// teamSeat folds what one seat is sent of the hero's log.
type teamSeat struct {
	t    *testing.T
	w    *watchConn
	fold *engine.State
}

func (f *gwFixture) teamSeat(t *testing.T, token string, after int64) *teamSeat {
	t.Helper()
	return &teamSeat{t: t, w: f.watch(token, after, "a1"), fold: engine.NewState()}
}

// sent folds every event that arrives until the seat falls quiet, and returns
// each change of team among them as "actor:team".
func (s *teamSeat) sent() []string {
	s.t.Helper()
	var changes []string
	for fr := s.w.next(400 * time.Millisecond); fr != nil; fr = s.w.next(400 * time.Millisecond) {
		env := fr.GetEvent()
		if env == nil {
			continue
		}
		if env.GetTeamAdded() != nil || env.GetStanceChanged() != nil {
			s.t.Errorf("the seat is sent %v", env)
		}
		if tc := env.GetActorTeamChanged(); tc != nil {
			changes = append(changes, tc.GetActorId()+":"+tc.GetTeamId())
		}
		if err := engine.Apply(s.fold, env); err != nil {
			s.t.Fatalf("the seat's stream does not fold at %v: %v", env, err)
		}
	}
	return changes
}

func (s *teamSeat) teams() map[string]string {
	out := map[string]string{}
	for id, a := range s.fold.Actors {
		out[id] = a.GetTeamId()
	}
	return out
}

func placeCmd(token, scene, actor string, x, y int32) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{PlaceToken: &vttv1.PlaceToken{
		TokenId: token, SceneId: scene, ActorId: actor, Position: &vttv1.GridPosition{X: x, Y: y}}}}
}

// VTT-1288 VTT-1289 VTT-1290 VTT-1291 VTT-1292 VTT-1293
func TestAPlayersSeatIsSentItsOwnTeamAloneAndTheDMsEachChangeAsLogged(t *testing.T) {
	const party, creature = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	f := newGWFixture(t)
	mustAppend(t, f.campaign, "seed-far", &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "far", Name: "Far", GridWidth: 5, GridHeight: 5}})
	f.accepted(t, f.dmToken, addTeamCmd("foes", "The Foes", toward(seedTeam, enemy)...))
	f.accepted(t, f.dmToken, teamActor("mate", "Mate", seedTeam, party))
	f.accepted(t, f.dmToken, teamActor("wolf", "Wolf", "foes", creature))
	f.accepted(t, f.dmToken, teamActor("hound", "Hound", seedTeam, creature))
	f.accepted(t, f.dmToken, teamActor("scout", "Scout", seedTeam, party))
	f.accepted(t, f.dmToken, teamActor("spy", "Spy", "foes", party))
	f.accepted(t, f.dmToken, placeCmd("t-mate", "scn1", "mate", 4, 7))
	f.accepted(t, f.dmToken, placeCmd("t-wolf", "scn1", "wolf", 3, 6))
	f.accepted(t, f.dmToken, placeCmd("t-hound", "scn1", "hound", 2, 7))
	f.accepted(t, f.dmToken, placeCmd("t-scout", "far", "scout", 1, 1))

	player := f.teamSeat(t, f.playerToken, 0)
	player.sent()
	want := map[string]string{"a1": seedTeam, "mate": seedTeam, "wolf": "", "hound": seedTeam,
		"scout": seedTeam, "spy": ""}
	if got := player.teams(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the player's log holds the teams %v, want %v", got, want)
	}

	head := f.head(t)
	dm, agent := f.watch(f.dmToken, head, ""), f.watch(f.agentToken, head, "")
	step := func(what string, cmd *vttv1.ClientCommand, wantSent []string) {
		t.Helper()
		f.accepted(t, f.dmToken, cmd)
		if got := player.sent(); !reflect.DeepEqual(got, wantSent) {
			t.Errorf("%s: the player is sent the changes %v, want %v", what, got, wantSent)
		}
	}
	step("a creature in sight joins", setActorTeamCmd("wolf", seedTeam), []string{"wolf:" + seedTeam})
	step("a party member in sight leaves", setActorTeamCmd("mate", "foes"), []string{"mate:"})
	step("a party member out of sight leaves", setActorTeamCmd("scout", "foes"), nil)
	step("a party member in sight rejoins", setActorTeamCmd("mate", seedTeam),
		[]string{"mate:" + seedTeam})
	if got := player.teams()["scout"]; got != seedTeam {
		t.Errorf("the scout, unseen, is held on %q, want what the log was last sent", got)
	}
	step("the scout comes into sight", placeCmd("t-scout-near", "scn1", "scout", 4, 6), []string{"scout:"})

	f.accepted(t, f.dmToken, setActorTeamCmd("a1", "foes"))
	got := player.sent()
	if len(got) == 0 || got[0] != "a1:foes" {
		t.Errorf("the hero's own change is sent as %v, want it first", got)
	}
	want = map[string]string{"a1": "foes", "mate": "", "wolf": "", "hound": "", "scout": "foes", "spy": ""}
	if got := player.teams(); !reflect.DeepEqual(got, want) {
		t.Errorf("after the hero's change the log holds the teams %v, want %v", got, want)
	}

	// A seat that reads the log from its start is sent the same teams.
	late := f.teamSeat(t, f.playerToken, 0)
	late.sent()
	if got := late.teams(); !reflect.DeepEqual(got, want) {
		t.Errorf("a late seat's log holds the teams %v, want %v", got, want)
	}

	logged := f.loggedAfter(t, head)
	for name, w := range map[string]*watchConn{"dm": dm, "agent": agent} {
		if first := w.must(); first.GetCatchUpHead() == nil {
			t.Fatalf("%s's first frame is %v, want the catch-up head", name, first)
		}
		for i, sent := range w.entries(len(logged)) {
			if !proto.Equal(sent, logged[i]) {
				t.Errorf("%s is sent %v, want the log's %v", name, sent, logged[i])
			}
		}
	}
	changes := 0
	for _, env := range logged {
		if env.GetActorTeamChanged() != nil && env.GetEventId() != "" {
			changes++
		}
	}
	if changes != 5 {
		t.Errorf("the log holds %d changes of team, want the five commands'", changes)
	}
}
