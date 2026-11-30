package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qamsRuleset is the one ruleset every test here varies by a single field.
type qamsRuleset struct {
	uniform    []string
	defaultMax string
	when       string
	roll       string
	vs         string
	delta      string
	kx         string
	ky         string
	spare      string
	item       bool
}

func qamsBase() qamsRuleset {
	return qamsRuleset{
		uniform:    []string{"@alfa"},
		defaultMax: "@alfa",
		when:       "max(0, 1 - #tango)",
		roll:       "1d20 + @caster.alfa + {kx}",
		vs:         "@target.bravo",
		delta:      "0 - {ky}",
		kx:         "0",
		ky:         "1d4",
	}
}

type qamsObj = map[string]any

func qamsWords(key, kind string) qamsObj {
	return qamsObj{"key": key, "type": kind, "name": "N " + key,
		"description": "D " + key}
}

func (q qamsRuleset) manifest() qamsObj {
	tango := qamsWords("tango", "resource")
	if q.defaultMax != "" {
		tango["default_max_expr"] = q.defaultMax
	}
	tango["thresholds"] = []qamsObj{{"when": q.when,
		"apply_condition": "hotel", "remove_when_false": true}}
	uniform := qamsWords("uniform", "derived")
	parts := []qamsObj{}
	for i, e := range q.uniform {
		parts = append(parts, qamsObj{"name": "part " + string(rune('a'+i)),
			"expression": e})
	}
	uniform["parts"] = parts
	victor := qamsWords("victor", "derived")
	victor["parts"] = []qamsObj{{"name": "only", "expression": "@bravo"}}
	place := func(key string, forms ...string) qamsObj {
		p := qamsObj{"key": key, "name": "N " + key, "description": "D " + key}
		if len(forms) == 0 {
			p["abilities"] = true
		} else {
			p["forms"] = forms
		}
		return p
	}
	form := func(key, lists string) qamsObj {
		return qamsObj{"key": key, "name": "N " + key,
			"description": "D " + key, "properties": []string{lists}}
	}
	return qamsObj{
		"id": "qams", "name": "QAMS", "format_version": "3", "version": "1",
		"properties": []qamsObj{
			qamsWords("alfa", "number"), qamsWords("bravo", "number"),
			qamsWords("quebec", "number"), qamsWords("papa", "number"),
			tango, qamsWords("xray", "resource"), uniform, victor,
		},
		"forms": []qamsObj{form("zulu", "quebec"), form("yankee", "papa")},
		"places": []qamsObj{
			place("mike", "zulu"), place("oscar", "yankee"),
			place("kilo", "zulu", "yankee"), place("november"),
		},
	}
}

func (q qamsRuleset) files() map[string]any {
	resultParams := []qamsObj{{"name": "ky", "kind": "expr"}}
	resultBind := qamsObj{"ky": q.ky}
	if q.spare != "" {
		resultParams = append(resultParams,
			qamsObj{"name": "kz", "kind": "expr"})
		resultBind["kz"] = q.spare
	}
	golf := qamsObj{
		"id": "golf", "name": "Golf", "usage": "at_will",
		"compose": []qamsObj{
			{"atom": "qa-aim", "bind": qamsObj{}},
			{"atom": "qa-contest", "bind": qamsObj{"kx": q.kx}},
			{"atom": "qa-result", "bind": resultBind},
		},
	}
	if q.item {
		golf["item"] = qamsObj{"place": "mike", "form": "zulu"}
	}
	entry := func(id, form, key string) qamsObj {
		return qamsObj{"id": id, "name": "N " + id, "description": "D " + id,
			"form": form, "values": qamsObj{key: 2}}
	}
	return map[string]any{
		"ruleset.json": q.manifest(),
		"conditions/hotel.json": qamsObj{"id": "hotel", "name": "Hotel",
			"description": "D hotel"},
		"atoms/qa-aim.json": qamsObj{
			"id": "qa-aim", "provides": []string{"lima"},
			"contributes": []qamsObj{{"kind": "targeting", "range": 1,
				"max_targets": 1}},
		},
		"atoms/qa-contest.json": qamsObj{
			"id":       "qa-contest",
			"params":   []qamsObj{{"name": "kx", "kind": "expr"}},
			"provides": []string{"sierra"}, "consumes": []string{"lima"},
			"contributes": []qamsObj{{"kind": "resolution", "key": "sierra",
				"roll": q.roll, "vs": q.vs,
				"branches": []string{"over", "under"}}},
		},
		"atoms/qa-result.json": qamsObj{
			"id": "qa-result", "params": resultParams,
			"consumes": []string{"sierra"},
			"contributes": []qamsObj{{"kind": "outcome", "key": "sierra",
				"branch": "over", "effects": []qamsObj{{"resource_change": qamsObj{
					"resource": "tango", "delta_expr": q.delta}}}}},
		},
		"abilities/golf.json":    golf,
		"catalogue/echo.json":    entry("echo", "zulu", "quebec"),
		"catalogue/foxtrot.json": entry("foxtrot", "yankee", "papa"),
	}
}

func (q qamsRuleset) load(t *testing.T) (*rules.Ruleset, string) {
	t.Helper()
	dir := t.TempDir()
	for name, doc := range q.files() {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	guide := filepath.Join(dir, "guide.md")
	if err := os.WriteFile(guide, []byte("guide\n"), 0o600); err != nil {
		t.Fatalf("write guide: %v", err)
	}
	rs, err := rules.Load(dir)
	if err != nil {
		return nil, strings.ReplaceAll(err.Error(), dir, "")
	}
	return rs, ""
}

func (q qamsRuleset) mustLoad(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, msg := q.load(t)
	if rs == nil {
		t.Fatalf("ruleset that must load was refused: %s", msg)
	}
	return rs
}

// qamsRefused fails unless good loads and bad is refused naming every name.
func qamsRefused(t *testing.T, good, bad qamsRuleset, names ...string) {
	t.Helper()
	good.mustLoad(t)
	rs, msg := bad.load(t)
	if rs != nil {
		t.Fatalf("faulty ruleset loaded")
	}
	for _, name := range names {
		if !strings.Contains(msg, name) {
			t.Errorf("refusal does not name %q: %s", name, msg)
		}
	}
}

func qamsParse(t *testing.T, src string) *rules.Expr {
	t.Helper()
	e, err := rules.Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return e
}

func qamsProperty(t *testing.T, rs *rules.Ruleset, key string) *rules.Property {
	t.Helper()
	p := rs.Property(key)
	if p == nil {
		t.Fatalf("loaded ruleset holds no property %q", key)
	}
	return p
}

// VTT-1173
func TestQAMSParseReadsAMaximumBareAndScoped(t *testing.T) {
	cases := []struct {
		src  string
		want rules.ScopedRef
	}{
		{"^tango", rules.ScopedRef{Sigil: '^', Scope: rules.ScopeNone,
			Name: "tango"}},
		{"^caster.tango", rules.ScopedRef{Sigil: '^',
			Scope: rules.ScopeCaster, Name: "tango"}},
		{"^target.tango", rules.ScopedRef{Sigil: '^',
			Scope: rules.ScopeTarget, Name: "tango"}},
	}
	for _, c := range cases {
		e := qamsParse(t, c.src)
		if got := e.ScopedRefs(); !slices.Equal(got,
			[]rules.ScopedRef{c.want}) {
			t.Errorf("%q: ScopedRefs = %v, want [%v]", c.src, got, c.want)
		}
		if got := e.MaxRefs(); !slices.Equal(got, []string{"tango"}) {
			t.Errorf("%q: MaxRefs = %v, want [tango]", c.src, got)
		}
	}
}

// VTT-1173
func TestQAMSParseTellsAMaximumFromACurrentValue(t *testing.T) {
	e := qamsParse(t, "#alfa + ^bravo")
	if got := e.MaxRefs(); !slices.Equal(got, []string{"bravo"}) {
		t.Errorf("MaxRefs = %v, want [bravo]", got)
	}
	if _, got := e.Refs(); !slices.Equal(got, []string{"alfa"}) {
		t.Errorf("Refs resources = %v, want [alfa]", got)
	}
	want := []rules.ScopedRef{
		{Sigil: '#', Scope: rules.ScopeNone, Name: "alfa"},
		{Sigil: '^', Scope: rules.ScopeNone, Name: "bravo"},
	}
	if got := e.ScopedRefs(); !slices.Equal(got, want) {
		t.Errorf("ScopedRefs = %v, want %v", got, want)
	}
}

// VTT-1173
func TestQAMSParseTellsBothReadsOfOneResourceApart(t *testing.T) {
	e := qamsParse(t, "#target.tango - ^target.tango")
	want := []rules.ScopedRef{
		{Sigil: '#', Scope: rules.ScopeTarget, Name: "tango"},
		{Sigil: '^', Scope: rules.ScopeTarget, Name: "tango"},
	}
	if got := e.ScopedRefs(); !slices.Equal(got, want) {
		t.Errorf("ScopedRefs = %v, want %v", got, want)
	}
	only := qamsParse(t, "#target.tango - #target.tango")
	if got := only.MaxRefs(); len(got) != 0 {
		t.Errorf("an expression with no maximum answers MaxRefs %v", got)
	}
}

// A maximum with no key, a number for a key or an unknown scope is no expression.
func TestQAMSParseRefusesAMalformedMaximum(t *testing.T) {
	for _, src := range []string{"^", "^ + 1", "^1", "^caster.",
		"^sierra.tango", "^^tango"} {
		if _, err := rules.Parse(src); err == nil {
			t.Errorf("Parse(%q) accepted", src)
		}
	}
}

// VTT-1209
func TestQAMSParseReadsASum(t *testing.T) {
	cases := []struct {
		src  string
		want []rules.SumRef
	}{
		{"sum(mike, quebec)", []rules.SumRef{{Place: "mike", Key: "quebec"}}},
		{"sum(mike,quebec) + @alfa",
			[]rules.SumRef{{Place: "mike", Key: "quebec"}}},
		{"max(sum(oscar, papa), 2) + sum(mike, quebec)", []rules.SumRef{
			{Place: "oscar", Key: "papa"}, {Place: "mike", Key: "quebec"}}},
		{"@alfa + 2", nil},
	}
	for _, c := range cases {
		e := qamsParse(t, c.src)
		if got := e.Sums(); !slices.Equal(got, c.want) {
			t.Errorf("%q: Sums = %v, want %v", c.src, got, c.want)
		}
	}
}

// VTT-1209
func TestQAMSParseRefusesASumOverExpressions(t *testing.T) {
	qamsParse(t, "sum(mike, quebec)")
	for _, src := range []string{"sum(1, 2)", "sum(@alfa, quebec)",
		"sum(mike, @quebec)", "sum(mike, 2)", "sum(mike)", "sum()",
		"sum(mike, quebec, papa)", "sum(mike quebec)", "sum mike, quebec",
		"sum(mike, quebec", "sum(mike + 1, quebec)"} {
		if _, err := rules.Parse(src); err == nil {
			t.Errorf("Parse(%q) accepted", src)
		}
	}
}

// VTT-1173
func TestQAMSAPartReadsAMaximum(t *testing.T) {
	q := qamsBase()
	q.uniform = []string{"^tango + #tango", "^xray"}
	rs := q.mustLoad(t)
	parts := qamsProperty(t, rs, "uniform").Parts
	if len(parts) != 2 {
		t.Fatalf("uniform holds %d parts, want 2", len(parts))
	}
	if got := parts[0].Expression.MaxRefs(); !slices.Equal(got,
		[]string{"tango"}) {
		t.Errorf("first part MaxRefs = %v, want [tango]", got)
	}
	if got := parts[1].Expression.MaxRefs(); !slices.Equal(got,
		[]string{"xray"}) {
		t.Errorf("second part MaxRefs = %v, want [xray]", got)
	}
	bad := qamsBase()
	bad.uniform = []string{"^tango + #tango", "^alfa"}
	if rs, _ := bad.load(t); rs != nil {
		t.Errorf("a part reading a number's maximum loaded")
	}
}

// VTT-1173
func TestQAMSAThresholdReadsAMaximum(t *testing.T) {
	for _, when := range []string{"max(0, ^tango - #tango * 2)", "^xray"} {
		q := qamsBase()
		q.when = when
		rs := q.mustLoad(t)
		res := qamsProperty(t, rs, "tango").Resource
		if res == nil || len(res.Thresholds) != 1 {
			t.Fatalf("%q: tango holds no single threshold", when)
		}
		if got := res.Thresholds[0].When.MaxRefs(); len(got) != 1 {
			t.Errorf("%q: when MaxRefs = %v, want one key", when, got)
		}
	}
}

// VTT-1173
func TestQAMSATwoActorExpressionReadsAScopedMaximum(t *testing.T) {
	q := qamsBase()
	q.roll = "1d20 + ^caster.tango + {kx}"
	q.vs = "^target.tango"
	q.delta = "0 - ^caster.xray - {ky}"
	q.kx = "^target.xray"
	q.ky = "^caster.tango"
	rs := q.mustLoad(t)
	golf := rs.Compiled["golf"]
	if golf == nil || golf.Resolution == nil {
		t.Fatalf("golf compiled to no resolution")
	}
	caster := rules.ScopedRef{Sigil: '^', Scope: rules.ScopeCaster,
		Name: "tango"}
	target := rules.ScopedRef{Sigil: '^', Scope: rules.ScopeTarget,
		Name: "tango"}
	bound := rules.ScopedRef{Sigil: '^', Scope: rules.ScopeTarget,
		Name: "xray"}
	roll := golf.Resolution.Roll.ScopedRefs()
	if !slices.Contains(roll, caster) || !slices.Contains(roll, bound) {
		t.Errorf("roll ScopedRefs = %v, want %v and %v", roll, caster, bound)
	}
	if got := golf.Resolution.Vs.ScopedRefs(); !slices.Equal(got,
		[]rules.ScopedRef{target}) {
		t.Errorf("vs ScopedRefs = %v, want [%v]", got, target)
	}
	outs := golf.BranchOutcomes[0]
	if len(outs) != 1 || outs[0].ResourceChange == nil {
		t.Fatalf("golf's first branch holds no single resource change")
	}
	delta := outs[0].ResourceChange.DeltaExpr.MaxRefs()
	if !slices.Equal(delta, []string{"xray", "tango"}) {
		t.Errorf("delta MaxRefs = %v, want [xray tango]", delta)
	}
}

// A bare maximum is refused in a two-actor position, as a bare '#' is.
func TestQAMSATwoActorExpressionRefusesABareMaximum(t *testing.T) {
	cases := map[string]func(q *qamsRuleset, ref string){
		"roll":  func(q *qamsRuleset, r string) { q.roll = "1d20 + " + r },
		"vs":    func(q *qamsRuleset, r string) { q.vs = r },
		"delta": func(q *qamsRuleset, r string) { q.delta = "0 - " + r },
		"bind":  func(q *qamsRuleset, r string) { q.kx = r },
	}
	for name, set := range cases {
		good, bad := qamsBase(), qamsBase()
		set(&good, "^caster.tango")
		set(&bad, "^tango")
		t.Run(name, func(t *testing.T) { qamsRefused(t, good, bad) })
	}
}

// A scoped maximum is refused in a single-actor position, as a scoped '#' is.
func TestQAMSASingleActorExpressionRefusesAScopedMaximum(t *testing.T) {
	for _, ref := range []string{"^caster.tango", "^target.tango"} {
		good, bad := qamsBase(), qamsBase()
		good.uniform = []string{"^tango"}
		bad.uniform = []string{ref}
		t.Run("part "+ref, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json")
		})
		good, bad = qamsBase(), qamsBase()
		good.when = "^tango"
		bad.when = ref
		t.Run("when "+ref, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json", "when")
		})
	}
}

// VTT-1199
func TestQAMSAPartRefusesAReadOfTheWrongType(t *testing.T) {
	cases := []struct{ good, bad, names string }{
		{"@alfa", "@nokey", "nokey"},
		{"#tango", "#nokey", "nokey"},
		{"^tango", "^nokey", "nokey"},
		{"@alfa", "@tango", "tango"},
		{"#tango", "#alfa", "alfa"},
		{"^tango", "^alfa", "alfa"},
		{"@victor", "#victor", "victor"},
		{"@victor", "^victor", "victor"},
		{"@alfa + ^tango", "@alfa + ^bravo", "bravo"},
	}
	for _, c := range cases {
		good, bad := qamsBase(), qamsBase()
		good.uniform = []string{"@bravo", c.good}
		bad.uniform = []string{"@bravo", c.bad}
		t.Run(c.bad, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json", c.names)
		})
	}
}

// VTT-1210
func TestQAMSAThresholdRefusesAMaximumOfNoResource(t *testing.T) {
	for _, key := range []string{"nokey", "alfa", "uniform"} {
		good, bad := qamsBase(), qamsBase()
		good.when = "max(0, ^xray - 1)"
		bad.when = "max(0, ^" + key + " - 1)"
		t.Run(key, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json", key)
		})
	}
}

// VTT-1210
func TestQAMSAnAbilityRefusesAMaximumOfNoResource(t *testing.T) {
	sets := map[string]func(q *qamsRuleset, ref string){
		"roll":  func(q *qamsRuleset, r string) { q.roll = "1d20 + " + r },
		"vs":    func(q *qamsRuleset, r string) { q.vs = r },
		"delta": func(q *qamsRuleset, r string) { q.delta = "0 - " + r },
		"bind":  func(q *qamsRuleset, r string) { q.ky = r },
	}
	for field, set := range sets {
		for _, key := range []string{"nokey", "alfa", "uniform"} {
			good, bad := qamsBase(), qamsBase()
			set(&good, "^target.xray")
			set(&bad, "^target."+key)
			t.Run(field+" "+key, func(t *testing.T) {
				qamsRefused(t, good, bad, "golf.json", key)
			})
		}
	}
}

// VTT-1174
func TestQAMSADefaultMaximumRefusesAMaximumAndADerivedProperty(t *testing.T) {
	cases := []struct{ good, bad string }{
		{"#xray", "^xray"},
		{"#xray + @alfa", "^xray + @alfa"},
		{"@alfa", "^tango"},
		{"@alfa", "@uniform"},
		{"@alfa + @bravo", "@alfa + @victor"},
		{"max(@alfa, 1)", "max(@uniform, 1)"},
	}
	for _, c := range cases {
		good, bad := qamsBase(), qamsBase()
		good.defaultMax = c.good
		bad.defaultMax = c.bad
		t.Run(c.bad, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json", "default_max_expr")
		})
	}
}

// VTT-1200
func TestQAMSAnAbilityRefusesAMaximumOfItsItem(t *testing.T) {
	sets := map[string]func(q *qamsRuleset, ref string){
		"roll":       func(q *qamsRuleset, r string) { q.roll = "1d20 + " + r },
		"vs":         func(q *qamsRuleset, r string) { q.vs = r },
		"delta_expr": func(q *qamsRuleset, r string) { q.delta = "0 - " + r },
	}
	for field, set := range sets {
		good, bad := qamsBase(), qamsBase()
		good.item, bad.item = true, true
		set(&good, "@item.quebec")
		set(&bad, "^item.quebec")
		t.Run(field, func(t *testing.T) {
			qamsRefused(t, good, bad, "golf.json", `field "`, field)
		})
	}
	binds := map[string]func(q *qamsRuleset, ref string){
		"kx": func(q *qamsRuleset, r string) { q.kx = r },
		"ky": func(q *qamsRuleset, r string) { q.ky = r },
	}
	for param, set := range binds {
		good, bad := qamsBase(), qamsBase()
		good.item, bad.item = true, true
		set(&good, "@item.quebec")
		set(&bad, "^item.quebec")
		t.Run("bind "+param, func(t *testing.T) {
			qamsRefused(t, good, bad, "golf.json", `field "`)
		})
	}
}

// VTT-1200
func TestQAMSAnAbilityWithNoItemRefusesAMaximumOfAnItem(t *testing.T) {
	good, bad := qamsBase(), qamsBase()
	good.vs = "^target.tango"
	bad.vs = "^item.tango"
	qamsRefused(t, good, bad, "golf.json", `field "`, "vs")
}

// VTT-1177
func TestQAMSAPartSumsANumberAFormOfThePlaceLists(t *testing.T) {
	cases := []struct {
		src  string
		want rules.SumRef
	}{
		{"sum(mike, quebec)", rules.SumRef{Place: "mike", Key: "quebec"}},
		{"sum(oscar, papa)", rules.SumRef{Place: "oscar", Key: "papa"}},
		{"sum(kilo, quebec)", rules.SumRef{Place: "kilo", Key: "quebec"}},
		{"sum(kilo, papa)", rules.SumRef{Place: "kilo", Key: "papa"}},
	}
	for _, c := range cases {
		q := qamsBase()
		q.uniform = []string{"@alfa", c.src + " + ^tango"}
		rs := q.mustLoad(t)
		parts := qamsProperty(t, rs, "uniform").Parts
		if len(parts) != 2 {
			t.Fatalf("%s: uniform holds %d parts, want 2", c.src, len(parts))
		}
		if got := parts[1].Expression.Sums(); !slices.Equal(got,
			[]rules.SumRef{c.want}) {
			t.Errorf("%s: Sums = %v, want [%v]", c.src, got, c.want)
		}
	}
}

// VTT-1177
func TestQAMSAPartRefusesASumThatFitsNoPlace(t *testing.T) {
	cases := []struct{ good, bad, names string }{
		{"sum(mike, quebec)", "sum(lima, quebec)", "lima"},
		{"sum(mike, quebec)", "sum(zulu, quebec)", "zulu"},
		{"sum(mike, quebec)", "sum(november, quebec)", "november"},
		{"sum(oscar, papa)", "sum(november, papa)", "november"},
		{"sum(mike, quebec)", "sum(mike, papa)", "papa"},
		{"sum(oscar, papa)", "sum(oscar, quebec)", "quebec"},
		{"sum(mike, quebec)", "sum(mike, alfa)", "alfa"},
		{"sum(mike, quebec)", "sum(mike, tango)", "tango"},
		{"sum(mike, quebec)", "sum(mike, victor)", "victor"},
		{"sum(mike, quebec)", "sum(mike, nokey)", "nokey"},
		{"sum(mike, quebec) + sum(oscar, papa)",
			"sum(mike, quebec) + sum(oscar, bravo)", "bravo"},
	}
	for _, c := range cases {
		good, bad := qamsBase(), qamsBase()
		good.uniform = []string{"@alfa", c.good}
		bad.uniform = []string{"@alfa", c.bad}
		t.Run(c.bad, func(t *testing.T) {
			qamsRefused(t, good, bad, "ruleset.json", c.names)
		})
	}
}

// VTT-1178
func TestQAMSOnlyAPartHoldsASum(t *testing.T) {
	const sum = "sum(mike, quebec)"
	part := qamsBase()
	part.uniform = []string{sum}
	part.mustLoad(t)
	cases := []struct {
		name  string
		file  string
		field string
		set   func(q *qamsRuleset, expr string)
	}{
		{"default_max_expr", "ruleset.json", "default_max_expr",
			func(q *qamsRuleset, e string) { q.defaultMax = e }},
		{"when", "ruleset.json", "when",
			func(q *qamsRuleset, e string) { q.when = e }},
		{"bind into roll", "", "",
			func(q *qamsRuleset, e string) { q.kx = e }},
		{"bind into delta_expr", "", "",
			func(q *qamsRuleset, e string) { q.ky = e }},
		{"roll", "", "",
			func(q *qamsRuleset, e string) { q.roll = "1d20 + " + e }},
		{"vs", "", "",
			func(q *qamsRuleset, e string) { q.vs = e }},
		{"delta_expr", "", "",
			func(q *qamsRuleset, e string) { q.delta = "0 - (" + e + ")" }},
	}
	for _, c := range cases {
		good, bad := qamsBase(), qamsBase()
		c.set(&good, "2")
		c.set(&bad, sum)
		t.Run(c.name, func(t *testing.T) {
			if c.file == "" {
				qamsRefused(t, good, bad)
				return
			}
			qamsRefused(t, good, bad, c.file, c.field)
		})
	}
}

// VTT-1178
func TestQAMSABindingNoTemplateReadsHoldsNoSum(t *testing.T) {
	good, bad := qamsBase(), qamsBase()
	good.spare = "2"
	bad.spare = "sum(mike, quebec)"
	qamsRefused(t, good, bad)
}

// Every committed ruleset still loads.
func TestQAMSCommittedRulesetsStillLoad(t *testing.T) {
	for _, dir := range []string{"../../rulesets/tavern-brawl",
		"../../rulesets/dnd45e-minimal", "testdata/valid-v2"} {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Errorf("Load(%s): %v", dir, err)
			continue
		}
		if len(rs.Properties) == 0 || len(rs.Compiled) == 0 {
			t.Errorf("Load(%s) answered an empty ruleset", dir)
		}
	}
}
