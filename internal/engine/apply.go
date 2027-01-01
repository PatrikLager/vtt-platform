package engine

import (
	"errors"
	"fmt"
	"maps"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

var ErrUnknownVariant = errors.New("engine: unknown event variant")

// ErrSceneExists is the duplicate-scene refusal's tail, named so a caller can
// recognise it without matching on prose. Keep it the tail: client/src/wire.ts
// and client/test/app.test.ts quote the whole `engine: scene %q already exists`.
// Add no pre-check in handleLoadMap: the fold is the backstop
// TestLoadMapDoubleLoadCollisionRejectedCleanNotPoisoned proves.
var ErrSceneExists = errors.New("already exists")

// Inclusive byte bounds on an event's free text (SPEC-018). Never lower one: a
// log that folded under the old bound would stop folding.
const (
	maxNoteKeyBytes   = 128
	maxNoteTitleBytes = 256
	maxTextBytes      = 8192 // 8 KiB (SPEC-018)
	// maxNarrationAsBytes caps the narration speaker label the same way
	// NoteUpserted.Title is capped (256 B). Merge-gate MUST-FIX, overturning
	// the task-level "deliberate" ruling: `as` was otherwise the one
	// participant-writable world-layer field with no cap of its own,
	// leaving its effective bound resting silently on coder/websocket's
	// unpinned ~32 KiB default read limit — append-only permanence means
	// that posture has to be owned by the fold before any live log exists,
	// not inherited from a third-party default nobody pinned.
	maxNarrationAsBytes = 256
	maxMoveReasonBytes  = 256
	maxNameBytes        = 256
	maxIDBytes          = 128
)

// Apply advances st by one event. It validates BEFORE mutating: any error
// return leaves st unchanged. AttackRolled, AbilityUsed, NarrationAdded, and
// AdventureLoaded are deliberate no-ops here (spec §5; world-layer spec §4 for
// NarrationAdded — the feed IS the log, read via the existing event streams;
// adventure-format spec §3 for AdventureLoaded — AbilityUsed's pattern,
// meaning arrives via the other events in the same Compile batch,
// internal/adventure).
// Complexity: one switch over every event type. ADR-003 mandates a SINGLE
// fold, so this is dispatch breadth, not tangled logic — splitting it into
// per-event helpers would scatter the very thing ADR-003 exists to keep in
// one place.
//
//nolint:gocyclo
func Apply(st *State, env *vttv1.Envelope) error {
	switch p := env.Payload.(type) {
	case *vttv1.Envelope_SessionStarted:
		if st.openSession() >= 0 {
			return fmt.Errorf("engine: session already open")
		}
		if len(p.SessionStarted.Name) > maxNameBytes {
			return fmt.Errorf("engine: session name must be at most %d bytes, got %d", maxNameBytes, len(p.SessionStarted.Name))
		}
		if len(env.SessionId) == 0 || len(env.SessionId) > maxIDBytes {
			return fmt.Errorf("engine: session id must be 1-%d bytes, got %d", maxIDBytes, len(env.SessionId))
		}
		st.Sessions = append(st.Sessions, Session{
			ID: env.SessionId, Name: p.SessionStarted.Name, StartSeq: env.Sequence,
		})
		return nil

	case *vttv1.Envelope_SessionEnded:
		i := st.openSession()
		if i < 0 {
			return fmt.Errorf("engine: no open session to end")
		}
		st.Sessions[i].EndSeq = env.Sequence
		return nil

	case *vttv1.Envelope_SceneCreated:
		sc := p.SceneCreated
		if len(sc.SceneId) == 0 || len(sc.SceneId) > maxIDBytes {
			return fmt.Errorf("engine: scene id must be 1-%d bytes, got %d", maxIDBytes, len(sc.SceneId))
		}
		if _, dup := st.Scenes[sc.SceneId]; dup {
			return fmt.Errorf("engine: scene %q %w", sc.SceneId, ErrSceneExists)
		}
		if len(sc.Name) > maxNameBytes {
			return fmt.Errorf("engine: scene name must be at most %d bytes, got %d", maxNameBytes, len(sc.Name))
		}
		// Translate the wire terrain into the engine's own Tile/SceneObject
		// (state.go): Tiles/Objects may be empty here — an old-style
		// SceneCreated with neither is legal (Patrik's ruling 2026-08-13) —
		// and both loops below are no-ops on a nil/empty map or slice, so no
		// special case is needed for "no terrain".
		tiles := make(map[string]Tile, len(sc.Tiles))
		for k, t := range sc.Tiles {
			tiles[k] = Tile{Kind: t.GetKind(), Material: t.GetMaterial(), Art: t.GetArt()}
		}
		objects := make([]SceneObject, 0, len(sc.Objects))
		objectIDs := make(map[string]bool, len(sc.Objects))
		for _, o := range sc.Objects {
			if n := len(o.GetObjectId()); n == 0 || n > maxIDBytes {
				return fmt.Errorf("engine: object id must be 1-%d bytes, got %d", maxIDBytes, n)
			}
			if objectIDs[o.GetObjectId()] {
				return fmt.Errorf("engine: object %q appears twice in scene %q", o.GetObjectId(), sc.SceneId)
			}
			objectIDs[o.GetObjectId()] = true
			objects = append(objects, SceneObject{
				ObjectID: o.GetObjectId(), Kind: o.GetKind(),
				X: o.GetAt().GetX(), Y: o.GetAt().GetY(),
				Width: o.GetWidth(), Height: o.GetHeight(),
				RotationDegrees: o.GetRotationDegrees(),
				BlocksSight:     o.GetBlocksSight(), BlocksMove: o.GetBlocksMove(),
				Art: o.GetArt(),
			})
		}
		st.Scenes[sc.SceneId] = Scene{
			ID: sc.SceneId, Name: sc.Name,
			GridWidth: sc.GridWidth, GridHeight: sc.GridHeight,
			Tiles: tiles, Objects: objects,
			// Doors start CLOSED: a door whose state was never recorded is
			// shut (spec §6; the fail-closed direction — a door wrongly shut
			// is a puzzle, a door wrongly open is an ambush that does not
			// happen). Initialised empty rather than nil so the DoorOpened
			// arm below can always write into it.
			OpenDoors: map[string]bool{},
		}
		return nil

	case *vttv1.Envelope_ActorAdded:
		a := p.ActorAdded.Actor
		if a == nil || a.ActorId == "" {
			return fmt.Errorf("engine: actor_added requires an actor with an id")
		}
		if len(a.ActorId) > maxIDBytes {
			return fmt.Errorf("engine: actor id must be at most %d bytes, got %d", maxIDBytes, len(a.ActorId))
		}
		if _, dup := st.Actors[a.ActorId]; dup {
			return fmt.Errorf("engine: actor %q already exists", a.ActorId)
		}
		// Refuse an actor created holding a controller, by controller_id or by
		// any controller_ids entry, an empty string included: only
		// ActorControlGranted confers control (SPEC-013). validateAddActor
		// refuses the command; this refuses the event.
		if a.GetControllerId() != "" || len(a.GetControllerIds()) > 0 {
			return fmt.Errorf("engine: actor_added: actor %q declares a controller — creating an "+
				"actor does not hand it to anyone; control is conferred by actor_control_granted, "+
				"which also declares what the actor is", a.ActorId)
		}
		if len(a.Name) > maxNameBytes {
			return fmt.Errorf("engine: actor name must be at most %d bytes, got %d", maxNameBytes, len(a.Name))
		}
		if len(a.GetModuleId()) > maxIDBytes {
			return fmt.Errorf("engine: module id must be at most %d bytes, got %d", maxIDBytes, len(a.GetModuleId()))
		}
		if n, ok := keyLength(a.GetResources()); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: resource name must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n, ok := keyLength(a.GetAttributes()); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: attribute name must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		// VTT-1421
		if n, ok := keyLength(a.GetCategories()); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: category name must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n, ok := keyLength(categoryWords(a)); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: category value must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n, ok := keyLength(a.GetPerValue()); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: per-value name must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n, ok := keyLength(perValueWords(a)); ok && (n == 0 || n > maxIDBytes) {
			return fmt.Errorf("engine: per-value word must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if _, empty := a.GetReferences()[""]; empty {
			return fmt.Errorf("engine: actor_added: actor %q holds a reference with an empty id", a.ActorId)
		}
		stored := proto.Clone(a).(*vttv1.Actor)
		st.Actors[a.ActorId] = stored
		return nil

	case *vttv1.Envelope_ActorControlGranted:
		g := p.ActorControlGranted
		actor, err := controlTarget(st, g.GetActorId(), g.GetParticipantId(), "actor_control_granted")
		if err != nil {
			return err
		}
		// THE GRANT DECLARES WHAT THE ACTOR IS (visibility spec §5.1, revised
		// 2026-08-23), and it does so BEFORE the idempotency check below.
		// Idempotency is a rule about the CONTROL SET — do not duplicate a
		// controller — and returning early would silently swallow a standing
		// change stated in the same breath: charm the goblin the agent is
		// already running and its kind must move even though its controller
		// does not.
		//
		// The write is CONDITIONAL, and that is the load-bearing half. A grant
		// that says nothing says nothing; it does not say UNSPECIFIED. An
		// unconditional write would reset a declared kind to UNSPECIFIED on
		// replay, which since §5.1's migration rule was deleted (2026-08-24)
		// means NOT A PARTY MEMBER — so a re-grant that said nothing would
		// silently drop a character off its own party's roster, and a declared
		// monster would stop being one anybody had declared. The command
		// boundary refuses a kindless grant outright (internal/gateway's
		// validateGrantActorControl); the fold's job is to keep the log's own
		// words, and "said nothing" is not "said UNSPECIFIED".
		if g.GetKind() != vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED {
			actor.Kind = g.GetKind()
		}
		for _, id := range actor.GetControllerIds() {
			if id == g.GetParticipantId() {
				return nil // idempotent: already controls it
			}
		}
		actor.ControllerIds = append(actor.ControllerIds, g.GetParticipantId())
		mirrorControl(actor)
		return nil

	case *vttv1.Envelope_ActorControlRevoked:
		r := p.ActorControlRevoked
		actor, err := controlTarget(st, r.GetActorId(), r.GetParticipantId(), "actor_control_revoked")
		if err != nil {
			return err
		}
		// KIND IS DELIBERATELY UNTOUCHED HERE (visibility spec §5.1's second
		// rule). A player leaving the table does not turn their character into
		// a monster: revocation reassigns CONTROL, and control and standing
		// are independent — which is what lets an agent play a party member
		// and a person play a monster without either being a special case.
		// "Revoke tidies up after itself" is the plausible-looking wrong thing
		// to write here, and its consequence is silent: the character simply
		// stops being on the party's roster the next time they turn a corner.
		// Pinned by TestRevokingControlLeavesAPartyMemberAPartyMember.
		//
		// A fresh slice rather than the in-place [:0] trick: sets here are one
		// to three elements, so the allocation is free, and aliasing the
		// backing array would corrupt any caller holding the old slice across
		// this Apply. Nothing does today — every escape path proto.Clones —
		// but that is a property of today's callers, not of this code.
		kept := make([]string, 0, len(actor.GetControllerIds()))
		for _, id := range actor.GetControllerIds() {
			if id != r.GetParticipantId() {
				kept = append(kept, id)
			}
		}
		actor.ControllerIds = kept
		mirrorControl(actor)
		return nil

	case *vttv1.Envelope_ResourceAdded:
		ra := p.ResourceAdded
		if n := len(ra.GetResource()); n == 0 || n > maxIDBytes {
			return fmt.Errorf("engine: resource name must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if ra.GetValue() == nil {
			return fmt.Errorf("engine: resource_added requires a value")
		}
		actor, ok := st.Actors[ra.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: resource_added names unknown actor %q", ra.GetActorId())
		}
		if _, held := actor.GetResources()[ra.GetResource()]; held {
			return fmt.Errorf("engine: actor %q already holds resource %q", ra.GetActorId(), ra.GetResource())
		}
		res := maps.Clone(actor.GetResources())
		if res == nil {
			res = map[string]*vttv1.Resource{}
		}
		res[ra.GetResource()] = &vttv1.Resource{
			Current: ra.GetValue().GetCurrent(), Max: ra.GetValue().GetMax(), Min: ra.GetValue().GetMin()}
		actor.Resources = res
		return nil

	case *vttv1.Envelope_ResourceRemoved:
		rr := p.ResourceRemoved
		actor, ok := st.Actors[rr.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: resource_removed names unknown actor %q", rr.GetActorId())
		}
		if _, held := actor.GetResources()[rr.GetResource()]; !held {
			return fmt.Errorf("engine: actor %q does not hold resource %q", rr.GetActorId(), rr.GetResource())
		}
		res := maps.Clone(actor.GetResources())
		delete(res, rr.GetResource())
		actor.Resources = res
		return nil

	case *vttv1.Envelope_ReferenceAdded:
		ra := p.ReferenceAdded
		if ra.GetReferenceId() == "" {
			return fmt.Errorf("engine: reference_added requires a reference id")
		}
		if ra.GetReference() == nil {
			return fmt.Errorf("engine: reference_added requires a reference")
		}
		actor, ok := st.Actors[ra.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: reference_added names unknown actor %q", ra.GetActorId())
		}
		if _, held := actor.GetReferences()[ra.GetReferenceId()]; held {
			return fmt.Errorf("engine: actor %q already holds reference %q", ra.GetActorId(), ra.GetReferenceId())
		}
		// Write a fresh map, as the resource arms do: a caller may hold the old one.
		refs := maps.Clone(actor.GetReferences())
		if refs == nil {
			refs = map[string]*vttv1.Reference{}
		}
		r := ra.GetReference()
		// Copy every field of Reference here: one the contract gains is dropped otherwise.
		refs[ra.GetReferenceId()] = &vttv1.Reference{
			EntryId: r.GetEntryId(), Place: r.GetPlace(), State: r.GetState(), Tally: r.Tally}
		actor.References = refs
		return nil

	case *vttv1.Envelope_ReferenceRemoved:
		rr := p.ReferenceRemoved
		actor, ok := st.Actors[rr.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: reference_removed names unknown actor %q", rr.GetActorId())
		}
		if _, held := actor.GetReferences()[rr.GetReferenceId()]; !held {
			return fmt.Errorf("engine: actor %q does not hold reference %q", rr.GetActorId(), rr.GetReferenceId())
		}
		refs := maps.Clone(actor.GetReferences())
		delete(refs, rr.GetReferenceId())
		actor.References = refs
		return nil

	case *vttv1.Envelope_ReferenceChanged:
		rc := p.ReferenceChanged
		actor, ok := st.Actors[rc.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: reference_changed names unknown actor %q", rc.GetActorId())
		}
		was, held := actor.GetReferences()[rc.GetReferenceId()]
		if !held {
			return fmt.Errorf("engine: actor %q does not hold reference %q", rc.GetActorId(), rc.GetReferenceId())
		}
		// Write a fresh map and a fresh reference: a caller may hold either.
		refs := maps.Clone(actor.GetReferences())
		// Copy every field of Reference here: one the contract gains is dropped otherwise.
		refs[rc.GetReferenceId()] = &vttv1.Reference{
			EntryId: was.GetEntryId(), Place: rc.GetPlace(), State: rc.GetState(), Tally: rc.Tally}
		actor.References = refs
		return nil

	case *vttv1.Envelope_TokenPlaced:
		tp := p.TokenPlaced
		if len(tp.TokenId) == 0 || len(tp.TokenId) > maxIDBytes {
			return fmt.Errorf("engine: token id must be 1-%d bytes, got %d", maxIDBytes, len(tp.TokenId))
		}
		if _, dup := st.Tokens[tp.TokenId]; dup {
			return fmt.Errorf("engine: token %q already exists", tp.TokenId)
		}
		if _, ok := st.Scenes[tp.SceneId]; !ok {
			return fmt.Errorf("engine: token placed in unknown scene %q", tp.SceneId)
		}
		if _, ok := st.Actors[tp.ActorId]; !ok {
			return fmt.Errorf("engine: token placed for unknown actor %q", tp.ActorId)
		}
		if tp.Position == nil {
			return fmt.Errorf("engine: token placed without position")
		}
		st.Tokens[tp.TokenId] = Token{
			ID: tp.TokenId, SceneID: tp.SceneId, ActorID: tp.ActorId,
			X: tp.Position.X, Y: tp.Position.Y,
			Name: tp.Name, Notes: tp.Notes, GMName: tp.GmName, GMNotes: tp.GmNotes,
		}
		return nil

	case *vttv1.Envelope_TokenDescribed:
		td := p.TokenDescribed
		tok, ok := st.Tokens[td.TokenId]
		if !ok {
			return fmt.Errorf("engine: described unknown token %q", td.TokenId)
		}
		tok.Name, tok.Notes, tok.GMName, tok.GMNotes = td.Name, td.Notes, td.GmName, td.GmNotes
		st.Tokens[td.TokenId] = tok
		return nil

	case *vttv1.Envelope_TokenMoved:
		tm := p.TokenMoved
		tok, ok := st.Tokens[tm.TokenId]
		if !ok {
			return fmt.Errorf("engine: moved unknown token %q", tm.TokenId)
		}
		if tm.To == nil {
			return fmt.Errorf("engine: token move without destination")
		}
		if len(tm.Reason) > maxMoveReasonBytes {
			return fmt.Errorf("engine: move reason must be at most %d bytes, got %d", maxMoveReasonBytes, len(tm.Reason))
		}
		if len(tm.SceneId) == 0 || len(tm.SceneId) > maxIDBytes {
			return fmt.Errorf("engine: move scene id must be 1-%d bytes, got %d", maxIDBytes, len(tm.SceneId))
		}
		tok.X, tok.Y = tm.To.X, tm.To.Y
		st.Tokens[tm.TokenId] = tok
		return nil

	case *vttv1.Envelope_TokenRemoved:
		// Takes a piece off the board (retraction-leaves spec §5.1): "no
		// longer part of the world going forward", never "this never
		// happened".
		//
		// NOT TokenHidden (that arm below). The narrow, true claim: no
		// COMMAND produces TokenHidden, so it never reaches this switch FROM
		// THE LOG — production Apply only ever folds real log events, which
		// structurally excludes it. That arm's own comment explains why it
		// stays TOLERANT of a re-sent hide rather than refusing one, which
		// is a fact about the PROJECTED streams this same Apply also folds
		// (TestAProjectedStreamFoldsCleanly and its siblings) — it IS
		// reached there, just never from a real campaign log. TokenRemoved
		// has no such exemption: it is a real, log-carrying event, and this
		// arm deletes the token from every fold's state permanently, for
		// everyone.
		//
		// The error wording DELIBERATELY MATCHES TokenMoved's own unknown-
		// token error above ("moved" -> "removed"), per Task 8 of
		// docs/superpowers/plans/2026-08-31-retraction-leaves.md: an unknown
		// token must fail in the words the codebase already uses for one.
		tr := p.TokenRemoved
		if _, ok := st.Tokens[tr.TokenId]; !ok {
			return fmt.Errorf("engine: removed unknown token %q", tr.TokenId)
		}
		delete(st.Tokens, tr.TokenId)
		return nil

	case *vttv1.Envelope_ActorRemoved:
		// Takes an actor out of the world (retraction-leaves spec §5.2), the
		// same rule TokenRemoved states one level down: "no longer part of
		// the world going forward", never "this never happened". The log
		// keeps every ActorAdded, grant and ability the actor ever had.
		//
		// IT REMOVES THE ACTOR AND NOTHING ELSE — in particular it does NOT
		// remove that actor's tokens, and it must not. Taking them off the
		// board is the COMMAND's job: remove_actor emits one TokenRemoved per
		// token, in token-id order, ahead of this event, as one batch
		// (internal/gateway's handleRemoveActor). Cascading here as well would
		// put the same rule in two places and make the batch do the work
		// twice.
		//
		// SO IT REFUSES INSTEAD, which is the other half of the same
		// decision and is what makes that batch's atomicity mean something.
		// Both folds reject a token whose actor they do not know
		// (this switch's own Envelope_TokenPlaced arm, client/src/fold.ts's
		// tokenPlaced arm),
		// so an ActorRemoved that left a token standing would leave a world
		// whose own introductions no longer fold — and through
		// client/src/session.ts's re-fold-the-whole-log-on-every-event that is
		// a permanent client freeze. The gateway builds its batch from a
		// SNAPSHOT and campaign.AppendBatch takes the lock afterwards, so a
		// place_token landing in between would otherwise append exactly that;
		// AppendBatch validates by folding, so this refusal turns the race
		// into a clean rejection of the whole batch. Pinned by
		// TestActorRemovedRefusesWhileOneOfItsTokensStillStands and by
		// TestAnOutOfOrderRemovalBatchIsRejectedWhole (internal/gateway).
		//
		// THE FIRST TOKEN IN ID ORDER is named, not whichever the map hands
		// back first: Go randomises map iteration, and an error message that
		// changes between runs cannot be asserted on and cannot be read twice
		// the same way.
		ar := p.ActorRemoved
		if _, ok := st.Actors[ar.ActorId]; !ok {
			return fmt.Errorf("engine: removed unknown actor %q", ar.ActorId)
		}
		standing := ""
		for id, tok := range st.Tokens {
			if tok.ActorID == ar.ActorId && (standing == "" || id < standing) {
				standing = id
			}
		}
		if standing != "" {
			return fmt.Errorf("engine: actor %q still has token %q on the board — "+
				"a token cannot outlive its actor", ar.ActorId, standing)
		}
		delete(st.Actors, ar.ActorId)
		// AND ITS CONDITIONS, which is a CONSEQUENCE of the actor leaving and
		// not a second cascade. st.Conditions is keyed by actor id and holds
		// facts ABOUT the actor, exactly as vttv1.Actor.ControllerIds does —
		// they live in a sibling map for storage reasons only, and no event
		// addresses one independently of its actor. Leaving them behind is not
		// untidiness but a freeze: this same arm lets the id come back (the
		// ActorAdded duplicate check reads the CURRENT world), and a ghost
		// condition makes the first ConditionApplied on the new actor a
		// duplicate, which both folds refuse. Pinned by
		// TestActorRemovedTakesItsConditionsWithIt.
		delete(st.Conditions, ar.ActorId)
		return nil

	case *vttv1.Envelope_DoorOpened:
		do := p.DoorOpened
		sc, ok := st.Scenes[do.SceneId]
		if !ok {
			return fmt.Errorf("engine: door opened in unknown scene %q", do.SceneId)
		}
		if do.At == nil {
			return fmt.Errorf("engine: door opened without position")
		}
		if _, ok := st.Actors[do.ActorId]; do.ActorId != "" && !ok {
			return fmt.Errorf("engine: door opened names unknown actor %q", do.ActorId)
		}
		// OpenDoors is non-nil for any Scene the SceneCreated arm above
		// built, but not every Scene in st.Scenes went through that arm:
		// synthetic test tooling (internal/rules/conformance/conformance.go,
		// semgrep-exempted as state that never becomes a real campaign)
		// assigns Scene{} literals straight into st.Scenes, leaving
		// OpenDoors nil. Writing to a nil map panics, and Apply's own
		// promise is "validates BEFORE mutating" — a bad or unusual event
		// should error, not crash the process folding every event in the
		// log. Lazily initialising here closes that gap without touching
		// the exempted package.
		if sc.OpenDoors == nil {
			sc.OpenDoors = map[string]bool{}
		}
		sc.OpenDoors[gridKey(do.At.GetX(), do.At.GetY())] = true
		// sc is a local copy of the Scene struct. When OpenDoors was already
		// non-nil, its map header aliases the same backing map stored in
		// st.Scenes[do.SceneId], so the write above would have reached live
		// state either way — but the guard just above can hand sc a BRAND
		// NEW map, which exists only in this local copy until written back.
		// Writing back unconditionally means correctness never depends on
		// which of those two cases just happened.
		st.Scenes[do.SceneId] = sc
		return nil

	case *vttv1.Envelope_DoorClosed:
		dc := p.DoorClosed
		sc, ok := st.Scenes[dc.SceneId]
		if !ok {
			return fmt.Errorf("engine: door closed in unknown scene %q", dc.SceneId)
		}
		if dc.At == nil {
			return fmt.Errorf("engine: door closed without position")
		}
		if _, ok := st.Actors[dc.ActorId]; dc.ActorId != "" && !ok {
			return fmt.Errorf("engine: door closed names unknown actor %q", dc.ActorId)
		}
		// Go's delete() is a documented no-op on a nil map, so this guard
		// does not fix a crash the way DoorOpened's does — but it is added
		// for the same reason both arms now document the same invariant: a
		// reader of one arm should not need to recall a delete-on-nil
		// subtlety to trust that OpenDoors is safe to use after Apply
		// returns nil, and a later edit to this arm (e.g. switching from
		// delete to an explicit false) would silently reintroduce the panic
		// without it.
		if sc.OpenDoors == nil {
			sc.OpenDoors = map[string]bool{}
		}
		// delete rather than set-false: it restores the "never toggled"
		// state exactly, so a door that is closed either because it was
		// just shut or because it was never touched reads identically.
		delete(sc.OpenDoors, gridKey(dc.At.GetX(), dc.At.GetY()))
		st.Scenes[dc.SceneId] = sc // see DoorOpened's comment above
		return nil

	case *vttv1.Envelope_AttackRolled:
		return nil // testimony, not state — rules meaning arrives in sub-project 5

	case *vttv1.Envelope_AbilityUsed:
		if len(p.AbilityUsed.AbilityId) == 0 || len(p.AbilityUsed.AbilityId) > maxIDBytes {
			return fmt.Errorf("engine: ability id must be 1-%d bytes, got %d", maxIDBytes, len(p.AbilityUsed.AbilityId))
		}
		return nil // testimony, not state — meaning arrives via the ResourceChanged/ConditionApplied/ConditionRemoved events in the same batch (ruleset-interpreter spec §3)

	case *vttv1.Envelope_UseAsked:
		return openQuestion(st, p.UseAsked)

	case *vttv1.Envelope_UseReplied:
		return replyToQuestion(st, p.UseReplied)

	case *vttv1.Envelope_UseBrokenOff:
		return closeQuestion(st, p.UseBrokenOff.GetUseId())

	case *vttv1.Envelope_QuestionClosed:
		return closeQuestion(st, p.QuestionClosed.GetUseId())

	case *vttv1.Envelope_AdventureLoaded:
		if len(p.AdventureLoaded.AdventureId) == 0 || len(p.AdventureLoaded.AdventureId) > maxIDBytes {
			return fmt.Errorf("engine: adventure id must be 1-%d bytes, got %d", maxIDBytes, len(p.AdventureLoaded.AdventureId))
		}
		if len(p.AdventureLoaded.Name) > maxNameBytes {
			return fmt.Errorf("engine: adventure name must be at most %d bytes, got %d", maxNameBytes, len(p.AdventureLoaded.Name))
		}
		return nil // testimony, not state — AbilityUsed's pattern: the compile batch's FIRST event, meaning arrives via the SceneCreated/ActorAdded/TokenPlaced/NoteUpserted/NarrationAdded events that follow it in the same batch (adventure-format spec §3, internal/adventure's Compile)

	case *vttv1.Envelope_RulesetNamed:
		rn := p.RulesetNamed
		if n := len(rn.GetRulesetId()); n == 0 || n > maxIDBytes {
			return fmt.Errorf("engine: ruleset id must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n := len(rn.GetVersion()); n == 0 || n > maxIDBytes {
			return fmt.Errorf("engine: ruleset version must be 1-%d bytes, got %d", maxIDBytes, n)
		}
		if n := len(rn.GetName()); n == 0 || n > maxNameBytes {
			return fmt.Errorf("engine: ruleset name must be 1-%d bytes, got %d", maxNameBytes, n)
		}
		st.RulesetID, st.RulesetVersion, st.RulesetName = rn.GetRulesetId(), rn.GetVersion(), rn.GetName()
		return nil

	case *vttv1.Envelope_TeamAdded:
		return addTeam(st, p.TeamAdded)

	case *vttv1.Envelope_StanceChanged:
		sc := p.StanceChanged
		for _, id := range []string{sc.GetTeamA(), sc.GetTeamB()} {
			if _, ok := st.Teams[id]; !ok {
				return fmt.Errorf("engine: stance changed for team %q, which is not held", id)
			}
		}
		if sc.GetTeamA() == sc.GetTeamB() {
			return fmt.Errorf("engine: stance changed for team %q toward itself", sc.GetTeamA())
		}
		if !IsStance(sc.GetStance()) {
			return fmt.Errorf("engine: stance changed for teams %q and %q names no stance", sc.GetTeamA(), sc.GetTeamB())
		}
		st.Teams[sc.GetTeamA()].Stances[sc.GetTeamB()] = sc.GetStance()
		st.Teams[sc.GetTeamB()].Stances[sc.GetTeamA()] = sc.GetStance()
		return nil

	case *vttv1.Envelope_ActorTeamChanged:
		// Refuse nothing of the team: a character log folds this naming a team
		// it does not hold, or none (SPEC-030).
		tc := p.ActorTeamChanged
		actor, ok := st.Actors[tc.GetActorId()]
		if !ok {
			return fmt.Errorf("engine: team changed for unknown actor %q", tc.GetActorId())
		}
		actor.TeamId = tc.GetTeamId()
		return nil

	case *vttv1.Envelope_ResourceChanged:
		rc := p.ResourceChanged
		actor, ok := st.Actors[rc.ActorId]
		if !ok {
			return fmt.Errorf("engine: resource changed for unknown actor %q", rc.ActorId)
		}
		res, ok := actor.Resources[rc.Resource]
		if !ok {
			return fmt.Errorf("engine: resource changed for unknown resource %q on actor %q", rc.Resource, rc.ActorId)
		}
		// Compute the clamp in int64 so int32 arithmetic can never wrap
		// before the floor/cap is applied: a hand-crafted event could
		// otherwise drive res.Current + rc.Delta past int32, wrap to a value
		// the floor pulls to 0 (or the cap accepts), and get accepted with a
		// dishonest new_value (spec §3; matches internal/rules' int32-bounded
		// emission so a legitimately-emitted event still verifies exactly).
		computed := int64(res.Current) + int64(rc.Delta)
		if computed < int64(res.Min) {
			computed = int64(res.Min)
		}
		if res.Max > 0 && computed > int64(res.Max) {
			computed = int64(res.Max)
		}
		// The interpreter computes the post-clamp value; the engine
		// verifies it here rather than trusting it, keeping the log's
		// testimony honest (spec §3).
		if computed != int64(rc.NewValue) {
			return fmt.Errorf("engine: resource %q on actor %q: event new_value %d does not match computed %d", rc.Resource, rc.ActorId, rc.NewValue, computed)
		}
		if came := computed - int64(res.Current); rc.Changed != nil && came != int64(rc.GetChanged()) {
			return fmt.Errorf("engine: resource %q on actor %q: event changed %d does not match computed %d", rc.Resource, rc.ActorId, rc.GetChanged(), came)
		}
		actor.Resources[rc.Resource] = &vttv1.Resource{Current: rc.NewValue, Max: res.Max, Min: res.Min}
		return nil

	case *vttv1.Envelope_ConditionApplied:
		ca := p.ConditionApplied
		if len(ca.ConditionId) == 0 || len(ca.ConditionId) > maxIDBytes {
			return fmt.Errorf("engine: condition id must be 1-%d bytes, got %d", maxIDBytes, len(ca.ConditionId))
		}
		if _, ok := st.Actors[ca.ActorId]; !ok {
			return fmt.Errorf("engine: condition applied for unknown actor %q", ca.ActorId)
		}
		for _, c := range st.Conditions[ca.ActorId] {
			if c.ID == ca.ConditionId {
				return fmt.Errorf("engine: condition %q already applied to actor %q", ca.ConditionId, ca.ActorId)
			}
		}
		st.Conditions[ca.ActorId] = append(st.Conditions[ca.ActorId], ActorCondition{
			ID: ca.ConditionId, Source: ca.Source, AppliedSeq: env.Sequence,
		})
		return nil

	case *vttv1.Envelope_NarrationAdded:
		na := p.NarrationAdded
		if len(na.Text) == 0 || len(na.Text) > maxTextBytes {
			return fmt.Errorf("engine: narration text must be 1-%d bytes, got %d", maxTextBytes, len(na.Text))
		}
		if len(na.As) > maxNarrationAsBytes {
			return fmt.Errorf("engine: narration as must be at most %d bytes, got %d", maxNarrationAsBytes, len(na.As))
		}
		if na.AnchorFromSeq < 0 || na.AnchorToSeq < 0 {
			return fmt.Errorf("engine: narration anchor sequence must not be negative (from %d, to %d)", na.AnchorFromSeq, na.AnchorToSeq)
		}
		// 0/0 is unanchored and valid; anchors are a range or absent, never
		// a half-range (spec §4).
		if na.AnchorFromSeq != 0 || na.AnchorToSeq != 0 {
			if na.AnchorFromSeq == 0 || na.AnchorToSeq == 0 {
				return fmt.Errorf("engine: narration anchor must set both anchor_from_seq and anchor_to_seq, or neither (got from %d, to %d)", na.AnchorFromSeq, na.AnchorToSeq)
			}
			if na.AnchorFromSeq > na.AnchorToSeq {
				return fmt.Errorf("engine: narration anchor_from_seq %d must not exceed anchor_to_seq %d", na.AnchorFromSeq, na.AnchorToSeq)
			}
			// Anchors point backward at recorded history, never forward at
			// or beyond the narrating event's own sequence.
			if na.AnchorToSeq >= env.Sequence {
				return fmt.Errorf("engine: narration anchor_to_seq %d must be before this event's own sequence %d", na.AnchorToSeq, env.Sequence)
			}
		}
		return nil // deliberate no-op — the feed IS the log (spec §4)

	case *vttv1.Envelope_WhisperAdded:
		w := p.WhisperAdded
		if len(w.Text) == 0 || len(w.Text) > maxTextBytes {
			return fmt.Errorf("engine: whisper text must be 1-%d bytes, got %d", maxTextBytes, len(w.Text))
		}
		for _, id := range w.ToActorIds {
			if _, ok := st.Actors[id]; !ok {
				return fmt.Errorf("engine: whisper names unknown actor %q", id)
			}
		}
		if _, ok := st.Actors[w.FromActorId]; w.FromActorId != "" && !ok {
			return fmt.Errorf("engine: whisper names unknown actor %q", w.FromActorId)
		}
		return nil

	case *vttv1.Envelope_NoteUpserted:
		nu := p.NoteUpserted
		if len(nu.Key) == 0 || len(nu.Key) > maxNoteKeyBytes {
			return fmt.Errorf("engine: note key must be 1-%d bytes, got %d", maxNoteKeyBytes, len(nu.Key))
		}
		if len(nu.Title) > maxNoteTitleBytes {
			return fmt.Errorf("engine: note title must be at most %d bytes, got %d", maxNoteTitleBytes, len(nu.Title))
		}
		if len(nu.Text) == 0 || len(nu.Text) > maxTextBytes {
			return fmt.Errorf("engine: note text must be 1-%d bytes, got %d", maxTextBytes, len(nu.Text))
		}
		st.Notes[nu.Key] = Note{Title: nu.Title, Text: nu.Text, UpdatedSeq: env.Sequence, Visibility: nu.Visibility}
		return nil

	case *vttv1.Envelope_NoteDeleted:
		nd := p.NoteDeleted
		if _, ok := st.Notes[nd.Key]; !ok {
			return fmt.Errorf("engine: note %q not present", nd.Key)
		}
		delete(st.Notes, nd.Key)
		return nil

	case *vttv1.Envelope_TokenHidden:
		// Tolerate a hide of a token already gone, as client/src/fold.ts's
		// mirror does: a re-sent hide is ordinary, and a strict fold throws on
		// every later re-fold (client/src/session.ts re-folds its whole log)
		// and freezes that viewer.
		delete(st.Tokens, p.TokenHidden.GetTokenId())
		return nil

	case *vttv1.Envelope_SceneSeen:
		ss := p.SceneSeen
		sc, ok := st.Scenes[ss.GetSceneId()]
		if !ok {
			return fmt.Errorf("engine: scene seen for unknown scene %q", ss.GetSceneId())
		}
		if sc.Tiles == nil {
			sc.Tiles = map[string]Tile{}
		}
		if sc.Explored == nil {
			sc.Explored = map[string]bool{}
		}
		// TWO FIELDS, TWO SOURCES, and they are no longer the same set. Visible
		// comes from ss.Visible — the server's own sight answer, which owes
		// nothing to terrain — and is REPLACED wholesale, because SceneSeen
		// carries the whole current visible set every time (spec §5). Explored
		// keeps unioning TILE keys: it is terrain remembered, and a square with
		// no terrain has nothing to remember and nothing to fog.
		//
		// It read `sc.Visible[key] = true` inside the tile loop until
		// 2026-08-22, which made "visible" mean "visible AND declares terrain"
		// and hid a player's own token on a scene with no tiles. The list is
		// turned into a set here rather than on the wire because a set has no
		// second axis (see the field's own comment in events.proto).
		//
		// EMPTY IS NOT NIL. A SceneSeen with no visible squares is the
		// projection reporting a scene gone dark, and it must leave an empty set
		// rather than the nil that means no projection ever arrived.
		// client/src/fold.ts's sceneSeen arm is the mirror of these lines.
		sc.Visible = make(map[string]bool, len(ss.GetVisible()))
		for _, sq := range ss.GetVisible() {
			sc.Visible[sq] = true
		}
		for key, ref := range ss.GetTiles() {
			sc.Tiles[key] = Tile{
				Kind: ref.GetKind(), Material: ref.GetMaterial(), Art: ref.GetArt(),
			}
			sc.Explored[key] = true
		}
		if objs := ss.GetObjects(); len(objs) > 0 {
			sc.Objects = mergeObjects(sc.Objects, objs)
		}
		st.Scenes[ss.GetSceneId()] = sc
		return nil

	case *vttv1.Envelope_ConditionRemoved:
		cr := p.ConditionRemoved
		if _, ok := st.Actors[cr.ActorId]; !ok {
			return fmt.Errorf("engine: condition removed for unknown actor %q", cr.ActorId)
		}
		list := st.Conditions[cr.ActorId]
		idx := -1
		for i, c := range list {
			if c.ID == cr.ConditionId {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("engine: condition %q not present on actor %q", cr.ConditionId, cr.ActorId)
		}
		st.Conditions[cr.ActorId] = append(list[:idx], list[idx+1:]...)
		return nil

	default:
		return fmt.Errorf("%w: %T", ErrUnknownVariant, env.Payload)
	}
}

// controlTarget resolves the actor a control event names (SPEC-018).
func controlTarget(st *State, actorID, participantID, event string) (*vttv1.Actor, error) {
	if participantID == "" {
		return nil, fmt.Errorf("engine: %s requires a participant id", event)
	}
	if len(participantID) > maxIDBytes {
		return nil, fmt.Errorf("engine: participant id must be at most %d bytes, got %d", maxIDBytes, len(participantID))
	}
	actor, ok := st.Actors[actorID]
	if !ok {
		return nil, fmt.Errorf("engine: %s names unknown actor %q", event, actorID)
	}
	return actor, nil
}

// mergeObjects unions incoming objects into have, replacing by ObjectID.
// SceneSeen carries the whole currently-visible set each time, so the same
// object arrives repeatedly and must not accumulate duplicates.
func mergeObjects(have []SceneObject, incoming []*vttv1.SceneObject) []SceneObject {
	byID := make(map[string]int, len(have))
	for i, o := range have {
		byID[o.ObjectID] = i
	}
	for _, o := range incoming {
		got := SceneObject{
			ObjectID: o.GetObjectId(), Kind: o.GetKind(),
			X: o.GetAt().GetX(), Y: o.GetAt().GetY(),
			Width: o.GetWidth(), Height: o.GetHeight(),
			RotationDegrees: o.GetRotationDegrees(),
			BlocksSight:     o.GetBlocksSight(), BlocksMove: o.GetBlocksMove(),
			Art: o.GetArt(),
		}
		if i, dup := byID[got.ObjectID]; dup {
			have[i] = got
			continue
		}
		byID[got.ObjectID] = len(have)
		have = append(have, got)
	}
	return have
}

// mirrorControl restores the invariant every reader depends on:
// controller_id == controller_ids[0] when the set is non-empty, and empty
// only when the set is empty.
//
// The mirror exists because controller_id persists in ActorAdded events
// already written, and readers predating the set still consult it —
// internal/gateway/authz.go, client/src/player.ts's "your actors" filter,
// `vtt state dump`, MCP get_state. Letting the two disagree silently grants or
// removes a character for someone.
//
// controller_ids[0] rather than "empty when shared": protojson omits empty
// strings, so blanking it for a shared actor would be byte-identical on the
// wire to an UNOWNED one, and empty already means DM/agent-only. This way an
// old reader is incomplete but never wrong.
func mirrorControl(a *vttv1.Actor) {
	if len(a.GetControllerIds()) == 0 {
		a.ControllerId = ""
		return
	}
	a.ControllerId = a.GetControllerIds()[0]
}

// Keep the maximum: map order is random, and a refusal must name one length
// on every run.
func keyLength[V any](m map[string]V) (n int, ok bool) {
	if len(m) == 0 {
		return 0, false
	}
	if _, empty := m[""]; empty {
		return 0, true
	}
	for k := range m {
		n = max(n, len(k))
	}
	return n, true
}

// categoryWords answers the values a's categories hold, as keys for keyLength.
func categoryWords(a *vttv1.Actor) map[string]bool {
	words := map[string]bool{}
	for _, word := range a.GetCategories() {
		words[word] = true
	}
	return words
}

// perValueWords answers every word a's numbers per value stand under, as keys
// for keyLength.
func perValueWords(a *vttv1.Actor) map[string]bool {
	words := map[string]bool{}
	for _, held := range a.GetPerValue() {
		for word := range held.GetNumbers() {
			words[word] = true
		}
	}
	return words
}

// IsStance reports whether s is one of the stances two teams can have.
func IsStance(s vttv1.Stance) bool {
	return s == vttv1.Stance_STANCE_ENEMY || s == vttv1.Stance_STANCE_NEUTRAL || s == vttv1.Stance_STANCE_ALLIED
}

// addTeam folds a TeamAdded, refusing one that would leave two teams with no
// stance (SPEC-030).
func addTeam(st *State, ta *vttv1.TeamAdded) error {
	id := ta.GetTeamId()
	if n := len(id); n == 0 || n > maxIDBytes {
		return fmt.Errorf("engine: team id must be 1-%d bytes, got %d", maxIDBytes, n)
	}
	if n := len(ta.GetName()); n == 0 || n > maxNameBytes {
		return fmt.Errorf("engine: team name must be 1-%d bytes, got %d", maxNameBytes, n)
	}
	if _, ok := st.Teams[id]; ok {
		return fmt.Errorf("engine: team %q is already held", id)
	}
	stances := map[string]vttv1.Stance{}
	for _, ts := range ta.GetStances() {
		other := ts.GetTeamId()
		if _, ok := st.Teams[other]; !ok {
			return fmt.Errorf("engine: team %q names a stance toward team %q, which is not held", id, other)
		}
		if _, ok := stances[other]; ok {
			return fmt.Errorf("engine: team %q names team %q twice", id, other)
		}
		if !IsStance(ts.GetStance()) {
			return fmt.Errorf("engine: team %q names no stance toward team %q", id, other)
		}
		stances[other] = ts.GetStance()
	}
	for other := range st.Teams {
		if _, ok := stances[other]; !ok {
			return fmt.Errorf("engine: team %q has no stance toward team %q", id, other)
		}
	}
	for other, s := range stances {
		st.Teams[other].Stances[id] = s
	}
	st.Teams[id] = Team{Name: ta.GetName(), Stances: stances}
	return nil
}
