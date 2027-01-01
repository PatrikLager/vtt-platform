package perceive_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
)

// questionTable is a hall with a wall down column 4: ada and bram on its left
// with the crate, cleo alone on its right with the urn.
func questionTable(t *testing.T) *engine.State {
	t.Helper()
	party, creature := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	tiles := map[string]*vttv1.TileRef{}
	for _, sq := range []string{"4,0", "4,1", "4,2"} {
		tiles[sq] = &vttv1.TileRef{Kind: "wall"}
	}
	st := engine.NewState()
	put := func(env *vttv1.Envelope) {
		t.Helper()
		if err := engine.Apply(st, env); err != nil {
			t.Fatal(err)
		}
	}
	put(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "s", Name: "Hall", GridWidth: 9, GridHeight: 3, Tiles: tiles}}})
	for _, a := range []struct {
		id   string
		kind vttv1.ActorKind
		x    int32
	}{{"ada", party, 0}, {"bram", party, 1}, {"crate", creature, 2}, {"cleo", party, 7}, {"urn", creature, 8}} {
		put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: a.id, Name: a.id, Kind: a.kind}}}})
		put(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "t-" + a.id, SceneId: "s", ActorId: a.id, Position: &vttv1.GridPosition{X: a.x, Y: 1}}}})
	}
	return st
}

type questionSeat struct {
	eyes  perceive.Eyes
	pr    *perceive.Projection
	shown *engine.State
}

func questionSeats(st *engine.State, ids ...string) map[string]*questionSeat {
	out := map[string]*questionSeat{}
	for _, id := range ids {
		eyes := perceive.Eyes{Shoulder: id}
		out[id] = &questionSeat{eyes: eyes, pr: perceive.New(eyes, st), shown: engine.NewState()}
	}
	return out
}

// sendQuestion lands env in the world and answers what each seat is sent of a
// use that asks, folding it onto that seat's own question.
func sendQuestion(t *testing.T, st *engine.State, seats map[string]*questionSeat, env *vttv1.Envelope) map[string][]*vttv1.Envelope {
	t.Helper()
	env.ParticipantId, env.ActorRole, env.EventId = "p-1", "player", "ev"
	if err := engine.Apply(st, env); err != nil {
		t.Fatal(err)
	}
	sent := map[string][]*vttv1.Envelope{}
	for id, s := range seats {
		for _, f := range s.pr.Event(s.eyes, env, s.shown, st) {
			if f.GetUseAsked() == nil && f.GetUseReplied() == nil && f.GetUseBrokenOff() == nil &&
				f.GetQuestionClosed() == nil && f.GetAbilityUsed() == nil {
				continue
			}
			if f.ParticipantId != "" || f.ActorRole != "" {
				t.Errorf("%s is told who sent %T", id, f.Payload)
			}
			if err := engine.Apply(s.shown, f); err != nil {
				t.Fatalf("%s is sent what its log refuses: %v", id, err)
			}
			sent[id] = append(sent[id], f)
		}
	}
	return sent
}

func askedOf(asked string, q *vttv1.Question, user string, targets ...string) *vttv1.Envelope {
	if q == nil {
		q = &vttv1.Question{}
	}
	q.Ordinal, q.Wording, q.AskedActorId = max(q.Ordinal, 1), "What?", asked
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: &vttv1.UseAsked{UseId: "u", Question: q,
		SoFar: &vttv1.AbilityUsed{ActorId: user, AbilityId: "shove", TargetIds: targets, UseId: "u",
			Compared: []*vttv1.AbilityUsed_Roll{{Expression: "12", Total: 12}}}}}}
}

func repliedWith(g *vttv1.Given) *vttv1.Envelope {
	g.Ordinal = max(g.Ordinal, 1)
	return &vttv1.Envelope{Payload: &vttv1.Envelope_UseReplied{UseReplied: &vttv1.UseReplied{UseId: "u", Given: g}}}
}

func readFrom(scope vttv1.AbilityUsed_Operand_Scope) []*vttv1.AbilityUsed_Operand {
	return []*vttv1.AbilityUsed_Operand{{Scope: scope, Kind: vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "k", Value: 3}}
}

func figureFrom(scope vttv1.AbilityUsed_Operand_Scope) *vttv1.Question_Figure {
	return &vttv1.Question_Figure{Value: 3, Operands: readFrom(scope)}
}

const (
	fromCaster = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	fromTarget = vttv1.AbilityUsed_Operand_SCOPE_TARGET
)

// VTT-1453 VTT-1454 VTT-1455 VTT-1464
func TestAQuestionIsSentBySight(t *testing.T) {
	t.Run("to a log that saw everyone it names, and its end to that log alone", func(t *testing.T) {
		for name, end := range map[string]*vttv1.Envelope{
			"a reply":     repliedWith(&vttv1.Given{}),
			"a break-off": {Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: "u"}}},
		} {
			st := questionTable(t)
			seats := questionSeats(st, "ada", "bram", "cleo")
			sent := sendQuestion(t, st, seats, askedOf("ada", nil, "ada", "crate"))
			for _, id := range []string{"ada", "bram"} {
				if len(sent[id]) != 1 || sent[id][0].GetUseAsked().GetQuestion().GetWording() != "What?" {
					t.Errorf("%s: %s is sent %v, want the question", name, id, sent[id])
				}
				if sent[id][0].GetUseAsked().GetSoFar().GetCompared() != nil {
					t.Errorf("%s: %s is sent what a number was compared with", name, id)
				}
			}
			if len(sent["cleo"]) != 0 {
				t.Errorf("%s: cleo, who sees neither, is sent %v", name, sent["cleo"])
			}
			sent = sendQuestion(t, st, seats, end)
			if len(sent["ada"]) != 1 || len(sent["bram"]) != 1 || len(sent["cleo"]) != 0 {
				t.Errorf("%s: sent to ada %v, bram %v, cleo %v; want it to ada and bram alone", name, sent["ada"], sent["bram"], sent["cleo"])
			}
		}
	})
	t.Run("not when one it names is unseen", func(t *testing.T) {
		st := questionTable(t)
		sent := sendQuestion(t, st, questionSeats(st, "ada", "cleo"), askedOf("ada", nil, "ada", "crate", "urn"))
		if len(sent["ada"])+len(sent["cleo"]) != 0 {
			t.Errorf("sent %v, want nothing", sent)
		}
	})
	t.Run("figures of a creature's sheet to the character asked alone", func(t *testing.T) {
		q := func() *vttv1.Question {
			return &vttv1.Question{AboutTargetId: "crate", Conditions: readFrom(fromTarget),
				Budget: figureFrom(fromTarget), AtLeast: figureFrom(fromTarget), AtMost: figureFrom(fromCaster),
				Options: []*vttv1.Question_Option{{Label: "a", Name: "A", Cost: figureFrom(fromTarget)}}}
		}
		st := questionTable(t)
		sent := sendQuestion(t, st, questionSeats(st, "ada", "bram"), askedOf("ada", q(), "ada", "crate"))
		if got := sent["ada"][0].GetUseAsked().GetQuestion(); !proto.Equal(got, st.Waiting.GetQuestion()) {
			t.Errorf("the character asked is sent %v, want it whole", got)
		}
		got := sent["bram"][0].GetUseAsked().GetQuestion()
		if got.Budget != nil || got.AtLeast != nil || got.Options != nil || got.Conditions != nil {
			t.Errorf("another log is sent a creature's numbers: %v", got)
		}
		if got.GetAtMost().GetValue() != 3 {
			t.Errorf("another log is not sent a party member's number: %v", got)
		}
		// Asked of the DM, it is no character's own.
		st = questionTable(t)
		sent = sendQuestion(t, st, questionSeats(st, "ada"), askedOf("", q(), "ada", "crate"))
		if got := sent["ada"][0].GetUseAsked().GetQuestion(); got.Budget != nil || got.Options != nil {
			t.Errorf("a question to the DM sends a player a creature's numbers: %v", got)
		}
	})
	t.Run("an option's price from a creature's sheet is cut and the option stays", func(t *testing.T) {
		st := questionTable(t)
		q := &vttv1.Question{AboutTargetId: "crate", Conditions: readFrom(fromCaster),
			Options: []*vttv1.Question_Option{{Label: "a", Name: "A", Cost: figureFrom(fromTarget)}, {Label: "b", Name: "B", Cost: figureFrom(fromCaster)}}}
		sent := sendQuestion(t, st, questionSeats(st, "bram"), askedOf("ada", q, "ada", "crate"))
		got := sent["bram"][0].GetUseAsked().GetQuestion()
		if len(got.Options) != 2 || got.Options[0].Cost != nil || got.Options[1].GetCost().GetValue() != 3 || got.Conditions != nil {
			t.Errorf("sent %v", got)
		}
	})
	t.Run("offered targets to the character asked alone, and those it sees", func(t *testing.T) {
		st := questionTable(t)
		sent := sendQuestion(t, st, questionSeats(st, "ada", "bram"), askedOf("ada", &vttv1.Question{TargetIds: []string{"crate", "urn"}, AimsAtEnemy: true}, "ada", "crate"))
		if got := sent["ada"][0].GetUseAsked().GetQuestion().GetTargetIds(); len(got) != 1 || got[0] != "crate" || !sent["ada"][0].GetUseAsked().GetQuestion().GetAimsAtEnemy() {
			t.Errorf("the character asked is offered %v, want the crate alone", got)
		}
		if got := sent["bram"][0].GetUseAsked().GetQuestion().GetTargetIds(); len(got) != 0 || sent["bram"][0].GetUseAsked().GetQuestion().GetAimsAtEnemy() {
			t.Errorf("another is told %v is offered", got)
		}
	})
	t.Run("a chosen target a log does not see", func(t *testing.T) {
		st := questionTable(t)
		seats := questionSeats(st, "ada")
		sendQuestion(t, st, seats, askedOf("", nil, "ada", "crate"))
		urn := "urn"
		sent := sendQuestion(t, st, seats, repliedWith(&vttv1.Given{TargetId: &urn}))
		if len(sent["ada"]) != 1 || sent["ada"][0].GetUseReplied().GetGiven().TargetId != nil {
			t.Errorf("sent %v, want the reply with no target", sent["ada"])
		}
		sent = sendQuestion(t, st, seats, &vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: &vttv1.AbilityUsed{
			ActorId: "ada", AbilityId: "shove", TargetIds: []string{"crate"}, ChosenTargetIds: []string{"urn"}}}})
		if len(sent["ada"]) != 0 {
			t.Errorf("a use on an unseen chosen target is sent: %v", sent["ada"])
		}
	})
	t.Run("a chosen target a log sees", func(t *testing.T) {
		st := questionTable(t)
		seats := questionSeats(st, "ada")
		sendQuestion(t, st, seats, askedOf("", nil, "ada", "crate"))
		bram := "bram"
		sent := sendQuestion(t, st, seats, repliedWith(&vttv1.Given{TargetId: &bram}))
		if got := sent["ada"][0].GetUseReplied().GetGiven().GetTargetId(); got != "bram" {
			t.Errorf("the chosen target reads %q, want bram", got)
		}
	})
}

// VTT-1511
func TestALateQuestionIsCutAsAnyOther(t *testing.T) {
	st := questionTable(t)
	q := &vttv1.Question{AboutTargetId: "crate", Budget: figureFrom(fromTarget), TargetIds: []string{"crate", "urn"}}
	if err := engine.Apply(st, askedOf("ada", q, "ada", "crate")); err != nil {
		t.Fatal(err)
	}
	seats := questionSeats(st, "ada", "bram", "cleo")
	sent := sendQuestion(t, st, seats, &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: "x"}}})
	if len(sent["ada"]) != 1 || sent["ada"][0].GetUseAsked().GetQuestion().GetBudget() == nil {
		t.Errorf("the character asked is told %v, want the question whole", sent["ada"])
	}
	if len(sent["bram"]) != 1 || sent["bram"][0].EventId != "" {
		t.Fatalf("bram is told %v, want one question with no event id", sent["bram"])
	}
	got := sent["bram"][0].GetUseAsked()
	if got.GetQuestion().Budget != nil || len(got.GetQuestion().TargetIds) != 0 || got.GetSoFar().Compared != nil {
		t.Errorf("a late question is not cut: %v", got)
	}
	if len(sent["cleo"]) != 0 {
		t.Errorf("cleo, who sees nobody it names, is told %v", sent["cleo"])
	}
	if st.Waiting.GetQuestion().GetBudget() == nil {
		t.Error("the cut reached the world's own question")
	}
	// Told once.
	if again := sendQuestion(t, st, seats, &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: "y"}}}); len(again["ada"])+len(again["bram"]) != 0 {
		t.Errorf("the question is told again: %v", again)
	}
}

// unnoticed marks a use of env as one each actor it is used on is not told of.
func unnoticed(env *vttv1.Envelope) *vttv1.Envelope {
	u := env.GetAbilityUsed()
	if ua := env.GetUseAsked(); ua != nil {
		u = ua.GetSoFar()
	}
	u.UntoldActorIds = u.GetTargetIds()
	return env
}

func itemQuestion(ordinal int32) *vttv1.Question {
	return &vttv1.Question{Ordinal: ordinal, Kind: vttv1.Question_KIND_ITEM, SheetActorId: "ada",
		Items: []*vttv1.Question_Item{{ReferenceId: "r-1", EntryId: "echo", Name: "Echo", Place: "mike"}}}
}

func itemGiven(ordinal int32) *vttv1.Given {
	return &vttv1.Given{Ordinal: ordinal, ReferenceId: proto.String("r-1"), ChosenNames: []string{"Echo"}}
}

func usedBy(user string, targets ...string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: &vttv1.AbilityUsed{
		ActorId: user, AbilityId: "shove", TargetIds: targets, UseId: "u"}}}
}

func chatter(text string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{Text: text}}}
}

// VTT-1506 VTT-1508 VTT-1511
func TestAnUnnoticedTheftIsNotToldToTheOneRobbed(t *testing.T) {
	t.Run("nothing of the use, asked, replied or ended", func(t *testing.T) {
		for name, end := range map[string]*vttv1.Envelope{
			"the use's own entry": unnoticed(usedBy("crate", "ada")),
			"a break-off":         {Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: "u"}}},
		} {
			st := questionTable(t)
			seats := questionSeats(st, "ada", "bram")
			second := unnoticed(askedOf("crate", itemQuestion(2), "crate", "ada"))
			second.GetUseAsked().Given = []*vttv1.Given{itemGiven(1)}
			log := []*vttv1.Envelope{unnoticed(askedOf("crate", itemQuestion(1), "crate", "ada")), chatter("x"),
				repliedWith(itemGiven(1)), second}
			if end.GetAbilityUsed() != nil {
				log = append(log, repliedWith(itemGiven(2)))
			}
			for i, env := range append(log, end) {
				sent := sendQuestion(t, st, seats, env)
				if len(sent["ada"]) != 0 {
					t.Errorf("%s: entry %d: ada, who is robbed, is sent %v", name, i, sent["ada"])
				}
				if env.GetNarrationAdded() == nil && len(sent["bram"]) != 1 {
					t.Errorf("%s: entry %d: bram, who sees it, is sent %v, want it", name, i, sent["bram"])
				}
				for _, f := range sent["bram"] {
					g := f.GetUseReplied().GetGiven()
					ua := f.GetUseAsked()
					if g.GetReferenceId() != "" || len(g.GetChosenNames()) != 0 || len(ua.GetQuestion().GetItems()) != 0 ||
						ua.GetQuestion().GetSheetActorId() != "" {
						t.Errorf("%s: entry %d: bram is told of the item: %v", name, i, f)
					}
					for _, g := range ua.GetGiven() {
						if g.ReferenceId != nil || g.ChosenNames != nil {
							t.Errorf("%s: entry %d: bram is told what an earlier reply chose: %v", name, i, g)
						}
					}
					if len(ua.GetSoFar().GetUntoldActorIds())+len(f.GetAbilityUsed().GetUntoldActorIds()) != 0 {
						t.Errorf("%s: entry %d: bram is told that somebody is not told: %v", name, i, f)
					}
				}
			}
		}
	})

	t.Run("nor by a log that opens late, which an onlooker's is told", func(t *testing.T) {
		st := questionTable(t)
		if err := engine.Apply(st, unnoticed(askedOf("crate", itemQuestion(1), "crate", "ada"))); err != nil {
			t.Fatal(err)
		}
		sent := sendQuestion(t, st, questionSeats(st, "ada", "bram"), chatter("x"))
		if len(sent["ada"]) != 0 || len(sent["bram"]) != 1 {
			t.Fatalf("ada is told %v and bram %v, want bram alone told", sent["ada"], sent["bram"])
		}
		if u := sent["bram"][0].GetUseAsked().GetSoFar(); len(u.GetUntoldActorIds()) != 0 {
			t.Errorf("a late question says who is not told: %v", u)
		}
	})

	t.Run("nor by a viewer that moves to the eyes of the one robbed", func(t *testing.T) {
		st := questionTable(t)
		seats := questionSeats(st, "bram")
		sendQuestion(t, st, seats, unnoticed(askedOf("crate", itemQuestion(1), "crate", "ada")))
		s := seats["bram"]
		var closed int
		for _, f := range s.pr.Perch(perceive.Eyes{Shoulder: "ada"}, s.shown, st, 9) {
			if f.GetQuestionClosed() != nil {
				closed++
			}
			if f.GetUseAsked() != nil {
				t.Errorf("the one robbed is told the question: %v", f)
			}
		}
		if closed != 1 {
			t.Errorf("the question the viewer held is closed %d times, want once", closed)
		}
	})

	t.Run("but a question asked of the one robbed", func(t *testing.T) {
		st := questionTable(t)
		seats := questionSeats(st, "ada")
		sent := sendQuestion(t, st, seats, unnoticed(askedOf("ada", itemQuestion(1), "crate", "ada")))
		if len(sent["ada"]) != 1 || len(sent["ada"][0].GetUseAsked().GetQuestion().GetItems()) != 1 {
			t.Fatalf("ada, who is asked, is told %v, want the question and its item", sent["ada"])
		}
		own := repliedWith(itemGiven(1))
		own.GetUseReplied().UntoldActorIds = []string{"ada"}
		sent = sendQuestion(t, st, seats, own)
		if len(sent["ada"]) != 1 || sent["ada"][0].GetUseReplied().GetGiven().GetReferenceId() != "r-1" {
			t.Errorf("ada is told %v, want its own reply whole", sent["ada"])
		}
		if sent = sendQuestion(t, st, seats, unnoticed(usedBy("crate", "ada"))); len(sent["ada"]) != 0 {
			t.Errorf("ada is told the use: %v", sent["ada"])
		}
	})
}

// VTT-1508
func TestANoticedDisarmingIsToldWithoutTheItem(t *testing.T) {
	st := questionTable(t)
	seats := questionSeats(st, "ada", "bram")
	sent := sendQuestion(t, st, seats, askedOf("bram", itemQuestion(1), "bram", "ada"))
	if q := sent["bram"][0].GetUseAsked().GetQuestion(); len(q.GetItems()) != 1 || q.GetSheetActorId() != "ada" {
		t.Errorf("bram, who is asked, is offered %v, want the item", q)
	}
	if len(sent["ada"]) != 1 || len(sent["ada"][0].GetUseAsked().GetQuestion().GetItems()) != 0 {
		t.Fatalf("ada is told %v, want the question without the item", sent["ada"])
	}
	sent = sendQuestion(t, st, seats, repliedWith(itemGiven(1)))
	if g := sent["bram"][0].GetUseReplied().GetGiven(); g.GetReferenceId() != "r-1" || len(g.GetChosenNames()) != 1 {
		t.Errorf("bram is told %v, want the reply whole", g)
	}
	if g := sent["ada"][0].GetUseReplied().GetGiven(); g.ReferenceId != nil || g.ChosenNames != nil {
		t.Errorf("ada is told which item was chosen: %v", g)
	}
	if sent = sendQuestion(t, st, seats, usedBy("bram", "ada")); len(sent["ada"]) != 1 {
		t.Errorf("ada is told %v of the use, want its entry", sent["ada"])
	}
}
