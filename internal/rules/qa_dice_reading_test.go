package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qadrdManifest = `{
  "id": "qadr", "name": "QADR", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "d"},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "d"},
    {"key": "echo", "type": "resource", "name": "Echo", "description": "d",
     "thresholds": []},
    {"key": "foxtrot", "type": "resource", "name": "Foxtrot",
     "description": "d", "thresholds": []}
  ],
  "places": [
    {"key": "knacks", "name": "Knacks", "description": "d", "abilities": true}
  ]
}`

func qadrdAbility(id, proc string) string {
	return `{"id":"` + id + `","name":"N","usage":"at_will",` +
		`"targeting":{"range":5,"max_targets":3},"procedure":` + proc + `}`
}

func qadrdFiles(proc string, extra ...string) map[string]string {
	files := map[string]string{
		"ruleset.json":         qadrdManifest,
		"guide.md":             "# QADR\n",
		"abilities/probe.json": qadrdAbility("probe", proc),
	}
	for i := 0; i+1 < len(extra); i += 2 {
		files[extra[i]] = extra[i+1]
	}
	return files
}

func qadrdDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qadrdLoad(t *testing.T, files map[string]string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qadrdDir(t, files))
	if err != nil {
		t.Fatalf("the ruleset must load, got: %v", err)
	}
	return rs
}

func qadrdRefuse(t *testing.T, files map[string]string, wants ...string) {
	t.Helper()
	_, err := rules.Load(qadrdDir(t, files))
	if err == nil {
		t.Errorf("the ruleset loaded; want a refusal naming %q", wants)
		return
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("the refusal does not name %q: %v", w, err)
		}
	}
}

func qadrdProc(steps ...string) string {
	return "[" + strings.Join(steps, ",") + "]"
}

func qadrdRoll(expr, as string) string {
	return `{"roll":"` + expr + `","as":"` + as + `"}`
}

func qadrdLet(expr, as string) string {
	return `{"let":"` + expr + `","as":"` + as + `"}`
}

func qadrdGain(by, on string) string {
	return `{"effect":"resource_change","resource":"echo","by":"` + by +
		`","on":"` + on + `"}`
}

func qadrdEachTarget(steps ...string) string {
	return `{"each":"target","steps":[` + strings.Join(steps, ",") + `]}`
}

func qadrdCount(times, ceiling string, steps ...string) string {
	return `{"each":"count","times":"` + times + `","ceiling":` + ceiling +
		`,"steps":[` + strings.Join(steps, ",") + `]}`
}

func qadrdCompare(of, is, against string) string {
	return `{"compare":"` + of + `","is":"` + is + `","against":"` + against +
		`","then":"over","else":"under","as":"side"}`
}

func qadrdBranch(over, under string) string {
	return `{"branch":"side","arms":{"over":[` + over + `],"under":[` + under +
		`]}}`
}

type qadrdDice struct {
	next  []int
	calls int
}

func (d *qadrdDice) Roll(n, sides int) ([]int, int) {
	d.calls++
	out := make([]int, n)
	total := 0
	for i := range out {
		v := 1
		if len(d.next) > 0 {
			v, d.next = d.next[0], d.next[1:]
		}
		out[i] = v
		total += v
	}
	return out, total
}

type qadrdSheet struct {
	id          string
	alfa, bravo int32
	echo        int32
}

var (
	qadrdAnn = qadrdSheet{id: "ann", alfa: 3, bravo: 4, echo: 100}
	qadrdBob = qadrdSheet{id: "bob", alfa: 5, bravo: 2, echo: 300}
	qadrdCy  = qadrdSheet{id: "cy", alfa: 1, bravo: 6, echo: 400}
)

func qadrdWorld(sheets ...qadrdSheet) *engine.State {
	st := engine.NewState()
	st.Scenes["room"] = engine.Scene{ID: "room", GridWidth: 90, GridHeight: 9}
	for i, s := range sheets {
		st.Actors[s.id] = &vttv1.Actor{
			ActorId:    s.id,
			Name:       strings.ToUpper(s.id[:1]) + s.id[1:],
			Attributes: map[string]int32{"alfa": s.alfa, "bravo": s.bravo},
			Resources: map[string]*vttv1.Resource{
				"echo":    {Current: s.echo, Max: 5000},
				"foxtrot": {Current: 0, Max: 5000},
			},
			References: map[string]*vttv1.Reference{
				"probe":  {EntryId: "probe", Place: "knacks"},
				"second": {EntryId: "second", Place: "knacks"},
			},
		}
		st.Tokens["tok-"+s.id] = engine.Token{
			ID: "tok-" + s.id, SceneID: "room", ActorID: s.id, X: int32(i),
		}
	}
	return st
}

func qadrdCmd(ability string, targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{
		ActorId: "ann", AbilityId: ability, TargetIds: targets,
	}
}

// qadrdRun resolves a use of probe by ann in a world of ann, bob and cy.
func qadrdRun(
	t *testing.T, files map[string]string, dice []int, targets ...string,
) ([]*vttv1.Envelope, error) {
	t.Helper()
	rs := qadrdLoad(t, files)
	st := qadrdWorld(qadrdAnn, qadrdBob, qadrdCy)
	return rules.Resolve(rs, st, qadrdCmd("probe", targets...),
		&qadrdDice{next: dice})
}

func qadrdUse(
	t *testing.T, proc string, dice []int, targets ...string,
) []*vttv1.Envelope {
	t.Helper()
	evs, err := qadrdRun(t, qadrdFiles(proc), dice, targets...)
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	return evs
}

func qadrdUsed(t *testing.T, evs []*vttv1.Envelope) *vttv1.AbilityUsed {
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

// qadrdDeltas is each change of a resource in evs, as actor, key and delta.
func qadrdDeltas(evs []*vttv1.Envelope) []string {
	out := []string{}
	for _, e := range evs {
		if c := e.GetResourceChanged(); c != nil {
			out = append(out, fmt.Sprintf("%s %s %+d",
				c.GetActorId(), c.GetResource(), c.GetDelta()))
		}
	}
	return out
}

func qadrdOperands(ops []*vttv1.AbilityUsed_Operand) string {
	parts := []string{}
	for _, o := range ops {
		parts = append(parts, fmt.Sprintf("%s/%s/%s=%d",
			o.GetScope(), o.GetKind(), o.GetKey(), o.GetValue()))
	}
	return strings.Join(parts, ",")
}

// qadrdReadings is each reading of r as expression, value, target, operands.
func qadrdReadings(r *vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, g := range r.GetReadings() {
		out = append(out, fmt.Sprintf("%s = %d @%s [%s]", g.GetExpression(),
			g.GetValue(), g.GetTargetId(), qadrdOperands(g.GetOperands())))
	}
	return out
}

// qadrdRead resolves a use by ann that rolls roll under golf, binds reading
// under kilo and gains kilo and a thousand, and answers what kilo held. It
// holds the roller to one call per dice term and the record to that value.
func qadrdRead(t *testing.T, roll string, dice []int, reading string) int {
	t.Helper()
	proc := qadrdProc(
		qadrdRoll(roll, "golf"),
		qadrdLet(reading, "kilo"),
		qadrdGain("$kilo + 1000", "caster"),
	)
	rs := qadrdLoad(t, qadrdFiles(proc))
	st := qadrdWorld(qadrdAnn, qadrdBob, qadrdCy)
	roller := &qadrdDice{next: dice}
	evs, err := rules.Resolve(rs, st, qadrdCmd("probe", "bob"), roller)
	if err != nil {
		t.Fatalf("%s: the use must resolve, got: %v", reading, err)
	}
	if want := strings.Count(roll, "d"); roller.calls != want {
		t.Errorf("%s: the roller was asked %d times, want %d", reading,
			roller.calls, want)
	}
	var got int32
	n := 0
	for _, e := range evs {
		if c := e.GetResourceChanged(); c != nil {
			got = c.GetDelta() - 1000
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%s: %d changes, want one: %v", reading, n, qadrdDeltas(evs))
	}
	u := qadrdUsed(t, evs)
	if len(u.GetRolls()) != 1 {
		t.Fatalf("%s: %d rolls on record, want one", reading, len(u.GetRolls()))
	}
	for _, g := range u.GetRolls()[0].GetReadings() {
		if g.GetExpression() == reading && g.GetValue() != got {
			t.Errorf("%s: the record says %d, the let held %d", reading,
				g.GetValue(), got)
		}
	}
	return int(got)
}

type qadrdWant struct {
	reading string
	want    int
}

func qadrdCheckReads(t *testing.T, roll string, dice []int, wants []qadrdWant) {
	t.Helper()
	for _, w := range wants {
		if got := qadrdRead(t, roll, dice, w.reading); got != w.want {
			t.Errorf("%s of %v rolled for %s is %d, want %d", w.reading, dice,
				roll, got, w.want)
		}
	}
}

// VTT-1389
func TestQADRDAReadingReadsTheDiceAndTheNameReadsTheTotal(t *testing.T) {
	qadrdCheckReads(t, "4d6 + 2", []int{6, 2, 5, 3}, []qadrdWant{
		{"sum($golf)", 16},
		{"count($golf)", 4},
		{"max($golf)", 6},
		{"min($golf)", 2},
		{"count($golf where face at_least 5)", 2},
		{"sum($golf where rank at_most 3)", 14},
		{"count($golf where face equal 1)", 0},
		{"$golf", 18},
		{"$golf - sum($golf)", 2},
	})
}

// VTT-1389
func TestQADRDEachComparisonWordPicksByFace(t *testing.T) {
	qadrdCheckReads(t, "5d6", []int{6, 2, 5, 3, 5}, []qadrdWant{
		{"count($golf where face at_least 5)", 3},
		{"sum($golf where face at_least 5)", 16},
		{"max($golf where face at_least 5)", 6},
		{"min($golf where face at_least 5)", 5},
		{"count($golf where face more_than 5)", 1},
		{"sum($golf where face more_than 5)", 6},
		{"count($golf where face at_most 3)", 2},
		{"sum($golf where face at_most 3)", 5},
		{"max($golf where face at_most 3)", 3},
		{"min($golf where face at_most 3)", 2},
		{"count($golf where face less_than 3)", 1},
		{"sum($golf where face less_than 3)", 2},
		{"max($golf where face less_than 6)", 5},
		{"count($golf where face equal 5)", 2},
		{"sum($golf where face equal 5)", 10},
		{"min($golf where face more_than 2)", 3},
	})
}

// VTT-1389 VTT-1390
func TestQADRDEachComparisonWordPicksByRank(t *testing.T) {
	qadrdCheckReads(t, "5d6", []int{6, 2, 5, 3, 5}, []qadrdWant{
		{"sum($golf where rank at_most 2)", 11},
		{"count($golf where rank at_most 2)", 2},
		{"min($golf where rank at_most 2)", 5},
		{"sum($golf where rank less_than 2)", 6},
		{"count($golf where rank less_than 2)", 1},
		{"sum($golf where rank at_least 4)", 5},
		{"max($golf where rank at_least 4)", 3},
		{"count($golf where rank at_least 4)", 2},
		{"sum($golf where rank more_than 4)", 2},
		{"count($golf where rank more_than 4)", 1},
		{"sum($golf where rank equal 1)", 6},
		{"sum($golf where rank equal 2)", 5},
		{"sum($golf where rank equal 3)", 5},
		{"sum($golf where rank equal 4)", 3},
		{"sum($golf where rank equal 5)", 2},
		{"count($golf where rank equal 3)", 1},
		{"count($golf where rank at_most 5)", 5},
		{"count($golf where rank more_than 5)", 0},
		{"count($golf where rank less_than 1)", 0},
	})
}

// VTT-1390
func TestQADRDDiceThatShowTheSameAreRankedApart(t *testing.T) {
	qadrdCheckReads(t, "3d6", []int{5, 5, 2}, []qadrdWant{
		{"sum($golf where rank at_most 2)", 10},
		{"sum($golf where rank at_most 1)", 5},
		{"count($golf where rank equal 1)", 1},
		{"count($golf where rank equal 2)", 1},
		{"sum($golf where rank equal 3)", 2},
	})
	qadrdCheckReads(t, "4d6", []int{4, 4, 4, 4}, []qadrdWant{
		{"count($golf where rank at_most 3)", 3},
		{"sum($golf where rank at_most 3)", 12},
		{"count($golf where rank equal 4)", 1},
	})
	qadrdCheckReads(t, "3d6", []int{2, 5, 5}, []qadrdWant{
		{"sum($golf where rank at_most 1)", 5},
		{"sum($golf where rank at_least 3)", 2},
	})
}

// VTT-1391
func TestQADRDAReadingOverNoDieIsZero(t *testing.T) {
	qadrdCheckReads(t, "4d6 + 2", []int{6, 2, 5, 3}, []qadrdWant{
		{"sum($golf where face equal 1)", 0},
		{"count($golf where face equal 1)", 0},
		{"max($golf where face equal 1)", 0},
		{"min($golf where face equal 1)", 0},
		{"min($golf where rank more_than 4)", 0},
		{"max($golf where face more_than 6)", 0},
		{"7 + min($golf where face less_than 2)", 7},
	})
}

// VTT-1391
func TestQADRDDividingByACountOfNoDiceRefusesTheUse(t *testing.T) {
	steps := func(divisor string) string {
		return qadrdProc(
			qadrdRoll("4d6", "golf"),
			qadrdLet("sum($golf) / count($golf where face "+divisor+")", "kilo"),
			qadrdGain("$kilo + 1000", "caster"),
		)
	}
	evs, err := qadrdRun(t, qadrdFiles(steps("at_least 5")),
		[]int{6, 2, 5, 3}, "bob")
	if err != nil {
		t.Fatalf("a sum over a count of two must resolve, got: %v", err)
	}
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "ann echo +1008" {
		t.Errorf("sixteen over two: changes %v, want ann echo +1008", got)
	}
	evs, err = qadrdRun(t, qadrdFiles(steps("equal 1")), []int{6, 2, 5, 3}, "bob")
	if err == nil {
		t.Errorf("a sum over a count of no dice resolved: %v", qadrdDeltas(evs))
	}
	if len(evs) != 0 {
		t.Errorf("a refused use appends %d events, want none", len(evs))
	}
}

// VTT-1389
func TestQADRDARollOfTwoSizesIsOneListOfDice(t *testing.T) {
	qadrdCheckReads(t, "2d4 + 1d10 + 3", []int{3, 4, 9}, []qadrdWant{
		{"sum($golf)", 16},
		{"count($golf)", 3},
		{"max($golf)", 9},
		{"min($golf)", 3},
		{"sum($golf where rank equal 1)", 9},
		{"sum($golf where rank at_least 2)", 7},
		{"count($golf where face more_than 3)", 2},
		{"$golf", 19},
	})
	qadrdCheckReads(t, "1d10 + 2d4", []int{2, 4, 3}, []qadrdWant{
		{"sum($golf where rank at_most 2)", 7},
		{"min($golf)", 2},
		{"sum($golf where rank equal 3)", 2},
	})
}

// VTT-1389 VTT-1401
func TestQADRDAConditionEndsAtTheReadingsBracket(t *testing.T) {
	qadrdCheckReads(t, "4d6", []int{6, 2, 5, 3}, []qadrdWant{
		{"count($golf where face at_least 2 + 3)", 2},
		{"count($golf where face at_least 5) + 1", 3},
		{"count($golf where face at_least 5) * sum($golf where rank at_most 2)", 22},
		{"sum($golf) - min($golf)", 14},
		{"count($golf where face at_least (1 + 1) * 2)", 2},
	})
}

type qadrdCase struct {
	name  string
	proc  string
	wants []string
	extra []string
}

func qadrdLoads(t *testing.T, cases []qadrdCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadrdLoad(t, qadrdFiles(c.proc, c.extra...))
		})
	}
}

func qadrdRefused(t *testing.T, cases []qadrdCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qadrdRefuse(t, qadrdFiles(c.proc, c.extra...), c.wants...)
		})
	}
}

const (
	qadrdPool    = `{"roll":"4d6","as":"golf"}`
	qadrdThree   = `{"let":"3","as":"kilo"}`
	qadrdOneGain = `{"effect":"resource_change","resource":"echo","by":"1",` +
		`"on":"caster"}`
	qadrdNumb = `{"id":"numb","params":{},"steps":[{"let":"4","as":"out"}],` +
		`"result":"out"}`
	qadrdTally = `{"id":"tally","params":{"thrown":"roll"},"steps":[` +
		`{"let":"count($thrown where face at_least 5) * 100 + $thrown",` +
		`"as":"out"}],"result":"out"}`
	qadrdAmount = `{"id":"amount","params":{"amount":"expr"},"steps":[` +
		`{"let":"{amount} + 1","as":"out"}],"result":"out"}`
)

// VTT-1388
func TestQADRDAReadingStandsInALetAByAndATimes(t *testing.T) {
	qadrdLoads(t, []qadrdCase{
		{name: "a let", proc: qadrdProc(qadrdPool,
			qadrdLet("sum($golf where rank at_most 3)", "kilo"))},
		{name: "a by", proc: qadrdProc(qadrdPool,
			qadrdGain("count($golf where face at_least 5)", "caster"))},
		{name: "a times", proc: qadrdProc(qadrdPool,
			qadrdCount("count($golf where face at_least 5)", "4",
				qadrdOneGain))},
		{name: "a by in a lap over targets", proc: qadrdProc(qadrdPool,
			qadrdEachTarget(qadrdGain("0 - max($golf)", "target")))},
		{name: "a let in an arm", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "10"),
			qadrdBranch(qadrdLet("min($golf)", "kilo"), ""))},
		{name: "a roll in a lap read in that lap", proc: qadrdProc(
			qadrdEachTarget(qadrdPool, qadrdLet("count($golf)", "kilo")))},
		{name: "a roll in each arm read after the branch", proc: qadrdProc(
			qadrdRoll("1d20", "first"),
			qadrdCompare("first", "at_least", "10"),
			qadrdBranch(qadrdRoll("2d6", "golf"), qadrdRoll("3d6", "golf")),
			qadrdLet("count($golf)", "kilo"))},
	})
}

// VTT-1388
func TestQADRDATimesRunsAsManyLapsAsItsReadingCounts(t *testing.T) {
	proc := qadrdProc(qadrdPool,
		qadrdCount("count($golf where face at_least 5)", "4", qadrdOneGain))
	evs := qadrdUse(t, proc, []int{6, 2, 5, 3}, "bob")
	if got := qadrdDeltas(evs); len(got) != 2 {
		t.Errorf("two dice of five or more: changes %v, want two", got)
	}
	evs = qadrdUse(t, proc, []int{1, 2, 4, 3}, "bob")
	if got := qadrdDeltas(evs); len(got) != 0 {
		t.Errorf("no die of five or more: changes %v, want none", got)
	}
	over := qadrdProc(qadrdPool, qadrdCount("sum($golf)", "4", qadrdOneGain))
	evs, err := qadrdRun(t, qadrdFiles(over), []int{6, 2, 5, 3}, "bob")
	if err == nil || len(evs) != 0 {
		t.Errorf("a times of sixteen above a ceiling of four: err %v, %d events",
			err, len(evs))
	}
}

// VTT-1388
func TestQADRDARollInEachArmIsReadAfterTheBranchAsTheArmTakenRolled(
	t *testing.T,
) {
	proc := qadrdProc(
		qadrdRoll("1d20", "first"),
		qadrdCompare("first", "at_least", "10"),
		qadrdBranch(qadrdRoll("2d6", "golf"), qadrdRoll("3d6", "golf")),
		qadrdGain("count($golf) * 100 + sum($golf)", "caster"))
	evs := qadrdUse(t, proc, []int{15, 6, 4}, "bob")
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "ann echo +210" {
		t.Errorf("the over arm's two dice: changes %v, want ann echo +210", got)
	}
	evs = qadrdUse(t, proc, []int{3, 6, 4, 1}, "bob")
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "ann echo +311" {
		t.Errorf("the under arm's three dice: changes %v, want ann echo +311",
			got)
	}
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 || len(rolls[0].GetReadings()) != 0 ||
		len(rolls[1].GetReadings()) != 2 {
		t.Errorf("the readings stand under another roll than the arm's: %v",
			rolls)
	}
}

// VTT-1393
func TestQADRDAReadingStandsNowhereElse(t *testing.T) {
	const manifestHead = `{
  "id": "qadr", "name": "QADR", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "d"},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "d"},
    {"key": "foxtrot", "type": "resource", "name": "Foxtrot",
     "description": "d", "thresholds": []},`
	const manifestTail = `
  ],
  "places": [
    {"key": "knacks", "name": "Knacks", "description": "d", "abilities": true}
  ]
}`
	plain := qadrdProc(qadrdPool, qadrdLet("count($golf)", "kilo"))
	qadrdRefused(t, []qadrdCase{
		{name: "a roll step", proc: qadrdProc(qadrdPool,
			qadrdRoll("1d6 + count($golf)", "hotel")),
			wants: []string{"probe.json", "roll"}},
		{name: "a roll step's count of dice", proc: qadrdProc(qadrdPool,
			qadrdRoll("(count($golf where face at_least 5))d6", "hotel")),
			wants: []string{"probe.json", "roll"}},
		{name: "an against", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "count($golf where face equal 6)"),
			qadrdBranch("", "")),
			wants: []string{"probe.json", "against"}},
		{name: "a value handed to an expr parameter", proc: qadrdProc(qadrdPool,
			`{"call":"amount","with":{"amount":"count($golf)"},"as":"lima"}`),
			extra: []string{"procedures/amount.json", qadrdAmount},
			wants: []string{"probe.json"}},
		{name: "a default_max_expr", proc: plain,
			extra: []string{"ruleset.json", manifestHead + `
    {"key": "echo", "type": "resource", "name": "Echo", "description": "d",
     "default_max_expr": "count($golf)", "thresholds": []}` + manifestTail},
			wants: []string{"ruleset.json", "default_max_expr"}},
		{name: "a threshold's when", proc: plain,
			extra: []string{
				"conditions/wobbly.json",
				`{"id":"wobbly","name":"Wobbly","description":"d"}`,
				"ruleset.json", manifestHead + `
    {"key": "echo", "type": "resource", "name": "Echo", "description": "d",
     "thresholds": [{"when": "count($golf)", "apply_condition": "wobbly",
       "remove_when_false": true}]}` + manifestTail},
			wants: []string{"ruleset.json"}},
		{name: "a derived property's part", proc: plain,
			extra: []string{"ruleset.json", manifestHead + `
    {"key": "echo", "type": "resource", "name": "Echo", "description": "d",
     "thresholds": []},
    {"key": "delta", "type": "derived", "name": "Delta", "description": "d",
     "parts": [{"name": "Lima", "expression": "sum($golf)"}]}` + manifestTail},
			wants: []string{"ruleset.json"}},
	})
}

// VTT-1392
func TestQADRDAReadingOfANameThatHoldsNoDiceIsRefused(t *testing.T) {
	qadrdRefused(t, []qadrdCase{
		{name: "a let's name", proc: qadrdProc(qadrdPool, qadrdThree,
			qadrdLet("count($kilo)", "hotel")),
			wants: []string{"probe.json", "let", "kilo"}},
		{name: "a let that itself holds a reading", proc: qadrdProc(qadrdPool,
			qadrdLet("count($golf)", "kilo"),
			qadrdLet("sum($kilo where rank at_most 2)", "hotel")),
			wants: []string{"probe.json", "let", "kilo"}},
		{name: "a call's result", proc: qadrdProc(
			`{"call":"numb","with":{},"as":"lima"}`,
			qadrdGain("sum($lima)", "caster")),
			extra: []string{"procedures/numb.json", qadrdNumb},
			wants: []string{"probe.json", "by", "lima"}},
		{name: "a label", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "10"),
			qadrdLet("count($side)", "hotel")),
			wants: []string{"probe.json", "let", "side"}},
		{name: "an unbound name", proc: qadrdProc(qadrdPool,
			qadrdLet("max($mike)", "hotel")),
			wants: []string{"probe.json", "let", "mike"}},
		{name: "an unbound name in a times", proc: qadrdProc(qadrdPool,
			qadrdCount("count($mike)", "4", qadrdOneGain)),
			wants: []string{"probe.json", "times", "mike"}},
		{name: "a roll bound after the reading", proc: qadrdProc(
			qadrdLet("count($golf)", "hotel"), qadrdPool),
			wants: []string{"probe.json", "let", "golf"}},
		{name: "a roll bound in one arm only", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "10"),
			qadrdBranch(qadrdRoll("2d6", "hotel"), ""),
			qadrdLet("count($hotel)", "india")),
			wants: []string{"probe.json", "let", "hotel"}},
		{name: "a roll in one arm and a let in the other", proc: qadrdProc(
			qadrdPool, qadrdCompare("golf", "at_least", "10"),
			qadrdBranch(qadrdRoll("2d6", "hotel"), qadrdLet("2", "hotel")),
			qadrdLet("count($hotel)", "india")),
			wants: []string{"probe.json", "let", "hotel"}},
		{name: "a roll bound in a lap over targets read after it",
			proc: qadrdProc(qadrdEachTarget(qadrdRoll("2d6", "hotel")),
				qadrdLet("count($hotel)", "india")),
			wants: []string{"probe.json", "let", "hotel"}},
		{name: "a roll bound in a counted lap read after it",
			proc: qadrdProc(qadrdCount("2", "4", qadrdRoll("2d6", "hotel")),
				qadrdLet("count($hotel)", "india")),
			wants: []string{"probe.json", "let", "hotel"}},
		{name: "a caller's roll a procedure was not handed", proc: qadrdProc(
			qadrdPool, `{"call":"peek","with":{},"as":"lima"}`),
			extra: []string{"procedures/peek.json",
				`{"id":"peek","params":{},"steps":[` +
					`{"let":"count($golf)","as":"out"}],"result":"out"}`},
			wants: []string{"golf"}},
	})
}

// VTT-1394
func TestQADRDWhatAConditionIsComparedWith(t *testing.T) {
	read := func(cond string) string {
		return qadrdLet("count($golf where "+cond+")", "hotel")
	}
	qadrdLoads(t, []qadrdCase{
		{name: "a literal", proc: qadrdProc(qadrdPool, read("face at_least 5"))},
		{name: "a number of the caster's sheet", proc: qadrdProc(qadrdPool,
			read("face at_least @caster.alfa"))},
		{name: "a resource of the caster's sheet", proc: qadrdProc(qadrdPool,
			read("rank at_most #caster.echo"))},
		{name: "a maximum of the caster's sheet", proc: qadrdProc(qadrdPool,
			read("rank at_most ^caster.echo"))},
		{name: "a bound number", proc: qadrdProc(qadrdPool, qadrdThree,
			read("rank at_most $kilo"))},
		{name: "a roll's total", proc: qadrdProc(qadrdPool,
			qadrdRoll("1d4", "india"), read("rank at_most $india"))},
		{name: "another reading", proc: qadrdProc(qadrdPool,
			read("rank at_most count($golf where face at_least 5)"))},
		{name: "a reading of another roll", proc: qadrdProc(qadrdPool,
			qadrdRoll("2d4", "india"), read("face at_least max($india)"))},
		{name: "the target in a lap", proc: qadrdProc(qadrdPool,
			qadrdEachTarget(read("face at_least @target.bravo")))},
		{name: "arithmetic", proc: qadrdProc(qadrdPool,
			read("face at_least @caster.alfa + 1"))},
	})
	qadrdRefused(t, []qadrdCase{
		{name: "the target outside a lap", proc: qadrdProc(qadrdPool,
			read("face at_least @target.bravo")),
			wants: []string{"probe.json", "let"}},
		{name: "a die", proc: qadrdProc(qadrdPool, read("face at_least 1d6")),
			wants: []string{"probe.json", "let"}},
		{name: "a property the ruleset does not declare", proc: qadrdProc(
			qadrdPool, read("face at_least @caster.zulu")),
			wants: []string{"probe.json", "let", "zulu"}},
		{name: "an undeclared property in a by", proc: qadrdProc(qadrdPool,
			qadrdGain("count($golf where face at_least #caster.zulu)", "caster")),
			wants: []string{"probe.json", "by", "zulu"}},
		{name: "an unbound name", proc: qadrdProc(qadrdPool,
			read("face at_least $mike")),
			wants: []string{"probe.json", "let", "mike"}},
		{name: "a label", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "10"),
			read("face at_least $side")),
			wants: []string{"probe.json", "let", "side"}},
	})
}

const qadrdHeldManifest = `{
  "id": "qadr", "name": "QADR", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "d"},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "d"},
    {"key": "juliett", "type": "number", "name": "Juliett",
     "description": "d"},
    {"key": "echo", "type": "resource", "name": "Echo", "description": "d",
     "thresholds": []},
    {"key": "foxtrot", "type": "resource", "name": "Foxtrot",
     "description": "d", "thresholds": []}
  ],
  "forms": [
    {"key": "gear", "name": "Gear", "description": "d",
     "properties": ["juliett"]}
  ],
  "places": [
    {"key": "held", "name": "Held", "description": "d", "forms": ["gear"],
     "copies": true, "others_may_choose": false},
    {"key": "knacks", "name": "Knacks", "description": "d", "abilities": true}
  ]
}`

// VTT-1394
func TestQADRDAConditionHoldingASumOverAPlaceIsRefused(t *testing.T) {
	extra := []string{
		"ruleset.json", qadrdHeldManifest,
		"catalogue/tango.json", `{"id":"tango","name":"Tango",` +
			`"description":"d","form":"gear","values":{"juliett":4}}`,
	}
	qadrdLoad(t, qadrdFiles(qadrdProc(qadrdPool,
		qadrdLet("count($golf where face at_least 4)", "hotel")), extra...))
	qadrdRefuse(t, qadrdFiles(qadrdProc(qadrdPool,
		qadrdLet("count($golf where face at_least sum(held, juliett))",
			"hotel")), extra...), "probe.json", "let")
}

// VTT-1389 VTT-1394
func TestQADRDAConditionIsComparedWithWhatItsRightSideComesTo(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6", "golf"),
		qadrdRoll("2d4", "india"),
		qadrdThree,
		qadrdEachTarget(
			qadrdGain("1000"+
				" + 1 * count($golf where face at_least @target.bravo)"+
				" + 10 * count($golf where face more_than @caster.alfa)"+
				" + 100 * count($golf where rank at_most $kilo)", "target"),
			qadrdGain("1000"+
				" + sum($golf where rank at_most "+
				"count($golf where face at_least 5))"+
				" + 100 * count($golf where face at_least max($india))",
				"caster"),
		),
	)
	evs := qadrdUse(t, proc, []int{6, 2, 5, 3, 1, 3}, "bob", "cy")
	want := []string{
		"bob echo +1324", "ann echo +1311", "cy echo +1321", "ann echo +1311",
	}
	if got := qadrdDeltas(evs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("changes %v, want %v", got, want)
	}
}

// VTT-1395
func TestQADRDTwoAbilitiesHandOneProcedureTheirRolls(t *testing.T) {
	files := qadrdFiles(qadrdProc(
		qadrdRoll("4d6 + 2", "golf"),
		`{"call":"tally","with":{"thrown":"golf"},"as":"lima"}`,
		qadrdGain("$lima", "caster")),
		"procedures/tally.json", qadrdTally,
		"abilities/second.json", qadrdAbility("second", qadrdProc(
			qadrdRoll("3d8", "hotel"),
			`{"call":"tally","with":{"thrown":"hotel"},"as":"mike"}`,
			qadrdGain("$mike", "caster"))),
	)
	rs := qadrdLoad(t, files)
	for _, c := range []struct {
		ability, roll string
		dice          []int
		want          string
		count         int32
	}{
		{"probe", "4d6 + 2", []int{6, 2, 5, 3}, "ann echo +218", 2},
		{"second", "3d8", []int{8, 5, 1}, "ann echo +214", 2},
		{"second", "3d8", []int{4, 3, 1}, "ann echo +8", 0},
	} {
		st := qadrdWorld(qadrdAnn, qadrdBob, qadrdCy)
		roller := &qadrdDice{next: c.dice}
		evs, err := rules.Resolve(rs, st, qadrdCmd(c.ability, "bob"), roller)
		if err != nil {
			t.Fatalf("%s must resolve, got: %v", c.ability, err)
		}
		if got := qadrdDeltas(evs); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s with %v: changes %v, want %s", c.ability, c.dice, got,
				c.want)
		}
		if roller.calls != 1 {
			t.Errorf("%s: the roller was asked %d times, want once", c.ability,
				roller.calls)
		}
		rolls := qadrdUsed(t, evs).GetRolls()
		if len(rolls) != 1 || rolls[0].GetExpression() != c.roll {
			t.Fatalf("%s: rolls on record %v, want the caller's one", c.ability,
				rolls)
		}
		want := fmt.Sprintf("count($thrown where face at_least 5) = %d @ []",
			c.count)
		got := qadrdReadings(rolls[0])
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: readings %q, want [%q]", c.ability, got, want)
		}
	}
}

// VTT-1395
func TestQADRDAHandedRollIsHandedOnAndTwoCallsReadTheirOwn(t *testing.T) {
	const relay = `{"id":"relay","params":{"passed":"roll"},"steps":[` +
		`{"call":"tally","with":{"thrown":"passed"},"as":"got"},` +
		`{"let":"$got + 1000 * max($passed)","as":"out"}],"result":"out"}`
	files := qadrdFiles(qadrdProc(
		qadrdRoll("4d6 + 2", "golf"),
		qadrdRoll("2d8", "hotel"),
		`{"call":"relay","with":{"passed":"golf"},"as":"lima"}`,
		`{"call":"tally","with":{"thrown":"hotel"},"as":"mike"}`,
		qadrdGain("$lima", "caster"),
		qadrdGain("$mike", "caster")),
		"procedures/tally.json", qadrdTally,
		"procedures/relay.json", relay,
	)
	evs, err := qadrdRun(t, files, []int{6, 2, 5, 3, 7, 1}, "bob")
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	want := []string{"ann echo +6218", "ann echo +108"}
	if got := qadrdDeltas(evs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("changes %v, want %v", got, want)
	}
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 {
		t.Fatalf("%d rolls on record, want two", len(rolls))
	}
	first := []string{
		"count($thrown where face at_least 5) = 2 @ []",
		"max($passed) = 6 @ []",
	}
	if got := qadrdReadings(rolls[0]); fmt.Sprint(got) != fmt.Sprint(first) {
		t.Errorf("the first roll's readings %q, want %q", got, first)
	}
	second := []string{"count($thrown where face at_least 5) = 1 @ []"}
	if got := qadrdReadings(rolls[1]); fmt.Sprint(got) != fmt.Sprint(second) {
		t.Errorf("the second roll's readings %q, want %q", got, second)
	}
}

// VTT-1395
func TestQADRDAProcedureInALapIsHandedThatLapsRoll(t *testing.T) {
	files := qadrdFiles(qadrdProc(qadrdEachTarget(
		qadrdRoll("2d6", "golf"),
		`{"call":"tally","with":{"thrown":"golf"},"as":"lima"}`,
		qadrdGain("$lima", "target"))),
		"procedures/tally.json", qadrdTally,
	)
	evs, err := qadrdRun(t, files, []int{6, 5, 1, 2}, "bob", "cy")
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	want := []string{"bob echo +211", "cy echo +3"}
	if got := qadrdDeltas(evs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("changes %v, want %v", got, want)
	}
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 {
		t.Fatalf("%d rolls on record, want two", len(rolls))
	}
	for i, w := range []string{
		"count($thrown where face at_least 5) = 2 @bob []",
		"count($thrown where face at_least 5) = 0 @cy []",
	} {
		if got := qadrdReadings(rolls[i]); len(got) != 1 || got[0] != w {
			t.Errorf("roll %d: readings %q, want [%q]", i, got, w)
		}
	}
}

// VTT-1395
func TestQADRDWhatARollParameterIsNotHanded(t *testing.T) {
	call := func(with string) string {
		return `{"call":"tally","with":{` + with + `},"as":"lima"}`
	}
	tally := []string{"procedures/tally.json", qadrdTally}
	qadrdRefused(t, []qadrdCase{
		{name: "a let's name", proc: qadrdProc(qadrdPool, qadrdThree,
			call(`"thrown":"kilo"`)), extra: tally,
			wants: []string{"probe.json", "kilo"}},
		{name: "an unbound name", proc: qadrdProc(qadrdPool,
			call(`"thrown":"mike"`)), extra: tally,
			wants: []string{"probe.json", "mike"}},
		{name: "a label", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "10"),
			call(`"thrown":"side"`)), extra: tally,
			wants: []string{"probe.json", "side"}},
		{name: "a dice expression", proc: qadrdProc(qadrdPool,
			call(`"thrown":"4d6"`)), extra: tally,
			wants: []string{"probe.json"}},
		{name: "a literal", proc: qadrdProc(qadrdPool,
			call(`"thrown":"3"`)), extra: tally,
			wants: []string{"probe.json"}},
		{name: "a name written with its sigil", proc: qadrdProc(qadrdPool,
			call(`"thrown":"$golf"`)), extra: tally,
			wants: []string{"probe.json"}},
		{name: "nothing", proc: qadrdProc(qadrdPool, call(``)), extra: tally,
			wants: []string{"probe.json", "thrown"}},
		{name: "a roll bound in a lap that ended", proc: qadrdProc(
			qadrdEachTarget(qadrdPool), call(`"thrown":"golf"`)), extra: tally,
			wants: []string{"probe.json", "golf"}},
		{name: "a placeholder of a roll parameter", proc: qadrdProc(qadrdPool,
			`{"call":"spliced","with":{"thrown":"golf"},"as":"lima"}`),
			extra: []string{"procedures/spliced.json",
				`{"id":"spliced","params":{"thrown":"roll"},"steps":[` +
					`{"let":"{thrown} + 1","as":"out"}],"result":"out"}`},
			wants: []string{"spliced.json", "thrown"}},
		{name: "a placeholder inside a reading", proc: qadrdProc(qadrdPool,
			`{"call":"spliced","with":{"thrown":"golf"},"as":"lima"}`),
			extra: []string{"procedures/spliced.json",
				`{"id":"spliced","params":{"thrown":"roll"},"steps":[` +
					`{"let":"count({thrown})","as":"out"}],"result":"out"}`},
			wants: []string{"spliced.json", "thrown"}},
		{name: "a step binding the roll parameter's own name", proc: qadrdProc(
			qadrdPool, `{"call":"own","with":{"thrown":"golf"},"as":"lima"}`),
			extra: []string{"procedures/own.json",
				`{"id":"own","params":{"thrown":"roll"},"steps":[` +
					`{"roll":"2d6","as":"thrown"},` +
					`{"let":"sum($thrown)","as":"out"}],"result":"out"}`},
			wants: []string{"thrown"}},
		{name: "a number parameter read as dice", proc: qadrdProc(qadrdPool,
			`{"call":"keyed","with":{"stat":"alfa"},"as":"lima"}`),
			extra: []string{"procedures/keyed.json",
				`{"id":"keyed","params":{"stat":"number"},"steps":[` +
					`{"let":"count($stat)","as":"out"}],"result":"out"}`},
			wants: []string{"stat"}},
	})
}

// VTT-1396
func TestQADRDEachReadingIsUnderItsRollInTheOrderMade(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6 + 2", "golf"),
		qadrdRoll("2d8", "hotel"),
		qadrdThree,
		qadrdLet("sum($golf where rank at_most $kilo)", "india"),
		qadrdEachTarget(
			qadrdLet("count($golf where face at_least @target.bravo)", "lima"),
			qadrdGain("0 - max($golf where rank more_than 1) - #target.foxtrot",
				"target"),
			qadrdLet("min($hotel where face more_than @caster.alfa)", "mike"),
		),
		qadrdCount("count($hotel)", "4", qadrdOneGain),
	)
	evs := qadrdUse(t, proc, []int{6, 2, 5, 3, 7, 1}, "bob", "cy")
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 {
		t.Fatalf("%d rolls on record, want two", len(rolls))
	}
	if rolls[0].GetTotal() != 18 || rolls[0].GetExpression() != "4d6 + 2" ||
		fmt.Sprint(rolls[0].GetResults()) != "[6 2 5 3]" {
		t.Errorf("the first roll is not as rolled: %v", rolls[0])
	}
	bravo := "SCOPE_TARGET/KIND_NUMBER/bravo="
	first := []string{
		"sum($golf where rank at_most $kilo) = 14 @ " +
			"[SCOPE_UNSPECIFIED/KIND_UNSPECIFIED/kilo=3]",
		"count($golf where face at_least @target.bravo) = 4 @bob [" + bravo +
			"2]",
		"max($golf where rank more_than 1) = 5 @bob []",
		"count($golf where face at_least @target.bravo) = 1 @cy [" + bravo +
			"6]",
		"max($golf where rank more_than 1) = 5 @cy []",
	}
	if got := qadrdReadings(rolls[0]); fmt.Sprint(got) != fmt.Sprint(first) {
		t.Errorf("the first roll's readings\n got %q\nwant %q", got, first)
	}
	alfa := "[SCOPE_CASTER/KIND_NUMBER/alfa=3]"
	second := []string{
		"min($hotel where face more_than @caster.alfa) = 7 @bob " + alfa,
		"min($hotel where face more_than @caster.alfa) = 7 @cy " + alfa,
		"count($hotel) = 2 @ []",
	}
	if got := qadrdReadings(rolls[1]); fmt.Sprint(got) != fmt.Sprint(second) {
		t.Errorf("the second roll's readings\n got %q\nwant %q", got, second)
	}
	want := []string{
		"bob echo -5", "cy echo -5", "ann echo +1", "ann echo +1",
	}
	if got := qadrdDeltas(evs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("changes %v, want %v", got, want)
	}
}

// VTT-1396
func TestQADRDANestedReadingAndAReadingOfTwoRolls(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6", "golf"),
		qadrdRoll("2d4", "india"),
		qadrdLet("sum($golf where rank at_most "+
			"count($golf where face at_least @caster.alfa))", "kilo"),
		qadrdLet("count($golf where face at_least max($india))", "lima"),
	)
	evs := qadrdUse(t, proc, []int{6, 2, 5, 3, 1, 3}, "bob")
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 {
		t.Fatalf("%d rolls on record, want two", len(rolls))
	}
	alfa := "[SCOPE_CASTER/KIND_NUMBER/alfa=3]"
	got := qadrdReadings(rolls[0])
	if len(got) != 3 {
		t.Fatalf("the first roll's readings %q, want three", got)
	}
	inner := "count($golf where face at_least @caster.alfa) = 3 @ " + alfa
	outer := "sum($golf where rank at_most " +
		"count($golf where face at_least @caster.alfa)) = 14 @ " + alfa
	if got[0] != inner || got[1] != outer {
		t.Errorf("the nested readings\n got %q\nwant %q then %q", got[:2], inner,
			outer)
	}
	if !strings.HasPrefix(got[2],
		"count($golf where face at_least max($india)) = 3 @ ") {
		t.Errorf("the reading across two rolls is %q", got[2])
	}
	other := qadrdReadings(rolls[1])
	if len(other) != 1 || other[0] != "max($india) = 3 @ []" {
		t.Errorf("the second roll's readings %q, want its max alone", other)
	}
}

// VTT-1396
func TestQADRDARefusedUseAppendsNothingAfterAReading(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6", "golf"),
		qadrdLet("count($golf where face at_least 5)", "kilo"),
		qadrdGain("$kilo", "caster"),
		qadrdLet("sum($golf) / count($golf where face equal 1)", "lima"),
	)
	evs, err := qadrdRun(t, qadrdFiles(proc), []int{6, 2, 5, 3}, "bob")
	if err == nil {
		t.Errorf("a division by a count of no dice resolved")
	}
	if len(evs) != 0 {
		t.Errorf("a refused use appends %d events, want none", len(evs))
	}
	evs, err = qadrdRun(t, qadrdFiles(proc), []int{6, 1, 5, 3}, "bob")
	if err != nil || len(evs) == 0 {
		t.Errorf("with a one among the dice the use must resolve: %v", err)
	}
}

// VTT-1396
func TestQADRDRehearsingAUseRefusesWhatResolvingItRefuses(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6", "golf"),
		qadrdLet("sum($golf) / count($golf where face equal 1)", "lima"),
		qadrdGain("$lima", "caster"),
	)
	rs := qadrdLoad(t, qadrdFiles(proc))
	st := qadrdWorld(qadrdAnn, qadrdBob, qadrdCy)
	err := rules.Rehearse(rs, st, qadrdCmd("probe", "bob"),
		&qadrdDice{next: []int{6, 1, 5, 3}})
	if err != nil {
		t.Errorf("a rehearsal of a use that resolves refused it: %v", err)
	}
}

func qadrdBands(of string) string {
	return `{"bands":[{"up_to":0,"label":"none"},{"label":"some"}],"of":"` +
		of + `","as":"band"}`
}

// VTT-1397
func TestQADRDAnOutcomeIsStatedFromARollOrALetHoldingAReading(t *testing.T) {
	stated := func(let string) string {
		return qadrdProc(qadrdThree, qadrdEachTarget(qadrdPool,
			qadrdLet(let, "lima"), qadrdBands("lima"),
			`{"outcome":"band","from":"lima"}`))
	}
	qadrdLoads(t, []qadrdCase{
		{name: "a roll", proc: qadrdProc(qadrdEachTarget(qadrdPool,
			qadrdBands("golf"), `{"outcome":"band","from":"golf"}`))},
		{name: "a reading", proc: stated("count($golf where face at_least 5)")},
		{name: "a reading against a bound number",
			proc: stated("sum($golf where rank at_most $kilo)")},
		{name: "a reading against the target's sheet",
			proc: stated("count($golf where face at_least @target.bravo)")},
		{name: "a reading among other terms",
			proc: stated("count($golf where face at_least 5) - 1")},
	})
	qadrdRefused(t, []qadrdCase{
		{name: "a let holding a roll's total", proc: stated("$golf + 1"),
			wants: []string{"probe.json", "from", "lima"}},
		{name: "a let holding a literal", proc: stated("4"),
			wants: []string{"probe.json", "from", "lima"}},
		{name: "a let holding the function of two numbers",
			proc:  stated("max($golf, 1)"),
			wants: []string{"probe.json", "from", "lima"}},
		{name: "a let bound from a let holding a reading", proc: qadrdProc(
			qadrdEachTarget(qadrdPool, qadrdLet("count($golf)", "hotel"),
				qadrdLet("$hotel", "lima"), qadrdBands("lima"),
				`{"outcome":"band","from":"lima"}`)),
			wants: []string{"probe.json", "from", "lima"}},
		{name: "a call's result holding no reading", proc: qadrdProc(
			qadrdEachTarget(qadrdPool,
				`{"call":"numb","with":{},"as":"lima"}`, qadrdBands("lima"),
				`{"outcome":"band","from":"lima"}`)),
			extra: []string{"procedures/numb.json", qadrdNumb},
			wants: []string{"probe.json", "from", "lima"}},
	})
	evs := qadrdUse(t, stated("count($golf where face at_least 5)"),
		[]int{6, 2, 5, 3, 1, 2, 3, 4}, "bob", "cy")
	got := []string{}
	for _, o := range qadrdUsed(t, evs).GetOutcomes() {
		got = append(got, fmt.Sprintf("%s %s %d", o.GetTargetId(),
			o.GetResult(), o.GetTotal()))
	}
	want := []string{"bob some 2", "cy none 0"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("outcomes %q, want %q", got, want)
	}
}

// VTT-1389 VTT-1392
func TestQADRDMaxAndMinOfTwoNumbersStayFunctions(t *testing.T) {
	qadrdCheckReads(t, "4d6 + 2", []int{6, 2, 5, 3}, []qadrdWant{
		{"max($golf, 1)", 18},
		{"min($golf, 100)", 18},
		{"max($golf, 100)", 100},
		{"min($golf, 1)", 1},
		{"max(max($golf), 1)", 6},
		{"max(1, $golf)", 18},
		{"max($golf, 3, 40)", 40},
		{"min(min($golf), sum($golf), $golf)", 2},
	})
	qadrdLoad(t, qadrdFiles(qadrdProc(qadrdPool, qadrdThree,
		qadrdLet("max($kilo, 1) + min($kilo, 9)", "hotel"))))
	qadrdRefused(t, []qadrdCase{
		{name: "max of one let", proc: qadrdProc(qadrdPool, qadrdThree,
			qadrdLet("max($kilo)", "hotel")),
			wants: []string{"probe.json", "let", "kilo"}},
		{name: "min of one let", proc: qadrdProc(qadrdPool, qadrdThree,
			qadrdLet("min($kilo)", "hotel")),
			wants: []string{"probe.json", "let", "kilo"}},
	})
}

// VTT-1401
func TestQADRDParseRefusesAMalformedReading(t *testing.T) {
	for _, good := range []string{
		"sum($golf)", "count($golf)", "max($golf)", "min($golf)",
		"sum($golf where face at_least 5)", "count($golf where rank at_most 3)",
		"max($golf where face less_than 6)", "min($golf where rank more_than 1)",
		"count($golf where face equal 1)", "max($golf, 1)",
		"count($golf where face at_least @alfa)",
	} {
		if _, err := rules.Parse(good); err != nil {
			t.Errorf("%q does not parse: %v", good, err)
		}
	}
	for _, c := range []struct{ src, word string }{
		{"count($golf where side at_least 5)", "side"},
		{"sum($golf where total at_most 3)", "total"},
		{"count($golf where Face at_least 5)", "Face"},
		{"count($golf where face >= 5)", ">"},
		{"count($golf where face = 1)", "="},
		{"count($golf where face atleast 5)", "atleast"},
		{"count($golf where face not_equal 5)", "not_equal"},
		{"count($golf where rank between 1)", "between"},
		{"count(3)", "count"},
		{"count(@alfa)", "count"},
		{"count()", "count"},
		{"count(golf)", "count"},
	} {
		_, err := rules.Parse(c.src)
		if err == nil {
			t.Errorf("%q parses", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.word) {
			t.Errorf("%q: the error does not name %q: %v", c.src, c.word, err)
		}
	}
	for _, src := range []string{
		"count($golf where)",
		"count($golf where face)",
		"count($golf where face at_least)",
		"count($golf face at_least 5)",
		"count($golf where face at_least 5",
		"count($golf where face at_least 2 where face at_most 5)",
		"count($golf where face at_least 2, face at_most 5)",
		"count($golf where 5 at_most face)",
		"count($golf, 1)",
		"sum($golf where)",
		"sum(3)",
		"max(3)",
		"min()",
		"face + 1",
		"rank",
		"$golf where face at_least 5",
	} {
		if _, err := rules.Parse(src); err == nil {
			t.Errorf("%q parses", src)
		}
	}
}

// VTT-1389
func TestQADRDWhatWasRefusedBeforeIsRefusedStill(t *testing.T) {
	qadrdRefused(t, []qadrdCase{
		{name: "a die in a let beside a reading", proc: qadrdProc(qadrdPool,
			qadrdLet("count($golf) + 1d6", "kilo")),
			wants: []string{"probe.json", "let"}},
		{name: "a die in a by beside a reading", proc: qadrdProc(qadrdPool,
			qadrdGain("count($golf) + 1d6", "caster")),
			wants: []string{"probe.json", "by"}},
		{name: "a roll step with no die", proc: qadrdProc(
			qadrdRoll("3 + @caster.alfa", "golf")),
			wants: []string{"probe.json", "roll"}},
		{name: "an against that reads a name", proc: qadrdProc(qadrdPool,
			qadrdCompare("golf", "at_least", "$golf"), qadrdBranch("", "")),
			wants: []string{"probe.json", "against"}},
	})
	proc := qadrdProc(qadrdRoll("(@caster.alfa - 3)d6", "golf"),
		qadrdGain("count($golf) + 1000", "caster"))
	evs, err := qadrdRun(t, qadrdFiles(proc), nil, "bob")
	if err == nil || len(evs) != 0 {
		t.Errorf("a roll of no dice: err %v and %d events, want a refusal",
			err, len(evs))
	}
}

// VTT-1399
func TestQADRDTheShippedVolleyCountsItsDice(t *testing.T) {
	rs, err := rules.Load(filepath.Join("..", "..", "rulesets", "tavern-brawl"))
	if err != nil {
		t.Fatalf("the shipped ruleset must load, got: %v", err)
	}
	world := func() *engine.State {
		st := engine.NewState()
		st.Scenes["room"] = engine.Scene{ID: "room", GridWidth: 9, GridHeight: 9}
		st.Teams = map[string]engine.Team{
			"house": {Name: "House", Stances: map[string]vttv1.Stance{}},
		}
		for i, id := range []string{"ann", "bob"} {
			st.Actors[id] = &vttv1.Actor{
				ActorId: id, Name: id, TeamId: "house",
				Attributes: map[string]int32{"brawn": 3, "grit": 1, "footing": 10},
				Resources: map[string]*vttv1.Resource{
					"drink":   {Current: 0, Max: 5},
					"stamina": {Current: 2, Max: 2},
				},
				References: map[string]*vttv1.Reference{
					"mug-volley": {EntryId: "mug-volley", Place: "moves"},
				},
			}
			st.Tokens["tok-"+id] = engine.Token{
				ID: "tok-" + id, SceneID: "room", ActorID: id, X: int32(3 * i),
			}
		}
		return st
	}
	cmd := &vttv1.UseAbility{
		ActorId: "ann", AbilityId: "mug-volley", TargetIds: []string{"bob"},
	}
	evs, err := rules.Resolve(rs, world(), cmd,
		&qadrdDice{next: []int{6, 2, 5, 3}})
	if err != nil {
		t.Fatalf("the volley must resolve, got: %v", err)
	}
	u := qadrdUsed(t, evs)
	if len(u.GetRolls()) != 1 {
		t.Fatalf("%d rolls on record, want one", len(u.GetRolls()))
	}
	want := "count($thrown where face at_least 5) = 2 @bob []"
	if got := qadrdReadings(u.GetRolls()[0]); len(got) != 1 || got[0] != want {
		t.Errorf("readings %q, want [%q]", got, want)
	}
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "bob drink +2" {
		t.Errorf("changes %v, want bob drink +2", got)
	}
	if o := u.GetOutcomes(); len(o) != 1 || o[0].GetResult() != "soaked" ||
		o[0].GetTotal() != 2 {
		t.Errorf("outcomes %v, want soaked from 2", o)
	}
	evs, err = rules.Resolve(rs, world(), cmd,
		&qadrdDice{next: []int{1, 2, 3, 4}})
	if err != nil {
		t.Fatalf("the wide volley must resolve, got: %v", err)
	}
	u = qadrdUsed(t, evs)
	if got := qadrdDeltas(evs); len(got) != 0 {
		t.Errorf("a wide volley changes %v, want nothing", got)
	}
	if o := u.GetOutcomes(); len(o) != 1 || o[0].GetResult() != "wide" ||
		o[0].GetTotal() != 0 {
		t.Errorf("outcomes %v, want wide from 0", o)
	}
	evs, err = rules.Resolve(rs, world(), cmd,
		&qadrdDice{next: []int{5, 5, 6, 6}})
	if err != nil {
		t.Fatalf("the full volley must resolve, got: %v", err)
	}
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "bob drink +4" {
		t.Errorf("four mugs landing: changes %v, want bob drink +4", got)
	}
}

// VTT-1389 VTT-1396
func TestQADRDAProcedureReadsARollOfItsOwn(t *testing.T) {
	files := qadrdFiles(qadrdProc(
		qadrdRoll("3d6", "golf"),
		`{"call":"own","with":{},"as":"lima"}`,
		qadrdGain("$lima + 1000", "caster")),
		"procedures/own.json", `{"id":"own","params":{},"steps":[`+
			`{"roll":"2d6","as":"golf"},`+
			`{"let":"max($golf) * 10 + count($golf)","as":"out"}],`+
			`"result":"out"}`,
	)
	evs, err := qadrdRun(t, files, []int{6, 6, 6, 4, 1}, "bob")
	if err != nil {
		t.Fatalf("the use must resolve, got: %v", err)
	}
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "ann echo +1042" {
		t.Errorf("changes %v, want ann echo +1042", got)
	}
	rolls := qadrdUsed(t, evs).GetRolls()
	if len(rolls) != 2 || len(rolls[0].GetReadings()) != 0 ||
		len(rolls[1].GetReadings()) != 2 {
		t.Errorf("the readings stand under the caller's roll of one name: %v",
			rolls)
	}
}

// VTT-1389
func TestQADRDARollNamedAsAWordOfTheConditionIsRead(t *testing.T) {
	proc := qadrdProc(
		qadrdRoll("4d6", "face"),
		qadrdRoll("1d4", "rank"),
		qadrdRoll("2d6", "where"),
		qadrdGain("1000 + count($face where face at_least $rank)"+
			" + 10 * sum($where where rank at_most 1)", "caster"),
	)
	evs := qadrdUse(t, proc, []int{6, 2, 5, 3, 3, 4, 2}, "bob")
	if got := qadrdDeltas(evs); len(got) != 1 || got[0] != "ann echo +1043" {
		t.Errorf("changes %v, want ann echo +1043", got)
	}
}
