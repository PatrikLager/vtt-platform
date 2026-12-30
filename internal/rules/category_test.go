package rules_test

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type propDoc = map[string]any

func wordValues(keys ...string) []any {
	out := make([]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, propDoc{"key": k, "name": strings.ToUpper(k)})
	}
	return out
}

// golfProp is an ordered category whose order is not its keys' byte order.
func golfProp() propDoc {
	return propDoc{"key": "golf", "type": "category", "ordered": true, "name": "Golf",
		"description": "The fixture's golf.", "values": wordValues("charlie", "alfa", "bravo")}
}

func kiloProp() propDoc {
	return propDoc{"key": "kilo", "type": "category", "ordered": false, "name": "Kilo",
		"description": "The fixture's kilo.", "values": wordValues("lima", "mike")}
}

func perProp(key, per string) propDoc {
	return propDoc{"key": key, "type": "number", "per": per, "name": strings.ToUpper(key),
		"description": "The fixture's " + key + "."}
}

// wordRuleset is testdata/valid with props declared after its own and one
// form, oscar, listing listed.
func wordRuleset(t *testing.T, listed []any, props ...propDoc) string {
	t.Helper()
	return formsManifest(t, func(m map[string]any) {
		for _, p := range props {
			m["properties"] = append(m["properties"].([]any), p)
		}
		m["forms"] = []any{formDoc{"key": "oscar", "name": "Oscar", "description": "The fixture's oscar.",
			"properties": listed}}
	})
}

// oscarRuleset lists both categories, a number per value of each and heft.
func oscarRuleset(t *testing.T) string {
	t.Helper()
	return wordRuleset(t, []any{"heft", "golf", "kilo", "quebec", "romeo"},
		perProp("quebec", "golf"), golfProp(), kiloProp(), perProp("romeo", "kilo"))
}

// writeEntries writes each body as catalogue/<id>.json, an entry of oscar
// whose values are the body as written.
func writeEntries(t *testing.T, dir string, values map[string]string) {
	t.Helper()
	catalogue := filepath.Join(dir, "catalogue")
	if err := os.MkdirAll(catalogue, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, body := range values {
		extends := ""
		if id != "papa" {
			extends = `"extends": "papa", `
		}
		writeFile(t, filepath.Join(catalogue, id+".json"), fmt.Sprintf(
			`{"id": %q, "name": "N", "description": "D", "form": "oscar", %s"values": %s}`, id, extends, body))
	}
}

func loadEntry(t *testing.T, values string) *rules.Entry {
	t.Helper()
	dir := oscarRuleset(t)
	writeEntries(t, dir, map[string]string{"papa": values})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs.Catalogue["papa"]
}

func refuseEntry(t *testing.T, values, field, msg string) {
	t.Helper()
	dir := oscarRuleset(t)
	writeEntries(t, dir, map[string]string{"papa": values})
	expectEntryRefusal(t, dir, "papa.json", field, msg)
}

// VTT-1405
func TestACategoryPropertyLoadsWithItsValues(t *testing.T) {
	t.Run("ordered, in the order written", func(t *testing.T) {
		rs, err := rules.Load(wordRuleset(t, nil, golfProp(), kiloProp()))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		golf := rs.Property("golf")
		want := []rules.CategoryValue{{Key: "charlie", Name: "CHARLIE"}, {Key: "alfa", Name: "ALFA"},
			{Key: "bravo", Name: "BRAVO"}}
		if golf == nil || golf.Type != rules.PropertyCategory || !golf.Ordered || !slices.Equal(golf.Values, want) {
			t.Errorf("golf = %+v, want an ordered category of %+v", golf, want)
		}
		kilo := rs.Property("kilo")
		if kilo == nil || kilo.Ordered || len(kilo.Values) != 2 {
			t.Errorf("kilo = %+v, want a category of two values that is not ordered", kilo)
		}
	})
	t.Run("a value's key at the bound", func(t *testing.T) {
		p := golfProp()
		p["values"] = wordValues(strings.Repeat("a", 128))
		if _, err := rules.Load(wordRuleset(t, nil, p)); err != nil {
			t.Fatalf("Load: %v", err)
		}
	})
	const category = `only a category carries this field`
	cases := []struct {
		name       string
		prop       func() propDoc
		field, msg string
	}{
		{"no ordered", func() propDoc { p := golfProp(); delete(p, "ordered"); return p },
			"ordered", `property "golf": a category states "ordered", true or false`},
		{"ordered null", func() propDoc { p := golfProp(); p["ordered"] = nil; return p },
			"ordered", `property "golf": a category states "ordered", true or false`},
		{"no values", func() propDoc { p := golfProp(); delete(p, "values"); return p },
			"values", `property "golf": a category lists at least one value`},
		{"an empty list", func() propDoc { p := golfProp(); p["values"] = []any{}; return p },
			"values", `property "golf": a category lists at least one value`},
		{"a key twice", func() propDoc { p := golfProp(); p["values"] = wordValues("alfa", "bravo", "alfa"); return p },
			"values[2].key", `property "golf": duplicate value key "alfa"`},
		{"a value with no name", func() propDoc {
			p := golfProp()
			p["values"] = []any{propDoc{"key": "alfa", "name": "A"}, propDoc{"key": "bravo"}}
			return p
		}, "values[1].name", `property "golf": value "bravo": must not be empty`},
		{"a value with no key", func() propDoc { p := golfProp(); p["values"] = []any{propDoc{"name": "A"}}; return p },
			"values[0].key", `property "golf": must not be empty`},
		{"a key no expression could write", func() propDoc { p := golfProp(); p["values"] = wordValues("a-b"); return p },
			"values[0].key", `property "golf": value key "a-b" must match ^[A-Za-z_][A-Za-z0-9_]*$: an expression writes it`},
		{"a key past the bound", func() propDoc {
			p := golfProp()
			p["values"] = wordValues("alfa", strings.Repeat("a", 129))
			return p
		}, "values[1].key", `property "golf": must be at most 128 bytes, got 129`},
		{"ordered on a number", func() propDoc { p := perProp("sierra", "golf"); p["ordered"] = false; return p },
			"ordered", `property "sierra" is a number; ` + category},
		{"values on a number", func() propDoc { p := perProp("sierra", "golf"); p["values"] = wordValues("alfa"); return p },
			"values", `property "sierra" is a number; ` + category},
		{"ordered on a resource", func() propDoc {
			return propDoc{"key": "sierra", "type": "resource", "name": "S", "description": "D", "thresholds": []any{},
				"ordered": true}
		}, "ordered", `property "sierra" is a resource; ` + category},
		{"values on a derived property", func() propDoc {
			return propDoc{"key": "sierra", "type": "derived", "name": "S", "description": "D",
				"parts": []any{propDoc{"name": "P", "expression": "1"}}, "values": []any{}}
		}, "values", `property "sierra" is derived; ` + category},
		{"a category with a default maximum", func() propDoc { p := golfProp(); p["default_max_expr"] = "1"; return p },
			"default_max_expr", `property "golf" is a category; only a resource carries this field`},
		{"a category with thresholds", func() propDoc { p := golfProp(); p["thresholds"] = []any{}; return p },
			"thresholds", `property "golf" is a category; only a resource carries this field`},
		{"a category with parts", func() propDoc { p := golfProp(); p["parts"] = []any{}; return p },
			"parts", `property "golf" is a category; only a derived property carries this field`},
		{"a category with per", func() propDoc { p := golfProp(); p["per"] = "kilo"; return p },
			"per", `property "golf" is a category; only a number carries this field`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := wordRuleset(t, nil, kiloProp(), c.prop())
			expectFormRefusal(t, dir, "properties[6]."+c.field, c.msg)
		})
	}
}

// VTT-1407, VTT-1408
func TestAnEntryHoldsACategoryByItsValue(t *testing.T) {
	t.Run("one of its values", func(t *testing.T) {
		e := loadEntry(t, `{"kilo": "mike", "golf": "alfa", "heft": 2}`)
		if want := map[string]string{"kilo": "mike", "golf": "alfa"}; !maps.Equal(e.Categories, want) {
			t.Errorf("Categories = %v, want %v", e.Categories, want)
		}
		if want := map[string]int{"heft": 2}; !maps.Equal(e.Values, want) {
			t.Errorf("Values = %v, want %v", e.Values, want)
		}
	})
	t.Run("an entry that writes none holds none", func(t *testing.T) {
		if e := loadEntry(t, `{"heft": 2}`); len(e.Categories) != 0 || len(e.PerValue) != 0 {
			t.Errorf("entry = %+v, want no category and no number per value", e)
		}
	})
	t.Run("extends gives what the entry does not write", func(t *testing.T) {
		dir := oscarRuleset(t)
		writeEntries(t, dir, map[string]string{"papa": `{"kilo": "mike", "golf": "alfa"}`,
			"tango": `{"golf": "bravo"}`})
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		got := rs.Catalogue["tango"].Categories
		if want := map[string]string{"kilo": "mike", "golf": "bravo"}; !maps.Equal(got, want) {
			t.Errorf("Categories = %v, want %v", got, want)
		}
		if want := map[string]string{"kilo": "mike", "golf": "alfa"}; !maps.Equal(rs.Catalogue["papa"].Categories, want) {
			t.Errorf("the extended entry's Categories = %v, want %v", rs.Catalogue["papa"].Categories, want)
		}
	})
	integer := fmt.Sprintf("must be an integer from %d to %d, got ", math.MinInt32, math.MaxInt32)
	for name, c := range map[string]struct{ values, field, msg string }{
		"a word that is no value": {`{"kilo": "alfa"}`, "values.kilo", `"alfa" is no value of category property "kilo"`},
		"a number":                {`{"kilo": 1}`, "values.kilo", `must be one of the values of category property "kilo", got 1`},
		"null":                    {`{"kilo": null}`, "values.kilo", `must not be null`},
		"a word under a number":   {`{"heft": "lima"}`, "values.heft", integer + `"lima"`},
	} {
		t.Run(name, func(t *testing.T) { refuseEntry(t, c.values, c.field, c.msg) })
	}
	t.Run("a form lists no resource and no derived property", func(t *testing.T) {
		for _, key := range []string{"pool_a", "uniform"} {
			derived := propDoc{"key": "uniform", "type": "derived", "name": "U", "description": "D",
				"parts": []any{propDoc{"name": "P", "expression": "1"}}}
			dir := wordRuleset(t, []any{"golf", key}, golfProp(), derived)
			typ := map[string]string{"pool_a": "resource", "uniform": "derived"}[key]
			expectFormRefusal(t, dir, "forms[0].properties[1]", fmt.Sprintf(
				`names %s property %q; a form lists number and category properties only`, typ, key))
		}
	})
}

// VTT-1408, VTT-1411
func TestAnEntryWritesANumberPerValueOfACategory(t *testing.T) {
	t.Run("read with a word in brackets", readWithAWord)
	t.Run("the read evaluated", entryNumberRuns)
	whole := map[string]int{"charlie": 6, "alfa": 8, "bravo": 12}
	t.Run("one number for each value", func(t *testing.T) {
		e := loadEntry(t, `{"quebec": {"alfa": 8, "bravo": 12, "charlie": 6}, "romeo": {"lima": -1, "mike": 0}}`)
		if !maps.Equal(e.PerValue["quebec"], whole) {
			t.Errorf("PerValue[quebec] = %v, want %v", e.PerValue["quebec"], whole)
		}
		if want := map[string]int{"lima": -1, "mike": 0}; !maps.Equal(e.PerValue["romeo"], want) {
			t.Errorf("PerValue[romeo] = %v, want %v", e.PerValue["romeo"], want)
		}
		if len(e.Values) != 0 {
			t.Errorf("Values = %v, want none: a number per value is no plain number", e.Values)
		}
	})
	t.Run("bands, the last open", func(t *testing.T) {
		for body, want := range map[string]map[string]int{
			`[{"up_to": "alfa", "value": 1}, {"value": 3}]`:    {"charlie": 1, "alfa": 1, "bravo": 3},
			`[{"up_to": "charlie", "value": 1}, {"value": 3}]`: {"charlie": 1, "alfa": 3, "bravo": 3},
			`[{"value": 7}]`: {"charlie": 7, "alfa": 7, "bravo": 7},
			`[{"up_to": "charlie", "value": 1}, {"up_to": "alfa", "value": 2}, {"value": 3}]`: {
				"charlie": 1, "alfa": 2, "bravo": 3},
		} {
			if e := loadEntry(t, `{"quebec": `+body+`}`); !maps.Equal(e.PerValue["quebec"], want) {
				t.Errorf("%s: PerValue[quebec] = %v, want %v", body, e.PerValue["quebec"], want)
			}
		}
	})
	t.Run("extends gives a key whole", func(t *testing.T) {
		dir := oscarRuleset(t)
		writeEntries(t, dir, map[string]string{
			"papa":    `{"quebec": {"alfa": 8, "bravo": 12, "charlie": 6}, "romeo": {"lima": 1, "mike": 2}}`,
			"tango":   `{"quebec": [{"value": 0}]}`,
			"uniform": `{"heft": 1}`})
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		tango, uniform := rs.Catalogue["tango"], rs.Catalogue["uniform"]
		if want := map[string]int{"charlie": 0, "alfa": 0, "bravo": 0}; !maps.Equal(tango.PerValue["quebec"], want) {
			t.Errorf("tango's quebec = %v, want its own %v", tango.PerValue["quebec"], want)
		}
		if want := map[string]int{"lima": 1, "mike": 2}; !maps.Equal(tango.PerValue["romeo"], want) {
			t.Errorf("tango's romeo = %v, want the extended entry's %v", tango.PerValue["romeo"], want)
		}
		if !maps.Equal(uniform.PerValue["quebec"], whole) {
			t.Errorf("uniform's quebec = %v, want the extended entry's %v", uniform.PerValue["quebec"], whole)
		}
		if !maps.Equal(rs.Catalogue["papa"].PerValue["quebec"], whole) {
			t.Errorf("the extended entry's quebec = %v, want %v", rs.Catalogue["papa"].PerValue["quebec"], whole)
		}
	})
	integer := fmt.Sprintf("must be an integer from %d to %d, got ", math.MinInt32, math.MaxInt32)
	const shape = `must hold one number for each value of category "golf", or bands of them, got `
	for name, c := range map[string]struct{ values, field, msg string }{
		"a value left out": {`{"quebec": {"alfa": 8, "charlie": 6}}`, "values.quebec",
			`holds no number for value "bravo" of category "golf"`},
		"the first value left out": {`{"quebec": {"alfa": 8, "bravo": 6}}`, "values.quebec",
			`holds no number for value "charlie" of category "golf"`},
		"a value twice": {`{"quebec": {"alfa": 8, "bravo": 12, "charlie": 6, "alfa": 9}}`, "values.quebec.alfa",
			`is written twice: a value holds one number`},
		"a word that is no value": {`{"quebec": {"alfa": 8, "bravo": 12, "charlie": 6, "lima": 1}}`,
			"values.quebec.lima", `"lima" is no value of category "golf"`},
		"a number that is none": {`{"quebec": {"alfa": 8, "bravo": 1.5, "charlie": 6}}`, "values.quebec.bravo",
			integer + `1.5`},
		"a null number": {`{"quebec": {"alfa": 8, "bravo": null, "charlie": 6}}`, "values.quebec.bravo",
			integer + `null`},
		"one plain number":   {`{"quebec": 3}`, "values.quebec", shape + `3`},
		"a word":             {`{"quebec": "alfa"}`, "values.quebec", shape + `"alfa"`},
		"an object, no per":  {`{"heft": {"alfa": 1}}`, "values.heft", integer + `{"alfa":1}`},
		"a list, no per":     {`{"heft": [{"value": 1}]}`, "values.heft", integer + `[{"value":1}]`},
		"bands, not ordered": {`{"romeo": [{"value": 1}]}`, "values.romeo", `writes bands, and category "kilo" is not ordered`},
		"no band":            {`{"quebec": []}`, "values.quebec", `must hold a band`},
		"a last band that is not open": {`{"quebec": [{"up_to": "alfa", "value": 1}, {"up_to": "bravo", "value": 2}]}`,
			"values.quebec[1].up_to", `the last band is open: it takes every value left and writes no "up_to"`},
		"an open band before the last": {`{"quebec": [{"value": 1}, {"value": 2}]}`, "values.quebec[0].up_to",
			`is absent: only the last band is open`},
		"a value twice in bands": {`{"quebec": [{"up_to": "alfa", "value": 1}, {"up_to": "alfa", "value": 2}, {"value": 3}]}`,
			"values.quebec[1].up_to", `"alfa" is not after "alfa" in the order of category "golf"`},
		"bands out of order": {`{"quebec": [{"up_to": "alfa", "value": 1}, {"up_to": "charlie", "value": 2}, {"value": 3}]}`,
			"values.quebec[1].up_to", `"charlie" is not after "alfa" in the order of category "golf"`},
		"a band up to a word that is no value": {`{"quebec": [{"up_to": "lima", "value": 1}, {"value": 3}]}`,
			"values.quebec[0].up_to", `"lima" is no value of category "golf"`},
		"a band with no number": {`{"quebec": [{"up_to": "alfa"}, {"value": 3}]}`, "values.quebec[0].value",
			`is absent: a band writes its number`},
		"a band whose number is none": {`{"quebec": [{"up_to": "alfa", "value": "x"}, {"value": 3}]}`,
			"values.quebec[0].value", integer + `"x"`},
		"a last band whose up_to is null": {`{"quebec": [{"up_to": "alfa", "value": 1}, {"up_to": null, "value": 3}]}`,
			"values.quebec[1].up_to", `must be a value of category "golf", got null`},
		"a band with a field of no band": {`{"quebec": [{"value": 3, "is": "alfa"}]}`, "values.quebec[0].is",
			`is not a field of a band, which holds "up_to" and "value"`},
		"a band with a field in another case": {`{"quebec": [{"Up_To": "alfa", "value": 1}, {"value": 3}]}`,
			"values.quebec[0].Up_To", `is not a field of a band, which holds "up_to" and "value"`},
		"a band whose number is in another case": {`{"quebec": [{"VALUE": 3}]}`,
			"values.quebec[0].VALUE", `is not a field of a band, which holds "up_to" and "value"`},
		"a band with its number twice": {`{"quebec": [{"up_to": "alfa", "value": 1, "value": 7}, {"value": 3}]}`,
			"values.quebec[0].value", `is written twice: a band holds a field once`},
		"a band with its up_to twice": {`{"quebec": [{"up_to": "alfa", "up_to": "charlie", "value": 1}, {"value": 3}]}`,
			"values.quebec[0].up_to", `is written twice: a band holds a field once`},
		"a band that is no object": {`{"quebec": [3]}`, "values.quebec[0]", `must be an object holding a band`},
		"a band up to what is no word": {`{"quebec": [{"up_to": 3, "value": 1}, {"value": 3}]}`,
			"values.quebec[0].up_to", `must be a value of category "golf", got 3`},
	} {
		t.Run(name, func(t *testing.T) { refuseEntry(t, c.values, c.field, c.msg) })
	}
	for name, c := range map[string]struct {
		prop propDoc
		msg  string
	}{
		"per naming no property": {perProp("sierra", "zulu"), `property "sierra": names "zulu", which no property declares`},
		"per naming a number": {perProp("sierra", "heft"),
			`property "sierra": names number property "heft"; a number is written per value of a category`},
		"per naming nothing": {perProp("sierra", ""), `property "sierra": must not be empty`},
		"per on a resource": {propDoc{"key": "sierra", "type": "resource", "name": "S", "description": "D",
			"thresholds": []any{}, "per": "golf"}, `property "sierra" is a resource; only a number carries this field`},
		"per on a derived property": {propDoc{"key": "sierra", "type": "derived", "name": "S", "description": "D",
			"parts": []any{propDoc{"name": "P", "expression": "1"}}, "per": "golf"},
			`property "sierra" is derived; only a number carries this field`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := wordRuleset(t, nil, golfProp(), c.prop)
			expectFormRefusal(t, dir, "properties[6].per", c.msg)
		})
	}
	t.Run("per is kept", func(t *testing.T) {
		rs, err := rules.Load(oscarRuleset(t))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := rs.Property("quebec").Per; got != "golf" {
			t.Errorf("quebec's Per = %q, want golf", got)
		}
		if got := rs.Property("heft").Per; got != "" {
			t.Errorf("heft's Per = %q, want none", got)
		}
	})
}
