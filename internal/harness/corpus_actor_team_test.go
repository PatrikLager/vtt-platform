package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// teamlessActors names each actor a scenario definition or a golden stream
// under dir adds on no team, or on one nothing before it added (SPEC-030).
func teamlessActors(dir string) ([]string, int, error) {
	var faults []string
	actors := 0
	check := func(file string, held map[string]bool, actor map[string]any) {
		actors++
		team, _ := actor["teamId"].(string)
		switch {
		case team == "":
			faults = append(faults, fmt.Sprintf("%s: actor %v is added on no team", file, actor["actorId"]))
		case !held[team]:
			faults = append(faults, fmt.Sprintf("%s: actor %v is added on team %q before that team",
				file, actor["actorId"], team))
		}
	}
	payload := func(holder map[string]any, key string) map[string]any {
		p, _ := holder[key].(map[string]any)
		return p
	}

	definitions, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, 0, err
	}
	for _, file := range definitions {
		var def struct {
			Steps []struct {
				Command map[string]any `json:"command"`
				Expect  map[string]any `json:"expect"`
			} `json:"steps"`
		}
		if err := readJSON(file, &def); err != nil {
			return nil, 0, err
		}
		held := map[string]bool{}
		for _, step := range def.Steps {
			if ok, _ := step.Expect["ok"].(bool); !ok {
				continue
			}
			if team := payload(step.Command, "addTeam"); team != nil {
				held[fmt.Sprint(team["teamId"])] = true
			}
			if add := payload(step.Command, "addActor"); add != nil {
				check(file, held, payload(add, "actor"))
			}
		}
	}

	streams, err := filepath.Glob(filepath.Join(dir, "goldens", "*", "stream.json"))
	if err != nil {
		return nil, 0, err
	}
	for _, file := range streams {
		var envelopes []map[string]any
		if err := readJSON(file, &envelopes); err != nil {
			return nil, 0, err
		}
		held := map[string]bool{}
		for _, env := range envelopes {
			if team := payload(env, "teamAdded"); team != nil {
				held[fmt.Sprint(team["teamId"])] = true
			}
			if add := payload(env, "actorAdded"); add != nil {
				check(file, held, payload(add, "actor"))
			}
		}
	}
	return faults, actors, nil
}

func readJSON(file string, into any) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// VTT-1266 VTT-1268
func TestEveryActorTheCorpusAddsIsOnATeamAddedBeforeIt(t *testing.T) {
	faults, actors, err := teamlessActors("../../scenarios")
	if err != nil {
		t.Fatal(err)
	}
	for _, why := range faults {
		t.Error(why)
	}
	if actors == 0 {
		t.Fatal("the walk met no actor: it read nothing")
	}
}

func TestAnActorAddedOnNoTeamOrBeforeItsTeamIsCaught(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("fine.json", `{"steps": [
	  {"command": {"addActor": {"actor": {"actorId": "refused"}}}, "expect": {"deniedContaining": "team"}},
	  {"command": {"addTeam": {"teamId": "cast", "name": "The Cast"}}, "expect": {"ok": true}},
	  {"command": {"addActor": {"actor": {"actorId": "a", "teamId": "cast"}}}, "expect": {"ok": true}}]}`)
	write("goldens/fine/stream.json", `[{"teamAdded": {"teamId": "cast", "name": "The Cast"}},
	  {"actorAdded": {"actor": {"actorId": "a", "teamId": "cast"}}}]`)
	if faults, actors, err := teamlessActors(dir); err != nil || len(faults) != 0 || actors != 2 {
		t.Fatalf("a corpus that states its teams gives %v over %d actors, %v", faults, actors, err)
	}

	write("none.json", `{"steps": [
	  {"command": {"addActor": {"actor": {"actorId": "b"}}}, "expect": {"ok": true}}]}`)
	write("early.json", `{"steps": [
	  {"command": {"addActor": {"actor": {"actorId": "c", "teamId": "cast"}}}, "expect": {"ok": true}},
	  {"command": {"addTeam": {"teamId": "cast", "name": "The Cast"}}, "expect": {"ok": true}}]}`)
	write("unaccepted.json", `{"steps": [
	  {"command": {"addTeam": {"teamId": "cast", "name": "The Cast"}}, "expect": {"deniedContaining": "no"}},
	  {"command": {"addActor": {"actor": {"actorId": "d", "teamId": "cast"}}}, "expect": {"ok": true}}]}`)
	write("goldens/none/stream.json", `[{"teamAdded": {"teamId": "cast", "name": "The Cast"}},
	  {"actorAdded": {"actor": {"actorId": "e"}}}]`)
	write("goldens/early/stream.json", `[{"actorAdded": {"actor": {"actorId": "f", "teamId": "cast"}}},
	  {"teamAdded": {"teamId": "cast", "name": "The Cast"}}]`)
	faults, _, err := teamlessActors(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(faults) != 5 {
		t.Errorf("the walk names %d actors, want b, c, d, e and f: %v", len(faults), faults)
	}
}
