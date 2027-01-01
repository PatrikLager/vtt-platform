package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// facesRoller hands out faces in turn and counts what is left.
type facesRoller struct{ faces []int }

func (f *facesRoller) Roll(n, _ int) ([]int, int) {
	out, total := f.faces[:n:n], 0
	f.faces = f.faces[n:]
	for _, face := range out {
		total += face
	}
	return out, total
}

// asking is one use of golf by delta on echo, foxtrot standing beside them.
type asking struct {
	t    *testing.T
	rs   *Ruleset
	st   *engine.State
	dice *facesRoller
	sees Sees
	// events is what the use or the last reply appended.
	events []*vttv1.Envelope
}

func askingTable(t *testing.T, files map[string]string, faces ...int) *asking {
	t.Helper()
	rs := procedureRuleset()
	files[golfFile] = strings.Replace(files[golfFile], `"range": 1, "max_targets"`, `"range": 2, "max_targets"`, 1)
	compiled, _, _, err := compileProcedures(writeFixture(t, files), rs)
	if err != nil {
		t.Fatal(err)
	}
	rs.Compiled = compiled
	st := engine.NewState()
	st.Scenes["s"] = engine.Scene{ID: "s", GridWidth: 9, GridHeight: 9}
	for i, id := range []string{"delta", "echo", "foxtrot", "lone"} {
		st.Actors[id] = &vttv1.Actor{ActorId: id, Name: strings.ToUpper(id), Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
			Attributes: map[string]int32{"alfa": 2, "bravo": 3},
			Resources:  map[string]*vttv1.Resource{"victor": {Current: 5, Max: 9}, "whiskey": {Current: 4, Max: 9}}}
		if id != "lone" {
			st.Tokens["t"+id] = engine.Token{ID: "t" + id, SceneID: "s", ActorID: id, X: int32(i)}
		}
	}
	return &asking{t: t, rs: rs, st: st, dice: &facesRoller{faces: faces}}
}

func (a *asking) use(targets ...string) *asking {
	a.t.Helper()
	events, err := ResolveSeen(a.rs, a.st, &vttv1.UseAbility{ActorId: "delta", AbilityId: "golf", TargetIds: targets}, a.dice, a.sees)
	if err != nil {
		a.t.Fatal(err)
	}
	a.events = events
	return a
}

func (a *asking) waiting() *vttv1.UseAsked {
	a.t.Helper()
	last := a.events[len(a.events)-1].GetUseAsked()
	if last == nil {
		a.t.Fatalf("the use asks nothing: %v", a.events)
	}
	last = proto.Clone(last).(*vttv1.UseAsked)
	last.UseId = "u"
	return last
}

func (a *asking) question() *vttv1.Question { a.t.Helper(); return a.waiting().GetQuestion() }

func (a *asking) reply(g *vttv1.Given) *asking {
	a.t.Helper()
	events, err := Continue(a.rs, a.st, a.waiting(), g, a.dice, a.sees, false)
	if err != nil {
		a.t.Fatal(err)
	}
	a.events = events
	return a
}

func (a *asking) refuses(g *vttv1.Given, want string) {
	a.t.Helper()
	before := proto.Clone(a.waiting())
	events, err := Continue(a.rs, a.st, a.waiting(), g, a.dice, a.sees, false)
	if err == nil || !strings.HasSuffix(err.Error(), want) || events != nil {
		a.t.Errorf("reply %v = %v, %v, want the refusal %q", g, events, err, want)
	}
	if !proto.Equal(before, a.waiting()) {
		a.t.Error("the refusal changed the open question")
	}
}

func (a *asking) changes(want ...string) {
	a.t.Helper()
	expectLines(a.t, "events", told(a.events[2:]), want)
}

func option(label string) *vttv1.Given    { return &vttv1.Given{Option: &label} }
func options(as ...string) *vttv1.Given   { return &vttv1.Given{Options: as} }
func number(n int32) *vttv1.Given         { return &vttv1.Given{Number: &n} }
func chosenTarget(id string) *vttv1.Given { return &vttv1.Given{TargetId: &id} }
func typed(text string) *vttv1.Given      { return &vttv1.Given{Text: &text} }

func lose(by, on string) string {
	return fmt.Sprintf(`{"effect": "resource_change", "resource": "victor", "by": %q, "on": %q}`, by, on)
}

// VTT-1441
func TestAUseStopsAtItsQuestionWithItsDiceAndNoChange(t *testing.T) {
	body := strings.Replace(golf(lap(rollKilo+`, `+lose("0 - $kilo", "target")+`, `+strings.Replace(askOne, `"caster"`, `"target"`, 1)+
		`, {"branch": "lima", "arms": {"down": [], "off": []}}`)),
		`"at_will"`, `{"limited": {"resource": "whiskey", "cost": 1}}`, 1)
	a := askingTable(t, map[string]string{golfFile: body}, 4).use("echo")
	if len(a.events) != 1 {
		t.Fatalf("the use appends %v, want the question alone", a.events)
	}
	asked := a.waiting()
	if got := asked.GetSoFar(); got.GetActorId() != "delta" || got.GetAbilityId() != "golf" || !slices.Equal(got.GetTargetIds(), []string{"echo"}) ||
		len(got.GetRolls()) != 1 || got.GetRolls()[0].GetTotal() != 4 || got.GetOutcomeSummary() != "" {
		t.Errorf("so far = %v", got)
	}
	want := &vttv1.Question{Ordinal: 1, Name: "lima", Kind: vttv1.Question_KIND_ONE, Wording: "What follows?",
		AskedActorId: "echo", AboutTargetId: "echo",
		Options: []*vttv1.Question_Option{{Label: "down", Name: "Knock down"}, {Label: "off", Name: "Push off"}},
		Conditions: []*vttv1.AbilityUsed_Operand{{Scope: vttv1.AbilityUsed_Operand_SCOPE_CASTER,
			Kind: vttv1.AbilityUsed_Operand_KIND_CURRENT, Key: "victor", Value: 5}}}
	if !proto.Equal(asked.GetQuestion(), want) {
		t.Errorf("question = %v, want %v", asked.GetQuestion(), want)
	}
	a.reply(option("down"))
	if got := a.events[0].GetUseReplied(); !proto.Equal(got, &vttv1.UseReplied{UseId: "u", Given: &vttv1.Given{
		Ordinal: 1, Name: "lima", Option: proto.String("down"), ChosenNames: []string{"Knock down"}}}) {
		t.Errorf("replied = %v", got)
	}
	if used := a.events[1].GetAbilityUsed(); used.GetUseId() != "u" || len(used.GetRolls()) != 1 {
		t.Errorf("used = %v", used)
	}
	a.changes("changed delta whiskey -1 3 ability:golf:usage", "changed echo victor -4 1 ability:golf:effect")
}

// VTT-1465
func TestLaterStepsReadWhatWasGiven(t *testing.T) {
	arms := func(name, a, b string) string {
		return fmt.Sprintf(`{"branch": %q, "arms": {%q: [%s], %q: [%s]}}`, name, a, lose("0 - 1", "caster"), b, lose("0 - 2", "caster"))
	}
	for name, c := range map[string]struct {
		steps string
		reply *vttv1.Given
		want  []string
	}{
		"one":    {askOne + `, ` + arms("lima", "down", "off"), option("off"), []string{"changed delta victor -2 3 ability:golf:off"}},
		"ruling": {askRuling + `, ` + arms("lima", "cover", "open"), option("cover"), []string{"changed delta victor -1 4 ability:golf:cover"}},
		"several": {askSeveral + `, ` + arms("push", "chosen", "left") + `, ` + arms("daze", "chosen", "left"), options("daze"),
			[]string{"changed delta victor -2 3 ability:golf:left", "changed delta victor -1 2 ability:golf:chosen"}},
		"none of several": {askSeveral + `, ` + arms("push", "chosen", "left"), options(), []string{"changed delta victor -2 3 ability:golf:left"}},
		"number":          {askNumber + `, ` + lose("0 - $spent", "caster"), number(3), []string{"changed delta victor -3 2 ability:golf:effect"}},
		"target": {askTarget + `, {"each": "chosen", "from": "second", "steps": [` + lose("0 - @target.alfa", "target") + `]}`,
			chosenTarget("echo"), []string{"changed echo victor -2 3 ability:golf:effect"}},
		"text": {askText + `, ` + lose("0 - 1", "caster"), typed("Hold!"), []string{"changed delta victor -1 4 ability:golf:effect"}},
	} {
		t.Run(name, func(t *testing.T) {
			askingTable(t, map[string]string{golfFile: golf(`[` + c.steps + `]`)}).use("foxtrot").reply(c.reply).changes(c.want...)
		})
	}
}

// VTT-1466 VTT-1486 VTT-1487
func TestAChosenTargetIsNamedByTheUseAndItsOutcomeToldOfIt(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + rollKilo + `, ` + labelLima + `, ` + askTarget +
		`, {"each": "chosen", "from": "second", "steps": [{"let": "1", "as": "mike"}, {"roll": "1d20", "as": "november"}, {"outcome": "lima", "from": "kilo"}]}]`)}, 12, 7).use("foxtrot").reply(chosenTarget("echo"))
	used := a.events[1].GetAbilityUsed()
	lets, rolls := used.GetCompared(), used.GetRolls()
	if len(rolls) != 2 || rolls[0].GetTargetId() != "" || rolls[1].GetTargetId() != "echo" || lets[len(lets)-1].GetTargetId() != "echo" {
		t.Errorf("rolls = %v, compared = %v", rolls, lets)
	}
	if !slices.Equal(used.GetChosenTargetIds(), []string{"echo"}) || used.GetOutcomeSummary() != "Golf on foxtrot; Golf on echo: yes, rolled 12" {
		t.Errorf("used = %v", used)
	}
	anyone := strings.Replace(strings.Replace(askTarget, `"range": 1`, `"range": 2`, 1), `"others"`, `"any"`, 1)
	a = askingTable(t, map[string]string{golfFile: golf(`[` + anyone + `]`)}).use("foxtrot").reply(chosenTarget("foxtrot"))
	if got := a.events[1].GetAbilityUsed().GetOutcomeSummary(); got != "Golf on foxtrot" {
		t.Errorf("the summary of a target named and chosen = %q", got)
	}
}

// VTT-1442
func TestAFurtherQuestionHoldsTheTargetChosenAndTheRepliesGiven(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askTarget + `, {"each": "chosen", "from": "second", "steps": [` +
		strings.Replace(askOne, `"caster"`, `"target"`, 1) + `]}]`)}).use("foxtrot").reply(chosenTarget("echo"))
	if len(a.events) != 2 {
		t.Fatalf("the reply appends %v, want the reply and the question", a.events)
	}
	asked := a.waiting()
	if !slices.Equal(asked.GetSoFar().GetChosenTargetIds(), []string{"echo"}) || asked.GetQuestion().GetAskedActorId() != "echo" ||
		asked.GetQuestion().GetOrdinal() != 2 || len(asked.GetGiven()) != 1 || asked.GetGiven()[0].GetTargetId() != "echo" ||
		a.events[1].GetUseAsked().GetUseId() != "u" {
		t.Errorf("asked = %v", a.events[1])
	}
	a.reply(option("down"))
	if len(a.events) != 2 || a.events[1].GetAbilityUsed() == nil {
		t.Errorf("the last reply appends %v, want the use", a.events)
	}
}

// VTT-1442
func TestALaterQuestionHoldsEveryReplyGivenBeforeIt(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askRuling + `, ` + askNumber + `, ` + askText + `]`)}).use("echo")
	asked := a.reply(option("cover")).reply(number(2)).waiting()
	if given := asked.GetGiven(); len(given) != 2 || given[0].GetOption() != "cover" || given[1].GetNumber() != 2 {
		t.Errorf("given = %v, want the ruling and the number", given)
	}
}

// VTT-1466
func TestAChosenTargetStandsForItsOwnStepsAlone(t *testing.T) {
	files := map[string]string{golfFile: golf(lap(askTarget + `, {"each": "chosen", "from": "second", "steps": [` +
		lose("0 - 1", "target") + `]}, ` + lose("0 - 2", "target")))}
	askingTable(t, files).use("foxtrot").reply(chosenTarget("echo")).
		changes("changed echo victor -1 4 ability:golf:effect", "changed foxtrot victor -2 3 ability:golf:effect")
}

// VTT-1466
func TestATargetChosenInACallIsNotTheCallers(t *testing.T) {
	a := askingTable(t, map[string]string{
		golfFile: golf(`[` + askTarget + `, {"call": "oscar", "with": {}}, {"each": "chosen", "from": "second", "steps": [` +
			lose("0 - 1", "target") + `]}]`),
		oscarFile: called("oscar", `{}`, strings.Replace(askTarget, `"range": 1`, `"range": 2`, 1), ""),
	})
	a.st.Tokens["tlone"] = engine.Token{ID: "tlone", SceneID: "s", ActorID: "lone", X: 2, Y: 2}
	a.use("lone").reply(chosenTarget("echo")).reply(chosenTarget("foxtrot")).changes("changed echo victor -1 4 ability:golf:effect")
}

// VTT-1467
func TestATargetTheUseNamesIsNotAmongTheOthers(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + strings.Replace(askTarget, `"range": 1`, `"range": 2`, 1) + `]`)}).use("echo")
	if got := a.question().GetTargetIds(); !slices.Equal(got, []string{"foxtrot"}) {
		t.Errorf("offered %v, want foxtrot alone", got)
	}
}

// VTT-1445
func TestAnOptionWhoseConditionIsFalseIsNotOffered(t *testing.T) {
	files := map[string]string{golfFile: golf(`[` + askOne + `]`)}
	for victor, want := range map[int32]int{1: 1, 2: 2} {
		a := askingTable(t, files)
		a.st.Actors["delta"].Resources["victor"].Current = victor
		if got := a.use("echo").question().GetOptions(); len(got) != want {
			t.Errorf("with %d the options are %v, want %d", victor, got, want)
		}
		if got := a.question().GetConditions(); len(got) != 1 || got[0].GetValue() != victor {
			t.Errorf("with %d the conditions read %v", victor, got)
		}
		if want == 1 {
			a.refuses(option("off"), string(notAChoice))
		}
	}
}

// VTT-1446
func TestAnInputWithNothingToOfferAsksNothing(t *testing.T) {
	const never = `"if": {"value": "1", "is": "more_than", "against": "1"}`
	for name, steps := range map[string]string{
		"one": `{"input": "one", "ask": "dm", "question": "q", "options": [{"label": "up", "name": "Up", ` + never + `}], "none": "flat", "as": "lima"},
			{"branch": "lima", "arms": {"up": [], "flat": [` + lose("0 - 1", "caster") + `]}}`,
		"several": `{"input": "several", "ask": "dm", "question": "q", "budget": "9", "options": [{"as": "up", "name": "Up", "cost": "1", ` + never + `}]},
			{"branch": "up", "arms": {"chosen": [], "left": [` + lose("0 - 1", "caster") + `]}}`,
		"number": `{"input": "number", "ask": "dm", "question": "q", "at_least": "1", "at_most": "@caster.alfa - 2", "none": 1, "as": "up"},` + lose("0 - $up", "caster"),
		"target": strings.Replace(askTarget, `"range": 1`, `"range": 0`, 1) + `, {"each": "chosen", "from": "second", "steps": [` +
			lose("0 - 4", "target") + `]}, ` + lose("0 - 1", "caster"),
	} {
		t.Run(name, func(t *testing.T) {
			a := askingTable(t, map[string]string{golfFile: golf(`[` + steps + `]`)}).use("echo")
			if a.events[0].GetAbilityUsed() == nil || len(a.events[0].GetAbilityUsed().GetChosenTargetIds()) != 0 {
				t.Fatalf("the use appends %v, want the use done", a.events)
			}
			if got := a.events[1].GetResourceChanged(); len(a.events) != 2 || got.GetActorId() != "delta" || got.GetDelta() != -1 {
				t.Errorf("the use appends %v, want delta's change alone", a.events[1:])
			}
		})
	}
}

// VTT-1443
func TestARecordedDieKeepsItsFaceAndALaterOneIsRolled(t *testing.T) {
	a := askingTable(t, map[string]string{
		oscarFile: called("oscar", `{}`, `{"roll": "2d6", "as": "tango"}, `+askNumber+`, {"roll": "1d8", "as": "sierra"}`, `, "result": "sierra"`),
		golfFile:  golf(`[` + rollKilo + `, ` + lap(`{"call": "oscar", "with": {}, "as": "lima"}, ` + lose("0 - $lima", "target"))[1:]),
	}, 11, 1, 2, 3, 4, 5, 6).use("echo", "foxtrot")
	first := a.question()
	a.reply(number(0))
	second := a.question()
	if first.GetAboutTargetId() != "echo" || second.GetAboutTargetId() != "foxtrot" || second.GetOrdinal() != 2 {
		t.Errorf("questions = %v, %v", first, second)
	}
	a.reply(number(1))
	var faces []int32
	for _, roll := range a.events[1].GetAbilityUsed().GetRolls() {
		faces = append(faces, roll.GetResults()...)
	}
	if !slices.Equal(faces, []int32{11, 1, 2, 3, 4, 5, 6}) || len(a.dice.faces) != 0 {
		t.Errorf("faces = %v with %v left, want each rolled once", faces, a.dice.faces)
	}
	a.changes("changed echo victor -3 2 ability:golf:effect", "changed foxtrot victor -6 0 ability:golf:effect")
}

// VTT-1444
func TestAReplyOutsideTheQuestionIsRefusedInPlainWords(t *testing.T) {
	type refused struct {
		given *vttv1.Given
		want  string
	}
	both := func(g *vttv1.Given) *vttv1.Given { g.Text = proto.String("x"); return g }
	for name, c := range map[string]struct {
		step    string
		replies []refused
	}{
		"one": {askOne, []refused{{option("gone"), "That is not one of the choices."}, {number(1), "This question asks for one of its choices."},
			{both(option("down")), "This question asks for one of its choices."}, {&vttv1.Given{}, "This question asks for one of its choices."}}},
		"ruling": {askRuling, []refused{{option("gone"), "That is not one of the choices."}, {options("cover"), "This question asks for one of its choices."}}},
		"several": {askSeveral, []refused{{options("push", "push"), "A choice can be made once."}, {options("gone"), "That is not one of the choices."},
			{option("push"), "This question asks for choices."}}},
		"over the budget": {strings.Replace(askSeveral, `"budget": "3"`, `"budget": "2"`, 1),
			[]refused{{options("push", "daze"), "That costs more than there is to spend."}}},
		"number": {askNumber, []refused{{number(-1), "Choose a number from 0 to 5."}, {number(6), "Choose a number from 0 to 5."},
			{typed("3"), "This question asks for a number."}}},
		"target": {askTarget, []refused{{chosenTarget("delta"), "That target cannot be chosen."}, {chosenTarget("foxtrot"), "That target cannot be chosen."},
			{chosenTarget("lone"), "That target cannot be chosen."}, {chosenTarget("ghost"), `unknown target actor "ghost"`},
			{option("echo"), "This question asks for a target."}}},
		"text": {askText, []refused{{typed(" \n"), "Write something."}, {typed(strings.Repeat("x", maxTextBytes+1)), "That text is too long."},
			{number(1), "This question asks for text."}}},
	} {
		t.Run(name, func(t *testing.T) {
			a := askingTable(t, map[string]string{golfFile: golf(`[` + c.step + `]`)}).use("foxtrot")
			for _, r := range c.replies {
				a.refuses(r.given, r.want)
			}
		})
	}
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askSeveral + `]`)}).use("foxtrot")
	a.reply(options("push", "daze"))
	a = askingTable(t, map[string]string{golfFile: golf(`[` + strings.Replace(askSeveral, `"budget": "3"`, `"budget": "0 - 1"`, 1) + `]`)}).use("foxtrot")
	a.refuses(options("push"), "That costs more than there is to spend.")
	a.reply(options())
	a = askingTable(t, map[string]string{golfFile: golf(`[` + askText + `]`)}).use("foxtrot")
	a.reply(typed(strings.Repeat("x", maxTextBytes)))
}

// VTT-1444
func TestAStepAfterTheReplyMayRefuseTheUse(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askNumber +
		`, {"each": "count", "times": "$spent", "ceiling": 2, "steps": [` + lose("0 - 1", "caster") + `]}]`)}).use("echo")
	a.refuses(number(3), "the count is above the ceiling of 2")
	a.reply(number(2)).changes("changed delta victor -1 4 ability:golf:effect", "changed delta victor -1 3 ability:golf:effect")
}

func TestACostBelowNothingRefusesTheUse(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + strings.Replace(askSeveral, `"@caster.alfa"`, `"0 - @caster.alfa"`, 1) + `]`)})
	_, err := Resolve(a.rs, a.st, &vttv1.UseAbility{ActorId: "delta", AbilityId: "golf", TargetIds: []string{"echo"}}, a.dice)
	if err == nil || !strings.HasSuffix(err.Error(), `option "daze" costs less than nothing`) {
		t.Errorf("a cost below nothing = %v", err)
	}
}

// VTT-1444 VTT-1468
func TestATargetIsOfferedByTheSightOfThePlayersCharacterAsked(t *testing.T) {
	files := map[string]string{golfFile: golf(`[` + strings.Replace(strings.Replace(askTarget, `"range": 1`, `"range": 2`, 1), `"others"`, `"any"`, 1) + `]`)}
	seesAllBut := func(hidden string) Sees {
		return func(asked, id string) bool {
			if asked != "delta" {
				t.Errorf("sight was asked of %q", asked)
			}
			return id != hidden
		}
	}
	a := askingTable(t, files)
	a.sees = seesAllBut("echo")
	if got := a.use("foxtrot").question().GetTargetIds(); !slices.Equal(got, []string{"delta", "echo", "foxtrot"}) {
		t.Errorf("a creature is offered %v, want everyone in reach", got)
	}
	a.st.Actors["delta"].Kind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	a.refuses(chosenTarget("echo"), `unknown target actor "echo"`)
	if got := a.use("foxtrot").question().GetTargetIds(); !slices.Equal(got, []string{"delta", "foxtrot"}) {
		t.Errorf("a player's character is offered %v, want those it sees", got)
	}
}

// VTT-1444 VTT-1470
func TestATargetIsOfferedByTeam(t *testing.T) {
	rs := func(a *asking, aimAt ...Relation) {
		a.rs.AimByTeam = true
		step := a.rs.Compiled["golf"].Procedure[0].(InputStep)
		step.AimAt = aimAt
		a.rs.Compiled["golf"].Procedure[0] = step
		a.st.Teams = map[string]engine.Team{
			"red":  {Name: "Red", Stances: map[string]vttv1.Stance{"blue": vttv1.Stance_STANCE_ALLIED}},
			"blue": {Name: "Blue", Stances: map[string]vttv1.Stance{"red": vttv1.Stance_STANCE_ALLIED}}}
		a.st.Actors["delta"].TeamId, a.st.Actors["echo"].TeamId, a.st.Actors["foxtrot"].TeamId = "red", "red", "blue"
	}
	files := map[string]string{golfFile: golf(`[` + strings.Replace(askTarget, `"range": 1, "among": "others"`, `"range": 2, "among": "any"`, 1) + `]`)}
	a := askingTable(t, files)
	rs(a, Allied)
	if got := a.use("echo").question().GetTargetIds(); !slices.Equal(got, []string{"foxtrot"}) {
		t.Errorf("a creature is offered %v, want the allied", got)
	}
	if a.question().GetAimsAtEnemy() {
		t.Error("a choice of the allied says that it may be aimed at an enemy")
	}
	a.refuses(chosenTarget("echo"), "Golf may not be aimed at ECHO: DELTA and ECHO are both on Red.")
	_, err := Continue(a.rs, a.st, a.waiting(), chosenTarget("echo"), a.dice, nil, true)
	if err == nil || err.Error() != "Golf may not be aimed at your own team." {
		t.Errorf("a player is told %v", err)
	}
	a = askingTable(t, files)
	rs(a, Enemy)
	a.st.Actors["delta"].Kind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	if got := a.use("echo").question().GetTargetIds(); !slices.Equal(got, []string{"foxtrot"}) {
		t.Errorf("a player's character is offered %v, want everyone outside its team", got)
	}
	if !a.question().GetAimsAtEnemy() {
		t.Error("a choice of an enemy does not say so")
	}
	a.rs.AimByTeam = false
	if a.use("echo").question().GetAimsAtEnemy() {
		t.Error("a ruleset that sorts no aim says that a choice may be aimed at an enemy")
	}
	a.rs.AimByTeam = true
	step := a.rs.Compiled["golf"].Procedure[0].(InputStep)
	step.Ask = askDM
	a.rs.Compiled["golf"].Procedure[0] = step
	if last := a.use("echo").events; last[len(last)-1].GetUseAsked() != nil {
		t.Errorf("the DM is offered %v where nobody is an enemy", a.question().GetTargetIds())
	}
}

// VTT-1469. Leaving one out, or refusing one, would tell who stands with the
// user.
func TestAnotherTeamsAbilityTellsThePlayerAskedNothingOfItsTeam(t *testing.T) {
	for _, aimAt := range [][]Relation{{Enemy}, {OwnTeam}} {
		body := lap(strings.NewReplacer(`"range": 1, "among": "others"`, `"range": 2, "among": "any"`, `"caster"`, `"target"`).Replace(askTarget))
		a := askingTable(t, map[string]string{golfFile: golf(body)})
		a.rs.AimByTeam = true
		each := a.rs.Compiled["golf"].Procedure[0].(EachStep)
		step := each.Steps[0].(InputStep)
		step.AimAt = aimAt
		each.Steps[0] = step
		a.st.Teams = map[string]engine.Team{
			"red":  {Name: "Red", Stances: map[string]vttv1.Stance{"blue": vttv1.Stance_STANCE_ENEMY}},
			"blue": {Name: "Blue", Stances: map[string]vttv1.Stance{"red": vttv1.Stance_STANCE_ENEMY}}}
		a.st.Actors["delta"].TeamId, a.st.Actors["foxtrot"].TeamId, a.st.Actors["echo"].TeamId = "red", "red", "blue"
		a.st.Actors["echo"].Kind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
		if got := a.use("echo").question().GetTargetIds(); !slices.Equal(got, []string{"delta", "echo", "foxtrot"}) {
			t.Errorf("aimed at %v, the player's character is offered %v, want everyone in reach", aimAt, got)
		}
		for _, id := range []string{"echo", "foxtrot"} {
			if _, err := Continue(a.rs, a.st, a.waiting(), chosenTarget(id), a.dice, nil, true); err != nil {
				t.Errorf("aimed at %v, the player choosing %s is told %v", aimAt, id, err)
			}
		}
		refused := "echo"
		if aimAt[0] == Enemy {
			refused = "foxtrot"
		}
		if _, err := Continue(a.rs, a.st, a.waiting(), chosenTarget(refused), a.dice, nil, false); err == nil {
			t.Errorf("aimed at %v, the DM may choose %s", aimAt, refused)
		}
	}
}

// VTT-1445. A condition may guard its option's cost.
func TestAnOptionNotOfferedHasNoCost(t *testing.T) {
	guarded := strings.Replace(askSeveral, `"cost": "1"`, `"cost": "1 / (#caster.victor - 5)", "if": {"value": "#caster.victor", "is": "less_than", "against": "5"}`, 1)
	q := askingTable(t, map[string]string{golfFile: golf(`[` + guarded + `]`)}).use("echo").question()
	for _, o := range q.GetOptions() {
		if o.GetLabel() != "daze" {
			t.Errorf("offered %v", o)
		}
	}
	if len(q.GetOptions()) != 1 {
		t.Errorf("%d options are offered, want the other one", len(q.GetOptions()))
	}
}

// VTT-1446. A grant may make the actor asked a player's character while the use
// waits, and a target input before the open question may then offer others.
func TestAUseGoesOnWhenTheActorAskedChangesKind(t *testing.T) {
	first := strings.Replace(askTarget, `"second"`, `"first"`, 1)
	files := map[string]string{golfFile: golf(`[` + first + `, ` + askNumber + `, {"each": "chosen", "from": "first", "steps": [` +
		lose("0 - $spent", "target") + `]}]`)}
	party, creature := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	blind := func(string, string) bool { return false }

	a := askingTable(t, files)
	a.sees = blind
	a.use("foxtrot").reply(chosenTarget("echo"))
	a.st.Actors["delta"].Kind = party
	a.reply(number(2)).changes("changed echo victor -2 3 ability:golf:effect")

	a = askingTable(t, files)
	a.sees = blind
	a.st.Actors["delta"].Kind = party
	if got := a.use("foxtrot").question(); got.GetKind() != vttv1.Question_KIND_NUMBER || got.GetOrdinal() != 2 {
		t.Fatalf("question = %v, want the number, the second input met", got)
	}
	a.st.Actors["delta"].Kind = creature
	a.reply(number(2)).changes()
}

// VTT-1443
func TestAUseTheRulesetNoLongerFitsIsNotFinished(t *testing.T) {
	const began = `{"roll": "1d6", "as": "tango"}, ` + askNumber
	for name, now := range map[string]string{
		"a die of another size":     `{"roll": "1d8", "as": "tango"}, ` + askNumber,
		"another die":               `{"roll": "2d6", "as": "tango"}, ` + askNumber,
		"no die":                    askNumber,
		"another name":              `{"roll": "1d6", "as": "tango"}, ` + strings.Replace(askNumber, `"spent"`, `"paid"`, 1),
		"another kind":              `{"roll": "1d6", "as": "tango"}, ` + strings.Replace(askRuling, `"lima"`, `"spent"`, 1),
		"no question":               `{"roll": "1d6", "as": "tango"}`,
		"a question before the one": `{"roll": "1d6", "as": "tango"}, ` + askText + `, ` + askNumber,
	} {
		t.Run(name, func(t *testing.T) {
			a := askingTable(t, map[string]string{golfFile: golf(`[` + began + `]`)}, 4).use("echo")
			a.rs = askingTable(t, map[string]string{golfFile: golf(`[` + now + `]`)}).rs
			_, err := Continue(a.rs, a.st, a.waiting(), number(1), a.dice, nil, false)
			if !errors.Is(err, ErrUnfinishable) {
				t.Errorf("Continue = %v, want %v", err, ErrUnfinishable)
			}
		})
	}
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askRuling + `, ` + askNumber + `]`)}).use("echo").reply(option("cover"))
	a.rs = askingTable(t, map[string]string{golfFile: golf(`[` + strings.ReplaceAll(askRuling, `"cover"`, `"wall"`) + `, ` + askNumber + `]`)}).rs
	a.refuses(number(1), string(ErrUnfinishable))
	a = askingTable(t, map[string]string{golfFile: golf(`[` + askRuling + `, ` + askNumber + `]`)}).use("echo").reply(option("cover"))
	a.rs = askingTable(t, map[string]string{golfFile: golf(`[` + strings.Replace(askRuling, `"lima"`, `"shelter"`, 1) + `, ` + askNumber + `]`)}).rs
	a.refuses(number(1), string(ErrUnfinishable))
}

// VTT-1457
func TestARehearsalTakesEveryOptionAndBothEndsOfANumber(t *testing.T) {
	zero := func(divisor string) string { return lose("1 / ("+divisor+")", "caster") }
	arms := func(name, good, bad string) string {
		return fmt.Sprintf(`{"branch": %q, "arms": {%q: [], %q: [%s]}}`, name, good, bad, zero("0"))
	}
	for name, steps := range map[string]string{
		"the second option": askOne + `, ` + arms("lima", "down", "off"),
		"the first option":  askOne + `, ` + arms("lima", "off", "down"),
		"one chosen":        askSeveral + `, ` + arms("daze", "left", "chosen"),
		"one left":          askSeveral + `, ` + arms("daze", "chosen", "left"),
		"the low end":       askNumber + `, ` + zero("$spent"),
		"the high end":      askNumber + `, ` + zero("$spent - 5"),
		"the chosen target": askTarget + `, {"each": "chosen", "from": "second", "steps": [` + zero("0") + `]}`,
		"a cost":            strings.Replace(askSeveral, `"cost": "1"`, `"cost": "1 / (#caster.victor - 5)"`, 1),
		"a condition":       strings.Replace(askOne, `"against": "2"`, `"against": "1 / (#caster.victor - 5)"`, 1),
		"what stands for none": `{"input": "number", "ask": "dm", "question": "q",
			"at_least": "1", "at_most": "#caster.victor - 5", "none": 7, "as": "spent"}, ` + zero("$spent - 7"),
	} {
		t.Run(name, func(t *testing.T) {
			a := askingTable(t, map[string]string{golfFile: golf(`[` + steps + `]`)})
			err := Rehearse(a.rs, a.st, &vttv1.UseAbility{ActorId: "delta", AbilityId: "golf", TargetIds: []string{"echo"}}, a.dice)
			if err == nil || !strings.Contains(err.Error(), "division by zero") {
				t.Errorf("Rehearse = %v, want the division by zero", err)
			}
		})
	}
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askText + `, ` + askNumber + `, ` + lose("$spent", "caster") + `]`)})
	if err := Rehearse(a.rs, a.st, &vttv1.UseAbility{ActorId: "delta", AbilityId: "golf", TargetIds: []string{"echo"}}, a.dice); err != nil {
		t.Errorf("Rehearse of a use with no fault = %v", err)
	}
}

// The expressions of an input are among those a use reads (VTT-1349).
func TestReadsHoldsEveryExpressionOfAnInput(t *testing.T) {
	a := askingTable(t, map[string]string{golfFile: golf(`[` + askSeveral + `, ` + askNumber + `, ` + askOne + `]`)})
	var got []string
	for _, read := range a.rs.Compiled["golf"].Reads() {
		got = append(got, read.Where+" "+read.Expr.String())
	}
	want := []string{`input "Spend." 1`, `input "Spend." @caster.alfa`, `input "Spend." 3`, `input "How much?" 0`,
		`input "How much?" #caster.victor`, `input "What follows?" #caster.victor`, `input "What follows?" 2`}
	expectLines(t, "reads", got, want)
}
