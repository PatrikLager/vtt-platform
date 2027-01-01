package conformance

import (
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1096
func TestTheFixtureCasterRefersToEachEntryOfAnItemsFormInItsPlaceAsASheetMay(t *testing.T) {
	rs, err := rules.Load(filepath.Join("testdata", "minimal-item"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range rs.Forms {
		if rs.Forms[i].Key == rs.Catalogue["delta"].Form {
			rs.Forms[i].Tally = &rules.FormTally{Name: "Drops", Description: "D"}
		}
	}
	tally := fixtureResourceFallbackMax
	drawn := map[string]map[string]*vttv1.Reference{
		"mike": {fixtureReferenceID("mike", "echo"): {EntryId: "echo", Place: "mike"},
			fixtureReferenceID("mike", "foxtrot"): {EntryId: "foxtrot", Place: "mike"}},
		"kilo": {fixtureReferenceID("kilo", "delta"): {EntryId: "delta", Place: "kilo", State: "lima", Tally: &tally}},
		"":     {},
	}
	met := map[string]bool{}
	for id, cp := range rs.Compiled {
		place := ""
		if cp.Item != nil {
			place = cp.Item.Place
		}
		met[place] = true
		st, _ := buildFixtureState(rs, cp)
		got := st.Actors[fixtureCasterID].GetReferences()
		if f := rs.SheetReferenceFault(got); f != nil {
			t.Fatalf("%s: the fixture caster's references do not fit a sheet: %s", id, f.Reason)
		}
		want := drawn[place]
		if len(got) != len(want) {
			t.Fatalf("%s: references = %v, want %v", id, got, want)
		}
		for ref, w := range want {
			if !proto.Equal(got[ref], w) {
				t.Errorf("%s: reference %s = %v, want %v", id, ref, got[ref], w)
			}
		}
	}
	if !met["mike"] || !met["kilo"] {
		t.Fatalf("the fixture draws from %v, want from mike and kilo", met)
	}
}

// VTT-1457
func TestTheFixtureSheetAnItemInputReadsHoldsOneOfEachEntryItCanOffer(t *testing.T) {
	rs, err := rules.Load(itemEffects)
	if err != nil {
		t.Fatal(err)
	}
	juliet := rs.Compiled["juliet"]
	st, _ := buildFixtureState(rs, juliet)
	tally := fixtureResourceFallbackMax
	got := st.Actors[fixtureTargetID].GetReferences()
	if want := (&vttv1.Reference{EntryId: "echo", Place: "mike", Tally: &tally}); len(got) != 1 || !proto.Equal(got[fixtureReferenceID("mike", "echo")], want) {
		t.Errorf("the target holds %v, want the one zulu alone: %v", got, want)
	}
	if held := st.Actors[fixtureCasterID].GetReferences(); len(held) != 0 {
		t.Errorf("the caster holds %v, and nothing is asked of its sheet", held)
	}
	take := juliet.Procedure[0].(rules.EachStep).Steps[0].(rules.CallStep)
	input := take.Steps[0].(rules.InputStep)
	input.Forms, input.Sheet = nil, rules.ScopeCaster
	inArm := &rules.CompiledPower{Procedure: []rules.Step{rules.BranchStep{Arms: []rules.Arm{{Steps: []rules.Step{input}}}}}}
	st, _ = buildFixtureState(rs, inArm)
	if held := st.Actors[fixtureCasterID].GetReferences(); len(held) != 2 {
		t.Errorf("the caster holds %v, want an item of each form the place holds", held)
	}
}
