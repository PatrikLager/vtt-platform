package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PatrikLager/vtt-platform/internal/mcp"
)

// Warning: this stands in for the gateway's socket so the server can dial; call
// no tool through it.
func qaurdSocket(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

func qaurdListed(t *testing.T) map[string]*mcpsdk.Tool {
	t.Helper()
	raw, err := os.ReadFile("../../cmd/vtt/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := mcp.New(mcp.Config{WSURL: qaurdSocket(t), Token: "qa-urd", ToolsJSON: raw})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	serverSide, clientSide := mcpsdk.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, serverSide) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "qa-urd", Version: "0"}, nil)
	cs, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = cs.Close()
	cancel()
	<-done
	out := map[string]*mcpsdk.Tool{}
	for _, tool := range res.Tools {
		out[tool.Name] = tool
	}
	return out
}

func qaurdSentences(text string) []string {
	var out []string
	for _, s := range strings.Split(text, ". ") {
		out = append(out, strings.ToLower(s))
	}
	return out
}

func qaurdSays(t *testing.T, tool, text string, all ...string) {
	t.Helper()
	for _, s := range qaurdSentences(text) {
		holds := true
		for _, word := range all {
			if !strings.Contains(s, strings.ToLower(word)) {
				holds = false
			}
		}
		if holds {
			return
		}
	}
	t.Errorf("no sentence of %s's description holds all of %q:\n%s", tool, all, text)
}

func qaurdSaysOneOf(t *testing.T, tool, text string, alternatives ...string) {
	t.Helper()
	for _, a := range alternatives {
		if strings.Contains(strings.ToLower(text), strings.ToLower(a)) {
			return
		}
	}
	t.Errorf("%s's description says none of %q:\n%s", tool, alternatives, text)
}

// VTT-1109.
func TestQAURDGetRulesetSaysAPlayerReadsWhatTheirSheetsHoldByReference(t *testing.T) {
	tool, ok := qaurdListed(t)["get_ruleset"]
	if !ok {
		t.Fatal("get_ruleset is not listed")
	}
	d := tool.Description
	qaurdSays(t, "get_ruleset", d, "DM", "agent", "every ability")
	qaurdSays(t, "get_ruleset", d, "player", "control", "by reference")
	if strings.Contains(d, "named by the sheets") {
		t.Errorf("get_ruleset still says a player reads what the sheets name:\n%s", d)
	}
}

// VTT-1108.
func TestQAURDUseAbilitySaysTheSheetHoldsAnAbilityByReference(t *testing.T) {
	tool, ok := qaurdListed(t)["use_ability"]
	if !ok {
		t.Fatal("use_ability is not listed")
	}
	d := tool.Description
	qaurdSays(t, "use_ability", d, "not hold by reference", "refused", "role")
	qaurdSays(t, "use_ability", d, "item", "referenceId", "through")
	qaurdSaysOneOf(t, "use_ability", d, "naming no reference", "names no reference")
	qaurdSaysOneOf(t, "use_ability", d, "the sheet does not hold")
	qaurdSaysOneOf(t, "use_ability", d, "another place", "other place")
	qaurdSaysOneOf(t, "use_ability", d, "another form", "other form")
	qaurdSaysOneOf(t, "use_ability", d, "draws none", "names none", "names no item")
}

// SPEC-007: use_ability's referenceId.
func TestQAURDUseAbilityTakesAReferenceIdItDoesNotRequire(t *testing.T) {
	tool, ok := qaurdListed(t)["use_ability"]
	if !ok {
		t.Fatal("use_ability is not listed")
	}
	schema, _ := tool.InputSchema.(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	ref, _ := props["referenceId"].(map[string]any)
	if doc, _ := ref["description"].(string); doc == "" {
		t.Errorf("use_ability's referenceId carries no description: %v", props["referenceId"])
	}
	var required []string
	list, _ := schema["required"].([]any)
	for _, r := range list {
		s, _ := r.(string)
		required = append(required, s)
	}
	for _, want := range []string{"actorId", "abilityId", "targetIds"} {
		if !slices.Contains(required, want) {
			t.Errorf("use_ability does not require %s: %v", want, required)
		}
	}
	if slices.Contains(required, "referenceId") {
		t.Errorf("use_ability requires referenceId: %v", required)
	}
}
