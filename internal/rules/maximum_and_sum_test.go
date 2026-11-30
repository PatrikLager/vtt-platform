package rules_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const parseErrAt = "rules: expr: parse error at position %d: %s"

// sumManifest is derivedManifest with the form yankee, which lists nothing,
// and the places mike, holding yankee and zulu, kilo, holding yankee, and
// november, holding abilities, and no sheet, then edited.
func sumManifest(t *testing.T, edit func(m map[string]any)) string {
	t.Helper()
	return derivedManifest(t, func(m map[string]any) {
		delete(m, "sheet")
		m["forms"] = append(asList(m["forms"]),
			formDoc{"key": "yankee", "name": "Yankee", "description": "A form listing nothing."})
		m["places"] = []any{
			placeDoc{"key": "mike", "name": "Mike", "description": "Holds copies of both forms.",
				"forms": []any{"yankee", "zulu"}, "copies": true},
			placeDoc{"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": []any{"yankee"}},
			novemberPlace(),
		}
		edit(m)
	})
}

// sumRefusedAt is refusedAt over sumManifest.
func sumRefusedAt(t *testing.T, key string, edit func(p map[string]any) (field, msg string)) {
	t.Helper()
	dir, field, msg := sumEdited(t, key, edit)
	expectFormRefusal(t, dir, field, msg)
}

// crossRefusedAt is sumRefusedAt for a refusal crossValidateResources makes,
// which names the manifest by its file's name alone.
func crossRefusedAt(t *testing.T, key string, edit func(p map[string]any) (field, msg string)) {
	t.Helper()
	dir, field, msg := sumEdited(t, key, edit)
	_, err := rules.Load(dir)
	want := fmt.Sprintf("rules: ruleset.json: field %q: %s", field, msg)
	if err == nil || err.Error() != want {
		t.Fatalf("Load = %v, want %q", err, want)
	}
}

func sumEdited(t *testing.T, key string, edit func(p map[string]any) (field, msg string)) (dir, field, msg string) {
	t.Helper()
	dir = sumManifest(t, func(m map[string]any) {
		p, at := declared(t, m, key)
		sub, words := edit(p)
		field, msg = at+sub, words
	})
	return dir, field, msg
}

func partReading(i int, src, msg string) func(p map[string]any) (string, string) {
	return func(p map[string]any) (string, string) {
		asMap(asList(p["parts"])[i])["expression"] = src
		return fmt.Sprintf(".parts[%d].expression", i), msg
	}
}

func defaultMaxReading(src, msg string) func(p map[string]any) (string, string) {
	return func(p map[string]any) (string, string) {
		p["default_max_expr"] = src
		return ".default_max_expr", msg
	}
}

func thresholdReading(src, msg string) func(p map[string]any) (string, string) {
	return func(p map[string]any) (string, string) {
		p["thresholds"] = []any{map[string]any{"when": src, "apply_condition": "guarded", "remove_when_false": true}}
		return ".thresholds[0].when", msg
	}
}

const deltaField = "contributes[0].effects[0].resource_change.delta_expr"

// VTT-1173
func TestParseReadsAMaximumBareAndScoped(t *testing.T) {
	type ref = rules.ScopedRef
	for _, c := range []struct {
		src                      string
		refs                     []ref
		maxima, numbers, current []string
	}{
		{"^tango", []ref{{Sigil: '^', Scope: rules.ScopeNone, Name: "tango"}}, []string{"tango"}, nil, nil},
		{"^caster.tango", []ref{{Sigil: '^', Scope: rules.ScopeCaster, Name: "tango"}}, []string{"tango"}, nil, nil},
		{"^target.tango", []ref{{Sigil: '^', Scope: rules.ScopeTarget, Name: "tango"}}, []string{"tango"}, nil, nil},
		{"^item.quebec", []ref{{Sigil: '^', Scope: rules.ScopeItem, Name: "quebec"}}, []string{"quebec"}, nil, nil},
		{"^ caster . tango", []ref{{Sigil: '^', Scope: rules.ScopeCaster, Name: "tango"}}, []string{"tango"}, nil, nil},
		{"^caster", []ref{{Sigil: '^', Scope: rules.ScopeNone, Name: "caster"}}, []string{"caster"}, nil, nil},
		{"max(^tango, 1) - #tango + @alfa + ^tango + ^sierra",
			[]ref{{Sigil: '^', Name: "tango"}, {Sigil: '#', Name: "tango"}, {Sigil: '@', Name: "alfa"},
				{Sigil: '^', Name: "tango"}, {Sigil: '^', Name: "sierra"}},
			[]string{"tango", "sierra"}, []string{"alfa"}, []string{"tango"}},
		{"(^caster.tango)d(^target.sierra)",
			[]ref{{Sigil: '^', Scope: rules.ScopeCaster, Name: "tango"}, {Sigil: '^', Scope: rules.ScopeTarget, Name: "sierra"}},
			[]string{"tango", "sierra"}, nil, nil},
	} {
		t.Run(c.src, func(t *testing.T) {
			e, err := rules.Parse(c.src)
			if err != nil {
				t.Fatal(err)
			}
			if e.String() != c.src {
				t.Errorf("String() = %q, want %q", e.String(), c.src)
			}
			if got := e.ScopedRefs(); !slices.Equal(got, c.refs) {
				t.Errorf("ScopedRefs() = %+v, want %+v", got, c.refs)
			}
			scopes := make([]rules.Scope, len(c.refs))
			for i, r := range c.refs {
				scopes[i] = r.Scope
			}
			if got := e.Scopes(); !slices.Equal(got, scopes) {
				t.Errorf("Scopes() = %v, want %v", got, scopes)
			}
			if got := e.MaxRefs(); !slices.Equal(got, c.maxima) {
				t.Errorf("MaxRefs() = %v, want %v", got, c.maxima)
			}
			numbers, current := e.Refs()
			if !slices.Equal(numbers, c.numbers) || !slices.Equal(current, c.current) {
				t.Errorf("Refs() = %v and %v, want %v and %v", numbers, current, c.numbers, c.current)
			}
			if got := e.Sums(); len(got) != 0 {
				t.Errorf("Sums() = %v, want none", got)
			}
		})
	}
	for _, c := range []struct {
		src string
		pos int
		msg string
	}{
		{"^", 0, "expected identifier after '^'"},
		{"^1", 0, "expected identifier after '^'"},
		{"^^tango", 0, "expected identifier after '^'"},
		{"1 + ^#tango", 4, "expected identifier after '^'"},
		{"^yankee.tango", 1, `unknown scope "yankee" (valid scopes: caster, target, item)`},
		{"^caster.", 7, "expected identifier after '.'"},
		{"^caster.tango.tango", 13, `unexpected trailing input "."`},
		{"2 ^ 3", 2, `unexpected trailing input "^"`},
		{"2 + ^ 3", 4, "expected identifier after '^'"},
		{"2 ^tango", 2, `unexpected trailing input "^"`},
	} {
		t.Run("refused "+c.src, func(t *testing.T) {
			e, err := rules.Parse(c.src)
			want := fmt.Sprintf(parseErrAt, c.pos, c.msg)
			if e != nil || err == nil || err.Error() != want {
				t.Fatalf("Parse(%q) = %v, %v, want %q", c.src, e, err, want)
			}
		})
	}
}

// VTT-1209
func TestParseReadsASumOverAPlace(t *testing.T) {
	type sum = rules.SumRef
	for _, c := range []struct {
		src  string
		sums []sum
	}{
		{"sum(mike, quebec)", []sum{{Place: "mike", Key: "quebec"}}},
		{"sum( mike ,quebec )", []sum{{Place: "mike", Key: "quebec"}}},
		{"1 + sum(mike, quebec) * 2", []sum{{Place: "mike", Key: "quebec"}}},
		{"max(sum(mike, quebec), sum(kilo, romeo)) + sum(mike, quebec)",
			[]sum{{Place: "mike", Key: "quebec"}, {Place: "kilo", Key: "romeo"}, {Place: "mike", Key: "quebec"}}},
		{"sum(caster, d6)", []sum{{Place: "caster", Key: "d6"}}},
		{"(sum(mike, quebec))d(sum(kilo, romeo))", []sum{{Place: "mike", Key: "quebec"}, {Place: "kilo", Key: "romeo"}}},
	} {
		t.Run(c.src, func(t *testing.T) {
			e, err := rules.Parse(c.src)
			if err != nil {
				t.Fatal(err)
			}
			if e.String() != c.src {
				t.Errorf("String() = %q, want %q", e.String(), c.src)
			}
			if got := e.Sums(); !slices.Equal(got, c.sums) {
				t.Errorf("Sums() = %+v, want %+v", got, c.sums)
			}
			numbers, current := e.Refs()
			if len(numbers)+len(current)+len(e.MaxRefs())+len(e.ScopedRefs())+len(e.Scopes()) != 0 {
				t.Errorf("%q reads %v, %v, %v and %v, want a sum to be no reference",
					c.src, numbers, current, e.MaxRefs(), e.ScopedRefs())
			}
		})
	}
	if e := mustParse(t, "sum(mike, quebec) + 1"); e.HasDice() {
		t.Error("HasDice() = true for a sum, want false")
	}
	if e := mustParse(t, "sum(mike, quebec) + 1d6"); !e.HasDice() {
		t.Error("HasDice() = false for a die beside a sum, want true")
	}
	const bare = "unexpected identifier %q (bare identifiers are only valid as function calls: floor/max/min/half/sum)"
	for _, c := range []struct {
		src string
		pos int
		msg string
	}{
		{"sum", 0, fmt.Sprintf(bare, "sum")},
		{"alfa", 0, fmt.Sprintf(bare, "alfa")},
		{"1 + sum + 2", 4, fmt.Sprintf(bare, "sum")},
		{"sum()", 4, `sum expects a place's key, found ")"`},
		{"sum(", 4, "sum expects a place's key, found end of input"},
		{"sum(@mike, quebec)", 4, `sum expects a place's key, found "@"`},
		{"sum(1 + 1, quebec)", 4, `sum expects a place's key, found "1"`},
		{"sum((mike), quebec)", 4, `sum expects a place's key, found "("`},
		{"sum(mike)", 8, `expected ',' after sum's place, found ")"`},
		{"sum(mike quebec)", 9, `expected ',' after sum's place, found "quebec"`},
		{"sum(mike.x, quebec)", 8, `expected ',' after sum's place, found "."`},
		{"sum(mike-2, quebec)", 8, `expected ',' after sum's place, found "-"`},
		{"sum(mike,", 9, "sum expects a property's key, found end of input"},
		{"sum(mike, @quebec)", 10, `sum expects a property's key, found "@"`},
		{"sum(mike, 2)", 10, `sum expects a property's key, found "2"`},
		{"sum(mike, 1d6)", 10, `sum expects a property's key, found "1d6"`},
		{"sum(mike, quebec", 16, "expected ')', found end of input"},
		{"sum(mike, quebec, alfa)", 16, `expected ')', found ","`},
		{"sum(mike, quebec + 1)", 17, `expected ')', found "+"`},
		{"Sum(mike, quebec)", 0, `unknown function "Sum"`},
	} {
		t.Run("refused "+c.src, func(t *testing.T) {
			e, err := rules.Parse(c.src)
			want := fmt.Sprintf(parseErrAt, c.pos, c.msg)
			if e != nil || err == nil || err.Error() != want {
				t.Fatalf("Parse(%q) = %v, %v, want %q", c.src, e, err, want)
			}
		})
	}
}

func TestEvalRefusesAMaximumAndASumInWords(t *testing.T) {
	held := rules.EvalContext{Attrs: map[string]int{"tango": 4, "quebec": 4}, Resources: map[string]int{"tango": 4}}
	for _, c := range []struct{ src, bare, scoped string }{
		{"^tango", "rules: expr: ^tango reads a maximum, which is not evaluated here", ""},
		{"1 + ^caster.tango", "", "rules: expr: ^caster.tango reads a maximum, which is not evaluated here"},
		{"^target.tango", "", "rules: expr: ^target.tango reads a maximum, which is not evaluated here"},
		{"^item.quebec", "", "rules: expr: ^item.quebec reads a maximum, which is not evaluated here"},
		{"2 * sum( mike,quebec )", "rules: expr: sum(mike, quebec) is a sum over a place, which is not evaluated here",
			"rules: expr: sum(mike, quebec) is a sum over a place, which is not evaluated here"},
		{"(^tango)d6", "rules: expr: ^tango reads a maximum, which is not evaluated here", ""},
	} {
		t.Run(c.src, func(t *testing.T) {
			e := mustParse(t, c.src)
			if c.bare != "" {
				if v, err := rules.Eval(e, held.Attrs, held.Resources, nil); v != 0 || err == nil || err.Error() != c.bare {
					t.Errorf("Eval = %d, %v, want %q", v, err, c.bare)
				}
			}
			if c.scoped != "" {
				v, err := rules.EvalScoped(e, held, held, held.Attrs, nil)
				if v != 0 || err == nil || err.Error() != c.scoped {
					t.Errorf("EvalScoped = %d, %v, want %q", v, err, c.scoped)
				}
			}
		})
	}
}

// VTT-1173
func TestAMaximumLoadsInAPartAThresholdAndATwoActorPosition(t *testing.T) {
	t.Run("bare in a part and a threshold", func(t *testing.T) {
		rs, err := rules.Load(sumManifest(t, func(m map[string]any) {
			uniform, _ := declared(t, m, "uniform")
			partReading(2, "^tango - #tango", "")(uniform)
			tango, _ := declared(t, m, "tango")
			thresholdReading("^tango - #tango * 2", "")(tango)
		}))
		if err != nil {
			t.Fatal(err)
		}
		for where, e := range map[string]*rules.Expr{
			"the part":      rs.Property("uniform").Parts[2].Expression,
			"the threshold": rs.Property("tango").Resource.Thresholds[0].When,
		} {
			if got := e.ScopedRefs(); len(got) != 2 || got[0] != (rules.ScopedRef{Sigil: '^', Name: "tango"}) {
				t.Errorf("%s reads %+v, want the maximum of tango first", where, got)
			}
		}
	})
	t.Run("scoped in a roll, a vs and a delta", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["roll"] = "1d20 + @item.{stat} + ^caster.tango"
		f.atom("item-contest")["vs"] = "^target.tango"
		f.bind("golf", 2, "amount", "^target.tango - #target.tango")
		golf := f.mustLoad(t).Compiled["golf"]
		for where, c := range map[string]struct {
			e    *rules.Expr
			want rules.ScopedRef
		}{
			"the roll":  {golf.Resolution.Roll, rules.ScopedRef{Sigil: '^', Scope: rules.ScopeCaster, Name: "tango"}},
			"the vs":    {golf.Resolution.Vs, rules.ScopedRef{Sigil: '^', Scope: rules.ScopeTarget, Name: "tango"}},
			"the delta": {golf.BranchOutcomes[0][0].ResourceChange.DeltaExpr, rules.ScopedRef{Sigil: '^', Scope: rules.ScopeTarget, Name: "tango"}},
		} {
			if got := c.e.ScopedRefs(); !slices.Contains(got, c.want) {
				t.Errorf("%s reads %+v, want %+v among them", where, got, c.want)
			}
		}
	})
}

// VTT-1174 VTT-1200
func TestAMaximumIsRefusedWhereNoneCanBeRead(t *testing.T) {
	const (
		scopedWhen = "must not contain a scoped reference (@caster.x / @target.x): " +
			"threshold when is a single-actor position, write a bare reference instead"
		noMaximum = "reads %s, and a default maximum reads no maximum"
		noDerived = "reads derived property %q, and a default maximum reads only what a sheet holds"
	)
	for _, c := range []struct {
		name string
		edit func(p map[string]any) (field, msg string)
	}{
		// VTT-1174
		{"a default maximum reading a maximum", defaultMaxReading("^tango", fmt.Sprintf(noMaximum, "^tango"))},
		{"a default maximum reading a maximum no property declares",
			defaultMaxReading("10 + @yankee + ^xray", fmt.Sprintf(noMaximum, "^xray"))},
		{"a default maximum reading a scoped maximum",
			defaultMaxReading("^caster.tango", fmt.Sprintf(noMaximum, "^caster.tango"))},
		{"a threshold reading a scoped maximum", thresholdReading("^caster.tango", scopedWhen)},
		{"a threshold reading a maximum of the item", thresholdReading("^item.tango",
			"reads ^item.tango, and threshold when is a single-actor position, which reads no item")},
	} {
		t.Run(c.name, func(t *testing.T) { sumRefusedAt(t, "tango", c.edit) })
	}
	for _, c := range []struct {
		name string
		edit func(p map[string]any) (field, msg string)
	}{
		// VTT-1174
		{"a default maximum reading a derived property", defaultMaxReading("@uniform", fmt.Sprintf(noDerived, "uniform"))},
		{"a default maximum reading a derived property after a number",
			defaultMaxReading("@alfa + @victor", fmt.Sprintf(noDerived, "victor"))},
		{"a default maximum reading a derived property before an undeclared key",
			defaultMaxReading("@yankee + @victor", fmt.Sprintf(noDerived, "victor"))},
		{"a threshold reading a number as a maximum", thresholdReading("^alfa", `reads number property "alfa" as a resource`)},
		{"a threshold reading a derived property as a maximum",
			thresholdReading("^uniform", `reads derived property "uniform" as a resource`)},
		{"a threshold reading a maximum no property declares",
			thresholdReading("#tango + ^yankee", `references undeclared property "yankee"`)},
	} {
		t.Run(c.name, func(t *testing.T) { crossRefusedAt(t, "tango", c.edit) })
	}
	// VTT-1200
	for _, c := range []struct{ name, ability, amount, msg string }{
		{"the item's maximum", "golf", "^item.quebec", "reads ^item.quebec, and an item holds number values only"},
		{"the item's maximum beside its number", "golf", "(@item.quebec)d(^item.romeo)",
			"reads ^item.romeo, and an item holds number values only"},
		{"the item's maximum, of a key no form lists", "india", "^item.sierra",
			"reads ^item.sierra, and an item holds number values only"},
	} {
		t.Run(c.name+" in a delta", func(t *testing.T) {
			f := itemBase(t)
			at := map[string]int{"golf": 2, "india": 1}[c.ability]
			f.bind(c.ability, at, "amount", c.amount)
			f.wantRefusal(t, "abilities/"+c.ability+".json", fmt.Sprintf("compose[%d].%s", at, deltaField), c.msg)
		})
	}
	t.Run("the item's maximum in a roll", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["roll"] = "1d20 + ^item.{stat}"
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.roll",
			"reads ^item.quebec, and an item holds number values only")
	})
	t.Run("the item's maximum in a vs", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["vs"] = "^item.{stat}"
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.vs",
			"reads ^item.quebec, and an item holds number values only")
	})
	t.Run("the item's maximum in an ability naming no item", func(t *testing.T) {
		f := itemBase(t)
		f.abilities["hotel"]["compose"] = []any{compose("brawl-reach", itemDoc{"reach": 1}),
			compose("soak-always", itemDoc{"amount": "^item.quebec"})}
		f.wantRefusal(t, "abilities/hotel.json", "compose[1]."+deltaField, "reads ^item.quebec, and the ability names no item")
	})
	for _, c := range []struct{ name, amount, msg string }{
		{"a number read as a maximum", "^caster.sierra", `reads number property "sierra" as a resource`},
		{"a maximum no property declares", "^target.xray", `references undeclared property "xray"`},
		{"a bare maximum", "#caster.tango + ^tango",
			"bare reference ^tango not allowed here: this is a two-actor position, write ^caster.tango or ^target.tango"},
	} {
		t.Run(c.name+" in a delta", func(t *testing.T) {
			f := itemBase(t)
			f.bind("golf", 2, "amount", c.amount)
			f.wantRefusal(t, "abilities/golf.json", "compose[2]."+deltaField, c.msg)
		})
	}
}

// VTT-1177 VTT-1178
func TestASumIsRefusedForEachFaultOfItsPlaceAndProperty(t *testing.T) {
	const (
		unlisted = "sums property %q over place %q, and no form that place holds lists it"
		outside  = "holds sum(mike, quebec), and only a derived property's part holds a sum"
	)
	// VTT-1177
	for _, c := range []struct {
		name string
		edit func(p map[string]any) (field, msg string)
	}{
		{"a place the ruleset does not declare",
			partReading(0, "sum(xray, quebec)", `sums over place "xray", which the ruleset does not declare`)},
		{"a form's key where a place's is wanted",
			partReading(1, "1 + sum(zulu, quebec)", `sums over place "zulu", which the ruleset does not declare`)},
		{"a place that holds abilities",
			partReading(2, "sum(november, quebec)", `sums over place "november", which holds abilities`)},
		{"a place is looked up before the property",
			partReading(0, "sum(november, yankee)", `sums over place "november", which holds abilities`)},
		{"a number no form lists", partReading(0, "sum(mike, alfa)", fmt.Sprintf(unlisted, "alfa", "mike"))},
		{"a number another place's form lists", partReading(1, "sum(kilo, quebec)", fmt.Sprintf(unlisted, "quebec", "kilo"))},
		{"a key no property declares", partReading(0, "sum(mike, xray)", fmt.Sprintf(unlisted, "xray", "mike"))},
		{"a resource", partReading(0, "sum(mike, tango)", fmt.Sprintf(unlisted, "tango", "mike"))},
		{"a derived property", partReading(0, "sum(mike, victor)", fmt.Sprintf(unlisted, "victor", "mike"))},
		{"the second sum of a part", partReading(0, "sum(mike, quebec) + sum(kilo, quebec)", fmt.Sprintf(unlisted, "quebec", "kilo"))},
		{"a reference is looked up before a sum",
			partReading(0, "sum(xray, quebec) + #yankee", `references undeclared property "yankee"`)},
	} {
		t.Run(c.name, func(t *testing.T) { sumRefusedAt(t, "uniform", c.edit) })
	}
	t.Run("a ruleset declaring no place", func(t *testing.T) {
		refusedAt(t, "uniform", partReading(0, "sum(mike, quebec)", `sums over place "mike", which the ruleset does not declare`))
	})
	t.Run("a place one of whose forms lists the property is summed over", func(t *testing.T) {
		rs, err := rules.Load(sumManifest(t, func(m map[string]any) {
			uniform, _ := declared(t, m, "uniform")
			partReading(1, "@alfa + sum(mike, quebec)", "")(uniform)
		}))
		if err != nil {
			t.Fatal(err)
		}
		got := rs.Property("uniform").Parts[1].Expression.Sums()
		if !slices.Equal(got, []rules.SumRef{{Place: "mike", Key: "quebec"}}) {
			t.Errorf("the part sums %+v, want quebec over mike", got)
		}
	})
	// VTT-1178
	t.Run("in a default maximum", func(t *testing.T) {
		sumRefusedAt(t, "tango", defaultMaxReading("2 + sum( mike,quebec )", outside))
	})
	t.Run("in a threshold", func(t *testing.T) {
		sumRefusedAt(t, "tango", thresholdReading("#tango - sum(mike, quebec)", outside))
	})
	t.Run("in a default maximum, before the place is looked up", func(t *testing.T) {
		sumRefusedAt(t, "tango", defaultMaxReading("sum(xray, yankee)",
			"holds sum(xray, yankee), and only a derived property's part holds a sum"))
	})
	t.Run("in an expr binding an atom splices", func(t *testing.T) {
		f := itemBase(t)
		f.bind("golf", 2, "amount", "1 + sum(mike, quebec)")
		f.wantRefusal(t, "abilities/golf.json", "compose[2].bind.amount", outside)
	})
	t.Run("in an expr binding an atom splices nowhere", func(t *testing.T) {
		f := itemBase(t)
		effect := asMap(asList(f.atom("soak-always")["effects"])[0])
		asMap(effect["resource_change"])["delta_expr"] = "1"
		f.bind("india", 1, "amount", "sum(mike, quebec)")
		f.wantRefusal(t, "abilities/india.json", "compose[1].bind.amount", outside)
	})
	t.Run("in an atom's roll", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["roll"] = "1d20 + @item.{stat} + sum(mike, quebec)"
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.roll", outside)
	})
	t.Run("in an atom's vs", func(t *testing.T) {
		f := itemBase(t)
		f.atom("item-contest")["vs"] = "sum(mike, quebec)"
		f.wantRefusal(t, "abilities/golf.json", "compose[1].resolution.vs", outside)
	})
	t.Run("in an atom's delta", func(t *testing.T) {
		f := itemBase(t)
		effect := asMap(asList(f.atom("soak-always")["effects"])[0])
		asMap(effect["resource_change"])["delta_expr"] = "{amount} + sum(mike, quebec)"
		f.wantRefusal(t, "abilities/india.json", "compose[1]."+deltaField, outside)
	})
}
