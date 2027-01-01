package rules_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qaiqFull is a sheet with something in every place, each id ending in mark.
func qaiqFull(mark string) qfxRefs {
	return qfxRefs{
		"m" + mark:    qfxRef("whiskey", "mike", "up", 1),
		"r10" + mark:  qfxRef("xray", "echo", "", 2),
		"r2" + mark:   qfxPlain("yankee", "echo", ""),
		"R3" + mark:   qfxRef("whiskey", "echo", "", 0),
		"a1" + mark:   qfxRef("whiskey", "zulu", "", 4),
		"a0" + mark:   qfxPlain("yankee", "zulu", ""),
		"v" + mark:    qfxRef("xray", "victor", "far", 5),
		"k" + mark:    qfxPlain("yankee", "kilo", "in"),
		"uses" + mark: qfxPlain("tango", "lima", ""),
	}
}

var qaiqFormOf = map[string]string{"whiskey": "golf", "xray": "golf", "yankee": "hotel"}

// qaiqWant is the items the brief has offered of refs, whole.
func qaiqWant(refs qfxRefs, places, forms []any, others, seen bool) []*vttv1.Question_Item {
	out := []*vttv1.Question_Item{}
	if others && !seen {
		return out
	}
	ids := []string{}
	for id := range refs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, place := range places {
		if others && (place == "zulu" || place == "victor") {
			continue
		}
		for _, id := range ids {
			r := refs[id]
			if r.GetPlace() != place ||
				len(forms) > 0 && !slices.Contains(forms, any(qaiqFormOf[r.GetEntryId()])) {
				continue
			}
			out = append(out, &vttv1.Question_Item{
				ReferenceId: id, EntryId: r.GetEntryId(), Place: r.GetPlace(),
				Name: strings.ToUpper(r.GetEntryId()[:1]) + r.GetEntryId()[1:],
			})
		}
	}
	return out
}

func qaiqSameItems(a, b []*vttv1.Question_Item) bool {
	return slices.EqualFunc(a, b, func(x, y *vttv1.Question_Item) bool {
		return proto.Equal(x, y)
	})
}

// VTT-1505 VTT-1503
func TestQAItemQuestionOffersByWhoIsAskedAndWhoseSheet(t *testing.T) {
	type choice struct{ places, forms []any }
	choices := []choice{
		{[]any{"mike"}, nil}, {[]any{"zulu"}, nil}, {[]any{"zulu", "mike"}, nil},
		{[]any{"victor", "zulu"}, []any{"golf"}}, {[]any{"kilo", "echo"}, []any{"hotel"}},
		{[]any{"echo", "zulu"}, []any{"hotel", "golf"}},
		{[]any{"kilo", "victor", "zulu", "oscar", "echo", "mike"}, nil},
		{[]any{"mike", "echo", "oscar", "zulu", "victor", "kilo"}, []any{"golf"}},
	}
	all := []string{}
	for id := range qaiqFull("a") {
		all = append(all, id)
	}
	for id := range qaiqFull("b") {
		all = append(all, id)
	}
	offered, silent := 0, 0
	for _, ask := range []string{"caster", "target", "dm"} {
		for _, sheet := range []string{"caster", "target"} {
			for _, c := range choices {
				rs := qfxMustLoad(t, qaiqFiles(qaiqAbility(true, qfxEach(
					qaiqAsk(ask, sheet, "got", c.places, c.forms...), qfxPep("caster", "1"),
				)), nil))
				for _, guests := range [][]string{nil, {"alpha"}, {"bravo"}, {"alpha", "bravo"}} {
					for _, target := range []string{"alpha", "bravo"} {
						for _, seen := range []bool{true, false} {
							name := fmt.Sprintf("%s asked of %s's sheet, %v %v, guests %v, on %s, seen %v",
								ask, sheet, c.places, c.forms, guests, target, seen)
							asked := map[string]string{"caster": "alpha", "target": target}[ask]
							owner := map[string]string{"caster": "alpha", "target": target}[sheet]
							refs := qaiqFull(owner[:1])
							others := asked != "" && asked != owner && !slices.Contains(guests, asked)
							want := qaiqWant(refs, c.places, c.forms, others, seen)
							g := &qaiqGame{t: t, rs: rs, st: qaiqState(t, map[string]qfxRefs{
								"alpha": qaiqFull("a"), "bravo": qaiqFull("b"),
							}, guests...)}
							g.sees = func(string, string) bool { return seen }
							cmd := qfxTango(target)
							cmd.ReferenceId = ""
							g.use(cmd)
							if len(want) == 0 {
								silent++
								if g.end == nil {
									t.Errorf("%s: asks %v, want nothing asked", name, g.question())
								}
								continue
							}
							offered++
							q := g.question()
							if !qaiqSameItems(q.GetItems(), want) {
								t.Errorf("%s:\n got %v\nwant %v", name, q.GetItems(), want)
							}
							if q.GetKind() != vttv1.Question_KIND_ITEM || q.GetSheetActorId() != owner ||
								q.GetAskedActorId() != asked || q.GetAboutTargetId() != target ||
								q.GetName() != "got" || q.GetWording() != "Which got?" {
								t.Errorf("%s: the question is %v", name, q)
							}
							for _, g.player = range []bool{true, false} {
								for _, id := range all {
									in := slices.ContainsFunc(want, func(i *vttv1.Question_Item) bool {
										return i.GetReferenceId() == id
									})
									if !in {
										g.refused(qaiqPick(id), qaiqNotOffered)
									} else if _, err := g.try(qaiqPick(id)); err != nil {
										t.Errorf("%s: %s, by a player %v, is refused: %v", name, id, g.player, err)
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if offered == 0 || silent == 0 {
		t.Fatalf("offered %d, silent %d: a side is not shown", offered, silent)
	}
}

// VTT-1505
func TestQAItemQuestionSightIsOfWhoIsAskedOnTheOneWhoseSheetItIs(t *testing.T) {
	steps := []any{qfxEach(
		qaiqAsk("target", "caster", "got", []any{"mike"}),
		qaiqAsk("caster", "target", "take", []any{"mike"}),
	)}
	for _, c := range []struct{ asked, other string }{
		{"bravo", "alpha"}, {"alpha", "bravo"},
	} {
		g := qaiqGameOf(t, qaiqAbility(true, steps...), nil, qaiqState(t, map[string]qfxRefs{
			"alpha": qaiqFull("a"), "bravo": qaiqFull("b"),
		}))
		g.sees = func(a, b string) bool { return a != c.asked || b != c.other }
		cmd := qfxTango("bravo")
		cmd.ReferenceId = ""
		g.use(cmd)
		if got := g.question().GetAskedActorId(); got == c.asked {
			t.Errorf("%s, who does not see %s, is asked %v", c.asked, c.other, g.question())
		}
	}
}

// VTT-1505 VTT-1500
func TestQAItemQuestionOffersTheSheetAsTheUseHasLeftIt(t *testing.T) {
	both := []any{"zulu", "mike", "echo", "victor"}
	sheets := func() map[string]qfxRefs {
		return map[string]qfxRefs{
			"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6), "x": qfxRef("xray", "echo", "", 1)},
			"bravo": {"ref": qfxRef("xray", "mike", "down", 2), "z": qfxPlain("yankee", "echo", "")},
		}
	}
	for name, c := range map[string]struct {
		before []any
		ask    string
		sheet  string
		want   string
	}{
		"an item moved in": {
			[]any{qfxMove("target", "echo", "")}, "caster", "target",
			"mike/ref echo/ref-2 echo/z",
		},
		"an item moved to where others may not choose": {
			[]any{qfxMove("target", "zulu", "")}, "caster", "target", "mike/ref echo/z",
		},
		"the same, asked of its holder": {
			[]any{qfxMove("target", "zulu", "")}, "target", "target",
			"zulu/ref-2 mike/ref echo/z",
		},
		"an item moved out": {
			[]any{qfxMove("target", "echo", "")}, "target", "caster", "echo/x",
		},
		"an item changed to where others may not": {
			[]any{qfxChange(qfxObj{"place": "victor", "state": "up"})}, "target", "caster", "echo/x",
		},
		"the same, asked of its user": {
			[]any{qfxChange(qfxObj{"place": "victor", "state": "up"})}, "caster", "caster",
			"echo/x victor/ref",
		},
		"an item removed": {[]any{qfxDrop()}, "caster", "caster", "echo/x"},
		"items added": {
			[]any{
				qfxAdd("whiskey", "echo", "", "0", "target"),
				qfxAdd("whiskey", "zulu", "", "0", "target"),
			}, "caster", "target", "mike/ref echo/whiskey echo/z",
		},
		"an item there and back": {
			[]any{qfxMove("target", "echo", ""), qfxMove("caster", "echo", "")},
			"target", "caster", "echo/ref-2 echo/x",
		},
	} {
		t.Run(name, func(t *testing.T) {
			steps := append(c.before, qaiqAsk(c.ask, c.sheet, "got", both))
			g := qaiqGameOf(t, qaiqThrough(false, qfxEach(steps...)), nil, qaiqState(t, sheets()))
			g.use(qfxTango("bravo"))
			if got := qaiqOffer(g.question()); got != c.want {
				t.Errorf("offers %q, want %q", got, c.want)
			}
		})
	}
}

// VTT-1505 VTT-1500
func TestQAItemQuestionWithNothingToOfferLeavesEachStepNamingItUndone(t *testing.T) {
	effects := []any{
		qaiqBy("got", "0 - 5"), qaiqOn("got", qfxObj{"place": "zulu"}),
		qaiqTo("got", "caster", "echo", ""), qaiqDrop("got"), qfxPep("caster", "1"),
	}
	hidden := map[string]qfxRefs{"bravo": {"a": qfxRef("whiskey", "zulu", "", 2)}}
	ask := qaiqAsk("caster", "target", "got", []any{"mike", "zulu"}, "golf")
	inner := qfxObj{"id": "papa", "params": qfxObj{}, "steps": []any{ask}, "result": "got"}
	called := qaiqAbility(false, qfxEach(append([]any{
		qfxObj{"call": "papa", "with": qfxObj{}, "as": "got"},
	}, effects...)...))
	called["noticed"] = false
	for name, c := range map[string]struct {
		ability    qfxObj
		procedures map[string]qfxObj
		unseen     bool
		sheets     map[string]qfxRefs
	}{
		"an empty sheet": {ability: qaiqAbility(false, qfxEach(append([]any{ask}, effects...)...))},
		"only what others may not choose": {
			ability: qaiqAbility(false, qfxEach(append([]any{ask}, effects...)...)), sheets: hidden,
		},
		"one not perceived": {
			ability: qaiqAbility(false, qfxEach(append([]any{ask}, effects...)...)), unseen: true,
			sheets: map[string]qfxRefs{"bravo": {"b": qfxRef("whiskey", "mike", "up", 2)}},
		},
		"handed back by a procedure": {
			ability: called, procedures: map[string]qfxObj{"papa": inner}, sheets: hidden,
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := qaiqGameOf(t, c.ability, c.procedures, qaiqState(t, c.sheets))
			g.sees = func(string, string) bool { return !c.unseen }
			cmd := qfxTango("bravo")
			cmd.ReferenceId = ""
			g.use(cmd)
			qfxWantLines(t, g.told, qfxUsed, "resource alpha/pep 5")
		})
	}
}

// VTT-1505 VTT-1503
func TestQAItemQuestionRefusesWhatItDoesNotOfferAndStaysOpen(t *testing.T) {
	ability := qaiqAbility(false, qfxEach(
		qaiqAsk("caster", "target", "got", []any{"zulu", "mike", "echo"}, "golf"),
		qaiqTo("got", "caster", "echo", ""),
	))
	g := qaiqGameOf(t, ability, nil, qaiqState(t, map[string]qfxRefs{
		"alpha": {"own": qfxRef("whiskey", "mike", "up", 6)}, "bravo": qaiqFull("b"),
	}))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = ""
	g.use(cmd)
	for _, g.player = range []bool{true, false} {
		for what, id := range map[string]string{
			"no such item": "nobody", "no id": "", "another sheet's": "own",
			"a place others may not choose in": "a1b", "another form": "r2b",
			"a place not named": "vb", "an ability": "usesb", "an entry's id": "whiskey",
		} {
			t.Logf("%s: %q", what, id)
			g.refused(qaiqPick(id), qaiqNotOffered)
		}
		for _, given := range []*vttv1.Given{
			{Option: proto.String("mb")}, {Options: []string{"mb"}}, {Number: proto.Int32(1)},
			{TargetId: proto.String("bravo")}, {Text: proto.String("mb")},
		} {
			g.refused(given, qaiqWantsItem)
		}
		g.refused(&vttv1.Given{}, "")
		g.refused(&vttv1.Given{ReferenceId: proto.String("mb"), Text: proto.String("x")}, "")
	}
	forged := qaiqPick("r10b")
	forged.Name, forged.ChosenNames = "other", []string{"Forged"}
	g.reply(forged)
	got := g.told[1].GetUseReplied().GetGiven()
	want := &vttv1.Given{
		Ordinal: 1, Name: "got", ReferenceId: proto.String("r10b"), ChosenNames: []string{"Xray"},
	}
	if !proto.Equal(got, want) {
		t.Errorf("the reply is kept as %v, want %v", got, want)
	}
	if got := g.items(); !slices.Equal(got, []string{
		"remove bravo/r10b", "add alpha/r10b xray echo/ 2",
	}) {
		t.Errorf("the use changes %q", got)
	}
}

// VTT-1503
func TestQAItemQuestionAnItemRepliesToNoOtherQuestion(t *testing.T) {
	for name, step := range map[string]qfxObj{
		"a number": qaiqNumber("n"), "a target": qaiqTarget("who", "any"),
		"a text": {"input": "text", "ask": "caster", "question": "What?", "as": "words"},
		"one option": {
			"input": "one", "ask": "caster", "question": "Which?", "as": "way",
			"options": []any{qfxObj{"label": "ref", "name": "Ref"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := qaiqGameOf(t, qaiqThrough(false, step), nil, qaiqState(t, map[string]qfxRefs{
				"alpha": {"ref": qfxRef("whiskey", "mike", "up", 6)},
			}))
			g.use(qfxTango("bravo"))
			g.refused(qaiqPick("ref"), "")
		})
	}
}

// VTT-1505
func TestQAItemQuestionResolveOffersAsIfAllWereSeen(t *testing.T) {
	rs := qfxMustLoad(t, qaiqFiles(qaiqAbility(false, qfxEach(
		qaiqAsk("caster", "target", "got", []any{"mike"}),
	)), nil))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = ""
	envs, err := rules.Resolve(rs, qaiqState(t, map[string]qfxRefs{"bravo": qaiqFull("b")}), cmd, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := qaiqOffer(envs[0].GetUseAsked().GetQuestion()); got != "mike/mb" {
		t.Errorf("offers %q", got)
	}
}
