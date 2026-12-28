package adventure_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

const (
	enemy   = vttv1.Stance_STANCE_ENEMY
	neutral = vttv1.Stance_STANCE_NEUTRAL
	allied  = vttv1.Stance_STANCE_ALLIED
)

const threeTeams = `"teams": [{"id": "band", "name": "The Band"}, {"id": "watch", "name": "The Watch"},
    {"id": "pack", "name": "The Pack"}],
  "stances": [{"between": ["band", "watch"], "stance": "allied"},
    {"between": ["pack", "band"], "stance": "enemy"},
    {"between": ["watch", "pack"], "stance": "neutral"}]`

// teamsFixture is testdata/valid with teams, the manifest's own fields after
// its narration, written into its manifest.
func teamsFixture(t *testing.T, teams string) string {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/valid", "adventure.json")
	writeManifest(t, dir, `{"id": "brace-yard", "name": "Brace Yard", "format_version": "1",
  "ruleset": "proving-grounds-mini", "opening_narration": "The yard is quiet.",
  `+teams+`}`)
	return dir
}

func loadTeams(t *testing.T, teams string) *adventure.Adventure {
	t.Helper()
	adv, err := adventure.Load(teamsFixture(t, teams), loadFixtureRuleset(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return adv
}

func teamAdded(id, name string, pairs ...any) *vttv1.Envelope {
	ta := &vttv1.TeamAdded{TeamId: id, Name: name}
	for i := 0; i < len(pairs); i += 2 {
		ta.Stances = append(ta.Stances, &vttv1.TeamStance{TeamId: pairs[i].(string), Stance: pairs[i+1].(vttv1.Stance)})
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: ta}}
}

// holding folds teams into a new state.
func holding(t *testing.T, teams ...*vttv1.Envelope) *engine.State {
	t.Helper()
	st := engine.NewState()
	for _, env := range teams {
		if err := engine.Apply(st, env); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

// teamsOf is the TeamAdded envelopes of envs, failing when one follows an
// ActorAdded or when the batch does not fold onto st.
func teamsOf(t *testing.T, envs []*vttv1.Envelope, st *engine.State) []*vttv1.Envelope {
	t.Helper()
	var out []*vttv1.Envelope
	actors := 0
	folded := st.Snapshot()
	for i, env := range envs {
		if err := engine.Apply(folded, env); err != nil {
			t.Fatalf("envelope %d of the batch does not fold: %v", i, err)
		}
		switch {
		case env.GetActorAdded() != nil:
			actors++
		case env.GetTeamAdded() != nil:
			if actors > 0 {
				t.Errorf("TeamAdded %q follows an ActorAdded", env.GetTeamAdded().GetTeamId())
			}
			out = append(out, env)
		case env.GetStanceChanged() != nil:
			t.Errorf("the batch holds %v", env)
		}
	}
	if actors == 0 {
		t.Fatal("the batch holds no ActorAdded: the order proves nothing")
	}
	return out
}

func sameEnvelopes(t *testing.T, what string, got, want []*vttv1.Envelope) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d TeamAdded %v, want %d %v", what, len(got), got, len(want), want)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("%s: TeamAdded %d = %v, want %v", what, i, got[i], want[i])
		}
	}
}

func TestAnAdventuresTeamsAndStancesAreLoadedInTheManifestsOrder(t *testing.T) {
	adv := loadTeams(t, threeTeams)
	teams := []adventure.Team{{ID: "band", Name: "The Band"}, {ID: "watch", Name: "The Watch"}, {ID: "pack", Name: "The Pack"}}
	if !reflect.DeepEqual(adv.Teams, teams) {
		t.Errorf("Teams = %v, want %v", adv.Teams, teams)
	}
	for _, c := range []struct {
		a, b string
		want vttv1.Stance
	}{{"band", "watch", allied}, {"watch", "band", allied}, {"band", "pack", enemy},
		{"pack", "band", enemy}, {"pack", "watch", neutral}, {"watch", "pack", neutral}} {
		if got := adv.Stance(c.a, c.b); got != c.want {
			t.Errorf("Stance(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	dir := teamsFixture(t, `"teams": [{"id": "band", "name": "The Band"}]`)
	putOn(t, dir, "brace-guard", "pack", "band")
	putOn(t, dir, "grit-scout", "pack", "band")
	one, err := adventure.Load(dir, loadFixtureRuleset(t))
	if err != nil || len(one.Teams) != 1 {
		t.Errorf("an adventure of one team and no stance loads %v, %v", one, err)
	}
}

// putOn rewrites the actor file's team, was, as team; an empty team removes
// the field.
func putOn(t *testing.T, dir, actor, was, team string) {
	t.Helper()
	path := filepath.Join(dir, "actors", actor+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old, now := `  "team": "`+was+`",`+"\n", `  "team": "`+team+`",`+"\n"
	if team == "" {
		now = ""
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("%s does not state the team %q once", path, was)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, now, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// VTT-1276 VTT-1277
func TestAnActorFileMustNameOneOfItsAdventuresTeams(t *testing.T) {
	adv := loadTeams(t, threeTeams)
	on := map[string]string{}
	for _, a := range adv.Actors {
		on[a.ID] = a.Team
	}
	want := map[string]string{"brace-guard": "pack", "grit-scout": "pack", "vim-fighter": "band"}
	if !reflect.DeepEqual(on, want) {
		t.Errorf("the actors are on %v, want %v", on, want)
	}
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	compiled := map[string]string{}
	for _, env := range envs {
		if a := env.GetActorAdded().GetActor(); a != nil {
			compiled[a.GetActorId()] = a.GetTeamId()
		}
	}
	if !reflect.DeepEqual(compiled, want) {
		t.Errorf("the compiled actors are on %v, want %v", compiled, want)
	}

	for _, c := range []struct {
		name, actor, was, team string
		want                   []string
	}{
		{"no team", "grit-scout", "pack", "", []string{"grit-scout.json", `field "team"`,
			"must say which", `"band", "watch", "pack"`}},
		{"a team the manifest does not list", "vim-fighter", "band", "ghosts",
			[]string{"vim-fighter.json", `field "team"`, `"ghosts" is not one of`, `"band", "watch", "pack"`}},
		{"a listed team's name for its id", "vim-fighter", "band", "The Band",
			[]string{"vim-fighter.json", `field "team"`, `"The Band" is not one of`}},
	} {
		dir := teamsFixture(t, threeTeams)
		putOn(t, dir, c.actor, c.was, c.team)
		_, err := adventure.Load(dir, loadFixtureRuleset(t))
		if err == nil {
			t.Errorf("%s: the adventure loaded, want a refusal", c.name)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: the refusal is %q, want it to hold %q", c.name, err, w)
			}
		}
	}
}

// VTT-1276
func TestAnActorFilesKindIsAskedBeforeItsTeamAndItsTeamBeforeItsSheet(t *testing.T) {
	dir := teamsFixture(t, threeTeams)
	path := filepath.Join(dir, "actors", "grit-scout.json")
	for _, c := range []struct{ name, body, want string }{
		{"neither kind nor team", `{"actor_id": "grit-scout", "name": "Grit Scout"}`, `field "kind"`},
		{"no team and a key the ruleset does not declare",
			`{"actor_id": "grit-scout", "name": "Grit Scout", "kind": "non_party",
  "attributes": {"zeal": 1}}`, `field "team"`},
	} {
		if err := os.WriteFile(path, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := adventure.Load(dir, loadFixtureRuleset(t))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Load = %v, want a refusal of %s", c.name, err, c.want)
		}
	}
}

// VTT-1278 VTT-1279 VTT-1280 VTT-1281
func TestAManifestWhoseTeamsAndStancesDoNotAddUpIsRefusedNamingTheField(t *testing.T) {
	const two = `"teams": [{"id": "band", "name": "The Band"}, {"id": "pack", "name": "The Pack"}]`
	long := strings.Repeat("x", 129)
	for name, c := range map[string]struct {
		teams string
		want  []string
	}{
		"a duplicate team id": {`"teams": [{"id": "band", "name": "The Band"}, {"id": "band", "name": "Another"}]`,
			[]string{`field "teams[1].id"`, `duplicate team id "band"`}},
		"an empty team id": {`"teams": [{"id": "", "name": "The Band"}]`,
			[]string{`field "teams[0].id"`, "must not be empty"}},
		"an over-long team id": {`"teams": [{"id": "` + long + `", "name": "The Band"}]`,
			[]string{`field "teams[0].id"`, "at most 128 bytes, got 129"}},
		"an empty team name": {`"teams": [{"id": "band", "name": ""}]`,
			[]string{`field "teams[0].name"`, "must not be empty"}},
		"an over-long team name": {`"teams": [{"id": "band", "name": "` + long + long + `"}]`,
			[]string{`field "teams[0].name"`, "at most 256 bytes, got 258"}},
		"a pair with no stance": {two,
			[]string{`field "stances"`, `no stance between "band" and "pack"`}},
		"one pair of three with no stance": {strings.Replace(threeTeams,
			`,
    {"between": ["watch", "pack"], "stance": "neutral"}`, "", 1),
			[]string{`field "stances"`, `no stance between "watch" and "pack"`}},
		"the first and last of three with no stance": {strings.Replace(threeTeams,
			`
    {"between": ["pack", "band"], "stance": "enemy"},`, "", 1),
			[]string{`field "stances"`, `no stance between "band" and "pack"`}},
		"a pair with two stances": {two + `, "stances": [{"between": ["band", "pack"], "stance": "enemy"},
			{"between": ["pack", "band"], "stance": "enemy"}]`,
			[]string{`field "stances[1].between"`, `"pack" and "band" already have a stance`}},
		"a stance naming an unlisted team": {two + `, "stances": [{"between": ["band", "pack"], "stance": "enemy"},
			{"between": ["band", "ghosts"], "stance": "enemy"}]`,
			[]string{`field "stances[1].between"`, `unknown team "ghosts"`}},
		"a stance naming a team with itself": {two + `, "stances": [{"between": ["band", "band"], "stance": "allied"}]`,
			[]string{`field "stances[0].between"`, `names "band" twice`}},
		"a stance between one team": {two + `, "stances": [{"between": ["band"], "stance": "allied"}]`,
			[]string{`field "stances[0].between"`, "must name two teams, got 1"}},
		"a stance between three teams": {two + `, "stances": [{"between": ["band", "pack", "band"], "stance": "allied"}]`,
			[]string{`field "stances[0].between"`, "must name two teams, got 3"}},
		"an unknown stance word": {two + `, "stances": [{"between": ["band", "pack"], "stance": "hostile"}]`,
			[]string{`field "stances[0].stance"`, `unknown stance "hostile"`, `"enemy", "neutral" or "allied"`}},
		"a stance left unsaid": {two + `, "stances": [{"between": ["band", "pack"]}]`,
			[]string{`field "stances[0].stance"`, `unknown stance ""`}},
	} {
		_, err := adventure.Load(teamsFixture(t, c.teams), loadFixtureRuleset(t))
		if err == nil {
			t.Errorf("%s: Load accepted it", name)
			continue
		}
		for _, w := range append(c.want, "adventure.json") {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: Load answered %q, want it to hold %q", name, err, w)
			}
		}
	}
}

// VTT-1282
func TestCompileAddsEachTeamBeforeTheActorsNamingEveryTeamHeldByThen(t *testing.T) {
	adv := loadTeams(t, threeTeams)
	st := engine.NewState()
	envs, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatal(err)
	}
	if envs[0].GetAdventureLoaded() == nil || envs[1].GetTeamAdded() == nil {
		t.Errorf("the batch opens %v, %v; want AdventureLoaded, then the teams", envs[0], envs[1])
	}
	sameEnvelopes(t, "an empty campaign", teamsOf(t, envs, st), []*vttv1.Envelope{
		teamAdded("band", "The Band"),
		teamAdded("watch", "The Watch", "band", allied),
		teamAdded("pack", "The Pack", "band", enemy, "watch", neutral),
	})
}

// VTT-1283
func TestCompileAddsNoTeamTheCampaignHoldsByItsIDAndName(t *testing.T) {
	adv := loadTeams(t, threeTeams)

	st := holding(t, teamAdded("watch", "The Watch"))
	envs, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatal(err)
	}
	sameEnvelopes(t, "a campaign holding one", teamsOf(t, envs, st), []*vttv1.Envelope{
		teamAdded("band", "The Band", "watch", allied),
		teamAdded("pack", "The Pack", "band", enemy, "watch", neutral),
	})

	st = holding(t, teamAdded("pack", "The Pack"), teamAdded("band", "The Band", "pack", allied))
	envs, _, err = adventure.Compile(adv, st)
	if err != nil {
		t.Fatal(err)
	}
	sameEnvelopes(t, "a campaign holding two", teamsOf(t, envs, st), []*vttv1.Envelope{
		teamAdded("watch", "The Watch", "band", allied, "pack", neutral),
	})
	for _, env := range envs {
		if err := engine.Apply(st, env); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.Stance("band", "pack"); got != allied {
		t.Errorf("the campaign's stance for two teams it held is %v after the load, want its own allied", got)
	}

	st = holding(t, teamAdded("crowd", "The Crowd"), teamAdded("band", "The Band", "crowd", neutral),
		teamAdded("watch", "The Watch", "crowd", neutral, "band", enemy),
		teamAdded("pack", "The Pack", "crowd", neutral, "band", neutral, "watch", neutral))
	envs, _, err = adventure.Compile(adv, st)
	if err != nil {
		t.Fatalf("a campaign holding every team of the adventure and one more: %v", err)
	}
	sameEnvelopes(t, "a campaign holding all three", teamsOf(t, envs, st), nil)
}

// VTT-1284
func TestCompileRefusesALoadThatWouldLeaveANewTeamWithoutAStanceTowardAHeldOne(t *testing.T) {
	adv := loadTeams(t, threeTeams)
	st := holding(t, teamAdded("crowd", "The Crowd"), teamAdded("band", "The Band", "crowd", neutral))
	envs, _, err := adventure.Compile(adv, st)
	if err == nil || envs != nil {
		t.Fatalf("Compile answered %v with %d envelopes, want a refusal and none", err, len(envs))
	}
	const want = `adventure: compile: the adventure's team The Watch has no stance toward The Crowd, ` +
		`a team this campaign holds and the adventure does not list: ` +
		`add the team with add_team, id "watch" and name "The Watch", then load again`
	if err.Error() != want {
		t.Errorf("Compile answered %q, want %q", err, want)
	}
}

// VTT-1285
func TestCompileRefusesATeamTheCampaignHoldsUnderAnotherName(t *testing.T) {
	adv := loadTeams(t, threeTeams)
	st := holding(t, teamAdded("pack", "The Herd"))
	envs, _, err := adventure.Compile(adv, st)
	if err == nil || envs != nil {
		t.Fatalf("Compile answered %v with %d envelopes, want a refusal and none", err, len(envs))
	}
	const want = `adventure: compile: team id "pack" is The Pack in the adventure and The Herd in this campaign`
	if err.Error() != want {
		t.Errorf("Compile answered %q, want %q", err, want)
	}
}

// VTT-1277
func TestAnActorOfAnAdventureListingNoTeamIsRefusedSayingSo(t *testing.T) {
	dir := teamsFixture(t, `"teams": [], "stances": []`)
	_, err := adventure.Load(dir, loadFixtureRuleset(t))
	if err == nil {
		t.Fatal("the adventure loaded, want a refusal")
	}
	for _, w := range []string{`field "team"`, "is not one of the adventure's teams (the adventure lists no team)"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("the refusal is %q, want it to hold %q", err, w)
		}
	}
}
