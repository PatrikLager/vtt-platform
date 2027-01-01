package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// The effects that change items (VTT-1500, VTT-1501).
const (
	EffectChangeItem = "change_item"
	EffectMoveItem   = "move_item"
	EffectRemoveItem = "remove_item"
	EffectAddItem    = "add_item"
)

// item reports whether s changes items.
func (s EffectStep) item() bool {
	return s.Effect == EffectChangeItem || s.Effect == EffectMoveItem || s.Effect == EffectRemoveItem || s.Effect == EffectAddItem
}

// itemTitle is s in a refusal's words: its item's name, or its entry's id.
func (s EffectStep) itemTitle() string {
	return fmt.Sprintf("%s %q", s.Effect, s.Item+s.Entry)
}

// usedItem is what an effect's item names when it is the one a use goes through.
const usedItem = "used"

// tallyRef is the one '#' read an item answers (VTT-1498).
const tallyRef = "tally"

func cannotBePut(item string) plain { return plain(item + " cannot be put there.") }
func noLonger(item string) plain    { return plain(item + " is no longer there.") }
func notThatMuch(item string) plain { return plain(item + " does not have that much left.") }

// --- loading ---

// itemForms answers the forms the item def names can have.
func (c *compiler) itemForms(at string, def stepDef) ([]string, error) {
	if def.text["item"] != usedItem {
		held, err := c.read(at+".item", def.text["item"], anItem)
		return held.forms, err
	}
	if c.scope == nil {
		return nil, fieldErr(c.path, at+".item", "names the item used, and the ability names no item")
	}
	return []string{c.scope.item.Form}, nil
}

// entryPlace is the place key, refused when the ruleset declares none or it
// holds abilities.
func (c *compiler) entryPlace(field, key string) (*Place, error) {
	place := c.rs.Place(key)
	if place == nil {
		return nil, fieldErr(c.path, field, fmt.Sprintf("names place %q, which the ruleset does not declare", key))
	}
	if place.Abilities {
		return nil, fieldErr(c.path, field, fmt.Sprintf("names place %q, which holds abilities", key))
	}
	return place, nil
}

// putting holds the place and the state an effect puts an item of forms in
// to the ruleset.
func (c *compiler) putting(at string, def stepDef, forms []string) error {
	key := def.text["place"]
	place, err := c.entryPlace(at+".place", key)
	if err != nil {
		return err
	}
	for _, form := range forms {
		if !slices.Contains(place.Forms, form) {
			return fieldErr(c.path, at+".place", fmt.Sprintf("names place %q, which does not hold form %q", key, form))
		}
	}
	state, set := def.text["state"]
	if set && len(place.States) == 0 {
		return fieldErr(c.path, at+".state", fmt.Sprintf("states %q, and place %q names no states", state, key))
	}
	if !set && len(place.States) > 0 {
		return fieldErr(c.path, at+".state", fmt.Sprintf("must be set: place %q names its states", key))
	}
	if set && !slices.Contains(place.States, state) {
		return fieldErr(c.path, at+".state", fmt.Sprintf("states %q, which place %q does not name", state, key))
	}
	return nil
}

// stateSomewhere refuses a state no place that holds one of forms names.
func (c *compiler) stateSomewhere(at, state string, forms []string) error {
	for _, place := range c.rs.Places {
		holds := slices.ContainsFunc(forms, func(form string) bool { return slices.Contains(place.Forms, form) })
		if holds && slices.Contains(place.States, state) {
			return nil
		}
	}
	return fieldErr(c.path, at+".state", fmt.Sprintf("states %q, which no place holding form %s names", state, quoted(forms)))
}

func (c *compiler) changeItem(at string, def stepDef, step *EffectStep) error {
	forms, err := c.itemForms(at, def)
	if err != nil {
		return err
	}
	_, placed := def.text["place"]
	state, stated := def.text["state"]
	by, counted := def.text["by"]
	if !placed && !stated && !counted {
		return fieldErr(c.path, at, `effect "change_item" must hold at least one of place, state and by`)
	}
	if placed {
		if err := c.putting(at, def, forms); err != nil {
			return err
		}
	}
	if stated && !placed {
		if err := c.stateSomewhere(at, state, forms); err != nil {
			return err
		}
	}
	if !counted {
		return nil
	}
	for _, form := range forms {
		if c.rs.form(form).Tally == nil {
			return fieldErr(c.path, at+".by", fmt.Sprintf("changes a tally, and form %q keeps none", form))
		}
	}
	step.By, err = c.expr(at+".by", by, holdsReadings)
	return err
}

func (c *compiler) moveItem(at string, def stepDef, step *EffectStep) error {
	forms, err := c.itemForms(at, def)
	if err != nil {
		return err
	}
	if step.To, err = c.scopeIn(at+".to", def.text["to"]); err != nil {
		return err
	}
	return c.putting(at, def, forms)
}

func (c *compiler) removeItem(at string, def stepDef, _ *EffectStep) error {
	_, err := c.itemForms(at, def)
	return err
}

// Leave the entry to checkAdded: no entry is loaded yet.
func (c *compiler) addItem(at string, def stepDef, step *EffectStep) error {
	if src, set := def.text["tally"]; set {
		var err error
		if step.Tally, err = c.expr(at+".tally", src, holdsNeither); err != nil {
			return err
		}
	}
	c.added = append(c.added, func(catalogue map[string]*Entry) error { return c.checkAdded(at, def, catalogue) })
	return nil
}

func (c *compiler) checkAdded(at string, def stepDef, catalogue map[string]*Entry) error {
	entry, held := catalogue[def.text["entry"]]
	if !held {
		return fieldErr(c.path, at+".entry", fmt.Sprintf("names entry %q, which the catalogue does not hold", def.text["entry"]))
	}
	if err := c.putting(at, def, []string{entry.Form}); err != nil {
		return err
	}
	_, set := def.text["tally"]
	kept := c.rs.form(entry.Form).Tally != nil
	if kept && !set {
		return fieldErr(c.path, at+".tally", fmt.Sprintf("must be set: form %q keeps a tally", entry.Form))
	}
	if set && !kept {
		return fieldErr(c.path, at+".tally", fmt.Sprintf("states a tally, and form %q keeps none", entry.Form))
	}
	return nil
}

// tallyUsage reads {"cost": n}, n at least 1.
func tallyUsage(raw json.RawMessage) (*TallyUsage, error) {
	var written struct {
		Cost *int `json:"cost"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&written); err != nil {
		return nil, fmt.Errorf("invalid usage.tally: %w", err)
	}
	if written.Cost == nil {
		return nil, errors.New("usage.tally.cost must be set")
	}
	if *written.Cost < 1 {
		return nil, fmt.Errorf("usage.tally.cost must be at least 1 (got %d)", *written.Cost)
	}
	return &TallyUsage{Cost: *written.Cost}, nil
}

func (c *compiler) tallySpent() error {
	if c.scope == nil {
		return fieldErr(c.path, "usage.tally", "spends the tally of the item used, and the ability names no item")
	}
	if form := c.scope.item.Form; c.rs.form(form).Tally == nil {
		return fieldErr(c.path, "usage.tally", fmt.Sprintf("spends the tally of the item used, and form %q keeps none", form))
	}
	return nil
}

// --- running ---

// standing is where an item is: the sheet that holds it and its id there, and
// neither once it is gone. lost is the item as it was before an arm, since run,
// that took it away.
type standing struct {
	actor, id string
	lost      *lostItem
}

type lostItem struct {
	actor, id string
	ref       *vttv1.Reference
}

// itemsHeld is each item as the use has left it, nil for one that is gone.
func (r *resolveState) itemsHeld() []*lostItem {
	held := make([]*lostItem, len(r.items))
	for i := range r.items {
		if at, ref, err := r.itemHeld(i); err == nil {
			held[i] = &lostItem{actor: at.actor, id: at.id, ref: ref}
		}
	}
	return held
}

// lostInArm notes each item that the arm just run took away, as it was in
// before, or as it was first chosen when the arm itself chose it.
func (r *resolveState) lostInArm(before []*lostItem) {
	for i := range r.items {
		was := r.firstKnown[i]
		if i < len(before) {
			was = before[i]
		}
		if _, _, err := r.itemHeld(i); err != nil && was != nil {
			r.items[i].lost = was
		}
	}
}

// putBack undoes the loss of each item an arm took away, for an arm the roll
// did not take: a use that takes the one need not have taken the other.
func (r *resolveState) putBack() {
	for i, at := range r.items {
		if at.lost == nil {
			continue
		}
		id := r.freeID(at.lost.actor, at.lost.id)
		r.put(at.lost.actor, id, at.lost.ref)
		r.items[i] = standing{actor: at.lost.actor, id: id}
	}
}

// referencesOf is actorID's references as the use has left them. Never write
// into it: put replaces it.
func (r *resolveState) referencesOf(actorID string) map[string]*vttv1.Reference {
	if refs, changed := r.references[actorID]; changed {
		return refs
	}
	return r.st.Actors[actorID].GetReferences()
}

// put lays ref under id on actorID's sheet, or takes id off it when ref is nil.
func (r *resolveState) put(actorID, id string, ref *vttv1.Reference) {
	refs := maps.Clone(r.referencesOf(actorID))
	if refs == nil {
		refs = map[string]*vttv1.Reference{}
	}
	refs[id] = ref
	if ref == nil {
		delete(refs, id)
	}
	r.references[actorID] = refs
}

// usedAt is the place in resolveState.items of the item the use goes through.
const usedAt = 0

// noItem stands for an item where a question offered none.
const noItem = -1

// known answers the index in items of the item at, and adds it when no name of
// the use is for it yet: two names for one item follow it together.
func (r *resolveState) known(at standing) int {
	same := func(held standing) bool { return held.actor == at.actor && held.id == at.id }
	if i := slices.IndexFunc(r.items, same); i >= 0 {
		return i
	}
	ref := r.referencesOf(at.actor)[at.id]
	r.items = append(r.items, at)
	r.entries = append(r.entries, r.rs.Catalogue[ref.GetEntryId()])
	r.firstKnown[len(r.items)-1] = &lostItem{actor: at.actor, id: at.id, ref: ref}
	return len(r.items) - 1
}

// named is the index in items of the item s names.
func (s EffectStep) named(r *resolveState) (int, error) {
	if s.Item == usedItem {
		return usedAt, nil
	}
	i, bound := r.picked[s.Item]
	if !bound {
		return noItem, r.refused(s.itemTitle(), fmt.Errorf("name %q holds no item", s.Item))
	}
	return i, nil
}

// itemHeld is the item at i as the use has left it, or a refusal once it is gone.
func (r *resolveState) itemHeld(i int) (standing, *vttv1.Reference, error) {
	at := r.items[i]
	ref, held := r.referencesOf(at.actor)[at.id]
	if !held {
		return at, nil, noLonger(r.entries[i].Name)
	}
	return at, ref, nil
}

// freeID is id when actorID's sheet does not hold it, else the first of id-2,
// id-3 and on that it does not. Never make one at random: Continue runs the
// steps again and must come to the same id.
func (r *resolveState) freeID(actorID, id string) string {
	refs := r.referencesOf(actorID)
	free := id
	for n := 2; refs[free] != nil; n++ {
		free = fmt.Sprintf("%s-%d", id, n)
	}
	return free
}

// unfitting is err, or nil in a rehearsal: whether a sheet has room is the
// table's, and the fixture's says nothing of it.
func (r *resolveState) unfitting(err error) error {
	if r.rehearsing {
		return nil
	}
	return err
}

// Keep these ifs, never a switch (tools/mutation-scope.md).
func (s EffectStep) onItem(r *resolveState) error {
	if s.Effect == EffectAddItem {
		return s.addItem(r)
	}
	i, err := s.named(r)
	if err != nil || i == noItem {
		return err
	}
	at, ref, err := r.itemHeld(i)
	if err != nil {
		return r.unfitting(err)
	}
	if s.Effect == EffectRemoveItem {
		r.items[i] = standing{}
		r.takeOff(at)
		return nil
	}
	if s.Effect == EffectChangeItem {
		return s.changeItem(r, i, at, ref)
	}
	to, err := r.actorOn(s.Effect, s.To)
	if err != nil {
		return err
	}
	next := proto.Clone(ref).(*vttv1.Reference)
	next.Place, next.State = s.Place, s.State
	if to == at.actor {
		return r.changeTo(i, at, ref, next)
	}
	id := r.freeID(to, at.id)
	if r.rs.CopyFault(r.referencesOf(to), id, next) != nil {
		return r.unfitting(cannotBePut(r.entries[i].Name))
	}
	// Keep the removal first: the other way round both sheets hold it for a while.
	r.takeOff(at)
	r.giveTo(to, id, next)
	r.items[i] = standing{actor: to, id: id}
	return nil
}

func (r *resolveState) takeOff(at standing) {
	r.put(at.actor, at.id, nil)
	r.done.events = append(r.done.events, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{
		ReferenceRemoved: &vttv1.ReferenceRemoved{ActorId: at.actor, ReferenceId: at.id}}})
}

func (r *resolveState) giveTo(actorID, id string, ref *vttv1.Reference) {
	r.put(actorID, id, ref)
	r.done.events = append(r.done.events, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{
		ReferenceAdded: &vttv1.ReferenceAdded{ActorId: actorID, ReferenceId: id, Reference: ref}}})
}

func (s EffectStep) changeItem(r *resolveState, i int, at standing, ref *vttv1.Reference) error {
	next := proto.Clone(ref).(*vttv1.Reference)
	if s.Place != "" {
		next.Place, next.State = s.Place, s.State
	}
	if s.State != "" {
		next.State = s.State
	}
	if s.By != nil {
		step := s.itemTitle()
		by, _, err := r.evalStep(step, s.By)
		if err != nil {
			return err
		}
		tally, err := r.tallied(step, r.entries[i].Name, int(ref.GetTally()), by)
		if err != nil || tally == nil {
			return err
		}
		next.Tally = tally
	}
	return r.changeTo(i, at, ref, next)
}

// tallied is was changed by by, refused below 0, or nil and nil for one a
// rehearsal does not take.
func (r *resolveState) tallied(step, item string, was, by int) (*int32, error) {
	if _, err := r.fits(step, "change", by); err != nil {
		return nil, err
	}
	if was+by < 0 {
		return nil, r.unfitting(notThatMuch(item))
	}
	tally, err := r.fits(step, "tally", was+by)
	return &tally, err
}

// changeTo sets the item at i to next, and appends nothing when it is so already.
func (r *resolveState) changeTo(i int, at standing, was, next *vttv1.Reference) error {
	if proto.Equal(was, next) {
		return nil
	}
	states := r.rs.Place(next.GetPlace()).States
	stated := next.GetState() == "" && len(states) == 0 || slices.Contains(states, next.GetState())
	if !stated || r.rs.CopyFault(r.referencesOf(at.actor), at.id, next) != nil {
		return r.unfitting(cannotBePut(r.entries[i].Name))
	}
	r.put(at.actor, at.id, next)
	r.done.events = append(r.done.events, referenceChangedEnvelope(at, next))
	return nil
}

func referenceChangedEnvelope(at standing, ref *vttv1.Reference) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
		ActorId: at.actor, ReferenceId: at.id, Place: ref.GetPlace(), State: ref.GetState(), Tally: ref.Tally}}}
}

func (s EffectStep) addItem(r *resolveState) error {
	to, err := r.actorOn(s.Effect, s.On)
	if err != nil {
		return err
	}
	name := r.rs.Catalogue[s.Entry].Name
	ref := &vttv1.Reference{EntryId: s.Entry, Place: s.Place, State: s.State}
	if s.Tally != nil {
		step := s.itemTitle()
		v, _, err := r.evalStep(step, s.Tally)
		if err != nil {
			return err
		}
		tally, err := r.tallied(step, name, 0, v)
		if err != nil || tally == nil {
			return err
		}
		ref.Tally = tally
	}
	id := r.freeID(to, s.Entry)
	if r.rs.CopyFault(r.referencesOf(to), id, ref) != nil {
		return r.unfitting(cannotBePut(name))
	}
	r.giveTo(to, id, ref)
	return nil
}

// tallyLeft refuses a use that takes more of its item's tally than is left
// (VTT-1499).
func (r *resolveState) tallyLeft(ability *CompiledPower) error {
	_, ref, err := r.itemHeld(usedAt)
	if err != nil {
		return err
	}
	cost := ability.Usage.Tally.Cost
	if left := int(ref.GetTally()); left < cost {
		return plain(fmt.Sprintf("%s has %d %s left, and %s takes %d.",
			r.item.Name, left, r.rs.form(r.item.Form).Tally.Name, ability.Name, cost))
	}
	return nil
}

// spendTally takes cost off the used item's tally, which tallyLeft found enough.
func (r *resolveState) spendTally(cost int) (*vttv1.Envelope, error) {
	at, ref, err := r.itemHeld(usedAt)
	if err != nil {
		return nil, err
	}
	left, err := r.fits("usage", "tally", int(ref.GetTally())-cost)
	if err != nil {
		return nil, err
	}
	next := proto.Clone(ref).(*vttv1.Reference)
	next.Tally = &left
	r.put(at.actor, at.id, next)
	return referenceChangedEnvelope(at, next), nil
}

// tallyRead is #item.tally, the used item's as the use has left it (VTT-1498).
func (s *stepRead) tallyRead(n *Node) (int, error) {
	if len(s.use.items) == 0 {
		return 0, errors.New("rules: expr: #item.tally is read, and the use goes through no item")
	}
	_, ref, err := s.use.itemHeld(usedAt)
	if err != nil {
		return 0, err
	}
	v := int(ref.GetTally())
	return v, s.made.note(n, v, "", actorSheet{})
}
