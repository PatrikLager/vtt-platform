package gateway_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaAimScene = "taproom"

var qaAimMoves = []string{"fists", "sober-up", "splash-of-water"}

// qaAimRuleset writes a tavern-brawl copy, every reach 10, sorted or not.
func qaAimRuleset(t *testing.T, sorted bool) *rules.Ruleset {
	t.Helper()
	src := filepath.Join("..", "..", "rulesets", "tavern-brawl")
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
	lists := map[string][]string{
		"fists":           {"enemy"},
		"sober-up":        {"own_team"},
		"chair-swing":     {"own_team", "allied"},
		"splash-of-water": {"own_team", "allied", "neutral", "enemy"},
	}
	qaAimRewrite(t, filepath.Join(dst, "ruleset.json"), func(doc map[string]any) {
		if sorted {
			doc["aim_by_team"] = true
		} else {
			delete(doc, "aim_by_team")
		}
	})
	for id, list := range lists {
		path := filepath.Join(dst, "abilities", id+".json")
		qaAimRewrite(t, path, func(doc map[string]any) {
			if sorted {
				doc["aim_at"] = list
			} else {
				delete(doc, "aim_at")
			}
			for _, step := range doc["compose"].([]any) {
				step := step.(map[string]any)
				if step["atom"] == "brawl-reach" {
					step["bind"] = map[string]any{"reach": 10}
				}
			}
		})
	}
	rs, err := rules.Load(dst)
	if err != nil {
		t.Fatalf("load ruleset copy: %v", err)
	}
	if rs.AimByTeam != sorted {
		t.Fatalf("AimByTeam = %v, want %v", rs.AimByTeam, sorted)
	}
	return rs
}

func qaAimRewrite(t *testing.T, path string, edit func(doc map[string]any)) {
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
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

type qaAimTable struct {
	t      *testing.T
	camp   *campaign.Campaign
	url    string
	tokens map[string]string
	conns  map[string]*qaAimConn
	// loner is whether the log took an actor on no team.
	loner bool
}

func qaAimCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// qaAimConn is one websocket whose results a reader goroutine hands over.
type qaAimConn struct {
	ws      *websocket.Conn
	results chan *vttv1.CommandResult
	next    int
}

func qaAimDial(t *testing.T, wsURL, token string) *qaAimConn {
	t.Helper()
	ws, resp, err := websocket.Dial(qaAimCtx(t), wsURL+"?token="+token, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	ws.SetReadLimit(1 << 20)
	c := &qaAimConn{ws: ws, results: make(chan *vttv1.CommandResult, 16)}
	go func() {
		defer close(c.results)
		for {
			_, raw, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			frame := &vttv1.ServerFrame{}
			opts := protojson.UnmarshalOptions{DiscardUnknown: true}
			if err := opts.Unmarshal(raw, frame); err != nil {
				return
			}
			if res := frame.GetResult(); res != nil {
				c.results <- res
			}
		}
	}()
	return c
}

func (c *qaAimConn) close() {
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
}

// send answers the result of cmd as the participant named who.
func (tb *qaAimTable) send(
	who string, cmd *vttv1.ClientCommand,
) *vttv1.CommandResult {
	tb.t.Helper()
	c := tb.conns[who]
	c.next++
	cmd.RequestId = fmt.Sprintf("%s-%d", who, c.next)
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		tb.t.Fatalf("%s: encode: %v", who, err)
	}
	ctx := qaAimCtx(tb.t)
	if err := c.ws.Write(ctx, websocket.MessageText, raw); err != nil {
		tb.t.Fatalf("%s: write: %v", who, err)
	}
	for {
		select {
		case res, open := <-c.results:
			if !open {
				tb.t.Fatalf("%s: the connection ended before a result", who)
			}
			if res.GetRequestId() == cmd.RequestId {
				return res
			}
		case <-ctx.Done():
			tb.t.Fatalf("%s: no result for %s", who, cmd.RequestId)
		}
	}
}

func (tb *qaAimTable) must(who string, cmd *vttv1.ClientCommand) {
	tb.t.Helper()
	if res := tb.send(who, cmd); !res.GetOk() {
		tb.t.Fatalf("%s: setup command refused: %s", who, res.GetError())
	}
}

func (tb *qaAimTable) head() int64 {
	tb.t.Helper()
	_, stop, head, err := tb.camp.Subscribe(0, 4096)
	if err != nil {
		tb.t.Fatalf("subscribe: %v", err)
	}
	stop()
	return head
}

func qaAimUse(acting, ability, target string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{
		UseAbility: &vttv1.UseAbility{
			ActorId: acting, AbilityId: ability, TargetIds: []string{target},
			ReferenceId: "",
		},
	}}
}

// refused asserts the whole refusal and that the log's head did not move.
func (tb *qaAimTable) refused(who, acting, ability, target, want string) {
	tb.t.Helper()
	before := tb.head()
	res := tb.send(who, qaAimUse(acting, ability, target))
	if res.GetOk() {
		tb.t.Errorf("%s: %s by %s at %s passed, want %q",
			who, ability, acting, target, want)
	} else if res.GetError() != want {
		tb.t.Errorf("%s: %s by %s at %s:\n got %q\nwant %q",
			who, ability, acting, target, res.GetError(), want)
	}
	if after := tb.head(); after != before {
		tb.t.Errorf("%s: %s by %s at %s moved the head from %d to %d",
			who, ability, acting, target, before, after)
	}
}

// passes asserts the use is accepted and appends.
func (tb *qaAimTable) passes(who, acting, ability, target string) {
	tb.t.Helper()
	before := tb.head()
	res := tb.send(who, qaAimUse(acting, ability, target))
	if !res.GetOk() {
		tb.t.Errorf("%s: %s by %s at %s refused: %q",
			who, ability, acting, target, res.GetError())
		return
	}
	if after := tb.head(); after <= before {
		tb.t.Errorf("%s: %s by %s at %s passed and appended nothing",
			who, ability, acting, target)
	}
}

func qaAimSheet(id, name, team string, kind vttv1.ActorKind) *vttv1.ClientCommand {
	refs := map[string]*vttv1.Reference{}
	for _, m := range qaAimMoves {
		refs[m] = &vttv1.Reference{EntryId: m, Place: "moves"}
	}
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
		AddActor: &vttv1.AddActor{Actor: &vttv1.Actor{
			ActorId: id, Name: name, TeamId: team, Kind: kind,
			Attributes: map[string]int32{"brawn": 2, "grit": 1, "footing": 10},
			Resources: map[string]*vttv1.Resource{
				"drink": {Current: 0, Max: 4},
			},
			References: refs,
		}},
	}}
}

func qaAimTeam(
	id, name string, stances map[string]vttv1.Stance,
) *vttv1.ClientCommand {
	var list []*vttv1.TeamStance
	for _, other := range []string{"crew", "rivals", "locals"} {
		if s, ok := stances[other]; ok {
			list = append(list, &vttv1.TeamStance{TeamId: other, Stance: s})
		}
	}
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{
		AddTeam: &vttv1.AddTeam{TeamId: id, Name: name, Stances: list},
	}}
}

func qaAimPlace(actor string, x, y int32) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{
		PlaceToken: &vttv1.PlaceToken{
			TokenId: "t-" + actor, SceneId: qaAimScene, ActorId: actor,
			Position: &vttv1.GridPosition{X: x, Y: y}, Name: actor,
		},
	}}
}

// qaAimOpen seats a DM, an agent and a player holding hero at one table: hero
// and mate on the crew, foe and hidden on the rivals, local on the locals,
// hidden behind a wall hero does not see past.
func qaAimOpen(t *testing.T, rs *rules.Ruleset) *qaAimTable {
	t.Helper()
	dir := t.TempDir()
	camp, err := campaign.Open(dir)
	if err != nil {
		t.Fatalf("open campaign: %v", err)
	}
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatalf("open identity: %v", err)
	}
	tb := &qaAimTable{
		t: t, camp: camp,
		tokens: map[string]string{}, conns: map[string]*qaAimConn{},
	}
	pids := map[string]string{}
	for name, role := range map[string]identity.Role{
		"dm": identity.RoleDM, "agent": identity.RoleAgent,
		"player": identity.RoleSpectator,
	} {
		tok, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatalf("invite %s: %v", name, err)
		}
		tb.tokens[name], pids[name] = tok, id
	}

	tiles := map[string]*vttv1.TileRef{}
	for x := 0; x < 7; x++ {
		for y := 0; y < 3; y++ {
			kind := "floor"
			if x == 4 {
				kind = "wall"
			}
			tiles[fmt.Sprintf("%d,%d", x, y)] = &vttv1.TileRef{Kind: kind}
		}
	}
	_, err = camp.Append(&vttv1.Envelope{
		EventId: "qa-aim-scene", OccurredAt: timestamppb.Now(),
		ActorRole: "dm", ParticipantId: pids["dm"],
		Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: qaAimScene, Name: "Taproom",
			GridWidth: 7, GridHeight: 3, Tiles: tiles,
		}},
	})
	if err != nil {
		t.Fatalf("append scene: %v", err)
	}

	loner := qaAimSheet("loner", "Loner", "",
		vttv1.ActorKind_ACTOR_KIND_NON_PARTY)
	_, err = camp.Append(&vttv1.Envelope{
		EventId: "qa-aim-loner", OccurredAt: timestamppb.Now(),
		ActorRole: "dm", ParticipantId: pids["dm"],
		Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: loner.GetAddActor().GetActor(),
		}},
	})
	// add_actor refuses an actor on no team; the log takes one.
	tb.loner = err == nil
	if err != nil {
		t.Logf("no actor on no team at this table: %v", err)
	}

	srv := httptest.NewServer(gateway.New(camp, ids).WithRuleset(rs).Handler())
	tb.url = srv.URL
	t.Cleanup(func() {
		for _, c := range tb.conns {
			c.close()
		}
		srv.Close()
		_ = ids.Close()
		_ = camp.Close()
	})
	ws := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	dial := func(name string) {
		tb.conns[name] = qaAimDial(t, ws, tb.tokens[name])
	}
	dial("dm")

	enemy, neutral := vttv1.Stance_STANCE_ENEMY, vttv1.Stance_STANCE_NEUTRAL
	tb.must("dm", qaAimTeam("crew", "The Crew", nil))
	tb.must("dm", qaAimTeam("rivals", "The Rivals",
		map[string]vttv1.Stance{"crew": enemy}))
	tb.must("dm", qaAimTeam("locals", "The Locals",
		map[string]vttv1.Stance{"crew": neutral, "rivals": neutral}))

	party, other := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	tb.must("dm", qaAimSheet("hero", "Hero", "crew", party))
	tb.must("dm", qaAimSheet("mate", "Mate", "crew", party))
	tb.must("dm", qaAimSheet("foe", "Foe", "rivals", other))
	tb.must("dm", qaAimSheet("local", "Local", "locals", other))
	tb.must("dm", qaAimSheet("hidden", "Hidden", "rivals", other))
	tb.must("dm", qaAimPlace("hero", 0, 1))
	tb.must("dm", qaAimPlace("mate", 1, 1))
	tb.must("dm", qaAimPlace("foe", 1, 0))
	tb.must("dm", qaAimPlace("local", 0, 0))
	tb.must("dm", qaAimPlace("hidden", 6, 1))
	if tb.loner {
		tb.must("dm", qaAimPlace("loner", 1, 2))
	}
	tb.must("dm", &vttv1.ClientCommand{
		Command: &vttv1.ClientCommand_GrantActorControl{
			GrantActorControl: &vttv1.GrantActorControl{
				ActorId: "hero", ParticipantId: pids["player"], Kind: party,
			},
		},
	})
	dial("agent")
	dial("player")
	return tb
}

func (tb *qaAimTable) ruleset() map[string]any {
	tb.t.Helper()
	req, err := http.NewRequest(http.MethodGet, tb.url+"/api/ruleset", nil)
	if err != nil {
		tb.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tb.tokens["dm"])
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.t.Fatalf("get ruleset: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		tb.t.Fatalf("get ruleset: status %d", resp.StatusCode)
	}
	doc := map[string]any{}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		tb.t.Fatalf("decode ruleset: %v", err)
	}
	return doc
}

const (
	qaAimFists  = "Fists may not be aimed at "
	qaAimSober  = "Sober Up may not be aimed at "
	qaAimSplash = "Splash of Water may not be aimed at "
)

// item 4
func TestQAAimDMAndAgentAreJudgedInFull(t *testing.T) {
	tb := qaAimOpen(t, qaAimRuleset(t, true))
	for _, who := range []string{"dm", "agent"} {
		tb.passes(who, "hero", "fists", "foe")
		tb.passes(who, "hero", "sober-up", "hero")
		tb.passes(who, "hero", "sober-up", "mate")
		tb.passes(who, "hero", "splash-of-water", "local")
		tb.passes(who, "foe", "fists", "hero")

		tb.refused(who, "hero", "fists", "hero",
			qaAimFists+"Hero, the one using it.")
		tb.refused(who, "hero", "fists", "mate",
			qaAimFists+"Mate: Hero and Mate are both on The Crew.")
		tb.refused(who, "hero", "fists", "local",
			qaAimFists+"Local: The Crew and The Locals are neutral.")
		tb.refused(who, "hero", "sober-up", "foe",
			qaAimSober+"Foe: The Crew and The Rivals are enemies.")
		tb.refused(who, "foe", "sober-up", "hero",
			qaAimSober+"Hero: The Rivals and The Crew are enemies.")
		if !tb.loner {
			continue
		}
		tb.refused(who, "hero", "fists", "loner",
			qaAimFists+"Loner: Loner is on no team.")
		tb.refused(who, "hero", "splash-of-water", "loner",
			qaAimSplash+"Loner: Loner is on no team.")
		tb.refused(who, "loner", "splash-of-water", "hero",
			qaAimSplash+"Hero: Loner is on no team.")
		tb.passes(who, "loner", "sober-up", "loner")
	}
	if !tb.loner {
		t.Error("no relation went unjudged: the log took no actor on no team")
	}
}

// item 5
func TestQAAimPlayerIsJudgedByOwnTeamOrNot(t *testing.T) {
	tb := qaAimOpen(t, qaAimRuleset(t, true))
	const own = " may not be aimed at your own team."
	const outside = " may not be aimed outside your own team."
	tb.refused("player", "hero", "fists", "hero", "Fists"+own)
	tb.refused("player", "hero", "fists", "mate", "Fists"+own)
	tb.refused("player", "hero", "sober-up", "foe", "Sober Up"+outside)
	tb.refused("player", "hero", "sober-up", "local", "Sober Up"+outside)

	tb.passes("player", "hero", "fists", "foe")
	tb.passes("player", "hero", "fists", "local")
	tb.passes("player", "hero", "sober-up", "hero")
	tb.passes("player", "hero", "sober-up", "mate")
	tb.passes("player", "hero", "splash-of-water", "mate")
	tb.passes("player", "hero", "splash-of-water", "foe")
	if !tb.loner {
		t.Error("a target on no team went unjudged: the log took no such actor")
		return
	}
	tb.passes("player", "hero", "fists", "loner")
	tb.passes("player", "hero", "splash-of-water", "loner")
	tb.refused("player", "hero", "sober-up", "loner", "Sober Up"+outside)
}

// item 6
func TestQAAimUnseenTargetNamesNoActor(t *testing.T) {
	want := rules.UnknownTarget("hidden").Error()
	for _, sorted := range []bool{true, false} {
		tb := qaAimOpen(t, qaAimRuleset(t, sorted))
		for _, ability := range qaAimMoves {
			tb.refused("player", "hero", ability, "hidden", want)
		}
		// hidden is an actor the table holds, and one within every reach.
		tb.passes("dm", "hero", "splash-of-water", "hidden")
		if !sorted {
			continue
		}
		tb.refused("player", "hero", "sober-up", "foe",
			"Sober Up may not be aimed outside your own team.")
		tb.refused("dm", "hero", "sober-up", "hidden",
			qaAimSober+"Hidden: The Crew and The Rivals are enemies.")
	}
}

// item 2
func TestQAAimUnsortedRulesetJudgesNoUse(t *testing.T) {
	tb := qaAimOpen(t, qaAimRuleset(t, false))
	targets := []string{"hero", "mate", "foe", "local"}
	if tb.loner {
		targets = append(targets, "loner")
	}
	for _, who := range []string{"dm", "agent", "player"} {
		for _, ability := range qaAimMoves {
			for _, target := range targets {
				tb.passes(who, "hero", ability, target)
			}
		}
	}
	if tb.loner {
		tb.passes("dm", "loner", "fists", "hero")
	}
}

func qaAimAbilities(t *testing.T, doc map[string]any) map[string]map[string]any {
	t.Helper()
	list, ok := doc["abilities"].([]any)
	if !ok || len(list) == 0 {
		t.Fatalf("the ruleset answer lists no abilities: %v", doc["abilities"])
	}
	out := map[string]map[string]any{}
	for _, raw := range list {
		a := raw.(map[string]any)
		out[a["id"].(string)] = a
	}
	return out
}

// item 7
func TestQAAimRulesetRouteTellsItsReader(t *testing.T) {
	sorted := qaAimOpen(t, qaAimRuleset(t, true)).ruleset()
	if got, ok := sorted["aimByTeam"].(bool); !ok || !got {
		t.Errorf("aimByTeam = %v, want true", sorted["aimByTeam"])
	}
	want := map[string]string{
		"fists":           "enemy",
		"sober-up":        "own_team",
		"chair-swing":     "own_team allied",
		"splash-of-water": "own_team allied neutral enemy",
	}
	abilities := qaAimAbilities(t, sorted)
	for id, list := range want {
		raw, _ := abilities[id]["aimAt"].([]any)
		var words []string
		for _, w := range raw {
			words = append(words, fmt.Sprint(w))
		}
		if got := strings.Join(words, " "); got != list {
			t.Errorf("%s: aimAt %q, want %q", id, got, list)
		}
	}

	plain := qaAimOpen(t, qaAimRuleset(t, false)).ruleset()
	if got, ok := plain["aimByTeam"].(bool); !ok || got {
		t.Errorf("aimByTeam = %v, want false", plain["aimByTeam"])
	}
	for id, a := range qaAimAbilities(t, plain) {
		if list, held := a["aimAt"]; held {
			t.Errorf("%s: an unsorted ruleset answers aimAt %v", id, list)
		}
	}
}
