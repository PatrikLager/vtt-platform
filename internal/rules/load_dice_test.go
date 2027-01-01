package rules_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// TestLoadRejectsDiceInThresholdWhen pins F8: a threshold's "when" expression
// is evaluated with the live Roller (via plain Eval, not evalRecording), so
// any dice it rolls are consumed but never recorded on AbilityUsed.rolls —
// a silent violation of spec §2 decision 3's "rolled once, recorded forever"
// testimony contract. v1 restriction: reject dice in "when" at LOAD time,
// naming file+field.
func TestLoadRejectsDiceInThresholdWhen(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "7",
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
          "when": "#pool_a + 1d6",
          "apply_condition": "guarded",
          "remove_when_false": true
        }
      ]
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with dice in a threshold 'when': want error, got nil")
	}
	if !strings.Contains(err.Error(), "dice") || !strings.Contains(err.Error(), "when") {
		t.Errorf("error = %q, want it to name the 'when' field and mention dice", err.Error())
	}
}

// TestLoadRejectsDiceInDefaultMaxExpr pins F8 for the other dice-bearing
// expression position: default_max_expr must also reject dice at load time
// (same testimony/authoring rationale as the threshold "when").
func TestLoadRejectsDiceInDefaultMaxExpr(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "7",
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
      "default_max_expr": "10 + 1d6",
      "thresholds": [
        {
          "when": "#pool_a",
          "apply_condition": "guarded",
          "remove_when_false": true
        }
      ]
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with dice in default_max_expr: want error, got nil")
	}
	if !strings.Contains(err.Error(), "dice") || !strings.Contains(err.Error(), "default_max_expr") {
		t.Errorf("error = %q, want it to name the 'default_max_expr' field and mention dice", err.Error())
	}
}

// TestLoadResolutionContributionDeterministicMissingField loads many times a
// step missing more than one field: the refusal names the same one each time.
func TestLoadResolutionContributionDeterministicMissingField(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "procedures", "twomiss.json"), `{
  "id": "twomiss",
  "params": {},
  "steps": [
    { "compare": "n", "as": "x" }
  ]
}`)

	var first string
	for i := 0; i < 50; i++ {
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatalf("run %d: Load with a compare step missing four fields: want error, got nil", i)
		}
		if i == 0 {
			first = err.Error()
			continue
		}
		if err.Error() != first {
			t.Fatalf("run %d: Load = %q, but run 0 answered %q", i, err, first)
		}
	}
	if want := `twomiss.json: field "steps[0].is": must be set`; !strings.HasSuffix(first, want) {
		t.Errorf("Load = %q, want it to end %q", first, want)
	}
}

// TestLoadRejectsExpressionSizedDiceInThresholdWhen is R4's expression-sized
// counterpart to TestLoadRejectsDiceInThresholdWhen: format v2 adds
// expression-sized dice ("1d(@brawn)"), which must be rejected in a
// threshold "when" exactly like literal dice — the rolled-once-recorded-
// forever contract does not care whether the die's sides are a literal or
// an expression. Pins that the load-side ban goes through Expr.HasDice's
// expression-sized path, not just its literal-dice path.
func TestLoadRejectsExpressionSizedDiceInThresholdWhen(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "7",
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
          "when": "#pool_a + 1d(@brawn)",
          "apply_condition": "guarded",
          "remove_when_false": true
        }
      ]
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with expression-sized dice in a threshold 'when': want error, got nil")
	}
	if !strings.Contains(err.Error(), "dice") || !strings.Contains(err.Error(), "when") {
		t.Errorf("error = %q, want it to name the 'when' field and mention dice", err.Error())
	}
}

// TestLoadRejectsExpressionSizedDiceInDefaultMaxExpr is R4's expression-
// sized counterpart to TestLoadRejectsDiceInDefaultMaxExpr.
func TestLoadRejectsExpressionSizedDiceInDefaultMaxExpr(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, fixture(t, "valid"), dir)
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{
  "id": "test-ruleset",
  "name": "Test Ruleset",
  "format_version": "7",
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
      "default_max_expr": "10 + 1d(@brawn)",
      "thresholds": [
        {
          "when": "#pool_a",
          "apply_condition": "guarded",
          "remove_when_false": true
        }
      ]
    }
  ]
}`)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatal("Load with expression-sized dice in default_max_expr: want error, got nil")
	}
	if !strings.Contains(err.Error(), "dice") || !strings.Contains(err.Error(), "default_max_expr") {
		t.Errorf("error = %q, want it to name the 'default_max_expr' field and mention dice", err.Error())
	}
}
