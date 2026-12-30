package rules_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qachOwn = `
    { "is": "lo", "word": "was_lo", "x": "22" }, { "is": "hi", "word": "was_hi", "x": "11" }`

func qachCharts() map[string]string {
	return qachWith(qachBase(),
		"catalogue/e1.json", qachEntry,
		"charts/two.json", qachChart("two", qachKeyN+","+qachKeyQ, qachWordX, qachTwoWays),
		"charts/own.json", qachChart("own", qachKeyW, qachWordX, qachOwn),
		"charts/ent.json", qachChart("ent", `{ "name": "u", "category": "uniform" }`,
			`{ "word": false, "numbers": ["x", "y"] }`, `
    { "is": "lima", "x": "5", "y": "50" }, { "is": "delta", "x": "6", "y": "60" }`))
}

const qachTwoArms = `"a0": [], "z0": [], "m0": [], "a1": [],
        "z1": [ { "effect": "resource_change", "resource": "kilo", "by": "$v", "on": "target" } ],
        "m1": [ { "effect": "resource_change", "resource": "kilo", "by": "$v + 1000", "on": "target" } ],
        "all": [ { "effect": "resource_change", "resource": "kilo", "by": "$v + 20000", "on": "target" } ]`

const qachLookTwo = `{ "each": "target", "steps": [
      { "roll": "1d20 + @caster.golf", "as": "r" },
      { "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" },
        "word": "w", "numbers": { "x": "v" } },
      { "outcome": "w", "from": "r" },
      { "branch": "w", "arms": { ` + qachTwoArms + ` } } ] }`

func qachOperand(scope vttv1.AbilityUsed_Operand_Scope, kind vttv1.AbilityUsed_Operand_Kind, key string, value int32, word string) *vttv1.AbilityUsed_Operand {
	return &vttv1.AbilityUsed_Operand{Scope: scope, Kind: kind, Key: key, Value: value, Word: word}
}

// qachReadFor is a per-value number's operand whose word a read of from gave.
func qachReadFor(from vttv1.AbilityUsed_Operand_Scope, o *vttv1.AbilityUsed_Operand) *vttv1.AbilityUsed_Operand {
	o.WordScope = from
	return o
}

func qachSame(t *testing.T, what string, got, want proto.Message) {
	t.Helper()
	if !proto.Equal(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", what, got, want)
	}
}

// VTT-1416, VTT-1419
func TestQACHALookupStepBindsTheAnswerAndTheUseRecordsIt(t *testing.T) {
	rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachAbility("m", qachLookTwo)))
	cases := []struct {
		face  int
		held  string
		word  string
		x     int32
		delta int32
	}{
		{5, "mike", "m1", 14, 1014},
		{8, "zulu", "z1", 10, 10},
		{9, "zulu", "all", 1, 20001},
		{20, "alpha", "all", 12, 20012},
		{1, "alpha", "a1", 9, 0},
	}
	for _, c := range cases {
		st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": c.held}))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{c.face}})
		if err != nil {
			t.Fatalf("face %d on %s: %v", c.face, c.held, err)
		}
		if got, _ := qachDelta(batch, "b"); got != c.delta {
			t.Errorf("face %d on %s changed kilo by %d, want %d", c.face, c.held, got, c.delta)
		}
		used := qachUsed(t, batch)
		total := int32(c.face) + 2
		if len(used.GetOutcomes()) != 1 {
			t.Fatalf("outcomes = %v, want one", used.GetOutcomes())
		}
		qachSame(t, "outcome", used.GetOutcomes()[0],
			&vttv1.AbilityUsed_Outcome{TargetId: "b", Result: c.word, Total: total})
		if len(used.GetLookups()) != 1 {
			t.Fatalf("lookups = %v, want one", used.GetLookups())
		}
		got := used.GetLookups()[0]
		if got.GetChart() != "two" || got.GetWord() != c.word || got.GetTargetId() != "b" {
			t.Errorf("lookup = chart %q word %q target %q, want two %q b",
				got.GetChart(), got.GetWord(), got.GetTargetId(), c.word)
		}
		if len(got.GetNumbers()) != 1 {
			t.Fatalf("lookup numbers = %v, want one", got.GetNumbers())
		}
		qachSame(t, "lookup number", got.GetNumbers()[0],
			&vttv1.AbilityUsed_Lookup_Number{Name: "x", Value: c.x})
		if len(got.GetKeys()) != 2 {
			t.Fatalf("lookup keys = %v, want two", got.GetKeys())
		}
		n, q := got.GetKeys()[0], got.GetKeys()[1]
		if n.GetName() != "n" || n.GetNumber() != total || n.GetWord() != "" {
			t.Errorf("first key = %v, want n holding %d", n, total)
		}
		qachSame(t, "second key", q, &vttv1.AbilityUsed_Lookup_Key{
			Name: "q", Word: c.held,
			Operands: []*vttv1.AbilityUsed_Operand{qachOperand(
				vttv1.AbilityUsed_Operand_SCOPE_TARGET, vttv1.AbilityUsed_Operand_KIND_CATEGORY,
				"quebec", 0, c.held)},
		})
	}
}

// VTT-1419
func TestQACHAUseRecordsEachLookupInTheOrderRunWithWhatItsKeysRead(t *testing.T) {
	steps := `
    { "lookup": "ent", "keys": { "u": "~item.uniform" }, "numbers": {} },
    { "each": "target", "steps": [
      { "lookup": "two", "keys": { "q": "~target.quebec", "n": "@caster.golf * 3 + #target.kilo" },
        "word": "w", "numbers": {} },
      { "lookup": "two", "keys": { "n": "0 - @target.sierra[~caster.quebec]", "q": "~caster.quebec" },
        "word": "w2", "numbers": { "x": "v" } },
      { "effect": "resource_change", "resource": "kilo", "by": "$v", "on": "target" } ] }`
	rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachItemAbility("m", steps)))
	caster := qachHolder("a", map[string]string{"quebec": "alpha"})
	b := qachSheet(qachActor("b", map[string]string{"quebec": "zulu"}), [3]int32{1, 2, 3}, [2]int32{0, 0})
	b.Resources["kilo"].Current = 1
	c := qachSheet(qachActor("c", map[string]string{"quebec": "mike"}), [3]int32{1, 2, -30}, [2]int32{0, 0})
	c.Resources["kilo"].Current = 5
	st := qachState(t, caster, b, c)
	batch, err := rules.Resolve(rs, st, qachItemUse("m", "b", "c"), &qachDice{})
	if err != nil {
		t.Fatal(err)
	}
	caster2 := vttv1.AbilityUsed_Operand_SCOPE_CASTER
	target := vttv1.AbilityUsed_Operand_SCOPE_TARGET
	item := vttv1.AbilityUsed_Operand_SCOPE_ITEM
	number := vttv1.AbilityUsed_Operand_KIND_NUMBER
	current := vttv1.AbilityUsed_Operand_KIND_CURRENT
	category := vttv1.AbilityUsed_Operand_KIND_CATEGORY
	ops := func(o ...*vttv1.AbilityUsed_Operand) []*vttv1.AbilityUsed_Operand { return o }
	lap := func(id, held string, kilo, sierra int32, word1 string, x1 int32, word2 string, x2 int32) []*vttv1.AbilityUsed_Lookup {
		return []*vttv1.AbilityUsed_Lookup{
			{Chart: "two", TargetId: id, Word: word1,
				Numbers: []*vttv1.AbilityUsed_Lookup_Number{{Name: "x", Value: x1}},
				Keys: []*vttv1.AbilityUsed_Lookup_Key{
					{Name: "n", Number: 6 + kilo, Operands: ops(
						qachOperand(caster2, number, "golf", 2, ""),
						qachOperand(target, current, "kilo", kilo, ""))},
					{Name: "q", Word: held, Operands: ops(qachOperand(target, category, "quebec", 0, held))},
				}},
			{Chart: "two", TargetId: id, Word: word2,
				Numbers: []*vttv1.AbilityUsed_Lookup_Number{{Name: "x", Value: x2}},
				Keys: []*vttv1.AbilityUsed_Lookup_Key{
					{Name: "n", Number: -sierra, Operands: ops(
						qachReadFor(caster2, qachOperand(target, number, "sierra", sierra, "alpha")),
						qachOperand(caster2, category, "quebec", 0, "alpha"))},
					{Name: "q", Word: "alpha", Operands: ops(qachOperand(caster2, category, "quebec", 0, "alpha"))},
				}},
		}
	}
	want := []*vttv1.AbilityUsed_Lookup{
		{Chart: "ent",
			Numbers: []*vttv1.AbilityUsed_Lookup_Number{{Name: "x", Value: 6}, {Name: "y", Value: 60}},
			Keys: []*vttv1.AbilityUsed_Lookup_Key{
				{Name: "u", Word: "delta", Operands: ops(qachOperand(item, category, "uniform", 0, "delta"))},
			}},
	}
	want = append(want, lap("b", "zulu", 1, 3, "z1", 7, "a0", 1)...)
	want = append(want, lap("c", "mike", 5, -30, "all", 1, "all", 20)...)
	got := qachUsed(t, batch).GetLookups()
	if len(got) != len(want) {
		t.Fatalf("the use holds %d lookups, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.GetChart() != w.GetChart() || g.GetWord() != w.GetWord() || g.GetTargetId() != w.GetTargetId() {
			t.Errorf("lookup %d = chart %q word %q target %q, want %q %q %q", i,
				g.GetChart(), g.GetWord(), g.GetTargetId(), w.GetChart(), w.GetWord(), w.GetTargetId())
		}
		if len(g.GetNumbers()) != len(w.GetNumbers()) {
			t.Errorf("lookup %d numbers = %v, want %v", i, g.GetNumbers(), w.GetNumbers())
			continue
		}
		for j := range w.GetNumbers() {
			qachSame(t, "lookup number", g.GetNumbers()[j], w.GetNumbers()[j])
		}
		if len(g.GetKeys()) != len(w.GetKeys()) {
			t.Errorf("lookup %d keys = %v, want %v", i, g.GetKeys(), w.GetKeys())
			continue
		}
		for j, wk := range w.GetKeys() {
			gk := g.GetKeys()[j]
			if gk.GetName() != wk.GetName() || gk.GetNumber() != wk.GetNumber() || gk.GetWord() != wk.GetWord() {
				t.Errorf("lookup %d key %d = %v, want %v", i, j, gk, wk)
			}
			if len(gk.GetOperands()) != len(wk.GetOperands()) {
				t.Errorf("lookup %d key %s read %v, want %v", i, wk.GetName(), gk.GetOperands(), wk.GetOperands())
				continue
			}
			for k, wo := range wk.GetOperands() {
				qachSame(t, "lookup "+w.GetChart()+" key "+wk.GetName()+" operand", gk.GetOperands()[k], wo)
			}
		}
	}
	if got, _ := qachDelta(batch, "b"); got != 1 {
		t.Errorf("b's kilo changed by %d, want 1", got)
	}
	if got, _ := qachDelta(batch, "c"); got != 20 {
		t.Errorf("c's kilo changed by %d, want 20", got)
	}
}

// VTT-1410, VTT-1419
func TestQACHALookupOverTwoTargetsOneHoldingNoCategoryAppendsNothing(t *testing.T) {
	inExpr := `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo",
        "by": "lookup(two, x, n: 3, q: ~target.quebec)", "on": "target" } ] }`
	rs := qachLoad(t, qachWith(qachCharts(),
		"abilities/m.json", qachAbility("m", qachLookTwo),
		"abilities/x.json", qachAbility("x", inExpr)))
	for _, ability := range []string{"m", "x"} {
		for _, order := range [][]string{{"b", "c"}, {"c", "b"}} {
			st := qachState(t, qachActor("a", nil),
				qachNamed("b", "Bee", map[string]string{"quebec": "mike"}),
				qachNamed("c", "Sea", map[string]string{"romeo": "oscar"}))
			batch, err := rules.Resolve(rs, st, qachUse(ability, order...), &qachDice{faces: []int{5, 5}})
			if err == nil {
				t.Fatalf("%s at %v went through with %d events", ability, order, len(batch))
			}
			if len(batch) != 0 {
				t.Errorf("%s at %v: a refused use answered %d events", ability, order, len(batch))
			}
			if !qachNames(err, "\"c\"", "Sea") || !strings.Contains(err.Error(), "quebec") {
				t.Errorf("%s at %v: refusal %q does not name c and quebec", ability, order, err)
			}
		}
	}
}

// VTT-1416
func TestQACHAKeyOfTheChartsOwnWordsIsGivenByALabel(t *testing.T) {
	tail := `,
      { "lookup": "own", "keys": { "w": "lab" }, "word": "got", "numbers": { "x": "v" } },
      { "outcome": "got", "from": "r" },
      { "effect": "resource_change", "resource": "kilo", "by": "$v", "on": "target" } ] }`
	head := `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" }, `
	compare := func(then, els, as string) string {
		return `{ "compare": "r", "is": "at_least", "against": "10", "then": "` + then + `", "else": "` + els + `", "as": "` + as + `" }`
	}
	loads := map[string]string{
		"a compare":               compare("hi", "lo", "lab"),
		"one label":               `{ "bands": [ { "label": "lo" } ], "of": "r", "as": "lab" }`,
		"bands":                   `{ "bands": [ { "up_to": 9, "label": "lo" }, { "label": "hi" } ], "of": "r", "as": "lab" }`,
		"a lookup":                `{ "lookup": "words", "keys": { "n": "$r" }, "word": "lab", "numbers": {} }`,
		"a call":                  `{ "call": "sorted", "with": { "thrown": "r" }, "as": "lab" }`,
		"every arm":               compare("near", "far", "side") + `, { "branch": "side", "arms": { "near": [ ` + compare("hi", "lo", "lab") + ` ], "far": [ { "bands": [ { "label": "lo" } ], "of": "r", "as": "lab" } ] } }`,
		"a compare of a category": `{ "compare": "~target.quebec", "is": "more_than", "against": "zulu", "then": "hi", "else": "lo", "as": "lab" }`,
	}
	files := func(step string) map[string]string {
		return qachWith(qachCharts(),
			"charts/words.json", qachChart("words", qachKeyN, qachOnlyW, `{ "up_to": 9, "word": "lo" }, { "word": "hi" }`),
			"procedures/sorted.json", `{ "id": "sorted", "params": { "thrown": "roll" },
  "steps": [ { "compare": "thrown", "is": "at_least", "against": "10", "then": "hi", "else": "lo", "as": "side" } ],
  "result": "side" }`,
			"abilities/m.json", qachAbility("m", head+step+tail))
	}
	for name, step := range loads {
		t.Run(name, func(t *testing.T) {
			rs := qachLoad(t, files(step))
			for face, want := range map[int][2]any{9: {"was_lo", int32(22)}, 10: {"was_hi", int32(11)}} {
				if name == "one label" {
					want = [2]any{"was_lo", int32(22)}
				}
				st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": "zulu"}))
				if name == "a compare of a category" && face == 10 {
					st = qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": "mike"}))
				}
				batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{face}})
				if err != nil {
					t.Fatal(err)
				}
				used := qachUsed(t, batch)
				last := used.GetLookups()[len(used.GetLookups())-1]
				delta, _ := qachDelta(batch, "b")
				if last.GetChart() != "own" || last.GetWord() != want[0] || delta != want[1] {
					t.Errorf("face %d: looked %s up to %q, changed %d; want own, %v, %v",
						face, last.GetChart(), last.GetWord(), delta, want[0], want[1])
				}
				if k := last.GetKeys(); len(k) != 1 || k[0].GetName() != "w" || "was_"+k[0].GetWord() != want[0] {
					t.Errorf("face %d: key = %v, want w holding the label", face, k)
				}
				if got := used.GetOutcomes()[0].GetResult(); got != want[0] {
					t.Errorf("face %d: outcome %q, want %v", face, got, want[0])
				}
			}
		})
	}
	refused := map[string]string{
		"a label that can hold another word": compare("hi", "mid", "lab"),
		"bands that can hold another word":   `{ "bands": [ { "up_to": 9, "label": "lo" }, { "up_to": 12, "label": "mid" }, { "label": "hi" } ], "of": "r", "as": "lab" }`,
		"a lookup that can answer another":   `{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "lab", "numbers": {} }`,
		"only some arm binds it":             compare("near", "far", "side") + `, { "branch": "side", "arms": { "near": [ ` + compare("hi", "lo", "lab") + ` ], "far": [] } }`,
		"one arm can hold another word":      compare("near", "far", "side") + `, { "branch": "side", "arms": { "near": [ ` + compare("hi", "lo", "lab") + ` ], "far": [ ` + compare("hi", "mid", "lab") + ` ] } }`,
		"no step binds it":                   compare("hi", "lo", "other"),
		"a number, not a label":              `{ "let": "1", "as": "lab" }`,
		"a later step binds it":              compare("hi", "lo", "early") + `, { "lookup": "own", "keys": { "w": "late" }, "word": "g0", "numbers": {} }, ` + compare("hi", "lo", "late"),
	}
	for name, step := range refused {
		t.Run(name, func(t *testing.T) {
			f := files(step)
			if name != "a later step binds it" {
				qachRefused(t, f, "m.json", "lab")
				return
			}
			f["abilities/m.json"] = strings.Replace(f["abilities/m.json"], `"w": "lab"`, `"w": "early"`, 1)
			qachRefused(t, f, "m.json", "late")
		})
	}
}

// VTT-1416
func TestQACHALookupStepWrittenWrongDoesNotLoad(t *testing.T) {
	cases := map[string]struct {
		step  string
		words []string
	}{
		"no chart of the ruleset": {`{ "lookup": "nowhere", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"nowhere"}},
		"an entry's id":           {`{ "lookup": "e1", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"e1"}},
		"a key it has not":        {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec", "z": "1" }, "word": "w", "numbers": {} }`, []string{"z"}},
		"a key not given":         {`{ "lookup": "two", "keys": { "n": "$r" }, "word": "w", "numbers": {} }`, []string{"q"}},
		"no key given":            {`{ "lookup": "two", "keys": {}, "word": "w", "numbers": {} }`, []string{"two"}},
		"no keys":                 {`{ "lookup": "two", "word": "w", "numbers": {} }`, []string{"keys"}},
		"a key twice":             {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec", "n": "1" }, "word": "w", "numbers": {} }`, []string{"n"}},
		"another category":        {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.romeo" }, "word": "w", "numbers": {} }`, []string{"romeo"}},
		"the item's category":     {`{ "lookup": "two", "keys": { "n": "$r", "q": "~item.uniform" }, "word": "w", "numbers": {} }`, []string{"uniform"}},
		"a value for a category":  {`{ "lookup": "two", "keys": { "n": "$r", "q": "zulu" }, "word": "w", "numbers": {} }`, []string{"q"}},
		"a number for a category": {`{ "lookup": "two", "keys": { "n": "$r", "q": "1" }, "word": "w", "numbers": {} }`, []string{"q"}},
		"a category for a number": {`{ "lookup": "two", "keys": { "n": "~target.quebec", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"n"}},
		"a die for a number":      {`{ "lookup": "two", "keys": { "n": "1d6", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"n"}},
		"a reading for a number":  {`{ "lookup": "two", "keys": { "n": "count($r where face at_least 2)", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"n"}},
		"a bare ref for a number": {`{ "lookup": "two", "keys": { "n": "@golf", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"golf"}},
		"an unbound number":       {`{ "lookup": "two", "keys": { "n": "$later", "q": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"later"}},
		"a bare category read":    {`{ "lookup": "two", "keys": { "n": "$r", "q": "~quebec" }, "word": "w", "numbers": {} }`, []string{"quebec"}},
		"a word for own words":    {`{ "lookup": "own", "keys": { "w": "hi" }, "word": "w", "numbers": {} }`, []string{"hi"}},
		"a number for own words":  {`{ "lookup": "own", "keys": { "w": "$r" }, "word": "w", "numbers": {} }`, []string{"w"}},
		"a read for own words":    {`{ "lookup": "own", "keys": { "w": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"w"}},
		"no word where one is":    {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "numbers": {} }`, []string{"word"}},
		"a word where none is":    {`{ "lookup": "ent", "keys": { "u": "~target.quebec" }, "word": "w", "numbers": {} }`, []string{"ent"}},
		"a number it has not":     {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "y": "v" } }`, []string{"y"}},
		"no numbers":              {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w" }`, []string{"numbers"}},
		"a name bound already":    {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "r", "numbers": {} }`, []string{"r"}},
		"a number bound already":  {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "x": "r" } }`, []string{"r"}},
		"one name for both":       {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "x": "w" } }`, []string{"w"}},
		"a field it has not":      {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {}, "as": "w" }`, []string{"m.json"}},
		"an outcome from its number": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "x": "v" } },
      { "outcome": "w", "from": "v" }`, []string{"v"}},
		"a branch that lacks a word": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} },
      { "branch": "w", "arms": { "a0": [], "z0": [], "m0": [], "a1": [], "z1": [], "m1": [] } }`, []string{"all"}},
		"a branch with a word too many": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} },
      { "branch": "w", "arms": { "a0": [], "z0": [], "m0": [], "a1": [], "z1": [], "m1": [], "all": [], "none": [] } }`, []string{"none"}},
		"its word read as a number": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} },
      { "let": "$w + 1", "as": "z" }`, []string{"w"}},
		"its number read as a label": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": { "x": "v" } },
      { "branch": "v", "arms": { "a0": [] } }`, []string{"v"}},
		"a number it did not take": {`{ "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} },
      { "let": "$x + 1", "as": "z" }`, []string{"x"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachCharts(), "abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" }, `+c.step+` ] }`))
			qachRefused(t, files, append(c.words, "m.json")...)
		})
	}
}

// VTT-1417
func TestQACHAnExpressionReadsANumberOfAnAnswer(t *testing.T) {
	change := func(by string) string {
		return `{ "effect": "resource_change", "resource": "kilo", "by": "` + by + `", "on": "target" }`
	}
	cases := map[string]struct {
		steps string
		faces []int
		want  int32
		count int
		rolls int
	}{
		"in a by":                   {change("lookup(two, x, n: @caster.golf + 6, q: ~target.quebec)"), nil, 16, 1, 0},
		"in a let":                  {`{ "let": "lookup(two, x, q: ~caster.quebec, n: 0 - 4) * 100", "as": "v" }, ` + change("$v"), nil, 200, 1, 0},
		"in a roll":                 {`{ "roll": "1d4 + lookup(own, x, w: lo)", "as": "v" }, ` + change("$v"), []int{3}, 25, 1, 1},
		"as a die's size":           {`{ "roll": "1d(lookup(ent, y, u: ~item.uniform))", "as": "v" }, ` + change("$v"), []int{41}, 41, 1, 1},
		"in a times":                {`{ "each": "count", "times": "lookup(ent, x, u: ~item.uniform) - 2", "ceiling": 9, "steps": [ ` + change("1") + ` ] }`, nil, 4, 4, 0},
		"one inside another":        {change("lookup(two, x, n: lookup(own, x, w: hi) - 3, q: ~target.quebec)"), nil, 16, 1, 0},
		"beside a number per value": {change("lookup(own, x, w: hi) + @item.tango[~target.quebec]"), nil, 19, 1, 0},
	}
	files := qachCharts()
	ids := map[string]string{}
	n := 0
	for name, c := range cases {
		id := "m" + string(rune('a'+n))
		n++
		ids[name] = id
		files["abilities/"+id+".json"] = qachItemAbility(id, `{ "each": "target", "steps": [ `+c.steps+` ] }`)
	}
	rs := qachLoad(t, files)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			st := qachState(t, qachHolder("a", map[string]string{"quebec": "zulu"}),
				qachActor("b", map[string]string{"quebec": "mike"}))
			batch, err := rules.Resolve(rs, st, qachItemUse(ids[name], "b"), &qachDice{faces: c.faces})
			if err != nil {
				t.Fatal(err)
			}
			if got, k := qachDelta(batch, "b"); got != c.want || k != c.count {
				t.Errorf("kilo changed by %d in %d changes, want %d in %d", got, k, c.want, c.count)
			}
			used := qachUsed(t, batch)
			if len(used.GetLookups()) != 0 {
				t.Errorf("a lookup in an expression is recorded as a step's: %v", used.GetLookups())
			}
			if len(used.GetRolls()) != c.rolls {
				t.Errorf("the use holds %d rolls, want %d", len(used.GetRolls()), c.rolls)
			}
		})
	}
}

// VTT-1417
func TestQACHALookupInAnExpressionWrittenWrongDoesNotLoad(t *testing.T) {
	cases := map[string]string{
		"no chart of the ruleset":   "lookup(nowhere, x, n: 1, q: ~target.quebec)",
		"a number it has not":       "lookup(two, y, n: 1, q: ~target.quebec)",
		"its word for a number":     "lookup(two, word, n: 1, q: ~target.quebec)",
		"no number named":           "lookup(two, n: 1, q: ~target.quebec)",
		"a key left out":            "lookup(two, x, n: 1)",
		"no key":                    "lookup(two, x)",
		"a key twice":               "lookup(two, x, n: 1, q: ~target.quebec, n: 2)",
		"a key it has not":          "lookup(two, x, n: 1, q: ~target.quebec, z: 3)",
		"another category":          "lookup(two, x, n: 1, q: ~target.romeo)",
		"a value for a category":    "lookup(two, x, n: 1, q: zulu)",
		"a category for a number":   "lookup(two, x, n: ~target.quebec, q: ~target.quebec)",
		"a word that is none of it": "lookup(own, x, w: mid)",
		"a number for own words":    "lookup(own, x, w: 1)",
		"a name for own words":      "lookup(own, x, w: $r)",
		"a read for own words":      "lookup(own, x, w: ~target.quebec)",
		"a bare category read":      "lookup(two, x, n: 1, q: ~quebec)",
		"a bare number read":        "lookup(two, x, n: @golf, q: ~target.quebec)",
		"keys with no names":        "lookup(two, x, 1, ~target.quebec)",
		"left open":                 "lookup(two, x, n: 1, q: ~target.quebec",
		"a die for a key in a let":  "lookup(two, x, n: 1d6, q: ~target.quebec)",
		"the item's with no item":   "lookup(ent, x, u: ~item.uniform)",
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachCharts(), "abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" }, { "let": "`+e+`", "as": "v" } ] }`))
			qachRefused(t, files, "m.json")
		})
	}
}

const qachDerived = `,
    { "key": "papa", "type": "derived", "name": "Papa", "description": "d", "parts": [
      { "name": "Charted", "expression": "lookup(two, x, n: @golf, q: ~quebec)" },
      { "name": "Per", "expression": "@sierra[~quebec] + @sierra[mike] * 10" },
      { "name": "Own", "expression": "lookup(own, x, w: lo)" } ] }`

// VTT-1417
func TestQACHADerivedPartReadsAChartAndIsAbsentWithItsReason(t *testing.T) {
	rs := qachLoad(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+qachDerived)))
	whole := func(id string, held map[string]string) *vttv1.Actor {
		return qachSheet(qachActor(id, held), [3]int32{100, 200, 300}, [2]int32{0, 0})
	}
	noGolf := whole("g", map[string]string{"quebec": "mike"})
	noGolf.Attributes = nil
	st := qachState(t,
		whole("a", map[string]string{"quebec": "mike"}),
		whole("z", map[string]string{"quebec": "alpha", "romeo": "oscar"}),
		whole("n", map[string]string{"romeo": "oscar"}),
		qachActor("s", map[string]string{"quebec": "mike"}),
		noGolf)
	value := func(id string) rules.DerivedValue {
		got := rs.Derived(st, id)
		if len(got) != 1 || got[0].Key != "papa" {
			t.Fatalf("Derived(%s) = %+v, want papa alone", id, got)
		}
		return got[0]
	}
	for id, want := range map[string][3]int{"a": {4, 2200, 22}, "z": {6, 2300, 22}} {
		v := value(id)
		if v.Absent() {
			t.Fatalf("%s: papa is absent: %s", id, v.Why())
		}
		parts := []rules.PartValue{{Name: "Charted", Value: want[0]}, {Name: "Per", Value: want[1]}, {Name: "Own", Value: want[2]}}
		if v.Total != want[0]+want[1]+want[2] || len(v.Parts) != 3 || v.Parts[0] != parts[0] || v.Parts[1] != parts[1] || v.Parts[2] != parts[2] {
			t.Errorf("%s: papa = %d of %v, want %v", id, v.Total, v.Parts, parts)
		}
	}
	for id, missing := range map[string]string{"n": "quebec", "s": "sierra", "g": "golf"} {
		v := value(id)
		if !v.Absent() {
			t.Errorf("%s: papa = %d of %v, want it absent for %s", id, v.Total, v.Parts, missing)
			continue
		}
		if v.Missing != missing || !strings.Contains(v.Why(), missing) {
			t.Errorf("%s: papa is absent for %q, %q; want for %s", id, v.Missing, v.Why(), missing)
		}
	}
}

// VTT-1417
func TestQACHADerivedPartReadingAWordWrittenWrongDoesNotLoad(t *testing.T) {
	cases := map[string]string{
		"a scoped category read":       "lookup(two, x, n: @golf, q: ~caster.quebec)",
		"a scoped number per value":    "@caster.sierra[zulu]",
		"a scoped word in brackets":    "@sierra[~target.quebec]",
		"a category alone":             "~quebec",
		"a number per value, no word":  "@sierra",
		"a word that is no value":      "@sierra[oscar]",
		"a category a form lists":      "lookup(ent, x, u: ~uniform)",
		"a bound name for a key":       "lookup(two, x, n: $r, q: ~quebec)",
		"a die for a key":              "lookup(two, x, n: 1d6, q: ~quebec)",
		"no chart of the ruleset":      "lookup(nowhere, x, n: 1, q: ~quebec)",
		"a plain number with a word":   "@golf[zulu]",
		"a read of another category":   "@sierra[~romeo]",
		"a key left out of the lookup": "lookup(two, x, n: @golf)",
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			derived := `,
    { "key": "papa", "type": "derived", "name": "Papa", "description": "d", "parts": [
      { "name": "P", "expression": "` + e + `" } ] }`
			qachRefused(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+derived)),
				"ruleset.json", "expression")
		})
	}
}

// VTT-1418
func TestQACHADefaultMaximumAndAThresholdReadNoWord(t *testing.T) {
	reads := map[string]string{
		"a category":        "~quebec",
		"a number per":      "@sierra[zulu]",
		"a number per read": "@sierra[~quebec]",
		"a lookup":          "lookup(own, x, w: hi)",
		"a lookup by sheet": "lookup(two, x, n: @golf, q: ~quebec)",
	}
	for name, e := range reads {
		t.Run(name+" in a default maximum", func(t *testing.T) {
			lima := `,
    { "key": "papa", "type": "resource", "name": "Papa", "description": "d",
      "default_max_expr": "` + e + `", "thresholds": [] }`
			qachRefused(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+lima)),
				"ruleset.json", "default_max_expr")
		})
		t.Run(name+" in a threshold", func(t *testing.T) {
			lima := `,
    { "key": "papa", "type": "resource", "name": "Papa", "description": "d",
      "thresholds": [ { "when": "` + e + `", "apply_condition": "foxed", "remove_when_false": true } ] }`
			qachRefused(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+lima)),
				"ruleset.json", "when")
		})
	}
	plain := `,
    { "key": "papa", "type": "resource", "name": "Papa", "description": "d",
      "default_max_expr": "@golf + 1",
      "thresholds": [ { "when": "#papa", "apply_condition": "foxed", "remove_when_false": true } ] }`
	qachLoad(t, qachWith(qachCharts(), "ruleset.json", qachManifest(qachAllProperties()+plain)))
}

// VTT-1413, VTT-1416, VTT-1417
func TestQACHAWordSpelledAsAFunctionIsStillAWord(t *testing.T) {
	words := `,
    { "key": "max", "type": "category", "ordered": true, "name": "Max", "description": "d",
      "values": [ { "key": "count", "name": "C" }, { "key": "lookup", "name": "L" },
        { "key": "sum", "name": "S" }, { "key": "min", "name": "M" }, { "key": "where", "name": "W" } ] },
    { "key": "count", "type": "number", "per": "max", "name": "Count", "description": "d" }`
	files := qachWith(qachBase(), "ruleset.json", qachManifest(qachAllProperties()+words),
		"charts/lookup.json", qachChart("lookup",
			`{ "name": "max", "number": true }, { "name": "count", "category": "max" }`,
			`{ "word": true, "numbers": ["min", "sum"] }`, `
    { "answers": [
      { "up_to": "lookup", "word": "max", "min": "$max", "sum": "max($max, 3)" },
      { "word": "count", "min": "0 - $max", "sum": "1" } ] }`),
		"charts/sum.json", qachChart("sum",
			`{ "name": "lookup", "words": ["max", "count", "min", "sum", "lookup"] }`, qachOnlyX, `
    { "is": "max", "x": "100" }, { "is": "count", "x": "200" }, { "is": "min", "x": "300" },
    { "is": "sum", "x": "400" }, { "is": "lookup", "x": "500" }`),
		"abilities/m.json", qachAbility("m", `{ "each": "target", "steps": [
      { "compare": "~target.max", "is": "at_least", "against": "sum",
        "then": "max", "else": "count", "as": "lookup" },
      { "lookup": "sum", "keys": { "lookup": "lookup" }, "numbers": { "x": "count" } },
      { "lookup": "lookup",
        "keys": { "max": "@caster.count[~target.max] + @caster.count[sum]", "count": "~target.max" },
        "word": "max", "numbers": { "min": "min", "sum": "sum" } },
      { "branch": "max", "arms": {
        "max": [ { "effect": "resource_change", "resource": "kilo",
          "by": "$count + $min + lookup(sum, x, lookup: lookup)", "on": "target" } ],
        "count": [ { "effect": "resource_change", "resource": "kilo",
          "by": "$count + $min + $sum + lookup(lookup, sum, max: 1, count: ~target.max)", "on": "target" } ] } } ] }`))
	rs := qachLoad(t, files)
	counts := &vttv1.PerValue{Numbers: map[string]int32{"count": 1, "lookup": 2, "sum": 30, "min": 4, "where": 5}}
	for held, want := range map[string]int32{"lookup": 200 + 32 + 500, "min": 100 - 34 + 1 + 1, "count": 200 + 31 + 500} {
		caster := qachActor("a", nil)
		caster.PerValue = map[string]*vttv1.PerValue{"count": counts}
		target := qachActor("b", map[string]string{"max": held})
		target.Resources["kilo"] = &vttv1.Resource{Current: 1000, Max: 5000}
		st := qachState(t, caster, target)
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{})
		if err != nil {
			t.Fatalf("a target holding %s: %v", held, err)
		}
		if got, _ := qachDelta(batch, "b"); got != want {
			t.Errorf("a target holding %s changed kilo by %d, want %d", held, got, want)
		}
	}
}

// VTT-1349, VTT-1410
func TestQACHARehearsalRefusesALookupInAnArmNotTaken(t *testing.T) {
	steps := `{ "each": "target", "steps": [
      { "roll": "1d20", "as": "r" },
      { "compare": "r", "is": "at_least", "against": "10", "then": "over", "else": "under", "as": "side" },
      { "branch": "side", "arms": {
        "over": [ { "lookup": "two", "keys": { "n": "$r", "q": "~target.quebec" }, "word": "w", "numbers": {} } ],
        "under": [] } } ] }`
	rs := qachLoad(t, qachWith(qachCharts(), "abilities/m.json", qachAbility("m", steps)))
	st := qachState(t, qachActor("a", nil), qachNamed("b", "Bee", nil))
	batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{faces: []int{3}})
	if err != nil {
		t.Fatalf("the arm that reads no category was refused: %v", err)
	}
	if n := len(qachUsed(t, batch).GetLookups()); n != 0 {
		t.Errorf("an arm not taken recorded %d lookups", n)
	}
	err = rules.Rehearse(rs, st, qachUse("m", "b"), &qachDice{faces: []int{3}})
	if err == nil || !strings.Contains(err.Error(), "quebec") {
		t.Errorf("Rehearse answered %v, want a refusal naming quebec", err)
	}
	held := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": "zulu"}))
	if err := rules.Rehearse(rs, held, qachUse("m", "b"), &qachDice{faces: []int{3}}); err != nil {
		t.Errorf("Rehearse refused a use whose every arm runs: %v", err)
	}
}
