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
	rs, err := rules.Load(filepath.Join("testdata", "minimal-v2-item"))
	if err != nil {
		t.Fatal(err)
	}
	st, _ := buildFixtureState(rs)
	got := st.Actors[fixtureCasterID].GetReferences()
	if f := rs.SheetReferenceFault(got); f != nil {
		t.Fatalf("the fixture caster's references do not fit a sheet: %s", f.Reason)
	}
	want := map[string]*vttv1.Reference{
		fixtureReferenceID("mike", "echo"):    {EntryId: "echo", Place: "mike"},
		fixtureReferenceID("mike", "foxtrot"): {EntryId: "foxtrot", Place: "mike"},
		fixtureReferenceID("kilo", "delta"):   {EntryId: "delta", Place: "kilo", State: "lima"},
	}
	if len(got) != len(want) {
		t.Fatalf("references = %v, want %v", got, want)
	}
	for id, w := range want {
		if !proto.Equal(got[id], w) {
			t.Errorf("reference %s = %v, want %v", id, got[id], w)
		}
	}
}
