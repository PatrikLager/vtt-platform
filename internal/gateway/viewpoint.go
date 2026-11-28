package gateway

import (
	"fmt"
	"sort"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// MayWatch reports whether p may watch actorID's log among actors (SPEC-015).
func MayWatch(p *identity.Participant, actorID string, actors map[string]*vttv1.Actor) error {
	p = roleIn(p, actors)
	ownOnly := false
	switch p.Role {
	case identity.RoleSpectator:
	case identity.RolePlayer:
		ownOnly = true
	default:
		return fmt.Errorf("%w: role %q is sent the world and watches no character log",
			ErrUnauthorized, p.Role)
	}
	if actorID == "" {
		if ownOnly {
			return fmt.Errorf("%w: a player watches one of their own party members", ErrUnauthorized)
		}
		// Accept the empty id for a perch: it leaves a shoulder (VTT-345).
		return nil
	}
	a, ok := actors[actorID]
	if !ok || !engine.IsPartyMember(a) || (ownOnly && !controls(a, p.ID)) {
		// Answer every refusal of a named actor with this one string: a difference
		// enumerates the DM's cast or another player's party (VTT-347).
		return fmt.Errorf("%w: %q is not a party member you may watch", ErrUnauthorized, actorID)
	}
	return nil
}

func ownPartyMember(a *vttv1.Actor, participantID string) bool {
	return engine.IsPartyMember(a) && controls(a, participantID)
}

func controlsAPartyMember(participantID string, actors map[string]*vttv1.Actor) bool {
	for _, a := range actors {
		if ownPartyMember(a, participantID) {
			return true
		}
	}
	return false
}

// defaultViewpoint is a player's first party member by id, or "" for every
// other role (VTT-921).
func defaultViewpoint(p *identity.Participant, actors map[string]*vttv1.Actor) string {
	if roleIn(p, actors).Role != identity.RolePlayer {
		return ""
	}
	var ids []string
	for id, a := range actors {
		if ownPartyMember(a, p.ID) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return ids[0]
}

// watchable is each party member p may watch, by id (VTT-399, VTT-454, VTT-1106).
func watchable(p *identity.Participant, actors map[string]*vttv1.Actor, rs *rules.Ruleset) *vttv1.WatchableChanged {
	set := &vttv1.WatchableChanged{ControlsNoPartyMember: !controlsAPartyMember(p.ID, actors)}
	for id, a := range actors {
		if MayWatch(p, id, actors) == nil {
			w := &vttv1.WatchableActor{ActorId: id, Name: a.GetName()}
			if rs != nil && controls(a, p.ID) {
				w.AbilityIds = rs.AbilitiesOf(a.GetReferences())
			}
			set.Actors = append(set.Actors, w)
		}
	}
	sort.Slice(set.Actors, func(i, j int) bool { return set.Actors[i].GetActorId() < set.Actors[j].GetActorId() })
	return set
}
