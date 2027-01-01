package rules

import (
	"fmt"
	"strings"
	"testing"
)

const (
	askOne = `{"input": "one", "ask": "caster", "question": "What follows?",
		"options": [{"label": "down", "name": "Knock down"}, {"label": "off", "name": "Push off",
			"if": {"value": "#caster.victor", "is": "at_least", "against": "2"}}], "as": "lima"}`
	askSeveral = `{"input": "several", "ask": "caster", "question": "Spend.", "budget": "3",
		"options": [{"as": "push", "name": "Push", "cost": "1"},
			{"as": "daze", "name": "Daze", "cost": "@caster.alfa"}]}`
	askNumber = `{"input": "number", "ask": "caster", "question": "How much?",
		"at_least": "0", "at_most": "#caster.victor", "none": 0, "as": "spent"}`
	askTarget = `{"input": "target", "ask": "caster", "question": "Who is next?",
		"range": 1, "among": "others", "as": "second"}`
	askRuling = `{"input": "ruling", "ask": "dm", "question": "Is there cover?",
		"options": [{"label": "cover", "name": "Yes"}, {"label": "open", "name": "No"}], "as": "lima"}`
	askText = `{"input": "text", "ask": "caster", "question": "What is said?", "as": "said"}`
)

// VTT-1440
func TestAnInputOfEachKindLoads(t *testing.T) {
	compiled := compiledFixture(t, map[string]string{golfFile: golf(`[` + strings.Join([]string{
		askNumber, askTarget, askText, askSeveral,
		`{"branch": "push", "arms": {"chosen": [], "left": []}}`,
		`{"each": "chosen", "from": "second", "steps": [` + strings.Replace(askOne, `"caster"`, `"target"`, 1) + `]}`,
		strings.Replace(askRuling, `"as": "lima"`, `"as": "shelter"`, 1),
		`{"branch": "shelter", "arms": {"cover": [], "open": []}}`,
		`{"let": "$spent", "as": "kilo"}`,
	}, ",") + `]`)})["golf"].Procedure
	number := compiled[0].(InputStep)
	if number.Input != InputNumber || number.Ask != "caster" || number.Question != "How much?" || number.As != "spent" ||
		number.AtLeast.String() != "0" || number.AtMost.String() != "#caster.victor" || *number.NoneNumber != 0 {
		t.Errorf("number = %+v", number)
	}
	target := compiled[1].(InputStep)
	if target.Range != 1 || target.RangeFrom != "" || target.Among != "others" || target.AimAt != nil {
		t.Errorf("target = %+v", target)
	}
	several := compiled[3].(InputStep)
	if several.Budget.String() != "3" || len(several.Options) != 2 || several.Options[1].Label != "daze" ||
		several.Options[1].Name != "Daze" || several.Options[1].Cost.String() != "@caster.alfa" {
		t.Errorf("several = %+v", several)
	}
	each := compiled[5].(EachStep)
	if each.Each != EachChosen || each.From != "second" {
		t.Errorf("each = %+v", each)
	}
	one := each.Steps[0].(InputStep)
	if one.Ask != "target" || one.Options[0].If != nil || one.Options[1].If.Is != AtLeast ||
		one.Options[1].If.Value.String() != "#caster.victor" || one.Options[1].If.Against.String() != "2" {
		t.Errorf("one = %+v", one)
	}
}

// VTT-1440
func TestAnInputMayReadItsItemAndAParameter(t *testing.T) {
	compiledFixture(t, map[string]string{
		oscarFile: called("oscar", `{"cap": "expr"}`, strings.Replace(askNumber, `"#caster.victor"`, `"{cap}"`, 1),
			`, "result": "spent"`),
		golfFile: `{"id": "golf", "name": "Golf", "usage": "at_will", "item": {"place": "mike", "form": "zulu"},
			"targeting": {"range": 1, "max_targets": 1}, "procedure": [
			{"call": "oscar", "with": {"cap": "@item.quebec"}, "as": "kilo"}, {"let": "$kilo", "as": "more"},
			` + strings.Replace(askTarget, `"range": 1`, `"range": "@item.reach"`, 1) + `]}`,
	})
}

// VTT-1440
func TestAnInputTheFormDoesNotHoldIsRefused(t *testing.T) {
	swap := func(step, old, written string) string {
		if !strings.Contains(step, old) {
			t.Fatalf("%s holds no %s", step, old)
		}
		return strings.Replace(step, old, written, 1)
	}
	const at, set, text = "procedure[0]", "must be set", "must be a non-empty string"
	cases := map[string]refusal{}
	refuse := func(name, step, field, words string) { cases[name] = in(`[`+step+`]`, at+field, words) }
	refuse("another kind", swap(askOne, `"one"`, `"order"`), ".input",
		`unknown input "order": must be one of one, several, number, target, ruling, text`)
	refuse("no one asked", swap(askOne, `"ask": "caster", `, ``), ".ask", set)
	refuse("another asked", swap(askOne, `"caster"`, `"table"`), ".ask", `must be "caster", "target" or "dm"`)
	refuse("the target outside a lap", swap(askOne, `"caster"`, `"target"`), ".ask", "asks the target outside an each over targets")
	refuse("no question", swap(askOne, `"question": "What follows?",`, ``), ".question", set)
	refuse("an empty question", swap(askOne, `"What follows?"`, `""`), ".question", text)
	refuse("a question over the bound", swap(askOne, `What follows?`, strings.Repeat("x", 257)), ".question", "must be at most 256 bytes, got 257")
	refuse("a placeholder in the question", swap(askOne, `What follows?`, `{kilo}`), ".question",
		"holds a {placeholder}, and words the table reads are written as they are")
	refuse("no options", swap(askRuling, `"options"`, `"choices"`), ".choices", `is not a field of input "ruling"`)
	refuse("an empty menu", `{"input": "one", "ask": "dm", "question": "q", "options": [], "as": "lima"}`, ".options", "must not be empty")
	refuse("a menu of no list", `{"input": "one", "ask": "dm", "question": "q", "options": {}, "as": "lima"}`, ".options", "must be a list of options")
	refuse("an as over the id bound", swap(askSeveral, `"as": "push"`, `"as": "`+strings.Repeat("p", maxIDBytes+1)+`"`), ".options[0].as",
		fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, maxIDBytes+1))
	refuse("an option of no object", swap(askRuling, `{"label": "cover", "name": "Yes"}`, `"cover"`), ".options[0]", "must be an object holding one option")
	refuse("an option with no name", swap(askRuling, `, "name": "Yes"`, ``), ".options[0].name", set)
	refuse("a name over the bound", swap(askRuling, `"Yes"`, `"`+strings.Repeat("x", 257)+`"`), ".options[0].name", "must be at most 256 bytes, got 257")
	refuse("a reserved label", swap(askRuling, `"cover"`, `"usage"`), ".options[0].label",
		`"usage" is reserved (it is the reason of a use's cost) and cannot be a label`)
	refuse("a field twice", swap(askRuling, `"name": "Yes"`, `"name": "Yes", "name": "Yes"`), ".options[0].name", "is written twice: an option holds a field once")
	refuse("another field", swap(askRuling, `"name": "Yes"`, `"name": "Yes", "cost": "1"`), ".options[0].cost", "is not a field of an option")
	refuse("a label twice", swap(askRuling, `"open"`, `"cover"`), ".options[1]", `is written twice: "cover" is one option`)
	refuse("an if of a string", swap(askOne, `"if": {"value": "#caster.victor", "is": "at_least", "against": "2"}`, `"if": "1"`),
		".options[1].if", "must be an object holding one comparison")
	refuse("an if with no side", swap(askOne, `, "against": "2"`, ``), ".options[1].if.against", set)
	refuse("an if of another word", swap(askOne, `"at_least"`, `"near"`), ".options[1].if.is",
		`unknown comparison "near": must be one of at_least, more_than, at_most, less_than, equal`)
	refuse("a die in an if", swap(askOne, `"against": "2"`, `"against": "1d6"`), ".options[1].if.against", "holds dice, and only a roll step rolls")
	refuse("a die in the value of an if", swap(askOne, `"#caster.victor"`, `"1d6"`), ".options[1].if.value", "holds dice, and only a roll step rolls")
	refuse("none beside an option always offered", swap(askOne, `"as": "lima"`, `"none": "no", "as": "lima"`), ".none",
		"must not be set: an option with no if is always offered")
	refuse("no none when each has an if", swap(askOne, `{"label": "down", "name": "Knock down"}, `, ``), ".none",
		"must be set: every option has an if, and it is the label bound when none is offered")
	refuse("a die in a cost", swap(askSeveral, `"cost": "1"`, `"cost": "1d4"`), ".options[0].cost", "holds dice, and only a roll step rolls")
	refuse("no budget", swap(askSeveral, `"budget": "3",`, ``), ".budget", set)
	refuse("a die in a budget", swap(askSeveral, `"budget": "3"`, `"budget": "1d4"`), ".budget", "holds dice, and only a roll step rolls")
	refuse("a name that is none", swap(askSeveral, `"push"`, `"push it"`), ".options[0].as",
		`"push it" is not a name: a name matches ^[A-Za-z_][A-Za-z0-9_]*$`)
	refuse("a number with no none", swap(askNumber, `"none": 0, `, ``), ".none", "must be set: the range can be empty, and it is the number bound then")
	refuse("a none of words", swap(askNumber, `"none": 0`, `"none": "0"`), ".none", "must be a whole number written in the file")
	refuse("a none of null", swap(askNumber, `"none": 0`, `"none": null`), ".none", "must be a whole number written in the file")
	refuse("a none for a written range", swap(askNumber, `"#caster.victor"`, `"4"`), ".none", "must not be set: the range is written and never empty")
	refuse("a written range that is empty", swap(swap(askNumber, `"none": 0, `, ``), `"#caster.victor"`, `"0 - 1"`), ".at_most", "must be at least at_least")
	refuse("a target with no range", swap(askTarget, `"range": 1, `, ``), ".range", set)
	refuse("a range below none", swap(askTarget, `"range": 1`, `"range": -1`), ".range", "must not be negative")
	refuse("a range in words", swap(askTarget, `"range": 1`, `"range": "far"`), ".range", reachWords)
	refuse("among another", swap(askTarget, `"others"`, `"friends"`), ".among", `must be "others" or "any"`)
	refuse("teams with no rule", swap(askTarget, `"range": 1`, `"range": 1, "aim_at": ["enemy"]`), ".aim_at",
		`must not be set: the ruleset's manifest does not say "aim_by_team": true`)
	refuse("teams that are no list", swap(askTarget, `"range": 1`, `"range": 1, "aim_at": "enemy"`), ".aim_at",
		`must be a list of "own_team", "allied", "neutral", "enemy"`)
	refuse("a ruling of a player's", swap(askRuling, `"dm"`, `"caster"`), ".ask", `must be "dm": a ruling is the DM's`)
	refuse("options beside text", swap(askText, `"as"`, `"options": [], "as"`), ".options", `is not a field of input "text"`)
	cases["text read as a number"] = in(`[`+askText+`, {"let": "$said", "as": "kilo"}]`, "procedure[1].let",
		`reads "said" as a number, and it holds typed text, which no step reads`)
	cases["text read as a label"] = in(`[`+askText+`, {"branch": "said", "arms": {}}]`, "procedure[1].branch",
		`reads "said" as a label, and it holds typed text, which no step reads`)
	cases["a target read as a label"] = in(`[`+askTarget+`, {"branch": "second", "arms": {}}]`, "procedure[1].branch",
		`reads "second" as a label, and it holds a chosen target`)
	cases["a lap over a label"] = in(`[`+askRuling+`, {"each": "chosen", "from": "lima", "steps": [`+letKilo+`]}]`, "procedure[1].from",
		`reads "lima" as a chosen target, and it holds a label`)
	cases["a lap over nothing"] = in(`[{"each": "chosen", "steps": [`+letKilo+`]}]`, "procedure[0].from", set)
	cases["a number chosen is not rolled"] = in(`[{"each": "target", "steps": [`+askNumber+`, `+askRuling+`, {"outcome": "lima", "from": "spent"}]}]`,
		"procedure[0].steps[2].from", `reads "spent", which neither a roll step nor a let holding a reading bound`)
	cases["text handed back"] = in(`[{"call": "oscar", "with": {}, "as": "kilo"}]`, "procedure[0].call(oscar).result",
		`result "said" holds typed text, which no step reads`).with(oscarFile, called("oscar", `{}`, askText, `, "result": "said"`))
	cases["a placeholder no parameter declares"] = in(`[`+letKilo+`]`, "steps[0].options[1].cost", "placeholder {more} does not name a declared param").
		with(oscarFile, called("oscar", `{}`, swap(askSeveral, `"@caster.alfa"`, `"{more}"`), "")).naming(oscarFile)
	cases["a placeholder no parameter declares in an if"] = in(`[`+letKilo+`]`, "steps[0].options[1].if.against", "placeholder {more} does not name a declared param").
		with(oscarFile, called("oscar", `{}`, swap(askOne, `"against": "2"`, `"against": "{more}"`), "")).naming(oscarFile)
	expectRefusals(t, cases)
}

// VTT-1440
func TestAnInputsTargetNamesItsTeamsWhenAimIsByTeam(t *testing.T) {
	rs := procedureRuleset()
	rs.AimByTeam = true
	ability := func(step string) string {
		return strings.Replace(golf(`[`+step+`]`), `"usage"`, `"aim_at": ["enemy"], "usage"`, 1)
	}
	dir := writeFixture(t, map[string]string{golfFile: ability(askTarget)})
	_, _, _, err := compileProcedures(dir, rs)
	if err == nil || !strings.Contains(err.Error(), `field "procedure[0].aim_at": must name at least one of`) {
		t.Errorf("a target of no team = %v", err)
	}
	teams := strings.Replace(askTarget, `"range": 1`, `"range": 1, "aim_at": ["enemy", "own_team"]`, 1)
	compiled, _, _, err := compileProcedures(writeFixture(t, map[string]string{golfFile: ability(teams)}), rs)
	if err != nil {
		t.Fatal(err)
	}
	if got := compiled["golf"].Procedure[0].(InputStep).AimAt; len(got) != 2 || got[0] != OwnTeam || got[1] != Enemy {
		t.Errorf("aim_at = %v", got)
	}
}
