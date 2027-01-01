package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

const (
	askingManifest = `{"id": "asking", "name": "Asking", "format_version": "6", "version": "1", "aim_by_team": true,
		"properties": [{"key": "kilo", "type": "resource", "name": "Kilo", "description": "A resource.", "thresholds": []}]}`
	askingAbility = `{"id": "golf", "name": "Golf", "usage": "at_will", "aim_at": ["enemy"],
		"targeting": {"range": 1, "max_targets": 1}, "procedure": [
		{"roll": "1d6", "as": "rolled"},
		{"input": "target", "ask": "caster", "question": "Who is next?", "range": 2, "among": "others", "aim_at": ["allied"], "as": "second"},
		{"input": "number", "ask": "dm", "question": "How much?", "at_least": "1", "at_most": "$rolled", "none": 7, "as": "spent"},
		{"input": "one", "ask": "caster", "question": "Which?", "options": [{"label": "up", "name": "Up",
			"if": {"value": "1", "is": "equal", "against": "1"}}], "none": "flat", "as": "way"},
		{"input": "several", "ask": "caster", "question": "What more?", "budget": "1",
			"options": [{"as": "more", "name": "More", "cost": "1"}]},
		{"input": "text", "ask": "caster", "question": "What is said?", "as": "said"},
		{"each": "chosen", "from": "second", "steps": [
			{"effect": "resource_change", "resource": "kilo", "by": "$spent", "on": "target"}]}]}`
	askingGolden = `{"name": "asked", "ability_id": "golf", "actors": [
			{"id": "user", "x": 0, "y": 0, "team": "red", "resources": {"kilo": {"current": 0, "max": 9}}},
			{"id": "patron", "x": 1, "y": 0, "team": "green", "resources": {"kilo": {"current": 0, "max": 9}}},
			{"id": "friend", "x": 2, "y": 0, "team": "blue", "resources": {"kilo": {"current": 0, "max": 9}}}],
		"stances": [{"team": "blue", "toward": "red", "is": "allied"}, {"team": "red", "toward": "green", "is": "enemy"}],
		"actor_id": "user", "target_ids": ["patron"], "rolls": [{"results": [4]}],
		"replies": [{"target_id": "friend"}, {"number": 3}, {"option": "up"}, {"options": ["more"]}, {"text": "Hold"}],
		"want_events": [
			{"type": "AbilityUsed", "actor_id": "user", "ability_id": "golf", "target_ids": ["patron"], "chosen_target_ids": ["friend"],
				"rolls": [{"expression": "1d6", "results": [4], "total": 4}], "outcome_summary": "Golf on patron; Golf on friend"},
			{"type": "ResourceChanged", "actor_id": "friend", "resource": "kilo", "delta": 3, "new_value": 3, "reason": "ability:golf:effect"}]}`
)

// askingDir is a ruleset whose one ability asks in five kinds, with golden.
func askingDir(t *testing.T, golden string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"ruleset.json": askingManifest, "guide.md": "# Asking\n", "abilities/golf.json": askingAbility, "goldens/asked.json": golden,
	} {
		write(name, body)
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	dump, err := conformance.DumpCompiledPower(rs.Compiled["golf"])
	if err != nil {
		t.Fatal(err)
	}
	write("goldens/compiled/golf.json", string(dump))
	return dir
}

// VTT-1442
func TestAGoldenRepliesToEachQuestionOfAUse(t *testing.T) {
	if err := conformance.Run(askingDir(t, askingGolden)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, c := range map[string]struct{ old, fresh, want string }{
		"a reply too few":   {`, {"text": "Hold"}`, ``, `asked: the use asks "What is said?", and the golden holds no reply to it`},
		"a reply too many":  {`{"text": "Hold"}`, `{"text": "Hold"}, {"text": "More"}`, "asked: the golden holds 6 replies, and the use asked for 5"},
		"a reply refused":   {`{"number": 3}`, `{"number": 5}`, "Choose a number from 1 to 4."},
		"another number":    {`{"number": 3}`, `{"number": 2}`, "ResourceChanged = "},
		"another chosen":    {`"chosen_target_ids": ["friend"],`, ``, "AbilityUsed.ChosenTargetIds = [friend], want []"},
		"another stance":    {`"is": "allied"`, `"is": "neutral"`, "This question asks for a number."},
		"a stance unspoken": {`"is": "allied"`, `"is": "friends"`, `stance "friends": must be one of "allied", "neutral", "enemy"`},
	} {
		dir := askingDir(t, strings.Replace(askingGolden, c.old, c.fresh, 1))
		if err := conformance.Run(dir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Run = %v, want %q", name, err, c.want)
		}
	}
}

// VTT-1457
func TestASmokePassTakesEveryOption(t *testing.T) {
	dir := rewritten(t, askingDir(t, askingGolden), "abilities/golf.json", `{"input": "several"`,
		`{"branch": "way", "arms": {"up": [], "flat": [{"let": "1 / 0", "as": "none"}]}}, {"input": "several"`)
	wantRunError(t, dir, `ability "golf" failed to resolve against the generated fixture actor: rules: resolve: ability "golf" let "none": rules: expr: division by zero`)
}

// Each field of an input is part of the compiled golden.
func TestACompiledInputIsPinnedWhole(t *testing.T) {
	for name, edit := range map[string][2]string{
		"the question":   {`"Who is next?"`, `"Who else?"`},
		"whom it asks":   {`"ask": "dm"`, `"ask": "caster"`},
		"its reach":      {`"range": 2`, `"range": 3`},
		"its teams":      {`["allied"]`, `["allied", "enemy"]`},
		"among":          {`"others"`, `"any"`},
		"a bound":        {`"at_least": "1"`, `"at_least": "2"`},
		"the other one":  {`"at_most": "$rolled"`, `"at_most": "$rolled + 0"`},
		"its none":       {`"none": 7`, `"none": 8`},
		"a label's none": {`"none": "flat"`, `"none": "even"`},
		"a label":        {`"label": "up"`, `"label": "down"`},
		"a name":         {`"Up"`, `"Upward"`},
		"an if":          {`"is": "equal"`, `"is": "at_least"`},
		"a cost":         {`"cost": "1"`, `"cost": "0"`},
		"a budget":       {`"budget": "1"`, `"budget": "2"`},
	} {
		dir := askingDir(t, askingGolden)
		compiled, err := os.ReadFile(filepath.Join(dir, "goldens", "compiled", "golf.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(askingAbility, edit[0]) != 1 {
			t.Fatalf("%s: the ability holds %s more or less than once", name, edit[0])
		}
		rewritten(t, dir, "abilities/golf.json", edit[0], edit[1])
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if now, err := conformance.DumpCompiledPower(rs.Compiled["golf"]); err != nil || string(now) == string(compiled) {
			t.Errorf("%s changes nothing of the compiled golden (%v)", name, err)
		}
	}
}
