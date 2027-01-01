package rules_test

import (
	"fmt"
	"maps"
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
	procedures map[string]itemDoc
	abilities  map[string]itemDoc
	conditions map[string]itemDoc
}

func itemCall(id string, with itemDoc, as string) itemDoc {
	step := itemDoc{"call": id, "with": with}
	if as != "" {
		step["as"] = as
	}
	return step
}

func itemLap(steps ...any) []any {
	return []any{itemDoc{"each": "target", "steps": steps}}
}

func itemContested(stat string, hit ...any) []any {
	hit = append([]any{}, hit...)
	return itemLap(itemCall("item-contest", itemDoc{"stat": stat}, "swing"),
		itemDoc{"branch": "swing", "arms": itemDoc{"hit": hit, "miss": []any{}}})
}

func itemReach(reach any) itemDoc { return itemDoc{"range": reach, "max_targets": 1} }

func drinkBy(by string) itemDoc {
	return itemDoc{"effect": "resource_change", "resource": "drink", "by": by, "on": "target"}
}

func itemProcedure(id string, params itemDoc, result string, steps ...any) itemDoc {
	p := itemDoc{"id": id, "params": params, "steps": steps}
	if result != "" {
		p["result"] = result
	}
	return p
}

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
			"forms": []any{"zulu", "yankee"}, "others_may_choose": false, "copies": true},
		placeDoc{"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": []any{"yankee"}, "others_may_choose": false,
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
		procedures: map[string]itemDoc{
			"item-contest": itemProcedure("item-contest", itemDoc{"stat": "number"}, "landed",
				itemDoc{"roll": "1d20 + @item.{stat}", "as": "attack"},
				itemDoc{"compare": "attack", "is": "at_least", "against": "@target.footing",
					"then": "hit", "else": "miss", "as": "landed"},
				itemDoc{"outcome": "landed", "from": "attack"}),
			"drink-soak": itemProcedure("drink-soak", itemDoc{"amount": "expr"}, "",
				itemDoc{"roll": "{amount}", "as": "spill"}, drinkBy("$spill")),
			"soak-always": itemProcedure("soak-always", itemDoc{"amount": "expr"}, "", drinkBy("{amount}")),
		},
		abilities: map[string]itemDoc{
			"golf": {"id": "golf", "name": "Golf", "usage": "at_will", "item": itemDoc{"place": "mike", "form": "zulu"},
				"targeting": itemReach(1),
				"procedure": itemContested("quebec",
					itemCall("drink-soak", itemDoc{"amount": "(@item.quebec)d(@item.romeo)"}, ""))},
			"hotel": {"id": "hotel", "name": "Hotel", "usage": "at_will", "targeting": itemReach(1),
				"procedure": itemLap(drinkBy("0 - #target.drink"))},
			"india": {"id": "india", "name": "India", "usage": itemDoc{"limited": itemDoc{"resource": "tango", "cost": 1}},
				"item": itemDoc{"place": "kilo", "form": "yankee"}, "targeting": itemReach(1),
				"procedure": itemLap(itemCall("soak-always", itemDoc{"amount": "@item.romeo"}, ""))},
			"juliet": {"id": "juliet", "name": "Juliet", "usage": "at_will", "item": itemDoc{"place": "mike", "form": "zulu"},
				"targeting": itemReach("@item.romeo"), "procedure": itemLap(drinkBy("0 - #target.drink"))},
		},
		conditions: map[string]itemDoc{},
	}
}

func callsOf(doc any, id string) []itemDoc {
	var out []itemDoc
	switch v := doc.(type) {
	case itemDoc:
		if v["call"] == id {
			out = append(out, v)
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			out = append(out, callsOf(v[key], id)...)
		}
	case []any:
		for _, e := range v {
			out = append(out, callsOf(e, id)...)
		}
	}
	return out
}

func (f *itemFixture) with(ability, procedure string) itemDoc {
	return asMap(callsOf(f.abilities[ability]["procedure"], procedure)[0]["with"])
}

func (f *itemFixture) step(procedure string, i int) itemDoc {
	return asMap(asList(f.procedures[procedure]["steps"])[i])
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
	for id, p := range f.procedures {
		writeJSONFile(t, filepath.Join(dir, "procedures", id+".json"), p)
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

const (
	contestStep = "procedure[0].steps[0].call(item-contest).steps"
	soakRoll    = "procedure[0].steps[1].arms.hit[0].call(drink-soak).steps[0].roll"
	alwaysBy    = "procedure[0].steps[0].call(soak-always).steps[0].by"
	hitBy       = "procedure[0].steps[1].arms.hit[0].call(soak-always).steps[0].by"
)

func (f *itemFixture) hitBy(amount string) {
	f.abilities["golf"]["procedure"] = itemContested("quebec",
		itemCall("soak-always", itemDoc{"amount": amount}, ""))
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
	f.abilities["india"]["targeting"] = itemReach("x")
	f.with("india", "soak-always")["amount"] = "@item.sierra"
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
	reach := asMap(asMap(asMap(asMap(schema["properties"])["targeting"])["properties"])["range"])
	desc, _ := reach["description"].(string)
	for _, want := range []string{`"@item.<key>"`, "the value the use's entry holds"} {
		if !strings.Contains(desc, want) {
			t.Errorf("range's description = %q, want it to say %q", desc, want)
		}
	}
}

// VTT-1498
func TestAnAbilityNamingNoItemThatReadsAnItemIsRefused(t *testing.T) {
	const quebec = "reads @item.quebec, and the ability names no item"
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.abilities["hotel"]["procedure"] = itemContested("quebec")
		f.wantRefusal(t, "abilities/hotel.json", contestStep+"[0].roll", quebec)
	})
	t.Run("in a vs", func(t *testing.T) {
		f := itemBase(t)
		f.step("item-contest", 0)["roll"] = "1d20 + @caster.{stat}"
		f.step("item-contest", 1)["against"] = "@target.footing + @item.{stat}"
		f.abilities["hotel"]["procedure"] = itemContested("quebec")
		f.wantRefusal(t, "abilities/hotel.json", contestStep+"[1].against", quebec)
	})
	for _, c := range []struct{ name, amount, msg string }{
		{"in a delta", "@item.quebec", quebec},
		{"as a resource", "#item.quebec", "reads #item.quebec, and the ability names no item"},
		{"with a key no form lists", "@item.sierra", "reads @item.sierra, and the ability names no item"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			f.abilities["hotel"]["procedure"] = itemLap(itemCall("soak-always", itemDoc{"amount": c.amount}, ""))
			f.wantRefusal(t, "abilities/hotel.json", alwaysBy, c.msg)
		})
	}
}

// VTT-1498
func TestAnItemReadAsAResourceIsRefused(t *testing.T) {
	t.Run("in a delta", func(t *testing.T) {
		f := itemBase(t)
		f.with("golf", "drink-soak")["amount"] = "(#item.quebec)d(@item.romeo)"
		f.wantRefusal(t, "abilities/golf.json", soakRoll,
			"reads #item.quebec, and an item holds no resource")
	})
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.step("item-contest", 0)["roll"] = "1d20 + #item.{stat}"
		f.wantRefusal(t, "abilities/golf.json", contestStep+"[0].roll",
			"reads #item.quebec, and an item holds no resource")
	})
}

// VTT-1084
func TestAnItemKeyTheItemsFormDoesNotListIsRefused(t *testing.T) {
	t.Run("in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.with("golf", "item-contest")["stat"] = "sierra"
		f.wantRefusal(t, "abilities/golf.json", contestStep+"[0].roll", `reads @item.sierra, which form "zulu" does not list`)
	})
	t.Run("a key no property declares", func(t *testing.T) {
		f := itemBase(t)
		f.with("golf", "drink-soak")["amount"] = "(@item.quebec)d(@item.uniform)"
		f.wantRefusal(t, "abilities/golf.json", soakRoll,
			`reads @item.uniform, which form "zulu" does not list`)
	})
	t.Run("of another form", func(t *testing.T) {
		f := itemBase(t)
		f.with("india", "soak-always")["amount"] = "@item.sierra"
		f.wantRefusal(t, "abilities/india.json", alwaysBy,
			`reads @item.sierra, which form "yankee" does not list`)
	})
}

// VTT-1498 VTT-1084
func TestAnAbilityReadsItsItemInARollAVsAndADelta(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	golf := rs.Compiled["golf"]
	if got := firstStep[rules.RollStep](t, golf).Roll.String(); got != "1d20 + @item.quebec" {
		t.Errorf("golf's roll = %q", got)
	}
	if got := stepsOf[rules.RollStep](golf)[1].Roll.String(); got != "((@item.quebec)d(@item.romeo))" {
		t.Errorf("golf's hit delta = %q", got)
	}
	if got := firstStep[rules.EffectStep](t, rs.Compiled["india"]).By.String(); got != "(@item.romeo)" {
		t.Errorf("india's delta = %q", got)
	}
	f := itemBase(t)
	f.step("item-contest", 1)["against"] = "@target.footing + @item.romeo"
	if got := firstStep[rules.CompareStep](t, f.mustLoad(t).Compiled["golf"]).Against.String(); got != "@target.footing + @item.romeo" {
		t.Errorf("golf's vs = %q", got)
	}
}

// VTT-1347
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
			f.wantRefusal(t, "ruleset.json", "properties[10].key", fmt.Sprintf(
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
		want := fmt.Sprintf(`rules: %s: field "id": "hotel" is declared by %s too; an entry, an ability, a `+
			"condition and a chart never share an id", filepath.Join(dir, "catalogue", "hotel.json"),
			filepath.Join(dir, "abilities", "hotel.json"))
		if err == nil || err.Error() != want {
			t.Fatalf("Load = %v, want %q", err, want)
		}
	})
}

// VTT-1088
func TestAnEntryOfTheItemsFormHoldingNoValueForAKeyTheAbilityReadsIsRefused(t *testing.T) {
	const roll, golfDelta = contestStep + "[0].roll", soakRoll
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
		{"the other form", "abilities/india.json", alwaysBy,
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

// VTT-1348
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

// VTT-1348
func TestAReachReadFromTheItemIsRefusedUnlessTheAbilityNamesAnItemWhoseFormListsIt(t *testing.T) {
	for _, c := range []struct{ name, ability, reach, msg string }{
		{"in an ability naming no item", "hotel", "@item.romeo", "binds @item.romeo, and the ability names no item"},
		{"naming no item before a key no form lists", "hotel", "@item.sierra",
			"binds @item.sierra, and the ability names no item"},
		{"a key the form does not list", "juliet", "@item.sierra", `binds @item.sierra, which form "zulu" does not list`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := itemBase(t)
			f.abilities[c.ability]["targeting"] = itemReach(c.reach)
			f.wantRefusal(t, "abilities/"+c.ability+".json", "targeting.range", c.msg)
		})
	}
}

// VTT-1348
func TestARangeThatIsNeitherAWholeNumberNorAnItemsKeyIsRefused(t *testing.T) {
	const words = `must be a whole number, or "@item.<key>" in an ability that names an item`
	for _, written := range []string{"romeo", "@item.", "@item.romeo + 1", "@caster.romeo", " @item.romeo"} {
		t.Run(written, func(t *testing.T) {
			f := itemBase(t)
			f.abilities["juliet"]["targeting"] = itemReach(written)
			f.wantRefusal(t, "abilities/juliet.json", "targeting.range", words)
		})
	}
	f := itemBase(t)
	f.abilities["golf"]["targeting"] = itemReach(3)
	if got := f.mustLoad(t).Compiled["golf"].Targeting; !reflect.DeepEqual(got, rules.Targeting{Range: 3, MaxTargets: 1}) {
		t.Errorf("golf's targeting = %+v, want range 3", got)
	}
}

// VTT-1094
func TestAnEntryWhoseReachIsAbsentOrNegativeIsRefused(t *testing.T) {
	const reach = "targeting.range"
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
