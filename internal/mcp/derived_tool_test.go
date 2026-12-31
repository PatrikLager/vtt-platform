package mcp_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// derivedCall calls get_derived_values with args against a route answering
// answer, and reports the tool's result and each request the route was sent.
func derivedCall(t *testing.T, answer string, args map[string]any) (*mcpsdk.CallToolResult, []string) {
	t.Helper()
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	var (
		mu   sync.Mutex
		seen []string
	)
	fs.api = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path+" actor="+r.URL.Query().Get("actor")+" "+r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(answer))
	}
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: "get_derived_values", Arguments: args})
	if err != nil {
		t.Fatalf("get_derived_values: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	return res, append([]string{}, seen...)
}

func textOf(t *testing.T, res *mcpsdk.CallToolResult) string {
	t.Helper()
	text, ok := res.Content[0].(*mcpsdk.TextContent)
	if !ok {
		t.Fatalf("want text content, got %T", res.Content[0])
	}
	return text.Text
}

// Keep the answer spaced and keyed as no encoder writes it: a tool that
// decodes and writes it again must show.
// VTT-1193
func TestGetDerivedValuesReturnsTheRoutesAnswer(t *testing.T) {
	const answer = `{"derived": [ {"why":"the sheet holds no \"alfa\"", "missing":"alfa", "key":"uniform"},` +
		` {"parts":[{"value":3,"name":"Base"}], "total":3, "key":"victor"} ], "actor":"a b&c=1"}`
	res, seen := derivedCall(t, answer, map[string]any{"actorId": "a b&c=1"})
	if res.IsError {
		t.Fatalf("the tool answered an error: %s", textOf(t, res))
	}
	if len(seen) != 1 || seen[0] != "/api/derived actor=a b&c=1 Bearer test-token" {
		t.Fatalf("the route was asked %q, want /api/derived once, for the actor named, with the server's token", seen)
	}
	if got := textOf(t, res); got != answer {
		t.Fatalf("the tool returned\n %s\nwant the route's answer verbatim\n %s", got, answer)
	}
}

func TestGetDerivedValuesRefusesAnUnknownArgument(t *testing.T) {
	res, seen := derivedCall(t, `{}`, map[string]any{"actorId": "a1", "bogusKey": 1})
	if !res.IsError {
		t.Fatalf("want a tool error for an unknown argument, got %+v", res)
	}
	const want = `mcp: get_derived_values: invalid arguments: unknown argument "bogusKey"`
	if got := textOf(t, res); got != want {
		t.Errorf("the refusal is %q, want %q", got, want)
	}
	if len(seen) != 0 {
		t.Errorf("the refused call still asked the route: %q", seen)
	}
}

func listedTool(t *testing.T, name string) *mcpsdk.Tool {
	t.Helper()
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no %s tool is served", name)
	return nil
}

func requireSays(t *testing.T, what, text string, sentences ...string) {
	t.Helper()
	for _, want := range sentences {
		if !strings.Contains(text, want) {
			t.Errorf("%s = %q, want it to say %q", what, text, want)
		}
	}
}

func TestGetDerivedValuesSaysWhatItReturnsAndThatAValueWithNoTotalIsAbsent(t *testing.T) {
	tool := listedTool(t, "get_derived_values")
	requireSays(t, "get_derived_values's description", tool.Description,
		"every derived property the table's ruleset declares, in the ruleset's order, as `derived`",
		"each with its `key` and either its `total` and its `parts`, each part's `name` and `value` in the "+
			"ruleset's order, which add up to the total, or what keeps it from being computed",
		"A value with no `total` is absent, never zero: it carries no `total` and no `parts`, and says why in `why`",
		"with `missing`, the key the actor's sheet lacks, and `noMaximum` true when the sheet holds that "+
			"resource with no maximum, or with `fault`, the part that could not be evaluated and why",
		"A derived value is computed from the sheet at each read and is never set on a sheet",
		"The DM and the agent read any actor, anyone else only an actor they control",
		"an actor you may not read is answered as one that does not exist, as an error",
		"`derived` is [] when the ruleset declares no derived property or none is loaded",
		"Takes `actorId`, the actor's id",
	)
	schema, _ := tool.InputSchema.(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	if _, offered := props["actorId"]; !offered || len(props) != 1 || len(required) != 1 || required[0] != "actorId" {
		t.Errorf("get_derived_values's schema = %v, want actorId alone, required", schema)
	}
}

// VTT-1206
func TestGetRulesetSaysADerivedValueIsComputedFromItsPartsAndNeverSetOnASheet(t *testing.T) {
	requireSays(t, "get_ruleset's description", listedTool(t, "get_ruleset").Description,
		"its type, number, resource, derived or category",
		"A derived property also answers `parts`, each a `name` and the `expression` it adds, in the ruleset's order",
		"A derived property's value is computed from its parts and is never set on a sheet: "+
			"add_actor refuses an actor holding one. Read",
		"Read a character's totals with get_derived_values",
	)
}

// VTT-1438
func TestGetRulesetSaysWhoReadsAChartsRows(t *testing.T) {
	requireSays(t, "get_ruleset's description", listedTool(t, "get_ruleset").Description,
		"each chart's id, its name, what it is for and its `visibility`, `seen` or `dm`",
		"its `keys`, its `answer` and its `rows`, as the chart's file writes them",
		"of every chart for the DM and the agent and of a `seen` chart for a player and a spectator",
		"who are answered a `dm` chart with all three absent",
	)
}

// VTT-1205
func TestTheServedAddActorSchemaSaysADerivedValueIsNeverSetOnASheet(t *testing.T) {
	tool := qaivTools(t)["add_actor"]
	if tool == nil {
		t.Fatal("add_actor is not listed")
	}
	schema, _ := tool.InputSchema.(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	actor, _ := props["actor"].(map[string]any)
	fields, _ := actor["properties"].(map[string]any)
	for _, name := range []string{"attributes", "resources"} {
		field, _ := fields[name].(map[string]any)
		desc, _ := field["description"].(string)
		requireSays(t, "add_actor's "+name, desc,
			"A derived property's value is computed and is never set on a sheet",
			"with a ruleset served, a key it declares as derived refuses the whole command")
	}
}
