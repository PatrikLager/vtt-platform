package rules_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qfxWithout is step with the named fields left out.
func qfxWithout(step qfxObj, fields ...string) qfxObj {
	out := maps.Clone(step)
	for _, f := range fields {
		delete(out, f)
	}
	return out
}

func qfxWith(step qfxObj, field string, value any) qfxObj {
	out := maps.Clone(step)
	out[field] = value
	return out
}

func qfxOn(ability qfxObj, place, form string) qfxObj {
	return qfxWith(ability, "item", qfxObj{"place": place, "form": form})
}

func qfxUsage(usage any) qfxObj {
	return qfxWith(qfxItemAbility(qfxLet("1", "n")), "usage", usage)
}

type qfxRefusal struct {
	ability qfxObj
	field   string
	// shape is whether the schema alone can tell the refusal.
	shape bool
}

func qfxRefusals() map[string]qfxRefusal {
	one := qfxItemAbility
	hotel := func(steps ...any) qfxObj { return qfxOn(one(steps...), "kilo", "hotel") }
	itemless := func(steps ...any) qfxObj { return qfxWithout(one(steps...), "item") }
	change := qfxChange(qfxObj{"place": "victor", "state": "up", "by": "1"})
	move := qfxMove("caster", "victor", "up")
	add := qfxAdd("whiskey", "victor", "up", "1", "caster")
	cases := map[string]qfxRefusal{
		"#item of an entry's key":      {one(qfxLet("#item.mass", "n")), "let", false},
		"#item of no such key":         {one(qfxLet("#item.Charge", "n")), "let", false},
		"^item.tally":                  {one(qfxLet("^item.tally", "n")), "let", false},
		"@item.tally":                  {one(qfxLet("@item.tally", "n")), "let", false},
		"#item.tally with no item":     {itemless(qfxLet("#item.tally", "n")), "let", false},
		"#item.tally of no tally":      {hotel(qfxLet("#item.tally", "n")), "let", false},
		"a by reading #item of a key":  {one(qfxPep("caster", "#item.mass")), "by", false},
		"a tally reading #item of one": {one(qfxWith(add, "tally", "#item.mass")), "tally", false},
		"a roll reading it, no tally":  {hotel(qfxObj{"roll": "1d6 + #item.tally", "as": "n"}), "roll", false},

		"a cost with no item":      {qfxWithout(qfxUsage(qfxObj{"tally": qfxObj{"cost": 1}}), "item"), "usage", false},
		"a cost of no tally":       {qfxOn(qfxUsage(qfxObj{"tally": qfxObj{"cost": 1}}), "kilo", "hotel"), "usage", false},
		"a cost of nothing":        {qfxUsage(qfxObj{"tally": qfxObj{"cost": 0}}), "cost", true},
		"a cost below nothing":     {qfxUsage(qfxObj{"tally": qfxObj{"cost": -1}}), "cost", true},
		"a cost in part":           {qfxUsage(qfxObj{"tally": qfxObj{"cost": 1.5}}), "cost", true},
		"a cost as words":          {qfxUsage(qfxObj{"tally": qfxObj{"cost": "1"}}), "cost", true},
		"a cost left out":          {qfxUsage(qfxObj{"tally": qfxObj{}}), "cost", true},
		"a tally holding more":     {qfxUsage(qfxObj{"tally": qfxObj{"cost": 1, "resource": "pep"}}), "resource", true},
		"a tally that is a number": {qfxUsage(qfxObj{"tally": 1}), "tally", true},
		"the bare word tally":      {qfxUsage("tally"), "usage", true},
		"a tally beside limited": {qfxUsage(qfxObj{
			"tally": qfxObj{"cost": 1}, "limited": qfxObj{"resource": "pep", "cost": 1},
		}), "usage", true},

		"a change of nothing":          {one(qfxChange(nil)), "change_item", true},
		"a change below dice":          {one(qfxChange(qfxObj{"by": "1d4"})), "by", false},
		"a change that parses not":     {one(qfxChange(qfxObj{"by": "1 +"})), "by", false},
		"a change by no words":         {one(qfxChange(qfxObj{"by": ""})), "by", true},
		"a change by a bare number":    {one(qfxChange(qfxObj{"by": 1})), "by", true},
		"a change with no tally":       {hotel(qfxChange(qfxObj{"by": "1"})), "by", false},
		"a state no place of it names": {one(qfxChange(qfxObj{"state": "in"})), "state", false},
		"a state nothing names":        {one(qfxChange(qfxObj{"state": "sideways"})), "state", false},
		"a state no words":             {one(qfxChange(qfxObj{"by": "1", "state": ""})), "state", true},
		"a place no words":             {one(qfxChange(qfxObj{"by": "1", "place": ""})), "place", true},

		"an add of an unknown entry":      {one(qfxWith(add, "entry", "nobody")), "entry", false},
		"an add with no entry":            {one(qfxWithout(add, "entry")), "entry", true},
		"an add with no place":            {one(qfxWithout(add, "place")), "place", true},
		"an add with no on":               {one(qfxWithout(add, "on")), "on", true},
		"an add with no tally":            {one(qfxWithout(add, "tally")), "tally", false},
		"an add with a tally it has not":  {one(qfxAdd("yankee", "echo", "", "1", "caster")), "tally", false},
		"an add with a tally of dice":     {one(qfxWith(add, "tally", "1d4")), "tally", false},
		"an add on the dm":                {one(qfxWith(add, "on", "dm")), "on", true},
		"an add on a target of no lap":    {one(qfxWith(add, "on", "target")), "on", false},
		"an add where its form lies not":  {one(qfxAdd("yankee", "mike", "up", "", "caster")), "place", false},
		"a move with no to":               {one(qfxWithout(move, "to")), "to", true},
		"a move with no place":            {one(qfxWithout(move, "place")), "place", true},
		"a move to the dm":                {one(qfxWith(move, "to", "dm")), "to", true},
		"a move to a target of no lap":    {one(qfxWith(move, "to", "target")), "to", false},
		"a move in a count to the target": {one(qfxObj{"each": "count", "times": "1", "ceiling": 1, "steps": []any{qfxWith(move, "to", "target")}}), "to", false},
	}
	for effect, step := range map[string]qfxObj{
		"change_item": change, "move_item": move, "add_item": add,
	} {
		for name, c := range map[string]struct {
			fields qfxObj
			field  string
		}{
			"an unknown place":              {qfxObj{"place": "nowhere"}, "place"},
			"a place of abilities":          {qfxObj{"place": "lima"}, "place"},
			"a place its form lies not in":  {qfxObj{"place": "kilo", "state": "in"}, "place"},
			"a state its place names not":   {qfxObj{"state": "down"}, "state"},
			"a state its place has none of": {qfxObj{"place": "zulu"}, "state"},
			"no state of a place with one":  {qfxObj{"place": "oscar", "state": nil}, "state"},
			"no state where one is named":   {qfxObj{"state": nil}, "state"},
		} {
			changed := maps.Clone(step)
			maps.Copy(changed, c.fields)
			if changed["state"] == nil {
				delete(changed, "state")
			}
			cases[effect+" with "+name] = qfxRefusal{one(changed), c.field, false}
		}
	}
	for effect, step := range map[string]qfxObj{
		"change_item": change, "move_item": move, "remove_item": qfxDrop(),
	} {
		cases[effect+" with no item"] = qfxRefusal{one(qfxWithout(step, "item")), "item", true}
		cases[effect+" of another item"] = qfxRefusal{one(qfxWith(step, "item", "whiskey")), "item", false}
		cases[effect+" where no item is used"] = qfxRefusal{itemless(step), "item", false}
	}
	for effect, c := range map[string]struct {
		step   qfxObj
		others []string
	}{
		"change_item":     {change, []string{"to", "on", "entry", "tally", "resource", "condition"}},
		"move_item":       {move, []string{"by", "on", "entry", "tally", "resource", "condition"}},
		"remove_item":     {qfxDrop(), []string{"place", "state", "by", "to", "on", "entry", "tally"}},
		"add_item":        {add, []string{"item", "to", "by", "resource", "condition"}},
		"resource_change": {qfxPep("caster", "1"), []string{"item", "to", "place", "state", "entry", "tally"}},
		"apply_condition": {
			qfxEffect("apply_condition", qfxObj{"condition": "tired", "on": "caster"}),
			[]string{"item", "to", "place", "state", "entry", "tally"},
		},
	} {
		values := qfxObj{
			"item": qfxUsed, "to": "caster", "on": "caster", "place": "echo", "state": "up",
			"entry": "whiskey", "tally": "1", "by": "1", "resource": "pep", "condition": "tired",
		}
		for _, other := range c.others {
			cases[effect+" holding "+other] = qfxRefusal{
				one(qfxWith(c.step, other, values[other])), other, true,
			}
		}
	}
	return cases
}

// VTT-1498, VTT-1499, VTT-1500
func TestQAItemEffectsLoadRefusesNamingTheFileAndTheField(t *testing.T) {
	for name, c := range qfxRefusals() {
		t.Run(name, func(t *testing.T) {
			_, err := rules.Load(qfxWriteRuleset(t, qfxItemFiles(c.ability)))
			if err == nil {
				t.Fatalf("it loads, want it refused for %q", c.field)
			}
			if !strings.Contains(err.Error(), filepath.Join("abilities", "tango.json")) {
				t.Errorf("refused as %q, which names no file", err)
			}
			words := strings.ReplaceAll(err.Error(), "tango.json", "")
			if !regexp.MustCompile(`\b` + c.field + `\b`).MatchString(words) {
				t.Errorf("refused as %q, which does not name %q", err, c.field)
			}
		})
	}
}

// qfxAdmitted is abilities the brief lets load.
func qfxAdmitted() map[string]qfxObj {
	one := qfxItemAbility
	return map[string]qfxObj{
		"every field of a change":      one(qfxChange(qfxObj{"place": "victor", "state": "far", "by": "0 - 1"})),
		"a place with no states":       one(qfxChange(qfxObj{"place": "echo"})),
		"a state another place names":  one(qfxChange(qfxObj{"state": "far"})),
		"a move to the caster":         one(qfxMove("caster", "zulu", "")),
		"a move to a target":           one(qfxEach(qfxMove("target", "mike", "down"))),
		"a removal":                    one(qfxDrop()),
		"an add with a tally":          one(qfxAdd("xray", "mike", "up", "#item.tally", "caster")),
		"an add with none":             one(qfxAdd("yankee", "kilo", "out", "", "caster")),
		"an add where no item is used": qfxWithout(one(qfxAdd("yankee", "echo", "", "", "caster")), "item"),
		"a tally spent":                qfxUsage(qfxObj{"tally": qfxObj{"cost": 1}}),
		"a tally compared against": one(qfxLet("2", "n"), qfxObj{
			"compare": "n", "is": "at_most", "against": "#item.tally",
			"then": "over", "else": "under", "as": "how",
		}),
		"a change no tally takes part in": qfxOn(one(qfxChange(qfxObj{"state": "out"})), "kilo", "hotel"),
		"an add on a chosen actor": one(
			qfxObj{
				"input": "target", "ask": "caster", "question": "Who?", "range": 3,
				"among": "others", "as": "who",
			},
			qfxObj{"each": "chosen", "from": "who", "steps": []any{
				qfxMove("target", "echo", ""), qfxAdd("yankee", "echo", "", "", "target"),
			}},
		),
	}
}

// VTT-1498, VTT-1500
func TestQAItemEffectsTheSchemaAdmitsWhatTheLoaderAdmits(t *testing.T) {
	for name, ability := range qfxAdmitted() {
		t.Run(name, func(t *testing.T) {
			if _, err := rules.Load(qfxWriteRuleset(t, qfxItemFiles(ability))); err != nil {
				t.Errorf("Load: %v", err)
			}
			if why := qfxJudge(t, "ability", ability); why != "" {
				t.Errorf("the schema refuses it: %s", why)
			}
		})
	}
}

// VTT-1498, VTT-1500
func TestQAItemEffectsTheSchemaRefusesTheShapesTheLoaderRefuses(t *testing.T) {
	for name, c := range qfxRefusals() {
		if got := qfxJudge(t, "ability", c.ability) != ""; got != c.shape {
			t.Errorf("%s: the schema refuses it: %v, want %v", name, got, c.shape)
		}
	}
}

func qfxProcedure(steps ...any) map[string]any {
	files := qfxItemFiles(qfxItemAbility(
		qfxObj{"call": "papa", "with": qfxObj{"n": "#item.tally + 1"}},
	))
	files["procedures/papa.json"] = qfxObj{
		"id": "papa", "params": qfxObj{"n": "expr"}, "steps": steps,
	}
	return files
}

// VTT-1498, VTT-1500
func TestQAItemEffectsAProcedureIsHeldToTheItemOfTheAbilityThatCallsIt(t *testing.T) {
	steps := []any{
		qfxAdd("xray", "echo", "", "{n}", "caster"), qfxChange(qfxObj{"by": "{n} - #item.tally"}),
	}
	files := qfxProcedure(steps...)
	if why := qfxJudge(t, "procedure", files["procedures/papa.json"].(qfxObj)); why != "" {
		t.Errorf("the schema refuses it: %s", why)
	}
	envs, _ := qfxUseItem(t, qfxMustLoad(t, files), qfxHeld(t), qfxTango(), nil)
	qfxWantLines(t, envs, qfxUsed, "add alpha/xray xray echo/ 7", "change alpha/ref mike/up 7")

	files["abilities/tango.json"] = qfxWithout(files["abilities/tango.json"].(qfxObj), "item")
	_, err := rules.Load(qfxWriteRuleset(t, files))
	if err == nil || !strings.Contains(err.Error(), "tango.json") {
		t.Errorf("called with no item, Load answers %v, want the ability refused", err)
	}
}

// VTT-1498
func TestQAItemEffectsOnlyAStepReadsTheTally(t *testing.T) {
	for field, write := range map[string]func(qfxObj, string){
		"expression": func(m qfxObj, src string) {
			part := m["properties"].([]any)[3].(qfxObj)["parts"].([]any)[0].(qfxObj)
			part["expression"] = src
		},
		"default_max_expr": func(m qfxObj, src string) {
			m["properties"].([]any)[4].(qfxObj)["default_max_expr"] = src
		},
		"when": func(m qfxObj, src string) {
			bound := m["properties"].([]any)[4].(qfxObj)["thresholds"].([]any)[0].(qfxObj)
			bound["when"] = src
		},
	} {
		files := qfxItemFiles(qfxItemAbility(qfxLet("1", "n")))
		write(files["ruleset.json"].(qfxObj), "#item.tally")
		_, err := rules.Load(qfxWriteRuleset(t, files))
		if err == nil || !strings.Contains(err.Error(), "ruleset.json") {
			t.Errorf("%s reading it answers %v, want the manifest refused", field, err)
		}
	}
}

func qfxSheet(usages ...any) []any {
	return []any{qfxObj{"name": "Page", "sections": []any{
		qfxObj{"name": "Uses", "abilities": usages},
		qfxObj{"name": "Kept", "places": []any{"mike", "echo", "zulu", "victor", "oscar", "kilo"}},
	}}}
}

// VTT-1499
func TestQAItemEffectsASheetShowsTheAbilitiesThatSpendATally(t *testing.T) {
	for name, c := range map[string]struct {
		usages []any
		loads  bool
		shape  bool
	}{
		"its usage alone":   {[]any{"tally"}, true, true},
		"its usage, others": {[]any{"at_will", qfxObj{"spends": "pep"}, "tally"}, true, true},
		"another's alone":   {[]any{"at_will"}, false, true},
		"a resource alone":  {[]any{qfxObj{"spends": "pep"}}, false, true},
		"shown twice":       {[]any{"tally", "tally"}, false, true},
		"written as a cost": {[]any{qfxObj{"tally": qfxObj{"cost": 1}}}, false, false},
		"another word":      {[]any{"tally", "charge"}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			files := qfxItemFiles(qfxTallied(1, qfxLet("1", "n")))
			files["abilities/uniform.json"] = qfxObj{
				"id": "uniform", "name": "Uniform", "usage": "at_will",
				"targeting": qfxObj{"range": 1, "max_targets": 1},
				"procedure": []any{qfxLet("1", "n")},
			}
			usages := c.usages
			if name == "its usage alone" {
				delete(files, "abilities/uniform.json")
			}
			manifest := files["ruleset.json"].(qfxObj)
			manifest["sheet"] = qfxSheet(usages...)
			rs, err := rules.Load(qfxWriteRuleset(t, files))
			if (err == nil) != c.loads {
				t.Fatalf("Load answers %v, want it to load: %v", err, c.loads)
			}
			if got := qfxJudge(t, "ruleset", manifest) == ""; got != c.shape {
				t.Errorf("the schema admits it: %v, want %v", got, c.shape)
			}
			if !c.loads {
				if !strings.Contains(err.Error(), "ruleset.json") {
					t.Errorf("refused as %q, which names no file", err)
				}
				return
			}
			shown := rs.Sheet[0].Sections[0].Abilities
			if last := shown[len(shown)-1]; !last.Tally || last.AtWill || last.Resource != "" {
				t.Errorf("the section shows %+v, want the tally alone", last)
			}
		})
	}
}

// VTT-1499
func TestQAItemEffectsAnUnshownTallyIsRefusedForItself(t *testing.T) {
	files := qfxItemFiles(qfxTallied(1, qfxLet("1", "n")))
	files["ruleset.json"].(qfxObj)["sheet"] = qfxSheet("at_will")
	_, err := rules.Load(qfxWriteRuleset(t, files))
	if err == nil || !strings.Contains(err.Error(), "tally") || !strings.Contains(err.Error(), "sheet") {
		t.Errorf("Load answers %v, want the sheet refused for the tally", err)
	}
}

// qfxJudge answers why the named schema refuses doc, or nothing.
func qfxJudge(t *testing.T, schema string, doc qfxObj) string {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	file := schema + ".schema.json"
	j := &qfxJudgement{t: t, files: map[string]any{}}
	return j.judge(file, j.file(file), v, "$")
}

type qfxJudgement struct {
	t     *testing.T
	files map[string]any
}

func (j *qfxJudgement) file(name string) any {
	if j.files[name] == nil {
		j.files[name] = readJSONFile(j.t, filepath.Join("schema", name))
	}
	return j.files[name]
}

// judge runs every keyword of schema on v, and fails the test on one unknown to it.
func (j *qfxJudgement) judge(file string, schema, v any, at string) string {
	if allowed, ok := schema.(bool); ok {
		if allowed {
			return ""
		}
		return at + " is not admitted"
	}
	rules := schema.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		if why := j.keyword(file, key, rules, v, at); why != "" {
			return why
		}
	}
	return ""
}

func (j *qfxJudgement) ref(file, ref string, v any, at string) string {
	name, path, _ := strings.Cut(ref, "#")
	if name == "" {
		name = file
	}
	node := j.file(name)
	for _, step := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' }) {
		node = node.(map[string]any)[step]
	}
	return j.judge(name, node, v, at)
}

func (j *qfxJudgement) admitting(file string, options any, v any, at string) int {
	n := 0
	for _, option := range options.([]any) {
		if j.judge(file, option, v, at) == "" {
			n++
		}
	}
	return n
}

func (j *qfxJudgement) keyword(file, key string, all map[string]any, v any, at string) string {
	arg := all[key]
	holds := true
	switch key {
	case "$schema", "$id", "$defs", "title", "description":
	case "$ref":
		return j.ref(file, arg.(string), v, at)
	case "oneOf":
		holds = j.admitting(file, arg, v, at) == 1
	case "anyOf":
		holds = j.admitting(file, arg, v, at) > 0
	case "not":
		holds = j.judge(file, arg, v, at) != ""
	case "const":
		holds = reflect.DeepEqual(arg, v)
	case "enum":
		holds = slices.Contains(arg.([]any), v)
	case "type":
		holds = qfxIsType(arg.(string), v)
	default:
		return j.sized(file, key, all, v, at)
	}
	if !holds {
		return fmt.Sprintf("%s fails %s", at, key)
	}
	return ""
}

func (j *qfxJudgement) sized(file, key string, all map[string]any, v any, at string) string {
	arg := all[key]
	text, isText := v.(string)
	number, isNumber := v.(float64)
	list, isList := v.([]any)
	object, isObject := v.(map[string]any)
	holds := true
	switch key {
	case "minLength":
		holds = !isText || float64(len([]rune(text))) >= arg.(float64)
	case "pattern":
		holds = !isText || regexp.MustCompile(arg.(string)).MatchString(text)
	case "minimum":
		holds = !isNumber || number >= arg.(float64)
	case "maximum":
		holds = !isNumber || number <= arg.(float64)
	case "minItems":
		holds = !isList || float64(len(list)) >= arg.(float64)
	case "maxItems":
		holds = !isList || float64(len(list)) <= arg.(float64)
	case "minProperties":
		holds = !isObject || float64(len(object)) >= arg.(float64)
	case "uniqueItems":
		for i := range list {
			for _, other := range list[:i] {
				holds = holds && !reflect.DeepEqual(list[i], other)
			}
		}
	case "required":
		for _, name := range arg.([]any) {
			_, held := object[name.(string)]
			holds = holds && (!isObject || held)
		}
	case "items":
		for i, item := range list {
			if why := j.judge(file, arg, item, fmt.Sprintf("%s[%d]", at, i)); why != "" {
				return why
			}
		}
	case "propertyNames":
		for name := range object {
			if why := j.judge(file, arg, name, at+"."+name); why != "" {
				return why
			}
		}
	case "properties", "additionalProperties":
		return j.fields(file, key, all, object, at)
	default:
		j.t.Fatalf("the schema at %s holds %q, which this test does not judge", at, key)
	}
	if !holds {
		return fmt.Sprintf("%s fails %s", at, key)
	}
	return ""
}

func (j *qfxJudgement) fields(
	file, key string, all, object map[string]any, at string,
) string {
	known, _ := all["properties"].(map[string]any)
	for name, value := range object {
		schema, declared := known[name]
		if key == "additionalProperties" {
			schema = all[key]
		}
		if declared != (key == "properties") {
			continue
		}
		if why := j.judge(file, schema, value, at+"."+name); why != "" {
			return why
		}
	}
	return ""
}

func qfxIsType(name string, v any) bool {
	number, isNumber := v.(float64)
	_, isText := v.(string)
	_, isList := v.([]any)
	_, isObject := v.(map[string]any)
	_, isBool := v.(bool)
	return map[string]bool{
		"string": isText, "array": isList, "object": isObject, "boolean": isBool,
		"number": isNumber, "integer": isNumber && number == math.Trunc(number),
	}[name]
}
