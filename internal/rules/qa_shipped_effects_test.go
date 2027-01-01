package rules_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qaseStr    = 4
	qaseDex    = 3
	qaseCon    = 2
	qaseRef    = 12
	qaseBase   = 11
	qaseSure   = 15
	qaseDraw   = "draw-weapon"
	qaseDisarm = "disarm"
	qaseStrike = "longsword-strike"
	qaseMend   = "rally"
	qaseWield  = "wielded"
	qaseWorn   = "worn"
	qaseCarry  = "carried"
	qasePocket = "satchel"
	qaseFlask  = "firewater"
	qaseNoPick = "That is not one of the choices."
)

// qaseSeats is who stands where: india alone is two squares from alpha.
var qaseSeats = []struct {
	id, team string
	x, y     int32
	guest    bool
}{
	{"alpha", "us", 1, 1, false},
	{"bravo", "foes", 2, 1, true},
	{"carol", "us", 1, 2, false},
	{"delta", "others", 2, 2, true},
	{"hotel", "friends", 0, 1, true},
	{"india", "foes", 3, 1, true},
	{"julia", "us", 1, 1, false},
}

type qaseRoller struct {
	d20, die int
	calls    [][2]int
}

func (r *qaseRoller) Roll(n, sides int) ([]int, int) {
	r.calls = append(r.calls, [2]int{n, sides})
	face := r.die
	if sides == 20 {
		face = r.d20
	}
	res := make([]int, n)
	for i := range res {
		res[i] = face
	}
	return res, n * face
}

// qasePool is the struck resource's key, its buffer's, and the conditions its
// thresholds apply at half and at nothing left.
func qasePool(t *testing.T, rs *rules.Ruleset) (string, string, string, string) {
	t.Helper()
	for _, p := range rs.Properties {
		if p.Resource != nil && p.Resource.Buffer != "" && len(p.Resource.Thresholds) == 2 {
			th := p.Resource.Thresholds
			return p.Key, p.Resource.Buffer, th[0].ApplyCondition, th[1].ApplyCondition
		}
	}
	t.Fatal("no resource with a buffer and two thresholds")
	return "", "", "", ""
}

type qaseSheet struct {
	refs  qfxRefs
	pools map[string]*vttv1.Resource
}

func qasePowers(rs *rules.Ruleset, refs qfxRefs) qfxRefs {
	out := qfxRefs{}
	place := ""
	for _, p := range rs.Places {
		if p.Abilities {
			place = p.Key
		}
	}
	for id := range rs.Compiled {
		out[id] = &vttv1.Reference{EntryId: id, Place: place}
	}
	maps.Copy(out, refs)
	return out
}

func qaseState(t *testing.T, rs *rules.Ruleset, sheets map[string]qaseSheet) *engine.State {
	t.Helper()
	enemy, allied := vttv1.Stance_STANCE_ENEMY, vttv1.Stance_STANCE_ALLIED
	neutral := vttv1.Stance_STANCE_NEUTRAL
	to := func(id string, s vttv1.Stance) *vttv1.TeamStance {
		return &vttv1.TeamStance{TeamId: id, Stance: s}
	}
	envs := []*vttv1.Envelope{{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{SceneId: "scene", Name: "Scene", GridWidth: 9, GridHeight: 9},
	}}}
	for _, team := range []*vttv1.TeamAdded{
		{TeamId: "us", Name: "Us"},
		{TeamId: "foes", Name: "Foes", Stances: []*vttv1.TeamStance{to("us", enemy)}},
		{TeamId: "others", Name: "Others", Stances: []*vttv1.TeamStance{to("us", neutral), to("foes", neutral)}},
		{TeamId: "friends", Name: "Friends", Stances: []*vttv1.TeamStance{
			to("us", allied), to("foes", enemy), to("others", neutral),
		}},
	} {
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_TeamAdded{TeamAdded: team}})
	}
	first := slices.IndexFunc(rs.Properties, func(p rules.Property) bool { return p.Resource != nil })
	pool := rs.Properties[first].Key
	for _, s := range qaseSeats {
		kind := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
		if s.guest {
			kind = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
		}
		sheet := sheets[s.id]
		pools := sheet.pools
		if pools == nil {
			pools = map[string]*vttv1.Resource{pool: {Current: 20, Max: 20}}
		}
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
				ActorId: s.id, Name: s.id, Kind: kind, TeamId: s.team,
				Attributes: map[string]int32{
					"str": qaseStr, "dex": qaseDex, "con": qaseCon, "base_ac": qaseBase,
					"fort": 10, "ref": qaseRef, "will": 10,
				},
				Resources: pools, References: qasePowers(rs, sheet.refs),
			}},
		}}, &vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "token-" + s.id, SceneId: "scene", ActorId: s.id,
				Position: &vttv1.GridPosition{X: s.x, Y: s.y},
			},
		}})
	}
	st := engine.NewState()
	qfxFold(t, st, envs)
	qfxCheckSheets(t, rs, st)
	return st
}

// qaseGame plays uses one after the other on a state each batch is folded into.
type qaseGame struct {
	t    *testing.T
	rs   *rules.Ruleset
	st   *engine.State
	rng  *qaseRoller
	sees rules.Sees
	last []*vttv1.Envelope
}

func qaseGameOf(t *testing.T, rs *rules.Ruleset, sheets map[string]qaseSheet) *qaseGame {
	t.Helper()
	return &qaseGame{t: t, rs: rs, st: qaseState(t, rs, sheets), rng: &qaseRoller{d20: qaseSure, die: 1}}
}

func (g *qaseGame) take(batch []*vttv1.Envelope) {
	g.t.Helper()
	for _, env := range batch {
		if a := env.GetUseAsked(); a != nil {
			a.UseId = "use-1"
			a.SoFar.UseId = "use-1"
		}
	}
	qfxFold(g.t, g.st, batch)
	qfxCheckSheets(g.t, g.rs, g.st)
	g.last = batch
}

func (g *qaseGame) try(who, ability, ref string, targets ...string) ([]*vttv1.Envelope, error) {
	g.t.Helper()
	before := qfxDump(g.t, g.st)
	cmd := &vttv1.UseAbility{
		ActorId: who, AbilityId: ability, ReferenceId: ref, TargetIds: targets,
	}
	if err := g.rs.AimFault(g.st, cmd, false); err != nil {
		return nil, err
	}
	batch, err := rules.ResolveSeen(g.rs, g.st, cmd, g.rng, g.sees)
	if qfxDump(g.t, g.st) != before {
		g.t.Errorf("%s by %s changed the state given", ability, who)
	}
	return batch, err
}

func (g *qaseGame) use(who, ability, ref string, targets ...string) {
	g.t.Helper()
	batch, err := g.try(who, ability, ref, targets...)
	if err != nil {
		g.t.Fatalf("%s by %s through %q at %v: %v", ability, who, ref, targets, err)
	}
	g.take(batch)
}

func (g *qaseGame) refused(who, ability, ref string, targets ...string) {
	g.t.Helper()
	batch, err := g.try(who, ability, ref, targets...)
	if err == nil || len(batch) != 0 {
		g.t.Errorf("%s by %s through %q at %v: %d events, err %v; want a refusal",
			ability, who, ref, targets, len(batch), err)
	}
}

func (g *qaseGame) give(ref string) ([]*vttv1.Envelope, error) {
	g.t.Helper()
	if g.st.Waiting == nil {
		g.t.Fatalf("no question is open; the use ended in %q", qfxLines(g.t, g.last))
	}
	given := qaiqPick(ref)
	given.Ordinal = g.st.Waiting.GetQuestion().GetOrdinal()
	before := qfxDump(g.t, g.st)
	batch, err := rules.Continue(g.rs, g.st, g.st.Waiting, given, g.rng, g.sees, false)
	if qfxDump(g.t, g.st) != before {
		g.t.Errorf("the reply %q changed the state given", ref)
	}
	return batch, err
}

func (g *qaseGame) reply(ref string) {
	g.t.Helper()
	batch, err := g.give(ref)
	if err != nil {
		g.t.Fatalf("the reply %q: %v", ref, err)
	}
	g.take(batch)
}

func (g *qaseGame) notOffered(ref string) {
	g.t.Helper()
	batch, err := g.give(ref)
	if err == nil || err.Error() != qaseNoPick || len(batch) != 0 {
		g.t.Errorf("the reply %q answers %d events, err %v; want %q", ref, len(batch), err, qaseNoPick)
	}
}

func (g *qaseGame) offers(want ...string) {
	g.t.Helper()
	if g.st.Waiting == nil {
		g.t.Fatalf("no question is open; the use ended in %q", qfxLines(g.t, g.last))
	}
	got := strings.Fields(qaiqOffer(g.st.Waiting.GetQuestion()))
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		g.t.Errorf("the question offers %q, want %q", got, want)
	}
}

func (g *qaseGame) ends(want ...string) {
	g.t.Helper()
	if g.st.Waiting != nil {
		g.t.Errorf("the use waits at %v", g.st.Waiting.GetQuestion())
	}
	qfxWantLines(g.t, g.last, want...)
}

// items is who's references outside the place that holds abilities.
func (g *qaseGame) items(who string) string {
	out := []string{}
	for id, r := range g.st.Actors[who].GetReferences() {
		if p := g.rs.Place(r.GetPlace()); p != nil && !p.Abilities {
			line := id + "=" + r.GetEntryId() + "@" + r.GetPlace()
			if r.Tally != nil {
				line += fmt.Sprintf(":%d", r.GetTally())
			}
			out = append(out, line)
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (g *qaseGame) holds(who, want string) {
	g.t.Helper()
	if got := g.items(who); got != want {
		g.t.Errorf("%s holds %q, want %q", who, got, want)
	}
}

func (g *qaseGame) marks(who string) []string {
	out := []string{}
	for _, c := range g.st.Conditions[who] {
		out = append(out, c.ID)
	}
	return out
}

func qaseChanges(envs []*vttv1.Envelope) []string {
	out := []string{}
	for _, env := range envs {
		if c := env.GetResourceChanged(); c != nil {
			line := fmt.Sprintf("%s %s asked %d came %d left %d", c.GetActorId(), c.GetResource(),
				c.GetDelta(), c.GetChanged(), c.GetNewValue())
			if c.GetBufferOf() != "" {
				line += " for " + c.GetBufferOf()
			}
			if c.GetSpilledFrom() != "" {
				line += " from " + c.GetSpilledFrom()
			}
			if c.Changed == nil {
				line += " unstated"
			}
			out = append(out, line)
		}
	}
	return out
}

func qaseWant(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func qaseItem(entry, place string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place}
}

// VTT-1489 VTT-1495
func TestQASEABlowTakesTheBufferFirst(t *testing.T) {
	rs := qasiLoadShipped(t)
	pool, buffer, half, none := qasePool(t, rs)
	// A blow is the die and the user's strength: 5 to 12.
	for _, c := range []struct {
		name                string
		die                 int
		held                bool
		soft, low, cur, top int32
		took, rest, left    int32
		marks               []string
	}{
		{name: "no buffer held", die: 1, cur: 20, top: 20, rest: 5, left: 15},
		{name: "one below the buffer", die: 1, held: true, soft: 6, cur: 20, top: 20, took: 5, left: 20},
		{name: "equal to the buffer", die: 1, held: true, soft: 5, cur: 20, top: 20, took: 5, left: 20},
		{name: "one above the buffer", die: 1, held: true, soft: 4, cur: 20, top: 20, took: 4, rest: 1, left: 19},
		{name: "a buffer of one", die: 8, held: true, soft: 1, cur: 20, top: 20, took: 1, rest: 11, left: 9, marks: []string{half}},
		{name: "a buffer above its zero", die: 1, held: true, soft: 5, low: 2, cur: 20, top: 20, took: 3, rest: 2, left: 18},
		{name: "one above half left", die: 5, held: true, soft: 5, cur: 15, top: 20, took: 5, rest: 4, left: 11},
		{name: "half left by the remainder", die: 5, held: true, soft: 4, cur: 15, top: 20, took: 4, rest: 5, left: 10, marks: []string{half}},
		{name: "an odd top, one above", die: 5, held: true, soft: 5, cur: 15, top: 21, took: 5, rest: 4, left: 11},
		{name: "an odd top, below", die: 5, held: true, soft: 4, cur: 15, top: 21, took: 4, rest: 5, left: 10, marks: []string{half}},
		{name: "one left", die: 1, held: true, soft: 2, cur: 4, top: 20, took: 2, rest: 3, left: 1, marks: []string{half}},
		{name: "nothing left", die: 1, held: true, soft: 2, cur: 3, top: 20, took: 2, rest: 3, marks: []string{half, none}},
		{name: "more than is left", die: 8, held: true, soft: 1, cur: 1, top: 20, took: 1, rest: 11, marks: []string{half, none}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pools := map[string]*vttv1.Resource{pool: {Current: c.cur, Max: c.top}}
			if c.held {
				pools[buffer] = &vttv1.Resource{Current: c.soft, Max: 30, Min: c.low}
			}
			g := qaseGameOf(t, rs, map[string]qaseSheet{
				"alpha": {refs: qfxRefs{"blade": qaseItem("longsword", qaseWield)}},
				"bravo": {pools: pools},
			})
			g.rng.die = c.die
			g.use("alpha", qaseStrike, "blade", "bravo")
			blow := int32(c.die + qaseStr)
			want := []string{}
			if c.held {
				want = append(want, fmt.Sprintf("bravo %s asked %d came %d left %d for %s",
					buffer, -blow, -c.took, c.soft-c.took, pool))
			}
			if c.rest > 0 || c.held {
				want = append(want, fmt.Sprintf("bravo %s asked %d came %d left %d",
					pool, 0-c.rest, c.left-c.cur, c.left))
			}
			qaseWant(t, "the changes", qaseChanges(g.last), want)
			got := g.st.Actors["bravo"].GetResources()
			if got[pool].GetCurrent() != c.left {
				t.Errorf("%d left, want %d", got[pool].GetCurrent(), c.left)
			}
			if c.held != (got[buffer] != nil) {
				t.Errorf("the buffer is held: %v, want %v", got[buffer] != nil, c.held)
			}
			if c.marks == nil {
				c.marks = []string{}
			}
			qaseWant(t, "the conditions", g.marks("bravo"), c.marks)
		})
	}
}

// VTT-1489
func TestQASEAnEmptyBufferLetsABlowThrough(t *testing.T) {
	rs := qasiLoadShipped(t)
	pool, buffer, _, _ := qasePool(t, rs)
	g := qaseGameOf(t, rs, map[string]qaseSheet{
		"alpha": {refs: qfxRefs{"blade": qaseItem("longsword", qaseWield)}},
		"bravo": {pools: map[string]*vttv1.Resource{
			pool: {Current: 20, Max: 20}, buffer: {Current: 5, Max: 5},
		}},
	})
	g.use("alpha", qaseStrike, "blade", "bravo")
	g.use("alpha", qaseStrike, "blade", "bravo")
	left := g.st.Actors["bravo"].GetResources()
	if left[pool].GetCurrent() != 15 || left[buffer].GetCurrent() != 0 {
		t.Errorf("two blows of 5 leave %v", left)
	}
	qaseWant(t, "the second blow", qaseChanges(g.last)[len(qaseChanges(g.last))-1:],
		[]string{fmt.Sprintf("bravo %s asked -5 came -5 left 15", pool)})
}

// VTT-1489
func TestQASEMendingLeavesTheBufferAlone(t *testing.T) {
	rs := qasiLoadShipped(t)
	pool, buffer, half, none := qasePool(t, rs)
	for _, soft := range []int32{0, 3, 7} {
		t.Run(fmt.Sprint(soft), func(t *testing.T) {
			g := qaseGameOf(t, rs, map[string]qaseSheet{
				"alpha": {},
				"bravo": {refs: qfxRefs{"blade": qaseItem("scimitar", qaseWield)}},
				"carol": {pools: map[string]*vttv1.Resource{
					pool: {Current: 5, Max: 20}, buffer: {Current: soft, Max: 7},
				}},
			})
			g.rng.die = 6
			g.use("alpha", qaseMend, "", "carol")
			qaseWant(t, "the changes", qaseChanges(g.last),
				[]string{fmt.Sprintf("carol %s asked 8 came 8 left 13", pool)})
			if got := g.st.Actors["carol"].GetResources()[buffer].GetCurrent(); got != soft {
				t.Errorf("the buffer is %d, want %d", got, soft)
			}
			g.use("alpha", qaseMend, "", "carol")
			qaseWant(t, "past the top", qaseChanges(g.last),
				[]string{fmt.Sprintf("carol %s asked 8 came 7 left 20", pool)})
		})
	}
	g := qaseGameOf(t, rs, map[string]qaseSheet{
		"alpha": {refs: qfxRefs{"blade": qaseItem("longsword", qaseWield)}},
		"bravo": {pools: map[string]*vttv1.Resource{
			pool: {Current: 1, Max: 20}, buffer: {Current: 4, Max: 4},
		}},
	})
	g.use("alpha", qaseStrike, "blade", "bravo")
	qaseWant(t, "struck down", g.marks("bravo"), []string{half, none})
	g.rng.die = 6
	g.use("bravo", qaseMend, "", "bravo")
	qaseWant(t, "up again", g.marks("bravo"), []string{half})
	g.rng.die = 1
	g.use("bravo", qaseMend, "", "bravo")
	qaseWant(t, "above half", g.marks("bravo"), []string{})
}

func TestQASEABufferClearsNothing(t *testing.T) {
	rs := qasiLoadShipped(t)
	pool, buffer, half, _ := qasePool(t, rs)
	g := qaseGameOf(t, rs, map[string]qaseSheet{
		"alpha": {refs: qfxRefs{"blade": qaseItem("longsword", qaseWield)}},
		"bravo": {pools: map[string]*vttv1.Resource{
			pool: {Current: 5, Max: 20}, buffer: {Current: 30, Max: 30},
		}},
	})
	qfxFold(t, g.st, []*vttv1.Envelope{{Payload: &vttv1.Envelope_ConditionApplied{
		ConditionApplied: &vttv1.ConditionApplied{ActorId: "bravo", ConditionId: half},
	}}})
	g.use("alpha", qaseStrike, "blade", "bravo")
	qaseWant(t, "the changes", qaseChanges(g.last),
		[]string{
			fmt.Sprintf("bravo %s asked -5 came -5 left 25 for %s", buffer, pool),
			fmt.Sprintf("bravo %s asked 0 came 0 left 5", pool),
		})
	qaseWant(t, "the conditions", g.marks("bravo"), []string{half})
}

func TestQASEDrawingOffersEachWeaponCarriedAndNothingElse(t *testing.T) {
	rs := qasiLoadShipped(t)
	g := qaseGameOf(t, rs, map[string]qaseSheet{"alpha": {refs: qfxRefs{
		"blade": qaseItem("longsword", qaseCarry), "bow": qaseItem("crossbow", qaseCarry),
		"spare": qaseItem("longsword", qaseCarry), "pack": qaseItem("chainmail", qaseCarry),
		"ready": qaseItem("scimitar", qaseWield), "coat": qaseItem("leather-armor", qaseWorn),
	}}})
	g.use("alpha", qaseDraw, "", "alpha")
	if len(g.rng.calls) != 0 || len(g.last) != 1 {
		t.Errorf("drawing rolled %v and appended %q", g.rng.calls, qfxLines(t, g.last))
	}
	q := g.st.Waiting.GetQuestion()
	if q.GetAskedActorId() != "alpha" || q.GetKind() != vttv1.Question_KIND_ITEM {
		t.Errorf("the question is %v", q)
	}
	g.offers("carried/blade", "carried/bow", "carried/spare")
	for _, ref := range []string{"pack", "ready", "coat", qaseDraw, "nothing"} {
		g.notOffered(ref)
	}
	g.reply("spare")
	g.ends("replied", qfxUsed, "change alpha/spare wielded/ -")
	g.use("alpha", qaseDraw, "", "alpha")
	g.offers("carried/blade", "carried/bow")
	g.reply("bow")
	g.holds("alpha", "blade=longsword@carried bow=crossbow@wielded coat=leather-armor@worn "+
		"pack=chainmail@carried ready=scimitar@wielded spare=longsword@wielded")
}

func TestQASEDrawingWithNoWeaponCarriedAsksNothing(t *testing.T) {
	rs := qasiLoadShipped(t)
	for name, refs := range map[string]qfxRefs{
		"nothing": {},
		"armor alone": {
			"pack": qaseItem("chainmail", qaseCarry), "ready": qaseItem("scimitar", qaseWield),
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := qaseGameOf(t, rs, map[string]qaseSheet{"alpha": {refs: refs}})
			before := g.items("alpha")
			g.use("alpha", qaseDraw, "", "alpha")
			g.ends(qfxUsed)
			g.holds("alpha", before)
		})
	}
}

func TestQASEDrawingIsAimedAtItsUserAndThroughNothing(t *testing.T) {
	rs := qasiLoadShipped(t)
	refs := qfxRefs{"blade": qaseItem("longsword", qaseCarry), "ready": qaseItem("scimitar", qaseWield)}
	g := qaseGameOf(t, rs, map[string]qaseSheet{"alpha": {refs: refs}})
	g.refused("alpha", qaseDraw, "blade", "alpha")
	g.refused("alpha", qaseDraw, "ready", "alpha")
	for _, other := range []string{"bravo", "carol", "delta", "hotel"} {
		g.refused("alpha", qaseDraw, "", other)
	}
	g.refused("alpha", qaseDraw, "", "alpha", "julia")
	g.refused("alpha", qaseDraw, "")
	g.use("alpha", qaseDraw, "", "alpha")
	g.offers("carried/blade")
}

func qaseDuel(t *testing.T, mine, theirs qfxRefs) *qaseGame {
	t.Helper()
	return qaseGameOf(t, qasiLoadShipped(t), map[string]qaseSheet{
		"alpha": {refs: mine}, "bravo": {refs: theirs},
	})
}

// VTT-1505 VTT-1500
func TestQASEADisarmTakesWhatIsWieldedAndNothingElse(t *testing.T) {
	theirs := qfxRefs{
		"edge": qaseItem("scimitar", qaseWield), "bow": qaseItem("shortbow", qaseWield),
		"coat": qaseItem("leather-armor", qaseWorn), "pack": qaseItem("chainmail", qaseCarry),
		"spare": qaseItem("longsword", qaseCarry),
	}
	g := qaseDuel(t, qfxRefs{"blade": qaseItem("longsword", qaseWield)}, theirs)
	for _, who := range []string{"alpha", "bravo"} {
		through, at := "blade", "bravo"
		if who == "bravo" {
			through, at = "edge", "alpha"
		}
		t.Run(who, func(t *testing.T) {
			g := &qaseGame{t: t, rs: g.rs, st: g.st.Snapshot(), rng: &qaseRoller{d20: qaseSure, die: 1}}
			g.use(who, qaseDisarm, through, at)
			if who == "bravo" {
				g.offers("wielded/blade")
				return
			}
			if !slices.Equal(g.rng.calls, [][2]int{{1, 20}}) {
				t.Errorf("a disarm rolls %v", g.rng.calls)
			}
			g.offers("wielded/bow", "wielded/edge")
			for _, ref := range []string{"coat", "pack", "spare", "blade", qaseStrike, "nothing"} {
				g.notOffered(ref)
			}
			g.reply("bow")
			g.ends("replied", qfxUsed, "remove bravo/bow", "add alpha/bow shortbow carried/ -")
			g.holds("bravo", "coat=leather-armor@worn edge=scimitar@wielded "+
				"pack=chainmail@carried spare=longsword@carried")
		})
	}
}

// VTT-1519
func TestQASEADisarmRollsItsWeaponsBonusAgainstTheOneDefense(t *testing.T) {
	for _, c := range []struct {
		through    string
		bonus, d20 int
		lands      bool
	}{
		{"longsword", 3, qaseRef - qaseStr - 3, true},
		{"longsword", 3, qaseRef - qaseStr - 4, false},
		{"scimitar", 2, qaseRef - qaseStr - 2, true},
		{"scimitar", 2, qaseRef - qaseStr - 3, false},
	} {
		t.Run(fmt.Sprintf("%s %d", c.through, c.d20), func(t *testing.T) {
			g := qaseDuel(t, qfxRefs{"blade": qaseItem(c.through, qaseWield)},
				qfxRefs{"edge": qaseItem("scimitar", qaseWield)})
			g.rng.d20 = c.d20
			g.use("alpha", qaseDisarm, "blade", "bravo")
			if !c.lands {
				g.ends(qfxUsed)
				g.holds("bravo", "edge=scimitar@wielded")
				o := g.last[0].GetAbilityUsed().GetOutcomes()
				if len(o) != 1 || o[0].GetResult() != "miss" || o[0].GetTotal() != qaseRef-1 {
					t.Errorf("the outcome is %v", o)
				}
				return
			}
			g.offers("wielded/edge")
			g.reply("edge")
			o := g.last[1].GetAbilityUsed().GetOutcomes()
			if len(o) != 1 || o[0].GetResult() != "hit" || o[0].GetTotal() != qaseRef {
				t.Errorf("the outcome is %v", o)
			}
		})
	}
}

func TestQASEADisarmOfOneWieldingNothingTakesNothing(t *testing.T) {
	g := qaseDuel(t, qfxRefs{"blade": qaseItem("longsword", qaseWield)}, qfxRefs{
		"spare": qaseItem("longsword", qaseCarry), "coat": qaseItem("chainmail", qaseWorn),
	})
	g.use("alpha", qaseDisarm, "blade", "bravo")
	g.ends(qfxUsed)
	if o := g.last[0].GetAbilityUsed().GetOutcomes(); len(o) != 1 || o[0].GetResult() != "hit" {
		t.Errorf("the outcome is %v", o)
	}
	g.holds("bravo", "coat=chainmail@worn spare=longsword@carried")
}

func TestQASEATakenIdIsNumberedPastEachHeld(t *testing.T) {
	blade := func(more ...string) qfxRefs {
		refs := qfxRefs{"blade": qaseItem("longsword", qaseWield)}
		for _, id := range more {
			refs[id] = qaseItem("scimitar", qaseCarry)
		}
		return refs
	}
	for _, c := range []struct {
		name, taken, lands string
		mine               qfxRefs
	}{
		{"free", "edge", "edge", blade()},
		{"held", "edge", "edge-2", blade("edge")},
		{"held twice", "edge", "edge-3", blade("edge", "edge-2")},
		{"a gap", "edge", "edge-2", blade("edge", "edge-3")},
		{"the weapon it is used through", "blade", "blade-2", blade()},
		{"an ability's", qaseMend, qaseMend + "-2", blade()},
		{"numbered itself", "edge-2", "edge-2-2", blade("edge-2")},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := qaseDuel(t, c.mine, qfxRefs{c.taken: qaseItem("shortbow", qaseWield)})
			count := len(g.st.Actors["alpha"].GetReferences())
			g.use("alpha", qaseDisarm, "blade", "bravo")
			g.reply(c.taken)
			g.ends("replied", qfxUsed, "remove bravo/"+c.taken,
				"add alpha/"+c.lands+" shortbow carried/ -")
			if got := len(g.st.Actors["alpha"].GetReferences()); got != count+1 {
				t.Errorf("the user holds %d references, want %d", got, count+1)
			}
		})
	}
}

func TestQASEOfTwoAlikeTheOneChosenGoes(t *testing.T) {
	g := qaseDuel(t, qfxRefs{"blade": qaseItem("longsword", qaseWield)}, qfxRefs{
		"left": qaseItem("scimitar", qaseWield), "right": qaseItem("scimitar", qaseWield),
	})
	g.use("alpha", qaseDisarm, "blade", "bravo")
	g.offers("wielded/left", "wielded/right")
	g.reply("right")
	g.holds("bravo", "left=scimitar@wielded")
	g.refused("bravo", "goblin-scimitar", "right", "alpha")
	g.use("bravo", "goblin-scimitar", "left", "alpha")
	g.use("alpha", qaseDisarm, "blade", "bravo")
	g.reply("left")
	g.refused("bravo", "goblin-scimitar", "left", "alpha")
	g.holds("alpha", "blade=longsword@wielded left=scimitar@carried right=scimitar@carried")
}

func TestQASEATakenWeaponIsDrawnAndStruckWith(t *testing.T) {
	g := qaseDuel(t, qfxRefs{"edge": qaseItem("longsword", qaseWield)},
		qfxRefs{"edge": qaseItem("scimitar", qaseWield), "bow": qaseItem("shortbow", qaseWield)})
	g.use("alpha", qaseDisarm, "edge", "bravo")
	g.reply("edge")
	g.refused("alpha", qaseStrike, "edge-2", "bravo")
	g.use("alpha", qaseDraw, "", "alpha")
	g.offers("carried/edge-2")
	g.reply("edge-2")
	g.ends("replied", qfxUsed, "change alpha/edge-2 wielded/ -")
	g.rng.calls = nil
	g.use("alpha", qaseStrike, "edge-2", "bravo")
	used := g.last[0].GetAbilityUsed()
	if used.GetEntryId() != "scimitar" || used.GetOutcomes()[0].GetTotal() != qaseSure+qaseStr+2 ||
		!slices.Equal(g.rng.calls, [][2]int{{1, 20}, {1, 6}}) {
		t.Errorf("struck with %v, rolling %v", used, g.rng.calls)
	}
	g.use("alpha", qaseDisarm, "edge-2", "bravo")
	g.offers("wielded/bow")
	g.reply("bow")
	g.use("alpha", qaseDraw, "", "alpha")
	g.reply("bow")
	g.use("alpha", "crossbow-shot", "bow", "india")
}

// VTT-1505
func TestQASEACreatureDisarmsAPlayersCharacter(t *testing.T) {
	g := qaseDuel(t, qfxRefs{
		"blade": qaseItem("longsword", qaseWield), "bow": qaseItem("crossbow", qaseWield),
		"coat": qaseItem("chainmail", qaseWorn),
	}, qfxRefs{"edge": qaseItem("scimitar", qaseWield)})
	g.sees = func(string, string) bool { return false }
	g.use("bravo", qaseDisarm, "edge", "alpha")
	g.offers("wielded/blade", "wielded/bow")
	g.notOffered("coat")
	g.reply("blade")
	g.holds("alpha", "bow=crossbow@wielded coat=chainmail@worn")
	g.holds("bravo", "blade=longsword@carried edge=scimitar@wielded")
	g.refused("alpha", qaseStrike, "blade", "bravo")
	g.use("alpha", "crossbow-shot", "bow", "bravo")
}

// VTT-1505
func TestQASEACharacterIsOfferedNothingOfOneItDoesNotSee(t *testing.T) {
	for _, seen := range []bool{true, false} {
		g := qaseDuel(t, qfxRefs{"blade": qaseItem("longsword", qaseWield)},
			qfxRefs{"edge": qaseItem("scimitar", qaseWield)})
		g.sees = func(_, target string) bool { return seen || target != "bravo" }
		g.use("alpha", qaseDisarm, "blade", "bravo")
		if seen {
			g.offers("wielded/edge")
			continue
		}
		g.ends(qfxUsed)
		g.holds("bravo", "edge=scimitar@wielded")
	}
}

func TestQASEADisarmIsAimedAtOneNeutralOrEnemyWithinReach(t *testing.T) {
	edge := qaseSheet{refs: qfxRefs{"edge": qaseItem("scimitar", qaseWield)}}
	g := qaseGameOf(t, qasiLoadShipped(t), map[string]qaseSheet{
		"alpha": {refs: qfxRefs{
			"blade": qaseItem("longsword", qaseWield), "bow": qaseItem("crossbow", qaseWield),
			"spare": qaseItem("longsword", qaseCarry),
		}},
		"bravo": edge, "carol": edge, "delta": edge, "hotel": edge, "india": edge, "julia": edge,
	})
	for _, who := range []string{"bravo", "delta"} {
		batch, err := g.try("alpha", qaseDisarm, "blade", who)
		if err != nil || batch[0].GetUseAsked() == nil {
			t.Errorf("a disarm of %s: %v, %v", who, batch, err)
		}
	}
	for _, targets := range [][]string{
		{"alpha"}, {"carol"}, {"julia"}, {"hotel"}, {"india"}, {"carol", "julia"}, {"bravo", "delta"},
		{"bravo", "bravo"}, {"bravo", "carol"}, {},
	} {
		g.refused("alpha", qaseDisarm, "blade", targets...)
	}
	for _, through := range []string{"", "bow", "spare", "edge", qaseDisarm} {
		g.refused("alpha", qaseDisarm, through, "bravo")
	}
	for _, own := range []string{"carol", "bravo"} {
		for _, player := range []bool{true, false} {
			err := g.rs.AimFault(g.st, &vttv1.UseAbility{
				ActorId: "alpha", AbilityId: qaseDisarm, ReferenceId: "blade", TargetIds: []string{own},
			}, player)
			if (err != nil) != (own == "carol") {
				t.Errorf("aimed at %s, a player's %v: %v", own, player, err)
			}
		}
	}
}

func TestQASEThePlacesAndTheAbilitiesStateWhatTheyShould(t *testing.T) {
	rs := qasiLoadShipped(t)
	if rs.Version != "6" {
		t.Errorf("the version is %q", rs.Version)
	}
	for key, want := range map[string]bool{qaseWield: true, qaseWorn: false, qaseCarry: false} {
		if p := rs.Place(key); p == nil || p.OthersMayChoose != want {
			t.Errorf("the place %s is %+v, want others to choose: %v", key, p, want)
		}
	}
	if n := rs.Compiled[qaseDisarm].Noticed; n == nil || !*n {
		t.Errorf("a disarm states noticed as %v", n)
	}
	if rs.Compiled[qaseDraw].Item != nil || rs.Compiled[qaseDraw].Noticed != nil {
		t.Errorf("drawing is %+v", rs.Compiled[qaseDraw])
	}
	pool, buffer, _, _ := qasePool(t, rs)
	shown := false
	for _, page := range rs.Sheet {
		for _, s := range page.Sections {
			shown = shown || slices.Equal(s.Values, []string{pool, buffer})
		}
	}
	if !shown || rs.Property(buffer).Name != "Temporary hit points" {
		t.Errorf("the sheet shows the buffer with its resource: %v; it is named %q", shown, rs.Property(buffer).Name)
	}
}

func TestQASETheShippedCharacterHoldsBoth(t *testing.T) {
	type sheet struct {
		ActorID    string `json:"actorId"`
		References map[string]struct {
			EntryID string `json:"entryId"`
			Entry   string `json:"entry_id"`
			Place   string `json:"place"`
		} `json:"references"`
	}
	raw, err := os.ReadFile(filepath.Join(qasiAdventures, "goblin-ambush", "actors", "act-fighter.json"))
	if err != nil {
		t.Fatal(err)
	}
	sheets := []string{string(raw)}
	for _, block := range qasiFence.FindAllStringSubmatch(qasiLoadShipped(t).Guide, -1) {
		var s sheet
		if json.Unmarshal([]byte(block[1]), &s) == nil && s.ActorID == "act-fighter" && len(s.References) > 0 {
			sheets = append(sheets, block[1])
		}
	}
	if len(sheets) != 2 {
		t.Fatalf("%d sheets of the character, want the adventure's and the guide's", len(sheets))
	}
	for i, body := range sheets {
		var s sheet
		if err := json.Unmarshal([]byte(body), &s); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{qaseDraw, qaseDisarm} {
			if r := s.References[id]; r.EntryID+r.Entry != id || r.Place != "powers" {
				t.Errorf("sheet %d holds %s as %+v", i, id, r)
			}
		}
	}
}

// qaseShown is the examples of a guide's section on items, each by its kind.
type qaseShown struct {
	properties []any
	form       qfxObj
	entry      qfxObj
	place      qfxObj
	abilities  map[string]qfxObj
	asks       qfxObj
	page       qfxObj
}

func qaseSection(t *testing.T, guide, title string) []string {
	t.Helper()
	_, rest, found := strings.Cut(guide, "\n## "+title+"\n")
	if !found {
		t.Fatalf("the guide has no section %q", title)
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	out := []string{}
	for _, m := range qasiFence.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

func qaseExamples(t *testing.T, dir string) qaseShown {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "guide.md"))
	if err != nil {
		t.Fatal(err)
	}
	shown := qaseShown{abilities: map[string]qfxObj{}}
	for _, block := range qaseSection(t, string(raw), "Buffers, spills and items") {
		var v any
		if err := json.Unmarshal([]byte(block), &v); err != nil {
			t.Fatalf("%v in %s", err, block)
		}
		if list, ok := v.([]any); ok {
			shown.properties = list
			continue
		}
		o := v.(map[string]any)
		switch {
		case o["procedure"] != nil:
			shown.abilities[o["id"].(string)] = o
		case o["sections"] != nil:
			shown.page = o
		case o["others_may_choose"] != nil:
			shown.place = o
		case o["values"] != nil:
			shown.entry = o
		case o["tally"] != nil:
			shown.form = o
		default:
			t.Fatalf("an example of no kind known: %s", block)
		}
	}
	for _, block := range qaseSection(t, string(raw), "Questions") {
		var o map[string]any
		if json.Unmarshal([]byte(block), &o) == nil && o["input"] == "item" {
			shown.asks = o
		}
	}
	if len(shown.properties) != 4 || shown.form == nil || shown.entry == nil || shown.place == nil ||
		len(shown.abilities) != 3 || shown.asks == nil {
		t.Fatalf("the guide shows %+v", shown)
	}
	return shown
}

func qaseWrite(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// qaseAdded is a copy of dir with its guide's examples added, as change leaves them.
func qaseAdded(t *testing.T, dir string, change func(*qaseShown, qfxObj)) (*rules.Ruleset, error) {
	t.Helper()
	shown := qaseExamples(t, dir)
	to := t.TempDir()
	qasiCopy(t, dir, to)
	raw, err := os.ReadFile(filepath.Join(to, "ruleset.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&shown, m)
	}
	add := func(key string, more ...any) {
		held, _ := m[key].([]any)
		m[key] = append(held, more...)
	}
	add("properties", shown.properties...)
	add("forms", shown.form)
	add("places", shown.place)
	if shown.page != nil && m["sheet"] != nil {
		add("sheet", shown.page)
	}
	qaseWrite(t, filepath.Join(to, "ruleset.json"), m)
	qaseWrite(t, filepath.Join(to, "catalogue", shown.entry["id"].(string)+".json"), shown.entry)
	for id, a := range shown.abilities {
		qaseWrite(t, filepath.Join(to, "abilities", id+".json"), a)
	}
	return rules.Load(to)
}

// qaseBare is change on a ruleset that lays no sheet out.
func qaseBare(change func(*qaseShown, qfxObj)) func(*qaseShown, qfxObj) {
	return func(s *qaseShown, m qfxObj) {
		delete(m, "sheet")
		if change != nil {
			change(s, m)
		}
	}
}

func qaseMustAdd(t *testing.T, dir string, change func(*qaseShown, qfxObj)) *rules.Ruleset {
	t.Helper()
	rs, err := qaseAdded(t, dir, qaseBare(change))
	if err != nil {
		t.Fatalf("%s with its guide's examples does not load: %v", dir, err)
	}
	return rs
}

func qaseBothGuides(t *testing.T, run func(t *testing.T, dir string)) {
	t.Helper()
	for _, dir := range []string{qasiShipped, qasiNoForms} {
		t.Run(filepath.Base(dir), func(t *testing.T) { run(t, dir) })
	}
}

func TestQASEAGuidesExamplesLoadAsTheyStand(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		if _, err := qaseAdded(t, dir, nil); err != nil {
			t.Errorf("the examples alone do not load: %v", err)
		}
	})
}

func TestQASEAGuidesExamplesNeedTheirSections(t *testing.T) {
	for i, want := range []string{"satchel", "hurl"} {
		_, err := qaseAdded(t, qasiShipped, func(s *qaseShown, _ qfxObj) {
			s.page["sections"] = slices.Delete(s.page["sections"].([]any), i, i+1)
		})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("without section %d the examples load with %v, want a refusal naming %s", i, err, want)
		}
	}
}

func qaseTallied(n int32) *vttv1.Reference {
	return &vttv1.Reference{EntryId: qaseFlask, Place: qasePocket, Tally: proto.Int32(n)}
}

func qasePoolsOf(vigor, ward, strain int32) map[string]*vttv1.Resource {
	return map[string]*vttv1.Resource{
		"vigor": {Current: vigor, Max: 20}, "ward": {Current: ward, Max: 20},
		"strain": {Current: strain, Max: 20},
	}
}

// VTT-1490 VTT-1495 VTT-1499 VTT-1500
func TestQASEAGuidesHurlIsPlayedAsItsWordsSay(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		rs := qaseMustAdd(t, dir, nil)
		for _, c := range []struct {
			name  string
			tally int32
			pools map[string]*vttv1.Resource
			want  []string
		}{
			{"the last gulp", 1, qasePoolsOf(9, 1, 9), []string{
				"bravo ward asked -2 came -1 left 0 for vigor", "bravo vigor asked -1 came -1 left 8",
			}},
			{"over both", 3, qasePoolsOf(3, 2, 9), []string{
				"bravo ward asked -6 came -2 left 0 for vigor", "bravo vigor asked -4 came -3 left 0",
				"bravo strain asked -1 came -1 left 8 from vigor",
			}},
			{"no buffer held", 2, map[string]*vttv1.Resource{
				"vigor": {Current: 9, Max: 9},
			}, []string{"bravo vigor asked -4 came -4 left 5"}},
			{"a minimum of each", 4, map[string]*vttv1.Resource{
				"vigor": {Current: 5, Max: 9, Min: 2}, "ward": {Current: 3, Max: 9, Min: 1},
				"strain": {Current: 4, Max: 9, Min: 2},
			}, []string{
				"bravo ward asked -8 came -2 left 1 for vigor", "bravo vigor asked -6 came -3 left 2",
				"bravo strain asked -3 came -2 left 2 from vigor",
			}},
		} {
			t.Run(c.name, func(t *testing.T) {
				g := qaseGameOf(t, rs, map[string]qaseSheet{
					"alpha": {refs: qfxRefs{"jar": qaseTallied(c.tally)}, pools: qasePoolsOf(9, 9, 9)},
					"bravo": {pools: c.pools, refs: qfxRefs{qaseFlask: qaseTallied(5)}},
				})
				g.use("alpha", "hurl", "jar", "bravo")
				qaseWant(t, "the changes", qaseChanges(g.last), c.want)
				g.holds("alpha", "")
				g.holds("bravo", "firewater-2=firewater@satchel:1 firewater=firewater@satchel:5")
			})
		}
		g := qaseGameOf(t, rs, map[string]qaseSheet{
			"alpha": {refs: qfxRefs{"jar": qaseTallied(0), "jug": qaseTallied(6)}, pools: qasePoolsOf(9, 9, 9)},
			"bravo": {pools: map[string]*vttv1.Resource{"vigor": {Current: 9, Max: 9}}},
			"india": {pools: qasePoolsOf(9, 9, 9)},
		})
		g.refused("alpha", "hurl", "jar", "bravo")
		g.refused("alpha", "hurl", "jug", "bravo")
		g.refused("alpha", "hurl", "jug", "carol")
		g.use("alpha", "hurl", "jug", "india")
		g.holds("alpha", "jar=firewater@satchel:0")
	})
}

// VTT-1495
func TestQASEAGuidesFieldsAreTheLogs(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		rs := qaseMustAdd(t, dir, nil)
		g := qaseGameOf(t, rs, map[string]qaseSheet{
			"alpha": {refs: qfxRefs{"jar": qaseTallied(3)}},
			"bravo": {pools: qasePoolsOf(3, 2, 9)},
		})
		g.use("alpha", "hurl", "jar", "bravo")
		got := []map[string]any{}
		for _, env := range g.last {
			raw, err := protojson.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			var o struct {
				ResourceChanged map[string]any `json:"resourceChanged"`
			}
			if err := json.Unmarshal(raw, &o); err != nil {
				t.Fatal(err)
			}
			if o.ResourceChanged != nil {
				got = append(got, o.ResourceChanged)
			}
		}
		for i, want := range []map[string]any{
			{"resource": "ward", "delta": -6.0, "changed": -2.0, "bufferOf": "vigor", "spilledFrom": nil},
			{"resource": "vigor", "delta": -4.0, "changed": -3.0, "bufferOf": nil, "spilledFrom": nil},
			{"resource": "strain", "delta": -1.0, "changed": -1.0, "bufferOf": nil, "spilledFrom": "vigor"},
		} {
			if len(got) != 3 {
				t.Fatalf("the log holds %v", got)
			}
			for field, v := range want {
				if got[i][field] != v {
					t.Errorf("change %d states %s as %v, want %v", i, field, got[i][field], v)
				}
			}
		}
	})
}

// VTT-1500
func TestQASEAGuidesTopUpAndFilchArePlayedAsTheirWordsSay(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		rs := qaseMustAdd(t, dir, nil)
		g := qaseGameOf(t, rs, map[string]qaseSheet{
			"alpha": {refs: qfxRefs{"jar": qaseTallied(0)}},
			"bravo": {refs: qfxRefs{"jar": qaseTallied(7), "jug": qaseTallied(0)}},
		})
		g.use("alpha", "top-up", "jar", "alpha")
		g.ends(qfxUsed, "change alpha/jar satchel/ 1")
		g.refused("alpha", "top-up", "jar", "carol")
		g.refused("alpha", "top-up", "", "alpha")
		g.refused("alpha", "filch", "jar", "bravo")
		g.refused("alpha", "filch", "", "carol")
		g.refused("alpha", "filch", "", "hotel")
		g.use("alpha", "filch", "", "bravo")
		g.offers("satchel/jar", "satchel/jug")
		if got := g.st.Waiting.GetSoFar().GetUntoldActorIds(); !slices.Equal(got, []string{"bravo"}) {
			t.Errorf("the question is told to all but %v", got)
		}
		g.reply("jar")
		g.ends("replied", qfxUsed, "remove bravo/jar", "add alpha/jar-2 firewater satchel/ 7")
		if got := g.last[1].GetAbilityUsed().GetUntoldActorIds(); !slices.Equal(got, []string{"bravo"}) {
			t.Errorf("the use is told to all but %v", got)
		}
		g.use("alpha", "filch", "", "bravo")
		g.reply("jug")
		g.use("alpha", "filch", "", "bravo")
		g.ends(qfxUsed)
		if got := g.last[0].GetAbilityUsed().GetUntoldActorIds(); !slices.Equal(got, []string{"bravo"}) {
			t.Errorf("a use that found nothing is told to all but %v", got)
		}
	})
}

func qaseAbility(aim string, more qfxObj, steps ...any) qfxObj {
	a := qfxObj{
		"id": "extra", "name": "Extra", "usage": "at_will", "aim_at": []any{aim},
		"targeting": qfxObj{"range": 1, "max_targets": 1}, "procedure": steps,
	}
	maps.Copy(a, more)
	return a
}

// VTT-1489 VTT-1490
func TestQASEAGuidesRaisingAndCostLeaveTheBufferAlone(t *testing.T) {
	raise := qaseAbility("own_team", nil, qfxEach(qfxObj{
		"effect": "resource_change", "resource": "vigor", "by": "9", "on": "target",
	}))
	spend := qaseAbility("own_team", qfxObj{
		"usage": qfxObj{"limited": qfxObj{"resource": "vigor", "cost": 3}},
	}, qfxEach(qfxObj{
		"effect": "resource_change", "resource": "strain", "by": "1", "on": "target",
	}))
	with := func(a qfxObj) func(*qaseShown, qfxObj) {
		return func(s *qaseShown, _ qfxObj) { s.abilities["extra"] = a }
	}
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		sheets := map[string]qaseSheet{"alpha": {pools: qasePoolsOf(14, 4, 15)}}
		g := qaseGameOf(t, qaseMustAdd(t, dir, with(raise)), sheets)
		g.use("alpha", "extra", "", "alpha")
		qaseWant(t, "a raising", qaseChanges(g.last), []string{
			"alpha vigor asked 9 came 6 left 20", "alpha strain asked 3 came 3 left 18 from vigor",
		})
		g = qaseGameOf(t, qaseMustAdd(t, dir, with(spend)), sheets)
		g.use("alpha", "extra", "", "alpha")
		qaseWant(t, "a cost", qaseChanges(g.last), []string{
			"alpha vigor asked -3 came -3 left 11", "alpha strain asked 1 came 1 left 16",
		})
	})
}

// VTT-1505
func TestQASEAGuidesPlaceSaysWhoChooses(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		for _, open := range []bool{true, false} {
			rs := qaseMustAdd(t, dir, func(s *qaseShown, _ qfxObj) { s.place["others_may_choose"] = open })
			sheets := map[string]qaseSheet{
				"alpha": {refs: qfxRefs{"jar": qaseTallied(1)}}, "bravo": {refs: qfxRefs{"jug": qaseTallied(2)}},
			}
			g := qaseGameOf(t, rs, sheets)
			g.use("alpha", "filch", "", "bravo")
			if open {
				g.offers("satchel/jug")
			} else {
				g.ends(qfxUsed)
			}
			g = qaseGameOf(t, rs, sheets)
			g.use("bravo", "filch", "", "alpha")
			g.offers("satchel/jar")
		}
	})
}

// VTT-1501
func TestQASEAGuidesChangeThatDoesNotFitRefusesTheWholeUse(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		for _, copies := range []bool{true, false} {
			rs := qaseMustAdd(t, dir, func(s *qaseShown, _ qfxObj) { s.place["copies"] = copies })
			g := qaseGameOf(t, rs, map[string]qaseSheet{
				"alpha": {refs: qfxRefs{"jar": qaseTallied(1)}},
				"bravo": {refs: qfxRefs{"jug": qaseTallied(2)}, pools: qasePoolsOf(9, 9, 9)},
			})
			if _, err := g.try("alpha", "hurl", "jar", "bravo"); (err == nil) != copies {
				t.Errorf("hurled at one that holds one, copies %v: %v", copies, err)
			}
			g.use("alpha", "filch", "", "bravo")
			if batch, err := g.give("jug"); (err == nil) != copies || (len(batch) == 0) == copies {
				t.Errorf("taken by one that holds one, copies %v: %d events, %v", copies, len(batch), err)
			}
		}
	})
}

// VTT-1500
func TestQASEAGuidesItemEffectsSetAPlaceAStateAndATally(t *testing.T) {
	shelf := qfxObj{
		"key": "shelf", "name": "Shelf", "description": "s", "forms": []any{"flask"},
		"states": []any{"open", "shut"}, "others_may_choose": false,
	}
	for _, c := range []struct {
		name, place, state string
		step               qfxObj
		want               []string
	}{
		{"a place and its state", qasePocket, "", qfxObj{"place": "shelf", "state": "shut"},
			[]string{"change alpha/jar shelf/shut 4"}},
		{"a tally and a place", qasePocket, "", qfxObj{"place": "shelf", "state": "open", "by": "3"},
			[]string{"change alpha/jar shelf/open 7"}},
		{"a state alone", "shelf", "open", qfxObj{"state": "shut"}, []string{"change alpha/jar shelf/shut 4"}},
		{"a tally alone", "shelf", "open", qfxObj{"by": "0 - 4"}, []string{"change alpha/jar shelf/open 0"}},
		{"another's sheet", qasePocket, "", qfxObj{
			"effect": "move_item", "to": "target", "place": "shelf", "state": "open",
		}, []string{"remove alpha/jar", "add carol/jar firewater shelf/open 4"}},
		{"gone", "shelf", "shut", qfxObj{"effect": "remove_item"}, []string{"remove alpha/jar"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			qaseBothGuides(t, func(t *testing.T, dir string) {
				t.Helper()
				step := qfxObj{"effect": "change_item", "item": "used"}
				maps.Copy(step, c.step)
				rs := qaseMustAdd(t, dir, func(s *qaseShown, m qfxObj) {
					m["places"] = append(m["places"].([]any), shelf)
					s.abilities["extra"] = qaseAbility("own_team", qfxObj{
						"item": qfxObj{"place": c.place, "form": "flask"},
					}, qfxEach(step))
				})
				jar := qaseTallied(4)
				jar.Place, jar.State = c.place, c.state
				g := qaseGameOf(t, rs, map[string]qaseSheet{"alpha": {refs: qfxRefs{"jar": jar}}})
				g.use("alpha", "extra", "jar", "carol")
				g.ends(append([]string{qfxUsed}, c.want...)...)
			})
		})
	}
}

// VTT-1491 VTT-1504 VTT-1510
func TestQASEAGuidesFormsLoadOnlyAsItsWordsSay(t *testing.T) {
	asking := func(ask string, noticed any) func(*qaseShown, qfxObj) {
		return func(s *qaseShown, _ qfxObj) {
			step := qfxObj{}
			maps.Copy(step, s.asks)
			step["ask"] = ask
			more := qfxObj{"aim_at": []any{"enemy"}}
			if noticed != nil {
				more["noticed"] = noticed
			}
			s.abilities["extra"] = qaseAbility("enemy", more, qfxEach(step, qfxObj{
				"effect": "remove_item", "item": "grabbed",
			}))
		}
	}
	for _, c := range []struct {
		name   string
		loads  bool
		names  string
		change func(*qaseShown, qfxObj)
	}{
		{"as shown", true, "", nil},
		{"the question on an item", true, "", asking("caster", true)},
		{"the question, unstated", false, "noticed", asking("caster", nil)},
		{"the DM asked, unstated", false, "noticed", asking("dm", nil)},
		{"the DM asked", true, "", asking("dm", false)},
		{"the target asked", true, "", asking("target", nil)},
		{"the target asked, stated", false, "noticed", asking("target", true)},
		{"filch unstated", false, "noticed", func(s *qaseShown, _ qfxObj) { delete(s.abilities["filch"], "noticed") }},
		{"top-up stated", false, "noticed", func(s *qaseShown, _ qfxObj) { s.abilities["top-up"]["noticed"] = true }},
		{"a place that says nothing", false, "others_may_choose", func(s *qaseShown, _ qfxObj) {
			delete(s.place, "others_may_choose")
		}},
		{"added without its tally", false, "tally", func(s *qaseShown, _ qfxObj) {
			steps := s.abilities["hurl"]["procedure"].([]any)[0].(map[string]any)["steps"].([]any)
			delete(steps[1].(map[string]any), "tally")
		}},
		{"a buffer of no resource", false, "buffer", func(s *qaseShown, _ qfxObj) {
			s.properties[0].(map[string]any)["buffer"] = "burn"
		}},
		{"a spill back", false, "spills_into", func(s *qaseShown, _ qfxObj) {
			s.properties[2].(map[string]any)["spills_into"] = "vigor"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			qaseBothGuides(t, func(t *testing.T, dir string) {
				t.Helper()
				_, err := qaseAdded(t, dir, qaseBare(c.change))
				if (err == nil) != c.loads {
					t.Fatalf("loads %v, want %v: %v", err == nil, c.loads, err)
				}
				if err != nil && !strings.Contains(err.Error(), c.names) {
					t.Errorf("the refusal %q does not name %q", err, c.names)
				}
			})
		})
	}
}

// VTT-1496
func TestQASEAGuidesTallyIsStatedWhereverItsItemEnters(t *testing.T) {
	qaseBothGuides(t, func(t *testing.T, dir string) {
		t.Helper()
		rs := qaseMustAdd(t, dir, nil)
		ability := slices.Sorted(maps.Keys(rs.Compiled))[0]
		home := qasePowers(rs, nil)[ability].GetPlace()
		for _, c := range []struct {
			name string
			ref  *vttv1.Reference
			fits bool
		}{
			{"stated", qaseTallied(4), true},
			{"stated as none left", qaseTallied(0), true},
			{"unstated", qaseItem(qaseFlask, qasePocket), false},
			{"below none left", qaseTallied(-1), false},
			{"an ability", qaseItem(ability, home), true},
			{"an ability with one", &vttv1.Reference{EntryId: ability, Place: home, Tally: proto.Int32(1)}, false},
		} {
			if fault := rs.SheetReferenceFault(qfxRefs{"ref": c.ref}); (fault == nil) != c.fits {
				t.Errorf("%s: %+v, want it to fit: %v", c.name, fault, c.fits)
			}
		}
	})
}
