package rules_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qadpAlfa   = `{"key":"alfa","type":"number","name":"N","description":"D"}`
	qadpBravo  = `{"key":"bravo","type":"number","name":"N","description":"D"}`
	qadpQuebec = `{"key":"quebec","type":"number","name":"N","description":"D"}`
	qadpTango  = `{"key":"tango","type":"resource","name":"N","description":"D"}`
	qadpVictor = `{"key":"victor","type":"derived","name":"N","description":"D",` +
		`"parts":[{"name":"Kilo","expression":"1"}]}`
	qadpFormListsQuebec = `[{"key":"zulu","name":"N","description":"D",` +
		`"properties":["quebec"]}]`
	qadpFormListsNone = `[{"key":"zulu","name":"N","description":"D"}]`
)

var qadpFieldRE = regexp.MustCompile(`field "([^"]*)"`)

type qadpNoRoll struct{}

func (qadpNoRoll) Roll(int, int) ([]int, int) { return nil, 0 }

// qadpProp writes one property; tail is raw JSON members, each led by a comma.
func qadpProp(key, typ, tail string) string {
	return `{"key":"` + key + `","type":"` + typ +
		`","name":"N","description":"D"` + tail + `}`
}

// qadpParts writes a parts member from name, expression pairs.
func qadpParts(pairs ...string) string {
	var items []string
	for i := 0; i+1 < len(pairs); i += 2 {
		n, _ := json.Marshal(pairs[i])
		e, _ := json.Marshal(pairs[i+1])
		items = append(items, `{"name":`+string(n)+`,"expression":`+string(e)+`}`)
	}
	return `,"parts":[` + strings.Join(items, ",") + `]`
}

func qadpManifest(forms string, props ...string) string {
	return `{"id":"qadp","name":"QADP","format_version":"6","version":"1",` +
		`"properties":[` + strings.Join(props, ",") + `],"forms":` + forms + `}`
}

// qadpUniform is the usual ruleset, its derived property uniform ending in tail.
func qadpUniform(tail string) string {
	return qadpManifest(qadpFormListsQuebec, qadpAlfa, qadpBravo, qadpQuebec,
		qadpTango, qadpProp("uniform", "derived", tail), qadpVictor)
}

func qadpLoad(t *testing.T, manifest string) (*rules.Ruleset, error) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"ruleset.json":         manifest,
		"guide.md":             "guide\n",
		"conditions/kilo.json": `{"id":"kilo","name":"N","description":"D"}`,
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return rules.Load(dir)
}

type qadpCase struct {
	name      string
	good, bad string
	field     []string
	names     []string
}

// qadpRefuses holds that good loads and bad is refused naming what c lists.
func qadpRefuses(t *testing.T, cases []qadpCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := qadpLoad(t, c.good); err != nil {
				t.Fatalf("the control did not load: %v", err)
			}
			_, err := qadpLoad(t, c.bad)
			if err == nil {
				t.Fatal("loaded; want a refusal")
			}
			full := err.Error()
			at := strings.LastIndex(full, "ruleset.json")
			if at < 0 {
				t.Fatalf("refusal does not name ruleset.json: %s", full)
			}
			msg := full[at:]
			t.Logf("refusal: %s", msg)
			m := qadpFieldRE.FindStringSubmatch(msg)
			if m == nil {
				t.Fatalf("refusal names no field: %s", msg)
			}
			for _, want := range c.field {
				if !strings.Contains(m[1], want) {
					t.Errorf("field %q does not hold %q", m[1], want)
				}
			}
			for _, want := range c.names {
				if !strings.Contains(msg, want) {
					t.Errorf("refusal does not name %q: %s", want, msg)
				}
			}
		})
	}
}

// VTT-1166
func TestQADPPartsKeepWrittenOrderNameAndExpression(t *testing.T) {
	written := []string{
		"Mike", "@bravo + 1",
		"Alfa", "2",
		"Zulu", "#tango",
		"Kilo", "@victor * 3",
	}
	rs, err := qadpLoad(t, qadpUniform(qadpParts(written...)))
	if err != nil {
		t.Fatal(err)
	}
	p := rs.Property("uniform")
	if p == nil {
		t.Fatal("no property uniform")
	}
	if p.Type != "derived" {
		t.Errorf("type %q, want derived", p.Type)
	}
	if len(p.Parts) != 4 {
		t.Fatalf("%d parts, want 4", len(p.Parts))
	}
	attrs := map[string]int{"bravo": 4, "victor": 5}
	resources := map[string]int{"tango": 7}
	values := []int{5, 2, 7, 15}
	for i, part := range p.Parts {
		name, src := written[2*i], written[2*i+1]
		if part.Name != name {
			t.Errorf("part %d name %q, want %q", i, part.Name, name)
		}
		if part.ExpressionSrc != src {
			t.Errorf("part %d source %q, want %q", i, part.ExpressionSrc, src)
		}
		if part.Expression == nil {
			t.Errorf("part %d has no parsed expression", i)
			continue
		}
		got, err := rules.Eval(part.Expression, rules.EvalContext{Attrs: attrs, Resources: resources}, qadpNoRoll{})
		if err != nil || got != values[i] {
			t.Errorf("part %d evaluates to %d, %v; want %d", i, got, err, values[i])
		}
	}
}

// VTT-1166
func TestQADPPartsFollowTheManifestWhenItIsRewritten(t *testing.T) {
	orders := [][]string{
		{"Mike", "@bravo", "Alfa", "2", "Zulu", "#tango"},
		{"Zulu", "#tango", "Alfa", "2", "Mike", "@bravo"},
		{"Alfa", "2", "Zulu", "#tango", "Mike", "@bravo"},
	}
	for _, written := range orders {
		rs, err := qadpLoad(t, qadpUniform(qadpParts(written...)))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, part := range rs.Property("uniform").Parts {
			got = append(got, part.Name, part.ExpressionSrc)
		}
		if strings.Join(got, "|") != strings.Join(written, "|") {
			t.Errorf("parts %v, want %v", got, written)
		}
	}
}

// VTT-1166
func TestQADPDerivedPropertyStandsInDeclaredOrder(t *testing.T) {
	rs, err := qadpLoad(t, qadpUniform(qadpParts("Lima", "@alfa")))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alfa", "bravo", "quebec", "tango", "uniform", "victor"}
	if len(rs.Properties) != len(want) {
		t.Fatalf("%d properties, want %d", len(rs.Properties), len(want))
	}
	for i, key := range want {
		if rs.Properties[i].Key != key {
			t.Errorf("property %d is %q, want %q", i, rs.Properties[i].Key, key)
		}
	}
	if got := rs.Properties[5].Parts; len(got) != 1 || got[0].Name != "Kilo" {
		t.Errorf("victor's parts are %+v, want the one part Kilo", got)
	}
}

// VTT-1166
func TestQADPPartReadsADerivedPropertyDeclaredBeforeOrAfter(t *testing.T) {
	after := qadpUniform(qadpParts("Lima", "@victor"))
	before := qadpManifest(qadpFormListsQuebec, qadpAlfa, qadpQuebec, qadpVictor,
		qadpProp("uniform", "derived", qadpParts("Lima", "@victor")))
	for name, manifest := range map[string]string{"after": after, "before": before} {
		rs, err := qadpLoad(t, manifest)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		p := rs.Property("uniform")
		if p == nil || len(p.Parts) != 1 || p.Parts[0].ExpressionSrc != "@victor" {
			t.Errorf("%s: uniform is %+v", name, p)
		}
	}
}

// VTT-1168
func TestQADPTwoDerivedPropertiesMayShareAPartName(t *testing.T) {
	rs, err := qadpLoad(t, qadpUniform(qadpParts("Kilo", "@alfa", "Lima", "2")))
	if err != nil {
		t.Fatal(err)
	}
	if got := rs.Property("uniform").Parts[0].Name; got != "Kilo" {
		t.Errorf("uniform's first part is %q, want Kilo", got)
	}
	if got := rs.Property("victor").Parts[0].Name; got != "Kilo" {
		t.Errorf("victor's first part is %q, want Kilo", got)
	}
}

// VTT-1167
func TestQADPPartsOnANumberOrAResourceAreRefused(t *testing.T) {
	number := func(tail string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa, qadpTango,
			qadpProp("sierra", "number", tail))
	}
	resource := func(tail string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa, qadpTango,
			qadpProp("sierra", "resource", tail))
	}
	field, names := []string{"parts"}, []string{"sierra"}
	qadpRefuses(t, []qadpCase{
		{"a number with a part", number(""),
			number(qadpParts("Lima", "@alfa")), field, names},
		{"a number with an empty list", number(""),
			number(`,"parts":[]`), field, names},
		{"a resource with a part", resource(""),
			resource(qadpParts("Lima", "@alfa")), field, names},
		{"a resource with an empty list", resource(""),
			resource(`,"parts":[]`), field, names},
	})
}

// VTT-1168
func TestQADPDerivedPropertyWithNoPartIsRefused(t *testing.T) {
	good := qadpUniform(qadpParts("Lima", "@alfa"))
	field, names := []string{"parts"}, []string{"uniform"}
	qadpRefuses(t, []qadpCase{
		{"parts absent", good, qadpUniform(""), field, names},
		{"parts empty", good, qadpUniform(`,"parts":[]`), field, names},
		{"parts null", good, qadpUniform(`,"parts":null`), field, names},
	})
}

// VTT-1168
func TestQADPPartWithAnEmptyNameIsRefused(t *testing.T) {
	good := qadpUniform(qadpParts("Lima", "@alfa", "Mike", "2"))
	field, names := []string{"parts", "name"}, []string{"uniform"}
	qadpRefuses(t, []qadpCase{
		{"empty name", good,
			qadpUniform(qadpParts("Lima", "@alfa", "", "2")), field, names},
		{"name absent", good, qadpUniform(`,"parts":[` +
			`{"name":"Lima","expression":"@alfa"},{"expression":"2"}]`),
			field, names},
	})
}

// VTT-1168
func TestQADPTwoPartsOfOneNameAreRefused(t *testing.T) {
	good := qadpUniform(qadpParts("Lima", "@alfa", "Mike", "2", "Papa", "3"))
	bad := qadpUniform(qadpParts("Lima", "@alfa", "Mike", "2", "Lima", "3"))
	qadpRefuses(t, []qadpCase{
		{"the third repeats the first", good, bad,
			[]string{"parts"}, []string{"uniform", "Lima"}},
	})
}

// qadpExprCases holds that the expression bad is refused where good loads.
func qadpExprCases(t *testing.T, pairs [][2]string, names ...string) {
	t.Helper()
	var cases []qadpCase
	for _, p := range pairs {
		cases = append(cases, qadpCase{
			name:  p[1],
			good:  qadpUniform(qadpParts("Lima", "2", "Mike", p[0])),
			bad:   qadpUniform(qadpParts("Lima", "2", "Mike", p[1])),
			field: []string{"parts", "expression"},
			names: names,
		})
	}
	qadpRefuses(t, cases)
}

// VTT-1169
func TestQADPPartHoldingDiceIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"1 + 6", "1d6"},
		{"@alfa + 2 * 8", "@alfa + 2d8"},
		{"(@alfa) * 4", "(@alfa)d4"},
		{"max(1, 4)", "max(1, 1d4)"},
	}, "uniform")
}

// VTT-1169
func TestQADPPartHoldingAScopedReferenceIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"@alfa", "@caster.alfa"},
		{"@alfa", "@target.alfa"},
		{"@alfa", "@item.alfa"},
		{"#tango", "#caster.tango"},
		{"#tango", "#target.tango"},
		{"#tango", "#item.tango"},
		{"1 + half(@alfa)", "1 + half(@caster.alfa)"},
	}, "uniform")
}

// VTT-1208
func TestQADPPartThatDoesNotParseIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"@alfa + 1", "@alfa +"},
		{"floor(@alfa)", "floor(@alfa"},
		{"@alfa", "alfa"},
		{"1", ""},
		{"max(@alfa, 1)", "most(@alfa, 1)"},
	}, "uniform")
}

// VTT-1170
func TestQADPPartReadingANumberAFormListsIsRefused(t *testing.T) {
	manifest := func(forms, expr string) string {
		return qadpManifest(forms, qadpAlfa, qadpQuebec,
			qadpProp("uniform", "derived", qadpParts("Lima", "2", "Mike", expr)))
	}
	field, names := []string{"parts", "expression"}, []string{"quebec"}
	qadpRefuses(t, []qadpCase{
		{"bare", manifest(qadpFormListsNone, "@quebec"),
			manifest(qadpFormListsQuebec, "@quebec"), field, names},
		{"nested", manifest(qadpFormListsNone, "max(@alfa, @quebec + 1)"),
			manifest(qadpFormListsQuebec, "max(@alfa, @quebec + 1)"), field, names},
		{"the unlisted number", manifest(qadpFormListsQuebec, "@alfa"),
			manifest(qadpFormListsQuebec, "@quebec"), field, names},
	})
}

// VTT-1199
func TestQADPPartReadingAnUndeclaredKeyIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"@alfa", "@yankee"},
		{"#tango", "#yankee"},
		{"@alfa + #tango", "@alfa + #tango + @yankee"},
	}, "yankee")
}

// VTT-1199
func TestQADPPartReadingAResourceWithAtIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"#tango", "@tango"},
		{"@alfa + #tango", "@alfa + @tango"},
	}, "tango")
}

// VTT-1199
func TestQADPPartReadingANumberWithHashIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"@alfa", "#alfa"},
		{"#tango + @bravo", "#tango + #bravo"},
	})
}

// VTT-1199
func TestQADPPartReadingADerivedPropertyWithHashIsRefused(t *testing.T) {
	qadpExprCases(t, [][2]string{
		{"@victor", "#victor"},
		{"2 * @victor", "2 * #victor"},
	}, "victor")
}

// VTT-1198
func TestQADPDerivedPropertyWithResourceFieldsIsRefused(t *testing.T) {
	parts := qadpParts("Lima", "@alfa")
	good := qadpUniform(parts)
	threshold := `,"thresholds":[{"when":"@alfa","apply_condition":"kilo",` +
		`"remove_when_false":true}]`
	asResource := func(tail string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa,
			qadpProp("uniform", "resource", tail))
	}
	names := []string{"uniform"}
	qadpRefuses(t, []qadpCase{
		{"default_max_expr", good,
			qadpUniform(parts + `,"default_max_expr":"2"`),
			[]string{"default_max_expr"}, names},
		{"thresholds", good, qadpUniform(parts + threshold),
			[]string{"thresholds"}, names},
		{"default_max_expr is a resource's",
			asResource(`,"default_max_expr":"2"`),
			qadpUniform(parts + `,"default_max_expr":"2"`),
			[]string{"default_max_expr"}, names},
		{"thresholds are a resource's", asResource(threshold),
			qadpUniform(parts + threshold), []string{"thresholds"}, names},
	})
}

// VTT-1404
func TestQADPPropertyTypeAbsentOrUnknownIsRefused(t *testing.T) {
	manifest := func(typeMember string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa,
			`{"key":"sierra",`+typeMember+`"name":"N","description":"D"}`)
	}
	good := manifest(`"type":"number",`)
	field, key := []string{"type"}, "sierra"
	qadpRefuses(t, []qadpCase{
		{"absent", good, manifest(""), field, []string{key}},
		{"empty", good, manifest(`"type":"",`), field, []string{key}},
		{"whiskey", good, manifest(`"type":"whiskey",`), field,
			[]string{key, "whiskey"}},
		{"Derived", good, manifest(`"type":"Derived",`), field,
			[]string{key, "Derived"}},
		{"NUMBER", good, manifest(`"type":"NUMBER",`), field,
			[]string{key, "NUMBER"}},
		{"resources", good, manifest(`"type":"resources",`), field,
			[]string{key, "resources"}},
	})
}

// VTT-1404
func TestQADPEachOfTheThreeTypesLoadsUnderItsName(t *testing.T) {
	rs, err := qadpLoad(t, qadpUniform(qadpParts("Lima", "@alfa")))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"alfa": "number", "tango": "resource", "uniform": "derived",
	}
	for key, typ := range want {
		p := rs.Property(key)
		if p == nil || p.Type != typ {
			t.Errorf("%s is %+v, want type %q", key, p, typ)
		}
	}
	named := []string{
		rules.PropertyNumber, rules.PropertyResource, rules.PropertyDerived,
	}
	for i, typ := range []string{"number", "resource", "derived"} {
		if named[i] != typ {
			t.Errorf("the constant holds %q, want %q", named[i], typ)
		}
	}
}

// VTT-1407
func TestQADPFormListingADerivedPropertyIsRefused(t *testing.T) {
	manifest := func(listed string) string {
		forms := `[{"key":"zulu","name":"N","description":"D",` +
			`"properties":[` + listed + `]}]`
		return qadpManifest(forms, qadpAlfa, qadpQuebec, qadpVictor)
	}
	qadpRefuses(t, []qadpCase{
		{"second key", manifest(`"quebec","alfa"`), manifest(`"quebec","victor"`),
			[]string{"forms[0].properties[1]"}, nil},
		{"only key", manifest(`"quebec"`), manifest(`"victor"`),
			[]string{"forms[0].properties[0]"}, nil},
	})
}

// VTT-612
func TestQADPDerivedKeyAnEarlierPropertyDeclaresIsRefused(t *testing.T) {
	manifest := func(key string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa, qadpTango,
			qadpProp(key, "derived", qadpParts("Lima", "2")))
	}
	qadpRefuses(t, []qadpCase{
		{"a number's key", manifest("uniform"), manifest("alfa"), nil,
			[]string{"alfa"}},
		{"a resource's key", manifest("uniform"), manifest("tango"), nil,
			[]string{"tango"}},
	})
}

// VTT-610
func TestQADPDerivedPropertyWithoutItsWordsIsRefused(t *testing.T) {
	manifest := func(words string) string {
		return qadpManifest(qadpFormListsNone, qadpAlfa,
			`{"key":"uniform","type":"derived",`+words+
				`"parts":[{"name":"Lima","expression":"@alfa"}]}`)
	}
	good := manifest(`"name":"N","description":"D",`)
	qadpRefuses(t, []qadpCase{
		{"name absent", good, manifest(`"description":"D",`),
			[]string{"name"}, nil},
		{"description empty", good, manifest(`"name":"N","description":"",`),
			[]string{"description"}, nil},
	})
}

// Every ruleset that loaded before the derived type still loads.
func TestQADPCommittedRulesetsStillLoad(t *testing.T) {
	dirs := []string{
		filepath.Join("testdata", "proving-grounds"),
		filepath.Join("..", "..", "rulesets", "tavern-brawl"),
	}
	for _, dir := range dirs {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		if len(rs.Properties) == 0 {
			t.Errorf("%s: no property loaded", dir)
		}
		for _, p := range rs.Properties {
			if p.Type == rules.PropertyDerived || len(p.Parts) != 0 {
				t.Errorf("%s: %s is %q with %d parts", dir, p.Key, p.Type,
					len(p.Parts))
			}
		}
	}
}

func qadpObject(t *testing.T, from map[string]any, path ...string) map[string]any {
	t.Helper()
	for _, step := range path {
		next, ok := from[step].(map[string]any)
		if !ok {
			t.Fatalf("the schema holds no object %q along %v", step, path)
		}
		from = next
	}
	return from
}

// VTT-1204
func TestQADPSchemaListsDerivedAndDescribesParts(t *testing.T) {
	var found string
	walk := func(p string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, "ruleset.schema.json") {
			found = p
		}
		return err
	}
	err := fs.WalkDir(rules.Schemas, ".", walk)
	if err != nil || found == "" {
		t.Fatalf("no ruleset.schema.json among the schemas: %v", err)
	}
	raw, err := fs.ReadFile(rules.Schemas, found)
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	prop := qadpObject(t, schema, "properties", "properties", "items", "properties")
	types := map[string]bool{}
	enum, _ := qadpObject(t, prop, "type")["enum"].([]any)
	for _, v := range enum {
		s, _ := v.(string)
		types[s] = true
	}
	for _, want := range []string{"number", "resource", "derived", "category"} {
		if !types[want] {
			t.Errorf("a property's types %v lack %q", enum, want)
		}
	}
	if len(enum) != 4 {
		t.Errorf("a property's types are %v, want four", enum)
	}
	parts := qadpObject(t, prop, "parts")
	if d, _ := parts["description"].(string); d == "" {
		t.Error("parts has no description")
	}
	if parts["type"] != "array" {
		t.Errorf("parts is of type %v, want array", parts["type"])
	}
	part := qadpObject(t, parts, "items", "properties")
	for _, member := range []string{"name", "expression"} {
		m := qadpObject(t, part, member)
		if d, _ := m["description"].(string); d == "" {
			t.Errorf("a part's %s has no description", member)
		}
		if m["type"] != "string" {
			t.Errorf("a part's %s is of type %v, want string", member, m["type"])
		}
	}
}

// A part holding a field the format does not know is refused.
func TestQADPPartWithAFieldTheFormatDoesNotKnowIsRefused(t *testing.T) {
	part := func(extra string) string {
		return qadpUniform(`,"parts":[{"name":"Lima","expression":"1"` + extra + `}]`)
	}
	if _, err := qadpLoad(t, part("")); err != nil {
		t.Fatalf("the control did not load: %v", err)
	}
	_, err := qadpLoad(t, part(`,"oscar":1`))
	if err == nil {
		t.Fatal("loaded; want a refusal")
	}
	at := strings.LastIndex(err.Error(), "ruleset.json")
	if at < 0 || !strings.Contains(err.Error()[at:], `unknown field "oscar"`) {
		t.Errorf("refusal %v does not name ruleset.json and the field oscar", err)
	}
}
