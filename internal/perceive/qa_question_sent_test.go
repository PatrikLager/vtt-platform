package perceive_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

const (
	qaQFCaster = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	qaQFTarget = vttv1.AbilityUsed_Operand_SCOPE_TARGET
	qaQFItem   = vttv1.AbilityUsed_Operand_SCOPE_ITEM
	qaQFNone   = vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED
)

// qaQFWorld holds alba, bodil and cleo, party members, and doris and eskil,
// who are not, in one room, and far and gone, one of each, in another.
func qaQFWorld(t *testing.T) *engine.State {
	t.Helper()
	party, other := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	st := engine.NewState()
	seq := int64(0)
	apply := func(e *vttv1.Envelope) {
		seq++
		e.Sequence = seq
		if err := engine.Apply(st, e); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"room", "attic"} {
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: id, Name: id, GridWidth: 8, GridHeight: 8}}})
	}
	for i, a := range []struct {
		id, scene string
		kind      vttv1.ActorKind
	}{
		{"alba", "room", party}, {"bodil", "room", party}, {"cleo", "room", party},
		{"doris", "room", other}, {"eskil", "room", other},
		{"far", "attic", party}, {"gone", "attic", other},
	} {
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: a.id, Name: "Name of " + a.id, Kind: a.kind}}}})
		if a.id == "alba" {
			apply(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
				ActorControlGranted: &vttv1.ActorControlGranted{ActorId: "alba", ParticipantId: "p-1", Kind: party}}})
		}
		apply(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "t-" + a.id, SceneId: a.scene, ActorId: a.id, Position: &vttv1.GridPosition{X: int32(i), Y: 2}}}})
	}
	return st
}

// qaQFLog is one log's decision, its fold and the world it is decided from.
type qaQFLog struct {
	t     *testing.T
	eyes  perceive.Eyes
	pr    *perceive.Projection
	shown *engine.State
	world *engine.State
	seq   int64
}

func qaQFOpenLog(t *testing.T, eyes perceive.Eyes) *qaQFLog {
	t.Helper()
	l := &qaQFLog{t: t, eyes: eyes, pr: perceive.New(eyes, nil), shown: engine.NewState(), world: qaQFWorld(t), seq: 50}
	for _, f := range l.pr.Perch(eyes, l.shown, l.world, l.seq) {
		if err := engine.Apply(l.shown, f); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// send folds env onto the world and the log, and answers the frames sent.
func (l *qaQFLog) send(env *vttv1.Envelope) []*vttv1.Envelope {
	l.t.Helper()
	l.seq++
	env.Sequence, env.EventId = l.seq, fmt.Sprintf("qf-%d", l.seq)
	env.ParticipantId, env.ActorRole, env.SessionId = "p-dm", "dm", "s-1"
	whole := proto.Clone(env)
	if err := engine.Apply(l.world, env); err != nil {
		l.t.Fatalf("the world refuses %T: %v", env.Payload, err)
	}
	var waiting *vttv1.UseAsked
	if l.world.Waiting != nil {
		waiting = proto.Clone(l.world.Waiting).(*vttv1.UseAsked)
	}
	frames := l.pr.Event(l.eyes, env, l.shown, l.world)
	// VTT-1454
	if !proto.Equal(env, whole) || (waiting != nil && !proto.Equal(l.world.Waiting, waiting)) {
		l.t.Errorf("sending to %v changed the world's entry:\n%v\nwas\n%v", l.eyes, env, whole)
	}
	for _, f := range frames {
		// VTT-272
		if f.ParticipantId != "" || f.ActorRole != "" {
			l.t.Errorf("%T names who sent it: %q %q", f.Payload, f.ParticipantId, f.ActorRole)
		}
		if err := engine.Apply(l.shown, f); err != nil {
			l.t.Fatalf("the log of %v refuses %T: %v", l.eyes, f.Payload, err)
		}
	}
	return frames
}

func (l *qaQFLog) ask(u *vttv1.UseAsked) *vttv1.UseAsked {
	l.t.Helper()
	frames := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: u}})
	if len(frames) == 0 {
		return nil
	}
	if len(frames) != 1 || frames[0].GetUseAsked() == nil {
		l.t.Fatalf("the log of %v is sent %v for one question", l.eyes, frames)
	}
	return frames[0].GetUseAsked()
}

func qaQFOperand(scope, word vttv1.AbilityUsed_Operand_Scope, key string, v int32) *vttv1.AbilityUsed_Operand {
	o := &vttv1.AbilityUsed_Operand{Scope: scope, Kind: vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: key, Value: v}
	if word != qaQFNone {
		o.Word, o.WordScope = "wide", word
	}
	return o
}

func qaQFFigure(v int32, operands ...*vttv1.AbilityUsed_Operand) *vttv1.Question_Figure {
	return &vttv1.Question_Figure{Value: v, Operands: operands}
}

func qaQFPlain(user, asked, about string, targets ...string) *vttv1.UseAsked {
	return &vttv1.UseAsked{
		UseId: "use-1",
		SoFar: &vttv1.AbilityUsed{ActorId: user, AbilityId: "push", TargetIds: targets, UseId: "use-1"},
		Question: &vttv1.Question{
			Ordinal: 1, Name: "way", Kind: vttv1.Question_KIND_ONE, Wording: "Which way?",
			AskedActorId: asked, AboutTargetId: about,
			Options: []*vttv1.Question_Option{{Label: "one", Name: "One"}, {Label: "two", Name: "Two"}},
		},
	}
}

func qaQFRead(o *vttv1.AbilityUsed_Operand, userInParty, aboutInParty bool) bool {
	in := func(s vttv1.AbilityUsed_Operand_Scope) bool {
		if s == qaQFTarget {
			return aboutInParty
		}
		return userInParty
	}
	return in(o.GetScope()) && (o.GetWordScope() == qaQFNone || in(o.GetWordScope()))
}

// VTT-1454
func TestQAQFAFigureReadFromACreatureIsSentToTheAskedLogAlone(t *testing.T) {
	scopes := []vttv1.AbilityUsed_Operand_Scope{qaQFCaster, qaQFTarget, qaQFItem}
	party := map[string]bool{"alba": true, "bodil": true, "doris": false, "eskil": false}
	withheld, kept := 0, 0
	for _, user := range []string{"bodil", "doris"} {
		for _, about := range []string{"alba", "eskil"} {
			for _, asked := range []string{user, about, ""} {
				for _, log := range []string{"alba", "bodil", "cleo"} {
					for _, scope := range scopes {
						for _, word := range append([]vttv1.AbilityUsed_Operand_Scope{qaQFNone}, scopes...) {
							name := fmt.Sprintf("%s on %s, asked %q, log %s, %v %v", user, about, asked, log, scope, word)
							op := qaQFOperand(scope, word, "reach", 7)
							own := asked == log
							sent := own || qaQFRead(op, party[user], party[about])
							u := qaQFPlain(user, asked, about, about)
							q := u.Question
							q.Budget = qaQFFigure(11, op)
							q.AtLeast = qaQFFigure(12, qaQFOperand(qaQFCaster, qaQFNone, "base", 1), op)
							q.AtMost = qaQFFigure(13, op)
							q.Options[0].Cost = qaQFFigure(14, op)
							q.Options[1].Cost = qaQFFigure(15)
							want := proto.Clone(q).(*vttv1.Question)
							if !sent {
								withheld++
								want.Budget, want.AtLeast, want.AtMost, want.Options[0].Cost = nil, nil, nil, nil
							} else {
								kept++
							}
							if !own && !party[user] {
								want.AtLeast = nil
							}
							got := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).ask(u)
							if !proto.Equal(got.GetQuestion(), want) {
								t.Errorf("%s:\n got %v\nwant %v", name, got.GetQuestion(), want)
							}
						}
					}
				}
			}
		}
	}
	if withheld == 0 || kept == 0 {
		t.Fatalf("withheld %d, kept %d: the table shows one side only", withheld, kept)
	}
}

// VTT-1454
func TestQAQFEachFigureIsJudgedByItself(t *testing.T) {
	mine, theirs := qaQFOperand(qaQFCaster, qaQFNone, "reach", 3), qaQFOperand(qaQFTarget, qaQFNone, "load", 9)
	make4 := func(theirsAt int) *vttv1.UseAsked {
		u := qaQFPlain("bodil", "bodil", "eskil", "eskil")
		ops := [4]*vttv1.AbilityUsed_Operand{mine, mine, mine, mine}
		ops[theirsAt] = theirs
		u.Question.Budget, u.Question.AtLeast = qaQFFigure(1, ops[0]), qaQFFigure(2, ops[1])
		u.Question.AtMost, u.Question.Options[1].Cost = qaQFFigure(3, ops[2]), qaQFFigure(4, ops[3])
		return u
	}
	for i := range 4 {
		u := make4(i)
		want := proto.Clone(u.Question).(*vttv1.Question)
		switch i {
		case 0:
			want.Budget = nil
		case 1:
			want.AtLeast = nil
		case 2:
			want.AtMost = nil
		case 3:
			want.Options[1].Cost = nil
		}
		if got := qaQFOpenLog(t, perceive.Eyes{Shoulder: "alba"}).ask(u); !proto.Equal(got.GetQuestion(), want) {
			t.Errorf("creature's figure %d:\n got %v\nwant %v", i, got.GetQuestion(), want)
		}
	}
}

// VTT-1454
func TestQAQFConditionsAndTheOptionsTheyDecide(t *testing.T) {
	party := map[string]bool{"alba": true, "bodil": true, "doris": false, "eskil": false}
	mixed := 0
	for _, user := range []string{"bodil", "doris"} {
		for _, about := range []string{"alba", "eskil"} {
			for _, asked := range []string{user, about, ""} {
				for _, log := range []string{"alba", "bodil", "cleo"} {
					for _, pair := range [][]*vttv1.AbilityUsed_Operand{
						{qaQFOperand(qaQFCaster, qaQFNone, "reach", 3)},
						{qaQFOperand(qaQFTarget, qaQFNone, "load", 9)},
						{qaQFOperand(qaQFItem, qaQFNone, "size", 2)},
						{qaQFOperand(qaQFCaster, qaQFTarget, "reach", 3)},
						{qaQFOperand(qaQFCaster, qaQFNone, "reach", 3), qaQFOperand(qaQFTarget, qaQFNone, "load", 9)},
						{qaQFOperand(qaQFTarget, qaQFNone, "load", 9), qaQFOperand(qaQFCaster, qaQFNone, "reach", 3)},
					} {
						u := qaQFPlain(user, asked, about, about)
						u.Question.Conditions = pair
						want := proto.Clone(u.Question).(*vttv1.Question)
						if log != asked {
							want.Conditions = nil
							for _, o := range pair {
								if !qaQFRead(o, party[user], party[about]) {
									want.Options = nil
								}
							}
							if len(pair) == 2 && want.Options == nil && party[user] != party[about] {
								mixed++
							}
						}
						got := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).ask(u)
						if !proto.Equal(got.GetQuestion(), want) {
							t.Errorf("%s on %s, asked %q, log %s, %v:\n got %v\nwant %v", user, about, asked, log, pair,
								got.GetQuestion(), want)
						}
					}
				}
			}
		}
	}
	if mixed == 0 {
		t.Fatal("no question had conditions of both kinds")
	}
}

// VTT-1454
func TestQAQFAQuestionToTheDMIsCutForEyesWithNoShoulder(t *testing.T) {
	u := qaQFPlain("bodil", "", "eskil", "eskil")
	u.Question.Kind = vttv1.Question_KIND_RULING
	u.Question.Budget = qaQFFigure(1, qaQFOperand(qaQFTarget, qaQFNone, "load", 9))
	u.Question.Conditions = []*vttv1.AbilityUsed_Operand{qaQFOperand(qaQFTarget, qaQFNone, "load", 9)}
	got := qaQFOpenLog(t, perceive.Eyes{Controller: "p-1"}).ask(u)
	if got == nil {
		t.Fatal("eyes that see everyone are sent no question")
	}
	if q := got.Question; q.Budget != nil || len(q.Conditions) != 0 || len(q.Options) != 0 {
		t.Errorf("sent %v", q)
	}
}

// VTT-1453
func TestQAQFAUseIsSentOnlyToALogThatSawEveryoneItNames(t *testing.T) {
	for _, c := range []struct {
		name, user string
		targets    []string
		chosen     []string
		room, far  bool
	}{
		{"all in the room", "bodil", []string{"doris", "eskil"}, []string{"cleo"}, true, false},
		{"no target", "bodil", nil, nil, true, false},
		{"an unseen user", "gone", []string{"doris"}, nil, false, false},
		{"an unseen user of the party", "far", []string{"doris"}, nil, false, false},
		{"the first target unseen", "bodil", []string{"gone", "doris"}, nil, false, false},
		{"the last target unseen", "bodil", []string{"doris", "gone"}, nil, false, false},
		{"a target of the party unseen", "bodil", []string{"doris", "far"}, nil, false, false},
		{"a chosen one unseen", "bodil", []string{"doris"}, []string{"gone"}, false, false},
		{"the last chosen one unseen", "bodil", []string{"doris"}, []string{"eskil", "gone"}, false, false},
		{"a chosen one alone unseen", "bodil", nil, []string{"far"}, false, false},
		{"all in the attic", "far", []string{"gone"}, []string{"gone"}, false, true},
	} {
		for log, want := range map[string]bool{"alba": c.room, "bodil": c.room, "far": c.far} {
			u := qaQFPlain(c.user, c.user, "", c.targets...)
			u.SoFar.ChosenTargetIds = c.chosen
			if got := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).ask(u); (got != nil) != want {
				t.Errorf("%s: the question to the log of %s is %v, want sent %v", c.name, log, got, want)
			}
			l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
			used := proto.Clone(u.SoFar).(*vttv1.AbilityUsed)
			frames := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: used}})
			if (len(frames) == 1) != want {
				t.Errorf("%s: the use to the log of %s is %v, want sent %v", c.name, log, frames, want)
			}
		}
	}
}

func qaQFWholeUse(user, about string) *vttv1.AbilityUsed {
	all := func() []*vttv1.AbilityUsed_Operand {
		return []*vttv1.AbilityUsed_Operand{
			qaQFOperand(qaQFCaster, qaQFNone, "reach", 31), qaQFOperand(qaQFTarget, qaQFNone, "load", 43),
			qaQFOperand(qaQFItem, qaQFNone, "size", 4), qaQFOperand(qaQFCaster, qaQFTarget, "width", 5),
		}
	}
	u := &vttv1.AbilityUsed{
		ActorId: user, AbilityId: "push", TargetIds: []string{about}, UseId: "use-1", OutcomeSummary: "so far",
		ReferenceId: "r-1", EntryId: "rope", ChosenTargetIds: []string{"cleo"},
		Outcomes: []*vttv1.AbilityUsed_Outcome{{TargetId: about, Result: "yes", Total: 9}},
		Compared: []*vttv1.AbilityUsed_Roll{{Expression: "@target.load", Total: 43, TargetId: about, Operands: all()}},
		Rolls: []*vttv1.AbilityUsed_Roll{{
			Expression: "2d6", Results: []int32{5, 2}, Sides: []int32{6, 6}, Total: 7, TargetId: about, Operands: all(),
			Readings: []*vttv1.AbilityUsed_Reading{{Expression: "plain", Value: 5, TargetId: about}},
		}},
	}
	for _, o := range all() {
		u.Rolls = append(u.Rolls, &vttv1.AbilityUsed_Roll{
			Expression: o.Key, Total: o.Value, TargetId: about, Operands: []*vttv1.AbilityUsed_Operand{o}})
		u.Rolls[0].Readings = append(u.Rolls[0].Readings, &vttv1.AbilityUsed_Reading{
			Expression: o.Key, Value: o.Value, TargetId: about, Operands: []*vttv1.AbilityUsed_Operand{o}})
		u.Lookups = append(u.Lookups, &vttv1.AbilityUsed_Lookup{
			Chart: "weights", Word: "heavy", TargetId: about,
			Keys: []*vttv1.AbilityUsed_Lookup_Key{{Name: o.Key, Number: o.Value, Operands: []*vttv1.AbilityUsed_Operand{o}}}})
	}
	return u
}

// VTT-1453 VTT-1454
func TestQAQFWhatAUseDidSoFarIsCutAsTheUseIs(t *testing.T) {
	for _, user := range []string{"bodil", "doris"} {
		for _, about := range []string{"alba", "eskil"} {
			for _, asked := range []string{user, about, ""} {
				for _, log := range []string{"alba", "bodil", "cleo"} {
					frames := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).send(&vttv1.Envelope{
						Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: qaQFWholeUse(user, about)}})
					if len(frames) != 1 {
						t.Fatalf("the use itself is sent as %v", frames)
					}
					u := qaQFPlain(user, asked, about, about)
					u.SoFar = qaQFWholeUse(user, about)
					got := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).ask(u)
					if !proto.Equal(got.GetSoFar(), frames[0].GetAbilityUsed()) {
						t.Errorf("%s on %s asked %q, log %s:\n got %v\nwant %v", user, about, asked, log,
							got.GetSoFar(), frames[0].GetAbilityUsed())
					}
					if len(got.GetSoFar().GetCompared()) != 0 || len(got.GetSoFar().GetRolls()) == 0 {
						t.Errorf("sent %v", got.GetSoFar())
					}
					if kept := got.GetSoFar().GetReferenceId() != ""; kept != (user == "bodil") {
						t.Errorf("%s: reference kept %v", user, kept)
					}
				}
			}
		}
	}
}

// VTT-1464
func TestQAQFAnOfferedTargetALogDoesNotSeeIsLeftOut(t *testing.T) {
	for _, log := range []string{"alba", "bodil"} {
		for _, c := range []struct{ offered, want []string }{
			{[]string{"eskil", "gone", "alba", "far", "doris"}, []string{"eskil", "alba", "doris"}},
			{[]string{"gone", "far"}, nil},
			{[]string{"doris", "eskil"}, []string{"doris", "eskil"}},
		} {
			u := qaQFPlain("bodil", "bodil", "", "doris")
			u.Question.Kind, u.Question.Options, u.Question.TargetIds = vttv1.Question_KIND_TARGET, nil, c.offered
			got := qaQFOpenLog(t, perceive.Eyes{Shoulder: log}).ask(u)
			if got == nil {
				t.Fatalf("the log of %s is sent nothing", log)
			}
			want := c.want
			if log != "bodil" {
				want = nil
			}
			if !slices.Equal(got.Question.TargetIds, want) {
				t.Errorf("the log of %s is offered %q of %q, want %q", log, got.Question.TargetIds, c.offered, want)
			}
			if s := got.String(); strings.Contains(s, `"gone"`) || strings.Contains(s, `"far"`) {
				t.Errorf("the log of %s is told of one it does not see: %s", log, s)
			}
		}
	}
}

func qaQFReply(target *string, ordinal int32) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{UseReplied: &vttv1.UseReplied{
		UseId: "use-1", Given: &vttv1.Given{
			Ordinal: ordinal, Name: "who", Option: proto.String("one"), Number: proto.Int32(0),
			TargetId: target, Text: proto.String(""), ChosenNames: []string{"One"}},
	}}}
}

// VTT-1455
func TestQAQFAnEndReachesExactlyTheLogsThatHoldTheQuestion(t *testing.T) {
	for _, log := range []string{"alba", "cleo", "far"} {
		for name, end := range map[string]*vttv1.Envelope{
			"a seen target":   qaQFReply(proto.String("eskil"), 1),
			"an unseen one":   qaQFReply(proto.String("gone"), 1),
			"an unseen party": qaQFReply(proto.String("far"), 1),
			"no target":       qaQFReply(nil, 1),
			"broken off": {Payload: &vttv1.Envelope_UseBrokenOff{
				UseBrokenOff: &vttv1.UseBrokenOff{UseId: "use-1"}}},
		} {
			l := qaQFOpenLog(t, perceive.Eyes{Shoulder: log})
			held := l.ask(qaQFPlain("bodil", "bodil", "doris", "doris")) != nil
			if held != (log != "far") {
				t.Fatalf("the log of %s holds the question: %v", log, held)
			}
			frames := l.send(end)
			if !held {
				if len(frames) != 0 {
					t.Errorf("%s: the log of %s, which holds no question, is sent %v", name, log, frames)
				}
				continue
			}
			want := proto.Clone(end).(*vttv1.Envelope)
			want.ParticipantId, want.ActorRole = "", ""
			if name == "an unseen one" || name == "an unseen party" {
				want.GetUseReplied().Given.TargetId = nil
			}
			if len(frames) != 1 || !proto.Equal(frames[0], want) {
				t.Errorf("%s: the log of %s is sent\n%v\nwant\n%v", name, log, frames, want)
			}
			if l.shown.Waiting != nil {
				t.Errorf("%s: the log of %s still holds %v", name, log, l.shown.Waiting)
			}
		}
	}
}

// VTT-1453 VTT-1455
func TestQAQFAUseThatChoseOneUnseenGoesOnOutOfSight(t *testing.T) {
	for _, chosen := range []string{"gone", "eskil"} {
		l := qaQFOpenLog(t, perceive.Eyes{Shoulder: "alba"})
		seen := chosen == "eskil"
		if l.ask(qaQFPlain("bodil", "bodil", "doris", "doris")) == nil {
			t.Fatal("the first question is not sent")
		}
		if n := len(l.send(qaQFReply(&chosen, 1))); n != 1 {
			t.Fatalf("the reply is sent as %d frames", n)
		}
		second := qaQFPlain("bodil", "bodil", "doris", "doris")
		second.Question.Ordinal = 2
		second.SoFar.ChosenTargetIds = []string{chosen}
		second.Given = []*vttv1.Given{{Ordinal: 1, Name: "who", TargetId: &chosen}}
		got := l.ask(second)
		if (got != nil) != seen || (l.shown.Waiting != nil) != seen {
			t.Errorf("chosen %s: the second question is %v", chosen, got)
		}
		if seen && !proto.Equal(got.Given[0], second.Given[0]) {
			t.Errorf("the earlier reply is %v", got.Given[0])
		}
		if frames := l.send(qaQFReply(nil, 2)); (len(frames) == 1) != seen {
			t.Errorf("chosen %s: the second reply is %v", chosen, frames)
		}
		used := &vttv1.AbilityUsed{ActorId: "bodil", AbilityId: "push", TargetIds: []string{"doris"},
			UseId: "use-1", ChosenTargetIds: []string{chosen}}
		frames := l.send(&vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: used}})
		if (len(frames) == 1) != seen {
			t.Errorf("chosen %s: the use is %v", chosen, frames)
		}
	}
}
