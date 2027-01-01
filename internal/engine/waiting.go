package engine

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// ErrWaiting refuses what would change the board or a sheet while a question
// is open (VTT-1447).
var ErrWaiting = errors.New("An ability is not finished, and the table waits for it.") //nolint:staticcheck // shown to a person as written

// MayLandWhileWaiting refuses env with ErrWaiting when st holds an open
// question and env is none of what the table goes on with (VTT-1447). Call it
// for what is appended to a world log only: a character log is told of a
// withdrawal or a hidden token while a question is open.
func MayLandWhileWaiting(st *State, env *vttv1.Envelope) error {
	if st.Waiting == nil {
		return nil
	}
	switch env.GetPayload().(type) {
	case *vttv1.Envelope_SessionStarted, *vttv1.Envelope_SessionEnded,
		*vttv1.Envelope_NarrationAdded, *vttv1.Envelope_WhisperAdded,
		*vttv1.Envelope_NoteUpserted, *vttv1.Envelope_NoteDeleted,
		*vttv1.Envelope_ActorControlGranted, *vttv1.Envelope_ActorControlRevoked,
		*vttv1.Envelope_UseReplied, *vttv1.Envelope_UseBrokenOff:
		return nil
	}
	return ErrWaiting
}

func openQuestion(st *State, ua *vttv1.UseAsked) error {
	if n := len(ua.GetUseId()); n == 0 || n > maxIDBytes {
		return fmt.Errorf("engine: use id must be 1-%d bytes, got %d", maxIDBytes, n)
	}
	if n := len(ua.GetSoFar().GetAbilityId()); n == 0 || n > maxIDBytes {
		return fmt.Errorf("engine: ability id must be 1-%d bytes, got %d", maxIDBytes, n)
	}
	if n := len(ua.GetQuestion().GetWording()); n == 0 || n > maxNameBytes {
		return fmt.Errorf("engine: question must be 1-%d bytes, got %d", maxNameBytes, n)
	}
	for _, o := range ua.GetQuestion().GetOptions() {
		if n := len(o.GetLabel()); n > maxIDBytes {
			return fmt.Errorf("engine: option label must be at most %d bytes, got %d", maxIDBytes, n)
		}
		if n := len(o.GetName()); n > maxNameBytes {
			return fmt.Errorf("engine: option name must be at most %d bytes, got %d", maxNameBytes, n)
		}
	}
	if st.Waiting != nil {
		return fmt.Errorf("engine: use %q asks while use %q waits", ua.GetUseId(), st.Waiting.GetUseId())
	}
	st.Waiting = proto.Clone(ua).(*vttv1.UseAsked)
	return nil
}

// closeQuestion ends the open question, refusing a use that is not the open one.
func closeQuestion(st *State, useID string) error {
	if st.Waiting == nil || st.Waiting.GetUseId() != useID {
		return fmt.Errorf("engine: use %q does not wait", useID)
	}
	st.Waiting = nil
	return nil
}

func replyToQuestion(st *State, ur *vttv1.UseReplied) error {
	g := ur.GetGiven()
	if n := len(g.GetText()); n > maxTextBytes {
		return fmt.Errorf("engine: reply text must be at most %d bytes, got %d", maxTextBytes, n)
	}
	if open := st.Waiting.GetQuestion().GetOrdinal(); st.Waiting != nil && g.GetOrdinal() != open {
		return fmt.Errorf("engine: reply to question %d while question %d is open", g.GetOrdinal(), open)
	}
	return closeQuestion(st, ur.GetUseId())
}
