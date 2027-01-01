package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

// askingServeRuleset writes a ruleset of one ability, which rolls, asks and
// then takes what it rolled, served as version.
func askingServeRuleset(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "abilities"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "guide.md"), "# Asking\n")
	writeFile(t, filepath.Join(dir, "ruleset.json"), `{"id": "asking", "name": "Asking", "format_version": "6", "version": "`+version+`",
		"properties": [{"key": "victor", "type": "resource", "name": "Victor", "description": "The fixture's victor."}],
		"places": [{"key": "november", "name": "November", "description": "The fixture's abilities.", "abilities": true}]}`)
	writeFile(t, filepath.Join(dir, "abilities", "golf.json"), `{"id": "golf", "name": "Golf", "usage": "at_will",
		"targeting": {"range": 1, "max_targets": 1}, "procedure": [
			{"roll": "1d20", "as": "kilo"},
			{"input": "number", "ask": "caster", "question": "How much?", "at_least": "1", "at_most": "4", "as": "spent"},
			{"effect": "resource_change", "resource": "victor", "by": "0 - $kilo - $spent", "on": "caster"}]}`)
	return dir
}

// servedOnce boots path with the ruleset in dir, sends cmd as the DM, and
// stops the server before it answers the result.
func servedOnce(t *testing.T, path, dir, token string, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t.Helper()
	srv, closeFn, err := composeServer(path, "127.0.0.1:0", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		_ = srv.Close()
		if err := closeFn(); err != nil {
			t.Errorf("closeFn: %v", err)
		}
	}()
	if err := waitForHealthz("http://"+ln.Addr().String(), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+ln.Addr().String()+"/ws?token="+token+"&after=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatal(err)
	}
	// Read past the whole replay, however long the log has grown.
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		frame := &vttv1.ServerFrame{}
		if err := protojson.Unmarshal(raw, frame); err != nil {
			t.Fatal(err)
		}
		if r := frame.GetResult(); r != nil {
			return r
		}
	}
}

// onDisk answers what the campaign at path holds open, and ada's victor.
func onDisk(t *testing.T, path string) (*vttv1.UseAsked, int32) {
	t.Helper()
	c, err := campaign.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	st := c.State()
	return st.Waiting, st.Actors["ada"].GetResources()["victor"].GetCurrent()
}

// VTT-1443 VTT-1450 VTT-1452
func TestAnOpenQuestionSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campaign")
	c, err := campaign.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	seeds := []*vttv1.Envelope{{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
		SceneId: "room", Name: "Room", GridWidth: 4, GridHeight: 4}}}}
	for i, id := range []string{"ada", "crow"} {
		seeds = append(seeds, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
			ActorId: id, Name: id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
			Resources:  map[string]*vttv1.Resource{"victor": {Current: 90, Max: 90}},
			References: map[string]*vttv1.Reference{"golf": {EntryId: "golf", Place: "november"}}}}}},
			&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "tok-" + id, SceneId: "room", ActorId: id, Position: &vttv1.GridPosition{X: int32(i), Y: 1}}}})
	}
	for i, env := range seeds {
		env.EventId = "seed-" + string(rune('a'+i))
		if _, err := c.Append(env); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	ids, err := identity.Open(campaign.LogPath(path))
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := ids.CreateInvite("DM", identity.RoleDM)
	if err != nil {
		t.Fatal(err)
	}
	if err := ids.Close(); err != nil {
		t.Fatal(err)
	}

	began, moved := askingServeRuleset(t, "1"), askingServeRuleset(t, "2")
	use := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{UseAbility: &vttv1.UseAbility{
		ActorId: "ada", AbilityId: "golf", TargetIds: []string{"crow"}}}}
	if r := servedOnce(t, path, began, token, use); !r.GetOk() {
		t.Fatalf("the use is refused: %s", r.GetError())
	}
	asked, _ := onDisk(t, path)
	if asked == nil || asked.GetQuestion().GetWording() != "How much?" {
		t.Fatalf("after the restart %v waits", asked)
	}
	number := int32(3)
	reply := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ReplyToQuestion{ReplyToQuestion: &vttv1.ReplyToQuestion{
		UseId: asked.GetUseId(), Given: &vttv1.Given{Ordinal: asked.GetQuestion().GetOrdinal(), Number: &number}}}}
	const other = "The ruleset has changed since this ability was used. The DM can break it off."
	if r := servedOnce(t, path, moved, token, reply); r.GetOk() || r.GetError() != other {
		t.Errorf("under another version the reply is answered ok=%v %q", r.GetOk(), r.GetError())
	}
	if got, _ := onDisk(t, path); !proto.Equal(got, asked) {
		t.Errorf("the refused reply left %v", got)
	}
	if r := servedOnce(t, path, began, token, reply); !r.GetOk() {
		t.Fatalf("the reply is refused: %s", r.GetError())
	}
	waiting, victor := onDisk(t, path)
	rolled := asked.GetSoFar().GetRolls()[0].GetTotal()
	if waiting != nil || victor != 90-rolled-3 {
		t.Errorf("after the reply victor = %d and %v waits, want %d and none", victor, waiting, 90-rolled-3)
	}

	if r := servedOnce(t, path, began, token, use); !r.GetOk() {
		t.Fatalf("a second use is refused: %s", r.GetError())
	}
	second, _ := onDisk(t, path)
	breakOff := &vttv1.ClientCommand{Command: &vttv1.ClientCommand_BreakOffUse{BreakOffUse: &vttv1.BreakOffUse{
		UseId: second.GetUseId()}}}
	r := servedOnce(t, path, moved, token, breakOff)
	if left, _ := onDisk(t, path); !r.GetOk() || left != nil {
		t.Errorf("under another version the breaking off is answered ok=%v %q, and %v waits", r.GetOk(), r.GetError(), left)
	}
}
