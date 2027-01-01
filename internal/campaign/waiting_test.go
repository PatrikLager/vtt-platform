package campaign_test

import (
	"errors"
	"path/filepath"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func asked(id string, ordinal int32, user, askedActor string, targets ...string) *vttv1.UseAsked {
	return &vttv1.UseAsked{UseId: id,
		SoFar:    &vttv1.AbilityUsed{ActorId: user, AbilityId: "shove", TargetIds: targets, UseId: id},
		Question: &vttv1.Question{Ordinal: ordinal, Kind: vttv1.Question_KIND_TEXT, Wording: "What?", AskedActorId: askedActor}}
}

func replied(id string, ordinal int32) *vttv1.UseReplied {
	return &vttv1.UseReplied{UseId: id, Given: &vttv1.Given{Ordinal: ordinal}}
}

func waitingCampaign(t *testing.T) (*campaign.Campaign, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "campaign")
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	party := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	for _, p := range []*vttv1.Envelope{
		oracleEnv(&vttv1.SceneCreated{SceneId: "s", Name: "Hall", GridWidth: 7, GridHeight: 3}),
		oracleEnv(&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "hero", Name: "hero", Kind: party}}),
		oracleEnv(&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "crate", Name: "crate", Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY}}),
		oracleEnv(&vttv1.TokenPlaced{TokenId: "t-hero", SceneId: "s", ActorId: "hero", Position: &vttv1.GridPosition{X: 1, Y: 1}}),
		oracleEnv(&vttv1.TokenPlaced{TokenId: "t-crate", SceneId: "s", ActorId: "crate", Position: &vttv1.GridPosition{X: 2, Y: 1}}),
	} {
		if _, err := c.Append(p); err != nil {
			t.Fatal(err)
		}
	}
	return c, dir
}

func land(t *testing.T, c *campaign.Campaign, envs ...*vttv1.Envelope) {
	t.Helper()
	if _, err := c.AppendBatch(envs); err != nil {
		t.Fatal(err)
	}
}

func moveHero() *vttv1.Envelope {
	return oracleEnv(&vttv1.TokenMoved{TokenId: "t-hero", SceneId: "s", To: &vttv1.GridPosition{X: 0, Y: 1}})
}

// VTT-1447
func TestTheCampaignRefusesAChangeBesideAnOpenQuestion(t *testing.T) {
	c, _ := waitingCampaign(t)
	land(t, c, oracleEnv(asked("u-1", 1, "hero", "hero", "crate")))
	if _, err := c.Append(moveHero()); !errors.Is(err, engine.ErrWaiting) {
		t.Fatalf("a move beside an open question answers %v, want ErrWaiting", err)
	}
	if _, err := c.AppendBatch([]*vttv1.Envelope{oracleEnv(&vttv1.NarrationAdded{Text: "x"}), moveHero()}); !errors.Is(err, engine.ErrWaiting) {
		t.Fatalf("a batch holding a move answers %v, want ErrWaiting", err)
	}
	if x := c.State().Tokens["t-hero"].X; x != 1 {
		t.Fatalf("the hero stands at x %d, want 1", x)
	}
	land(t, c, oracleEnv(&vttv1.NarrationAdded{Text: "the table waits"}))
	// What follows a reply in its own batch meets no open question.
	land(t, c, oracleEnv(replied("u-1", 1)), oracleEnv(&vttv1.AbilityUsed{ActorId: "hero", AbilityId: "shove"}), moveHero())
	if x := c.State().Tokens["t-hero"].X; x != 0 {
		t.Errorf("after the reply the hero stands at x %d, want 0", x)
	}
	if _, err := c.AppendBatch([]*vttv1.Envelope{oracleEnv(asked("u-2", 1, "hero", "hero", "crate")), moveHero()}); !errors.Is(err, engine.ErrWaiting) {
		t.Errorf("a move behind a question in one batch answers %v, want ErrWaiting", err)
	}
}

func heroEntries(t *testing.T, c *campaign.Campaign) (asks []*vttv1.UseAsked, ends []string) {
	t.Helper()
	entries, err := c.CharacterLog("hero")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if a := e.Env.GetUseAsked(); a != nil {
			asks = append(asks, a)
		}
		if e.Env.GetUseReplied() != nil {
			ends = append(ends, "replied")
		}
		if e.Env.GetUseBrokenOff() != nil {
			ends = append(ends, "broken off")
		}
		if e.Env.GetQuestionClosed() != nil {
			ends = append(ends, "closed")
		}
	}
	return asks, ends
}

func kindOfHero(k vttv1.ActorKind) *vttv1.Envelope {
	return oracleEnv(&vttv1.ActorControlGranted{ActorId: "hero", ParticipantId: "p-1", Kind: k})
}

// VTT-1455 VTT-1456
func TestALogPausedAcrossAQuestionIsToldWhereItStands(t *testing.T) {
	party, creature := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	for name, tc := range map[string]struct {
		paused []*vttv1.Envelope
		ends   []string
		asks   []int32
	}{
		"still open":       {nil, nil, []int32{1}},
		"replied":          {[]*vttv1.Envelope{oracleEnv(replied("u-1", 1))}, []string{"closed"}, []int32{1}},
		"another question": {[]*vttv1.Envelope{oracleEnv(replied("u-1", 1)), oracleEnv(asked("u-1", 2, "hero", "hero", "crate"))}, []string{"closed"}, []int32{1, 2}},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := waitingCampaign(t)
			land(t, c, oracleEnv(asked("u-1", 1, "hero", "hero", "crate")))
			land(t, c, kindOfHero(creature))
			if len(tc.paused) > 0 {
				land(t, c, tc.paused...)
			}
			land(t, c, kindOfHero(party))
			asks, ends := heroEntries(t, c)
			var ordinals []int32
			for _, a := range asks {
				ordinals = append(ordinals, a.GetQuestion().GetOrdinal())
			}
			if len(ordinals) != len(tc.asks) || ordinals[len(ordinals)-1] != tc.asks[len(tc.asks)-1] {
				t.Errorf("the log was asked questions %v, want %v", ordinals, tc.asks)
			}
			if len(ends) != len(tc.ends) || (len(ends) == 1 && ends[0] != tc.ends[0]) {
				t.Errorf("the log was told %v, want %v", ends, tc.ends)
			}
		})
	}
}

// VTT-1456
func TestALogOpenedByAGrantIsToldTheOpenQuestion(t *testing.T) {
	c, dir := waitingCampaign(t)
	land(t, c, kindOfHero(vttv1.ActorKind_ACTOR_KIND_NON_PARTY))
	land(t, c, oracleEnv(asked("u-1", 1, "hero", "hero", "crate")))
	crate := func() []campaign.CharacterEntry {
		es, err := c.CharacterLog("crate")
		if err != nil {
			t.Fatal(err)
		}
		return es
	}
	if len(crate()) != 0 {
		t.Fatal("the crate has a log before it is a party member")
	}
	land(t, c, oracleEnv(&vttv1.ActorControlGranted{ActorId: "crate", ParticipantId: "p-2", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}))
	told := 0
	for _, e := range crate() {
		if e.Env.GetUseAsked() != nil {
			told++
		}
	}
	if told != 1 {
		t.Errorf("a log opened beside an open question holds it %d times, want once", told)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := campaign.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.State().Waiting.GetUseId() != "u-1" {
		t.Errorf("a reopened campaign holds the question %v, want u-1's", again.State().Waiting)
	}
}
