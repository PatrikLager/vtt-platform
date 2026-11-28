package gateway_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const quWait = 10 * time.Second

var quRulesetFiles = map[string]string{
	"ruleset.json": `{
  "id": "qa-ur", "name": "QA UR", "format_version": "3", "version": "1",
  "properties": [
    { "key": "quebec", "type": "number", "name": "Quebec", "description": "Both forms list it." },
    { "key": "romeo", "type": "number", "name": "Romeo", "description": "Both forms list it." },
    { "key": "sierra", "type": "number", "name": "Sierra", "description": "No form lists it." },
    { "key": "pool", "type": "resource", "name": "Pool", "description": "What a use drains.",
      "default_max_expr": "50", "thresholds": [] },
    { "key": "tango", "type": "resource", "name": "Tango", "description": "What ab-sigma spends.",
      "default_max_expr": "2", "thresholds": [] }
  ],
  "forms": [
    { "key": "zulu", "name": "Zulu", "description": "A form.", "properties": ["quebec", "romeo"] },
    { "key": "yankee", "name": "Yankee", "description": "A form.", "properties": ["quebec", "romeo"] }
  ],
  "places": [
    { "key": "mike", "name": "Mike", "description": "Copies of both.", "forms": ["zulu", "yankee"],
      "copies": true },
    { "key": "kilo", "name": "Kilo", "description": "A yankee once.", "forms": ["yankee"],
      "states": ["lima"] },
    { "key": "oscar", "name": "Oscar", "description": "A zulu once.", "forms": ["zulu"] },
    { "key": "november", "name": "November", "description": "Abilities.", "abilities": true }
  ]
}`,
	"guide.md": "# QA UR\n\nA ruleset built for independent QA.\n",
	"atoms/qa-reach.json": `{ "id": "qa-reach", "params": [ { "name": "reach", "kind": "int" } ],
  "provides": ["reach"], "consumes": [],
  "contributes": [ { "kind": "targeting", "range": "{reach}", "max_targets": 1 } ] }`,
	"atoms/qa-drain.json": `{ "id": "qa-drain", "params": [ { "name": "amount", "kind": "expr" } ],
  "provides": [], "consumes": [],
  "contributes": [ { "kind": "outcome", "key": null, "branch": "always",
    "effects": [ { "resource_change": { "resource": "pool", "delta_expr": "{amount}" } } ] } ] }`,
	"abilities/ab-kappa.json":  quAbility("ab-kappa", `"at_will"`, "", "0 - 1"),
	"abilities/ab-lambda.json": quAbility("ab-lambda", `"at_will"`, "", "0 - 2"),
	"abilities/ab-mu.json":     quAbility("ab-mu", `"at_will"`, "", "0 - 3"),
	"abilities/ab-papa.json": quAbility("ab-papa", `"at_will"`,
		`{ "place": "mike", "form": "zulu" }`, "0 - @item.quebec"),
	"abilities/ab-rho.json": quAbility("ab-rho", `"at_will"`,
		`{ "place": "mike", "form": "zulu" }`, "0 - @item.romeo"),
	"abilities/ab-sigma.json": quAbility("ab-sigma",
		`{ "limited": { "resource": "tango", "cost": 1 } }`, "", "0 - 4"),
	"catalogue/echo.json": `{ "id": "echo", "name": "Echo", "description": "A zulu.",
  "form": "zulu", "values": { "quebec": 2, "romeo": 6 } }`,
	"catalogue/foxtrot.json": `{ "id": "foxtrot", "name": "Foxtrot", "description": "A zulu.",
  "form": "zulu", "extends": "echo", "values": { "quebec": 5 } }`,
	"catalogue/delta.json": `{ "id": "delta", "name": "Delta", "description": "A yankee.",
  "form": "yankee", "values": { "quebec": 7, "romeo": 4 } }`,
}

var quEveryAbility = []string{"ab-kappa", "ab-lambda", "ab-mu", "ab-papa", "ab-rho", "ab-sigma"}

func quAbility(id, usage, item, amount string) string {
	itemField := ""
	if item != "" {
		itemField = `"item": ` + item + `,`
	}
	return fmt.Sprintf(`{ "id": %q, "name": %q, "usage": %s, %s
  "compose": [ { "atom": "qa-reach", "bind": { "reach": 0 } },
    { "atom": "qa-drain", "bind": { "amount": %q } } ] }`, id, id, usage, itemField, amount)
}

func quRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range quRulesetFiles {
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
		t.Fatalf("the QA ruleset does not load: %v", err)
	}
	return rs
}

func quMap(t *testing.T) (*mapdef.Map, string) {
	t.Helper()
	tiles := map[string]string{}
	for x := range 4 {
		for y := range 4 {
			tiles[fmt.Sprintf("%d,%d", x, y)] = "wood"
		}
	}
	raw, err := json.Marshal(map[string]any{
		"format_version": 1, "id": "qa-hall", "name": "QA Hall",
		"grid_width": 4, "grid_height": 4, "tiles": tiles,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "qa-hall.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := mapdef.Load(path)
	if err != nil {
		t.Fatalf("the QA map does not load: %v", err)
	}
	envs, _, err := mapdef.Compile(m, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range envs {
		if sc := env.GetSceneCreated(); sc != nil {
			return m, sc.GetSceneId()
		}
	}
	t.Fatal("the QA map compiles to no scene")
	return nil, ""
}

type quTable struct {
	t     *testing.T
	camp  *campaign.Campaign
	ids   *identity.DB
	srv   *httptest.Server
	conns []*quConn
}

func quOpen(t *testing.T, dir string, rs *rules.Ruleset, m *mapdef.Map) *quTable {
	t.Helper()
	if err := campaign.EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	s := gateway.New(c, ids)
	if rs != nil {
		s = s.WithRuleset(rs)
	}
	if m != nil {
		s = s.WithMaps(map[string]*mapdef.Map{m.ID: m})
	}
	return &quTable{t: t, camp: c, ids: ids, srv: httptest.NewServer(s.Handler())}
}

func (tb *quTable) close() {
	for _, q := range tb.conns {
		_ = q.ws.Close(websocket.StatusNormalClosure, "")
	}
	tb.conns = nil
	tb.srv.Close()
	_ = tb.camp.Close()
	_ = tb.ids.Close()
}

func (tb *quTable) invite(name string, role identity.Role) (token, id string) {
	token, id, err := tb.ids.CreateInvite(name, role)
	if err != nil {
		tb.t.Fatal(err)
	}
	return token, id
}

func (tb *quTable) head() int64 {
	_, unsubscribe, head, err := tb.camp.Subscribe(0, 1<<14)
	if err != nil {
		tb.t.Fatal(err)
	}
	unsubscribe()
	return head
}

func (tb *quTable) pool(actorID string) int32 {
	return tb.camp.State().Actors[actorID].GetResources()["pool"].GetCurrent()
}

func (tb *quTable) read(token string) []string {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		tb.srv.URL+"/api/ruleset", nil)
	if err != nil {
		tb.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		tb.t.Fatalf("/api/ruleset answered %d", resp.StatusCode)
	}
	var body struct {
		Abilities []struct {
			ID string `json:"id"`
		} `json:"abilities"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		tb.t.Fatal(err)
	}
	ids := []string{}
	for _, a := range body.Abilities {
		ids = append(ids, a.ID)
	}
	return ids
}

func (tb *quTable) readRaw(token string) map[string]json.RawMessage {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		tb.srv.URL+"/api/ruleset", nil)
	if err != nil {
		tb.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		tb.t.Fatal(err)
	}
	return body
}

type quConn struct {
	t    *testing.T
	ws   *websocket.Conn
	in   chan *vttv1.ServerFrame
	held []*vttv1.ServerFrame
	seq  int
}

func (tb *quTable) dial(token string) *quConn {
	u := "ws" + strings.TrimPrefix(tb.srv.URL, "http") + "/ws?after=0&token=" +
		url.QueryEscape(token)
	ctx, cancel := context.WithTimeout(context.Background(), quWait)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, u, nil)
	if err != nil {
		tb.t.Fatal(err)
	}
	ws.SetReadLimit(1 << 24)
	q := &quConn{t: tb.t, ws: ws, in: make(chan *vttv1.ServerFrame, 1<<14)}
	go func() {
		defer close(q.in)
		for {
			_, raw, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			f := &vttv1.ServerFrame{}
			if protojson.Unmarshal(raw, f) != nil {
				return
			}
			q.in <- f
		}
	}()
	tb.conns = append(tb.conns, q)
	return q
}

func (q *quConn) take() *vttv1.ServerFrame {
	if len(q.held) > 0 {
		f := q.held[0]
		q.held = q.held[1:]
		return f
	}
	select {
	case f, ok := <-q.in:
		if !ok {
			q.t.Fatal("the connection ended")
		}
		return f
	case <-time.After(quWait):
		q.t.Fatal("no frame arrived in time")
	}
	return nil
}

func (q *quConn) send(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	q.seq++
	cmd.RequestId = fmt.Sprintf("qa-ur-%d", q.seq)
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		q.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), quWait)
	defer cancel()
	if err := q.ws.Write(ctx, websocket.MessageText, raw); err != nil {
		q.t.Fatal(err)
	}
	var kept []*vttv1.ServerFrame
	for {
		var f *vttv1.ServerFrame
		select {
		case got, ok := <-q.in:
			if !ok {
				q.t.Fatal("the connection ended")
			}
			f = got
		case <-time.After(quWait):
			q.t.Fatal("no result arrived in time")
		}
		if r := f.GetResult(); r != nil && r.GetRequestId() == cmd.RequestId {
			q.held = append(q.held, kept...)
			return r
		}
		kept = append(kept, f)
	}
}

func (q *quConn) ok(cmd *vttv1.ClientCommand) {
	q.t.Helper()
	if r := q.send(cmd); !r.GetOk() {
		q.t.Fatalf("a setup command was refused: %s", r.GetError())
	}
}

func (q *quConn) watchUntil(until func(*vttv1.WatchableChanged) bool) []*vttv1.WatchableChanged {
	var got []*vttv1.WatchableChanged
	for {
		if w := q.take().GetWatchableChanged(); w != nil {
			got = append(got, w)
			if until(w) {
				return got
			}
		}
	}
}

func quHolds(actorID string) func(*vttv1.WatchableChanged) bool {
	return func(w *vttv1.WatchableChanged) bool {
		_, ok := quSet(w)[actorID]
		return ok
	}
}

func quAny(*vttv1.WatchableChanged) bool { return true }

func quSet(w *vttv1.WatchableChanged) map[string][]string {
	out := map[string][]string{}
	for _, a := range w.GetActors() {
		out[a.GetActorId()] = append([]string{}, a.GetAbilityIds()...)
	}
	return out
}

func quRef(entry, place, state string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state}
}

func quActor(id string, kind vttv1.ActorKind, abilityIDs []string,
	refs map[string]*vttv1.Reference, res map[string]*vttv1.Resource) *vttv1.Actor {
	if res == nil {
		res = map[string]*vttv1.Resource{}
	}
	if _, ok := res["pool"]; !ok {
		res["pool"] = &vttv1.Resource{Current: 40, Max: 50}
	}
	return &vttv1.Actor{ActorId: id, Name: id, Kind: kind, AbilityIds: abilityIDs,
		References: refs, Resources: res}
}

func quPartyMember(id string, abilityIDs []string, refs map[string]*vttv1.Reference) *vttv1.Actor {
	return quActor(id, vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, abilityIDs, refs, nil)
}

func quAddActor(a *vttv1.Actor) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
		AddActor: &vttv1.AddActor{Actor: a}}}
}

func quUse(actor, ability, ref string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{
		UseAbility: &vttv1.UseAbility{ActorId: actor, AbilityId: ability,
			TargetIds: []string{actor}, ReferenceId: ref}}}
}

func quAddRef(actor, id string, r *vttv1.Reference) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddReference{
		AddReference: &vttv1.AddReference{ActorId: actor, ReferenceId: id, Reference: r}}}
}

func quChangeRef(actor, id, place, state string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ChangeReference{
		ChangeReference: &vttv1.ChangeReference{ActorId: actor, ReferenceId: id,
			Place: place, State: state}}}
}

func quRemoveRef(actor, id string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveReference{
		RemoveReference: &vttv1.RemoveReference{ActorId: actor, ReferenceId: id}}}
}

func quGrant(actor, participant string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{
		GrantActorControl: &vttv1.GrantActorControl{ActorId: actor, ParticipantId: participant,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}}}
}

type quFixture struct {
	tb                         *quTable
	dm                         *quConn
	dmTok, agTok, plTok, spTok string
	plID                       string
}

// Warning: pre actors are added while no ruleset is served, so nothing reads them
// against one; put a sheet the ruleset would refuse there and nowhere else.
func quSetUp(t *testing.T, pre, actors []*vttv1.Actor, controlled []string) *quFixture {
	t.Helper()
	dir := t.TempDir()
	rs := quRuleset(t)
	m, scene := quMap(t)
	f := &quFixture{}
	first := quOpen(t, dir, nil, nil)
	f.dmTok, _ = first.invite("Dana", identity.RoleDM)
	f.agTok, _ = first.invite("Aggie", identity.RoleAgent)
	f.plTok, f.plID = first.invite("Pell", identity.RoleSpectator)
	f.spTok, _ = first.invite("Spek", identity.RoleSpectator)
	if len(pre) > 0 {
		dm := first.dial(f.dmTok)
		for _, a := range pre {
			dm.ok(quAddActor(a))
		}
	}
	first.close()
	f.tb = quOpen(t, dir, rs, m)
	t.Cleanup(f.tb.close)
	f.dm = f.tb.dial(f.dmTok)
	f.dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadMap{
		LoadMap: &vttv1.LoadMap{MapId: m.ID}}})
	for _, a := range actors {
		f.dm.ok(quAddActor(a))
	}
	for i, a := range append(append([]*vttv1.Actor{}, pre...), actors...) {
		f.dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{
			PlaceToken: &vttv1.PlaceToken{TokenId: "tk-" + a.GetActorId(), SceneId: scene,
				ActorId:  a.GetActorId(),
				Position: &vttv1.GridPosition{X: int32(i % 4), Y: int32(i / 4)}}}})
	}
	for _, id := range controlled {
		f.dm.ok(quGrant(id, f.plID))
	}
	return f
}

func quRefused(t *testing.T, tb *quTable, q *quConn, cmd *vttv1.ClientCommand,
	names ...string) string {
	t.Helper()
	before := tb.head()
	r := q.send(cmd)
	if r.GetOk() {
		t.Fatalf("%v was accepted; want it refused", cmd.GetCommand())
	}
	for _, n := range names {
		if !strings.Contains(r.GetError(), n) {
			t.Errorf("refusal %q does not name %q", r.GetError(), n)
		}
	}
	if after := tb.head(); after != before {
		t.Errorf("a refused use appended: head %d, then %d", before, after)
	}
	return r.GetError()
}

func quUsed(t *testing.T, tb *quTable, q *quConn, cmd *vttv1.ClientCommand, actor string,
	drained int32) {
	t.Helper()
	before := tb.pool(actor)
	if r := q.send(cmd); !r.GetOk() {
		t.Fatalf("%v was refused: %s", cmd.GetCommand(), r.GetError())
	}
	if got := before - tb.pool(actor); got != drained {
		t.Errorf("%v drained %d from %s's pool; want %d", cmd.GetCommand(), got, actor, drained)
	}
}

// VTT-1103.
func TestQAURUseOfAnAbilityHeldByNoReferenceIsRefusedForEveryRole(t *testing.T) {
	f := quSetUp(t, nil, []*vttv1.Actor{
		quPartyMember("ac-alpha", []string{"ab-kappa", "ab-rho"}, map[string]*vttv1.Reference{
			"r-n1": quRef("ab-lambda", "november", ""),
			"r-n2": quRef("ab-papa", "november", ""),
			"r-m1": quRef("echo", "mike", ""),
		}),
		quPartyMember("ac-bravo", nil, map[string]*vttv1.Reference{
			"r-n1": quRef("ab-kappa", "november", ""),
			"r-n2": quRef("ab-rho", "november", ""),
		}),
	}, []string{"ac-alpha"})
	roles := []struct {
		name string
		conn *quConn
	}{
		{"dm", f.dm},
		{"agent", f.tb.dial(f.agTok)},
		{"player", f.tb.dial(f.plTok)},
	}
	for _, role := range roles {
		t.Run(role.name, func(t *testing.T) {
			q, tb := role.conn, f.tb
			quRefused(t, tb, q, quUse("ac-alpha", "ab-kappa", ""), "ac-alpha", "ab-kappa")
			quRefused(t, tb, q, quUse("ac-alpha", "ab-rho", "r-m1"), "ac-alpha", "ab-rho")
			for _, ref := range []string{"", "r-zz", "r-n1"} {
				unheld := quRefused(t, tb, q, quUse("ac-alpha", "ab-rho", ref),
					"ac-alpha", "ab-rho")
				itemFault := quRefused(t, tb, q, quUse("ac-alpha", "ab-papa", ref))
				if unheld == strings.ReplaceAll(itemFault, "ab-papa", "ab-rho") {
					t.Errorf("through %q the unheld use is answered as an item: %q", ref, unheld)
				}
			}
			quUsed(t, tb, q, quUse("ac-alpha", "ab-lambda", ""), "ac-alpha", 2)
			quUsed(t, tb, q, quUse("ac-alpha", "ab-papa", "r-m1"), "ac-alpha", 2)
		})
	}
	quUsed(t, f.tb, f.dm, quUse("ac-bravo", "ab-kappa", ""), "ac-bravo", 1)
}

// VTT-1103: a reference holds an ability only in a place that holds abilities.
func TestQAURAReferenceOutsideAPlaceHoldingAbilitiesHoldsNoAbility(t *testing.T) {
	f := quSetUp(t, []*vttv1.Actor{
		quPartyMember("ac-india", []string{"ab-kappa", "ab-mu"}, map[string]*vttv1.Reference{
			"q-1": quRef("ab-kappa", "mike", ""),
			"q-2": quRef("ab-mu", "nowhere", ""),
			"q-3": quRef("ab-lambda", "november", ""),
		}),
	}, nil, []string{"ac-india"})
	player := f.tb.dial(f.plTok)
	for _, q := range []*quConn{f.dm, player} {
		quRefused(t, f.tb, q, quUse("ac-india", "ab-kappa", ""), "ac-india", "ab-kappa")
		quRefused(t, f.tb, q, quUse("ac-india", "ab-mu", ""), "ac-india", "ab-mu")
		quUsed(t, f.tb, q, quUse("ac-india", "ab-lambda", ""), "ac-india", 2)
	}
}

// VTT-1104, VTT-1090.
func TestQAURAnItemAbilityResolvesThroughEachFittingReference(t *testing.T) {
	f := quSetUp(t, nil, []*vttv1.Actor{
		quPartyMember("ac-alpha", nil, map[string]*vttv1.Reference{
			"n-p": quRef("ab-papa", "november", ""),
		}),
	}, nil)
	tb, dm := f.tb, f.dm
	dm.ok(quAddRef("ac-alpha", "i-c", quRef("foxtrot", "mike", "")))
	dm.ok(quAddRef("ac-alpha", "i-a", quRef("delta", "mike", "")))
	dm.ok(quAddRef("ac-alpha", "i-b", quRef("echo", "mike", "")))
	dm.ok(quAddRef("ac-alpha", "i-d", quRef("echo", "oscar", "")))
	dm.ok(quAddRef("ac-alpha", "i-e", quRef("delta", "kilo", "lima")))

	quUsed(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-b"), "ac-alpha", 2)
	quUsed(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-c"), "ac-alpha", 5)
	for _, ref := range []string{"i-a", "i-d", "i-e", "i-zz", ""} {
		quRefused(t, tb, dm, quUse("ac-alpha", "ab-papa", ref), "ac-alpha", "ab-papa")
	}

	dm.ok(quRemoveRef("ac-alpha", "i-b"))
	quRefused(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-b"), "ac-alpha", "ab-papa")

	dm.ok(quChangeRef("ac-alpha", "i-c", "oscar", ""))
	quRefused(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-c"), "ac-alpha", "ab-papa")
	dm.ok(quAddRef("ac-alpha", "i-f", quRef("foxtrot", "mike", "")))
	quUsed(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-f"), "ac-alpha", 5)
	dm.ok(quChangeRef("ac-alpha", "i-c", "mike", ""))
	quUsed(t, tb, dm, quUse("ac-alpha", "ab-papa", "i-c"), "ac-alpha", 5)
}

// VTT-1105, SPEC-012.
func TestQAURAPlayerReadsTheAbilitiesTheirSheetsHoldByReference(t *testing.T) {
	f := quSetUp(t, []*vttv1.Actor{
		quPartyMember("ac-india", []string{"ab-rho"}, map[string]*vttv1.Reference{
			"q-1": quRef("ab-sigma", "mike", ""),
			"q-3": quRef("ab-mu", "november", ""),
			"q-4": quRef("ab-ghost", "november", ""),
		}),
	}, []*vttv1.Actor{
		quPartyMember("ac-alpha", []string{"ab-kappa"}, map[string]*vttv1.Reference{
			"n-1": quRef("ab-lambda", "november", ""),
			"n-2": quRef("ab-papa", "november", ""),
			"m-1": quRef("delta", "mike", ""),
		}),
		quPartyMember("ac-bravo", nil, map[string]*vttv1.Reference{
			"n-1": quRef("ab-rho", "november", ""),
		}),
	}, []string{"ac-alpha", "ac-india"})
	tb := f.tb
	quSameIDs(t, "player", tb.read(f.plTok), "ab-lambda", "ab-mu", "ab-papa")
	quSameIDs(t, "dm", tb.read(f.dmTok), quEveryAbility...)
	quSameIDs(t, "agent", tb.read(f.agTok), quEveryAbility...)
	quSameIDs(t, "spectator", tb.read(f.spTok))

	f.dm.ok(quAddRef("ac-alpha", "n-3", quRef("ab-kappa", "november", "")))
	quSameIDs(t, "player after an addition", tb.read(f.plTok),
		"ab-kappa", "ab-lambda", "ab-mu", "ab-papa")
	f.dm.ok(quRemoveRef("ac-alpha", "n-1"))
	quSameIDs(t, "player after a removal", tb.read(f.plTok), "ab-kappa", "ab-mu", "ab-papa")
	f.dm.ok(quAddRef("ac-bravo", "n-2", quRef("ab-lambda", "november", "")))
	quSameIDs(t, "player after another's addition", tb.read(f.plTok),
		"ab-kappa", "ab-mu", "ab-papa")
}

func quSameIDs(t *testing.T, who string, got []string, want ...string) {
	t.Helper()
	g := map[string]bool{}
	for _, id := range got {
		g[id] = true
	}
	w := map[string]bool{}
	for _, id := range want {
		w[id] = true
	}
	if !reflect.DeepEqual(g, w) || len(got) != len(want) {
		t.Errorf("%s reads abilities %v; want %v", who, got, want)
	}
}

// SPEC-012: an ability's item and a place that holds abilities.
func TestQAURTheReadSurfaceAnswersAnItemAndAPlaceHoldingAbilitiesToEveryRole(t *testing.T) {
	f := quSetUp(t, nil, []*vttv1.Actor{
		quPartyMember("ac-alpha", nil, map[string]*vttv1.Reference{
			"n-1": quRef("ab-lambda", "november", ""),
			"n-2": quRef("ab-papa", "november", ""),
		}),
	}, []string{"ac-alpha"})
	var places []json.RawMessage
	for _, tok := range []string{f.dmTok, f.agTok, f.plTok, f.spTok} {
		body := f.tb.readRaw(tok)
		places = append(places, body["places"])
		var abilities []map[string]json.RawMessage
		if err := json.Unmarshal(body["abilities"], &abilities); err != nil {
			t.Fatal(err)
		}
		for _, a := range abilities {
			var id string
			_ = json.Unmarshal(a["id"], &id)
			item, has := a["item"]
			switch id {
			case "ab-papa":
				var it map[string]string
				_ = json.Unmarshal(item, &it)
				if !reflect.DeepEqual(it, map[string]string{"place": "mike", "form": "zulu"}) {
					t.Errorf("ab-papa's item is %s", item)
				}
			case "ab-lambda", "ab-kappa", "ab-mu", "ab-sigma":
				if has {
					t.Errorf("%s draws no item and is answered one: %s", id, item)
				}
			}
		}
		var ps []map[string]json.RawMessage
		if err := json.Unmarshal(body["places"], &ps); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range ps {
			switch string(p["key"]) {
			case `"november"`:
				found = true
				if string(p["abilities"]) != "true" || string(p["forms"]) != "[]" {
					t.Errorf("november is answered abilities %s, forms %s", p["abilities"], p["forms"])
				}
			case `"mike"`:
				if string(p["abilities"]) != "false" {
					t.Errorf("mike is answered abilities %q; want false", p["abilities"])
				}
			}
		}
		if !found {
			t.Error("november is not answered")
		}
	}
	for _, p := range places[1:] {
		if string(p) != string(places[0]) {
			t.Errorf("the places differ by role: %s and %s", places[0], p)
		}
	}
}

// VTT-1106.
func TestQAURTheWatchableSetCarriesTheAbilitiesHeldByReference(t *testing.T) {
	f := quSetUp(t, []*vttv1.Actor{
		quPartyMember("ac-india", []string{"ab-mu"}, map[string]*vttv1.Reference{
			"q-1": quRef("ab-kappa", "mike", ""),
			"q-3": quRef("ab-lambda", "november", ""),
		}),
	}, []*vttv1.Actor{
		quPartyMember("ac-alpha", []string{"ab-rho", "ab-papa"}, map[string]*vttv1.Reference{
			"r-a": quRef("ab-mu", "november", ""),
			"r-b": quRef("ab-kappa", "november", ""),
			"r-c": quRef("ab-lambda", "november", ""),
			"r-d": quRef("echo", "mike", ""),
		}),
		quPartyMember("ac-hotel", nil, map[string]*vttv1.Reference{
			"z": quRef("ab-papa", "november", ""),
		}),
		quPartyMember("ac-bravo", []string{"ab-kappa"}, map[string]*vttv1.Reference{
			"r": quRef("ab-lambda", "november", ""),
		}),
		quActor("ac-mono", vttv1.ActorKind_ACTOR_KIND_NON_PARTY, nil,
			map[string]*vttv1.Reference{"r": quRef("ab-mu", "november", "")}, nil),
	}, []string{"ac-alpha", "ac-hotel", "ac-india"})
	player, spectator := f.tb.dial(f.plTok), f.tb.dial(f.spTok)

	quSetIs(t, "player's opening", player.watchUntil(quAny)[0], map[string][]string{
		"ac-alpha": {"ab-kappa", "ab-lambda", "ab-mu"},
		"ac-hotel": {"ab-papa"},
		"ac-india": {"ab-lambda"},
	})
	quSetIs(t, "spectator's opening", spectator.watchUntil(quAny)[0], map[string][]string{
		"ac-alpha": {}, "ac-bravo": {}, "ac-hotel": {}, "ac-india": {},
	})

	f.dm.ok(quAddRef("ac-alpha", "r-0", quRef("ab-papa", "november", "")))
	quSetIs(t, "player's after an addition", player.watchUntil(quAny)[0], map[string][]string{
		"ac-alpha": {"ab-kappa", "ab-lambda", "ab-mu", "ab-papa"},
		"ac-hotel": {"ab-papa"},
		"ac-india": {"ab-lambda"},
	})
	f.dm.ok(quRemoveRef("ac-alpha", "r-b"))
	quSetIs(t, "player's after a removal", player.watchUntil(quAny)[0], map[string][]string{
		"ac-alpha": {"ab-lambda", "ab-mu", "ab-papa"},
		"ac-hotel": {"ab-papa"},
		"ac-india": {"ab-lambda"},
	})

	f.dm.ok(quAddRef("ac-bravo", "r-2", quRef("ab-mu", "november", "")))
	f.dm.ok(quAddRef("ac-mono", "r-2", quRef("ab-kappa", "november", "")))
	f.dm.ok(quAddActor(quPartyMember("ac-juliet", nil, map[string]*vttv1.Reference{
		"j": quRef("ab-kappa", "november", ""),
	})))
	f.dm.ok(quGrant("ac-juliet", f.plID))
	sets := player.watchUntil(quHolds("ac-juliet"))
	if len(sets) != 1 {
		t.Errorf("the player was sent %d sets for one grant: %v", len(sets), sets)
	}
	quSetIs(t, "player's after a grant", sets[len(sets)-1], map[string][]string{
		"ac-alpha":  {"ab-lambda", "ab-mu", "ab-papa"},
		"ac-hotel":  {"ab-papa"},
		"ac-india":  {"ab-lambda"},
		"ac-juliet": {"ab-kappa"},
	})
	if sets := spectator.watchUntil(quHolds("ac-juliet")); len(sets) != 1 {
		t.Errorf("the spectator was sent %d sets for one new party member: %v", len(sets), sets)
	}
}

func quSetIs(t *testing.T, which string, w *vttv1.WatchableChanged, want map[string][]string) {
	t.Helper()
	if got := quSet(w); !reflect.DeepEqual(got, want) {
		t.Errorf("the %s set is %v; want %v", which, got, want)
	}
}

// VTT-1106: with no ruleset served a set carries no ability.
func TestQAURTheWatchableSetCarriesNoAbilityWithNoRulesetServed(t *testing.T) {
	tb := quOpen(t, t.TempDir(), nil, nil)
	t.Cleanup(tb.close)
	dmTok, _ := tb.invite("Dana", identity.RoleDM)
	plTok, plID := tb.invite("Pell", identity.RoleSpectator)
	dm := tb.dial(dmTok)
	dm.ok(quAddActor(quPartyMember("ac-alpha", []string{"ab-kappa"},
		map[string]*vttv1.Reference{"r-a": quRef("ab-mu", "november", "")})))
	dm.ok(quGrant("ac-alpha", plID))
	player := tb.dial(plTok)
	quSetIs(t, "player's opening", player.watchUntil(quAny)[0],
		map[string][]string{"ac-alpha": {}})

	dm.ok(quAddRef("ac-alpha", "r-b", quRef("ab-lambda", "november", "")))
	dm.ok(quAddActor(quPartyMember("ac-juliet", []string{"ab-mu"},
		map[string]*vttv1.Reference{"j": quRef("ab-kappa", "november", "")})))
	dm.ok(quGrant("ac-juliet", plID))
	sets := player.watchUntil(quHolds("ac-juliet"))
	if len(sets) != 1 {
		t.Errorf("the player was sent %d sets for one grant: %v", len(sets), sets)
	}
	quSetIs(t, "player's after a grant", sets[len(sets)-1],
		map[string][]string{"ac-alpha": {}, "ac-juliet": {}})
}

// VTT-1107.
func TestQAURACatalogueReferenceCommandSendsNoWatchableSet(t *testing.T) {
	f := quSetUp(t, nil, []*vttv1.Actor{
		quPartyMember("ac-alpha", nil, map[string]*vttv1.Reference{
			"r-a": quRef("ab-mu", "november", ""),
			"i-1": quRef("echo", "mike", ""),
		}),
		quPartyMember("ac-bravo", nil, map[string]*vttv1.Reference{
			"i-1": quRef("delta", "mike", ""),
		}),
	}, []string{"ac-alpha"})
	player, spectator := f.tb.dial(f.plTok), f.tb.dial(f.spTok)
	player.watchUntil(quAny)
	spectator.watchUntil(quAny)

	dm := f.dm
	dm.ok(quAddRef("ac-alpha", "i-2", quRef("foxtrot", "mike", "")))
	dm.ok(quChangeRef("ac-alpha", "i-1", "oscar", ""))
	dm.ok(quChangeRef("ac-alpha", "i-2", "mike", ""))
	dm.ok(quRemoveRef("ac-alpha", "i-2"))
	dm.ok(quAddRef("ac-bravo", "i-2", quRef("echo", "oscar", "")))
	dm.ok(quChangeRef("ac-bravo", "i-1", "kilo", "lima"))
	dm.ok(quRemoveRef("ac-bravo", "i-2"))

	dm.ok(quAddActor(quPartyMember("ac-juliet", nil, nil)))
	dm.ok(quGrant("ac-juliet", f.plID))
	sets := player.watchUntil(quHolds("ac-juliet"))
	if len(sets) != 1 {
		t.Errorf("the player was sent %d sets; want only the grant's: %v", len(sets), sets)
	}
	quSetIs(t, "player's after a grant", sets[len(sets)-1], map[string][]string{
		"ac-alpha": {"ab-mu"}, "ac-juliet": {},
	})
	if sets := spectator.watchUntil(quHolds("ac-juliet")); len(sets) != 1 {
		t.Errorf("the spectator was sent %d sets; want only the addition's: %v", len(sets), sets)
	}
}

// VTT-1110.
func TestQAURALimitedAbilityHeldWithoutItsResourceIsRefused(t *testing.T) {
	f := quSetUp(t, []*vttv1.Actor{
		quPartyMember("ac-kilo", nil, map[string]*vttv1.Reference{
			"n": quRef("ab-sigma", "november", ""),
		}),
		quActor("ac-lima", vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, nil,
			map[string]*vttv1.Reference{"n": quRef("ab-sigma", "november", "")},
			map[string]*vttv1.Resource{"tango": {Current: 2, Max: 2}}),
	}, nil, []string{"ac-kilo"})
	player := f.tb.dial(f.plTok)
	for _, q := range []*quConn{f.dm, player} {
		quRefused(t, f.tb, q, quUse("ac-kilo", "ab-sigma", ""), "ac-kilo", "tango", "ab-sigma")
	}
	quUsed(t, f.tb, f.dm, quUse("ac-lima", "ab-sigma", ""), "ac-lima", 4)
	if got := f.tb.camp.State().Actors["ac-lima"].GetResources()["tango"].GetCurrent(); got != 1 {
		t.Errorf("ac-lima's tango is %d after one use; want 1", got)
	}
}
