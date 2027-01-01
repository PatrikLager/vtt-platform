package adventure

import (
	"fmt"
	"maps"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
)

// Compile turns adv into the ordered setup envelopes one AppendBatch applies,
// and the scenes' warnings. Keep the order: AdventureLoaded, the teams st does
// not hold, scenes, actors, placements, notes, the opening narration. An id or
// key st already holds refuses the whole call, a team held under the same id
// and name excepted (VTT-1283). Never range a map to decide output order: two
// calls with the same adv and st return deep-equal results.
func Compile(adv *Adventure, st *engine.State) ([]*vttv1.Envelope, []string, error) {
	if err := checkCollisions(adv, st); err != nil {
		return nil, nil, err
	}
	teams, err := teamsToAdd(adv, st)
	if err != nil {
		return nil, nil, err
	}
	var warnings []string

	envs := make([]*vttv1.Envelope, 0, 1+len(adv.Scenes)+len(adv.Actors)+countPlacements(adv)+len(adv.Notes)+1)

	envs = append(envs, &vttv1.Envelope{
		Payload: &vttv1.Envelope_AdventureLoaded{AdventureLoaded: &vttv1.AdventureLoaded{
			AdventureId: adv.ID, Name: adv.Name,
		}},
	})

	envs = append(envs, teams...)

	for _, sc := range adv.Scenes {
		// Delegated, not built here: mapdef.BuildSceneCreated is the ONE
		// construction site a SceneCreated comes from, shared with the
		// standalone maps/ load path — see that function's own doc comment
		// (internal/mapdef/compile.go).
		//
		// ITS WARNINGS ARE CARRIED NOW, and the `_` that used to sit here was
		// a real silence rather than a tidy omission. Art-is-a-flat-library
		// Task 3 turned unresolvable art from a refusal into a warning — and
		// Task 4b widened that to every sidecar this server cannot read — so
		// from that moment an adventure whose art/ was unopenable compiled
		// with err == nil, every square plain, and NOTHING said so anywhere —
		// which that design spec §4 names as the outcome strictly worse than
		// the refusal it replaced. Neither shipped adventure declares an
		// override or an object today, so nothing triggers it yet; Tasks 7-8
		// are building toward adventure art, and a silence that only appears
		// once the feature is used is the worst possible time to find it.
		created, w, err := mapdef.BuildSceneCreated(sc.asMap(), adv.ArtDir)
		if err != nil {
			return nil, warnings, fmt.Errorf("adventure: compile: scene %q: %w", sc.ID, err)
		}
		// Scene-qualified: mapdef deduplicates per SCENE, and an adventure
		// compiles several, so two scenes missing the same art would otherwise
		// produce two identical lines with nothing to tell them apart.
		for _, one := range w {
			warnings = append(warnings, fmt.Sprintf("scene %q: %s", sc.ID, one))
		}
		envs = append(envs, &vttv1.Envelope{
			Payload: &vttv1.Envelope_SceneCreated{SceneCreated: created},
		})
	}

	for _, a := range adv.Actors {
		envs = append(envs, &vttv1.Envelope{
			Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
				Actor: buildActor(a),
			}},
		})
	}

	for _, sc := range adv.Scenes {
		for _, p := range sc.Placements {
			envs = append(envs, &vttv1.Envelope{
				Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
					TokenId: p.TokenID, SceneId: sc.ID, ActorId: p.ActorID,
					Position: &vttv1.GridPosition{X: p.X, Y: p.Y},
					Name:     p.Name, Notes: p.Notes, GmName: p.GMName, GmNotes: p.GMNotes,
				}},
			})
		}
	}

	for _, n := range adv.Notes {
		envs = append(envs, &vttv1.Envelope{
			Payload: &vttv1.Envelope_NoteUpserted{NoteUpserted: &vttv1.NoteUpserted{
				Key: n.Key, Title: n.Title, Text: n.Text,
				Visibility: vttv1.NoteVisibility_NOTE_VISIBILITY_PUBLIC,
			}},
		})
	}

	envs = append(envs, &vttv1.Envelope{
		Payload: &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{
			Text: adv.OpeningNarration,
		}},
	})

	return envs, warnings, nil
}

// teamsToAdd is a TeamAdded for each team of adv that st does not hold, in the
// manifest's order, each naming every team held by then in id order; or the
// refusal of a load the fold would refuse (VTT-1282 to VTT-1285). Keep it
// before the first envelope: a refused load emits nothing.
func teamsToAdd(adv *Adventure, st *engine.State) ([]*vttv1.Envelope, error) {
	listed := map[string]string{}
	for _, tm := range adv.Teams {
		listed[tm.ID] = tm.Name
		if held, ok := st.Teams[tm.ID]; ok && held.Name != tm.Name {
			return nil, fmt.Errorf("adventure: compile: team id %q is %s in the adventure and %s in this campaign",
				tm.ID, tm.Name, held.Name)
		}
	}
	held := slices.Sorted(maps.Keys(st.Teams))
	var out []*vttv1.Envelope
	for _, tm := range adv.Teams {
		if _, ok := st.Teams[tm.ID]; ok {
			continue
		}
		ta := &vttv1.TeamAdded{TeamId: tm.ID, Name: tm.Name}
		for _, other := range held {
			if _, ok := listed[other]; !ok {
				return nil, fmt.Errorf("adventure: compile: the adventure's team %s has no stance toward %s, "+
					"a team this campaign holds and the adventure does not list: "+
					"add the team with add_team, id %q and name %q, then load again",
					tm.Name, st.Teams[other].Name, tm.ID, tm.Name)
			}
			ta.Stances = append(ta.Stances, &vttv1.TeamStance{TeamId: other, Stance: adv.Stance(tm.ID, other)})
		}
		held = append(held, tm.ID)
		slices.Sort(held)
		out = append(out, &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: ta}})
	}
	return out, nil
}

func countPlacements(adv *Adventure) int {
	n := 0
	for _, sc := range adv.Scenes {
		n += len(sc.Placements)
	}
	return n
}

// buildActor converts one AdventureActor into a fresh *vttv1.Actor,
// defensively copying its Attributes/Resources maps so the compiled
// envelope never aliases the loaded Adventure's own maps (mirrors
// engine.State.Snapshot's "readers never alias live state" discipline —
// engine/state.go). ControllerId is deliberately left unset: the DM drives
// every adventure-placed actor at load time (spec §4); a player can be
// given control later via the existing actor-control mechanism.
//
// KIND IS CARRIED, NOT DECIDED HERE. Load refuses an actor that does not
// declare one (loadActors), so by the time this runs the value is the
// author's own word and this function's only job is not to lose it. An
// earlier draft of this arc proposed having the compiler STAMP every
// adventure actor non-party instead; that would have dropped the Human
// Fighter, Hollis Ketch and Mara Voss out of their own party's roster on the
// only two adventures that exist.
func buildActor(a AdventureActor) *vttv1.Actor {
	attrs := make(map[string]int32, len(a.Attributes))
	for k, v := range a.Attributes {
		attrs[k] = v
	}
	res := make(map[string]*vttv1.Resource, len(a.Resources))
	for k, v := range a.Resources {
		res[k] = &vttv1.Resource{Current: v.Current, Max: v.Max, Min: v.Min}
	}
	var perValue map[string]*vttv1.PerValue
	for key, numbers := range a.PerValue {
		if perValue == nil {
			perValue = map[string]*vttv1.PerValue{}
		}
		perValue[key] = &vttv1.PerValue{Numbers: maps.Clone(numbers)}
	}
	return &vttv1.Actor{
		ActorId:    a.ID,
		Name:       a.Name,
		Kind:       a.Kind,
		TeamId:     a.Team,
		Attributes: attrs,
		Resources:  res,
		References: wireReferences(a.References),
		Categories: maps.Clone(a.Categories),
		PerValue:   perValue,
	}
}

// checkCollisions checks every id/key adv declares against st (the live
// snapshot) BEFORE any envelope is built, in the same order Compile would
// otherwise emit them (scenes, actors, tokens, notes) — deterministic, and
// consistent with Compile's own no-map-iteration discipline. Returns the
// first collision found, naming both the colliding id/key and its kind.
func checkCollisions(adv *Adventure, st *engine.State) error {
	for _, sc := range adv.Scenes {
		if _, ok := st.Scenes[sc.ID]; ok {
			return fmt.Errorf("adventure: compile: scene id %q collides with an existing scene in campaign state", sc.ID)
		}
	}
	for _, a := range adv.Actors {
		if _, ok := st.Actors[a.ID]; ok {
			return fmt.Errorf("adventure: compile: actor id %q collides with an existing actor in campaign state", a.ID)
		}
	}
	for _, sc := range adv.Scenes {
		for _, p := range sc.Placements {
			if _, ok := st.Tokens[p.TokenID]; ok {
				return fmt.Errorf("adventure: compile: token id %q collides with an existing token in campaign state", p.TokenID)
			}
		}
	}
	for _, n := range adv.Notes {
		if _, ok := st.Notes[n.Key]; ok {
			return fmt.Errorf("adventure: compile: note key %q collides with an existing note in campaign state", n.Key)
		}
	}
	return nil
}
