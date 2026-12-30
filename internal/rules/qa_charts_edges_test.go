package rules_test

import (
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1410
func TestQACHAUseReadingAWordTheSheetHoldsNoNumberForIsRefused(t *testing.T) {
	change := func(by string) string {
		return qachAbility("m", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" },
      { "effect": "resource_change", "resource": "kilo", "by": "`+by+`", "on": "target" } ] }`)
	}
	short := func(id string, held string) *vttv1.Actor {
		a := qachNamed(id, "Bee", map[string]string{"quebec": held})
		a.PerValue = map[string]*vttv1.PerValue{"sierra": {Numbers: map[string]int32{"zulu": 9}}}
		return a
	}
	cases := map[string]struct {
		ability string
		target  *vttv1.Actor
	}{
		"a word written":            {change("@target.sierra[mike]"), short("b", "zulu")},
		"a word the caster holds":   {change("@target.sierra[~caster.quebec]"), short("b", "zulu")},
		"a word that is no value":   {change("@target.sierra[~target.quebec]"), short("b", "bogus")},
		"a lookup by no value":      {qachAbility("m", qachLookTwo), short("b", "bogus")},
		"a lookup in an expression": {change("lookup(two, x, n: 1, q: ~target.quebec)"), short("b", "bogus")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", c.ability))
			st := qachState(t, qachActor("a", map[string]string{"quebec": "alpha"}), c.target)
			batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{4}})
			if err == nil {
				t.Fatalf("the use went through: %v", batch)
			}
			if len(batch) != 0 {
				t.Errorf("a refused use answered %d events", len(batch))
			}
		})
	}
	t.Run("the word the sheet does hold a number for", func(t *testing.T) {
		rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", change("@target.sierra[zulu]")))
		st := qachState(t, qachActor("a", nil), short("b", "zulu"))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := qachDelta(batch, "b"); got != 10 {
			t.Errorf("kilo changed by %d, want 10", got)
		}
	})
}

// VTT-1417
func TestQACHADerivedValueIsAbsentWhenTheSheetLacksTheWordsNumber(t *testing.T) {
	rs := qachLoad(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+`,
    { "key": "papa", "type": "derived", "name": "Papa", "description": "d", "parts": [
      { "name": "Per", "expression": "@sierra[~quebec]" } ] }`)))
	short := qachActor("s", map[string]string{"quebec": "mike"})
	short.PerValue = map[string]*vttv1.PerValue{"sierra": {Numbers: map[string]int32{"zulu": 9}}}
	held := qachActor("h", map[string]string{"quebec": "zulu"})
	held.PerValue = short.PerValue
	st := qachState(t, short, held)
	if v := rs.Derived(st, "h"); len(v) != 1 || v[0].Absent() || v[0].Total != 9 {
		t.Errorf("Derived(h) = %+v, want papa 9", v)
	}
	v := rs.Derived(st, "s")
	if len(v) != 1 || !v[0].Absent() {
		t.Fatalf("Derived(s) = %+v, want papa absent", v)
	}
	if v[0].Missing != "sierra" || v[0].Why() == "" {
		t.Errorf("papa is absent for %q, %q; want for sierra, with its reason", v[0].Missing, v[0].Why())
	}
}

// VTT-1416, VTT-1419
func TestQACHASharedProcedureLooksAChartUp(t *testing.T) {
	files := qachWith(qachCharts(),
		"procedures/looked.json", `{ "id": "looked", "params": { "stat": "number", "thrown": "roll" },
  "steps": [
    { "lookup": "two", "keys": { "n": "@caster.{stat} + $thrown", "q": "~target.quebec" },
      "word": "w", "numbers": { "x": "v" } },
    { "effect": "resource_change", "resource": "kilo", "by": "$v", "on": "target" } ],
  "result": "w" }`,
		"abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" },
      { "call": "looked", "with": { "stat": "golf", "thrown": "r" }, "as": "res" },
      { "outcome": "res", "from": "r" },
      { "branch": "res", "arms": { "a0": [], "z0": [], "m0": [], "a1": [], "z1": [], "m1": [],
        "all": [ { "effect": "resource_change", "resource": "kilo", "by": "1000", "on": "target" } ] } } ] }`))
	rs := qachLoad(t, files)
	for face, want := range map[int]struct {
		word  string
		delta int32
	}{4: {"m1", 12}, 9: {"all", 1001}} {
		st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": "mike"}))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{face}})
		if err != nil {
			t.Fatal(err)
		}
		used := qachUsed(t, batch)
		if len(used.GetLookups()) != 1 || used.GetLookups()[0].GetWord() != want.word ||
			used.GetLookups()[0].GetTargetId() != "b" || used.GetOutcomes()[0].GetResult() != want.word {
			t.Errorf("face %d: lookups %v and outcomes %v, want one of %s for b", face, used.GetLookups(), used.GetOutcomes(), want.word)
		}
		if got, _ := qachDelta(batch, "b"); got != want.delta {
			t.Errorf("face %d changed kilo by %d, want %d", face, got, want.delta)
		}
	}
	files["abilities/m.json"] = strings.Replace(files["abilities/m.json"], `"z1": [], `, ``, 1)
	qachRefused(t, files, "m.json", "z1")
}

// VTT-1411
func TestQACHANumberPerValueIsReadNowhereWithoutAWord(t *testing.T) {
	derived := func(e string) string {
		return qachManifest(qachAllProperties() + `,
    { "key": "papa", "type": "derived", "name": "Papa", "description": "d", "parts": [
      { "name": "P", "expression": "` + e + `" } ] }`)
	}
	reach := func(r string) string {
		return strings.Replace(qachItemAbility("m", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" } ] }`),
			`"range": 5`, `"range": "`+r+`"`, 1)
	}
	cases := map[string]map[string]string{
		"a sum of it over a place":        qachWith(qachCharts(), "ruleset.json", derived("sum(held, tango)")),
		"a sum of a category":             qachWith(qachCharts(), "ruleset.json", derived("sum(held, uniform)")),
		"a reach that is it":              qachWith(qachCharts(), "abilities/m.json", reach("@item.tango")),
		"a reach that is a category":      qachWith(qachCharts(), "abilities/m.json", reach("@item.uniform")),
		"a reach that is a category read": qachWith(qachCharts(), "abilities/m.json", reach("~item.uniform")),
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := rules.Load(qachWrite(t, files)); err == nil {
				t.Fatal("the ruleset loads")
			}
		})
	}
	qachLoad(t, qachWith(qachCharts(), "ruleset.json", derived("sum(held, hotel)")))
	qachLoad(t, qachWith(qachCharts(), "abilities/m.json", reach("@item.hotel")))
}

// VTT-1426
func TestQACHASheetSectionListsACategoryAndANumberPerValue(t *testing.T) {
	manifest := strings.Replace(qachManifest(qachAllProperties()), qachPlaces, qachPlaces+`,
  "sheet": [ { "name": "Page", "sections": [
    { "name": "Shape", "values": ["quebec", "golf", "sierra", "romeo", "victor"] },
    { "name": "Things", "places": ["held"] } ] } ]`, 1)
	rs := qachLoad(t, qachWith(qachBase(), "ruleset.json", manifest))
	want := []string{"quebec", "golf", "sierra", "romeo", "victor"}
	if len(rs.Sheet) != 1 || len(rs.Sheet[0].Sections) != 2 || !reflect.DeepEqual(rs.Sheet[0].Sections[0].Values, want) {
		t.Errorf("sheet = %+v, want one section of %v", rs.Sheet, want)
	}
}

// VTT-1402, VTT-1411, VTT-1417
func TestQACHARollRecordsTheWordsItsExpressionRead(t *testing.T) {
	target := vttv1.AbilityUsed_Operand_SCOPE_TARGET
	caster := vttv1.AbilityUsed_Operand_SCOPE_CASTER
	item := vttv1.AbilityUsed_Operand_SCOPE_ITEM
	number := vttv1.AbilityUsed_Operand_KIND_NUMBER
	category := vttv1.AbilityUsed_Operand_KIND_CATEGORY
	cases := map[string]struct {
		roll  string
		total int32
		want  []*vttv1.AbilityUsed_Operand
	}{
		"a number per value by a word": {"1d4 + @target.sierra[mike]", 5003, []*vttv1.AbilityUsed_Operand{
			qachOperand(target, number, "sierra", 5000, "mike")}},
		"a number per value by a read": {"1d4 + @caster.sierra[~target.quebec]", 303, []*vttv1.AbilityUsed_Operand{
			qachReadFor(target, qachOperand(caster, number, "sierra", 300, "alpha")),
			qachOperand(target, category, "quebec", 0, "alpha")}},
		"the item's by the target's": {"1d4 + @item.tango[~target.quebec]", 15, []*vttv1.AbilityUsed_Operand{
			qachReadFor(target, qachOperand(item, number, "tango", 12, "alpha")),
			qachOperand(target, category, "quebec", 0, "alpha")}},
		"a lookup by the target's category": {"1d4 + lookup(two, x, n: 2, q: ~target.quebec)", 9, []*vttv1.AbilityUsed_Operand{
			qachOperand(target, category, "quebec", 0, "alpha")}},
		"a lookup by the caster's number": {"1d4 + lookup(two, x, n: @caster.golf, q: ~caster.quebec)", 5, []*vttv1.AbilityUsed_Operand{
			qachOperand(caster, number, "golf", 2, ""),
			qachOperand(caster, category, "quebec", 0, "zulu")}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachItemAbility("m", `{ "each": "target", "steps": [
      { "roll": "`+c.roll+`", "as": "r" },
      { "effect": "resource_change", "resource": "kilo", "by": "$r", "on": "target" } ] }`)))
			user := qachSheet(qachHolder("a", map[string]string{"quebec": "zulu"}), [3]int32{100, 200, 300}, [2]int32{0, 0})
			aimed := qachSheet(qachActor("b", map[string]string{"quebec": "alpha"}), [3]int32{4000, 5000, 6000}, [2]int32{0, 0})
			aimed.Resources["kilo"].Max = 100000
			batch, err := rules.Resolve(rs, qachState(t, user, aimed), qachItemUse("m", "b"), &qachDice{faces: []int{3}})
			if err != nil {
				t.Fatal(err)
			}
			rolls := qachUsed(t, batch).GetRolls()
			if len(rolls) != 1 || rolls[0].GetTotal() != c.total {
				t.Fatalf("rolls = %v, want one of total %d", rolls, c.total)
			}
			got := rolls[0].GetOperands()
			if len(got) != len(c.want) {
				t.Fatalf("the roll read %v, want %v", got, c.want)
			}
			for i, w := range c.want {
				qachSame(t, "operand", got[i], w)
			}
		})
	}
}

// VTT-1416
func TestQACHANumberALookupBoundIsANumberToLaterSteps(t *testing.T) {
	rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" },
      { "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "x": "v" } },
      { "compare": "v", "is": "more_than", "against": "@target.golf * 5", "then": "big", "else": "small", "as": "size" },
      { "bands": [ { "up_to": 8, "label": "few" }, { "label": "many" } ], "of": "v", "as": "band" },
      { "lookup": "two", "keys": { "n": "$v * 2", "q": "~target.quebec" }, "word": "w2", "numbers": { "x": "v2" } },
      { "branch": "size", "arms": {
        "big": [ { "effect": "resource_change", "resource": "kilo", "by": "1000", "on": "target" } ],
        "small": [] } },
      { "branch": "band", "arms": {
        "few": [ { "effect": "resource_change", "resource": "kilo", "by": "100", "on": "target" } ],
        "many": [] } },
      { "effect": "resource_change", "resource": "kilo", "by": "$v2", "on": "target" } ] }`)))
	for face, want := range map[int]int32{4: 100 + 6, 5: 10, 6: 1000 + 14, 9: 1000 + 26, 18: 100 + 6} {
		st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": "mike"}))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{face}})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := qachDelta(batch, "b"); got != want {
			t.Errorf("face %d changed kilo by %d, want %d", face, got, want)
		}
	}
}
