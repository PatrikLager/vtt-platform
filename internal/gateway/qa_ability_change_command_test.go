package gateway_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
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
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qaabRulesetDir = "../../rulesets/dnd45e-minimal"
	qaabToolsJSON  = "../../contract/gen/tools/tools.json"
)

type qaabConn struct {
	t       *testing.T
	ws      *websocket.Conn
	mu      sync.Mutex
	results map[string]*vttv1.CommandResult
	events  []*vttv1.Envelope
	wake    chan struct{}
	next    int
	name    string
}

type qaabTable struct {
	t        *testing.T
	c        *campaign.Campaign
	ids      *identity.DB
	url      string
	dm       *qaabConn
	agent    *qaabConn
	player   *qaabConn
	spect    *qaabConn
	playerID string
	dmID     string
	agentID  string
}

func qaabRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qaabRulesetDir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func qaabNewTable(t *testing.T, rs *rules.Ruleset) *qaabTable {
	t.Helper()
	dir := t.TempDir()
	if err := campaign.EnsureDir(dir); err != nil {
		t.Fatalf("EnsureDir: %v", err)
	}
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatalf("campaign.Open: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatalf("identity.Open: %v", err)
	}
	t.Cleanup(func() { _ = ids.Close() })

	srv := gateway.New(c, ids)
	if rs != nil {
		srv = srv.WithRuleset(rs)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)

	tb := &qaabTable{t: t, c: c, ids: ids, url: "ws" + strings.TrimPrefix(hs.URL, "http")}
	dmTok, dmID, err := ids.CreateInvite("Dee", identity.RoleDM)
	if err != nil {
		t.Fatalf("invite dm: %v", err)
	}
	agTok, agID, err := ids.CreateInvite("Agnes", identity.RoleAgent)
	if err != nil {
		t.Fatalf("invite agent: %v", err)
	}
	plTok, plID, err := ids.CreateInvite("Pat", identity.RoleSpectator)
	if err != nil {
		t.Fatalf("invite player: %v", err)
	}
	spTok, _, err := ids.CreateInvite("Sam", identity.RoleSpectator)
	if err != nil {
		t.Fatalf("invite spectator: %v", err)
	}
	tb.playerID, tb.dmID, tb.agentID = plID, dmID, agID
	tb.dm = tb.dial(dmTok, "dm")
	tb.agent = tb.dial(agTok, "agent")
	tb.player = tb.dial(plTok, "player")
	tb.spect = tb.dial(spTok, "spectator")
	return tb
}

func (tb *qaabTable) dial(token, name string) *qaabConn {
	t := tb.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, tb.url+"/ws?token="+token+"&after=0", nil)
	if err != nil {
		t.Fatalf("dial %s: %v", name, err)
	}
	ws.SetReadLimit(1 << 22)
	qc := &qaabConn{t: t, ws: ws, results: map[string]*vttv1.CommandResult{}, wake: make(chan struct{}, 1), name: name}
	t.Cleanup(func() { _ = ws.Close(websocket.StatusNormalClosure, "") })
	go qc.readLoop()
	return qc
}

func (qc *qaabConn) readLoop() {
	for {
		_, raw, err := qc.ws.Read(context.Background())
		if err != nil {
			return
		}
		var f vttv1.ServerFrame
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, &f); err != nil {
			continue
		}
		qc.mu.Lock()
		switch fr := f.GetFrame().(type) {
		case *vttv1.ServerFrame_Result:
			qc.results[fr.Result.GetRequestId()] = fr.Result
		case *vttv1.ServerFrame_Event:
			qc.events = append(qc.events, fr.Event)
		}
		qc.mu.Unlock()
		select {
		case qc.wake <- struct{}{}:
		default:
		}
	}
}

func (qc *qaabConn) send(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t := qc.t
	t.Helper()
	qc.mu.Lock()
	qc.next++
	id := fmt.Sprintf("%s-%d", qc.name, qc.next)
	qc.mu.Unlock()
	cmd.RequestId = id
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := qc.ws.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("%s write: %v", qc.name, err)
	}
	deadline := time.After(10 * time.Second)
	for {
		qc.mu.Lock()
		res, ok := qc.results[id]
		qc.mu.Unlock()
		if ok {
			return res
		}
		select {
		case <-qc.wake:
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatalf("%s: no result for %s", qc.name, id)
		}
	}
}

func (tb *qaabTable) log() []*vttv1.Envelope {
	t := tb.t
	t.Helper()
	ch, unsub, head, err := tb.c.Subscribe(0, 8192)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer unsub()
	var out []*vttv1.Envelope
	if head == 0 {
		return out
	}
	deadline := time.After(10 * time.Second)
	for {
		select {
		case env, ok := <-ch:
			if !ok {
				t.Fatalf("subscription closed before head %d", head)
			}
			out = append(out, env)
			if env.GetSequence() >= head {
				return out
			}
		case <-deadline:
			t.Fatalf("log not read to head %d", head)
		}
	}
}

func (tb *qaabTable) actor(id string) *vttv1.Actor {
	st := tb.c.State()
	if st == nil {
		tb.t.Fatalf("campaign state is nil")
	}
	return st.Actors[id]
}

func qaabAdd(id, name string, kind vttv1.ActorKind, abilities ...string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{
		Actor: &vttv1.Actor{ActorId: id, Name: name, Kind: kind, AbilityIds: abilities},
	}}}
}

type qaabSnapshot struct {
	actors     map[string]*vttv1.Actor
	tokens     map[string]engine.Token
	conditions map[string][]engine.ActorCondition
	notes      map[string]engine.Note
	sessions   []engine.Session
	scenes     int
}

func (tb *qaabTable) snapshot() qaabSnapshot {
	st := tb.c.State()
	if st == nil {
		tb.t.Fatalf("campaign state is nil")
	}
	return qaabSnapshot{
		actors: st.Actors, tokens: st.Tokens, conditions: st.Conditions,
		notes: st.Notes, sessions: st.Sessions, scenes: len(st.Scenes),
	}
}

// requireOnlyAbilitiesChanged fails unless before and after differ at most in
// the ability list of the actor named.
func (tb *qaabTable) requireOnlyAbilitiesChanged(before, after qaabSnapshot, actorID string) {
	t := tb.t
	t.Helper()
	if len(before.actors) != len(after.actors) {
		t.Fatalf("actor count changed: %d -> %d", len(before.actors), len(after.actors))
	}
	for id, b := range before.actors {
		a := after.actors[id]
		if a == nil {
			t.Fatalf("actor %q disappeared", id)
		}
		bc, ac := proto.Clone(b).(*vttv1.Actor), proto.Clone(a).(*vttv1.Actor)
		if id == actorID {
			bc.AbilityIds, ac.AbilityIds = nil, nil
		}
		if !proto.Equal(bc, ac) {
			t.Fatalf("actor %q changed beyond its ability list:\nbefore %v\nafter  %v", id, b, a)
		}
	}
	if !reflect.DeepEqual(before.tokens, after.tokens) {
		t.Fatalf("tokens changed:\nbefore %v\nafter  %v", before.tokens, after.tokens)
	}
	if !reflect.DeepEqual(before.conditions, after.conditions) {
		t.Fatalf("conditions changed:\nbefore %v\nafter  %v", before.conditions, after.conditions)
	}
	if !reflect.DeepEqual(before.notes, after.notes) {
		t.Fatalf("notes changed")
	}
	if !reflect.DeepEqual(before.sessions, after.sessions) {
		t.Fatalf("sessions changed")
	}
	if before.scenes != after.scenes {
		t.Fatalf("scene count changed")
	}
}

// requireRefusedAppendingNothing sends cmd from qc and fails unless it is
// refused, its text holds every want, the log does not grow and the fold is
// unchanged.
func (tb *qaabTable) requireRefusedAppendingNothing(qc *qaabConn, cmd *vttv1.ClientCommand, want ...string) *vttv1.CommandResult {
	t := tb.t
	t.Helper()
	logBefore := len(tb.log())
	before := tb.snapshot()
	res := qc.send(cmd)
	if res.GetOk() {
		t.Fatalf("%s: %v accepted, want refused", qc.name, cmd)
	}
	if res.GetError() == "" {
		t.Fatalf("%s: refusal of %v carries no text", qc.name, cmd)
	}
	t.Logf("%s refused: %s", qc.name, res.GetError())
	for _, w := range want {
		if !strings.Contains(res.GetError(), w) {
			t.Fatalf("%s: refusal %q does not contain %q", qc.name, res.GetError(), w)
		}
	}
	if res.GetSequence() != 0 {
		t.Fatalf("refusal carries sequence %d", res.GetSequence())
	}
	if got := len(tb.log()); got != logBefore {
		t.Fatalf("refused %v appended: log %d -> %d", cmd, logBefore, got)
	}
	after := tb.snapshot()
	tb.requireOnlyAbilitiesChanged(before, after, "")
	return res
}

// requireAppendsOne sends cmd from qc, requires it accepted with exactly one
// new log entry, and returns that entry.
func (tb *qaabTable) requireAppendsOne(qc *qaabConn, cmd *vttv1.ClientCommand) *vttv1.Envelope {
	t := tb.t
	t.Helper()
	before := tb.log()
	res := qc.send(cmd)
	if !res.GetOk() {
		t.Fatalf("%s: %v refused: %s", qc.name, cmd, res.GetError())
	}
	after := tb.log()
	if len(after) != len(before)+1 {
		t.Fatalf("%s: %v appended %d entries, want 1", qc.name, cmd, len(after)-len(before))
	}
	last := after[len(after)-1]
	if res.GetSequence() != last.GetSequence() {
		t.Fatalf("result sequence %d, appended entry's %d", res.GetSequence(), last.GetSequence())
	}
	return last
}

// VTT-717
func TestQAEngineApplyRefusesAbilityEventsForAnActorItDoesNotHold(t *testing.T) {
	st := engine.NewState()
	add := &vttv1.Envelope{EventId: "e1", Sequence: 1, Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{ActorId: "a1", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, AbilityIds: []string{"x"}},
	}}}
	if err := engine.Apply(st, add); err != nil {
		t.Fatalf("ActorAdded: %v", err)
	}
	give := &vttv1.Envelope{EventId: "e2", Sequence: 2, Payload: &vttv1.Envelope_AbilityGiven{AbilityGiven: &vttv1.AbilityGiven{ActorId: "nobody", AbilityId: "y"}}}
	if err := engine.Apply(st, give); err == nil {
		t.Fatalf("AbilityGiven for an unknown actor applied")
	}
	take := &vttv1.Envelope{EventId: "e3", Sequence: 3, Payload: &vttv1.Envelope_AbilityTaken{AbilityTaken: &vttv1.AbilityTaken{ActorId: "nobody", AbilityId: "x"}}}
	if err := engine.Apply(st, take); err == nil {
		t.Fatalf("AbilityTaken for an unknown actor applied")
	}
	if _, ok := st.Actors["nobody"]; ok {
		t.Fatalf("a refused event created an actor")
	}
	if got := st.Actors["a1"].GetAbilityIds(); !slices.Equal(got, []string{"x"}) {
		t.Fatalf("a1 changed: %v", got)
	}
}

// VTT-722
func TestQAEngineApplyRefusesAnAbilityGivenWithAnEmptyId(t *testing.T) {
	st := engine.NewState()
	add := &vttv1.Envelope{EventId: "e1", Sequence: 1, Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{ActorId: "a1", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER},
	}}}
	if err := engine.Apply(st, add); err != nil {
		t.Fatalf("ActorAdded: %v", err)
	}
	give := &vttv1.Envelope{EventId: "e2", Sequence: 2, Payload: &vttv1.Envelope_AbilityGiven{AbilityGiven: &vttv1.AbilityGiven{ActorId: "a1"}}}
	if err := engine.Apply(st, give); err == nil {
		t.Fatalf("AbilityGiven with an empty id applied")
	}
	if got := st.Actors["a1"].GetAbilityIds(); len(got) != 0 {
		t.Fatalf("a1 changed: %v", got)
	}
}

// VTT-746
func TestQAWithNoRulesetServedAddActorRefusesNoNonEmptyAbilityIds(t *testing.T) {
	tb := qaabNewTable(t, nil)
	cases := [][]string{
		{"not-in-any-ruleset"},
		{"dup", "dup", "Dup"},
		{" ", "ä", strings.Repeat("y", 300)},
		{},
	}
	for i, ids := range cases {
		id := fmt.Sprintf("n%d", i)
		tb.requireAppendsOne(tb.dm, qaabAdd(id, "", vttv1.ActorKind_ACTOR_KIND_NON_PARTY, ids...))
		if got := tb.actor(id).GetAbilityIds(); !slices.Equal(got, ids) {
			t.Fatalf("%s: ability_ids %q, want %q", id, got, ids)
		}
	}
}

// VTT-747
func TestQAAddActorRefusesAnEmptyAbilityIdWithOrWithoutARuleset(t *testing.T) {
	for _, served := range []bool{true, false} {
		t.Run(fmt.Sprintf("ruleset served %v", served), func(t *testing.T) {
			var rs *rules.Ruleset
			if served {
				rs = qaabRuleset(t)
			}
			tb := qaabNewTable(t, rs)
			for i, ids := range [][]string{{""}, {"rally", ""}, {"", "rally"}, {"rally", "", "rally"}} {
				id := fmt.Sprintf("e%d", i)
				for _, qc := range []*qaabConn{tb.dm, tb.agent} {
					tb.requireRefusedAppendingNothing(qc, qaabAdd(id, "E", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, ids...),
						`"`+id+`"`, "ability_ids")
				}
				if tb.actor(id) != nil {
					t.Fatalf("%s was added", id)
				}
			}
		})
	}
}

// VTT-747: the order of add_actor's refusals around the empty id.
func TestQAAddActorRefusesAnEmptyAbilityIdAfterItsControllerKindAndKeyRefusals(t *testing.T) {
	for _, served := range []bool{true, false} {
		t.Run(fmt.Sprintf("ruleset served %v", served), func(t *testing.T) {
			var rs *rules.Ruleset
			if served {
				rs = qaabRuleset(t)
			}
			tb := qaabNewTable(t, rs)

			ctl := qaabAdd("o1", "O", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "")
			ctl.GetAddActor().GetActor().ControllerId = tb.playerID
			res := tb.requireRefusedAppendingNothing(tb.dm, ctl, "grant_actor_control")
			if strings.Contains(res.GetError(), "ability_ids") {
				t.Fatalf("controller refusal names ability_ids: %q", res.GetError())
			}

			ctls := qaabAdd("o2", "O", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "")
			ctls.GetAddActor().GetActor().ControllerIds = []string{""}
			res = tb.requireRefusedAppendingNothing(tb.dm, ctls, "grant_actor_control")
			if strings.Contains(res.GetError(), "ability_ids") {
				t.Fatalf("controller refusal names ability_ids: %q", res.GetError())
			}

			kind := qaabAdd("o3", "O", vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED, "")
			res = tb.requireRefusedAppendingNothing(tb.dm, kind, "kind")
			if strings.Contains(res.GetError(), "ability_ids") {
				t.Fatalf("kind refusal names ability_ids: %q", res.GetError())
			}

			keys := qaabAdd("o4", "O", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "")
			keys.GetAddActor().GetActor().Attributes = map[string]int32{"qa-undeclared-key": 1}
			if served {
				res = tb.requireRefusedAppendingNothing(tb.dm, keys, "qa-undeclared-key")
				if strings.Contains(res.GetError(), "ability_ids") {
					t.Fatalf("key refusal names ability_ids: %q", res.GetError())
				}
			} else {
				tb.requireRefusedAppendingNothing(tb.dm, keys, `"o4"`, "ability_ids")
			}

			noID := qaabAdd("", "O", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "")
			res = tb.requireRefusedAppendingNothing(tb.dm, noID)
			if strings.Contains(res.GetError(), "ability_ids") {
				t.Fatalf("an actor with no id is refused for its ability ids: %q", res.GetError())
			}

			if served {
				before := qaabAdd("o5", "O", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, "zzz-no-such-ability", "")
				res = tb.requireRefusedAppendingNothing(tb.dm, before, `"o5"`, "ability_ids")
				if strings.Contains(res.GetError(), "zzz-no-such-ability") || strings.Contains(res.GetError(), "does not hold") {
					t.Fatalf("empty id refused after the ruleset read: %q", res.GetError())
				}
			}
		})
	}
}

type qaabTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func qaabTools(t *testing.T) map[string]qaabTool {
	t.Helper()
	raw, err := os.ReadFile(qaabToolsJSON)
	if err != nil {
		t.Fatalf("read tools: %v", err)
	}
	var list []qaabTool
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	out := map[string]qaabTool{}
	for _, tl := range list {
		out[tl.Name] = tl
	}
	return out
}

func qaabRequireAll(t *testing.T, what, text string, phrases ...string) {
	t.Helper()
	for _, p := range phrases {
		if !strings.Contains(text, p) {
			t.Errorf("%s does not say %q:\n%s", what, p, text)
		}
	}
}

// VTT-749
func TestQAAddActorSchemaSaysAnEmptyAbilityIdRefusesTheCommand(t *testing.T) {
	tools := qaabTools(t)
	add, ok := tools["add_actor"]
	if !ok {
		t.Fatalf("no add_actor tool")
	}
	var schema struct {
		Properties struct {
			Actor struct {
				Properties map[string]struct {
					Description string `json:"description"`
				} `json:"properties"`
			} `json:"actor"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(add.InputSchema, &schema); err != nil {
		t.Fatalf("add_actor schema: %v", err)
	}
	doc := schema.Properties.Actor.Properties["abilityIds"].Description
	qaabRequireAll(t, "add_actor's abilityIds (VTT-749)", doc,
		"An empty id alone refuses the whole command, with a ruleset served or none",
	)
}
