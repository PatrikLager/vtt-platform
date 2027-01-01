package adventure

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Size/anchor limits mirroring the world layer's caps (internal/engine/
// apply.go's unexported maxNoteKeyBytes/maxNoteTitleBytes/maxTextBytes:
// 128/256/8192). engine does not export those constants, so this package
// cannot import and compare against them directly — they are MIRRORED here
// as local literals instead, with format_test.go's TestSizeCapsMirrorEngine
// pinning the exact literal values (128/256/8192) so a change to either
// side is at least visible as a failing assertion naming both constants,
// even though no compiler-enforced link between the two packages exists.
// If engine's caps ever change, a human must re-sync both sides by hand.
const (
	maxNoteKeyBytes   = 128
	maxNoteTitleBytes = 256
	maxTextBytes      = 8192 // shared by note text AND opening narration, exactly as engine's maxTextBytes is shared by note text and NarrationAdded.text

	// maxIDBytes mirrors internal/engine's bound on an id (SPEC-018).
	maxIDBytes = 128
)

// supportedFormatVersions holds the format_version values Load accepts; add a
// new adventure format's value here. TestLoadRejectsMissingFormatVersion and
// TestLoadInvalidFixtures hold the refusal of any other.
var supportedFormatVersions = map[string]bool{"1": true}

// Load reads and validates the adventure directory at dir against rs, the
// ruleset it declares: strict JSON, the ruleset id, each statblock's
// vocabulary, every byte cap and uniqueness rule within the adventure, its
// teams with one stance for each pair, each actor's team, and each placement.
// Every error names the offending file and field, and the first one returns
// (nil, err).
func Load(dir string, rs *rules.Ruleset) (*Adventure, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("adventure: load %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("adventure: load %s: not a directory", dir)
	}

	manifest, err := loadManifest(filepath.Join(dir, "adventure.json"))
	if err != nil {
		return nil, err
	}
	if manifest.Ruleset != rs.ID {
		// The existing wording is preserved verbatim — it is what a boot
		// failure prints — and ErrRulesetMismatch is appended so a caller
		// reading a MULTI-TABLE directory can skip this adventure without
		// matching on the sentence. Every other error from Load means the
		// adventure is malformed and must still fail loud.
		return nil, fmt.Errorf("adventure: %s: field %q: declares ruleset %q, but the served ruleset is %q (%w)",
			filepath.Join(dir, "adventure.json"), "ruleset", manifest.Ruleset, rs.ID, ErrRulesetMismatch)
	}
	if len(manifest.OpeningNarration) == 0 {
		return nil, fieldErr(filepath.Join(dir, "adventure.json"), "opening_narration", "must not be empty")
	}
	if len(manifest.OpeningNarration) > maxTextBytes {
		return nil, fieldErr(filepath.Join(dir, "adventure.json"), "opening_narration",
			fmt.Sprintf("must be at most %d bytes, got %d", maxTextBytes, len(manifest.OpeningNarration)))
	}

	teams, stances, err := manifestTeams(filepath.Join(dir, "adventure.json"), manifest)
	if err != nil {
		return nil, err
	}

	actors, actorIDs, err := loadActors(filepath.Join(dir, "actors"), rs, teams)
	if err != nil {
		return nil, err
	}

	// AN ADVENTURE'S ART TRAVELS INSIDE IT, in its own flat art/ directory
	// resolved by the same internal/artlib a campaign's art/ is (controller's
	// ruling, 2026-09-03, recorded in the art-is-a-flat-library plan's
	// pre-flight section). An adventure is a bundle you hand to someone, so
	// its art must go with it; installing it into the campaign's own art/
	// would collide by construction, since two adventures shipping masonry-1
	// would fight over a name the DM never chose. Absent art/ is legal and
	// ordinary — those scenes draw from the built-in vocabulary and warn.
	artDir := filepath.Join(dir, "art")
	// The same boot-time strictness cmd/vtt's loadMapsDir applies to a
	// campaign's art/ (artRootIsOpenable, maps.go), for the same reason
	// (Patrik's ruling, 2026-09-03): an art/ that exists and cannot be opened
	// fails HERE, where an operator is starting a server and can fix it, while
	// adventure.Compile degrades the identical condition to a warning when a
	// DM issues load_adventure mid-session. Load runs at boot only.
	if root, openErr := os.OpenRoot(artDir); openErr == nil {
		_ = root.Close()
	} else if !os.IsNotExist(openErr) {
		return nil, fmt.Errorf("adventure: art dir %s: %w", artDir, openErr)
	}

	scenes, err := loadScenes(filepath.Join(dir, "scenes"), actorIDs, artDir)
	if err != nil {
		return nil, err
	}

	notes, err := loadNotes(filepath.Join(dir, "notes"))
	if err != nil {
		return nil, err
	}

	if len(scenes) == 0 && len(actors) == 0 && len(notes) == 0 {
		return nil, fmt.Errorf("adventure: %s: empty adventure — no scenes, actors, or notes (a manifest alone is a mistake)", dir)
	}

	return &Adventure{
		ID:               manifest.ID,
		Name:             manifest.Name,
		RulesetID:        manifest.Ruleset,
		OpeningNarration: manifest.OpeningNarration,
		Scenes:           scenes,
		Actors:           actors,
		Notes:            notes,
		Teams:            teams,
		stances:          stances,
		ArtDir:           artDir,
		GuidePath:        filepath.Join(dir, "guide.md"),
	}, nil
}

// --- adventure.json ---

// maxNameBytes mirrors internal/engine's bound on a name (SPEC-018).
const maxNameBytes = 256

type manifestJSON struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	FormatVersion    string       `json:"format_version"`
	Ruleset          string       `json:"ruleset"`
	OpeningNarration string       `json:"opening_narration"`
	Teams            []teamJSON   `json:"teams"`
	Stances          []stanceJSON `json:"stances"`
}

type teamJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type stanceJSON struct {
	Between []string `json:"between"`
	Stance  string   `json:"stance"`
}

var stanceWords = map[string]vttv1.Stance{
	"enemy":   vttv1.Stance_STANCE_ENEMY,
	"neutral": vttv1.Stance_STANCE_NEUTRAL,
	"allied":  vttv1.Stance_STANCE_ALLIED,
}

// manifestTeams checks the manifest's teams, then that each two of them have
// exactly one stance (VTT-1278, VTT-1279, VTT-1280, VTT-1281).
func manifestTeams(path string, raw *manifestJSON) ([]Team, map[[2]string]vttv1.Stance, error) {
	listed := map[string]bool{}
	teams := make([]Team, 0, len(raw.Teams))
	for i, tm := range raw.Teams {
		id, name := fmt.Sprintf("teams[%d].id", i), fmt.Sprintf("teams[%d].name", i)
		switch {
		case tm.ID == "":
			return nil, nil, fieldErr(path, id, "must not be empty")
		case len(tm.ID) > maxIDBytes:
			return nil, nil, fieldErr(path, id, fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(tm.ID)))
		case listed[tm.ID]:
			return nil, nil, fieldErr(path, id, fmt.Sprintf("duplicate team id %q", tm.ID))
		case tm.Name == "":
			return nil, nil, fieldErr(path, name, "must not be empty")
		case len(tm.Name) > maxNameBytes:
			return nil, nil, fieldErr(path, name, fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(tm.Name)))
		}
		listed[tm.ID] = true
		teams = append(teams, Team(tm))
	}
	stances := map[[2]string]vttv1.Stance{}
	for i, s := range raw.Stances {
		between := fmt.Sprintf("stances[%d].between", i)
		if len(s.Between) != 2 {
			return nil, nil, fieldErr(path, between, fmt.Sprintf("must name two teams, got %d", len(s.Between)))
		}
		a, b := s.Between[0], s.Between[1]
		for _, id := range s.Between {
			if !listed[id] {
				return nil, nil, fieldErr(path, between, fmt.Sprintf("unknown team %q", id))
			}
		}
		if a == b {
			return nil, nil, fieldErr(path, between, fmt.Sprintf("names %q twice", a))
		}
		if _, ok := stances[pairOf(a, b)]; ok {
			return nil, nil, fieldErr(path, between, fmt.Sprintf("%q and %q already have a stance", a, b))
		}
		stance, ok := stanceWords[s.Stance]
		if !ok {
			return nil, nil, fieldErr(path, fmt.Sprintf("stances[%d].stance", i), fmt.Sprintf(
				"unknown stance %q (want %q, %q or %q)", s.Stance, "enemy", "neutral", "allied"))
		}
		stances[pairOf(a, b)] = stance
	}
	for i, a := range teams {
		for _, b := range teams[i+1:] {
			if _, ok := stances[pairOf(a.ID, b.ID)]; !ok {
				return nil, nil, fieldErr(path, "stances", fmt.Sprintf("no stance between %q and %q", a.ID, b.ID))
			}
		}
	}
	return teams, stances, nil
}

func loadManifest(path string) (*manifestJSON, error) {
	var raw manifestJSON
	if err := decodeStrict(path, &raw); err != nil {
		return nil, err
	}
	if raw.ID == "" {
		return nil, fieldErr(path, "id", "must not be empty")
	}
	if len(raw.ID) > maxIDBytes {
		return nil, fieldErr(path, "id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
	}
	if raw.Name == "" {
		return nil, fieldErr(path, "name", "must not be empty")
	}
	if len(raw.Name) > maxNameBytes {
		return nil, fieldErr(path, "name", fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(raw.Name)))
	}
	if !supportedFormatVersions[raw.FormatVersion] {
		return nil, fieldErr(path, "format_version", fmt.Sprintf("unsupported value %q (want \"1\")", raw.FormatVersion))
	}
	if raw.Ruleset == "" {
		return nil, fieldErr(path, "ruleset", "must not be empty")
	}
	return &raw, nil
}

// --- actors/*.json (one statblock instance per file) ---

type actorJSON struct {
	ActorID string `json:"actor_id"`
	Name    string `json:"name"`
	// What this creature IS — see actorKinds below for the vocabulary and for
	// why an authored actor may not leave it out.
	Kind string `json:"kind"`
	Team string `json:"team"`
	// Keep these pointers: a value written as null must be seen (VTT-670).
	Attributes map[string]*int32           `json:"attributes"`
	Resources  map[string]*resourceValJSON `json:"resources"`
	// Keep this a pointer: a reference written as null must be seen (VTT-1073).
	References map[string]*referenceJSON `json:"references"`
	Categories map[string]string         `json:"categories"`
	// Keep the numbers pointers: one written as null must be seen (VTT-1412).
	PerValue map[string]map[string]*int32 `json:"per_value"`
}

// actorKinds is the authored vocabulary for an actor's kind, and the whole of
// it: two names, mapping one-for-one onto the two ActorKind values that mean
// something. ACTOR_KIND_UNSPECIFIED has no name here ON PURPOSE — it is the
// absence this field exists to abolish, and giving it a spelling would hand an
// author a way to write the silence down and call it an answer.
//
// SHORT NAMES rather than the wire's ACTOR_KIND_ constants, following the
// terrain vocabulary this format already borrows (mapdef.StandardTile: a scene
// says "wall", not TILE_KIND_WALL). They are the wire names' own suffixes
// lowercased, so the mapping is legible in both directions rather than a
// second vocabulary for the same idea.
var actorKinds = map[string]vttv1.ActorKind{
	"party_member": vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
	"non_party":    vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
}

// actorKindNames is actorKinds' key set in a stable order, for error messages
// — a map range would offer the two answers in a different order each run,
// which is a diff in every failure output and a coin toss in a golden.
// format_test.go's TestActorKindNamesAreExactlyTheVocabulary pins the two
// against each other, since this is the same fact written down twice.
var actorKindNames = []string{"party_member", "non_party"}

type resourceValJSON struct {
	// Keep this a pointer: a current left out must be seen (VTT-670).
	Current *int32 `json:"current"`
	Max     *int32 `json:"max"`
	Min     *int32 `json:"min"`
}

type referenceJSON struct {
	EntryID string `json:"entry_id"`
	Place   string `json:"place"`
	State   string `json:"state"`
	Tally   *int32 `json:"tally"`
}

// loadActors decodes every actors/*.json file in file-name order, which Compile
// keeps, checking its KIND, team, keys (SheetKeyFault), categories and numbers
// per value (SheetCategoryFault; VTT-1406, VTT-1412), values (actorValues), then
// references (VTT-1115, VTT-1116) and the spend rule over them (VTT-1117).
func loadActors(dir string, rs *rules.Ruleset, teams []Team) ([]AdventureActor, map[string]bool, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	actorIDs := map[string]bool{}
	out := make([]AdventureActor, 0, len(paths))
	for _, path := range paths {
		var raw actorJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, nil, err
		}
		if raw.ActorID == "" {
			return nil, nil, fieldErr(path, "actor_id", "must not be empty")
		}
		if len(raw.ActorID) > maxIDBytes {
			return nil, nil, fieldErr(path, "actor_id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ActorID)))
		}
		if raw.Name == "" {
			return nil, nil, fieldErr(path, "name", "must not be empty")
		}
		if len(raw.Name) > maxNameBytes {
			return nil, nil, fieldErr(path, "name", fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(raw.Name)))
		}
		if seen[raw.ActorID] {
			return nil, nil, fieldErr(path, "actor_id", fmt.Sprintf("duplicate actor id %q", raw.ActorID))
		}
		seen[raw.ActorID] = true

		// AN AUTHORED ACTOR MUST SAY WHAT IT IS, and this is the one place in
		// the format where absence is refused rather than given a meaning
		// (actor-kind plan Task 7; visibility spec §5.1).
		//
		// It is the opposite ruling to "tiles is optional" (loadScenes' doc
		// comment) and the difference is what makes both right. An absent
		// tiles map MEANS something coherent — this scene has no terrain — and
		// a file written before terrain existed keeps loading. An absent kind
		// means "not a party member", which is not a coherent default but a
		// WRONG ANSWER for three of the five actors this repo ships: the Human
		// Fighter, Hollis Ketch and Mara Voss would each drop off their own
		// party's roster the moment they turned a corner, which is the exact
		// regression the visibility spec's §5 exception exists to prevent.
		//
		// And the author is the one person who KNOWS. Adventure content is
		// written deliberately, in advance, by someone who decided what each
		// creature is for; add_actor — the improvised path, an LLM DM
		// inventing a bandit mid-session — is already refused when it stays
		// silent (gateway's validateAddActor). The prepared path being the
		// only one that could not speak was backwards.
		//
		// Refused at LOAD, so it fails at boot rather than at the table
		// (adventure-format spec §7's posture, which every rule in this file
		// follows).
		kind, ok := actorKinds[raw.Kind]
		if !ok {
			if raw.Kind == "" {
				return nil, nil, fieldErr(path, "kind", fmt.Sprintf(
					"must say what this creature IS — %q for a character the party knows about, "+
						"%q for one they must discover by seeing it; there is no default, because "+
						"an unstated kind cannot be told from a deliberate one",
					actorKindNames[0], actorKindNames[1]))
			}
			return nil, nil, fieldErr(path, "kind", fmt.Sprintf(
				"unknown kind %q (want %q or %q)", raw.Kind, actorKindNames[0], actorKindNames[1]))
		}

		if reason := actorTeamFault(raw.Team, teams); reason != "" {
			return nil, nil, fieldErr(path, "team", reason)
		}

		if f := rs.SheetKeyFault(slices.Collect(maps.Keys(raw.Attributes)), slices.Collect(maps.Keys(raw.Resources))); f != nil {
			return nil, nil, fieldErr(path, f.Field, f.Reason)
		}
		if f := rs.SheetCategoryFault(raw.Categories, wirePerValue(raw.PerValue)); f != nil {
			return nil, nil, fieldErr(path, f.Field, f.Reason)
		}
		attributes, resources, err := actorValues(path, raw)
		if err != nil {
			return nil, nil, err
		}
		perValue, err := actorPerValue(path, raw.PerValue)
		if err != nil {
			return nil, nil, err
		}
		references, err := actorReferences(path, raw.References)
		if err != nil {
			return nil, nil, err
		}
		if f := rs.SheetReferenceFault(wireReferences(references)); f != nil {
			return nil, nil, fieldErr(path, f.Field, f.Reason)
		}
		if f := rs.SheetSpendFault(wireReferences(references), slices.Collect(maps.Keys(raw.Resources))); f != nil {
			return nil, nil, fieldErr(path, f.Field, f.Reason)
		}

		actorIDs[raw.ActorID] = true
		out = append(out, AdventureActor{
			ID: raw.ActorID, Name: raw.Name, Kind: kind, Team: raw.Team,
			Attributes: attributes,
			Resources:  resources,
			References: references,
			Categories: raw.Categories,
			PerValue:   perValue,
		})
	}
	return out, actorIDs, nil
}

// wirePerValue answers raw's words for SheetCategoryFault: every number is 0.
func wirePerValue(raw map[string]map[string]*int32) map[string]*vttv1.PerValue {
	out := make(map[string]*vttv1.PerValue, len(raw))
	for key, numbers := range raw {
		held := &vttv1.PerValue{Numbers: make(map[string]int32, len(numbers))}
		for word := range numbers {
			held.Numbers[word] = 0
		}
		out[key] = held
	}
	return out
}

// actorPerValue refuses a number written as null (VTT-1412).
func actorPerValue(path string, raw map[string]map[string]*int32) (map[string]map[string]int32, error) {
	var out map[string]map[string]int32
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		numbers := make(map[string]int32, len(raw[key]))
		for _, word := range slices.Sorted(maps.Keys(raw[key])) {
			v := raw[key][word]
			if v == nil {
				return nil, fieldErr(path, "per_value."+key+"."+word, "must be a number, 0 included, not null")
			}
			numbers[word] = *v
		}
		if out == nil {
			out = map[string]map[string]int32{}
		}
		out[key] = numbers
	}
	return out, nil
}

// actorTeamFault is why team is not one of the manifest's teams, or "" (VTT-1276,
// VTT-1277).
func actorTeamFault(team string, teams []Team) string {
	ids := make([]string, len(teams))
	for i, tm := range teams {
		ids[i] = fmt.Sprintf("%q", tm.ID)
	}
	listed := "the adventure lists no team"
	if len(ids) > 0 {
		listed = "the adventure lists " + strings.Join(ids, ", ")
	}
	switch {
	case team == "":
		return "must say which of the adventure's teams this actor is on, by the team's id; " +
			"there is no default (" + listed + ")"
	case !slices.ContainsFunc(teams, func(tm Team) bool { return tm.ID == team }):
		return fmt.Sprintf("%q is not one of the adventure's teams (%s)", team, listed)
	}
	return ""
}

// Refuse an empty id, then a reference written null, before rs reads them
// (VTT-1115, VTT-1073).
func actorReferences(path string, raw map[string]*referenceJSON) (map[string]Reference, error) {
	if _, empty := raw[""]; empty {
		return nil, fieldErr(path, "references", "must not hold an empty id")
	}
	references := make(map[string]Reference, len(raw))
	for _, id := range slices.Sorted(maps.Keys(raw)) {
		r := raw[id]
		if r == nil {
			return nil, fieldErr(path, "references", fmt.Sprintf("reference %q must be an object giving its entry_id and place, not null", id))
		}
		references[id] = Reference(*r)
	}
	return references, nil
}

// Build fresh messages on every call: a compiled Actor must not share one with
// its Adventure.
func wireReferences(references map[string]Reference) map[string]*vttv1.Reference {
	out := make(map[string]*vttv1.Reference, len(references))
	for id, r := range references {
		out[id] = &vttv1.Reference{EntryId: r.EntryID, Place: r.Place, State: r.State, Tally: r.Tally}
	}
	return out
}

// actorValues refuses a value written as null and a resource whose current is
// null or left out (VTT-670), and a current over a max above 0. A max left out
// or null is no maximum.
func actorValues(path string, raw actorJSON) (map[string]int32, map[string]ResourceVal, error) {
	var attributes map[string]int32
	if raw.Attributes != nil {
		attributes = make(map[string]int32, len(raw.Attributes))
	}
	for _, name := range slices.Sorted(maps.Keys(raw.Attributes)) {
		v := raw.Attributes[name]
		if v == nil {
			return nil, nil, fieldErr(path, "attributes."+name, "must be a number, 0 included, not null")
		}
		attributes[name] = *v
	}
	resources := make(map[string]ResourceVal, len(raw.Resources))
	for _, name := range slices.Sorted(maps.Keys(raw.Resources)) {
		rv := raw.Resources[name]
		if rv == nil {
			return nil, nil, fieldErr(path, "resources."+name, "must be an object giving its current, not null")
		}
		if rv.Current == nil {
			return nil, nil, fieldErr(path, "resources."+name+".current", "must be a number, 0 included; a resource gives its current")
		}
		val := ResourceVal{Current: *rv.Current}
		if rv.Max != nil {
			val.Max = *rv.Max
		}
		if rv.Min != nil {
			val.Min = *rv.Min
		}
		if val.Max > 0 && val.Current > val.Max {
			return nil, nil, fieldErr(path, fmt.Sprintf("resources.%s.current", name), fmt.Sprintf("must not exceed max (%d > %d)", val.Current, val.Max))
		}
		if val.Current < val.Min {
			return nil, nil, fieldErr(path, fmt.Sprintf("resources.%s.current", name), fmt.Sprintf("must not be below min (%d < %d)", val.Current, val.Min))
		}
		resources[name] = val
	}
	return attributes, resources, nil
}

// --- scenes/*.json (one scene per file, placements declared inline) ---

// sceneJSON mirrors mapdef's own mapJSON shape for Tiles/Overrides/Objects
// (maps-as-geometry spec §4.1) — a scene IS a map (spec §4.3) — so the two
// formats decode identically field-for-field, with one deliberate difference:
// a scene has no "pack" key at all. Neither does mapJSON any more: 66ef637
// deleted that field along with the arm that named it, and what refuses a map
// declaring one now is decodeStrict's DisallowUnknownFields, as
// TestAMapDeclaringAPackOrAPackageIsStillRefused pins by asserting on
// `json: unknown field "pack"`. A scene never needed the key either — an
// adventure's art was embedded once for the whole bundle, never named per
// scene.
//
// THIS PARAGRAPH CARRIED TWO CLAIMS THAT HAD STOPPED BEING TRUE, corrected
// 2026-09-07: that mapJSON still kept a pack key for the refusal, and that a
// bundle-level refusal sat in Load. Both were true when written and both died
// with 66ef637; TestABundlesTilesDirectoryIsNotReadAtAll pins that a bundle
// shipping tiles/pack.json now loads with the directory unread.
type sceneJSON struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	GridWidth  int32               `json:"grid_width"`
	GridHeight int32               `json:"grid_height"`
	Tiles      map[string]string   `json:"tiles"`
	Overrides  map[string]string   `json:"overrides"`
	Objects    []mapdef.ObjectJSON `json:"objects"`
	Placements []placementJSON     `json:"placements"`
}

type placementJSON struct {
	TokenID string `json:"token_id"`
	ActorID string `json:"actor_id"`
	X       int32  `json:"x"`
	Y       int32  `json:"y"`
	Name    string `json:"name"`
	Notes   string `json:"notes"`
	GMName  string `json:"gm_name"`
	GMNotes string `json:"gm_notes"`
}

// loadScenes decodes every scenes/*.json file (file-name order), validating
// grid sanity (width/height >= 1), the tiles/overrides/objects completeness
// and bounds checks a standalone map file gets (spec §4.4) — reused directly
// from internal/mapdef rather than re-implemented, via the exported Check*
// functions load.go (mapdef) itself calls. TILES IS OPTIONAL (Patrik's
// ruling, 2026-08-13): a scene with no "tiles" key has no terrain, exactly
// as before this format existed — this format is written by third parties
// and by an LLM, and an existing scene file must keep loading. Once tiles
// carries ANY entry, completeness applies in full (CheckEverySquarePresent
// itself carries this rule now); an overrides entry with no tiles at all is
// its own refusal (CheckOverridesRequireTiles — an override names art for a
// square whose nature tiles declares, so there is nothing to attach it to
// with no tiles present). Also checked: that every square actually RESOLVES
// against the adventure's own art/ (below — bounds alone is not enough: an
// override naming art the bundle does not ship is a shape-valid,
// content-incomplete scene, and since 2026-09-02-art-is-a-flat-library Task 3
// that costs the square its picture and a warning rather than the scene),
// each placement's actor reference against actorIDs, each placement's
// coordinates against its own scene's grid, scene-id/token-id uniqueness
// WITHIN the adventure (token ids are unique across ALL scenes, not just
// within one — tracked via a running set as scenes are processed in
// file-name order), and finally that no placement starts inside a wall
// (also reused from mapdef — the one check the old scene-plus-four-numbers
// format could never even express, and a no-op when tiles is empty: no
// terrain declared means nothing to stand inside).
func loadScenes(dir string, actorIDs map[string]bool, artDir string) ([]AdventureScene, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	seenScene := map[string]bool{}
	seenToken := map[string]bool{}
	out := make([]AdventureScene, 0, len(paths))
	for _, path := range paths {
		var raw sceneJSON
		if err := decodeStrict(path, &raw); err != nil {
			return nil, err
		}
		if raw.ID == "" {
			return nil, fieldErr(path, "id", "must not be empty")
		}
		if len(raw.ID) > maxIDBytes {
			return nil, fieldErr(path, "id",
				fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(raw.ID)))
		}
		if raw.Name == "" {
			return nil, fieldErr(path, "name", "must not be empty")
		}
		if len(raw.Name) > maxNameBytes {
			return nil, fieldErr(path, "name", fmt.Sprintf("must be at most %d bytes, got %d", maxNameBytes, len(raw.Name)))
		}
		if seenScene[raw.ID] {
			return nil, fieldErr(path, "id", fmt.Sprintf("duplicate scene id %q", raw.ID))
		}
		seenScene[raw.ID] = true
		if raw.GridWidth < 1 {
			return nil, fieldErr(path, "grid_width", fmt.Sprintf("must be >= 1, got %d", raw.GridWidth))
		}
		if raw.GridHeight < 1 {
			return nil, fieldErr(path, "grid_height", fmt.Sprintf("must be >= 1, got %d", raw.GridHeight))
		}

		errf := func(field, msg string) error { return fieldErr(path, field, msg) }
		if err := mapdef.CheckEverySquarePresent(raw.Tiles, raw.GridWidth, raw.GridHeight, errf); err != nil {
			return nil, err
		}
		if err := mapdef.CheckTilesInsideGrid(raw.Tiles, raw.GridWidth, raw.GridHeight, errf); err != nil {
			return nil, err
		}
		if err := mapdef.CheckTileNamesKnown(raw.Tiles, errf); err != nil {
			return nil, err
		}
		if err := mapdef.CheckOverridesInsideGrid(raw.Overrides, raw.GridWidth, raw.GridHeight, errf); err != nil {
			return nil, err
		}
		if err := mapdef.CheckOverridesRequireTiles(raw.Tiles, raw.Overrides, errf); err != nil {
			return nil, err
		}
		objects := make([]mapdef.Object, 0, len(raw.Objects))
		for _, oj := range raw.Objects {
			objects = append(objects, oj.ToObject())
		}
		if err := mapdef.CheckObjectIDs(objects, errf); err != nil {
			return nil, err
		}
		if err := mapdef.CheckObjectFootprints(objects, raw.GridWidth, raw.GridHeight, errf); err != nil {
			return nil, err
		}

		// Every square must actually RESOLVE, not just satisfy the shape and
		// bounds checks above — spec §4.4's fuller promise. An Overrides
		// entry naming art written for a format_version this server does not
		// understand would
		// otherwise pass every check here and only surface later, at Compile
		// — "at the table" rather than "at boot" (adventure-format spec §7's
		// explicit posture, which every other rule in this function already
		// follows). Reuses the exact call compile.go's own delegation makes
		// (mapdef.BuildSceneCreated), discarding the result: a genuine dry
		// run of the one construction site this task exists to create, not
		// a second check that could drift from what Compile actually does.
		//
		// WHAT IT CATCHES HAS NARROWED TWICE, and both narrowings are
		// deliberate. It no longer catches an override naming art that is
		// simply NOT INSTALLED (art-is-a-flat-library Task 3), nor one naming
		// art that is installed and cannot be read (Patrik's ruling of
		// 2026-09-04, Task 4b — one corrupt sidecar was measured stopping a
		// server booting). Both are a warning on one square now, not a refusal
		// of the adventure. What is left is a sidecar declaring a
		// format_version LATER than this server understands, which says the
		// content is newer than the server rather than that a file is broken.
		// The warnings are discarded here (the
		// second `_`) exactly as compile.go discards them — nothing in this
		// package carries a warning to a caller yet, which is stated in
		// Compile's own doc comment.
		if _, _, err := mapdef.BuildSceneCreated(&mapdef.Map{
			ID: raw.ID, Name: raw.Name, GridW: raw.GridWidth, GridH: raw.GridHeight,
			Tiles: raw.Tiles, Overrides: raw.Overrides, Objects: objects,
		}, artDir); err != nil {
			return nil, fieldErr(path, "overrides", err.Error())
		}

		placements, err := loadPlacements(path, raw.Placements, raw.GridWidth, raw.GridHeight, actorIDs, seenToken)
		if err != nil {
			return nil, err
		}

		mp := make([]mapdef.Placement, len(placements))
		for i, p := range placements {
			mp[i] = mapdef.Placement(p)
		}
		if err := mapdef.CheckPlacementsNotInWalls(mp, raw.Tiles, raw.GridWidth, raw.GridHeight, errf); err != nil {
			return nil, err
		}

		out = append(out, AdventureScene{
			ID: raw.ID, Name: raw.Name,
			GridW: raw.GridWidth, GridH: raw.GridHeight,
			Tiles: raw.Tiles, Overrides: raw.Overrides, Objects: objects,
			Placements: placements,
		})
	}
	return out, nil
}

func loadPlacements(path string, raw []placementJSON, w, h int32, actorIDs, seenToken map[string]bool) ([]Placement, error) {
	placements := make([]Placement, 0, len(raw))
	for i, p := range raw {
		field := fmt.Sprintf("placements[%d]", i)
		if p.TokenID == "" {
			return nil, fieldErr(path, field+".token_id", "must not be empty")
		}
		if len(p.TokenID) > maxIDBytes {
			return nil, fieldErr(path, field+".token_id", fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(p.TokenID)))
		}
		if p.ActorID == "" {
			return nil, fieldErr(path, field+".actor_id", "must not be empty")
		}
		if seenToken[p.TokenID] {
			return nil, fieldErr(path, field+".token_id", fmt.Sprintf("duplicate token id %q", p.TokenID))
		}
		seenToken[p.TokenID] = true
		if !actorIDs[p.ActorID] {
			return nil, fieldErr(path, field+".actor_id", fmt.Sprintf("references unknown actor %q (not declared by any actors/*.json file)", p.ActorID))
		}
		if p.X < 0 || p.X >= w {
			return nil, fieldErr(path, field+".x", fmt.Sprintf("must be within the scene grid [0,%d), got %d", w, p.X))
		}
		if p.Y < 0 || p.Y >= h {
			return nil, fieldErr(path, field+".y", fmt.Sprintf("must be within the scene grid [0,%d), got %d", h, p.Y))
		}
		placements = append(placements, Placement(p))
	}
	return placements, nil
}

// --- notes/*.json (each file's top-level value is an ARRAY of notes) ---

type noteJSON struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// loadNotes decodes every notes/*.json file as a JSON ARRAY of note objects
// (not one-note-per-file, unlike actors/scenes): the adventure-format
// spec's Compile-order binding names "notes (declared order)" — the SAME
// phrase used for a scene's placements array — distinct from the plain
// "file-name order" given for scenes/actors (which have no further
// within-file ordering dimension to name). Flattened result order is
// file-name order across files, then declared (array) order within each
// file. Validates key/title/text against the world-layer byte caps and
// note-key uniqueness WITHIN the adventure (across all files).
func loadNotes(dir string) ([]AdventureNote, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []AdventureNote
	for _, path := range paths {
		var raw []noteJSON
		if err := decodeStrictSlice(path, &raw); err != nil {
			return nil, err
		}
		for i, n := range raw {
			field := fmt.Sprintf("[%d]", i)
			if n.Key == "" {
				return nil, fieldErr(path, field+".key", "must not be empty")
			}
			if len(n.Key) > maxNoteKeyBytes {
				return nil, fieldErr(path, field+".key", fmt.Sprintf("must be at most %d bytes, got %d", maxNoteKeyBytes, len(n.Key)))
			}
			if len(n.Title) > maxNoteTitleBytes {
				return nil, fieldErr(path, field+".title", fmt.Sprintf("must be at most %d bytes, got %d", maxNoteTitleBytes, len(n.Title)))
			}
			if n.Text == "" {
				return nil, fieldErr(path, field+".text", "must not be empty")
			}
			if len(n.Text) > maxTextBytes {
				return nil, fieldErr(path, field+".text", fmt.Sprintf("must be at most %d bytes, got %d", maxTextBytes, len(n.Text)))
			}
			if seen[n.Key] {
				return nil, fieldErr(path, field+".key", fmt.Sprintf("duplicate note key %q", n.Key))
			}
			seen[n.Key] = true
			out = append(out, AdventureNote(n))
		}
	}
	return out, nil
}

// --- shared decode/error helpers (mirrors internal/rules/load.go's style) ---

// decodeStrict decodes the JSON file at path into v with unknown fields
// disallowed.
func decodeStrict(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("adventure: %s: %w", path, err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("adventure: %s: %w", path, err)
	}
	return nil
}

// decodeStrictSlice is decodeStrict for a top-level JSON array (notes/*.json's
// shape) — encoding/json.Decoder.DisallowUnknownFields still applies to each
// element's object fields.
func decodeStrictSlice(path string, v any) error {
	return decodeStrict(path, v)
}

// ErrRulesetMismatch marks the one load failure a caller may act on rather
// than surface: the adventure is well-formed but written for another table.
var ErrRulesetMismatch = errors.New("not written for the served ruleset")

// fieldErr builds a load error naming both the offending file and field.
func fieldErr(path, field, msg string) error {
	return fmt.Errorf("adventure: %s: field %q: %s", path, field, msg)
}

// jsonFilesIn returns the sorted list of *.json paths directly inside dir
// (non-recursive; dir not existing is not an error — an adventure with no
// scenes, for instance, may still be valid as long as it has actors or
// notes — see Load's empty-adventure check).
func jsonFilesIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("adventure: %s: %w", dir, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}
