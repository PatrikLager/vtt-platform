package rules_test

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var qartKeys = []string{"alfa", "bravo", "coral", "delta", "ember", "fern"}

// qartGraph is each resource's buffer and spill, by key.
type qartGraph struct{ buffer, spill map[string]string }

type (
	qartPool struct{ cur, min, max int64 }
	qartHeld map[string]qartPool
	qartAsk  struct {
		key string
		by  int64
	}
)

func qartJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// qartProps declares a resource a key, each with a marker that stands while the
// resource is not zero.
func qartProps(g qartGraph) []map[string]any {
	props := []map[string]any{}
	for _, k := range qartKeys {
		p := map[string]any{
			"key": k, "type": "resource", "name": k, "description": "A pool.",
			"thresholds": []any{map[string]any{
				"when": "#" + k, "apply_condition": "on-" + k, "remove_when_false": true,
			}},
		}
		if b := g.buffer[k]; b != "" {
			p["buffer"] = b
		}
		if s := g.spill[k]; s != "" {
			p["spills_into"] = s
		}
		props = append(props, p)
	}
	return props
}

// qartDir writes a ruleset whose ability "shove" runs asks on its target, by what
// the caster's p0, p1 and so on say, and costs the caster cost of alfa.
func qartDir(t *testing.T, props []map[string]any, asks []string, cost int) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	all := slices.Clone(props)
	steps := []any{}
	for i, key := range asks {
		p := fmt.Sprintf("p%d", i)
		all = append(all, map[string]any{"key": p, "type": "number", "name": p, "description": "A number."})
		steps = append(steps, map[string]any{
			"effect": "resource_change", "resource": key, "by": "@caster." + p, "on": "target",
		})
	}
	var usage any = "at_will"
	if cost >= 0 {
		usage = map[string]any{"limited": map[string]any{"resource": "alfa", "cost": cost}}
	}
	write("ruleset.json", qartJSON(t, map[string]any{
		"id": "qart", "name": "QART", "format_version": "7", "version": "1", "properties": all,
		"places": []any{map[string]any{
			"key": "moves", "name": "Moves", "description": "What is known.", "abilities": true,
		}},
	}))
	write("guide.md", "# QART\n")
	for _, k := range qartKeys {
		write("conditions/on-"+k+".json", qartJSON(t, map[string]any{"id": "on-" + k, "name": k, "description": "A marker."}))
	}
	write("abilities/shove.json", qartJSON(t, map[string]any{
		"id": "shove", "name": "Shove", "description": "A move.", "usage": usage,
		"targeting": map[string]any{"range": 3, "max_targets": 1},
		"procedure": []any{map[string]any{"each": "target", "steps": steps}},
	}))
	return dir
}

func qartLoad(t *testing.T, g qartGraph, asks []string, cost int) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qartDir(t, qartProps(g), asks, cost))
	if err != nil {
		t.Fatalf("Load %v: %v", g, err)
	}
	return rs
}

func qartResources(h qartHeld) map[string]*vttv1.Resource {
	out := map[string]*vttv1.Resource{}
	for k, p := range h {
		out[k] = &vttv1.Resource{Current: int32(p.cur), Min: int32(p.min), Max: int32(p.max)} //nolint:gosec // fixtures fit
	}
	return out
}

// qartState is ada, who holds caster, beside bo, who holds target.
func qartState(t *testing.T, caster, target qartHeld, by []int64) *engine.State {
	t.Helper()
	st := engine.NewState()
	apply := func(env *vttv1.Envelope) {
		t.Helper()
		if err := engine.Apply(st, env); err != nil {
			t.Fatal(err)
		}
	}
	apply(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "s", Name: "S", GridWidth: 4, GridHeight: 4,
	}}})
	attrs := map[string]int32{}
	for i, n := range by {
		attrs[fmt.Sprintf("p%d", i)] = int32(n) //nolint:gosec // fixtures fit
	}
	for i, a := range []*vttv1.Actor{
		{ActorId: "ada", Name: "Ada", Attributes: attrs, Resources: qartResources(caster)},
		{ActorId: "bo", Name: "Bo", Resources: qartResources(target)},
	} {
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}}})
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "t" + a.ActorId, SceneId: "s", ActorId: a.ActorId, Position: &vttv1.GridPosition{X: int32(i)},
		}}})
	}
	return st
}

type qartNoDice struct{}

func (qartNoDice) Roll(int, int) ([]int, int) { panic("no die is rolled here") }

func qartUse(rs *rules.Ruleset, st *engine.State, target string) ([]*vttv1.Envelope, error) {
	return rules.Resolve(rs, st, &vttv1.UseAbility{
		ActorId: "ada", AbilityId: "shove", TargetIds: []string{target},
	}, qartNoDice{})
}

func qartChanges(batch []*vttv1.Envelope) []*vttv1.ResourceChanged {
	out := []*vttv1.ResourceChanged{}
	for _, env := range batch {
		if rc := env.GetResourceChanged(); rc != nil {
			out = append(out, rc)
		}
	}
	return out
}

func qartLine(rc *vttv1.ResourceChanged) string {
	changed := "unstated"
	if rc.Changed != nil {
		changed = fmt.Sprint(*rc.Changed)
	}
	return fmt.Sprintf("%s.%s asked %d changed %s now %d buffer_of=%q spilled_from=%q",
		rc.ActorId, rc.Resource, rc.Delta, changed, rc.NewValue, rc.BufferOf, rc.SpilledFrom)
}

func qartLines(batch []*vttv1.Envelope) string {
	out := []string{}
	for _, rc := range qartChanges(batch) {
		out = append(out, qartLine(rc))
	}
	return strings.Join(out, "\n")
}

// qartModel is the promise, written again: it folds asks onto h and answers the
// entries, or the key of the resource h lacks.
func qartModel(g qartGraph, h qartHeld, asks []qartAsk) (entries []string, missing string) {
	settle := func(p qartPool, by int64) int64 {
		to := p.cur + by
		if p.max > 0 {
			to = min(to, p.max)
		}
		return max(to, p.min)
	}
	put := func(key string, by int64, bufferOf, from string) (left int64) {
		p := h[key]
		to := settle(p, by)
		changed := to - p.cur
		entries = append(entries, fmt.Sprintf(
			"bo.%s asked %d changed %d now %d buffer_of=%q spilled_from=%q", key, by, changed, to, bufferOf, from))
		p.cur = to
		h[key] = p
		left = by - changed
		if left == 0 || (left < 0) != (by < 0) {
			return 0
		}
		if by < 0 {
			return max(left, by)
		}
		return min(left, by)
	}
	for _, a := range asks {
		for key, by, from := a.key, a.by, ""; key != ""; {
			if _, ok := h[key]; !ok {
				return nil, key
			}
			chain := []string{}
			for b := g.buffer[key]; b != ""; b = g.buffer[b] {
				chain = append([]string{b}, chain...)
			}
			for _, b := range chain {
				if p, ok := h[b]; ok && p.cur > p.min && by < 0 {
					by = put(b, by, key, "")
				}
			}
			by = put(key, by, "", from)
			if by == 0 {
				break
			}
			key, from = g.spill[key], key
		}
	}
	return entries, ""
}

// qartRandom ties each key only to keys later in a shuffled order, so nothing
// leads back.
func qartRandom(rng *rand.Rand) qartGraph {
	order := slices.Clone(qartKeys)
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	g := qartGraph{buffer: map[string]string{}, spill: map[string]string{}}
	for i, k := range order[:len(order)-1] {
		later := order[i+1:]
		if rng.Intn(3) > 0 {
			g.buffer[k] = later[rng.Intn(len(later))]
		}
		if rng.Intn(3) > 0 {
			g.spill[k] = later[rng.Intn(len(later))]
		}
	}
	return g
}

func qartRandomHeld(rng *rand.Rand, out bool) qartHeld {
	h := qartHeld{}
	for _, k := range qartKeys {
		if rng.Intn(8) == 0 {
			continue
		}
		p := qartPool{min: int64(rng.Intn(7) - 3)}
		top := p.min + int64(rng.Intn(8))
		p.max = top
		if rng.Intn(4) == 0 {
			p.max = int64(-rng.Intn(3))
			top = p.min + 7
		}
		p.cur = p.min + int64(rng.Intn(int(top-p.min)+1))
		if out && rng.Intn(3) == 0 {
			p.cur += int64(rng.Intn(13) - 6)
		}
		h[k] = p
	}
	return h
}

// VTT-1489 VTT-1490 VTT-1493 VTT-1495
func TestQARTEveryUseIsWhatThePromiseSays(t *testing.T) {
	rng := rand.New(rand.NewSource(1489)) //nolint:gosec // a fixed seed
	seen := map[string]int{}
	for range 80 {
		g := qartRandom(rng)
		keys := make([]string, 1+rng.Intn(3))
		for i := range keys {
			keys[i] = qartKeys[rng.Intn(len(qartKeys))]
		}
		rs := qartLoad(t, g, keys, -1)
		for round := range 60 {
			h := qartRandomHeld(rng, round%2 == 0)
			asks, by := []qartAsk{}, []int64{}
			for _, k := range keys {
				n := int64(rng.Intn(41) - 26)
				asks, by = append(asks, qartAsk{k, n}), append(by, n)
			}
			st := qartState(t, nil, h, by)
			what := fmt.Sprintf("ties %v held %v asks %v", g, h, asks)
			before := qartResources(h)
			want, missing := qartModel(g, h, asks)
			batch, err := qartUse(rs, st, "bo")
			if missing != "" {
				seen["refused"]++
				if err == nil || len(batch) != 0 || !strings.Contains(err.Error(), `"`+missing+`"`) {
					t.Fatalf("%s: want a refusal naming %q and no entry, got %v and %d entries", what, missing, err, len(batch))
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			if got := qartLines(batch); got != strings.Join(want, "\n") {
				t.Fatalf("%s:\ngot\n%s\nwant\n%s", what, got, strings.Join(want, "\n"))
			}
			for k, r := range st.Actors["bo"].Resources {
				if r.Current != before[k].Current {
					t.Fatalf("%s: resolving changed %s", what, k)
				}
			}
			qartFold(t, what, st, batch, h)
			for _, rc := range qartChanges(batch) {
				if rc.BufferOf != "" && g.buffer[rc.BufferOf] != rc.Resource {
					seen["a buffer's buffer"]++
				}
				if rc.SpilledFrom != "" && !slices.Contains(keys, rc.SpilledFrom) {
					seen["a spill of a spill"]++
				}
				if rc.BufferOf != "" && !slices.Contains(keys, rc.BufferOf) {
					seen["a spill's buffer"]++
				}
			}
		}
	}
	for _, k := range []string{"refused", "a buffer's buffer", "a spill of a spill", "a spill's buffer"} {
		if seen[k] < 20 {
			t.Errorf("the sweep met %q only %d times", k, seen[k])
		}
	}
}

// qartFold folds batch and holds bo to want, and each marker to its resource.
func qartFold(t *testing.T, what string, st *engine.State, batch []*vttv1.Envelope, want qartHeld) {
	t.Helper()
	reason, moved, named := "", map[string]bool{}, map[string]bool{}
	for _, env := range batch {
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("%s: the fold refuses %v: %v", what, env, err)
		}
		rc := env.GetResourceChanged()
		if rc == nil {
			continue
		}
		if reason == "" {
			reason = rc.Reason
		}
		if rc.Reason != reason || reason == "" {
			t.Fatalf("%s: reasons %q and %q", what, reason, rc.Reason)
		}
		named[rc.Resource] = true
		moved[rc.Resource] = moved[rc.Resource] || rc.GetChanged() != 0
	}
	marked := map[string]bool{}
	for _, c := range st.Conditions["bo"] {
		marked[c.ID] = true
	}
	for k, p := range want {
		if got := int64(st.Actors["bo"].Resources[k].Current); got != p.cur {
			t.Fatalf("%s: %s folds to %d, want %d", what, k, got, p.cur)
		}
		if moved[k] && marked["on-"+k] != (p.cur != 0) || !named[k] && marked["on-"+k] {
			t.Fatalf("%s: %s ends at %d, marker held: %v", what, k, p.cur, marked["on-"+k])
		}
	}
}

// VTT-1489 VTT-1490 VTT-1495, written out by hand.
func TestQARTWorkedUses(t *testing.T) {
	chain := qartGraph{
		buffer: map[string]string{"alfa": "bravo", "bravo": "coral", "delta": "ember"},
		spill:  map[string]string{"alfa": "delta", "delta": "fern", "bravo": "fern"},
	}
	shared := qartGraph{
		buffer: map[string]string{"alfa": "bravo", "delta": "bravo"},
		spill:  map[string]string{"alfa": "delta", "bravo": "fern", "delta": "fern"},
	}
	full := func() qartHeld {
		return qartHeld{
			"alfa": {5, 0, 10}, "bravo": {3, 0, 0}, "coral": {2, 1, 0},
			"delta": {4, 0, 9}, "ember": {2, 0, 0}, "fern": {9, 0, 9},
		}
	}
	without := func(keys ...string) qartHeld {
		h := full()
		for _, k := range keys {
			delete(h, k)
		}
		return h
	}
	for name, c := range map[string]struct {
		g    qartGraph
		held qartHeld
		by   []int64
		want []string
	}{
		"the deepest buffer first, then all the way down the spills": {chain, full(), []int64{-20}, []string{
			`bo.coral asked -20 changed -1 now 1 buffer_of="alfa" spilled_from=""`,
			`bo.bravo asked -19 changed -3 now 0 buffer_of="alfa" spilled_from=""`,
			`bo.alfa asked -16 changed -5 now 0 buffer_of="" spilled_from=""`,
			`bo.ember asked -11 changed -2 now 0 buffer_of="delta" spilled_from=""`,
			`bo.delta asked -9 changed -4 now 0 buffer_of="" spilled_from="alfa"`,
			`bo.fern asked -5 changed -5 now 4 buffer_of="" spilled_from="delta"`,
		}},
		"a deep buffer behind one not held": {chain, without("bravo"), []int64{-3}, []string{
			`bo.coral asked -3 changed -1 now 1 buffer_of="alfa" spilled_from=""`,
			`bo.alfa asked -2 changed -2 now 3 buffer_of="" spilled_from=""`,
		}},
		"a deep buffer behind one with nothing left": {
			chain, qartHeld{"alfa": {5, 0, 10}, "bravo": {2, 2, 5}, "coral": {2, 1, 0}}, []int64{-3}, []string{
				`bo.coral asked -3 changed -1 now 1 buffer_of="alfa" spilled_from=""`,
				`bo.alfa asked -2 changed -2 now 3 buffer_of="" spilled_from=""`,
			},
		},
		"all of it taken by buffers": {chain, without("delta", "fern"), []int64{-4}, []string{
			`bo.coral asked -4 changed -1 now 1 buffer_of="alfa" spilled_from=""`,
			`bo.bravo asked -3 changed -3 now 0 buffer_of="alfa" spilled_from=""`,
			`bo.alfa asked 0 changed 0 now 5 buffer_of="" spilled_from=""`,
		}},
		"a raise spills up and leaves buffers": {chain, full(), []int64{9}, []string{
			`bo.alfa asked 9 changed 5 now 10 buffer_of="" spilled_from=""`,
			`bo.delta asked 4 changed 4 now 8 buffer_of="" spilled_from="alfa"`,
		}},
		"nothing asked": {chain, full(), []int64{0}, []string{
			`bo.alfa asked 0 changed 0 now 5 buffer_of="" spilled_from=""`,
		}},
		"a shared buffer is spent once": {shared, full(), []int64{-10}, []string{
			`bo.bravo asked -10 changed -3 now 0 buffer_of="alfa" spilled_from=""`,
			`bo.alfa asked -7 changed -5 now 0 buffer_of="" spilled_from=""`,
			`bo.delta asked -2 changed -2 now 2 buffer_of="" spilled_from="alfa"`,
		}},
		"a later effect meets what the first left": {chain, full(), []int64{-8, 2, -1}, []string{
			`bo.coral asked -8 changed -1 now 1 buffer_of="alfa" spilled_from=""`,
			`bo.bravo asked -7 changed -3 now 0 buffer_of="alfa" spilled_from=""`,
			`bo.alfa asked -4 changed -4 now 1 buffer_of="" spilled_from=""`,
			`bo.alfa asked 2 changed 2 now 3 buffer_of="" spilled_from=""`,
			`bo.alfa asked -1 changed -1 now 2 buffer_of="" spilled_from=""`,
		}},
		"pulled back inside its bounds": {chain, qartHeld{"alfa": {15, 0, 10}}, []int64{-2}, []string{
			`bo.alfa asked -2 changed -5 now 10 buffer_of="" spilled_from=""`,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			asks := slices.Repeat([]string{"alfa"}, len(c.by))
			batch, err := qartUse(qartLoad(t, c.g, asks, -1), qartState(t, nil, c.held, c.by), "bo")
			if err != nil {
				t.Fatal(err)
			}
			if got := qartLines(batch); got != strings.Join(c.want, "\n") {
				t.Errorf("got\n%s\nwant\n%s", got, strings.Join(c.want, "\n"))
			}
		})
	}
}

// VTT-1495 VTT-1522
func TestQARTBuffersAndTheStruckAddUpToTheBlow(t *testing.T) {
	g := qartGraph{buffer: map[string]string{"alfa": "bravo", "bravo": "coral"}}
	rs := qartLoad(t, g, []string{"alfa"}, -1)
	for blow := int64(-14); blow <= 3; blow++ {
		for _, deep := range []int64{0, 1, 4} {
			h := qartHeld{"alfa": {6, 1, 8}, "bravo": {2, -3, 2}, "coral": {deep, 0, 4}}
			batch, err := qartUse(rs, qartState(t, nil, h, []int64{blow}), "bo")
			if err != nil {
				t.Fatal(err)
			}
			if n := len(batch[0].GetAbilityUsed().GetRolls()); n != 0 {
				t.Errorf("blow %d rolls no die and is in %d rolls", blow, n)
			}
			total := int64(0)
			for _, rc := range qartChanges(batch) {
				if rc.BufferOf != "" {
					total += int64(rc.GetChanged())
				} else {
					total += int64(rc.Delta)
				}
			}
			if total != blow {
				t.Errorf("blow %d with %v adds up to %d:\n%s", blow, h, total, qartLines(batch))
			}
		}
	}
}

// VTT-1489: a cost is read above the minimum, and moves only
// the resource it names.
func TestQARTACostTakesFromItsResourceAlone(t *testing.T) {
	g := qartGraph{
		buffer: map[string]string{"alfa": "bravo"}, spill: map[string]string{"alfa": "coral"},
	}
	for cost := range 6 {
		rs := qartLoad(t, g, []string{"alfa"}, cost)
		for low := int64(-3); low <= 3; low++ {
			for cur := low; cur <= 6; cur++ {
				h := qartHeld{"alfa": {cur, low, 8}, "bravo": {2, 0, 2}, "coral": {9, 0, 9}}
				st := qartState(t, h, nil, []int64{-3})
				batch, err := qartUse(rs, st, "ada")
				what := fmt.Sprintf("cost %d of %d above %d", cost, cur, low)
				if cur-low < int64(cost) {
					if err == nil || len(batch) != 0 {
						t.Errorf("%s: want a refusal and no entry, got %v and %d", what, err, len(batch))
					}
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", what, err)
					continue
				}
				left := h["alfa"]
				left.cur -= int64(cost)
				h["alfa"] = left
				want := []string{fmt.Sprintf(
					"ada.alfa asked %d changed %d now %d buffer_of=\"\" spilled_from=\"\"", -cost, -cost, left.cur)}
				blow, _ := qartModel(g, h, []qartAsk{{"alfa", -3}})
				for _, l := range blow {
					want = append(want, strings.Replace(l, "bo.", "ada.", 1))
				}
				if got := qartLines(batch); got != strings.Join(want, "\n") {
					t.Errorf("%s: got\n%s\nwant\n%s", what, got, strings.Join(want, "\n"))
				}
				for _, env := range batch {
					if err := engine.Apply(st, env); err != nil {
						t.Errorf("%s: the fold refuses %v: %v", what, env, err)
					}
				}
			}
		}
	}
}

// VTT-1490 VTT-1495: at the ends of an int32 a use is exact or refused.
func TestQARTLargeNumbersAreExactOrRefused(t *testing.T) {
	g := qartGraph{
		buffer: map[string]string{"alfa": "bravo"},
		spill:  map[string]string{"alfa": "coral", "coral": "delta"},
	}
	rs := qartLoad(t, g, []string{"alfa"}, -1)
	ends := []int64{math.MinInt32, math.MinInt32 + 1, -1, 0, 1, math.MaxInt32 - 1, math.MaxInt32}
	pools := []qartPool{}
	for _, cur := range ends {
		for _, low := range []int64{math.MinInt32, 0, math.MaxInt32} {
			for _, top := range []int64{0, math.MaxInt32} {
				pools = append(pools, qartPool{cur, low, top})
			}
		}
	}
	taken, refused := 0, 0
	for _, blow := range ends {
		for i, a := range pools {
			for j := range 3 {
				h := qartHeld{
					"alfa": a, "bravo": pools[(i*5+j*11)%len(pools)],
					"coral": pools[(i+j*17)%len(pools)], "delta": {0, math.MinInt32, math.MaxInt32},
				}
				what := fmt.Sprintf("held %v blow %d", h, blow)
				st := qartState(t, nil, h, []int64{blow})
				batch, err := qartUse(rs, st, "bo")
				want, _ := qartModel(g, h, []qartAsk{{"alfa", blow}})
				if err != nil {
					refused++
					if len(batch) != 0 || qartFits(want) {
						t.Fatalf("%s: refused with %d entries though each number fits: %v\n%v", what, len(batch), err, want)
					}
					continue
				}
				taken++
				if got := qartLines(batch); got != strings.Join(want, "\n") {
					t.Fatalf("%s:\ngot\n%s\nwant\n%s", what, got, strings.Join(want, "\n"))
				}
				qartFold(t, what, st, batch, h)
			}
		}
	}
	if taken < 100 || refused < 20 {
		t.Errorf("only %d uses were taken and %d refused", taken, refused)
	}
}

// qartFits is whether every number of every entry is an int32.
func qartFits(entries []string) bool {
	for _, e := range entries {
		var who string
		var asked, changed, now int64
		if _, err := fmt.Sscanf(e, "%s asked %d changed %d now %d", &who, &asked, &changed, &now); err != nil {
			panic(err)
		}
		for _, n := range []int64{asked, changed, now} {
			if n < math.MinInt32 || n > math.MaxInt32 {
				return false
			}
		}
	}
	return true
}

// VTT-1491
func TestQARTTiesThatDoNotLoad(t *testing.T) {
	type tie struct {
		at        int
		field, to string
	}
	extra := []map[string]any{
		{"key": "golf", "type": "number", "name": "Golf", "description": "A number."},
		{
			"key": "hotel", "type": "derived", "name": "Hotel", "description": "A sum.",
			"parts": []any{map[string]any{"name": "One", "expression": "1"}},
		},
		{
			"key": "india", "type": "category", "ordered": false, "name": "India", "description": "A kind.",
			"values": []any{map[string]any{"key": "one", "name": "One"}},
		},
	}
	const b, s = "buffer", "spills_into"
	for name, c := range map[string]struct {
		ties []tie
		// wrong is every field a refusal may name, none for a ruleset that loads.
		wrong []string
	}{
		"before and after":               {[]tie{{0, b, "fern"}, {5, s, "coral"}}, nil},
		"one buffer for two":             {[]tie{{0, b, "coral"}, {1, b, "coral"}}, nil},
		"one spill for two":              {[]tie{{0, s, "coral"}, {1, s, "coral"}}, nil},
		"buffer and spill in one":        {[]tie{{0, b, "coral"}, {0, s, "coral"}}, nil},
		"two ways to one end":            {[]tie{{0, b, "bravo"}, {0, s, "coral"}, {1, s, "delta"}, {2, b, "delta"}}, nil},
		"a buffer nobody declares":       {[]tie{{2, b, "zulu"}}, []string{"properties[2].buffer"}},
		"a spill nobody declares":        {[]tie{{4, s, "zulu"}}, []string{"properties[4].spills_into"}},
		"a buffer in other letters":      {[]tie{{2, b, "Alfa"}}, []string{"properties[2].buffer"}},
		"an empty buffer":                {[]tie{{1, b, ""}}, []string{"properties[1].buffer"}},
		"an empty spill":                 {[]tie{{1, s, ""}}, []string{"properties[1].spills_into"}},
		"a number as buffer":             {[]tie{{1, b, "golf"}}, []string{"properties[1].buffer"}},
		"a derived as spill":             {[]tie{{1, s, "hotel"}}, []string{"properties[1].spills_into"}},
		"a category as buffer":           {[]tie{{1, b, "india"}}, []string{"properties[1].buffer"}},
		"a number with a buffer":         {[]tie{{6, b, "alfa"}}, []string{"properties[6].buffer"}},
		"a number with an empty buffer":  {[]tie{{6, b, ""}}, []string{"properties[6].buffer"}},
		"a derived with a spill":         {[]tie{{7, s, "alfa"}}, []string{"properties[7].spills_into"}},
		"a category with a spill":        {[]tie{{8, s, "alfa"}}, []string{"properties[8].spills_into"}},
		"a category with an empty spill": {[]tie{{8, s, ""}}, []string{"properties[8].spills_into"}},
		"its own buffer":                 {[]tie{{3, b, "delta"}}, []string{"properties[3].buffer"}},
		"its own spill":                  {[]tie{{3, s, "delta"}}, []string{"properties[3].spills_into"}},
		"a ring of buffers": {
			[]tie{{0, b, "bravo"}, {1, b, "alfa"}},
			[]string{"properties[0].buffer", "properties[1].buffer"},
		},
		"a ring of both": {
			[]tie{{0, b, "bravo"}, {1, s, "alfa"}},
			[]string{"properties[0].buffer", "properties[1].spills_into"},
		},
		"a ring behind a tail": {
			[]tie{{0, s, "coral"}, {2, b, "delta"}, {3, s, "fern"}, {5, b, "coral"}},
			[]string{"properties[2].buffer", "properties[3].spills_into", "properties[5].buffer"},
		},
		"a ring by the second of two ways": {
			[]tie{{4, b, "bravo"}, {4, s, "coral"}, {2, s, "ember"}},
			[]string{"properties[4].spills_into", "properties[2].spills_into"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			props := qartProps(qartGraph{})
			for _, e := range extra {
				e2 := map[string]any{}
				for k, v := range e {
					e2[k] = v
				}
				props = append(props, e2)
			}
			for _, x := range c.ties {
				props[x.at][x.field] = x.to
			}
			_, err := rules.Load(qartDir(t, props, []string{"alfa"}, -1))
			if len(c.wrong) == 0 {
				if err != nil {
					t.Errorf("does not load: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("loads")
			}
			named := slices.ContainsFunc(c.wrong, func(f string) bool { return strings.Contains(err.Error(), f) })
			if !named || !strings.Contains(err.Error(), "ruleset.json") {
				t.Errorf("the refusal names neither ruleset.json nor one of %v: %v", c.wrong, err)
			}
		})
	}
}
