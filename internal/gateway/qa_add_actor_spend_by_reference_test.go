package gateway_test

import (
	"context"
	"fmt"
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
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var qasbGatewayRuleset = map[string]string{
	"ruleset.json": `{
  "id": "qasb", "name": "QASB", "format_version": "3", "version": "1",
  "properties": [
    {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number."},
    {"key": "whiskey", "type": "number", "name": "Whiskey", "description": "Listed."},
    {"key": "romeo", "type": "resource", "name": "Romeo", "description": "Spent by juliet.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "quebec", "type": "resource", "name": "Quebec", "description": "Spent twice.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "Spent by none.",
     "default_max_expr": "3", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "A form."},
    {"key": "yankee", "name": "Yankee", "description": "A form.", "properties": ["whiskey"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Both forms.",
     "forms": ["zulu", "yankee"], "copies": true},
    {"key": "kilo", "name": "Kilo", "description": "A yankee once.", "forms": ["yankee"]},
    {"key": "victor", "name": "Victor", "description": "A zulu in a state.",
     "forms": ["zulu"], "states": ["uno", "dos"]},
    {"key": "november", "name": "November", "description": "Abilities once.",
     "abilities": true},
    {"key": "papa", "name": "Papa", "description": "Abilities in copies.",
     "abilities": true, "copies": true}
  ]
}`,
	"guide.md": "# QASB\n\nA fixture.\n",
	"atoms/reach.json": `{"id": "reach", "params": [], "provides": [], "consumes": [],
  "contributes": [{"kind": "targeting", "range": 1, "max_targets": 1}]}`,
	"abilities/golf.json": `{"id": "golf", "name": "Golf",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/oscar.json": `{"id": "oscar", "name": "Oscar",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet",
  "usage": {"limited": {"resource": "romeo", "cost": 1}},
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "compose": [{"atom": "reach", "bind": {}}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.",
  "form": "zulu"}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.",
  "form": "yankee", "values": {"whiskey": 2}}`,
}

var qasbGatewayAdventure = map[string]string{
	"adventure.json": `{"id": "qasb-adv", "name": "QASB Adventure", "format_version": "1",
  "ruleset": "qasb", "opening_narration": "Begin."}`,
	"guide.md": "# QASB Adventure\n",
	"scenes/plaza.json": `{"id": "plaza", "name": "Plaza", "grid_width": 3, "grid_height": 3,
  "tiles": {}, "placements": [{"token_id": "tok-uu", "actor_id": "uu-user", "x": 0, "y": 0}]}`,
	"actors/uu-user.json": `{"actor_id": "uu-user", "name": "UU", "kind": "party_member",
  "resources": {"quebec": {"current": 2, "max": 3}},
  "references": {"g1": {"entry_id": "golf", "place": "november"}}}`,
}

func qasbWriteDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qasbGatewayRules(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qasbWriteDir(t, qasbGatewayRuleset))
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

type qasbTable struct {
	t    *testing.T
	c    *campaign.Campaign
	conn *websocket.Conn
	n    int
}

func qasbOpen(t *testing.T, rs *rules.Ruleset, advs map[string]*adventure.Adventure) *qasbTable {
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
	tok, _, err := ids.CreateInvite("qasb-dm", identity.RoleDM)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	s := gateway.New(c, ids)
	if rs != nil {
		s = s.WithRuleset(rs)
	}
	if advs != nil {
		s = s.WithAdventures(advs)
	}
	srv := httptest.NewServer(s.Handler())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?token=" + url.QueryEscape(tok)
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close(websocket.StatusNormalClosure, "")
		srv.Close()
		_ = ids.Close()
		_ = c.Close()
	})
	return &qasbTable{t: t, c: c, conn: conn}
}

func (q *qasbTable) send(cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	q.t.Helper()
	q.n++
	cmd.RequestId = fmt.Sprintf("qasb-%d", q.n)
	b, err := protojson.Marshal(cmd)
	if err != nil {
		q.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := q.conn.Write(ctx, websocket.MessageText, b); err != nil {
		q.t.Fatalf("write: %v", err)
	}
	for {
		_, raw, err := q.conn.Read(ctx)
		if err != nil {
			q.t.Fatalf("read: %v", err)
		}
		var f vttv1.ServerFrame
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, &f); err != nil {
			q.t.Fatalf("decode frame: %v", err)
		}
		if r := f.GetResult(); r != nil && r.GetRequestId() == cmd.RequestId {
			return r
		}
	}
}

func (q *qasbTable) head() int64 {
	q.t.Helper()
	_, unsub, head, err := q.c.Subscribe(0, 4096)
	if err != nil {
		q.t.Fatalf("Subscribe: %v", err)
	}
	unsub()
	return head
}

func (q *qasbTable) addActor(a *vttv1.Actor) *vttv1.CommandResult {
	q.t.Helper()
	return q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
		AddActor: &vttv1.AddActor{Actor: a}}})
}

func (q *qasbTable) refused(a *vttv1.Actor) string {
	q.t.Helper()
	before := q.head()
	r := q.addActor(a)
	if r.GetOk() {
		q.t.Fatalf("add_actor %q was accepted, want refused", a.GetActorId())
	}
	if after := q.head(); after != before {
		q.t.Fatalf("a refused add_actor moved the log from %d to %d", before, after)
	}
	if _, held := q.c.Actors()[a.GetActorId()]; held {
		q.t.Fatalf("a refused add_actor left actor %q in the campaign", a.GetActorId())
	}
	if !strings.Contains(r.GetError(), `"`+a.GetActorId()+`"`) {
		q.t.Fatalf("refusal %q does not name actor %q", r.GetError(), a.GetActorId())
	}
	return r.GetError()
}

func (q *qasbTable) accepted(a *vttv1.Actor) {
	q.t.Helper()
	before := q.head()
	r := q.addActor(a)
	if !r.GetOk() {
		q.t.Fatalf("add_actor %q was refused: %s", a.GetActorId(), r.GetError())
	}
	if after := q.head(); after <= before {
		q.t.Fatalf("an accepted add_actor appended nothing (head %d)", after)
	}
	got, held := q.c.Actors()[a.GetActorId()]
	if !held {
		q.t.Fatalf("an accepted add_actor left no actor %q", a.GetActorId())
	}
	if len(got.GetReferences()) != len(a.GetReferences()) {
		q.t.Fatalf("actor %q holds %d references, want %d",
			a.GetActorId(), len(got.GetReferences()), len(a.GetReferences()))
	}
	for id, want := range a.GetReferences() {
		g := got.GetReferences()[id]
		if g.GetEntryId() != want.GetEntryId() || g.GetPlace() != want.GetPlace() ||
			g.GetState() != want.GetState() {
			q.t.Fatalf("actor %q reference %q = %v, want %v", a.GetActorId(), id, g, want)
		}
	}
}

func qasbActor(id string) *vttv1.Actor {
	return &vttv1.Actor{ActorId: id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
		References: map[string]*vttv1.Reference{}, Resources: map[string]*vttv1.Resource{},
		Attributes: map[string]int32{}}
}

func qasbRef(entry, place string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place}
}

type qasbFault struct {
	name, marker string
	apply        func(a *vttv1.Actor)
}

var qasbFaults = []qasbFault{
	{"keys", "xray", func(a *vttv1.Actor) { a.Attributes["xray"] = 1 }},
	{"empty", "empty", func(a *vttv1.Actor) { a.References[""] = qasbRef("echo", "mike") }},
	{"misfit", "zm-misfit", func(a *vttv1.Actor) {
		a.References["zm-misfit"] = qasbRef("nope", "mike")
	}},
	{"copies", "cb-copy", func(a *vttv1.Actor) {
		a.References["cb-copy1"] = qasbRef("delta", "kilo")
		a.References["cb-copy2"] = qasbRef("delta", "kilo")
	}},
	{"spend-references", "as-spend", func(a *vttv1.Actor) {
		a.References["as-spend"] = qasbRef("juliet", "november")
	}},
	{"spend-resources", "quebec", func(a *vttv1.Actor) {
		a.Resources["quebec"] = &vttv1.Resource{Current: 1}
	}},
}

func qasbFirstNamedReference(msg string) string {
	const open = `reference "`
	i := strings.Index(msg, open)
	if i < 0 {
		return ""
	}
	rest := msg[i+len(open):]
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return rest[:j]
	}
	return ""
}

func qasbWantCategory(t *testing.T, msg string, faults []qasbFault, want int) {
	t.Helper()
	for i, f := range faults {
		has := strings.Contains(msg, f.marker)
		if i == want && !has {
			t.Fatalf("refusal %q is not the %s fault (no %q)", msg, f.name, f.marker)
		}
		if i != want && has {
			t.Fatalf("refusal %q names the %s fault, want the %s fault",
				msg, f.name, faults[want].name)
		}
	}
	switch faults[want].name {
	case "empty", "misfit", "copies", "spend-references":
		if !strings.Contains(msg, "references") {
			t.Fatalf("refusal %q does not name the field references", msg)
		}
	case "spend-resources":
		if !strings.Contains(msg, "resources") {
			t.Fatalf("refusal %q does not name the field resources", msg)
		}
	case "keys":
		if !strings.Contains(msg, "attributes") {
			t.Fatalf("refusal %q does not name the field attributes", msg)
		}
	}
	if faults[want].name == "copies" {
		if got := qasbFirstNamedReference(msg); got != "cb-copy2" {
			t.Fatalf("copies refusal %q names %q, want the later cb-copy2", msg, got)
		}
	}
}

// VTT-1111, VTT-1112, VTT-1113, VTT-1114.
func TestQASBAddActorRefusesEachFaultAlone(t *testing.T) {
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	for i, f := range qasbFaults {
		a := qasbActor("qa-alone-" + f.name)
		f.apply(a)
		qasbWantCategory(t, q.refused(a), qasbFaults, i)
	}
}

// VTT-1111, VTT-1112, VTT-1113, VTT-1114, D9.
func TestQASBAddActorRefusesTheEarlierOfEveryPair(t *testing.T) {
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	for i := range qasbFaults {
		for j := i + 1; j < len(qasbFaults); j++ {
			a := qasbActor(fmt.Sprintf("qa-pair-%d-%d", i, j))
			qasbFaults[j].apply(a)
			qasbFaults[i].apply(a)
			qasbWantCategory(t, q.refused(a), qasbFaults, i)
		}
	}
	a := qasbActor("qa-pair-all")
	for _, f := range qasbFaults {
		f.apply(a)
	}
	qasbWantCategory(t, q.refused(a), qasbFaults, 0)
}

// VTT-1112, VTT-1114, D9.
func TestQASBAddActorRefusesAMistypedAbilityIdAsTheReference(t *testing.T) {
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	a := qasbActor("qa-typo")
	a.References["g-typo"] = qasbRef("golff", "november")
	a.Resources["quebec"] = &vttv1.Resource{Current: 1}
	msg := q.refused(a)
	if !strings.Contains(msg, "g-typo") || !strings.Contains(msg, "references") {
		t.Fatalf("refusal %q does not name references and g-typo", msg)
	}
	if strings.Contains(msg, "quebec") {
		t.Fatalf("a mistyped ability id was refused as a spend fault: %q", msg)
	}
	b := qasbActor("qa-typo-limited")
	b.References["j-typo"] = qasbRef("julliet", "november")
	b.References["a-fine"] = qasbRef("golf", "november")
	b.Resources["quebec"] = &vttv1.Resource{Current: 1}
	b.Resources["romeo"] = &vttv1.Resource{Current: 1}
	msg = q.refused(b)
	if !strings.Contains(msg, "j-typo") || strings.Contains(msg, "romeo") {
		t.Fatalf("refusal %q is not the reference j-typo", msg)
	}
}

// VTT-1112, VTT-1113, VTT-1114.
func TestQASBAddActorAcceptsASheetThatFits(t *testing.T) {
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	a := qasbActor("qa-fits")
	a.Attributes["sierra"] = 4
	a.References["g1"] = qasbRef("golf", "november")
	a.References["j1"] = qasbRef("juliet", "papa")
	a.References["j2"] = qasbRef("juliet", "papa")
	a.References["h1"] = qasbRef("hotel", "november")
	a.References["e1"] = qasbRef("echo", "mike")
	a.References["e2"] = qasbRef("echo", "mike")
	a.References["d1"] = qasbRef("delta", "kilo")
	a.References["v1"] = &vttv1.Reference{EntryId: "echo", Place: "victor", State: "dos"}
	a.Resources["quebec"] = &vttv1.Resource{Current: 0, Max: 3}
	a.Resources["romeo"] = &vttv1.Resource{Current: 2}
	a.Resources["tango"] = &vttv1.Resource{Current: 1}
	q.accepted(a)
	b := qasbActor("qa-fits-bare")
	q.accepted(b)
	c := qasbActor("qa-fits-oscar")
	c.References["o1"] = qasbRef("oscar", "papa")
	c.Resources["quebec"] = &vttv1.Resource{Current: 1}
	q.accepted(c)
}

// D9, VTT-1114.
func TestQASBAddActorAbilityIdsGrantNothing(t *testing.T) {
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	onlyIds := qasbActor("qa-ids-limited")
	onlyIds.AbilityIds = []string{"golf"}
	q.accepted(onlyIds)
	idsAndResource := qasbActor("qa-ids-limited-quebec")
	idsAndResource.AbilityIds = []string{"golf"}
	idsAndResource.Resources["quebec"] = &vttv1.Resource{Current: 1}
	msg := q.refused(idsAndResource)
	if !strings.Contains(msg, "quebec") || !strings.Contains(msg, "resources") {
		t.Fatalf("refusal %q does not name resources and quebec", msg)
	}
	byRef := qasbActor("qa-ref-limited")
	byRef.References["g1"] = qasbRef("golf", "november")
	msg = q.refused(byRef)
	if !strings.Contains(msg, "g1") || !strings.Contains(msg, "references") {
		t.Fatalf("refusal %q does not name references and g1", msg)
	}
	byRefAndResource := qasbActor("qa-ref-limited-quebec")
	byRefAndResource.References["g1"] = qasbRef("golf", "november")
	byRefAndResource.Resources["quebec"] = &vttv1.Resource{Current: 1}
	q.accepted(byRefAndResource)
	unknown := qasbActor("qa-ids-unknown")
	unknown.AbilityIds = []string{"no-such-ability", "golf", "golf"}
	q.accepted(unknown)
	disagree := qasbActor("qa-ids-disagree")
	disagree.AbilityIds = []string{"juliet"}
	disagree.References["g1"] = qasbRef("golf", "november")
	disagree.Resources["quebec"] = &vttv1.Resource{Current: 1}
	q.accepted(disagree)
}

// VTT-747, VTT-749.
func TestQASBAddActorRefusesAnEmptyAbilityIdWithOrWithoutARuleset(t *testing.T) {
	for _, rs := range []*rules.Ruleset{qasbGatewayRules(t), nil} {
		q := qasbOpen(t, rs, nil)
		a := qasbActor("qa-empty-ability-id")
		a.AbilityIds = []string{"golf", ""}
		a.References["g1"] = qasbRef("golf", "november")
		a.Resources["quebec"] = &vttv1.Resource{Current: 1}
		msg := q.refused(a)
		if !strings.Contains(msg, "ability_ids") {
			t.Fatalf("refusal %q does not name ability_ids", msg)
		}
	}
}

// VTT-1111, VTT-1114.
func TestQASBAddActorWithNoRulesetServed(t *testing.T) {
	q := qasbOpen(t, nil, nil)
	for i, f := range qasbFaults {
		a := qasbActor("qa-none-" + f.name)
		f.apply(a)
		if f.name == "empty" {
			qasbWantCategory(t, q.refused(a), qasbFaults, i)
			continue
		}
		q.accepted(a)
	}
	a := qasbActor("qa-none-all")
	for _, f := range qasbFaults {
		f.apply(a)
	}
	qasbWantCategory(t, q.refused(a), qasbFaults, 1)
	b := qasbActor("qa-none-typo")
	b.References["g-typo"] = qasbRef("golff", "november")
	b.References["p1"] = qasbRef("echo", "no-such-place")
	b.Resources["quebec"] = &vttv1.Resource{Current: 1}
	b.AbilityIds = []string{"no-such-ability"}
	q.accepted(b)
}

// VTT-1119, VTT-1145, VTT-1146.
func TestQASBEveryRefusalTheSchemaNamesIsMade(t *testing.T) {
	long := func(n int) string { return strings.Repeat("x", n) }
	victor := func(state string) func(a *vttv1.Actor) {
		return func(a *vttv1.Actor) {
			a.References["r"] = &vttv1.Reference{EntryId: "echo", Place: "victor", State: state}
		}
	}
	ref := func(entry, place string) func(a *vttv1.Actor) {
		return func(a *vttv1.Actor) { a.References["r"] = qasbRef(entry, place) }
	}
	twice := func(entry, place string) func(a *vttv1.Actor) {
		return func(a *vttv1.Actor) {
			a.References["r1"] = qasbRef(entry, place)
			a.References["r2"] = qasbRef(entry, place)
		}
	}
	resource := func(key string) func(a *vttv1.Actor) {
		return func(a *vttv1.Actor) { a.Resources[key] = &vttv1.Resource{Current: 1} }
	}
	withRules := []struct {
		name, want string
		apply      func(a *vttv1.Actor)
	}{
		{"attribute undeclared", `"xray"`, func(a *vttv1.Actor) { a.Attributes["xray"] = 1 }},
		{"attribute a resource", `"quebec"`, func(a *vttv1.Actor) { a.Attributes["quebec"] = 1 }},
		{"attribute a form lists", `"whiskey"`, func(a *vttv1.Actor) {
			a.Attributes["whiskey"] = 1
		}},
		{"resource undeclared", `"yolo"`, resource("yolo")},
		{"resource a number", `"sierra"`, resource("sierra")},
		{"resource no held ability spends", `"romeo"`, resource("romeo")},
		{"entry not held", `"nope"`, ref("nope", "mike")},
		{"place undeclared", `"lima"`, ref("echo", "lima")},
		{"form not held", `"kilo"`, ref("echo", "kilo")},
		{"ability not held", `"india"`, ref("india", "november")},
		{"an entry in an ability place", `"echo"`, ref("echo", "november")},
		{"an ability in an entry place", `"hotel"`, ref("hotel", "mike")},
		{"no state", `"victor"`, victor("")},
		{"state not named", `"tres"`, victor("tres")},
		{"state where none", `"uno"`, func(a *vttv1.Actor) {
			a.References["r"] = &vttv1.Reference{EntryId: "echo", Place: "mike", State: "uno"}
		}},
		{"second entry held once", `reference "r2"`, twice("delta", "kilo")},
		{"second ability held once", `reference "r2"`, twice("hotel", "november")},
		{"limited ability without resource", `"golf"`, ref("golf", "papa")},
		{"empty reference id", "references", func(a *vttv1.Actor) {
			a.References[""] = qasbRef("echo", "mike")
		}},
		{"empty ability id", "ability_ids", func(a *vttv1.Actor) { a.AbilityIds = []string{""} }},
		{"controller id", "controller", func(a *vttv1.Actor) { a.ControllerId = "someone" }},
		{"controller ids", "controller", func(a *vttv1.Actor) {
			a.ControllerIds = []string{"someone"}
		}},
		{"no kind", "kind", func(a *vttv1.Actor) {
			a.Kind = vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED
		}},
		{"long module id", "module", func(a *vttv1.Actor) { a.ModuleId = long(129) }},
		{"long name", "name", func(a *vttv1.Actor) { a.Name = long(257) }},
	}
	q := qasbOpen(t, qasbGatewayRules(t), nil)
	for i, c := range withRules {
		a := qasbActor(fmt.Sprintf("qa-schema-%d", i))
		c.apply(a)
		before := q.head()
		if r := q.addActor(a); r.GetOk() {
			t.Errorf("%s: add_actor accepted, want refused", c.name)
		} else if !strings.Contains(r.GetError(), c.want) {
			t.Errorf("%s: refusal %q does not name %s", c.name, r.GetError(), c.want)
		}
		if q.head() != before {
			t.Errorf("%s: a refusal appended", c.name)
		}
	}
	longID := qasbActor(long(129))
	if r := q.addActor(longID); r.GetOk() {
		t.Error("an actor id of 129 bytes was accepted")
	}
	none := qasbOpen(t, nil, nil)
	withNone := []struct {
		name, want string
		apply      func(a *vttv1.Actor)
	}{
		{"empty reference id", "references", func(a *vttv1.Actor) {
			a.References[""] = qasbRef("x", "y")
		}},
		{"empty ability id", "ability_ids", func(a *vttv1.Actor) { a.AbilityIds = []string{""} }},
		{"long attribute name", "attribute", func(a *vttv1.Actor) { a.Attributes[long(129)] = 1 }},
		{"empty attribute name", "attribute", func(a *vttv1.Actor) { a.Attributes[""] = 1 }},
		{"long resource name", "resource", resource(long(129))},
		{"empty resource name", "resource", resource("")},
	}
	for i, c := range withNone {
		a := qasbActor(fmt.Sprintf("qa-schema-none-%d", i))
		c.apply(a)
		if r := none.addActor(a); r.GetOk() {
			t.Errorf("%s with no ruleset: add_actor accepted, want refused", c.name)
		} else if !strings.Contains(r.GetError(), c.want) {
			t.Errorf("%s: refusal %q does not name %s", c.name, r.GetError(), c.want)
		}
	}
}

func qasbUse(q *qasbTable, actor, ability string) *vttv1.CommandResult {
	return q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{
		UseAbility: &vttv1.UseAbility{ActorId: actor, AbilityId: ability,
			TargetIds: []string{actor}}}})
}

// VTT-1145.
func TestQASBUseAbilityRefusesAnAbilityHeldByNoReference(t *testing.T) {
	rs := qasbGatewayRules(t)
	adv, err := adventure.Load(qasbWriteDir(t, qasbGatewayAdventure), rs)
	if err != nil {
		t.Fatalf("adventure.Load: %v", err)
	}
	q := qasbOpen(t, rs, map[string]*adventure.Adventure{adv.ID: adv})
	load := q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadAdventure{
		LoadAdventure: &vttv1.LoadAdventure{AdventureId: adv.ID}}})
	if !load.GetOk() {
		t.Fatalf("load_adventure: %s", load.GetError())
	}
	before := q.head()
	if r := qasbUse(q, "uu-user", "hotel"); r.GetOk() {
		t.Fatal("use_ability of an ability held by no reference was accepted")
	} else if q.head() != before {
		t.Fatal("a refused use_ability appended")
	}
	add := q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddReference{
		AddReference: &vttv1.AddReference{ActorId: "uu-user", ReferenceId: "h1",
			Reference: qasbRef("hotel", "november")}}})
	if !add.GetOk() {
		t.Fatalf("add_reference: %s", add.GetError())
	}
	if r := qasbUse(q, "uu-user", "hotel"); !r.GetOk() {
		t.Fatalf("use_ability after add_reference was refused: %s", r.GetError())
	}
	rm := q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveReference{
		RemoveReference: &vttv1.RemoveReference{ActorId: "uu-user", ReferenceId: "h1"}}})
	if !rm.GetOk() {
		t.Fatalf("remove_reference: %s", rm.GetError())
	}
	if r := qasbUse(q, "uu-user", "hotel"); r.GetOk() {
		t.Fatal("use_ability after remove_reference was accepted")
	}
	ids := qasbActor("aa-ids")
	ids.AbilityIds = []string{"hotel"}
	q.accepted(ids)
	place := q.send(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{
		PlaceToken: &vttv1.PlaceToken{TokenId: "tok-aa", SceneId: "plaza", ActorId: "aa-ids",
			Position: &vttv1.GridPosition{X: 1, Y: 1}}}})
	if !place.GetOk() {
		t.Fatalf("place_token: %s", place.GetError())
	}
	if r := qasbUse(q, "aa-ids", "hotel"); r.GetOk() {
		t.Fatal("use_ability of an ability named only in ability_ids was accepted")
	}
}
