package conformance_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var guideEffectSentences = []struct {
	says  string
	words []string
}{
	{"how two resources are tied", []string{"`buffer`", "`spills_into`", "`min`"}},
	{"what the log says a change came to", []string{"`delta`", "`changed`", "`bufferOf`", "`spilledFrom`"}},
	{"how an item's own number is kept and spent", []string{"`tally`", "`usage`", "`#item.tally`"}},
	{"who chooses in a place", []string{"`others_may_choose`", "`true`", "`false`"}},
	{"what changes an item", []string{"`change_item`", "`move_item`", "`remove_item`", "`add_item`", "`used`"}},
	{"who is told of a use", []string{"`noticed`", "`true`", "`false`"}},
}

// guideDeclarations answers what the guide's examples declare, by the part of a
// ruleset each belongs to, and which of its abilities are written.
func guideDeclarations(guide string) (manifest map[string][]any, files map[string]string) {
	manifest, files = map[string][]any{}, map[string]string{}
	for _, m := range guideJSONFence.FindAllStringSubmatch(guide, -1) {
		var list []any
		if json.Unmarshal([]byte(m[1]), &list) == nil {
			manifest["properties"] = append(manifest["properties"], list...)
			continue
		}
		var o map[string]any
		if json.Unmarshal([]byte(m[1]), &o) != nil {
			continue
		}
		id, _ := o["id"].(string)
		if o["sections"] != nil {
			manifest["sheet"] = append(manifest["sheet"], o)
		}
		if o["key"] != nil && o["tally"] != nil {
			manifest["forms"] = append(manifest["forms"], o)
		}
		if o["key"] != nil && o["others_may_choose"] != nil {
			manifest["places"] = append(manifest["places"], o)
		}
		if id != "" && o["form"] != nil {
			files[filepath.Join("catalogue", id+".json")] = m[1]
		}
		if id != "" && o["procedure"] != nil {
			files[filepath.Join("abilities", id+".json")] = m[1]
		}
	}
	return manifest, files
}

// withTheGuidesDeclarations copies the ruleset in dir and adds what its guide's
// examples declare.
func withTheGuidesDeclarations(t *testing.T, dir, guide string) string {
	t.Helper()
	cp := t.TempDir()
	if err := os.CopyFS(cp, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	declared, files := guideDeclarations(guide)
	path := filepath.Join(cp, "ruleset.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for key, more := range declared {
		had, _ := manifest[key].([]any)
		manifest[key] = append(had, more...)
	}
	if raw, err = json.Marshal(manifest); err != nil {
		t.Fatal(err)
	}
	files["ruleset.json"] = string(raw)
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(cp, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cp, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cp
}

func shippedEffectGuideFaults(t *testing.T, dir string, rs *rules.Ruleset) []string {
	t.Helper()
	var faults []string
	paras := guideParagraphs(rs.Guide)
	for _, s := range guideEffectSentences {
		if !guideSays(paras, s.words...) {
			faults = append(faults, fmt.Sprintf("%s: no paragraph says %s, holding %q", rs.ID, s.says, s.words))
		}
	}
	_, files := guideDeclarations(rs.Guide)
	all := strings.Join(slices.Collect(maps.Values(files)), "\n")
	for _, want := range []string{
		`"change_item"`, `"move_item"`, `"remove_item"`, `"add_item"`, `"noticed": false`, `"usage": { "tally"`, `#item.tally`,
	} {
		if !strings.Contains(all, want) {
			faults = append(faults, fmt.Sprintf("%s: no ability the guide writes holds %s", rs.ID, want))
		}
	}
	if _, err := rules.Load(withTheGuidesDeclarations(t, dir, rs.Guide)); err != nil {
		faults = append(faults, fmt.Sprintf("%s: what the guide declares does not load: %v", rs.ID, err))
	}
	return faults
}

func TestShippedGuidesSayHowAnEffectIsWritten(t *testing.T) {
	for _, dir := range shippedRulesetDirs(t) {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range shippedEffectGuideFaults(t, dir, rs) {
			t.Error(f)
		}
	}
}

func TestTheGuideCheckSeesAnEffectSentenceDropped(t *testing.T) {
	for _, dir := range shippedRulesetDirs(t) {
		for old, edit := range map[string][2]string{
			"`spills_into`":                  {"zz", "no paragraph says how two resources are tied"},
			"`bufferOf`":                     {"zz", "no paragraph says what the log says a change came to"},
			"`#item.tally`":                  {"zz", "no paragraph says how an item's own number is kept and spent"},
			"`others_may_choose`":            {"zz", "no paragraph says who chooses in a place"},
			"`move_item`":                    {"zz", "no paragraph says what changes an item"},
			"`noticed`":                      {"zz", "no paragraph says who is told of a use"},
			`"effect": "remove_item"`:        {`"effect": "zz"`, `no ability the guide writes holds "remove_item"`},
			`"noticed": false`:               {`"noticed": true`, `no ability the guide writes holds "noticed": false`},
			`"buffer": "ward"`:               {`"buffer": "zz"`, "what the guide declares does not load"},
			`"others_may_choose": true }`:    {`"others_may_choose": 1 }`, "what the guide declares does not load"},
			`"values": { "burn": 2 }`:        {`"values": { "zz": 2 }`, "what the guide declares does not load"},
			`"place": "satchel", "form": "f`: {`"place": "zz", "form": "f`, "what the guide declares does not load"},
		} {
			wantFault(t, shippedEffectGuideFaults(t, dir, editedGuide(t, dir, old, edit[0])), edit[1])
		}
	}
}
