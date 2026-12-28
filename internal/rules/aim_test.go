package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// aimState holds four teams, crew allied to guild, neutral to market and
// enemy to raiders, an actor or two on each, and two actors on no team.
func aimState() *engine.State {
	st := engine.NewState()
	stances := map[[2]string]vttv1.Stance{
		{"crew", "guild"}:     vttv1.Stance_STANCE_ALLIED,
		{"crew", "market"}:    vttv1.Stance_STANCE_NEUTRAL,
		{"crew", "raiders"}:   vttv1.Stance_STANCE_ENEMY,
		{"guild", "market"}:   vttv1.Stance_STANCE_NEUTRAL,
		{"guild", "raiders"}:  vttv1.Stance_STANCE_NEUTRAL,
		{"market", "raiders"}: vttv1.Stance_STANCE_NEUTRAL,
	}
	for id, name := range map[string]string{"crew": "The Crew", "guild": "The Guild", "market": "The Market", "raiders": "The Raiders"} {
		st.Teams[id] = engine.Team{Name: name, Stances: map[string]vttv1.Stance{}}
	}
	for pair, s := range stances {
		st.Teams[pair[0]].Stances[pair[1]] = s
		st.Teams[pair[1]].Stances[pair[0]] = s
	}
	for id, a := range map[string][2]string{
		"alfa": {"Alfa", "crew"}, "bravo": {"Bravo", "crew"}, "golf": {"Golf", "guild"},
		"mike": {"Mike", "market"}, "romeo": {"Romeo", "raiders"},
		"lima": {"Lima", ""}, "oscar": {"", ""}, "sierra": {"Sierra", "strays"},
	} {
		st.Actors[id] = &vttv1.Actor{ActorId: id, Name: a[0], TeamId: a[1]}
	}
	return st
}

func TestTheRelationOfAUseToItsTarget(t *testing.T) {
	st := aimState()
	for _, c := range []struct {
		acting, target string
		want           rules.Relation
		ok             bool
	}{
		{"alfa", "alfa", rules.OwnTeam, true},
		{"lima", "lima", rules.OwnTeam, true},
		{"alfa", "bravo", rules.OwnTeam, true},
		{"alfa", "golf", rules.Allied, true},
		{"golf", "alfa", rules.Allied, true},
		{"alfa", "mike", rules.Neutral, true},
		{"alfa", "romeo", rules.Enemy, true},
		{"romeo", "alfa", rules.Enemy, true},
		{"alfa", "lima", "", false},
		{"lima", "alfa", "", false},
		{"lima", "oscar", "", false},
		{"alfa", "sierra", "", false},
		{"alfa", "nobody", "", false},
		{"nobody", "alfa", "", false},
	} {
		got, ok := rules.RelationOf(st, c.acting, c.target)
		if got != c.want || ok != c.ok {
			t.Errorf("RelationOf(%s, %s) = %q, %v, want %q, %v", c.acting, c.target, got, ok, c.want, c.ok)
		}
	}
}

func aimedRuleset(sorts bool, aimAt ...rules.Relation) *rules.Ruleset {
	return &rules.Ruleset{AimByTeam: sorts, Compiled: map[string]*rules.CompiledPower{
		"mend": {ID: "mend", Name: "Mend", Targeting: rules.Targeting{MaxTargets: 3, AimAt: aimAt}},
	}}
}

func use(acting string, targets ...string) *vttv1.UseAbility {
	return &vttv1.UseAbility{ActorId: acting, AbilityId: "mend", TargetIds: targets}
}

func expectAim(t *testing.T, rs *rules.Ruleset, cmd *vttv1.UseAbility, ownTeamAlone bool, want string) {
	t.Helper()
	err := rs.AimFault(aimState(), cmd, ownTeamAlone)
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != want {
		t.Errorf("AimFault(%s at %v, ownTeamAlone %v) = %q, want %q", cmd.GetActorId(), cmd.GetTargetIds(), ownTeamAlone, got, want)
	}
}

// VTT-1301 VTT-1302 VTT-1303
func TestAUseJudgedInFullIsRefusedOutsideTheAbilitysRelations(t *testing.T) {
	helps := aimedRuleset(true, rules.OwnTeam, rules.Allied)
	harms := aimedRuleset(true, rules.Neutral, rules.Enemy)
	for _, c := range []struct {
		rs      *rules.Ruleset
		acting  string
		targets []string
		want    string
	}{
		{helps, "alfa", []string{"alfa"}, ""},
		{helps, "lima", []string{"lima"}, ""},
		{helps, "alfa", []string{"bravo", "golf"}, ""},
		{harms, "alfa", []string{"mike", "romeo"}, ""},
		{harms, "alfa", []string{"alfa"}, "Mend may not be aimed at Alfa, the one using it."},
		{harms, "oscar", []string{"oscar"}, "Mend may not be aimed at oscar, the one using it."},
		{harms, "alfa", []string{"bravo"}, "Mend may not be aimed at Bravo: Alfa and Bravo are both on The Crew."},
		{harms, "alfa", []string{"golf"}, "Mend may not be aimed at Golf: The Crew and The Guild are allied."},
		{helps, "alfa", []string{"mike"}, "Mend may not be aimed at Mike: The Crew and The Market are neutral."},
		{helps, "alfa", []string{"romeo"}, "Mend may not be aimed at Romeo: The Crew and The Raiders are enemies."},
		{helps, "romeo", []string{"alfa"}, "Mend may not be aimed at Alfa: The Raiders and The Crew are enemies."},
		{helps, "alfa", []string{"bravo", "romeo", "mike"}, "Mend may not be aimed at Romeo: The Crew and The Raiders are enemies."},
		{helps, "alfa", []string{"nobody", "romeo"}, "Mend may not be aimed at Romeo: The Crew and The Raiders are enemies."},
		{harms, "alfa", []string{"lima"}, "Mend may not be aimed at Lima: Lima is on no team."},
		{harms, "alfa", []string{"oscar"}, "Mend may not be aimed at oscar: oscar is on no team."},
		{harms, "lima", []string{"romeo"}, "Mend may not be aimed at Romeo: Lima is on no team."},
		{harms, "lima", []string{"oscar"}, "Mend may not be aimed at oscar: Lima is on no team."},
		{helps, "lima", []string{"alfa"}, "Mend may not be aimed at Alfa: Lima is on no team."},
	} {
		expectAim(t, c.rs, use(c.acting, c.targets...), false, c.want)
	}
}

// VTT-1304 VTT-1305 VTT-1306
func TestAUseJudgedByOwnTeamAloneIsRefusedOnlyForOwnTeamOrNot(t *testing.T) {
	const (
		atOwn   = "Mend may not be aimed at your own team."
		outside = "Mend may not be aimed outside your own team."
	)
	helps := aimedRuleset(true, rules.OwnTeam, rules.Allied)
	harms := aimedRuleset(true, rules.Enemy)
	inward := aimedRuleset(true, rules.OwnTeam)
	for _, c := range []struct {
		rs      *rules.Ruleset
		acting  string
		targets []string
		want    string
	}{
		{helps, "alfa", []string{"alfa", "bravo"}, ""},
		{helps, "alfa", []string{"golf", "mike", "romeo", "lima"}, ""},
		{harms, "alfa", []string{"golf", "mike", "romeo", "lima", "oscar"}, ""},
		{harms, "lima", []string{"alfa", "oscar"}, ""},
		{harms, "alfa", []string{"alfa"}, atOwn},
		{harms, "alfa", []string{"romeo", "bravo"}, atOwn},
		{harms, "lima", []string{"lima"}, atOwn},
		{inward, "alfa", []string{"alfa", "bravo"}, ""},
		{inward, "lima", []string{"lima"}, ""},
		{inward, "alfa", []string{"golf"}, outside},
		{inward, "alfa", []string{"romeo"}, outside},
		{inward, "alfa", []string{"bravo", "lima"}, outside},
		{inward, "lima", []string{"oscar"}, outside},
	} {
		expectAim(t, c.rs, use(c.acting, c.targets...), true, c.want)
	}
}

// VTT-1300
func TestNoUseIsJudgedByTeamUnderARulesetThatDoesNotSortAimByTeam(t *testing.T) {
	rs := aimedRuleset(false)
	for _, ownTeamAlone := range []bool{false, true} {
		for _, target := range []string{"alfa", "bravo", "golf", "mike", "romeo", "lima"} {
			expectAim(t, rs, use("alfa", target), ownTeamAlone, "")
			expectAim(t, rs, use("lima", target), ownTeamAlone, "")
		}
	}
}

func TestAUseOfAnAbilityOrByAnActorNotHeldIsLeftToTheResolver(t *testing.T) {
	rs := aimedRuleset(true, rules.OwnTeam)
	cmd := use("alfa", "romeo")
	cmd.AbilityId = "unheld"
	expectAim(t, rs, cmd, false, "")
	expectAim(t, rs, use("nobody", "romeo"), false, "")
	expectAim(t, rs, use("nobody", "romeo"), true, "")
}
