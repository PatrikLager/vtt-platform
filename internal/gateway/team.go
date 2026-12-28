package gateway

import (
	"fmt"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// teamRefusal answers, in words a person reads, a command whose teams the
// campaign refuses, whether the fold would or not; nil otherwise (SPEC-030).
// Keep it after authorize: it names teams.
func teamRefusal(requestID string, cmd *vttv1.ClientCommand, st *engine.State) *vttv1.CommandResult {
	var msg string
	switch c := cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_AddTeam:
		msg = addTeamFault(c.AddTeam, st)
	case *vttv1.ClientCommand_SetStance:
		msg = setStanceFault(c.SetStance, st)
	case *vttv1.ClientCommand_AddActor:
		// Leave an actor with no id to the fold (VTT-154).
		a := c.AddActor.GetActor()
		if _, held := st.Teams[a.GetTeamId()]; !held && a.GetActorId() != "" {
			msg = noTeam(a.GetTeamId())
		}
	case *vttv1.ClientCommand_SetActorTeam:
		msg = setActorTeamFault(c.SetActorTeam, st)
	}
	if msg == "" {
		return nil
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: msg}
}

func noTeam(id string) string { return fmt.Sprintf("There is no team %q.", id) }

// Keep these two the fold's bounds on a team's id and name (SPEC-018).
const (
	maxTeamIDBytes   = 128
	maxTeamNameBytes = 256
)

func addTeamFault(at *vttv1.AddTeam, st *engine.State) string {
	switch {
	case at.GetTeamId() == "":
		return "Give the team an id."
	case len(at.GetTeamId()) > maxTeamIDBytes:
		return fmt.Sprintf("A team's id is at most %d bytes long.", maxTeamIDBytes)
	case at.GetName() == "":
		return "Give the team a name."
	case len(at.GetName()) > maxTeamNameBytes:
		return fmt.Sprintf("A team's name is at most %d bytes long.", maxTeamNameBytes)
	}
	if held, ok := st.Teams[at.GetTeamId()]; ok {
		return fmt.Sprintf("There is already a team with the id %q: %s.", at.GetTeamId(), held.Name)
	}
	const say = "Say how the new team stands to %s: enemy, neutral or allied."
	named := map[string]bool{}
	for _, ts := range at.GetStances() {
		other, ok := st.Teams[ts.GetTeamId()]
		switch {
		case !ok:
			return noTeam(ts.GetTeamId())
		case named[ts.GetTeamId()]:
			return other.Name + " is named twice."
		case !engine.IsStance(ts.GetStance()):
			return fmt.Sprintf(say, other.Name)
		}
		named[ts.GetTeamId()] = true
	}
	ids := make([]string, 0, len(st.Teams))
	for id := range st.Teams {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if !named[id] {
			return fmt.Sprintf(say, st.Teams[id].Name)
		}
	}
	return ""
}

func setActorTeamFault(sat *vttv1.SetActorTeam, st *engine.State) string {
	actor, ok := st.Actors[sat.GetActorId()]
	if !ok {
		return "There is no such character."
	}
	name := actor.GetName()
	if name == "" {
		name = actor.GetActorId()
	}
	team, held := st.Teams[sat.GetTeamId()]
	switch {
	case sat.GetTeamId() == "":
		return fmt.Sprintf("Say which team %s is to be on.", name)
	case !held:
		return noTeam(sat.GetTeamId())
	case actor.GetTeamId() == sat.GetTeamId():
		return fmt.Sprintf("%s is already on %s.", name, team.Name)
	}
	return ""
}

func setStanceFault(ss *vttv1.SetStance, st *engine.State) string {
	a, okA := st.Teams[ss.GetTeamA()]
	if !okA {
		return noTeam(ss.GetTeamA())
	}
	b, okB := st.Teams[ss.GetTeamB()]
	if !okB {
		return noTeam(ss.GetTeamB())
	}
	if ss.GetTeamA() == ss.GetTeamB() {
		return "A team has no stance toward itself."
	}
	if !engine.IsStance(ss.GetStance()) {
		return fmt.Sprintf("Say how %s and %s stand: enemy, neutral or allied.", a.Name, b.Name)
	}
	if st.Stance(ss.GetTeamA(), ss.GetTeamB()) != ss.GetStance() {
		return ""
	}
	word := map[vttv1.Stance]string{vttv1.Stance_STANCE_ENEMY: "enemies",
		vttv1.Stance_STANCE_NEUTRAL: "neutral", vttv1.Stance_STANCE_ALLIED: "allied"}[ss.GetStance()]
	return fmt.Sprintf("%s and %s are already %s.", a.Name, b.Name, word)
}
