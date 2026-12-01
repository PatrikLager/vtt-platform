package rules_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func derivedKeyRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	manifest := `{"id":"derived-keys","name":"Derived Keys","format_version":"3","version":"1","properties":[
	{"key":"quebec","type":"number","name":"Quebec","description":"A number zulu lists."},
	{"key":"sierra","type":"number","name":"Sierra","description":"A number no form lists."},
	{"key":"tango","type":"resource","name":"Tango","description":"A resource."},
	{"key":"whiskey","type":"resource","name":"Whiskey","description":"Another resource."},
	{"key":"uniform","type":"derived","name":"Uniform","description":"A computed value.",
	 "parts":[{"name":"Sierra","expression":"@sierra"}]},
	{"key":"oscar","type":"derived","name":"Oscar","description":"Another computed value.",
	 "parts":[{"name":"Sierra","expression":"@sierra"}]}],
	"forms":[{"key":"zulu","name":"Zulu","description":"A form.","properties":["quebec"]}]}`
	for name, body := range map[string]string{"ruleset.json": manifest, "guide.md": "# Derived Keys\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func derivedKeyFault(field string) *rules.SheetFault {
	return derivedFault(field, "uniform")
}

func derivedFault(field, key string) *rules.SheetFault {
	return &rules.SheetFault{Field: field, Key: key,
		Reason: `holds derived property "` + key + `", which is computed and never set on a sheet`}
}

// VTT-1215
func TestSheetKeyFaultRefusesADerivedKeyUnderEitherMap(t *testing.T) {
	runItemValueCases(t, derivedKeyRuleset(t), []itemValueCase{
		{name: "under attributes", attributes: []string{"sierra", "uniform"}, resources: []string{"tango"},
			want: derivedKeyFault("attributes")},
		{name: "under resources", attributes: []string{"sierra"}, resources: []string{"tango", "uniform"},
			want: derivedKeyFault("resources")},
		{name: "under both, attributes first", attributes: []string{"uniform"}, resources: []string{"oscar"},
			want: derivedKeyFault("attributes")},
		{name: "the first in byte order under attributes", attributes: []string{"uniform", "oscar"},
			want: derivedFault("attributes", "oscar")},
		{name: "the first in byte order under resources", resources: []string{"uniform", "oscar"},
			want: derivedFault("resources", "oscar")},
	})
}

// VTT-1215
func TestSheetKeyFaultAnswersADerivedKeyAfterEveryUndeclaredOrOtherTypeKey(t *testing.T) {
	otherType := func(field, key, declared, given string) *rules.SheetFault {
		return &rules.SheetFault{Field: field, Key: key,
			Reason: "gives " + declared + ` property "` + key + `" a ` + given + `'s value`}
	}
	undeclared := func(field, key string) *rules.SheetFault {
		return &rules.SheetFault{Field: field, Key: key, Reason: `references undeclared property "` + key + `"`}
	}
	runItemValueCases(t, derivedKeyRuleset(t), []itemValueCase{
		{name: "an undeclared key before it in byte order",
			attributes: []string{"uniform", "alfa"}, want: undeclared("attributes", "alfa")},
		{name: "an undeclared key after it in byte order",
			attributes: []string{"xray", "uniform"}, want: undeclared("attributes", "xray")},
		{name: "a resource's key before it in byte order", attributes: []string{"uniform", "tango"},
			want: otherType("attributes", "tango", "resource", "number")},
		{name: "a resource's key after it in byte order", attributes: []string{"whiskey", "uniform"},
			want: otherType("attributes", "whiskey", "resource", "number")},
		{name: "an undeclared key under resources, the derived key under attributes",
			attributes: []string{"uniform"}, resources: []string{"alfa"}, want: undeclared("resources", "alfa")},
		{name: "a number's key under resources, the derived key under attributes",
			attributes: []string{"uniform"}, resources: []string{"sierra"},
			want: otherType("resources", "sierra", "number", "resource")},
		{name: "an undeclared key under attributes, the derived key under resources",
			attributes: []string{"xray"}, resources: []string{"uniform"}, want: undeclared("attributes", "xray")},
		{name: "an undeclared key under resources after the derived key there",
			resources: []string{"xray", "uniform"}, want: undeclared("resources", "xray")},
	})
}

// VTT-1215
func TestSheetKeyFaultAnswersADerivedKeyAfterAKeyAFormLists(t *testing.T) {
	runItemValueCases(t, derivedKeyRuleset(t), []itemValueCase{
		{name: "both under attributes, the listed key first in byte order",
			attributes: []string{"quebec", "uniform"}, want: itemValueFault("quebec", "zulu")},
		{name: "both under attributes, the derived key first in byte order",
			attributes: []string{"oscar", "quebec"}, want: itemValueFault("quebec", "zulu")},
		{name: "the derived key under resources",
			attributes: []string{"quebec"}, resources: []string{"uniform"}, want: itemValueFault("quebec", "zulu")},
		{name: "the listed key alone",
			attributes: []string{"quebec"}, want: itemValueFault("quebec", "zulu")},
	})
}
