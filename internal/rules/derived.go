package rules

import (
	"errors"
	"fmt"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// DerivedValue is one derived property computed for one actor: its total and
// its parts in the order declared, or what makes it absent (VTT-1179).
type DerivedValue struct {
	Key string
	// Total is the sum of Parts. Never read it of an absent value: it is zero.
	Total int
	Parts []PartValue
	// Missing is the key the holder lacks, which makes the value absent
	// (VTT-1181, VTT-1182).
	Missing string
	// NoMaximum reports that Missing is a resource the holder holds, with no
	// maximum; the value is absent for the want of that maximum.
	NoMaximum bool
	// Fault names the part and the property a fault arose in, then the
	// evaluator's words for it; a value reading that one carries it unchanged.
	Fault string
}

// Absent reports whether v's holder cannot compute it.
func (v DerivedValue) Absent() bool {
	return v.Missing != "" || v.Fault != ""
}

// PartValue is one part's name and the value it evaluated to.
type PartValue struct {
	Name  string
	Value int
}

// Derived answers every derived property rs declares, in declared order,
// computed for the actor of st under actorID, or nil when st holds none.
func (rs *Ruleset) Derived(st *engine.State, actorID string) []DerivedValue {
	a, held := st.Actors[actorID]
	if !held {
		return nil
	}
	computed := rs.derive(holdingOf(a))
	var out []DerivedValue
	for _, p := range rs.Properties {
		if p.Type == PropertyDerived {
			out = append(out, computed[p.Key])
		}
	}
	return out
}

// holding is what one actor's derived values are read from. Change a value
// here to compute from it in place of the state's: derive reads nothing else.
type holding struct {
	numbers map[string]int
	current map[string]int
	// maxima has no key for a resource held with no maximum.
	maxima map[string]int
	// references and categories are the state's own maps: replace one, never
	// write into it.
	references map[string]*vttv1.Reference
	categories map[string]string
	perValue   map[string]map[string]int
}

// holdingOf is a's sheet as the state holds it.
func holdingOf(a *vttv1.Actor) holding {
	h := holding{numbers: map[string]int{}, current: map[string]int{}, maxima: map[string]int{},
		references: a.GetReferences(), categories: a.GetCategories(), perValue: map[string]map[string]int{}}
	for key, held := range a.GetPerValue() {
		h.perValue[key] = map[string]int{}
		for word, v := range held.GetNumbers() {
			h.perValue[key][word] = int(v)
		}
	}
	for key, v := range a.GetAttributes() {
		h.numbers[key] = int(v)
	}
	for key, r := range a.GetResources() {
		h.current[key] = int(r.GetCurrent())
		// Keep engine.Apply's reading of a maximum: none unless above zero.
		if r.GetMax() > 0 {
			h.maxima[key] = int(r.GetMax())
		}
	}
	return h
}

// missingError is a read of a key its holder does not have, or of the maximum
// of a resource it holds with none.
type missingError struct {
	key       string
	noMaximum bool
}

func (e *missingError) Error() string {
	return fmt.Sprintf("rules: expr: the holder has no %q", e.key)
}

// reader resolves what a single-actor expression reads of one holding and
// of the derived values computed from it so far.
type reader struct {
	rs      *Ruleset
	held    holding
	derived map[string]DerivedValue
}

// derive computes every derived property of rs from h, keyed by property.
func (rs *Ruleset) derive(h holding) map[string]DerivedValue {
	r := &reader{rs: rs, held: h, derived: make(map[string]DerivedValue, len(rs.DerivedOrder))}
	// Keep DerivedOrder: a part reads a derived value computed before it.
	for _, key := range rs.DerivedOrder {
		r.derived[key] = r.value(rs.Property(key))
	}
	return r.derived
}

// value computes p, absent on the first part that cannot be evaluated.
func (r *reader) value(p *Property) DerivedValue {
	v := DerivedValue{Key: p.Key}
	for _, part := range p.Parts {
		n, err := evalTree(part.Expression.root, r.resolve, nil)
		if err != nil {
			return absent(p.Key, part.Name, err)
		}
		v.Total += n
		v.Parts = append(v.Parts, PartValue{Name: part.Name, Value: n})
	}
	return v
}

// faultError is a read of a derived value absent for a fault, in its words.
type faultError struct{ fault string }

func (e *faultError) Error() string { return e.fault }

// absent is the value under key that err, met in part, keeps from being
// computed. Leave a faultError's words as they are: they name where it arose.
func absent(key, part string, err error) DerivedValue {
	var missing *missingError
	if errors.As(err, &missing) {
		return DerivedValue{Key: key, Missing: missing.key, NoMaximum: missing.noMaximum}
	}
	var carried *faultError
	if errors.As(err, &carried) {
		return DerivedValue{Key: key, Fault: carried.fault}
	}
	return DerivedValue{Key: key, Fault: fmt.Sprintf("part %q of %q: %s", part, key, err)}
}

// resolve is the refResolver of a single-actor expression. Never hand it a
// scoped ref: it reads the holder whatever the scope.
func (r *reader) resolve(n *Node) (int, error) {
	// Keep these ifs, never a switch (tools/mutation-scope.md).
	if n.kind == nodeSum {
		return r.sum(n.place, n.ident), nil
	}
	if n.kind == nodeLookup {
		return lookedUp(r.rs.Charts, n, r.resolve, r.word, nil)
	}
	if n.worded() {
		return r.perValue(n)
	}
	if n.kind == nodeResourceRef {
		return heldUnder(r.held.current, n.ident)
	}
	if n.kind == nodeMaxRef {
		return r.held.maximum(n.ident)
	}
	if d, computed := r.derived[n.ident]; computed {
		return d.Total, d.absence()
	}
	return heldUnder(r.held.numbers, n.ident)
}

// word is the value the holder has for n, a category read, or a missingError
// naming its key (VTT-1417).
func (r *reader) word(n *Node) (string, error) {
	word, held := r.held.categories[n.ident]
	if !held {
		return "", &missingError{key: n.ident}
	}
	return word, nil
}

// perValue is the number the holder has for the word n is read with, or a
// missingError naming n's key.
func (r *reader) perValue(n *Node) (int, error) {
	word := n.word
	if n.index != nil {
		var err error
		if word, err = r.word(n.index); err != nil {
			return 0, err
		}
	}
	v, held := r.held.perValue[n.ident][word]
	if !held {
		return 0, &missingError{key: n.ident}
	}
	return v, nil
}

// heldUnder is the value values holds under key, or a missingError naming key.
func heldUnder(values map[string]int, key string) (int, error) {
	v, held := values[key]
	if !held {
		return 0, &missingError{key: key}
	}
	return v, nil
}

// maximum is the maximum of the resource under key, or a missingError that
// tells a resource held with none from one not held.
func (h holding) maximum(key string) (int, error) {
	v, has := h.maxima[key]
	if !has {
		_, held := h.current[key]
		return 0, &missingError{key: key, noMaximum: held}
	}
	return v, nil
}

// absence is what reading v answers in place of a value, nil when v is not
// absent: v's own missing key, never the key of v (VTT-1182).
func (v DerivedValue) absence() error {
	if v.Missing != "" {
		return &missingError{key: v.Missing, noMaximum: v.NoMaximum}
	}
	if v.Fault != "" {
		return &faultError{fault: v.Fault}
	}
	return nil
}

// Why is what keeps an absent v from being computed, in a refusal's words.
func (v DerivedValue) Why() string {
	if v.NoMaximum {
		return fmt.Sprintf("the sheet's resource %q has no maximum", v.Missing)
	}
	if v.Missing != "" {
		return fmt.Sprintf("the sheet holds no %q", v.Missing)
	}
	return v.Fault
}

// sum adds the value under key of every entry a reference names in place,
// each reference once, an entry holding none adding nothing (VTT-1175,
// VTT-1176).
func (r *reader) sum(place, key string) int {
	total := 0
	for _, ref := range r.held.references {
		if e := r.rs.Catalogue[ref.GetEntryId()]; e != nil && ref.GetPlace() == place {
			total += e.Values[key]
		}
	}
	return total
}
