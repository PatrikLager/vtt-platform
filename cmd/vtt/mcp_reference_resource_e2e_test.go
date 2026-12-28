package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var tangoRulesetFiles = map[string]string{
	"ruleset.json": `{
  "id": "tango-table", "name": "Tango Table", "format_version": "3", "version": "1",
  "properties": [
    {"key": "quebec", "type": "number", "name": "Quebec", "description": "A number both forms list."},
    {"key": "romeo", "type": "number", "name": "Romeo", "description": "Another number both forms list."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "What india and juliet spend.",
     "default_max_expr": "2", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "The first form.", "properties": ["quebec", "romeo"]},
    {"key": "yankee", "name": "Yankee", "description": "The second form.", "properties": ["quebec", "romeo"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Holds either form, more than once.",
     "forms": ["zulu", "yankee"], "copies": true},
    {"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": ["yankee"], "states": ["lima"]},
    {"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true}
  ]
}`,
	"atoms/reach.json": `{"id": "reach", "params": [{"name": "reach", "kind": "int"}],
  "provides": ["reach"], "consumes": [],
  "contributes": [{"kind": "targeting", "range": "{reach}", "max_targets": 1}]}`,
	"atoms/nudge.json": `{"id": "nudge", "params": [{"name": "amount", "kind": "expr"}],
  "provides": [], "consumes": [],
  "contributes": [{"kind": "outcome", "key": null, "branch": "always",
    "effects": [{"resource_change": {"resource": "tango", "delta_expr": "{amount}"}}]}]}`,
	"abilities/india.json": `{"id": "india", "name": "India", "usage": {"limited": {"resource": "tango", "cost": 1}},
  "item": {"place": "kilo", "form": "yankee"},
  "compose": [{"atom": "reach", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "@item.romeo"}}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet", "usage": {"limited": {"resource": "tango", "cost": 1}},
  "item": {"place": "mike", "form": "zulu"},
  "compose": [{"atom": "reach", "bind": {"reach": "@item.romeo"}}, {"atom": "nudge", "bind": {"amount": "1"}}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
  "values": {"quebec": 2, "romeo": 6}}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.", "form": "yankee",
  "values": {"quebec": 1, "romeo": 4}}`,
	"guide.md": "guide",
}

// Keep india and juliet both spending tango: a removal keeps a resource
// another ability the sheet holds spends.
func tangoRulesetDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range tangoRulesetFiles {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Keep ada holding delta in kilo, the item india draws, and bo holding juliet
// and the tango a use of india changes.
func mcpTangoFixture(t *testing.T) *mcpAbilitySession {
	t.Helper()
	fx := startMCPFixtureWithRuleset(t, tangoRulesetDir(t))
	cs, cleanup := startMCPSession(t, fx.wsURL, fx.agentToken)
	t.Cleanup(cleanup)
	s := &mcpAbilitySession{t: t, cs: cs}
	s.mustSucceed("start_session", map[string]any{"name": "tango"})
	s.mustSucceed("load_map", map[string]any{"mapId": tavernSceneID})
	s.mustSucceed("add_team", map[string]any{"teamId": "cast", "name": "The Cast"})
	s.mustSucceed("add_actor", map[string]any{"actor": map[string]any{"actorId": "ada", "name": "Ada",
		"kind": "ACTOR_KIND_NON_PARTY", "teamId": "cast", "references": map[string]any{
			"k": map[string]any{"entryId": "delta", "place": "kilo", "state": "lima"}}}})
	s.mustSucceed("add_actor", map[string]any{"actor": map[string]any{"actorId": "bo", "name": "Bo",
		"kind": "ACTOR_KIND_NON_PARTY", "teamId": "cast", "references": map[string]any{
			"r-juliet": map[string]any{"entryId": "juliet", "place": "november"}},
		"resources": map[string]any{"tango": map[string]any{"current": 0, "max": 99}}}})
	for actor, x := range map[string]int{"ada": 0, "bo": 1} {
		s.mustSucceed("place_token", map[string]any{"tokenId": "tok-" + actor, "sceneId": tavernSceneID,
			"actorId": actor, "position": map[string]any{"x": x, "y": 0}})
	}
	return s
}

// batch calls tool with args, wants it accepted, waits until get_state holds
// the n events it appended, and answers ada's references and resources then.
func (s *mcpAbilitySession) batch(tool string, args map[string]any, n int64) (map[string]any, map[string]any) {
	s.t.Helper()
	seq := s.appended(tool, args)
	state := waitForMCPHeadSequence(s.t, s.cs, seq+n-1)
	if head := int64(state["headSequence"].(float64)); head != seq+n-1 {
		s.t.Fatalf("%s appended up to %d from %d, want %d events", tool, head, seq, n)
	}
	ada, _ := state["Actors"].(map[string]any)["ada"].(map[string]any)
	refs, _ := ada["references"].(map[string]any)
	resources, _ := ada["resources"].(map[string]any)
	return refs, resources
}

func (s *mcpAbilitySession) useIndia() *mcpsdk.CallToolResult {
	s.t.Helper()
	return mustCallTool(s.t, s.cs, "use_ability", map[string]any{"actorId": "ada", "abilityId": "india",
		"referenceId": "k", "targetIds": []any{"bo"}})
}

func tangoIs(t *testing.T, what string, resources map[string]any, want map[string]any) {
	t.Helper()
	if got, _ := resources["tango"].(map[string]any); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: ada's tango is %v, want %v", what, got, want)
	}
}

// VTT-1126 VTT-1127 VTT-1132 VTT-1137
func TestMCPAnAbilityAddedWithItsResourceIsUsedAndRemovedWithIt(t *testing.T) {
	s := mcpTangoFixture(t)
	india := map[string]any{"entryId": "india", "place": "november"}
	s.refused("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-india", "reference": india},
		`ability \"india\" spends resource \"tango\", which the sheet does not hold`)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: "add_reference", Arguments: map[string]any{
		"actorId": "ada", "referenceId": "r-india", "reference": india,
		"resources": map[string]any{"tango": map[string]any{"max": 2}}}})
	if want := `actor "ada": resources.tango.current`; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("an addition with its current left out answered %v, want an error containing %s", err, want)
	}

	refs, resources := s.batch("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-india",
		"reference": india, "resources": map[string]any{"tango": map[string]any{"current": 1, "max": 2}}}, 2)
	if _, holds := refs["r-india"]; !holds {
		t.Fatalf("after the addition ada's references are %v, want r-india among them", refs)
	}
	tangoIs(t, "after the addition", resources, map[string]any{"current": float64(1), "max": float64(2)})
	if res := s.useIndia(); res.IsError || toolCommandResult(t, res)["ok"] != true {
		t.Fatalf("a use of india after its addition answered isError=%v %s, want it resolved",
			res.IsError, toolResultText(t, res))
	}

	refs, resources = s.batch("remove_reference", map[string]any{"actorId": "ada", "referenceId": "r-india"}, 2)
	if _, holds := refs["r-india"]; holds || resources["tango"] != nil {
		t.Fatalf("after the removal ada holds %v and %v, want neither r-india nor tango", refs, resources)
	}
	if res := s.useIndia(); !res.IsError || !strings.Contains(toolResultText(t, res), `does not name ability \"india\"`) {
		t.Fatalf("a use of india after its removal answered isError=%v %s, want it refused",
			res.IsError, toolResultText(t, res))
	}
	s.refused("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-india", "reference": india},
		`\"tango\"`)
	_, resources = s.batch("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-india",
		"reference": india, "resources": map[string]any{"tango": map[string]any{"current": 0, "max": 2}}}, 2)
	tangoIs(t, "after an addition at 0", resources, map[string]any{"max": float64(2)})
}

// VTT-1131 VTT-1132
func TestMCPARemovalKeepsAResourceAnotherAbilityTheSheetHoldsSpends(t *testing.T) {
	s := mcpTangoFixture(t)
	_, resources := s.batch("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-india",
		"reference": map[string]any{"entryId": "india", "place": "november"},
		"resources": map[string]any{"tango": map[string]any{"current": 2, "max": 2}}}, 2)
	tangoIs(t, "after the addition", resources, map[string]any{"current": float64(2), "max": float64(2)})
	s.batch("add_reference", map[string]any{"actorId": "ada", "referenceId": "r-juliet",
		"reference": map[string]any{"entryId": "juliet", "place": "november"}}, 1)
	if res := s.useIndia(); res.IsError || toolCommandResult(t, res)["ok"] != true {
		t.Fatalf("a use of india answered isError=%v %s, want it resolved", res.IsError, toolResultText(t, res))
	}
	_, resources = s.batch("remove_reference", map[string]any{"actorId": "ada", "referenceId": "r-india"}, 1)
	tangoIs(t, "after india's removal", resources, map[string]any{"current": float64(1), "max": float64(2)})
	refs, resources := s.batch("remove_reference", map[string]any{"actorId": "ada", "referenceId": "r-juliet"}, 2)
	want := map[string]any{"k": map[string]any{"entry_id": "delta", "place": "kilo", "state": "lima"}}
	if !reflect.DeepEqual(refs, want) || resources != nil {
		t.Fatalf("after juliet's removal ada holds %v and %v, want %v and no resource", refs, resources, want)
	}
}
