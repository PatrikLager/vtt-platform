package main

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// VTT-778
func TestWithNoRulesetACampaignWhoseActorsBreakTheSpendRuleIsServed(t *testing.T) {
	dir := writeFitCampaign(t,
		&vttv1.Actor{ActorId: "swinger", AbilityIds: []string{"chair-swing"}},
		&vttv1.Actor{ActorId: "hoarder", Resources: map[string]*vttv1.Resource{"stamina": {Current: 1}}},
	)
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", "", "")
	if err != nil {
		t.Fatalf("with no ruleset served, the campaign was refused: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
}
