package gateway

import (
	"fmt"
	"maps"
	"slices"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Check the controller before the id and the kind: a caller wrong in both must
// be told the one that is a misunderstanding of the model (SPEC-013).
//
// Never move the kind refusal into engine.Apply: a kindless ActorAdded is a
// legal recorded state (SPEC-013).
func validateAddActor(cmd *vttv1.AddActor) error {
	a := cmd.GetActor()
	if a.GetControllerId() != "" || len(a.GetControllerIds()) > 0 {
		// Refuse a declared-but-empty set too: the caller meant to seed a controller
		// (TestAddActorSeedingAnEmptyControllerSetIsRefused).
		return fmt.Errorf("gateway: add_actor: controller — creating an actor does not hand it to " +
			"anyone; control is conferred by grant_actor_control, which also says whether the " +
			"actor is a party member or not. Add the actor with no controller, then grant it")
	}
	// Leave a missing id to the fold, which says the id is missing (VTT-154).
	if a.GetActorId() == "" {
		return nil
	}
	if a.GetKind() == vttv1.ActorKind_ACTOR_KIND_UNSPECIFIED {
		return fmt.Errorf("gateway: add_actor: kind — creating an actor must say what it IS "+
			"(%s for a character the party knows about, %s for a creature they must discover "+
			"by seeing it); an unstated kind cannot be told from a deliberate one, so it is "+
			"refused rather than guessed",
			vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY)
	}
	if a.GetTeamId() == "" {
		return fmt.Errorf("gateway: add_actor: team — creating an actor must say which team it is " +
			"on, by the id of a team the campaign holds; an actor on no team cannot be told from " +
			"one whose team was forgotten, so it is refused rather than guessed")
	}
	return nil
}

// validateAddActorWith answers validateAddActor's refusals, then the sheet's.
// VTT-675 VTT-677 VTT-1041 VTT-1111 VTT-1112 VTT-1113 VTT-1114 VTT-1406 VTT-1412
func validateAddActorWith(cmd *vttv1.AddActor, rs *rules.Ruleset) error {
	if err := validateAddActor(cmd); err != nil {
		return err
	}
	return validateAddActorSheet(cmd, rs)
}

func validateAddActorSheet(cmd *vttv1.AddActor, rs *rules.Ruleset) error {
	a := cmd.GetActor()
	if a.GetActorId() == "" {
		return nil
	}
	f := sheetFault(a, rs)
	if f == nil {
		return nil
	}
	return fmt.Errorf("gateway: add_actor: actor %q: %s: %s", a.GetActorId(), f.Field, f.Reason)
}

// Refuse an empty reference id with or without rs, spend last (VTT-1111, VTT-1114).
func sheetFault(a *vttv1.Actor, rs *rules.Ruleset) *rules.SheetFault {
	resources := slices.Collect(maps.Keys(a.GetResources()))
	if rs != nil {
		if f := rs.SheetKeyFault(slices.Collect(maps.Keys(a.GetAttributes())), resources); f != nil {
			return f
		}
		if f := rs.SheetCategoryFault(a.GetCategories(), a.GetPerValue()); f != nil {
			return f
		}
	}
	if _, empty := a.GetReferences()[""]; empty {
		return &rules.SheetFault{Field: "references", Reason: "must not hold an empty id"}
	}
	if rs == nil {
		return nil
	}
	if f := rs.SheetReferenceFault(a.GetReferences()); f != nil {
		return f
	}
	return rs.SheetSpendFault(a.GetReferences(), resources)
}
