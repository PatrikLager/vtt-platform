package main

import (
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// moves answers references in tavern-brawl's moves to each of abilities, each
// under "r-" and its ability's id.
func moves(abilities ...string) map[string]*vttv1.Reference {
	refs := map[string]*vttv1.Reference{}
	for _, id := range abilities {
		refs["r-"+id] = &vttv1.Reference{EntryId: id, Place: "moves"}
	}
	return refs
}

func stamina() map[string]*vttv1.Resource {
	return map[string]*vttv1.Resource{"stamina": {Current: 2, Max: 2}}
}

func servedRefused(t *testing.T, dir string) string {
	t.Helper()
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", fitRulesetDir, "")
	if err == nil {
		if closeErr := closeFn(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("the campaign was served")
	}
	return err.Error()
}

// VTT-1118
func TestACampaignWhoseActorsHoldByReferenceAbilitiesBreakingTheSpendRuleIsNotServed(t *testing.T) {
	msg := servedRefused(t, writeFitCampaign(t,
		&vttv1.Actor{ActorId: "swinger", References: moves("fists", "chair-swing")},
		&vttv1.Actor{ActorId: "fit", References: moves("chair-swing"), Resources: stamina()},
		&vttv1.Actor{ActorId: "hoarder", References: moves("fists"), Resources: stamina()},
		&vttv1.Actor{ActorId: "lister", AbilityIds: []string{"chair-swing"}, Resources: stamina()},
	))
	if !strings.Contains(msg, `actor "lister": resources: holds resource "stamina", which no ability the sheet holds spends`) {
		t.Errorf("error = %q, want lister's orphan: an ability named only in ability_ids spends nothing", msg)
	}
	hoarder := strings.Index(msg, `actor "hoarder": resources: holds resource "stamina", which no ability the sheet holds spends`)
	swinger := strings.Index(msg, `actor "swinger": references: reference "r-chair-swing" names ability "chair-swing", `+
		`which spends resource "stamina" the sheet does not hold`)
	if hoarder < 0 || swinger < 0 || hoarder > swinger {
		t.Fatalf("error = %q, want hoarder's orphan, then swinger's ability without its resource", msg)
	}
	if strings.Contains(msg, `"fit"`) {
		t.Errorf("error = %q, names the fitting actor", msg)
	}
}

// VTT-1118 VTT-1044
func TestACampaignActorsSpendRuleIsReadAfterItsReferences(t *testing.T) {
	mistyped := moves("fists")
	mistyped["r-chair-swing"] = &vttv1.Reference{EntryId: "chair-swim", Place: "moves"}
	twice := moves("fists")
	twice["r-again"] = &vttv1.Reference{EntryId: "fists", Place: "moves"}
	msg := servedRefused(t, writeFitCampaign(t,
		&vttv1.Actor{ActorId: "mistyped", References: mistyped, Resources: stamina()},
		&vttv1.Actor{ActorId: "twice", References: twice, Resources: stamina()},
	))
	for _, want := range []string{
		`actor "mistyped": references: reference "r-chair-swing" names ability "chair-swim", which the ruleset does not hold`,
		`actor "twice": references: reference "r-fists" names ability "fists", which reference "r-again" holds in place "moves" already, ` +
			`and that place holds an ability once`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to say %q", msg, want)
		}
	}
	if strings.Contains(msg, ": resources: ") {
		t.Errorf("error = %q, names the spend rule's fault before a reference's", msg)
	}
}

// VTT-1118
func TestACampaignWhoseActorsHoldByReferenceALimitedAbilityBesideItsResourceIsServed(t *testing.T) {
	dir := writeFitCampaign(t, &vttv1.Actor{ActorId: "fit", References: moves("fists", "chair-swing"), Resources: stamina()})
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", fitRulesetDir, "")
	if err != nil {
		t.Fatalf("a campaign whose actor holds chair-swing beside stamina was refused: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
}
