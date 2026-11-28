package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PatrikLager/vtt-platform/internal/mcp"
)

func qaIRDDescription(t *testing.T) string {
	t.Helper()
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(ws.Close)
	tools, err := os.ReadFile(filepath.Join("..", "..", "contract", "gen", "tools", "tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := mcp.New(mcp.Config{
		WSURL:     "ws" + strings.TrimPrefix(ws.URL, "http") + "/ws",
		Token:     "qa-ird-token",
		ToolsJSON: tools,
	})
	if err != nil {
		t.Fatalf("mcp.New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	serverEnd, clientEnd := mcpsdk.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx, serverEnd) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "qa-ird", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientEnd, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
		<-done
	})
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Name == "get_ruleset" {
			return tool.Description
		}
	}
	t.Fatal("no get_ruleset tool is listed")
	return ""
}

var qaIRDSentenceEnd = regexp.MustCompile(`\.\s+`)

func qaIRDSentences(desc string) []string {
	return qaIRDSentenceEnd.Split(strings.ToLower(desc), -1)
}

func qaIRDSays(desc string, match func(string) bool) bool {
	for _, s := range qaIRDSentences(desc) {
		if match(s) {
			return true
		}
	}
	return false
}

func qaIRDItemIsAPlaceAndAForm(s string) bool {
	return strings.Contains(s, "item") && strings.Contains(s, "place") &&
		strings.Contains(s, "form")
}

func qaIRDRangeMayBeTheItems(s string) bool {
	return strings.Contains(s, "item") && strings.Contains(s, "range")
}

var qaIRDHoldsAbilities = regexp.MustCompile(`\bhold(s|ing)?\s+abilit`)

func qaIRDAPlaceMayHoldAbilities(s string) bool {
	return strings.Contains(s, "place") && qaIRDHoldsAbilities.MatchString(s)
}

// VTT-1101.
func TestQAIRDGetRulesetSaysAnAbilitysItemIsAPlaceAndAForm(t *testing.T) {
	desc := qaIRDDescription(t)
	if !qaIRDSays(desc, qaIRDItemIsAPlaceAndAForm) {
		t.Fatalf("no sentence names an ability's item by place and form:\n%s", desc)
	}
}

// VTT-1101.
func TestQAIRDGetRulesetSaysAnAbilitysRangeMayBeItsItems(t *testing.T) {
	desc := qaIRDDescription(t)
	if !qaIRDSays(desc, qaIRDRangeMayBeTheItems) {
		t.Fatalf("no sentence says a range may be the item's:\n%s", desc)
	}
}

// VTT-1101.
func TestQAIRDGetRulesetSaysAPlaceMayHoldAbilities(t *testing.T) {
	desc := qaIRDDescription(t)
	if !qaIRDSays(desc, qaIRDAPlaceMayHoldAbilities) {
		t.Fatalf("no sentence says a place may hold abilities:\n%s", desc)
	}
}
