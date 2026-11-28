package gateway_test

import (
	"context"
	"fmt"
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
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qarsID      = "qars-set"
	qarsVersion = "2"
	qarsName    = "QARS Set"
)

var qarsFiles = map[string]string{
	"ruleset.json": `{
  "id": "qars-set", "name": "QARS Set", "format_version": "3", "version": "2",
  "properties": [
    {"key": "xray", "type": "number", "name": "Xray", "description": "A number."},
    {"key": "quebec", "type": "resource", "name": "Quebec",
     "description": "Golf and hotel spend it.", "default_max_expr": "5", "thresholds": []},
    {"key": "romeo", "type": "resource", "name": "Romeo",
     "description": "India spends it.", "default_max_expr": "5", "thresholds": []},
    {"key": "tango", "type": "resource", "name": "Tango",
     "description": "No ability spends it.", "default_max_expr": "5", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "A form.", "properties": ["xray"]},
    {"key": "yankee", "name": "Yankee", "description": "A form.", "properties": ["xray"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Copies of both forms.",
     "forms": ["zulu", "yankee"], "copies": true},
    {"key": "kilo", "name": "Kilo", "description": "A yankee once.", "forms": ["yankee"]},
    {"key": "november", "name": "November", "description": "Abilities.", "abilities": true},
    {"key": "quartz", "name": "Quartz", "description": "A zulu in a state.",
     "forms": ["zulu"], "copies": true, "states": ["open", "shut"]}
  ]
}`,
	"guide.md": "# QARS Set\n\nA fixture.\n",
	"atoms/qars-aim.json": `{"id": "qars-aim", "params": [], "provides": ["delivery"],
  "consumes": [], "contributes": [{"kind": "targeting", "range": 0, "max_targets": 1}]}`,
	"abilities/golf.json":   qarsLimited("golf", "quebec"),
	"abilities/hotel.json":  qarsLimited("hotel", "quebec"),
	"abilities/india.json":  qarsLimited("india", "romeo"),
	"abilities/juliet.json": qarsAbility("juliet", `"at_will"`),
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.",
  "form": "zulu", "values": {"xray": 1}}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.",
  "form": "yankee", "values": {"xray": 2}}`,
}

func qarsAbility(id, usage string) string {
	return fmt.Sprintf(`{"id": %q, "name": %q, "usage": %s,
  "compose": [{"atom": "qars-aim", "bind": {}}]}`, id, strings.ToUpper(id[:1])+id[1:], usage)
}

func qarsLimited(id, resource string) string {
	return qarsAbility(id, fmt.Sprintf(`{"limited": {"resource": %q, "cost": 1}}`, resource))
}

func qarsRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range qarsFiles {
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
		t.Fatalf("load fixture ruleset: %v", err)
	}
	return rs
}

type qarsTable struct {
	t   *testing.T
	c   *campaign.Campaign
	ids *identity.DB
	url string
	n   int
}

func qarsOpen(t *testing.T, served bool) *qarsTable {
	t.Helper()
	dir := t.TempDir()
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	s := gateway.New(c, ids)
	if served {
		s = s.WithRuleset(qarsRuleset(t))
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() {
		srv.Close()
		_ = ids.Close()
		_ = c.Close()
	})
	return &qarsTable{t: t, c: c, ids: ids, url: "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}
}

func qarsActor(id string, refs map[string]*vttv1.Reference, res map[string]*vttv1.Resource) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{
			ActorId: id, Name: id, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
			References: refs, Resources: res,
		},
	}}}
}

func qarsNamed(id, version, name string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_RulesetNamed{RulesetNamed: &vttv1.RulesetNamed{
		RulesetId: id, Version: version, Name: name,
	}}}
}

func qarsAlpha() *vttv1.Envelope {
	return qarsActor("alpha", map[string]*vttv1.Reference{
		"oscar":   {EntryId: "golf", Place: "november"},
		"papa":    {EntryId: "hotel", Place: "november"},
		"sierra":  {EntryId: "india", Place: "november"},
		"whiskey": {EntryId: "juliet", Place: "november"},
		"uniform": {EntryId: "echo", Place: "mike"},
		"victor":  {EntryId: "delta", Place: "kilo"},
		"hazel":   {EntryId: "delta", Place: "mike"},
	}, map[string]*vttv1.Resource{
		"quebec": {Current: 3, Max: 5},
		"romeo":  {Current: 2, Max: 4},
		"tango":  {Current: 7},
	})
}

func qarsBravo() *vttv1.Envelope { return qarsActor("bravo", nil, nil) }

func qarsCharlie() *vttv1.Envelope {
	return qarsActor("charlie", map[string]*vttv1.Reference{
		"papa": {EntryId: "hotel", Place: "november"},
	}, map[string]*vttv1.Resource{"quebec": {Current: 3, Max: 5}})
}

func (tb *qarsTable) seed(envs ...*vttv1.Envelope) {
	tb.t.Helper()
	for _, seed := range envs {
		e, _ := proto.Clone(seed).(*vttv1.Envelope)
		tb.n++
		e.EventId = fmt.Sprintf("qars-seed-%d", tb.n)
		e.OccurredAt = timestamppb.Now()
		e.ActorRole = string(identity.RoleDM)
		e.ParticipantId = "qars-seeder"
		if _, err := tb.c.Append(e); err != nil {
			tb.t.Fatalf("seed: %v", err)
		}
	}
}

func (tb *qarsTable) log() []*vttv1.Envelope {
	tb.t.Helper()
	ch, unsub, head, err := tb.c.Subscribe(0, 4096)
	if err != nil {
		tb.t.Fatal(err)
	}
	defer unsub()
	var out []*vttv1.Envelope
	for head > 0 && (len(out) == 0 || out[len(out)-1].GetSequence() < head) {
		select {
		case e, ok := <-ch:
			if !ok {
				tb.t.Fatal("subscription closed")
			}
			out = append(out, e)
		case <-time.After(5 * time.Second):
			tb.t.Fatal("log read timed out")
		}
	}
	return out
}

func (tb *qarsTable) head() int64 {
	l := tb.log()
	if len(l) == 0 {
		return 0
	}
	return l[len(l)-1].GetSequence()
}

func (tb *qarsTable) after(seq int64) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	for _, e := range tb.log() {
		if e.GetSequence() > seq {
			out = append(out, e)
		}
	}
	return out
}

func (tb *qarsTable) sheet(id string) *vttv1.Actor {
	tb.t.Helper()
	a := tb.c.Actors()[id]
	if a == nil {
		tb.t.Fatalf("actor %q not held", id)
	}
	return a
}

type qarsSeat struct {
	t       *testing.T
	id      string
	role    identity.Role
	conn    *websocket.Conn
	mu      sync.Mutex
	results map[string]chan *vttv1.CommandResult
	n       int
}

func (tb *qarsTable) seat(name string, role identity.Role) *qarsSeat {
	tb.t.Helper()
	token, id, err := tb.ids.CreateInvite(name, role)
	if err != nil {
		tb.t.Fatal(err)
	}
	return tb.dial(token, id, role)
}

func (tb *qarsTable) dial(token, id string, role identity.Role) *qarsSeat {
	tb.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, tb.url+"?token="+url.QueryEscape(token), nil)
	if err != nil {
		tb.t.Fatalf("dial: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	conn.SetReadLimit(1 << 22)
	s := &qarsSeat{t: tb.t, id: id, role: role, conn: conn, results: map[string]chan *vttv1.CommandResult{}}
	go s.read()
	tb.t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })
	return s
}

func (s *qarsSeat) read() {
	for {
		_, data, err := s.conn.Read(context.Background())
		if err != nil {
			return
		}
		var f vttv1.ServerFrame
		if protojson.Unmarshal(data, &f) != nil {
			continue
		}
		if r := f.GetResult(); r != nil {
			s.box(r.GetRequestId()) <- r
		}
	}
}

func (s *qarsSeat) box(id string) chan *vttv1.CommandResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.results[id]
	if !ok {
		ch = make(chan *vttv1.CommandResult, 1)
		s.results[id] = ch
	}
	return ch
}

func (s *qarsSeat) send(body string) *vttv1.CommandResult {
	s.t.Helper()
	s.n++
	rid := fmt.Sprintf("%s-%d", s.id, s.n)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	frame := fmt.Sprintf(`{"requestId":%q,%s}`, rid, body)
	if err := s.conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		s.t.Fatalf("write: %v", err)
	}
	select {
	case r := <-s.box(rid):
		return r
	case <-ctx.Done():
		s.t.Fatalf("no result for %s", frame)
	}
	return nil
}

func qarsAdd(actor, ref, entry, place, state, resources string) string {
	b := fmt.Sprintf(`"addReference":{"actorId":%q,"referenceId":%q,"reference":{"entryId":%q,"place":%q`,
		actor, ref, entry, place)
	if state != "" {
		b += fmt.Sprintf(`,"state":%q`, state)
	}
	b += "}"
	if resources != "" {
		b += `,"resources":` + resources
	}
	return b + "}"
}

func qarsRemove(actor, ref string) string {
	return fmt.Sprintf(`"removeReference":{"actorId":%q,"referenceId":%q}`, actor, ref)
}

func qarsChange(actor, ref, place, state string) string {
	b := fmt.Sprintf(`"changeReference":{"actorId":%q,"referenceId":%q,"place":%q`, actor, ref, place)
	if state != "" {
		b += fmt.Sprintf(`,"state":%q`, state)
	}
	return b + "}"
}

func qarsKinds(evs []*vttv1.Envelope) string {
	var ks []string
	for _, e := range evs {
		switch e.GetPayload().(type) {
		case *vttv1.Envelope_ReferenceAdded:
			ks = append(ks, "ReferenceAdded")
		case *vttv1.Envelope_ReferenceRemoved:
			ks = append(ks, "ReferenceRemoved")
		case *vttv1.Envelope_ReferenceChanged:
			ks = append(ks, "ReferenceChanged")
		case *vttv1.Envelope_ResourceAdded:
			ks = append(ks, "ResourceAdded")
		case *vttv1.Envelope_ResourceRemoved:
			ks = append(ks, "ResourceRemoved")
		case *vttv1.Envelope_RulesetNamed:
			ks = append(ks, "RulesetNamed")
		default:
			ks = append(ks, fmt.Sprintf("%T", e.GetPayload()))
		}
	}
	return strings.Join(ks, ",")
}

func (tb *qarsTable) refused(s *qarsSeat, body string, names ...string) string {
	tb.t.Helper()
	before := tb.head()
	r := s.send(body)
	if r.GetOk() {
		tb.t.Errorf("accepted %s, want refused", body)
		return ""
	}
	tb.t.Logf("refused: %s", r.GetError())
	for _, n := range names {
		if !strings.Contains(r.GetError(), n) {
			tb.t.Errorf("refusal %q of %s does not name %q", r.GetError(), body, n)
		}
	}
	if got := tb.after(before); len(got) != 0 {
		tb.t.Errorf("refused %s appended %s", body, qarsKinds(got))
	}
	return r.GetError()
}

func (tb *qarsTable) accepted(s *qarsSeat, body, want string) []*vttv1.Envelope {
	tb.t.Helper()
	before := tb.head()
	r := s.send(body)
	if !r.GetOk() {
		tb.t.Fatalf("refused %s: %s", body, r.GetError())
	}
	evs := tb.after(before)
	if got := qarsKinds(evs); got != want {
		tb.t.Fatalf("%s appended %q, want %q", body, got, want)
	}
	if len(evs) > 0 && r.GetSequence() != evs[0].GetSequence() {
		tb.t.Errorf("result sequence %d, want the batch's first %d", r.GetSequence(), evs[0].GetSequence())
	}
	for _, e := range evs {
		if e.GetParticipantId() != s.id || e.GetActorRole() != string(s.role) {
			tb.t.Errorf("%s stamped %q/%q, want %q/%q", qarsKinds([]*vttv1.Envelope{e}),
				e.GetParticipantId(), e.GetActorRole(), s.id, s.role)
		}
	}
	return evs
}

func qarsWantResource(t *testing.T, a *vttv1.Actor, key string, current, most int32) {
	t.Helper()
	got, ok := a.GetResources()[key]
	if !ok {
		t.Errorf("sheet %q holds no %q", a.GetActorId(), key)
		return
	}
	if got.GetCurrent() != current || got.GetMax() != most {
		t.Errorf("sheet %q holds %q at %d/%d, want %d/%d", a.GetActorId(), key,
			got.GetCurrent(), got.GetMax(), current, most)
	}
}

func qarsWantNoResource(t *testing.T, a *vttv1.Actor, key string) {
	t.Helper()
	if _, ok := a.GetResources()[key]; ok {
		t.Errorf("sheet %q still holds %q", a.GetActorId(), key)
	}
}

var qarsIssuers = []identity.Role{identity.RoleDM, identity.RoleAgent}

// VTT-1126, VTT-1149, VTT-1150, VTT-1135
func TestQARSAnAbilityAddedWithItsResourceAppendsTheReferenceThenTheResource(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsBravo(), qarsActor("dakota", nil, nil))
			s := tb.seat("issuer", role)

			evs := tb.accepted(s, qarsAdd("bravo", "ember", "india", "november", "",
				`{"romeo":{"current":0,"max":4}}`), "ReferenceAdded,ResourceAdded")
			ra := evs[0].GetReferenceAdded()
			wantRef := &vttv1.Reference{EntryId: "india", Place: "november"}
			if ra.GetActorId() != "bravo" || ra.GetReferenceId() != "ember" ||
				!proto.Equal(ra.GetReference(), wantRef) {
				t.Errorf("ReferenceAdded = %v", ra)
			}
			rs := evs[1].GetResourceAdded()
			if rs.GetActorId() != "bravo" || rs.GetResource() != "romeo" ||
				rs.GetValue().GetCurrent() != 0 || rs.GetValue().GetMax() != 4 {
				t.Errorf("ResourceAdded = %v", rs)
			}
			b := tb.sheet("bravo")
			if !proto.Equal(b.GetReferences()["ember"], wantRef) {
				t.Errorf("bravo's ember = %v", b.GetReferences()["ember"])
			}
			qarsWantResource(t, b, "romeo", 0, 4)

			tb.seed(qarsNamed("qars-other", qarsVersion, "QARS Other"))
			evs = tb.accepted(s, qarsAdd("dakota", "fern", "golf", "november", "",
				`{"quebec":{"current":3}}`), "ReferenceAdded,ResourceAdded")
			if got := evs[1].GetResourceAdded(); got.GetResource() != "quebec" ||
				got.GetValue().GetCurrent() != 3 || got.GetValue().GetMax() != 0 {
				t.Errorf("ResourceAdded = %v", got)
			}
			qarsWantResource(t, tb.sheet("dakota"), "quebec", 3, 0)
		})
	}
}

// VTT-1127
func TestQARSALimitedAbilityAddedWithoutItsResourceIsRefused(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsBravo(), qarsCharlie())
			s := tb.seat("issuer", role)
			tb.refused(s, qarsAdd("bravo", "gale", "india", "november", "", ""), "bravo", "india", "romeo")
			tb.refused(s, qarsAdd("charlie", "gale", "india", "november", "", ""), "charlie", "india", "romeo")
		})
	}
}

// VTT-1128
func TestQARSAResourceTheSheetHoldsIsRefusedAndKeepsItsValue(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsCharlie())
			s := tb.seat("issuer", role)
			tb.refused(s, qarsAdd("charlie", "gale", "golf", "november", "",
				`{"quebec":{"current":9,"max":9}}`), "charlie", "quebec")
			qarsWantResource(t, tb.sheet("charlie"), "quebec", 3, 5)
		})
	}
}

// VTT-1129
func TestQARSAKeyTheReferenceDoesNotSpendIsRefused(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsBravo())
			s := tb.seat("issuer", role)
			tb.refused(s, qarsAdd("bravo", "gale", "india", "november", "",
				`{"romeo":{"current":1},"quebec":{"current":1}}`), "bravo", "gale", "quebec")
			tb.refused(s, qarsAdd("bravo", "fern", "juliet", "november", "",
				`{"tango":{"current":1}}`), "bravo", "fern", "tango")
			tb.refused(s, qarsAdd("bravo", "ember", "echo", "mike", "",
				`{"quebec":{"current":1}}`), "bravo", "ember", "quebec")
		})
	}
}

// VTT-1130
func TestQARSWithNoRulesetAnyResourcesAreRefused(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, false)
			tb.seed(qarsBravo())
			s := tb.seat("issuer", role)
			tb.refused(s, qarsAdd("bravo", "gale", "golf", "november", "", `{"quebec":{"current":2}}`))
			tb.refused(s, qarsAdd("bravo", "gale", "echo", "mike", "", `{"tango":{"current":0}}`))
			tb.refused(s, qarsAdd("bravo", "gale", "nonesuch", "pluto", "", `{"romeo":{"current":1}}`))
			if got := tb.sheet("bravo"); len(got.GetReferences()) != 0 || len(got.GetResources()) != 0 {
				t.Errorf("bravo changed: %v", got)
			}
		})
	}
}

// VTT-1131, VTT-1135
func TestQARSAnAdditionCarryingNoResourcesAppendsOneReferenceAdded(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsAlpha(), qarsBravo(), qarsCharlie())
			s := tb.seat("issuer", role)
			tb.accepted(s, qarsAdd("bravo", "basil", "juliet", "november", "", ""), "ReferenceAdded")
			tb.accepted(s, qarsAdd("alpha", "amber", "echo", "mike", "", ""), "ReferenceAdded")
			tb.accepted(s, qarsAdd("charlie", "cedar", "golf", "november", "", ""), "ReferenceAdded")
			qarsWantResource(t, tb.sheet("charlie"), "quebec", 3, 5)

			none := qarsOpen(t, false)
			none.seed(qarsBravo())
			ns := none.seat("issuer", role)
			none.accepted(ns, qarsAdd("bravo", "basil", "india", "november", "", ""), "ReferenceAdded")
			qarsWantNoResource(t, none.sheet("bravo"), "romeo")
		})
	}
}

// VTT-1131
func TestQARSAnAdditionTheFoldOrTheFitRefusesReachesItsIssuer(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsAlpha(), qarsBravo())
			s := tb.seat("issuer", role)
			tb.refused(s, qarsAdd("ghost", "gale", "juliet", "november", "", ""), "ghost")
			tb.refused(s, qarsAdd("alpha", "uniform", "echo", "mike", "", ""), "alpha", "uniform")
			tb.refused(s, `"addReference":{"actorId":"bravo","referenceId":"gale"}`)
			tb.refused(s, qarsAdd("bravo", "gale", "golf", "mike", "", ""), "bravo", "gale")
			tb.refused(s, qarsAdd("bravo", "gale", "echo", "kilo", "", ""), "bravo", "gale")
			tb.refused(s, qarsAdd("alpha", "gale", "delta", "kilo", "", ""), "alpha", "gale", "victor")
			tb.refused(s, qarsAdd("ghost", "gale", "golf", "november", "", `{"quebec":{"current":1}}`), "ghost")
			tb.seed(qarsActor("dakota", map[string]*vttv1.Reference{
				"ember": {EntryId: "echo", Place: "mike"},
			}, nil))
			tb.refused(s, qarsAdd("dakota", "ember", "india", "november", "", `{"romeo":{"current":1}}`),
				"dakota", "ember")
			qarsWantNoResource(t, tb.sheet("dakota"), "romeo")

			none := qarsOpen(t, false)
			none.seed(qarsBravo())
			ns := none.seat("issuer", role)
			none.refused(ns, `"addReference":{"actorId":"bravo","referenceId":"gale"}`)
			none.refused(ns, qarsAdd("ghost", "gale", "juliet", "november", "", ""), "ghost")
		})
	}
}

// VTT-1147
func TestQARSTheAdditionRefusalsComeInTheirOrder(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsAlpha(), qarsBravo(), qarsCharlie())
	s := tb.seat("dm", identity.RoleDM)
	as := func(e, from, to string) string { return strings.ReplaceAll(e, from, to) }

	t.Run("a reference that does not fit before a second one to its entry", func(t *testing.T) {
		alone := tb.refused(s, qarsAdd("bravo", "gale", "delta", "kilo", "lima", ""))
		copied := tb.refused(s, qarsAdd("alpha", "gale", "delta", "kilo", "", ""))
		got := tb.refused(s, qarsAdd("alpha", "gale", "delta", "kilo", "lima", ""))
		if got != as(alone, "bravo", "alpha") || got == copied {
			t.Errorf("got %q, want the fit refusal %q", got, as(alone, "bravo", "alpha"))
		}
	})
	t.Run("a second reference to an entry before a key it does not spend", func(t *testing.T) {
		copied := tb.refused(s, qarsAdd("alpha", "gale", "delta", "kilo", "", ""))
		got := tb.refused(s, qarsAdd("alpha", "gale", "delta", "kilo", "", `{"quebec":{"current":1}}`))
		if got != copied {
			t.Errorf("got %q, want the copies refusal %q", got, copied)
		}
	})
	t.Run("a second reference to an ability before a key it does not spend", func(t *testing.T) {
		copied := tb.refused(s, qarsAdd("alpha", "gale", "golf", "november", "", ""))
		got := tb.refused(s, qarsAdd("alpha", "gale", "golf", "november", "", `{"romeo":{"current":1}}`))
		if got != copied {
			t.Errorf("got %q, want the copies refusal %q", got, copied)
		}
	})
	body := qarsAdd("%s", "gale", "india", "november", "", `{"romeo":{"current":1,"max":4},"quebec":{"current":1}}`)
	unspent := tb.refused(s, fmt.Sprintf(body, "bravo"), "bravo", "gale", "quebec")
	t.Run("a key it does not spend before a resource the sheet holds", func(t *testing.T) {
		got := tb.refused(s, fmt.Sprintf(body, "charlie"))
		if got != as(unspent, "bravo", "charlie") {
			t.Errorf("got %q, want the unspent-key refusal %q", got, as(unspent, "bravo", "charlie"))
		}
		qarsWantResource(t, tb.sheet("charlie"), "quebec", 3, 5)
	})
	t.Run("a key it does not spend before its resource carried with no value", func(t *testing.T) {
		got := tb.refused(s, qarsAdd("bravo", "gale", "india", "november", "", `{"quebec":{"current":1}}`))
		if got != unspent {
			t.Errorf("got %q, want the unspent-key refusal %q", got, unspent)
		}
	})
	t.Run("its resource carried with no value before an actor the campaign does not hold", func(t *testing.T) {
		got := tb.refused(s, qarsAdd("ghost", "gale", "golf", "november", "", ""), "ghost")
		if !strings.Contains(got, `reference_added names unknown actor "ghost"`) {
			t.Errorf("got %q, want the fold's refusal of an unknown actor", got)
		}
	})
	t.Run("a key it does not spend before an actor the campaign does not hold", func(t *testing.T) {
		alone := tb.refused(s, qarsAdd("charlie", "gale", "golf", "november", "", `{"romeo":{"current":1}}`))
		got := tb.refused(s, qarsAdd("ghost", "gale", "golf", "november", "", `{"romeo":{"current":1}}`))
		if got != as(alone, "charlie", "ghost") {
			t.Errorf("got %q, want the unspent-key refusal %q", got, as(alone, "charlie", "ghost"))
		}
	})
}

// VTT-1132, VTT-1133, VTT-1149, VTT-1150
func TestQARSRemovingAnAbilityTakesTheResourceNoOtherHeldAbilitySpends(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsAlpha(), qarsNamed("qars-other", qarsVersion, qarsName))
			s := tb.seat("issuer", role)
			evs := tb.accepted(s, qarsRemove("alpha", "sierra"), "RulesetNamed,ReferenceRemoved,ResourceRemoved")
			if rr := evs[1].GetReferenceRemoved(); rr.GetActorId() != "alpha" || rr.GetReferenceId() != "sierra" {
				t.Errorf("ReferenceRemoved = %v", rr)
			}
			if rr := evs[2].GetResourceRemoved(); rr.GetActorId() != "alpha" || rr.GetResource() != "romeo" {
				t.Errorf("ResourceRemoved = %v", rr)
			}
			a := tb.sheet("alpha")
			if _, ok := a.GetReferences()["sierra"]; ok {
				t.Error("alpha still holds sierra")
			}
			qarsWantNoResource(t, a, "romeo")
			qarsWantResource(t, a, "quebec", 3, 5)
			qarsWantResource(t, a, "tango", 7, 0)
		})
	}
}

// VTT-1132, VTT-1133, VTT-1148
func TestQARSRemovingAnAbilityLeavesAResourceAnotherHeldAbilitySpends(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsAlpha())
	s := tb.seat("agent", identity.RoleAgent)
	tb.accepted(s, qarsRemove("alpha", "oscar"), "RulesetNamed,ReferenceRemoved")
	qarsWantResource(t, tb.sheet("alpha"), "quebec", 3, 5)
	evs := tb.accepted(s, qarsRemove("alpha", "papa"), "ReferenceRemoved,ResourceRemoved")
	if got := evs[1].GetResourceRemoved().GetResource(); got != "quebec" {
		t.Errorf("ResourceRemoved of %q, want quebec", got)
	}
	qarsWantResource(t, tb.sheet("alpha"), "romeo", 2, 4)
	qarsWantResource(t, tb.sheet("alpha"), "tango", 7, 0)
}

// VTT-1132, VTT-1133
func TestQARSRemovingAnAbilityThatSpendsNothingRemovesNoResource(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsAlpha(), qarsNamed(qarsID, "1", qarsName))
	s := tb.seat("dm", identity.RoleDM)
	tb.accepted(s, qarsRemove("alpha", "whiskey"), "RulesetNamed,ReferenceRemoved")
	a := tb.sheet("alpha")
	qarsWantResource(t, a, "quebec", 3, 5)
	qarsWantResource(t, a, "romeo", 2, 4)
	qarsWantResource(t, a, "tango", 7, 0)
}

// VTT-1132, VTT-1148
func TestQARSRemovingAnAbilityWhoseResourceTheSheetLacksRemovesNoResource(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsActor("dakota", map[string]*vttv1.Reference{
		"sierra": {EntryId: "india", Place: "november"},
	}, map[string]*vttv1.Resource{"tango": {Current: 1}}), qarsNamed(qarsID, qarsVersion, qarsName))
	s := tb.seat("dm", identity.RoleDM)
	tb.accepted(s, qarsRemove("dakota", "sierra"), "ReferenceRemoved")
	qarsWantResource(t, tb.sheet("dakota"), "tango", 1, 0)
}

// VTT-1132, VTT-1133
func TestQARSRemovingOneOfTwoReferencesToAnAbilityKeepsItsResource(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsActor("eagle", map[string]*vttv1.Reference{
		"oscar": {EntryId: "golf", Place: "november"},
		"gale":  {EntryId: "golf", Place: "november"},
	}, map[string]*vttv1.Resource{"quebec": {Current: 2, Max: 5}}))
	s := tb.seat("dm", identity.RoleDM)
	tb.accepted(s, qarsRemove("eagle", "oscar"), "RulesetNamed,ReferenceRemoved")
	qarsWantResource(t, tb.sheet("eagle"), "quebec", 2, 5)
	tb.accepted(s, qarsRemove("eagle", "gale"), "ReferenceRemoved,ResourceRemoved")
	qarsWantNoResource(t, tb.sheet("eagle"), "quebec")
}

// VTT-1132
func TestQARSAnAbilityNamedOutsideAPlaceHoldingAbilitiesKeepsNoResource(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsActor("fiona", map[string]*vttv1.Reference{
		"papa":  {EntryId: "hotel", Place: "november"},
		"basil": {EntryId: "golf", Place: "mike"},
	}, map[string]*vttv1.Resource{"quebec": {Current: 2, Max: 5}}), qarsNamed(qarsID, qarsVersion, qarsName))
	s := tb.seat("dm", identity.RoleDM)
	tb.accepted(s, qarsRemove("fiona", "papa"), "ReferenceRemoved,ResourceRemoved")
	qarsWantNoResource(t, tb.sheet("fiona"), "quebec")
}

// VTT-1133, VTT-1148, VTT-1150
func TestQARSARemovalOpensWithTheRulesetUnlessTheLogLastNamesTheServedOne(t *testing.T) {
	served := func() *vttv1.Envelope { return qarsNamed(qarsID, qarsVersion, qarsName) }
	cases := []struct {
		name  string
		seeds []*vttv1.Envelope
		opens bool
	}{
		{"no ruleset", nil, true},
		{"another id", []*vttv1.Envelope{qarsNamed("qars-other", qarsVersion, qarsName)}, true},
		{"another version", []*vttv1.Envelope{qarsNamed(qarsID, "1", qarsName)}, true},
		{"a version equal only as a number", []*vttv1.Envelope{qarsNamed(qarsID, "2.0", qarsName)}, true},
		{"the served one", []*vttv1.Envelope{served()}, false},
		{"the served id and version renamed", []*vttv1.Envelope{qarsNamed(qarsID, qarsVersion, "Other")}, false},
		{"the served one then another version", []*vttv1.Envelope{served(), qarsNamed(qarsID, "3", qarsName)}, true},
		{"another id then the served one", []*vttv1.Envelope{qarsNamed("qars-other", "9", "X"), served()}, false},
	}
	for _, role := range qarsIssuers {
		for _, c := range cases {
			t.Run(string(role)+"/"+c.name, func(t *testing.T) {
				tb := qarsOpen(t, true)
				tb.seed(append([]*vttv1.Envelope{qarsAlpha()}, c.seeds...)...)
				s := tb.seat("issuer", role)
				want := "ReferenceRemoved,ResourceRemoved"
				if c.opens {
					want = "RulesetNamed," + want
				}
				evs := tb.accepted(s, qarsRemove("alpha", "sierra"), want)
				if !c.opens {
					return
				}
				rn := evs[0].GetRulesetNamed()
				if rn.GetRulesetId() != qarsID || rn.GetVersion() != qarsVersion || rn.GetName() != qarsName {
					t.Errorf("RulesetNamed = %v, want the served ruleset", rn)
				}
				if st := tb.c.State(); st.RulesetID != qarsID || st.RulesetVersion != qarsVersion {
					t.Errorf("state names %q %q", st.RulesetID, st.RulesetVersion)
				}
			})
		}
	}
}

// VTT-1134, VTT-1135
func TestQARSRemovingAnEntrysReferenceOrWithNoRulesetAppendsOneReferenceRemoved(t *testing.T) {
	for _, role := range qarsIssuers {
		t.Run(string(role), func(t *testing.T) {
			tb := qarsOpen(t, true)
			tb.seed(qarsAlpha(), qarsActor("fiona", map[string]*vttv1.Reference{
				"ivy": {EntryId: "nonesuch", Place: "pluto"},
			}, nil))
			s := tb.seat("issuer", role)
			tb.accepted(s, qarsRemove("alpha", "uniform"), "ReferenceRemoved")
			tb.accepted(s, qarsRemove("alpha", "victor"), "ReferenceRemoved")
			tb.accepted(s, qarsRemove("fiona", "ivy"), "ReferenceRemoved")

			none := qarsOpen(t, false)
			none.seed(qarsAlpha(), qarsNamed("qars-other", "1", "Other"))
			ns := none.seat("issuer", role)
			none.accepted(ns, qarsRemove("alpha", "sierra"), "ReferenceRemoved")
			none.accepted(ns, qarsRemove("alpha", "oscar"), "ReferenceRemoved")
			none.accepted(ns, qarsRemove("alpha", "papa"), "ReferenceRemoved")
			a := none.sheet("alpha")
			qarsWantResource(t, a, "romeo", 2, 4)
			qarsWantResource(t, a, "quebec", 3, 5)
		})
	}
}

// VTT-1134, VTT-1133
func TestQARSARemovalTheFoldRefusesAppendsNothing(t *testing.T) {
	for _, served := range []bool{true, false} {
		t.Run(fmt.Sprintf("served=%v", served), func(t *testing.T) {
			tb := qarsOpen(t, served)
			tb.seed(qarsAlpha())
			s := tb.seat("dm", identity.RoleDM)
			tb.refused(s, qarsRemove("alpha", "nonesuch"), "alpha", "nonesuch")
			tb.refused(s, qarsRemove("ghost", "sierra"), "ghost")
			if st := tb.c.State(); st.RulesetID != "" {
				t.Errorf("a refused removal left the log naming %q", st.RulesetID)
			}
		})
	}
}

// VTT-1135
func TestQARSNoChangeReferenceNamesARuleset(t *testing.T) {
	for _, served := range []bool{true, false} {
		t.Run(fmt.Sprintf("served=%v", served), func(t *testing.T) {
			tb := qarsOpen(t, served)
			tb.seed(qarsAlpha())
			s := tb.seat("dm", identity.RoleDM)
			tb.accepted(s, qarsChange("alpha", "victor", "mike", ""), "ReferenceChanged")
			tb.accepted(s, qarsChange("alpha", "oscar", "november", ""), "ReferenceChanged")
			tb.accepted(s, qarsChange("alpha", "sierra", "november", ""), "ReferenceChanged")
			qarsWantResource(t, tb.sheet("alpha"), "romeo", 2, 4)
		})
	}
}

// VTT-1049
func TestQARSAPlayerAndASpectatorAreRefusedAdditionAndRemoval(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsAlpha(), qarsBravo())
	dm := tb.seat("dm", identity.RoleDM)
	token, pid, err := tb.ids.CreateInvite("pat", identity.RoleSpectator)
	if err != nil {
		t.Fatal(err)
	}
	grant := fmt.Sprintf(`"grantActorControl":{"actorId":"alpha","participantId":%q,"kind":"ACTOR_KIND_PARTY_MEMBER"}`, pid)
	if r := dm.send(grant); !r.GetOk() {
		t.Fatalf("grant: %s", r.GetError())
	}
	player := tb.dial(token, pid, identity.RolePlayer)
	spectator := tb.seat("sam", identity.RoleSpectator)
	for _, s := range []*qarsSeat{player, spectator} {
		tb.refused(s, qarsAdd("alpha", "gale", "echo", "mike", "", ""), "not authorized")
		tb.refused(s, qarsAdd("bravo", "gale", "india", "november", "", `{"romeo":{"current":1}}`), "not authorized")
		tb.refused(s, qarsRemove("alpha", "sierra"), "not authorized")
		tb.refused(s, qarsRemove("alpha", "uniform"), "not authorized")
	}
	qarsWantResource(t, tb.sheet("alpha"), "romeo", 2, 4)
}

// VTT-1136
func TestQARSEachRefusalTheDescriptionsNameIsMade(t *testing.T) {
	tb := qarsOpen(t, true)
	tb.seed(qarsAlpha(), qarsBravo(), qarsCharlie())
	s := tb.seat("dm", identity.RoleDM)
	for _, body := range []string{
		qarsAdd("ghost", "gale", "echo", "mike", "", ""),
		qarsAdd("alpha", "uniform", "echo", "mike", "", ""),
		qarsAdd("alpha", "", "echo", "mike", "", ""),
		`"addReference":{"actorId":"alpha","referenceId":"gale"}`,
		qarsAdd("alpha", "gale", "nonesuch", "mike", "", ""),
		qarsAdd("alpha", "gale", "echo", "pluto", "", ""),
		qarsAdd("alpha", "gale", "echo", "kilo", "", ""),
		qarsAdd("alpha", "gale", "nonesuch", "november", "", ""),
		qarsAdd("bravo", "gale", "echo", "november", "", ""),
		qarsAdd("alpha", "gale", "echo", "quartz", "", ""),
		qarsAdd("alpha", "gale", "echo", "quartz", "lukewarm", ""),
		qarsAdd("alpha", "gale", "echo", "mike", "open", ""),
		qarsAdd("alpha", "gale", "delta", "kilo", "", ""),
		qarsAdd("bravo", "gale", "india", "november", "", `{"quebec":{"current":1}}`),
		qarsAdd("bravo", "gale", "echo", "mike", "", `{"quebec":{"current":1}}`),
		qarsAdd("bravo", "gale", "juliet", "november", "", `{"tango":{"current":1}}`),
		qarsAdd("charlie", "gale", "golf", "november", "", `{"quebec":{"current":1}}`),
		qarsAdd("bravo", "gale", "india", "november", "", ""),
		qarsChange("ghost", "uniform", "mike", ""),
		qarsChange("alpha", "nonesuch", "mike", ""),
		qarsChange("alpha", "uniform", "pluto", ""),
		qarsChange("alpha", "uniform", "kilo", ""),
		qarsChange("alpha", "uniform", "quartz", ""),
		qarsChange("alpha", "uniform", "quartz", "lukewarm"),
		qarsChange("alpha", "uniform", "mike", "open"),
		qarsChange("alpha", "hazel", "kilo", ""),
		qarsChange("alpha", "oscar", "mike", ""),
		qarsChange("alpha", "uniform", "november", ""),
		qarsRemove("ghost", "uniform"),
		qarsRemove("alpha", "nonesuch"),
	} {
		tb.refused(s, body)
	}

	none := qarsOpen(t, false)
	none.seed(qarsAlpha(), qarsBravo())
	ns := none.seat("dm", identity.RoleDM)
	none.refused(ns, qarsAdd("bravo", "gale", "echo", "mike", "", `{"quebec":{"current":1}}`))
	none.refused(ns, qarsRemove("ghost", "uniform"))
	none.refused(ns, qarsRemove("alpha", "nonesuch"))
	none.accepted(ns, qarsAdd("bravo", "gale", "nonesuch", "pluto", "lukewarm", ""), "ReferenceAdded")
	none.accepted(ns, qarsChange("alpha", "uniform", "pluto", "lukewarm"), "ReferenceChanged")
}
