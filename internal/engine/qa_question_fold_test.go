package engine_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func qaQFEnv(seq int64, payload proto.Message) *vttv1.Envelope {
	e := &vttv1.Envelope{EventId: fmt.Sprintf("qf-%d", seq), SessionId: "sess-1", Sequence: seq}
	m := e.ProtoReflect()
	arms := m.Descriptor().Oneofs().ByName("payload").Fields()
	for i := range arms.Len() {
		if arms.Get(i).Message().FullName() == payload.ProtoReflect().Descriptor().FullName() {
			m.Set(arms.Get(i), protoreflect.ValueOfMessage(payload.ProtoReflect()))
			return e
		}
	}
	panic("no arm for the payload")
}

func qaQFAsked() *vttv1.UseAsked {
	return &vttv1.UseAsked{
		UseId: "use-1",
		SoFar: &vttv1.AbilityUsed{
			ActorId: "a-1", AbilityId: "push", TargetIds: []string{"b-1"}, UseId: "use-1",
			Rolls: []*vttv1.AbilityUsed_Roll{{Expression: "1d6", Results: []int32{4}, Total: 4, Sides: []int32{6}}},
		},
		Given: []*vttv1.Given{{Ordinal: 1, Name: "way", Option: proto.String("left")}},
		Question: &vttv1.Question{
			Ordinal: 2, Name: "more", Kind: vttv1.Question_KIND_ONE, Wording: "Which way?", AskedActorId: "a-1",
			Options: []*vttv1.Question_Option{{Label: "one", Name: "One"}, {Label: "two", Name: "Two"}},
			Budget:  &vttv1.Question_Figure{Value: 3},
		},
	}
}

func qaQFReplied(use string, ordinal int32, text string) *vttv1.UseReplied {
	return &vttv1.UseReplied{UseId: use, Given: &vttv1.Given{Ordinal: ordinal, Text: proto.String(text)}}
}

func qaQFApply(t *testing.T, st *engine.State, payloads ...proto.Message) {
	t.Helper()
	for i, p := range payloads {
		if err := engine.Apply(st, qaQFEnv(int64(i+1), p)); err != nil {
			t.Fatalf("payload %d, %T: %v", i, p, err)
		}
	}
}

func qaQFWorld(t *testing.T) *engine.State {
	t.Helper()
	st := engine.NewState()
	qaQFApply(t, st,
		&vttv1.SessionStarted{Name: "Evening"},
		&vttv1.SceneCreated{SceneId: "s-1", Name: "Hall", GridWidth: 5, GridHeight: 5},
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a-1", Name: "Ada"}},
		&vttv1.TokenPlaced{TokenId: "t-1", SceneId: "s-1", ActorId: "a-1", Position: &vttv1.GridPosition{X: 1, Y: 1}},
		&vttv1.NoteUpserted{Key: "n-1", Title: "Title", Text: "Body"},
	)
	return st
}

func qaQFBytes(t *testing.T, st *engine.State) string {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var qaQFEnds = map[string]func(use string) proto.Message{
	"replied":    func(use string) proto.Message { return qaQFReplied(use, 2, "") },
	"broken off": func(use string) proto.Message { return &vttv1.UseBrokenOff{UseId: use} },
	"closed":     func(use string) proto.Message { return &vttv1.QuestionClosed{UseId: use} },
}

// VTT-1461 VTT-1462
func TestQAQFAQuestionStandsUntilItsOwnUseEndsIt(t *testing.T) {
	for name, end := range qaQFEnds {
		t.Run(name, func(t *testing.T) {
			st := qaQFWorld(t)
			before := qaQFBytes(t, st)
			if st.Waiting != nil {
				t.Fatal("a question waits before one was asked")
			}
			qaQFApply(t, st, qaQFAsked())
			if !proto.Equal(st.Waiting, qaQFAsked()) {
				t.Fatalf("waiting %v, want %v", st.Waiting, qaQFAsked())
			}
			qaQFApply(t, st,
				&vttv1.NarrationAdded{Text: "meanwhile"},
				&vttv1.TokenHidden{TokenId: "t-1"},
				&vttv1.AbilityUsed{ActorId: "a-1", AbilityId: "push", UseId: "use-1"})
			if !proto.Equal(st.Waiting, qaQFAsked()) {
				t.Fatalf("another entry changed the question: %v", st.Waiting)
			}
			qaQFApply(t, st, end("use-1"))
			if st.Waiting != nil {
				t.Fatalf("still waiting: %v", st.Waiting)
			}
			fresh := qaQFWorld(t)
			qaQFApply(t, fresh, qaQFAsked(), end("use-1"))
			if got := qaQFBytes(t, fresh); got != before {
				t.Errorf("a question asked and ended changed more:\n%s\nwas\n%s", got, before)
			}
			second := qaQFAsked()
			second.Question.Ordinal = 3
			qaQFApply(t, st, second)
			if !proto.Equal(st.Waiting, second) {
				t.Errorf("the next question is %v, want %v", st.Waiting, second)
			}
		})
	}
}

// VTT-1461
func TestQAQFASnapshotSharesNothingOfTheQuestion(t *testing.T) {
	st := qaQFWorld(t)
	qaQFApply(t, st, qaQFAsked())
	snap := st.Snapshot()
	if !proto.Equal(snap.Waiting, qaQFAsked()) {
		t.Fatalf("the snapshot holds %v", snap.Waiting)
	}
	snap.Waiting.UseId = "other"
	snap.Waiting.SoFar.Rolls[0].Results[0] = 1
	snap.Waiting.Question.Options[0].Label = "changed"
	snap.Waiting.Given[0].Name = "changed"
	if !proto.Equal(st.Waiting, qaQFAsked()) {
		t.Errorf("writing to the snapshot changed the state: %v", st.Waiting)
	}
	kept := st.Snapshot()
	qaQFApply(t, st, &vttv1.UseBrokenOff{UseId: "use-1"})
	if !proto.Equal(kept.Waiting, qaQFAsked()) || st.Waiting != nil {
		t.Errorf("snapshot %v, state %v", kept.Waiting, st.Waiting)
	}
}

// VTT-1461
func TestQAQFTheFoldNeitherChangesNorFollowsTheEntry(t *testing.T) {
	st := qaQFWorld(t)
	env := qaQFEnv(9, qaQFAsked())
	whole := proto.Clone(env)
	if err := engine.Apply(st, env); err != nil {
		t.Fatal(err)
	}
	snap := st.Snapshot()
	qaQFApply(t, st, qaQFReplied("use-1", 2, "x"))
	if !proto.Equal(env, whole) || !proto.Equal(snap.Waiting, qaQFAsked()) {
		t.Errorf("the entry became %v", env)
	}
}

// qaQFText is n bytes of text, in characters of the given one as far as it fits.
func qaQFText(char string, n int) string {
	s := strings.Repeat(char, n/len(char))
	return s + strings.Repeat("x", n-len(s))
}

var qaQFChars = []string{"a", "é", "€", "😀"}

// VTT-1463
func TestQAQFEachTextIsBoundedInBytes(t *testing.T) {
	type field struct {
		name  string
		bound int
		empty bool
		open  bool
		make  func(s string) []proto.Message
	}
	asked := func(change func(u *vttv1.UseAsked, s string)) func(string) []proto.Message {
		return func(s string) []proto.Message {
			u := qaQFAsked()
			change(u, s)
			return []proto.Message{u}
		}
	}
	use := func(end func(string) proto.Message) func(string) []proto.Message {
		return func(s string) []proto.Message {
			u := qaQFAsked()
			u.UseId = s
			return []proto.Message{u, end(s)}
		}
	}
	fields := []field{
		{"the use id of a question", 128, false, false, asked(func(u *vttv1.UseAsked, s string) { u.UseId = s })},
		{"the use id of a reply", 128, false, false, use(qaQFEnds["replied"])},
		{"the use id of a use broken off", 128, false, false, use(qaQFEnds["broken off"])},
		{"the use id of a question closed", 128, false, false, use(qaQFEnds["closed"])},
		{"the wording", 256, false, false, asked(func(u *vttv1.UseAsked, s string) { u.Question.Wording = s })},
		{"an option's label", 128, true, false, asked(func(u *vttv1.UseAsked, s string) { u.Question.Options[1].Label = s })},
		{"an option's name", 256, true, false, asked(func(u *vttv1.UseAsked, s string) { u.Question.Options[1].Name = s })},
		{"a reply's text", 8192, true, true, func(s string) []proto.Message {
			return []proto.Message{qaQFReplied("use-1", 2, s)}
		}},
	}
	start := func(t *testing.T, f field) *engine.State {
		t.Helper()
		st := qaQFWorld(t)
		if f.open {
			qaQFApply(t, st, qaQFAsked())
		}
		return st
	}
	for _, f := range fields {
		t.Run(f.name, func(t *testing.T) {
			for _, c := range qaQFChars {
				for _, n := range []int{f.bound - 1, f.bound} {
					qaQFApply(t, start(t, f), f.make(qaQFText(c, n))...)
				}
				qaQFRefused(t, start(t, f), f.make(qaQFText(c, f.bound+1))[0])
				qaQFRefused(t, start(t, f), f.make(qaQFText(c, f.bound) + c)[0])
			}
			if !f.empty {
				qaQFRefused(t, start(t, f), f.make("")[0])
			}
		})
	}
}

func qaQFRefused(t *testing.T, st *engine.State, p proto.Message) {
	t.Helper()
	before := qaQFBytes(t, st)
	if err := engine.Apply(st, qaQFEnv(90, p)); err == nil {
		t.Errorf("%T was folded: %.200v", p, p)
	}
	if got := qaQFBytes(t, st); got != before {
		t.Errorf("a refused %T changed the state:\n%s\nwas\n%s", p, got, before)
	}
}

// VTT-1462 VTT-1463
func TestQAQFAnEntryOutOfTurnIsRefusedAndChangesNothing(t *testing.T) {
	long := strings.Repeat("u", 129)
	other := qaQFAsked()
	other.UseId = "use-2"
	noAbility := qaQFAsked()
	noAbility.SoFar.AbilityId = ""
	noSoFar := qaQFAsked()
	noSoFar.SoFar = nil
	noQuestion := qaQFAsked()
	noQuestion.Question = nil
	for name, p := range map[string]proto.Message{
		"no ability": noAbility, "nothing so far": noSoFar, "no question": noQuestion,
		"an empty entry":      &vttv1.UseAsked{},
		"a reply to none":     qaQFReplied("use-1", 2, ""),
		"breaking off none":   &vttv1.UseBrokenOff{UseId: "use-1"},
		"closing none":        &vttv1.QuestionClosed{UseId: "use-1"},
		"an empty reply":      &vttv1.UseReplied{},
		"an empty use id":     &vttv1.UseBrokenOff{},
		"an empty closing id": &vttv1.QuestionClosed{},
	} {
		t.Run("none open/"+name, func(t *testing.T) { qaQFRefused(t, qaQFWorld(t), p) })
	}
	for name, p := range map[string]proto.Message{
		"the same question":            qaQFAsked(),
		"another use's question":       other,
		"another use's reply":          qaQFReplied("use-2", 2, ""),
		"another use broken off":       &vttv1.UseBrokenOff{UseId: "use-2"},
		"another use's closing":        &vttv1.QuestionClosed{UseId: "use-2"},
		"an id in other case":          &vttv1.UseBrokenOff{UseId: "USE-1"},
		"an empty id broken off":       &vttv1.UseBrokenOff{},
		"an empty id closed":           &vttv1.QuestionClosed{},
		"an empty id replied":          qaQFReplied("", 2, ""),
		"a long id broken off":         &vttv1.UseBrokenOff{UseId: long},
		"a long id closed":             &vttv1.QuestionClosed{UseId: long},
		"a long id replied":            qaQFReplied(long, 2, ""),
		"a reply to the one before":    qaQFReplied("use-1", 1, ""),
		"a reply to the one after":     qaQFReplied("use-1", 3, ""),
		"a reply to no question":       qaQFReplied("use-1", 0, ""),
		"a reply holding nothing":      &vttv1.UseReplied{UseId: "use-1"},
		"a reply over its text's size": qaQFReplied("use-1", 2, strings.Repeat("x", 8193)),
	} {
		t.Run("one open/"+name, func(t *testing.T) {
			st := qaQFWorld(t)
			qaQFApply(t, st, qaQFAsked())
			qaQFRefused(t, st, p)
		})
	}
}

// VTT-1447
func TestQAQFEveryPayloadKindIsRuledOnWhileAQuestionIsOpen(t *testing.T) {
	may := map[string]bool{
		"session_started": true, "session_ended": true, "narration_added": true, "whisper_added": true,
		"note_upserted": true, "note_deleted": true, "actor_control_granted": true,
		"actor_control_revoked": true, "use_replied": true, "use_broken_off": true,
	}
	open, none := qaQFWorld(t), qaQFWorld(t)
	qaQFApply(t, open, qaQFAsked())
	arms := (&vttv1.Envelope{}).ProtoReflect().Descriptor().Oneofs().ByName("payload").Fields()
	seen := 0
	for i := range arms.Len() {
		name := string(arms.Get(i).Name())
		e := &vttv1.Envelope{}
		e.ProtoReflect().Mutable(arms.Get(i))
		err := engine.MayLandWhileWaiting(open, e)
		if may[name] {
			seen++
			if err != nil {
				t.Errorf("%s: %v, want it to land", name, err)
			}
		} else if !errors.Is(err, engine.ErrWaiting) {
			t.Errorf("%s: %v, want ErrWaiting", name, err)
		}
		if err := engine.MayLandWhileWaiting(none, e); err != nil {
			t.Errorf("%s with no question open: %v", name, err)
		}
	}
	if seen != len(may) {
		t.Errorf("met %d of the %d kinds that may land", seen, len(may))
	}
}

// VTT-1461
func TestQAQFTheDumpOfAnOpenQuestionIsTheOneBothFoldsWrite(t *testing.T) {
	for _, d := range qaQFDumps {
		t.Run(d.name, func(t *testing.T) {
			var raw []json.RawMessage
			if err := json.Unmarshal([]byte(d.log), &raw); err != nil {
				t.Fatal(err)
			}
			st := engine.NewState()
			var head int64
			for _, r := range raw {
				e := &vttv1.Envelope{}
				if err := protojson.Unmarshal(r, e); err != nil {
					t.Fatal(err)
				}
				if err := engine.Apply(st, e); err != nil {
					t.Fatal(err)
				}
				head = e.GetSequence()
			}
			fields := map[string]json.RawMessage{}
			if err := json.Unmarshal([]byte(qaQFBytes(t, st)), &fields); err != nil {
				t.Fatal(err)
			}
			fields["headSequence"] = json.RawMessage(fmt.Sprint(head))
			var got bytes.Buffer
			enc := json.NewEncoder(&got)
			enc.SetIndent("", "  ")
			if err := enc.Encode(fields); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(strings.Split(got.String(), "\n"), strings.Split(d.want, "\n")) {
				t.Errorf("dump:\n%s\nwant:\n%s", got.String(), d.want)
			}
		})
	}
}

var qaQFDumps = []struct{ name, log, want string }{
	{
		name: "a question with every field",
		log: "[" +
			"{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}," +
			"{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}," +
			"{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u-<1>&\", \"soFar\": {\"actorId\": \"a-1\", \"abilityId\": \"push\", \"targetIds\": [\"b-1\", \"c-1\"], \"rolls\": [{\"expression\": \"2d6 + @caster.reach\", \"results\": [1, 6], \"total\": -7, \"sides\": [6, 6], \"targetId\": \"b-1\", \"operands\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": -14, \"parts\": [{\"name\": \"base\", \"value\": -14}, {\"name\": \"none\", \"value\": 0}]}], \"readings\": [{\"expression\": \"high(1)\", \"value\": 6, \"targetId\": \"c-1\", \"operands\": [{\"scope\": \"SCOPE_ITEM\", \"kind\": \"KIND_MAXIMUM\", \"key\": \"load\", \"value\": 3}]}]}], \"outcomeSummary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\", \"outcomes\": [{\"targetId\": \"b-1\", \"result\": \"yes\", \"total\": 0}], \"compared\": [{\"expression\": \"1\", \"total\": 1}], \"referenceId\": \"r-1\", \"entryId\": \"rope\", \"lookups\": [{\"chart\": \"weights\", \"keys\": [{\"name\": \"k\", \"number\": 4}, {\"name\": \"w\", \"word\": \"big\", \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CATEGORY\", \"key\": \"size\", \"value\": 0, \"word\": \"big\", \"wordScope\": \"SCOPE_TARGET\"}]}], \"word\": \"heavy\", \"numbers\": [{\"name\": \"n\", \"value\": 2}, {\"name\": \"z\", \"value\": 0}], \"targetId\": \"b-1\"}], \"useId\": \"u-<1>&\", \"chosenTargetIds\": [\"d-1\"]}, \"given\": [{\"ordinal\": 1, \"name\": \"way\", \"option\": \"\", \"number\": 0, \"targetId\": \"\", \"text\": \"\", \"chosenNames\": [\"To the left\"]}, {\"ordinal\": 2, \"options\": [\"a\", \"b\"], \"chosenNames\": [\"A\", \"B\"]}, {\"ordinal\": 3, \"name\": \"who\", \"targetId\": \"d-1\"}, {\"ordinal\": 4, \"name\": \"say\", \"text\": \"\\u2028\\u2029\\u0001\\u007f \\ud83d\\ude00 <i>\"}], \"question\": {\"ordinal\": 5, \"name\": \"more\", \"kind\": \"KIND_SEVERAL\", \"wording\": \"Vilka v\\u00e4gar? \\u20ac <b> & 'c' \\b\\f\\r\", \"askedActorId\": \"b-1\", \"options\": [{\"label\": \"one\", \"name\": \"One & all\", \"cost\": {\"value\": 2, \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CURRENT\", \"key\": \"pool\", \"value\": 2}]}}, {\"label\": \"\", \"name\": \"\", \"cost\": {}}, {\"label\": \"two\", \"name\": \"Two\"}], \"conditions\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": 1}], \"budget\": {\"value\": 3}, \"atLeast\": {}, \"atMost\": {\"value\": -2147483648, \"operands\": [{}]}, \"targetIds\": [\"b-1\", \"c-1\"], \"aboutTargetId\": \"b-1\"}}}" +
			"]",
		want: "{\n" +
			"  \"Actors\": {\n" +
			"    \"a-1\": {\n" +
			"      \"actor_id\": \"a-1\",\n" +
			"      \"name\": \"Ada\"\n" +
			"    }\n" +
			"  },\n" +
			"  \"Conditions\": {},\n" +
			"  \"Notes\": {},\n" +
			"  \"Scenes\": {},\n" +
			"  \"Sessions\": [\n" +
			"    {\n" +
			"      \"ID\": \"s-1\",\n" +
			"      \"Name\": \"Evening\",\n" +
			"      \"StartSeq\": 1,\n" +
			"      \"EndSeq\": 0\n" +
			"    }\n" +
			"  ],\n" +
			"  \"Tokens\": {},\n" +
			"  \"Waiting\": {\n" +
			"    \"use_id\": \"u-\\u003c1\\u003e\\u0026\",\n" +
			"    \"so_far\": {\n" +
			"      \"actor_id\": \"a-1\",\n" +
			"      \"ability_id\": \"push\",\n" +
			"      \"target_ids\": [\n" +
			"        \"b-1\",\n" +
			"        \"c-1\"\n" +
			"      ],\n" +
			"      \"rolls\": [\n" +
			"        {\n" +
			"          \"expression\": \"2d6 + @caster.reach\",\n" +
			"          \"results\": [\n" +
			"            1,\n" +
			"            6\n" +
			"          ],\n" +
			"          \"total\": -7,\n" +
			"          \"sides\": [\n" +
			"            6,\n" +
			"            6\n" +
			"          ],\n" +
			"          \"target_id\": \"b-1\",\n" +
			"          \"operands\": [\n" +
			"            {\n" +
			"              \"scope\": 1,\n" +
			"              \"kind\": 1,\n" +
			"              \"key\": \"reach\",\n" +
			"              \"value\": -14,\n" +
			"              \"parts\": [\n" +
			"                {\n" +
			"                  \"name\": \"base\",\n" +
			"                  \"value\": -14\n" +
			"                },\n" +
			"                {\n" +
			"                  \"name\": \"none\"\n" +
			"                }\n" +
			"              ]\n" +
			"            }\n" +
			"          ],\n" +
			"          \"readings\": [\n" +
			"            {\n" +
			"              \"expression\": \"high(1)\",\n" +
			"              \"value\": 6,\n" +
			"              \"target_id\": \"c-1\",\n" +
			"              \"operands\": [\n" +
			"                {\n" +
			"                  \"scope\": 3,\n" +
			"                  \"kind\": 3,\n" +
			"                  \"key\": \"load\",\n" +
			"                  \"value\": 3\n" +
			"                }\n" +
			"              ]\n" +
			"            }\n" +
			"          ]\n" +
			"        }\n" +
			"      ],\n" +
			"      \"outcome_summary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\",\n" +
			"      \"outcomes\": [\n" +
			"        {\n" +
			"          \"target_id\": \"b-1\",\n" +
			"          \"result\": \"yes\"\n" +
			"        }\n" +
			"      ],\n" +
			"      \"compared\": [\n" +
			"        {\n" +
			"          \"expression\": \"1\",\n" +
			"          \"total\": 1\n" +
			"        }\n" +
			"      ],\n" +
			"      \"reference_id\": \"r-1\",\n" +
			"      \"entry_id\": \"rope\",\n" +
			"      \"lookups\": [\n" +
			"        {\n" +
			"          \"chart\": \"weights\",\n" +
			"          \"keys\": [\n" +
			"            {\n" +
			"              \"name\": \"k\",\n" +
			"              \"number\": 4\n" +
			"            },\n" +
			"            {\n" +
			"              \"name\": \"w\",\n" +
			"              \"word\": \"big\",\n" +
			"              \"operands\": [\n" +
			"                {\n" +
			"                  \"scope\": 2,\n" +
			"                  \"kind\": 4,\n" +
			"                  \"key\": \"size\",\n" +
			"                  \"word\": \"big\",\n" +
			"                  \"word_scope\": 2\n" +
			"                }\n" +
			"              ]\n" +
			"            }\n" +
			"          ],\n" +
			"          \"word\": \"heavy\",\n" +
			"          \"numbers\": [\n" +
			"            {\n" +
			"              \"name\": \"n\",\n" +
			"              \"value\": 2\n" +
			"            },\n" +
			"            {\n" +
			"              \"name\": \"z\"\n" +
			"            }\n" +
			"          ],\n" +
			"          \"target_id\": \"b-1\"\n" +
			"        }\n" +
			"      ],\n" +
			"      \"use_id\": \"u-\\u003c1\\u003e\\u0026\",\n" +
			"      \"chosen_target_ids\": [\n" +
			"        \"d-1\"\n" +
			"      ]\n" +
			"    },\n" +
			"    \"given\": [\n" +
			"      {\n" +
			"        \"ordinal\": 1,\n" +
			"        \"name\": \"way\",\n" +
			"        \"option\": \"\",\n" +
			"        \"number\": 0,\n" +
			"        \"target_id\": \"\",\n" +
			"        \"text\": \"\",\n" +
			"        \"chosen_names\": [\n" +
			"          \"To the left\"\n" +
			"        ]\n" +
			"      },\n" +
			"      {\n" +
			"        \"ordinal\": 2,\n" +
			"        \"options\": [\n" +
			"          \"a\",\n" +
			"          \"b\"\n" +
			"        ],\n" +
			"        \"chosen_names\": [\n" +
			"          \"A\",\n" +
			"          \"B\"\n" +
			"        ]\n" +
			"      },\n" +
			"      {\n" +
			"        \"ordinal\": 3,\n" +
			"        \"name\": \"who\",\n" +
			"        \"target_id\": \"d-1\"\n" +
			"      },\n" +
			"      {\n" +
			"        \"ordinal\": 4,\n" +
			"        \"name\": \"say\",\n" +
			"        \"text\": \"\\u2028\\u2029\\u0001\u007f 😀 \\u003ci\\u003e\"\n" +
			"      }\n" +
			"    ],\n" +
			"    \"question\": {\n" +
			"      \"ordinal\": 5,\n" +
			"      \"name\": \"more\",\n" +
			"      \"kind\": 2,\n" +
			"      \"wording\": \"Vilka vägar? € \\u003cb\\u003e \\u0026 'c' \\b\\f\\r\",\n" +
			"      \"asked_actor_id\": \"b-1\",\n" +
			"      \"options\": [\n" +
			"        {\n" +
			"          \"label\": \"one\",\n" +
			"          \"name\": \"One \\u0026 all\",\n" +
			"          \"cost\": {\n" +
			"            \"value\": 2,\n" +
			"            \"operands\": [\n" +
			"              {\n" +
			"                \"scope\": 2,\n" +
			"                \"kind\": 2,\n" +
			"                \"key\": \"pool\",\n" +
			"                \"value\": 2\n" +
			"              }\n" +
			"            ]\n" +
			"          }\n" +
			"        },\n" +
			"        {\n" +
			"          \"cost\": {}\n" +
			"        },\n" +
			"        {\n" +
			"          \"label\": \"two\",\n" +
			"          \"name\": \"Two\"\n" +
			"        }\n" +
			"      ],\n" +
			"      \"conditions\": [\n" +
			"        {\n" +
			"          \"scope\": 1,\n" +
			"          \"kind\": 1,\n" +
			"          \"key\": \"reach\",\n" +
			"          \"value\": 1\n" +
			"        }\n" +
			"      ],\n" +
			"      \"budget\": {\n" +
			"        \"value\": 3\n" +
			"      },\n" +
			"      \"at_least\": {},\n" +
			"      \"at_most\": {\n" +
			"        \"value\": -2147483648,\n" +
			"        \"operands\": [\n" +
			"          {}\n" +
			"        ]\n" +
			"      },\n" +
			"      \"target_ids\": [\n" +
			"        \"b-1\",\n" +
			"        \"c-1\"\n" +
			"      ],\n" +
			"      \"about_target_id\": \"b-1\"\n" +
			"    }\n" +
			"  },\n" +
			"  \"headSequence\": 3\n" +
			"}\n",
	},
	{
		name: "a question with almost none",
		log: "[" +
			"{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}," +
			"{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}," +
			"{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u\", \"soFar\": {\"abilityId\": \"push\"}, \"given\": [{}], \"question\": {\"wording\": \"?\"}}}" +
			"]",
		want: "{\n" +
			"  \"Actors\": {\n" +
			"    \"a-1\": {\n" +
			"      \"actor_id\": \"a-1\",\n" +
			"      \"name\": \"Ada\"\n" +
			"    }\n" +
			"  },\n" +
			"  \"Conditions\": {},\n" +
			"  \"Notes\": {},\n" +
			"  \"Scenes\": {},\n" +
			"  \"Sessions\": [\n" +
			"    {\n" +
			"      \"ID\": \"s-1\",\n" +
			"      \"Name\": \"Evening\",\n" +
			"      \"StartSeq\": 1,\n" +
			"      \"EndSeq\": 0\n" +
			"    }\n" +
			"  ],\n" +
			"  \"Tokens\": {},\n" +
			"  \"Waiting\": {\n" +
			"    \"use_id\": \"u\",\n" +
			"    \"so_far\": {\n" +
			"      \"ability_id\": \"push\"\n" +
			"    },\n" +
			"    \"given\": [\n" +
			"      {}\n" +
			"    ],\n" +
			"    \"question\": {\n" +
			"      \"wording\": \"?\"\n" +
			"    }\n" +
			"  },\n" +
			"  \"headSequence\": 3\n" +
			"}\n",
	},
	{
		name: "a question replied to",
		log: "[" +
			"{\"eventId\": \"e-1\", \"sequence\": \"1\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"sessionStarted\": {\"name\": \"Evening\"}}," +
			"{\"eventId\": \"e-2\", \"sequence\": \"2\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"actorAdded\": {\"actor\": {\"actorId\": \"a-1\", \"name\": \"Ada\"}}}," +
			"{\"eventId\": \"e-3\", \"sequence\": \"3\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useAsked\": {\"useId\": \"u-<1>&\", \"soFar\": {\"actorId\": \"a-1\", \"abilityId\": \"push\", \"targetIds\": [\"b-1\", \"c-1\"], \"rolls\": [{\"expression\": \"2d6 + @caster.reach\", \"results\": [1, 6], \"total\": -7, \"sides\": [6, 6], \"targetId\": \"b-1\", \"operands\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": -14, \"parts\": [{\"name\": \"base\", \"value\": -14}, {\"name\": \"none\", \"value\": 0}]}], \"readings\": [{\"expression\": \"high(1)\", \"value\": 6, \"targetId\": \"c-1\", \"operands\": [{\"scope\": \"SCOPE_ITEM\", \"kind\": \"KIND_MAXIMUM\", \"key\": \"load\", \"value\": 3}]}]}], \"outcomeSummary\": \"a \\\"quoted\\\"\\\\ line\\n\\ttab\", \"outcomes\": [{\"targetId\": \"b-1\", \"result\": \"yes\", \"total\": 0}], \"compared\": [{\"expression\": \"1\", \"total\": 1}], \"referenceId\": \"r-1\", \"entryId\": \"rope\", \"lookups\": [{\"chart\": \"weights\", \"keys\": [{\"name\": \"k\", \"number\": 4}, {\"name\": \"w\", \"word\": \"big\", \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CATEGORY\", \"key\": \"size\", \"value\": 0, \"word\": \"big\", \"wordScope\": \"SCOPE_TARGET\"}]}], \"word\": \"heavy\", \"numbers\": [{\"name\": \"n\", \"value\": 2}, {\"name\": \"z\", \"value\": 0}], \"targetId\": \"b-1\"}], \"useId\": \"u-<1>&\", \"chosenTargetIds\": [\"d-1\"]}, \"given\": [{\"ordinal\": 1, \"name\": \"way\", \"option\": \"\", \"number\": 0, \"targetId\": \"\", \"text\": \"\", \"chosenNames\": [\"To the left\"]}, {\"ordinal\": 2, \"options\": [\"a\", \"b\"], \"chosenNames\": [\"A\", \"B\"]}, {\"ordinal\": 3, \"name\": \"who\", \"targetId\": \"d-1\"}, {\"ordinal\": 4, \"name\": \"say\", \"text\": \"\\u2028\\u2029\\u0001\\u007f \\ud83d\\ude00 <i>\"}], \"question\": {\"ordinal\": 5, \"name\": \"more\", \"kind\": \"KIND_SEVERAL\", \"wording\": \"Vilka v\\u00e4gar? \\u20ac <b> & 'c' \\b\\f\\r\", \"askedActorId\": \"b-1\", \"options\": [{\"label\": \"one\", \"name\": \"One & all\", \"cost\": {\"value\": 2, \"operands\": [{\"scope\": \"SCOPE_TARGET\", \"kind\": \"KIND_CURRENT\", \"key\": \"pool\", \"value\": 2}]}}, {\"label\": \"\", \"name\": \"\", \"cost\": {}}, {\"label\": \"two\", \"name\": \"Two\"}], \"conditions\": [{\"scope\": \"SCOPE_CASTER\", \"kind\": \"KIND_NUMBER\", \"key\": \"reach\", \"value\": 1}], \"budget\": {\"value\": 3}, \"atLeast\": {}, \"atMost\": {\"value\": -2147483648, \"operands\": [{}]}, \"targetIds\": [\"b-1\", \"c-1\"], \"aboutTargetId\": \"b-1\"}}}," +
			"{\"eventId\": \"e-4\", \"sequence\": \"4\", \"sessionId\": \"s-1\", \"actorRole\": \"dm\", \"participantId\": \"p-dm\", \"useReplied\": {\"useId\": \"u-<1>&\", \"given\": {\"ordinal\": 5}}}" +
			"]",
		want: "{\n" +
			"  \"Actors\": {\n" +
			"    \"a-1\": {\n" +
			"      \"actor_id\": \"a-1\",\n" +
			"      \"name\": \"Ada\"\n" +
			"    }\n" +
			"  },\n" +
			"  \"Conditions\": {},\n" +
			"  \"Notes\": {},\n" +
			"  \"Scenes\": {},\n" +
			"  \"Sessions\": [\n" +
			"    {\n" +
			"      \"ID\": \"s-1\",\n" +
			"      \"Name\": \"Evening\",\n" +
			"      \"StartSeq\": 1,\n" +
			"      \"EndSeq\": 0\n" +
			"    }\n" +
			"  ],\n" +
			"  \"Tokens\": {},\n" +
			"  \"headSequence\": 4\n" +
			"}\n",
	},
}
