package gateway_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// byRefAddActor adds c1 holding refs and attributes, and tango when tango is
// set.
func byRefAddActor(attributes map[string]int32, tango bool, refs map[string]*vttv1.Reference) *vttv1.ClientCommand {
	a := &vttv1.Actor{ActorId: "c1", Name: "Cy", Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
		Attributes: attributes, References: refs}
	if tango {
		a.Resources = map[string]*vttv1.Resource{"tango": {Current: 0, Max: 2}}
	}
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{AddActor: &vttv1.AddActor{Actor: a}}}
}

// requireAddActorRefused fails unless the DM's cmd is refused in want and the
// log head stays where it was.
func requireAddActorRefused(t *testing.T, cmd *vttv1.ClientCommand, want string) {
	t.Helper()
	f := newGWFixtureServing(t, byRefRuleset(t))
	before := f.head(t)
	if r := byRefSend(t, f.dial(f.dmToken, 0), cmd); r.GetOk() || r.GetError() != want {
		t.Fatalf("add_actor answered %+v, want the refusal %q", r, want)
	}
	if after := f.head(t); after != before {
		t.Fatalf("the refused add_actor moved the head from %d to %d", before, after)
	}
}

// VTT-1114
func TestAddActorRefusesAnActorHoldingByReferenceALimitedAbilityWithoutItsResource(t *testing.T) {
	requireAddActorRefused(t, byRefAddActor(nil, false, map[string]*vttv1.Reference{
		"r-hotel": byRefAbility("hotel"), "r-india": byRefAbility("india")}),
		`gateway: add_actor: actor "c1": references: reference "r-india" names ability "india", `+
			`which spends resource "tango" the sheet does not hold`)
}

// VTT-1114
func TestAddActorRefusesAnActorHoldingAResourceNoAbilityItHoldsByReferenceSpends(t *testing.T) {
	namedOnly := byRefAddActor(nil, true, map[string]*vttv1.Reference{"r-hotel": byRefAbility("hotel")})
	namedOnly.GetAddActor().GetActor().AbilityIds = []string{"india"}
	for name, cmd := range map[string]*vttv1.ClientCommand{
		"an ability that spends nothing":      byRefAddActor(nil, true, map[string]*vttv1.Reference{"r-hotel": byRefAbility("hotel")}),
		"an entry":                            byRefAddActor(nil, true, map[string]*vttv1.Reference{"r-delta": {EntryId: "delta", Place: "kilo", State: "lima"}}),
		"nothing":                             byRefAddActor(nil, true, nil),
		"an ability named only in abilityIds": namedOnly,
	} {
		t.Run(name, func(t *testing.T) {
			requireAddActorRefused(t, cmd,
				`gateway: add_actor: actor "c1": resources: holds resource "tango", which no ability the sheet holds spends`)
		})
	}
}

// VTT-1114
func TestAddActorAppendsAnActorHoldingByReferenceALimitedAbilityBesideItsResource(t *testing.T) {
	f := newGWFixtureServing(t, byRefRuleset(t))
	cmd := byRefAddActor(nil, true, map[string]*vttv1.Reference{"r-india": byRefAbility("india"), "r-golf": byRefAbility("golf")})
	if r := byRefSend(t, f.dial(f.dmToken, 0), cmd); !r.GetOk() {
		t.Fatalf("add_actor answered %+v, want c1 appended", r)
	}
	if got := f.campaign.State().Actors["c1"].GetReferences(); len(got) != 2 {
		t.Fatalf("c1 holds %v, want r-india and r-golf", got)
	}
}

// VTT-1111 VTT-1112 VTT-1113 VTT-1114
func TestAddActorReadsAnActorsSheetInD9sOrder(t *testing.T) {
	for _, c := range []struct {
		name       string
		attributes map[string]int32
		refs       map[string]*vttv1.Reference
		want       string
	}{
		{"its keys before an empty reference id", map[string]int32{"nope": 1},
			map[string]*vttv1.Reference{"": byRefAbility("india")}, `attributes: references undeclared property "nope"`},
		{"an empty reference id before a reference that does not fit", nil,
			map[string]*vttv1.Reference{"": byRefAbility("hotel"), "r": byRefAbility("indya")}, `references: must not hold an empty id`},
		{"an empty reference id before the spend rule", nil,
			map[string]*vttv1.Reference{"": byRefAbility("hotel")}, `references: must not hold an empty id`},
		{"a reference naming an ability the ruleset does not hold before the spend rule", nil,
			map[string]*vttv1.Reference{"r-india": byRefAbility("indya")},
			`references: reference "r-india" names ability "indya", which the ruleset does not hold`},
		{"a reference that does not fit before the copies rule", nil,
			map[string]*vttv1.Reference{"r-a": byRefAbility("hotel"), "r-b": byRefAbility("hotel"), "r-c": byRefAbility("indya")},
			`references: reference "r-c" names ability "indya", which the ruleset does not hold`},
		{"the copies rule before the spend rule", nil,
			map[string]*vttv1.Reference{"r-b": byRefAbility("hotel"), "r-a": byRefAbility("hotel")},
			`references: reference "r-b" names ability "hotel", which reference "r-a" holds in place "november" already, ` +
				`and that place holds an ability once`},
	} {
		t.Run(c.name, func(t *testing.T) {
			requireAddActorRefused(t, byRefAddActor(c.attributes, true, c.refs), `gateway: add_actor: actor "c1": `+c.want)
		})
	}
}
