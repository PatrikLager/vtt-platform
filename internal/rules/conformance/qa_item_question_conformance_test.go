package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const qaiqManifest = `{
  "id": "qa-asks", "name": "QA Asks", "format_version": "7", "version": "1",
  "properties": [
    {"key": "mass", "type": "number", "name": "Mass", "description": "M."},
    {"key": "load", "type": "derived", "name": "Load", "description": "L.",
      "parts": [{"name": "Laden", "expression": "sum(echo, mass)"}]}
  ],
  "forms": [
    {"key": "golf", "name": "Golf", "description": "G.", "properties": ["mass"],
      "tally": {"name": "Charge", "description": "C."}},
    {"key": "hotel", "name": "Hotel", "description": "H.", "properties": ["mass"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "M.", "forms": ["golf"],
      "states": ["up", "down"], "others_may_choose": true},
    {"key": "zulu", "name": "Zulu", "description": "Z.", "forms": ["golf", "hotel"],
      "others_may_choose": false},
    {"key": "echo", "name": "Echo", "description": "E.", "forms": ["golf", "hotel"],
      "copies": true, "others_may_choose": true}
  ]
}`

var qaiqMass = map[string]int{"whiskey": 1, "xray": 20, "yankee": 300, "victor": 4000}

// qaiqRun is conformance.Run of a ruleset of one ability and its goldens.
func qaiqRun(t *testing.T, noticed, steps string, goldens ...string) error {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("guide.md", "Guide.\n")
	write("ruleset.json", qaiqManifest)
	for id, mass := range qaiqMass {
		form := "golf"
		if id == "yankee" || id == "victor" {
			form = "hotel"
		}
		write("catalogue/"+id+".json", fmt.Sprintf(`{"id": %q, "name": %q,
  "description": "E.", "form": %q, "values": {"mass": %d}}`,
			id, strings.ToUpper(id), form, mass))
	}
	write("conditions/tired.json", `{"id": "tired", "name": "Tired", "description": "T."}`)
	write("abilities/tango.json", `{"id": "tango", "name": "Tango", "usage": "at_will", `+noticed+`
  "targeting": {"range": 3, "max_targets": 1}, "procedure": [`+steps+`]}`)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	compiled, err := conformance.DumpCompiledPower(rs.Compiled["tango"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/tango.json", string(compiled))
	for i, golden := range goldens {
		write(fmt.Sprintf("goldens/g%d.json", i), golden)
	}
	return conformance.Run(dir)
}

// qaiqGolden is alpha's use on bravo; rest is its replies and wants.
func qaiqGolden(rest string) string {
	return `{"name": "tango", "ability_id": "tango", "actors": [
    {"id": "alpha", "x": 0, "y": 0, "references": {
      "ref": {"entry_id": "xray", "place": "echo", "tally": 2}}},
    {"id": "bravo", "x": 1, "y": 0, "references": {
      "ref": {"entry_id": "whiskey", "place": "mike", "state": "up", "tally": 6},
      "hid": {"entry_id": "xray", "place": "zulu", "tally": 3}}}],
  "actor_id": "alpha", "target_ids": ["bravo"], "rolls": [], ` + rest + `}`
}

func qaiqAsk(ask, sheet, places, more string) string {
	return `{"input": "item", "ask": "` + ask + `", "question": "Which?", "sheet": "` + sheet +
		`", "places": [` + places + `], ` + more + `"as": "got"}`
}

func qaiqLap(steps ...string) string {
	return `{"each": "target", "steps": [` + strings.Join(steps, ", ") + `]}`
}

const (
	qaiqTake = `{"effect": "move_item", "item": "got", "to": "caster", "place": "echo"}`
	qaiqUsed = `{"type": "AbilityUsed", "actor_id": "alpha", "ability_id": "tango",
    "target_ids": ["bravo"], "outcome_summary": "Tango on bravo"}`
	qaiqTaken = `,
  {"type": "ReferenceRemoved", "actor_id": "bravo", "reference_id": "ref"},
  {"type": "ReferenceAdded", "actor_id": "alpha", "reference_id": "ref-2",
    "entry_id": "whiskey", "place": "echo", "tally": 6}`
)

func qaiqEvents(replies, events string) string {
	return qaiqGolden(`"replies": [` + replies + `], "want_events": [` + qaiqUsed + events + `]`)
}

// VTT-1457
func TestQAItemQuestionAGoldenRepliesWithAReferenceID(t *testing.T) {
	steps := qaiqLap(qaiqAsk("caster", "target", `"mike", "zulu"`, ""), qaiqTake)
	const pick = `{"reference_id": "ref"}`
	refused := func(reply, words string) string {
		return qaiqGolden(`"replies": [` + reply + `], "want_error": "` + words + `"`)
	}
	for name, c := range map[string]struct {
		golden string
		holds  bool
	}{
		"as it goes":         {qaiqEvents(pick, qaiqTaken), true},
		"no reply":           {qaiqEvents("", qaiqTaken), false},
		"a reply too many":   {qaiqEvents(pick+","+pick, qaiqTaken), false},
		"another kind":       {qaiqEvents(`{"option": "ref"}`, qaiqTaken), false},
		"one not offered":    {qaiqEvents(`{"reference_id": "nobody"}`, qaiqTaken), false},
		"another item moved": {qaiqEvents(pick, strings.Replace(qaiqTaken, `"whiskey"`, `"xray"`, 1)), false},
		"another id taken":   {qaiqEvents(pick, strings.Replace(qaiqTaken, "ref-2", "ref", 1)), false},
		"a refusal wanted":   {refused(`{"reference_id": "nobody"}`, "That is not one of the choices."), true},
		"another refusal":    {refused(`{"reference_id": "nobody"}`, "This question asks for an item."), false},
		"a wrong kind":       {refused(`{"number": 1}`, "This question asks for an item."), true},
		"a refusal not met":  {refused(pick, "That is not one of the choices."), false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := qaiqRun(t, `"noticed": false,`, steps, c.golden); (err == nil) != c.holds {
				t.Errorf("Run answers %v, want it to pass: %v", err, c.holds)
			}
		})
	}
}

// qaiqLaps runs times laps, which a use refuses above ceiling.
func qaiqLaps(times string, ceiling int) string {
	return fmt.Sprintf(`{"each": "count", "times": "%s", "ceiling": %d, "steps": [
    {"effect": "remove_condition", "condition": "tired", "on": "caster"}]}`, times, ceiling)
}

// VTT-1457
func TestQAItemQuestionTheSmokePassTakesEachItemOfferedAndNone(t *testing.T) {
	heavy := "min(1, max(0, @caster.load - %d)) * min(1, max(0, %d - @caster.load)) * 2"
	over := func(mass int) string { return fmt.Sprintf(heavy, mass-1, mass+1) }
	quiet := qaiqEvents("", "")
	quiet = strings.Replace(quiet, `"place": "mike", "state": "up"`, `"place": "echo"`, 1)
	quiet = strings.Replace(quiet, `"place": "zulu"`, `"place": "echo"`, 1)
	held := `"ref": {"entry_id": "xray", "place": "echo", "tally": 2}`
	bare := strings.Replace(quiet, held, "", 1)
	if bare == quiet {
		t.Fatal("the golden does not hold what it is to leave out")
	}
	for _, c := range []struct {
		name, ask, sheet, places, more string
		offers                         []string
	}{
		{"two forms of a closed place, by the dm", "dm", "target", `"zulu"`, "", []string{"whiskey", "xray", "yankee", "victor"}},
		{"its own sheet", "caster", "caster", `"zulu"`, "", []string{"whiskey", "xray", "yankee", "victor"}},
		{"a place of one form", "caster", "target", `"mike"`, "", []string{"whiskey", "xray"}},
		{"bound to a form", "dm", "target", `"zulu", "mike"`, `"forms": ["hotel"], `, []string{"yankee", "victor"}},
		{"its holder asked", "target", "target", `"mike", "zulu"`, "", []string{"whiskey", "xray", "yankee", "victor"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			noticed := ""
			if c.sheet == "target" && c.ask != "target" {
				noticed = `"noticed": true,`
			}
			run := func(times string, ceiling int, golden string) error {
				return qaiqRun(t, noticed, qaiqLap(
					qaiqAsk(c.ask, c.sheet, c.places, c.more), qaiqTake,
				)+", "+qaiqLaps(times, ceiling), golden)
			}
			for id, mass := range qaiqMass {
				if err := run(over(mass), 2, bare); err != nil {
					t.Errorf("with no fault behind %s: %v", id, err)
				}
				err := run(over(mass), 1, bare)
				if want := strings.Contains(strings.Join(c.offers, " "), id); (err != nil) != want {
					t.Errorf("a fault behind %s: Run answers %v, want it found: %v", id, err, want)
				} else if err != nil && !strings.Contains(err.Error(), "tango") {
					t.Errorf("the failure names no ability: %v", err)
				}
			}
			none := "max(0, 1 - @caster.load) * 2"
			if err := run(none, 2, quiet); err != nil {
				t.Errorf("with no fault behind none: %v", err)
			}
			if err := run(none, 1, quiet); err == nil {
				t.Error("a fault behind no item offered passes")
			}
		})
	}
}

// VTT-1457
func TestQAItemQuestionTheSmokePassOffersTheItemUsedToo(t *testing.T) {
	const used = `"item": {"place": "mike", "form": "golf"},`
	golden := strings.Replace(qaiqGolden(`"reference_id": "r", "replies": [{"reference_id": "r"}],
  "want_error": "WHISKEY is no longer there."`), `"references": {`, `"references": {
      "r": {"entry_id": "whiskey", "place": "mike", "state": "up", "tally": 2},`, 1)
	steps := qaiqAsk("caster", "caster", `"mike"`, "") + `,
  {"effect": "remove_item", "item": "got"},
  {"effect": "move_item", "item": "used", "to": "caster", "place": "echo"}, `
	over := func(mass int) string {
		return fmt.Sprintf("min(1, max(0, @caster.load - %d)) * min(1, max(0, %d - @caster.load)) * 2", mass-1, mass+1)
	}
	for id, mass := range qaiqMass {
		if err := qaiqRun(t, used, steps+qaiqLaps(over(mass), 2), golden); err != nil {
			t.Errorf("with no fault behind %s: %v", id, err)
		}
	}
	if err := qaiqRun(t, used, steps+qaiqLaps("max(0, 1 - @caster.load) * 2", 2), golden); err != nil {
		t.Errorf("with no fault: %v", err)
	}
}

// VTT-1457
func TestQAItemQuestionTheSmokePassFindsAFaultBehindAnItemAnArmOrACallBinds(t *testing.T) {
	const way = `{"input": "one", "ask": "caster", "question": "Way?", "as": "way", "options": [
    {"label": "left", "name": "Left"}, {"label": "right", "name": "Right"}]}`
	arm := `{"branch": "way", "arms": {"right": [], "left": [` +
		qaiqAsk("dm", "target", `"zulu"`, "") + `, ` + qaiqTake + `, FAULT]}}`
	golden := strings.Replace(qaiqEvents(`{"option": "right"}`, ""),
		`"place": "zulu"`, `"place": "echo"`, 1)
	const heavy = "min(1, max(0, @caster.load - 299)) * 2"
	for ceiling, holds := range map[int]bool{2: true, 1: false} {
		steps := qaiqLap(way, strings.Replace(arm, "FAULT", qaiqLaps(heavy, ceiling), 1))
		if err := qaiqRun(t, `"noticed": true,`, steps, golden); (err == nil) != holds {
			t.Errorf("with a ceiling of %d, Run answers %v, want it to pass: %v", ceiling, err, holds)
		}
	}
}

// VTT-1457
func TestQAItemQuestionTheSmokePassTakesEachItemOfALaterQuestion(t *testing.T) {
	first := strings.Replace(qaiqAsk("caster", "target", `"mike", "zulu"`, `"forms": ["golf"], `), `"got"`, `"one"`, 1)
	golden := qaiqGolden(`"reference_id": "r", "replies": [], "want_events": [` +
		strings.Replace(qaiqUsed, `"target_ids"`, `"reference_id": "r", "entry_id": "whiskey", "target_ids"`, 1) + `]`)
	golden = strings.Replace(golden, `"references": {`, `"references": {
      "r": {"entry_id": "whiskey", "place": "mike", "state": "up", "tally": 2},`, 1)
	golden = strings.Replace(golden, `"place": "mike", "state": "up", "tally": 6`, `"place": "echo", "tally": 6`, 1)
	golden = strings.Replace(golden, `"place": "zulu"`, `"place": "echo"`, 1)
	for _, sheet := range []string{"target", "caster"} {
		second := qaiqAsk("dm", sheet, `"zulu"`, `"forms": ["hotel"], `)
		for id, mass := range map[string]int{"yankee": 300, "victor": 4000} {
			for ceiling, holds := range map[int]bool{2: true, 1: false} {
				times := fmt.Sprintf(
					"min(1, max(0, @caster.load - %d)) * min(1, max(0, %d - @caster.load)) * 2",
					mass-1, mass+1,
				)
				err := qaiqRun(t, `"noticed": true, "item": {"place": "mike", "form": "golf"},`,
					qaiqLap(first, second, qaiqTake, qaiqLaps(times, ceiling)), golden)
				if (err == nil) != holds {
					t.Errorf("%s of the %s, a ceiling of %d: Run answers %v, want it to pass: %v",
						id, sheet, ceiling, err, holds)
				}
			}
		}
	}
}

// VTT-1457 VTT-1510
func TestQAItemQuestionACompiledGoldenPinsWhatTheInputAsks(t *testing.T) {
	dump := func(noticed, step string) string {
		t.Helper()
		if err := qaiqRun(t, noticed, qaiqLap(step)); err == nil {
			t.Fatal("an ability with no golden passes")
		}
		dir := t.TempDir()
		for name, body := range map[string]string{
			"guide.md": "Guide.\n", "ruleset.json": qaiqManifest,
			"abilities/tango.json": `{"id": "tango", "name": "Tango", "usage": "at_will", ` + noticed + `
  "targeting": {"range": 3, "max_targets": 1}, "procedure": [` + qaiqLap(step) + `]}`,
		} {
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
		out, err := conformance.DumpCompiledPower(rs.Compiled["tango"])
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	const yes, no = `"noticed": true,`, `"noticed": false,`
	seen := map[string]string{}
	for name, got := range map[string]string{
		"noticed":        dump(yes, qaiqAsk("caster", "target", `"mike", "zulu"`, "")),
		"not noticed":    dump(no, qaiqAsk("caster", "target", `"mike", "zulu"`, "")),
		"another order":  dump(yes, qaiqAsk("caster", "target", `"zulu", "mike"`, "")),
		"one place":      dump(yes, qaiqAsk("caster", "target", `"mike"`, "")),
		"one form":       dump(yes, qaiqAsk("caster", "target", `"mike", "zulu"`, `"forms": ["golf"], `)),
		"another form":   dump(yes, qaiqAsk("caster", "target", `"mike", "zulu"`, `"forms": ["hotel"], `)),
		"another asked":  dump(yes, qaiqAsk("dm", "target", `"mike", "zulu"`, "")),
		"its own sheet":  dump("", qaiqAsk("caster", "caster", `"mike", "zulu"`, "")),
		"another to ask": dump("", qaiqAsk("target", "caster", `"mike", "zulu"`, "")),
	} {
		if other := seen[got]; other != "" {
			t.Errorf("%s is pinned as %s is", name, other)
		}
		seen[got] = name
	}
}
