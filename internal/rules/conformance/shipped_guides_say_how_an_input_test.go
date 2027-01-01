package conformance_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var guideInputSentences = []struct {
	says  string
	words []string
}{
	{"what an input does", []string{"`input`", "`ask`", "`caster`", "`target`", "`dm`", "`question`"}},
	{"how a choice is kept", []string{"`one`", "`options`", "`as`", "`label`", "`if`", "`none`"}},
	{"how several are kept", []string{"`several`", "`cost`", "`budget`", "`chosen`", "`left`"}},
	{"how a number is kept", []string{"`number`", "`at_least`", "`at_most`", "`$name`", "`none`"}},
	{"how a target is bounded", []string{"`target`", "`range`", "`among`", "`others`", "`any`", "`aim_at`"}},
	{"who rules", []string{"`ruling`", "DM"}},
	{"which items are offered", []string{"`item`", "`sheet`", "`places`", "`forms`"}},
	{"what reads typed text", []string{"`text`", "no step reads it"}},
	{"how a question is replied to", []string{"`Waiting`", "`reply_to_question`", "`useId`", "`given`", "`break_off_use`"}},
}

var inputKinds = []string{"item", "number", "one", "ruling", "several", "target", "text"}

// guideInputs answers each input step the guide writes, by its kind, and the
// laps over a chosen target.
func guideInputs(guide string) (inputs map[string][]string, laps []string) {
	inputs = map[string][]string{}
	for _, m := range guideJSONFence.FindAllStringSubmatch(guide, -1) {
		var step struct{ Input, Each string }
		if json.Unmarshal([]byte(m[1]), &step) != nil {
			continue
		}
		if step.Input != "" {
			inputs[step.Input] = append(inputs[step.Input], m[1])
		}
		if step.Each == "chosen" {
			laps = append(laps, m[1])
		}
	}
	return inputs, laps
}

// shippedInputGuideFaults loads the ruleset in dir with an ability that runs
// each step its guide writes.
func shippedInputGuideFaults(t *testing.T, dir string, rs *rules.Ruleset) []string {
	t.Helper()
	var faults []string
	paras := guideParagraphs(rs.Guide)
	for _, s := range guideInputSentences {
		if !guideSays(paras, s.words...) {
			faults = append(faults, fmt.Sprintf("%s: no paragraph says %s, holding %q", rs.ID, s.says, s.words))
		}
	}
	inputs, laps := guideInputs(rs.Guide)
	if got := slices.Sorted(maps.Keys(inputs)); !slices.Equal(got, inputKinds) {
		faults = append(faults, fmt.Sprintf("%s: the guide writes an input of %v, want %v", rs.ID, got, inputKinds))
	}
	if len(laps) == 0 {
		faults = append(faults, rs.ID+": the guide writes no lap over a chosen target")
	}
	var steps []string
	for _, kind := range slices.Sorted(maps.Keys(inputs)) {
		steps = append(steps, inputs[kind]...)
	}
	steps = append(steps, laps...)
	cp := withTheGuidesDeclarations(t, dir, rs.Guide)
	ability := `{"id": "asking", "name": "Asking", "description": "Asks.", "usage": "at_will", "noticed": true, "aim_at": ["enemy"],
		"targeting": {"range": 1, "max_targets": 1}, "procedure": [{"each": "target", "steps": [` + strings.Join(steps, ",") + `]}]}`
	if err := os.WriteFile(filepath.Join(cp, "abilities", "asking.json"), []byte(ability), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rules.Load(cp); err != nil {
		faults = append(faults, fmt.Sprintf("%s: the steps the guide writes do not load: %v", rs.ID, err))
	}
	return faults
}

func TestShippedGuidesSayHowAnInputIsWritten(t *testing.T) {
	for _, dir := range shippedRulesetDirs(t) {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range shippedInputGuideFaults(t, dir, rs) {
			t.Error(f)
		}
	}
}

func TestTheGuideCheckSeesAnInputSentenceDropped(t *testing.T) {
	for _, dir := range shippedRulesetDirs(t) {
		for old, edit := range map[string][2]string{
			"`question`":        {"zz", "no paragraph says what an input does"},
			"`label`":           {"zz", "no paragraph says how a choice is kept"},
			"`left`":            {"zz", "no paragraph says how several are kept"},
			"`at_most`":         {"zz", "no paragraph says how a number is kept"},
			"`among`":           {"zz", "no paragraph says how a target is bounded"},
			"`ruling`":          {"zz", "no paragraph says who rules"},
			"no step reads it":  {"zz", "no paragraph says what reads typed text"},
			"`break_off_use`":   {"zz", "no paragraph says how a question is replied to"},
			`"input": "ruling"`: {"zz", "the guide writes an input of [item number one several target text]"},
			`"each": "chosen"`:  {"zz", "the guide writes no lap over a chosen target"},
			`"budget": "3"`:     {`"purse": "3"`, "the steps the guide writes do not load"},
			`"from": "second"`:  {`"from": "third"`, "the steps the guide writes do not load"},
		} {
			wantFault(t, shippedInputGuideFaults(t, dir, editedGuide(t, dir, old, edit[0])), edit[1])
		}
	}
}

func TestTheShippedBrawlHoldsAnAbilityThatAsksItsUser(t *testing.T) {
	rs, err := rules.Load(shippedBrawl)
	if err != nil {
		t.Fatal(err)
	}
	took := map[string]bool{}
	paths, err := filepath.Glob(filepath.Join(shippedBrawl, "goldens", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var golden struct {
			AbilityID string `json:"ability_id"`
			Replies   []struct{ Option string }
		}
		if err := json.Unmarshal(raw, &golden); err != nil {
			t.Fatal(err)
		}
		if golden.AbilityID == "tackle" && len(golden.Replies) == 1 {
			took[golden.Replies[0].Option] = true
		}
	}
	if rs.Compiled["tackle"] == nil || !took["soak"] || !took["rattle"] || len(took) != 2 {
		t.Errorf("tackle %v, its goldens reply %v, want one for each of its two options", rs.Compiled["tackle"], took)
	}
}
