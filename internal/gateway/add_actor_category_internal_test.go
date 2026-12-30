package gateway

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// wordSheetRuleset declares golf and quebec, a number per value of golf, for
// a sheet, and kilo and romeo, a number per value of kilo, for form zulu.
func wordSheetRuleset() *rules.Ruleset {
	words := func(keys ...string) []rules.CategoryValue {
		var out []rules.CategoryValue
		for _, k := range keys {
			out = append(out, rules.CategoryValue{Key: k, Name: k})
		}
		return out
	}
	return &rules.Ruleset{
		Properties: []rules.Property{
			{Key: "golf", Type: rules.PropertyCategory, Ordered: true, Values: words("charlie", "alfa", "bravo")},
			{Key: "kilo", Type: rules.PropertyCategory, Values: words("lima", "mike")},
			{Key: "quebec", Type: rules.PropertyNumber, Per: "golf"},
			{Key: "romeo", Type: rules.PropertyNumber, Per: "kilo"},
			{Key: "sierra", Type: rules.PropertyNumber},
		},
		Forms: []rules.Form{{Key: "zulu", Properties: []string{"kilo", "romeo"}}},
	}
}

func wordAddActor(edit func(a *vttv1.Actor)) *vttv1.ClientCommand {
	cmd := fitAddActor("fit", nil, nil)
	edit(cmd.GetAddActor().GetActor())
	return cmd
}

func numbersBy(words ...string) *vttv1.PerValue {
	pv := &vttv1.PerValue{Numbers: map[string]int32{}}
	for i, w := range words {
		pv.Numbers[w] = int32(i)
	}
	return pv
}

type wordSheetCase struct {
	name string
	edit func(a *vttv1.Actor)
	want string
}

func runWordSheetRefusals(t *testing.T, cases []wordSheetCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, camp, dm := fitServer(t, wordSheetRuleset())
			r := s.handleCommand(dm, wordAddActor(c.edit), nil)
			if r.GetOk() {
				t.Fatal("add_actor accepted the actor")
			}
			if want := `gateway: add_actor: actor "fit": ` + c.want; r.GetError() != want {
				t.Errorf("error = %q, want %q", r.GetError(), want)
			}
			if _, added := camp.State().Actors["fit"]; added {
				t.Error("the refused actor was appended")
			}
		})
	}
}

func wordSheetAdded(t *testing.T, rs *rules.Ruleset, edit func(a *vttv1.Actor)) {
	t.Helper()
	s, camp, dm := fitServer(t, rs)
	cmd := wordAddActor(edit)
	want := proto.Clone(cmd.GetAddActor().GetActor()).(*vttv1.Actor)
	if r := s.handleCommand(dm, cmd, nil); !r.GetOk() {
		t.Fatalf("add_actor refused the actor: %s", r.GetError())
	}
	got := camp.State().Actors["fit"]
	if !proto.Equal(got, want) {
		t.Errorf("the actor held = %v, want %v", got, want)
	}
}

// VTT-1406
func TestASheetHoldsACategoryByItsValue(t *testing.T) {
	t.Run("one of its values", func(t *testing.T) {
		wordSheetAdded(t, wordSheetRuleset(), func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "bravo"}
		})
	})
	t.Run("with no ruleset served, any word", func(t *testing.T) {
		wordSheetAdded(t, nil, func(a *vttv1.Actor) {
			a.Categories = map[string]string{"zulu": "x"}
		})
	})
	runWordSheetRefusals(t, []wordSheetCase{
		{"a key the ruleset does not declare", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "alfa", "victor": "alfa"}
		}, `categories: references undeclared property "victor"`},
		{"a key that is no category's", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"sierra": "alfa"}
		}, `categories: gives number property "sierra" a category's value`},
		{"a word that is no value of it", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "lima"}
		}, `categories: gives category property "golf" the value "lima", which is none of its values`},
		{"a key a form lists", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"kilo": "lima"}
		}, `categories: holds property "kilo", which form "zulu" lists for its entries`},
		{"a category held as a number", func(a *vttv1.Actor) {
			a.Attributes = map[string]int32{"golf": 1}
		}, `attributes: gives category property "golf" a number's value`},
		{"a number's fault is told first", func(a *vttv1.Actor) {
			a.Attributes = map[string]int32{"victor": 1}
			a.Categories = map[string]string{"golf": "lima"}
		}, `attributes: references undeclared property "victor"`},
		{"a reference's fault is told after", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "lima"}
			a.References = map[string]*vttv1.Reference{"": {}}
		}, `categories: gives category property "golf" the value "lima", which is none of its values`},
	})
}

// VTT-1412
func TestASheetHoldsANumberPerValueOfACategory(t *testing.T) {
	t.Run("one number for each value", func(t *testing.T) {
		wordSheetAdded(t, wordSheetRuleset(), func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "alfa"}
			a.PerValue = map[string]*vttv1.PerValue{"quebec": numbersBy("alfa", "bravo", "charlie")}
		})
	})
	runWordSheetRefusals(t, []wordSheetCase{
		{"a word that is no value of the category", func(a *vttv1.Actor) {
			a.PerValue = map[string]*vttv1.PerValue{"quebec": numbersBy("alfa", "bravo", "charlie", "lima")}
		}, `per_value: gives property "quebec" a number for "lima", which is no value of category "golf"`},
		{"a value with no number", func(a *vttv1.Actor) {
			a.PerValue = map[string]*vttv1.PerValue{"quebec": numbersBy("alfa", "charlie")}
		}, `per_value: gives property "quebec" no number for value "bravo" of category "golf"`},
		{"one plain number", func(a *vttv1.Actor) {
			a.Attributes = map[string]int32{"quebec": 3}
		}, `attributes: holds property "quebec" as one number, and it is written per value of category "golf"`},
		{"a number that states no category", func(a *vttv1.Actor) {
			a.PerValue = map[string]*vttv1.PerValue{"sierra": numbersBy("alfa")}
		}, `per_value: holds number property "sierra" per value of a category, and it states none`},
		{"a key a form lists", func(a *vttv1.Actor) {
			a.PerValue = map[string]*vttv1.PerValue{"romeo": numbersBy("lima", "mike")}
		}, `per_value: holds property "romeo", which form "zulu" lists for its entries`},
		{"a category's fault is told first", func(a *vttv1.Actor) {
			a.Categories = map[string]string{"golf": "lima"}
			a.PerValue = map[string]*vttv1.PerValue{"quebec": numbersBy()}
		}, `categories: gives category property "golf" the value "lima", which is none of its values`},
	})
}
