package harness_test

// soak_test.go is task-5-brief.md's ADR-009 Step 1: a fake-Conn-driven
// generator determinism test (same seed twice -> byte-identical dispatched
// command sequence), a mix-ratio sanity test (1000 draws land close to the
// brief's pinned percentages), a denied-attempt bookkeeping test, and a
// players-only-move-own invariant test. All four drive RunSoak through its
// real, exported entry point (never an internal function) against a
// self-contained fake "world" — a small, independently re-implemented
// authz table + engine.State fold, the same "deliberately re-documents the
// gateway's wire protocol" shape client_test.go's fake wire server already
// established (this package may not import internal/gateway, even in test
// files — client.go's package comment; internal/engine IS an allowed
// dependency per .go-arch-lint.yml's harness component, so the fake world
// reuses engine.NewState/engine.Apply directly rather than hand-rolling its
// own state derivation).

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/harness"
)

// --- the fake world: a general-purpose, stateful authz+fold simulator ------

// soakCommandRoles is THIS FILE's own independent copy of
// internal/gateway/authz.go's commandRoles table (same values) — duplicated
// deliberately, not imported (harness test files may not depend on
// internal/gateway).
var soakCommandRoles = map[string]map[string]bool{
	"move_token": {"dm": true, "agent": true, "player": true},
	// load_map replaced create_scene in the generator's first mix band on
	// 2026-09-02 (soak.go's pickBucket says why). Same role set: it was
	// dm/agent then and it is dm/agent now (internal/gateway/authz.go).
	"load_map":  {"dm": true, "agent": true},
	"add_actor": {"dm": true, "agent": true},
	"add_team":  {"dm": true, "agent": true},
	// The soak's addActor lifecycle is TWO commands as of 2026-08-24: create
	// the actor, then grant it. Without this row the grant lands in the
	// unknown-command arm below and comes back denied, which would fail the
	// run on its own setup rather than on anything it set out to test.
	"grant_actor_control": {"dm": true, "agent": true},
	"place_token":         {"dm": true, "agent": true},
	"start_session":       {"dm": true, "agent": true},
	"end_session":         {"dm": true, "agent": true},
}

func soakCommandKind(cmd *vttv1.ClientCommand) string {
	switch cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_MoveToken:
		return "move_token"
	case *vttv1.ClientCommand_LoadMap:
		return "load_map"
	case *vttv1.ClientCommand_AddActor:
		return "add_actor"
	case *vttv1.ClientCommand_AddTeam:
		return "add_team"
	case *vttv1.ClientCommand_GrantActorControl:
		return "grant_actor_control"
	case *vttv1.ClientCommand_PlaceToken:
		return "place_token"
	case *vttv1.ClientCommand_StartSession:
		return "start_session"
	case *vttv1.ClientCommand_EndSession:
		return "end_session"
	default:
		return ""
	}
}

// soakWorld is a general-purpose (not single-scripted-sequence, unlike
// engine_test.go's fakeConn.send scripts) fake gateway: it accepts any
// number of commands from any of the four soak participants, decides
// ok/denied via soakCommandRoles + a player-ownership check mirroring
// gateway/authz.go's authorizeTokenOwnership, and folds accepted commands
// into its own engine.State directly via engine.Apply (toEnvelope converts
// the command first) — the same fold any real server-side apply performs.
type soakWorld struct {
	mu      sync.Mutex
	st      *engine.State
	history []*vttv1.Envelope
	seq     int64
	roles   map[string]string // participant name -> role
	ids     map[string]string // participant name -> id
	conns   []*fakeConn       // every currently-live connection (broadcast targets)
	// dials counts calls to dial, so a test can single out the checkpoint's
	// throwaway fresh-catch-up connection: every dial uses after=0, so the
	// cursor alone cannot distinguish it from a participant's.
	dials int
	// overflowFreshCatchUpAfter, when > 0, makes a fresh-catch-up dial deliver
	// that many envelopes and then die with ErrEventsOverflow, exactly as a
	// real client does when its 256-envelope buffer fills. Consumed on use, so
	// the resume that follows succeeds.
	//
	// overflowAfterDial gates WHICH dial it fires on, and is not optional.
	// Every dial uses after=0 and the checkpoint re-dials the OBSERVER, which
	// is also a participant (soakObserverName == soakDM), so neither the
	// cursor nor the name distinguishes the checkpoint's throwaway connection
	// from the participants dialed at start. Only the ordinal does. Getting
	// this wrong produces a test that fires the overflow on a participant,
	// passes with the resume disabled, and proves nothing — which is exactly
	// what the first version of this did.
	overflowAfterDial         int
	overflowFreshCatchUpAfter int
	dispatchLog               []string // protojson of every command received, in dispatch order
	// dispatchIssuers is the participant that sent each dispatchLog entry, at
	// the same index. The command JSON alone does not say who issued it (only
	// addActor happens to embed a participant id), so without this the
	// generator's issuer choices are unobservable to any test.
	dispatchIssuers []string

	// leakOnDenial, when set, is consulted on every denied command with that
	// denial's 0-based ordinal. Returning true makes the fake broadcast an
	// envelope it never persisted — the exact server bug RunSoak's denial
	// bookkeeping exists to catch.
	leakOnDenial func(ordinal int) bool
	denials      int
	leaked       int
	// leakOnlyTo, when set, delivers a leak to that participant alone.
	leakOnlyTo  string
	leakTargets map[*vttv1.Envelope]string
	// skipFor withholds one sequence from one participant's connections.
	skipFor map[string]int64

	// slowBroadcast, when > 0, delivers ACCEPTED broadcasts from a goroutine
	// after that delay instead of inline — modelling a server whose fan-out
	// lands after the command result does. Under synctest the delay is free
	// but still orders delivery after SendCommand returns.
	slowBroadcast time.Duration
	bcWG          sync.WaitGroup

	// pendingBroadcast/nextBroadcastOrdinal are the reorder buffer
	// deliverInOrder uses to guarantee slowBroadcast still delivers in
	// FIFO-of-delivery order. Once 2026-08-31-retraction-leaves
	// Task 4 of docs/superpowers/plans/2026-08-31-retraction-leaves.md
	// (commit 92f1284) removed RunSoak's per-action wait on the agent's own
	// history — a wait that, per soak.go's former per-iteration comment,
	// existed only to make planRetraction's eligibility snapshot
	// deterministic, and nothing else read it — nothing paces the main loop
	// against a slow fan-out anymore: several commands can now be accepted
	// within the SAME virtual instant, so their independent slowBroadcast
	// goroutines' timers can TIE, and nothing then guarantees they wake (and
	// win w.mu) in the order they were scheduled. A real gateway never has
	// this problem — one store append log, one ordered broadcaster — so the
	// fix belongs here, in the fake's own delay simulation, not in
	// production code.
	//
	// Keyed by a PRIVATE ordinal (nextDeliveryOrdinal), assigned only at the
	// moment deliverEnvelope actually enqueues something for delayed
	// delivery — NOT by env.Sequence, and this distinction is load-bearing
	// (fix round 1, I3): w.seq is ALSO incremented by toEnvelope's own
	// w.seq++ inside handle() even when the subsequent engine.Apply then
	// rejects the envelope, and handle returns before broadcasting anything
	// at all — that sequence number is consumed and never delivered by
	// ANY path. (Pre-fix, maybeLeak's own w.seq++ was a second such path,
	// broadcasting inline rather than through this buffer; fix round 1
	// routed it through deliverEnvelope instead — see maybeLeak's own
	// comment — so today it is not an example of a hole, it is the reason
	// the buffer had to stop assuming env.Sequence was ever safe to key on
	// in the first place.) Keying by env.Sequence made the buffer wait
	// forever for a "next" sequence number some OTHER code path had already
	// consumed and would never deliver — reproduced by combining
	// w.slowBroadcast with w.leakOnDenial, `bcWG.Wait()` deadlocking every
	// time. An ordinal assigned only when deliverEnvelope actually enqueues
	// is dense by construction: every ordinal handed out is delivered
	// exactly once, so nextBroadcastOrdinal can never wait on a hole.
	pendingBroadcast     map[int64]*vttv1.Envelope
	nextBroadcastOrdinal int64
	nextDeliveryOrdinal  int64

	// denyEverything makes the fake reject every command, so a run reaches
	// its final checkpoint having accepted nothing and lastAcceptedSeq stays
	// 0 — the one state that distinguishes runSoakCheckpoint's
	// `waitForSeq > 0` guard from `>= 0`.
	denyEverything bool

	logs *soakLogs
}

func newSoakWorld(ids map[string]string) *soakWorld {
	return &soakWorld{
		st: engine.NewState(),
		roles: map[string]string{
			"dm": "dm", "Anna": "player", "Lisa": "player", "agent": "agent",
		},
		ids: ids,
		// nextBroadcastOrdinal/nextDeliveryOrdinal start at their zero value
		// deliberately: ordinals are assigned independently of w.seq (see the
		// pendingBroadcast field comment), so there is no campaign-freshness
		// assumption to state here — unlike w.seq itself, which
		// TestRunSoakErrorsOnPreExistingCatchUpEvents already sets to a
		// nonzero value before a run.
		pendingBroadcast: map[int64]*vttv1.Envelope{},
		leakTargets:      map[*vttv1.Envelope]string{},
	}
}

// dial implements harness.Dialer: preloads catch-up (every envelope with
// Sequence > after, or a player's log when logs is set) into a fresh fakeConn,
// registers it as a broadcast target, and wires its send to handle. A
// generously-sized channel avoids the fake ever blocking mid-catch-up.
func (w *soakWorld) dial(name string, after int64, log string) (harness.Conn, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, known := w.roles[name]; !known {
		return nil, fmt.Errorf("soakWorld: unknown participant %q", name)
	}
	w.dials++
	c := newFakeConn(name)
	c.events = make(chan harness.Delivery, 8192)
	if w.logs != nil && w.logs.dial(w, c, name, after, log) {
		c.send = func(cmd *vttv1.ClientCommand) (*vttv1.CommandResult, error) { return w.handle(name, cmd), nil }
		w.conns = append(w.conns, c)
		return c, nil
	}
	// Scripted overflow: deliver a prefix, then end the way a real client ends
	// when deliverEvent finds its buffer full. Consumed on use so the resume
	// dial behaves normally.
	cut := 0
	if w.overflowFreshCatchUpAfter > 0 && w.dials > w.overflowAfterDial {
		cut = w.overflowFreshCatchUpAfter
		w.overflowFreshCatchUpAfter = 0
	}
	delivered := 0
	for _, env := range w.history {
		if cut > 0 && delivered >= cut {
			c.closeErr = harness.ErrEventsOverflow
			close(c.events)
			c.closed = true
			w.conns = append(w.conns, c)
			return c, nil
		}
		if env.Sequence > after {
			delivered++
			// Non-blocking for the same reason trySend is: this send happens
			// under w.mu, and blocking on a full buffer while holding a mutex
			// stalls a synctest bubble with no diagnostic -- it just hangs to
			// the test timeout. The 8192 cap is ~8x the largest committed
			// soak, so overflow means a fixture grew past its headroom.
			select {
			case c.events <- harness.Delivery{Envelope: env}:
			default:
				panic(fmt.Sprintf("soakWorld: catch-up preload for %q exceeded the %d-envelope "+
					"buffer at sequence %d; raise it rather than letting this block",
					name, cap(c.events), env.Sequence))
			}
		}
	}
	c.send = func(cmd *vttv1.ClientCommand) (*vttv1.CommandResult, error) {
		return w.handle(name, cmd), nil
	}
	w.conns = append(w.conns, c)
	return c, nil
}

// handle is the fake's ENTIRE server-side logic: log the dispatched
// command, authorize it (denying with a "gateway: not authorized" message,
// matching internal/gateway/authz.go's ErrUnauthorized text — RunSoak's own
// deniedAttempt bucket checks for exactly that substring), then fold it.
func (w *soakWorld) handle(name string, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	raw, err := protojson.Marshal(cmd)
	if err != nil {
		return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: false, Error: "soakWorld: marshal: " + err.Error()}
	}
	w.dispatchLog = append(w.dispatchLog, string(raw))
	w.dispatchIssuers = append(w.dispatchIssuers, name)

	if w.denyEverything {
		return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: false,
			Error: "gateway: not authorized: fixture denies everything"}
	}

	role := w.roles[name]
	kind := soakCommandKind(cmd)
	allowed, known := soakCommandRoles[kind]
	if !known || !allowed[role] {
		w.maybeLeak()
		return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: false,
			Error: fmt.Sprintf("gateway: not authorized: role %q may not issue %q", role, kind)}
	}
	if kind == "move_token" && role == "player" {
		if errMsg := w.checkOwnership(name, cmd.GetMoveToken()); errMsg != "" {
			w.maybeLeak()
			return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: false, Error: errMsg}
		}
	}

	env := w.toEnvelope(name, cmd)
	if err := engine.Apply(w.st, env); err != nil {
		return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: false, Error: "soakWorld: apply: " + err.Error()}
	}
	w.history = append(w.history, env)
	w.deliverEnvelope(env)
	return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: true, Sequence: env.Sequence}
}

// checkOwnership mirrors gateway/authz.go's authorizeTokenOwnership: the
// token must exist, its actor must exist, and that actor's controller_id
// must equal the issuing participant's own id — returning "" means
// authorized.
func (w *soakWorld) checkOwnership(name string, req *vttv1.MoveTokenRequest) string {
	tok, ok := w.st.Tokens[req.GetTokenId()]
	if !ok {
		return fmt.Sprintf("gateway: not authorized: unknown token %q", req.GetTokenId())
	}
	actor := w.st.Actors[tok.ActorID]
	myID := w.ids[name]
	if actor.GetControllerId() == "" || actor.GetControllerId() != myID {
		return fmt.Sprintf("gateway: not authorized: token %q is not controlled by participant %q", req.GetTokenId(), myID)
	}
	return ""
}

func (w *soakWorld) toEnvelope(name string, cmd *vttv1.ClientCommand) *vttv1.Envelope {
	w.seq++
	env := &vttv1.Envelope{
		EventId: fmt.Sprintf("ev-%d", w.seq), Sequence: w.seq,
		ParticipantId: w.ids[name], ActorRole: w.roles[name],
	}
	switch c := cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_MoveToken:
		env.Payload = &vttv1.Envelope_TokenMoved{TokenMoved: &vttv1.TokenMoved{
			TokenId: c.MoveToken.GetTokenId(), SceneId: w.st.Tokens[c.MoveToken.GetTokenId()].SceneID,
			To: c.MoveToken.GetTo(),
		}}
	case *vttv1.ClientCommand_LoadMap:
		// The real server reads the map off disk and compiles it
		// (internal/gateway's handleLoadMap -> mapdef.Compile); the scene it
		// creates takes the MAP's own id, which is the one fact this fake has
		// to reproduce for the generator's model to stay in step.
		//
		// NO TILES, exactly as the create_scene arm this replaced carried
		// none: nothing this fake decides — role, token ownership, the fold it
		// runs — ever consults terrain, and a real batch's 900 TileRefs per
		// load would be carried through every history snapshot and every
		// state comparison for no signal at all. The pool's maps are all floor
		// (cmd/vtt's installSoakMaps), so there is no terrain here to model.
		env.Payload = &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: c.LoadMap.GetMapId(), Name: c.LoadMap.GetMapId(),
			GridWidth: harness.SoakMapGridSize, GridHeight: harness.SoakMapGridSize,
		}}
	case *vttv1.ClientCommand_AddActor:
		env.Payload = &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: c.AddActor.GetActor()}}
	case *vttv1.ClientCommand_AddTeam:
		env.Payload = &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: c.AddTeam.GetTeamId(), Name: c.AddTeam.GetName()}}
	case *vttv1.ClientCommand_GrantActorControl:
		// KIND CARRIED THROUGH, not dropped: the real gateway refuses a grant
		// that states none, so a fake that silently discarded it would let the
		// generator ship the one shape the server will not take.
		env.Payload = &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId:       c.GrantActorControl.GetActorId(),
			ParticipantId: c.GrantActorControl.GetParticipantId(),
			Kind:          c.GrantActorControl.GetKind(),
		}}
	case *vttv1.ClientCommand_PlaceToken:
		env.Payload = &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: c.PlaceToken.GetTokenId(), SceneId: c.PlaceToken.GetSceneId(),
			ActorId: c.PlaceToken.GetActorId(), Position: c.PlaceToken.GetPosition(),
		}}
	case *vttv1.ClientCommand_StartSession:
		env.SessionId = fmt.Sprintf("sess-%d", w.seq)
		env.Payload = &vttv1.Envelope_SessionStarted{SessionStarted: &vttv1.SessionStarted{Name: c.StartSession.GetName()}}
	case *vttv1.ClientCommand_EndSession:
		env.Payload = &vttv1.Envelope_SessionEnded{SessionEnded: &vttv1.SessionEnded{}}
	}
	return env
}

// maybeLeak consults leakOnDenial with this denial's 0-based ordinal and, if
// it says so, delivers an envelope the fake never persisted — the exact
// server bug RunSoak's denial bookkeeping exists to catch. Called from BOTH
// denial paths (role and token ownership); the generator reaches the ownership
// one far more often. Caller holds w.mu.
func (w *soakWorld) maybeLeak() {
	if w.leakOnDenial == nil {
		return
	}
	ordinal := w.denials
	w.denials++
	if !w.leakOnDenial(ordinal) {
		return
	}
	w.leaked++
	// Model the bug faithfully: the server PERSISTS an event for the denied
	// command and broadcasts it. So it takes a real sequence (and the next
	// accepted event therefore lands above it, which is what makes the
	// ordering proof able to see it) and must fold cleanly — an envelope the
	// fold rejects would fail the run for the wrong reason.
	w.seq++
	env := &vttv1.Envelope{
		EventId: fmt.Sprintf("leaked-%d", ordinal), Sequence: w.seq,
		Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{
			Text: "leaked", AnchorFromSeq: w.seq - 1, AnchorToSeq: w.seq - 1}},
	}
	if err := engine.Apply(w.st, env); err != nil {
		panic("soakWorld: leaked envelope must fold: " + err.Error())
	}
	w.history = append(w.history, env)
	// deliverEnvelope, not a direct w.broadcast(env) (fix round 1, I3's
	// secondary defect): a bare broadcast here jumped the queue ahead of
	// whatever slowBroadcast still had buffered, delivering a leak BEFORE
	// envelopes accepted earlier than it — exactly the ordering inversion
	// deliverInOrder exists to remove. Routing it through the same gate
	// keeps every envelope this fake ever hands to a participant, leaked or
	// legitimate, on one consistent delivery order.
	if w.leakOnlyTo != "" {
		w.leakTargets[env] = w.leakOnlyTo
	}
	w.deliverEnvelope(env)

	// Give the per-participant drain goroutines time to consume it before the
	// NEXT action is planned. This is what makes the defect deterministic
	// rather than a race: once the leak is already in histories, a snapshot
	// taken by a LATER denial counts it as pre-existing, so settling against
	// that later snapshot cannot see it. Without this pause the test passes
	// against the buggy code roughly whenever the drain happens to be slow,
	// which would make it worthless as a regression pin.
	//
	// w.mu is released for this sleep and re-acquired after (caller's defer
	// still balances correctly — Unlock/Lock is not goroutine-owned). Fix
	// round 1, I3: with w.slowBroadcast active, deliverEnvelope just spawned
	// a goroutine that will want w.mu itself once its delay elapses
	// (deliverInOrder); testing/synctest does not treat a goroutine blocked
	// on sync.Mutex.Lock as durable, only this sleep, so holding the lock
	// across it stalls the WHOLE bubble forever — the sleep can only
	// complete once every goroutine is durably blocked, and that goroutine
	// can never reach durably-blocked while wanting a lock this one is
	// sitting on.
	//
	// Releasing it here is safe (fix round 2 — the previous version of this
	// paragraph argued liveness, not safety, and its safety half was false
	// for exactly the configuration above: the drain goroutines DO reach
	// w.mu, via deliverInOrder, once slowBroadcast is active): RunSoak
	// dispatches SERIALLY, one conn.SendCommand per loop iteration, so no
	// second handle() call can interleave during this window, and the
	// per-participant drain goroutines soakHistories.start launches touch
	// only h.mu, never w.mu. Neither maybeLeak nor the rest of handle reads
	// pendingBroadcast, the ordinal counters, or any other shared state
	// after this sleep — handle builds its CommandResult from locals — so
	// there is nothing left for the lock to protect once w.history and the
	// delivery enqueue above are already done.
	w.mu.Unlock()
	time.Sleep(100 * time.Millisecond)
	w.mu.Lock()
}

func (w *soakWorld) broadcast(env *vttv1.Envelope) {
	for _, c := range w.conns {
		if to, ok := w.leakTargets[env]; ok && c.name != to {
			continue
		}
		if seq, ok := w.skipFor[c.name]; ok && seq == env.Sequence {
			continue
		}
		if w.logs != nil && w.logs.deliver(c, env) {
			continue
		}
		// trySend, not a bare channel send: conns keeps every connection ever
		// dialled, including the checkpoint's throwaway one after it closes.
		c.trySend(env)
	}
}

// deliverEnvelope is the single entry point EVERY envelope this fake ever
// hands to a participant goes through, whichever of handle's accepted path
// or maybeLeak's leaked path produced it — the two origins never race each
// other out of order because neither ever calls broadcast directly. With
// slowBroadcast unset it broadcasts inline, exactly as this fake always has.
// With it set, it assigns env a fresh delivery ordinal and hands it to a
// goroutine that waits out the delay before landing in deliverInOrder's
// reorder buffer. Caller holds w.mu.
func (w *soakWorld) deliverEnvelope(env *vttv1.Envelope) {
	if w.slowBroadcast <= 0 {
		w.broadcast(env)
		return
	}
	w.bcWG.Add(1)
	ordinal := w.nextDeliveryOrdinal
	w.nextDeliveryOrdinal++
	go func() {
		time.Sleep(w.slowBroadcast)
		w.deliverInOrder(ordinal, env)
	}()
}

// deliverInOrder is deliverEnvelope's delayed goroutines' landing spot,
// instead of calling broadcast directly: it buffers env under its assigned
// ordinal until every earlier ordinal has already been flushed, then
// broadcasts env and any consecutive run now ready behind it.
// nextBroadcastOrdinal/ordinal are dense by construction — see the
// pendingBroadcast field comment for why this is keyed by a private ordinal
// rather than env.Sequence — so "every earlier ordinal" is exactly
// nextBroadcastOrdinal's own count, not a gap-tolerant search.
//
// Without this, two delayed deliveries whose timers tie (reachable now that
// nothing paces RunSoak's main loop against a slow fan-out — see the struct
// field comment) can flush in EITHER order: a later envelope's broadcast can
// reach a participant before an earlier one's. A client folding that stream
// then sees, say, a TokenPlaced before its scene exists, and harness.Fold
// correctly refuses it as corrupt — which is how this defect first surfaced,
// as a checkpoint's Fold error rather than as a visibly wrong ordering.
func (w *soakWorld) deliverInOrder(ordinal int64, env *vttv1.Envelope) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pendingBroadcast[ordinal] = env
	for {
		next, ok := w.pendingBroadcast[w.nextBroadcastOrdinal]
		if !ok {
			return
		}
		delete(w.pendingBroadcast, w.nextBroadcastOrdinal)
		w.broadcast(next)
		w.nextBroadcastOrdinal++
		w.bcWG.Done()
	}
}

// --- fixed test ids ----------------------------------------------------------

func soakTestIDs() map[string]string {
	return map[string]string{"Anna": "id-Anna", "Lisa": "id-Lisa"}
}

// --- Step 1: generator determinism -------------------------------------------

// TestRunSoakGeneratorDeterministicForSameSeed is task-5-brief.md's "same
// seed twice -> byte-identical command sequence": two INDEPENDENT worlds,
// same seed, same ids — every dispatched command (protojson bytes,
// including the deterministically-assigned request_id) must match exactly,
// in order, across both runs.
func TestRunSoakGeneratorDeterministicForSameSeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 250
		ids := soakTestIDs()

		w1 := newSoakWorld(ids)
		rep1, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 7, Events: events, CheckEvery: events + 1, IDs: ids}, w1.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak (run 1): %v", err)
		}

		w2 := newSoakWorld(ids)
		rep2, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 7, Events: events, CheckEvery: events + 1, IDs: ids}, w2.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak (run 2): %v", err)
		}

		if !rep1.Pass {
			t.Fatalf("run 1: Report.Pass = false, want true: %+v", rep1)
		}
		if !rep2.Pass {
			t.Fatalf("run 2: Report.Pass = false, want true: %+v", rep2)
		}

		if len(w1.dispatchLog) != len(w2.dispatchLog) {
			t.Fatalf("dispatched command count differs: run1=%d run2=%d", len(w1.dispatchLog), len(w2.dispatchLog))
		}
		if len(w1.dispatchLog) != events {
			t.Fatalf("dispatched command count = %d, want %d (one per action)", len(w1.dispatchLog), events)
		}
		for i := range w1.dispatchLog {
			if w1.dispatchLog[i] != w2.dispatchLog[i] {
				t.Fatalf("command %d differs between same-seed runs:\n run1: %s\n run2: %s", i, w1.dispatchLog[i], w2.dispatchLog[i])
			}
		}
	})
}

// TestRunSoakGeneratorDiffersForDifferentSeed is the determinism test's
// converse — proves the byte-identical result above isn't a trivial
// "always identical" degenerate generator: a different seed must diverge
// somewhere in the dispatched sequence.
func TestRunSoakGeneratorDiffersForDifferentSeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 250
		ids := soakTestIDs()

		w1 := newSoakWorld(ids)
		if _, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 1, Events: events, CheckEvery: events + 1, IDs: ids}, w1.dial, io.Discard); err != nil {
			t.Fatalf("RunSoak (seed 1): %v", err)
		}
		w2 := newSoakWorld(ids)
		if _, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 2, Events: events, CheckEvery: events + 1, IDs: ids}, w2.dial, io.Discard); err != nil {
			t.Fatalf("RunSoak (seed 2): %v", err)
		}

		identical := len(w1.dispatchLog) == len(w2.dispatchLog)
		if identical {
			for i := range w1.dispatchLog {
				if w1.dispatchLog[i] != w2.dispatchLog[i] {
					identical = false
					break
				}
			}
		}
		if identical {
			t.Fatal("seed=1 and seed=2 produced byte-identical dispatched sequences — the generator isn't actually seeded")
		}
	})
}

// --- Step 1: mix-ratio sanity -------------------------------------------------

// TestRunSoakActionMixRatioSanity is task-5-brief.md's "mix-ratio sanity
// over 1000 draws", with retraction's freed 10% folded into move-own
// (Task 4 of docs/superpowers/plans/2026-08-31-retraction-leaves.md,
// pickBucket's own doc
// comment carries the ruling): Report.Counts, expressed as a fraction of
// Events, must land close to the pinned percentages (load map 5%, add
// actor 10%, place 15%, move-own 60%, session churn 5%, deliberate
// authz-denied 5%). The first band was CREATE SCENE until 2026-09-02, when
// create_scene left the platform and load_map took the band unchanged —
// pickBucket's own doc carries that history. Tolerance is generous (±5
// points) — this is a sanity check on the mix, not a statistical test of the
// RNG.
func TestRunSoakActionMixRatioSanity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 1000
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 42, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: counts=%+v", rep.Counts)
		}

		// THE POOL MUST NOT HAVE RUN DRY, or the loadMap fraction below is a
		// truncation rather than a ratio and the assertion means nothing. The
		// band is 5% of 1000 draws, well inside soak.go's soakMapPoolSize —
		// this is what makes shrinking that constant red HERE instead of
		// quietly moving the share it measures into addActor.
		if pool := len(harness.SoakMapIDs()); rep.Counts["loadMap"] >= pool {
			t.Fatalf("Counts[loadMap] = %d with a pool of %d: the pool ran dry, so the "+
				"ratios below measure a truncation and not the mix", rep.Counts["loadMap"], pool)
		}

		want := map[string]float64{
			"loadMap":       0.05,
			"addActor":      0.10,
			"placeToken":    0.15,
			"moveOwn":       0.60,
			"sessionChurn":  0.05,
			"deniedAttempt": 0.05,
		}
		const tolerance = 0.05
		for kind, wantFrac := range want {
			got := float64(rep.Counts[kind]) / float64(events)
			if diff := got - wantFrac; diff < -tolerance || diff > tolerance {
				t.Errorf("action %q: got fraction %.3f (%d/%d), want ~%.3f ± %.2f: counts=%+v",
					kind, got, rep.Counts[kind], events, wantFrac, tolerance, rep.Counts)
			}
		}

		sum := 0
		for _, n := range rep.Counts {
			sum += n
		}
		if sum != events {
			t.Fatalf("sum of Counts = %d, want %d (every action must land in exactly one bucket): counts=%+v", sum, events, rep.Counts)
		}
	})
}

// TestRunSoakLoadsMapsFromTheInstalledPool pins what replaced create_scene in
// the generator's first mix band (soak.go's pickBucket, 2026-09-02): a scene
// arrives by LOADING a map the campaign already holds, and it names one of the
// ids cmd/vtt installed. Three claims, because the weak version of this test —
// "Counts[loadMap] > 0" alone — would pass on a generator that issued a
// load_map for a map nobody installed, which is the mistake this pool exists
// to prevent:
//
//  1. the band fires at all;
//  2. every map id it names comes from SoakMapIDs(), and each is drawn AT MOST
//     ONCE, because a second load of the same id is a duplicate scene the fold
//     refuses (internal/engine's SceneCreated arm) and would come back denied
//     outside the deliberate deniedAttempt bucket;
//  3. the run passes, which is where claim 2's consequence would actually
//     show up.
func TestRunSoakLoadsMapsFromTheInstalledPool(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 500
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 9, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: counts=%+v", rep.Counts)
		}
		if rep.Counts["loadMap"] == 0 {
			t.Fatalf("no load_map was ever issued in %d events: counts=%+v", events, rep.Counts)
		}

		installed := map[string]bool{}
		for _, id := range harness.SoakMapIDs() {
			installed[id] = true
		}
		seen := map[string]bool{}
		loaded := 0
		for _, line := range w.dispatchLog {
			var cmd vttv1.ClientCommand
			if err := protojson.Unmarshal([]byte(line), &cmd); err != nil {
				t.Fatalf("decode dispatched command: %v", err)
			}
			lm := cmd.GetLoadMap()
			if lm == nil {
				continue
			}
			loaded++
			if !installed[lm.GetMapId()] {
				t.Fatalf("load_map named %q, which is not in the installed pool", lm.GetMapId())
			}
			if seen[lm.GetMapId()] {
				t.Fatalf("map %q was loaded twice; a scene id can only be created once", lm.GetMapId())
			}
			seen[lm.GetMapId()] = true
		}
		if loaded != rep.Counts["loadMap"] {
			t.Fatalf("dispatched %d load_map commands, Counts says %d", loaded, rep.Counts["loadMap"])
		}
	})
}

// TestRunSoakSpendsTheMapBandOnActorsOnceThePoolIsSpent pins planStep's
// load-map fall-through — the branch that runs when the pool has no map left.
//
// A map can be loaded exactly ONCE: its id becomes the scene's id and
// engine.Apply refuses a duplicate, so planLoadMap takes from the front of
// mapPool and never puts anything back. Past soakMapPoolSize draws of the 5%
// band the model therefore has nothing to load, and the band spends the rest
// of the run on addActor exactly as placeToken/moveOwn/deniedAttempt do when
// their own preconditions fail.
//
// THE TWO RUNS THAT ALREADY MEASURE THIS GENERATOR CANNOT REACH IT.
// TestRunSoakActionMixRatioSanity issues 1000 actions and cmd/vtt's pinned
// keystone 500, against a pool whose 5% band needs roughly 20x its size to
// exhaust — and line coverage says nothing, because canLoadMap() IS called on
// every one of those draws and only ever answers true. internal/harness is
// also outside check:mutation, so no gate reaches this branch either.
//
// The events count is DERIVED from the pool rather than pinned, so that
// changing soakMapPoolSize moves this test with it instead of leaving it
// grazing an edge it no longer reaches.
//
// The assertions are invariants, not counts:
//
//  1. Counts[loadMap] equals the pool exactly — never more. More would mean a
//     map was drawn twice, which is the failure this branch exists to prevent.
//  2. The run still PASSES, and Denied still equals Counts[deniedAttempt].
//     That is where a re-load would actually surface: engine.Apply refuses the
//     duplicate scene id, RunSoak counts it as a denial outside the deliberate
//     bucket, and the soak's own invariant breaks.
//
// THE TWO HALVES OF 2 ARE NOT INDEPENDENT, and calling them two assertions
// would overstate what this test detects. RunSoak increments rep.Denied in
// exactly two places: the deliberate wantDenied arm, which increments
// Counts[deniedAttempt] on the line above it, and the unexpected-denial arm,
// which sets rep.Pass = false beside it. So Denied != Counts[deniedAttempt]
// implies Pass == false, always — the Denied comparison buys a far better
// failure message and no detection power the Pass check lacks. Only 1 and the
// Pass half are separately reachable; a fault injection that violates one half
// of 2 violates both.
func TestRunSoakSpendsTheMapBandOnActorsOnceThePoolIsSpent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := len(harness.SoakMapIDs())
		// 30x the pool against a 5% band: the pool is spent around 20x, so
		// the fall-through runs for hundreds of draws rather than being
		// grazed in the final few.
		events := pool * 30
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 11, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if rep.Counts["loadMap"] != pool {
			t.Fatalf("Counts[loadMap] = %d over %d events, want exactly the pool size %d: "+
				"fewer means this run never exhausted the pool and proves nothing about the "+
				"fall-through; more means a map was loaded twice: counts=%+v",
				rep.Counts["loadMap"], events, pool, rep.Counts)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: counts=%+v", rep.Counts)
		}
		if rep.Denied != rep.Counts["deniedAttempt"] {
			t.Fatalf("Denied = %d, Counts[deniedAttempt] = %d, want equal: the spent map band "+
				"must degrade into addActor, never into a denial nothing asked for",
				rep.Denied, rep.Counts["deniedAttempt"])
		}
	})
}

// --- Step 1: denied-attempt bookkeeping --------------------------------------

// TestRunSoakDeniedAttemptBookkeeping is task-5-brief.md's "denied-attempt
// bookkeeping": Report.Denied must equal Counts["deniedAttempt"] exactly —
// nothing outside the deliberate 5% bucket should ever come back denied —
// and that bucket must actually have fired at least once for the run to
// prove anything.
func TestRunSoakDeniedAttemptBookkeeping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 500
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 3, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: %+v", rep)
		}
		if rep.Counts["deniedAttempt"] == 0 {
			t.Fatal("Counts[deniedAttempt] = 0 — this run proves nothing about the deliberate authz-denied bucket")
		}
		if rep.Denied != rep.Counts["deniedAttempt"] {
			t.Fatalf("Denied = %d, Counts[deniedAttempt] = %d, want equal (nothing outside the deliberate bucket should ever be denied)",
				rep.Denied, rep.Counts["deniedAttempt"])
		}
		if rep.Accepted+rep.Denied != events {
			t.Fatalf("Accepted(%d) + Denied(%d) != Events(%d)", rep.Accepted, rep.Denied, events)
		}
	})
}

// --- Step 1: players-only-move-own invariant ---------------------------------

// TestRunSoakPlayersOnlyMoveOwnTokens is task-5-brief.md's "players-only-
// move-own invariant": every ACCEPTED TokenMoved event issued by a player
// (identified by ParticipantId — the fake world stamps the issuer's real id
// the same way gateway/convert.go's ToEvent does) must move a token whose
// actor is controlled by that SAME player — reconstructed here directly
// from the fake world's own final state and full history, independent of
// RunSoak's internal model bookkeeping.
func TestRunSoakPlayersOnlyMoveOwnTokens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 500
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 11, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: %+v", rep)
		}

		playerByID := map[string]string{}
		for name, id := range ids {
			playerByID[id] = name
		}

		checked := 0
		for _, env := range w.history {
			tm, ok := env.Payload.(*vttv1.Envelope_TokenMoved)
			if !ok {
				continue
			}
			playerName, isPlayer := playerByID[env.ParticipantId]
			if !isPlayer {
				continue // dm/agent-issued move — no ownership restriction
			}
			tok, ok := w.st.Tokens[tm.TokenMoved.GetTokenId()]
			if !ok {
				t.Fatalf("sequence %d: moved token %q no longer exists in final state", env.Sequence, tm.TokenMoved.GetTokenId())
			}
			actor := w.st.Actors[tok.ActorID]
			if actor.GetControllerId() != env.ParticipantId {
				t.Fatalf("sequence %d: %s moved token %q (actor %q, controller %q) — not their own token",
					env.Sequence, playerName, tm.TokenMoved.GetTokenId(), tok.ActorID, actor.GetControllerId())
			}
			checked++
		}
		if checked == 0 {
			t.Fatal("no player-issued TokenMoved events observed — this run proves nothing about the invariant")
		}
	})
}

// --- checkpoint mechanics (fake-world smoke) ---------------------------------

// TestRunSoakCheckpointsRunPeriodicallyAndAtEnd proves RunSoak actually
// invokes the checkpoint fold-equality machinery — periodic (every
// CheckEvery accepted events) AND once more at the end — against the fake
// world (the REAL end-to-end proof, against a live gateway, is Step 2's
// cmd-level e2e test).
func TestRunSoakCheckpointsRunPeriodicallyAndAtEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 120
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		var log bytes.Buffer
		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 5, Events: events, CheckEvery: 50, IDs: ids}, w.dial, &log)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if !rep.Pass {
			t.Fatalf("Report.Pass = false, want true: %+v\nlog:\n%s", rep, log.String())
		}
		// EXACT, not ">= 2". The loose bound let a mutation of
		// `rep.Accepted%checkEvery == 0` to `!=` survive: inverted, a
		// checkpoint runs after almost EVERY accepted action rather than
		// every 50th, which is ~115 checkpoints here — still comfortably
		// ">= 2", and a soak doing 40x the intended verification work while
		// reporting success. One periodic per full CheckEvery, plus the
		// unconditional final one.
		if want := rep.Accepted/50 + 1; rep.Checkpoints != want {
			t.Fatalf("Checkpoints = %d, want exactly %d (%d accepted / CheckEvery 50, plus the "+
				"final one): log:\n%s", rep.Checkpoints, want, rep.Accepted, log.String())
		}
	})
}

// --- fresh-campaign assumption -----------------------------------------------

// TestRunSoakErrorsOnPreExistingCatchUpEvents mirrors
// engine_test.go's TestRunScenarioErrorsOnPreExistingCatchUpEvents for
// RunSoak: seeding w.history with one event BEFORE RunSoak ever dials (so
// every participant's after=0 catch-up delivers it immediately, exactly
// like a non-fresh campaign's real replay) must produce the same clear,
// named framework error — not a confusing failure buried somewhere in the
// generated run.
func TestRunSoakErrorsOnPreExistingCatchUpEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ids := soakTestIDs()
		w := newSoakWorld(ids)
		w.seq = 1
		w.history = []*vttv1.Envelope{
			{EventId: "ev-1", Sequence: 1, Payload: &vttv1.Envelope_SessionStarted{
				SessionStarted: &vttv1.SessionStarted{Name: "pre-existing"}}},
		}

		_, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 1, Events: 10, CheckEvery: 100, IDs: ids}, w.dial, io.Discard)
		if err == nil {
			t.Fatal("RunSoak: want a framework error for a non-fresh campaign, got nil")
		}
		if !strings.Contains(err.Error(), "fresh campaign") {
			t.Fatalf("RunSoak error = %q, want it to name the fresh-campaign requirement", err.Error())
		}
		if !strings.Contains(err.Error(), "1 pre-existing") {
			t.Fatalf("RunSoak error = %q, want it to report the count of pre-existing events", err.Error())
		}
	})
}

// TestRunSoakCatchesALeakFromANonFinalDenial pins the soak twin of the
// consecutive-denial defect, where the consequence is worse than in the
// scenario path: the leak is LOST, not merely misattributed.
//
// Absence was settled against a single outstanding denial, so a second denied
// action overwrote the first's snapshot. In the soak that is fatal rather than
// cosmetic, because per-participant drain goroutines run continuously: a leaked
// envelope from denial A is drained into histories during the round trip to
// denial B, and is therefore ALREADY COUNTED in B's snapshot. leakedBelow
// starts iterating after it and finds nothing, so a server that broadcasts a
// denied command's event reports Pass: true.
//
// Seed 22 puts two denials back to back at actions 30 and 31 with an accepted
// action at 32; the fake leaks on the FIRST of them only. Before the fix this
// run passed.
func TestRunSoakCatchesALeakFromANonFinalDenial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			seed          = 22
			events        = 60
			leakOnOrdinal = 1 // the denial at action 30, immediately followed by another
		)
		ids := soakTestIDs()
		w := newSoakWorld(ids)
		w.leakOnDenial = func(ordinal int) bool { return ordinal == leakOnOrdinal }

		var log bytes.Buffer
		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: seed, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, &log)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}

		if w.leaked != 1 {
			t.Fatalf("fixture broke: the fake leaked %d times, want exactly 1 — reseed via the "+
				"consecutive-denial probe rather than deleting this assertion", w.leaked)
		}
		// Assert the SHAPE this test needs, rather than trusting a comment about
		// seed 22. If the generator's mix ever shifts so the leaking denial
		// becomes the LAST one before an accepted action, the case degrades to one
		// the pre-fix code also handled — and the test would keep passing while
		// silently testing nothing.
		assertDenialDenialAccept(t, log.String())
		if rep.Pass {
			t.Error("a denied action broadcast an envelope to every participant and the soak " +
				"PASSED: a denial that is not the last one before an accepted action must still " +
				"have its absence claim settled")
		}
	})
}

// assertDenialDenialAccept fails unless the action log contains two denials
// back to back followed by an accepted action — the shape that distinguishes a
// non-final denial (which a single pending slot dropped) from a final one
// (which it handled). See TestRunSoakCatchesALeakFromANonFinalDenial.
func assertDenialDenialAccept(t *testing.T, log string) {
	t.Helper()
	outcome := regexp.MustCompile(`\[action \d+\][^\n]*?(denied as expected|accepted)`)
	ms := outcome.FindAllStringSubmatch(log, -1)
	for i := 0; i+2 < len(ms); i++ {
		if ms[i][1] == "denied as expected" && ms[i+1][1] == "denied as expected" && ms[i+2][1] == "accepted" {
			return
		}
	}
	t.Fatalf("this seed no longer produces denied,denied,accepted in sequence, so the test no "+
		"longer exercises a NON-FINAL denial; reseed via the probe. Log:\n%s", log)
}

// TestRunSoakKeystoneHoldsAcrossAnOverflowDisconnect is the end-to-end pin for
// the thing that started this: rebuild == live must survive the fresh
// catch-up being disconnected mid-replay.
//
// On 2026-08-04 a CI run reported
//
//	[checkpoint 5] FAIL: incremental fold (480 events) != fresh catch-up fold (257 events)
//
// which reads as the keystone claim of the whole event-sourcing design
// failing. It was not. 257 = eventBuffer(256) + 1 in flight: the fresh
// catch-up connection had been TORN DOWN for buffer overflow, and
// runSoakCheckpoint folded the truncated history and compared it as if it were
// complete. The recovery client.go's eventBuffer doc comment prescribes —
// re-dial with a fresh `after` cursor — was never implemented.
//
// WHY THIS TEST AND NOT THE UNIT TEST ALONE. The unit tests around
// drainFreshCatchUp pin the resume's SEQUENCE CONTIGUITY: right cursor, no
// duplicates, no gaps. They cannot pin that the resulting history FOLDS EQUAL
// to the incremental one, because they never fold anything. That equality is
// the actual keystone, and it was the thing falsely reported broken — so it is
// what has to be asserted, through the real RunSoak entry point.
//
// The overflow is scripted rather than provoked: a real one depends on
// scheduler starvation and does not reproduce locally (forcing eventBuffer to
// 32 and disabling the resume entirely still passes a 500-event soak on a
// developer machine). soakWorld.dial owns the dial seam, so the disconnect can
// be injected exactly where a real client's would occur.
func TestRunSoakKeystoneHoldsAcrossAnOverflowDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const events = 120
		ids := soakTestIDs()
		w := newSoakWorld(ids)

		// Fire on the CHECKPOINT's dial, not a participant's. RunSoak dials
		// every participant first (all with after=0, and the observer it
		// re-dials IS one of them), so the ordinal is the only discriminator.
		w.overflowAfterDial = len(harness.SoakParticipants())
		w.overflowFreshCatchUpAfter = 20

		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 3, Events: events, CheckEvery: events, IDs: ids}, w.dial, io.Discard)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if rep.Checkpoints == 0 {
			t.Fatal("no checkpoint ran — the test proves nothing about the catch-up")
		}
		if !rep.Pass {
			t.Fatalf("soak FAILED across an overflow disconnect, but rebuild == live still holds:\n%s", rep.Report)
		}
		// The injection must actually have fired, or this is a green test of
		// the ordinary path wearing an overflow's name.
		if w.overflowFreshCatchUpAfter != 0 {
			t.Error("the scripted overflow was never consumed — no fresh catch-up dial happened")
		}
	})
}

func TestRunSoakCatchesALeakOnTheAgentsStreamAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const seed, events = 22, 60
		ids := soakTestIDs()
		w := newSoakWorld(ids)
		w.leakOnDenial = func(ordinal int) bool { return ordinal == 1 }
		w.leakOnlyTo = "agent"

		var log bytes.Buffer
		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: seed, Events: events, CheckEvery: events + 1, IDs: ids}, w.dial, &log)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if w.leaked != 1 {
			t.Fatalf("fixture broke: the fake leaked %d times, want exactly 1", w.leaked)
		}
		if rep.Pass {
			t.Fatal("a leak only the agent received passed the soak")
		}
		if !regexp.MustCompile(`unexpected broadcast observed by agent after a denied command`).MatchString(log.String()) {
			t.Errorf("the soak should blame the leak on the agent's stream alone, log:\n%s", log.String())
		}
	})
}

// VTT-359 VTT-383
func TestASoakCheckpointFailsACharacterStreamThatSkips(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ids := soakTestIDs()
		w := newSoakWorld(ids)
		w.skipFor = map[string]int64{"Anna": 10}

		var log bytes.Buffer
		rep, err := harness.RunSoak(context.Background(),
			harness.SoakConfig{Seed: 5, Events: 120, CheckEvery: 50, IDs: ids}, w.dial, &log)
		if err != nil {
			t.Fatalf("RunSoak: %v", err)
		}
		if rep.Pass {
			t.Fatalf("a soak whose Anna was never sent sequence 10 passed:\n%s", log.String())
		}
		const want = "[checkpoint 1] FAIL: Anna's stream breaks its log: sequence 11 after 9"
		if !strings.Contains(log.String(), want) {
			t.Fatalf("the first checkpoint did not name the skip (%q):\n%s", want, log.String())
		}
		if strings.Contains(log.String(), "[checkpoint 2] FAIL: Anna") {
			t.Fatalf("a later checkpoint blamed Anna again for the same skip:\n%s", log.String())
		}
		if strings.Contains(log.String(), "Lisa's stream") {
			t.Fatalf("Lisa, sent every sequence, was blamed:\n%s", log.String())
		}
	})
}

// VTT-359
func TestTheLastSoakCheckpointReadsWhatALateFanOutDelivers(t *testing.T) {
	run := func(t *testing.T, skip int64) (pass bool, log string, secondLast int64) {
		t.Helper()
		synctest.Test(t, func(t *testing.T) {
			ids := soakTestIDs()
			w := newSoakWorld(ids)
			w.slowBroadcast = 50 * time.Millisecond
			if skip > 0 {
				w.skipFor = map[string]int64{"Anna": skip}
			}
			var out bytes.Buffer
			rep, err := harness.RunSoak(context.Background(),
				harness.SoakConfig{Seed: 5, Events: 120, CheckEvery: 50, IDs: ids}, w.dial, &out)
			if err != nil {
				t.Fatalf("RunSoak: %v", err)
			}
			w.bcWG.Wait()
			pass, log, secondLast = rep.Pass, out.String(), w.history[len(w.history)-2].Sequence
		})
		return pass, log, secondLast
	}
	pass, log, secondLast := run(t, 0)
	if !pass {
		t.Fatalf("fixture: the clean run failed:\n%s", log)
	}
	if pass, log, _ = run(t, secondLast); pass || !strings.Contains(log, "Anna's stream breaks its log") {
		t.Fatalf("Anna was never sent the second-to-last event, %d, and the soak did not say so:\n%s",
			secondLast, log)
	}
}

// VTT-359
func TestAPeriodicSoakCheckpointReadsWhatALateFanOutDelivers(t *testing.T) {
	run := func(t *testing.T, skip int64) (log string, beforeLast int64) {
		t.Helper()
		synctest.Test(t, func(t *testing.T) {
			ids := soakTestIDs()
			w := newSoakWorld(ids)
			w.slowBroadcast = 50 * time.Millisecond
			if skip > 0 {
				w.skipFor = map[string]int64{"Anna": skip}
			}
			var out bytes.Buffer
			if _, err := harness.RunSoak(context.Background(),
				harness.SoakConfig{Seed: 5, Events: 120, CheckEvery: 50, IDs: ids}, w.dial, &out); err != nil {
				t.Fatalf("RunSoak: %v", err)
			}
			w.bcWG.Wait()
			log, beforeLast = out.String(), w.history[48].Sequence
		})
		return log, beforeLast
	}
	clean, skip := run(t, 0)
	if strings.Contains(clean, "FAIL") {
		t.Fatalf("fixture: the clean run failed:\n%s", clean)
	}
	if log, _ := run(t, skip); !strings.Contains(log, "[checkpoint 1] FAIL: Anna's stream breaks its log") {
		t.Fatalf("Anna was never sent %d, the event before checkpoint 1's last, and checkpoint 1 did not say so:\n%s",
			skip, log)
	}
}
