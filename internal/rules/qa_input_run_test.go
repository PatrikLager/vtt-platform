package rules_test

// D1 to D12 are decisions of
// docs/superpowers/plans/2026-12-31-an-ability-stops-to-ask-and-the-table-waits.md.

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qainDice hands out faces in order and fails the test when asked for more.
type qainDice struct {
	t     *testing.T
	faces []int
	spent int
}

func (d *qainDice) Roll(n, _ int) ([]int, int) {
	d.t.Helper()
	if d.spent+n > len(d.faces) {
		d.t.Fatalf("a roll of %d dice after %d of %d faces", n, d.spent, len(d.faces))
	}
	out := slices.Clone(d.faces[d.spent : d.spent+n])
	d.spent += n
	total := 0
	for _, f := range out {
		total += f
	}
	return out, total
}

type qainActor struct {
	id         string
	x, y       int32
	party      bool
	team       string
	golf       int32
	kilo, lima int32
	noToken    bool
	scene      string
}

// qainTable is a caster and four others no two of which share a distance or a
// number.
func qainTable() []qainActor {
	return []qainActor{
		{id: "ada", x: 0, party: true, golf: 2, kilo: 3, lima: 4},
		{id: "bo", x: 1, golf: 5, kilo: 1, lima: 6},
		{id: "cy", x: 2, y: 1, party: true, golf: 7, kilo: 0, lima: 8},
		{id: "di", x: 3, golf: 9, kilo: 2, lima: 10},
		{id: "ed", x: 6, golf: 11, kilo: 4, lima: 12},
	}
}

func qainState(t *testing.T, actors []qainActor) *engine.State {
	t.Helper()
	st := engine.NewState()
	seq := int64(0)
	apply := func(env *vttv1.Envelope) {
		t.Helper()
		seq++
		env.Sequence = seq
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}
	for _, id := range []string{"s", "s2"} {
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: id, Name: "S", GridWidth: 20, GridHeight: 9,
		}}})
	}
	for _, team := range []*vttv1.TeamAdded{
		{TeamId: "crew", Name: "The Crew"},
		{TeamId: "rivals", Name: "The Rivals", Stances: []*vttv1.TeamStance{
			{TeamId: "crew", Stance: vttv1.Stance_STANCE_ENEMY},
		}},
		{TeamId: "locals", Name: "The Locals", Stances: []*vttv1.TeamStance{
			{TeamId: "crew", Stance: vttv1.Stance_STANCE_NEUTRAL},
			{TeamId: "rivals", Stance: vttv1.Stance_STANCE_ALLIED},
		}},
	} {
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: team}})
	}
	for _, a := range actors {
		kind := vttv1.ActorKind_ACTOR_KIND_NON_PARTY
		if a.party {
			kind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
		}
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{
				ActorId: a.id, Name: strings.ToUpper(a.id), Kind: kind, TeamId: a.team,
				Attributes: map[string]int32{"golf": a.golf},
				Resources: map[string]*vttv1.Resource{
					"kilo": {Current: a.kilo, Max: 50}, "lima": {Current: a.lima, Max: 50},
				},
				References: map[string]*vttv1.Reference{"w1": {EntryId: "e1", Place: "held"}},
			},
		}}})
		if a.noToken {
			continue
		}
		scene := a.scene
		if scene == "" {
			scene = "s"
		}
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "t-" + a.id, SceneId: scene, ActorId: a.id,
			Position: &vttv1.GridPosition{X: a.x, Y: a.y},
		}}})
	}
	return st
}

// qainGame is one use and what the log would hold of it.
type qainGame struct {
	t       *testing.T
	rs      *rules.Ruleset
	st      *engine.State
	sees    rules.Sees
	player  bool
	waiting *vttv1.UseAsked
	rolled  []*vttv1.AbilityUsed_Roll
}

func qainGameOf(t *testing.T, extra, steps string, more ...string) *qainGame {
	t.Helper()
	files := qainFiles(false, more...)
	files["abilities/delta.json"] = qainAbility("delta", extra, steps)
	return &qainGame{t: t, rs: qainLoad(t, files), st: qainState(t, qainTable())}
}

func qainUse(targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{ActorId: "ada", AbilityId: "delta", TargetIds: targets}
}

// keep holds a batch to what every asking batch must be and keeps its question.
func (g *qainGame) keep(batch []*vttv1.Envelope) {
	g.t.Helper()
	g.waiting = nil
	for _, env := range batch {
		if env.GetUseAsked() == nil {
			continue
		}
		if len(batch) != 1 {
			g.t.Fatalf("a question comes with %d other entries: %v", len(batch)-1, batch)
		}
		g.waiting = env.GetUseAsked()
	}
	var rolls []*vttv1.AbilityUsed_Roll
	if g.waiting != nil {
		rolls = g.waiting.GetSoFar().GetRolls()
	} else {
		rolls = qainUsed(g.t, batch).GetRolls()
	}
	if len(rolls) < len(g.rolled) {
		g.t.Fatalf("a later entry holds %d rolls, an earlier one %d", len(rolls), len(g.rolled))
	}
	for i, was := range g.rolled {
		if !slices.Equal(rolls[i].GetResults(), was.GetResults()) || rolls[i].GetTotal() != was.GetTotal() ||
			!slices.Equal(rolls[i].GetSides(), was.GetSides()) {
			g.t.Errorf("roll %d shows %v, and showed %v before the question", i, rolls[i], was)
		}
	}
	g.rolled = rolls
}

func (g *qainGame) use(cmd *vttv1.UseAbility, faces ...int) []*vttv1.Envelope {
	g.t.Helper()
	dice := &qainDice{t: g.t, faces: faces}
	batch, err := rules.ResolveSeen(g.rs, g.st, cmd, dice, g.sees)
	if err != nil {
		g.t.Fatalf("ResolveSeen: %v", err)
	}
	if dice.spent != len(faces) {
		g.t.Errorf("the use rolled %d dice, want %d", dice.spent, len(faces))
	}
	g.rolled = nil
	g.keep(batch)
	if g.waiting != nil {
		if g.waiting.GetUseId() != "" {
			g.t.Errorf("the use's id is stamped %q before its caller stamps it", g.waiting.GetUseId())
		}
		g.waiting.UseId = "u-1"
	}
	return batch
}

func (g *qainGame) try(given *vttv1.Given, faces ...int) ([]*vttv1.Envelope, error) {
	g.t.Helper()
	if g.waiting == nil {
		g.t.Fatal("no question is open")
	}
	if given.Ordinal == 0 {
		given.Ordinal = g.waiting.GetQuestion().GetOrdinal()
	}
	was := proto.Clone(g.waiting)
	dice := &qainDice{t: g.t, faces: faces}
	batch, err := rules.Continue(g.rs, g.st, g.waiting, given, dice, g.sees, g.player)
	if !proto.Equal(was, g.waiting) {
		g.t.Errorf("Continue changed the question it was handed:\n was %v\n is %v", was, g.waiting)
	}
	if err == nil && dice.spent != len(faces) {
		g.t.Errorf("the reply rolled %d dice, want %d", dice.spent, len(faces))
	}
	return batch, err
}

// reply answers what follows the UseReplied.
func (g *qainGame) reply(given *vttv1.Given, faces ...int) []*vttv1.Envelope {
	g.t.Helper()
	q := g.waiting.GetQuestion()
	batch, err := g.try(given, faces...)
	if err != nil {
		g.t.Fatalf("Continue refused %v: %v", given, err)
	}
	if len(batch) < 2 || batch[0].GetUseReplied() == nil {
		g.t.Fatalf("the batch does not open with a UseReplied: %v", batch)
	}
	r := batch[0].GetUseReplied()
	if r.GetUseId() != "u-1" || r.GetGiven().GetOrdinal() != q.GetOrdinal() || r.GetGiven().GetName() != q.GetName() {
		g.t.Errorf("UseReplied is %v, want use u-1, ordinal %d, name %q", r, q.GetOrdinal(), q.GetName())
	}
	earlier := g.waiting.GetGiven()
	g.keep(batch[1:])
	if g.waiting != nil {
		if g.waiting.GetUseId() != "u-1" {
			g.t.Errorf("the next question's use id is %q", g.waiting.GetUseId())
		}
		want := append(slices.Clone(earlier), r.GetGiven())
		got := g.waiting.GetGiven()
		if len(got) != len(want) {
			g.t.Fatalf("the next question holds %d replies, want %d", len(got), len(want))
		}
		for i := range want {
			if !proto.Equal(got[i], want[i]) {
				g.t.Errorf("reply %d is kept as %v, and was %v", i, got[i], want[i])
			}
		}
	} else if id := qainUsed(g.t, batch).GetUseId(); id != "u-1" {
		g.t.Errorf("the use's last entry has the id %q", id)
	}
	return batch[1:]
}

// refused holds a reply to its refusal's whole words, and nothing appended.
func (g *qainGame) refused(given *vttv1.Given, want string, faces ...int) {
	g.t.Helper()
	batch, err := g.try(given, faces...)
	if len(batch) != 0 {
		g.t.Errorf("a refused reply %v answers %v", given, batch)
	}
	if err == nil {
		g.t.Errorf("the reply %v is taken, want %q", given, want)
	} else if err.Error() != want {
		g.t.Errorf("the reply %v is refused with\n %q, want\n %q", given, err, want)
	}
}

func qainUsed(t *testing.T, batch []*vttv1.Envelope) *vttv1.AbilityUsed {
	t.Helper()
	var used *vttv1.AbilityUsed
	for _, env := range batch {
		if u := env.GetAbilityUsed(); u != nil {
			if used != nil {
				t.Fatal("the batch holds two AbilityUsed")
			}
			used = u
		}
	}
	if used == nil {
		t.Fatalf("the batch holds no AbilityUsed: %v", batch)
	}
	return used
}

// qainChanges writes each effect of a batch as "actor resource delta" or "actor
// +condition".
func qainChanges(batch []*vttv1.Envelope) string {
	out := []string{}
	for _, env := range batch {
		if c := env.GetResourceChanged(); c != nil {
			out = append(out, c.GetActorId()+" "+c.GetResource()+" "+qainInt(c.GetDelta()))
		}
		if c := env.GetConditionApplied(); c != nil {
			out = append(out, c.GetActorId()+" +"+c.GetConditionId())
		}
	}
	return strings.Join(out, ", ")
}

func qainInt(n int32) string {
	if n < 0 {
		return "-" + qainInt(-n)
	}
	if n < 10 {
		return string('0' + n)
	}
	return qainInt(n/10) + qainInt(n%10)
}

func (g *qainGame) ends(batch []*vttv1.Envelope, want string) {
	g.t.Helper()
	if g.waiting != nil {
		g.t.Fatalf("the use asks again: %v", g.waiting.GetQuestion())
	}
	if got := qainChanges(batch); got != want {
		g.t.Errorf("the use changes %q, want %q", got, want)
	}
}

func (g *qainGame) asks(name string, ordinal int32) *vttv1.Question {
	g.t.Helper()
	if g.waiting == nil {
		g.t.Fatalf("the use does not stop at %q", name)
	}
	q := g.waiting.GetQuestion()
	if q.GetName() != name || q.GetOrdinal() != ordinal {
		g.t.Fatalf("the question is %q of ordinal %d, want %q of %d", q.GetName(), q.GetOrdinal(), name, ordinal)
	}
	return q
}

func qainOption(l string) *vttv1.Given { return &vttv1.Given{Option: proto.String(l)} }
func qainAmount(n int32) *vttv1.Given  { return &vttv1.Given{Number: proto.Int32(n)} }
func qainChoose(id string) *vttv1.Given {
	return &vttv1.Given{TargetId: proto.String(id)}
}
func qainSay(s string) *vttv1.Given       { return &vttv1.Given{Text: proto.String(s)} }
func qainMarks(as ...string) *vttv1.Given { return &vttv1.Given{Options: as} }

func qainChange(resource, by, on string) string {
	return `{ "effect": "resource_change", "resource": "` + resource + `", "by": "` + by + `", "on": "` + on + `" }`
}

func qainLabels(q *vttv1.Question) string {
	out := []string{}
	for _, o := range q.GetOptions() {
		out = append(out, o.GetLabel()+"="+o.GetName())
	}
	return strings.Join(out, " ")
}

const qainMenu = `{ "input": "one", "ask": "caster", "question": "What does it do?", "as": "followed", "options": [
  { "label": "down", "name": "Knock them down" },
  { "label": "spill", "name": "Spill it", "if": { "value": "#target.kilo", "is": "at_least", "against": "1" } } ] }`

const qainMenuArms = `{ "branch": "followed", "arms": {
  "down": [ { "effect": "apply_condition", "condition": "foxed", "on": "target" } ],
  "spill": [ { "effect": "resource_change", "resource": "kilo", "by": "0 - 1", "on": "target" } ] } }`

// VTT-1441 VTT-1442
func TestQAINAUseStopsAtItsQuestionAndEndsInOneBatch(t *testing.T) {
	g := qainGameOf(t, `"usage": { "limited": { "resource": "lima", "cost": 2 } },`,
		qainChange("kilo", "4", "caster")+`,`+qainLap(`{ "roll": "1d20 + @caster.golf", "as": "swing" }, `+qainMenu+`, `+qainMenuArms))
	batch := g.use(qainUse("bo"), 13)
	if len(batch) != 1 {
		t.Fatalf("the use answers %d entries, want the one question: %v", len(batch), batch)
	}
	sf := g.waiting.GetSoFar()
	if sf.GetActorId() != "ada" || sf.GetAbilityId() != "delta" || !slices.Equal(sf.GetTargetIds(), []string{"bo"}) {
		t.Errorf("so_far is %v", sf)
	}
	if r := sf.GetRolls(); len(r) != 1 || r[0].GetTotal() != 15 || !slices.Equal(r[0].GetResults(), []int32{13}) ||
		!slices.Equal(r[0].GetSides(), []int32{20}) || r[0].GetTargetId() != "bo" {
		t.Errorf("so_far's rolls are %v", r)
	}
	q := g.asks("followed", 1)
	if q.GetKind() != vttv1.Question_KIND_ONE || q.GetWording() != "What does it do?" ||
		q.GetAskedActorId() != "ada" || q.GetAboutTargetId() != "bo" ||
		qainLabels(q) != "down=Knock them down spill=Spill it" {
		t.Errorf("the question is %v", q)
	}
	if c := q.GetConditions(); len(c) != 1 || c[0].GetKey() != "kilo" || c[0].GetValue() != 1 ||
		c[0].GetScope() != vttv1.AbilityUsed_Operand_SCOPE_TARGET || c[0].GetKind() != vttv1.AbilityUsed_Operand_KIND_CURRENT {
		t.Errorf("the conditions read are %v", c)
	}
	rest := g.reply(qainOption("spill"))
	g.ends(rest, "ada lima -2, ada kilo 4, bo kilo -1")
	if rest[0].GetAbilityUsed() == nil {
		t.Errorf("the batch a use appends does not open with its AbilityUsed: %v", rest)
	}

	g.use(qainUse("bo"), 13)
	g.ends(g.reply(qainOption("down")), "ada lima -2, ada kilo 4, bo +foxed")
}

// On chosen_names.
func TestQAINAReplyIsKeptWithTheNamesChosen(t *testing.T) {
	g := qainGameOf(t, "", qainLap(qainMenu))
	g.use(qainUse("bo"))
	batch, err := g.try(&vttv1.Given{Option: proto.String("down"), Name: "forged", ChosenNames: []string{"Forged"}})
	if err != nil {
		t.Fatal(err)
	}
	got := batch[0].GetUseReplied().GetGiven()
	if got.GetName() != "followed" || !slices.Equal(got.GetChosenNames(), []string{"Knock them down"}) || got.GetOption() != "down" {
		t.Errorf("the reply is kept as %v", got)
	}

	s := qainGameOf(t, "", qainSeveral(`"budget": "9", "options": [
		{ "as": "papa", "name": "Papa!", "cost": "1" }, { "as": "tango", "name": "Tango!", "cost": "2" },
		{ "as": "oscar", "name": "Oscar!", "cost": "3" } ]`))
	s.use(qainUse("bo"))
	batch, err = s.try(qainMarks("papa", "oscar"))
	if err != nil {
		t.Fatal(err)
	}
	if got := batch[0].GetUseReplied().GetGiven(); !slices.Equal(got.GetChosenNames(), []string{"Papa!", "Oscar!"}) {
		t.Errorf("several names are kept as %v", got)
	}
}

// VTT-1443 VTT-1442 D1
func TestQAINQuestionsInACallInAnArmInALapKeepTheirDice(t *testing.T) {
	g := qainGameOf(t, qainItem, `{ "roll": "2d6", "as": "first" }, `+qainLap(`
		{ "roll": "1d20", "as": "swing" },
		{ "compare": "swing", "is": "at_least", "against": "@target.golf", "then": "hit", "else": "miss", "as": "landed" },
		{ "branch": "landed", "arms": { "miss": [], "hit": [
			{ "call": "echo", "with": { "top": "@item.hotel + 1", "stat": "golf" }, "as": "extra" },
			`+qainChange("kilo", "$extra", "target")+` ] } }`)+`, { "roll": "1d4", "as": "last" },
		`+qainChange("lima", "$first + $last", "caster"),
		"procedures/echo.json", `{ "id": "echo", "params": { "top": "expr", "stat": "number" }, "steps": [
			{ "roll": "1d8", "as": "pre" },
			{ "input": "number", "ask": "caster", "question": "How many?", "at_least": "1", "at_most": "{top}", "none": 0, "as": "many" },
			{ "roll": "1d10", "as": "post" },
			{ "let": "$pre * 10 + $many + $post * 2 + @target.{stat}", "as": "sum" } ], "result": "sum" }`)
	cmd := qainUse("bo", "cy", "di")
	cmd.ReferenceId = "w1"
	// bo is hit, cy missed, di hit.
	g.use(cmd, 3, 5, 15, 2)
	q := g.asks("many", 1)
	if q.GetAboutTargetId() != "bo" || q.GetAtMost().GetValue() != 4 || q.GetAtLeast().GetValue() != 1 {
		t.Errorf("the first question is %v", q)
	}
	g.refused(qainAmount(5), "Choose a number from 1 to 4.")
	g.reply(qainAmount(4), 7, 6, 18, 1)
	if q := g.asks("many", 2); q.GetAboutTargetId() != "di" {
		t.Errorf("the second question is about %q", q.GetAboutTargetId())
	}
	batch := g.reply(qainAmount(2), 9, 2)
	// bo 2*10+4+7*2+5, di 1*10+2+9*2+9, ada 3+5+2.
	g.ends(batch, "bo kilo 43, di kilo 39, ada lima 10")
	used := qainUsed(t, batch)
	if used.GetReferenceId() != "w1" || used.GetEntryId() != "e1" {
		t.Errorf("the item of the use is %q of %q", used.GetReferenceId(), used.GetEntryId())
	}
	if n := len(used.GetRolls()); n != 9 {
		t.Errorf("the use holds %d rolls, want 9", n)
	}
}

// VTT-1443, D1: "a recorded die is handed out only for a die of the size recorded".
func TestQAINDiceAndRepliesThatNoLongerFitAreRefused(t *testing.T) {
	const gone = "This ability can no longer be finished as it began. The DM can break it off."
	steps := `{ "roll": "1d20", "as": "swing" }, ` +
		strings.Replace(qainNumber(`"at_least": "0", "at_most": "3"`), "mike", "papa", 1) + `, { "roll": "1d6", "as": "next" }, ` +
		strings.Replace(qainText, `"caster"`, `"dm"`, 1)
	fresh := func(t *testing.T) *qainGame {
		t.Helper()
		g := qainGameOf(t, "", steps)
		g.use(qainUse("bo"), 11)
		g.reply(qainAmount(2), 4)
		g.asks("mike", 2)
		return g
	}
	fresh(t).reply(qainSay("kilo"))
	for name, spoil := range map[string]func(*vttv1.UseAsked){
		"a die of another size":       func(w *vttv1.UseAsked) { w.SoFar.Rolls[0].Sides[0] = 12 },
		"a later die of another size": func(w *vttv1.UseAsked) { w.SoFar.Rolls[1].Sides[0] = 8 },
		"a die too many": func(w *vttv1.UseAsked) {
			w.SoFar.Rolls = append(w.SoFar.Rolls, &vttv1.AbilityUsed_Roll{Results: []int32{3}, Sides: []int32{6}, Total: 3})
		},
		"a reply of another kind": func(w *vttv1.UseAsked) {
			w.Given[0] = &vttv1.Given{Ordinal: 1, Name: "papa", Option: proto.String("zulu")}
		},
		"a reply out of the range": func(w *vttv1.UseAsked) { w.Given[0].Number = proto.Int32(4) },
	} {
		t.Run(name, func(t *testing.T) {
			g := fresh(t)
			spoil(g.waiting)
			g.refused(qainSay("kilo"), gone)
		})
	}
}

// VTT-1443, "Dice or replies that do not fit", under a ruleset edited while the
// question stood.
func TestQAINAUseIsNotFinishedUnderStepsThatNoLongerFit(t *testing.T) {
	const gone = "This ability can no longer be finished as it began. The DM can break it off."
	number := func(as string) string {
		return strings.Replace(qainNumber(`"at_least": "0", "at_most": "3"`), "mike", as, 1)
	}
	rest := `, ` + number("papa") + `, ` + number("tango") + `, ` + qainChange("kilo", "1", "caster")
	began := `{ "roll": "1d20", "as": "swing" }` + rest
	for name, tc := range map[string]struct {
		steps string
		fits  bool
	}{
		"the same steps":          {began, true},
		"a roll of another size":  {`{ "roll": "1d12", "as": "swing" }` + rest, false},
		"no roll":                 {rest[1:], false},
		"no open question":        {`{ "roll": "1d20", "as": "swing" }, ` + number("papa"), false},
		"no question at all":      {`{ "roll": "1d20", "as": "swing" }`, false},
		"another kind replied to": {`{ "roll": "1d20", "as": "swing" }, ` + strings.Replace(qainText, "mike", "papa", 1) + `, ` + number("tango"), false},
		"a narrower range":        {`{ "roll": "1d20", "as": "swing" }, ` + strings.Replace(number("papa"), `"3"`, `"1"`, 1) + `, ` + number("tango"), false},
	} {
		t.Run(name, func(t *testing.T) {
			g := qainGameOf(t, "", began)
			g.use(qainUse("bo"), 11)
			g.reply(qainAmount(2))
			g.asks("tango", 2)
			g.rs = qainGameOf(t, "", tc.steps).rs
			if tc.fits {
				g.ends(g.reply(qainAmount(1)), "ada kilo 1")
				return
			}
			g.refused(qainAmount(1), gone)
		})
	}
}

// VTT-1444
func TestQAINAReplyOutsideTheQuestionIsRefusedInItsWords(t *testing.T) {
	const notOne = "That is not one of the choices."
	one := qainGameOf(t, "", qainLap(qainMenu+`,`+qainMenuArms))
	one.use(qainUse("bo"))
	one.refused(qainOption("yankee"), notOne)
	one.refused(qainOption("Spill it"), notOne)
	one.refused(qainOption(""), notOne)
	one.ends(one.reply(qainOption("spill")), "bo kilo -1")

	several := qainGameOf(t, "", qainSeveral(`"budget": "#caster.kilo", "options": [
		{ "as": "papa", "name": "Papa", "cost": "1" }, { "as": "tango", "name": "Tango", "cost": "2" },
		{ "as": "oscar", "name": "Oscar", "cost": "@caster.golf * 2" },
		{ "as": "zulu", "name": "Zulu", "cost": "0", "if": { "value": "1", "is": "equal", "against": "2" } } ]`))
	several.use(qainUse("bo"))
	several.refused(qainMarks("yankee"), notOne)
	several.refused(qainMarks("papa", "zulu"), notOne)
	several.refused(qainMarks("papa", "papa"), "A choice can be made once.")
	several.refused(qainMarks("oscar"), "That costs more than there is to spend.")
	several.refused(qainMarks("papa", "oscar"), "That costs more than there is to spend.")
	several.reply(qainMarks("papa", "tango"))

	number := qainGameOf(t, "", qainNumber(`"at_least": "@caster.golf", "at_most": "#caster.lima", "none": 0`))
	number.use(qainUse("bo"))
	number.refused(qainAmount(1), "Choose a number from 2 to 4.")
	number.refused(qainAmount(5), "Choose a number from 2 to 4.")
	number.refused(qainAmount(-3), "Choose a number from 2 to 4.")
	for _, n := range []int32{2, 4} {
		if _, err := number.try(qainAmount(n)); err != nil {
			t.Errorf("%d is refused: %v", n, err)
		}
	}

	target := qainGameOf(t, "", qainTarget(`"range": 2, "among": "others"`))
	target.use(qainUse("bo"))
	const cannot = "That target cannot be chosen."
	target.refused(qainChoose("di"), cannot)
	target.refused(qainChoose("bo"), cannot)
	target.refused(qainChoose("ada"), cannot)
	target.refused(qainChoose("nix"), rules.UnknownTarget("nix").Error())
	target.reply(qainChoose("cy"))

	text := qainGameOf(t, "", qainText)
	text.use(qainUse("bo"))
	text.refused(qainSay(""), "Write something.")
	text.refused(qainSay(strings.Repeat("x", 8193)), "That text is too long.")
	text.refused(qainSay(strings.Repeat("å", 4097)), "That text is too long.")
	if _, err := text.try(qainSay(strings.Repeat("å", 4096))); err != nil {
		t.Errorf("a text at its bound is refused: %v", err)
	}

	ruling := qainGameOf(t, "", qainRuling)
	ruling.use(qainUse("bo"))
	ruling.refused(qainOption("yankee"), notOne)
	ruling.reply(qainOption("papa"))
}

// VTT-1444, the row "Another kind's field".
func TestQAINAReplyOfAnotherKindIsToldWhatTheQuestionAsksFor(t *testing.T) {
	kinds := []struct{ name, steps, words string }{
		{"one", qainOne(qainOneTwo + `, "as": "mike"`), "one of its choices"},
		{"several", qainSeveral(`"budget": "1", "options": [ { "as": "papa", "name": "Papa", "cost": "1" } ]`), "choices"},
		{"number", qainNumber(`"at_least": "0", "at_most": "3"`), "a number"},
		{"target", qainTarget(`"range": 9, "among": "any"`), "a target"},
		{"ruling", qainRuling, "one of its choices"},
		{"text", qainText, "text"},
	}
	right := map[string]func(*vttv1.Given){
		"one":     func(g *vttv1.Given) { g.Option = proto.String("papa") },
		"several": func(g *vttv1.Given) { g.Options = []string{"papa"} },
		"number":  func(g *vttv1.Given) { g.Number = proto.Int32(2) },
		"target":  func(g *vttv1.Given) { g.TargetId = proto.String("cy") },
		"text":    func(g *vttv1.Given) { g.Text = proto.String("papa") },
	}
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			g := qainGameOf(t, "", k.steps)
			g.use(qainUse("bo"))
			own := k.name
			if own == "ruling" {
				own = "one"
			}
			for other, set := range right {
				if other == own {
					continue
				}
				wrong := &vttv1.Given{}
				set(wrong)
				g.refused(wrong, "This question asks for "+k.words+".")
				both := &vttv1.Given{}
				set(both)
				right[own](both)
				g.refused(both, "This question asks for "+k.words+".")
			}
			good := &vttv1.Given{}
			right[own](good)
			g.reply(good)
		})
	}
}

// VTT-1444, "A step after an accepted reply may still refuse the use."
func TestQAINAStepAfterTheReplyMayRefuseIt(t *testing.T) {
	g := qainGameOf(t, "", qainNumber(`"at_least": "0", "at_most": "3"`)+`, { "roll": "1d6", "as": "papa" },
		{ "each": "count", "times": "$mike", "ceiling": 1, "steps": [ `+qainChange("kilo", "$papa", "caster")+` ] }`)
	g.use(qainUse("bo"))
	batch, err := g.try(qainAmount(2), 5)
	if err == nil || len(batch) != 0 || !strings.Contains(err.Error(), "each count") || !strings.Contains(err.Error(), "1") {
		t.Fatalf("a count over its ceiling answers %v, %v", batch, err)
	}
	g.ends(g.reply(qainAmount(1), 6), "ada kilo 6")
}

// VTT-1445
func TestQAINAnOptionIsOfferedExactlyWhenItsConditionHolds(t *testing.T) {
	g := qainGameOf(t, "", qainLap(qainMenu+`,`+qainMenuArms))
	// cy holds no kilo; bo holds one.
	g.use(qainUse("cy"))
	q := g.asks("followed", 1)
	if qainLabels(q) != "down=Knock them down" {
		t.Errorf("cy's question offers %q", qainLabels(q))
	}
	if c := q.GetConditions(); len(c) != 1 || c[0].GetValue() != 0 || c[0].GetKey() != "kilo" {
		t.Errorf("the condition that kept an option out is recorded as %v", c)
	}
	g.refused(qainOption("spill"), "That is not one of the choices.")
	g.ends(g.reply(qainOption("down")), "cy +foxed")

	for is, want := range map[string]string{
		"at_least": "eq hi", "more_than": "hi", "at_most": "lo eq", "less_than": "lo", "equal": "eq",
	} {
		opt := func(label, value string) string {
			return `{ "label": "` + label + `", "name": "N", "if": { "value": "` + value + `", "is": "` + is + `", "against": "@caster.golf" } }`
		}
		g := qainGameOf(t, "", qainOne(`"as": "mike", "none": "zulu", "options": [ `+
			opt("lo", "1")+`,`+opt("eq", "2")+`,`+opt("hi", "3")+` ]`))
		g.use(qainUse("bo"))
		if got := strings.ReplaceAll(qainLabels(g.asks("mike", 1)), "=N", ""); got != want {
			t.Errorf("%s offers %q, want %q", is, got, want)
		}
	}
}

// VTT-1445 VTT-1339
func TestQAINAQuestionReadsWhatTheUseHasDone(t *testing.T) {
	g := qainGameOf(t, `"usage": { "limited": { "resource": "lima", "cost": 3 } },`,
		qainChange("kilo", "4", "caster")+`, { "roll": "1d6", "as": "papa" }, `+
			qainNumber(`"at_least": "#caster.lima", "at_most": "#caster.kilo + $papa", "none": 0`))
	g.use(qainUse("bo"), 5)
	q := g.asks("mike", 1)
	if q.GetAtLeast().GetValue() != 1 || q.GetAtMost().GetValue() != 12 {
		t.Errorf("the range is %v to %v, want 1 to 12", q.GetAtLeast(), q.GetAtMost())
	}
	ops := q.GetAtMost().GetOperands()
	if len(ops) != 2 || ops[0].GetKey() != "kilo" || ops[0].GetValue() != 7 || ops[1].GetKey() != "papa" || ops[1].GetValue() != 5 {
		t.Errorf("the high end was read from %v", ops)
	}
	if got := g.st.Actors["ada"].GetResources()["kilo"].GetCurrent(); got != 3 {
		t.Errorf("a question left ada's kilo at %d", got)
	}
}

// VTT-1446
func TestQAINAnInputWithNothingToOfferAsksNothing(t *testing.T) {
	never := `"if": { "value": "1", "is": "equal", "against": "2" }`
	arms := `{ "branch": "mike", "arms": { "papa": [], "zulu": [ ` + qainFoxed + ` ] } }`
	options := `"as": "mike", "none": "zulu", "options": [ { "label": "papa", "name": "Papa", ` + never + ` } ]`
	for name, tc := range map[string]struct{ steps, want string }{
		"one":    {qainOne(options) + `,` + arms, "ada +foxed"},
		"ruling": {`{ "input": "ruling", "ask": "dm", "question": "So?", ` + options + ` },` + arms, "ada +foxed"},
		"several": {qainSeveral(`"budget": "9", "options": [ { "as": "mike", "name": "Papa", "cost": "1", `+never+` } ]`) +
			`, { "branch": "mike", "arms": { "chosen": [], "left": [ ` + qainFoxed + ` ] } }`, "ada +foxed"},
		"number": {qainNumber(`"at_least": "#caster.kilo + 1", "at_most": "#caster.kilo", "none": 7`) + `,` +
			qainChange("lima", "$mike", "caster"), "ada lima 7"},
		"target": {qainTarget(`"range": 0, "among": "others"`) + `, { "each": "chosen", "from": "mike", "steps": [ ` +
			qainChange("kilo", "1", "target") + ` ] }, ` + qainFoxed, "ada +foxed"},
	} {
		t.Run(name, func(t *testing.T) {
			g := qainGameOf(t, "", tc.steps)
			g.ends(g.use(qainUse("bo")), tc.want)
		})
	}
	// A range of one number is something to offer.
	g := qainGameOf(t, "", qainNumber(`"at_least": "#caster.kilo", "at_most": "3", "none": 7`))
	g.use(qainUse("bo"))
	g.asks("mike", 1)
}

// VTT-1446, "A question's ordinal counts every input the run reaches".
func TestQAINASilentInputBetweenTwoThatAskIsCounted(t *testing.T) {
	g := qainGameOf(t, "", strings.Replace(qainNumber(`"at_least": "0", "at_most": "9"`), "mike", "alpha", 1)+`,`+
		strings.Replace(qainNumber(`"at_least": "$alpha", "at_most": "4", "none": 6`), "mike", "echo", 1)+`,`+
		strings.Replace(qainNumber(`"at_least": "0", "at_most": "9"`), "mike", "india", 1)+`,`+
		qainChange("lima", "$alpha * 100 + $echo * 10 + $india", "caster"))
	g.st.Actors["ada"].Resources["lima"].Max = 9999
	g.use(qainUse("bo"))
	g.asks("alpha", 1)
	g.reply(qainAmount(5))
	g.asks("india", 3)
	g.ends(g.reply(qainAmount(8)), "ada lima 568")

	g.use(qainUse("bo"))
	g.reply(qainAmount(3))
	g.asks("echo", 2)
	g.reply(qainAmount(4))
	g.asks("india", 3)
	g.ends(g.reply(qainAmount(8)), "ada lima 348")
}

// VTT-1465. D4, several options each read as chosen or left.
func TestQAINSeveralBindsEachOptionChosenOrLeft(t *testing.T) {
	arm := func(as, by string) string {
		return `{ "branch": "` + as + `", "arms": { "chosen": [ ` + qainChange("kilo", by, "caster") + ` ],
			"left": [ ` + qainChange("lima", by, "caster") + ` ] } }`
	}
	steps := func(budget string) string {
		return qainSeveral(`"budget": "`+budget+`", "options": [
			{ "as": "papa", "name": "Papa", "cost": "1" }, { "as": "tango", "name": "Tango", "cost": "@caster.golf" },
			{ "as": "oscar", "name": "Oscar", "cost": "0" },
			{ "as": "zulu", "name": "Zulu", "cost": "0", "if": { "value": "1", "is": "equal", "against": "2" } } ]`) +
			`,` + arm("papa", "1") + `,` + arm("tango", "2") + `,` + arm("oscar", "3") + `,` + arm("zulu", "4")
	}
	g := qainGameOf(t, "", steps("3"))
	g.use(qainUse("bo"))
	q := g.asks("", 1)
	if q.GetKind() != vttv1.Question_KIND_SEVERAL || q.GetBudget().GetValue() != 3 ||
		qainLabels(q) != "papa=Papa tango=Tango oscar=Oscar" {
		t.Errorf("the question is %v", q)
	}
	costs := []int32{1, 2, 0}
	for i, o := range q.GetOptions() {
		if o.GetCost() == nil || o.GetCost().GetValue() != costs[i] {
			t.Errorf("option %q costs %v, want %d", o.GetLabel(), o.GetCost(), costs[i])
		}
	}
	for _, tc := range []struct {
		marks []string
		want  string
	}{
		{nil, "ada lima 1, ada lima 2, ada lima 3, ada lima 4"},
		{[]string{"tango"}, "ada lima 1, ada kilo 2, ada lima 3, ada lima 4"},
		{[]string{"papa", "tango"}, "ada kilo 1, ada kilo 2, ada lima 3, ada lima 4"},
		{[]string{"tango", "papa", "oscar"}, "ada kilo 1, ada kilo 2, ada kilo 3, ada lima 4"},
	} {
		g.use(qainUse("bo"))
		g.ends(g.reply(qainMarks(tc.marks...)), tc.want)
	}

	zero := qainGameOf(t, "", steps("0"))
	zero.use(qainUse("bo"))
	zero.asks("", 1)
	zero.refused(qainMarks("papa"), "That costs more than there is to spend.")
	zero.ends(zero.reply(qainMarks("oscar")), "ada lima 1, ada lima 2, ada kilo 3, ada lima 4")
}

// D3, on a cost below zero.
func TestQAINACostBelowZeroRefusesTheUse(t *testing.T) {
	g := qainGameOf(t, "", qainSeveral(`"budget": "9", "options": [
		{ "as": "papa", "name": "Papa", "cost": "1" }, { "as": "tango", "name": "Tango", "cost": "1 - @caster.golf" } ]`))
	batch, err := rules.Resolve(g.rs, g.st, qainUse("bo"), &qainDice{t: t})
	if err == nil || len(batch) != 0 {
		t.Errorf("a cost below zero answers %v, %v", batch, err)
	}
}

// VTT-1466 VTT-1467. What may be offered, and the lap over the one chosen.
func TestQAINAChosenTargetIsOfferedInReachAndStruck(t *testing.T) {
	offered := func(g *qainGame) string {
		ids := slices.Clone(g.waiting.GetQuestion().GetTargetIds())
		slices.Sort(ids)
		return strings.Join(ids, " ")
	}
	for _, tc := range []struct{ rest, want string }{
		{`"range": 1, "among": "any"`, "ada bo"},
		{`"range": 2, "among": "any"`, "ada bo cy"},
		{`"range": 3, "among": "any"`, "ada bo cy di"},
		{`"range": 3, "among": "others"`, "cy di"},
		{`"range": 5, "among": "others"`, "cy di"},
		{`"range": 6, "among": "others"`, "cy di ed"},
		{`"range": "@item.hotel", "among": "others"`, "cy di"},
	} {
		g := qainGameOf(t, qainItem, qainTarget(tc.rest))
		g.st = qainState(t, append(qainTable(),
			qainActor{id: "flo", noToken: true}, qainActor{id: "gus", x: 1, scene: "s2"}))
		cmd := qainUse("bo")
		cmd.ReferenceId = "w1"
		g.use(cmd)
		if got := offered(g); got != tc.want {
			t.Errorf("%s offers %q, want %q", tc.rest, got, tc.want)
		}
		if g.waiting.GetQuestion().GetKind() != vttv1.Question_KIND_TARGET {
			t.Errorf("the kind is %v", g.waiting.GetQuestion().GetKind())
		}
		g.refused(qainChoose("flo"), "That target cannot be chosen.")
		g.refused(qainChoose("gus"), "That target cannot be chosen.")
	}

	// A chosen lap inside a lap, and the outer target after it.
	g := qainGameOf(t, "", qainLap(qainTarget(`"range": 9, "among": "others"`)+`,
		{ "each": "chosen", "from": "mike", "steps": [
			{ "roll": "1d6", "as": "papa" },
			{ "bands": [ { "up_to": 3, "label": "low" }, { "label": "high" } ], "of": "papa", "as": "oscar" },
			{ "outcome": "oscar", "from": "papa" },
			{ "input": "text", "ask": "target", "question": "Say?", "as": "zulu" },
			`+qainChange("kilo", "@target.golf + $papa", "target")+` ] },
		`+qainChange("lima", "@target.golf", "target")))
	g.use(qainUse("bo", "di"))
	g.reply(qainChoose("cy"), 2)
	q := g.asks("zulu", 2)
	if q.GetAskedActorId() != "cy" || q.GetAboutTargetId() != "cy" || q.GetKind() != vttv1.Question_KIND_TEXT {
		t.Errorf("the question in the chosen lap is %v", q)
	}
	if ids := g.waiting.GetSoFar().GetChosenTargetIds(); !slices.Equal(ids, []string{"cy"}) {
		t.Errorf("so_far holds the targets chosen %v", ids)
	}
	g.reply(qainSay("papa"))
	if q := g.asks("mike", 3); q.GetAboutTargetId() != "di" {
		t.Errorf("the second lap asks about %q", q.GetAboutTargetId())
	}
	g.reply(qainChoose("ed"), 5)
	batch := g.reply(qainSay("tango"))
	g.ends(batch, "cy kilo 9, bo lima 5, ed kilo 16, di lima 9")
	used := qainUsed(t, batch)
	if !slices.Equal(used.GetChosenTargetIds(), []string{"cy", "ed"}) || !slices.Equal(used.GetTargetIds(), []string{"bo", "di"}) {
		t.Errorf("the use names %v and chose %v", used.GetTargetIds(), used.GetChosenTargetIds())
	}
	if o := used.GetOutcomes(); len(o) != 2 || o[0].GetTargetId() != "cy" || o[0].GetResult() != "low" ||
		o[1].GetTargetId() != "ed" || o[1].GetResult() != "high" {
		t.Errorf("the outcomes are %v", o)
	}
}

// VTT-1466. One target chosen by two inputs.
func TestQAINOneTargetChosenTwiceIsStruckTwice(t *testing.T) {
	second := strings.Replace(qainTarget(`"range": 9, "among": "others"`), "mike", "oscar", 1)
	g := qainGameOf(t, "", qainTarget(`"range": 9, "among": "others"`)+`,`+second+`,
		{ "each": "chosen", "from": "oscar", "steps": [ `+qainChange("kilo", "1", "target")+` ] },
		{ "each": "chosen", "from": "mike", "steps": [ `+qainChange("kilo", "2", "target")+` ] }`)
	g.use(qainUse("bo"))
	g.reply(qainChoose("cy"))
	batch := g.reply(qainChoose("cy"))
	g.ends(batch, "cy kilo 1, cy kilo 2")
	if ids := qainUsed(t, batch).GetChosenTargetIds(); !slices.Contains(ids, "cy") {
		t.Errorf("the use chose %v", ids)
	}
	g.use(qainUse("bo"))
	g.reply(qainChoose("cy"))
	g.ends(g.reply(qainChoose("di")), "di kilo 1, cy kilo 2")
}

// VTT-1468. A party member is offered whom it perceives, anyone else everyone in
// reach.
func TestQAINSightBoundsWhatAPartyMemberIsOffered(t *testing.T) {
	blind := func(asked, target string) bool { return target != "di" && (asked != "cy" || target != "ed") }
	steps := func(ask string) string {
		return qainLap(strings.Replace(qainTarget(`"range": 9, "among": "any"`), `"caster"`, `"`+ask+`"`, 1))
	}
	for _, tc := range []struct{ name, ask, lap, asked, want string }{
		{"the caster, of the party", "caster", "bo", "ada", "ada bo cy ed"},
		{"the lap's target, of the party", "target", "cy", "cy", "ada bo cy"},
		{"the lap's target, a creature", "target", "bo", "bo", "ada bo cy di ed"},
		{"the dm", "dm", "bo", "", "ada bo cy di ed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := qainGameOf(t, "", steps(tc.ask))
			g.sees = blind
			g.use(qainUse(tc.lap))
			q := g.asks("mike", 1)
			ids := slices.Clone(q.GetTargetIds())
			slices.Sort(ids)
			if got := strings.Join(ids, " "); got != tc.want || q.GetAskedActorId() != tc.asked {
				t.Errorf("%q is asked and offered %q, want %q and %q", q.GetAskedActorId(), got, tc.asked, tc.want)
			}
			if !strings.Contains(tc.want, "di") {
				g.refused(qainChoose("di"), rules.UnknownTarget("di").Error())
			} else {
				g.reply(qainChoose("di"))
			}
		})
	}
}

// VTT-1468. A target not seen is answered as no actor, before its
// reach or its team.
func TestQAINAnUnseenTargetIsAnsweredAsNoActorFirst(t *testing.T) {
	g := qainGameOf(t, "", qainTarget(`"range": 2, "among": "others"`))
	g.sees = func(_, target string) bool { return target != "ed" && target != "bo" }
	g.use(qainUse("bo"))
	g.refused(qainChoose("ed"), rules.UnknownTarget("ed").Error())
	g.refused(qainChoose("bo"), rules.UnknownTarget("bo").Error())
	g.refused(qainChoose("di"), "That target cannot be chosen.")

	teams := qainTeams(t, `"enemy"`, true)
	teams.player = true
	teams.sees = func(_, target string) bool { return target != "bo" }
	teams.refused(qainChoose("bo"), rules.UnknownTarget("bo").Error())
}

func qainTeams(t *testing.T, aim string, casterParty bool) *qainGame {
	t.Helper()
	files := qainFiles(true)
	files["abilities/delta.json"] = qainAbility("delta", qainAimAt,
		qainTarget(`"range": 9, "among": "any", "aim_at": [`+aim+`]`))
	g := &qainGame{t: t, rs: qainLoad(t, files), st: qainState(t, []qainActor{
		{id: "ada", x: 0, party: casterParty, team: "crew"}, {id: "bo", x: 1, team: "crew"},
		{id: "cy", x: 2, team: "rivals"}, {id: "di", x: 3, team: "locals"}, {id: "ed", x: 4},
	})}
	g.use(qainUse("bo"))
	return g
}

// VTT-1470
func TestQAINTeamsBoundWhatIsOffered(t *testing.T) {
	for _, tc := range []struct {
		aim   string
		party bool
		want  string
	}{
		{`"enemy"`, true, "cy di ed"},
		{`"own_team"`, true, "ada bo"},
		{`"own_team", "enemy"`, true, "ada bo cy di ed"},
		{`"enemy"`, false, "cy"},
		{`"neutral"`, false, "di"},
		{`"own_team", "enemy"`, false, "ada bo cy"},
	} {
		g := qainTeams(t, tc.aim, tc.party)
		ids := slices.Clone(g.waiting.GetQuestion().GetTargetIds())
		slices.Sort(ids)
		if got := strings.Join(ids, " "); got != tc.want {
			t.Errorf("%s, party %v, offers %q, want %q", tc.aim, tc.party, got, tc.want)
		}
	}
	g := qainTeams(t, `"enemy"`, true)
	g.player = true
	g.refused(qainChoose("bo"), "Delta may not be aimed at your own team.")
	if _, err := g.try(qainChoose("di")); err != nil {
		t.Errorf("a player is told of a stance: %v", err)
	}
	g.player = false
	g.refused(qainChoose("bo"), "Delta may not be aimed at BO: ADA and BO are both on The Crew.")
	g.refused(qainChoose("di"), "Delta may not be aimed at DI: The Crew and The Locals are neutral.")
	g.reply(qainChoose("cy"))

	own := qainTeams(t, `"own_team"`, true)
	own.player = true
	own.refused(qainChoose("cy"), "Delta may not be aimed outside your own team.")
}

// D3, whom a question is asked of.
func TestQAINARulingIsAskedOfTheDM(t *testing.T) {
	g := qainGameOf(t, "", qainLap(qainRuling+`, { "branch": "mike", "arms": {
		"papa": [ `+qainChange("kilo", "1", "target")+` ], "tango": [ `+qainChange("kilo", "2", "target")+` ] } }`))
	g.use(qainUse("bo"))
	q := g.asks("mike", 1)
	if q.GetKind() != vttv1.Question_KIND_RULING || q.GetAskedActorId() != "" || q.GetAboutTargetId() != "bo" ||
		qainLabels(q) != "papa=Papa tango=Tango" {
		t.Errorf("the ruling is %v", q)
	}
	g.ends(g.reply(qainOption("tango")), "bo kilo 2")
}

// VTT-1442, the log's own road: the fold holds the question, then takes the last
// batch.
func TestQAINAUseFoldsFromItsQuestionToItsEnd(t *testing.T) {
	g := qainGameOf(t, "", `{ "roll": "1d20", "as": "swing" }, `+qainLap(qainMenu+`,`+qainMenuArms))
	g.use(qainUse("bo"), 9)
	seq := int64(1000)
	apply := func(env *vttv1.Envelope) {
		t.Helper()
		seq++
		env.Sequence = seq
		if err := engine.Apply(g.st, env); err != nil {
			t.Fatalf("Apply %v: %v", env, err)
		}
	}
	apply(&vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: g.waiting}})
	batch, err := rules.Continue(g.rs, g.st, g.st.Waiting, &vttv1.Given{Ordinal: 1, Option: proto.String("spill")},
		&qainDice{t: t}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range batch {
		apply(env)
	}
	if g.st.Waiting != nil {
		t.Error("the use's last batch leaves its question open")
	}
	if got := g.st.Actors["bo"].GetResources()["kilo"].GetCurrent(); got != 0 {
		t.Errorf("bo holds %d kilo, want 0", got)
	}
}

// VTT-1457
func TestQAINARehearsalTakesEveryOption(t *testing.T) {
	bad := `{ "each": "count", "times": "2", "ceiling": 1, "steps": [ ` + qainFoxed + ` ] }`
	never := `"if": { "value": "1", "is": "equal", "against": "2" }`
	always := `"if": { "value": "1", "is": "equal", "against": "1" }`
	option := func(label, cond string) string {
		return `{ "label": "` + label + `", "name": "N"` + cond + ` }`
	}
	branch := func(name, at string, arms ...string) string {
		out := []string{}
		for _, a := range arms {
			body := ""
			if a == at {
				body = bad
			}
			out = append(out, `"`+a+`": [ `+body+` ]`)
		}
		return `, { "branch": "` + name + `", "arms": { ` + strings.Join(out, ", ") + ` } }`
	}
	plain := qainOne(`"as": "mike", "options": [ ` + option("papa", "") + `,` + option("tango", ", "+never) + `,` + option("oscar", "") + ` ]`)
	offered := qainOne(`"as": "mike", "none": "zulu", "options": [ ` + option("papa", ", "+always) + ` ]`)
	several := qainSeveral(`"budget": "1", "options": [ { "as": "papa", "name": "P", "cost": "1" }, { "as": "tango", "name": "T", "cost": "1" } ]`)
	number := qainNumber(`"at_least": "0", "at_most": "3"`)
	count := func(times, ceiling string) string {
		return `, { "each": "count", "times": "` + times + `", "ceiling": ` + ceiling + `, "steps": [ ` + qainFoxed + ` ] }`
	}
	second := strings.Replace(qainRuling, "mike", "echo", 1)
	nested := plain + `,` + second + `, { "branch": "mike", "arms": { "papa": [], "tango": [], "oscar": [ ` +
		branch("echo", "tango", "papa", "tango")[1:] + ` ] } }`
	for name, tc := range map[string]struct {
		steps string
		fault bool
	}{
		"no fault, one":                {plain + branch("mike", "", "papa", "tango", "oscar"), false},
		"behind the first option":      {plain + branch("mike", "papa", "papa", "tango", "oscar"), true},
		"behind one not offered":       {plain + branch("mike", "tango", "papa", "tango", "oscar"), true},
		"behind the last option":       {plain + branch("mike", "oscar", "papa", "tango", "oscar"), true},
		"no fault, a none":             {offered + branch("mike", "", "papa", "zulu"), false},
		"behind a none":                {offered + branch("mike", "zulu", "papa", "zulu"), true},
		"behind a ruling's option":     {qainRuling + branch("mike", "tango", "papa", "tango"), true},
		"no fault, several":            {several + branch("papa", "", "chosen", "left") + branch("tango", "", "chosen", "left"), false},
		"behind a choice made":         {several + branch("tango", "chosen", "chosen", "left"), true},
		"behind a choice left":         {several + branch("papa", "left", "chosen", "left"), true},
		"no fault, a number":           {number + count("$mike", "3"), false},
		"at a number's high end":       {number + count("$mike", "2"), true},
		"at a number's low end":        {number + count("3 - $mike", "2"), true},
		"no fault, a chosen target":    {qainTarget(`"range": 9, "among": "others"`) + `, { "each": "chosen", "from": "mike", "steps": [ ` + qainFoxed + ` ] }`, false},
		"behind a chosen target":       {qainTarget(`"range": 9, "among": "others"`) + `, { "each": "chosen", "from": "mike", "steps": [ ` + bad + ` ] }`, true},
		"behind a text":                {qainText + `,` + bad, true},
		"behind two options together":  {nested, true},
		"in a condition":               {qainOne(`"as": "mike", "options": [ ` + option("papa", "") + `,` + option("tango", `, "if": { "value": "1 / 0", "is": "equal", "against": "1" }`) + ` ]`), true},
		"in a cost not to be afforded": {qainSeveral(`"budget": "0", "options": [ { "as": "papa", "name": "P", "cost": "1 / (@caster.golf - 2)" } ]`), true},
	} {
		t.Run(name, func(t *testing.T) {
			g := qainGameOf(t, "", tc.steps)
			err := rules.Rehearse(g.rs, g.st, qainUse("bo"), &qainDice{t: t})
			if (err != nil) != tc.fault {
				t.Errorf("Rehearse answers %v, want a fault %v", err, tc.fault)
			}
		})
	}
}
