package rules_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func novemberPlace() placeDoc {
	return placeDoc{"key": "november", "name": "November", "description": "An invented place holding abilities.",
		"abilities": true}
}

func novemberAsLoaded() rules.Place {
	return rules.Place{Key: "november", Name: "November", Description: "An invented place holding abilities.",
		Abilities: true}
}

// novemberSheetRuleset is placesManifest with november between mike and kilo,
// and sheet.
func novemberSheetRuleset(t *testing.T, sheet []any) string {
	t.Helper()
	return placesManifest(t, func(m map[string]any) {
		m["places"] = []any{mikePlace(), novemberPlace(), kiloPlace()}
		m["sheet"] = sheet
	})
}

// abilitiesReferenceRuleset is referenceRuleset's places and entries with
// november, as written, after them, and an ability hotel beside the fixture's.
func abilitiesReferenceRuleset(t *testing.T, november placeDoc) *rules.Ruleset {
	t.Helper()
	dir := placesManifest(t, func(m map[string]any) {
		m["places"] = append(asList(m["places"]), placeDoc{"key": "hook", "name": "Hook",
			"description": "Holds a crate once.", "forms": []any{"crate"}, "others_may_choose": false}, november)
	})
	catalogue := filepath.Join(dir, "catalogue")
	writeJSONFile(t, filepath.Join(catalogue, "echo.json"),
		entryDoc{"id": "echo", "name": "Echo", "description": "An entry of zulu.", "form": "zulu"})
	writeJSONFile(t, filepath.Join(catalogue, "delta.json"),
		entryDoc{"id": "delta", "name": "Delta", "description": "An entry of yankee.", "form": "yankee"})
	writeJSONFile(t, filepath.Join(dir, "abilities", "hotel.json"), map[string]any{
		"id": "hotel", "name": "Hotel", "usage": "at_will",
		"targeting": map[string]any{"range": 0, "max_targets": 1},
		"procedure": []any{map[string]any{"each": "target", "steps": []any{
			map[string]any{"call": "remove-guarded", "with": map[string]any{}},
		}}}})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func requiredOf(node map[string]any) []string {
	var out []string
	for _, r := range asList(node["required"]) {
		out = append(out, r.(string))
	}
	slices.Sort(out)
	return out
}

// placeArm is the arm of a place's oneOf in ruleset.schema.json whose
// abilities is the constant abilities.
func placeArm(t *testing.T, item map[string]any, abilities bool) map[string]any {
	t.Helper()
	for _, arm := range asList(item["oneOf"]) {
		if asMap(asMap(asMap(arm)["properties"])["abilities"])["const"] == abilities {
			return asMap(arm)
		}
	}
	t.Fatalf("a place's oneOf %v has no arm whose abilities is %v", item["oneOf"], abilities)
	return nil
}

// VTT-1076
func TestAPlaceHoldingAbilitiesLoadsNamingNoForm(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(p placeDoc)
		want func(p *rules.Place)
	}{
		{"forms absent", func(p placeDoc) {}, func(p *rules.Place) {}},
		{"forms null", func(p placeDoc) { p["forms"] = nil }, func(p *rules.Place) {}},
		{"forms empty", func(p placeDoc) { p["forms"] = []any{} }, func(p *rules.Place) {}},
		{"with copies and states", func(p placeDoc) { p["copies"], p["states"] = true, []any{"oscar", "lima"} },
			func(p *rules.Place) { p.Copies, p.States = true, []string{"oscar", "lima"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := novemberPlace()
			c.edit(p)
			want := novemberAsLoaded()
			c.want(&want)
			expectLoadedPlaces(t, placesRuleset(t, mikePlace(), p, kiloPlace()),
				[]rules.Place{mikeAsLoaded(), want, kiloAsLoaded()})
		})
	}
}

// VTT-1076
func TestAPlaceHoldingAbilitiesThatNamesAFormIsRefused(t *testing.T) {
	const holds = `place "november": holds abilities and must name no form`
	for _, c := range []struct {
		name, field, msg string
		edit             func(p placeDoc)
	}{
		{"a form it could hold", "places[1].forms", holds, func(p placeDoc) { p["forms"] = []any{"zulu"} }},
		{"every form", "places[1].forms", holds, func(p placeDoc) { p["forms"] = []any{"zulu", "yankee"} }},
		{"a form none declares", "places[1].forms", holds, func(p placeDoc) { p["forms"] = []any{"nowhere"} }},
		{"one form twice", "places[1].forms", holds, func(p placeDoc) { p["forms"] = []any{"zulu", "zulu"} }},
		{"before its states", "places[1].forms", holds, func(p placeDoc) {
			p["forms"], p["states"] = []any{"zulu"}, []any{""}
		}},
		{"after its description", "places[1].description", `place "november": must not be empty`, func(p placeDoc) {
			p["forms"], p["description"] = []any{"zulu"}, ""
		}},
		{"after its key twice", "places[1].key", `duplicate place key "mike"`, func(p placeDoc) {
			p["forms"], p["key"] = []any{"zulu"}, "mike"
		}},
		{"after the bound on its states", "places[1].states[0]", "must be at most 128 bytes, got 129", func(p placeDoc) {
			p["forms"], p["states"] = []any{"zulu"}, []any{strings.Repeat("s", 129)}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := novemberPlace()
			c.edit(p)
			expectFormRefusal(t, placesRuleset(t, mikePlace(), p, kiloPlace()), c.field, c.msg)
		})
	}
}

// VTT-1077
func TestAPlaceDeclaringNoAbilitiesHoldsEntriesAndMustNameAForm(t *testing.T) {
	for _, c := range []struct {
		name  string
		value any
	}{
		{"abilities false", false},
		{"abilities null", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := kiloPlace()
			p["abilities"] = c.value
			expectLoadedPlaces(t, placesRuleset(t, mikePlace(), p), []rules.Place{mikeAsLoaded(), kiloAsLoaded()})
			p["forms"] = []any{}
			expectFormRefusal(t, placesRuleset(t, mikePlace(), p), "places[1].forms", `place "kilo": must name a form`)
			delete(p, "forms")
			expectFormRefusal(t, placesRuleset(t, mikePlace(), p), "places[1].forms", `place "kilo": must name a form`)
		})
	}
}

// VTT-1077
func TestAPlaceHoldingAbilitiesIsHeldToTheRulesOnStates(t *testing.T) {
	for _, c := range []struct {
		name, field, msg string
		states           []any
	}{
		{"empty", "places[1].states[1]", "must not be empty", []any{"lima", ""}},
		{"listed twice", "places[1].states[2]", `names "lima", which the place lists already`, []any{"lima", "oscar", "lima"}},
		{"past the bound", "places[1].states[1]", "must be at most 128 bytes, got 129",
			[]any{"lima", strings.Repeat("s", 129)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := novemberPlace()
			p["states"] = c.states
			expectFormRefusal(t, placesRuleset(t, mikePlace(), p), c.field, c.msg)
		})
	}
	t.Run("at the bound", func(t *testing.T) {
		state := strings.Repeat("s", 128)
		p := novemberPlace()
		p["states"] = []any{"lima", state}
		want := novemberAsLoaded()
		want.States = []string{"lima", state}
		expectLoadedPlaces(t, placesRuleset(t, mikePlace(), p), []rules.Place{mikeAsLoaded(), want})
	})
}

// VTT-1078
func TestASectionShowingAPlaceThatHoldsAbilitiesIsRefused(t *testing.T) {
	const why = `names "november", which holds abilities, and a sheet shows abilities by their usage`
	t.Run("among places of entries", func(t *testing.T) {
		expectFormRefusal(t, novemberSheetRuleset(t, placesSheet(carried("mike", "november", "kilo"))),
			"sheet[1].sections[1].places[1]", why)
	})
	t.Run("in a section of its own", func(t *testing.T) {
		s := placesSheet(carried("mike", "kilo"))
		addSheetSection(s, 1, sheetDoc{"name": "Held", "places": []any{"november"}})
		expectFormRefusal(t, novemberSheetRuleset(t, s), "sheet[1].sections[2].places[0]", why)
	})
	t.Run("before a place no section shows", func(t *testing.T) {
		expectFormRefusal(t, novemberSheetRuleset(t, placesSheet(carried("november"))),
			"sheet[1].sections[1].places[0]", why)
	})
	t.Run("after a place none declares", func(t *testing.T) {
		expectFormRefusal(t, novemberSheetRuleset(t, placesSheet(carried("mike", "nowhere", "november"))),
			"sheet[1].sections[1].places[1]", `names "nowhere", which no place declares`)
	})
	t.Run("after a place the sheet shows already", func(t *testing.T) {
		expectFormRefusal(t, novemberSheetRuleset(t, placesSheet(carried("mike", "kilo", "mike", "november"))),
			"sheet[1].sections[1].places[2]", `names "mike", which the sheet shows already`)
	})
}

// VTT-1079
func TestASheetNeedNotShowAPlaceThatHoldsAbilities(t *testing.T) {
	for _, c := range []struct {
		name   string
		places []any
	}{
		{"declared first", []any{novemberPlace(), mikePlace(), kiloPlace()}},
		{"declared between", []any{mikePlace(), novemberPlace(), kiloPlace()}},
		{"declared last", []any{mikePlace(), kiloPlace(), novemberPlace()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := placesManifest(t, func(m map[string]any) {
				m["places"] = c.places
				m["sheet"] = placesSheet(carried("kilo", "mike"))
			})
			rs, err := rules.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if p := rs.Place("november"); p == nil || !p.Abilities {
				t.Errorf("Place(november) = %+v, want the place holding abilities", p)
			}
		})
	}
}

// VTT-1079
func TestAPlaceOfEntriesNoSectionShowsIsRefusedBesideOneHoldingAbilities(t *testing.T) {
	for _, c := range []struct {
		name   string
		places []any
	}{
		{"declared after it", []any{novemberPlace(), mikePlace(), kiloPlace()}},
		{"declared before it", []any{mikePlace(), kiloPlace(), novemberPlace()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := placesManifest(t, func(m map[string]any) {
				m["places"] = c.places
				m["sheet"] = placesSheet(carried("mike"))
			})
			expectFormRefusal(t, dir, "sheet", `no section shows place "kilo"`)
		})
	}
}

// VTT-1496
func TestReferenceFaultReadsAReferenceInAPlaceHoldingAbilitiesAsNamingAnAbility(t *testing.T) {
	stated := novemberPlace()
	stated["states"] = []any{"lima", "oscar"}
	plain, withStates := abilitiesReferenceRuleset(t, novemberPlace()), abilitiesReferenceRuleset(t, stated)
	for _, c := range []struct {
		name string
		rs   *rules.Ruleset
		r    *vttv1.Reference
		want *rules.SheetFault
	}{
		{"an ability the ruleset holds", plain, ref("hotel", "november", ""), nil},
		{"another ability it holds", plain, ref("strike", "november", ""), nil},
		{"an entry the catalogue holds", plain, ref("echo", "november", ""),
			referenceFault("r", `names ability "echo", which the ruleset does not hold`)},
		{"an id under which the ruleset holds nothing", plain, ref("victor", "november", ""),
			referenceFault("r", `names ability "victor", which the ruleset does not hold`)},
		{"a condition", plain, ref("guarded", "november", ""),
			referenceFault("r", `names ability "guarded", which the ruleset does not hold`)},
		{"a state, in a place naming none", plain, ref("hotel", "november", "lima"),
			referenceFault("r", `is in state "lima", and place "november" names none`)},
		{"the ability is read before the state", plain, ref("victor", "november", "lima"),
			referenceFault("r", `names ability "victor", which the ruleset does not hold`)},
		{"a state the place names", withStates, ref("hotel", "november", "oscar"), nil},
		{"no state, in a place naming its states", withStates, ref("hotel", "november", ""),
			referenceFault("r", `names no state, and place "november" names its states`)},
		{"a state the place does not name", withStates, ref("hotel", "november", "papa"),
			referenceFault("r", `is in state "papa", which place "november" does not name`)},
		{"an ability in a place of entries", plain, ref("hotel", "mike", "lima"),
			referenceFault("r", `names entry "hotel", which the catalogue does not hold`)},
		{"an ability in a place the ruleset does not declare", plain, ref("hotel", "whiskey", ""),
			referenceFault("r", `names entry "hotel", which the catalogue does not hold`)},
		{"an entry in a place of entries", plain, ref("echo", "mike", "lima"), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectReferenceFault(t, c.rs.ReferenceFault("r", c.r), c.want)
		})
	}
}

// VTT-1496
func TestSheetReferenceFaultReadsEachReferenceByWhatItsPlaceHolds(t *testing.T) {
	rs := abilitiesReferenceRuleset(t, novemberPlace())
	for _, c := range []sheetReferenceCase{
		{name: "abilities and entries that fit", refs: map[string]*vttv1.Reference{
			"a": ref("hotel", "november", ""), "b": ref("echo", "mike", "lima"), "c": ref("strike", "november", ""),
			"d": ref("delta", "kilo", "")}},
		{name: "an entry among abilities", refs: map[string]*vttv1.Reference{
			"a": ref("hotel", "november", ""), "b": ref("echo", "mike", "lima"), "c": ref("delta", "november", "")},
			want: referenceFault("c", `names ability "delta", which the ruleset does not hold`)},
		{name: "the first in byte order, upper case before lower", refs: map[string]*vttv1.Reference{
			"b": ref("victor", "november", ""), "B": ref("hotel", "kilo", ""), "a": ref("echo", "november", "lima")},
			want: referenceFault("B", `names entry "hotel", which the catalogue does not hold`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectReferenceFault(t, rs.SheetReferenceFault(c.refs), c.want)
		})
	}
}

// VTT-1155
func TestTheCopiesRuleHoldsInAPlaceThatHoldsAbilities(t *testing.T) {
	twice := map[string]*vttv1.Reference{"b": ref("hotel", "november", ""), "a": ref("hotel", "november", "")}
	held := map[string]*vttv1.Reference{"a": ref("hotel", "november", "")}
	again := referenceFault("b", `names ability "hotel", which reference "a" holds in place "november" already, `+
		`and that place holds an ability once`)
	once := abilitiesReferenceRuleset(t, novemberPlace())
	expectReferenceFault(t, once.SheetReferenceFault(twice), again)
	expectReferenceFault(t, once.CopyFault(held, "b", ref("hotel", "november", "")), again)
	expectReferenceFault(t, once.SheetReferenceFault(map[string]*vttv1.Reference{
		"a": ref("hotel", "november", ""), "b": ref("strike", "november", "")}), nil)

	copies := novemberPlace()
	copies["copies"] = true
	many := abilitiesReferenceRuleset(t, copies)
	expectReferenceFault(t, many.SheetReferenceFault(twice), nil)
	expectReferenceFault(t, many.CopyFault(held, "b", ref("hotel", "november", "")), nil)
}

func TestAbilitiesOfAnswersTheAbilitiesReferencesInPlacesHoldingThemNameInByteOrder(t *testing.T) {
	rs := abilitiesReferenceRuleset(t, novemberPlace())
	got := rs.AbilitiesOf(map[string]*vttv1.Reference{
		"a": ref("strike", "november", ""), "b": ref("hotel", "november", ""), "c": ref("stand-down", "november", ""),
		"d": ref("guard-stance", "november", ""), "e": ref("echo", "mike", "lima"), "f": ref("delta", "kilo", ""),
		"g": ref("plain-crate", "hook", "")})
	if want := []string{"guard-stance", "hotel", "stand-down", "strike"}; !slices.Equal(got, want) {
		t.Errorf("AbilitiesOf = %q, want %q", got, want)
	}
}

func TestAbilitiesOfAnswersEachAbilityOnce(t *testing.T) {
	copies := novemberPlace()
	copies["copies"] = true
	rs := abilitiesReferenceRuleset(t, copies)
	got := rs.AbilitiesOf(map[string]*vttv1.Reference{
		"a": ref("hotel", "november", ""), "b": ref("strike", "november", ""), "c": ref("hotel", "november", ""),
		"d": ref("strike", "november", ""), "e": ref("hotel", "november", "")})
	if want := []string{"hotel", "strike"}; !slices.Equal(got, want) {
		t.Errorf("AbilitiesOf = %q, want %q", got, want)
	}
}

func TestAbilitiesOfAnswersNilForReferencesNamingNoAbility(t *testing.T) {
	rs := abilitiesReferenceRuleset(t, novemberPlace())
	for _, c := range []struct {
		name string
		refs map[string]*vttv1.Reference
	}{
		{"no references", nil},
		{"an empty map", map[string]*vttv1.Reference{}},
		{"entries alone", map[string]*vttv1.Reference{"a": ref("echo", "mike", "lima"), "b": ref("delta", "kilo", "")}},
		{"an ability's id in a place the ruleset does not declare", map[string]*vttv1.Reference{
			"a": ref("hotel", "whiskey", "")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rs.AbilitiesOf(c.refs); got != nil {
				t.Errorf("AbilitiesOf = %q, want nil", got)
			}
		})
	}
}

// VTT-1081
func TestTheSchemaDescribesAPlaceThatHoldsAbilities(t *testing.T) {
	places, _ := schemaField(t, "ruleset.schema.json", "places")
	item := asMap(places["items"])
	abilities := asMap(asMap(item["properties"])["abilities"])
	if abilities["type"] != "boolean" {
		t.Errorf("place abilities = %v, want a boolean", abilities)
	}
	if desc, _ := abilities["description"].(string); !strings.Contains(desc, "names no form") {
		t.Errorf("place abilities' description %q does not say that a place declaring it names no form", desc)
	}
	if got := requiredOf(item); !slices.Equal(got, []string{"description", "key", "name"}) {
		t.Errorf("every place requires %v, want key, name and description", got)
	}
	if n := len(asList(item["oneOf"])); n != 2 {
		t.Errorf("a place's oneOf holds %d arms, want one for each kind of place", n)
	}
	entries := placeArm(t, item, false)
	if got := requiredOf(entries); !slices.Equal(got, []string{"forms", "others_may_choose"}) ||
		asMap(asMap(entries["properties"])["forms"])["minItems"] != float64(1) {
		t.Errorf("a place of entries' arm = %v, want it to require at least one form and others_may_choose", entries)
	}
	held := placeArm(t, item, true)
	if got := requiredOf(held); !slices.Equal(got, []string{"abilities"}) ||
		asMap(asMap(held["properties"])["forms"])["maxItems"] != float64(0) {
		t.Errorf("a place holding abilities' arm = %v, want it to require abilities and admit no form", held)
	}

	without := novemberPlace()
	delete(without, "abilities")
	expectFormRefusal(t, placesRuleset(t, mikePlace(), without), "places[1].forms", `place "november": must name a form`)
}
