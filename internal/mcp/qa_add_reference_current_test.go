package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/mcp"
)

type qarsGateway struct {
	mu   sync.Mutex
	sent []*vttv1.ClientCommand
}

func (g *qarsGateway) commands() []*vttv1.ClientCommand {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.sent)
}

func (g *qarsGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	ctx := r.Context()
	write := func(f *vttv1.ServerFrame) bool {
		b, err := protojson.Marshal(f)
		return err == nil && conn.Write(ctx, websocket.MessageText, b) == nil
	}
	if !write(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_CatchUpHead{CatchUpHead: &vttv1.CatchUpHead{}}}) ||
		!write(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_PresenceSnapshot{PresenceSnapshot: &vttv1.PresenceSnapshot{}}}) {
		return
	}
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var cmd vttv1.ClientCommand
		if protojson.Unmarshal(data, &cmd) != nil {
			return
		}
		g.mu.Lock()
		g.sent = append(g.sent, &cmd)
		g.mu.Unlock()
		res := &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: true, Sequence: 1}
		if !write(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_Result{Result: res}}) {
			return
		}
	}
}

func qarsSession(t *testing.T) (*mcpsdk.ClientSession, *qarsGateway) {
	t.Helper()
	tools, err := os.ReadFile("../../contract/gen/tools/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	g := &qarsGateway{}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	s, err := mcp.New(mcp.Config{
		WSURL:     "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws",
		Token:     "qars-token",
		ToolsJSON: tools,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ct, st := mcpsdk.NewInMemoryTransports()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.Run(ctx, st)
	}()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "qars", Version: "0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		cancel()
		<-done
	})
	return cs, g
}

func qarsCall(t *testing.T, cs *mcpsdk.ClientSession, resources string) (string, bool) {
	t.Helper()
	var res map[string]any
	if err := json.Unmarshal([]byte(resources), &res); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: "add_reference", Arguments: map[string]any{
		"actorId":     "bravo",
		"referenceId": "ember",
		"reference":   map[string]any{"entryId": "india", "place": "november"},
		"resources":   res,
	}})
	if err != nil {
		return err.Error(), true
	}
	var text []string
	for _, c := range out.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			text = append(text, tc.Text)
		}
	}
	return strings.Join(text, "\n"), out.IsError
}

// VTT-1137
func TestQARSTheToolRefusesAValuelessCurrentBeforeSendingAnyCommand(t *testing.T) {
	for _, c := range []struct{ name, resources, key string }{
		{"left out", `{"romeo":{"max":4}}`, "romeo"},
		{"null", `{"romeo":{"current":null,"max":4}}`, "romeo"},
		{"the later key of two", `{"romeo":{"max":4},"quebec":{"current":1}}`, "romeo"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs, g := qarsSession(t)
			text, isErr := qarsCall(t, cs, c.resources)
			if !isErr {
				t.Fatalf("tool accepted %s: %s", c.resources, text)
			}
			t.Logf("refused: %s", text)
			if !strings.Contains(text, "bravo") || !strings.Contains(text, c.key) {
				t.Errorf("refusal %q does not name the actor and %q", text, c.key)
			}
			if strings.Contains(text, "quebec") {
				t.Errorf("refusal %q names the valued key", text)
			}
			for _, cmd := range g.commands() {
				if cmd.GetAddReference() != nil {
					t.Errorf("the tool sent %v", cmd)
				}
			}
		})
	}
}

// VTT-1137
func TestQARSTheToolPassesACurrentOfZero(t *testing.T) {
	cs, g := qarsSession(t)
	text, isErr := qarsCall(t, cs, `{"romeo":{"current":0,"max":4}}`)
	if isErr {
		t.Fatalf("tool refused a current of 0: %s", text)
	}
	var got *vttv1.AddReference
	for _, cmd := range g.commands() {
		if a := cmd.GetAddReference(); a != nil {
			got = a
		}
	}
	if got == nil {
		t.Fatal("the tool sent no add_reference")
	}
	r, ok := got.GetResources()["romeo"]
	if !ok || r.GetCurrent() != 0 || r.GetMax() != 4 || len(got.GetResources()) != 1 {
		t.Errorf("sent resources %v, want romeo at 0/4", got.GetResources())
	}
	if got.GetActorId() != "bravo" || got.GetReferenceId() != "ember" ||
		got.GetReference().GetEntryId() != "india" || got.GetReference().GetPlace() != "november" {
		t.Errorf("sent %v", got)
	}
}

// VTT-1138
func TestQARSTheToolsSchemaDocumentsResourcesAndDoesNotRequireThem(t *testing.T) {
	cs, _ := qarsSession(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name != "add_reference" {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		if p, ok := schema.Properties["resources"]; !ok || p.Description == "" {
			t.Errorf("the schema does not document resources: %s", raw)
		}
		if slices.Contains(schema.Required, "resources") {
			t.Errorf("the schema requires resources: %v", schema.Required)
		}
		return
	}
	t.Fatal("no add_reference tool listed")
}
