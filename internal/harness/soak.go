// Soak mode is the wire-level keystone (docs/superpowers/specs/2026-07-24-
// simulation-harness-design.md §5, task-5-brief.md): a seeded generator
// drives SoakParticipants' fixed roster through a long, mixed,
// AUTHORIZED-by-construction command sequence (plus a deliberate slice of
// authz-denied attempts, asserted denied), over the SAME wire-only
// Client/Dialer/Conn surface client.go and engine.go already
// established — RunSoak imports nothing beyond what this package already
// imports (see client.go's package comment for the P1 boundary this file is
// bound by too). At checkpoints and at the end, it proves the platform's
// central promise the same way `vtt state dump` and the reconnect-equality
// scenarios do, just continuously: an INCREMENTALLY folded client-side
// state (built live from one participant's own streamed Events()) must
// DEEP-EQUAL a FRESH catch-up fold obtained by dialing a brand-new second
// connection from scratch (after=0) — rebuild==live, proven over and over
// across a long run, not just once at reconnect.
package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// SoakConfig configures RunSoak. Seed/Events/CheckEvery are task-5-brief.md's
// pinned shape (CheckEvery defaults to 100 when <= 0). IDs is an ADDITIVE
// field beyond that literal shape — the same pattern RunScenario's own ids
// parameter and cmd/vtt's tokensFile.IDs already establish (see engine.go's
// resolveParticipantIDPlaceholders doc comment for the precedent this
// mirrors): the generator's addActor lifecycle assigns each of the two
// players a controlled actor by GRANTING it to their REAL, server-assigned
// identity.Participant.ID — a value nothing in this package
// can invent (minted fresh, randomly, per invite; harness may not import
// internal/identity at all — client.go's package comment) — so the caller
// supplies it here, keyed by SoakParticipants()'s participant names, in
// exactly the shape cmd/vtt/harness_boot.go's bootResult.IDs
// (self-contained mode) or tokensFile.IDs (live mode, additive "ids" field)
// already produce for `vtt client run`. IDs may be nil: the run still
// completes (addActor's assignment loop simply never finds a real id for a
// player, so that player's actors stay uncontrolled, and the
// moveOwn/deniedAttempt buckets fall back for them) — degraded mix
// coverage, not a crash. Production callers (cmd/vtt/client_soak.go) always
// supply it, reusing the same bootSelfContained/mintInvites path `vtt
// client run` uses today.
type SoakConfig struct {
	Seed       int64
	Events     int
	CheckEvery int
	IDs        map[string]string
}

// defaultCheckEvery is CheckEvery's default when the caller leaves it <= 0
// (task-5-brief.md).
const defaultCheckEvery = 100

// SoakReport is RunSoak's outcome.
type SoakReport struct {
	// Events is the number of actions RunSoak attempted to issue (==
	// cfg.Events on any run that didn't abort with a framework error).
	Events int
	// Accepted/Denied count issued actions by the wire's own verdict
	// (result.Ok), not by what the generator intended — Denied is expected
	// to equal Counts["deniedAttempt"] exactly on a passing run (the
	// players-only-move-own invariant: nothing outside the deliberate
	// authz-denied bucket should ever come back denied).
	Accepted int
	Denied   int
	// Checkpoints counts how many checkpoints ran (periodic, every CheckEvery
	// accepted actions, plus exactly one more at the end) — a passing soak
	// report always shows Checkpoints > 0 for any Events large enough to
	// accept at least one action.
	Checkpoints int
	// Counts is a per-action-kind draw count (the mix-ratio bookkeeping):
	// keys are this package's soakAction string values ("loadMap",
	// "addActor", "placeToken", "moveOwn", "sessionChurn",
	// "deniedAttempt").
	Counts map[string]int
	// Pass is true iff every checkpoint's fold-equality held AND no action
	// outside the deliberate denied-attempt bucket ever came back denied.
	Pass bool
	// Report carries the human action log on a FAILING run, so that --json —
	// the mode CI uses — can say which action or checkpoint failed.
	//
	// It exists because it was documented before it was real: errSoakFailed's
	// comment in cmd/vtt/client_soak.go promised "--json's Report body ... is
	// what names which action/checkpoint", while --json sent the progress
	// writer to io.Discard and this struct had no such field. A soak failed on
	// CI reporting `"Pass":false` and NOTHING ELSE — every FAIL line naming
	// the cause had been thrown away at the one moment it mattered.
	//
	// Omitted on a passing run: the log is one line per action (500+ on the
	// pinned keystone), and nobody needs it when everything held.
	Report string `json:",omitempty"`
}

// SoakParticipants is the soak generator's fixed roster (task-5-brief.md:
// "dm + 2 players + agent") — exported so cmd/vtt/client_soak.go can mint
// exactly these invites via the SAME bootSelfContained/mintInvites path
// `vtt client run` already uses (harness_boot.go), keeping the participant
// list defined in exactly one place.
func SoakParticipants() []Participant {
	return []Participant{
		{Name: soakDM, Role: "dm"},
		{Name: soakPlayer1, Role: "spectator"},
		{Name: soakPlayer2, Role: "spectator"},
		{Name: soakAgent, Role: "agent"},
	}
}

const (
	soakDM      = "dm"
	soakPlayer1 = "Anna"
	soakPlayer2 = "Lisa"
	soakAgent   = "agent"

	// soakObserverName is the world seat whose continuously-drained history is
	// the checkpoint's "incremental" side; dm is picked over the agent and
	// fixed for reproducibility of the report log.
	soakObserverName = soakDM
)

var soakPlayerNames = []string{soakPlayer1, soakPlayer2}

// soakAction names one mix bucket. String values double as SoakReport.Counts
// keys.
type soakAction string

const (
	actionLoadMap       soakAction = "loadMap"
	actionAddActor      soakAction = "addActor"
	actionPlaceToken    soakAction = "placeToken"
	actionMoveOwn       soakAction = "moveOwn"
	actionSessionChurn  soakAction = "sessionChurn"
	actionDeniedAttempt soakAction = "deniedAttempt"
)

// pickBucket maps a uniform [0,1) draw to a mix bucket per task-5-brief.md's
// action mix, with retraction's freed 10% folded into move-own
// (Task 4 of docs/superpowers/plans/2026-08-31-retraction-leaves.md,
// commit 92f1284, ADJUDICATED: giving it to
// the bucket two tests key off by name — Counts[deniedAttempt] and
// Denied == Counts[deniedAttempt], both in soak_test.go and
// cmd/vtt/client_e2e_test.go — rather than letting the default arm absorb
// it, which would have tripled the deliberate authz-denied share from 5% to
// 15% and changed what the soak measures) — load map 5%, add actor 10%,
// place 15%, move-own 60%, session churn 5%, deliberate authz-denied 5%
// (summing to 100%). A pure function of r: RunSoak's own same-seed-twice
// determinism obligation depends on every draw consulting nothing but the
// rng stream and the model state accumulated so far, never wall-clock or
// map-iteration order.
//
// THE FIRST BAND WAS create scene UNTIL 2026-09-02, when create_scene left
// the platform (Patrik's ruling, 2026-09-01: the kernel serves maps, it does
// not make them). It became load map rather than being redistributed: a scene
// now arrives only from a FILE, by one of exactly two commands — load_map for
// a standalone map and load_adventure for an adventure's own scenes — and
// load_map is the one of those two a soak can drive, because a pool of
// interchangeable maps costs no rng draw to choose between while a pool of
// adventures would bring actors, notes and narration with it. So the band is
// exercising the path this generator makes load-bearing, and it already
// existed for scene-arrival.
// The percentages did not move and neither did the rng draw sequence: a
// loadMap step consumes one pickDMOrAgent draw, the same as the createScene
// step it replaced.
func pickBucket(r float64) soakAction {
	switch {
	case r < 0.05:
		return actionLoadMap
	case r < 0.15:
		return actionAddActor
	case r < 0.30:
		return actionPlaceToken
	case r < 0.90:
		return actionMoveOwn
	case r < 0.95:
		return actionSessionChurn
	default:
		return actionDeniedAttempt
	}
}

// RunSoak dials SoakParticipants(), issues cfg.Events seeded actions (the
// package comment) and checkpoints fold equality every cfg.CheckEvery accepted
// actions and at the end, writing progress to report, which may be nil. Its
// error is a framework failure only (an opening dial or a send failing, the
// observer's fold erroring); an assertion fails SoakReport.Pass.
func RunSoak(ctx context.Context, cfg SoakConfig, dial Dialer, report io.Writer) (*SoakReport, error) {
	if report == nil {
		report = io.Discard
	}
	if cfg.Events <= 0 {
		return nil, fmt.Errorf("harness: soak: cfg.Events must be > 0, got %d", cfg.Events)
	}
	checkEvery := cfg.CheckEvery
	if checkEvery <= 0 {
		checkEvery = defaultCheckEvery
	}

	participants := SoakParticipants()
	// Wait on a world seat by sequence: its stream is the log. Settle a log
	// seat by quiet instead (settle), since most events send it nothing, and
	// check its stream at each checkpoint for being one log (VTT-359).
	logSeats := characterSeats(participants)
	worldNames := make([]string, 0, len(participants))
	logNames := make([]string, 0, len(participants))
	conns := make(map[string]Conn, len(participants))
	for _, p := range participants {
		c, err := dial(p.Name, 0, "")
		if err != nil {
			return nil, fmt.Errorf("harness: soak: dial participant %q: %w", p.Name, err)
		}
		conns[p.Name] = c
		if logSeats[p.Name] {
			logNames = append(logNames, p.Name)
		} else {
			worldNames = append(worldNames, p.Name)
		}
	}
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()

	// The fresh-campaign assumption (engine.go's errFreshCampaignRequired
	// doc comment applies here identically): checked once, on the fixed
	// observer participant, BEFORE any of the continuous per-participant
	// drain goroutines below start consuming Events() — every participant's
	// after=0 catch-up replays the same history, so one representative
	// check is sufficient.
	preExisting, _, err := drainPreExisting(conns[soakObserverName], denialAbsenceWindow)
	if err != nil {
		return nil, fmt.Errorf("harness: soak: cannot confirm a fresh campaign: %w", err)
	}
	if preExisting > 0 {
		return nil, errFreshCampaignRequired(preExisting)
	}

	histories := newSoakHistories()
	for _, p := range participants {
		histories.start(p.Name, conns[p.Name])
	}

	model := newSoakModel()
	// #nosec G404 -- a SEEDED, reproducible generator is the entire point: the
	// soak keystone pins seed-1 to exact accepted/denied/checkpoint counts.
	// crypto/rand would make the suite unreproducible.
	rng := rand.New(rand.NewSource(cfg.Seed))
	rep := &SoakReport{Events: cfg.Events, Counts: map[string]int{}, Pass: true}
	var lastAcceptedSeq int64
	// A QUEUE, not a single slot. Denied attempts run back to back over a few
	// hundred generated actions, and overwriting the slot silently DROPPED the
	// earlier denial's claim — worse here than in the scenario path, because
	// the per-participant drain goroutines fold a leaked envelope into
	// histories during the round trip to the next denial, so it is already
	// counted in that denial's own snapshot and invisible to it. Keeping every
	// outstanding denial, and settling against the EARLIEST snapshot, is what
	// makes the leak visible again.
	var pending []*deniedPending

	for i := 0; i < cfg.Events; i++ {
		step := model.planStep(rng, cfg.IDs)
		step.cmd.RequestId = fmt.Sprintf("soak-%d", i)

		conn, ok := conns[step.issuer]
		if !ok {
			return nil, fmt.Errorf("harness: soak: action %d: no connection for participant %q", i, step.issuer)
		}

		var preLens map[string]int
		if step.wantDenied {
			// Every participant's history must be caught up to the last
			// ACCEPTED sequence before this "before" snapshot is taken —
			// otherwise a prior command's broadcast still sitting in a
			// background drain goroutine's backlog (start's per-participant
			// goroutine races the main loop; nothing forces it to have
			// drained a legitimate broadcast before the NEXT action fires)
			// would finish draining during the denial-absence window below
			// and be mistaken for a leaked broadcast from THIS denied
			// command.
			if lastAcceptedSeq > 0 {
				if !histories.waitAllCaughtUp(worldNames, lastAcceptedSeq, observeTimeout) {
					rep.Pass = false
					fmt.Fprintf(report, "[action %d] FAIL: not every world seat caught up to sequence %d within %s before the denial-attempt snapshot\n", i, lastAcceptedSeq, observeTimeout)
				}
				histories.settle(logNames, denialAbsenceWindow, observeTimeout)
			}
			preLens = histories.lengths()
		}

		result, err := conn.SendCommand(ctx, step.cmd)
		if err != nil {
			return nil, fmt.Errorf("harness: soak: action %d (%s by %s): send command: %w", i, step.kind, step.issuer, err)
		}
		rep.Counts[string(step.kind)]++

		switch {
		case step.wantDenied:
			rep.Denied++
			if result.Ok {
				rep.Pass = false
				fmt.Fprintf(report, "[action %d] by=%s kind=%s FAIL: want denied, got ok=true\n", i, step.issuer, step.kind)
				continue
			}
			if !strings.Contains(result.Error, "not authorized") {
				rep.Pass = false
				fmt.Fprintf(report, "[action %d] by=%s kind=%s FAIL: denied but error %q does not contain \"not authorized\"\n", i, step.issuer, step.kind, result.Error)
				continue
			}
			// Absence is settled by the NEXT accepted action's sequence
			// rather than by waiting — see leakedBelow. grewSince's
			// unconditional 300ms sleep ran on every denied action and, with
			// the scenario path, accounted for most of this package's
			// runtime, which is why it was excluded from check:mutation.
			pending = append(pending, &deniedPending{idx: i, issuer: step.issuer, kind: string(step.kind), lens: preLens})
			fmt.Fprintf(report, "[action %d] by=%s kind=%s denied as expected\n", i, step.issuer, step.kind)

		case !result.Ok:
			rep.Pass = false
			rep.Denied++
			fmt.Fprintf(report, "[action %d] by=%s kind=%s FAIL: unexpected denial: %s\n", i, step.issuer, step.kind, result.Error)

		default:
			if len(pending) > 0 {
				// The witness must have ARRIVED before its absence proves
				// anything. A leaked envelope carries a lower sequence, so
				// per-connection ordering delivers it FIRST — but "first" is
				// not "already": SendCommand returning means the server
				// accepted the command, not that any broadcast has reached a
				// participant's Events() channel. Settling immediately raced
				// the per-participant drain goroutines and could discard a
				// real leak, reporting Pass: true. waitFor's own doc comment
				// names this exact race; the denial snapshot above already
				// guards against it and the settle did not.
				//
				// This costs nothing on a healthy run: the witness event is
				// one the server just accepted, so it is already in flight.
				if !histories.waitAllCaughtUp(worldNames, result.Sequence, observeTimeout) {
					rep.Pass = false
					fmt.Fprintf(report, "[action %d] FAIL: not every world seat observed the witness event %d within %s, so the preceding denied action's absence claim could not be settled\n",
						i, result.Sequence, observeTimeout)
				}
				if leaked := histories.leakedBelow(pending[0].lens, result.Sequence, logSeats); len(leaked) > 0 {
					rep.Pass = false
					fmt.Fprint(report, deniedLeakLine(pending, leaked))
				}
				pending = nil
			}
			step.apply(result.Sequence)
			rep.Accepted++
			lastAcceptedSeq = result.Sequence
			fmt.Fprintf(report, "[action %d] by=%s kind=%s accepted (sequence %d)\n", i, step.issuer, step.kind, result.Sequence)

			if rep.Accepted%checkEvery == 0 {
				if err := runSoakCheckpoint(rep, histories, dial, lastAcceptedSeq, logNames, report); err != nil {
					return nil, err
				}
			}
		}
	}

	// Denials with no accepted action after them have no ordering witness, so
	// they fall back to the original bounded wait. Only a TRAILING RUN of
	// denials can reach this, so the wait is paid once per soak.
	if len(pending) > 0 {
		settleTrailingDenials(rep, histories, pending, report)
	}

	if err := runSoakCheckpoint(rep, histories, dial, lastAcceptedSeq, logNames, report); err != nil {
		return nil, err
	}

	return rep, nil
}

// settleTrailingDenials resolves the denials that have no accepted action
// after them, the only ones that fall back to a bounded wait. Extracted from
// RunSoak rather than inlined: the second case below pushed that function past
// the gocyclo limit, and a quality gate is not weakened to fit a change.
//
// Three outcomes, not two. A history that GREW is a leak. A history that
// stopped growing because its stream ENDED is not evidence of anything —
// grewSince cannot tell that from a quiet connection by length alone, which is
// why it reports the two separately. Proving a negative by silence requires a
// connection that could have spoken.
func settleTrailingDenials(rep *SoakReport, histories *soakHistories, pending []*deniedPending, report io.Writer) {
	leaked, ended := histories.grewSince(pending[0].lens, denialAbsenceWindow)
	switch {
	case len(leaked) > 0:
		rep.Pass = false
		fmt.Fprint(report, deniedLeakLine(pending, leaked))
	case len(ended) > 0:
		rep.Pass = false
		fmt.Fprintf(report, "[soak] FAIL: denial absence unprovable — the stream ended for %s, "+
			"so their silence is not evidence that the %d trailing denied command(s) broadcast nothing\n",
			strings.Join(ended, ", "), len(pending))
	}
}

// deniedLeakLine formats a leak against the outstanding denied actions.
// Nothing orders consecutive denials relative to each other — they produce no
// events — so the EARLIEST carries the failure and the line discloses the
// range instead of implying the leak was pinned to one action.
func deniedLeakLine(pending []*deniedPending, leaked []string) string {
	first := pending[0]
	line := fmt.Sprintf("[action %d] by=%s kind=%s FAIL: unexpected broadcast observed by %s after a denied command",
		first.idx, first.issuer, first.kind, strings.Join(leaked, ", "))
	if len(pending) > 1 {
		line += fmt.Sprintf(" (one of the denied actions %d-%d produced it; no accepted event separates them)",
			first.idx, pending[len(pending)-1].idx)
	}
	return line + "\n"
}

// deniedPending is a denied action whose "no broadcast" claim is waiting on
// the next accepted action's sequence to settle it.
type deniedPending struct {
	idx    int
	issuer string
	kind   string
	lens   map[string]int
}

// runSoakCheckpoint checks each of logNames' streams since the last checkpoint
// for being one log (VTT-359, VTT-411), compares the fold of the observer's
// drained history, once it holds waitForSeq when that is above 0, with the fold
// of a fresh after=0 catch-up, RunSoak's central proof, and then each log
// seat's (VTT-416, VTT-429).
func runSoakCheckpoint(rep *SoakReport, histories *soakHistories, dial Dialer, waitForSeq int64, logNames []string, report io.Writer) error {
	// Count first: every line this checkpoint writes carries its own number.
	rep.Checkpoints++
	// Settle the log seats before reading them: an entry already sent is this
	// checkpoint's to report, not a later checkpoint's (VTT-359).
	histories.settle(logNames, denialAbsenceWindow, observeTimeout)
	for _, broken := range histories.brokenLogs(logNames) {
		rep.Pass = false
		fmt.Fprintf(report, "[checkpoint %d] FAIL: %s\n", rep.Checkpoints, broken)
	}
	if waitForSeq > 0 && !histories.waitFor(soakObserverName, waitForSeq, observeTimeout) {
		rep.Pass = false
		fmt.Fprintf(report, "[checkpoint %d] FAIL: observer %q never caught up to sequence %d within %s\n", rep.Checkpoints, soakObserverName, waitForSeq, observeTimeout)
	}

	incremental := histories.snapshot(soakObserverName)
	incrementalState, err := Fold(incremental)
	if err != nil {
		return fmt.Errorf("harness: soak: checkpoint %d: fold incremental history: %w", rep.Checkpoints, err)
	}

	// Drain to a KNOWN HEAD, not to a silence.
	//
	// This used to be drainQuiescentEnvelopes(..., denialAbsenceWindow): stop
	// once 300ms passes with no arrival, treating quiet as "catch-up
	// finished". Mid-replay on a loaded CI runner a 300ms gap is ordinary, so
	// the fresh history truncated — 257 envelopes against the observer's 480 —
	// and the comparison below then reported
	//
	//     incremental fold (480 events) != fresh catch-up fold (257 events)
	//
	// which is this repo's KEYSTONE claim (rebuild == live) failing. It was
	// not failing. A false alarm there is worse than a flake: it sends someone
	// hunting a fold divergence that does not exist, and it discredits the one
	// check the event-sourcing design rests on.
	//
	// The observer's own history gives a target the wire protocol does not:
	// every sequence it has seen, the fresh connection must also see. So wait
	// for THAT, and keep the silence window only as the signal that the tail
	// after the target has settled.
	target := highestSequence(incremental)
	freshHistory, reached, _ := drainFreshCatchUp(dial, soakObserverName, "", false, target, denialAbsenceWindow, freshCatchUpTimeout)
	if !reached {
		// Reported as what it is. The fold comparison still runs below, but
		// this line is what names the cause when it disagrees.
		//
		// WHY, not just THAT. A closed Events() channel looks identical to a
		// finished replay, so this used to print the 30s timeout for every
		// short read — including a connection torn down for buffer overflow in
		// under three seconds, which sent the reader after slow CI while the
		// real cause was that this consumer could not keep up. CloseErr is the
		// only thing that can tell them apart.
		rep.Pass = false
		fmt.Fprintf(report, "[checkpoint %d] FAIL: fresh catch-up never reached sequence %d within %s total across up to %d dials — drained %d envelopes (head %d), so any fold difference below is a TRUNCATED replay, not a divergence\n",
			rep.Checkpoints, target, freshCatchUpTimeout, freshCatchUpAttempts, len(freshHistory), highestSequence(freshHistory))
	}

	freshState, err := Fold(freshHistory)
	if err != nil {
		return fmt.Errorf("harness: soak: checkpoint %d: fold fresh catch-up: %w", rep.Checkpoints, err)
	}

	if statesEqual(incrementalState, freshState) {
		fmt.Fprintf(report, "[checkpoint %d] pass: incremental fold == fresh catch-up fold (%d events)\n", rep.Checkpoints, len(freshHistory))
	} else {
		rep.Pass = false
		fmt.Fprintf(report, "[checkpoint %d] FAIL: incremental fold (%d events) != fresh catch-up fold (%d events)\n", rep.Checkpoints, len(incremental), len(freshHistory))
	}
	for _, name := range logNames {
		if why := checkLogSeat(histories, dial, name); why != "" {
			rep.Pass = false
			fmt.Fprintf(report, "[checkpoint %d] FAIL: %s\n", rep.Checkpoints, why)
		}
	}
	return nil
}

// checkLogSeat names what a fresh dial finds wrong with the log name holds,
// skipping a seat whose stream broke its log (VTT-416, VTT-428 to VTT-431).
func checkLogSeat(h *soakHistories, dial Dialer, name string) string {
	ds, broken := h.deliveries(name)
	if broken {
		return ""
	}
	log, told := heldLog(ds)
	which := logName(log) + "'s log"
	if !told {
		which = "the log it was never told of"
	}
	live := entriesOf(ds[currentRun(ds):])
	fresh, reached, toldOther := drainFreshCatchUp(dial, name, log, told, highestSequence(live), denialAbsenceWindow, freshCatchUpTimeout)
	liveState, errLive := Fold(live)
	freshState, errFresh := Fold(fresh)
	switch {
	case toldOther != "":
		return fmt.Sprintf("%s's fresh dial was told %s, not %s, the log it holds", name, toldOther, logName(log))
	case !reached:
		return fmt.Sprintf("%s's fresh dial never reached sequence %d of %s", name, highestSequence(live), which)
	case errLive != nil:
		return fmt.Sprintf("%s's fold of %s failed: %v", name, which, errLive)
	case errFresh != nil:
		return fmt.Sprintf("%s's fresh dial of %s did not fold: %v", name, which, errFresh)
	case !statesEqual(liveState, freshState):
		return fmt.Sprintf("%s's fold of %s (%d entries) != a fresh dial's (%d entries)", name, which, len(live), len(fresh))
	}
	return ""
}

// freshCatchUpTimeout bounds the wait for a checkpoint's fresh connection to
// replay up to the observer's head. Generous on purpose: it is a BACKSTOP
// against a genuinely stuck replay, not a measurement, and a catch-up that
// keeps up never reaches it. The value it replaced was an implicit 300ms —
// the silence window — which is why a slow runner looked like a fold bug.
const freshCatchUpTimeout = 30 * time.Second

// freshCatchUpAttempts bounds the overflow-resume loop. Each attempt must make
// forward progress or the loop stops anyway, so this is a backstop against a
// connection that overflows instantly and forever, not a retry budget.
const freshCatchUpAttempts = 8

// highestSequence returns the largest sequence in a history, or 0 if empty.
func highestSequence(envs []*vttv1.Envelope) int64 {
	var head int64
	for _, e := range envs {
		if e.GetSequence() > head {
			head = e.GetSequence()
		}
	}
	return head
}

// drainFreshCatchUp replays the whole log into a fresh connection, RESUMING
// across the overflow disconnects the client is designed to produce.
//
// eventBuffer bounds Events() at the same 256 the gateway uses, and
// deliverEvent tears the connection down rather than blocking when it fills —
// deliberately, since this side cannot tell the server to slow down. The
// documented recovery is the CALLER'S: "Dial again with a fresh `after`
// cursor." This is the soak implementing that contract. NOTE it covers the
// CLIENT-side overflow only: a store/gateway-side overflow closes the socket
// outright and surfaces as a plain read error, which this deliberately does
// not resume from. Unreachable here (Store.Subscribe sizes its channel to
// len(history)+buffer, and the soak's main loop is blocked during a
// checkpoint), but the distinction is real.
//
// It did not, before 2026-08-04. It dialled once, was disconnected at 257
// envelopes of 480 (the buffer plus the one in flight), and reported the short
// history as "incremental fold (480) != fresh catch-up fold (257)" — rebuild
// != live, the keystone claim of the whole event-sourcing design, appearing to
// fail when it had not. A false alarm there is worse than a flake: it sends
// someone hunting a fold divergence that does not exist.
//
// The resume cursor is the last sequence actually RECEIVED, not the target:
// re-dialling from 0 would double-count and from anything ahead would lose
// envelopes silently. Attempts are bounded so a connection that overflows
// immediately, forever, fails as a real failure rather than spinning.
func drainFreshCatchUp(dial Dialer, name, log string, told bool, target int64, window, timeout time.Duration) ([]*vttv1.Envelope, bool, string) {
	var all []*vttv1.Envelope
	toldOther := ""
	onSwitch := func(v *vttv1.ViewpointChanged) {
		if told && v.GetActorId() != log && toldOther == "" {
			toldOther = logName(v.GetActorId())
		}
	}
	after := int64(0)
	// ONE budget for the whole catch-up, not one per attempt. Per-attempt,
	// eight attempts could spend 8*30s inside a single checkpoint and five
	// checkpoints could exceed `go test`'s 10-minute package default -- which
	// would replace an honest "[checkpoint N] FAIL" line with `panic: test
	// timed out` and no SoakReport at all, the same class of confusing failure
	// this function exists to remove. The attempt cap is the backstop; the
	// clock is the bound.
	deadline := time.Now().Add(timeout)
	for attempt := 0; attempt < freshCatchUpAttempts; attempt++ {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return all, false, toldOther
		}
		conn, err := dial(name, after, log)
		if err != nil {
			return all, false, toldOther
		}
		got, reached := drainToSequence(conn.Events(), target, window, remaining, onSwitch)
		overflowed := errors.Is(conn.CloseErr(), ErrEventsOverflow)
		_ = conn.Close()

		all = append(all, got...)
		if reached {
			return all, true, toldOther
		}
		if !overflowed {
			// Ended for some other reason (or simply ran out of time); a
			// re-dial would not change that and would only mask it.
			return all, false, toldOther
		}
		next := highestSequence(all)
		if next <= after {
			// No forward progress — re-dialling the same cursor would spin.
			return all, false, toldOther
		}
		after = next
	}
	return all, false, toldOther
}

// drainToSequence collects envelopes until it has reached head AND then gone
// quiet for window, or until timeout or the channel closes, and reports
// whether head was reached; each switch goes to onSwitch when it is not nil.
// It needs both: stopping at head alone drops the tail, and at quiet alone
// truncates a slow replay. A head of 0 is reached at once.
func drainToSequence(events <-chan Delivery, head int64, window, timeout time.Duration, onSwitch func(*vttv1.ViewpointChanged)) ([]*vttv1.Envelope, bool) {
	var out []*vttv1.Envelope
	deadline := time.After(timeout)
	reached := head == 0
	quiet := time.After(window)
	for {
		select {
		case d, ok := <-events:
			if !ok {
				return out, reached
			}
			env := d.Envelope
			if env == nil {
				if onSwitch != nil {
					onSwitch(d.Viewpoint)
				}
				continue
			}
			out = append(out, env)
			if env.GetSequence() >= head {
				reached = true
			}
			quiet = time.After(window)
		case <-quiet:
			// Quiet. Done only if the target is already in hand; otherwise the
			// replay is still coming and this is exactly the gap that used to
			// end the drain early.
			if reached {
				return out, true
			}
			quiet = time.After(window)
		case <-deadline:
			return out, reached
		}
	}
}

// statesEqual mirrors internal/campaign/scenario_test.go's own statesEqual
// (same semantics, independently duplicated here — the harness may not
// import campaign even in test code, let alone production code; see
// client.go's package comment): plain equality for Scenes/Tokens/Sessions,
// proto.Equal per actor for Actors (protobuf messages carry unexported
// state that reflect.DeepEqual does not compare correctly — proto.Equal is
// the documented way; Conditions and Notes, like Scenes/Tokens/Sessions, are
// plain struct maps compared with reflect.DeepEqual).
func statesEqual(a, b *engine.State) bool {
	if a == nil || b == nil {
		return a == b
	}
	if !reflect.DeepEqual(a.Scenes, b.Scenes) {
		return false
	}
	if !reflect.DeepEqual(a.Tokens, b.Tokens) {
		return false
	}
	if !reflect.DeepEqual(a.Sessions, b.Sessions) {
		return false
	}
	if !reflect.DeepEqual(a.Conditions, b.Conditions) {
		return false
	}
	if !reflect.DeepEqual(a.Notes, b.Notes) {
		return false
	}
	if a.RulesetID != b.RulesetID || a.RulesetVersion != b.RulesetVersion || a.RulesetName != b.RulesetName {
		return false
	}
	if !proto.Equal(a.Waiting, b.Waiting) {
		return false
	}
	if !reflect.DeepEqual(a.Teams, b.Teams) {
		return false
	}
	if len(a.Actors) != len(b.Actors) {
		return false
	}
	for id, av := range a.Actors {
		bv, ok := b.Actors[id]
		if !ok || !proto.Equal(av, bv) {
			return false
		}
	}
	return true
}

// --- continuously-drained per-participant history ---------------------------

// soakHistories is every participant's history, drained from dial time for as
// long as its connection lives, so no connection overflows. The observer's is
// a checkpoint's incremental side; every denial, catch-up and log check reads
// it, and nothing else holds it.
type soakHistories struct {
	mu   sync.Mutex
	data map[string][]Delivery
	// ended records, per participant, why its drain goroutine stopped. A
	// participant whose stream is gone contributes SILENCE to every later
	// absence check, and silence from a dead connection is not evidence —
	// see grewSince.
	ended map[string]error
	// checked is how much of each log seat's history brokenLogs has read.
	checked map[string]int
	broke   map[string]bool
}

func newSoakHistories() *soakHistories {
	return &soakHistories{
		data:    map[string][]Delivery{},
		ended:   map[string]error{},
		checked: map[string]int{},
		broke:   map[string]bool{},
	}
}

// brokenLogs describes each of names whose history since the last call breaks
// its log (VTT-359, VTT-411), and marks it, which checkLogSeat's skip reads.
func (h *soakHistories) brokenLogs(names []string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, name := range names {
		ds := h.data[name]
		if why := logBreak(name, ds, h.checked[name]); why != "" {
			out = append(out, why)
			h.broke[name] = true
		}
		h.checked[name] = len(ds)
	}
	return out
}

// deliveries copies name's history and reports whether its stream broke its log.
func (h *soakHistories) deliveries(name string) ([]Delivery, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Delivery(nil), h.data[name]...), h.broke[name]
}

// start launches the one goroutine that drains name's connection for as
// long as it stays open (c.Events() closes on disconnect — see client.go's
// Events doc comment — which ends this goroutine too).
func (h *soakHistories) start(name string, c Conn) {
	go func() {
		for d := range c.Events() {
			h.mu.Lock()
			h.data[name] = append(h.data[name], d)
			h.mu.Unlock()
		}
		// The range ended, so the stream is gone. Recorded rather than merely
		// returned: this participant's history can no longer grow, and an
		// absence check that reads that stillness as "nothing was broadcast"
		// is proving a negative against a connection that could not speak.
		h.mu.Lock()
		h.ended[name] = streamEndReason(c)
		h.mu.Unlock()
	}()
}

// snapshot returns a point-in-time copy of name's entries — safe for the
// caller to read without racing the still-running drain goroutine.
func (h *soakHistories) snapshot(name string) []*vttv1.Envelope {
	h.mu.Lock()
	defer h.mu.Unlock()
	return entriesOf(h.data[name])
}

// lengths snapshots every participant's history length at once — the
// "before" side of grewSince's leaked-broadcast check.
func (h *soakHistories) lengths() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]int, len(h.data))
	for name, ds := range h.data {
		out[name] = len(ds)
	}
	return out
}

// leakedBelow is leakedSince for the soak: the world seats, sorted, that
// received since before an envelope below witnessSeq. Keep the character seats
// in skip out of it (VTT-321).
func (h *soakHistories) leakedBelow(before map[string]int, witnessSeq int64, skip map[string]bool) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var leaked []string
	for name, ds := range h.data {
		if skip[name] {
			continue
		}
		for _, d := range ds[min(before[name], len(ds)):] {
			if d.Envelope != nil && d.Envelope.GetSequence() < witnessSeq {
				leaked = append(leaked, name)
				break
			}
		}
	}
	sort.Strings(leaked)
	return leaked
}

// grewSince waits window, then reports (sorted) which participants were sent
// an entry since the lengths captured in before — engine.go's
// drainAllForSilence semantics, reused here over the histories this type
// already continuously maintains instead of a fresh per-call goroutine
// race.
func (h *soakHistories) grewSince(before map[string]int, window time.Duration) (grewNames, endedNames []string) {
	time.Sleep(window)
	var grew []string
	h.mu.Lock()
	for name, n := range before {
		if ds := h.data[name]; len(entriesOf(ds[min(n, len(ds)):])) > 0 {
			grew = append(grew, name)
		}
	}
	h.mu.Unlock()
	sort.Strings(grew)

	// Independent of `before`: a torn-down participant invalidates the
	// absence claim whether or not it had accumulated history first.
	h.mu.Lock()
	ended := make([]string, 0, len(h.ended))
	for name := range h.ended {
		ended = append(ended, name)
	}
	h.mu.Unlock()
	sort.Strings(ended)

	return grew, ended
}

// waitFor blocks (bounded by timeout) until name's history contains an
// envelope with the given sequence, returning false on timeout — closes the
// race between SendCommand returning and that command's own broadcast
// reaching the SAME connection's Events() a beat later.
func (h *soakHistories) waitFor(name string, seq int64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		h.mu.Lock()
		for _, d := range h.data[name] {
			if d.Envelope != nil && d.Envelope.Sequence == seq {
				h.mu.Unlock()
				return true
			}
		}
		h.mu.Unlock()
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitAllCaughtUp blocks (bounded by timeout) until EVERY name in names has
// an envelope with the given sequence in its history — the multi-participant
// form of waitFor, used before a denied-attempt step's "before" snapshot
// (RunSoak's main loop) so a prior command's broadcast still draining
// through one participant's background goroutine is never mistaken for a
// leak from the denied command that follows it.
func (h *soakHistories) waitAllCaughtUp(names []string, seq int64, timeout time.Duration) bool {
	for _, name := range names {
		if !h.waitFor(name, seq, timeout) {
			return false
		}
	}
	return true
}

// --- the generator's model ---------------------------------------------------

// soakStep is one planned action: who issues it, the command itself, its
// mix-bucket kind, whether it is EXPECTED to be denied (the deliberate
// authz-denied bucket — the only bucket where that's true), and apply — a
// closure that commits this step's bookkeeping into the model. RunSoak
// calls apply ONLY after confirming the wire actually accepted the command
// (result.Ok), so the model never assumes success ahead of the ground truth
// the server returns. internal/campaign/property_test.go's doUndo held the
// same discipline for its own not-guaranteed-to-succeed action — it marked a
// sequence retracted only after campaign.Undo returned success — and that is a
// RECORD rather than a live cross-reference: the action and the method left
// with retraction on 2026-08-31, and no sibling in that file replaces it
// (eventgen's deleteNote untracks its key BEFORE emitting, which is the
// opposite).
type soakStep struct {
	issuer     string
	cmd        *vttv1.ClientCommand
	kind       soakAction
	wantDenied bool
	apply      func(seq int64)
}

// soakModel tracks just enough shape of the world to generate only
// forward-valid commands: which scenes/actors/tokens exist, which actor (if
// any) each player controls, and current session-open state. It mirrors
// internal/eventgen's Model — which was internal/campaign/property_test.go's
// propModel until 2026-09-12 — adapted for the soak's fixed 4-participant
// roster and role-aware ownership.
type soakModel struct {
	scenes []string
	actors []string
	// actorController maps actorID -> the participant NAME that controls
	// it ("" = uncontrolled, DM/agent-only — Actor.controller_id's own
	// doc comment).
	actorController map[string]string

	tokenIDs   []string
	tokenActor map[string]string
	tokenPos   map[string][2]int32

	sessionOpen bool

	actorN, tokenN int

	// mapPool is what is LEFT of SoakMapIDs(): planLoadMap takes from the
	// front and never puts anything back, because a map can be loaded exactly
	// once (its id becomes the scene's id, and engine.Apply refuses a
	// duplicate). An empty pool is a precondition failure like any other, not
	// an error — see planStep.
	mapPool []string

	// playerControlledActor records that a player's addActor assignment has
	// already been ATTEMPTED (see planAddActor) — keyed regardless of
	// whether cfg.IDs actually supplied a real id for them, so a missing id
	// degrades that one player's ownership coverage without starving the
	// other player of their own turn.
	playerControlledActor map[string]bool

	// pendingGrant is the SECOND HALF of an assignment (visibility spec §5.1,
	// 2026-08-24): add_actor no longer accepts a controller, so handing a
	// generated actor to a player is two commands, and the model has to carry
	// the intention from the first to the second. Non-nil for exactly one draw
	// — planStep issues it and clears it before anything else is picked, which
	// is what keeps a grant from ever being planned against an actor the
	// server has not accepted yet.
	pendingGrant *soakGrant

	// teamHeld is false until planStep has issued the run's one add_team.
	teamHeld bool
}

// soakTeam is the one team a soak adds, and every generated actor's.
const soakTeam = "soak-team"

// soakGrant is one owed grant: who issues it, over which actor, to which
// player. The ISSUER is carried rather than redrawn on purpose — a fresh
// pickDMOrAgent here would consume an rng draw that the addActor half already
// spent, and RunSoak's same-seed-twice obligation is a property of the whole
// draw sequence, not of each call in isolation.
type soakGrant struct {
	issuer         string
	actorID        string
	controllerName string
	controllerID   string
}

func newSoakModel() *soakModel {
	return &soakModel{
		mapPool:               SoakMapIDs(),
		actorController:       map[string]string{},
		tokenActor:            map[string]string{},
		tokenPos:              map[string][2]int32{},
		playerControlledActor: map[string]bool{},
	}
}

func (m *soakModel) canPlaceToken() bool { return len(m.scenes) > 0 && len(m.actors) > 0 }

func (m *soakModel) canLoadMap() bool { return len(m.mapPool) > 0 }

// planStep decides the action for one draw: it consumes exactly one
// rng.Float64() call to pick the mix bucket (pickBucket), then
// (bucket-dependent) zero or more further rng draws to pick WHICH
// scene/actor/token/participant — the same draw sequence, given the same
// model state, on every call with the same seed (RunSoak's own determinism
// obligation). When a bucket's precondition isn't met (nothing to place on
// top of, no tokens to move, nothing eligible to deny), this falls back to
// addActor — always valid — the same "guarantee forward progress" shape
// property_test.go's step() uses.
//
// ONE DRAW IS NOT ALWAYS ONE BUCKET, as of 2026-08-24. An owed grant is
// issued FIRST and consumes no rng at all, so the bucket that would have been
// drawn is simply drawn on the next iteration instead. It happens at most
// twice in a run (once per player), and it is counted as addActor because it
// is the second half of one act rather than an action of its own — a bucket of
// its own would have to be given a share of a mix that is tuned, and would
// then fire on runs where no assignment is owed.
func (m *soakModel) planStep(rng *rand.Rand, ids map[string]string) soakStep {
	if !m.teamHeld {
		// Issue the team first, drawing nothing and counted as addActor, as an
		// owed grant is: the gateway refuses an actor on no team (SPEC-030).
		m.teamHeld = true
		return soakStep{issuer: soakDM, kind: actionAddActor, apply: func(int64) {},
			cmd: &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{
				AddTeam: &vttv1.AddTeam{TeamId: soakTeam, Name: "Soak Team"}}}}
	}
	if step, ok := m.planPendingGrant(); ok {
		return step
	}
	switch pickBucket(rng.Float64()) {
	case actionLoadMap:
		// FALLS THROUGH WHEN THE POOL IS SPENT, exactly as placeToken/moveOwn/
		// deniedAttempt fall through when their own preconditions are not met:
		// a map can be loaded once and only once (its id becomes the scene's,
		// and engine.Apply refuses a scene id the campaign already has), so a
		// soak long enough to draw this band more than len(SoakMapIDs()) times
		// runs out of places and spends the rest of that band on addActor.
		if m.canLoadMap() {
			return m.planLoadMap(rng)
		}
	case actionAddActor:
		return m.planAddActor(rng, ids)
	case actionPlaceToken:
		if m.canPlaceToken() {
			return m.planPlaceToken(rng)
		}
	case actionMoveOwn:
		if step, ok := m.planMoveOwn(rng); ok {
			return step
		}
	case actionSessionChurn:
		return m.planSessionChurn(rng)
	case actionDeniedAttempt:
		if step, ok := m.planDeniedAttempt(rng); ok {
			return step
		}
	}
	return m.planAddActor(rng, ids)
}

// pickDMOrAgent draws one bit to choose between the two lifecycle-authorized
// issuers (dm, agent) — reused by every bucket where either is valid.
func pickDMOrAgent(rng *rand.Rand) string {
	if rng.Intn(2) == 0 {
		return soakDM
	}
	return soakAgent
}

// SoakMapGridSize is the square grid every map in the soak's pool declares.
// planMoveOwn's random destinations (maps-as-geometry Task 6) must draw from
// exactly this range: engine.State.Blocked now enforces grid bounds for a
// PLAYER's own move (spec §6, "hard for players, free for DM" — the check
// never applies to dm/agent), so a coordinate this generator could never
// legitimately reach would make moveOwn an unintended second source of
// denial, alongside the deliberate deniedAttempt bucket RunSoak's invariant
// already accounts for (SoakReport.Pass's doc comment). One named constant,
// shared by the pool map's own declared size and the range moveOwn draws
// from, so the two cannot drift apart the way two independent literals could.
//
// EXPORTED because the pool's maps are FILES now, and this package does not
// write files: internal/harness acts only through the wire (client.go's
// package comment), so cmd/vtt installs the pool into the soak's campaign and
// needs the geometry to write. See SoakMapIDs.
//
// IT WAS A WIRE-SIZE DECISION UNTIL 2026-09-02 AND IS NOT ONE ANY MORE. While
// the soak built its scenes with create_scene, 30x30 = 900 squares marshalled
// to about 22.9 KB against internal/gateway's maxWSFrameBytes = 32768, and
// raising it past ~1200 squares would have torn the connection instead of
// producing a refusal. A load_map command carries an ID: the terrain is read
// off disk by the server and never crosses the inbound frame at all, so that
// ceiling is gone. What remains is mapdef.MaxWireTiles (3600), which bounds
// the OUTBOUND SceneCreated, and 900 is well inside it.
const SoakMapGridSize int32 = 30

// soakMapPoolSize is how many maps the soak's campaign is stocked with.
//
// SIZED SO THE MIX BUCKET DOES NOT RUN DRY on any soak this repository runs.
// The load-map band is 5% of draws, so 96 maps covers a run of roughly 1900
// actions; the two runs that MEASURE the mix are soak_test.go's
// TestRunSoakActionMixRatioSanity (1000 events) and cmd/vtt's
// TestClientSoakSelfContainedSeed1Events500PassesWithPinnedCounts (500), and
// both are far inside it. That the pool did not run dry is asserted rather
// than assumed by the mix test itself, so shrinking this number reds there
// instead of quietly distorting the ratio it reports.
//
// A longer run than that is still valid: the band degrades into addActor
// (planStep's fall-through) rather than into a denial, which would break
// RunSoak's own "nothing outside the deliberate bucket comes back denied"
// invariant.
const soakMapPoolSize = 96

// SoakMapIDs is the soak's map pool: the id of every map that must be
// installed in the campaign a soak runs against, in the order the generator
// draws them. Exported for the reason SoakParticipants is — the list lives in
// exactly one place, and cmd/vtt's boot glue (client_soak.go) writes a file
// per id into the campaign before the run starts, which is the INSTALL half of
// this platform's "install, then load" (2026-09-01-create-scene-leaves design
// spec §4). A live `--server` soak therefore needs these maps installed in the
// operator's own campaign, at SoakMapGridSize square and all floor: without
// them every load_map comes back ok=false and the report names the missing id,
// and with a SMALLER map the moveOwn bucket starts drawing destinations
// outside the grid, which the gateway refuses for a player-issued move and
// RunSoak counts as a denial nothing asked for.
//
// Every map is identical but for its id, and the generator draws them in
// order rather than at random for exactly that reason: choosing between
// interchangeable things would spend an rng draw and buy nothing.
func SoakMapIDs() []string {
	ids := make([]string, 0, soakMapPoolSize)
	for i := 1; i <= soakMapPoolSize; i++ {
		ids = append(ids, fmt.Sprintf("soak-map-%d", i))
	}
	return ids
}

// planLoadMap brings the next unloaded map in the pool into play. The scene it
// creates takes the map's own id (mapdef.Compile), which is why the model can
// record the scene before the server has answered — the same way every other
// plan* records what its command will produce.
func (m *soakModel) planLoadMap(rng *rand.Rand) soakStep {
	id := m.mapPool[0]
	m.mapPool = m.mapPool[1:]
	issuer := pickDMOrAgent(rng)
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadMap{LoadMap: &vttv1.LoadMap{
		MapId: id,
	}}}
	return soakStep{issuer: issuer, cmd: cmd, kind: actionLoadMap, apply: func(int64) {
		m.scenes = append(m.scenes, id)
	}}
}

// Keep planAddActor's grant on the next draw, through m.pendingGrant: the
// gateway refuses an add_actor naming a controller (validateAddActor).
// soakPlayerNames' order decides who is granted the first two actors.
func (m *soakModel) planAddActor(rng *rand.Rand, ids map[string]string) soakStep {
	m.actorN++
	id := fmt.Sprintf("soak-actor-%d", m.actorN)
	issuer := pickDMOrAgent(rng)

	controllerName := ""
	for _, p := range soakPlayerNames {
		if !m.playerControlledActor[p] {
			controllerName = p
			break
		}
	}
	var controllerID string
	if controllerName != "" {
		controllerID = ids[controllerName]
	}

	// EVERY GENERATED ACTOR SAYS WHAT IT IS, because since 2026-08-24 add_actor
	// refuses one that does not (gateway validateAddActor) — a soak issuing the
	// refused shape would spend its whole run failing on its own setup, exactly
	// as planPendingGrant's own comment says of the grant.
	//
	// The value follows the INTENTION recorded just above rather than a
	// constant: an actor this run means to hand to a player is that player's
	// character, and every other one is an NPC the DM or agent runs. Both
	// values therefore appear in every run of any length, which a fixed choice
	// would not give.
	// Named actorKind, not kind: soakStep has its OWN `kind` field two lines
	// below (the action bucket), and two unrelated meanings of the word in one
	// expression is how a reader mis-attributes both.
	actorKind := vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	if controllerName != "" {
		actorKind = vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
	}
	actor := &vttv1.Actor{ActorId: id, Name: id, Kind: actorKind, TeamId: soakTeam}
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{Actor: actor}}}
	return soakStep{issuer: issuer, cmd: cmd, kind: actionAddActor, apply: func(int64) {
		m.actors = append(m.actors, id)
		m.actorController[id] = ""
		if controllerName == "" {
			return
		}
		// Marked ATTEMPTED here rather than when the grant lands, which is
		// what this flag has always meant: a missing id degrades that one
		// player's ownership coverage instead of starving the other of a turn.
		m.playerControlledActor[controllerName] = true
		if controllerID == "" {
			return
		}
		m.pendingGrant = &soakGrant{issuer: issuer, actorID: id,
			controllerName: controllerName, controllerID: controllerID}
	}}
}

// planPendingGrant issues the grant an earlier addActor owes, if any.
//
// THE KIND IS PARTY_MEMBER because that is what these actors ARE: the soak
// hands them to a PLAYER to drive, and everything downstream of this
// (planMoveOwn, the players-only-move-own invariant) treats them as that
// player's character. Stating it is not optional — the server refuses a grant
// that says nothing (gateway validateGrantActorControl) — and a soak issuing
// the refused shape would spend its whole run failing on its own setup.
//
// It takes no rng and clears the slot BEFORE returning, so the same seed
// produces the same sequence and no grant can be issued twice.
func (m *soakModel) planPendingGrant() (soakStep, bool) {
	g := m.pendingGrant
	if g == nil {
		return soakStep{}, false
	}
	m.pendingGrant = nil
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{
		GrantActorControl: &vttv1.GrantActorControl{
			ActorId: g.actorID, ParticipantId: g.controllerID,
			Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		}}}
	return soakStep{issuer: g.issuer, cmd: cmd, kind: actionAddActor, apply: func(int64) {
		m.actorController[g.actorID] = g.controllerName
	}}, true
}

func (m *soakModel) planPlaceToken(rng *rand.Rand) soakStep {
	m.tokenN++
	id := fmt.Sprintf("soak-tok-%d", m.tokenN)
	issuer := pickDMOrAgent(rng)
	scene := m.scenes[rng.Intn(len(m.scenes))]
	actor := m.actors[rng.Intn(len(m.actors))]
	// #nosec G115 -- rng.Intn(50) is bounded to 0..49; int32 cannot overflow.
	x, y := int32(rng.Intn(50)), int32(rng.Intn(50))
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{PlaceToken: &vttv1.PlaceToken{
		TokenId: id, SceneId: scene, ActorId: actor, Position: &vttv1.GridPosition{X: x, Y: y},
	}}}
	return soakStep{issuer: issuer, cmd: cmd, kind: actionPlaceToken, apply: func(int64) {
		m.tokenIDs = append(m.tokenIDs, id)
		m.tokenActor[id] = actor
		m.tokenPos[id] = [2]int32{x, y}
	}}
}

// tokensControlledBy returns every token whose actor's controller is
// exactly player — the player-ownership-restricted eligibility pool
// moveOwn and deniedAttempt both read from (in opposite senses).
func (m *soakModel) tokensControlledBy(player string) []string {
	var out []string
	for _, tok := range m.tokenIDs {
		if m.actorController[m.tokenActor[tok]] == player {
			out = append(out, tok)
		}
	}
	return out
}

// planMoveOwn picks uniformly among every currently-eligible (issuer,
// token-pool) pair — dm/agent (any token, no ownership restriction — only
// RolePlayer is ownership-checked, gateway/authz.go's Authorize) and each
// player with at least one controlled token — then a token from that pool.
// Returns ok=false when no participant has anything eligible to move yet
// (no tokens exist at all).
func (m *soakModel) planMoveOwn(rng *rand.Rand) (soakStep, bool) {
	type pool struct {
		issuer string
		tokens []string
	}
	var options []pool
	if len(m.tokenIDs) > 0 {
		options = append(options, pool{soakDM, m.tokenIDs}, pool{soakAgent, m.tokenIDs})
	}
	for _, p := range soakPlayerNames {
		if toks := m.tokensControlledBy(p); len(toks) > 0 {
			options = append(options, pool{p, toks})
		}
	}
	if len(options) == 0 {
		return soakStep{}, false
	}
	choice := options[rng.Intn(len(options))]
	tok := choice.tokens[rng.Intn(len(choice.tokens))]
	// #nosec G115 -- rng.Intn(int(SoakMapGridSize)) is bounded to
	// 0..SoakMapGridSize-1; int32 cannot overflow.
	//
	// Bounded to the scene's OWN size, not an arbitrary wider range: every
	// soak scene comes from a pool map that is SoakMapGridSize square, and
	// since Task 6 a coordinate outside it is a real, gateway-enforced
	// "outside the grid" refusal for a player-issued move
	// (engine.State.Blocked). Drawing outside that range would make moveOwn an
	// accidental second source of denial. Every square of every pool map is
	// FLOOR, chosen precisely so that terrain is never a reason a move is
	// refused — so bounds are the only way moveOwn could ever be blocked, and
	// a well-formed client never sends a destination its own scene cannot
	// contain.
	x, y := int32(rng.Intn(int(SoakMapGridSize))), int32(rng.Intn(int(SoakMapGridSize)))
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{MoveToken: &vttv1.MoveTokenRequest{
		TokenId: tok, To: &vttv1.GridPosition{X: x, Y: y},
	}}}
	return soakStep{issuer: choice.issuer, cmd: cmd, kind: actionMoveOwn, apply: func(int64) {
		m.tokenPos[tok] = [2]int32{x, y}
	}}, true
}

func (m *soakModel) planSessionChurn(rng *rand.Rand) soakStep {
	issuer := pickDMOrAgent(rng)
	if !m.sessionOpen {
		cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_StartSession{StartSession: &vttv1.StartSession{Name: "soak-session"}}}
		return soakStep{issuer: issuer, cmd: cmd, kind: actionSessionChurn, apply: func(int64) { m.sessionOpen = true }}
	}
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_EndSession{EndSession: &vttv1.EndSession{}}}
	return soakStep{issuer: issuer, cmd: cmd, kind: actionSessionChurn, apply: func(int64) { m.sessionOpen = false }}
}

// planDeniedAttempt picks a random player and a token NOT controlled by
// them (an NPC token, or the OTHER player's token) and issues a moveToken
// as that player — the deliberate authz-denied 5% (task-5-brief.md):
// asserted ok=false + no broadcast by RunSoak's caller, never actually
// applied to the model. Returns ok=false when no such (player, foreign
// token) pairing exists yet.
func (m *soakModel) planDeniedAttempt(rng *rand.Rand) (soakStep, bool) {
	player := soakPlayerNames[rng.Intn(len(soakPlayerNames))]
	var candidates []string
	for _, tok := range m.tokenIDs {
		if m.actorController[m.tokenActor[tok]] != player {
			candidates = append(candidates, tok)
		}
	}
	if len(candidates) == 0 {
		return soakStep{}, false
	}
	tok := candidates[rng.Intn(len(candidates))]
	// #nosec G115 -- rng.Intn(50) is bounded to 0..49; int32 cannot overflow.
	x, y := int32(rng.Intn(50)), int32(rng.Intn(50))
	cmd := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{MoveToken: &vttv1.MoveTokenRequest{
		TokenId: tok, To: &vttv1.GridPosition{X: x, Y: y},
	}}}
	return soakStep{issuer: player, cmd: cmd, kind: actionDeniedAttempt, wantDenied: true, apply: func(int64) {}}, true
}

// settle waits, bounded by timeout, until every name's history has stopped
// growing for a whole quiet window. Use it for a log seat only: a world seat's
// sequence wait (waitAllCaughtUp) names the envelope it waits for, and a log
// seat has none to name. A seat that never goes quiet is busy, not broken.
func (h *soakHistories) settle(names []string, quiet, timeout time.Duration) {
	if len(names) == 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for {
		before := h.lengths()
		time.Sleep(quiet)
		after := h.lengths()
		stable := true
		for _, n := range names {
			if after[n] != before[n] {
				stable = false
				break
			}
		}
		if stable || !time.Now().Before(deadline) {
			return
		}
	}
}
