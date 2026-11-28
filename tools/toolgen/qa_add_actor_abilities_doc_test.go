package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type qaAbProperty struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type qaAbTool struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties struct {
			Actor struct {
				Properties map[string]qaAbProperty `json:"properties"`
			} `json:"actor"`
		} `json:"properties"`
	} `json:"inputSchema"`
}

func qaAbReferences(t *testing.T, path string) qaAbProperty {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var tools []qaAbTool
	if err := json.Unmarshal(raw, &tools); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	for _, tool := range tools {
		if tool.Name != "add_actor" {
			continue
		}
		p, ok := tool.InputSchema.Properties.Actor.Properties["references"]
		if !ok {
			t.Fatalf("%s: add_actor's actor has no references property", path)
		}
		return p
	}
	t.Fatalf("%s: no add_actor tool", path)
	return qaAbProperty{}
}

// VTT-1119
func TestQAAbAddActorSchemaDocumentsAnAbilityHeldByReference(t *testing.T) {
	for _, path := range []string{"../../contract/gen/tools/tools.json", "../../cmd/vtt/tools.json"} {
		t.Run(path, func(t *testing.T) {
			p := qaAbReferences(t, path)
			if p.Type != "object" {
				t.Fatalf("references is %q, want an object", p.Type)
			}
			d := strings.ToLower(p.Description)
			for _, phrase := range []string{"holds an ability as a reference in a place that holds abilities",
				"an ability the ruleset does not hold", "refuses"} {
				if !strings.Contains(d, phrase) {
					t.Errorf("references description %q does not say %q", p.Description, phrase)
				}
			}
		})
	}
}
