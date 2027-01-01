package gateway_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const itemRouteManifest = `{
  "id": "item-route", "name": "Item Route", "format_version": "7", "version": "1",
  "properties": [
    {"key": "quebec", "type": "number", "name": "Quebec", "description": "A number both forms list."},
    {"key": "romeo", "type": "number", "name": "Romeo", "description": "Another number both forms list."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "What an ability changes.",
     "default_max_expr": "2", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "The first form.", "properties": ["quebec", "romeo"]},
    {"key": "yankee", "name": "Yankee", "description": "The second form.", "properties": ["quebec", "romeo"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Holds either form, more than once.",
     "forms": ["zulu", "yankee"], "copies": true, "others_may_choose": false},
    {"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true}
  ]
}`

var itemRouteFiles = map[string]string{
	"abilities/golf.json": `{"id": "golf", "name": "Golf", "usage": "at_will",
  "item": {"place": "mike", "form": "zulu"},
  "targeting": {"range": 1, "max_targets": 1},
  "procedure": [{"each": "target", "steps": [
    {"effect": "resource_change", "resource": "tango", "by": "@item.quebec", "on": "target"}]}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "targeting": {"range": 0, "max_targets": 1},
  "procedure": [{"each": "target", "steps": [
    {"effect": "resource_change", "resource": "tango", "by": "1", "on": "target"}]}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet", "usage": "at_will",
  "item": {"place": "mike", "form": "zulu"},
  "targeting": {"range": "@item.romeo", "max_targets": 1},
  "procedure": [{"each": "target", "steps": [
    {"effect": "resource_change", "resource": "tango", "by": "1", "on": "target"}]}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
  "values": {"quebec": 2, "romeo": 6}}`,
	"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot", "description": "A zulu extending echo.",
  "form": "zulu", "extends": "echo", "values": {"romeo": 8}}`,
	"guide.md":     "guide",
	"ruleset.json": itemRouteManifest,
}

var itemRouteAbilities = []string{"golf", "hotel", "juliet"}

// Keep each ability's reach and item as the tests below assume, or an absence
// they check is the fixture's and not the route's.
func itemRouteRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range itemRouteFiles {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs := qaRRLoad(t, dir)
	want := map[string]rules.Targeting{
		"golf":   {Range: 1, MaxTargets: 1},
		"hotel":  {Range: 0, MaxTargets: 1},
		"juliet": {MaxTargets: 1, RangeFrom: "romeo"},
	}
	for id, targeting := range want {
		if got := rs.Compiled[id].Targeting; !reflect.DeepEqual(got, targeting) {
			t.Fatalf("fixture: %s targets %+v, want %+v", id, got, targeting)
		}
	}
	if rs.Compiled["hotel"].Item != nil || rs.Compiled["golf"].Item == nil || rs.Compiled["juliet"].Item == nil {
		t.Fatal("fixture: golf and juliet must name an item and hotel none")
	}
	return rs
}

func itemRouteServe(t *testing.T) *qacrTable {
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
	tokens := map[string]string{}
	mint := func(role string, r identity.Role) string {
		tok, id, err := ids.CreateInvite("item-route-"+role, r)
		if err != nil {
			t.Fatalf("CreateInvite %s: %v", role, err)
		}
		tokens[role] = tok
		return id
	}
	dmID := mint("dm", identity.RoleDM)
	mint("agent", identity.RoleAgent)
	playerID := mint("player", identity.RoleSpectator)
	mint("spectator", identity.RoleSpectator)

	references := map[string]*vttv1.Reference{}
	for _, id := range itemRouteAbilities {
		references["ref-"+id] = &vttv1.Reference{EntryId: id, Place: "november"}
	}
	stamp := func(env *vttv1.Envelope) *vttv1.Envelope {
		env.EventId = qacrEventID(t)
		env.OccurredAt = timestamppb.Now()
		env.ParticipantId = dmID
		env.ActorRole = string(identity.RoleDM)
		return env
	}
	if _, err := c.AppendBatch([]*vttv1.Envelope{
		stamp(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: "item-route-piece", Name: "Piece", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
				References: references},
		}}}),
		stamp(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: "item-route-piece", ParticipantId: playerID, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		}}}),
	}); err != nil {
		t.Fatalf("grant the player an actor: %v", err)
	}

	hs := httptest.NewServer(gateway.New(c, ids).WithRuleset(itemRouteRuleset(t)).Handler())
	t.Cleanup(func() {
		hs.Close()
		_ = c.Close()
		_ = ids.Close()
	})
	tb := &qacrTable{url: hs.URL, tokens: tokens, ids: ids}
	tb.requireRoles(t)
	return tb
}

var itemRouteAbilityReaders = []string{"dm", "agent", "player"}

func itemRouteAbilitiesOf(t *testing.T, tb *qacrTable, role string) map[string]map[string]json.RawMessage {
	t.Helper()
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(tb.readRuleset(t, role)["abilities"], &list); err != nil {
		t.Fatalf("%s: abilities: %v", role, err)
	}
	byID := map[string]map[string]json.RawMessage{}
	for _, a := range list {
		var id string
		if err := json.Unmarshal(a["id"], &id); err != nil {
			t.Fatalf("%s: ability id %s: %v", role, a["id"], err)
		}
		byID[id] = a
	}
	got := make([]string, 0, len(byID))
	for id := range byID {
		got = append(got, id)
	}
	slices.Sort(got)
	if !slices.Equal(got, itemRouteAbilities) {
		t.Fatalf("%s reads abilities %v, want %v", role, got, itemRouteAbilities)
	}
	return byID
}

// VTT-1098
func TestEachRoleReadingAbilitiesReadsAnAbilitysItemAndNoItemForOneNamingNone(t *testing.T) {
	tb := itemRouteServe(t)
	want := map[string]string{"place": "mike", "form": "zulu"}
	for _, role := range itemRouteAbilityReaders {
		abilities := itemRouteAbilitiesOf(t, tb, role)
		for _, id := range []string{"golf", "juliet"} {
			raw, ok := abilities[id]["item"]
			if !ok {
				t.Errorf("%s: %s answers no item, want %v", role, id, want)
				continue
			}
			var got map[string]string
			if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s answers item %s (%v), want %v", role, id, raw, err, want)
			}
		}
		if raw, ok := abilities["hotel"]["item"]; ok {
			t.Errorf("%s: hotel, naming no item, answers item %s, want the key absent", role, raw)
		}
	}
}

// VTT-1099
func TestEveryRoleReadsWhetherAPlaceHoldsAbilitiesAndSuchAPlacesFormsAsAnEmptyList(t *testing.T) {
	tb := itemRouteServe(t)
	want := map[string][2]string{
		"mike":     {"false", `["zulu","yankee"]`},
		"november": {"true", "[]"},
	}
	for _, role := range qacrRoles {
		var places []map[string]json.RawMessage
		if err := json.Unmarshal(tb.readRuleset(t, role)["places"], &places); err != nil || len(places) != len(want) {
			t.Fatalf("%s: places %v (%v), want %d", role, places, err, len(want))
		}
		for _, p := range places {
			var key string
			_ = json.Unmarshal(p["key"], &key)
			w, known := want[key]
			if !known {
				t.Errorf("%s: place %q is not the fixture's", role, key)
				continue
			}
			if got, ok := p["abilities"]; !ok || string(got) != w[0] {
				t.Errorf("%s: place %s answers abilities %s (present %v), want %s", role, key, got, ok, w[0])
			}
			if got := string(p["forms"]); got != w[1] {
				t.Errorf("%s: place %s answers forms %s, want %s", role, key, got, w[1])
			}
		}
	}
}

// VTT-1100
func TestAnAbilityWhoseRangeIsItsItemsAnswersRangeFromAndNoRange(t *testing.T) {
	tb := itemRouteServe(t)
	for _, role := range itemRouteAbilityReaders {
		abilities := itemRouteAbilitiesOf(t, tb, role)
		juliet := abilities["juliet"]
		if got := string(juliet["rangeFrom"]); got != `"romeo"` {
			t.Errorf("%s: juliet answers rangeFrom %s, want \"romeo\"", role, got)
		}
		if raw, ok := juliet["range"]; ok {
			t.Errorf("%s: juliet, whose range is its item's, answers range %s, want the key absent", role, raw)
		}
		for id, want := range map[string]string{"golf": "1", "hotel": "0"} {
			if got, ok := abilities[id]["range"]; !ok || string(got) != want {
				t.Errorf("%s: %s answers range %s (present %v), want %s", role, id, got, ok, want)
			}
			if raw, ok := abilities[id]["rangeFrom"]; ok {
				t.Errorf("%s: %s answers rangeFrom %s, want the key absent", role, id, raw)
			}
		}
	}
}

// VTT-1499
func TestAnAbilityThatSpendsItsItemAnswersWhatItTakes(t *testing.T) {
	rs := itemRouteRuleset(t)
	rs.Compiled["golf"].Usage = rules.Usage{Tally: &rules.TallyUsage{Cost: 3}}
	tb := qacrServe(t, rs)
	for _, role := range []string{"dm", "agent"} {
		golf := itemRouteAbilitiesOf(t, tb, role)["golf"]
		if got := decodedJSON(t, golf["usage"]); !reflect.DeepEqual(got, decodedJSON(t, []byte(`{"kind": "tally", "cost": 3}`))) {
			t.Errorf("%s reads golf's usage as %v", role, got)
		}
	}
}
