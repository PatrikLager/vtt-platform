package conformance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

// qadcRuleset is one ruleset directory: its properties, its one ability's
// expressions and that ability's goldens.
type qadcRuleset struct {
	props   []string
	extra   string
	stat    string
	roll    string
	vs      string
	delta   string
	goldens map[string]string
}

const (
	qadcAlfa  = `{"key": "alfa", "type": "number", "name": "A", "description": "a"}`
	qadcBravo = `{"key": "bravo", "type": "number", "name": "B", "description": "b"}`
	qadcGolf  = `{"key": "golf", "type": "number", "name": "G", "description": "g"}`
	qadcMike  = `{"key": "mike", "type": "resource", "name": "M", ` +
		`"description": "m", "default_max_expr": "4", "thresholds": []}`
	qadcStowed = `"forms": [{"key": "kilo", "name": "K", "description": "k", ` +
		`"properties": ["golf"]}], ` +
		`"places": [{"key": "pack", "name": "P", "description": "p", ` +
		`"forms": ["kilo"], "copies": true}],`
)

func qadcDerived(key string, parts ...string) string {
	var list []string
	for i := 0; i < len(parts); i += 2 {
		list = append(list,
			`{"name": "`+parts[i]+`", "expression": "`+parts[i+1]+`"}`)
	}
	return `{"key": "` + key + `", "type": "derived", "name": "N ` + key +
		`", "description": "D ` + key + `", "parts": [` +
		strings.Join(list, ", ") + `]}`
}

// qadcWrite writes rs as a ruleset directory and answers its path.
func qadcWrite(t *testing.T, rs qadcRuleset) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("mkdir for %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("ruleset.json", `{"id": "qadc", "name": "QADC", `+
		`"format_version": "3", "version": "1", `+rs.extra+
		` "properties": [`+strings.Join(rs.props, ", ")+`]}`)
	write("guide.md", "# QADC\n")
	write("atoms/reach.json", `{"id": "reach", "params": [], `+
		`"provides": ["reach"], "consumes": [], "contributes": [`+
		`{"kind": "targeting", "range": 1, "max_targets": 1}]}`)
	write("atoms/contest.json", `{"id": "contest", `+
		`"params": [{"name": "stat", "kind": "number"}], `+
		`"provides": ["swing"], "consumes": ["reach"], "contributes": [`+
		`{"kind": "resolution", "key": "swing", "roll": "`+rs.roll+
		`", "vs": "`+rs.vs+`", "branches": ["hit", "miss"]}]}`)
	write("atoms/soak.json", `{"id": "soak", "params": [], `+
		`"provides": [], "consumes": ["swing"], "contributes": [`+
		`{"kind": "outcome", "key": "swing", "branch": "hit", "effects": [`+
		`{"resource_change": {"resource": "mike", "delta_expr": "`+
		rs.delta+`"}}]}]}`)
	write("abilities/echo.json", `{"id": "echo", "name": "Echo", `+
		`"usage": "at_will", "compose": [`+
		`{"atom": "reach", "bind": {}}, `+
		`{"atom": "contest", "bind": {"stat": "`+rs.stat+`"}}, `+
		`{"atom": "soak", "bind": {}}]}`)
	for name, body := range rs.goldens {
		write("goldens/"+name+".json", body)
	}
	if loaded, err := rules.Load(dir); err == nil {
		dump, derr := conformance.DumpCompiledPower(loaded.Compiled["echo"])
		if derr != nil {
			t.Fatalf("DumpCompiledPower: %v", derr)
		}
		write("goldens/compiled/echo.json", string(dump))
	}
	return dir
}

func qadcGolden(name, actors, die, rollExpr, total, word, vs string, changes ...qadcChanged) string {
	rolls, events := "", ""
	for _, c := range changes {
		rolls += `, {"expression": "` + c.expr + `", "results": [], "total": ` +
			c.delta + `}`
		events += `, {"type": "ResourceChanged", "actor_id": "two", ` +
			`"resource": "mike", "delta": ` + c.delta + `, "new_value": ` +
			c.newValue + `, "reason": "ability:echo:hit"}`
	}
	return `{"name": "` + name + `", "ability_id": "echo", "actors": [` +
		actors + `], "actor_id": "one", "target_ids": ["two"], ` +
		`"rolls": [{"results": [` + die + `]}], "want_events": [` +
		`{"type": "AbilityUsed", "actor_id": "one", "ability_id": "echo", ` +
		`"target_ids": ["two"], "rolls": [{"expression": "` + rollExpr +
		`", "results": [` + die + `], "total": ` + total + `}` + rolls + `], ` +
		`"outcome_summary": "Echo on two: ` + word + `, rolled ` + total + `", ` +
		`"compared": [{"target_id": "two", "total": ` + vs + `}]}` + events + `]}`
}

const (
	qadcActors = `{"id": "one", "x": 0, "y": 0, ` +
		`"attributes": {"alfa": 3, "bravo": 1}, ` +
		`"resources": {"mike": {"current": 2, "max": 4}}}, ` +
		`{"id": "two", "x": 1, "y": 0, ` +
		`"attributes": {"alfa": 1, "bravo": 5}, ` +
		`"resources": {"mike": {"current": 12, "max": 12}}}`
	qadcDerivedRoll = "1d20 + @caster.quebec"
)

type qadcChanged struct{ expr, delta, newValue string }

func qadcChange(expr, delta, newValue string) qadcChanged {
	return qadcChanged{expr, delta, newValue}
}

// qadcDerivedRuleset reads quebec in the roll and the outcome and victor in
// the vs; one holds quebec 7, two holds quebec 9 and victor 26.
func qadcDerivedRuleset() qadcRuleset {
	return qadcRuleset{
		props: []string{
			qadcAlfa, qadcBravo, qadcMike,
			qadcDerived("quebec", "Base", "@alfa + 2", "Cap", "half(^mike)"),
			qadcDerived("victor",
				"Guard", "@bravo", "Lift", "@quebec", "Now", "#mike"),
		},
		stat:  "quebec",
		roll:  "1d20 + @caster.{stat}",
		vs:    "@target.victor",
		delta: "0 - @caster.quebec",
		goldens: map[string]string{
			"echo-hit": qadcGolden("echo-hit", qadcActors, "19",
				qadcDerivedRoll, "26", "hit", "26", qadcChange("0 - @caster.quebec", "-7", "5")),
			"echo-miss": qadcGolden("echo-miss", qadcActors, "18",
				qadcDerivedRoll, "25", "miss", "26"),
		},
	}
}

func qadcWantPass(t *testing.T, rs qadcRuleset) {
	t.Helper()
	if err := conformance.Run(qadcWrite(t, rs)); err != nil {
		t.Fatalf("conformance.Run = %v, want nil", err)
	}
}

// qadcWantFail asserts the run fails naming every one of names.
func qadcWantFail(t *testing.T, rs qadcRuleset, names ...string) {
	t.Helper()
	err := conformance.Run(qadcWrite(t, rs))
	if err == nil {
		t.Fatal("conformance.Run = nil, want a failure")
	}
	for _, name := range names {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("failure %q does not name %q", err, name)
		}
	}
}

// VTT-1216
func TestQADCAnAbilityReadingDerivedPropertiesPasses(t *testing.T) {
	qadcWantPass(t, qadcDerivedRuleset())
}

// A golden pins the derived values an ability reads: off by one fails.
func TestQADCAGoldenHoldsTheRunToTheDerivedValues(t *testing.T) {
	rs := qadcDerivedRuleset()
	rs.goldens["echo-hit"] = qadcGolden("echo-hit", qadcActors, "19",
		qadcDerivedRoll, "27", "hit", "26", qadcChange("0 - @caster.quebec", "-7", "5"))
	qadcWantFail(t, rs, "echo-hit")

	rs = qadcDerivedRuleset()
	rs.goldens["echo-hit"] = qadcGolden("echo-hit", qadcActors, "19",
		qadcDerivedRoll, "26", "hit", "27", qadcChange("0 - @caster.quebec", "-7", "5"))
	qadcWantFail(t, rs, "echo-hit")

	rs = qadcDerivedRuleset()
	rs.goldens["echo-hit"] = qadcGolden("echo-hit", qadcActors, "19",
		qadcDerivedRoll, "26", "hit", "26", qadcChange("0 - @caster.quebec", "-8", "4"))
	qadcWantFail(t, rs, "echo-hit")
}

// VTT-1216
func TestQADCADerivedPropertyAnAbilityReadsAbsentOnTheFixtureFails(t *testing.T) {
	rs := qadcDerivedRuleset()
	rs.props[3] = qadcDerived("quebec",
		"Base", "@alfa + 2", "Cap", "half(^mike) / (@alfa - @alfa)")
	qadcWantFail(t, rs, "quebec")
}

// VTT-1216
func TestQADCADerivedPropertyNoAbilityReadsAbsentOnTheFixtureFails(t *testing.T) {
	pass := qadcDerivedRuleset()
	pass.props = append(pass.props,
		qadcDerived("zulu", "Whole", "@alfa", "Share", "9 + (@bravo - @bravo)"))
	qadcWantPass(t, pass)

	fail := qadcDerivedRuleset()
	fail.props = append(fail.props,
		qadcDerived("zulu", "Whole", "@alfa", "Share", "9 / (@bravo - @bravo)"))
	qadcWantFail(t, fail, "zulu")
}

// VTT-1216
func TestQADCADerivedPropertyDividingByALiteralZeroFails(t *testing.T) {
	fail := qadcDerivedRuleset()
	fail.props = append(fail.props,
		qadcDerived("zulu", "Whole", "@alfa", "Share", "9 / 0"))
	qadcWantFail(t, fail, "zulu")
}

// VTT-1216
func TestQADCADerivedPropertyDividingByASumOverAnEmptyPlaceFails(t *testing.T) {
	pass := qadcDerivedRuleset()
	pass.props = append(pass.props, qadcGolf,
		qadcDerived("zulu", "Whole", "@alfa", "Share", "9 + sum(pack, golf)"))
	pass.extra = qadcStowed
	qadcWantPass(t, pass)

	fail := qadcDerivedRuleset()
	fail.props = append(fail.props, qadcGolf,
		qadcDerived("zulu", "Whole", "@alfa", "Share", "9 / sum(pack, golf)"))
	fail.extra = qadcStowed
	qadcWantFail(t, fail, "zulu")
}

// VTT-1216
func TestQADCAPartReadingAMaximumNoDefaultGivesPassesOnTheFixture(t *testing.T) {
	const november = `{"key": "november", "type": "resource", "name": "N", ` +
		`"description": "n"}`
	pass := qadcDerivedRuleset()
	pass.props = append(pass.props, november,
		qadcDerived("zulu", "Top", "^november", "Now", "#november"))
	qadcWantPass(t, pass)
}

// VTT-1216
func TestQADCAnAbsentDerivedPropertyAnotherReadsFailsTheRun(t *testing.T) {
	fail := qadcDerivedRuleset()
	fail.props = append(fail.props,
		qadcDerived("zulu", "Share", "9 / (@bravo - @bravo)"),
		qadcDerived("yankee", "Whole", "@zulu"))
	qadcWantFail(t, fail, "zulu")
}

// qadcMaxRuleset reads the maximum of mike of the caster and of the target.
func qadcMaxRuleset() qadcRuleset {
	const roll = "1d20 + ^caster.mike"
	return qadcRuleset{
		props: []string{qadcAlfa, qadcBravo, qadcMike},
		stat:  "alfa",
		roll:  roll,
		vs:    "^target.mike + @target.{stat}",
		delta: "0 - ^caster.mike",
		goldens: map[string]string{
			"echo-hit": qadcGolden("echo-hit", qadcActors, "9",
				roll, "13", "hit", "13", qadcChange("0 - ^caster.mike", "-4", "8")),
			"echo-miss": qadcGolden("echo-miss", qadcActors, "8",
				roll, "12", "miss", "13"),
		},
	}
}

// A ruleset whose ability reads ^caster.k and ^target.k passes the run.
func TestQADCAnAbilityReadingMaximaPasses(t *testing.T) {
	qadcWantPass(t, qadcMaxRuleset())
}

// A golden pins the maxima an ability reads: off by one fails.
func TestQADCAGoldenHoldsTheRunToTheMaxima(t *testing.T) {
	rs := qadcMaxRuleset()
	rs.goldens["echo-hit"] = qadcGolden("echo-hit", qadcActors, "9",
		rs.roll, "14", "hit", "13", qadcChange("0 - ^caster.mike", "-4", "8"))
	qadcWantFail(t, rs, "echo-hit")

	rs = qadcMaxRuleset()
	rs.goldens["echo-hit"] = qadcGolden("echo-hit", qadcActors, "9",
		rs.roll, "13", "hit", "13", qadcChange("0 - ^caster.mike", "-2", "10"))
	qadcWantFail(t, rs, "echo-hit")
}

// The maximum of a number is no maximum: the run fails naming the key.
func TestQADCAnAbilityReadingTheMaximumOfANumberFails(t *testing.T) {
	rs := qadcMaxRuleset()
	rs.roll = "1d20 + ^caster.alfa"
	qadcWantFail(t, rs, "alfa")
}

// VTT-1216
func TestQADCARulesetWithNoDerivedPropertyPassesAsBefore(t *testing.T) {
	const roll = "1d20 + @caster.alfa"
	rs := qadcRuleset{
		props: []string{qadcAlfa, qadcBravo, qadcMike},
		stat:  "alfa",
		roll:  "1d20 + @caster.{stat}",
		vs:    "@target.bravo",
		delta: "0 - @caster.alfa",
		goldens: map[string]string{
			"echo-hit": qadcGolden("echo-hit", qadcActors, "2",
				roll, "5", "hit", "5", qadcChange("0 - @caster.alfa", "-3", "9")),
		},
	}
	qadcWantPass(t, rs)

	rs.goldens = map[string]string{}
	qadcWantFail(t, rs, "echo")
}

// VTT-1216
func TestQADCTheCommittedRulesetsPass(t *testing.T) {
	root := filepath.Join("..", "..", "..", "rulesets")
	listed, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	ran := 0
	for _, e := range listed {
		if !e.IsDir() {
			continue
		}
		ran++
		if err := conformance.Run(filepath.Join(root, e.Name())); err != nil {
			t.Errorf("conformance.Run(%s) = %v, want nil", e.Name(), err)
		}
	}
	if ran < 2 {
		t.Fatalf("ran %d committed rulesets, want the two committed", ran)
	}
}

// VTT-1242
func TestQADCAGoldenHoldsTheRunToWhatARollWasComparedWith(t *testing.T) {
	const stated = `"compared": [{"target_id": "two", "total": 26}]`
	for name, wrong := range map[string]string{
		"another target": `"compared": [{"target_id": "one", "total": 26}]`,
		"another total":  `"compared": [{"target_id": "two", "total": 27}]`,
		"none":           `"compared": []`,
		"one too many": `"compared": [{"target_id": "two", "total": 26}, ` +
			`{"target_id": "two", "total": 26}]`,
	} {
		rs := qadcDerivedRuleset()
		golden := rs.goldens["echo-hit"]
		if strings.Count(golden, stated) != 1 {
			t.Fatalf("the fixture's golden does not state %s once: %s", stated, golden)
		}
		rs.goldens["echo-hit"] = strings.Replace(golden, stated, wrong, 1)
		if err := conformance.Run(qadcWrite(t, rs)); err == nil || !strings.Contains(err.Error(), "Compared") {
			t.Errorf("a golden stating %s: Run = %v, want a failure naming Compared", name, err)
		}
	}
}
