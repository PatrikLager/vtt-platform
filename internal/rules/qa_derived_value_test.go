package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type qadvDerived struct {
	key   string
	parts [][2]string
}

type qadvEntry struct {
	id, form, extends string
	values            map[string]int
}

type qadvWant struct {
	key     string
	missing string
	total   int
	parts   []rules.PartValue
}

const qadvActorID = "a1"

func qadvProp(key, kind string) map[string]any {
	return map[string]any{
		"key": key, "type": kind, "name": "N " + key, "description": "D " + key,
	}
}

func qadvDerivedProps(ds []qadvDerived) []any {
	var out []any
	for _, d := range ds {
		p := qadvProp(d.key, "derived")
		var parts []any
		for _, pt := range d.parts {
			parts = append(parts, map[string]any{
				"name": pt[0], "expression": pt[1],
			})
		}
		p["parts"] = parts
		out = append(out, p)
	}
	return out
}

func qadvPlace(key string, states []string, forms ...string) map[string]any {
	p := map[string]any{
		"key": key, "name": "N " + key, "description": "D " + key,
		"forms": forms, "copies": true, "others_may_choose": false,
	}
	if states != nil {
		p["states"] = states
	}
	return p
}

func qadvManifest(first, last []qadvDerived) map[string]any {
	props := qadvDerivedProps(first)
	for _, k := range []string{"alfa", "bravo", "charlie", "quebec", "papa"} {
		props = append(props, qadvProp(k, "number"))
	}
	for _, k := range []string{"tango", "sierra"} {
		props = append(props, qadvProp(k, "resource"))
	}
	props = append(props, qadvDerivedProps(last)...)
	form := func(key, lists string) map[string]any {
		return map[string]any{
			"key": key, "name": "N " + key, "description": "D " + key,
			"properties": []string{lists},
		}
	}
	return map[string]any{
		"id": "qadv", "name": "QADV", "format_version": "7", "version": "1",
		"properties": props,
		"forms":      []any{form("zulu", "quebec"), form("yankee", "papa")},
		"places": []any{
			qadvPlace("mike", []string{"up", "down"}, "zulu"),
			qadvPlace("oscar", nil, "yankee"),
			qadvPlace("kilo", nil, "zulu", "yankee"),
			map[string]any{
				"key": "lima", "name": "N lima", "description": "D lima",
				"abilities": true,
			},
		},
	}
}

func qadvEntries() []qadvEntry {
	return []qadvEntry{
		{id: "echo", form: "zulu", values: map[string]int{"quebec": 7}},
		{id: "golf", form: "zulu", values: map[string]int{"quebec": 13}},
		{id: "foxtrot", form: "zulu", extends: "golf"},
		{id: "hotel", form: "zulu"},
		{id: "india", form: "yankee", values: map[string]int{"papa": 5}},
		{id: "juliett", form: "yankee", values: map[string]int{"papa": -3}},
		{id: "november", form: "zulu", extends: "golf",
			values: map[string]int{"quebec": 2}},
	}
}

func qadvWriteJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", path, err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func qadvTryLoad(
	t *testing.T, first, last []qadvDerived, entries []qadvEntry,
) (*rules.Ruleset, error) {
	t.Helper()
	dir := t.TempDir()
	qadvWriteJSON(t, filepath.Join(dir, "ruleset.json"), qadvManifest(first, last))
	guide := filepath.Join(dir, "guide.md")
	if err := os.WriteFile(guide, []byte("# QADV\n"), 0o600); err != nil {
		t.Fatalf("write guide: %v", err)
	}
	cat := filepath.Join(dir, "catalogue")
	if err := os.Mkdir(cat, 0o750); err != nil {
		t.Fatalf("mkdir catalogue: %v", err)
	}
	for _, e := range entries {
		m := map[string]any{
			"id": e.id, "name": "N " + e.id, "description": "D " + e.id,
			"form": e.form,
		}
		if e.extends != "" {
			m["extends"] = e.extends
		}
		if e.values != nil {
			m["values"] = e.values
		}
		qadvWriteJSON(t, filepath.Join(cat, e.id+".json"), m)
	}
	return rules.Load(dir)
}

func qadvLoad(
	t *testing.T, first, last []qadvDerived, entries []qadvEntry,
) *rules.Ruleset {
	t.Helper()
	rs, err := qadvTryLoad(t, first, last, entries)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

func qadvChainFirst() []qadvDerived {
	return []qadvDerived{{key: "whiskey", parts: [][2]string{
		{"base", "@victor"},
		{"pack", "sum(kilo, quebec) + sum(kilo, papa)"},
		{"less", "sum(oscar, papa)"},
	}}}
}

func qadvChainLast() []qadvDerived {
	return []qadvDerived{
		{key: "xray", parts: [][2]string{
			{"top", "@whiskey - ^sierra"},
			{"low", "#sierra"},
		}},
		{key: "victor", parts: [][2]string{
			{"one", "@alfa * 2"},
			{"two", "#tango"},
			{"three", "^tango"},
			{"four", "sum(mike, quebec)"},
			{"five", "@alfa - @bravo"},
		}},
		{key: "uniform", parts: [][2]string{{"zero", "@charlie"}}},
	}
}

func qadvChain(t *testing.T) *rules.Ruleset {
	t.Helper()
	return qadvLoad(t, qadvChainFirst(), qadvChainLast(), qadvEntries())
}

func qadvRef(entry, place, state string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state}
}

func qadvActor() *vttv1.Actor {
	return &vttv1.Actor{
		ActorId:    qadvActorID,
		Name:       "Holder",
		Attributes: map[string]int32{"alfa": 3, "bravo": 11, "charlie": 0},
		Resources: map[string]*vttv1.Resource{
			"tango":  {Current: 4, Max: 17},
			"sierra": {Current: 0, Max: 23},
		},
		References: map[string]*vttv1.Reference{
			"r1": qadvRef("echo", "mike", "up"),
			"r2": qadvRef("echo", "mike", "up"),
			"r3": qadvRef("foxtrot", "mike", "up"),
			"r4": qadvRef("golf", "kilo", ""),
			"r5": qadvRef("india", "kilo", ""),
			"r6": qadvRef("juliett", "oscar", ""),
			"r7": qadvRef("hotel", "mike", "up"),
			"r8": qadvRef("november", "kilo", ""),
			"r9": qadvRef("india", "oscar", ""),
		},
	}
}

func qadvState(mutate func(a *vttv1.Actor)) *engine.State {
	st := engine.NewState()
	a := qadvActor()
	if mutate != nil {
		mutate(a)
	}
	st.Actors[qadvActorID] = a
	return st
}

func qadvPV(pairs ...any) []rules.PartValue {
	var out []rules.PartValue
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, rules.PartValue{
			Name: pairs[i].(string), Value: pairs[i+1].(int),
		})
	}
	return out
}

func qadvCheck(t *testing.T, got []rules.DerivedValue, want []qadvWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d values %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Key != w.key {
			t.Errorf("value %d: key %q, want %q", i, g.Key, w.key)
			continue
		}
		if w.missing != "" {
			if !g.Absent() || g.Missing != w.missing || len(g.Parts) != 0 {
				t.Errorf("%s: got %+v, want absent missing %q, no parts",
					w.key, g, w.missing)
			}
			if g.Fault != "" {
				t.Errorf("%s: fault %q on a missing key", w.key, g.Fault)
			}
			continue
		}
		if g.Absent() || g.Missing != "" || g.Fault != "" {
			t.Errorf("%s: got absent %+v, want total %d", w.key, g, w.total)
			continue
		}
		if g.Total != w.total {
			t.Errorf("%s: total %d, want %d", w.key, g.Total, w.total)
		}
		if !reflect.DeepEqual(g.Parts, w.parts) {
			t.Errorf("%s: parts %+v, want %+v", w.key, g.Parts, w.parts)
		}
		sum := 0
		for _, p := range g.Parts {
			sum += p.Value
		}
		if sum != g.Total {
			t.Errorf("%s: total %d is not its parts' sum %d", w.key, g.Total, sum)
		}
	}
}

func qadvBaseWant() []qadvWant {
	return []qadvWant{
		{key: "whiskey", total: 68,
			parts: qadvPV("base", 46, "pack", 20, "less", 2)},
		{key: "xray", total: 45, parts: qadvPV("top", 45, "low", 0)},
		{key: "victor", total: 46, parts: qadvPV(
			"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)},
		{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
	}
}

// VTT-1179
func TestQADVEachDerivedPropertyAnswersItsTotalAndPartsInOrder(t *testing.T) {
	rs := qadvChain(t)
	qadvCheck(t, rs.Derived(qadvState(nil), qadvActorID), qadvBaseWant())
}

// VTT-1179
func TestQADVASheetNumberMovesTheTotalsThatReadIt(t *testing.T) {
	rs := qadvChain(t)
	cases := []struct {
		name   string
		mutate func(a *vttv1.Actor)
		want   []qadvWant
	}{
		{"alfa 5", func(a *vttv1.Actor) { a.Attributes["alfa"] = 5 },
			[]qadvWant{
				{key: "whiskey", total: 74,
					parts: qadvPV("base", 52, "pack", 20, "less", 2)},
				{key: "xray", total: 51, parts: qadvPV("top", 51, "low", 0)},
				{key: "victor", total: 52, parts: qadvPV(
					"one", 10, "two", 4, "three", 17, "four", 27, "five", -6)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"bravo 2", func(a *vttv1.Actor) { a.Attributes["bravo"] = 2 },
			[]qadvWant{
				{key: "whiskey", total: 77,
					parts: qadvPV("base", 55, "pack", 20, "less", 2)},
				{key: "xray", total: 54, parts: qadvPV("top", 54, "low", 0)},
				{key: "victor", total: 55, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 27, "five", 1)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"charlie -4", func(a *vttv1.Actor) { a.Attributes["charlie"] = -4 },
			[]qadvWant{
				{key: "whiskey", total: 68,
					parts: qadvPV("base", 46, "pack", 20, "less", 2)},
				{key: "xray", total: 45, parts: qadvPV("top", 45, "low", 0)},
				{key: "victor", total: 46, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)},
				{key: "uniform", total: -4, parts: qadvPV("zero", -4)},
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadvCheck(t, rs.Derived(qadvState(c.mutate), qadvActorID), c.want)
		})
	}
}

// VTT-1173
func TestQADVACaretReadsTheMaximumNotTheCurrentValue(t *testing.T) {
	rs := qadvLoad(t, nil, []qadvDerived{
		{key: "uniform", parts: [][2]string{{"cap", "^tango"}}},
		{key: "victor", parts: [][2]string{{"now", "#tango"}}},
	}, nil)
	cases := []struct {
		name         string
		current, max int32
		cap, now     int
	}{
		{"current below max", 4, 17, 17, 4},
		{"max moved", 4, 19, 19, 4},
		{"current moved", 9, 17, 17, 9},
		{"current above max", 31, 17, 17, 31},
		{"current zero", 0, 17, 17, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := qadvState(func(a *vttv1.Actor) {
				a.Resources["tango"] = &vttv1.Resource{
					Current: c.current, Max: c.max,
				}
			})
			qadvCheck(t, rs.Derived(st, qadvActorID), []qadvWant{
				{key: "uniform", total: c.cap, parts: qadvPV("cap", c.cap)},
				{key: "victor", total: c.now, parts: qadvPV("now", c.now)},
			})
		})
	}
}

// VTT-1173
func TestQADVAMaximumMovesTheChainThatReadsIt(t *testing.T) {
	rs := qadvChain(t)
	cases := []struct {
		name   string
		mutate func(a *vttv1.Actor)
		want   []qadvWant
	}{
		{"tango max 19", func(a *vttv1.Actor) { a.Resources["tango"].Max = 19 },
			[]qadvWant{
				{key: "whiskey", total: 70,
					parts: qadvPV("base", 48, "pack", 20, "less", 2)},
				{key: "xray", total: 47, parts: qadvPV("top", 47, "low", 0)},
				{key: "victor", total: 48, parts: qadvPV(
					"one", 6, "two", 4, "three", 19, "four", 27, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"tango current 9",
			func(a *vttv1.Actor) { a.Resources["tango"].Current = 9 },
			[]qadvWant{
				{key: "whiskey", total: 73,
					parts: qadvPV("base", 51, "pack", 20, "less", 2)},
				{key: "xray", total: 50, parts: qadvPV("top", 50, "low", 0)},
				{key: "victor", total: 51, parts: qadvPV(
					"one", 6, "two", 9, "three", 17, "four", 27, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"sierra max 29", func(a *vttv1.Actor) { a.Resources["sierra"].Max = 29 },
			[]qadvWant{
				{key: "whiskey", total: 68,
					parts: qadvPV("base", 46, "pack", 20, "less", 2)},
				{key: "xray", total: 39, parts: qadvPV("top", 39, "low", 0)},
				{key: "victor", total: 46, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"sierra current 6",
			func(a *vttv1.Actor) { a.Resources["sierra"].Current = 6 },
			[]qadvWant{
				{key: "whiskey", total: 68,
					parts: qadvPV("base", 46, "pack", 20, "less", 2)},
				{key: "xray", total: 51, parts: qadvPV("top", 45, "low", 6)},
				{key: "victor", total: 46, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadvCheck(t, rs.Derived(qadvState(c.mutate), qadvActorID), c.want)
		})
	}
}

func qadvSums(t *testing.T, entries []qadvEntry) *rules.Ruleset {
	t.Helper()
	return qadvLoad(t, nil, []qadvDerived{
		{key: "uniform", parts: [][2]string{{"m", "sum(mike, quebec)"}}},
		{key: "victor", parts: [][2]string{{"kq", "sum(kilo, quebec)"}}},
		{key: "whiskey", parts: [][2]string{{"kp", "sum(kilo, papa)"}}},
		{key: "xray", parts: [][2]string{{"o", "sum(oscar, papa)"}}},
	}, entries)
}

func qadvSumWant(m, kq, kp, o int) []qadvWant {
	return []qadvWant{
		{key: "uniform", total: m, parts: qadvPV("m", m)},
		{key: "victor", total: kq, parts: qadvPV("kq", kq)},
		{key: "whiskey", total: kp, parts: qadvPV("kp", kp)},
		{key: "xray", total: o, parts: qadvPV("o", o)},
	}
}

// VTT-1175
func TestQADVASumCountsEachReferenceInItsPlaceOnce(t *testing.T) {
	rs := qadvSums(t, qadvEntries())
	cases := []struct {
		name         string
		mutate       func(a *vttv1.Actor)
		m, kq, kp, o int
	}{
		{"as held", nil, 27, 15, 5, 2},
		{"one of two references to echo removed",
			func(a *vttv1.Actor) { delete(a.References, "r2") }, 20, 15, 5, 2},
		{"both references to echo removed", func(a *vttv1.Actor) {
			delete(a.References, "r1")
			delete(a.References, "r2")
		}, 13, 15, 5, 2},
		{"a third reference to echo", func(a *vttv1.Actor) {
			a.References["r0"] = qadvRef("echo", "mike", "down")
		}, 34, 15, 5, 2},
		{"foxtrot moved to kilo",
			func(a *vttv1.Actor) { a.References["r3"].Place = "kilo" },
			14, 28, 5, 2},
		{"india moved from kilo to oscar",
			func(a *vttv1.Actor) { a.References["r5"].Place = "oscar" },
			27, 15, 0, 7},
		{"juliett removed",
			func(a *vttv1.Actor) { delete(a.References, "r6") }, 27, 15, 5, 5},
		{"juliett moved to kilo",
			func(a *vttv1.Actor) { a.References["r6"].Place = "kilo" },
			27, 15, 2, 5},
		{"november moved to mike", func(a *vttv1.Actor) {
			a.References["r8"].Place = "mike"
			a.References["r8"].State = "up"
		}, 29, 13, 5, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rs.Derived(qadvState(c.mutate), qadvActorID)
			qadvCheck(t, got, qadvSumWant(c.m, c.kq, c.kp, c.o))
		})
	}
}

// VTT-1175
func TestQADVASumReadsAnEntrysValueAfterWhatItExtends(t *testing.T) {
	cases := []struct {
		name         string
		change       func(es []qadvEntry)
		m, kq, kp, o int
	}{
		{"echo 8", func(es []qadvEntry) { es[0].values["quebec"] = 8 },
			29, 15, 5, 2},
		{"golf 10", func(es []qadvEntry) { es[1].values["quebec"] = 10 },
			24, 12, 5, 2},
		{"november sets none", func(es []qadvEntry) { es[6].values = nil },
			27, 26, 5, 2},
		{"juliett -11", func(es []qadvEntry) { es[5].values["papa"] = -11 },
			27, 15, 5, -6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			es := qadvEntries()
			c.change(es)
			got := qadvSums(t, es).Derived(qadvState(nil), qadvActorID)
			qadvCheck(t, got, qadvSumWant(c.m, c.kq, c.kp, c.o))
		})
	}
}

// VTT-1175
func TestQADVAReferencesStateChangesNoSum(t *testing.T) {
	rs := qadvSums(t, qadvEntries())
	for _, state := range []string{"down", "", "undeclared"} {
		t.Run("state "+state, func(t *testing.T) {
			st := qadvState(func(a *vttv1.Actor) {
				a.References["r1"].State = state
				a.References["r3"].State = state
			})
			qadvCheck(t, rs.Derived(st, qadvActorID), qadvSumWant(27, 15, 5, 2))
		})
	}
}

// VTT-1176
func TestQADVASumOverNothingIsZeroAndNotAbsent(t *testing.T) {
	rs := qadvSums(t, qadvEntries())
	cases := []struct {
		name         string
		mutate       func(a *vttv1.Actor)
		m, kq, kp, o int
	}{
		{"no references", func(a *vttv1.Actor) { a.References = nil },
			0, 0, 0, 0},
		{"an empty map of references", func(a *vttv1.Actor) {
			a.References = map[string]*vttv1.Reference{}
		}, 0, 0, 0, 0},
		{"only an entry holding no value", func(a *vttv1.Actor) {
			a.References = map[string]*vttv1.Reference{
				"r7": qadvRef("hotel", "mike", "up"),
				"r5": qadvRef("india", "kilo", ""),
			}
		}, 0, 0, 5, 0},
		{"no reference in oscar", func(a *vttv1.Actor) {
			delete(a.References, "r6")
			delete(a.References, "r9")
		}, 27, 15, 5, 0},
		{"one more reference to an entry holding no value",
			func(a *vttv1.Actor) {
				a.References["r0"] = qadvRef("hotel", "kilo", "")
			}, 27, 15, 5, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rs.Derived(qadvState(c.mutate), qadvActorID)
			qadvCheck(t, got, qadvSumWant(c.m, c.kq, c.kp, c.o))
		})
	}
}

// VTT-1176
func TestQADVAChainOverNoReferencesKeepsItsTotals(t *testing.T) {
	rs := qadvChain(t)
	st := qadvState(func(a *vttv1.Actor) { a.References = nil })
	qadvCheck(t, rs.Derived(st, qadvActorID), []qadvWant{
		{key: "whiskey", total: 19,
			parts: qadvPV("base", 19, "pack", 0, "less", 0)},
		{key: "xray", total: -4, parts: qadvPV("top", -4, "low", 0)},
		{key: "victor", total: 19, parts: qadvPV(
			"one", 6, "two", 4, "three", 17, "four", 0, "five", -8)},
		{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
	})
}

// VTT-1180
func TestQADVAPartReadsAnotherDerivedValueOfTheSameHolder(t *testing.T) {
	rs := qadvChain(t)
	cases := []struct {
		name   string
		mutate func(a *vttv1.Actor)
		want   []qadvWant
	}{
		{"one reference to echo removed",
			func(a *vttv1.Actor) { delete(a.References, "r2") },
			[]qadvWant{
				{key: "whiskey", total: 61,
					parts: qadvPV("base", 39, "pack", 20, "less", 2)},
				{key: "xray", total: 38, parts: qadvPV("top", 38, "low", 0)},
				{key: "victor", total: 39, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 20, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
		{"juliett removed",
			func(a *vttv1.Actor) { delete(a.References, "r6") },
			[]qadvWant{
				{key: "whiskey", total: 71,
					parts: qadvPV("base", 46, "pack", 20, "less", 5)},
				{key: "xray", total: 48, parts: qadvPV("top", 48, "low", 0)},
				{key: "victor", total: 46, parts: qadvPV(
					"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)},
				{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadvCheck(t, rs.Derived(qadvState(c.mutate), qadvActorID), c.want)
		})
	}
}

// VTT-1180
func TestQADVEachHolderReadsItsOwnDerivedValue(t *testing.T) {
	rs := qadvChain(t)
	st := qadvState(nil)
	other := qadvActor()
	other.ActorId = "a2"
	other.Attributes["alfa"] = 5
	st.Actors["a2"] = other
	qadvCheck(t, rs.Derived(st, qadvActorID), qadvBaseWant())
	qadvCheck(t, rs.Derived(st, "a2"), []qadvWant{
		{key: "whiskey", total: 74,
			parts: qadvPV("base", 52, "pack", 20, "less", 2)},
		{key: "xray", total: 51, parts: qadvPV("top", 51, "low", 0)},
		{key: "victor", total: 52, parts: qadvPV(
			"one", 10, "two", 4, "three", 17, "four", 27, "five", -6)},
		{key: "uniform", total: 0, parts: qadvPV("zero", 0)},
	})
}

// VTT-1181
func TestQADVAValueReadingWhatItsHolderLacksIsAbsentAndNamesTheKey(
	t *testing.T,
) {
	rs := qadvLoad(t, nil, []qadvDerived{
		{key: "uniform", parts: [][2]string{{"a", "@bravo"}, {"b", "@alfa"}}},
		{key: "victor", parts: [][2]string{{"a", "@bravo"}, {"b", "#tango"}}},
		{key: "whiskey", parts: [][2]string{{"a", "@bravo"}, {"b", "^sierra"}}},
		{key: "xray", parts: [][2]string{{"a", "@bravo"}, {"b", "#sierra"}}},
	}, nil)
	present := func(key string, b int) qadvWant {
		return qadvWant{key: key, total: 11 + b, parts: qadvPV("a", 11, "b", b)}
	}
	gone := func(key, missing string) qadvWant {
		return qadvWant{key: key, missing: missing}
	}
	setMax := func(v int32) func(a *vttv1.Actor) {
		return func(a *vttv1.Actor) { a.Resources["sierra"].Max = v }
	}
	cases := []struct {
		name   string
		mutate func(a *vttv1.Actor)
		want   []qadvWant
	}{
		{"all held", nil, []qadvWant{
			present("uniform", 3), present("victor", 4),
			present("whiskey", 23), present("xray", 0),
		}},
		{"no number", func(a *vttv1.Actor) { delete(a.Attributes, "alfa") },
			[]qadvWant{
				gone("uniform", "alfa"), present("victor", 4),
				present("whiskey", 23), present("xray", 0),
			}},
		{"a number that is zero",
			func(a *vttv1.Actor) { a.Attributes["alfa"] = 0 },
			[]qadvWant{
				present("uniform", 0), present("victor", 4),
				present("whiskey", 23), present("xray", 0),
			}},
		{"no resource read for its current value",
			func(a *vttv1.Actor) { delete(a.Resources, "tango") },
			[]qadvWant{
				present("uniform", 3), gone("victor", "tango"),
				present("whiskey", 23), present("xray", 0),
			}},
		{"a current value that is zero",
			func(a *vttv1.Actor) { a.Resources["tango"].Current = 0 },
			[]qadvWant{
				present("uniform", 3), present("victor", 0),
				present("whiskey", 23), present("xray", 0),
			}},
		{"no resource read for its maximum",
			func(a *vttv1.Actor) { delete(a.Resources, "sierra") },
			[]qadvWant{
				present("uniform", 3), present("victor", 4),
				gone("whiskey", "sierra"), gone("xray", "sierra"),
			}},
		{"a maximum of zero", setMax(0), []qadvWant{
			present("uniform", 3), present("victor", 4),
			gone("whiskey", "sierra"), present("xray", 0),
		}},
		{"a maximum below zero", setMax(-5), []qadvWant{
			present("uniform", 3), present("victor", 4),
			gone("whiskey", "sierra"), present("xray", 0),
		}},
		{"a maximum of one", setMax(1), []qadvWant{
			present("uniform", 3), present("victor", 4),
			present("whiskey", 1), present("xray", 0),
		}},
		{"no attributes at all", func(a *vttv1.Actor) { a.Attributes = nil },
			[]qadvWant{
				gone("uniform", "bravo"), gone("victor", "bravo"),
				gone("whiskey", "bravo"), gone("xray", "bravo"),
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadvCheck(t, rs.Derived(qadvState(c.mutate), qadvActorID), c.want)
		})
	}
}

// VTT-1182
func TestQADVAValueReadingAnAbsentValueNamesTheSameKey(t *testing.T) {
	rs := qadvChain(t)
	gone := func(key, missing string) qadvWant {
		return qadvWant{key: key, missing: missing}
	}
	zero := qadvWant{key: "uniform", total: 0, parts: qadvPV("zero", 0)}
	victor := qadvWant{key: "victor", total: 46, parts: qadvPV(
		"one", 6, "two", 4, "three", 17, "four", 27, "five", -8)}
	whiskey := qadvWant{key: "whiskey", total: 68,
		parts: qadvPV("base", 46, "pack", 20, "less", 2)}
	cases := []struct {
		name   string
		mutate func(a *vttv1.Actor)
		want   []qadvWant
	}{
		{"no bravo", func(a *vttv1.Actor) { delete(a.Attributes, "bravo") },
			[]qadvWant{
				gone("whiskey", "bravo"), gone("xray", "bravo"),
				gone("victor", "bravo"), zero,
			}},
		{"no tango", func(a *vttv1.Actor) { delete(a.Resources, "tango") },
			[]qadvWant{
				gone("whiskey", "tango"), gone("xray", "tango"),
				gone("victor", "tango"), zero,
			}},
		{"tango with a maximum of zero",
			func(a *vttv1.Actor) { a.Resources["tango"].Max = 0 },
			[]qadvWant{
				gone("whiskey", "tango"), gone("xray", "tango"),
				gone("victor", "tango"), zero,
			}},
		{"no sierra", func(a *vttv1.Actor) { delete(a.Resources, "sierra") },
			[]qadvWant{whiskey, gone("xray", "sierra"), victor, zero}},
		{"no charlie", func(a *vttv1.Actor) { delete(a.Attributes, "charlie") },
			[]qadvWant{
				whiskey,
				{key: "xray", total: 45, parts: qadvPV("top", 45, "low", 0)},
				victor, gone("uniform", "charlie"),
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadvCheck(t, rs.Derived(qadvState(c.mutate), qadvActorID), c.want)
		})
	}
}

// VTT-1212
func TestQADVAPartThatCannotBeEvaluatedIsAFault(t *testing.T) {
	rs := qadvLoad(t, []qadvDerived{
		{key: "victor", parts: [][2]string{{"r", "@uniform + 1"}}},
	}, []qadvDerived{
		{key: "uniform", parts: [][2]string{
			{"ok", "@alfa"}, {"bad", "@bravo / @charlie"},
		}},
		{key: "whiskey", parts: [][2]string{{"w", "@bravo"}}},
	}, nil)
	got := rs.Derived(qadvState(nil), qadvActorID)
	if len(got) != 3 {
		t.Fatalf("got %d values %+v, want 3", len(got), got)
	}
	v, u := got[0], got[1]
	if u.Key != "uniform" || !u.Absent() || u.Fault == "" || u.Missing != "" ||
		len(u.Parts) != 0 {
		t.Errorf("uniform: got %+v, want absent by fault, no parts", u)
	}
	if v.Key != "victor" || !v.Absent() || v.Fault != u.Fault ||
		v.Missing != "" || len(v.Parts) != 0 {
		t.Errorf("victor: got %+v, want absent with fault %q", v, u.Fault)
	}
	qadvCheck(t, got[2:], []qadvWant{
		{key: "whiskey", total: 11, parts: qadvPV("w", 11)},
	})

	st := qadvState(func(a *vttv1.Actor) { a.Attributes["charlie"] = 4 })
	qadvCheck(t, rs.Derived(st, qadvActorID), []qadvWant{
		{key: "victor", total: 6, parts: qadvPV("r", 6)},
		{key: "uniform", total: 5, parts: qadvPV("ok", 3, "bad", 2)},
		{key: "whiskey", total: 11, parts: qadvPV("w", 11)},
	})
}

// An actor id the state does not hold answers nil.
func TestQADVAnActorTheStateDoesNotHoldAnswersNil(t *testing.T) {
	rs := qadvChain(t)
	if got := rs.Derived(qadvState(nil), "nobody"); got != nil {
		t.Errorf("unknown actor: got %+v, want nil", got)
	}
	if got := rs.Derived(engine.NewState(), qadvActorID); got != nil {
		t.Errorf("empty state: got %+v, want nil", got)
	}
}

// A ruleset declaring no derived property answers no value for a held actor.
func TestQADVARulesetWithNoDerivedPropertyAnswersNoValue(t *testing.T) {
	rs := qadvLoad(t, nil, nil, qadvEntries())
	if got := rs.Derived(qadvState(nil), qadvActorID); len(got) != 0 {
		t.Errorf("got %+v, want no values", got)
	}
}

type qadvSheet struct {
	Attributes map[string]int32
	Resources  map[string][2]int32
	References map[string][3]string
	ID, Name   string
}

func qadvSheetOf(a *vttv1.Actor) qadvSheet {
	s := qadvSheet{
		Attributes: map[string]int32{},
		Resources:  map[string][2]int32{},
		References: map[string][3]string{},
		ID:         a.GetActorId(),
		Name:       a.GetName(),
	}
	for k, v := range a.GetAttributes() {
		s.Attributes[k] = v
	}
	for k, v := range a.GetResources() {
		s.Resources[k] = [2]int32{v.GetCurrent(), v.GetMax()}
	}
	for k, v := range a.GetReferences() {
		s.References[k] = [3]string{v.GetEntryId(), v.GetPlace(), v.GetState()}
	}
	return s
}

// Derived changes nothing in the state it is handed.
func TestQADVDerivedChangesNothingInTheState(t *testing.T) {
	rs := qadvChain(t)
	for _, mutate := range []func(a *vttv1.Actor){
		nil,
		func(a *vttv1.Actor) { delete(a.Attributes, "alfa") },
		func(a *vttv1.Actor) { a.References = nil },
	} {
		st := qadvState(mutate)
		before := qadvSheetOf(st.Actors[qadvActorID])
		held := st.Actors[qadvActorID]
		rs.Derived(st, qadvActorID)
		rs.Derived(st, qadvActorID)
		if len(st.Actors) != 1 || st.Actors[qadvActorID] != held {
			t.Fatalf("the state's actors changed: %+v", st.Actors)
		}
		if after := qadvSheetOf(held); !reflect.DeepEqual(before, after) {
			t.Errorf("sheet changed: before %+v, after %+v", before, after)
		}
		if len(st.Scenes)+len(st.Tokens)+len(st.Sessions)+
			len(st.Conditions)+len(st.Notes) != 0 {
			t.Errorf("the state gained something: %+v", st)
		}
	}
}

// Two calls on one state answer the same values.
func TestQADVDerivedAnswersTheSameTwice(t *testing.T) {
	rs := qadvChain(t)
	st := qadvState(nil)
	first := rs.Derived(st, qadvActorID)
	if second := rs.Derived(st, qadvActorID); !reflect.DeepEqual(first, second) {
		t.Errorf("first %+v, second %+v", first, second)
	}
}

// Load refuses a part the format does not admit.
func TestQADVLoadRefusesAPartTheFormatDoesNotAdmit(t *testing.T) {
	one := func(expr string) []qadvDerived {
		return []qadvDerived{{key: "uniform", parts: [][2]string{{"p", expr}}}}
	}
	if _, err := qadvTryLoad(t, nil, one("@alfa"), qadvEntries()); err != nil {
		t.Fatalf("the control part does not load: %v", err)
	}
	cases := []struct {
		name string
		last []qadvDerived
	}{
		{"a ring of two", []qadvDerived{
			{key: "uniform", parts: [][2]string{{"p", "@victor"}}},
			{key: "victor", parts: [][2]string{{"p", "@uniform"}}},
		}},
		{"a ring of one", one("@uniform")},
		{"a number a form lists", one("@quebec")},
		{"a sum over an undeclared place", one("sum(nowhere, quebec)")},
		{"a sum over a place holding abilities", one("sum(lima, quebec)")},
		{"a sum of a key the place's forms do not list", one("sum(mike, papa)")},
		{"a sum of a number no form lists", one("sum(mike, alfa)")},
		{"dice", one("1d6")},
		{"a scoped reference", one("@caster.alfa")},
		{"an undeclared key", one("@nothing")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := qadvTryLoad(t, nil, c.last, qadvEntries()); err == nil {
				t.Errorf("Load accepted it")
			}
		})
	}
}
