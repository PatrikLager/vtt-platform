package rules_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qaiqJudge is qfxJudge with each allOf of the step schema written as one.
func qaiqJudge(t *testing.T, schema string, doc qfxObj) string {
	t.Helper()
	const steps = "procedure.schema.json"
	j := &qfxJudgement{t: t, files: map[string]any{}}
	j.files[steps] = qaiqMerged(t, j.file(steps))
	file := schema + ".schema.json"
	return j.judge(file, j.file(file), qaiqPlain(doc), "$")
}

func qaiqMerged(t *testing.T, v any) any {
	t.Helper()
	switch v := v.(type) {
	case []any:
		for i := range v {
			v[i] = qaiqMerged(t, v[i])
		}
	case map[string]any:
		if all, ok := v["allOf"].([]any); ok {
			delete(v, "allOf")
			for _, part := range all {
				for key, value := range part.(map[string]any) {
					if v[key] != nil {
						t.Fatalf("an allOf holds %q twice", key)
					}
					v[key] = value
				}
			}
		}
		for key := range v {
			v[key] = qaiqMerged(t, v[key])
		}
	}
	return v
}

// qaiqPlain is v with each whole number as encoding/json reads it.
func qaiqPlain(v any) any {
	switch v := v.(type) {
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = qaiqPlain(v[i])
		}
		return out
	case qfxObj:
		out := map[string]any{}
		for key := range v {
			out[key] = qaiqPlain(v[key])
		}
		return out
	case int:
		return float64(v)
	}
	return v
}

type qaiqRefusal struct {
	ability    qfxObj
	procedures map[string]qfxObj
	field      string
	// shape is whether the ability's schema alone can tell the refusal.
	shape bool
}

// qaiqStated is ability stating noticed as v, or not at all for nil.
func qaiqStated(ability qfxObj, v any) qfxObj {
	if v == nil {
		return qfxWithout(ability, "noticed")
	}
	return qfxWith(ability, "noticed", v)
}

func qaiqProcedure(id string, result string, steps ...any) qfxObj {
	p := qfxObj{"id": id, "params": qfxObj{}, "steps": steps}
	if result != "" {
		p["result"] = result
	}
	return p
}

func qaiqCall(id, as string) qfxObj {
	return qfxObj{"call": id, "with": qfxObj{}, "as": as}
}

func qaiqFieldRefusals() map[string]qaiqRefusal {
	own := qaiqAsk("caster", "caster", "got", []any{"mike"}, "golf")
	theirs := qaiqAsk("caster", "target", "got", []any{"mike"})
	with := func(field string, value any) qfxObj {
		return qaiqAbility(false, qfxEach(qfxWith(own, field, value)))
	}
	without := func(field string) qfxObj {
		return qaiqAbility(false, qfxEach(qfxWithout(own, field)))
	}
	cases := map[string]qaiqRefusal{
		"no ask": {without("ask"), nil, "ask", true}, "no question": {without("question"), nil, "question", true},
		"no sheet": {without("sheet"), nil, "sheet", true}, "no places": {without("places"), nil, "places", true},
		"no as":                 {without("as"), nil, "as", true},
		"ask of nobody":         {with("ask", "others"), nil, "ask", true},
		"an empty ask":          {with("ask", ""), nil, "ask", true},
		"an empty question":     {with("question", ""), nil, "question", true},
		"the dm's sheet":        {with("sheet", "dm"), nil, "sheet", true},
		"an empty sheet":        {with("sheet", ""), nil, "sheet", true},
		"places of none":        {with("places", []any{}), nil, "places", true},
		"a place twice":         {with("places", []any{"mike", "echo", "mike"}), nil, "places", true},
		"a place that is none":  {with("places", []any{"mike", "nowhere"}), nil, "places", false},
		"an empty place":        {with("places", []any{"mike", ""}), nil, "places", true},
		"a place of abilities":  {with("places", []any{"mike", "lima"}), nil, "places", false},
		"one place, no list":    {with("places", "mike"), nil, "places", true},
		"forms of none":         {with("forms", []any{}), nil, "forms", true},
		"a form twice":          {with("forms", []any{"golf", "golf"}), nil, "forms", true},
		"a form that is none":   {with("forms", []any{"golf", "nothing"}), nil, "forms", false},
		"an empty form":         {with("forms", []any{"golf", ""}), nil, "forms", true},
		"a form of other place": {with("forms", []any{"golf", "hotel"}), nil, "forms", false},
		"one form, no list":     {with("forms", "golf"), nil, "forms", true},
		"bound as used":         {with("as", "used"), nil, "as", true},
		"bound as no name":      {with("as", "got it"), nil, "as", true},
		"bound as nothing":      {with("as", ""), nil, "as", true},
		"another kind of input": {with("input", "items"), nil, "input", true},
		"the target's sheet in no lap": {
			qaiqStated(qaiqAbility(false, theirs), false), nil, "sheet", false,
		},
		"the target's sheet in a count": {
			qaiqAbility(false, qfxObj{"each": "count", "times": "1", "ceiling": 1, "steps": []any{theirs}}),
			nil, "sheet", false,
		},
		"the target asked in no lap": {qaiqAbility(false, qfxWith(own, "ask", "target")), nil, "ask", false},
	}
	fields := qfxObj{
		"options": []any{qfxObj{"label": "a", "name": "A"}}, "budget": "1", "at_least": "0",
		"at_most": "1", "none": "a", "range": 3, "among": "any", "aim_at": []any{"enemy"},
		"item": "used", "place": "mike", "form": "golf", "on": "caster", "nothing": 1,
	}
	for kind, step := range map[string]qfxObj{
		"a number": qaiqNumber("n"), "a target": qaiqTarget("n", "any"),
		"a text":   {"input": "text", "ask": "caster", "question": "What?", "as": "n"},
		"one":      qaiqWay(nil)[0].(qfxObj),
		"a ruling": qfxWith(qfxWith(qaiqWay(nil)[0].(qfxObj), "input", "ruling"), "ask", "dm"),
		"several":  {"input": "several", "ask": "caster", "question": "Q?", "budget": "1", "options": []any{qfxObj{"as": "n", "name": "N", "cost": "1"}}},
	} {
		for field, value := range map[string]any{
			"sheet": "caster", "places": []any{"mike"}, "forms": []any{"golf"},
		} {
			cases[kind+" holding "+field] = qaiqRefusal{
				qaiqAbility(false, qfxWith(step, field, value)), nil, field, true,
			}
		}
	}
	for field, value := range fields {
		cases["a field "+field] = qaiqRefusal{with(field, value), nil, field, true}
	}
	return cases
}

func qaiqReadRefusals() map[string]qaiqRefusal {
	own := qaiqAsk("caster", "caster", "got", []any{"mike"})
	wide := qaiqAsk("caster", "caster", "got", []any{"echo", "mike"})
	after := func(steps ...any) qfxObj {
		return qaiqThrough(false, qfxEach(append([]any{own}, steps...)...))
	}
	loose := func(steps ...any) qfxObj {
		return qaiqThrough(false, qfxEach(append([]any{wide}, steps...)...))
	}
	lap := func(step qfxObj) qfxObj {
		return qfxObj{"input": "one", "ask": "caster", "question": "Q?", "as": "w", "options": []any{step}}
	}
	cases := map[string]qaiqRefusal{
		"read as a number in a let":     {after(qfxLet("$got", "n")), nil, "let", false},
		"read as a number in a by":      {after(qfxPep("caster", "$got")), nil, "by", false},
		"read as a number in a roll":    {after(qfxObj{"roll": "1d6 + $got", "as": "n"}), nil, "roll", false},
		"read as the tally added":       {after(qfxAdd("whiskey", "echo", "", "$got", "caster")), nil, "tally", false},
		"read as a reading's dice":      {after(qfxLet("sum($got)", "n")), nil, "let", false},
		"read as how many laps":         {after(qfxObj{"each": "count", "times": "$got", "ceiling": 1, "steps": []any{qfxLet("1", "n")}}), nil, "times", false},
		"compared":                      {after(qfxObj{"compare": "got", "is": "equal", "against": "1", "then": "a", "else": "b", "as": "how"}), nil, "compare", false},
		"sorted into bands":             {after(qfxObj{"bands": []any{qfxObj{"label": "a"}}, "of": "got", "as": "how"}), nil, "of", false},
		"branched on":                   {after(qfxObj{"branch": "got", "arms": qfxObj{"a": []any{}}}), nil, "branch", false},
		"stated as an outcome":          {after(qfxObj{"roll": "1d6", "as": "n"}, qfxObj{"outcome": "got", "from": "n"}), nil, "outcome", false},
		"a target chosen from it":       {after(qaiqChosen("got", qfxPep("target", "1"))), nil, "from", false},
		"an option offered by it":       {after(lap(qfxObj{"label": "a", "name": "A", "if": qfxObj{"value": "$got", "is": "equal", "against": "1"}})), nil, "value", false},
		"a place one of them lies not":  {loose(qaiqOn("got", qfxObj{"place": "mike", "state": "up"})), nil, "place", false},
		"moved where one may not lie":   {loose(qaiqTo("got", "target", "kilo", "in")), nil, "place", false},
		"a tally one of them has not":   {loose(qaiqBy("got", "1")), nil, "by", false},
		"a state none of them may have": {after(qaiqOn("got", qfxObj{"state": "in"})), nil, "state", false},
		"a state its place names not":   {after(qaiqTo("got", "caster", "mike", "far")), nil, "state", false},
		"no state where one is named":   {after(qaiqTo("got", "caster", "mike", "")), nil, "state", false},
		"no such name":                  {after(qaiqDrop("other")), nil, "item", false},
		"out of its lap": {
			qaiqAbility(false, qfxEach(own), qaiqDrop("got")), nil, "item", false,
		},
		"bound in one arm alone": {
			qaiqAbility(false, append(qaiqWay(qfxObj{"left": []any{own}, "right": []any{}}),
				qaiqDrop("got"))...), nil, "item", false,
		},
		"bound in each arm, one with no tally": {
			qaiqAbility(false, append(qaiqWay(qfxObj{"left": []any{own}, "right": []any{wide}}),
				qaiqBy("got", "1"))...), nil, "by", false,
		},
		"bound in each arm, one a number": {
			qaiqAbility(false, append(qaiqWay(qfxObj{"left": []any{own}, "right": []any{qfxLet("1", "got")}}),
				qaiqDrop("got"))...), nil, "item", false,
		},
		"used where no item is used": {
			qaiqAbility(false, own, qfxDrop()), nil, "item", false,
		},
		"a procedure's item read as a number": {
			qaiqThrough(false, qaiqCall("papa", "got"), qfxLet("$got", "n")),
			map[string]qfxObj{"papa": qaiqProcedure("papa", "got", own)}, "let", false,
		},
		"a procedure's item where one lies not": {
			qaiqThrough(false, qaiqCall("papa", "got"), qaiqOn("got", qfxObj{"place": "mike", "state": "up"})),
			map[string]qfxObj{"papa": qaiqProcedure("papa", "got", wide)}, "place", false,
		},
		"a procedure's number as an item": {
			qaiqThrough(false, qaiqCall("papa", "got"), qaiqDrop("got")),
			map[string]qfxObj{"papa": qaiqProcedure("papa", "got", qfxLet("1", "got"))}, "item", false,
		},
	}
	for name, bind := range map[string]qfxObj{
		"a number let": qfxLet("1", "n"), "a number rolled": {"roll": "1d6", "as": "n"},
		"a number given": qaiqNumber("n"), "a target": qaiqTarget("n", "any"),
		"a text":   {"input": "text", "ask": "caster", "question": "What?", "as": "n"},
		"a label":  {"input": "one", "ask": "caster", "question": "Q?", "as": "n", "options": []any{qfxObj{"label": "a", "name": "A"}}},
		"a mark":   {"input": "several", "ask": "caster", "question": "Q?", "budget": "1", "options": []any{qfxObj{"as": "n", "name": "N", "cost": "1"}}},
		"a ruling": {"input": "ruling", "ask": "dm", "question": "Q?", "as": "n", "options": []any{qfxObj{"label": "a", "name": "A"}}},
	} {
		for effect, step := range map[string]qfxObj{
			"changed": qaiqOn("n", qfxObj{"state": "up"}), "moved": qaiqTo("n", "caster", "echo", ""),
			"removed": qaiqDrop("n"),
		} {
			cases[name+" "+effect+" as an item"] = qaiqRefusal{
				qaiqThrough(false, bind, step), nil, "item", false,
			}
		}
	}
	return cases
}

func qaiqNoticedRefusals() map[string]qaiqRefusal {
	theirs := func(ask string) qfxObj { return qaiqAsk(ask, "target", "got", []any{"mike"}) }
	own := qaiqAsk("target", "caster", "mine", []any{"mike"})
	quiet := qaiqAbility(false, qfxEach(theirs("target"), own))
	nested := map[string]qfxObj{
		"papa":   qaiqProcedure("papa", "got", theirs("dm")),
		"quebec": qaiqProcedure("quebec", "one", qaiqCall("papa", "one")),
		"romeo": qaiqProcedure("romeo", "", append(qaiqWay(qfxObj{
			"left": []any{qaiqCall("quebec", "two")}, "right": []any{},
		}), qfxLet("1", "n"))...),
	}
	deep := qaiqAbility(false, qfxEach(qfxObj{"call": "romeo", "with": qfxObj{}}))
	calm := map[string]qfxObj{"papa": qaiqProcedure("papa", "got", theirs("target"))}
	calmly := qaiqAbility(false, qfxEach(qaiqCall("papa", "got")))
	return map[string]qaiqRefusal{
		"the caster takes":   {qaiqStated(qaiqAbility(true, qfxEach(theirs("caster"))), nil), nil, "noticed", false},
		"the dm takes":       {qaiqStated(qaiqAbility(true, qfxEach(theirs("dm"))), nil), nil, "noticed", false},
		"taken of a chosen":  {qaiqStated(qaiqAbility(true, qaiqTarget("who", "any"), qaiqChosen("who", theirs("caster"))), nil), nil, "noticed", false},
		"taken in an arm":    {qaiqStated(qaiqAbility(true, qfxEach(qaiqWay(qfxObj{"left": []any{theirs("dm")}, "right": []any{}})...)), nil), nil, "noticed", false},
		"taken beside":       {qaiqStated(qaiqAbility(true, qfxEach(theirs("target")), qfxEach(qaiqAsk("dm", "target", "b", []any{"mike"}))), nil), nil, "noticed", false},
		"taken deep":         {qaiqStated(deep, nil), nested, "noticed", false},
		"nobody, true":       {qaiqStated(quiet, true), nil, "noticed", false},
		"nobody, false":      {qaiqStated(quiet, false), nil, "noticed", false},
		"no question, false": {qaiqStated(qaiqAbility(false, qfxLet("1", "n")), false), nil, "noticed", false},
		"another input, true": {
			qaiqStated(qaiqAbility(false, qaiqNumber("n")), true), nil, "noticed", false,
		},
		"nobody in a call": {qaiqStated(calmly, false), calm, "noticed", false},
		"noticed in words": {qaiqStated(qaiqAbility(true, qfxEach(theirs("dm"))), "false"), nil, "noticed", true},
		"noticed a number": {qaiqStated(qaiqAbility(true, qfxEach(theirs("dm"))), 0), nil, "noticed", true},
	}
}

// VTT-1503 VTT-1510
func TestQAItemQuestionLoadRefusesNamingTheFileAndTheField(t *testing.T) {
	for _, table := range []map[string]qaiqRefusal{
		qaiqFieldRefusals(), qaiqReadRefusals(), qaiqNoticedRefusals(),
	} {
		for name, c := range table {
			t.Run(name, func(t *testing.T) {
				if got := qaiqJudge(t, "ability", c.ability) != ""; got != c.shape {
					t.Errorf("the schema refuses it: %v, want %v", got, c.shape)
				}
				_, err := rules.Load(qfxWriteRuleset(t, qaiqFiles(c.ability, c.procedures)))
				if err == nil {
					t.Fatalf("it loads, want it refused for %q", c.field)
				}
				if !strings.Contains(err.Error(), filepath.Join("abilities", "tango.json")) {
					t.Errorf("refused as %q, which names no file", err)
				}
				words := strings.ReplaceAll(err.Error(), "tango.json", "")
				if !regexp.MustCompile(`["."]` + c.field + `\b`).MatchString(words) {
					t.Errorf("refused as %q, which does not name %q", err, c.field)
				}
			})
		}
	}
}

// VTT-1503 VTT-1510
func TestQAItemQuestionTheSchemasAdmitWhatTheLoaderAdmits(t *testing.T) {
	theirs := func(ask string) qfxObj { return qaiqAsk(ask, "target", "got", []any{"mike"}) }
	wide := qaiqAsk("dm", "caster", "got", []any{"echo", "zulu", "mike"})
	bag := qaiqAsk("caster", "caster", "got", []any{"echo", "mike", "kilo"}, "golf")
	nested := map[string]qfxObj{
		"papa":   qaiqProcedure("papa", "got", theirs("dm")),
		"quebec": qaiqProcedure("quebec", "one", qaiqCall("papa", "one")),
	}
	deep := qaiqAbility(false, qfxEach(qaiqCall("quebec", "two"), qaiqDrop("two")))
	for name, c := range map[string]struct {
		ability    qfxObj
		procedures map[string]qfxObj
	}{
		"its own sheet":              {qaiqAbility(false, wide), nil},
		"its own sheet, used":        {qaiqThrough(false, wide, qfxDrop(), qaiqDrop("got")), nil},
		"every form fits":            {qaiqAbility(false, wide, qaiqOn("got", qfxObj{"place": "zulu"})), nil},
		"a state one of them has":    {qaiqAbility(false, wide, qaiqOn("got", qfxObj{"state": "in"})), nil},
		"forms bound a tally":        {qaiqAbility(false, bag, qaiqBy("got", "1")), nil},
		"forms bound a place":        {qaiqAbility(false, bag, qaiqOn("got", qfxObj{"place": "mike", "state": "up"})), nil},
		"its target's, noticed":      {qaiqAbility(true, qfxEach(theirs("caster"))), nil},
		"its target's, not noticed":  {qaiqAbility(false, qfxEach(theirs("dm"))), nil},
		"its target's own choice":    {qaiqAbility(false, qfxEach(theirs("target"))), nil},
		"a chosen target's":          {qaiqAbility(false, qaiqTarget("who", "any"), qaiqChosen("who", theirs("caster"))), nil},
		"called at depth, true":      {qaiqStated(deep, true), nested},
		"called at depth, false":     {qaiqStated(deep, false), nested},
		"a count in a lap of target": {qaiqAbility(true, qfxEach(qfxObj{"each": "count", "times": "1", "ceiling": 1, "steps": []any{theirs("dm")}})), nil},
	} {
		t.Run(name, func(t *testing.T) {
			files := qaiqFiles(c.ability, c.procedures)
			rs, err := rules.Load(qfxWriteRuleset(t, files))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if why := qaiqJudge(t, "ability", c.ability); why != "" {
				t.Errorf("the schema refuses it: %s", why)
			}
			for id, p := range c.procedures {
				if why := qaiqJudge(t, "procedure", p); why != "" {
					t.Errorf("the schema refuses %s: %s", id, why)
				}
			}
			stated, _ := c.ability["noticed"].(bool)
			got := rs.Compiled["tango"].Noticed
			if (got != nil) != (c.ability["noticed"] != nil) || got != nil && *got != stated {
				t.Errorf("noticed is compiled as %v of %v", got, c.ability["noticed"])
			}
		})
	}
}
