package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func qaitRulesetDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qa-it")
	entry := `{"id": "%s", "name": "N", "description": "An entry.", "form": "%s"}`
	for name, body := range map[string]string{
		"ruleset.json": `{"id": "qa-it", "name": "QA IT", "format_version": "7", "version": "1",
 "forms": [
  {"key": "zulu", "name": "Zulu", "description": "Keeps one.",
   "tally": {"name": "Left", "description": "What is left."}},
  {"key": "yankee", "name": "Yankee", "description": "Keeps none."}],
 "places": [
  {"key": "mike", "name": "Mike", "description": "Holds both.", "copies": true,
   "forms": ["zulu", "yankee"], "others_may_choose": false},
  {"key": "november", "name": "November", "description": "Holds abilities.",
   "abilities": true}]}`,
		"guide.md":             "# QA IT\n",
		"catalogue/echo.json":  fmt.Sprintf(entry, "echo", "zulu"),
		"catalogue/delta.json": fmt.Sprintf(entry, "delta", "yankee"),
		"abilities/stay.json": `{"id": "stay", "name": "Stay", "usage": "at_will",
 "targeting": {"range": 0, "max_targets": 1}, "procedure": [{"let": "0", "as": "kilo"}]}`,
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qaitN(n int32) *int32 { return &n }

func qaitSheet(entry, place string, tally *int32) *vttv1.Actor {
	a := qaFitSheet("qa-lone", nil, nil)
	a.References = map[string]*vttv1.Reference{
		"qa-fine":   {EntryId: "echo", Place: "mike", Tally: qaitN(2)},
		"qa-judged": {EntryId: entry, Place: place, Tally: tally},
	}
	return a
}

// VTT-1496
func TestQAITServeJudgesTheTalliesACampaignHolds(t *testing.T) {
	rulesetDir := qaitRulesetDir(t)
	for _, c := range []struct {
		entry, place string
		tally        *int32
		ok           bool
	}{
		{"echo", "mike", nil, false}, {"echo", "mike", qaitN(-1), false},
		{"echo", "mike", qaitN(math.MinInt32), false}, {"echo", "mike", qaitN(0), true},
		{"echo", "mike", qaitN(math.MaxInt32), true},
		{"delta", "mike", nil, true}, {"delta", "mike", qaitN(0), false},
		{"stay", "november", nil, true}, {"stay", "november", qaitN(0), false},
	} {
		tally := "none"
		if c.tally != nil {
			tally = fmt.Sprint(*c.tally)
		}
		t.Run(c.entry+" "+tally, func(t *testing.T) {
			dir := qaFitActors(t, qaitSheet(c.entry, c.place, c.tally))
			err := qaFitCompose(t, dir, rulesetDir)
			if c.ok {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("served")
			}
			qaFitNames(t, err.Error(), "qa-lone", "qa-judged")
			qaFitNamesNot(t, err.Error(), "qa-fine")
			if err := qaFitCompose(t, dir, ""); err != nil {
				t.Errorf("with no ruleset, refused: %v", err)
			}
		})
	}
}

// VTT-1496
func TestQAITServeJudgesTheTallyAsLastChanged(t *testing.T) {
	rulesetDir := qaitRulesetDir(t)
	for name, c := range map[string]struct {
		first, last *int32
		ok          bool
	}{
		"dropped": {qaitN(3), nil, false},
		"given":   {nil, qaitN(3), true},
		"spent":   {qaitN(3), qaitN(0), true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := qaFitCampaign(t, qaFitAdded(0, qaitSheet("echo", "mike", c.first)),
				&vttv1.Envelope{EventId: "qa-it-changed",
					Payload: &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
						ActorId: "qa-lone", ReferenceId: "qa-judged", Place: "mike", Tally: c.last}}})
			if err := qaFitCompose(t, dir, rulesetDir); (err == nil) != c.ok {
				t.Errorf("composeServer: %v, want it served: %v", err, c.ok)
			}
		})
	}
}
