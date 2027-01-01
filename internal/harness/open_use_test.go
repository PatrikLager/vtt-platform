package harness_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/harness"
)

func askedEnv(useID string) *vttv1.Envelope {
	return &vttv1.Envelope{EventId: useID, Payload: &vttv1.Envelope_UseAsked{UseAsked: &vttv1.UseAsked{
		UseId: useID, SoFar: &vttv1.AbilityUsed{ActorId: "brawler", AbilityId: "fists"},
		Question: &vttv1.Question{Ordinal: 1, Kind: vttv1.Question_KIND_TEXT, Wording: "What now?"},
	}}}
}

func brokenOffEnv(useID string) *vttv1.Envelope {
	return &vttv1.Envelope{EventId: "off-" + useID, Payload: &vttv1.Envelope_UseBrokenOff{UseBrokenOff: &vttv1.UseBrokenOff{UseId: useID}}}
}

const breakOffCmdJSON = `{"breakOffUse":{"useId":"{{use}}"}}`

// A player's seat numbers its entries on its own, so its later number names
// no later use.
func TestAStepNamesTheUseThatAskedLast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dm, player := newFakeConn("dm"), newFakeConn("player")
		world := map[string]*fakeConn{"dm": dm, "player": player}
		send := sequencedSend(world, []scriptedResult{
			{seq: 1, env: askedEnv("first"), to: []string{"dm"}},
			{seq: 2, env: brokenOffEnv("first"), to: []string{"dm"}},
			{seq: 3, env: askedEnv("second"), to: []string{"dm"}},
			{seq: 4, env: brokenOffEnv("second"), to: []string{"dm"}},
		})
		var named []string
		dm.send = func(cmd *vttv1.ClientCommand) (*vttv1.CommandResult, error) {
			if off := cmd.GetBreakOffUse(); off != nil {
				named = append(named, off.GetUseId())
			} else {
				stray := askedEnv("stray")
				stray.Sequence = 90 + int64(len(named))
				broadcast(world, stray, "player")
			}
			return send(cmd)
		}
		use := harness.Step{By: "dm", Command: rawCmd(t, useAbilityCmdJSON), Expect: &harness.Expect{OK: true}}
		off := harness.Step{By: "dm", Command: rawCmd(t, breakOffCmdJSON), Expect: &harness.Expect{OK: true}}
		sc := &harness.Scenario{
			Participants: []harness.Participant{{Name: "dm", Role: "dm"}, {Name: "player", Role: "player"}},
			Steps:        []harness.Step{use, off, use, off},
		}
		if _, err := harness.RunScenario(context.Background(), sc, fixedDialer(world), nil, io.Discard); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(named, []string{"first", "second"}) {
			t.Errorf("the steps broke off %q, want the use that asked last each time", named)
		}
	})
}

func TestAStepNamingAnOpenUseBeforeAnyAskedFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dm := newFakeConn("dm")
		world := map[string]*fakeConn{"dm": dm}
		sent := false
		dm.send = func(*vttv1.ClientCommand) (*vttv1.CommandResult, error) {
			sent = true
			return &vttv1.CommandResult{Ok: true}, nil
		}
		sc := &harness.Scenario{
			Participants: []harness.Participant{{Name: "dm", Role: "dm"}},
			Steps:        []harness.Step{{By: "dm", Command: rawCmd(t, breakOffCmdJSON), Expect: &harness.Expect{OK: true}}},
		}
		rep, err := harness.RunScenario(context.Background(), sc, fixedDialer(world), nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Pass || sent || !strings.Contains(rep.Steps[0].Detail, "no use has stopped to ask") {
			t.Errorf("pass %v, sent %v, detail %q, want a step that fails unsent", rep.Pass, sent, rep.Steps[0].Detail)
		}
	})
}
