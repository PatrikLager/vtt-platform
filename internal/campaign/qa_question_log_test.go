package campaign_test

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

const (
	qaQFAway   = "away"
	qaQFHidden = "hidden"
	qaQFGuest  = "guest"
)

// qaQFBase is qaPauseBase with a party member and another in a second room, a
// guest in the first, and something on the sheets for each kind to change.
func qaQFBase(t *testing.T, session bool) *qaPauseWorld {
	t.Helper()
	w := qaPauseOpen(t)
	qaPauseBase(w, session)
	w.append(qaPauseScene(qaPauseRoomB))
	w.append(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "cell", Name: "cell", GridWidth: 2, GridHeight: 1,
		Tiles: map[string]*vttv1.TileRef{"0,0": {Kind: "door", Material: "oak"}, "1,0": {Kind: "door", Material: "oak"}}}}})
	w.append(&vttv1.Envelope{Payload: &vttv1.Envelope_DoorOpened{DoorOpened: &vttv1.DoorOpened{
		SceneId: "cell", At: &vttv1.GridPosition{X: 1}}}})
	w.append(qaPauseActor(qaQFAway, "Away", qaPausePM))
	w.append(qaPausePlace("tok-away", qaPauseRoomB, qaQFAway, 1, 1))
	w.append(qaPauseActor(qaQFHidden, "Hidden", qaPauseNP))
	w.append(qaPausePlace("tok-hidden", qaPauseRoomB, qaQFHidden, 2, 1))
	w.append(qaPauseActor(qaQFGuest, "Guest", qaPauseNP))
	w.append(qaPausePlace("tok-guest", qaPauseRoomA, qaQFGuest, 4, 1))
	w.append(qaPauseActor("spare", "Spare", qaPauseNP))
	w.append(qaPauseMark(qaPauseVisitor, "marked"))
	w.append(&vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
		ActorId: qaPauseVisitor, ReferenceId: "ref-1", Reference: &vttv1.Reference{EntryId: "rope", Place: "bag", State: "stowed"}}}})
	w.append(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "red", Name: "Red"}}})
	w.append(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "blue", Name: "Blue",
		Stances: []*vttv1.TeamStance{{TeamId: "red", Stance: vttv1.Stance_STANCE_ENEMY}}}}})
	return w
}

func qaQFAsk(use string, ordinal int32, user string, targets ...string) *vttv1.Envelope {
	load := &vttv1.AbilityUsed_Operand{
		Scope: vttv1.AbilityUsed_Operand_SCOPE_TARGET, Kind: vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "load", Value: 9}
	u := &vttv1.UseAsked{
		UseId: use,
		SoFar: &vttv1.AbilityUsed{ActorId: user, AbilityId: "push", TargetIds: targets, UseId: use,
			Compared: []*vttv1.AbilityUsed_Roll{{Expression: "1", Total: 1}}},
		Question: &vttv1.Question{
			Ordinal: ordinal, Name: "way", Kind: vttv1.Question_KIND_ONE, Wording: "Which way?", AskedActorId: user,
			Options:    []*vttv1.Question_Option{{Label: "one", Name: "One"}, {Label: "two", Name: "Two"}},
			Conditions: []*vttv1.AbilityUsed_Operand{load},
			Budget:     &vttv1.Question_Figure{Value: 9, Operands: []*vttv1.AbilityUsed_Operand{load}},
			TargetIds:  []string{qaPauseVisitor, qaQFHidden},
		},
	}
	if len(targets) > 0 {
		u.Question.AboutTargetId = targets[0]
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: u}}
}

func qaQFReply(use string, ordinal int32, target string) *vttv1.Envelope {
	g := &vttv1.Given{Ordinal: ordinal, Name: "way", Option: proto.String("one")}
	if target != "" {
		g.TargetId = proto.String(target)
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{UseReplied: &vttv1.UseReplied{UseId: use, Given: g}}}
}

func qaQFBreak(use string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: use}}}
}

func qaQFSamples() map[string]*vttv1.Envelope {
	wrap := func(p proto.Message) *vttv1.Envelope {
		e := &vttv1.Envelope{}
		m := e.ProtoReflect()
		arms := m.Descriptor().Oneofs().ByName("payload").Fields()
		for i := range arms.Len() {
			if arms.Get(i).Message().FullName() == p.ProtoReflect().Descriptor().FullName() {
				m.Set(arms.Get(i), protoreflect.ValueOfMessage(p.ProtoReflect()))
			}
		}
		return e
	}
	out := map[string]*vttv1.Envelope{}
	for _, e := range []*vttv1.Envelope{
		qaPauseMove(qaPauseTokVisitor, qaPauseRoomA, 5, 5), qaPauseAttack(qaPauseVisitor, qaPauseEye),
		qaPauseScene("room-c"), qaPauseActor("new", "New", qaPauseNP),
		qaPausePlace("tok-spare", qaPauseRoomA, "spare", 6, 6), qaPauseStart("next"), qaPauseEnd(),
		wrap(&vttv1.AbilityUsed{ActorId: qaPauseEye, AbilityId: "push", TargetIds: []string{qaPauseVisitor}, UseId: "use-1"}),
		qaPausePool(qaPauseVisitor, -1, 9), qaPauseMark(qaPauseEye, "slowed"),
		wrap(&vttv1.ConditionRemoved{ActorId: qaPauseVisitor, ConditionId: "marked"}),
		qaPauseNarrate("meanwhile", 0, 0), qaPauseNote("lore2", "more"), qaPauseDeleteNote("lore"),
		wrap(&vttv1.AdventureLoaded{AdventureId: "ad-1", Name: "Tale"}),
		qaPauseGrant(qaPauseFriend, "p2", qaPausePM), qaPauseRevoke(qaPauseEye, qaPausePlayer),
		wrap(&vttv1.DoorOpened{SceneId: "cell", At: &vttv1.GridPosition{}}),
		wrap(&vttv1.DoorClosed{SceneId: "cell", At: &vttv1.GridPosition{X: 1}}),
		wrap(&vttv1.TokenHidden{TokenId: qaPauseTokVisitor}),
		wrap(&vttv1.SceneSeen{SceneId: qaPauseRoomA, Visible: []string{"0,0"}}),
		qaPauseRemoveToken(qaPauseTokVisitor), qaPauseRemoveActor("spare"),
		wrap(&vttv1.TokenDescribed{TokenId: qaPauseTokVisitor, Name: "Shade"}),
		wrap(&vttv1.WhisperAdded{Text: "psst", ToActorIds: []string{qaPauseEye}}),
		wrap(&vttv1.ResourceAdded{ActorId: qaPauseVisitor, Resource: "spirit", Value: &vttv1.Resource{Current: 1, Max: 2}}),
		wrap(&vttv1.ResourceRemoved{ActorId: qaPauseVisitor, Resource: "pool"}),
		wrap(&vttv1.RulesetNamed{RulesetId: "qa-rules", Version: "1", Name: "Plain"}),
		wrap(&vttv1.ReferenceAdded{ActorId: qaPauseVisitor, ReferenceId: "ref-2",
			Reference: &vttv1.Reference{EntryId: "lamp", Place: "bag", State: "stowed"}}),
		wrap(&vttv1.ReferenceRemoved{ActorId: qaPauseVisitor, ReferenceId: "ref-1"}),
		wrap(&vttv1.ReferenceChanged{ActorId: qaPauseVisitor, ReferenceId: "ref-1", Place: "hand", State: "ready"}),
		wrap(&vttv1.TeamAdded{TeamId: "green", Name: "Green", Stances: []*vttv1.TeamStance{
			{TeamId: "red", Stance: vttv1.Stance_STANCE_ENEMY}, {TeamId: "blue", Stance: vttv1.Stance_STANCE_ENEMY}}}),
		wrap(&vttv1.StanceChanged{TeamA: "red", TeamB: "blue", Stance: vttv1.Stance_STANCE_ALLIED}),
		wrap(&vttv1.ActorTeamChanged{ActorId: qaPauseVisitor, TeamId: "red"}),
		qaQFAsk("use-2", 1, qaPauseEye, qaPauseVisitor), qaQFReply("use-1", 1, ""), qaQFBreak("use-1"),
		wrap(&vttv1.QuestionClosed{UseId: "use-1"}),
	} {
		m := e.ProtoReflect()
		out[string(m.WhichOneof(m.Descriptor().Oneofs().ByName("payload")).Name())] = e
	}
	return out
}

// qaQFHead is the sequence of the world's last event.
func (w *qaPauseWorld) qaQFHead() int64 {
	w.t.Helper()
	_, stop, head, err := w.c.Subscribe(0, 4096)
	if err != nil {
		w.t.Fatal(err)
	}
	stop()
	return head
}

// qaQFPicture is the world's head and state and each log, to compare by.
func (w *qaPauseWorld) qaQFPicture() string {
	w.t.Helper()
	s := fmt.Sprintf("head %d waiting %v", w.qaQFHead(), w.world().Waiting != nil)
	for _, id := range []string{qaPauseEye, qaPauseFriend, qaQFAway, qaQFGuest} {
		s += fmt.Sprintf(" %s %d", id, len(w.log(id)))
	}
	st := w.world()
	return s + fmt.Sprint(st.Tokens, st.Notes, st.Sessions, st.Conditions, st.Teams, st.RulesetID, len(st.Scenes), st.Actors)
}

// VTT-1447
func TestQAQFEachPayloadKindIsAppendedOrRefusedBesideAnOpenQuestion(t *testing.T) {
	may := map[string]bool{
		"session_started": true, "session_ended": true, "narration_added": true, "whisper_added": true,
		"note_upserted": true, "note_deleted": true, "actor_control_granted": true,
		"actor_control_revoked": true, "use_replied": true, "use_broken_off": true,
	}
	onlyOpen := map[string]bool{"use_replied": true, "use_broken_off": true, "question_closed": true}
	arms := (&vttv1.Envelope{}).ProtoReflect().Descriptor().Oneofs().ByName("payload").Fields()
	for i := range arms.Len() {
		name := string(arms.Get(i).Name())
		t.Run(name, func(t *testing.T) {
			sample := qaQFSamples()[name]
			if sample == nil {
				t.Fatalf("the contract's %s has no sample here", name)
			}
			session := name != "session_started"
			if !onlyOpen[name] {
				free := qaQFBase(t, session)
				if _, err := free.c.Append(free.stamp(proto.Clone(sample).(*vttv1.Envelope))); err != nil {
					t.Fatalf("with no question open the sample is refused, so it shows nothing: %v", err)
				}
			}
			w := qaQFBase(t, session)
			w.append(qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor))
			before, head := w.qaQFPicture(), w.qaQFHead()
			if !may[name] {
				if _, err := w.c.Append(w.stamp(proto.Clone(sample).(*vttv1.Envelope))); !errors.Is(err, engine.ErrWaiting) {
					t.Errorf("Append: %v, want ErrWaiting", err)
				}
				if err := w.batch(proto.Clone(sample).(*vttv1.Envelope)); !errors.Is(err, engine.ErrWaiting) {
					t.Errorf("AppendBatch: %v, want ErrWaiting", err)
				}
				if err := w.batch(qaPauseNarrate("first", 0, 0), proto.Clone(sample).(*vttv1.Envelope)); !errors.Is(err, engine.ErrWaiting) {
					t.Errorf("AppendBatch behind a narration: %v, want ErrWaiting", err)
				}
				if got := w.qaQFPicture(); got != before {
					t.Errorf("a refusal changed the campaign:\n%s\nwas\n%s", got, before)
				}
				return
			}
			if _, err := w.c.Append(w.stamp(proto.Clone(sample).(*vttv1.Envelope))); err != nil {
				t.Fatalf("Append: %v", err)
			}
			if got := w.qaQFHead(); got != head+1 {
				t.Errorf("the log's head is %d, want %d", got, head+1)
			}
			if waits := w.world().Waiting != nil; waits == onlyOpen[name] {
				t.Errorf("after it a question is open: %v", waits)
			}
		})
	}
}

// VTT-1447
func TestQAQFABatchIsJudgedAsTheLogWouldStand(t *testing.T) {
	move := func() *vttv1.Envelope { return qaPauseMove(qaPauseTokVisitor, qaPauseRoomA, 5, 5) }
	used := func() *vttv1.Envelope { return qaQFSamples()["ability_used"] }
	for _, c := range []struct {
		name    string
		open    bool
		batch   []*vttv1.Envelope
		refused bool
		waiting bool
	}{
		{"the reply, the use and its effects", true,
			[]*vttv1.Envelope{qaQFReply("use-1", 1, ""), used(), qaPausePool(qaPauseVisitor, -1, 9), move()}, false, false},
		{"the reply and a further question", true,
			[]*vttv1.Envelope{qaQFReply("use-1", 1, ""), qaQFAsk("use-1", 2, qaPauseEye, qaPauseVisitor)}, false, true},
		{"a change before the reply", true, []*vttv1.Envelope{move(), qaQFReply("use-1", 1, "")}, true, true},
		{"a change behind a question", false,
			[]*vttv1.Envelope{qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor), move()}, true, false},
		{"a reply to another question", true, []*vttv1.Envelope{qaQFReply("use-1", 2, ""), move()}, true, true},
		{"a use and its first question", false,
			[]*vttv1.Envelope{move(), qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor)}, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := qaQFBase(t, true)
			if c.open {
				w.append(qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor))
			}
			before, head := w.qaQFPicture(), w.qaQFHead()
			err := w.batch(c.batch...)
			if (err != nil) != c.refused {
				t.Fatalf("AppendBatch: %v, want refused %v", err, c.refused)
			}
			if c.refused && w.qaQFPicture() != before {
				t.Errorf("a refused batch left %s, was %s", w.qaQFPicture(), before)
			}
			if !c.refused && w.qaQFHead() != head+int64(len(c.batch)) {
				t.Errorf("head %d after %d of %d", w.qaQFHead(), len(c.batch), head)
			}
			if got := w.world().Waiting != nil; got != c.waiting {
				t.Errorf("a question is open: %v, want %v", got, c.waiting)
			}
			qaPauseNoDrops(t, w)
		})
	}
}

func qaQFKinds(es []campaign.CharacterEntry) (asked []*vttv1.Envelope, closed []string, ends int) {
	for _, e := range es {
		switch p := e.Env.GetPayload().(type) {
		case *vttv1.Envelope_UseAsked:
			asked = append(asked, e.Env)
		case *vttv1.Envelope_QuestionClosed:
			closed = append(closed, p.QuestionClosed.GetUseId())
		case *vttv1.Envelope_UseReplied, *vttv1.Envelope_UseBrokenOff:
			ends++
		}
	}
	return asked, closed, ends
}

// qaQFCut is what a log that sees room-a is sent of env's question.
func qaQFCut(env *vttv1.Envelope, own bool) *vttv1.UseAsked {
	u := proto.Clone(env.GetUseAsked()).(*vttv1.UseAsked)
	u.SoFar.Compared = nil
	u.Question.TargetIds = []string{qaPauseVisitor}
	if !own {
		u.Question.Conditions, u.Question.Options, u.Question.Budget = nil, nil, nil
		u.Question.TargetIds = nil
	}
	return u
}

// VTT-1453 VTT-1454 VTT-1464
func TestQAQFAQuestionReachesEachLogThatSeesIt(t *testing.T) {
	w := qaQFBase(t, true)
	before := map[string]int{}
	logs := []string{qaPauseEye, qaPauseFriend, qaQFAway}
	for _, id := range logs {
		before[id] = len(w.log(id))
	}
	env := qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor)
	env.ParticipantId = "p-dm"
	whole := proto.Clone(env.GetUseAsked()).(*vttv1.UseAsked)
	seq := w.append(env)
	if !proto.Equal(w.world().Waiting, whole) {
		t.Errorf("the world holds %v, want %v", w.world().Waiting, whole)
	}
	events, stop, _, err := w.c.Subscribe(seq-1, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got := <-events; !proto.Equal(got.GetUseAsked(), whole) || got.GetParticipantId() != "p-dm" {
		t.Errorf("the world's entry is %v", got)
	}
	stop()
	for _, id := range logs {
		asked, _, _ := qaQFKinds(w.log(id)[before[id]:])
		if id == qaQFAway {
			if len(asked) != 0 {
				t.Errorf("the log of %s is sent %v", id, asked)
			}
			continue
		}
		if len(asked) != 1 || !proto.Equal(asked[0].GetUseAsked(), qaQFCut(env, id == qaPauseEye)) {
			t.Errorf("the log of %s is sent %v", id, asked)
			continue
		}
		if asked[0].ParticipantId != "" || asked[0].ActorRole != "" || asked[0].EventId != env.EventId {
			t.Errorf("the log of %s: %v", id, asked[0])
		}
	}
	w.append(qaQFReply("use-1", 1, qaQFHidden))
	for _, id := range logs {
		es := w.log(id)
		_, _, ends := qaQFKinds(es)
		if want := id != qaQFAway; (ends == 1) != want {
			t.Errorf("the log of %s holds %d replies", id, ends)
		} else if want {
			r := es[len(es)-1].Env
			if r.GetUseReplied() == nil || r.GetUseReplied().Given.TargetId != nil || r.ParticipantId != "" || r.ActorRole != "" {
				t.Errorf("the log of %s ends with %v", id, r)
			}
		}
	}
	qaPauseNoDrops(t, w)
}

// VTT-1455 VTT-1511
func TestQAQFALogResumedIsToldWhereTheQuestionStands(t *testing.T) {
	ask := func(use string, n int32, targets ...string) *vttv1.Envelope {
		return qaQFAsk(use, n, qaPauseEye, targets...)
	}
	first := func() *vttv1.Envelope { return ask("use-1", 1, qaPauseVisitor) }
	unseen := func() *vttv1.Envelope { return ask("use-1", 1, qaPauseVisitor, qaQFHidden) }
	type story struct {
		name           string
		before, during []*vttv1.Envelope
		closed         string
		told           *vttv1.Envelope
		holds          bool
	}
	next := ask("use-1", 2, qaPauseVisitor)
	other := ask("use-2", 1, qaPauseVisitor)
	nextUnseen := ask("use-1", 2, qaPauseVisitor)
	nextUnseen.GetUseAsked().SoFar.ChosenTargetIds = []string{qaQFHidden}
	late := first()
	stories := []story{
		{"nothing was asked", nil, nil, "", nil, false},
		{"asked in the pause", nil, []*vttv1.Envelope{late}, "", late, true},
		{"asked of one unseen in the pause", nil, []*vttv1.Envelope{unseen()}, "", nil, false},
		{"asked and replied to in the pause", nil, []*vttv1.Envelope{first(), qaQFReply("use-1", 1, "")}, "", nil, false},
		{"held and still open", []*vttv1.Envelope{first()}, nil, "", nil, true},
		{"never sent and still open", []*vttv1.Envelope{unseen()}, nil, "", nil, false},
		{"held and replied to", []*vttv1.Envelope{first()}, []*vttv1.Envelope{qaQFReply("use-1", 1, "")}, "use-1", nil, false},
		{"held and broken off", []*vttv1.Envelope{first()}, []*vttv1.Envelope{qaQFBreak("use-1")}, "use-1", nil, false},
		{"held and succeeded in the same use", []*vttv1.Envelope{first()},
			[]*vttv1.Envelope{qaQFReply("use-1", 1, ""), next}, "use-1", next, true},
		{"held and succeeded by another use", []*vttv1.Envelope{first()},
			[]*vttv1.Envelope{qaQFBreak("use-1"), other}, "use-1", other, true},
		{"held and succeeded out of sight", []*vttv1.Envelope{first()},
			[]*vttv1.Envelope{qaQFReply("use-1", 1, qaQFHidden), nextUnseen}, "use-1", nil, false},
		{"never sent and replied to", []*vttv1.Envelope{unseen()}, []*vttv1.Envelope{qaQFReply("use-1", 1, "")}, "", nil, false},
	}
	for _, id := range []string{qaPauseFriend, qaPauseEye} {
		for _, s := range stories {
			for _, how := range []string{"one by one", "in one batch", "reopened in the pause", "reopened before and after", "a session between"} {
				t.Run(id+"/"+s.name+"/"+how, func(t *testing.T) {
					w := qaQFBase(t, true)
					fresh := func(es []*vttv1.Envelope) []*vttv1.Envelope {
						out := make([]*vttv1.Envelope, len(es))
						for i, e := range es {
							out[i] = proto.Clone(e).(*vttv1.Envelope)
						}
						return out
					}
					for _, e := range fresh(s.before) {
						w.append(e)
					}
					if how == "reopened before and after" {
						w.reopen()
					}
					start := len(w.log(id))
					down, up := qaPauseGrant(id, "p9", qaPauseNP), qaPauseGrant(id, "p9", qaPausePM)
					if how == "in one batch" {
						if err := w.batch(append(append([]*vttv1.Envelope{down}, fresh(s.during)...), up)...); err != nil {
							t.Fatal(err)
						}
					} else {
						w.append(down)
						for _, e := range fresh(s.during) {
							w.append(e)
						}
						if how == "a session between" {
							w.append(qaPauseEnd())
						}
						if got := len(w.log(id)); got != start {
							t.Fatalf("the paused log grew from %d to %d", start, got)
						}
						if how == "reopened in the pause" {
							w.reopen()
						}
						w.append(up)
					}
					if how == "reopened before and after" {
						w.reopen()
					}
					w.append(qaPauseNarrate("after", 0, 0))
					added := w.log(id)[start:]
					asked, closed, ends := qaQFKinds(added)
					if ends != 0 {
						t.Errorf("the log was sent an end from its pause: %s", qaPauseDump(added))
					}
					if s.closed == "" && len(closed) != 0 || s.closed != "" && (len(closed) != 1 || closed[0] != s.closed) {
						t.Errorf("closed %q, want %q", closed, s.closed)
					}
					if s.told == nil && len(asked) != 0 {
						t.Errorf("told %v", asked)
					}
					if s.told != nil {
						if len(asked) != 1 || !proto.Equal(asked[0].GetUseAsked(), qaQFCut(s.told, id == qaPauseEye)) {
							t.Fatalf("told %v, want once %v", asked, qaQFCut(s.told, id == qaPauseEye))
						}
						if asked[0].EventId != "" || asked[0].ParticipantId != "" || asked[0].ActorRole != "" {
							t.Errorf("told with event %q, from %q as %q", asked[0].EventId, asked[0].ParticipantId, asked[0].ActorRole)
						}
					}
					if s.closed != "" {
						for i, e := range added {
							if c := e.Env.GetQuestionClosed(); c != nil {
								if e.Env.EventId != "" || e.Env.ParticipantId != "" || e.Env.ActorRole != "" {
									t.Errorf("closed by %v", e.Env)
								}
								if early, _, _ := qaQFKinds(added[:i]); len(early) != 0 {
									t.Errorf("a question came before the closing: %s", qaPauseDump(added))
								}
							}
						}
					}
					st := qaPauseFoldAll(t, w.log(id))
					if (st.Waiting != nil) != s.holds {
						t.Errorf("the log holds %v, want one %v", st.Waiting, s.holds)
					}
					qaPauseNumbered(t, w.log(id))
					qaPauseNoDrops(t, w)
				})
			}
		}
	}
}

// VTT-1511
func TestQAQFALogThatOpensIsToldTheOpenQuestion(t *testing.T) {
	for _, c := range []struct {
		name    string
		grant   string
		env     *vttv1.Envelope
		told    bool
		own     bool
		inBatch bool
	}{
		{"one who sees them all", qaQFGuest, qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor), true, false, false},
		{"one who sees them all, in the question's batch", qaQFGuest,
			qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor), true, false, true},
		{"one in another room", qaQFHidden, qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor), false, false, false},
		{"one who sees some", qaQFGuest, qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor, qaQFHidden), false, false, false},
		{"the creature asked", qaQFGuest, qaQFAsk("use-1", 1, qaQFGuest, qaPauseVisitor), true, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := qaQFBase(t, true)
			grant := qaPauseGrant(c.grant, "p9", qaPausePM)
			if c.inBatch {
				if err := w.batch(c.env, grant); err != nil {
					t.Fatal(err)
				}
			} else {
				w.append(c.env)
				if n := len(w.log(c.grant)); n != 0 {
					t.Fatalf("the creature's log holds %d entries", n)
				}
				w.append(grant)
			}
			w.append(qaPauseNarrate("after", 0, 0))
			es := w.log(c.grant)
			asked, closed, _ := qaQFKinds(es)
			if len(closed) != 0 {
				t.Errorf("closed %q", closed)
			}
			if !c.told {
				if len(asked) != 0 {
					t.Errorf("told %v", asked)
				}
				return
			}
			if len(asked) != 1 || !proto.Equal(asked[0].GetUseAsked(), qaQFCut(c.env, c.own)) {
				t.Fatalf("told %v, want once %v", asked, qaQFCut(c.env, c.own))
			}
			if asked[0].EventId != "" || asked[0].ParticipantId != "" || asked[0].ActorRole != "" {
				t.Errorf("told by %v", asked[0])
			}
			w.append(qaQFReply("use-1", 1, ""))
			if st := qaPauseFoldAll(t, w.log(c.grant)); st.Waiting != nil {
				t.Errorf("after the reply the log holds %v", st.Waiting)
			}
			qaPauseNoDrops(t, w)
		})
	}
}

// VTT-1455
func TestQAQFAReopenedCampaignHoldsTheSameQuestion(t *testing.T) {
	w := qaQFBase(t, true)
	env := qaQFAsk("use-1", 1, qaPauseEye, qaPauseVisitor)
	w.append(env)
	logs := []string{qaPauseEye, qaPauseFriend, qaQFAway}
	before := map[string][]campaign.CharacterEntry{}
	for _, id := range logs {
		before[id] = w.log(id)
	}
	w.reopen()
	if !proto.Equal(w.world().Waiting, env.GetUseAsked()) {
		t.Errorf("reopened, the world holds %v", w.world().Waiting)
	}
	if _, err := w.c.Append(w.stamp(qaPauseMove(qaPauseTokVisitor, qaPauseRoomA, 5, 5))); !errors.Is(err, engine.ErrWaiting) {
		t.Errorf("reopened, a move: %v", err)
	}
	for _, id := range logs {
		after := w.log(id)
		qaPauseSamePrefix(t, before[id], after)
		if len(after) != len(before[id]) {
			t.Errorf("the log of %s grew by the reopening", id)
		}
		held := w.c.CharacterFoldForTest(id).Waiting
		if id == qaQFAway {
			if held != nil {
				t.Errorf("the log of %s holds %v", id, held)
			}
		} else if !proto.Equal(held, qaQFCut(env, id == qaPauseEye)) {
			t.Errorf("the log of %s holds %v", id, held)
		}
	}
	w.append(qaQFBreak("use-1"))
	for _, id := range logs {
		_, _, ends := qaQFKinds(w.log(id)[len(before[id]):])
		if (ends == 1) != (id != qaQFAway) {
			t.Errorf("the log of %s is sent %d ends", id, ends)
		}
	}
	w.append(qaPauseMove(qaPauseTokVisitor, qaPauseRoomA, 5, 5))
	qaPauseNoDrops(t, w)
}
