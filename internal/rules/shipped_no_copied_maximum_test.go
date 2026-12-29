package rules_test

import (
	"slices"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func shippedRolledAgainst(rs *rules.Ruleset) []rules.Property {
	var out []rules.Property
	for _, p := range rs.Properties {
		read := false
		for _, cp := range rs.Compiled {
			for _, c := range stepsOf[rules.CompareStep](cp) {
				read = read || c.Against.String() == "@target."+p.Key
			}
		}
		if read && p.Type == rules.PropertyDerived {
			out = append(out, p)
		}
	}
	return out
}

func shippedWornSum(rs *rules.Ruleset) []string {
	var out []string
	for _, pl := range rs.Places {
		if pl.Abilities || pl.Copies || len(pl.Forms) != 1 {
			continue
		}
		for _, k := range qasiForm(rs, pl.Forms[0]).Properties {
			out = append(out, "sum("+pl.Key+", "+k+")")
		}
	}
	return out
}

func TestTheShippedRulesetDeclaresNoCopyOfAMaximum(t *testing.T) {
	rs := qasiLoadShipped(t)
	numbers := map[string]bool{}
	listed := map[string]bool{}
	for _, f := range rs.Forms {
		for _, k := range f.Properties {
			listed[k] = true
		}
	}
	for _, p := range rs.Properties {
		numbers[p.Key] = p.Type == rules.PropertyNumber
	}
	resources := 0
	for _, p := range rs.Properties {
		if p.Type != rules.PropertyResource {
			continue
		}
		resources++
		if copied := "max_" + p.Key; numbers[copied] {
			t.Errorf("number %q copies the maximum of resource %q", copied, p.Key)
		}
		for i, th := range p.Resource.Thresholds {
			if read, _ := th.When.Refs(); len(read) != 0 {
				t.Errorf("threshold %d of %q reads the numbers %q, want only %q's own values", i, p.Key, read, p.Key)
			}
		}
	}
	if resources == 0 {
		t.Fatal("the shipped ruleset declares no resource")
	}

	against := shippedRolledAgainst(rs)
	sums := shippedWornSum(rs)
	if len(against) != 1 || len(sums) != 1 {
		t.Fatalf("derived properties an ability rolls against: %d, want 1; sums over the place of one form: %v, want 1",
			len(against), sums)
	}
	d := against[0]
	base := "base_" + d.Key
	if !numbers[base] || listed[base] {
		t.Errorf("%q is not a number of the sheet's own", base)
	}
	var got []string
	for _, part := range d.Parts {
		got = append(got, part.ExpressionSrc)
	}
	if want := []string{"@" + base, sums[0]}; !slices.Equal(got, want) {
		t.Errorf("%q's parts read %q, want %q", d.Key, got, want)
	}
}
