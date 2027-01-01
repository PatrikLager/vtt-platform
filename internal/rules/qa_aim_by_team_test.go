package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaAimShipped = "../../rulesets"

// qaAimCopy copies the shipped tavern-brawl, less its goldens, to a temp dir.
func qaAimCopy(t *testing.T) string {
	t.Helper()
	src := filepath.Join(qaAimShipped, "tavern-brawl")
	dst := filepath.Join(t.TempDir(), "tavern-brawl")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "goldens" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), raw, 0o644)
	})
	if err != nil {
		t.Fatalf("copy ruleset: %v", err)
	}
	return dst
}

func qaAimEdit(t *testing.T, path string, edit func(doc map[string]any)) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc := map[string]any{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	edit(doc)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func qaAimAbility(dir, id string) string {
	return filepath.Join(dir, "abilities", id+".json")
}

func qaAimSetList(t *testing.T, dir, id string, list ...string) {
	t.Helper()
	qaAimEdit(t, qaAimAbility(dir, id), func(doc map[string]any) {
		doc["aim_at"] = list
	})
}

var qaAimIDs = []string{"fists", "chair-swing", "sober-up", "splash-of-water", "mug-volley", "barge", "tackle"}

// qaAimUnsorted is the copy with no aim_by_team and no aim_at anywhere.
func qaAimUnsorted(t *testing.T) string {
	t.Helper()
	dir := qaAimCopy(t)
	qaAimEdit(t, filepath.Join(dir, "ruleset.json"), func(doc map[string]any) {
		delete(doc, "aim_by_team")
	})
	for _, id := range qaAimIDs {
		qaAimEdit(t, qaAimAbility(dir, id), func(doc map[string]any) {
			delete(doc, "aim_at")
		})
	}
	return dir
}

// qaAimSorted loads a copy whose four abilities state four different lists.
func qaAimSorted(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := qaAimCopy(t)
	qaAimSetList(t, dir, "fists", "enemy")
	qaAimSetList(t, dir, "sober-up", "own_team")
	qaAimSetList(t, dir, "chair-swing", "own_team", "allied")
	qaAimSetList(t, dir, "splash-of-water", "own_team", "allied", "neutral", "enemy")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("load sorted copy: %v", err)
	}
	return rs
}

func qaAimWords(list []rules.Relation) []string {
	out := make([]string, 0, len(list))
	for _, r := range list {
		out = append(out, string(r))
	}
	sort.Strings(out)
	return out
}

func qaAimWantRefusal(t *testing.T, err error, file string) {
	t.Helper()
	if err == nil {
		t.Fatalf("the ruleset loaded, want a refusal naming %s and aim_at", file)
	}
	for _, want := range []string{file, "aim_at"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not name %q", err, want)
		}
	}
}

// item 1
func TestQAAimManifestSaysWhetherAimIsSorted(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(doc map[string]any)
		want bool
	}{
		{"true", func(doc map[string]any) { doc["aim_by_team"] = true }, true},
		{"false", func(doc map[string]any) { doc["aim_by_team"] = false }, false},
		{"absent", func(doc map[string]any) { delete(doc, "aim_by_team") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := qaAimCopy(t)
			if !tc.want {
				dir = qaAimUnsorted(t)
			}
			qaAimEdit(t, filepath.Join(dir, "ruleset.json"), tc.set)
			rs, err := rules.Load(dir)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if rs.AimByTeam != tc.want {
				t.Errorf("AimByTeam = %v, want %v", rs.AimByTeam, tc.want)
			}
		})
	}
}

// item 1
func TestQAAimSortedRulesetRefusesABadList(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(doc map[string]any)
	}{
		{"none", func(doc map[string]any) { delete(doc, "aim_at") }},
		{"empty", func(doc map[string]any) { doc["aim_at"] = []string{} }},
		{"unknown word", func(doc map[string]any) {
			doc["aim_at"] = []string{"enemy", "stranger"}
		}},
		{"repeated word", func(doc map[string]any) {
			doc["aim_at"] = []string{"enemy", "allied", "enemy"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := qaAimCopy(t)
			if _, err := rules.Load(dir); err != nil {
				t.Fatalf("the unedited copy does not load: %v", err)
			}
			qaAimEdit(t, qaAimAbility(dir, "fists"), tc.edit)
			_, err := rules.Load(dir)
			qaAimWantRefusal(t, err, "fists.json")
		})
	}
}

// item 1
func TestQAAimUnsortedRulesetRefusesAList(t *testing.T) {
	for _, manifest := range []string{"absent", "false"} {
		t.Run(manifest, func(t *testing.T) {
			dir := qaAimUnsorted(t)
			if manifest == "false" {
				path := filepath.Join(dir, "ruleset.json")
				qaAimEdit(t, path, func(doc map[string]any) {
					doc["aim_by_team"] = false
				})
			}
			if _, err := rules.Load(dir); err != nil {
				t.Fatalf("the copy with no list does not load: %v", err)
			}
			qaAimSetList(t, dir, "sober-up", "own_team")
			_, err := rules.Load(dir)
			qaAimWantRefusal(t, err, "sober-up.json")
		})
	}
}

// item 1
func TestQAAimCompiledAbilityHoldsTheList(t *testing.T) {
	dir := qaAimCopy(t)
	qaAimSetList(t, dir, "fists", "enemy")
	qaAimSetList(t, dir, "sober-up", "allied", "own_team")
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for id, want := range map[string][]string{
		"fists":           {"enemy"},
		"sober-up":        {"allied", "own_team"},
		"splash-of-water": {"allied", "enemy", "neutral", "own_team"},
	} {
		got := qaAimWords(rs.Compiled[id].Targeting.AimAt)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: compiled list %v, want %v", id, got, want)
		}
	}

	plain, err := rules.Load(qaAimUnsorted(t))
	if err != nil {
		t.Fatalf("load unsorted: %v", err)
	}
	for _, id := range qaAimIDs {
		if got := plain.Compiled[id].Targeting.AimAt; len(got) != 0 {
			t.Errorf("%s: an unsorted ruleset compiled the list %v", id, got)
		}
	}
}

// The requirement's paragraph on the shipped rulesets, after item 10.
func TestQAAimShippedRulesetsStateTheirLists(t *testing.T) {
	all := []string{"allied", "enemy", "neutral", "own_team"}
	friendly := []string{"allied", "own_team"}
	hostile := []string{"enemy", "neutral"}
	for dir, lists := range map[string]map[string][]string{
		"tavern-brawl": {
			"sober-up": friendly, "fists": all, "chair-swing": all,
			"splash-of-water": all, "mug-volley": all, "barge": all, "tackle": all,
		},
		"dnd45e-minimal": {"rally": friendly, "draw-weapon": {"own_team"}},
	} {
		rs, err := rules.Load(filepath.Join(qaAimShipped, dir))
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if !rs.AimByTeam {
			t.Errorf("%s does not sort aim by team", dir)
		}
		for id, cp := range rs.Compiled {
			want, named := lists[id]
			if !named {
				want = hostile
			}
			if got := qaAimWords(cp.Targeting.AimAt); !reflect.DeepEqual(got, want) {
				t.Errorf("%s %s: list %v, want %v", dir, id, got, want)
			}
		}
		for id := range lists {
			if rs.Compiled[id] == nil {
				t.Errorf("%s holds no %s", dir, id)
			}
		}
	}
}

func qaAimActor(id, name, team string) *vttv1.Actor {
	return &vttv1.Actor{
		ActorId: id, Name: name, TeamId: team,
		Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
	}
}

func qaAimState() *engine.State {
	st := engine.NewState()
	for _, a := range []*vttv1.Actor{
		qaAimActor("ada", "Ada", "crew"),
		qaAimActor("bo", "Bo", "crew"),
		qaAimActor("u2", "", "crew"),
		qaAimActor("rex", "Rex", "rivals"),
		qaAimActor("lou", "Lou", "locals"),
		qaAimActor("fay", "Fay", "friends"),
		qaAimActor("nix", "Nix", ""),
		qaAimActor("ode", "Ode", ""),
	} {
		st.Actors[a.ActorId] = a
	}
	stances := map[string]map[string]vttv1.Stance{
		"crew": {
			"rivals":  vttv1.Stance_STANCE_ENEMY,
			"locals":  vttv1.Stance_STANCE_NEUTRAL,
			"friends": vttv1.Stance_STANCE_ALLIED,
		},
		"rivals": {
			"locals":  vttv1.Stance_STANCE_NEUTRAL,
			"friends": vttv1.Stance_STANCE_ENEMY,
		},
		"locals":  {"friends": vttv1.Stance_STANCE_NEUTRAL},
		"friends": {},
	}
	names := map[string]string{
		"crew": "The Crew", "rivals": "The Rivals",
		"locals": "The Locals", "friends": "The Friends",
	}
	st.Teams = map[string]engine.Team{}
	for id, name := range names {
		st.Teams[id] = engine.Team{Name: name, Stances: map[string]vttv1.Stance{}}
	}
	for a, row := range stances {
		for b, s := range row {
			st.Teams[a].Stances[b] = s
			st.Teams[b].Stances[a] = s
		}
	}
	return st
}

// item 3
func TestQAAimRelationOf(t *testing.T) {
	st := qaAimState()
	for _, tc := range []struct {
		acting, target string
		want           rules.Relation
		held           bool
	}{
		{"ada", "ada", rules.OwnTeam, true},
		{"nix", "nix", rules.OwnTeam, true},
		{"ada", "bo", rules.OwnTeam, true},
		{"bo", "ada", rules.OwnTeam, true},
		{"ada", "rex", rules.Enemy, true},
		{"rex", "ada", rules.Enemy, true},
		{"ada", "lou", rules.Neutral, true},
		{"ada", "fay", rules.Allied, true},
		{"fay", "rex", rules.Enemy, true},
		{"ada", "nix", "", false},
		{"nix", "ada", "", false},
		{"nix", "ode", "", false},
	} {
		got, held := rules.RelationOf(st, tc.acting, tc.target)
		if held != tc.held || (held && got != tc.want) {
			t.Errorf("RelationOf(%s, %s) = %q, %v, want %q, %v",
				tc.acting, tc.target, got, held, tc.want, tc.held)
		}
	}
}

type qaAimCase struct {
	ability, acting string
	targets         []string
	want            string
}

func qaAimRun(t *testing.T, rs *rules.Ruleset, alone bool, cases []qaAimCase) {
	t.Helper()
	st := qaAimState()
	for _, tc := range cases {
		cmd := &vttv1.UseAbility{
			ActorId: tc.acting, AbilityId: tc.ability, TargetIds: tc.targets,
		}
		err := rs.AimFault(st, cmd, alone)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("%s by %s at %v:\n got %q\nwant %q",
				tc.ability, tc.acting, tc.targets, got, tc.want)
		}
	}
}

// item 4
func TestQAAimFaultJudgesADMsUseInFull(t *testing.T) {
	const fists = "Fists may not be aimed at "
	const sober = "Sober Up may not be aimed at "
	const chair = "Chair Swing may not be aimed at "
	const splash = "Splash of Water may not be aimed at "
	qaAimRun(t, qaAimSorted(t), false, []qaAimCase{
		{"fists", "ada", []string{"rex"}, ""},
		{"fists", "fay", []string{"rex"}, ""},
		{"sober-up", "ada", []string{"ada"}, ""},
		{"sober-up", "ada", []string{"bo"}, ""},
		{"sober-up", "nix", []string{"nix"}, ""},
		{"chair-swing", "ada", []string{"fay"}, ""},
		{"chair-swing", "ada", []string{"bo"}, ""},
		{"splash-of-water", "ada", []string{"lou"}, ""},
		{"splash-of-water", "ada", []string{"rex"}, ""},
		{"splash-of-water", "ada", []string{"ada"}, ""},

		{"fists", "ada", []string{"ada"}, fists + "Ada, the one using it."},
		{"fists", "nix", []string{"nix"}, fists + "Nix, the one using it."},
		{"fists", "u2", []string{"u2"}, fists + "u2, the one using it."},
		{"fists", "ada", []string{"bo"},
			fists + "Bo: Ada and Bo are both on The Crew."},
		{"fists", "ada", []string{"u2"},
			fists + "u2: Ada and u2 are both on The Crew."},
		{"fists", "u2", []string{"bo"},
			fists + "Bo: u2 and Bo are both on The Crew."},
		{"fists", "ada", []string{"lou"},
			fists + "Lou: The Crew and The Locals are neutral."},
		{"fists", "ada", []string{"fay"},
			fists + "Fay: The Crew and The Friends are allied."},
		{"sober-up", "ada", []string{"rex"},
			sober + "Rex: The Crew and The Rivals are enemies."},
		{"sober-up", "rex", []string{"ada"},
			sober + "Ada: The Rivals and The Crew are enemies."},
		{"sober-up", "ada", []string{"fay"},
			sober + "Fay: The Crew and The Friends are allied."},
		{"chair-swing", "ada", []string{"lou"},
			chair + "Lou: The Crew and The Locals are neutral."},
		{"chair-swing", "ada", []string{"rex"},
			chair + "Rex: The Crew and The Rivals are enemies."},

		{"fists", "ada", []string{"nix"}, fists + "Nix: Nix is on no team."},
		{"fists", "nix", []string{"rex"}, fists + "Rex: Nix is on no team."},
		{"fists", "nix", []string{"ode"}, fists + "Ode: Nix is on no team."},
		{"splash-of-water", "ada", []string{"nix"},
			splash + "Nix: Nix is on no team."},
		{"splash-of-water", "nix", []string{"ada"},
			splash + "Ada: Nix is on no team."},
		{"sober-up", "ada", []string{"nix"}, sober + "Nix: Nix is on no team."},

		{"fists", "ada", []string{"rex", "bo"},
			fists + "Bo: Ada and Bo are both on The Crew."},
		{"fists", "ada", []string{"lou", "bo"},
			fists + "Lou: The Crew and The Locals are neutral."},
	})
}

// item 5
func TestQAAimFaultJudgesAPlayersUseByOwnTeamOrNot(t *testing.T) {
	const own = " may not be aimed at your own team."
	const outside = " may not be aimed outside your own team."
	qaAimRun(t, qaAimSorted(t), true, []qaAimCase{
		{"fists", "ada", []string{"ada"}, "Fists" + own},
		{"fists", "ada", []string{"bo"}, "Fists" + own},
		{"fists", "nix", []string{"nix"}, "Fists" + own},
		{"fists", "ada", []string{"rex"}, ""},
		{"fists", "ada", []string{"lou"}, ""},
		{"fists", "ada", []string{"fay"}, ""},
		{"fists", "ada", []string{"nix"}, ""},
		{"fists", "nix", []string{"rex"}, ""},
		{"fists", "nix", []string{"ode"}, ""},
		{"fists", "ada", []string{"rex", "bo"}, "Fists" + own},

		{"sober-up", "ada", []string{"ada"}, ""},
		{"sober-up", "ada", []string{"bo"}, ""},
		{"sober-up", "nix", []string{"nix"}, ""},
		{"sober-up", "ada", []string{"rex"}, "Sober Up" + outside},
		{"sober-up", "ada", []string{"fay"}, "Sober Up" + outside},
		{"sober-up", "ada", []string{"nix"}, "Sober Up" + outside},
		{"sober-up", "nix", []string{"ada"}, "Sober Up" + outside},

		{"chair-swing", "ada", []string{"bo"}, ""},
		{"chair-swing", "ada", []string{"fay"}, ""},
		{"chair-swing", "ada", []string{"rex"}, ""},
		{"chair-swing", "ada", []string{"lou"}, ""},
		{"chair-swing", "ada", []string{"nix"}, ""},
		{"chair-swing", "nix", []string{"ada"}, ""},

		{"splash-of-water", "ada", []string{"bo"}, ""},
		{"splash-of-water", "ada", []string{"rex"}, ""},
		{"splash-of-water", "ada", []string{"nix"}, ""},
	})
}

// item 2
func TestQAAimFaultJudgesNothingUnderAnUnsortedRuleset(t *testing.T) {
	rs, err := rules.Load(qaAimUnsorted(t))
	if err != nil {
		t.Fatalf("load unsorted: %v", err)
	}
	if rs.AimByTeam {
		t.Fatal("the copy with no aim_by_team sorts aim by team")
	}
	var cases []qaAimCase
	for _, ability := range qaAimIDs {
		for _, acting := range []string{"ada", "nix", "rex"} {
			for _, target := range []string{"ada", "bo", "rex", "lou", "fay", "nix"} {
				cases = append(cases, qaAimCase{ability, acting, []string{target}, ""})
			}
		}
	}
	qaAimRun(t, rs, false, cases)
	qaAimRun(t, rs, true, cases)
}
