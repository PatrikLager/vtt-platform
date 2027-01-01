package rules

import (
	"fmt"
	"maps"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// SheetFault names a sheet's first entry that does not fit its ruleset, and why
// (SPEC-025, VTT-1010).
type SheetFault struct {
	// Field holds Key: "attributes", "resources", "references", "categories"
	// or "per_value".
	Field  string
	Key    string
	Reason string
	// Form is the form that lists Key, for a key a form lists (VTT-1010).
	Form string
}

// SheetKeyFault answers, each in byte order, the first key of attributes, then
// of resources, that rs does not declare or declares as the other of number and
// resource, then the first of attributes that a form lists, then the first of
// attributes that rs writes per value of a category, then the first of
// attributes, then of resources, that rs declares as derived, or nil (VTT-617,
// VTT-618, VTT-677, VTT-1010, VTT-1062 to VTT-1065, VTT-1215, VTT-1412).
func (rs *Ruleset) SheetKeyFault(attributes, resources []string) *SheetFault {
	if f := rs.keyFault("attributes", attributes, PropertyNumber); f != nil {
		return f
	}
	if f := rs.keyFault("resources", resources, PropertyResource); f != nil {
		return f
	}
	if f := rs.formKeyFault("attributes", attributes); f != nil {
		return f
	}
	if f := rs.perKeyFault(attributes); f != nil {
		return f
	}
	if f := rs.derivedKeyFault("attributes", attributes); f != nil {
		return f
	}
	return rs.derivedKeyFault("resources", resources)
}

// Pass only keys keyFault passes: each is one rs declares.
func (rs *Ruleset) derivedKeyFault(field string, keys []string) *SheetFault {
	for _, key := range slices.Sorted(slices.Values(keys)) {
		if rs.Property(key).Type == PropertyDerived {
			return &SheetFault{Field: field, Key: key,
				Reason: fmt.Sprintf("holds derived property %q, which is computed and never set on a sheet", key)}
		}
	}
	return nil
}

// Pass only keys keyFault passes: each is one rs declares.
func (rs *Ruleset) perKeyFault(attributes []string) *SheetFault {
	for _, key := range slices.Sorted(slices.Values(attributes)) {
		if per := rs.Property(key).Per; per != "" {
			return &SheetFault{Field: "attributes", Key: key,
				Reason: fmt.Sprintf("holds property %q as one number, and it is written per value of category %q", key, per)}
		}
	}
	return nil
}

func (rs *Ruleset) formKeyFault(field string, keys []string) *SheetFault {
	for _, key := range slices.Sorted(slices.Values(keys)) {
		for _, form := range rs.Forms {
			if slices.Contains(form.Properties, key) {
				return &SheetFault{Field: field, Key: key, Form: form.Key,
					Reason: fmt.Sprintf("holds property %q, which form %q lists for its entries", key, form.Key)}
			}
		}
	}
	return nil
}

// SheetSpendFault answers the first of refs, in byte order of their ids, in a
// place that holds abilities naming a limited ability whose resource is not
// among resources, then the first of resources, in byte order, some ability of
// rs spends and none that refs name there does, or nil (VTT-1114, VTT-1117,
// VTT-1118).
func (rs *Ruleset) SheetSpendFault(refs map[string]*vttv1.Reference, resources []string) *SheetFault {
	for _, id := range slices.Sorted(maps.Keys(refs)) {
		if p := rs.Place(refs[id].GetPlace()); p == nil || !p.Abilities {
			continue
		}
		ability := refs[id].GetEntryId()
		if r, limited := rs.Spends(ability); limited && !slices.Contains(resources, r) {
			return referenceFault(id, fmt.Sprintf("names ability %q, which spends resource %q the sheet does not hold", ability, r))
		}
	}
	spent := map[string]bool{}
	for _, ability := range rs.AbilitiesOf(refs) {
		if r, limited := rs.Spends(ability); limited {
			spent[r] = true
		}
	}
	for _, r := range slices.Sorted(slices.Values(resources)) {
		if !spent[r] && rs.anySpends(r) {
			return &SheetFault{Field: "resources", Key: r,
				Reason: fmt.Sprintf("holds resource %q, which no ability the sheet holds spends", r)}
		}
	}
	return nil
}

// ReferenceFault answers the first way r, the reference under id, does not
// fit rs, its ability or else its entry, place and form read before its state
// and its state before its tally, or nil (VTT-1496).
func (rs *Ruleset) ReferenceFault(id string, r *vttv1.Reference) *SheetFault {
	p := rs.Place(r.GetPlace())
	if p != nil && p.Abilities {
		if _, held := rs.Compiled[r.GetEntryId()]; !held {
			return referenceFault(id, fmt.Sprintf("names ability %q, which the ruleset does not hold", r.GetEntryId()))
		}
		if f := stateFault(id, r.GetState(), p); f != nil {
			return f
		}
		if r.Tally != nil {
			return referenceFault(id, fmt.Sprintf("states a tally, and place %q holds abilities, which have none", p.Key))
		}
		return nil
	}
	entry, held := rs.Catalogue[r.GetEntryId()]
	if !held {
		return referenceFault(id, fmt.Sprintf("names entry %q, which the catalogue does not hold", r.GetEntryId()))
	}
	if p == nil {
		return referenceFault(id, fmt.Sprintf("is in place %q, which the ruleset does not declare", r.GetPlace()))
	}
	if !slices.Contains(p.Forms, entry.Form) {
		return referenceFault(id, fmt.Sprintf("names entry %q of form %q, which place %q does not hold", entry.ID, entry.Form, p.Key))
	}
	if f := stateFault(id, r.GetState(), p); f != nil {
		return f
	}
	return tallyFault(id, r.Tally, rs.form(entry.Form))
}

func (rs *Ruleset) form(key string) *Form {
	for i := range rs.Forms {
		if rs.Forms[i].Key == key {
			return &rs.Forms[i]
		}
	}
	return nil
}

// tallyFault refuses a tally an item of form f must not state, or must (VTT-1496).
func tallyFault(id string, tally *int32, f *Form) *SheetFault {
	kept := f != nil && f.Tally != nil
	if tally != nil && !kept {
		return referenceFault(id, "states a tally, and its entry's form keeps none")
	}
	if tally == nil && kept {
		return referenceFault(id, fmt.Sprintf("states no tally, and form %q keeps one, %q: state it, 0 included", f.Key, f.Tally.Name))
	}
	if kept && *tally < 0 {
		return referenceFault(id, fmt.Sprintf("states %q as %d, and it is never below 0", f.Tally.Name, *tally))
	}
	return nil
}

func stateFault(id, state string, p *Place) *SheetFault {
	if state == "" && len(p.States) > 0 {
		return referenceFault(id, fmt.Sprintf("names no state, and place %q names its states", p.Key))
	}
	if state != "" && len(p.States) == 0 {
		return referenceFault(id, fmt.Sprintf("is in state %q, and place %q names none", state, p.Key))
	}
	if state != "" && !slices.Contains(p.States, state) {
		return referenceFault(id, fmt.Sprintf("is in state %q, which place %q does not name", state, p.Key))
	}
	return nil
}

// SheetReferenceFault answers the first of refs, in byte order of their ids,
// that ReferenceFault refuses, then the first naming an entry or ability an
// earlier one names in the same place, when that place holds each once, or nil
// (VTT-1496, VTT-1038, VTT-1155).
func (rs *Ruleset) SheetReferenceFault(refs map[string]*vttv1.Reference) *SheetFault {
	ids := slices.Sorted(maps.Keys(refs))
	for _, id := range ids {
		if f := rs.ReferenceFault(id, refs[id]); f != nil {
			return f
		}
	}
	return rs.copiesFault(ids, refs)
}

// AbilitiesOf answers the ids that refs name in places holding abilities, in
// byte order, each once, or nil when they name none.
func (rs *Ruleset) AbilitiesOf(refs map[string]*vttv1.Reference) []string {
	var ids []string
	for _, r := range refs {
		if p := rs.Place(r.GetPlace()); p != nil && p.Abilities {
			ids = append(ids, r.GetEntryId())
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Pass only references that fit, ids in byte order: Place of an undeclared place
// is nil here, and the first id holding an entry is the one kept.
func (rs *Ruleset) copiesFault(ids []string, refs map[string]*vttv1.Reference) *SheetFault {
	type at struct{ place, entry string }
	// Keep the place in the key: one entry may be held once in each of two
	// places (VTT-1038).
	first := map[at]string{}
	for _, id := range ids {
		r := refs[id]
		k := at{r.GetPlace(), r.GetEntryId()}
		earlier, seen := first[k]
		if !seen {
			first[k] = id
			continue
		}
		if !rs.Place(k.place).Copies {
			return copyFault(id, k.entry, earlier, rs.Place(k.place))
		}
	}
	return nil
}

// CopyFault answers the first of refs but id, in byte order, naming r's entry or
// ability in r's place when it holds each once, or nil (VTT-1131, VTT-1047,
// VTT-1155). Never ask SheetReferenceFault of refs and r for this: it blames the
// first id.
func (rs *Ruleset) CopyFault(refs map[string]*vttv1.Reference, id string, r *vttv1.Reference) *SheetFault {
	p := rs.Place(r.GetPlace())
	if p == nil || p.Copies {
		return nil
	}
	for _, other := range slices.Sorted(maps.Keys(refs)) {
		if other != id && refs[other].GetPlace() == p.Key && refs[other].GetEntryId() == r.GetEntryId() {
			return copyFault(id, r.GetEntryId(), other, p)
		}
	}
	return nil
}

func copyFault(id, entry, holder string, p *Place) *SheetFault {
	noun := "entry"
	if p.Abilities {
		noun = "ability"
	}
	return referenceFault(id, fmt.Sprintf("names %s %q, which reference %q holds in place %q already, "+
		"and that place holds an %s once", noun, entry, holder, p.Key, noun))
}

func referenceFault(id, reason string) *SheetFault {
	return &SheetFault{Field: "references", Key: id, Reason: fmt.Sprintf("reference %q %s", id, reason)}
}

func (rs *Ruleset) anySpends(resource string) bool {
	for id := range rs.Compiled {
		if r, ok := rs.Spends(id); ok && r == resource {
			return true
		}
	}
	return false
}

// Spends answers the resource rs's limited ability abilityID spends (VTT-1114).
func (rs *Ruleset) Spends(abilityID string) (string, bool) {
	c, held := rs.Compiled[abilityID]
	if !held || c.Usage.Limited == nil {
		return "", false
	}
	return c.Usage.Limited.Resource, true
}

// UseFault answers that a's sheet holds cmd's ability by no reference in a place
// that holds abilities, then ItemFault's answer, or nil (VTT-1103).
func (rs *Ruleset) UseFault(a *vttv1.Actor, cmd *vttv1.UseAbility) error {
	if !slices.Contains(rs.AbilitiesOf(a.GetReferences()), cmd.GetAbilityId()) {
		return fmt.Errorf("gateway: use_ability: actor %q does not name ability %q", a.GetActorId(), cmd.GetAbilityId())
	}
	return rs.ItemFault(a, cmd)
}

// ItemFault answers the first way cmd's reference does not fit the item its
// ability draws, or nil, and nil for an ability rs does not hold (VTT-1090).
func (rs *Ruleset) ItemFault(a *vttv1.Actor, cmd *vttv1.UseAbility) error {
	c, held := rs.Compiled[cmd.GetAbilityId()]
	if !held {
		return nil
	}
	use := fmt.Sprintf("rules: resolve: actor %q uses ability %q", a.GetActorId(), c.ID)
	id := cmd.GetReferenceId()
	if c.Item != nil {
		if id == "" {
			return fmt.Errorf("%s naming no reference, and the ability draws an item of form %q from place %q",
				use, c.Item.Form, c.Item.Place)
		}
		r, held := a.GetReferences()[id]
		if !held {
			return fmt.Errorf("%s through reference %q, which the actor's sheet does not hold", use, id)
		}
		if r.GetPlace() != c.Item.Place {
			return fmt.Errorf("%s through reference %q, which is in place %q, not %q", use, id, r.GetPlace(), c.Item.Place)
		}
		if e := rs.Catalogue[r.GetEntryId()]; e == nil || e.Form != c.Item.Form {
			return fmt.Errorf("%s through reference %q, whose entry %q is not of form %q", use, id, r.GetEntryId(), c.Item.Form)
		}
		return nil
	}
	if id != "" {
		return fmt.Errorf("%s through reference %q, and the ability draws no item", use, id)
	}
	return nil
}

func (rs *Ruleset) keyFault(field string, keys []string, want string) *SheetFault {
	for _, key := range slices.Sorted(slices.Values(keys)) {
		p := rs.Property(key)
		if p == nil {
			return &SheetFault{Field: field, Key: key, Reason: fmt.Sprintf("references undeclared property %q", key)}
		}
		if p.Type != want && p.Type != PropertyDerived {
			return &SheetFault{Field: field, Key: key, Reason: fmt.Sprintf("gives %s property %q a %s's value", p.Type, key, want)}
		}
	}
	return nil
}

// SheetCategoryFault answers the first fault of categories, then of perValue,
// each in byte order of keys, or nil: a key rs does not declare, one it
// declares as no category or as no number per value of one, one a form lists,
// a word that is no value of the category, then a value of it perValue gives
// no number (VTT-1406, VTT-1412).
func (rs *Ruleset) SheetCategoryFault(categories map[string]string, perValue map[string]*vttv1.PerValue) *SheetFault {
	for _, key := range slices.Sorted(maps.Keys(categories)) {
		p := rs.Property(key)
		if p == nil {
			return &SheetFault{Field: "categories", Key: key, Reason: fmt.Sprintf("references undeclared property %q", key)}
		}
		if p.Type != PropertyCategory {
			return &SheetFault{Field: "categories", Key: key, Reason: fmt.Sprintf("gives %s property %q a category's value", p.Type, key)}
		}
		if f := rs.formKeyFault("categories", []string{key}); f != nil {
			return f
		}
		if word := categories[key]; p.place(word) < 0 {
			return &SheetFault{Field: "categories", Key: key,
				Reason: fmt.Sprintf("gives category property %q the value %q, which is none of its values", key, word)}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(perValue)) {
		p := rs.Property(key)
		if p == nil {
			return &SheetFault{Field: "per_value", Key: key, Reason: fmt.Sprintf("references undeclared property %q", key)}
		}
		if p.Per == "" {
			return &SheetFault{Field: "per_value", Key: key,
				Reason: fmt.Sprintf("holds %s property %q per value of a category, and it states none", p.Type, key)}
		}
		if f := rs.formKeyFault("per_value", []string{key}); f != nil {
			return f
		}
		category, numbers := rs.Property(p.Per), perValue[key].GetNumbers()
		for _, word := range slices.Sorted(maps.Keys(numbers)) {
			if category.place(word) < 0 {
				return &SheetFault{Field: "per_value", Key: key,
					Reason: fmt.Sprintf("gives property %q a number for %q, which is no value of category %q", key, word, p.Per)}
			}
		}
		for _, value := range category.Values {
			if _, held := numbers[value.Key]; !held {
				return &SheetFault{Field: "per_value", Key: key,
					Reason: fmt.Sprintf("gives property %q no number for value %q of category %q", key, value.Key, p.Per)}
			}
		}
	}
	return nil
}
