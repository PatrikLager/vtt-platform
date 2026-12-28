package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
)

// formatVersion is the one format_version Load reads (VTT-616).
const formatVersion = "3"

// formatVersionWant ends every refusal of a format_version, and tells the
// author what to do (VTT-616).
const formatVersionWant = `this loader reads format_version "3", which declares every property under "properties" with its key, type, name and description (docs/adr/012-the-rules-contract.md)`

// maxIDBytes mirrors internal/engine's bound on an id (SPEC-018).
const maxIDBytes = 128

// maxNameBytes mirrors internal/engine's bound on a name (SPEC-018).
const maxNameBytes = 256

// Load reads and validates the ruleset directory at dir: every file strictly
// decoded, every expression parsed, every property and condition a resource,
// threshold or composed atom reads checked against what the ruleset declares
// (VTT-613, VTT-614), and every ability compiled into Ruleset.Compiled. Every
// error names the offending file and field.
func Load(dir string) (*Ruleset, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("rules: load %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("rules: load %s: not a directory", dir)
	}

	manifest, err := loadManifest(filepath.Join(dir, "ruleset.json"))
	if err != nil {
		return nil, err
	}

	return loadV2(dir, manifest)
}

// loadV2 is the Load path (spec §3, §6): manifest plus conditions/
// (unchanged shape), atoms/, and abilities/-as-compositions, compiled into
// Ruleset.Compiled. Resolve reads Compiled only; v2's abilities/*.json files
// are compositions (decoded into a distinct internal type by
// loadCompositions and consumed only by compile.go), never a standalone
// ability shape.
func loadV2(dir string, manifest *loadedManifest) (*Ruleset, error) {
	conditions, conditionFiles, err := loadConditions(filepath.Join(dir, "conditions"))
	if err != nil {
		return nil, err
	}

	atoms, err := loadAtoms(filepath.Join(dir, "atoms"))
	if err != nil {
		return nil, err
	}

	compositions, err := loadCompositions(filepath.Join(dir, "abilities"), manifest.aimByTeam)
	if err != nil {
		return nil, err
	}

	guide, err := os.ReadFile(filepath.Join(dir, "guide.md"))
	if err != nil {
		return nil, fmt.Errorf("rules: load %s: guide.md: %w", dir, err)
	}

	rs := &Ruleset{
		ID:            manifest.ID,
		Name:          manifest.Name,
		FormatVersion: manifest.FormatVersion,
		Version:       manifest.Version,
		AimByTeam:     manifest.aimByTeam,
		Properties:    manifest.properties,
		DerivedOrder:  manifest.derivedOrder,
		Forms:         manifest.forms,
		Places:        manifest.places,
		Conditions:    conditions,
		Atoms:         atoms,
		Guide:         string(guide),
	}

	if err := crossValidateResources(rs); err != nil {
		return nil, err
	}

	compiled, scopes, err := compileCompositions(rs, atoms, compositions)
	if err != nil {
		return nil, err
	}
	rs.Compiled = compiled

	sheet, err := checkSheet(manifest.path, manifest.sheet, rs)
	if err != nil {
		return nil, err
	}
	rs.Sheet = sheet
	rs.FreeUsageName = manifest.freeUsageName

	// Keep these last: a ruleset with no catalogue meets every other
	// refusal first, in its order.
	catalogue, entryFiles, err := loadCatalogue(filepath.Join(dir, "catalogue"), rs.Forms)
	if err != nil {
		return nil, err
	}
	abilityFiles := make(map[string]string, len(compositions))
	for id, c := range compositions {
		abilityFiles[id] = c.sourcePath
	}
	if err := checkOneNamespace(entryFiles, abilityFiles, conditionFiles); err != nil {
		return nil, err
	}
	if err := checkItemEntries(catalogue, scopes); err != nil {
		return nil, err
	}
	rs.Catalogue = catalogue
	return rs, nil
}

// --- ruleset.json ---

type manifestJSON struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	FormatVersion string         `json:"format_version"`
	Version       string         `json:"version"`
	Properties    []propertyJSON `json:"properties"`
	// A pointer, so that "sheet": [] is told apart from no sheet (VTT-1019).
	Sheet *[]sheetPageJSON `json:"sheet"`
	// A pointer, so that "" is told apart from no name (VTT-857).
	FreeUsageName *string     `json:"free_usage_name"`
	Forms         []formJSON  `json:"forms"`
	Places        []placeJSON `json:"places"`
	AimByTeam     bool        `json:"aim_by_team"`
}

type formJSON struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Properties  []string `json:"properties"`
}

type placeJSON struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Forms       []string `json:"forms"`
	Abilities   bool     `json:"abilities"`
	Copies      bool     `json:"copies"`
	States      []string `json:"states"`
}

type sheetPageJSON struct {
	Name     string             `json:"name"`
	Sections []sheetSectionJSON `json:"sections"`
}

// sheetSectionJSON's pointers tell a kind the section names apart from one
// it leaves out (VTT-1019).
type sheetSectionJSON struct {
	Name       string        `json:"name"`
	Values     *[]string     `json:"values"`
	Conditions *bool         `json:"conditions"`
	Abilities  *[]ShownUsage `json:"abilities"`
	Places     *[]string     `json:"places"`
}

type propertyJSON struct {
	Key            string  `json:"key"`
	Type           string  `json:"type"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	DefaultMaxExpr *string `json:"default_max_expr"`
	// A pointer, so that a number property carrying "thresholds": [] is
	// told apart from one that omits the key (VTT-615).
	Thresholds *[]thresholdJSON `json:"thresholds"`
	// Test this for nil, never for length: an empty list is refused (VTT-1167).
	Parts *[]partJSON `json:"parts"`
}

type partJSON struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

type thresholdJSON struct {
	When           string `json:"when"`
	ApplyCondition string `json:"apply_condition"`
	// RemoveWhenFalse is a *bool, not bool: a plain bool can't distinguish
	// "author wrote false" from "author omitted the key" — both decode to
	// Go's zero value. The field is REQUIRED (spec §4 lists it without a
	// "?"), so absence must be a load error, not a silent false.
	RemoveWhenFalse *bool `json:"remove_when_false"`
}

// loadedManifest is ruleset.json with its properties' expressions parsed,
// which crossValidateResources walks for Refs().
type loadedManifest struct {
	ID            string
	Name          string
	FormatVersion string
	Version       string
	properties    []Property
	path          string
	sheet         *[]sheetPageJSON
	freeUsageName string
	forms         []Form
	places        []Place
	derivedOrder  []string
	aimByTeam     bool
}

// checkFormatVersion refuses any format_version but "3" (VTT-616). It reads
// the field alone, before the shape is decoded, so that a ruleset in a
// retired format is told what to do rather than which field is unknown.
func checkFormatVersion(path string, written json.RawMessage) error {
	if written == nil {
		return fieldErr(path, "format_version", "is absent: "+formatVersionWant)
	}
	var v string
	if json.Unmarshal(written, &v) == nil && v == formatVersion {
		return nil
	}
	return fieldErr(path, "format_version", fmt.Sprintf("unsupported value %s: %s", written, formatVersionWant))
}

func loadManifest(path string) (*loadedManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("rules: %s: %w", path, err)
	}
	var probe struct {
		FormatVersion json.RawMessage `json:"format_version"`
	}
	// A file that is not a JSON object is left to decodeStrict to name.
	if json.Unmarshal(data, &probe) == nil {
		if err := checkFormatVersion(path, probe.FormatVersion); err != nil {
			return nil, err
		}
	}
	var raw manifestJSON
	if err := decodeStrict(path, &raw); err != nil {
		return nil, err
	}
	if raw.ID == "" {
		return nil, fieldErr(path, "id", "must not be empty")
	}
	if raw.Name == "" {
		return nil, fieldErr(path, "name", "must not be empty")
	}
	if raw.Version == "" {
		return nil, fieldErr(path, "version", "must not be empty")
	}
	freeUsageName := ""
	if raw.FreeUsageName != nil {
		if *raw.FreeUsageName == "" {
			return nil, fieldErr(path, "free_usage_name", "must not be empty")
		}
		freeUsageName = *raw.FreeUsageName
	}
	if err := checkManifestBounds(path, &raw); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	props := make([]Property, 0, len(raw.Properties))
	for i, p := range raw.Properties {
		field := fmt.Sprintf("properties[%d]", i)
		if err := checkPropertyKey(path, field+".key", p.Key, seen); err != nil {
			return nil, err
		}
		seen[p.Key] = true
		prop, err := loadProperty(path, field, p)
		if err != nil {
			return nil, err
		}
		props = append(props, prop)
	}
	forms, err := loadForms(path, raw.Forms, props)
	if err != nil {
		return nil, err
	}
	places, err := loadPlaces(path, raw.Places, forms)
	if err != nil {
		return nil, err
	}
	if err := checkPartRefs(path, props, forms, places); err != nil {
		return nil, err
	}
	derivedOrder, err := checkDerived(path, props)
	if err != nil {
		return nil, err
	}

	return &loadedManifest{
		ID: raw.ID, Name: raw.Name, FormatVersion: raw.FormatVersion, Version: raw.Version, properties: props,
		path: path, sheet: raw.Sheet, freeUsageName: freeUsageName, forms: forms, places: places,
		derivedOrder: derivedOrder, aimByTeam: raw.AimByTeam,
	}, nil
}

// loadForms checks each form against the properties declared beside it and
// returns them in order, or nil when there are none (VTT-993, VTT-994, VTT-995).
func loadForms(path string, raw []formJSON, props []Property) ([]Form, error) {
	types := map[string]string{}
	for _, p := range props {
		types[p.Key] = p.Type
	}
	var forms []Form
	keys := map[string]bool{}
	for i, f := range raw {
		field := fmt.Sprintf("forms[%d]", i)
		if f.Key == "" {
			return nil, fieldErr(path, field+".key", "must not be empty")
		}
		if f.Name == "" {
			return nil, fieldErr(path, field+".name", fmt.Sprintf("form %q: must not be empty", f.Key))
		}
		if f.Description == "" {
			return nil, fieldErr(path, field+".description", fmt.Sprintf("form %q: must not be empty", f.Key))
		}
		if keys[f.Key] {
			return nil, fieldErr(path, field+".key", fmt.Sprintf("duplicate form key %q", f.Key))
		}
		keys[f.Key] = true
		listed := map[string]bool{}
		for j, key := range f.Properties {
			pfield := fmt.Sprintf("%s.properties[%d]", field, j)
			if types[key] == "" {
				return nil, fieldErr(path, pfield, fmt.Sprintf("names %q, which no property declares", key))
			}
			if listed[key] {
				return nil, fieldErr(path, pfield, fmt.Sprintf("names %q, which the form lists already", key))
			}
			if types[key] != PropertyNumber {
				return nil, fieldErr(path, pfield, fmt.Sprintf("names %s property %q; a form lists %s properties only", types[key], key, PropertyNumber))
			}
			listed[key] = true
		}
		forms = append(forms, Form(f))
	}
	return forms, nil
}

// loadPlaces checks each place against the forms declared beside it and
// returns them in order, or nil when there are none (VTT-1015, VTT-1016,
// VTT-1076, VTT-1077).
func loadPlaces(path string, raw []placeJSON, forms []Form) ([]Place, error) {
	declared := map[string]bool{}
	for _, f := range forms {
		declared[f.Key] = true
	}
	var places []Place
	keys := map[string]bool{}
	for i, p := range raw {
		field := fmt.Sprintf("places[%d]", i)
		if p.Key == "" {
			return nil, fieldErr(path, field+".key", "must not be empty")
		}
		if p.Name == "" {
			return nil, fieldErr(path, field+".name", fmt.Sprintf("place %q: must not be empty", p.Key))
		}
		if p.Description == "" {
			return nil, fieldErr(path, field+".description", fmt.Sprintf("place %q: must not be empty", p.Key))
		}
		if keys[p.Key] {
			return nil, fieldErr(path, field+".key", fmt.Sprintf("duplicate place key %q", p.Key))
		}
		keys[p.Key] = true
		if p.Abilities && len(p.Forms) > 0 {
			return nil, fieldErr(path, field+".forms", fmt.Sprintf("place %q: holds abilities and must name no form", p.Key))
		}
		if !p.Abilities && len(p.Forms) == 0 {
			return nil, fieldErr(path, field+".forms", fmt.Sprintf("place %q: must name a form", p.Key))
		}
		listed := map[string]bool{}
		for j, key := range p.Forms {
			ffield := fmt.Sprintf("%s.forms[%d]", field, j)
			if !declared[key] {
				return nil, fieldErr(path, ffield, fmt.Sprintf("names %q, which no form declares", key))
			}
			if listed[key] {
				return nil, fieldErr(path, ffield, fmt.Sprintf("names %q, which the place lists already", key))
			}
			listed[key] = true
		}
		named := map[string]bool{}
		for j, state := range p.States {
			sfield := fmt.Sprintf("%s.states[%d]", field, j)
			if state == "" {
				return nil, fieldErr(path, sfield, "must not be empty")
			}
			if named[state] {
				return nil, fieldErr(path, sfield, fmt.Sprintf("names %q, which the place lists already", state))
			}
			named[state] = true
		}
		// Keep these copied: no form or no state holds nil, written [] or not.
		places = append(places, Place{Key: p.Key, Name: p.Name, Description: p.Description,
			Forms: append([]string(nil), p.Forms...), Abilities: p.Abilities, Copies: p.Copies,
			States: append([]string(nil), p.States...)})
	}
	return places, nil
}

// checkPropertyKey refuses a key an expression could not read as one
// identifier, or that another property already declares (VTT-612).
func checkPropertyKey(path, field, key string, seen map[string]bool) error {
	if key == "" {
		return fieldErr(path, field, "must not be empty")
	}
	if !isValidIdentName(key) {
		return fieldErr(path, field, fmt.Sprintf("property key %q must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$ (it is read as '@'+key or '#'+key inside expressions)", key))
	}
	if reservedScopeWords[key] {
		return fieldErr(path, field, fmt.Sprintf("property key %q is a reserved scope word (caster/target/item): \"@%s.x\" would read %s as a scope", key, key, key))
	}
	if seen[key] {
		return fieldErr(path, field, fmt.Sprintf("duplicate property key %q", key))
	}
	return nil
}

// loadProperty checks one property's words and type, and parses what a
// resource or a derived property carries (VTT-610, VTT-1207, VTT-615,
// VTT-1167, VTT-1198).
func loadProperty(path, field string, p propertyJSON) (Property, error) {
	if p.Name == "" {
		return Property{}, fieldErr(path, field+".name", fmt.Sprintf("property %q: must not be empty", p.Key))
	}
	if p.Description == "" {
		return Property{}, fieldErr(path, field+".description", fmt.Sprintf("property %q: must not be empty", p.Key))
	}
	prop := Property{Key: p.Key, Type: p.Type, Name: p.Name, Description: p.Description}
	switch p.Type {
	case PropertyNumber:
		if p.DefaultMaxExpr != nil {
			return Property{}, fieldErr(path, field+".default_max_expr", fmt.Sprintf("property %q is a number; only a resource carries this field", p.Key))
		}
		if p.Thresholds != nil {
			return Property{}, fieldErr(path, field+".thresholds", fmt.Sprintf("property %q is a number; only a resource carries this field", p.Key))
		}
		if p.Parts != nil {
			return Property{}, fieldErr(path, field+".parts", fmt.Sprintf("property %q is a number; only a derived property carries this field", p.Key))
		}
		return prop, nil
	case PropertyResource:
		def, err := loadResourceDef(path, field, p)
		if err != nil {
			return Property{}, err
		}
		if p.Parts != nil {
			return Property{}, fieldErr(path, field+".parts", fmt.Sprintf("property %q is a resource; only a derived property carries this field", p.Key))
		}
		prop.Resource = def
		return prop, nil
	case PropertyDerived:
		if p.DefaultMaxExpr != nil {
			return Property{}, fieldErr(path, field+".default_max_expr", fmt.Sprintf("property %q is derived; only a resource carries this field", p.Key))
		}
		if p.Thresholds != nil {
			return Property{}, fieldErr(path, field+".thresholds", fmt.Sprintf("property %q is derived; only a resource carries this field", p.Key))
		}
		parts, err := loadParts(path, field, p)
		if err != nil {
			return Property{}, err
		}
		prop.Parts = parts
		return prop, nil
	}
	return Property{}, fieldErr(path, field+".type", fmt.Sprintf("property %q: unknown type %q (want %q, %q or %q)", p.Key, p.Type, PropertyNumber, PropertyResource, PropertyDerived))
}

// loadParts parses a derived property's parts in the order written, each a
// single-actor position (VTT-1166, VTT-1168, VTT-1169, VTT-1208).
func loadParts(path, field string, p propertyJSON) ([]Part, error) {
	if p.Parts == nil || len(*p.Parts) == 0 {
		return nil, fieldErr(path, field+".parts", fmt.Sprintf("property %q: a derived property carries at least one part", p.Key))
	}
	parts := make([]Part, 0, len(*p.Parts))
	names := map[string]bool{}
	for j, raw := range *p.Parts {
		pfield := fmt.Sprintf("%s.parts[%d]", field, j)
		refuse := func(sub, msg string) ([]Part, error) {
			return nil, fieldErr(path, pfield+sub, fmt.Sprintf("property %q: %s", p.Key, msg))
		}
		if raw.Name == "" {
			return refuse(".name", "must not be empty")
		}
		if names[raw.Name] {
			return refuse(".name", fmt.Sprintf("duplicate part name %q", raw.Name))
		}
		names[raw.Name] = true
		e, err := Parse(raw.Expression)
		if err != nil {
			return refuse(".expression", err.Error())
		}
		if e.HasDice() {
			return refuse(".expression", "must not contain dice (a part is evaluated without recording its rolls)")
		}
		if ref, ok := itemRefIn(e); ok {
			return refuse(".expression", fmt.Sprintf("reads %s, and a part is a single-actor position, which reads no item", ref))
		}
		if hasScopedRef(e) {
			return refuse(".expression", "must not contain a scoped reference (@caster.x / @target.x): a part is a single-actor position, write a bare reference instead")
		}
		parts = append(parts, Part{Name: raw.Name, Expression: e, ExpressionSrc: raw.Expression})
	}
	return parts, nil
}

// checkPartRefs checks what every part of props reads against props, forms
// and places: '@' a number no form lists or a derived property, '#' and '^' a
// resource, a sum a place and a property (VTT-1170, VTT-1199, VTT-1177).
func checkPartRefs(path string, props []Property, forms []Form, places []Place) error {
	types := make(map[string]string, len(props))
	for _, p := range props {
		types[p.Key] = p.Type
	}
	listedBy := map[string]string{}
	for _, f := range forms {
		for _, key := range f.Properties {
			if _, ok := listedBy[key]; !ok {
				listedBy[key] = f.Key
			}
		}
	}
	for i, p := range props {
		for j, part := range p.Parts {
			field := fmt.Sprintf("properties[%d].parts[%d].expression", i, j)
			numbers, resources := part.Expression.Refs()
			for _, key := range numbers {
				if types[key] == PropertyDerived {
					continue
				}
				if err := checkPropertyRef(path, field, key, PropertyNumber, types); err != nil {
					return err
				}
				if form, ok := listedBy[key]; ok {
					return fieldErr(path, field, fmt.Sprintf("reads number property %q, which form %q lists: no sheet holds it", key, form))
				}
			}
			for _, key := range append(resources, part.Expression.MaxRefs()...) {
				if err := checkPropertyRef(path, field, key, PropertyResource, types); err != nil {
					return err
				}
			}
			for _, sum := range part.Expression.Sums() {
				if err := checkSum(path, field, sum, forms, places); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkDerived refuses the derived properties that read each other, and
// otherwise returns their keys, each after every derived key it reads
// (VTT-1171, VTT-1172, VTT-1211). Call it after checkPartRefs: a part's other
// faults are refused before a ring.
func checkDerived(path string, props []Property) ([]string, error) {
	var keys []string
	for _, p := range props {
		if p.Type == PropertyDerived {
			keys = append(keys, p.Key)
		}
	}
	// Keep reads to derived keys: the order below waits on every key in it.
	reads, readBy := map[string][]string{}, map[string][]string{}
	for _, p := range props {
		for _, part := range p.Parts {
			numbers, _ := part.Expression.Refs()
			for _, key := range numbers {
				if slices.Contains(keys, key) {
					reads[p.Key] = append(reads[p.Key], key)
					readBy[key] = append(readBy[key], p.Key)
				}
			}
		}
	}
	// Keep the byte order: of several groups the lowest key's is refused,
	// and that key is its group's lowest (VTT-1172).
	for _, key := range slices.Sorted(slices.Values(keys)) {
		read := reached(key, reads)
		if !read[key] {
			continue
		}
		reading := reached(key, readBy)
		group := slices.DeleteFunc(slices.Sorted(maps.Keys(read)), func(k string) bool { return !reading[k] })
		return nil, fieldErr(path, "properties", fmt.Sprintf(
			"property %q: is in a cycle of derived properties reading each other: %q", key, group))
	}

	var order []string
	placed := map[string]bool{}
	waits := func(key string) bool {
		return slices.ContainsFunc(reads[key], func(read string) bool { return !placed[read] })
	}
	for len(order) < len(keys) {
		// Keep the break: the first declared key free to come next comes next.
		for _, key := range keys {
			if placed[key] || waits(key) {
				continue
			}
			placed[key] = true
			order = append(order, key)
			break
		}
	}
	return order, nil
}

// reached answers every key a walk from key along edges meets, key itself
// only when the walk comes back to it.
func reached(key string, edges map[string][]string) map[string]bool {
	met := map[string]bool{}
	var walk func(at string)
	walk = func(at string) {
		for _, next := range edges[at] {
			// Keep the check: without it a ring never ends the walk.
			if !met[next] {
				met[next] = true
				walk(next)
			}
		}
	}
	walk(key)
	return met
}

// checkSum refuses a sum unless it names a declared place that holds entries
// and a property that a form the place holds lists (VTT-1177).
func checkSum(path, field string, sum SumRef, forms []Form, places []Place) error {
	// Keep these refusals ifs, never a switch (tools/mutation-scope.md).
	at := slices.IndexFunc(places, func(p Place) bool { return p.Key == sum.Place })
	if at < 0 {
		return fieldErr(path, field, fmt.Sprintf("sums over place %q, which the ruleset does not declare", sum.Place))
	}
	if places[at].Abilities {
		return fieldErr(path, field, fmt.Sprintf("sums over place %q, which holds abilities", sum.Place))
	}
	for _, f := range forms {
		if slices.Contains(places[at].Forms, f.Key) && slices.Contains(f.Properties, sum.Key) {
			return nil
		}
	}
	return fieldErr(path, field, fmt.Sprintf("sums property %q over place %q, and no form that place holds lists it", sum.Key, sum.Place))
}

// sumOutsideAPart refuses e at path/field when it holds a sum (VTT-1178).
func sumOutsideAPart(path, field string, e *Expr) error {
	if sums := e.Sums(); len(sums) > 0 {
		return fieldErr(path, field, fmt.Sprintf("holds %s, and only a derived property's part holds a sum", sums[0]))
	}
	return nil
}

// loadResourceDef parses a resource property's default maximum and
// thresholds. Both are single-actor positions: a scoped ref has no second
// actor to read here, so it is refused at load.
func loadResourceDef(path, field string, p propertyJSON) (*ResourceDef, error) {
	def := &ResourceDef{}
	if p.DefaultMaxExpr != nil {
		e, err := Parse(*p.DefaultMaxExpr)
		if err != nil {
			return nil, fieldErr(path, field+".default_max_expr", err.Error())
		}
		if err := sumOutsideAPart(path, field+".default_max_expr", e); err != nil {
			return nil, err
		}
		if r, ok := maxRefIn(e); ok {
			return nil, fieldErr(path, field+".default_max_expr", fmt.Sprintf("reads %s, and a default maximum reads no maximum", r))
		}
		if e.HasDice() {
			return nil, fieldErr(path, field+".default_max_expr", "must not contain dice (v1: default_max_expr is evaluated without recording its rolls)")
		}
		if ref, ok := itemRefIn(e); ok {
			return nil, fieldErr(path, field+".default_max_expr", fmt.Sprintf("reads %s, and default_max_expr is a single-actor position, which reads no item", ref))
		}
		if hasScopedRef(e) {
			return nil, fieldErr(path, field+".default_max_expr", "must not contain a scoped reference (@caster.x / @target.x): default_max_expr is a single-actor position, write a bare reference instead")
		}
		def.DefaultMaxExpr = e
		def.DefaultMaxExprSrc = *p.DefaultMaxExpr
	}
	if p.Thresholds == nil {
		return def, nil
	}
	for j, th := range *p.Thresholds {
		thField := fmt.Sprintf("%s.thresholds[%d]", field, j)
		if th.When == "" {
			return nil, fieldErr(path, thField+".when", "must not be empty")
		}
		if th.ApplyCondition == "" {
			return nil, fieldErr(path, thField+".apply_condition", "must not be empty")
		}
		if th.RemoveWhenFalse == nil {
			return nil, fieldErr(path, thField+".remove_when_false", "must be set (true or false; the key must be present)")
		}
		whenExpr, err := Parse(th.When)
		if err != nil {
			return nil, fieldErr(path, thField+".when", err.Error())
		}
		if err := sumOutsideAPart(path, thField+".when", whenExpr); err != nil {
			return nil, err
		}
		if whenExpr.HasDice() {
			return nil, fieldErr(path, thField+".when", "must not contain dice (v1: a threshold 'when' is evaluated without recording its rolls, which would break the rolled-once-recorded-forever testimony contract)")
		}
		if ref, ok := itemRefIn(whenExpr); ok {
			return nil, fieldErr(path, thField+".when", fmt.Sprintf("reads %s, and threshold when is a single-actor position, which reads no item", ref))
		}
		if hasScopedRef(whenExpr) {
			return nil, fieldErr(path, thField+".when", "must not contain a scoped reference (@caster.x / @target.x): threshold when is a single-actor position, write a bare reference instead")
		}
		def.Thresholds = append(def.Thresholds, Threshold{
			When:            whenExpr,
			WhenSrc:         th.When,
			ApplyCondition:  th.ApplyCondition,
			RemoveWhenFalse: *th.RemoveWhenFalse,
		})
	}
	return def, nil
}

// --- conditions/*.json ---

type conditionJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func loadConditions(dir string) (map[string]*Condition, map[string]string, error) {
	out := map[string]*Condition{}
	files := map[string]string{}
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range paths {
		var raw conditionJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, nil, err
		}
		if raw.ID == "" {
			return nil, nil, fieldErr(path, "id", "must not be empty")
		}
		if len(raw.ID) > maxIDBytes {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
		}
		if raw.Name == "" {
			return nil, nil, fieldErr(path, "name", "must not be empty")
		}
		if reservedScopeWords[raw.ID] {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("condition id %q is a reserved scope word (caster/target/item): reserved against condition ids too so a condition-kind param binding cannot occupy a ref scope position (finding F2)", raw.ID))
		}
		if _, dup := out[raw.ID]; dup {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("duplicate condition id %q", raw.ID))
		}
		out[raw.ID] = &Condition{ID: raw.ID, Name: raw.Name, Description: raw.Description}
		files[raw.ID] = path
	}
	return out, files, nil
}

// --- catalogue/*.json ---

type entryJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Form        string `json:"form"`
	// A pointer, so that "" is told apart from no extends (VTT-1003).
	Extends *string `json:"extends"`
	// Keep values raw: null decodes into an integer as 0 without error (VTT-999).
	Values map[string]json.RawMessage `json:"values"`
}

// loadCatalogue checks each entry under dir against the forms and returns the
// entries and their files, each keyed by id, extends resolved (VTT-997 to
// VTT-999, VTT-1002, VTT-1003).
func loadCatalogue(dir string, forms []Form) (map[string]*Entry, map[string]string, error) {
	listed := make(map[string]map[string]bool, len(forms))
	for _, f := range forms {
		listed[f.Key] = toSet(f.Properties)
	}
	out := map[string]*Entry{}
	files, extends := map[string]string{}, map[string]string{}
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range paths {
		var raw entryJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, nil, err
		}
		for _, f := range []struct{ field, value string }{
			{"id", raw.ID}, {"name", raw.Name}, {"description", raw.Description}, {"form", raw.Form},
		} {
			if f.value == "" {
				return nil, nil, fieldErr(path, f.field, "must not be empty")
			}
		}
		if len(raw.ID) > maxIDBytes {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
		}
		if earlier, dup := files[raw.ID]; dup {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("duplicate entry id %q, declared by %s", raw.ID, earlier))
		}
		keys, declared := listed[raw.Form]
		if !declared {
			return nil, nil, fieldErr(path, "form", fmt.Sprintf("names %q, which no form declares", raw.Form))
		}
		values, err := entryValues(path, raw, keys)
		if err != nil {
			return nil, nil, err
		}
		files[raw.ID] = path
		out[raw.ID] = &Entry{ID: raw.ID, Name: raw.Name, Description: raw.Description, Form: raw.Form, Values: values}
		if raw.Extends != nil {
			extends[raw.ID] = *raw.Extends
		}
	}
	// Keep this after the loop: an extends may name an entry a later file declares.
	if err := resolveExtends(out, extends, files); err != nil {
		return nil, nil, err
	}
	return out, files, nil
}

// resolveExtends checks each entry's extends, in id order, then gives each
// entry every value of its chain it does not set, the nearest first (VTT-1002,
// VTT-1003).
func resolveExtends(catalogue map[string]*Entry, extends, files map[string]string) error {
	ids := slices.Sorted(maps.Keys(extends))
	// Check every link before any walk: a walk reads the entry each link names.
	for _, id := range ids {
		// Keep these refusals ifs, never a switch (tools/mutation-scope.md).
		if extends[id] == "" {
			return fieldErr(files[id], "extends", "must not be empty")
		}
		parent, held := catalogue[extends[id]]
		if !held {
			return fieldErr(files[id], "extends", fmt.Sprintf("names %q, which the catalogue does not hold", extends[id]))
		}
		if parent.Form != catalogue[id].Form {
			return fieldErr(files[id], "extends", fmt.Sprintf("names %q, which is of form %q, not %q", extends[id], parent.Form, catalogue[id].Form))
		}
	}
	resolved := make(map[string]map[string]int, len(ids))
	for _, id := range ids {
		values := maps.Clone(catalogue[id].Values)
		// Keep the visited set: a cycle must end the walk (VTT-1003).
		seen := map[string]bool{id: true}
		for at, ok := extends[id]; ok; at, ok = extends[at] {
			if seen[at] {
				return cycleErr(at, extends, files)
			}
			seen[at] = true
			for key, v := range catalogue[at].Values {
				if _, set := values[key]; !set {
					values[key] = v
				}
			}
		}
		resolved[id] = values
	}
	for id, values := range resolved {
		catalogue[id].Values = values
	}
	return nil
}

// cycleErr refuses, on the file of its lowest id and naming every entry in it,
// the cycle at lies in; pass only an entry a walk revisits (VTT-1003).
func cycleErr(at string, extends, files map[string]string) error {
	cycle := []string{at}
	next := extends[at]
	// Keep the range bound: no mutant of the stop may grow cycle without end.
	for range len(extends) {
		if next == at {
			break
		}
		cycle = append(cycle, next)
		next = extends[next]
	}
	slices.Sort(cycle)
	return fieldErr(files[cycle[0]], "extends", fmt.Sprintf("is in a cycle of entries extending each other: %q", cycle))
}

// entryValues checks an entry's values, in key order, against the keys its
// form lists (VTT-999).
func entryValues(path string, raw entryJSON, listed map[string]bool) (map[string]int, error) {
	values := make(map[string]int, len(raw.Values))
	// Keep the keys sorted: every load of one entry names the same key (VTT-999).
	for _, key := range slices.Sorted(maps.Keys(raw.Values)) {
		field := "values." + key
		if !listed[key] {
			return nil, fieldErr(path, field, fmt.Sprintf("form %q does not list %q", raw.Form, key))
		}
		written := raw.Values[key]
		if string(written) == "null" {
			return nil, fieldErr(path, field, "must not be null")
		}
		var v int32
		if json.Unmarshal(written, &v) != nil {
			var shown bytes.Buffer
			_ = json.Compact(&shown, written)
			return nil, fieldErr(path, field, fmt.Sprintf("must be an integer from %d to %d, got %s", math.MinInt32, math.MaxInt32, shown.String()))
		}
		values[key] = int(v)
	}
	return values, nil
}

// checkOneNamespace refuses an id two of the entries, abilities and
// conditions declare, each set mapping an id to its file (VTT-1001).
func checkOneNamespace(sets ...map[string]string) error {
	files := map[string][]string{}
	for _, set := range sets {
		for id, path := range set {
			files[id] = append(files[id], path)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(files)) {
		if paths := files[id]; len(paths) > 1 {
			slices.Sort(paths)
			return fieldErr(paths[1], "id", fmt.Sprintf("%q is declared by %s too; an entry, an ability and a condition never share an id", id, paths[0]))
		}
	}
	return nil
}

// --- outcome/effect JSON shapes ---
//
// These three types (outcomeJSON + its two field types) are the shape an
// atom's outcome contribution's "effects" array is made of
// (decodeOutcomeContribution, below, via its own rawEffects []outcomeJSON).

type outcomeJSON struct {
	ResourceChange  *resourceChangeJSON  `json:"resource_change,omitempty"`
	ApplyCondition  *applyConditionJSON  `json:"apply_condition,omitempty"`
	RemoveCondition *removeConditionJSON `json:"remove_condition,omitempty"`
}

type resourceChangeJSON struct {
	Resource  string `json:"resource"`
	DeltaExpr string `json:"delta_expr"`
}

type applyConditionJSON struct {
	ID string `json:"id"`
}

type removeConditionJSON struct {
	ID string `json:"id"`
}

// UnmarshalJSON decodes Usage from either the bare string "at_will" or an
// object {"limited": {"resource": ..., "cost": ...}} (spec §4) — a
// heterogeneous shape encoding/json's struct tags alone can't express,
// hence the hand-rolled dispatch. Both branches strictly reject unknown
// fields/values.
func (u *Usage) UnmarshalJSON(data []byte) error {
	var asString string
	if err := json.Unmarshal(data, &asString); err == nil {
		if asString != "at_will" {
			return fmt.Errorf("invalid usage %q (want \"at_will\" or an object with \"limited\")", asString)
		}
		*u = Usage{AtWill: true}
		return nil
	}

	var obj struct {
		Limited *struct {
			Resource string `json:"resource"`
			// Cost is a *int, not int: a plain int can't distinguish
			// "author wrote 0" (a legitimate limited-use-count ability
			// that costs no resource points) from "author omitted cost
			// entirely" — and omission must not silently behave as
			// free-to-use.
			Cost *int `json:"cost"`
		} `json:"limited"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return fmt.Errorf("invalid usage object: %w", err)
	}
	if obj.Limited == nil {
		return fmt.Errorf(`usage object must set "limited"`)
	}
	if obj.Limited.Resource == "" {
		return fmt.Errorf(`usage.limited.resource must not be empty`)
	}
	if obj.Limited.Cost == nil {
		return fmt.Errorf(`usage.limited.cost must be set`)
	}
	// A negative cost would let Resolve (Task 5) GRANT the resource back
	// on every use instead of spending it — economy-breaking, and must be
	// caught at load time rather than discovered during play.
	if *obj.Limited.Cost < 0 {
		return fmt.Errorf(`usage.limited.cost must not be negative (got %d)`, *obj.Limited.Cost)
	}
	*u = Usage{Limited: &LimitedUsage{Resource: obj.Limited.Resource, Cost: *obj.Limited.Cost}}
	return nil
}

// UnmarshalJSON decodes a ShownUsage from the bare string "at_will" or an
// object {"spends": "<resource key>"}, refusing any other field (VTT-1018).
func (u *ShownUsage) UnmarshalJSON(data []byte) error {
	var asString string
	if err := json.Unmarshal(data, &asString); err == nil {
		if asString != "at_will" {
			return fmt.Errorf("invalid shown usage %q (want \"at_will\" or an object with \"spends\")", asString)
		}
		*u = ShownUsage{AtWill: true}
		return nil
	}
	var obj struct {
		Spends *string `json:"spends"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return fmt.Errorf("invalid shown usage object: %w", err)
	}
	if obj.Spends == nil {
		return fmt.Errorf(`shown usage object must name the resource it "spends"`)
	}
	*u = ShownUsage{Resource: *obj.Spends}
	return nil
}

// checkSheet checks the sheet a manifest declares against the loaded ruleset
// and returns it, or nil when none is declared (VTT-826 to VTT-828, VTT-1019,
// VTT-1060, VTT-1078, VTT-1079).
func checkSheet(path string, raw *[]sheetPageJSON, rs *Ruleset) ([]SheetPage, error) {
	if raw == nil {
		return nil, nil
	}
	if len(*raw) == 0 {
		return nil, fieldErr(path, "sheet", "must hold a page")
	}
	types := map[string]string{}
	for _, p := range rs.Properties {
		types[p.Key] = p.Type
	}
	pageNames := map[string]bool{}
	shown := &sheetShown{keys: map[string]bool{}, usages: map[ShownUsage]bool{}, places: map[string]bool{}}
	pages := make([]SheetPage, 0, len(*raw))
	for i, rp := range *raw {
		field := fmt.Sprintf("sheet[%d]", i)
		if rp.Name == "" {
			return nil, fieldErr(path, field+".name", "must not be empty")
		}
		if pageNames[rp.Name] {
			return nil, fieldErr(path, field+".name", fmt.Sprintf("must not repeat page %q", rp.Name))
		}
		pageNames[rp.Name] = true
		if len(rp.Sections) == 0 {
			return nil, fieldErr(path, field+".sections", fmt.Sprintf("page %q must hold a section", rp.Name))
		}
		page := SheetPage{Name: rp.Name, Sections: make([]SheetSection, 0, len(rp.Sections))}
		for j, rsec := range rp.Sections {
			section, err := checkSection(path, fmt.Sprintf("%s.sections[%d]", field, j), rsec, rs, types, shown)
			if err != nil {
				return nil, err
			}
			page.Sections = append(page.Sections, section)
		}
		pages = append(pages, page)
	}
	ids := make([]string, 0, len(rs.Compiled))
	for id := range rs.Compiled {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		usage := rs.Compiled[id].Usage
		usageShown := ShownUsage{AtWill: usage.AtWill}
		if usage.Limited != nil {
			usageShown = ShownUsage{Resource: usage.Limited.Resource}
		}
		if !shown.usages[usageShown] {
			return nil, fieldErr(path, "sheet", fmt.Sprintf("no section shows ability %q, whose usage is %s", id, usageWords(usageShown)))
		}
	}
	for _, p := range rs.Places {
		if !p.Abilities && !shown.places[p.Key] {
			return nil, fieldErr(path, "sheet", fmt.Sprintf("no section shows place %q", p.Key))
		}
	}
	return pages, nil
}

// sheetShown is what a sheet's sections show so far, which no later section
// may show again (VTT-827, VTT-1060).
type sheetShown struct {
	keys       map[string]bool
	usages     map[ShownUsage]bool
	places     map[string]bool
	conditions bool
}

// checkSection checks one section of a sheet against rs and against what the
// sections before it show, and returns it (VTT-826, VTT-827, VTT-1019,
// VTT-1060, VTT-1078).
func checkSection(path, field string, raw sheetSectionJSON, rs *Ruleset, types map[string]string, shown *sheetShown) (SheetSection, error) {
	if raw.Name == "" {
		return SheetSection{}, fieldErr(path, field+".name", "must not be empty")
	}
	kinds := 0
	for _, set := range []bool{raw.Values != nil, raw.Conditions != nil, raw.Abilities != nil, raw.Places != nil} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return SheetSection{}, fieldErr(path, field, fmt.Sprintf("section %q must show exactly one of values, conditions, abilities and places", raw.Name))
	}
	section := SheetSection{Name: raw.Name}
	// Keep these ifs, never a switch (tools/mutation-scope.md); exactly one holds.
	if raw.Values != nil {
		if len(*raw.Values) == 0 {
			return SheetSection{}, fieldErr(path, field+".values", "must not be empty")
		}
		for k, key := range *raw.Values {
			vfield := fmt.Sprintf("%s.values[%d]", field, k)
			if types[key] == "" {
				return SheetSection{}, fieldErr(path, vfield, fmt.Sprintf("names %q, which no property declares", key))
			}
			if shown.keys[key] {
				return SheetSection{}, fieldErr(path, vfield, fmt.Sprintf("names %q, which the sheet shows already", key))
			}
			shown.keys[key] = true
		}
		section.Values = append([]string{}, *raw.Values...)
	}
	if raw.Conditions != nil {
		if !*raw.Conditions {
			return SheetSection{}, fieldErr(path, field+".conditions", "must be true")
		}
		if shown.conditions {
			return SheetSection{}, fieldErr(path, field+".conditions", "the sheet shows the conditions already")
		}
		shown.conditions = true
		section.Conditions = true
	}
	if raw.Abilities != nil {
		if len(*raw.Abilities) == 0 {
			return SheetSection{}, fieldErr(path, field+".abilities", "must not be empty")
		}
		for k, u := range *raw.Abilities {
			afield := fmt.Sprintf("%s.abilities[%d]", field, k)
			if !u.AtWill && types[u.Resource] != PropertyResource {
				return SheetSection{}, fieldErr(path, afield, fmt.Sprintf("spends %q, which no resource property declares", u.Resource))
			}
			if shown.usages[u] {
				return SheetSection{}, fieldErr(path, afield, fmt.Sprintf("names the usage %s, which the sheet shows already", usageWords(u)))
			}
			shown.usages[u] = true
		}
		section.Abilities = append([]ShownUsage{}, *raw.Abilities...)
	}
	if raw.Places != nil {
		if len(*raw.Places) == 0 {
			return SheetSection{}, fieldErr(path, field+".places", "must not be empty")
		}
		for k, key := range *raw.Places {
			pfield := fmt.Sprintf("%s.places[%d]", field, k)
			place := rs.Place(key)
			if place == nil {
				return SheetSection{}, fieldErr(path, pfield, fmt.Sprintf("names %q, which no place declares", key))
			}
			if shown.places[key] {
				return SheetSection{}, fieldErr(path, pfield, fmt.Sprintf("names %q, which the sheet shows already", key))
			}
			if place.Abilities {
				return SheetSection{}, fieldErr(path, pfield,
					fmt.Sprintf("names %q, which holds abilities, and a sheet shows abilities by their usage", key))
			}
			shown.places[key] = true
		}
		section.Places = append([]string{}, *raw.Places...)
	}
	return section, nil
}

func usageWords(u ShownUsage) string {
	if u.AtWill {
		return `"at_will"`
	}
	return fmt.Sprintf("spends %q", u.Resource)
}

// --- cross-reference validation (spec §5) ---

// propertyTypes maps each key rs declares to its property's type.
func propertyTypes(rs *Ruleset) map[string]string {
	out := make(map[string]string, len(rs.Properties))
	for _, p := range rs.Properties {
		out[p.Key] = p.Type
	}
	return out
}

// checkPropertyRef refuses key at path/field unless a property of type want
// declares it, or a derived one where a number is wanted (VTT-613, VTT-614,
// VTT-1183). Ask for a number only where key is read: no sheet holds a
// derived value to write.
func checkPropertyRef(path, field, key, want string, types map[string]string) error {
	got, ok := types[key]
	if !ok {
		return fieldErr(path, field, fmt.Sprintf("references undeclared property %q", key))
	}
	if got == PropertyDerived && want == PropertyNumber {
		return nil
	}
	if got != want {
		return fieldErr(path, field, fmt.Sprintf("reads %s property %q as a %s", got, key, want))
	}
	return nil
}

// checkExprRefs checks every '@' ref in e against the number and the derived
// properties and every '#' and '^' ref against the resource properties.
func checkExprRefs(path, field string, e *Expr, types map[string]string) error {
	if e == nil {
		return nil
	}
	attrs, resources := e.Refs()
	for _, a := range attrs {
		if err := checkPropertyRef(path, field, a, PropertyNumber, types); err != nil {
			return err
		}
	}
	for _, r := range append(resources, e.MaxRefs()...) {
		if err := checkPropertyRef(path, field, r, PropertyResource, types); err != nil {
			return err
		}
	}
	return nil
}

// crossValidateResources checks every resource property's default_max_expr
// and threshold 'when', and every threshold's apply_condition id, against
// what rs declares. An ability's references are compile.go's.
func crossValidateResources(rs *Ruleset) error {
	types := propertyTypes(rs)
	rulesetPath := "ruleset.json"
	for i, p := range rs.Properties {
		if p.Resource == nil {
			continue
		}
		field := fmt.Sprintf("properties[%d]", i)
		if err := noDerivedRead(rulesetPath, field+".default_max_expr", p.Resource.DefaultMaxExpr, types); err != nil {
			return err
		}
		if err := checkExprRefs(rulesetPath, field+".default_max_expr", p.Resource.DefaultMaxExpr, types); err != nil {
			return err
		}
		for j, th := range p.Resource.Thresholds {
			thField := fmt.Sprintf("%s.thresholds[%d]", field, j)
			if err := checkExprRefs(rulesetPath, thField+".when", th.When, types); err != nil {
				return err
			}
			if _, ok := rs.Conditions[th.ApplyCondition]; !ok {
				return fieldErr(rulesetPath, thField+".apply_condition", fmt.Sprintf("references undeclared condition %q", th.ApplyCondition))
			}
		}
	}
	return nil
}

// noDerivedRead refuses a default maximum e that reads a derived property
// (VTT-1174).
func noDerivedRead(path, field string, e *Expr, types map[string]string) error {
	if e == nil {
		return nil
	}
	numbers, _ := e.Refs()
	for _, key := range numbers {
		if types[key] == PropertyDerived {
			return fieldErr(path, field, fmt.Sprintf("reads derived property %q, and a default maximum reads only what a sheet holds", key))
		}
	}
	return nil
}

// maxRefIn answers e's first '^' ref as written.
func maxRefIn(e *Expr) (string, bool) {
	for _, r := range e.ScopedRefs() {
		if r.Sigil != '^' {
			continue
		}
		if r.Scope == ScopeNone {
			return "^" + r.Name, true
		}
		return "^" + scopeName(r.Scope) + "." + r.Name, true
	}
	return "", false
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it] = true
	}
	return out
}

// itemRefIn answers e's first item ref as written: a single-actor position
// refuses it in its own words before a caster's or target's (VTT-630).
func itemRefIn(e *Expr) (string, bool) {
	for _, r := range e.ScopedRefs() {
		if r.Scope == ScopeItem {
			return string(r.Sigil) + "item." + r.Name, true
		}
	}
	return "", false
}

// hasScopedRef reports whether e contains any scoped ref (@caster.x /
// @target.x, either sigil), which a single-actor position refuses
// (VTT-630).
func hasScopedRef(e *Expr) bool {
	for _, s := range e.Scopes() {
		if s != ScopeNone {
			return true
		}
	}
	return false
}

// --- atoms/*.json ---

// placeholderRe matches one "{name}" template placeholder occurrence.
// IDENT charset matches expr.go's (^[A-Za-z_][A-Za-z0-9_]*$) so a
// placeholder name is always a legal param name.
var placeholderRe = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// placeholderWholeFieldRe matches a JSON string value that is EXACTLY one
// placeholder and nothing else — the shape targeting's range/max_targets
// fields require, so no arithmetic or parenthesization applies there.
var placeholderWholeFieldRe = regexp.MustCompile(`^\{[A-Za-z_][A-Za-z0-9_]*\}$`)

// scopePositionPlaceholderRe matches a "{param}" placeholder occupying a
// ref's SCOPE position — directly between a sigil ('@'/'#'/'^') and the '.'
// that introduces the ref name, e.g. "@{who}.vim". See
// checkNoScopePositionPlaceholder (finding F2).
var scopePositionPlaceholderRe = regexp.MustCompile(`[@#^]\{[A-Za-z_][A-Za-z0-9_]*\}\.`)

// reservedScopeWords are the scope words (expr.go's parseScopeName). No
// property key or condition id may be one: "@item.x" reads item as a scope,
// never as a key, and a name-kind binding could occupy a ref's scope position,
// which substTemplate relies on being impossible.
var reservedScopeWords = map[string]bool{"caster": true, "target": true, "item": true}

// reservedBranchLabels are the branch-label words a resolution may NOT use
// because Resolve stamps them as fixed reason phases (finding R3): "always"
// marks an unconditional outcome contribution's branch, "usage" is the
// usage-spend event's reason phase, and "effect" is unconditional effect-
// phase outcomes' reason phase. Each maps to the reason it would forge.
var reservedBranchLabels = map[string]string{
	"always": "it marks an unconditional outcome contribution's branch",
	"usage":  "it is the fixed reason phase for the usage-spend event",
	"effect": "it is the fixed reason phase for unconditional effect-phase outcomes",
}

// checkNoScopePositionPlaceholder rejects a contribution expression
// template in which a "{param}" placeholder occupies a ref's SCOPE position
// — directly between a sigil and the '.' introducing the ref name (e.g.
// "@{who}.vim"). Such a placeholder is NOT substituted as the ref's name:
// its bound VALUE becomes the scope word, so a binding of "caster"/"target"
// changes the parse SHAPE of the surrounding expression (a scoped ref to a
// different name) while any other binding is a parse/scope error — the
// hygiene hole finding F2 documents. Name-kind params belong in the ref's
// NAME segment ("@caster.{stat}") or a plain name field, never its scope
// position.
func checkNoScopePositionPlaceholder(path, field, raw string) error {
	if m := scopePositionPlaceholderRe.FindString(raw); m != "" {
		return fieldErr(path, field, fmt.Sprintf("placeholder in %q occupies a reference's scope position (between the sigil and '.'): a name-kind param's bound value would become the actor scope, changing the expression's parse shape — put the placeholder in the ref's NAME segment instead (e.g. \"@caster.{name}\"), never its scope position", m))
	}
	return nil
}

// validParamKinds is the closed set of param kinds; number and resource
// name a property of that type (VTT-614).
var validParamKinds = map[string]bool{
	"int": true, "expr": true,
	PropertyNumber: true, PropertyResource: true, "condition": true,
}

type atomJSON struct {
	ID          string            `json:"id"`
	Params      []paramJSON       `json:"params"`
	Provides    []string          `json:"provides"`
	Consumes    []string          `json:"consumes"`
	Contributes []json.RawMessage `json:"contributes"`
}

type paramJSON struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// loadAtoms decodes and statically validates every atoms/*.json file: its
// strict JSON shape, each param's kind against validParamKinds, and every
// "{name}" placeholder against the params the atom declares. Bindings, the
// provides/consumes graph and an atom's parsed *Expr wait for a composition's
// concrete bindings, in compile.go (compileCompositions), since one atom is
// bound differently by many abilities.
func loadAtoms(dir string) (map[string]*AtomDef, error) {
	out := map[string]*AtomDef{}
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		var raw atomJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, err
		}
		if raw.ID == "" {
			return nil, fieldErr(path, "id", "must not be empty")
		}
		if _, dup := out[raw.ID]; dup {
			return nil, fieldErr(path, "id", fmt.Sprintf("duplicate atom id %q", raw.ID))
		}
		if len(raw.Contributes) == 0 {
			return nil, fieldErr(path, "contributes", "must not be empty")
		}

		paramNames := map[string]bool{}
		paramKinds := map[string]string{}
		params := make([]ParamDef, 0, len(raw.Params))
		for i, p := range raw.Params {
			field := fmt.Sprintf("params[%d]", i)
			if p.Name == "" {
				return nil, fieldErr(path, field+".name", "must not be empty")
			}
			if !isValidIdentName(p.Name) {
				return nil, fieldErr(path, field+".name", fmt.Sprintf("param name %q must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$ (it is substituted into \"{name}\" placeholders)", p.Name))
			}
			if paramNames[p.Name] {
				return nil, fieldErr(path, field+".name", fmt.Sprintf("duplicate param name %q", p.Name))
			}
			if !validParamKinds[p.Kind] {
				return nil, fieldErr(path, field+".kind", fmt.Sprintf("unknown param kind %q (want one of: int, expr, number, resource, condition)", p.Kind))
			}
			paramNames[p.Name] = true
			paramKinds[p.Name] = p.Kind
			params = append(params, ParamDef(p))
		}

		contributes := make([]Contribution, 0, len(raw.Contributes))
		for i, c := range raw.Contributes {
			contrib, err := decodeContribution(path, i, c, paramNames)
			if err != nil {
				return nil, err
			}
			contributes = append(contributes, contrib)
		}

		// Key-validity (F1, spec §4's third composition-validity clause):
		// a resolution contribution's key must be among this atom's
		// provides; a non-"always" outcome contribution's key must be among
		// its consumes. Atom-local, so checked here per atom — see the
		// composition validity matrix in compile.go.
		if err := checkAtomContributionKeys(path, raw.Provides, raw.Consumes, contributes); err != nil {
			return nil, err
		}

		out[raw.ID] = &AtomDef{
			ID: raw.ID, Params: params, Provides: raw.Provides, Consumes: raw.Consumes,
			Contributes: contributes, sourcePath: path,
		}
	}
	return out, nil
}

// checkPlaceholders scans raw for every "{name}" occurrence and confirms
// each name is a declared param — the "unknown param placeholder"
// validation rule, applied uniformly to every template string an atom's
// contributions carry.
func checkPlaceholders(path, field, raw string, paramNames map[string]bool) error {
	for _, m := range placeholderRe.FindAllStringSubmatch(raw, -1) {
		name := m[1]
		if !paramNames[name] {
			return fieldErr(path, field, fmt.Sprintf("placeholder {%s} does not name a declared param", name))
		}
	}
	return nil
}

// checkIntOrPlaceholderField validates a targeting range/max_targets raw
// field: either a JSON integer, or a JSON string holding EXACTLY one
// "{param}" placeholder. Returns the field's normalized source text (decimal
// digits, or the bare placeholder text) for compile.go's resolveIntField to
// resolve per composition.
func checkIntOrPlaceholderField(path, field string, raw json.RawMessage, paramNames map[string]bool) (string, error) {
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return fmt.Sprintf("%d", n), nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if !placeholderWholeFieldRe.MatchString(s) {
			return "", fieldErr(path, field, fmt.Sprintf("string value %q must be exactly one \"{param}\" placeholder (targeting fields take a literal integer or a whole-field param reference, never a partial-text template)", s))
		}
		if err := checkPlaceholders(path, field, s, paramNames); err != nil {
			return "", err
		}
		return s, nil
	}
	return "", fieldErr(path, field, "must be an integer or a \"{param}\" placeholder string")
}

// contributionKeys enumerates the JSON keys decodeContribution recognizes
// for each contribution kind — used to reject a field that belongs to a
// DIFFERENT kind's shape (e.g. a "roll" key on a "targeting" contribution)
// even though the Go decode type below declares all of them (so
// DisallowUnknownFields alone can't catch a cross-kind field).
var contributionKeys = map[string]map[string]bool{
	"targeting":  {"kind": true, "range": true, "max_targets": true},
	"resolution": {"kind": true, "key": true, "roll": true, "vs": true, "branches": true},
	"outcome":    {"kind": true, "key": true, "branch": true, "effects": true},
}

func decodeContribution(path string, idx int, raw json.RawMessage, paramNames map[string]bool) (Contribution, error) {
	field := fmt.Sprintf("contributes[%d]", idx)

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Contribution{}, fieldErr(path, field, fmt.Sprintf("invalid JSON object: %v", err))
	}
	kindRaw, ok := probe["kind"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".kind", "must be set")
	}
	var kind string
	if err := json.Unmarshal(kindRaw, &kind); err != nil {
		return Contribution{}, fieldErr(path, field+".kind", "must be a string")
	}

	allowed, ok := contributionKeys[kind]
	if !ok {
		return Contribution{}, fieldErr(path, field+".kind", fmt.Sprintf("unknown contribution kind %q (want one of: targeting, resolution, outcome)", kind))
	}
	for k := range probe {
		if !allowed[k] {
			return Contribution{}, fieldErr(path, field, fmt.Sprintf("field %q is not valid on a %q contribution", k, kind))
		}
	}

	switch kind {
	case "targeting":
		return decodeTargetingContribution(path, field, probe, paramNames)
	case "resolution":
		return decodeResolutionContribution(path, field, probe, paramNames)
	default: // "outcome"
		return decodeOutcomeContribution(path, field, probe, paramNames)
	}
}

func decodeTargetingContribution(path, field string, probe map[string]json.RawMessage, paramNames map[string]bool) (Contribution, error) {
	rangeRaw, ok := probe["range"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".range", "must be set")
	}
	maxRaw, ok := probe["max_targets"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".max_targets", "must be set")
	}
	rangeSrc, err := checkIntOrPlaceholderField(path, field+".range", rangeRaw, paramNames)
	if err != nil {
		return Contribution{}, err
	}
	maxSrc, err := checkIntOrPlaceholderField(path, field+".max_targets", maxRaw, paramNames)
	if err != nil {
		return Contribution{}, err
	}
	return Contribution{Kind: "targeting", RangeSrc: rangeSrc, MaxTargetsSrc: maxSrc}, nil
}

func decodeResolutionContribution(path, field string, probe map[string]json.RawMessage, paramNames map[string]bool) (Contribution, error) {
	var key, roll, vs string
	var branches []string
	// Fixed key/roll/vs order (not a map range): when more than one of these
	// is missing/mistyped/empty, the reported field must be deterministic
	// across process runs — Go's randomized map iteration would otherwise
	// flake a CI/log-diff pinned on the error text (finding R2; matches this
	// package's determinism discipline — see compile.go's doc).
	for _, f := range []struct {
		name string
		dst  *string
	}{{"key", &key}, {"roll", &roll}, {"vs", &vs}} {
		raw, ok := probe[f.name]
		if !ok {
			return Contribution{}, fieldErr(path, field+"."+f.name, "must be set")
		}
		if err := json.Unmarshal(raw, f.dst); err != nil {
			return Contribution{}, fieldErr(path, field+"."+f.name, "must be a string")
		}
		if *f.dst == "" {
			return Contribution{}, fieldErr(path, field+"."+f.name, "must not be empty")
		}
	}
	branchesRaw, ok := probe["branches"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".branches", "must be set")
	}
	if err := json.Unmarshal(branchesRaw, &branches); err != nil {
		return Contribution{}, fieldErr(path, field+".branches", "must be an array of strings")
	}
	if len(branches) != 2 {
		return Contribution{}, fieldErr(path, field+".branches", fmt.Sprintf("must have exactly 2 entries ([ge-label, lt-label]), got %d", len(branches)))
	}
	for i, b := range branches {
		if b == "" {
			return Contribution{}, fieldErr(path, fmt.Sprintf("%s.branches[%d]", field, i), "must not be empty")
		}
		if len(b) > maxIDBytes {
			return Contribution{}, fieldErr(path, fmt.Sprintf("%s.branches[%d]", field, i), fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(b)))
		}
		// Reserve "always"/"usage"/"effect" as branch labels (finding R3):
		// Resolve stamps each outcome event's reason as
		// "ability:<id>:<phase>", where phase is the branch label for branch
		// outcomes but the FIXED words "usage" (the usage-spend event) and
		// "effect" (unconditional effect-phase outcomes). A resolution branch
		// sharing one of those words would forge that fixed reason shape,
		// making the append-only log's testimony unable to distinguish a
		// conditional branch outcome from a usage-spend or an unconditional
		// effect — so they are rejected here, like "always".
		if why, ok := reservedBranchLabels[b]; ok {
			return Contribution{}, fieldErr(path, fmt.Sprintf("%s.branches[%d]", field, i), fmt.Sprintf("%q is reserved (%s) and cannot be a resolution branch label", b, why))
		}
	}
	if branches[0] == branches[1] {
		return Contribution{}, fieldErr(path, field+".branches", fmt.Sprintf("both branch labels are %q — labels must be distinct", branches[0]))
	}

	if err := checkPlaceholders(path, field+".roll", roll, paramNames); err != nil {
		return Contribution{}, err
	}
	if err := checkPlaceholders(path, field+".vs", vs, paramNames); err != nil {
		return Contribution{}, err
	}
	if err := checkNoScopePositionPlaceholder(path, field+".roll", roll); err != nil {
		return Contribution{}, err
	}
	if err := checkNoScopePositionPlaceholder(path, field+".vs", vs); err != nil {
		return Contribution{}, err
	}

	return Contribution{
		Kind: "resolution", Key: key, RollSrc: roll, VsSrc: vs,
		Branches: [2]string{branches[0], branches[1]},
	}, nil
}

// Complexity: one decoder over a wide oneof; the branches are mutually
// exclusive shapes, not nested logic.
//
//nolint:gocyclo
func decodeOutcomeContribution(path, field string, probe map[string]json.RawMessage, paramNames map[string]bool) (Contribution, error) {
	keyRaw, ok := probe["key"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".key", `must be set (a string, or explicit null for an "always" outcome)`)
	}
	var key *string
	if string(keyRaw) != "null" {
		var k string
		if err := json.Unmarshal(keyRaw, &k); err != nil {
			return Contribution{}, fieldErr(path, field+".key", "must be a string or null")
		}
		if k == "" {
			return Contribution{}, fieldErr(path, field+".key", "must not be empty (use null for an unconditional outcome)")
		}
		key = &k
	}

	branchRaw, ok := probe["branch"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".branch", "must be set")
	}
	var branch string
	if err := json.Unmarshal(branchRaw, &branch); err != nil {
		return Contribution{}, fieldErr(path, field+".branch", "must be a string")
	}
	if branch == "" {
		return Contribution{}, fieldErr(path, field+".branch", "must not be empty")
	}

	if branch == "always" && key != nil {
		return Contribution{}, fieldErr(path, field+".key", `must be null when branch is "always" (an unconditional outcome names no resolution)`)
	}
	if branch != "always" && key == nil {
		return Contribution{}, fieldErr(path, field+".key", `must be set (non-null) when branch is not "always" — it names which resolution's branch this outcome is conditioned on`)
	}

	effectsRaw, ok := probe["effects"]
	if !ok {
		return Contribution{}, fieldErr(path, field+".effects", "must be set")
	}
	var rawEffects []outcomeJSON
	if err := json.Unmarshal(effectsRaw, &rawEffects); err != nil {
		return Contribution{}, fieldErr(path, field+".effects", fmt.Sprintf("invalid JSON: %v", err))
	}

	effects := make([]EffectTemplate, 0, len(rawEffects))
	for i, o := range rawEffects {
		itemField := fmt.Sprintf("%s.effects[%d]", field, i)
		set := 0
		if o.ResourceChange != nil {
			set++
		}
		if o.ApplyCondition != nil {
			set++
		}
		if o.RemoveCondition != nil {
			set++
		}
		if set != 1 {
			return Contribution{}, fieldErr(path, itemField, "must set exactly one of resource_change, apply_condition, or remove_condition")
		}
		switch {
		case o.ResourceChange != nil:
			if o.ResourceChange.Resource == "" {
				return Contribution{}, fieldErr(path, itemField+".resource_change.resource", "must not be empty")
			}
			if o.ResourceChange.DeltaExpr == "" {
				return Contribution{}, fieldErr(path, itemField+".resource_change.delta_expr", "must not be empty")
			}
			if err := checkPlaceholders(path, itemField+".resource_change.resource", o.ResourceChange.Resource, paramNames); err != nil {
				return Contribution{}, err
			}
			if err := checkPlaceholders(path, itemField+".resource_change.delta_expr", o.ResourceChange.DeltaExpr, paramNames); err != nil {
				return Contribution{}, err
			}
			if err := checkNoScopePositionPlaceholder(path, itemField+".resource_change.delta_expr", o.ResourceChange.DeltaExpr); err != nil {
				return Contribution{}, err
			}
			effects = append(effects, EffectTemplate{
				Kind: OutcomeResourceChange, ResourceSrc: o.ResourceChange.Resource, DeltaExprSrc: o.ResourceChange.DeltaExpr,
			})
		case o.ApplyCondition != nil:
			if o.ApplyCondition.ID == "" {
				return Contribution{}, fieldErr(path, itemField+".apply_condition.id", "must not be empty")
			}
			if err := checkPlaceholders(path, itemField+".apply_condition.id", o.ApplyCondition.ID, paramNames); err != nil {
				return Contribution{}, err
			}
			effects = append(effects, EffectTemplate{Kind: OutcomeApplyCondition, ApplyConditionSrc: o.ApplyCondition.ID})
		case o.RemoveCondition != nil:
			if o.RemoveCondition.ID == "" {
				return Contribution{}, fieldErr(path, itemField+".remove_condition.id", "must not be empty")
			}
			if err := checkPlaceholders(path, itemField+".remove_condition.id", o.RemoveCondition.ID, paramNames); err != nil {
				return Contribution{}, err
			}
			effects = append(effects, EffectTemplate{Kind: OutcomeRemoveCondition, RemoveConditionSrc: o.RemoveCondition.ID})
		}
	}

	return Contribution{Kind: "outcome", OutcomeKey: key, Branch: branch, Effects: effects}, nil
}

// --- abilities/*.json as compositions ---

// compositionAbility is an ability decoded but not yet compiled: id, name,
// description and usage are plain fields; Compose is the atom-ref+binding list
// compile.go's compileCompositions flattens into a CompiledPower.
type compositionAbility struct {
	ID          string
	Name        string
	Description string
	Usage       Usage
	Item        *AbilityItem
	AimAt       []Relation
	Compose     []composeEntry

	sourcePath string
}

// composeEntry is one "{atom, bind}" element of a composition's "compose"
// list. Bind values are kept as raw JSON (validated against the atom's
// declared param kinds in compile.go, which is the first point a
// composeEntry's atom reference has been resolved to an actual AtomDef).
type composeEntry struct {
	Atom string
	Bind map[string]json.RawMessage
}

type compositionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// A pointer, so that "" is told apart from no description (VTT-848).
	Description *string          `json:"description"`
	Usage       Usage            `json:"usage"`
	Item        *abilityItemJSON `json:"item"`
	// A pointer, so that "aim_at": [] is told apart from none (VTT-1299).
	AimAt   *[]string          `json:"aim_at"`
	Compose []composeEntryJSON `json:"compose"`
}

type abilityItemJSON struct {
	Place string `json:"place"`
	Form  string `json:"form"`
}

// composeEntryJSON's Bind is json.RawMessage, not map[string]json.RawMessage
// directly: a plain map can't distinguish "the \"bind\" key is absent" from
// "the \"bind\" key is present as {}" — both decode to a nil Go map. The
// schema requires "bind" (composeEntry.required = ["atom","bind"]), and for
// a PARAM-LESS atom omitting it entirely would otherwise go undetected (an
// atom WITH params already fails indirectly, via bindAtom's per-param
// "missing binding" check finding nothing in a nil map — but that
// consequential catch doesn't fire when there's nothing to bind).
type composeEntryJSON struct {
	Atom string          `json:"atom"`
	Bind json.RawMessage `json:"bind"`
}

func loadCompositions(dir string, aimByTeam bool) (map[string]*compositionAbility, error) {
	out := map[string]*compositionAbility{}
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		var raw compositionJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, err
		}
		if raw.ID == "" {
			return nil, fieldErr(path, "id", "must not be empty")
		}
		if len(raw.ID) > maxIDBytes {
			return nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
		}
		if raw.Name == "" {
			return nil, fieldErr(path, "name", "must not be empty")
		}
		description := ""
		if raw.Description != nil {
			if *raw.Description == "" {
				return nil, fieldErr(path, "description", "must not be empty")
			}
			description = *raw.Description
		}
		if _, dup := out[raw.ID]; dup {
			return nil, fieldErr(path, "id", fmt.Sprintf("duplicate ability id %q", raw.ID))
		}
		// A JSON document with no "usage" key at all decodes Usage to its
		// zero value without UnmarshalJSON ever running.
		if !raw.Usage.AtWill && raw.Usage.Limited == nil {
			return nil, fieldErr(path, "usage", `must be set (either "at_will" or {"limited": {...}})`)
		}
		aimAt, err := loadAimAt(path, raw.AimAt, aimByTeam)
		if err != nil {
			return nil, err
		}
		if len(raw.Compose) == 0 {
			return nil, fieldErr(path, "compose", "must not be empty")
		}
		compose := make([]composeEntry, 0, len(raw.Compose))
		for i, c := range raw.Compose {
			field := fmt.Sprintf("compose[%d]", i)
			if c.Atom == "" {
				return nil, fieldErr(path, field+".atom", "must not be empty")
			}
			if c.Bind == nil {
				return nil, fieldErr(path, field+".bind", `must be set (use {} for an atom with no params)`)
			}
			var bind map[string]json.RawMessage
			if err := json.Unmarshal(c.Bind, &bind); err != nil {
				return nil, fieldErr(path, field+".bind", fmt.Sprintf("must be an object: %v", err))
			}
			compose = append(compose, composeEntry{Atom: c.Atom, Bind: bind})
		}

		out[raw.ID] = &compositionAbility{
			ID: raw.ID, Name: raw.Name, Description: description, Usage: raw.Usage, Item: (*AbilityItem)(raw.Item),
			AimAt: aimAt, Compose: compose, sourcePath: path,
		}
	}
	return out, nil
}

// loadAimAt checks an ability's aim_at against what the manifest says of
// aim_by_team, and answers it in relationOrder (VTT-1297, VTT-1298, VTT-1299).
func loadAimAt(path string, written *[]string, aimByTeam bool) ([]Relation, error) {
	if !aimByTeam {
		if written != nil {
			return nil, fieldErr(path, "aim_at", `must not be set: the ruleset's manifest does not say "aim_by_team": true`)
		}
		return nil, nil
	}
	if written == nil || len(*written) == 0 {
		return nil, fieldErr(path, "aim_at", "must name at least one of "+relationWords+`: the ruleset's manifest says "aim_by_team": true`)
	}
	named := map[Relation]bool{}
	for _, w := range *written {
		r := Relation(w)
		if !slices.Contains(relationOrder, r) {
			return nil, fieldErr(path, "aim_at", fmt.Sprintf("unknown relation %q: must be one of %s", w, relationWords))
		}
		if named[r] {
			return nil, fieldErr(path, "aim_at", fmt.Sprintf("names %q twice", w))
		}
		named[r] = true
	}
	var out []Relation
	for _, r := range relationOrder {
		if named[r] {
			out = append(out, r)
		}
	}
	return out, nil
}

// --- shared decode/error helpers ---

// decodeStrict decodes the JSON file at path into v with unknown fields
// disallowed (recursively — encoding/json.Decoder's DisallowUnknownFields
// applies through nested struct fields too, not just the top level).
func decodeStrict(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("rules: %s: %w", path, err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("rules: %s: %w", path, err)
	}
	return nil
}

func checkManifestBounds(path string, raw *manifestJSON) error {
	if len(raw.ID) > maxIDBytes {
		return fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
	}
	if len(raw.Version) > maxIDBytes {
		return fieldErr(path, "version", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.Version)))
	}
	if len(raw.Name) > maxNameBytes {
		return fieldErr(path, "name", fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(raw.Name)))
	}
	for i, p := range raw.Properties {
		if len(p.Key) > maxIDBytes {
			return fieldErr(path, fmt.Sprintf("properties[%d].key", i), fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(p.Key)))
		}
	}
	for i, f := range raw.Forms {
		if len(f.Key) > maxIDBytes {
			return fieldErr(path, fmt.Sprintf("forms[%d].key", i), fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(f.Key)))
		}
	}
	for i, p := range raw.Places {
		if len(p.Key) > maxIDBytes {
			return fieldErr(path, fmt.Sprintf("places[%d].key", i), fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(p.Key)))
		}
		for j, state := range p.States {
			if len(state) > maxIDBytes {
				return fieldErr(path, fmt.Sprintf("places[%d].states[%d]", i, j), fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(state)))
			}
		}
	}
	return nil
}

// fieldErr builds a load error naming both the offending file and field —
// every Load error goes through this (or decodeStrict's file-only variant
// for pure JSON-shape errors, which still name the file).
func fieldErr(path, field, msg string) error {
	return fmt.Errorf("rules: %s: field %q: %s", path, field, msg)
}

// jsonFilesIn returns the sorted list of *.json paths directly inside dir
// (non-recursive; dir not existing is not an error — a ruleset with no
// conditions, for instance, is legal, so an absent conditions/ directory
// yields zero files rather than a load error).
func jsonFilesIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("rules: %s: %w", dir, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}
