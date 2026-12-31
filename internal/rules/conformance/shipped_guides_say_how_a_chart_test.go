package conformance_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// guideWordSentences is what a paragraph of a shipped guide holds together, by
// what the paragraph says.
var guideWordSentences = []struct {
	says  string
	words []string
}{
	{"how a category is declared", []string{"`category`", "`ordered`", "`values`"}},
	{"how a sheet holds a category", []string{"`add_actor`", "`categories`"}},
	{"how a sheet holds a number per value", []string{"`add_actor`", "`perValue`", "`numbers`"}},
	{"how a number is written per value", []string{"`per`", "`number`", "category"}},
	{"how an entry writes both", []string{"entry", "`values`", "`up_to`", "`value`"}},
	{"how a number per value is read", []string{"in brackets", "`@target.soak[ale]`", "`~`"}},
	{"how a chart is written", []string{"`charts/<id>.json`", "`keys`", "`answer`", "`rows`", "`up_to`", "`is`", "`answers`"}},
	{"what a number of an answer reads", []string{"answer", "`$<key's name>`"}},
	{"who reads a chart's rows", []string{"`visibility`", "`\"seen\"`", "`\"dm\"`"}},
	{"how a compare reads a category", []string{"`compare`", "`~`", "`against`", "`equal`"}},
	{"how a lookup step is written", []string{"`lookup`", "`keys`", "`word`", "`numbers`", "`$name`"}},
	{"how an expression reads an answer's number", []string{"`lookup(", "derived"}},
	{"what a log is sent of a lookup", []string{"lookup", "`$name`", "given by a label", "DM and the agent alone"}},
}

func shippedWordGuideFaults(rs *rules.Ruleset) []string {
	var faults []string
	paras := guideParagraphs(rs.Guide)
	for _, s := range guideWordSentences {
		if !guideSays(paras, s.words...) {
			faults = append(faults, fmt.Sprintf("%s: no paragraph says %s, holding %q", rs.ID, s.says, s.words))
		}
	}
	for _, p := range rs.Properties {
		if p.Type == rules.PropertyCategory && !guideSays(paras, "`"+p.Key+"`", "`categories`") {
			faults = append(faults, fmt.Sprintf("%s: no paragraph says that a sheet holds category `%s` in `categories`", rs.ID, p.Key))
		}
	}
	for id := range rs.Charts {
		if !guideSays(paras, "**"+id+"**") {
			faults = append(faults, fmt.Sprintf("%s: no paragraph lists chart **%s**", rs.ID, id))
		}
	}
	for _, cp := range rs.Compiled {
		for _, chart := range chartsLookedUp(cp.Procedure) {
			if !guideSays(paras, "**"+cp.Name+"**", "`"+chart+"`") {
				faults = append(faults, fmt.Sprintf("%s: no paragraph says that **%s** looks up `%s`", rs.ID, cp.Name, chart))
			}
		}
	}
	return faults
}

// chartsLookedUp is the chart of each lookup step of steps, arms, laps and
// called steps included.
func chartsLookedUp(steps []rules.Step) []string {
	var out []string
	for _, step := range steps {
		if s, ok := step.(rules.LookupStep); ok {
			out = append(out, s.Chart)
		}
		if s, ok := step.(rules.BranchStep); ok {
			for _, arm := range s.Arms {
				out = append(out, chartsLookedUp(arm.Steps)...)
			}
		}
		if s, ok := step.(rules.EachStep); ok {
			out = append(out, chartsLookedUp(s.Steps)...)
		}
		if s, ok := step.(rules.CallStep); ok {
			out = append(out, chartsLookedUp(s.Steps)...)
		}
	}
	return out
}

func TestShippedGuidesSayHowACategoryAndAChartAreWritten(t *testing.T) {
	charted := false
	for _, dir := range shippedRulesetDirs(t) {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range shippedWordGuideFaults(rs) {
			t.Error(f)
		}
		charted = charted || len(rs.Charts) > 0
	}
	if !charted {
		t.Error("no shipped ruleset holds a chart: no guide was held to listing one")
	}
}

func TestTheGuideCheckSeesAChartSentenceDropped(t *testing.T) {
	for _, dir := range shippedRulesetDirs(t) {
		for old, want := range map[string]string{
			"`ordered`":              "how a category is declared",
			"`perValue`":             "how a sheet holds a number per value",
			"`@target.soak[ale]`":    "how a number per value is read",
			"`charts/<id>.json`":     "how a chart is written",
			"`$<key's name>`":        "what a number of an answer reads",
			"`visibility`":           "who reads a chart's rows",
			"`against`":              "how a compare reads a category",
			"`lookup(":               "how an expression reads an answer's number",
			"DM and the agent alone": "what a log is sent of a lookup",
			"given by a label":       "what a log is sent of a lookup",
		} {
			wantFault(t, shippedWordGuideFaults(editedGuide(t, dir, old, "zz")), "no paragraph says "+want)
		}
	}
	brawl := filepath.Join("..", "..", "..", "rulesets", "tavern-brawl")
	wantFault(t, shippedWordGuideFaults(editedGuide(t, brawl, "**"+brawlChart+"**", brawlChart)), "no paragraph lists chart")
	wantFault(t, shippedWordGuideFaults(editedGuide(t, brawl, "`"+brawlChart+"`", brawlChart)), "looks up `"+brawlChart+"`")
	rs, err := rules.Load(brawl)
	if err != nil {
		t.Fatal(err)
	}
	category := rs.Charts[brawlChart].Keys[1].Category
	wantFault(t, shippedWordGuideFaults(editedGuide(t, brawl, "`"+category+"`", category)), "holds category `"+category+"`")
}
