package gateway

import (
	"fmt"
	"maps"
	"slices"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Read an addition against rs alone; the sheet is read by handleReferenceChange
// and the rest by the fold (SPEC-013, VTT-1130, VTT-1131, VTT-1061).
func validateAddReference(cmd *vttv1.AddReference, rs *rules.Ruleset) error {
	if cmd.GetReferenceId() == "" {
		return referenceChangeFault("add_reference", cmd.GetActorId(), "reference_id", "must not be empty")
	}
	if rs == nil {
		if keys := slices.Sorted(maps.Keys(cmd.GetResources())); len(keys) > 0 {
			return referenceChangeFault("add_reference", cmd.GetActorId(), "resources", fmt.Sprintf(
				"carries resource %q, and no ruleset is served to say what the ability spends", keys[0]))
		}
		return nil
	}
	if f := rs.ReferenceFault(cmd.GetReferenceId(), cmd.GetReference()); f != nil {
		return referenceChangeFault("add_reference", cmd.GetActorId(), f.Field, f.Reason)
	}
	return nil
}

// handleReferenceChange appends ToEvent's event of cmd, then a ResourceAdded per
// resource an addition carries, in one batch with no RulesetNamed, or nothing
// (SPEC-028, VTT-1126, VTT-1131, VTT-1135).
func (s *Server) handleReferenceChange(requestID string, cmd *vttv1.ClientCommand, st *engine.State,
	p *identity.Participant) *vttv1.CommandResult {
	if err := referenceSheetFault(cmd, st, s.ruleset); err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	env, err := ToEvent(cmd, p)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	envs := []*vttv1.Envelope{env}
	ar := cmd.GetAddReference()
	for _, name := range slices.Sorted(maps.Keys(ar.GetResources())) {
		// Copy the carried value whole: the gateway reads no current (SPEC-025).
		value, _ := proto.Clone(ar.GetResources()[name]).(*vttv1.Resource)
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceAdded{ResourceAdded: &vttv1.ResourceAdded{
			ActorId: ar.GetActorId(), Resource: name, Value: value}}})
	}
	return s.appendChange(requestID, envs, p)
}

// handleRemoveReference appends the ReferenceRemoved ToEvent makes of cmd in
// the batch removalBatch puts it in, or nothing (SPEC-028, VTT-1132, VTT-1134).
func (s *Server) handleRemoveReference(requestID string, cmd *vttv1.ClientCommand, st *engine.State,
	p *identity.Participant) *vttv1.CommandResult {
	env, err := ToEvent(cmd, p)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	return s.appendChange(requestID, s.removalBatch(env, cmd.GetRemoveReference(), st), p)
}

// Leave a reference the sheet does not hold to the fold: it names no place, so
// its batch is env alone (SPEC-026, VTT-1132, VTT-1133, VTT-1134, VTT-1148).
func (s *Server) removalBatch(env *vttv1.Envelope, rr *vttv1.RemoveReference, st *engine.State) []*vttv1.Envelope {
	if s.ruleset == nil {
		return []*vttv1.Envelope{env}
	}
	a := st.Actors[rr.GetActorId()]
	ability, named := abilityOf(s.ruleset, a.GetReferences()[rr.GetReferenceId()])
	if !named {
		return []*vttv1.Envelope{env}
	}
	envs := []*vttv1.Envelope{env}
	if entry := s.rulesetNamed(st); entry != nil {
		envs = []*vttv1.Envelope{entry, env}
	}
	if name, ok := orphanedBy(s.ruleset, a, rr.GetReferenceId(), ability); ok {
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceRemoved{ResourceRemoved: &vttv1.ResourceRemoved{
			ActorId: rr.GetActorId(), Resource: name}}})
	}
	return envs
}

// Keep a resource another ability the sheet still holds spends (VTT-1132).
func orphanedBy(rs *rules.Ruleset, a *vttv1.Actor, id, ability string) (string, bool) {
	spent, _ := rs.Spends(ability)
	if _, holds := a.GetResources()[spent]; !holds {
		return "", false
	}
	rest := maps.Clone(a.GetReferences())
	delete(rest, id)
	for _, other := range rs.AbilitiesOf(rest) {
		if r, _ := rs.Spends(other); r == spent {
			return "", false
		}
	}
	return spent, true
}

func abilityOf(rs *rules.Ruleset, r *vttv1.Reference) (string, bool) {
	ids := rs.AbilitiesOf(map[string]*vttv1.Reference{"": r})
	if len(ids) == 0 {
		return "", false
	}
	return ids[0], true
}

// Stamp every envelope with its own id, one time and the issuer, and answer
// the batch's first sequence (VTT-1149, VTT-1150).
func (s *Server) appendChange(requestID string, envs []*vttv1.Envelope, p *identity.Participant) *vttv1.CommandResult {
	now := timestamppb.Now()
	for _, env := range envs {
		id, err := newEventID()
		if err != nil {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
		}
		env.EventId, env.ParticipantId, env.ActorRole, env.OccurredAt = id, p.ID, string(p.Role), now
	}
	seq, err := s.campaign.AppendBatch(envs)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: seq}
}

// Leave to the fold an id an addition's sheet holds already, one a change's
// sheet does not, and an actor the snapshot does not hold, all but the keys
// addResourcesFault reads (VTT-1147, VTT-1047).
func referenceSheetFault(cmd *vttv1.ClientCommand, st *engine.State, rs *rules.Ruleset) error {
	if rs == nil {
		return nil
	}
	if ar := cmd.GetAddReference(); ar != nil {
		a := st.Actors[ar.GetActorId()]
		refs := a.GetReferences()
		if _, holds := refs[ar.GetReferenceId()]; holds {
			return nil
		}
		if f := rs.CopyFault(refs, ar.GetReferenceId(), ar.GetReference()); f != nil {
			return referenceChangeFault("add_reference", ar.GetActorId(), f.Field, f.Reason)
		}
		return addResourcesFault(ar, a, rs)
	}
	rc := cmd.GetChangeReference()
	refs := st.Actors[rc.GetActorId()].GetReferences()
	was, holds := refs[rc.GetReferenceId()]
	if !holds {
		return nil
	}
	r := &vttv1.Reference{EntryId: was.GetEntryId(), Place: rc.GetPlace(), State: rc.GetState(), Tally: rc.Tally}
	if f := rs.ReferenceFault(rc.GetReferenceId(), r); f != nil {
		return referenceChangeFault("change_reference", rc.GetActorId(), f.Field, f.Reason)
	}
	if f := rs.CopyFault(refs, rc.GetReferenceId(), r); f != nil {
		return referenceChangeFault("change_reference", rc.GetActorId(), f.Field, f.Reason)
	}
	return nil
}

// Read the keys for an actor the snapshot does not hold too, and the sheet
// only for one it holds (VTT-1127, VTT-1128, VTT-1129, VTT-1147).
func addResourcesFault(ar *vttv1.AddReference, a *vttv1.Actor, rs *rules.Ruleset) error {
	ability, _ := abilityOf(rs, ar.GetReference())
	spent, limited := rs.Spends(ability)
	for _, key := range slices.Sorted(maps.Keys(ar.GetResources())) {
		if !limited || key != spent {
			return referenceChangeFault("add_reference", ar.GetActorId(), "resources", fmt.Sprintf(
				"reference %q names no ability that spends resource %q", ar.GetReferenceId(), key))
		}
	}
	if a == nil || !limited {
		return nil
	}
	_, holds := a.GetResources()[spent]
	_, carried := ar.GetResources()[spent]
	if holds && carried {
		return referenceChangeFault("add_reference", ar.GetActorId(), "resources",
			fmt.Sprintf("the sheet holds resource %q already", spent))
	}
	if !holds && !carried {
		return referenceChangeFault("add_reference", ar.GetActorId(), "resources", fmt.Sprintf(
			"ability %q spends resource %q, which the sheet does not hold: add it with its value", ability, spent))
	}
	return nil
}

func referenceChangeFault(command, actorID, field, reason string) error {
	return fmt.Errorf("gateway: %s: actor %q: %s: %s", command, actorID, field, reason)
}
