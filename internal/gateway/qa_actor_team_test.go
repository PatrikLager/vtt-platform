package gateway_test

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

// Three teams whose ids differ from their names, so an id and a name cannot be
// mistaken for each other, and "another team" differs from "the third team".
const (
	qaatSun  = "qa-sun"
	qaatMoon = "qa-moon"
	qaatTide = "qa-tide"
)

var qaatTeamNames = map[string]string{qaatSun: "Sunward", qaatMoon: "Moonbound", qaatTide: "Tidewatch"}

const (
	qaatPM = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	qaatNP = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
)

type qaatTable struct {
	t    *testing.T
	dir  string
	c    *campaign.Campaign
	ids  *identity.DB
	srv  *httptest.Server
	tok  map[string]string // by seat name
	pid  map[string]string
	dm   *qaatConn
	mark int
}

type qaatConn struct {
	t       *testing.T
	conn    *websocket.Conn
	results chan *vttv1.CommandResult
	events  chan *vttv1.Envelope
	raw     chan string
	req     int
	name    string
}

func qaatOpenTable(t *testing.T) *qaatTable {
	t.Helper()
	tb := &qaatTable{t: t, dir: t.TempDir() + "/camp", tok: map[string]string{}, pid: map[string]string{}}
	tb.open()
	for _, s := range []struct {
		name string
		role identity.Role
	}{{"dm", identity.RoleDM}, {"agent", identity.RoleAgent}, {"watcher", identity.RoleSpectator},
		{"p1", identity.RoleSpectator}, {"p2", identity.RoleSpectator}} {
		tok, id, err := tb.ids.CreateInvite("qa "+s.name, s.role)
		if err != nil {
			t.Fatal(err)
		}
		tb.tok[s.name], tb.pid[s.name] = tok, id
	}
	t.Cleanup(tb.shut)
	tb.dm = tb.dial("dm", 0, "")
	return tb
}

func (tb *qaatTable) open() {
	tb.t.Helper()
	c, err := campaign.Open(tb.dir)
	if err != nil {
		tb.t.Fatal(err)
	}
	ids, err := identity.Open(campaign.LogPath(tb.dir))
	if err != nil {
		tb.t.Fatal(err)
	}
	tb.c, tb.ids = c, ids
	tb.srv = httptest.NewServer(gateway.New(c, ids).Handler())
}

func (tb *qaatTable) shut() {
	if tb.srv != nil {
		tb.srv.CloseClientConnections()
		tb.srv.Close()
		tb.ids.Close()
		tb.c.Close()
		tb.srv = nil
	}
}

// restart closes the server, the identity handle and the campaign and opens
// them again on the same directory.
func (tb *qaatTable) restart() {
	tb.t.Helper()
	tb.shut()
	tb.open()
	tb.dm = tb.dial("dm", 0, "")
}

func (tb *qaatTable) dial(seat string, after int64, log string) *qaatConn {
	tb.t.Helper()
	u, _ := url.Parse(tb.srv.URL)
	u.Scheme = "ws"
	u.Path = "/ws"
	q := u.Query()
	q.Set("token", tb.tok[seat])
	q.Set("after", strconv.FormatInt(after, 10))
	if log != "" {
		q.Set("log", log)
	}
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, u.String(), nil)
	if err != nil {
		tb.t.Fatalf("dial %s: %v", seat, err)
	}
	conn.SetReadLimit(1 << 20)
	tb.t.Cleanup(func() { conn.CloseNow() })
	qc := &qaatConn{t: tb.t, conn: conn, name: seat + "/" + log,
		results: make(chan *vttv1.CommandResult, 4096),
		events:  make(chan *vttv1.Envelope, 4096),
		raw:     make(chan string, 8192)}
	go func() {
		for {
			_, raw, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			var f vttv1.ServerFrame
			if err := protojson.Unmarshal(raw, &f); err != nil {
				return
			}
			if r := f.GetResult(); r != nil {
				qc.results <- r
			} else if e := f.GetEvent(); e != nil {
				qc.raw <- string(raw)
				qc.events <- e
			}
		}
	}()
	return qc
}

// do issues cmd and returns its result.
func (qc *qaatConn) do(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	qc.t.Helper()
	qc.req++
	cmd.RequestId = fmt.Sprintf("qaat-%d", qc.req)
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		qc.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := qc.conn.Write(ctx, websocket.MessageText, raw); err != nil {
		qc.t.Fatalf("write: %v", err)
	}
	for {
		select {
		case r := <-qc.results:
			if r.GetRequestId() == cmd.RequestId {
				return r
			}
		case <-time.After(10 * time.Second):
			qc.t.Fatalf("%s: no result for %v", qc.name, cmd)
		}
	}
}

func (qc *qaatConn) ok(cmd *vttv1.ClientCommand) {
	qc.t.Helper()
	if r := qc.do(cmd); !r.GetOk() {
		qc.t.Fatalf("%s: %v refused: %s", qc.name, cmd, r.GetError())
	}
}

// upTo reads this connection's event frames up to the narration whose text
// is text, and returns the ones before it with their raw JSON.
func (qc *qaatConn) upTo(text string) ([]*vttv1.Envelope, string) {
	qc.t.Helper()
	var out []*vttv1.Envelope
	var raws strings.Builder
	for {
		select {
		case e := <-qc.events:
			raw := <-qc.raw
			if e.GetNarrationAdded().GetText() == text {
				return out, raws.String()
			}
			out = append(out, e)
			raws.WriteString(raw)
			raws.WriteString("\n")
		case <-time.After(10 * time.Second):
			qc.t.Fatalf("%s: narration %q never arrived; had %d frames", qc.name, text, len(out))
		}
	}
}

// sync has the DM narrate a fresh mark, which every character log is sent, and
// returns its text.
func (tb *qaatTable) sync() string {
	tb.t.Helper()
	tb.mark++
	text := fmt.Sprintf("qaat mark %d", tb.mark)
	tb.dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddNarration{AddNarration: &vttv1.AddNarration{Text: text}}})
	return text
}

func qaatFold(t *testing.T, st *engine.State, envs []*vttv1.Envelope) *engine.State {
	t.Helper()
	if st == nil {
		st = engine.NewState()
	}
	for i, e := range envs {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("frame %d does not fold: %v\n%s", i, err, protojson.Format(e))
		}
	}
	return st
}

func qaatTeamOf(t *testing.T, st *engine.State, id string) string {
	t.Helper()
	a, ok := st.Actors[id]
	if !ok {
		t.Fatalf("the fold holds no actor %q", id)
	}
	return a.GetTeamId()
}

func qaatAddTeam(id string, st ...*vttv1.TeamStance) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{AddTeam: &vttv1.AddTeam{
		TeamId: id, Name: qaatTeamNames[id], Stances: st}}}
}

func qaatAddActor(id string, kind vttv1.ActorKind, team string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{
		Actor: &vttv1.Actor{ActorId: id, Name: "Name of " + id, Kind: kind, TeamId: team}}}}
}

func qaatPlace(token, actor string, x, y int32) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{PlaceToken: &vttv1.PlaceToken{
		TokenId: token, SceneId: "scn", ActorId: actor, Position: &vttv1.GridPosition{X: x, Y: y}, Name: "tok " + actor}}}
}

func qaatSetTeam(actor, team string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetActorTeam{SetActorTeam: &vttv1.SetActorTeam{
		ActorId: actor, TeamId: team}}}
}

func qaatGrant(actor, pid string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{GrantActorControl: &vttv1.GrantActorControl{
		ActorId: actor, ParticipantId: pid, Kind: qaatPM}}}
}

func qaatRemoveToken(token string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveToken{RemoveToken: &vttv1.RemoveToken{TokenId: token}}}
}

// qaatWorld seeds the table every projection test starts from, the logs' own
// actors last. Party members: hero (sun, p1's), turn (moon, p2's) and ally
// (sun) hold tokens; far (sun) and stray (moon) hold none and are unseen.
// Creatures, each with a token: gob (moon), hound (sun), drift (tide).
func qaatWorld(t *testing.T) *qaatTable {
	t.Helper()
	tb := qaatOpenTable(t)
	if _, err := tb.c.Append(&vttv1.Envelope{EventId: "qaat-scene", Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{SceneId: "scn", Name: "Yard", GridWidth: 12, GridHeight: 12}}}); err != nil {
		t.Fatal(err)
	}
	dm := tb.dm
	dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_StartSession{StartSession: &vttv1.StartSession{Name: "s"}}})
	dm.ok(qaatAddTeam(qaatSun))
	dm.ok(qaatAddTeam(qaatMoon, &vttv1.TeamStance{TeamId: qaatSun, Stance: vttv1.Stance_STANCE_ENEMY}))
	dm.ok(qaatAddTeam(qaatTide, &vttv1.TeamStance{TeamId: qaatSun, Stance: vttv1.Stance_STANCE_NEUTRAL},
		&vttv1.TeamStance{TeamId: qaatMoon, Stance: vttv1.Stance_STANCE_ALLIED}))
	dm.ok(qaatAddActor("ally", qaatPM, qaatSun))
	dm.ok(qaatAddActor("far", qaatPM, qaatSun))
	dm.ok(qaatAddActor("stray", qaatPM, qaatMoon))
	dm.ok(qaatAddActor("gob", qaatNP, qaatMoon))
	dm.ok(qaatAddActor("hound", qaatNP, qaatSun))
	dm.ok(qaatAddActor("drift", qaatNP, qaatTide))
	dm.ok(qaatPlace("t-ally", "ally", 3, 2))
	dm.ok(qaatPlace("t-gob", "gob", 4, 2))
	dm.ok(qaatPlace("t-hound", "hound", 5, 2))
	dm.ok(qaatPlace("t-drift", "drift", 6, 2))
	dm.ok(qaatAddActor("hero", qaatPM, qaatSun))
	dm.ok(qaatAddActor("turn", qaatPM, qaatMoon))
	dm.ok(qaatGrant("hero", tb.pid["p1"]))
	dm.ok(qaatGrant("turn", tb.pid["p2"]))
	dm.ok(qaatPlace("t-hero", "hero", 2, 2))
	dm.ok(qaatPlace("t-turn", "turn", 2, 3))
	return tb
}

func qaatTeamChanges(envs []*vttv1.Envelope) []string {
	var out []string
	for _, e := range envs {
		if c := e.GetActorTeamChanged(); c != nil {
			out = append(out, c.GetActorId()+"="+c.GetTeamId())
		}
	}
	return out
}

func qaatWantTeams(t *testing.T, who string, st *engine.State, want map[string]string) {
	t.Helper()
	for id, team := range want {
		if got := qaatTeamOf(t, st, id); got != team {
			t.Errorf("%s: the fold holds actor %q on team %q, want %q", who, id, got, team)
		}
	}
}

func qaatNoOtherTeam(t *testing.T, who, raw string, own string) {
	t.Helper()
	for id, name := range qaatTeamNames {
		if id != own && strings.Contains(raw, id) {
			t.Errorf("%s: sent the id of team %q, which is not the log's team %q", who, id, own)
		}
		if strings.Contains(raw, name) {
			t.Errorf("%s: sent the name %q of a team", who, name)
		}
	}
	if strings.Contains(raw, "teamAdded") {
		t.Errorf("%s: sent a TeamAdded", who)
	}
	if strings.Contains(raw, "stanceChanged") {
		t.Errorf("%s: sent a StanceChanged", who)
	}
}

// A log read from its start, on a world that held every other actor before the
// log's own actor existed: an unseen party member, a party member in sight and
// a creature in sight each carry the log's team and no other.
//
// VTT-1288 VTT-1289 VTT-1286 VTT-1287
func TestQAATALogReadFromItsStartCarriesOnlyItsOwnActorsTeam(t *testing.T) {
	tb := qaatWorld(t)
	mark := tb.sync()

	p1, raw1 := tb.dial("p1", 0, "hero").upTo(mark)
	st1 := qaatFold(t, nil, p1)
	qaatWantTeams(t, "hero's log", st1, map[string]string{
		"hero": qaatSun, "ally": qaatSun, "far": qaatSun, "hound": qaatSun,
		"turn": "", "stray": "", "gob": "", "drift": ""})
	qaatNoOtherTeam(t, "hero's log", raw1, qaatSun)
	if len(st1.Teams) != 0 {
		t.Errorf("hero's log folds teams %v, want none", st1.Teams)
	}

	// The same world through a log whose own actor is on the moon team: the
	// rule follows the log, not one fixed team.
	p2, raw2 := tb.dial("p2", 0, "turn").upTo(mark)
	st2 := qaatFold(t, nil, p2)
	qaatWantTeams(t, "turn's log", st2, map[string]string{
		"turn": qaatMoon, "stray": qaatMoon, "gob": qaatMoon,
		"hero": "", "ally": "", "far": "", "hound": "", "drift": ""})
	qaatNoOtherTeam(t, "turn's log", raw2, qaatMoon)

	// A spectator on hero's shoulder is sent hero's log.
	w, rawW := tb.dial("watcher", 0, "hero").upTo(mark)
	stW := qaatFold(t, nil, w)
	qaatWantTeams(t, "a spectator on hero's log", stW, map[string]string{
		"hero": qaatSun, "ally": qaatSun, "far": qaatSun, "hound": qaatSun,
		"turn": "", "stray": "", "gob": "", "drift": ""})
	qaatNoOtherTeam(t, "a spectator on hero's log", rawW, qaatSun)
}

// An actor created while the log is live, and one first seen later, are
// carried under the same rule.
//
// VTT-1288 VTT-1289
func TestQAATAnActorThatArrivesLaterCarriesOnlyTheLogsTeam(t *testing.T) {
	tb := qaatWorld(t)
	p1 := tb.dial("p1", 0, "hero")
	p1.upTo(tb.sync())

	tb.dm.ok(qaatAddActor("late-sun", qaatNP, qaatSun))
	tb.dm.ok(qaatAddActor("late-moon", qaatNP, qaatMoon))
	tb.dm.ok(qaatAddActor("late-pm-sun", qaatPM, qaatSun))
	tb.dm.ok(qaatAddActor("late-pm-tide", qaatPM, qaatTide))
	tb.dm.ok(qaatPlace("t-late-sun", "late-sun", 7, 7))
	tb.dm.ok(qaatPlace("t-late-moon", "late-moon", 8, 7))
	// Never seen, changed, then seen: carried as the world holds it at sight.
	tb.dm.ok(qaatAddActor("shade", qaatNP, qaatMoon))
	tb.dm.ok(qaatSetTeam("shade", qaatSun))
	tb.dm.ok(qaatPlace("t-shade", "shade", 9, 7))
	tb.dm.ok(qaatAddActor("wisp", qaatNP, qaatSun))
	tb.dm.ok(qaatSetTeam("wisp", qaatTide))
	tb.dm.ok(qaatPlace("t-wisp", "wisp", 10, 7))
	got, raw := p1.upTo(tb.sync())

	all, _ := tb.dial("p1", 0, "hero").upTo(tb.sync())
	st := qaatFold(t, nil, all)
	qaatWantTeams(t, "hero's log", st, map[string]string{
		"late-sun": qaatSun, "late-moon": "", "late-pm-sun": qaatSun, "late-pm-tide": "",
		"shade": qaatSun, "wisp": ""})
	qaatNoOtherTeam(t, "hero's log", raw, qaatSun)
	if len(got) == 0 {
		t.Fatal("the live log was sent nothing of the new actors")
	}
}

// VTT-1290
func TestQAATAnActorInSightJoiningOrLeavingTheLogsTeamIsToldAtOnce(t *testing.T) {
	tb := qaatWorld(t)
	p1 := tb.dial("p1", 0, "hero")
	p2 := tb.dial("p2", 0, "turn")
	mark := tb.sync()
	h1, _ := p1.upTo(mark)
	h2, _ := p2.upTo(mark)
	st1, st2 := qaatFold(t, nil, h1), qaatFold(t, nil, h2)

	// gob: moon -> sun. Joins hero's team, leaves turn's.
	tb.dm.ok(qaatSetTeam("gob", qaatSun))
	mark = tb.sync()
	f1, raw1 := p1.upTo(mark)
	f2, raw2 := p2.upTo(mark)
	if got := qaatTeamChanges(f1); len(got) != 1 || got[0] != "gob="+qaatSun {
		t.Errorf("hero's log, gob joins its team: sent team changes %v, want [gob=%s]", got, qaatSun)
	}
	if got := qaatTeamChanges(f2); len(got) != 1 || got[0] != "gob=" {
		t.Errorf("turn's log, gob leaves its team: sent team changes %v, want [gob=]", got)
	}
	qaatFold(t, st1, f1)
	qaatFold(t, st2, f2)
	qaatWantTeams(t, "hero's log", st1, map[string]string{"gob": qaatSun})
	qaatWantTeams(t, "turn's log", st2, map[string]string{"gob": ""})
	qaatNoOtherTeam(t, "hero's log", raw1, qaatSun)
	qaatNoOtherTeam(t, "turn's log", raw2, qaatMoon)

	// gob: sun -> tide. Leaves hero's team; to turn's log it was and stays on
	// no team it knows.
	tb.dm.ok(qaatSetTeam("gob", qaatTide))
	mark = tb.sync()
	f1, raw1 = p1.upTo(mark)
	f2, raw2 = p2.upTo(mark)
	if got := qaatTeamChanges(f1); len(got) != 1 || got[0] != "gob=" {
		t.Errorf("hero's log, gob leaves its team: sent team changes %v, want [gob=]", got)
	}
	qaatFold(t, st1, f1)
	qaatFold(t, st2, f2)
	qaatWantTeams(t, "hero's log", st1, map[string]string{"gob": ""})
	qaatWantTeams(t, "turn's log", st2, map[string]string{"gob": ""})
	qaatNoOtherTeam(t, "hero's log", raw1, qaatSun)
	qaatNoOtherTeam(t, "turn's log", raw2, qaatMoon)

	// A party member in sight, ally: sun -> moon. Leaves hero's, joins turn's.
	tb.dm.ok(qaatSetTeam("ally", qaatMoon))
	mark = tb.sync()
	f1, raw1 = p1.upTo(mark)
	f2, raw2 = p2.upTo(mark)
	if got := qaatTeamChanges(f1); len(got) != 1 || got[0] != "ally=" {
		t.Errorf("hero's log, ally leaves its team: sent team changes %v, want [ally=]", got)
	}
	if got := qaatTeamChanges(f2); len(got) != 1 || got[0] != "ally="+qaatMoon {
		t.Errorf("turn's log, ally joins its team: sent team changes %v, want [ally=%s]", got, qaatMoon)
	}
	qaatFold(t, st1, f1)
	qaatFold(t, st2, f2)
	qaatWantTeams(t, "hero's log", st1, map[string]string{"ally": "", "far": qaatSun, "hound": qaatSun, "hero": qaatSun})
	qaatWantTeams(t, "turn's log", st2, map[string]string{"ally": qaatMoon, "turn": qaatMoon})
	qaatNoOtherTeam(t, "hero's log", raw1, qaatSun)
	qaatNoOtherTeam(t, "turn's log", raw2, qaatMoon)
}

// A change between two teams neither of which is the log's: the actor neither
// joins nor leaves the log's team, and a player knows nothing of another team.
//
// Ticket "Rulings this stands on": "A player knows their own team and nothing
// of any other" and item 10: "When an actor the log holds joins or leaves the
// log's team, the log is sent an `ActorTeamChanged`".
func TestQAATAChangeBetweenTwoOtherTeamsSendsTheLogNothing(t *testing.T) {
	tb := qaatWorld(t)
	p1 := tb.dial("p1", 0, "hero")
	p1.upTo(tb.sync())
	tb.dm.ok(qaatSetTeam("gob", qaatTide))   // moon -> tide, in sight
	tb.dm.ok(qaatSetTeam("stray", qaatTide)) // moon -> tide, unseen party member
	got, _ := p1.upTo(tb.sync())
	if len(got) != 0 {
		var s []string
		for _, e := range got {
			s = append(s, protojson.MarshalOptions{}.Format(e))
		}
		t.Errorf("hero's log was sent %d frame(s) for a change between two other teams, want none:\n%s", len(got), strings.Join(s, "\n"))
	}
}

// VTT-1291
func TestQAATAChangeOutOfSightIsToldWhenTheActorIsNextSeen(t *testing.T) {
	tb := qaatWorld(t)
	p1 := tb.dial("p1", 0, "hero")
	h, _ := p1.upTo(tb.sync())
	st := qaatFold(t, nil, h)

	// hound leaves sight, then all three change while unseen.
	tb.dm.ok(qaatRemoveToken("t-hound"))
	f, _ := p1.upTo(tb.sync())
	qaatFold(t, st, f)

	tb.dm.ok(qaatSetTeam("far", qaatMoon))   // unseen party member leaves the log's team
	tb.dm.ok(qaatSetTeam("stray", qaatSun))  // unseen party member joins it
	tb.dm.ok(qaatSetTeam("hound", qaatTide)) // a creature no longer in sight leaves it
	f, raw := p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 0 {
		t.Errorf("hero's log was sent team changes %v for actors out of sight, want none", got)
	}
	qaatFold(t, st, f)
	// "Until an actor is seen again the log keeps what it was last sent of it."
	qaatWantTeams(t, "hero's log, before sight", st, map[string]string{"far": qaatSun, "stray": "", "hound": qaatSun})
	qaatNoOtherTeam(t, "hero's log", raw, qaatSun)

	for _, step := range []struct {
		token, actor, want string
		x                  int32
	}{{"t-far", "far", "", 7}, {"t-stray", "stray", qaatSun, 8}, {"t-hound2", "hound", "", 9}} {
		tb.dm.ok(qaatPlace(step.token, step.actor, step.x, 5))
		f, raw := p1.upTo(tb.sync())
		if got := qaatTeamChanges(f); len(got) != 1 || got[0] != step.actor+"="+step.want {
			t.Errorf("hero's log on sight of %s: sent team changes %v, want [%s=%s]", step.actor, got, step.actor, step.want)
		}
		qaatFold(t, st, f)
		qaatWantTeams(t, "hero's log, on sight", st, map[string]string{step.actor: step.want})
		qaatNoOtherTeam(t, "hero's log", raw, qaatSun)
	}

	// A change that was undone before the actor was seen again is no change
	// the log is owed: it holds the actor as the world does.
	tb.dm.ok(qaatRemoveToken("t-far"))
	tb.dm.ok(qaatSetTeam("far", qaatSun))
	tb.dm.ok(qaatSetTeam("far", qaatTide))
	tb.dm.ok(qaatPlace("t-far2", "far", 7, 6))
	f, raw = p1.upTo(tb.sync())
	qaatFold(t, st, f)
	qaatWantTeams(t, "hero's log, far back in sight where it left", st, map[string]string{"far": ""})
	qaatNoOtherTeam(t, "hero's log", raw, qaatSun)
}

// VTT-1292
func TestQAATTheLogsOwnActorChangingTeamBringsEveryActorToTheNewMembership(t *testing.T) {
	tb := qaatWorld(t)
	p1 := tb.dial("p1", 0, "hero")
	p2 := tb.dial("p2", 0, "turn")
	mark := tb.sync()
	h, _ := p1.upTo(mark)
	h2, _ := p2.upTo(mark)
	st, st2 := qaatFold(t, nil, h), qaatFold(t, nil, h2)

	tb.dm.ok(qaatSetTeam("hero", qaatMoon))
	mark = tb.sync()
	f, raw := p1.upTo(mark)
	got := map[string]bool{}
	for _, c := range qaatTeamChanges(f) {
		got[c] = true
	}
	// At once: its own change, and every actor in sight. Not the unseen two.
	want := []string{"hero=" + qaatMoon, "ally=", "hound=", "turn=" + qaatMoon, "gob=" + qaatMoon}
	for _, w := range want {
		if !got[w] {
			t.Errorf("hero's log, on its own actor's change: no team change %q among %v", w, qaatTeamChanges(f))
		}
	}
	if len(got) != len(want) {
		t.Errorf("hero's log, on its own actor's change: sent team changes %v, want exactly %v", qaatTeamChanges(f), want)
	}
	if len(f) > 0 && f[0].GetActorTeamChanged().GetActorId() != "hero" {
		t.Logf("note: order of the team changes sent: %v", qaatTeamChanges(f))
	}
	qaatFold(t, st, f)
	qaatWantTeams(t, "hero's log, at once", st, map[string]string{
		"hero": qaatMoon, "ally": "", "hound": "", "turn": qaatMoon, "gob": qaatMoon, "drift": "",
		// out of sight: kept as last sent
		"far": qaatSun, "stray": ""})
	// The log's team is now moon: sun must no longer be forwarded, and tide never.
	if strings.Contains(raw, qaatTide) || strings.Contains(raw, qaatSun) {
		t.Errorf("hero's log was sent a team that is not its own after the change:\n%s", raw)
	}

	// turn's log saw hero in sight join its team.
	f2, _ := p2.upTo(mark)
	if got := qaatTeamChanges(f2); len(got) != 1 || got[0] != "hero="+qaatMoon {
		t.Errorf("turn's log, hero joins its team: sent team changes %v, want [hero=%s]", got, qaatMoon)
	}
	qaatFold(t, st2, f2)
	qaatWantTeams(t, "turn's log", st2, map[string]string{"hero": qaatMoon})

	// Out of sight on sight.
	tb.dm.ok(qaatPlace("t-far", "far", 7, 5))
	f, _ = p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 1 || got[0] != "far=" {
		t.Errorf("hero's log on sight of far: sent team changes %v, want [far=]", got)
	}
	qaatFold(t, st, f)
	tb.dm.ok(qaatPlace("t-stray", "stray", 8, 5))
	f, _ = p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 1 || got[0] != "stray="+qaatMoon {
		t.Errorf("hero's log on sight of stray: sent team changes %v, want [stray=%s]", got, qaatMoon)
	}
	qaatFold(t, st, f)
	qaatWantTeams(t, "hero's log, on sight", st, map[string]string{"far": "", "stray": qaatMoon})
}

func qaatSame(a, b []*vttv1.Envelope) string {
	if len(a) != len(b) {
		return fmt.Sprintf("%d frames against %d", len(a), len(b))
	}
	for i := range a {
		if !proto.Equal(a[i], b[i]) {
			return fmt.Sprintf("frame %d differs:\n%s\n%s", i, protojson.Format(a[i]), protojson.Format(b[i]))
		}
	}
	return ""
}

// A log resumed after any of its frames, a log read from its start and a log
// read after a restart are brought to the present by the same frames a live
// reader was sent.
//
// VTT-1290 VTT-1291 VTT-1292
func TestQAATAResumeAStartAndARestartAreSentTheSameFrames(t *testing.T) {
	tb := qaatWorld(t)
	live := tb.dial("p1", 0, "hero")

	tb.dm.ok(qaatSetTeam("gob", qaatSun))   // in sight, joins
	tb.dm.ok(qaatSetTeam("far", qaatTide))  // out of sight, leaves
	tb.dm.ok(qaatSetTeam("ally", qaatMoon)) // in sight, leaves
	tb.dm.ok(qaatPlace("t-far", "far", 7, 5))
	tb.sync()
	tb.dm.ok(qaatSetTeam("hero", qaatMoon)) // own actor
	tb.dm.ok(qaatPlace("t-stray", "stray", 8, 5))
	// Pending across the restart: hound leaves sight, then joins the log's team.
	tb.dm.ok(qaatRemoveToken("t-hound"))
	tb.dm.ok(qaatSetTeam("hound", qaatMoon))
	end := tb.sync()
	liveAll, _ := live.upTo(end)

	want := map[string]string{"hero": qaatMoon, "gob": "", "far": "", "ally": qaatMoon,
		"stray": qaatMoon, "turn": qaatMoon, "hound": "", "drift": ""}
	qaatWantTeams(t, "the live log", qaatFold(t, nil, liveAll), want)
	if n := len(qaatTeamChanges(liveAll)); n < 8 {
		t.Fatalf("fixture: the live log holds %d team changes %v, too few to cut between", n, qaatTeamChanges(liveAll))
	}

	check := func(who string) {
		t.Helper()
		start, raw := tb.dial("p1", 0, "hero").upTo(end)
		if d := qaatSame(start, liveAll); d != "" {
			t.Errorf("%s, read from its start, differs from what the live reader was sent: %s", who, d)
		}
		qaatWantTeams(t, who+" from its start", qaatFold(t, nil, start), want)
		if strings.Contains(raw, qaatTide) || strings.Contains(raw, "teamAdded") || strings.Contains(raw, "stanceChanged") {
			t.Errorf("%s from its start carries another team, a TeamAdded or a StanceChanged", who)
		}
		// Resume after every frame in turn.
		for k := range liveAll {
			res, _ := tb.dial("p1", liveAll[k].GetSequence(), "hero").upTo(end)
			if d := qaatSame(res, liveAll[k+1:]); d != "" {
				t.Errorf("%s, resumed after its frame %d (sequence %d), differs from the live tail: %s", who, k, liveAll[k].GetSequence(), d)
				continue
			}
			st := qaatFold(t, nil, liveAll[:k+1])
			qaatFold(t, st, res)
			qaatWantTeams(t, fmt.Sprintf("%s resumed after frame %d", who, k), st, want)
		}
	}
	check("the log")
	tb.restart()
	check("the log after a restart")

	// After the restart the projection still knows what the log was sent: the
	// change hound made unseen before the restart is told on sight, a new change
	// out of sight stays untold until sight, a change in sight is told at once.
	p1 := tb.dial("p1", 0, "hero")
	all, _ := p1.upTo(end)
	st := qaatFold(t, nil, all)
	tb.dm.ok(qaatPlace("t-hound2", "hound", 10, 10))
	f, _ := p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 1 || got[0] != "hound="+qaatMoon {
		t.Errorf("after a restart, on sight of hound: sent team changes %v, want [hound=%s]", got, qaatMoon)
	}
	qaatFold(t, st, f)
	tb.dm.ok(qaatRemoveToken("t-far"))
	tb.dm.ok(qaatSetTeam("far", qaatMoon))
	tb.dm.ok(qaatSetTeam("gob", qaatMoon))
	f, _ = p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 1 || got[0] != "gob="+qaatMoon {
		t.Errorf("after a restart: sent team changes %v, want [gob=%s]", got, qaatMoon)
	}
	qaatFold(t, st, f)
	tb.dm.ok(qaatPlace("t-far3", "far", 9, 9))
	f, _ = p1.upTo(tb.sync())
	if got := qaatTeamChanges(f); len(got) != 1 || got[0] != "far="+qaatMoon {
		t.Errorf("after a restart, on sight of far: sent team changes %v, want [far=%s]", got, qaatMoon)
	}
	qaatFold(t, st, f)
	qaatWantTeams(t, "after a restart", st, map[string]string{"far": qaatMoon, "gob": qaatMoon, "hound": qaatMoon})
}

// VTT-1293
func TestQAATADMsAndAnAgentsFramesEqualTheWorldLogs(t *testing.T) {
	tb := qaatWorld(t)
	tb.dm.ok(qaatSetTeam("gob", qaatSun))
	tb.dm.ok(qaatSetTeam("far", qaatTide))
	tb.dm.ok(qaatSetTeam("hero", qaatMoon))
	end := tb.sync()

	ch, stop, _, err := tb.c.Subscribe(0, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var world []*vttv1.Envelope
	for {
		e := <-ch
		if e.GetNarrationAdded().GetText() == end {
			break
		}
		world = append(world, e)
	}
	changes := qaatTeamChanges(world)
	wantChanges := []string{"gob=" + qaatSun, "far=" + qaatTide, "hero=" + qaatMoon}
	if strings.Join(changes, ",") != strings.Join(wantChanges, ",") {
		t.Fatalf("the world log holds team changes %v, want %v", changes, wantChanges)
	}
	wst := qaatFold(t, nil, world)
	qaatWantTeams(t, "the world log", wst, map[string]string{"hero": qaatMoon, "turn": qaatMoon, "ally": qaatSun,
		"far": qaatTide, "stray": qaatMoon, "gob": qaatSun, "hound": qaatSun, "drift": qaatTide})

	for _, seat := range []string{"dm", "agent"} {
		got, _ := tb.dial(seat, 0, "").upTo(end)
		if d := qaatSame(got, world); d != "" {
			t.Errorf("%s's frames differ from the world log: %s", seat, d)
		}
		st := qaatFold(t, nil, got)
		qaatWantTeams(t, seat, st, map[string]string{"hero": qaatMoon, "far": qaatTide, "gob": qaatSun, "drift": qaatTide})
	}

	// Live, too: a change after the dial.
	dm2, ag := tb.dial("dm", 0, ""), tb.dial("agent", 0, "")
	mark := tb.sync()
	dm2.upTo(mark)
	ag.upTo(mark)
	tb.dm.ok(qaatSetTeam("drift", qaatSun))
	mark = tb.sync()
	for name, c := range map[string]*qaatConn{"dm": dm2, "agent": ag} {
		f, _ := c.upTo(mark)
		if len(f) != 1 || f[0].GetActorTeamChanged().GetActorId() != "drift" || f[0].GetActorTeamChanged().GetTeamId() != qaatSun {
			t.Errorf("%s live: got %d frames %v, want one ActorTeamChanged drift=%s", name, len(f), qaatTeamChanges(f), qaatSun)
		}
	}
}

func qaatHead(t *testing.T, c *campaign.Campaign) int {
	t.Helper()
	ch, stop, head, err := c.Subscribe(0, 4096)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	_ = ch
	return int(head)
}

// VTT-1266 VTT-1267 VTT-1268
func TestQAATAddActorIsRefusedWithoutATeamTheCampaignHolds(t *testing.T) {
	tb := qaatWorld(t)
	for _, seat := range []string{"dm", "agent"} {
		conn := tb.dial(seat, 0, "")
		before := qaatHead(t, tb.c)

		r := conn.do(qaatAddActor("x-noteam-"+seat, qaatNP, ""))
		if r.GetOk() {
			t.Errorf("%s: add_actor naming no team was accepted", seat)
		}
		if !strings.Contains(strings.ToLower(r.GetError()), "team") {
			t.Errorf("%s: add_actor naming no team is refused with %q, which does not say a team is missing", seat, r.GetError())
		}

		r = conn.do(qaatAddActor("x-neither-"+seat, vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED, ""))
		if r.GetOk() {
			t.Errorf("%s: add_actor naming neither kind nor team was accepted", seat)
		}
		if !strings.Contains(strings.ToLower(r.GetError()), "kind") {
			t.Errorf("%s: add_actor naming neither is refused with %q, want an answer about its kind", seat, r.GetError())
		}
		// The no-kind answer is the one given today for an actor with a team.
		rk := conn.do(qaatAddActor("x-nokind-"+seat, vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED, qaatSun))
		if rk.GetOk() || strings.ReplaceAll(rk.GetError(), "x-nokind-", "x-neither-") != r.GetError() {
			t.Errorf("%s: naming neither is answered %q, naming a team and no kind %q; want the same answer", seat, r.GetError(), rk.GetError())
		}

		r = conn.do(qaatAddActor("x-unheld-"+seat, qaatNP, "qa-nowhere"))
		if r.GetOk() {
			t.Errorf("%s: add_actor naming a team the campaign does not hold was accepted", seat)
		}
		// A team's NAME is not its id.
		r = conn.do(qaatAddActor("x-byname-"+seat, qaatNP, qaatTeamNames[qaatSun]))
		if r.GetOk() {
			t.Errorf("%s: add_actor naming a team by its name was accepted", seat)
		}

		if after := qaatHead(t, tb.c); after != before {
			t.Errorf("%s: refused add_actors appended %d event(s)", seat, after-before)
		}
		st := tb.c.State()
		for _, id := range []string{"x-noteam-", "x-neither-", "x-nokind-", "x-unheld-", "x-byname-"} {
			if _, ok := st.Actors[id+seat]; ok {
				t.Errorf("%s: the refused actor %s is in the fold", seat, id+seat)
			}
		}

		conn.ok(qaatAddActor("x-ok-"+seat, qaatNP, qaatTide))
		if got := tb.c.State().Actors["x-ok-"+seat].GetTeamId(); got != qaatTide {
			t.Errorf("%s: the accepted actor folds team %q, want %q", seat, got, qaatTide)
		}
		if after := qaatHead(t, tb.c); after != before+1 {
			t.Errorf("%s: an accepted add_actor appended %d event(s), want 1", seat, after-before)
		}
	}
}

// VTT-1275 VTT-1271
func TestQAATSetActorTeamIsTheDMsAndTheAgentsAlone(t *testing.T) {
	tb := qaatWorld(t)
	// hero is p1's, so p1 is a player; the watcher is a spectator.
	for _, seat := range []string{"p1", "watcher"} {
		conn := tb.dial(seat, 0, "hero")
		before := qaatHead(t, tb.c)
		for _, target := range []string{"hero", "gob"} {
			r := conn.do(qaatSetTeam(target, qaatTide))
			if r.GetOk() {
				t.Errorf("%s: set_actor_team of %s was accepted", seat, target)
			}
			if !strings.Contains(r.GetError(), "not authorized") {
				t.Errorf("%s: set_actor_team is refused with %q, want an unauthorized refusal", seat, r.GetError())
			}
			part, _ := tb.ids.Lookup(tb.pid[seat])
			aerr := gateway.Authorize(part, qaatSetTeam(target, qaatTide), tb.c.State())
			if !errors.Is(aerr, gateway.ErrUnauthorized) {
				t.Errorf("%s: Authorize answers %v, want ErrUnauthorized", seat, aerr)
			}
		}
		if after := qaatHead(t, tb.c); after != before {
			t.Errorf("%s: refused set_actor_team appended %d event(s)", seat, after-before)
		}
	}
	qaatWantTeams(t, "the world", tb.c.State(), map[string]string{"hero": qaatSun, "gob": qaatMoon})

	for i, seat := range []string{"dm", "agent"} {
		conn := tb.dial(seat, 0, "")
		before := qaatHead(t, tb.c)
		team := []string{qaatTide, qaatSun}[i]
		conn.ok(qaatSetTeam("gob", team))
		if after := qaatHead(t, tb.c); after != before+1 {
			t.Errorf("%s: set_actor_team appended %d event(s), want 1", seat, after-before)
		}
		ch, stop, _, err := tb.c.Subscribe(int64(before), 16)
		if err != nil {
			t.Fatal(err)
		}
		e := <-ch
		stop()
		if c := e.GetActorTeamChanged(); c.GetActorId() != "gob" || c.GetTeamId() != team {
			t.Errorf("%s: the appended event is %s, want ActorTeamChanged gob=%s", seat, protojson.Format(e), team)
		}
		qaatWantTeams(t, "the world after "+seat, tb.c.State(), map[string]string{"gob": team, "hero": qaatSun, "drift": qaatTide})
	}
}

// VTT-1269 VTT-1270
func TestQAATSetActorTeamRefusals(t *testing.T) {
	tb := qaatWorld(t)
	for _, seat := range []string{"dm", "agent"} {
		conn := tb.dial(seat, 0, "")
		before := qaatHead(t, tb.c)
		for name, cmd := range map[string]*vttv1.ClientCommand{
			"a team the campaign does not hold":   qaatSetTeam("gob", "qa-nowhere"),
			"a team named by its name":            qaatSetTeam("gob", qaatTeamNames[qaatSun]),
			"no team":                             qaatSetTeam("gob", ""),
			"an actor the campaign does not hold": qaatSetTeam("nobody", qaatSun),
			"the team the actor is on":            qaatSetTeam("gob", qaatMoon),
			"the team a party member is on":       qaatSetTeam("hero", qaatSun),
		} {
			if r := conn.do(cmd); r.GetOk() {
				t.Errorf("%s: set_actor_team with %s was accepted", seat, name)
			} else if r.GetError() == "" {
				t.Errorf("%s: set_actor_team with %s is refused in no words", seat, name)
			}
		}
		if after := qaatHead(t, tb.c); after != before {
			t.Errorf("%s: refused set_actor_teams appended %d event(s)", seat, after-before)
		}
		qaatWantTeams(t, "the world", tb.c.State(), map[string]string{"gob": qaatMoon, "hero": qaatSun})
	}
}
