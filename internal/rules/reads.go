package rules

import (
	"fmt"
	"slices"
)

// declared is what an expression's reads by a word are held to.
type declared struct {
	props  []Property
	charts map[string]*Chart
}

func declaredBy(rs *Ruleset) declared { return declared{props: rs.Properties, charts: rs.Charts} }

func (d declared) property(key string) *Property {
	at := slices.IndexFunc(d.props, func(p Property) bool { return p.Key == key })
	if at < 0 {
		return nil
	}
	return &d.props[at]
}

// wordReads refuses, of e at path/field, a number read against its
// property's per (VTT-1411), then a lookup against its chart (VTT-1417). Call
// it after every ref of e is held to its type.
func (d declared) wordReads(path, field string, e *Expr) error {
	for _, n := range e.nodes(nodeAttrRef) {
		if err := d.perRead(path, field, n); err != nil {
			return err
		}
	}
	for _, n := range e.lookups() {
		if err := d.lookup(path, field, n); err != nil {
			return err
		}
	}
	return nil
}

// perRead holds one '@' read to its property's per. Keep these refusals ifs,
// never a switch (tools/mutation-scope.md).
func (d declared) perRead(path, field string, n *Node) error {
	prop := d.property(n.ident)
	if prop == nil || prop.Type != PropertyNumber {
		return nil
	}
	shown := refDisplay(n)
	if prop.Per == "" {
		if n.worded() {
			return fieldErr(path, field, fmt.Sprintf("reads %s, and property %q is not written per value of a category", shown, prop.Key))
		}
		return nil
	}
	per := fmt.Sprintf("property %q is written per value of category %q", prop.Key, prop.Per)
	if !n.worded() {
		return fieldErr(path, field, fmt.Sprintf("reads %s with no word in brackets, and %s", shown, per))
	}
	if n.index != nil && n.index.ident != prop.Per {
		return fieldErr(path, field, fmt.Sprintf("reads %s by category %q, and %s", shown, n.index.ident, per))
	}
	if category := d.property(prop.Per); n.index == nil && category.place(n.word) < 0 {
		return fieldErr(path, field, fmt.Sprintf("reads %s, and %q is no value of category %q", shown, n.word, prop.Per))
	}
	return nil
}

// lookup holds one lookup(...) to its chart: the chart and the number, every
// key once and no other, and each value of its key's kind.
func (d declared) lookup(path, field string, n *Node) error {
	chart := d.charts[n.chart]
	if chart == nil {
		return fieldErr(path, field, noSuchChart(n.chart))
	}
	if !slices.Contains(chart.Numbers, n.ident) {
		return fieldErr(path, field, fmt.Sprintf("reads number %q of chart %q, and its answers hold no such number", n.ident, chart.ID))
	}
	given := map[string]lookupKey{}
	for _, key := range n.keys {
		if _, twice := given[key.name]; twice {
			return fieldErr(path, field, fmt.Sprintf("gives key %q of chart %q twice", key.name, chart.ID))
		}
		if !slices.ContainsFunc(chart.Keys, func(k ChartKey) bool { return k.Name == key.name }) {
			return fieldErr(path, field, fmt.Sprintf("gives key %q, and chart %q has no such key", key.name, chart.ID))
		}
		given[key.name] = key
	}
	for _, key := range chart.Keys {
		value, has := given[key.Name]
		if !has {
			return fieldErr(path, field, fmt.Sprintf("gives no value for key %q of chart %q", key.Name, chart.ID))
		}
		if !value.fits(key) {
			return fieldErr(path, field, fmt.Sprintf("gives key %q of chart %q %s, and the key is %s", key.Name, chart.ID, value.shown(), key.kind()))
		}
	}
	return nil
}

func noSuchChart(id string) string {
	return fmt.Sprintf("looks up chart %q, which the ruleset does not have", id)
}

// fits reports whether k gives key a value of its kind. Keep these ifs,
// never a switch (tools/mutation-scope.md).
func (k lookupKey) fits(key ChartKey) bool {
	category := k.value != nil && k.value.kind == nodeCategoryRef
	if key.Number {
		return k.value != nil && !category
	}
	if key.Category != "" {
		return category && k.value.ident == key.Category
	}
	return slices.Contains(key.Words, k.word)
}

// shown is what k gives its key, as a refusal says it.
func (k lookupKey) shown() string {
	if k.value == nil {
		return fmt.Sprintf("the word %q", k.word)
	}
	if k.value.kind == nodeCategoryRef {
		return refDisplay(k.value)
	}
	return "an expression"
}

// kind is what a lookup gives k, as a refusal says it.
func (k ChartKey) kind() string {
	if k.Number {
		return "a number"
	}
	if k.Category != "" {
		return fmt.Sprintf("category %q", k.Category)
	}
	return "one of the words " + listed(k.Words)
}

// wordOutsideAPart refuses e at path/field when it looks a chart up or reads
// a number by a word (VTT-1418).
func wordOutsideAPart(path, field string, e *Expr) error {
	const only = ", and only a step of a procedure and a derived property's part "
	if lookups := e.lookups(); len(lookups) > 0 {
		return fieldErr(path, field, "holds "+lookups[0].text+only+"look a chart up")
	}
	for _, n := range e.nodes(nodeAttrRef) {
		if n.worded() {
			return fieldErr(path, field, "reads "+refDisplay(n)+only+"read a number by a word")
		}
	}
	return nil
}
