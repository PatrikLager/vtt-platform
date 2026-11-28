package gateway_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const byRefManifest = `{
  "id": "by-reference", "name": "By Reference", "format_version": "3", "version": "1",
  "properties": [
    {"key": "quebec", "type": "number", "name": "Quebec", "description": "A number both forms list."},
    {"key": "romeo", "type": "number", "name": "Romeo", "description": "Another number both forms list."},
    {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number no form lists."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "What india spends and each use changes.",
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
}`

var byRefFiles = map[string]string{
	"ruleset.json": byRefManifest,
	"atoms/delivery.json": `{"id": "delivery", "params": [{"name": "reach", "kind": "int"}],
  "provides": ["delivery"], "consumes": [],
  "contributes": [{"kind": "targeting", "range": "{reach}", "max_targets": 1}]}`,
	"atoms/item-roll.json": `{"id": "item-roll", "params": [], "provides": ["strike"], "consumes": ["delivery"],
  "contributes": [{"kind": "resolution", "key": "strike", "roll": "1d20 + @item.quebec", "vs": "@target.sierra",
    "branches": ["hit", "miss"]}]}`,
	"atoms/item-damage.json": `{"id": "item-damage", "params": [], "provides": [], "consumes": ["strike"],
  "contributes": [{"kind": "outcome", "key": "strike", "branch": "hit",
    "effects": [{"resource_change": {"resource": "tango", "delta_expr": "(@item.quebec)d(@item.romeo)"}}]}]}`,
	"atoms/nudge.json": `{"id": "nudge", "params": [{"name": "amount", "kind": "expr"}], "provides": [], "consumes": [],
  "contributes": [{"kind": "outcome", "key": null, "branch": "always",
    "effects": [{"resource_change": {"resource": "tango", "delta_expr": "{amount}"}}]}]}`,
	"abilities/golf.json": `{"id": "golf", "name": "Golf", "usage": "at_will", "item": {"place": "mike", "form": "zulu"},
  "compose": [{"atom": "delivery", "bind": {"reach": 1}}, {"atom": "item-roll", "bind": {}},
    {"atom": "item-damage", "bind": {}}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "compose": [{"atom": "delivery", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "1"}}]}`,
	"abilities/india.json": `{"id": "india", "name": "India", "usage": {"limited": {"resource": "tango", "cost": 1}},
  "item": {"place": "kilo", "form": "yankee"},
  "compose": [{"atom": "delivery", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "@item.romeo"}}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
  "values": {"quebec": 2, "romeo": 6}}`,
	"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot", "description": "A zulu extending echo.",
  "form": "zulu", "extends": "echo", "values": {"romeo": 8}}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.", "form": "yankee",
  "values": {"quebec": 1, "romeo": 4}}`,
	"guide.md": "guide",
}

func byRefRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range byRefFiles {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

// abilityRefs is a sheet's references holding each of ids in place, each
// reference's id its ability's id.
func abilityRefs(place string, ids ...string) map[string]*vttv1.Reference {
	refs := make(map[string]*vttv1.Reference, len(ids))
	for _, id := range ids {
		refs[id] = &vttv1.Reference{EntryId: id, Place: place}
	}
	return refs
}

func byRefAbility(id string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: id, Place: "november"}
}

// byRefSheet is every reference a1 may hold in these tests: one per way a use's
// reference can fit or fail.
var byRefSheet = map[string]*vttv1.Reference{
	"r-golf":       byRefAbility("golf"),
	"r-hotel":      byRefAbility("hotel"),
	"r-india":      byRefAbility("india"),
	"r-echo":       {EntryId: "echo", Place: "mike"},
	"r-foxtrot":    {EntryId: "foxtrot", Place: "mike"},
	"r-delta":      {EntryId: "delta", Place: "kilo", State: "lima"},
	"r-delta-mike": {EntryId: "delta", Place: "mike"},
}

// byRefTable serves byRefRuleset with a1, the player's, holding refs and, when
// tango is set, that resource, beside b1, which every use targets.
func byRefTable(t *testing.T, refs map[string]*vttv1.Reference, tango bool, extra ...proto.Message) *gwFixture {
	t.Helper()
	f := newGWFixtureServing(t, byRefRuleset(t))
	msgs := []proto.Message{
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "b1", Name: "Bo", Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
			Attributes: map[string]int32{"sierra": 0}, Resources: map[string]*vttv1.Resource{"tango": {Current: 0, Max: 99}}}},
		&vttv1.TokenPlaced{TokenId: "tb1", SceneId: "scn1", ActorId: "b1", Position: &vttv1.GridPosition{X: 4, Y: 7}},
	}
	if tango {
		msgs = append(msgs, &vttv1.ResourceAdded{ActorId: "a1", Resource: "tango", Value: &vttv1.Resource{Current: 2, Max: 2}})
	}
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		msgs = append(msgs, &vttv1.ReferenceAdded{ActorId: "a1", ReferenceId: id, Reference: refs[id]})
	}
	appendEvents(t, f.campaign, append(msgs, extra...)...)
	return f
}

func byRefUse(ability, reference string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
		ActorId: "a1", AbilityId: ability, TargetIds: []string{"b1"}, ReferenceId: reference}}}
}

var byRefRoles = []string{"dm", "agent", "player"}

func (f *gwFixture) tokenOf(role string) string {
	return map[string]string{"dm": f.dmToken, "agent": f.agentToken, "player": f.playerToken}[role]
}

func byRefSend(t *testing.T, conn *websocket.Conn, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t.Helper()
	sendCommand(t, conn, cmd)
	return readResult(t, conn)
}

// requireRefused fails unless cmd, sent as role, is refused in want and the log
// head stays where it was.
func requireRefused(t *testing.T, f *gwFixture, role string, cmd *vttv1.ClientCommand, want string) {
	t.Helper()
	before := f.head(t)
	if r := byRefSend(t, f.dial(f.tokenOf(role), 0), cmd); r.GetOk() || r.GetError() != want {
		t.Fatalf("the %s's %v answered %+v, want the refusal %q", role, cmd.GetUseAbility(), r, want)
	}
	if after := f.head(t); after != before {
		t.Fatalf("the %s's refused use moved the head from %d to %d", role, before, after)
	}
}

func requireResolved(t *testing.T, f *gwFixture, role string, cmd *vttv1.ClientCommand) {
	t.Helper()
	if r := byRefSend(t, f.dial(f.tokenOf(role), 0), cmd); !r.GetOk() {
		t.Fatalf("the %s's %v answered %+v, want it resolved", role, cmd.GetUseAbility(), r)
	}
}

func notNamed(ability string) string {
	return `gateway: use_ability: actor "a1" does not name ability "` + ability + `"`
}

// VTT-1103
func TestEachRoleIsRefusedAUseOfAnAbilityTheSheetHoldsByNoReference(t *testing.T) {
	without := func(drop string) map[string]*vttv1.Reference {
		refs := map[string]*vttv1.Reference{}
		for id, r := range byRefSheet {
			if id != drop {
				refs[id] = r
			}
		}
		return refs
	}
	misplaced := without("r-golf")
	misplaced["r-golf"] = &vttv1.Reference{EntryId: "golf", Place: "mike"}
	for _, c := range []struct {
		name  string
		refs  map[string]*vttv1.Reference
		extra []proto.Message
	}{
		{"named only in ability_ids", without("r-golf"), []proto.Message{&vttv1.AbilityGiven{ActorId: "a1", AbilityId: "golf"}}},
		{"referenced in a place of entries", misplaced, nil},
		{"held nowhere", without("r-golf"), nil},
	} {
		for _, role := range byRefRoles {
			t.Run(c.name+"/"+role, func(t *testing.T) {
				f := byRefTable(t, c.refs, true, c.extra...)
				for _, ref := range []string{"r-echo", "", "r-nope", "r-delta-mike"} {
					requireRefused(t, f, role, byRefUse("golf", ref), notNamed("golf"))
				}
			})
		}
	}
}

// VTT-1103
func TestEachRoleIsRefusedEachWayAUsesReferenceDoesNotFitAnAbilityTheSheetHolds(t *testing.T) {
	for _, role := range byRefRoles {
		t.Run(role, func(t *testing.T) {
			f := byRefTable(t, byRefSheet, true)
			for _, c := range []struct {
				cmd  *vttv1.ClientCommand
				want string
			}{
				{byRefUse("golf", ""), `rules: resolve: actor "a1" uses ability "golf" naming no reference, ` +
					`and the ability draws an item of form "zulu" from place "mike"`},
				{byRefUse("golf", "r-nope"), `rules: resolve: actor "a1" uses ability "golf" through reference ` +
					`"r-nope", which the actor's sheet does not hold`},
				{byRefUse("india", "r-delta-mike"), `rules: resolve: actor "a1" uses ability "india" through ` +
					`reference "r-delta-mike", which is in place "mike", not "kilo"`},
				{byRefUse("golf", "r-delta-mike"), `rules: resolve: actor "a1" uses ability "golf" through ` +
					`reference "r-delta-mike", whose entry "delta" is not of form "zulu"`},
				{byRefUse("hotel", "r-echo"), `rules: resolve: actor "a1" uses ability "hotel" through reference ` +
					`"r-echo", and the ability draws no item`},
			} {
				requireRefused(t, f, role, c.cmd, c.want)
			}
			for _, cmd := range []*vttv1.ClientCommand{
				byRefUse("golf", "r-echo"), byRefUse("golf", "r-foxtrot"), byRefUse("india", "r-delta"), byRefUse("hotel", ""),
			} {
				requireResolved(t, f, role, cmd)
			}
		})
	}
}

// VTT-1104
func TestAUseResolvesThroughEachFittingReferenceAndIsRefusedOnceItIsRemovedOrMoved(t *testing.T) {
	f := byRefTable(t, byRefSheet, true)
	dm := f.dial(f.dmToken, 0)
	requireResolved(t, f, "player", byRefUse("golf", "r-echo"))
	requireResolved(t, f, "player", byRefUse("golf", "r-foxtrot"))
	requireResolved(t, f, "player", byRefUse("india", "r-delta"))

	if r := byRefSend(t, dm, removeReferenceCmd("a1", "r-echo")); !r.GetOk() {
		t.Fatalf("remove_reference r-echo: %+v", r)
	}
	requireRefused(t, f, "player", byRefUse("golf", "r-echo"),
		`rules: resolve: actor "a1" uses ability "golf" through reference "r-echo", which the actor's sheet does not hold`)
	requireResolved(t, f, "player", byRefUse("golf", "r-foxtrot"))

	if r := byRefSend(t, dm, changeReferenceCmd("a1", "r-delta", "mike", "")); !r.GetOk() {
		t.Fatalf("change_reference r-delta to mike: %+v", r)
	}
	requireRefused(t, f, "player", byRefUse("india", "r-delta"),
		`rules: resolve: actor "a1" uses ability "india" through reference "r-delta", which is in place "mike", not "kilo"`)
	if r := byRefSend(t, dm, changeReferenceCmd("a1", "r-delta", "kilo", "lima")); !r.GetOk() {
		t.Fatalf("change_reference r-delta back to kilo: %+v", r)
	}
	requireResolved(t, f, "player", byRefUse("india", "r-delta"))
}

// VTT-1110
func TestEachRoleIsRefusedALimitedAbilityHeldByReferenceWithoutTheResourceItSpends(t *testing.T) {
	for _, role := range byRefRoles {
		t.Run(role, func(t *testing.T) {
			f := byRefTable(t, byRefSheet, false)
			requireRefused(t, f, role, byRefUse("india", "r-delta"),
				`rules: resolve: actor "a1" has no resource "tango" required by ability "india"'s usage cost`)
			requireResolved(t, f, role, byRefUse("golf", "r-echo"))
		})
	}
}
