package adventure_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

var qasbAdventureRuleset = map[string]string{
	"ruleset.json": `{
  "id": "qasb", "name": "QASB", "format_version": "7", "version": "1",
  "properties": [
    {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number."},
    {"key": "whiskey", "type": "number", "name": "Whiskey", "description": "Listed."},
    {"key": "romeo", "type": "resource", "name": "Romeo", "description": "Spent by juliet.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "quebec", "type": "resource", "name": "Quebec", "description": "Spent twice.",
     "default_max_expr": "3", "thresholds": []},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "Spent by none.",
     "default_max_expr": "3", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "A form."},
    {"key": "yankee", "name": "Yankee", "description": "A form.", "properties": ["whiskey"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Both forms.",
     "forms": ["zulu", "yankee"], "copies": true, "others_may_choose": false},
    {"key": "kilo", "name": "Kilo", "description": "A yankee once.", "forms": ["yankee"], "others_may_choose": false},
    {"key": "victor", "name": "Victor", "description": "A zulu in a state.",
     "forms": ["zulu"], "states": ["uno", "dos"], "others_may_choose": false},
    {"key": "november", "name": "November", "description": "Abilities once.",
     "abilities": true},
    {"key": "papa", "name": "Papa", "description": "Abilities in copies.",
     "abilities": true, "copies": true}
  ]
}`,
	"guide.md": "# QASB\n\nA fixture.\n",
	"abilities/golf.json": `{"id": "golf", "name": "Golf",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "targeting": {"range": 1, "max_targets": 1},
  "procedure": [{"let": "0", "as": "kilo"}]}`,
	"abilities/oscar.json": `{"id": "oscar", "name": "Oscar",
  "usage": {"limited": {"resource": "quebec", "cost": 1}},
  "targeting": {"range": 1, "max_targets": 1},
  "procedure": [{"let": "0", "as": "kilo"}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet",
  "usage": {"limited": {"resource": "romeo", "cost": 1}},
  "targeting": {"range": 1, "max_targets": 1},
  "procedure": [{"let": "0", "as": "kilo"}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "targeting": {"range": 1, "max_targets": 1},
  "procedure": [{"let": "0", "as": "kilo"}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.",
  "form": "zulu"}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.",
  "form": "yankee", "values": {"whiskey": 2}}`,
}

const qasbFitsFile = `{"actor_id": "aa-fits", "name": "AA", "kind": "party_member",
  "team": "band",
  "resources": {"quebec": {"current": 1, "max": 3}},
  "references": {"g1": {"entry_id": "golf", "place": "november"}}}`

func qasbWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func qasbAdventureRules(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	qasbWrite(t, dir, qasbAdventureRuleset)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

type qasbSheet struct {
	attrs, resources, refs map[string]string
}

func newQASBSheet() *qasbSheet {
	return &qasbSheet{attrs: map[string]string{}, resources: map[string]string{},
		refs: map[string]string{}}
}

func qasbObject(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%q: %s", k, m[k]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func (s *qasbSheet) file(id string) string {
	return fmt.Sprintf(`{"actor_id": %q, "name": "QA", "kind": "party_member",
  "team": "band", "attributes": %s, "resources": %s, "references": %s}`,
		id, qasbObject(s.attrs), qasbObject(s.resources), qasbObject(s.refs))
}

func qasbLoad(t *testing.T, rs *rules.Ruleset,
	actors map[string]string) (*adventure.Adventure, error) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"adventure.json": `{"id": "qasb-adv", "name": "QASB Adventure", "format_version": "1",
  "ruleset": "qasb", "opening_narration": "Begin.",
  "teams": [{"id": "band", "name": "The Band"}, {"id": "pack", "name": "The Pack"}],
  "stances": [{"between": ["band", "pack"], "stance": "enemy"}]}`,
		"guide.md": "# QASB Adventure\n",
		"scenes/plaza.json": `{"id": "plaza", "name": "Plaza", "grid_width": 3,
  "grid_height": 3, "tiles": {}, "placements": []}`,
		"actors/aa-fits.json": qasbFitsFile,
	}
	for name, body := range actors {
		files["actors/"+name] = body
	}
	qasbWrite(t, dir, files)
	return adventure.Load(dir, rs)
}

func qasbLoadRefused(t *testing.T, rs *rules.Ruleset, s *qasbSheet) string {
	t.Helper()
	_, err := qasbLoad(t, rs, map[string]string{"qa-actor.json": s.file("qa-actor")})
	if err == nil {
		t.Fatal("adventure.Load accepted an actor file that does not fit")
	}
	msg := err.Error()
	if !strings.Contains(msg, "qa-actor.json") || strings.Contains(msg, "aa-fits.json") {
		t.Fatalf("refusal %q does not name the file qa-actor.json alone", msg)
	}
	return msg
}

type qasbFault struct {
	name, marker, field string
	apply               func(s *qasbSheet)
}

const qasbDelta = `{"entry_id": "delta", "place": "kilo"}`

var qasbFaults = []qasbFault{
	{"keys", "xray", "attributes", func(s *qasbSheet) { s.attrs["xray"] = "1" }},
	{"empty", "empty", "references", func(s *qasbSheet) {
		s.refs[""] = `{"entry_id": "echo", "place": "mike"}`
	}},
	{"null", "zz-null", "references", func(s *qasbSheet) { s.refs["zz-null"] = "null" }},
	{"misfit", "zm-misfit", "references", func(s *qasbSheet) {
		s.refs["zm-misfit"] = `{"entry_id": "nope", "place": "mike"}`
	}},
	{"copies", "cb-copy", "references", func(s *qasbSheet) {
		s.refs["cb-copy1"] = qasbDelta
		s.refs["cb-copy2"] = qasbDelta
	}},
	{"spend-references", "as-spend", "references", func(s *qasbSheet) {
		s.refs["as-spend"] = `{"entry_id": "juliet", "place": "november"}`
	}},
	{"spend-resources", "quebec", "resources", func(s *qasbSheet) {
		s.resources["quebec"] = `{"current": 1}`
	}},
}

func qasbFirstNamedReference(msg string) string {
	const open = `reference "`
	i := strings.Index(msg, open)
	if i < 0 {
		return ""
	}
	rest := msg[i+len(open):]
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return rest[:j]
	}
	return ""
}

func qasbWantCategory(t *testing.T, msg string, want int) {
	t.Helper()
	for i, f := range qasbFaults {
		has := strings.Contains(msg, f.marker)
		if i == want && !has {
			t.Fatalf("refusal %q is not the %s fault (no %q)", msg, f.name, f.marker)
		}
		if i != want && has {
			t.Fatalf("refusal %q names the %s fault, want the %s fault",
				msg, f.name, qasbFaults[want].name)
		}
	}
	if f := qasbFaults[want]; !strings.Contains(msg, `"`+f.field+`"`) {
		t.Fatalf("refusal %q does not name the field %s", msg, f.field)
	}
	if qasbFaults[want].name == "copies" {
		if got := qasbFirstNamedReference(msg); got != "cb-copy2" {
			t.Fatalf("copies refusal %q names %q, want the later cb-copy2", msg, got)
		}
	}
}

// VTT-1115, VTT-1116, VTT-1117, VTT-1073.
func TestQASBLoadRefusesEachFaultAlone(t *testing.T) {
	rs := qasbAdventureRules(t)
	for i, f := range qasbFaults {
		s := newQASBSheet()
		f.apply(s)
		qasbWantCategory(t, qasbLoadRefused(t, rs, s), i)
	}
}

// VTT-1115, VTT-1116, VTT-1117, VTT-1073, D9.
func TestQASBLoadRefusesTheEarlierOfEveryPair(t *testing.T) {
	rs := qasbAdventureRules(t)
	for i := range qasbFaults {
		for j := i + 1; j < len(qasbFaults); j++ {
			s := newQASBSheet()
			qasbFaults[j].apply(s)
			qasbFaults[i].apply(s)
			qasbWantCategory(t, qasbLoadRefused(t, rs, s), i)
		}
	}
	s := newQASBSheet()
	for _, f := range qasbFaults {
		f.apply(s)
	}
	qasbWantCategory(t, qasbLoadRefused(t, rs, s), 0)
}

// VTT-1115, VTT-1117, D9.
func TestQASBLoadRefusesAMistypedAbilityIdAsTheReference(t *testing.T) {
	rs := qasbAdventureRules(t)
	s := newQASBSheet()
	s.refs["g-typo"] = `{"entry_id": "golff", "place": "november"}`
	s.resources["quebec"] = `{"current": 1}`
	msg := qasbLoadRefused(t, rs, s)
	if !strings.Contains(msg, "g-typo") || !strings.Contains(msg, `"references"`) {
		t.Fatalf("refusal %q does not name references and g-typo", msg)
	}
	if strings.Contains(msg, "quebec") {
		t.Fatalf("a mistyped ability id was refused as a spend fault: %q", msg)
	}
	s = newQASBSheet()
	s.refs["m-entry"] = `{"entry_id": "golf", "place": "mike"}`
	s.resources["quebec"] = `{"current": 1}`
	msg = qasbLoadRefused(t, rs, s)
	if !strings.Contains(msg, "m-entry") || strings.Contains(msg, "quebec") {
		t.Fatalf("refusal %q is not the reference m-entry", msg)
	}
}

// VTT-1117, D9.
func TestQASBLoadReadsTheSpendRuleThroughReferences(t *testing.T) {
	rs := qasbAdventureRules(t)
	s := newQASBSheet()
	s.refs["bravo"] = `{"entry_id": "golf", "place": "papa"}`
	s.refs["alpha"] = `{"entry_id": "juliet", "place": "november"}`
	s.refs["Zed"] = `{"entry_id": "oscar", "place": "november"}`
	msg := qasbLoadRefused(t, rs, s)
	if !strings.Contains(msg, "Zed") || strings.Contains(msg, "alpha") ||
		strings.Contains(msg, "bravo") {
		t.Fatalf("refusal %q does not name the first reference in byte order, Zed", msg)
	}
	s = newQASBSheet()
	s.resources["tango"] = `{"current": 1}`
	s.resources["romeo"] = `{"current": 1}`
	s.resources["quebec"] = `{"current": 1}`
	s.refs["o1"] = `{"entry_id": "oscar", "place": "papa"}`
	msg = qasbLoadRefused(t, rs, s)
	if !strings.Contains(msg, `"resources"`) || !strings.Contains(msg, "romeo") ||
		strings.Contains(msg, "quebec") || strings.Contains(msg, "tango") {
		t.Fatalf("refusal %q does not name the resource romeo", msg)
	}
}

// VTT-1042, VTT-1115, VTT-1116, VTT-1117.
func TestQASBLoadAcceptsAnActorThatFitsAndCompileCarriesItsReferences(t *testing.T) {
	rs := qasbAdventureRules(t)
	s := newQASBSheet()
	s.attrs["sierra"] = "4"
	s.resources["romeo"] = `{"current": 0, "max": 3}`
	s.resources["tango"] = `{"current": 2}`
	s.refs["j2"] = `{"entry_id": "juliet", "place": "papa"}`
	s.refs["j1"] = `{"entry_id": "juliet", "place": "papa"}`
	s.refs["h1"] = `{"entry_id": "hotel", "place": "november"}`
	s.refs["e2"] = `{"entry_id": "echo", "place": "mike"}`
	s.refs["e1"] = `{"entry_id": "echo", "place": "mike"}`
	s.refs["d1"] = qasbDelta
	s.refs["v1"] = `{"entry_id": "echo", "place": "victor", "state": "dos"}`
	adv, err := qasbLoad(t, rs, map[string]string{"qa-actor.json": s.file("qa-actor")})
	if err != nil {
		t.Fatalf("adventure.Load refused an actor that fits: %v", err)
	}
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := map[string][3]string{
		"j2": {"juliet", "papa", ""}, "j1": {"juliet", "papa", ""},
		"h1": {"hotel", "november", ""}, "e2": {"echo", "mike", ""},
		"e1": {"echo", "mike", ""}, "d1": {"delta", "kilo", ""},
		"v1": {"echo", "victor", "dos"},
	}
	seen := 0
	for _, env := range envs {
		a := env.GetActorAdded().GetActor()
		if a == nil {
			continue
		}
		seen++
		if a.GetActorId() != "qa-actor" {
			continue
		}
		if len(a.GetReferences()) != len(want) {
			t.Fatalf("compiled actor holds %d references, want %d", len(a.GetReferences()), len(want))
		}
		for id, w := range want {
			r := a.GetReferences()[id]
			if got := [3]string{r.GetEntryId(), r.GetPlace(), r.GetState()}; got != w {
				t.Errorf("reference %q = %v, want %v", id, got, w)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("Compile gave %d ActorAdded, want 2", seen)
	}
}

// D9: the actor file format has no ability_ids.
func TestQASBLoadRefusesAnActorFileHoldingAbilityIds(t *testing.T) {
	rs := qasbAdventureRules(t)
	for _, ids := range []string{`["hotel"]`, `[]`} {
		file := fmt.Sprintf(`{"actor_id": "qa-actor", "name": "QA", "kind": "party_member",
  "team": "band", "ability_ids": %s, "references": {"h1": {"entry_id": "hotel", "place": "november"}}}`, ids)
		_, err := qasbLoad(t, rs, map[string]string{"qa-actor.json": file})
		if err == nil {
			t.Fatalf("adventure.Load accepted an actor file holding ability_ids %s", ids)
		}
		if !strings.Contains(err.Error(), "qa-actor.json") ||
			!strings.Contains(err.Error(), "ability_ids") {
			t.Fatalf("refusal %q does not name the file and ability_ids", err)
		}
	}
}
