package gateway

import (
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func appendedAt(t *testing.T, camp *campaign.Campaign, seq int64) *vttv1.Envelope {
	t.Helper()
	events, unsubscribe, head, err := camp.Subscribe(seq-1, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribe()
	if head != seq {
		t.Fatalf("the log's head is %d, want %d: the command appended other than one event", head, seq)
	}
	return <-events
}

// VTT-747
func TestAddActorRefusesAnEmptyAbilityIdWithOrWithoutARuleset(t *testing.T) {
	for name, rs := range map[string]*rules.Ruleset{"no ruleset": nil, "a ruleset": abilityFitRuleset("fists")} {
		t.Run(name, func(t *testing.T) {
			s, camp, dm := fitServer(t, rs)
			r := s.handleCommand(dm, abilityAddActor("fit", nil, "fists", ""), nil)
			want := `gateway: add_actor: actor "fit": ability_ids: must not hold an empty id`
			if r.GetOk() || r.GetError() != want {
				t.Errorf("add_actor answered %+v, want %q", r, want)
			}
			if _, added := camp.State().Actors["fit"]; added {
				t.Error("the refused actor was appended")
			}
		})
	}
}

// VTT-747
func TestAddActorReadsAnEmptyAbilityIdAfterItsKeysAndBeforeTheRuleset(t *testing.T) {
	s, _, dm := fitServer(t, abilityFitRuleset("fists"))
	for _, c := range []struct {
		name string
		cmd  *vttv1.ClientCommand
		want string
	}{
		{"a controller", func() *vttv1.ClientCommand {
			cmd := abilityAddActor("fit", nil, "")
			cmd.GetAddActor().GetActor().ControllerId = "someone"
			return cmd
		}(), "gateway: add_actor: controller"},
		{"an undeclared key", abilityAddActor("fit", map[string]int32{"nope": 1}, ""),
			`gateway: add_actor: actor "fit": attributes: references undeclared property "nope"`},
		{"an id the ruleset does not hold", abilityAddActor("fit", nil, "nope", ""),
			`gateway: add_actor: actor "fit": ability_ids: must not hold an empty id`},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := s.handleCommand(dm, c.cmd, nil)
			if r.GetOk() || !strings.HasPrefix(r.GetError(), c.want) {
				t.Errorf("add_actor answered %+v, want an error starting %q", r, c.want)
			}
		})
	}
}
