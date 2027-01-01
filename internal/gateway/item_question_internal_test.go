package gateway

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const takingManifest = `{"id": "taking", "name": "Taking", "format_version": "7", "version": "1", "aim_by_team": true,
  "properties": [{"key": "alfa", "type": "number", "name": "Alfa", "description": "A number."},
    {"key": "victor", "type": "resource", "name": "Victor", "description": "A resource."},
    {"key": "whiskey", "type": "resource", "name": "Whiskey", "description": "A resource."}],
  "forms": [{"key": "zulu", "name": "Zulu", "description": "A form.", "tally": {"name": "drops", "description": "What is left."}}],
  "places": [{"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true},
    {"key": "mike", "name": "Mike", "description": "Shown.", "forms": ["zulu"], "copies": true, "others_may_choose": true},
    {"key": "kilo", "name": "Kilo", "description": "Hidden.", "forms": ["zulu"], "copies": true, "others_may_choose": false}]}`

// takingTable is newAskingTable's under a ruleset with lift, which its target
// does not notice, and wrest, which it does. Bram holds a and b in mike and h
// in kilo, and eli is a party member too.
func takingTable(t *testing.T) *askingTable {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"guide.md": "# Taking\n", "ruleset.json": takingManifest,
		"catalogue/echo.json":    `{"id": "echo", "name": "Echo", "description": "An entry.", "form": "zulu"}`,
		"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot", "description": "An entry.", "form": "zulu"}`}
	for id, noticed := range map[string]bool{"lift": false, "wrest": true} {
		files["abilities/"+id+".json"] = fmt.Sprintf(`{"id": %q, "name": %q, "usage": "at_will", "noticed": %v,
  "aim_at": ["own_team", "allied", "neutral", "enemy"], "targeting": {"range": 2, "max_targets": 1}, "procedure": [
  {"each": "target", "steps": [{"input": "item", "ask": "caster", "question": "Which?", "sheet": "target", "places": ["kilo", "mike"], "as": "pick"},
    {"effect": "move_item", "item": "pick", "to": "caster", "place": "kilo"}]}]}`, id, id, noticed)
	}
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
		t.Fatal(err)
	}
	tb := newAskingTable(t)
	tb.s = tb.s.WithRuleset(rs)
	tb.ok(tb.dm, tb.grant("eli", tb.spectator))
	hold := func(actorID, id, entry, place string, tally *int32) {
		tb.ok(tb.dm, &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddReference{AddReference: &vttv1.AddReference{
			ActorId: actorID, ReferenceId: id, Reference: &vttv1.Reference{EntryId: entry, Place: place, Tally: tally}}}})
	}
	for _, id := range []string{"lift", "wrest"} {
		hold("ada", id, id, "november", nil)
	}
	for id, place := range map[string]string{"a": "mike", "b": "mike", "h": "kilo"} {
		hold("bram", id, "echo", place, proto.Int32(3))
	}
	return tb
}

// told is what actorID's own log gained past the first after entries.
func (tb *askingTable) told(actorID string, after int) []*vttv1.Envelope {
	tb.t.Helper()
	entries, err := tb.s.campaign.CharacterLog(actorID)
	if err != nil {
		tb.t.Fatal(err)
	}
	var out []*vttv1.Envelope
	for _, e := range entries[after:] {
		out = append(out, e.Env)
	}
	return out
}

// VTT-1505 VTT-1506 VTT-1508
func TestATakingIsToldAsItsRulesetStates(t *testing.T) {
	item := "a"
	given := &vttv1.Given{ReferenceId: &item}
	const changes = "reference_removed reference_added"
	const whole = "ruleset_named use_asked use_replied ability_used " + changes
	for ability, bram := range map[string]string{"lift": "ruleset_named " + changes, "wrest": whole} {
		want := map[string]string{"ada": whole, "bram": bram, "eli": whole}
		t.Run(ability, func(t *testing.T) {
			tb := takingTable(t)
			logs := []string{"ada", "bram", "eli"}
			before := map[string]int{}
			for _, id := range logs {
				before[id] = len(tb.told(id, 0))
			}
			asked := tb.ok(tb.first, askUse("ada", ability, "bram"))
			offered := asked[len(asked)-1].GetUseAsked().GetQuestion().GetItems()
			if len(offered) != 2 || offered[0].GetReferenceId() != "a" || offered[1].GetReferenceId() != "b" {
				t.Fatalf("offered %v, want a and b of mike", offered)
			}
			hidden := "h"
			tb.refuses(tb.first, tb.reply(&vttv1.Given{ReferenceId: &hidden}), "That is not one of the choices.")
			tb.refuses(tb.dm, tb.reply(&vttv1.Given{ReferenceId: &hidden}), "That is not one of the choices.")
			tb.ok(tb.first, tb.reply(given))
			if got := tb.state().Actors["ada"].GetReferences()["a"]; got.GetPlace() != "kilo" || got.GetTally() != 3 {
				t.Errorf("ada holds %v, want the echo in kilo with its tally", got)
			}
			for _, id := range logs {
				log := tb.told(id, before[id])
				if got := kinds(log); got != want[id] {
					t.Errorf("%s's log gained %q, want %q", id, got, want[id])
				}
				for _, env := range log {
					if len(env.GetUseAsked().GetSoFar().GetUntoldActorIds())+len(env.GetUseReplied().GetUntoldActorIds())+len(env.GetAbilityUsed().GetUntoldActorIds()) > 0 {
						t.Errorf("%s's log names who is not told: %v", id, env)
					}
					named := len(env.GetUseAsked().GetQuestion().GetItems()) > 0 || env.GetUseReplied().GetGiven().GetReferenceId() != ""
					asks := env.GetUseAsked() != nil || env.GetUseReplied() != nil
					if named != (asks && id == "ada") {
						t.Errorf("%s's log says which item: %v", id, env)
					}
				}
			}
		})
	}
}
