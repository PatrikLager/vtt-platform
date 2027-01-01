package rules_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// talliedItems is itemBase, its forms zulu and yankee keeping tallies, with a
// place papa that holds a zulu once in one of two states, and golf running
// steps at the cost usage.
func talliedItems(t *testing.T, usage any, steps ...any) *itemFixture {
	t.Helper()
	f := itemBase(t)
	for _, form := range asList(f.manifest["forms"]) {
		asMap(form)["tally"] = itemDoc{"name": "drops", "description": "How many it has left."}
	}
	f.manifest["forms"] = append(asList(f.manifest["forms"]),
		formDoc{"key": "xray", "name": "Xray", "description": "A form with no tally.", "properties": []any{"quebec"}})
	f.manifest["places"] = append(asList(f.manifest["places"]),
		placeDoc{"key": "papa", "name": "Papa", "description": "Holds a zulu once.", "forms": []any{"zulu"},
			"others_may_choose": false, "states": []any{"up", "down"}},
		placeDoc{"key": "lone", "name": "Lone", "description": "Holds a zulu once.", "forms": []any{"zulu", "xray"},
			"others_may_choose": false})
	f.entries["whiskey"] = entryDoc{"id": "whiskey", "name": "Whiskey", "description": "An xray.", "form": "xray",
		"values": itemDoc{"quebec": 1}}
	drinkThresholds(f)
	f.abilities["golf"]["usage"], f.abilities["golf"]["procedure"] = usage, steps
	return f
}

// drinkThresholds gives drink these thresholds and no other.
func drinkThresholds(f *itemFixture, thresholds ...any) {
	for _, p := range asList(f.manifest["properties"]) {
		if asMap(p)["key"] == "drink" {
			asMap(p)["thresholds"] = append([]any{}, thresholds...)
		}
	}
}

func changeUsed(fields itemDoc) itemDoc {
	out := itemDoc{"effect": "change_item", "item": "used"}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func moveTo(to, place string) itemDoc {
	return itemDoc{"effect": "move_item", "item": "used", "to": to, "place": place}
}

func addItem(entry, place, tally, on string) itemDoc {
	return itemDoc{"effect": "add_item", "entry": entry, "place": place, "tally": tally, "on": on}
}

var removeUsed = itemDoc{"effect": "remove_item", "item": "used"}

func drops(entry, place, state string, tally int32) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state, Tally: proto.Int32(tally)}
}

// itemTable has ada hold r, an echo in mike with five drops, and bo hold what
// he is given.
func itemTable(bo map[string]*vttv1.Reference) *engine.State {
	st := itemState()
	st.Actors["ada"].References = map[string]*vttv1.Reference{"r": drops("echo", "mike", "", 5)}
	st.Actors["bo"].References = bo
	return st
}

// refLine is a reference event in one line, or the use's other events by type.
func refLine(env *vttv1.Envelope) string {
	line := func(verb, actor, id, rest string, tally *int32) string {
		if tally != nil {
			rest += fmt.Sprintf(" %d", *tally)
		}
		return strings.TrimSpace(fmt.Sprintf("%s %s %s %s", verb, actor, id, rest))
	}
	if p := env.GetReferenceChanged(); p != nil {
		return line("changed", p.GetActorId(), p.GetReferenceId(), strings.TrimSpace(p.GetPlace()+" "+p.GetState()), p.Tally)
	}
	if p := env.GetReferenceAdded(); p != nil {
		r := p.GetReference()
		return line("added", p.GetActorId(), p.GetReferenceId(),
			strings.TrimSpace(r.GetEntryId()+" "+r.GetPlace()+" "+r.GetState()), r.Tally)
	}
	if p := env.GetReferenceRemoved(); p != nil {
		return line("removed", p.GetActorId(), p.GetReferenceId(), "", nil)
	}
	if p := env.GetResourceChanged(); p != nil {
		return fmt.Sprintf("%s %s %+d", p.GetActorId(), p.GetResource(), p.GetDelta())
	}
	if p := env.GetConditionApplied(); p != nil {
		return p.GetActorId() + " is " + p.GetConditionId()
	}
	return ""
}

// useItem runs golf by ada through r at bo, and answers its changes after
// folding each, whole.
func useItem(t *testing.T, rs *rules.Ruleset, st *engine.State) ([]string, error) {
	t.Helper()
	envs, err := rules.Resolve(rs, st, itemUse("golf", "r", "bo"), &queueRoller{})
	if err != nil {
		wantNoEvents(t, envs)
		return nil, err
	}
	var out []string
	for _, env := range envs {
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("the use's own batch does not fold: %v", err)
		}
		if line := refLine(env); line != "" {
			out = append(out, line)
		}
	}
	for _, id := range []string{"ada", "bo"} {
		if f := rs.SheetReferenceFault(st.Actors[id].GetReferences()); f != nil {
			t.Errorf("the use leaves %s with a sheet that does not fit: %s", id, f.Reason)
		}
	}
	return out, nil
}

type itemCase struct {
	usage any
	steps []any
	bo    map[string]*vttv1.Reference
	want  []string
	err   string
}

func runItems(t *testing.T, cases map[string]itemCase) {
	t.Helper()
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			usage := c.usage
			if usage == nil {
				usage = "at_will"
			}
			rs := talliedItems(t, usage, c.steps...).mustLoad(t)
			st := itemTable(c.bo)
			before := proto.Clone(st.Actors["ada"])
			got, err := useItem(t, rs, st)
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf("Resolve = %v, want %q", err, c.err)
				}
				if !proto.Equal(before, st.Actors["ada"]) {
					t.Error("a refused use changed the state")
				}
				return
			}
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("the use made %q (%v), want %q", got, err, c.want)
			}
		})
	}
}

func tallyCost(n int) itemDoc { return itemDoc{"tally": itemDoc{"cost": n}} }

// VTT-1499 VTT-1523
func TestAUseSpendsItsItem(t *testing.T) {
	still := drinkBy("0 * #item.tally")
	runItems(t, map[string]itemCase{
		"one":            {usage: tallyCost(1), steps: itemLap(still), want: []string{"changed ada r mike 4", "bo drink +0"}},
		"the last":       {usage: tallyCost(5), steps: itemLap(still), want: []string{"changed ada r mike 0", "bo drink +0"}},
		"more than left": {usage: tallyCost(6), steps: itemLap(still), err: "Echo has 5 drops left, and Golf takes 6."},
		"spent and then removed": {usage: tallyCost(1), steps: []any{removeUsed},
			want: []string{"changed ada r mike 4", "removed ada r"}},
	})
}

// VTT-1500 VTT-1501
func TestAnAbilityChangesItems(t *testing.T) {
	up := func(step itemDoc) itemDoc { step["state"] = "up"; return step }
	runItems(t, map[string]itemCase{
		"a place and a state":    {steps: []any{changeUsed(itemDoc{"place": "papa", "state": "down"})}, want: []string{"changed ada r papa down 5"}},
		"a tally raised":         {steps: []any{changeUsed(itemDoc{"by": "3"})}, want: []string{"changed ada r mike 8"}},
		"a tally to nothing":     {steps: []any{changeUsed(itemDoc{"by": "0 - 5"})}, want: []string{"changed ada r mike 0"}},
		"a tally below zero":     {steps: []any{changeUsed(itemDoc{"by": "0 - 6"})}, err: "Echo does not have that much left."},
		"all three":              {steps: []any{changeUsed(itemDoc{"place": "papa", "state": "up", "by": "1"})}, want: []string{"changed ada r papa up 6"}},
		"what is so already":     {steps: []any{changeUsed(itemDoc{"place": "mike"}), changeUsed(itemDoc{"by": "0"})}},
		"a state by itself":      {steps: []any{up(moveTo("caster", "papa")), changeUsed(itemDoc{"state": "down"})}, want: []string{"changed ada r papa up 5", "changed ada r papa down 5"}},
		"a state not here":       {steps: []any{changeUsed(itemDoc{"state": "down"})}, err: "Echo cannot be put there."},
		"out of a stated":        {steps: []any{up(moveTo("caster", "papa")), changeUsed(itemDoc{"place": "mike"})}, want: []string{"changed ada r papa up 5", "changed ada r mike 5"}},
		"a removal":              {steps: []any{removeUsed}, want: []string{"removed ada r"}},
		"a change once gone":     {steps: []any{removeUsed, changeUsed(itemDoc{"by": "1"})}, err: "Echo is no longer there."},
		"a move once gone":       {steps: []any{removeUsed, moveTo("caster", "lone")}, err: "Echo is no longer there."},
		"a removal once gone":    {steps: []any{removeUsed, removeUsed}, err: "Echo is no longer there."},
		"a change with no room":  {steps: []any{addItem("echo", "lone", "1", "caster"), changeUsed(itemDoc{"place": "lone"})}, err: "Echo cannot be put there."},
		"a move to a sheet":      {steps: itemLap(moveTo("target", "mike")), want: []string{"removed ada r", "added bo r echo mike 5"}},
		"a move to its own":      {steps: []any{moveTo("caster", "lone")}, want: []string{"changed ada r lone 5"}},
		"a move where held":      {steps: itemLap(moveTo("target", "mike")), bo: map[string]*vttv1.Reference{"r": drops("delta", "mike", "", 1)}, want: []string{"removed ada r", "added bo r-2 echo mike 5"}},
		"a move, two held":       {steps: itemLap(moveTo("target", "mike")), bo: map[string]*vttv1.Reference{"r": drops("delta", "mike", "", 1), "r-2": drops("echo", "lone", "", 1)}, want: []string{"removed ada r", "added bo r-3 echo mike 5"}},
		"a move with no room":    {steps: itemLap(moveTo("target", "lone")), bo: map[string]*vttv1.Reference{"x": drops("echo", "lone", "", 1)}, err: "Echo cannot be put there."},
		"a move and a change":    {steps: itemLap(moveTo("target", "mike"), changeUsed(itemDoc{"by": "0 - 2"})), want: []string{"removed ada r", "added bo r echo mike 5", "changed bo r mike 3"}},
		"there and back":         {steps: itemLap(moveTo("target", "mike"), moveTo("caster", "mike")), bo: map[string]*vttv1.Reference{"r": drops("delta", "mike", "", 1)}, want: []string{"removed ada r", "added bo r-2 echo mike 5", "removed bo r-2", "added ada r-2 echo mike 5"}},
		"an addition":            {steps: itemLap(addItem("foxtrot", "mike", "2 + 1", "target")), want: []string{"added bo foxtrot foxtrot mike 3"}},
		"an addition, held":      {steps: itemLap(addItem("foxtrot", "mike", "0", "target"), addItem("foxtrot", "mike", "1", "target")), want: []string{"added bo foxtrot foxtrot mike 0", "added bo foxtrot-2 foxtrot mike 1"}},
		"an addition, no room":   {steps: []any{addItem("foxtrot", "lone", "1", "caster"), addItem("foxtrot", "lone", "1", "caster")}, err: "Foxtrot cannot be put there."},
		"an addition below 0":    {steps: []any{addItem("foxtrot", "mike", "0 - 1", "caster")}, err: "Foxtrot does not have that much left."},
		"an addition in a state": {steps: []any{up(addItem("echo", "papa", "1", "caster"))}, want: []string{"added ada echo echo papa up 1"}},
		"one of no tally": {steps: []any{itemDoc{"effect": "add_item", "entry": "whiskey", "place": "lone", "on": "caster"}},
			want: []string{"added ada whiskey whiskey lone"}},
	})
}

// VTT-1498 VTT-1502
func TestALaterStepReadsTheChangedItems(t *testing.T) {
	arms := func(hit, miss []any) []any {
		return itemLap(itemDoc{"let": "1", "as": "n"},
			itemDoc{"compare": "n", "is": "equal", "against": "1", "then": "one", "else": "other", "as": "which"},
			itemDoc{"branch": "which", "arms": itemDoc{"one": hit, "other": miss}})
	}
	readGone := "Echo is no longer there."
	runItems(t, map[string]itemCase{
		"the tally after the cost": {usage: tallyCost(2), steps: itemLap(drinkBy("#item.tally")), want: []string{"changed ada r mike 3", "bo drink +3"}},
		"the tally after a move":   {steps: itemLap(moveTo("target", "mike"), changeUsed(itemDoc{"by": "2"}), drinkBy("#item.tally")), want: []string{"removed ada r", "added bo r echo mike 5", "changed bo r mike 7", "bo drink +7"}},
		"the tally once gone":      {steps: itemLap(removeUsed, drinkBy("#item.tally")), err: readGone},
		"the entry once gone":      {steps: itemLap(removeUsed, drinkBy("@item.romeo")), want: []string{"removed ada r", "bo drink +6"}},
		"an arm not taken":         {steps: append(arms([]any{}, []any{removeUsed}), itemLap(drinkBy("#item.tally"))...), want: []string{"bo drink +5"}},
	})

	lone := drinkBy("@target.sum")
	for name, c := range map[string]struct{ steps, want []any }{
		"there and out again": {itemLap(lone, moveTo("target", "lone"), lone, changeUsed(itemDoc{"place": "mike"}), lone),
			[]any{"bo drink +0", "removed ada r", "added bo r echo lone 5", "bo drink +2", "changed bo r mike 5", "bo drink +0"}},
		"there to stay": {itemLap(moveTo("target", "lone"), drinkBy("0")),
			[]any{"removed ada r", "added bo r echo lone 5", "bo drink +0", "bo is dazed-by-ale"}},
	} {
		f := talliedItems(t, "at_will", c.steps...)
		f.manifest["properties"] = append(asList(f.manifest["properties"]), itemDoc{"key": "sum", "type": "derived", "name": "Sum",
			"description": "What lies in lone.", "parts": []any{itemDoc{"name": "Lone", "expression": "sum(lone, quebec)"}}})
		drinkThresholds(f, itemDoc{"when": "@sum", "apply_condition": "dazed-by-ale", "remove_when_false": true})
		got, err := useItem(t, f.mustLoad(t), itemTable(nil))
		if err != nil || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: a derived value and a threshold gave %q (%v), want %q", name, got, err, c.want)
		}
	}
}

// VTT-1501 VTT-1521
func TestRehearsingLeavesAnItemChangeThatDoesNotFitUndone(t *testing.T) {
	full := map[string]*vttv1.Reference{"x": drops("echo", "lone", "", 1)}
	for name, steps := range map[string][]any{
		"no room": itemLap(moveTo("target", "lone"), changeUsed(itemDoc{"by": "1"})),
		"too few": {changeUsed(itemDoc{"by": "0 - 9"}), changeUsed(itemDoc{"by": "1"})},
		"gone":    {removeUsed, removeUsed},
	} {
		rs := talliedItems(t, "at_will", steps...).mustLoad(t)
		if err := rules.Rehearse(rs, itemTable(full), itemUse("golf", "r", "bo"), &queueRoller{}); err != nil {
			t.Errorf("%s: a rehearsal refuses what the table decides: %v", name, err)
		}
		if _, err := rules.Resolve(rs, itemTable(full), itemUse("golf", "r", "bo"), &queueRoller{}); err == nil {
			t.Errorf("%s: the use itself is not refused", name)
		}
	}
	apart := talliedItems(t, "at_will", itemLap(itemDoc{"let": "1", "as": "n"},
		itemDoc{"compare": "n", "is": "equal", "against": "1", "then": "taken", "else": "left", "as": "which"},
		itemDoc{"branch": "which", "arms": itemDoc{"taken": []any{drinkBy("#item.tally")}, "left": []any{removeUsed}}})...).mustLoad(t)
	if err := rules.Rehearse(apart, itemTable(nil), itemUse("golf", "r", "bo"), &queueRoller{}); err != nil {
		t.Errorf("an arm not taken took the item from the arm taken: %v", err)
	}
	taken := talliedItems(t, "at_will", itemLap(itemDoc{"let": "1", "as": "n"},
		itemDoc{"compare": "n", "is": "equal", "against": "1", "then": "one", "else": "other", "as": "which"},
		itemDoc{"branch": "which", "arms": itemDoc{"one": []any{changeUsed(itemDoc{"by": "0 - 2"}), removeUsed}, "other": []any{}}},
		itemDoc{"branch": "which", "arms": itemDoc{"one": []any{}, "other": []any{}}},
		itemDoc{"branch": "which", "arms": itemDoc{"one": []any{}, "other": []any{drinkBy("1 / (#item.tally - 3)")}}})...).mustLoad(t)
	if err := rules.Rehearse(taken, itemTable(nil), itemUse("golf", "r", "bo"), &queueRoller{}); err != nil {
		t.Errorf("an arm never run with the one that removed the item is refused its tally: %v", err)
	}
	for name, step := range map[string]itemDoc{"a change": changeUsed(itemDoc{"by": "1 / 0"}), "a change that reads": changeUsed(itemDoc{"by": "1 / (#item.tally - 5)"})} {
		broken := talliedItems(t, "at_will", itemLap(itemDoc{"let": "1", "as": "n"},
			itemDoc{"compare": "n", "is": "equal", "against": "1", "then": "one", "else": "other", "as": "which"},
			itemDoc{"branch": "which", "arms": itemDoc{"one": []any{removeUsed}, "other": []any{}}},
			itemDoc{"branch": "which", "arms": itemDoc{"one": []any{}, "other": []any{step}}})...).mustLoad(t)
		if err := rules.Rehearse(broken, itemTable(nil), itemUse("golf", "r", "bo"), &queueRoller{}); err == nil || !strings.Contains(err.Error(), "division by zero") {
			t.Errorf("%s: an item lost in an arm hides the fault of a later step: %v", name, err)
		}
	}
	f := talliedItems(t, "at_will", itemLap(addItem("foxtrot", "lone", "0 - 1", "caster"), drinkBy("@caster.over"))...)
	f.manifest["properties"] = append(asList(f.manifest["properties"]), itemDoc{"key": "over", "type": "derived", "name": "Over",
		"description": "No value once a foxtrot lies in lone.", "parts": []any{itemDoc{"name": "Lone", "expression": "1 / (sum(lone, quebec) - 2)"}}})
	if err := rules.Rehearse(f.mustLoad(t), itemTable(nil), itemUse("golf", "r", "bo"), &queueRoller{}); err != nil {
		t.Errorf("an addition below zero was rehearsed as an item: %v", err)
	}
	rs := talliedItems(t, "at_will", itemLap(moveTo("target", "lone"), drinkBy("@caster.sierra"))...).mustLoad(t)
	if err := rules.Rehearse(rs, itemTable(full), itemUse("golf", "r", "bo"), &queueRoller{}); err == nil {
		t.Error("the steps after a change that does not fit are not rehearsed")
	}
}

// VTT-1498 VTT-1499 VTT-1500 VTT-1501
func TestAnItemEffectIsHeldToWhatTheRulesetDeclares(t *testing.T) {
	const at = "procedure[0]"
	noItem := func(f *itemFixture) { delete(f.abilities["golf"], "item") }
	noTally := func(f *itemFixture) { delete(asMap(asList(f.manifest["forms"])[0]), "tally") }
	with := func(step itemDoc, key string, v any) itemDoc {
		out := itemDoc{}
		for k, w := range step {
			out[k] = w
		}
		if out[key] = v; v == nil {
			delete(out, key)
		}
		return out
	}
	for name, c := range map[string]struct {
		step       itemDoc
		edit       func(*itemFixture)
		field, msg string
	}{
		"another item":            {with(removeUsed, "item", "other"), nil, at + ".item", `reads "other", which no earlier step on this path bound`},
		"no item drawn":           {removeUsed, noItem, at + ".item", "names the item used, and the ability names no item"},
		"no item drawn, a change": {changeUsed(itemDoc{"place": "mike"}), noItem, at + ".item", "names the item used, and the ability names no item"},
		"no item drawn, a move":   {moveTo("caster", "mike"), noItem, at + ".item", "names the item used, and the ability names no item"},
		"nothing to change":       {changeUsed(nil), nil, at, `effect "change_item" must hold at least one of place, state and by`},
		"no such place":           {moveTo("caster", "oscar"), nil, at + ".place", `names place "oscar", which the ruleset does not declare`},
		"a place of abilities":    {moveTo("caster", "november"), nil, at + ".place", `names place "november", which holds abilities`},
		"a place of another form": {moveTo("caster", "kilo"), nil, at + ".place", `names place "kilo", which does not hold form "zulu"`},
		"a state where none is":   {with(moveTo("caster", "mike"), "state", "up"), nil, at + ".state", `states "up", and place "mike" names no states`},
		"no state where some are": {moveTo("caster", "papa"), nil, at + ".state", `must be set: place "papa" names its states`},
		"a state not named":       {with(moveTo("caster", "papa"), "state", "left"), nil, at + ".state", `states "left", which place "papa" does not name`},
		"a state named nowhere":   {changeUsed(itemDoc{"state": "lima"}), nil, at + ".state", `states "lima", which no place holding form "zulu" names`},
		"a change to no place":    {changeUsed(itemDoc{"place": "oscar"}), nil, at + ".place", `names place "oscar", which the ruleset does not declare`},
		"no tally to change":      {changeUsed(itemDoc{"by": "1"}), noTally, at + ".by", `changes a tally, and form "zulu" keeps none`},
		"dice in by":              {changeUsed(itemDoc{"by": "1d4"}), nil, at + ".by", "holds dice, and only a roll step rolls"},
		"a move to nobody":        {moveTo("both", "mike"), nil, at + ".to", `must be "caster" or "target"`},
		"the target, no lap":      {moveTo("target", "mike"), nil, at + ".to", "names the target outside an each over targets"},
		"adding to the target":    {addItem("echo", "mike", "1", "target"), nil, at + ".on", "names the target outside an each over targets"},
		"no such entry":           {addItem("zebra", "mike", "1", "caster"), nil, at + ".entry", `names entry "zebra", which the catalogue does not hold`},
		"adding where no form":    {addItem("echo", "kilo", "1", "caster"), nil, at + ".place", `names place "kilo", which does not hold form "zulu"`},
		"adding with no tally":    {with(addItem("echo", "mike", "1", "caster"), "tally", nil), nil, at + ".tally", `must be set: form "zulu" keeps a tally`},
		"adding a tally unkept":   {addItem("whiskey", "lone", "1", "caster"), nil, at + ".tally", `states a tally, and form "xray" keeps none`},
		"a reading in tally":      {addItem("echo", "mike", "sum($n)", "caster"), nil, at + ".tally", "holds sum($n), and a reading stands in a let, a by or a times"},
		"a field of another":      {with(removeUsed, "place", "mike"), nil, at + ".place", `is not a field of effect "remove_item"`},
		"no place to move to":     {with(moveTo("caster", "mike"), "place", nil), nil, at + ".place", "must be set"},
	} {
		t.Run(name, func(t *testing.T) {
			f := talliedItems(t, "at_will", c.step)
			if c.edit != nil {
				c.edit(f)
			}
			f.wantRefusal(t, "abilities/golf.json", c.field, c.msg)
		})
	}

	read := func(usage any, src string, edit func(*itemFixture), field, msg string) {
		t.Helper()
		f := talliedItems(t, usage, itemLap(drinkBy(src))...)
		if edit != nil {
			edit(f)
		}
		f.wantRefusal(t, "abilities/golf.json", field, msg)
	}
	const by = "procedure[0].steps[0].by"
	read("at_will", "#item.tally", noTally, by, `reads #item.tally, and form "zulu" keeps no tally`)
	read("at_will", "#item.tally", noItem, by, "reads #item.tally, and the ability names no item")
	read("at_will", "#item.drops", nil, by, "reads #item.drops, and an item holds no resource")
	read("at_will", "^item.tally", nil, by, "reads ^item.tally, and an item holds no resource")
	read(tallyCost(1), "1", noItem, "usage.tally", "spends the tally of the item used, and the ability names no item")
	read(tallyCost(1), "1", noTally, "usage.tally", `spends the tally of the item used, and form "zulu" keeps none`)

	for _, c := range []struct {
		usage itemDoc
		want  string
	}{
		{tallyCost(0), "usage.tally.cost must be at least 1 (got 0)"},
		{itemDoc{"tally": itemDoc{}}, "usage.tally.cost must be set"},
		{itemDoc{"tally": itemDoc{"cost": 1, "of": "x"}}, `invalid usage.tally: json: unknown field "of"`},
		{itemDoc{"tally": itemDoc{"cost": 1}, "limited": itemDoc{"resource": "tango", "cost": 1}}, `usage object must set exactly one of "limited" and "tally"`},
		{itemDoc{}, `usage object must set exactly one of "limited" and "tally"`},
	} {
		if _, err := rules.Load(talliedItems(t, c.usage, itemLap(drinkBy("1"))...).write(t)); err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("usage %v: Load = %v, want it to end %q", c.usage, err, c.want)
		}
	}
}

// VTT-828
func TestASheetShowsTheAbilitiesThatSpendTheirItem(t *testing.T) {
	sheet := func(usages ...any) *itemFixture {
		f := talliedItems(t, tallyCost(1), itemLap(drinkBy("1"))...)
		f.manifest["sheet"] = []any{itemDoc{"name": "P", "sections": []any{itemDoc{"name": "A", "abilities": usages},
			itemDoc{"name": "B", "places": []any{"mike", "kilo", "papa", "lone"}}}}}
		return f
	}
	every := []any{"at_will", itemDoc{"spends": "tango"}, itemDoc{"spends": "stamina"}, "tally"}
	rs := sheet(every...).mustLoad(t)
	want := []rules.ShownUsage{{AtWill: true}, {Resource: "tango"}, {Resource: "stamina"}, {Tally: true}}
	if got := rs.Sheet[0].Sections[0].Abilities; !slices.Equal(got, want) {
		t.Errorf("the section shows %+v, want %+v", got, want)
	}
	sheet(every[:3]...).wantRefusal(t, "ruleset.json", "sheet", `no section shows ability "golf", whose usage is "tally"`)
	sheet("tally", "tally").wantRefusal(t, "ruleset.json", "sheet[0].sections[0].abilities[1]",
		`names the usage "tally", which the sheet shows already`)
}
