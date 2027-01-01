package rules

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// record is what a procedure's steps recorded, each list in the order run
// (VTT-1340, VTT-1341, VTT-1342).
type record struct {
	events          []*vttv1.Envelope
	rolls, compared []*vttv1.AbilityUsed_Roll
	outcomes        []*vttv1.AbilityUsed_Outcome
	lookups         []*vttv1.AbilityUsed_Lookup
}

// perform runs steps as the use r holds and answers what they recorded, or
// an error and nothing (VTT-1338).
func (r *resolveState) perform(steps []Step) (record, error) {
	r.numbers, r.labels, r.dice, r.chosen = map[string]int32{}, map[string]string{}, map[string]int{}, map[string]string{}
	r.firstKnown = map[int]*lostItem{}
	r.picked = map[string]int{}
	if err := r.runAll(steps); err != nil {
		return record{}, err
	}
	// The open question was never reached: the steps are not those it began by.
	if r.reached < r.openOrdinal() {
		return record{}, ErrUnfinishable
	}
	return r.done, nil
}

func (r *resolveState) runAll(steps []Step) error {
	for _, s := range steps {
		if err := s.run(r); err != nil {
			return err
		}
	}
	return nil
}

// refused is a step's refusal of the use. Keep the ability and step in front of
// a participant's own words in a rehearsal (VTT-1349).
func (r *resolveState) refused(step string, err error) error {
	var told plain
	if errors.As(err, &told) && !r.rehearsing {
		return told
	}
	return fmt.Errorf("rules: resolve: ability %q %s: %w", r.abilityID, step, err)
}

// evalStep evaluates e for the caster and the lap's target, each as the use
// has left it (VTT-1339). Outside a lap over targets it reads no target.
func (r *resolveState) evalStep(step string, e *Expr) (int, evaluation, error) {
	caster, target := r.stepSheets()
	v, made, err := r.evalScoped(e, caster, target)
	if err != nil {
		return 0, evaluation{}, r.refused(step, err)
	}
	return v, made, nil
}

// stepSheets is the caster's sheet and the lap's target's, zero outside a lap.
func (r *resolveState) stepSheets() (caster, target actorSheet) {
	if r.target != "" {
		target = r.sheetOf(r.target)
	}
	return r.sheetOf(r.casterID), target
}

// fits refuses v, the noun of step, when the wire cannot hold it.
func (r *resolveState) fits(step, noun string, v int) (int32, error) {
	return int32Checked(v, fmt.Sprintf("ability %q %s %s", r.abilityID, step, noun))
}

func (r *resolveState) number(step, name string) (int32, error) {
	v, bound := r.numbers[name]
	if !bound {
		return 0, r.refused(step, fmt.Errorf("name %q holds no number", name))
	}
	return v, nil
}

func (r *resolveState) label(step, name string) (string, error) {
	l, bound := r.labels[name]
	if !bound {
		return "", r.refused(step, fmt.Errorf("name %q holds no label", name))
	}
	return l, nil
}

// actorOn is the caster, or the lap's target, which only a lap over targets has.
func (r *resolveState) actorOn(step string, on Scope) (string, error) {
	if on != ScopeTarget {
		return r.casterID, nil
	}
	if r.target == "" {
		return "", r.refused(step, errors.New("names the target outside an each over targets"))
	}
	return r.target, nil
}

// reason names the innermost arm around the step running, or no arm.
func (r *resolveState) reason() string {
	arm := r.arm
	if arm == "" {
		arm = "effect"
	}
	return fmt.Sprintf("ability:%s:%s", r.abilityID, arm)
}

// valued evaluates e as step, and answers it as the roll a use records.
func (r *resolveState) valued(step string, e *Expr) (int32, *vttv1.AbilityUsed_Roll, error) {
	v, made, err := r.evalStep(step, e)
	if err != nil {
		return 0, nil, err
	}
	total, err := r.fits(step, "total", v)
	if err != nil {
		return 0, nil, err
	}
	return total, made.roll(e.String(), r.target, total), nil
}

func (s RollStep) run(r *resolveState) error {
	total, rolled, err := r.valued(fmt.Sprintf("roll %q", s.As), s.Roll)
	if r.unfit() {
		return ErrUnfinishable
	}
	if err != nil {
		return err
	}
	r.dice[s.As] = len(r.done.rolls)
	r.done.rolls = append(r.done.rolls, rolled)
	r.numbers[s.As] = total
	return nil
}

// Record a let among compared and never among rolls: a log is sent rolls
// (VTT-1342).
func (s LetStep) run(r *resolveState) error {
	total, valued, err := r.valued(fmt.Sprintf("let %q", s.As), s.Let)
	if err != nil {
		return err
	}
	r.done.compared = append(r.done.compared, valued)
	r.numbers[s.As] = total
	return nil
}

// comparisons answers, for each word of Is, whether left is so to right.
var comparisons = map[string]func(left, right int32) bool{
	AtLeast:  func(left, right int32) bool { return left >= right },
	MoreThan: func(left, right int32) bool { return left > right },
	AtMost:   func(left, right int32) bool { return left <= right },
	LessThan: func(left, right int32) bool { return left < right },
	Equal:    func(left, right int32) bool { return left == right },
}

func (s CompareStep) run(r *resolveState) error {
	step := fmt.Sprintf("compare %q", s.As)
	if s.Category != "" {
		return s.byPlace(r, step)
	}
	left, err := r.number(step, s.Compare)
	if err != nil {
		return err
	}
	holds, known := comparisons[s.Is]
	if !known {
		return r.refused(step, fmt.Errorf("unknown comparison %q", s.Is))
	}
	against, valued, err := r.valued(step, s.Against)
	if err != nil {
		return err
	}
	r.done.compared = append(r.done.compared, valued)
	r.labels[s.As] = s.Else
	if holds(left, against) {
		r.labels[s.As] = s.Then
	}
	return nil
}

// VTT-1409. Compare by place in the category's list, never by key.
func (s CompareStep) byPlace(r *resolveState, step string) error {
	read := &Expr{root: &Node{kind: nodeCategoryRef, scope: s.Scope, ident: s.Category}, src: s.Compare}
	held, operand, err := r.evalWord(step, read)
	if err != nil {
		return err
	}
	holds, known := comparisons[s.Is]
	if !known {
		return r.refused(step, fmt.Errorf("unknown comparison %q", s.Is))
	}
	category := r.rs.Property(s.Category)
	r.done.compared = append(r.done.compared, &vttv1.AbilityUsed_Roll{
		Expression: s.Compare, TargetId: r.target, Operands: []*vttv1.AbilityUsed_Operand{operand}})
	r.labels[s.As] = s.Else
	// #nosec G115 -- a place is an index into a ruleset's list of values.
	if holds(int32(category.place(held)), int32(category.place(s.Value))) {
		r.labels[s.As] = s.Then
	}
	return nil
}

// VTT-1416, VTT-1419.
func (s LookupStep) run(r *resolveState) error {
	step := fmt.Sprintf("lookup %q", s.Chart)
	chart := r.rs.Charts[s.Chart]
	looked := &vttv1.AbilityUsed_Lookup{Chart: s.Chart, TargetId: r.target}
	given := make([]KeyValue, 0, len(s.Keys))
	for _, key := range s.Keys {
		value, recorded, err := key.given(r, step)
		if err != nil {
			return err
		}
		given, looked.Keys = append(given, value), append(looked.Keys, recorded)
	}
	answer, err := chart.Lookup(given)
	if err != nil {
		return r.refused(step, err)
	}
	looked.Word = answer.Word
	for i, name := range chart.Numbers {
		v, err := r.fits(step, fmt.Sprintf("number %q", name), answer.Numbers[i])
		if err != nil {
			return err
		}
		looked.Numbers = append(looked.Numbers, &vttv1.AbilityUsed_Lookup_Number{Name: name, Value: v})
		if as, taken := s.Numbers[name]; taken {
			r.numbers[as] = v
		}
	}
	if s.Word != "" {
		r.labels[s.Word] = answer.Word
	}
	r.done.lookups = append(r.done.lookups, looked)
	return nil
}

// Keep these ifs, never a switch (tools/mutation-scope.md).
func (k LookupKey) given(r *resolveState, step string) (KeyValue, *vttv1.AbilityUsed_Lookup_Key, error) {
	recorded := &vttv1.AbilityUsed_Lookup_Key{Name: k.Name}
	if k.Number != nil {
		v, made, err := r.evalStep(step, k.Number)
		if err != nil {
			return KeyValue{}, nil, err
		}
		recorded.Operands = made.operands
		recorded.Number, err = r.fits(step, fmt.Sprintf("key %q", k.Name), v)
		return KeyValue{Number: v}, recorded, err
	}
	if k.Category != nil {
		word, operand, err := r.evalWord(step, k.Category)
		if err != nil {
			return KeyValue{}, nil, err
		}
		recorded.Word, recorded.Operands = word, []*vttv1.AbilityUsed_Operand{operand}
		return KeyValue{Word: word}, recorded, nil
	}
	word, err := r.label(step, k.Label)
	// VTT-1424. Record the label as a bound number is, of no scope.
	recorded.Word, recorded.Operands = word, []*vttv1.AbilityUsed_Operand{{Key: k.Label, Word: word}}
	return KeyValue{Word: word}, recorded, err
}

func (s BandsStep) run(r *resolveState) error {
	of, err := r.number(fmt.Sprintf("bands %q", s.As), s.Of)
	if err != nil {
		return err
	}
	r.labels[s.As] = s.Last
	for _, band := range s.Bands {
		if int(of) <= band.UpTo {
			r.labels[s.As] = band.Label
			break
		}
	}
	return nil
}

func (s OutcomeStep) run(r *resolveState) error {
	step := fmt.Sprintf("outcome %q", s.Outcome)
	result, err := r.label(step, s.Outcome)
	if err != nil {
		return err
	}
	total, err := r.number(step, s.From)
	if err != nil {
		return err
	}
	target, err := r.actorOn(step, ScopeTarget)
	if err != nil {
		return err
	}
	r.done.outcomes = append(r.done.outcomes,
		&vttv1.AbilityUsed_Outcome{TargetId: target, Result: result, Total: total})
	return nil
}

// Keep these ifs, never a switch (tools/mutation-scope.md).
func (s EffectStep) run(r *resolveState) error {
	if s.Effect == EffectResourceChange {
		return s.change(r)
	}
	if s.Effect == EffectApplyCondition {
		return s.mark(r, true)
	}
	if s.Effect == EffectRemoveCondition {
		return s.mark(r, false)
	}
	if s.item() {
		return s.onItem(r)
	}
	return r.refused("effect", fmt.Errorf("unknown effect %q", s.Effect))
}

func (s EffectStep) change(r *resolveState) error {
	actor, err := r.actorOn(s.Effect, s.On)
	if err != nil {
		return err
	}
	if !r.holds(actor, s.Resource) {
		return r.noResource(actor, s.Resource)
	}
	step := fmt.Sprintf("resource_change on %q", s.Resource)
	delta, _, err := r.evalStep(step, s.By)
	if err != nil {
		return err
	}
	if _, err := r.fits(step, "delta", delta); err != nil {
		return err
	}
	made, err := r.change(actor, s.Resource, "", delta)
	if err != nil {
		return err
	}
	for _, rc := range made {
		r.done.events = append(r.done.events, resourceChangedEnvelope(rc, r.reason()))
	}
	return nil
}

// mark applies or removes the condition, and appends nothing for one already
// as asked (SPEC-028).
func (s EffectStep) mark(r *resolveState, present bool) error {
	actor, err := r.actorOn(s.Effect, s.On)
	if err != nil {
		return err
	}
	if r.hasCondition(actor, s.Condition) == present {
		return nil
	}
	r.setCondition(actor, s.Condition, present)
	event := conditionRemovedEnvelope(actor, s.Condition, r.reason())
	if present {
		event = conditionAppliedEnvelope(actor, s.Condition, r.reason())
	}
	r.done.events = append(r.done.events, event)
	return nil
}

func (s BranchStep) run(r *resolveState) error {
	step := fmt.Sprintf("branch %q", s.Branch)
	held, err := r.label(step, s.Branch)
	if err != nil {
		return err
	}
	var taken *Arm
	for i, arm := range s.Arms {
		if arm.Label == held {
			taken = &s.Arms[i]
			continue
		}
		if !r.rehearsing || r.inArmOf[s.Branch] {
			continue
		}
		if err := r.apart(func() error { return s.runArm(r, arm) }); err != nil {
			return err
		}
	}
	if taken == nil {
		return r.refused(step, fmt.Errorf("holds %q, and no arm is for it", held))
	}
	return s.runArm(r, *taken)
}

// runArm runs arm as the arm its branch's name holds.
func (s BranchStep) runArm(r *resolveState, arm Arm) error {
	outer, within := r.arm, r.inArmOf
	r.arm = arm.Label
	r.labels[s.Branch] = arm.Label
	r.inArmOf = maps.Clone(within)
	if r.inArmOf == nil {
		r.inArmOf = map[string]bool{}
	}
	r.inArmOf[s.Branch] = true
	before := r.itemsHeld()
	err := r.runAll(arm.Steps)
	r.arm, r.inArmOf = outer, within
	r.lostInArm(before)
	return err
}

// apart runs run on a copy of what the use has done so far, and leaves the
// use as it was whatever run did (VTT-1349).
func (r *resolveState) apart(run func() error) error {
	kept := *r
	r.running, r.numbers, r.labels = maps.Clone(kept.running), maps.Clone(kept.numbers), maps.Clone(kept.labels)
	r.dice, r.chosen, r.picked = maps.Clone(kept.dice), maps.Clone(kept.chosen), maps.Clone(kept.picked)
	r.chosenIDs = slices.Clone(kept.chosenIDs)
	r.references, r.items = maps.Clone(kept.references), slices.Clone(kept.items)
	r.entries = slices.Clone(kept.entries)
	r.changedOrder = slices.Clone(kept.changedOrder)
	r.condOverride = make(map[string]map[string]bool, len(kept.condOverride))
	for actor, held := range kept.condOverride {
		r.condOverride[actor] = maps.Clone(held)
	}
	r.done = record{
		events: slices.Clone(kept.done.events), rolls: slices.Clone(kept.done.rolls),
		compared: slices.Clone(kept.done.compared), outcomes: slices.Clone(kept.done.outcomes),
		lookups: slices.Clone(kept.done.lookups),
	}
	r.putBack()
	err := run()
	*r = kept
	return err
}

func (s EachStep) run(r *resolveState) error {
	if s.Each == EachTarget {
		return s.overTargets(r)
	}
	if s.Each == EachChosen {
		return s.overChosen(r)
	}
	if s.Each != EachCount {
		return r.refused("each", fmt.Errorf("unknown each %q", s.Each))
	}
	// State no evaluated count in a refusal: its sender is told it (VTT-1338).
	const step = "each count"
	times, _, err := r.evalStep(step, s.Times)
	if err != nil {
		return err
	}
	if times < 0 {
		return r.refused(step, errors.New("the count is below zero"))
	}
	if times > s.Ceiling {
		return r.refused(step, fmt.Errorf("the count is above the ceiling of %d", s.Ceiling))
	}
	for range times {
		if err := r.runAll(s.Steps); err != nil {
			return err
		}
	}
	return nil
}

func (s EachStep) overTargets(r *resolveState) error {
	outer := r.target
	defer func() { r.target = outer }()
	for _, id := range r.targetIDs {
		r.target = id
		if err := r.runAll(s.Steps); err != nil {
			return err
		}
	}
	return nil
}

// Give the steps names of their own and With's rolls (VTT-1335, VTT-1395).
func (s CallStep) run(r *resolveState) error {
	numbers, labels, dice, chosen, picked, within := r.numbers, r.labels, r.dice, r.chosen, r.picked, r.inArmOf
	restore := func() {
		r.numbers, r.labels, r.dice, r.chosen, r.picked, r.inArmOf = numbers, labels, dice, chosen, picked, within
	}
	r.numbers, r.labels, r.dice, r.chosen, r.inArmOf = map[string]int32{}, map[string]string{}, map[string]int{}, map[string]string{}, nil
	r.picked = map[string]int{}
	for name, from := range s.With {
		at, held := dice[from]
		if !held {
			restore()
			return r.refused(fmt.Sprintf("call %q", s.Call), fmt.Errorf("name %q holds no dice", from))
		}
		r.dice[name], r.numbers[name] = at, numbers[from]
	}
	err := r.runAll(s.Steps)
	own, ownLabels, ownChosen, ownPicked := r.numbers, r.labels, r.chosen, r.picked
	restore()
	if err != nil || s.Result == "" {
		return err
	}
	if v, bound := own[s.Result]; bound {
		r.numbers[s.As] = v
		return nil
	}
	if l, bound := ownLabels[s.Result]; bound {
		r.labels[s.As] = l
		return nil
	}
	if id, bound := ownChosen[s.Result]; bound {
		r.chosen[s.As] = id
		return nil
	}
	if i, bound := ownPicked[s.Result]; bound {
		r.picked[s.As] = i
		return nil
	}
	return r.refused(fmt.Sprintf("call %q", s.Call), fmt.Errorf("result %q is not bound", s.Result))
}

func (s RollStep) reads(into *[]Read) {
	*into = append(*into, Read{Where: fmt.Sprintf("roll %q", s.As), Expr: s.Roll})
}

func (s LetStep) reads(into *[]Read) {
	*into = append(*into, Read{Where: fmt.Sprintf("let %q", s.As), Expr: s.Let})
}

func (s CompareStep) reads(into *[]Read) {
	if s.Against != nil {
		where := fmt.Sprintf("compare %q", s.As)
		*into = append(*into, Read{Where: where, Expr: s.Against})
	}
}

func (s LookupStep) reads(into *[]Read) {
	for _, key := range s.Keys {
		for _, e := range []*Expr{key.Number, key.Category} {
			if e != nil {
				*into = append(*into, Read{Where: fmt.Sprintf("lookup %q", s.Chart), Expr: e})
			}
		}
	}
}

func (s BandsStep) reads(*[]Read) {}

func (s OutcomeStep) reads(*[]Read) {}

func (s EffectStep) reads(into *[]Read) {
	if s.By != nil {
		where := fmt.Sprintf("resource_change on %q", s.Resource)
		if s.item() {
			where = s.itemTitle()
		}
		*into = append(*into, Read{Where: where, Expr: s.By})
	}
	if s.Tally != nil {
		*into = append(*into, Read{Where: s.itemTitle(), Expr: s.Tally})
	}
}

func (s BranchStep) reads(into *[]Read) {
	for _, arm := range s.Arms {
		readsOf(arm.Steps, into)
	}
}

func (s EachStep) reads(into *[]Read) {
	if s.Times != nil {
		*into = append(*into, Read{Where: "each count", Expr: s.Times})
	}
	readsOf(s.Steps, into)
}

func (s CallStep) reads(into *[]Read) { readsOf(s.Steps, into) }
