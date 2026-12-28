package gateway_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/coder/websocket"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// aimTable seats a DM, an agent and two players around brawler, of the
// heroes, with an actor of each relation to it within reach of its fists:
// mate of its own team, ally of an allied one, trader of a neutral one,
// raider of an enemy one, and stray and loner of none. Lurker, of the
// heroes, stands in another scene, where brawler does not see it. The first
// player acts as brawler and the second as loner.
type aimTable struct {
	*rulesetFixture
	agentToken, brawlerToken, lonerToken string
}

// newAimTable serves tavern-brawl with fists aimed at aimAt, or, with
// sorts false, as a ruleset that does not sort aim by team.
func newAimTable(t *testing.T, sorts bool, aimAt ...rules.Relation) *aimTable {
	t.Helper()
	rs := loadTavernBrawl(t)
	rs.AimByTeam = sorts
	rs.Compiled["fists"].Targeting.AimAt = aimAt
	if !sorts {
		for _, c := range rs.Compiled {
			c.Targeting.AimAt = nil
		}
	}

	path := filepath.Join(t.TempDir(), "campaign.db")
	c, err := campaign.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ids, err := identity.Open(campaign.LogPath(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ids.Close() })
	invite := func(name string, role identity.Role) (string, string) {
		token, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatal(err)
		}
		return token, id
	}
	dmToken, _ := invite("DM", identity.RoleDM)
	agentToken, _ := invite("Agent", identity.RoleAgent)
	brawlerToken, brawlerID := invite("First", identity.RoleSpectator)
	lonerToken, lonerID := invite("Second", identity.RoleSpectator)

	var seeds []any
	team := func(id, name string, stances ...*vttv1.TeamStance) {
		seeds = append(seeds, &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: id, Name: name, Stances: stances}})
	}
	team("heroes", "The Heroes")
	team("guild", "The Guild", toward("heroes", allied)...)
	team("market", "The Market", toward("heroes", neutral, "guild", neutral)...)
	team("raiders", "The Raiders", toward("heroes", enemy, "guild", neutral, "market", neutral)...)
	for _, id := range []string{"room", "cellar"} {
		seeds = append(seeds, &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: id, Name: id, GridWidth: 5, GridHeight: 5}})
	}
	actor := func(id, name, teamID, scene string, x, y int32, abilities ...string) {
		seeds = append(seeds,
			&vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
				ActorId: id, Name: name, TeamId: teamID,
				Attributes: map[string]int32{"brawn": 3, "footing": 0},
				Resources:  map[string]*vttv1.Resource{"drink": {Max: 100}},
				References: abilityRefs("moves", abilities...),
			}}},
			&vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "tok-" + id, SceneId: scene, ActorId: id, Position: &vttv1.GridPosition{X: x, Y: y}}})
	}
	actor("brawler", "Brawler", "heroes", "room", 2, 2, "fists")
	actor("mate", "Mate", "heroes", "room", 1, 2)
	actor("ally", "Ally", "guild", "room", 3, 2)
	actor("trader", "Trader", "market", "room", 2, 1)
	actor("raider", "Raider", "raiders", "room", 2, 3)
	actor("stray", "Stray", "", "room", 1, 1)
	actor("loner", "Loner", "", "room", 3, 3, "fists")
	actor("lurker", "Lurker", "heroes", "cellar", 0, 0)
	for actorID, participantID := range map[string]string{"brawler": brawlerID, "loner": lonerID} {
		seeds = append(seeds, &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId: actorID, ParticipantId: participantID, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}})
	}
	for i, payload := range seeds {
		mustAppend(t, c, fmt.Sprintf("aim-seed-%d", i), payload)
	}

	httpSrv := httptest.NewServer(gateway.New(c, ids).WithRuleset(rs).Handler())
	t.Cleanup(httpSrv.Close)
	return &aimTable{
		rulesetFixture: &rulesetFixture{t: t, srv: httpSrv, dmToken: dmToken},
		agentToken:     agentToken, brawlerToken: brawlerToken, lonerToken: lonerToken,
	}
}

func (tb *aimTable) head(t *testing.T) int64 {
	t.Helper()
	c := tb.dial(tb.dmToken, 0)
	defer c.Close(websocket.StatusNormalClosure, "")
	return expectCatchUpHead(t, c)
}

// punch uses fists as acting at target and fails unless it is answered
// want, the empty string for a use that goes through, and unless a refused
// use leaves the log's head where it was.
func (tb *aimTable) punch(t *testing.T, token, acting, target, want string) {
	t.Helper()
	head := tb.head(t)
	conn := tb.dial(token, 0)
	defer conn.Close(websocket.StatusNormalClosure, "")
	sendCommand(t, conn, sheetUse(acting, "fists", target))
	r := readResult(t, conn)
	if r.GetOk() != (want == "") || r.GetError() != want {
		t.Errorf("%s's fists at %s answered ok=%v %q, want %q", acting, target, r.GetOk(), r.GetError(), want)
	}
	if got := tb.head(t); want != "" && got != head {
		t.Errorf("%s's refused fists at %s moved the log's head from %d to %d", acting, target, head, got)
	}
}

// VTT-1301 VTT-1302 VTT-1303
func TestADMsAndAnAgentsUseIsJudgedByTheRelationOfItsTarget(t *testing.T) {
	harms := newAimTable(t, true, rules.Neutral, rules.Enemy)
	helps := newAimTable(t, true, rules.OwnTeam, rules.Allied)
	for role, tokens := range map[string][2]string{
		"dm":    {harms.dmToken, helps.dmToken},
		"agent": {harms.agentToken, helps.agentToken},
	} {
		t.Run(role, func(t *testing.T) {
			harms.punch(t, tokens[0], "brawler", "raider", "")
			harms.punch(t, tokens[0], "brawler", "trader", "")
			harms.punch(t, tokens[0], "brawler", "brawler", "Fists may not be aimed at Brawler, the one using it.")
			harms.punch(t, tokens[0], "brawler", "mate", "Fists may not be aimed at Mate: Brawler and Mate are both on The Heroes.")
			harms.punch(t, tokens[0], "brawler", "ally", "Fists may not be aimed at Ally: The Heroes and The Guild are allied.")
			harms.punch(t, tokens[0], "brawler", "stray", "Fists may not be aimed at Stray: Stray is on no team.")
			harms.punch(t, tokens[0], "loner", "brawler", "Fists may not be aimed at Brawler: Loner is on no team.")

			helps.punch(t, tokens[1], "brawler", "brawler", "")
			helps.punch(t, tokens[1], "brawler", "mate", "")
			helps.punch(t, tokens[1], "brawler", "ally", "")
			helps.punch(t, tokens[1], "loner", "loner", "")
			helps.punch(t, tokens[1], "brawler", "trader", "Fists may not be aimed at Trader: The Heroes and The Market are neutral.")
			helps.punch(t, tokens[1], "brawler", "raider", "Fists may not be aimed at Raider: The Heroes and The Raiders are enemies.")
		})
	}
}

// VTT-1304 VTT-1305 VTT-1306
func TestAPlayersUseIsJudgedOnlyByWhetherItsTargetIsOfTheOwnTeam(t *testing.T) {
	const (
		atOwn   = "Fists may not be aimed at your own team."
		outside = "Fists may not be aimed outside your own team."
	)
	harms := newAimTable(t, true, rules.Enemy)
	for _, target := range []string{"ally", "trader", "raider", "stray", "loner"} {
		harms.punch(t, harms.brawlerToken, "brawler", target, "")
	}
	harms.punch(t, harms.lonerToken, "loner", "brawler", "")
	harms.punch(t, harms.brawlerToken, "brawler", "mate", atOwn)
	harms.punch(t, harms.brawlerToken, "brawler", "brawler", atOwn)
	harms.punch(t, harms.lonerToken, "loner", "loner", atOwn)

	inward := newAimTable(t, true, rules.OwnTeam)
	inward.punch(t, inward.brawlerToken, "brawler", "brawler", "")
	inward.punch(t, inward.brawlerToken, "brawler", "mate", "")
	inward.punch(t, inward.lonerToken, "loner", "loner", "")
	for _, target := range []string{"ally", "trader", "raider", "stray"} {
		inward.punch(t, inward.brawlerToken, "brawler", target, outside)
	}
	inward.punch(t, inward.lonerToken, "loner", "brawler", outside)
}

// VTT-1300
func TestNoRolesUseIsJudgedByTeamUnderARulesetThatDoesNotSortAimByTeam(t *testing.T) {
	tb := newAimTable(t, false)
	for role, token := range map[string]string{"dm": tb.dmToken, "agent": tb.agentToken, "player": tb.brawlerToken} {
		t.Run(role, func(t *testing.T) {
			for _, target := range []string{"brawler", "mate", "ally", "trader", "raider", "stray"} {
				tb.punch(t, token, "brawler", target, "")
			}
		})
	}
	tb.punch(t, tb.dmToken, "loner", "brawler", "")
	tb.punch(t, tb.lonerToken, "loner", "brawler", "")
}

// VTT-1307
func TestAUseIsJudgedByTeamAfterSightAndAfterTheSheet(t *testing.T) {
	for _, aimAt := range [][]rules.Relation{{rules.Enemy}, {rules.OwnTeam}} {
		tb := newAimTable(t, true, aimAt...)
		tb.punch(t, tb.brawlerToken, "brawler", "lurker", rules.UnknownTarget("lurker").Error())
		tb.punch(t, tb.dmToken, "mate", "brawler", `gateway: use_ability: actor "mate" does not name ability "fists"`)
		tb.punch(t, tb.dmToken, "mate", "raider", `gateway: use_ability: actor "mate" does not name ability "fists"`)
	}
}

func servedAim(t *testing.T, url, token string) (string, map[string]string) {
	t.Helper()
	body := servedRuleset(t, url, token)
	byTeam, has := body["aimByTeam"]
	if !has {
		t.Fatal("/api/ruleset answers no aimByTeam")
	}
	var abilities []struct {
		ID    string          `json:"id"`
		AimAt json.RawMessage `json:"aimAt"`
	}
	if err := json.Unmarshal(body["abilities"], &abilities); err != nil {
		t.Fatal(err)
	}
	lists := map[string]string{}
	for _, a := range abilities {
		lists[a.ID] = string(a.AimAt)
	}
	return string(byTeam), lists
}

// VTT-1308
func TestTheRulesetRouteAnswersWhetherAimIsSortedByTeamAndEachAbilitysRelations(t *testing.T) {
	sorting := newAimTable(t, true, rules.OwnTeam, rules.Neutral, rules.Enemy)
	for role, token := range map[string]string{"dm": sorting.dmToken, "agent": sorting.agentToken} {
		byTeam, lists := servedAim(t, sorting.srv.URL, token)
		if byTeam != "true" {
			t.Errorf("%s: aimByTeam = %s, want true", role, byTeam)
		}
		for id, want := range map[string]string{
			"fists": `["own_team","neutral","enemy"]`, "sober-up": `["own_team","allied"]`,
			"chair-swing": `["own_team","allied","neutral","enemy"]`,
		} {
			if lists[id] != want {
				t.Errorf("%s: %s's aimAt = %s, want %s", role, id, lists[id], want)
			}
		}
	}
	if byTeam, lists := servedAim(t, sorting.srv.URL, sorting.brawlerToken); byTeam != "true" ||
		lists["fists"] != `["own_team","neutral","enemy"]` {
		t.Errorf("a player: aimByTeam = %s and fists' aimAt = %s, want true and the list", byTeam, lists["fists"])
	}

	plain := newAimTable(t, false)
	unserved := newRulesetFixture(t, false)
	for name, at := range map[string][2]string{
		"a ruleset without the rule": {plain.srv.URL, plain.dmToken},
		"a player's":                 {plain.srv.URL, plain.brawlerToken},
		"no ruleset":                 {unserved.srv.URL, unserved.dmToken},
	} {
		byTeam, lists := servedAim(t, at[0], at[1])
		if byTeam != "false" {
			t.Errorf("%s: aimByTeam = %s, want false", name, byTeam)
		}
		for id, list := range lists {
			if list != "" {
				t.Errorf("%s: %s's aimAt = %s, want the field left out", name, id, list)
			}
		}
		if name == "a ruleset without the rule" && len(lists) == 0 {
			t.Error("the DM is answered no ability to read a list of")
		}
	}
}
