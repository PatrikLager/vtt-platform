package rules_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qasdAsDerived = `"type": "derived", ` +
		`"parts": [{"name": "Base", "expression": "@alfa + 1"}]`
	qasdAsNumber   = `"type": "number"`
	qasdAsResource = `"type": "resource"`
)

// qasdRuleset loads a ruleset whose property quebec is declared as quebec.
func qasdRuleset(t *testing.T, quebec string) *rules.Ruleset {
	t.Helper()
	prop := func(key, decl string) string {
		return `{"key": "` + key + `", ` + decl +
			`, "name": "N ` + key + `", "description": "D ` + key + `"}`
	}
	manifest := `{
  "id": "qasd", "name": "QASD", "format_version": "3", "version": "1",
  "properties": [
    ` + prop("alfa", qasdAsNumber) + `,
    ` + prop("bravo", qasdAsNumber) + `,
    ` + prop("golf", qasdAsNumber) + `,
    ` + prop("tango", qasdAsNumber) + `,
    ` + prop("mike", qasdAsResource) + `,
    ` + prop("uniform", qasdAsResource) + `,
    ` + prop("quebec", quebec) + `
  ],
  "forms": [
    {"key": "kilo", "name": "Kilo", "description": "A kilo.",
     "properties": ["golf"]}
  ]
}`
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("ruleset.json", manifest)
	write("guide.md", "# QASD\n")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

// qasdWantDerived asserts f names quebec under field as a derived property.
func qasdWantDerived(t *testing.T, f *rules.SheetFault, field string) {
	t.Helper()
	if f == nil {
		t.Fatalf("SheetKeyFault = nil, want a fault on %s quebec", field)
	}
	if f.Field != field || f.Key != "quebec" {
		t.Fatalf("fault names %s %q, want %s quebec", f.Field, f.Key, field)
	}
	if !strings.Contains(f.Reason, "quebec") {
		t.Errorf("Reason %q does not name the key", f.Reason)
	}
	if !strings.Contains(f.Reason, "derived") {
		t.Errorf("Reason %q does not say derived", f.Reason)
	}
	if f.Form != "" {
		t.Errorf("Form = %q, want none for a derived key", f.Form)
	}
}

// qasdWantOther asserts f names key under field for a reason not derived.
func qasdWantOther(t *testing.T, f *rules.SheetFault, field, key, reason string) {
	t.Helper()
	if f == nil {
		t.Fatalf("SheetKeyFault = nil, want a fault on %s %s", field, key)
	}
	if f.Field != field || f.Key != key {
		t.Fatalf("fault names %s %q (%s), want %s %s",
			f.Field, f.Key, f.Reason, field, key)
	}
	if f.Reason != reason {
		t.Errorf("Reason = %q, want %q", f.Reason, reason)
	}
	if strings.Contains(f.Reason, "derived") {
		t.Errorf("Reason %q says derived of a key that is not", f.Reason)
	}
}

// VTT-1215
func TestQASDADerivedKeyUnderAttributesIsAnswered(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	qasdWantDerived(t, rs.SheetKeyFault([]string{"quebec"}, nil), "attributes")
	qasdWantDerived(t,
		rs.SheetKeyFault([]string{"alfa", "quebec", "tango"}, []string{"mike"}),
		"attributes")

	control := qasdRuleset(t, qasdAsNumber)
	if f := control.SheetKeyFault([]string{"quebec"}, nil); f != nil {
		t.Fatalf("declared a number, quebec under attributes = %+v, want nil", *f)
	}
}

// VTT-1215
func TestQASDADerivedKeyUnderResourcesIsAnswered(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	qasdWantDerived(t, rs.SheetKeyFault(nil, []string{"quebec"}), "resources")
	qasdWantDerived(t,
		rs.SheetKeyFault([]string{"alfa"}, []string{"mike", "quebec", "uniform"}),
		"resources")

	control := qasdRuleset(t, qasdAsResource)
	if f := control.SheetKeyFault(nil, []string{"quebec"}); f != nil {
		t.Fatalf("declared a resource, quebec under resources = %+v, want nil", *f)
	}
}

// VTT-1215
func TestQASDADerivedKeyUnderBothIsAnsweredUnderAttributes(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	qasdWantDerived(t,
		rs.SheetKeyFault([]string{"quebec"}, []string{"quebec"}), "attributes")
}

// VTT-1215
func TestQASDAnUndeclaredKeyBeforeADerivedKeyIsAnsweredFirst(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	const papa = `references undeclared property "papa"`
	qasdWantOther(t, rs.SheetKeyFault([]string{"quebec", "papa"}, nil),
		"attributes", "papa", papa)
	qasdWantOther(t, rs.SheetKeyFault(nil, []string{"quebec", "papa"}),
		"resources", "papa", papa)
}

// VTT-1215
func TestQASDAnUndeclaredKeyAfterADerivedKeyIsAnsweredFirst(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	const zulu = `references undeclared property "zulu"`
	qasdWantOther(t, rs.SheetKeyFault([]string{"zulu", "quebec"}, nil),
		"attributes", "zulu", zulu)
	qasdWantOther(t, rs.SheetKeyFault(nil, []string{"zulu", "quebec"}),
		"resources", "zulu", zulu)
	qasdWantOther(t, rs.SheetKeyFault([]string{"quebec"}, []string{"papa"}),
		"resources", "papa", `references undeclared property "papa"`)

	qasdWantOther(t, rs.SheetKeyFault([]string{"zulu"}, nil),
		"attributes", "zulu", zulu)
}

// VTT-1215
func TestQASDAnUndeclaredAttributeIsAnsweredBeforeADerivedResource(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	qasdWantOther(t, rs.SheetKeyFault([]string{"zulu"}, []string{"quebec"}),
		"attributes", "zulu", `references undeclared property "zulu"`)
}

// VTT-1215
func TestQASDAKeyOfTheWrongTypeIsAnsweredBeforeADerivedKey(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	const alfa = `gives number property "alfa" a resource's value`
	const mike = `gives resource property "mike" a number's value`

	qasdWantOther(t, rs.SheetKeyFault(nil, []string{"quebec", "alfa"}),
		"resources", "alfa", alfa)
	qasdWantOther(t, rs.SheetKeyFault(nil, []string{"tango", "quebec"}),
		"resources", "tango", `gives number property "tango" a resource's value`)
	qasdWantOther(t, rs.SheetKeyFault([]string{"quebec"}, []string{"alfa"}),
		"resources", "alfa", alfa)

	qasdWantOther(t, rs.SheetKeyFault([]string{"quebec", "mike"}, nil),
		"attributes", "mike", mike)
	qasdWantOther(t, rs.SheetKeyFault([]string{"uniform", "quebec"}, nil),
		"attributes", "uniform", `gives resource property "uniform" a number's value`)
	qasdWantOther(t, rs.SheetKeyFault([]string{"mike"}, []string{"quebec"}),
		"attributes", "mike", mike)
}

// VTT-1215
func TestQASDAKeyAFormListsIsAnsweredBeforeADerivedKey(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	const want = `holds property "golf", which form "kilo" lists for its entries`
	for _, f := range []*rules.SheetFault{
		rs.SheetKeyFault([]string{"golf", "quebec"}, nil),
		rs.SheetKeyFault([]string{"golf"}, []string{"quebec"}),
		rs.SheetKeyFault([]string{"golf", "alfa"}, []string{"mike"}),
	} {
		if f == nil {
			t.Fatal("golf under attributes = nil, want the form's fault")
		}
		if f.Field != "attributes" || f.Key != "golf" || f.Form != "kilo" ||
			f.Reason != want {
			t.Fatalf("fault = %+v, want attributes golf of form kilo, %q", *f, want)
		}
	}
}

// VTT-1215
func TestQASDASheetOfFittingKeysBesideADerivedPropertyHasNoFault(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	if p := rs.Property("quebec"); p == nil || p.Type != rules.PropertyDerived {
		t.Fatalf("fixture: quebec is not loaded as derived: %+v", p)
	}
	attrs := []string{"tango", "alfa", "bravo"}
	res := []string{"uniform", "mike"}
	if f := rs.SheetKeyFault(attrs, res); f != nil {
		t.Fatalf("fitting keys = %+v, want nil", *f)
	}
	if f := rs.SheetKeyFault(nil, nil); f != nil {
		t.Fatalf("an empty sheet = %+v, want nil", *f)
	}
	if f := rs.SheetKeyFault([]string{}, []string{}); f != nil {
		t.Fatalf("an empty sheet = %+v, want nil", *f)
	}
}

// VTT-1215
func TestQASDTheCallersKeysKeepTheirOrder(t *testing.T) {
	rs := qasdRuleset(t, qasdAsDerived)
	attrs := []string{"zulu", "quebec", "tango", "alfa"}
	res := []string{"uniform", "quebec", "mike"}
	wantAttrs, wantRes := slices.Clone(attrs), slices.Clone(res)
	qasdWantOther(t, rs.SheetKeyFault(attrs, res),
		"attributes", "zulu", `references undeclared property "zulu"`)
	if !slices.Equal(attrs, wantAttrs) || !slices.Equal(res, wantRes) {
		t.Fatalf("keys reordered: %v %v", attrs, res)
	}
}

// A sheet holding no derived key is answered as before.
func TestQASDAnswersForASheetHoldingNoDerivedKeyAreUnchanged(t *testing.T) {
	for name, quebec := range map[string]string{
		"derived declared": qasdAsDerived,
		"none declared":    qasdAsNumber,
	} {
		t.Run(name, func(t *testing.T) {
			rs := qasdRuleset(t, quebec)
			qasdWantOther(t,
				rs.SheetKeyFault([]string{"zulu", "papa"}, []string{"alfa"}),
				"attributes", "papa", `references undeclared property "papa"`)
			qasdWantOther(t,
				rs.SheetKeyFault([]string{"uniform", "alfa"}, []string{"papa"}),
				"attributes", "uniform",
				`gives resource property "uniform" a number's value`)
			qasdWantOther(t,
				rs.SheetKeyFault([]string{"golf"}, []string{"tango", "mike"}),
				"resources", "tango",
				`gives number property "tango" a resource's value`)
			qasdWantOther(t,
				rs.SheetKeyFault([]string{"golf"}, []string{"papa"}),
				"resources", "papa", `references undeclared property "papa"`)
			f := rs.SheetKeyFault([]string{"tango", "golf"}, []string{"mike"})
			if f == nil || f.Field != "attributes" || f.Key != "golf" ||
				f.Form != "kilo" {
				t.Fatalf("fault = %+v, want attributes golf of form kilo", f)
			}
			f = rs.SheetKeyFault([]string{"alfa", "tango"}, []string{"mike"})
			if f != nil {
				t.Fatalf("fitting keys = %+v, want nil", *f)
			}
		})
	}
}
