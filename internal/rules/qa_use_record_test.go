package rules_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaurManifest = `{
  "id": "qaur", "name": "QA use record", "format_version": "3", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "x"},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "x"},
    {"key": "charlie", "type": "number", "name": "Charlie", "description": "x"},
    {"key": "delta", "type": "derived", "name": "Delta", "description": "x",
     "parts": [
       {"name": "Kilo", "expression": "@charlie"},
       {"name": "Lima", "expression": "#echo"},
       {"name": "Mike", "expression": "sum(held, golf)"}
     ]},
    {"key": "echo", "type": "resource", "name": "Echo", "description": "x",
     "thresholds": []},
    {"key": "foxtrot", "type": "resource", "name": "Foxtrot",
     "description": "x", "thresholds": []},
    {"key": "golf", "type": "number", "name": "Golf", "description": "x"},
    {"key": "hotel", "type": "number", "name": "Hotel", "description": "x"},
    {"key": "india", "type": "number", "name": "India", "description": "x"}
  ],
  "forms": [
    {"key": "gear", "name": "Gear", "description": "x",
     "properties": ["golf", "hotel", "india"]}
  ],
  "places": [
    {"key": "held", "name": "Held", "description": "x", "forms": ["gear"],
     "copies": true},
    {"key": "knacks", "name": "Knacks", "description": "x", "abilities": true}
  ]
}`

// qaurFiles is the ruleset's files beside its manifest, by path.
var qaurFiles = map[string]string{
	"guide.md": "A ruleset for one QA test file.\n",
	"catalogue/tango.json": `{"id": "tango", "name": "Tango",
  "description": "x", "form": "gear",
  "values": {"golf": 4, "hotel": 6, "india": 9}}`,
	"catalogue/uniform.json": `{"id": "uniform", "name": "Uniform",
  "description": "x", "form": "gear",
  "values": {"golf": 2, "hotel": 12, "india": 9}}`,
	"atoms/near.json": `{"id": "near",
  "params": [{"name": "targets", "kind": "int"}],
  "provides": ["near"], "consumes": [],
  "contributes": [
    {"kind": "targeting", "range": 9, "max_targets": "{targets}"}]}`,
	"atoms/two-sizes.json": `{"id": "two-sizes", "params": [],
  "provides": [], "consumes": [],
  "contributes": [{"kind": "outcome", "key": null, "branch": "always",
    "effects": [{"resource_change": {"resource": "echo",
      "delta_expr": "0 - 1d8 - 2d4"}}]}]}`,
	"atoms/plain.json": `{"id": "plain", "params": [],
  "provides": [], "consumes": [],
  "contributes": [{"kind": "outcome", "key": null, "branch": "always",
    "effects": [{"resource_change": {"resource": "echo",
      "delta_expr": "@caster.alfa"}}]}]}`,
	"atoms/reads.json": `{"id": "reads", "params": [],
  "provides": ["try"], "consumes": [],
  "contributes": [{"kind": "resolution", "key": "try",
    "roll": "1d20 + @caster.alfa + #caster.echo + ^caster.foxtrot + ` +
		`@target.bravo + @item.golf + @caster.alfa",
    "vs": "56", "branches": ["yes", "no"]}]}`,
	"atoms/item-dice.json": `{"id": "item-dice", "params": [],
  "provides": [], "consumes": ["try"],
  "contributes": [{"kind": "outcome", "key": "try", "branch": "yes",
    "effects": [
      {"resource_change": {"resource": "echo",
        "delta_expr": "0 - (@item.golf)d(@item.hotel)"}},
      {"resource_change": {"resource": "echo", "delta_expr": "0 - 1d6"}}
    ]}]}`,
	"atoms/against.json": `{"id": "against", "params": [],
  "provides": ["try"], "consumes": [],
  "contributes": [{"kind": "resolution", "key": "try",
    "roll": "1d20 + @caster.alfa",
    "vs": "@target.bravo + 1d4", "branches": ["yes", "no"]}]}`,
	"atoms/against-flat.json": `{"id": "against-flat", "params": [],
  "provides": ["try"], "consumes": [],
  "contributes": [{"kind": "resolution", "key": "try",
    "roll": "1d20 + @caster.alfa",
    "vs": "@target.bravo", "branches": ["yes", "no"]}]}`,
	"atoms/on-yes.json": `{"id": "on-yes", "params": [],
  "provides": [], "consumes": ["try"],
  "contributes": [{"kind": "outcome", "key": "try", "branch": "yes",
    "effects": [{"resource_change": {"resource": "echo",
      "delta_expr": "0 - 1d6"}}]}]}`,
	"atoms/derived.json": `{"id": "derived", "params": [],
  "provides": ["try"], "consumes": [],
  "contributes": [{"kind": "resolution", "key": "try",
    "roll": "1d20 + @caster.delta + @caster.alfa",
    "vs": "@target.delta", "branches": ["yes", "no"]}]}`,
	"atoms/moved.json": `{"id": "moved", "params": [],
  "provides": [], "consumes": ["try"],
  "contributes": [{"kind": "outcome", "key": "try", "branch": "yes",
    "effects": [
      {"resource_change": {"resource": "echo", "delta_expr": "0 - 2"}},
      {"resource_change": {"resource": "foxtrot",
        "delta_expr": "@target.delta"}}
    ]}]}`,
	"abilities/papa.json": `{"id": "papa", "name": "Papa", "usage": "at_will",
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "two-sizes", "bind": {}}]}`,
	"abilities/quebec.json": `{"id": "quebec", "name": "Quebec",
  "usage": "at_will",
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "plain", "bind": {}}]}`,
	"abilities/romeo.json": `{"id": "romeo", "name": "Romeo",
  "usage": "at_will", "item": {"place": "held", "form": "gear"},
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "reads", "bind": {}},
              {"atom": "item-dice", "bind": {}}]}`,
	"abilities/sierra.json": `{"id": "sierra", "name": "Sierra",
  "usage": "at_will",
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "against", "bind": {}},
              {"atom": "on-yes", "bind": {}}]}`,
	"abilities/victor.json": `{"id": "victor", "name": "Victor",
  "usage": "at_will",
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "against-flat", "bind": {}},
              {"atom": "on-yes", "bind": {}}]}`,
	"abilities/whiskey.json": `{"id": "whiskey", "name": "Whiskey",
  "usage": "at_will",
  "compose": [{"atom": "near", "bind": {"targets": 2}},
              {"atom": "derived", "bind": {}},
              {"atom": "moved", "bind": {}}]}`,
}

func qaurRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"ruleset.json": qaurManifest}
	for name, body := range qaurFiles {
		files[name] = body
	}
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("the fixture ruleset does not load: %v", err)
	}
	return rs
}

// qaurDice answers each die from the values scripted for its size, in order.
type qaurDice struct {
	t      *testing.T
	bySize map[int][]int
}

func (d *qaurDice) Roll(n, sides int) ([]int, int) {
	left := d.bySize[sides]
	if len(left) < n {
		d.t.Fatalf("no scripted value left for %d dice of size %d", n, sides)
	}
	out := slices.Clone(left[:n])
	d.bySize[sides] = left[n:]
	total := 0
	for _, v := range out {
		total += v
	}
	return out, total
}

func qaurAbilityRefs() map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	for _, id := range []string{
		"papa", "quebec", "romeo", "sierra", "victor", "whiskey",
	} {
		refs["k-"+id] = &vttv1.Reference{EntryId: id, Place: "knacks"}
	}
	return refs
}

// qaurState holds a user, yankee, and two targets, zulu and oscar, on one scene.
func qaurState() *engine.State {
	st := engine.NewState()
	st.Scenes["s"] = engine.Scene{ID: "s", Name: "S", GridWidth: 20, GridHeight: 20}
	add := func(id string, x int32, a *vttv1.Actor) {
		a.ActorId = id
		a.Name = "Name of " + id
		if a.References == nil {
			a.References = map[string]*vttv1.Reference{}
		}
		for k, r := range qaurAbilityRefs() {
			a.References[k] = r
		}
		st.Actors[id] = a
		st.Tokens["t-"+id] = engine.Token{
			ID: "t-" + id, SceneID: "s", ActorID: id, X: x, Y: 1,
		}
	}
	add("yankee", 1, &vttv1.Actor{
		Attributes: map[string]int32{"alfa": 3, "bravo": 40, "charlie": 6},
		Resources: map[string]*vttv1.Resource{
			"echo":    {Current: 7, Max: 50},
			"foxtrot": {Current: 2, Max: 11},
		},
		References: map[string]*vttv1.Reference{
			"r-one": {EntryId: "tango", Place: "held"},
			"r-two": {EntryId: "uniform", Place: "held"},
		},
	})
	add("zulu", 2, &vttv1.Actor{
		Attributes: map[string]int32{"alfa": 90, "bravo": 14, "charlie": 2},
		Resources: map[string]*vttv1.Resource{
			"echo":    {Current: 29, Max: 50},
			"foxtrot": {Current: 0, Max: 80},
		},
		References: map[string]*vttv1.Reference{
			"r-z": {EntryId: "tango", Place: "held"},
		},
	})
	add("oscar", 3, &vttv1.Actor{
		Attributes: map[string]int32{"alfa": 91, "bravo": 25, "charlie": 5},
		Resources: map[string]*vttv1.Resource{
			"echo":    {Current: 33, Max: 50},
			"foxtrot": {Current: 0, Max: 80},
		},
	})
	return st
}

// qaurUse resolves one use as yankee and answers its AbilityUsed.
func qaurUse(
	t *testing.T, ability, reference string, targets []string,
	dice map[int][]int,
) *vttv1.AbilityUsed {
	t.Helper()
	cmd := &vttv1.UseAbility{
		ActorId: "yankee", AbilityId: ability, TargetIds: targets,
		ReferenceId: reference,
	}
	roller := &qaurDice{t: t, bySize: dice}
	batch, err := rules.Resolve(qaurRuleset(t), qaurState(), cmd, roller)
	if err != nil {
		t.Fatalf("the use is refused: %v", err)
	}
	var used *vttv1.AbilityUsed
	for _, env := range batch {
		if u := env.GetAbilityUsed(); u != nil {
			if used != nil {
				t.Fatal("the batch holds two AbilityUsed")
			}
			used = u
		}
	}
	if used == nil {
		t.Fatal("the batch holds no AbilityUsed")
	}
	return used
}

// qaurRollsOf answers the rolls of list made for target with this expression.
func qaurRollsOf(
	list []*vttv1.AbilityUsed_Roll, target, expression string,
) []*vttv1.AbilityUsed_Roll {
	var out []*vttv1.AbilityUsed_Roll
	for _, r := range list {
		if r.GetTargetId() == target && r.GetExpression() == expression {
			out = append(out, r)
		}
	}
	return out
}

func qaurOne(
	t *testing.T, list []*vttv1.AbilityUsed_Roll, target, expression string,
) *vttv1.AbilityUsed_Roll {
	t.Helper()
	got := qaurRollsOf(list, target, expression)
	if len(got) != 1 {
		t.Fatalf("want one roll %q for %q, got %d of %v",
			expression, target, len(got), list)
	}
	return got[0]
}

type qaurOperand struct {
	scope vttv1.AbilityUsed_Operand_Scope
	kind  vttv1.AbilityUsed_Operand_Kind
	key   string
	value int32
	parts []qaurPart
}

type qaurPart struct {
	name  string
	value int32
}

func qaurOperands(r *vttv1.AbilityUsed_Roll) []qaurOperand {
	var out []qaurOperand
	for _, o := range r.GetOperands() {
		one := qaurOperand{
			scope: o.GetScope(), kind: o.GetKind(),
			key: o.GetKey(), value: o.GetValue(),
		}
		for _, p := range o.GetParts() {
			one.parts = append(one.parts, qaurPart{p.GetName(), p.GetValue()})
		}
		out = append(out, one)
	}
	return out
}

func qaurSameOperands(t *testing.T, what string, got, want []qaurOperand) {
	t.Helper()
	same := slices.EqualFunc(got, want, func(a, b qaurOperand) bool {
		return a.scope == b.scope && a.kind == b.kind && a.key == b.key &&
			a.value == b.value && slices.Equal(a.parts, b.parts)
	})
	if !same {
		t.Errorf("%s: operands\n got %+v\nwant %+v", what, got, want)
	}
}

const (
	qaurCaster  = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	qaurTarget  = vttv1.AbilityUsed_Operand_SCOPE_TARGET
	qaurItem    = vttv1.AbilityUsed_Operand_SCOPE_ITEM
	qaurNumber  = vttv1.AbilityUsed_Operand_KIND_NUMBER
	qaurCurrent = vttv1.AbilityUsed_Operand_KIND_CURRENT
	qaurMaximum = vttv1.AbilityUsed_Operand_KIND_MAXIMUM
)

// VTT-1237 VTT-1238 VTT-1239
func TestQAURAChangeOfTwoDieSizesNamesItsTargetAndEachDiesSize(t *testing.T) {
	used := qaurUse(t, "papa", "", []string{"zulu", "oscar"}, map[int][]int{
		8: {7, 5}, 4: {3, 1, 2, 2},
	})
	if len(used.GetRolls()) != 2 {
		t.Fatalf("want one roll for each target's change, got %v", used.GetRolls())
	}
	for _, want := range []struct {
		target  string
		results []int32
		total   int32
	}{
		{"zulu", []int32{7, 3, 1}, -11},
		{"oscar", []int32{5, 2, 2}, -9},
	} {
		r := qaurOne(t, used.GetRolls(), want.target, "0 - 1d8 - 2d4")
		if !slices.Equal(r.GetResults(), want.results) {
			t.Errorf("%s: results %v, want %v", want.target, r.GetResults(),
				want.results)
		}
		if !slices.Equal(r.GetSides(), []int32{8, 4, 4}) {
			t.Errorf("%s: sides %v, want [8 4 4]", want.target, r.GetSides())
		}
		if r.GetTotal() != want.total {
			t.Errorf("%s: total %d, want %d", want.target, r.GetTotal(),
				want.total)
		}
		if len(r.GetOperands()) != 0 {
			t.Errorf("%s: an expression reading nothing lists %v", want.target,
				r.GetOperands())
		}
	}
}

// VTT-1242
func TestQAURAnAbilityWithNoResolutionRecordsNoCompared(t *testing.T) {
	used := qaurUse(t, "papa", "", []string{"zulu", "oscar"}, map[int][]int{
		8: {7, 5}, 4: {3, 1, 2, 2},
	})
	if len(used.GetCompared()) != 0 {
		t.Errorf("compared holds %v", used.GetCompared())
	}
}

// VTT-1238 VTT-1240 VTT-1237
func TestQAURAChangeThatRollsNoDiceRecordsARollWithNoDie(t *testing.T) {
	used := qaurUse(t, "quebec", "", []string{"zulu", "oscar"}, nil)
	if len(used.GetRolls()) != 2 {
		t.Fatalf("want one roll for each target's change, got %v", used.GetRolls())
	}
	for _, target := range []string{"zulu", "oscar"} {
		r := qaurOne(t, used.GetRolls(), target, "@caster.alfa")
		if r.GetTotal() != 3 {
			t.Errorf("%s: total %d, want 3", target, r.GetTotal())
		}
		if len(r.GetResults()) != 0 || len(r.GetSides()) != 0 {
			t.Errorf("%s: a roll of no dice holds results %v, sides %v",
				target, r.GetResults(), r.GetSides())
		}
		qaurSameOperands(t, target, qaurOperands(r), []qaurOperand{
			{scope: qaurCaster, kind: qaurNumber, key: "alfa", value: 3},
		})
	}
}

const qaurReadsRoll = "1d20 + @caster.alfa + #caster.echo + ^caster.foxtrot + " +
	"@target.bravo + @item.golf + @caster.alfa"

// VTT-1240 VTT-1241
func TestQAURARollListsEachValueItsExpressionReadInOrder(t *testing.T) {
	used := qaurUse(t, "romeo", "r-one", []string{"zulu", "oscar"},
		map[int][]int{20: {15, 2}, 6: {5, 3, 6, 2, 4}})
	for _, want := range []struct {
		target string
		bravo  int32
		total  int32
	}{
		{"zulu", 14, 15 + 3 + 7 + 11 + 14 + 4 + 3},
		{"oscar", 25, 2 + 3 + 7 + 11 + 25 + 4 + 3},
	} {
		r := qaurOne(t, used.GetRolls(), want.target, qaurReadsRoll)
		if r.GetTotal() != want.total {
			t.Errorf("%s: total %d, want %d", want.target, r.GetTotal(),
				want.total)
		}
		qaurSameOperands(t, want.target, qaurOperands(r), []qaurOperand{
			{scope: qaurCaster, kind: qaurNumber, key: "alfa", value: 3},
			{scope: qaurCaster, kind: qaurCurrent, key: "echo", value: 7},
			{scope: qaurCaster, kind: qaurMaximum, key: "foxtrot", value: 11},
			{scope: qaurTarget, kind: qaurNumber, key: "bravo", value: want.bravo},
			{scope: qaurItem, kind: qaurNumber, key: "golf", value: 4},
			{scope: qaurCaster, kind: qaurNumber, key: "alfa", value: 3},
		})
	}
}

// VTT-1238 VTT-1239 VTT-1240
func TestQAURDiceCountedAndSizedByTheItemRecordBothReads(t *testing.T) {
	used := qaurUse(t, "romeo", "r-one", []string{"zulu", "oscar"},
		map[int][]int{20: {15, 2}, 6: {5, 3, 6, 2, 4}})
	const fromItem = "0 - (@item.golf)d(@item.hotel)"
	r := qaurOne(t, used.GetRolls(), "zulu", fromItem)
	if !slices.Equal(r.GetResults(), []int32{5, 3, 6, 2}) {
		t.Errorf("results %v, want [5 3 6 2]", r.GetResults())
	}
	if !slices.Equal(r.GetSides(), []int32{6, 6, 6, 6}) {
		t.Errorf("sides %v, want [6 6 6 6]", r.GetSides())
	}
	if r.GetTotal() != -16 {
		t.Errorf("total %d, want -16", r.GetTotal())
	}
	qaurSameOperands(t, "the item's dice", qaurOperands(r), []qaurOperand{
		{scope: qaurItem, kind: qaurNumber, key: "golf", value: 4},
		{scope: qaurItem, kind: qaurNumber, key: "hotel", value: 6},
	})
	plain := qaurOne(t, used.GetRolls(), "zulu", "0 - 1d6")
	if len(plain.GetOperands()) != 0 {
		t.Errorf("an expression reading nothing lists %v", plain.GetOperands())
	}
	if !slices.Equal(plain.GetSides(), []int32{6}) ||
		!slices.Equal(plain.GetResults(), []int32{4}) {
		t.Errorf("results %v sides %v, want [4] [6]", plain.GetResults(),
			plain.GetSides())
	}
	// oscar's roll, 55, is under the 56 it is compared with: no change.
	if got := qaurRollsOf(used.GetRolls(), "oscar", fromItem); len(got) != 0 {
		t.Errorf("a branch not taken records %v", got)
	}
}

// VTT-1242 VTT-1243 VTT-1238
func TestQAURComparedHoldsOneRollForEachTargetAndRollsHoldsNone(t *testing.T) {
	used := qaurUse(t, "sierra", "", []string{"zulu", "oscar"},
		map[int][]int{20: {15, 9}, 4: {2, 3}, 6: {5}})
	const vs = "@target.bravo + 1d4"
	if len(used.GetCompared()) != 2 {
		t.Fatalf("want one compared roll for each target, got %v",
			used.GetCompared())
	}
	for _, want := range []struct {
		target string
		die    int32
		bravo  int32
	}{{"zulu", 2, 14}, {"oscar", 3, 25}} {
		c := qaurOne(t, used.GetCompared(), want.target, vs)
		if c.GetTotal() != want.bravo+want.die {
			t.Errorf("%s: compared total %d, want %d", want.target, c.GetTotal(),
				want.bravo+want.die)
		}
		if !slices.Equal(c.GetResults(), []int32{want.die}) ||
			!slices.Equal(c.GetSides(), []int32{4}) {
			t.Errorf("%s: compared results %v sides %v", want.target,
				c.GetResults(), c.GetSides())
		}
		qaurSameOperands(t, want.target, qaurOperands(c), []qaurOperand{
			{scope: qaurTarget, kind: qaurNumber, key: "bravo", value: want.bravo},
		})
	}
	for _, r := range used.GetRolls() {
		if r.GetExpression() == vs {
			t.Errorf("rolls holds the compared expression: %v", r)
		}
	}
	// zulu: 18 against 16 is a yes, one change; oscar: 12 against 28 is a no.
	if len(used.GetRolls()) != 3 {
		t.Errorf("want two resolution rolls and one change, got %v",
			used.GetRolls())
	}
	qaurOne(t, used.GetRolls(), "zulu", "1d20 + @caster.alfa")
	qaurOne(t, used.GetRolls(), "oscar", "1d20 + @caster.alfa")
	qaurOne(t, used.GetRolls(), "zulu", "0 - 1d6")
}

// VTT-1242 VTT-1243
func TestQAURAComparedExpressionWithNoDiceIsRecordedToo(t *testing.T) {
	used := qaurUse(t, "victor", "", []string{"zulu", "oscar"},
		map[int][]int{20: {15, 9}, 6: {5}})
	if len(used.GetCompared()) != 2 {
		t.Fatalf("want one compared roll for each target, got %v",
			used.GetCompared())
	}
	for target, bravo := range map[string]int32{"zulu": 14, "oscar": 25} {
		c := qaurOne(t, used.GetCompared(), target, "@target.bravo")
		if c.GetTotal() != bravo {
			t.Errorf("%s: compared total %d, want %d", target, c.GetTotal(), bravo)
		}
		if len(c.GetResults()) != 0 || len(c.GetSides()) != 0 {
			t.Errorf("%s: a compared roll of no dice holds %v, %v", target,
				c.GetResults(), c.GetSides())
		}
		qaurSameOperands(t, target, qaurOperands(c), []qaurOperand{
			{scope: qaurTarget, kind: qaurNumber, key: "bravo", value: bravo},
		})
	}
	for _, r := range used.GetRolls() {
		if r.GetExpression() == "@target.bravo" {
			t.Errorf("rolls holds the compared expression: %v", r)
		}
	}
	if len(used.GetRolls()) != 3 {
		t.Errorf("want two resolution rolls and one change, got %v",
			used.GetRolls())
	}
}

// VTT-1241 VTT-1240
func TestQAURADerivedReadCarriesItsPartsAsTheChangesSoFarLeftThem(t *testing.T) {
	used := qaurUse(t, "whiskey", "", []string{"zulu"},
		map[int][]int{20: {15}})
	// yankee: charlie 6, echo 7, and tango and uniform held, 4 and 2.
	roll := qaurOne(t, used.GetRolls(), "zulu",
		"1d20 + @caster.delta + @caster.alfa")
	qaurSameOperands(t, "the user's derived value", qaurOperands(roll),
		[]qaurOperand{
			{scope: qaurCaster, kind: qaurNumber, key: "delta", value: 19,
				parts: []qaurPart{{"Kilo", 6}, {"Lima", 7}, {"Mike", 6}}},
			{scope: qaurCaster, kind: qaurNumber, key: "alfa", value: 3},
		})
	if roll.GetTotal() != 15+19+3 {
		t.Errorf("roll total %d, want 37", roll.GetTotal())
	}
	// zulu: charlie 2, echo 29, tango held, 4: 35 before the use changes echo.
	vs := qaurOne(t, used.GetCompared(), "zulu", "@target.delta")
	qaurSameOperands(t, "the target's derived value, compared",
		qaurOperands(vs), []qaurOperand{
			{scope: qaurTarget, kind: qaurNumber, key: "delta", value: 35,
				parts: []qaurPart{{"Kilo", 2}, {"Lima", 29}, {"Mike", 4}}},
		})
	// 37 against 35 is a yes: echo falls by 2 before the second change reads.
	moved := qaurOne(t, used.GetRolls(), "zulu", "@target.delta")
	qaurSameOperands(t, "the target's derived value after the first change",
		qaurOperands(moved), []qaurOperand{
			{scope: qaurTarget, kind: qaurNumber, key: "delta", value: 33,
				parts: []qaurPart{{"Kilo", 2}, {"Lima", 27}, {"Mike", 4}}},
		})
	if moved.GetTotal() != 33 {
		t.Errorf("the second change's total %d, want 33", moved.GetTotal())
	}
}

// VTT-1244
func TestQAURTheSummaryNamesAbilityTargetBranchAndRollAndNoComparedTotal(
	t *testing.T,
) {
	used := qaurUse(t, "sierra", "", []string{"zulu", "oscar"},
		map[int][]int{20: {15, 9}, 4: {2, 3}, 6: {5}})
	summary := used.GetOutcomeSummary()
	for _, target := range []string{"zulu", "oscar"} {
		if !strings.Contains(summary, target) {
			t.Errorf("the summary %q does not name target %q", summary, target)
		}
	}
	if !strings.Contains(summary, "sierra") && !strings.Contains(summary, "Sierra") {
		t.Errorf("the summary %q does not name the ability", summary)
	}
	for _, part := range []string{"yes", "no", "rolled 18", "rolled 12"} {
		if !strings.Contains(summary, part) {
			t.Errorf("the summary %q lacks %q", summary, part)
		}
	}
	// The compared totals are 16 and 28; bravo is 14 and 25; the dice 2 and 3.
	for _, compared := range []string{"16", "28", "14", "25", "vs"} {
		if strings.Contains(summary, compared) {
			t.Errorf("the summary %q holds %q of what was compared", summary,
				compared)
		}
	}
}

// VTT-1244
func TestQAURTheSummaryOfOneTargetIsTheRuledLine(t *testing.T) {
	used := qaurUse(t, "victor", "", []string{"oscar"},
		map[int][]int{20: {9}})
	got := used.GetOutcomeSummary()
	var allowed []string
	for _, ability := range []string{"victor", "Victor"} {
		for _, target := range []string{"oscar", "Name of oscar"} {
			allowed = append(allowed, ability+" on "+target+": no, rolled 12")
		}
	}
	if !slices.Contains(allowed, got) {
		t.Errorf("the summary is %q, want one of %q", got, allowed)
	}
}

// VTT-1245
func TestQAURAUseThroughAnItemNamesTheReferenceAndItsEntry(t *testing.T) {
	// Entry uniform holds golf 2 and hotel 12: two dice of size 12.
	used := qaurUse(t, "romeo", "r-two", []string{"zulu"},
		map[int][]int{20: {15}, 12: {11, 10}, 6: {4}})
	if used.GetReferenceId() != "r-two" || used.GetEntryId() != "uniform" {
		t.Errorf("reference %q entry %q, want r-two and uniform",
			used.GetReferenceId(), used.GetEntryId())
	}
	other := qaurUse(t, "romeo", "r-one", []string{"zulu"},
		map[int][]int{20: {15}, 6: {5, 3, 6, 2, 4}})
	if other.GetReferenceId() != "r-one" || other.GetEntryId() != "tango" {
		t.Errorf("reference %q entry %q, want r-one and tango",
			other.GetReferenceId(), other.GetEntryId())
	}
}

// VTT-1245
func TestQAURAUseThatDrawsNoItemNamesNeitherReferenceNorEntry(t *testing.T) {
	used := qaurUse(t, "sierra", "", []string{"zulu"},
		map[int][]int{20: {15}, 4: {2}, 6: {5}})
	if used.GetReferenceId() != "" || used.GetEntryId() != "" {
		t.Errorf("reference %q entry %q, want neither", used.GetReferenceId(),
			used.GetEntryId())
	}
}

// The ticket, with no id: "a use that is refused appends nothing, so it
// records nothing."
func TestQAURARefusedUseAnswersNoEvents(t *testing.T) {
	cmd := &vttv1.UseAbility{
		ActorId: "yankee", AbilityId: "sierra", TargetIds: []string{"nobody"},
	}
	roller := &qaurDice{t: t, bySize: map[int][]int{}}
	batch, err := rules.Resolve(qaurRuleset(t), qaurState(), cmd, roller)
	if err == nil {
		t.Fatal("a use on a target the state does not hold is not refused")
	}
	if len(batch) != 0 {
		t.Errorf("a refused use answers %d events", len(batch))
	}
}
