package gateway_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qatmEnemy   = vttv1.Stance_STANCE_ENEMY
	qatmNeutral = vttv1.Stance_STANCE_NEUTRAL
	qatmAllied  = vttv1.Stance_STANCE_ALLIED
	qatmUnspec  = vttv1.Stance_STANCE_UNSPECIFIED
	qatmWait    = 10 * time.Second
	qatmHero    = "hero"
)

// qatmTable is one served campaign with a DM, an agent, a player (who
// controls the party member qatmHero) and a spectator.
type qatmTable struct {
	t   *testing.T
	c   *campaign.Campaign
	ids *identity.DB
	url string

	dmTok, agentTok, playerTok, spectatorTok string
	playerID                                 string

	dm, agent *qatmConn
}

type qatmConn struct {
	t    *testing.T
	ws   *websocket.Conn
	name string

	mu     sync.Mutex
	frames []*vttv1.ServerFrame
	closed bool
	n      int
}

func qatmOpen(t *testing.T, advs map[string]*adventure.Adventure, rs *rules.Ruleset) *qatmTable {
	t.Helper()
	dir := t.TempDir()
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatalf("campaign.Open: %v", err)
	}
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatalf("identity.Open: %v", err)
	}
	tb := &qatmTable{t: t, c: c, ids: ids}
	mint := func(name string, role identity.Role) (string, string) {
		tok, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatalf("CreateInvite(%s): %v", name, err)
		}
		return tok, id
	}
	tb.dmTok, _ = mint("Dana", identity.RoleDM)
	tb.agentTok, _ = mint("Agent", identity.RoleAgent)
	tb.playerTok, tb.playerID = mint("Pia", identity.RoleSpectator)
	tb.spectatorTok, _ = mint("Sam", identity.RoleSpectator)

	srv := gateway.New(c, ids)
	if rs != nil {
		srv = srv.WithRuleset(rs)
	}
	if advs != nil {
		srv = srv.WithAdventures(advs)
	}
	hs := httptest.NewServer(srv.Handler())
	tb.url = "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws"
	t.Cleanup(func() {
		hs.CloseClientConnections()
		hs.Close()
		_ = c.Close()
		_ = ids.Close()
	})

	// A spectator becomes a player by being given a party member. Seeded as
	// events: the command needs a team, and these tests start from none.
	mustAppend(t, c, "qatm-hero", &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{ActorId: qatmHero, Name: "Hero", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER},
	}})
	mustAppend(t, c, "qatm-grant", &vttv1.Envelope_ActorControlGranted{
		ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: qatmHero, ParticipantId: tb.playerID, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		}})
	tb.dm = tb.dial("dm", tb.dmTok, 0, "")
	tb.agent = tb.dial("agent", tb.agentTok, 0, "")
	return tb
}

func (tb *qatmTable) dial(name, token string, after int64, log string) *qatmConn {
	tb.t.Helper()
	q := url.Values{"token": {token}}
	if after != 0 {
		q.Set("after", fmt.Sprint(after))
	}
	if log != "" {
		q.Set("log", log)
	}
	ctx, cancel := context.WithTimeout(context.Background(), qatmWait)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, tb.url+"?"+q.Encode(), nil)
	if err != nil {
		tb.t.Fatalf("dial as %s: %v", name, err)
	}
	ws.SetReadLimit(1 << 22)
	cn := &qatmConn{t: tb.t, ws: ws, name: name}
	go cn.read()
	tb.t.Cleanup(func() { _ = ws.CloseNow() })
	return cn
}

func (cn *qatmConn) read() {
	for {
		_, raw, err := cn.ws.Read(context.Background())
		if err != nil {
			cn.mu.Lock()
			cn.closed = true
			cn.mu.Unlock()
			return
		}
		var f vttv1.ServerFrame
		if err := (protojson.UnmarshalOptions{}).Unmarshal(raw, &f); err != nil {
			cn.mu.Lock()
			cn.closed = true
			cn.mu.Unlock()
			return
		}
		cn.mu.Lock()
		cn.frames = append(cn.frames, &f)
		cn.mu.Unlock()
	}
}

func (cn *qatmConn) close() { _ = cn.ws.CloseNow() }

// until waits for the first frame pred accepts and returns it.
func (cn *qatmConn) until(what string, pred func(*vttv1.ServerFrame) bool) *vttv1.ServerFrame {
	cn.t.Helper()
	deadline := time.Now().Add(qatmWait)
	for {
		cn.mu.Lock()
		for _, f := range cn.frames {
			if pred(f) {
				cn.mu.Unlock()
				return f
			}
		}
		closed := cn.closed
		cn.mu.Unlock()
		if closed || time.Now().After(deadline) {
			cn.t.Fatalf("%s: never received %s (closed=%v)", cn.name, what, closed)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// do sends cmd and returns the server's result for it.
func (cn *qatmConn) do(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	cn.t.Helper()
	cn.mu.Lock()
	cn.n++
	id := fmt.Sprintf("%s-%d", cn.name, cn.n)
	cn.mu.Unlock()
	cmd = proto.Clone(cmd).(*vttv1.ClientCommand)
	cmd.RequestId = id
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		cn.t.Fatalf("marshal command: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), qatmWait)
	defer cancel()
	if err := cn.ws.Write(ctx, websocket.MessageText, raw); err != nil {
		cn.t.Fatalf("%s: write: %v", cn.name, err)
	}
	f := cn.until("the result of "+id, func(f *vttv1.ServerFrame) bool { return f.GetResult().GetRequestId() == id })
	return f.GetResult()
}

func (cn *qatmConn) accepted(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	cn.t.Helper()
	res := cn.do(cmd)
	if !res.GetOk() {
		cn.t.Fatalf("%s: %v was refused: %s", cn.name, cmd, res.GetError())
	}
	return res
}

// events returns every event frame received so far, in order.
func (cn *qatmConn) events() []*vttv1.Envelope {
	cn.mu.Lock()
	defer cn.mu.Unlock()
	var out []*vttv1.Envelope
	for _, f := range cn.frames {
		if e := f.GetEvent(); e != nil {
			out = append(out, e)
		}
	}
	return out
}

// untilNarration waits for the narration with that text and returns every
// event received up to and including it.
func (cn *qatmConn) untilNarration(text string) []*vttv1.Envelope {
	cn.t.Helper()
	cn.until("the narration "+text, func(f *vttv1.ServerFrame) bool {
		return f.GetEvent().GetNarrationAdded().GetText() == text
	})
	var out []*vttv1.Envelope
	for _, e := range cn.events() {
		out = append(out, e)
		if e.GetNarrationAdded().GetText() == text {
			break
		}
	}
	return out
}

// world reads the whole world log.
func (tb *qatmTable) world() []*vttv1.Envelope {
	tb.t.Helper()
	ch, stop, head, err := tb.c.Subscribe(0, 8192)
	if err != nil {
		tb.t.Fatalf("Subscribe: %v", err)
	}
	defer stop()
	var out []*vttv1.Envelope
	for int64(len(out)) < head {
		select {
		case e, ok := <-ch:
			if !ok {
				tb.t.Fatalf("the world subscription closed at %d of %d", len(out), head)
			}
			out = append(out, e)
		case <-time.After(qatmWait):
			tb.t.Fatalf("the world log gave %d of %d events", len(out), head)
		}
	}
	return out
}

func qatmAddTeam(id, name string, stances ...*vttv1.TeamStance) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{AddTeam: &vttv1.AddTeam{
		TeamId: id, Name: name, Stances: stances,
	}}}
}

func qatmSetStance(a, b string, s vttv1.Stance) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetStance{SetStance: &vttv1.SetStance{
		TeamA: a, TeamB: b, Stance: s,
	}}}
}

func qatmNarrate(text string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddNarration{AddNarration: &vttv1.AddNarration{Text: text}}}
}

func qatmLoadAdventure(id string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadAdventure{LoadAdventure: &vttv1.LoadAdventure{AdventureId: id}}}
}

func qatmToward(id string, s vttv1.Stance) *vttv1.TeamStance {
	return &vttv1.TeamStance{TeamId: id, Stance: s}
}

// threeTeams has the DM add wolves and ravens and the agent add otters:
// wolves-ravens enemy, wolves-otters allied, ravens-otters neutral.
func (tb *qatmTable) threeTeams() {
	tb.t.Helper()
	tb.dm.accepted(qatmAddTeam("t-wolves", "The Wolves"))
	tb.dm.accepted(qatmAddTeam("t-ravens", "The Ravens", qatmToward("t-wolves", qatmEnemy)))
	tb.agent.accepted(qatmAddTeam("t-otters", "The Otters", qatmToward("t-ravens", qatmNeutral), qatmToward("t-wolves", qatmAllied)))
}

func qatmStances(st *engine.State) map[string]vttv1.Stance {
	out := map[string]vttv1.Stance{}
	for a := range st.Teams {
		for b := range st.Teams {
			if a < b {
				out[a+"|"+b] = st.Stance(a, b)
				if st.Stance(b, a) != st.Stance(a, b) {
					out[b+"|"+a+" (reversed)"] = st.Stance(b, a)
				}
			}
		}
	}
	return out
}

func qatmNames(st *engine.State) map[string]string {
	out := map[string]string{}
	for id, team := range st.Teams {
		out[id] = team.Name
	}
	return out
}

// refused requires that cmd is refused with words, appends nothing and
// leaves the fold's teams and stances as they were.
func (tb *qatmTable) refused(cn *qatmConn, what string, cmd *vttv1.ClientCommand) string {
	tb.t.Helper()
	before, namesBefore, stancesBefore := len(tb.world()), qatmNames(tb.c.State()), qatmStances(tb.c.State())
	res := cn.do(cmd)
	if res.GetOk() {
		tb.t.Errorf("%s: %s was accepted, want a refusal", cn.name, what)
	} else if res.GetError() == "" {
		tb.t.Errorf("%s: %s was refused with no words", cn.name, what)
	}
	if after := len(tb.world()); after != before {
		tb.t.Errorf("%s: %s appended %d events, want none", cn.name, what, after-before)
	}
	if got := qatmNames(tb.c.State()); !reflect.DeepEqual(got, namesBefore) {
		tb.t.Errorf("%s: %s changed the teams held: %v, was %v", cn.name, what, got, namesBefore)
	}
	if got := qatmStances(tb.c.State()); !reflect.DeepEqual(got, stancesBefore) {
		tb.t.Errorf("%s: %s changed the stances held: %v, was %v", cn.name, what, got, stancesBefore)
	}
	return res.GetError()
}

// VTT-1252
func TestQATMADMsAndAnAgentsAddTeamAppendsOneTeamAddedAndTheFoldHoldsIt(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	steps := []struct {
		by  *qatmConn
		cmd *vttv1.ClientCommand
	}{
		{tb.dm, qatmAddTeam("t-wolves", "The Wolves")},
		{tb.agent, qatmAddTeam("t-ravens", "The Ravens", qatmToward("t-wolves", qatmEnemy))},
		{tb.dm, qatmAddTeam("t-otters", "The Otters", qatmToward("t-ravens", qatmNeutral), qatmToward("t-wolves", qatmAllied))},
	}
	for _, s := range steps {
		before := tb.world()
		res := s.by.accepted(s.cmd)
		after := tb.world()
		if len(after) != len(before)+1 {
			t.Fatalf("%s: add_team appended %d events, want one", s.by.name, len(after)-len(before))
		}
		last := after[len(after)-1]
		ta := last.GetTeamAdded()
		if ta == nil {
			t.Fatalf("%s: add_team appended %v, want a TeamAdded", s.by.name, last)
		}
		want := s.cmd.GetAddTeam()
		if ta.GetTeamId() != want.GetTeamId() || ta.GetName() != want.GetName() {
			t.Errorf("TeamAdded holds id %q name %q, want %q %q", ta.GetTeamId(), ta.GetName(), want.GetTeamId(), want.GetName())
		}
		got := map[string]vttv1.Stance{}
		for _, ts := range ta.GetStances() {
			got[ts.GetTeamId()] = ts.GetStance()
		}
		wantStances := map[string]vttv1.Stance{}
		for _, ts := range want.GetStances() {
			wantStances[ts.GetTeamId()] = ts.GetStance()
		}
		if !reflect.DeepEqual(got, wantStances) || len(ta.GetStances()) != len(want.GetStances()) {
			t.Errorf("TeamAdded holds stances %v, want %v", ta.GetStances(), want.GetStances())
		}
		if res.GetSequence() != last.GetSequence() {
			t.Errorf("the result names sequence %d, the TeamAdded is %d", res.GetSequence(), last.GetSequence())
		}
	}
	st := tb.c.State()
	wantNames := map[string]string{"t-wolves": "The Wolves", "t-ravens": "The Ravens", "t-otters": "The Otters"}
	if got := qatmNames(st); !reflect.DeepEqual(got, wantNames) {
		t.Errorf("the fold holds teams %v, want %v", got, wantNames)
	}
	wantStances := map[string]vttv1.Stance{
		"t-ravens|t-wolves": qatmEnemy, "t-otters|t-wolves": qatmAllied, "t-otters|t-ravens": qatmNeutral,
	}
	if got := qatmStances(st); !reflect.DeepEqual(got, wantStances) {
		t.Errorf("the fold holds stances %v, want %v", got, wantStances)
	}
}

// VTT-1253
func TestQATMAnAddTeamForAnIdTheCampaignHoldsIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.refused(tb.dm, "add_team of a held id under a new name", qatmAddTeam("t-ravens", "Other Ravens",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-otters", qatmNeutral)))
	tb.refused(tb.agent, "add_team of a held id, stances toward all three", qatmAddTeam("t-ravens", "The Ravens",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-otters", qatmNeutral), qatmToward("t-ravens", qatmAllied)))
}

// VTT-1254
func TestQATMAnAddTeamWithAnEmptyOrOverLongIdIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.refused(tb.dm, "add_team with an empty id", qatmAddTeam("", "The Wolves"))
	tb.refused(tb.agent, "add_team with a 129-byte id", qatmAddTeam(strings.Repeat("i", 129), "The Wolves"))
	tb.dm.accepted(qatmAddTeam(strings.Repeat("i", 128), "The Wolves"))
}

// VTT-1255
func TestQATMAnAddTeamWithAnEmptyOrOverLongNameIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.refused(tb.dm, "add_team with an empty name", qatmAddTeam("t-wolves", ""))
	tb.refused(tb.agent, "add_team with a 257-byte name", qatmAddTeam("t-wolves", strings.Repeat("n", 257)))
	tb.dm.accepted(qatmAddTeam("t-wolves", strings.Repeat("n", 256)))
}

// VTT-1256
func TestQATMAnAddTeamLeavingAHeldTeamWithoutAStanceIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	held := []string{"t-wolves", "t-ravens", "t-otters"}
	for _, left := range held {
		var stances []*vttv1.TeamStance
		for _, id := range held {
			if id != left {
				stances = append(stances, qatmToward(id, qatmNeutral))
			}
		}
		tb.refused(tb.dm, "add_team with no stance toward "+left, qatmAddTeam("t-fourth", "The Fourth", stances...))
	}
	tb.refused(tb.agent, "add_team naming no stance at all", qatmAddTeam("t-fourth", "The Fourth"))
}

// VTT-1257
func TestQATMAnAddTeamNamingAStanceTowardATeamNotHeldIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.refused(tb.dm, "the first add_team naming a stance", qatmAddTeam("t-wolves", "The Wolves", qatmToward("t-ghosts", qatmEnemy)))
	tb.threeTeams()
	all := []*vttv1.TeamStance{qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy)}
	tb.refused(tb.dm, "add_team with a stance toward a team not held",
		qatmAddTeam("t-fourth", "The Fourth", append(all[:3:3], qatmToward("t-ghosts", qatmEnemy))...))
	tb.refused(tb.dm, "add_team with a stance toward a team of no id",
		qatmAddTeam("t-fourth", "The Fourth", append(all[:3:3], qatmToward("", qatmEnemy))...))
	tb.refused(tb.agent, "add_team with a stance toward itself",
		qatmAddTeam("t-fourth", "The Fourth", append(all[:3:3], qatmToward("t-fourth", qatmAllied))...))
}

// VTT-1258
func TestQATMAnAddTeamNamingTheSameTeamTwiceIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	all := []*vttv1.TeamStance{qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy)}
	tb.refused(tb.dm, "add_team naming wolves twice, two stances",
		qatmAddTeam("t-fourth", "The Fourth", append(all[:3:3], qatmToward("t-wolves", qatmAllied))...))
	tb.refused(tb.agent, "add_team naming otters twice, one stance",
		qatmAddTeam("t-fourth", "The Fourth", append(all[:3:3], qatmToward("t-otters", qatmEnemy))...))
}

// VTT-1259
func TestQATMAnAddTeamNamingAnUnspecifiedStanceIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	for at := 0; at < 3; at++ {
		all := []*vttv1.TeamStance{qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmNeutral), qatmToward("t-otters", qatmAllied)}
		all[at].Stance = qatmUnspec
		tb.refused(tb.dm, fmt.Sprintf("add_team with stance %d unspecified", at), qatmAddTeam("t-fourth", "The Fourth", all...))
	}
}

// VTT-1261
func TestQATMADMsAndAnAgentsSetStanceAppendsOneStanceChangedAndTheFoldHoldsIt(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	steps := []struct {
		by   *qatmConn
		a, b string
		to   vttv1.Stance
		want map[string]vttv1.Stance
	}{
		{tb.dm, "t-wolves", "t-ravens", qatmNeutral, map[string]vttv1.Stance{
			"t-ravens|t-wolves": qatmNeutral, "t-otters|t-wolves": qatmAllied, "t-otters|t-ravens": qatmNeutral}},
		// The agent names the pair in the other order from the one it was added in.
		{tb.agent, "t-wolves", "t-otters", qatmEnemy, map[string]vttv1.Stance{
			"t-ravens|t-wolves": qatmNeutral, "t-otters|t-wolves": qatmEnemy, "t-otters|t-ravens": qatmNeutral}},
		{tb.dm, "t-otters", "t-ravens", qatmAllied, map[string]vttv1.Stance{
			"t-ravens|t-wolves": qatmNeutral, "t-otters|t-wolves": qatmEnemy, "t-otters|t-ravens": qatmAllied}},
	}
	for _, s := range steps {
		before := tb.world()
		s.by.accepted(qatmSetStance(s.a, s.b, s.to))
		after := tb.world()
		if len(after) != len(before)+1 {
			t.Fatalf("%s: set_stance appended %d events, want one", s.by.name, len(after)-len(before))
		}
		sc := after[len(after)-1].GetStanceChanged()
		if sc == nil {
			t.Fatalf("%s: set_stance appended %v, want a StanceChanged", s.by.name, after[len(after)-1])
		}
		pair := map[string]bool{sc.GetTeamA(): true, sc.GetTeamB(): true}
		if !pair[s.a] || !pair[s.b] || len(pair) != 2 || sc.GetStance() != s.to {
			t.Errorf("StanceChanged is %v, want %s and %s at %v", sc, s.a, s.b, s.to)
		}
		// VTT-1260: qatmStances reports a pair read differently in its two orders.
		if got := qatmStances(tb.c.State()); !reflect.DeepEqual(got, s.want) {
			t.Errorf("after set_stance(%s, %s, %v) the fold holds %v, want %v", s.a, s.b, s.to, got, s.want)
		}
	}
}

// VTT-1262
func TestQATMASetStanceNamingATeamTheCampaignDoesNotHoldIsRefused(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.refused(tb.dm, "set_stance toward a team not held", qatmSetStance("t-wolves", "t-ghosts", qatmNeutral))
	tb.refused(tb.agent, "set_stance from a team not held", qatmSetStance("t-ghosts", "t-wolves", qatmNeutral))
	tb.refused(tb.dm, "set_stance naming a team by its name", qatmSetStance("The Wolves", "t-ravens", qatmNeutral))
	tb.refused(tb.dm, "set_stance naming no first team", qatmSetStance("", "t-ravens", qatmNeutral))
}

// VTT-1263
func TestQATMASetStancePairingATeamWithItselfIsRefused(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	for _, s := range []vttv1.Stance{qatmEnemy, qatmNeutral, qatmAllied} {
		tb.refused(tb.dm, fmt.Sprintf("set_stance of wolves with itself to %v", s), qatmSetStance("t-wolves", "t-wolves", s))
	}
	tb.refused(tb.agent, "set_stance of otters with itself", qatmSetStance("t-otters", "t-otters", qatmAllied))
}

// VTT-1264
func TestQATMASetStanceNamingAnUnspecifiedStanceIsRefused(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.refused(tb.dm, "set_stance to unspecified", qatmSetStance("t-wolves", "t-ravens", qatmUnspec))
	tb.refused(tb.agent, "set_stance to unspecified", qatmSetStance("t-otters", "t-ravens", qatmUnspec))
}

// VTT-1265
func TestQATMASetStanceToTheStanceItsPairAlreadyHasIsRefusedAndAppendsNothing(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.refused(tb.dm, "set_stance of wolves-ravens to enemy, which it has", qatmSetStance("t-wolves", "t-ravens", qatmEnemy))
	tb.refused(tb.agent, "the same in the other order", qatmSetStance("t-ravens", "t-wolves", qatmEnemy))
	tb.refused(tb.dm, "set_stance of otters-wolves to allied, which it has", qatmSetStance("t-otters", "t-wolves", qatmAllied))
	tb.refused(tb.dm, "set_stance of ravens-otters to neutral, which it has", qatmSetStance("t-ravens", "t-otters", qatmNeutral))
	// After a change, the new stance is the one refused and the old one accepted.
	tb.dm.accepted(qatmSetStance("t-ravens", "t-wolves", qatmAllied))
	tb.refused(tb.dm, "set_stance to the stance just set", qatmSetStance("t-wolves", "t-ravens", qatmAllied))
	tb.dm.accepted(qatmSetStance("t-wolves", "t-ravens", qatmEnemy))
}

// VTT-1261
func TestQATMTheWorldLogReplaysToTheTeamsAndStancesTheFoldHolds(t *testing.T) {
	// Item 8: "The world log holds every team, stance".
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.dm.accepted(qatmSetStance("t-otters", "t-wolves", qatmEnemy))
	tb.agent.accepted(qatmSetStance("t-wolves", "t-ravens", qatmNeutral))
	replayed, err := campaign.FoldPrefix(tb.world())
	if err != nil {
		t.Fatalf("the world log does not replay: %v", err)
	}
	wantNames := map[string]string{"t-wolves": "The Wolves", "t-ravens": "The Ravens", "t-otters": "The Otters"}
	wantStances := map[string]vttv1.Stance{
		"t-ravens|t-wolves": qatmNeutral, "t-otters|t-wolves": qatmEnemy, "t-otters|t-ravens": qatmNeutral,
	}
	for name, st := range map[string]*engine.State{"the live fold": tb.c.State(), "the replayed log": replayed} {
		if got := qatmNames(st); !reflect.DeepEqual(got, wantNames) {
			t.Errorf("%s holds teams %v, want %v", name, got, wantNames)
		}
		if got := qatmStances(st); !reflect.DeepEqual(got, wantStances) {
			t.Errorf("%s holds stances %v, want %v", name, got, wantStances)
		}
	}
}

// VTT-1273
func TestQATMAddTeamIsRefusedForAPlayerAndForASpectator(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	// A command a DM is answered ok for, so the refusal is the role's.
	cmd := qatmAddTeam("t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmNeutral), qatmToward("t-otters", qatmAllied))
	tb.refused(player, "a player's add_team", cmd)
	tb.refused(spectator, "a spectator's add_team", cmd)
	tb.refused(player, "a player's first-team-shaped add_team", qatmAddTeam("t-fifth", "The Fifth"))
	tb.agent.accepted(cmd)
}

// VTT-1274
func TestQATMSetStanceIsRefusedForAPlayerAndForASpectator(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	cmd := qatmSetStance("t-wolves", "t-ravens", qatmAllied)
	tb.refused(player, "a player's set_stance", cmd)
	tb.refused(spectator, "a spectator's set_stance", cmd)
	tb.agent.accepted(cmd)
}

// VTT-1273
func TestQATMAuthorizeAdmitsTheDMAndTheAgentAloneToAddTeamAndSetStance(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	st := tb.c.State()
	people, err := tb.ids.List()
	if err != nil {
		t.Fatal(err)
	}
	cmds := map[string]*vttv1.ClientCommand{
		"add_team": qatmAddTeam("t-fourth", "The Fourth",
			qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmNeutral), qatmToward("t-otters", qatmAllied)),
		// VTT-1274
		"set_stance": qatmSetStance("t-wolves", "t-ravens", qatmAllied),
	}
	want := map[string]bool{"Dana": true, "Agent": true, "Pia": false, "Sam": false}
	if len(people) != len(want) {
		t.Fatalf("the table holds %d participants, want %d", len(people), len(want))
	}
	for _, p := range people {
		for name, cmd := range cmds {
			err := gateway.Authorize(p, cmd, st)
			if want[p.Name] && err != nil {
				t.Errorf("%s (%s) is refused %s: %v", p.Name, p.Role, name, err)
			}
			if !want[p.Name] && err == nil {
				t.Errorf("%s (%s) is admitted to %s", p.Name, p.Role, name)
			}
		}
	}
}

// VTT-1293
func TestQATMADMsAndAnAgentsFramesOfTeamsAndStancesEqualTheWorldLogs(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.dm.accepted(qatmSetStance("t-otters", "t-ravens", qatmEnemy))
	tb.agent.accepted(qatmSetStance("t-wolves", "t-ravens", qatmAllied))
	tb.dm.accepted(qatmNarrate("qatm-end"))
	log := tb.world()
	teams, stances := 0, 0
	for _, e := range log {
		if e.GetTeamAdded() != nil {
			teams++
		}
		if e.GetStanceChanged() != nil {
			stances++
		}
	}
	if teams != 3 || stances != 2 {
		t.Fatalf("the world log holds %d TeamAdded and %d StanceChanged, want 3 and 2", teams, stances)
	}
	// Two that were connected throughout, and two that open afterwards.
	conns := []*qatmConn{tb.dm, tb.agent, tb.dial("dm-late", tb.dmTok, 0, ""), tb.dial("agent-late", tb.agentTok, 0, "")}
	for _, cn := range conns {
		got := cn.untilNarration("qatm-end")
		if len(got) != len(log) {
			t.Errorf("%s was sent %d events, the log holds %d", cn.name, len(got), len(log))
			continue
		}
		for i := range log {
			if !proto.Equal(got[i], log[i]) {
				t.Errorf("%s: frame %d differs from the log's:\n got  %v\n want %v", cn.name, i, got[i], log[i])
			}
		}
	}
	// A DM resuming after the first team is sent the rest as the log holds it.
	var firstTeam int64
	for _, e := range log {
		if e.GetTeamAdded() != nil {
			firstTeam = e.GetSequence()
			break
		}
	}
	resumed := tb.dial("dm-resumed", tb.dmTok, firstTeam, "").untilNarration("qatm-end")
	var rest []*vttv1.Envelope
	for _, e := range log {
		if e.GetSequence() > firstTeam {
			rest = append(rest, e)
		}
	}
	if len(resumed) != len(rest) {
		t.Fatalf("a DM resuming after %d was sent %d events, want %d", firstTeam, len(resumed), len(rest))
	}
	for i := range rest {
		if !proto.Equal(resumed[i], rest[i]) {
			t.Errorf("resumed frame %d differs from the log's:\n got  %v\n want %v", i, resumed[i], rest[i])
		}
	}
}

func qatmNoTeamFrames(t *testing.T, who string, envs []*vttv1.Envelope) {
	t.Helper()
	if len(envs) == 0 {
		t.Errorf("%s was sent nothing: the absence of team frames proves nothing", who)
	}
	for _, e := range envs {
		if e.GetTeamAdded() != nil {
			// VTT-1286
			t.Errorf("%s was sent a TeamAdded: %v", who, e)
		}
		if e.GetStanceChanged() != nil {
			// VTT-1287
			t.Errorf("%s was sent a StanceChanged: %v", who, e)
		}
	}
}

// VTT-1286
func TestQATMACharacterLogIsSentNoTeamAddedAndNoStanceChangedWhileConnected(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	tb.dm.accepted(qatmNarrate("qatm-before"))
	player.untilNarration("qatm-before")
	spectator.untilNarration("qatm-before")
	tb.threeTeams()
	tb.dm.accepted(qatmSetStance("t-otters", "t-ravens", qatmEnemy))
	tb.dm.accepted(qatmNarrate("qatm-after"))
	qatmNoTeamFrames(t, "a connected player", player.untilNarration("qatm-after"))
	qatmNoTeamFrames(t, "a connected spectator", spectator.untilNarration("qatm-after"))
	// The DM, beside them, was sent all of it.
	sent := 0
	for _, e := range tb.dm.untilNarration("qatm-after") {
		if e.GetTeamAdded() != nil || e.GetStanceChanged() != nil {
			sent++
		}
	}
	if sent != 4 {
		t.Fatalf("the DM was sent %d team and stance frames, want 4", sent)
	}
	entries, err := tb.c.CharacterLog(qatmHero)
	if err != nil {
		t.Fatal(err)
	}
	var held []*vttv1.Envelope
	for _, e := range entries {
		held = append(held, e.Env)
	}
	qatmNoTeamFrames(t, "the character log itself", held)
}

// VTT-1287
func TestQATMACharacterLogIsSentNoTeamAddedAndNoStanceChangedAtAnOpening(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.threeTeams()
	tb.dm.accepted(qatmSetStance("t-otters", "t-ravens", qatmEnemy))
	tb.dm.accepted(qatmNarrate("qatm-after"))
	// Neither was connected while the teams were added.
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	qatmNoTeamFrames(t, "a player at an opening", player.untilNarration("qatm-after"))
	qatmNoTeamFrames(t, "a spectator at an opening", spectator.untilNarration("qatm-after"))
	// A spectator who perches after opening on nobody.
	perching := tb.dial("spectator-perching", tb.spectatorTok, 0, "")
	perching.accepted(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetViewpoint{SetViewpoint: &vttv1.SetViewpoint{ActorId: qatmHero}}})
	qatmNoTeamFrames(t, "a spectator at a perch", perching.untilNarration("qatm-after"))
}

// VTT-1286
func TestQATMACharacterLogIsSentNoTeamAddedAndNoStanceChangedAtAResume(t *testing.T) {
	tb := qatmOpen(t, nil, nil)
	tb.dm.accepted(qatmAddTeam("t-wolves", "The Wolves"))
	tb.dm.accepted(qatmNarrate("qatm-seen"))
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	seen := player.untilNarration("qatm-seen")
	cursor := seen[len(seen)-1].GetSequence()
	seenS := spectator.untilNarration("qatm-seen")
	cursorS := seenS[len(seenS)-1].GetSequence()
	player.close()
	spectator.close()
	// While both are away.
	tb.dm.accepted(qatmAddTeam("t-ravens", "The Ravens", qatmToward("t-wolves", qatmEnemy)))
	tb.agent.accepted(qatmSetStance("t-ravens", "t-wolves", qatmAllied))
	tb.dm.accepted(qatmNarrate("qatm-missed"))

	player = tb.dial("player-resumed", tb.playerTok, cursor, qatmHero)
	spectator = tb.dial("spectator-resumed", tb.spectatorTok, cursorS, qatmHero)
	got := player.untilNarration("qatm-missed")
	qatmNoTeamFrames(t, "a player at a resume", got)
	for _, e := range got {
		if e.GetSequence() <= cursor {
			t.Errorf("a resume after %d was sent sequence %d again: the connection did not resume", cursor, e.GetSequence())
		}
	}
	qatmNoTeamFrames(t, "a spectator at a resume", spectator.untilNarration("qatm-missed"))
	// And after the resume, while connected.
	tb.dm.accepted(qatmAddTeam("t-otters", "The Otters", qatmToward("t-ravens", qatmNeutral), qatmToward("t-wolves", qatmAllied)))
	tb.dm.accepted(qatmSetStance("t-otters", "t-wolves", qatmEnemy))
	tb.dm.accepted(qatmNarrate("qatm-live"))
	qatmNoTeamFrames(t, "a resumed player", player.untilNarration("qatm-live"))
	qatmNoTeamFrames(t, "a resumed spectator", spectator.untilNarration("qatm-live"))
}

// ---- load_adventure ----

const qatmAdvTeams = `[
    {"id": "t-wolves", "name": "The Wolves"},
    {"id": "t-otters", "name": "Otter Company"},
    {"id": "t-ravens", "name": "A Murder of Ravens"}
  ]`

const qatmAdvStances = `[
    {"between": ["t-wolves", "t-ravens"], "stance": "enemy"},
    {"between": ["t-otters", "t-wolves"], "stance": "allied"},
    {"between": ["t-ravens", "t-otters"], "stance": "neutral"}
  ]`

func qatmCopyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			qatmCopyDir(t, s, d)
			continue
		}
		raw, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// qatmAdventure loads a copy of the adventure package's valid fixture whose
// manifest states the given teams and stances, and the ruleset it is for.
func qatmAdventure(t *testing.T, teams, stances string) (map[string]*adventure.Adventure, *rules.Ruleset) {
	t.Helper()
	fixtures := filepath.Join("..", "adventure", "testdata")
	rs, err := rules.Load(filepath.Join(fixtures, "ruleset"))
	if err != nil {
		t.Fatalf("the fixture ruleset: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "adv")
	qatmCopyDir(t, filepath.Join(fixtures, "valid"), dir)
	manifest := `{
  "id": "brace-yard",
  "name": "Brace Yard",
  "format_version": "1",
  "ruleset": "proving-grounds-mini",
  "opening_narration": "The yard is quiet before the bell rings.",
  "teams": ` + teams
	if stances != "" {
		manifest += ",\n  \"stances\": " + stances
	}
	manifest += "\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "adventure.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// Name the manifest's first team in every actor file: a load is refused for
	// an actor on a team its adventure does not list.
	first := regexp.MustCompile(`"id":\s*"([^"]*)"`).FindStringSubmatch(teams)
	files, err := filepath.Glob(filepath.Join(dir, "actors", "*.json"))
	if err != nil || len(files) == 0 || first == nil {
		t.Fatalf("the fixture's actor files %v, first team %v: %v", files, first, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out := regexp.MustCompile(`"team":\s*"[^"]*"`).ReplaceAll(raw, []byte(fmt.Sprintf(`"team": %q`, first[1])))
		if bytes.Equal(out, raw) && !bytes.Contains(raw, []byte(first[1])) {
			t.Fatalf("%s names no team to replace", f)
		}
		if err := os.WriteFile(f, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	adv, err := adventure.Load(dir, rs)
	if err != nil {
		t.Fatalf("the fixture adventure: %v", err)
	}
	return map[string]*adventure.Adventure{adv.ID: adv}, rs
}

// qatmEveryPairHasAStance is item 3's observation.
func qatmEveryPairHasAStance(t *testing.T, st *engine.State) {
	t.Helper()
	for a := range st.Teams {
		for b := range st.Teams {
			if a != b && st.Stance(a, b) == qatmUnspec {
				t.Errorf("the fold holds %q and %q and no stance for them", a, b)
			}
		}
	}
}

// VTT-1282
func TestQATMLoadAdventureAppendsItsTeamsBeforeItsActorsEachWithAStanceTowardEveryTeamHeld(t *testing.T) {
	advs, rs := qatmAdventure(t, qatmAdvTeams, qatmAdvStances)
	tb := qatmOpen(t, advs, rs)
	before := len(tb.world())
	tb.dm.accepted(qatmLoadAdventure("brace-yard"))
	batch := tb.world()[before:]
	held := map[string]bool{}
	actors, teams := 0, 0
	want := map[string]vttv1.Stance{
		"t-ravens|t-wolves": qatmEnemy, "t-otters|t-wolves": qatmAllied, "t-otters|t-ravens": qatmNeutral,
	}
	for _, e := range batch {
		if e.GetActorAdded() != nil {
			actors++
		}
		ta := e.GetTeamAdded()
		if ta == nil {
			continue
		}
		teams++
		if actors > 0 {
			t.Errorf("TeamAdded %q follows an ActorAdded in the load", ta.GetTeamId())
		}
		named := map[string]vttv1.Stance{}
		for _, s := range ta.GetStances() {
			named[s.GetTeamId()] = s.GetStance()
			a, b := ta.GetTeamId(), s.GetTeamId()
			if a > b {
				a, b = b, a
			}
			if want[a+"|"+b] != s.GetStance() {
				t.Errorf("TeamAdded %q names %v toward %q, the adventure states %v", ta.GetTeamId(), s.GetStance(), s.GetTeamId(), want[a+"|"+b])
			}
		}
		if len(named) != len(held) {
			t.Errorf("TeamAdded %q names %d stances, %d teams were held when it was added", ta.GetTeamId(), len(named), len(held))
		}
		for h := range held {
			if _, ok := named[h]; !ok {
				t.Errorf("TeamAdded %q names no stance toward the held %q", ta.GetTeamId(), h)
			}
		}
		held[ta.GetTeamId()] = true
	}
	if teams != 3 {
		t.Errorf("the load appended %d TeamAdded, want 3", teams)
	}
	if actors != 3 {
		t.Fatalf("the load appended %d ActorAdded, want the fixture's 3", actors)
	}
	st := tb.c.State()
	wantNames := map[string]string{"t-wolves": "The Wolves", "t-otters": "Otter Company", "t-ravens": "A Murder of Ravens"}
	if got := qatmNames(st); !reflect.DeepEqual(got, wantNames) {
		t.Errorf("after the load the fold holds teams %v, want %v", got, wantNames)
	}
	if got := qatmStances(st); !reflect.DeepEqual(got, want) {
		t.Errorf("after the load the fold holds stances %v, want %v", got, want)
	}
}

// VTT-1283
func TestQATMLoadAdventureAddsNoTeamTheCampaignHoldsAndKeepsTheCampaignsStance(t *testing.T) {
	advs, rs := qatmAdventure(t, qatmAdvTeams, qatmAdvStances)
	tb := qatmOpen(t, advs, rs)
	// The adventure states wolves-ravens enemy; the campaign has them allied.
	tb.dm.accepted(qatmAddTeam("t-ravens", "A Murder of Ravens"))
	tb.dm.accepted(qatmAddTeam("t-wolves", "The Wolves", qatmToward("t-ravens", qatmAllied)))
	before := len(tb.world())
	tb.agent.accepted(qatmLoadAdventure("brace-yard"))
	var added []*vttv1.TeamAdded
	for _, e := range tb.world()[before:] {
		if e.GetStanceChanged() != nil {
			t.Errorf("the load appended a StanceChanged: %v", e)
		}
		if ta := e.GetTeamAdded(); ta != nil {
			added = append(added, ta)
		}
	}
	if len(added) != 1 || added[0].GetTeamId() != "t-otters" || added[0].GetName() != "Otter Company" {
		t.Fatalf("the load added %v, want t-otters alone", added)
	}
	st := tb.c.State()
	want := map[string]vttv1.Stance{
		"t-ravens|t-wolves": qatmAllied, "t-otters|t-wolves": qatmAllied, "t-otters|t-ravens": qatmNeutral,
	}
	if got := qatmStances(st); !reflect.DeepEqual(got, want) {
		t.Errorf("after the load the fold holds stances %v, want %v", got, want)
	}
	if len(st.Teams) != 3 {
		t.Errorf("after the load the fold holds %d teams, want 3", len(st.Teams))
	}
}

// VTT-1285
func TestQATMLoadAdventureIsRefusedForATeamHeldByThatIdUnderAnotherNameAndAppendsNothing(t *testing.T) {
	advs, rs := qatmAdventure(t, qatmAdvTeams, qatmAdvStances)
	tb := qatmOpen(t, advs, rs)
	tb.dm.accepted(qatmAddTeam("t-otters", "Otter Platoon"))
	tb.refused(tb.dm, "load_adventure with t-otters held under another name", qatmLoadAdventure("brace-yard"))
	if st := tb.c.State(); len(st.Actors) != 1 || len(st.Scenes) != 0 {
		t.Errorf("a refused load left %d actors and %d scenes, want the hero alone", len(st.Actors), len(st.Scenes))
	}
}

// VTT-1284
func TestQATMLoadAdventureIsRefusedNamingBothTeamsWhenAnAddedTeamHasNoStanceTowardAHeldOne(t *testing.T) {
	advs, rs := qatmAdventure(t, `[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-otters", "name": "Otter Company"}]`,
		`[{"between": ["t-wolves", "t-otters"], "stance": "allied"}]`)
	tb := qatmOpen(t, advs, rs)
	tb.dm.accepted(qatmAddTeam("t-strangers", "Strangers"))
	msg := tb.refused(tb.dm, "load_adventure with a held team the adventure does not list", qatmLoadAdventure("brace-yard"))
	if !strings.Contains(msg, "t-strangers") && !strings.Contains(msg, "Strangers") {
		t.Errorf("the refusal does not name the campaign's team: %q", msg)
	}
	if !strings.Contains(msg, "t-wolves") && !strings.Contains(msg, "The Wolves") &&
		!strings.Contains(msg, "t-otters") && !strings.Contains(msg, "Otter Company") {
		t.Errorf("the refusal names no team of the adventure: %q", msg)
	}
	if st := tb.c.State(); len(st.Actors) != 1 || len(st.Scenes) != 0 || len(st.Teams) != 1 {
		t.Errorf("a refused load left %d actors, %d scenes and %d teams", len(st.Actors), len(st.Scenes), len(st.Teams))
	}

	// The remedy: the DM's add_team of the adventure's team, by the
	// adventure's id and name, before the load. One of two is not enough.
	tb.dm.accepted(qatmAddTeam("t-wolves", "The Wolves", qatmToward("t-strangers", qatmEnemy)))
	msg = tb.refused(tb.dm, "load_adventure with one of two teams still to add", qatmLoadAdventure("brace-yard"))
	if !strings.Contains(msg, "t-strangers") && !strings.Contains(msg, "Strangers") {
		t.Errorf("the second refusal does not name the campaign's team: %q", msg)
	}
	if !strings.Contains(msg, "t-otters") && !strings.Contains(msg, "Otter Company") {
		t.Errorf("the second refusal does not name the adventure's team still to add: %q", msg)
	}
	tb.dm.accepted(qatmAddTeam("t-otters", "Otter Company", qatmToward("t-strangers", qatmNeutral), qatmToward("t-wolves", qatmEnemy)))
	before := len(tb.world())
	tb.dm.accepted(qatmLoadAdventure("brace-yard"))
	for _, e := range tb.world()[before:] {
		if e.GetTeamAdded() != nil || e.GetStanceChanged() != nil {
			t.Errorf("the load after the remedy appended %v", e)
		}
	}
	st := tb.c.State()
	want := map[string]vttv1.Stance{
		"t-strangers|t-wolves": qatmEnemy, "t-otters|t-strangers": qatmNeutral, "t-otters|t-wolves": qatmEnemy,
	}
	if got := qatmStances(st); !reflect.DeepEqual(got, want) {
		t.Errorf("after the remedy and the load the fold holds stances %v, want %v", got, want)
	}
	if len(st.Actors) != 4 {
		t.Errorf("the load after the remedy left %d actors, want the hero and the fixture's 3", len(st.Actors))
	}
}

// VTT-1284
func TestQATMNoSequenceOfAcceptedCommandsLeavesTwoTeamsWithoutAStance(t *testing.T) {
	advs, rs := qatmAdventure(t, qatmAdvTeams, qatmAdvStances)
	tb := qatmOpen(t, advs, rs)
	check := func() {
		t.Helper()
		qatmEveryPairHasAStance(t, tb.c.State())
	}
	// Every command is sent whatever it is answered; the fold is checked after each.
	tb.dm.do(qatmAddTeam("t-strangers", "Strangers"))
	check()
	tb.dm.do(qatmAddTeam("t-otters", "Otter Company"))
	check()
	tb.dm.do(qatmLoadAdventure("brace-yard"))
	check()
	tb.agent.do(qatmAddTeam("t-otters", "Otter Company", qatmToward("t-strangers", qatmNeutral)))
	check()
	tb.dm.do(qatmLoadAdventure("brace-yard"))
	check()
	tb.dm.do(qatmAddTeam("t-wolves", "The Wolves", qatmToward("t-strangers", qatmEnemy)))
	check()
	tb.dm.do(qatmAddTeam("t-wolves", "The Wolves", qatmToward("t-strangers", qatmEnemy), qatmToward("t-otters", qatmEnemy)))
	check()
	tb.dm.do(qatmSetStance("t-wolves", "t-otters", qatmUnspec))
	check()
	tb.dm.do(qatmAddTeam("t-ravens", "A Murder of Ravens",
		qatmToward("t-strangers", qatmEnemy), qatmToward("t-otters", qatmEnemy), qatmToward("t-wolves", qatmAllied)))
	check()
	res := tb.dm.do(qatmLoadAdventure("brace-yard"))
	check()
	if !res.GetOk() {
		t.Fatalf("the load into a campaign holding every team of the adventure was refused: %s", res.GetError())
	}
	st := tb.c.State()
	if len(st.Teams) != 4 {
		t.Fatalf("the fold holds %d teams, want 4", len(st.Teams))
	}
	// The campaign's stances stand, the adventure's notwithstanding.
	if got := st.Stance("t-wolves", "t-otters"); got != qatmEnemy {
		t.Errorf("Stance(wolves, otters) = %v, want the campaign's enemy", got)
	}
	if got := st.Stance("t-ravens", "t-wolves"); got != qatmAllied {
		t.Errorf("Stance(ravens, wolves) = %v, want the campaign's allied", got)
	}
}

// VTT-1286
func TestQATMACharacterLogIsSentNoTeamAddedWhenAnAdventureLoads(t *testing.T) {
	advs, rs := qatmAdventure(t, qatmAdvTeams, qatmAdvStances)
	tb := qatmOpen(t, advs, rs)
	player := tb.dial("player", tb.playerTok, 0, "")
	spectator := tb.dial("spectator", tb.spectatorTok, 0, qatmHero)
	tb.dm.accepted(qatmLoadAdventure("brace-yard"))
	tb.dm.accepted(qatmNarrate("qatm-loaded"))
	live := player.untilNarration("qatm-loaded")
	qatmNoTeamFrames(t, "a player connected through a load", live)
	loaded := false
	for _, e := range live {
		if e.GetAdventureLoaded() != nil || e.GetActorAdded().GetActor().GetActorId() == "vim-fighter" {
			loaded = true
		}
	}
	if !loaded {
		t.Errorf("the player was sent nothing of the load: the absence of its teams proves nothing")
	}
	qatmNoTeamFrames(t, "a spectator connected through a load", spectator.untilNarration("qatm-loaded"))
	qatmNoTeamFrames(t, "a player opening after a load", tb.dial("player-late", tb.playerTok, 0, "").untilNarration("qatm-loaded"))
}
