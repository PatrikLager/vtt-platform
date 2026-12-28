package engine_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

const (
	qatmEnemy   = vttv1.Stance_STANCE_ENEMY
	qatmNeutral = vttv1.Stance_STANCE_NEUTRAL
	qatmAllied  = vttv1.Stance_STANCE_ALLIED
	qatmUnspec  = vttv1.Stance_STANCE_UNSPECIFIED
)

func qatmToward(id string, s vttv1.Stance) *vttv1.TeamStance {
	return &vttv1.TeamStance{TeamId: id, Stance: s}
}

func qatmTeamAdded(seq int64, id, name string, stances ...*vttv1.TeamStance) *vttv1.Envelope {
	return &vttv1.Envelope{
		EventId:  fmt.Sprintf("qatm-%d", seq),
		Sequence: seq,
		Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: id, Name: name, Stances: stances,
		}},
	}
}

func qatmStanceChanged(seq int64, a, b string, s vttv1.Stance) *vttv1.Envelope {
	return &vttv1.Envelope{
		EventId:  fmt.Sprintf("qatm-%d", seq),
		Sequence: seq,
		Payload: &vttv1.Envelope_StanceChanged{StanceChanged: &vttv1.StanceChanged{
			TeamA: a, TeamB: b, Stance: s,
		}},
	}
}

func qatmMustApply(t *testing.T, st *engine.State, env *vttv1.Envelope) {
	t.Helper()
	if err := engine.Apply(st, env); err != nil {
		t.Fatalf("Apply(%v) refused: %v", env, err)
	}
}

// qatmThree folds three teams whose ids differ from their names and whose
// three pairs each have a different stance:
// wolves-ravens enemy, wolves-otters allied, ravens-otters neutral.
func qatmThree(t *testing.T) *engine.State {
	t.Helper()
	st := engine.NewState()
	qatmMustApply(t, st, qatmTeamAdded(1, "t-wolves", "The Wolves"))
	qatmMustApply(t, st, qatmTeamAdded(2, "t-ravens", "The Ravens", qatmToward("t-wolves", qatmEnemy)))
	qatmMustApply(t, st, qatmTeamAdded(3, "t-otters", "The Otters",
		qatmToward("t-wolves", qatmAllied), qatmToward("t-ravens", qatmNeutral)))
	return st
}

// qatmRefused applies env, requires a refusal and requires the fold to hold
// exactly what it held before.
func qatmRefused(t *testing.T, st *engine.State, env *vttv1.Envelope) {
	t.Helper()
	before := st.Snapshot()
	err := engine.Apply(st, env)
	if err == nil {
		t.Errorf("Apply(%v) was accepted, want a refusal", env)
	}
	if !reflect.DeepEqual(before.Teams, st.Teams) {
		t.Errorf("a refused event changed the fold's teams:\n before %v\n after  %v", before.Teams, st.Teams)
	}
}

func qatmPairs(st *engine.State) map[string]vttv1.Stance {
	ids := []string{"t-wolves", "t-ravens", "t-otters"}
	out := map[string]vttv1.Stance{}
	for _, a := range ids {
		for _, b := range ids {
			if a != b {
				out[a+"|"+b] = st.Stance(a, b)
			}
		}
	}
	return out
}

// VTT-1252
func TestQATMTheFoldHoldsATeamUnderTheIdAndTheNameItsTeamAddedGave(t *testing.T) {
	st := qatmThree(t)
	want := map[string]string{"t-wolves": "The Wolves", "t-ravens": "The Ravens", "t-otters": "The Otters"}
	if len(st.Teams) != len(want) {
		t.Fatalf("the fold holds %d teams, want %d: %v", len(st.Teams), len(want), st.Teams)
	}
	for id, name := range want {
		team, ok := st.Teams[id]
		if !ok {
			t.Errorf("the fold holds no team under id %q", id)
			continue
		}
		if team.Name != name {
			t.Errorf("team %q is named %q, want %q", id, team.Name, name)
		}
	}
}

// VTT-1252
func TestQATMTheFirstTeamOfACampaignNamesNoStance(t *testing.T) {
	st := engine.NewState()
	if err := engine.Apply(st, qatmTeamAdded(1, "t-wolves", "The Wolves")); err != nil {
		t.Fatalf("the first team, naming no stance, was refused: %v", err)
	}
	if _, ok := st.Teams["t-wolves"]; !ok {
		t.Fatalf("the fold does not hold the first team")
	}
}

// VTT-1252
func TestQATMATeamAddedFoldsTheStancesItNames(t *testing.T) {
	st := qatmThree(t)
	want := map[string]vttv1.Stance{
		"t-wolves|t-ravens": qatmEnemy, "t-ravens|t-wolves": qatmEnemy,
		"t-wolves|t-otters": qatmAllied, "t-otters|t-wolves": qatmAllied,
		"t-ravens|t-otters": qatmNeutral, "t-otters|t-ravens": qatmNeutral,
	}
	if got := qatmPairs(st); !reflect.DeepEqual(got, want) {
		t.Errorf("stances after three TeamAdded:\n got  %v\n want %v", got, want)
	}
}

// VTT-1253
func TestQATMATeamAddedForAnIdTheFoldHoldsIsRefused(t *testing.T) {
	st := qatmThree(t)
	// Fully formed otherwise: a stance toward each OTHER held team, and a new name.
	qatmRefused(t, st, qatmTeamAdded(4, "t-ravens", "Another Name",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-otters", qatmNeutral)))
	// Naming a stance toward every held team, itself among them: no other
	// refusal of a TeamAdded stands in for this one.
	qatmRefused(t, st, qatmTeamAdded(4, "t-ravens", "Another Name",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-otters", qatmNeutral), qatmToward("t-ravens", qatmAllied)))
	if got := st.Stance("t-ravens", "t-ravens"); got != qatmUnspec {
		t.Errorf("a refused duplicate left team t-ravens a stance toward itself: %v", got)
	}
	// And the very same event again.
	qatmRefused(t, st, qatmTeamAdded(5, "t-otters", "The Otters",
		qatmToward("t-wolves", qatmAllied), qatmToward("t-ravens", qatmNeutral)))
	if st.Teams["t-ravens"].Name != "The Ravens" {
		t.Errorf("a refused duplicate renamed the held team to %q", st.Teams["t-ravens"].Name)
	}
	one := engine.NewState()
	qatmMustApply(t, one, qatmTeamAdded(1, "t-wolves", "The Wolves"))
	qatmRefused(t, one, qatmTeamAdded(2, "t-wolves", "The Wolves"))
	qatmRefused(t, one, qatmTeamAdded(2, "t-wolves", "Renamed Wolves", qatmToward("t-wolves", qatmAllied)))
}

// VTT-1254
func TestQATMATeamAddedWithAnEmptyIdIsRefused(t *testing.T) {
	qatmRefused(t, engine.NewState(), qatmTeamAdded(1, "", "The Wolves"))
	st := qatmThree(t)
	qatmRefused(t, st, qatmTeamAdded(4, "", "The Nameless",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy)))
}

// VTT-1254
func TestQATMATeamAddedWithAnIdLongerThanAnIdsBoundIsRefused(t *testing.T) {
	// SPEC-018 gives an id's bound as 128 bytes, inclusive.
	st := engine.NewState()
	qatmRefused(t, st, qatmTeamAdded(1, strings.Repeat("i", 129), "The Wolves"))
	// 43 three-byte runes are 129 bytes and 43 characters.
	qatmRefused(t, st, qatmTeamAdded(1, strings.Repeat("\u20ac", 43), "The Wolves"))
	atBound := strings.Repeat("i", 128)
	if err := engine.Apply(st, qatmTeamAdded(1, atBound, "The Wolves")); err != nil {
		t.Fatalf("an id of exactly 128 bytes was refused: %v", err)
	}
	if _, ok := st.Teams[atBound]; !ok {
		t.Errorf("the fold does not hold the team with the 128-byte id")
	}
}

// VTT-1255
func TestQATMATeamAddedWithAnEmptyNameIsRefused(t *testing.T) {
	qatmRefused(t, engine.NewState(), qatmTeamAdded(1, "t-wolves", ""))
	st := qatmThree(t)
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy)))
}

// VTT-1255
func TestQATMATeamAddedWithANameLongerThanANamesBoundIsRefused(t *testing.T) {
	// SPEC-018 gives a name's bound as 256 bytes, inclusive.
	st := engine.NewState()
	qatmRefused(t, st, qatmTeamAdded(1, "t-wolves", strings.Repeat("n", 257)))
	atBound := strings.Repeat("n", 256)
	if err := engine.Apply(st, qatmTeamAdded(1, "t-wolves", atBound)); err != nil {
		t.Fatalf("a name of exactly 256 bytes was refused: %v", err)
	}
	if st.Teams["t-wolves"].Name != atBound {
		t.Errorf("the fold does not hold the 256-byte name")
	}
}

// VTT-1256
func TestQATMATeamAddedNamingNoStanceTowardAHeldTeamIsRefused(t *testing.T) {
	// Each held team in turn is the one left out, and then all of them.
	held := []string{"t-wolves", "t-ravens", "t-otters"}
	for _, left := range held {
		st := qatmThree(t)
		var stances []*vttv1.TeamStance
		for _, id := range held {
			if id != left {
				stances = append(stances, qatmToward(id, qatmNeutral))
			}
		}
		qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth", stances...))
		if _, ok := st.Teams["t-fourth"]; ok {
			t.Errorf("leaving out %q: the fold holds the refused team", left)
		}
	}
	qatmRefused(t, qatmThree(t), qatmTeamAdded(4, "t-fourth", "The Fourth"))
	two := engine.NewState()
	qatmMustApply(t, two, qatmTeamAdded(1, "t-wolves", "The Wolves"))
	qatmRefused(t, two, qatmTeamAdded(2, "t-ravens", "The Ravens"))
}

// VTT-1257
func TestQATMATeamAddedNamingAStanceTowardATeamTheFoldDoesNotHoldIsRefused(t *testing.T) {
	st := qatmThree(t)
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("t-ghosts", qatmEnemy)))
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("", qatmEnemy)))
	// A held team's NAME is not its id.
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("The Wolves", qatmEnemy)))
	// The first team of a campaign names none: any stance is toward a team not held.
	qatmRefused(t, engine.NewState(), qatmTeamAdded(1, "t-wolves", "The Wolves", qatmToward("t-ravens", qatmEnemy)))
}

// VTT-1257
func TestQATMATeamAddedNamingAStanceTowardItselfIsRefused(t *testing.T) {
	// The team being added is not a team the fold holds.
	st := qatmThree(t)
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("t-fourth", qatmAllied)))
	qatmRefused(t, engine.NewState(), qatmTeamAdded(1, "t-wolves", "The Wolves", qatmToward("t-wolves", qatmAllied)))
}

// VTT-1258
func TestQATMATeamAddedNamingTheSameTeamInTwoStancesIsRefused(t *testing.T) {
	st := qatmThree(t)
	// Twice with different stances.
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("t-wolves", qatmAllied)))
	// Twice with the same stance.
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmEnemy), qatmToward("t-otters", qatmEnemy),
		qatmToward("t-otters", qatmEnemy)))
	// Twice, with the count right and one held team left out.
	qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-wolves", qatmEnemy), qatmToward("t-otters", qatmEnemy)))
	two := engine.NewState()
	qatmMustApply(t, two, qatmTeamAdded(1, "t-wolves", "The Wolves"))
	qatmRefused(t, two, qatmTeamAdded(2, "t-ravens", "The Ravens",
		qatmToward("t-wolves", qatmEnemy), qatmToward("t-wolves", qatmEnemy)))
}

// VTT-1259
func TestQATMATeamAddedNamingAnUnspecifiedStanceIsRefused(t *testing.T) {
	for _, at := range []int{0, 1, 2} {
		st := qatmThree(t)
		stances := []*vttv1.TeamStance{
			qatmToward("t-wolves", qatmEnemy), qatmToward("t-ravens", qatmNeutral), qatmToward("t-otters", qatmAllied),
		}
		stances[at].Stance = qatmUnspec
		qatmRefused(t, st, qatmTeamAdded(4, "t-fourth", "The Fourth", stances...))
	}
}

// VTT-1260
func TestQATMAStanceIsReadTheSameWhicheverTeamIsNamedFirst(t *testing.T) {
	st := qatmThree(t)
	pairs := [][2]string{{"t-wolves", "t-ravens"}, {"t-wolves", "t-otters"}, {"t-ravens", "t-otters"}}
	check := func(when string) {
		t.Helper()
		for _, p := range pairs {
			ab, ba := st.Stance(p[0], p[1]), st.Stance(p[1], p[0])
			if ab != ba {
				t.Errorf("%s: Stance(%s,%s)=%v but Stance(%s,%s)=%v", when, p[0], p[1], ab, p[1], p[0], ba)
			}
			if ab == qatmUnspec {
				t.Errorf("%s: Stance(%s,%s) is unspecified", when, p[0], p[1])
			}
		}
	}
	check("after TeamAdded")
	// The later-added team named first, then the earlier-added team named first.
	qatmMustApply(t, st, qatmStanceChanged(4, "t-otters", "t-wolves", qatmEnemy))
	check("after StanceChanged(otters, wolves)")
	if got := st.Stance("t-wolves", "t-otters"); got != qatmEnemy {
		t.Errorf("Stance(wolves, otters) = %v after StanceChanged(otters, wolves, enemy)", got)
	}
	qatmMustApply(t, st, qatmStanceChanged(5, "t-wolves", "t-ravens", qatmAllied))
	check("after StanceChanged(wolves, ravens)")
	if got := st.Stance("t-ravens", "t-wolves"); got != qatmAllied {
		t.Errorf("Stance(ravens, wolves) = %v after StanceChanged(wolves, ravens, allied)", got)
	}
}

// VTT-1261
func TestQATMAnAcceptedStanceChangedReplacesTheStanceOfThePairItNamesAndNoOther(t *testing.T) {
	for _, order := range [][2]string{{"t-ravens", "t-otters"}, {"t-otters", "t-ravens"}} {
		for _, to := range []vttv1.Stance{qatmEnemy, qatmAllied} {
			st := qatmThree(t)
			qatmMustApply(t, st, qatmStanceChanged(4, order[0], order[1], to))
			want := map[string]vttv1.Stance{
				"t-wolves|t-ravens": qatmEnemy, "t-ravens|t-wolves": qatmEnemy,
				"t-wolves|t-otters": qatmAllied, "t-otters|t-wolves": qatmAllied,
				"t-ravens|t-otters": to, "t-otters|t-ravens": to,
			}
			if got := qatmPairs(st); !reflect.DeepEqual(got, want) {
				t.Errorf("after StanceChanged(%s,%s,%v):\n got  %v\n want %v", order[0], order[1], to, got, want)
			}
			if len(st.Teams) != 3 || st.Teams["t-ravens"].Name != "The Ravens" || st.Teams["t-otters"].Name != "The Otters" {
				t.Errorf("a StanceChanged changed the teams held: %v", st.Teams)
			}
		}
	}
}

// VTT-1261
func TestQATMAStanceChangedToTheStanceThePairHasFolds(t *testing.T) {
	// Ticket: "A StanceChanged to the stance the pair has folds; only the
	// gateway refuses the command for it."
	st := qatmThree(t)
	before := qatmPairs(st)
	if err := engine.Apply(st, qatmStanceChanged(4, "t-wolves", "t-ravens", qatmEnemy)); err != nil {
		t.Fatalf("a StanceChanged to the stance the pair has was refused by the fold: %v", err)
	}
	if err := engine.Apply(st, qatmStanceChanged(5, "t-otters", "t-ravens", qatmNeutral)); err != nil {
		t.Fatalf("a StanceChanged to the stance the pair has, named in the other order, was refused: %v", err)
	}
	if got := qatmPairs(st); !reflect.DeepEqual(got, before) {
		t.Errorf("stances changed:\n got  %v\n want %v", got, before)
	}
}

// VTT-1262
func TestQATMAStanceChangedNamingATeamTheFoldDoesNotHoldIsRefused(t *testing.T) {
	st := qatmThree(t)
	qatmRefused(t, st, qatmStanceChanged(4, "t-wolves", "t-ghosts", qatmNeutral))
	qatmRefused(t, st, qatmStanceChanged(4, "t-ghosts", "t-wolves", qatmNeutral))
	qatmRefused(t, st, qatmStanceChanged(4, "t-ghosts", "t-spectres", qatmNeutral))
	qatmRefused(t, st, qatmStanceChanged(4, "", "t-wolves", qatmNeutral))
	qatmRefused(t, st, qatmStanceChanged(4, "t-wolves", "", qatmNeutral))
	qatmRefused(t, st, qatmStanceChanged(4, "The Wolves", "t-ravens", qatmNeutral))
	if got := st.Stance("t-wolves", "t-ghosts"); got != qatmUnspec {
		t.Errorf("a refused StanceChanged left a stance toward a team not held: %v", got)
	}
}

// VTT-1263
func TestQATMAStanceChangedNamingOneTeamTwiceIsRefused(t *testing.T) {
	st := qatmThree(t)
	for _, id := range []string{"t-wolves", "t-ravens", "t-otters"} {
		for _, s := range []vttv1.Stance{qatmEnemy, qatmNeutral, qatmAllied} {
			qatmRefused(t, st, qatmStanceChanged(4, id, id, s))
		}
		if got := st.Stance(id, id); got != qatmUnspec {
			t.Errorf("team %q has a stance toward itself: %v", id, got)
		}
	}
}

// VTT-1264
func TestQATMAStanceChangedNamingAnUnspecifiedStanceIsRefused(t *testing.T) {
	st := qatmThree(t)
	qatmRefused(t, st, qatmStanceChanged(4, "t-wolves", "t-ravens", qatmUnspec))
	qatmRefused(t, st, qatmStanceChanged(4, "t-otters", "t-ravens", qatmUnspec))
	if got := st.Stance("t-wolves", "t-ravens"); got != qatmEnemy {
		t.Errorf("a refused StanceChanged changed the pair's stance to %v", got)
	}
}

// VTT-1256
func TestQATMEveryPairOfTeamsTheFoldHoldsHasAStance(t *testing.T) {
	// Item 3, at the fold: accepted and refused events interleaved never leave
	// two held teams without a stance.
	st := engine.NewState()
	words := []vttv1.Stance{qatmEnemy, qatmNeutral, qatmAllied}
	var ids []string
	seq := int64(0)
	check := func() {
		t.Helper()
		for _, a := range ids {
			for _, b := range ids {
				if a != b && st.Stance(a, b) == qatmUnspec {
					t.Fatalf("teams %q and %q are held with no stance", a, b)
				}
			}
		}
		if len(st.Teams) != len(ids) {
			t.Fatalf("the fold holds %d teams, want %d", len(st.Teams), len(ids))
		}
	}
	for n := 0; n < 6; n++ {
		id := fmt.Sprintf("t-%d", n)
		var all []*vttv1.TeamStance
		for i, h := range ids {
			all = append(all, qatmToward(h, words[(n+i)%3]))
		}
		if len(all) > 0 {
			seq++
			if err := engine.Apply(st, qatmTeamAdded(seq, id, "Team "+id, all[1:]...)); err == nil {
				t.Fatalf("team %q was accepted with no stance toward %q", id, ids[0])
			}
			check()
			seq++
			if err := engine.Apply(st, qatmTeamAdded(seq, id, "Team "+id, all[:len(all)-1]...)); err == nil {
				t.Fatalf("team %q was accepted with no stance toward %q", id, ids[len(ids)-1])
			}
			check()
		}
		seq++
		qatmMustApply(t, st, qatmTeamAdded(seq, id, "Team "+id, all...))
		ids = append(ids, id)
		check()
		if n > 0 {
			seq++
			_ = engine.Apply(st, qatmStanceChanged(seq, id, ids[0], qatmUnspec))
			check()
			seq++
			qatmMustApply(t, st, qatmStanceChanged(seq, ids[n-1], id, words[n%3]))
			check()
		}
	}
}
