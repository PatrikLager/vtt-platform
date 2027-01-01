package mcp_test

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// VTT-1483
func TestTheQuestionToolsReachTheWireCarryingTheirArguments(t *testing.T) {
	seen := make(chan *vttv1.ClientCommand, 2)
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {
		seen <- cmd
		sendResult(t, conn, cmd.GetRequestId(), true, "", 7)
	})
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()

	for _, c := range []struct {
		tool string
		args map[string]any
		want *vttv1.ClientCommand
	}{
		{"reply_to_question", map[string]any{"useId": "use-1", "given": map[string]any{"ordinal": 2, "number": 0}},
			&vttv1.ClientCommand{Command: &vttv1.ClientCommand_ReplyToQuestion{ReplyToQuestion: &vttv1.ReplyToQuestion{
				UseId: "use-1", Given: &vttv1.Given{Ordinal: 2, Number: proto.Int32(0)}}}}},
		{"break_off_use", map[string]any{"useId": "use-1"},
			&vttv1.ClientCommand{Command: &vttv1.ClientCommand_BreakOffUse{BreakOffUse: &vttv1.BreakOffUse{UseId: "use-1"}}}},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: c.tool, Arguments: c.args})
		cancel()
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v result=%+v", c.tool, err, res)
		}
		cmd := <-seen
		cmd.RequestId = ""
		if !proto.Equal(cmd, c.want) {
			t.Errorf("%s sent %v, want %v", c.tool, cmd, c.want)
		}
	}
}
