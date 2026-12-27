package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type qaduDice struct {
	vals []int
	next int
}

func (d *qaduDice) Roll(n, _ int) ([]int, int) {
	out := make([]int, n)
	total := 0
	for i := range out {
		v := d.vals[len(d.vals)-1]
		if d.next < len(d.vals) {
			v = d.vals[d.next]
		}
		d.next++
		out[i] = v
		total += v
	}
	return out, total
}

const qaduWords = `"name":"n","description":"d"`

func qaduNum(key string) string {
	return fmt.Sprintf(`{"key":%q,"type":"number",%s}`, key, qaduWords)
}

func qaduRes(key string, thresholds ...string) string {
	return fmt.Sprintf(`{"key":%q,"type":"resource",%s,"thresholds":[%s]}`,
		key, qaduWords, strings.Join(thresholds, ","))
}

func qaduResMax(key, maxExpr string) string {
	return fmt.Sprintf(`{"key":%q,"type":"resource",%s,"default_max_expr":%q}`,
		key, qaduWords, maxExpr)
}

func qaduThr(when, cond string, remove bool) string {
	return fmt.Sprintf(
		`{"when":%q,"apply_condition":%q,"remove_when_false":%t}`,
		when, cond, remove)
}

func qaduDer(key string, parts ...string) string {
	ps := make([]string, len(parts))
	for i, p := range parts {
		ps[i] = fmt.Sprintf(`{"name":"p%d","expression":%q}`, i, p)
	}
	return fmt.Sprintf(`{"key":%q,"type":"derived",%s,"parts":[%s]}`,
		key, qaduWords, strings.Join(ps, ","))
}

func qaduManifest(props []string) string {
	all := append([]string{qaduNum("quebec")}, props...)
	form := `{"key":"zulu",` + qaduWords + `,"properties":["quebec"]}`
	places := []string{
		`{"key":"mike",` + qaduWords + `,"forms":["zulu"]}`,
		`{"key":"oscar",` + qaduWords + `,"forms":["zulu"]}`,
		`{"key":"november",` + qaduWords + `,"abilities":true}`,
	}
	return `{"id":"qadu","name":"QADU","format_version":"3","version":"1",` +
		`"properties":[` + strings.Join(all, ",") + `],` +
		`"forms":[` + form + `],` +
		`"places":[` + strings.Join(places, ",") + `]}`
}

func qaduShiftAtom(id, key, branch string) string {
	consumes := `[]`
	if key != "null" {
		consumes = `["clash"]`
	}
	return `{"id":"` + id + `","params":[{"name":"res","kind":"resource"},` +
		`{"name":"amount","kind":"expr"}],"provides":[],"consumes":` + consumes +
		`,"contributes":[{"kind":"outcome","key":` + key + `,"branch":"` + branch +
		`","effects":[{"resource_change":{"resource":"{res}",` +
		`"delta_expr":"{amount}"}}]}]}`
}

func qaduAtoms() map[string]string {
	return map[string]string{
		"aim-near": `{"id":"aim-near","params":[],"provides":[],"consumes":[],` +
			`"contributes":[{"kind":"targeting","range":5,"max_targets":2}]}`,
		"clash-expr": `{"id":"clash-expr","params":[{"name":"roll","kind":"expr"},` +
			`{"name":"vs","kind":"expr"}],"provides":["clash"],"consumes":[],` +
			`"contributes":[{"kind":"resolution","key":"clash","roll":"{roll}",` +
			`"vs":"{vs}","branches":["over","under"]}]}`,
		"clash-named": `{"id":"clash-named","params":[` +
			`{"name":"stat","kind":"number"},{"name":"guard","kind":"number"}],` +
			`"provides":["clash"],"consumes":[],"contributes":[{"kind":"resolution",` +
			`"key":"clash","roll":"1d20 + @caster.{stat}",` +
			`"vs":"@target.{guard}","branches":["over","under"]}]}`,
		"shift-over":       qaduShiftAtom("shift-over", `"clash"`, "over"),
		"shift-over-two":   qaduShiftAtom("shift-over-two", `"clash"`, "over"),
		"shift-always":     qaduShiftAtom("shift-always", "null", "always"),
		"shift-always-two": qaduShiftAtom("shift-always-two", "null", "always"),
	}
}

const qaduAtWill = `"at_will"`

func qaduLimited(resource string, cost int) string {
	return fmt.Sprintf(`{"limited":{"resource":%q,"cost":%d}}`, resource, cost)
}

func qaduUse(atom string, bind ...string) string {
	pairs := make([]string, 0, len(bind)/2)
	for i := 0; i+1 < len(bind); i += 2 {
		pairs = append(pairs, fmt.Sprintf(`%q:%q`, bind[i], bind[i+1]))
	}
	return fmt.Sprintf(`{"atom":%q,"bind":{%s}}`, atom, strings.Join(pairs, ","))
}

func qaduClash(roll, vs string) string {
	return qaduUse("clash-expr", "roll", roll, "vs", vs)
}

func qaduShift(atom, res, amount string) string {
	return qaduUse(atom, "res", res, "amount", amount)
}

func qaduAbility(id, usage string, compose ...string) string {
	all := append([]string{qaduUse("aim-near")}, compose...)
	return fmt.Sprintf(`{"id":%q,"name":"n","usage":%s,"compose":[%s]}`,
		id, usage, strings.Join(all, ","))
}

func qaduWrite(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func qaduTryLoad(
	t *testing.T, props []string, abilities ...string,
) (*rules.Ruleset, error) {
	t.Helper()
	dir := t.TempDir()
	qaduWrite(t, dir, "ruleset.json", qaduManifest(props))
	qaduWrite(t, dir, "guide.md", "guide\n")
	for id, body := range qaduAtoms() {
		qaduWrite(t, dir, "atoms/"+id+".json", body)
	}
	for _, id := range []string{"hotel", "juliett"} {
		qaduWrite(t, dir, "conditions/"+id+".json",
			`{"id":"`+id+`",`+qaduWords+`}`)
	}
	entries := map[string]int{"echo": 6, "foxtrot": 2}
	for id, v := range entries {
		qaduWrite(t, dir, "catalogue/"+id+".json", fmt.Sprintf(
			`{"id":%q,%s,"form":"zulu","values":{"quebec":%d}}`, id, qaduWords, v))
	}
	for i, body := range abilities {
		qaduWrite(t, dir, fmt.Sprintf("abilities/a%d.json", i), body)
	}
	return rules.Load(dir)
}

func qaduLoad(
	t *testing.T, props []string, abilities ...string,
) *rules.Ruleset {
	t.Helper()
	rs, err := qaduTryLoad(t, props, abilities...)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

type qaduSheet struct {
	attrs map[string]int32
	res   map[string][2]int32
	refs  map[string][2]string
}

func qaduActor(id string, s qaduSheet) *vttv1.Actor {
	a := &vttv1.Actor{
		ActorId:    id,
		Name:       id,
		Attributes: map[string]int32{},
		Resources:  map[string]*vttv1.Resource{},
		References: map[string]*vttv1.Reference{},
	}
	for k, v := range s.attrs {
		a.Attributes[k] = v
	}
	for k, v := range s.res {
		a.Resources[k] = &vttv1.Resource{Current: v[0], Max: v[1]}
	}
	for k, v := range s.refs {
		a.References[k] = &vttv1.Reference{EntryId: v[0], Place: v[1]}
	}
	return a
}

func qaduState(actors ...*vttv1.Actor) *engine.State {
	st := engine.NewState()
	st.Scenes["s"] = engine.Scene{ID: "s", GridWidth: 10, GridHeight: 10}
	for i, a := range actors {
		st.Actors[a.ActorId] = a
		st.Tokens["t-"+a.ActorId] = engine.Token{
			ID: "t-" + a.ActorId, SceneID: "s", ActorID: a.ActorId, X: int32(i),
		}
	}
	return st
}

func qaduCmd(ability string) *vttv1.UseAbility {
	return &vttv1.UseAbility{
		ActorId: "papa", AbilityId: ability, TargetIds: []string{"romeo"},
	}
}

func qaduDerivedHeld(rs *rules.Ruleset, st *engine.State) []string {
	var held []string
	for id, a := range st.Actors {
		for _, p := range rs.Properties {
			if p.Type != rules.PropertyDerived {
				continue
			}
			if _, ok := a.GetAttributes()[p.Key]; ok {
				held = append(held, id+"/"+p.Key)
			}
		}
	}
	sort.Strings(held)
	return held
}

func qaduFold(
	t *testing.T, st *engine.State, envs []*vttv1.Envelope,
) *engine.State {
	t.Helper()
	after := st.Snapshot()
	for i, env := range envs {
		if env.GetActorAdded() != nil {
			t.Errorf("envelope %d carries a whole actor", i)
		}
		if err := engine.Apply(after, env); err != nil {
			t.Fatalf("Apply envelope %d: %v", i, err)
		}
	}
	return after
}

func qaduResolve(
	t *testing.T, rs *rules.Ruleset, st *engine.State, ability string, dice ...int,
) []*vttv1.Envelope {
	t.Helper()
	if len(dice) == 0 {
		dice = []int{1}
	}
	before := qaduDerivedHeld(rs, st)
	envs, err := rules.Resolve(rs, st, qaduCmd(ability), &qaduDice{vals: dice})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(envs) == 0 || envs[0].GetAbilityUsed() == nil {
		t.Fatalf("the batch does not open with the use: %v", envs)
	}
	for i, env := range envs {
		c := env.GetResourceChanged()
		if c != nil && rs.Property(c.GetResource()).Type != rules.PropertyResource {
			t.Errorf("envelope %d changes %q, no resource", i, c.GetResource())
		}
	}
	after := qaduFold(t, st, envs)
	for _, s := range []*engine.State{st, after} {
		got := qaduDerivedHeld(rs, s)
		if strings.Join(got, ",") != strings.Join(before, ",") {
			t.Errorf("derived keys under attributes: got %v, want %v", got, before)
		}
	}
	return envs
}

func qaduRefused(
	t *testing.T, rs *rules.Ruleset, st *engine.State, ability string, dice ...int,
) string {
	t.Helper()
	if len(dice) == 0 {
		dice = []int{1}
	}
	envs, err := rules.Resolve(rs, st, qaduCmd(ability), &qaduDice{vals: dice})
	if err == nil {
		t.Fatalf("Resolve refused nothing and answered %d envelopes", len(envs))
	}
	if len(envs) != 0 {
		t.Errorf("a refused use answered %d envelopes", len(envs))
	}
	t.Logf("refusal: %s", err)
	return err.Error()
}

func qaduNames(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("refusal %q does not name %q", text, w)
		}
	}
}

func qaduOutcome(t *testing.T, envs []*vttv1.Envelope, result string, total int32) {
	t.Helper()
	outs := envs[0].GetAbilityUsed().GetOutcomes()
	if len(outs) != 1 {
		t.Fatalf("outcomes: got %d, want 1", len(outs))
	}
	if outs[0].GetResult() != result || outs[0].GetTotal() != total {
		t.Errorf("outcome: got %q at %d, want %q at %d",
			outs[0].GetResult(), outs[0].GetTotal(), result, total)
	}
}

func qaduRollTotals(t *testing.T, envs []*vttv1.Envelope, roll, vs int32) {
	t.Helper()
	used := envs[0].GetAbilityUsed()
	changes := 0
	for _, env := range envs {
		if env.GetResourceChanged() != nil {
			changes++
		}
	}
	if len(used.GetRolls()) != 1+changes || len(used.GetCompared()) != 1 {
		t.Fatalf("want a roll, one for each of %d changes, and one compared: %v",
			changes, used)
	}
	if got := used.GetRolls()[0].GetTotal(); got != roll {
		t.Errorf("roll total: got %d, want %d", got, roll)
	}
	if got := used.GetCompared()[0].GetTotal(); got != vs {
		t.Errorf("compared total: got %d, want %d", got, vs)
	}
}

func qaduChanges(
	envs []*vttv1.Envelope, actor, resource string,
) []*vttv1.ResourceChanged {
	var out []*vttv1.ResourceChanged
	for _, env := range envs {
		c := env.GetResourceChanged()
		if c != nil && c.GetActorId() == actor && c.GetResource() == resource {
			out = append(out, c)
		}
	}
	return out
}

func qaduChange(
	t *testing.T, envs []*vttv1.Envelope, actor, resource string, n int,
	delta, newValue int32,
) {
	t.Helper()
	cs := qaduChanges(envs, actor, resource)
	if len(cs) <= n {
		t.Fatalf("%s's %s changed %d times, want more than %d",
			actor, resource, len(cs), n)
	}
	if cs[n].GetDelta() != delta || cs[n].GetNewValue() != newValue {
		t.Errorf("%s's %s change %d: got %d to %d, want %d to %d", actor,
			resource, n, cs[n].GetDelta(), cs[n].GetNewValue(), delta, newValue)
	}
}

func qaduApplied(envs []*vttv1.Envelope, actor, cond string) int {
	n := 0
	for _, env := range envs {
		c := env.GetConditionApplied()
		if c != nil && c.GetActorId() == actor && c.GetConditionId() == cond {
			n++
		}
	}
	return n
}

func qaduRemoved(envs []*vttv1.Envelope, actor, cond string) int {
	n := 0
	for _, env := range envs {
		c := env.GetConditionRemoved()
		if c != nil && c.GetActorId() == actor && c.GetConditionId() == cond {
			n++
		}
	}
	return n
}

func qaduPlacedProps() []string {
	return []string{
		qaduNum("alfa"), qaduNum("bravo"), qaduRes("tango"),
		qaduDer("uniform", "@alfa", "@alfa"),
		qaduDer("victor", "@bravo", "sum(mike, quebec)"),
	}
}

func qaduPlacedState(
	refs map[string][2]string, extra map[string]int32,
) *engine.State {
	attrs := map[string]int32{"alfa": 0, "bravo": 10}
	for k, v := range extra {
		attrs[k] = v
	}
	return qaduState(
		qaduActor("papa", qaduSheet{attrs: map[string]int32{"alfa": 3, "bravo": 0}}),
		qaduActor("romeo", qaduSheet{
			attrs: attrs,
			res:   map[string][2]int32{"tango": {20, 20}},
			refs:  refs,
		}),
	)
}

// VTT-1184
func TestQADUOneRollIsDecidedByThePlaceTheReferenceSitsIn(t *testing.T) {
	rs := qaduLoad(t, qaduPlacedProps(), qaduAbility("golf", qaduAtWill,
		qaduClash("1d20 + @caster.alfa", "1d4 + @target.victor"),
		qaduShift("shift-over", "tango", "0 - 4")))

	t.Run("summed place", func(t *testing.T) {
		st := qaduPlacedState(map[string][2]string{"r1": {"echo", "mike"}}, nil)
		envs := qaduResolve(t, rs, st, "golf", 9, 1)
		qaduOutcome(t, envs, "under", 12)
		qaduRollTotals(t, envs, 12, 17)
		if n := len(qaduChanges(envs, "romeo", "tango")); n != 0 {
			t.Errorf("tango changed %d times on the lower branch", n)
		}
	})
	t.Run("other place", func(t *testing.T) {
		st := qaduPlacedState(map[string][2]string{"r1": {"echo", "oscar"}}, nil)
		envs := qaduResolve(t, rs, st, "golf", 9, 1)
		qaduOutcome(t, envs, "over", 12)
		qaduRollTotals(t, envs, 12, 11)
		qaduChange(t, envs, "romeo", "tango", 0, -4, 16)
	})
	t.Run("two entries in the summed place", func(t *testing.T) {
		st := qaduPlacedState(map[string][2]string{
			"r1": {"echo", "mike"}, "r2": {"foxtrot", "mike"},
		}, nil)
		envs := qaduResolve(t, rs, st, "golf", 9, 1)
		qaduOutcome(t, envs, "under", 12)
		qaduRollTotals(t, envs, 12, 19)
	})
	t.Run("no reference", func(t *testing.T) {
		envs := qaduResolve(t, rs, qaduPlacedState(nil, nil), "golf", 9, 1)
		qaduOutcome(t, envs, "over", 12)
		qaduRollTotals(t, envs, 12, 11)
	})
}

// VTT-1183
func TestQADUANumberParameterBoundToADerivedKeyReadsItsComputedValue(t *testing.T) {
	rs := qaduLoad(t, qaduPlacedProps(), qaduAbility("india", qaduAtWill,
		qaduUse("clash-named", "stat", "uniform", "guard", "victor")))

	st := qaduPlacedState(map[string][2]string{"r1": {"echo", "mike"}}, nil)
	qaduOutcome(t, qaduResolve(t, rs, st, "india", 9), "under", 15)

	st = qaduPlacedState(map[string][2]string{"r1": {"echo", "oscar"}}, nil)
	qaduOutcome(t, qaduResolve(t, rs, st, "india", 9), "over", 15)
}

// A number the sheet holds under a derived key is not read.
func TestQADUANumberHeldUnderADerivedKeyIsNotRead(t *testing.T) {
	rs := qaduLoad(t, qaduPlacedProps(), qaduAbility("golf", qaduAtWill,
		qaduClash("1d20 + @caster.alfa", "1d4 + @target.victor")))

	t.Run("held far below", func(t *testing.T) {
		st := qaduPlacedState(map[string][2]string{"r1": {"echo", "mike"}},
			map[string]int32{"victor": -50})
		if got := qaduDerivedHeld(rs, st); len(got) != 1 || got[0] != "romeo/victor" {
			t.Fatalf("the detector answered %v", got)
		}
		envs := qaduResolve(t, rs, st, "golf", 9, 1)
		qaduOutcome(t, envs, "under", 12)
		qaduRollTotals(t, envs, 12, 17)
		after := qaduFold(t, st, envs)
		if v := after.Actors["romeo"].GetAttributes()["victor"]; v != -50 {
			t.Errorf("the held number became %d", v)
		}
	})
	t.Run("held far above", func(t *testing.T) {
		st := qaduPlacedState(map[string][2]string{"r1": {"echo", "oscar"}},
			map[string]int32{"victor": 99})
		envs := qaduResolve(t, rs, st, "golf", 9, 1)
		qaduOutcome(t, envs, "over", 12)
		qaduRollTotals(t, envs, 12, 11)
	})
}

// VTT-1213
func TestQADUARollReadsAResourceAsTheCostLeftIt(t *testing.T) {
	clash := qaduClash("1d20 + @caster.whiskey", "@target.bravo")
	rs := qaduLoad(t, []string{
		qaduNum("bravo"), qaduRes("tango"), qaduDer("whiskey", "#tango"),
	},
		qaduAbility("golf", qaduLimited("tango", 3), clash),
		qaduAbility("india", qaduAtWill, clash))
	state := func() *engine.State {
		return qaduState(
			qaduActor("papa", qaduSheet{
				attrs: map[string]int32{"bravo": 0},
				res:   map[string][2]int32{"tango": {5, 10}},
			}),
			qaduActor("romeo", qaduSheet{
				attrs: map[string]int32{"bravo": 14},
				res:   map[string][2]int32{"tango": {9, 10}},
			}),
		)
	}

	envs := qaduResolve(t, rs, state(), "golf", 10)
	qaduChange(t, envs, "papa", "tango", 0, -3, 2)
	qaduOutcome(t, envs, "under", 12)

	qaduOutcome(t, qaduResolve(t, rs, state(), "india", 10), "over", 15)
}

// VTT-1213
func TestQADUAnOutcomeReadsAResourceAsAnEarlierOutcomeLeftIt(t *testing.T) {
	later := qaduShift("shift-always-two", "sierra", "0 - @target.whiskey")
	rs := qaduLoad(t, []string{
		qaduRes("tango"), qaduRes("sierra"), qaduDer("whiskey", "#tango"),
	},
		qaduAbility("golf", qaduAtWill,
			qaduShift("shift-always", "tango", "0 - 4"), later),
		qaduAbility("india", qaduAtWill, later))
	state := func() *engine.State {
		return qaduState(
			qaduActor("papa", qaduSheet{
				res: map[string][2]int32{"tango": {1, 20}, "sierra": {20, 20}},
			}),
			qaduActor("romeo", qaduSheet{
				res: map[string][2]int32{"tango": {9, 20}, "sierra": {20, 20}},
			}),
		)
	}

	envs := qaduResolve(t, rs, state(), "golf")
	qaduChange(t, envs, "romeo", "tango", 0, -4, 5)
	qaduChange(t, envs, "romeo", "sierra", 0, -5, 15)

	qaduChange(t, qaduResolve(t, rs, state(), "india"), "romeo", "sierra", 0, -9, 11)
}

// VTT-1185
func TestQADUAThresholdReadsADerivedValueAsTheUseLeftIt(t *testing.T) {
	rs := qaduLoad(t, []string{
		qaduNum("alfa"),
		qaduRes("tango", qaduThr("@uniform", "hotel", true)),
		qaduDer("uniform", "max(0, 4 - #tango)"),
	},
		qaduAbility("golf", qaduAtWill,
			qaduShift("shift-always", "tango", "0 - @caster.alfa")),
		qaduAbility("india", qaduAtWill,
			qaduShift("shift-always", "tango", "@caster.alfa")))
	state := func(alfa, tango int32, holds bool) *engine.State {
		st := qaduState(
			qaduActor("papa", qaduSheet{
				attrs: map[string]int32{"alfa": alfa},
				res:   map[string][2]int32{"tango": {10, 10}},
			}),
			qaduActor("romeo", qaduSheet{
				attrs: map[string]int32{"alfa": 0},
				res:   map[string][2]int32{"tango": {tango, 10}},
			}),
		)
		if holds {
			st.Conditions["romeo"] = []engine.ActorCondition{{ID: "hotel"}}
		}
		return st
	}

	t.Run("applied by the value after", func(t *testing.T) {
		envs := qaduResolve(t, rs, state(4, 6, false), "golf")
		qaduChange(t, envs, "romeo", "tango", 0, -4, 2)
		if n := qaduApplied(envs, "romeo", "hotel"); n != 1 {
			t.Errorf("hotel applied %d times, want 1", n)
		}
	})
	t.Run("not applied by the value after", func(t *testing.T) {
		envs := qaduResolve(t, rs, state(1, 6, false), "golf")
		qaduChange(t, envs, "romeo", "tango", 0, -1, 5)
		if n := qaduApplied(envs, "romeo", "hotel"); n != 0 {
			t.Errorf("hotel applied %d times, want 0", n)
		}
	})
	t.Run("not applied where only the opening value is not zero", func(t *testing.T) {
		envs := qaduResolve(t, rs, state(4, 2, false), "india")
		qaduChange(t, envs, "romeo", "tango", 0, 4, 6)
		if n := qaduApplied(envs, "romeo", "hotel"); n != 0 {
			t.Errorf("hotel applied %d times, want 0", n)
		}
	})
	t.Run("removed by the value after", func(t *testing.T) {
		envs := qaduResolve(t, rs, state(4, 2, true), "india")
		qaduChange(t, envs, "romeo", "tango", 0, 4, 6)
		if n := qaduRemoved(envs, "romeo", "hotel"); n != 1 {
			t.Errorf("hotel removed %d times, want 1", n)
		}
	})
	t.Run("kept by the value after", func(t *testing.T) {
		envs := qaduResolve(t, rs, state(1, 2, true), "india")
		qaduChange(t, envs, "romeo", "tango", 0, 1, 3)
		if n := qaduRemoved(envs, "romeo", "hotel"); n != 0 {
			t.Errorf("hotel removed %d times, want 0", n)
		}
	})
}

// VTT-1173
func TestQADUAThresholdReadsTheHoldersMaximum(t *testing.T) {
	when := "max(0, half(^tango) - #tango + 1)"
	rs := qaduLoad(t, []string{qaduRes("tango", qaduThr(when, "hotel", false))},
		qaduAbility("golf", qaduAtWill,
			qaduShift("shift-always", "tango", "0 - 10")))
	state := func(maximum int32) *engine.State {
		return qaduState(
			qaduActor("papa", qaduSheet{res: map[string][2]int32{"tango": {1, 2}}}),
			qaduActor("romeo", qaduSheet{
				res: map[string][2]int32{"tango": {28, maximum}},
			}),
		)
	}

	envs := qaduResolve(t, rs, state(40), "golf")
	qaduChange(t, envs, "romeo", "tango", 0, -10, 18)
	if n := qaduApplied(envs, "romeo", "hotel"); n != 1 {
		t.Errorf("maximum 40: hotel applied %d times, want 1", n)
	}

	envs = qaduResolve(t, rs, state(30), "golf")
	qaduChange(t, envs, "romeo", "tango", 0, -10, 18)
	if n := qaduApplied(envs, "romeo", "hotel"); n != 0 {
		t.Errorf("maximum 30: hotel applied %d times, want 0", n)
	}
}

func qaduMaximumRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	return qaduLoad(t, []string{qaduRes("tango"), qaduRes("sierra")},
		qaduAbility("golf", qaduAtWill,
			qaduClash("1d20 + ^caster.sierra", "^target.tango"),
			qaduShift("shift-over", "tango", "0 - ^caster.sierra"),
			qaduShift("shift-over-two", "sierra",
				"^target.sierra - #target.sierra - 1")))
}

func qaduMaximumState(casterSierra *[2]int32, targetTangoMax int32) *engine.State {
	caster := map[string][2]int32{"tango": {5, 5}}
	if casterSierra != nil {
		caster["sierra"] = *casterSierra
	}
	return qaduState(
		qaduActor("papa", qaduSheet{res: caster}),
		qaduActor("romeo", qaduSheet{res: map[string][2]int32{
			"tango": {11, targetTangoMax}, "sierra": {3, 10},
		}}),
	)
}

// VTT-1173
func TestQADUARollAVsAndADeltaReadAnActorsMaximum(t *testing.T) {
	rs := qaduMaximumRuleset(t)

	envs := qaduResolve(t, rs, qaduMaximumState(&[2]int32{2, 9}, 12), "golf", 5)
	qaduOutcome(t, envs, "over", 14)
	qaduChange(t, envs, "romeo", "tango", 0, -9, 2)
	qaduChange(t, envs, "romeo", "sierra", 0, 6, 9)

	envs = qaduResolve(t, rs, qaduMaximumState(&[2]int32{2, 9}, 15), "golf", 5)
	qaduOutcome(t, envs, "under", 14)
	if n := len(qaduChanges(envs, "romeo", "tango")); n != 0 {
		t.Errorf("tango changed %d times on the lower branch", n)
	}
}

// VTT-1173: a maximum the actor lacks refuses the use.
func TestQADUAMaximumTheActorLacksRefusesTheUse(t *testing.T) {
	rs := qaduMaximumRuleset(t)
	text := qaduRefused(t, rs, qaduMaximumState(nil, 12), "golf", 5)
	qaduNames(t, text, "sierra")
}

type qaduKind struct {
	name    string
	derived string
	missing string
	props   []string
	lack    func(s *qaduSheet)
	value   int32
}

func qaduKinds() []qaduKind {
	return []qaduKind{
		{
			name: "number", derived: "uniform", missing: "charlie", value: 2,
			props: []string{qaduDer("uniform", "@charlie")},
			lack:  func(s *qaduSheet) { delete(s.attrs, "charlie") },
		},
		{
			name: "resource", derived: "victor", missing: "sierra", value: 4,
			props: []string{qaduDer("victor", "#sierra")},
			lack:  func(s *qaduSheet) { delete(s.res, "sierra") },
		},
		{
			name: "maximum of a resource it lacks", derived: "whiskey",
			missing: "sierra", value: 8,
			props: []string{qaduDer("whiskey", "^sierra")},
			lack:  func(s *qaduSheet) { delete(s.res, "sierra") },
		},
		{
			name: "maximum zero", derived: "whiskey", missing: "sierra", value: 8,
			props: []string{qaduDer("whiskey", "^sierra")},
			lack:  func(s *qaduSheet) { s.res["sierra"] = [2]int32{0, 0} },
		},
		{
			name: "division by zero", derived: "xray", value: 5,
			props: []string{qaduDer("xray", "10 / @charlie")},
			lack:  func(s *qaduSheet) { s.attrs["charlie"] = 0 },
		},
		{
			name: "absent derived value read", derived: "yankee", value: 3,
			props: []string{
				qaduDer("yankee", "@uniform", "1"), qaduDer("uniform", "@charlie"),
			},
			lack: func(s *qaduSheet) { delete(s.attrs, "charlie") },
		},
	}
}

type qaduPosition struct {
	name      string
	reader    string
	nameActor bool
	threshold bool
	ability   func(ref string) string
	control   func(t *testing.T, envs []*vttv1.Envelope, value int32)
}

func qaduPositions() []qaduPosition {
	rollTotal := func(t *testing.T, envs []*vttv1.Envelope, value int32) {
		t.Helper()
		qaduOutcome(t, envs, "over", 10+value)
	}
	vsTotal := func(t *testing.T, envs []*vttv1.Envelope, _ int32) {
		t.Helper()
		qaduOutcome(t, envs, "over", 15)
	}
	return []qaduPosition{
		{
			name: "roll, of the caster", reader: "papa", nameActor: true,
			ability: func(d string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + @caster."+d, "@target.alfa"))
			},
			control: rollTotal,
		},
		{
			name: "roll, of the target", reader: "romeo", nameActor: true,
			ability: func(d string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + @target."+d, "@target.alfa"))
			},
			control: rollTotal,
		},
		{
			name: "vs, of the target", reader: "romeo", nameActor: true,
			ability: func(d string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + @caster.alfa", "@target."+d))
			},
			control: vsTotal,
		},
		{
			name: "vs, of the caster", reader: "papa", nameActor: true,
			ability: func(d string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + @caster.alfa", "@caster."+d))
			},
			control: vsTotal,
		},
		{
			name: "outcome after a cost and an outcome", reader: "romeo",
			ability: func(d string) string {
				return qaduAbility("golf", qaduLimited("tango", 2),
					qaduClash("1d20 + @caster.alfa", "@target.alfa"),
					qaduShift("shift-over", "tango", "0 - 1"),
					qaduShift("shift-over-two", "tango", "0 - @target."+d))
			},
			control: func(t *testing.T, envs []*vttv1.Envelope, value int32) {
				t.Helper()
				qaduChange(t, envs, "papa", "tango", 0, -2, 8)
				qaduChange(t, envs, "romeo", "tango", 0, -1, 9)
				qaduChange(t, envs, "romeo", "tango", 1, -value, 9-value)
			},
		},
		{
			name: "threshold", reader: "romeo", threshold: true,
			ability: func(string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduShift("shift-always", "tango", "0 - 1"))
			},
			control: func(t *testing.T, envs []*vttv1.Envelope, _ int32) {
				t.Helper()
				if n := qaduApplied(envs, "romeo", "hotel"); n != 1 {
					t.Errorf("hotel applied %d times, want 1", n)
				}
			},
		},
	}
}

func qaduFullSheet() qaduSheet {
	return qaduSheet{
		attrs: map[string]int32{"alfa": 5, "charlie": 2},
		res:   map[string][2]int32{"tango": {10, 10}, "sierra": {4, 8}},
	}
}

func qaduAbsentState(reader string, lack func(*qaduSheet)) *engine.State {
	sheets := map[string]qaduSheet{"papa": qaduFullSheet(), "romeo": qaduFullSheet()}
	if lack != nil {
		s := sheets[reader]
		lack(&s)
	}
	return qaduState(
		qaduActor("papa", sheets["papa"]), qaduActor("romeo", sheets["romeo"]))
}

// VTT-1220
func TestQADUAUseReadingAnAbsentDerivedValueIsRefusedWhole(t *testing.T) {
	for _, pos := range qaduPositions() {
		for _, kind := range qaduKinds() {
			t.Run(pos.name+"/"+kind.name, func(t *testing.T) {
				tango := qaduRes("tango")
				if pos.threshold {
					tango = qaduRes("tango", qaduThr("@"+kind.derived, "hotel", false))
				}
				props := append([]string{
					qaduNum("alfa"), qaduNum("charlie"), qaduRes("sierra"), tango,
				}, kind.props...)
				rs := qaduLoad(t, props, pos.ability(kind.derived))

				st := qaduAbsentState(pos.reader, kind.lack)
				text := qaduRefused(t, rs, st, "golf", 10)
				qaduNames(t, text, kind.derived)
				if kind.missing != "" {
					qaduNames(t, text, kind.missing)
				}
				if pos.nameActor {
					qaduNames(t, text, pos.reader)
				}

				envs := qaduResolve(t, rs, qaduAbsentState("", nil), "golf", 10)
				pos.control(t, envs, kind.value)
			})
		}
	}
}

// VTT-1220
func TestQADUADerivedValueTheCostMakesAbsentRefusesTheUse(t *testing.T) {
	cases := []struct {
		name, roll, vs string
		total          int32
	}{
		{"roll", "1d20 + @caster.xray", "@target.alfa", 20},
		{"vs", "1d20 + @caster.alfa", "@caster.xray", 15},
	}
	state := func(tango int32) *engine.State {
		return qaduState(
			qaduActor("papa", qaduSheet{
				attrs: map[string]int32{"alfa": 5},
				res:   map[string][2]int32{"tango": {tango, 10}},
			}),
			qaduActor("romeo", qaduSheet{
				attrs: map[string]int32{"alfa": 5},
				res:   map[string][2]int32{"tango": {7, 10}},
			}),
		)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rs := qaduLoad(t, []string{
				qaduNum("alfa"), qaduRes("tango"), qaduDer("xray", "10 / #tango"),
			}, qaduAbility("golf", qaduLimited("tango", 2),
				qaduClash(tc.roll, tc.vs)))

			text := qaduRefused(t, rs, state(2), "golf", 10)
			qaduNames(t, text, "xray", "papa")

			envs := qaduResolve(t, rs, state(3), "golf", 10)
			qaduChange(t, envs, "papa", "tango", 0, -2, 1)
			qaduOutcome(t, envs, "over", tc.total)
		})
	}
}

// An absent derived value that no step of the use reads refuses nothing.
func TestQADUAnAbsentDerivedValueNoStepReadsRefusesNothing(t *testing.T) {
	rs := qaduLoad(t, []string{
		qaduNum("alfa"), qaduNum("charlie"), qaduRes("tango"),
		qaduDer("uniform", "@charlie"), qaduDer("xray", "10 / #tango"),
	}, qaduAbility("golf", qaduAtWill,
		qaduClash("1d20 + @caster.alfa", "@target.alfa"),
		qaduShift("shift-over", "tango", "0 - 3")))
	sheet := func() qaduSheet {
		return qaduSheet{
			attrs: map[string]int32{"alfa": 5},
			res:   map[string][2]int32{"tango": {3, 10}},
		}
	}
	st := qaduState(qaduActor("papa", sheet()), qaduActor("romeo", sheet()))

	envs := qaduResolve(t, rs, st, "golf", 10)
	qaduOutcome(t, envs, "over", 15)
	qaduChange(t, envs, "romeo", "tango", 0, -3, 0)
}

// A derived key is refused at load wherever a resource is wanted.
func TestQADUADerivedKeyIsRefusedWhereAResourceIsWanted(t *testing.T) {
	base := func(tango string) []string {
		return []string{
			qaduNum("alfa"), qaduRes("sierra"), tango, qaduDer("victor", "@alfa"),
		}
	}
	plain := func(string) string { return qaduRes("tango") }
	always := func(key string) string {
		return qaduAbility("golf", qaduAtWill,
			qaduShift("shift-always", key, "1"))
	}
	cases := []struct {
		name    string
		control string
		tango   func(key string) string
		ability func(key string) string
	}{
		{
			name: "current value in a roll", control: "sierra", tango: plain,
			ability: func(key string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + #caster."+key, "@target.alfa"))
			},
		},
		{
			name: "maximum in a roll", control: "sierra", tango: plain,
			ability: func(key string) string {
				return qaduAbility("golf", qaduAtWill,
					qaduClash("1d20 + ^caster."+key, "@target.alfa"))
			},
		},
		{
			name: "resource parameter", control: "sierra", tango: plain,
			ability: always,
		},
		{
			name: "usage", control: "sierra", tango: plain,
			ability: func(key string) string {
				return qaduAbility("golf", qaduLimited(key, 1),
					qaduShift("shift-always", "sierra", "1"))
			},
		},
		{
			name: "default maximum", control: "alfa",
			tango:   func(key string) string { return qaduResMax("tango", "@"+key) },
			ability: func(string) string { return always("sierra") },
		},
		{
			name: "current value in a threshold", control: "sierra",
			tango: func(key string) string {
				return qaduRes("tango", qaduThr("#"+key, "hotel", false))
			},
			ability: func(string) string { return always("sierra") },
		},
		{
			name: "maximum in a threshold", control: "sierra",
			tango: func(key string) string {
				return qaduRes("tango", qaduThr("^"+key, "hotel", false))
			},
			ability: func(string) string { return always("sierra") },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := qaduTryLoad(t, base(tc.tango("victor")), tc.ability("victor"))
			if err == nil {
				t.Fatal("Load refused nothing")
			}
			t.Logf("refusal: %s", err)
			qaduNames(t, err.Error(), "victor")

			_, err = qaduTryLoad(t, base(tc.tango(tc.control)), tc.ability(tc.control))
			if err != nil {
				t.Fatalf("the control did not load: %v", err)
			}
		})
	}
}

// A number neither actor holds, read in a roll or a vs, still refuses the use.
func TestQADUAPlainUnheldNumberStillRefusesARollAndAVs(t *testing.T) {
	cases := []struct {
		name, reader, roll, vs string
	}{
		{"roll", "papa", "1d20 + @caster.charlie", "@target.alfa"},
		{"vs", "romeo", "1d20 + @caster.alfa", "@target.charlie"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rs := qaduLoad(t, []string{
				qaduNum("alfa"), qaduNum("charlie"), qaduRes("sierra"),
				qaduRes("tango"),
			}, qaduAbility("golf", qaduAtWill, qaduClash(tc.roll, tc.vs)))
			lack := func(s *qaduSheet) { delete(s.attrs, "charlie") }

			st := qaduAbsentState(tc.reader, lack)
			qaduNames(t, qaduRefused(t, rs, st, "golf", 10), "charlie")

			qaduResolve(t, rs, qaduAbsentState("", nil), "golf", 10)
		})
	}
}
