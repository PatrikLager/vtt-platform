package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qareWait    = 15 * time.Second
	qareScene   = "hall"
	qareCharge  = 5
	qareCost    = 2
	qareNear    = 77 // npc-near's grain, no party member's figure
	qarePet     = 43
	qareCeiling = 45
	// What a step reads of charge: the use's cost is taken before its steps.
	qareLeft    = qareCharge - qareCost
	qareTextMax = 8192
)

func qareTargetAbility(id, usage, steps string) string {
	return fmt.Sprintf(`{"id": %q, "name": "Use %s", "usage": %s,
  "targeting": {"range": 15, "max_targets": 1},
  "procedure": [{"each": "target", "steps": [%s]}]}`, id, id, usage, steps)
}

func qareFiles(version string) map[string]string {
	const will = `"at_will"`
	up := `{"effect": "resource_change", "resource": "grain", "by": "1",
	  "on": "target"}`
	return map[string]string{
		"guide.md": "# Relay\n",
		"ruleset.json": `{"id": "qa-relay", "name": "QA Relay",
  "format_version": "6", "version": "` + version + `",
  "properties": [
    {"key": "knack", "type": "number", "name": "Knack", "description": "k"},
    {"key": "charge", "type": "resource", "name": "Charge",
     "description": "c", "default_max_expr": "9", "thresholds": []},
    {"key": "grain", "type": "resource", "name": "Grain",
     "description": "g", "default_max_expr": "999", "thresholds": []}],
  "places": [{"key": "november", "name": "November", "description": "n",
    "abilities": true, "states": ["ready", "spent"]}]}`,
		"conditions/marked.json": `{"id": "marked", "name": "Marked"}`,
		"abilities/relay.json": qareTargetAbility("relay", fmt.Sprintf(
			`{"limited": {"resource": "charge", "cost": %d}}`, qareCost), `
  {"roll": "1d20 + @caster.knack", "as": "kilo"},
  {"input": "one", "ask": "caster", "question": "Which way?", "as": "way",
   "options": [{"label": "alfa", "name": "Alfa way"},
     {"label": "bravo", "name": "Bravo way", "if":
       {"value": "#target.grain", "is": "at_least", "against": "900"}},
     {"label": "delta", "name": "Delta way"}]},
  {"roll": "2d6", "as": "lima"},
  {"input": "number", "ask": "caster", "question": "How many?",
   "at_least": "0", "at_most": "#caster.charge", "none": 0, "as": "many"},
  {"roll": "1d8", "as": "mike"},
  {"branch": "way", "arms": {"bravo": [], "delta": [], "alfa": [
    {"effect": "apply_condition", "condition": "marked", "on": "target"}]}},
  {"effect": "resource_change", "resource": "grain", "by": "$many",
   "on": "target"}`),
		"abilities/decree.json": qareTargetAbility("decree", will, `
  {"input": "ruling", "ask": "dm", "question": "Is it open?", "as": "rule",
   "options": [{"label": "open", "name": "Open"},
     {"label": "shut", "name": "Shut"}]},
  {"branch": "rule", "arms": {"shut": [], "open": [`+up+`]}}`),
		"abilities/shout.json": qareTargetAbility("shout", will, `
  {"input": "text", "ask": "target", "question": "Shout?", "as": "cry"}, `+up),
		"abilities/haggle.json": qareTargetAbility("haggle", will, `
  {"input": "several", "ask": "target", "question": "Spend some.",
   "budget": "#caster.grain - 74", "options": [
     {"as": "papa", "name": "Papa", "cost": "1"},
     {"as": "quebec", "name": "Quebec", "cost": "2"},
     {"as": "romeo", "name": "Romeo", "cost": "2"}]},
  {"branch": "papa", "arms": {"left": [], "chosen": [`+up+`]}},
  {"branch": "quebec", "arms": {"left": [], "chosen": [`+up+`]}},
  {"branch": "romeo", "arms": {"left": [], "chosen": [`+up+`]}}`),
		"abilities/hush.json": qareTargetAbility("hush", will, `
  {"input": "number", "ask": "caster", "question": "How loud?",
   "at_least": "0", "at_most": "#caster.grain", "none": 0, "as": "loud"},
  {"effect": "resource_change", "resource": "grain", "by": "$loud",
   "on": "target"}`),
		"abilities/guarded.json": qareTargetAbility("guarded", will, `
  {"input": "one", "ask": "caster", "question": "Which gate?", "as": "gate",
   "options": [{"label": "sierra", "name": "Sierra gate", "if":
       {"value": "#caster.grain", "is": "at_least", "against": "1"}},
     {"label": "tango", "name": "Tango gate"}]},
  {"branch": "gate", "arms": {"tango": [], "sierra": [`+up+`]}}`),
		"abilities/reach.json": qareTargetAbility("reach", will, `
  {"input": "target", "ask": "caster", "question": "Who is next?",
   "range": 15, "among": "others", "as": "pal"},
  {"each": "chosen", "from": "pal", "steps": [`+up+`]}`),
		"abilities/chase.json": qareTargetAbility("chase", will, `
  {"input": "target", "ask": "caster", "question": "Who is next?",
   "range": 15, "among": "others", "as": "pal"},
  {"each": "chosen", "from": "pal", "steps": [`+up+`]},
  {"input": "number", "ask": "caster", "question": "And then?",
   "at_least": "0", "at_most": "3", "as": "more"},
  {"effect": "resource_change", "resource": "grain", "by": "$more",
   "on": "caster"}`),
		"abilities/nigh.json": qareTargetAbility("nigh", will, `
  {"input": "target", "ask": "caster", "question": "Who is close?",
   "range": 1, "among": "others", "as": "pal"},
  {"each": "chosen", "from": "pal", "steps": [`+up+`]}`),
		"abilities/tally.json": qareTargetAbility("tally", will, fmt.Sprintf(`
  {"input": "number", "ask": "caster", "question": "How often?",
   "at_least": "0", "at_most": "9", "as": "often"},
  {"each": "count", "times": "$often + #target.grain", "ceiling": %d,
   "steps": [{"effect": "resource_change", "resource": "grain", "by": "1",
     "on": "caster"}]}`, qareCeiling)),
		"abilities/drain.json": qareTargetAbility("drain", fmt.Sprintf(
			`{"limited": {"resource": "charge", "cost": %d}}`, qareCost), `
  {"effect": "resource_change", "resource": "grain", "by": "#caster.charge",
   "on": "target"}`),
		"abilities/plain.json": qareTargetAbility("plain", will, up),
		"abilities/spare.json": qareTargetAbility("spare", will, up),
	}
}

func qareLoad(t *testing.T, files map[string]string) *rules.Ruleset {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "rs")
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("load ruleset: %v", err)
	}
	return rs
}

func qareRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	return qareLoad(t, qareFiles("1"))
}

func qareRefs() map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	for name := range qareFiles("1") {
		id, found := strings.CutPrefix(name, "abilities/")
		id = strings.TrimSuffix(id, ".json")
		if found && id != "spare" {
			refs[id] = &vttv1.Reference{
				EntryId: id, Place: "november", State: "ready",
			}
		}
	}
	return refs
}

const (
	qareParty = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	qareOther = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
)

// A wall at x=6 parts pc-bay and npc-far from the others.
var qareCast = []struct {
	id    string
	kind  vttv1.ActorKind
	x, y  int32
	grain int32
	who   string
	team  string
}{
	{"pc-ash", qareParty, 2, 2, 10, "ada", "crew"},
	{"pc-dov", qareParty, 2, 3, 10, "ada", "crew"},
	{"pc-cor", qareParty, 3, 1, 10, "dex", "crew"},
	{"pc-bay", qareParty, 10, 2, 10, "bo", "crew"},
	{"npc-near", qareOther, 4, 2, qareNear, "", "rivals"},
	{"npc-pet", qareOther, 3, 3, qarePet, "", "rivals"},
	{"npc-far", qareOther, 12, 2, 31, "", "rivals"},
	{"npc-off", qareOther, -1, -1, 1, "", "rivals"},
}

type qareTable struct {
	t     *testing.T
	dir   string
	camp  *campaign.Campaign
	ids   *identity.DB
	srv   *httptest.Server
	tok   map[string]string
	pid   map[string]string
	conns []*qareConn
	said  int
	setup int
}

func qareOpen(t *testing.T, rs *rules.Ruleset) *qareTable {
	t.Helper()
	tb := &qareTable{
		t: t, dir: t.TempDir(), tok: map[string]string{}, pid: map[string]string{},
	}
	tb.serve(rs)
	t.Cleanup(tb.stop)
	for name, role := range map[string]identity.Role{
		"dm": identity.RoleDM, "agent": identity.RoleAgent,
		"ada": identity.RoleSpectator, "bo": identity.RoleSpectator,
		"dex": identity.RoleSpectator, "cleo": identity.RoleSpectator,
	} {
		tok, id, err := tb.ids.CreateInvite(name, role)
		if err != nil {
			t.Fatal(err)
		}
		tb.tok[name], tb.pid[name] = tok, id
	}
	tiles := map[string]*vttv1.TileRef{}
	for x := 0; x < 16; x++ {
		for y := 0; y < 5; y++ {
			kind := "floor"
			if x == 6 {
				kind = "wall"
			} else if x == 1 && (y == 1 || y == 2) {
				kind = "door"
			}
			tiles[fmt.Sprintf("%d,%d", x, y)] = &vttv1.TileRef{Kind: kind}
		}
	}
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{
			SceneId: qareScene, Name: "Hall", GridWidth: 16, GridHeight: 5,
			Tiles: tiles,
		}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_DoorOpened{
		DoorOpened: &vttv1.DoorOpened{
			SceneId: qareScene, At: &vttv1.GridPosition{X: 1, Y: 1},
		}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{
		TeamAdded: &vttv1.TeamAdded{TeamId: "crew", Name: "Crew"}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{
		TeamAdded: &vttv1.TeamAdded{TeamId: "rivals", Name: "Rivals",
			Stances: []*vttv1.TeamStance{{
				TeamId: "crew", Stance: vttv1.Stance_STANCE_ENEMY,
			}}}}})
	for _, f := range qareCast {
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: qareActor(f.id, f.kind,
				f.grain, f.team)}}})
		if f.x >= 0 {
			tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
				TokenPlaced: &vttv1.TokenPlaced{
					TokenId: "tok-" + f.id, SceneId: qareScene, ActorId: f.id,
					Position: &vttv1.GridPosition{X: f.x, Y: f.y},
				}}})
		}
		if f.who != "" {
			tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
				ActorControlGranted: &vttv1.ActorControlGranted{
					ActorId: f.id, ParticipantId: tb.pid[f.who], Kind: f.kind,
				}}})
		}
	}
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ConditionApplied{
		ConditionApplied: &vttv1.ConditionApplied{
			ActorId: "npc-pet", ConditionId: "marked", Source: "setup",
		}}})
	return tb
}

func qareActor(
	id string, kind vttv1.ActorKind, grain int32, team string,
) *vttv1.Actor {
	return &vttv1.Actor{
		ActorId: id, Name: id, Kind: kind, TeamId: team,
		Attributes: map[string]int32{"knack": 2},
		Resources: map[string]*vttv1.Resource{
			"charge": {Current: qareCharge, Max: 9},
			"grain":  {Current: grain, Max: 999},
		},
		References: qareRefs(),
	}
}

func (tb *qareTable) put(env *vttv1.Envelope) {
	tb.t.Helper()
	tb.setup++
	env.EventId = fmt.Sprintf("qare-%d", tb.setup)
	env.OccurredAt = timestamppb.Now()
	if _, err := tb.camp.Append(env); err != nil {
		tb.t.Fatalf("append %T: %v", env.GetPayload(), err)
	}
}

// serve opens the campaign on disk under rs, or under none for nil.
func (tb *qareTable) serve(rs *rules.Ruleset) {
	tb.t.Helper()
	camp, err := campaign.Open(tb.dir)
	if err != nil {
		tb.t.Fatalf("open campaign: %v", err)
	}
	ids, err := identity.Open(campaign.LogPath(tb.dir))
	if err != nil {
		tb.t.Fatalf("open identity: %v", err)
	}
	tb.camp, tb.ids = camp, ids
	s := gateway.New(camp, ids).
		WithMaps(map[string]*mapdef.Map{"annex": {
			FormatVersion: mapdef.MapFormatVersion, ID: "annex", Name: "Annex",
			GridW: 3, GridH: 3,
		}}).
		WithAdventures(map[string]*adventure.Adventure{"outing": {
			ID: "outing", Name: "Outing", RulesetID: "qa-relay",
			OpeningNarration: "Off they go.",
		}})
	if rs != nil {
		s = s.WithRuleset(rs)
	}
	tb.srv = httptest.NewServer(s.Handler())
}

func (tb *qareTable) stop() {
	if tb.srv == nil {
		return
	}
	for _, c := range tb.conns {
		_ = c.ws.CloseNow()
	}
	tb.conns = nil
	tb.srv.Close()
	tb.srv = nil
	_ = tb.ids.Close()
	if err := tb.camp.Close(); err != nil {
		tb.t.Errorf("close campaign: %v", err)
	}
}

func (tb *qareTable) restart(rs *rules.Ruleset) {
	tb.t.Helper()
	tb.stop()
	tb.serve(rs)
}

func (tb *qareTable) state() string {
	tb.t.Helper()
	raw, err := json.Marshal(tb.camp.State())
	if err != nil {
		tb.t.Fatal(err)
	}
	return string(raw)
}

func (tb *qareTable) waiting() *vttv1.UseAsked {
	return tb.camp.State().Waiting
}

func (tb *qareTable) grain(actor string) int32 {
	return tb.camp.Actors()[actor].GetResources()["grain"].GetCurrent()
}

func (tb *qareTable) head() int64 {
	tb.t.Helper()
	_, stop, head, err := tb.camp.Subscribe(0, 1<<12)
	if err != nil {
		tb.t.Fatal(err)
	}
	stop()
	return head
}

func (tb *qareTable) after(seq int64) []*vttv1.Envelope {
	tb.t.Helper()
	events, stop, head, err := tb.camp.Subscribe(seq, 1<<12)
	if err != nil {
		tb.t.Fatal(err)
	}
	defer stop()
	var out []*vttv1.Envelope
	for last := seq; last < head; {
		select {
		case env := <-events:
			out, last = append(out, env), env.GetSequence()
		case <-time.After(qareWait):
			tb.t.Fatalf("the log stalls at %d before %d", last, head)
		}
	}
	return out
}

func qareKind(env *vttv1.Envelope) string {
	m := env.ProtoReflect()
	f := m.WhichOneof(m.Descriptor().Oneofs().ByName("payload"))
	if f == nil {
		return "none"
	}
	return string(f.Name())
}

func qareKinds(envs []*vttv1.Envelope) string {
	var out []string
	for _, e := range envs {
		out = append(out, qareKind(e))
	}
	return strings.Join(out, " ")
}

type qareConn struct {
	t    *testing.T
	who  string
	ws   *websocket.Conn
	mu   sync.Mutex
	in   []*vttv1.ServerFrame
	dead bool
	sent int
}

func (tb *qareTable) dial(who string) *qareConn {
	tb.t.Helper()
	return tb.dialAt(who, "&after=0")
}

func (tb *qareTable) dialAt(who, query string) *qareConn {
	tb.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), qareWait)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(tb.srv.URL,
		"http")+"/ws?token="+url.QueryEscape(tb.tok[who])+query, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		tb.t.Fatalf("dial %s: %v", who, err)
	}
	ws.SetReadLimit(1 << 22)
	c := &qareConn{t: tb.t, who: who, ws: ws}
	tb.conns = append(tb.conns, c)
	go func() {
		for {
			_, raw, err := ws.Read(context.Background())
			frame := &vttv1.ServerFrame{}
			if err == nil {
				err = protojson.Unmarshal(raw, frame)
			}
			c.mu.Lock()
			if err != nil {
				c.dead = true
				c.mu.Unlock()
				return
			}
			c.in = append(c.in, frame)
			c.mu.Unlock()
		}
	}()
	return c
}

func (c *qareConn) await(
	what string, pick func(*vttv1.ServerFrame) bool,
) *vttv1.ServerFrame {
	c.t.Helper()
	deadline := time.Now().Add(qareWait)
	for i := 0; ; {
		c.mu.Lock()
		for ; i < len(c.in); i++ {
			if pick(c.in[i]) {
				f := c.in[i]
				c.mu.Unlock()
				return f
			}
		}
		dead := c.dead
		c.mu.Unlock()
		if dead || time.Now().After(deadline) {
			c.t.Fatalf("%s: no %s (connection ended: %v)", c.who, what, dead)
		}
		time.Sleep(time.Millisecond)
	}
}

func (c *qareConn) events() []*vttv1.Envelope {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []*vttv1.Envelope
	for _, f := range c.in {
		// A switch starts the new log from its first entry.
		if f.GetViewpointChanged() != nil {
			out = nil
		}
		if e := f.GetEvent(); e != nil {
			out = append(out, e)
		}
	}
	return out
}

// write sends cmd and answers its request id. It may run off the test's own
// goroutine, so it reports with Errorf.
func (c *qareConn) write(cmd *vttv1.ClientCommand) string {
	c.mu.Lock()
	c.sent++
	id := fmt.Sprintf("%s-%d", c.who, c.sent)
	c.mu.Unlock()
	cmd = proto.Clone(cmd).(*vttv1.ClientCommand)
	cmd.RequestId = id
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		c.t.Errorf("%s: encode: %v", c.who, err)
		return id
	}
	ctx, cancel := context.WithTimeout(context.Background(), qareWait)
	defer cancel()
	if err := c.ws.Write(ctx, websocket.MessageText, raw); err != nil {
		c.t.Errorf("%s: write: %v", c.who, err)
	}
	return id
}

func (c *qareConn) result(id string) *vttv1.CommandResult {
	c.t.Helper()
	return c.await("result "+id, func(f *vttv1.ServerFrame) bool {
		return f.GetResult().GetRequestId() == id
	}).GetResult()
}

func (c *qareConn) send(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	c.t.Helper()
	return c.result(c.write(cmd))
}

func (c *qareConn) ok(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	c.t.Helper()
	res := c.send(cmd)
	if !res.GetOk() {
		c.t.Fatalf("%s: %v refused: %s", c.who, cmd, res.GetError())
	}
	return res
}

// settle waits until each connection was sent a narration made last.
func (tb *qareTable) settle(dm *qareConn, conns ...*qareConn) {
	tb.t.Helper()
	tb.said++
	text := fmt.Sprintf("mark %d.", tb.said)
	dm.ok(qareSay(text))
	for _, c := range conns {
		c.await(text, func(f *vttv1.ServerFrame) bool {
			return f.GetEvent().GetNarrationAdded().GetText() == text
		})
	}
}

// refusal asserts cmd is refused in words and changes nothing.
func (tb *qareTable) refusal(
	c *qareConn, what string, cmd *vttv1.ClientCommand,
) string {
	tb.t.Helper()
	state, head := tb.state(), tb.head()
	res := c.send(cmd)
	if res.GetOk() {
		tb.t.Fatalf("%s: %s was accepted", c.who, what)
	}
	if strings.TrimSpace(res.GetError()) == "" {
		tb.t.Errorf("%s: %s was refused without a word", c.who, what)
	}
	if got := tb.head(); got != head {
		tb.t.Errorf("%s: refused %s appended %s", c.who, what,
			qareKinds(tb.after(head)))
	}
	if tb.state() != state {
		tb.t.Errorf("%s: refused %s changed the state", c.who, what)
	}
	return res.GetError()
}

func qareSay(text string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddNarration{
		AddNarration: &vttv1.AddNarration{Text: text}}}
}

func qareUse(caster, ability, target string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{
		UseAbility: &vttv1.UseAbility{
			ActorId: caster, AbilityId: ability, TargetIds: []string{target},
		}}}
}

func qareReply(use string, given *vttv1.Given) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ReplyToQuestion{
		ReplyToQuestion: &vttv1.ReplyToQuestion{UseId: use, Given: given}}}
}

func qareBreak(use string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_BreakOffUse{
		BreakOffUse: &vttv1.BreakOffUse{UseId: use}}}
}

func qareGrant(actor, pid string, kind vttv1.ActorKind) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{
		GrantActorControl: &vttv1.GrantActorControl{
			ActorId: actor, ParticipantId: pid, Kind: kind,
		}}}
}

func qareRevoke(actor, pid string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RevokeActorControl{
		RevokeActorControl: &vttv1.RevokeActorControl{
			ActorId: actor, ParticipantId: pid,
		}}}
}

func qarePerch(actor string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetViewpoint{
		SetViewpoint: &vttv1.SetViewpoint{ActorId: actor}}}
}

func qareOption(q *vttv1.Question, label string) *vttv1.Given {
	return &vttv1.Given{Ordinal: q.GetOrdinal(), Option: proto.String(label)}
}

func qareNumber(q *vttv1.Question, n int32) *vttv1.Given {
	return &vttv1.Given{Ordinal: q.GetOrdinal(), Number: proto.Int32(n)}
}

func qareTarget(q *vttv1.Question, id string) *vttv1.Given {
	return &vttv1.Given{Ordinal: q.GetOrdinal(), TargetId: proto.String(id)}
}

func qareText(q *vttv1.Question, s string) *vttv1.Given {
	return &vttv1.Given{Ordinal: q.GetOrdinal(), Text: proto.String(s)}
}

func qareSeveral(q *vttv1.Question, labels ...string) *vttv1.Given {
	return &vttv1.Given{Ordinal: q.GetOrdinal(), Options: labels}
}

// ask uses an ability and answers the question it stops at.
func (tb *qareTable) ask(
	c *qareConn, caster, ability, target string,
) (string, *vttv1.Question) {
	tb.t.Helper()
	c.ok(qareUse(caster, ability, target))
	w := tb.waiting()
	if w == nil || w.GetUseId() == "" || w.GetQuestion() == nil {
		tb.t.Fatalf("%s by %s opened no question: %v", ability, caster, w)
	}
	return w.GetUseId(), w.GetQuestion()
}

func qareDice(used *vttv1.AbilityUsed) string {
	var b strings.Builder
	for _, r := range used.GetRolls() {
		fmt.Fprintf(&b, "%s=%v/%v;", r.GetExpression(), r.GetResults(), r.GetSides())
	}
	return b.String()
}

// VTT-1441 VTT-1442 VTT-1443 VTT-1445 VTT-1461
func TestQAREAUseWithTwoQuestionsWritesItsEffectsOnceAtItsEnd(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada := tb.dial("dm"), tb.dial("ada")
	start := tb.head()
	before := tb.grain("npc-near")
	use, q := tb.ask(ada, "pc-ash", "relay", "npc-near")
	if got := qareKinds(tb.after(start)); got != "ruleset_named use_asked" {
		t.Fatalf("the use appended %q", got)
	}
	var labels []string
	for _, o := range q.GetOptions() {
		labels = append(labels, o.GetLabel())
	}
	if got := strings.Join(labels, " "); got != "alfa delta" {
		t.Errorf("offered %q, want the two whose condition holds", got)
	}
	first := qareDice(tb.waiting().GetSoFar())
	if len(tb.waiting().GetSoFar().GetRolls()) != 1 {
		t.Fatalf("dice before the first question: %s", first)
	}
	tb.refusal(ada, "an option not offered", qareReply(use, qareOption(q, "bravo")))

	mid := tb.head()
	ada.ok(qareReply(use, qareOption(q, "alfa")))
	if got := qareKinds(tb.after(mid)); got != "use_replied use_asked" {
		t.Fatalf("the first reply appended %q", got)
	}
	w := tb.waiting()
	second := qareDice(w.GetSoFar())
	if w.GetUseId() != use || !strings.HasPrefix(second, first) ||
		len(w.GetSoFar().GetRolls()) != 2 {
		t.Fatalf("dice %q then %q, use %q then %q", first, second, use, w.GetUseId())
	}
	if w.GetQuestion().GetAtMost().GetValue() != qareLeft ||
		tb.grain("npc-near") != before {
		t.Errorf("something was written before the last reply")
	}
	tb.refusal(ada, "a reply to the first question after the second opened",
		qareReply(use, qareOption(q, "alfa")))
	tb.refusal(ada, "a number over the range",
		qareReply(use, qareNumber(w.GetQuestion(), qareLeft+1)))
	tb.refusal(ada, "a number under the range",
		qareReply(use, qareNumber(w.GetQuestion(), -1)))

	last := tb.head()
	dm.ok(qareReply(use, qareNumber(w.GetQuestion(), qareLeft)))
	got := tb.after(last)
	want := "use_replied ability_used resource_changed condition_applied " +
		"resource_changed"
	if qareKinds(got) != want {
		t.Fatalf("the last reply appended %q, want %q", qareKinds(got), want)
	}
	used := got[1].GetAbilityUsed()
	if d := qareDice(used); !strings.HasPrefix(d, second) ||
		len(used.GetRolls()) != 3 || used.GetUseId() != use {
		t.Errorf("dice %q then %q", second, d)
	}
	actors := tb.camp.Actors()
	charge := actors["pc-ash"].GetResources()["charge"].GetCurrent()
	if charge != qareCharge-qareCost || tb.grain("npc-near") != before+qareLeft {
		t.Errorf("charge %d, grain %d", charge, tb.grain("npc-near"))
	}
	if tb.waiting() != nil {
		t.Error("a question is open after the last reply")
	}
	tb.refusal(dm, "a reply after the end", qareReply(use, qareOption(q, "alfa")))
	tb.settle(dm, ada)
	qareFold(t, ada)
	dm.ok(qareUse("npc-near", "plain", "npc-pet"))
}

// VTT-1339: a question reads a sheet as a step of a use that asks nothing does.
func TestQAREABoundReadsWhatAStepReadsOfALimitedUse(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm := tb.dial("dm")
	before := tb.grain("npc-pet")
	dm.ok(qareUse("npc-near", "drain", "npc-pet"))
	if got := tb.grain("npc-pet") - before; got != qareLeft {
		t.Errorf("a step read %d of charge, and a question reads %d", got, qareLeft)
	}
}

// qareFold folds a connection's entries with the one fold.
func qareFold(t *testing.T, c *qareConn) *engine.State {
	t.Helper()
	st := engine.NewState()
	for _, e := range c.events() {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("%s: the log does not fold at %s: %v", c.who, qareKind(e), err)
		}
	}
	return st
}

// VTT-1444
func TestQAREAMalformedReplyIsRefusedAndTheQuestionStays(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada := tb.dial("dm"), tb.dial("ada")
	use, q := tb.ask(ada, "pc-ash", "relay", "npc-near")
	zero := qareOption(q, "alfa")
	zero.Ordinal = 0
	next := qareOption(q, "alfa")
	next.Ordinal++
	neg := qareOption(q, "alfa")
	neg.Ordinal = -1
	for _, c := range []*qareConn{dm, ada} {
		for _, bad := range []struct {
			what string
			cmd  *vttv1.ClientCommand
		}{
			{"no given", qareReply(use, nil)},
			{"an empty given", qareReply(use, &vttv1.Given{})},
			{"an ordinal and nothing else",
				qareReply(use, &vttv1.Given{Ordinal: q.GetOrdinal()})},
			{"ordinal 0", qareReply(use, zero)},
			{"the next ordinal", qareReply(use, next)},
			{"a negative ordinal", qareReply(use, neg)},
			{"another use id", qareReply("nonesuch", qareOption(q, "alfa"))},
			{"no use id", qareReply("", qareOption(q, "alfa"))},
			{"an unknown option", qareReply(use, qareOption(q, "zulu"))},
			{"an empty option", qareReply(use, qareOption(q, ""))},
			{"a number", qareReply(use, qareNumber(q, 1))},
			{"a target", qareReply(use, qareTarget(q, "npc-near"))},
			{"a text", qareReply(use, qareText(q, "alfa"))},
			{"several", qareReply(use, qareSeveral(q, "alfa"))},
		} {
			t.Logf("%s %s: %s", c.who, bad.what, tb.refusal(c, bad.what, bad.cmd))
		}
	}
	forged := qareOption(q, "alfa")
	forged.Name, forged.ChosenNames = "forged", []string{"forged"}
	from := tb.head()
	ada.ok(qareReply(use, forged))
	if raw := tb.after(from)[0].String(); strings.Contains(raw, "forged") {
		t.Errorf("the client's name was written: %s", raw)
	}
}

// VTT-1444 VTT-1448
func TestQARESeveralChoicesAreHeldToTheBudget(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada := tb.dial("dm"), tb.dial("ada")
	use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	if q.GetAskedActorId() != "pc-ash" || q.GetBudget().GetValue() != 3 {
		t.Fatalf("question %v", q)
	}
	for what, labels := range map[string][]string{
		"over the budget": {"quebec", "romeo"},
		"one twice":       {"papa", "papa"},
		"one not offered": {"papa", "zulu"},
		"an empty label":  {""},
	} {
		tb.refusal(ada, what, qareReply(use, qareSeveral(q, labels...)))
	}
	before := tb.grain("pc-ash")
	ada.ok(qareReply(use, qareSeveral(q, "romeo", "papa")))
	if got := tb.grain("pc-ash"); got != before+2 {
		t.Errorf("grain %d, want %d", got, before+2)
	}
	use, q = tb.ask(dm, "npc-near", "haggle", "pc-ash")
	ada.ok(qareReply(use, qareSeveral(q)))
	if got := tb.grain("pc-ash"); got != before+2 || tb.waiting() != nil {
		t.Errorf("none chosen: grain %d, waiting %v", got, tb.waiting())
	}
}

// VTT-1444
func TestQARETypedTextIsHeldToItsBound(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada, dex := tb.dial("dm"), tb.dial("ada"), tb.dial("dex")
	for _, c := range []struct{ what, text string }{
		{"ascii", strings.Repeat("a", qareTextMax)},
		{"two-byte", strings.Repeat("å", qareTextMax/2)},
		{"one letter", "x"},
	} {
		use, q := tb.ask(dm, "npc-near", "shout", "pc-ash")
		tb.refusal(ada, "text one byte over",
			qareReply(use, qareText(q, strings.Repeat("a", qareTextMax+1))))
		tb.refusal(ada, "two-byte text over",
			qareReply(use, qareText(q, strings.Repeat("å", qareTextMax/2+1))))
		tb.refusal(ada, "empty text", qareReply(use, qareText(q, "")))
		from := tb.head()
		ada.ok(qareReply(use, qareText(q, c.text)))
		got := tb.after(from)
		if got[0].GetUseReplied().GetGiven().GetText() != c.text {
			t.Errorf("%s: another text was written", c.what)
		}
		if got[0].GetParticipantId() != tb.pid["ada"] {
			t.Errorf("replied by %q", got[0].GetParticipantId())
		}
		tb.settle(dm, dex)
		seen := 0
		for _, e := range dex.events() {
			if e.GetUseReplied().GetGiven().GetText() == c.text {
				seen++
				if e.GetParticipantId() != "" || e.GetActorRole() != "" {
					t.Errorf("dex was told who replied: %v", e.GetParticipantId())
				}
			}
		}
		if seen != 1 {
			t.Errorf("%s: dex was sent the text %d times", c.what, seen)
		}
	}
	use, q := tb.ask(dm, "npc-near", "shout", "pc-ash")
	res := ada.send(qareReply(use, qareText(q, " \n\t ")))
	t.Logf("blank text: ok=%v %q", res.GetOk(), res.GetError())
	if res.GetOk() {
		t.Error("text of white space alone was taken")
	}
}

// VTT-1444
func TestQAREAStepAfterTheReplyMayRefuseIt(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada := tb.dial("dm"), tb.dial("ada")
	use, q := tb.ask(ada, "pc-ash", "tally", "npc-pet")
	over := qareReply(use, qareNumber(q, qareCeiling-qarePet+1))
	words := tb.refusal(ada, "a count over the ceiling", over)
	t.Logf("ada is told: %s", words)
	for _, n := range []string{"43", "46"} {
		if strings.Contains(words, n) {
			t.Errorf("the refusal tells ada %s, read from npc-pet's sheet: %q",
				n, words)
		}
	}
	t.Logf("dm is told: %s", tb.refusal(dm, "a count over the ceiling", over))
	before := tb.grain("pc-ash")
	ada.ok(qareReply(use, qareNumber(q, qareCeiling-qarePet)))
	if got := tb.grain("pc-ash"); got != before+qareCeiling {
		t.Errorf("grain %d, want %d", got, before+qareCeiling)
	}
}

// qareBar asserts nothing held landed between a question and its end.
func qareBar(t *testing.T, log []*vttv1.Envelope) {
	t.Helper()
	free := map[string]bool{
		"session_started": true, "session_ended": true, "narration_added": true,
		"whisper_added": true, "note_upserted": true, "note_deleted": true,
		"actor_control_granted": true, "actor_control_revoked": true,
	}
	open := ""
	for _, e := range log {
		switch kind := qareKind(e); kind {
		case "use_asked":
			if open != "" {
				t.Errorf("%d: a question opened over another", e.GetSequence())
			}
			open = e.GetUseAsked().GetUseId()
		case "use_replied":
			if e.GetUseReplied().GetUseId() != open {
				t.Errorf("%d: a reply to no open use", e.GetSequence())
			}
			open = ""
		case "use_broken_off":
			if e.GetUseBrokenOff().GetUseId() != open {
				t.Errorf("%d: no open use was broken off", e.GetSequence())
			}
			open = ""
		default:
			if open != "" && !free[kind] {
				t.Errorf("%d: %s landed while a question was open",
					e.GetSequence(), kind)
			}
		}
	}
}

// both writes two commands at once and answers their results.
func qareBoth(
	a *qareConn, x *vttv1.ClientCommand, b *qareConn, y *vttv1.ClientCommand,
) (*vttv1.CommandResult, *vttv1.CommandResult) {
	a.t.Helper()
	var ids [2]string
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i, one := range []struct {
		c   *qareConn
		cmd *vttv1.ClientCommand
	}{{a, x}, {b, y}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			ids[i] = one.c.write(one.cmd)
		}()
	}
	close(gate)
	wg.Wait()
	return a.result(ids[0]), b.result(ids[1])
}

// VTT-1442 VTT-1444 VTT-1451 VTT-1462
func TestQAREOfTwoEndsAtOnceExactlyOneIsTaken(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, one, two := tb.dial("dm"), tb.dial("ada"), tb.dial("ada")
	wins := map[string]int{}
	words := map[string]bool{}
	for i := 0; i < 90; i++ {
		use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
		before, from := tb.grain("pc-ash"), tb.head()
		x, y := qareReply(use, qareSeveral(q, "papa")), qareReply(use,
			qareSeveral(q, "papa", "quebec"))
		a, b := one, two
		mode := []string{"replies", "break", "breaks"}[i%3]
		switch mode {
		case "break":
			b, y = dm, qareBreak(use)
		case "breaks":
			a, x, b, y = tb.conns[0], qareBreak(use), dm, qareBreak(use)
		}
		r, s := qareBoth(a, x, b, y)
		if r.GetOk() == s.GetOk() {
			t.Fatalf("round %d %s: ok %v and %v (%q, %q)", i, mode,
				r.GetOk(), s.GetOk(), r.GetError(), s.GetError())
		}
		loser, want, grown := s, "use_replied ability_used resource_changed", int32(1)
		won := "first"
		if s.GetOk() {
			loser, won = r, "second"
			want, grown = want+" resource_changed", 2
		}
		if mode == "breaks" || mode == "break" && s.GetOk() {
			want, grown = "use_broken_off", 0
		}
		wins[mode+" "+won]++
		words[mode+": "+loser.GetError()] = true
		if loser.GetError() == "" {
			t.Errorf("round %d: refused without a word", i)
		}
		if got := qareKinds(tb.after(from)); got != want {
			t.Fatalf("round %d %s: appended %q, want %q", i, mode, got, want)
		}
		if got := tb.grain("pc-ash"); got != before+grown {
			t.Fatalf("round %d: grain grew %d, want %d", i, got-before, grown)
		}
		if tb.waiting() != nil {
			t.Fatalf("round %d: still waiting", i)
		}
	}
	t.Logf("wins %v, losers told %v", wins, words)
	qareBar(t, tb.after(0))
}

// VTT-1447
func TestQARENothingSlipsInBesideAQuestionThatOpens(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada := tb.dial("dm"), tb.dial("agent"), tb.dial("ada")
	moved, held := 0, 0
	for i := 0; i < 90; i++ {
		x := int32(7 + i%3)
		rival := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{
			MoveToken: &vttv1.MoveTokenRequest{
				TokenId: "tok-npc-far", To: &vttv1.GridPosition{X: x, Y: 4},
			}}}
		if i%2 == 1 {
			rival = qareUse("npc-far", "plain", "npc-pet")
		}
		asked, other := qareBoth(agent, qareUse("npc-near", "haggle", "pc-ash"),
			dm, rival)
		if !asked.GetOk() {
			t.Fatalf("round %d: the use was refused: %s", i, asked.GetError())
		}
		switch {
		case other.GetOk():
			moved++
		case other.GetError() == engine.ErrWaiting.Error():
			held++
		default:
			t.Fatalf("round %d: refused otherwise: %q", i, other.GetError())
		}
		w := tb.waiting()
		ada.ok(qareReply(w.GetUseId(), qareSeveral(w.GetQuestion())))
	}
	t.Logf("landed before %d, held %d", moved, held)
	qareBar(t, tb.after(0))
}

type qareCase struct {
	name string
	held bool
	cmd  func(tb *qareTable, who string) *vttv1.ClientCommand
	prep func(tb *qareTable)
}

// qareOwn names a character of who's, and npc-near for who holds none.
func qareOwn(who string) string {
	switch who {
	case "ada":
		return "pc-ash"
	case "dex":
		return "pc-cor"
	}
	return "npc-near"
}

func qareCases() []qareCase {
	fixed := func(name string, held bool, cmd *vttv1.ClientCommand) qareCase {
		return qareCase{name: name, held: held,
			cmd: func(*qareTable, string) *vttv1.ClientCommand { return cmd }}
	}
	at := func(y int32) *vttv1.GridPosition { return &vttv1.GridPosition{X: 1, Y: y} }
	session := func(tb *qareTable) {
		tb.put(&vttv1.Envelope{SessionId: "s", Payload: &vttv1.Envelope_SessionStarted{
			SessionStarted: &vttv1.SessionStarted{Name: "s"}}})
	}
	note := func(tb *qareTable) {
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_NoteUpserted{
			NoteUpserted: &vttv1.NoteUpserted{Key: "old", Title: "t", Text: "t",
				Visibility: vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC}}})
	}
	return []qareCase{
		{name: "move_token", held: true,
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{
					MoveToken: &vttv1.MoveTokenRequest{
						TokenId: "tok-" + qareOwn(who),
						To:      &vttv1.GridPosition{X: 3, Y: 2},
					}}}
			}},
		fixed("add_actor", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{
				Actor: qareActor("npc-new", qareOther, 1, "rivals")}}}),
		fixed("place_token", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_PlaceToken{PlaceToken: &vttv1.PlaceToken{
				TokenId: "tok-off", SceneId: qareScene, ActorId: "npc-off",
				Position: &vttv1.GridPosition{X: 5, Y: 4}}}}),
		fixed("describe_token", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_DescribeToken{
				DescribeToken: &vttv1.DescribeToken{
					TokenId: "tok-npc-pet", Name: "Pet"}}}),
		fixed("remove_token", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_RemoveToken{
				RemoveToken: &vttv1.RemoveToken{TokenId: "tok-npc-pet"}}}),
		fixed("remove_actor", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_RemoveActor{
				RemoveActor: &vttv1.RemoveActor{ActorId: "npc-pet"}}}),
		{name: "use_ability", held: true,
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				return qareUse(qareOwn(who), "plain", "npc-pet")
			}},
		fixed("remove_condition", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_RemoveCondition{
				RemoveCondition: &vttv1.RemoveCondition{
					ActorId: "npc-pet", ConditionId: "marked"}}}),
		fixed("add_reference", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_AddReference{
				AddReference: &vttv1.AddReference{ActorId: "npc-pet",
					ReferenceId: "spare", Reference: &vttv1.Reference{
						EntryId: "spare", Place: "november", State: "ready"}}}}),
		fixed("change_reference", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_ChangeReference{
				ChangeReference: &vttv1.ChangeReference{ActorId: "npc-pet",
					ReferenceId: "plain", Place: "november", State: "spent"}}}),
		fixed("remove_reference", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_RemoveReference{
				RemoveReference: &vttv1.RemoveReference{
					ActorId: "npc-pet", ReferenceId: "plain"}}}),
		fixed("load_adventure", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_LoadAdventure{
				LoadAdventure: &vttv1.LoadAdventure{AdventureId: "outing"}}}),
		fixed("load_map", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_LoadMap{
				LoadMap: &vttv1.LoadMap{MapId: "annex"}}}),
		fixed("add_team", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_AddTeam{AddTeam: &vttv1.AddTeam{
				TeamId: "locals", Name: "Locals", Stances: []*vttv1.TeamStance{
					{TeamId: "crew", Stance: vttv1.Stance_STANCE_NEUTRAL},
					{TeamId: "rivals", Stance: vttv1.Stance_STANCE_NEUTRAL}}}}}),
		fixed("set_stance", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_SetStance{SetStance: &vttv1.SetStance{
				TeamA: "crew", TeamB: "rivals",
				Stance: vttv1.Stance_STANCE_ALLIED}}}),
		fixed("set_actor_team", true, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_SetActorTeam{
				SetActorTeam: &vttv1.SetActorTeam{
					ActorId: "npc-pet", TeamId: "crew"}}}),
		{name: "open_door", held: true,
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_OpenDoor{
					OpenDoor: &vttv1.OpenDoor{SceneId: qareScene, At: at(2),
						ActorId: qareOwn(who)}}}
			}},
		{name: "close_door", held: true,
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_CloseDoor{
					CloseDoor: &vttv1.CloseDoor{SceneId: qareScene, At: at(1),
						ActorId: qareOwn(who)}}}
			}},
		fixed("start_session", false, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_StartSession{
				StartSession: &vttv1.StartSession{Name: "evening"}}}),
		{name: "end_session", prep: session,
			cmd: func(*qareTable, string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_EndSession{
					EndSession: &vttv1.EndSession{}}}
			}},
		{name: "add_narration",
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				cmd := qareSay("Words.")
				if who != "dm" && who != "agent" {
					cmd.GetAddNarration().ActorId = qareOwn(who)
				}
				return cmd
			}},
		{name: "add_whisper",
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				w := &vttv1.AddWhisper{Text: "Psst."}
				if who == "dm" || who == "agent" {
					w.ToActorIds = []string{"pc-ash"}
				} else {
					w.FromActorId = qareOwn(who)
				}
				return &vttv1.ClientCommand{
					Command: &vttv1.ClientCommand_AddWhisper{AddWhisper: w}}
			}},
		fixed("upsert_note", false, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_UpsertNote{UpsertNote: &vttv1.UpsertNote{
				Key: "new", Title: "T", Text: "t",
				Visibility: vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC}}}),
		{name: "delete_note", prep: note,
			cmd: func(*qareTable, string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_DeleteNote{
					DeleteNote: &vttv1.DeleteNote{Key: "old"}}}
			}},
		{name: "grant_actor_control",
			cmd: func(tb *qareTable, _ string) *vttv1.ClientCommand {
				return qareGrant("pc-cor", tb.pid["cleo"], qareParty)
			}},
		{name: "revoke_actor_control",
			cmd: func(tb *qareTable, who string) *vttv1.ClientCommand {
				if who == "ada" {
					return qareRevoke("pc-ash", tb.pid["ada"])
				}
				return qareRevoke("pc-cor", tb.pid["dex"])
			}},
		{name: "promote_participant",
			cmd: func(tb *qareTable, _ string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{
					Command: &vttv1.ClientCommand_PromoteParticipant{
						PromoteParticipant: &vttv1.PromoteParticipant{
							ParticipantId: tb.pid["bo"], Role: "spectator"}}}
			}},
		{name: "remove_participant",
			cmd: func(tb *qareTable, _ string) *vttv1.ClientCommand {
				return &vttv1.ClientCommand{
					Command: &vttv1.ClientCommand_RemoveParticipant{
						RemoveParticipant: &vttv1.RemoveParticipant{
							ParticipantId: tb.pid["bo"]}}}
			}},
		fixed("set_join_door", false, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_SetJoinDoor{SetJoinDoor: &vttv1.SetJoinDoor{
				Door: vttv1.JoinDoor_JOIN_DOOR_OPEN}}}),
		fixed("rotate_join_link", false, &vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_RotateJoinLink{
				RotateJoinLink: &vttv1.RotateJoinLink{}}}),
		{name: "set_viewpoint",
			cmd: func(_ *qareTable, who string) *vttv1.ClientCommand {
				if who == "ada" {
					return qarePerch("pc-dov")
				}
				return qarePerch("pc-cor")
			}},
	}
}

var qareRoles = []string{"dm", "agent", "ada", "dex", "cleo"}

// qareNameless asserts the sentence of a held command names nobody.
func qareNameless(t *testing.T, tb *qareTable, words string) {
	t.Helper()
	for id := range tb.camp.Actors() {
		if strings.Contains(words, id) {
			t.Errorf("the sentence names %s: %q", id, words)
		}
	}
}

// VTT-1447 VTT-1479 VTT-1480
func TestQAREEveryCommandIsHeldOrCarriedOutWhileAQuestionIsOpen(t *testing.T) {
	rs := qareRuleset(t)
	cases := qareCases()
	placed := map[string]bool{"reply_to_question": true, "break_off_use": true}
	for _, c := range cases {
		placed[c.name] = true
	}
	arms := (&vttv1.ClientCommand{}).ProtoReflect().Descriptor().Oneofs().
		ByName("command").Fields()
	for i := 0; i < arms.Len(); i++ {
		if name := string(arms.Get(i).Name()); !placed[name] {
			t.Errorf("no case holds %s", name)
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			accepted := 0
			for _, who := range qareRoles {
				free := qareOpen(t, rs)
				shut := qareOpen(t, rs)
				if c.prep != nil {
					c.prep(free)
					c.prep(shut)
				}
				plain := free.dial(who)
				from := free.head()
				want := plain.send(c.cmd(free, who))
				if want.GetOk() {
					accepted++
				}
				appended := qareKinds(free.after(from))

				dm, cn := shut.dial("dm"), shut.dial(who)
				shut.ask(dm, "npc-near", "haggle", "pc-ash")
				open := shut.waiting()
				state, head := shut.state(), shut.head()
				got := cn.send(c.cmd(shut, who))
				if !proto.Equal(shut.waiting(), open) {
					t.Errorf("%s: the question changed", who)
				}
				if c.held && want.GetOk() {
					if got.GetOk() || got.GetError() != engine.ErrWaiting.Error() {
						t.Errorf("%s: ok %v %q, want it held", who, got.GetOk(),
							got.GetError())
					}
					qareNameless(t, shut, got.GetError())
				} else if got.GetOk() != want.GetOk() ||
					strings.ReplaceAll(got.GetError(), shut.pid[who], "ME") !=
						strings.ReplaceAll(want.GetError(), free.pid[who], "ME") {
					t.Errorf("%s: ok %v %q, and %v %q with none open", who,
						got.GetOk(), got.GetError(), want.GetOk(), want.GetError())
				}
				if !got.GetOk() && (shut.state() != state || shut.head() != head) {
					t.Errorf("%s: refused, and the state changed", who)
				}
				if got.GetOk() && qareKinds(shut.after(head)) != appended {
					t.Errorf("%s: appended %q, and %q with none open", who,
						qareKinds(shut.after(head)), appended)
				}
				if who == "dm" && !want.GetOk() && c.name != "set_viewpoint" {
					t.Errorf("the fixture's %s is refused the DM: %s", c.name,
						want.GetError())
				}
				free.stop()
				shut.stop()
			}
			if accepted == 0 {
				t.Error("no role's command is accepted with no question open")
			}
			t.Logf("accepted from %d of %d roles", accepted, len(qareRoles))
		})
	}
}

// VTT-1479
func TestQAREAPlayersOwnRefusalComesBeforeTheWait(t *testing.T) {
	rs := qareRuleset(t)
	move := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{
		MoveToken: &vttv1.MoveTokenRequest{
			TokenId: "tok-npc-near", To: &vttv1.GridPosition{X: 4, Y: 3}}}}
	for name, cmd := range map[string]*vttv1.ClientCommand{
		"another's token":     move,
		"another's character": qareUse("npc-near", "plain", "npc-pet"),
	} {
		tb := qareOpen(t, rs)
		dm, ada := tb.dial("dm"), tb.dial("ada")
		want := tb.refusal(ada, name, cmd)
		tb.ask(dm, "npc-near", "haggle", "pc-ash")
		if got := tb.refusal(ada, name, cmd); got != want {
			t.Errorf("%s: %q, and %q with none open", name, got, want)
		}
	}
}

// VTT-1480
func TestQARESomebodyJoinsWhileAQuestionIsOpen(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm := tb.dial("dm")
	tb.ask(dm, "npc-near", "haggle", "pc-ash")
	dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetJoinDoor{
		SetJoinDoor: &vttv1.SetJoinDoor{Door: vttv1.JoinDoor_JOIN_DOOR_OPEN}}})
	secret, err := tb.ids.JoinSecret()
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{
		"secret": secret, "displayName": "eve"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(tb.srv.URL+"/join", "application/json",
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("join answered %d", resp.StatusCode)
	}
	if tb.waiting() == nil {
		t.Error("the question is gone")
	}
}

// VTT-1448 VTT-1449 VTT-1481
func TestQAREARefusedPlayerIsToldTheSameWhoeverIsAsked(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada, cleo := tb.dial("dm"), tb.dial("ada"), tb.dial("cleo")
	some := &vttv1.Given{Ordinal: 1, Option: proto.String("open")}
	want := tb.refusal(ada, "no question open", qareReply("nonesuch", some))
	role := tb.refusal(cleo, "no question open", qareReply("nonesuch", some))
	check := func(what string, c *qareConn, use string, g *vttv1.Given) {
		t.Helper()
		words := want
		if c == cleo {
			words = role
		}
		if got := tb.refusal(c, what, qareReply(use, g)); got != words {
			t.Errorf("%s: %s is told %q, want %q", what, c.who, got, words)
		}
	}
	for _, r := range []struct {
		what, caster, ability, target string
		given                         func(*vttv1.Question) *vttv1.Given
	}{
		{"the DM's question", "pc-ash", "decree", "npc-near",
			func(q *vttv1.Question) *vttv1.Given { return qareOption(q, "open") }},
		{"another player's", "npc-near", "haggle", "pc-cor",
			func(q *vttv1.Question) *vttv1.Given { return qareSeveral(q, "papa") }},
		{"one behind the wall", "npc-far", "haggle", "pc-bay",
			func(q *vttv1.Question) *vttv1.Given { return qareSeveral(q) }},
		{"a creature's", "npc-near", "hush", "pc-ash",
			func(q *vttv1.Question) *vttv1.Given { return qareNumber(q, 1) }},
	} {
		use, q := tb.ask(dm, r.caster, r.ability, r.target)
		for _, c := range []*qareConn{ada, cleo} {
			check(r.what, c, use, r.given(q))
			check(r.what+", no use id", c, "", r.given(q))
			check(r.what+", no given", c, use, nil)
		}
		dm.ok(qareReply(use, r.given(q)))
	}
	t.Logf("a player is told %q, a spectator %q", want, role)
}

// VTT-1448
func TestQARETheQuestionFollowsTheCharacterAsked(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada, dex, cleo := tb.dial("dm"), tb.dial("ada"), tb.dial("dex"),
		tb.dial("cleo")
	none := tb.refusal(ada, "no question", qareReply("x", &vttv1.Given{Ordinal: 1}))
	use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	open := tb.waiting()
	reply := qareReply(use, qareSeveral(q, "papa"))
	dm.ok(qareRevoke("pc-ash", tb.pid["ada"]))
	if got := tb.refusal(ada, "a reply after the loss", reply); got != none {
		t.Errorf("after the loss %q, want %q", got, none)
	}
	tb.refusal(cleo, "a spectator's reply", reply)
	dm.ok(qareGrant("pc-ash", tb.pid["cleo"], qareParty))
	if !proto.Equal(tb.waiting(), open) {
		t.Error("control changed the question")
	}
	tb.refusal(ada, "the old player's reply", reply)
	tb.refusal(dex, "another player's reply", reply)
	from := tb.head()
	cleo.ok(reply)
	if got := tb.after(from)[0]; got.GetParticipantId() != tb.pid["cleo"] {
		t.Errorf("replied by %q", got.GetParticipantId())
	}
	use, q = tb.ask(dm, "npc-near", "haggle", "pc-ash")
	tb.dial("agent").ok(qareReply(use, qareSeveral(q)))
}

// VTT-1448
func TestQAREAPlayerRemovedLeavesTheQuestionToTheDM(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm := tb.dial("dm")
	tb.dial("ada")
	use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveParticipant{
		RemoveParticipant: &vttv1.RemoveParticipant{ParticipantId: tb.pid["ada"]}}})
	if tb.waiting() == nil {
		t.Fatal("the question is gone")
	}
	dm.ok(qareReply(use, qareSeveral(q)))
}

// VTT-1448 VTT-1454 VTT-1456
func TestQAREACreatureGivenAwayMidQuestionIsItsNewPlayers(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, ada, cleo := tb.dial("dm"), tb.dial("ada"), tb.dial("cleo")
	use, q := tb.ask(dm, "npc-near", "hush", "pc-ash")
	reply := qareReply(use, qareNumber(q, qareNear))
	tb.refusal(ada, "a creature's question", reply)
	tb.refusal(cleo, "a creature's question", reply)
	dm.ok(qareGrant("npc-near", tb.pid["cleo"], qareParty))
	tb.refusal(ada, "a question of cleo's", reply)
	tb.settle(dm, cleo)
	w := qareFold(t, cleo).Waiting
	if w.GetUseId() != use || w.GetQuestion().GetAtMost().GetValue() != qareNear {
		t.Errorf("cleo's log holds %v, want the question and its bound", w)
	}
	tb.refusal(cleo, "over the bound", qareReply(use, qareNumber(q, qareNear+1)))
	cleo.ok(reply)
	tb.settle(dm, cleo, ada)
	if qareFold(t, cleo).Waiting != nil || qareFold(t, ada).Waiting != nil {
		t.Error("a log still holds the question")
	}
}

// VTT-1450 VTT-1451
func TestQAREOnlyTheDMAndTheAgentBreakAUseOff(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, cleo := tb.dial("dm"), tb.dial("agent"), tb.dial("ada"),
		tb.dial("cleo")
	tb.refusal(dm, "breaking off with none open", qareBreak("x"))
	tb.refusal(dm, "breaking off with none open, no id", qareBreak(""))
	none := tb.refusal(ada, "breaking off with none open", qareBreak("x"))
	for _, by := range []*qareConn{dm, agent} {
		before := tb.state()
		use, q := tb.ask(ada, "pc-ash", "relay", "npc-near")
		if by == agent {
			ada.ok(qareReply(use, qareOption(q, "alfa")))
		}
		dice := qareDice(tb.waiting().GetSoFar())
		if got := tb.refusal(ada, "breaking off", qareBreak(use)); got != none {
			t.Errorf("ada is told %q, and %q with none open", got, none)
		}
		tb.refusal(cleo, "breaking off", qareBreak(use))
		tb.refusal(by, "breaking off another use", qareBreak("nonesuch"))
		tb.refusal(by, "breaking off without an id", qareBreak(""))
		from := tb.head()
		by.ok(qareBreak(use))
		if got := qareKinds(tb.after(from)); got != "use_broken_off" {
			t.Errorf("appended %q", got)
		}
		if got := tb.state(); by == agent && got != before {
			t.Error("a use broken off changed the state")
		}
		found := false
		for _, e := range tb.after(0) {
			if a := e.GetUseAsked(); a.GetUseId() == use &&
				qareDice(a.GetSoFar()) == dice {
				found = true
			}
		}
		if !found || dice == "" {
			t.Errorf("the dice %q are not in the log", dice)
		}
		tb.refusal(by, "breaking off twice", qareBreak(use))
		tb.refusal(ada, "a reply after it", qareReply(use, qareOption(q, "alfa")))
	}
	if got := tb.camp.Actors()["pc-ash"].GetResources()["charge"].GetCurrent(); got != qareCharge {
		t.Errorf("charge %d, want %d", got, qareCharge)
	}
	ada.ok(qareUse("pc-ash", "plain", "npc-near"))
}

// VTT-1443 VTT-1461
func TestQAREAUseOutlivesARestartBetweenEachTwoQuestions(t *testing.T) {
	rs := qareRuleset(t)
	tb := qareOpen(t, rs)
	use, q := tb.ask(tb.dial("ada"), "pc-ash", "relay", "npc-near")
	check := func(open *vttv1.UseAsked) {
		t.Helper()
		if !proto.Equal(tb.waiting(), open) {
			t.Fatalf("after a restart: %v, want %v", tb.waiting(), open)
		}
	}
	open := tb.waiting()
	first := qareDice(open.GetSoFar())
	tb.restart(rs)
	check(open)
	dm, ada := tb.dial("dm"), tb.dial("ada")
	tb.refusal(dm, "a use", qareUse("npc-near", "plain", "npc-pet"))
	tb.settle(dm, ada)
	if qareFold(t, ada).Waiting.GetUseId() != use {
		t.Error("after a restart ada's log holds no open question")
	}
	ada.ok(qareReply(use, qareOption(q, "alfa")))
	open = tb.waiting()
	second := qareDice(open.GetSoFar())
	tb.restart(rs)
	check(open)
	before, from := tb.grain("npc-near"), tb.head()
	tb.dial("ada").ok(qareReply(use, qareNumber(open.GetQuestion(), 3)))
	got := tb.after(from)
	dice := qareDice(got[1].GetAbilityUsed())
	if !strings.HasPrefix(second, first) || !strings.HasPrefix(dice, second) ||
		first == second || second == dice {
		t.Errorf("dice %q, %q, %q", first, second, dice)
	}
	if tb.grain("npc-near") != before+3 || tb.waiting() != nil {
		t.Errorf("grain %d, waiting %v", tb.grain("npc-near"), tb.waiting())
	}
	qareBar(t, tb.after(0))
}

// VTT-1452 VTT-1450 VTT-1451
func TestQAREAnotherRulesetTakesNoReplyButTheUseIsBrokenOff(t *testing.T) {
	first := qareRuleset(t)
	renamed := qareFiles("1")
	renamed["ruleset.json"] = strings.Replace(renamed["ruleset.json"],
		`"qa-relay"`, `"qa-other"`, 1)
	resized := qareFiles("1")
	resized["abilities/relay.json"] = strings.Replace(
		resized["abilities/relay.json"], "1d20", "1d12", 1)
	for name, rs := range map[string]*rules.Ruleset{
		"another version":             qareLoad(t, qareFiles("2")),
		"another id":                  qareLoad(t, renamed),
		"none":                        nil,
		"another die, one version":    qareLoad(t, resized),
		"another version and no more": qareLoad(t, qareFiles("1b")),
	} {
		t.Run(name, func(t *testing.T) {
			tb := qareOpen(t, first)
			before := tb.grain("npc-near")
			use, q := tb.ask(tb.dial("dm"), "pc-ash", "relay", "npc-near")
			tb.restart(rs)
			dm, ada := tb.dial("dm"), tb.dial("ada")
			for _, c := range []*qareConn{dm, ada} {
				words := tb.refusal(c, "a reply", qareReply(use, qareOption(q, "alfa")))
				t.Logf("%s: %s", c.who, words)
			}
			if tb.waiting().GetUseId() != use {
				t.Fatal("the question is gone")
			}
			from := tb.head()
			dm.ok(qareBreak(use))
			if got := qareKinds(tb.after(from)); got != "use_broken_off" {
				t.Errorf("appended %q", got)
			}
			if tb.grain("npc-near") != before || tb.waiting() != nil {
				t.Error("an effect was written, or the question stands")
			}
		})
	}
	tb := qareOpen(t, first)
	use, q := tb.ask(tb.dial("dm"), "pc-ash", "relay", "npc-near")
	tb.restart(qareLoad(t, qareFiles("2")))
	tb.refusal(tb.dial("ada"), "a reply", qareReply(use, qareOption(q, "alfa")))
	tb.restart(first)
	tb.dial("ada").ok(qareReply(use, qareOption(q, "alfa")))
}
