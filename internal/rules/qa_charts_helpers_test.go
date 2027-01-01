package rules_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qachCategories = `
    { "key": "quebec", "type": "category", "ordered": true,
      "name": "Quebec", "description": "An ordered one.",
      "values": [
        { "key": "zulu", "name": "Zulu" },
        { "key": "mike", "name": "Mike" },
        { "key": "alpha", "name": "Alpha" } ] },
    { "key": "romeo", "type": "category", "ordered": false,
      "name": "Romeo", "description": "One with no order.",
      "values": [
        { "key": "oscar", "name": "Oscar" },
        { "key": "november", "name": "November" } ] }`

const qachNumbers = `
    { "key": "golf", "type": "number", "name": "Golf", "description": "A number." },
    { "key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.",
      "thresholds": [] }`

const qachPerValue = `
    { "key": "sierra", "type": "number", "per": "quebec",
      "name": "Sierra", "description": "A number per quebec." },
    { "key": "tango", "type": "number", "per": "quebec",
      "name": "Tango", "description": "An entry's number per quebec." },
    { "key": "uniform", "type": "category", "ordered": false,
      "name": "Uniform", "description": "An entry's category.",
      "values": [
        { "key": "lima", "name": "Lima" },
        { "key": "delta", "name": "Delta" } ] },
    { "key": "hotel", "type": "number", "name": "Hotel", "description": "An entry's number." },
    { "key": "whiskey", "type": "number", "per": "romeo",
      "name": "Whiskey", "description": "An entry's number per romeo." },
    { "key": "victor", "type": "number", "per": "uniform",
      "name": "Victor", "description": "A number per uniform." }`

const qachForms = `"forms": [
    { "key": "widget", "name": "Widget", "description": "A thing held.",
      "properties": ["tango", "uniform", "hotel", "whiskey"] } ],`

const qachPlaces = `"places": [
    { "key": "moves", "name": "Moves", "description": "What is known.", "abilities": true },
    { "key": "held", "name": "Held", "description": "What is held.", "forms": ["widget"], "others_may_choose": false } ]`

func qachManifest(properties string) string {
	return `{ "id": "qach", "name": "QA charts", "format_version": "7", "version": "1",
  "properties": [` + properties + `],
  ` + qachForms + `
  ` + qachPlaces + ` }`
}

func qachAllProperties() string {
	return qachNumbers + "," + qachCategories + "," + qachPerValue
}

func qachBase() map[string]string {
	return map[string]string{
		"ruleset.json": qachManifest(qachAllProperties()),
		"guide.md":     "# QA charts\n",
		"conditions/foxed.json": `{ "id": "foxed", "name": "Foxed",
  "description": "A marker." }`,
	}
}

func qachWith(files map[string]string, more ...string) map[string]string {
	for i := 0; i+1 < len(more); i += 2 {
		files[more[i]] = more[i+1]
	}
	return files
}

func qachWrite(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qachLoad(t *testing.T, files map[string]string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qachWrite(t, files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

func qachRefused(t *testing.T, files map[string]string, words ...string) {
	t.Helper()
	_, err := rules.Load(qachWrite(t, files))
	if err == nil {
		t.Fatalf("Load: no refusal, want one holding %q", words)
	}
	for _, w := range words {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("Load refused with %q, which lacks %q", err, w)
		}
	}
}

func qachAbility(id, steps string) string {
	return `{ "id": "` + id + `", "name": "` + id + `", "description": "A move.",
  "usage": "at_will", "targeting": { "range": 5, "max_targets": 3 },
  "procedure": [` + steps + `] }`
}

func qachItemAbility(id, steps string) string {
	return `{ "id": "` + id + `", "name": "` + id + `", "description": "A move.",
  "usage": "at_will", "item": { "place": "held", "form": "widget" },
  "targeting": { "range": 5, "max_targets": 3 },
  "procedure": [` + steps + `] }`
}

type qachDice struct {
	faces []int
}

func (d *qachDice) Roll(n, _ int) ([]int, int) {
	out := make([]int, n)
	total := 0
	for i := range out {
		out[i] = d.faces[0]
		d.faces = d.faces[1:]
		total += out[i]
	}
	return out, total
}

func qachApply(t *testing.T, st *engine.State, env *vttv1.Envelope) {
	t.Helper()
	if err := engine.Apply(st, env); err != nil {
		t.Fatalf("Apply: %v", err)
	}
}

func qachState(t *testing.T, actors ...*vttv1.Actor) *engine.State {
	t.Helper()
	st := engine.NewState()
	qachApply(t, st, &vttv1.Envelope{Sequence: 1, Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{SceneId: "s", Name: "S", GridWidth: 9, GridHeight: 9},
	}})
	seq := int64(1)
	for i, a := range actors {
		seq++
		qachApply(t, st, &vttv1.Envelope{Sequence: seq, Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: a},
		}})
		seq++
		qachApply(t, st, &vttv1.Envelope{Sequence: seq, Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "t-" + a.GetActorId(), SceneId: "s", ActorId: a.GetActorId(),
				Position: &vttv1.GridPosition{X: int32(i), Y: 0},
			},
		}})
	}
	return st
}

func qachActor(id string, categories map[string]string) *vttv1.Actor {
	return &vttv1.Actor{
		ActorId: id, Name: id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
		Attributes: map[string]int32{"golf": 2},
		Resources:  map[string]*vttv1.Resource{"kilo": {Current: 0, Max: 50}},
		Categories: categories,
	}
}

func qachUse(ability string, targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{ActorId: "a", AbilityId: ability, TargetIds: targets}
}

func qachItemUse(ability string, targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{
		ActorId: "a", AbilityId: ability, TargetIds: targets, ReferenceId: "w1",
	}
}

func qachHolder(id string, categories map[string]string) *vttv1.Actor {
	a := qachActor(id, categories)
	a.References = map[string]*vttv1.Reference{"w1": {EntryId: "e1", Place: "held"}}
	return a
}

const qachEntry = `{ "id": "e1", "name": "E1", "description": "A widget.", "form": "widget",
  "values": { "hotel": 4, "uniform": "delta",
    "tango": { "zulu": 6, "mike": 8, "alpha": 12 },
    "whiskey": { "oscar": 30, "november": 70 } } }`

func qachSheet(a *vttv1.Actor, sierra [3]int32, victor [2]int32) *vttv1.Actor {
	a.PerValue = map[string]*vttv1.PerValue{
		"sierra": {Numbers: map[string]int32{
			"zulu": sierra[0], "mike": sierra[1], "alpha": sierra[2],
		}},
		"victor": {Numbers: map[string]int32{"lima": victor[0], "delta": victor[1]}},
	}
	return a
}

func qachUsed(t *testing.T, batch []*vttv1.Envelope) *vttv1.AbilityUsed {
	t.Helper()
	for _, env := range batch {
		if u := env.GetAbilityUsed(); u != nil {
			return u
		}
	}
	t.Fatal("the batch holds no AbilityUsed")
	return nil
}

func qachDelta(batch []*vttv1.Envelope, actor string) (int32, int) {
	var sum int32
	n := 0
	for _, env := range batch {
		if c := env.GetResourceChanged(); c != nil && c.GetActorId() == actor {
			sum += c.GetDelta()
			n++
		}
	}
	return sum, n
}
