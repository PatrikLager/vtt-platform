package rules

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// Resolve answers the batch a use appends, or an error and none (SPEC-028).
// For a use that stops at a question that is one UseAsked (VTT-1441).
func Resolve(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng Roller) ([]*vttv1.Envelope, error) {
	return resolve(rs, st, cmd, rng, terms{})
}

// Rehearse refuses the use Resolve refuses, but for an item that does not fit
// (VTT-1521), and the use any arm of a branch would refuse (VTT-1349), once for
// each option of the input that has the most of them (VTT-1457).
func Rehearse(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng Roller) error {
	most := 1
	for take := 0; take < most; take++ {
		if _, err := resolve(rs, st, cmd, rng, terms{rehearsing: true, take: take, most: &most}); err != nil {
			return err
		}
	}
	return nil
}

// Keep SPEC-028's order: the item, the targets, the cost, the reach, then
// the steps.
func resolve(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng Roller, how terms) ([]*vttv1.Envelope, error) {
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
	use := &resolveState{
		rs: rs, st: st, rng: rng, running: map[resKey]int{}, condOverride: map[string]map[string]bool{}, references: map[string]map[string]*vttv1.Reference{},
		abilityID: ability.ID, abilityName: ability.Name, casterID: casterID, targetIDs: cmd.GetTargetIds(), terms: how,
	}
	used := &vttv1.AbilityUsed{ActorId: casterID, AbilityId: ability.ID, TargetIds: append([]string(nil), use.targetIDs...)}
	if ability.Item != nil {
		used.ReferenceId = cmd.GetReferenceId()
		used.EntryId = caster.GetReferences()[used.ReferenceId].GetEntryId()
		use.item = rs.Catalogue[used.EntryId]
		use.items = []standing{{actor: casterID, id: used.ReferenceId}}
		use.entries = []*Entry{use.item}
	}
	if err := use.named(ability); err != nil {
		return nil, err
	}
	if err := use.afforded(ability, caster); err != nil {
		return nil, err
	}
	if err := use.inReach(ability); err != nil {
		return nil, err
	}

	events := []*vttv1.Envelope{abilityUsedEnvelope(used)}
	if lu := ability.Usage.Limited; lu != nil {
		// Land the cost alone: a buffer does not pay it (VTT-1489).
		spent, err := use.land(casterID, lu.Resource, -lu.Cost)
		if err != nil {
			return nil, err
		}
		events = append(events, resourceChangedEnvelope(spent, fmt.Sprintf("ability:%s:usage", ability.ID)))
	}
	if spent := ability.Usage.Tally; spent != nil {
		event, err := use.spendTally(spent.Cost)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	done, err := use.perform(ability.Procedure)
	if errors.Is(err, errAsked) {
		used.Rolls, used.ChosenTargetIds = use.done.rolls, use.chosenIDs
		used.UntoldActorIds = use.untold(ability)
		return []*vttv1.Envelope{{Payload: &vttv1.Envelope_UseAsked{
			UseAsked: &vttv1.UseAsked{SoFar: used, Question: use.asked},
		}}}, nil
	}
	if err != nil {
		return nil, err
	}
	crossed, err := use.evalThresholds()
	if err != nil {
		return nil, err
	}
	used.Rolls, used.Compared, used.Outcomes = done.rolls, done.compared, done.outcomes
	used.Lookups, used.ChosenTargetIds = done.lookups, use.chosenIDs
	used.UntoldActorIds = use.untold(ability)
	used.OutcomeSummary = summaryOf(ability.Name, appendNew(slices.Clone(use.targetIDs), use.chosenIDs...), done.outcomes)
	return append(append(events, done.events...), crossed...), nil
}

// untold is every actor the use names but its user, when the ability is one its
// target does not notice (VTT-1506).
func (r *resolveState) untold(ability *CompiledPower) []string {
	if ability.Noticed == nil || *ability.Noticed {
		return nil
	}
	named := appendNew(slices.Clone(r.targetIDs), r.chosenIDs...)
	return slices.DeleteFunc(named, func(id string) bool { return id == r.casterID })
}

// named refuses a use that names no target, too many, one twice or one the
// table does not hold.
func (r *resolveState) named(ability *CompiledPower) error {
	if len(r.targetIDs) == 0 {
		return fmt.Errorf("rules: resolve: ability %q requires at least one target", ability.ID)
	}
	if len(r.targetIDs) > ability.Targeting.MaxTargets {
		return fmt.Errorf("rules: resolve: ability %q allows at most %d target(s), got %d", ability.ID, ability.Targeting.MaxTargets, len(r.targetIDs))
	}
	seen := map[string]bool{}
	for _, tid := range r.targetIDs {
		// Refuse a target named twice: each lap over targets would land on it.
		if seen[tid] {
			return fmt.Errorf("rules: resolve: duplicate target id %q", tid)
		}
		if _, ok := r.st.Actors[tid]; !ok {
			return UnknownTarget(tid)
		}
		seen[tid] = true
	}
	return nil
}

// Keep the refusal of a missing resource: a sheet can hold a limited ability
// without the resource it spends (VTT-1110).
func (r *resolveState) afforded(ability *CompiledPower, caster *vttv1.Actor) error {
	if ability.Usage.Tally != nil {
		return r.tallyLeft(ability)
	}
	lu := ability.Usage.Limited
	if lu == nil {
		return nil
	}
	held, ok := caster.GetResources()[lu.Resource]
	if !ok {
		return fmt.Errorf("rules: resolve: actor %q has no resource %q required by ability %q's usage cost", r.casterID, lu.Resource, ability.ID)
	}
	if left := int(held.GetCurrent()) - int(held.GetMin()); left < lu.Cost {
		return fmt.Errorf("rules: resolve: actor %q has insufficient %q to use ability %q (can spend %d, needs %d)", r.casterID, lu.Resource, ability.ID, left, lu.Cost)
	}
	return nil
}

// inReach refuses a use whose caster or target has no token in the caster's
// scene, or whose target stands further off than the ability reaches.
func (r *resolveState) inReach(ability *CompiledPower) error {
	reach := ability.Targeting.Range
	if ability.Targeting.RangeFrom != "" {
		reach = r.item.Values[ability.Targeting.RangeFrom]
	}
	casterTok, ok := findToken(r.st, r.casterID, "")
	if !ok {
		return fmt.Errorf("rules: resolve: actor %q has no token placed (cannot determine range)", r.casterID)
	}
	for _, tid := range r.targetIDs {
		tok, ok := findToken(r.st, tid, casterTok.SceneID)
		if !ok {
			return fmt.Errorf("rules: resolve: target actor %q has no token in the active scene %q (cannot determine range)", tid, casterTok.SceneID)
		}
		if d := chebyshevDistance(casterTok, tok); d > reach {
			return fmt.Errorf("rules: resolve: target actor %q is out of range for ability %q (distance %d > range %d)", tid, ability.ID, d, reach)
		}
	}
	return nil
}

// summaryOf is the use in words: each target in the use's order, with every
// outcome stated for it, or with none (SPEC-007).
func summaryOf(name string, targetIDs []string, outcomes []*vttv1.AbilityUsed_Outcome) string {
	var parts []string
	for _, tid := range targetIDs {
		stated := false
		for _, o := range outcomes {
			if o.GetTargetId() == tid {
				parts = append(parts, fmt.Sprintf("%s on %s: %s, rolled %d", name, tid, o.GetResult(), o.GetTotal()))
				stated = true
			}
		}
		if !stated {
			parts = append(parts, fmt.Sprintf("%s on %s", name, tid))
		}
	}
	return strings.Join(parts, "; ")
}

// UnknownTarget is the refusal of a target id that names no actor.
func UnknownTarget(id string) error {
	return fmt.Errorf("rules: resolve: unknown target actor %q", id)
}

// resKey identifies one (actor, resource) pair for the running-value and
// changed-order tracking a single Resolve call needs.
type resKey struct{ actor, resource string }

// resolveState is one use as its steps have left it so far: resource values,
// conditions and references laid over the state, which is never changed.
type resolveState struct {
	rs   *Ruleset
	st   *engine.State
	rng  Roller
	item *Entry

	running      map[resKey]int
	changedOrder []resKey

	condOverride map[string]map[string]bool

	// references is every sheet's references the use changed, whole. items is
	// where each item the use knows is now, the used one first, and entries what
	// each is, which stays readable once the item is gone.
	references map[string]map[string]*vttv1.Reference
	items      []standing
	entries    []*Entry

	// The use a procedure runs as: target and arm are empty outside theirs.
	abilityID, abilityName, casterID string

	targetIDs   []string
	target, arm string

	// Give a called procedure numbers, labels and dice of its own (VTT-1335).
	// dice holds, for a name a roll is under, that roll's place in done.rolls.
	numbers map[string]int32
	labels  map[string]string
	dice    map[string]int
	done    record

	// reached counts the inputs met, asked is the question that stopped the
	// use, and chosen is each chosen target by the name it is bound to.
	terms
	reached   int32
	asked     *vttv1.Question
	chosen    map[string]string
	chosenIDs []string
	// picked is the index in items of each chosen item by the name it is bound
	// to, noItem where none was offered.
	picked map[string]int
	// firstKnown is each chosen item as known first met it, by its index in
	// items. Leave it shared in apart: known rewrites an index before it is read.
	firstKnown map[int]*lostItem
	// inArmOf is the names whose branch an arm is running for (VTT-1521).
	inArmOf map[string]bool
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

func (r *resolveState) minResource(actorID, name string) int {
	return int(r.st.Actors[actorID].GetResources()[name].GetMin())
}

func (r *resolveState) holds(actorID, resource string) bool {
	_, held := r.st.Actors[actorID].GetResources()[resource]
	return held
}

func (r *resolveState) noResource(actorID, resource string) error {
	return fmt.Errorf("rules: resolve: actor %q has no resource %q required by ability %q", actorID, resource, r.abilityID)
}

// tiesOf is the definition of the resource name, an empty one for a resource
// the ruleset does not declare.
func (r *resolveState) tiesOf(name string) ResourceDef {
	if p := r.rs.Property(name); p != nil && p.Resource != nil {
		return *p.Resource
	}
	return ResourceDef{}
}

// land changes one resource by delta, its buffer and its spill left out. Keep the
// clamp the one engine.Apply makes for ResourceChanged: the fold recomputes it.
func (r *resolveState) land(actorID, name string, delta int) (*vttv1.ResourceChanged, error) {
	was := r.currentResource(actorID, name)
	nv := max(was+delta, r.minResource(actorID, name))
	if upper := r.maxResource(actorID, name); upper > 0 {
		nv = min(nv, upper)
	}
	step := fmt.Sprintf("resource_change on %q", name)
	asked, err := r.fits(step, "delta", delta)
	if err != nil {
		return nil, err
	}
	stands, err := r.fits(step, "new_value", nv)
	if err != nil {
		return nil, err
	}
	changed, err := r.fits(step, "changed", nv-was)
	if err != nil {
		return nil, err
	}
	key := resKey{actorID, name}
	if _, seen := r.running[key]; !seen {
		r.changedOrder = append(r.changedOrder, key)
	}
	r.running[key] = nv
	return &vttv1.ResourceChanged{ActorId: actorID, Resource: name, Delta: asked, NewValue: stands, Changed: &changed}, nil
}

// drain lowers struck's buffer and, before it, the buffer's own, each down to
// its minimum, and answers the entries and what of delta is left (VTT-1489).
func (r *resolveState) drain(actorID, buffer, struck string, delta int) ([]*vttv1.ResourceChanged, int, error) {
	if buffer == "" || delta >= 0 {
		return nil, delta, nil
	}
	made, left, err := r.drain(actorID, r.tiesOf(buffer).Buffer, struck, delta)
	if err != nil {
		return nil, 0, err
	}
	room := r.currentResource(actorID, buffer) - r.minResource(actorID, buffer)
	if left == 0 || room <= 0 || !r.holds(actorID, buffer) {
		return made, left, nil
	}
	share, err := r.land(actorID, buffer, left)
	if err != nil {
		return nil, 0, err
	}
	share.BufferOf = struck
	return append(made, share), min(left+room, 0), nil
}

// beyond is what of asked a change of changed did not take, never more than asked
// and never of the other sign: a value that stood outside its bounds is moved
// further than asked, or the other way.
func beyond(asked, changed int) int {
	if asked < 0 {
		return min(asked-min(changed, 0), 0)
	}
	return max(asked-max(changed, 0), 0)
}

// change asks delta of one resource: its buffers first when it is lowered, then
// the resource, then what it spills into for the rest, as a change of its own.
// It answers every entry made, in that order (VTT-1489, VTT-1490).
func (r *resolveState) change(actorID, name, from string, delta int) ([]*vttv1.ResourceChanged, error) {
	if !r.holds(actorID, name) {
		return nil, r.noResource(actorID, name)
	}
	ties := r.tiesOf(name)
	made, left, err := r.drain(actorID, ties.Buffer, name, delta)
	if err != nil {
		return nil, err
	}
	own, err := r.land(actorID, name, left)
	if err != nil {
		return nil, err
	}
	own.SpilledFrom = from
	made = append(made, own)
	rest := beyond(left, int(own.GetChanged()))
	if rest == 0 || ties.SpillsInto == "" {
		return made, nil
	}
	onward, err := r.change(actorID, ties.SpillsInto, name, rest)
	if err != nil {
		return nil, err
	}
	return append(made, onward...), nil
}

// actorSheet is one actor's sheet at one point of a use: what an expression
// reads of it, and its derived values, the absent ones included.
type actorSheet struct {
	actor   string
	ctx     EvalContext
	derived map[string]DerivedValue
}

// absent refuses the derived value under key when r's actor cannot compute
// it, naming the actor, the key and why it has no value (VTT-1354).
func (r actorSheet) absent(key string) error {
	d := r.derived[key]
	if !d.Absent() {
		return nil
	}
	return fmt.Errorf("actor %q has no value for derived property %q: %s", r.actor, key, d.Why())
}

func (r actorSheet) noNumber(key string) error {
	return fmt.Errorf("actor %q has no value for number property %q: its sheet does not hold it", r.actor, key)
}

func (r actorSheet) noCategory(key string) error {
	return fmt.Errorf("actor %q has no value for category property %q: its sheet does not hold it", r.actor, key)
}

// lacks refuses n, a ref, when r's actor does not have what it reads
// (VTT-1410). Keep these ifs, never a switch (tools/mutation-scope.md).
func (r actorSheet) lacks(n *Node) error {
	if n.kind == nodeMaxRef {
		return r.noMaximum(n.ident)
	}
	if _, held := r.ctx.Categories[n.ident]; n.kind == nodeCategoryRef && !held {
		return r.noCategory(n.ident)
	}
	if n.kind != nodeAttrRef {
		return nil
	}
	if err := r.absent(n.ident); err != nil {
		return err
	}
	_, held := r.ctx.Attrs[n.ident]
	if n.worded() {
		_, held = r.ctx.PerValue[n.ident]
	}
	// See TestAThresholdRefusalNamesItsPositionNotItsExpression.
	if !held && n.scope != ScopeNone {
		return r.noNumber(n.ident)
	}
	return nil
}

// noMaximum refuses a read of the maximum under key when r's actor has none,
// telling a resource held with none from one not held.
func (r actorSheet) noMaximum(key string) error {
	if _, has := r.ctx.Maxima[key]; has {
		return nil
	}
	if _, held := r.ctx.Resources[key]; held {
		return fmt.Errorf("actor %q holds resource %q with no maximum", r.actor, key)
	}
	return fmt.Errorf("actor %q holds no resource %q", r.actor, key)
}

// sheetOf is actorID's sheet after the use's changes so far. Call it
// again after a resource changes: a derived value moves with one (VTT-1185,
// VTT-1353).
func (r *resolveState) sheetOf(actorID string) actorSheet {
	h := holdingOf(r.st.Actors[actorID])
	h.references = r.referencesOf(actorID)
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
	ctx := EvalContext{Attrs: h.numbers, Resources: h.current, Maxima: h.maxima, Categories: h.categories, PerValue: h.perValue}
	return actorSheet{actor: actorID, ctx: ctx, derived: derived}
}

// absentRead refuses the first value e reads that the actor under its scope
// does not have, naming that actor. Leave a ref with no sheet under its scope
// to the evaluator.
func absentRead(e *Expr, sheets map[Scope]actorSheet) error {
	var first error
	e.walk(func(n *Node) {
		of, read := sheets[n.scope]
		if _, ref := refSigils[n.kind]; ref && read && first == nil {
			first = of.lacks(n)
		}
	})
	return first
}

// evalHeld evaluates e, a single-actor expression, against holder, and
// refuses an absent derived value or a missing maximum it reads.
func (r *resolveState) evalHeld(e *Expr, holder actorSheet) (int, error) {
	if err := absentRead(e, map[Scope]actorSheet{ScopeNone: holder}); err != nil {
		return 0, err
	}
	return Eval(e, holder.ctx, r.rng)
}

// scopedSheets is the sheet under each scope, a target with no actor under none.
func scopedSheets(caster, target actorSheet) map[Scope]actorSheet {
	sheets := map[Scope]actorSheet{ScopeCaster: caster}
	if target.actor != "" {
		sheets[ScopeTarget] = target
	}
	return sheets
}

// evalScoped evaluates e against caster and target, answering what it rolled
// and read, and refuses a value it reads that its actor does not have.
func (r *resolveState) evalScoped(e *Expr, caster, target actorSheet) (int, evaluation, error) {
	sheets := scopedSheets(caster, target)
	if err := absentRead(e, sheets); err != nil {
		return 0, evaluation{}, err
	}
	made := &evaluation{}
	read := &stepRead{use: r, sheets: sheets, held: scopedOf(caster.ctx, target.ctx, r.item), made: made}
	// Never wrap a nil roller: recordingRoller.Roll would panic on it before
	// evalTree refuses the die.
	if r.rng != nil {
		read.roller = &recordingRoller{inner: r.rng, into: made}
	}
	total, err := evalRefs(e, read.number, read.roller)
	if err != nil {
		return 0, evaluation{}, err
	}
	return total, *made, nil
}

// evalWord is the value e, one category read, holds for the caster, the
// lap's target or the item, and the operand that records it (VTT-1410).
func (r *resolveState) evalWord(step string, e *Expr) (string, *vttv1.AbilityUsed_Operand, error) {
	caster, target := r.stepSheets()
	if err := absentRead(e, scopedSheets(caster, target)); err != nil {
		return "", nil, r.refused(step, err)
	}
	word, err := scopedOf(caster.ctx, target.ctx, r.item).word(e.root)
	if err != nil {
		return "", nil, r.refused(step, err)
	}
	return word, wordOperand(e.root, word), nil
}

// stepRead resolves one expression of a step, noting each value in made.
type stepRead struct {
	use    *resolveState
	sheets map[Scope]actorSheet
	held   scopedReads
	made   *evaluation
	roller Roller
}

// Keep these ifs, never a switch (tools/mutation-scope.md).
func (s *stepRead) number(n *Node) (int, error) {
	if n.kind == nodeName {
		return s.use.nameRead(n, s.made)
	}
	if n.kind == nodeReading {
		return s.use.diceRead(n, s.made, s.number)
	}
	if n.kind == nodeLookup {
		return lookedUp(s.use.rs.Charts, n, s.number, s.word, s.roller)
	}
	if n.worded() {
		return s.perValue(n)
	}
	if n.kind == nodeResourceRef && n.scope == ScopeItem && n.ident == tallyRef {
		return s.tallyRead(n)
	}
	v, err := s.held.number(n)
	if err != nil {
		return 0, err
	}
	return v, s.made.note(n, v, "", s.sheets[n.scope])
}

func (s *stepRead) word(n *Node) (string, error) {
	word, err := s.held.word(n)
	if err != nil {
		return "", err
	}
	s.made.operands = append(s.made.operands, wordOperand(n, word))
	return word, nil
}

// Note the number before the category read in its brackets (VTT-1240).
func (s *stepRead) perValue(n *Node) (int, error) {
	word := n.word
	if n.index != nil {
		var err error
		if word, err = s.held.word(n.index); err != nil {
			return 0, err
		}
	}
	v, err := s.held.numberFor(n, word)
	if err != nil {
		return 0, err
	}
	if err := s.made.note(n, v, word, actorSheet{}); err != nil {
		return 0, err
	}
	if n.index != nil {
		s.made.operands = append(s.made.operands, wordOperand(n.index, word))
	}
	return v, nil
}

// wordOperand records that n, a category read, held word.
func wordOperand(n *Node, word string) *vttv1.AbilityUsed_Operand {
	return &vttv1.AbilityUsed_Operand{Scope: operandScopes[n.scope], Kind: operandKinds[n.kind], Key: n.ident, Word: word}
}

// nameRead is the number n's name holds, noted in made as an operand.
func (r *resolveState) nameRead(n *Node, made *evaluation) (int, error) {
	v, bound := r.numbers[n.ident]
	if !bound {
		return 0, fmt.Errorf("rules: expr: $%s holds no number", n.ident)
	}
	return int(v), made.note(n, int(v), "", actorSheet{})
}

// subjects answers, for each word a reading's condition is on, that of each
// die among faces.
var subjects = map[string]func(faces []int32) []int32{
	subjectFace: func(faces []int32) []int32 { return faces },
	subjectRank: ranks,
}

// ranks answers each die's place among faces, the highest at 1, dice that
// show the same in the order rolled (VTT-1390).
func ranks(faces []int32) []int32 {
	out := make([]int32, len(faces))
	for i, face := range faces {
		out[i] = 1
		for j, other := range faces {
			if other > face || (other == face && j < i) {
				out[i]++
			}
		}
	}
	return out
}

// diceRead is the reading n of the roll its name is under, recorded among
// that roll's readings with what its condition read, which resolve notes in
// made (VTT-1389, VTT-1391, VTT-1396). It rolls nothing.
func (r *resolveState) diceRead(n *Node, made *evaluation, resolve refResolver) (int, error) {
	at, held := r.dice[n.ident]
	if !held {
		return 0, fmt.Errorf("rules: expr: $%s holds no dice", n.ident)
	}
	before := len(made.operands)
	var right int32
	if n.right != nil {
		v, err := evalTree(n.right, resolve, nil)
		if err != nil {
			return 0, err
		}
		if right, err = int32Checked(v, "the condition of "+n.text); err != nil {
			return 0, err
		}
	}
	faces := r.done.rolls[at].GetResults()
	kept := faces
	if n.is != "" {
		kept = nil
		for i, of := range subjects[n.subject](faces) {
			if comparisons[n.is](of, right) {
				kept = append(kept, faces[i])
			}
		}
	}
	var value int32
	if len(kept) > 0 {
		value = aggregates[n.funcName](kept)
	}
	// Never append to the recorded roll in place: a rehearsal shares it.
	roll := proto.Clone(r.done.rolls[at]).(*vttv1.AbilityUsed_Roll)
	roll.Readings = append(roll.Readings, &vttv1.AbilityUsed_Reading{
		Expression: n.text, Value: value, TargetId: r.target,
		Operands: slices.Clone(made.operands[before:]),
	})
	r.done.rolls[at] = roll
	return int(value), nil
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

// evalThresholds walks, for each resource of an actor the use changed, in
// the order first changed, that resource's thresholds in the order declared,
// and answers the conditions each applies or removes.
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
		holder := r.sheetOf(key.actor)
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
	nodeCategoryRef: vttv1.AbilityUsed_Operand_KIND_CATEGORY,
}

// operandScopes is the scope an operand of each scoped ref records.
var operandScopes = map[Scope]vttv1.AbilityUsed_Operand_Scope{
	ScopeCaster: vttv1.AbilityUsed_Operand_SCOPE_CASTER,
	ScopeTarget: vttv1.AbilityUsed_Operand_SCOPE_TARGET,
	ScopeItem:   vttv1.AbilityUsed_Operand_SCOPE_ITEM,
}

// note records that n read v of the sheet of, the zero sheet for an
// item's value, with the parts of a derived value (VTT-1241) and the word a
// number per value was read for, and refuses a value the wire cannot hold.
func (e *evaluation) note(n *Node, v int, word string, of actorSheet) error {
	v32, err := int32Checked(v, "operand "+refDisplay(n))
	if err != nil {
		return err
	}
	o := &vttv1.AbilityUsed_Operand{Scope: operandScopes[n.scope], Kind: operandKinds[n.kind], Key: n.ident, Value: v32, Word: word}
	// VTT-1430.
	if n.index != nil {
		o.WordScope = operandScopes[n.index.scope]
	}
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

func resourceChangedEnvelope(rc *vttv1.ResourceChanged, reason string) *vttv1.Envelope {
	rc.Reason = reason
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceChanged{ResourceChanged: rc}}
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
