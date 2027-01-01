package rules_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func askItem(ask, sheet, as string, places ...any) itemDoc {
	return itemDoc{"input": "item", "ask": ask, "question": "Which?", "sheet": sheet, "places": places, "as": as}
}

func onItem(effect, name string, fields itemDoc) itemDoc {
	out := itemDoc{"effect": effect, "item": name}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func toCaster(name string) itemDoc {
	return onItem("move_item", name, itemDoc{"to": "caster", "place": "mike"})
}

func with(doc itemDoc, key string, v any) itemDoc {
	out := itemDoc{}
	for k, held := range doc {
		out[k] = held
	}
	if out[key] = v; v == nil {
		delete(out, key)
	}
	return out
}

// pickTable is golf used by ada on bo. mike lets others choose among its items,
// kilo and lone do not. ada holds r, and bo a and b in mike, k in kilo, l in lone.
type pickTable struct {
	t      *testing.T
	rs     *rules.Ruleset
	st     *engine.State
	sees   rules.Sees
	player bool
	events []*vttv1.Envelope
	err    error
}

func pickFixture(t *testing.T, noticed any, steps ...any) *itemFixture {
	t.Helper()
	f := talliedItems(t, "at_will", steps...)
	for _, place := range asList(f.manifest["places"]) {
		if asMap(place)["key"] == "mike" {
			asMap(place)["others_may_choose"] = true
		}
	}
	if noticed != nil {
		f.abilities["golf"]["noticed"] = noticed
	}
	return f
}

func newPickTable(t *testing.T, f *itemFixture) *pickTable {
	t.Helper()
	p := &pickTable{t: t, rs: f.mustLoad(t), sees: func(string, string) bool { return true }}
	p.st = itemTable(map[string]*vttv1.Reference{"b": drops("delta", "mike", "", 2), "a": drops("echo", "mike", "", 3),
		"k": drops("delta", "kilo", "lima", 4), "l": drops("echo", "lone", "", 6)})
	for _, a := range p.st.Actors {
		a.Kind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	}
	return p
}

func (p *pickTable) use() *pickTable {
	p.events, p.err = rules.ResolveSeen(p.rs, p.st, itemUse("golf", "r", "bo"), &queueRoller{}, p.sees)
	return p
}

func (p *pickTable) waiting() *vttv1.UseAsked {
	if p.err != nil || len(p.events) == 0 {
		return nil
	}
	asked := p.events[len(p.events)-1].GetUseAsked()
	if asked != nil {
		asked.UseId = "u"
	}
	return asked
}

func (p *pickTable) reply(id string) *pickTable {
	p.t.Helper()
	w := p.waiting()
	if w == nil {
		p.t.Fatalf("nothing waits: %v, %v", p.events, p.err)
	}
	p.events, p.err = rules.Continue(p.rs, p.st, w, &vttv1.Given{ReferenceId: &id}, &queueRoller{}, p.sees, p.player)
	return p
}

func (p *pickTable) refuses(id, want string) {
	p.t.Helper()
	w := proto.Clone(p.waiting()).(*vttv1.UseAsked)
	events, err := rules.Continue(p.rs, p.st, w, &vttv1.Given{ReferenceId: &id}, &queueRoller{}, p.sees, p.player)
	if err == nil || err.Error() != want || events != nil {
		p.t.Errorf("reply %q = %v, %v, want the refusal %q", id, events, err, want)
	}
}

func (p *pickTable) changes(want ...string) {
	p.t.Helper()
	if p.err != nil || p.waiting() != nil {
		p.t.Fatalf("the use did not end: %v, %v", p.events, p.err)
	}
	var got []string
	for _, env := range p.events {
		if line := refLine(env); line != "" {
			got = append(got, line)
		}
	}
	if !slices.Equal(got, want) {
		p.t.Errorf("the use made %q, want %q", got, want)
	}
}

// VTT-1505
func TestAQuestionOffersItemsByPlace(t *testing.T) {
	const party, creature = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	of := func(ask, sheet string) itemDoc { return askItem(ask, sheet, "pick", "kilo", "mike") }
	all, some := []string{"k", "a", "b"}, []string{"a", "b"}
	for name, c := range map[string]struct {
		ask    itemDoc
		asked  vttv1.ActorKind
		unseen bool
		want   []string
	}{
		"a party member":                 {ask: of("caster", "target"), asked: party, want: some},
		"a party member who sees nobody": {ask: of("caster", "target"), asked: party, unseen: true},
		"the sheet's own character":      {ask: of("target", "target"), asked: party, unseen: true, want: all},
		"the dm":                         {ask: of("dm", "target"), asked: party, unseen: true, want: all},
		"a creature":                     {ask: of("caster", "target"), asked: creature, unseen: true, want: all},
		"of one form": {ask: with(askItem("dm", "target", "pick", "mike", "lone"), "forms", []any{"zulu"}),
			asked: party, want: []string{"a", "l"}},
		"the target of the user": {ask: of("target", "caster"), asked: party, want: []string{"r"}},
	} {
		t.Run(name, func(t *testing.T) {
			noticed := any(true)
			if c.ask["sheet"] == "caster" || c.ask["ask"] == "target" {
				noticed = nil
			}
			p := newPickTable(t, pickFixture(t, noticed, itemLap(c.ask, onItem("remove_item", "pick", nil))...))
			for _, a := range p.st.Actors {
				a.Kind = c.asked
			}
			p.sees = func(string, string) bool { return !c.unseen }
			w := p.use().waiting()
			if c.want == nil {
				p.changes()
				return
			}
			q := w.GetQuestion()
			var got []string
			for _, item := range q.GetItems() {
				got = append(got, item.GetReferenceId())
			}
			if q.GetKind() != vttv1.Question_KIND_ITEM || !slices.Equal(got, c.want) {
				t.Errorf("offered %v of kind %v, want %v", got, q.GetKind(), c.want)
			}
		})
	}

	p := newPickTable(t, pickFixture(t, true, itemLap(of("caster", "target"), onItem("remove_item", "pick", nil))...)).use()
	q := p.waiting().GetQuestion()
	want := &vttv1.Question_Item{ReferenceId: "a", EntryId: "echo", Name: "Echo", Place: "mike"}
	if q.GetSheetActorId() != "bo" || q.GetAskedActorId() != "ada" || !proto.Equal(q.GetItems()[0], want) {
		t.Errorf("the question is %v, want it asked of ada about bo's sheet, offering %v", q, want)
	}
	for _, player := range []bool{false, true} {
		p.player = player
		p.refuses("k", "That is not one of the choices.")
		p.refuses("zebra", "That is not one of the choices.")
	}
	label := "a"
	if _, err := rules.Continue(p.rs, p.st, p.waiting(), &vttv1.Given{Option: &label}, &queueRoller{}, p.sees, false); err == nil || err.Error() != "This question asks for an item." {
		t.Errorf("a reply of another kind = %v", err)
	}
	given := p.reply("a").events[0].GetUseReplied().GetGiven()
	if given.GetReferenceId() != "a" || !slices.Equal(given.GetChosenNames(), []string{"Echo"}) {
		t.Errorf("the reply is recorded as %v", given)
	}
	p.changes("removed bo a")
}

// VTT-1500 VTT-1501 VTT-1502 VTT-1503
func TestAnAbilityChangesAChosenItem(t *testing.T) {
	ask := func(as string) itemDoc { return askItem("caster", "target", as, "mike") }
	own := askItem("caster", "caster", "mine", "mike")
	for name, c := range map[string]struct {
		noticed any
		steps   []any
		replies []string
		want    []string
		err     string
	}{
		"moved": {noticed: true, steps: itemLap(ask("pick"), toCaster("pick")), replies: []string{"a"},
			want: []string{"removed bo a", "added ada a echo mike 3"}},
		"moved and changed": {noticed: true, steps: itemLap(ask("pick"), toCaster("pick"), onItem("change_item", "pick", itemDoc{"by": "0 - 1"})),
			replies: []string{"b"}, want: []string{"removed bo b", "added ada b delta mike 2", "changed ada b mike 1"}},
		"more than it has": {noticed: true, steps: itemLap(ask("pick"), onItem("change_item", "pick", itemDoc{"by": "0 - 3"})),
			replies: []string{"b"}, err: "Delta does not have that much left."},
		"two of one sheet": {noticed: true, steps: itemLap(ask("one"), toCaster("one"), ask("two"), toCaster("two"), onItem("remove_item", "one", nil)),
			replies: []string{"a", "b"}, want: []string{"removed bo a", "added ada a echo mike 3", "removed bo b", "added ada b delta mike 2", "removed ada a"}},
		"the one used": {steps: []any{with(own, "forms", []any{"zulu"}), onItem("change_item", "mine", itemDoc{"place": "papa", "state": "up"}), changeUsed(itemDoc{"by": "1"})},
			replies: []string{"r"}, want: []string{"changed ada r papa up 5", "changed ada r papa up 6"}},
		"the one used, moved": {steps: itemLap(own, onItem("move_item", "mine", itemDoc{"to": "target", "place": "mike"}), changeUsed(itemDoc{"by": "1"})),
			replies: []string{"r"}, want: []string{"removed ada r", "added bo r echo mike 5", "changed bo r mike 6"}},
		"the one used, gone": {steps: []any{own, onItem("remove_item", "mine", nil), changeUsed(itemDoc{"by": "1"})},
			replies: []string{"r"}, err: "Echo is no longer there."},
		"one this use added": {steps: []any{addItem("foxtrot", "mike", "1", "caster"), own, onItem("remove_item", "mine", nil)},
			replies: []string{"foxtrot"}, want: []string{"added ada foxtrot foxtrot mike 1", "removed ada foxtrot"}},
		"what a procedure hands back": {noticed: true, steps: itemLap(itemCall("take", itemDoc{}, "taken"), toCaster("taken")),
			replies: []string{"a"}, want: []string{"removed bo a", "added ada a echo mike 3"}},
		"a procedure's own name": {noticed: true, steps: itemLap(ask("mine"), itemCall("take", itemDoc{}, "taken"), onItem("remove_item", "mine", nil)),
			replies: []string{"a", "b"}, want: []string{"removed bo a"}},
		"of the one chosen": {noticed: true, steps: []any{itemDoc{"input": "target", "ask": "caster", "question": "Who?", "range": 9, "among": "any", "as": "who"},
			itemDoc{"each": "chosen", "from": "who", "steps": []any{ask("pick"), toCaster("pick")}}}, replies: []string{"@bo", "b"},
			want: []string{"removed bo b", "added ada b delta mike 2"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := pickFixture(t, c.noticed, c.steps...)
			f.procedures["take"] = itemProcedure("take", itemDoc{}, "mine", ask("mine"))
			p := newPickTable(t, f).use()
			for _, id := range c.replies {
				if who, actor := strings.CutPrefix(id, "@"); actor {
					p.events, p.err = rules.Continue(p.rs, p.st, p.waiting(), &vttv1.Given{TargetId: &who}, &queueRoller{}, p.sees, false)
					continue
				}
				p.reply(id)
			}
			if c.err != "" {
				if p.err == nil || p.err.Error() != c.err || p.events != nil {
					t.Errorf("the last reply = %v, %v, want %q", p.events, p.err, c.err)
				}
				return
			}
			p.changes(c.want...)
		})
	}

	p := newPickTable(t, pickFixture(t, true, itemLap(ask("pick"), toCaster("pick"), onItem("change_item", "pick", itemDoc{"by": "1"}), onItem("remove_item", "pick", nil))...))
	p.st.Actors["bo"].References = nil
	p.use().changes()
}

// VTT-1501 VTT-1505
func TestARecordedItemIsNotJudgedAgain(t *testing.T) {
	steps := itemLap(askItem("caster", "target", "one", "mike"), toCaster("one"),
		askItem("caster", "caster", "two", "mike"), onItem("move_item", "two", itemDoc{"to": "target", "place": "mike"}))
	start := func() *pickTable {
		p := newPickTable(t, pickFixture(t, true, steps...))
		p.st.Actors["bo"].References = map[string]*vttv1.Reference{"r": drops("delta", "mike", "", 1)}
		return p.use().reply("r")
	}
	want := []string{"removed bo r", "added ada r-2 delta mike 1", "removed ada r-2", "added bo r-2 delta mike 1"}
	start().reply("r-2").changes(want...)

	p := start()
	p.sees = func(string, string) bool { return false }
	p.rs.Place("mike").OthersMayChoose = false
	p.reply("r-2").changes(want...)

	for name, change := range map[string]func(map[string]*vttv1.Reference){
		"gone": func(refs map[string]*vttv1.Reference) { delete(refs, "r") },
		"of another form": func(refs map[string]*vttv1.Reference) {
			refs["r"] = &vttv1.Reference{EntryId: "whiskey", Place: "lone"}
		},
	} {
		p := start()
		change(p.st.Actors["bo"].References)
		w := proto.Clone(p.waiting()).(*vttv1.UseAsked)
		id := "r"
		if _, err := rules.Continue(p.rs, p.st, w, &vttv1.Given{ReferenceId: &id}, &queueRoller{}, p.sees, false); !errors.Is(err, rules.ErrUnfinishable) {
			t.Errorf("%s: a recorded item = %v, want %v", name, err, rules.ErrUnfinishable)
		}
	}
}

// VTT-1506
func TestAnUnnoticedUseNamesWhomItDoesNotTell(t *testing.T) {
	steps := []any{itemDoc{"input": "target", "ask": "caster", "question": "Who?", "range": 9, "among": "any", "as": "who"},
		itemDoc{"each": "chosen", "from": "who", "steps": []any{askItem("caster", "target", "pick", "mike"), toCaster("pick")}}}
	for noticed, want := range map[bool][][]string{false: {{"bo"}, {"bo", "cy"}}, true: {nil, nil}} {
		p := newPickTable(t, pickFixture(t, noticed, steps...))
		p.st.Actors["cy"] = &vttv1.Actor{ActorId: "cy", References: map[string]*vttv1.Reference{"c": drops("echo", "mike", "", 1)}}
		for id, tok := range p.st.Tokens {
			if tok.ActorID == "bo" {
				tok.ID, tok.ActorID = id+"cy", "cy"
				p.st.Tokens[tok.ID] = tok
				break
			}
		}
		first := p.use().waiting()
		if got := first.GetSoFar().GetUntoldActorIds(); !slices.Equal(got, want[0]) {
			t.Errorf("noticed %v: the first question is not told to %v, want %v", noticed, got, want[0])
		}
		cy := "cy"
		p.events, p.err = rules.Continue(p.rs, p.st, first, &vttv1.Given{TargetId: &cy}, &queueRoller{}, p.sees, false)
		if p.err != nil {
			t.Fatal(p.err)
		}
		replied, second := p.events[0].GetUseReplied(), p.waiting()
		if !slices.Equal(replied.GetUntoldActorIds(), want[1]) || !slices.Equal(second.GetSoFar().GetUntoldActorIds(), want[1]) {
			t.Errorf("noticed %v: the reply and the next question are not told to %v and %v, want %v", noticed,
				replied.GetUntoldActorIds(), second.GetSoFar().GetUntoldActorIds(), want[1])
		}
		p.reply("c")
		if !slices.Equal(p.events[0].GetUseReplied().GetUntoldActorIds(), want[1]) || !slices.Equal(p.events[1].GetAbilityUsed().GetUntoldActorIds(), want[1]) {
			t.Errorf("noticed %v: the end is not told to %v, want %v", noticed, p.events[1].GetAbilityUsed().GetUntoldActorIds(), want[1])
		}
	}
	p := newPickTable(t, pickFixture(t, false, itemLap(askItem("caster", "target", "pick", "mike"), toCaster("pick"))...))
	events, err := rules.ResolveSeen(p.rs, p.st, itemUse("golf", "r", "ada"), &queueRoller{}, p.sees)
	if err != nil || len(events[0].GetUseAsked().GetSoFar().GetUntoldActorIds()) != 0 {
		t.Errorf("a use on oneself is not told to its user: %v, %v", events, err)
	}
}

// VTT-1503 VTT-1510
func TestAnItemInputIsHeldToWhatTheRulesetDeclares(t *testing.T) {
	ask := askItem("caster", "caster", "pick", "mike")
	const at = "procedure[0]"
	for name, c := range map[string]struct {
		steps      []any
		field, msg string
	}{
		"no sheet":           {[]any{with(ask, "sheet", nil)}, at + ".sheet", "must be set"},
		"no places":          {[]any{with(ask, "places", nil)}, at + ".places", "must be set"},
		"no name":            {[]any{with(ask, "as", nil)}, at + ".as", "must be set"},
		"another sheet":      {[]any{with(ask, "sheet", "dm")}, at + ".sheet", `must be "caster" or "target"`},
		"the target, no lap": {[]any{with(ask, "sheet", "target")}, at + ".sheet", "names the target outside an each over targets"},
		"places no list":     {[]any{with(ask, "places", "mike")}, at + ".places", "must be a list of names"},
		"places null":        {[]any{with(ask, "places", []any(nil))}, at + ".places", "must be a list of names"},
		"places empty":       {[]any{with(ask, "places", []any{})}, at + ".places", "must not be empty"},
		"a place twice":      {[]any{with(ask, "places", []any{"mike", "mike"})}, at + ".places[1]", `names "mike" twice`},
		"an unknown place":   {[]any{with(ask, "places", []any{"mike", "oscar"})}, at + ".places[1]", `names place "oscar", which the ruleset does not declare`},
		"a place of abilities": {[]any{with(ask, "places", []any{"november"})}, at + ".places[0]",
			`names place "november", which holds abilities`},
		"forms empty":         {[]any{with(ask, "forms", []any{})}, at + ".forms", "must not be empty"},
		"a form twice":        {[]any{with(ask, "forms", []any{"zulu", "zulu"})}, at + ".forms[1]", `names "zulu" twice`},
		"a form not held":     {[]any{with(ask, "forms", []any{"zulu", "xray"})}, at + ".forms[1]", `names form "xray", which none of its places holds`},
		"a none":              {[]any{with(ask, "none", "nobody")}, at + ".none", `is not a field of input "item"`},
		"places of a target":  {[]any{itemDoc{"input": "text", "ask": "dm", "question": "W?", "as": "n", "places": []any{"mike"}}}, at + ".places", `is not a field of input "text"`},
		"the name of the use": {[]any{with(ask, "as", "used")}, at + ".as", `binds "used", which names the item the use goes through`},
		"a name of a number": {[]any{itemDoc{"let": "1", "as": "n"}, onItem("remove_item", "n", nil)}, "procedure[1].item",
			`reads "n" as a chosen item, and it holds a number`},
		"read as a number": {[]any{ask, itemDoc{"let": "$pick", "as": "n"}}, "procedure[1].let", `reads "pick" as a number, and it holds a chosen item`},
		"a form no place of the effect holds": {[]any{ask, onItem("change_item", "pick", itemDoc{"place": "lone"})}, "procedure[1].place",
			`names place "lone", which does not hold form "yankee"`},
		"a form without a tally": {[]any{askItem("caster", "caster", "pick", "lone"), onItem("change_item", "pick", itemDoc{"by": "1"})}, "procedure[1].by",
			`changes a tally, and form "xray" keeps none`},
		"a state named nowhere": {[]any{ask, onItem("change_item", "pick", itemDoc{"state": "left"})}, "procedure[1].state",
			`states "left", which no place holding form "zulu", "yankee" names`},
	} {
		t.Run(name, func(t *testing.T) {
			pickFixture(t, nil, c.steps...).wantRefusal(t, "abilities/golf.json", c.field, c.msg)
		})
	}
	pickFixture(t, nil, with(ask, "forms", []any{"zulu"}), onItem("change_item", "pick", itemDoc{"place": "lone"})).mustLoad(t)

	const unsaid = "must be set: another than the target chooses an item from the target's sheet, and it says whether the target notices"
	const needless = "must not be set: nobody but the target chooses an item from the target's sheet"
	called := func(ask string) *itemFixture {
		f := pickFixture(t, nil, itemLap(itemCall("take", itemDoc{}, ""))...)
		f.procedures["take"] = itemProcedure("take", itemDoc{}, "", askItem(ask, "target", "pick", "mike"))
		return f
	}
	for _, by := range []string{"caster", "dm"} {
		pickFixture(t, nil, itemLap(askItem(by, "target", "pick", "mike"))...).wantRefusal(t, "abilities/golf.json", "noticed", unsaid)
		called(by).wantRefusal(t, "abilities/golf.json", "noticed", unsaid)
	}
	for _, said := range []bool{true, false} {
		pickFixture(t, said, drinkByCaster).wantRefusal(t, "abilities/golf.json", "noticed", needless)
		pickFixture(t, said, ask).wantRefusal(t, "abilities/golf.json", "noticed", needless)
		f := called("target")
		f.mustLoad(t)
		f.abilities["golf"]["noticed"] = said
		f.wantRefusal(t, "abilities/golf.json", "noticed", needless)
		f = called("caster")
		f.abilities["golf"]["noticed"] = said
		if got := f.mustLoad(t).Compiled["golf"].Noticed; got == nil || *got != said {
			t.Errorf("noticed is %v, want %v", got, said)
		}
	}
}

var drinkByCaster = itemDoc{"effect": "resource_change", "resource": "drink", "by": "1", "on": "caster"}

// VTT-1349 VTT-1457
func TestRehearsingPutsBackAnItemAnArmChoseAndTookAway(t *testing.T) {
	ask := with(askItem("caster", "caster", "pick", "mike"), "forms", []any{"zulu"})
	rs := pickFixture(t, nil, itemDoc{"let": "1", "as": "n"},
		itemDoc{"compare": "n", "is": "equal", "against": "1", "then": "one", "else": "other", "as": "which"},
		itemDoc{"branch": "which", "arms": itemDoc{"one": []any{ask, onItem("remove_item", "pick", nil)}, "other": []any{ask}}},
		itemDoc{"branch": "which", "arms": itemDoc{"one": []any{}, "other": []any{
			onItem("change_item", "pick", itemDoc{"by": "1 / (1 - 1)"})}}})
	delete(rs.abilities["golf"], "item")
	st := itemTable(nil)
	st.Actors["ada"].References = map[string]*vttv1.Reference{"a": drops("echo", "mike", "", 3)}
	if err := rules.Rehearse(rs.mustLoad(t), st, itemUse("golf", "", "bo"), &queueRoller{}); err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("Rehearse = %v, want the fault in the arm not taken", err)
	}
}

// VTT-1457
func TestRehearsingTakesEachItemAndNone(t *testing.T) {
	refs := map[string]*vttv1.Reference{"a": drops("echo", "mike", "", 3), "f": drops("foxtrot", "mike", "", 3)}
	for name, c := range map[string]struct {
		divisor string
		refused bool
	}{
		"no fault":        {"sum(lone, romeo) + 1", false},
		"the first taken": {"sum(lone, romeo) - 6", true},
		"the last taken":  {"sum(lone, romeo) - 8", true},
		"none taken":      {"sum(lone, romeo)", true},
	} {
		f := pickFixture(t, nil, itemLap(with(askItem("caster", "caster", "pick", "mike"), "forms", []any{"zulu"}), onItem("change_item", "pick", itemDoc{"place": "lone"}), drinkBy("@caster.over"))...)
		delete(f.abilities["golf"], "item")
		f.manifest["properties"] = append(asList(f.manifest["properties"]), itemDoc{"key": "over", "type": "derived", "name": "Over",
			"description": "What lies in lone.", "parts": []any{itemDoc{"name": "Lone", "expression": "1 / (" + c.divisor + ")"}}})
		st := itemTable(nil)
		st.Actors["ada"].References = refs
		if err := rules.Rehearse(f.mustLoad(t), st, itemUse("golf", "", "bo"), &queueRoller{}); (err != nil) != c.refused {
			t.Errorf("%s: Rehearse = %v, want refused %v", name, err, c.refused)
		}
	}
}
