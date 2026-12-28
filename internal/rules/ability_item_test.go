package rules_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type itemDoc = map[string]any

// itemFixture is rulesets/tavern-brawl with the invented properties, forms,
// places and entries the abilities golf, hotel, india and juliet are used with.
type itemFixture struct {
	manifest   itemDoc
	entries    map[string]entryDoc
	atoms      map[string]itemDoc
	abilities  map[string]itemDoc
	conditions map[string]itemDoc
}

func compose(atom string, bind itemDoc) itemDoc {
	return itemDoc{"atom": atom, "bind": bind}
}

func targetingAtom(id string, params []any, contributes ...any) itemDoc {
	return itemDoc{"id": id, "params": params, "provides": []any{"reach"}, "consumes": []any{},
		"contributes": contributes}
}

func intParam(name string) itemDoc { return itemDoc{"name": name, "kind": "int"} }

func itemBase(t *testing.T) *itemFixture {
	t.Helper()
	m := readJSONFile(t, filepath.Join("..", "..", "rulesets", "tavern-brawl", "ruleset.json"))
	delete(m, "aim_by_team")
	m["properties"] = append(asList(m["properties"]),
		itemDoc{"key": "quebec", "type": "number", "name": "Quebec", "description": "A number a form lists."},
		itemDoc{"key": "romeo", "type": "number", "name": "Romeo", "description": "Another number a form lists."},
		itemDoc{"key": "sierra", "type": "number", "name": "Sierra", "description": "A number no form lists."},
		itemDoc{"key": "tango", "type": "resource", "name": "Tango", "description": "An invented resource.",
			"default_max_expr": "2", "thresholds": []any{}})
	m["forms"] = []any{
		formDoc{"key": "zulu", "name": "Zulu", "description": "An invented form.", "properties": []any{"quebec", "romeo"}},
		formDoc{"key": "yankee", "name": "Yankee", "description": "Another form.", "properties": []any{"quebec", "romeo"}},
	}
	m["places"] = []any{
		placeDoc{"key": "mike", "name": "Mike", "description": "Holds copies of both forms.",
			"forms": []any{"zulu", "yankee"}, "copies": true},
		placeDoc{"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": []any{"yankee"},
			"states": []any{"lima"}},
		placeDoc{"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true},
	}
	return &itemFixture{
		manifest: m,
		entries: map[string]entryDoc{
			"echo": {"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
				"values": itemDoc{"quebec": 2, "romeo": 6}},
			"foxtrot": {"id": "foxtrot", "name": "Foxtrot", "description": "A zulu extending echo.", "form": "zulu",
				"extends": "echo", "values": itemDoc{"romeo": 8}},
			"delta": {"id": "delta", "name": "Delta", "description": "A yankee.", "form": "yankee",
				"values": itemDoc{"quebec": 1, "romeo": 4}},
		},
		atoms: map[string]itemDoc{
			"item-contest": {"id": "item-contest", "params": []any{itemDoc{"name": "stat", "kind": "number"}},
				"provides": []any{"swing"}, "consumes": []any{"reach"}, "contributes": []any{itemDoc{
					"kind": "resolution", "key": "swing", "roll": "1d20 + @item.{stat}", "vs": "@target.footing",
					"branches": []any{"hit", "miss"}}}},
			"soak-always": {"id": "soak-always", "params": []any{itemDoc{"name": "amount", "kind": "expr"}},
				"provides": []any{}, "consumes": []any{}, "contributes": []any{itemDoc{
					"kind": "outcome", "key": nil, "branch": "always", "effects": []any{
						itemDoc{"resource_change": itemDoc{"resource": "drink", "delta_expr": "{amount}"}}}}}},
		},
		abilities: map[string]itemDoc{
			"golf": {"id": "golf", "name": "Golf", "usage": "at_will", "item": itemDoc{"place": "mike", "form": "zulu"},
				"compose": []any{
					compose("brawl-reach", itemDoc{"reach": 1}),
					compose("item-contest", itemDoc{"stat": "quebec"}),
					compose("drink-soak", itemDoc{"amount": "(@item.quebec)d(@item.romeo)"}),
				}},
			"hotel": {"id": "hotel", "name": "Hotel", "usage": "at_will", "compose": []any{
				compose("brawl-reach", itemDoc{"reach": 1}), compose("towel-off", itemDoc{})}},
			"india": {"id": "india", "name": "India", "usage": itemDoc{"limited": itemDoc{"resource": "tango", "cost": 1}},
				"item": itemDoc{"place": "kilo", "form": "yankee"}, "compose": []any{
					compose("brawl-reach", itemDoc{"reach": 1}), compose("soak-always", itemDoc{"amount": "@item.romeo"})}},
			"juliet": {"id": "juliet", "name": "Juliet", "usage": "at_will", "item": itemDoc{"place": "mike", "form": "zulu"},
				"compose": []any{
					compose("brawl-reach", itemDoc{"reach": "@item.romeo"}), compose("towel-off", itemDoc{})}},
		},
		conditions: map[string]itemDoc{},
	}
}

func (f *itemFixture) bind(ability string, at int, param string, value any) {
	asMap(asMap(asList(f.abilities[ability]["compose"])[at])["bind"])[param] = value
}

func (f *itemFixture) atom(id string) itemDoc {
	return asMap(asList(f.atoms[id]["contributes"])[0])
}

func (f *itemFixture) write(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", "..", "rulesets", "tavern-brawl"), dir)
	stripAimAt(t, dir)
	writeJSONFile(t, filepath.Join(dir, "ruleset.json"), f.manifest)
	writeCatalogue(t, dir, nil)
	for id, e := range f.entries {
		writeJSONFile(t, filepath.Join(dir, "catalogue", id+".json"), e)
	}
	for id, a := range f.atoms {
		writeJSONFile(t, filepath.Join(dir, "atoms", id+".json"), a)
	}
	for id, a := range f.abilities {
		writeJSONFile(t, filepath.Join(dir, "abilities", id+".json"), a)
	}
	for id, c := range f.conditions {
		writeJSONFile(t, filepath.Join(dir, "conditions", id+".json"), c)
	}
	return dir
}

func (f *itemFixture) mustLoad(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(f.write(t))
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func (f *itemFixture) wantRefusal(t *testing.T, file, field, msg string) {
	t.Helper()
	dir := f.write(t)
	_, err := rules.Load(dir)
	want := fmt.Sprintf("rules: %s: field %q: %s", filepath.Join(dir, filepath.FromSlash(file)), field, msg)
	if err == nil || err.Error() != want {
		t.Fatalf("Load = %v, want %q", err, want)
	}
}

func mustBeAnInteger(t *testing.T, written string) string {
	t.Helper()
	var n int
	err := json.Unmarshal([]byte(written), &n)
	if err == nil {
		t.Fatalf("%s decodes as an integer", written)
	}
	return "must be an integer: " + err.Error()
}

// VTT-1082
func TestTheFixtureKeepsEachAbilitysItemAndNoneForOneNamingNone(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for id, want := range map[string]*rules.AbilityItem{
		"golf": {Place: "mike", Form: "zulu"}, "india": {Place: "kilo", Form: "yankee"},
		"juliet": {Place: "mike", Form: "zulu"}, "hotel": nil, "fists": nil,
	} {
		if got := rs.Compiled[id].Item; !reflect.DeepEqual(got, want) {
			t.Errorf("Compiled[%q].Item = %+v, want %+v", id, got, want)
		}
	}
}

// VTT-1082
func TestAnAbilitysItemMustNameAPlaceOfEntriesAndAFormItHolds(t *testing.T) {
	const undeclared = `names place "oscar", which the ruleset does not declare`
	for _, c := range []struct {
		name, field, msg string
		item             itemDoc
	}{
		{"place absent", "item.place", "must not be empty", itemDoc{"form": "zulu"}},
		{"place empty", "item.place", "must not be empty", itemDoc{"place": "", "form": "zulu"}},
		{"place undeclared", "item.place", undeclared, itemDoc{"place": "oscar", "form": "zulu"}},
		{"place holding abilities", "item.place", `names place "november", which holds abilities`,
			itemDoc{"place": "november", "form": "zulu"}},
		{"place before form", "item.place", undeclared, itemDoc{"place": "oscar"}},
		{"nothing", "item.place", "must not be empty", itemDoc{}},
		{"form absent", "item.form", "must not be empty", itemDoc{"place": "mike"}},
		{"form empty", "item.form", "must not be empty", itemDoc{"place": "mike", "form": ""}},
		{"form the place does not hold", "item.form", `names form "zulu", which place "kilo" does not hold`,
			itemDoc{"place": "kilo", "form": "zulu"}},
		{"form none declares", "item.form", `names form "oscar", which place "mike" does not hold`,
			itemDoc{"place": "mike", "form": "oscar"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			f.abilities["golf"]["item"] = c.item
			f.wantRefusal(t, "abilities/golf.json", c.field, c.msg)
		})
	}
}

// VTT-1082
func TestAnAbilitysItemIsReadBeforeItsUsageAndItsBindings(t *testing.T) {
	f := itemBase(t)
	f.abilities["india"]["item"] = itemDoc{"place": "kilo", "form": "zulu"}
	f.abilities["india"]["usage"] = itemDoc{"limited": itemDoc{"resource": "uniform", "cost": 1}}
	f.bind("india", 0, "reach", "x")
	f.bind("india", 1, "amount", "@item.sierra")
	f.wantRefusal(t, "abilities/india.json", "item.form", `names form "zulu", which place "kilo" does not hold`)
}

// VTT-1082
func TestTheAbilitySchemaDescribesAnItemAsAPlaceAndAForm(t *testing.T) {
	schema := readSchema(t, "ability.schema.json")
	if slices.Contains(asList(schema["required"]), any("item")) {
		t.Error("ability.schema.json requires an item")
	}
	item := asMap(asMap(schema["properties"])["item"])
	if item["type"] != "object" || item["additionalProperties"] != false {
		t.Errorf("item = %v, want an object of no other field", item)
	}
	if got := requiredOf(item); !slices.Equal(got, []string{"form", "place"}) {
		t.Errorf("item's required = %v, want form and place", got)
	}
	if desc, _ := item["description"].(string); !strings.Contains(desc, "@item.<key>") {
		t.Errorf("item's description = %q, want it to say how an expression reads the item", desc)
	}
	for _, key := range []string{"place", "form"} {
		p := asMap(asMap(item["properties"])[key])
		if p["type"] != "string" || p["minLength"] != float64(1) || p["description"] == nil {
			t.Errorf("item.%s = %v, want a described non-empty string", key, p)
		}
		f := itemBase(t)
		delete(f.abilities["golf"]["item"].(itemDoc), key)
		f.wantRefusal(t, "abilities/golf.json", "item."+key, "must not be empty")
	}
	bind := asMap(asMap(asMap(asMap(schema["$defs"])["composeEntry"])["properties"])["bind"])
	if desc, _ := bind["description"].(string); !strings.Contains(desc, `"@item.<key>"`) {
		t.Errorf("bind's description = %q, want it to say a reach may be bound to the item", desc)
	}
}

// VTT-1083
func TestAnAbilityNamingNoItemThatReadsAnItemIsRefused(t *testing.T) {
	const quebec = "reads @item.quebec, and the ability names no item"
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.abilities["hotel"]["compose"] = []any{compose("brawl-reach", itemDoc{"reach": 1}),
			compose("item-contest", itemDoc{"stat": "quebec"})}
		f.wantRefusal(t, "abilities/hotel.json", "compose[1].resolution.roll", quebec)
	})
	t.Run("in a vs", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["roll"] = "1d20 + @caster.{stat}"
		f.atom("item-contest")["vs"] = "@target.footing + @item.{stat}"
		f.abilities["hotel"]["compose"] = []any{compose("brawl-reach", itemDoc{"reach": 1}),
			compose("item-contest", itemDoc{"stat": "quebec"})}
		f.wantRefusal(t, "abilities/hotel.json", "compose[1].resolution.vs", quebec)
	})
	for _, c := range []struct{ name, amount, msg string }{
		{"in a delta", "@item.quebec", quebec},
		{"as a resource", "#item.quebec", "reads #item.quebec, and the ability names no item"},
		{"with a key no form lists", "@item.sierra", "reads @item.sierra, and the ability names no item"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			f.abilities["hotel"]["compose"] = []any{compose("brawl-reach", itemDoc{"reach": 1}),
				compose("soak-always", itemDoc{"amount": c.amount})}
			f.wantRefusal(t, "abilities/hotel.json", "compose[1].contributes[0].effects[0].resource_change.delta_expr", c.msg)
		})
	}
}

// VTT-1083
func TestAnItemReadAsAResourceIsRefused(t *testing.T) {
	t.Run("in a delta", func(t *testing.T) {
		f := itemBase(t)
		f.bind("golf", 2, "amount", "(#item.quebec)d(@item.romeo)")
		f.wantRefusal(t, "abilities/golf.json", "compose[2].contributes[0].effects[0].resource_change.delta_expr",
			"reads #item.quebec, and an item holds number values only")
	})
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["roll"] = "1d20 + #item.{stat}"
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.roll",
			"reads #item.quebec, and an item holds number values only")
	})
}

// VTT-1084
func TestAnItemKeyTheItemsFormDoesNotListIsRefused(t *testing.T) {
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.bind("golf", 1, "stat", "sierra")
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.roll", `reads @item.sierra, which form "zulu" does not list`)
	})
	t.Run("a key no property declares", func(t *testing.T) {
		f := itemBase(t)
		f.bind("golf", 2, "amount", "(@item.quebec)d(@item.uniform)")
		f.wantRefusal(t, "abilities/golf.json", "compose[2].contributes[0].effects[0].resource_change.delta_expr",
			`reads @item.uniform, which form "zulu" does not list`)
	})
	t.Run("of another form", func(t *testing.T) {
		f := itemBase(t)
		f.bind("india", 1, "amount", "@item.sierra")
		f.wantRefusal(t, "abilities/india.json", "compose[1].contributes[0].effects[0].resource_change.delta_expr",
			`reads @item.sierra, which form "yankee" does not list`)
	})
}

// VTT-1083 VTT-1084
func TestAnAbilityReadsItsItemInARollAVsAndADelta(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	golf := rs.Compiled["golf"]
	if got := golf.Resolution.RollSrc; got != "1d20 + @item.quebec" {
		t.Errorf("golf's roll = %q", got)
	}
	if got := golf.BranchOutcomes[0][0].ResourceChange.DeltaExprSrc; got != "((@item.quebec)d(@item.romeo))" {
		t.Errorf("golf's hit delta = %q", got)
	}
	if got := rs.Compiled["india"].Effects[0].ResourceChange.DeltaExprSrc; got != "(@item.romeo)" {
		t.Errorf("india's delta = %q", got)
	}
	f := itemBase(t)
	f.atom("item-contest")["vs"] = "@target.footing + @item.romeo"
	if got := f.mustLoad(t).Compiled["golf"].Resolution.VsSrc; got != "@target.footing + @item.romeo" {
		t.Errorf("golf's vs = %q", got)
	}
}

// VTT-630
func TestAnItemReadInASingleActorPositionIsRefused(t *testing.T) {
	const scoped = "must not contain a scoped reference (@caster.x / @target.x): "
	drink := func(f *itemFixture) itemDoc { return asMap(asList(f.manifest["properties"])[3]) }
	for _, c := range []struct{ name, written, msg string }{
		{"an item", "3 + @item.quebec", "reads @item.quebec, and default_max_expr is a single-actor position, which reads no item"},
		{"an item's resource", "3 + #item.tango", "reads #item.tango, and default_max_expr is a single-actor position, which reads no item"},
		{"an item before the caster", "@caster.grit + @item.quebec",
			"reads @item.quebec, and default_max_expr is a single-actor position, which reads no item"},
		{"the caster", "3 + @caster.grit", scoped + "default_max_expr is a single-actor position, write a bare reference instead"},
		{"the target", "3 + @target.grit", scoped + "default_max_expr is a single-actor position, write a bare reference instead"},
	} {
		t.Run("default_max_expr reading "+c.name, func(t *testing.T) {
			f := itemBase(t)
			drink(f)["default_max_expr"] = c.written
			f.wantRefusal(t, "ruleset.json", "properties[3].default_max_expr", c.msg)
		})
	}
	for _, c := range []struct{ name, written, msg string }{
		{"an item", "#drink + @item.quebec", "reads @item.quebec, and threshold when is a single-actor position, which reads no item"},
		{"an item before the target", "#target.drink + @item.quebec",
			"reads @item.quebec, and threshold when is a single-actor position, which reads no item"},
		{"the caster", "#caster.drink", scoped + "threshold when is a single-actor position, write a bare reference instead"},
	} {
		t.Run("when reading "+c.name, func(t *testing.T) {
			f := itemBase(t)
			asMap(asList(drink(f)["thresholds"])[0])["when"] = c.written
			f.wantRefusal(t, "ruleset.json", "properties[3].thresholds[0].when", c.msg)
		})
	}
}

// VTT-1085
func TestAPropertyKeyThatIsAScopeWordIsRefused(t *testing.T) {
	for _, word := range []string{"caster", "target", "item"} {
		t.Run(word, func(t *testing.T) {
			f := itemBase(t)
			f.manifest["properties"] = append(asList(f.manifest["properties"]),
				itemDoc{"key": word, "type": "number", "name": "Word", "description": "A scope word."})
			f.wantRefusal(t, "ruleset.json", "properties[9].key", fmt.Sprintf(
				`property key %q is a reserved scope word (caster/target/item): "@%s.x" would read %s as a scope`, word, word, word))
		})
	}
	f := itemBase(t)
	f.manifest["properties"] = append(asList(f.manifest["properties"]),
		itemDoc{"key": "items", "type": "number", "name": "Items", "description": "Not a scope word."})
	f.mustLoad(t)
}

// VTT-1086
func TestAConditionWhoseIDIsAScopeWordIsRefused(t *testing.T) {
	for _, word := range []string{"caster", "target", "item"} {
		t.Run(word, func(t *testing.T) {
			f := itemBase(t)
			f.conditions[word] = itemDoc{"id": word, "name": "Word"}
			f.wantRefusal(t, "conditions/"+word+".json", "id", fmt.Sprintf("condition id %q is a reserved scope word "+
				"(caster/target/item): reserved against condition ids too so a condition-kind param binding cannot "+
				"occupy a ref scope position (finding F2)", word))
		})
	}
	f := itemBase(t)
	f.conditions["items"] = itemDoc{"id": "items", "name": "Items"}
	f.mustLoad(t)
}

// VTT-1087
func TestAnItemOfAFormNoEntryHasIsRefused(t *testing.T) {
	t.Run("only another form's entries", func(t *testing.T) {
		f := itemBase(t)
		delete(f.entries, "echo")
		delete(f.entries, "foxtrot")
		f.wantRefusal(t, "abilities/golf.json", "item.form", `names form "zulu", which no catalogue entry has`)
	})
	t.Run("no catalogue", func(t *testing.T) {
		f := itemBase(t)
		f.entries = nil
		f.wantRefusal(t, "abilities/golf.json", "item.form", `names form "zulu", which no catalogue entry has`)
	})
	t.Run("of the other form", func(t *testing.T) {
		f := itemBase(t)
		delete(f.entries, "delta")
		f.wantRefusal(t, "abilities/india.json", "item.form", `names form "yankee", which no catalogue entry has`)
	})
	t.Run("after one namespace", func(t *testing.T) {
		f := itemBase(t)
		f.entries = map[string]entryDoc{"hotel": {"id": "hotel", "name": "Hotel", "description": "A clash.",
			"form": "yankee", "values": itemDoc{}}}
		dir := f.write(t)
		_, err := rules.Load(dir)
		want := fmt.Sprintf(`rules: %s: field "id": "hotel" is declared by %s too; an entry, an ability and a `+
			"condition never share an id", filepath.Join(dir, "catalogue", "hotel.json"),
			filepath.Join(dir, "abilities", "hotel.json"))
		if err == nil || err.Error() != want {
			t.Fatalf("Load = %v, want %q", err, want)
		}
	})
}

// VTT-1088
func TestAnEntryOfTheItemsFormHoldingNoValueForAKeyTheAbilityReadsIsRefused(t *testing.T) {
	const roll, golfDelta = "compose[1].resolution.roll", "compose[2].contributes[0].effects[0].resource_change.delta_expr"
	for _, c := range []struct {
		name, file, field, msg string
		edit                   func(f *itemFixture)
	}{
		{"a key the damage reads", "abilities/golf.json", golfDelta,
			`reads @item.romeo, and entry "echo" of form "zulu" holds no value for it`,
			func(f *itemFixture) { f.entries["echo"]["values"] = itemDoc{"quebec": 2} }},
		{"the first key read", "abilities/golf.json", roll,
			`reads @item.quebec, and entry "echo" of form "zulu" holds no value for it`,
			func(f *itemFixture) { f.entries["echo"]["values"] = itemDoc{"romeo": 6} }},
		{"an entry extending none", "abilities/golf.json", roll,
			`reads @item.quebec, and entry "foxtrot" of form "zulu" holds no value for it`,
			func(f *itemFixture) { delete(f.entries["foxtrot"], "extends") }},
		{"the other form", "abilities/india.json", "compose[1].contributes[0].effects[0].resource_change.delta_expr",
			`reads @item.romeo, and entry "delta" of form "yankee" holds no value for it`,
			func(f *itemFixture) { f.entries["delta"]["values"] = itemDoc{"quebec": 1} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			c.edit(f)
			f.wantRefusal(t, c.file, c.field, c.msg)
		})
	}
}

// VTT-1088
func TestAnEntryHoldsTheValuesItExtendsForTheKeysAnAbilityReads(t *testing.T) {
	f := itemBase(t)
	f.entries["delta"]["values"] = itemDoc{"romeo": 4}
	rs := f.mustLoad(t)
	if _, own := f.entries["foxtrot"]["values"].(itemDoc)["quebec"]; own || rs.Catalogue["foxtrot"].Values["quebec"] != 2 {
		t.Fatalf("foxtrot = %v, want quebec from echo only", rs.Catalogue["foxtrot"].Values)
	}
}

// VTT-1093
func TestAReachBoundToTheItemIsKeptAsTheKeyItReads(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for id, want := range map[string]rules.Targeting{
		"juliet": {RangeFrom: "romeo", MaxTargets: 1},
		"golf":   {Range: 1, MaxTargets: 1},
		"hotel":  {Range: 1, MaxTargets: 1},
	} {
		if got := rs.Compiled[id].Targeting; !reflect.DeepEqual(got, want) {
			t.Errorf("Compiled[%q].Targeting = %+v, want %+v", id, got, want)
		}
	}
}

// VTT-1093
func TestAReachBoundToTheItemIsRefusedUnlessTheFormListsItAndOnlyTheRangeReadsIt(t *testing.T) {
	spread := targetingAtom("spread-reach", []any{intParam("reach"), intParam("width")},
		itemDoc{"kind": "targeting", "range": "{reach}", "max_targets": "{width}"})
	doubled := targetingAtom("doubled-reach", []any{intParam("reach")},
		itemDoc{"kind": "targeting", "range": "{reach}", "max_targets": "{reach}"})
	contest := targetingAtom("reach-contest", []any{intParam("reach")},
		itemDoc{"kind": "targeting", "range": "{reach}", "max_targets": 1},
		itemDoc{"kind": "resolution", "key": "swing", "roll": "1d20 + {reach}", "vs": "@target.footing",
			"branches": []any{"hit", "miss"}})
	contest["provides"] = []any{"swing"}
	trailing := targetingAtom("trailing-reach", []any{intParam("reach"), intParam("lean")},
		itemDoc{"kind": "targeting", "range": "{reach}", "max_targets": 1},
		itemDoc{"kind": "resolution", "key": "swing", "roll": "1d20 + {lean} + {reach}", "vs": "@target.footing",
			"branches": []any{"hit", "miss"}})
	trailing["provides"] = []any{"swing"}
	edge := itemDoc{"id": "edge-soak", "params": []any{intParam("edge")}, "provides": []any{}, "consumes": []any{},
		"contributes": []any{itemDoc{"kind": "outcome", "key": nil, "branch": "always", "effects": []any{
			itemDoc{"resource_change": itemDoc{"resource": "drink", "delta_expr": "{edge}"}}}}}}
	for _, c := range []struct {
		name, ability, field, msg string
		atom                      itemDoc
		compose                   []any
	}{
		{"in an ability naming no item", "hotel", "compose[0].bind.reach", "binds @item.romeo, and the ability names no item",
			nil, []any{compose("brawl-reach", itemDoc{"reach": "@item.romeo"}), compose("towel-off", itemDoc{})}},
		{"naming no item before a key no form lists", "hotel", "compose[0].bind.reach",
			"binds @item.sierra, and the ability names no item",
			nil, []any{compose("brawl-reach", itemDoc{"reach": "@item.sierra"}), compose("towel-off", itemDoc{})}},
		{"a key the form does not list", "juliet", "compose[0].bind.reach", `binds @item.sierra, which form "zulu" does not list`,
			nil, []any{compose("brawl-reach", itemDoc{"reach": "@item.sierra"}), compose("towel-off", itemDoc{})}},
		{"a param the range does not name", "juliet", "compose[0].bind.width",
			`binds @item.romeo, and only the param that atom "spread-reach"'s targeting range names may`,
			spread, []any{compose("spread-reach", itemDoc{"reach": 1, "width": "@item.romeo"}), compose("towel-off", itemDoc{})}},
		{"a key before the param", "juliet", "compose[0].bind.width", `binds @item.sierra, which form "zulu" does not list`,
			spread, []any{compose("spread-reach", itemDoc{"reach": 1, "width": "@item.sierra"}), compose("towel-off", itemDoc{})}},
		{"a param of an atom contributing no targeting", "juliet", "compose[1].bind.edge",
			`binds @item.romeo, and only the param that atom "edge-soak"'s targeting range names may`,
			edge, []any{compose("brawl-reach", itemDoc{"reach": 1}), compose("edge-soak", itemDoc{"edge": "@item.romeo"})}},
		{"a param the maximum reads too", "juliet", "compose[0].bind.reach",
			`binds @item.romeo, and atom "doubled-reach" reads "reach" in another field too`,
			doubled, []any{compose("doubled-reach", itemDoc{"reach": "@item.romeo"}), compose("towel-off", itemDoc{})}},
		{"a param a roll reads too", "juliet", "compose[0].bind.reach",
			`binds @item.romeo, and atom "reach-contest" reads "reach" in another field too`,
			contest, []any{compose("reach-contest", itemDoc{"reach": "@item.romeo"}), compose("drink-soak", itemDoc{"amount": "1"})}},
		{"a param a roll reads after another param", "juliet", "compose[0].bind.reach",
			`binds @item.romeo, and atom "trailing-reach" reads "reach" in another field too`,
			trailing, []any{compose("trailing-reach", itemDoc{"reach": "@item.romeo", "lean": 1}),
				compose("drink-soak", itemDoc{"amount": "1"})}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			if c.atom != nil {
				f.atoms[c.atom["id"].(string)] = c.atom
			}
			f.abilities[c.ability]["compose"] = c.compose
			f.wantRefusal(t, "abilities/"+c.ability+".json", c.field, c.msg)
		})
	}
}

// VTT-1093
func TestAnyOtherIntBindingIsReadAsBefore(t *testing.T) {
	for _, written := range []string{`"romeo"`, `"@item."`, `"@item.romeo + 1"`, `"@caster.romeo"`, `" @item.romeo"`} {
		t.Run(written, func(t *testing.T) {
			f := itemBase(t)
			var value any
			if err := json.Unmarshal([]byte(written), &value); err != nil {
				t.Fatal(err)
			}
			f.bind("juliet", 0, "reach", value)
			f.wantRefusal(t, "abilities/juliet.json", "compose[0].bind.reach", mustBeAnInteger(t, written))
		})
	}
	f := itemBase(t)
	f.bind("golf", 0, "reach", 3)
	if got := f.mustLoad(t).Compiled["golf"].Targeting; !reflect.DeepEqual(got, rules.Targeting{Range: 3, MaxTargets: 1}) {
		t.Errorf("golf's targeting = %+v, want range 3", got)
	}
}

// VTT-1094
func TestAnEntryWhoseReachIsAbsentOrNegativeIsRefused(t *testing.T) {
	const reach = "compose[0].bind.reach"
	for _, c := range []struct {
		name, msg string
		edit      func(f *itemFixture)
	}{
		{"negative", `binds @item.romeo as the reach, and entry "echo" of form "zulu" holds -1 for it: ` +
			"a reach must not be negative", func(f *itemFixture) { f.entries["echo"]["values"] = itemDoc{"quebec": 2, "romeo": -1} }},
		{"negative in the entry extending", `binds @item.romeo as the reach, and entry "foxtrot" of form "zulu" holds -2 ` +
			"for it: a reach must not be negative", func(f *itemFixture) { f.entries["foxtrot"]["values"] = itemDoc{"romeo": -2} }},
		{"absent", `reads @item.romeo, and entry "echo" of form "zulu" holds no value for it`, func(f *itemFixture) {
			delete(f.abilities, "golf")
			f.entries["echo"]["values"] = itemDoc{"quebec": 2}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			c.edit(f)
			f.wantRefusal(t, "abilities/juliet.json", reach, c.msg)
		})
	}
	f := itemBase(t)
	f.entries["echo"]["values"] = itemDoc{"quebec": 2, "romeo": 0}
	f.entries["foxtrot"]["values"] = itemDoc{}
	if got := f.mustLoad(t).Catalogue["foxtrot"].Values["romeo"]; got != 0 {
		t.Fatalf("foxtrot's romeo = %d, want 0 from echo", got)
	}
}

func TestTheAtomSchemaSaysATargetingRangeParamMayBeBoundToTheItem(t *testing.T) {
	desc, _ := asMap(asMap(readSchema(t, "atom.schema.json")["$defs"])["intOrParam"])["description"].(string)
	for _, want := range []string{`"@item.<key>"`, "the value the use's entry holds"} {
		if !strings.Contains(desc, want) {
			t.Errorf("intOrParam's description = %q, want it to say %q", desc, want)
		}
	}
	if strings.Contains(desc, "compile-time constant") {
		t.Errorf("intOrParam's description = %q, which calls a range a compile-time constant", desc)
	}
}
