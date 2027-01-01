package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// tied is a resource property with a buffer and a spill, either none.
func tied(key, buffer, spills string) rules.Property {
	p := resourceProp(key)
	p.Resource.Buffer, p.Resource.SpillsInto = buffer, spills
	return p
}

// tiedRuleset holds one ability, golf, that changes b's resources by steps and
// costs its user cost of spark, none when 0.
func tiedRuleset(cost int, steps []rules.Step, props ...rules.Property) *rules.Ruleset {
	usage := rules.Usage{AtWill: true}
	if cost > 0 {
		usage = rules.Usage{Limited: &rules.LimitedUsage{Resource: "spark", Cost: cost}}
	}
	return &rules.Ruleset{ID: "tied", Name: "Tied", Properties: props,
		Conditions: map[string]*rules.Condition{"winded": {ID: "winded", Name: "Winded"}},
		Compiled: map[string]*rules.CompiledPower{"golf": {ID: "golf", Name: "Golf", Usage: usage,
			Targeting: rules.Targeting{Range: 1, MaxTargets: 1}, Procedure: overTargets(steps...)}}}
}

func tiedTable(user, target map[string]*vttv1.Resource) *engine.State {
	st := newTestState()
	putActor(st, "a", nil, user)
	putActor(st, "b", nil, target)
	putToken(st, "ta", "s1", "a", 0, 0)
	putToken(st, "tb", "s1", "b", 1, 0)
	return st
}

// entryLine is one resource entry: what was asked, what it changed by and came
// to, and the resource it was taken for or spilled from.
func entryLine(rc *vttv1.ResourceChanged) string {
	line := fmt.Sprintf("%s %d: %d to %d", rc.GetResource(), rc.GetDelta(), rc.GetChanged(), rc.GetNewValue())
	if rc.Changed == nil {
		line = rc.GetResource() + " states no change"
	}
	if rc.GetBufferOf() != "" {
		line += " for " + rc.GetBufferOf()
	}
	if rc.GetSpilledFrom() != "" {
		line += " from " + rc.GetSpilledFrom()
	}
	return line
}

// useTied has a use golf on b and folds every event it answers: the fold holds
// each entry to its own arithmetic.
func useTied(t *testing.T, rs *rules.Ruleset, st *engine.State) ([]string, error) {
	t.Helper()
	envs, err := rules.Resolve(rs, st, useAbility("a", "golf", "b"), &queueRoller{})
	if err != nil {
		wantNoEvents(t, envs)
		return nil, err
	}
	var lines []string
	for _, e := range envs {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("the fold refuses %v: %v", e, err)
		}
		if rc := e.GetResourceChanged(); rc != nil {
			lines = append(lines, entryLine(rc))
		}
	}
	return lines, nil
}

type tiedCase struct {
	name  string
	props []rules.Property
	holds map[string]*vttv1.Resource
	by    string
	want  []string
}

func runTied(t *testing.T, cases []tiedCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := useTied(t, tiedRuleset(0, change(t, "pool", c.by), c.props...), tiedTable(nil, c.holds))
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// VTT-1489
func TestABufferIsEmptiedFirst(t *testing.T) {
	one := []rules.Property{tied("pool", "ward", ""), tied("ward", "", "")}
	two := []rules.Property{tied("pool", "ward", ""), tied("ward", "husk", ""), tied("husk", "", "")}
	runTied(t, []tiedCase{
		{"the rest reaches the resource", one, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": res(4, 0)}, "0 - 6",
			[]string{"ward -6: -4 to 0 for pool", "pool -2: -2 to 7"}},
		{"the buffer takes all", one, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": res(8, 0)}, "0 - 6",
			[]string{"ward -6: -6 to 2 for pool", "pool 0: 0 to 9"}},
		{"an empty buffer has no entry", one, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": res(0, 3)}, "0 - 6",
			[]string{"pool -6: -6 to 3"}},
		{"a buffer not held takes nothing", one, map[string]*vttv1.Resource{"pool": res(9, 9)}, "0 - 6",
			[]string{"pool -6: -6 to 3"}},
		{"a raise leaves it", one, map[string]*vttv1.Resource{"pool": res(3, 9), "ward": res(4, 5)}, "2",
			[]string{"pool 2: 2 to 5"}},
		{"down to its own minimum", one, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": {Current: 1, Min: -2}}, "0 - 6",
			[]string{"ward -6: -3 to -2 for pool", "pool -3: -3 to 6"}},
		{"one under its minimum takes nothing", one, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": {Current: -4}}, "0 - 6",
			[]string{"pool -6: -6 to 3"}},
		{"a buffer's buffer goes first", two, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": res(4, 0), "husk": res(3, 0)}, "0 - 8",
			[]string{"husk -8: -3 to 0 for pool", "ward -5: -4 to 0 for pool", "pool -1: -1 to 8"}},
		{"a buffer's buffer behind one not held", two, map[string]*vttv1.Resource{"pool": res(9, 9), "husk": res(3, 0)}, "0 - 8",
			[]string{"husk -8: -3 to 0 for pool", "pool -5: -5 to 4"}},
		{"a buffer's buffer takes all", two, map[string]*vttv1.Resource{"pool": res(9, 9), "ward": res(4, 0), "husk": res(9, 0)}, "0 - 8",
			[]string{"husk -8: -8 to 1 for pool", "pool 0: 0 to 9"}},
	})
	t.Run("a cost leaves it", func(t *testing.T) {
		rs := tiedRuleset(2, change(t, "pool", "1"), tied("spark", "ward", "pool"), tied("ward", "", ""), tied("pool", "", ""))
		got, err := useTied(t, rs, tiedTable(map[string]*vttv1.Resource{"spark": res(3, 3), "ward": res(5, 5), "pool": res(1, 5)},
			map[string]*vttv1.Resource{"pool": res(1, 5)}))
		if want := []string{"spark -2: -2 to 1", "pool 1: 1 to 2"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	})
}

// VTT-1490
func TestAChangePastABoundSpillsOver(t *testing.T) {
	chain := []rules.Property{tied("pool", "", "well"), tied("well", "", "deep"), tied("deep", "", "")}
	shielded := []rules.Property{tied("pool", "", "well"), tied("well", "husk", ""), tied("husk", "", "")}
	runTied(t, []tiedCase{
		{"down through three", chain, map[string]*vttv1.Resource{"pool": res(2, 9), "well": res(3, 9), "deep": res(7, 9)}, "0 - 9",
			[]string{"pool -9: -2 to 0", "well -7: -3 to 0 from pool", "deep -4: -4 to 3 from well"}},
		{"up at the maximum", chain, map[string]*vttv1.Resource{"pool": res(8, 9), "well": res(3, 9)}, "4",
			[]string{"pool 4: 1 to 9", "well 3: 3 to 6 from pool"}},
		{"nothing is left", chain, map[string]*vttv1.Resource{"pool": res(9, 9)}, "0 - 9",
			[]string{"pool -9: -9 to 0"}},
		{"the last loses what it cannot take", chain[2:], map[string]*vttv1.Resource{"deep": res(1, 9), "pool": res(1, 9)}, "0 - 4",
			[]string{"pool -4: -1 to 0"}},
		{"the one spilled into has a buffer", shielded, map[string]*vttv1.Resource{"pool": res(2, 9), "well": res(5, 9), "husk": res(3, 0)}, "0 - 9",
			[]string{"pool -9: -2 to 0", "husk -7: -3 to 0 for well", "well -4: -4 to 1 from pool"}},
		{"pulled down to its maximum", chain, map[string]*vttv1.Resource{"pool": res(12, 9), "well": res(3, 9)}, "0 - 1",
			[]string{"pool -1: -3 to 9"}},
		{"pulled down by a raise", chain, map[string]*vttv1.Resource{"pool": res(12, 9), "well": res(3, 9)}, "2",
			[]string{"pool 2: -3 to 9", "well 2: 2 to 5 from pool"}},
		{"pulled down by nothing", chain, map[string]*vttv1.Resource{"pool": res(12, 9), "well": res(3, 9)}, "0",
			[]string{"pool 0: -3 to 9"}},
		{"pulled up by a lowering", chain, map[string]*vttv1.Resource{"pool": {Current: -4}, "well": res(5, 9)}, "0 - 3",
			[]string{"pool -3: 4 to 0", "well -3: -3 to 2 from pool"}},
	})
	t.Run("into one not held", func(t *testing.T) {
		st := tiedTable(nil, map[string]*vttv1.Resource{"pool": res(2, 9)})
		before := st.Snapshot()
		_, err := useTied(t, tiedRuleset(0, change(t, "pool", "0 - 3"), chain...), st)
		wantErr(t, err, `actor "b" has no resource "well" required by ability "golf"`)
		if !proto.Equal(st.Actors["b"], before.Actors["b"]) {
			t.Errorf("a refused use left b as %v", st.Actors["b"])
		}
	})
}

// VTT-1493
func TestAUseStopsAResourceAtItsMinimum(t *testing.T) {
	runTied(t, []tiedCase{
		{"below zero", []rules.Property{tied("pool", "", "")}, map[string]*vttv1.Resource{"pool": {Current: 3, Max: 9, Min: -5}}, "0 - 20",
			[]string{"pool -20: -8 to -5"}},
		{"above zero", []rules.Property{tied("pool", "", "")}, map[string]*vttv1.Resource{"pool": {Current: 3, Max: 9, Min: 1}}, "0 - 20",
			[]string{"pool -20: -2 to 1"}},
	})
	for name, c := range map[string]struct {
		cost int
		want string
	}{
		"a cost down to the minimum": {5, ""},
		"a cost past it":             {6, `actor "a" has insufficient "spark" to use ability "golf" (can spend 5, needs 6)`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := useTied(t, tiedRuleset(c.cost, change(t, "pool", "1"), tied("spark", "", ""), tied("pool", "", "")),
				tiedTable(map[string]*vttv1.Resource{"spark": {Current: 2, Min: -3}}, map[string]*vttv1.Resource{"pool": res(1, 5)}))
			if c.want != "" {
				wantErr(t, err, c.want)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
}

// VTT-1495 VTT-1489
func TestAChangeSaysWhatWasAskedAndWhatItCameTo(t *testing.T) {
	winded := tied("ward", "", "")
	winded.Resource.Thresholds = []rules.Threshold{{When: mustParse(t, "1 - #ward"), WhenSrc: "1 - #ward", ApplyCondition: "winded", RemoveWhenFalse: true}}
	rs := tiedRuleset(1, slices.Concat(change(t, "pool", "0 - 6"), change(t, "pool", "0 - 1")),
		tied("spark", "", ""), tied("pool", "ward", "deep"), winded, tied("deep", "", ""))
	st := tiedTable(map[string]*vttv1.Resource{"spark": res(1, 1)},
		map[string]*vttv1.Resource{"pool": res(3, 9), "ward": res(2, 0), "deep": res(5, 5)})
	envs, err := rules.Resolve(rs, st, useAbility("a", "golf", "b"), &queueRoller{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range envs[1:] {
		if rc := e.GetResourceChanged(); rc != nil {
			got = append(got, rc.GetActorId()+" "+entryLine(rc)+" by "+rc.GetReason())
		}
		if c := e.GetConditionApplied(); c != nil {
			got = append(got, c.GetActorId()+" "+c.GetConditionId())
		}
	}
	want := []string{
		"a spark -1: -1 to 0 by ability:golf:usage",
		"b ward -6: -2 to 0 for pool by ability:golf:effect",
		"b pool -4: -3 to 0 by ability:golf:effect",
		"b deep -1: -1 to 4 from pool by ability:golf:effect",
		"b pool -1: 0 to 0 by ability:golf:effect",
		"b deep -1: -1 to 3 from pool by ability:golf:effect",
		"b winded",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// VTT-1491
func TestATieBetweenResourcesIsChecked(t *testing.T) {
	prop := func(key, kind, more string) string {
		return fmt.Sprintf(`{"key":%q,"type":%q,"name":"N","description":"D"%s}`, key, kind, more)
	}
	for name, c := range map[string]struct {
		props []string
		want  []string
	}{
		"both load, declared before and after": {[]string{prop("a", "resource", `,"buffer":"b","spills_into":"c"`), prop("b", "resource", `,"spills_into":"c"`), prop("c", "resource", "")}, nil},
		"an empty buffer":                      {[]string{prop("a", "resource", `,"buffer":""`)}, []string{"properties[0].buffer", "must not be empty"}},
		"an empty spill":                       {[]string{prop("a", "resource", `,"spills_into":""`)}, []string{"properties[0].spills_into", "must not be empty"}},
		"a buffer nothing declares":            {[]string{prop("a", "resource", `,"buffer":"z"`)}, []string{"properties[0].buffer", `"z", which no property declares`}},
		"a spill into a number":                {[]string{prop("n", "number", ""), prop("a", "resource", `,"spills_into":"n"`)}, []string{"properties[1].spills_into", `number property "n"`}},
		"its own buffer":                       {[]string{prop("a", "resource", `,"buffer":"a"`)}, []string{"properties[0].buffer", `lead from there back to "a"`}},
		"a ring of a buffer and a spill": {[]string{prop("x", "resource", `,"buffer":"a"`), prop("a", "resource", `,"buffer":"b"`), prop("b", "resource", `,"spills_into":"a"`)},
			[]string{"properties[1].buffer", `lead from there back to "a"`}},
		"a ring of buffers":      {[]string{prop("a", "resource", `,"buffer":"b"`), prop("b", "resource", `,"buffer":"a"`)}, []string{"properties[0].buffer", `back to "a"`}},
		"a ring of spills":       {[]string{prop("a", "resource", `,"spills_into":"b"`), prop("b", "resource", `,"spills_into":"a"`)}, []string{"properties[0].spills_into", `back to "a"`}},
		"a buffer on a number":   {[]string{prop("a", "resource", ""), prop("n", "number", `,"buffer":"a"`)}, []string{"properties[1].buffer", "is a number; only a resource carries this field"}},
		"a spill on a derived":   {[]string{prop("a", "resource", ""), prop("n", "derived", `,"spills_into":"a","parts":[{"name":"p","expression":"1"}]`)}, []string{"properties[1].spills_into", "is derived; only a resource carries this field"}},
		"a buffer on a category": {[]string{prop("a", "resource", ""), prop("n", "category", `,"buffer":"a","ordered":false,"values":[{"key":"v","name":"V"}]`)}, []string{"properties[1].buffer", "is a category; only a resource carries this field"}},
		"a spill on a category":  {[]string{prop("a", "resource", ""), prop("n", "category", `,"spills_into":"a","ordered":false,"values":[{"key":"v","name":"V"}]`)}, []string{"properties[1].spills_into", "is a category; only a resource carries this field"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			manifest := fmt.Sprintf(`{"id":%q,"name":"T","format_version":%q,"version":"1","properties":[%s]}`,
				filepath.Base(dir), "7", strings.Join(c.props, ","))
			for file, text := range map[string]string{"ruleset.json": manifest, "guide.md": "words"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			rs, err := rules.Load(dir)
			if c.want == nil {
				if err != nil || rs.Property("a").Resource.Buffer != "b" || rs.Property("a").Resource.SpillsInto != "c" {
					t.Fatalf("loaded %v, %v", rs, err)
				}
				return
			}
			for _, part := range append(c.want, "ruleset.json") {
				wantErr(t, err, part)
			}
		})
	}
}
