package gateway

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// talliedRuleset is referenceRuleset, its form zulu keeping a tally.
func talliedRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs := referenceRuleset(t)
	for i := range rs.Forms {
		if rs.Forms[i].Key == "zulu" {
			rs.Forms[i].Tally = &rules.FormTally{Name: "Drops", Description: "D"}
		}
	}
	return rs
}

func talliedReference(entry, place, state string, n int32) *vttv1.Reference {
	r := reference(entry, place, state)
	r.Tally = proto.Int32(n)
	return r
}

// VTT-1496 VTT-1497
func TestAnItemEntersWithItsNumber(t *testing.T) {
	rs := talliedRuleset(t)
	for _, n := range []int32{0, 7} {
		appendedHolding(t, rs, map[string]*vttv1.Reference{"a": talliedReference("echo", "mike", "lima", n)})

		s, camp, dm := referenceSheet(t, rs, nil)
		held := talliedReference("echo", "mike", "lima", n)
		issueOne(t, s, camp, dm, sheetAddReference("fit", "a", held), map[string]*vttv1.Reference{"a": held})
		for _, next := range []int32{n + 1, 0} {
			cmd := sheetChangeReference("fit", "a", "mike", "oscar")
			cmd.GetChangeReference().Tally = proto.Int32(next)
			issueOne(t, s, camp, dm, cmd, map[string]*vttv1.Reference{"a": talliedReference("echo", "mike", "oscar", next)})
		}
	}

	const none = `reference "a" states no tally, and form "zulu" keeps one, "Drops": state it, 0 included`
	const below = `reference "a" states "Drops" as -1, and it is never below 0`
	const extra = `reference "a" states a tally, and its entry's form keeps none`
	for name, c := range map[string]struct {
		r    *vttv1.Reference
		want string
	}{
		"left out":           {reference("echo", "mike", "lima"), none},
		"below zero":         {talliedReference("echo", "mike", "lima", -1), below},
		"where none is kept": {talliedReference("delta", "mike", "lima", 2), extra},
	} {
		t.Run(name, func(t *testing.T) {
			s, camp, dm := referenceSheet(t, rs, nil)
			if r := s.handleCommand(dm, referenceAddActor(map[string]*vttv1.Reference{"a": c.r}), nil); r.GetOk() || !strings.HasSuffix(r.GetError(), c.want) {
				t.Errorf("add_actor answered %+v, want it to end %q", r, c.want)
			}
			for verb, cmd := range map[string]*vttv1.ClientCommand{
				"add":    sheetAddReference("fit", "a", c.r),
				"change": sheetChangeReference("held", "a", "mike", "lima"),
			} {
				if verb == "change" {
					was := reference(c.r.GetEntryId(), "mike", "lima")
					if c.r.GetEntryId() == "echo" {
						was.Tally = proto.Int32(4)
					}
					seatAppend(t, camp, "held-added", &vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "held", Name: "Held",
						Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, References: map[string]*vttv1.Reference{"a": was}}})
					cmd.GetChangeReference().Tally = c.r.Tally
				}
				head := logHead(t, camp)
				if r := s.handleCommand(dm, cmd, nil); r.GetOk() || !strings.HasSuffix(r.GetError(), c.want) || logHead(t, camp) != head {
					t.Errorf("%s_reference answered %+v, want it to end %q and append nothing", verb, r, c.want)
				}
			}
		})
	}
}
