package rules_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func fixture(t *testing.T, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{"testdata"}, elem...)...)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writeFile: %s: %v", path, err)
	}
}

// TestLoadValidFixture pins the happy path: every property, condition and
// composition of testdata/valid ends up on the returned Ruleset, and every
// expression in it parsed.
func TestLoadValidFixture(t *testing.T) {
	rs, err := rules.Load(fixture(t, "valid"))
	if err != nil {
		t.Fatalf("Load(valid): unexpected error: %v", err)
	}
	if rs == nil {
		t.Fatal("Load(valid): want non-nil Ruleset")
	}

	if rs.ID != "test-ruleset" {
		t.Errorf("ID = %q, want %q", rs.ID, "test-ruleset")
	}
	if rs.Name != "Test Ruleset" {
		t.Errorf("Name = %q, want %q", rs.Name, "Test Ruleset")
	}
	if rs.FormatVersion != "5" {
		t.Errorf("FormatVersion = %q, want %q", rs.FormatVersion, "5")
	}

	var keys, types []string
	for _, p := range rs.Properties {
		keys = append(keys, p.Key)
		types = append(types, p.Type)
	}
	if !equalStrings(keys, []string{"pool_a", "brawn", "grit", "guard", "heft"}) {
		t.Errorf("property keys = %v, want [pool_a brawn grit guard heft]", keys)
	}
	if !equalStrings(types, []string{"resource", "number", "number", "number", "number"}) {
		t.Errorf("property types = %v, want [resource number number number number]", types)
	}

	pool := rs.Property("pool_a")
	if pool == nil || pool.Resource == nil {
		t.Fatal(`Property("pool_a"): want a resource property`)
	}
	res := pool.Resource
	if res.DefaultMaxExpr == nil {
		t.Fatal("pool_a's DefaultMaxExpr: want non-nil")
	}
	if got, err := rules.Eval(res.DefaultMaxExpr, rules.EvalContext{Attrs: map[string]int{"brawn": 3}}, nil); err != nil || got != 13 {
		t.Errorf("Eval(default_max_expr) = (%d, %v), want (13, nil)", got, err)
	}
	if len(res.Thresholds) != 1 {
		t.Fatalf("len(Resources[0].Thresholds) = %d, want 1", len(res.Thresholds))
	}
	th := res.Thresholds[0]
	if th.ApplyCondition != "guarded" {
		t.Errorf("Thresholds[0].ApplyCondition = %q, want %q", th.ApplyCondition, "guarded")
	}
	if !th.RemoveWhenFalse {
		t.Error("Thresholds[0].RemoveWhenFalse: want true")
	}
	if th.When == nil {
		t.Fatal("Thresholds[0].When: want non-nil")
	}

	if len(rs.Compiled) != 3 {
		t.Fatalf("len(Compiled) = %d, want 3 (strike, guard-stance, stand-down)", len(rs.Compiled))
	}
	strike, ok := rs.Compiled["strike"]
	if !ok {
		t.Fatal(`Compiled["strike"]: want present`)
	}
	if got := firstStep[rules.CompareStep](t, strike).Against.String(); got != "@target.guard" {
		t.Errorf("strike compares against %q, want %q", got, "@target.guard")
	}
	if !strike.Usage.AtWill || strike.Usage.Limited != nil {
		t.Errorf("strike.Usage = %+v, want AtWill=true Limited=nil", strike.Usage)
	}
	hit := firstStep[rules.BranchStep](t, strike).Arms[0]
	if hit.Label != "hit" || len(hit.Steps) != 1 {
		t.Fatalf("strike's first arm = %+v, want hit holding one step", hit)
	}
	if got := stepsOf[rules.EffectStep](strike); len(got) != 1 || got[0].Effect != rules.EffectResourceChange {
		t.Fatalf("strike's effects = %+v, want one resource change", got)
	}

	guardStance, ok := rs.Compiled["guard-stance"]
	if !ok {
		t.Fatal(`Compiled["guard-stance"]: want present`)
	}
	if guardStance.Usage.AtWill || guardStance.Usage.Limited == nil {
		t.Fatalf("guard-stance.Usage = %+v, want Limited set", guardStance.Usage)
	}
	if guardStance.Usage.Limited.Resource != "pool_a" || guardStance.Usage.Limited.Cost != 1 {
		t.Errorf("guard-stance.Usage.Limited = %+v, want {pool_a 1}", guardStance.Usage.Limited)
	}
	if got := stepsOf[rules.RollStep](guardStance); len(got) != 0 {
		t.Errorf("guard-stance rolls %+v, want no roll", got)
	}
	applied := stepsOf[rules.EffectStep](guardStance)
	if len(applied) != 1 || applied[0].Effect != rules.EffectApplyCondition {
		t.Fatalf("guard-stance's effects = %+v, want one apply_condition", applied)
	}
	if applied[0].Condition != "guarded" {
		t.Errorf("guard-stance applies %q, want %q", applied[0].Condition, "guarded")
	}

	standDown, ok := rs.Compiled["stand-down"]
	if !ok {
		t.Fatal(`Compiled["stand-down"]: want present`)
	}
	if got := stepsOf[rules.EffectStep](standDown); len(got) != 1 || got[0].Effect != rules.EffectRemoveCondition {
		t.Fatalf("stand-down's effects = %+v, want one remove_condition", got)
	}

	if len(rs.Conditions) != 1 {
		t.Fatalf("len(Conditions) = %d, want 1", len(rs.Conditions))
	}
	guarded, ok := rs.Conditions["guarded"]
	if !ok {
		t.Fatal(`Conditions["guarded"]: want present`)
	}
	if guarded.Name != "Guarded" {
		t.Errorf("Conditions[guarded].Name = %q, want %q", guarded.Name, "Guarded")
	}

	if !strings.Contains(rs.Guide, "Test Ruleset") {
		t.Errorf("Guide = %q, want it to contain guide.md's content", rs.Guide)
	}
}

// TestLoadMissingDirectory pins the not-a-directory rejection.
func TestLoadMissingDirectory(t *testing.T) {
	_, err := rules.Load(fixture(t, "does-not-exist"))
	if err == nil {
		t.Fatal("Load(does-not-exist): want error, got nil")
	}
}

// TestLoadRejectsFormatVersion1 loads a whole format v1 directory, which is
// refused on its format_version before anything else is read.
// VTT-1428
func TestLoadRejectsFormatVersion1(t *testing.T) {
	_, err := rules.Load(fixture(t, "invalid", "format-version-1"))
	if err == nil {
		t.Fatal("Load(invalid/format-version-1): want error, got nil")
	}
	for _, sub := range []string{"ruleset.json", `field "format_version": unsupported value "1": this loader reads format_version "5"`, "docs/adr/012-the-rules-contract.md"} {
		if !strings.Contains(err.Error(), sub) {
			t.Errorf("Load(invalid/format-version-1) error = %q, want it to contain %q", err.Error(), sub)
		}
	}
}

// TestLoadInvalidFixtures loads one fixture directory per validation rule,
// each refusal naming the offending file and the key or field that fails.
// "attack-undeclared-defense" keeps its name for a number property that a
// resolution's vs reads.
func TestLoadInvalidFixtures(t *testing.T) {
	cases := []struct {
		dir         string
		wantErrSubs []string // every substring must appear in err.Error()
	}{
		{
			dir:         "unknown-resource-ref",
			wantErrSubs: []string{"strike.json", "no_such_pool"},
		},
		{
			dir:         "undeclared-attribute",
			wantErrSubs: []string{"strike.json", "no_such_attr"},
		},
		// The two below reach checkExprRefs through its RESOURCE call sites
		// (load.go:465, :470) rather than through an ability. Inverting its
		// nil guard makes it skip every non-nil expression, and the whole
		// suite still passed: undeclared-attribute and unknown-resource-ref
		// above go through a different path entirely.
		{
			dir:         "resource-default-max-undeclared-ref",
			wantErrSubs: []string{"ruleset.json", "default_max_expr", "nosuch"},
		},
		{
			dir:         "threshold-when-undeclared-ref",
			wantErrSubs: []string{"ruleset.json", "thresholds[0].when", "nosuch_pool"},
		},
		{
			dir:         "bad-format-version",
			wantErrSubs: []string{"ruleset.json", "format_version"},
		},
		{
			dir:         "unknown-field",
			wantErrSubs: []string{"unknown field"},
		},
		{
			dir:         "duplicate-ability-id",
			wantErrSubs: []string{"duplicate ability id"},
		},
		{
			dir:         "malformed-expression",
			wantErrSubs: []string{"strike.json", "call(strike-roll).steps[0].roll", "parse error"},
		},
		{
			dir:         "threshold-undeclared-condition",
			wantErrSubs: []string{"ruleset.json", "no-such-condition"},
		},
		{
			dir:         "attack-undeclared-defense",
			wantErrSubs: []string{"strike.json", "no_such_defense"},
		},
		{
			dir:         "duplicate-condition-id",
			wantErrSubs: []string{"duplicate condition id"},
		},
		{
			dir:         "outcome-undeclared-condition",
			wantErrSubs: []string{"guard-stance.json", "no-such-condition"},
		},
		{"usage-undeclared-resource", []string{"bad.json", "usage.limited.resource", "no_such_pool"}},
		{"negative-targeting-range", []string{"bad.json", `"targeting.range": must not be negative`}},
		{"bare-ref-two-actor-position", []string{"bad.json", "bare reference"}},
		{"effect-undeclared-resource", []string{"bad.json", "steps[0].resource", "no_such_pool"}},
		{"reserved-arm-label", []string{"bad.json", "steps[1].then", "is reserved"}},
		{"scope-position-placeholder", []string{"probe.json", "scope position"}},
		{"procedure-unknown-param-kind", []string{"probe.json", "params.p", "bogus"}},
		{"binding-kind-mismatch", []string{"bad.json", "with.stat", "nope"}},
		{"procedure-unknown-placeholder", []string{"probe.json", "{nope}"}},
		// The second placeholder is the one no parameter declares: a scan that
		// stops after the first would pass it.
		{"second-placeholder-unknown", []string{"probe.json", "{nope}"}},
		{"call-missing-with", []string{"bad.json", "steps[0].with", "must be set"}},
		{"reserved-scope-word-attribute", []string{"ruleset.json", "caster", "reserved"}},
		{"reserved-scope-word-condition", []string{"bad.json", "target", "reserved"}},
		{"scoped-ref-single-actor-position", []string{"ruleset.json", "scoped reference"}},
		{"attribute-defense-name-collision", []string{"ruleset.json", "duplicate property key", "brace"}},
	}

	// Catalogue completeness, checked from the SAME table the assertions use.
	// internal/adventure has had this since its catalogue grew; internal/rules
	// did not, so three directories added 2026-08-05 had nothing to satisfy.
	// An orphaned fixture is worse than a missing one -- it looks like coverage
	// in a directory listing while no test ever loads it.
	named := map[string]bool{
		// Loaded by its OWN test rather than through this table, because it
		// asserts the format-v1 retirement message specifically. Listed here
		// so the completeness check does not read it as an orphan -- and so
		// that deleting that test makes this line the next thing to notice.
		"format-version-1": true,
	}
	for _, tc := range cases {
		named[tc.dir] = true
	}
	entries, err := os.ReadDir(filepath.Join("testdata", "invalid"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && !named[e.Name()] {
			t.Errorf("testdata/invalid/%s exists but no case names it -- nothing loads it", e.Name())
		}
	}

	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			_, err := rules.Load(fixture(t, "invalid", tc.dir))
			if err == nil {
				t.Fatalf("Load(invalid/%s): want error, got nil", tc.dir)
			}
			for _, sub := range tc.wantErrSubs {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("Load(invalid/%s) error = %q, want it to contain %q", tc.dir, err.Error(), sub)
				}
			}
		})
	}
}

// --- schema/loader-drift fixes (review fix wave): numeric/presence gaps a
// plain Go zero value can't distinguish from an author's explicit,
// legitimate zero/false. Each test below is a direct pin of one such gap;
// the generalized TestSchemaRequiredFieldsMatchLoaderEnforcement in
// schema_test.go additionally exercises these (and every other nested
// "required" the schema documents declare) structurally.

// TestLoadRejectsThresholdMissingRemoveWhenFalse: remove_when_false must be
// present in the JSON. A plain `bool` field can't tell "author wrote
// false" apart from "author omitted the key entirely" — both decode to
// Go's zero value. Omission is a fixture/authoring bug the loader must
// catch, not silently treat as false.
func TestLoadRejectsThresholdMissingRemoveWhenFalse(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "5",
  "version": "1",
  "properties": [
    {
      "key": "brawn",
      "type": "number",
      "name": "Brawn",
      "description": "The fixture's brawn."
    },
    {
      "key": "grit",
      "type": "number",
      "name": "Grit",
      "description": "The fixture's grit."
    },
    {
      "key": "guard",
      "type": "number",
      "name": "Guard",
      "description": "The fixture's guard."
    },
    {
      "key": "pool_a",
      "type": "resource",
      "name": "Pool a",
      "description": "The fixture's pool a.",
      "default_max_expr": "10 + @brawn",
      "thresholds": [
        {
          "when": "#pool_a",
          "apply_condition": "guarded"
        }
      ]
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with thresholds[].remove_when_false absent: want error, got nil")
	}
	if !strings.Contains(err.Error(), "remove_when_false") {
		t.Errorf("error = %q, want it to mention remove_when_false", err)
	}
}

// TestLoadAcceptsThresholdExplicitFalse is the companion positive case:
// an explicit `"remove_when_false": false` must still load cleanly (the
// fix targets ABSENCE, not the value false).
func TestLoadAcceptsThresholdExplicitFalse(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	dropCatalogue(t, dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "5",
  "version": "1",
  "properties": [
    {
      "key": "brawn",
      "type": "number",
      "name": "Brawn",
      "description": "The fixture's brawn."
    },
    {
      "key": "grit",
      "type": "number",
      "name": "Grit",
      "description": "The fixture's grit."
    },
    {
      "key": "guard",
      "type": "number",
      "name": "Guard",
      "description": "The fixture's guard."
    },
    {
      "key": "pool_a",
      "type": "resource",
      "name": "Pool a",
      "description": "The fixture's pool a.",
      "default_max_expr": "10 + @brawn",
      "thresholds": [
        {
          "when": "#pool_a",
          "apply_condition": "guarded",
          "remove_when_false": false
        }
      ]
    }
  ]
}`)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load with explicit remove_when_false=false: unexpected error: %v", err)
	}
	if rs.Property("pool_a").Resource.Thresholds[0].RemoveWhenFalse {
		t.Error("RemoveWhenFalse = true, want false (explicit value must round-trip)")
	}
}

// TestLoadRejectsUsageLimitedMissingCost: usage.limited.cost must be
// present. A plain `int` can't tell "author wrote 0" (a legitimate,
// free-to-use-but-still-limited ability) apart from "author omitted cost
// entirely" (almost certainly a mistake).
func TestLoadRejectsUsageLimitedMissingCost(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "abilities", "guard-stance.json"), `{
  "id": "guard-stance",
  "name": "Guard Stance",
  "usage": { "limited": { "resource": "pool_a" } },
  "targeting": { "range": 0, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "call": "apply-guarded", "with": {} }
    ] }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with usage.limited.cost absent: want error, got nil")
	}
	if !strings.Contains(err.Error(), "cost") {
		t.Errorf("error = %q, want it to mention cost", err)
	}
}

// TestLoadRejectsUsageLimitedNegativeCost: a negative cost would let
// Resolve (Task 5) GRANT the resource back on every use instead of
// spending it — economy-breaking. Must be rejected at load time, not
// discovered during play.
func TestLoadRejectsUsageLimitedNegativeCost(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "abilities", "guard-stance.json"), `{
  "id": "guard-stance",
  "name": "Guard Stance",
  "usage": { "limited": { "resource": "pool_a", "cost": -5 } },
  "targeting": { "range": 0, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "call": "apply-guarded", "with": {} }
    ] }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with usage.limited.cost = -5: want error, got nil")
	}
	if !strings.Contains(err.Error(), "cost") {
		t.Errorf("error = %q, want it to mention cost", err)
	}
}

// TestLoadAcceptsUsageLimitedZeroCost is the companion positive case: an
// explicit cost of 0 is legitimate (a limited-use-count ability that costs
// no resource points) and must still load cleanly.
func TestLoadAcceptsUsageLimitedZeroCost(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "abilities", "guard-stance.json"), `{
  "id": "guard-stance",
  "name": "Guard Stance",
  "usage": { "limited": { "resource": "pool_a", "cost": 0 } },
  "targeting": { "range": 0, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "call": "apply-guarded", "with": {} }
    ] }
  ]
}`)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("Load with usage.limited.cost = 0: unexpected error: %v", err)
	}
	if rs.Compiled["guard-stance"].Usage.Limited.Cost != 0 {
		t.Errorf("Cost = %d, want 0", rs.Compiled["guard-stance"].Usage.Limited.Cost)
	}
}

// TestLoadRejectsANumberKeyThatIsNotAnIdentifier holds VTT-1085's charset
// for a number key: "grit-bonus" would lex as a subtraction after '@'.
func TestLoadRejectsANumberKeyThatIsNotAnIdentifier(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "5",
  "version": "1",
  "properties": [
    {
      "key": "brawn",
      "type": "number",
      "name": "Brawn",
      "description": "The fixture's brawn."
    },
    {
      "key": "grit-bonus",
      "type": "number",
      "name": "Grit-bonus",
      "description": "The fixture's grit-bonus."
    },
    {
      "key": "guard",
      "type": "number",
      "name": "Guard",
      "description": "The fixture's guard."
    },
    {
      "key": "pool_a",
      "type": "resource",
      "name": "Pool a",
      "description": "The fixture's pool a.",
      "default_max_expr": "10 + @brawn",
      "thresholds": []
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal(`Load with number key "grit-bonus": want error, got nil`)
	}
	if !strings.Contains(err.Error(), "grit-bonus") {
		t.Errorf("error = %q, want it to name grit-bonus", err)
	}
}

// TestLoadRejectsAResourceKeyThatIsNotAnIdentifier: the same for a
// resource key, read after '#'.
func TestLoadRejectsAResourceKeyThatIsNotAnIdentifier(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "5",
  "version": "1",
  "properties": [
    {
      "key": "brawn",
      "type": "number",
      "name": "Brawn",
      "description": "The fixture's brawn."
    },
    {
      "key": "grit",
      "type": "number",
      "name": "Grit",
      "description": "The fixture's grit."
    },
    {
      "key": "guard",
      "type": "number",
      "name": "Guard",
      "description": "The fixture's guard."
    },
    {
      "key": "pool-a",
      "type": "resource",
      "name": "Pool-a",
      "description": "The fixture's pool-a.",
      "thresholds": []
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal(`Load with resource key "pool-a": want error, got nil`)
	}
	if !strings.Contains(err.Error(), "pool-a") {
		t.Errorf("error = %q, want it to name pool-a", err)
	}
}

// TestLoadAcceptsValidIdentifierNames is the companion positive case:
// testdata/valid's keys satisfy the charset and must keep loading.
func TestLoadAcceptsValidIdentifierNames(t *testing.T) {
	if _, err := rules.Load(fixture(t, "valid")); err != nil {
		t.Fatalf("Load(valid): unexpected error: %v", err)
	}
}

type rulesetBound struct {
	ability, condition, number, resource, branch string
}

// numberAt adds a number property under key at the front of dir's
// properties.
func numberAt(t *testing.T, dir, key string) {
	t.Helper()
	path := filepath.Join(dir, "ruleset.json")
	m := readJSONFile(t, path)
	at := map[string]any{"key": key, "type": "number", "name": "At the bound", "description": "A key at the bound."}
	m["properties"] = append([]any{at}, m["properties"].([]any)...)
	writeJSONFile(t, path, m)
}

func rulesetEdit(t *testing.T, dir, file, old, replacement string) {
	t.Helper()
	path := filepath.Join(dir, file)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s holds no %q", file, old)
	}
	writeFile(t, path, strings.ReplaceAll(string(data), old, replacement))
}

func rulesetCopy(t *testing.T, src string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ruleset")
	copyDir(t, src, dir)
	return dir
}

func rulesetAtTheBound(t *testing.T) (string, rulesetBound) {
	t.Helper()
	b := rulesetBound{
		ability:   strings.Repeat("b", 128),
		condition: strings.Repeat("é", 64),
		number:    strings.Repeat("x", 128),
		resource:  "p" + strings.Repeat("a", 127),
		branch:    strings.Repeat("m", 128),
	}
	dir := rulesetCopy(t, fixture(t, "valid"))
	for _, f := range []string{"ruleset.json", "conditions/guarded.json", "procedures/apply-guarded.json", "procedures/remove-guarded.json"} {
		rulesetEdit(t, dir, f, `"guarded"`, `"`+b.condition+`"`)
	}
	for _, f := range []string{"ruleset.json", "procedures/strike-damage.json", "abilities/guard-stance.json"} {
		rulesetEdit(t, dir, f, "pool_a", b.resource)
	}
	numberAt(t, dir, b.number)
	for _, f := range []string{"procedures/strike-roll.json", "abilities/strike.json"} {
		rulesetEdit(t, dir, f, `"miss"`, `"`+b.branch+`"`)
	}
	writeFile(t, filepath.Join(dir, "abilities", "at-the-bound.json"), `{
  "id": "`+b.ability+`",
  "name": "At The Bound",
  "usage": { "limited": { "resource": "`+b.resource+`", "cost": 1 } },
  "targeting": { "range": 0, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "call": "apply-guarded", "with": {} }
    ] }
  ]
}`)
	return dir, b
}

// VTT-624 VTT-1343
func TestARulesetWhoseIDOrNameExceedsTheBoundIsRefused(t *testing.T) {
	over := strings.Repeat("o", 129)
	for _, c := range []struct {
		name, file, field string
		edit              func(t *testing.T, dir string)
	}{
		{"ability id", "strike.json", "id", func(t *testing.T, dir string) {
			t.Helper()
			rulesetEdit(t, dir, "abilities/strike.json", `"id": "strike"`, `"id": "`+over+`"`)
		}},
		{"condition id", "guarded.json", "id", func(t *testing.T, dir string) {
			t.Helper()
			for _, f := range []string{"ruleset.json", "conditions/guarded.json", "procedures/apply-guarded.json", "procedures/remove-guarded.json"} {
				rulesetEdit(t, dir, f, `"guarded"`, `"`+strings.Repeat("é", 64)+`i"`)
			}
		}},
		{"number key", "ruleset.json", "properties[0].key", func(t *testing.T, dir string) {
			t.Helper()
			numberAt(t, dir, over)
		}},
		{"resource key", "ruleset.json", "properties[0].key", func(t *testing.T, dir string) {
			t.Helper()
			for _, f := range []string{"ruleset.json", "procedures/strike-damage.json", "abilities/guard-stance.json"} {
				rulesetEdit(t, dir, f, "pool_a", over)
			}
		}},
		{"branch label", "strike-roll.json", "steps[1].else", func(t *testing.T, dir string) {
			t.Helper()
			for _, f := range []string{"procedures/strike-roll.json", "abilities/strike.json"} {
				rulesetEdit(t, dir, f, `"miss"`, `"`+over+`"`)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := rulesetCopy(t, fixture(t, "valid"))
			c.edit(t, dir)
			_, err := rules.Load(dir)
			want := c.file + `: field "` + c.field + `": must be at most 128 bytes, got 129`
			if err == nil || !strings.HasSuffix(err.Error(), want) {
				t.Fatalf("Load = %v, want an error ending %q", err, want)
			}
		})
	}
}

// VTT-624 VTT-1343
func TestARulesetWhoseIDsAndNamesAreExactlyTheBoundLoads(t *testing.T) {
	dir, b := rulesetAtTheBound(t)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("a ruleset whose ids and names are 128 bytes was refused: %v", err)
	}
	if rs.Compiled[b.ability] == nil {
		t.Errorf("no compiled ability under the 128-byte id")
	}
	if rs.Conditions[b.condition] == nil {
		t.Errorf("no condition under the 128-byte id")
	}
	if p := rs.Property(b.number); p == nil || p.Type != rules.PropertyNumber {
		t.Errorf("no number property under the 128-byte key")
	}
	if p := rs.Property(b.resource); p == nil || p.Resource == nil {
		t.Errorf("no resource property under the 128-byte key")
	}
	if strike := rs.Compiled["strike"]; strike == nil || firstStep[rules.CompareStep](t, strike).Else != b.branch {
		t.Errorf("strike's compare step does not hold the 128-byte label")
	}
}

// VTT-624
func TestARulesetNameOfSeventyThousandBytesIsRefusedAtLoad(t *testing.T) {
	dir := rulesetCopy(t, filepath.Join("conformance", "testdata", "minimal-smoke-fail"))
	long := strings.Repeat("f", 70000)
	for _, f := range []string{"ruleset.json", "abilities/big-move.json"} {
		rulesetEdit(t, dir, f, `"focus"`, `"`+long+`"`)
	}
	_, err := rules.Load(dir)
	want := `ruleset.json: field "properties[0].key": must be at most 128 bytes, got 70000`
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Fatalf("Load = %.200v, want an error ending %q", err, want)
	}
	if len(err.Error()) >= len(dir)+128 {
		t.Fatalf("the refusal is %d bytes, want under the directory's path plus 128", len(err.Error()))
	}
}
