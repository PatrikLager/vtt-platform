package gateway_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Keep golf's values out of key order, or a sort passes for the declared order.
const categoryRouteManifest = `{
  "id": "category-route", "name": "Category Route", "format_version": "5", "version": "1",
  "properties": [
    {"key": "golf", "type": "category", "ordered": true, "name": "Golf", "description": "An ordered category.",
     "values": [{"key": "kilo", "name": "Kilo"}, {"key": "alfa", "name": "Alfa"}]},
    {"key": "hotel", "type": "category", "ordered": false, "name": "Hotel", "description": "A category in no order.",
     "values": [{"key": "lima", "name": "Lima"}]},
    {"key": "romeo", "type": "number", "per": "golf", "name": "Romeo", "description": "A number per value of golf."},
    {"key": "reach", "type": "number", "name": "Reach", "description": "A plain number."}
  ],
  "forms": [
    {"key": "tool", "name": "Tool", "description": "A thing held.", "properties": ["reach", "hotel", "romeo"]},
    {"key": "charm", "name": "Charm", "description": "A thing worn."}
  ]
}`

const categoryRouteWantProperties = `[
  {"key": "golf", "type": "category", "name": "Golf", "description": "An ordered category.", "ordered": true,
   "values": [{"key": "kilo", "name": "Kilo"}, {"key": "alfa", "name": "Alfa"}]},
  {"key": "hotel", "type": "category", "name": "Hotel", "description": "A category in no order.", "ordered": false,
   "values": [{"key": "lima", "name": "Lima"}]},
  {"key": "romeo", "type": "number", "name": "Romeo", "description": "A number per value of golf.", "per": "golf"},
  {"key": "reach", "type": "number", "name": "Reach", "description": "A plain number."}
]`

var categoryRouteEntries = map[string]string{
	"plain.json": `{"id": "plain-tool", "name": "Plain Tool", "description": "A tool.", "form": "tool",
	  "values": {"reach": 1, "hotel": "lima", "romeo": {"kilo": 2, "alfa": 5}}}`,
	"long.json": `{"id": "long-tool", "name": "Long Tool", "description": "A longer tool.", "form": "tool",
	  "extends": "plain-tool", "values": {"reach": 3}}`,
	"charm.json": `{"id": "amber-charm", "name": "Amber Charm", "description": "A charm.", "form": "charm"}`,
}

const categoryRouteWantCatalogue = `[
  {"id": "amber-charm", "name": "Amber Charm", "description": "A charm.", "form": "charm",
   "values": {}, "categories": {}, "perValue": {}},
  {"id": "long-tool", "name": "Long Tool", "description": "A longer tool.", "form": "tool",
   "values": {"reach": 3}, "categories": {"hotel": "lima"}, "perValue": {"romeo": {"kilo": 2, "alfa": 5}}},
  {"id": "plain-tool", "name": "Plain Tool", "description": "A tool.", "form": "tool",
   "values": {"reach": 1}, "categories": {"hotel": "lima"}, "perValue": {"romeo": {"kilo": 2, "alfa": 5}}}
]`

// Keep the files in descending id order, or a missing sort passes.
var categoryRouteCharts = map[string]string{
	"a.json": `{"id": "tiering", "name": "Tiering", "description": "What a mark comes to.",
	  "keys": [{"name": "mark", "number": true}], "answer": {"word": true, "numbers": []},
	  "rows": [{"up_to": 9, "word": "low"}, {"word": "high"}]}`,
	"b.json": `{"id": "banding", "name": "Banding", "description": "What a golf comes to.",
	  "keys": [{"name": "side", "category": "golf"}], "answer": {"word": true, "numbers": []},
	  "rows": [{"up_to": "kilo", "word": "low"}, {"word": "high"}]}`,
}

const categoryRouteWantCharts = `[
  {"id": "banding", "name": "Banding", "description": "What a golf comes to."},
  {"id": "tiering", "name": "Tiering", "description": "What a mark comes to."}
]`

func categoryRouteRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"ruleset.json": categoryRouteManifest, "guide.md": "guide"}
	for name, body := range categoryRouteEntries {
		files[filepath.Join("catalogue", name)] = body
	}
	for name, body := range categoryRouteCharts {
		files[filepath.Join("charts", name)] = body
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return qaRRLoad(t, dir)
}

// VTT-1425
func TestRulesetEndpointGivesACategoryItsValues(t *testing.T) {
	tbl := qaRRStart(t, categoryRouteRuleset(t), nil)
	for _, role := range qaRRRoles {
		obj := servedRuleset(t, tbl.url, tbl.tokens[role])
		for field, want := range map[string]string{
			"properties": categoryRouteWantProperties,
			"catalogue":  categoryRouteWantCatalogue,
			"charts":     categoryRouteWantCharts,
		} {
			got := decodedJSON(t, obj[field])
			if !reflect.DeepEqual(got, decodedJSON(t, []byte(want))) {
				t.Errorf("%s reads %s %s, want %s", role, field, obj[field], want)
			}
		}
	}
}

// VTT-1425
func TestNoChartsAreAnEmptyListForEveryRole(t *testing.T) {
	for name, rs := range map[string]*rules.Ruleset{"catalogue-route": catalogueRouteRuleset(t), "nothing loaded": nil} {
		tbl := qaRRStart(t, rs, nil)
		for _, role := range qaRRRoles {
			if got := string(servedRuleset(t, tbl.url, tbl.tokens[role])["charts"]); got != "[]" {
				t.Errorf("%s as %s: charts = %s, want []", name, role, got)
			}
		}
	}
}
