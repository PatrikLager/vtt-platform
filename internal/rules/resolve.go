package rules

import (
	"fmt"
	"math"
	"sort"
	"strings"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// Resolve answers the batch a use appends, or an error and none (SPEC-028).
// Complexity: the resolution pipeline — guards, cost, roll, outcome,
// envelopes. The branches are sequential stages sharing accumulated state,
// which is what makes extraction cost more clarity than it buys.
//
//nolint:gocyclo
func Resolve(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng Roller) ([]*vttv1.Envelope, error) {
	ability, ok := rs.Compiled[cmd.GetAbilityId()]
	if !ok {
		return nil, fmt.Errorf("rules: resolve: unknown ability %q", cmd.GetAbilityId())
	}

	casterID := cmd.GetActorId()
	caster, ok := st.Actors[casterID]
	if !ok {
		return nil, fmt.Errorf("rules: resolve: unknown actor %q", casterID)
	}

	// Keep the item before the targets and the range: a reach may be the item's.
	if err := rs.ItemFault(caster, cmd); err != nil {
		return nil, err
	}
	var item map[string]int
	var referenceID, entryID string
	if ability.Item != nil {
		referenceID = cmd.GetReferenceId()
		entryID = caster.GetReferences()[referenceID].GetEntryId()
		item = rs.Catalogue[entryID].Values
	}

	targetIDs := cmd.GetTargetIds()
	if len(targetIDs) == 0 {
		return nil, fmt.Errorf("rules: resolve: ability %q requires at least one target", ability.ID)
	}
	if len(targetIDs) > ability.Targeting.MaxTargets {
		return nil, fmt.Errorf("rules: resolve: ability %q allows at most %d target(s), got %d", ability.ID, ability.Targeting.MaxTargets, len(targetIDs))
	}
	targets := make(map[string]*vttv1.Actor, len(targetIDs))
	for _, tid := range targetIDs {
		if _, dup := targets[tid]; dup {
			// Reject rather than silently dedupe: the execution loop applies
			// per-target outcomes for every entry in target_ids, so a repeated
			// id would land the ability's stateful outcomes N times on ONE
			// actor (wire-controllable amplification within max_targets). The
			// spec is silent on duplicate semantics; rejecting is the safe
			// default and never changes a caller's intent behind their back.
			return nil, fmt.Errorf("rules: resolve: duplicate target id %q", tid)
		}
		a, ok := st.Actors[tid]
		if !ok {
			return nil, UnknownTarget(tid)
		}
		targets[tid] = a
	}

	rst := &resolveState{rs: rs, st: st, rng: rng, item: item, running: map[resKey]int{}, condOverride: map[string]map[string]bool{}}

	// Check only Roll's and Vs's '@' refs here, a derived value among them
	// (VTT-1220): a '#' or '^' ref and every outcome's refs are read as they
	// are evaluated (SPEC-028). Pass where as "roll" or "vs".
	opening := map[string]reading{}
	checkAttrScopedRefs := func(where string, refs []ScopedRef) error {
		for _, ref := range refs {
			if ref.Sigil != '@' {
				continue
			}
			switch ref.Scope {
			case ScopeCaster:
				if _, derived := opening[casterID].derived[ref.Name]; derived {
					if err := opening[casterID].absent(ref.Name); err != nil {
						return fmt.Errorf("rules: resolve: ability %q resolution %s: %w", ability.ID, where, err)
					}
				} else if _, ok := caster.GetAttributes()[ref.Name]; !ok {
					return fmt.Errorf("rules: resolve: actor %q missing attribute %q required by ability %q's resolution roll", casterID, ref.Name, ability.ID)
				}
			case ScopeTarget:
				for _, tid := range targetIDs {
					if _, derived := opening[tid].derived[ref.Name]; derived {
						if err := opening[tid].absent(ref.Name); err != nil {
							return fmt.Errorf("rules: resolve: ability %q resolution %s: %w", ability.ID, where, err)
						}
					} else if _, ok := targets[tid].GetAttributes()[ref.Name]; !ok {
						return fmt.Errorf("rules: resolve: target actor %q missing defense %q required by ability %q", tid, ref.Name, ability.ID)
					}
				}
			}
		}
		return nil
	}
	if ability.Resolution != nil {
		opening[casterID] = rst.readingOf(casterID)
		for _, tid := range targetIDs {
			opening[tid] = rst.readingOf(tid)
		}
		if err := checkAttrScopedRefs("roll", ability.Resolution.Roll.ScopedRefs()); err != nil {
			return nil, err
		}
		if err := checkAttrScopedRefs("vs", ability.Resolution.Vs.ScopedRefs()); err != nil {
			return nil, err
		}
	}

	// Keep the refusal of a missing resource: a sheet can hold a limited ability
	// without the resource it spends (VTT-1110).
	if ability.Usage.Limited != nil {
		lu := ability.Usage.Limited
		r, ok := caster.GetResources()[lu.Resource]
		if !ok {
			return nil, fmt.Errorf("rules: resolve: actor %q has no resource %q required by ability %q's usage cost", casterID, lu.Resource, ability.ID)
		}
		if int(r.GetCurrent()) < lu.Cost {
			return nil, fmt.Errorf("rules: resolve: actor %q has insufficient %q to use ability %q (have %d, need %d)", casterID, lu.Resource, ability.ID, r.GetCurrent(), lu.Cost)
		}
	}

	reach := ability.Targeting.Range
	if ability.Targeting.RangeFrom != "" {
		reach = item[ability.Targeting.RangeFrom]
	}

	// Range: Chebyshev distance from the caster's token to each target's
	// token, both required to be in the SAME scene (the caster's own
	// token's scene is "the active scene" for this resolution).
	casterTok, ok := findToken(st, casterID, "")
	if !ok {
		return nil, fmt.Errorf("rules: resolve: actor %q has no token placed (cannot determine range)", casterID)
	}
	for _, tid := range targetIDs {
		tok, ok := findToken(st, tid, casterTok.SceneID)
		if !ok {
			return nil, fmt.Errorf("rules: resolve: target actor %q has no token in the active scene %q (cannot determine range)", tid, casterTok.SceneID)
		}
		if d := chebyshevDistance(casterTok, tok); d > reach {
			return nil, fmt.Errorf("rules: resolve: target actor %q is out of range for ability %q (distance %d > range %d)", tid, ability.ID, d, reach)
		}
	}

	// --- validation complete; build the ordered event batch ---

	var events []*vttv1.Envelope
	var rolls, compared []*vttv1.AbilityUsed_Roll
	var summaryParts []string
	var outcomes []*vttv1.AbilityUsed_Outcome

	if ability.Usage.Limited != nil {
		lu := ability.Usage.Limited
		nv := rst.applyDelta(casterID, lu.Resource, -lu.Cost)
		events = append(events, resourceChangedEnvelope(casterID, lu.Resource, -lu.Cost, nv, fmt.Sprintf("ability:%s:usage", ability.ID)))
	}

	for _, tid := range targetIDs {
		if ability.Resolution != nil {
			casterNow, targetNow := rst.readingOf(casterID), rst.readingOf(tid)

			total, made, err := rst.evalScoped(ability.Resolution.Roll, casterNow, targetNow)
			if err != nil {
				return nil, fmt.Errorf("rules: resolve: ability %q resolution roll: %w", ability.ID, err)
			}
			total32, err := int32Checked(total, fmt.Sprintf("ability %q resolution roll total", ability.ID))
			if err != nil {
				return nil, err
			}
			rolls = append(rolls, made.roll(ability.Resolution.RollSrc, tid, total32))

			vsTotal, vsMade, err := rst.evalScoped(ability.Resolution.Vs, casterNow, targetNow)
			if err != nil {
				return nil, fmt.Errorf("rules: resolve: ability %q resolution vs: %w", ability.ID, err)
			}
			vsTotal32, err := int32Checked(vsTotal, fmt.Sprintf("ability %q resolution vs total", ability.ID))
			if err != nil {
				return nil, err
			}
			// Record the vs here and never in rolls: a log is sent rolls (VTT-1243).
			compared = append(compared, vsMade.roll(ability.Resolution.VsSrc, tid, vsTotal32))

			hit := total >= vsTotal
			branchIdx := 1
			if hit {
				branchIdx = 0
			}
			outcomeList := ability.BranchOutcomes[branchIdx]
			word := ability.Resolution.Branches[branchIdx]
			summaryParts = append(summaryParts, fmt.Sprintf("%s on %s: %s, rolled %d", ability.Name, tid, word, total))
			outcomes = append(outcomes, &vttv1.AbilityUsed_Outcome{TargetId: tid, Result: word, Total: total32})

			evs, evRolls, err := rst.applyOutcomes(casterID, tid, outcomeList, ability.ID, word)
			if err != nil {
				return nil, err
			}
			events = append(events, evs...)
			rolls = append(rolls, evRolls...)
		}

		if len(ability.Effects) > 0 {
			evs, evRolls, err := rst.applyOutcomes(casterID, tid, ability.Effects, ability.ID, "effect")
			if err != nil {
				return nil, err
			}
			events = append(events, evs...)
			rolls = append(rolls, evRolls...)
		}
		if ability.Resolution == nil {
			summaryParts = append(summaryParts, fmt.Sprintf("%s on %s", ability.Name, tid))
		}
	}

	thresholdEvents, err := rst.evalThresholds()
	if err != nil {
		return nil, err
	}
	events = append(events, thresholdEvents...)

	abilityUsed := &vttv1.AbilityUsed{
		ActorId:        casterID,
		AbilityId:      ability.ID,
		TargetIds:      append([]string(nil), targetIDs...),
		Rolls:          rolls,
		OutcomeSummary: strings.Join(summaryParts, "; "),
		Outcomes:       outcomes,
		Compared:       compared,
		ReferenceId:    referenceID,
		EntryId:        entryID,
	}
	out := make([]*vttv1.Envelope, 0, len(events)+1)
	out = append(out, abilityUsedEnvelope(abilityUsed))
	out = append(out, events...)
	return out, nil
}

// UnknownTarget is the refusal of a target id that names no actor.
func UnknownTarget(id string) error {
	return fmt.Errorf("rules: resolve: unknown target actor %q", id)
}

// resKey identifies one (actor, resource) pair for the running-value and
// changed-order tracking a single Resolve call needs.
type resKey struct{ actor, resource string }

// resolveState accumulates the in-flight, not-yet-persisted effects of one
// Resolve call: resource values as they'd stand after every change so far
// (running, keyed by resKey — engine.State itself is never mutated), which
// (actor, resource) pairs changed and in what order (changedOrder, for the
// threshold phase), and condition presence as it would stand after every
// apply/remove so far (condOverride, layered over st.Conditions the same
// way running is layered over the actors' actual resource values).
type resolveState struct {
	rs   *Ruleset
	st   *engine.State
	rng  Roller
	item map[string]int

	running      map[resKey]int
	changedOrder []resKey

	condOverride map[string]map[string]bool
}

func (r *resolveState) currentResource(actorID, name string) int {
	if v, ok := r.running[resKey{actorID, name}]; ok {
		return v
	}
	return int(r.st.Actors[actorID].GetResources()[name].GetCurrent())
}

func (r *resolveState) maxResource(actorID, name string) int {
	return int(r.st.Actors[actorID].GetResources()[name].GetMax())
}

// applyDelta computes the post-clamp value for actorID's named resource
// (floor 0, cap at max when max > 0 — EXACTLY engine.Apply's ResourceChanged
// clamp, so the emitted new_value always matches what the engine will
// independently recompute), records the (actor, resource) pair the first
// time it's touched (changedOrder, for the threshold phase), and returns
// the new running value.
func (r *resolveState) applyDelta(actorID, name string, delta int) int {
	nv := r.currentResource(actorID, name) + delta
	if nv < 0 {
		nv = 0
	}
	if upper := r.maxResource(actorID, name); upper > 0 && nv > upper {
		nv = upper
	}
	key := resKey{actorID, name}
	if _, seen := r.running[key]; !seen {
		r.changedOrder = append(r.changedOrder, key)
	}
	r.running[key] = nv
	return nv
}

// reading is one actor's sheet at one point of a use: what an expression
// reads of it, and its derived values, the absent ones included.
type reading struct {
	actor   string
	ctx     EvalContext
	derived map[string]DerivedValue
}

// absent refuses the derived value under key when r's actor cannot compute
// it, naming the actor, the key and why it has no value (VTT-1220).
func (r reading) absent(key string) error {
	d := r.derived[key]
	if !d.Absent() {
		return nil
	}
	return fmt.Errorf("actor %q has no value for derived property %q: %s", r.actor, key, d.Why())
}

// noMaximum refuses a read of the maximum under key when r's actor has none,
// telling a resource held with none from one not held.
func (r reading) noMaximum(key string) error {
	if _, has := r.ctx.Maxima[key]; has {
		return nil
	}
	if _, held := r.ctx.Resources[key]; held {
		return fmt.Errorf("actor %q holds resource %q with no maximum", r.actor, key)
	}
	return fmt.Errorf("actor %q holds no resource %q", r.actor, key)
}

// readingOf is actorID's reading after the use's changes so far. Call it
// again after a resource changes: a derived value moves with one (VTT-1185,
// VTT-1213).
func (r *resolveState) readingOf(actorID string) reading {
	h := holdingOf(r.st.Actors[actorID])
	for key := range h.current {
		h.current[key] = r.currentResource(actorID, key)
	}
	derived := r.rs.derive(h)
	// Keep the delete: a sheet's own value under a derived key is never read,
	// and an absent value is refused by name before it could be (absentRead).
	for key, v := range derived {
		delete(h.numbers, key)
		if !v.Absent() {
			h.numbers[key] = v.Total
		}
	}
	return reading{actor: actorID, ctx: EvalContext{Attrs: h.numbers, Resources: h.current, Maxima: h.maxima}, derived: derived}
}

// absentRead refuses the first derived value or maximum e reads that the
// actor under its scope does not have, naming that actor (VTT-1173,
// VTT-1220). Leave a ref with no reading under its scope to the evaluator.
func absentRead(e *Expr, readings map[Scope]reading) error {
	for _, ref := range e.ScopedRefs() {
		of, read := readings[ref.Scope]
		if !read {
			continue
		}
		var err error
		if ref.Sigil == '@' {
			err = of.absent(ref.Name)
		}
		if ref.Sigil == '^' {
			err = of.noMaximum(ref.Name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// evalHeld evaluates e, a single-actor expression, against holder, and
// refuses an absent derived value or a missing maximum it reads.
func (r *resolveState) evalHeld(e *Expr, holder reading) (int, error) {
	if err := absentRead(e, map[Scope]reading{ScopeNone: holder}); err != nil {
		return 0, err
	}
	return Eval(e, holder.ctx, r.rng)
}

// evalScoped evaluates e against caster and target, answering what it rolled
// and read, and refuses an absent derived value or a missing maximum it reads.
func (r *resolveState) evalScoped(e *Expr, caster, target reading) (int, evaluation, error) {
	if err := absentRead(e, map[Scope]reading{ScopeCaster: caster, ScopeTarget: target}); err != nil {
		return 0, evaluation{}, err
	}
	made := &evaluation{}
	read := scopedResolver(caster.ctx, target.ctx, r.item)
	noting := func(n *Node) (int, error) {
		v, err := read(n)
		if err != nil {
			return 0, err
		}
		of := map[Scope]reading{ScopeCaster: caster, ScopeTarget: target}[n.scope]
		return v, made.note(n, v, of)
	}
	// Never wrap a nil roller: recordingRoller.Roll would panic on it before
	// evalTree refuses the die.
	var roller Roller
	if r.rng != nil {
		roller = &recordingRoller{inner: r.rng, into: made}
	}
	total, err := evalRefs(e, noting, roller)
	if err != nil {
		return 0, evaluation{}, err
	}
	return total, *made, nil
}

func (r *resolveState) hasCondition(actorID, condID string) bool {
	if m, ok := r.condOverride[actorID]; ok {
		if v, ok2 := m[condID]; ok2 {
			return v
		}
	}
	for _, c := range r.st.Conditions[actorID] {
		if c.ID == condID {
			return true
		}
	}
	return false
}

func (r *resolveState) setCondition(actorID, condID string, present bool) {
	if r.condOverride[actorID] == nil {
		r.condOverride[actorID] = map[string]bool{}
	}
	r.condOverride[actorID][condID] = present
}

// applyOutcomes applies outcomes to actorID, the target of the slot being
// resolved, reading casterID's values too, and answers their events and the
// rolls they record; a condition already in the state it asks for appends
// nothing (SPEC-028).
func (r *resolveState) applyOutcomes(casterID, actorID string, outcomes []Outcome, abilityID, phase string) ([]*vttv1.Envelope, []*vttv1.AbilityUsed_Roll, error) {
	var events []*vttv1.Envelope
	var rolls []*vttv1.AbilityUsed_Roll
	reason := fmt.Sprintf("ability:%s:%s", abilityID, phase)

	for _, o := range outcomes {
		switch o.Kind {
		case OutcomeResourceChange:
			rc := o.ResourceChange
			if _, ok := r.st.Actors[actorID].GetResources()[rc.Resource]; !ok {
				return nil, nil, fmt.Errorf("rules: resolve: actor %q has no resource %q required by ability %q", actorID, rc.Resource, abilityID)
			}
			delta, made, err := r.evalScoped(rc.DeltaExpr, r.readingOf(casterID), r.readingOf(actorID))
			if err != nil {
				return nil, nil, fmt.Errorf("rules: resolve: ability %q resource_change on %q: %w", abilityID, rc.Resource, err)
			}
			delta32, err := int32Checked(delta, fmt.Sprintf("ability %q resource_change on %q delta", abilityID, rc.Resource))
			if err != nil {
				return nil, nil, err
			}
			rolls = append(rolls, made.roll(rc.DeltaExprSrc, actorID, delta32))
			nv := r.applyDelta(actorID, rc.Resource, delta)
			if _, err := int32Checked(nv, fmt.Sprintf("ability %q resource_change on %q new_value", abilityID, rc.Resource)); err != nil {
				return nil, nil, err
			}
			events = append(events, resourceChangedEnvelope(actorID, rc.Resource, delta, nv, reason))

		case OutcomeApplyCondition:
			id := o.ApplyCondition.ID
			if !r.hasCondition(actorID, id) {
				events = append(events, conditionAppliedEnvelope(actorID, id, reason))
				r.setCondition(actorID, id, true)
			}

		case OutcomeRemoveCondition:
			id := o.RemoveCondition.ID
			if r.hasCondition(actorID, id) {
				events = append(events, conditionRemovedEnvelope(actorID, id, reason))
				r.setCondition(actorID, id, false)
			}
		}
	}
	return events, rolls, nil
}

// evalThresholds evaluates every (actor, resource) pair that changed value
// during this Resolve call — in the order those pairs first changed — for
// each pair, walking that resource's declared thresholds in manifest
// declaration order (spec §5): apply_condition when "when" is non-zero and
// the condition isn't already present; if remove_when_false is set, remove
// the condition when "when" is zero and it IS present. Not exercised for
// pairs that didn't change this Resolve call — thresholds fire as a
// reaction to a change, not a periodic sweep over all state.
func (r *resolveState) evalThresholds() ([]*vttv1.Envelope, error) {
	byName := make(map[string]*ResourceDef, len(r.rs.Properties))
	for _, p := range r.rs.Properties {
		if p.Resource != nil {
			byName[p.Key] = p.Resource
		}
	}

	var events []*vttv1.Envelope
	for _, key := range r.changedOrder {
		def, ok := byName[key.resource]
		if !ok {
			continue // resource names are cross-validated at Load; defensive only
		}
		holder := r.readingOf(key.actor)
		reason := fmt.Sprintf("threshold:%s", key.resource)

		for j, th := range def.Thresholds {
			v, err := r.evalHeld(th.When, holder)
			if err != nil {
				return nil, fmt.Errorf("rules: resolve: threshold %d on resource %q: %w", j, key.resource, err)
			}
			switch {
			case v != 0:
				if !r.hasCondition(key.actor, th.ApplyCondition) {
					events = append(events, conditionAppliedEnvelope(key.actor, th.ApplyCondition, reason))
					r.setCondition(key.actor, th.ApplyCondition, true)
				}
			case th.RemoveWhenFalse:
				if r.hasCondition(key.actor, th.ApplyCondition) {
					events = append(events, conditionRemovedEnvelope(key.actor, th.ApplyCondition, reason))
					r.setCondition(key.actor, th.ApplyCondition, false)
				}
			}
		}
	}
	return events, nil
}

// evaluation is what one expression's evaluation rolled and read, each in
// the expression's order (VTT-1239, VTT-1240).
type evaluation struct {
	results, sides []int
	operands       []*vttv1.AbilityUsed_Operand
}

// roll is e as the event records it, of the expression src, made for targetID.
func (e evaluation) roll(src, targetID string, total int32) *vttv1.AbilityUsed_Roll {
	return &vttv1.AbilityUsed_Roll{
		Expression: src, Results: toInt32Slice(e.results), Total: total,
		Sides: toInt32Slice(e.sides), TargetId: targetID, Operands: e.operands,
	}
}

// operandKinds is the kind an operand of each ref node records.
var operandKinds = map[nodeKind]vttv1.AbilityUsed_Operand_Kind{
	nodeAttrRef:     vttv1.AbilityUsed_Operand_KIND_NUMBER,
	nodeResourceRef: vttv1.AbilityUsed_Operand_KIND_CURRENT,
	nodeMaxRef:      vttv1.AbilityUsed_Operand_KIND_MAXIMUM,
}

// operandScopes is the scope an operand of each scoped ref records.
var operandScopes = map[Scope]vttv1.AbilityUsed_Operand_Scope{
	ScopeCaster: vttv1.AbilityUsed_Operand_SCOPE_CASTER,
	ScopeTarget: vttv1.AbilityUsed_Operand_SCOPE_TARGET,
	ScopeItem:   vttv1.AbilityUsed_Operand_SCOPE_ITEM,
}

// note records that n read v of the reading of, the zero reading for an
// item's value, with the parts of a derived value (VTT-1241), and refuses a
// value the wire cannot hold.
func (e *evaluation) note(n *Node, v int, of reading) error {
	v32, err := int32Checked(v, "operand "+refDisplay(n))
	if err != nil {
		return err
	}
	o := &vttv1.AbilityUsed_Operand{Scope: operandScopes[n.scope], Kind: operandKinds[n.kind], Key: n.ident, Value: v32}
	// Read no kind here: Load refuses a '#' or '^' read of a derived key
	// (TestAnAbilityReadingADerivedValueCompiles).
	for _, p := range of.derived[n.ident].Parts {
		p32, err := int32Checked(p.Value, fmt.Sprintf("part %q of operand %s", p.Name, refDisplay(n)))
		if err != nil {
			return err
		}
		o.Parts = append(o.Parts, &vttv1.AbilityUsed_Operand_Part{Name: p.Name, Value: p32})
	}
	e.operands = append(e.operands, o)
	return nil
}

// recordingRoller rolls through inner and records each die, with its size,
// into one evaluation, however many dice nodes the expression holds.
type recordingRoller struct {
	inner Roller
	into  *evaluation
}

func (rr *recordingRoller) Roll(n, sides int) ([]int, int) {
	res, total := rr.inner.Roll(n, sides)
	rr.into.results = append(rr.into.results, res...)
	for range res {
		rr.into.sides = append(rr.into.sides, sides)
	}
	return res, total
}

func toInt32Slice(in []int) []int32 {
	out := make([]int32, len(in))
	for i, v := range in {
		// #nosec G115 -- dice results only. The grammar bounds dice at
		// 1..100 count x 1..1000 sides (expr.go), so every element is far
		// inside int32.
		out[i] = int32(v)
	}
	return out
}

// int32Checked converts v to int32, rejecting anything outside the int32 wire
// range with a clean rules error rather than silently truncating. Resolve
// computes resource math and roll totals in 64-bit int, but the contract's
// ResourceChanged.delta/new_value and AbilityUsed_Roll.total fields are int32:
// a legal, loadable expression (the grammar's closed '*' has no magnitude
// bound beyond the int-literal fit) can evaluate past int32, and truncating
// it would either poison Resolve↔engine parity (the engine independently
// recomputes the clamp and rejects the mismatch) or, in the mod-2^32 corner,
// write false Delta testimony into the append-only log. Bounding here keeps
// every emitted value honest — and keeps the pairing with engine.Apply's
// int64 clamp exact.
//
// The usage-spend ResourceChanged is deliberately NOT routed through here:
// its delta is -cost and its new_value is current-cost, and Resolve's own
// insufficient-resource guard already proved cost <= current, where current
// is an int32 — so both provably fit int32 and cannot overflow.
func int32Checked(v int, what string) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("rules: resolve: %s value %d is outside the int32 wire range [%d, %d]", what, v, math.MinInt32, math.MaxInt32)
	}
	return int32(v), nil
}

// --- envelope builders: the payload alone (SPEC-028) ---

func abilityUsedEnvelope(au *vttv1.AbilityUsed) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: au}}
}

func resourceChangedEnvelope(actorID, resource string, delta, newValue int, reason string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceChanged{ResourceChanged: &vttv1.ResourceChanged{
		// #nosec G115 -- callers guarantee int32 range, and the two paths do
		// it differently: the outcome path routes both values through
		// int32Checked immediately before calling (applyOutcomes); the
		// usage-spend path is deliberately exempt because cost <= current is
		// already proven by the insufficient-resource guard and current is an
		// int32 (see int32Checked's doc comment).
		ActorId: actorID, Resource: resource, Delta: int32(delta), NewValue: int32(newValue), Reason: reason,
	}}}
}

func conditionAppliedEnvelope(actorID, conditionID, source string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ConditionApplied{ConditionApplied: &vttv1.ConditionApplied{
		ActorId: actorID, ConditionId: conditionID, Source: source,
	}}}
}

func conditionRemovedEnvelope(actorID, conditionID, reason string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ConditionRemoved{ConditionRemoved: &vttv1.ConditionRemoved{
		ActorId: actorID, ConditionId: conditionID, Reason: reason,
	}}}
}

// --- range geometry (generic grid Chebyshev distance) ---

// findToken returns the token placed for actorID — filtered to sceneID
// when sceneID is non-empty, or searched across every scene when it's
// empty (used to establish the caster's OWN "active scene" in the first
// place). If more than one token happens to reference the same actor (the
// engine does not forbid this), the LOWEST token id wins — a deterministic,
// arbitrary tie-break so range resolution never depends on Go's map
// iteration order.
func findToken(st *engine.State, actorID, sceneID string) (engine.Token, bool) {
	var ids []string
	for id, tok := range st.Tokens {
		if tok.ActorID != actorID {
			continue
		}
		if sceneID != "" && tok.SceneID != sceneID {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return engine.Token{}, false
	}
	sort.Strings(ids)
	return st.Tokens[ids[0]], true
}

func chebyshevDistance(a, b engine.Token) int {
	dx := int(a.X) - int(b.X)
	if dx < 0 {
		dx = -dx
	}
	dy := int(a.Y) - int(b.Y)
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}
