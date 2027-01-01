package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func qaapCopyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func qaapPlace(key string, extra map[string]any) map[string]any {
	p := map[string]any{"key": key, "name": "The " + key, "description": "Where " + key + " things sit."}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

func qaapSheet(gear ...any) []any {
	return []any{
		map[string]any{"name": "Front", "sections": []any{
			map[string]any{"name": "Moves", "abilities": []any{"at_will", map[string]any{"spends": "stamina"}}},
		}},
		map[string]any{"name": "Back", "sections": []any{
			map[string]any{"name": "Stats", "values": []any{"brawn"}},
			map[string]any{"name": "Gear", "places": gear},
		}},
	}
}

func qaapRuleset(t *testing.T, edit func(m map[string]any)) string {
	t.Helper()
	dir := t.TempDir()
	qaapCopyDir(t, filepath.Join("..", "..", "rulesets", "tavern-brawl"), dir)
	raw, err := os.ReadFile(filepath.Join(dir, "ruleset.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["forms"] = []any{
		map[string]any{"key": "zulu", "name": "Zulu", "description": "An invented form."},
		map[string]any{"key": "yankee", "name": "Yankee", "description": "Another invented form."},
	}
	m["places"] = []any{
		qaapPlace("mike", map[string]any{"abilities": true}),
		qaapPlace("kilo", map[string]any{"forms": []any{"zulu", "yankee"}, "others_may_choose": false, "states": []any{"lima", "quebec"}}),
		qaapPlace("november", map[string]any{"abilities": true, "copies": true, "states": []any{"lima", "romeo"}}),
		qaapPlace("hotel", map[string]any{"forms": []any{"yankee"}, "others_may_choose": false}),
		qaapPlace("juliet", map[string]any{"abilities": true}),
	}
	if edit != nil {
		edit(m)
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ruleset.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
	cat := filepath.Join(dir, "catalogue")
	if err := os.MkdirAll(cat, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, form := range map[string]string{"echo": "zulu", "golf": "yankee"} {
		e := map[string]any{"id": id, "name": "The " + id, "description": "An invented entry.", "form": form}
		b, _ := json.Marshal(e)
		if err := os.WriteFile(filepath.Join(cat, id+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qaapPlaceAt(m map[string]any, i int) map[string]any {
	return m["places"].([]any)[i].(map[string]any)
}

func qaapLoad(t *testing.T, dir string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load refused: %v", err)
	}
	return rs
}

func qaapRefused(t *testing.T, dir string, wants ...string) string {
	t.Helper()
	rs, err := rules.Load(dir)
	if err == nil {
		t.Fatalf("Load accepted, want a refusal holding %q; places %+v", wants, rs.Places)
	}
	msg := strings.ReplaceAll(err.Error(), dir, "<dir>")
	for _, w := range wants {
		if !strings.Contains(msg, w) {
			t.Errorf("refusal %q does not hold %q", msg, w)
		}
	}
	return msg
}

func qaapRef(entry, place, state string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state}
}

// VTT-1076
func TestQAAPAPlaceHoldingAbilitiesAndNamingNoFormLoads(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	var keys []string
	for _, p := range rs.Places {
		keys = append(keys, p.Key)
	}
	if want := []string{"mike", "kilo", "november", "hotel", "juliet"}; !slices.Equal(keys, want) {
		t.Fatalf("places %v, want %v", keys, want)
	}
	for _, k := range []string{"mike", "november", "juliet"} {
		p := rs.Place(k)
		if p == nil || !p.Abilities || len(p.Forms) != 0 {
			t.Errorf("place %q = %+v, want one holding abilities and naming no form", k, p)
		}
	}
	for _, k := range []string{"kilo", "hotel"} {
		if p := rs.Place(k); p == nil || p.Abilities {
			t.Errorf("place %q = %+v, want one holding no abilities", k, p)
		}
	}
	nov := rs.Place("november")
	if !nov.Copies || !slices.Equal(nov.States, []string{"lima", "romeo"}) {
		t.Errorf("november = %+v, want copies and states [lima romeo]", nov)
	}
	if !slices.Equal(rs.Place("kilo").Forms, []string{"zulu", "yankee"}) {
		t.Errorf("kilo's forms %v, want [zulu yankee]", rs.Place("kilo").Forms)
	}
}

// VTT-1076
func TestQAAPAPlaceHoldingAbilitiesWithAnEmptyOrNullFormsLoads(t *testing.T) {
	for name, forms := range map[string]any{"empty": []any{}, "null": nil} {
		t.Run(name, func(t *testing.T) {
			rs := qaapLoad(t, qaapRuleset(t, func(m map[string]any) {
				qaapPlaceAt(m, 2)["forms"] = forms
			}))
			if p := rs.Place("november"); !p.Abilities || len(p.Forms) != 0 {
				t.Errorf("november = %+v", p)
			}
		})
	}
}

// VTT-1076
func TestQAAPAPlaceHoldingAbilitiesThatNamesAFormIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		at    int
		forms []any
		want  string
	}{
		{"declared form, later place", 2, []any{"zulu"}, `field "places[2].forms":`},
		{"declared form, first place", 0, []any{"yankee"}, `field "places[0].forms":`},
		{"two declared forms", 4, []any{"zulu", "yankee"}, `field "places[4].forms":`},
		{"undeclared form", 2, []any{"xray"}, `field "places[2].forms`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := qaapRuleset(t, func(m map[string]any) { qaapPlaceAt(m, c.at)["forms"] = c.forms })
			qaapRefused(t, dir, "<dir>/ruleset.json", c.want)
		})
	}
}

// VTT-1077
func TestQAAPAPlaceHoldingNoAbilitiesMustNameAForm(t *testing.T) {
	cases := map[string]func(p map[string]any){
		"absent":          func(p map[string]any) { delete(p, "forms") },
		"empty":           func(p map[string]any) { p["forms"] = []any{} },
		"null":            func(p map[string]any) { p["forms"] = nil },
		"abilities false": func(p map[string]any) { delete(p, "forms"); p["abilities"] = false },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			dir := qaapRuleset(t, func(m map[string]any) { edit(qaapPlaceAt(m, 3)) })
			qaapRefused(t, dir, `<dir>/ruleset.json: field "places[3].forms": place "hotel": must name a form`)
		})
	}
}

// VTT-1077
func TestQAAPAPlaceHoldingNoAbilitiesWithAbilitiesFalseAndAFormLoads(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, func(m map[string]any) { qaapPlaceAt(m, 3)["abilities"] = false }))
	if p := rs.Place("hotel"); p.Abilities || !slices.Equal(p.Forms, []string{"yankee"}) {
		t.Errorf("hotel = %+v", p)
	}
}

// VTT-1077
func TestQAAPAPlaceHoldingNoAbilitiesRefusesAnUndeclaredOrRepeatedForm(t *testing.T) {
	dir := qaapRuleset(t, func(m map[string]any) { qaapPlaceAt(m, 3)["forms"] = []any{"yankee", "xray"} })
	qaapRefused(t, dir, `<dir>/ruleset.json: field "places[3].forms[1]": names "xray", which no form declares`)
	dir = qaapRuleset(t, func(m map[string]any) {
		qaapPlaceAt(m, 1)["forms"] = []any{"yankee", "zulu", "yankee"}
	})
	qaapRefused(t, dir, `<dir>/ruleset.json: field "places[1].forms[2]"`)
}

func qaapOverBound() string { return strings.Repeat("é", 64) + "a" }

func qaapAtBound() string { return strings.Repeat("é", 64) }

// VTT-1077
func TestQAAPAStateOfAPlaceHoldingAbilitiesIsReadAsAnyPlaces(t *testing.T) {
	cases := map[string]struct {
		states []any
		field  string
	}{
		"empty":       {[]any{"lima", ""}, `field "places[2].states[1]"`},
		"named twice": {[]any{"lima", "romeo", "lima"}, `field "places[2].states[2]"`},
		"over bound":  {[]any{"lima", qaapOverBound()}, `field "places[2].states[1]"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ab := qaapRuleset(t, func(m map[string]any) { qaapPlaceAt(m, 2)["states"] = c.states })
			got := qaapRefused(t, ab, "<dir>/ruleset.json", c.field)
			en := qaapRuleset(t, func(m map[string]any) {
				p := qaapPlaceAt(m, 2)
				delete(p, "abilities")
				p["forms"] = []any{"zulu"}
				p["others_may_choose"] = false
				p["states"] = c.states
			})
			if want := qaapRefused(t, en, "<dir>/ruleset.json"); got != want {
				t.Errorf("a place holding abilities is refused %q, a place of entries %q", got, want)
			}
		})
	}
}

// VTT-1077
func TestQAAPAStateOverTheBoundIsRefusedInBytesNotRunes(t *testing.T) {
	if n := len(qaapOverBound()); n != 129 || len([]rune(qaapOverBound())) != 65 {
		t.Fatalf("fixture is %d bytes", n)
	}
	dir := qaapRuleset(t, func(m map[string]any) { qaapPlaceAt(m, 4)["states"] = []any{qaapOverBound()} })
	qaapRefused(t, dir, "<dir>/ruleset.json", `"places[4].states[0]"`, "128")
}

// VTT-1077
func TestQAAPAStateAtTheBoundLoadsInAPlaceHoldingAbilities(t *testing.T) {
	if len(qaapAtBound()) != 128 {
		t.Fatal("fixture is not at the bound")
	}
	rs := qaapLoad(t, qaapRuleset(t, func(m map[string]any) {
		qaapPlaceAt(m, 2)["states"] = []any{"lima", qaapAtBound()}
	}))
	if got := rs.Place("november").States; !slices.Equal(got, []string{"lima", qaapAtBound()}) {
		t.Errorf("november's states %q", got)
	}
	r := qaapRef("fists", "november", qaapAtBound())
	if f := rs.SheetReferenceFault(map[string]*vttv1.Reference{"r": r}); f != nil {
		t.Errorf("a reference in the state at the bound is refused: %+v", f)
	}
}

// VTT-1078
func TestQAAPASectionNamingAPlaceHoldingAbilitiesIsRefused(t *testing.T) {
	dir := qaapRuleset(t, func(m map[string]any) { m["sheet"] = qaapSheet("kilo", "november", "hotel") })
	qaapRefused(t, dir, `<dir>/ruleset.json: field "sheet[1].sections[1].places[1]"`)
	dir = qaapRuleset(t, func(m map[string]any) {
		s := qaapSheet("kilo", "hotel")
		front := s[0].(map[string]any)
		front["sections"] = append(front["sections"].([]any), map[string]any{"name": "Knacks", "places": []any{"mike"}})
		m["sheet"] = s
	})
	qaapRefused(t, dir, `<dir>/ruleset.json: field "sheet[0].sections[1].places[0]"`)
}

// VTT-1079
func TestQAAPASheetShowingNoPlaceHoldingAbilitiesLoads(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, func(m map[string]any) { m["sheet"] = qaapSheet("hotel", "kilo") }))
	if got := rs.Sheet[1].Sections[1].Places; !slices.Equal(got, []string{"hotel", "kilo"}) {
		t.Errorf("Gear shows %v", got)
	}
}

// VTT-1079
func TestQAAPASheetMustShowEveryPlaceHoldingNoAbilities(t *testing.T) {
	cases := map[string]struct {
		edit func(m map[string]any)
		want string
	}{
		"hotel unshown": {func(m map[string]any) { m["sheet"] = qaapSheet("kilo") }, `"hotel"`},
		"no places section": {func(m map[string]any) {
			s := qaapSheet()
			back := s[1].(map[string]any)
			back["sections"] = back["sections"].([]any)[:1]
			m["sheet"] = s
		}, `"kilo"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			msg := qaapRefused(t, qaapRuleset(t, c.edit), `<dir>/ruleset.json: field "sheet"`, c.want)
			for _, k := range []string{`"mike"`, `"november"`, `"juliet"`} {
				if strings.Contains(msg, k) {
					t.Errorf("refusal %q names %s, a place holding abilities", msg, k)
				}
			}
		})
	}
}

// VTT-1079
func TestQAAPASheetLoadsWhenItsOnlyPlaceHoldsAbilities(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, func(m map[string]any) {
		m["places"] = []any{qaapPlace("mike", map[string]any{"abilities": true})}
		s := qaapSheet()
		back := s[1].(map[string]any)
		back["sections"] = back["sections"].([]any)[:1]
		m["sheet"] = s
	}))
	if len(rs.Places) != 1 || !rs.Places[0].Abilities {
		t.Fatalf("places %+v", rs.Places)
	}
	refs := map[string]*vttv1.Reference{"b": qaapRef("fists", "mike", ""), "a": qaapRef("xray", "mike", "")}
	if f := rs.SheetReferenceFault(refs); f == nil || f.Key != "a" {
		t.Errorf("fault %+v, want reference a", f)
	}
}

func qaapRefFault(t *testing.T, rs *rules.Ruleset, id string, r *vttv1.Reference) *rules.SheetFault {
	t.Helper()
	f := rs.ReferenceFault(id, r)
	s := rs.SheetReferenceFault(map[string]*vttv1.Reference{id: r})
	if !reflect.DeepEqual(f, s) {
		t.Errorf("ReferenceFault %+v, SheetReferenceFault of the one reference %+v", f, s)
	}
	return f
}

// VTT-1496
func TestQAAPAReferenceInAPlaceHoldingAbilitiesNamesAnAbility(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	for _, r := range []*vttv1.Reference{
		qaapRef("fists", "mike", ""), qaapRef("chair-swing", "juliet", ""),
		qaapRef("sober-up", "november", "lima"), qaapRef("splash-of-water", "november", "romeo"),
	} {
		if f := qaapRefFault(t, rs, "r", r); f != nil {
			t.Errorf("%v refused: %+v", r, f)
		}
	}
	for _, entry := range []string{"xray", "echo", "dazed-by-ale", ""} {
		f := qaapRefFault(t, rs, "Rq", qaapRef(entry, "mike", ""))
		if f == nil {
			t.Errorf("an ability %q the ruleset does not hold is accepted in mike", entry)
			continue
		}
		t.Logf("words for %q: %s", entry, f.Reason)
		if f.Field != "references" || f.Key != "Rq" || !strings.HasPrefix(f.Reason, `reference "Rq" `) {
			t.Errorf("fault %+v", f)
		}
		if !strings.Contains(f.Reason, `"`+entry+`"`) {
			t.Errorf("reason %q does not name %q", f.Reason, entry)
		}
	}
	held := qaapRefFault(t, rs, "Rq", qaapRef("echo", "mike", ""))
	if held != nil && held.Reason == `reference "Rq" names entry "echo", which the catalogue does not hold` {
		t.Errorf("an entry the catalogue holds is refused as one it does not: %q", held.Reason)
	}
}

// VTT-1496
func TestQAAPAnAbilityIsReadBeforeTheStateInAPlaceHoldingAbilities(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	plain := qaapRefFault(t, rs, "q", qaapRef("xray", "november", "lima"))
	if plain == nil {
		t.Fatal("xray accepted in november")
	}
	for _, state := range []string{"", "quebec"} {
		if f := qaapRefFault(t, rs, "q", qaapRef("xray", "november", state)); !reflect.DeepEqual(f, plain) {
			t.Errorf("state %q: fault %+v, want the ability's %+v", state, f, plain)
		}
	}
	if f := qaapRefFault(t, rs, "q", qaapRef("xray", "mike", "lima")); f == nil || f.Reason == `reference "q" is in state "lima", and place "mike" names none` {
		t.Errorf("fault %+v, want the ability's", f)
	}
}

// VTT-1496
func TestQAAPTheStateOfAReferenceToAnAbility(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	cases := []struct {
		r    *vttv1.Reference
		want string
	}{
		{qaapRef("fists", "november", ""), `reference "s" names no state, and place "november" names its states`},
		{qaapRef("fists", "november", "quebec"), `reference "s" is in state "quebec", which place "november" does not name`},
		{qaapRef("fists", "juliet", "lima"), `reference "s" is in state "lima", and place "juliet" names none`},
	}
	for _, c := range cases {
		f := qaapRefFault(t, rs, "s", c.r)
		if f == nil || f.Field != "references" || f.Key != "s" || f.Reason != c.want {
			t.Errorf("%v: fault %+v, want %q", c.r, f, c.want)
		}
	}
}

// VTT-1496
func TestQAAPAnotherPlaceReadsAReferenceAsToday(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	cases := []struct {
		r    *vttv1.Reference
		want string
	}{
		{qaapRef("fists", "kilo", "lima"), `reference "e" names entry "fists", which the catalogue does not hold`},
		{qaapRef("fists", "hotel", ""), `reference "e" names entry "fists", which the catalogue does not hold`},
		{qaapRef("fists", "uniform", ""), `reference "e" names entry "fists", which the catalogue does not hold`},
		{qaapRef("echo", "uniform", ""), `reference "e" is in place "uniform", which the ruleset does not declare`},
		{qaapRef("echo", "hotel", ""), `reference "e" names entry "echo" of form "zulu", which place "hotel" does not hold`},
		{qaapRef("xray", "kilo", "sierra"), `reference "e" names entry "xray", which the catalogue does not hold`},
		{qaapRef("echo", "kilo", ""), `reference "e" names no state, and place "kilo" names its states`},
		{qaapRef("golf", "kilo", "romeo"), `reference "e" is in state "romeo", which place "kilo" does not name`},
		{qaapRef("golf", "hotel", "lima"), `reference "e" is in state "lima", and place "hotel" names none`},
	}
	for _, c := range cases {
		f := qaapRefFault(t, rs, "e", c.r)
		if f == nil || f.Field != "references" || f.Key != "e" || f.Reason != c.want {
			t.Errorf("%v: fault %+v, want %q", c.r, f, c.want)
		}
	}
	for _, r := range []*vttv1.Reference{qaapRef("echo", "kilo", "quebec"), qaapRef("golf", "hotel", "")} {
		if f := qaapRefFault(t, rs, "e", r); f != nil {
			t.Errorf("%v refused: %+v", r, f)
		}
	}
}

// VTT-1496
func TestQAAPTheFirstFaultInByteOrderOfIdsWhateverItsPlace(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	cases := []struct {
		refs map[string]*vttv1.Reference
		want string
	}{
		{map[string]*vttv1.Reference{
			"a": qaapRef("fists", "mike", ""), "B": qaapRef("fists", "november", ""),
			"b": qaapRef("xray", "mike", ""), "A": qaapRef("golf", "hotel", ""),
		}, "B"},
		{map[string]*vttv1.Reference{
			"C": qaapRef("xray", "juliet", ""), "c": qaapRef("fists", "kilo", "lima"),
			"0": qaapRef("echo", "kilo", "lima"),
		}, "C"},
		{map[string]*vttv1.Reference{
			"C": qaapRef("fists", "kilo", "lima"), "c": qaapRef("xray", "juliet", ""),
		}, "C"},
		{map[string]*vttv1.Reference{
			"abe": qaapRef("xray", "mike", ""), "Zed": qaapRef("golf", "hotel", "lima"),
		}, "Zed"},
		{map[string]*vttv1.Reference{
			"aa": qaapRef("echo", "mike", ""), "b": qaapRef("xray", "mike", ""),
		}, "aa"},
	}
	for i, c := range cases {
		f := rs.SheetReferenceFault(c.refs)
		if f == nil || f.Key != c.want || f.Field != "references" {
			t.Errorf("case %d: fault %+v, want reference %q", i, f, c.want)
			continue
		}
		if !reflect.DeepEqual(f, rs.ReferenceFault(c.want, c.refs[c.want])) {
			t.Errorf("case %d: fault %+v is not ReferenceFault's", i, f)
		}
	}
	all := map[string]*vttv1.Reference{
		"m": qaapRef("fists", "mike", ""), "n": qaapRef("fists", "november", "lima"),
		"o": qaapRef("fists", "november", "lima"), "j": qaapRef("fists", "juliet", ""),
		"k": qaapRef("echo", "kilo", "quebec"), "h": qaapRef("golf", "hotel", ""),
	}
	if f := rs.SheetReferenceFault(all); f != nil {
		t.Errorf("a sheet whose every reference fits is refused: %+v", f)
	}
}

// VTT-1155
func TestQAAPTheCopiesRuleHoldsInAPlaceHoldingAbilities(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	refs := map[string]*vttv1.Reference{
		"K1": qaapRef("fists", "mike", ""), "j": qaapRef("sober-up", "mike", ""),
		"k2": qaapRef("fists", "mike", ""), "Z": qaapRef("fists", "juliet", ""),
	}
	f := rs.SheetReferenceFault(refs)
	want := `reference "k2" names ability "fists", which reference "K1" holds in place "mike" already, and that place holds an ability once`
	if f == nil || f.Field != "references" || f.Key != "k2" || f.Reason != want {
		t.Errorf("fault %+v, want %q", f, want)
	}
	copies := map[string]*vttv1.Reference{
		"a": qaapRef("fists", "november", "lima"), "b": qaapRef("fists", "november", "romeo"),
		"c": qaapRef("fists", "november", "lima"), "d": qaapRef("fists", "mike", ""),
		"e": qaapRef("fists", "juliet", ""),
	}
	if f := rs.SheetReferenceFault(copies); f != nil {
		t.Errorf("one ability in a place holding copies and once in each of two others is refused: %+v", f)
	}
}

// VTT-1155
func TestQAAPTheCopiesRuleWaitsForEveryReferenceToFit(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	refs := map[string]*vttv1.Reference{
		"a1": qaapRef("fists", "mike", ""), "a2": qaapRef("fists", "mike", ""),
		"z9": qaapRef("xray", "juliet", ""),
	}
	f := rs.SheetReferenceFault(refs)
	if f == nil || f.Key != "z9" {
		t.Errorf("fault %+v, want reference z9's", f)
	}
}

func TestQAAPAbilitiesOfNamesTheAbilitiesInPlacesHoldingThem(t *testing.T) {
	rs := qaapLoad(t, qaapRuleset(t, nil))
	refs := map[string]*vttv1.Reference{
		"a": qaapRef("sober-up", "november", "lima"), "b": qaapRef("fists", "mike", ""),
		"c": qaapRef("sober-up", "juliet", ""), "d": qaapRef("chair-swing", "november", "romeo"),
		"e": qaapRef("echo", "kilo", "lima"), "f": qaapRef("splash-of-water", "kilo", "lima"),
		"g": qaapRef("splash-of-water", "uniform", ""),
	}
	if got, want := rs.AbilitiesOf(refs), []string{"chair-swing", "fists", "sober-up"}; !slices.Equal(got, want) {
		t.Errorf("AbilitiesOf %v, want %v", got, want)
	}
	entries := map[string]*vttv1.Reference{"e": qaapRef("echo", "kilo", "lima"), "h": qaapRef("golf", "hotel", "")}
	if got := rs.AbilitiesOf(entries); len(got) != 0 {
		t.Errorf("AbilitiesOf a sheet of entries %v", got)
	}
}

func qaapValid(t *testing.T, s map[string]any, v any) bool {
	t.Helper()
	ok := true
	obj, isObj := v.(map[string]any)
	arr, isArr := v.([]any)
	str, isStr := v.(string)
	for k, sv := range s {
		switch k {
		case "description", "title", "$comment", "examples", "default", "then", "else":
		case "type":
			ok = ok && qaapType(sv.(string), v)
		case "required":
			for _, r := range sv.([]any) {
				if _, has := obj[r.(string)]; isObj && !has {
					ok = false
				}
			}
		case "properties":
			for name, ps := range sv.(map[string]any) {
				if pv, has := obj[name]; isObj && has && !qaapValid(t, ps.(map[string]any), pv) {
					ok = false
				}
			}
		case "additionalProperties":
			props, _ := s["properties"].(map[string]any)
			for name := range obj {
				if _, known := props[name]; !known && sv == false {
					ok = false
				}
			}
		case "const":
			ok = ok && reflect.DeepEqual(sv, v)
		case "enum":
			ok = ok && slices.ContainsFunc(sv.([]any), func(e any) bool { return reflect.DeepEqual(e, v) })
		case "minItems":
			ok = ok && (!isArr || float64(len(arr)) >= sv.(float64))
		case "maxItems":
			ok = ok && (!isArr || float64(len(arr)) <= sv.(float64))
		case "uniqueItems":
			for i := range arr {
				for j := i + 1; j < len(arr) && sv == true; j++ {
					ok = ok && !reflect.DeepEqual(arr[i], arr[j])
				}
			}
		case "items":
			for _, e := range arr {
				ok = qaapValid(t, sv.(map[string]any), e) && ok
			}
		case "minLength":
			ok = ok && (!isStr || float64(len([]rune(str))) >= sv.(float64))
		case "maxLength":
			ok = ok && (!isStr || float64(len([]rune(str))) <= sv.(float64))
		case "pattern":
			ok = ok && (!isStr || regexp.MustCompile(sv.(string)).MatchString(str))
		case "oneOf", "anyOf", "allOf":
			n := 0
			for _, b := range sv.([]any) {
				if qaapValid(t, b.(map[string]any), v) {
					n++
				}
			}
			all := len(sv.([]any))
			ok = ok && map[string]bool{"oneOf": n == 1, "anyOf": n > 0, "allOf": n == all}[k]
		case "not":
			ok = ok && !qaapValid(t, sv.(map[string]any), v)
		case "if":
			branch := "else"
			if qaapValid(t, sv.(map[string]any), v) {
				branch = "then"
			}
			if b, has := s[branch].(map[string]any); has {
				ok = ok && qaapValid(t, b, v)
			}
		default:
			t.Fatalf("schema keyword %q is not read by this test", k)
		}
	}
	return ok
}

func qaapType(want string, v any) bool {
	switch v.(type) {
	case map[string]any:
		return want == "object"
	case []any:
		return want == "array"
	case string:
		return want == "string"
	case bool:
		return want == "boolean"
	case float64:
		return want == "number" || want == "integer"
	}
	return want == "null"
}

// VTT-1081
func TestQAAPTheSchemaDescribesAPlacesAbilities(t *testing.T) {
	raw, err := rules.Schemas.ReadFile("schema/ruleset.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	place := doc["properties"].(map[string]any)["places"].(map[string]any)["items"].(map[string]any)
	ab, _ := place["properties"].(map[string]any)["abilities"].(map[string]any)
	if d, _ := ab["description"].(string); d == "" {
		t.Errorf("a place's abilities is not described: %v", ab)
	}
	words := map[string]any{"key": "mike", "name": "Mike", "description": "Invented."}
	with := func(extra map[string]any) map[string]any {
		p := map[string]any{}
		for k, v := range words {
			p[k] = v
		}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	cases := []struct {
		p    map[string]any
		want bool
	}{
		{with(map[string]any{"abilities": true}), true},
		{with(map[string]any{"abilities": true, "copies": true, "states": []any{"lima"}}), true},
		{with(map[string]any{"abilities": true, "forms": []any{"zulu"}}), false},
		{with(map[string]any{"abilities": true, "forms": []any{"zulu", "yankee"}}), false},
		{with(map[string]any{"forms": []any{"zulu"}, "others_may_choose": false}), true},
		{with(map[string]any{"forms": []any{"zulu"}, "others_may_choose": false, "abilities": false}), true},
		{with(nil), false},
		{with(map[string]any{"forms": []any{}, "others_may_choose": false}), false},
		{with(map[string]any{"abilities": true, "forms": []any{}}), true},
	}
	for _, c := range cases {
		if got := qaapValid(t, place, c.p); got != c.want {
			t.Errorf("the schema admits %v: %v, want %v", c.p, got, c.want)
		}
	}
}
