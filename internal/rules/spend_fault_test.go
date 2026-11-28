package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// spendRuleset holds swing and haymaker spending stamina, flurry spending
// focus, and jab, which spends nothing; pool is a resource no ability spends.
// november holds abilities and mike entries.
func spendRuleset() *rules.Ruleset {
	limited := func(resource string) *rules.CompiledPower {
		return &rules.CompiledPower{Usage: rules.Usage{Limited: &rules.LimitedUsage{Resource: resource, Cost: 1}}}
	}
	return &rules.Ruleset{
		Places: []rules.Place{{Key: "november", Abilities: true}, {Key: "mike", Forms: []string{"zulu"}, Copies: true}},
		Compiled: map[string]*rules.CompiledPower{
			"swing": limited("stamina"), "haymaker": limited("stamina"), "flurry": limited("focus"),
			"jab": {Usage: rules.Usage{AtWill: true}},
		},
	}
}

func heldBy(abilities ...string) map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	for _, id := range abilities {
		refs["r-"+id] = &vttv1.Reference{EntryId: id, Place: "november"}
	}
	return refs
}

// VTT-1114 VTT-1117 VTT-1118
func TestSheetSpendFaultNamesTheFirstReferenceToAnAbilityWithoutItsResourceThenTheFirstOrphan(t *testing.T) {
	cases := []struct {
		name               string
		refs               map[string]*vttv1.Reference
		pools              []string
		field, key, reason string
	}{
		{name: "a limited ability beside its resource fits", refs: heldBy("swing"), pools: []string{"stamina"}},
		{name: "two abilities sharing one resource fit", refs: heldBy("swing", "haymaker"), pools: []string{"stamina"}},
		{name: "a resource no ability spends fits beside an at-will ability", refs: heldBy("jab"), pools: []string{"pool"}},
		{name: "a resource no ability spends fits with no ability held", pools: []string{"pool"}},
		{name: "a sheet holding nothing fits"},
		{name: "a limited ability without its resource",
			refs: heldBy("jab", "swing"), pools: []string{"pool"},
			field: "references", key: "r-swing",
			reason: `reference "r-swing" names ability "swing", which spends resource "stamina" the sheet does not hold`},
		{name: "a resource some ability spends that no held ability spends",
			refs: heldBy("jab"), pools: []string{"stamina", "pool"},
			field: "resources", key: "stamina", reason: `holds resource "stamina", which no ability the sheet holds spends`},
		{name: "references are read before resources",
			refs: heldBy("swing"), pools: []string{"focus"},
			field: "references", key: "r-swing",
			reason: `reference "r-swing" names ability "swing", which spends resource "stamina" the sheet does not hold`},
		{name: "references are read in byte order of their ids, not of the abilities they name",
			refs: map[string]*vttv1.Reference{
				"b": {EntryId: "flurry", Place: "november"}, "a": {EntryId: "swing", Place: "november"}},
			field: "references", key: "a",
			reason: `reference "a" names ability "swing", which spends resource "stamina" the sheet does not hold`},
		{name: "resources are read in byte order",
			pools: []string{"stamina", "focus"},
			field: "resources", key: "focus", reason: `holds resource "focus", which no ability the sheet holds spends`},
		{name: "a reference naming an id the ruleset does not hold is read by SheetReferenceFault, not here",
			refs: heldBy("nope")},
	}
	rs := spendRuleset()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := rs.SheetSpendFault(c.refs, c.pools)
			if c.field == "" {
				if f != nil {
					t.Fatalf("SheetSpendFault = %+v, want nil", f)
				}
				return
			}
			if f == nil || f.Field != c.field || f.Key != c.key || f.Reason != c.reason {
				t.Fatalf("SheetSpendFault = %+v, want {%s %s %s}", f, c.field, c.key, c.reason)
			}
		})
	}
}

// VTT-1114 VTT-1117 VTT-1118
func TestSheetSpendFaultReadsOnlyReferencesInPlacesHoldingAbilities(t *testing.T) {
	orphan := &rules.SheetFault{Field: "resources", Key: "stamina",
		Reason: `holds resource "stamina", which no ability the sheet holds spends`}
	for _, c := range []struct {
		name  string
		place string
		pools []string
		want  *rules.SheetFault
	}{
		{name: "an ability's id in a place of entries is held as no ability", place: "mike"},
		{name: "nor does it spend a resource the sheet holds", place: "mike", pools: []string{"stamina"}, want: orphan},
		{name: "nor in a place the ruleset does not declare", place: "whiskey", pools: []string{"stamina"}, want: orphan},
		{name: "in a place holding abilities it spends the resource", place: "november", pools: []string{"stamina"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := spendRuleset().SheetSpendFault(map[string]*vttv1.Reference{"r": {EntryId: "swing", Place: c.place}}, c.pools)
			if c.want == nil {
				if f != nil {
					t.Fatalf("SheetSpendFault = %+v, want nil", *f)
				}
				return
			}
			if f == nil || *f != *c.want {
				t.Fatalf("SheetSpendFault = %+v, want %+v", f, *c.want)
			}
		})
	}
}
