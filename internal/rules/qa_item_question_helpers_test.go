package rules_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const (
	qaiqNotOffered = "That is not one of the choices."
	qaiqWantsItem  = "This question asks for an item."
)

// qaiqManifest keeps others from choosing in zulu and victor, and no threshold.
func qaiqManifest() qfxObj {
	m := qfxItemManifest()
	for _, p := range m["places"].([]any) {
		place := p.(qfxObj)
		if place["key"] == "zulu" || place["key"] == "victor" {
			place["others_may_choose"] = false
		}
	}
	for _, p := range m["properties"].([]any) {
		if property := p.(qfxObj); property["type"] == "resource" {
			property["thresholds"] = []any{}
		}
	}
	return m
}

func qaiqAsk(ask, sheet, as string, places []any, forms ...any) qfxObj {
	step := qfxObj{
		"input": "item", "ask": ask, "question": "Which " + as + "?",
		"sheet": sheet, "places": places, "as": as,
	}
	if len(forms) > 0 {
		step["forms"] = forms
	}
	return step
}

// qaiqTakes is whether steps hold an item input another than the target answers.
func qaiqTakes(v any) bool {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, qaiqTakes)
	case qfxObj:
		if v["input"] == "item" && v["sheet"] == "target" && v["ask"] != "target" {
			return true
		}
		return slices.ContainsFunc(slices.Collect(maps.Values(v)), qaiqTakes)
	}
	return false
}

// qaiqAbility uses no item, and states noticed where its steps ask for it.
func qaiqAbility(noticed bool, steps ...any) qfxObj {
	a := qfxWithout(qfxItemAbility(steps...), "item")
	if qaiqTakes(steps) {
		a["noticed"] = noticed
	}
	return a
}

func qaiqThrough(noticed bool, steps ...any) qfxObj {
	a := qaiqAbility(noticed, steps...)
	a["item"] = qfxObj{"place": "mike", "form": "golf"}
	return a
}

func qaiqFiles(ability qfxObj, procedures map[string]qfxObj) map[string]any {
	files := qfxItemFiles(ability)
	files["ruleset.json"] = qaiqManifest()
	for id, p := range procedures {
		files["procedures/"+id+".json"] = p
	}
	return files
}

func qaiqOn(name string, more qfxObj) qfxObj {
	step := qfxEffect("change_item", more)
	step["item"] = name
	return step
}

func qaiqBy(name, by string) qfxObj { return qaiqOn(name, qfxObj{"by": by}) }

func qaiqTo(name, to, place, state string) qfxObj {
	return qfxWith(qfxMove(to, place, state), "item", name)
}

func qaiqDrop(name string) qfxObj { return qfxWith(qfxDrop(), "item", name) }

func qaiqNumber(as string) qfxObj {
	return qfxObj{
		"input": "number", "ask": "caster", "question": "How many?",
		"at_least": "0", "at_most": "9", "as": as,
	}
}

func qaiqTarget(as, among string) qfxObj {
	return qfxObj{
		"input": "target", "ask": "caster", "question": "Who?", "range": 9,
		"among": among, "as": as,
	}
}

func qaiqChosen(from string, steps ...any) qfxObj {
	return qfxObj{"each": "chosen", "from": from, "steps": steps}
}

// qaiqState seats four, those of guests as no party members.
func qaiqState(t *testing.T, sheets map[string]qfxRefs, guests ...string) *engine.State {
	t.Helper()
	st := engine.NewState()
	envs := []*vttv1.Envelope{{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{
			SceneId: "scene", Name: "Scene", GridWidth: 9, GridHeight: 9,
		},
	}}}
	for i, id := range []string{"alpha", "bravo", "carol", "delta"} {
		kind := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER
		if slices.Contains(guests, id) {
			kind = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
		}
		refs := sheets[id]
		if refs == nil {
			refs = qfxRefs{}
		}
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
				ActorId: id, Name: id, Kind: kind,
				Attributes: map[string]int32{"vim": 1},
				Resources: map[string]*vttv1.Resource{
					"pep": {Current: 4, Max: 9}, "zest": {Current: 4, Max: 9},
				},
				References: refs,
			}},
		}}, &vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "token-" + id, SceneId: "scene", ActorId: id,
				Position: &vttv1.GridPosition{X: int32(i), Y: 0},
			},
		}})
	}
	qfxFold(t, st, envs)
	return st
}

// qaiqGame is one use on a state every batch of it is folded into.
type qaiqGame struct {
	t      *testing.T
	rs     *rules.Ruleset
	st     *engine.State
	sees   rules.Sees
	player bool
	// told is every batch of the use, one after the other.
	told []*vttv1.Envelope
	// end is the batch the use ended in, nil while it waits.
	end []*vttv1.Envelope
}

func qaiqGameOf(
	t *testing.T, ability qfxObj, procedures map[string]qfxObj, st *engine.State,
) *qaiqGame {
	t.Helper()
	return &qaiqGame{t: t, rs: qfxMustLoad(t, qaiqFiles(ability, procedures)), st: st}
}

func (g *qaiqGame) take(batch []*vttv1.Envelope) {
	g.t.Helper()
	g.end = nil
	waits := false
	for _, env := range batch {
		if a := env.GetUseAsked(); a != nil {
			a.UseId, waits = "use-1", true
			if a.GetSoFar() != nil {
				a.SoFar.UseId = "use-1"
			}
		}
	}
	qfxFold(g.t, g.st, batch)
	qfxCheckSheets(g.t, g.rs, g.st)
	g.told = append(g.told, batch...)
	if !waits {
		g.end = batch
	}
}

func (g *qaiqGame) use(cmd *vttv1.UseAbility) {
	g.t.Helper()
	before := qfxDump(g.t, g.st)
	batch, err := rules.ResolveSeen(g.rs, g.st, cmd, nil, g.sees)
	if err != nil {
		g.t.Fatalf("ResolveSeen: %v", err)
	}
	if qfxDump(g.t, g.st) != before {
		g.t.Errorf("a use changed the state given")
	}
	g.take(batch)
}

func (g *qaiqGame) question() *vttv1.Question {
	g.t.Helper()
	if g.st.Waiting == nil {
		g.t.Fatalf("no question is open; the use ended in %q", qfxLines(g.t, g.end))
	}
	return g.st.Waiting.GetQuestion()
}

func (g *qaiqGame) try(given *vttv1.Given) ([]*vttv1.Envelope, error) {
	g.t.Helper()
	given = proto.Clone(given).(*vttv1.Given)
	given.Ordinal = g.question().GetOrdinal()
	before := qfxDump(g.t, g.st)
	batch, err := rules.Continue(
		g.rs, g.st, g.st.Waiting, given, nil, g.sees, g.player,
	)
	if qfxDump(g.t, g.st) != before {
		g.t.Errorf("a reply changed the state given")
	}
	return batch, err
}

func (g *qaiqGame) reply(given *vttv1.Given) {
	g.t.Helper()
	batch, err := g.try(given)
	if err != nil {
		g.t.Fatalf("the reply %v to %v is refused: %v", given, g.question(), err)
	}
	g.take(batch)
}

// refused holds a reply refused, in want when it is given, and nothing answered.
func (g *qaiqGame) refused(given *vttv1.Given, want string) {
	g.t.Helper()
	batch, err := g.try(given)
	if err == nil {
		g.t.Errorf("the reply %v is taken as %q", given, qfxLines(g.t, batch))
		return
	}
	if len(batch) != 0 {
		g.t.Errorf("the refused reply %v answers %q", given, qfxLines(g.t, batch))
	}
	if want != "" && err.Error() != want {
		g.t.Errorf("the reply %v is refused as %q, want %q", given, err, want)
	}
}

func qaiqPick(ref string) *vttv1.Given {
	return &vttv1.Given{ReferenceId: proto.String(ref)}
}

func qaiqOffer(q *vttv1.Question) string {
	out := []string{}
	for _, item := range q.GetItems() {
		out = append(out, item.GetPlace()+"/"+item.GetReferenceId())
	}
	return strings.Join(out, " ")
}

// items is every change of an item the use's last batch made.
func (g *qaiqGame) items() []string {
	g.t.Helper()
	if g.end == nil {
		g.t.Fatalf("the use waits at %v", g.question())
	}
	out := []string{}
	for _, line := range qfxLines(g.t, g.end) {
		verb, _, _ := strings.Cut(line, " ")
		if verb == "add" || verb == "change" || verb == "remove" {
			out = append(out, line)
		}
	}
	return out
}

// qaiqTurn is one reply and, when it is written, what its question offers.
type qaiqTurn struct {
	offer string
	given *vttv1.Given
}

func qaiqTurnOf(offer, ref string) qaiqTurn { return qaiqTurn{offer, qaiqPick(ref)} }

type qaiqPlay struct {
	ability    qfxObj
	procedures map[string]qfxObj
	sheets     map[string]qfxRefs
	targets    []string
	turns      []qaiqTurn
	want       []string
	// refusal is the words the last reply is refused in, or none.
	refusal string
}

func (p qaiqPlay) run(t *testing.T) *qaiqGame {
	t.Helper()
	g := qaiqGameOf(t, p.ability, p.procedures, qaiqState(t, p.sheets))
	cmd := qfxTango(p.targets...)
	if p.ability["item"] == nil {
		cmd.ReferenceId = ""
	}
	g.use(cmd)
	for i, turn := range p.turns {
		if got := qaiqOffer(g.question()); turn.offer != "" && got != turn.offer {
			t.Errorf("question %d offers %q, want %q", i+1, got, turn.offer)
		}
		if p.refusal != "" && i == len(p.turns)-1 {
			g.refused(turn.given, p.refusal)
			return g
		}
		g.reply(turn.given)
	}
	if got := g.items(); !slices.Equal(got, p.want) {
		t.Errorf("the use changes\n  %q\nwant\n  %q", got, p.want)
	}
	return g
}
