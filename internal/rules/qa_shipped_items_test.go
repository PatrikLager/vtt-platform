package rules_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qasiRulesets   = "../../rulesets"
	qasiShipped    = "../../rulesets/dnd45e-minimal"
	qasiNoForms    = "../../rulesets/tavern-brawl"
	qasiAdventures = "../../adventures"
	qasiTools      = "../../cmd/vtt/tools.json"
	qasiCaster     = "qasi-caster"
	qasiTarget     = "qasi-target"
	qasiScene      = "qasi-scene"
	qasiD20        = 10
	qasiStat       = 1
	qasiPool       = 500
	qasiReachCap   = 40
	qasiRefField   = "referenceId"
)

var (
	qasiInvented = []string{"zulu", "echo", "romeo", "sierra"}
	qasiTick     = regexp.MustCompile("`([^`]+)`|\\bthrough\\b|\\bnone\\b")
	qasiFence    = regexp.MustCompile("(?s)```json\n(.*?)```")
	qasiSpace    = regexp.MustCompile(`\s+`)
)

type qasiRoller struct {
	top   bool
	calls [][2]int
	sums  []int
}

func (r *qasiRoller) Roll(n, sides int) ([]int, int) {
	r.calls = append(r.calls, [2]int{n, sides})
	res, total := make([]int, n), 0
	for i := range res {
		switch {
		case r.top:
			res[i] = sides
		case n == 1 && sides == 20:
			res[i] = qasiD20
		default:
			res[i] = i%sides + 1
		}
		total += res[i]
	}
	r.sums = append(r.sums, total)
	return res, total
}

type qasiFixture struct {
	rs        *rules.Ruleset
	abilities string
	invented  map[string]string
	drawn     []string
}

type qasiUse struct {
	events []*vttv1.Envelope
	err    error
	roller *qasiRoller
}

type qasiSeen struct {
	bonus, added, reach int
	dice                [2]int
}

func qasiSorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func qasiLoadShipped(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qasiShipped)
	if err != nil {
		t.Fatalf("load %s: %v", qasiShipped, err)
	}
	return rs
}

func qasiDrawn(rs *rules.Ruleset) []string {
	used := map[string]bool{}
	for _, cp := range rs.Compiled {
		if cp.Item != nil {
			used[cp.Item.Form] = true
		}
	}
	var out []string
	for _, f := range rs.Forms {
		if used[f.Key] {
			out = append(out, f.Key)
		}
	}
	return out
}

func qasiForm(rs *rules.Ruleset, key string) rules.Form {
	for _, f := range rs.Forms {
		if f.Key == key {
			return f
		}
	}
	return rules.Form{}
}

func qasiEntriesOf(rs *rules.Ruleset, form string) []*rules.Entry {
	var out []*rules.Entry
	for _, id := range qasiSorted(rs.Catalogue) {
		if rs.Catalogue[id].Form == form {
			out = append(out, rs.Catalogue[id])
		}
	}
	return out
}

func qasiValues(rs *rules.Ruleset, form rules.Form) map[string]int {
	taken := map[string]map[int]bool{}
	for _, e := range qasiEntriesOf(rs, form.Key) {
		for k, v := range e.Values {
			if taken[k] == nil {
				taken[k] = map[int]bool{}
			}
			taken[k][v] = true
		}
	}
	used := map[int]bool{qasiStat: true, qasiD20: true}
	out := map[string]int{}
	for _, k := range form.Properties {
		v := 3
		for used[v] || taken[k][v] {
			v++
		}
		out[k], used[v] = v, true
	}
	return out
}

func qasiCopy(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "goldens" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatalf("copy %s: %v", src, err)
	}
}

func qasiLoad(t *testing.T) *qasiFixture {
	t.Helper()
	shipped := qasiLoadShipped(t)
	drawn := qasiDrawn(shipped)
	if len(drawn) == 0 || len(drawn) > len(qasiInvented) {
		t.Fatalf("the abilities draw the forms %v", drawn)
	}
	dir := t.TempDir()
	qasiCopy(t, qasiShipped, dir)
	invented := map[string]string{}
	for i, form := range drawn {
		id := qasiInvented[i]
		b, err := json.Marshal(map[string]any{
			"id": id, "name": id, "description": "An entry of the test's own.",
			"form": form, "values": qasiValues(shipped, qasiForm(shipped, form)),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "catalogue", id+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		invented[form] = id
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("load the copy with entries of the test's own: %v", err)
	}
	fx := &qasiFixture{rs: rs, invented: invented, drawn: drawn}
	for _, p := range rs.Places {
		if p.Abilities {
			fx.abilities = p.Key
			break
		}
	}
	if fx.abilities == "" {
		t.Fatal("no place holds abilities")
	}
	return fx
}

func qasiRef(place, entry string) string { return "qasi-" + place + "-" + entry }

func (fx *qasiFixture) sheet(items bool) map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	for id := range fx.rs.Compiled {
		refs[id] = &vttv1.Reference{EntryId: id, Place: fx.abilities}
	}
	if !items {
		return refs
	}
	for _, p := range fx.rs.Places {
		for _, form := range fx.drawn {
			if p.Abilities || !slices.Contains(p.Forms, form) {
				continue
			}
			for _, e := range qasiEntriesOf(fx.rs, form) {
				refs[qasiRef(p.Key, e.ID)] = &vttv1.Reference{EntryId: e.ID, Place: p.Key}
			}
		}
	}
	return refs
}

func qasiActor(rs *rules.Ruleset, id string, refs map[string]*vttv1.Reference) *vttv1.Actor {
	listed := map[string]bool{}
	for _, f := range rs.Forms {
		for _, k := range f.Properties {
			listed[k] = true
		}
	}
	a := &vttv1.Actor{
		ActorId: id, Name: id, References: refs,
		Attributes: map[string]int32{}, Resources: map[string]*vttv1.Resource{},
	}
	for _, p := range rs.Properties {
		switch {
		case p.Type == rules.PropertyResource:
			a.Resources[p.Key] = &vttv1.Resource{Current: qasiPool, Max: qasiPool}
		case !listed[p.Key]:
			a.Attributes[p.Key] = qasiStat
		}
	}
	return a
}

func qasiBoard(actors []*vttv1.Actor, xs []int) *engine.State {
	st := engine.NewState()
	st.Scenes[qasiScene] = engine.Scene{
		ID: qasiScene, Name: qasiScene, GridWidth: 64, GridHeight: 64,
		OpenDoors: map[string]bool{},
	}
	for i, a := range actors {
		tok := "qasi-token-" + a.GetActorId()
		st.Actors[a.GetActorId()] = a
		st.Tokens[tok] = engine.Token{
			ID: tok, SceneID: qasiScene, ActorID: a.GetActorId(),
			X: int32(xs[i]), Y: int32(i / 2),
		}
	}
	return st
}

func (fx *qasiFixture) use(refs map[string]*vttv1.Reference, ability, ref string, distance int) qasiUse {
	actors := []*vttv1.Actor{qasiActor(fx.rs, qasiCaster, refs), qasiActor(fx.rs, qasiTarget, nil)}
	st := qasiBoard(actors, []int{0, distance})
	r := &qasiRoller{}
	ev, err := rules.Resolve(fx.rs, st, &vttv1.UseAbility{
		ActorId: qasiCaster, AbilityId: ability, TargetIds: []string{qasiTarget}, ReferenceId: ref,
	}, r)
	return qasiUse{events: ev, err: err, roller: r}
}

func (fx *qasiFixture) reach(t *testing.T, refs map[string]*vttv1.Reference, ability, ref string) int {
	t.Helper()
	far := 0
	for d := 1; d <= qasiReachCap; d++ {
		if fx.use(refs, ability, ref, d).err != nil {
			continue
		}
		if far != d-1 {
			t.Errorf("%s through %s reaches %d squares but not %d", ability, ref, d, far+1)
		}
		far = d
	}
	return far
}

func (fx *qasiFixture) observe(t *testing.T, refs map[string]*vttv1.Reference, ability, ref string) qasiSeen {
	t.Helper()
	u := fx.use(refs, ability, ref, 1)
	if u.err != nil {
		t.Fatalf("%s through %s: %v", ability, ref, u.err)
	}
	au := u.events[0].GetAbilityUsed()
	if au == nil || len(au.GetOutcomes()) != 1 {
		t.Fatalf("%s through %s: first event %v", ability, ref, u.events[0])
	}
	harms := qasiHarms(fx.rs.Compiled[ability])
	if calls := u.roller.calls; len(calls) == 0 || calls[0] != [2]int{1, 20} || (len(calls) == 2) != harms || len(calls) > 2 {
		t.Fatalf("%s through %s rolled %v; want the resolution die, then the item's dice if it harms (%t)", ability, ref, calls, harms)
	}
	delta, n := 0, 0
	for _, e := range u.events {
		if rc := e.GetResourceChanged(); rc != nil && rc.GetActorId() == qasiTarget {
			if rc.GetBufferOf() != "" {
				delta += int(rc.GetChanged())
				continue
			}
			delta, n = delta+int(rc.GetDelta()), n+1
		}
	}
	if (n == 1) != harms || n > 1 {
		t.Fatalf("%s through %s changed the target %d times; want one change if it harms (%t)", ability, ref, n, harms)
	}
	seen := qasiSeen{
		bonus: int(au.GetOutcomes()[0].GetTotal()) - qasiD20 - qasiStat,
		reach: fx.reach(t, refs, ability, ref),
	}
	if harms {
		seen.dice, seen.added = u.roller.calls[1], -delta-u.roller.sums[1]
	}
	return seen
}

func qasiHarms(cp *rules.CompiledPower) bool {
	return slices.ContainsFunc(stepsOf[rules.EffectStep](cp), func(e rules.EffectStep) bool {
		return e.Effect == rules.EffectResourceChange
	})
}

func qasiKeyOf(values map[string]int, v int) string {
	var keys []string
	for k, x := range values {
		if x == v {
			keys = append(keys, k)
		}
	}
	if len(keys) != 1 {
		return ""
	}
	return keys[0]
}

func qasiSameBatch(a, b []*vttv1.Envelope) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := proto.Clone(a[i]).(*vttv1.Envelope), proto.Clone(b[i]).(*vttv1.Envelope)
		if u := x.GetAbilityUsed(); u != nil {
			u.ReferenceId = y.GetAbilityUsed().GetReferenceId()
		}
		if !proto.Equal(x, y) {
			return false
		}
	}
	return true
}

func qasiRefused(t *testing.T, u qasiUse, ability, ref, why string) {
	t.Helper()
	switch {
	case u.err == nil || len(u.events) != 0:
		t.Errorf("%s through %q (%s): %d events, err %v; want a refusal and no events",
			ability, ref, why, len(u.events), u.err)
	case !strings.Contains(u.err.Error(), qasiCaster) || !strings.Contains(u.err.Error(), ability):
		t.Errorf("%s through %q (%s): %q names not the actor and the ability", ability, ref, why, u.err)
	}
}

type qasiRoles struct{ bonus, count, sides, reach string }

// VTT-1519
func TestQASIEachItemAbilityReadsItsBonusDiceAndReachFromTheEntryItGoesThrough(t *testing.T) {
	fx := qasiLoad(t)
	refs := fx.sheet(true)
	found := map[string]qasiRoles{}
	for _, id := range qasiSorted(fx.rs.Compiled) {
		cp := fx.rs.Compiled[id]
		if cp.Item == nil {
			continue
		}
		t.Run(id, func(t *testing.T) {
			mine := fx.invented[cp.Item.Form]
			vals := fx.rs.Catalogue[mine].Values
			s := fx.observe(t, refs, id, qasiRef(cp.Item.Place, mine))
			r := qasiRoles{bonus: qasiKeyOf(vals, s.bonus), reach: qasiKeyOf(vals, s.reach)}
			keys := []string{r.bonus, r.reach}
			if qasiHarms(cp) {
				r.count, r.sides = qasiKeyOf(vals, s.dice[0]), qasiKeyOf(vals, s.dice[1])
				keys = append(keys, r.count, r.sides)
			}
			if slices.Contains(keys, "") || len(slices.Compact(slices.Sorted(slices.Values(keys)))) != len(keys) {
				t.Fatalf("through %s %v: bonus %d, dice %dd%d, reach %d; want values of the entry, each its own key",
					mine, vals, s.bonus, s.dice[0], s.dice[1], s.reach)
			}
			found[id] = r
			if cp.Targeting.RangeFrom != r.reach {
				t.Errorf("Targeting.RangeFrom %q; the reach behaves as the entry's %q", cp.Targeting.RangeFrom, r.reach)
			}
			entries := qasiEntriesOf(fx.rs, cp.Item.Form)
			if len(entries) < 2 {
				t.Fatalf("form %s has %d entries; two whose values differ are needed", cp.Item.Form, len(entries))
			}
			for _, e := range entries {
				got := fx.observe(t, refs, id, qasiRef(cp.Item.Place, e.ID))
				want := [2]int{e.Values[r.count], e.Values[r.sides]}
				if got.bonus != e.Values[r.bonus] || got.dice != want || got.reach != e.Values[r.reach] {
					t.Errorf("through %s %v: bonus %d, dice %v, reach %d; want %d, %v, %d",
						e.ID, e.Values, got.bonus, got.dice, got.reach, e.Values[r.bonus], want, e.Values[r.reach])
				}
				if got.added != s.added {
					t.Errorf("through %s the ability adds %d to its dice, through %s %d", e.ID, got.added, mine, s.added)
				}
			}
		})
	}
	if len(found) == 0 {
		t.Fatal("no ability names an item")
	}
	qasiRolesAgree(t, fx, found)
}

func qasiRolesAgree(t *testing.T, fx *qasiFixture, found map[string]qasiRoles) {
	t.Helper()
	var first qasiRoles
	reachOf := map[string]string{}
	for i, id := range qasiSorted(found) {
		r, form := found[id], fx.rs.Compiled[id].Item.Form
		if i == 0 {
			first = r
		}
		if r.bonus != first.bonus || r.count != "" && (r.count != first.count || r.sides != first.sides) {
			t.Errorf("%s reads bonus, count and die from %v; %s from %v", id, r, qasiSorted(found)[0], first)
		}
		if k, ok := reachOf[form]; ok && k != r.reach {
			t.Errorf("abilities of form %s reach as far as %q and %q", form, k, r.reach)
		}
		reachOf[form] = r.reach
	}
	for _, form := range fx.drawn {
		props := qasiForm(fx.rs, form).Properties
		for _, k := range []string{first.bonus, first.count, first.sides} {
			if !slices.Contains(props, k) {
				t.Errorf("form %s lists no %q, which every item ability reads", form, k)
			}
		}
		for _, other := range fx.drawn {
			if other != form && slices.Contains(qasiForm(fx.rs, other).Properties, reachOf[form]) {
				t.Errorf("form %s lists %q, the reach of form %s; each form holds its own", other, reachOf[form], form)
			}
		}
	}
}

// VTT-1519
func TestQASIAnItemAbilityReadsTheEntryAndNothingElseOfTheSheet(t *testing.T) {
	fx := qasiLoad(t)
	full := fx.sheet(true)
	n := 0
	for _, id := range qasiSorted(fx.rs.Compiled) {
		cp := fx.rs.Compiled[id]
		if cp.Item == nil {
			continue
		}
		for _, e := range qasiEntriesOf(fx.rs, cp.Item.Form) {
			ref, twin := qasiRef(cp.Item.Place, e.ID), "qasi-twin-"+e.ID
			doubled, alone := fx.sheet(true), fx.sheet(false)
			doubled[twin] = &vttv1.Reference{EntryId: e.ID, Place: cp.Item.Place}
			alone[ref] = full[ref]
			a, b, c := fx.use(full, id, ref, 1), fx.use(doubled, id, twin, 1), fx.use(alone, id, ref, 1)
			if a.err != nil || b.err != nil || c.err != nil {
				t.Errorf("%s through %s: %v / %v / %v", id, e.ID, a.err, b.err, c.err)
				continue
			}
			if !qasiSameBatch(a.events, b.events) || !qasiSameBatch(a.events, c.events) {
				t.Errorf("%s through %s: the batch changes with the reference's id or the rest of the sheet", id, e.ID)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("no item ability was used")
	}
}

// VTT-1519 VTT-1090 VTT-1144
func TestQASIAnItemAbilityThroughNoFittingReferenceIsRefused(t *testing.T) {
	fx := qasiLoad(t)
	refs := fx.sheet(true)
	for _, id := range qasiSorted(fx.rs.Compiled) {
		cp := fx.rs.Compiled[id]
		if cp.Item == nil {
			continue
		}
		t.Run(id, func(t *testing.T) {
			fit := qasiRef(cp.Item.Place, fx.invented[cp.Item.Form])
			if u := fx.use(refs, id, fit, 1); u.err != nil {
				t.Fatalf("through the fitting %s: %v", fit, u.err)
			}
			bad := map[string]string{
				"":            "naming no reference",
				"qasi-absent": "a reference the sheet does not hold",
				id:            "the ability's own reference, in the place holding abilities",
			}
			kinds := map[string]bool{}
			for ref, r := range refs {
				e := fx.rs.Catalogue[r.GetEntryId()]
				switch {
				case e == nil:
				case r.GetPlace() != cp.Item.Place && e.Form == cp.Item.Form:
					bad[ref], kinds["place"] = "in another place", true
				case r.GetPlace() == cp.Item.Place && e.Form != cp.Item.Form:
					bad[ref], kinds["form"] = "an entry of another form", true
				}
			}
			if !kinds["place"] || !kinds["form"] {
				t.Fatalf("the sheet holds no reference in another place or of another form: %v", kinds)
			}
			for _, ref := range qasiSorted(bad) {
				qasiRefused(t, fx.use(refs, id, ref, 1), id, ref, bad[ref])
			}
		})
	}
}

// VTT-1519 VTT-1090
func TestQASIAnAbilityThatNamesNoItemReadsNothingOfOne(t *testing.T) {
	fx := qasiLoad(t)
	full, bare := fx.sheet(true), fx.sheet(false)
	n := 0
	for _, id := range qasiSorted(fx.rs.Compiled) {
		cp := fx.rs.Compiled[id]
		if cp.Item != nil {
			continue
		}
		n++
		t.Run(id, func(t *testing.T) {
			if cp.Targeting.RangeFrom != "" {
				t.Errorf("Targeting.RangeFrom %q for an ability that names no item", cp.Targeting.RangeFrom)
			}
			chooses := slices.ContainsFunc(stepsOf[rules.InputStep](cp), func(s rules.InputStep) bool { return s.Input == "item" })
			reached := 0
			for d := 0; d <= qasiReachCap; d++ {
				a, b := fx.use(full, id, "", d), fx.use(bare, id, "", d)
				if (a.err == nil) != (b.err == nil) || !chooses && !qasiSameBatch(a.events, b.events) {
					t.Errorf("at %d squares the use changes with the entries the sheet holds: %v / %v", d, a.err, b.err)
				}
				if a.err == nil {
					reached++
				}
			}
			if reached == 0 {
				t.Fatal("the ability reaches no square")
			}
			for _, ref := range qasiSorted(full) {
				if fx.rs.Catalogue[full[ref].GetEntryId()] != nil {
					qasiRefused(t, fx.use(full, id, ref, 1), id, ref, "a reference for an ability naming no item")
				}
			}
		})
	}
	if n == 0 {
		t.Fatal("every ability names an item")
	}
}

// VTT-1519
func TestQASIEveryResolvingAbilityNamesItsItemDrawnFromOnePlaceOfEveryDrawnForm(t *testing.T) {
	rs := qasiLoadShipped(t)
	place := ""
	for _, id := range qasiSorted(rs.Compiled) {
		cp := rs.Compiled[id]
		if compares := len(stepsOf[rules.CompareStep](cp)) > 0; compares != (cp.Item != nil) {
			t.Errorf("%s: a compare step %t, an item %t", id, compares, cp.Item != nil)
		}
		if cp.Item == nil {
			continue
		}
		if place == "" {
			place = cp.Item.Place
		} else if cp.Item.Place != place {
			t.Errorf("%s draws from %s, another item ability from %s", id, cp.Item.Place, place)
		}
	}
	drawn := qasiDrawn(rs)
	if len(drawn) < 2 {
		t.Fatalf("the item abilities draw the forms %v; D14 splits them", drawn)
	}
	holders := 0
	for _, p := range rs.Places {
		if p.Abilities || !qasiListsAll(p.Forms, drawn) {
			if p.Key == place {
				t.Errorf("%s, the place every item ability draws from, lists %v of %v", place, p.Forms, drawn)
			}
			continue
		}
		holders++
	}
	if holders < 2 {
		t.Errorf("%d places hold every drawn form; D14 has the drawn place and one other", holders)
	}
	var abilities []rules.Place
	for _, p := range rs.Places {
		if p.Abilities {
			abilities = append(abilities, p)
		}
	}
	if len(abilities) != 1 || abilities[0].Copies || len(abilities[0].Forms) != 0 {
		t.Errorf("places holding abilities %+v; D14 has one, each ability once", abilities)
	}
	if rs.Version != "6" {
		t.Errorf("version %q, want 6", rs.Version)
	}
	other, err := rules.Load(qasiNoForms)
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Places) != 1 || !other.Places[0].Abilities || other.Version != "3" {
		t.Errorf("%s: places %+v, version %q; D14 gives one place of abilities, and the version is 3",
			other.ID, other.Places, other.Version)
	}
}

func qasiListsAll(have, want []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}

func qasiSection(guide, heading string) string {
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	var out []string
	in := false
	for _, l := range strings.Split(guide, "\n") {
		if !in {
			in = strings.TrimSpace(l) == heading
			continue
		}
		rest := strings.TrimLeft(l, "#")
		if n := len(l) - len(rest); n > 0 && n <= level && strings.HasPrefix(rest, " ") {
			break
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// VTT-1144
func TestQASIEachGuideSaysHowASheetHoldsAnAbility(t *testing.T) {
	dirs, err := os.ReadDir(qasiRulesets)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range dirs {
		dir := filepath.Join(qasiRulesets, d.Name())
		if _, err := os.Stat(filepath.Join(dir, "ruleset.json")); err != nil {
			continue
		}
		n++
		t.Run(d.Name(), func(t *testing.T) { qasiHoldsAnAbility(t, dir) })
	}
	if n == 0 {
		t.Fatal("no ruleset found")
	}
}

func qasiHoldsAnAbility(t *testing.T, dir string) {
	t.Helper()
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	guide := qasiSpace.ReplaceAllString(rs.Guide, " ")
	var held []string
	for _, p := range rs.Places {
		if p.Abilities {
			held = append(held, p.Key)
		}
	}
	if len(held) == 0 {
		t.Fatal("no place holds abilities")
	}
	for _, k := range held {
		if !strings.Contains(guide, "`references` in `"+k+"`") {
			t.Errorf("the guide does not say an actor's abilities are its references in %s", k)
		}
		if rs.ReferenceFault("qasi-nothing", &vttv1.Reference{EntryId: "qasi-nothing", Place: k}) == nil {
			t.Errorf("a reference in %s naming no ability fits", k)
		}
	}
	if !strings.Contains(guide, "the reference's id the ability's id") {
		t.Error("the guide does not say a reference's id is its ability's")
	}
	for _, id := range qasiSorted(rs.Compiled) {
		cp := rs.Compiled[id]
		cmd := &vttv1.UseAbility{ActorId: qasiCaster, AbilityId: id, TargetIds: []string{qasiTarget}}
		refs := map[string]*vttv1.Reference{id: {EntryId: id, Place: held[0]}}
		if cp.Item != nil {
			entries := qasiEntriesOf(rs, cp.Item.Form)
			if len(entries) == 0 {
				t.Fatalf("%s draws %s, of which the catalogue holds nothing", id, cp.Item.Form)
			}
			refs["qasi-item"] = &vttv1.Reference{EntryId: entries[0].ID, Place: cp.Item.Place}
			cmd.ReferenceId = "qasi-item"
		}
		if err := rs.UseFault(qasiActor(rs, qasiCaster, refs), cmd); err != nil {
			t.Errorf("%s, held by reference in %s: %v", id, held[0], err)
		}
		delete(refs, id)
		if rs.UseFault(qasiActor(rs, qasiCaster, refs), cmd) == nil {
			t.Errorf("%s, held by no reference, is not refused", id)
		}
	}
}

type qasiToolDef struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	} `json:"inputSchema"`
}

func qasiTool(t *testing.T, name string) qasiToolDef {
	t.Helper()
	b, err := os.ReadFile(qasiTools)
	if err != nil {
		t.Fatal(err)
	}
	var tools []qasiToolDef
	if err := json.Unmarshal(b, &tools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("%s publishes no %s", qasiTools, name)
	return qasiToolDef{}
}

type qasiStatblock struct {
	actor *vttv1.Actor
	lists string
}

func qasiStatblocks(t *testing.T, rs *rules.Ruleset) ([]qasiStatblock, *engine.State) {
	t.Helper()
	sec := qasiSection(rs.Guide, "## Reference statblocks")
	idx := qasiFence.FindAllStringSubmatchIndex(sec, -1)
	if len(idx) == 0 || len(idx) > 4 {
		t.Fatalf("the guide's statblocks: %d blocks", len(idx))
	}
	var out []qasiStatblock
	var actors []*vttv1.Actor
	var xs []int
	for i, m := range idx {
		a := &vttv1.Actor{}
		if err := protojson.Unmarshal([]byte(sec[m[2]:m[3]]), a); err != nil {
			t.Fatalf("statblock %d: %v", i, err)
		}
		end := len(sec)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		out = append(out, qasiStatblock{actor: a, lists: sec[m[1]:end]})
		actors, xs = append(actors, a), append(xs, i%2)
	}
	return out, qasiBoard(actors, xs)
}

// VTT-1144
func TestQASIGuideSaysWhichFormEachAbilityDraws(t *testing.T) {
	rs := qasiLoadShipped(t)
	forms := map[string]bool{}
	for _, f := range rs.Forms {
		forms[f.Key] = true
	}
	named := map[string]string{}
	paras := 0
	for _, p := range strings.Split(rs.Guide, "\n\n") {
		if !strings.Contains(qasiSpace.ReplaceAllString(p, " "), "draws none") {
			continue
		}
		paras++
		var pending []string
		for _, m := range qasiTick.FindAllStringSubmatch(p, -1) {
			switch {
			case rs.Compiled[m[1]] != nil:
				pending = append(pending, m[1])
			case forms[m[1]] || m[0] == "none":
				for _, id := range pending {
					if was, ok := named[id]; ok && was != m[1] {
						t.Errorf("the guide says %s draws %q and %q", id, was, m[1])
					}
					named[id] = m[1]
				}
				pending = nil
			}
		}
	}
	if paras == 0 {
		t.Fatal("no paragraph of the guide says which ability draws none")
	}
	for _, id := range qasiSorted(rs.Compiled) {
		want := ""
		if it := rs.Compiled[id].Item; it != nil {
			want = it.Form
		}
		if got, ok := named[id]; !ok || got != want {
			t.Errorf("the guide says %s draws %q (said: %t); it draws %q", id, got, ok, want)
		}
	}
}

// VTT-1144
func TestQASIGuideStatblocksUseEachAbilityThroughTheReferenceTheGuideNames(t *testing.T) {
	rs := qasiLoadShipped(t)
	blocks, st := qasiStatblocks(t, rs)
	pairs := 0
	for i, b := range blocks {
		target := blocks[(i+1)%len(blocks)].actor.GetActorId()
		var pending []string
		awaiting := false
		for _, m := range qasiTick.FindAllStringSubmatch(b.lists, -1) {
			switch {
			case m[0] == "through":
				awaiting = true
			case awaiting && (m[1] != "" || m[0] == "none"):
				for _, id := range pending {
					qasiGuideUse(t, rs, st, b.actor, id, m[1], target)
					pairs++
				}
				pending, awaiting = nil, false
			case rs.Compiled[m[1]] != nil:
				pending = append(pending, m[1])
			}
		}
	}
	if pairs == 0 {
		t.Fatal("no statblock's list says which reference an ability goes through")
	}
}

func qasiGuideUse(t *testing.T, rs *rules.Ruleset, st *engine.State, a *vttv1.Actor, id, ref, target string) {
	t.Helper()
	cp := rs.Compiled[id]
	if (ref == "") != (cp.Item == nil) {
		t.Errorf("%s: the guide says %s goes through %q; it names item %v", a.GetActorId(), id, ref, cp.Item)
		return
	}
	cmd := &vttv1.UseAbility{ActorId: a.GetActorId(), AbilityId: id, TargetIds: []string{qasiAimed(cp, a, target)}, ReferenceId: ref}
	if _, err := rules.Resolve(rs, st, cmd, &qasiRoller{top: true}); err != nil {
		t.Errorf("%s: %s through %q, as the guide says: %v", a.GetActorId(), id, ref, err)
	}
}

// VTT-1144
func TestQASIGuideUseAbilityExampleIsTheToolsAndTheServers(t *testing.T) {
	rs := qasiLoadShipped(t)
	sec := qasiSection(rs.Guide, "### use_ability")
	m := qasiFence.FindStringSubmatch(sec)
	if m == nil {
		t.Fatal("the guide's use_ability has no example")
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m[1]), &keys); err != nil {
		t.Fatal(err)
	}
	tool := qasiTool(t, "use_ability")
	for k := range keys {
		if _, ok := tool.InputSchema.Properties[k]; !ok {
			t.Errorf("the example's %q is no field of the published use_ability", k)
		}
	}
	for _, k := range tool.InputSchema.Required {
		if _, ok := keys[k]; !ok {
			t.Errorf("the example leaves out the required %q", k)
		}
	}
	_, published := tool.InputSchema.Properties[qasiRefField]
	_, inExample := keys[qasiRefField]
	if !published || slices.Contains(tool.InputSchema.Required, qasiRefField) || !inExample ||
		!strings.Contains(sec, "`"+qasiRefField+"`") {
		t.Errorf("%s: published %t, required %v, in the example %t; the guide calls it optional and names it",
			qasiRefField, published, tool.InputSchema.Required, inExample)
	}
	cmd := &vttv1.UseAbility{}
	if err := protojson.Unmarshal([]byte(m[1]), cmd); err != nil {
		t.Fatal(err)
	}
	_, st := qasiStatblocks(t, rs)
	ev, err := rules.Resolve(rs, st, cmd, &qasiRoller{top: true})
	if err != nil {
		t.Fatalf("the guide's example: %v", err)
	}
	qasiWorkedExample(t, rs, ev)
	qasiExampleRefusals(t, rs, st, cmd)
}

func qasiWorkedExample(t *testing.T, rs *rules.Ruleset, ev []*vttv1.Envelope) {
	t.Helper()
	var recorded []string
	for _, r := range ev[0].GetAbilityUsed().GetRolls() {
		recorded = append(recorded, r.GetExpression())
	}
	n := 0
	for _, m := range qasiTick.FindAllStringSubmatch(qasiSection(rs.Guide, "## A worked example"), -1) {
		if !strings.Contains(m[1], "@item.") {
			continue
		}
		n++
		if !slices.ContainsFunc(recorded, func(e string) bool { return strings.Contains(e, m[1]) }) {
			t.Errorf("the worked example's %q is in no recorded roll of the example: %q", m[1], recorded)
		}
	}
	if n == 0 {
		t.Fatal("the worked example quotes no expression reading the item")
	}
}

func qasiExampleRefusals(t *testing.T, rs *rules.Ruleset, st *engine.State, cmd *vttv1.UseAbility) {
	t.Helper()
	item := rs.Compiled[cmd.GetAbilityId()].Item
	if item == nil {
		t.Fatalf("the example's %s names no item", cmd.GetAbilityId())
	}
	bad := []string{""}
	for ref, r := range st.Actors[cmd.GetActorId()].GetReferences() {
		if e := rs.Catalogue[r.GetEntryId()]; e != nil && r.GetPlace() == item.Place && e.Form != item.Form {
			bad = append(bad, ref)
		}
	}
	if len(bad) < 2 {
		t.Fatalf("the example's caster holds nothing of another form than %s", item.Form)
	}
	for _, ref := range bad {
		c := proto.Clone(cmd).(*vttv1.UseAbility)
		c.ReferenceId = ref
		ev, err := rules.Resolve(rs, st, c, &qasiRoller{top: true})
		if err == nil || len(ev) != 0 {
			t.Errorf("the example through %q: %d events, err %v; the guide says it is refused", ref, len(ev), err)
		}
	}
}

type qasiActorFile struct {
	ActorID    string           `json:"actor_id"`
	Attributes map[string]int32 `json:"attributes"`
	Resources  map[string]struct {
		Current int32 `json:"current"`
		Max     int32 `json:"max"`
	} `json:"resources"`
	References map[string]struct {
		EntryID string `json:"entry_id"`
		Place   string `json:"place"`
		State   string `json:"state"`
	} `json:"references"`
}

func qasiAdventureActors(t *testing.T, rs *rules.Ruleset) []*vttv1.Actor {
	t.Helper()
	dirs, err := os.ReadDir(qasiAdventures)
	if err != nil {
		t.Fatal(err)
	}
	var out []*vttv1.Actor
	for _, d := range dirs {
		var adv struct {
			Ruleset string `json:"ruleset"`
		}
		b, err := os.ReadFile(filepath.Join(qasiAdventures, d.Name(), "adventure.json"))
		if err != nil || json.Unmarshal(b, &adv) != nil || adv.Ruleset != rs.ID {
			continue
		}
		files, err := filepath.Glob(filepath.Join(qasiAdventures, d.Name(), "actors", "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			out = append(out, qasiActorOf(t, f))
		}
	}
	return out
}

func qasiActorOf(t *testing.T, path string) *vttv1.Actor {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var af qasiActorFile
	if err := json.Unmarshal(b, &af); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	a := &vttv1.Actor{
		ActorId: af.ActorID, Attributes: af.Attributes,
		Resources: map[string]*vttv1.Resource{}, References: map[string]*vttv1.Reference{},
	}
	for k, r := range af.Resources {
		a.Resources[k] = &vttv1.Resource{Current: r.Current, Max: r.Max}
	}
	for k, r := range af.References {
		a.References[k] = &vttv1.Reference{EntryId: r.EntryID, Place: r.Place, State: r.State}
	}
	return a
}

// VTT-1519
func TestQASIAdventureActorsUseEveryAbilityTheyHoldThroughTheirSheet(t *testing.T) {
	rs := qasiLoadShipped(t)
	actors := qasiAdventureActors(t, rs)
	if len(actors) < 2 || len(actors) > 4 {
		t.Fatalf("%d actors in the adventures played under %s", len(actors), rs.ID)
	}
	xs := make([]int, len(actors))
	for i := range xs {
		xs[i] = i % 2
	}
	st := qasiBoard(actors, xs)
	uses := 0
	for i, a := range actors {
		target := actors[(i+1)%len(actors)].GetActorId()
		for _, refID := range qasiSorted(a.GetReferences()) {
			r := a.GetReferences()[refID]
			if p := rs.Place(r.GetPlace()); p == nil || !p.Abilities {
				continue
			}
			if refID != r.GetEntryId() || rs.Compiled[refID] == nil {
				t.Errorf("%s: reference %q names %q; each names its ability under the ability's id",
					a.GetActorId(), refID, r.GetEntryId())
				continue
			}
			if qasiUsable(rs, st, a, refID, target) == 0 {
				t.Errorf("%s holds %s and can make it through nothing on its sheet", a.GetActorId(), refID)
			}
			uses++
		}
	}
	if uses == 0 {
		t.Fatal("no actor holds an ability")
	}
}

func qasiAimed(cp *rules.CompiledPower, a *vttv1.Actor, target string) string {
	if cp.Targeting.Range == 0 && cp.Targeting.RangeFrom == "" {
		return a.GetActorId()
	}
	return target
}

func qasiUsable(rs *rules.Ruleset, st *engine.State, a *vttv1.Actor, id, target string) int {
	cands := []string{""}
	if rs.Compiled[id].Item != nil {
		cands = qasiSorted(a.GetReferences())
	}
	ok := 0
	for _, ref := range cands {
		aimed := []string{qasiAimed(rs.Compiled[id], a, target)}
		cmd := &vttv1.UseAbility{ActorId: a.GetActorId(), AbilityId: id, TargetIds: aimed, ReferenceId: ref}
		if _, err := rules.Resolve(rs, st, cmd, &qasiRoller{top: true}); err == nil {
			ok++
		}
	}
	return ok
}
