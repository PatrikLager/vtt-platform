package gateway_test

// Pins VTT-778 over the wire; see SPEC-025.

import (
	"context"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

const (
	qaAVSession = "sess-qa-av"
	qaAVScene   = "scn-qa-av"
)

var qaAVRoles = []identity.Role{
	identity.RoleDM, identity.RoleAgent,
	identity.RolePlayer, identity.RoleSpectator,
}

type qaAVTable struct {
	c      *campaign.Campaign
	wsURL  string
	tokens map[identity.Role]string
	pids   map[identity.Role]string
	reqN   int
}

type qaAVOutcome struct {
	res      *vttv1.CommandResult
	appended []*vttv1.Envelope
	before   *engine.State
	after    *engine.State
	role     identity.Role
	pid      string
}

func qaAVRes(cur, mx int32) *vttv1.Resource {
	return &vttv1.Resource{Current: cur, Max: mx}
}

func qaAVActor(id string, abilities []string, res map[string]*vttv1.Resource) *vttv1.Actor {
	return &vttv1.Actor{
		ActorId:    id,
		Name:       "QA " + id,
		Attributes: map[string]int32{"brawn": 3, "grit": 1, "footing": 10},
		Resources:  res,
		Kind:       vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		AbilityIds: abilities,
	}
}

// qaAVCast is the standard cast; act-u, act-o and act-c are seeded unfit on purpose.
func qaAVCast() []*vttv1.Actor {
	return []*vttv1.Actor{
		qaAVActor("act-a", []string{"fists"},
			map[string]*vttv1.Resource{"drink": qaAVRes(0, 4)}),
		qaAVActor("act-t", []string{"fists"},
			map[string]*vttv1.Resource{"drink": qaAVRes(0, 5)}),
		qaAVActor("act-c", []string{"fists"},
			map[string]*vttv1.Resource{"stamina": qaAVRes(1, 2), "drink": qaAVRes(0, 4)}),
		qaAVActor("act-d", nil, nil),
		qaAVActor("act-u", []string{"chair-swing"}, nil),
		qaAVActor("act-e", []string{"fists", "chair-swing", "sober-up"},
			map[string]*vttv1.Resource{"stamina": qaAVRes(1, 2), "drink": qaAVRes(2, 4)}),
		qaAVActor("act-r", []string{"chair-swing", "fists", "chair-swing"},
			map[string]*vttv1.Resource{"stamina": qaAVRes(2, 2)}),
		qaAVActor("act-o", []string{"old-move", "fists"},
			map[string]*vttv1.Resource{"stamina": qaAVRes(1, 2), "drink": qaAVRes(1, 4)}),
		qaAVActor("act-s", []string{"sober-up", "chair-swing", "fists"},
			map[string]*vttv1.Resource{"stamina": qaAVRes(2, 3)}),
	}
}

func qaAVOpen(t *testing.T, actors ...*vttv1.Actor) *qaAVTable {
	t.Helper()
	dir := t.TempDir()
	c, err := campaign.Open(dir)
	if err != nil {
		t.Fatalf("campaign.Open: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	ids, err := identity.Open(campaign.LogPath(dir))
	if err != nil {
		t.Fatalf("identity.Open: %v", err)
	}
	t.Cleanup(func() { _ = ids.Close() })
	tb := &qaAVTable{c: c, tokens: map[identity.Role]string{}, pids: map[identity.Role]string{}}
	for _, r := range qaAVRoles {
		tok, id, err := ids.CreateInvite("qa-"+string(r), mintRole(r))
		if err != nil {
			t.Fatalf("CreateInvite %s: %v", r, err)
		}
		tb.tokens[r] = tok
		tb.pids[r] = id
	}
	seed := []*vttv1.Envelope{
		{Payload: &vttv1.Envelope_SessionStarted{SessionStarted: &vttv1.SessionStarted{Name: "qa"}}},
		{Payload: &vttv1.Envelope_SceneCreated{SceneCreated: &vttv1.SceneCreated{
			SceneId: qaAVScene, Name: "QA", GridWidth: 16, GridHeight: 4,
		}}},
	}
	for i, a := range actors {
		seed = append(seed,
			&vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}}},
			&vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "tok-" + a.GetActorId(), SceneId: qaAVScene, ActorId: a.GetActorId(),
				Position: &vttv1.GridPosition{X: int32(i), Y: 0},
			}}})
		if a.GetActorId() == "act-a" {
			seed = append(seed, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorControlGranted{
				ActorControlGranted: &vttv1.ActorControlGranted{
					ActorId: "act-a", ParticipantId: tb.pids[identity.RolePlayer],
					Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
				},
			}})
		}
	}
	for i, e := range seed {
		e.EventId = fmt.Sprintf("evt-qa-av-seed-%d", i)
		e.SessionId = qaAVSession
		e.OccurredAt = timestamppb.Now()
		e.ActorRole = string(identity.RoleDM)
		e.ParticipantId = tb.pids[identity.RoleDM]
	}
	if _, err := c.AppendBatch(seed); err != nil {
		t.Fatalf("seed AppendBatch: %v", err)
	}
	hs := httptest.NewServer(gateway.New(c, ids).Handler())
	t.Cleanup(hs.Close)
	tb.wsURL = "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws"
	return tb
}

func (tb *qaAVTable) dial(ctx context.Context, t *testing.T, role identity.Role) *websocket.Conn {
	t.Helper()
	url := tb.wsURL + "?token=" + tb.tokens[role] + "&after=0"
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial as %s: %v", role, err)
	}
	conn.SetReadLimit(1 << 22)
	return conn
}

func qaAVRead(ctx context.Context, t *testing.T, conn *websocket.Conn) *vttv1.ServerFrame {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var f vttv1.ServerFrame
	if err := protojson.Unmarshal(data, &f); err != nil {
		t.Fatalf("decode frame %s: %v", data, err)
	}
	return &f
}

// log reads the whole log as the DM sees it, up to the catch-up head.
func (tb *qaAVTable) log(t *testing.T) []*vttv1.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	conn := tb.dial(ctx, t, identity.RoleDM)
	defer conn.Close(websocket.StatusNormalClosure, "")
	first := qaAVRead(ctx, t, conn)
	if first.GetCatchUpHead() == nil {
		t.Fatalf("first frame is not a CatchUpHead: %v", first)
	}
	head := first.GetCatchUpHead().GetHeadSequence()
	var evs []*vttv1.Envelope
	for head > 0 && (len(evs) == 0 || evs[len(evs)-1].GetSequence() < head) {
		if e := qaAVRead(ctx, t, conn).GetEvent(); e != nil {
			evs = append(evs, e)
		}
	}
	return evs
}

func (tb *qaAVTable) send(t *testing.T, role identity.Role, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t.Helper()
	tb.reqN++
	cmd.RequestId = fmt.Sprintf("req-qa-av-%d", tb.reqN)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	conn := tb.dial(ctx, t, role)
	defer conn.Close(websocket.StatusNormalClosure, "")
	raw, err := protojson.Marshal(cmd)
	if err != nil {
		t.Fatalf("encode command: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("write command: %v", err)
	}
	for {
		if r := qaAVRead(ctx, t, conn).GetResult(); r != nil && r.GetRequestId() == cmd.GetRequestId() {
			return r
		}
	}
}

func (tb *qaAVTable) do(t *testing.T, role identity.Role, cmd *vttv1.ClientCommand) qaAVOutcome {
	t.Helper()
	logBefore := tb.log(t)
	stBefore := tb.c.State()
	res := tb.send(t, role, cmd)
	logAfter := tb.log(t)
	stAfter := tb.c.State()
	if len(logAfter) < len(logBefore) {
		t.Fatalf("log shrank from %d to %d", len(logBefore), len(logAfter))
	}
	for i := range logBefore {
		if !proto.Equal(logBefore[i], logAfter[i]) {
			t.Fatalf("log entry %d changed", i)
		}
	}
	return qaAVOutcome{
		res: res, appended: logAfter[len(logBefore):],
		before: stBefore, after: stAfter, role: role, pid: tb.pids[role],
	}
}

func qaAVDescribe(e *vttv1.Envelope) string {
	return fmt.Sprintf("%T", e.GetPayload())
}

func qaAVWantAppended(t *testing.T, o qaAVOutcome, want ...string) {
	t.Helper()
	if !o.res.GetOk() {
		t.Fatalf("refused: %q; want appended %v", o.res.GetError(), want)
	}
	got := make([]string, 0, len(o.appended))
	for _, e := range o.appended {
		got = append(got, qaAVDescribe(e))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("appended %q, want %q", got, want)
	}
	for i, e := range o.appended {
		if e.GetParticipantId() != o.pid || e.GetActorRole() != string(o.role) {
			t.Errorf("event %d stamped %q/%q, want %q/%q",
				i, e.GetParticipantId(), e.GetActorRole(), o.pid, o.role)
		}
		if i > 0 && e.GetSequence() != o.appended[i-1].GetSequence()+1 {
			t.Errorf("event %d sequence %d does not follow %d",
				i, e.GetSequence(), o.appended[i-1].GetSequence())
		}
		if e.GetEventId() == "" || (i > 0 && e.GetEventId() == o.appended[i-1].GetEventId()) {
			t.Errorf("event %d id %q is empty or repeats the one before", i, e.GetEventId())
		}
	}
	qaAVSameBoard(t, o)
}

func qaAVSameBoard(t *testing.T, o qaAVOutcome) {
	t.Helper()
	if !reflect.DeepEqual(o.before.Tokens, o.after.Tokens) {
		t.Errorf("tokens changed")
	}
	if !reflect.DeepEqual(o.before.Conditions, o.after.Conditions) {
		t.Errorf("conditions changed")
	}
}

// VTT-778: with no ruleset served, add_actor reads no ability against the
// resources it holds.
func TestQAAVNoRulesetAddActorReadsNoSpending(t *testing.T) {
	sheets := []*vttv1.Actor{
		qaAVActor("act-n1", []string{"chair-swing"}, nil),
		qaAVActor("act-n2", nil, map[string]*vttv1.Resource{"stamina": qaAVRes(1, 2)}),
	}
	for _, a := range sheets {
		t.Run(a.GetActorId(), func(t *testing.T) {
			tb := qaAVOpen(t, qaAVCast()...)
			o := tb.do(t, identity.RoleDM, &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
				AddActor: &vttv1.AddActor{Actor: a},
			}})
			qaAVWantAppended(t, o, "*vttv1.Envelope_ActorAdded")
			if !proto.Equal(o.appended[0].GetActorAdded().GetActor(), a) {
				t.Errorf("added %v, want %v", o.appended[0].GetActorAdded().GetActor(), a)
			}
		})
	}
}
