package gateway_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func (c *qareConn) asked(use string) []*vttv1.UseAsked {
	var out []*vttv1.UseAsked
	for _, e := range c.events() {
		if a := e.GetUseAsked(); a != nil && a.GetUseId() == use {
			out = append(out, a)
		}
	}
	return out
}

// told answers the kinds a connection was sent of one use, in order.
func (c *qareConn) told(use string) string {
	var out []string
	for _, e := range c.events() {
		if e.GetUseAsked().GetUseId() == use || e.GetUseReplied().GetUseId() == use ||
			e.GetUseBrokenOff().GetUseId() == use ||
			e.GetQuestionClosed().GetUseId() == use ||
			e.GetAbilityUsed().GetUseId() == use {
			out = append(out, qareKind(e))
		}
	}
	return strings.Join(out, " ")
}

// raw is all a connection was sent, its requests' results among it.
func (c *qareConn) raw(t *testing.T) string {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	for _, f := range c.in {
		j, err := protojson.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(j)
		b.WriteByte('\n')
	}
	return b.String()
}

// figure tells whether a connection was sent the number as a field's value.
// protojson may write a space after a colon.
func (c *qareConn) figure(t *testing.T, n int) bool {
	t.Helper()
	return regexp.MustCompile(fmt.Sprintf(`:\s*%d\b`, n)).MatchString(c.raw(t))
}

func qareOne(t *testing.T, c *qareConn, use string) *vttv1.Question {
	t.Helper()
	got := c.asked(use)
	if len(got) != 1 {
		t.Fatalf("%s was sent the question %d times", c.who, len(got))
	}
	return got[0].GetQuestion()
}

func qareSorted(ids []string) string {
	ids = append([]string(nil), ids...)
	sort.Strings(ids)
	return strings.Join(ids, " ")
}

func (tb *qareTable) room() (dm, agent, ada, dex, bo, cleo *qareConn) {
	tb.t.Helper()
	dm, agent, ada = tb.dial("dm"), tb.dial("agent"), tb.dial("ada")
	dex, bo, cleo = tb.dial("dex"), tb.dial("bo"), tb.dial("cleo")
	cleo.ok(qarePerch("pc-cor"))
	tb.settle(dm, agent, ada, dex, bo, cleo)
	return dm, agent, ada, dex, bo, cleo
}

// VTT-1453 VTT-1454 VTT-1455
func TestQAREABoundReadFromACreatureIsTheDMsAlone(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, q := tb.ask(dm, "npc-near", "hush", "pc-ash")
	tb.settle(dm, agent, ada, dex, bo, cleo)
	for _, c := range []*qareConn{dm, agent} {
		got := qareOne(t, c, use)
		if got.GetAtMost().GetValue() != qareNear ||
			len(got.GetAtMost().GetOperands()) != 1 {
			t.Errorf("%s holds the bound %v", c.who, got.GetAtMost())
		}
		if !c.figure(t, qareNear) {
			t.Errorf("%s was not sent npc-near's %d", c.who, qareNear)
		}
	}
	for _, c := range []*qareConn{ada, dex, cleo} {
		got := qareOne(t, c, use)
		if got.GetAtMost() != nil || got.GetWording() != q.GetWording() ||
			got.GetAskedActorId() != "npc-near" {
			t.Errorf("%s holds %v", c.who, got)
		}
		if got.GetAtLeast() == nil {
			t.Errorf("%s lacks the bound that reads no sheet", c.who)
		}
		words := c.send(qareReply(use, qareNumber(q, qareNear+1))).GetError()
		if strings.Contains(words, fmt.Sprint(qareNear)) {
			t.Errorf("%s is told %q", c.who, words)
		}
		if c.figure(t, qareNear) {
			t.Errorf("%s was sent npc-near's %d", c.who, qareNear)
		}
	}
	if got := bo.told(use); got != "" {
		t.Errorf("bo was sent %q", got)
	}
	dm.ok(qareReply(use, qareNumber(q, 5)))
	tb.settle(dm, agent, ada, dex, bo, cleo)
	for _, c := range []*qareConn{dm, agent, ada, dex, cleo} {
		if got := c.told(use); got != "use_asked use_replied ability_used" {
			t.Errorf("%s was sent %q", c.who, got)
		}
		if qareFold(t, c).Waiting != nil {
			t.Errorf("%s still holds the question", c.who)
		}
	}
	if got := bo.told(use); got != "" {
		t.Errorf("bo was sent %q", got)
	}
}

// VTT-1454
func TestQAREABudgetReadFromACreatureIsSentToTheOneAsked(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	tb.settle(dm, agent, ada, dex, bo, cleo)
	if got := qareOne(t, ada, use); !proto.Equal(got.GetBudget(), q.GetBudget()) ||
		len(got.GetOptions()) != 3 {
		t.Errorf("ada holds %v, want all of %v", got, q)
	}
	for _, c := range []*qareConn{dex, cleo} {
		if got := qareOne(t, c, use); got.GetBudget() != nil {
			t.Errorf("%s holds the budget %v", c.who, got.GetBudget())
		}
	}
	// ada's other window turns to a log that is not the one asked.
	other := tb.dialAt("ada", "&after=0&log=pc-dov")
	tb.settle(dm, other)
	if got := qareOne(t, other, use); got.GetBudget() != nil {
		t.Errorf("pc-dov's log holds the budget %v", got.GetBudget())
	}
	if dex.figure(t, qareNear) || !dm.figure(t, qareNear) {
		t.Error("dex was sent npc-near's figure")
	}
	dm.ok(qareBreak(use))
	tb.settle(dm, ada, dex, bo, other)
	for _, c := range []*qareConn{ada, dex, other} {
		if got := c.told(use); got != "use_asked use_broken_off" {
			t.Errorf("%s was sent %q", c.who, got)
		}
	}
	if got := bo.told(use); got != "" {
		t.Errorf("bo was sent %q", got)
	}
}

// VTT-1454 VTT-1445
func TestQAREOptionsBehindACreaturesFigureAreWithheld(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	for _, r := range []struct {
		caster, ability, target, label, name string
		asked                                *qareConn
	}{
		{"npc-near", "guarded", "pc-ash", "sierra", "Sierra gate", nil},
		{"pc-ash", "relay", "npc-near", "alfa", "Alfa way", ada},
	} {
		use, q := tb.ask(dm, r.caster, r.ability, r.target)
		tb.settle(dm, agent, ada, dex, bo, cleo)
		if len(q.GetOptions()) != 2 || len(q.GetConditions()) != 1 {
			t.Fatalf("the log's question is %v", q)
		}
		for _, c := range []*qareConn{ada, dex, cleo} {
			got := qareOne(t, c, use)
			if c == r.asked {
				if len(got.GetOptions()) != 2 {
					t.Errorf("%s is asked and holds %v", c.who, got)
				}
				continue
			}
			if len(got.GetOptions()) != 0 || len(got.GetConditions()) != 0 {
				t.Errorf("%s holds %v", c.who, got)
			}
			if strings.Contains(c.raw(t), r.name) {
				t.Errorf("%s was sent %q before it was chosen", c.who, r.name)
			}
		}
		dm.ok(qareReply(use, qareOption(q, r.label)))
		if w := tb.waiting(); w != nil {
			dm.ok(qareBreak(use))
		}
		tb.settle(dm, agent, ada, dex, bo, cleo)
		for _, c := range []*qareConn{ada, dex, cleo} {
			found := false
			for _, e := range c.events() {
				if g := e.GetUseReplied(); g.GetUseId() == use {
					found = strings.Join(g.GetGiven().GetChosenNames(), "|") == r.name
				}
			}
			if !found {
				t.Errorf("%s was not told that %q was chosen", c.who, r.name)
			}
		}
	}
}

// VTT-1454: a party member's figure is withheld from no log that sees it.
func TestQAREABoundReadFromAPartyMemberIsSent(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, _ := tb.ask(dm, "pc-ash", "hush", "npc-pet")
	tb.settle(dm, agent, ada, dex, bo, cleo)
	for _, c := range []*qareConn{ada, dex, cleo} {
		if got := qareOne(t, c, use); got.GetAtMost().GetValue() != 10 {
			t.Errorf("%s holds %v", c.who, got)
		}
	}
}

// VTT-1464 VTT-1467 VTT-1468
func TestQAREATargetIsOfferedAndTakenBySight(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, q := tb.ask(ada, "pc-ash", "reach", "npc-near")
	const want = "npc-pet pc-cor pc-dov"
	tb.settle(dm, agent, ada, dex, bo, cleo)
	for _, c := range []*qareConn{dm, agent, ada} {
		if got := qareSorted(qareOne(t, c, use).GetTargetIds()); got != want {
			t.Errorf("%s holds the offered %q, want %q", c.who, got, want)
		}
	}
	for _, c := range []*qareConn{dex, cleo} {
		if got := qareOne(t, c, use).GetTargetIds(); len(got) != 0 {
			t.Errorf("%s holds the offered %v", c.who, got)
		}
	}
	for _, c := range []*qareConn{ada, dm} {
		ghost := tb.refusal(c, "a ghost", qareReply(use, qareTarget(q, "npc-ghost")))
		far := tb.refusal(c, "one unseen", qareReply(use, qareTarget(q, "npc-far")))
		bay := tb.refusal(c, "a party member unseen",
			qareReply(use, qareTarget(q, "pc-bay")))
		off := tb.refusal(c, "one off the board",
			qareReply(use, qareTarget(q, "npc-off")))
		t.Logf("%s: ghost %q, unseen %q", c.who, ghost, far)
		for id, got := range map[string]string{
			"npc-far": far, "pc-bay": bay, "npc-off": off,
		} {
			if got != strings.ReplaceAll(ghost, "npc-ghost", id) {
				t.Errorf("%s: %s answered %q, a ghost %q", c.who, id, got, ghost)
			}
		}
		for _, id := range []string{"pc-ash", "npc-near", ""} {
			t.Logf("%s: %q: %s", c.who, id, tb.refusal(c, "not among the others",
				qareReply(use, qareTarget(q, id))))
		}
	}
	before := tb.grain("npc-pet")
	ada.ok(qareReply(use, qareTarget(q, "npc-pet")))
	if got := tb.grain("npc-pet"); got != before+1 {
		t.Errorf("grain %d, want %d", got, before+1)
	}
}

// VTT-1455 VTT-1453 VTT-1467
func TestQAREALogIsToldTheEndWhenTheChosenTargetIsUnseen(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, q := tb.ask(dm, "npc-near", "chase", "pc-ash")
	if !strings.Contains(qareSorted(q.GetTargetIds()), "npc-far") {
		t.Fatalf("a creature is offered %v", q.GetTargetIds())
	}
	dm.ok(qareReply(use, qareTarget(q, "npc-far")))
	next := tb.waiting()
	if got := next.GetSoFar().GetChosenTargetIds(); len(got) != 1 ||
		got[0] != "npc-far" {
		t.Errorf("the second question names the chosen %v", got)
	}
	tb.settle(dm, agent, ada, dex, bo, cleo)
	seers := []*qareConn{ada, dex, cleo}
	for _, c := range seers {
		if got := c.told(use); got != "use_asked use_replied" &&
			got != "use_asked question_closed" {
			t.Errorf("%s was sent %q", c.who, got)
		}
		if qareFold(t, c).Waiting != nil {
			t.Errorf("%s still holds a question", c.who)
		}
	}
	dm.ok(qareReply(use, qareNumber(next.GetQuestion(), 2)))
	tb.settle(dm, agent, ada, dex, bo, cleo)
	for _, c := range seers {
		if got := c.told(use); strings.Contains(got, "ability_used") ||
			strings.Count(got, "use_") != strings.Count("use_asked use_replied",
				"use_") {
			t.Errorf("%s was sent %q at the end", c.who, got)
		}
		if strings.Contains(c.raw(t), "npc-far") {
			t.Errorf("%s was told of npc-far", c.who)
		}
		qareFold(t, c)
	}
	if got := bo.told(use); got != "" {
		t.Errorf("bo was sent %q", got)
	}
	if got := agent.told(use); got !=
		"use_asked use_replied use_asked use_replied ability_used" {
		t.Errorf("agent was sent %q", got)
	}
}

// VTT-1446
func TestQAREATargetInputWithNobodyInReachAsksNothing(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	bo := tb.dial("bo")
	from := tb.head()
	bo.ok(qareUse("pc-bay", "nigh", "npc-far"))
	got := tb.after(from)
	if qareKinds(got) != "ruleset_named ability_used" || tb.waiting() != nil {
		t.Errorf("appended %q", qareKinds(got))
	}
}

// VTT-1511 VTT-1461
func TestQAREALateOrReturningWindowHoldsTheOpenQuestion(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, agent, ada, dex, bo, cleo := tb.room()
	use, q := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	tb.settle(dm, agent, ada, dex, bo, cleo)
	live := ada.events()
	cut := live[len(live)-1].GetSequence()
	_ = ada.ws.CloseNow()
	late, spect := tb.dial("ada"), tb.dial("cleo")
	spect.ok(qarePerch("pc-ash"))
	back := tb.dialAt("ada", fmt.Sprintf("&log=pc-ash&after=%d", cut))
	behind := tb.dialAt("bo", "&after=0")
	tb.settle(dm, late, spect, back, behind)
	for _, c := range []*qareConn{late, spect} {
		if !proto.Equal(qareOne(t, c, use), qareOne(t, ada, use)) {
			t.Errorf("%s late holds another question", c.who)
		}
		if qareFold(t, c).Waiting.GetUseId() != use {
			t.Errorf("%s late folds to no open question", c.who)
		}
	}
	if n := len(back.asked(use)); n != 0 {
		t.Errorf("a window that held the question was sent it %d times more", n)
	}
	if behind.told(use) != "" {
		t.Errorf("bo was sent %q", behind.told(use))
	}
	late.ok(qareReply(use, qareSeveral(q, "papa")))
	tb.settle(dm, late, back, spect)
	if got := back.told(use); got != "use_replied ability_used" {
		t.Errorf("the returning window was sent %q", got)
	}
	after := tb.dial("dex")
	tb.settle(dm, after)
	if qareFold(t, after).Waiting != nil {
		t.Error("a window opened after the end holds the question")
	}
}

// VTT-1453 VTT-1511
func TestQAREACharacterMadeMidQuestionIsToldItOnlyInSight(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, _, _, _, _, cleo := tb.room()
	use, _ := tb.ask(dm, "npc-near", "haggle", "pc-ash")
	dm.ok(qareGrant("npc-pet", tb.pid["cleo"], qareParty))
	pet := tb.dialAt("cleo", "&after=0&log=npc-pet")
	dm.ok(qareGrant("npc-far", tb.pid["cleo"], qareParty))
	far := tb.dialAt("cleo", "&after=0&log=npc-far")
	tb.settle(dm, pet, far, cleo)
	if got := qareOne(t, pet, use); got.GetBudget() != nil {
		t.Errorf("npc-pet's log holds the budget %v", got.GetBudget())
	}
	if qareFold(t, pet).Waiting.GetUseId() != use {
		t.Error("npc-pet's log does not fold to the question")
	}
	if got := far.told(use); got != "" {
		t.Errorf("npc-far's log was sent %q", got)
	}
	qareFold(t, far)
}

// VTT-1455 VTT-1511
func TestQAREALogPausedOverTheEndIsToldItWhenItResumes(t *testing.T) {
	for _, again := range []bool{false, true} {
		t.Run(fmt.Sprintf("another open %v", again), func(t *testing.T) {
			tb := qareOpen(t, qareRuleset(t))
			dm, dex := tb.dial("dm"), tb.dial("dex")
			use, _ := tb.ask(dm, "npc-near", "haggle", "pc-ash")
			tb.settle(dm, dex)
			qareOne(t, dex, use)
			dm.ok(qareRevoke("pc-cor", tb.pid["dex"]))
			dm.ok(qareGrant("pc-cor", tb.pid["dm"], qareOther))
			dm.ok(qareBreak(use))
			second := ""
			if again {
				second, _ = tb.ask(dm, "npc-near", "haggle", "pc-ash")
			}
			dm.ok(qareRevoke("pc-cor", tb.pid["dm"]))
			dm.ok(qareGrant("pc-cor", tb.pid["dex"], qareParty))
			late := tb.dial("dex")
			tb.settle(dm, late)
			if got := late.told(use); got != "use_asked question_closed" {
				t.Errorf("the log was sent %q of the first use", got)
			}
			if got := qareFold(t, late).Waiting.GetUseId(); got != second {
				t.Errorf("the log holds %q, want %q", got, second)
			}
			for _, e := range late.events() {
				if e.GetQuestionClosed() != nil && e.GetEventId() != "" {
					t.Error("question_closed carries an event id")
				}
			}
		})
	}
}

// VTT-1468 VTT-1448
func TestQAREACreatureGivenAwayIsOfferedOnlyWhomItPerceives(t *testing.T) {
	tb := qareOpen(t, qareRuleset(t))
	dm, _, _, _, _, cleo := tb.room()
	use, q := tb.ask(dm, "npc-near", "reach", "pc-ash")
	if !strings.Contains(qareSorted(q.GetTargetIds()), "npc-far") {
		t.Fatalf("a creature is offered %v", q.GetTargetIds())
	}
	dm.ok(qareGrant("npc-near", tb.pid["cleo"], qareParty))
	mine := tb.dialAt("cleo", "&after=0&log=npc-near")
	tb.settle(dm, mine, cleo)
	got := qareOne(t, mine, use).GetTargetIds()
	if s := qareSorted(got); s != "npc-pet pc-cor pc-dov" {
		t.Errorf("npc-near's log is offered %q", s)
	}
	if strings.Contains(mine.raw(t), "npc-far") {
		t.Error("npc-near's log names npc-far")
	}
	for _, c := range []*qareConn{mine, dm} {
		ghost := tb.refusal(c, "a ghost", qareReply(use, qareTarget(q, "npc-ghost")))
		far := tb.refusal(c, "one unseen", qareReply(use, qareTarget(q, "npc-far")))
		if far != strings.ReplaceAll(ghost, "npc-ghost", "npc-far") {
			t.Errorf("%s: unseen %q, ghost %q", c.who, far, ghost)
		}
	}
	mine.ok(qareReply(use, qareTarget(q, "npc-pet")))
}

// VTT-1448: a ruleset that changed tells a player not asked nothing more.
func TestQAREAChangedRulesetTellsAPlayerNotAskedNothing(t *testing.T) {
	first := qareRuleset(t)
	for name, rs := range map[string]*rules.Ruleset{
		"another version": qareLoad(t, qareFiles("2")), "none": nil,
	} {
		t.Run(name, func(t *testing.T) {
			tb := qareOpen(t, first)
			tb.restart(rs)
			some := &vttv1.Given{Ordinal: 1}
			want := tb.refusal(tb.dial("dex"), "no question", qareReply("x", some))
			tb.restart(first)
			use, q := tb.ask(tb.dial("dm"), "npc-near", "haggle", "pc-ash")
			tb.restart(rs)
			got := tb.refusal(tb.dial("dex"), "another's question",
				qareReply(use, qareSeveral(q)))
			if got != want {
				t.Errorf("dex is told %q, and %q with none open", got, want)
			}
		})
	}
}

// qareTeams sorts the ruleset by team; lure asks its target for a target.
func qareTeams(t *testing.T) *rules.Ruleset {
	t.Helper()
	files := qareFiles("1")
	files["ruleset.json"] = strings.Replace(files["ruleset.json"],
		`"format_version"`, `"aim_by_team": true, "format_version"`, 1)
	files["abilities/lure.json"] = strings.NewReplacer(
		`"reach"`, `"lure"`, `"ask": "caster"`, `"ask": "target"`).
		Replace(files["abilities/reach.json"])
	for name, body := range files {
		if !strings.HasPrefix(name, "abilities/") {
			continue
		}
		body = strings.Replace(body, `"targeting"`,
			`"aim_at": ["own_team", "allied", "neutral", "enemy"], "targeting"`, 1)
		body = strings.Replace(body, `"among": "others"`,
			`"among": "others", "aim_at": ["enemy"]`, 1)
		if !json.Valid([]byte(body)) {
			t.Fatalf("%s is no JSON", name)
		}
		files[name] = body
	}
	return qareLoad(t, files)
}

func qareTeamTable(t *testing.T) *qareTable {
	t.Helper()
	tb := qareOpen(t, qareTeams(t))
	neutral := vttv1.Stance_STANCE_NEUTRAL
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{
		TeamAdded: &vttv1.TeamAdded{TeamId: "locals", Name: "Locals",
			Stances: []*vttv1.TeamStance{{TeamId: "crew", Stance: neutral},
				{TeamId: "rivals", Stance: neutral}}}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
		ActorAdded: &vttv1.ActorAdded{
			Actor: qareActor("npc-loc", qareOther, 1, "locals")}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
		TokenPlaced: &vttv1.TokenPlaced{
			TokenId: "tok-npc-loc", SceneId: qareScene, ActorId: "npc-loc",
			Position: &vttv1.GridPosition{X: 4, Y: 3}}}})
	tb.put(&vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{
		ReferenceAdded: &vttv1.ReferenceAdded{ActorId: "npc-near",
			ReferenceId: "lure", Reference: &vttv1.Reference{
				EntryId: "lure", Place: "november", State: "ready"}}}})
	return tb
}

// VTT-1469 VTT-1470 VTT-1468
func TestQAREATargetIsOfferedByTeamAsItsAskerMayBeTold(t *testing.T) {
	t.Run("a player's on the user's team", func(t *testing.T) {
		tb := qareTeamTable(t)
		dm, ada := tb.dial("dm"), tb.dial("ada")
		use, q := tb.ask(ada, "pc-ash", "reach", "npc-near")
		if got := qareSorted(q.GetTargetIds()); got != "npc-loc npc-pet" {
			t.Errorf("offered %q", got)
		}
		words := tb.refusal(ada, "one of the own team",
			qareReply(use, qareTarget(q, "pc-cor")))
		t.Logf("own team: %s", words)
		t.Logf("dm, neutral: %s", tb.refusal(dm, "one not in aim_at",
			qareReply(use, qareTarget(q, "npc-loc"))))
		ada.ok(qareReply(use, qareTarget(q, "npc-loc")))
	})
	t.Run("a creature", func(t *testing.T) {
		tb := qareTeamTable(t)
		dm := tb.dial("dm")
		use, q := tb.ask(dm, "npc-near", "reach", "pc-ash")
		if got := qareSorted(q.GetTargetIds()); got != "pc-bay pc-cor pc-dov" {
			t.Errorf("offered %q", got)
		}
		tb.refusal(dm, "one neutral", qareReply(use, qareTarget(q, "npc-loc")))
		tb.refusal(dm, "one of the own team", qareReply(use, qareTarget(q, "npc-pet")))
		dm.ok(qareReply(use, qareTarget(q, "pc-bay")))
	})
	t.Run("a player's on another team", func(t *testing.T) {
		tb := qareTeamTable(t)
		dm, ada := tb.dial("dm"), tb.dial("ada")
		const want = "npc-loc npc-pet pc-cor pc-dov"
		for _, id := range strings.Fields(want) {
			use, q := tb.ask(dm, "npc-near", "lure", "pc-ash")
			if got := qareSorted(q.GetTargetIds()); got != want {
				t.Errorf("offered %q, want %q", got, want)
			}
			ada.ok(qareReply(use, qareTarget(q, id)))
		}
	})
}

// VTT-1448
func TestQAREEachTargetOfAUseIsAskedInItsOwnLap(t *testing.T) {
	files := qareFiles("1")
	files["abilities/shout.json"] = strings.Replace(files["abilities/shout.json"],
		`"max_targets": 1`, `"max_targets": 2`, 1)
	tb := qareOpen(t, qareLoad(t, files))
	dm, ada, dex := tb.dial("dm"), tb.dial("ada"), tb.dial("dex")
	cmd := qareUse("npc-near", "shout", "pc-ash")
	cmd.GetUseAbility().TargetIds = []string{"pc-ash", "pc-cor"}
	dm.ok(cmd)
	w := tb.waiting()
	use, q := w.GetUseId(), w.GetQuestion()
	if q.GetAskedActorId() != "pc-ash" || q.GetAboutTargetId() != "pc-ash" {
		t.Fatalf("the first question is %v", q)
	}
	tb.refusal(dex, "ada's question", qareReply(use, qareText(q, "one")))
	ada.ok(qareReply(use, qareText(q, "one")))
	q = tb.waiting().GetQuestion()
	if q.GetAskedActorId() != "pc-cor" || q.GetAboutTargetId() != "pc-cor" {
		t.Fatalf("the second question is %v", q)
	}
	tb.refusal(ada, "dex's question", qareReply(use, qareText(q, "two")))
	dex.ok(qareReply(use, qareText(q, "two")))
	if tb.waiting() != nil || tb.grain("pc-ash") != 11 || tb.grain("pc-cor") != 11 {
		t.Errorf("waiting %v, grain %d and %d", tb.waiting(), tb.grain("pc-ash"),
			tb.grain("pc-cor"))
	}
}
