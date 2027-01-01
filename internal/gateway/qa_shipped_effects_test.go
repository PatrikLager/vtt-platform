package gateway_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qaseShipped = "../../rulesets/dnd45e-minimal"
	qaseOther   = "../../rulesets/tavern-brawl"
	qaseDisarm  = "disarm"
	qaseDraw    = "draw-weapon"
	qaseBuffer  = "temp_hp"
	qaseSure    = 60
	qaseNever   = 400
)

// A wall at x=6 parts pc-bay from the others. npc-hard is never hit.
var qaseCast = []struct {
	id, who, team string
	kind          vttv1.ActorKind
	x, y, defense int32
	items         map[string][2]string
}{
	{"pc-ash", "ada", "crew", qareParty, 2, 2, 5, map[string][2]string{
		"zulu": {"longsword", "wielded"}, "echo": {"crossbow", "carried"}, "golf": {"chainmail", "carried"},
	}},
	{"pc-cor", "dex", "crew", qareParty, 3, 1, 5, map[string][2]string{
		"kilo": {"longsword", "wielded"}, "lima": {"crossbow", "wielded"}, "mike": {"chainmail", "worn"},
	}},
	{"pc-bay", "bo", "crew", qareParty, 10, 2, 5, nil},
	{"npc-near", "", "rivals", qareOther, 3, 2, 5, map[string][2]string{
		"papa": {"scimitar", "wielded"}, "quebec": {"shortbow", "wielded"}, "romeo": {"leather-armor", "worn"},
		"sierra": {"longsword", "carried"},
	}},
	{"npc-hard", "", "rivals", qareOther, 2, 1, qaseNever, map[string][2]string{
		"tango": {"scimitar", "wielded"},
	}},
	{"npc-pal", "", "pals", qareOther, 1, 2, 5, map[string][2]string{
		"uniform": {"scimitar", "wielded"},
	}},
}

func qasePool(t *testing.T, rs *rules.Ruleset) string {
	t.Helper()
	for _, p := range rs.Properties {
		if p.Resource != nil && p.Resource.Buffer == qaseBuffer {
			return p.Key
		}
	}
	t.Fatalf("no resource has %s as its buffer", qaseBuffer)
	return ""
}

func qaseRules(t *testing.T, dir string) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// qaseTable seats qaseCast under rs, each with every ability and more besides.
func qaseTable(
	t *testing.T, rs *rules.Ruleset, more map[string]map[string]*vttv1.Reference,
	pools func(id string) map[string]*vttv1.Resource,
) *qareTable {
	t.Helper()
	tb := &qareTable{t: t, dir: t.TempDir(), tok: map[string]string{}, pid: map[string]string{}}
	tb.serve(rs)
	t.Cleanup(tb.stop)
	for name, role := range map[string]identity.Role{
		"dm": identity.RoleDM, "ada": identity.RoleSpectator, "bo": identity.RoleSpectator,
		"dex": identity.RoleSpectator, "cleo": identity.RoleSpectator,
	} {
		tok, id, err := tb.ids.CreateInvite(name, role)
		if err != nil {
			t.Fatal(err)
		}
		tb.tok[name], tb.pid[name] = tok, id
	}
	tiles := map[string]*vttv1.TileRef{}
	for x := range 16 {
		for y := range 5 {
			kind := "floor"
			if x == 6 {
				kind = "wall"
			}
			tiles[fmt.Sprintf("%d,%d", x, y)] = &vttv1.TileRef{Kind: kind}
		}
	}
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_RulesetNamed{
		RulesetNamed: &vttv1.RulesetNamed{RulesetId: rs.ID, Version: rs.Version, Name: rs.Name},
	}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: qareScene, Name: "Hall", GridWidth: 16, GridHeight: 5, Tiles: tiles,
	}}})
	enemy := vttv1.Stance_STANCE_ENEMY
	for _, team := range []*vttv1.TeamAdded{
		{TeamId: "crew", Name: "Crew"},
		{TeamId: "rivals", Name: "Rivals", Stances: []*vttv1.TeamStance{{TeamId: "crew", Stance: enemy}}},
		{TeamId: "pals", Name: "Pals", Stances: []*vttv1.TeamStance{
			{TeamId: "crew", Stance: vttv1.Stance_STANCE_ALLIED}, {TeamId: "rivals", Stance: enemy},
		}},
	} {
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: team}})
	}
	home := ""
	for _, p := range rs.Places {
		if p.Abilities {
			home = p.Key
		}
	}
	for _, f := range qaseCast {
		refs := map[string]*vttv1.Reference{}
		for id := range rs.Compiled {
			refs[id] = &vttv1.Reference{EntryId: id, Place: home}
		}
		if rs.Place("wielded") != nil {
			for id, item := range f.items {
				refs[id] = &vttv1.Reference{EntryId: item[0], Place: item[1]}
			}
		}
		for id, r := range more[f.id] {
			refs[id] = r
		}
		held := map[string]*vttv1.Resource{"flurry_uses": {Current: 1, Max: 1}}
		if pools != nil {
			held = pools(f.id)
		}
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{
				ActorId: f.id, Name: f.id, Kind: f.kind, TeamId: f.team, References: refs, Resources: held,
				Attributes: map[string]int32{
					"str": qaseSure, "dex": qaseSure, "con": 1, "base_ac": 5, "fort": 5, "ref": f.defense, "will": 5,
				},
			},
		}}})
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-" + f.id, SceneId: qareScene, ActorId: f.id,
			Position: &vttv1.GridPosition{X: f.x, Y: f.y},
		}}})
		if f.who != "" {
			tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
				ActorControlGranted: &vttv1.ActorControlGranted{
					ActorId: f.id, ParticipantId: tb.pid[f.who], Kind: f.kind,
				},
			}})
		}
	}
	return tb
}

func qaseUse(caster, ability, through string, targets ...string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
		ActorId: caster, AbilityId: ability, ReferenceId: through, TargetIds: targets,
	}}}
}

// qaseRoom is a connection for each, the spectator cleo watching pc-cor, and
// how many entries each was sent when the room had settled.
type qaseRoom struct {
	tb                     *qareTable
	dm, ada, dex, bo, cleo *qareConn
	heads                  map[string]int
	conns                  map[string]*qareConn
}

func qaseSeat(tb *qareTable) *qaseRoom {
	tb.t.Helper()
	r := &qaseRoom{tb: tb, dm: tb.dial("dm"), ada: tb.dial("ada"), dex: tb.dial("dex"),
		bo: tb.dial("bo"), cleo: tb.dial("cleo")}
	r.cleo.ok(qarePerch("pc-cor"))
	r.conns = map[string]*qareConn{"dm": r.dm, "ada": r.ada, "dex": r.dex, "bo": r.bo, "cleo": r.cleo}
	r.mark()
	return r
}

func (r *qaseRoom) settle() {
	r.tb.t.Helper()
	r.tb.settle(r.dm, r.dm, r.ada, r.dex, r.bo, r.cleo)
}

func (r *qaseRoom) mark() {
	r.tb.t.Helper()
	r.settle()
	r.heads = map[string]int{}
	for who, c := range r.conns {
		r.heads[who] = len(c.events())
	}
}

// fresh is what each was sent since the last mark.
func (r *qaseRoom) fresh() map[string][]*vttv1.Envelope {
	r.tb.t.Helper()
	r.settle()
	out := map[string][]*vttv1.Envelope{}
	for who, c := range r.conns {
		out[who] = c.events()[r.heads[who]:]
	}
	return out
}

// qaseShift is each change of a sheet's items in envs, a change of place too.
func qaseShift(envs []*vttv1.Envelope) string {
	out := []string{}
	for _, env := range envs {
		if m := qaiqMoved([]*vttv1.Envelope{env}); m != "" {
			out = append(out, m)
		}
		if c := env.GetReferenceChanged(); c != nil {
			out = append(out, "~"+c.GetActorId()+"/"+c.GetReferenceId()+"@"+c.GetPlace())
		}
	}
	return strings.Join(out, " ")
}

// qaseSilent holds what tells of a use in envs to name none of words.
func qaseSilent(t *testing.T, who string, envs []*vttv1.Envelope, words ...string) {
	t.Helper()
	for _, env := range envs {
		if qaiqTold([]*vttv1.Envelope{env}) == "" {
			continue
		}
		raw := strings.ToLower(qaiqRaw(t, []*vttv1.Envelope{env}))
		for _, word := range words {
			if strings.Contains(raw, word) {
				t.Errorf("%s is sent %q in %s", who, word, raw)
			}
		}
	}
}

func qaseSame(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func (r *qaseRoom) sheets() {
	r.tb.t.Helper()
	world := r.tb.camp.Actors()
	for _, id := range qaseMembers {
		st := engine.NewState()
		for i, env := range r.tb.qaiqLog(id) {
			if err := engine.Apply(st, env); err != nil {
				r.tb.t.Fatalf("the log of %s does not fold at %d: %v", id, i, err)
			}
		}
		if !proto.Equal(&vttv1.Actor{References: st.Actors[id].GetReferences()},
			&vttv1.Actor{References: world[id].GetReferences()}) {
			r.tb.t.Errorf("the log of %s holds its items as %v, want %v", id,
				st.Actors[id].GetReferences(), world[id].GetReferences())
		}
	}
}

var qaseMembers = []string{"pc-ash", "pc-cor", "pc-bay"}

const qaseAskedOnce = "use_asked use_replied ability_used"

// VTT-1508
func TestQASEDrawingIsToldToThoseWhoSeeItWithoutTheWeapon(t *testing.T) {
	r := qaseSeat(qaseTable(t, qaseRules(t, qaseShipped), nil, nil))
	r.ada.ok(qaseUse("pc-ash", qaseDraw, "", "pc-ash"))
	qaseSame(t, "offered", qaiqOffer(r.tb.waiting().GetQuestion()), "carried/echo")
	for _, ref := range []string{"zulu", "golf", "kilo"} {
		qaseSame(t, "the refusal of "+ref, r.tb.refusal(r.ada, "a reply of "+ref,
			qareReply(r.tb.waiting().GetUseId(), qaiqGive(r.tb.waiting().GetQuestion(), ref))), qaiqNotOffered)
	}
	r.tb.qaiqAnswer(r.ada, "echo")
	sent := r.fresh()
	for who, told := range map[string]string{
		"dm": qaseAskedOnce, "ada": qaseAskedOnce, "dex": qaseAskedOnce, "cleo": qaseAskedOnce, "bo": "",
	} {
		qaseSame(t, who+" is told", qaiqTold(sent[who]), told)
	}
	for _, who := range []string{"dm", "ada", "dex", "cleo"} {
		qaseSame(t, who+" is sent the change", qaseShift(sent[who]), "~pc-ash/echo@wielded")
	}
	qaseSame(t, "bo is sent the change", qaseShift(sent["bo"]), "")
	for _, who := range []string{"dex", "cleo"} {
		r.tb.qaiqSealed(who, sent[who])
		qaseSilent(t, who, sent[who], "crossbow", "echo")
	}
	for _, who := range []string{"dm", "ada"} {
		if raw := qaiqRaw(t, sent[who]); !strings.Contains(raw, `"Crossbow"`) {
			t.Errorf("%s is not sent what was offered: %s", who, raw)
		}
	}
	r.sheets()
}

// VTT-1508
func TestQASEADisarmedCreatureIsToldOfWithoutTheWeapon(t *testing.T) {
	r := qaseSeat(qaseTable(t, qaseRules(t, qaseShipped), nil, nil))
	r.ada.ok(qaseUse("pc-ash", qaseDisarm, "zulu", "npc-near"))
	qaseSame(t, "offered", qaiqOffer(r.tb.waiting().GetQuestion()), "wielded/papa wielded/quebec")
	for _, ref := range []string{"romeo", "sierra"} {
		qaseSame(t, "the refusal of "+ref, r.tb.refusal(r.ada, "a reply of "+ref,
			qareReply(r.tb.waiting().GetUseId(), qaiqGive(r.tb.waiting().GetQuestion(), ref))), qaiqNotOffered)
	}
	r.tb.qaiqAnswer(r.ada, "papa")
	sent := r.fresh()
	for who, told := range map[string]string{
		"dm": qaseAskedOnce, "ada": qaseAskedOnce, "dex": qaseAskedOnce, "cleo": qaseAskedOnce, "bo": "",
	} {
		qaseSame(t, who+" is told", qaiqTold(sent[who]), told)
	}
	qaseSame(t, "the DM is sent", qaseShift(sent["dm"]), "-npc-near/papa +pc-ash/papa")
	for _, who := range []string{"ada", "dex", "cleo"} {
		qaseSame(t, who+" is sent", qaseShift(sent[who]), "+pc-ash/papa")
	}
	for _, who := range []string{"dex", "cleo"} {
		r.tb.qaiqSealed(who, sent[who])
		qaseSilent(t, who, sent[who], "scimitar", "papa", "shortbow", "quebec")
	}
	if raw := qaiqRaw(t, sent["ada"]); !strings.Contains(raw, `"Scimitar"`) || strings.Contains(raw, "romeo") {
		t.Errorf("the one asked is sent %s", raw)
	}
	r.sheets()

	r.mark()
	r.tb.refusal(r.ada, "a strike with a weapon only carried", qaseUse("pc-ash", "longsword-strike", "papa", "npc-near"))
	r.tb.refusal(r.dm, "a strike with a weapon taken", qaseUse("npc-near", "goblin-scimitar", "papa", "pc-ash"))
	r.ada.ok(qaseUse("pc-ash", qaseDraw, "", "pc-ash"))
	qaseSame(t, "offered to draw", qaiqOffer(r.tb.waiting().GetQuestion()), "carried/echo carried/papa")
	r.tb.qaiqAnswer(r.ada, "papa")
	r.tb.refusal(r.ada, "a strike at its own team", qaseUse("pc-ash", "longsword-strike", "papa", "pc-cor"))
}

// VTT-1508
func TestQASEADisarmedCharacterIsToldOfItButNotWhichWeapon(t *testing.T) {
	r := qaseSeat(qaseTable(t, qaseRules(t, qaseShipped), nil, nil))
	r.dm.ok(qaseUse("npc-near", qaseDisarm, "papa", "pc-cor"))
	qaseSame(t, "offered", qaiqOffer(r.tb.waiting().GetQuestion()), "wielded/kilo wielded/lima")
	r.tb.qaiqAnswer(r.dm, "kilo")
	sent := r.fresh()
	for who, told := range map[string]string{
		"dm": qaseAskedOnce, "ada": qaseAskedOnce, "dex": qaseAskedOnce, "cleo": qaseAskedOnce, "bo": "",
	} {
		qaseSame(t, who+" is told", qaiqTold(sent[who]), told)
	}
	qaseSame(t, "the DM is sent", qaseShift(sent["dm"]), "-pc-cor/kilo +npc-near/kilo")
	for _, who := range []string{"ada", "dex", "cleo"} {
		r.tb.qaiqSealed(who, sent[who])
		qaseSame(t, who+" is sent", qaseShift(sent[who]), "-pc-cor/kilo")
		qaseSilent(t, who, sent[who], "longsword", "kilo", "crossbow", "lima", "scimitar", "papa")
	}
	if raw := qaiqRaw(t, sent["dm"]); !strings.Contains(raw, `"Longsword"`) {
		t.Errorf("the DM is not sent which: %s", raw)
	}
	r.sheets()
	r.tb.refusal(r.dex, "a strike with a weapon lost", qaseUse("pc-cor", "longsword-strike", "kilo", "npc-near"))
}

func TestQASEADisarmThatMissesIsToldAndTakesNothing(t *testing.T) {
	r := qaseSeat(qaseTable(t, qaseRules(t, qaseShipped), nil, nil))
	r.ada.ok(qaseUse("pc-ash", qaseDisarm, "zulu", "npc-hard"))
	sent := r.fresh()
	for who, told := range map[string]string{
		"dm": "ability_used", "ada": "ability_used", "dex": "ability_used", "cleo": "ability_used", "bo": "",
	} {
		qaseSame(t, who+" is told", qaiqTold(sent[who]), told)
		qaseSame(t, who+" is sent", qaseShift(sent[who]), "")
		if told != "" && !strings.Contains(qaiqRaw(t, sent[who]), `"miss"`) {
			t.Errorf("%s is not told of the miss", who)
		}
	}
	if r.tb.waiting() != nil {
		t.Errorf("a miss waits at %v", r.tb.waiting())
	}
}

func TestQASEADisarmIsAimedAsItsRulesetSays(t *testing.T) {
	r := qaseSeat(qaseTable(t, qaseRules(t, qaseShipped), nil, nil))
	for _, c := range []*qareConn{r.ada, r.dm} {
		for _, targets := range [][]string{
			{"pc-ash"}, {"pc-cor"}, {"pc-ash", "pc-cor"}, {"npc-near", "npc-hard"}, {"pc-bay"}, {},
		} {
			r.tb.refusal(c, fmt.Sprintf("a disarm of %v", targets), qaseUse("pc-ash", qaseDisarm, "zulu", targets...))
		}
		r.tb.refusal(c, "drawing through a weapon", qaseUse("pc-ash", qaseDraw, "echo", "pc-ash"))
		r.tb.refusal(c, "drawing at another", qaseUse("pc-ash", qaseDraw, "", "pc-cor"))
	}
	r.tb.refusal(r.dm, "the DM's disarm of an ally", qaseUse("pc-ash", qaseDisarm, "zulu", "npc-pal"))
	r.ada.ok(qaseUse("pc-ash", qaseDisarm, "zulu", "npc-pal"))
	r.dm.ok(qareBreak(r.tb.waiting().GetUseId()))
	r.dm.ok(qaseUse("pc-ash", qaseDisarm, "zulu", "npc-near"))
}

// VTT-1495
func TestQASEACharacterStruckIsSentItsBufferAndTheRest(t *testing.T) {
	rs := qaseRules(t, qaseShipped)
	pool := qasePool(t, rs)
	r := qaseSeat(qaseTable(t, rs, nil, func(string) map[string]*vttv1.Resource {
		return map[string]*vttv1.Resource{
			pool: {Current: 900, Max: 900}, qaseBuffer: {Current: 2, Max: 9}, "flurry_uses": {Current: 1, Max: 1},
		}
	}))
	read := func(envs []*vttv1.Envelope) []*vttv1.ResourceChanged {
		out := []*vttv1.ResourceChanged{}
		for _, env := range envs {
			if c := env.GetResourceChanged(); c != nil {
				out = append(out, c)
			}
		}
		return out
	}
	r.dm.ok(qaseUse("npc-near", "goblin-scimitar", "papa", "pc-cor"))
	sent := r.fresh()
	for _, who := range []string{"dm", "ada", "dex", "cleo"} {
		got := read(sent[who])
		if len(got) != 2 {
			t.Fatalf("%s is sent %v", who, got)
		}
		first, rest := got[0], got[1]
		if first.GetResource() != qaseBuffer || first.GetBufferOf() != pool || first.GetChanged() != -2 ||
			first.GetNewValue() != 0 || first.GetDelta() > -3 {
			t.Errorf("%s is sent first %v", who, first)
		}
		if rest.GetResource() != pool || rest.GetDelta() != first.GetDelta()+2 || rest.GetChanged() != rest.GetDelta() ||
			rest.GetNewValue() != 900+rest.GetDelta() || rest.GetBufferOf() != "" {
			t.Errorf("%s is sent then %v", who, rest)
		}
	}
	r.mark()
	r.ada.ok(qaseUse("pc-ash", "longsword-strike", "zulu", "npc-near"))
	sent = r.fresh()
	if got := read(sent["dm"]); len(got) != 2 || got[0].GetResource() != qaseBuffer {
		t.Errorf("the DM is sent %v", got)
	}
	for _, who := range []string{"ada", "dex", "cleo"} {
		if got := read(sent[who]); len(got) != 0 {
			t.Errorf("%s is sent what a creature lost: %v", who, got)
		}
	}
}

func TestQASETheGuidesStatblockEntersAndPlays(t *testing.T) {
	rs := qaseRules(t, qaseShipped)
	pool := qasePool(t, rs)
	r := qaseSeat(qaseTable(t, rs, nil, nil))
	sheet := &vttv1.Actor{}
	for _, block := range qaseFence.FindAllStringSubmatch(rs.Guide, -1) {
		a := &vttv1.Actor{}
		if protojson.Unmarshal([]byte(block[1]), a) == nil && a.GetActorId() == "act-fighter" && len(a.GetReferences()) > 0 {
			sheet = a
		}
	}
	sheet.TeamId = "crew"
	sheet.Resources[qaseBuffer] = &vttv1.Resource{Current: 5, Max: 5}
	r.dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{Actor: sheet}}})
	r.dm.ok(&vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{PlaceToken: &vttv1.PlaceToken{
		TokenId: "tok-fighter", SceneId: qareScene, ActorId: "act-fighter", Position: &vttv1.GridPosition{X: 4, Y: 2},
	}}})
	r.dm.ok(qaseUse("npc-near", "goblin-shortbow", "quebec", "act-fighter"))
	held := r.tb.camp.Actors()["act-fighter"].GetResources()
	if lost := 5 - held[qaseBuffer].GetCurrent() + held[pool].GetMax() - held[pool].GetCurrent(); lost < 1 || lost > 8 ||
		(held[qaseBuffer].GetCurrent() > 0 && held[pool].GetCurrent() != held[pool].GetMax()) {
		t.Errorf("a blow of 1 to 8 leaves %v", held)
	}
	r.dm.ok(qaseUse("npc-near", qaseDisarm, "papa", "act-fighter"))
	qaseSame(t, "offered", qaiqOffer(r.tb.waiting().GetQuestion()), "wielded/crossbow wielded/longsword")
	r.tb.qaiqAnswer(r.dm, "crossbow")
	r.dm.ok(qaseUse("act-fighter", qaseDraw, "", "act-fighter"))
	if r.tb.waiting() != nil {
		t.Errorf("one that carries nothing is asked %v", r.tb.waiting())
	}
}

var qaseFence = regexp.MustCompile("(?s)```json\n(.*?)```")

// qaseGuided is dir with the examples of its guide's section on items added.
func qaseGuided(t *testing.T, dir string) *rules.Ruleset {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		raw, err := fs.ReadFile(os.DirFS(to), name)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(name string, v any) {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(to, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var m map[string]any
	if err := json.Unmarshal(read("ruleset.json"), &m); err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(read("guide.md")), "\n## Buffers, spills and items\n")
	if !found {
		t.Fatal("the guide has no section on items")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	add := func(key string, more ...any) {
		held, _ := m[key].([]any)
		m[key] = append(held, more...)
	}
	for _, block := range qaseFence.FindAllStringSubmatch(section, -1) {
		var v any
		if err := json.Unmarshal([]byte(block[1]), &v); err != nil {
			t.Fatal(err)
		}
		if list, ok := v.([]any); ok {
			add("properties", list...)
			continue
		}
		switch o := v.(map[string]any); {
		case o["procedure"] != nil:
			write("abilities/"+o["id"].(string)+".json", o)
		case o["values"] != nil:
			write("catalogue/"+o["id"].(string)+".json", o)
		case o["sections"] != nil:
			add("sheet", o)
		case o["others_may_choose"] != nil:
			add("places", o)
		default:
			add("forms", o)
		}
	}
	write("ruleset.json", m)
	return qaseRules(t, to)
}

// VTT-1506 VTT-1508
func TestQASEAGuidesFilchIsToldToAllButTheOneRobbed(t *testing.T) {
	flask := func(n int32) *vttv1.Reference {
		return &vttv1.Reference{EntryId: "firewater", Place: "satchel", Tally: proto.Int32(n)}
	}
	for _, dir := range []string{qaseShipped, qaseOther} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			r := qaseSeat(qaseTable(t, qaseGuided(t, dir), map[string]map[string]*vttv1.Reference{
				"pc-cor": {"victor": flask(3)}, "pc-ash": {"victor": flask(8)},
			}, nil))
			r.dm.ok(qaseUse("npc-near", "filch", "", "pc-cor"))
			use := r.tb.waiting().GetUseId()
			r.tb.qaiqAnswer(r.dm, "victor")
			sent := r.fresh()
			for who, told := range map[string]string{"dm": qaseAskedOnce, "ada": qaseAskedOnce, "dex": "", "cleo": "", "bo": ""} {
				qaseSame(t, who+" is told", qaiqTold(sent[who]), told)
			}
			qaseSame(t, "the DM is sent", qaseShift(sent["dm"]), "-pc-cor/victor +npc-near/victor")
			r.tb.qaiqSealed("ada", sent["ada"])
			qaseSilent(t, "ada", sent["ada"], "firewater", "victor")
			for _, who := range []string{"dex", "cleo"} {
				qaseSame(t, who+" is sent", qaseShift(sent[who]), "-pc-cor/victor")
				r.tb.qaiqUnaware(who, sent[who], "filch", use)
			}
			r.mark()
			r.dm.ok(qaseUse("npc-near", "filch", "", "pc-cor"))
			sent = r.fresh()
			for who, told := range map[string]string{"dm": "ability_used", "ada": "ability_used", "dex": "", "cleo": "", "bo": ""} {
				qaseSame(t, who+" is told of a try that found nothing", qaiqTold(sent[who]), told)
			}
			r.sheets()
		})
	}
}
