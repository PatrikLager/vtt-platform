package rules_test

import (
	"math"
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
			return rs
		}
	}
	t.Fatal("the fixture declares no form zulu")
	return nil
}

// VTT-1496
func TestASheetsReferenceStatesATallyExactlyWhereItsFormKeepsOne(t *testing.T) {
	tallied := func(r *vttv1.Reference, n int32) *vttv1.Reference {
		r.Tally = proto.Int32(n)
		return r
	}
	rs := talliedRuleset(t)
	rs.Places = append(rs.Places, rules.Place{Key: "november", Abilities: true})
	for name, c := range map[string]struct {
		r    *vttv1.Reference
		want string
	}{
		"stated":                   {tallied(ref("echo", "mike", "lima"), 3), ""},
		"zero":                     {tallied(ref("echo", "mike", "lima"), 0), ""},
		"the most an int32 holds":  {tallied(ref("echo", "mike", "lima"), math.MaxInt32), ""},
		"none where none is kept":  {ref("delta", "kilo", ""), ""},
		"left out":                 {ref("echo", "mike", "lima"), `states no tally, and form "zulu" keeps one, "Drops": state it, 0 included`},
		"below zero":               {tallied(ref("echo", "mike", "lima"), -1), `states "Drops" as -1, and it is never below 0`},
		"where none is kept":       {tallied(ref("delta", "kilo", ""), 0), `states a tally, and its entry's form keeps none`},
		"on an ability":            {tallied(ref("strike", "november", ""), 1), `states a tally, and place "november" holds abilities, which have none`},
		"the state is read before": {ref("echo", "mike", "papa"), `is in state "papa", which place "mike" does not name`},
	} {
		t.Run(name, func(t *testing.T) {
			var want *rules.SheetFault
			if c.want != "" {
				want = referenceFault("r", c.want)
			}
			expectReferenceFault(t, rs.ReferenceFault("r", c.r), want)
			expectReferenceFault(t, rs.SheetReferenceFault(map[string]*vttv1.Reference{"r": c.r}), want)
		})
	}
}

// VTT-1513
func TestAFormsTallyIsNamedAndDescribed(t *testing.T) {
	for name, c := range map[string]struct {
		tally      any
		field, msg string
	}{
		"no name":              {formDoc{"description": "D"}, "forms[0].tally.name", `form "kilo": must not be empty`},
		"an empty name":        {formDoc{"name": "", "description": "D"}, "forms[0].tally.name", `form "kilo": must not be empty`},
		"no description":       {formDoc{"name": "N"}, "forms[0].tally.description", `form "kilo": must not be empty`},
		"an empty description": {formDoc{"name": "N", "description": ""}, "forms[0].tally.description", `form "kilo": must not be empty`},
	} {
		t.Run(name, func(t *testing.T) {
			expectFormRefusal(t, formsRuleset(t, formDoc{"key": "kilo", "name": "K", "description": "D", "tally": c.tally}), c.field, c.msg)
		})
	}
}

// VTT-1504
func TestAPlaceOfItemsStatesWhetherOthersMayChooseThere(t *testing.T) {
	for _, may := range []bool{true, false} {
		p := kiloPlace()
		p["others_may_choose"] = may
		want := kiloAsLoaded()
		want.OthersMayChoose = may
		expectLoadedPlaces(t, placesRuleset(t, mikePlace(), p), []rules.Place{mikeAsLoaded(), want})
	}
	const field = "places[1].others_may_choose"
	for name, edit := range map[string]func(p placeDoc){
		"left out": func(p placeDoc) { delete(p, "others_may_choose") },
		"null":     func(p placeDoc) { p["others_may_choose"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			p := kiloPlace()
			edit(p)
			expectFormRefusal(t, placesRuleset(t, mikePlace(), p), field,
				`place "kilo": must state whether others may choose among what lies there, true or false`)
		})
	}
	for _, may := range []bool{true, false} {
		p := placeDoc{"key": "november", "name": "N", "description": "D", "abilities": true, "others_may_choose": may}
		expectFormRefusal(t, placesRuleset(t, mikePlace(), p), field,
			`place "november": holds abilities, which nobody chooses among; leave it out`)
	}
}
