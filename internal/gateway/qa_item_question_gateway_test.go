package gateway_test

import (
	"fmt"
	"slices"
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
	qaiqNotOffered = "That is not one of the choices."
	qaiqPick       = `{"input": "item", "ask": "ASK", "question": "Which one?",
  "sheet": "target", "places": ["zulu", "mike", "echo"], "as": "NAME"}`
	qaiqTake = `{"effect": "move_item", "item": "NAME", "to": "caster", "place": "echo"}`
	qaiqMany = `{"input": "number", "ask": "caster", "question": "How many?",
  "at_least": "0", "at_most": "9", "as": "NAME"}`
	qaiqWorn = `{"effect": "resource_change", "resource": "grain", "by": "1", "on": "target"},
  {"effect": "apply_condition", "condition": "marked", "on": "target"}`
)

func qaiqStep(step, name string) string {
	return strings.NewReplacer("NAME", name, "ASK", "caster").Replace(step)
}

func qaiqAbility(id, noticed, usage string, steps ...string) string {
	if noticed != "" {
		noticed = `"noticed": ` + noticed + `,`
	}
	return fmt.Sprintf(`{"id": %q, "name": "Use %s", "usage": "at_will", %s %s
  "targeting": {"range": 15, "max_targets": 3}, "procedure": [%s]}`,
		id, id, noticed, usage, strings.Join(steps, ", "))
}

func qaiqLap(steps ...string) string {
	return `{"each": "target", "steps": [` + strings.Join(steps, ", ") + `]}`
}

// qaiqAbilities is each ability's file, by its id.
func qaiqAbilities() map[string]string {
	got, take := qaiqStep(qaiqPick, "got"), qaiqStep(qaiqTake, "got")
	many := qaiqStep(qaiqMany, "many")
	dm := strings.Replace(got, "caster", "dm", 1)
	who := `{"input": "target", "ask": "caster", "question": "Who is next?",
    "range": 15, "among": "others", "as": "who"}`
	shout := `{"input": "one", "ask": "target", "question": "What is heard?", "as": "way",
    "options": [{"label": "alfa", "name": "Alfa way"}, {"label": "delta", "name": "Delta way"}]}`
	robbing := []string{got, take, qaiqWorn, many}
	return map[string]string{
		"lift":   qaiqAbility("lift", "false", "", qaiqLap(robbing...)),
		"strip":  qaiqAbility("strip", "true", "", qaiqLap(robbing...)),
		"decree": qaiqAbility("decree", "false", "", qaiqLap(dm, take, many)),
		"verdict": qaiqAbility("verdict", "true", "", qaiqLap(
			dm, take, many,
		)),
		"offer": qaiqAbility("offer", "", "", qaiqLap(
			strings.NewReplacer(`"caster"`, `"target"`, `"target"`, `"caster"`).Replace(got),
			`{"effect": "move_item", "item": "got", "to": "target", "place": "echo"}`, many,
		)),
		"tug": qaiqAbility("tug", "true", "", who,
			`{"each": "chosen", "from": "who", "steps": [`+got+`, `+take+`]}`),
		"bluff": qaiqAbility("bluff", "false", "", qaiqLap(got, shout, take, many)),
		"hook": qaiqAbility("hook", "false", "", many, who,
			`{"each": "chosen", "from": "who", "steps": [`+got+`, `+take+`, `+qaiqWorn+`]}`,
			qaiqStep(qaiqMany, "more")),
		"chain": qaiqAbility("chain", "false", "", who,
			`{"each": "chosen", "from": "who", "steps": [`+got+`, `+take+`]}`,
			strings.Replace(who, `"as": "who"`, `"as": "next"`, 1),
			`{"each": "chosen", "from": "next", "steps": [`+qaiqStep(qaiqPick, "more")+`, `+
				qaiqStep(qaiqTake, "more")+`]}`),
		"barter": qaiqAbility("barter", "false", `"item": {"place": "mike", "form": "golf"},`,
			qaiqLap(
				got, take,
				`{"effect": "move_item", "item": "used", "to": "target", "place": "echo"}`,
				qaiqStep(qaiqPick, "next"),
				`{"effect": "change_item", "item": "got", "by": "1"}`, many,
				`{"effect": "move_item", "item": "next", "to": "caster", "place": "zulu"}`,
				`{"effect": "change_item", "item": "used", "by": "$many"}`,
			)),
	}
}

func qaiqRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	place := func(key, more string) string {
		return `{"key": "` + key + `", "name": "` + key + `", "description": "p", ` + more + `}`
	}
	files := map[string]string{
		"guide.md": "# Relay\n",
		"ruleset.json": `{"id": "qa-asks", "name": "QA Asks", "format_version": "7", "version": "1",
  "properties": [
    {"key": "knack", "type": "number", "name": "Knack", "description": "k"},
    {"key": "charge", "type": "resource", "name": "Charge", "description": "c",
      "default_max_expr": "9", "thresholds": []},
    {"key": "grain", "type": "resource", "name": "Grain", "description": "g",
      "default_max_expr": "999", "thresholds": []}],
  "forms": [{"key": "golf", "name": "Golf", "description": "f",
    "tally": {"name": "Left", "description": "l"}}],
  "places": [` + place("november", `"abilities": true`) + `,
    ` + place("mike", `"forms": ["golf"], "states": ["up", "down"], "others_may_choose": true`) + `,
    ` + place("zulu", `"forms": ["golf"], "copies": true, "others_may_choose": false`) + `,
    ` + place("echo", `"forms": ["golf"], "copies": true, "others_may_choose": true`) + `]}`,
		"conditions/marked.json": `{"id": "marked", "name": "Marked"}`,
	}
	for _, id := range []string{"whiskey", "xray", "yankee"} {
		files["catalogue/"+id+".json"] = `{"id": "` + id + `", "name": "The ` + id + `",
  "description": "e", "form": "golf"}`
	}
	for id, body := range qaiqAbilities() {
		files["abilities/"+id+".json"] = body
	}
	return qareLoad(t, files)
}

var qaiqParty = []string{"pc-ash", "pc-dov", "pc-cor", "pc-bay"}

// qaiqOpen seats qareCast, each with the same four items, on a walled hall.
func qaiqOpen(t *testing.T) *qareTable {
	t.Helper()
	tb := &qareTable{t: t, dir: t.TempDir(), tok: map[string]string{}, pid: map[string]string{}}
	tb.serve(qaiqRuleset(t))
	t.Cleanup(tb.stop)
	for name, role := range map[string]identity.Role{
		"dm": identity.RoleDM, "ada": identity.RoleSpectator, "bo": identity.RoleSpectator,
		"dex": identity.RoleSpectator,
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
		RulesetNamed: &vttv1.RulesetNamed{RulesetId: "qa-asks", Version: "1", Name: "QA Asks"},
	}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{
			SceneId: qareScene, Name: "Hall", GridWidth: 16, GridHeight: 5, Tiles: tiles,
		},
	}})
	for _, f := range qareCast {
		if f.x < 0 {
			continue
		}
		actor := qareActor(f.id, f.kind, f.grain, "")
		actor.References = map[string]*vttv1.Reference{
			"ref": {EntryId: "whiskey", Place: "mike", State: "up", Tally: proto.Int32(f.x)},
			"bag": {EntryId: "xray", Place: "echo", Tally: proto.Int32(f.x + 20)},
			"hid": {EntryId: "yankee", Place: "zulu", Tally: proto.Int32(f.x + 40)},
		}
		for id := range qaiqAbilities() {
			actor.References["use-"+id] = &vttv1.Reference{EntryId: id, Place: "november"}
		}
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: actor},
		}})
		tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "tok-" + f.id, SceneId: qareScene, ActorId: f.id,
				Position: &vttv1.GridPosition{X: f.x, Y: f.y},
			},
		}})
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

func qaiqUse(caster, ability string, targets ...string) *vttv1.ClientCommand {
	use := &vttv1.UseAbility{ActorId: caster, AbilityId: ability, TargetIds: targets}
	if ability == "barter" {
		use.ReferenceId = "ref"
	}
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: use}}
}

// qaiqGive is a reply: an item's id, an actor's, a label, or a number.
func qaiqGive(q *vttv1.Question, what string) *vttv1.Given {
	g := &vttv1.Given{Ordinal: q.GetOrdinal()}
	switch q.GetKind() {
	case vttv1.Question_KIND_ITEM:
		g.ReferenceId = proto.String(what)
	case vttv1.Question_KIND_TARGET:
		g.TargetId = proto.String(what)
	case vttv1.Question_KIND_ONE:
		g.Option = proto.String(what)
	default:
		g.Number = proto.Int32(int32(len(what)))
	}
	return g
}

// answer has c reply to the open question.
func (tb *qareTable) qaiqAnswer(c *qareConn, what string) {
	tb.t.Helper()
	w := tb.waiting()
	if w == nil {
		tb.t.Fatalf("no question is open for %q", what)
	}
	c.ok(qareReply(w.GetUseId(), qaiqGive(w.GetQuestion(), what)))
}

func qaiqOffer(q *vttv1.Question) string {
	out := []string{}
	for _, item := range q.GetItems() {
		out = append(out, item.GetPlace()+"/"+item.GetReferenceId())
	}
	return strings.Join(out, " ")
}

func (tb *qareTable) qaiqLog(actor string) []*vttv1.Envelope {
	tb.t.Helper()
	entries, err := tb.camp.CharacterLog(actor)
	if err != nil {
		tb.t.Fatalf("CharacterLog %s: %v", actor, err)
	}
	out := make([]*vttv1.Envelope, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Env)
	}
	return out
}

func (tb *qareTable) qaiqHeads() map[string]int {
	tb.t.Helper()
	heads := map[string]int{}
	for _, id := range qaiqParty {
		heads[id] = len(tb.qaiqLog(id))
	}
	return heads
}

// qaiqFolds holds every log to fold, and its own sheet to be the world's.
func (tb *qareTable) qaiqFolds(actors ...string) {
	tb.t.Helper()
	rs := qaiqRuleset(tb.t)
	world := tb.camp.Actors()
	for id, a := range world {
		if fault := rs.SheetReferenceFault(a.GetReferences()); fault != nil {
			tb.t.Errorf("the sheet of %s has a fault: %+v", id, fault)
		}
	}
	for _, id := range actors {
		st := engine.NewState()
		for i, env := range tb.qaiqLog(id) {
			if err := engine.Apply(st, env); err != nil {
				tb.t.Fatalf("the log of %s does not fold at %d, %s: %v", id, i, qareKind(env), err)
			}
		}
		if st.Waiting != nil && tb.waiting() == nil {
			tb.t.Errorf("the log of %s still waits: %v", id, st.Waiting)
		}
		for _, of := range qaiqParty {
			if of != id && (of == "pc-bay" || id == "pc-bay" || st.Actors[of] == nil) {
				continue
			}
			got, want := st.Actors[of].GetReferences(), world[of].GetReferences()
			for ref := range want {
				if !proto.Equal(got[ref], want[ref]) {
					tb.t.Errorf("the log of %s has %s of %s as %v, want %v", id, ref, of, got[ref], want[ref])
				}
			}
			if of == id && len(got) != len(want) {
				tb.t.Errorf("the log of %s holds %d of its references, want %d", id, len(got), len(want))
			}
		}
	}
}

func qaiqRaw(t *testing.T, envs []*vttv1.Envelope) string {
	t.Helper()
	var b strings.Builder
	for _, env := range envs {
		raw, err := protojson.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	return b.String()
}

// qaiqUnaware holds entries to say nothing of a use of ability by user's player.
func (tb *qareTable) qaiqUnaware(who string, envs []*vttv1.Envelope, ability, use string) {
	tb.t.Helper()
	for _, env := range envs {
		if env.GetActorAdded() != nil {
			// A sheet names the abilities it holds.
			continue
		}
		raw := qaiqRaw(tb.t, []*vttv1.Envelope{env})
		if strings.HasPrefix(qareKind(env), "use_") || qareKind(env) == "ability_used" ||
			qareKind(env) == "question_closed" || env.GetParticipantId() == tb.pid["ada"] {
			tb.t.Errorf("the log of %s, robbed unnoticed, is sent %s", who, raw)
		}
		for _, word := range []string{use, ability, "untold", "Which one", "chosen"} {
			if strings.Contains(raw, word) {
				tb.t.Errorf("the log of %s, robbed unnoticed, reads %q in %s", who, word, raw)
			}
		}
	}
}

// qaiqSealed holds entries to name neither what was offered nor what was chosen.
func (tb *qareTable) qaiqSealed(who string, envs []*vttv1.Envelope) {
	tb.t.Helper()
	for _, env := range envs {
		q := env.GetUseAsked().GetQuestion()
		if len(q.GetItems()) > 0 || q.GetSheetActorId() != "" {
			tb.t.Errorf("the log of %s, not asked, holds what was offered: %v", who, q)
		}
		for _, g := range append(env.GetUseAsked().GetGiven(), env.GetUseReplied().GetGiven()) {
			if g.GetReferenceId() != "" || slices.ContainsFunc(g.GetChosenNames(), func(n string) bool {
				return strings.HasPrefix(n, "The ")
			}) {
				tb.t.Errorf("the log of %s, not asked, holds what was chosen: %v", who, g)
			}
		}
	}
}

func qaiqTold(envs []*vttv1.Envelope) string {
	out := []string{}
	for _, env := range envs {
		kind := qareKind(env)
		if strings.HasPrefix(kind, "use_") || kind == "ability_used" || kind == "question_closed" {
			out = append(out, kind)
		}
	}
	return strings.Join(out, " ")
}

func qaiqMoved(envs []*vttv1.Envelope) string {
	out := []string{}
	for _, env := range envs {
		if r := env.GetReferenceRemoved(); r != nil {
			out = append(out, "-"+r.GetActorId()+"/"+r.GetReferenceId())
		}
		if r := env.GetReferenceAdded(); r != nil {
			out = append(out, "+"+r.GetActorId()+"/"+r.GetReferenceId())
		}
	}
	return strings.Join(out, " ")
}

const (
	qaiqTwice = "use_asked use_replied use_asked use_replied ability_used"
	qaiqTaken = "-%s/ref +pc-ash/ref-2"
)

// VTT-1506 VTT-1508
func TestQAItemQuestionAnUnnoticedTheftIsToldToAllButTheOneRobbed(t *testing.T) {
	for _, ability := range []string{"lift", "decree"} {
		for _, robbed := range []string{"pc-cor", "pc-dov"} {
			t.Run(ability+" of "+robbed, func(t *testing.T) {
				tb := qaiqOpen(t)
				dm, ada, dex := tb.dial("dm"), tb.dial("ada"), tb.dial("dex")
				heads, start := tb.qaiqHeads(), tb.head()
				ada.ok(qaiqUse("pc-ash", ability, robbed))
				use := tb.waiting().GetUseId()
				want := map[string]string{
					"lift": "mike/ref echo/bag", "decree": "zulu/hid mike/ref echo/bag",
				}[ability]
				if got := qaiqOffer(tb.waiting().GetQuestion()); got != want {
					t.Errorf("offers %q, want %q", got, want)
				}
				check := func() {
					t.Helper()
					for _, id := range qaiqParty {
						fresh := tb.qaiqLog(id)[heads[id]:]
						if strings.Contains(qaiqRaw(t, fresh), "untold") {
							t.Errorf("the log of %s holds who is not told", id)
						}
						if id == robbed {
							tb.qaiqUnaware(id, fresh, ability, use)
						}
						if id != "pc-ash" || ability == "decree" {
							tb.qaiqSealed(id, fresh)
						}
					}
					tb.qaiqFolds(qaiqParty...)
				}
				check()
				tb.qaiqAnswer(map[string]*qareConn{"lift": ada, "decree": dm}[ability], "ref")
				check()
				tb.qaiqAnswer(ada, "xx")
				check()
				tb.settle(dm, ada, dex)
				for _, id := range qaiqParty {
					fresh := tb.qaiqLog(id)[heads[id]:]
					wantTold, wantMoved := qaiqTwice, fmt.Sprintf(qaiqTaken, robbed)
					if id == robbed {
						wantTold = ""
					}
					if id == "pc-bay" {
						wantTold, wantMoved = "", ""
					}
					if got := qaiqTold(fresh); got != wantTold {
						t.Errorf("the log of %s is told %q, want %q", id, got, wantTold)
					}
					if got := qaiqMoved(fresh); got != wantMoved {
						t.Errorf("the log of %s is sent the changes %q, want %q", id, got, wantMoved)
					}
				}
				if robbed == "pc-cor" {
					for _, env := range dex.events()[len(dex.events())-1:] {
						if env.GetNarrationAdded() == nil {
							t.Errorf("the one robbed is sent %v last", env)
						}
					}
					if raw := qaiqRaw(t, dex.events()); strings.Contains(raw, use) {
						t.Errorf("the one robbed is sent the use: %s", raw)
					}
				}
				world := tb.after(start)
				first, reply := world[0].GetUseAsked(), world[1].GetUseReplied()
				if len(first.GetQuestion().GetItems()) == 0 || first.GetQuestion().GetSheetActorId() != robbed ||
					reply.GetGiven().GetReferenceId() != "ref" ||
					!slices.Equal(reply.GetGiven().GetChosenNames(), []string{"The whiskey"}) {
					t.Errorf("the world's log holds %v and %v", first, reply)
				}
				for _, env := range world {
					for _, ids := range [][]string{
						env.GetUseAsked().GetSoFar().GetUntoldActorIds(),
						env.GetUseReplied().GetUntoldActorIds(), env.GetAbilityUsed().GetUntoldActorIds(),
					} {
						if len(ids) > 0 && !slices.Equal(ids, []string{robbed}) {
							t.Errorf("the world's log leaves untold %v", ids)
						}
					}
					if strings.Contains(" "+qaiqTwice+" ", " "+qareKind(env)+" ") &&
						!strings.Contains(qaiqRaw(t, []*vttv1.Envelope{env}), "untoldActorIds") {
						t.Errorf("the world's log does not say who is not told: %v", env)
					}
				}
			})
		}
	}
}

// VTT-1508 VTT-1506
func TestQAItemQuestionANoticedUseIsToldButNotWhatWasOfferedOrChosen(t *testing.T) {
	for _, ability := range []string{"strip", "verdict"} {
		t.Run(ability, func(t *testing.T) {
			tb := qaiqOpen(t)
			dm, ada := tb.dial("dm"), tb.dial("ada")
			heads := tb.qaiqHeads()
			ada.ok(qaiqUse("pc-ash", ability, "pc-cor"))
			use := tb.waiting().GetUseId()
			tb.qaiqAnswer(map[string]*qareConn{"strip": ada, "verdict": dm}[ability], "ref")
			tb.qaiqAnswer(dm, "xx")
			for _, id := range qaiqParty {
				fresh := tb.qaiqLog(id)[heads[id]:]
				want := qaiqTwice
				if id == "pc-bay" {
					want = ""
				}
				if got := qaiqTold(fresh); got != want {
					t.Errorf("the log of %s is told %q, want %q", id, got, want)
				}
				raw := qaiqRaw(t, fresh)
				if strings.Contains(raw, "untold") {
					t.Errorf("the log of %s holds who is not told", id)
				}
				if want != "" && !strings.Contains(raw, use) {
					t.Errorf("the log of %s does not name the use", id)
				}
				if id != "pc-ash" || ability == "verdict" {
					tb.qaiqSealed(id, fresh)
				} else if !strings.Contains(raw, `"items"`) || !strings.Contains(raw, "The whiskey") {
					t.Errorf("the log of the one asked lacks what it was offered or chose: %s", raw)
				}
			}
			tb.qaiqFolds(qaiqParty...)
		})
	}
}

// VTT-1506 VTT-1508
func TestQAItemQuestionEachOfSeveralRobbedIsToldNothing(t *testing.T) {
	tb := qaiqOpen(t)
	ada := tb.dial("ada")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "lift", "pc-cor", "npc-near", "pc-dov"))
	use := tb.waiting().GetUseId()
	for range 3 {
		tb.qaiqAnswer(ada, "bag")
		tb.qaiqAnswer(ada, "x")
		for _, id := range []string{"pc-cor", "pc-dov"} {
			tb.qaiqUnaware(id, tb.qaiqLog(id)[heads[id]:], "lift", use)
		}
		tb.qaiqFolds(qaiqParty...)
	}
	if tb.waiting() != nil {
		t.Fatalf("the use waits still: %v", tb.waiting().GetQuestion())
	}
	const want = "-pc-cor/bag +pc-ash/bag-2 +pc-ash/bag-3 -pc-dov/bag +pc-ash/bag-4"
	for _, id := range []string{"pc-cor", "pc-dov"} {
		got := strings.Replace(qaiqMoved(tb.qaiqLog(id)[heads[id]:]), "-npc-near/bag ", "", 1)
		if got != want {
			t.Errorf("the log of %s is sent %q, want %q", id, got, want)
		}
	}
	got := strings.Count(qaiqTold(tb.qaiqLog("pc-ash")[heads["pc-ash"]:]), "use_asked")
	if got != 6 {
		t.Errorf("its user is told %d questions, want each", got)
	}
}

// VTT-1506
func TestQAItemQuestionItsUserAmongTheTargetsIsToldAll(t *testing.T) {
	tb := qaiqOpen(t)
	ada := tb.dial("ada")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "lift", "pc-ash", "pc-cor"))
	use := tb.waiting().GetUseId()
	if got := qaiqOffer(tb.waiting().GetQuestion()); got != "zulu/hid mike/ref echo/bag" {
		t.Errorf("its own sheet is offered as %q", got)
	}
	tb.qaiqAnswer(ada, "hid")
	tb.qaiqAnswer(ada, "x")
	if got := qaiqOffer(tb.waiting().GetQuestion()); got != "mike/ref echo/bag" {
		t.Errorf("the other's sheet is offered as %q", got)
	}
	tb.qaiqAnswer(ada, "bag")
	tb.qaiqAnswer(ada, "x")
	tb.qaiqUnaware("pc-cor", tb.qaiqLog("pc-cor")[heads["pc-cor"]:], "lift", use)
	if got := qaiqTold(tb.qaiqLog("pc-ash")[heads["pc-ash"]:]); !strings.HasSuffix(got, "ability_used") {
		t.Errorf("its user is told %q", got)
	}
	tb.qaiqFolds(qaiqParty...)
}

// VTT-1506 VTT-1508
func TestQAItemQuestionOneNamedByAReplyIsToldTheQuestionsBeforeItAlone(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(fmt.Sprintf("broken off %v", broken), func(t *testing.T) {
			tb := qaiqOpen(t)
			dm, ada := tb.dial("dm"), tb.dial("ada")
			heads := tb.qaiqHeads()
			ada.ok(qaiqUse("pc-ash", "hook", "npc-near"))
			use := tb.waiting().GetUseId()
			tb.qaiqAnswer(ada, "xxx")
			tb.qaiqAnswer(ada, "pc-cor")
			named := len(tb.qaiqLog("pc-cor"))
			tb.qaiqFolds(qaiqParty...)
			if got := qaiqOffer(tb.waiting().GetQuestion()); got != "mike/ref echo/bag" {
				t.Errorf("offers %q", got)
			}
			tb.qaiqAnswer(ada, "ref")
			end, moved := "use_asked use_replied ability_used", fmt.Sprintf(qaiqTaken, "pc-cor")
			if broken {
				dm.ok(qareBreak(use))
				end, moved = "use_asked use_broken_off", ""
			} else {
				tb.qaiqAnswer(ada, "x")
			}
			log := tb.qaiqLog("pc-cor")
			if got := qaiqTold(log[heads["pc-cor"]:]); got != "use_asked use_replied use_asked question_closed" {
				t.Errorf("the one named by a reply is told %q", got)
			}
			if raw := qaiqRaw(t, log[heads["pc-cor"]:]); strings.Contains(raw, `"targetIds":["pc-cor`) ||
				strings.Contains(raw, "chosenTargetIds") {
				t.Errorf("the one named by a reply reads that it was: %s", raw)
			}
			tb.qaiqUnaware("pc-cor", log[named:], "hook", use)
			tb.qaiqSealed("pc-cor", log[heads["pc-cor"]:])
			for _, id := range []string{"pc-ash", "pc-dov"} {
				fresh := tb.qaiqLog(id)[heads[id]:]
				want := "use_asked use_replied use_asked use_replied use_asked use_replied " + end
				if got := qaiqTold(fresh); got != want {
					t.Errorf("the log of %s is told %q, want %q", id, got, want)
				}
				if got := qaiqMoved(fresh); got != moved {
					t.Errorf("the log of %s is sent %q, want %q", id, got, moved)
				}
			}
			if got := qaiqMoved(log[heads["pc-cor"]:]); got != moved {
				t.Errorf("the one robbed is sent %q, want %q", got, moved)
			}
			tb.qaiqFolds(qaiqParty...)
		})
	}
}

// VTT-1506 VTT-1508
func TestQAItemQuestionEachNamedByAReplyIsToldNoMoreFromThen(t *testing.T) {
	tb := qaiqOpen(t)
	ada := tb.dial("ada")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "chain", "npc-near"))
	for _, what := range []string{"pc-cor", "ref", "pc-dov", "ref"} {
		tb.qaiqAnswer(ada, what)
		tb.qaiqFolds(qaiqParty...)
	}
	const shared = "-pc-cor/ref +pc-ash/ref-2 -pc-dov/ref +pc-ash/ref-3"
	for id, want := range map[string]string{
		"pc-cor": "use_asked question_closed",
		"pc-dov": "use_asked use_replied use_asked use_replied use_asked question_closed",
	} {
		fresh := tb.qaiqLog(id)[heads[id]:]
		if got := qaiqTold(fresh); got != want {
			t.Errorf("the log of %s is told %q, want %q", id, got, want)
		}
		if got := qaiqMoved(fresh); got != shared {
			t.Errorf("the log of %s is sent %q, want %q", id, got, shared)
		}
		tb.qaiqSealed(id, fresh)
	}
}

// VTT-1506
func TestQAItemQuestionATheftBrokenOffIsNotToldToTheOneItWasOn(t *testing.T) {
	tb := qaiqOpen(t)
	dm, ada := tb.dial("dm"), tb.dial("ada")
	heads, before := tb.qaiqHeads(), tb.camp.Actors()
	for _, replies := range [][]string{{}, {"ref"}} {
		ada.ok(qaiqUse("pc-ash", "lift", "pc-cor"))
		use := tb.waiting().GetUseId()
		for _, r := range replies {
			tb.qaiqAnswer(ada, r)
		}
		dm.ok(qareBreak(use))
		fresh := tb.qaiqLog("pc-cor")[heads["pc-cor"]:]
		if len(fresh) != 0 {
			t.Errorf("after %v, the one it was on is sent %s", replies, qaiqRaw(t, fresh))
		}
		if got := qaiqTold(tb.qaiqLog("pc-dov")[heads["pc-dov"]:]); !strings.HasSuffix(got, "use_broken_off") {
			t.Errorf("one looking on is told %q", got)
		}
		tb.qaiqFolds(qaiqParty...)
	}
	for id, a := range tb.camp.Actors() {
		if !proto.Equal(a, before[id]) {
			t.Errorf("a use broken off changed %s", id)
		}
	}
}

// VTT-1506 VTT-1508
func TestQAItemQuestionOneRobbedAndAskedIsToldItsOwnQuestionAlone(t *testing.T) {
	tb := qaiqOpen(t)
	ada, dex := tb.dial("ada"), tb.dial("dex")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "bluff", "pc-cor"))
	use := tb.waiting().GetUseId()
	tb.qaiqAnswer(ada, "ref")
	tb.qaiqAnswer(dex, "delta")
	asked := tb.qaiqLog("pc-cor")
	told := qaiqTold(asked[heads["pc-cor"]:])
	if told != "use_asked use_replied" && told != "use_asked question_closed" {
		t.Errorf("the one robbed and asked is told %q", told)
	}
	tb.qaiqSealed("pc-cor", asked[heads["pc-cor"]:])
	if raw := qaiqRaw(t, asked[heads["pc-cor"]:]); strings.Contains(raw, "untold") ||
		strings.Contains(raw, "whiskey") {
		t.Errorf("the one robbed and asked reads %s", raw)
	}
	tb.qaiqAnswer(ada, "x")
	tb.qaiqUnaware("pc-cor", tb.qaiqLog("pc-cor")[len(asked):], "bluff", use)
	tb.qaiqFolds(qaiqParty...)
}

// VTT-1505
func TestQAItemQuestionGoesByWhoIsAskedNotByWhoSendsIt(t *testing.T) {
	tb := qaiqOpen(t)
	dm, ada := tb.dial("dm"), tb.dial("ada")
	for _, c := range []struct{ user, on, want string }{
		{"pc-ash", "pc-cor", "mike/ref echo/bag"}, {"pc-ash", "npc-near", "mike/ref echo/bag"},
		{"pc-ash", "pc-bay", ""}, {"npc-near", "pc-cor", "zulu/hid mike/ref echo/bag"},
		{"npc-near", "pc-bay", "zulu/hid mike/ref echo/bag"},
	} {
		dm.ok(qaiqUse(c.user, "lift", c.on))
		w := tb.waiting()
		if got := qaiqOffer(w.GetQuestion()); got != c.want {
			t.Errorf("%s on %s: offers %q, want %q", c.user, c.on, got, c.want)
		}
		if c.want == "" && w.GetQuestion().GetKind() != vttv1.Question_KIND_NUMBER {
			t.Errorf("%s on %s asks %v", c.user, c.on, w.GetQuestion())
		}
		for _, who := range []*qareConn{dm, ada} {
			if c.want == "" || who == ada && c.user != "pc-ash" {
				continue
			}
			bad := []string{"nobody", "use-lift"}
			if c.user == "pc-ash" {
				bad = append(bad, "hid")
			}
			for _, id := range bad {
				got := tb.refusal(who, id, qareReply(w.GetUseId(), qaiqGive(w.GetQuestion(), id)))
				if got != qaiqNotOffered {
					t.Errorf("%s on %s: %q is refused as %q", c.user, c.on, id, got)
				}
			}
			got := tb.refusal(who, "a number", qareReply(w.GetUseId(), qareNumber(w.GetQuestion(), 1)))
			if got != "This question asks for an item." {
				t.Errorf("another kind is refused as %q", got)
			}
		}
		dm.ok(qareBreak(w.GetUseId()))
	}
}

// VTT-1500 VTT-1501
func TestQAItemQuestionAUseCarriedOnAfterEachRestartEndsTheSame(t *testing.T) {
	type told struct{ offers, moved, state string }
	run := func(restart bool) told {
		tb := qaiqOpen(t)
		ada := tb.dial("ada")
		again := func() {
			if restart {
				tb.restart(qaiqRuleset(t))
				ada = tb.dial("ada")
			}
		}
		start := tb.head()
		ada.ok(qaiqUse("pc-ash", "barter", "pc-cor", "pc-dov"))
		var out told
		for _, pick := range []string{"ref", "ref", "x", "bag", "ref", "xxx"} {
			again()
			if q := tb.waiting().GetQuestion(); q.GetKind() == vttv1.Question_KIND_ITEM {
				out.offers += qaiqOffer(q) + "; "
			}
			if tb.waiting().GetQuestion().GetKind() == vttv1.Question_KIND_ITEM {
				tb.refusal(ada, "an item not offered", qareReply(tb.waiting().GetUseId(),
					qaiqGive(tb.waiting().GetQuestion(), "hid")))
			}
			tb.qaiqAnswer(ada, pick)
		}
		again()
		if tb.waiting() != nil {
			t.Fatalf("the use waits still: %v", tb.waiting().GetQuestion())
		}
		tb.qaiqFolds(qaiqParty...)
		out.moved = qaiqMoved(tb.after(start))
		for _, id := range qaiqParty {
			for _, ref := range []string{"ref", "ref-2", "ref-3", "bag", "bag-2", "hid"} {
				out.state += fmt.Sprintf("%s/%s=%v ", id, ref, qaiqShow(tb.camp.Actors()[id].GetReferences()[ref]))
			}
		}
		return out
	}
	kept, carried := run(false), run(true)
	if kept != carried {
		t.Errorf("carried on it ends as\n%+v\nwant\n%+v", carried, kept)
	}
	const offers = "mike/ref echo/bag; echo/bag echo/ref; mike/ref echo/bag; mike/ref echo/ref-2; "
	if kept.offers != offers {
		t.Errorf("the questions offer\n%q, want\n%q", kept.offers, offers)
	}
	for _, want := range []string{
		"pc-ash/ref=whiskey@zulu:2 ", "pc-ash/ref-2=whiskey@echo:4 ", "pc-ash/bag-2=xray@echo:23 ",
		"pc-ash/ref-3=- ", "pc-cor/ref=- ", "pc-cor/ref-2=- ", "pc-dov/ref=- ",
		"pc-dov/ref-2=whiskey@echo:6 ", "pc-dov/bag=- ",
	} {
		if !strings.Contains(kept.state, want) {
			t.Errorf("the use leaves %q, want %q in it", kept.state, want)
		}
	}
}

func qaiqShow(r *vttv1.Reference) string {
	if r == nil {
		return "-"
	}
	return fmt.Sprintf("%s@%s%s:%d", r.GetEntryId(), r.GetPlace(), r.GetState(), r.GetTally())
}

// VTT-1501 VTT-1505
func TestQAItemQuestionNothingTheDMDoesBetweenChangesWhatWasChosen(t *testing.T) {
	tb := qaiqOpen(t)
	dm := tb.dial("dm")
	dm.ok(qaiqUse("npc-near", "lift", "pc-cor"))
	heads := tb.qaiqHeads()
	use := tb.waiting().GetUseId()
	change := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ChangeReference{
		ChangeReference: &vttv1.ChangeReference{
			ActorId: "pc-cor", ReferenceId: "hid", Place: "echo", Tally: proto.Int32(1),
		},
	}}
	drop := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveReference{
		RemoveReference: &vttv1.RemoveReference{ActorId: "pc-cor", ReferenceId: "hid"},
	}}
	for _, pick := range []string{"hid", "x"} {
		for what, cmd := range map[string]*vttv1.ClientCommand{"a change": change, "a removal": drop} {
			if got := tb.refusal(dm, what, cmd); got != engine.ErrWaiting.Error() {
				t.Errorf("%s while the table waits is refused as %q", what, got)
			}
		}
		tb.qaiqAnswer(dm, pick)
		if pick == "hid" {
			dm.ok(qareGrant("npc-near", tb.pid["ada"], qareParty))
			if got := qaiqTold(tb.qaiqLog("npc-near")); got != "use_asked" {
				t.Errorf("its user's log, opened while it waits, is told %q", got)
			}
			tb.qaiqFolds("npc-near")
		}
	}
	if got := tb.camp.Actors()["npc-near"].GetReferences()["hid-2"]; got.GetEntryId() != "yankee" ||
		got.GetPlace() != "echo" || got.GetTally() != 43 {
		t.Errorf("the one who took it holds %v", got)
	}
	tb.qaiqUnaware("pc-cor", tb.qaiqLog("pc-cor")[heads["pc-cor"]:], "lift", use)
	tb.qaiqFolds(append([]string{"npc-near"}, qaiqParty...)...)
}

// VTT-1506
func TestQAItemQuestionALogOpenedOntoATheftOfItsOwnerIsNotToldIt(t *testing.T) {
	tb := qaiqOpen(t)
	dm, ada := tb.dial("dm"), tb.dial("ada")
	ada.ok(qaiqUse("pc-ash", "lift", "npc-near"))
	use := tb.waiting().GetUseId()
	dm.ok(qareGrant("npc-near", tb.pid["dex"], qareParty))
	tb.qaiqFolds("npc-near")
	tb.qaiqAnswer(ada, "ref")
	tb.qaiqAnswer(ada, "x")
	log := tb.qaiqLog("npc-near")
	if len(log) == 0 {
		t.Fatal("the one robbed has no log")
	}
	if got := qaiqTold(log); got != "" || strings.Contains(qaiqRaw(t, log), use) {
		t.Errorf("the one robbed is told %q", got)
	}
	if got := qaiqMoved(log); got != "-npc-near/ref +pc-ash/ref-2" {
		t.Errorf("the one robbed is sent %q", got)
	}
	tb.qaiqFolds(append([]string{"npc-near"}, qaiqParty...)...)
}

// VTT-1508
func TestQAItemQuestionWhatTheTargetIsOfferedIsInItsLogAlone(t *testing.T) {
	tb := qaiqOpen(t)
	ada, dex := tb.dial("ada"), tb.dial("dex")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "offer", "pc-cor"))
	if got := qaiqOffer(tb.waiting().GetQuestion()); got != "mike/ref echo/bag" {
		t.Errorf("another's sheet is offered as %q", got)
	}
	tb.qaiqAnswer(dex, "ref")
	tb.qaiqAnswer(ada, "x")
	for _, id := range []string{"pc-ash", "pc-dov", "pc-cor"} {
		fresh := tb.qaiqLog(id)[heads[id]:]
		if got := qaiqTold(fresh); got != qaiqTwice {
			t.Errorf("the log of %s is told %q", id, got)
		}
		if id != "pc-cor" {
			tb.qaiqSealed(id, fresh)
			continue
		}
		q, g := fresh[0].GetUseAsked().GetQuestion(), fresh[1].GetUseReplied().GetGiven()
		if qaiqOffer(q) != "mike/ref echo/bag" || q.GetSheetActorId() != "pc-ash" ||
			g.GetReferenceId() != "ref" || !slices.Equal(g.GetChosenNames(), []string{"The whiskey"}) {
			t.Errorf("the one asked is told %v and %v", q, g)
		}
	}
	tb.qaiqFolds(qaiqParty...)
}

// VTT-1506 VTT-1508
func TestQAItemQuestionANoticedUseOnOneChosenIsToldAsAnyUse(t *testing.T) {
	tb := qaiqOpen(t)
	ada := tb.dial("ada")
	heads := tb.qaiqHeads()
	ada.ok(qaiqUse("pc-ash", "tug", "npc-near"))
	tb.qaiqAnswer(ada, "pc-cor")
	tb.qaiqAnswer(ada, "bag")
	fresh := tb.qaiqLog("pc-cor")[heads["pc-cor"]:]
	if got := qaiqTold(fresh); got != qaiqTwice {
		t.Errorf("the one chosen is told %q, want %q", got, qaiqTwice)
	}
	tb.qaiqSealed("pc-cor", fresh)
	tb.qaiqFolds(qaiqParty...)
}

// VTT-1506
func TestQAItemQuestionOneRobbedByAnUnseenHandIsSentItsSheetAlone(t *testing.T) {
	tb := qaiqOpen(t)
	dm, bo := tb.dial("dm"), tb.dial("bo")
	heads := tb.qaiqHeads()
	dm.ok(qaiqUse("npc-near", "lift", "pc-bay"))
	use := tb.waiting().GetUseId()
	tb.qaiqAnswer(dm, "hid")
	tb.qaiqAnswer(dm, "x")
	tb.settle(dm, bo)
	fresh := tb.qaiqLog("pc-bay")[heads["pc-bay"]:]
	tb.qaiqUnaware("pc-bay", fresh, "lift", use)
	if got := qaiqMoved(fresh); got != "-pc-bay/hid" {
		t.Errorf("the one robbed is sent %q", got)
	}
	for _, raw := range []string{qaiqRaw(t, fresh), qaiqRaw(t, bo.events())} {
		if strings.Contains(raw, "npc-near") || strings.Contains(raw, use) {
			t.Errorf("the one robbed is sent the one who did it: %s", raw)
		}
	}
	tb.qaiqFolds(qaiqParty...)
}
