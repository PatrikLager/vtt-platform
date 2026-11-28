package gateway_test

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func (f *gwFixture) abilitiesRead(t *testing.T, token string) []string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, f.srv.URL+"/api/ruleset", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/ruleset: status %d, %v, body %s", resp.StatusCode, err, body)
	}
	var got struct {
		Abilities []struct {
			ID string `json:"id"`
		} `json:"abilities"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("/api/ruleset: %v (%s)", err, body)
	}
	ids := make([]string, len(got.Abilities))
	for i, a := range got.Abilities {
		ids[i] = a.ID
	}
	return ids
}

// Keep a1 holding no zulu or yankee entry, naming hotel in ability_ids and in a
// place of entries, and b1 holding hotel: the player must read golf and india
// for their references alone.
// VTT-1105
func TestAPlayerReadsTheAbilitiesTheirSheetsHoldByReferenceWhetherOrNotTheirItemIsThere(t *testing.T) {
	f := byRefTable(t, map[string]*vttv1.Reference{
		"r-golf": byRefAbility("golf"), "r-india": byRefAbility("india"),
		"r-misplaced": {EntryId: "hotel", Place: "mike"},
	}, true,
		&vttv1.AbilityGiven{ActorId: "a1", AbilityId: "hotel"},
		heldAbility("b1", "r-hotel", "hotel"))
	want := []string{"golf", "india"}
	if got := f.abilitiesRead(t, f.playerToken); !slices.Equal(got, want) {
		t.Fatalf("with no item on the sheet the player reads %v, want %v", got, want)
	}

	dm := f.dial(f.dmToken, 0)
	for _, cmd := range []*vttv1.ClientCommand{
		addReferenceCmd("a1", "r-echo", "echo", "mike", ""),
		addReferenceCmd("a1", "r-delta", "delta", "kilo", "lima"),
	} {
		if r := byRefSend(t, dm, cmd); !r.GetOk() {
			t.Fatalf("%v: %+v", cmd.GetAddReference(), r)
		}
	}
	if got := f.abilitiesRead(t, f.playerToken); !slices.Equal(got, want) {
		t.Fatalf("with both items on the sheet the player reads %v, want %v", got, want)
	}
	if r := byRefSend(t, dm, removeReferenceCmd("a1", "r-echo")); !r.GetOk() {
		t.Fatalf("remove_reference r-echo: %+v", r)
	}
	if got := f.abilitiesRead(t, f.playerToken); !slices.Equal(got, want) {
		t.Fatalf("after golf's item is gone the player reads %v, want %v", got, want)
	}

	if r := byRefSend(t, dm, removeReferenceCmd("a1", "r-india")); !r.GetOk() {
		t.Fatalf("remove_reference r-india: %+v", r)
	}
	if got, want := f.abilitiesRead(t, f.playerToken), []string{"golf"}; !slices.Equal(got, want) {
		t.Fatalf("after india's reference is gone the player reads %v, want %v", got, want)
	}
	for _, token := range []string{f.dmToken, f.agentToken} {
		if got, want := f.abilitiesRead(t, token), []string{"golf", "hotel", "india"}; !slices.Equal(got, want) {
			t.Fatalf("the table's runner reads %v, want %v", got, want)
		}
	}
}
