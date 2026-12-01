package rules_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type useDoc = map[string]any

// useRuleset is a ruleset whose one ability, golf, reads what a test names.
type useRuleset struct {
	// tango and uniform are the parts of the derived properties so keyed.
	tango, uniform []string
	// when is the threshold on victor that applies and removes hotel.
	when       string
	defaultMax string
	// roll and vs are golf's resolution, none when roll is empty; stat, when
	// set, is bound to a number parameter that the vs reads of the target.
	roll, vs, stat string
	// deltas are golf's changes to the target's pool, in order.
	deltas []string
	pool   string
	// spends is the resource golf's use costs cost of, none when empty.
	spends string
	cost   int
}

func useWords(key string) useDoc {
	return useDoc{"key": key, "name": "N " + key, "description": "D " + key}
}

func useProperty(key, kind string) useDoc {
	p := useWords(key)
	p["type"] = kind
	return p
}

func useDerived(key string, parts []string) useDoc {
	p := useProperty(key, "derived")
	listed := []useDoc{}
	for i, e := range parts {
		listed = append(listed, useDoc{
			"name": "part " + string(rune('a'+i)), "expression": e})
	}
	p["parts"] = listed
	return p
}

func (u useRuleset) manifest() useDoc {
	victor := useProperty("victor", "resource")
	if u.defaultMax != "" {
		victor["default_max_expr"] = u.defaultMax
	}
	if u.when != "" {
		victor["thresholds"] = []useDoc{{"when": u.when,
			"apply_condition": "hotel", "remove_when_false": true}}
	}
	props := []useDoc{
		useProperty("alfa", "number"), useProperty("bravo", "number"),
		useProperty("quebec", "number"), victor,
	}
	if u.tango != nil {
		props = append(props, useDerived("tango", u.tango))
	}
	if u.uniform != nil {
		props = append(props, useDerived("uniform", u.uniform))
	}
	zulu := useWords("zulu")
	zulu["properties"] = []string{"quebec"}
	place := func(key string) useDoc {
		p := useWords(key)
		p["forms"], p["copies"] = []string{"zulu"}, true
		return p
	}
	return useDoc{
		"id": "use", "name": "Use", "format_version": "3", "version": "1",
		"properties": props, "forms": []useDoc{zulu},
		"places": []useDoc{place("mike"), place("oscar")},
	}
}

func (u useRuleset) golf() useDoc {
	compose := []useDoc{{"atom": "kilo-aim", "bind": useDoc{}}}
	if u.roll != "" && u.stat != "" {
		compose = append(compose, useDoc{"atom": "kilo-stat",
			"bind": useDoc{"r": u.roll, "stat": u.stat}})
	} else if u.roll != "" {
		compose = append(compose, useDoc{"atom": "kilo-clash",
			"bind": useDoc{"r": u.roll, "v": u.vs}})
	}
	pool := u.pool
	if pool == "" {
		pool = "victor"
	}
	for _, d := range u.deltas {
		compose = append(compose, useDoc{"atom": "kilo-change",
			"bind": useDoc{"pool": pool, "d": d}})
	}
	golf := useDoc{"id": "golf", "name": "Golf", "usage": "at_will",
		"compose": compose}
	if u.spends != "" {
		golf["usage"] = useDoc{"limited": useDoc{
			"resource": u.spends, "cost": u.cost}}
	}
	return golf
}

func (u useRuleset) files() map[string]useDoc {
	expr := func(name string) useDoc { return useDoc{"name": name, "kind": "expr"} }
	clash := func(id string, params []useDoc, vs string) useDoc {
		return useDoc{"id": id, "params": params,
			"provides": []string{"clash"}, "consumes": []string{},
			"contributes": []useDoc{{"kind": "resolution", "key": "clash",
				"roll": "{r}", "vs": vs, "branches": []string{"hit", "miss"}}}}
	}
	entry := func(id string, quebec int) useDoc {
		e := useWords(id)
		delete(e, "key")
		e["id"], e["form"], e["values"] = id, "zulu", useDoc{"quebec": quebec}
		return e
	}
	hotel := useWords("hotel")
	delete(hotel, "key")
	hotel["id"] = "hotel"
	return map[string]useDoc{
		"ruleset.json":           u.manifest(),
		"conditions/hotel.json":  hotel,
		"catalogue/echo.json":    entry("echo", 4),
		"catalogue/foxtrot.json": entry("foxtrot", 1),
		"atoms/kilo-aim.json": {"id": "kilo-aim", "params": []useDoc{},
			"provides": []string{}, "consumes": []string{},
			"contributes": []useDoc{{"kind": "targeting", "range": 5,
				"max_targets": 2}}},
		"atoms/kilo-clash.json": clash("kilo-clash",
			[]useDoc{expr("r"), expr("v")}, "{v}"),
		"atoms/kilo-stat.json": clash("kilo-stat",
			[]useDoc{expr("r"), {"name": "stat", "kind": "number"}},
			"@target.{stat}"),
		"atoms/kilo-change.json": {"id": "kilo-change",
			"params":   []useDoc{{"name": "pool", "kind": "resource"}, expr("d")},
			"provides": []string{}, "consumes": []string{},
			"contributes": []useDoc{{"kind": "outcome", "key": nil,
				"branch": "always", "effects": []useDoc{{"resource_change": useDoc{
					"resource": "{pool}", "delta_expr": "{d}"}}}}}},
		"abilities/golf.json": u.golf(),
	}
}

// tryLoad answers Load's refusal with the ruleset's directory cut from it.
func (u useRuleset) tryLoad(t *testing.T) (*rules.Ruleset, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "guide.md"), []byte("# Use\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, doc := range u.files() {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		err = errors.New(strings.ReplaceAll(err.Error(), dir+"/", ""))
	}
	return rs, err
}

func (u useRuleset) load(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := u.tryLoad(t)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

// useRoller rolls face on every die.
type useRoller struct{ face int }

func (r useRoller) Roll(n, _ int) ([]int, int) {
	out := make([]int, n)
	for i := range out {
		out[i] = r.face
	}
	return out, n * r.face
}

// useActor is one actor of a use: c1 the caster, anything else a target.
type useActor struct {
	id      string
	numbers map[string]int32
	// victor is the current value and the maximum of the resource victor,
	// which the actor holds unless the current value is below zero.
	victor, victorMax int32
	// refs names an entry under each place.
	refs  map[string]string
	hotel bool
}

func useState(actors ...useActor) *engine.State {
	st := engine.NewState()
	for i, a := range actors {
		actor := &vttv1.Actor{ActorId: a.id, Name: a.id, Attributes: a.numbers}
		if a.victor >= 0 {
			actor.Resources = map[string]*vttv1.Resource{
				"victor": {Current: a.victor, Max: a.victorMax}}
		}
		for place, entry := range a.refs {
			if actor.References == nil {
				actor.References = map[string]*vttv1.Reference{}
			}
			actor.References["r-"+place] = &vttv1.Reference{
				EntryId: entry, Place: place}
		}
		st.Actors[a.id] = actor
		st.Tokens["tok-"+a.id] = engine.Token{ID: "tok-" + a.id, SceneID: "s",
			ActorID: a.id, X: int32(i)}
		if a.hotel {
			st.Conditions[a.id] = []engine.ActorCondition{{ID: "hotel"}}
		}
	}
	return st
}

func useGolf(rs *rules.Ruleset, st *engine.State, face int) ([]*vttv1.Envelope, error) {
	cmd := &vttv1.UseAbility{ActorId: "c1", AbilityId: "golf",
		TargetIds: []string{"t1"}}
	return rules.Resolve(rs, st, cmd, useRoller{face: face})
}

func mustUseGolf(t *testing.T, rs *rules.Ruleset, st *engine.State, face int) []*vttv1.Envelope {
	t.Helper()
	envs, err := useGolf(rs, st, face)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return envs
}

// useChanges answers each ResourceChanged of envs as actor, delta, new value.
func useChanges(envs []*vttv1.Envelope) [][3]any {
	var out [][3]any
	for _, env := range envs {
		if rc := env.GetResourceChanged(); rc != nil {
			out = append(out, [3]any{rc.GetActorId(), rc.GetDelta(), rc.GetNewValue()})
		}
	}
	return out
}

// useHotel answers what envs do to hotel, as "t1 applied" or "t1 removed",
// one after another, or "".
func useHotel(envs []*vttv1.Envelope) string {
	var out []string
	for _, env := range envs {
		if c := env.GetConditionApplied(); c.GetConditionId() == "hotel" {
			out = append(out, c.GetActorId()+" applied")
		}
		if c := env.GetConditionRemoved(); c.GetConditionId() == "hotel" {
			out = append(out, c.GetActorId()+" removed")
		}
	}
	return strings.Join(out, ", ")
}

// VTT-1183
func TestAnAbilityReadingADerivedValueCompiles(t *testing.T) {
	sums := []string{"@bravo", "sum(mike, quebec)"}
	for name, u := range map[string]useRuleset{
		"a scoped read of the caster and of the target": {tango: sums,
			roll: "1d20 + @caster.tango", vs: "@target.tango",
			deltas: []string{"0 - @caster.tango - @target.tango"}},
		"a bound number parameter": {tango: sums, roll: "1d20", stat: "tango"},
		"a threshold's when":       {tango: sums, when: "@tango - 5"},
	} {
		t.Run(name, func(t *testing.T) {
			rs := u.load(t)
			if rs.Compiled["golf"] == nil {
				t.Fatal("golf did not compile")
			}
		})
	}

	const golfFile = "rules: abilities/golf.json: field "
	asResource := `reads derived property "tango" as a resource`
	for name, c := range map[string]struct {
		u    useRuleset
		want string
	}{
		"the resource a use spends": {useRuleset{tango: sums, spends: "tango", cost: 1},
			golfFile + `"usage.limited.resource": ` + asResource},
		"the resource an outcome changes": {
			useRuleset{tango: sums, deltas: []string{"1"}, pool: "tango"},
			golfFile + `"compose[1].bind.pool": ` + asResource},
		"a current value in a two-actor position": {
			useRuleset{tango: sums, roll: "#caster.tango", vs: "1"},
			golfFile + `"compose[1].resolution.roll": ` + asResource},
		"a maximum in a two-actor position": {
			useRuleset{tango: sums, roll: "1", vs: "^target.tango"},
			golfFile + `"compose[1].resolution.vs": ` + asResource},
		"a current value in a threshold": {useRuleset{tango: sums, when: "#tango"},
			`rules: ruleset.json: field "properties[3].thresholds[0].when": ` +
				asResource},
		"a default maximum": {useRuleset{tango: sums, defaultMax: "@tango + 1"},
			`rules: ruleset.json: field "properties[3].default_max_expr": ` +
				`reads derived property "tango", and a default maximum reads ` +
				`only what a sheet holds`},
	} {
		t.Run("refused as "+name, func(t *testing.T) {
			rs, err := c.u.tryLoad(t)
			if rs != nil || err == nil || err.Error() != c.want {
				t.Fatalf("Load = %v, %v\nwant %s", rs, err, c.want)
			}
		})
	}
}

func useOutcome(t *testing.T, envs []*vttv1.Envelope) (string, int32, string) {
	t.Helper()
	used := envs[0].GetAbilityUsed()
	if used == nil || len(used.GetOutcomes()) != 1 {
		t.Fatalf("first event = %v, want an AbilityUsed with one outcome", envs[0])
	}
	o := used.GetOutcomes()[0]
	return o.GetResult(), o.GetTotal(), used.GetOutcomeSummary()
}

// VTT-1184
func TestMovingAReferenceOutOfASummedPlaceChangesTheOutcome(t *testing.T) {
	rs := useRuleset{tango: []string{"@bravo", "sum(mike, quebec)"},
		roll: "1d20 + @caster.alfa", vs: "@target.tango"}.load(t)
	for place, want := range map[string][2]string{
		"mike":  {"miss", "Golf on t1: miss (12 vs 14)"},
		"oscar": {"hit", "Golf on t1: hit (12 vs 10)"},
	} {
		t.Run("the reference in "+place, func(t *testing.T) {
			st := useState(
				useActor{id: "c1", numbers: map[string]int32{"alfa": 3}, victor: -1},
				useActor{id: "t1", numbers: map[string]int32{"bravo": 10}, victor: -1,
					refs: map[string]string{place: "echo"}})
			word, total, summary := useOutcome(t, mustUseGolf(t, rs, st, 9))
			if word != want[0] || total != 12 || summary != want[1] {
				t.Errorf("outcome = %q, %d, %q, want %q, 12, %q",
					word, total, summary, want[0], want[1])
			}
		})
	}
}

// VTT-1213
func TestADerivedValueMovesWithAResourceChangedEarlierInTheUse(t *testing.T) {
	st := useState(
		useActor{id: "c1", victor: 5, victorMax: 9},
		useActor{id: "t1", victor: 8, victorMax: 9})

	t.Run("a roll reads it after the use's cost is spent", func(t *testing.T) {
		rs := useRuleset{tango: []string{"#victor * 10"}, spends: "victor", cost: 2,
			roll: "1d20 + @caster.tango", vs: "@target.tango"}.load(t)
		word, total, summary := useOutcome(t, mustUseGolf(t, rs, st, 7))
		if word != "miss" || total != 37 || summary != "Golf on t1: miss (37 vs 80)" {
			t.Errorf("outcome = %q, %d, %q", word, total, summary)
		}
	})

	t.Run("an outcome reads it after the outcome before", func(t *testing.T) {
		rs := useRuleset{tango: []string{"#victor"},
			deltas: []string{"0 - 3", "0 - @target.tango + 1"}}.load(t)
		got := useChanges(mustUseGolf(t, rs, st, 1))
		want := [][3]any{{"t1", int32(-3), int32(5)}, {"t1", int32(-4), int32(1)}}
		if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("changes = %v, want %v", got, want)
		}
	})
}

// VTT-1185
func TestAThresholdReadsADerivedValueAfterTheUsesChanges(t *testing.T) {
	rs := useRuleset{tango: []string{"#victor * 2"}, when: "max(0, 5 - @tango)",
		deltas: []string{"@caster.alfa"}}.load(t)
	for name, c := range map[string]struct {
		delta, opening int32
		held           bool
		want           string
	}{
		"falls below": {delta: -4, opening: 6, want: "t1 applied"},
		"rises above": {delta: 4, opening: 2, held: true, want: "t1 removed"},
		"stays above": {delta: -1, opening: 6, want: ""},
		"stays below": {delta: 1, opening: 0, held: true, want: ""},
	} {
		t.Run("the value "+name, func(t *testing.T) {
			st := useState(
				useActor{id: "c1", numbers: map[string]int32{"alfa": c.delta}, victor: -1},
				useActor{id: "t1", victor: c.opening, victorMax: 9, hotel: c.held})
			if got := useHotel(mustUseGolf(t, rs, st, 1)); got != c.want {
				t.Errorf("hotel is %q, want %q", got, c.want)
			}
		})
	}
}

// VTT-1173
func TestAMaximumIsReadInAThresholdAndATwoActorExpression(t *testing.T) {
	t.Run("a threshold's when", func(t *testing.T) {
		rs := useRuleset{when: "^victor - 5", deltas: []string{"0 - 1"}}.load(t)
		for upper, want := range map[int32]string{10: "t1 applied", 5: ""} {
			st := useState(useActor{id: "c1", victor: -1},
				useActor{id: "t1", victor: 6, victorMax: upper})
			if got := useHotel(mustUseGolf(t, rs, st, 1)); got != want {
				t.Errorf("with a maximum of %d hotel is %q, want %q", upper, got, want)
			}
		}
	})

	t.Run("a two-actor expression", func(t *testing.T) {
		rs := useRuleset{roll: "1d20 + ^caster.victor", vs: "^target.victor",
			deltas: []string{"0 - ^target.victor + ^caster.victor"}}.load(t)
		st := useState(useActor{id: "c1", victor: 6, victorMax: 7},
			useActor{id: "t1", victor: 5, victorMax: 10})
		envs := mustUseGolf(t, rs, st, 2)
		word, total, summary := useOutcome(t, envs)
		if word != "miss" || total != 9 || summary != "Golf on t1: miss (9 vs 10)" {
			t.Errorf("outcome = %q, %d, %q", word, total, summary)
		}
		if got := useChanges(envs); len(got) != 1 ||
			got[0] != [3]any{"t1", int32(-3), int32(2)} {
			t.Errorf("changes = %v, want t1 by -3 to 2", got)
		}
	})

	const (
		noMax   = `actor "t1" holds resource "victor" with no maximum`
		notHeld = `actor "t1" holds no resource "victor"`
	)
	bare := useActor{id: "c1", victor: -1}
	for name, c := range map[string]struct {
		u      useRuleset
		caster useActor
		target useActor
		want   string
	}{
		"a vs, of a resource the target holds with no maximum": {
			useRuleset{roll: "1d20", vs: "^target.victor"},
			bare, useActor{id: "t1", victor: 5},
			`rules: resolve: ability "golf" resolution vs: ` + noMax},
		"a vs, of a resource the target does not hold": {
			useRuleset{roll: "1d20", vs: "^target.victor"},
			bare, useActor{id: "t1", victor: -1},
			`rules: resolve: ability "golf" resolution vs: ` + notHeld},
		"a roll, of a resource the caster holds with no maximum": {
			useRuleset{roll: "1d20 + ^caster.victor", vs: "1"},
			useActor{id: "c1", victor: 5}, useActor{id: "t1", victor: -1},
			`rules: resolve: ability "golf" resolution roll: ` +
				`actor "c1" holds resource "victor" with no maximum`},
		"an outcome, of a resource the target holds with no maximum": {
			useRuleset{deltas: []string{"0 - ^target.victor"}},
			bare, useActor{id: "t1", victor: 5},
			`rules: resolve: ability "golf" resource_change on "victor": ` + noMax},
		"a threshold, of a resource the holder holds with no maximum": {
			useRuleset{when: "^victor - 5", deltas: []string{"0 - 1"}},
			bare, useActor{id: "t1", victor: 6},
			`rules: resolve: threshold 0 on resource "victor": ` + noMax},
	} {
		t.Run("refused for "+name, func(t *testing.T) {
			envs, err := useGolf(c.u.load(t), useState(c.caster, c.target), 2)
			if envs != nil || err == nil || err.Error() != c.want {
				t.Errorf("Resolve = %v, %v\nwant %s", envs, err, c.want)
			}
		})
	}
}

// VTT-1186
func TestAUseReadingAnAbsentDerivedValueIsRefusedNamingWhatIsMissing(t *testing.T) {
	sum := []string{"@alfa + @bravo"}
	quotient := []string{"10 / @bravo"}
	spent := []string{"10 / #victor"}
	alfa := map[string]int32{"alfa": 1}
	both := map[string]int32{"alfa": 1, "bravo": 2}
	zero := map[string]int32{"alfa": 1, "bravo": 0}
	const (
		noBravo  = `the sheet holds no "bravo"`
		noMax    = `the sheet's resource "victor" has no maximum`
		byZero   = `part "part a" of "tango": rules: expr: division by zero`
		golfRoll = `rules: resolve: ability "golf" resolution roll: `
		golfVs   = `rules: resolve: ability "golf" resolution vs: `
		change   = `rules: resolve: ability "golf" resource_change on "victor": `
		crossing = `rules: resolve: threshold 0 on resource "victor": `
		c1Tango  = `actor "c1" has no value for derived property "tango": `
		t1Tango  = `actor "t1" has no value for derived property "tango": `
	)
	for name, c := range map[string]struct {
		u              useRuleset
		caster, target map[string]int32
		// targetMax is the maximum of the target's victor, the caster's being 9.
		targetMax int32
		want      string
	}{
		"a roll, of a key the caster lacks": {
			useRuleset{tango: sum, roll: "1d20 + @caster.tango", vs: "1",
				spends: "victor", cost: 1}, alfa, both, 9, golfRoll + c1Tango + noBravo},
		"a roll, of a part that cannot be evaluated": {
			useRuleset{tango: quotient, roll: "1d20 + @caster.tango", vs: "1"},
			zero, both, 9, golfRoll + c1Tango + byZero},
		"a roll, of a key the target lacks": {
			useRuleset{tango: sum, roll: "1d20 + @target.tango", vs: "1"},
			both, alfa, 9, golfRoll + t1Tango + noBravo},
		"a vs, of a key the target lacks": {
			useRuleset{tango: sum, roll: "1d20", vs: "@target.tango",
				spends: "victor", cost: 1}, both, alfa, 9, golfVs + t1Tango + noBravo},
		"a vs, of a key the caster lacks": {
			useRuleset{tango: sum, roll: "1d20", vs: "@caster.tango"},
			alfa, both, 9, golfVs + c1Tango + noBravo},
		"a vs, of a maximum the target's resource does not have": {
			useRuleset{tango: []string{"^victor"}, roll: "1d20", vs: "@target.tango"},
			both, both, 0, golfVs + t1Tango + noMax},
		"a vs through a bound number parameter": {
			useRuleset{tango: quotient, roll: "1d20", stat: "tango"}, both, zero, 9,
			golfVs + t1Tango + byZero},
		"a roll, of a value the use's cost makes a fault": {
			useRuleset{tango: spent, roll: "1d20 + @caster.tango", vs: "1",
				spends: "victor", cost: 5}, both, both, 9, golfRoll + c1Tango + byZero},
		"a vs, of a value the use's cost makes a fault": {
			useRuleset{tango: spent, roll: "1d20", vs: "@caster.tango",
				spends: "victor", cost: 5}, both, both, 9, golfVs + c1Tango + byZero},
		"an outcome, after the cost and an earlier outcome": {
			useRuleset{tango: sum, spends: "victor", cost: 1,
				deltas: []string{"0 - 1", "0 - @target.tango"}}, both, alfa, 9,
			change + t1Tango + noBravo},
		"an outcome, of the caster's": {
			useRuleset{tango: quotient, deltas: []string{"@caster.tango"}},
			zero, both, 9, change + c1Tango + byZero},
		"an outcome, of a maximum the target's resource does not have": {
			useRuleset{tango: []string{"^victor"}, deltas: []string{"@target.tango"}},
			both, both, 0, change + t1Tango + noMax},
		"a threshold, of a key the holder lacks": {
			useRuleset{tango: sum, when: "@tango", deltas: []string{"0 - 1"}},
			both, alfa, 9, crossing + t1Tango + noBravo},
		"a threshold, of a part that cannot be evaluated": {
			useRuleset{tango: quotient, when: "@tango", deltas: []string{"0 - 1"}},
			both, zero, 9, crossing + t1Tango + byZero},
		"a threshold, of a maximum the holder's resource does not have": {
			useRuleset{tango: []string{"^victor"}, when: "@tango",
				deltas: []string{"0 - 1"}}, both, both, 0, crossing + t1Tango + noMax},
		"a value read through another derived value": {
			useRuleset{tango: []string{"^victor"}, uniform: []string{"@tango * 2"},
				deltas: []string{"@target.uniform"}}, both, both, 0,
			change + `actor "t1" has no value for derived property "uniform": ` + noMax},
	} {
		t.Run(name, func(t *testing.T) {
			rs := c.u.load(t)
			st := useState(
				useActor{id: "c1", numbers: c.caster, victor: 5, victorMax: 9},
				useActor{id: "t1", numbers: c.target, victor: 5, victorMax: c.targetMax})
			before := st.Snapshot()
			envs, err := useGolf(rs, st, 3)
			if envs != nil || err == nil || err.Error() != c.want {
				t.Fatalf("Resolve = %v, %v\nwant %s", envs, err, c.want)
			}
			for id, a := range before.Actors {
				if !proto.Equal(a, st.Actors[id]) {
					t.Errorf("actor %s changed: %v, was %v", id, st.Actors[id], a)
				}
			}
		})
	}
}

// VTT-1188
func TestAUseOfADerivedValueLeavesNoDerivedKeyOnASheet(t *testing.T) {
	rs := useRuleset{tango: []string{"@bravo", "sum(mike, quebec)", "#victor"},
		uniform: []string{"@tango * 2"}, when: "max(0, 40 - @uniform)",
		roll: "1d20 + @caster.tango", vs: "@target.uniform",
		spends: "victor", cost: 1, deltas: []string{"0 - @caster.tango"}}.load(t)
	numbers := func() map[string]int32 { return map[string]int32{"bravo": 2} }
	st := useState(
		useActor{id: "c1", numbers: numbers(), victor: 5, victorMax: 9,
			refs: map[string]string{"mike": "echo"}},
		useActor{id: "t1", numbers: numbers(), victor: 9, victorMax: 9,
			refs: map[string]string{"mike": "foxtrot"}})
	envs := mustUseGolf(t, rs, st, 15)

	word, total, summary := useOutcome(t, envs)
	if word != "hit" || total != 25 || summary != "Golf on t1: hit (25 vs 24)" {
		t.Fatalf("outcome = %q, %d, %q", word, total, summary)
	}
	if got := useHotel(envs); got != "c1 applied, t1 applied" {
		t.Fatalf("hotel is %q, want it applied to c1 and then to t1", got)
	}
	for i, env := range envs {
		env.Sequence = int64(i + 1)
		if env.GetAbilityUsed() == nil && env.GetResourceChanged() == nil &&
			env.GetConditionApplied() == nil {
			t.Errorf("event %d is %v, which a use of golf does not append", i, env)
		}
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("apply event %d: %v", i, err)
		}
	}
	for id, a := range st.Actors {
		if !proto.Equal(&vttv1.Actor{Attributes: a.GetAttributes()},
			&vttv1.Actor{Attributes: numbers()}) {
			t.Errorf("actor %s holds the numbers %v, want bravo alone", id, a.GetAttributes())
		}
	}
	if got := st.Actors["t1"].GetResources()["victor"].GetCurrent(); got != 0 {
		t.Errorf("t1's victor is %d, want 0", got)
	}
}

// A use reads the computed value, never a sheet's own under a derived key.
func TestAUseReadsTheComputedValueNotASheetsOwnUnderADerivedKey(t *testing.T) {
	rs := useRuleset{tango: []string{"@bravo"}, when: "max(0, @tango - 50)",
		roll: "1d20 + @caster.tango", vs: "@target.tango",
		deltas: []string{"0 - @target.tango"}}.load(t)
	stray := func(bravo int32) map[string]int32 {
		return map[string]int32{"tango": 99, "bravo": bravo}
	}
	st := useState(useActor{id: "c1", numbers: stray(1), victor: -1},
		useActor{id: "t1", numbers: stray(4), victor: 9, victorMax: 9})
	envs := mustUseGolf(t, rs, st, 2)
	word, total, summary := useOutcome(t, envs)
	if word != "miss" || total != 3 || summary != "Golf on t1: miss (3 vs 4)" {
		t.Errorf("outcome = %q, %d, %q", word, total, summary)
	}
	if got := useChanges(envs); len(got) != 1 || got[0] != [3]any{"t1", int32(-4), int32(5)} {
		t.Errorf("changes = %v, want t1 by -4 to 5", got)
	}
	if got := useHotel(envs); got != "" {
		t.Errorf("hotel is %q: the threshold read the sheet's own value", got)
	}

	t.Run("a sheet's own value does not stand in for an absent one", func(t *testing.T) {
		st := useState(
			useActor{id: "c1", numbers: map[string]int32{"tango": 99}, victor: -1},
			useActor{id: "t1", numbers: stray(4), victor: 9, victorMax: 9})
		want := `rules: resolve: ability "golf" resolution roll: actor "c1" has ` +
			`no value for derived property "tango": the sheet holds no "bravo"`
		envs, err := useGolf(rs, st, 2)
		if envs != nil || err == nil || err.Error() != want {
			t.Errorf("Resolve = %v, %v\nwant %s", envs, err, want)
		}
	})
}

// VTT-1173
func TestEvalReadsAMaximumFromTheMaximaItIsHanded(t *testing.T) {
	held := rules.EvalContext{Maxima: map[string]int{"victor": 9},
		Resources: map[string]int{"victor": 4, "tango": 4},
		Attrs:     map[string]int{"victor": 2, "tango": 2}}
	other := rules.EvalContext{Maxima: map[string]int{"victor": 30}}
	item := map[string]int{"victor": 100}
	for _, c := range []struct {
		src  string
		want int
		msg  string
	}{
		{src: "^victor - #victor", want: 5},
		{src: "(^victor)d6", want: 27},
		{src: "^tango", msg: `rules: expr: resource "tango" has no maximum`},
		{src: "^quebec", msg: `rules: expr: unknown resource "quebec"`},
		{src: "^caster.victor", msg: "rules: expr: scoped reference " +
			"^caster.victor not allowed here: Eval is a single-actor position, " +
			"write a bare reference instead"},
	} {
		got, err := rules.Eval(mustParse(t, c.src), held, useRoller{face: 3})
		if got != c.want || (err == nil) != (c.msg == "") ||
			(err != nil && err.Error() != c.msg) {
			t.Errorf("Eval(%s) = %d, %v, want %d, %q", c.src, got, err, c.want, c.msg)
		}
	}
	for _, c := range []struct {
		src  string
		want int
		msg  string
	}{
		{src: "^caster.victor - #caster.victor", want: 5},
		{src: "^target.victor - ^caster.victor", want: 21},
		{src: "^caster.tango",
			msg: `rules: expr: resource "tango" has no maximum for caster`},
		{src: "^caster.quebec", msg: `rules: expr: unknown resource "quebec" for caster`},
		{src: "^target.tango", msg: `rules: expr: unknown resource "tango" for target`},
		{src: "^item.victor", msg: "rules: expr: resource reference ^item.victor " +
			"not allowed: an item holds number values only"},
	} {
		got, err := rules.EvalScoped(mustParse(t, c.src), held, other, item, nil)
		if got != c.want || (err == nil) != (c.msg == "") ||
			(err != nil && err.Error() != c.msg) {
			t.Errorf("EvalScoped(%s) = %d, %v, want %d, %q",
				c.src, got, err, c.want, c.msg)
		}
	}
}
