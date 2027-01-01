package rules

import (
	"errors"
	"fmt"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// Relation is how a use's target stands to the actor using the ability, by
// their teams (SPEC-031).
type Relation string

const (
	OwnTeam Relation = "own_team"
	Allied  Relation = "allied"
	Neutral Relation = "neutral"
	Enemy   Relation = "enemy"
)

// relationOrder is the one order a list of relations is kept and answered in.
var relationOrder = []Relation{OwnTeam, Allied, Neutral, Enemy}

const relationWords = `"own_team", "allied", "neutral", "enemy"`

// RelationOf answers how the actor targetID stands to the actor actingID, and
// false when st holds no relation between them (VTT-1303).
func RelationOf(st *engine.State, actingID, targetID string) (Relation, bool) {
	acting, target := st.Actors[actingID], st.Actors[targetID]
	if acting == nil || target == nil {
		return "", false
	}
	if actingID == targetID {
		return OwnTeam, true
	}
	if acting.GetTeamId() == "" {
		return "", false
	}
	if acting.GetTeamId() == target.GetTeamId() {
		return OwnTeam, true
	}
	switch st.Stance(acting.GetTeamId(), target.GetTeamId()) {
	case vttv1.Stance_STANCE_ALLIED:
		return Allied, true
	case vttv1.Stance_STANCE_NEUTRAL:
		return Neutral, true
	case vttv1.Stance_STANCE_ENEMY:
		return Enemy, true
	}
	return "", false
}

// AimFault answers the first of cmd's targets its ability may not be aimed
// at, or nil. Pass ownTeamAlone for a player: a refusal then tells own team
// from not, and nothing else (SPEC-031).
func (rs *Ruleset) AimFault(st *engine.State, cmd *vttv1.UseAbility, ownTeamAlone bool) error {
	c, held := rs.Compiled[cmd.GetAbilityId()]
	acting := st.Actors[cmd.GetActorId()]
	if !rs.AimByTeam || !held || acting == nil {
		return nil
	}
	for _, id := range cmd.GetTargetIds() {
		if st.Actors[id] == nil {
			continue
		}
		if err := aimFault(st, c.Name, c.Targeting.AimAt, acting.GetActorId(), id, ownTeamAlone); err != nil {
			return err
		}
	}
	return nil
}

func aimFault(st *engine.State, ability string, aimAt []Relation, actingID, targetID string, ownTeamAlone bool) error {
	rel, _ := RelationOf(st, actingID, targetID)
	if ownTeamAlone {
		if fault := ownTeamFault(ability, aimAt, rel == OwnTeam); fault != "" {
			return errors.New(fault)
		}
		return nil
	}
	if slices.Contains(aimAt, rel) {
		return nil
	}
	return errors.New(fullFault(st, ability, st.Actors[actingID], st.Actors[targetID], rel))
}

func ownTeamFault(ability string, aimAt []Relation, own bool) string {
	outward := slices.ContainsFunc(aimAt, func(r Relation) bool { return r != OwnTeam })
	switch {
	case own && !slices.Contains(aimAt, OwnTeam):
		return ability + " may not be aimed at your own team."
	case !own && !outward:
		return ability + " may not be aimed outside your own team."
	}
	return ""
}

func fullFault(st *engine.State, ability string, acting, target *vttv1.Actor, rel Relation) string {
	name := func(a *vttv1.Actor) string {
		if a.GetName() != "" {
			return a.GetName()
		}
		return a.GetActorId()
	}
	refused := fmt.Sprintf("%s may not be aimed at %s", ability, name(target))
	ours, theirs := st.Teams[acting.GetTeamId()].Name, st.Teams[target.GetTeamId()].Name
	switch {
	case acting.GetActorId() == target.GetActorId():
		return refused + ", the one using it."
	case acting.GetTeamId() == "":
		return fmt.Sprintf("%s: %s is on no team.", refused, name(acting))
	case rel == "":
		return fmt.Sprintf("%s: %s is on no team.", refused, name(target))
	case rel == OwnTeam:
		return fmt.Sprintf("%s: %s and %s are both on %s.", refused, name(acting), name(target), ours)
	}
	word := map[Relation]string{Allied: "allied", Neutral: "neutral", Enemy: "enemies"}[rel]
	return fmt.Sprintf("%s: %s and %s are %s.", refused, ours, theirs, word)
}
