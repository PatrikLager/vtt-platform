package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type qautProperty struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type qautTool struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties map[string]qautProperty `json:"properties"`
		Required   []string                `json:"required"`
	} `json:"inputSchema"`
}

func qautUseAbility(t *testing.T) qautTool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "vtt", "tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tools []qautTool
	if err := json.Unmarshal(b, &tools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "use_ability" {
			return tool
		}
	}
	t.Fatal("cmd/vtt/tools.json holds no use_ability")
	return qautTool{}
}

// VTT-1092
func TestQAUTUseAbilityDocumentsReferenceId(t *testing.T) {
	p, ok := qautUseAbility(t).InputSchema.Properties["referenceId"]
	if !ok {
		t.Fatal("use_ability's input schema has no referenceId")
	}
	if p.Type != "string" || strings.TrimSpace(p.Description) == "" {
		t.Fatalf("referenceId = %+v, want a documented string", p)
	}
}

// VTT-1092
func TestQAUTUseAbilityDoesNotRequireReferenceId(t *testing.T) {
	req := qautUseAbility(t).InputSchema.Required
	if slices.Contains(req, "referenceId") {
		t.Fatalf("required = %v, want no referenceId", req)
	}
	for _, f := range []string{"actorId", "abilityId", "targetIds"} {
		if !slices.Contains(req, f) {
			t.Fatalf("required = %v lost %s", req, f)
		}
	}
}
