package gateway_test

import (
	"strings"
	"testing"
	"time"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func abilitiesOf(t *testing.T, what string, fr *vttv1.ServerFrame) string {
	t.Helper()
	set := fr.GetWatchableChanged()
	if set == nil {
		t.Fatalf("%s: got %v, want a WatchableChanged", what, fr)
	}
	pairs := make([]string, len(set.GetActors()))
	for i, a := range set.GetActors() {
		pairs[i] = a.GetActorId() + ":" + strings.Join(a.GetAbilityIds(), ",")
	}
	return strings.Join(pairs, " ")
}

func requireAbilities(t *testing.T, what string, fr *vttv1.ServerFrame, want string) {
	t.Helper()
	if got := abilitiesOf(t, what, fr); got != want {
		t.Fatalf("%s: the set's ability ids are [%s], want [%s]", what, got, want)
	}
}

func (w *watchConn) openWithAbilities(want, viewpoint string) {
	w.t.Helper()
	if head := w.mustAny(); head.GetCatchUpHead() == nil {
		w.t.Fatalf("the first frame is %v, want the catch-up head", head)
	}
	requireAbilities(w.t, "the frame after the head", w.mustAny(), want)
	requireViewpoint(w.t, "the frame after the set", w.mustAny(), viewpoint)
}

func changeAbility(t *testing.T, dm *watchConn, cmd *vttv1.ClientCommand) {
	t.Helper()
	if r := dm.command(cmd); !r.GetOk() {
		t.Fatalf("the DM's %v was refused: %s", cmd.GetCommand(), r.GetError())
	}
}

func requireLastEntry(t *testing.T, what string, f *gwFixture, actorID string, held int, is func(*vttv1.Envelope) bool) {
	t.Helper()
	log := logOf(t, f, actorID)
	if len(log) != held+1 || !is(log[held]) {
		t.Fatalf("%s: %s's log grew from %d to %d entries, want one more, the change", what, actorID, held, len(log))
	}
}

func heldAbility(actorID, referenceID, ability string) *vttv1.ReferenceAdded {
	return &vttv1.ReferenceAdded{ActorId: actorID, ReferenceId: referenceID, Reference: byRefAbility(ability)}
}

// Keep a1's reference ids out of its abilities' byte order, and hotel named
// outside november alone.
// VTT-1106
func TestAPlayersSetCarriesTheAbilitiesEachControlledPartyMembersSheetHoldsByReferenceInByteOrder(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		heldAbility("a1", "r1", "india"), heldAbility("a1", "r2", "golf"),
		&vttv1.ReferenceAdded{ActorId: "a1", ReferenceId: "r3", Reference: &vttv1.Reference{EntryId: "hotel", Place: "mike"}},
		&vttv1.ReferenceAdded{ActorId: "a1", ReferenceId: "r4", Reference: &vttv1.Reference{EntryId: "echo", Place: "mike"}},
		&vttv1.AbilityGiven{ActorId: "a1", AbilityId: "hotel"},
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", References: map[string]*vttv1.Reference{
			"z": byRefAbility("golf"), "a": byRefAbility("hotel"), "m": byRefAbility("golf")}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER},
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "pet", Name: "Pet", References: map[string]*vttv1.Reference{
			"r": byRefAbility("hotel")}}},
		&vttv1.ActorControlGranted{ActorId: "pet", ParticipantId: participantID(t, f, f.dmToken),
			Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY})

	lera := f.watch(f.playerToken, 0, "")
	lera.openWithAbilities("a1:golf,india a2:golf,hotel", "a1")
}

// VTT-1106
func TestTheSetCarriesNoAbilitiesWhenNoRulesetIsServed(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign, heldAbility("a1", "r1", "golf"), &vttv1.AbilityGiven{ActorId: "a1", AbilityId: "golf"})
	lera := f.watch(f.playerToken, 0, "")
	lera.openWithAbilities("a1:", "a1")
	lera.requireEntries(f, "a1's log at the opening", "a1", 0)
	held := len(logOf(t, f, "a1"))
	appendEvents(t, f.campaign, heldAbility("a1", "r2", "hotel"))
	lera.requireEntries(f, "a1's log after a reference to an ability, with no set before it", "a1", held)
	lera.quietAll(300 * time.Millisecond)
}

// VTT-1106
func TestTheSetOfASpectatorCarriesNoAbilities(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
			References: map[string]*vttv1.Reference{"r": byRefAbility("hotel")}}},
		heldAbility("a1", "r1", "golf"))

	w := f.watch(f.spectatorToken, 0, "")
	if head := w.mustAny(); head.GetCatchUpHead() == nil {
		t.Fatalf("the spectator: the first frame is %v, want the catch-up head", head)
	}
	requireAbilities(t, "the spectator's opening set", w.mustAny(), "a1: a2:")
}

// Keep a1 holding an ability: the set carries the granted party member's alone.
// VTT-1106 VTT-893
func TestASpectatorGrantedAPartyMemberIsSentItsAbilities(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "c1", Name: "Corin", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
			References: map[string]*vttv1.Reference{"r": byRefAbility("hotel")}}},
		heldAbility("a1", "r1", "golf"))

	w := f.watch(f.spectatorToken, 0, "")
	w.openWithAbilities("a1: c1:", "")
	appendEvents(t, f.campaign, &vttv1.ActorControlGranted{ActorId: "c1",
		ParticipantId: participantID(t, f, f.spectatorToken), Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	requireAbilities(t, "the seat, after the grant", w.mustAny(), "c1:hotel")
	requireViewpoint(t, "after the grant's set", w.mustAny(), "c1")
	w.requireEntries(f, "c1's log from its first entry", "c1", 0)
	held := len(logOf(t, f, "c1"))
	appendEvents(t, f.campaign, heldAbility("c1", "q", "golf"))
	requireAbilities(t, "the seat, after the reference", w.mustAny(), "c1:golf,hotel")
	w.requireEntries(f, "c1's log after the reference", "c1", held)
	w.quietAll(300 * time.Millisecond)
}

// Keep a2 without a token: a1's log must be sent nothing of a2's change, so
// a1's seat is told by the set alone. Keep the log naming the served ruleset:
// a removal's batch is then its own entry alone (VTT-1148).
// VTT-1106
func TestAChangeToAControlledPartyMembersAbilitiesSendsEachOfTheirSeatsANewSetBeforeItsEntry(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		&vttv1.RulesetNamed{RulesetId: "by-reference", Version: "1", Name: "By Reference"},
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", References: map[string]*vttv1.Reference{
			"r-hotel": byRefAbility("hotel")}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	onA1 := f.watch(f.playerToken, 0, "")
	onA1.openWithAbilities("a1: a2:hotel", "a1")
	onA1.requireEntries(f, "a1's log at the opening", "a1", 0)
	onA2 := f.watch(f.playerToken, 0, "a2")
	onA2.openWithAbilities("a1: a2:hotel", "a2")
	onA2.requireEntries(f, "a2's log at the opening", "a2", 0)
	dm := f.watch(f.dmToken, 0, "")

	for _, c := range []struct {
		change *vttv1.ClientCommand
		want   string
		is     func(*vttv1.Envelope) bool
	}{
		{addReferenceCmd("a2", "r-golf", "golf", "november", ""), "a1: a2:golf,hotel",
			func(e *vttv1.Envelope) bool { return e.GetReferenceAdded().GetReferenceId() == "r-golf" }},
		{removeReferenceCmd("a2", "r-hotel"), "a1: a2:golf",
			func(e *vttv1.Envelope) bool { return e.GetReferenceRemoved().GetReferenceId() == "r-hotel" }},
	} {
		heldA1, heldA2 := len(logOf(t, f, "a1")), len(logOf(t, f, "a2"))
		changeAbility(t, dm, c.change)
		requireAbilities(t, "the seat on a2, after the change", onA2.mustAny(), c.want)
		requireLastEntry(t, "after the change", f, "a2", heldA2, c.is)
		onA2.requireEntries(f, "a2's log after its set", "a2", heldA2)
		requireAbilities(t, "the seat on a1, after the change", onA1.mustAny(), c.want)
		if got := len(logOf(t, f, "a1")); got != heldA1 {
			t.Fatalf("a1's log grew from %d to %d entries at a2's change, so its seat's silence shows nothing", heldA1, got)
		}
		onA1.quietAll(300 * time.Millisecond)
		onA2.quietAll(100 * time.Millisecond)
	}
}

// VTT-1106 VTT-1133
func TestARemovalWhoseBatchOpensWithARulesetNamedSendsTheSetBeforeBothEntries(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", References: map[string]*vttv1.Reference{
			"r-hotel": byRefAbility("hotel"), "r-golf": byRefAbility("golf")}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	if f.campaign.State().RulesetID != "" {
		t.Fatal("the log names a ruleset, so the removal's batch would not open with one")
	}
	onA2 := f.watch(f.playerToken, 0, "a2")
	onA2.openWithAbilities("a1: a2:golf,hotel", "a2")
	onA2.requireEntries(f, "a2's log at the opening", "a2", 0)
	dm := f.watch(f.dmToken, 0, "")

	held := len(logOf(t, f, "a2"))
	changeAbility(t, dm, removeReferenceCmd("a2", "r-hotel"))
	requireAbilities(t, "the seat on a2, after the removal", onA2.mustAny(), "a1: a2:golf")
	log := logOf(t, f, "a2")
	if len(log) != held+2 || log[held].GetRulesetNamed() == nil || log[held+1].GetReferenceRemoved().GetReferenceId() != "r-hotel" {
		t.Fatalf("a2's log grew from %d entries by %v, want the RulesetNamed and then the removal", held, log[held:])
	}
	onA2.requireEntries(f, "a2's log after its set", "a2", held)
	onA2.quietAll(100 * time.Millisecond)
}

// VTT-1106
func TestAnAbilityAddedToAnotherPlayersPartyMemberSendsThisPlayerNoSet(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign, partyMemberOf("p2", participantID(t, f, f.otherPlayerToken))...)
	lera := f.watch(f.playerToken, 0, "")
	lera.openWithAbilities("a1:", "a1")
	lera.requireEntries(f, "a1's log at the opening", "a1", 0)
	ivo := f.watch(f.otherPlayerToken, 0, "")
	ivo.openWithAbilities("p2:", "p2")
	ivo.requireEntries(f, "p2's log at the opening", "p2", 0)

	held := len(logOf(t, f, "a1"))
	appendEvents(t, f.campaign, heldAbility("p2", "r", "golf"))
	requireAbilities(t, "Ivo's seat, after the reference", ivo.mustAny(), "p2:golf")
	appendEvents(t, f.campaign, &vttv1.NarrationAdded{Text: "the reference changed nothing Lera controls"})
	lera.requireEntries(f, "a1's log after the reference and a narration", "a1", held)
	lera.quietAll(300 * time.Millisecond)
}

// Keep the closing reference to an ability: it proves the seats could be told.
// VTT-1107
func TestAReferenceCommandOnACatalogueEntrySendsNoParticipantANewSet(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", References: map[string]*vttv1.Reference{
			"r-hotel": byRefAbility("hotel")}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	onA1 := f.watch(f.playerToken, 0, "")
	onA1.openWithAbilities("a1: a2:hotel", "a1")
	onA1.requireEntries(f, "a1's log at the opening", "a1", 0)
	onA2 := f.watch(f.playerToken, 0, "a2")
	onA2.openWithAbilities("a1: a2:hotel", "a2")
	onA2.requireEntries(f, "a2's log at the opening", "a2", 0)
	dm := f.watch(f.dmToken, 0, "")

	for _, c := range []struct {
		cmd *vttv1.ClientCommand
		is  func(*vttv1.Envelope) bool
	}{
		{addReferenceCmd("a2", "r", "delta", "mike", ""),
			func(e *vttv1.Envelope) bool { return e.GetReferenceAdded().GetReferenceId() == "r" }},
		{changeReferenceCmd("a2", "r", "kilo", "lima"),
			func(e *vttv1.Envelope) bool { return e.GetReferenceChanged().GetPlace() == "kilo" }},
		{removeReferenceCmd("a2", "r"),
			func(e *vttv1.Envelope) bool { return e.GetReferenceRemoved().GetReferenceId() == "r" }},
	} {
		heldA2 := len(logOf(t, f, "a2"))
		changeAbility(t, dm, c.cmd)
		requireLastEntry(t, "after the change", f, "a2", heldA2, c.is)
		onA2.requireEntries(f, "a2's log after the change, with no set before it", "a2", heldA2)
		onA2.quietAll(300 * time.Millisecond)
		onA1.quietAll(100 * time.Millisecond)
	}
	changeAbility(t, dm, addReferenceCmd("a2", "r-golf", "golf", "november", ""))
	requireAbilities(t, "the seat on a2, after a reference to an ability", onA2.mustAny(), "a1: a2:golf,hotel")
	requireAbilities(t, "the seat on a1, after a reference to an ability", onA1.mustAny(), "a1: a2:golf,hotel")
}
