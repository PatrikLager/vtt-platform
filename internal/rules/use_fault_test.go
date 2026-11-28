package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// useFaultActor is ada of itemState holding refs beside her own, a nil one
// dropping hers, and naming every ability in ability_ids, which a use must not read.
func useFaultActor(refs map[string]*vttv1.Reference) *vttv1.Actor {
	ada := itemState().Actors["ada"]
	ada.AbilityIds = []string{"golf", "hotel", "india", "juliet"}
	for id, r := range refs {
		ada.References[id] = r
		if r == nil {
			delete(ada.References, id)
		}
	}
	return ada
}

// VTT-1103
func TestUseFaultRefusesAnAbilityTheSheetHoldsByNoReferenceInAPlaceThatHoldsAbilities(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for _, c := range []struct {
		name string
		refs map[string]*vttv1.Reference
		cmd  *vttv1.UseAbility
	}{
		{"named only in ability_ids", nil, itemUse("golf", "r-echo")},
		{"referenced in a place of entries", map[string]*vttv1.Reference{"r-golf": {EntryId: "golf", Place: "mike"}},
			itemUse("golf", "r-echo")},
		{"referenced in an undeclared place", map[string]*vttv1.Reference{"r-golf": {EntryId: "golf", Place: "oscar"}},
			itemUse("golf", "r-echo")},
		{"another spelling held", map[string]*vttv1.Reference{"r-golf": {EntryId: "Golf", Place: "november"}},
			itemUse("golf", "r-echo")},
		{"before a refusal of its item", nil, itemUse("golf", "")},
		{"before a reference the sheet does not hold", nil, itemUse("golf", "r-nope")},
		{"before a reference in another place", nil, itemUse("juliet", "r-hotel")},
		{"before a reference for an ability naming no item", map[string]*vttv1.Reference{"r-hotel": nil},
			itemUse("hotel", "r-echo")},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := rs.UseFault(useFaultActor(c.refs), c.cmd)
			want := `gateway: use_ability: actor "ada" does not name ability "` + c.cmd.GetAbilityId() + `"`
			if err == nil || err.Error() != want {
				t.Fatalf("UseFault = %v, want %q", err, want)
			}
		})
	}
}

// VTT-1103
func TestUseFaultAnswersItemFaultForAnAbilityTheSheetHoldsByReference(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	ada := useFaultActor(map[string]*vttv1.Reference{
		"r-golf":  {EntryId: "golf", Place: "november"},
		"r-india": {EntryId: "india", Place: "november"},
	})
	for _, c := range []struct {
		cmd  *vttv1.UseAbility
		want string
	}{
		{itemUse("golf", ""), `rules: resolve: actor "ada" uses ability "golf" naming no reference, ` +
			`and the ability draws an item of form "zulu" from place "mike"`},
		{itemUse("golf", "r-nope"), `rules: resolve: actor "ada" uses ability "golf" through reference "r-nope", ` +
			`which the actor's sheet does not hold`},
		{itemUse("india", "r-delta-mike"), `rules: resolve: actor "ada" uses ability "india" through reference ` +
			`"r-delta-mike", which is in place "mike", not "kilo"`},
		{itemUse("golf", "r-delta-mike"), `rules: resolve: actor "ada" uses ability "golf" through reference ` +
			`"r-delta-mike", whose entry "delta" is not of form "zulu"`},
		{itemUse("hotel", "r-echo"), `rules: resolve: actor "ada" uses ability "hotel" through reference ` +
			`"r-echo", and the ability draws no item`},
	} {
		if err := rs.UseFault(ada, c.cmd); err == nil || err.Error() != c.want {
			t.Errorf("UseFault(%s through %q) = %v, want %q", c.cmd.GetAbilityId(), c.cmd.GetReferenceId(), err, c.want)
		}
	}
	for _, cmd := range []*vttv1.UseAbility{
		itemUse("golf", "r-echo"), itemUse("golf", "r-foxtrot"), itemUse("india", "r-delta"), itemUse("hotel", ""),
	} {
		if err := rs.UseFault(ada, cmd); err != nil {
			t.Errorf("UseFault(%s through %q) = %v, want nil", cmd.GetAbilityId(), cmd.GetReferenceId(), err)
		}
	}
}
