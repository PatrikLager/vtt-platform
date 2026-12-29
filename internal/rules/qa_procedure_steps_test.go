package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qapsManifest = `{
  "id": "qaps", "name": "QAPS", "format_version": "4", "version": "1",
  "properties": [
    {"key": "heft", "type": "number", "name": "Heft", "description": "d"},
    {"key": "guard", "type": "number", "name": "Guard", "description": "d"},
    {"key": "tally", "type": "number", "name": "Tally", "description": "d"},
    {"key": "pool", "type": "resource", "name": "Pool", "description": "d",
     "thresholds": []},
    {"key": "vigor", "type": "resource", "name": "Vigor", "description": "d",
     "thresholds": []}
  ],
  "places": [
    {"key": "knacks", "name": "Knacks", "description": "d", "abilities": true}
  ]
}`

const qapsHead = `{"id":"probe","name":"Probe","usage":"at_will",`

const qapsAim = `"targeting":{"range":5,"max_targets":3},`

func qapsAbility(proc string) string {
	return qapsHead + qapsAim + `"procedure":` + proc + `}`
}

func qapsBase(extra ...string) map[string]string {
	files := map[string]string{
		"ruleset.json":           qapsManifest,
		"guide.md":               "# QAPS\n",
		"conditions/wobbly.json": `{"id":"wobbly","name":"Wobbly","description":"d"}`,
		"conditions/dizzy.json":  `{"id":"dizzy","name":"Dizzy","description":"d"}`,
	}
	for i := 0; i+1 < len(extra); i += 2 {
		files[extra[i]] = extra[i+1]
	}
	return files
}

func qapsFiles(proc string, extra ...string) map[string]string {
	files := qapsBase(extra...)
	files["abilities/probe.json"] = qapsAbility(proc)
	return files
}

func qapsDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qapsLoad(t *testing.T, files map[string]string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qapsDir(t, files))
	if err != nil {
		t.Fatalf("the ruleset must load, got: %v", err)
	}
	return rs
}

func qapsRefuse(t *testing.T, files map[string]string, wants ...string) {
	t.Helper()
	_, err := rules.Load(qapsDir(t, files))
	if err == nil {
		t.Fatalf("the ruleset loaded; want a refusal naming %q", wants)
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("the refusal does not name %q: %v", w, err)
		}
	}
}

type qapsCase struct {
	name  string
	good  string
	bad   string
	wants []string
	extra []string
}

func qapsRunCases(t *testing.T, cases []qapsCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qapsLoad(t, qapsFiles(c.good, c.extra...))
			wants := append([]string{"probe.json"}, c.wants...)
			qapsRefuse(t, qapsFiles(c.bad, c.extra...), wants...)
		})
	}
}

func qapsGain(by string) string {
	return `{"effect":"resource_change","resource":"pool","by":"` + by +
		`","on":"caster"}`
}

func qapsEachTarget(steps string) string {
	return `[{"each":"target","steps":[` + steps + `]}]`
}

func qapsCount(times, ceiling, steps string) string {
	return `{"each":"count","times":"` + times + `","ceiling":` + ceiling +
		`,"steps":[` + steps + `]}`
}

func qapsCompare(of, is, against string) string {
	return `{"compare":"` + of + `","is":"` + is + `","against":"` + against +
		`","then":"over","else":"under","as":"side"}`
}

func qapsBranch(over, under string) string {
	return `{"branch":"side","arms":{"over":[` + over + `],"under":[` + under +
		`]}}`
}

func qapsLet(expr, as string) string {
	return `{"let":"` + expr + `","as":"` + as + `"}`
}

func qapsRoll(expr, as string) string {
	return `{"roll":"` + expr + `","as":"` + as + `"}`
}

func qapsProc(steps ...string) string {
	return "[" + strings.Join(steps, ",") + "]"
}

type qapsDice struct{ next []int }

func (d *qapsDice) Roll(n, sides int) ([]int, int) {
	out := make([]int, n)
	total := 0
	for i := range out {
		v := 1
		if len(d.next) > 0 {
			v, d.next = d.next[0], d.next[1:]
		}
		if v > sides {
			v = sides
		}
		out[i] = v
		total += v
	}
	return out, total
}

type qapsSheet struct {
	id                 string
	heft, guard, tally int32
	pool, vigor        int32
	conditions         []string
	farAway, lacksHeft bool
}

func qapsWorld(sheets ...qapsSheet) *engine.State {
	st := engine.NewState()
	st.Scenes["room"] = engine.Scene{ID: "room", GridWidth: 90, GridHeight: 9}
	for i, s := range sheets {
		a := &vttv1.Actor{
			ActorId: s.id,
			Name:    strings.ToUpper(s.id[:1]) + s.id[1:],
			Attributes: map[string]int32{
				"heft": s.heft, "guard": s.guard, "tally": s.tally,
			},
			Resources: map[string]*vttv1.Resource{
				"pool":  {Current: s.pool, Max: 5000},
				"vigor": {Current: s.vigor, Max: 5000},
			},
			References: map[string]*vttv1.Reference{
				"probe": {EntryId: "probe", Place: "knacks"},
			},
		}
		if s.lacksHeft {
			delete(a.Attributes, "heft")
		}
		st.Actors[s.id] = a
		x := int32(i)
		if s.farAway {
			x = 80
		}
		st.Tokens["tok-"+s.id] = engine.Token{
			ID: "tok-" + s.id, SceneID: "room", ActorID: s.id, X: x,
		}
		for _, c := range s.conditions {
			st.Conditions[s.id] = append(st.Conditions[s.id],
				engine.ActorCondition{ID: c, Source: "fixture"})
		}
	}
	return st
}

func qapsCmd(targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{
		ActorId: "ann", AbilityId: "probe", TargetIds: targets,
	}
}

func qapsUse(
	t *testing.T, proc string, st *engine.State, dice []int, targets ...string,
) []*vttv1.Envelope {
	t.Helper()
	rs := qapsLoad(t, qapsFiles(proc))
	evs, err := rules.Resolve(rs, st, qapsCmd(targets...), &qapsDice{next: dice})
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	return evs
}

func qapsUsed(t *testing.T, evs []*vttv1.Envelope) *vttv1.AbilityUsed {
	t.Helper()
	var used *vttv1.AbilityUsed
	for _, e := range evs {
		if u := e.GetAbilityUsed(); u != nil {
			if used != nil {
				t.Fatalf("the batch holds more than one AbilityUsed")
			}
			used = u
		}
	}
	if used == nil {
		t.Fatalf("the batch holds no AbilityUsed")
	}
	return used
}

func qapsTrail(evs []*vttv1.Envelope) []string {
	out := []string{}
	for _, e := range evs {
		if c := e.GetResourceChanged(); c != nil {
			out = append(out, fmt.Sprintf("%s %s %+d =%d",
				c.GetActorId(), c.GetResource(), c.GetDelta(), c.GetNewValue()))
		}
		if c := e.GetConditionApplied(); c != nil {
			out = append(out, c.GetActorId()+" gains "+c.GetConditionId())
		}
		if c := e.GetConditionRemoved(); c != nil {
			out = append(out, c.GetActorId()+" loses "+c.GetConditionId())
		}
	}
	return out
}

func qapsWantTrail(t *testing.T, evs []*vttv1.Envelope, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := qapsTrail(evs); !reflect.DeepEqual(got, want) {
		t.Errorf("the batch's changes are %q, want %q", got, want)
	}
}

func qapsRollLine(r *vttv1.AbilityUsed_Roll) string {
	return fmt.Sprintf("%s|%v|%v|%d|%s", r.GetExpression(), r.GetResults(),
		r.GetSides(), r.GetTotal(), r.GetTargetId())
}

func qapsRollLines(rs []*vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, qapsRollLine(r))
	}
	return out
}

func qapsTotals(rs []*vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, fmt.Sprintf("%d@%s", r.GetTotal(), r.GetTargetId()))
	}
	return out
}

func qapsOutcomes(u *vttv1.AbilityUsed) []string {
	out := []string{}
	for _, o := range u.GetOutcomes() {
		out = append(out, fmt.Sprintf("%s %s %d",
			o.GetTargetId(), o.GetResult(), o.GetTotal()))
	}
	return out
}

func qapsSame(t *testing.T, what string, got, want []string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

var (
	qapsAnn = qapsSheet{id: "ann", heft: 7, guard: 9, tally: 3, pool: 100, vigor: 200}
	qapsBob = qapsSheet{id: "bob", heft: 2, guard: 6, tally: 1, pool: 300, vigor: 50}
	qapsCy  = qapsSheet{id: "cy", heft: 4, guard: 30, tally: 2, pool: 400, vigor: 60}
	qapsDee = qapsSheet{id: "dee", heft: 1, guard: 8, tally: 0, pool: 500, vigor: 70}
)

const qapsShared = `{"id":"shared","params":{"amount":"expr"},"steps":[
  {"effect":"resource_change","resource":"pool","by":"{amount}","on":"caster"}]}`

const qapsResulting = `{"id":"resulting","params":{},"steps":[
  {"let":"@caster.heft","as":"n"},
  {"compare":"n","is":"at_least","against":"@caster.guard",
   "then":"over","else":"under","as":"side"}],"result":"side"}`

// TestQAPSAnAbilityHoldingEachOfTheNineStepsLoads pins VTT-1360.
func TestQAPSAnAbilityHoldingEachOfTheNineStepsLoads(t *testing.T) {
	proc := qapsProc(
		qapsLet("@caster.tally + 1", "laps"),
		qapsCount("$laps", "9", qapsGain("1")),
		`{"call":"shared","with":{"amount":"2"}}`,
		`{"each":"target","steps":[`+
			qapsRoll("1d20 + @caster.heft", "swing")+`,`+
			qapsCompare("swing", "at_least", "@target.guard")+`,`+
			`{"outcome":"side","from":"swing"},`+
			`{"bands":[{"up_to":5,"label":"low"},{"label":"high"}],`+
			`"of":"swing","as":"band"},`+
			`{"branch":"band","arms":{"low":[],"high":[`+
			`{"effect":"apply_condition","condition":"wobbly","on":"target"}]}},`+
			qapsBranch(qapsGain("3"), "")+`]}`,
	)
	rs := qapsLoad(t, qapsFiles(proc, "procedures/shared.json", qapsShared))
	p := rs.Compiled["probe"]
	if p == nil {
		t.Fatalf("the loaded ruleset holds no ability probe")
	}
	if p.Targeting.Range != 5 || p.Targeting.MaxTargets != 3 {
		t.Errorf("targeting is %+v, want a reach of 5 and 3 targets", p.Targeting)
	}
}

// TestQAPSAnAbilityWithNoProcedureIsRefused pins VTT-1317.
func TestQAPSAnAbilityWithNoProcedureIsRefused(t *testing.T) {
	qapsLoad(t, qapsFiles(qapsProc(qapsGain("1"))))
	none := qapsBase("abilities/probe.json",
		qapsHead+`"targeting":{"range":5,"max_targets":3}}`)
	qapsRefuse(t, none, "probe.json", "procedure")
	qapsRefuse(t, qapsFiles(`[]`), "probe.json", "procedure")
}

// TestQAPSAStepOutsideTheNineIsRefused pins VTT-1318.
func TestQAPSAStepOutsideTheNineIsRefused(t *testing.T) {
	words := []string{
		"input", "opposed", "lookup", "emit", "delayed", "commit", "area",
		"wibble",
	}
	for _, w := range words {
		t.Run(w, func(t *testing.T) {
			good := qapsProc(qapsLet("4", "n"), qapsGain("$n"))
			qapsLoad(t, qapsFiles(good))
			bad := qapsProc(`{"`+w+`":"4","as":"n"}`, qapsGain("1"))
			qapsRefuse(t, qapsFiles(bad), "probe.json", "procedure")
		})
	}
}

// TestQAPSAnAbilityWithComposeIsRefused pins VTT-1319.
func TestQAPSAnAbilityWithComposeIsRefused(t *testing.T) {
	proc := `"procedure":` + qapsProc(qapsGain("1"))
	qapsLoad(t, qapsBase("abilities/probe.json", qapsHead+qapsAim+proc+`}`))
	both := qapsHead + qapsAim + `"compose":[{"atom":"x"}],` + proc + `}`
	qapsRefuse(t, qapsBase("abilities/probe.json", both),
		"probe.json", "compose")
	only := qapsHead + qapsAim + `"compose":[{"atom":"x"}]}`
	qapsRefuse(t, qapsBase("abilities/probe.json", only), "probe.json")
}

// TestQAPSARulesetWithAnAtomsDirectoryIsRefused pins VTT-1320.
func TestQAPSARulesetWithAnAtomsDirectoryIsRefused(t *testing.T) {
	proc := qapsProc(qapsGain("1"))
	qapsLoad(t, qapsFiles(proc))
	for _, files := range []map[string]string{
		qapsFiles(proc, "atoms/", ""),
		qapsFiles(proc, "atoms/x.json", `{"id":"x"}`),
	} {
		dir := qapsDir(t, files)
		_, err := rules.Load(dir)
		if path := filepath.Join(dir, "atoms"); err == nil ||
			!strings.Contains(err.Error(), path) {
			t.Errorf("the refusal does not name the path %q: %v", path, err)
		}
	}
}

// TestQAPSAnAbilityWithNoTargetingIsRefused pins VTT-1321.
func TestQAPSAnAbilityWithNoTargetingIsRefused(t *testing.T) {
	none := qapsHead + `"procedure":` + qapsProc(qapsGain("1")) + `}`
	qapsRefuse(t, qapsBase("abilities/probe.json", none),
		"probe.json", "targeting")
}

// TestQAPSADieOutsideARollStepIsRefused pins VTT-1322.
func TestQAPSADieOutsideARollStepIsRefused(t *testing.T) {
	against := func(expr string) string {
		return qapsEachTarget(qapsLet("@caster.heft", "n") + `,` +
			qapsCompare("n", "at_least", expr) + `,` + qapsBranch("", ""))
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "let",
			good:  qapsProc(qapsLet("2 + 4", "n"), qapsGain("$n")),
			bad:   qapsProc(qapsLet("1d4 + 4", "n"), qapsGain("$n")),
			wants: []string{"let"},
		},
		{
			name:  "compare",
			good:  against("@target.guard + 6"),
			bad:   against("@target.guard + 1d6"),
			wants: []string{"against"},
		},
		{
			name:  "effect",
			good:  qapsProc(qapsGain("4")),
			bad:   qapsProc(qapsGain("1d4")),
			wants: []string{"by"},
		},
		{
			name:  "count",
			good:  qapsProc(qapsCount("2", "3", qapsGain("1"))),
			bad:   qapsProc(qapsCount("1d2", "3", qapsGain("1"))),
			wants: []string{"times"},
		},
	})
}

// TestQAPSADieHandedToALetOfACalledProcedureIsRefused pins VTT-1322.
func TestQAPSADieHandedToALetOfACalledProcedureIsRefused(t *testing.T) {
	held := `{"id":"held","params":{"amount":"expr"},"steps":[
	  {"let":"{amount} + 1","as":"n"},
	  {"effect":"resource_change","resource":"pool","by":"$n","on":"caster"}]}`
	call := func(amount string) map[string]string {
		return qapsFiles(`[{"call":"held","with":{"amount":"`+amount+`"}}]`,
			"procedures/held.json", held)
	}
	qapsLoad(t, call("4"))
	qapsRefuse(t, call("1d4"))
}

// TestQAPSARollStepHoldingNoDieIsRefused pins VTT-1323.
func TestQAPSARollStepHoldingNoDieIsRefused(t *testing.T) {
	qapsRunCases(t, []qapsCase{{
		name:  "roll",
		good:  qapsProc(qapsRoll("1d6 + @caster.heft", "n"), qapsGain("$n")),
		bad:   qapsProc(qapsRoll("6 + @caster.heft", "n"), qapsGain("$n")),
		wants: []string{"roll"},
	}})
}

func qapsSided(arms, after string) string {
	steps := []string{
		qapsLet("@caster.heft", "first"),
		qapsCompare("first", "at_least", "@caster.guard"),
		arms,
	}
	if after != "" {
		steps = append(steps, after)
	}
	return qapsProc(steps...)
}

// TestQAPSANameBoundTwiceOnOnePathIsRefused pins VTT-1324.
func TestQAPSANameBoundTwiceOnOnePathIsRefused(t *testing.T) {
	twice := func(second string) string {
		return qapsProc(qapsLet("1", "zeta"), second, qapsGain("$zeta"))
	}
	inArm := func(as string) string {
		return qapsSided(qapsBranch(qapsLet("1", as), ""), "")
	}
	afterArm := func(as string) string {
		return qapsSided(qapsBranch(qapsLet("1", "zeta"), ""), qapsLet("2", as))
	}
	inLap := func(as string) string {
		return qapsProc(qapsLet("1", "zeta"),
			qapsCount("2", "3", qapsLet("2", as)))
	}
	compared := func(as string) string {
		return qapsProc(qapsLet("1", "zeta"),
			`{"compare":"zeta","is":"equal","against":"1","then":"over",`+
				`"else":"under","as":"`+as+`"}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "let after let",
			good:  twice(qapsLet("2", "eta")),
			bad:   twice(qapsLet("2", "zeta")),
			wants: []string{"zeta"},
		},
		{
			name:  "roll after let",
			good:  twice(qapsRoll("1d4", "eta")),
			bad:   twice(qapsRoll("1d4", "zeta")),
			wants: []string{"zeta"},
		},
		{
			name:  "in an arm",
			good:  inArm("eta"),
			bad:   inArm("first"),
			wants: []string{"first"},
		},
		{
			name:  "after an arm that bound it",
			good:  afterArm("eta"),
			bad:   afterArm("zeta"),
			wants: []string{"zeta"},
		},
		{
			name:  "in a lap",
			good:  inLap("eta"),
			bad:   inLap("zeta"),
			wants: []string{"zeta"},
		},
		{
			name:  "compare",
			good:  compared("eta"),
			bad:   compared("zeta"),
			wants: []string{"zeta"},
		},
	})
}

// TestQAPSANameReadWhereNotEveryPathBoundItIsRefused pins VTT-1325.
func TestQAPSANameReadWhereNotEveryPathBoundItIsRefused(t *testing.T) {
	afterBranch := func(under string) string {
		return qapsSided(qapsBranch(qapsLet("1", "zeta"), under),
			qapsGain("$zeta"))
	}
	bands := func(of string) string {
		return qapsProc(qapsLet("4", "eta"),
			`{"bands":[{"up_to":3,"label":"low"},{"label":"high"}],"of":"`+of+
				`","as":"band"}`)
	}
	outcome := func(from string) string {
		return qapsEachTarget(qapsRoll("1d20", "eta") + `,` +
			qapsCompare("eta", "at_least", "@target.guard") + `,` +
			`{"outcome":"side","from":"` + from + `"}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "never bound",
			good:  qapsProc(qapsLet("4", "zeta"), qapsGain("$zeta")),
			bad:   qapsProc(qapsLet("4", "eta"), qapsGain("$zeta")),
			wants: []string{"zeta"},
		},
		{
			name:  "bound by a later step",
			good:  qapsProc(qapsLet("4", "zeta"), qapsGain("$zeta")),
			bad:   qapsProc(qapsGain("$zeta"), qapsLet("4", "zeta")),
			wants: []string{"zeta"},
		},
		{
			name:  "bound by one arm of two",
			good:  afterBranch(qapsLet("2", "zeta")),
			bad:   afterBranch(""),
			wants: []string{"zeta"},
		},
		{
			name: "bound in a lap and read after it",
			good: qapsProc(qapsCount("2", "3",
				qapsLet("1", "zeta")+`,`+qapsGain("$zeta"))),
			bad: qapsProc(qapsCount("2", "3", qapsLet("1", "zeta")),
				qapsGain("$zeta")),
			wants: []string{"zeta"},
		},
		{
			name: "compare",
			good: qapsProc(qapsLet("4", "eta"),
				qapsCompare("eta", "equal", "4")),
			bad: qapsProc(qapsLet("4", "eta"),
				qapsCompare("zeta", "equal", "4")),
			wants: []string{"zeta"},
		},
		{
			name:  "bands",
			good:  bands("eta"),
			bad:   bands("zeta"),
			wants: []string{"zeta"},
		},
		{
			name:  "outcome",
			good:  outcome("eta"),
			bad:   outcome("zeta"),
			wants: []string{"zeta"},
		},
		{
			name: "roll",
			good: qapsProc(qapsLet("4", "eta"), qapsRoll("1d4 + $eta", "n"),
				qapsGain("$n")),
			bad: qapsProc(qapsLet("4", "eta"), qapsRoll("1d4 + $zeta", "n"),
				qapsGain("$n")),
			wants: []string{"zeta"},
		},
		{
			name: "times",
			good: qapsProc(qapsLet("2", "eta"),
				qapsCount("$eta", "3", qapsGain("1"))),
			bad: qapsProc(qapsLet("2", "eta"),
				qapsCount("$zeta", "3", qapsGain("1"))),
			wants: []string{"zeta"},
		},
	})
}

// TestQAPSABranchOnANameThatHoldsNoLabelIsRefused pins VTT-1326.
func TestQAPSABranchOnANameThatHoldsNoLabelIsRefused(t *testing.T) {
	on := func(binder, name string) string {
		return qapsProc(binder, qapsCompare("zeta", "equal", "4"),
			`{"branch":"`+name+`","arms":{"over":[],"under":[]}}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "a let",
			good:  on(qapsLet("4", "zeta"), "side"),
			bad:   on(qapsLet("4", "zeta"), "zeta"),
			wants: []string{"zeta"},
		},
		{
			name:  "a roll",
			good:  on(qapsRoll("1d4", "zeta"), "side"),
			bad:   on(qapsRoll("1d4", "zeta"), "zeta"),
			wants: []string{"zeta"},
		},
		{
			name:  "unbound",
			good:  on(qapsLet("4", "zeta"), "side"),
			bad:   on(qapsLet("4", "zeta"), "nobody"),
			wants: []string{"nobody"},
		},
	})
}

// TestQAPSABranchWhoseArmsAreNotItsNamesLabelsIsRefused pins VTT-1327.
func TestQAPSABranchWhoseArmsAreNotItsNamesLabelsIsRefused(t *testing.T) {
	sided := func(arms string) string {
		return qapsSided(`{"branch":"side","arms":{`+arms+`}}`, "")
	}
	banded := func(arms string) string {
		return qapsProc(qapsLet("4", "n"),
			`{"bands":[{"up_to":3,"label":"low"},{"up_to":7,"label":"mid"},`+
				`{"label":"high"}],"of":"n","as":"band"}`,
			`{"branch":"band","arms":{`+arms+`}}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "a label of a compare with no arm",
			good:  sided(`"over":[],"under":[]`),
			bad:   sided(`"over":[]`),
			wants: []string{"under"},
		},
		{
			name:  "an arm no label of a compare",
			good:  sided(`"over":[],"under":[]`),
			bad:   sided(`"over":[],"under":[],"sideways":[]`),
			wants: []string{"sideways"},
		},
		{
			name:  "a label of bands with no arm",
			good:  banded(`"low":[],"mid":[],"high":[]`),
			bad:   banded(`"low":[],"mid":[]`),
			wants: []string{"high"},
		},
		{
			name:  "an arm no label of bands",
			good:  banded(`"low":[],"mid":[],"high":[]`),
			bad:   banded(`"low":[],"mid":[],"high":[],"over":[]`),
			wants: []string{"over"},
		},
	})
}

// TestQAPSAnOutcomeFromANumberNoRollBoundIsRefused pins VTT-1328.
func TestQAPSAnOutcomeFromANumberNoRollBoundIsRefused(t *testing.T) {
	from := func(name string) string {
		return qapsEachTarget(qapsRoll("1d20", "swing") + `,` +
			qapsLet("@caster.heft", "zeta") + `,` +
			qapsCompare("swing", "at_least", "@target.guard") + `,` +
			`{"outcome":"side","from":"` + name + `"}`)
	}
	qapsRunCases(t, []qapsCase{{
		name: "a let", good: from("swing"), bad: from("zeta"),
		wants: []string{"zeta"},
	}})
}

// TestQAPSTheTargetOutsideAnEachOverTargetsIsRefused pins VTT-1329.
func TestQAPSTheTargetOutsideAnEachOverTargetsIsRefused(t *testing.T) {
	read := qapsLet("@target.guard", "n") + `,` + qapsGain("$n")
	change := `{"effect":"resource_change","resource":"pool","by":"1",` +
		`"on":"target"}`
	mark := `{"effect":"apply_condition","condition":"wobbly","on":"target"}`
	stated := qapsRoll("1d20", "swing") + `,` +
		qapsCompare("swing", "at_least", "@caster.guard") + `,` +
		`{"outcome":"side","from":"swing"}`
	cases := []qapsCase{}
	for name, steps := range map[string]string{
		"a read": read, "a change": change, "a mark": mark, "an outcome": stated,
	} {
		cases = append(cases,
			qapsCase{
				name: name + " at the top",
				good: qapsEachTarget(steps),
				bad:  qapsProc(steps),
			},
			qapsCase{
				name: name + " in a counted lap",
				good: qapsEachTarget(steps),
				bad:  qapsProc(qapsCount("2", "3", steps)),
			})
	}
	qapsRunCases(t, cases)
}

// TestQAPSAnEachOverACountNeedsALiteralCeilingOfAtLeastOne pins VTT-1330.
func TestQAPSAnEachOverACountNeedsALiteralCeilingOfAtLeastOne(t *testing.T) {
	with := func(ceiling string) string {
		return qapsProc(`{"each":"count","times":"@caster.tally",` + ceiling +
			`"steps":[` + qapsGain("1") + `]}`)
	}
	good := with(`"ceiling":1,`)
	cases := []qapsCase{}
	for name, ceiling := range map[string]string{
		"none":          ``,
		"zero":          `"ceiling":0,`,
		"below zero":    `"ceiling":-2,`,
		"a string":      `"ceiling":"3",`,
		"a fraction":    `"ceiling":2.5,`,
		"an expression": `"ceiling":"@caster.tally",`,
	} {
		cases = append(cases, qapsCase{
			name: name, good: good, bad: with(ceiling),
			wants: []string{"ceiling"},
		})
	}
	qapsRunCases(t, cases)
}

// TestQAPSACallToAnUndeclaredProcedureIsRefused pins VTT-1331.
func TestQAPSACallToAnUndeclaredProcedureIsRefused(t *testing.T) {
	qapsRunCases(t, []qapsCase{{
		name:  "call",
		good:  `[{"call":"shared","with":{"amount":"2"}}]`,
		bad:   `[{"call":"nowhere","with":{"amount":"2"}}]`,
		wants: []string{"nowhere"},
		extra: []string{"procedures/shared.json", qapsShared},
	}})
}

// TestQAPSACallThatReachesItselfIsRefused pins VTT-1332.
func TestQAPSACallThatReachesItselfIsRefused(t *testing.T) {
	proc := func(id, steps string) string {
		return `{"id":"` + id + `","params":{},"steps":[` + steps + `]}`
	}
	call := func(id string) string { return `{"call":"` + id + `","with":{}}` }
	ability := qapsProc(call("ping"))
	idle := qapsProc(qapsGain("1"))
	straight := []string{
		"procedures/ping.json", proc("ping", call("pong")),
		"procedures/pong.json", proc("pong", qapsGain("1")),
	}
	qapsLoad(t, qapsFiles(ability, straight...))

	direct := []string{"procedures/ping.json", proc("ping", call("ping"))}
	qapsRefuse(t, qapsFiles(ability, direct...), "ping")
	qapsRefuse(t, qapsFiles(idle, direct...), "ping")

	round := []string{
		"procedures/ping.json", proc("ping", call("pong")),
		"procedures/pong.json", proc("pong", call("pang")),
		"procedures/pang.json", proc("pang", call("ping")),
	}
	qapsRefuse(t, qapsFiles(ability, round...), "ping", "pong", "pang")
	qapsRefuse(t, qapsFiles(idle, round...), "ping", "pong", "pang")
}

// TestQAPSACallBindsExactlyItsProceduresParameters pins VTT-1333.
func TestQAPSACallBindsExactlyItsProceduresParameters(t *testing.T) {
	extra := []string{"procedures/shared.json", qapsShared}
	good := `[{"call":"shared","with":{"amount":"2"}}]`
	qapsRunCases(t, []qapsCase{
		{
			name: "a parameter left unbound", good: good,
			bad:   `[{"call":"shared","with":{}}]`,
			wants: []string{"amount"}, extra: extra,
		},
		{
			name: "a parameter not declared", good: good,
			bad:   `[{"call":"shared","with":{"amount":"2","bogus":"1"}}]`,
			wants: []string{"bogus"}, extra: extra,
		},
	})
}

// TestQAPSACallHoldsAsExactlyWhenItsProcedureStatesAResult pins VTT-1334.
func TestQAPSACallHoldsAsExactlyWhenItsProcedureStatesAResult(t *testing.T) {
	extra := []string{
		"procedures/shared.json", qapsShared,
		"procedures/resulting.json", qapsResulting,
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "as with no result",
			good:  `[{"call":"shared","with":{"amount":"2"}}]`,
			bad:   `[{"call":"shared","with":{"amount":"2"},"as":"got"}]`,
			wants: []string{"shared"}, extra: extra,
		},
		{
			name: "a result with no as",
			good: qapsProc(`{"call":"resulting","with":{},"as":"side"}`,
				qapsBranch("", "")),
			bad:   `[{"call":"resulting","with":{}}]`,
			wants: []string{"resulting"}, extra: extra,
		},
	})
}

// TestQAPSACallAndItsCallerReadNoneOfEachOthersNames pins VTT-1335.
func TestQAPSACallAndItsCallerReadNoneOfEachOthersNames(t *testing.T) {
	peek := func(steps string) []string {
		return []string{"procedures/peek.json",
			`{"id":"peek","params":{},"steps":[` + steps + `]}`}
	}
	call := `{"call":"peek","with":{}}`

	reads := qapsProc(qapsLet("4", "outer"), call)
	own := peek(qapsLet("5", "outer") + `,` + qapsGain("$outer"))
	qapsLoad(t, qapsFiles(reads, own...))
	qapsRefuse(t, qapsFiles(reads, peek(qapsGain("$outer"))...), "outer")

	inner := peek(qapsLet("5", "hidden") + `,` + qapsGain("$hidden"))
	qapsLoad(t, qapsFiles(
		qapsProc(call, qapsLet("4", "hidden"), qapsGain("$hidden")), inner...))
	qapsRefuse(t, qapsFiles(qapsProc(call, qapsGain("$hidden")), inner...),
		"probe.json", "hidden")
}

// TestQAPSACompareWhoseAgainstReadsABoundNameIsRefused pins VTT-1356.
func TestQAPSACompareWhoseAgainstReadsABoundNameIsRefused(t *testing.T) {
	against := func(expr string) string {
		return qapsEachTarget(qapsRoll("1d20", "swing") + `,` +
			qapsLet("@caster.heft", "zeta") + `,` +
			qapsCompare("swing", "at_least", expr) + `,` + qapsBranch("", ""))
	}
	qapsRunCases(t, []qapsCase{
		{
			name:  "a let",
			good:  against("@target.guard + 2"),
			bad:   against("@target.guard + $zeta"),
			wants: []string{"against", "zeta"},
		},
		{
			name:  "a roll",
			good:  against("@target.guard"),
			bad:   against("$swing"),
			wants: []string{"against", "swing"},
		},
	})
}

// TestQAPSALabelLongerThanTheBoundIsRefused pins VTT-1343.
func TestQAPSALabelLongerThanTheBoundIsRefused(t *testing.T) {
	with := func(label string) string {
		return qapsProc(qapsLet("4", "n"),
			`{"compare":"n","is":"equal","against":"4","then":"`+label+
				`","else":"under","as":"side"}`,
			`{"branch":"side","arms":{"`+label+`":[],"under":[]}}`)
	}
	qapsRunCases(t, []qapsCase{{
		name: "then",
		good: with(strings.Repeat("a", 128)),
		bad:  with(strings.Repeat("a", 129)),
	}})
}

// TestQAPSBandsAscendAndTheLastIsUnbounded pins VTT-1361.
func TestQAPSBandsAscendAndTheLastIsUnbounded(t *testing.T) {
	with := func(bands string) string {
		return qapsProc(qapsLet("4", "n"),
			`{"bands":[`+bands+`],"of":"n","as":"band"}`,
			`{"branch":"band","arms":{"low":[],"mid":[],"high":[]}}`)
	}
	low, mid := `{"up_to":3,"label":"low"},`, `{"up_to":7,"label":"mid"},`
	good := with(low + mid + `{"label":"high"}`)
	qapsRunCases(t, []qapsCase{
		{
			name: "descending", good: good,
			bad: with(`{"up_to":7,"label":"low"},{"up_to":3,"label":"mid"},` +
				`{"label":"high"}`),
		},
		{
			name: "the last bounded", good: good,
			bad: with(low + mid + `{"up_to":9,"label":"high"}`),
		},
		{
			name: "an earlier band unbounded", good: good,
			bad: with(`{"label":"low"},` + mid + `{"label":"high"}`),
		},
	})
}

// TestQAPSAClosedWordOutsideItsListIsRefused pins VTT-1362.
func TestQAPSAClosedWordOutsideItsListIsRefused(t *testing.T) {
	compare := func(is string) string {
		return qapsProc(qapsLet("4", "n"), qapsCompare("n", is, "4"),
			qapsBranch("", ""))
	}
	effect := func(word string) string {
		return qapsEachTarget(`{"effect":"` + word +
			`","condition":"wobbly","on":"target"}`)
	}
	on := func(who string) string {
		return qapsEachTarget(`{"effect":"apply_condition",` +
			`"condition":"wobbly","on":"` + who + `"}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name: "a sixth comparison", good: compare("less_than"),
			bad: compare("not_equal"), wants: []string{"is"},
		},
		{
			name: "a fourth effect", good: effect("remove_condition"),
			bad: effect("toggle_condition"), wants: []string{"effect"},
		},
		{
			name: "a third bearer", good: on("caster"), bad: on("bystander"),
			wants: []string{"on"},
		},
	})
}

// TestQAPSRollBindsItsTotalAndIsOneRecordedRoll pins VTT-1340.
func TestQAPSRollBindsItsTotalAndIsOneRecordedRoll(t *testing.T) {
	proc := qapsEachTarget(qapsRoll("2d6 + @caster.heft", "sum") + `,` +
		`{"effect":"resource_change","resource":"pool","by":"0 - $sum",` +
		`"on":"target"}`)
	evs := qapsUse(t, proc, qapsWorld(qapsAnn, qapsBob), []int{3, 5}, "bob")
	used := qapsUsed(t, evs)
	qapsSame(t, "rolls", qapsRollLines(used.GetRolls()),
		[]string{"2d6 + @caster.heft|[3 5]|[6 6]|15|bob"})
	qapsWantTrail(t, evs, "bob pool -15 =285")
	if len(used.GetRolls()) != 1 {
		return
	}
	ops := []string{}
	for _, o := range used.GetRolls()[0].GetOperands() {
		ops = append(ops, fmt.Sprintf("%s %s %s %d",
			o.GetScope(), o.GetKind(), o.GetKey(), o.GetValue()))
	}
	qapsSame(t, "operands", ops, []string{"SCOPE_CASTER KIND_NUMBER heft 7"})
}

// TestQAPSLetBindsANumberAndRollsNothing pins VTT-1342 and VTT-1355.
func TestQAPSLetBindsANumberAndRollsNothing(t *testing.T) {
	proc := qapsProc(qapsLet("@caster.heft + @caster.tally - 1", "n"),
		qapsGain("$n"))
	evs := qapsUse(t, proc, qapsWorld(qapsAnn, qapsBob), nil, "bob")
	used := qapsUsed(t, evs)
	qapsWantTrail(t, evs, "ann pool +9 =109")
	qapsSame(t, "rolls", qapsRollLines(used.GetRolls()), nil)
	qapsSame(t, "outcomes", qapsOutcomes(used), nil)
	if got := used.GetCompared(); len(got) != 1 || got[0].GetTotal() != 9 ||
		len(got[0].GetResults()) != 0 {
		t.Errorf("compared is %v, want one entry of 9 holding no die", got)
	}
}

// TestQAPSCompareBindsThenOrElseByEachOfItsFiveComparisons pins VTT-1336.
func TestQAPSCompareBindsThenOrElseByEachOfItsFiveComparisons(t *testing.T) {
	hefts := []int32{7, 5, 3}
	want := map[string][]bool{
		"at_least":  {true, true, false},
		"more_than": {true, false, false},
		"at_most":   {false, true, true},
		"less_than": {false, false, true},
		"equal":     {false, true, false},
	}
	for is, thens := range want {
		for i, heft := range hefts {
			t.Run(fmt.Sprintf("%d %s 5", heft, is), func(t *testing.T) {
				proc := qapsEachTarget(qapsLet("@caster.heft", "n") + `,` +
					qapsCompare("n", is, "@target.guard") + `,` +
					qapsBranch(qapsGain("11"), qapsGain("23")))
				ann, bob := qapsAnn, qapsBob
				ann.heft, bob.guard = heft, 5
				evs := qapsUse(t, proc, qapsWorld(ann, bob), nil, "bob")
				line := "ann pool +23 =123"
				if thens[i] {
					line = "ann pool +11 =111"
				}
				qapsWantTrail(t, evs, line)
				qapsSame(t, "compared", qapsTotals(qapsUsed(t, evs).GetCompared()),
					[]string{fmt.Sprintf("%d@bob", heft), "5@bob"})
			})
		}
	}
}

// TestQAPSBandsBindsTheLabelOfTheFirstBandItsNumberFallsIn pins VTT-1337.
func TestQAPSBandsBindsTheLabelOfTheFirstBandItsNumberFallsIn(t *testing.T) {
	proc := qapsProc(qapsLet("@caster.heft", "n"),
		`{"bands":[{"up_to":3,"label":"low"},{"up_to":7,"label":"mid"},`+
			`{"label":"high"}],"of":"n","as":"band"}`,
		`{"branch":"band","arms":{"low":[`+qapsGain("11")+`],"mid":[`+
			qapsGain("23")+`],"high":[`+qapsGain("37")+`]}}`)
	for heft, delta := range map[int32]int{
		-4: 11, 3: 11, 4: 23, 7: 23, 8: 37, 900: 37,
	} {
		t.Run(fmt.Sprint(heft), func(t *testing.T) {
			ann := qapsAnn
			ann.heft = heft
			evs := qapsUse(t, proc, qapsWorld(ann, qapsBob), nil, "bob")
			qapsWantTrail(t, evs, fmt.Sprintf("ann pool %+d =%d", delta, 100+delta))
		})
	}
}

func qapsContest(is string) string {
	return qapsEachTarget(qapsRoll("1d20 + @caster.heft", "swing") + `,` +
		qapsCompare("swing", is, "@target.guard") + `,` +
		`{"outcome":"side","from":"swing"},` +
		qapsBranch(`{"effect":"resource_change","resource":"pool",`+
			`"by":"0 - 2","on":"target"}`, ""))
}

// TestQAPSOutcomeStatesATargetsLabelAndItsNumber pins VTT-1341 and VTT-1344.
func TestQAPSOutcomeStatesATargetsLabelAndItsNumber(t *testing.T) {
	st := qapsWorld(qapsAnn, qapsBob, qapsCy)
	evs := qapsUse(t, qapsContest("at_least"), st, []int{10, 4}, "bob", "cy")
	used := qapsUsed(t, evs)
	qapsSame(t, "outcomes", qapsOutcomes(used),
		[]string{"bob over 17", "cy under 11"})
	qapsSame(t, "rolls", qapsRollLines(used.GetRolls()), []string{
		"1d20 + @caster.heft|[10]|[20]|17|bob",
		"1d20 + @caster.heft|[4]|[20]|11|cy",
	})
	qapsSame(t, "compared", qapsTotals(used.GetCompared()),
		[]string{"6@bob", "30@cy"})
	qapsWantTrail(t, evs, "bob pool -2 =298")
}

// TestQAPSTheSummaryStatesLabelAndNumberAndNothingCompared pins VTT-1357.
func TestQAPSTheSummaryStatesLabelAndNumberAndNothingCompared(t *testing.T) {
	st := qapsWorld(qapsAnn, qapsBob, qapsCy)
	evs := qapsUse(t, qapsContest("at_least"), st, []int{10, 4}, "bob", "cy")
	sum := qapsUsed(t, evs).GetOutcomeSummary()
	for _, w := range []string{"Probe", "over", "17", "under", "11"} {
		if !strings.Contains(sum, w) {
			t.Errorf("the summary %q does not state %q", sum, w)
		}
	}
	for _, w := range []string{"6", "30"} {
		if strings.Contains(sum, w) {
			t.Errorf("the summary %q states %q, a number compared with", sum, w)
		}
	}
	if i, j := strings.Index(sum, "over"), strings.Index(sum, "under"); i > j {
		t.Errorf("the summary %q states the second target first", sum)
	}
}

// TestQAPSEffectChangesMarksAndUnmarksTheTargetOrTheUser pins item 2, effect.
func TestQAPSEffectChangesMarksAndUnmarksTheTargetOrTheUser(t *testing.T) {
	effect := func(word, on string) string {
		return `{"effect":"` + word + `","condition":"` +
			map[string]string{"apply_condition": "wobbly",
				"remove_condition": "dizzy"}[word] + `","on":"` + on + `"}`
	}
	proc := qapsEachTarget(
		`{"effect":"resource_change","resource":"vigor","by":"0 - 4",` +
			`"on":"target"},` + qapsGain("3") + `,` +
			effect("apply_condition", "target") + `,` +
			effect("remove_condition", "caster") + `,` +
			effect("apply_condition", "caster") + `,` +
			effect("remove_condition", "target"))
	ann, bob := qapsAnn, qapsBob
	ann.conditions, bob.conditions = []string{"dizzy"}, []string{"dizzy"}
	evs := qapsUse(t, proc, qapsWorld(ann, bob), nil, "bob")
	qapsWantTrail(t, evs,
		"bob vigor -4 =46", "ann pool +3 =103", "bob gains wobbly",
		"ann loses dizzy", "ann gains wobbly", "bob loses dizzy")
	qapsSame(t, "rolls", qapsRollLines(qapsUsed(t, evs).GetRolls()), nil)
}

// TestQAPSBranchRunsTheArmItsNameHoldsAndNoOther pins item 2, branch.
func TestQAPSBranchRunsTheArmItsNameHoldsAndNoOther(t *testing.T) {
	proc := qapsEachTarget(qapsRoll("1d20", "swing") + `,` +
		qapsCompare("swing", "more_than", "@target.guard") + `,` +
		qapsBranch(qapsRoll("1d4", "a")+`,`+qapsGain("$a"),
			qapsRoll("1d8", "b")+`,`+qapsGain("0 - $b")))
	st := qapsWorld(qapsAnn, qapsBob, qapsCy)
	evs := qapsUse(t, proc, st, []int{7, 3, 19, 6}, "bob", "cy")
	qapsWantTrail(t, evs, "ann pool +3 =103", "ann pool -6 =97")
	qapsSame(t, "rolls", qapsRollLines(qapsUsed(t, evs).GetRolls()), []string{
		"1d20|[7]|[20]|7|bob", "1d4|[3]|[4]|3|bob",
		"1d20|[19]|[20]|19|cy", "1d8|[6]|[8]|6|cy",
	})
}

// TestQAPSEachRunsItsStepsOncePerTargetInTheUsesOrder pins VTT-1366.
func TestQAPSEachRunsItsStepsOncePerTargetInTheUsesOrder(t *testing.T) {
	proc := qapsEachTarget(`{"effect":"resource_change","resource":"vigor",` +
		`"by":"0 - @target.heft","on":"target"}`)
	st := qapsWorld(qapsAnn, qapsBob, qapsCy, qapsDee)
	evs := qapsUse(t, proc, st, nil, "cy", "dee", "bob")
	qapsWantTrail(t, evs,
		"cy vigor -4 =56", "dee vigor -1 =69", "bob vigor -2 =48")
}

func qapsCounted(ceiling string) string {
	return qapsProc(qapsGain("40"),
		qapsCount("@caster.tally", ceiling, qapsGain("2")))
}

// TestQAPSEachRunsItsStepsAStatedNumberOfTimes pins VTT-1367.
func TestQAPSEachRunsItsStepsAStatedNumberOfTimes(t *testing.T) {
	for tally, want := range map[int32][]string{
		0: {"ann pool +40 =140"},
		3: {"ann pool +40 =140", "ann pool +2 =142", "ann pool +2 =144",
			"ann pool +2 =146"},
		5: {"ann pool +40 =140", "ann pool +2 =142", "ann pool +2 =144",
			"ann pool +2 =146", "ann pool +2 =148", "ann pool +2 =150"},
	} {
		t.Run(fmt.Sprint(tally), func(t *testing.T) {
			ann := qapsAnn
			ann.tally = tally
			evs := qapsUse(t, qapsCounted("5"), qapsWorld(ann, qapsBob), nil, "bob")
			qapsWantTrail(t, evs, want...)
		})
	}
}

func qapsWantRefused(
	t *testing.T, proc string, st *engine.State, targets ...string,
) string {
	t.Helper()
	rs := qapsLoad(t, qapsFiles(proc))
	dice := &qapsDice{next: []int{2, 2, 2, 2, 2, 2}}
	evs, err := rules.Resolve(rs, st, qapsCmd(targets...), dice)
	if err == nil {
		t.Fatalf("the use resolved to %q; want it refused", qapsTrail(evs))
	}
	if len(evs) != 0 {
		t.Errorf("the refused use appends %d events", len(evs))
	}
	return err.Error()
}

// TestQAPSACountOutsideZeroToItsCeilingRefusesTheUse pins VTT-1338.
func TestQAPSACountOutsideZeroToItsCeilingRefusesTheUse(t *testing.T) {
	for _, tally := range []int32{6, 77, -1, -30} {
		t.Run(fmt.Sprint(tally), func(t *testing.T) {
			ann := qapsAnn
			ann.tally = tally
			qapsWantRefused(t, qapsCounted("5"), qapsWorld(ann, qapsBob), "bob")
		})
	}
}

// TestQAPSALaterStepReadsWhatAnEarlierOneChanged pins VTT-1339.
func TestQAPSALaterStepReadsWhatAnEarlierOneChanged(t *testing.T) {
	proc := qapsProc(qapsGain("0 - 4"), qapsLet("#caster.pool", "now"),
		`{"effect":"resource_change","resource":"vigor","by":"$now",`+
			`"on":"caster"}`)
	evs := qapsUse(t, proc, qapsWorld(qapsAnn, qapsBob), nil, "bob")
	qapsWantTrail(t, evs, "ann pool -4 =96", "ann vigor +96 =296")
}

// TestQAPSASecondLapReadsWhatTheFirstDid pins VTT-1339.
func TestQAPSASecondLapReadsWhatTheFirstDid(t *testing.T) {
	ann := qapsAnn
	ann.pool = 3
	counted := qapsProc(qapsCount("3", "4", qapsGain("#caster.pool")))
	evs := qapsUse(t, counted, qapsWorld(ann, qapsBob), nil, "bob")
	qapsWantTrail(t, evs, "ann pool +3 =6", "ann pool +6 =12", "ann pool +12 =24")

	targets := qapsEachTarget(qapsGain("#caster.pool + @target.heft"))
	evs = qapsUse(t, targets, qapsWorld(ann, qapsBob, qapsCy), nil, "bob", "cy")
	qapsWantTrail(t, evs, "ann pool +5 =8", "ann pool +12 =20")
}

// TestQAPSTheRecordHoldsEachStepRunInTheOrderRun pins VTT-1340 to 1342, VTT-1368.
func TestQAPSTheRecordHoldsEachStepRunInTheOrderRun(t *testing.T) {
	proc := qapsProc(
		qapsRoll("1d4", "first"),
		qapsLet("@caster.tally + 40", "base"),
		`{"each":"target","steps":[`+
			qapsRoll("1d20 + $first", "swing")+`,`+
			qapsCompare("swing", "more_than", "@target.guard")+`,`+
			`{"outcome":"side","from":"swing"},`+
			qapsLet("#target.vigor - 1", "seen")+`,`+
			`{"effect":"resource_change","resource":"vigor","by":"0 - $seen",`+
			`"on":"target"}]}`,
		qapsRoll("1d6", "last"),
		qapsGain("$last + $base"),
	)
	bob, cy := qapsBob, qapsCy
	bob.guard, cy.guard = 12, 12
	st := qapsWorld(qapsAnn, bob, cy)
	evs := qapsUse(t, proc, st, []int{3, 9, 15, 5}, "bob", "cy")
	used := qapsUsed(t, evs)
	qapsSame(t, "rolls", qapsRollLines(used.GetRolls()), []string{
		"1d4|[3]|[4]|3|", "1d20 + $first|[9]|[20]|12|bob",
		"1d20 + $first|[15]|[20]|18|cy", "1d6|[5]|[6]|5|",
	})
	qapsSame(t, "outcomes", qapsOutcomes(used),
		[]string{"bob under 12", "cy over 18"})
	for _, c := range used.GetCompared() {
		if len(c.GetResults()) != 0 {
			t.Errorf("a compared entry holds dice: %v", c)
		}
	}
	qapsSame(t, "compared", qapsTotals(used.GetCompared()),
		[]string{"43@", "12@bob", "49@bob", "12@cy", "59@cy"})
	qapsWantTrail(t, evs,
		"bob vigor -49 =1", "cy vigor -59 =1", "ann pool +48 =148")
}

const qapsDrain = `{"id":"drain","params":{"amount":"expr","stat":"number",
  "store":"resource","mark":"condition"},"steps":[
  {"roll":"1d8 + @caster.{stat}","as":"got"},
  {"let":"{amount} + $got","as":"sum"},
  {"effect":"resource_change","resource":"{store}","by":"0 - $sum",
   "on":"target"},
  {"effect":"apply_condition","condition":"{mark}","on":"target"},
  {"compare":"got","is":"at_least","against":"@target.guard",
   "then":"over","else":"under","as":"landed"}],"result":"landed"}`

// TestQAPSCallRunsAProcedureWithItsParametersBound pins item 2, call.
func TestQAPSCallRunsAProcedureWithItsParametersBound(t *testing.T) {
	proc := qapsEachTarget(`{"call":"drain","with":{` +
		`"amount":"@caster.tally + 2","stat":"heft","store":"vigor",` +
		`"mark":"wobbly"},"as":"side"},` +
		qapsBranch(qapsGain("11"), qapsGain("23")))
	files := qapsFiles(proc, "procedures/drain.json", qapsDrain)
	for dice, gain := range map[int]string{
		6: "ann pool +11 =111", 1: "ann pool +23 =123",
	} {
		t.Run(fmt.Sprint(dice), func(t *testing.T) {
			rs := qapsLoad(t, files)
			bob := qapsBob
			bob.guard = 13
			evs, err := rules.Resolve(rs, qapsWorld(qapsAnn, bob), qapsCmd("bob"),
				&qapsDice{next: []int{dice}})
			if err != nil {
				t.Fatalf("the use must resolve, got: %v", err)
			}
			got := dice + 7
			qapsWantTrail(t, evs,
				fmt.Sprintf("bob vigor %+d =%d", -(5+got), 50-5-got),
				"bob gains wobbly", gain)
			qapsSame(t, "rolls", qapsRollLines(qapsUsed(t, evs).GetRolls()),
				[]string{fmt.Sprintf("1d8 + @caster.heft|[%d]|[8]|%d|bob", dice, got)})
		})
	}
}

// TestQAPSAnExpressionHandedToAProcedureGoesInParenthesized pins VTT-1365.
func TestQAPSAnExpressionHandedToAProcedureGoesInParenthesized(t *testing.T) {
	cast := `{"id":"cast","params":{"amount":"expr"},"steps":[
	  {"roll":"{amount}","as":"got"},
	  {"effect":"resource_change","resource":"pool","by":"$got","on":"caster"}]}`
	proc := `[{"call":"cast","with":{"amount":"1d4 + @caster.tally"}}]`
	rs := qapsLoad(t, qapsFiles(proc, "procedures/cast.json", cast))
	evs, err := rules.Resolve(rs, qapsWorld(qapsAnn, qapsBob), qapsCmd("bob"),
		&qapsDice{next: []int{2}})
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	qapsWantTrail(t, evs, "ann pool +5 =105")
	rolls := qapsUsed(t, evs).GetRolls()
	if len(rolls) != 1 || rolls[0].GetExpression() != "(1d4 + @caster.tally)" {
		t.Errorf("rolls are %v, want one of (1d4 + @caster.tally)", rolls)
	}
}

// TestQAPSACalledProcedureRunsWithNamesOfItsOwn pins VTT-1335.
func TestQAPSACalledProcedureRunsWithNamesOfItsOwn(t *testing.T) {
	own := `{"id":"own","params":{},"steps":[
	  {"let":"40","as":"zeta"},
	  {"effect":"resource_change","resource":"vigor","by":"$zeta",
	   "on":"caster"}]}`
	proc := qapsProc(qapsLet("9", "zeta"), `{"call":"own","with":{}}`,
		qapsGain("$zeta"))
	rs := qapsLoad(t, qapsFiles(proc, "procedures/own.json", own))
	evs, err := rules.Resolve(rs, qapsWorld(qapsAnn, qapsBob), qapsCmd("bob"),
		&qapsDice{})
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	qapsWantTrail(t, evs, "ann vigor +40 =240", "ann pool +9 =109")
}

// TestQAPSARefusedUseAppendsNothingWhateverStepRefusedIt pins VTT-1359.
func TestQAPSARefusedUseAppendsNothingWhateverStepRefusedIt(t *testing.T) {
	late := qapsProc(qapsGain("3"), qapsRoll("1d6", "n"), qapsGain("$n"),
		qapsCount("@caster.tally", "2", qapsGain("1")))
	qapsWantRefused(t, late, qapsWorld(qapsAnn, qapsBob), "bob")

	reads := qapsProc(qapsGain("3"),
		`{"each":"target","steps":[`+qapsRoll("1d6 + @target.heft", "n")+`,`+
			qapsGain("$n")+`]}`)
	cy := qapsCy
	cy.lacksHeft = true
	st := qapsWorld(qapsAnn, qapsBob, cy)
	msg := strings.ToLower(qapsWantRefused(t, reads, st, "bob", "cy"))
	for _, w := range []string{"probe", "cy", "heft"} {
		if !strings.Contains(msg, w) {
			t.Errorf("the refusal does not name %q: %s", w, msg)
		}
	}
	qapsUse(t, reads, qapsWorld(qapsAnn, qapsBob, qapsCy), []int{2, 2},
		"bob", "cy")
}

// TestQAPSCostThenReachThenAMissingNumberRefuseInThatOrder pins VTT-1359.
func TestQAPSCostThenReachThenAMissingNumberRefuseInThatOrder(t *testing.T) {
	ability := `{"id":"probe","name":"Probe",` +
		`"usage":{"limited":{"resource":"vigor","cost":30}},` + qapsAim +
		`"procedure":` + qapsEachTarget(
		qapsLet("@target.heft", "n")+`,`+qapsGain("$n")) + `}`
	rs := qapsLoad(t, qapsBase("abilities/probe.json", ability))
	refusal := func(broke, far, lacks bool) string {
		t.Helper()
		ann, bob := qapsAnn, qapsBob
		if broke {
			ann.vigor = 20
		}
		bob.farAway, bob.lacksHeft = far, lacks
		evs, err := rules.Resolve(rs, qapsWorld(ann, bob), qapsCmd("bob"),
			&qapsDice{})
		if broke || far || lacks {
			if err == nil || len(evs) != 0 {
				t.Fatalf("want a refusal appending nothing, got %v and %q",
					err, qapsTrail(evs))
			}
			return err.Error()
		}
		if err != nil {
			t.Fatalf("the use must resolve, got: %v", err)
		}
		return ""
	}
	refusal(false, false, false)
	cost, reach, number := refusal(true, false, false),
		refusal(false, true, false), refusal(false, false, true)
	if cost == reach || cost == number || reach == number {
		t.Fatalf("the three refusals are not three: %q, %q, %q",
			cost, reach, number)
	}
	for name, c := range map[string]struct{ got, want string }{
		"cost before reach":           {refusal(true, true, false), cost},
		"cost before a number":        {refusal(true, false, true), cost},
		"cost before both":            {refusal(true, true, true), cost},
		"reach before a number":       {refusal(false, true, true), reach},
		"a number alone names itself": {number, number},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", name, c.got, c.want)
		}
	}
}

func qapsArms(over, under, after string) string {
	steps := []string{
		qapsRoll("1d20", "swing"),
		qapsCompare("swing", "at_least", "@caster.guard"),
		qapsBranch(over, under),
	}
	if after != "" {
		steps = append(steps, after)
	}
	return qapsProc(steps...)
}

func qapsRehearse(t *testing.T, proc string, swing int) (resolved, rehearsed error) {
	t.Helper()
	rs := qapsLoad(t, qapsFiles(proc))
	st := qapsWorld(qapsAnn, qapsBob)
	_, resolved = rules.Resolve(rs, st, qapsCmd("bob"),
		&qapsDice{next: []int{swing}})
	rehearsed = rules.Rehearse(rs, qapsWorld(qapsAnn, qapsBob), qapsCmd("bob"),
		&qapsDice{next: []int{swing}})
	return resolved, rehearsed
}

// TestQAPSARehearsalRunsTheArmAUseDoesNotTake pins VTT-1358.
func TestQAPSARehearsalRunsTheArmAUseDoesNotTake(t *testing.T) {
	over := qapsCount("@caster.tally", "2", qapsGain("1"))
	fine := qapsCount("@caster.tally", "3", qapsGain("1"))
	deep, deepFine := qapsInner(over), qapsInner(fine)
	for name, c := range map[string]struct {
		proc             string
		swing            int
		resolve, rehears bool
	}{
		"the arm not taken refuses":   {qapsArms("", over, ""), 15, true, false},
		"the arm taken refuses":       {qapsArms("", over, ""), 4, false, false},
		"the other arm not taken":     {qapsArms(over, "", ""), 4, true, false},
		"neither arm refuses, over":   {qapsArms("", fine, ""), 15, true, true},
		"neither arm refuses, under":  {qapsArms(fine, "", ""), 4, true, true},
		"an arm inside an arm":        {qapsArms("", deep, ""), 15, true, false},
		"an arm inside an arm, fine":  {qapsArms("", deepFine, ""), 15, true, true},
		"an arm of a branch past one": {qapsTwice(over), 15, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			resolved, rehearsed := qapsRehearse(t, c.proc, c.swing)
			if (resolved == nil) != c.resolve {
				t.Errorf("Resolve answers %v", resolved)
			}
			if (rehearsed == nil) != c.rehears {
				t.Errorf("Rehearse answers %v", rehearsed)
			}
		})
	}
}

func qapsInner(under string) string {
	return qapsLet("@caster.heft", "m") + `,` +
		`{"compare":"m","is":"less_than","against":"@caster.guard",` +
		`"then":"near","else":"wide","as":"gap"},` +
		`{"branch":"gap","arms":{"near":[],"wide":[` + under + `]}}`
}

func qapsTwice(under string) string {
	return qapsProc(
		qapsRoll("1d20", "swing"),
		qapsCompare("swing", "at_least", "@caster.guard"),
		qapsBranch("", ""),
		qapsLet("@caster.heft", "m"),
		`{"compare":"m","is":"less_than","against":"@caster.guard",`+
			`"then":"near","else":"wide","as":"gap"}`,
		`{"branch":"gap","arms":{"near":[],"wide":[`+under+`]}}`,
	)
}

// TestQAPSARehearsedArmLeavesNothingForTheArmTaken pins VTT-1358.
func TestQAPSARehearsedArmLeavesNothingForTheArmTaken(t *testing.T) {
	after := qapsCount("#caster.pool - 98", "4", qapsGain("1"))
	leak := qapsGain("100")
	for name, c := range map[string]struct {
		proc  string
		swing int
	}{
		"under not taken": {qapsArms("", leak, after), 15},
		"over not taken":  {qapsArms(leak, "", after), 4},
	} {
		t.Run(name, func(t *testing.T) {
			resolved, rehearsed := qapsRehearse(t, c.proc, c.swing)
			if resolved != nil || rehearsed != nil {
				t.Errorf("Resolve answers %v and Rehearse %v; want neither refused",
					resolved, rehearsed)
			}
		})
	}
}

// TestQAPSARehearsalOfARefusedUseIsRefusedTheSame pins VTT-1358.
func TestQAPSARehearsalOfARefusedUseIsRefusedTheSame(t *testing.T) {
	proc := qapsProc(qapsCount("@caster.tally", "2", qapsGain("1")))
	resolved, rehearsed := qapsRehearse(t, proc, 4)
	if resolved == nil || rehearsed == nil {
		t.Fatalf("Resolve answers %v and Rehearse %v; want both refused",
			resolved, rehearsed)
	}
	if resolved.Error() != rehearsed.Error() {
		t.Errorf("Rehearse refuses with %q, Resolve with %q", rehearsed, resolved)
	}
}

// TestQAPSEachRollStepRunInALapIsOneRecordedRoll pins VTT-1340.
func TestQAPSEachRollStepRunInALapIsOneRecordedRoll(t *testing.T) {
	proc := qapsProc(qapsCount("@caster.tally", "4",
		qapsRoll("1d6", "r")+`,`+qapsGain("$r")))
	st := qapsWorld(qapsAnn, qapsBob)
	evs := qapsUse(t, proc, st, []int{2, 5, 4, 6}, "bob")
	qapsWantTrail(t, evs, "ann pool +2 =102", "ann pool +5 =107",
		"ann pool +4 =111")
	qapsSame(t, "rolls", qapsRollLines(qapsUsed(t, evs).GetRolls()),
		[]string{"1d6|[2]|[6]|2|", "1d6|[5]|[6]|5|", "1d6|[4]|[6]|4|"})
}

// TestQAPSAStepIsExactlyOneOfTheNineAndHoldsItsOwnFields pins VTT-1363, VTT-1318.
func TestQAPSAStepIsExactlyOneOfTheNineAndHoldsItsOwnFields(t *testing.T) {
	good := qapsProc(qapsRoll("1d4", "n"), qapsGain("$n"))
	qapsRunCases(t, []qapsCase{
		{
			name: "two of the nine", good: good,
			bad: qapsProc(`{"roll":"1d4","let":"4","as":"n"}`, qapsGain("$n")),
		},
		{
			name: "a field of no step", good: good,
			bad: qapsProc(`{"roll":"1d4","as":"n","note":"x"}`, qapsGain("$n")),
		},
	})
}

// TestQAPSALabelAUsesReasonsHoldIsRefused pins VTT-1364.
func TestQAPSALabelAUsesReasonsHoldIsRefused(t *testing.T) {
	with := func(label string) string {
		return qapsProc(qapsLet("4", "n"),
			`{"compare":"n","is":"equal","against":"4","then":"`+label+
				`","else":"under","as":"side"}`,
			`{"branch":"side","arms":{"`+label+`":[],"under":[]}}`)
	}
	qapsRunCases(t, []qapsCase{
		{name: "usage", good: with("usages"), bad: with("usage")},
		{name: "effect", good: with("effects"), bad: with("effect")},
	})
}

// TestQAPSACallHandsItsProcedureNoneOfItsCallersNames pins VTT-1335, VTT-1356.
func TestQAPSACallHandsItsProcedureNoneOfItsCallersNames(t *testing.T) {
	bar := `{"id":"bar","params":{"bar":"expr"},"steps":[
	  {"let":"@caster.heft","as":"n"},
	  {"compare":"n","is":"at_least","against":"{bar}",
	   "then":"over","else":"under","as":"side"}],"result":"side"}`
	sum := `{"id":"sum","params":{"amount":"expr"},"steps":[
	  {"let":"{amount} + 1","as":"n"},
	  {"effect":"resource_change","resource":"pool","by":"$n","on":"caster"}]}`
	extra := []string{"procedures/bar.json", bar, "procedures/sum.json", sum}
	against := func(expr string) string {
		return qapsProc(qapsRoll("1d20", "zeta"),
			`{"call":"bar","with":{"bar":"`+expr+`"},"as":"side"}`,
			qapsBranch("", ""))
	}
	amount := func(expr string) string {
		return qapsProc(qapsRoll("1d20", "zeta"),
			`{"call":"sum","with":{"amount":"`+expr+`"}}`)
	}
	qapsRunCases(t, []qapsCase{
		{
			name: "into an against", good: against("@caster.guard"),
			bad: against("$zeta"), wants: []string{"zeta"}, extra: extra,
		},
		{
			name: "into a let", good: amount("@caster.guard"),
			bad: amount("$zeta"), wants: []string{"zeta"}, extra: extra,
		},
	})
}

// TestQAPSACallBindsANumberItsProcedureStatesAsItsResult pins VTT-1335.
func TestQAPSACallBindsANumberItsProcedureStatesAsItsResult(t *testing.T) {
	num := `{"id":"num","params":{},"steps":[
	  {"roll":"1d6 + 30","as":"got"}],"result":"got"}`
	proc := qapsProc(`{"call":"num","with":{},"as":"mine"}`, qapsGain("$mine"))
	rs := qapsLoad(t, qapsFiles(proc, "procedures/num.json", num))
	evs, err := rules.Resolve(rs, qapsWorld(qapsAnn, qapsBob), qapsCmd("bob"),
		&qapsDice{next: []int{4}})
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	qapsWantTrail(t, evs, "ann pool +34 =134")
	qapsRefuse(t, qapsFiles(
		qapsProc(`{"call":"num","with":{},"as":"side"}`, qapsBranch("", "")),
		"procedures/num.json", num), "probe.json", "side")
}

// TestQAPSALapStatingTwoOutcomesRecordsBothInTheOrderRun pins VTT-1341.
func TestQAPSALapStatingTwoOutcomesRecordsBothInTheOrderRun(t *testing.T) {
	head := qapsRoll("1d20", "swing") + `,` +
		qapsCompare("swing", "at_least", "@target.guard") + `,`
	state := `{"outcome":"side","from":"swing"}`
	arms := qapsEachTarget(head + qapsBranch(state, state))
	evs := qapsUse(t, arms, qapsWorld(qapsAnn, qapsBob), []int{10}, "bob")
	qapsSame(t, "outcomes", qapsOutcomes(qapsUsed(t, evs)),
		[]string{"bob over 10"})

	second := `{"compare":"swing","is":"less_than","against":"@target.guard",` +
		`"then":"short","else":"clear","as":"reach"},` +
		`{"outcome":"reach","from":"swing"}`
	twice := qapsEachTarget(head + state + `,` + second)
	evs = qapsUse(t, twice, qapsWorld(qapsAnn, qapsBob), []int{10}, "bob")
	used := qapsUsed(t, evs)
	qapsSame(t, "outcomes", qapsOutcomes(used),
		[]string{"bob over 10", "bob clear 10"})
	sum := used.GetOutcomeSummary()
	i := strings.Index(sum, "over, rolled 10")
	j := strings.Index(sum, "clear, rolled 10")
	if i < 0 || j < 0 || i > j {
		t.Errorf("the summary %q does not state both outcomes in the order run", sum)
	}
}

// TestQAPSALaterStepReadsAConditionAsAnEarlierOneLeftIt pins VTT-1339.
func TestQAPSALaterStepReadsAConditionAsAnEarlierOneLeftIt(t *testing.T) {
	mark := func(word string) string {
		return `{"effect":"` + word + `","condition":"wobbly","on":"target"}`
	}
	proc := qapsEachTarget(mark("apply_condition") + `,` +
		mark("apply_condition") + `,` + mark("remove_condition") + `,` +
		mark("apply_condition"))
	evs := qapsUse(t, proc, qapsWorld(qapsAnn, qapsBob), nil, "bob")
	qapsWantTrail(t, evs,
		"bob gains wobbly", "bob loses wobbly", "bob gains wobbly")
}
