package gateway

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const errNoRulesetLoaded = "gateway: no ruleset loaded"

// Answer every failure as an ok=false result, never a close: authorization
// already ran in handleCommand (SPEC-012).
func (s *Server) handleUseAbility(requestID string, cmd *vttv1.UseAbility, st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	if s.ruleset == nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: errNoRulesetLoaded}
	}
	if a, held := st.Actors[cmd.GetActorId()]; held {
		if err := s.ruleset.UseFault(a, cmd); err != nil {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
		}
	}
	if err := s.ruleset.AimFault(st, cmd, p.Role == identity.RolePlayer); err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}

	envs, err := rules.ResolveSeen(s.ruleset, st, cmd, s.roller, seesThrough(st))
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	if asked := envs[0].GetUseAsked(); asked != nil {
		if asked.UseId, err = newEventID(); err != nil {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
		}
	}
	if entry := s.rulesetNamed(st); entry != nil {
		envs = append([]*vttv1.Envelope{entry}, envs...)
	}
	firstSeq, err := s.appendIssued(envs, p)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: firstSeq}
}

// Keep both stamps: the store needs an EventId (SPEC-012), and each entry names
// its issuer (VTT-976).
func (s *Server) appendIssued(envs []*vttv1.Envelope, p *identity.Participant) (int64, error) {
	now := timestamppb.Now()
	for _, env := range envs {
		id, err := newEventID()
		if err != nil {
			return 0, err
		}
		env.EventId = id
		env.ParticipantId = p.ID
		env.ActorRole = string(p.Role)
		env.OccurredAt = now
	}
	return s.campaign.AppendBatch(envs)
}

// Prepend it to a use's or ability removal's batch; needs s.ruleset (SPEC-026).
func (s *Server) rulesetNamed(st *engine.State) *vttv1.Envelope {
	rs := s.ruleset
	if st.RulesetID == rs.ID && st.RulesetVersion == rs.Version {
		return nil
	}
	return &vttv1.Envelope{Payload: &vttv1.Envelope_RulesetNamed{RulesetNamed: &vttv1.RulesetNamed{
		RulesetId: rs.ID, Version: rs.Version, Name: rs.Name}}}
}
