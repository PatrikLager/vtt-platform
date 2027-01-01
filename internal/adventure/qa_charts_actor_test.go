package adventure_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qachManifest = `{ "id": "qach", "name": "QA charts", "format_version": "7", "version": "1",
  "properties": [
    { "key": "golf", "type": "number", "name": "Golf", "description": "A number." },
    { "key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.",
      "thresholds": [] },
    { "key": "quebec", "type": "category", "ordered": true,
      "name": "Quebec", "description": "An ordered one.",
      "values": [
        { "key": "zulu", "name": "Zulu" },
        { "key": "mike", "name": "Mike" },
        { "key": "alpha", "name": "Alpha" } ] },
    { "key": "romeo", "type": "category", "ordered": false,
      "name": "Romeo", "description": "One with no order.",
      "values": [ { "key": "oscar", "name": "Oscar" }, { "key": "november", "name": "November" } ] },
    { "key": "sierra", "type": "number", "per": "quebec",
      "name": "Sierra", "description": "A number per quebec." },
    { "key": "tango", "type": "number", "per": "quebec",
      "name": "Tango", "description": "An entry's number per quebec." },
    { "key": "uniform", "type": "category", "ordered": false,
      "name": "Uniform", "description": "An entry's category.",
      "values": [ { "key": "lima", "name": "Lima" }, { "key": "delta", "name": "Delta" } ] } ],
  "forms": [ { "key": "widget", "name": "Widget", "description": "A thing held.",
    "properties": ["tango", "uniform"] } ],
  "places": [
    { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true },
    { "key": "held", "name": "Held", "description": "What is held.", "forms": ["widget"], "others_may_choose": false } ] }`

func qachPut(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func qachRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	qachPut(t, dir, map[string]string{"ruleset.json": qachManifest, "guide.md": "# g\n"})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func qachAdventure(t *testing.T, sheet string) string {
	t.Helper()
	dir := t.TempDir()
	qachPut(t, dir, map[string]string{
		"adventure.json": `{ "id": "qach-adv", "name": "QA", "format_version": "1", "ruleset": "qach",
  "opening_narration": "It begins.",
  "teams": [ { "id": "ours", "name": "Ours" } ], "stances": [] }`,
		"guide.md": "# g\n",
		"scenes/room.json": `{ "id": "room", "name": "Room", "grid_width": 2, "grid_height": 1,
  "placements": [ { "token_id": "tok-one", "actor_id": "one", "x": 0, "y": 0 } ] }`,
		"actors/one.json": `{ "actor_id": "one", "name": "One", "kind": "party_member", "team": "ours",
  "attributes": { "golf": 2 }, "resources": { "kilo": { "current": 1, "max": 4 } }` + sheet + ` }`,
	})
	return dir
}

// VTT-1406, VTT-1412
func TestQACHAnAdventuresActorHoldsACategoryAndNumbersPerValue(t *testing.T) {
	rs := qachRuleset(t)
	if _, err := adventure.Load(qachAdventure(t, ``), rs); err != nil {
		t.Fatalf("an actor holding neither does not load: %v", err)
	}
	sheet := `, "categories": { "quebec": "alpha", "romeo": "oscar" },
  "per_value": { "sierra": { "zulu": 7, "mike": 0, "alpha": -3 } }`
	adv, err := adventure.Load(qachAdventure(t, sheet), rs)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	one := adv.Actors[0]
	wantCategories := map[string]string{"quebec": "alpha", "romeo": "oscar"}
	wantPer := map[string]map[string]int32{"sierra": {"zulu": 7, "mike": 0, "alpha": -3}}
	if !reflect.DeepEqual(one.Categories, wantCategories) || !reflect.DeepEqual(one.PerValue, wantPer) {
		t.Errorf("loaded categories %v and per value %v, want %v and %v",
			one.Categories, one.PerValue, wantCategories, wantPer)
	}
	batch, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var added *vttv1.Actor
	for _, env := range batch {
		if a := env.GetActorAdded(); a != nil {
			added = a.GetActor()
		}
	}
	if added == nil {
		t.Fatal("the compiled batch adds no actor")
	}
	want := &vttv1.Actor{
		Categories: wantCategories,
		PerValue: map[string]*vttv1.PerValue{
			"sierra": {Numbers: map[string]int32{"zulu": 7, "mike": 0, "alpha": -3}},
		},
	}
	got := &vttv1.Actor{Categories: added.GetCategories(), PerValue: added.GetPerValue()}
	if !proto.Equal(got, want) {
		t.Errorf("compiled categories and per value %v, want %v", got, want)
	}
	st := engine.NewState()
	for _, env := range batch {
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("the compiled batch does not fold: %v", err)
		}
	}
}

// VTT-1406, VTT-1412
func TestQACHAnAdventureWhoseActorsSheetDoesNotFitDoesNotLoad(t *testing.T) {
	rs := qachRuleset(t)
	whole := `"zulu": 7, "mike": 0, "alpha": -3`
	cases := map[string]struct {
		sheet string
		words []string
	}{
		"a category not declared":        {`, "categories": { "nowhere": "zulu" }`, []string{"nowhere"}},
		"a number held as a category":    {`, "categories": { "golf": "zulu" }`, []string{"golf"}},
		"a word that is no value":        {`, "categories": { "quebec": "oscar" }`, []string{"quebec", "oscar"}},
		"a value's name for its key":     {`, "categories": { "quebec": "Zulu" }`, []string{"quebec", "Zulu"}},
		"an empty word":                  {`, "categories": { "quebec": "" }`, []string{"quebec"}},
		"a number for the word":          {`, "categories": { "quebec": 1 }`, []string{"categories"}},
		"a category a form lists":        {`, "categories": { "uniform": "lima" }`, []string{"uniform"}},
		"a word that is no value of it":  {`, "per_value": { "sierra": { ` + whole + `, "oscar": 1 } }`, []string{"sierra", "oscar"}},
		"a value with no number":         {`, "per_value": { "sierra": { "zulu": 7, "alpha": -3 } }`, []string{"sierra", "mike"}},
		"no number at all":               {`, "per_value": { "sierra": {} }`, []string{"sierra"}},
		"per value under a plain number": {`, "per_value": { "golf": { ` + whole + ` } }`, []string{"golf"}},
		"per value under a category":     {`, "per_value": { "quebec": { ` + whole + ` } }`, []string{"quebec"}},
		"per value under no property":    {`, "per_value": { "nowhere": { ` + whole + ` } }`, []string{"nowhere"}},
		"per value a form lists":         {`, "per_value": { "tango": { ` + whole + ` } }`, []string{"tango"}},
		"per value as one number":        {`, "per_value": { "sierra": 3 }`, []string{"per_value"}},
		"a number that is a word":        {`, "per_value": { "sierra": { "zulu": "7", "mike": 0, "alpha": -3 } }`, []string{"per_value"}},
		"the camel-cased field":          {`, "perValue": { "sierra": { "numbers": { ` + whole + ` } } }`, []string{"perValue"}},
		"numbers under numbers":          {`, "per_value": { "sierra": { "numbers": { ` + whole + ` } } }`, []string{"per_value"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := adventure.Load(qachAdventure(t, c.sheet), rs)
			if err == nil {
				t.Fatal("the adventure loads")
			}
			for _, w := range append(c.words, "one.json") {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("refusal %q lacks %q", err, w)
				}
			}
		})
	}
	t.Run("held as one plain number", func(t *testing.T) {
		dir := qachAdventure(t, ``)
		qachPut(t, dir, map[string]string{
			"actors/one.json": `{ "actor_id": "one", "name": "One", "kind": "party_member", "team": "ours",
  "attributes": { "golf": 2, "sierra": 3 }, "resources": { "kilo": { "current": 1, "max": 4 } } }`,
		})
		_, err := adventure.Load(dir, rs)
		if err == nil {
			t.Fatal("the adventure loads")
		}
		if !strings.Contains(err.Error(), "sierra") || !strings.Contains(err.Error(), "one.json") {
			t.Errorf("refusal %q does not name the file and sierra", err)
		}
	})
	t.Run("a category held as a number", func(t *testing.T) {
		dir := qachAdventure(t, ``)
		qachPut(t, dir, map[string]string{
			"actors/one.json": `{ "actor_id": "one", "name": "One", "kind": "party_member", "team": "ours",
  "attributes": { "golf": 2, "quebec": 1 }, "resources": { "kilo": { "current": 1, "max": 4 } } }`,
		})
		_, err := adventure.Load(dir, rs)
		if err == nil {
			t.Fatal("the adventure loads")
		}
		if !strings.Contains(err.Error(), "quebec") {
			t.Errorf("refusal %q does not name quebec", err)
		}
	})
}

// VTT-1406
func TestQACHTheShippedAdventuresLoadAgainstTheirRulesets(t *testing.T) {
	for adv, ruleset := range map[string]string{"cellar-rats": "tavern-brawl", "goblin-ambush": "dnd45e-minimal"} {
		rs, err := rules.Load(filepath.Join("..", "..", "rulesets", ruleset))
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := adventure.Load(filepath.Join("..", "..", "adventures", adv), rs)
		if err != nil {
			t.Errorf("%s: %v", adv, err)
			continue
		}
		if adv != "cellar-rats" {
			continue
		}
		held := map[string]string{}
		for _, a := range loaded.Actors {
			held[a.ID] = a.Categories["build"]
		}
		if want := map[string]string{"hollis": "hulking", "mara": "sturdy"}; !reflect.DeepEqual(held, want) {
			t.Errorf("cellar-rats' actors hold build %v, want %v", held, want)
		}
	}
}
