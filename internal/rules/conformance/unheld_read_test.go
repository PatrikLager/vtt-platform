package conformance

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func TestAReadNoFixtureSheetHoldsAndNoFormListsIsRefusedInWords(t *testing.T) {
	rs, err := rules.Load(filepath.Join("testdata", "minimal"))
	if err != nil {
		t.Fatal(err)
	}
	st, unheld := buildFixtureState(rs, rs.Compiled["poke"])
	if _, noted := unheld["str"]; noted {
		t.Fatal("fixture: minimal lists str in a form")
	}
	delete(st.Actors[fixtureCasterID].Attributes, "str")
	err = unheldRead(rs, rs.Compiled["poke"], st, unheld)
	want := `reads attribute "str" from the caster, and the generated fixture's sheet does not hold it`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("unheldRead = %v, want it to contain %q", err, want)
	}
	if strings.Contains(err.Error(), "form") {
		t.Errorf("unheldRead = %v, want no form named: none lists str", err)
	}
}
