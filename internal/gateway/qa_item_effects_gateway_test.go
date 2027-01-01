package gateway_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qfxGatewayManifest = `{
  "id": "qa-items", "name": "QA Items", "format_version": "7", "version": "1",
  "properties": [
    {"key": "mass", "type": "number", "name": "Mass", "description": "M."},
    {"key": "pep", "type": "resource", "name": "Pep", "description": "P."}
  ],
  "forms": [{"key": "golf", "name": "Golf", "description": "G.", "properties": ["mass"],
    "tally": {"name": "Charge", "description": "C."}}],
  "places": [
    {"key": "mike", "name": "Mike", "description": "M.", "forms": ["golf"],
      "states": ["up", "down"], "others_may_choose": true},
    {"key": "lima", "name": "Lima", "description": "L.", "abilities": true}
  ],
  "sheet": [{"name": "Page", "sections": [
    {"name": "Kept", "places": ["mike"]},
    {"name": "Uses", "abilities": ["tally", "at_will"]}
  ]}]
}`

// qfxGatewayAbilities is the usage and the steps of each ability, by its id.
var qfxGatewayAbilities = map[string][2]string{
	"hand": {`{"tally": {"cost": 2}}`, `
    {"effect": "resource_change", "resource": "pep", "by": "0 - 1", "on": "caster"},
    {"each": "target", "steps": [
      {"effect": "move_item", "item": "used", "to": "target", "place": "mike",
        "state": "down"}]}`},
	"burn": {`"at_will"`, `
    {"effect": "resource_change", "resource": "pep", "by": "0 - 1", "on": "caster"},
    {"effect": "change_item", "item": "used", "by": "0 - 9"}`},
	"lose": {`"at_will"`, `
    {"effect": "remove_item", "item": "used"},
    {"effect": "change_item", "item": "used", "state": "down"}`},
	"make": {`"at_will"`, `
    {"effect": "change_item", "item": "used", "state": "down"},
    {"effect": "add_item", "entry": "whiskey", "place": "mike", "state": "up",
      "tally": "1", "on": "caster"}`},
	"dear": {`{"tally": {"cost": 8}}`, `{"let": "1", "as": "n"}`},
}

func qfxGatewayRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	files := map[string]string{
		"guide.md": "Guide.\n", "ruleset.json": qfxGatewayManifest,
		"catalogue/whiskey.json": `{"id": "whiskey", "name": "Whiskey", "description": "W.",
      "form": "golf", "values": {"mass": 1}}`,
	}
	for id, a := range qfxGatewayAbilities {
		files["abilities/"+id+".json"] = `{"id": "` + id + `", "name": "` + id + `",
      "usage": ` + a[0] + `, "item": {"place": "mike", "form": "golf"},
      "targeting": {"range": 3, "max_targets": 1}, "procedure": [` + a[1] + `]}`
	}
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

type qfxTable struct {
	c          *campaign.Campaign
	dir        string
	url, token string
	conn       *websocket.Conn
}

func qfxGatewayTable(t *testing.T) *qfxTable {
	t.Helper()
	tb := &qfxTable{dir: t.TempDir()}
	var err error
	if tb.c, err = campaign.Open(tb.dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tb.c.Close() })
	ids, err := identity.Open(campaign.LogPath(tb.dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ids.Close() })
	if tb.token, _, err = ids.CreateInvite("Mike", identity.RoleDM); err != nil {
		t.Fatal(err)
	}
	qfxSeat(t, tb.c)
	srv := httptest.NewServer(gateway.New(tb.c, ids).WithRuleset(qfxGatewayRuleset(t)).Handler())
	t.Cleanup(srv.Close)
	tb.url = srv.URL
	ws := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?token=" + tb.token
	conn, resp, err := websocket.Dial(context.Background(), ws, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	tb.conn = conn
	t.Cleanup(func() { _ = conn.CloseNow() })
	return tb
}

// qfxSeat adds alpha, holding one item of six, and bravo, holding none.
func qfxSeat(t *testing.T, c *campaign.Campaign) {
	t.Helper()
	envs := []*vttv1.Envelope{{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{
			SceneId: "scene", Name: "Scene", GridWidth: 5, GridHeight: 5,
		},
	}}}
	for i, id := range []string{"alpha", "bravo"} {
		refs := map[string]*vttv1.Reference{}
		if id == "alpha" {
			refs["ref"] = &vttv1.Reference{
				EntryId: "whiskey", Place: "mike", State: "up", Tally: proto.Int32(6),
			}
			for ability := range qfxGatewayAbilities {
				refs["ability-"+ability] = &vttv1.Reference{EntryId: ability, Place: "lima"}
			}
		}
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
				ActorId: id, Name: id, References: refs,
				Kind:      vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
				Resources: map[string]*vttv1.Resource{"pep": {Current: 4, Max: 9}},
			}},
		}}, &vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "token-" + id, SceneId: "scene", ActorId: id,
				Position: &vttv1.GridPosition{X: int32(i)},
			},
		}})
	}
	for i, env := range envs {
		env.EventId = "seat-" + string(rune('a'+i))
	}
	if _, err := c.AppendBatch(envs); err != nil {
		t.Fatal(err)
	}
}

// use sends one use of the item and answers its result.
func (tb *qfxTable) use(t *testing.T, ability, request string) *vttv1.CommandResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := protojson.Marshal(&vttv1.ClientCommand{
		RequestId: request,
		Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
			ActorId: "alpha", AbilityId: ability, ReferenceId: "ref",
			TargetIds: []string{"bravo"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tb.conn.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatal(err)
	}
	for {
		_, body, err := tb.conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		frame := &vttv1.ServerFrame{}
		if err := protojson.Unmarshal(body, frame); err != nil {
			t.Fatal(err)
		}
		if r := frame.GetResult(); r != nil && r.GetRequestId() == request {
			return r
		}
	}
}

func (tb *qfxTable) head(t *testing.T) int64 {
	t.Helper()
	_, stop, head, err := tb.c.Subscribe(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	return head
}

func (tb *qfxTable) dump(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(tb.c.State())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (tb *qfxTable) refused(t *testing.T, ability, want string) {
	t.Helper()
	head, state := tb.head(t), tb.dump(t)
	r := tb.use(t, ability, "refused-"+ability)
	if r.GetOk() || r.GetError() != want {
		t.Errorf("%s answers %v, want it refused as %q", ability, r, want)
	}
	if got := tb.head(t); got != head {
		t.Errorf("%s, refused, took the log from %d to %d", ability, head, got)
	}
	if got := tb.dump(t); got != state {
		t.Errorf("%s, refused, changed the state to %s", ability, got)
	}
}

// VTT-1499, VTT-1501
func TestQAItemEffectsARefusedUseAppendsNothingToTheLog(t *testing.T) {
	tb := qfxGatewayTable(t)
	tb.refused(t, "dear", "Whiskey has 6 Charge left, and dear takes 8.")
	tb.refused(t, "burn", "Whiskey does not have that much left.")
	tb.refused(t, "lose", "Whiskey is no longer there.")
	tb.refused(t, "make", "Whiskey cannot be put there.")
}

// VTT-1500
func TestQAItemEffectsAUseMovesTheItemInOneBatchOfTheLog(t *testing.T) {
	tb := qfxGatewayTable(t)
	before := tb.head(t)
	if r := tb.use(t, "hand", "hand"); !r.GetOk() {
		t.Fatalf("the use is refused: %v", r)
	}
	if got := tb.head(t); got <= before {
		t.Fatalf("the log stands at %d after the use, as before it", got)
	}
	actors := tb.c.State().Actors
	if r := actors["alpha"].GetReferences()["ref"]; r != nil {
		t.Errorf("alpha still holds %v", r)
	}
	want := &vttv1.Reference{
		EntryId: "whiskey", Place: "mike", State: "down", Tally: proto.Int32(4),
	}
	if got := actors["bravo"].GetReferences()["ref"]; !proto.Equal(got, want) {
		t.Errorf("bravo holds %v, want %v", got, want)
	}
	if got := actors["alpha"].GetResources()["pep"].GetCurrent(); got != 3 {
		t.Errorf("pep stands at %d, want 3", got)
	}
	head, state := tb.head(t), tb.dump(t)
	if r := tb.use(t, "hand", "again"); r.GetOk() || tb.head(t) != head {
		t.Errorf("an item that left is used again: %v", r)
	}
	if err := tb.c.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := campaign.Open(tb.dir)
	if err != nil {
		t.Fatal(err)
	}
	tb.c = again
	if got := tb.dump(t); got != state {
		t.Errorf("the log folds again to\n%s\nwant\n%s", got, state)
	}
}

// VTT-1499
func TestQAItemEffectsTheRouteServesTheTallyUsage(t *testing.T) {
	tb := qfxGatewayTable(t)
	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodGet, tb.url+"/api/ruleset", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tb.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		Abilities []struct {
			ID    string         `json:"id"`
			Usage map[string]any `json:"usage"`
		} `json:"abilities"`
		Sheet []struct {
			Sections []struct {
				Kind      string           `json:"kind"`
				Abilities []map[string]any `json:"abilities"`
			} `json:"sections"`
		} `json:"sheet"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{
		"hand": {"kind": "tally", "cost": 2.0}, "dear": {"kind": "tally", "cost": 8.0},
		"burn": {"kind": "atWill"}, "lose": {"kind": "atWill"}, "make": {"kind": "atWill"},
	}
	served := map[string]map[string]any{}
	for _, a := range got.Abilities {
		served[a.ID] = a.Usage
	}
	if !reflect.DeepEqual(served, want) {
		t.Errorf("the usages served are %v, want %v", served, want)
	}
	shown := got.Sheet[0].Sections[1]
	wantShown := []map[string]any{{"kind": "tally"}, {"kind": "atWill"}}
	if shown.Kind != "abilities" || !reflect.DeepEqual(shown.Abilities, wantShown) {
		t.Errorf("the section served is %+v, want %v", shown, wantShown)
	}
}
