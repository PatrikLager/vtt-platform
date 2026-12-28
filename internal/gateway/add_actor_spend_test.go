package gateway_test

import (
	"strings"
	"testing"

	"github.com/coder/websocket"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func addActorCmd(a *vttv1.Actor) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{Actor: a}}}
}

func spendSheet(id string, abilities []string, resources map[string]*vttv1.Resource) *vttv1.Actor {
	return &vttv1.Actor{ActorId: id, Name: id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
		TeamId:     seedTeam,
		Attributes: map[string]int32{"brawn": 1}, References: abilityRefs("moves", abilities...), Resources: resources}
}

var stamina = map[string]*vttv1.Resource{"stamina": {Current: 2, Max: 2}}

func (f *rulesetFixture) abilityHead(t *testing.T) int64 {
	t.Helper()
	c := f.dial(f.dmToken, 0)
	defer c.Close(websocket.StatusNormalClosure, "")
	return expectCatchUpHead(t, c)
}

func refusedAppendingNothing(t *testing.T, f *rulesetFixture, c *vttv1.ClientCommand, want ...string) {
	t.Helper()
	head := f.abilityHead(t)
	conn := f.dial(f.dmToken, 0)
	sendCommand(t, conn, c)
	res := readResult(t, conn)
	if res.GetOk() {
		t.Fatalf("%v answered ok at %d, want a refusal", c.GetCommand(), res.GetSequence())
	}
	for _, w := range want {
		if !strings.Contains(res.GetError(), w) {
			t.Errorf("%v was refused with %q, which does not name %q", c.GetCommand(), res.GetError(), w)
		}
	}
	if got := f.abilityHead(t); got != head {
		t.Errorf("%v moved the log's head from %d to %d", c.GetCommand(), head, got)
	}
}

func acceptedAppending(t *testing.T, f *rulesetFixture, c *vttv1.ClientCommand, n int64) int64 {
	t.Helper()
	head := f.abilityHead(t)
	conn := f.dial(f.dmToken, 0)
	sendCommand(t, conn, c)
	res := readResult(t, conn)
	if !res.GetOk() || res.GetSequence() != head+1 {
		t.Fatalf("%v answered %+v, want ok at %d", c.GetCommand(), res, head+1)
	}
	if got := f.abilityHead(t); got != head+n {
		t.Errorf("%v moved the log's head from %d to %d, want %d events", c.GetCommand(), head, got, n)
	}
	return res.GetSequence()
}

// VTT-1114
func TestAddActorRefusesASheetThatBreaksTheSpendRule(t *testing.T) {
	f := newRulesetFixture(t, true)
	refusedAppendingNothing(t, f, addActorCmd(spendSheet("swinger", []string{"fists", "chair-swing"}, nil)),
		`gateway: add_actor: actor "swinger": references: reference "chair-swing" names ability "chair-swing", `+
			`which spends resource "stamina" the sheet does not hold`)
	refusedAppendingNothing(t, f, addActorCmd(spendSheet("hoarder", []string{"fists"}, stamina)),
		`gateway: add_actor: actor "hoarder": resources: holds resource "stamina", which no ability the sheet holds spends`)
	refusedAppendingNothing(t, f, addActorCmd(spendSheet("both", nil, map[string]*vttv1.Resource{"stamina": {Current: 1}})),
		`resources: holds resource "stamina"`)
}

// VTT-1114
func TestAddActorAcceptsASheetThatKeepsTheSpendRule(t *testing.T) {
	f := newRulesetFixture(t, true)
	acceptedAppending(t, f, addActorCmd(spendSheet("swinger", []string{"chair-swing"}, stamina)), 1)
	acceptedAppending(t, f, addActorCmd(spendSheet("drinker", nil, map[string]*vttv1.Resource{"drink": {Current: 1, Max: 4}})), 1)
}

// VTT-1163
func TestWithNoRulesetAddActorAcceptsASheetThatBreaksTheSpendRule(t *testing.T) {
	f := newRulesetFixture(t, false)
	acceptedAppending(t, f, addActorCmd(spendSheet("swinger", []string{"chair-swing"}, nil)), 1)
	acceptedAppending(t, f, addActorCmd(spendSheet("hoarder", nil, stamina)), 1)
}
