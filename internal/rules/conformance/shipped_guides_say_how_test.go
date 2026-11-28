package conformance_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var (
	guideFence     = regexp.MustCompile("(?s)```[a-z]*\n.*?```")
	guideJSONFence = regexp.MustCompile("(?s)```json\n(.*?)```")
	guideSpace     = regexp.MustCompile(`\s+`)
)

func guideParagraphs(guide string) []string {
	var out []string
	for _, p := range strings.Split(guideFence.ReplaceAllString(guide, "\n\n"), "\n\n") {
		if flat := strings.TrimSpace(guideSpace.ReplaceAllString(p, " ")); flat != "" {
			out = append(out, flat)
		}
	}
	return out
}

func guideSays(paras []string, words ...string) bool {
	for _, p := range paras {
		all := true
		for _, w := range words {
			all = all && strings.Contains(p, w)
		}
		if all {
			return true
		}
	}
	return false
}

func guideStatblocks(guide string) map[string]*vttv1.Actor {
	out := map[string]*vttv1.Actor{}
	for _, m := range guideJSONFence.FindAllStringSubmatch(guide, -1) {
		a := &vttv1.Actor{}
		if protojson.Unmarshal([]byte(m[1]), a) == nil && a.GetActorId() != "" {
			out[a.GetActorId()] = a
		}
	}
	return out
}

type guideUse struct {
	ActorID     string  `json:"actorId"`
	AbilityID   string  `json:"abilityId"`
	ReferenceID *string `json:"referenceId"`
}

func guideUseFaults(rs *rules.Ruleset) []string {
	var faults []string
	blocks := guideStatblocks(rs.Guide)
	throughItem := 0
	for _, m := range guideJSONFence.FindAllStringSubmatch(rs.Guide, -1) {
		var u guideUse
		if json.Unmarshal([]byte(m[1]), &u) != nil || u.AbilityID == "" {
			continue
		}
		cp := rs.Compiled[u.AbilityID]
		switch {
		case cp == nil:
			faults = append(faults, fmt.Sprintf("%s: a use of %q, which the ruleset does not hold", rs.ID, u.AbilityID))
		case cp.Item == nil && u.ReferenceID != nil:
			faults = append(faults, fmt.Sprintf("%s: a use of %q, which draws no item, names reference %q", rs.ID, u.AbilityID, *u.ReferenceID))
		case cp.Item == nil:
		case u.ReferenceID == nil:
			faults = append(faults, fmt.Sprintf("%s: a use of %q, which draws an item, names no reference", rs.ID, u.AbilityID))
		default:
			throughItem++
			r := blocks[u.ActorID].GetReferences()[*u.ReferenceID]
			e := rs.Catalogue[r.GetEntryId()]
			if r == nil || r.GetPlace() != cp.Item.Place || e == nil || e.Form != cp.Item.Form {
				faults = append(faults, fmt.Sprintf("%s: a use of %q goes through %q, which %q's statblock does not hold in %q as a %q",
					rs.ID, u.AbilityID, *u.ReferenceID, u.ActorID, cp.Item.Place, cp.Item.Form))
			}
		}
	}
	if throughItem == 0 {
		faults = append(faults, fmt.Sprintf("%s: no use the guide writes goes through a reference", rs.ID))
	}
	return faults
}

// VTT-1144
func shippedGuideFaults(rs *rules.Ruleset) []string {
	var faults []string
	paras := guideParagraphs(rs.Guide)
	for _, p := range rs.Places {
		if p.Abilities && !guideSays(paras, "`references`", "`"+p.Key+"`", "`entryId`") {
			faults = append(faults, fmt.Sprintf("%s: no paragraph says that a sheet holds an ability as one of its "+
				"`references` in `%s`, naming the ability as its `entryId`", rs.ID, p.Key))
		}
	}
	places := map[string]bool{}
	for _, cp := range rs.Compiled {
		if cp.Item != nil {
			places["`"+cp.Item.Place+"`"] = true
		}
	}
	if len(places) == 0 {
		return faults
	}
	if !guideSays(paras, append([]string{"`use_ability`", "`referenceId`"}, slices.Sorted(maps.Keys(places))...)...) {
		faults = append(faults, fmt.Sprintf("%s: no paragraph says that a use names, as `referenceId`, the reference in %v it goes through",
			rs.ID, slices.Sorted(maps.Keys(places))))
	}
	return append(faults, guideUseFaults(rs)...)
}

func shippedRulesetDirs(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join("..", "..", "..", "rulesets", "*", "ruleset.json"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no ruleset under rulesets/: %v", err)
	}
	for i := range dirs {
		dirs[i] = filepath.Dir(dirs[i])
	}
	return dirs
}

func editedGuide(t *testing.T, dir, old, repl string) *rules.Ruleset {
	t.Helper()
	cp := t.TempDir()
	if err := os.CopyFS(cp, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cp, "guide.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s holds no %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(b), old, repl)), 0o600); err != nil {
		t.Fatal(err)
	}
	rs, err := rules.Load(cp)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// VTT-1144
func TestEachShippedGuideSaysHowASheetHoldsAnAbilityAndHowAUseNamesItsItem(t *testing.T) {
	sawItem := false
	for _, dir := range shippedRulesetDirs(t) {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range shippedGuideFaults(rs) {
			t.Error(f)
		}
		sawItem = sawItem || (rs.ID == itemRuleset && guideSays(guideParagraphs(rs.Guide), "`referenceId`"))
	}
	if !sawItem {
		t.Errorf("%s's guide was not held to naming a use's reference", itemRuleset)
	}
}

// VTT-1144
func TestTheGuideCheckSeesASentenceDropped(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "rulesets", itemRuleset)
	t.Run("how a sheet holds an ability", func(t *testing.T) {
		wantFault(t, shippedGuideFaults(editedGuide(t, dir, "`entryId`", "entry id")), "no paragraph says that a sheet holds an ability")
	})
	t.Run("how a use names its item", func(t *testing.T) {
		wantFault(t, shippedGuideFaults(editedGuide(t, dir, "`referenceId`", "reference id")), "no paragraph says that a use names")
	})
	t.Run("the use the guide writes names no reference", func(t *testing.T) {
		wantFault(t, shippedGuideFaults(editedGuide(t, dir, `"referenceId": `, `"reference": `)), "names no reference")
	})
	t.Run("the use the guide writes goes through a reference its statblock does not hold", func(t *testing.T) {
		wantFault(t, shippedGuideFaults(editedGuide(t, dir, `"referenceId": "`, `"referenceId": "zz-`)), "statblock does not hold")
	})
}
