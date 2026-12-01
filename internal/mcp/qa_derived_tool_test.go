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

	"github.com/PatrikLager/vtt-platform/internal/mcp"
)

const qadtToken = "qadt-token"

const qadtFull = `{"actor":"actor-full","derived":[{"key":"zulu","total":102,` +
	`"parts":[{"name":"twice","value":94},{"name":"plain","value":8}]},` +
	`{"key":"mike","total":0,"parts":[{"name":"up","value":8},` +
	`{"name":"down","value":-8}]}]}` + "\n"

const qadtAbsent = `{"actor":"no top&x","derived":[{"key":"uniform",` +
	`"why":"the sheet's resource \"tango\" has no maximum",` +
	`"missing":"tango","noMaximum":true}]}` + "\n"

type qadtCall struct {
	path, rawQuery, actor, auth string
}

// qadtGateway stands in for the gateway: its socket, and /api/derived answered
// from a table of bodies by actor id, 404 for any other.
type qadtGateway struct {
	mu     sync.Mutex
	calls  []qadtCall
	bodies map[string]string
	wsURL  string
}

func qadtServe(t *testing.T) *qadtGateway {
	t.Helper()
	g := &qadtGateway{bodies: map[string]string{
		"actor-full": qadtFull, "no top&x": qadtAbsent,
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"catchUpHead":{}}`))
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		actor := r.URL.Query().Get("actor")
		g.mu.Lock()
		g.calls = append(g.calls, qadtCall{
			path: r.URL.Path, rawQuery: r.URL.RawQuery, actor: actor,
			auth: r.Header.Get("Authorization"),
		})
		g.mu.Unlock()
		body, ok := g.bodies[actor]
		if r.URL.Path != "/api/derived" || !ok {
			http.Error(w, "gateway: no such actor", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	g.wsURL = "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	return g
}

func (g *qadtGateway) seen() []qadtCall {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.calls)
}

func qadtSession(t *testing.T, g *qadtGateway) *mcpsdk.ClientSession {
	t.Helper()
	raw, err := os.ReadFile("../../cmd/vtt/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := mcp.New(mcp.Config{WSURL: g.wsURL, Token: qadtToken, ToolsJSON: raw})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	serverSide, clientSide := mcpsdk.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, serverSide) }()
	impl := &mcpsdk.Implementation{Name: "qadt", Version: "0"}
	client := mcpsdk.NewClient(impl, nil)
	cs, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		cancel()
		<-done
	})
	return cs
}

func qadtListed(t *testing.T, cs *mcpsdk.ClientSession) map[string]*mcpsdk.Tool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*mcpsdk.Tool{}
	for _, tool := range res.Tools {
		out[tool.Name] = tool
	}
	return out
}

// qadtCallTool answers the tool's text and whether the call was refused.
func qadtCallTool(
	t *testing.T, cs *mcpsdk.ClientSession, args map[string]any,
) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "get_derived_values", Arguments: args,
	})
	if err != nil {
		return err.Error(), true
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

func qadtFlat(text string) string {
	text = strings.ReplaceAll(text, "`", "")
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func qadtSays(t *testing.T, what, text string, all ...string) {
	t.Helper()
	for _, s := range strings.Split(qadtFlat(text), ". ") {
		holds := true
		for _, word := range all {
			if !strings.Contains(s, strings.ToLower(word)) {
				holds = false
			}
		}
		if holds {
			t.Logf("%s: %s", what, s)
			return
		}
	}
	t.Errorf("no sentence of %s holds all of %q:\n%s", what, all, text)
}

// VTT-1193
func TestQADTGetDerivedValuesIsListedAmongTheTools(t *testing.T) {
	cs := qadtSession(t, qadtServe(t))
	tool, ok := qadtListed(t, cs)["get_derived_values"]
	if !ok {
		t.Fatal("get_derived_values is not listed")
	}
	if !slices.Contains(mcp.GoRegisteredToolNames, "get_derived_values") {
		t.Errorf("GoRegisteredToolNames = %v", mcp.GoRegisteredToolNames)
	}
	schema, _ := tool.InputSchema.(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if _, has := props["actorId"]; !has {
		t.Errorf("get_derived_values takes no actorId: %v", schema)
	}
}

// VTT-1193
func TestQADTGetDerivedValuesReturnsTheRoutesAnswerUnchanged(t *testing.T) {
	g := qadtServe(t)
	cs := qadtSession(t, g)
	for actor, want := range map[string]string{
		"actor-full": qadtFull, "no top&x": qadtAbsent,
	} {
		before := len(g.seen())
		got, refused := qadtCallTool(t, cs, map[string]any{"actorId": actor})
		if refused {
			t.Fatalf("%s: refused: %s", actor, got)
		}
		t.Logf("%s: %q", actor, got)
		if got != want {
			t.Errorf("%s: the tool answered\n%q\nthe route\n%q", actor, got, want)
		}
		calls := g.seen()[before:]
		if len(calls) != 1 {
			t.Fatalf("%s: %d requests, want 1: %v", actor, len(calls), calls)
		}
		c := calls[0]
		if c.path != "/api/derived" || c.actor != actor {
			t.Errorf("%s: read %s?%s", actor, c.path, c.rawQuery)
		}
		if c.auth != "Bearer "+qadtToken {
			t.Errorf("%s: Authorization = %q", actor, c.auth)
		}
		if strings.Contains(c.rawQuery, qadtToken) {
			t.Errorf("%s: the token is in the URL: %s", actor, c.rawQuery)
		}
	}
}

// VTT-1193
func TestQADTGetDerivedValuesRefusesAnArgumentItDoesNotKnow(t *testing.T) {
	g := qadtServe(t)
	cs := qadtSession(t, g)
	if got, refused := qadtCallTool(t, cs,
		map[string]any{"actorId": "actor-full"}); refused || got != qadtFull {
		t.Fatalf("the control call: refused=%v %q", refused, got)
	}
	before := len(g.seen())
	for _, args := range []map[string]any{
		{"actorId": "actor-full", "quebec": 1},
		{"actorId": "actor-full", "actor": "actor-full"},
		{"actorId": "actor-full", "actor_id": "actor-full"},
	} {
		got, refused := qadtCallTool(t, cs, args)
		t.Logf("%v: refused=%v %q", args, refused, got)
		if !refused {
			t.Errorf("%v: answered %q", args, got)
		}
		if strings.Contains(got, `"total"`) {
			t.Errorf("%v: the refusal carries the answer: %q", args, got)
		}
	}
	if n := len(g.seen()) - before; n != 0 {
		t.Logf("the refused calls read the route %d times", n)
	}
}

// What the tool answers for an actor the route refuses is not promised.
func TestQADTGetDerivedValuesForAnActorTheRouteRefusesAnswersNoValue(t *testing.T) {
	cs := qadtSession(t, qadtServe(t))
	got, refused := qadtCallTool(t, cs, map[string]any{"actorId": "no-such-actor"})
	t.Logf("refused=%v %q", refused, got)
	if strings.Contains(got, `"total"`) || strings.Contains(got, `"derived"`) {
		t.Errorf("an actor the route refuses is answered a value: %q", got)
	}
}

// The tool's description: absent is never zero; computed, never set (no row).
func TestQADTGetDerivedValuesSaysAbsentIsNeverZero(t *testing.T) {
	cs := qadtSession(t, qadtServe(t))
	tool, ok := qadtListed(t, cs)["get_derived_values"]
	if !ok {
		t.Fatal("get_derived_values is not listed")
	}
	d := tool.Description
	t.Logf("get_derived_values: %s", d)
	qadtSays(t, "get_derived_values", d, "no total", "absent", "never zero")
	qadtSays(t, "get_derived_values", d, "computed", "never set on a sheet")
}

// VTT-1205
func TestQADTAddActorsSchemaSaysADerivedValueIsNeverSetOnASheet(t *testing.T) {
	cs := qadtSession(t, qadtServe(t))
	tool, ok := qadtListed(t, cs)["add_actor"]
	if !ok {
		t.Fatal("add_actor is not listed")
	}
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if d, ok := x["description"].(string); ok {
				texts = append(texts, d)
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	walk(schema)
	all := strings.Join(texts, ". ")
	qadtSays(t, "add_actor's schema", all, "derived", "computed")
	qadtSays(t, "add_actor's schema", all, "derived", "never set on a sheet")
}

// VTT-1206
func TestQADTGetRulesetSaysADerivedValueIsComputedFromItsParts(t *testing.T) {
	cs := qadtSession(t, qadtServe(t))
	tool, ok := qadtListed(t, cs)["get_ruleset"]
	if !ok {
		t.Fatal("get_ruleset is not listed")
	}
	d := tool.Description
	qadtSays(t, "get_ruleset", d, "derived", "computed from its parts")
	qadtSays(t, "get_ruleset", d, "derived", "never set on a sheet")
}
