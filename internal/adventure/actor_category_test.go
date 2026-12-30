package adventure_test

import (
	"maps"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// wordSheetRuleset declares golf and quebec, a number per value of golf, for
// a sheet, and kilo and romeo, a number per value of kilo, for form zulu.
func wordSheetRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/ruleset")
	editJSONFile(t, filepath.Join(dir, "ruleset.json"), func(m map[string]any) {
		words := func(keys ...string) []any {
			var out []any
			for _, k := range keys {
				out = append(out, map[string]any{"key": k, "name": k})
			}
			return out
		}
		m["properties"] = append(m["properties"].([]any),
			map[string]any{"key": "golf", "type": "category", "ordered": true, "name": "Golf",
				"description": "A category.", "values": words("charlie", "alfa", "bravo")},
			map[string]any{"key": "kilo", "type": "category", "ordered": false, "name": "Kilo",
				"description": "A category.", "values": words("lima", "mike")},
			map[string]any{"key": "quebec", "type": "number", "per": "golf", "name": "Quebec", "description": "A number."},
			map[string]any{"key": "romeo", "type": "number", "per": "kilo", "name": "Romeo", "description": "A number."})
		m["forms"] = []any{map[string]any{"key": "zulu", "name": "Zulu", "description": "A form.",
			"properties": []any{"kilo", "romeo"}}}
	})
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

type wordActorCase struct {
	name        string
	edit        func(m map[string]any)
	field, want string
}

func loadBraceGuard(t *testing.T, edit func(m map[string]any)) (*adventure.Adventure, string, error) {
	t.Helper()
	dir := copyFixtureDirExcluding(t, "testdata/valid")
	path := filepath.Join(dir, "actors", "brace-guard.json")
	editJSONFile(t, path, edit)
	adv, err := adventure.Load(dir, wordSheetRuleset(t))
	return adv, path, err
}

func runWordActorRefusals(t *testing.T, cases []wordActorCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, path, err := loadBraceGuard(t, c.edit)
			want := `adventure: ` + path + `: field "` + c.field + `": ` + c.want
			if err == nil || err.Error() != want {
				t.Fatalf("Load = %v, want %q", err, want)
			}
		})
	}
}

func braceGuard(t *testing.T, adv *adventure.Adventure) (adventure.AdventureActor, *vttv1.Actor) {
	t.Helper()
	envs, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var compiled *vttv1.Actor
	for _, e := range envs {
		if a := e.GetActorAdded().GetActor(); a.GetActorId() == "brace-guard" {
			compiled = a
		}
	}
	for _, a := range adv.Actors {
		if a.ID == "brace-guard" {
			return a, compiled
		}
	}
	t.Fatal("the adventure holds no brace-guard")
	return adventure.AdventureActor{}, nil
}

// VTT-1406
func TestASheetHoldsACategoryByItsValue(t *testing.T) {
	t.Run("one of its values", func(t *testing.T) {
		adv, _, err := loadBraceGuard(t, func(m map[string]any) {
			m["categories"] = map[string]any{"golf": "bravo"}
		})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		loaded, compiled := braceGuard(t, adv)
		want := map[string]string{"golf": "bravo"}
		if !maps.Equal(loaded.Categories, want) || !maps.Equal(compiled.GetCategories(), want) {
			t.Errorf("Categories = %v loaded and %v compiled, want %v", loaded.Categories, compiled.GetCategories(), want)
		}
		compiled.Categories["golf"] = "changed"
		if loaded.Categories["golf"] != "bravo" {
			t.Error("the compiled actor shares its categories with the adventure")
		}
	})
	t.Run("an actor that writes none holds none", func(t *testing.T) {
		adv, _, err := loadBraceGuard(t, func(map[string]any) {})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if _, compiled := braceGuard(t, adv); len(compiled.GetCategories()) != 0 || len(compiled.GetPerValue()) != 0 {
			t.Errorf("the compiled actor = %v, want no category and no number per value", compiled)
		}
	})
	runWordActorRefusals(t, []wordActorCase{
		{"a key the ruleset does not declare", func(m map[string]any) {
			m["categories"] = map[string]any{"golf": "alfa", "victor": "alfa"}
		}, "categories", `references undeclared property "victor"`},
		{"a key that is no category's", func(m map[string]any) {
			m["categories"] = map[string]any{"vim": "alfa"}
		}, "categories", `gives number property "vim" a category's value`},
		{"a word that is no value of it", func(m map[string]any) {
			m["categories"] = map[string]any{"golf": "lima"}
		}, "categories", `gives category property "golf" the value "lima", which is none of its values`},
		{"a word written null", func(m map[string]any) {
			m["categories"] = map[string]any{"golf": nil}
		}, "categories", `gives category property "golf" the value "", which is none of its values`},
		{"a key a form lists", func(m map[string]any) {
			m["categories"] = map[string]any{"kilo": "lima"}
		}, "categories", `holds property "kilo", which form "zulu" lists for its entries`},
		{"a number's fault is told first", func(m map[string]any) {
			m["attributes"].(map[string]any)["victor"] = 1
			m["categories"] = map[string]any{"golf": "lima"}
		}, "attributes", `references undeclared property "victor"`},
		{"a reference's fault is told after", func(m map[string]any) {
			m["categories"] = map[string]any{"golf": "lima"}
			m["references"] = map[string]any{"": map[string]any{"entry_id": "x", "place": "y"}}
		}, "categories", `gives category property "golf" the value "lima", which is none of its values`},
	})
}

// VTT-1412
func TestASheetHoldsANumberPerValueOfACategory(t *testing.T) {
	t.Run("one number for each value", func(t *testing.T) {
		adv, _, err := loadBraceGuard(t, func(m map[string]any) {
			m["per_value"] = map[string]any{"quebec": map[string]any{"charlie": 0, "alfa": -2, "bravo": 7}}
		})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		loaded, compiled := braceGuard(t, adv)
		numbers := map[string]int32{"charlie": 0, "alfa": -2, "bravo": 7}
		if len(loaded.PerValue) != 1 || !maps.Equal(loaded.PerValue["quebec"], numbers) {
			t.Errorf("PerValue = %v, want quebec as %v", loaded.PerValue, numbers)
		}
		want := &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{"quebec": {Numbers: numbers}}}
		if !proto.Equal(&vttv1.Actor{PerValue: compiled.GetPerValue()}, want) {
			t.Errorf("the compiled per_value = %v, want %v", compiled.GetPerValue(), want.GetPerValue())
		}
		compiled.PerValue["quebec"].Numbers["alfa"] = 99
		if loaded.PerValue["quebec"]["alfa"] != -2 {
			t.Error("the compiled actor shares its numbers per value with the adventure")
		}
	})
	runWordActorRefusals(t, []wordActorCase{
		{"a word that is no value of the category", func(m map[string]any) {
			m["per_value"] = map[string]any{"quebec": map[string]any{"charlie": 0, "alfa": 1, "bravo": 2, "lima": 3}}
		}, "per_value", `gives property "quebec" a number for "lima", which is no value of category "golf"`},
		{"a value with no number", func(m map[string]any) {
			m["per_value"] = map[string]any{"quebec": map[string]any{"charlie": 0, "alfa": 1}}
		}, "per_value", `gives property "quebec" no number for value "bravo" of category "golf"`},
		{"numbers written null", func(m map[string]any) {
			m["per_value"] = map[string]any{"quebec": nil}
		}, "per_value", `gives property "quebec" no number for value "charlie" of category "golf"`},
		{"a number written null", func(m map[string]any) {
			m["per_value"] = map[string]any{"quebec": map[string]any{"charlie": 0, "alfa": nil, "bravo": 2}}
		}, "per_value.quebec.alfa", `must be a number, 0 included, not null`},
		{"one plain number", func(m map[string]any) {
			m["attributes"].(map[string]any)["quebec"] = 3
		}, "attributes", `holds property "quebec" as one number, and it is written per value of category "golf"`},
		{"a number that states no category", func(m map[string]any) {
			m["per_value"] = map[string]any{"vim": map[string]any{"alfa": 1}}
		}, "per_value", `holds number property "vim" per value of a category, and it states none`},
		{"a key a form lists", func(m map[string]any) {
			m["per_value"] = map[string]any{"romeo": map[string]any{"lima": 1, "mike": 2}}
		}, "per_value", `holds property "romeo", which form "zulu" lists for its entries`},
	})
}
