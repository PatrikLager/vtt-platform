// Package conformance is the P4 proof harness (ruleset-interpreter spec
// §8): Run validates that a ruleset directory conforms to the platform's
// contract with `internal/rules` — schema + cross-reference loading
// succeeds (Load), every declared ability resolves against a generic
// fixture actor built from the ruleset alone (the "smoke" pass), and every
// declared ability ships at least one golden under goldens/*.json, for each
// of which a fixed-seed roll sequence reproduces its exact recorded event
// batch (or exact rejection). Run knows nothing about any specific game
// system: it is driven entirely by what Load returns and by data the
// ruleset itself ships, so the SAME Run(dir) call is the conformance gate
// for tavern-brawl, 5b's dnd45e-minimal, or any future ruleset — this
// genericity, not any one ruleset's content, is the P4 proof.
//
// # Golden fixture format (owned by this package, not part of the ruleset
// format itself — see format.go/load.go for that)
//
// Each rulesets/<id>/goldens/*.json names one resolution scenario:
//
//	{
//	  "name": "fists-hit",
//	  "ability_id": "fists",
//	  "scene": "tavern",                  // optional, defaults to "scene"
//	  "actors": [
//	    {"id": "brawler", "x": 0, "y": 0, "attributes": {"brawn": 3},
//	     "resources": {"drink": {"current": 0, "max": 3, "min": 0}},  // min optional
//	     "references": {"...": {"entry_id": "...", "place": "...", "state": "...", "tally": 0}},  // optional
//	     "categories": {"...": "..."}, "per_value": {"...": {"...": 0}}}  // optional
//	  ],
//	  "conditions": [{"actor_id": "...", "condition_id": "..."}],  // optional pre-existing conditions
//	  "actor_id": "brawler",
//	  "reference_id": "...",               // optional: which of the actor's
//	                                       // references the use goes through
//	  "target_ids": ["patron"],
//	  "rolls": [{"results": [15]}],        // one entry per dice term Resolve
//	                                       // rolls (an expression with two
//	                                       // dice terms takes two), in the
//	                                       // order the procedure's roll
//	                                       // steps run
//	  "replies": [{"option": "..."}],      // optional: one for each question
//	                                       // the use asks, in order, holding
//	                                       // option, options, number, target_id,
//	                                       // text or reference_id
//	  "stances": [{"team": "...", "toward": "...", "is": "enemy"}],  // optional:
//	                                       // how the teams the actors name
//	                                       // under "team" stand, each way
//	  "want_error": "",                    // set XOR want_events, never both
//	  "want_events": [
//	    {"type": "AbilityUsed", "actor_id": "...", "ability_id": "...",
//	     "target_ids": ["..."], "rolls": [...], "outcome_summary": "...",
//	     "compared": [{"target_id": "...", "total": 0}],
//	     "lookups": [{"chart": "...", "word": "...", "numbers": {"...": 0}}]},
//	    {"type": "ResourceChanged", "actor_id": "...", "resource": "...",
//	     "delta": 0, "new_value": 0, "reason": "...",
//	     "changed": 0,                     // optional: the whole delta when left out
//	     "buffer_of": "...", "spilled_from": "..."},  // each optional
//	    {"type": "ReferenceAdded", "actor_id": "...", "reference_id": "...",
//	     "entry_id": "...", "place": "...", "state": "...", "tally": 0},
//	                                       // ReferenceChanged holds no entry_id,
//	                                       // ReferenceRemoved the two ids alone
//	    {"type": "ConditionApplied", "actor_id": "...",
//	     "condition_id": "...", "source": "..."},
//	    {"type": "ConditionRemoved", "actor_id": "...",
//	     "condition_id": "...", "reason": "..."}
//	  ]
//	}
//
// A golden with want_error set expects Resolve to return a clean error
// containing that substring and a nil event slice; one with want_events
// set (want_error empty) expects Resolve to succeed and produce EXACTLY
// that ordered batch, in the fields compareOneEvent reads. For a use that
// asks, either is what the last reply answers, the UseReplied left out, and a
// golden with a reply too few or too many fails.
package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Run validates the ruleset directory at dir: nil means it loads, each ability
// resolves against a fixture actor built from the ruleset alone and ships at
// least one golden under goldens/*.json, each reproducing exactly, and a compiled
// golden under goldens/compiled/; an item ability resolves, and every arm it
// does not take runs, through each entry of its form; and both fixture
// actors compute every derived property (VTT-1096, VTT-1349, VTT-1216).
func Run(dir string) error {
	rs, err := rules.Load(dir)
	if err != nil {
		return fmt.Errorf("conformance: %s: load: %w", dir, err)
	}
	if err := smokeTest(rs); err != nil {
		return fmt.Errorf("conformance: %s: %w", dir, err)
	}
	if err := runGoldens(dir, rs); err != nil {
		return fmt.Errorf("conformance: %s: %w", dir, err)
	}
	if err := runCompiledGoldens(dir, rs); err != nil {
		return fmt.Errorf("conformance: %s: %w", dir, err)
	}
	return nil
}

// --- smoke pass: every declared ability resolves against a fixture actor
// built from the ruleset alone ---

const (
	fixtureSceneID  = "conformance-scene"
	fixtureCasterID = "conformance-caster"
	fixtureTargetID = "conformance-target"

	// fixturePlaceholder is every number property's value on the generated
	// fixture actors: arbitrary, but generous enough that a roll of a d20
	// plus one number against another usually clears it.
	fixturePlaceholder = int32(10)

	// fixtureResourceFallbackMax is used for a resource whose
	// default_max_expr is absent or not positive — generous enough to cover
	// any at-will ability's resource_change and any limited-use ability's
	// cost in a reasonably-designed ruleset.
	fixtureResourceFallbackMax = int32(1000)
)

// smokeRoller always rolls the minimum face value — deterministic and
// bounded, so the smoke pass never depends on randomness; it exists only
// to let dice-bearing expressions evaluate at all, not to pin any specific
// numeric outcome (that's the golden fixtures' job).
type smokeRoller struct{}

func (smokeRoller) Roll(n, sides int) ([]int, int) {
	res := make([]int, n)
	for i := range res {
		res[i] = 1
	}
	return res, n
}

func smokeTest(rs *rules.Ruleset) error {
	ids := make([]string, 0, len(rs.Compiled))
	for id := range rs.Compiled {
		ids = append(ids, id)
	}
	sort.Strings(ids) // deterministic order; map iteration never leaks out

	for _, id := range ids {
		cp := rs.Compiled[id]
		st, unheld := buildFixtureState(rs, cp)
		if err := unheldRead(rs, cp, st, unheld); err != nil {
			return fmt.Errorf("ability %q failed to resolve against the generated fixture actor: %w", id, err)
		}
		// Name no reference for an ability that draws no item: ItemFault refuses one.
		if cp.Item == nil {
			if err := smokeUse(rs, st, id, ""); err != nil {
				return fmt.Errorf("ability %q failed to resolve against the generated fixture actor: %w", id, err)
			}
			continue
		}
		// VTT-1096
		for _, entry := range entriesOf(rs, cp.Item.Form) {
			if err := smokeUse(rs, st, id, fixtureReferenceID(cp.Item.Place, entry)); err != nil {
				return fmt.Errorf("ability %q failed to resolve against the generated fixture actor through entry %q: %w", id, entry, err)
			}
		}
	}
	// Keep this after every ability: a failing ability is named first (VTT-1066,
	// VTT-1216).
	st, _ := buildFixtureState(rs, slices.Collect(maps.Values(rs.Compiled))...)
	if err := absentDerived(rs, st.Actors[fixtureCasterID], rules.ScopeCaster); err != nil {
		return err
	}
	return absentDerived(rs, st.Actors[fixtureTargetID], rules.ScopeTarget)
}

func smokeUse(rs *rules.Ruleset, st *engine.State, abilityID, referenceID string) error {
	cmd := &vttv1.UseAbility{ActorId: fixtureCasterID, AbilityId: abilityID, TargetIds: []string{fixtureTargetID}, ReferenceId: referenceID}
	// Rehearse, never Resolve: the smoke pass's roll takes one arm (VTT-1349).
	return rules.Rehearse(rs, st, cmd, smokeRoller{})
}

// Keep byte order: the first entry that fails is the one the smoke pass names.
func entriesOf(rs *rules.Ruleset, form string) []string {
	var ids []string
	for id, e := range rs.Catalogue {
		if e.Form == form {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func roleOf(scope rules.Scope) string {
	if scope == rules.ScopeTarget {
		return "target"
	}
	return "caster"
}

// derivedIn is a's derived values as Ruleset.Derived computes them, in
// declared order.
func derivedIn(rs *rules.Ruleset, a *vttv1.Actor) []rules.DerivedValue {
	st := engine.NewState()
	st.Actors[a.GetActorId()] = a
	return rs.Derived(st, a.GetActorId())
}

func derivedOf(rs *rules.Ruleset, a *vttv1.Actor) map[string]rules.DerivedValue {
	out := map[string]rules.DerivedValue{}
	for _, v := range derivedIn(rs, a) {
		out[v.Key] = v
	}
	return out
}

// absentDerived names the first derived property of rs, in declared order,
// that a, the fixture's actor under scope, cannot compute, and why (VTT-1216).
func absentDerived(rs *rules.Ruleset, a *vttv1.Actor, scope rules.Scope) error {
	for _, v := range derivedIn(rs, a) {
		if v.Absent() {
			return absentError(v, roleOf(scope))
		}
	}
	return nil
}

func absentError(v rules.DerivedValue, role string) error {
	return fmt.Errorf("derived property %q has no value on the generated fixture %s: %s", v.Key, role, v.Why())
}

// sheetRead is one read of a sheet's number or category, and the step it is in.
type sheetRead struct {
	where string
	ref   rules.ScopedRef
}

// sheetReads is every '@' and '~' read of steps, arms and called steps
// included: a compare of a category is no Read, so its read is the step's own.
func sheetReads(cp *rules.CompiledPower) []sheetRead {
	var out []sheetRead
	for _, rd := range cp.Reads() {
		for _, ref := range rd.Expr.ScopedRefs() {
			out = append(out, sheetRead{where: rd.Where, ref: ref})
		}
	}
	return append(out, comparedCategories(cp.Procedure)...)
}

// Keep these ifs, never a type switch (tools/mutation-scope.md).
func comparedCategories(steps []rules.Step) []sheetRead {
	var out []sheetRead
	for _, step := range steps {
		if s, ok := step.(rules.CompareStep); ok && s.Category != "" {
			out = append(out, sheetRead{where: fmt.Sprintf("compare %q", s.As),
				ref: rules.ScopedRef{Sigil: '~', Scope: s.Scope, Name: s.Category}})
		}
		if s, ok := step.(rules.BranchStep); ok {
			for _, arm := range s.Arms {
				out = append(out, comparedCategories(arm.Steps)...)
			}
		}
		if s, ok := step.(rules.EachStep); ok {
			out = append(out, comparedCategories(s.Steps)...)
		}
		if s, ok := step.(rules.CallStep); ok {
			out = append(out, comparedCategories(s.Steps)...)
		}
	}
	return out
}

// heldBy reports whether a's sheet holds what ref reads, and what a refusal
// calls it: a number, plain or per value, or a category.
func heldBy(a *vttv1.Actor, ref rules.ScopedRef) (bool, string) {
	if ref.Sigil == '~' {
		_, held := a.GetCategories()[ref.Name]
		return held, "category"
	}
	_, plain := a.GetAttributes()[ref.Name]
	_, worded := a.GetPerValue()[ref.Name]
	return plain || worded, "attribute"
}

func unheldRead(rs *rules.Ruleset, cp *rules.CompiledPower, st *engine.State, unheld map[string]*rules.SheetFault) error {
	for _, rd := range sheetReads(cp) {
		ref := rd.ref
		// Skip an item's key: VTT-1088 holds every entry to the keys an ability reads.
		if (ref.Sigil != '@' && ref.Sigil != '~') || ref.Scope == rules.ScopeItem {
			continue
		}
		role, holder := "caster", st.Actors[fixtureCasterID]
		if ref.Scope == rules.ScopeTarget {
			role, holder = "target", st.Actors[fixtureTargetID]
		}
		held, what := heldBy(holder, ref)
		if held {
			continue
		}
		// Skip a derived key: no fixture sheet holds one, and Resolve or
		// smokeTest's last check refuses one the fixture cannot compute.
		if _, derived := derivedOf(rs, holder)[ref.Name]; derived {
			continue
		}
		// Read no fault's form before asking for it: unheld holds one only
		// for a key buildFixtureState left out.
		if f := unheld[ref.Name]; f != nil {
			return fmt.Errorf("the %s reads %s %q from the %s, which form %q lists: no sheet holds it",
				rd.where, what, ref.Name, role, f.Form)
		}
		return fmt.Errorf("the %s reads %s %q from the %s, and the generated fixture's sheet does not hold it",
			rd.where, what, ref.Name, role)
	}
	return nil
}

// fixtureWords answers, for both fixture actors, the first value of every
// category property of rs a sheet may hold and fixturePlaceholder under every
// value of every number per value a sheet may hold, noting in unheld
// SheetCategoryFault's fault for each it leaves out (VTT-1066).
func fixtureWords(rs *rules.Ruleset, unheld map[string]*rules.SheetFault) (map[string]string, map[string]*vttv1.PerValue) {
	categories, perValue := map[string]string{}, map[string]*vttv1.PerValue{}
	for _, p := range rs.Properties {
		if p.Type == rules.PropertyCategory {
			first := map[string]string{p.Key: p.Values[0].Key}
			if f := rs.SheetCategoryFault(first, nil); f != nil {
				unheld[p.Key] = f
				continue
			}
			categories[p.Key] = p.Values[0].Key
		}
		if p.Per == "" {
			continue
		}
		numbers := map[string]int32{}
		for _, value := range rs.Property(p.Per).Values {
			numbers[value.Key] = fixturePlaceholder
		}
		each := map[string]*vttv1.PerValue{p.Key: {Numbers: numbers}}
		if f := rs.SheetCategoryFault(nil, each); f != nil {
			unheld[p.Key] = f
			continue
		}
		perValue[p.Key] = each[p.Key]
	}
	return categories, perValue
}

// buildFixtureState builds two actors on one square of one scene from rs alone,
// and answers the sheet's fault for each property it leaves out: every number a
// sheet may hold is fixturePlaceholder on both (VTT-1066), each holds what
// fixtureWords answers, and every resource starts full at its default_max_expr
// when that is positive, else at fixtureResourceFallbackMax
// (minimal-zero-default-max). The caster holds the items abilities draw.
func buildFixtureState(rs *rules.Ruleset, abilities ...*rules.CompiledPower) (*engine.State, map[string]*rules.SheetFault) {
	st := engine.NewState()
	st.Scenes[fixtureSceneID] = engine.Scene{ID: fixtureSceneID, Name: fixtureSceneID, GridWidth: 1, GridHeight: 1}

	attrs := map[string]int32{}
	unheld := map[string]*rules.SheetFault{}
	for _, p := range rs.Properties {
		// A number per value is fixtureWords': no sheet holds one as one number.
		if p.Type != rules.PropertyNumber || p.Per != "" {
			continue
		}
		if f := rs.SheetKeyFault([]string{p.Key}, nil); f != nil {
			unheld[p.Key] = f
			continue
		}
		attrs[p.Key] = fixturePlaceholder
	}
	attrsInt := make(map[string]int, len(attrs))
	for k, v := range attrs {
		attrsInt[k] = int(v)
	}

	buildResources := func() map[string]*vttv1.Resource {
		out := make(map[string]*vttv1.Resource, len(rs.Properties))
		for _, p := range rs.Properties {
			r := p.Resource
			if r == nil {
				continue
			}
			largest := fixtureResourceFallbackMax
			if r.DefaultMaxExpr != nil {
				if v, err := rules.Eval(r.DefaultMaxExpr, rules.EvalContext{Attrs: attrsInt}, smokeRoller{}); err == nil && v > 0 {
					// A ruleset authors this expression, and nothing bounds it
					// to int32 — see int32Checked's doc comment in resolve.go:
					// the grammar's closed '*' has no magnitude bound beyond
					// the int literal fit. An unclamped conversion wraps to a
					// NEGATIVE Max, which silently produces a nonsense smoke
					// fixture instead of failing. Clamp: this is a generic
					// stand-in actor, so a saturated ceiling is the honest
					// reading of "bigger than any resource could need".
					if v > math.MaxInt32 {
						v = math.MaxInt32
					}
					largest = int32(v)
				}
			}
			out[p.Key] = &vttv1.Resource{Current: largest, Max: largest}
		}
		return out
	}

	cloneAttrs := func() map[string]int32 {
		out := make(map[string]int32, len(attrs))
		for k, v := range attrs {
			out[k] = v
		}
		return out
	}

	st.Actors[fixtureCasterID] = &vttv1.Actor{ActorId: fixtureCasterID, Name: fixtureCasterID, Attributes: cloneAttrs(), Resources: buildResources(),
		References: fixtureReferences(rs, abilities, rules.ScopeCaster)}
	st.Actors[fixtureTargetID] = &vttv1.Actor{ActorId: fixtureTargetID, Name: fixtureTargetID, Attributes: cloneAttrs(), Resources: buildResources(),
		References: fixtureReferences(rs, abilities, rules.ScopeTarget)}
	for _, a := range st.Actors {
		a.Categories, a.PerValue = fixtureWords(rs, unheld)
	}
	st.Tokens["conformance-caster-token"] = engine.Token{ID: "conformance-caster-token", SceneID: fixtureSceneID, ActorID: fixtureCasterID, X: 0, Y: 0}
	st.Tokens["conformance-target-token"] = engine.Token{ID: "conformance-target-token", SceneID: fixtureSceneID, ActorID: fixtureTargetID, X: 0, Y: 0}
	return st, unheld
}

// fixtureReferences is the items abilities need on the sheet holder: what the
// caster draws, and one of each entry an item input can offer, in each place.
func fixtureReferences(rs *rules.Ruleset, abilities []*rules.CompiledPower, holder rules.Scope) map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	fill := func(place string, forms []string) {
		for _, form := range forms {
			for _, entry := range entriesOf(rs, form) {
				refs[fixtureReferenceID(place, entry)] = fixtureReference(rs, place, entry)
			}
		}
	}
	for _, cp := range abilities {
		if cp.Item != nil && holder == rules.ScopeCaster {
			fill(cp.Item.Place, []string{cp.Item.Form})
		}
		for _, input := range itemInputs(cp.Procedure) {
			if input.Sheet != holder {
				continue
			}
			for _, place := range input.Places {
				fill(place, heldOf(rs.Place(place).Forms, input.Forms))
			}
		}
	}
	return refs
}

// heldOf is the forms of held that wanted names, or all when it names none.
func heldOf(held, wanted []string) []string {
	if len(wanted) == 0 {
		return held
	}
	return slices.DeleteFunc(slices.Clone(held), func(form string) bool { return !slices.Contains(wanted, form) })
}

// Keep these ifs, never a type switch (tools/mutation-scope.md).
func itemInputs(steps []rules.Step) []rules.InputStep {
	var out []rules.InputStep
	for _, step := range steps {
		if s, ok := step.(rules.InputStep); ok && s.Input == rules.InputItem {
			out = append(out, s)
		}
		if s, ok := step.(rules.BranchStep); ok {
			for _, arm := range s.Arms {
				out = append(out, itemInputs(arm.Steps)...)
			}
		}
		if s, ok := step.(rules.EachStep); ok {
			out = append(out, itemInputs(s.Steps)...)
		}
		if s, ok := step.(rules.CallStep); ok {
			out = append(out, itemInputs(s.Steps)...)
		}
	}
	return out
}

// fixtureReference is entry in place, in the place's first state when it names
// any, with fixtureResourceFallbackMax as its tally when its form keeps one: a
// sheet's reference states both (SPEC-028).
func fixtureReference(rs *rules.Ruleset, place, entry string) *vttv1.Reference {
	ref := &vttv1.Reference{EntryId: entry, Place: place}
	if p := rs.Place(place); len(p.States) > 0 {
		ref.State = p.States[0]
	}
	for _, f := range rs.Forms {
		if f.Key == rs.Catalogue[entry].Form && f.Tally != nil {
			tally := fixtureResourceFallbackMax
			ref.Tally = &tally
		}
	}
	return ref
}

// Keep both quoted: a place's key and an entry's id are free strings, and a bare
// join of the two could give two pairs one reference.
func fixtureReferenceID(place, entry string) string {
	return fmt.Sprintf("%q in %q", entry, place)
}

// --- golden pass ---

func runGoldens(dir string, rs *rules.Ruleset) error {
	paths, err := filepath.Glob(filepath.Join(dir, "goldens", "*.json"))
	if err != nil {
		return fmt.Errorf("goldens: %w", err)
	}
	sort.Strings(paths) // deterministic order across a filesystem's own listing
	covered := make(map[string]bool, len(rs.Compiled))
	for _, p := range paths {
		g, err := decodeGolden(p)
		if err != nil {
			return fmt.Errorf("golden %s: %w", p, err)
		}
		if err := runGolden(g, rs); err != nil {
			return fmt.Errorf("golden %s: %w", p, err)
		}
		covered[g.AbilityID] = true
	}

	// Keep this over rs.Compiled, every ability the ruleset loads: an ability
	// with no golden fails the run (TestRunMissingPerAbilityGolden).
	var uncovered []string
	for id := range rs.Compiled {
		if !covered[id] {
			uncovered = append(uncovered, id)
		}
	}
	if len(uncovered) > 0 {
		sort.Strings(uncovered)
		return fmt.Errorf("ability %q has no golden scenario (spec §8 requires at least one golden per declared ability)", uncovered[0])
	}
	return nil
}

type goldenFile struct {
	Name        string            `json:"name"`
	AbilityID   string            `json:"ability_id"`
	Scene       string            `json:"scene"`
	Actors      []goldenActor     `json:"actors"`
	Conditions  []goldenCondition `json:"conditions"`
	ActorID     string            `json:"actor_id"`
	TargetIDs   []string          `json:"target_ids"`
	ReferenceID string            `json:"reference_id"`
	Rolls       []goldenRoll      `json:"rolls"`
	Replies     []goldenReply     `json:"replies"`
	Stances     []goldenStance    `json:"stances"`
	WantError   string            `json:"want_error"`
	WantEvents  []goldenEvent     `json:"want_events"`
}

// goldenReply is one reply to a question, each field as a Given has it.
type goldenReply struct {
	Option   *string  `json:"option"`
	Options  []string `json:"options"`
	Number   *int32   `json:"number"`
	TargetID *string  `json:"target_id"`
	Text     *string  `json:"text"`
	Item     *string  `json:"reference_id"`
}

// goldenStance is how Team stands toward the other team, and it toward Team.
type goldenStance struct {
	Team   string `json:"team"`
	Toward string `json:"toward"`
	Is     string `json:"is"`
}

var stanceWords = map[string]vttv1.Stance{
	"allied": vttv1.Stance_STANCE_ALLIED, "neutral": vttv1.Stance_STANCE_NEUTRAL, "enemy": vttv1.Stance_STANCE_ENEMY,
}

type goldenActor struct {
	ID         string                     `json:"id"`
	Team       string                     `json:"team"`
	X          int32                      `json:"x"`
	Y          int32                      `json:"y"`
	Attributes map[string]int32           `json:"attributes"`
	Resources  map[string]goldenResource  `json:"resources"`
	References map[string]goldenReference `json:"references"`
	Categories map[string]string          `json:"categories"`
	// PerValue holds, under a property's key, one number under each value's key.
	PerValue map[string]map[string]int32 `json:"per_value"`
}

type goldenReference struct {
	EntryID string `json:"entry_id"`
	Place   string `json:"place"`
	State   string `json:"state"`
	Tally   *int32 `json:"tally"`
}

type goldenResource struct {
	Current, Max, Min int32
}

func (r *goldenResource) UnmarshalJSON(data []byte) error {
	var obj struct {
		Current int32 `json:"current"`
		Max     int32 `json:"max"`
		Min     int32 `json:"min"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return err
	}
	r.Current, r.Max, r.Min = obj.Current, obj.Max, obj.Min
	return nil
}

type goldenCondition struct {
	ActorID     string `json:"actor_id"`
	ConditionID string `json:"condition_id"`
}

type goldenRoll struct {
	Results []int `json:"results"`
}

type goldenEvent struct {
	Type           string            `json:"type"`
	ActorID        string            `json:"actor_id"`
	AbilityID      string            `json:"ability_id"`
	TargetIDs      []string          `json:"target_ids"`
	ChosenIDs      []string          `json:"chosen_target_ids"`
	Rolls          []goldenEventRoll `json:"rolls"`
	OutcomeSummary string            `json:"outcome_summary"`
	Compared       []goldenCompared  `json:"compared"`
	Lookups        []goldenLookup    `json:"lookups"`
	Resource       string            `json:"resource"`
	Delta          int32             `json:"delta"`
	NewValue       int32             `json:"new_value"`
	Changed        *int32            `json:"changed"`
	BufferOf       string            `json:"buffer_of"`
	SpilledFrom    string            `json:"spilled_from"`
	Reason         string            `json:"reason"`
	ConditionID    string            `json:"condition_id"`
	Source         string            `json:"source"`

	// What the three reference events hold beside ActorID.
	ReferenceID string `json:"reference_id"`
	goldenReference
}

// goldenLookup is one chart looked up and its answer, each number by its
// name. A golden use that lists none wants none (VTT-1420).
type goldenLookup struct {
	Chart   string           `json:"chart"`
	Word    string           `json:"word"`
	Numbers map[string]int32 `json:"numbers"`
}

func (l goldenLookup) String() string {
	return fmt.Sprintf("{chart:%s word:%s numbers:%v}", l.Chart, l.Word, l.Numbers)
}

// goldenCompared is one number a let bound or a compare compared against.
type goldenCompared struct {
	TargetID string `json:"target_id"`
	Total    int32  `json:"total"`
}

type goldenEventRoll struct {
	Expression string          `json:"expression"`
	Results    []int32         `json:"results"`
	Total      int32           `json:"total"`
	Readings   []goldenReading `json:"readings"`
}

// A golden roll that lists no goldenReading wants none (VTT-1399).
type goldenReading struct {
	Expression string `json:"expression"`
	Value      int32  `json:"value"`
}

func decodeGolden(path string) (*goldenFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var g goldenFile
	if err := dec.Decode(&g); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	return &g, nil
}

func runGolden(g *goldenFile, rs *rules.Ruleset) error {
	scene := g.Scene
	if scene == "" {
		scene = "scene"
	}
	st := engine.NewState()
	st.Scenes[scene] = engine.Scene{ID: scene, Name: scene, GridWidth: 100, GridHeight: 100}
	for i, a := range g.Actors {
		resources := make(map[string]*vttv1.Resource, len(a.Resources))
		for name, r := range a.Resources {
			resources[name] = &vttv1.Resource{Current: r.Current, Max: r.Max, Min: r.Min}
		}
		references := make(map[string]*vttv1.Reference, len(a.References))
		for id, r := range a.References {
			references[id] = &vttv1.Reference{EntryId: r.EntryID, Place: r.Place, State: r.State, Tally: r.Tally}
		}
		perValue := make(map[string]*vttv1.PerValue, len(a.PerValue))
		for key, numbers := range a.PerValue {
			perValue[key] = &vttv1.PerValue{Numbers: numbers}
		}
		st.Actors[a.ID] = &vttv1.Actor{ActorId: a.ID, Name: a.ID, TeamId: a.Team, Attributes: a.Attributes, Resources: resources, References: references,
			Categories: a.Categories, PerValue: perValue}
		tokID := fmt.Sprintf("%s-tok-%d", g.Name, i)
		st.Tokens[tokID] = engine.Token{ID: tokID, SceneID: scene, ActorID: a.ID, X: a.X, Y: a.Y}
	}
	for _, c := range g.Conditions {
		st.Conditions[c.ActorID] = append(st.Conditions[c.ActorID], engine.ActorCondition{ID: c.ConditionID, Source: "golden"})
	}

	for _, s := range g.Stances {
		stance, known := stanceWords[s.Is]
		if !known {
			return fmt.Errorf(`%s: stance %q: must be one of "allied", "neutral", "enemy"`, g.Name, s.Is)
		}
		stand(st, s.Team, s.Toward, stance)
		stand(st, s.Toward, s.Team, stance)
	}

	roller := &tableRoller{steps: g.Rolls}
	cmd := &vttv1.UseAbility{ActorId: g.ActorID, AbilityId: g.AbilityID, TargetIds: g.TargetIDs, ReferenceId: g.ReferenceID}
	envs, err := rules.Resolve(rs, st, cmd, roller)
	replied := 0
	for err == nil && envs[len(envs)-1].GetUseAsked() != nil {
		asked := envs[len(envs)-1].GetUseAsked()
		if replied == len(g.Replies) {
			return fmt.Errorf("%s: the use asks %q, and the golden holds no reply to it", g.Name, asked.GetQuestion().GetWording())
		}
		r := g.Replies[replied]
		replied++
		given := &vttv1.Given{Option: r.Option, Options: r.Options, Number: r.Number, TargetId: r.TargetID, Text: r.Text, ReferenceId: r.Item}
		if envs, err = rules.Continue(rs, st, asked, given, roller, nil, false); err == nil {
			envs = envs[1:]
		}
	}
	if (err == nil || g.WantError != "") && replied != len(g.Replies) {
		return fmt.Errorf("%s: the golden holds %d replies, and the use asked for %d", g.Name, len(g.Replies), replied)
	}

	if g.WantError != "" {
		if err == nil {
			return fmt.Errorf("%s: want error containing %q, got nil (events: %v)", g.Name, g.WantError, envs)
		}
		if !strings.Contains(err.Error(), g.WantError) {
			return fmt.Errorf("%s: error = %q, want it to contain %q", g.Name, err.Error(), g.WantError)
		}
		if envs != nil {
			return fmt.Errorf("%s: want nil events alongside a rejection, got %v", g.Name, envs)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: unexpected error: %w", g.Name, err)
	}
	return compareEvents(g.Name, envs, g.WantEvents)
}

func stand(st *engine.State, team, toward string, stance vttv1.Stance) {
	held := st.Teams[team]
	if held.Stances == nil {
		held = engine.Team{Name: team, Stances: map[string]vttv1.Stance{}}
	}
	held.Stances[toward] = stance
	st.Teams[team] = held
}

// tableRoller replays a golden's recorded roll sequence, one step per Roll
// call, in order — the "simple counter/table roller" the task calls for:
// no math/rand, no dependency on any Go version's PRNG stream, just a
// fixed table this package owns outright.
type tableRoller struct {
	steps []goldenRoll
	i     int
}

func (r *tableRoller) Roll(n, sides int) ([]int, int) {
	if r.i >= len(r.steps) {
		// A golden with too few recorded steps for what Resolve actually
		// evaluates is a broken fixture, not a platform bug — return a
		// zero-valued roll rather than panicking; the resulting mismatch
		// against want_events (or the wrong branch taken entirely) will
		// surface as an ordinary conformance failure naming the golden.
		return make([]int, n), 0
	}
	step := r.steps[r.i]
	r.i++
	total := 0
	for _, v := range step.Results {
		total += v
	}
	return step.Results, total
}

func compareEvents(name string, got []*vttv1.Envelope, want []goldenEvent) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: got %d events, want %d\ngot:  %v\nwant: %v", name, len(got), len(want), got, want)
	}
	for i, w := range want {
		if err := compareOneEvent(got[i], w); err != nil {
			return fmt.Errorf("%s: event[%d]: %w", name, i, err)
		}
	}
	return nil
}

// compareCompared holds a use's compared to a golden's, whole and always: no
// other field of a golden holds what a roll was compared with (VTT-1342).
func compareCompared(got []*vttv1.AbilityUsed_Roll, want []goldenCompared) error {
	if len(got) != len(want) {
		return fmt.Errorf("AbilityUsed.Compared = %v, want %v", got, want)
	}
	for i, c := range want {
		if got[i].TargetId != c.TargetID || got[i].Total != c.Total {
			return fmt.Errorf("AbilityUsed.Compared[%d] = %+v, want %+v", i, got[i], c)
		}
	}
	return nil
}

// compareLookups holds each of a use's lookups to a golden's by its chart, its
// word and its numbers, always and in the order the steps ran, and compares no
// key, operand or target (VTT-1420).
func compareLookups(got []*vttv1.AbilityUsed_Lookup, want []goldenLookup) error {
	looked := make([]goldenLookup, 0, len(got))
	for _, l := range got {
		numbers := make(map[string]int32, len(l.Numbers))
		for _, n := range l.Numbers {
			numbers[n.Name] = n.Value
		}
		looked = append(looked, goldenLookup{Chart: l.Chart, Word: l.Word, Numbers: numbers})
	}
	if len(looked) != len(want) {
		return fmt.Errorf("AbilityUsed.Lookups = %v, want %v", looked, want)
	}
	for i, w := range want {
		if looked[i].Chart != w.Chart || looked[i].Word != w.Word || !maps.Equal(looked[i].Numbers, w.Numbers) {
			return fmt.Errorf("AbilityUsed.Lookups[%d] = %v, want %v", i, looked[i], w)
		}
	}
	return nil
}

// compareRoll holds got, the roll at i of a use, to want.
func compareRoll(i int, got *vttv1.AbilityUsed_Roll, want goldenEventRoll) error {
	if got.Expression != want.Expression || got.Total != want.Total || !equalInt32s(got.Results, want.Results) {
		return fmt.Errorf("AbilityUsed.Rolls[%d] = %+v, want %+v", i, got, want)
	}
	read := make([]goldenReading, 0, len(got.Readings))
	for _, reading := range got.Readings {
		read = append(read, goldenReading{Expression: reading.Expression, Value: reading.Value})
	}
	if !slices.Equal(read, want.Readings) {
		return fmt.Errorf("AbilityUsed.Rolls[%d].Readings = %+v, want %+v", i, read, want.Readings)
	}
	return nil
}

func sameChange(rc *vttv1.ResourceChanged, w goldenEvent) bool {
	made := w.Delta
	if w.Changed != nil {
		made = *w.Changed
	}
	return rc.ActorId == w.ActorID && rc.Resource == w.Resource && rc.Delta == w.Delta &&
		rc.NewValue == w.NewValue && rc.Reason == w.Reason && rc.Changed != nil && *rc.Changed == made &&
		rc.BufferOf == w.BufferOf && rc.SpilledFrom == w.SpilledFrom
}

func referenceLine(e goldenEvent) string {
	tally := "none"
	if e.Tally != nil {
		tally = fmt.Sprint(*e.Tally)
	}
	return fmt.Sprintf("%s{actor:%s reference:%s entry:%s place:%s state:%s tally:%s}",
		e.Type, e.ActorID, e.ReferenceID, e.EntryID, e.Place, e.State, tally)
}

// referenceEvent is env, one of the three reference events, as a golden writes it.
func referenceEvent(env *vttv1.Envelope) (goldenEvent, error) {
	if p := env.GetReferenceChanged(); p != nil {
		return goldenEvent{Type: "ReferenceChanged", ActorID: p.GetActorId(), ReferenceID: p.GetReferenceId(),
			goldenReference: goldenReference{Place: p.GetPlace(), State: p.GetState(), Tally: p.Tally}}, nil
	}
	if p := env.GetReferenceAdded(); p != nil {
		r := p.GetReference()
		return goldenEvent{Type: "ReferenceAdded", ActorID: p.GetActorId(), ReferenceID: p.GetReferenceId(),
			goldenReference: goldenReference{EntryID: r.GetEntryId(), Place: r.GetPlace(), State: r.GetState(), Tally: r.Tally}}, nil
	}
	if p := env.GetReferenceRemoved(); p != nil {
		return goldenEvent{Type: "ReferenceRemoved", ActorID: p.GetActorId(), ReferenceID: p.GetReferenceId()}, nil
	}
	return goldenEvent{}, fmt.Errorf("payload = %T", env.Payload)
}

func compareOneEvent(env *vttv1.Envelope, w goldenEvent) error {
	switch w.Type {
	case "AbilityUsed":
		p, ok := env.Payload.(*vttv1.Envelope_AbilityUsed)
		if !ok {
			return fmt.Errorf("payload = %T, want AbilityUsed", env.Payload)
		}
		au := p.AbilityUsed
		if au.ActorId != w.ActorID || au.AbilityId != w.AbilityID || au.OutcomeSummary != w.OutcomeSummary {
			return fmt.Errorf("AbilityUsed = %+v, want actor_id=%q ability_id=%q outcome_summary=%q", au, w.ActorID, w.AbilityID, w.OutcomeSummary)
		}
		if !equalStrings(au.TargetIds, w.TargetIDs) {
			return fmt.Errorf("AbilityUsed.TargetIds = %v, want %v", au.TargetIds, w.TargetIDs)
		}
		if !equalStrings(au.ChosenTargetIds, w.ChosenIDs) {
			return fmt.Errorf("AbilityUsed.ChosenTargetIds = %v, want %v", au.ChosenTargetIds, w.ChosenIDs)
		}
		if len(au.Rolls) != len(w.Rolls) {
			return fmt.Errorf("AbilityUsed.Rolls = %v, want %v", au.Rolls, w.Rolls)
		}
		for i, r := range w.Rolls {
			if err := compareRoll(i, au.Rolls[i], r); err != nil {
				return err
			}
		}
		if err := compareCompared(au.Compared, w.Compared); err != nil {
			return err
		}
		return compareLookups(au.Lookups, w.Lookups)

	case "ResourceChanged":
		p, ok := env.Payload.(*vttv1.Envelope_ResourceChanged)
		if !ok {
			return fmt.Errorf("payload = %T, want ResourceChanged", env.Payload)
		}
		rc := p.ResourceChanged
		if !sameChange(rc, w) {
			return fmt.Errorf("ResourceChanged = %+v, want %+v", rc, w)
		}
		return nil

	case "ConditionApplied":
		p, ok := env.Payload.(*vttv1.Envelope_ConditionApplied)
		if !ok {
			return fmt.Errorf("payload = %T, want ConditionApplied", env.Payload)
		}
		ca := p.ConditionApplied
		if ca.ActorId != w.ActorID || ca.ConditionId != w.ConditionID || ca.Source != w.Source {
			return fmt.Errorf("ConditionApplied = %+v, want %+v", ca, w)
		}
		return nil

	case "ConditionRemoved":
		p, ok := env.Payload.(*vttv1.Envelope_ConditionRemoved)
		if !ok {
			return fmt.Errorf("payload = %T, want ConditionRemoved", env.Payload)
		}
		cr := p.ConditionRemoved
		if cr.ActorId != w.ActorID || cr.ConditionId != w.ConditionID || cr.Reason != w.Reason {
			return fmt.Errorf("ConditionRemoved = %+v, want %+v", cr, w)
		}
		return nil

	case "ReferenceChanged", "ReferenceAdded", "ReferenceRemoved":
		got, err := referenceEvent(env)
		if err != nil {
			return fmt.Errorf("%w, want %s", err, w.Type)
		}
		if !reflect.DeepEqual(got, w) {
			return fmt.Errorf("%s, want %s", referenceLine(got), referenceLine(w))
		}
		return nil

	default:
		return fmt.Errorf("golden declares unknown event type %q", w.Type)
	}
}

// DumpCompiledPower renders cp as the canonical JSON serialization
// compiled-form goldens pin. Exported as the "dump helper... for
// authoring" the task brief calls for: derive a golden by loading the
// real ruleset, running this against rs.Compiled[id], and writing the
// result verbatim to goldens/compiled/<id>.json — runCompiledGoldens
// (below) is the read side of the exact same DTO.
func DumpCompiledPower(cp *rules.CompiledPower) ([]byte, error) {
	b, err := json.MarshalIndent(toCompiledPowerDump(cp), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("conformance: dump compiled power %q: %w", cp.ID, err)
	}
	return append(b, '\n'), nil
}

type compiledPowerDump struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Usage     usageDump     `json:"usage"`
	Targeting targetingDump `json:"targeting"`
	Item      *itemDump     `json:"item,omitempty"`
	Noticed   *bool         `json:"noticed,omitempty"`
	Procedure []stepDump    `json:"procedure"`
}

type usageDump struct {
	AtWill  bool         `json:"at_will,omitempty"`
	Limited *limitedDump `json:"limited,omitempty"`
	Tally   *tallyDump   `json:"tally,omitempty"`
}

type tallyDump struct {
	Cost int `json:"cost"`
}

type limitedDump struct {
	Resource string `json:"resource"`
	Cost     int    `json:"cost"`
}

type targetingDump struct {
	Range      int              `json:"range"`
	MaxTargets int              `json:"max_targets"`
	RangeFrom  string           `json:"range_from,omitempty"`
	AimAt      []rules.Relation `json:"aim_at,omitempty"`
}

type itemDump struct {
	Place string `json:"place"`
	Form  string `json:"form"`
}

// stepDump is one compiled step in the words an ability file writes it in. A
// call holds the steps compiled for where it stands.
type stepDump struct {
	Roll      string     `json:"roll,omitempty"`
	Let       string     `json:"let,omitempty"`
	Compare   string     `json:"compare,omitempty"`
	Is        string     `json:"is,omitempty"`
	Against   string     `json:"against,omitempty"`
	Then      string     `json:"then,omitempty"`
	Else      string     `json:"else,omitempty"`
	Bands     []bandDump `json:"bands,omitempty"`
	Of        string     `json:"of,omitempty"`
	Outcome   string     `json:"outcome,omitempty"`
	From      string     `json:"from,omitempty"`
	Effect    string     `json:"effect,omitempty"`
	Resource  string     `json:"resource,omitempty"`
	By        string     `json:"by,omitempty"`
	Condition string     `json:"condition,omitempty"`
	On        string     `json:"on,omitempty"`
	Branch    string     `json:"branch,omitempty"`
	Arms      armsDump   `json:"arms,omitempty"`
	Each      string     `json:"each,omitempty"`
	Times     string     `json:"times,omitempty"`
	Ceiling   int        `json:"ceiling,omitempty"`
	Call      string     `json:"call,omitempty"`
	// With holds a call's roll parameters alone.
	With   map[string]string `json:"with,omitempty"`
	As     string            `json:"as,omitempty"`
	Result string            `json:"result,omitempty"`
	Steps  []stepDump        `json:"steps,omitempty"`
	// Lookup, Keys, Word and Numbers are a lookup step's.
	Lookup  string            `json:"lookup,omitempty"`
	Keys    []keyDump         `json:"keys,omitempty"`
	Word    string            `json:"word,omitempty"`
	Numbers map[string]string `json:"numbers,omitempty"`
	// Scope, Category and Value are a compare's of a category, which holds no
	// Against.
	Scope    string `json:"scope,omitempty"`
	Category string `json:"category,omitempty"`
	Value    string `json:"value,omitempty"`
	// What an effect that changes items holds beside Effect, By and On.
	Item  string `json:"item,omitempty"`
	Place string `json:"place,omitempty"`
	State string `json:"state,omitempty"`
	To    string `json:"to,omitempty"`
	Entry string `json:"entry,omitempty"`
	Tally string `json:"tally,omitempty"`

	inputDump
}

// inputDump is what an input step holds beside As.
type inputDump struct {
	Input    string       `json:"input,omitempty"`
	Ask      string       `json:"ask,omitempty"`
	Question string       `json:"question,omitempty"`
	Options  []optionDump `json:"options,omitempty"`
	Budget   string       `json:"budget,omitempty"`
	AtLeast  string       `json:"at_least,omitempty"`
	AtMost   string       `json:"at_most,omitempty"`
	None     string       `json:"none,omitempty"`
	// NoneNumber is a number's none.
	NoneNumber *int32           `json:"none_number,omitempty"`
	Range      *int             `json:"range,omitempty"`
	RangeFrom  string           `json:"range_from,omitempty"`
	Among      string           `json:"among,omitempty"`
	AimAt      []rules.Relation `json:"aim_at,omitempty"`
	Sheet      string           `json:"sheet,omitempty"`
	Places     []string         `json:"places,omitempty"`
	Forms      []string         `json:"forms,omitempty"`
}

type optionDump struct {
	Label string  `json:"label"`
	Name  string  `json:"name"`
	Cost  string  `json:"cost,omitempty"`
	If    *ifDump `json:"if,omitempty"`
}

type ifDump struct {
	Value   string `json:"value"`
	Is      string `json:"is"`
	Against string `json:"against"`
}

// keyDump is what a lookup gives one key of its chart, in the chart's order:
// a number's expression, a category's read or a label's name.
type keyDump struct {
	Name     string `json:"name"`
	Number   string `json:"number,omitempty"`
	Category string `json:"category,omitempty"`
	Label    string `json:"label,omitempty"`
}

// bandDump holds no up_to for a step's last band.
type bandDump struct {
	UpTo  *int   `json:"up_to,omitempty"`
	Label string `json:"label"`
}

type armDump struct {
	label string
	steps []stepDump
}

// armsDump is a branch's arms as one JSON object, kept in the order of the
// labels its name can hold: encoding/json sorts a map's keys.
type armsDump []armDump

func (a armsDump) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, arm := range a {
		if i > 0 {
			out.WriteByte(',')
		}
		label, err := json.Marshal(arm.label)
		if err != nil {
			return nil, err
		}
		steps, err := json.Marshal(arm.steps)
		if err != nil {
			return nil, err
		}
		out.Write(label)
		out.WriteByte(':')
		out.Write(steps)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

func (a *armsDump) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return fmt.Errorf("arms must be an object holding a list of steps for each label")
	}
	*a = armsDump{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		arm := armDump{label: fmt.Sprint(tok)}
		if err := dec.Decode(&arm.steps); err != nil {
			return err
		}
		*a = append(*a, arm)
	}
	return nil
}

func toCompiledPowerDump(cp *rules.CompiledPower) compiledPowerDump {
	dto := compiledPowerDump{
		ID:        cp.ID,
		Name:      cp.Name,
		Usage:     usageDump{AtWill: cp.Usage.AtWill},
		Targeting: targetingDump{Range: cp.Targeting.Range, MaxTargets: cp.Targeting.MaxTargets, RangeFrom: cp.Targeting.RangeFrom, AimAt: cp.Targeting.AimAt},
		Noticed:   cp.Noticed,
		Procedure: toStepDumps(cp.Procedure),
	}
	if cp.Usage.Limited != nil {
		dto.Usage.Limited = &limitedDump{Resource: cp.Usage.Limited.Resource, Cost: cp.Usage.Limited.Cost}
	}
	if cp.Usage.Tally != nil {
		dto.Usage.Tally = &tallyDump{Cost: cp.Usage.Tally.Cost}
	}
	if cp.Item != nil {
		dto.Item = &itemDump{Place: cp.Item.Place, Form: cp.Item.Form}
	}
	return dto
}

// Answer a list that is never nil: an arm that does nothing is written [].
func toStepDumps(steps []rules.Step) []stepDump {
	out := make([]stepDump, 0, len(steps))
	for _, s := range steps {
		out = append(out, toStepDump(s))
	}
	return out
}

var scopeWords = map[rules.Scope]string{rules.ScopeCaster: "caster", rules.ScopeTarget: "target", rules.ScopeItem: "item"}

// toEffectDump writes on and to only for an effect an author writes them in.
func toEffectDump(s rules.EffectStep) stepDump {
	d := stepDump{Effect: s.Effect, Resource: s.Resource, By: s.By.String(), Condition: s.Condition,
		Item: s.Item, Place: s.Place, State: s.State, Entry: s.Entry, Tally: s.Tally.String()}
	if s.Item == "" {
		d.On = scopeWords[s.On]
	}
	if s.Effect == rules.EffectMoveItem {
		d.To = scopeWords[s.To]
	}
	return d
}

// Keep these ifs, never a type switch (tools/mutation-scope.md).
func toStepDump(step rules.Step) stepDump {
	if s, ok := step.(rules.RollStep); ok {
		return stepDump{Roll: s.Roll.String(), As: s.As}
	}
	if s, ok := step.(rules.LetStep); ok {
		return stepDump{Let: s.Let.String(), As: s.As}
	}
	if s, ok := step.(rules.CompareStep); ok {
		d := stepDump{Compare: s.Compare, Is: s.Is, Against: s.Against.String(), Then: s.Then, Else: s.Else, As: s.As}
		if s.Category != "" {
			d.Scope, d.Category, d.Value = scopeWords[s.Scope], s.Category, s.Value
		}
		return d
	}
	if s, ok := step.(rules.LookupStep); ok {
		keys := make([]keyDump, 0, len(s.Keys))
		for _, k := range s.Keys {
			keys = append(keys, keyDump{Name: k.Name, Number: k.Number.String(), Category: k.Category.String(), Label: k.Label})
		}
		return stepDump{Lookup: s.Chart, Keys: keys, Word: s.Word, Numbers: s.Numbers}
	}
	if s, ok := step.(rules.BandsStep); ok {
		return stepDump{Bands: toBandDumps(s), Of: s.Of, As: s.As}
	}
	if s, ok := step.(rules.OutcomeStep); ok {
		return stepDump{Outcome: s.Outcome, From: s.From}
	}
	if s, ok := step.(rules.EffectStep); ok {
		return toEffectDump(s)
	}
	if s, ok := step.(rules.BranchStep); ok {
		arms := armsDump{}
		for _, arm := range s.Arms {
			arms = append(arms, armDump{label: arm.Label, steps: toStepDumps(arm.Steps)})
		}
		return stepDump{Branch: s.Branch, Arms: arms}
	}
	if s, ok := step.(rules.EachStep); ok {
		return stepDump{Each: s.Each, From: s.From, Times: s.Times.String(), Ceiling: s.Ceiling, Steps: toStepDumps(s.Steps)}
	}
	if s, ok := step.(rules.CallStep); ok {
		return stepDump{Call: s.Call, With: s.With, As: s.As, Result: s.Result, Steps: toStepDumps(s.Steps)}
	}
	if s, ok := step.(rules.InputStep); ok {
		return stepDump{As: s.As, inputDump: toInputDump(s)}
	}
	return stepDump{}
}

func toInputDump(s rules.InputStep) inputDump {
	d := inputDump{Input: s.Input, Ask: s.Ask, Question: s.Question, Budget: s.Budget.String(),
		AtLeast: s.AtLeast.String(), AtMost: s.AtMost.String(), None: s.None, NoneNumber: s.NoneNumber,
		RangeFrom: s.RangeFrom, Among: s.Among, AimAt: s.AimAt}
	if s.Input == rules.InputTarget && s.RangeFrom == "" {
		d.Range = &s.Range
	}
	if s.Input == rules.InputItem {
		d.Sheet, d.Places, d.Forms = scopeWords[s.Sheet], s.Places, s.Forms
	}
	for _, o := range s.Options {
		option := optionDump{Label: o.Label, Name: o.Name, Cost: o.Cost.String()}
		if o.If != nil {
			option.If = &ifDump{Value: o.If.Value.String(), Is: o.If.Is, Against: o.If.Against.String()}
		}
		d.Options = append(d.Options, option)
	}
	return d
}

func toBandDumps(s rules.BandsStep) []bandDump {
	out := make([]bandDump, 0, len(s.Bands)+1)
	for _, band := range s.Bands {
		out = append(out, bandDump{UpTo: &band.UpTo, Label: band.Label})
	}
	return append(out, bandDump{Label: s.Last})
}

// runCompiledGoldens requires goldens/compiled/<id>.json for every ability
// in rs.Compiled and compares it through compiledPowerDump, so formatting
// and key order never fail it; a missing file or a mismatch names the
// ability and the golden path.
func runCompiledGoldens(dir string, rs *rules.Ruleset) error {
	ids := make([]string, 0, len(rs.Compiled))
	for id := range rs.Compiled {
		ids = append(ids, id)
	}
	sort.Strings(ids) // deterministic order; map iteration never leaks out

	for _, id := range ids {
		path := filepath.Join(dir, "goldens", "compiled", id+".json")
		wantBytes, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("ability %q: missing compiled golden %s: %w", id, path, err)
		}
		var want compiledPowerDump
		dec := json.NewDecoder(bytes.NewReader(wantBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&want); err != nil {
			return fmt.Errorf("ability %q: compiled golden %s: decode: %w", id, path, err)
		}
		// Compare the two as written again: a decoded list and a built one differ
		// by more than what they hold.
		gotBytes, err := DumpCompiledPower(rs.Compiled[id])
		if err != nil {
			return err
		}
		wantAgain, err := json.MarshalIndent(want, "", "  ")
		if err != nil {
			return fmt.Errorf("ability %q: compiled golden %s: %w", id, path, err)
		}
		if !bytes.Equal(gotBytes, append(wantAgain, '\n')) {
			return fmt.Errorf("ability %q: compiled golden %s does not match the compiled power (drift)\ngot:\n%s\nwant:\n%s", id, path, gotBytes, wantBytes)
		}
	}

	// Reverse direction (finding R1): a goldens/compiled/*.json file whose
	// name matches no compiled ability is a stale pin (a rename or deletion
	// left it behind) — the forward loop above never reads it, so without
	// this check it sits in the repo as an authoritative-looking artifact
	// forever. Reject it, naming the orphan. The golden filename = ability id
	// convention is thus validated in BOTH directions.
	compiledDir := filepath.Join(dir, "goldens", "compiled")
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		if os.IsNotExist(err) {
			// No compiled-golden directory at all: the forward loop already
			// failed above for any declared ability, and a ruleset with zero
			// abilities has nothing to orphan.
			return nil
		}
		return fmt.Errorf("reading compiled goldens directory %s: %w", compiledDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if _, ok := rs.Compiled[id]; !ok {
			return fmt.Errorf("orphan compiled golden %s: names ability %q, which this ruleset does not declare (a stale pin left by a rename or deletion)", filepath.Join(compiledDir, e.Name()), id)
		}
	}
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalInt32s(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
