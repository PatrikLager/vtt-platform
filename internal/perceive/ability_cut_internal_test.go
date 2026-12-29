package perceive

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

type operand = vttv1.AbilityUsed_Operand

func read(scope vttv1.AbilityUsed_Operand_Scope, key string, value int32, parts ...*vttv1.AbilityUsed_Operand_Part) *operand {
	return &operand{Scope: scope, Kind: vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: key, Value: value, Parts: parts}
}

const (
	ofCaster = vttv1.AbilityUsed_Operand_SCOPE_CASTER
	ofTarget = vttv1.AbilityUsed_Operand_SCOPE_TARGET
	ofItem   = vttv1.AbilityUsed_Operand_SCOPE_ITEM
	ofNobody = vttv1.AbilityUsed_Operand_SCOPE_UNSPECIFIED
)

// useBy is user's use on target through an item, as the world log holds it:
// one roll reading each scope and none, and what it was compared with.
func useBy(seq int64, user, target string) *vttv1.Envelope {
	part := func(name string, v int32) *vttv1.AbilityUsed_Operand_Part {
		return &vttv1.AbilityUsed_Operand_Part{Name: name, Value: v}
	}
	return stamped(seq, &vttv1.Envelope{Payload: &vttv1.Envelope_AbilityUsed{AbilityUsed: &vttv1.AbilityUsed{
		ActorId: user, AbilityId: "poke", TargetIds: []string{target},
		Rolls: []*vttv1.AbilityUsed_Roll{{
			Expression: "1d20 + 1d4 + @caster.vim + @item.edge + @target.give",
			Results:    []int32{11, 3}, Sides: []int32{20, 4}, Total: 23, TargetId: target,
			Operands: []*operand{
				read(ofCaster, "vim", 5, part("base", 3), part("worn", 2)),
				read(ofItem, "edge", 3),
				read(ofTarget, "give", 1, part("base", 1)),
				read(ofNobody, "stray", 9),
			},
		}},
		OutcomeSummary: "Poke on " + target + ": landed, rolled 23",
		Outcomes:       []*vttv1.AbilityUsed_Outcome{{TargetId: target, Result: "landed", Total: 23}},
		Compared: []*vttv1.AbilityUsed_Roll{{
			Expression: "@target.guard", Total: 15, TargetId: target,
			Operands: []*operand{read(ofTarget, "guard", 15, part("base", 13), part("worn", 2))},
		}},
		ReferenceId: "ref-1", EntryId: "blade",
	}}})[0]
}

// copyAt folds log for eyes as a seat does, then answers the AbilityUsed that
// Event sends eyes of use, failing when it sends none.
func copyAt(t *testing.T, eyes Eyes, log []*vttv1.Envelope, use *vttv1.Envelope) *vttv1.AbilityUsed {
	t.Helper()
	world, shown := engine.NewState(), engine.NewState()
	pr := New(eyes, nil)
	for _, env := range append(append([]*vttv1.Envelope{}, log...), use) {
		if err := engine.Apply(world, env); err != nil {
			t.Fatalf("the world refuses seq %d: %v", env.GetSequence(), err)
		}
		for _, f := range pr.Event(eyes, env, shown, world) {
			if err := engine.Apply(shown, f); err != nil {
				t.Fatalf("frame %T of seq %d does not fold: %v", f.GetPayload(), env.GetSequence(), err)
			}
			if u := f.GetAbilityUsed(); u != nil {
				return u
			}
		}
	}
	t.Fatalf("%+v is sent no AbilityUsed", eyes)
	return nil
}

// everyLog is each kind of eyes a player's or a spectator's log is written
// through in sheetLog: a character's, another's, and a controller's.
var everyLog = []Eyes{{Shoulder: "hero"}, {Shoulder: "rogue"}, {Controller: "p-1"}}

// scopesOf are the scopes of the operands u's one roll carries, in order.
func scopesOf(u *vttv1.AbilityUsed) []vttv1.AbilityUsed_Operand_Scope {
	var out []vttv1.AbilityUsed_Operand_Scope
	for _, o := range u.GetRolls()[0].GetOperands() {
		out = append(out, o.GetScope())
	}
	return out
}

// VTT-1246
func TestNoLogIsSentWhatARollWasComparedWith(t *testing.T) {
	for _, use := range []*vttv1.Envelope{useBy(20, "hero", "goblin"), useBy(20, "goblin", "hero"), useBy(20, "hero", "rogue")} {
		for _, eyes := range everyLog {
			if got := copyAt(t, eyes, sheetLog(), use); len(got.GetCompared()) != 0 {
				t.Errorf("%+v is sent %v compared of %s's use, want none", eyes, got.GetCompared(), use.GetAbilityUsed().GetActorId())
			}
		}
	}
}

// VTT-1402
func TestALogIsSentAnOperandOnlyOfAPartyMembersSheet(t *testing.T) {
	type scopes = []vttv1.AbilityUsed_Operand_Scope
	for _, c := range []struct {
		user, target string
		want         scopes
	}{
		{"hero", "goblin", scopes{ofCaster, ofItem}},
		{"goblin", "hero", scopes{ofTarget}},
		{"hero", "rogue", scopes{ofCaster, ofItem, ofTarget}},
	} {
		use := useBy(20, c.user, c.target)
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), use)
			if s := scopesOf(got); !sameScopes(s, c.want) {
				t.Errorf("%+v is sent operands of scopes %v of %s's use on %s, want %v", eyes, s, c.user, c.target, c.want)
			}
			for _, o := range got.GetRolls()[0].GetOperands() {
				for _, whole := range use.GetAbilityUsed().GetRolls()[0].GetOperands() {
					if whole.GetScope() == o.GetScope() && !proto.Equal(o, whole) {
						t.Errorf("%+v is sent the operand %v, want it whole: %v", eyes, o, whole)
					}
				}
			}
		}
	}
}

func sameScopes(a, b []vttv1.AbilityUsed_Operand_Scope) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// VTT-1248
func TestALogIsSentTheItemOnlyOfAPartyMembersUse(t *testing.T) {
	for _, c := range []struct{ user, target, reference, entry string }{
		{"hero", "goblin", "ref-1", "blade"},
		{"goblin", "hero", "", ""},
	} {
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), useBy(20, c.user, c.target))
			if got.GetReferenceId() != c.reference || got.GetEntryId() != c.entry {
				t.Errorf("%+v is sent reference %q and entry %q of %s's use, want %q and %q",
					eyes, got.GetReferenceId(), got.GetEntryId(), c.user, c.reference, c.entry)
			}
		}
	}
}

// VTT-1246 VTT-1402 VTT-1248 VTT-1251
func TestACutUseKeepsEveryOtherFieldAndTheEventItWasCutFrom(t *testing.T) {
	for _, pair := range [][2]string{{"hero", "goblin"}, {"goblin", "hero"}} {
		use := useBy(20, pair[0], pair[1])
		before := proto.Clone(use).(*vttv1.Envelope)
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), use)
			want := proto.Clone(before.GetAbilityUsed()).(*vttv1.AbilityUsed)
			want.Compared, want.ReferenceId, want.EntryId = nil, got.GetReferenceId(), got.GetEntryId()
			want.Rolls[0].Operands, want.Rolls[0].Sides = got.GetRolls()[0].GetOperands(), nil
			if !proto.Equal(got, want) {
				t.Errorf("%+v is sent %v of %s's use, want every other field as the log holds it: %v", eyes, got, pair[0], want)
			}
		}
		if !proto.Equal(use, before) {
			t.Errorf("cutting a copy of %s's use wrote into the event: %v, want %v", pair[0], use, before)
		}
	}
}

// plainChanges is use with four rolls that rolled no dice after its own: one
// reading the user, one the target, one both and one nothing.
func plainChanges(use *vttv1.Envelope) *vttv1.Envelope {
	u := use.GetAbilityUsed()
	plain := func(expression string, total int32, operands ...*operand) *vttv1.AbilityUsed_Roll {
		return &vttv1.AbilityUsed_Roll{Expression: expression, Total: total,
			TargetId: u.GetTargetIds()[0], Operands: operands}
	}
	u.Rolls = append(u.Rolls,
		plain("(0 - @caster.vim)", -5, read(ofCaster, "vim", 5)),
		plain("(0 - #target.give)", -1, read(ofTarget, "give", 1)),
		plain("(@caster.vim - @target.give)", 4, read(ofCaster, "vim", 5), read(ofTarget, "give", 1)),
		plain("(2)", 2))
	return use
}

// VTT-1250
func TestALogIsSentNoDicelessRollAnOperandWasCutFrom(t *testing.T) {
	const ofUser, ofTheTarget, ofBoth, ofNeither = "(0 - @caster.vim)",
		"(0 - #target.give)", "(@caster.vim - @target.give)", "(2)"
	for _, c := range []struct {
		user, target string
		want         []string
	}{
		{"hero", "goblin", []string{ofUser, ofNeither}},
		{"goblin", "hero", []string{ofTheTarget, ofNeither}},
		{"hero", "rogue", []string{ofUser, ofTheTarget, ofBoth, ofNeither}},
		{"goblin", "goblin", []string{ofNeither}},
	} {
		use := plainChanges(useBy(20, c.user, c.target))
		whole := map[string]*vttv1.AbilityUsed_Roll{}
		for _, r := range use.GetAbilityUsed().GetRolls() {
			whole[r.GetExpression()] = r
		}
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), use).GetRolls()
			if len(got) == 0 || len(got[0].GetResults()) != 2 {
				t.Fatalf("%+v is sent %v, want the roll that rolled dice first", eyes, got)
			}
			var sent []string
			for _, r := range got[1:] {
				sent = append(sent, r.GetExpression())
				if !proto.Equal(r, whole[r.GetExpression()]) {
					t.Errorf("%+v is sent %v, want it whole: %v", eyes, r, whole[r.GetExpression()])
				}
			}
			if !slices.Equal(sent, c.want) {
				t.Errorf("%+v is sent the diceless rolls %v of %s's use on %s, want %v",
					eyes, sent, c.user, c.target, c.want)
			}
		}
	}
}

// VTT-1251
func TestALogIsSentNoDieSizeOfARollAnOperandWasCutFrom(t *testing.T) {
	for _, c := range []struct {
		user, target string
		sized        bool
	}{
		{"hero", "goblin", false},
		{"goblin", "hero", false},
		{"hero", "rogue", true},
	} {
		use := useBy(20, c.user, c.target)
		whole := use.GetAbilityUsed().GetRolls()[0]
		// Without the operand of no scope, which every copy loses.
		whole.Operands = whole.Operands[:3]
		bare := &vttv1.AbilityUsed_Roll{Expression: "2d6", Results: []int32{4, 1},
			Sides: []int32{6, 6}, Total: 5, TargetId: c.target}
		use.GetAbilityUsed().Rolls = append(use.GetAbilityUsed().Rolls, bare)
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), use).GetRolls()
			if len(got) != 2 {
				t.Fatalf("%+v is sent %d rolls, want 2", eyes, len(got))
			}
			want := []int32(nil)
			if c.sized {
				want = whole.GetSides()
			}
			if !slices.Equal(got[0].GetSides(), want) ||
				!slices.Equal(got[0].GetResults(), whole.GetResults()) {
				t.Errorf("%+v is sent sides %v and results %v of %s's use on %s, want %v and %v",
					eyes, got[0].GetSides(), got[0].GetResults(), c.user, c.target,
					want, whole.GetResults())
			}
			if !proto.Equal(got[1], bare) {
				t.Errorf("%+v is sent %v of a roll that read nothing, want %v", eyes, got[1], bare)
			}
		}
	}
}

// poolUse is user's use at targets as the world log holds it: one roll made
// for no target, and the readings of it.
func poolUse(user string, targets []string, readings ...*vttv1.AbilityUsed_Reading) *vttv1.Envelope {
	use := useBy(20, user, targets[0])
	u := use.GetAbilityUsed()
	u.TargetIds = targets
	u.Rolls = []*vttv1.AbilityUsed_Roll{{
		Expression: "4d6", Results: []int32{6, 2, 5, 3}, Sides: []int32{6, 6, 6, 6}, Total: 16,
		Readings: readings,
	}}
	return use
}

// VTT-1398
func TestALogSentARollsDiceIsSentWhatWasReadOfThem(t *testing.T) {
	reading := func(name, target string, operands ...*operand) *vttv1.AbilityUsed_Reading {
		return &vttv1.AbilityUsed_Reading{Expression: name, Value: 2, TargetId: target, Operands: operands}
	}
	every := func(user string) []*vttv1.AbilityUsed_Reading {
		return []*vttv1.AbilityUsed_Reading{
			reading("a literal", ""),
			reading("the user's", "", read(ofCaster, "vim", 5)),
			reading("the item's", "", read(ofItem, "edge", 3)),
			reading("a bound number", "", read(ofNobody, "kilo", 4)),
			reading("the rogue's", "rogue", read(ofTarget, "give", 1)),
			reading("the goblin's", "goblin", read(ofTarget, "give", 1)),
			reading("the user's and a bound number", "", read(ofCaster, "vim", 5), read(ofNobody, "kilo", 4)),
			reading("a literal for the goblin", "goblin"),
		}
	}
	for _, c := range []struct {
		user string
		want []string
	}{
		{"hero", []string{"a literal", "the user's", "the item's", "the rogue's", "a literal for the goblin"}},
		{"goblin", []string{"a literal", "the rogue's", "a literal for the goblin"}},
	} {
		use := poolUse(c.user, []string{"rogue", "goblin"}, every(c.user)...)
		before := proto.Clone(use).(*vttv1.Envelope)
		for _, eyes := range everyLog {
			got := copyAt(t, eyes, sheetLog(), use)
			roll, whole := got.GetRolls()[0], before.GetAbilityUsed().GetRolls()[0]
			var kept []string
			for _, r := range roll.GetReadings() {
				kept = append(kept, r.GetExpression())
				for _, w := range whole.GetReadings() {
					if w.GetExpression() == r.GetExpression() && !proto.Equal(r, w) {
						t.Errorf("%+v is sent the reading %v, want it whole: %v", eyes, r, w)
					}
				}
			}
			if !slices.Equal(kept, c.want) {
				t.Errorf("%+v is sent the readings %q of %s's use, want %q", eyes, kept, c.user, c.want)
			}
			if !slices.Equal(roll.GetResults(), whole.GetResults()) || !slices.Equal(roll.GetSides(), whole.GetSides()) {
				t.Errorf("%+v is sent the dice %v of sizes %v, want them as rolled", eyes, roll.GetResults(), roll.GetSides())
			}
		}
		if !proto.Equal(use, before) {
			t.Errorf("cutting a copy of %s's use wrote into the event", c.user)
		}
	}
}
