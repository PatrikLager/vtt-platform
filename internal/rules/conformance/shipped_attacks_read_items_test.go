package conformance_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1519 VTT-1144
const itemRuleset = "dnd45e-minimal"

type rollRecorder struct{ rolls [][2]int }

func (r *rollRecorder) Roll(n, sides int) ([]int, int) {
	r.rolls = append(r.rolls, [2]int{n, sides})
	return make([]int, n), 0
}

const probeID = "probe"

func probed(rs *rules.Ruleset, cp *rules.CompiledPower, roll *rules.Expr, item map[string]int, rec *rollRecorder) (int, error) {
	only := &rules.Ruleset{Properties: rs.Properties, Forms: rs.Forms, Places: rs.Places,
		Conditions: rs.Conditions,
		Catalogue:  map[string]*rules.Entry{probeID: {ID: probeID, Form: cp.Item.Form, Values: item}},
		Compiled: map[string]*rules.CompiledPower{probeID: {ID: probeID, Name: probeID,
			Usage: rules.Usage{AtWill: true}, Targeting: rules.Targeting{MaxTargets: 1}, Item: cp.Item,
			Procedure: []rules.Step{rules.RollStep{Roll: roll, As: probeID}}}},
	}
	actor := &vttv1.Actor{ActorId: probeID, Name: probeID, Attributes: map[string]int32{},
		Resources:  map[string]*vttv1.Resource{},
		References: map[string]*vttv1.Reference{probeID: {EntryId: probeID, Place: cp.Item.Place}}}
	for _, p := range rs.Properties {
		if p.Type == rules.PropertyResource {
			actor.Resources[p.Key] = &vttv1.Resource{}
		} else {
			actor.Attributes[p.Key] = 0
		}
	}
	st := engine.NewState()
	st.Scenes[probeID] = engine.Scene{ID: probeID, Name: probeID, GridWidth: 1, GridHeight: 1}
	st.Actors[probeID] = actor
	st.Tokens[probeID] = engine.Token{ID: probeID, SceneID: probeID, ActorID: probeID}
	envs, err := rules.Resolve(only, st, &vttv1.UseAbility{ActorId: probeID, AbilityId: probeID,
		TargetIds: []string{probeID}, ReferenceId: probeID}, rec)
	if err != nil {
		return 0, err
	}
	return int(envs[0].GetAbilityUsed().GetRolls()[0].GetTotal()), nil
}

func formOf(rs *rules.Ruleset, key string) *rules.Form {
	for i := range rs.Forms {
		if rs.Forms[i].Key == key {
			return &rs.Forms[i]
		}
	}
	return nil
}

func itemValues(form *rules.Form, value func(i int) int) map[string]int {
	out := map[string]int{}
	for i, k := range form.Properties {
		out[k] = value(i)
	}
	return out
}

// Keep each probe distinct, and every count within the grammar's dice bound.
func probe(i int) int { return 37 + 6*i }

func probedKey(form *rules.Form, v int) string {
	for i, k := range form.Properties {
		if probe(i) == v {
			return k
		}
	}
	return ""
}

type itemRoles struct{ bonus, count, sides, reach string }

func (r itemRoles) agree(o itemRoles) bool {
	if r.count == "" || o.count == "" {
		r.count, r.sides, o.count, o.sides = "", "", "", ""
	}
	return r == o
}

func (r itemRoles) String() string {
	return fmt.Sprintf("bonus %q, die count %q, die sides %q, reach %q", r.bonus, r.count, r.sides, r.reach)
}

func walkSteps(steps []rules.Step, visit func(rules.Step)) {
	for _, s := range steps {
		visit(s)
		if each, ok := s.(rules.EachStep); ok {
			walkSteps(each.Steps, visit)
		}
		if call, ok := s.(rules.CallStep); ok {
			walkSteps(call.Steps, visit)
		}
		if branch, ok := s.(rules.BranchStep); ok {
			for _, arm := range branch.Arms {
				walkSteps(arm.Steps, visit)
			}
		}
	}
}

func rollsOf(cp *rules.CompiledPower) (attack, damage []rules.RollStep) {
	stated := map[string]bool{}
	walkSteps(cp.Procedure, func(s rules.Step) {
		if o, ok := s.(rules.OutcomeStep); ok {
			stated[o.From] = true
		}
	})
	walkSteps(cp.Procedure, func(s rules.Step) {
		r, ok := s.(rules.RollStep)
		if ok && stated[r.As] {
			attack = append(attack, r)
		} else if ok {
			damage = append(damage, r)
		}
	})
	return attack, damage
}

func withRolls(steps []rules.Step, edit func(rules.RollStep) rules.RollStep) []rules.Step {
	out := make([]rules.Step, len(steps))
	for i, s := range steps {
		out[i] = s
		if r, ok := s.(rules.RollStep); ok {
			out[i] = edit(r)
		}
		if each, ok := s.(rules.EachStep); ok {
			each.Steps = withRolls(each.Steps, edit)
			out[i] = each
		}
		if call, ok := s.(rules.CallStep); ok {
			call.Steps = withRolls(call.Steps, edit)
			out[i] = call
		}
		if branch, ok := s.(rules.BranchStep); ok {
			branch.Arms = slices.Clone(branch.Arms)
			for j := range branch.Arms {
				branch.Arms[j].Steps = withRolls(branch.Arms[j].Steps, edit)
			}
			out[i] = branch
		}
	}
	return out
}

func rollFaults(rs *rules.Ruleset, cp *rules.CompiledPower, roll *rules.Expr, form *rules.Form) ([]string, string) {
	id := cp.ID
	eval := func(item map[string]int) (int, error) {
		return probed(rs, cp, roll, item, &rollRecorder{})
	}
	own, err := eval(itemValues(form, func(int) int { return 0 }))
	if err != nil {
		return []string{fmt.Sprintf("ability %q: the roll %q cannot be evaluated: %v", id, roll, err)}, ""
	}
	var faults []string
	if own != 0 {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q adds %d of its own", id, roll, own))
	}
	probed, _ := eval(itemValues(form, probe))
	key := probedKey(form, probed-own)
	if probed == own {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q reads none of its item's values", id, roll))
	} else if key == "" {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q adds no one value of its item", id, roll))
	}
	return faults, key
}

func harms(cp *rules.CompiledPower) bool {
	found := false
	walkSteps(cp.Procedure, func(s rules.Step) {
		e, ok := s.(rules.EffectStep)
		found = found || (ok && e.Effect == rules.EffectResourceChange)
	})
	return found
}

func damageFaults(rs *rules.Ruleset, cp *rules.CompiledPower, damage []rules.RollStep, form *rules.Form) ([]string, string, string) {
	id := cp.ID
	item := itemValues(form, probe)
	var faults []string
	counts, sides := map[string]bool{}, map[string]bool{}
	for _, roll := range damage {
		rec := &rollRecorder{}
		if _, err := probed(rs, cp, roll.Roll, item, rec); err != nil {
			faults = append(faults, fmt.Sprintf("ability %q: %q cannot be evaluated: %v", id, roll.Roll, err))
			continue
		}
		if len(rec.rolls) == 0 {
			faults = append(faults, fmt.Sprintf("ability %q: %q rolls no die of its item", id, roll.Roll))
		}
		for _, r := range rec.rolls {
			n, d := probedKey(form, r[0]), probedKey(form, r[1])
			if n == "" || d == "" {
				faults = append(faults, fmt.Sprintf("ability %q: %q rolls %dd%d, not its item's dice", id, roll.Roll, r[0], r[1]))
				continue
			}
			counts[n], sides[d] = true, true
		}
	}
	if len(damage) == 0 && harms(cp) {
		faults = append(faults, fmt.Sprintf("ability %q: rolls no damage of its item", id))
	}
	if len(counts) > 1 || len(sides) > 1 {
		faults = append(faults, fmt.Sprintf("ability %q: rolls its dice by the counts %v and the sides %v of its item",
			id, slices.Sorted(maps.Keys(counts)), slices.Sorted(maps.Keys(sides))))
	}
	one := func(m map[string]bool) string {
		if len(m) == 1 {
			return slices.Collect(maps.Keys(m))[0]
		}
		return ""
	}
	return faults, one(counts), one(sides)
}

func reachFaults(id string, cp *rules.CompiledPower, form *rules.Form) []string {
	t := cp.Targeting
	if t.RangeFrom == "" || t.Range != 0 {
		return []string{fmt.Sprintf("ability %q: reaches %d of its own, not its item's", id, t.Range)}
	}
	if !slices.Contains(form.Properties, t.RangeFrom) {
		return []string{fmt.Sprintf("ability %q: reaches by %q, which form %q does not list", id, t.RangeFrom, form.Key)}
	}
	return nil
}

func roleFaults(id string, r itemRoles) []string {
	var faults []string
	seen := map[string]string{}
	for _, role := range []struct{ name, key string }{
		{"bonus", r.bonus}, {"die count", r.count}, {"die sides", r.sides}, {"reach", r.reach},
	} {
		if role.key == "" {
			continue
		}
		if other, ok := seen[role.key]; ok {
			faults = append(faults, fmt.Sprintf("ability %q: reads its item's %q for both its %s and its %s", id, role.key, other, role.name))
		}
		seen[role.key] = role.name
	}
	return faults
}

// Keep an attack meaning an ability whose outcome states a roll (VTT-1519).
func attackFaults(rs *rules.Ruleset, compiled map[string]*rules.CompiledPower) []string {
	var faults []string
	attacks := 0
	type held struct {
		id    string
		roles itemRoles
	}
	byForm := map[string]held{}
	for _, id := range slices.Sorted(maps.Keys(compiled)) {
		cp := compiled[id]
		attack, damage := rollsOf(cp)
		if len(attack) == 0 {
			if cp.Item != nil || cp.Targeting.RangeFrom != "" {
				faults = append(faults, fmt.Sprintf("ability %q attacks nothing and draws an item", id))
			}
			continue
		}
		attacks++
		if cp.Item == nil {
			faults = append(faults, fmt.Sprintf("ability %q attacks and names no item", id))
			continue
		}
		form := formOf(rs, cp.Item.Form)
		if form == nil {
			faults = append(faults, fmt.Sprintf("ability %q draws form %q, which the ruleset does not declare", id, cp.Item.Form))
			continue
		}
		rf, bonus := rollFaults(rs, cp, attack[0].Roll, form)
		df, count, sides := damageFaults(rs, cp, damage, form)
		reach := reachFaults(id, cp, form)
		faults = append(append(append(faults, rf...), df...), reach...)
		roles := itemRoles{bonus: bonus, count: count, sides: sides}
		if len(reach) == 0 {
			roles.reach = cp.Targeting.RangeFrom
		}
		faults = append(faults, roleFaults(id, roles)...)
		if first, ok := byForm[form.Key]; !ok || first.roles.count == "" && first.roles.agree(roles) {
			byForm[form.Key] = held{id, roles}
		} else if !first.roles.agree(roles) {
			faults = append(faults, fmt.Sprintf("ability %q reads its %q as %v, and ability %q of the same form as %v",
				id, form.Key, roles, first.id, first.roles))
		}
	}
	if attacks == 0 {
		faults = append(faults, "no ability attacks")
	}
	return faults
}

func loadItemRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(filepath.Join("..", "..", "..", "rulesets", itemRuleset))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func firstAttack(t *testing.T, rs *rules.Ruleset) string {
	t.Helper()
	for _, id := range slices.Sorted(maps.Keys(rs.Compiled)) {
		if attack, _ := rollsOf(rs.Compiled[id]); len(attack) > 0 {
			return id
		}
	}
	t.Fatal("no ability attacks")
	return ""
}

func mustParse(t *testing.T, s string) *rules.Expr {
	t.Helper()
	e, err := rules.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func wantFault(t *testing.T, faults []string, want string) {
	t.Helper()
	for _, f := range faults {
		if strings.Contains(f, want) {
			return
		}
	}
	t.Errorf("no fault holds %q; faults: %q", want, faults)
}

// VTT-1519
func TestEveryShippedAttackNamesItsItemAndReadsItsBonusDiceAndReachFromIt(t *testing.T) {
	rs := loadItemRuleset(t)
	for _, f := range attackFaults(rs, rs.Compiled) {
		t.Error(f)
	}
}

// VTT-1519
func TestTheAttackCheckSeesANumberWhereTheItemHasTheValue(t *testing.T) {
	rs := loadItemRuleset(t)
	id := firstAttack(t, rs)
	with := func(edit func(cp *rules.CompiledPower)) []string {
		cp := *rs.Compiled[id]
		edit(&cp)
		compiled := maps.Clone(rs.Compiled)
		compiled[id] = &cp
		return attackFaults(rs, compiled)
	}
	attack, _ := rollsOf(rs.Compiled[id])
	rolled := func(t *testing.T, cp *rules.CompiledPower, attacking bool, src func(was string) string) {
		t.Helper()
		edited := 0
		cp.Procedure = withRolls(cp.Procedure, func(r rules.RollStep) rules.RollStep {
			if (r.As == attack[0].As) == attacking {
				r.Roll = mustParse(t, src(r.Roll.String()))
				edited++
			}
			return r
		})
		if edited == 0 {
			t.Fatalf("ability %q holds no such roll", id)
		}
	}
	to := func(src string) func(string) string { return func(string) string { return src } }
	t.Run("a bonus of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			rolled(t, cp, true, func(was string) string { return was + " + (3)" })
		}), "adds 3 of its own")
	})
	t.Run("a roll that reads no item", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { rolled(t, cp, true, to("1d20")) }),
			"reads none of its item's values")
	})
	t.Run("dice of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { rolled(t, cp, false, to("1d8")) }),
			"rolls 1d8, not its item's dice")
	})
	t.Run("damage with no die", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { rolled(t, cp, false, to("5")) }),
			"rolls no die of its item")
	})
	t.Run("no damage rolled", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Procedure = []rules.Step{attack[0], rules.OutcomeStep{From: attack[0].As},
				rules.EffectStep{Effect: rules.EffectResourceChange}}
		}), "rolls no damage of its item")
	})
	t.Run("a reach of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Targeting = rules.Targeting{Range: 1, MaxTargets: cp.Targeting.MaxTargets}
		}), "reaches 1 of its own")
	})
	form := formOf(rs, rs.Compiled[id].Item.Form)
	_, damage := rollsOf(rs.Compiled[id])
	_, bonus := rollFaults(rs, rs.Compiled[id], attack[0].Roll, form)
	_, count, sides := damageFaults(rs, rs.Compiled[id], damage, form)
	if bonus == "" || count == "" || sides == "" {
		t.Fatalf("ability %q reads no one key for its bonus %q, die count %q or die sides %q", id, bonus, count, sides)
	}
	t.Run("the die count and the die sides swapped", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			rolled(t, cp, false, to(fmt.Sprintf("(@item.%s)d(@item.%s)", sides, count)))
		}), "of the same form as")
	})
	t.Run("the reach read from the bonus's key", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Targeting = rules.Targeting{RangeFrom: bonus, MaxTargets: cp.Targeting.MaxTargets}
		}), "for both its bonus and its reach")
	})
	t.Run("the bonus read from the die sides' key", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			rolled(t, cp, true, to(fmt.Sprintf("1d20 + (@item.%s)", sides)))
		}), "for both its bonus and its die sides")
	})
	t.Run("no item", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { cp.Item = nil }), "attacks and names no item")
	})
	t.Run("an item on an ability that attacks nothing", func(t *testing.T) {
		compiled := maps.Clone(rs.Compiled)
		for _, other := range slices.Sorted(maps.Keys(rs.Compiled)) {
			if rolls, _ := rollsOf(rs.Compiled[other]); len(rolls) == 0 {
				cp := *rs.Compiled[other]
				cp.Item = rs.Compiled[id].Item
				compiled[other] = &cp
				wantFault(t, attackFaults(rs, compiled), fmt.Sprintf("ability %q attacks nothing and draws an item", other))
				return
			}
		}
		t.Fatal("every ability attacks")
	})
	t.Run("control: the copy unchanged", func(t *testing.T) {
		for _, f := range with(func(*rules.CompiledPower) {}) {
			t.Error(f)
		}
	})
}
