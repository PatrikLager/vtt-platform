package rules_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type partDoc = map[string]any

func derivedProperties() []any {
	return []any{
		map[string]any{"key": "alfa", "type": "number", "name": "Alfa", "description": "A number a sheet holds."},
		map[string]any{"key": "bravo", "type": "number", "name": "Bravo", "description": "Another number a sheet holds."},
		map[string]any{"key": "quebec", "type": "number", "name": "Quebec", "description": "A number form zulu lists."},
		map[string]any{"key": "tango", "type": "resource", "name": "Tango", "description": "A resource."},
		map[string]any{"key": "victor", "type": "derived", "name": "Victor", "description": "A value read from uniform.",
			"parts": []any{partDoc{"name": "Kilo", "expression": "@uniform"}}},
		map[string]any{"key": "uniform", "type": "derived", "name": "Uniform", "description": "A value of three parts.",
			"parts": []any{
				partDoc{"name": "Papa", "expression": "@alfa + 2"},
				partDoc{"name": "Lima", "expression": "floor(@bravo / 2)"},
				partDoc{"name": "Oscar", "expression": "#tango"},
			}},
	}
}

func zuluForm() formDoc {
	return formDoc{"key": "zulu", "name": "Zulu", "description": "A form listing quebec.", "properties": []any{"quebec"}}
}

// derivedManifest is testdata/valid with derivedProperties and zuluForm
// declared after its own, then edited.
func derivedManifest(t *testing.T, edit func(m map[string]any)) string {
	t.Helper()
	return formsManifest(t, func(m map[string]any) {
		m["properties"] = append(asList(m["properties"]), derivedProperties()...)
		m["forms"] = append(asList(m["forms"]), zuluForm())
		edit(m)
	})
}

// declared answers the property m declares under key and its field.
func declared(t *testing.T, m map[string]any, key string) (map[string]any, string) {
	t.Helper()
	for i, p := range asList(m["properties"]) {
		if asMap(p)["key"] == key {
			return asMap(p), fmt.Sprintf("properties[%d]", i)
		}
	}
	t.Fatalf("the manifest declares no property %q", key)
	return nil, ""
}

// refusedAt loads derivedManifest after edit has changed the property under
// key, and wants the refusal edit's field and message make.
func refusedAt(t *testing.T, key string, edit func(p map[string]any) (field, msg string)) {
	t.Helper()
	var field, msg string
	dir := derivedManifest(t, func(m map[string]any) {
		p, at := declared(t, m, key)
		sub, words := edit(p)
		field, msg = at+sub, words
	})
	expectFormRefusal(t, dir, field, msg)
}

// VTT-1166
func TestADerivedPropertyKeepsItsPartsInTheOrderWritten(t *testing.T) {
	rs, err := rules.Load(derivedManifest(t, func(map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key   string
		parts [][2]string
	}{
		{"uniform", [][2]string{{"Papa", "@alfa + 2"}, {"Lima", "floor(@bravo / 2)"}, {"Oscar", "#tango"}}},
		{"victor", [][2]string{{"Kilo", "@uniform"}}},
	} {
		p := rs.Property(c.key)
		if p == nil {
			t.Fatalf("Property(%q) = nil", c.key)
		}
		if p.Type != rules.PropertyDerived || p.Resource != nil {
			t.Errorf("Property(%q) has type %q and resource %v, want %q and none", c.key, p.Type, p.Resource, rules.PropertyDerived)
		}
		if len(p.Parts) != len(c.parts) {
			t.Fatalf("Property(%q).Parts = %+v, want %v", c.key, p.Parts, c.parts)
		}
		for i, want := range c.parts {
			got := p.Parts[i]
			if got.Name != want[0] || got.ExpressionSrc != want[1] {
				t.Errorf("Property(%q).Parts[%d] = %q reading %q, want %q reading %q", c.key, i, got.Name, got.ExpressionSrc, want[0], want[1])
			}
			if got.Expression == nil || got.Expression.String() != want[1] {
				t.Errorf("Property(%q).Parts[%d].Expression = %v, want %q parsed", c.key, i, got.Expression, want[1])
			}
		}
	}
	for _, key := range []string{"alfa", "tango"} {
		if p := rs.Property(key); p == nil || p.Parts != nil {
			t.Errorf("Property(%q) = %+v, want it declared with no parts", key, p)
		}
	}
}

// VTT-1167 VTT-1198
func TestOnlyADerivedPropertyCarriesParts(t *testing.T) {
	one := []any{partDoc{"name": "Papa", "expression": "1"}}
	for _, c := range []struct {
		name, key, field, msg string
		value                 any
	}{
		{"parts on a number", "alfa", "parts", `property "alfa" is a number; only a derived property carries this field`, one},
		{"empty parts on a number", "alfa", "parts", `property "alfa" is a number; only a derived property carries this field`, []any{}},
		{"parts on a resource", "tango", "parts", `property "tango" is a resource; only a derived property carries this field`, one},
		{"empty parts on a resource", "tango", "parts", `property "tango" is a resource; only a derived property carries this field`, []any{}},
		{"a default maximum on a derived property", "uniform", "default_max_expr",
			`property "uniform" is derived; only a resource carries this field`, "10"},
		{"thresholds on a derived property", "uniform", "thresholds", `property "uniform" is derived; only a resource carries this field`,
			[]any{map[string]any{"when": "#tango", "apply_condition": "guarded", "remove_when_false": true}}},
		{"empty thresholds on a derived property", "uniform", "thresholds",
			`property "uniform" is derived; only a resource carries this field`, []any{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			refusedAt(t, c.key, func(p map[string]any) (string, string) {
				p[c.field] = c.value
				return "." + c.field, c.msg
			})
		})
	}
}

func parseFault(t *testing.T, src string) string {
	t.Helper()
	_, err := rules.Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q) = nil, want a refusal", src)
	}
	return err.Error()
}

// VTT-1168 VTT-1169 VTT-1170 VTT-1199 VTT-1208
func TestADerivedPropertyIsRefusedForEachFaultOfItsParts(t *testing.T) {
	const (
		dice   = `property "uniform": must not contain dice (a part is evaluated without recording its rolls)`
		scoped = `property "uniform": must not contain a scoped reference (@caster.x / @target.x): ` +
			`a part is a single-actor position, write a bare reference instead`
	)
	item := func(ref string) string {
		return fmt.Sprintf(`property "uniform": reads %s, and a part is a single-actor position, which reads no item`, ref)
	}
	part := func(p map[string]any, i int) partDoc { return asMap(asList(p["parts"])[i]) }
	reads := func(i int, src, msg string) func(p map[string]any) (string, string) {
		return func(p map[string]any) (string, string) {
			part(p, i)["expression"] = src
			return fmt.Sprintf(".parts[%d].expression", i), msg
		}
	}
	for _, c := range []struct {
		name string
		edit func(p map[string]any) (field, msg string)
	}{
		// VTT-1168
		{"no parts", func(p map[string]any) (string, string) {
			delete(p, "parts")
			return ".parts", `property "uniform": a derived property carries at least one part`
		}},
		{"an empty list of parts", func(p map[string]any) (string, string) {
			p["parts"] = []any{}
			return ".parts", `property "uniform": a derived property carries at least one part`
		}},
		{"a part with no name", func(p map[string]any) (string, string) {
			delete(part(p, 1), "name")
			return ".parts[1].name", `property "uniform": must not be empty`
		}},
		{"a part with an empty name", func(p map[string]any) (string, string) {
			part(p, 2)["name"] = ""
			return ".parts[2].name", `property "uniform": must not be empty`
		}},
		{"two parts of one name", func(p map[string]any) (string, string) {
			part(p, 2)["name"] = "Papa"
			return ".parts[2].name", `property "uniform": duplicate part name "Papa"`
		}},
		{"a nameless part is refused before its expression is read", func(p map[string]any) (string, string) {
			part(p, 1)["name"] = ""
			part(p, 1)["expression"] = "1d6"
			return ".parts[1].name", `property "uniform": must not be empty`
		}},
		{"an earlier part's expression is refused before a later part's name", func(p map[string]any) (string, string) {
			part(p, 0)["expression"] = "1d6"
			part(p, 1)["name"] = ""
			return ".parts[0].expression", dice
		}},
		// VTT-1169
		{"an expression that does not parse", reads(1, "@alfa +", `property "uniform": `+parseFault(t, "@alfa +"))},
		{"no expression", func(p map[string]any) (string, string) {
			delete(part(p, 0), "expression")
			return ".parts[0].expression", `property "uniform": ` + parseFault(t, "")
		}},
		{"dice", reads(2, "@alfa + 1d6", dice)},
		{"dice are refused before an item", reads(0, "1d6 + @item.quebec", dice)},
		{"a number of the item", reads(0, "@item.quebec", item("@item.quebec"))},
		{"a resource of the item", reads(1, "#item.tango", item("#item.tango"))},
		{"an item is refused before another scope", reads(0, "@caster.alfa + @item.quebec", item("@item.quebec"))},
		{"a number of the caster", reads(0, "@caster.alfa", scoped)},
		{"a number of the target", reads(1, "2 + @target.alfa", scoped)},
		{"a resource of the caster", reads(2, "#caster.tango", scoped)},
		{"a scope is refused before the key is looked up", reads(0, "@target.yankee", scoped)},
		{"a maximum of the caster", reads(2, "^caster.tango", scoped)},
		{"a maximum of the item", reads(0, "^item.tango", item("^item.tango"))},
		// VTT-1199
		{"a number no property declares", reads(0, "@yankee", `references undeclared property "yankee"`)},
		{"a resource no property declares", reads(2, "1 + #yankee", `references undeclared property "yankee"`)},
		{"a resource read as a number", reads(1, "@tango", `reads resource property "tango" as a number`)},
		{"a number read as a resource", reads(2, "#alfa", `reads number property "alfa" as a resource`)},
		{"a derived property read as a resource", reads(0, "#victor", `reads derived property "victor" as a resource`)},
		{"a number is looked up before a resource", reads(0, "#yankee + @xray", `references undeclared property "xray"`)},
		{"a number read as a maximum", reads(2, "^alfa", `reads number property "alfa" as a resource`)},
		{"a derived property read as a maximum", reads(0, "^victor", `reads derived property "victor" as a resource`)},
		{"a maximum no property declares", reads(1, "#tango + ^yankee", `references undeclared property "yankee"`)},
		{"a resource is looked up before a maximum", reads(0, "^xray + #yankee", `references undeclared property "yankee"`)},
		// VTT-1170
		{"a number a form lists", reads(1, "@alfa + @quebec", `reads number property "quebec", which form "zulu" lists: no sheet holds it`)},
	} {
		t.Run(c.name, func(t *testing.T) { refusedAt(t, "uniform", c.edit) })
	}

	t.Run("a later property's own fault is refused before an earlier one's reference", func(t *testing.T) {
		var field string
		dir := derivedManifest(t, func(m map[string]any) {
			victor, _ := declared(t, m, "victor")
			asMap(asList(victor["parts"])[0])["expression"] = "@yankee"
			uniform, at := declared(t, m, "uniform")
			delete(uniform, "parts")
			field = at + ".parts"
		})
		expectFormRefusal(t, dir, field, `property "uniform": a derived property carries at least one part`)
	})
	// VTT-1170
	t.Run("a number no form lists is read", func(t *testing.T) {
		dir := derivedManifest(t, func(m map[string]any) {
			m["forms"] = slices.DeleteFunc(asList(m["forms"]), func(f any) bool { return asMap(f)["key"] == "zulu" })
			uniform, _ := declared(t, m, "uniform")
			asMap(asList(uniform["parts"])[1])["expression"] = "@alfa + @quebec"
		})
		if _, err := rules.Load(dir); err != nil {
			t.Fatal(err)
		}
	})
}

// VTT-1404
func TestAnUnknownPropertyTypeIsRefusedNamingTheTypesWanted(t *testing.T) {
	for _, typ := range []string{"xray", "Derived", ""} {
		t.Run("type "+typ, func(t *testing.T) {
			refusedAt(t, "uniform", func(p map[string]any) (string, string) {
				p["type"] = typ
				return ".type", fmt.Sprintf(`property "uniform": unknown type %q (want "number", "resource", "derived" or "category")`, typ)
			})
		})
	}
}

// VTT-1407
func TestAFormListingADerivedPropertyIsRefused(t *testing.T) {
	var field string
	dir := derivedManifest(t, func(m map[string]any) {
		forms := asList(m["forms"])
		zulu := asMap(forms[len(forms)-1])
		zulu["properties"] = []any{"quebec", "uniform"}
		field = fmt.Sprintf("forms[%d].properties[1]", len(forms)-1)
	})
	expectFormRefusal(t, dir, field, `names derived property "uniform"; a form lists number and category properties only`)
}

// VTT-1204
func TestTheSchemaDescribesADerivedPropertyAndItsParts(t *testing.T) {
	schema := readSchema(t, "ruleset.schema.json")
	node := func(n map[string]any, path ...string) map[string]any {
		t.Helper()
		for _, k := range path {
			next, ok := n[k].(map[string]any)
			if !ok {
				t.Fatalf("ruleset.schema.json has no %v", path)
			}
			n = next
		}
		return n
	}
	described := func(where string, n map[string]any) {
		t.Helper()
		if words, _ := n["description"].(string); words == "" {
			t.Errorf("ruleset.schema.json does not describe %s", where)
		}
	}
	property := node(schema, "properties", "properties", "items", "properties")
	if !slices.Contains(asList(property["type"].(map[string]any)["enum"]), any(rules.PropertyDerived)) {
		t.Errorf("ruleset.schema.json does not list %q among a property's types", rules.PropertyDerived)
	}
	parts := node(property, "parts")
	described("parts", parts)
	held := node(parts, "items", "properties")
	for _, p := range derivedProperties() {
		for _, written := range asList(asMap(p)["parts"]) {
			for field := range asMap(written) {
				described("a part's "+field, node(held, field))
			}
		}
	}
	if len(held) != 2 {
		t.Errorf("ruleset.schema.json gives a part the fields %v, want name and expression alone", held)
	}
}

// VTT-1204
func TestEveryPropertyTypeTheSchemaListsLoads(t *testing.T) {
	schema := readSchema(t, "ruleset.schema.json")
	listed := asList(asMap(asMap(asMap(asMap(asMap(schema["properties"])["properties"])["items"])["properties"])["type"])["enum"])
	if len(listed) == 0 {
		t.Fatal("ruleset.schema.json lists no property type")
	}
	rs, err := rules.Load(derivedManifest(t, func(m map[string]any) {
		m["properties"] = append(m["properties"].([]any), kiloProp())
	}))
	if err != nil {
		t.Fatal(err)
	}
	loaded := map[any]bool{}
	for _, p := range rs.Properties {
		loaded[p.Type] = true
	}
	for _, typ := range listed {
		if !loaded[typ] {
			t.Errorf("ruleset.schema.json lists the property type %q, and no property of that type loaded", typ)
		}
	}
	if len(loaded) != len(listed) {
		t.Errorf("properties of the types %v loaded, and ruleset.schema.json lists %v", loaded, listed)
	}
}
