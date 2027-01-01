package mcp_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// VTT-621
func TestGetRulesetReturnsTheRulesetRouteVerbatim(t *testing.T) {
	const answer = `{"id":"qa","name":"QA","abilities":[],"conditions":[],"resources":["pool_a"],` +
		`"properties":[{"key":"pool_a","type":"resource","name":"Pool A","description":"What a stance spends."}],` +
		`"forms":[{"key":"kit","name":"Kit","description":"A carried thing.","properties":[]}],` +
		`"catalogue":[{"id":"rope","name":"Rope","description":"A coil.","form":"kit","values":{}}]}`
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	var (
		mu               sync.Mutex
		gotPath, gotAuth string
	)
	fs.api = func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(answer))
	}

	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()

	got, err := callTool(t, cs, "get_ruleset")
	if err != nil {
		t.Fatalf("get_ruleset: %v", err)
	}
	mu.Lock()
	path, auth := gotPath, gotAuth
	mu.Unlock()
	if path != "/api/ruleset" {
		t.Fatalf("the tool asked for %q, want /api/ruleset", path)
	}
	if auth != "Bearer test-token" {
		t.Fatalf("Authorization was %q, want the server's token", auth)
	}
	if got != answer {
		t.Fatalf("the tool returned\n %s\nwant the route's answer verbatim\n %s", got, answer)
	}
}

// VTT-1109
func TestGetRulesetSaysWhichAbilitiesEachRoleReads(t *testing.T) {
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Name != "get_ruleset" {
			continue
		}
		for _, want := range []string{"every ability for the DM and the agent",
			"for a player only the abilities the sheets of the actors they control hold by reference"} {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("get_ruleset's description = %q, want it to say %q", tool.Description, want)
			}
		}
		if strings.Contains(tool.Description, "as every participant can") {
			t.Errorf("get_ruleset's description still says it reads %q", "as every participant can")
		}
		return
	}
	t.Fatal("no get_ruleset tool is served")
}

// VTT-833
func TestGetRulesetSaysItAnswersTheDeclaredSheet(t *testing.T) {
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Name != "get_ruleset" {
			continue
		}
		for _, want := range []string{"`sheet`", "its pages in order", "named sections",
			"`values`", "`conditions`", "`abilities`", "`sheet` is [] when the ruleset declares none"} {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("get_ruleset's description = %q, want it to say %q", tool.Description, want)
			}
		}
		return
	}
	t.Fatal("no get_ruleset tool is served")
}

func getRulesetToolDescription(t *testing.T) string {
	t.Helper()
	fs := newFakeServer(t, func(conn *websocket.Conn, cmd *vttv1.ClientCommand) {})
	cs, cleanup := startSession(t, fs.wsURL())
	defer cleanup()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range list.Tools {
		if tool.Name == "get_ruleset" {
			return tool.Description
		}
	}
	t.Fatal("no get_ruleset tool is served")
	return ""
}

// VTT-853
func TestGetRulesetSaysAnAbilityCarriesTheRulesetsDescriptionOfIt(t *testing.T) {
	description := getRulesetToolDescription(t)
	for _, want := range []string{"`description`", "the ruleset's own words for what the ability does",
		"absent when it gives none"} {
		if !strings.Contains(description, want) {
			t.Errorf("get_ruleset's description = %q, want it to say %q", description, want)
		}
	}
}

// VTT-860
func TestGetRulesetSaysItAnswersTheRulesetsNameForFreeUsage(t *testing.T) {
	description := getRulesetToolDescription(t)
	for _, want := range []string{"`freeUsageName`",
		"the ruleset's name for an ability that spends no resource",
		"absent when the ruleset gives none"} {
		if !strings.Contains(description, want) {
			t.Errorf("get_ruleset's description = %q, want it to say %q", description, want)
		}
	}
}

// VTT-1006
func TestGetRulesetSaysItAnswersEveryRoleTheFormsAndTheCatalogue(t *testing.T) {
	description := getRulesetToolDescription(t)
	var sentence string
	for _, s := range strings.Split(description, ". ") {
		if strings.Contains(s, "`catalogue`") {
			sentence = s
		}
	}
	if sentence == "" {
		t.Fatalf("get_ruleset's description = %q, want a sentence naming `catalogue`", description)
	}
	for _, want := range []string{"to every role", "`forms`", "`catalogue`", "after what it extends",
		"[] when the ruleset declares none"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on the catalogue = %q, want it to say %q", sentence, want)
		}
	}
}

// VTT-1014
func TestGetRulesetSaysAKeyACatalogueFormListsIsRefusedOnASheet(t *testing.T) {
	description := getRulesetToolDescription(t)
	var sentence string
	for _, s := range strings.Split(description, ". ") {
		if strings.Contains(s, "A key a catalogue form lists") {
			sentence = s
		}
	}
	if sentence == "" {
		t.Fatalf("get_ruleset's description = %q, want a sentence naming a key a catalogue form lists", description)
	}
	for _, want := range []string{"refused on a sheet", "add_actor", "`attributes`"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on a key a form lists = %q, want it to say %q", sentence, want)
		}
	}
}

// VTT-1054
func TestGetRulesetSaysItAnswersThePlacesAndWhatASectionOfPlacesShows(t *testing.T) {
	description := getRulesetToolDescription(t)
	var sentence string
	for _, s := range strings.Split(description, ". ") {
		if strings.Contains(s, "as `places`") {
			sentence = s
		}
	}
	if sentence == "" {
		t.Fatalf("get_ruleset's description = %q, want a sentence answering `places`", description)
	}
	for _, want := range []string{"to every role", "in the ruleset's order", "key, name, description",
		"`forms`", "`copies`", "`states`", "`othersMayChoose`", "[] when it names none", "`places` is [] when the ruleset declares none"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on the places = %q, want it to say %q", sentence, want)
		}
	}
	for _, want := range []string{"(`places`", "the places whose references it shows"} {
		if !strings.Contains(description, want) {
			t.Errorf("get_ruleset's description = %q, want it to say of a section %q", description, want)
		}
	}
}

func getRulesetSentence(t *testing.T, description, marker string) string {
	t.Helper()
	for _, s := range strings.Split(description, ". ") {
		if strings.Contains(s, marker) {
			return s
		}
	}
	t.Fatalf("get_ruleset's description = %q, want a sentence saying %q", description, marker)
	return ""
}

// VTT-1101
func TestGetRulesetSaysWhatAnAbilitysItemIsAndThatAUseNamesItsReference(t *testing.T) {
	sentence := getRulesetSentence(t, getRulesetToolDescription(t), "answers `item`")
	for _, want := range []string{"An ability that draws an item", "the `place` on a character's sheet it draws that item from",
		"the `form` the item is of", "no `item` when it draws none", "use_ability's `referenceId`",
		"the reference on the acting actor's sheet that it goes through, whose entry is the item"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on an ability's item = %q, want it to say %q", sentence, want)
		}
	}
}

// VTT-1101
func TestGetRulesetSaysAnAbilitysTargetingRangeMayBeItsItems(t *testing.T) {
	sentence := getRulesetSentence(t, getRulesetToolDescription(t), "answers `rangeFrom`")
	for _, want := range []string{"An ability whose targeting range is its item's",
		"the key of the item's value that is its range", "in place of `range`",
		"any other answers its `range` and no `rangeFrom`"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on an item's range = %q, want it to say %q", sentence, want)
		}
	}
}

// VTT-1101
func TestGetRulesetSaysAPlaceMayHoldAbilities(t *testing.T) {
	sentence := getRulesetSentence(t, getRulesetToolDescription(t), "as `places`")
	for _, want := range []string{"or, in a place that holds abilities, to abilities",
		"`abilities` (true when it holds abilities, false when it holds entries)",
		"[] in a place that holds abilities"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("get_ruleset's sentence on the places = %q, want it to say %q", sentence, want)
		}
	}
}
