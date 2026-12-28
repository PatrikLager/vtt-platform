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

func TestTheTeamToolsReachTheWireCarryingTheirArguments(t *testing.T) {
	seen := make(chan *vttv1.ClientCommand, 3)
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
		{"add_team", map[string]any{"teamId": "pack", "name": "The Pack",
			"stances": []any{map[string]any{"teamId": "band", "stance": "STANCE_ENEMY"}}},
			&vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddTeam{AddTeam: &vttv1.AddTeam{
				TeamId: "pack", Name: "The Pack",
				Stances: []*vttv1.TeamStance{{TeamId: "band", Stance: vttv1.Stance_STANCE_ENEMY}}}}}},
		{"set_stance", map[string]any{"teamA": "band", "teamB": "pack", "stance": "STANCE_NEUTRAL"},
			&vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetStance{SetStance: &vttv1.SetStance{
				TeamA: "band", TeamB: "pack", Stance: vttv1.Stance_STANCE_NEUTRAL}}}},
		{"set_actor_team", map[string]any{"actorId": "act-ada", "teamId": "pack"},
			&vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetActorTeam{SetActorTeam: &vttv1.SetActorTeam{
				ActorId: "act-ada", TeamId: "pack"}}}},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: c.tool, Arguments: c.args})
		cancel()
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v result=%+v", c.tool, err, res)
		}
		var cmd *vttv1.ClientCommand
		select {
		case cmd = <-seen:
		case <-time.After(3 * time.Second):
			t.Fatalf("%s never reached the wire", c.tool)
		}
		cmd.RequestId = ""
		if !proto.Equal(cmd, c.want) {
			t.Errorf("%s sent %v, want %v", c.tool, cmd, c.want)
		}
	}
}
