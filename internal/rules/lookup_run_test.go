package rules_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type (
	recLookup = vttv1.AbilityUsed_Lookup
	recKey    = vttv1.AbilityUsed_Lookup_Key
	recAnswer = vttv1.AbilityUsed_Lookup_Number
)

const recCategory = vttv1.AbilityUsed_Operand_KIND_CATEGORY

// wordState holds ada, whose sheet refers to papa in mike, with bo and cy one
// square from her. Each holds brawn 2, its place in that order as grit, pool_a
// at 10, romeo as 3 and 5 over its grit, and of golf what golf names for it.
func wordState(golf map[string]string) *engine.State {
	st := newTestState()
	for i, id := range []string{"bo", "ada", "cy"} {
		grit := int32(slices.Index([]string{"ada", "bo", "cy"}, id))
		a := &vttv1.Actor{ActorId: id, Name: id,
			Attributes: map[string]int32{"brawn": 2, "grit": grit},
			Resources:  map[string]*vttv1.Resource{"pool_a": res(10, 30)},
			PerValue: map[string]*vttv1.PerValue{"romeo": {Numbers: map[string]int32{
				"lima": 3 + grit, "mike": 5 + grit}}}}
		if word, held := golf[id]; held {
			a.Categories = map[string]string{"golf": word}
		}
		st.Actors[id] = a
		putToken(st, "t-"+id, "s1", id, int32(i), 0)
	}
	st.Actors["ada"].References = map[string]*vttv1.Reference{"r-papa": {EntryId: "papa", Place: "mike"}}
	return st
}

func probeUse(targets ...string) *vttv1.UseAbility {
	cmd := useAbility("ada", "probe", targets...)
	cmd.ReferenceId = "r-papa"
	return cmd
}

func loadWords(t *testing.T, ability, values string, edit func(m map[string]any)) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(lookupRuleset(t, ability, values, edit))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

// probed is what a use of probe, running steps in a lap, appends.
func probed(t *testing.T, steps string, st *engine.State, roller rules.Roller, targets ...string) []*vttv1.Envelope {
	t.Helper()
	envs, err := rules.Resolve(loadWords(t, probe(steps), papaValues, nil), st, probeUse(targets...), roller)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return envs
}

// poolChanges is each change of pool_a among envs, as "actor delta".
func poolChanges(envs []*vttv1.Envelope) []string {
	var out []string
	for _, env := range envs {
		if c := env.GetResourceChanged(); c != nil && c.GetResource() == "pool_a" {
			out = append(out, fmt.Sprintf("%s %d", c.GetActorId(), c.GetDelta()))
		}
	}
	return out
}

func poolBy(amount string) string {
	return `{"effect": "resource_change", "resource": "pool_a", "by": "` + amount + `", "on": "target"}`
}

func wantSame[M proto.Message](t *testing.T, what string, got, want []M) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d, want %d\n got  %v\n want %v", what, len(got), len(want), got, want)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("%s[%d]:\n got  %v\n want %v", what, i, got[i], want[i])
		}
	}
}

func golfRead(scope vttv1.AbilityUsed_Operand_Scope, word string) *recOperand {
	return &recOperand{Scope: scope, Kind: recCategory, Key: "golf", Word: word}
}

// compareRuns is the half of TestACompareReadsACategory that runs the step.
func compareRuns(t *testing.T) {
	arms := `{"branch": "frame", "arms": {"solid": [` + poolBy("1") + `], "light": [` + poolBy("2") + `]}}`
	t.Run("an ordered category by its list's order", func(t *testing.T) {
		// What a target of charlie, of alfa and of bravo is to alfa: 1 for then.
		for is, want := range map[string][3]int{
			rules.AtLeast: {2, 1, 1}, rules.MoreThan: {2, 2, 1}, rules.AtMost: {1, 1, 2},
			rules.LessThan: {1, 2, 2}, rules.Equal: {2, 1, 2},
		} {
			steps := compareGolf("~target.golf", is, "alfa") + ", " + arms
			for i, held := range []string{"charlie", "alfa", "bravo"} {
				envs := probed(t, steps, wordState(map[string]string{"bo": held}), nil, "bo")
				if got := poolChanges(envs); !slices.Equal(got, []string{fmt.Sprintf("bo %d", want[i])}) {
					t.Errorf("%s is %s alfa: changes %v, want one of %d", held, is, got, want[i])
				}
			}
		}
	})
	t.Run("the read is recorded among compared", func(t *testing.T) {
		steps := compareGolf("~target.golf", rules.AtLeast, "alfa") + ", " + arms
		u := probed(t, steps, wordState(map[string]string{"bo": "bravo"}), nil, "bo")[0].GetAbilityUsed()
		wantSame(t, "compared", u.GetCompared(), []*recRoll{{Expression: "~target.golf", TargetId: "bo",
			Operands: []*recOperand{golfRead(recTarget, "bravo")}}})
		if len(u.GetRolls())+len(u.GetLookups()) != 0 {
			t.Errorf("rolls %v and lookups %v, want neither", u.GetRolls(), u.GetLookups())
		}
	})
	t.Run("the item's, not ordered, and the caster's", func(t *testing.T) {
		for step, want := range map[string]string{
			compareGolf("~item.kilo", rules.Equal, "lima"):       "bo 1",
			compareGolf("~item.kilo", rules.Equal, "mike"):       "bo 2",
			compareGolf("~caster.golf", rules.AtMost, "charlie"): "bo 1",
			compareGolf("~caster.golf", rules.MoreThan, "alfa"):  "bo 2",
		} {
			envs := probed(t, step+", "+arms, wordState(map[string]string{"ada": "charlie"}), nil, "bo")
			if got := poolChanges(envs); !slices.Equal(got, []string{want}) {
				t.Errorf("%s: changes %v, want %s", step, got, want)
			}
		}
	})
}

// VTT-1410
func TestAUseThatReadsACategoryNotHeldIsRefused(t *testing.T) {
	const notHeld = `: its sheet does not hold it`
	noGolf := func(actor string) string {
		return fmt.Sprintf(`actor %q has no value for category property "golf"`, actor) + notHeld
	}
	const noRomeo = `actor "bo" has no value for number property "romeo"` + notHeld
	both := map[string]string{"ada": "alfa", "bo": "alfa", "cy": "alfa"}
	without := func(actor string) map[string]string {
		golf := map[string]string{}
		for id, word := range both {
			if id != actor {
				golf[id] = word
			}
		}
		return golf
	}
	bare := func(st *engine.State) *engine.State {
		st.Actors["bo"].PerValue = nil
		return st
	}
	plain := bare(wordState(both))
	plain.Actors["bo"].Attributes["romeo"] = 4
	for name, c := range map[string]struct {
		steps   string
		st      *engine.State
		targets []string
		want    string
	}{
		"a compare step": {compareGolf("~target.golf", rules.Equal, "alfa"), wordState(without("bo")),
			[]string{"bo"}, `compare "frame": ` + noGolf("bo")},
		"a lookup step's key": {`{"let": "1", "as": "shove"}, ` + lookSierra, wordState(without("bo")),
			[]string{"bo"}, `lookup "sierra": ` + noGolf("bo")},
		"the word of a number read": {`{"let": "@item.quebec[~target.golf]", "as": "n"}`, wordState(without("bo")),
			[]string{"bo"}, `let "n": ` + noGolf("bo")},
		"a key of a lookup in an expression": {
			`{"let": "1 + lookup(sierra, tally, push: 1, frame: ~target.golf)", "as": "n"}`,
			wordState(without("bo")), []string{"bo"}, `let "n": ` + noGolf("bo")},
		"the caster's": {compareGolf("~caster.golf", rules.Equal, "alfa"), wordState(without("ada")),
			[]string{"bo"}, `compare "frame": ` + noGolf("ada")},
		"the second target of two": {poolBy("1") + ", " + compareGolf("~target.golf", rules.Equal, "alfa"),
			wordState(without("cy")), []string{"bo", "cy"}, `compare "frame": ` + noGolf("cy")},
		"a number per value": {`{"let": "@target.romeo[mike]", "as": "n"}`, bare(wordState(both)),
			[]string{"bo"}, `let "n": ` + noRomeo},
		"a number per value, by the item's category": {`{"let": "@target.romeo[~item.kilo]", "as": "n"}`,
			bare(wordState(both)), []string{"bo"}, `let "n": ` + noRomeo},
		"a number per value held as one plain number": {`{"let": "@target.romeo[mike]", "as": "n"}`, plain,
			[]string{"bo"}, `let "n": ` + noRomeo},
	} {
		t.Run(name, func(t *testing.T) {
			rs := loadWords(t, probe(c.steps), papaValues, nil)
			wantResolveRefusal(t, rs, c.st, probeUse(c.targets...), `rules: resolve: ability "probe" `+c.want)
		})
	}
	t.Run("a category held is read", func(t *testing.T) {
		probed(t, compareGolf("~target.golf", rules.Equal, "alfa"), wordState(both), nil, "bo", "cy")
	})
}

// entryNumberRuns is the half of TestAnEntryWritesANumberPerValueOfACategory
// that runs a read.
func entryNumberRuns(t *testing.T) {
	const src = "1d(@item.quebec[~target.golf]) + @item.quebec[alfa]"
	const banded = `{"heft": 2, "kilo": "lima", "quebec": [{"up_to": "alfa", "value": 4}, {"value": 10}]}`
	for name, c := range map[string]struct {
		values, held string
		sides, alfa  int32
	}{
		"one number for each value, the last":  {papaValues, "bravo", 12, 8},
		"one number for each value, the first": {papaValues, "charlie", 6, 8},
		"bands, the value a band reaches":      {banded, "alfa", 4, 4},
		"bands, the open band":                 {banded, "bravo", 10, 4},
	} {
		t.Run(name, func(t *testing.T) {
			rs := loadWords(t, probe(`{"roll": "`+src+`", "as": "shove"}`), c.values, nil)
			roller := &recordingSeqRoller{val: 1}
			envs, err := rules.Resolve(rs, wordState(map[string]string{"bo": c.held}), probeUse("bo"), roller)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if want := [][2]int{{1, int(c.sides)}}; !equalCallSeqs(roller.calls, want) {
				t.Errorf("rolled %v, want %v", roller.calls, want)
			}
			wantSame(t, "rolls", envs[0].GetAbilityUsed().GetRolls(), []*recRoll{{Expression: src,
				Results: []int32{1}, Sides: []int32{c.sides}, Total: 1 + c.alfa, TargetId: "bo",
				Operands: []*recOperand{
					{Scope: recItem, Kind: recNumber, Key: "quebec", Value: c.sides, Word: c.held, WordScope: recTarget},
					golfRead(recTarget, c.held),
					{Scope: recItem, Kind: recNumber, Key: "quebec", Value: c.alfa, Word: "alfa"}}}})
		})
	}
}

// derivedOf is the one derived property of a ruleset whose part is
// expression, computed for bo of st.
func derivedOf(t *testing.T, expression string, st *engine.State) rules.DerivedValue {
	t.Helper()
	rs, err := rules.Load(partRuleset(t, expression))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := rs.Derived(st, "bo")
	if len(got) != 1 {
		t.Fatalf("Derived = %+v, want one value", got)
	}
	return got[0]
}

// VTT-1411, VTT-1412
func TestASheetHoldsANumberPerValueOfACategory(t *testing.T) {
	held := map[string]string{"bo": "alfa"}
	t.Run("a step reads it with a word", func(t *testing.T) {
		const src = "@target.romeo[~item.kilo] + @caster.romeo[mike] * 10"
		u := probed(t, `{"let": "`+src+`", "as": "n"}`, wordState(held), nil, "bo")[0].GetAbilityUsed()
		wantSame(t, "compared", u.GetCompared(), []*recRoll{{Expression: src, Total: 54, TargetId: "bo",
			Operands: []*recOperand{
				{Scope: recTarget, Kind: recNumber, Key: "romeo", Value: 4, Word: "lima", WordScope: recItem},
				{Scope: recItem, Kind: recCategory, Key: "kilo", Word: "lima"},
				{Scope: recCaster, Kind: recNumber, Key: "romeo", Value: 5, Word: "mike"}}}})
	})
	t.Run("a part reads it with a word", func(t *testing.T) {
		got := derivedOf(t, "@romeo[mike] * 10 + @romeo[lima]", wordState(held))
		if got.Absent() || got.Total != 64 {
			t.Errorf("the value = %+v, want 64", got)
		}
		st := wordState(held)
		st.Actors["bo"].PerValue = nil
		st.Actors["bo"].Attributes["romeo"] = 9
		if got := derivedOf(t, "@romeo[mike] + @brawn", st); got.Missing != "romeo" || got.Fault != "" {
			t.Errorf("the value = %+v, want it absent for romeo", got)
		}
		st = wordState(held)
		delete(st.Actors["bo"].PerValue["romeo"].Numbers, "mike")
		if got := derivedOf(t, "@romeo[mike] + @brawn", st); got.Missing != "romeo" {
			t.Errorf("the value = %+v, want it absent for romeo", got)
		}
	})
	t.Run("by a category the sheet holds", func(t *testing.T) {
		const src = "@target.victor[~caster.golf] + @target.victor_d"
		rs := loadWords(t, probe(`{"let": "`+src+`", "as": "n"}`), papaValues, func(m map[string]any) {
			m["properties"] = append(m["properties"].([]any), perProp("victor", "golf"), propDoc{"key": "victor_d",
				"type": "derived", "name": "V", "description": "D",
				"parts": []any{propDoc{"name": "P", "expression": "@victor[~golf] * 100"}}})
		})
		st := wordState(map[string]string{"ada": "charlie", "bo": "bravo"})
		for _, id := range []string{"ada", "bo"} {
			st.Actors[id].PerValue["victor"] = &vttv1.PerValue{Numbers: map[string]int32{"charlie": 1, "alfa": 2, "bravo": 3}}
		}
		envs, err := rules.Resolve(rs, st, probeUse("bo"), nil)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		wantSame(t, "compared", envs[0].GetAbilityUsed().GetCompared(), []*recRoll{{Expression: src, Total: 301,
			TargetId: "bo", Operands: []*recOperand{
				{Scope: recTarget, Kind: recNumber, Key: "victor", Value: 1, Word: "charlie", WordScope: recCaster},
				golfRead(recCaster, "charlie"),
				{Scope: recTarget, Kind: recNumber, Key: "victor_d", Value: 300, Parts: []*recPart{{Name: "P", Value: 300}}}}}})
		delete(st.Actors["bo"].Categories, "golf")
		wantResolveRefusal(t, rs, st, probeUse("bo"), `rules: resolve: ability "probe" let "n": `+
			`actor "bo" has no value for derived property "victor_d": the sheet holds no "golf"`)
	})
}

// lookupStepRuns is the half of TestALookupStepBindsTheAnswer that runs it.
func lookupStepRuns(t *testing.T) {
	t.Run("the word as a label, the number as a number", func(t *testing.T) {
		steps := strings.Join([]string{rollShove, lookSierra, `{"outcome": "result", "from": "shove"}`, everyResult}, ", ")
		for _, c := range []struct {
			face    int
			held    string
			word    string
			changes []string
		}{
			{16, "alfa", "down", []string{"bo -4"}}, {16, "charlie", "down", []string{"bo -4"}},
			{16, "bravo", "swayed", nil}, {13, "charlie", "down", []string{"bo -2"}},
			{13, "alfa", "held", nil}, {14, "alfa", "down", []string{"bo -2"}}, {7, "charlie", "held", nil},
		} {
			envs := probed(t, steps, wordState(map[string]string{"bo": c.held}), useRoller{face: c.face}, "bo")
			outcomes := envs[0].GetAbilityUsed().GetOutcomes()
			if len(outcomes) != 1 || outcomes[0].GetResult() != c.word || outcomes[0].GetTotal() != int32(c.face+2) {
				t.Errorf("a %d against %s: outcomes %v, want %s", c.face, c.held, outcomes, c.word)
			}
			if got := poolChanges(envs); !slices.Equal(got, c.changes) {
				t.Errorf("a %d against %s: changes %v, want %v", c.face, c.held, got, c.changes)
			}
		}
	})
	t.Run("a key by a label, a key by the item's category, and no word", func(t *testing.T) {
		steps := strings.Join([]string{rollShove, temper("sour", "glad"),
			`{"lookup": "tango", "keys": {"mood": "temper"}, "word": "how", "numbers": {"tally": "t"}}`,
			`{"lookup": "uniform", "keys": {"kind": "~item.kilo"}, "numbers": {"tally": "n"}}`,
			`{"let": "$n * 10 + $t", "as": "m"}`,
			`{"branch": "how", "arms": {"grim": [` + poolBy("$m") + `], "fine": [` + poolBy("0 - $m") + `]}}`}, ", ")
		for face, want := range map[int]string{16: "bo 11", 1: "bo -12"} {
			envs := probed(t, steps, wordState(nil), useRoller{face: face}, "bo")
			if got := poolChanges(envs); !slices.Equal(got, []string{want}) {
				t.Errorf("a %d: changes %v, want %s", face, got, want)
			}
		}
	})
	held := wordState(map[string]string{"bo": "alfa"})
	t.Run("a key the wire cannot hold", func(t *testing.T) {
		steps := strings.Replace(lookSierra, "$shove", "2000000000 + 2000000000", 1)
		wantResolveRefusal(t, loadWords(t, probe(steps), papaValues, nil), held, probeUse("bo"),
			`rules: resolve: ability "probe" lookup "sierra" key "push" value 4000000000 is outside the int32 wire range [-2147483648, 2147483647]`)
	})
	t.Run("an answer whose number cannot be computed", func(t *testing.T) {
		dir := lookupRuleset(t, probe(`{"let": "18", "as": "shove"}, `+lookSierra), papaValues, nil)
		chart := sierraChart()
		at(chart, "rows", 2, "answers", 0)["tally"] = "1 / ($push - 18)"
		writeJSONFile(t, filepath.Join(dir, "charts", "sierra.json"), chart)
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		wantResolveRefusal(t, rs, held, probeUse("bo"), `rules: resolve: ability "probe" lookup "sierra": `+
			`rules: chart "sierra": number "tally": rules: expr: division by zero`)
	})
}

// answerReadRuns is the half of TestAnExpressionReadsAnAnswersNumber that
// evaluates the read.
func answerReadRuns(t *testing.T) {
	held := map[string]string{"bo": "alfa"}
	t.Run("in a step, and no lookup is recorded for it", func(t *testing.T) {
		const first = "1d20 + lookup(sierra, tally, push: @caster.brawn + 16, frame: ~target.golf)"
		const second = "lookup(tango, tally, mood: glad) * 10 + lookup(uniform, tally, kind: ~item.kilo)"
		const third = "lookup(sierra, tally, frame: ~target.golf, push: 1d20) + @target.grit"
		steps := strings.Join([]string{`{"roll": "` + first + `", "as": "shove"}`, `{"let": "` + second + `", "as": "n"}`,
			`{"roll": "` + third + `", "as": "more"}`}, ", ")
		u := probed(t, steps, wordState(held), useRoller{face: 17}, "bo")[0].GetAbilityUsed()
		brawn := &recOperand{Scope: recCaster, Kind: recNumber, Key: "brawn", Value: 2}
		wantSame(t, "rolls", u.GetRolls(), []*recRoll{
			{Expression: first, Results: []int32{17}, Sides: []int32{20}, Total: 21, TargetId: "bo",
				Operands: []*recOperand{brawn, golfRead(recTarget, "alfa")}},
			{Expression: third, Results: []int32{17}, Sides: []int32{20}, Total: 4, TargetId: "bo",
				Operands: []*recOperand{golfRead(recTarget, "alfa"),
					{Scope: recTarget, Kind: recNumber, Key: "grit", Value: 1}}}})
		wantSame(t, "compared", u.GetCompared(), []*recRoll{{Expression: second, Total: 21, TargetId: "bo",
			Operands: []*recOperand{{Scope: recItem, Kind: recCategory, Key: "kilo", Word: "lima"}}}})
		if len(u.GetLookups()) != 0 {
			t.Errorf("lookups = %v, want none: no lookup step ran", u.GetLookups())
		}
	})
	const part = "lookup(sierra, tally, push: @brawn + @romeo[lima] * 4, frame: ~golf) + lookup(tango, tally, mood: glad)"
	t.Run("in a part, from the actor's own values", func(t *testing.T) {
		got := derivedOf(t, part, wordState(held))
		if got.Absent() || got.Total != 6 || len(got.Parts) != 1 || got.Parts[0] != (rules.PartValue{Name: "P", Value: 6}) {
			t.Errorf("the value = %+v, want 6 in one part", got)
		}
		if got := derivedOf(t, part, wordState(map[string]string{"bo": "bravo"})); got.Total != 3 {
			t.Errorf("the value for bravo = %+v, want 3", got)
		}
	})
	t.Run("in a part, absent with its reason", func(t *testing.T) {
		if got := derivedOf(t, part, wordState(nil)); got.Missing != "golf" || got.Fault != "" || got.Total != 0 {
			t.Errorf("the value = %+v, want it absent for golf", got)
		}
		st := wordState(nil)
		st.Actors["bo"].PerValue = nil
		if got := derivedOf(t, part, st); got.Missing != "romeo" {
			t.Errorf("the value = %+v, want it absent for romeo, the first read", got)
		}
		over := derivedOf(t, "lookup(sierra, tally, push: 1 / (@brawn - @brawn), frame: ~golf)", wordState(held))
		if want := `part "P" of "sierra_d": rules: expr: division by zero`; over.Fault != want {
			t.Errorf("the fault = %q, want %q", over.Fault, want)
		}
	})
	t.Run("a use reading the derived value", func(t *testing.T) {
		rs := loadWords(t, probe(`{"let": "@target.sierra_d", "as": "n"}`), papaValues, func(m map[string]any) {
			m["properties"] = append(m["properties"].([]any), propDoc{"key": "sierra_d", "type": "derived", "name": "S",
				"description": "D", "parts": []any{propDoc{"name": "P", "expression": part}}})
		})
		envs, err := rules.Resolve(rs, wordState(held), probeUse("bo"), nil)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		wantSame(t, "compared", envs[0].GetAbilityUsed().GetCompared(), []*recRoll{{Expression: "@target.sierra_d",
			Total: 6, TargetId: "bo", Operands: []*recOperand{{Scope: recTarget, Kind: recNumber, Key: "sierra_d",
				Value: 6, Parts: []*recPart{{Name: "P", Value: 6}}}}}})
		wantResolveRefusal(t, rs, wordState(nil), probeUse("bo"), `rules: resolve: ability "probe" let "n": `+
			`actor "bo" has no value for derived property "sierra_d": the sheet holds no "golf"`)
	})
}

// VTT-1419
func TestALookupIsRecordedInTheUse(t *testing.T) {
	procedure := `[{"roll": "1d20", "as": "first"}, ` +
		`{"compare": "first", "is": "at_least", "against": "10", "then": "sour", "else": "glad", "as": "temper"}, ` +
		`{"each": "target", "steps": [` + rollShove + `, {"lookup": "sierra", "keys": {"frame": "~target.golf", ` +
		`"push": "$shove + @target.grit"}, "word": "result", "numbers": {}}]}, ` +
		`{"lookup": "tango", "keys": {"mood": "temper"}, "word": "how", "numbers": {"tally": "t"}}]`
	rs := loadWords(t, probeOf(`"item": {"place": "mike", "form": "oscar"},`, procedure), papaValues, nil)
	st := wordState(map[string]string{"bo": "alfa", "cy": "bravo"})
	envs, err := rules.Resolve(rs, st, probeUse("cy", "bo"), useRoller{face: 16})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	sierra := func(target, held, word string, grit, tally int32) *recLookup {
		return &recLookup{Chart: "sierra", TargetId: target, Word: word,
			Keys: []*recKey{
				{Name: "push", Number: 18 + grit, Operands: []*recOperand{{Key: "shove", Value: 18},
					{Scope: recTarget, Kind: recNumber, Key: "grit", Value: grit}}},
				{Name: "frame", Word: held, Operands: []*recOperand{golfRead(recTarget, held)}}},
			Numbers: []*recAnswer{{Name: "tally", Value: tally}}}
	}
	wantSame(t, "lookups", envs[0].GetAbilityUsed().GetLookups(), []*recLookup{
		sierra("cy", "bravo", "swayed", 2, 1), sierra("bo", "alfa", "down", 1, 5),
		{Chart: "tango", Word: "grim", Keys: []*recKey{{Name: "mood", Word: "sour", Operands: []*recOperand{{Key: "temper", Word: "sour"}}}},
			Numbers: []*recAnswer{{Name: "tally", Value: 1}}}})
	if len(envs) != 1 {
		t.Errorf("the use appended %d events, want its AbilityUsed alone", len(envs))
	}
}

// VTT-1430
func TestANumberReadForACategorysWordRecordsItsScope(t *testing.T) {
	state := func() *engine.State {
		st := wordState(map[string]string{"ada": "charlie", "bo": "bravo"})
		for _, id := range []string{"ada", "bo"} {
			st.Actors[id].PerValue["victor"] = &vttv1.PerValue{Numbers: map[string]int32{"charlie": 1, "alfa": 2, "bravo": 3}}
		}
		return st
	}
	const unset = vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED
	for src, want := range map[string]vttv1.AbilityUsed_Operand_Scope{
		"@item.quebec[~target.golf]":   recTarget,
		"@caster.victor[~target.golf]": recTarget,
		"@target.victor[~caster.golf]": recCaster,
		"@target.romeo[~item.kilo]":    recItem,
		"@item.quebec[alfa]":           unset,
		"@caster.victor[bravo]":        unset,
	} {
		steps := map[string]string{
			"a roll":              `{"roll": "1d20 + ` + src + `", "as": "shove"}`,
			"a die's size":        `{"roll": "1d(` + src + `)", "as": "shove"}`,
			"a let":               `{"let": "` + src + `", "as": "shove"}`,
			"a read of a chart":   `{"let": "lookup(sierra, tally, push: ` + src + `, frame: ~target.golf)", "as": "shove"}`,
			"a lookup step's key": `{"lookup": "sierra", "keys": {"frame": "~target.golf", "push": "` + src + `"}, "word": "how", "numbers": {}}`,
		}
		for where, step := range steps {
			rs := loadWords(t, probe(step), papaValues, func(m map[string]any) {
				m["properties"] = append(m["properties"].([]any), perProp("victor", "golf"))
			})
			envs, err := rules.Resolve(rs, state(), probeUse("bo"), useRoller{face: 3})
			if err != nil {
				t.Fatalf("%s of %s: Resolve: %v", where, src, err)
			}
			u := envs[0].GetAbilityUsed()
			var read []*recOperand
			for _, r := range slices.Concat(u.GetRolls(), u.GetCompared()) {
				read = append(read, r.GetOperands()...)
			}
			for _, l := range u.GetLookups() {
				for _, k := range l.GetKeys() {
					read = append(read, k.GetOperands()...)
				}
			}
			numbers := 0
			for _, o := range read {
				if o.GetKind() != recNumber {
					if o.GetWordScope() != unset {
						t.Errorf("%s of %s: the category read %v holds a word_scope, want none", where, src, o)
					}
					continue
				}
				numbers++
				if o.GetWord() == "" || o.GetWordScope() != want {
					t.Errorf("%s of %s: the number's operand is %v, want its word with word_scope %v", where, src, o, want)
				}
			}
			if numbers != 1 {
				t.Errorf("%s of %s: %d number operands among %v, want one", where, src, numbers, read)
			}
		}
	}
}
