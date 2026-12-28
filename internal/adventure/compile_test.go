package adventure_test

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
)

// TestASceneWithNoTilesLoadsAndCompilesWithNoTerrain pins Patrik's ruling
// (2026-08-13): a scene declaring no "tiles" key at all is legal — exactly
// what every scene was before maps-as-geometry existed — and must load and
// compile cleanly forever, since this format is written by third parties
// and by an LLM and an existing scene file must keep working. testdata/valid
// is the fixture for this (none of its five scenes/*.json files declares
// "tiles" — deliberately: that fixture's own point is scene/actor/placement
// ORDER, not terrain, so its natural no-tiles shape doubles as this
// contract's proof rather than needing a second, purpose-built fixture).
func TestASceneWithNoTilesLoadsAndCompilesWithNoTerrain(t *testing.T) {
	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/valid", rs)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	sc := firstSceneCreated(t, got)
	if len(sc.GetTiles()) != 0 {
		t.Fatalf("Tiles = %v, want empty (testdata/valid declares no terrain)", sc.GetTiles())
	}
}

// TestCompileValidFixtureExactEnvelopeList is the hand-derived golden the
// brief requires: every field of every envelope Compile produces for
// testdata/valid, in the EXACT binding order (AdventureLoaded; scenes,
// file-name order; actors, file-name order; placements, scene order then
// declared order; notes, declared order; opening narration last).
// Envelopes carry payloads only — asserted separately below.
//
// "brace-yard" has FIVE scenes (cellar/gate/hall/loft/yard) and THREE
// actors (review-fix, p12-task-2 fix wave item 1): a one-scene fixture
// cannot distinguish a correct file-name-order slice walk from a broken
// map-iteration one — with 5 scenes (5! = 120 orderings) a map-iteration
// mutation of Compile is overwhelmingly unlikely to coincidentally match
// this golden by chance, so this test actually pins the ordering claim
// instead of trivially passing regardless of it.
// VTT-240
func TestCompileValidFixtureExactEnvelopeList(t *testing.T) {
	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/valid", rs)
	if err != nil {
		t.Fatal(err)
	}
	st := engine.NewState()

	got, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatal(err)
	}

	want := []*vttv1.Envelope{
		{Payload: &vttv1.Envelope_AdventureLoaded{AdventureLoaded: &vttv1.AdventureLoaded{
			AdventureId: "brace-yard", Name: "Brace Yard",
		}}},
		{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: "band", Name: "The Band",
		}}},
		{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: "pack", Name: "The Pack",
			Stances: []*vttv1.TeamStance{
				{TeamId: "band", Stance: vttv1.Stance_STANCE_ENEMY},
			},
		}}},
		// scenes/*.json file-name order: cellar, gate, hall, loft, yard. None
		// of these fixture scenes declares "tiles" (Patrik's ruling,
		// 2026-08-13: tiles is optional, and this fixture is about
		// scene/actor/placement ORDER, not terrain — terrain fidelity is
		// internal/mapdef's own concern and internal/adventure's cross-path
		// test, TestBothLoadPathsEmitIdenticalSceneEvents, below), so each
		// SceneCreated below carries no Tiles at all.
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: "cellar", Name: "The Cellar", GridWidth: 6, GridHeight: 6,
		}}},
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: "gate", Name: "The Gate", GridWidth: 8, GridHeight: 8,
		}}},
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: "hall", Name: "The Hall", GridWidth: 7, GridHeight: 7,
		}}},
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: "loft", Name: "The Loft", GridWidth: 5, GridHeight: 5,
		}}},
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: "yard", Name: "The Yard", GridWidth: 10, GridHeight: 10,
		}}},
		// actors/*.json file-name order: brace-guard, grit-scout, vim-fighter.
		{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{
				ActorId:    "brace-guard",
				Name:       "Brace Guard",
				Kind:       vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
				TeamId:     "pack",
				Attributes: map[string]int32{"vim": 10, "vigor": 10, "brace": 14},
				Resources:  map[string]*vttv1.Resource{"focus": {Current: 10, Max: 10}},
			},
		}}},
		{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{
				ActorId:    "grit-scout",
				Name:       "Grit Scout",
				Kind:       vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
				TeamId:     "pack",
				Attributes: map[string]int32{"vim": 8, "vigor": 16, "brace": 8},
				Resources:  map[string]*vttv1.Resource{"focus": {Current: 6, Max: 8}},
			},
		}}},
		{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{
				ActorId:    "vim-fighter",
				Name:       "Vim Fighter",
				Kind:       vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
				TeamId:     "band",
				Attributes: map[string]int32{"vim": 14, "vigor": 12, "brace": 10},
				Resources:  map[string]*vttv1.Resource{"focus": {Current: 8, Max: 10}},
			},
		}}},
		// placements: scene order (cellar, gate, hall, loft, yard), then
		// declared (array) order within each scene.
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-scout", SceneId: "cellar", ActorId: "grit-scout",
			Position: &vttv1.GridPosition{X: 1, Y: 1},
		}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-vim-2", SceneId: "gate", ActorId: "vim-fighter",
			Position: &vttv1.GridPosition{X: 0, Y: 0},
		}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-brace-2", SceneId: "hall", ActorId: "brace-guard",
			Position: &vttv1.GridPosition{X: 2, Y: 2},
		}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-scout-2", SceneId: "loft", ActorId: "grit-scout",
			Position: &vttv1.GridPosition{X: 3, Y: 3},
		}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-vim", SceneId: "yard", ActorId: "vim-fighter",
			Position: &vttv1.GridPosition{X: 2, Y: 3},
		}}},
		{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-brace", SceneId: "yard", ActorId: "brace-guard",
			Position: &vttv1.GridPosition{X: 5, Y: 5},
			Name:     "a guard in grey", Notes: "He watches the well.",
			GmName: "Brace", GmNotes: "Paid by the smugglers.",
		}}},
		{Payload: &vttv1.Envelope_NoteUpserted{NoteUpserted: &vttv1.NoteUpserted{
			Key: "yard-rumor", Title: "Yard Rumor", Text: "Something stirs behind the well.",
			Visibility: vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC,
		}}},
		{Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{
			Text: "The yard is quiet before the bell rings.",
		}}},
	}

	assertEnvelopes(t, got, want)

	for i, e := range got {
		if e.EventId != "" || e.Sequence != 0 || e.SessionId != "" ||
			e.ActorRole != "" || e.ParticipantId != "" || e.OccurredAt != nil {
			t.Errorf("envelope[%d] carries more than a payload (sequence/session/participant/event_id/actor_role/occurred_at must all be zero — the caller of AppendBatch stamps them): %v", i, e)
		}
	}
}

// TestBothLoadPathsEmitIdenticalSceneEvents is maps-as-geometry Task 4's
// central guard: a standalone map and the same scene embedded in an
// adventure must produce byte-identical scene events, or the two formats
// will drift and only one of them will ever be tested. testdata/cellar-adv's
// single scene carries the same tiles/overrides/objects/placements as
// internal/mapdef/testdata/valid/cellar.json.
//
// BOTH PATHS ARE POINTED AT THE SAME ART ROOT, testdata/cellar-adv/art, and
// they have to be or the comparison means nothing: since
// 2026-09-02-art-is-a-flat-library Task 3 an art name that is not installed
// degrades to a plain square, so two paths reading two different (or two
// empty) art directories would agree perfectly on a scene with no art in it
// at all. The adventure side reaches that directory the only way it can —
// adventure.Load derives <dir>/art itself — and the standalone side is handed
// it explicitly. The fixture's .png files hold the string "fake-png" rather
// than image bytes, because internal/artlib confirms a picture exists and
// never reads one.
//
// This test lives HERE rather than in internal/mapdef (where the maps-as-
// geometry task brief's own draft placed it) deliberately: it must import
// both mapdef and adventure to exercise both load paths, and mapdef must
// never import adventure (.go-arch-lint.yml; a map loads standalone, spec
// §4.3) — adventure, which already may depend on mapdef, is the one
// direction that needs no arch-lint exception to host a genuine two-path
// test. It is also not two calls into the same helper: mapdef.Compile
// (called via mapdef.Load, then Compile against the art directory — it read
// "mapdef.Load+LoadPack" until 2026-09-02-art-is-a-flat-library Task 7 deleted
// that loader, which contradicted this file's own fixture doc below) and
// adventure.Compile (called via
// adventure.Load) are two independently-invoked public entry points that
// happen to share ONE construction site inside (mapdef.BuildSceneCreated,
// internal/mapdef/compile.go) — this test is what proves that sharing is
// real, not merely claimed.
func TestBothLoadPathsEmitIdenticalSceneEvents(t *testing.T) {
	m, err := mapdef.Load("../mapdef/testdata/valid/cellar.json")
	if err != nil {
		t.Fatal(err)
	}
	standalone, _, err := mapdef.Compile(m, "testdata/cellar-adv/art")
	if err != nil {
		t.Fatal(err)
	}

	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/cellar-adv", rs)
	if err != nil {
		t.Fatal(err)
	}
	embedded, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}

	want := firstSceneCreated(t, standalone)
	got := firstSceneCreated(t, embedded)
	if !proto.Equal(want, got) {
		t.Fatalf("the two load paths diverged:\nstandalone: %v\nembedded:   %v", want, got)
	}
}

// firstSceneCreated pulls the one SceneCreated payload a compiled batch must
// carry.
func firstSceneCreated(t *testing.T, envs []*vttv1.Envelope) *vttv1.SceneCreated {
	t.Helper()
	for _, e := range envs {
		if sc := e.GetSceneCreated(); sc != nil {
			return sc
		}
	}
	t.Fatal("no SceneCreated found in the compiled batch")
	return nil
}

// TestCompileFailsLoudWhenAnOverrideHasNoPackToResolveAgainst moved to
// load_test.go's TestLoadInvalidFixtures ("scene-override-unresolvable"
// case): the check itself moved from Compile to Load (loadScenes now calls
// mapdef.BuildSceneCreated as a dry run — see load.go's doc comment on that
// call), because an adventure-format spec §7 violation belongs at boot, not
// at the table. Compile's own delegation into mapdef.BuildSceneCreated
// (compile.go) is unchanged and still wraps any error with the failing
// scene's id — a hand-constructed *Adventure that bypasses Load entirely
// (the same shape TestCompileHandlesLopsidedAdventureShapes already
// exercises for other reasons) can in principle still reach it, but that is
// no longer the primary guarantee this package tests for.

func assertEnvelopes(t *testing.T, got, want []*vttv1.Envelope) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d envelopes, want %d\n got: %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("envelope[%d]:\n got  %v\n want %v", i, got[i], want[i])
		}
	}
}

// TestCompileIsDeterministic pins the binding "two Compiles → deep-equal"
// requirement: Compile performs no map iteration that reaches the output
// order (every top-level walk is over Adventure's own slices, in Load
// order), so calling it repeatedly against the same (adv, st) must always
// produce identical results. Runs 10 rounds (not just 2) against the
// 5-scene/3-actor fixture (review-fix, p12-task-2 fix wave item 1) — Go's
// map iteration order is re-randomized per range statement, so a
// map-based regression would very likely disagree with itself across
// several rounds even where two calls happened to agree once.
func TestCompileIsDeterministic(t *testing.T) {
	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/valid", rs)
	if err != nil {
		t.Fatal(err)
	}
	st := engine.NewState()

	first, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatal(err)
	}
	for round := 1; round < 10; round++ {
		got, _, err := adventure.Compile(adv, st)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(first) {
			t.Fatalf("round %d: got %d envelopes, want %d (same as round 0)", round, len(got), len(first))
		}
		for i := range first {
			if !proto.Equal(got[i], first[i]) {
				t.Errorf("round %d, envelope[%d]:\n got  %v\n want %v (round 0's result)", round, i, got[i], first[i])
			}
		}
	}
}

// TestCompileDoesNotMutateState mirrors internal/engine's own no-op-arm
// tests: Compile is a pure function over (adv, st) — it must not touch st.
func TestCompileDoesNotMutateState(t *testing.T) {
	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/valid", rs)
	if err != nil {
		t.Fatal(err)
	}
	st := engine.NewState()
	before := st.Snapshot()

	if _, _, err := adventure.Compile(adv, st); err != nil {
		t.Fatal(err)
	}
	after := st.Snapshot()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("Compile must not mutate st")
	}
}

// TestCompileCollisions pins the binding "collision checks vs st BEFORE any
// output" requirement, one seeded collision at a time (scene, actor, token,
// note — every id/key kind Compile could emit): a colliding id/key rejects
// the whole call and emits NOTHING, not a partial batch.
func TestCompileCollisions(t *testing.T) {
	rs := loadFixtureRuleset(t)
	adv, err := adventure.Load("testdata/valid", rs)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		seed    func(*engine.State)
		wantErr string
	}{
		{
			name: "scene id collision",
			seed: func(st *engine.State) {
				st.Scenes["yard"] = engine.Scene{ID: "yard", Name: "Existing Yard", GridWidth: 4, GridHeight: 4}
			},
			wantErr: `scene id "yard"`,
		},
		{
			name: "actor id collision",
			seed: func(st *engine.State) {
				st.Actors["brace-guard"] = &vttv1.Actor{ActorId: "brace-guard", Name: "Existing"}
			},
			wantErr: `actor id "brace-guard"`,
		},
		{
			name: "token id collision",
			seed: func(st *engine.State) {
				st.Tokens["tok-vim"] = engine.Token{ID: "tok-vim", SceneID: "elsewhere", ActorID: "someone-else", X: 1, Y: 1}
			},
			wantErr: `token id "tok-vim"`,
		},
		{
			name: "note key collision",
			seed: func(st *engine.State) {
				st.Notes["yard-rumor"] = engine.Note{Title: "Existing", Text: "already here"}
			},
			wantErr: `note key "yard-rumor"`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := engine.NewState()
			c.seed(st)

			envs, _, err := adventure.Compile(adv, st)
			if err == nil {
				t.Fatal("want error, got nil")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), c.wantErr)
			}
			if envs != nil {
				t.Errorf("want nil envelopes on collision (nothing emitted), got %d", len(envs))
			}
		})
	}
}

// TestCompileHandlesLopsidedAdventureShapes drives Compile with legal
// adventures where ONE part dominates, which Compile owes an answer rather
// than a crash. Each `+` in compile.go's envelope capacity is a mutation site
// and `make([]T, 0, n)` panics for negative n, so a dominating term can turn
// an arithmetic mutant into a crash. Capacity is asserted, not only the count:
// a wrong but positive hint is otherwise invisible.
func TestCompileHandlesLopsidedAdventureShapes(t *testing.T) {
	scene := func(i int, placements ...adventure.Placement) adventure.AdventureScene {
		return adventure.AdventureScene{
			ID: "s" + string(rune('a'+i)), Name: "S", GridW: 10, GridH: 10,
			// No Tiles: this test is about envelope-count/capacity for
			// lopsided shapes, not terrain, and tiles is optional (Patrik's
			// ruling, 2026-08-13).
			Placements: placements,
		}
	}
	actor := func(i int) adventure.AdventureActor {
		return adventure.AdventureActor{ID: "a" + string(rune('a'+i)), Name: "A"}
	}

	manyScenes := make([]adventure.AdventureScene, 0, 12)
	for i := range 12 {
		manyScenes = append(manyScenes, scene(i))
	}
	manyActors := make([]adventure.AdventureActor, 0, 12)
	for i := range 12 {
		manyActors = append(manyActors, actor(i))
	}
	manyNotes := make([]adventure.AdventureNote, 0, 12)
	for i := range 12 {
		manyNotes = append(manyNotes, adventure.AdventureNote{
			Key: "k" + string(rune('a'+i)), Title: "T", Text: "x",
		})
	}
	// Coordinates stay inside the 10x10 grid below: an adventure Load would
	// reject is not one Compile "owes an answer to", and the comment above
	// leans on these being legal shapes.
	crowd := make([]adventure.Placement, 0, 12)
	for i := range 12 {
		crowd = append(crowd, adventure.Placement{
			TokenID: "t" + string(rune('a'+i)), ActorID: "aa", X: int32(i % 10), Y: int32(i / 10),
		})
	}

	cases := []struct {
		name string
		adv  *adventure.Adventure
		// 1 AdventureLoaded + scenes + actors + placements + notes + 1 narration
		wantEnvelopes int
	}{
		{"scenes dominate", &adventure.Adventure{Scenes: manyScenes}, 1 + 12 + 1},
		{"actors dominate", &adventure.Adventure{Actors: manyActors}, 1 + 12 + 1},
		{"notes dominate", &adventure.Adventure{Notes: manyNotes}, 1 + 12 + 1},
		{"placements dominate", &adventure.Adventure{
			Scenes: []adventure.AdventureScene{scene(0, crowd...)},
			Actors: []adventure.AdventureActor{actor(0)},
		}, 1 + 1 + 1 + 12 + 1},
		{"everything empty", &adventure.Adventure{}, 1 + 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.adv.ID, tc.adv.Name = "adv", "Adv"
			tc.adv.OpeningNarration = "it begins"
			got, _, err := adventure.Compile(tc.adv, engine.NewState())
			if err != nil {
				t.Fatalf("Compile: unexpected error: %v", err)
			}
			if len(got) != tc.wantEnvelopes {
				t.Errorf("Compile produced %d envelopes, want %d", len(got), tc.wantEnvelopes)
			}
			if cap(got) != len(got) {
				t.Errorf("Compile returned cap %d for %d envelopes: the capacity hint is meant to be "+
					"exact, so a mismatch means the expression no longer counts what it allocates",
					cap(got), len(got))
			}
		})
	}
}

// TestAPlacementCarriesItsFourTextsIntoTokenPlaced pins the four optional keys
// of a placement through load and compile.
func TestAPlacementCarriesItsFourTextsIntoTokenPlaced(t *testing.T) {
	adv, err := adventure.Load("testdata/valid", loadFixtureRuleset(t))
	if err != nil {
		t.Fatal(err)
	}
	var loaded *adventure.Placement
	for _, sc := range adv.Scenes {
		for i := range sc.Placements {
			if sc.Placements[i].TokenID == "tok-brace" {
				loaded = &sc.Placements[i]
			}
		}
	}
	want := adventure.Placement{TokenID: "tok-brace", ActorID: "brace-guard", X: 5, Y: 5,
		Name: "a guard in grey", Notes: "He watches the well.", GMName: "Brace", GMNotes: "Paid by the smugglers."}
	if loaded == nil || *loaded != want {
		t.Fatalf("loaded placement = %+v, want %+v", loaded, want)
	}
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range envs {
		if tp := e.GetTokenPlaced(); tp.GetTokenId() == "tok-brace" {
			if tp.GetName() != want.Name || tp.GetNotes() != want.Notes || tp.GetGmName() != want.GMName || tp.GetGmNotes() != want.GMNotes {
				t.Fatalf("TokenPlaced = %v, want the placement's four texts", tp)
			}
			return
		}
	}
	t.Fatal("compile emitted no TokenPlaced for tok-brace")
}
