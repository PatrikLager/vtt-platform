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
	enemy   = vttv1.Stance_STANCE_ENEMY
	neutral = vttv1.Stance_STANCE_NEUTRAL
	allied  = vttv1.Stance_STANCE_ALLIED
)

func toward(pairs ...any) []*vttv1.TeamStance {
	var out []*vttv1.TeamStance
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, &vttv1.TeamStance{TeamId: pairs[i].(string), Stance: pairs[i+1].(vttv1.Stance)})
	}
	return out
}

func teamAdded(seq int64, id, name string, stances ...*vttv1.TeamStance) *vttv1.Envelope {
	return &vttv1.Envelope{EventId: "e", Sequence: seq, SessionId: "s1",
		Payload: &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId: id, Name: name, Stances: stances}}}
}

func stanceChanged(seq int64, a, b string, s vttv1.Stance) *vttv1.Envelope {
	return &vttv1.Envelope{EventId: "e", Sequence: seq, SessionId: "s1",
		Payload: &vttv1.Envelope_StanceChanged{StanceChanged: &vttv1.StanceChanged{
			TeamA: a, TeamB: b, Stance: s}}}
}

func threeTeams(t *testing.T) *engine.State {
	t.Helper()
	st := sheetTable(t)
	must(t, engine.Apply(st, teamAdded(20, "band", "The Band")))
	must(t, engine.Apply(st, teamAdded(21, "watch", "The Watch", toward("band", allied)...)))
	must(t, engine.Apply(st, teamAdded(22, "pack", "The Pack",
		toward("watch", neutral, "band", enemy)...)))
	return st
}

// refusedUnchanged fails unless Apply refuses env in words holding each of
// want and leaves st as it was.
func refusedUnchanged(t *testing.T, st *engine.State, env *vttv1.Envelope, want ...string) {
	t.Helper()
	before := st.Snapshot()
	err := engine.Apply(st, env)
	if err == nil {
		t.Fatalf("Apply accepted %v, want a refusal", env.GetPayload())
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("the refusal is %q, want it to hold %q", err, w)
		}
	}
	after := st.Snapshot()
	sameExcept(t, before, after, "")
	if !reflect.DeepEqual(before.Teams, after.Teams) {
		t.Errorf("a refused event changed the teams: was %v, now %v", before.Teams, after.Teams)
	}
}

// VTT-1252
func TestATeamAddedIsHeldUnderItsIDAndNameAndChangesNothingElse(t *testing.T) {
	st := sheetTable(t)
	before := st.Snapshot()
	must(t, engine.Apply(st, teamAdded(20, "band", "The Band")))
	after := st.Snapshot()
	want := map[string]engine.Team{"band": {Name: "The Band", Stances: map[string]vttv1.Stance{}}}
	if !reflect.DeepEqual(after.Teams, want) {
		t.Errorf("the state holds the teams %v, want %v", after.Teams, want)
	}
	before.Teams = after.Teams
	sameExcept(t, before, after, "")
}

// VTT-1252, VTT-1260
func TestEachPairOfTeamsHasTheStanceItsLaterTeamNamedReadEitherWay(t *testing.T) {
	st := threeTeams(t)
	for _, c := range []struct {
		a, b string
		want vttv1.Stance
	}{{"band", "watch", allied}, {"band", "pack", enemy}, {"watch", "pack", neutral}} {
		if got := st.Stance(c.a, c.b); got != c.want {
			t.Errorf("Stance(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := st.Stance(c.b, c.a); got != c.want {
			t.Errorf("Stance(%s, %s) = %v, want %v", c.b, c.a, got, c.want)
		}
	}
	if names := [3]string{st.Teams["band"].Name, st.Teams["watch"].Name, st.Teams["pack"].Name}; names != [3]string{"The Band", "The Watch", "The Pack"} {
		t.Errorf("the teams are named %q", names)
	}
	if got := st.Stance("band", "nobody"); got != vttv1.Stance_STANCE_UNSPECIFIED {
		t.Errorf("Stance toward a team not held = %v, want unspecified", got)
	}
}

func TestASnapshotsTeamsAreItsOwn(t *testing.T) {
	st := threeTeams(t)
	snap := st.Snapshot()
	if !reflect.DeepEqual(snap.Teams, st.Teams) {
		t.Fatalf("the snapshot holds %v, want the state's %v", snap.Teams, st.Teams)
	}
	must(t, engine.Apply(st, stanceChanged(30, "band", "pack", neutral)))
	must(t, engine.Apply(st, teamAdded(31, "crowd", "The Crowd",
		toward("band", neutral, "watch", neutral, "pack", neutral)...)))
	if got := snap.Stance("band", "pack"); got != enemy {
		t.Errorf("a change after the snapshot moved its stance to %v", got)
	}
	if _, ok := snap.Teams["crowd"]; ok {
		t.Error("a team added after the snapshot is in it")
	}
}

// VTT-1253
func TestATeamAddedUnderAHeldIDIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, teamAdded(30, "watch", "Another Watch",
		toward("band", enemy, "pack", enemy)...), `"watch"`, "already")
}

// VTT-1254, VTT-1255
func TestATeamAddedWhoseIDOrNameIsEmptyOrPastItsBoundIsRefusedNamingTheField(t *testing.T) {
	id, name := strings.Repeat("é", 64), strings.Repeat("é", 128)
	for _, c := range []struct{ id, name, want string }{
		{"", "N", "team id must be 1-128 bytes, got 0"},
		{id + "x", "N", "team id must be 1-128 bytes, got 129"},
		{"t", "", "team name must be 1-256 bytes, got 0"},
		{"t", name + "x", "team name must be 1-256 bytes, got 257"},
	} {
		refusedUnchanged(t, engine.NewState(), teamAdded(1, c.id, c.name), c.want)
	}
	st := engine.NewState()
	must(t, engine.Apply(st, teamAdded(1, id, name)))
	if st.Teams[id].Name != name {
		t.Error("a team whose id and name are at their bounds is not held")
	}
}

// VTT-1256
func TestATeamAddedThatLeavesAHeldTeamWithoutAStanceIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd",
		toward("band", neutral, "pack", neutral)...), `"watch"`, "no stance")
	refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd"), "no stance")
}

// VTT-1257
func TestATeamAddedNamingAStanceTowardATeamNotHeldIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd",
		toward("band", neutral, "watch", neutral, "pack", neutral, "ghosts", enemy)...),
		`"ghosts"`, "not held")
	refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd",
		toward("band", neutral, "watch", neutral, "pack", neutral, "crowd", allied)...),
		`"crowd"`, "not held")
	refusedUnchanged(t, engine.NewState(), teamAdded(1, "band", "The Band",
		toward("watch", allied)...), `"watch"`, "not held")
}

// VTT-1258
func TestATeamAddedNamingOneTeamInTwoStancesIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd",
		toward("band", neutral, "watch", neutral, "pack", neutral, "watch", neutral)...),
		`"watch"`, "twice")
}

// VTT-1259
func TestATeamAddedNamingAnUnspecifiedOrUnknownStanceIsRefused(t *testing.T) {
	st := threeTeams(t)
	for _, s := range []vttv1.Stance{vttv1.Stance_STANCE_UNSPECIFIED, vttv1.Stance(99)} {
		refusedUnchanged(t, st, teamAdded(30, "crowd", "The Crowd",
			toward("band", neutral, "watch", s, "pack", neutral)...), `"watch"`, "stance")
	}
}

// VTT-1260, VTT-1261
func TestAStanceChangedReplacesItsPairsStanceWhicheverTeamIsNamedFirst(t *testing.T) {
	st := threeTeams(t)
	before := st.Snapshot()
	must(t, engine.Apply(st, stanceChanged(30, "pack", "band", neutral)))
	if a, b := st.Stance("band", "pack"), st.Stance("pack", "band"); a != neutral || b != neutral {
		t.Errorf("after the change the pair reads %v and %v, want neutral both ways", a, b)
	}
	must(t, engine.Apply(st, stanceChanged(31, "band", "pack", allied)))
	if a, b := st.Stance("band", "pack"), st.Stance("pack", "band"); a != allied || b != allied {
		t.Errorf("after the second change the pair reads %v and %v, want allied both ways", a, b)
	}
	if st.Stance("band", "watch") != allied || st.Stance("watch", "pack") != neutral {
		t.Error("a change to one pair moved another pair's stance")
	}
	after := st.Snapshot()
	before.Teams = after.Teams
	sameExcept(t, before, after, "")
	must(t, engine.Apply(st, stanceChanged(32, "band", "pack", allied)))
	if st.Stance("band", "pack") != allied {
		t.Error("a change to the stance the pair has did not fold")
	}
}

// VTT-1262
func TestAStanceChangedNamingATeamNotHeldIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, stanceChanged(30, "band", "ghosts", enemy), `"ghosts"`, "not held")
	refusedUnchanged(t, st, stanceChanged(30, "ghosts", "band", enemy), `"ghosts"`, "not held")
}

// VTT-1263
func TestAStanceChangedNamingOneTeamTwiceIsRefused(t *testing.T) {
	refusedUnchanged(t, threeTeams(t), stanceChanged(30, "band", "band", allied), `"band"`, "itself")
}

// VTT-1264
func TestAStanceChangedNamingAnUnspecifiedOrUnknownStanceIsRefused(t *testing.T) {
	st := threeTeams(t)
	for _, s := range []vttv1.Stance{vttv1.Stance_STANCE_UNSPECIFIED, vttv1.Stance(99)} {
		refusedUnchanged(t, st, stanceChanged(30, "band", "pack", s), "stance")
	}
}

func actorTeamChanged(seq int64, actorID, teamID string) *vttv1.Envelope {
	return &vttv1.Envelope{EventId: "e", Sequence: seq, SessionId: "s1",
		Payload: &vttv1.Envelope_ActorTeamChanged{ActorTeamChanged: &vttv1.ActorTeamChanged{
			ActorId: actorID, TeamId: teamID}}}
}

// VTT-1271
func TestAnActorTeamChangedReplacesTheActorsTeamAndChangesNothingElse(t *testing.T) {
	st := threeTeams(t)
	for i, team := range []string{"band", "pack", "a team the fold does not hold", ""} {
		before := st.Snapshot()
		must(t, engine.Apply(st, actorTeamChanged(int64(30+i), "a1", team)))
		after := st.Snapshot()
		if got := after.Actors["a1"].GetTeamId(); got != team {
			t.Errorf("a1 is on %q after the change, want %q", got, team)
		}
		sameExcept(t, before, after, "team_id")
		if !reflect.DeepEqual(before.Teams, after.Teams) {
			t.Errorf("the change moved the teams: was %v, now %v", before.Teams, after.Teams)
		}
	}
}

// VTT-1272
func TestAnActorTeamChangedForAnActorNotHeldIsRefused(t *testing.T) {
	st := threeTeams(t)
	refusedUnchanged(t, st, actorTeamChanged(30, "nobody", "band"), `"nobody"`)
	refusedUnchanged(t, st, actorTeamChanged(30, "", "band"), `""`)
}

func TestAnActorAddedFoldsTheTeamItNamesHeldOrNot(t *testing.T) {
	st := threeTeams(t)
	for i, team := range []string{"pack", "a team the fold does not hold", ""} {
		id := fmt.Sprintf("joiner-%d", i)
		must(t, engine.Apply(st, env(int64(30+i), &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: id, Name: "Joiner", TeamId: team}})))
		if got := st.Actors[id].GetTeamId(); got != team {
			t.Errorf("%s is folded on %q, want %q", id, got, team)
		}
	}
}
