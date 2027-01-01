package gateway_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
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

const qaIRManifestAdditions = `{
  "properties": [
    {"key": "quebec", "type": "number", "name": "Quebec",
     "description": "A number both forms list."},
    {"key": "romeo", "type": "number", "name": "Romeo",
     "description": "Another number both forms list."},
    {"key": "sierra", "type": "number", "name": "Sierra",
     "description": "A number no form lists."}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "A form.",
     "properties": ["quebec", "romeo"]},
    {"key": "yankee", "name": "Yankee", "description": "Another form.",
     "properties": ["quebec", "romeo"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Holds copies of both.",
     "forms": ["zulu", "yankee"], "copies": true, "others_may_choose": false},
    {"key": "november", "name": "November",
     "description": "Holds abilities.", "abilities": true},
    {"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.",
     "forms": ["yankee"], "states": ["lima"], "others_may_choose": false},
    {"key": "tango", "name": "Tango",
     "description": "Holds copies of abilities.", "abilities": true,
     "forms": [], "copies": true}
  ]
}`

var qaIRFiles = map[string]string{
	"catalogue/echo.json": `{"id": "echo", "name": "Echo",
	  "description": "A zulu.", "form": "zulu",
	  "values": {"quebec": 2, "romeo": 6}}`,
	"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot",
	  "description": "A zulu extending echo.", "form": "zulu",
	  "extends": "echo", "values": {"romeo": 8}}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta",
	  "description": "A yankee.", "form": "yankee",
	  "values": {"quebec": 3, "romeo": 4}}`,
	"abilities/papa.json": `{"id": "papa", "name": "Papa",
	  "description": "Drawn from mike, reaching its own squares.",
	  "usage": "at_will", "item": {"place": "mike", "form": "zulu"},
	  "targeting": {"range": 2, "max_targets": 1},
	  "procedure": [{"each": "target", "steps": [{"effect": "remove_condition",
	    "condition": "dazed-by-ale", "on": "target"}]}]}`,
	"abilities/oscar.json": `{"id": "oscar", "name": "Oscar",
	  "description": "Drawn from mike, reaching as far as its romeo.",
	  "usage": "at_will", "item": {"place": "mike", "form": "yankee"},
	  "targeting": {"range": "@item.romeo", "max_targets": 1},
	  "procedure": [{"each": "target", "steps": [{"effect": "remove_condition",
	    "condition": "dazed-by-ale", "on": "target"}]}]}`,
	"abilities/uniform.json": `{"id": "uniform", "name": "Uniform",
	  "description": "Drawn from kilo, reaching no square away.",
	  "usage": "at_will", "item": {"place": "kilo", "form": "yankee"},
	  "targeting": {"range": 0, "max_targets": 1},
	  "procedure": [{"each": "target", "steps": [{"effect": "remove_condition",
	    "condition": "dazed-by-ale", "on": "target"}]}]}`,
	"abilities/victor.json": `{"id": "victor", "name": "Victor",
	  "description": "Drawn from mike, reaching as far as its quebec.",
	  "usage": "at_will", "item": {"place": "mike", "form": "zulu"},
	  "targeting": {"range": "@item.quebec", "max_targets": 1},
	  "procedure": [{"each": "target", "steps": [{"effect": "remove_condition",
	    "condition": "dazed-by-ale", "on": "target"}]}]}`,
}

var qaIRAll = []string{
	"barge", "chair-swing", "fists", "mug-volley", "oscar", "papa", "sober-up",
	"splash-of-water", "tackle", "uniform", "victor",
}

var qaIRPlayers = []string{"fists", "oscar", "uniform"}

var qaIRItems = map[string]map[string]string{
	"papa":    {"place": "mike", "form": "zulu"},
	"oscar":   {"place": "mike", "form": "yankee"},
	"uniform": {"place": "kilo", "form": "yankee"},
	"victor":  {"place": "mike", "form": "zulu"},
}

var qaIRRangeFrom = map[string]string{"oscar": "romeo", "victor": "quebec"}

var qaIRRange = map[string]int{
	"barge": 1, "chair-swing": 1, "fists": 1, "mug-volley": 3, "papa": 2, "sober-up": 0,
	"splash-of-water": 1, "tackle": 1, "uniform": 0,
}

func qaIRRulesetDir(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "rulesets", "tavern-brawl")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "goldens" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if filepath.Dir(rel) == "abilities" {
			var ability map[string]any
			if err := json.Unmarshal(b, &ability); err != nil {
				return err
			}
			delete(ability, "aim_at")
			if b, err = json.Marshal(ability); err != nil {
				return err
			}
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatalf("copy tavern-brawl: %v", err)
	}
	path := filepath.Join(dst, "ruleset.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest, add map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(qaIRManifestAdditions), &add); err != nil {
		t.Fatal(err)
	}
	props, _ := manifest["properties"].([]any)
	manifest["properties"] = append(props, add["properties"].([]any)...)
	manifest["forms"] = add["forms"]
	manifest["places"] = add["places"]
	delete(manifest, "aim_by_team")
	out, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "catalogue"), 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, body := range qaIRFiles {
		if err := os.WriteFile(filepath.Join(dst, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func qaIRRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qaIRRulesetDir(t))
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

type qaIRTable struct {
	h      http.Handler
	tokens map[identity.Role]string
}

var qaIRRoles = []identity.Role{
	identity.RoleDM, identity.RoleAgent, identity.RolePlayer,
	identity.RoleSpectator,
}

func qaIREnvelope(n int, by string) *vttv1.Envelope {
	return &vttv1.Envelope{
		EventId:       fmt.Sprintf("qa-ir-%d", n),
		OccurredAt:    timestamppb.Now(),
		ActorRole:     string(identity.RoleDM),
		ParticipantId: by,
	}
}

func qaIRServe(t *testing.T, rs *rules.Ruleset) qaIRTable {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "campaign")
	if err := campaign.EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ids.Close() })
	tokens := map[identity.Role]string{}
	invite := func(name string, role identity.Role) (string, string) {
		tok, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatalf("CreateInvite %s: %v", name, err)
		}
		return tok, id
	}
	var dmID, playerID string
	tokens[identity.RoleDM], dmID = invite("Quinn", identity.RoleDM)
	tokens[identity.RoleAgent], _ = invite("Ada", identity.RoleAgent)
	tokens[identity.RolePlayer], playerID = invite("Pell", identity.RoleSpectator)
	tokens[identity.RoleSpectator], _ = invite("Sid", identity.RoleSpectator)

	ref := func(entry, place, state string) *vttv1.Reference {
		return &vttv1.Reference{EntryId: entry, Place: place, State: state}
	}
	held := &vttv1.Actor{
		ActorId: "whiskey",
		Name:    "Whiskey",
		Kind:    vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		References: map[string]*vttv1.Reference{
			"r-echo":    ref("echo", "mike", ""),
			"r-delta":   ref("delta", "mike", ""),
			"r-kilo":    ref("delta", "kilo", "lima"),
			"n-fists":   ref("fists", "november", ""),
			"n-oscar":   ref("oscar", "november", ""),
			"n-uniform": ref("uniform", "november", ""),
		},
	}
	other := &vttv1.Actor{
		ActorId: "xray",
		Name:    "Xray",
		Kind:    vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
	}
	var envs []*vttv1.Envelope
	for i, a := range []*vttv1.Actor{held, other} {
		env := qaIREnvelope(i, dmID)
		env.Payload = &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: a},
		}
		envs = append(envs, env)
	}
	grant := qaIREnvelope(2, dmID)
	grant.Payload = &vttv1.Envelope_ActorControlGranted{
		ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId:       "whiskey",
			ParticipantId: playerID,
			Kind:          vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		},
	}
	envs = append(envs, grant)
	for _, env := range envs {
		if _, err := c.Append(env); err != nil {
			t.Fatalf("append %s: %v", env.GetEventId(), err)
		}
	}
	srv := gateway.New(c, ids).WithRuleset(rs)
	return qaIRTable{h: srv.Handler(), tokens: tokens}
}

func qaIRRead(t *testing.T, tb qaIRTable, role identity.Role) map[string]json.RawMessage {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/ruleset", nil)
	req.Header.Set("Authorization", "Bearer "+tb.tokens[role])
	rec := httptest.NewRecorder()
	tb.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d, body %q", role, rec.Code, rec.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: decode: %v", role, err)
	}
	return body
}

func qaIRObjects(t *testing.T, raw json.RawMessage, key string) ([]string, map[string]map[string]json.RawMessage) {
	t.Helper()
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("decode list: %v in %s", err, raw)
	}
	order := []string{}
	byKey := map[string]map[string]json.RawMessage{}
	for _, obj := range list {
		var k string
		if err := json.Unmarshal(obj[key], &k); err != nil {
			t.Fatalf("decode %s: %v", key, err)
		}
		order = append(order, k)
		byKey[k] = obj
	}
	return order, byKey
}

func qaIRAbilities(t *testing.T, body map[string]json.RawMessage) ([]string, map[string]map[string]json.RawMessage) {
	t.Helper()
	return qaIRObjects(t, body["abilities"], "id")
}

func qaIRCompact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatalf("compact %q: %v", raw, err)
	}
	return b.String()
}

func qaIRWantItems(t *testing.T, role identity.Role, abilities map[string]map[string]json.RawMessage) {
	t.Helper()
	for id, ab := range abilities {
		raw, has := ab["item"]
		want, named := qaIRItems[id]
		if !named {
			if has {
				t.Errorf("%s: %s names no item and is answered item %s", role, id, raw)
			}
			continue
		}
		if !has {
			t.Errorf("%s: %s is answered no item, want %v", role, id, want)
			continue
		}
		var got map[string]string
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Errorf("%s: %s: item %s: %v", role, id, raw, err)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %s item = %v, want %v", role, id, got, want)
		}
	}
}

// VTT-1098, VTT-693.
func TestQAIRTheDMAndTheAgentReadEachAbilitysItemAndNoneWhereItNamesNone(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		order, abilities := qaIRAbilities(t, qaIRRead(t, tb, role))
		if !slices.Equal(order, qaIRAll) {
			t.Fatalf("%s: abilities %v, want %v", role, order, qaIRAll)
		}
		qaIRWantItems(t, role, abilities)
	}
}

// VTT-1098, VTT-1105.
func TestQAIRAPlayerReadsTheItemOfEachAbilityTheyAreAnswered(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	order, abilities := qaIRAbilities(t, qaIRRead(t, tb, identity.RolePlayer))
	if !slices.Equal(order, qaIRPlayers) {
		t.Fatalf("player: abilities %v, want %v", order, qaIRPlayers)
	}
	qaIRWantItems(t, identity.RolePlayer, abilities)
}

// VTT-692, VTT-1098.
func TestQAIRASpectatorIsAnsweredNoAbilityAsAnEmptyList(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	body := qaIRRead(t, tb, identity.RoleSpectator)
	if got := qaIRCompact(t, body["abilities"]); got != "[]" {
		t.Fatalf("spectator: abilities %s, want []", got)
	}
}

func qaIRWantRanges(t *testing.T, role identity.Role, abilities map[string]map[string]json.RawMessage) {
	t.Helper()
	for id, ab := range abilities {
		rawFrom, hasFrom := ab["rangeFrom"]
		rawRange, hasRange := ab["range"]
		if key, from := qaIRRangeFrom[id]; from {
			if hasRange {
				t.Errorf("%s: %s reaches from its item and is answered range %s", role, id, rawRange)
			}
			if !hasFrom {
				t.Errorf("%s: %s is answered no rangeFrom, want %q", role, id, key)
				continue
			}
			var got string
			if err := json.Unmarshal(rawFrom, &got); err != nil || got != key {
				t.Errorf("%s: %s rangeFrom = %s, want %q", role, id, rawFrom, key)
			}
			continue
		}
		if hasFrom {
			t.Errorf("%s: %s reaches its own range and is answered rangeFrom %s", role, id, rawFrom)
		}
		want, known := qaIRRange[id]
		if !known {
			t.Errorf("%s: %s is no ability of the fixture", role, id)
			continue
		}
		if !hasRange {
			t.Errorf("%s: %s is answered no range, want %d", role, id, want)
			continue
		}
		var got int
		if err := json.Unmarshal(rawRange, &got); err != nil || got != want {
			t.Errorf("%s: %s range = %s, want %d", role, id, rawRange, want)
		}
	}
}

// VTT-1100.
func TestQAIRAnAbilityReachingFromItsItemAnswersRangeFromAndNoRange(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent, identity.RolePlayer} {
		_, abilities := qaIRAbilities(t, qaIRRead(t, tb, role))
		qaIRWantRanges(t, role, abilities)
	}
}

// VTT-1100.
func TestQAIRTheDMReadsBothKindsOfReachSideBySide(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	_, abilities := qaIRAbilities(t, qaIRRead(t, tb, identity.RoleDM))
	for _, id := range []string{"papa", "victor", "uniform", "oscar", "sober-up"} {
		if _, ok := abilities[id]; !ok {
			t.Fatalf("DM is not answered %s", id)
		}
	}
	if got := qaIRCompact(t, abilities["uniform"]["range"]); got != "0" {
		t.Errorf("uniform range = %q, want 0", got)
	}
	if got := qaIRCompact(t, abilities["sober-up"]["range"]); got != "0" {
		t.Errorf("sober-up range = %q, want 0", got)
	}
	if _, has := abilities["victor"]["range"]; has {
		t.Errorf("victor shares papa's item and is answered a range")
	}
	if _, has := abilities["papa"]["rangeFrom"]; has {
		t.Errorf("papa shares victor's item and is answered a rangeFrom")
	}
}

// SPEC-012 "What /api/ruleset answers": an ability carries maxTargets.
func TestQAIRAnAbilityReachingFromItsItemKeepsItsMaxTargets(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	_, abilities := qaIRAbilities(t, qaIRRead(t, tb, identity.RoleDM))
	for id := range qaIRRangeFrom {
		raw, has := abilities[id]["maxTargets"]
		if !has {
			t.Errorf("%s is answered no maxTargets", id)
			continue
		}
		if got := qaIRCompact(t, raw); got != "1" {
			t.Errorf("%s maxTargets = %s, want 1", id, got)
		}
	}
}

type qaIRPlace struct {
	forms, states string
	copies        string
	abilities     string
}

func qaIRWantPlaces(t *testing.T, role identity.Role, body map[string]json.RawMessage, order []string, want map[string]qaIRPlace) {
	t.Helper()
	got, places := qaIRObjects(t, body["places"], "key")
	if !slices.Equal(got, order) {
		t.Fatalf("%s: places %v, want %v", role, got, order)
	}
	for key, w := range want {
		p := places[key]
		for field, v := range map[string]string{
			"forms": w.forms, "states": w.states,
			"copies": w.copies, "abilities": w.abilities,
		} {
			raw, has := p[field]
			if !has {
				t.Errorf("%s: place %s carries no %s, want %s", role, key, field, v)
				continue
			}
			if c := qaIRCompact(t, raw); c != v {
				t.Errorf("%s: place %s %s = %s, want %s", role, key, field, c, v)
			}
		}
	}
}

// VTT-1099, VTT-1052.
func TestQAIREveryRoleReadsWhetherEachPlaceHoldsAbilities(t *testing.T) {
	tb := qaIRServe(t, qaIRRuleset(t))
	order := []string{"mike", "november", "kilo", "tango"}
	want := map[string]qaIRPlace{
		"mike": {forms: `["zulu","yankee"]`, states: "[]",
			copies: "true", abilities: "false"},
		"november": {forms: "[]", states: "[]",
			copies: "false", abilities: "true"},
		"kilo": {forms: `["yankee"]`, states: `["lima"]`,
			copies: "false", abilities: "false"},
		"tango": {forms: "[]", states: "[]",
			copies: "true", abilities: "true"},
	}
	for _, role := range qaIRRoles {
		qaIRWantPlaces(t, role, qaIRRead(t, tb, role), order, want)
	}
}

// VTT-1099.
func TestQAIRTheCommittedFixturesPlaceOfAbilitiesIsServedWithNoForm(t *testing.T) {
	rs, err := rules.Load(filepath.Join("..", "rules", "testdata", "valid"))
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	tb := qaIRServe(t, rs)
	order := []string{"shelf", "hook", "november"}
	want := map[string]qaIRPlace{
		"shelf": {forms: `["crate"]`, states: `["stacked","loose"]`,
			copies: "true", abilities: "false"},
		"hook": {forms: `["crate"]`, states: "[]",
			copies: "false", abilities: "false"},
		"november": {forms: "[]", states: "[]",
			copies: "false", abilities: "true"},
	}
	for _, role := range qaIRRoles {
		qaIRWantPlaces(t, role, qaIRRead(t, tb, role), order, want)
	}
}
