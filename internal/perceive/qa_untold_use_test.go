package perceive_test

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

type qaEFUse struct {
	user, asked string
	targets     []string
	untold      []string
	kind        vttv1.Question_Kind
}

func (u qaEFUse) String() string {
	return fmt.Sprintf("%s on %v untold %v asks %q a %v", u.user, u.targets, u.untold, u.asked, u.kind)
}

func (u qaEFUse) used() *vttv1.AbilityUsed {
	return &vttv1.AbilityUsed{
		ActorId: u.user, AbilityId: "take", TargetIds: u.targets, UseId: "use-1", UntoldActorIds: u.untold,
		Rolls: []*vttv1.AbilityUsed_Roll{{Expression: "1d6", Results: []int32{4}, Sides: []int32{6}, Total: 4}},
	}
}

func (u qaEFUse) ask(ordinal int32, asked string, given ...*vttv1.Given) *vttv1.Envelope {
	q := &vttv1.Question{Ordinal: ordinal, Name: "pick", Kind: u.kind, Wording: "Which one?", AskedActorId: asked}
	if u.kind == vttv1.Question_KIND_ITEM {
		q.SheetActorId = "alba"
		if len(u.targets) > 0 {
			q.SheetActorId = u.targets[0]
		}
		q.Items = []*vttv1.Question_Item{
			{ReferenceId: "r-1", EntryId: "rope", Name: "Rope", Place: "belt"},
			{ReferenceId: "r-2", EntryId: "lamp", Name: "Lamp", Place: "belt"},
		}
	} else {
		q.Options = []*vttv1.Question_Option{{Label: "one", Name: "One"}, {Label: "two", Name: "Two"}}
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: &vttv1.UseAsked{
		UseId: "use-1", SoFar: u.used(), Given: given, Question: q}}}
}

func (u qaEFUse) given(ordinal int32) *vttv1.Given {
	g := &vttv1.Given{Ordinal: ordinal, Name: "pick", ChosenNames: []string{"Lamp"}}
	if u.kind == vttv1.Question_KIND_ITEM {
		g.ReferenceId = proto.String("r-2")
	} else {
		g.Option, g.ChosenNames = proto.String("one"), []string{"One"}
	}
	return g
}

func qaEFReply(g *vttv1.Given) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{UseReplied: &vttv1.UseReplied{UseId: "use-1", Given: g}}}
}

func qaEFBreakOff() *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: "use-1"}}}
}

func qaEFTold(t *testing.T, frames []*vttv1.Envelope) {
	t.Helper()
	for _, f := range frames {
		if len(f.GetAbilityUsed().GetUntoldActorIds()) != 0 || len(f.GetUseAsked().GetSoFar().GetUntoldActorIds()) != 0 {
			t.Errorf("a log is told who is not told: %v", f)
		}
	}
}

func qaEFSame(a, b []*vttv1.Envelope) bool {
	return slices.EqualFunc(a, b, func(x, y *vttv1.Envelope) bool { return proto.Equal(x, y) })
}

// run sends a log every entry of a use that asks twice, the second time of
// again, and answers what it is sent of each and whether it then waits.
func (u qaEFUse) run(t *testing.T, log, again string, breakAt int) (sent [][]*vttv1.Envelope, waits []bool) {
	t.Helper()
	l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
	steps := []*vttv1.Envelope{
		u.ask(1, u.asked), qaEFReply(u.given(1)), u.ask(2, again, u.given(1)), qaEFReply(u.given(2)),
		{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: u.used()}},
	}
	if breakAt > 0 {
		steps = append(steps[:breakAt:breakAt], qaEFBreakOff())
	}
	for _, e := range steps {
		frames := l.send(e)
		qaEFTold(t, frames)
		sent, waits = append(sent, frames), append(waits, l.shown.Waiting != nil)
	}
	return sent, waits
}

// VTT-1506 VTT-1455 VTT-1453
func TestQAEFAnUntoldUseIsToldToEveryLogButTheirs(t *testing.T) {
	withheld, heldByUntold := 0, 0
	for _, kind := range []vttv1.Question_Kind{vttv1.Question_KIND_ONE, vttv1.Question_KIND_ITEM} {
		for _, user := range []string{"bodil", "doris"} {
			for _, c := range []struct{ targets, untold []string }{
				{[]string{"alba"}, []string{"alba"}},
				{[]string{"alba", "cleo"}, []string{"alba", "cleo"}},
				{[]string{"alba", "cleo"}, []string{"cleo"}},
				{[]string{"alba", "eskil"}, []string{"eskil"}},
				{[]string{"eskil"}, []string{"eskil"}},
				{[]string{user}, []string{user}},
				{[]string{user, "alba"}, []string{"alba"}},
				{[]string{"gone", "alba"}, []string{"alba"}},
			} {
				for _, asked := range []string{user, "alba", ""} {
					for _, again := range []string{user, "alba", ""} {
						for breakAt := range 4 {
							if breakAt == 2 {
								continue
							}
							u := qaEFUse{user: user, asked: asked, targets: c.targets, untold: c.untold, kind: kind}
							sees := !slices.Contains(c.targets, "gone")
							open := u
							open.untold = nil
							for _, log := range []string{"alba", "bodil", "cleo"} {
								got, waits := u.run(t, log, again, breakAt)
								want, wantWaits := open.run(t, log, again, breakAt)
								name := fmt.Sprintf("%v then %q, broken off at %d, log %s", u, again, breakAt, log)
								if !slices.Contains(c.untold, log) {
									for i := range want {
										if !qaEFSame(got[i], want[i]) || waits[i] != wantWaits[i] {
											t.Errorf("%s, entry %d:\n got %v\nwant %v", name, i, got[i], want[i])
										}
									}
									continue
								}
								for i := range want {
									asksIt := sees && ((i == 0 && asked == log) || (i == 2 && again == log))
									endsIt := sees && ((i == 1 && asked == log) || (i == 3 && again == log))
									switch {
									case asksIt:
										heldByUntold++
										if !qaEFSame(got[i], want[i]) || !waits[i] {
											t.Errorf("%s, entry %d asks it:\n got %v\nwant %v", name, i, got[i], want[i])
										}
									case endsIt:
										if len(got[i]) != 1 || waits[i] {
											t.Errorf("%s, entry %d: the question it holds ends as %v, waits %v", name, i, got[i], waits[i])
										}
									default:
										withheld++
										if len(got[i]) != 0 || waits[i] {
											t.Errorf("%s, entry %d: sent %v, waits %v", name, i, got[i], waits[i])
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if withheld == 0 || heldByUntold == 0 {
		t.Fatalf("withheld %d, held %d: a side is not shown", withheld, heldByUntold)
	}
}

// VTT-1506
func TestQAEFOneUntoldAndChosenByAReplyIsNotToldOnward(t *testing.T) {
	for _, log := range []string{"alba", "cleo"} {
		l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
		u := qaEFUse{user: "bodil", targets: []string{"doris"}, kind: vttv1.Question_KIND_TARGET}
		first := u.ask(1, "bodil")
		first.GetUseAsked().Question.Options = nil
		first.GetUseAsked().Question.TargetIds = []string{"alba", "cleo"}
		if len(l.send(first)) != 1 {
			t.Fatalf("the log of %s is not told the first question", log)
		}
		reply := qaEFReply(&vttv1.Given{Ordinal: 1, TargetId: proto.String("alba")})
		reply.GetUseReplied().UntoldActorIds = []string{"alba"}
		end := l.send(reply)
		if len(end) != 1 || l.shown.Waiting != nil || (end[0].GetQuestionClosed() != nil) != (log == "alba") {
			t.Fatalf("the log of %s, which held it, is told its end as %v", log, end)
		}
		if r := end[0].GetUseReplied(); log == "cleo" && (r.GetGiven().GetTargetId() != "alba" || len(r.GetUntoldActorIds()) != 0) {
			t.Errorf("the log of cleo, looking on, is told the reply as %v", r)
		}
		used := u.used()
		used.ChosenTargetIds, used.UntoldActorIds = []string{"alba"}, []string{"alba"}
		frames := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: used}})
		qaEFTold(t, frames)
		if want := map[string]int{"alba": 0, "cleo": 1}[log]; len(frames) != want {
			t.Errorf("the log of %s is sent %v, want %d", log, frames, want)
		}
	}
}

// VTT-1508
func TestQAEFItemsAndTheOneChosenReachOnlyTheOneAsked(t *testing.T) {
	for _, user := range []string{"bodil", "doris"} {
		for _, untold := range [][]string{nil, {"cleo"}} {
			for _, asked := range []string{"bodil", "doris", "cleo", ""} {
				for _, log := range []string{"alba", "bodil", "cleo"} {
					u := qaEFUse{user: user, asked: asked, targets: []string{"cleo"}, untold: untold, kind: vttv1.Question_KIND_ITEM}
					name := fmt.Sprintf("%v, log %s", u, log)
					hidden := len(untold) > 0 && log == "cleo"
					l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
					earlier := []*vttv1.Given{
						{Ordinal: 1, Name: "way", Option: proto.String("one"), ChosenNames: []string{"One"}},
						{Ordinal: 2, Name: "first", ReferenceId: proto.String("r-9"), ChosenNames: []string{"Coin"}},
						{Ordinal: 3, Name: "both", Options: []string{"a", "b"}, ChosenNames: []string{"A", "B"}},
					}
					e := u.ask(4, asked, earlier...)
					want := proto.Clone(e.GetUseAsked()).(*vttv1.UseAsked)
					want.SoFar.UntoldActorIds = nil
					want.Given[1].ReferenceId, want.Given[1].ChosenNames = nil, nil
					if log != asked {
						want.Question.Items, want.Question.SheetActorId = nil, ""
					}
					frames := l.send(e)
					held := !hidden || asked == log
					if !held {
						if len(frames) != 0 {
							t.Errorf("%s: sent %v", name, frames)
						}
					} else if len(frames) != 1 || !proto.Equal(frames[0].GetUseAsked(), want) {
						t.Errorf("%s:\n got %v\nwant %v", name, frames, want)
					}
					end := l.send(qaEFReply(u.given(4)))
					whole := &vttv1.UseReplied{UseId: "use-1", Given: u.given(4)}
					if log != asked {
						whole.Given.ReferenceId, whole.Given.ChosenNames = nil, nil
					}
					if !held {
						if len(end) != 0 {
							t.Errorf("%s: the reply is sent as %v", name, end)
						}
					} else if len(end) != 1 || !proto.Equal(end[0].GetUseReplied(), whole) {
						t.Errorf("%s: the reply\n got %v\nwant %v", name, end, whole)
					}
				}
			}
		}
	}
}

// qaEFLate opens a log onto a world that already waits, by a perch or by the
// next event, and answers the questions it is sent.
func qaEFLate(t *testing.T, log string, e *vttv1.Envelope, byEvent bool) []*vttv1.UseAsked {
	t.Helper()
	eyes := perceive.Eyes{Shoulder: log}
	l := &qaQFLog{t: t, eyes: eyes, pr: perceive.New(eyes, nil), shown: engine.NewState(), world: qaQFWorld(t), seq: 60}
	e.Sequence = 55
	if err := engine.Apply(l.world, e); err != nil {
		t.Fatal(err)
	}
	var frames []*vttv1.Envelope
	if byEvent {
		frames = l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: "dusk"}}})
	} else {
		frames = l.perch(log)
	}
	qaEFTold(t, frames)
	var out []*vttv1.UseAsked
	for _, f := range frames {
		if f.GetUseAsked() != nil {
			out = append(out, f.GetUseAsked())
		}
	}
	return out
}

func (l *qaQFLog) perch(onto string) []*vttv1.Envelope {
	l.t.Helper()
	l.eyes = perceive.Eyes{Shoulder: onto}
	l.seq++
	frames := l.pr.Perch(l.eyes, l.shown, l.world, l.seq)
	for _, f := range frames {
		if err := engine.Apply(l.shown, f); err != nil {
			l.t.Fatalf("the log of %s refuses %v: %v", onto, f, err)
		}
	}
	return frames
}

// VTT-1511 VTT-1508
func TestQAEFALogThatOpensLateIsToldOnlyWhatItMayKnow(t *testing.T) {
	for _, byEvent := range []bool{false, true} {
		for _, untold := range [][]string{nil, {"alba"}, {"alba", "cleo"}} {
			for _, asked := range []string{"bodil", "alba", ""} {
				for _, log := range []string{"alba", "bodil", "cleo", "far"} {
					u := qaEFUse{user: "bodil", asked: asked, targets: []string{"alba", "cleo"}, untold: untold, kind: vttv1.Question_KIND_ITEM}
					want := log != "far" && (!slices.Contains(untold, log) || asked == log)
					got := qaEFLate(t, log, u.ask(2, asked, u.given(1)), byEvent)
					if (len(got) == 1) != want || len(got) > 1 {
						t.Errorf("%v, log %s, by event %v: sent %v, want told %v", u, log, byEvent, got, want)
						continue
					}
					if !want {
						continue
					}
					if q := got[0].Question; (len(q.Items) == 2) != (asked == log) || (q.SheetActorId != "") != (asked == log) {
						t.Errorf("%v, log %s: %v", u, log, q)
					}
					if g := got[0].Given[0]; g.ReferenceId != nil || g.ChosenNames != nil {
						t.Errorf("%v, log %s: the earlier reply is %v", u, log, g)
					}
				}
			}
		}
	}
}

// VTT-1511 VTT-1455
func TestQAEFALogResumedIsToldTheEndOfWhatItHeldAndNoMore(t *testing.T) {
	for _, log := range []string{"alba", "cleo"} {
		for _, later := range []string{"nothing", "a second question", "another use"} {
			l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
			u := qaEFUse{user: "bodil", asked: "alba", targets: []string{"alba"}, untold: []string{"alba"}, kind: vttv1.Question_KIND_ITEM}
			if len(l.send(u.ask(1, "alba"))) != 1 {
				t.Fatalf("the log of %s is not told the question", log)
			}
			missed := []*vttv1.Envelope{qaEFReply(u.given(1))}
			switch later {
			case "a second question":
				missed = append(missed, u.ask(2, "bodil", u.given(1)))
			case "another use":
				e := u.ask(1, "bodil")
				e.GetUseAsked().UseId, e.GetUseAsked().SoFar.UseId = "use-2", "use-2"
				missed = append(missed, e)
			}
			for _, e := range missed {
				l.seq++
				e.Sequence = l.seq
				if err := engine.Apply(l.world, e); err != nil {
					t.Fatal(err)
				}
			}
			l.pr = perceive.Resume(l.eyes, l.shown, l.world)
			frames := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: "dusk"}}})
			qaEFTold(t, frames)
			closed, asked := 0, 0
			for _, f := range frames {
				if f.GetQuestionClosed() != nil {
					closed++
				}
				if f.GetUseAsked() != nil {
					asked++
				}
			}
			wantAsked := 0
			if log == "cleo" && later != "nothing" {
				wantAsked = 1
			}
			if closed != 1 || asked != wantAsked || (l.shown.Waiting != nil) != (wantAsked == 1) {
				t.Errorf("log %s, missed %s: closed %d, asked %d, holds %v", log, later, closed, asked, l.shown.Waiting)
			}
		}
	}
}

// VTT-1506 VTT-1511 VTT-1455
func TestQAEFASpectatorMovingInAndOutOfTheUntold(t *testing.T) {
	for _, asked := range []string{"bodil", "alba", ""} {
		for _, kind := range []vttv1.Question_Kind{vttv1.Question_KIND_ONE, vttv1.Question_KIND_ITEM} {
			u := qaEFUse{user: "bodil", asked: asked, targets: []string{"alba"}, untold: []string{"alba"}, kind: kind}
			l := qaQFOpenLog(t, perceive.Eyes{Shoulder: "cleo"})
			if len(l.send(u.ask(1, asked))) != 1 {
				t.Fatalf("%v: the onlooker is not told", u)
			}
			for round := range 2 {
				in := l.perch("alba")
				qaEFTold(t, in)
				if asked == "alba" {
					if l.shown.Waiting == nil {
						t.Errorf("%v: the one asked holds no question after %v", u, in)
					}
				} else {
					if len(in) != 1 || in[0].GetQuestionClosed().GetUseId() != "use-1" || l.shown.Waiting != nil {
						t.Errorf("%v, round %d: moving in sends %v", u, round, in)
					}
					if more := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{
						NarrationAdded: &vttv1.NarrationAdded{Text: "dusk"}}}); len(more) != 1 || l.shown.Waiting != nil {
						t.Errorf("%v: the next event sends %v", u, more)
					}
				}
				out := l.perch("cleo")
				qaEFTold(t, out)
				if l.shown.Waiting == nil {
					t.Errorf("%v, round %d: moving out sends %v", u, round, out)
				}
			}
			l.perch("alba")
			held := l.shown.Waiting != nil
			frames := l.send(qaEFBreakOff())
			if want := map[bool]int{true: 1, false: 0}[held]; len(frames) != want || l.shown.Waiting != nil {
				t.Errorf("%v: broken off, held %v, sends %v", u, held, frames)
			}
			if out := l.perch("cleo"); len(out) != 0 {
				t.Errorf("%v: after the end, moving out sends %v", u, out)
			}
		}
	}
}

// VTT-1506
func TestQAEFTheOneRobbedStillSeesItsOwnSheetChange(t *testing.T) {
	l := qaQFOpenLog(t, perceive.Eyes{Shoulder: "alba"})
	added := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
		ActorId: "alba", ReferenceId: "r-2", Reference: &vttv1.Reference{EntryId: "lamp", Place: "belt", Tally: proto.Int32(0)}}}})
	if len(added) != 1 || added[0].GetReferenceAdded().GetReference().Tally == nil {
		t.Errorf("the item arrives as %v", added)
	}
	u := qaEFUse{user: "bodil", targets: []string{"alba"}, untold: []string{"alba"}}
	if f := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: u.used()}}); len(f) != 0 {
		t.Errorf("the use is sent as %v", f)
	}
	f := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{ReferenceRemoved: &vttv1.ReferenceRemoved{
		ActorId: "alba", ReferenceId: "r-2"}}})
	if len(f) != 1 || len(l.shown.Actors["alba"].References) != 0 {
		t.Errorf("the loss is sent as %v", f)
	}
}

func qaEFRefer(id string, r *vttv1.Reference) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
		ActorId: qaRCMate, ReferenceId: id, Reference: r}}}
}

func qaEFRerefer(id string, r *vttv1.Reference) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
		ActorId: qaRCMate, ReferenceId: id, Place: r.Place, State: r.State, Tally: r.Tally}}}
}

func qaEFUnrefer(id string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{ReferenceRemoved: &vttv1.ReferenceRemoved{
		ActorId: qaRCMate, ReferenceId: id}}}
}

func qaEFGive(name string, r *vttv1.Resource) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceAdded{ResourceAdded: &vttv1.ResourceAdded{
		ActorId: qaRCMate, Resource: name, Value: proto.Clone(r).(*vttv1.Resource)}}}
}

func (l *qaRCLog) sheetMatches(name string) {
	l.t.Helper()
	w, g := l.world.Actors[qaRCMate], l.fold.Actors[qaRCMate]
	same := len(w.Resources) == len(g.Resources) && len(w.References) == len(g.References)
	for k, r := range w.Resources {
		same = same && proto.Equal(r, g.Resources[k])
	}
	for k, r := range w.References {
		same = same && proto.Equal(r, g.References[k])
	}
	if !same {
		l.t.Errorf("%s: the log holds\n%v\nthe world\n%v", name, g, w)
	}
}

// qaEFUnseen shows mate once, shuts the door, lets change pass unseen and
// answers the frames about mate that the opened door brings.
func qaEFUnseen(t *testing.T, a *vttv1.Actor, resume bool, change ...*vttv1.Envelope) (*qaRCLog, []*vttv1.Envelope) {
	t.Helper()
	l := qaRCTable(t, true)
	l.enter(a, qaRCMateTok, 5)
	l.sheetMatches("before")
	l.emit(qaRCDoor(false))
	for _, e := range change {
		if f := qaRCAbout(l.emit(e), qaRCMate); len(f) != 0 {
			t.Errorf("a change out of sight is sent: %v", f)
		}
	}
	if resume {
		l.drop(qaRCDoor(true))
		l.resume()
		return l, l.emit(qaRCNarrate())
	}
	return l, l.emit(qaRCDoor(true))
}

func qaEFLandable(from, to *vttv1.Resource) bool {
	lo, hi := int64(to.Min), int64(math.MaxInt32)
	if to.Max > 0 {
		hi = int64(to.Max)
	}
	now, need := int64(to.Current), int64(to.Current)-int64(from.Current)
	if now < lo || now > hi {
		return false
	}
	return need <= math.MaxInt32 && need >= math.MinInt32 || now == lo && need > 0
}

// VTT-1492
func TestQAEFEachResourceIsCorrectedByTheFewestTrueFrames(t *testing.T) {
	values := []int32{math.MinInt32, -7, 0, 5, math.MaxInt32}
	type bounds struct{ min, max int32 }
	all := []bounds{{0, 0}, {0, 9}, {-7, 9}, {-7, 0}, {3, 0}, {3, 9}, {math.MinInt32, math.MaxInt32}, {math.MinInt32, 0}, {0, -4}}
	shapes := map[string]int{}
	for _, a := range all {
		for _, b := range all {
			for _, x := range values {
				for _, y := range values {
					from := &vttv1.Resource{Current: x, Min: a.min, Max: a.max}
					to := &vttv1.Resource{Current: y, Min: b.min, Max: b.max}
					member := qaRCMember(qaRCMate, "Mate", map[string]int32{"reach": 1},
						map[string]*vttv1.Resource{"pool": proto.Clone(from).(*vttv1.Resource)})
					l, frames := qaEFUnseen(t, member, false, qaRCResRemove(qaRCMate, "pool"), qaEFGive("pool", to))
					name := fmt.Sprintf("%v to %v", from, to)
					l.sheetMatches(name)
					var got string
					for _, f := range qaRCAbout(frames, qaRCMate) {
						switch p := f.Payload.(type) {
						case *vttv1.Envelope_ResourceRemoved:
							got += "-"
						case *vttv1.Envelope_ResourceAdded:
							got += "+"
						case *vttv1.Envelope_ResourceChanged:
							got += "="
							if c := p.ResourceChanged; c.Changed != nil || c.BufferOf != "" || c.SpilledFrom != "" || c.Reason != "" {
								t.Errorf("%s: a correction states %v", name, c)
							}
						default:
							got += fmt.Sprintf("%T", p)
						}
						if bare := (&vttv1.Envelope{Sequence: *l.seq, Payload: f.Payload}); !proto.Equal(f, bare) {
							t.Errorf("%s: the envelope is %v", name, f)
						}
					}
					want := "-+"
					switch {
					case proto.Equal(from, to):
						want = ""
					case a == b && qaEFLandable(from, to) && int64(y)-int64(x) <= math.MaxInt32:
						want = "="
					}
					shapes[want]++
					if got != want {
						t.Errorf("%s: corrected by %q, want %q", name, got, want)
					}
				}
			}
		}
	}
	if len(shapes) != 3 {
		t.Fatalf("only %v are shown", shapes)
	}
}

// VTT-1164 VTT-1492
func TestQAEFATallyAndAMinimumChangedUnseenAreCorrectedAtSight(t *testing.T) {
	tallies := []*int32{nil, proto.Int32(0), proto.Int32(3)}
	for _, resume := range []bool{false, true} {
		for i, a := range tallies {
			for j, b := range tallies {
				for _, entry := range []string{"rope", "lamp"} {
					from := &vttv1.Reference{EntryId: "rope", Place: "belt", State: "coiled", Tally: a}
					to := &vttv1.Reference{EntryId: entry, Place: "belt", State: "coiled", Tally: b}
					member := qaRCMember(qaRCMate, "Mate", map[string]int32{"reach": 1}, map[string]*vttv1.Resource{"pool": {Current: 4, Min: 2, Max: 9}})
					member.References = map[string]*vttv1.Reference{"r-1": from}
					change := []*vttv1.Envelope{qaEFRerefer("r-1", to)}
					if entry != "rope" {
						change = []*vttv1.Envelope{qaEFUnrefer("r-1"), qaEFRefer("r-1", to)}
					}
					l, frames := qaEFUnseen(t, member, resume, change...)
					name := fmt.Sprintf("%v to %v, resumed %v", from, to, resume)
					l.sheetMatches(name)
					var got []string
					for _, f := range frames {
						switch p := f.Payload.(type) {
						case *vttv1.Envelope_ReferenceRemoved:
							got = append(got, "removed")
						case *vttv1.Envelope_ReferenceAdded:
							got = append(got, "added")
						case *vttv1.Envelope_ReferenceChanged:
							got = append(got, "changed")
							if !proto.Equal(p.ReferenceChanged, qaEFRerefer("r-1", to).GetReferenceChanged()) {
								t.Errorf("%s: %v", name, p.ReferenceChanged)
							}
						case *vttv1.Envelope_ActorAdded, *vttv1.Envelope_ActorRemoved, *vttv1.Envelope_ResourceAdded,
							*vttv1.Envelope_ResourceRemoved, *vttv1.Envelope_ResourceChanged:
							t.Errorf("%s: sent %v", name, f)
						}
					}
					want := []string{"changed"}
					switch {
					case entry != "rope":
						want = []string{"removed", "added"}
					case i == j:
						want = nil
					}
					if !slices.Equal(got, want) {
						t.Errorf("%s: corrected by %v, want %v", name, got, want)
					}
				}
			}
		}
		member := qaRCMember(qaRCMate, "Mate", map[string]int32{"reach": 1}, map[string]*vttv1.Resource{"pool": {Current: 4, Max: 9}})
		l, _ := qaEFUnseen(t, member, resume, qaRCResRemove(qaRCMate, "pool"), qaEFGive("pool", &vttv1.Resource{Current: 4, Min: -3, Max: 9}))
		l.sheetMatches(fmt.Sprintf("a minimum alone, resumed %v", resume))
	}
}

// VTT-1492 VTT-1164
func TestQAEFACorrectionWalksNamesThenConditionsThenReferences(t *testing.T) {
	member := qaRCMember(qaRCMate, "Mate", map[string]int32{"reach": 1}, map[string]*vttv1.Resource{
		"a": {Current: 1, Max: 5}, "B": {Current: 1, Max: 5}, "c": {Current: 1, Max: 5}, "d": {Current: 1, Max: 5}})
	member.References = map[string]*vttv1.Reference{"r-2": {EntryId: "rope"}, "R-1": {EntryId: "lamp", Tally: proto.Int32(1)}}
	l, frames := qaEFUnseen(t, member, false,
		qaEFRerefer("r-2", &vttv1.Reference{Tally: proto.Int32(0)}), qaEFRerefer("R-1", &vttv1.Reference{}),
		qaRCCondition(qaRCMate, "dazed"), qaRCResChange(qaRCMate, "d", 2, 3), qaRCResRemove(qaRCMate, "c"),
		qaRCResRemove(qaRCMate, "a"), qaEFGive("a", &vttv1.Resource{Current: 1, Min: 1, Max: 5}),
		qaEFGive("b", &vttv1.Resource{Current: -2, Min: -2}), qaRCResChange(qaRCMate, "B", 4, 5))
	l.sheetMatches("walk")
	var got []string
	for _, f := range frames {
		switch p := f.Payload.(type) {
		case *vttv1.Envelope_ResourceRemoved:
			got = append(got, "-"+p.ResourceRemoved.Resource)
		case *vttv1.Envelope_ResourceAdded:
			got = append(got, "+"+p.ResourceAdded.Resource)
		case *vttv1.Envelope_ResourceChanged:
			got = append(got, "="+p.ResourceChanged.Resource)
		case *vttv1.Envelope_ConditionApplied:
			got = append(got, "!"+p.ConditionApplied.ConditionId)
		case *vttv1.Envelope_ReferenceChanged:
			got = append(got, "="+p.ReferenceChanged.ReferenceId)
		}
	}
	if want := []string{"=B", "-a", "+a", "+b", "-c", "=d", "!dazed", "=R-1", "=r-2"}; !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
}

// VTT-1493 VTT-1164
func TestQAEFMinimumsAndTalliesReachALogInSight(t *testing.T) {
	l := qaRCTable(t, true)
	member := qaRCMember(qaRCMate, "Mate", nil, map[string]*vttv1.Resource{"pool": {Current: 4, Min: -3, Max: 9}})
	member.References = map[string]*vttv1.Reference{"r-1": {EntryId: "rope", Tally: proto.Int32(0)}, "r-2": {EntryId: "rope"}}
	l.enter(member, qaRCMateTok, 5)
	l.sheetMatches("introduced")
	for _, e := range []*vttv1.Envelope{
		{Payload: &vttv1.Envelope_ResourceChanged{ResourceChanged: &vttv1.ResourceChanged{ActorId: qaRCMate, Resource: "pool",
			Delta: -9, NewValue: -3, Changed: proto.Int32(-7), BufferOf: "nerve", SpilledFrom: "calm", Reason: "qa cause"}}},
		qaEFRerefer("r-1", &vttv1.Reference{Place: "belt"}), qaEFRerefer("r-2", &vttv1.Reference{Tally: proto.Int32(0)}),
		qaEFRefer("r-3", &vttv1.Reference{EntryId: "lamp", Tally: proto.Int32(7)}),
	} {
		frames := l.emit(e)
		want := proto.Clone(e).(*vttv1.Envelope)
		want.ParticipantId, want.ActorRole = "", ""
		if c := want.GetResourceChanged(); c != nil {
			c.Reason = ""
		}
		if len(frames) != 1 || !proto.Equal(frames[0], want) {
			t.Errorf("sent %v, want %v", frames, want)
		}
		l.sheetMatches("forwarded")
	}
	names := make([]string, 0, 3)
	for k := range l.fold.Actors[qaRCMate].References {
		names = append(names, k)
	}
	sort.Strings(names)
	if !slices.Equal(names, []string{"r-1", "r-2", "r-3"}) {
		t.Errorf("the log holds %v", names)
	}
}
