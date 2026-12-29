package rules

import (
	"fmt"
	"maps"
	"slices"
)

// substTemplate replaces each "{name}" in raw with bindings[name]. Its output
// is injection-safe only while these load rules hold: an expr parameter parses
// whole and is spliced parenthesized, and a name parameter is one IDENT
// (compiler.parameter); no placeholder sits directly between a sigil and its
// '.' (checkNoScopePositionPlaceholder); no property key or condition id is a
// scope word (reservedScopeWords).
func substTemplate(raw string, bindings map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(raw, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := bindings[name]; ok {
			return v
		}
		// Leave an unbound placeholder as written: the parse that follows refuses it.
		return m
	})
}

// itemScope is what an ability that draws an item may read of it, and each
// read, in order, that checkItemEntries holds every entry of its form to.
type itemScope struct {
	path  string
	item  *AbilityItem
	keys  []string
	reads []itemRead
}

type itemRead struct {
	field, key string
	reach      bool
}

// itemScopeOf refuses an ability's item in VTT-1082's order, or answers what
// the ability may read of it.
func itemScopeOf(rs *Ruleset, path string, it *AbilityItem) (*itemScope, error) {
	// Keep these refusals ifs, never a switch (tools/mutation-scope.md).
	if it.Place == "" {
		return nil, fieldErr(path, "item.place", "must not be empty")
	}
	p := rs.Place(it.Place)
	if p == nil {
		return nil, fieldErr(path, "item.place", fmt.Sprintf("names place %q, which the ruleset does not declare", it.Place))
	}
	if p.Abilities {
		return nil, fieldErr(path, "item.place", fmt.Sprintf("names place %q, which holds abilities", it.Place))
	}
	if it.Form == "" {
		return nil, fieldErr(path, "item.form", "must not be empty")
	}
	if !slices.Contains(p.Forms, it.Form) {
		return nil, fieldErr(path, "item.form", fmt.Sprintf("names form %q, which place %q does not hold", it.Form, p.Key))
	}
	s := &itemScope{path: path, item: it}
	for _, f := range rs.Forms {
		if f.Key == it.Form {
			s.keys = f.Properties
		}
	}
	return s, nil
}

func (s *itemScope) abilityItem() *AbilityItem {
	if s == nil {
		return nil
	}
	return s.item
}

func (s *itemScope) read(path, field string, r ScopedRef) error {
	shown := string(r.Sigil) + "item." + r.Name
	if s == nil {
		return fieldErr(path, field, fmt.Sprintf("reads %s, and the ability names no item", shown))
	}
	if r.Sigil != '@' {
		return fieldErr(path, field, fmt.Sprintf("reads %s, and an item holds number values only", shown))
	}
	if !slices.Contains(s.keys, r.Name) {
		return fieldErr(path, field, fmt.Sprintf("reads %s, which form %q does not list", shown, s.item.Form))
	}
	s.reads = append(s.reads, itemRead{field: field, key: r.Name})
	return nil
}

// checkItemEntries refuses an ability drawing an item of a form no catalogue
// entry has, then an entry of that form holding no value for a key it reads or
// a negative one for its reach, abilities and entries in id order (VTT-1087,
// VTT-1088, VTT-1094).
func checkItemEntries(catalogue map[string]*Entry, scopes map[string]*itemScope) error {
	ids := slices.Sorted(maps.Keys(catalogue))
	for _, id := range slices.Sorted(maps.Keys(scopes)) {
		s := scopes[id]
		var entries []*Entry
		for _, eid := range ids {
			if catalogue[eid].Form == s.item.Form {
				entries = append(entries, catalogue[eid])
			}
		}
		if len(entries) == 0 {
			return fieldErr(s.path, "item.form", fmt.Sprintf("names form %q, which no catalogue entry has", s.item.Form))
		}
		for _, e := range entries {
			if err := s.fits(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *itemScope) fits(e *Entry) error {
	for _, r := range s.reads {
		v, held := e.Values[r.key]
		if !held {
			return fieldErr(s.path, r.field, fmt.Sprintf("reads @item.%s, and entry %q of form %q holds no value for it", r.key, e.ID, e.Form))
		}
		if r.reach && v < 0 {
			return fieldErr(s.path, r.field, fmt.Sprintf("binds @item.%s as the reach, and entry %q of form %q holds %d for it: a reach must not be negative", r.key, e.ID, e.Form, v))
		}
	}
	return nil
}
