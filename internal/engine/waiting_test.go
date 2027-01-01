package engine_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func questionEnvelopes(t *testing.T, items []json.RawMessage) []*vttv1.Envelope {
	t.Helper()
	out := make([]*vttv1.Envelope, 0, len(items))
	for _, it := range items {
		env := &vttv1.Envelope{}
		if err := protojson.Unmarshal(it, env); err != nil {
			t.Fatal(err)
		}
		out = append(out, env)
	}
	return out
}

func questionFixture(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile("../../contract/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

func questionLog(t *testing.T) []*vttv1.Envelope {
	t.Helper()
	var items []json.RawMessage
	questionFixture(t, "question_log.json", &items)
	return questionEnvelopes(t, items)
}

func foldQuestions(t *testing.T, envs []*vttv1.Envelope) *engine.State {
	t.Helper()
	st := engine.NewState()
	for _, e := range envs {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("event %d: %v", e.Sequence, err)
		}
	}
	return st
}

// VTT-1461
func TestTheFoldHoldsTheOpenQuestion(t *testing.T) {
	log := questionLog(t)
	if st := foldQuestions(t, log[:3]); st.Waiting != nil {
		t.Fatalf("a log that asks nothing holds the question %v", st.Waiting)
	}
	if st := foldQuestions(t, log[:4]); !proto.Equal(st.Waiting, log[3].GetUseAsked()) {
		t.Errorf("after a question the state holds %v, want %v", st.Waiting, log[3].GetUseAsked())
	}
	if st := foldQuestions(t, log[:5]); st.Waiting != nil {
		t.Errorf("after its reply the state still holds %v", st.Waiting)
	}
	if st := foldQuestions(t, log); !proto.Equal(st.Waiting, log[5].GetUseAsked()) {
		t.Errorf("after the second question the state holds %v, want %v", st.Waiting, log[5].GetUseAsked())
	}
	for _, end := range []*vttv1.Envelope{
		{Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: "use-1"}}},
		{Payload: &vttv1.Envelope_QuestionClosed{QuestionClosed: &vttv1.QuestionClosed{UseId: "use-1"}}},
	} {
		if st := foldQuestions(t, append(append([]*vttv1.Envelope{}, log...), end)); st.Waiting != nil {
			t.Errorf("after %T the state still holds %v", end.Payload, st.Waiting)
		}
	}
}

// VTT-1462 VTT-1463
func TestAQuestionOutOfTurnIsRefusedByTheFold(t *testing.T) {
	log := questionLog(t)
	var refused struct{ WhileOpen, WhileNone []json.RawMessage }
	questionFixture(t, "question_refused.json", &refused)
	for what, c := range map[string]struct {
		onto []*vttv1.Envelope
		envs []*vttv1.Envelope
	}{
		"while a question is open": {log, questionEnvelopes(t, refused.WhileOpen)},
		"while none is":            {log[:3], questionEnvelopes(t, refused.WhileNone)},
	} {
		if len(c.envs) == 0 {
			t.Fatalf("%s: the fixture holds nothing", what)
		}
		for i, env := range c.envs {
			st := foldQuestions(t, c.onto)
			before := st.Snapshot()
			if err := engine.Apply(st, env); err == nil {
				t.Errorf("%s: refused entry %d folded", what, i)
			}
			if !proto.Equal(st.Waiting, before.Waiting) {
				t.Errorf("%s: refused entry %d changed the open question", what, i)
			}
		}
	}
}

func TestTheLongestQuestionFolds(t *testing.T) {
	log := questionLog(t)
	long := func(n int) string { return string(make([]byte, n)) }
	asked := proto.Clone(log[3]).(*vttv1.Envelope)
	u := asked.GetUseAsked()
	u.UseId, u.SoFar.AbilityId, u.Question.Wording = long(128), long(128), long(256)
	u.Question.Options[0].Label, u.Question.Options[0].Name = long(128), long(256)
	text := long(8192)
	foldQuestions(t, append(append([]*vttv1.Envelope{}, log[:3]...), asked,
		&vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{UseReplied: &vttv1.UseReplied{
			UseId: u.UseId, Given: &vttv1.Given{Ordinal: 1, Text: &text}}}}))
}

func TestASnapshotsQuestionIsItsOwn(t *testing.T) {
	st := foldQuestions(t, questionLog(t))
	snap := st.Snapshot()
	if !proto.Equal(snap.Waiting, st.Waiting) {
		t.Fatalf("the snapshot holds %v, want %v", snap.Waiting, st.Waiting)
	}
	snap.Waiting.Question.Wording = "another"
	if st.Waiting.Question.Wording == "another" {
		t.Error("a write to a snapshot's question reaches the live state")
	}
}

// VTT-1447. Read the contract's own list, so a payload it gains is held until
// somebody rules on it here.
func TestWhatMayLandBesideAnOpenQuestion(t *testing.T) {
	may := map[string]bool{
		"session_started": true, "session_ended": true, "narration_added": true, "whisper_added": true,
		"note_upserted": true, "note_deleted": true, "actor_control_granted": true,
		"actor_control_revoked": true, "use_replied": true, "use_broken_off": true,
	}
	open := foldQuestions(t, questionLog(t))
	fields := (&vttv1.Envelope{}).ProtoReflect().Descriptor().Oneofs().ByName("payload").Fields()
	allowed := 0
	for i := range fields.Len() {
		fd := fields.Get(i)
		env := &vttv1.Envelope{}
		env.ProtoReflect().Set(fd, env.ProtoReflect().NewField(fd))
		err := engine.MayLandWhileWaiting(open, env)
		if may[string(fd.Name())] {
			allowed++
			if err != nil {
				t.Errorf("%s is refused beside an open question: %v", fd.Name(), err)
			}
		} else if !errors.Is(err, engine.ErrWaiting) {
			t.Errorf("%s beside an open question answers %v, want ErrWaiting", fd.Name(), err)
		}
		if err := engine.MayLandWhileWaiting(engine.NewState(), env); err != nil {
			t.Errorf("%s is refused with no question open: %v", fd.Name(), err)
		}
	}
	if allowed != len(may) {
		t.Errorf("%d payloads of the list were met, want %d", allowed, len(may))
	}
}
