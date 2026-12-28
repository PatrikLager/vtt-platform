package adventure_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func qaatJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

// Ticket item 13: "Every actor file under `adventures/` ... names a team, and
// every adventure lists its teams and stances."
func TestQAATEveryShippedAdventureActorNamesAListedTeam(t *testing.T) {
	root := filepath.Join("..", "..", "adventures")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	actorsSeen := 0
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(root, d.Name())
		man := qaatJSON(t, filepath.Join(dir, "adventure.json"))
		listed := map[string]bool{}
		teams, _ := man["teams"].([]any)
		if len(teams) == 0 {
			t.Errorf("%s: the manifest lists no teams", d.Name())
		}
		for _, tm := range teams {
			m, _ := tm.(map[string]any)
			id, _ := m["id"].(string)
			name, _ := m["name"].(string)
			if id == "" || name == "" {
				t.Errorf("%s: a listed team has no id or no name: %v", d.Name(), tm)
			}
			listed[id] = true
		}
		// One stance for every pair.
		pairs := map[string]int{}
		stances, _ := man["stances"].([]any)
		for _, s := range stances {
			m, _ := s.(map[string]any)
			b, _ := m["between"].([]any)
			if len(b) != 2 {
				t.Errorf("%s: a stance is not between two teams: %v", d.Name(), s)
				continue
			}
			ids := []string{b[0].(string), b[1].(string)}
			sort.Strings(ids)
			pairs[ids[0]+"|"+ids[1]]++
			if w, _ := m["stance"].(string); w == "" {
				t.Errorf("%s: a stance names no stance: %v", d.Name(), s)
			}
		}
		var ids []string
		for id := range listed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for i := range ids {
			for j := i + 1; j < len(ids); j++ {
				if n := pairs[ids[i]+"|"+ids[j]]; n != 1 {
					t.Errorf("%s: teams %s and %s have %d stances, want 1", d.Name(), ids[i], ids[j], n)
				}
			}
		}
		files, _ := filepath.Glob(filepath.Join(dir, "actors", "*.json"))
		if len(files) == 0 {
			t.Errorf("%s: no actor files found", d.Name())
		}
		fileTeam := map[string]string{}
		for _, f := range files {
			a := qaatJSON(t, f)
			team, _ := a["team"].(string)
			if team == "" {
				t.Errorf("%s names no team", f)
			} else if !listed[team] {
				t.Errorf("%s names team %q, which its manifest does not list", f, team)
			}
			id, _ := a["actor_id"].(string)
			fileTeam[id] = team
			actorsSeen++
		}
		// And it loads and compiles to actors that carry those teams.
		rsID, _ := man["ruleset"].(string)
		rs, err := rules.Load(filepath.Join("..", "..", "rulesets", rsID))
		if err != nil {
			t.Fatalf("%s: ruleset %s: %v", d.Name(), rsID, err)
		}
		adv, err := adventure.Load(dir, rs)
		if err != nil {
			t.Errorf("%s does not load: %v", d.Name(), err)
			continue
		}
		envs, _, err := adventure.Compile(adv, engine.NewState())
		if err != nil {
			t.Errorf("%s does not compile: %v", d.Name(), err)
			continue
		}
		n := 0
		for _, e := range envs {
			if a := e.GetActorAdded().GetActor(); a != nil {
				n++
				if a.GetTeamId() == "" || a.GetTeamId() != fileTeam[a.GetActorId()] {
					t.Errorf("%s: compiled actor %s carries team %q, its file says %q", d.Name(), a.GetActorId(), a.GetTeamId(), fileTeam[a.GetActorId()])
				}
			}
		}
		if n != len(files) {
			t.Errorf("%s: %d compiled actors for %d actor files", d.Name(), n, len(files))
		}
	}
	if actorsSeen == 0 {
		t.Fatal("no shipped actor file was read")
	}
}

// Ticket item 13: "every `add_actor` in `scenarios/` ... names a team".
func TestQAATEveryScenarioAddActorNamesATeam(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "scenarios", "*.json"))
	if len(files) == 0 {
		t.Fatal("no scenario found")
	}
	seen := 0
	for _, f := range files {
		sc := qaatJSON(t, f)
		added := map[string]bool{}
		steps, _ := sc["steps"].([]any)
		for i, s := range steps {
			step, _ := s.(map[string]any)
			cmd, _ := step["command"].(map[string]any)
			exp, _ := step["expect"].(map[string]any)
			ok, _ := exp["ok"].(bool)
			if at, has := cmd["addTeam"].(map[string]any); has && ok {
				id, _ := at["teamId"].(string)
				added[id] = true
			}
			aa, has := cmd["addActor"].(map[string]any)
			if !has {
				continue
			}
			seen++
			actor, _ := aa["actor"].(map[string]any)
			team, _ := actor["teamId"].(string)
			if team == "" {
				if ok {
					t.Errorf("%s step %d: an accepted addActor names no team", filepath.Base(f), i)
				} else {
					t.Logf("%s step %d: a REFUSED addActor names no team (expect %v)", filepath.Base(f), i, exp)
				}
				continue
			}
			if ok && !added[team] {
				t.Errorf("%s step %d: addActor names team %q, which no earlier accepted addTeam of the scenario added", filepath.Base(f), i, team)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no addActor step was read")
	}
}
