package rules_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// reading is a derived property under key with one part per expression.
func reading(key string, expressions ...string) map[string]any {
	parts := make([]any, len(expressions))
	for i, src := range expressions {
		parts[i] = partDoc{"name": fmt.Sprintf("Part %d", i), "expression": src}
	}
	return map[string]any{
		"key": key, "type": "derived", "name": key,
		"description": "A derived value.", "parts": parts,
	}
}

// derivedOnly is derivedManifest with derived as its only derived
// properties, declared in that order after every other property.
func derivedOnly(t *testing.T, derived ...map[string]any) string {
	t.Helper()
	return derivedManifest(t, func(m map[string]any) {
		kept := slices.DeleteFunc(asList(m["properties"]), func(p any) bool {
			return asMap(p)["type"] == "derived"
		})
		for _, p := range derived {
			kept = append(kept, p)
		}
		m["properties"] = kept
	})
}

func ringRefusal(keys ...string) string {
	return fmt.Sprintf(
		"property %q: is in a cycle of derived properties reading each other: %q",
		keys[0], keys)
}

// orderings answers every order of items.
func orderings[T any](items []T) [][]T {
	if len(items) < 2 {
		return [][]T{slices.Clone(items)}
	}
	var out [][]T
	for i := range items {
		rest := slices.Delete(slices.Clone(items), i, i+1)
		for _, tail := range orderings(rest) {
			out = append(out, append([]T{items[i]}, tail...))
		}
	}
	return out
}

// VTT-1171
func TestDerivedPropertiesInARingAreRefusedNamingEachKey(t *testing.T) {
	for _, c := range []struct {
		name    string
		derived []map[string]any
		ring    []string
	}{
		{"a property reading itself",
			[]map[string]any{reading("uniform", "@alfa + @uniform")},
			[]string{"uniform"}},
		{"a ring of two",
			[]map[string]any{reading("victor", "@uniform"), reading("uniform", "@victor")},
			[]string{"uniform", "victor"}},
		{"a ring of three",
			[]map[string]any{
				reading("whiskey", "@victor"),
				reading("victor", "@uniform"),
				reading("uniform", "@whiskey"),
			},
			[]string{"uniform", "victor", "whiskey"}},
		{"a ring read in a later part, after a part that reads none",
			[]map[string]any{
				reading("xray", "@alfa"),
				reading("victor", "@xray", "2", "@bravo + @uniform"),
				reading("uniform", "@xray + @victor"),
			},
			[]string{"uniform", "victor"}},
		{"a property that reads a ring without being in it",
			[]map[string]any{
				reading("sierra", "@victor"),
				reading("victor", "@uniform"),
				reading("uniform", "@victor"),
				reading("xray", "@uniform"),
			},
			[]string{"uniform", "victor"}},
		{"a property a ring reads that reads nothing back",
			[]map[string]any{
				reading("victor", "@sierra + @uniform"),
				reading("sierra", "@alfa"),
				reading("uniform", "@victor", "@sierra"),
			},
			[]string{"uniform", "victor"}},
		{"a ring of one read by a property declared before it",
			[]map[string]any{reading("sierra", "@whiskey"), reading("whiskey", "@whiskey")},
			[]string{"whiskey"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectFormRefusal(t, derivedOnly(t, c.derived...), "properties", ringRefusal(c.ring...))
		})
	}

	t.Run("a part's undeclared key is refused before a ring", func(t *testing.T) {
		dir := derivedOnly(t, reading("victor", "@victor"), reading("uniform", "@yankee"))
		_, field := declared(t, readJSONFile(t, filepath.Join(dir, "ruleset.json")), "uniform")
		expectFormRefusal(t, dir, field+".parts[0].expression", `references undeclared property "yankee"`)
	})
}

// VTT-1172
func TestARingsRefusalIsTheSameHoweverTheFileOrdersIt(t *testing.T) {
	const loads = 3
	three := []map[string]any{
		reading("uniform", "@whiskey"),
		reading("victor", "@uniform"),
		reading("whiskey", "@victor"),
	}
	two := []map[string]any{reading("xray", "@yankee"), reading("yankee", "@xray")}
	threes, twos := ringRefusal("uniform", "victor", "whiskey"), ringRefusal("xray", "yankee")

	refused := func(t *testing.T, want string, derived ...map[string]any) {
		t.Helper()
		dir := derivedOnly(t, derived...)
		for range loads {
			expectFormRefusal(t, dir, "properties", want)
		}
	}
	t.Run("one ring", func(t *testing.T) {
		for _, r := range orderings(three) {
			refused(t, threes, r...)
		}
		for _, s := range orderings(two) {
			refused(t, twos, s...)
		}
	})
	t.Run("two groups, whichever is declared first", func(t *testing.T) {
		for _, r := range orderings(three) {
			for _, s := range orderings(two) {
				refused(t, threes, r[0], s[0], r[1], s[1], r[2])
				refused(t, threes, s[0], r[0], r[1], s[1], r[2])
			}
		}
	})
	everyOrder := func(t *testing.T, want string, derived ...map[string]any) {
		t.Helper()
		for _, r := range orderings(derived) {
			refused(t, want, r...)
		}
	}

	t.Run("two keys each reading itself and the other", func(t *testing.T) {
		everyOrder(t, ringRefusal("uniform", "victor"),
			reading("uniform", "@uniform + @victor"),
			reading("victor", "@victor + @uniform"))
	})
	t.Run("four keys reading each other in three rings", func(t *testing.T) {
		all := ringRefusal("uniform", "victor", "whiskey", "xray")
		for _, c := range [][2][]string{
			{{"@uniform", "@whiskey"}, {"@whiskey", "@uniform"}},
			{{"@whiskey", "@uniform"}, {"@uniform", "@whiskey"}},
			{{"@uniform + @whiskey"}, {"@whiskey + @uniform"}},
			{{"@whiskey + @uniform"}, {"@uniform + @whiskey"}},
			{{"@whiskey + @uniform"}, {"@whiskey", "@uniform"}},
		} {
			everyOrder(t, all,
				reading("uniform", "@victor"),
				reading("victor", c[0]...),
				reading("whiskey", "@xray"),
				reading("xray", c[1]...))
		}
	})
	t.Run("the group holding the lowest key, declared last", func(t *testing.T) {
		everyOrder(t, ringRefusal("sierra"),
			reading("whiskey", "@victor"),
			reading("victor", "@whiskey"),
			reading("xray", "@xray"),
			reading("sierra", "@sierra"))
	})

	t.Run("a ring read from another ring", func(t *testing.T) {
		joined := []map[string]any{
			reading("uniform", "@whiskey"),
			reading("victor", "@xray", "@uniform"),
			reading("whiskey", "@victor"),
		}
		for _, r := range orderings(joined) {
			for _, s := range orderings(two) {
				refused(t, threes, r[0], s[0], r[1], s[1], r[2])
			}
		}
	})
	t.Run("two rings sharing a member", func(t *testing.T) {
		sharing := []map[string]any{
			reading("uniform", "@victor"),
			reading("victor", "@uniform", "@whiskey"),
			reading("whiskey", "@victor"),
		}
		for _, r := range orderings(sharing) {
			refused(t, threes, r...)
		}
	})
}

// VTT-1211
func TestDerivedKeysAreKeptEachAfterTheDerivedKeysItReads(t *testing.T) {
	for _, c := range []struct {
		name    string
		derived []map[string]any
		want    []string
	}{
		{"no derived property", nil, nil},
		{"a chain declared from its last reader to its first read",
			[]map[string]any{
				reading("whiskey", "@victor"),
				reading("victor", "@alfa", "@uniform"),
				reading("uniform", "@alfa"),
			},
			[]string{"uniform", "victor", "whiskey"}},
		{"a diamond",
			[]map[string]any{
				reading("xray", "@victor + @whiskey"),
				reading("whiskey", "@uniform"),
				reading("victor", "@uniform"),
				reading("uniform", "#tango"),
			},
			[]string{"uniform", "whiskey", "victor", "xray"}},
		{"properties that read no derived key stay in declared order",
			[]map[string]any{
				reading("whiskey", "@alfa"),
				reading("uniform", "1"),
				reading("victor", "@bravo"),
			},
			[]string{"whiskey", "uniform", "victor"}},
		{"a property free to come next comes in declared order",
			[]map[string]any{
				reading("whiskey", "@uniform"),
				reading("victor", "@alfa"),
				reading("uniform", "@alfa"),
			},
			[]string{"victor", "uniform", "whiskey"}},
		{"a property an earlier placing frees comes before a later free one",
			[]map[string]any{
				reading("whiskey", "@victor"),
				reading("victor", "@alfa"),
				reading("uniform", "@alfa"),
			},
			[]string{"victor", "whiskey", "uniform"}},
		{"a key read twice",
			[]map[string]any{
				reading("victor", "@uniform + @uniform", "@uniform"),
				reading("uniform", "@alfa"),
			},
			[]string{"uniform", "victor"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rs, err := rules.Load(derivedOnly(t, c.derived...))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(rs.DerivedOrder, c.want) {
				t.Errorf("DerivedOrder = %q, want %q", rs.DerivedOrder, c.want)
			}
		})
	}
}

// VTT-1211
func TestALadderOfDerivedPropertiesLoadsInItsOrder(t *testing.T) {
	const rungs = 40
	var derived []map[string]any
	var want []string
	for i := range rungs {
		left, right := fmt.Sprintf("left_%d", i), fmt.Sprintf("right_%d", i)
		below := "@alfa"
		if i > 0 {
			below = fmt.Sprintf("@left_%d + @right_%d", i-1, i-1)
		}
		derived = append([]map[string]any{reading(left, below), reading(right, below)}, derived...)
		want = append(want, left, right)
	}
	rs, err := rules.Load(derivedOnly(t, derived...))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rs.DerivedOrder, want) {
		t.Errorf("DerivedOrder = %q, want %q", rs.DerivedOrder, want)
	}
}
