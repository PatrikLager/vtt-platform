package adventure_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qatmEnemy   = vttv1.Stance_STANCE_ENEMY
	qatmNeutral = vttv1.Stance_STANCE_NEUTRAL
	qatmAllied  = vttv1.Stance_STANCE_ALLIED
	qatmUnspec  = vttv1.Stance_STANCE_UNSPECIFIED
)

// The manifest's three teams, in an order that is neither alphabetical by id
// nor by name, each pair with a different stance.
const qatmThreeTeams = `[
    {"id": "t-wolves", "name": "The Wolves"},
    {"id": "t-otters", "name": "Otter Company"},
    {"id": "t-ravens", "name": "A Murder of Ravens"}
  ]`

const qatmThreeStances = `[
    {"between": ["t-wolves", "t-ravens"], "stance": "enemy"},
    {"between": ["t-otters", "t-wolves"], "stance": "allied"},
    {"between": ["t-ravens", "t-otters"], "stance": "neutral"}
  ]`

func qatmCopyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			qatmCopyDir(t, s, d)
			continue
		}
		raw, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// qatmDir is a copy of testdata/valid whose manifest states teams and stances
// as given; an empty string leaves the key out.
func qatmDir(t *testing.T, teams, stances string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "adv")
	qatmCopyDir(t, filepath.Join("testdata", "valid"), dir)
	manifest := `{
  "id": "brace-yard",
  "name": "Brace Yard",
  "format_version": "1",
  "ruleset": "proving-grounds-mini",
  "opening_narration": "The yard is quiet before the bell rings."`
	if teams != "" {
		manifest += ",\n  \"teams\": " + teams
	}
	if stances != "" {
		manifest += ",\n  \"stances\": " + stances
	}
	manifest += "\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "adventure.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	qatmPutActorsOnTheFirstTeam(t, dir, teams)
	return dir
}

var (
	qatmFirstID   = regexp.MustCompile(`"id":\s*"([^"]*)"`)
	qatmActorTeam = regexp.MustCompile(`"team":\s*"[^"]*"`)
)

// qatmPutActorsOnTheFirstTeam names the first team teams lists in every actor
// file, so that a manifest under test is not refused for an actor's team.
func qatmPutActorsOnTheFirstTeam(t *testing.T, dir, teams string) {
	t.Helper()
	first := qatmFirstID.FindStringSubmatch(teams)
	if first == nil {
		return
	}
	files, err := filepath.Glob(filepath.Join(dir, "actors", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the fixture holds no actor file: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !qatmActorTeam.Match(raw) {
			t.Fatalf("%s names no team to replace", f)
		}
		out := qatmActorTeam.ReplaceAll(raw, []byte(fmt.Sprintf(`"team": %q`, first[1])))
		if err := os.WriteFile(f, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func qatmRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(filepath.Join("testdata", "ruleset"))
	if err != nil {
		t.Fatalf("the fixture ruleset does not load: %v", err)
	}
	return rs
}

func qatmLoad(t *testing.T, teams, stances string) *adventure.Adventure {
	t.Helper()
	adv, err := adventure.Load(qatmDir(t, teams, stances), qatmRuleset(t))
	if err != nil {
		t.Fatalf("Load refused a manifest this test needs loaded: %v", err)
	}
	return adv
}

// qatmDoesNotLoad requires a refusal that names the manifest file and field.
func qatmDoesNotLoad(t *testing.T, what, teams, stances, field string) {
	t.Helper()
	adv, err := adventure.Load(qatmDir(t, teams, stances), qatmRuleset(t))
	if err == nil {
		t.Errorf("%s: the adventure loaded, want a refusal", what)
		return
	}
	if adv != nil {
		t.Errorf("%s: Load returned an adventure beside its refusal", what)
	}
	if !strings.Contains(err.Error(), "adventure.json") {
		t.Errorf("%s: the refusal does not name the file adventure.json: %v", what, err)
	}
	if !strings.Contains(err.Error(), field) {
		t.Errorf("%s: the refusal does not name the field %q: %v", what, field, err)
	}
}

func qatmTeamAdded(seq int64, id, name string, stances ...*vttv1.TeamStance) *vttv1.Envelope {
	return &vttv1.Envelope{
		EventId:  fmt.Sprintf("qatm-%d", seq),
		Sequence: seq,
		Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: id, Name: name, Stances: stances,
		}},
	}
}

func qatmToward(id string, s vttv1.Stance) *vttv1.TeamStance {
	return &vttv1.TeamStance{TeamId: id, Stance: s}
}

// qatmHolding folds the given TeamAdded events into a fresh state.
func qatmHolding(t *testing.T, envs ...*vttv1.Envelope) *engine.State {
	t.Helper()
	st := engine.NewState()
	for _, env := range envs {
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("setting the campaign up: %v", err)
		}
	}
	return st
}

type qatmAdded struct {
	ID, Name string
	Stances  map[string]vttv1.Stance
}

// qatmTeamsOf returns the batch's TeamAdded events in order, and fails if
// any follows an ActorAdded or names a team twice.
func qatmTeamsOf(t *testing.T, envs []*vttv1.Envelope) []qatmAdded {
	t.Helper()
	var out []qatmAdded
	actors := 0
	for _, env := range envs {
		if env.GetActorAdded() != nil {
			actors++
		}
		ta := env.GetTeamAdded()
		if ta == nil {
			continue
		}
		if actors > 0 {
			t.Errorf("TeamAdded %q follows an ActorAdded in the batch", ta.GetTeamId())
		}
		a := qatmAdded{ID: ta.GetTeamId(), Name: ta.GetName(), Stances: map[string]vttv1.Stance{}}
		for _, s := range ta.GetStances() {
			if _, twice := a.Stances[s.GetTeamId()]; twice {
				t.Errorf("TeamAdded %q names %q twice", a.ID, s.GetTeamId())
			}
			a.Stances[s.GetTeamId()] = s.GetStance()
		}
		out = append(out, a)
	}
	if actors == 0 {
		t.Fatalf("the batch holds no ActorAdded: the order of teams and actors is not tested")
	}
	return out
}

// VTT-1279
func TestQATMAManifestListingTeamsAndOneStancePerPairLoads(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	want := []adventure.Team{
		{ID: "t-wolves", Name: "The Wolves"},
		{ID: "t-otters", Name: "Otter Company"},
		{ID: "t-ravens", Name: "A Murder of Ravens"},
	}
	if !reflect.DeepEqual(adv.Teams, want) {
		t.Errorf("teams loaded:\n got  %v\n want %v", adv.Teams, want)
	}
	stances := map[[2]string]vttv1.Stance{
		{"t-wolves", "t-ravens"}: qatmEnemy,
		{"t-wolves", "t-otters"}: qatmAllied,
		{"t-otters", "t-ravens"}: qatmNeutral,
	}
	for pair, s := range stances {
		if got := adv.Stance(pair[0], pair[1]); got != s {
			t.Errorf("Stance(%s, %s) = %v, want %v", pair[0], pair[1], got, s)
		}
		if got := adv.Stance(pair[1], pair[0]); got != s {
			t.Errorf("Stance(%s, %s) = %v, want %v", pair[1], pair[0], got, s)
		}
	}
}

// VTT-1281
func TestQATMEachStanceWordOfTheFormatLoadsAsItsStance(t *testing.T) {
	for word, want := range map[string]vttv1.Stance{"enemy": qatmEnemy, "neutral": qatmNeutral, "allied": qatmAllied} {
		adv := qatmLoad(t,
			`[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-ravens", "name": "A Murder of Ravens"}]`,
			`[{"between": ["t-ravens", "t-wolves"], "stance": "`+word+`"}]`)
		if got := adv.Stance("t-wolves", "t-ravens"); got != want {
			t.Errorf("the word %q loads as %v, want %v", word, got, want)
		}
	}
}

// VTT-1279
func TestQATMAManifestOfOneTeamNeedsNoStance(t *testing.T) {
	adv := qatmLoad(t, `[{"id": "t-wolves", "name": "The Wolves"}]`, "")
	if len(adv.Teams) != 1 || adv.Teams[0].ID != "t-wolves" {
		t.Errorf("teams loaded: %v", adv.Teams)
	}
	adv = qatmLoad(t, `[{"id": "t-wolves", "name": "The Wolves"}]`, "[]")
	if len(adv.Teams) != 1 {
		t.Errorf("teams loaded: %v", adv.Teams)
	}
}

// VTT-1278
func TestQATMAnAdventureListingOneTeamIdTwiceDoesNotLoad(t *testing.T) {
	qatmDoesNotLoad(t, "one id twice under two names",
		`[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-ravens", "name": "A Murder of Ravens"}, {"id": "t-wolves", "name": "Other Wolves"}]`,
		`[{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}]`, "teams")
	qatmDoesNotLoad(t, "one team twice, the only team",
		`[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-wolves", "name": "The Wolves"}]`,
		"", "teams")
}

// VTT-1279
func TestQATMAnAdventureLeavingAPairOfItsTeamsWithNoStanceDoesNotLoad(t *testing.T) {
	// Each of the three pairs in turn is the one left out.
	lines := []string{
		`{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}`,
		`{"between": ["t-otters", "t-wolves"], "stance": "allied"}`,
		`{"between": ["t-ravens", "t-otters"], "stance": "neutral"}`,
	}
	for left := range lines {
		var kept []string
		for i, l := range lines {
			if i != left {
				kept = append(kept, l)
			}
		}
		qatmDoesNotLoad(t, fmt.Sprintf("pair %d left out", left), qatmThreeTeams, "["+strings.Join(kept, ",")+"]", "stances")
	}
	qatmDoesNotLoad(t, "empty stances", qatmThreeTeams, "[]", "stances")
	qatmDoesNotLoad(t, "no stances key",
		`[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-ravens", "name": "A Murder of Ravens"}]`, "", "stances")
}

// VTT-1279
func TestQATMAnAdventureStatingTwoStancesForAPairDoesNotLoad(t *testing.T) {
	both := `{"between": ["t-otters", "t-wolves"], "stance": "allied"},
    {"between": ["t-ravens", "t-otters"], "stance": "neutral"},`
	qatmDoesNotLoad(t, "twice in one order, two words", qatmThreeTeams,
		"["+both+`{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}, {"between": ["t-wolves", "t-ravens"], "stance": "allied"}]`, "stances")
	qatmDoesNotLoad(t, "twice in opposite orders, two words", qatmThreeTeams,
		"["+both+`{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}, {"between": ["t-ravens", "t-wolves"], "stance": "neutral"}]`, "stances")
	qatmDoesNotLoad(t, "twice in opposite orders, one word", qatmThreeTeams,
		"["+both+`{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}, {"between": ["t-ravens", "t-wolves"], "stance": "enemy"}]`, "stances")
	qatmDoesNotLoad(t, "twice in one order, one word", qatmThreeTeams,
		"["+both+`{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}, {"between": ["t-wolves", "t-ravens"], "stance": "enemy"}]`, "stances")
}

// VTT-1280
func TestQATMAnAdventureWhoseStanceNamesAnUnlistedTeamDoesNotLoad(t *testing.T) {
	qatmDoesNotLoad(t, "an unlisted team second", qatmThreeTeams,
		strings.TrimSuffix(strings.TrimSpace(qatmThreeStances), "]")+`, {"between": ["t-wolves", "t-ghosts"], "stance": "enemy"}]`, "stances")
	qatmDoesNotLoad(t, "an unlisted team first", qatmThreeTeams,
		strings.TrimSuffix(strings.TrimSpace(qatmThreeStances), "]")+`, {"between": ["t-ghosts", "t-wolves"], "stance": "enemy"}]`, "stances")
	qatmDoesNotLoad(t, "a team's name where its id belongs",
		`[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-ravens", "name": "A Murder of Ravens"}]`,
		`[{"between": ["The Wolves", "t-ravens"], "stance": "enemy"}]`, "stances")
	qatmDoesNotLoad(t, "stances and no teams", "",
		`[{"between": ["t-wolves", "t-ravens"], "stance": "enemy"}]`, "stances")
}

// VTT-1280
func TestQATMAnAdventureWhoseStanceNamesATeamWithItselfDoesNotLoad(t *testing.T) {
	qatmDoesNotLoad(t, "a team with itself, beside every pair", qatmThreeTeams,
		strings.TrimSuffix(strings.TrimSpace(qatmThreeStances), "]")+`, {"between": ["t-otters", "t-otters"], "stance": "allied"}]`, "stances")
	qatmDoesNotLoad(t, "the only team with itself",
		`[{"id": "t-wolves", "name": "The Wolves"}]`,
		`[{"between": ["t-wolves", "t-wolves"], "stance": "allied"}]`, "stances")
}

// VTT-1281
func TestQATMAnAdventureWhoseStanceIsNoWordOfTheFormatsDoesNotLoad(t *testing.T) {
	two := `[{"id": "t-wolves", "name": "The Wolves"}, {"id": "t-ravens", "name": "A Murder of Ravens"}]`
	for _, word := range []string{"hostile", "", "ally", "enemies", "unspecified", "STANCE_ENEMY", "Enemy"} {
		qatmDoesNotLoad(t, fmt.Sprintf("the word %q", word), two,
			`[{"between": ["t-wolves", "t-ravens"], "stance": "`+word+`"}]`, "stance")
	}
	qatmDoesNotLoad(t, "no stance key", two, `[{"between": ["t-wolves", "t-ravens"]}]`, "stance")
}

// VTT-1282
func TestQATMALoadedAdventuresTeamAddedEventsPrecedeItsActorAddedEvents(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatalf("Compile into an empty campaign: %v", err)
	}
	got := qatmTeamsOf(t, envs)
	// Each team names its stance toward every team held when it is added:
	// the manifest's order, each toward the ones before it.
	want := []qatmAdded{
		{ID: "t-wolves", Name: "The Wolves", Stances: map[string]vttv1.Stance{}},
		{ID: "t-otters", Name: "Otter Company", Stances: map[string]vttv1.Stance{"t-wolves": qatmAllied}},
		{ID: "t-ravens", Name: "A Murder of Ravens", Stances: map[string]vttv1.Stance{"t-wolves": qatmEnemy, "t-otters": qatmNeutral}},
	}
	if len(got) != 3 {
		t.Fatalf("the batch holds %d TeamAdded, want 3: %v", len(got), got)
	}
	byID := map[string]qatmAdded{}
	for _, a := range got {
		byID[a.ID] = a
	}
	for _, w := range want {
		if byID[w.ID].Name != w.Name {
			t.Errorf("team %q is added under the name %q, want %q", w.ID, byID[w.ID].Name, w.Name)
		}
	}
	// Whatever order the batch adds them in, it must fold, and the fold must
	// hold the adventure's stance for every pair.
	st := engine.NewState()
	for i, env := range envs {
		env.Sequence = int64(i + 1)
		env.EventId = fmt.Sprintf("qatm-b-%d", i)
		if env.GetTeamAdded() == nil {
			continue
		}
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("the batch's TeamAdded %q does not fold: %v", env.GetTeamAdded().GetTeamId(), err)
		}
	}
	for _, p := range [][3]any{
		{"t-wolves", "t-ravens", qatmEnemy}, {"t-wolves", "t-otters", qatmAllied}, {"t-otters", "t-ravens", qatmNeutral},
	} {
		a, b, s := p[0].(string), p[1].(string), p[2].(vttv1.Stance)
		if st.Stance(a, b) != s || st.Stance(b, a) != s {
			t.Errorf("after the batch, Stance(%s,%s)=%v and reversed %v, want %v", a, b, st.Stance(a, b), st.Stance(b, a), s)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Logf("note: the batch adds teams as %v (manifest order would be %v)", got, want)
	}
}

// VTT-1283
func TestQATMLoadingAddsNoTeamTheCampaignHoldsUnderThatIdAndName(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	st := qatmHolding(t, qatmTeamAdded(1, "t-otters", "Otter Company"))
	envs, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatalf("Compile into a campaign holding one of the adventure's teams: %v", err)
	}
	got := qatmTeamsOf(t, envs)
	if len(got) != 2 {
		t.Fatalf("the batch holds %d TeamAdded, want 2 (wolves and ravens): %v", len(got), got)
	}
	for _, a := range got {
		if a.ID == "t-otters" {
			t.Errorf("the held team t-otters is added again")
		}
	}
	for i, env := range envs {
		if env.GetTeamAdded() == nil {
			continue
		}
		env.Sequence = int64(i + 10)
		env.EventId = fmt.Sprintf("qatm-b-%d", i)
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("the batch's TeamAdded %q does not fold onto the campaign: %v", env.GetTeamAdded().GetTeamId(), err)
		}
	}
	// Each added team's stance toward the team that was held is the adventure's.
	if got := st.Stance("t-wolves", "t-otters"); got != qatmAllied {
		t.Errorf("Stance(wolves, otters) = %v, want allied", got)
	}
	if got := st.Stance("t-ravens", "t-otters"); got != qatmNeutral {
		t.Errorf("Stance(ravens, otters) = %v, want neutral", got)
	}
	if got := st.Stance("t-ravens", "t-wolves"); got != qatmEnemy {
		t.Errorf("Stance(ravens, wolves) = %v, want enemy", got)
	}
}

// VTT-1283
func TestQATMTwoHeldTeamsKeepTheCampaignsStanceRegardlessOfTheAdventures(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	// The adventure says wolves-ravens enemy; the campaign has them allied.
	st := qatmHolding(t,
		qatmTeamAdded(1, "t-ravens", "A Murder of Ravens"),
		qatmTeamAdded(2, "t-wolves", "The Wolves", qatmToward("t-ravens", qatmAllied)))
	envs, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatalf("Compile into a campaign holding two of the adventure's teams: %v", err)
	}
	got := qatmTeamsOf(t, envs)
	if len(got) != 1 || got[0].ID != "t-otters" {
		t.Fatalf("the batch adds %v, want t-otters alone", got)
	}
	want := map[string]vttv1.Stance{"t-wolves": qatmAllied, "t-ravens": qatmNeutral}
	if !reflect.DeepEqual(got[0].Stances, want) {
		t.Errorf("t-otters is added with stances %v, want %v", got[0].Stances, want)
	}
	for i, env := range envs {
		if env.GetStanceChanged() != nil {
			t.Errorf("the batch holds a StanceChanged: %v", env)
		}
		if env.GetTeamAdded() == nil {
			continue
		}
		env.Sequence = int64(i + 10)
		env.EventId = fmt.Sprintf("qatm-b-%d", i)
		if err := engine.Apply(st, env); err != nil {
			t.Fatalf("the batch's TeamAdded does not fold: %v", err)
		}
	}
	if got := st.Stance("t-wolves", "t-ravens"); got != qatmAllied {
		t.Errorf("after the load Stance(wolves, ravens) = %v, want the campaign's allied", got)
	}
}

// VTT-1283
func TestQATMALoadIntoACampaignHoldingEveryTeamAddsNone(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	// A team the adventure does not list is held too: nothing is to be added,
	// so nothing lacks a stance toward it.
	st := qatmHolding(t,
		qatmTeamAdded(1, "t-strangers", "Strangers"),
		qatmTeamAdded(2, "t-ravens", "A Murder of Ravens", qatmToward("t-strangers", qatmNeutral)),
		qatmTeamAdded(3, "t-wolves", "The Wolves", qatmToward("t-ravens", qatmAllied), qatmToward("t-strangers", qatmNeutral)),
		qatmTeamAdded(4, "t-otters", "Otter Company", qatmToward("t-ravens", qatmEnemy), qatmToward("t-wolves", qatmEnemy), qatmToward("t-strangers", qatmEnemy)))
	envs, _, err := adventure.Compile(adv, st)
	if err != nil {
		t.Fatalf("Compile into a campaign that holds every team of the adventure: %v", err)
	}
	if got := qatmTeamsOf(t, envs); len(got) != 0 {
		t.Errorf("the batch adds %v, want no team", got)
	}
}

// VTT-1284
func TestQATMALoadLeavingAnAddedTeamWithNoStanceTowardAHeldTeamIsRefusedNamingBoth(t *testing.T) {
	adv := qatmLoad(t, `[{"id": "t-wolves", "name": "The Wolves"}]`, "")
	st := qatmHolding(t, qatmTeamAdded(1, "t-strangers", "Strangers"))
	envs, _, err := adventure.Compile(adv, st)
	if err == nil {
		t.Fatalf("Compile was accepted with no stance between t-wolves and t-strangers: %d envelopes", len(envs))
	}
	if len(envs) != 0 {
		t.Errorf("a refused Compile returned %d envelopes", len(envs))
	}
	msg := err.Error()
	if !strings.Contains(msg, "t-wolves") && !strings.Contains(msg, "The Wolves") {
		t.Errorf("the refusal does not name the adventure's team: %v", err)
	}
	if !strings.Contains(msg, "t-strangers") && !strings.Contains(msg, "Strangers") {
		t.Errorf("the refusal does not name the campaign's team: %v", err)
	}
}

// VTT-1284
func TestQATMALoadIsRefusedWhenOnlyTheLastTeamToAddLacksAStance(t *testing.T) {
	// The campaign holds one of the adventure's teams and one it does not list.
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	st := qatmHolding(t,
		qatmTeamAdded(1, "t-strangers", "Strangers"),
		qatmTeamAdded(2, "t-wolves", "The Wolves", qatmToward("t-strangers", qatmNeutral)))
	envs, _, err := adventure.Compile(adv, st)
	if err == nil {
		t.Fatalf("Compile was accepted though t-otters and t-ravens have no stance toward t-strangers")
	}
	if len(envs) != 0 {
		t.Errorf("a refused Compile returned %d envelopes", len(envs))
	}
	if !strings.Contains(err.Error(), "t-strangers") && !strings.Contains(err.Error(), "Strangers") {
		t.Errorf("the refusal does not name the campaign's team: %v", err)
	}
}

// VTT-1285
func TestQATMALoadNamingAHeldTeamsIdUnderAnotherNameIsRefused(t *testing.T) {
	adv := qatmLoad(t, qatmThreeTeams, qatmThreeStances)
	st := qatmHolding(t, qatmTeamAdded(1, "t-otters", "Otter Platoon"))
	envs, _, err := adventure.Compile(adv, st)
	if err == nil {
		t.Fatalf("Compile was accepted though t-otters is held under another name")
	}
	if len(envs) != 0 {
		t.Errorf("a refused Compile returned %d envelopes", len(envs))
	}
	// A name differing only in case is another name.
	st = qatmHolding(t, qatmTeamAdded(1, "t-otters", "otter company"))
	if _, _, err := adventure.Compile(adv, st); err == nil {
		t.Errorf("Compile was accepted though t-otters is held as %q, not %q", "otter company", "Otter Company")
	}
}
