package gateway

import (
	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Place every command here: one left out is refused while a question is open
// and fails TestTheTableWaitsForTheReply (VTT-1447).
var whileWaiting = map[string]bool{
	"move_token":           false,
	"add_actor":            false,
	"place_token":          false,
	"describe_token":       false,
	"remove_token":         false,
	"remove_actor":         false,
	"use_ability":          false,
	"remove_condition":     false,
	"add_reference":        false,
	"change_reference":     false,
	"remove_reference":     false,
	"load_adventure":       false,
	"load_map":             false,
	"add_team":             false,
	"set_stance":           false,
	"set_actor_team":       false,
	"open_door":            false,
	"close_door":           false,
	"reply_to_question":    true,
	"break_off_use":        true,
	"start_session":        true,
	"end_session":          true,
	"add_narration":        true,
	"add_whisper":          true,
	"upsert_note":          true,
	"delete_note":          true,
	"grant_actor_control":  true,
	"revoke_actor_control": true,
	"promote_participant":  true,
	"remove_participant":   true,
	"set_join_door":        true,
	"rotate_join_link":     true,
	"set_viewpoint":        true,
}

const noQuestionForYou plainRefusal = "There is no question for you to reply to."

const (
	errNotWaiting   = "That ability is not waiting."
	errRulesetMoved = "The ruleset has changed since this ability was used. The DM can break it off."
)

// mayReply answers a player alike when nothing is asked and when another is: a
// varying refusal tells that a question is open (VTT-1481).
func mayReply(p *identity.Participant, st *engine.State) error {
	if !controls(st.Actors[st.Waiting.GetQuestion().GetAskedActorId()], p.ID) {
		return noQuestionForYou
	}
	return nil
}

// seesThrough answers sight as the actor asked has it, whoever replies for it.
func seesThrough(st *engine.State) rules.Sees {
	return func(askedID, targetID string) bool {
		return perceive.SeesActor(perceive.Eyes{Shoulder: askedID}, st, targetID)
	}
}

// open reports whether st holds the question cmd replies to.
func open(st *engine.State, cmd *vttv1.ReplyToQuestion) bool {
	return st != nil && st.Waiting != nil && st.Waiting.GetUseId() == cmd.GetUseId() &&
		st.Waiting.GetQuestion().GetOrdinal() == cmd.GetGiven().GetOrdinal()
}

func (s *Server) handleReply(requestID string, cmd *vttv1.ReplyToQuestion, st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	refused := func(why string) *vttv1.CommandResult {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: why}
	}
	if !open(st, cmd) {
		return refused(noQuestionForYou.Error())
	}
	if s.ruleset == nil {
		return refused(errNoRulesetLoaded)
	}
	// Ask this before the steps run: another version may read the same dice as
	// another outcome (VTT-1452).
	if s.rulesetNamed(st) != nil {
		return refused(errRulesetMoved)
	}
	envs, err := rules.Continue(s.ruleset, st, st.Waiting, cmd.GetGiven(), s.roller, seesThrough(st), p.Role == identity.RolePlayer)
	if err != nil {
		return refused(err.Error())
	}
	firstSeq, err := s.appendIssued(envs, p)
	if err != nil {
		// Another reply or a breaking off may have landed since st was read.
		if !open(s.campaign.State(), cmd) {
			return refused(noQuestionForYou.Error())
		}
		return refused(err.Error())
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: firstSeq}
}

func (s *Server) handleBreakOff(requestID string, cmd *vttv1.BreakOffUse, st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	refused := func(why string) *vttv1.CommandResult {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: why}
	}
	waits := func(st *engine.State) bool {
		return st != nil && st.Waiting != nil && st.Waiting.GetUseId() == cmd.GetUseId()
	}
	if !waits(st) {
		return refused(errNotWaiting)
	}
	seq, err := s.appendIssued([]*vttv1.Envelope{{Payload: &vttv1.Envelope_UseBrokenOff{
		UseBrokenOff: &vttv1.UseBrokenOff{UseId: cmd.GetUseId()},
	}}}, p)
	if err != nil {
		if !waits(s.campaign.State()) {
			return refused(errNotWaiting)
		}
		return refused(err.Error())
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: seq}
}
