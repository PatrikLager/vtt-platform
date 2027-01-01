package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qadr8Wait  = 10 * time.Second
	qadr8Place = "whiskey_place"
	qadr8PM    = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	qadr8NP    = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
)

// Keep zulu before victor and whiskey before foxtrot: each reads the later one.
const qadr8Manifest = `{
  "id": "qa-derived", "name": "QA Derived", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "A number."},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "A number."},
    {"key": "echo", "type": "number", "name": "Echo", "description": "An entry's."},
    {"key": "quebec", "type": "resource", "name": "Quebec", "description": "Pool."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "A pool."},
    {"key": "zulu", "type": "derived", "name": "Zulu", "description": "A QA sum.",
     "parts": [
       {"name": "twice", "expression": "@victor  * 2"},
       {"name": "plain", "expression": "@alfa"}]},
    {"key": "victor", "type": "derived", "name": "Victor", "description": "A sum.",
     "parts": [
       {"name": "mike", "expression": "sum( whiskey_place ,  echo )"},
       {"name": "echo", "expression": "#quebec"},
       {"name": "uniform", "expression": "  @alfa+ ( @bravo *  2 )"},
       {"name": "foxtrot", "expression": "^quebec  -  1"}]},
    {"key": "mike", "type": "derived", "name": "Mike", "description": "A QA sum.",
     "parts": [
       {"name": "up", "expression": "@alfa"},
       {"name": "down", "expression": "0 - @bravo * 2"}]},
    {"key": "uniform", "type": "derived", "name": "Uniform", "description": "A top.",
     "parts": [{"name": "top", "expression": "^tango"}]},
    {"key": "whiskey", "type": "derived", "name": "Whiskey", "description": "Next.",
     "parts": [{"name": "next", "expression": "@foxtrot + 1"}]},
    {"key": "foxtrot", "type": "derived", "name": "Foxtrot", "description": "Split.",
     "parts": [{"name": "split", "expression": "@alfa / @bravo"}]}
  ],
  "forms": [
    {"key": "echo_form", "name": "Echo form", "description": "A QA form.",
     "properties": ["echo"]}],
  "places": [
    {"key": "whiskey_place", "name": "Whiskey place", "description": "QA entries.",
     "forms": ["echo_form"], "copies": true, "others_may_choose": false}]
}`

const qadr8PlainManifest = `{
  "id": "qa-plain", "name": "QA Plain", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "A number."},
    {"key": "quebec", "type": "resource", "name": "Quebec", "description": "Pool."}
  ]
}`

var qadr8Entries = map[string]int{
	"entry-alfa": 7, "entry-bravo": 11, "entry-tango": 20,
}

func qadr8Ruleset(
	t *testing.T, manifest string, entries map[string]int,
) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, body []byte) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("ruleset.json", []byte(manifest))
	write("guide.md", []byte("# QA\n"))
	for _, sub := range []string{"abilities", "conditions"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for id, v := range entries {
		body, err := json.Marshal(map[string]any{
			"id": id, "name": "QA " + id, "description": "A QA entry.",
			"form": "echo_form", "values": map[string]int{"echo": v},
		})
		if err != nil {
			t.Fatal(err)
		}
		write("catalogue/"+id+".json", body)
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

type qadr8Conn struct {
	t  *testing.T
	ws *websocket.Conn
	n  int
}

func (c *qadr8Conn) send(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	c.t.Helper()
	c.n++
	cmd.RequestId = "qadr8-" + string(rune('a'+c.n/26)) + string(rune('a'+c.n%26))
	data, err := protojson.Marshal(cmd)
	if err != nil {
		c.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), qadr8Wait)
	defer cancel()
	if err := c.ws.Write(ctx, websocket.MessageText, data); err != nil {
		c.t.Fatalf("write: %v", err)
	}
	for {
		_, raw, err := c.ws.Read(ctx)
		if err != nil {
			c.t.Fatalf("read: %v", err)
		}
		f := &vttv1.ServerFrame{}
		if err := protojson.Unmarshal(raw, f); err != nil {
			c.t.Fatalf("decode %s: %v", raw, err)
		}
		if r := f.GetResult(); r != nil && r.GetRequestId() == cmd.GetRequestId() {
			return r
		}
	}
}

func (c *qadr8Conn) must(cmd *vttv1.ClientCommand) {
	c.t.Helper()
	if r := c.send(cmd); !r.GetOk() {
		c.t.Fatalf("command refused: %s", r.GetError())
	}
}

// qadr8Table is a gateway with a DM, an agent, two players-to-be and a
// spectator; a participant becomes a player by a grant.
type qadr8Table struct {
	base                           string
	dm                             *qadr8Conn
	dmTok, agTok, pTok, qTok, sTok string
	pID, qID                       string
}

func qadr8Serve(t *testing.T, rs *rules.Ruleset) *qadr8Table {
	t.Helper()
	dir := t.TempDir()
	camp, err := campaign.Open(filepath.Join(dir, "camp"))
	if err != nil {
		t.Fatal(err)
	}
	holdSeedTeam(t, camp)
	ids, err := identity.Open(filepath.Join(dir, "ids.db"))
	if err != nil {
		_ = camp.Close()
		t.Fatal(err)
	}
	srv := gateway.New(camp, ids)
	if rs != nil {
		srv = srv.WithRuleset(rs)
	}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		hs.CloseClientConnections()
		hs.Close()
		_ = ids.Close()
		_ = camp.Close()
	})
	tb := &qadr8Table{base: hs.URL}
	invite := func(name string, role identity.Role) (string, string) {
		tok, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatal(err)
		}
		return tok, id
	}
	tb.dmTok, _ = invite("Dee", identity.RoleDM)
	tb.agTok, _ = invite("Ada", identity.RoleAgent)
	tb.pTok, tb.pID = invite("Pia", identity.RoleSpectator)
	tb.qTok, tb.qID = invite("Quin", identity.RoleSpectator)
	tb.sTok, _ = invite("Sami", identity.RoleSpectator)
	ctx, cancel := context.WithTimeout(context.Background(), qadr8Wait)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws?token=" +
		url.QueryEscape(tb.dmTok) + "&after=0"
	ws, resp, err := websocket.Dial(ctx, wsURL, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	ws.SetReadLimit(1 << 22)
	t.Cleanup(func() { _ = ws.Close(websocket.StatusNormalClosure, "") })
	tb.dm = &qadr8Conn{t: t, ws: ws}
	return tb
}

func (tb *qadr8Table) get(t *testing.T, token, path string) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), qadr8Wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tb.base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

func (tb *qadr8Table) derived(t *testing.T, token, actor string) (int, []byte) {
	t.Helper()
	return tb.get(t, token, "/api/derived?actor="+url.QueryEscape(actor))
}

type qadr8Sheet struct {
	id    string
	kind  vttv1.ActorKind
	attrs map[string]int32
	pools map[string]*vttv1.Resource
	refs  map[string]string
}

func (tb *qadr8Table) add(t *testing.T, s qadr8Sheet) {
	t.Helper()
	refs := map[string]*vttv1.Reference{}
	for id, entry := range s.refs {
		refs[id] = &vttv1.Reference{EntryId: entry, Place: qadr8Place}
	}
	kind := s.kind
	if kind == vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED {
		kind = qadr8NP
	}
	tb.dm.must(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
		AddActor: &vttv1.AddActor{Actor: &vttv1.Actor{
			ActorId: s.id, Name: "QA " + s.id, Kind: kind, TeamId: seedTeam,
			Attributes: s.attrs, Resources: s.pools, References: refs,
		}},
	}})
}

func (tb *qadr8Table) grant(t *testing.T, actor, participant string) {
	t.Helper()
	tb.dm.must(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{
		GrantActorControl: &vttv1.GrantActorControl{
			ActorId: actor, ParticipantId: participant, Kind: qadr8PM,
		},
	}})
}

func qadr8Pool(current, top int32) *vttv1.Resource {
	return &vttv1.Resource{Current: current, Max: top}
}

func qadr8Full(id string) qadr8Sheet {
	return qadr8Sheet{
		id:    id,
		attrs: map[string]int32{"alfa": 8, "bravo": 4},
		pools: map[string]*vttv1.Resource{
			"quebec": qadr8Pool(5, 9), "tango": qadr8Pool(2, 6),
		},
		refs: map[string]string{"r1": "entry-alfa", "r2": "entry-bravo"},
	}
}

type qadr8Obj = map[string]json.RawMessage

type qadr8Part struct {
	name  string
	value int
}

// qadr8Want is one derived value: a total and parts, or absent with what the
// raw object must carry.
type qadr8Want struct {
	key       string
	total     int
	parts     []qadr8Part
	absent    bool
	missing   string
	noMaximum bool
	fault     bool
}

func qadr8Raw(t *testing.T, body []byte) (string, []map[string]json.RawMessage) {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatalf("body is not a JSON object: %v\n%s", err, body)
	}
	var actor string
	if err := json.Unmarshal(top["actor"], &actor); err != nil {
		t.Fatalf("no actor string in %s", body)
	}
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(top["derived"], &list); err != nil {
		t.Fatalf("derived is not a list of objects: %v\n%s", err, body)
	}
	if list == nil {
		t.Fatalf("derived is absent or null in %s", body)
	}
	return actor, list
}

func qadr8Str(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("%s is not a string", raw)
	}
	return s
}

func qadr8Check(t *testing.T, label, actor string, body []byte, want []qadr8Want) {
	t.Helper()
	gotActor, list := qadr8Raw(t, body)
	if gotActor != actor {
		t.Errorf("%s: actor = %q, want %q", label, gotActor, actor)
	}
	if len(list) != len(want) {
		t.Fatalf("%s: %d derived values, want %d:\n%s", label, len(list),
			len(want), body)
	}
	for i, w := range want {
		obj := list[i]
		if key := qadr8Str(t, obj["key"]); key != w.key {
			t.Errorf("%s: derived[%d] is %q, want %q", label, i, key, w.key)
			continue
		}
		if w.absent {
			qadr8CheckAbsent(t, label, obj, w)
			continue
		}
		qadr8CheckTotal(t, label, obj, w)
	}
}

func qadr8CheckTotal(
	t *testing.T, label string, obj qadr8Obj, w qadr8Want,
) {
	t.Helper()
	rawTotal, ok := obj["total"]
	if !ok {
		t.Errorf("%s: %s has no total: %v", label, w.key, qadr8Show(obj))
		return
	}
	var total int
	if err := json.Unmarshal(rawTotal, &total); err != nil || total != w.total {
		t.Errorf("%s: %s total = %s, want %d", label, w.key, rawTotal, w.total)
	}
	var parts []map[string]json.RawMessage
	if err := json.Unmarshal(obj["parts"], &parts); err != nil {
		t.Errorf("%s: %s parts = %s", label, w.key, obj["parts"])
		return
	}
	if len(parts) != len(w.parts) {
		t.Errorf("%s: %s has %d parts, want %d", label, w.key, len(parts),
			len(w.parts))
		return
	}
	for j, wp := range w.parts {
		rawValue, held := parts[j]["value"]
		var value int
		if !held || json.Unmarshal(rawValue, &value) != nil {
			t.Errorf("%s: %s part %d carries no value: %v", label, w.key, j,
				qadr8Show(parts[j]))
			continue
		}
		name := qadr8Str(t, parts[j]["name"])
		if name != wp.name || value != wp.value {
			t.Errorf("%s: %s part %d = %s %d, want %s %d", label, w.key, j,
				name, value, wp.name, wp.value)
		}
	}
	for _, k := range []string{"why", "missing", "noMaximum", "fault"} {
		if _, has := obj[k]; has {
			t.Errorf("%s: %s has a total and %q: %v", label, w.key, k,
				qadr8Show(obj))
		}
	}
}

func qadr8CheckAbsent(
	t *testing.T, label string, obj qadr8Obj, w qadr8Want,
) {
	t.Helper()
	for _, k := range []string{"total", "parts"} {
		if _, has := obj[k]; has {
			t.Errorf("%s: absent %s carries %q: %v", label, w.key, k, qadr8Show(obj))
		}
	}
	if why, has := obj["why"]; !has || strings.TrimSpace(qadr8Str(t, why)) == "" {
		t.Errorf("%s: absent %s carries no why: %v", label, w.key, qadr8Show(obj))
	}
	if w.missing != "" {
		if got, has := obj["missing"]; !has || qadr8Str(t, got) != w.missing {
			t.Errorf("%s: %s missing = %s, want %q", label, w.key, got, w.missing)
		}
	}
	rawNoMax, hasNoMax := obj["noMaximum"]
	if w.noMaximum && string(rawNoMax) != "true" {
		t.Errorf("%s: %s noMaximum = %q, want true", label, w.key, rawNoMax)
	}
	if !w.noMaximum && hasNoMax && string(rawNoMax) != "false" {
		t.Errorf("%s: %s noMaximum = %s, want none", label, w.key, rawNoMax)
	}
	if w.fault {
		got, has := obj["fault"]
		if !has || strings.TrimSpace(qadr8Str(t, got)) == "" {
			t.Errorf("%s: %s carries no fault: %v", label, w.key, qadr8Show(obj))
		}
	}
	_, hasMissing := obj["missing"]
	_, hasFault := obj["fault"]
	if !hasMissing && !hasFault {
		t.Errorf("%s: absent %s carries neither missing nor fault: %v", label,
			w.key, qadr8Show(obj))
	}
}

func qadr8Show(obj map[string]json.RawMessage) string {
	out, _ := json.Marshal(obj)
	return string(out)
}

func qadr8OK(t *testing.T, label string, status int, body []byte) {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("%s: status %d: %s", label, status, body)
	}
}

func qadr8WantFull() []qadr8Want {
	return []qadr8Want{
		{key: "zulu", total: 102, parts: []qadr8Part{{"twice", 94}, {"plain", 8}}},
		{key: "victor", total: 47, parts: []qadr8Part{
			{"mike", 18}, {"echo", 5}, {"uniform", 16}, {"foxtrot", 8}}},
		{key: "mike", total: 0, parts: []qadr8Part{{"up", 8}, {"down", -8}}},
		{key: "uniform", total: 6, parts: []qadr8Part{{"top", 6}}},
		{key: "whiskey", total: 3, parts: []qadr8Part{{"next", 3}}},
		{key: "foxtrot", total: 2, parts: []qadr8Part{{"split", 2}}},
	}
}

type qadr8Property struct {
	Key  string
	Type string
}

type qadr8PartText struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// VTT-1190
func TestQADR8TheRulesetRouteAnswersADerivedPropertysPartsAsWritten(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	tb.add(t, qadr8Sheet{id: "pm-one", kind: qadr8PM})
	tb.grant(t, "pm-one", tb.pID)
	want := map[string][]qadr8PartText{
		"zulu": {{"twice", "@victor  * 2"}, {"plain", "@alfa"}},
		"victor": {
			{"mike", "sum( whiskey_place ,  echo )"},
			{"echo", "#quebec"},
			{"uniform", "  @alfa+ ( @bravo *  2 )"},
			{"foxtrot", "^quebec  -  1"},
		},
		"mike":    {{"up", "@alfa"}, {"down", "0 - @bravo * 2"}},
		"uniform": {{"top", "^tango"}},
		"whiskey": {{"next", "@foxtrot + 1"}},
		"foxtrot": {{"split", "@alfa / @bravo"}},
	}
	wantTypes := []qadr8Property{
		{Key: "alfa", Type: "number"}, {Key: "bravo", Type: "number"},
		{Key: "echo", Type: "number"}, {Key: "quebec", Type: "resource"},
		{Key: "tango", Type: "resource"}, {Key: "zulu", Type: "derived"},
		{Key: "victor", Type: "derived"}, {Key: "mike", Type: "derived"},
		{Key: "uniform", Type: "derived"}, {Key: "whiskey", Type: "derived"},
		{Key: "foxtrot", Type: "derived"},
	}
	readers := []struct{ role, tok string }{
		{"dm", tb.dmTok}, {"agent", tb.agTok}, {"player", tb.pTok},
		{"spectator", tb.sTok},
	}
	for i, r := range readers {
		status, body := tb.get(t, r.tok, "/api/ruleset")
		qadr8OK(t, r.role, status, body)
		if i == 0 {
			t.Logf("/api/ruleset as %s: %s", r.role, body)
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(body, &top); err != nil {
			t.Fatalf("%s: %v", r.role, err)
		}
		var props []map[string]json.RawMessage
		if err := json.Unmarshal(top["properties"], &props); err != nil {
			t.Fatalf("%s: properties: %v", r.role, err)
		}
		if len(props) != len(wantTypes) {
			t.Fatalf("%s: %d properties, want %d", r.role, len(props),
				len(wantTypes))
		}
		for j, w := range wantTypes {
			key, typ := qadr8Str(t, props[j]["key"]), qadr8Str(t, props[j]["type"])
			if key != w.Key || typ != w.Type {
				t.Errorf("%s: properties[%d] = %s %s, want %s %s", r.role, j,
					key, typ, w.Key, w.Type)
				continue
			}
			rawParts, has := props[j]["parts"]
			if w.Type != "derived" {
				if has {
					t.Errorf("%s: %s %s carries parts: %s", r.role, typ, key,
						rawParts)
				}
				continue
			}
			var parts []qadr8PartText
			if err := json.Unmarshal(rawParts, &parts); err != nil {
				t.Errorf("%s: %s parts = %s", r.role, key, rawParts)
				continue
			}
			if len(parts) != len(want[key]) {
				t.Errorf("%s: %s parts = %s", r.role, key, rawParts)
				continue
			}
			for k, wp := range want[key] {
				if parts[k] != wp {
					t.Errorf("%s: %s part %d = %q, want %q", r.role, key, k,
						parts[k], wp)
				}
			}
		}
		if n := bytes.Count(top["properties"], []byte(`"parts"`)); n != 6 {
			t.Errorf("%s: properties hold %d parts keys, want 6", r.role, n)
		}
	}
}

// VTT-1190
func TestQADR8ARulesetWithNoDerivedPropertyAnswersNoPartsKey(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8PlainManifest, nil))
	status, body := tb.get(t, tb.dmTok, "/api/ruleset")
	qadr8OK(t, "dm", status, body)
	if bytes.Contains(body, []byte(`"parts"`)) {
		t.Errorf("a ruleset of a number and a resource answers parts: %s", body)
	}
}

// VTT-1191
func TestQADR8EachDerivedValueIsItsPartsSummedInDeclaredOrder(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	tb.add(t, qadr8Full("actor-full"))
	tb.add(t, qadr8Sheet{
		id:    "actor-other",
		attrs: map[string]int32{"alfa": 5, "bravo": 1},
		pools: map[string]*vttv1.Resource{
			"quebec": qadr8Pool(2, 3), "tango": qadr8Pool(0, 10),
		},
		refs: map[string]string{"only": "entry-tango"},
	})
	status, body := tb.derived(t, tb.dmTok, "actor-full")
	qadr8OK(t, "actor-full", status, body)
	t.Logf("actor-full: %s", body)
	qadr8Check(t, "actor-full", "actor-full", body, qadr8WantFull())
	if !bytes.Contains(body, []byte(`"total":0`)) {
		t.Errorf("a total of zero is not written as \"total\":0: %s", body)
	}

	status, body = tb.derived(t, tb.dmTok, "actor-other")
	qadr8OK(t, "actor-other", status, body)
	t.Logf("actor-other: %s", body)
	qadr8Check(t, "actor-other", "actor-other", body, []qadr8Want{
		{key: "zulu", total: 67, parts: []qadr8Part{{"twice", 62}, {"plain", 5}}},
		{key: "victor", total: 31, parts: []qadr8Part{
			{"mike", 20}, {"echo", 2}, {"uniform", 7}, {"foxtrot", 2}}},
		{key: "mike", total: 3, parts: []qadr8Part{{"up", 5}, {"down", -2}}},
		{key: "uniform", total: 10, parts: []qadr8Part{{"top", 10}}},
		{key: "whiskey", total: 6, parts: []qadr8Part{{"next", 6}}},
		{key: "foxtrot", total: 5, parts: []qadr8Part{{"split", 5}}},
	})
	if bytes.Contains(body, []byte(`"total":0`)) {
		t.Errorf("no total of actor-other is zero: %s", body)
	}
}

// VTT-1191
func TestQADR8OneInputChangedMovesOnlyTheTotalsThatReadIt(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	spent := qadr8Full("actor-spent")
	spent.pools["quebec"] = qadr8Pool(1, 9)
	tb.add(t, spent)
	status, body := tb.derived(t, tb.dmTok, "actor-spent")
	qadr8OK(t, "actor-spent", status, body)
	want := qadr8WantFull()
	want[0] = qadr8Want{key: "zulu", total: 94,
		parts: []qadr8Part{{"twice", 86}, {"plain", 8}}}
	want[1] = qadr8Want{key: "victor", total: 43, parts: []qadr8Part{
		{"mike", 18}, {"echo", 1}, {"uniform", 16}, {"foxtrot", 8}}}
	qadr8Check(t, "actor-spent", "actor-spent", body, want)
}

// VTT-1191
func TestQADR8AnAbsentValueCarriesNoTotalAndNoPartsKey(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	full := qadr8WantFull()
	bare := func(id string) qadr8Sheet {
		s := qadr8Full(id)
		s.refs = nil
		return s
	}
	victorBare := qadr8Want{key: "victor", total: 29, parts: []qadr8Part{
		{"mike", 0}, {"echo", 5}, {"uniform", 16}, {"foxtrot", 8}}}
	zuluBare := qadr8Want{key: "zulu", total: 66,
		parts: []qadr8Part{{"twice", 58}, {"plain", 8}}}

	noNumber := bare("no-number")
	delete(noNumber.attrs, "alfa")
	noDivisor := bare("no-divisor")
	delete(noDivisor.attrs, "bravo")
	noTop := bare("no-top")
	noTop.pools["tango"] = qadr8Pool(2, 0)
	noPool := bare("no-pool")
	delete(noPool.pools, "tango")
	noCurrent := bare("no-current")
	delete(noCurrent.pools, "quebec")
	zeroDivisor := bare("zero-divisor")
	zeroDivisor.attrs["bravo"] = 0

	cases := []struct {
		sheet qadr8Sheet
		want  []qadr8Want
	}{
		{bare("control"), []qadr8Want{zuluBare, victorBare, full[2], full[3],
			full[4], full[5]}},
		{noNumber, []qadr8Want{
			{key: "zulu", absent: true, missing: "alfa"},
			{key: "victor", absent: true, missing: "alfa"},
			{key: "mike", absent: true, missing: "alfa"},
			full[3],
			{key: "whiskey", absent: true, missing: "alfa"},
			{key: "foxtrot", absent: true, missing: "alfa"},
		}},
		{noDivisor, []qadr8Want{
			{key: "zulu", absent: true, missing: "bravo"},
			{key: "victor", absent: true, missing: "bravo"},
			{key: "mike", absent: true, missing: "bravo"},
			full[3],
			{key: "whiskey", absent: true, missing: "bravo"},
			{key: "foxtrot", absent: true, missing: "bravo"},
		}},
		{noTop, []qadr8Want{zuluBare, victorBare, full[2],
			{key: "uniform", absent: true, missing: "tango", noMaximum: true},
			full[4], full[5]}},
		{noPool, []qadr8Want{zuluBare, victorBare, full[2],
			{key: "uniform", absent: true, missing: "tango"},
			full[4], full[5]}},
		{noCurrent, []qadr8Want{
			{key: "zulu", absent: true, missing: "quebec"},
			{key: "victor", absent: true, missing: "quebec"},
			full[2], full[3], full[4], full[5]}},
		{zeroDivisor, []qadr8Want{
			{key: "zulu", total: 50,
				parts: []qadr8Part{{"twice", 42}, {"plain", 8}}},
			{key: "victor", total: 21, parts: []qadr8Part{
				{"mike", 0}, {"echo", 5}, {"uniform", 8}, {"foxtrot", 8}}},
			{key: "mike", total: 8, parts: []qadr8Part{{"up", 8}, {"down", 0}}},
			full[3],
			{key: "whiskey", absent: true, fault: true},
			{key: "foxtrot", absent: true, fault: true},
		}},
	}
	for _, c := range cases {
		tb.add(t, c.sheet)
		status, body := tb.derived(t, tb.dmTok, c.sheet.id)
		qadr8OK(t, c.sheet.id, status, body)
		t.Logf("%s: %s", c.sheet.id, body)
		qadr8Check(t, c.sheet.id, c.sheet.id, body, c.want)
	}
}

func qadr8Totals(t *testing.T, tb *qadr8Table, actor string) (int, int) {
	t.Helper()
	status, body := tb.derived(t, tb.dmTok, actor)
	qadr8OK(t, actor, status, body)
	t.Logf("%s: %s", actor, body)
	_, list := qadr8Raw(t, body)
	read := func(i int, key string) int {
		if len(list) <= i || qadr8Str(t, list[i]["key"]) != key {
			t.Fatalf("derived[%d] is not %s: %s", i, key, body)
		}
		var total int
		if err := json.Unmarshal(list[i]["total"], &total); err != nil {
			t.Fatalf("%s has no total: %s", key, body)
		}
		return total
	}
	return read(0, "zulu"), read(1, "victor")
}

// VTT-1191
func TestQADR8TheNextReadFollowsAReferenceAddedAndRemoved(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	s := qadr8Full("actor-fresh")
	s.refs = map[string]string{"first": "entry-alfa"}
	tb.add(t, s)
	zulu, victor := qadr8Totals(t, tb, "actor-fresh")
	if zulu != 80 || victor != 36 {
		t.Fatalf("before: zulu %d victor %d, want 80 and 36", zulu, victor)
	}
	tb.dm.must(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddReference{
		AddReference: &vttv1.AddReference{
			ActorId: "actor-fresh", ReferenceId: "second",
			Reference: &vttv1.Reference{EntryId: "entry-tango", Place: qadr8Place},
		},
	}})
	zulu, victor = qadr8Totals(t, tb, "actor-fresh")
	if zulu != 120 || victor != 56 {
		t.Fatalf("added: zulu %d victor %d, want 120 and 56", zulu, victor)
	}
	tb.dm.must(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveReference{
		RemoveReference: &vttv1.RemoveReference{
			ActorId: "actor-fresh", ReferenceId: "first",
		},
	}})
	zulu, victor = qadr8Totals(t, tb, "actor-fresh")
	if zulu != 106 || victor != 49 {
		t.Fatalf("removed: zulu %d victor %d, want 106 and 49", zulu, victor)
	}
}

func qadr8Cast(t *testing.T, tb *qadr8Table) {
	t.Helper()
	one, two, beast := qadr8Full("pm-one"), qadr8Full("pm-two"), qadr8Full("beast")
	one.kind, two.kind = qadr8PM, qadr8PM
	tb.add(t, one)
	tb.add(t, two)
	tb.add(t, beast)
	tb.grant(t, "pm-one", tb.pID)
	tb.grant(t, "pm-two", tb.qID)
}

func qadr8Refusals(t *testing.T, tb *qadr8Table, token string) map[string][]byte {
	t.Helper()
	paths := map[string]string{
		"a party member another controls": "/api/derived?actor=pm-two",
		"a creature":                      "/api/derived?actor=beast",
		"an id no actor has":              "/api/derived?actor=no-such-actor",
		"an empty actor":                  "/api/derived?actor=",
		"no actor parameter":              "/api/derived",
	}
	out := map[string][]byte{}
	var status0 int
	var body0 []byte
	for label, path := range paths {
		status, body := tb.get(t, token, path)
		if status == http.StatusOK {
			t.Errorf("%s: answered 200: %s", label, body)
		}
		if body0 == nil {
			status0, body0 = status, body
			t.Logf("%s: %d %q", label, status, body)
		}
		if status != status0 || !bytes.Equal(body, body0) {
			t.Errorf("%s: %d %q differs from %d %q", label, status, body,
				status0, body0)
		}
		out[label] = body
	}
	return out
}

// VTT-1192
func TestQADR8APlayerIsAnsweredOnlyAboutAnActorTheyControl(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	qadr8Cast(t, tb)
	status, body := tb.derived(t, tb.pTok, "pm-one")
	qadr8OK(t, "the player's own party member", status, body)
	qadr8Check(t, "pm-one", "pm-one", body, qadr8WantFull())

	refused := qadr8Refusals(t, tb, tb.pTok)
	for label, b := range refused {
		for _, leak := range []string{"pm-two", "beast", "total", "victor"} {
			if bytes.Contains(b, []byte(leak)) {
				t.Errorf("%s: the refusal holds %q: %s", label, leak, b)
			}
		}
	}

	tb.grant(t, "pm-two", tb.pID)
	status, body = tb.derived(t, tb.pTok, "pm-two")
	qadr8OK(t, "pm-two once the player controls it", status, body)
	qadr8Check(t, "pm-two", "pm-two", body, qadr8WantFull())
	tb.grant(t, "beast", tb.pID)
	status, body = tb.derived(t, tb.pTok, "beast")
	qadr8OK(t, "the creature once the player is given it", status, body)
	qadr8Check(t, "beast", "beast", body, qadr8WantFull())
	status, body = tb.derived(t, tb.pTok, "no-such-actor")
	if status == http.StatusOK {
		t.Errorf("an id no actor has is answered 200: %s", body)
	}
}

// VTT-1192
func TestQADR8AControlRevokedEndsThePlayersRead(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	qadr8Cast(t, tb)
	if status, body := tb.derived(t, tb.pTok, "pm-one"); status != http.StatusOK {
		t.Fatalf("before the revocation: %d %s", status, body)
	}
	tb.dm.must(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_RevokeActorControl{
		RevokeActorControl: &vttv1.RevokeActorControl{
			ActorId: "pm-one", ParticipantId: tb.pID,
		},
	}})
	gone, goneBody := tb.derived(t, tb.pTok, "no-such-actor")
	status, body := tb.derived(t, tb.pTok, "pm-one")
	if status != gone || !bytes.Equal(body, goneBody) {
		t.Errorf("revoked: %d %q, want %d %q", status, body, gone, goneBody)
	}
}

// VTT-1192
func TestQADR8TheDMAndTheAgentAreAnsweredAboutEveryActor(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	qadr8Cast(t, tb)
	readers := []struct{ role, tok string }{{"dm", tb.dmTok}, {"agent", tb.agTok}}
	for _, r := range readers {
		for _, actor := range []string{"pm-one", "pm-two", "beast"} {
			status, body := tb.derived(t, r.tok, actor)
			qadr8OK(t, r.role+" about "+actor, status, body)
			qadr8Check(t, r.role+" about "+actor, actor, body, qadr8WantFull())
		}
		gone, goneBody := tb.derived(t, r.tok, "no-such-actor")
		t.Logf("%s about an id no actor has: %d %q", r.role, gone, goneBody)
		if gone == http.StatusOK {
			t.Errorf("%s: an id no actor has is answered 200: %s", r.role, goneBody)
		}
		bare, bareBody := tb.get(t, r.tok, "/api/derived")
		if bare != gone || !bytes.Equal(bareBody, goneBody) {
			t.Errorf("%s: no actor parameter: %d %q, want %d %q", r.role,
				bare, bareBody, gone, goneBody)
		}
	}
}

// VTT-1192
func TestQADR8ASpectatorIsAnsweredAboutNoActor(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	qadr8Cast(t, tb)
	refused := qadr8Refusals(t, tb, tb.sTok)
	status, body := tb.derived(t, tb.sTok, "pm-one")
	if status == http.StatusOK || !bytes.Equal(body, refused["an id no actor has"]) {
		t.Errorf("a spectator about pm-one: %d %q", status, body)
	}
	player := qadr8Refusals(t, tb, tb.pTok)
	if !bytes.Equal(player["an id no actor has"], refused["an id no actor has"]) {
		t.Errorf("a player's refusal %q is not a spectator's %q",
			player["an id no actor has"], refused["an id no actor has"])
	}
}

// A request with no valid token is refused as unauthorized (no row).
func TestQADR8ARequestWithNoValidTokenIsUnauthorized(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	qadr8Cast(t, tb)
	for _, tok := range []string{"", "qadr8-not-a-token"} {
		for _, path := range []string{
			"/api/derived?actor=pm-one", "/api/derived?actor=no-such-actor",
			"/api/derived",
		} {
			status, body := tb.get(t, tok, path)
			if status != http.StatusUnauthorized {
				t.Errorf("token %q %s: status %d, want 401: %s", tok, path,
					status, body)
			}
			if bytes.Contains(body, []byte("total")) {
				t.Errorf("token %q %s: answered a value: %s", tok, path, body)
			}
		}
	}
}

// VTT-1191
func TestQADR8WithNoDerivedPropertyAnActorIsAnsweredAnEmptyList(t *testing.T) {
	cases := []struct {
		label string
		rs    func(*testing.T) *rules.Ruleset
	}{
		{"no ruleset", func(*testing.T) *rules.Ruleset { return nil }},
		{"no derived property", func(t *testing.T) *rules.Ruleset {
			t.Helper()
			return qadr8Ruleset(t, qadr8PlainManifest, nil)
		}},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			tb := qadr8Serve(t, c.rs(t))
			tb.add(t, qadr8Sheet{id: "pm-one", kind: qadr8PM,
				attrs: map[string]int32{"alfa": 8}})
			tb.add(t, qadr8Sheet{id: "pm-two", kind: qadr8PM})
			tb.grant(t, "pm-one", tb.pID)
			for _, tok := range []string{tb.dmTok, tb.agTok, tb.pTok} {
				status, body := tb.derived(t, tok, "pm-one")
				qadr8OK(t, c.label, status, body)
				t.Logf("%s: %s", c.label, body)
				var top map[string]json.RawMessage
				if err := json.Unmarshal(body, &top); err != nil {
					t.Fatal(err)
				}
				if qadr8Str(t, top["actor"]) != "pm-one" {
					t.Errorf("actor = %s", top["actor"])
				}
				if string(top["derived"]) != "[]" {
					t.Errorf("derived = %q, want []", top["derived"])
				}
			}
			gone, goneBody := tb.derived(t, tb.pTok, "no-such-actor")
			status, body := tb.derived(t, tb.pTok, "pm-two")
			same := status == gone && bytes.Equal(body, goneBody)
			if status == http.StatusOK || !same {
				t.Errorf("an actor the player may not read: %d %q, want %d %q",
					status, body, gone, goneBody)
			}
		})
	}
}

// A sheet never holds a derived value (no row).
func TestQADR8AnActorHoldingADerivedKeyIsRefused(t *testing.T) {
	tb := qadr8Serve(t, qadr8Ruleset(t, qadr8Manifest, qadr8Entries))
	add := func(id string, attrs map[string]int32) *vttv1.CommandResult {
		actor := &vttv1.Actor{
			ActorId: id, Name: "QA", Kind: qadr8NP, Attributes: attrs,
			TeamId: seedTeam,
		}
		return tb.dm.send(&vttv1.ClientCommand{
			Command: &vttv1.ClientCommand_AddActor{
				AddActor: &vttv1.AddActor{Actor: actor},
			},
		})
	}
	if r := add("holds-number", map[string]int32{"alfa": 8}); !r.GetOk() {
		t.Fatalf("the control was refused: %s", r.GetError())
	}
	r := add("holds-derived", map[string]int32{"alfa": 8, "victor": 47})
	t.Logf("refusal: %s", r.GetError())
	if r.GetOk() {
		t.Fatalf("an actor holding the derived key victor was accepted")
	}
	if !strings.Contains(r.GetError(), "victor") {
		t.Errorf("the refusal does not name the key: %s", r.GetError())
	}
	if status, body := tb.derived(t, tb.dmTok, "holds-derived"); status == 200 {
		t.Errorf("the refused actor is answered: %s", body)
	}
}
