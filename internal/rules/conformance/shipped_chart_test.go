package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

// The shipped brawl's ability that looks a chart up, and the chart.
const (
	brawlLookupAbility = "barge"
	brawlChart         = "shoving"
)

// brawlLookup answers the lookup step of the shipped ability's lap and the
// branch on the word it binds.
func brawlLookup(t *testing.T, rs *rules.Ruleset) (rules.LookupStep, rules.BranchStep) {
	t.Helper()
	cp := rs.Compiled[brawlLookupAbility]
	if cp == nil || len(cp.Procedure) != 1 {
		t.Fatalf("%s: compiled %v, want one lap", brawlLookupAbility, cp)
	}
	lap, ok := cp.Procedure[0].(rules.EachStep)
	if !ok {
		t.Fatalf("%s: its first step is %T, want a lap", brawlLookupAbility, cp.Procedure[0])
	}
	var look rules.LookupStep
	var branch rules.BranchStep
	for _, step := range lap.Steps {
		if s, is := step.(rules.LookupStep); is {
			look = s
		}
		if s, is := step.(rules.BranchStep); is {
			branch = s
		}
	}
	if look.Chart != brawlChart || look.Word == "" || branch.Branch != look.Word {
		t.Fatalf("%s looks up %q as %q and branches on %q, want a lookup of %s and a branch on its word",
			brawlLookupAbility, look.Chart, look.Word, branch.Branch, brawlChart)
	}
	return look, branch
}

// brawlAnswers answers, by its file, the word each golden of the shipped
// ability states its one lookup gave.
func brawlAnswers(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(shippedBrawl, "goldens", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			AbilityID  string `json:"ability_id"`
			WantEvents []struct {
				Lookups []struct{ Chart, Word string } `json:"lookups"`
			} `json:"want_events"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if g.AbilityID != brawlLookupAbility {
			continue
		}
		if len(g.WantEvents) == 0 || len(g.WantEvents[0].Lookups) != 1 || g.WantEvents[0].Lookups[0].Chart != brawlChart {
			t.Fatalf("%s: want its use to state one lookup of %s", path, brawlChart)
		}
		out[filepath.Base(path)] = g.WantEvents[0].Lookups[0].Word
	}
	return out
}

// VTT-1429
func TestShippedTavernBrawlLooksAChartUp(t *testing.T) {
	if err := conformance.Run(shippedBrawl); err != nil {
		t.Fatalf("the shipped ruleset: %v", err)
	}
	rs, err := rules.Load(shippedBrawl)
	if err != nil {
		t.Fatal(err)
	}
	look, branch := brawlLookup(t, rs)

	chart := rs.Charts[brawlChart]
	if len(chart.Keys) != 2 || !chart.Keys[0].Number || chart.Keys[1].Category == "" {
		t.Fatalf("chart %s: keys %+v, want a number and a category", brawlChart, chart.Keys)
	}
	category := rs.Property(chart.Keys[1].Category)
	held := map[string]string{category.Key: category.Values[0].Key}
	if !category.Ordered || rs.SheetCategoryFault(held, nil) != nil {
		t.Errorf("category %s: ordered %v, a sheet's fault %v; want an ordered category a sheet holds",
			category.Key, category.Ordered, rs.SheetCategoryFault(held, nil))
	}
	if len(look.Keys) != 2 || look.Keys[0].Number == nil || look.Keys[1].Category == nil {
		t.Fatalf("the lookup's keys: %+v, want a number and a category read", look.Keys)
	}
	rolled := false
	for _, step := range rs.Compiled[brawlLookupAbility].Procedure[0].(rules.EachStep).Steps {
		roll, is := step.(rules.RollStep)
		rolled = rolled || (is && slices.Contains(look.Keys[0].Number.Names(), roll.As))
	}
	if !rolled {
		t.Errorf("the lookup's number key reads %q, want a roll of the lap", look.Keys[0].Number)
	}

	answers := brawlAnswers(t)
	words := map[string]bool{}
	for file, word := range answers {
		words[word] = true
		if !slices.ContainsFunc(branch.Arms, func(a rules.Arm) bool { return a.Label == word }) {
			t.Errorf("%s states the answer %q, which is no arm of the branch", file, word)
		}
	}
	if len(words) < 2 {
		t.Fatalf("the goldens state the answers %v, want two different ones", answers)
	}
	for file, word := range answers {
		other := slices.IndexFunc(branch.Arms, func(a rules.Arm) bool { return a.Label != word })
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(shippedBrawl)); err != nil {
			t.Fatal(err)
		}
		rewritten(t, dir, "goldens/"+file, `"word": "`+word+`"`, `"word": "`+branch.Arms[other].Label+`"`)
		err := conformance.Run(dir)
		if err == nil || !strings.Contains(err.Error(), "AbilityUsed.Lookups[0]") || !strings.Contains(err.Error(), file) {
			t.Errorf("%s stating %q for %q: Run = %v, want its lookup refused", file, branch.Arms[other].Label, word, err)
		}
	}
}
