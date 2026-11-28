package conformance_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1143 VTT-1144
const itemRuleset = "dnd45e-minimal"

type rollRecorder struct{ rolls [][2]int }

func (r *rollRecorder) Roll(n, sides int) ([]int, int) {
	r.rolls = append(r.rolls, [2]int{n, sides})
	return make([]int, n), 0
}

func zeroActor(rs *rules.Ruleset) rules.EvalContext {
	ctx := rules.EvalContext{Attrs: map[string]int{}, Resources: map[string]int{}}
	for _, p := range rs.Properties {
		if p.Type == rules.PropertyResource {
			ctx.Resources[p.Key] = 0
		} else {
			ctx.Attrs[p.Key] = 0
		}
	}
	return ctx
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

func (r itemRoles) String() string {
	return fmt.Sprintf("bonus %q, die count %q, die sides %q, reach %q", r.bonus, r.count, r.sides, r.reach)
}

func rollFaults(rs *rules.Ruleset, id string, cp *rules.CompiledPower, form *rules.Form) ([]string, string) {
	zero := zeroActor(rs)
	eval := func(item map[string]int) (int, error) {
		return rules.EvalScoped(cp.Resolution.Roll, zero, zero, item, &rollRecorder{})
	}
	own, err := eval(itemValues(form, func(int) int { return 0 }))
	if err != nil {
		return []string{fmt.Sprintf("ability %q: the roll %q cannot be evaluated: %v", id, cp.Resolution.RollSrc, err)}, ""
	}
	var faults []string
	if own != 0 {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q adds %d of its own", id, cp.Resolution.RollSrc, own))
	}
	probed, _ := eval(itemValues(form, probe))
	key := probedKey(form, probed-own)
	if probed == own {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q reads none of its item's values", id, cp.Resolution.RollSrc))
	} else if key == "" {
		faults = append(faults, fmt.Sprintf("ability %q: the roll %q adds no one value of its item", id, cp.Resolution.RollSrc))
	}
	return faults, key
}

func damageFaults(rs *rules.Ruleset, id string, cp *rules.CompiledPower, form *rules.Form) ([]string, string, string) {
	zero := zeroActor(rs)
	item := itemValues(form, probe)
	var faults []string
	counts, sides := map[string]bool{}, map[string]bool{}
	hitRolls := 0
	for b, outcomes := range cp.BranchOutcomes {
		for _, o := range outcomes {
			if o.ResourceChange == nil {
				continue
			}
			rec := &rollRecorder{}
			if _, err := rules.EvalScoped(o.ResourceChange.DeltaExpr, zero, zero, item, rec); err != nil {
				faults = append(faults, fmt.Sprintf("ability %q: %q cannot be evaluated: %v", id, o.ResourceChange.DeltaExprSrc, err))
				continue
			}
			if len(rec.rolls) == 0 {
				faults = append(faults, fmt.Sprintf("ability %q: %q rolls no die of its item", id, o.ResourceChange.DeltaExprSrc))
			}
			for _, r := range rec.rolls {
				n, d := probedKey(form, r[0]), probedKey(form, r[1])
				if n == "" || d == "" {
					faults = append(faults, fmt.Sprintf("ability %q: %q rolls %dd%d, not its item's dice", id, o.ResourceChange.DeltaExprSrc, r[0], r[1]))
					continue
				}
				counts[n], sides[d] = true, true
			}
			if b == 0 {
				hitRolls += len(rec.rolls)
			}
		}
	}
	if hitRolls == 0 {
		faults = append(faults, fmt.Sprintf("ability %q: its %q branch rolls no damage of its item", id, cp.Resolution.Branches[0]))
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

// Keep an attack meaning an ability with a resolution (VTT-1143).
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
		if cp.Resolution == nil {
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
		rf, bonus := rollFaults(rs, id, cp, form)
		df, count, sides := damageFaults(rs, id, cp, form)
		reach := reachFaults(id, cp, form)
		faults = append(append(append(faults, rf...), df...), reach...)
		roles := itemRoles{bonus: bonus, count: count, sides: sides}
		if len(reach) == 0 {
			roles.reach = cp.Targeting.RangeFrom
		}
		faults = append(faults, roleFaults(id, roles)...)
		if first, ok := byForm[form.Key]; !ok {
			byForm[form.Key] = held{id, roles}
		} else if first.roles != roles {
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
		if rs.Compiled[id].Resolution != nil {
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

// VTT-1143
func TestEveryShippedAttackNamesItsItemAndReadsItsBonusDiceAndReachFromIt(t *testing.T) {
	rs := loadItemRuleset(t)
	for _, f := range attackFaults(rs, rs.Compiled) {
		t.Error(f)
	}
}

// VTT-1143
func TestTheAttackCheckSeesANumberWhereTheItemHasTheValue(t *testing.T) {
	rs := loadItemRuleset(t)
	id := firstAttack(t, rs)
	with := func(edit func(cp *rules.CompiledPower)) []string {
		cp := *rs.Compiled[id]
		res := *cp.Resolution
		cp.Resolution = &res
		cp.BranchOutcomes = [2][]rules.Outcome{slices.Clone(cp.BranchOutcomes[0]), slices.Clone(cp.BranchOutcomes[1])}
		edit(&cp)
		compiled := maps.Clone(rs.Compiled)
		compiled[id] = &cp
		return attackFaults(rs, compiled)
	}
	damage := func(t *testing.T, cp *rules.CompiledPower, src string) {
		t.Helper()
		for i, o := range cp.BranchOutcomes[0] {
			if o.ResourceChange != nil {
				rc := *o.ResourceChange
				rc.DeltaExpr, rc.DeltaExprSrc = mustParse(t, src), src
				cp.BranchOutcomes[0][i].ResourceChange = &rc
				return
			}
		}
		t.Fatalf("ability %q changes no resource on a hit", id)
	}
	t.Run("a bonus of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Resolution.RollSrc += " + (3)"
			cp.Resolution.Roll = mustParse(t, cp.Resolution.RollSrc)
		}), "adds 3 of its own")
	})
	t.Run("a roll that reads no item", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Resolution.RollSrc = "1d20"
			cp.Resolution.Roll = mustParse(t, "1d20")
		}), "reads none of its item's values")
	})
	t.Run("dice of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { damage(t, cp, "0 - (1d8)") }), "rolls 1d8, not its item's dice")
	})
	t.Run("damage with no die", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { damage(t, cp, "0 - (5)") }), "rolls no die of its item")
	})
	t.Run("a reach of its own", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Targeting = rules.Targeting{Range: 1, MaxTargets: cp.Targeting.MaxTargets}
		}), "reaches 1 of its own")
	})
	form := formOf(rs, rs.Compiled[id].Item.Form)
	_, bonus := rollFaults(rs, id, rs.Compiled[id], form)
	_, count, sides := damageFaults(rs, id, rs.Compiled[id], form)
	if bonus == "" || count == "" || sides == "" {
		t.Fatalf("ability %q reads no one key for its bonus %q, die count %q or die sides %q", id, bonus, count, sides)
	}
	t.Run("the die count and the die sides swapped", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			damage(t, cp, fmt.Sprintf("0 - ((@item.%s)d(@item.%s))", sides, count))
		}), "of the same form as")
	})
	t.Run("the reach read from the bonus's key", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Targeting = rules.Targeting{RangeFrom: bonus, MaxTargets: cp.Targeting.MaxTargets}
		}), "for both its bonus and its reach")
	})
	t.Run("the bonus read from the die sides' key", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) {
			cp.Resolution.RollSrc = fmt.Sprintf("1d20 + (@item.%s)", sides)
			cp.Resolution.Roll = mustParse(t, cp.Resolution.RollSrc)
		}), "for both its bonus and its die sides")
	})
	t.Run("no item", func(t *testing.T) {
		wantFault(t, with(func(cp *rules.CompiledPower) { cp.Item = nil }), "attacks and names no item")
	})
	t.Run("an item on an ability that attacks nothing", func(t *testing.T) {
		compiled := maps.Clone(rs.Compiled)
		for _, other := range slices.Sorted(maps.Keys(rs.Compiled)) {
			if rs.Compiled[other].Resolution == nil {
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
