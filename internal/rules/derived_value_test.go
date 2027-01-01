package rules_test

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// part is one part of a derived property, as a manifest writes it.
func part(name, expression string) partDoc {
	return partDoc{"name": name, "expression": expression}
}

// computed is a derived property under key with parts.
func computed(key string, parts ...partDoc) map[string]any {
	listed := make([]any, len(parts))
	for i, p := range parts {
		listed[i] = p
	}
	return map[string]any{
		"key": key, "type": "derived", "name": key,
		"description": "A derived value.", "parts": listed,
	}
}

func zuluEntry(id string, extends string, values entryDoc) entryDoc {
	e := entryDoc{"id": id, "name": "Entry " + id, "description": "An entry of zulu.", "form": "zulu"}
	if extends != "" {
		e["extends"] = extends
	}
	if values != nil {
		e["values"] = values
	}
	return e
}

// valueRuleset loads derivedManifest declaring derived as its only derived
// properties, with zulu listing quebec and romeo, the places mike and oscar
// holding copies of zulu, and a catalogue: echo, foxtrot holding no quebec,
// hotel extending india, and juliett.
func valueRuleset(t *testing.T, derived ...map[string]any) *rules.Ruleset {
	t.Helper()
	dir := derivedOnly(t, derived...)
	path := dir + "/ruleset.json"
	m := readJSONFile(t, path)
	delete(m, "sheet")
	m["properties"] = append(asList(m["properties"]),
		map[string]any{"key": "romeo", "type": "number", "name": "Romeo", "description": "A number zulu lists."})
	for _, f := range asList(m["forms"]) {
		if asMap(f)["key"] == "zulu" {
			asMap(f)["properties"] = []any{"quebec", "romeo"}
		}
	}
	m["places"] = []any{
		placeDoc{"key": "mike", "name": "Mike", "description": "Holds copies of zulu.",
			"forms": []any{"zulu"}, "others_may_choose": false, "copies": true, "states": []any{"lima", "papa"}},
		placeDoc{"key": "oscar", "name": "Oscar", "description": "Holds copies of zulu too.",
			"forms": []any{"zulu"}, "others_may_choose": false, "copies": true},
	}
	writeJSONFile(t, path, m)
	writeCatalogue(t, dir, map[string]entryDoc{
		"echo.json":    zuluEntry("echo", "", entryDoc{"quebec": 7}),
		"foxtrot.json": zuluEntry("foxtrot", "", entryDoc{"romeo": 50}),
		"hotel.json":   zuluEntry("hotel", "india", nil),
		"india.json":   zuluEntry("india", "", entryDoc{"quebec": 11}),
		"juliett.json": zuluEntry("juliett", "", entryDoc{"quebec": 100}),
	})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// in is a reference to entry in place, in mike's state lima.
func in(place, entry string) *vttv1.Reference {
	r := &vttv1.Reference{EntryId: entry, Place: place}
	if place == "mike" {
		r.State = "lima"
	}
	return r
}

// holderState is a state whose one actor, sierra, is a.
func holderState(a *vttv1.Actor) *engine.State {
	st := engine.NewState()
	a.ActorId = "sierra"
	st.Actors["sierra"] = a
	return st
}

func wantDerived(t *testing.T, rs *rules.Ruleset, a *vttv1.Actor, want ...rules.DerivedValue) {
	t.Helper()
	if got := rs.Derived(holderState(a), "sierra"); !reflect.DeepEqual(got, want) {
		t.Errorf("Derived = %+v, want %+v", got, want)
	}
}

func present(key string, total int, parts ...rules.PartValue) rules.DerivedValue {
	return rules.DerivedValue{Key: key, Total: total, Parts: parts}
}

// VTT-1179 VTT-1180
func TestADerivedValueIsTheSumOfItsPartsReadAgainstOneHolder(t *testing.T) {
	rs := valueRuleset(t,
		computed("uniform",
			part("Papa", "@alfa * 5"),
			part("Lima", "#tango - 1"),
			part("Xray", "^tango + 20"),
			part("Golf", "sum(mike, quebec) * 2")),
		computed("victor", part("Kilo", "@uniform - @bravo")))
	holder := &vttv1.Actor{
		Attributes: map[string]int32{"alfa": 3, "bravo": 10},
		Resources:  map[string]*vttv1.Resource{"tango": {Current: 4, Max: 9}},
		References: map[string]*vttv1.Reference{"r1": in("mike", "echo")},
	}
	wantDerived(t, rs, holder,
		present("uniform", 61,
			rules.PartValue{Name: "Papa", Value: 15},
			rules.PartValue{Name: "Lima", Value: 3},
			rules.PartValue{Name: "Xray", Value: 29},
			rules.PartValue{Name: "Golf", Value: 14}),
		present("victor", 51, rules.PartValue{Name: "Kilo", Value: 51}))
}

// VTT-1179
func TestAPartThatIsBelowZeroLowersTheTotal(t *testing.T) {
	rs := valueRuleset(t, computed("uniform", part("Papa", "@alfa"), part("Lima", "0 - @bravo")))
	wantDerived(t, rs, &vttv1.Actor{Attributes: map[string]int32{"alfa": 3, "bravo": 10}},
		present("uniform", -7,
			rules.PartValue{Name: "Papa", Value: 3},
			rules.PartValue{Name: "Lima", Value: -10}))
}

// VTT-1179 VTT-1180
func TestDerivedAnswersInDeclaredOrderWhateverReadsWhat(t *testing.T) {
	rs := valueRuleset(t,
		computed("whiskey", part("Kilo", "@victor * 2")),
		computed("xray", part("Kilo", "@alfa")),
		computed("victor", part("Kilo", "@uniform + 1")),
		computed("uniform", part("Kilo", "@alfa + 4")))
	wantDerived(t, rs, &vttv1.Actor{Attributes: map[string]int32{"alfa": 3}},
		present("whiskey", 16, rules.PartValue{Name: "Kilo", Value: 16}),
		present("xray", 3, rules.PartValue{Name: "Kilo", Value: 3}),
		present("victor", 8, rules.PartValue{Name: "Kilo", Value: 8}),
		present("uniform", 7, rules.PartValue{Name: "Kilo", Value: 7}))
}

// VTT-1173
func TestAMaximumIsNotTheCurrentValue(t *testing.T) {
	rs := valueRuleset(t, computed("uniform", part("Papa", "^tango"), part("Lima", "#tango")))
	for _, c := range []struct{ current, highest int32 }{{4, 9}, {0, 9}, {9, 4}} {
		holder := &vttv1.Actor{Resources: map[string]*vttv1.Resource{"tango": {Current: c.current, Max: c.highest}}}
		wantDerived(t, rs, holder,
			present("uniform", int(c.current+c.highest),
				rules.PartValue{Name: "Papa", Value: int(c.highest)},
				rules.PartValue{Name: "Lima", Value: int(c.current)}))
	}
}

// VTT-1175 VTT-1176
func TestASumCountsEachReferenceOnceAndAnEmptyPlaceIsZero(t *testing.T) {
	rs := valueRuleset(t,
		computed("uniform", part("Papa", "sum(mike, quebec)")),
		computed("victor", part("Papa", "sum(oscar, quebec)")))
	type refs = map[string]*vttv1.Reference
	for _, c := range []struct {
		name        string
		held        refs
		mike, oscar int
	}{
		{"no reference at all", nil, 0, 0},
		{"one reference", refs{"r1": in("mike", "echo")}, 7, 0},
		{"two references to one entry", refs{"r1": in("mike", "echo"), "r2": in("mike", "echo")}, 14, 0},
		{"a reference in another place", refs{"r1": in("oscar", "juliett")}, 0, 100},
		{"one entry in each place", refs{"r1": in("mike", "echo"), "r2": in("oscar", "echo")}, 7, 7},
		{"an entry with no value under the key", refs{"r1": in("mike", "foxtrot")}, 0, 0},
		{"an entry with no value beside one with", refs{"r1": in("mike", "foxtrot"), "r2": in("mike", "echo")}, 7, 0},
		{"a value that comes through extends", refs{"r1": in("mike", "hotel")}, 11, 0},
		{"an entry the catalogue does not hold", refs{"r1": in("mike", "kilo"), "r2": in("mike", "echo")}, 7, 0},
		{"a reference in another state", refs{"r1": {EntryId: "echo", Place: "mike", State: "papa"}}, 7, 0},
		{"every kind at once", refs{
			"r1": in("mike", "echo"), "r2": in("mike", "echo"), "r3": in("mike", "hotel"),
			"r4": in("mike", "foxtrot"), "r5": in("oscar", "juliett"), "r6": in("oscar", "india"),
		}, 25, 111},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantDerived(t, rs, &vttv1.Actor{References: c.held},
				present("uniform", c.mike, rules.PartValue{Name: "Papa", Value: c.mike}),
				present("victor", c.oscar, rules.PartValue{Name: "Papa", Value: c.oscar}))
		})
	}
}

// VTT-1181 VTT-1212 VTT-1214
func TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey(t *testing.T) {
	type numbers = map[string]int32
	type pools = map[string]*vttv1.Resource
	for _, c := range []struct {
		name   string
		parts  []partDoc
		holder *vttv1.Actor
		want   rules.DerivedValue
	}{
		{"a number it does not hold",
			[]partDoc{part("Papa", "@alfa + 1")}, &vttv1.Actor{Attributes: numbers{"bravo": 2}},
			rules.DerivedValue{Missing: "alfa"}},
		{"a resource it does not hold",
			[]partDoc{part("Papa", "#tango + 1")}, &vttv1.Actor{Attributes: numbers{"tango": 2}},
			rules.DerivedValue{Missing: "tango"}},
		{"the maximum of a resource it does not hold",
			[]partDoc{part("Papa", "^tango + 1")}, &vttv1.Actor{Attributes: numbers{"tango": 2}},
			rules.DerivedValue{Missing: "tango"}},
		{"a maximum of zero",
			[]partDoc{part("Papa", "^tango + 1")}, &vttv1.Actor{Resources: pools{"tango": {Current: 4}}},
			rules.DerivedValue{Missing: "tango", NoMaximum: true}},
		{"a maximum below zero",
			[]partDoc{part("Papa", "^tango + 1")}, &vttv1.Actor{Resources: pools{"tango": {Current: 4, Max: -1}}},
			rules.DerivedValue{Missing: "tango", NoMaximum: true}},
		{"a later part's number, after a part it computes",
			[]partDoc{part("Papa", "@alfa"), part("Lima", "@bravo")}, &vttv1.Actor{Attributes: numbers{"alfa": 2}},
			rules.DerivedValue{Missing: "bravo"}},
		{"two missing keys, the first read named",
			[]partDoc{part("Papa", "2 * @bravo + @alfa"), part("Lima", "#tango")}, &vttv1.Actor{},
			rules.DerivedValue{Missing: "bravo"}},
		{"a division by zero",
			[]partDoc{part("Papa", "@alfa / #tango")},
			&vttv1.Actor{Attributes: numbers{"alfa": 2}, Resources: pools{"tango": {Max: 9}}},
			rules.DerivedValue{Fault: `part "Papa" of "uniform": rules: expr: division by zero`}},
		{"a later part's division by zero, after a part it computes",
			[]partDoc{part("Papa", "@alfa"), part("Lima", "@alfa / #tango"), part("Golf", "@alfa / #tango")},
			&vttv1.Actor{Attributes: numbers{"alfa": 2}, Resources: pools{"tango": {Max: 9}}},
			rules.DerivedValue{Fault: `part "Lima" of "uniform": rules: expr: division by zero`}},
		{"a number it holds as zero is a value",
			[]partDoc{part("Papa", "@alfa"), part("Lima", "#tango"), part("Golf", "sum(mike, quebec)")},
			&vttv1.Actor{Attributes: numbers{"alfa": 0}, Resources: pools{"tango": {}}},
			rules.DerivedValue{Parts: []rules.PartValue{{Name: "Papa"}, {Name: "Lima"}, {Name: "Golf"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rs := valueRuleset(t, computed("uniform", c.parts...))
			c.want.Key = "uniform"
			wantDerived(t, rs, c.holder, c.want)
			wantAbsent := c.want.Missing != "" || c.want.Fault != ""
			if got := c.want.Absent(); got != wantAbsent {
				t.Errorf("Absent = %v, want %v", got, wantAbsent)
			}
		})
	}
}

// VTT-1182 VTT-1212 VTT-1214
func TestAnAbsentValueCarriesItsMissingKeyThroughWhatReadsIt(t *testing.T) {
	rs := valueRuleset(t,
		computed("whiskey", part("Kilo", "@victor + 1")),
		computed("victor", part("Papa", "@bravo"), part("Kilo", "@uniform + 1")),
		computed("uniform", part("Kilo", "@alfa / #tango")))
	type numbers = map[string]int32
	type pools = map[string]*vttv1.Resource
	chain := func(v rules.DerivedValue) []rules.DerivedValue {
		out := make([]rules.DerivedValue, 3)
		for i, key := range []string{"whiskey", "victor", "uniform"} {
			out[i] = v
			out[i].Key = key
		}
		return out
	}
	t.Run("a missing key", func(t *testing.T) {
		holder := &vttv1.Actor{Attributes: numbers{"bravo": 2}, Resources: pools{"tango": {Current: 2}}}
		wantDerived(t, rs, holder, chain(rules.DerivedValue{Missing: "alfa"})...)
	})
	t.Run("a part that cannot be evaluated", func(t *testing.T) {
		holder := &vttv1.Actor{Attributes: numbers{"alfa": 6, "bravo": 2}, Resources: pools{"tango": {}}}
		wantDerived(t, rs, holder,
			chain(rules.DerivedValue{Fault: `part "Kilo" of "uniform": rules: expr: division by zero`})...)
	})
	t.Run("a fault names the part and the property it arose in", func(t *testing.T) {
		rs := valueRuleset(t,
			computed("whiskey", part("Golf", "@victor + 1")),
			computed("victor", part("Papa", "@bravo"), part("Lima", "@uniform + 1")),
			computed("uniform", part("Papa", "@alfa"), part("Kilo", "@alfa / #tango")))
		holder := &vttv1.Actor{Attributes: numbers{"alfa": 6, "bravo": 2}, Resources: pools{"tango": {}}}
		wantDerived(t, rs, holder,
			chain(rules.DerivedValue{Fault: `part "Kilo" of "uniform": rules: expr: division by zero`})...)
	})
	t.Run("a maximum its resource does not have", func(t *testing.T) {
		rs := valueRuleset(t,
			computed("whiskey", part("Kilo", "@victor + 1")),
			computed("victor", part("Kilo", "@uniform + 1")),
			computed("uniform", part("Kilo", "^tango")))
		holder := &vttv1.Actor{Resources: pools{"tango": {Current: 2}}}
		wantDerived(t, rs, holder, chain(rules.DerivedValue{Missing: "tango", NoMaximum: true})...)
		wantDerived(t, rs, &vttv1.Actor{}, chain(rules.DerivedValue{Missing: "tango"})...)
	})
	t.Run("nothing missing", func(t *testing.T) {
		holder := &vttv1.Actor{Attributes: numbers{"alfa": 6, "bravo": 2}, Resources: pools{"tango": {Current: 2}}}
		wantDerived(t, rs, holder,
			present("whiskey", 7, rules.PartValue{Name: "Kilo", Value: 7}),
			present("victor", 6, rules.PartValue{Name: "Papa", Value: 2}, rules.PartValue{Name: "Kilo", Value: 4}),
			present("uniform", 3, rules.PartValue{Name: "Kilo", Value: 3}))
	})
}

func TestDerivedAnswersNoneForAnActorTheStateDoesNotHold(t *testing.T) {
	rs := valueRuleset(t, computed("uniform", part("Papa", "sum(mike, quebec)")))
	st := holderState(&vttv1.Actor{})
	if got := rs.Derived(st, "tango"); got != nil {
		t.Errorf("Derived of an unknown actor = %+v, want nil", got)
	}
	if got := rs.Derived(st, "sierra"); len(got) != 1 {
		t.Errorf("Derived of the actor held = %+v, want one value", got)
	}
}

func TestDerivedAnswersNoneForARulesetDeclaringNoDerivedProperty(t *testing.T) {
	rs := valueRuleset(t)
	if got := rs.Derived(holderState(&vttv1.Actor{}), "sierra"); len(got) != 0 {
		t.Errorf("Derived = %+v, want none", got)
	}
}

func TestDerivedWritesNothingToTheState(t *testing.T) {
	rs := valueRuleset(t, computed("uniform", part("Papa", "@alfa + ^tango + sum(mike, quebec)")))
	st := holderState(&vttv1.Actor{
		Attributes: map[string]int32{"alfa": 3},
		Resources:  map[string]*vttv1.Resource{"tango": {Current: 4, Max: 9}},
		References: map[string]*vttv1.Reference{"r1": in("mike", "echo")},
	})
	before := st.Snapshot()
	rs.Derived(st, "sierra")
	if !proto.Equal(st.Actors["sierra"], before.Actors["sierra"]) {
		t.Errorf("the actor is %v after Derived, want %v", st.Actors["sierra"], before.Actors["sierra"])
	}
}
