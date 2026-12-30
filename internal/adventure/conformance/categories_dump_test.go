package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure/conformance"
)

// dumpedSheet answers the actor_added object DumpCompiledBatch writes for a.
func dumpedSheet(t *testing.T, a *vttv1.Actor) map[string]any {
	t.Helper()
	dumped, err := conformance.DumpCompiledBatch([]*vttv1.Envelope{{
		Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var batch []struct {
		ActorAdded map[string]any `json:"actor_added"`
	}
	if err := json.Unmarshal(dumped, &batch); err != nil || len(batch) != 1 || batch[0].ActorAdded == nil {
		t.Fatalf("the dump holds no one actor_added (%v):\n%s", err, dumped)
	}
	return batch[0].ActorAdded
}

func TestADumpWritesTheCategoriesAndTheNumbersPerValueAnActorHolds(t *testing.T) {
	got := dumpedSheet(t, &vttv1.Actor{ActorId: "hero", Name: "Hero",
		Categories: map[string]string{"golf": "alfa", "kilo": "lima"},
		PerValue:   map[string]*vttv1.PerValue{"romeo": {Numbers: map[string]int32{"alfa": 2, "bravo": 5}}}})
	for field, want := range map[string]string{
		"categories": `{"golf": "alfa", "kilo": "lima"}`,
		"per_value":  `{"romeo": {"alfa": 2, "bravo": 5}}`,
	} {
		if !reflect.DeepEqual(got[field], decodeJSON(t, want)) {
			t.Errorf("%s dumped as %v, want %s", field, got[field], want)
		}
	}
	none := dumpedSheet(t, &vttv1.Actor{ActorId: "hero", Name: "Hero",
		Categories: map[string]string{}, PerValue: map[string]*vttv1.PerValue{}})
	for _, field := range []string{"categories", "per_value"} {
		if value, written := none[field]; written {
			t.Errorf("an actor holding none is dumped with %s %v, want no field", field, value)
		}
	}
}

const heroWords = `{"categories": {"golf": "alfa"}, "per_value": {"romeo": {"alfa": 2, "bravo": 5}}}`

// wordsFixture copies testdata's ok adventure, its hero holding heroWords, and
// fixture-ruleset declaring the category golf and romeo, a number per value of
// it, and answers the adventure and the rulesets root.
func wordsFixture(t *testing.T) (adventureDir, rulesetsRoot string) {
	t.Helper()
	root := t.TempDir()
	rulesetsRoot = filepath.Join(root, "rulesets")
	rulesetDir := filepath.Join(rulesetsRoot, "fixture-ruleset")
	qaDataCopyTree(t, filepath.Join(fixtureRulesetsRoot(), "fixture-ruleset"), rulesetDir)
	manifest := readJSONMap(t, filepath.Join(rulesetDir, "ruleset.json"))
	manifest["properties"] = append(manifest["properties"].([]any),
		map[string]any{"key": "golf", "type": "category", "ordered": true, "name": "Golf", "description": "A category.",
			"values": []any{map[string]any{"key": "alfa", "name": "Alfa"}, map[string]any{"key": "bravo", "name": "Bravo"}}},
		map[string]any{"key": "romeo", "type": "number", "per": "golf", "name": "Romeo", "description": "A number per value of golf."})
	writeJSONValue(t, filepath.Join(rulesetDir, "ruleset.json"), manifest)
	adventureDir = filepath.Join(root, "ok")
	qaDataCopyTree(t, fixture("ok"), adventureDir)
	heroPath := filepath.Join(adventureDir, "actors", "hero.json")
	hero := readJSONMap(t, heroPath)
	for field, held := range decodeJSON(t, heroWords).(map[string]any) {
		hero[field] = held
	}
	writeJSONValue(t, heroPath, hero)
	return adventureDir, rulesetsRoot
}

// goldenWithHeroWords writes the hero's actor_added in adventureDir's golden
// with the fields words holds, written as JSON.
func goldenWithHeroWords(t *testing.T, adventureDir, words string) {
	t.Helper()
	path := filepath.Join(adventureDir, "goldens", "compiled-batch.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var batch []map[string]any
	if err := json.Unmarshal(raw, &batch); err != nil {
		t.Fatal(err)
	}
	hit := false
	for _, e := range batch {
		if added, ok := e["actor_added"].(map[string]any); ok && added["actor_id"] == "hero" {
			for field, held := range decodeJSON(t, words).(map[string]any) {
				added[field], hit = held, true
			}
		}
	}
	if !hit {
		t.Fatal("the golden holds no actor_added for hero")
	}
	writeJSONValue(t, path, batch)
}

func TestAGoldenPinsTheCategoriesAndTheNumbersPerValueAnAdventuresActorHolds(t *testing.T) {
	adv, rulesets := wordsFixture(t)
	goldenWithHeroWords(t, adv, heroWords)
	if err := conformance.Run(adv, rulesets); err != nil {
		t.Fatalf("a golden holding them: %v", err)
	}
	for name, words := range map[string]string{
		"neither":             `{"name": "Hero"}`,
		"no category":         `{"per_value": {"romeo": {"alfa": 2, "bravo": 5}}}`,
		"no number per value": `{"categories": {"golf": "alfa"}}`,
		"another value":       strings.Replace(heroWords, `"golf": "alfa"`, `"golf": "bravo"`, 1),
		"another number":      strings.Replace(heroWords, `"bravo": 5`, `"bravo": 6`, 1),
	} {
		adv, rulesets := wordsFixture(t)
		goldenWithHeroWords(t, adv, words)
		err := conformance.Run(adv, rulesets)
		if err == nil || !strings.Contains(err.Error(), "does not match") {
			t.Errorf("a golden holding %s: Run = %v, want it refused for the hero's actor_added", name, err)
		}
	}
}

func TestAnActorFileWritingNoCategoryMatchesAGoldenWithNoField(t *testing.T) {
	adv, rulesets := wordsFixture(t)
	heroPath := filepath.Join(adv, "actors", "hero.json")
	hero := readJSONMap(t, heroPath)
	hero["categories"], hero["per_value"] = map[string]any{}, map[string]any{}
	writeJSONValue(t, heroPath, hero)
	if err := conformance.Run(adv, rulesets); err != nil {
		t.Fatalf("an actor file holding both fields empty: %v", err)
	}
}
