package rules

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

const (
	rollPool = `{"roll": "4d6", "as": "pool"}`
	noDice   = `reads the dice of %q, and it holds none: a roll step binds a roll's dice, and a procedure is handed them`
	// thrownFile is a procedure that counts the dice of a roll it is handed.
	thrownFile = "procedures/quebec.json"
)

// counting is the procedure quebec: it is handed a roll, and hands back how
// many of its dice show floor or more.
func counting(floor string) string {
	return called("quebec", `{"thrown": "roll"}`,
		`{"let": "count($thrown where face at_least `+floor+`)", "as": "hits"}`, `, "result": "hits"`)
}

// VTT-1388
func TestARulesetReadingTheDiceOfARollLoads(t *testing.T) {
	expectCompiles(t, map[string]map[string]string{
		"in a let": {golfFile: golf(`[` + rollPool +
			`, {"let": "count($pool where face at_least 5)", "as": "kilo"}]`)},
		"in a by": {golfFile: golf(`[` + rollPool + `, {"effect": "resource_change",
			"resource": "victor", "by": "0 - sum($pool where rank at_most 2)", "on": "caster"}]`)},
		"in a times": {golfFile: golf(`[` + rollPool + `, {"each": "count",
			"times": "count($pool where face equal 6)", "ceiling": 4, "steps": [` + letKilo + `]}]`)},
		"after a branch each arm of which rolled the name": {golfFile: golf(`[` + letKilo + `, ` +
			labelLima + `, {"branch": "lima", "arms": {"yes": [{"roll": "2d6", "as": "pool"}],
			"no": [{"roll": "3d6", "as": "pool"}]}}, {"let": "max($pool)", "as": "tango"}]`)},
		"rolled and read in a lap": {golfFile: golf(lap(rollPool +
			`, {"let": "min($pool where rank more_than 1)", "as": "tango"}`))},
		"its total read beside its dice": {golfFile: golf(`[` + rollPool +
			`, {"let": "$pool - sum($pool where rank more_than 3)", "as": "kilo"}]`)},
	})
}

// VTT-1392
func TestAReadingOfANameThatHoldsNoDiceIsRefused(t *testing.T) {
	read := `{"let": "count($kilo)", "as": "tango"}`
	oscar := called("oscar", `{}`, rollKilo, `, "result": "kilo"`)
	expectRefusals(t, map[string]refusal{
		"a let's name": in(`[`+letKilo+`, `+read+`]`, "procedure[1].let", fmt.Sprintf(noDice, "kilo")),
		"a call's rolled result": in(`[{"call": "oscar", "with": {}, "as": "kilo"}, `+read+`]`,
			"procedure[1].let", fmt.Sprintf(noDice, "kilo")).with(oscarFile, oscar),
		"a label": in(`[`+rollKilo+`, `+labelLima+`, {"let": "count($lima)", "as": "tango"}]`,
			"procedure[2].let", `reads "lima" as a number, and it holds a label`),
		"a name no step bound": in(`[`+read+`]`, "procedure[0].let",
			`reads "kilo", which no earlier step on this path bound`),
		"rolled in one arm alone": in(`[{"let": "1", "as": "mike"}, {"compare": "mike",
			"is": "at_least", "against": "10", "then": "yes", "else": "no", "as": "lima"},
			{"branch": "lima", "arms": {"yes": [`+rollKilo+`], "no": []}}, `+read+`]`,
			"procedure[3].let", `reads "kilo", which not every path to this step bound`),
		"rolled in one arm and handed back rolled in the other": in(`[{"let": "1", "as": "mike"},
			{"compare": "mike", "is": "at_least", "against": "10", "then": "yes", "else": "no",
			"as": "lima"}, {"branch": "lima", "arms": {"yes": [`+rollKilo+`],
			"no": [{"call": "oscar", "with": {}, "as": "kilo"}]}}, `+read+`]`,
			"procedure[3].let", fmt.Sprintf(noDice, "kilo")).with(oscarFile, oscar),
		"rolled in a lap and read after it": in(`[{"each": "target", "steps": [`+rollKilo+`]}, `+read+`]`,
			"procedure[1].let", `reads "kilo", which not every path to this step bound`),
		"in a condition": in(`[`+rollPool+`, `+letKilo+
			`, {"let": "count($pool where face at_least count($kilo))", "as": "tango"}]`,
			"procedure[2].let", fmt.Sprintf(noDice, "kilo")),
	})
}

// VTT-1393
func TestAReadingStandsOnlyInALetAByOrATimes(t *testing.T) {
	const stands = `holds count($pool), and a reading stands in a let, a by or a times`
	expectRefusals(t, map[string]refusal{
		"a roll": in(`[`+rollPool+`, {"roll": "1d6 + count($pool)", "as": "kilo"}]`,
			"procedure[1].roll", stands),
		"an against": in(`[`+rollPool+`, {"compare": "pool", "is": "at_least",
			"against": "count($pool)", "then": "yes", "else": "no", "as": "lima"}]`,
			"procedure[1].against", stands),
		"a value handed to an expr parameter": in(`[`+rollPool+
			`, {"call": "oscar", "with": {"more": "count($pool)"}}]`, "procedure[1].with.more",
			`reads $pool, and a procedure reads none of its caller's names`).
			with(oscarFile, called("oscar", `{"more": "expr"}`, `{"let": "{more}", "as": "kilo"}`, ``)),
	})
}

// VTT-1393
func TestAReadingOutsideAStepIsRefused(t *testing.T) {
	e, err := Parse("count($pool where face at_least 5)")
	if err != nil {
		t.Fatal(err)
	}
	err = nameOutsideAStep("alfa.json", "bravo", e)
	const want = `rules: alfa.json: field "bravo": reads $pool, and only a step of a procedure reads a bound name`
	if err == nil || err.Error() != want {
		t.Errorf("a reading outside a step = %v, want %q", err, want)
	}
}

// VTT-1394
func TestAReadingsConditionReadsSheetsNumbersAndReadings(t *testing.T) {
	where := func(right string) string {
		return `[` + rollPool + `, ` + letKilo + `, {"let": "count($pool where face at_least ` +
			right + `)", "as": "tango"}]`
	}
	expectCompiles(t, map[string]map[string]string{
		"a literal":      {golfFile: golf(where("5"))},
		"a sheet":        {golfFile: golf(where("@caster.alfa + ^caster.victor"))},
		"a bound number": {golfFile: golf(where("$kilo + 1"))},
		"another roll's total": {golfFile: golf(`[` + rollPool + `, ` + `{"roll": "1d6", "as": "sierra"}, ` +
			`{"let": "count($pool where face more_than $sierra)", "as": "tango"}]`)},
		"a reading": {golfFile: golf(where("count($pool) - 3"))},
		"the target in a lap": {golfFile: golf(lap(rollPool +
			`, {"let": "count($pool where face more_than @target.bravo)", "as": "tango"}`))},
	})
	expectRefusals(t, map[string]refusal{
		"a die": in(where("1d6"), "procedure[2].let", "holds dice, and only a roll step rolls"),
		"a sum over a place": in(where("sum(mike, quebec)"), "procedure[2].let",
			"holds sum(mike, quebec), and only a derived property's part holds a sum"),
		"a property the ruleset does not declare": in(where("@caster.zulu"), "procedure[2].let",
			`references undeclared property "zulu"`),
		"the target outside a lap": in(where("@target.bravo"), "procedure[2].let",
			"reads @target.bravo outside an each over targets"),
		"a label": in(`[`+rollPool+`, `+letKilo+`, `+labelLima+
			`, {"let": "count($pool where face at_least $lima)", "as": "tango"}]`,
			"procedure[3].let", `reads "lima" as a number, and it holds a label`),
	})
}

// VTT-1395
func TestAProcedureReadsTheDiceOfARollItIsHanded(t *testing.T) {
	hand := `{"call": "quebec", "with": {"thrown": "pool"}, "as": "kilo"}`
	expectRefusals(t, map[string]refusal{
		"a let's name": in(`[{"let": "1", "as": "pool"}, `+hand+`]`, "procedure[1].with.thrown",
			fmt.Sprintf(noDice, "pool")).with(thrownFile, counting("5")),
		"a name no step bound": in(`[`+hand+`]`, "procedure[0].with.thrown",
			`reads "pool", which no earlier step on this path bound`).with(thrownFile, counting("5")),
		"no name": in(`[`+rollPool+`, {"call": "quebec", "with": {"thrown": ""}, "as": "kilo"}]`,
			"procedure[1].with.thrown", mustBeText).with(thrownFile, counting("5")),
		"a name written with its sigil": in(`[`+rollPool+`, {"call": "quebec", "with": {"thrown": "$pool"},
			"as": "kilo"}]`, "procedure[1].with.thrown",
			`hands a roll as "$pool", and a roll is handed by the bare name that holds it`).
			with(thrownFile, counting("5")),
		"a placeholder of a roll": in(`[`+rollPool+`, `+hand+`]`, "steps[0].let",
			`holds {thrown}, which names a roll, and a roll handed in is read as $thrown`).
			with(thrownFile, called("quebec", `{"thrown": "roll"}`,
				`{"let": "count({thrown})", "as": "hits"}`, `, "result": "hits"`)).naming(thrownFile),
		"a step binding the roll's name": in(`[`+rollPool+`, `+hand+`]`,
			"procedure[1].call(quebec).steps[0].as",
			`binds "thrown", which an earlier step on this path bound`).
			with(thrownFile, called("quebec", `{"thrown": "roll"}`,
				`{"let": "1", "as": "thrown"}`, `, "result": "thrown"`)),
		"a reading of the result": in(`[`+rollPool+`, `+hand+`, {"let": "count($kilo)", "as": "tango"}]`,
			"procedure[2].let", fmt.Sprintf(noDice, "kilo")).
			with(thrownFile, called("quebec", `{"thrown": "roll"}`, `{"let": "1", "as": "hits"}`,
				`, "result": "thrown"`)),
	})
	files := map[string]string{
		thrownFile: counting("{floor}"),
		// papa is handed a roll and hands it on.
		papaFile: called("papa", `{"mugs": "roll"}`,
			`{"call": "quebec", "with": {"thrown": "mugs", "floor": "4"}, "as": "landed"},
			{"let": "$landed * 10 + $mugs", "as": "sierra"}`, `, "result": "sierra"`),
		golfFile: golf(`[` + rollPool + `, {"roll": "2d6", "as": "pair"},
			{"call": "quebec", "with": {"thrown": "pool", "floor": "5"}, "as": "kilo"},
			{"call": "quebec", "with": {"thrown": "pair", "floor": "5"}, "as": "lima"},
			{"call": "papa", "with": {"mugs": "pool"}, "as": "mike"},
			{"let": "$kilo * 100 + $lima * 10 + $mike", "as": "tango"}]`),
	}
	files[thrownFile] = strings.Replace(files[thrownFile], `{"thrown": "roll"}`,
		`{"thrown": "roll", "floor": "expr"}`, 1)
	compiled := compiledFixture(t, files)
	r := stepUse(t, []int{6, 2, 5, 3, 5, 5})
	done := performed(t, r, compiled["golf"].Procedure...)
	// pool counts 2 at 5 and 2 at 4, pair counts 2: 2*100 + 2*10 + (2*10 + 16).
	if got := done.compared[len(done.compared)-1].GetTotal(); got != 256 {
		t.Errorf("the caller's let = %d, want 256", got)
	}
	expectLines(t, "the readings of pool", readingsOf(done.rolls[0]), []string{
		"count($thrown where face at_least (5))=2", "count($thrown where face at_least (4))=2"})
	expectLines(t, "the readings of pair", readingsOf(done.rolls[1]), []string{
		"count($thrown where face at_least (5))=2"})
	if _, held := r.dice["thrown"]; held {
		t.Error("the caller holds the dice of thrown, a name of its called procedure")
	}
}

// VTT-1395
func TestAProcedureReadsNoRollOfItsCallersItWasNotHanded(t *testing.T) {
	expectRefused(t, stepUse(t, []int{1, 2, 3}),
		`rules: resolve: ability "mike" let "kilo": rules: expr: $pool holds no dice`,
		roll(t, "2d6", "pool"), roll(t, "1d6", "pair"),
		CallStep{Call: "oscar", With: map[string]string{"thrown": "pair"},
			Steps: []Step{let(t, "count($pool)", "kilo")}})
}

// readingsOf writes each reading of roll as expression=value, with |target
// after it for one made for a target.
func readingsOf(roll *vttv1.AbilityUsed_Roll) []string {
	out := []string{}
	for _, reading := range roll.GetReadings() {
		line := fmt.Sprintf("%s=%d", reading.GetExpression(), reading.GetValue())
		if reading.GetTargetId() != "" {
			line += "|" + reading.GetTargetId()
		}
		out = append(out, line)
	}
	return out
}

// countingRoller counts the times it is asked to roll.
type countingRoller struct {
	lineRoller
	asked int
}

func (c *countingRoller) Roll(n, sides int) ([]int, int) {
	c.asked++
	return c.lineRoller.Roll(n, sides)
}

// VTT-1389
func TestAReadingAnswersFromTheDiceTheRollShowed(t *testing.T) {
	r := stepUse(t, nil)
	roller := &countingRoller{lineRoller: lineRoller{t: t, dice: []int{6, 2, 5, 3}}}
	r.rng = roller
	steps := []Step{roll(t, "4d6 + 2", "pool")}
	cases := []struct {
		src  string
		want int32
	}{
		{"sum($pool)", 16},
		{"count($pool)", 4},
		{"max($pool)", 6},
		{"min($pool)", 2},
		{"count($pool where face at_least 5)", 2},
		{"count($pool where face more_than 5)", 1},
		{"count($pool where face at_most 3)", 2},
		{"count($pool where face less_than 3)", 1},
		{"count($pool where face equal 5)", 1},
		{"sum($pool where rank at_most 3)", 14},
		{"sum($pool where rank more_than count($pool) - 3)", 10},
		{"sum($pool where rank equal 2)", 5},
		{"max($pool where rank more_than 1)", 5},
		{"min($pool where rank less_than 3)", 5},
		{"min(3, count($pool where face at_least 2))", 3},
		{"sum($pool) / count($pool)", 4},
		{"sum($pool where face at_least @caster.alfa)", 14},
		{"$pool", 18},
	}
	for _, c := range cases {
		steps = append(steps, let(t, c.src, "n"+fmt.Sprint(len(steps))))
	}
	done := performed(t, r, steps...)
	for i, c := range cases {
		if got := done.compared[i].GetTotal(); got != c.want {
			t.Errorf("%s = %d, want %d", c.src, got, c.want)
		}
	}
	if roller.asked != 1 {
		t.Errorf("the roller was asked %d times, want once: a reading rolls nothing", roller.asked)
	}
}

// VTT-1389
func TestARollsDiceAreEveryDieItsExpressionRolled(t *testing.T) {
	r := stepUse(t, []int{4, 9, 1})
	done := performed(t, r, roll(t, "2d6 + 1d10", "pool"),
		let(t, "max($pool) * 100 + count($pool) * 10 + min($pool)", "kilo"))
	if got := done.compared[0].GetTotal(); got != 931 {
		t.Errorf("the greatest, the count and the least of 4, 9, 1 = %d, want 931", got)
	}
}

// VTT-1390
func TestDiceThatShowTheSameAreRankedApart(t *testing.T) {
	r := stepUse(t, []int{2, 5, 5})
	cases := []struct {
		src  string
		want int32
	}{
		{"sum($pool where rank equal 1)", 5},
		{"count($pool where rank equal 1)", 1},
		{"sum($pool where rank at_most 2)", 10},
		{"sum($pool where rank equal 3)", 2},
		{"count($pool where rank at_most 3)", 3},
	}
	steps := []Step{roll(t, "3d6", "pool")}
	for _, c := range cases {
		steps = append(steps, let(t, c.src, "n"+fmt.Sprint(len(steps))))
	}
	done := performed(t, r, steps...)
	for i, c := range cases {
		if got := done.compared[i].GetTotal(); got != c.want {
			t.Errorf("%s of 2, 5, 5 = %d, want %d", c.src, got, c.want)
		}
	}
	if got := ranks([]int32{5, 2, 5, 6, 2}); !slices.Equal(got, []int32{2, 4, 3, 1, 5}) {
		t.Errorf("the ranks of 5, 2, 5, 6, 2 = %v, want 2, 4, 3, 1, 5", got)
	}
}

// VTT-1391
func TestAReadingOverNoDiceIsZero(t *testing.T) {
	r := stepUse(t, []int{1, 2})
	done := performed(t, r, roll(t, "2d6", "pool"),
		let(t, "sum($pool where face at_least 5)", "a"),
		let(t, "count($pool where face at_least 5)", "b"),
		let(t, "max($pool where face at_least 5)", "c"),
		let(t, "min($pool where rank more_than 2)", "d"))
	for _, valued := range done.compared {
		if valued.GetTotal() != 0 {
			t.Errorf("%s = %d, want 0", valued.GetExpression(), valued.GetTotal())
		}
	}
	expectRefused(t, stepUse(t, []int{1, 2}),
		`rules: resolve: ability "mike" let "kilo": rules: expr: division by zero`,
		roll(t, "2d6", "pool"), let(t, "sum($pool) / count($pool where face at_least 5)", "kilo"))
}

// VTT-1396
func TestAUseRecordsEachReadingOfItsDice(t *testing.T) {
	r := stepUse(t, []int{6, 2, 5, 3, 4}, "delta", "echo")
	done := performed(t, r,
		roll(t, "4d6", "pool"), roll(t, "1d6", "one"),
		let(t, "count($pool where face at_least 5)", "kilo"),
		change(t, "victor", "0 - max($one)", ScopeCaster),
		EachStep{Each: EachCount, Times: ex(t, "count($pool where face equal 6)"), Ceiling: 4},
		eachTarget(let(t, "count($pool where face more_than @target.alfa + count($one where face at_least $kilo))", "lima")),
	)
	expectLines(t, "the readings of pool", readingsOf(done.rolls[0]), []string{
		"count($pool where face at_least 5)=2",
		"count($pool where face equal 6)=1",
		"count($pool where face more_than @target.alfa + count($one where face at_least $kilo))=3|delta",
		"count($pool where face more_than @target.alfa + count($one where face at_least $kilo))=1|echo",
	})
	expectLines(t, "the readings of one", readingsOf(done.rolls[1]), []string{
		"max($one)=4",
		"count($one where face at_least $kilo)=1|delta",
		"count($one where face at_least $kilo)=1|echo",
	})
	operands := func(reading *vttv1.AbilityUsed_Reading) string {
		var out []string
		for _, o := range reading.GetOperands() {
			out = append(out, fmt.Sprintf("%s:%s=%d", o.GetScope(), o.GetKey(), o.GetValue()))
		}
		return strings.Join(out, " ")
	}
	pool, one := done.rolls[0].GetReadings(), done.rolls[1].GetReadings()
	if got := operands(pool[0]) + operands(pool[1]) + operands(one[0]); got != "" {
		t.Errorf("readings against literals hold the operands %q, want none", got)
	}
	if got, want := operands(pool[3]), "SCOPE_TARGET:alfa=4 SCOPE_UNSPECIFIED:kilo=2"; got != want {
		t.Errorf("the outer reading's operands = %q, want %q", got, want)
	}
	if got, want := operands(one[2]), "SCOPE_UNSPECIFIED:kilo=2"; got != want {
		t.Errorf("the nested reading's operands = %q, want %q", got, want)
	}
	last := done.compared[len(done.compared)-1]
	if got := len(last.GetOperands()); got != 2 {
		t.Errorf("the let's entry of compared holds %d operands, want the 2 its readings read", got)
	}
	if got := len(last.GetReadings()) + len(done.compared[0].GetReadings()); got != 0 {
		t.Errorf("entries of compared hold %d readings, want none: a reading is its roll's", got)
	}
}

// VTT-1396
func TestARehearsedReadingLeavesTheRecordAsItWas(t *testing.T) {
	r := stepUse(t, []int{6, 2, 3})
	r.rehearsing = true
	steps := append([]Step{roll(t, "2d6", "pool")}, labelled(t, "5", "lima")...)
	steps = append(steps, BranchStep{Branch: "lima", Arms: []Arm{
		{Label: "some", Steps: []Step{let(t, "count($pool)", "kilo")}},
		{Label: "none", Steps: []Step{let(t, "min($pool)", "kilo"), roll(t, "1d6", "pool"),
			let(t, "max($pool)", "kilo")}},
	}}, let(t, "sum($pool)", "tango"))
	done := performed(t, r, steps...)
	if len(done.rolls) != 1 {
		t.Fatalf("the use recorded %d rolls, want the one it made", len(done.rolls))
	}
	expectLines(t, "the readings of pool", readingsOf(done.rolls[0]),
		[]string{"count($pool)=2", "sum($pool)=8"})
}

// VTT-1397
func TestAnOutcomeIsStatedFromAReading(t *testing.T) {
	const neither = `reads %q, which neither a roll step nor a let holding a reading bound`
	stated := func(steps string) string {
		return lap(rollPool + `, ` + steps + `, {"bands": [{"up_to": 0, "label": "wide"},
			{"label": "soaked"}], "of": "kilo", "as": "lima"}, {"outcome": "lima", "from": "kilo"}`)
	}
	oscar := func(step string) string {
		return called("oscar", `{"thrown": "roll"}`, step, `, "result": "hits"`)
	}
	handed := `{"call": "oscar", "with": {"thrown": "pool"}, "as": "kilo"}`
	expectCompiles(t, map[string]map[string]string{
		"a reading against a literal": {golfFile: golf(stated(
			`{"let": "count($pool where face at_least 5)", "as": "kilo"}`))},
		"a reading against the target's number": {golfFile: golf(stated(
			`{"let": "count($pool where face more_than @target.bravo)", "as": "kilo"}`))},
		"a reading among other things": {golfFile: golf(stated(
			`{"let": "min(3, count($pool)) + @caster.alfa", "as": "kilo"}`))},
		"a call's result bound from a reading": {golfFile: golf(stated(handed)),
			oscarFile: oscar(`{"let": "count($thrown)", "as": "hits"}`)},
		"a reading in each arm": {golfFile: golf(lap(rollPool + `, {"let": "1", "as": "mike"}, {"compare":
			"mike", "is": "at_least", "against": "10", "then": "yes", "else": "no", "as": "lima"},
			{"branch": "lima", "arms": {"yes": [{"let": "count($pool)", "as": "kilo"}],
			"no": [{"let": "max($pool)", "as": "kilo"}]}}, {"outcome": "lima", "from": "kilo"}`))},
	})
	expectRefusals(t, map[string]refusal{
		"a let holding no reading": in(stated(`{"let": "$pool + 1", "as": "kilo"}`),
			"procedure[0].steps[3].from", fmt.Sprintf(neither, "kilo")),
		"a let of a let of a reading": in(stated(`{"let": "count($pool)", "as": "mike"},
			{"let": "$mike", "as": "kilo"}`), "procedure[0].steps[4].from", fmt.Sprintf(neither, "kilo")),
		"a call's result bound from none": in(stated(handed), "procedure[0].steps[3].from",
			fmt.Sprintf(neither, "kilo")).with(oscarFile, oscar(`{"let": "$thrown", "as": "hits"}`)),
		"a reading in one arm alone": in(lap(rollPool+`, {"let": "1", "as": "mike"}, {"compare":
			"mike", "is": "at_least", "against": "10", "then": "yes", "else": "no", "as": "lima"},
			{"branch": "lima", "arms": {"yes": [{"let": "count($pool)", "as": "kilo"}],
			"no": [{"let": "1", "as": "kilo"}]}}, {"outcome": "lima", "from": "kilo"}`),
			"procedure[0].steps[4].from", fmt.Sprintf(neither, "kilo")),
	})
	compiled := compiledFixture(t, map[string]string{golfFile: golf(stated(
		`{"let": "count($pool where face at_least 5)", "as": "kilo"}`))})
	done := performed(t, stepUse(t, []int{6, 2, 5, 3}, "delta"), compiled["golf"].Procedure...)
	want := &vttv1.AbilityUsed_Outcome{TargetId: "delta", Result: "soaked", Total: 2}
	if len(done.outcomes) != 1 || done.outcomes[0].String() != want.String() {
		t.Errorf("outcomes = %v, want %v alone", done.outcomes, want)
	}
}

// VTT-1395
func TestTheSchemaListsTheKindsOfParameterTheLoaderKnows(t *testing.T) {
	data, err := fs.ReadFile(Schemas, "schema/procedure.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Params struct {
				AdditionalProperties struct {
					Enum []string `json:"enum"`
				} `json:"additionalProperties"`
			} `json:"params"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	if got := schema.Properties.Params.AdditionalProperties.Enum; !slices.Equal(got, paramKinds) {
		t.Errorf("the schema lists the kinds %q, the loader knows %q", got, paramKinds)
	}
}
