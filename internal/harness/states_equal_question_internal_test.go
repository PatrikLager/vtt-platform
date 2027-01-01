package harness

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func TestStatesEqualTellsApartTheQuestionEachHolds(t *testing.T) {
	mk := func(wording string) *engine.State {
		st := engine.NewState()
		if wording != "" {
			st.Waiting = &vttv1.UseAsked{UseId: "u", Question: &vttv1.Question{Wording: wording}}
		}
		return st
	}
	if !statesEqual(mk("What?"), mk("What?")) {
		t.Error("two states holding one question are told apart")
	}
	if statesEqual(mk("What?"), mk("")) || statesEqual(mk("What?"), mk("Who?")) {
		t.Error("states holding different questions are not told apart")
	}
}
