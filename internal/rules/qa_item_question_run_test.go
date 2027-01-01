package rules_test

import (
	"fmt"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaiqGone = "Whiskey is no longer there."

func qaiqOption(label string) *vttv1.Given {
	return &vttv1.Given{Option: proto.String(label)}
}

func qaiqWho(id string) *vttv1.Given { return &vttv1.Given{TargetId: proto.String(id)} }

func qaiqAmount(n int32) *vttv1.Given { return &vttv1.Given{Number: proto.Int32(n)} }

func qaiqWay(arms qfxObj) []any {
	return []any{
		qfxObj{
			"input": "one", "ask": "caster", "question": "Which way?", "as": "way",
			"options": []any{
				qfxObj{"label": "left", "name": "Left"}, qfxObj{"label": "right", "name": "Right"},
			},
		},
		qfxObj{"branch": "way", "arms": arms},
	}
}

func qaiqPlays() map[string]qaiqPlay {
	golf := func(ask, sheet, as string) qfxObj {
		return qaiqAsk(ask, sheet, as, []any{"mike", "echo"}, "golf")
	}
	first, second := golf("caster", "target", "first"), golf("caster", "target", "second")
	two := map[string]qfxRefs{
		"alpha": {"ref": qfxRef("xray", "mike", "up", 6)},
		"bravo": {
			"ref": qfxRef("whiskey", "mike", "up", 5), "other": qfxRef("xray", "echo", "", 3),
		},
	}
	call := func(id, as string) qfxObj {
		return qfxObj{"call": id, "with": qfxObj{}, "as": as}
	}
	hand := func(steps []any, result string) qfxObj {
		return qfxObj{"id": "papa", "params": qfxObj{}, "steps": steps, "result": result}
	}
	calling := func(steps ...any) qfxObj {
		a := qaiqAbility(false, qfxEach(steps...))
		a["noticed"] = false
		return a
	}
	plays := map[string]qaiqPlay{
		"one item under two names follows a move": {
			ability: qaiqAbility(false, qfxEach(first, second,
				qaiqTo("first", "caster", "echo", ""), qaiqBy("second", "0 - 1"),
				qaiqDrop("first"),
			)),
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("mike/ref echo/other", "ref"), qaiqTurnOf("mike/ref echo/other", "ref")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5",
				"change alpha/ref-2 echo/ 4", "remove alpha/ref-2",
			},
		},
		"one item removed under its other name": {
			ability: qaiqAbility(false, qfxEach(
				first, second, qaiqDrop("first"), qaiqBy("second", "0 - 1"),
			)),
			sheets:  two,
			turns:   []qaiqTurn{qaiqTurnOf("", "ref"), qaiqTurnOf("", "ref")},
			refusal: qaiqGone,
		},
		"an item taken is not offered again": {
			ability: qaiqAbility(false, qfxEach(
				first, qaiqTo("first", "caster", "echo", ""), second,
				qaiqTo("second", "caster", "echo", ""),
			)),
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("mike/ref echo/other", "ref"), qaiqTurnOf("echo/other", "other")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5",
				"remove bravo/other", "add alpha/other xray echo/ 3",
			},
		},
		"back and forth between sheets that hold its id": {
			ability: qaiqAbility(false, qfxEach(
				first, qaiqTo("first", "caster", "echo", ""), qaiqBy("first", "1"),
				qaiqTo("first", "target", "echo", ""), second,
				qaiqTo("second", "caster", "mike", "down"), qaiqBy("first", "1"),
				qaiqTo("first", "target", "mike", "up"),
			)),
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("", "ref"), qaiqTurnOf("echo/other echo/ref-2", "ref-2")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5", "change alpha/ref-2 echo/ 6",
				"remove alpha/ref-2", "add bravo/ref-2 whiskey echo/ 6",
				"remove bravo/ref-2", "add alpha/ref-2 whiskey mike/down 6",
				"change alpha/ref-2 mike/down 7",
				"remove alpha/ref-2", "add bravo/ref-2 whiskey mike/up 7",
			},
		},
		"two sheets' items of one id change places": {
			ability: qaiqAbility(false, qfxEach(
				golf("target", "caster", "mine"), first,
				qaiqTo("mine", "target", "echo", ""), qaiqTo("first", "caster", "echo", ""),
				qaiqBy("mine", "1"), golf("dm", "caster", "last"), qaiqDrop("last"),
				golf("target", "target", "own"), qaiqBy("own", "1"), qaiqBy("mine", "1"),
			)),
			sheets: two,
			turns: []qaiqTurn{
				qaiqTurnOf("mike/ref", "ref"), qaiqTurnOf("mike/ref echo/other", "ref"),
				qaiqTurnOf("echo/ref", "ref"), qaiqTurnOf("echo/other echo/ref-2", "ref-2"),
			},
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 xray echo/ 6",
				"remove bravo/ref", "add alpha/ref whiskey echo/ 5",
				"change bravo/ref-2 echo/ 7", "remove alpha/ref",
				"change bravo/ref-2 echo/ 8", "change bravo/ref-2 echo/ 9",
			},
		},
		"the same, and the one that left is changed": {
			ability: qaiqAbility(false, qfxEach(
				golf("caster", "caster", "mine"), first,
				qaiqTo("mine", "target", "echo", ""), qaiqTo("first", "caster", "echo", ""),
				golf("dm", "caster", "last"), qaiqDrop("last"), qaiqBy("first", "1"),
			)),
			sheets: two,
			turns: []qaiqTurn{
				qaiqTurnOf("", "ref"), qaiqTurnOf("", "ref"), qaiqTurnOf("echo/ref", "ref"),
			},
			refusal: qaiqGone,
		},
		"the item used, chosen by name": {
			ability: qaiqThrough(false, qfxEach(
				golf("caster", "caster", "first"), qaiqTo("first", "target", "echo", ""),
				qfxChange(qfxObj{"by": "0 - 2"}), second,
				qfxMove("caster", "mike", "down"), qaiqBy("second", "0 - 1"), qaiqBy("first", "0 - 1"),
			)),
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("mike/ref", "ref"), qaiqTurnOf("mike/ref echo/other echo/ref-2", "ref-2")},
			want: []string{
				"remove alpha/ref", "add bravo/ref-2 xray echo/ 6", "change bravo/ref-2 echo/ 4",
				"remove bravo/ref-2", "add alpha/ref-2 xray mike/down 4",
				"change alpha/ref-2 mike/down 3", "change alpha/ref-2 mike/down 2",
			},
		},
		"the item used leaves its id to the one chosen": {
			ability: qaiqThrough(false, qfxEach(
				first, qaiqTo("first", "caster", "echo", ""), qfxMove("target", "echo", ""),
				qaiqBy("first", "1"), qfxChange(qfxObj{"by": "2"}), second, qaiqDrop("second"),
				qaiqDrop("first"),
			)),
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("", "ref"), qaiqTurnOf("echo/other echo/ref", "ref")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5",
				"remove alpha/ref", "add bravo/ref xray echo/ 6",
				"change alpha/ref-2 echo/ 6", "change bravo/ref echo/ 8",
				"remove bravo/ref", "remove alpha/ref-2",
			},
		},
		"each target is given what is left": {
			ability: qaiqAbility(false, qfxEach(
				golf("caster", "caster", "got"), qaiqTo("got", "target", "echo", ""),
			)),
			sheets: map[string]qfxRefs{
				"alpha": {"ref": qfxRef("xray", "mike", "up", 6), "a": qfxRef("whiskey", "echo", "", 1)},
				"bravo": {"ref": qfxRef("xray", "mike", "up", 6)},
			},
			targets: []string{"carol", "bravo"},
			turns:   []qaiqTurn{qaiqTurnOf("mike/ref echo/a", "a"), qaiqTurnOf("mike/ref", "ref")},
			want: []string{
				"remove alpha/a", "add carol/a whiskey echo/ 1",
				"remove alpha/ref", "add bravo/ref-2 xray echo/ 6",
			},
		},
		"a lap offered nothing keeps nothing of the lap before": {
			ability: qaiqAbility(false, qfxEach(
				golf("caster", "caster", "got"), qaiqTo("got", "target", "echo", ""),
			)),
			sheets:  map[string]qfxRefs{"alpha": {"ref": qfxRef("xray", "mike", "up", 6)}},
			targets: []string{"carol", "bravo", "delta"},
			turns:   []qaiqTurn{qaiqTurnOf("mike/ref", "ref")},
			want:    []string{"remove alpha/ref", "add carol/ref xray echo/ 6"},
		},
		"each target robbed of items of one id": {
			ability: qaiqAbility(false, qfxEach(
				first, qaiqTo("first", "caster", "echo", ""), qaiqBy("first", "1"),
			)),
			sheets: map[string]qfxRefs{
				"bravo": {"ref": qfxRef("whiskey", "mike", "up", 5)},
				"carol": {"ref": qfxRef("xray", "mike", "up", 7)},
			},
			targets: []string{"bravo", "carol"},
			turns:   []qaiqTurn{qaiqTurnOf("mike/ref", "ref"), qaiqTurnOf("mike/ref", "ref")},
			want: []string{
				"remove bravo/ref", "add alpha/ref whiskey echo/ 5", "change alpha/ref echo/ 6",
				"remove carol/ref", "add alpha/ref-2 xray echo/ 7", "change alpha/ref-2 echo/ 8",
			},
		},
		"a target chosen by a reply": {
			ability: qaiqAbility(false, qaiqTarget("who", "others"), qaiqChosen("who",
				first, qaiqTo("first", "caster", "echo", ""), second, qaiqDrop("second"),
			)),
			sheets: map[string]qfxRefs{"carol": {
				"a": qfxRef("whiskey", "mike", "up", 5), "b": qfxRef("xray", "echo", "", 7),
			}},
			turns: []qaiqTurn{
				{"", qaiqWho("carol")}, qaiqTurnOf("mike/a echo/b", "b"), qaiqTurnOf("mike/a", "a"),
			},
			want: []string{"remove carol/b", "add alpha/b xray echo/ 7", "remove carol/a"},
		},
		"a count of laps": {
			ability: qaiqAbility(false, qfxObj{
				"each": "count", "times": "3", "ceiling": 3, "steps": []any{
					golf("caster", "caster", "got"), qaiqOn("got", qfxObj{"place": "zulu"}),
				},
			}),
			sheets: map[string]qfxRefs{"alpha": {
				"a": qfxRef("whiskey", "mike", "up", 5), "b": qfxRef("xray", "echo", "", 7),
			}},
			turns: []qaiqTurn{qaiqTurnOf("mike/a echo/b", "b"), qaiqTurnOf("mike/a", "a")},
			want:  []string{"change alpha/b zulu/ 7", "change alpha/a zulu/ 5"},
		},
		"an arm asks": {
			ability: qaiqAbility(false, qfxEach(qaiqWay(qfxObj{
				"left": []any{first, qaiqDrop("first")}, "right": []any{},
			})...)),
			sheets: two,
			turns:  []qaiqTurn{{"", qaiqOption("left")}, qaiqTurnOf("", "other")},
			want:   []string{"remove bravo/other"},
		},
		"each arm asks of another sheet": {
			ability: qaiqAbility(false, qfxEach(append(qaiqWay(qfxObj{
				"left":  []any{golf("caster", "caster", "got")},
				"right": []any{golf("caster", "target", "got"), qaiqBy("got", "1")},
			}), qaiqDrop("got"))...)),
			sheets: two,
			turns:  []qaiqTurn{{"", qaiqOption("right")}, qaiqTurnOf("mike/ref echo/other", "ref")},
			want:   []string{"change bravo/ref mike/up 6", "remove bravo/ref"},
		},
		"an arm that asks not": {
			ability: qaiqAbility(false, qfxEach(qaiqWay(qfxObj{
				"left": []any{first, qaiqDrop("first")}, "right": []any{},
			})...)),
			sheets: two,
			turns:  []qaiqTurn{{"", qaiqOption("right")}},
			want:   []string{},
		},
		"a procedure hands its item back": {
			ability: calling(call("papa", "got"), call("papa", "more"),
				qaiqTo("got", "caster", "echo", ""), qaiqBy("more", "1")),
			procedures: map[string]qfxObj{"papa": hand([]any{first}, "first")},
			sheets:     two,
			turns:      []qaiqTurn{qaiqTurnOf("mike/ref echo/other", "ref"), qaiqTurnOf("mike/ref echo/other", "ref")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5", "change alpha/ref-2 echo/ 6",
			},
		},
		"a procedure of a procedure moves it first": {
			ability: calling(call("quebec", "got"), first, qaiqBy("got", "1"), qaiqDrop("first")),
			procedures: map[string]qfxObj{
				"papa": hand([]any{first, qaiqTo("first", "caster", "echo", "")}, "first"),
				"quebec": {
					"id": "quebec", "params": qfxObj{}, "result": "mine",
					"steps": []any{call("papa", "mine"), qaiqBy("mine", "1")},
				},
			},
			sheets: two,
			turns:  []qaiqTurn{qaiqTurnOf("mike/ref echo/other", "ref"), qaiqTurnOf("echo/other", "other")},
			want: []string{
				"remove bravo/ref", "add alpha/ref-2 whiskey echo/ 5", "change alpha/ref-2 echo/ 6",
				"change alpha/ref-2 echo/ 7", "remove bravo/other",
			},
		},
		"each of its changes unwritten until the last reply": {
			ability: qaiqAbility(false, qfxEach(
				first, qaiqDrop("first"), qaiqNumber("n"), qaiqBy("first", "$n"),
			)),
			sheets:  two,
			turns:   []qaiqTurn{qaiqTurnOf("", "ref"), {"", qaiqAmount(0)}},
			refusal: qaiqGone,
		},
		"a state only some of what is offered may have": {
			ability: qaiqAbility(false, qfxEach(
				qaiqAsk("caster", "target", "first", []any{"kilo", "mike"}),
				qaiqOn("first", qfxObj{"state": "out"}),
			)),
			sheets: map[string]qfxRefs{"bravo": {
				"a": qfxRef("whiskey", "mike", "up", 5), "b": qfxPlain("yankee", "kilo", "in"),
			}},
			turns: []qaiqTurn{qaiqTurnOf("kilo/b mike/a", "b")},
			want:  []string{"change bravo/b kilo/out -"},
		},
	}
	unfit := plays["a state only some of what is offered may have"]
	unfit.turns = []qaiqTurn{qaiqTurnOf("", "a")}
	unfit.refusal = "Whiskey cannot be put there."
	plays["the same of one that may not"] = unfit
	return plays
}

// VTT-1500 VTT-1501 VTT-1503
func TestQAItemQuestionEachNameFollowsItsItem(t *testing.T) {
	for name, play := range qaiqPlays() {
		t.Run(name, func(t *testing.T) { play.run(t) })
	}
}

// VTT-1501
func TestQAItemQuestionAReplyRefusedForItsEffectLeavesTheQuestionOpen(t *testing.T) {
	play := qaiqPlays()["the same of one that may not"]
	g := play.run(t)
	g.reply(qaiqPick("b"))
	if got := g.items(); !slices.Equal(got, []string{"change bravo/b kilo/out -"}) {
		t.Errorf("the use changes %q", got)
	}
}

// VTT-1505
func TestQAItemQuestionWhoRepliesChangesNoLaterOffer(t *testing.T) {
	for _, guests := range [][]string{nil, {"alpha"}} {
		offers := map[string]int{}
		for _, player := range []bool{true, false} {
			g := qaiqGameOf(t, qaiqAbility(false, qfxEach(
				qaiqNumber("n"), qaiqAsk("caster", "target", "got", []any{"zulu", "echo"}),
			)), nil, qaiqState(t, map[string]qfxRefs{"bravo": qaiqFull("b")}, guests...))
			g.player = player
			cmd := qfxTango("bravo")
			cmd.ReferenceId = ""
			g.use(cmd)
			g.reply(qaiqAmount(1))
			offers[qaiqOffer(g.question())]++
		}
		if len(offers) != 1 {
			t.Errorf("guests %v: the offers are %v, want one whoever replies", guests, offers)
		}
	}
}

// VTT-1500
func TestQAItemQuestionARecordedReplyIsNotJudgedAgain(t *testing.T) {
	refer := func(place, state string, tally int32) *vttv1.Envelope {
		return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceChanged{
			ReferenceChanged: &vttv1.ReferenceChanged{
				ActorId: "bravo", ReferenceId: "ref", Place: place, State: state,
				Tally: proto.Int32(tally),
			},
		}}
	}
	gone := &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{
		ReferenceRemoved: &vttv1.ReferenceRemoved{ActorId: "bravo", ReferenceId: "ref"},
	}}
	elsewhere := &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{
		ReferenceAdded: &vttv1.ReferenceAdded{
			ActorId: "carol", ReferenceId: "ref", Reference: qfxRef("whiskey", "mike", "up", 5),
		},
	}}
	joins := &vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
		ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: "alpha", ParticipantId: "one",
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		},
	}}
	for name, c := range map[string]struct {
		pick   string
		guests []string
		events []*vttv1.Envelope
		unseen bool
		want   []string
	}{
		"nothing changed": {pick: "ref", want: []string{"remove bravo/ref", "add alpha/ref whiskey echo/ 5"}},
		"sight lost": {
			pick: "ref", unseen: true,
			want: []string{"remove bravo/ref", "add alpha/ref whiskey echo/ 5"},
		},
		"put where others may not choose": {
			pick: "ref", events: []*vttv1.Envelope{refer("zulu", "", 5)},
			want: []string{"remove bravo/ref", "add alpha/ref whiskey echo/ 5"},
		},
		"its tally changed": {
			pick: "ref", events: []*vttv1.Envelope{refer("mike", "down", 8)},
			want: []string{"remove bravo/ref", "add alpha/ref whiskey echo/ 8"},
		},
		"its chooser now a party member": {
			pick: "hid", guests: []string{"alpha"}, events: []*vttv1.Envelope{joins},
			want: []string{"remove bravo/hid", "add alpha/hid xray echo/ 1"},
		},
		"the same out of sight": {
			pick: "hid", guests: []string{"alpha"}, events: []*vttv1.Envelope{joins}, unseen: true,
			want: []string{"remove bravo/hid", "add alpha/hid xray echo/ 1"},
		},
		"the item gone":             {pick: "ref", events: []*vttv1.Envelope{gone}},
		"the item on another sheet": {pick: "ref", events: []*vttv1.Envelope{gone, elsewhere}},
	} {
		t.Run(name, func(t *testing.T) {
			g := qaiqGameOf(t, qaiqAbility(false, qfxEach(
				qaiqAsk("caster", "target", "got", []any{"mike", "zulu"}, "golf"), qaiqNumber("n"),
				qaiqTo("got", "caster", "echo", ""),
			)), nil, qaiqState(t, map[string]qfxRefs{"bravo": {
				"ref": qfxRef("whiskey", "mike", "up", 5), "hid": qfxRef("xray", "zulu", "", 1),
			}}, c.guests...))
			seen := true
			g.sees = func(string, string) bool { return seen }
			cmd := qfxTango("bravo")
			cmd.ReferenceId = ""
			g.use(cmd)
			g.reply(qaiqPick(c.pick))
			qfxFold(t, g.st, c.events)
			seen = !c.unseen
			for _, g.player = range []bool{true, false} {
				if c.want == nil {
					g.refused(qaiqAmount(1), rules.ErrUnfinishable.Error())
				}
			}
			if c.want == nil {
				return
			}
			g.reply(qaiqAmount(1))
			if got := g.items(); !slices.Equal(got, c.want) {
				t.Errorf("the use changes\n  %q\nwant\n  %q", got, c.want)
			}
		})
	}
}

// VTT-1505
func TestQAItemQuestionAnItemGoneWhileItsQuestionIsOpenIsNotChosen(t *testing.T) {
	g := qaiqGameOf(t, qaiqAbility(false, qfxEach(
		qaiqAsk("caster", "target", "got", []any{"mike"}), qaiqDrop("got"),
	)), nil, qaiqState(t, map[string]qfxRefs{"bravo": {"ref": qfxRef("whiskey", "mike", "up", 5)}}))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = ""
	g.use(cmd)
	qfxFold(t, g.st, []*vttv1.Envelope{{Payload: &vttv1.Envelope_ReferenceRemoved{
		ReferenceRemoved: &vttv1.ReferenceRemoved{ActorId: "bravo", ReferenceId: "ref"},
	}}})
	g.refused(qaiqPick("ref"), "")
}

func qaiqSorted(ids []string) string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return fmt.Sprint(out)
}

// VTT-1506
func TestQAItemQuestionUntoldNamesEachTheUseNamesButItsUser(t *testing.T) {
	ask := qaiqAsk("caster", "target", "got", []any{"mike"})
	again := qaiqAsk("caster", "target", "more", []any{"mike"})
	for _, noticed := range []bool{true, false} {
		for _, targets := range [][]string{{"bravo"}, {"bravo", "alpha"}, {"alpha"}, {"bravo", "carol"}} {
			for _, who := range []string{"alpha", "bravo", "carol", "delta"} {
				name := fmt.Sprintf("noticed %v, on %v, then %s", noticed, targets, who)
				sheets := map[string]qfxRefs{}
				for _, id := range []string{"alpha", "bravo", "carol", "delta"} {
					sheets[id] = qfxRefs{"m": qfxRef("whiskey", "mike", "up", 1)}
				}
				g := qaiqGameOf(t, qaiqAbility(noticed, qaiqNumber("n"), qaiqTarget("who", "any"),
					qaiqChosen("who", ask), qfxEach(again)), nil, qaiqState(t, sheets, "delta"))
				cmd := qfxTango(targets...)
				cmd.ReferenceId = ""
				g.use(cmd)
				g.reply(qaiqAmount(1))
				g.reply(qaiqWho(who))
				for g.end == nil {
					g.reply(qaiqPick("m"))
				}
				named := slices.Clone(targets)
				for i, env := range g.told {
					if env.GetUseReplied().GetGiven().GetTargetId() == who && !slices.Contains(named, who) {
						named = append(named, who)
					}
					want := []string{}
					for _, id := range named {
						if !noticed && id != "alpha" {
							want = append(want, id)
						}
					}
					var got []string
					switch {
					case env.GetUseAsked() != nil:
						got = env.GetUseAsked().GetSoFar().GetUntoldActorIds()
					case env.GetUseReplied() != nil:
						got = env.GetUseReplied().GetUntoldActorIds()
					case env.GetAbilityUsed() != nil:
						got = env.GetAbilityUsed().GetUntoldActorIds()
					default:
						continue
					}
					if qaiqSorted(got) != qaiqSorted(want) {
						t.Errorf("%s: entry %d, %s, leaves untold %v, want %v", name, i, qfxLine(t, env), got, want)
					}
				}
			}
		}
	}
}

// VTT-1506 VTT-1510
func TestQAItemQuestionAnArmNotReachedYetMakesTheUseUntold(t *testing.T) {
	g := qaiqGameOf(t, qaiqAbility(false, qfxEach(qaiqWay(qfxObj{
		"left": []any{qaiqAsk("dm", "target", "got", []any{"mike"})}, "right": []any{},
	})...)), nil, qaiqState(t, nil))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = ""
	g.use(cmd)
	g.reply(qaiqOption("right"))
	for i, got := range [][]string{
		g.told[0].GetUseAsked().GetSoFar().GetUntoldActorIds(),
		g.told[1].GetUseReplied().GetUntoldActorIds(),
		g.told[2].GetAbilityUsed().GetUntoldActorIds(),
	} {
		if !slices.Equal(got, []string{"bravo"}) {
			t.Errorf("entry %d leaves untold %v, want bravo", i, got)
		}
	}
}

// VTT-1506
func TestQAItemQuestionAUseWithNoNoticedStatedLeavesNobodyUntold(t *testing.T) {
	g := qaiqGameOf(t, qaiqAbility(false, qfxEach(
		qaiqAsk("target", "target", "own", []any{"zulu"}),
		qaiqAsk("dm", "caster", "got", []any{"mike"}),
	)), nil, qaiqState(t, map[string]qfxRefs{"alpha": qaiqFull("a"), "bravo": qaiqFull("b")}))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = ""
	g.use(cmd)
	g.reply(qaiqPick("a1b"))
	g.reply(qaiqPick("ma"))
	for _, env := range g.told {
		if env.GetUseAsked().GetSoFar().GetUntoldActorIds() != nil ||
			env.GetUseReplied().GetUntoldActorIds() != nil ||
			env.GetAbilityUsed().GetUntoldActorIds() != nil {
			t.Errorf("leaves somebody untold: %v", env)
		}
	}
}

// VTT-1503
func TestQAItemQuestionCountsOneThatAskedNothingAmongTheOrdinals(t *testing.T) {
	g := qaiqGameOf(t, qaiqAbility(false, qfxEach(
		qaiqAsk("caster", "target", "none", []any{"oscar"}),
		qaiqAsk("caster", "target", "got", []any{"mike"}), qaiqDrop("none"), qaiqDrop("got"),
	)), nil, qaiqState(t, map[string]qfxRefs{"carol": {"c": qfxRef("whiskey", "mike", "up", 1)}}))
	cmd := qfxTango("bravo", "carol")
	cmd.ReferenceId = ""
	g.use(cmd)
	q := g.question()
	if q.GetOrdinal() != 4 || q.GetAboutTargetId() != "carol" || q.GetName() != "got" {
		t.Errorf("the question is %v, want the fourth, about carol", q)
	}
	g.reply(qaiqPick("c"))
	if got := g.items(); !slices.Equal(got, []string{"remove carol/c"}) {
		t.Errorf("the use changes %q", got)
	}
}

// VTT-1505
func TestQAItemQuestionAChosenTargetIsAskedAsItself(t *testing.T) {
	for _, guests := range [][]string{nil, {"carol"}} {
		g := qaiqGameOf(t, qaiqAbility(false, qaiqTarget("who", "others"), qaiqChosen("who",
			qaiqAsk("target", "caster", "got", []any{"zulu", "mike"}), qaiqTo("got", "target", "echo", ""),
		)), nil, qaiqState(t, map[string]qfxRefs{"alpha": qaiqFull("a")}, guests...))
		cmd := qfxTango("bravo")
		cmd.ReferenceId = ""
		g.use(cmd)
		g.reply(qaiqWho("carol"))
		want := map[bool]string{true: "mike/ma", false: "zulu/a0a zulu/a1a mike/ma"}[guests == nil]
		q := g.question()
		if got := qaiqOffer(q); got != want || q.GetAskedActorId() != "carol" ||
			q.GetSheetActorId() != "alpha" || q.GetAboutTargetId() != "carol" {
			t.Errorf("guests %v: the question is %v, want %q", guests, q, want)
		}
		g.reply(qaiqPick("ma"))
		if got := g.items(); !slices.Equal(got, []string{
			"remove alpha/ma", "add carol/ma whiskey echo/ 1",
		}) {
			t.Errorf("guests %v: the use changes %q", guests, got)
		}
	}
}

// VTT-1500
func TestQAItemQuestionTheItemUsedIsChosenWithWhatTheUseLeftIt(t *testing.T) {
	golf := func(as string) qfxObj { return qaiqAsk("caster", "caster", as, []any{"mike", "echo"}, "golf") }
	ability := qaiqThrough(false, golf("first"), qaiqBy("first", "0 - 1"), golf("second"),
		qaiqOn("second", qfxObj{"state": "down", "by": "0 - 1"}), qfxChange(qfxObj{"by": "0 - 1"}))
	ability["usage"] = qfxObj{"tally": qfxObj{"cost": 2}}
	for _, c := range []struct {
		tally int32
		want  []string
	}{
		{6, []string{
			"change alpha/ref mike/up 4", "change alpha/ref mike/up 3",
			"change alpha/ref mike/down 2", "change alpha/ref mike/down 1",
		}},
		{4, nil},
	} {
		g := qaiqGameOf(t, ability, nil, qaiqState(t, map[string]qfxRefs{"alpha": {
			"ref": qfxRef("whiskey", "mike", "up", c.tally), "b": qfxRef("xray", "echo", "", 9),
		}}))
		g.use(qfxTango("bravo"))
		g.reply(qaiqPick("ref"))
		if c.want == nil {
			g.refused(qaiqPick("ref"), "Whiskey does not have that much left.")
			continue
		}
		g.reply(qaiqPick("ref"))
		if got := g.items(); !slices.Equal(got, c.want) {
			t.Errorf("of %d the use changes\n  %q\nwant\n  %q", c.tally, got, c.want)
		}
	}
}

// VTT-1500 VTT-1501
func TestQAItemQuestionAnItemAddedUnderAFreedIdIsAnother(t *testing.T) {
	golf := func(as string) qfxObj { return qaiqAsk("caster", "target", as, []any{"mike", "echo"}, "golf") }
	add := qfxAdd("whiskey", "echo", "", "1", "target")
	sheets := map[string]qfxRefs{
		"alpha": {"whiskey": qfxRef("whiskey", "mike", "up", 6)},
		"bravo": {"whiskey": qfxRef("whiskey", "mike", "up", 5), "b": qfxRef("xray", "echo", "", 3)},
	}
	for name, c := range map[string]struct {
		steps   []any
		turns   []qaiqTurn
		want    []string
		refusal string
	}{
		"the one added is chosen": {
			steps: []any{add, golf("first"), qaiqTo("first", "caster", "echo", ""), qaiqBy("first", "1")},
			turns: []qaiqTurn{qaiqTurnOf("mike/whiskey echo/b echo/whiskey-2", "whiskey-2")},
			want: []string{
				"add bravo/whiskey-2 whiskey echo/ 1", "remove bravo/whiskey-2",
				"add alpha/whiskey-2 whiskey echo/ 1", "change alpha/whiskey-2 echo/ 2",
			},
		},
		"the one removed is not the one added": {
			steps: []any{golf("first"), qaiqDrop("first"), add, qaiqBy("first", "1")},
			turns: []qaiqTurn{qaiqTurnOf("", "whiskey")}, refusal: qaiqGone,
		},
		"the one added, chosen after one removed": {
			steps: []any{
				golf("first"), qaiqDrop("first"), add, golf("second"), qaiqBy("second", "1"),
			},
			turns: []qaiqTurn{qaiqTurnOf("", "whiskey"), qaiqTurnOf("echo/b echo/whiskey", "whiskey")},
			want: []string{
				"remove bravo/whiskey", "add bravo/whiskey whiskey echo/ 1",
				"change bravo/whiskey echo/ 2",
			},
		},
		"the one moved away is not the one added": {
			steps: []any{
				golf("first"), qaiqTo("first", "caster", "echo", ""), add, golf("second"),
				qaiqDrop("second"), qaiqBy("first", "1"),
			},
			turns: []qaiqTurn{qaiqTurnOf("", "whiskey"), qaiqTurnOf("echo/b echo/whiskey", "whiskey")},
			want: []string{
				"remove bravo/whiskey", "add alpha/whiskey-2 whiskey echo/ 5",
				"add bravo/whiskey whiskey echo/ 1", "remove bravo/whiskey",
				"change alpha/whiskey-2 echo/ 6",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			qaiqPlay{
				ability: qaiqAbility(false, qfxEach(c.steps...)), sheets: sheets,
				turns: c.turns, want: c.want, refusal: c.refusal,
			}.run(t)
		})
	}
	used := qaiqPlay{
		ability: qaiqThrough(false, qfxDrop(), qfxAdd("whiskey", "echo", "", "1", "caster"),
			qaiqAsk("caster", "caster", "first", []any{"echo"}), qaiqOn("first", qfxObj{"place": "zulu"}),
			qfxChange(qfxObj{"state": "up"})),
	}
	g := qaiqGameOf(t, used.ability, nil, qaiqState(t, sheets))
	cmd := qfxTango("bravo")
	cmd.ReferenceId = "whiskey"
	g.use(cmd)
	if got := qaiqOffer(g.question()); got != "echo/whiskey" {
		t.Errorf("offers %q", got)
	}
	g.refused(qaiqPick("whiskey"), qaiqGone)
}
