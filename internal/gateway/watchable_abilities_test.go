package gateway_test

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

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

// Keep a2's list out of byte order: the set must carry the sheet's order.
// VTT-731
func TestAPlayersSetCarriesTheAbilityIdsOfEachPartyMemberTheyControl(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", AbilityIds: []string{"heal", "dart"}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER},
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "pet", Name: "Pet", AbilityIds: []string{"bite"}}},
		&vttv1.ActorControlGranted{ActorId: "pet", ParticipantId: participantID(t, f, f.dmToken),
			Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY})
	appendEvents(t, f.campaign, &vttv1.AbilityGiven{ActorId: "a1", AbilityId: "slash"})

	lera := f.watch(f.playerToken, 0, "")
	lera.openWithAbilities("a1:slash a2:heal,dart", "a1")
}

// VTT-731
func TestTheSetOfASpectatorCarriesNoAbilityIds(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", AbilityIds: []string{"heal"},
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}})
	appendEvents(t, f.campaign, &vttv1.AbilityGiven{ActorId: "a1", AbilityId: "slash"})

	w := f.watch(f.spectatorToken, 0, "")
	if head := w.mustAny(); head.GetCatchUpHead() == nil {
		t.Fatalf("the spectator: the first frame is %v, want the catch-up head", head)
	}
	requireAbilities(t, "the spectator's opening set", w.mustAny(), "a1: a2:")
}

// Keep a1 naming an ability: the granted participant's set must carry the ids
// of the party member they control alone.
// VTT-731 VTT-893
func TestASpectatorGrantedAPartyMemberIsSentItsAbilityIds(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "c1", Name: "Corin", AbilityIds: []string{"ward"},
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}})
	appendEvents(t, f.campaign, &vttv1.AbilityGiven{ActorId: "a1", AbilityId: "slash"})

	w := f.watch(f.spectatorToken, 0, "")
	w.openWithAbilities("a1: c1:", "")
	appendEvents(t, f.campaign, &vttv1.ActorControlGranted{ActorId: "c1",
		ParticipantId: participantID(t, f, f.spectatorToken), Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	requireAbilities(t, "the seat, after the grant", w.mustAny(), "c1:ward")
	requireViewpoint(t, "after the grant's set", w.mustAny(), "c1")
	w.requireEntries(f, "c1's log from its first entry", "c1", 0)
	held := len(logOf(t, f, "c1"))
	appendEvents(t, f.campaign, &vttv1.AbilityGiven{ActorId: "c1", AbilityId: "dart"})
	requireAbilities(t, "the seat, after the give", w.mustAny(), "c1:ward,dart")
	w.requireEntries(f, "c1's log after the give", "c1", held)
	w.quietAll(300 * time.Millisecond)
}

// Keep a2 without a token: a1's log must be sent nothing of a2's change, so
// a1's seat is told by the set alone.
// VTT-731
func TestAChangeToAControlledPartyMemberSendsEachOfTheirSeatsANewSetBeforeItsEntry(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "a2", Name: "Quill", AbilityIds: []string{"heal"}}},
		&vttv1.ActorControlGranted{ActorId: "a2", ParticipantId: f.playerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER})
	onA1 := f.watch(f.playerToken, 0, "")
	onA1.openWithAbilities("a1: a2:heal", "a1")
	onA1.requireEntries(f, "a1's log at the opening", "a1", 0)
	onA2 := f.watch(f.playerToken, 0, "a2")
	onA2.openWithAbilities("a1: a2:heal", "a2")
	onA2.requireEntries(f, "a2's log at the opening", "a2", 0)

	for _, c := range []struct {
		change proto.Message
		want   string
		is     func(*vttv1.Envelope) bool
	}{
		{&vttv1.AbilityGiven{ActorId: "a2", AbilityId: "dart"}, "a1: a2:heal,dart",
			func(e *vttv1.Envelope) bool { return e.GetAbilityGiven().GetAbilityId() == "dart" }},
		{&vttv1.AbilityTaken{ActorId: "a2", AbilityId: "heal"}, "a1: a2:dart",
			func(e *vttv1.Envelope) bool { return e.GetAbilityTaken().GetAbilityId() == "heal" }},
	} {
		heldA1, heldA2 := len(logOf(t, f, "a1")), len(logOf(t, f, "a2"))
		appendEvents(t, f.campaign, c.change)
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

// VTT-731
func TestAGiveToAnotherPlayersPartyMemberSendsThisPlayerNoSet(t *testing.T) {
	f := newGWFixture(t)
	appendEvents(t, f.campaign, partyMemberOf("p2", participantID(t, f, f.otherPlayerToken))...)
	lera := f.watch(f.playerToken, 0, "")
	lera.openWithAbilities("a1:", "a1")
	lera.requireEntries(f, "a1's log at the opening", "a1", 0)
	ivo := f.watch(f.otherPlayerToken, 0, "")
	ivo.openWithAbilities("p2:", "p2")
	ivo.requireEntries(f, "p2's log at the opening", "p2", 0)

	held := len(logOf(t, f, "a1"))
	appendEvents(t, f.campaign, &vttv1.AbilityGiven{ActorId: "p2", AbilityId: "dart"})
	requireAbilities(t, "Ivo's seat, after the give", ivo.mustAny(), "p2:dart")
	appendEvents(t, f.campaign, &vttv1.NarrationAdded{Text: "the give changed nothing Lera controls"})
	lera.requireEntries(f, "a1's log after the give and a narration", "a1", held)
	lera.quietAll(300 * time.Millisecond)
}
