package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// stepWords are the steps this loader runs, in the order a refusal lists them
// (VTT-1439).
var stepWords = []string{"roll", "let", "compare", "bands", "outcome", "effect", "branch", "each", "call", "lookup", "input"}

// laterStepWords are the steps the rules contract names and no loader runs.
var laterStepWords = []string{"opposed", "emit", "delayed", "commit", "area"}

// fieldSet is the fields a step holds beside its word, and of what a refusal
// says they are the fields.
type fieldSet struct {
	of       string
	required []string
	optional []string
}

var stepFields = map[string]fieldSet{
	"roll":    {required: []string{"as"}},
	"let":     {required: []string{"as"}},
	"compare": {required: []string{"is", "against", "then", "else", "as"}},
	"bands":   {required: []string{"of", "as"}},
	"outcome": {required: []string{"from"}},
	"branch":  {required: []string{"arms"}},
	"call":    {required: []string{"with"}, optional: []string{"as"}},
	"lookup":  {required: []string{"keys", "numbers"}, optional: []string{"word"}},
}

// kindFields is, for a step whose word names a kind, the fields of each kind.
var kindFields = map[string]map[string]fieldSet{
	"effect": {
		EffectResourceChange:  {required: []string{"resource", "by", "on"}},
		EffectApplyCondition:  {required: []string{"condition", "on"}},
		EffectRemoveCondition: {required: []string{"condition", "on"}},
		EffectChangeItem:      {required: []string{"item"}, optional: []string{"place", "state", "by"}},
		EffectMoveItem:        {required: []string{"item", "to", "place"}, optional: []string{"state"}},
		EffectRemoveItem:      {required: []string{"item"}},
		EffectAddItem:         {required: []string{"entry", "place", "on"}, optional: []string{"state", "tally"}},
	},
	"each": {
		EachTarget: {required: []string{"steps"}},
		EachCount:  {required: []string{"times", "ceiling", "steps"}},
		EachChosen: {required: []string{"from", "steps"}},
	},
	"input": {
		InputOne:     {required: []string{"ask", "question", "options", "as"}, optional: []string{"none"}},
		InputSeveral: {required: []string{"ask", "question", "budget", "options"}},
		InputNumber:  {required: []string{"ask", "question", "at_least", "at_most", "as"}, optional: []string{"none"}},
		InputTarget:  {required: []string{"ask", "question", "range", "among", "as"}, optional: []string{"aim_at"}},
		InputRuling:  {required: []string{"ask", "question", "options", "as"}, optional: []string{"none"}},
		InputText:    {required: []string{"ask", "question", "as"}},
		InputItem:    {required: []string{"ask", "question", "sheet", "places", "as"}, optional: []string{"forms"}},
	},
}

// kindWords is how a refusal lists the kinds of a step whose word names one.
var kindWords = map[string]string{
	"effect": "must be one of resource_change, apply_condition, remove_condition, change_item, move_item, remove_item, add_item",
	"each":   `must be "target", "count" or "chosen"`,
	"input":  "must be one of one, several, number, target, ruling, text, item",
}

var comparisonWords = []string{AtLeast, MoreThan, AtMost, LessThan, Equal}

// reservedLabels are the words a use's reasons hold for what no arm did.
var reservedLabels = map[string]string{
	"usage":  "it is the reason of a use's cost",
	"effect": "it is the reason of an effect in no arm",
}

const (
	mustBeSet   = "must be set"
	mustBeText  = "must be a non-empty string"
	wholeNumber = "must be a whole number written in the file"
	notAName    = "%q is not a name: a name matches ^[A-Za-z_][A-Za-z0-9_]*$"
)

// stepDef is one step as a file writes it, before any parameter is spliced.
type stepDef struct {
	word, kind string
	text       map[string]string
	steps      []stepDef
	arms       map[string][]stepDef
	bands      []Band
	last       string
	ceiling    int
	with       map[string]string
	keys       map[string]string
	numbers    map[string]string

	// What an input alone holds.
	options    []optionDef
	reach      json.RawMessage
	aimAt      *[]string
	noneNumber *int32
	places     []string
	forms      []string
}

// decodeSteps reads the list of steps under field, which may hold none.
func decodeSteps(path, field string, raw json.RawMessage) ([]stepDef, error) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil {
		return nil, fieldErr(path, field, "must be a list of steps")
	}
	out := make([]stepDef, 0, len(list))
	for i, item := range list {
		step, err := decodeStep(path, fmt.Sprintf("%s[%d]", field, i), item)
		if err != nil {
			return nil, err
		}
		out = append(out, step)
	}
	return out, nil
}

// someSteps reads the list of steps under field, which holds at least one.
func someSteps(path, field string, raw json.RawMessage) ([]stepDef, error) {
	steps, err := decodeSteps(path, field, raw)
	if err == nil && len(steps) == 0 {
		return nil, fieldErr(path, field, "must not be empty")
	}
	return steps, err
}

// decodeStep reads one step: its one word, then the fields of that word.
func decodeStep(path, field string, raw json.RawMessage) (stepDef, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return stepDef{}, fieldErr(path, field, "must be an object holding one step")
	}
	if key, twice := duplicateKey(raw); twice {
		return stepDef{}, fieldErr(path, field+"."+key, "is written twice: a step holds a field once")
	}
	word, err := stepWord(path, field, fields)
	if err != nil {
		return stepDef{}, err
	}
	step := stepDef{word: word, text: map[string]string{}}
	set := stepFields[word]
	set.of = fmt.Sprintf("step %q", word)
	if kinds, has := kindFields[word]; has {
		if step.kind, err = textField(path, field+"."+word, fields[word]); err != nil {
			return stepDef{}, err
		}
		kind, known := kinds[step.kind]
		if !known {
			return stepDef{}, fieldErr(path, field+"."+word, fmt.Sprintf("unknown %s %q: %s", word, step.kind, kindWords[word]))
		}
		set = kind
		set.of = fmt.Sprintf("%s %q", word, step.kind)
	}
	if err := checkFields(path, field, fields, word, set); err != nil {
		return stepDef{}, err
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if err := step.decodeField(path, field+"."+key, key, fields[key]); err != nil {
			return stepDef{}, err
		}
	}
	if word == "compare" && step.text["then"] == step.text["else"] {
		return stepDef{}, fieldErr(path, field+".else", fmt.Sprintf("must differ from then: both are %q", step.text["then"]))
	}
	return step, nil
}

// stepWord answers the one step word fields holds (VTT-1439).
func stepWord(path, field string, fields map[string]json.RawMessage) (string, error) {
	var held []string
	for _, word := range stepWords {
		if _, has := fields[word]; has {
			held = append(held, word)
		}
	}
	if len(held) == 1 {
		return held[0], nil
	}
	if len(held) >= 2 {
		return "", fieldErr(path, field, fmt.Sprintf("holds two steps, %q and %q: a step is one", held[0], held[1]))
	}
	for _, word := range laterStepWords {
		if _, has := fields[word]; has {
			return "", fieldErr(path, field, fmt.Sprintf("holds step %q, which this loader does not run", word))
		}
	}
	return "", fieldErr(path, field, "holds no step: a step is one of "+strings.Join(stepWords, ", "))
}

// checkFields refuses a field set does not list, then a required one missing.
func checkFields(path, field string, fields map[string]json.RawMessage, word string, set fieldSet) error {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if key != word && !slices.Contains(set.required, key) && !slices.Contains(set.optional, key) {
			return fieldErr(path, field+"."+key, "is not a field of "+set.of)
		}
	}
	for _, key := range set.required {
		if _, has := fields[key]; has {
			continue
		}
		missing := mustBeSet
		if key == "ceiling" {
			missing = wholeNumber
		}
		return fieldErr(path, field+"."+key, missing)
	}
	return nil
}

func textField(path, field string, raw json.RawMessage) (string, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || text == "" {
		return "", fieldErr(path, field, mustBeText)
	}
	return text, nil
}

// decodeField reads the field key of s. Keep these ifs, never a switch
// (tools/mutation-scope.md).
func (s *stepDef) decodeField(path, field, key string, raw json.RawMessage) error {
	var err error
	if key == "steps" {
		s.steps, err = someSteps(path, field, raw)
		return err
	}
	if key == "arms" {
		return s.decodeArms(path, field, raw)
	}
	if key == "bands" {
		return s.decodeBands(path, field, raw)
	}
	if key == "ceiling" {
		return s.decodeCeiling(path, field, raw)
	}
	if key == "with" {
		return stringsField(path, field, raw, &s.with, "must be an object holding a string for each parameter", "a call binds a parameter once")
	}
	if key == "keys" {
		return stringsField(path, field, raw, &s.keys, "must be an object holding a string for each key of the chart", "a lookup gives a key once")
	}
	if key == "numbers" {
		return stringsField(path, field, raw, &s.numbers, "must be an object holding a name for each number the step takes", "a lookup takes a number once")
	}
	if mine, err := s.decodeInputField(path, field, key, raw); mine || err != nil {
		return err
	}
	if s.text[key], err = textField(path, field, raw); err != nil {
		return err
	}
	return s.checkWord(path, field, key)
}

// stringsField reads into an object of strings that writes no key twice.
func stringsField(path, field string, raw json.RawMessage, into *map[string]string, shape, once string) error {
	if json.Unmarshal(raw, into) != nil || *into == nil {
		return fieldErr(path, field, shape)
	}
	if name, twice := duplicateKey(raw); twice {
		return fieldErr(path, field+"."+name, "is written twice: "+once)
	}
	return nil
}

// checkWord holds a field that takes one of a few words to them, and a label
// to checkLabel.
func (s *stepDef) checkWord(path, field, key string) error {
	text := s.text[key]
	if key == "is" {
		return checkComparison(path, field, text)
	}
	if (key == "on" || key == "to" || key == "sheet") && text != scopeName(ScopeCaster) && text != scopeName(ScopeTarget) {
		return fieldErr(path, field, `must be "caster" or "target"`)
	}
	if key == "ask" && text != scopeName(ScopeCaster) && text != scopeName(ScopeTarget) && text != askDM {
		return fieldErr(path, field, `must be "caster", "target" or "dm"`)
	}
	if key == "among" && text != amongOthers && text != amongAny {
		return fieldErr(path, field, `must be "others" or "any"`)
	}
	if key == "question" {
		return checkWording(path, field, text)
	}
	if key == "then" || key == "else" || key == "none" {
		return checkLabel(path, field, text)
	}
	return nil
}

func checkComparison(path, field, word string) error {
	if !slices.Contains(comparisonWords, word) {
		return fieldErr(path, field, fmt.Sprintf("unknown comparison %q: must be one of %s", word, strings.Join(comparisonWords, ", ")))
	}
	return nil
}

// checkLabel refuses a label that is empty, over the id bound, reserved or
// holding a placeholder (VTT-1343, VTT-1364, VTT-1371).
func checkLabel(path, field, label string) error {
	if err := checkLabelText(path, field, label); err != nil {
		return err
	}
	if why, reserved := reservedLabels[label]; reserved {
		return fieldErr(path, field, fmt.Sprintf("%q is reserved (%s) and cannot be a label", label, why))
	}
	if placeholderRe.MatchString(label) {
		return fieldErr(path, field, "holds a {placeholder}, and a label is written as it is")
	}
	return nil
}

func checkLabelText(path, field, label string) error {
	if label == "" {
		return fieldErr(path, field, mustBeText)
	}
	if len(label) > maxIDBytes {
		return fieldErr(path, field, fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(label)))
	}
	return nil
}

// duplicateKey answers the first key the object raw holds twice.
func duplicateKey(raw json.RawMessage) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return "", false
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		key, isKey := tok.(string)
		if err != nil || !isKey {
			return "", false
		}
		if seen[key] {
			return key, true
		}
		seen[key] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return "", false
		}
	}
	return "", false
}

func (s *stepDef) decodeArms(path, field string, raw json.RawMessage) error {
	var arms map[string]json.RawMessage
	if json.Unmarshal(raw, &arms) != nil || arms == nil {
		return fieldErr(path, field, "must be an object holding a list of steps for each label")
	}
	if label, twice := duplicateKey(raw); twice {
		return fieldErr(path, field+"."+label, "is written twice: an arm is written once")
	}
	s.arms = map[string][]stepDef{}
	for _, label := range slices.Sorted(maps.Keys(arms)) {
		at := field + "." + label
		if err := checkLabel(path, at, label); err != nil {
			return err
		}
		steps, err := decodeSteps(path, at, arms[label])
		if err != nil {
			return err
		}
		s.arms[label] = steps
	}
	return nil
}

// decodeBands reads bands that ascend, the last of them unbounded (VTT-1337).
func (s *stepDef) decodeBands(path, field string, raw json.RawMessage) error {
	var list []map[string]json.RawMessage
	var written []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil || json.Unmarshal(raw, &written) != nil {
		return fieldErr(path, field, "must be a list of bands")
	}
	if len(list) == 0 {
		return fieldErr(path, field, "must not be empty")
	}
	for i, fields := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		if key, twice := duplicateKey(written[i]); twice {
			return fieldErr(path, at+"."+key, "is written twice: a band holds a field once")
		}
		for _, key := range slices.Sorted(maps.Keys(fields)) {
			if key != "up_to" && key != "label" {
				return fieldErr(path, at+"."+key, "is not a field of a band")
			}
		}
		label, err := textField(path, at+".label", fields["label"])
		if err != nil {
			return err
		}
		if err := checkLabel(path, at+".label", label); err != nil {
			return err
		}
		upTo, bounded := fields["up_to"]
		if i == len(list)-1 {
			if bounded {
				return fieldErr(path, at+".up_to", "must not be set: the last band holds every number above the others")
			}
			s.last = label
			return nil
		}
		if !bounded {
			return fieldErr(path, at+".up_to", "must be set: only the last band has none")
		}
		var n int
		if json.Unmarshal(upTo, &n) != nil || string(upTo) == "null" {
			return fieldErr(path, at+".up_to", wholeNumber)
		}
		if i > 0 && n <= s.bands[i-1].UpTo {
			return fieldErr(path, at+".up_to", "must be above the up_to before it")
		}
		s.bands = append(s.bands, Band{UpTo: n, Label: label})
	}
	return nil
}

// decodeCeiling reads a count's ceiling, a number the file writes (VTT-1330).
func (s *stepDef) decodeCeiling(path, field string, raw json.RawMessage) error {
	if json.Unmarshal(raw, &s.ceiling) != nil || string(raw) == "null" {
		return fieldErr(path, field, wholeNumber)
	}
	if s.ceiling < 1 {
		return fieldErr(path, field, "must be at least 1")
	}
	return nil
}

// eachText calls visit on every string steps hold, each with its field.
func eachText(field string, steps []stepDef, visit func(field, text string) error) error {
	for i, s := range steps {
		at := fmt.Sprintf("%s[%d]", field, i)
		for _, key := range slices.Sorted(maps.Keys(s.text)) {
			if err := visit(at+"."+key, s.text[key]); err != nil {
				return err
			}
		}
		for _, held := range []struct {
			field string
			texts map[string]string
		}{{".with.", s.with}, {".keys.", s.keys}, {".numbers.", s.numbers}} {
			for _, key := range slices.Sorted(maps.Keys(held.texts)) {
				if err := visit(at+held.field+key, held.texts[key]); err != nil {
					return err
				}
			}
		}
		if err := s.optionTexts(at, visit); err != nil {
			return err
		}
		if err := eachText(at+".steps", s.steps, visit); err != nil {
			return err
		}
		for _, label := range slices.Sorted(maps.Keys(s.arms)) {
			if err := eachText(at+".arms."+label, s.arms[label], visit); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkTemplates holds every string of steps to the parameters declared.
func checkTemplates(path, field string, steps []stepDef, params map[string]bool) error {
	return eachText(field, steps, func(at, text string) error {
		if err := checkPlaceholders(path, at, text, params); err != nil {
			return err
		}
		return checkNoScopePositionPlaceholder(path, at, text)
	})
}

// callsIn answers every call steps hold, each with its field, in the order
// written, arms in the order of their labels.
func callsIn(field string, steps []stepDef) (fields, ids []string) {
	for i, s := range steps {
		at := fmt.Sprintf("%s[%d]", field, i)
		if s.word == "call" {
			fields, ids = append(fields, at+".call"), append(ids, s.text["call"])
		}
		f, c := callsIn(at+".steps", s.steps)
		fields, ids = append(fields, f...), append(ids, c...)
		for _, label := range slices.Sorted(maps.Keys(s.arms)) {
			f, c := callsIn(at+".arms."+label, s.arms[label])
			fields, ids = append(fields, f...), append(ids, c...)
		}
	}
	return fields, ids
}

// The kinds of a procedure's parameter: expr is spliced in parentheses, a
// roll is handed in, the others are spliced as the one name they are.
const (
	paramExpr      = "expr"
	paramCondition = "condition"
	paramRoll      = "roll"
)

var paramKinds = []string{paramExpr, PropertyNumber, PropertyResource, paramCondition, paramRoll}

// procedureDef is one file of procedures/ as written.
type procedureDef struct {
	id     string
	params map[string]string
	steps  []stepDef
	result string
	path   string
}

type procedureJSON struct {
	ID     string             `json:"id"`
	Params *map[string]string `json:"params"`
	Steps  json.RawMessage    `json:"steps"`
	Result *string            `json:"result"`
}

// loadProcedures reads every file of dir, each by itself, then holds every
// call among them to a declared procedure and to no ring (VTT-1331, VTT-1332).
func loadProcedures(dir string) (map[string]*procedureDef, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]*procedureDef{}
	for _, path := range paths {
		def, err := loadProcedure(path)
		if err != nil {
			return nil, err
		}
		if _, dup := out[def.id]; dup {
			return nil, fieldErr(path, "id", fmt.Sprintf("duplicate procedure id %q", def.id))
		}
		out[def.id] = def
	}
	return out, checkCalls(out)
}

func loadProcedure(path string) (*procedureDef, error) {
	var raw procedureJSON
	if err := decodeStrict(path, &raw); err != nil {
		return nil, err
	}
	if raw.ID == "" {
		return nil, fieldErr(path, "id", "must not be empty")
	}
	if len(raw.ID) > maxIDBytes {
		return nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
	}
	if raw.Params == nil {
		return nil, fieldErr(path, "params", "must be set (use {} for a procedure with no parameters)")
	}
	def := &procedureDef{id: raw.ID, params: *raw.Params, path: path}
	declared := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(def.params)) {
		if !isValidIdentName(name) {
			return nil, fieldErr(path, "params."+name, fmt.Sprintf("parameter name %q must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$", name))
		}
		if kind := def.params[name]; !slices.Contains(paramKinds, kind) {
			return nil, fieldErr(path, "params."+name, fmt.Sprintf("unknown parameter kind %q (want one of: %s)", kind, strings.Join(paramKinds, ", ")))
		}
		declared[name] = true
	}
	if raw.Result != nil {
		if *raw.Result == "" {
			return nil, fieldErr(path, "result", "must not be empty")
		}
		if !isValidIdentName(*raw.Result) {
			return nil, fieldErr(path, "result", fmt.Sprintf(notAName, *raw.Result))
		}
		def.result = *raw.Result
	}
	if raw.Steps == nil {
		return nil, fieldErr(path, "steps", "must not be empty")
	}
	var err error
	if def.steps, err = someSteps(path, "steps", raw.Steps); err != nil {
		return nil, err
	}
	if err := checkTemplates(path, "steps", def.steps, declared); err != nil {
		return nil, err
	}
	return def, eachText("steps", def.steps, def.noRollSpliced)
}

// noRollSpliced refuses text holding the placeholder of a roll parameter.
func (d *procedureDef) noRollSpliced(at, text string) error {
	for _, name := range slices.Sorted(maps.Keys(d.params)) {
		if d.params[name] == paramRoll && strings.Contains(text, "{"+name+"}") {
			return fieldErr(d.path, at, fmt.Sprintf("holds {%s}, which names a roll, and a roll handed in is read as $%s", name, name))
		}
	}
	return nil
}

// checkCalls refuses, in id order, a call of a procedure defs lacks, then
// the ring of the lowest id that reaches itself (VTT-1331, VTT-1332).
func checkCalls(defs map[string]*procedureDef) error {
	ids := slices.Sorted(maps.Keys(defs))
	calls, calledBy := map[string][]string{}, map[string][]string{}
	for _, id := range ids {
		fields, called := callsIn("steps", defs[id].steps)
		for i, to := range called {
			if _, declared := defs[to]; !declared {
				return fieldErr(defs[id].path, fields[i], undeclaredCall(to))
			}
			calls[id] = append(calls[id], to)
			calledBy[to] = append(calledBy[to], id)
		}
	}
	for _, id := range ids {
		reaches := reached(id, calls)
		if !reaches[id] {
			continue
		}
		back := reached(id, calledBy)
		ring := slices.DeleteFunc(slices.Sorted(maps.Keys(reaches)), func(k string) bool { return !back[k] })
		return fieldErr(defs[id].path, "steps", fmt.Sprintf("is in a cycle of procedures calling each other: %q", ring))
	}
	return nil
}

func undeclaredCall(id string) string {
	return fmt.Sprintf("calls procedure %q, which the ruleset does not declare", id)
}

// abilityDef is one file of abilities/ as written.
type abilityDef struct {
	id, name, description string
	usage                 Usage
	item                  *AbilityItem
	aimAt                 []Relation
	noticed               *bool
	targeting             targetingJSON
	steps                 []stepDef
	path                  string
}

type abilityJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// A pointer, so that "" is told apart from no description (VTT-848).
	Description *string          `json:"description"`
	Usage       Usage            `json:"usage"`
	Noticed     *bool            `json:"noticed"`
	Item        *abilityItemJSON `json:"item"`
	// A pointer, so that "aim_at": [] is told apart from none (VTT-1299).
	AimAt     *[]string       `json:"aim_at"`
	Targeting json.RawMessage `json:"targeting"`
	Procedure json.RawMessage `json:"procedure"`
}

type targetingJSON struct {
	Range      json.RawMessage `json:"range"`
	MaxTargets *int            `json:"max_targets"`
}

// loadAbilities reads every file of dir, each by itself: its head, its
// targeting and the shape of its procedure (VTT-1317, VTT-1319, VTT-1321).
func loadAbilities(dir string, aimByTeam bool) (map[string]*abilityDef, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]*abilityDef{}
	for _, path := range paths {
		def, err := loadAbility(path, aimByTeam)
		if err != nil {
			return nil, err
		}
		if _, dup := out[def.id]; dup {
			return nil, fieldErr(path, "id", fmt.Sprintf("duplicate ability id %q", def.id))
		}
		out[def.id] = def
	}
	return out, nil
}

func loadAbility(path string, aimByTeam bool) (*abilityDef, error) {
	var raw abilityJSON
	if err := decodeStrict(path, &raw); err != nil {
		return nil, err
	}
	if raw.ID == "" {
		return nil, fieldErr(path, "id", "must not be empty")
	}
	if len(raw.ID) > maxIDBytes {
		return nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
	}
	if raw.Name == "" {
		return nil, fieldErr(path, "name", "must not be empty")
	}
	def := &abilityDef{id: raw.ID, name: raw.Name, usage: raw.Usage, item: (*AbilityItem)(raw.Item), noticed: raw.Noticed, path: path}
	if raw.Description != nil {
		if *raw.Description == "" {
			return nil, fieldErr(path, "description", "must not be empty")
		}
		def.description = *raw.Description
	}
	// Keep this check: a file with no usage decodes to the zero Usage.
	if raw.Usage == (Usage{}) {
		return nil, fieldErr(path, "usage", `must be set ("at_will", {"limited": {...}} or {"tally": {...}})`)
	}
	var err error
	if def.aimAt, err = loadAimAt(path, "aim_at", raw.AimAt, aimByTeam); err != nil {
		return nil, err
	}
	if raw.Targeting == nil {
		return nil, fieldErr(path, "targeting", mustBeSet)
	}
	targeting := json.NewDecoder(bytes.NewReader(raw.Targeting))
	targeting.DisallowUnknownFields()
	if err := targeting.Decode(&def.targeting); err != nil {
		return nil, fieldErr(path, "targeting", err.Error())
	}
	if raw.Procedure == nil {
		return nil, fieldErr(path, "procedure", "must not be empty")
	}
	if def.steps, err = someSteps(path, "procedure", raw.Procedure); err != nil {
		return nil, err
	}
	return def, checkTemplates(path, "procedure", def.steps, nil)
}

// compiledAll is every ability compiled by id, with what waits for the
// catalogue: each ability's item scope and file, and a check of each item added.
type compiledAll struct {
	abilities map[string]*CompiledPower
	scopes    map[string]*itemScope
	files     map[string]string
	added     []func(catalogue map[string]*Entry) error
}

// compileProcedures reads dir's procedures and abilities and compiles each
// ability against what rs declares.
func compileProcedures(dir string, rs *Ruleset) (*compiledAll, error) {
	procedures, err := loadProcedures(filepath.Join(dir, "procedures"))
	if err != nil {
		return nil, err
	}
	abilities, err := loadAbilities(filepath.Join(dir, "abilities"), rs.AimByTeam)
	if err != nil {
		return nil, err
	}
	all := &compiledAll{abilities: map[string]*CompiledPower{}, scopes: map[string]*itemScope{}, files: map[string]string{}}
	types := propertyTypes(rs)
	for _, id := range slices.Sorted(maps.Keys(abilities)) {
		c := &compiler{rs: rs, types: types, procedures: procedures, path: abilities[id].path}
		power, err := c.ability(abilities[id])
		if err != nil {
			return nil, err
		}
		all.abilities[id], all.files[id] = power, c.path
		if c.scope != nil {
			all.scopes[id] = c.scope
		}
		all.added = append(all.added, c.added...)
	}
	return all, nil
}

// nameKind is what a bound name holds.
type nameKind int

const (
	aNumber nameKind = iota
	aRolledNumber
	aLabel
	aTarget
	aText
	anItem
)

// kindNames is what a name of each kind holds, as a refusal says it.
var kindNames = map[nameKind]string{
	aNumber: "a number", aRolledNumber: "a number", aLabel: "a label",
	aTarget: "a chosen target", aText: "typed text, which no step reads", anItem: "a chosen item",
}

// boundName is a name some step bound: what it holds, the labels or forms it
// can hold, whether only some path to here bound it (somePath), and whether
// every path did, as different kinds (mixed). VTT-1392, VTT-1397.
type boundName struct {
	kind        nameKind
	labels      []string
	forms       []string
	somePath    bool
	mixed       bool
	dice        bool
	fromReading bool
}

// holds is what a step's field may hold beside numbers.
type holds int

const (
	holdsNeither holds = iota
	holdsDice
	holdsReadings
)

// compiler compiles one ability's procedure. Give a called procedure
// bindings and names of its own (VTT-1335).
type compiler struct {
	rs         *Ruleset
	types      map[string]string
	procedures map[string]*procedureDef
	path       string
	scope      *itemScope

	bindings map[string]string
	names    map[string]boundName
	inLap    bool

	// picked is whether another than the target chooses an item from its sheet.
	picked bool

	// added checks each item an effect adds, once the catalogue is loaded.
	added []func(catalogue map[string]*Entry) error
}

func (c *compiler) ability(def *abilityDef) (*CompiledPower, error) {
	// Keep the item first: the reach and every expression read its form.
	if def.item != nil {
		scope, err := itemScopeOf(c.rs, c.path, def.item)
		if err != nil {
			return nil, err
		}
		c.scope = scope
	}
	if def.usage.Limited != nil {
		if err := checkPropertyRef(c.path, "usage.limited.resource", def.usage.Limited.Resource, PropertyResource, c.types); err != nil {
			return nil, err
		}
	}
	if def.usage.Tally != nil {
		if err := c.tallySpent(); err != nil {
			return nil, err
		}
	}
	targeting, err := c.targeting(def.targeting)
	if err != nil {
		return nil, err
	}
	targeting.AimAt = def.aimAt
	c.names = map[string]boundName{}
	steps, err := c.steps("procedure", def.steps)
	if err != nil {
		return nil, err
	}
	if c.picked && def.noticed == nil {
		return nil, fieldErr(c.path, "noticed", "must be set: another than the target chooses an item from the target's sheet, and it says whether the target notices")
	}
	if !c.picked && def.noticed != nil {
		return nil, fieldErr(c.path, "noticed", "must not be set: nobody but the target chooses an item from the target's sheet")
	}
	return &CompiledPower{
		ID: def.id, Name: def.name, Description: def.description, Usage: def.usage, Noticed: def.noticed,
		Targeting: targeting, Item: c.scope.abilityItem(), Procedure: steps,
	}, nil
}

// targeting reads a reach, a number or the item's value, and how many
// targets a use may name.
func (c *compiler) targeting(raw targetingJSON) (Targeting, error) {
	if raw.Range == nil {
		return Targeting{}, fieldErr(c.path, "targeting.range", mustBeSet)
	}
	if raw.MaxTargets == nil {
		return Targeting{}, fieldErr(c.path, "targeting.max_targets", mustBeSet)
	}
	if *raw.MaxTargets < 1 {
		return Targeting{}, fieldErr(c.path, "targeting.max_targets", "must be at least 1")
	}
	out := Targeting{MaxTargets: *raw.MaxTargets}
	var err error
	out.Range, out.RangeFrom, err = c.reach("targeting.range", raw.Range)
	return out, err
}

// reach reads raw as a number of cells, or the key of the item's value.
func (c *compiler) reach(field string, raw json.RawMessage) (cells int, from string, err error) {
	var written string
	if json.Unmarshal(raw, &written) == nil {
		key, ok := strings.CutPrefix(written, "@item.")
		if !ok || !isValidIdentName(key) {
			return 0, "", fieldErr(c.path, field, reachWords)
		}
		return 0, key, c.scope.reach(c.path, field, key)
	}
	if json.Unmarshal(raw, &cells) != nil {
		return 0, "", fieldErr(c.path, field, reachWords)
	}
	if cells < 0 {
		return 0, "", fieldErr(c.path, field, "must not be negative")
	}
	return cells, "", nil
}

const reachWords = `must be a whole number, or "@item.<key>" in an ability that names an item`

// reach keeps key as the reach s's ability reads of its item (VTT-1094).
func (s *itemScope) reach(path, field, key string) error {
	shown := "@item." + key
	if s == nil {
		return fieldErr(path, field, fmt.Sprintf("binds %s, and the ability names no item", shown))
	}
	if !slices.Contains(s.keys, key) {
		return fieldErr(path, field, fmt.Sprintf("binds %s, which form %q does not list", shown, s.item.Form))
	}
	// Keep these ifs, never a switch (tools/mutation-scope.md).
	kind := ""
	if p := s.rs.Property(key); p.Type == PropertyCategory {
		kind = "a category"
	} else if p.Per != "" {
		kind = fmt.Sprintf("a number written per value of category %q", p.Per)
	}
	if kind != "" {
		return fieldErr(path, field, fmt.Sprintf("binds %s as the reach, and property %q is %s: a reach is one plain number", shown, key, kind))
	}
	s.reads = append(s.reads, itemRead{field: field, key: key, reach: true})
	return nil
}

func (c *compiler) steps(field string, defs []stepDef) ([]Step, error) {
	out := make([]Step, 0, len(defs))
	for i, def := range defs {
		step, err := c.step(fmt.Sprintf("%s[%d]", field, i), def)
		if err != nil {
			return nil, err
		}
		out = append(out, step)
	}
	return out, nil
}

// step compiles def by its word's method: no switch (tools/mutation-scope.md).
func (c *compiler) step(at string, def stepDef) (Step, error) {
	forms := map[string]func(string, stepDef) (Step, error){
		"roll": c.roll, "let": c.let, "compare": c.compare, "bands": c.bands,
		"outcome": c.outcome, "effect": c.effect, "branch": c.branch,
		"each": c.each, "call": c.call, "lookup": c.lookup, "input": c.input,
	}
	return forms[def.word](at, def)
}

// bind adds name to the names bound, and refuses one a step on a path to
// here bound already (VTT-1324).
func (c *compiler) bind(field, name string, as boundName) error {
	if !isValidIdentName(name) {
		return fieldErr(c.path, field, fmt.Sprintf(notAName, name))
	}
	if as.kind == anItem && name == usedItem {
		return fieldErr(c.path, field, `binds "used", which names the item the use goes through`)
	}
	if _, bound := c.names[name]; bound {
		return fieldErr(c.path, field, fmt.Sprintf("binds %q, which an earlier step on this path bound", name))
	}
	c.names[name] = as
	return nil
}

// read answers what name holds, and refuses one not bound on every path to
// here or holding another kind than want (VTT-1325, VTT-1326).
func (c *compiler) read(field, name string, want nameKind) (boundName, error) {
	held, bound := c.names[name]
	if !bound {
		return held, fieldErr(c.path, field, fmt.Sprintf("reads %q, which no earlier step on this path bound", name))
	}
	if held.mixed {
		return held, fieldErr(c.path, field, fmt.Sprintf("reads %q, which the arms before this step bound as different kinds", name))
	}
	if held.somePath {
		return held, fieldErr(c.path, field, fmt.Sprintf("reads %q, which not every path to this step bound", name))
	}
	if kindNames[want] != kindNames[held.kind] {
		return held, fieldErr(c.path, field, fmt.Sprintf("reads %q as %s, and it holds %s", name, kindNames[want], kindNames[held.kind]))
	}
	return held, nil
}

// readDice refuses a name that holds the dice of no roll (VTT-1392).
func (c *compiler) readDice(field, name string) error {
	held, err := c.read(field, name, aNumber)
	if err != nil {
		return err
	}
	if !held.dice {
		return fieldErr(c.path, field, fmt.Sprintf("reads the dice of %q, and it holds none: a roll step binds a roll's dice, and a procedure is handed them", name))
	}
	return nil
}

// expr splices the parameters into src and holds the expression to its
// place: dice and readings as may says (VTT-1322, VTT-1323, VTT-1393), the
// target in a lap alone (VTT-1485), every ref and name declared and bound.
func (c *compiler) expr(field, src string, may holds) (*Expr, error) {
	e, err := Parse(substTemplate(src, c.bindings))
	if err != nil {
		return nil, fieldErr(c.path, field, err.Error())
	}
	if err := sumOutsideAPart(c.path, field, e); err != nil {
		return nil, err
	}
	if e.HasDice() && may != holdsDice {
		return nil, fieldErr(c.path, field, "holds dice, and only a roll step rolls")
	}
	if may == holdsDice && !e.HasDice() {
		return nil, fieldErr(c.path, field, "holds no die: write let")
	}
	readings := e.readings()
	if len(readings) > 0 && may != holdsReadings {
		return nil, fieldErr(c.path, field, fmt.Sprintf("holds %s, and a reading stands in a let, a by or a times", readings[0].text))
	}
	for _, r := range e.ScopedRefs() {
		if err := c.ref(field, r); err != nil {
			return nil, err
		}
	}
	if err := declaredBy(c.rs).wordReads(c.path, field, e); err != nil {
		return nil, err
	}
	for _, name := range e.Names() {
		if _, err := c.read(field, name, aNumber); err != nil {
			return nil, err
		}
	}
	for _, reading := range readings {
		if err := c.readDice(field, reading.ident); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func (c *compiler) ref(field string, r ScopedRef) error {
	if r.Scope == ScopeNone {
		return fieldErr(c.path, field, fmt.Sprintf("bare reference %c%s not allowed here: this is a two-actor position, write %c%s.%s or %c%s.%s", r.Sigil, r.Name, r.Sigil, scopeName(ScopeCaster), r.Name, r.Sigil, scopeName(ScopeTarget), r.Name))
	}
	if r.Scope == ScopeTarget && !c.inLap {
		return fieldErr(c.path, field, fmt.Sprintf("reads %c%s.%s outside an each over targets", r.Sigil, scopeName(ScopeTarget), r.Name))
	}
	if r.Scope == ScopeItem {
		return c.scope.read(c.path, field, r)
	}
	want := PropertyResource
	if r.Sigil == '@' {
		want = PropertyNumber
	}
	if r.Sigil == '~' {
		want = PropertyCategory
	}
	return checkPropertyRef(c.path, field, r.Name, want, c.types)
}

// category parses src, one '~' read, and answers it with the category
// property it reads.
func (c *compiler) category(field, src string) (*Expr, *Property, error) {
	e, err := parseCategory(substTemplate(src, c.bindings))
	if err != nil {
		return nil, nil, fieldErr(c.path, field, err.Error())
	}
	r := e.ScopedRefs()[0]
	if err := c.ref(field, r); err != nil {
		return nil, nil, err
	}
	return e, c.rs.Property(r.Name), nil
}

func (c *compiler) roll(at string, def stepDef) (Step, error) {
	e, err := c.expr(at+".roll", def.text["roll"], holdsDice)
	if err != nil {
		return nil, err
	}
	return RollStep{Roll: e, As: def.text["as"]}, c.bind(at+".as", def.text["as"], boundName{kind: aRolledNumber, dice: true})
}

func (c *compiler) let(at string, def stepDef) (Step, error) {
	e, err := c.expr(at+".let", def.text["let"], holdsReadings)
	if err != nil {
		return nil, err
	}
	as := boundName{kind: aNumber, fromReading: len(e.readings()) > 0}
	return LetStep{Let: e, As: def.text["as"]}, c.bind(at+".as", def.text["as"], as)
}

// Refuse a bound name in against: a player is sent rolls (VTT-1356).
func (c *compiler) compare(at string, def stepDef) (Step, error) {
	text := def.text
	if strings.HasPrefix(text["compare"], "~") {
		return c.compareCategory(at, def)
	}
	if _, err := c.read(at+".compare", text["compare"], aNumber); err != nil {
		return nil, err
	}
	against, err := c.expr(at+".against", text["against"], holdsNeither)
	if err != nil {
		return nil, err
	}
	for _, name := range against.Names() {
		return nil, fieldErr(c.path, at+".against", fmt.Sprintf("reads $%s, and against reads a sheet's numbers and literals only", name))
	}
	step := CompareStep{Compare: text["compare"], Is: text["is"], Against: against, Then: text["then"], Else: text["else"], As: text["as"]}
	return step, c.bind(at+".as", step.As, boundName{kind: aLabel, labels: []string{step.Then, step.Else}})
}

// VTT-1409.
func (c *compiler) compareCategory(at string, def stepDef) (Step, error) {
	text := def.text
	read, category, err := c.category(at+".compare", text["compare"])
	if err != nil {
		return nil, err
	}
	if text["is"] != Equal && !category.Ordered {
		return nil, fieldErr(c.path, at+".is", fmt.Sprintf("compares category %q by order, and the ruleset does not state it ordered", category.Key))
	}
	if category.place(text["against"]) < 0 {
		return nil, fieldErr(c.path, at+".against", fmt.Sprintf("%q is no value of category %q", text["against"], category.Key))
	}
	step := CompareStep{
		Compare: read.String(), Is: text["is"], Then: text["then"], Else: text["else"], As: text["as"],
		Scope: read.ScopedRefs()[0].Scope, Category: category.Key, Value: text["against"],
	}
	return step, c.bind(at+".as", step.As, boundName{kind: aLabel, labels: []string{step.Then, step.Else}})
}

// lookup holds the step to its chart and binds what it takes of the answer:
// the word as a label of every word an answer holds, a number as a let's
// (VTT-1416).
func (c *compiler) lookup(at string, def stepDef) (Step, error) {
	chart := c.rs.Charts[def.text["lookup"]]
	if chart == nil {
		return nil, fieldErr(c.path, at+".lookup", noSuchChart(def.text["lookup"]))
	}
	for _, name := range slices.Sorted(maps.Keys(def.keys)) {
		if !slices.ContainsFunc(chart.Keys, func(k ChartKey) bool { return k.Name == name }) {
			return nil, fieldErr(c.path, at+".keys."+name, fmt.Sprintf("chart %q has no key %q", chart.ID, name))
		}
	}
	step := LookupStep{Chart: chart.ID, Word: def.text["word"], Numbers: def.numbers}
	for _, key := range chart.Keys {
		field := at + ".keys." + key.Name
		written, given := def.keys[key.Name]
		if !given {
			return nil, fieldErr(c.path, field, fmt.Sprintf("must be set: chart %q is looked up by key %q", chart.ID, key.Name))
		}
		held, err := c.lookupKey(field, chart, key, written)
		if err != nil {
			return nil, err
		}
		step.Keys = append(step.Keys, held)
	}
	return step, c.bindAnswer(at, chart, step)
}

// lookupKey reads written as the kind of key says. Keep these ifs, never a
// switch (tools/mutation-scope.md).
func (c *compiler) lookupKey(field string, chart *Chart, key ChartKey, written string) (LookupKey, error) {
	out := LookupKey{Name: key.Name}
	var err error
	if key.Number {
		out.Number, err = c.expr(field, written, holdsNeither)
		return out, err
	}
	if key.Category != "" {
		var category *Property
		if out.Category, category, err = c.category(field, written); err != nil {
			return out, err
		}
		if category.Key != key.Category {
			return out, fieldErr(c.path, field, fmt.Sprintf("reads category %q, and key %q of chart %q is of category %q", category.Key, key.Name, chart.ID, key.Category))
		}
		return out, nil
	}
	if !isValidIdentName(written) {
		return out, fieldErr(c.path, field, fmt.Sprintf("gives %q, and a key of the chart's own words is given by the bare name of a label an earlier step bound", written))
	}
	held, err := c.read(field, written, aLabel)
	if err != nil {
		return out, err
	}
	for _, label := range held.labels {
		if !slices.Contains(key.Words, label) {
			return out, fieldErr(c.path, field, fmt.Sprintf("reads %q, which can hold %q, and key %q of chart %q lists no such word", written, label, key.Name, chart.ID))
		}
	}
	out.Label = written
	return out, nil
}

// bindAnswer binds the word and the numbers step takes of chart's answer.
func (c *compiler) bindAnswer(at string, chart *Chart, step LookupStep) error {
	if chart.Word && step.Word == "" {
		return fieldErr(c.path, at+".word", fmt.Sprintf("must be set: chart %q answers a word", chart.ID))
	}
	if !chart.Word && step.Word != "" {
		return fieldErr(c.path, at+".word", fmt.Sprintf("chart %q answers no word", chart.ID))
	}
	names := slices.Sorted(maps.Keys(step.Numbers))
	for _, name := range names {
		if !slices.Contains(chart.Numbers, name) {
			return fieldErr(c.path, at+".numbers."+name, fmt.Sprintf("chart %q answers no number %q", chart.ID, name))
		}
	}
	if chart.Word {
		if err := c.bind(at+".word", step.Word, boundName{kind: aLabel, labels: chart.Labels}); err != nil {
			return err
		}
	}
	for _, name := range names {
		if err := c.bind(at+".numbers."+name, step.Numbers[name], boundName{kind: aNumber}); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) bands(at string, def stepDef) (Step, error) {
	if _, err := c.read(at+".of", def.text["of"], aNumber); err != nil {
		return nil, err
	}
	var labels []string
	for _, band := range def.bands {
		labels = appendNew(labels, band.Label)
	}
	step := BandsStep{Bands: def.bands, Last: def.last, Of: def.text["of"], As: def.text["as"]}
	return step, c.bind(at+".as", step.As, boundName{kind: aLabel, labels: appendNew(labels, def.last)})
}

// appendNew is labels with each of more it does not hold yet.
func appendNew(labels []string, more ...string) []string {
	for _, label := range more {
		if !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	return labels
}

// VTT-1397.
func (c *compiler) outcome(at string, def stepDef) (Step, error) {
	if !c.inLap {
		return nil, fieldErr(c.path, at+".outcome", "stands outside an each over targets")
	}
	if _, err := c.read(at+".outcome", def.text["outcome"], aLabel); err != nil {
		return nil, err
	}
	from, err := c.read(at+".from", def.text["from"], aNumber)
	if err != nil {
		return nil, err
	}
	if from.kind != aRolledNumber && !from.fromReading {
		return nil, fieldErr(c.path, at+".from", fmt.Sprintf("reads %q, which neither a roll step nor a let holding a reading bound", def.text["from"]))
	}
	return OutcomeStep{Outcome: def.text["outcome"], From: def.text["from"]}, nil
}

func (c *compiler) scopeIn(field, word string) (Scope, error) {
	if word != scopeName(ScopeTarget) {
		return ScopeCaster, nil
	}
	if !c.inLap {
		return ScopeCaster, fieldErr(c.path, field, "names the target outside an each over targets")
	}
	return ScopeTarget, nil
}

func (c *compiler) effect(at string, def stepDef) (Step, error) {
	step := EffectStep{Effect: def.kind, Item: def.text["item"], Place: def.text["place"], State: def.text["state"], Entry: def.text["entry"]}
	var err error
	if step.On, err = c.scopeIn(at+".on", def.text["on"]); err != nil {
		return nil, err
	}
	items := map[string]func(string, stepDef, *EffectStep) error{
		EffectChangeItem: c.changeItem, EffectMoveItem: c.moveItem, EffectRemoveItem: c.removeItem, EffectAddItem: c.addItem,
	}
	if compile, item := items[def.kind]; item {
		err := compile(at, def, &step)
		return step, err
	}
	if def.kind != EffectResourceChange {
		step.Condition = substTemplate(def.text["condition"], c.bindings)
		if _, declared := c.rs.Conditions[step.Condition]; !declared {
			return nil, fieldErr(c.path, at+".condition", fmt.Sprintf("references undeclared condition %q", step.Condition))
		}
		return step, nil
	}
	step.Resource = substTemplate(def.text["resource"], c.bindings)
	if err := checkPropertyRef(c.path, at+".resource", step.Resource, PropertyResource, c.types); err != nil {
		return nil, err
	}
	by, err := c.expr(at+".by", def.text["by"], holdsReadings)
	step.By = by
	return step, err
}

// branch compiles one arm for each label its name can hold, and no other
// (VTT-1327), each from the names bound before it.
func (c *compiler) branch(at string, def stepDef) (Step, error) {
	name := def.text["branch"]
	held, err := c.read(at+".branch", name, aLabel)
	if err != nil {
		return nil, err
	}
	for _, label := range slices.Sorted(maps.Keys(def.arms)) {
		if !slices.Contains(held.labels, label) {
			return nil, fieldErr(c.path, at+".arms."+label, fmt.Sprintf("is an arm for %q, which %q cannot hold: it holds %s", label, name, quoted(held.labels)))
		}
	}
	before := c.names
	step := BranchStep{Branch: name}
	var after []map[string]boundName
	for _, label := range held.labels {
		arm, written := def.arms[label]
		if !written {
			return nil, fieldErr(c.path, at+".arms", fmt.Sprintf("holds no arm for %q, which %q can hold", label, name))
		}
		c.names = maps.Clone(before)
		steps, err := c.steps(at+".arms."+label, arm)
		if err != nil {
			return nil, err
		}
		step.Arms = append(step.Arms, Arm{Label: label, Steps: steps})
		after = append(after, c.names)
	}
	c.names = joined(before, after)
	return step, nil
}

func quoted(labels []string) string {
	out := make([]string, 0, len(labels))
	for _, label := range labels {
		out = append(out, fmt.Sprintf("%q", label))
	}
	return strings.Join(out, ", ")
}

// joined is the names bound after a branch: those bound before it, and each
// name an arm bound, on some path only unless every arm bound it alike.
func joined(before map[string]boundName, arms []map[string]boundName) map[string]boundName {
	out := maps.Clone(before)
	for _, arm := range arms {
		for name := range arm {
			if _, known := out[name]; !known {
				out[name] = joinedName(name, arms)
			}
		}
	}
	return out
}

func joinedName(name string, arms []map[string]boundName) boundName {
	out := arms[0][name]
	out.labels, out.forms = nil, nil
	unbound, differ := false, false
	for _, arm := range arms {
		held, bound := arm[name]
		unbound = unbound || !bound || (held.somePath && !held.mixed)
		differ = differ || held.mixed || (bound && held.kind != out.kind)
		out.labels = appendNew(out.labels, held.labels...)
		out.forms = appendNew(out.forms, held.forms...)
		out.dice = out.dice && held.dice
		out.fromReading = out.fromReading && held.fromReading
	}
	out.somePath = unbound || differ
	out.mixed = differ && !unbound
	return out
}

// each compiles the steps of a lap, whose names end with it.
func (c *compiler) each(at string, def stepDef) (Step, error) {
	step := EachStep{Each: def.kind, Ceiling: def.ceiling}
	outer := c.inLap
	if def.kind == EachTarget {
		if c.inLap {
			return nil, fieldErr(c.path, at+".each", "stands inside an each over targets, and an each over targets stands in no other")
		}
		c.inLap = true
	}
	if def.kind == EachCount {
		times, err := c.expr(at+".times", def.text["times"], holdsReadings)
		if err != nil {
			return nil, err
		}
		step.Times = times
	}
	if def.kind == EachChosen {
		step.From = def.text["from"]
		if _, err := c.read(at+".from", step.From, aTarget); err != nil {
			return nil, err
		}
		c.inLap = true
	}
	before := c.names
	c.names = maps.Clone(before)
	steps, err := c.steps(at+".steps", def.steps)
	if err != nil {
		return nil, err
	}
	step.Steps = steps
	for name, held := range c.names {
		if _, known := before[name]; !known {
			held.somePath = true
			before[name] = held
		}
	}
	c.names, c.inLap = before, outer
	return step, nil
}

// call compiles the procedure's steps for this call, with its parameters
// spliced in and names of their own, and binds its result, never its dice
// (VTT-1333, VTT-1334, VTT-1335, VTT-1395).
func (c *compiler) call(at string, def stepDef) (Step, error) {
	id := def.text["call"]
	procedure, declared := c.procedures[id]
	if !declared {
		return nil, fieldErr(c.path, at+".call", undeclaredCall(id))
	}
	bindings, handed, err := c.bound(at+".with", procedure, def.with)
	if err != nil {
		return nil, err
	}
	as, binds := def.text["as"]
	if binds && procedure.result == "" {
		return nil, fieldErr(c.path, at+".as", fmt.Sprintf("binds %q, and procedure %q hands back no result", as, id))
	}
	if !binds && procedure.result != "" {
		return nil, fieldErr(c.path, at+".as", fmt.Sprintf("must bind the result of procedure %q", id))
	}
	inner := fmt.Sprintf("%s.call(%s)", at, id)
	outerBindings, outerNames := c.bindings, c.names
	c.bindings, c.names = bindings, map[string]boundName{}
	for name := range handed {
		c.names[name] = boundName{kind: aRolledNumber, dice: true}
	}
	steps, err := c.steps(inner+".steps", procedure.steps)
	own := c.names
	c.bindings, c.names = outerBindings, outerNames
	if err != nil {
		return nil, err
	}
	step := CallStep{Call: id, With: handed, Steps: steps, Result: procedure.result, As: as}
	if !binds {
		return step, nil
	}
	result, bound := own[procedure.result]
	if !bound || result.somePath {
		return nil, fieldErr(c.path, inner+".result", fmt.Sprintf("result %q is not bound on every path of procedure %q", procedure.result, id))
	}
	if result.kind == aText {
		return nil, fieldErr(c.path, inner+".result", fmt.Sprintf("result %q holds %s", procedure.result, kindNames[aText]))
	}
	result.dice = false
	return step, c.bind(at+".as", as, result)
}

// bound answers what each parameter of procedure splices in for with, or is
// handed, and refuses one it does not declare or leaves unbound (VTT-1333).
func (c *compiler) bound(field string, procedure *procedureDef, with map[string]string) (spliced, handed map[string]string, err error) {
	for _, name := range slices.Sorted(maps.Keys(with)) {
		if _, declared := procedure.params[name]; !declared {
			return nil, nil, fieldErr(c.path, field+"."+name, fmt.Sprintf("procedure %q declares no parameter %q", procedure.id, name))
		}
	}
	spliced = make(map[string]string, len(procedure.params))
	for _, name := range slices.Sorted(maps.Keys(procedure.params)) {
		written, has := with[name]
		if !has {
			return nil, nil, fieldErr(c.path, field+"."+name, fmt.Sprintf("must be set: procedure %q declares parameter %q", procedure.id, name))
		}
		written = substTemplate(written, c.bindings)
		if procedure.params[name] == paramRoll {
			if written == "" {
				return nil, nil, fieldErr(c.path, field+"."+name, mustBeText)
			}
			if !isValidIdentName(written) {
				return nil, nil, fieldErr(c.path, field+"."+name, fmt.Sprintf("hands a roll as %q, and a roll is handed by the bare name that holds it", written))
			}
			if err := c.readDice(field+"."+name, written); err != nil {
				return nil, nil, err
			}
			if handed == nil {
				handed = map[string]string{}
			}
			handed[name] = written
			continue
		}
		text, err := c.parameter(field+"."+name, procedure.params[name], written)
		if err != nil {
			return nil, nil, err
		}
		spliced[name] = text
	}
	return spliced, handed, nil
}

// parameter holds written to kind and answers what is spliced in for it.
// Keep these ifs, never a switch (tools/mutation-scope.md).
func (c *compiler) parameter(field, kind, written string) (string, error) {
	if written == "" {
		return "", fieldErr(c.path, field, mustBeText)
	}
	if kind == paramExpr {
		return c.exprParameter(field, written)
	}
	if !isValidIdentName(written) {
		return "", fieldErr(c.path, field, fmt.Sprintf("%q must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$", written))
	}
	if kind != paramCondition {
		return written, checkPropertyRef(c.path, field, written, kind, c.types)
	}
	if _, declared := c.rs.Conditions[written]; !declared {
		return "", fieldErr(c.path, field, fmt.Sprintf("references undeclared condition %q", written))
	}
	return written, nil
}

// Splice an expr in parentheses, and never one that reads a name: spliced
// in, it would read a name of the procedure's (VTT-1335).
func (c *compiler) exprParameter(field, written string) (string, error) {
	e, err := Parse(written)
	if err != nil {
		return "", fieldErr(c.path, field, fmt.Sprintf("invalid expression: %v", err))
	}
	if err := sumOutsideAPart(c.path, field, e); err != nil {
		return "", err
	}
	if names := e.Names(); len(names) > 0 {
		return "", fieldErr(c.path, field, fmt.Sprintf("reads $%s, and a procedure reads none of its caller's names", names[0]))
	}
	return "(" + written + ")", nil
}
