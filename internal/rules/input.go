package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// The kinds an InputStep's Input names (VTT-1503).
const (
	InputOne     = "one"
	InputSeveral = "several"
	InputNumber  = "number"
	InputTarget  = "target"
	InputRuling  = "ruling"
	InputText    = "text"
	InputItem    = "item"
)

// Whom an InputStep asks beside the caster and the lap's target.
const askDM = "dm"

// Whom a target may be chosen among.
const (
	amongOthers = "others"
	amongAny    = "any"
)

// The labels an option of a several is bound to.
const (
	optionChosen = "chosen"
	optionLeft   = "left"
)

// maxTextBytes mirrors internal/engine's bound on free text (SPEC-018).
const maxTextBytes = 8192

// Sees answers whether the actor askedID perceives the actor targetID.
type Sees func(askedID, targetID string) bool

// plain is a refusal in the words a participant reads.
type plain string

func (p plain) Error() string { return string(p) }

const (
	notAChoice     plain = "That is not one of the choices."
	chosenTwice    plain = "A choice can be made once."
	overBudget     plain = "That costs more than there is to spend."
	notChoosable   plain = "That target cannot be chosen."
	nothingWritten plain = "Write something."
	textTooLong    plain = "That text is too long."
)

// ErrUnfinishable refuses a reply to a use whose recorded dice or replies the
// ruleset's steps no longer read as they did.
const ErrUnfinishable plain = "This ability can no longer be finished as it began. The DM can break it off."

// errAsked ends a run at a question with no reply, and is no refusal.
var errAsked = errors.New("rules: resolve: asked")

// asksFor is what a reply of each kind holds, as a refusal says it.
var asksFor = map[string]string{
	InputOne: "one of its choices", InputRuling: "one of its choices", InputSeveral: "choices",
	InputNumber: "a number", InputTarget: "a target", InputText: "text", InputItem: "an item",
}

var questionKinds = map[string]vttv1.Question_Kind{
	InputOne: vttv1.Question_KIND_ONE, InputSeveral: vttv1.Question_KIND_SEVERAL,
	InputNumber: vttv1.Question_KIND_NUMBER, InputTarget: vttv1.Question_KIND_TARGET,
	InputRuling: vttv1.Question_KIND_RULING, InputText: vttv1.Question_KIND_TEXT,
	InputItem: vttv1.Question_KIND_ITEM,
}

// ResolveSeen is Resolve, offering a player's character only targets sees
// says it perceives. Stamp the use's id on the UseAsked it answers.
func ResolveSeen(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng Roller, sees Sees) ([]*vttv1.Envelope, error) {
	return resolve(rs, st, cmd, rng, terms{sees: sees})
}

// Continue runs waiting again from its first step on what the log recorded
// and given, the reply to its open question, and answers the UseReplied and
// what follows it, or an error and none (VTT-1442, VTT-1443, VTT-1444). Pass
// ownTeamAlone for a player, as to AimFault.
func Continue(rs *Ruleset, st *engine.State, waiting *vttv1.UseAsked, given *vttv1.Given,
	rng Roller, sees Sees, ownTeamAlone bool,
) ([]*vttv1.Envelope, error) {
	soFar := waiting.GetSoFar()
	cmd := &vttv1.UseAbility{
		ActorId: soFar.GetActorId(), AbilityId: soFar.GetAbilityId(),
		TargetIds: soFar.GetTargetIds(), ReferenceId: soFar.GetReferenceId(),
	}
	given = proto.Clone(given).(*vttv1.Given)
	given.Ordinal, given.Name, given.ChosenNames = waiting.GetQuestion().GetOrdinal(), waiting.GetQuestion().GetName(), nil
	dice := &recordedDice{inner: rng}
	for _, roll := range soFar.GetRolls() {
		dice.faces, dice.sides = append(dice.faces, roll.GetResults()...), append(dice.sides, roll.GetSides()...)
	}
	resumed := &resumption{waiting: waiting, reply: given, dice: dice, ownTeamAlone: ownTeamAlone}
	events, err := resolve(rs, st, cmd, dice, terms{sees: sees, resumed: resumed})
	if err != nil {
		return nil, err
	}
	untold := events[0].GetUseAsked().GetSoFar().GetUntoldActorIds()
	if asked := events[0].GetUseAsked(); asked != nil {
		asked.UseId = waiting.GetUseId()
		asked.Given = append(slices.Clone(waiting.GetGiven()), given)
	}
	if used := events[0].GetAbilityUsed(); used != nil {
		used.UseId = waiting.GetUseId()
		untold = used.GetUntoldActorIds()
	}
	replied := &vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{
		UseReplied: &vttv1.UseReplied{UseId: waiting.GetUseId(), Given: given, UntoldActorIds: slices.Clone(untold)},
	}}
	return append([]*vttv1.Envelope{replied}, events...), nil
}

// terms is how a run meets an input.
type terms struct {
	sees Sees
	// resumed is what the log recorded of the use, or nil for a new one.
	resumed *resumption
	// rehearsing binds at every input what it would take in the pass named by
	// take, and holds in most how many passes the widest input needs.
	rehearsing bool
	take       int
	most       *int
}

// resumption is a waiting use, and the reply that carries it on.
type resumption struct {
	waiting      *vttv1.UseAsked
	reply        *vttv1.Given
	dice         *recordedDice
	ownTeamAlone bool
}

// recordedDice hands out the faces recorded before the open question, each
// for a die of its recorded size, and rolls through inner once live
// (VTT-1443).
type recordedDice struct {
	inner        Roller
	faces, sides []int32
	live, unfit  bool
}

func (d *recordedDice) Roll(n, sides int) ([]int, int) {
	if d.live {
		return d.inner.Roll(n, sides)
	}
	out, total := make([]int, n), 0
	for i := range out {
		if len(d.faces) == 0 || int(d.sides[0]) != sides {
			d.unfit = true
			return out, total
		}
		out[i] = int(d.faces[0])
		total += out[i]
		d.faces, d.sides = d.faces[1:], d.sides[1:]
	}
	return out, total
}

// unfit reports whether the use's recorded dice met a step they do not fit.
func (r *resolveState) unfit() bool { return r.resumed != nil && r.resumed.dice.unfit }

// openOrdinal is the input r's reply is to, or 0 for a new use.
func (r *resolveState) openOrdinal() int32 {
	if r.resumed == nil {
		return 0
	}
	return r.resumed.waiting.GetQuestion().GetOrdinal()
}

// --- the form (VTT-1503) ---

// optionDef is one option of an input as a file writes it.
type optionDef struct {
	label, name, cost string
	when              *comparisonDef
}

type comparisonDef struct {
	value, is, against string
}

// decodeInputField reads the field key when only an input holds it.
func (s *stepDef) decodeInputField(path, field, key string, raw json.RawMessage) (bool, error) {
	if key == "options" {
		return true, s.decodeOptions(path, field, raw)
	}
	if key == "range" {
		s.reach = raw
		return true, nil
	}
	if key == "places" || key == "forms" {
		into := map[string]*[]string{"places": &s.places, "forms": &s.forms}[key]
		return true, namesField(path, field, raw, into)
	}
	if key == "aim_at" {
		if json.Unmarshal(raw, &s.aimAt) != nil || s.aimAt == nil {
			return true, fieldErr(path, field, "must be a list of "+relationWords)
		}
		return true, nil
	}
	if key == "none" && s.kind == InputNumber {
		if json.Unmarshal(raw, &s.noneNumber) != nil || s.noneNumber == nil {
			return true, fieldErr(path, field, wholeNumber)
		}
		return true, nil
	}
	return false, nil
}

// namesField reads raw as a list of names, at least one and none twice.
func namesField(path, field string, raw json.RawMessage, into *[]string) error {
	if json.Unmarshal(raw, into) != nil || *into == nil {
		return fieldErr(path, field, "must be a list of names")
	}
	if len(*into) == 0 {
		return fieldErr(path, field, "must not be empty")
	}
	for i, name := range *into {
		if slices.Contains((*into)[:i], name) {
			return fieldErr(path, fmt.Sprintf("%s[%d]", field, i), fmt.Sprintf("names %q twice", name))
		}
	}
	return nil
}

// optionFields is the fields of an option of each kind that has options.
var optionFields = map[string]fieldSet{
	InputOne:     {of: "an option", required: []string{"label", "name"}, optional: []string{"if"}},
	InputRuling:  {of: "an option", required: []string{"label", "name"}, optional: []string{"if"}},
	InputSeveral: {of: "an option", required: []string{"as", "name", "cost"}, optional: []string{"if"}},
}

func (s *stepDef) decodeOptions(path, field string, raw json.RawMessage) error {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil {
		return fieldErr(path, field, "must be a list of options")
	}
	if len(list) == 0 {
		return fieldErr(path, field, "must not be empty")
	}
	for i, item := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		fields, err := objectFields(path, at, item, "must be an object holding one option", optionFields[s.kind])
		if err != nil {
			return err
		}
		option, err := decodeOption(path, at, fields)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(s.options, func(o optionDef) bool { return o.label == option.label }) {
			return fieldErr(path, at, fmt.Sprintf("is written twice: %q is one option", option.label))
		}
		s.options = append(s.options, option)
	}
	return nil
}

func decodeOption(path, at string, fields map[string]json.RawMessage) (optionDef, error) {
	var out optionDef
	texts := map[string]*string{"label": &out.label, "as": &out.label, "name": &out.name, "cost": &out.cost}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		into, text := texts[key]
		if !text {
			continue
		}
		var err error
		if *into, err = textField(path, at+"."+key, fields[key]); err != nil {
			return out, err
		}
		if key == "label" {
			err = checkLabel(path, at+"."+key, *into)
		}
		if key == "as" {
			err = checkLabelText(path, at+"."+key, *into)
		}
		if key == "name" {
			err = checkWording(path, at+"."+key, *into)
		}
		if err != nil {
			return out, err
		}
	}
	written, conditioned := fields["if"]
	if !conditioned {
		return out, nil
	}
	var err error
	out.when, err = decodeComparison(path, at+".if", written)
	return out, err
}

func decodeComparison(path, at string, raw json.RawMessage) (*comparisonDef, error) {
	fields, err := objectFields(path, at, raw, "must be an object holding one comparison",
		fieldSet{of: "a comparison", required: []string{"value", "is", "against"}})
	if err != nil {
		return nil, err
	}
	out := &comparisonDef{}
	for _, held := range []struct {
		key  string
		into *string
	}{{"value", &out.value}, {"is", &out.is}, {"against", &out.against}} {
		if *held.into, err = textField(path, at+"."+held.key, fields[held.key]); err != nil {
			return nil, err
		}
	}
	return out, checkComparison(path, at+".is", out.is)
}

// objectFields reads raw as an object of set's fields, each written once.
func objectFields(path, at string, raw json.RawMessage, shape string, set fieldSet) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, fieldErr(path, at, shape)
	}
	if key, twice := duplicateKey(raw); twice {
		return nil, fieldErr(path, at+"."+key, "is written twice: "+set.of+" holds a field once")
	}
	return fields, checkFields(path, at, fields, "", set)
}

// checkWording holds words the table reads to the bound on a name, and to be
// written as they are.
func checkWording(path, field, words string) error {
	if len(words) > maxNameBytes {
		return fieldErr(path, field, fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(words)))
	}
	if placeholderRe.MatchString(words) {
		return fieldErr(path, field, "holds a {placeholder}, and words the table reads are written as they are")
	}
	return nil
}

// optionTexts calls visit on every expression s's options hold.
func (s *stepDef) optionTexts(at string, visit func(field, text string) error) error {
	for i, o := range s.options {
		field := fmt.Sprintf("%s.options[%d]", at, i)
		texts := []struct{ field, text string }{{field + ".cost", o.cost}}
		if o.when != nil {
			texts = append(texts, struct{ field, text string }{field + ".if.value", o.when.value},
				struct{ field, text string }{field + ".if.against", o.when.against})
		}
		for _, held := range texts {
			if err := visit(held.field, held.text); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- compiling ---

// input compiles def by its kind's method: no switch (tools/mutation-scope.md).
func (c *compiler) input(at string, def stepDef) (Step, error) {
	step := InputStep{Input: def.kind, Ask: def.text["ask"], Question: def.text["question"], As: def.text["as"]}
	if step.Ask == scopeName(ScopeTarget) && !c.inLap {
		return nil, fieldErr(c.path, at+".ask", "asks the target outside an each over targets")
	}
	if step.Input == InputRuling && step.Ask != askDM {
		return nil, fieldErr(c.path, at+".ask", `must be "dm": a ruling is the DM's`)
	}
	forms := map[string]func(string, stepDef, *InputStep) (boundName, error){
		InputOne: c.choice, InputRuling: c.choice, InputSeveral: c.several,
		InputNumber: c.inputNumber, InputTarget: c.inputTarget, InputText: c.inputText,
		InputItem: c.inputItem,
	}
	held, err := forms[step.Input](at, def, &step)
	if err != nil || step.Input == InputSeveral {
		return step, err
	}
	return step, c.bind(at+".as", step.As, held)
}

// options compiles every option's cost and condition.
func (c *compiler) options(at string, def stepDef, step *InputStep) error {
	for i, o := range def.options {
		field := fmt.Sprintf("%s.options[%d]", at, i)
		option := InputOption{Label: o.label, Name: o.name}
		var err error
		if step.Input == InputSeveral {
			if option.Cost, err = c.expr(field+".cost", o.cost, holdsNeither); err != nil {
				return err
			}
		}
		if o.when != nil {
			option.If = &Comparison{Is: o.when.is}
			if option.If.Value, err = c.expr(field+".if.value", o.when.value, holdsNeither); err != nil {
				return err
			}
			if option.If.Against, err = c.expr(field+".if.against", o.when.against, holdsNeither); err != nil {
				return err
			}
		}
		step.Options = append(step.Options, option)
	}
	return nil
}

func (c *compiler) choice(at string, def stepDef, step *InputStep) (boundName, error) {
	if err := c.options(at, def, step); err != nil {
		return boundName{}, err
	}
	var labels []string
	always := false
	for _, o := range step.Options {
		labels = appendNew(labels, o.Label)
		always = always || o.If == nil
	}
	none, set := def.text["none"]
	if always && set {
		return boundName{}, fieldErr(c.path, at+".none", "must not be set: an option with no if is always offered")
	}
	if !always && !set {
		return boundName{}, fieldErr(c.path, at+".none", "must be set: every option has an if, and it is the label bound when none is offered")
	}
	if set {
		step.None, labels = none, appendNew(labels, none)
	}
	return boundName{kind: aLabel, labels: labels}, nil
}

// several binds a label under each option's own name.
func (c *compiler) several(at string, def stepDef, step *InputStep) (boundName, error) {
	var err error
	if step.Budget, err = c.expr(at+".budget", def.text["budget"], holdsNeither); err != nil {
		return boundName{}, err
	}
	if err := c.options(at, def, step); err != nil {
		return boundName{}, err
	}
	for i, o := range step.Options {
		held := boundName{kind: aLabel, labels: []string{optionChosen, optionLeft}}
		if err := c.bind(fmt.Sprintf("%s.options[%d].as", at, i), o.Label, held); err != nil {
			return boundName{}, err
		}
	}
	return boundName{}, nil
}

func (c *compiler) inputNumber(at string, def stepDef, step *InputStep) (boundName, error) {
	held := boundName{kind: aNumber}
	var err error
	if step.AtLeast, err = c.expr(at+".at_least", def.text["at_least"], holdsNeither); err != nil {
		return held, err
	}
	if step.AtMost, err = c.expr(at+".at_most", def.text["at_most"], holdsNeither); err != nil {
		return held, err
	}
	step.NoneNumber = def.noneNumber
	if !step.AtLeast.constant() || !step.AtMost.constant() {
		if step.NoneNumber == nil {
			return held, fieldErr(c.path, at+".none", "must be set: the range can be empty, and it is the number bound then")
		}
		return held, nil
	}
	if step.NoneNumber != nil {
		return held, fieldErr(c.path, at+".none", "must not be set: the range is written and never empty")
	}
	low, err := Eval(step.AtLeast, EvalContext{}, nil)
	if err != nil {
		return held, fieldErr(c.path, at+".at_least", err.Error())
	}
	high, err := Eval(step.AtMost, EvalContext{}, nil)
	if err != nil {
		return held, fieldErr(c.path, at+".at_most", err.Error())
	}
	if low > high {
		return held, fieldErr(c.path, at+".at_most", "must be at least at_least")
	}
	return held, nil
}

// constant reports whether e reads nothing.
func (e *Expr) constant() bool {
	return len(e.ScopedRefs()) == 0 && len(e.Names()) == 0 && len(e.lookups()) == 0
}

func (c *compiler) inputTarget(at string, def stepDef, step *InputStep) (boundName, error) {
	held := boundName{kind: aTarget}
	var err error
	if step.Range, step.RangeFrom, err = c.reach(at+".range", def.reach); err != nil {
		return held, err
	}
	step.Among = def.text["among"]
	step.AimAt, err = loadAimAt(c.path, at+".aim_at", def.aimAt, c.rs.AimByTeam)
	return held, err
}

func (c *compiler) inputText(string, stepDef, *InputStep) (boundName, error) {
	return boundName{kind: aText}, nil
}

func (c *compiler) inputItem(at string, def stepDef, step *InputStep) (boundName, error) {
	held := boundName{kind: anItem, forms: def.forms}
	var err error
	if step.Sheet, err = c.scopeIn(at+".sheet", def.text["sheet"]); err != nil {
		return held, err
	}
	step.Places, step.Forms = def.places, def.forms
	var holdable []string
	for i, key := range def.places {
		place, err := c.entryPlace(fmt.Sprintf("%s.places[%d]", at, i), key)
		if err != nil {
			return held, err
		}
		holdable = appendNew(holdable, place.Forms...)
	}
	for i, form := range def.forms {
		if !slices.Contains(holdable, form) {
			return held, fieldErr(c.path, fmt.Sprintf("%s.forms[%d]", at, i), fmt.Sprintf("names form %q, which none of its places holds", form))
		}
	}
	if len(held.forms) == 0 {
		held.forms = holdable
	}
	c.picked = c.picked || (step.Sheet == ScopeTarget && step.Ask != scopeName(ScopeTarget))
	return held, nil
}

// --- running ---

func (s InputStep) title() string { return fmt.Sprintf("input %q", s.Question) }

// run counts every input it reaches, one that asks nothing included: a
// resumed use tells by the count which of them were asked.
func (s InputStep) run(r *resolveState) error {
	r.reached++
	q, err := s.question(r)
	if err != nil {
		return err
	}
	if r.rehearsing {
		return s.pick(r, q)
	}
	open := r.openOrdinal()
	if r.reached > open {
		if !offers(q) {
			return s.bindNone(r)
		}
		r.asked = q
		return errAsked
	}
	if r.reached == open {
		dice := r.resumed.dice
		if len(dice.faces) > 0 || q.GetKind() != r.resumed.waiting.GetQuestion().GetKind() || q.GetName() != r.resumed.reply.GetName() {
			return ErrUnfinishable
		}
		dice.live = true
		if err := s.judge(r, q, r.resumed.reply); err != nil {
			return err
		}
		return s.bind(r, r.resumed.reply)
	}
	return s.recorded(r, q)
}

// recorded binds the reply the log holds for this input, or what stands for
// none. Never judge a recorded target again by sight or team, nor an item by
// sight or place: who plays the character asked may have changed since.
func (s InputStep) recorded(r *resolveState, q *vttv1.Question) error {
	given := r.resumed.waiting.GetGiven()
	at := slices.IndexFunc(given, func(g *vttv1.Given) bool { return g.GetOrdinal() == r.reached })
	if at < 0 {
		return s.bindNone(r)
	}
	g := proto.Clone(given[at]).(*vttv1.Given)
	known := s.Input == InputTarget && r.st.Actors[g.GetTargetId()] != nil
	if s.Input == InputItem {
		ref := r.referencesOf(q.GetSheetActorId())[g.GetReferenceId()]
		known = ref != nil && s.takes(r, ref)
	}
	if g.GetName() != s.As || (!known && s.judge(r, q, g) != nil) {
		return ErrUnfinishable
	}
	return s.bind(r, g)
}

// offers reports whether q leaves its asker anything to reply with.
func offers(q *vttv1.Question) bool {
	if q.GetKind() == vttv1.Question_KIND_NUMBER {
		return q.GetAtLeast().GetValue() <= q.GetAtMost().GetValue()
	}
	if q.GetKind() == vttv1.Question_KIND_TARGET {
		return len(q.GetTargetIds()) > 0
	}
	if q.GetKind() == vttv1.Question_KIND_ITEM {
		return len(q.GetItems()) > 0
	}
	return q.GetKind() == vttv1.Question_KIND_TEXT || len(q.GetOptions()) > 0
}

// question works out everything s asks as the use has left the table.
func (s InputStep) question(r *resolveState) (*vttv1.Question, error) {
	q := &vttv1.Question{
		Ordinal: r.reached, Name: s.As, Kind: questionKinds[s.Input], Wording: s.Question, AboutTargetId: r.target,
	}
	if s.Ask != askDM {
		asked, err := r.actorOn(s.title(), scopeOf(s.Ask))
		if err != nil {
			return nil, err
		}
		q.AskedActorId = asked
	}
	var err error
	for _, o := range s.Options {
		if err := s.offer(r, q, o); err != nil {
			return nil, err
		}
	}
	for _, held := range []struct {
		noun string
		e    *Expr
		into **vttv1.Question_Figure
	}{{"budget", s.Budget, &q.Budget}, {"at_least", s.AtLeast, &q.AtLeast}, {"at_most", s.AtMost, &q.AtMost}} {
		if held.e == nil {
			continue
		}
		figure, err := s.figure(r, held.noun, held.e)
		if err != nil {
			return nil, err
		}
		*held.into = figure
	}
	if s.Input == InputTarget {
		q.TargetIds = s.choosable(r, q.GetAskedActorId())
		q.AimsAtEnemy = r.rs.AimByTeam && slices.Contains(s.AimAt, Enemy)
	}
	if s.Input == InputItem {
		if q.SheetActorId, err = r.actorOn(s.title(), s.Sheet); err != nil {
			return nil, err
		}
		q.Items = s.offered(r, q.GetAskedActorId(), q.GetSheetActorId())
	}
	return q, nil
}

func scopeOf(ask string) Scope {
	if ask == scopeName(ScopeTarget) {
		return ScopeTarget
	}
	return ScopeCaster
}

func (s InputStep) figure(r *resolveState, noun string, e *Expr) (*vttv1.Question_Figure, error) {
	v, made, err := r.evalStep(s.title(), e)
	if err != nil {
		return nil, err
	}
	value, err := r.fits(s.title(), noun, v)
	return &vttv1.Question_Figure{Value: value, Operands: made.operands}, err
}

// offer adds o to q when its condition holds, and what the condition read
// either way (VTT-1445).
func (s InputStep) offer(r *resolveState, q *vttv1.Question, o InputOption) error {
	if o.If != nil {
		value, err := s.figure(r, "condition", o.If.Value)
		if err != nil {
			return err
		}
		against, err := s.figure(r, "condition", o.If.Against)
		if err != nil {
			return err
		}
		q.Conditions = append(append(q.Conditions, value.GetOperands()...), against.GetOperands()...)
		if !comparisons[o.If.Is](value.GetValue(), against.GetValue()) {
			return nil
		}
	}
	// Keep the cost after the condition, which may be there to guard it.
	option := &vttv1.Question_Option{Label: o.Label, Name: o.Name}
	if o.Cost != nil {
		cost, err := s.figure(r, "cost", o.Cost)
		if err != nil {
			return err
		}
		if cost.GetValue() < 0 {
			return r.refused(s.title(), fmt.Errorf("option %q costs less than nothing", o.Label))
		}
		option.Cost = cost
	}
	q.Options = append(q.Options, option)
	return nil
}

// teamFault refuses id to askedID by team. Judge for a player by own team
// alone, and by none beside a caster of another team: a name left out would
// tell who stands on that team, or how two teams stand (SPEC-031).
func (s InputStep) teamFault(r *resolveState, askedID, id string, player bool) error {
	if !r.rs.AimByTeam {
		return nil
	}
	if rel, _ := RelationOf(r.st, askedID, r.casterID); player && rel != OwnTeam {
		return nil
	}
	return aimFault(r.st, r.abilityName, s.AimAt, r.casterID, id, player)
}

// choosable is every actor s offers askedID, in the order of their ids.
func (s InputStep) choosable(r *resolveState, askedID string) []string {
	var out []string
	for _, id := range slices.Sorted(maps.Keys(r.st.Actors)) {
		if !r.perceives(askedID, id) || !s.inReach(r, id) {
			continue
		}
		if s.teamFault(r, askedID, id, r.played(askedID)) != nil {
			continue
		}
		out = append(out, id)
	}
	return out
}

// offered is the items on sheetID's sheet that s offers askedID, by place and
// then by id. Go by who is asked, never by who replies (VTT-1505).
func (s InputStep) offered(r *resolveState, askedID, sheetID string) []*vttv1.Question_Item {
	restricted := r.played(askedID) && askedID != sheetID
	if restricted && !r.perceives(askedID, sheetID) {
		return nil
	}
	refs := r.referencesOf(sheetID)
	var out []*vttv1.Question_Item
	for _, place := range s.Places {
		if restricted && !r.rs.Place(place).OthersMayChoose {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(refs)) {
			if ref := refs[id]; ref.GetPlace() == place && s.takes(r, ref) {
				out = append(out, &vttv1.Question_Item{ReferenceId: id, EntryId: ref.GetEntryId(),
					Name: r.rs.Catalogue[ref.GetEntryId()].Name, Place: place})
			}
		}
	}
	return out
}

// takes reports whether the item ref is of a form s can offer.
func (s InputStep) takes(r *resolveState, ref *vttv1.Reference) bool {
	form := r.rs.Catalogue[ref.GetEntryId()].Form
	if len(s.Forms) > 0 {
		return slices.Contains(s.Forms, form)
	}
	return slices.ContainsFunc(s.Places, func(key string) bool { return slices.Contains(r.rs.Place(key).Forms, form) })
}

func (r *resolveState) played(actorID string) bool {
	return r.st.Actors[actorID].GetKind() == vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
}

// perceives reports whether askedID, when a player's character, sees id.
func (r *resolveState) perceives(askedID, id string) bool {
	return r.sees == nil || !r.played(askedID) || r.sees(askedID, id)
}

// inReach reports whether the actor id stands within s's range of the caster
// and is one s chooses among.
func (s InputStep) inReach(r *resolveState, id string) bool {
	if s.Among == amongOthers && (id == r.casterID || slices.Contains(r.targetIDs, id)) {
		return false
	}
	reach := s.Range
	if s.RangeFrom != "" {
		reach = r.item.Values[s.RangeFrom]
	}
	from, placed := findToken(r.st, r.casterID, "")
	if !placed {
		return false
	}
	to, placed := findToken(r.st, id, from.SceneID)
	return placed && chebyshevDistance(from, to) <= reach
}

// judge refuses g when q does not allow it, and writes into g the names of
// what it chose (VTT-1444). Keep these ifs, never a switch
// (tools/mutation-scope.md).
func (s InputStep) judge(r *resolveState, q *vttv1.Question, g *vttv1.Given) error {
	held := map[string]bool{
		InputOne: g.Option != nil, InputSeveral: len(g.Options) > 0, InputNumber: g.Number != nil,
		InputTarget: g.TargetId != nil, InputText: g.Text != nil, InputItem: g.ReferenceId != nil,
	}
	asks := s.Input
	if asks == InputRuling {
		asks = InputOne
	}
	own := held[asks] || asks == InputSeveral
	for kind, set := range held {
		if set && kind != asks {
			own = false
		}
	}
	if !own {
		return plain(fmt.Sprintf("This question asks for %s.", asksFor[s.Input]))
	}
	if s.Input == InputNumber {
		low, high := q.GetAtLeast().GetValue(), q.GetAtMost().GetValue()
		if g.GetNumber() < low || g.GetNumber() > high {
			return plain(fmt.Sprintf("Choose a number from %d to %d.", low, high))
		}
		return nil
	}
	if s.Input == InputTarget {
		return s.judgeTarget(r, q.GetAskedActorId(), g.GetTargetId())
	}
	if s.Input == InputItem {
		at := slices.IndexFunc(q.GetItems(), func(i *vttv1.Question_Item) bool { return i.GetReferenceId() == g.GetReferenceId() })
		if at < 0 {
			return notAChoice
		}
		g.ChosenNames = []string{q.GetItems()[at].GetName()}
		return nil
	}
	if s.Input == InputText {
		if strings.TrimSpace(g.GetText()) == "" {
			return nothingWritten
		}
		if len(g.GetText()) > maxTextBytes {
			return textTooLong
		}
		return nil
	}
	chosen := g.GetOptions()
	if s.Input != InputSeveral {
		chosen = []string{g.GetOption()}
	}
	return judgeOptions(q, g, chosen)
}

func judgeOptions(q *vttv1.Question, g *vttv1.Given, chosen []string) error {
	g.ChosenNames = nil
	var spent int64
	for i, label := range chosen {
		at := slices.IndexFunc(q.GetOptions(), func(o *vttv1.Question_Option) bool { return o.GetLabel() == label })
		if at < 0 {
			return notAChoice
		}
		if slices.Contains(chosen[:i], label) {
			return chosenTwice
		}
		spent += int64(q.GetOptions()[at].GetCost().GetValue())
		g.ChosenNames = append(g.ChosenNames, q.GetOptions()[at].GetName())
	}
	if q.GetBudget() != nil && len(chosen) > 0 && spent > int64(q.GetBudget().GetValue()) {
		return overBudget
	}
	return nil
}

// judgeTarget answers a target the character asked does not perceive as one
// that does not exist, before anything else of it.
func (s InputStep) judgeTarget(r *resolveState, askedID, id string) error {
	if r.st.Actors[id] == nil || !r.perceives(askedID, id) {
		return UnknownTarget(id)
	}
	if !s.inReach(r, id) {
		return notChoosable
	}
	return s.teamFault(r, askedID, id, r.resumed.ownTeamAlone)
}

// bind holds what g gave under s's name, or under each option's.
func (s InputStep) bind(r *resolveState, g *vttv1.Given) error {
	if s.Input == InputSeveral {
		for _, o := range s.Options {
			r.labels[o.Label] = optionLeft
			if slices.Contains(g.GetOptions(), o.Label) {
				r.labels[o.Label] = optionChosen
			}
		}
		return nil
	}
	if s.Input == InputNumber {
		r.numbers[s.As] = g.GetNumber()
		return nil
	}
	if s.Input == InputTarget {
		r.chosen[s.As] = g.GetTargetId()
		r.chosenIDs = appendNew(r.chosenIDs, g.GetTargetId())
		return nil
	}
	if s.Input == InputItem {
		sheet, err := r.actorOn(s.title(), s.Sheet)
		if err != nil {
			return err
		}
		r.picked[s.As] = r.known(standing{actor: sheet, id: g.GetReferenceId()})
		return nil
	}
	if s.Input != InputText {
		r.labels[s.As] = g.GetOption()
	}
	return nil
}

// bindNone binds what stands for a reply when s offers nothing (VTT-1446),
// and refuses a use whose log holds no reply to an s that always asks.
func (s InputStep) bindNone(r *resolveState) error {
	if s.Input == InputSeveral {
		return s.bind(r, &vttv1.Given{})
	}
	if s.Input == InputTarget {
		r.chosen[s.As] = ""
		return nil
	}
	if s.Input == InputItem {
		r.picked[s.As] = noItem
		return nil
	}
	if s.Input == InputNumber && s.NoneNumber != nil {
		r.numbers[s.As] = *s.NoneNumber
		return nil
	}
	if s.None != "" {
		r.labels[s.As] = s.None
		return nil
	}
	return ErrUnfinishable
}

// pick binds what this pass of a rehearsal takes for a reply (VTT-1457).
func (s InputStep) pick(r *resolveState, q *vttv1.Question) error {
	picks := s.picks(q, r.targetIDs[0])
	*r.most = max(*r.most, len(picks))
	g := picks[min(r.take, len(picks)-1)]
	if g == nil {
		return s.bindNone(r)
	}
	return s.bind(r, g)
}

// picks is every reply a rehearsal gives s, nil standing for none asked.
func (s InputStep) picks(q *vttv1.Question, targetID string) []*vttv1.Given {
	var out []*vttv1.Given
	for _, o := range s.Options {
		out = append(out, &vttv1.Given{Option: &o.Label, Options: []string{o.Label}})
	}
	if s.Input == InputNumber && offers(q) {
		out = append(out, &vttv1.Given{Number: &q.AtLeast.Value}, &vttv1.Given{Number: &q.AtMost.Value})
	}
	if s.Input == InputTarget || s.Input == InputText {
		out = append(out, &vttv1.Given{TargetId: &targetID})
	}
	for _, i := range q.GetItems() {
		out = append(out, &vttv1.Given{ReferenceId: &i.ReferenceId})
	}
	if s.Input == InputItem || s.Input == InputSeveral || s.None != "" || s.NoneNumber != nil {
		out = append(out, nil)
	}
	return out
}

func (s InputStep) reads(into *[]Read) {
	add := func(exprs ...*Expr) {
		for _, e := range exprs {
			if e != nil {
				*into = append(*into, Read{Where: s.title(), Expr: e})
			}
		}
	}
	for _, o := range s.Options {
		add(o.Cost)
		if o.If != nil {
			add(o.If.Value, o.If.Against)
		}
	}
	add(s.Budget, s.AtLeast, s.AtMost)
}

// overChosen runs s's steps with the actor From names for their target, or
// not at all when nothing was asked.
func (s EachStep) overChosen(r *resolveState) error {
	outer := r.target
	defer func() { r.target = outer }()
	id, bound := r.chosen[s.From]
	if !bound {
		return r.refused("each chosen", fmt.Errorf("name %q holds no target", s.From))
	}
	if id == "" {
		return nil
	}
	r.target = id
	return r.runAll(s.Steps)
}
