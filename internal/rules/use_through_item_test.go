package rules_test

import (
	"errors"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// itemState holds ada, whose sheet refers to the fixture's entries, and bo,
// one square from her.
func itemState() *engine.State {
	st := newTestState()
	st.Actors["ada"] = &vttv1.Actor{ActorId: "ada", Name: "ada", References: map[string]*vttv1.Reference{
		"r-echo":       {EntryId: "echo", Place: "mike"},
		"r-foxtrot":    {EntryId: "foxtrot", Place: "mike"},
		"r-delta":      {EntryId: "delta", Place: "kilo", State: "lima"},
		"r-delta-mike": {EntryId: "delta", Place: "mike"},
		"r-gone":       {EntryId: "uniform", Place: "mike"},
		"r-hotel":      {EntryId: "hotel", Place: "november"},
	}}
	putActor(st, "bo", map[string]int32{"footing": 0}, map[string]*vttv1.Resource{"drink": res(0, 30)})
	putToken(st, "ta", "s1", "ada", 0, 0)
	putToken(st, "tb", "s1", "bo", 1, 0)
	return st
}

func itemUse(ability, reference string, targets ...string) *vttv1.UseAbility {
	cmd := useAbility("ada", ability, targets...)
	cmd.ReferenceId = reference
	return cmd
}

func wantResolveRefusal(t *testing.T, rs *rules.Ruleset, st *engine.State, cmd *vttv1.UseAbility, want string) {
	t.Helper()
	envs, err := rules.Resolve(rs, st, cmd, &queueRoller{})
	if err == nil || err.Error() != want {
		t.Fatalf("Resolve = %v, want %q", err, want)
	}
	wantNoEvents(t, envs)
}

// VTT-1089
func TestOneAbilityUsedThroughTwoEntriesRollsEachEntrysValues(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for _, c := range []struct {
		ref   string
		sides int
	}{{"r-echo", 6}, {"r-foxtrot", 8}} {
		t.Run(c.ref, func(t *testing.T) {
			roller := &recordingSeqRoller{val: 1}
			envs, err := rules.Resolve(rs, itemState(), itemUse("golf", c.ref, "bo"), roller)
			if err != nil {
				t.Fatal(err)
			}
			if want := [][2]int{{1, 20}, {2, c.sides}}; !equalCallSeqs(roller.calls, want) {
				t.Fatalf("rolled %v, want %v", roller.calls, want)
			}
			assertEnvelopes(t, envs, []*vttv1.Envelope{
				envAbilityUsed(&vttv1.AbilityUsed{
					ActorId: "ada", AbilityId: "golf", TargetIds: []string{"bo"},
					Rolls: []*vttv1.AbilityUsed_Roll{
						{Expression: "1d20 + @item.quebec", Results: []int32{1}, Total: 3, TargetId: "bo"},
						{Expression: "((@item.quebec)d(@item.romeo))", Results: []int32{1, 1}, Total: 2, TargetId: "bo"},
					},
					OutcomeSummary: "Golf on bo: hit, rolled 3",
					Compared:       []*vttv1.AbilityUsed_Roll{vsOf("bo", "@target.footing", 0)},
					Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: "bo", Result: "hit", Total: 3}},
					ReferenceId:    c.ref, EntryId: c.ref[len("r-"):],
				}),
				envResourceChanged("bo", "drink", 2, 2, "ability:golf:hit"),
				envConditionApplied("bo", "dazed-by-ale", "threshold:drink"),
			})
		})
	}
}

// VTT-1089
func TestAUseReadsItsItemInAVsAndInAnUnconditionalDelta(t *testing.T) {
	f := itemBase(t)
	f.atom("item-contest")["vs"] = "@target.footing + @item.romeo"
	rs := f.mustLoad(t)
	for ref, want := range map[string]struct {
		word string
		vs   int32
	}{"r-echo": {"hit", 6}, "r-foxtrot": {"miss", 8}} {
		envs, err := rules.Resolve(rs, itemState(), itemUse("golf", ref, "bo"), &queueRoller{queue: []int{5, 1, 1}})
		if err != nil {
			t.Fatal(err)
		}
		u := envs[0].GetAbilityUsed()
		if got := u.GetOutcomeSummary(); got != "Golf on bo: "+want.word+", rolled 7" {
			t.Errorf("through %s: %q, want %q with a roll of 7", ref, got, want.word)
		}
		if got := u.GetCompared(); len(got) != 1 || got[0].GetTotal() != want.vs {
			t.Errorf("through %s: compared %v, want one totalling %d", ref, got, want.vs)
		}
	}
	st := itemState()
	st.Actors["ada"].Resources = map[string]*vttv1.Resource{"tango": res(2, 2)}
	envs, err := rules.Resolve(rs, st, itemUse("india", "r-delta", "bo"), &queueRoller{})
	if err != nil {
		t.Fatal(err)
	}
	assertEnvelopes(t, envs, []*vttv1.Envelope{
		envAbilityUsed(&vttv1.AbilityUsed{ActorId: "ada", AbilityId: "india", TargetIds: []string{"bo"},
			Rolls:          []*vttv1.AbilityUsed_Roll{{Expression: "(@item.romeo)", Total: 4, TargetId: "bo"}},
			OutcomeSummary: "India on bo", ReferenceId: "r-delta", EntryId: "delta"}),
		envResourceChanged("ada", "tango", -1, 1, "ability:india:usage"),
		envResourceChanged("bo", "drink", 4, 4, "ability:india:effect"),
		envConditionApplied("bo", "dazed-by-ale", "threshold:drink"),
	})
}

// VTT-1089
func TestEvalScopedReadsAnItemRefFromTheItemsValues(t *testing.T) {
	caster := rules.EvalContext{Attrs: map[string]int{"vim": 1, "quebec": 5}}
	target := rules.EvalContext{Attrs: map[string]int{"quebec": 7}}
	got, err := rules.EvalScoped(mustParse(t, "@item.quebec * 10 + @caster.vim"), caster, target,
		map[string]int{"quebec": 3}, nil)
	if err != nil || got != 31 {
		t.Fatalf("EvalScoped = %d, %v, want 31", got, err)
	}
	for _, c := range []struct {
		src  string
		item map[string]int
		want string
	}{
		{"@item.romeo", map[string]int{"quebec": 3}, `rules: expr: unknown value "romeo" for item`},
		{"@item.quebec", nil, `rules: expr: unknown value "quebec" for item`},
		{"#item.quebec", map[string]int{"quebec": 3},
			"rules: expr: resource reference #item.quebec not allowed: an item holds number values only"},
	} {
		if _, err := rules.EvalScoped(mustParse(t, c.src), caster, target, c.item, nil); err == nil || err.Error() != c.want {
			t.Errorf("EvalScoped(%s) = %v, want %q", c.src, err, c.want)
		}
	}
	if _, err := rules.Eval(mustParse(t, "@item.quebec"), rules.EvalContext{Attrs: map[string]int{"quebec": 3}}, nil); err == nil {
		t.Error("Eval read @item.quebec in a single-actor position")
	}
}

func TestParseReadsItemAsAThirdScope(t *testing.T) {
	refs := mustParse(t, "@item.quebec + #item.romeo").ScopedRefs()
	want := []rules.ScopedRef{{Sigil: '@', Scope: rules.ScopeItem, Name: "quebec"}, {Sigil: '#', Scope: rules.ScopeItem, Name: "romeo"}}
	if len(refs) != 2 || refs[0] != want[0] || refs[1] != want[1] {
		t.Fatalf("ScopedRefs = %+v, want %+v", refs, want)
	}
	if _, err := rules.Parse("@Item.quebec"); err == nil {
		t.Error("Parse read @Item as a scope")
	}
	_, err := rules.Parse("@this.quebec")
	var pe *rules.ParseError
	if !errors.As(err, &pe) || pe.Msg != `unknown scope "this" (valid scopes: caster, target, item)` {
		t.Errorf("Parse(@this.quebec) = %v", err)
	}
}

// VTT-1090
func TestItemFaultAnswersEachWayAUsesReferenceDoesNotFitItsAbility(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for _, c := range []struct {
		name string
		cmd  *vttv1.UseAbility
		want string
	}{
		{"no reference", itemUse("golf", ""), `rules: resolve: actor "ada" uses ability "golf" naming no reference, ` +
			`and the ability draws an item of form "zulu" from place "mike"`},
		{"a reference the sheet does not hold", itemUse("golf", "r-nope"), `rules: resolve: actor "ada" uses ability ` +
			`"golf" through reference "r-nope", which the actor's sheet does not hold`},
		{"a reference in another place", itemUse("india", "r-delta-mike"), `rules: resolve: actor "ada" uses ability ` +
			`"india" through reference "r-delta-mike", which is in place "mike", not "kilo"`},
		{"an entry of another form", itemUse("golf", "r-delta-mike"), `rules: resolve: actor "ada" uses ability ` +
			`"golf" through reference "r-delta-mike", whose entry "delta" is not of form "zulu"`},
		{"an entry the catalogue does not hold", itemUse("juliet", "r-gone"), `rules: resolve: actor "ada" uses ` +
			`ability "juliet" through reference "r-gone", whose entry "uniform" is not of form "zulu"`},
		{"a reference to an ability", itemUse("golf", "r-hotel"), `rules: resolve: actor "ada" uses ability ` +
			`"golf" through reference "r-hotel", which is in place "november", not "mike"`},
		{"a reference for an ability naming no item", itemUse("hotel", "r-echo"), `rules: resolve: actor "ada" ` +
			`uses ability "hotel" through reference "r-echo", and the ability draws no item`},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := itemState()
			if err := rs.ItemFault(st.Actors["ada"], c.cmd); err == nil || err.Error() != c.want {
				t.Fatalf("ItemFault = %v, want %q", err, c.want)
			}
			c.cmd.TargetIds = []string{"bo"}
			wantResolveRefusal(t, rs, st, c.cmd, c.want)
		})
	}
}

// VTT-1090
func TestItemFaultAnswersNilForAReferenceThatFitsAndForAnAbilityDrawingNone(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	ada := itemState().Actors["ada"]
	for _, cmd := range []*vttv1.UseAbility{
		itemUse("golf", "r-echo"), itemUse("golf", "r-foxtrot"), itemUse("juliet", "r-foxtrot"),
		itemUse("india", "r-delta"), itemUse("hotel", ""), itemUse("fists", ""), itemUse("uniform", "r-echo"),
	} {
		if err := rs.ItemFault(ada, cmd); err != nil {
			t.Errorf("ItemFault(%s through %q) = %v", cmd.GetAbilityId(), cmd.GetReferenceId(), err)
		}
	}
}

// VTT-1090
func TestTheItemIsReadBeforeTheTargetsTheResourceAndTheRange(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	const nope = `rules: resolve: actor "ada" uses ability "golf" through reference "r-nope", which the actor's sheet does not hold`
	far := itemState()
	putToken(far, "tb", "s1", "bo", 5, 0)
	for _, c := range []struct {
		name string
		st   *engine.State
		cmd  *vttv1.UseAbility
		want string
	}{
		{"no target", itemState(), itemUse("golf", "r-nope"), nope},
		{"an unknown target", itemState(), itemUse("golf", "r-nope", "zed"), nope},
		{"a target out of range", far, itemUse("golf", "r-nope", "bo"), nope},
		{"a resource the sheet lacks", itemState(), itemUse("india", "", "bo"), `rules: resolve: actor "ada" uses ` +
			`ability "india" naming no reference, and the ability draws an item of form "yankee" from place "kilo"`},
		{"after the ability", itemState(), itemUse("uniform", "r-nope", "bo"), `rules: resolve: unknown ability "uniform"`},
	} {
		t.Run(c.name, func(t *testing.T) { wantResolveRefusal(t, rs, c.st, c.cmd, c.want) })
	}
	cmd := itemUse("golf", "r-nope", "bo")
	cmd.ActorId = "zed"
	wantResolveRefusal(t, rs, itemState(), cmd, `rules: resolve: unknown actor "zed"`)
}

// VTT-1095
func TestAReachTakenFromTheItemIsTheValueTheUsesEntryHolds(t *testing.T) {
	rs := itemBase(t).mustLoad(t)
	for _, c := range []struct {
		ref   string
		reach int32
		out   string
	}{
		{"r-echo", 6, `rules: resolve: target actor "bo" is out of range for ability "juliet" (distance 7 > range 6)`},
		{"r-foxtrot", 8, `rules: resolve: target actor "bo" is out of range for ability "juliet" (distance 9 > range 8)`},
	} {
		t.Run(c.ref, func(t *testing.T) {
			for _, x := range []int32{1, c.reach} {
				st := itemState()
				putToken(st, "tb", "s1", "bo", x, 0)
				if _, err := rules.Resolve(rs, st, itemUse("juliet", c.ref, "bo"), &queueRoller{}); err != nil {
					t.Errorf("at %d: %v", x, err)
				}
			}
			st := itemState()
			putToken(st, "tb", "s1", "bo", c.reach+1, 0)
			wantResolveRefusal(t, rs, st, itemUse("juliet", c.ref, "bo"), c.out)
		})
	}
}

// VTT-1095
func TestAReachTakenFromTheItemIsReadAfterWhatTheEntryExtends(t *testing.T) {
	f := itemBase(t)
	f.entries["foxtrot"]["values"] = itemDoc{"quebec": 3}
	rs := f.mustLoad(t)
	st := itemState()
	putToken(st, "tb", "s1", "bo", 6, 0)
	if _, err := rules.Resolve(rs, st, itemUse("juliet", "r-foxtrot", "bo"), &queueRoller{}); err != nil {
		t.Fatalf("at 6: %v", err)
	}
	putToken(st, "tb", "s1", "bo", 7, 0)
	wantResolveRefusal(t, rs, st, itemUse("juliet", "r-foxtrot", "bo"),
		`rules: resolve: target actor "bo" is out of range for ability "juliet" (distance 7 > range 6)`)
}
