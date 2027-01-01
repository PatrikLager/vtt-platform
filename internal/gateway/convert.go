package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

// ErrUnknownCommand is returned by ToEvent for an unset or unrecognized
// ClientCommand oneof.
var ErrUnknownCommand = errors.New("gateway: unknown or empty command")

// ToEvent converts an authorized ClientCommand into the past-tense Envelope
// it becomes, stamping EventId, ParticipantId, ActorRole and OccurredAt
// (SPEC-013). TestEveryClientCommandConverts lists the commands that do not
// convert here.
func ToEvent(cmd *vttv1.ClientCommand, p *identity.Participant) (*vttv1.Envelope, error) {
	env := &vttv1.Envelope{
		ParticipantId: p.ID,
		ActorRole:     string(p.Role),
		OccurredAt:    timestamppb.Now(),
	}
	// Validate nothing in these arms: Authorize, the validators and the fold
	// have (SPEC-013).
	switch c := cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_MoveToken:
		env.Payload = &vttv1.Envelope_TokenMoved{TokenMoved: &vttv1.TokenMoved{
			TokenId: c.MoveToken.GetTokenId(),
			To:      c.MoveToken.GetTo(),
			Reason:  c.MoveToken.GetReason(),
		}}
	case *vttv1.ClientCommand_AddActor:
		env.Payload = &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: c.AddActor.GetActor(),
		}}
	case *vttv1.ClientCommand_PlaceToken:
		env.Payload = &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
			TokenId:  c.PlaceToken.GetTokenId(),
			SceneId:  c.PlaceToken.GetSceneId(),
			ActorId:  c.PlaceToken.GetActorId(),
			Position: c.PlaceToken.GetPosition(),
			Name:     c.PlaceToken.GetName(),
			Notes:    c.PlaceToken.GetNotes(),
			GmName:   c.PlaceToken.GetGmName(),
			GmNotes:  c.PlaceToken.GetGmNotes(),
		}}
	case *vttv1.ClientCommand_DescribeToken:
		env.Payload = &vttv1.Envelope_TokenDescribed{TokenDescribed: &vttv1.TokenDescribed{
			TokenId: c.DescribeToken.GetTokenId(),
			Name:    c.DescribeToken.GetName(),
			Notes:   c.DescribeToken.GetNotes(),
			GmName:  c.DescribeToken.GetGmName(),
			GmNotes: c.DescribeToken.GetGmNotes(),
		}}
	case *vttv1.ClientCommand_RemoveToken:
		env.Payload = &vttv1.Envelope_TokenRemoved{TokenRemoved: &vttv1.TokenRemoved{
			TokenId: c.RemoveToken.GetTokenId(),
		}}
	case *vttv1.ClientCommand_StartSession:
		env.Payload = &vttv1.Envelope_SessionStarted{SessionStarted: &vttv1.SessionStarted{
			Name: c.StartSession.GetName(),
		}}
	case *vttv1.ClientCommand_EndSession:
		env.Payload = &vttv1.Envelope_SessionEnded{SessionEnded: &vttv1.SessionEnded{}}
	case *vttv1.ClientCommand_RemoveCondition:
		env.Payload = &vttv1.Envelope_ConditionRemoved{ConditionRemoved: &vttv1.ConditionRemoved{
			ActorId:     c.RemoveCondition.GetActorId(),
			ConditionId: c.RemoveCondition.GetConditionId(),
			Reason:      "manual",
		}}
	case *vttv1.ClientCommand_AddReference:
		env.Payload = &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
			ActorId:     c.AddReference.GetActorId(),
			ReferenceId: c.AddReference.GetReferenceId(),
			Reference:   c.AddReference.GetReference(),
		}}
	case *vttv1.ClientCommand_RemoveReference:
		env.Payload = &vttv1.Envelope_ReferenceRemoved{ReferenceRemoved: &vttv1.ReferenceRemoved{
			ActorId:     c.RemoveReference.GetActorId(),
			ReferenceId: c.RemoveReference.GetReferenceId(),
		}}
	case *vttv1.ClientCommand_ChangeReference:
		env.Payload = &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
			ActorId:     c.ChangeReference.GetActorId(),
			ReferenceId: c.ChangeReference.GetReferenceId(),
			Place:       c.ChangeReference.GetPlace(),
			State:       c.ChangeReference.GetState(),
			Tally:       c.ChangeReference.Tally,
		}}
	case *vttv1.ClientCommand_AddTeam:
		env.Payload = &vttv1.Envelope_TeamAdded{TeamAdded: &vttv1.TeamAdded{
			TeamId:  c.AddTeam.GetTeamId(),
			Name:    c.AddTeam.GetName(),
			Stances: c.AddTeam.GetStances(),
		}}
	case *vttv1.ClientCommand_SetStance:
		env.Payload = &vttv1.Envelope_StanceChanged{StanceChanged: &vttv1.StanceChanged{
			TeamA:  c.SetStance.GetTeamA(),
			TeamB:  c.SetStance.GetTeamB(),
			Stance: c.SetStance.GetStance(),
		}}
	case *vttv1.ClientCommand_SetActorTeam:
		env.Payload = &vttv1.Envelope_ActorTeamChanged{ActorTeamChanged: &vttv1.ActorTeamChanged{
			ActorId: c.SetActorTeam.GetActorId(),
			TeamId:  c.SetActorTeam.GetTeamId(),
		}}
	case *vttv1.ClientCommand_AddNarration:
		env.Payload = &vttv1.Envelope_NarrationAdded{NarrationAdded: &vttv1.NarrationAdded{
			Text:           c.AddNarration.GetText(),
			As:             c.AddNarration.GetAs(),
			AnchorFromSeq:  c.AddNarration.GetAnchorFromSeq(),
			AnchorToSeq:    c.AddNarration.GetAnchorToSeq(),
			OutOfCharacter: c.AddNarration.GetOutOfCharacter(),
		}}
	case *vttv1.ClientCommand_AddWhisper:
		env.Payload = &vttv1.Envelope_WhisperAdded{WhisperAdded: &vttv1.WhisperAdded{
			Text:        c.AddWhisper.GetText(),
			ToActorIds:  c.AddWhisper.GetToActorIds(),
			FromActorId: c.AddWhisper.GetFromActorId(),
		}}
	case *vttv1.ClientCommand_UpsertNote:
		env.Payload = &vttv1.Envelope_NoteUpserted{NoteUpserted: &vttv1.NoteUpserted{
			Key:        c.UpsertNote.GetKey(),
			Title:      c.UpsertNote.GetTitle(),
			Text:       c.UpsertNote.GetText(),
			Visibility: c.UpsertNote.GetVisibility(),
		}}
	case *vttv1.ClientCommand_DeleteNote:
		env.Payload = &vttv1.Envelope_NoteDeleted{NoteDeleted: &vttv1.NoteDeleted{
			Key: c.DeleteNote.GetKey(),
		}}
	case *vttv1.ClientCommand_GrantActorControl:
		// Carry Kind through (TestToEventGrantActorControlCarriesTheKind): a
		// dropped kind answers ok=true and records a grant that changes no kind.
		env.Payload = &vttv1.Envelope_ActorControlGranted{ActorControlGranted: &vttv1.ActorControlGranted{
			ActorId:       c.GrantActorControl.GetActorId(),
			ParticipantId: c.GrantActorControl.GetParticipantId(),
			Kind:          c.GrantActorControl.GetKind(),
		}}
	case *vttv1.ClientCommand_RevokeActorControl:
		env.Payload = &vttv1.Envelope_ActorControlRevoked{ActorControlRevoked: &vttv1.ActorControlRevoked{
			ActorId:       c.RevokeActorControl.GetActorId(),
			ParticipantId: c.RevokeActorControl.GetParticipantId(),
		}}
	case *vttv1.ClientCommand_OpenDoor:
		env.Payload = &vttv1.Envelope_DoorOpened{DoorOpened: &vttv1.DoorOpened{
			SceneId: c.OpenDoor.GetSceneId(),
			At:      c.OpenDoor.GetAt(),
			ActorId: c.OpenDoor.GetActorId(),
		}}
	case *vttv1.ClientCommand_CloseDoor:
		env.Payload = &vttv1.Envelope_DoorClosed{DoorClosed: &vttv1.DoorClosed{
			SceneId: c.CloseDoor.GetSceneId(),
			At:      c.CloseDoor.GetAt(),
			ActorId: c.CloseDoor.GetActorId(),
		}}
	default:
		return nil, ErrUnknownCommand
	}

	id, err := newEventID()
	if err != nil {
		return nil, err
	}
	env.EventId = id
	return env, nil
}

// Call voice only on what Authorize accepted, with the snapshot it judged (VTT-496).
func voice(env *vttv1.Envelope, cmd *vttv1.ClientCommand, p *identity.Participant, st *engine.State) {
	n := env.GetNarrationAdded()
	if n == nil {
		return
	}
	switch {
	case n.GetOutOfCharacter():
		n.As = p.Name
	case p.Role == identity.RolePlayer:
		n.As = st.Actors[cmd.GetAddNarration().GetActorId()].GetName()
	}
}

func newEventID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gateway: generate event id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
