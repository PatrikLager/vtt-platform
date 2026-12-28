package gateway_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

const (
	enemy   = vttv1.Stance_STANCE_ENEMY
	neutral = vttv1.Stance_STANCE_NEUTRAL
	allied  = vttv1.Stance_STANCE_ALLIED
)

func toward(pairs ...any) []*vttv1.TeamStance {
	var out []*vttv1.TeamStance
	for i := 0; i < len(pairs); i += 2 {
		s, ok := pairs[i+1].(vttv1.Stance)
		if !ok {
			s = vttv1.Stance(pairs[i+1].(int))
		}
		out = append(out, &vttv1.TeamStance{TeamId: pairs[i].(string), Stance: s})
	}
	return out
}

func addTeamCmd(id, name string, stances ...*vttv1.TeamStance) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{AddTeam: &vttv1.AddTeam{
		TeamId: id, Name: name, Stances: stances}}}
}

func setStanceCmd(a, b string, s vttv1.Stance) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetStance{SetStance: &vttv1.SetStance{
		TeamA: a, TeamB: b, Stance: s}}}
}

func setActorTeamCmd(actorID, teamID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetActorTeam{SetActorTeam: &vttv1.SetActorTeam{
		ActorId: actorID, TeamId: teamID}}}
}

// issue sends cmd on a connection of its own and returns its result.
func (f *gwFixture) issue(t *testing.T, token string, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t.Helper()
	conn := f.dial(token, f.head(t))
	cmd.RequestId = fmt.Sprintf("issue-%d", watchEventID.Add(1))
	sendCommand(t, conn, cmd)
	return readResult(t, conn)
}

func (f *gwFixture) accepted(t *testing.T, token string, cmd *vttv1.ClientCommand) {
	t.Helper()
	if r := f.issue(t, token, cmd); !r.GetOk() {
		t.Fatalf("%v was refused: %s", cmd.GetCommand(), r.GetError())
	}
}

// refusedAs fails unless cmd is answered want and the fold and the log's head
// are as they were.
func (f *gwFixture) refusedAs(t *testing.T, token string, cmd *vttv1.ClientCommand, want string) {
	t.Helper()
	before, head := f.campaign.State(), f.head(t)
	r := f.issue(t, token, cmd)
	if r.GetOk() || r.GetError() != want {
		t.Errorf("%v answered ok=%v %q, want the refusal %q", cmd.GetCommand(), r.GetOk(), r.GetError(), want)
	}
	if got := f.head(t); got != head {
		t.Errorf("%v moved the log's head from %d to %d", cmd.GetCommand(), head, got)
	}
	if after := f.campaign.State(); !reflect.DeepEqual(before.Teams, after.Teams) {
		t.Errorf("%v changed the teams: was %v, now %v", cmd.GetCommand(), before.Teams, after.Teams)
	}
}

func (f *gwFixture) threeTeams(t *testing.T) {
	t.Helper()
	f.accepted(t, f.dmToken, addTeamCmd("band", "The Band"))
	f.accepted(t, f.agentToken, addTeamCmd("watch", "The Watch", toward("band", allied)...))
	f.accepted(t, f.dmToken, addTeamCmd("pack", "The Pack", toward("watch", neutral, "band", enemy)...))
}

// VTT-1252
func TestADMsAndAnAgentsAddTeamIsFoldedWithItsStances(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	st := f.campaign.State()
	want := map[string]engine.Team{
		"band":  {Name: "The Band", Stances: map[string]vttv1.Stance{"watch": allied, "pack": enemy}},
		"watch": {Name: "The Watch", Stances: map[string]vttv1.Stance{"band": allied, "pack": neutral}},
		"pack":  {Name: "The Pack", Stances: map[string]vttv1.Stance{"band": enemy, "watch": neutral}},
	}
	if !reflect.DeepEqual(st.Teams, want) {
		t.Errorf("the fold holds the teams %v, want %v", st.Teams, want)
	}
}

// VTT-1253 VTT-1256 VTT-1257 VTT-1258 VTT-1259
func TestAnAddTeamThatWouldLeaveAPairWithoutAStanceIsRefusedInPlainWords(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	all := func(extra ...any) []*vttv1.TeamStance {
		return toward(append([]any{"band", neutral, "watch", neutral, "pack", neutral}, extra...)...)
	}
	const say = `Say how the new team stands to The Watch: enemy, neutral or allied.`
	for _, c := range []struct {
		cmd  *vttv1.ClientCommand
		want string
	}{
		{addTeamCmd("watch", "Another Watch", toward("band", enemy, "pack", enemy)...),
			`There is already a team with the id "watch": The Watch.`},
		{addTeamCmd("crowd", "The Crowd", toward("band", neutral, "pack", neutral)...), say},
		{addTeamCmd("crowd", "The Crowd", toward("band", neutral, "watch", 0, "pack", neutral)...), say},
		{addTeamCmd("crowd", "The Crowd", toward("band", neutral, "watch", 99, "pack", neutral)...), say},
		{addTeamCmd("crowd", "The Crowd", all("ghosts", enemy)...), `There is no team "ghosts".`},
		{addTeamCmd("crowd", "The Crowd", all("crowd", allied)...), `There is no team "crowd".`},
		{addTeamCmd("crowd", "The Crowd", all("watch", neutral)...), `The Watch is named twice.`},
	} {
		f.refusedAs(t, f.dmToken, c.cmd, c.want)
	}
	long := strings.Repeat("x", 129)
	f.refusedAs(t, f.dmToken, addTeamCmd("", "The Crowd", all()...), "Give the team an id.")
	f.refusedAs(t, f.dmToken, addTeamCmd(long, "The Crowd", all()...), "A team's id is at most 128 bytes long.")
	f.refusedAs(t, f.dmToken, addTeamCmd("crowd", "", all()...), "Give the team a name.")
	f.refusedAs(t, f.dmToken, addTeamCmd("crowd", long+long, all()...), "A team's name is at most 256 bytes long.")
	f.accepted(t, f.dmToken, addTeamCmd(long[:128], (long + long)[:256], all()...))
	all = func(extra ...any) []*vttv1.TeamStance {
		return toward(append([]any{"band", neutral, "watch", neutral, "pack", neutral, long[:128], neutral}, extra...)...)
	}
	f.accepted(t, f.dmToken, addTeamCmd("crowd", "The Crowd", all()...))
}

// VTT-1261
func TestASetStanceIsFoldedForItsPairWhicheverTeamIsNamedFirst(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	f.accepted(t, f.agentToken, setStanceCmd("pack", "band", neutral))
	st := f.campaign.State()
	if a, b := st.Stance("band", "pack"), st.Stance("pack", "band"); a != neutral || b != neutral {
		t.Errorf("the pair reads %v and %v, want neutral both ways", a, b)
	}
	f.accepted(t, f.dmToken, setStanceCmd("band", "pack", allied))
	if got := f.campaign.State().Stance("pack", "band"); got != allied {
		t.Errorf("the pair reads %v, want allied", got)
	}
}

// VTT-1262 VTT-1263 VTT-1264 VTT-1265
func TestASetStanceThatChangesNothingOrNamesNoPairIsRefusedInPlainWords(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	for _, c := range []struct {
		cmd  *vttv1.ClientCommand
		want string
	}{
		{setStanceCmd("band", "ghosts", enemy), `There is no team "ghosts".`},
		{setStanceCmd("ghosts", "band", enemy), `There is no team "ghosts".`},
		{setStanceCmd("band", "band", allied), `A team has no stance toward itself.`},
		{setStanceCmd("band", "pack", 0), `Say how The Band and The Pack stand: enemy, neutral or allied.`},
		{setStanceCmd("band", "pack", 99), `Say how The Band and The Pack stand: enemy, neutral or allied.`},
		{setStanceCmd("band", "pack", enemy), `The Band and The Pack are already enemies.`},
		{setStanceCmd("pack", "watch", neutral), `The Pack and The Watch are already neutral.`},
		{setStanceCmd("watch", "band", allied), `The Watch and The Band are already allied.`},
	} {
		f.refusedAs(t, f.dmToken, c.cmd, c.want)
	}
}

// Keep a1 the actor p-1 controls, as
// TestOnlyTheDMAndTheAgentMayAddChangeOrRemoveAReference does.
// VTT-1273 VTT-1274 VTT-1275
func TestOnlyTheDMAndTheAgentMayAddATeamSetAStanceOrSetAnActorsTeam(t *testing.T) {
	st := ownershipFixture()
	for _, name := range []string{"add_team", "set_stance", "set_actor_team"} {
		for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent, identity.RolePlayer, identity.RoleSpectator} {
			err := gateway.Authorize(&identity.Participant{ID: authzCaseID(role), Role: role}, commandFor(t, name), st)
			if role == identity.RoleDM || role == identity.RoleAgent {
				if err != nil {
					t.Errorf("%s: %s refused: %v", role, name, err)
				}
				continue
			}
			want := fmt.Sprintf("gateway: not authorized: role %q may not issue %q", role, name)
			if err == nil || err.Error() != want {
				t.Errorf("%s: %s answered %v, want %q", role, name, err, want)
			}
		}
	}
}

// VTT-1273 VTT-1274
func TestAPlayersAndASpectatorsTeamCommandAppendsNothing(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	for _, token := range []string{f.playerToken, f.spectatorToken} {
		for _, cmd := range []*vttv1.ClientCommand{
			addTeamCmd("crowd", "The Crowd", toward("band", neutral, "watch", neutral, "pack", neutral)...),
			setStanceCmd("band", "pack", neutral),
		} {
			before, head := f.campaign.State(), f.head(t)
			if r := f.issue(t, token, cmd); r.GetOk() {
				t.Errorf("%v was accepted from a seat that is not the DM's or the agent's", cmd.GetCommand())
			}
			if f.head(t) != head || !reflect.DeepEqual(before.Teams, f.campaign.State().Teams) {
				t.Errorf("a refused %v changed the log or the teams", cmd.GetCommand())
			}
		}
	}
}

// loggedAfter is the world log's entries after seq.
func (f *gwFixture) loggedAfter(t *testing.T, seq int64) []*vttv1.Envelope {
	t.Helper()
	events, stop, head, err := f.campaign.Subscribe(seq, 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var out []*vttv1.Envelope
	for int64(len(out)) < head-seq {
		select {
		case env := <-events:
			out = append(out, env)
		case <-time.After(3 * time.Second):
			t.Fatalf("the log gave %d of %d entries after %d", len(out), head-seq, seq)
		}
	}
	return out
}

// VTT-1286 VTT-1287 VTT-1293
func TestATeamAndAStanceAreSentToTheDMAndTheAgentAsLoggedAndToNoPlayerOrSpectator(t *testing.T) {
	f := newTeamlessGWFixture(t)
	head := f.head(t)
	dm, agent := f.watch(f.dmToken, head, ""), f.watch(f.agentToken, head, "")
	player, spectator := f.watch(f.playerToken, head, ""), f.watch(f.spectatorToken, head, "")
	f.threeTeams(t)
	f.accepted(t, f.dmToken, setStanceCmd("band", "pack", neutral))
	logged := f.loggedAfter(t, head)
	if len(logged) != 4 || logged[0].GetTeamAdded() == nil || logged[3].GetStanceChanged() == nil {
		t.Fatalf("the log holds %v after %d, want three TeamAdded and a StanceChanged", logged, head)
	}
	for name, w := range map[string]*watchConn{"dm": dm, "agent": agent} {
		if first := w.must(); first.GetCatchUpHead() == nil {
			t.Fatalf("%s's first frame is %v, want the catch-up head", name, first)
		}
		for i, sent := range w.entries(4) {
			if !proto.Equal(sent, logged[i]) {
				t.Errorf("%s is sent %v, want the log's %v", name, sent, logged[i])
			}
		}
	}
	for name, w := range map[string]*watchConn{"player": player, "spectator": spectator} {
		for fr := w.next(300 * time.Millisecond); fr != nil; fr = w.next(300 * time.Millisecond) {
			if env := fr.GetEvent(); env.GetTeamAdded() != nil || env.GetStanceChanged() != nil {
				t.Errorf("%s is sent %v", name, env)
			}
		}
	}
	late := f.watch(f.playerToken, 0, "")
	for fr := late.next(300 * time.Millisecond); fr != nil; fr = late.next(300 * time.Millisecond) {
		if env := fr.GetEvent(); env.GetTeamAdded() != nil || env.GetStanceChanged() != nil {
			t.Errorf("a player's catch-up holds %v", env)
		}
	}
}

func teamActor(id, name, team string, kind vttv1.ActorKind) *vttv1.ClientCommand {
	return addActorCmd(&vttv1.Actor{ActorId: id, Name: name, Kind: kind, TeamId: team})
}

// VTT-1266 VTT-1267 VTT-1268
func TestAnAddActorMustNameATeamTheCampaignHolds(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	const party, none = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED
	const noTeam = "gateway: add_actor: team — creating an actor must say which team it is on, " +
		"by the id of a team the campaign holds; an actor on no team cannot be told from one " +
		"whose team was forgotten, so it is refused rather than guessed"
	actors := func() int { return len(f.campaign.State().Actors) }
	held := actors()

	f.refusedAs(t, f.dmToken, teamActor("joiner", "Joiner", "", party), noTeam)
	r := f.issue(t, f.agentToken, teamActor("joiner", "Joiner", "", none))
	if r.GetOk() || !strings.Contains(r.GetError(), "add_actor: kind —") || strings.Contains(r.GetError(), "team") {
		t.Errorf("an actor naming neither kind nor team is answered %q, want the kind refusal alone", r.GetError())
	}
	f.refusedAs(t, f.dmToken, teamActor("joiner", "Joiner", "ghosts", party), `There is no team "ghosts".`)
	f.refusedAs(t, f.dmToken, teamActor("joiner", "Joiner", "The Band", party), `There is no team "The Band".`)
	if got := actors(); got != held {
		t.Fatalf("a refused add_actor left %d actors, want the %d held", got, held)
	}

	f.accepted(t, f.dmToken, teamActor("joiner", "Joiner", "watch", party))
	f.accepted(t, f.agentToken, teamActor("lurker", "Lurker", "pack", vttv1.ActorKind_ACTOR_KIND_NON_PARTY))
	st := f.campaign.State()
	if a, b := st.Actors["joiner"].GetTeamId(), st.Actors["lurker"].GetTeamId(); a != "watch" || b != "pack" {
		t.Errorf("the fold holds joiner on %q and lurker on %q, want watch and pack", a, b)
	}
}

// VTT-1269 VTT-1270 VTT-1271 VTT-1272
func TestASetActorTeamPutsAnActorOnATeamTheCampaignHoldsAndIsNotAlreadyOn(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	team := func() string { return f.campaign.State().Actors["a1"].GetTeamId() }

	f.accepted(t, f.dmToken, setActorTeamCmd("a1", "band"))
	if got := team(); got != "band" {
		t.Fatalf("a1 is on %q, want band", got)
	}
	for _, c := range []struct {
		cmd  *vttv1.ClientCommand
		want string
	}{
		{setActorTeamCmd("a1", "band"), "Hero is already on The Band."},
		{setActorTeamCmd("a1", "ghosts"), `There is no team "ghosts".`},
		{setActorTeamCmd("a1", ""), "Say which team Hero is to be on."},
		{setActorTeamCmd("nobody", "band"), "There is no such character."},
		{setActorTeamCmd("nobody", "ghosts"), "There is no such character."},
	} {
		f.refusedAs(t, f.agentToken, c.cmd, c.want)
		if got := team(); got != "band" {
			t.Errorf("a refused %v left a1 on %q", c.cmd.GetCommand(), got)
		}
	}
	f.accepted(t, f.agentToken, setActorTeamCmd("a1", "pack"))
	if got := team(); got != "pack" {
		t.Errorf("a1 is on %q, want pack", got)
	}
}

// VTT-1275
func TestAPlayersAndASpectatorsSetActorTeamAppendsNothingEvenForTheirOwnActor(t *testing.T) {
	f := newTeamlessGWFixture(t)
	f.threeTeams(t)
	f.accepted(t, f.dmToken, setActorTeamCmd("a1", "band"))
	for _, token := range []string{f.playerToken, f.spectatorToken} {
		head := f.head(t)
		if r := f.issue(t, token, setActorTeamCmd("a1", "pack")); r.GetOk() {
			t.Error("a set_actor_team was accepted from a seat that is not the DM's or the agent's")
		}
		if got := f.campaign.State().Actors["a1"].GetTeamId(); got != "band" || f.head(t) != head {
			t.Errorf("a refused set_actor_team left a1 on %q and moved the log", got)
		}
	}
}

// VTT-154
func TestAnAddActorWithNoIDIsAnsweredAboutItsIDWhateverTeamItNames(t *testing.T) {
	f := newGWFixture(t)
	head := f.head(t)
	for _, team := range []string{seedTeam, "ghosts"} {
		res := f.issue(t, f.dmToken, teamActor("", "Nameless", team, vttv1.ActorKind_ACTOR_KIND_NON_PARTY))
		if res.GetOk() || strings.Contains(res.GetError(), "There is no team") ||
			!strings.Contains(res.GetError(), "actor") {
			t.Errorf("an actor with no id on %q is answered %q, want the refusal of its id", team, res.GetError())
		}
	}
	if got := f.head(t); got != head {
		t.Errorf("the refused commands moved the head from %d to %d", head, got)
	}
}
