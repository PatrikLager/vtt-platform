package rules_test

import (
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1405
func TestQACHACategoryLoadsWithItsValuesInTheOrderWritten(t *testing.T) {
	rs := qachLoad(t, qachBase())
	q := rs.Property("quebec")
	if q == nil || q.Type != rules.PropertyCategory {
		t.Fatalf("quebec = %+v, want a category", q)
	}
	want := []rules.CategoryValue{
		{Key: "zulu", Name: "Zulu"}, {Key: "mike", Name: "Mike"}, {Key: "alpha", Name: "Alpha"},
	}
	if !q.Ordered || !reflect.DeepEqual(q.Values, want) {
		t.Errorf("quebec = ordered %v, values %v; want true, %v", q.Ordered, q.Values, want)
	}
	r := rs.Property("romeo")
	wantR := []rules.CategoryValue{{Key: "oscar", Name: "Oscar"}, {Key: "november", Name: "November"}}
	if r.Ordered || !reflect.DeepEqual(r.Values, wantR) {
		t.Errorf("romeo = ordered %v, values %v; want false, %v", r.Ordered, r.Values, wantR)
	}
	if s := rs.Property("sierra"); s.Per != "quebec" || s.Type != rules.PropertyNumber {
		t.Errorf("sierra = type %q per %q, want a number per quebec", s.Type, s.Per)
	}
}

// VTT-1405
func TestQACHACategoryWrittenWrongDoesNotLoad(t *testing.T) {
	head := `{ "key": "papa", "name": "Papa", "description": "d", `
	vals := `"values": [ { "key": "one", "name": "One" } ]`
	cases := map[string]struct {
		property string
		words    []string
	}{
		"no ordered":      {head + `"type": "category", ` + vals + ` }`, []string{"papa", "ordered"}},
		"ordered a word":  {head + `"type": "category", "ordered": "true", ` + vals + ` }`, []string{"ordered"}},
		"ordered null":    {head + `"type": "category", "ordered": null, ` + vals + ` }`, []string{"papa", "ordered"}},
		"no values":       {head + `"type": "category", "ordered": true }`, []string{"papa", "values"}},
		"empty values":    {head + `"type": "category", "ordered": true, "values": [] }`, []string{"papa", "values"}},
		"a key twice":     {head + `"type": "category", "ordered": false, "values": [ { "key": "one", "name": "One" }, { "key": "two", "name": "Two" }, { "key": "one", "name": "Uno" } ] }`, []string{"papa", "one"}},
		"no name":         {head + `"type": "category", "ordered": false, "values": [ { "key": "one" } ] }`, []string{"papa", "name"}},
		"empty name":      {head + `"type": "category", "ordered": false, "values": [ { "key": "one", "name": "" } ] }`, []string{"papa", "name"}},
		"no key":          {head + `"type": "category", "ordered": false, "values": [ { "name": "One" } ] }`, []string{"papa", "key"}},
		"a hyphened key":  {head + `"type": "category", "ordered": false, "values": [ { "key": "a-b", "name": "One" } ] }`, []string{"papa", "a-b"}},
		"a value's field": {head + `"type": "category", "ordered": false, "values": [ { "key": "one", "name": "One", "rank": 1 } ] }`, []string{"rank"}},
		"number ordered":  {head + `"type": "number", "ordered": true }`, []string{"papa", "ordered"}},
		"number false":    {head + `"type": "number", "ordered": false }`, []string{"papa", "ordered"}},
		"number values":   {head + `"type": "number", ` + vals + ` }`, []string{"papa", "values"}},
		"resource values": {head + `"type": "resource", "thresholds": [], ` + vals + ` }`, []string{"papa", "values"}},
		"derived ordered": {head + `"type": "derived", "ordered": true, "parts": [ { "name": "P", "expression": "1" } ] }`, []string{"papa", "ordered"}},
		"category per":    {head + `"type": "category", "ordered": true, "per": "quebec", ` + vals + ` }`, []string{"papa", "per"}},
		"category parts":  {head + `"type": "category", "ordered": true, ` + vals + `, "parts": [ { "name": "P", "expression": "1" } ] }`, []string{"papa", "parts"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachBase(), "ruleset.json", qachManifest(qachAllProperties()+","+c.property))
			qachRefused(t, files, append(c.words, "ruleset.json")...)
		})
	}
}

// VTT-1408
func TestQACHANumberStatesItsCategoryByPer(t *testing.T) {
	head := `{ "key": "papa", "name": "Papa", "description": "d", `
	cases := map[string]string{
		"per no property":   head + `"type": "number", "per": "nowhere" }`,
		"per a number":      head + `"type": "number", "per": "golf" }`,
		"per a number per":  head + `"type": "number", "per": "sierra" }`,
		"per itself":        head + `"type": "number", "per": "papa" }`,
		"a resource per":    head + `"type": "resource", "thresholds": [], "per": "quebec" }`,
		"a derived per":     head + `"type": "derived", "per": "quebec", "parts": [ { "name": "P", "expression": "1" } ] }`,
		"per an empty word": head + `"type": "number", "per": "" }`,
	}
	for name, property := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachBase(), "ruleset.json", qachManifest(qachAllProperties()+","+property))
			qachRefused(t, files, "ruleset.json", "papa", "per")
		})
	}
	t.Run("per a list of them", func(t *testing.T) {
		list := head + `"type": "number", "per": ["quebec"] }`
		files := qachWith(qachBase(), "ruleset.json", qachManifest(qachAllProperties()+","+list))
		qachRefused(t, files, "ruleset.json", "per")
	})
	t.Run("a category declared after it", func(t *testing.T) {
		early := head + `"type": "number", "per": "quebec" }`
		rs := qachLoad(t, qachWith(qachBase(), "ruleset.json", qachManifest(early+","+qachAllProperties())))
		if got := rs.Property("papa").Per; got != "quebec" {
			t.Errorf("papa is per %q, want quebec", got)
		}
	})
}

// VTT-1408
func TestQACHAnEntryHoldsACategoryAndNumbersPerValue(t *testing.T) {
	rs := qachLoad(t, qachWith(qachBase(), "catalogue/e1.json", qachEntry))
	e := rs.Catalogue["e1"]
	if e == nil {
		t.Fatal("the catalogue holds no e1")
	}
	if got := e.Categories["uniform"]; got != "delta" {
		t.Errorf("e1 holds uniform %q, want delta", got)
	}
	if got := e.Values["hotel"]; got != 4 {
		t.Errorf("e1 holds hotel %d, want 4", got)
	}
	want := map[string]int{"zulu": 6, "mike": 8, "alpha": 12}
	if !reflect.DeepEqual(e.PerValue["tango"], want) {
		t.Errorf("e1 holds tango %v, want %v", e.PerValue["tango"], want)
	}
	if _, plain := e.Values["tango"]; plain {
		t.Error("e1 holds tango as one plain number too")
	}
}

// VTT-1408
func TestQACHAnEntryWritesBandsOverAnOrderedCategory(t *testing.T) {
	cases := map[string]struct {
		bands string
		want  map[string]int
	}{
		"up to the first value":  {`[ { "up_to": "zulu", "value": 1 }, { "value": 3 } ]`, map[string]int{"zulu": 1, "mike": 3, "alpha": 3}},
		"up to the middle value": {`[ { "up_to": "mike", "value": 1 }, { "value": 3 } ]`, map[string]int{"zulu": 1, "mike": 1, "alpha": 3}},
		"a band for each":        {`[ { "up_to": "zulu", "value": -7 }, { "up_to": "mike", "value": 0 }, { "value": 9 } ]`, map[string]int{"zulu": -7, "mike": 0, "alpha": 9}},
		"one open band":          {`[ { "value": 5 } ]`, map[string]int{"zulu": 5, "mike": 5, "alpha": 5}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rs := qachLoad(t, qachWith(qachBase(), "catalogue/e1.json",
				`{ "id": "e1", "name": "E1", "description": "d", "form": "widget",
  "values": { "tango": `+c.bands+` } }`))
			if got := rs.Catalogue["e1"].PerValue["tango"]; !reflect.DeepEqual(got, c.want) {
				t.Errorf("tango = %v, want %v", got, c.want)
			}
		})
	}
}

// VTT-1408
func TestQACHAnEntryValueWrittenWrongDoesNotLoad(t *testing.T) {
	cases := map[string]struct {
		values string
		words  []string
	}{
		"a category as no value of it":   {`"uniform": "zulu"`, []string{"uniform", "zulu"}},
		"a category as a number":         {`"uniform": 1`, []string{"uniform"}},
		"a category as an empty word":    {`"uniform": ""`, []string{"uniform"}},
		"a category as a list":           {`"uniform": ["lima"]`, []string{"uniform"}},
		"a category as an object":        {`"uniform": { "lima": 1, "delta": 2 }`, []string{"uniform"}},
		"a number as a word":             {`"hotel": "lima"`, []string{"hotel"}},
		"a number as an object":          {`"hotel": { "zulu": 1, "mike": 1, "alpha": 1 }`, []string{"hotel"}},
		"a number as bands":              {`"hotel": [ { "value": 1 } ]`, []string{"hotel"}},
		"per value as one number":        {`"tango": 3`, []string{"tango"}},
		"per value as a word":            {`"tango": "zulu"`, []string{"tango"}},
		"a value left out":               {`"tango": { "zulu": 6, "mike": 8 }`, []string{"tango", "alpha"}},
		"no value at all":                {`"tango": {}`, []string{"tango"}},
		"a word that is no value":        {`"tango": { "zulu": 6, "mike": 8, "alpha": 12, "oscar": 1 }`, []string{"tango", "oscar"}},
		"a value twice":                  {`"tango": { "zulu": 6, "mike": 8, "alpha": 12, "mike": 9 }`, []string{"tango", "mike"}},
		"a value as a word":              {`"tango": { "zulu": 6, "mike": "8", "alpha": 12 }`, []string{"tango"}},
		"a value as a fraction":          {`"tango": { "zulu": 6, "mike": 8.5, "alpha": 12 }`, []string{"tango"}},
		"a value past thirty-two bits":   {`"tango": { "zulu": 6, "mike": 2147483648, "alpha": 12 }`, []string{"tango"}},
		"a value null":                   {`"tango": { "zulu": 6, "mike": null, "alpha": 12 }`, []string{"tango"}},
		"bands with no open band":        {`"tango": [ { "up_to": "zulu", "value": 1 }, { "up_to": "alpha", "value": 3 } ]`, []string{"tango"}},
		"bands open before the last":     {`"tango": [ { "value": 1 }, { "up_to": "alpha", "value": 3 } ]`, []string{"tango"}},
		"two open bands":                 {`"tango": [ { "value": 1 }, { "value": 3 } ]`, []string{"tango"}},
		"bands against the order":        {`"tango": [ { "up_to": "mike", "value": 1 }, { "up_to": "zulu", "value": 2 }, { "value": 3 } ]`, []string{"tango"}},
		"a band's value twice":           {`"tango": [ { "up_to": "zulu", "value": 1 }, { "up_to": "zulu", "value": 2 }, { "value": 3 } ]`, []string{"tango", "zulu"}},
		"a band up to no value":          {`"tango": [ { "up_to": "oscar", "value": 1 }, { "value": 3 } ]`, []string{"tango", "oscar"}},
		"a band up to a number":          {`"tango": [ { "up_to": 1, "value": 1 }, { "value": 3 } ]`, []string{"tango"}},
		"a band with no value":           {`"tango": [ { "up_to": "zulu" }, { "value": 3 } ]`, []string{"tango"}},
		"a band with another field":      {`"tango": [ { "up_to": "zulu", "value": 1, "label": "x" }, { "value": 3 } ]`, []string{"tango"}},
		"no band":                        {`"tango": []`, []string{"tango"}},
		"bands over one with no order":   {`"whiskey": [ { "up_to": "oscar", "value": 1 }, { "value": 3 } ]`, []string{"whiskey"}},
		"one band over one of no order":  {`"whiskey": [ { "value": 3 } ]`, []string{"whiskey"}},
		"a property the form lists not":  {`"sierra": { "zulu": 6, "mike": 8, "alpha": 12 }`, []string{"sierra"}},
		"a category the form lists not":  {`"quebec": "zulu"`, []string{"quebec"}},
		"a value of the wrong category":  {`"whiskey": { "zulu": 6, "mike": 8, "alpha": 12 }`, []string{"whiskey"}},
		"per value null":                 {`"tango": null`, []string{"tango"}},
		"a category null":                {`"uniform": null`, []string{"uniform"}},
		"a category of the wrong letter": {`"uniform": "Lima"`, []string{"uniform", "Lima"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachBase(), "catalogue/e1.json",
				`{ "id": "e1", "name": "E1", "description": "d", "form": "widget",
  "values": { `+c.values+` } }`)
			qachRefused(t, files, append(c.words, "e1.json")...)
		})
	}
}

// VTT-1408
func TestQACHExtendsGivesBandsAndACategoryWhole(t *testing.T) {
	files := qachWith(qachBase(),
		"catalogue/e1.json", `{ "id": "e1", "name": "E1", "description": "d", "form": "widget",
  "values": { "uniform": "delta", "hotel": 4,
    "tango": [ { "up_to": "zulu", "value": 1 }, { "value": 3 } ] } }`,
		"catalogue/e2.json", `{ "id": "e2", "name": "E2", "description": "d", "form": "widget",
  "extends": "e1" }`,
		"catalogue/e3.json", `{ "id": "e3", "name": "E3", "description": "d", "form": "widget",
  "extends": "e2",
  "values": { "uniform": "lima", "tango": { "zulu": 40, "mike": 50, "alpha": 60 } } }`,
		"catalogue/e4.json", `{ "id": "e4", "name": "E4", "description": "d", "form": "widget",
  "extends": "e3", "values": { "tango": [ { "value": 2 } ] } }`)
	rs := qachLoad(t, files)
	want := map[string]struct {
		uniform string
		tango   map[string]int
	}{
		"e2": {"delta", map[string]int{"zulu": 1, "mike": 3, "alpha": 3}},
		"e3": {"lima", map[string]int{"zulu": 40, "mike": 50, "alpha": 60}},
		"e4": {"lima", map[string]int{"zulu": 2, "mike": 2, "alpha": 2}},
	}
	for id, w := range want {
		e := rs.Catalogue[id]
		if e.Categories["uniform"] != w.uniform || !reflect.DeepEqual(e.PerValue["tango"], w.tango) {
			t.Errorf("%s holds uniform %q and tango %v, want %q and %v",
				id, e.Categories["uniform"], e.PerValue["tango"], w.uniform, w.tango)
		}
		if e.Values["hotel"] != 4 {
			t.Errorf("%s holds hotel %d, want 4", id, e.Values["hotel"])
		}
	}
}

func qachCompareAbility(id, read, is, against string) string {
	return qachAbility(id, `{ "each": "target", "steps": [
    { "compare": "`+read+`", "is": "`+is+`", "against": "`+against+`",
      "then": "yes", "else": "no", "as": "lab" },
    { "branch": "lab", "arms": {
      "yes": [ { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" } ],
      "no": [] } } ] }`)
}

// VTT-1409
func TestQACHACompareOverAnOrderedCategoryGoesByTheListAtEachWord(t *testing.T) {
	order := []string{"zulu", "mike", "alpha"}
	words := map[string]func(held, against int) bool{
		"at_least":  func(h, a int) bool { return h >= a },
		"more_than": func(h, a int) bool { return h > a },
		"at_most":   func(h, a int) bool { return h <= a },
		"less_than": func(h, a int) bool { return h < a },
		"equal":     func(h, a int) bool { return h == a },
	}
	files := qachBase()
	for word := range words {
		for _, against := range order {
			id := "c_" + word + "_" + against
			files["abilities/"+id+".json"] = qachCompareAbility(id, "~target.quebec", word, against)
		}
	}
	rs := qachLoad(t, files)
	for word, holds := range words {
		for ai, against := range order {
			for hi, held := range order {
				st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"quebec": held}))
				batch, err := rules.Resolve(rs, st, qachUse("c_"+word+"_"+against, "b"), &qachDice{})
				if err != nil {
					t.Fatalf("%s %s against %s: %v", held, word, against, err)
				}
				_, n := qachDelta(batch, "b")
				if got, want := n == 1, holds(hi, ai); got != want {
					t.Errorf("%s %s %s kept then = %v, want %v", held, word, against, got, want)
				}
			}
		}
	}
}

// VTT-1409
func TestQACHACompareReadsTheCastersAndTheItemsCategory(t *testing.T) {
	files := qachWith(qachBase(),
		"catalogue/e1.json", qachEntry,
		"abilities/mine.json", qachCompareAbility("mine", "~caster.quebec", "less_than", "alpha"),
		"abilities/its.json", strings.Replace(
			qachCompareAbility("its", "~item.uniform", "equal", "delta"),
			`"usage"`, `"item": { "place": "held", "form": "widget" }, "usage"`, 1),
		"abilities/itsnot.json", strings.Replace(
			qachCompareAbility("itsnot", "~item.uniform", "equal", "lima"),
			`"usage"`, `"item": { "place": "held", "form": "widget" }, "usage"`, 1))
	rs := qachLoad(t, files)
	for held, want := range map[string]int{"zulu": 1, "mike": 1, "alpha": 0} {
		st := qachState(t, qachActor("a", map[string]string{"quebec": held}),
			qachActor("b", map[string]string{"quebec": "alpha"}))
		batch, err := rules.Resolve(rs, st, qachUse("mine", "b"), &qachDice{})
		if err != nil {
			t.Fatal(err)
		}
		if _, n := qachDelta(batch, "b"); n != want {
			t.Errorf("a caster holding %s less_than alpha changed %d, want %d", held, n, want)
		}
	}
	for id, want := range map[string]int{"its": 1, "itsnot": 0} {
		st := qachState(t, qachHolder("a", nil), qachActor("b", nil))
		batch, err := rules.Resolve(rs, st, qachItemUse(id, "b"), &qachDice{})
		if err != nil {
			t.Fatal(err)
		}
		if _, n := qachDelta(batch, "b"); n != want {
			t.Errorf("%s over an item holding delta changed %d, want %d", id, n, want)
		}
	}
}

// VTT-1409
func TestQACHACompareOverACategoryOfNoOrderIsEqualAlone(t *testing.T) {
	for _, word := range []string{"at_least", "more_than", "at_most", "less_than"} {
		files := qachWith(qachBase(), "abilities/m.json", qachCompareAbility("m", "~target.romeo", word, "oscar"))
		qachRefused(t, files, "m.json", "romeo")
	}
	rs := qachLoad(t, qachWith(qachBase(), "abilities/m.json", qachCompareAbility("m", "~target.romeo", "equal", "november")))
	for held, want := range map[string]int{"oscar": 0, "november": 1} {
		st := qachState(t, qachActor("a", nil), qachActor("b", map[string]string{"romeo": held}))
		batch, err := rules.Resolve(rs, st, qachUse("m", "b"), &qachDice{})
		if err != nil {
			t.Fatal(err)
		}
		if _, n := qachDelta(batch, "b"); n != want {
			t.Errorf("%s equal november changed %d, want %d", held, n, want)
		}
	}
}

// VTT-1409
func TestQACHACompareOfACategoryWrittenWrongDoesNotLoad(t *testing.T) {
	item := func(s string) string {
		return strings.Replace(s, `"usage"`, `"item": { "place": "held", "form": "widget" }, "usage"`, 1)
	}
	cases := map[string]struct {
		ability string
		word    string
	}{
		"no value of it":            {qachCompareAbility("m", "~target.quebec", "equal", "oscar"), "oscar"},
		"a value of the wrong case": {qachCompareAbility("m", "~target.quebec", "equal", "Zulu"), "Zulu"},
		"a number":                  {qachCompareAbility("m", "~target.quebec", "at_least", "1"), "quebec"},
		"an expression":             {qachCompareAbility("m", "~target.quebec", "equal", "@target.golf"), "quebec"},
		"another category read":     {qachCompareAbility("m", "~target.quebec", "equal", "~caster.quebec"), "quebec"},
		"no property":               {qachCompareAbility("m", "~target.nowhere", "equal", "zulu"), "nowhere"},
		"a number property":         {qachCompareAbility("m", "~target.golf", "equal", "zulu"), "golf"},
		"a number per value":        {qachCompareAbility("m", "~target.sierra", "equal", "zulu"), "sierra"},
		"an item with no item":      {qachCompareAbility("m", "~item.uniform", "equal", "lima"), "item"},
		"a sheet's, off the item":   {item(qachCompareAbility("m", "~item.quebec", "equal", "zulu")), "quebec"},
		"with no scope":             {qachCompareAbility("m", "~quebec", "equal", "zulu"), "quebec"},
		"a word of is not one":      {qachCompareAbility("m", "~target.quebec", "before", "zulu"), "before"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			qachRefused(t, qachWith(qachBase(), "abilities/m.json", c.ability), "m.json", c.word)
		})
	}
}

func qachNamed(id, name string, categories map[string]string) *vttv1.Actor {
	a := qachActor(id, categories)
	a.Name = name
	return a
}

func qachNames(err error, id, name string) bool {
	return strings.Contains(err.Error(), id) || strings.Contains(err.Error(), name)
}

// VTT-1410
func TestQACHAUseReadingACategoryNotHeldIsRefusedAndAppendsNothing(t *testing.T) {
	files := qachWith(qachBase(),
		"abilities/theirs.json", qachCompareAbility("theirs", "~target.quebec", "equal", "zulu"),
		"abilities/mine.json", qachCompareAbility("mine", "~caster.quebec", "equal", "zulu"))
	rs := qachLoad(t, files)
	held := map[string]string{"quebec": "zulu"}
	cases := map[string]struct {
		ability    string
		caster     map[string]string
		targets    []map[string]string
		id, called string
	}{
		"the target holds none":        {"theirs", held, []map[string]string{nil}, "t0", "Tee0"},
		"the target holds another":     {"theirs", held, []map[string]string{{"romeo": "oscar"}}, "t0", "Tee0"},
		"the second target holds none": {"theirs", held, []map[string]string{held, nil}, "t1", "Tee1"},
		"the caster holds none":        {"mine", nil, []map[string]string{held}, "a", "Ay"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			actors := []*vttv1.Actor{qachNamed("a", "Ay", c.caster)}
			var ids []string
			for i, cats := range c.targets {
				id := "t" + string(rune('0'+i))
				actors = append(actors, qachNamed(id, "Tee"+string(rune('0'+i)), cats))
				ids = append(ids, id)
			}
			st := qachState(t, actors...)
			batch, err := rules.Resolve(rs, st, qachUse(c.ability, ids...), &qachDice{})
			if err == nil {
				t.Fatalf("the use went through with %d events", len(batch))
			}
			if len(batch) != 0 {
				t.Errorf("a refused use answered %d events", len(batch))
			}
			if !qachNames(err, c.id, c.called) || !strings.Contains(err.Error(), "quebec") {
				t.Errorf("refusal %q names neither %s nor %s, or not quebec", err, c.id, c.called)
			}
			if c.id != "a" && qachNames(err, "\"a\"", "Ay") {
				t.Errorf("refusal %q names the caster, whose sheet was not the one read", err)
			}
			if rules.Rehearse(rs, st, qachUse(c.ability, ids...), &qachDice{}) == nil {
				t.Error("Rehearse let through the use Resolve refuses")
			}
		})
	}
}

// VTT-1411
func TestQACHAnExpressionReadsANumberPerValueWithAWord(t *testing.T) {
	change := func(by string) string {
		return `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "` + by + `", "on": "target" } ] }`
	}
	cases := map[string]struct {
		by   string
		want int32
	}{
		"the item's for the target's":      {"@item.tango[~target.quebec]", 12},
		"the item's for the caster's":      {"@item.tango[~caster.quebec]", 6},
		"the item's for a word":            {"@item.tango[mike]", 8},
		"the caster's for the target's":    {"@caster.sierra[~target.quebec]", 300},
		"the target's for the caster's":    {"@target.sierra[~caster.quebec]", 4000},
		"the target's for a word":          {"@target.sierra[mike]", 5000},
		"the target's for the item's":      {"@target.victor[~item.uniform]", 80000},
		"the caster's for the item's":      {"@caster.victor[~item.uniform]", 20000},
		"the item's of no order":           {"@item.whiskey[november]", 70},
		"two of them and a plain number":   {"@item.tango[~target.quebec] * @item.hotel + @target.sierra[zulu]", 4048},
		"a dice count of it would be read": {"(@item.tango[zulu]) - @caster.sierra[zulu]", -94},
	}
	files := qachWith(qachBase(), "catalogue/e1.json", qachEntry)
	ids := map[string]string{}
	n := 0
	for name, c := range cases {
		id := "m" + string(rune('a'+n))
		n++
		ids[name] = id
		files["abilities/"+id+".json"] = qachItemAbility(id, change(c.by))
	}
	rs := qachLoad(t, files)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			caster := qachSheet(qachHolder("a", map[string]string{"quebec": "zulu"}),
				[3]int32{100, 200, 300}, [2]int32{10000, 20000})
			target := qachSheet(qachActor("b", map[string]string{"quebec": "alpha"}),
				[3]int32{4000, 5000, 6000}, [2]int32{70000, 80000})
			target.Resources["kilo"] = &vttv1.Resource{Current: 500000, Max: 1000000}
			st := qachState(t, caster, target)
			batch, err := rules.Resolve(rs, st, qachItemUse(ids[name], "b"), &qachDice{})
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := qachDelta(batch, "b"); got != c.want {
				t.Errorf("%s changed kilo by %d, want %d", c.by, got, c.want)
			}
		})
	}
}

// VTT-1411
func TestQACHAReadWithAWordWrittenWrongDoesNotLoad(t *testing.T) {
	cases := map[string]string{
		"per value with no word":           "@item.tango",
		"a sheet's per value with no word": "@target.sierra",
		"a plain number with a word":       "@item.hotel[zulu]",
		"a sheet's number with a word":     "@caster.golf[zulu]",
		"a sheet's number with a read":     "@caster.golf[~target.quebec]",
		"a resource with a word":           "#target.kilo[zulu]",
		"a word that is no value":          "@item.tango[oscar]",
		"a read of another category":       "@item.tango[~target.romeo]",
		"a read of no category":            "@item.tango[~target.golf]",
		"a read of no property":            "@item.tango[~target.nowhere]",
		"a number in the brackets":         "@item.tango[1]",
		"an expression in the brackets":    "@item.tango[@caster.golf]",
		"empty brackets":                   "@item.tango[]",
		"a category read as a number":      "~target.quebec + 1",
		"a category read alone":            "~target.quebec",
		"a category read in a product":     "2 * ~caster.quebec",
		"a sheet's, read off the item":     "@item.sierra[zulu]",
		"a word with no scope":             "@sierra[zulu]",
		"brackets left open":               "@item.tango[zulu",
		"two words":                        "@item.tango[zulu][mike]",
	}
	for name, by := range cases {
		t.Run(name, func(t *testing.T) {
			files := qachWith(qachBase(), "catalogue/e1.json", qachEntry,
				"abilities/m.json", qachItemAbility("m", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "`+by+`", "on": "target" } ] }`))
			qachRefused(t, files, "m.json")
		})
	}
}

// VTT-1410
func TestQACHAUseReadingANumberPerValueNotHeldIsRefused(t *testing.T) {
	files := qachWith(qachBase(), "catalogue/e1.json", qachEntry,
		"abilities/m.json", qachItemAbility("m", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "1", "on": "target" },
      { "effect": "resource_change", "resource": "kilo", "by": "@target.sierra[~caster.quebec]", "on": "target" } ] }`),
		"abilities/entry.json", qachItemAbility("entry", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "@item.tango[zulu]", "on": "target" } ] }`))
	rs := qachLoad(t, files)
	whole := func(a *vttv1.Actor) *vttv1.Actor {
		return qachSheet(a, [3]int32{1, 2, 3}, [2]int32{4, 5})
	}
	zulu := map[string]string{"quebec": "zulu"}
	cases := map[string]struct {
		caster, first, second *vttv1.Actor
		id, called, property  string
	}{
		"the target holds no number per value": {
			qachHolder("a", zulu), qachNamed("b", "Bee", zulu), nil, "b", "Bee", "sierra"},
		"the second target holds none": {
			qachHolder("a", zulu), whole(qachNamed("b", "Bee", zulu)), qachNamed("c", "Sea", zulu), "c", "Sea", "sierra"},
		"the caster holds no category": {
			qachHolder("a", nil), whole(qachNamed("b", "Bee", zulu)), nil, "a", "a", "quebec"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			actors := []*vttv1.Actor{c.caster, c.first}
			ids := []string{"b"}
			if c.second != nil {
				actors = append(actors, c.second)
				ids = append(ids, "c")
			}
			st := qachState(t, actors...)
			batch, err := rules.Resolve(rs, st, qachItemUse("m", ids...), &qachDice{})
			if err == nil {
				t.Fatalf("the use went through with %d events", len(batch))
			}
			if len(batch) != 0 {
				t.Errorf("a refused use answered %d events", len(batch))
			}
			if !qachNames(err, c.id, c.called) || !strings.Contains(err.Error(), c.property) {
				t.Errorf("refusal %q does not name %s and %s", err, c.id, c.property)
			}
		})
	}
	t.Run("a sheet read for what only an entry holds", func(t *testing.T) {
		reads := map[string]string{
			"tango": qachItemAbility("off", `{ "each": "target", "steps": [
      { "effect": "resource_change", "resource": "kilo", "by": "@target.tango[zulu]", "on": "target" } ] }`),
			"uniform": qachCompareAbility("off", "~target.uniform", "equal", "lima"),
		}
		for property, ability := range reads {
			off, err := rules.Load(qachWrite(t, qachWith(qachBase(), "catalogue/e1.json", qachEntry, "abilities/off.json", ability)))
			if err != nil {
				continue
			}
			st := qachState(t, qachHolder("a", zulu), whole(qachNamed("b", "Bee", zulu)))
			use := qachItemUse("off", "b")
			if property == "uniform" {
				use = qachUse("off", "b")
			}
			batch, err := rules.Resolve(off, st, use, &qachDice{})
			if err == nil || len(batch) != 0 {
				t.Fatalf("%s read off a sheet answered %d events, err %v", property, len(batch), err)
			}
			if !qachNames(err, "b", "Bee") || !strings.Contains(err.Error(), property) {
				t.Errorf("refusal %q does not name b and %s", err, property)
			}
		}
	})
	t.Run("an entry that holds no number for the property", func(t *testing.T) {
		bare := qachWith(qachBase(), "catalogue/e1.json",
			`{ "id": "e1", "name": "E1", "description": "d", "form": "widget", "values": { "hotel": 1 } }`,
			"abilities/entry.json", files["abilities/entry.json"])
		rsBare, err := rules.Load(qachWrite(t, bare))
		if err != nil {
			return
		}
		st := qachState(t, qachHolder("a", zulu), qachActor("b", zulu))
		batch, err := rules.Resolve(rsBare, st, qachItemUse("entry", "b"), &qachDice{})
		if err == nil || len(batch) != 0 {
			t.Fatalf("a use reading a number its item lacks answered %d events, err %v", len(batch), err)
		}
		if !strings.Contains(err.Error(), "tango") {
			t.Errorf("refusal %q does not name tango", err)
		}
	})
}

// VTT-1406, VTT-1412
func TestQACHASheetHoldsACategoryAndANumberPerValueOnlyAsDeclared(t *testing.T) {
	rs := qachLoad(t, qachBase())
	per := func(m map[string]int32) *vttv1.PerValue { return &vttv1.PerValue{Numbers: m} }
	whole := map[string]int32{"zulu": 1, "mike": 2, "alpha": 3}
	if f := rs.SheetCategoryFault(
		map[string]string{"quebec": "alpha", "romeo": "oscar"},
		map[string]*vttv1.PerValue{"sierra": per(whole), "victor": per(map[string]int32{"lima": 0, "delta": 0})},
	); f != nil {
		t.Fatalf("a sheet that fits is refused: %+v", f)
	}
	if f := rs.SheetCategoryFault(nil, nil); f != nil {
		t.Fatalf("a sheet holding neither is refused: %+v", f)
	}
	cases := map[string]struct {
		categories       map[string]string
		perValue         map[string]*vttv1.PerValue
		field, key, word string
	}{
		"a key not declared":                {map[string]string{"nowhere": "zulu"}, nil, "categories", "nowhere", ""},
		"a number's key":                    {map[string]string{"golf": "zulu"}, nil, "categories", "golf", ""},
		"a resource's key":                  {map[string]string{"kilo": "zulu"}, nil, "categories", "kilo", ""},
		"a per-value number's key":          {map[string]string{"sierra": "zulu"}, nil, "categories", "sierra", ""},
		"a word that is no value":           {map[string]string{"quebec": "oscar"}, nil, "categories", "quebec", "oscar"},
		"a value's name for its key":        {map[string]string{"quebec": "Zulu"}, nil, "categories", "quebec", "Zulu"},
		"an empty word":                     {map[string]string{"quebec": ""}, nil, "categories", "quebec", ""},
		"a category a form lists":           {map[string]string{"uniform": "lima"}, nil, "categories", "uniform", ""},
		"the first of two by byte order":    {map[string]string{"romeo": "x", "quebec": "y"}, nil, "categories", "quebec", "y"},
		"a category before a number per":    {map[string]string{"romeo": "x"}, map[string]*vttv1.PerValue{"golf": per(whole)}, "categories", "romeo", "x"},
		"per value under no property":       {nil, map[string]*vttv1.PerValue{"nowhere": per(whole)}, "per_value", "nowhere", ""},
		"per value under a plain number":    {nil, map[string]*vttv1.PerValue{"golf": per(whole)}, "per_value", "golf", ""},
		"per value under a category":        {nil, map[string]*vttv1.PerValue{"quebec": per(whole)}, "per_value", "quebec", ""},
		"per value under a resource":        {nil, map[string]*vttv1.PerValue{"kilo": per(whole)}, "per_value", "kilo", ""},
		"per value a form lists":            {nil, map[string]*vttv1.PerValue{"tango": per(whole)}, "per_value", "tango", ""},
		"a word that is no value of it":     {nil, map[string]*vttv1.PerValue{"sierra": per(map[string]int32{"zulu": 1, "mike": 2, "alpha": 3, "oscar": 4})}, "per_value", "sierra", "oscar"},
		"a value with no number":            {nil, map[string]*vttv1.PerValue{"sierra": per(map[string]int32{"zulu": 1, "alpha": 3})}, "per_value", "sierra", "mike"},
		"the last value with no number":     {nil, map[string]*vttv1.PerValue{"sierra": per(map[string]int32{"zulu": 1, "mike": 3})}, "per_value", "sierra", "alpha"},
		"no number at all":                  {nil, map[string]*vttv1.PerValue{"sierra": per(nil)}, "per_value", "sierra", ""},
		"nothing under the key":             {nil, map[string]*vttv1.PerValue{"sierra": nil}, "per_value", "sierra", ""},
		"another category's values":         {nil, map[string]*vttv1.PerValue{"sierra": per(map[string]int32{"lima": 1, "delta": 2})}, "per_value", "sierra", ""},
		"the first of two per-value faults": {nil, map[string]*vttv1.PerValue{"victor": per(whole), "sierra": per(map[string]int32{"zulu": 1, "mike": 2})}, "per_value", "sierra", "alpha"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := rs.SheetCategoryFault(c.categories, c.perValue)
			if f == nil {
				t.Fatal("no fault")
			}
			if f.Field != c.field || f.Key != c.key {
				t.Errorf("fault is of %s %q, want %s %q (%s)", f.Field, f.Key, c.field, c.key, f.Reason)
			}
			if c.word != "" && !strings.Contains(f.Reason, c.word) {
				t.Errorf("reason %q does not name the word %q", f.Reason, c.word)
			}
			if f.Reason == "" {
				t.Error("the fault gives no reason")
			}
		})
	}
	if f := rs.SheetCategoryFault(map[string]string{"uniform": "lima"}, nil); f == nil || f.Form != "widget" {
		t.Errorf("a category a form lists: fault %+v, want one naming the form widget", f)
	}
	if f := rs.SheetCategoryFault(nil, map[string]*vttv1.PerValue{"tango": per(whole)}); f == nil || f.Form != "widget" {
		t.Errorf("a number per value a form lists: fault %+v, want one naming the form widget", f)
	}
}

// VTT-1412
func TestQACHASheetHoldsNoNumberPerValueAsOnePlainNumber(t *testing.T) {
	rs := qachLoad(t, qachBase())
	if f := rs.SheetKeyFault([]string{"golf"}, []string{"kilo"}); f != nil {
		t.Fatalf("a sheet that fits is refused: %+v", f)
	}
	for _, key := range []string{"sierra", "victor"} {
		f := rs.SheetKeyFault([]string{"golf", key}, []string{"kilo"})
		if f == nil || f.Field != "attributes" || f.Key != key {
			t.Errorf("attributes holding %s: fault %+v, want one of attributes %q", key, f, key)
		}
	}
	for _, key := range []string{"quebec", "romeo"} {
		f := rs.SheetKeyFault([]string{key}, nil)
		if f == nil || f.Field != "attributes" || f.Key != key {
			t.Errorf("attributes holding the category %s: fault %+v, want one", key, f)
		}
		f = rs.SheetKeyFault(nil, []string{key})
		if f == nil || f.Field != "resources" || f.Key != key {
			t.Errorf("resources holding the category %s: fault %+v, want one", key, f)
		}
	}
}
