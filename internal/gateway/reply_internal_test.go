package gateway

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// askingAbilities is each ability of the ruleset the tests here serve, by its
// id, as its steps. Each costs one whiskey.
var askingAbilities = map[string]string{
	"one": `{"roll": "1d6", "as": "kilo"},
		{"input": "one", "ask": "caster", "question": "What follows?", "as": "lima", "options": [
			{"label": "down", "name": "Down"}, {"label": "off", "name": "Off"},
			{"label": "never", "name": "Never", "if": {"value": "@caster.alfa", "is": "less_than", "against": "0"}}]},
		{"roll": "1d6", "as": "mike"},
		{"branch": "lima", "arms": {"never": [], "off": [], "down": [{"each": "target", "steps": [
			{"effect": "resource_change", "resource": "victor", "by": "0 - $kilo - $mike", "on": "target"}]}]}}`,
	"ofTarget": `{"each": "target", "steps": [
		{"input": "text", "ask": "target", "question": "What is said?", "as": "said"},
		{"effect": "resource_change", "resource": "victor", "by": "0 - 1", "on": "target"}]}`,
	"ruling": `{"input": "ruling", "ask": "dm", "question": "Is there cover?", "as": "lima", "options": [
			{"label": "cover", "name": "Yes"}, {"label": "open", "name": "No"}]}`,
	"several": `{"input": "several", "ask": "caster", "question": "What is bought?", "budget": "3", "options": [
			{"as": "push", "name": "Push", "cost": "1"}, {"as": "daze", "name": "Daze", "cost": "3"}]}`,
	"number": `{"input": "number", "ask": "caster", "question": "How much?", "at_least": "1", "at_most": "4", "as": "spent"},
		{"effect": "resource_change", "resource": "victor", "by": "$spent - 3", "on": "caster"}`,
	"laps": `{"input": "number", "ask": "caster", "question": "How many?", "at_least": "1", "at_most": "4", "as": "spent"},
		{"each": "count", "times": "$spent", "ceiling": 2, "steps": [
			{"effect": "resource_change", "resource": "victor", "by": "0 - 1", "on": "caster"}]}`,
	"target": `{"input": "target", "ask": "caster", "question": "Who is next?", "range": 2, "among": "others",
			"aim_at": ["enemy"], "as": "second"},
		{"each": "chosen", "from": "second", "steps": [
			{"effect": "resource_change", "resource": "victor", "by": "0 - 1", "on": "target"}]}`,
	"twice": `{"roll": "1d6", "as": "kilo"},
		{"input": "number", "ask": "caster", "question": "How much?", "at_least": "1", "at_most": "4", "as": "spent"},
		{"input": "ruling", "ask": "dm", "question": "Is there cover?", "as": "lima", "options": [
			{"label": "cover", "name": "Yes"}, {"label": "open", "name": "No"}]},
		{"effect": "resource_change", "resource": "victor", "by": "0 - $kilo - $spent", "on": "caster"}`,
}

func askingRuleset(t *testing.T, version string) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	prop := func(key, kind string) string {
		return fmt.Sprintf(`{"key": %q, "type": %q, "name": %q, "description": "The fixture's %s."}`, key, kind, key, key)
	}
	files := map[string]string{
		"guide.md": "# Asking\n",
		"ruleset.json": `{"id": "asking", "name": "Asking", "format_version": "7", "version": "` + version + `", "aim_by_team": true,
			"properties": [` + strings.Join([]string{prop("alfa", "number"), prop("victor", "resource"), prop("whiskey", "resource")}, ", ") + `],
			"places": [{"key": "november", "name": "November", "description": "The fixture's abilities.", "abilities": true}]}`,
	}
	for id, steps := range askingAbilities {
		files["abilities/"+id+".json"] = fmt.Sprintf(`{"id": %q, "name": %q, "usage": {"limited": {"resource": "whiskey", "cost": 1}},
			"aim_at": ["own_team", "allied", "neutral", "enemy"], "targeting": {"range": 2, "max_targets": 2}, "procedure": [%s]}`, id, id, steps)
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// scriptedRoller hands out faces in turn, and fails the test when they run out.
type scriptedRoller struct {
	t     *testing.T
	faces []int
}

func (r *scriptedRoller) Roll(n, _ int) ([]int, int) {
	if len(r.faces) < n {
		r.t.Fatalf("%d dice rolled, %d left", n, len(r.faces))
	}
	out, total := r.faces[:n:n], 0
	r.faces = r.faces[n:]
	for _, f := range out {
		total += f
	}
	return out, total
}

// askingTable is ada, played by first, beside crow, an enemy, and bram, played
// by second and on ada's team. Dove, an enemy, and eli, of ada's team, stand
// in reach too, gull, an enemy, behind a wall in reach, and fox in another scene.
type askingTable struct {
	t                         *testing.T
	s                         *Server
	dice                      *scriptedRoller
	dm, agent, first, second  *identity.Participant
	spectator                 *identity.Participant
	whiskeyBefore, adasVictor int32
}

func newAskingTable(t *testing.T, faces ...int) *askingTable {
	t.Helper()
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
	seat := func(name string, role identity.Role) *identity.Participant {
		_, id, err := ids.CreateInvite(name, role)
		if err != nil {
			t.Fatal(err)
		}
		return &identity.Participant{ID: id, Name: name, Role: role}
	}
	tb := &askingTable{t: t, dice: &scriptedRoller{t: t, faces: faces}, whiskeyBefore: 5, adasVictor: 9,
		dm: seat("DM", identity.RoleDM), agent: seat("Agent", identity.RoleAgent),
		first: seat("First", identity.RoleSpectator), second: seat("Second", identity.RoleSpectator),
		spectator: seat("Third", identity.RoleSpectator)}
	n := 0
	add := func(env *vttv1.Envelope) {
		n++
		env.EventId = fmt.Sprintf("seed-%d", n)
		if _, err := c.Append(env); err != nil {
			t.Fatal(err)
		}
	}
	add(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "red", Name: "Red"}}})
	add(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{TeamId: "blue", Name: "Blue",
		Stances: []*vttv1.TeamStance{{TeamId: "red", Stance: vttv1.Stance_STANCE_ENEMY}}}}})
	walls := map[string]*vttv1.TileRef{}
	for y := range 8 {
		walls[fmt.Sprintf("2,%d", y)] = &vttv1.TileRef{Kind: "wall"}
	}
	for _, id := range []string{"room", "cellar"} {
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: id, Name: id, GridWidth: 8, GridHeight: 8, Tiles: walls}}})
	}
	for _, a := range []struct {
		id, team, scene string
		x, y            int32
	}{
		{"ada", "red", "room", 3, 3}, {"bram", "red", "room", 4, 3}, {"crow", "blue", "room", 3, 4},
		{"dove", "blue", "room", 4, 4}, {"eli", "red", "room", 5, 5}, {"fox", "blue", "cellar", 3, 3},
		{"gull", "blue", "room", 1, 3},
	} {
		refs := map[string]*vttv1.Reference{}
		for id := range askingAbilities {
			refs[id] = &vttv1.Reference{EntryId: id, Place: "november"}
		}
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
			ActorId: a.id, Name: strings.ToUpper(a.id), TeamId: a.team, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, References: refs,
			Attributes: map[string]int32{"alfa": 1},
			Resources:  map[string]*vttv1.Resource{"victor": {Current: tb.adasVictor, Max: 10}, "whiskey": {Current: tb.whiskeyBefore}}}}}})
		add(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-" + a.id, SceneId: a.scene, ActorId: a.id, Position: &vttv1.GridPosition{X: a.x, Y: a.y}}}})
	}
	tb.s = New(c, ids).WithRuleset(askingRuleset(t, "1"))
	tb.s.roller = tb.dice
	tb.ok(tb.dm, tb.grant("ada", tb.first))
	tb.ok(tb.dm, tb.grant("bram", tb.second))
	return tb
}

func (tb *askingTable) grant(actorID string, to *identity.Participant) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{GrantActorControl: &vttv1.GrantActorControl{
		ActorId: actorID, ParticipantId: to.ID, Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER}}}
}

func (tb *askingTable) send(p *identity.Participant, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	return tb.s.handleCommand(p, cmd, &seat{p: p})
}

func (tb *askingTable) state() *engine.State { return tb.s.campaign.State() }

func (tb *askingTable) log(after int64) []*vttv1.Envelope {
	tb.t.Helper()
	events, unsubscribe, head, err := tb.s.campaign.Subscribe(after, 1<<12)
	if err != nil {
		tb.t.Fatal(err)
	}
	defer unsubscribe()
	var out []*vttv1.Envelope
	for after < head {
		env := <-events
		out, after = append(out, env), env.GetSequence()
	}
	return out
}

// ok sends cmd, which must go through, and answers what it appended.
func (tb *askingTable) ok(p *identity.Participant, cmd *vttv1.ClientCommand) []*vttv1.Envelope {
	tb.t.Helper()
	head := tb.head()
	if r := tb.send(p, cmd); !r.GetOk() {
		tb.t.Fatalf("%s: %T is refused: %s", p.Name, cmd.GetCommand(), r.GetError())
	}
	return tb.log(head)
}

func (tb *askingTable) head() int64 {
	tb.t.Helper()
	log := tb.log(0)
	return log[len(log)-1].GetSequence()
}

// refuses sends cmd, which must be refused in the words want, append nothing
// and leave the open question as it is.
func (tb *askingTable) refuses(p *identity.Participant, cmd *vttv1.ClientCommand, want string) {
	tb.t.Helper()
	head, waiting := tb.head(), tb.state().Waiting
	r := tb.send(p, cmd)
	if r.GetOk() || r.GetError() != want {
		tb.t.Errorf("%s: %v answered ok=%v %q, want %q", p.Name, cmd, r.GetOk(), r.GetError(), want)
	}
	if after := tb.head(); after != head {
		tb.t.Errorf("%s: a refused %T appended %v", p.Name, cmd.GetCommand(), tb.log(head))
	}
	if !proto.Equal(tb.state().Waiting, waiting) {
		tb.t.Errorf("%s: a refused %T moved the question to %v", p.Name, cmd.GetCommand(), tb.state().Waiting)
	}
}

func askUse(actorID, abilityID string, targets ...string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
		ActorId: actorID, AbilityId: abilityID, TargetIds: targets}}}
}

func replyCmd(useID string, g *vttv1.Given) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ReplyToQuestion{ReplyToQuestion: &vttv1.ReplyToQuestion{UseId: useID, Given: g}}}
}

func breakOffCmd(useID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_BreakOffUse{BreakOffUse: &vttv1.BreakOffUse{UseId: useID}}}
}

// reply is a reply to the question now open.
func (tb *askingTable) reply(g *vttv1.Given) *vttv1.ClientCommand {
	tb.t.Helper()
	w := tb.state().Waiting
	if w == nil {
		tb.t.Fatal("no question is open")
	}
	g.Ordinal = w.GetQuestion().GetOrdinal()
	return replyCmd(w.GetUseId(), g)
}

func givenOption(label string) *vttv1.Given  { return &vttv1.Given{Option: &label} }
func givenNumber(n int32) *vttv1.Given       { return &vttv1.Given{Number: &n} }
func givenTarget(id string) *vttv1.Given     { return &vttv1.Given{TargetId: &id} }
func givenText(text string) *vttv1.Given     { return &vttv1.Given{Text: &text} }
func givenOptions(as ...string) *vttv1.Given { return &vttv1.Given{Options: as} }

func (tb *askingTable) has(actorID, resource string, want int32) {
	tb.t.Helper()
	if got := tb.state().Actors[actorID].GetResources()[resource].GetCurrent(); got != want {
		tb.t.Errorf("%s's %s = %d, want %d", actorID, resource, got, want)
	}
}

// kinds is the payload field of each entry, in the contract's own names.
func kinds(envs []*vttv1.Envelope) string {
	var out []string
	for _, env := range envs {
		m := env.ProtoReflect()
		out = append(out, string(m.WhichOneof(m.Descriptor().Oneofs().ByName("payload")).Name()))
	}
	return strings.Join(out, " ")
}

// VTT-1441 VTT-1442 VTT-1443
func TestAReplyCarriesTheUseToItsEnd(t *testing.T) {
	tb := newAskingTable(t, 4, 2)
	asked := tb.ok(tb.first, askUse("ada", "one", "crow"))
	if got := kinds(asked); got != "ruleset_named use_asked" {
		t.Fatalf("the use appends %s", got)
	}
	ua := asked[1].GetUseAsked()
	if ua.GetUseId() == "" || ua.GetUseId() == asked[1].GetEventId() || len(ua.GetSoFar().GetRolls()) != 1 ||
		ua.GetSoFar().GetRolls()[0].GetTotal() != 4 || len(ua.GetQuestion().GetOptions()) != 2 {
		t.Errorf("asked = %v", ua)
	}
	tb.has("crow", "victor", tb.adasVictor)
	tb.has("ada", "whiskey", tb.whiskeyBefore)

	ended := tb.ok(tb.first, tb.reply(givenOption("down")))
	if got := kinds(ended); got != "use_replied ability_used resource_changed resource_changed" {
		t.Fatalf("the reply appends %s", got)
	}
	used := ended[1].GetAbilityUsed()
	if used.GetUseId() != ua.GetUseId() || len(used.GetRolls()) != 2 || used.GetRolls()[0].GetTotal() != 4 || used.GetRolls()[1].GetTotal() != 2 {
		t.Errorf("used = %v", used)
	}
	seen := map[string]bool{}
	for _, env := range ended {
		if env.GetParticipantId() != tb.first.ID || env.GetActorRole() != "player" || env.GetOccurredAt() == nil || env.GetEventId() == "" || seen[env.GetEventId()] {
			t.Errorf("the entry is stamped %v", env)
		}
		seen[env.GetEventId()] = true
	}
	if tb.state().Waiting != nil {
		t.Errorf("after the last reply %v waits", tb.state().Waiting)
	}
	tb.has("crow", "victor", tb.adasVictor-6)
	tb.has("ada", "whiskey", tb.whiskeyBefore-1)
}

// VTT-1443
func TestDiceRolledBeforeAQuestionStand(t *testing.T) {
	tb := newAskingTable(t, 3)
	tb.ok(tb.first, askUse("ada", "twice", "crow"))
	further := tb.ok(tb.first, tb.reply(givenNumber(2)))
	if got := kinds(further); got != "use_replied use_asked" {
		t.Fatalf("the first reply appends %s", got)
	}
	if ua := further[1].GetUseAsked(); ua.GetSoFar().GetRolls()[0].GetTotal() != 3 || len(ua.GetGiven()) != 1 || ua.GetQuestion().GetOrdinal() != 2 {
		t.Errorf("asked further = %v", ua)
	}
	tb.has("ada", "victor", tb.adasVictor)
	tb.ok(tb.dm, tb.reply(givenOption("cover")))
	tb.has("ada", "victor", tb.adasVictor-5)
}

// VTT-1444
func TestAReplyOutsideTheQuestionIsRefused(t *testing.T) {
	long := strings.Repeat("a", 8193)
	for _, c := range []struct {
		ability string
		given   *vttv1.Given
		want    string
	}{
		{"one", givenOption("never"), "That is not one of the choices."},
		{"one", givenOption("sideways"), "That is not one of the choices."},
		{"one", givenNumber(1), "This question asks for one of its choices."},
		{"several", givenOptions("push", "push"), "A choice can be made once."},
		{"several", givenOptions("push", "daze"), "That costs more than there is to spend."},
		{"number", givenNumber(0), "Choose a number from 1 to 4."},
		{"number", givenNumber(5), "Choose a number from 1 to 4."},
		{"target", givenTarget("crow"), "That target cannot be chosen."},
		{"target", givenTarget("fox"), rules.UnknownTarget("fox").Error()},
		{"target", givenTarget("gull"), rules.UnknownTarget("gull").Error()},
		{"target", givenTarget("nobody"), rules.UnknownTarget("nobody").Error()},
		{"ofTarget", givenText(" "), "Write something."},
		{"ofTarget", givenText(long), "That text is too long."},
	} {
		t.Run(c.ability+" "+c.want, func(t *testing.T) {
			tb := newAskingTable(t, 1, 1)
			tb.ok(tb.first, askUse("ada", c.ability, "crow"))
			p := tb.first
			if c.ability == "ofTarget" {
				p = tb.dm
			}
			tb.refuses(p, tb.reply(c.given), c.want)
		})
	}
}

// VTT-1444
func TestAStepAfterTheReplyLeavesTheQuestionOpen(t *testing.T) {
	tb := newAskingTable(t)
	tb.ok(tb.first, askUse("ada", "laps", "crow"))
	waiting := tb.state().Waiting
	if r := tb.send(tb.first, tb.reply(givenNumber(4))); r.GetOk() || !strings.Contains(r.GetError(), "ceiling") {
		t.Errorf("a reply over the ceiling is answered ok=%v %q", r.GetOk(), r.GetError())
	}
	if !proto.Equal(waiting, tb.state().Waiting) {
		t.Errorf("the question is now %v", tb.state().Waiting)
	}
	tb.ok(tb.first, tb.reply(givenNumber(2)))
	tb.has("ada", "victor", tb.adasVictor-2)
}

// VTT-1444 VTT-1448 VTT-1470
func TestAChosenTargetsTeamIsToldByWhoReplies(t *testing.T) {
	tb := newAskingTable(t)
	tb.ok(tb.first, askUse("ada", "target", "crow"))
	offered := tb.state().Waiting.GetQuestion().GetTargetIds()
	if !slices.Equal(offered, []string{"dove"}) {
		t.Errorf("offered %v, want dove alone", offered)
	}
	r := tb.send(tb.first, tb.reply(givenTarget("bram")))
	if r.GetOk() || strings.Contains(r.GetError(), "BRAM") || strings.Contains(r.GetError(), "Red") {
		t.Errorf("a player's reply at their own team is answered ok=%v %q", r.GetOk(), r.GetError())
	}
	r = tb.send(tb.dm, tb.reply(givenTarget("bram")))
	if r.GetOk() || !strings.Contains(r.GetError(), "BRAM") {
		t.Errorf("the DM's reply at ada's own team is answered ok=%v %q", r.GetOk(), r.GetError())
	}
	ended := tb.ok(tb.first, tb.reply(givenTarget("dove")))
	if got := ended[1].GetAbilityUsed().GetChosenTargetIds(); !slices.Equal(got, []string{"dove"}) {
		t.Errorf("chosen %v", got)
	}
	tb.has("dove", "victor", tb.adasVictor-1)
	tb.has("crow", "victor", tb.adasVictor)
}

// heldWhileWaiting is every command that changes the board or a sheet.
var heldWhileWaiting = []string{
	"move_token", "add_actor", "place_token", "describe_token", "remove_token", "remove_actor", "use_ability",
	"remove_condition", "add_reference", "change_reference", "remove_reference", "load_adventure", "load_map",
	"add_team", "set_stance", "set_actor_team", "open_door", "close_door",
}

// VTT-1447 VTT-1479 VTT-1480
func TestTheTableWaitsForTheReply(t *testing.T) {
	tb := newAskingTable(t, 1)
	tb.ok(tb.first, askUse("ada", "one", "crow"))
	fields := (&vttv1.ClientCommand{}).ProtoReflect().Descriptor().Oneofs().ByName("command").Fields()
	for name := range commandRoles {
		carried, placed := whileWaiting[name]
		if !placed || carried == slices.Contains(heldWhileWaiting, name) {
			t.Errorf("%s: placed=%v carried out=%v", name, placed, carried)
		}
		cmd := &vttv1.ClientCommand{}
		m := cmd.ProtoReflect()
		fd := fields.ByName(protoreflect.Name(name))
		m.Set(fd, m.NewField(fd))
		for _, p := range []*identity.Participant{tb.dm, tb.agent} {
			if got := tb.send(p, cmd).GetError() == engine.ErrWaiting.Error(); got == carried {
				t.Errorf("%s of the %s: answered with the waiting sentence=%v", name, p.Name, got)
			}
		}
	}
	if len(whileWaiting) != len(commandRoles) {
		t.Errorf("whileWaiting places %d commands of %d", len(whileWaiting), len(commandRoles))
	}
	tb.refuses(tb.second, &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{MoveToken: &vttv1.MoveTokenRequest{
		TokenId: "tok-bram", To: &vttv1.GridPosition{X: 5, Y: 3}}}}, engine.ErrWaiting.Error())
	if r := tb.send(tb.spectator, askUse("ada", "one", "crow")); r.GetOk() || r.GetError() == engine.ErrWaiting.Error() {
		t.Errorf("a spectator's use is answered ok=%v %q, want the refusal of their role", r.GetOk(), r.GetError())
	}
	if tb.state().Waiting == nil {
		t.Error("the question is gone")
	}
}

// VTT-1447
func TestNoChangeSlipsInBesideAnOpenQuestion(t *testing.T) {
	tb := newAskingTable(t, 1, 1)
	before := tb.state()
	tb.ok(tb.first, askUse("ada", "one", "crow"))
	head := tb.head()
	for name, cmd := range map[string]*vttv1.ClientCommand{
		"a use that asks": askUse("bram", "one", "crow"),
		"a use that ends": askUse("bram", "target", "crow"),
		"a reference": {Command: &vttv1.ClientCommand_RemoveReference{RemoveReference: &vttv1.RemoveReference{
			ActorId: "bram", ReferenceId: "one"}}},
	} {
		r, dispatched := tb.s.handleUse("r", cmd, before, tb.dm)
		if !dispatched {
			r, dispatched = tb.s.handleSheetChange("r", cmd, before, tb.dm)
		}
		if !dispatched || r.GetOk() || r.GetError() != engine.ErrWaiting.Error() {
			t.Errorf("%s judged before the question: dispatched=%v ok=%v %q", name, dispatched, r.GetOk(), r.GetError())
		}
	}
	if tb.head() != head {
		t.Errorf("appended beside the question: %v", tb.log(head))
	}
}

// VTT-1448 VTT-1449
func TestTheQuestionFollowsTheCharacter(t *testing.T) {
	const none = "There is no question for you to reply to."
	t.Run("another player, and the one it is asked of", func(t *testing.T) {
		tb := newAskingTable(t)
		tb.refuses(tb.first, replyCmd("none", givenNumber(1)), none)
		tb.refuses(tb.dm, replyCmd("none", givenNumber(1)), none)
		tb.ok(tb.dm, askUse("crow", "ofTarget", "bram"))
		tb.refuses(tb.first, tb.reply(givenText("No!")), none)
		if r := tb.send(tb.spectator, tb.reply(givenText("No!"))); r.GetOk() || r.GetError() == none {
			t.Errorf("a spectator's reply is answered ok=%v %q, want the refusal of their role", r.GetOk(), r.GetError())
		}
		tb.ok(tb.second, tb.reply(givenText("No!")))
	})
	t.Run("the new player after a grant", func(t *testing.T) {
		tb := newAskingTable(t)
		tb.ok(tb.first, askUse("ada", "number", "crow"))
		waiting := tb.state().Waiting
		tb.ok(tb.dm, tb.grant("ada", tb.second))
		tb.ok(tb.dm, &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RevokeActorControl{RevokeActorControl: &vttv1.RevokeActorControl{
			ActorId: "ada", ParticipantId: tb.first.ID}}})
		tb.ok(tb.dm, tb.grant("eli", tb.first))
		if !proto.Equal(waiting, tb.state().Waiting) {
			t.Errorf("the question is now %v", tb.state().Waiting)
		}
		tb.refuses(tb.first, tb.reply(givenNumber(3)), none)
		tb.ok(tb.second, tb.reply(givenNumber(3)))
	})
	t.Run("a question of the DM", func(t *testing.T) {
		for _, name := range []string{"DM", "Agent"} {
			tb := newAskingTable(t)
			tb.ok(tb.first, askUse("ada", "ruling", "crow"))
			tb.refuses(tb.first, tb.reply(givenOption("cover")), none)
			p := map[string]*identity.Participant{"DM": tb.dm, "Agent": tb.agent}[name]
			tb.ok(p, tb.reply(givenOption("cover")))
		}
	})
	t.Run("a question already replied to", func(t *testing.T) {
		tb := newAskingTable(t, 1)
		tb.ok(tb.first, askUse("ada", "twice", "crow"))
		before, late := tb.state(), tb.reply(givenNumber(1))
		tb.ok(tb.first, late)
		tb.refuses(tb.dm, late, none)
		if r, _ := tb.s.handleUse("r", late, before, tb.dm); r.GetOk() || r.GetError() != none {
			t.Errorf("a reply judged before another landed is answered ok=%v %q", r.GetOk(), r.GetError())
		}
		other := proto.Clone(tb.state().Waiting).(*vttv1.UseAsked)
		tb.refuses(tb.dm, replyCmd("another", &vttv1.Given{Ordinal: other.GetQuestion().GetOrdinal()}), none)
	})
}

// VTT-1450 VTT-1451
func TestTheDMBreaksOffAWaitingUse(t *testing.T) {
	const none = "That ability is not waiting."
	for _, name := range []string{"DM", "Agent"} {
		tb := newAskingTable(t, 6)
		p := map[string]*identity.Participant{"DM": tb.dm, "Agent": tb.agent}[name]
		tb.refuses(p, breakOffCmd("none"), none)
		tb.ok(tb.first, askUse("ada", "one", "crow"))
		useID, before := tb.state().Waiting.GetUseId(), tb.state()
		for _, other := range []*identity.Participant{tb.first, tb.second, tb.spectator} {
			if r := tb.send(other, breakOffCmd(useID)); r.GetOk() || tb.state().Waiting == nil {
				t.Errorf("%s breaks the use off", other.Name)
			}
		}
		tb.refuses(p, breakOffCmd("another"), none)
		ended := tb.ok(p, breakOffCmd(useID))
		if got := kinds(ended); got != "use_broken_off" || ended[0].GetUseBrokenOff().GetUseId() != useID || ended[0].GetParticipantId() != p.ID {
			t.Errorf("breaking off appends %v", ended)
		}
		if r, _ := tb.s.handleUse("r", breakOffCmd(useID), before, p); r.GetOk() || r.GetError() != none {
			t.Errorf("a second breaking off is answered ok=%v %q", r.GetOk(), r.GetError())
		}
		tb.has("ada", "whiskey", tb.whiskeyBefore)
		tb.has("crow", "victor", tb.adasVictor)
		tb.ok(tb.second, askUse("bram", "number", "crow"))
	}
}

// VTT-1452
func TestAReplyUnderAnotherRulesetIsRefused(t *testing.T) {
	tb := newAskingTable(t, 1, 1)
	tb.ok(tb.first, askUse("ada", "one", "crow"))
	reply := tb.reply(givenOption("down"))
	served := tb.s.ruleset
	tb.s.ruleset = askingRuleset(t, "2")
	tb.refuses(tb.first, reply, "The ruleset has changed since this ability was used. The DM can break it off.")
	tb.s.ruleset = nil
	tb.refuses(tb.first, reply, errNoRulesetLoaded)
	tb.s.ruleset = served
	tb.ok(tb.first, reply)
}
