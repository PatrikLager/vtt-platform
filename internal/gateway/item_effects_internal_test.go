package gateway

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// handing is talliedRuleset with an ability, lend, that spends a drop of an
// echo in mike and puts it on the target's sheet, in mike, which then holds an
// entry once.
func handing(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs := talliedRuleset(t)
	for i := range rs.Places {
		if rs.Places[i].Key == "mike" {
			rs.Places[i].Copies = false
		}
	}
	rs.Compiled = map[string]*rules.CompiledPower{"lend": {ID: "lend", Name: "Lend",
		Usage: rules.Usage{Tally: &rules.TallyUsage{Cost: 1}}, Item: &rules.AbilityItem{Place: "mike", Form: "zulu"},
		Targeting: rules.Targeting{Range: 1, MaxTargets: 1},
		Procedure: []rules.Step{rules.EachStep{Each: rules.EachTarget, Steps: []rules.Step{
			rules.EffectStep{Effect: rules.EffectMoveItem, Item: "used", To: rules.ScopeTarget, Place: "mike", State: "oscar"}}}}}}
	return rs
}

// VTT-1499 VTT-1501
func TestAnItemChangeThatDoesNotFitWritesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		tally int32
		held  map[string]*vttv1.Reference
		want  string
	}{
		"it fits": {tally: 2, held: map[string]*vttv1.Reference{"a": reference("delta", "kilo", "")}},
		"no room": {tally: 2, held: map[string]*vttv1.Reference{"x": talliedReference("echo", "mike", "lima", 1)},
			want: "Echo cannot be put there."},
		"none left": {tally: 0, want: "Echo has 0 Drops left, and Lend takes 1."},
	} {
		t.Run(name, func(t *testing.T) {
			rs := handing(t)

			s, camp, dm := fitServer(t, rs)
			seatAppend(t, camp, "scene", &vttv1.SceneCreated{SceneId: "s", Name: "S", GridWidth: 4, GridHeight: 4})
			giver := map[string]*vttv1.Reference{"a": talliedReference("echo", "mike", "lima", c.tally), "u": reference("lend", "november", "")}
			for id, refs := range map[string]map[string]*vttv1.Reference{"giver": giver, "taker": c.held} {
				seatAppend(t, camp, id+"-added", &vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: id, Name: id,
					Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, References: refs}})
				seatAppend(t, camp, id+"-placed", &vttv1.TokenPlaced{TokenId: id, SceneId: "s", ActorId: id, Position: &vttv1.GridPosition{}})
			}
			head := logHead(t, camp)
			r := s.handleCommand(dm, &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
				ActorId: "giver", AbilityId: "lend", TargetIds: []string{"taker"}, ReferenceId: "a"}}}, nil)
			if c.want != "" {
				if r.GetOk() || r.GetError() != c.want || logHead(t, camp) != head {
					t.Errorf("use_ability answered %+v, want %q and nothing appended", r, c.want)
				}
				return
			}
			if !r.GetOk() {
				t.Fatalf("use_ability answered %+v", r)
			}
			actors := camp.State().Actors
			if _, still := actors["giver"].GetReferences()["a"]; still {
				t.Error("the giver still holds the item")
			}
			if got := actors["taker"].GetReferences()["a-2"]; !proto.Equal(got, talliedReference("echo", "mike", "oscar", 1)) {
				t.Errorf("the taker's a-2 is %v, want the echo with one drop left", got)
			}
		})
	}
}
