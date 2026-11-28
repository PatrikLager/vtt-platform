package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type qaaiDoc = map[string]any

type qaaiSpec struct {
	manifest func(m qaaiDoc)
	files    map[string]any
	drop     []string
}

func qaaiCopy(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if rel == "goldens" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func qaaiWrite(t *testing.T, dir, rel string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func qaaiNamed(key string) qaaiDoc {
	return qaaiDoc{"key": key, "name": strings.ToUpper(key),
		"description": "The fixture's " + key + "."}
}

func qaaiProp(key, typ string) qaaiDoc {
	p := qaaiNamed(key)
	p["type"] = typ
	return p
}

func qaaiEntry(id, form string, values qaaiDoc, extends string) qaaiDoc {
	e := qaaiDoc{"id": id, "name": strings.ToUpper(id),
		"description": "The fixture's " + id + ".", "form": form, "values": values}
	if extends != "" {
		e["extends"] = extends
	}
	return e
}

func qaaiAbility(id string, item qaaiDoc, compose ...qaaiDoc) qaaiDoc {
	a := qaaiDoc{"id": id, "name": strings.ToUpper(id), "usage": "at_will",
		"compose": compose}
	if item != nil {
		a["item"] = item
	}
	return a
}

func qaaiItem(place, form string) qaaiDoc {
	return qaaiDoc{"place": place, "form": form}
}

func qaaiUse(atom string, bind qaaiDoc) qaaiDoc {
	if bind == nil {
		bind = qaaiDoc{}
	}
	return qaaiDoc{"atom": atom, "bind": bind}
}

func qaaiResolution(id, roll, vs string) qaaiDoc {
	return qaaiDoc{"id": id, "params": []any{}, "provides": []any{"blow"},
		"consumes": []any{"reach"}, "contributes": []any{qaaiDoc{
			"kind": "resolution", "key": "blow", "roll": roll, "vs": vs,
			"branches": []any{"hit", "miss"}}}}
}

func qaaiOnHit(id, delta string) qaaiDoc {
	return qaaiDoc{"id": id, "params": []any{}, "provides": []any{},
		"consumes": []any{"blow"}, "contributes": []any{qaaiDoc{
			"kind": "outcome", "key": "blow", "branch": "hit",
			"effects": []any{qaaiDoc{"resource_change": qaaiDoc{
				"resource": "drink", "delta_expr": delta}}}}}}
}

func qaaiBaseFiles() map[string]any {
	return map[string]any{
		"catalogue/echo.json": qaaiEntry("echo", "zulu",
			qaaiDoc{"quebec": 3, "romeo": 5}, ""),
		"catalogue/foxtrot.json": qaaiEntry("foxtrot", "zulu",
			qaaiDoc{"romeo": 2}, "echo"),
		"catalogue/delta.json": qaaiEntry("delta", "yankee",
			qaaiDoc{"quebec": 7}, ""),
		"atoms/item-contest.json": qaaiResolution("item-contest",
			"(@item.quebec)d(@item.romeo)", "@target.footing + @item.romeo"),
		"atoms/item-soak.json": qaaiOnHit("item-soak", "@item.romeo"),
		"atoms/volley-reach.json": qaaiDoc{"id": "volley-reach",
			"params": []any{qaaiDoc{"name": "reach", "kind": "int"},
				qaaiDoc{"name": "count", "kind": "int"}},
			"provides": []any{"reach"}, "consumes": []any{},
			"contributes": []any{qaaiDoc{"kind": "targeting",
				"range": "{reach}", "max_targets": "{count}"}}},
		"atoms/reach-echo.json": qaaiDoc{"id": "reach-echo",
			"params":   []any{qaaiDoc{"name": "reach", "kind": "int"}},
			"provides": []any{"reach"}, "consumes": []any{},
			"contributes": []any{
				qaaiDoc{"kind": "targeting", "range": "{reach}", "max_targets": 1},
				qaaiDoc{"kind": "outcome", "key": nil, "branch": "always",
					"effects": []any{qaaiDoc{"resource_change": qaaiDoc{
						"resource": "drink", "delta_expr": "{reach}"}}}}}},
	}
}

func qaaiBaseManifest(m qaaiDoc) {
	m["properties"] = append(m["properties"].([]any), qaaiProp("quebec", "number"),
		qaaiProp("romeo", "number"), qaaiProp("sierra", "number"))
	zulu := qaaiNamed("zulu")
	zulu["properties"] = []any{"quebec", "romeo"}
	yankee := qaaiNamed("yankee")
	yankee["properties"] = []any{"quebec"}
	m["forms"] = []any{zulu, yankee}
	mike := qaaiNamed("mike")
	mike["forms"] = []any{"zulu", "yankee"}
	mike["copies"] = true
	kilo := qaaiNamed("kilo")
	kilo["forms"] = []any{"yankee"}
	kilo["states"] = []any{"lima"}
	november := qaaiNamed("november")
	november["abilities"] = true
	m["places"] = []any{mike, kilo, november}
}

func qaaiBuild(t *testing.T, s qaaiSpec) string {
	t.Helper()
	dir := t.TempDir()
	qaaiCopy(t, filepath.Join("..", "..", "rulesets", "tavern-brawl"), dir)
	raw, err := os.ReadFile(filepath.Join(dir, "ruleset.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m qaaiDoc
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	qaaiBaseManifest(m)
	if s.manifest != nil {
		s.manifest(m)
	}
	qaaiWrite(t, dir, "ruleset.json", m)
	files := qaaiBaseFiles()
	for k, v := range s.files {
		files[k] = v
	}
	for _, k := range s.drop {
		delete(files, k)
	}
	for k, v := range files {
		qaaiWrite(t, dir, k, v)
	}
	return dir
}

func qaaiLoad(t *testing.T, s qaaiSpec) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qaaiBuild(t, s))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

var qaaiFieldRe = regexp.MustCompile(`: field "([^"]*)": (.*)$`)

// qaaiRefused fails unless Load refuses s on the file rel and names a field;
// it answers that field and the message after it.
func qaaiRefused(t *testing.T, s qaaiSpec, rel string) (string, string) {
	t.Helper()
	dir := qaaiBuild(t, s)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatalf("Load accepted the ruleset, want a refusal on %s", rel)
	}
	want := filepath.Join(dir, filepath.FromSlash(rel))
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal names no %s: %v", rel, err)
	}
	m := qaaiFieldRe.FindStringSubmatch(strings.ReplaceAll(err.Error(), want, "<file>"))
	if m == nil {
		t.Fatalf("refusal names no field: %v", err)
	}
	return m[1], m[2]
}

func qaaiAbilityFile(id string) string { return "abilities/" + id + ".json" }

func qaaiOne(id string, a qaaiDoc) qaaiSpec {
	return qaaiSpec{files: map[string]any{qaaiAbilityFile(id): a}}
}

func qaaiFieldEnds(t *testing.T, field, want string) {
	t.Helper()
	if !strings.HasSuffix(field, want) {
		t.Fatalf("field = %q, want one ending %q", field, want)
	}
}

func qaaiNames(t *testing.T, field, msg string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(field+": "+msg, w) {
			t.Fatalf("refusal names no %q: field %q: %s", w, field, msg)
		}
	}
}

// VTT-1082
func TestQAAIAnAbilityNamingAValidItemLoadsWithIt(t *testing.T) {
	rs := qaaiLoad(t, qaaiOne("whiskey", qaaiAbility("whiskey",
		qaaiItem("mike", "zulu"), qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
		qaaiUse("item-contest", nil), qaaiUse("item-soak", nil))))
	got := rs.Compiled["whiskey"].Item
	if got == nil || got.Place != "mike" || got.Form != "zulu" {
		t.Fatalf("Item = %+v, want place mike, form zulu", got)
	}
	if rs.Compiled["fists"].Item != nil {
		t.Fatalf("fists names no item, Item = %+v", rs.Compiled["fists"].Item)
	}
}

// VTT-1082
func TestQAAIAnItemsPlaceOrFormThatDoesNotFitIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		item  qaaiDoc
		field string
	}{
		{"place absent", qaaiDoc{"form": "zulu"}, "item.place"},
		{"place empty", qaaiItem("", "zulu"), "item.place"},
		{"place undeclared", qaaiItem("oscar", "zulu"), "item.place"},
		{"place holds abilities", qaaiItem("november", "zulu"), "item.place"},
		{"form absent", qaaiDoc{"place": "mike"}, "item.form"},
		{"form empty", qaaiItem("mike", ""), "item.form"},
		{"form the place does not hold", qaaiItem("kilo", "zulu"), "item.form"},
		{"form undeclared", qaaiItem("mike", "papa"), "item.form"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			field, _ := qaaiRefused(t, qaaiOne("whiskey", qaaiAbility("whiskey",
				c.item, qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
				qaaiUse("towel-off", nil))), qaaiAbilityFile("whiskey"))
			if field != c.field {
				t.Fatalf("field = %q, want %q", field, c.field)
			}
		})
	}
}

// VTT-1082
func TestQAAIAnItemsPlaceIsReadBeforeItsFormAndBeforeAnyBinding(t *testing.T) {
	field, _ := qaaiRefused(t, qaaiOne("whiskey", qaaiAbility("whiskey",
		qaaiItem("oscar", ""), qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
		qaaiUse("item-contest", qaaiDoc{"extra": 1}))), qaaiAbilityFile("whiskey"))
	if field != "item.place" {
		t.Fatalf("field = %q, want item.place", field)
	}
	field, _ = qaaiRefused(t, qaaiOne("whiskey", qaaiAbility("whiskey",
		qaaiItem("mike", "papa"), qaaiUse("brawl-reach", qaaiDoc{"reach": -1}),
		qaaiUse("item-contest", nil))), qaaiAbilityFile("whiskey"))
	if field != "item.form" {
		t.Fatalf("field = %q, want item.form", field)
	}
}

var qaaiPlainRoll = qaaiResolution("zz-roll", "1d20", "@target.footing")

// VTT-1083
func TestQAAIAnItemReadInAnAbilityNamingNoItemIsRefused(t *testing.T) {
	cases := []struct {
		name, field string
		files       map[string]any
		compose     []qaaiDoc
	}{
		{"roll", "roll", map[string]any{"atoms/zz-roll.json": qaaiResolution(
			"zz-roll", "1d20 + @item.quebec", "@target.footing")},
			[]qaaiDoc{qaaiUse("zz-roll", nil)}},
		{"vs", "vs", map[string]any{"atoms/zz-roll.json": qaaiResolution(
			"zz-roll", "1d20", "@item.quebec")}, []qaaiDoc{qaaiUse("zz-roll", nil)}},
		{"delta_expr", "delta_expr", map[string]any{
			"atoms/zz-roll.json": qaaiPlainRoll,
			"atoms/zz-hit.json":  qaaiOnHit("zz-hit", "@item.quebec")},
			[]qaaiDoc{qaaiUse("zz-roll", nil), qaaiUse("zz-hit", nil)}},
		{"spliced binding", "delta_expr", nil, []qaaiDoc{
			qaaiUse("footing-contest", qaaiDoc{"attack_stat": "brawn"}),
			qaaiUse("drink-soak", qaaiDoc{"amount": "@item.quebec"})}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			compose := append([]qaaiDoc{qaaiUse("brawl-reach",
				qaaiDoc{"reach": 1})}, c.compose...)
			s := qaaiSpec{files: map[string]any{
				qaaiAbilityFile("whiskey"): qaaiAbility("whiskey", nil, compose...)}}
			for k, v := range c.files {
				s.files[k] = v
			}
			field, _ := qaaiRefused(t, s, qaaiAbilityFile("whiskey"))
			qaaiFieldEnds(t, field, c.field)
			s.files[qaaiAbilityFile("whiskey")] = qaaiAbility("whiskey",
				qaaiItem("mike", "zulu"), compose...)
			qaaiLoad(t, s)
		})
	}
}

// VTT-1083
func TestQAAIAResourceReadOfTheItemIsRefused(t *testing.T) {
	for _, expr := range []string{"#item.quebec", "#item.drink"} {
		for _, item := range []qaaiDoc{qaaiItem("mike", "zulu"), nil} {
			field, _ := qaaiRefused(t, qaaiSpec{files: map[string]any{
				"atoms/zz-roll.json": qaaiPlainRoll,
				"atoms/zz-hit.json":  qaaiOnHit("zz-hit", expr),
				qaaiAbilityFile("whiskey"): qaaiAbility("whiskey", item,
					qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
					qaaiUse("zz-roll", nil), qaaiUse("zz-hit", nil))}},
				qaaiAbilityFile("whiskey"))
			qaaiFieldEnds(t, field, "delta_expr")
		}
	}
	field, _ := qaaiRefused(t, qaaiOne("tango", qaaiAbility("tango",
		qaaiItem("mike", "zulu"), qaaiUse("brawl-reach", qaaiDoc{"reach": "#item.romeo"}),
		qaaiUse("towel-off", nil))), qaaiAbilityFile("tango"))
	if !strings.Contains(field, "bind") || !strings.Contains(field, "reach") {
		t.Fatalf("field = %q, want the binding of reach", field)
	}
}

// VTT-1084
func TestQAAIAKeyTheItemsFormDoesNotListIsRefused(t *testing.T) {
	reader := func(form, key string) qaaiSpec {
		return qaaiSpec{files: map[string]any{
			"atoms/zz-roll.json": qaaiResolution("zz-roll",
				"1d20 + @item."+key, "@target.footing"),
			qaaiAbilityFile("whiskey"): qaaiAbility("whiskey",
				qaaiItem("mike", form), qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
				qaaiUse("zz-roll", nil))}}
	}
	cases := []struct{ name, form, key string }{
		{"listed by the other form", "yankee", "romeo"},
		{"listed by no form", "zulu", "sierra"},
		{"a resource", "zulu", "drink"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			field, msg := qaaiRefused(t, reader(c.form, c.key), qaaiAbilityFile("whiskey"))
			qaaiFieldEnds(t, field, "roll")
			qaaiNames(t, field, msg, c.key)
		})
	}
	qaaiLoad(t, reader("yankee", "quebec"))
}

func qaaiExtraProp(key string) func(m qaaiDoc) {
	return func(m qaaiDoc) {
		m["properties"] = append(m["properties"].([]any), qaaiProp(key, "number"))
	}
}

// VTT-1085
func TestQAAIAPropertyKeyThatIsAScopeWordOrNoIdentIsRefused(t *testing.T) {
	for _, key := range []string{"item", "caster", "target", "9lives", "a-b", "a.b"} {
		t.Run(key, func(t *testing.T) {
			field, msg := qaaiRefused(t, qaaiSpec{manifest: qaaiExtraProp(key)},
				"ruleset.json")
			qaaiFieldEnds(t, field, "key")
			qaaiNames(t, "", msg, key)
		})
	}
	qaaiLoad(t, qaaiSpec{manifest: qaaiExtraProp("_item9")})
	qaaiLoad(t, qaaiSpec{manifest: qaaiExtraProp("items")})
}

// VTT-1086
func TestQAAIAConditionWhoseIdIsAScopeWordIsRefused(t *testing.T) {
	papa := func(id string) qaaiSpec {
		return qaaiSpec{files: map[string]any{"conditions/papa.json": qaaiDoc{
			"id": id, "name": "Papa", "description": "The fixture's papa."}}}
	}
	for _, id := range []string{"item", "caster", "target"} {
		t.Run(id, func(t *testing.T) {
			field, msg := qaaiRefused(t, papa(id), "conditions/papa.json")
			if field != "id" {
				t.Fatalf("field = %q, want id", field)
			}
			qaaiNames(t, "", msg, id)
		})
	}
	qaaiLoad(t, papa("items"))
}

// VTT-1087
func TestQAAIAnItemFormNoEntryHasIsRefused(t *testing.T) {
	ability := qaaiAbility("xray", qaaiItem("kilo", "yankee"),
		qaaiUse("brawl-reach", qaaiDoc{"reach": 1}), qaaiUse("towel-off", nil))
	s := qaaiSpec{files: map[string]any{qaaiAbilityFile("xray"): ability},
		drop: []string{"catalogue/delta.json"}}
	field, _ := qaaiRefused(t, s, qaaiAbilityFile("xray"))
	if field != "item.form" {
		t.Fatalf("field = %q, want item.form", field)
	}
	s.drop = []string{"catalogue/delta.json", "catalogue/echo.json",
		"catalogue/foxtrot.json"}
	field, _ = qaaiRefused(t, s, qaaiAbilityFile("xray"))
	if field != "item.form" {
		t.Fatalf("with no catalogue: field = %q, want item.form", field)
	}
	qaaiLoad(t, qaaiSpec{files: map[string]any{qaaiAbilityFile("xray"): ability}})
}

func qaaiReader(roll, vs, delta string) map[string]any {
	return map[string]any{
		"atoms/zz-roll.json": qaaiResolution("zz-roll", roll, vs),
		"atoms/zz-hit.json":  qaaiOnHit("zz-hit", delta),
		qaaiAbilityFile("whiskey"): qaaiAbility("whiskey", qaaiItem("mike", "zulu"),
			qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
			qaaiUse("zz-roll", nil), qaaiUse("zz-hit", nil)),
	}
}

func qaaiSpliced(amount string) map[string]any {
	return map[string]any{
		qaaiAbilityFile("whiskey"): qaaiAbility("whiskey", qaaiItem("mike", "zulu"),
			qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
			qaaiUse("footing-contest", qaaiDoc{"attack_stat": "brawn"}),
			qaaiUse("drink-soak", qaaiDoc{"amount": amount})),
	}
}

// VTT-1088
func TestQAAIAnEntryHoldingNoValueForAKeyTheAbilityReadsIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]any
	}{
		{"roll", qaaiReader("1d20 + @item.romeo", "@target.footing", "1")},
		{"vs", qaaiReader("1d20", "@item.romeo", "1")},
		{"delta_expr", qaaiReader("1d20", "@target.footing", "@item.romeo")},
		{"dice sides", qaaiReader("1d(@item.romeo)", "@target.footing", "1")},
		{"spliced binding", qaaiSpliced("@item.romeo")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := qaaiSpec{files: c.files}
			qaaiLoad(t, s)
			s.files["catalogue/golf.json"] = qaaiEntry("golf", "zulu",
				qaaiDoc{"quebec": 1}, "")
			field, msg := qaaiRefused(t, s, qaaiAbilityFile("whiskey"))
			qaaiNames(t, field, msg, "romeo", "golf")
		})
	}
}

// VTT-1088
func TestQAAIAnEntryIsReadAfterWhatItExtends(t *testing.T) {
	files := qaaiReader("1d20 + @item.romeo + @item.quebec", "@target.footing", "1")
	files["catalogue/golf.json"] = qaaiEntry("golf", "zulu", qaaiDoc{}, "echo")
	files["catalogue/hotel.json"] = qaaiEntry("hotel", "zulu",
		qaaiDoc{"quebec": 2}, "golf")
	qaaiLoad(t, qaaiSpec{files: files})
}

// VTT-1088
func TestQAAIAKeyTheAbilityDoesNotReadMayBeAbsentFromAnEntry(t *testing.T) {
	files := qaaiReader("1d20 + @item.quebec", "@target.footing", "1")
	files["catalogue/golf.json"] = qaaiEntry("golf", "zulu", qaaiDoc{"quebec": 1}, "")
	qaaiLoad(t, qaaiSpec{files: files})
}

// VTT-630
func TestQAAIAnItemReadInASingleActorPositionIsRefused(t *testing.T) {
	withDrink := func(edit func(p qaaiDoc)) func(m qaaiDoc) {
		return func(m qaaiDoc) {
			for _, p := range m["properties"].([]any) {
				if p.(qaaiDoc)["key"] == "drink" {
					edit(p.(qaaiDoc))
				}
			}
		}
	}
	field, _ := qaaiRefused(t, qaaiSpec{manifest: withDrink(func(p qaaiDoc) {
		p["default_max_expr"] = "3 + @item.quebec"
	})}, "ruleset.json")
	qaaiFieldEnds(t, field, "default_max_expr")
	field, _ = qaaiRefused(t, qaaiSpec{manifest: withDrink(func(p qaaiDoc) {
		p["thresholds"].([]any)[0].(qaaiDoc)["when"] = "@item.quebec"
	})}, "ruleset.json")
	qaaiFieldEnds(t, field, "when")
}

func qaaiRanged(id string, item qaaiDoc, atom string, bind qaaiDoc) map[string]any {
	compose := []qaaiDoc{qaaiUse(atom, bind)}
	if atom != "reach-echo" {
		compose = append(compose, qaaiUse("towel-off", nil))
	}
	return map[string]any{qaaiAbilityFile(id): qaaiAbility(id, item, compose...)}
}

// VTT-1093
func TestQAAIAReachBoundToTheItemLoadsAsTheItemsKey(t *testing.T) {
	rs := qaaiLoad(t, qaaiSpec{files: qaaiRanged("tango", qaaiItem("mike", "zulu"),
		"brawl-reach", qaaiDoc{"reach": "@item.romeo"})})
	tg := rs.Compiled["tango"].Targeting
	if tg.RangeFrom != "romeo" || tg.Range != 0 || tg.MaxTargets != 1 {
		t.Fatalf("Targeting = %+v, want RangeFrom romeo, Range 0, MaxTargets 1", tg)
	}
	rs = qaaiLoad(t, qaaiSpec{files: qaaiRanged("tango", qaaiItem("mike", "zulu"),
		"volley-reach", qaaiDoc{"reach": "@item.quebec", "count": 2})})
	tg = rs.Compiled["tango"].Targeting
	if tg.RangeFrom != "quebec" || tg.Range != 0 || tg.MaxTargets != 2 {
		t.Fatalf("Targeting = %+v, want RangeFrom quebec, Range 0, MaxTargets 2", tg)
	}
	if rs.Compiled["fists"].Targeting.RangeFrom != "" {
		t.Fatalf("fists binds a number: %+v", rs.Compiled["fists"].Targeting)
	}
}

func qaaiAmount(amount any) map[string]any {
	return map[string]any{
		"atoms/zz-amount.json": qaaiDoc{"id": "zz-amount",
			"params":   []any{qaaiDoc{"name": "amount", "kind": "int"}},
			"provides": []any{}, "consumes": []any{},
			"contributes": []any{qaaiDoc{"kind": "outcome", "key": nil,
				"branch": "always", "effects": []any{qaaiDoc{"resource_change": qaaiDoc{
					"resource": "drink", "delta_expr": "{amount}"}}}}}},
		qaaiAbilityFile("tango"): qaaiAbility("tango", qaaiItem("mike", "zulu"),
			qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
			qaaiUse("zz-amount", qaaiDoc{"amount": amount})),
	}
}

// VTT-1093
func TestQAAIAReachBoundToTheItemThatDoesNotFitIsRefused(t *testing.T) {
	zulu := qaaiItem("mike", "zulu")
	cases := []struct {
		name, param    string
		files, control map[string]any
	}{
		{"ability naming no item", "reach",
			qaaiRanged("tango", nil, "brawl-reach", qaaiDoc{"reach": "@item.romeo"}),
			qaaiRanged("tango", zulu, "brawl-reach", qaaiDoc{"reach": "@item.romeo"})},
		{"key the form does not list", "reach",
			qaaiRanged("tango", qaaiItem("mike", "yankee"), "brawl-reach",
				qaaiDoc{"reach": "@item.romeo"}),
			qaaiRanged("tango", qaaiItem("mike", "yankee"), "brawl-reach",
				qaaiDoc{"reach": "@item.quebec"})},
		{"key listed by no form", "reach",
			qaaiRanged("tango", zulu, "brawl-reach", qaaiDoc{"reach": "@item.sierra"}),
			qaaiRanged("tango", zulu, "brawl-reach", qaaiDoc{"reach": "@item.quebec"})},
		{"param the range does not name", "count",
			qaaiRanged("tango", zulu, "volley-reach",
				qaaiDoc{"reach": 1, "count": "@item.quebec"}),
			qaaiRanged("tango", zulu, "volley-reach",
				qaaiDoc{"reach": "@item.quebec", "count": 1})},
		{"param no targeting reads", "amount",
			qaaiAmount("@item.romeo"), qaaiAmount(2)},
		{"param another field reads", "reach",
			qaaiRanged("tango", zulu, "reach-echo", qaaiDoc{"reach": "@item.romeo"}),
			qaaiRanged("tango", zulu, "reach-echo", qaaiDoc{"reach": 2})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qaaiLoad(t, qaaiSpec{files: c.control})
			field, _ := qaaiRefused(t, qaaiSpec{files: c.files}, qaaiAbilityFile("tango"))
			if !strings.Contains(field, "bind") || !strings.Contains(field, c.param) {
				t.Fatalf("field = %q, want the binding of %q", field, c.param)
			}
		})
	}
}

// VTT-1094
func TestQAAIAnEntryWhoseReachIsAbsentOrNegativeIsRefused(t *testing.T) {
	cases := []struct {
		name, entry string
		extra       qaaiDoc
	}{
		{"absent", "golf", qaaiEntry("golf", "zulu", qaaiDoc{"quebec": 1}, "")},
		{"negative", "golf", qaaiEntry("golf", "zulu",
			qaaiDoc{"quebec": 1, "romeo": -1}, "")},
		{"negative over what it extends", "hotel", qaaiEntry("hotel", "zulu",
			qaaiDoc{"romeo": -2}, "echo")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := qaaiRanged("tango", qaaiItem("mike", "zulu"), "brawl-reach",
				qaaiDoc{"reach": "@item.romeo"})
			files["catalogue/"+c.entry+".json"] = c.extra
			field, msg := qaaiRefused(t, qaaiSpec{files: files}, qaaiAbilityFile("tango"))
			qaaiNames(t, field, msg, c.entry)
		})
	}
}

// VTT-1094
func TestQAAIAReachOfZeroOrInheritedLoads(t *testing.T) {
	files := qaaiRanged("tango", qaaiItem("mike", "zulu"), "brawl-reach",
		qaaiDoc{"reach": "@item.romeo"})
	files["catalogue/golf.json"] = qaaiEntry("golf", "zulu", qaaiDoc{"romeo": 0}, "")
	files["catalogue/hotel.json"] = qaaiEntry("hotel", "zulu", qaaiDoc{"quebec": 9}, "echo")
	qaaiLoad(t, qaaiSpec{files: files})
}

// VTT-1094
func TestQAAIANegativeValueTheReachDoesNotReadLoads(t *testing.T) {
	golf := qaaiEntry("golf", "zulu", qaaiDoc{"quebec": -4, "romeo": 1}, "")
	files := qaaiReader("1d20 + @item.quebec", "@target.footing", "1")
	files["catalogue/golf.json"] = golf
	qaaiLoad(t, qaaiSpec{files: files})
	files = qaaiRanged("tango", qaaiItem("mike", "zulu"), "brawl-reach",
		qaaiDoc{"reach": "@item.romeo"})
	files["catalogue/golf.json"] = golf
	qaaiLoad(t, qaaiSpec{files: files})
}

type qaaiRoller struct{ asked [][2]int }

func (r *qaaiRoller) Roll(n, sides int) ([]int, int) {
	r.asked = append(r.asked, [2]int{n, sides})
	out := make([]int, n)
	for i := range out {
		out[i] = sides
	}
	return out, n * sides
}

func qaaiPlay(t *testing.T) *rules.Ruleset {
	t.Helper()
	files := map[string]any{
		qaaiAbilityFile("whiskey"): qaaiAbility("whiskey", qaaiItem("mike", "zulu"),
			qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
			qaaiUse("item-contest", nil), qaaiUse("item-soak", nil)),
		qaaiAbilityFile("xray"): qaaiAbility("xray", qaaiItem("kilo", "yankee"),
			qaaiUse("brawl-reach", qaaiDoc{"reach": 1}),
			qaaiUse("footing-contest", qaaiDoc{"attack_stat": "brawn"}),
			qaaiUse("drink-soak", qaaiDoc{"amount": "@item.quebec"})),
		"catalogue/golf.json": qaaiEntry("golf", "zulu",
			qaaiDoc{"quebec": 4, "romeo": 3}, ""),
	}
	for _, m := range []map[string]any{
		qaaiRanged("tango", qaaiItem("mike", "zulu"), "brawl-reach",
			qaaiDoc{"reach": "@item.romeo"}),
		qaaiRanged("victor", qaaiItem("mike", "zulu"), "brawl-reach",
			qaaiDoc{"reach": "@item.quebec"}),
	} {
		for k, v := range m {
			files[k] = v
		}
	}
	return qaaiLoad(t, qaaiSpec{files: files})
}

func qaaiWorld(x, y int32) *engine.State {
	st := engine.NewState()
	st.Scenes["s1"] = engine.Scene{ID: "s1", Name: "S", GridWidth: 30,
		GridHeight: 30, OpenDoors: map[string]bool{}}
	st.Actors["alfa"] = &vttv1.Actor{ActorId: "alfa", Name: "Alfa",
		Attributes: map[string]int32{"brawn": 0},
		AbilityIds: []string{"fists", "whiskey", "xray", "tango", "victor"},
		References: map[string]*vttv1.Reference{
			"r1": {EntryId: "echo", Place: "mike"},
			"r2": {EntryId: "foxtrot", Place: "mike"},
			"r3": {EntryId: "delta", Place: "mike"},
			"r4": {EntryId: "delta", Place: "kilo", State: "lima"},
			"r6": {EntryId: "golf", Place: "mike"},
			"r7": {EntryId: "whiskey", Place: "november"},
		}}
	st.Actors["bravo"] = &vttv1.Actor{ActorId: "bravo", Name: "Bravo",
		Attributes: map[string]int32{"footing": 1},
		Resources:  map[string]*vttv1.Resource{"drink": {Current: 0, Max: 20}},
		References: map[string]*vttv1.Reference{"r5": {EntryId: "echo", Place: "mike"}}}
	st.Tokens["t-alfa"] = engine.Token{ID: "t-alfa", SceneID: "s1", ActorID: "alfa"}
	st.Tokens["t-bravo"] = engine.Token{ID: "t-bravo", SceneID: "s1",
		ActorID: "bravo", X: x, Y: y}
	return st
}

func qaaiCmd(ability, ref string) *vttv1.UseAbility {
	return &vttv1.UseAbility{ActorId: "alfa", AbilityId: ability,
		TargetIds: []string{"bravo"}, ReferenceId: ref}
}

func qaaiDelta(evs []*vttv1.Envelope) (int32, bool) {
	for _, e := range evs {
		if rc := e.GetResourceChanged(); rc != nil && rc.GetActorId() == "bravo" {
			return rc.GetDelta(), true
		}
	}
	return 0, false
}

// VTT-1089
func TestQAAIAUseRollsWithItsReferencesEntry(t *testing.T) {
	rs := qaaiPlay(t)
	cases := []struct {
		ref          string
		count, sides int
		total        int32
		summary      string
	}{
		{"r1", 3, 5, 15, "(15 vs 6)"},
		{"r2", 3, 2, 6, "(6 vs 3)"},
		{"r6", 4, 3, 12, "(12 vs 4)"},
	}
	for _, c := range cases {
		t.Run(c.ref, func(t *testing.T) {
			roller := &qaaiRoller{}
			evs, err := rules.Resolve(rs, qaaiWorld(1, 0), qaaiCmd("whiskey", c.ref), roller)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if len(roller.asked) != 1 || roller.asked[0] != [2]int{c.count, c.sides} {
				t.Fatalf("roller asked %v, want [[%d %d]]", roller.asked, c.count, c.sides)
			}
			used := evs[0].GetAbilityUsed()
			if used == nil || len(used.GetRolls()) != 1 ||
				used.GetRolls()[0].GetTotal() != c.total {
				t.Fatalf("AbilityUsed = %v, want one roll totalling %d", used, c.total)
			}
			if !strings.Contains(used.GetOutcomeSummary(), c.summary) {
				t.Fatalf("summary %q lacks %q", used.GetOutcomeSummary(), c.summary)
			}
			if d, ok := qaaiDelta(evs); !ok || d != int32(c.sides) {
				t.Fatalf("delta = %d (%v), want %d", d, ok, c.sides)
			}
		})
	}
}

// VTT-1089
func TestQAAIASplicedItemReadTakesTheEntrysValue(t *testing.T) {
	evs, err := rules.Resolve(qaaiPlay(t), qaaiWorld(1, 0), qaaiCmd("xray", "r4"),
		&qaaiRoller{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if d, ok := qaaiDelta(evs); !ok || d != 7 {
		t.Fatalf("delta = %d (%v), want delta's 7", d, ok)
	}
}

// VTT-1089
func TestQAAIEvalScopedReadsTheItemsValues(t *testing.T) {
	e, err := rules.Parse("@item.quebec * 10 + @caster.quebec")
	if err != nil {
		t.Fatal(err)
	}
	caster := rules.EvalContext{Attrs: map[string]int{"quebec": 1}}
	got, err := rules.EvalScoped(e, caster, rules.EvalContext{},
		map[string]int{"quebec": 4}, &qaaiRoller{})
	if err != nil || got != 41 {
		t.Fatalf("EvalScoped = %d, %v, want 41", got, err)
	}
	if _, err := rules.EvalScoped(e, caster, rules.EvalContext{}, nil,
		&qaaiRoller{}); err == nil {
		t.Fatal("EvalScoped read an item with none given")
	}
}

// VTT-1090
func TestQAAIAUseWhoseReferenceDoesNotFitIsRefused(t *testing.T) {
	rs := qaaiPlay(t)
	alfa := qaaiWorld(1, 0).Actors["alfa"]
	cases := []struct{ name, ability, ref string }{
		{"no reference", "whiskey", ""},
		{"a reference no sheet holds", "whiskey", "r9"},
		{"a reference another sheet holds", "whiskey", "r5"},
		{"an entry of another form", "whiskey", "r3"},
		{"a reference in another place", "xray", "r3"},
		{"a reference in a place holding abilities", "whiskey", "r7"},
		{"no item, a held reference", "fists", "r1"},
		{"no item, an unheld reference", "fists", "r9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			evs, err := rules.Resolve(rs, qaaiWorld(1, 0), qaaiCmd(c.ability, c.ref),
				&qaaiRoller{})
			if err == nil || len(evs) != 0 {
				t.Fatalf("Resolve = %d events, %v; want a refusal and none", len(evs), err)
			}
			qaaiNames(t, "", err.Error(), "alfa", c.ability)
			if rs.ItemFault(alfa, qaaiCmd(c.ability, c.ref)) == nil {
				t.Fatalf("ItemFault answers nil")
			}
		})
	}
	for _, ok := range []struct{ ability, ref string }{
		{"whiskey", "r1"}, {"whiskey", "r2"}, {"xray", "r4"}, {"fists", ""},
	} {
		evs, err := rules.Resolve(rs, qaaiWorld(1, 0), qaaiCmd(ok.ability, ok.ref),
			&qaaiRoller{})
		if err != nil || len(evs) == 0 {
			t.Fatalf("%s through %q: %d events, %v", ok.ability, ok.ref, len(evs), err)
		}
		if f := rs.ItemFault(alfa, qaaiCmd(ok.ability, ok.ref)); f != nil {
			t.Fatalf("ItemFault(%s, %q) = %v", ok.ability, ok.ref, f)
		}
	}
	if f := rs.ItemFault(alfa, qaaiCmd("nope", "r1")); f != nil {
		t.Fatalf("ItemFault of an ability rs does not hold = %v", f)
	}
}

// VTT-1090
func TestQAAIAReferenceInAnotherPlaceIsAnsweredBeforeItsForm(t *testing.T) {
	rs := qaaiPlay(t)
	placeOnly := qaaiWorld(1, 0).Actors["alfa"]
	both := qaaiWorld(1, 0).Actors["alfa"]
	both.References["r3"] = &vttv1.Reference{EntryId: "echo", Place: "mike"}
	want := rs.ItemFault(placeOnly, qaaiCmd("xray", "r3"))
	got := rs.ItemFault(both, qaaiCmd("xray", "r3"))
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("ItemFault = %v, want the place's refusal %v", got, want)
	}
}

// VTT-1090
func TestQAAIAnItemFaultComesBeforeTargetsAndRange(t *testing.T) {
	rs := qaaiPlay(t)
	for _, ability := range []string{"tango", "whiskey"} {
		_, want := rules.Resolve(rs, qaaiWorld(1, 0), qaaiCmd(ability, ""), &qaaiRoller{})
		if want == nil {
			t.Fatalf("%s naming no reference resolved", ability)
		}
		noTarget := qaaiCmd(ability, "")
		noTarget.TargetIds = nil
		unknown := qaaiCmd(ability, "")
		unknown.TargetIds = []string{"zz"}
		for name, run := range map[string]func() error{
			"no target": func() error {
				_, err := rules.Resolve(rs, qaaiWorld(1, 0), noTarget, &qaaiRoller{})
				return err
			},
			"unknown target": func() error {
				_, err := rules.Resolve(rs, qaaiWorld(1, 0), unknown, &qaaiRoller{})
				return err
			},
			"out of range": func() error {
				_, err := rules.Resolve(rs, qaaiWorld(29, 29), qaaiCmd(ability, ""),
					&qaaiRoller{})
				return err
			},
		} {
			if err := run(); err == nil || err.Error() != want.Error() {
				t.Fatalf("%s, %s: %v, want the item's refusal %v", ability, name, err, want)
			}
		}
	}
}

// VTT-1095
func TestQAAIAReachTakenFromTheItemBoundsTheTargets(t *testing.T) {
	rs := qaaiPlay(t)
	cases := []struct {
		ability, ref string
		x, y         int32
		within       bool
	}{
		{"tango", "r1", 3, 0, true},
		{"tango", "r1", 5, 5, true},
		{"tango", "r1", 6, 0, false},
		{"tango", "r1", 2, 6, false},
		{"tango", "r2", 3, 0, false},
		{"tango", "r2", 2, 2, true},
		{"tango", "r2", 0, 3, false},
		{"victor", "r2", 3, 1, true},
		{"victor", "r2", 4, 0, false},
	}
	for _, c := range cases {
		evs, err := rules.Resolve(rs, qaaiWorld(c.x, c.y), qaaiCmd(c.ability, c.ref),
			&qaaiRoller{})
		if c.within && (err != nil || len(evs) == 0) {
			t.Fatalf("%s via %s at (%d,%d): %v, want it resolved", c.ability, c.ref,
				c.x, c.y, err)
		}
		if !c.within && (err == nil || len(evs) != 0) {
			t.Fatalf("%s via %s at (%d,%d): %d events, want a refusal", c.ability,
				c.ref, c.x, c.y, len(evs))
		}
	}
}

func qaaiCommand(ref string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{RequestId: "q1",
		Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
			ActorId: "alfa", AbilityId: "whiskey", TargetIds: []string{"bravo"},
			ReferenceId: ref}}}
}

// VTT-1091
func TestQAAIAUseAbilitysReferenceIdSurvivesTheJSONRoundTrip(t *testing.T) {
	for _, ref := range []string{"r1", ""} {
		b, err := protojson.Marshal(qaaiCommand(ref))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(b), `"referenceId":"r1"`); got != (ref != "") {
			t.Fatalf("JSON %s: referenceId written = %v, want %v", b, got, ref != "")
		}
		var back vttv1.ClientCommand
		if err := protojson.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(&back, qaaiCommand(ref)) ||
			back.GetUseAbility().GetReferenceId() != ref {
			t.Fatalf("round trip of %q gave %v", ref, &back)
		}
	}
}

// VTT-1091
func TestQAAIAUseAbilitysReferenceIdSurvivesTheBinaryRoundTrip(t *testing.T) {
	b, err := proto.Marshal(qaaiCommand("r1"))
	if err != nil {
		t.Fatal(err)
	}
	var back vttv1.ClientCommand
	if err := proto.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.GetUseAbility().GetReferenceId() != "r1" || !proto.Equal(&back, qaaiCommand("r1")) {
		t.Fatalf("binary round trip gave %v", &back)
	}
}

// VTT-1091
func TestQAAIASnakeCaseReferenceIdIsRead(t *testing.T) {
	var back vttv1.ClientCommand
	in := `{"requestId":"q1","useAbility":{"actorId":"alfa","abilityId":"whiskey",` +
		`"targetIds":["bravo"],"reference_id":"r1"}}`
	if err := protojson.Unmarshal([]byte(in), &back); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&back, qaaiCommand("r1")) {
		t.Fatalf("decoded %v", &back)
	}
}

// VTT-1091
func TestQAAIReferenceIdIsFieldFourBesideTheOldThree(t *testing.T) {
	fields := (&vttv1.UseAbility{}).ProtoReflect().Descriptor().Fields()
	want := map[string]int32{"actor_id": 1, "ability_id": 2, "target_ids": 3,
		"reference_id": 4}
	for name, num := range want {
		f := fields.ByName(protoreflect.Name(name))
		if f == nil || int32(f.Number()) != num {
			t.Fatalf("field %s = %v, want number %d", name, f, num)
		}
	}
	f := fields.ByName("reference_id")
	if f.IsList() || f.Kind() != protoreflect.StringKind {
		t.Fatalf("reference_id is %v, want a plain string", f)
	}
}
