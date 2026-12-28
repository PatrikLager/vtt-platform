package adventure_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qaatCopy copies testdata/valid into a fresh directory and rewrites one
// actor file's JSON object through edit.
func qaatCopy(t *testing.T, actorFile string, edit func(m map[string]any)) string {
	t.Helper()
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(filepath.Join("testdata", "valid"))); err != nil {
		t.Fatal(err)
	}
	if actorFile != "" {
		p := filepath.Join(dst, "actors", actorFile)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]any{}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if _, ok := m["team"]; !ok {
			t.Fatalf("fixture: %s names no team to alter", actorFile)
		}
		edit(m)
		out, _ := json.Marshal(m)
		if err := os.WriteFile(p, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func qaatRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(filepath.Join("testdata", "ruleset"))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func qaatCompiledTeams(t *testing.T, adv *adventure.Adventure) map[string]string {
	t.Helper()
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range envs {
		if a := e.GetActorAdded().GetActor(); a != nil {
			got[a.GetActorId()] = a.GetTeamId()
		}
	}
	return got
}

// Ticket item 6: "each actor file names a team the manifest lists" — what the
// loaded actor and its compiled ActorAdded carry.
func TestQAATACompiledActorAddedCarriesItsFilesTeam(t *testing.T) {
	rs := qaatRuleset(t)
	adv, err := adventure.Load(qaatCopy(t, "", nil), rs)
	if err != nil {
		t.Fatalf("the unaltered copy does not load: %v", err)
	}
	want := map[string]string{"brace-guard": "pack", "grit-scout": "pack", "vim-fighter": "band"}
	for _, a := range adv.Actors {
		if a.Team != want[a.ID] {
			t.Errorf("loaded actor %s is on team %q, want %q", a.ID, a.Team, want[a.ID])
		}
	}
	got := qaatCompiledTeams(t, adv)
	if len(got) != len(want) {
		t.Fatalf("compiled actors %v, want %v", got, want)
	}
	for id, team := range want {
		if got[id] != team {
			t.Errorf("compiled ActorAdded of %s carries team %q, want %q", id, got[id], team)
		}
	}

	// Move one actor to the other listed team: its ActorAdded follows, the
	// others stay.
	adv, err = adventure.Load(qaatCopy(t, "grit-scout.json", func(m map[string]any) { m["team"] = "band" }), rs)
	if err != nil {
		t.Fatalf("an actor moved to the other listed team does not load: %v", err)
	}
	got = qaatCompiledTeams(t, adv)
	want["grit-scout"] = "band"
	for id, team := range want {
		if got[id] != team {
			t.Errorf("after the move, compiled ActorAdded of %s carries team %q, want %q", id, got[id], team)
		}
	}
	// The compiled batch folds, and the fold holds each actor's team.
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	st := engine.NewState()
	for _, e := range envs {
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("the compiled batch does not fold: %v", err)
		}
	}
	for id, team := range want {
		if st.Actors[id].GetTeamId() != team {
			t.Errorf("the fold of the batch holds %s on %q, want %q", id, st.Actors[id].GetTeamId(), team)
		}
	}
}

func qaatRefused(t *testing.T, what, file string, edit func(m map[string]any)) {
	t.Helper()
	adv, err := adventure.Load(qaatCopy(t, file, edit), qaatRuleset(t))
	if err == nil {
		t.Errorf("an adventure whose actor %s loaded: %+v", what, adv.Actors)
		return
	}
	if adv != nil {
		t.Errorf("%s: Load returned an adventure beside its error", what)
	}
	t.Logf("%s (%s): %v", what, file, err)
	// Ticket item 6: "Refused at load, naming the file and the field".
	if !strings.Contains(err.Error(), file) {
		t.Errorf("%s: the refusal %q does not name the file %s", what, err, file)
	}
	if !strings.Contains(err.Error(), "team") {
		t.Errorf("%s: the refusal %q does not name the field team", what, err)
	}
}

// VTT-1276
func TestQAATAnAdventureWhoseActorNamesNoTeamDoesNotLoad(t *testing.T) {
	for _, file := range []string{"grit-scout.json", "vim-fighter.json"} {
		qaatRefused(t, "names no team (key absent)", file, func(m map[string]any) { delete(m, "team") })
		qaatRefused(t, "names an empty team", file, func(m map[string]any) { m["team"] = "" })
	}
}

// VTT-1277
func TestQAATAnAdventureWhoseActorNamesAnUnlistedTeamDoesNotLoad(t *testing.T) {
	for _, file := range []string{"brace-guard.json", "vim-fighter.json"} {
		qaatRefused(t, "names an unlisted team", file, func(m map[string]any) { m["team"] = "horde" })
		// A listed team's NAME is not its id.
		qaatRefused(t, "names a team by its name", file, func(m map[string]any) { m["team"] = "The Pack" })
		qaatRefused(t, "names a team in another case", file, func(m map[string]any) { m["team"] = "PACK" })
	}
}
