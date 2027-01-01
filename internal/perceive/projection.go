// Package perceive decides what a viewer perceives of each event (SPEC-016).
package perceive

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/sight"
)

// Eyes names whom a projection sees through: every actor whose controllers
// include Controller, or else the party member Shoulder (SPEC-016).
type Eyes struct {
	Controller string
	Shoulder   string
}

// Projection is what one viewer has been sent of the log, and decides what it
// is sent next (SPEC-016). Hand it the viewer's own fold at every call: it
// keeps nothing of what it sent but sighted (VTT-312).
type Projection struct {
	through Eyes

	// Rely on these rules within one call: recall rebuilds all but sighted (VTT-312).

	// Never delete from scenes: a scene introduced twice is a fold error, and a
	// world that can lose one needs a forgetting loop here first; see
	// docs/reports/2026-10-15-the-perception-decision-leaves-the-gateway.md. Forget
	// an actor only in transitions' forgetting loop, after classify forwarded its
	// ActorRemoved, or in withdraw, which sends one (SPEC-016).
	scenes map[string]bool
	actors map[string]bool
	tokens map[string]bool
	// Call hideTokensOf only before transitions' token walk: only recall sets this.
	tokenActor map[string]string
	tokenText  map[string][2]string
	// Compare seen, never merge it: SceneSeen carries the whole current set.
	seen map[string]map[string]bool
	// Correct a door belief only for a square in sight (doorTransitions): a
	// correction out of sight tells the viewer of a door it cannot see.
	doors map[string]map[string]bool
	// Forget a key only in noteTransitions, which sends its NoteDeleted: a key
	// forgotten anywhere else stays in the viewer's fold (SPEC-016).
	notes map[string]bool
	// Replace sighted only at the end of transitions: classify judges every
	// actor-naming payload against it (SPEC-016).
	sighted map[string]bool
	// Read a belief only from the viewer's fold (recall): a correction follows
	// the order the viewer holds.
	belief map[string]actorBelief
	// Withdraw a gone actor only before its id is introduced again: a bare
	// ActorRemoved at any other time reports a removal the viewer did not see.
	gone map[string]bool
	// Re-introduce a reshaped actor only in sight: unseen, it waits (VTT-481, VTT-664).
	reshaped map[string]bool
	// The question the viewer holds, nil for none.
	question *vttv1.UseAsked
	// Set only by Opening, which perches through no eyes for a log's team.
	openingTeam string
}

// New starts a projection through eyes whose viewer has been brought up to
// date with world; nil for a viewer sent nothing yet (VTT-312).
func New(eyes Eyes, world *engine.State) *Projection {
	pr := &Projection{through: eyes, sighted: map[string]bool{}}
	if world != nil {
		pr.sighted = pr.look(world).sees
	}
	return pr
}

// Resume starts a projection through eyes for a viewer whose non-nil fold is
// shown, seeing as the non-nil world does only when shown holds every actor in
// sight as shownAs and teamShown make it of world, else nothing yet (VTT-325).
func Resume(eyes Eyes, shown, world *engine.State) *Projection {
	pr := New(eyes, world)
	for id := range pr.sighted {
		held, holds := shown.Actors[id]
		a := world.Actors[id]
		if !holds || !sameIncarnation(held, shownAs(a)) {
			return New(eyes, nil)
		}
		fix, ok := statusFrames(id, 0, beliefOf(held, shown.Conditions[id]), shownAs(a),
			pr.teamShown(a, world), world.Conditions[id])
		if !ok || len(fix) > 0 {
			return New(eyes, nil)
		}
	}
	return pr
}

// Event returns the frames the viewer, seeing through eyes, is sent for env, given
// shown, the non-nil fold of what it was sent before, and st, the non-nil world
// after env (SPEC-016). Never write to any of them: every viewer shares env.
func (pr *Projection) Event(eyes Eyes, env *vttv1.Envelope, shown, st *engine.State) []*vttv1.Envelope {
	pr.through = eyes
	pr.recall(shown, st)
	now := pr.look(st)
	v := pr.classify(env, now)
	if v == unrecognised {
		// Emit nothing for a payload classify does not know, not even transitions:
		// what it did to the world is unknown (SPEC-016).
		return nil
	}
	cause := env
	if v != forwarded {
		// Pass no cause: doorTransitions skips only a forwarded door's square (VTT-870).
		cause = nil
	}
	out := pr.transitions(cause, env.GetSequence(), now, st)
	if v == forwarded {
		f := forwardable(env)
		if w := f.GetWhisperAdded(); w != nil {
			// Name no recipient but this viewer's own eyes (VTT-584).
			w.ToActorIds = slices.DeleteFunc(w.ToActorIds, func(id string) bool { return !now.eyes[id] })
		}
		if u := f.GetAbilityUsed(); u != nil {
			cutUse(u, now.party)
		}
		if ua := f.GetUseAsked(); ua != nil {
			cutQuestion(ua, now)
		}
		if ur := f.GetUseReplied(); ur != nil {
			g := ur.GetGiven()
			ur.UntoldActorIds = nil
			if g != nil && !now.sees[g.GetTargetId()] {
				g.TargetId = nil
			}
			if g != nil && !now.eyes[pr.question.GetQuestion().GetAskedActorId()] {
				cutItem(g)
			}
		}
		out = append(out, f)
	}
	return out
}

// Perch moves the projection to eyes and returns what brings the viewer, whose
// non-nil fold is shown, to what they see in the non-nil st, at seq (SPEC-016).
func (pr *Projection) Perch(eyes Eyes, shown, st *engine.State, seq int64) []*vttv1.Envelope {
	pr.through = eyes
	pr.recall(shown, st)
	// Pass no cause: doorTransitions then skips no door, and new eyes need every
	// door they see corrected (TestAPerchArrivesWithTheDoorsItCanSeeAlreadyOpen).
	return pr.transitions(nil, seq, pr.look(st), st)
}

// Opening introduces st's party unseen to a log on team (VTT-981, SPEC-030).
func Opening(st *engine.State, team string) []*vttv1.Envelope {
	pr := New(Eyes{}, nil)
	pr.openingTeam = team
	return pr.Perch(Eyes{}, engine.NewState(), st, 0)
}

// logTeam is the team of the log's actor in st, or the opening's (SPEC-030).
func (pr *Projection) logTeam(st *engine.State) string {
	if pr.through.Shoulder == "" {
		return pr.openingTeam
	}
	return st.Actors[pr.through.Shoulder].GetTeamId()
}

// teamShown is a's team as this log may hold it: the log's own, or none
// (VTT-1288, VTT-1289). Send an actor's team through nothing else.
func (pr *Projection) teamShown(a *vttv1.Actor, st *engine.State) string {
	if team := pr.logTeam(st); a.GetTeamId() == team {
		return team
	}
	return ""
}

// CanSee reports whether eyes see the square at in sceneID in st, and records
// nothing (SPEC-013's move gate).
func CanSee(eyes Eyes, st *engine.State, sceneID string, at *vttv1.GridPosition) bool {
	pr := New(eyes, nil)
	return pr.canSeeSquare(pr.look(st), sceneID, at)
}

// SeesActor reports whether eyes see actor id in st, recording nothing (VTT-472).
func SeesActor(eyes Eyes, st *engine.State, id string) bool {
	return New(eyes, nil).look(st).sees[id]
}

// recall sets every map but sighted from shown, the viewer's fold, and gone
// and reshaped from shown against st (VTT-312).
func (pr *Projection) recall(shown, st *engine.State) {
	pr.scenes, pr.actors, pr.tokens = map[string]bool{}, map[string]bool{}, map[string]bool{}
	pr.seen, pr.doors = map[string]map[string]bool{}, map[string]map[string]bool{}
	pr.notes, pr.belief, pr.gone = map[string]bool{}, map[string]actorBelief{}, map[string]bool{}
	pr.tokenActor, pr.tokenText, pr.reshaped = map[string]string{}, map[string][2]string{}, map[string]bool{}
	pr.question = shown.Waiting
	for id, sc := range shown.Scenes {
		pr.scenes[id] = true
		if lit := trueKeys(sc.Visible); len(lit) > 0 {
			pr.seen[id] = lit
		}
		pr.doors[id] = trueKeys(sc.OpenDoors)
	}
	for id, tok := range shown.Tokens {
		pr.tokens[id] = true
		pr.tokenActor[id] = tok.ActorID
		pr.tokenText[id] = [2]string{tok.Name, tok.Notes}
	}
	for key := range shown.Notes {
		pr.notes[key] = true
	}
	for id, a := range shown.Actors {
		pr.actors[id] = true
		pr.belief[id] = beliefOf(a, shown.Conditions[id])
		// Mark gone only an actor the world added again as another (VTT-1525, VTT-1152).
		if w, ok := st.Actors[id]; ok {
			if !sameIncarnation(a, shownWith(w, engine.IsPartyMember(a))) && !sameIncarnation(a, unseenAs(w)) {
				pr.gone[id] = true
			} else if !sameIncarnation(a, shownAs(w)) || kindMovesList(a, w) {
				pr.reshaped[id] = true
			}
		}
	}
}

// Pass these as arguments when a ruleset supplies them; never read a sight
// range off Actor.Attributes, which is game-system vocabulary (SPEC-016).
const (
	sightRangeNotSupplied int32 = 0
	toleranceNotSupplied  int   = 0
)

func trueKeys(m map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k, on := range m {
		if on {
			out[k] = true
		}
	}
	return out
}

// VTT-1525
func sameIncarnation(a, b *vttv1.Actor) bool {
	if a.GetName() != b.GetName() || a.GetModuleId() != b.GetModuleId() ||
		!proto.Equal(a.GetModuleData(), b.GetModuleData()) ||
		len(a.GetAttributes()) != len(b.GetAttributes()) {
		return false
	}
	for k, v := range a.GetAttributes() {
		if w, ok := b.GetAttributes()[k]; !ok || w != v {
			return false
		}
	}
	return maps.Equal(a.GetCategories(), b.GetCategories()) &&
		maps.EqualFunc(a.GetPerValue(), b.GetPerValue(), func(x, y *vttv1.PerValue) bool {
			return maps.Equal(x.GetNumbers(), y.GetNumbers())
		})
}

func kindMovesList(a, w *vttv1.Actor) bool {
	shown := shownAs(w)
	return engine.IsPartyMember(a) != engine.IsPartyMember(w) &&
		len(a.GetResources())+len(shown.GetResources())+len(a.GetReferences())+len(shown.GetReferences()) > 0
}

// shownAs is what a log may hold of a once seen, its team apart: a party member
// whole, any other its id, module, kind and controllers (VTT-465, VTT-793).
func shownAs(a *vttv1.Actor) *vttv1.Actor { return shownWith(a, engine.IsPartyMember(a)) }

// unseenAs is what a log may hold of a party member its eyes never saw (VTT-658).
// Never introduce a creature in this form: it keeps the name VTT-465 withholds.
func unseenAs(a *vttv1.Actor) *vttv1.Actor {
	u := shownWith(a, false)
	u.Name = a.GetName()
	return u
}

func shownWith(a *vttv1.Actor, whole bool) *vttv1.Actor {
	if whole {
		return a
	}
	return &vttv1.Actor{ActorId: a.GetActorId(), ModuleId: a.GetModuleId(), Kind: a.GetKind(),
		ControllerId: a.GetControllerId(), ControllerIds: a.GetControllerIds()}
}

// sightView is one look at the world through this viewer's eyes (SPEC-016).
type sightView struct {
	squares map[string]map[string]bool
	tokens  map[string]bool
	actors  map[string]bool
	sees    map[string]bool
	party   map[string]bool
	eyes    map[string]bool
}

// look is what this viewer sees and may know of st, recomputed on every call
// (SPEC-016). Add no memo that skips events: deciding which events cannot
// change sight is where a leak would hide.
func (pr *Projection) look(st *engine.State) sightView {
	v := sightView{
		squares: map[string]map[string]bool{},
		tokens:  map[string]bool{},
		actors:  map[string]bool{},
		sees:    map[string]bool{},
		party:   map[string]bool{},
		eyes:    map[string]bool{},
	}
	if st == nil {
		return v
	}
	for _, eye := range pr.eyes(st) {
		v.eyes[eye] = true
		v.actors[eye] = true
		v.sees[eye] = true
		// Walk this map unordered only because the loop unions a set; sort every
		// walk that emits frames (sortedSet).
		for _, tok := range st.Tokens {
			if tok.ActorID != eye {
				continue
			}
			sc, ok := st.Scenes[tok.SceneID]
			if !ok {
				continue
			}
			// Create the scene's entry before asking sight: standing in a scene earns
			// its board even when nothing is visible from there.
			dst := v.squares[tok.SceneID]
			if dst == nil {
				dst = map[string]bool{}
				v.squares[tok.SceneID] = dst
			}
			for sq := range sight.VisibleFrom(sc, tok.X, tok.Y, sightRangeNotSupplied, toleranceNotSupplied) {
				dst[sq] = true
			}
		}
	}
	for id, tok := range st.Tokens {
		if v.squares[tok.SceneID][squareKey(tok.X, tok.Y)] {
			v.tokens[id] = true
			v.actors[tok.ActorID] = true
			v.sees[tok.ActorID] = true
		}
	}
	for id, a := range st.Actors {
		// Know every party member, seen or not (SPEC-016).
		if engine.IsPartyMember(a) {
			v.actors[id] = true
			v.party[id] = true
		}
	}
	return v
}

// eyes are the actors this projection sees through (SPEC-016).
func (pr *Projection) eyes(st *engine.State) []string {
	switch {
	case pr.through.Controller != "":
		var ids []string
		for id, a := range st.Actors {
			for _, c := range a.GetControllerIds() {
				if c == pr.through.Controller {
					ids = append(ids, id)
					break
				}
			}
		}
		sort.Strings(ids)
		return ids
	case pr.through.Shoulder != "":
		// Refuse a shoulder that is not a party member here too, with MayWatch's
		// predicate, so the two refusals cannot drift (SPEC-015).
		a, ok := st.Actors[pr.through.Shoulder]
		if !ok || !engine.IsPartyMember(a) {
			return nil
		}
		return []string{pr.through.Shoulder}
	}
	return nil
}

// transitions are the frames that bring this viewer's board from what it
// was sent to what it sees now, each carrying seq (SPEC-016). Keep each
// scene before the doors, tokens and SceneSeen in it, and each actor before
// its grants, conditions and tokens: both folds refuse them the other way
// round. cause is nil on a perch (Perch) and for an event classify withheld.
func (pr *Projection) transitions(cause *vttv1.Envelope, seq int64, now sightView, st *engine.State) []*vttv1.Envelope {
	var out []*vttv1.Envelope

	// Forget an actor the world no longer has only when this seat was forwarded
	// its ActorRemoved, after classify and before any introduction; keep one
	// removed unseen as gone (SPEC-016).
	for id := range pr.actors {
		if _, ok := st.Actors[id]; ok {
			continue
		}
		if pr.sighted[id] {
			delete(pr.actors, id)
			delete(pr.belief, id)
		} else {
			pr.gone[id] = true
		}
	}

	for _, id := range sortedSceneIDs(now.squares) {
		if pr.scenes[id] {
			continue
		}
		sc := st.Scenes[id]
		// Introduce the outline alone: tiles and objects arrive in SceneSeen.
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
				SceneId:    sc.ID,
				Name:       sc.Name,
				GridWidth:  sc.GridWidth,
				GridHeight: sc.GridHeight,
			}}})
		pr.scenes[id] = true
	}

	// Correct doors only after the scenes are introduced: both folds refuse a
	// door in a scene they do not have.
	out = append(out, pr.doorTransitions(cause, seq, now, st)...)

	for _, id := range sortedSet(now.actors) {
		a, ok := st.Actors[id]
		if !ok {
			continue
		}
		if pr.gone[id] || (pr.reshaped[id] && now.sees[id]) {
			out = append(out, pr.hideTokensOf(id, seq)...)
			out = append(out, pr.withdraw(id, seq))
		}
		if !pr.actors[id] {
			out = append(out, pr.introduce(id, seq, a, now.sees[id], st)...)
			continue
		}
		if now.sees[id] && !pr.sighted[id] {
			out = append(out, pr.correct(id, seq, a, st)...)
			continue
		}
		// Tell a change of team at once only of an actor in sight (VTT-1290, VTT-1292).
		if team := pr.teamShown(a, st); now.sees[id] && pr.belief[id].team != team {
			out = append(out, teamFrame(id, seq, team))
		}
	}

	for _, id := range sortedSet(pr.tokens) {
		if now.tokens[id] {
			continue
		}
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_TokenHidden{TokenHidden: &vttv1.TokenHidden{TokenId: id}}})
		delete(pr.tokens, id)
	}

	for _, id := range sortedSet(now.tokens) {
		if pr.tokens[id] {
			continue
		}
		tok := st.Tokens[id]
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
				TokenId: id, SceneId: tok.SceneID, ActorId: tok.ActorID,
				Position: &vttv1.GridPosition{X: tok.X, Y: tok.Y},
				Name:     tok.Name, Notes: tok.Notes}}})
		pr.tokens[id] = true
	}

	// Walk the scenes last reported as well as those in sight: a scene with no
	// eye left is reported dark once, or the client keeps it lit
	// (TestASceneThatLeavesSightEntirelyIsReportedDark).
	for _, id := range sortedSceneIDsUnion(pr.seen, now.squares) {
		// Read st.Scenes unguarded: every id here came from st, and nothing
		// removes a scene.
		sc := st.Scenes[id]
		lit, inSight := now.squares[id]
		if sameSet(pr.seen[id], lit) {
			continue
		}
		// Send an empty SceneSeen when the scene goes dark: it darkens the view and
		// forgets no terrain (TestAnEmptySceneSeenDarkensTheSceneAndForgetsNoTerrain).
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_SceneSeen{SceneSeen: sceneSeenFor(sc, lit)}})
		if !inSight {
			// Forget the scene once it is reported dark, or the empty SceneSeen repeats
			// (TestASceneAlreadyReportedDarkIsNotReportedDarkAgain).
			delete(pr.seen, id)
			continue
		}
		pr.seen[id] = lit
	}

	pr.sighted = now.sees
	out = append(out, pr.questionTransitions(cause, seq, now, st)...)
	return append(out, pr.noteTransitions(seq, st)...)
}

// sceneSeenFor is the whole of what this viewer sees of sc now, never a
// delta (SPEC-016).
func sceneSeenFor(sc engine.Scene, squares map[string]bool) *vttv1.SceneSeen {
	// Send the square set itself, sorted (SPEC-016): tiles lose every square with
	// no terrain, and an unsorted walk changes the bytes between runs.
	ss := &vttv1.SceneSeen{
		SceneId: sc.ID,
		Tiles:   map[string]*vttv1.TileRef{},
		Visible: sortedSet(squares),
	}
	for sq := range squares {
		t, ok := sc.Tiles[sq]
		if !ok {
			continue
		}
		ss.Tiles[sq] = &vttv1.TileRef{Kind: t.Kind, Material: t.Material, Art: t.Art}
	}
	for _, o := range sc.Objects {
		if !objectInSight(o, sc, squares) {
			continue
		}
		ss.Objects = append(ss.Objects, &vttv1.SceneObject{
			ObjectId: o.ObjectID, Kind: o.Kind,
			At:    &vttv1.GridPosition{X: o.X, Y: o.Y},
			Width: o.Width, Height: o.Height,
			RotationDegrees: o.RotationDegrees,
			BlocksSight:     o.BlocksSight, BlocksMove: o.BlocksMove,
			Art: o.Art,
		})
	}
	return ss
}

// objectInSight reports whether any square of o's footprint is visible
// (SPEC-016). Keep the walk clamped to the grid and compared in int64: an
// enormous footprint otherwise spins, and an overflowing one wraps.
func objectInSight(o engine.SceneObject, sc engine.Scene, squares map[string]bool) bool {
	if o.Width < 1 || o.Height < 1 {
		return false
	}
	for y := max(o.Y, 0); y < sc.GridHeight && int64(y) < int64(o.Y)+int64(o.Height); y++ {
		for x := max(o.X, 0); x < sc.GridWidth && int64(x) < int64(o.X)+int64(o.Width); x++ {
			if squares[squareKey(x, y)] {
				return true
			}
		}
	}
	return false
}

// verdict is classify's ruling on one payload (SPEC-016).
type verdict int

const (
	unrecognised verdict = iota
	withheld
	forwarded
)

func passIf(ok bool) verdict {
	if ok {
		return forwarded
	}
	return withheld
}

// classify rules on env for this viewer (SPEC-016). Keep an arm for every
// payload and the default unrecognised: a default that forwards leaks
// (TestEveryEnvelopePayloadArmHasAnExplicitRuling). Call it before
// transitions, which moves pr.tokens, pr.actors and pr.sighted past this event.
func (pr *Projection) classify(env *vttv1.Envelope, now sightView) verdict {
	saw := func(ids ...string) bool {
		for _, id := range ids {
			if id != "" && !pr.sighted[id] {
				return false
			}
		}
		return true
	}

	switch p := env.GetPayload().(type) {
	case *vttv1.Envelope_SessionStarted, *vttv1.Envelope_SessionEnded, *vttv1.Envelope_RulesetNamed:
		return forwarded

	case *vttv1.Envelope_NarrationAdded:
		// Forward narration to every viewer: it is addressed to the table.
		return forwarded

	case *vttv1.Envelope_WhisperAdded:
		w := p.WhisperAdded
		return passIf(now.eyes[w.GetFromActorId()] || slices.ContainsFunc(w.GetToActorIds(),
			func(id string) bool { return now.eyes[id] }))

	case *vttv1.Envelope_SceneCreated, *vttv1.Envelope_ActorAdded, *vttv1.Envelope_TokenPlaced:
		// Withhold what transitions introduces: a second path to one introduction
		// sends a duplicate that both folds refuse (SPEC-016).
		return withheld

	case *vttv1.Envelope_TokenDescribed:
		id := p.TokenDescribed.GetTokenId()
		held := pr.tokenText[id]
		return passIf(pr.tokens[id] && now.tokens[id] &&
			held != [2]string{p.TokenDescribed.GetName(), p.TokenDescribed.GetNotes()})

	case *vttv1.Envelope_TokenRemoved:
		// Withhold: a viewer that held the token is sent a TokenHidden
		// (TestARemovedTokenReachesAPlayerOnlyAsHidden).
		return withheld

	case *vttv1.Envelope_TokenHidden, *vttv1.Envelope_SceneSeen, *vttv1.Envelope_QuestionClosed:
		// Withhold: only the projection issues these.
		return withheld

	case *vttv1.Envelope_NoteUpserted:
		return passIf(p.NoteUpserted.GetVisibility() == vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC)

	case *vttv1.Envelope_NoteDeleted:
		// Withhold: noteTransitions sends a holder the bare NoteDeleted a note
		// made secret gets, so the two cannot be told apart (SPEC-016).
		return withheld

	case *vttv1.Envelope_AdventureLoaded, *vttv1.Envelope_TeamAdded,
		*vttv1.Envelope_StanceChanged, *vttv1.Envelope_ActorTeamChanged:
		// Withhold: the load names the adventure, and each event of its batch is
		// projected on its own. Never forward a team, a stance or a change of
		// team: transitions tells a log its own team (VTT-1286, VTT-1287, VTT-1290).
		return withheld

	case *vttv1.Envelope_TokenMoved:
		// Require the token held before and seen after: a move names both ends
		// (TestSteppingIntoViewArrivesRatherThanMoves).
		id := p.TokenMoved.GetTokenId()
		return passIf(pr.tokens[id] && now.tokens[id])

	case *vttv1.Envelope_DoorOpened, *vttv1.Envelope_DoorClosed:
		sceneID, at, actorID := doorAct(env)
		return passIf(pr.canSeeSquare(now, sceneID, at) && saw(actorID))

	// Forward these when the viewer saw every actor they name before the event;
	// an actor it comes to see is corrected in transitions (SPEC-016).

	case *vttv1.Envelope_AttackRolled:
		return passIf(saw(p.AttackRolled.GetAttackerId(), p.AttackRolled.GetTargetId()))

	case *vttv1.Envelope_AbilityUsed, *vttv1.Envelope_UseAsked:
		return passIf(toldUse(env, now, saw))

	// Forward the end of a question to every log that holds it, seen or not
	// (VTT-1455).
	case *vttv1.Envelope_UseReplied, *vttv1.Envelope_UseBrokenOff:
		return passIf(pr.toldEnd(env, now))

	case *vttv1.Envelope_ActorControlGranted:
		return passIf(saw(p.ActorControlGranted.GetActorId()))

	case *vttv1.Envelope_ActorControlRevoked:
		return passIf(saw(p.ActorControlRevoked.GetActorId()))

	// Forward only a party member's: a log is written no creature's sheet (SPEC-016).
	case *vttv1.Envelope_ResourceChanged,
		*vttv1.Envelope_ResourceAdded, *vttv1.Envelope_ResourceRemoved,
		*vttv1.Envelope_ReferenceAdded, *vttv1.Envelope_ReferenceRemoved,
		*vttv1.Envelope_ReferenceChanged:
		id := sheetActor(env)
		return passIf(now.party[id] && saw(id))

	case *vttv1.Envelope_ConditionApplied, *vttv1.Envelope_ConditionRemoved:
		return passIf(saw(env.GetConditionApplied().GetActorId(), env.GetConditionRemoved().GetActorId()))

	case *vttv1.Envelope_ActorRemoved:
		// Forward only to a seat that saw the actor before the event; one that did
		// not keeps it until withdraw (SPEC-016).
		return passIf(saw(p.ActorRemoved.GetActorId()))

	default:
		return unrecognised
	}
}

func sheetActor(env *vttv1.Envelope) string {
	if ra := env.GetResourceAdded(); ra != nil {
		return ra.GetActorId()
	}
	if rr := env.GetResourceRemoved(); rr != nil {
		return rr.GetActorId()
	}
	if ra := env.GetReferenceAdded(); ra != nil {
		return ra.GetActorId()
	}
	if rr := env.GetReferenceRemoved(); rr != nil {
		return rr.GetActorId()
	}
	if rc := env.GetReferenceChanged(); rc != nil {
		return rc.GetActorId()
	}
	return env.GetResourceChanged().GetActorId()
}

func (pr *Projection) canSeeSquare(now sightView, sceneID string, at *vttv1.GridPosition) bool {
	if at == nil {
		return false
	}
	return now.squares[sceneID][squareKey(at.GetX(), at.GetY())]
}

// doorTransitions corrects what this viewer believes of the doors it sees
// now (SPEC-016). Skip the square of cause, which Event passes only when it
// forwards that door event: a second frame would repeat it.
func (pr *Projection) doorTransitions(cause *vttv1.Envelope, seq int64, now sightView, st *engine.State) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	causeScene, causeSquare, causeIsDoor := doorSubject(cause)

	for _, id := range sortedSceneIDs(now.squares) {
		sc, ok := st.Scenes[id]
		if !ok {
			continue
		}
		believed := pr.doors[id]
		if believed == nil {
			believed = map[string]bool{}
			pr.doors[id] = believed
		}
		for _, sq := range sortedSet(now.squares[id]) {
			open := sc.OpenDoors[sq]
			if open == believed[sq] {
				continue
			}
			if causeIsDoor && id == causeScene && sq == causeSquare {
				believed[sq] = open
				continue
			}
			at, ok := squareAt(sq)
			if !ok {
				// Skip a key that names no square rather than invent coordinates.
				continue
			}
			if open {
				out = append(out, &vttv1.Envelope{Sequence: seq,
					Payload: &vttv1.Envelope_DoorOpened{DoorOpened: &vttv1.DoorOpened{
						SceneId: id, At: at}}})
			} else {
				out = append(out, &vttv1.Envelope{Sequence: seq,
					Payload: &vttv1.Envelope_DoorClosed{DoorClosed: &vttv1.DoorClosed{
						SceneId: id, At: at}}})
			}
			believed[sq] = open
		}
	}
	return out
}

func doorAct(env *vttv1.Envelope) (sceneID string, at *vttv1.GridPosition, actorID string) {
	if d := env.GetDoorOpened(); d != nil {
		return d.GetSceneId(), d.GetAt(), d.GetActorId()
	}
	d := env.GetDoorClosed()
	return d.GetSceneId(), d.GetAt(), d.GetActorId()
}

// doorSubject reports the scene and square a door event is about, and none for
// a nil cause (SPEC-016).
func doorSubject(env *vttv1.Envelope) (sceneID, square string, ok bool) {
	switch p := env.GetPayload().(type) {
	case *vttv1.Envelope_DoorOpened:
		at := p.DoorOpened.GetAt()
		return p.DoorOpened.GetSceneId(), squareKey(at.GetX(), at.GetY()), at != nil
	case *vttv1.Envelope_DoorClosed:
		at := p.DoorClosed.GetAt()
		return p.DoorClosed.GetSceneId(), squareKey(at.GetX(), at.GetY()), at != nil
	}
	return "", "", false
}

// squareAt is squareKey's inverse, refusing a key whose halves strconv
// does not consume whole.
func squareAt(sq string) (*vttv1.GridPosition, bool) {
	xs, ys, found := strings.Cut(sq, ",")
	if !found {
		return nil, false
	}
	x, err := strconv.ParseInt(xs, 10, 32)
	if err != nil {
		return nil, false
	}
	y, err := strconv.ParseInt(ys, 10, 32)
	if err != nil {
		return nil, false
	}
	return &vttv1.GridPosition{X: int32(x), Y: int32(y)}, true
}

// squareKey must build the key sight.VisibleFrom builds, or no token and no
// door on a visible square is ever seen.
func squareKey(x, y int32) string { return fmt.Sprintf("%d,%d", x, y) }

// Sort every set before emitting from it: map order is random, and one log
// must project to the same stream on every run
// (TestTheSameLogProjectsTheSameStreamEveryTime).

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func sortedSceneIDs(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortedSceneIDsUnion is sortedSceneIDs over every id in either map, once.
func sortedSceneIDsUnion(a, b map[string]map[string]bool) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, m := range []map[string]map[string]bool{a, b} {
		for k := range m {
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// noteTransitions keeps this viewer's notes to the public ones (SPEC-016).
func (pr *Projection) noteTransitions(seq int64, st *engine.State) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	for _, key := range sortedSet(pr.notes) {
		n, ok := st.Notes[key]
		if ok && n.Visibility == vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC {
			continue
		}
		delete(pr.notes, key)
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_NoteDeleted{NoteDeleted: &vttv1.NoteDeleted{Key: key}}})
	}
	return out
}

func namedBy(u *vttv1.AbilityUsed) []string {
	return slices.Concat([]string{u.GetActorId()}, u.GetTargetIds(), u.GetChosenTargetIds())
}

// untold answers whether the viewer's own character is among ids, those a use is
// not told to (VTT-1506).
func untold(ids []string, now sightView) bool {
	return slices.ContainsFunc(ids, func(id string) bool { return now.eyes[id] })
}

func toldUse(env *vttv1.Envelope, now sightView, saw func(...string) bool) bool {
	if ua := env.GetUseAsked(); ua != nil {
		return saw(namedBy(ua.GetSoFar())...) && !questionUntold(ua, now)
	}
	return saw(namedBy(env.GetAbilityUsed())...) && !untold(env.GetAbilityUsed().GetUntoldActorIds(), now)
}

// Tell the character asked, whatever the use says: it has to reply.
func questionUntold(ua *vttv1.UseAsked, now sightView) bool {
	return untold(ua.GetSoFar().GetUntoldActorIds(), now) && !now.eyes[ua.GetQuestion().GetAskedActorId()]
}

// Withhold a reply that first names the viewer's own character: the log is then
// told only that its question closed (VTT-1506).
func (pr *Projection) toldEnd(env *vttv1.Envelope, now sightView) bool {
	ur := env.GetUseReplied()
	return pr.question != nil && pr.question.GetUseId() == cmp.Or(ur.GetUseId(), env.GetUseBrokenOff().GetUseId()) &&
		(!untold(ur.GetUntoldActorIds(), now) || now.eyes[pr.question.GetQuestion().GetAskedActorId()])
}

// questionTransitions brings the question this viewer holds to the one the
// world waits on (VTT-1455, VTT-1511). Skip what cause, which Event passes only
// when it forwards it, is about to say.
func (pr *Projection) questionTransitions(cause *vttv1.Envelope, seq int64, now sightView, st *engine.State) []*vttv1.Envelope {
	held, open := pr.question, st.Waiting
	told := open == nil || !questionUntold(open, now)
	// Close one the viewer holds when new eyes are not told of it (VTT-1506).
	if told && held.GetUseId() == open.GetUseId() && held.GetQuestion().GetOrdinal() == open.GetQuestion().GetOrdinal() {
		return nil
	}
	var out []*vttv1.Envelope
	if held != nil && cause.GetUseReplied() == nil && cause.GetUseBrokenOff() == nil {
		out = append(out, &vttv1.Envelope{Sequence: seq, Payload: &vttv1.Envelope_QuestionClosed{
			QuestionClosed: &vttv1.QuestionClosed{UseId: held.GetUseId()}}})
	}
	sees := func(id string) bool { return now.sees[id] }
	if open == nil || cause.GetUseAsked() != nil || !told || !all(namedBy(open.GetSoFar()), sees) {
		return out
	}
	late := proto.Clone(open).(*vttv1.UseAsked)
	cutQuestion(late, now)
	return append(out, &vttv1.Envelope{Sequence: seq, Payload: &vttv1.Envelope_UseAsked{UseAsked: late}})
}

func all(ids []string, ok func(string) bool) bool {
	return !slices.ContainsFunc(ids, func(id string) bool { return !ok(id) })
}

// introduce sends the viewer an actor it does not hold, shownAs's form if seen
// and unseenAs's if not, its controllers as grants behind it (VTT-793, VTT-658).
func (pr *Projection) introduce(id string, seq int64, a *vttv1.Actor, seen bool, st *engine.State) []*vttv1.Envelope {
	held := shownAs(a)
	if !seen {
		held = unseenAs(a)
	}
	// Clone the actor: st.Actors holds live pointers a later grant mutates.
	clone := proto.Clone(held).(*vttv1.Actor)

	// Clear the controllers from the introduction, since both folds refuse an
	// ActorAdded that names one, and send each behind it as a grant stating the
	// actor's kind (TestAnIntroductionCarriesNoControllerAndTheGrantsBehindIt).
	controllers := clone.GetControllerIds()
	clone.ControllerId = ""
	clone.ControllerIds = nil
	clone.TeamId = pr.teamShown(a, st)
	out := []*vttv1.Envelope{{Sequence: seq,
		Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: clone}}}}
	for _, cid := range controllers {
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
				ActorId: id, ParticipantId: cid, Kind: a.GetKind()}}})
	}
	// Send its conditions behind it only when seen (VTT-658), since the Actor
	// does not carry them, and without their source (VTT-249).
	if seen {
		for _, c := range st.Conditions[id] {
			out = append(out, &vttv1.Envelope{Sequence: seq,
				Payload: &vttv1.Envelope_ConditionApplied{ConditionApplied: &vttv1.ConditionApplied{
					ActorId: id, ConditionId: c.ID}}})
		}
	}
	pr.actors[id] = true
	return out
}

// hideTokensOf hides every token of id on the viewer's board, so that a bare
// ActorRemoved of it folds.
func (pr *Projection) hideTokensOf(id string, seq int64) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	for _, tid := range sortedSet(pr.tokens) {
		if pr.tokenActor[tid] != id {
			continue
		}
		out = append(out, &vttv1.Envelope{Sequence: seq,
			Payload: &vttv1.Envelope_TokenHidden{TokenHidden: &vttv1.TokenHidden{TokenId: tid}}})
		delete(pr.tokens, tid)
	}
	return out
}

// withdraw forgets a held actor and returns the bare ActorRemoved that takes it
// out of the viewer's fold, which both folds accept only while no token of it
// is on the viewer's board: send it only before an introduction (SPEC-016).
func (pr *Projection) withdraw(id string, seq int64) *vttv1.Envelope {
	delete(pr.actors, id)
	delete(pr.belief, id)
	delete(pr.gone, id)
	return &vttv1.Envelope{Sequence: seq,
		Payload: &vttv1.Envelope_ActorRemoved{ActorRemoved: &vttv1.ActorRemoved{ActorId: id}}}
}

type actorBelief struct {
	resources   map[string]heldResource
	conditions  []string
	references  map[string]heldReference
	controllers []string
	kind        vttv1.ActorKind
	team        string
}

func teamFrame(id string, seq int64, team string) *vttv1.Envelope {
	return &vttv1.Envelope{Sequence: seq, Payload: &vttv1.Envelope_ActorTeamChanged{
		ActorTeamChanged: &vttv1.ActorTeamChanged{ActorId: id, TeamId: team}}}
}

type heldResource struct{ current, max, min int32 }

// Hold each field of Reference here and copy it in referenceFrames, or one the
// contract gains is never sent.
type heldReference struct {
	entry, place, state string
	tally               int32
	tallied             bool
}

func heldAs(r *vttv1.Reference) heldReference {
	return heldReference{entry: r.GetEntryId(), place: r.GetPlace(), state: r.GetState(),
		tally: r.GetTally(), tallied: r != nil && r.Tally != nil}
}

func (h heldReference) wire() *vttv1.Reference {
	r := &vttv1.Reference{EntryId: h.entry, Place: h.place, State: h.state}
	if h.tallied {
		r.Tally = proto.Int32(h.tally)
	}
	return r
}

func beliefOf(a *vttv1.Actor, conditions []engine.ActorCondition) actorBelief {
	b := actorBelief{resources: map[string]heldResource{}, references: map[string]heldReference{},
		kind: a.GetKind(), team: a.GetTeamId()}
	for name, r := range a.GetResources() {
		b.resources[name] = heldResource{current: r.GetCurrent(), max: r.GetMax(), min: r.GetMin()}
	}
	for _, c := range conditions {
		b.conditions = append(b.conditions, c.ID)
	}
	for id, r := range a.GetReferences() {
		b.references[id] = heldAs(r)
	}
	b.controllers = append(b.controllers, a.GetControllerIds()...)
	return b
}

// correct brings the viewer's fold of a held actor that comes into sight to
// its present status, in frames carrying seq and nothing that says who or what
// changed it (SPEC-016).
func (pr *Projection) correct(id string, seq int64, a *vttv1.Actor, st *engine.State) []*vttv1.Envelope {
	b := pr.belief[id]
	fix, ok := statusFrames(id, seq, b, shownAs(a), pr.teamShown(a, st), st.Conditions[id])
	if !ok {
		// Re-introduce what no grant can carry.
		out := append(pr.hideTokensOf(id, seq), pr.withdraw(id, seq))
		return append(out, pr.introduce(id, seq, a, true, st)...)
	}
	return fix
}

// statusFrames are the frames that bring belief b to actor a on team, or false
// when none can: a kind no held controller carries (SPEC-016).
func statusFrames(id string, seq int64, b actorBelief, a *vttv1.Actor, team string, conditions []engine.ActorCondition) ([]*vttv1.Envelope, bool) {
	var out []*vttv1.Envelope
	frame := func(e *vttv1.Envelope) {
		e.Sequence = seq
		out = append(out, e)
	}
	if b.team != team {
		frame(teamFrame(id, seq, team))
	}

	for _, f := range resourceFrames(id, b, a) {
		frame(f)
	}

	present := map[string]bool{}
	for _, c := range conditions {
		present[c.ID] = true
	}
	believed := map[string]bool{}
	for _, c := range b.conditions {
		believed[c] = true
		if !present[c] {
			frame(&vttv1.Envelope{Payload: &vttv1.Envelope_ConditionRemoved{ConditionRemoved: &vttv1.ConditionRemoved{
				ActorId: id, ConditionId: c}}})
		}
	}
	for _, c := range conditions {
		if !believed[c.ID] {
			frame(&vttv1.Envelope{Payload: &vttv1.Envelope_ConditionApplied{ConditionApplied: &vttv1.ConditionApplied{
				ActorId: id, ConditionId: c.ID}}})
		}
	}

	for _, f := range referenceFrames(id, b, a) {
		frame(f)
	}

	controls := map[string]bool{}
	for _, c := range a.GetControllerIds() {
		controls[c] = true
	}
	held := map[string]bool{}
	for _, c := range b.controllers {
		held[c] = true
	}
	grant := func(pid string) {
		frame(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: id, ParticipantId: pid, Kind: a.GetKind()}}})
	}
	granted := false
	for _, c := range a.GetControllerIds() {
		if !held[c] {
			grant(c)
			granted = true
		}
	}
	if a.GetKind() != b.kind && !granted {
		// Re-state a controller the fold holds: a grant is the one frame that
		// carries a kind, and naming any other would tell of a participant unseen.
		if len(b.controllers) == 0 || a.GetKind() == vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED {
			return nil, false
		}
		grant(b.controllers[0])
	}
	for _, c := range b.controllers {
		if !controls[c] {
			frame(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlRevoked{ActorControlRevoked: &vttv1.ActorControlRevoked{
				ActorId: id, ParticipantId: c}}})
		}
	}
	return out, true
}

// resourceFrames are the frames, in byte order of the names, that bring the
// resources of belief b to actor a's (VTT-1492).
func resourceFrames(id string, b actorBelief, a *vttv1.Actor) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	names := map[string]bool{}
	for name := range a.GetResources() {
		names[name] = true
	}
	for name := range b.resources {
		names[name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		was, believed := b.resources[name]
		r, present := a.GetResources()[name]
		// Remove and add a current no one ResourceChanged can land on: the fold stops
		// at the minimum and at a max above zero, and a delta is an int32 (VTT-1492).
		d := int64(r.GetCurrent()) - int64(was.current)
		unlandable := r.GetCurrent() < r.GetMin() || (r.GetMax() > 0 && r.GetCurrent() > r.GetMax()) ||
			d > math.MaxInt32 || d < math.MinInt32
		renewed := believed && present && (was.max != r.GetMax() || was.min != r.GetMin() || (unlandable && d != 0))
		if believed && (!present || renewed) {
			out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceRemoved{ResourceRemoved: &vttv1.ResourceRemoved{
				ActorId: id, Resource: name}}})
		}
		if present && (!believed || renewed) {
			out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceAdded{ResourceAdded: &vttv1.ResourceAdded{
				ActorId: id, Resource: name, Value: &vttv1.Resource{Current: r.GetCurrent(), Max: r.GetMax(), Min: r.GetMin()}}}})
			continue
		}
		if !present || d == 0 {
			continue
		}
		// State no changed: nobody asked for a correction.
		out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceChanged{ResourceChanged: &vttv1.ResourceChanged{
			ActorId: id, Resource: name, Delta: r.GetCurrent() - was.current, NewValue: r.GetCurrent()}}})
	}
	return out
}

// referenceFrames are the frames, in byte order of the ids, that bring the
// references of belief b to actor a's (VTT-1164).
func referenceFrames(id string, b actorBelief, a *vttv1.Actor) []*vttv1.Envelope {
	var out []*vttv1.Envelope
	ids := map[string]bool{}
	for rid := range a.GetReferences() {
		ids[rid] = true
	}
	for rid := range b.references {
		ids[rid] = true
	}
	for _, rid := range slices.Sorted(maps.Keys(ids)) {
		was, believed := b.references[rid]
		r, present := a.GetReferences()[rid]
		now := heldAs(r)
		// Remove and add one held as another entry: a change keeps its entry.
		renewed := believed && present && was.entry != now.entry
		if believed && (!present || renewed) {
			out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{ReferenceRemoved: &vttv1.ReferenceRemoved{
				ActorId: id, ReferenceId: rid}}})
		}
		if present && (!believed || renewed) {
			out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
				ActorId: id, ReferenceId: rid, Reference: now.wire()}}})
			continue
		}
		if !present || now == was {
			continue
		}
		out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
			ActorId: id, ReferenceId: rid, Place: now.place, State: now.state, Tally: now.wire().Tally}}})
	}
	return out
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// cutUse leaves in u what a log may hold of a use, party holding every party
// member (VTT-1246, VTT-1248, VTT-1250, VTT-1251, VTT-1398, VTT-1402,
// VTT-1424, VTT-1430). Hand it forwardable's clone, never the event every seat
// shares.
func cutUse(u *vttv1.AbilityUsed, party map[string]bool) {
	u.Compared, u.UntoldActorIds = nil, nil
	byParty := party[u.GetActorId()]
	if !byParty {
		u.ReferenceId, u.EntryId = "", ""
	}
	// Judge a lookup by its own target_id, never the use's targets.
	u.Lookups = slices.DeleteFunc(u.Lookups, func(l *vttv1.AbilityUsed_Lookup) bool {
		onParty := party[l.GetTargetId()]
		return slices.ContainsFunc(l.GetKeys(), func(k *vttv1.AbilityUsed_Lookup_Key) bool {
			return slices.ContainsFunc(k.GetOperands(), func(o *vttv1.AbilityUsed_Operand) bool {
				return operandWithheld(o, byParty, onParty)
			})
		})
	})
	u.Rolls = slices.DeleteFunc(u.Rolls, func(r *vttv1.AbilityUsed_Roll) bool {
		// Judge a reading by its own target_id, never its roll's (VTT-1398).
		r.Readings = slices.DeleteFunc(r.Readings, func(reading *vttv1.AbilityUsed_Reading) bool {
			return slices.ContainsFunc(reading.GetOperands(), func(o *vttv1.AbilityUsed_Operand) bool {
				return operandWithheld(o, byParty, party[reading.GetTargetId()])
			})
		})
		onParty := party[r.GetTargetId()]
		read := len(r.Operands)
		r.Operands = slices.DeleteFunc(r.Operands, func(o *vttv1.AbilityUsed_Operand) bool {
			return operandWithheld(o, byParty, onParty)
		})
		if len(r.Operands) == read {
			return false
		}
		// Clear these: a die's size can be a value cut (VTT-1251). Drop the
		// roll with no die: its total states the value cut (VTT-1250).
		r.Sides = nil
		return len(r.GetResults()) == 0
	})
}

// cutQuestion leaves in ua what a log seeing now may hold of an open question
// (VTT-1454, VTT-1508). Hand it a clone, as cutUse. Keep a figure whole for the
// character asked: it cannot reply within a bound it does not know.
func cutQuestion(ua *vttv1.UseAsked, now sightView) {
	cutUse(ua.GetSoFar(), now.party)
	// A Given does not say whom it was asked of: cut the item whoever reads it.
	for _, g := range ua.GetGiven() {
		cutItem(g)
	}
	q := ua.GetQuestion()
	q.TargetIds = slices.DeleteFunc(q.GetTargetIds(), func(id string) bool { return !now.sees[id] })
	if now.eyes[q.GetAskedActorId()] {
		return
	}
	// VTT-1464. Who is offered tells how two teams stand (SPEC-031).
	q.TargetIds, q.AimsAtEnemy = nil, false
	q.SheetActorId, q.Items = "", nil
	byParty, onParty := now.party[ua.GetSoFar().GetActorId()], now.party[q.GetAboutTargetId()]
	withheld := func(ops []*vttv1.AbilityUsed_Operand) bool {
		return slices.ContainsFunc(ops, func(o *vttv1.AbilityUsed_Operand) bool { return operandWithheld(o, byParty, onParty) })
	}
	shown := func(f *vttv1.Question_Figure) *vttv1.Question_Figure {
		if withheld(f.GetOperands()) {
			return nil
		}
		return f
	}
	q.Budget, q.AtLeast, q.AtMost = shown(q.GetBudget()), shown(q.GetAtLeast()), shown(q.GetAtMost())
	// Withhold the options with the condition: one missing tells its value.
	if withheld(q.GetConditions()) {
		q.Options = nil
	}
	q.Conditions = nil
	for _, o := range q.GetOptions() {
		o.Cost = shown(o.GetCost())
	}
}

// cutItem takes the item out of a reply that chose one (VTT-1508).
func cutItem(g *vttv1.Given) {
	if g.ReferenceId != nil {
		g.ReferenceId, g.ChosenNames = nil, nil
	}
}

// SPEC-016, VTT-1430. Judge word_scope as well: the word is that scope's.
func operandWithheld(o *vttv1.AbilityUsed_Operand, byParty, onParty bool) bool {
	if o.GetWordScope() != vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED && scopeWithheld(o.GetWordScope(), byParty, onParty) {
		return true
	}
	return scopeWithheld(o.GetScope(), byParty, onParty)
}

// Keep these ifs, never a switch (tools/mutation-scope.md).
func scopeWithheld(scope vttv1.AbilityUsed_Operand_Scope, byParty, onParty bool) bool {
	if scope == vttv1.AbilityUsed_Operand_SCOPE_TARGET {
		return !onParty
	}
	if scope == vttv1.AbilityUsed_Operand_SCOPE_CASTER || scope == vttv1.AbilityUsed_Operand_SCOPE_ITEM {
		return !byParty
	}
	return true
}

// forwardable is a copy of env without its issuer or any cause (SPEC-016).
// Clone before clearing: every seat and the DM share env.
func forwardable(env *vttv1.Envelope) *vttv1.Envelope {
	c := proto.Clone(env).(*vttv1.Envelope)
	c.ParticipantId = ""
	c.ActorRole = ""
	switch p := c.GetPayload().(type) {
	case *vttv1.Envelope_TokenMoved:
		p.TokenMoved.Reason = ""
	case *vttv1.Envelope_ResourceChanged:
		p.ResourceChanged.Reason = ""
	case *vttv1.Envelope_ConditionApplied:
		p.ConditionApplied.Source = ""
	case *vttv1.Envelope_ConditionRemoved:
		p.ConditionRemoved.Reason = ""
	case *vttv1.Envelope_TokenDescribed:
		p.TokenDescribed.GmName, p.TokenDescribed.GmNotes = "", ""
	}
	return c
}
