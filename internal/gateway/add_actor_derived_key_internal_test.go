package gateway

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

func derivedKeyRuleset() *rules.Ruleset {
	rs := itemValueRuleset()
	rs.Properties = append(rs.Properties,
		rules.Property{Key: "tango", Type: rules.PropertyResource},
		rules.Property{Key: "uniform", Type: rules.PropertyDerived})
	return rs
}

// VTT-1201
func TestAddActorRefusesASheetHoldingADerivedKey(t *testing.T) {
	pool := &vttv1.Resource{Current: 1, Max: 2}
	cases := []struct {
		name       string
		attributes map[string]int32
		resources  map[string]*vttv1.Resource
		want       string
	}{
		{"under attributes", map[string]int32{"sierra": 1, "uniform": 2}, map[string]*vttv1.Resource{"tango": pool},
			`gateway: add_actor: actor "fit": attributes: holds derived property "uniform", which is computed and never set on a sheet`},
		{"under resources", map[string]int32{"sierra": 1}, map[string]*vttv1.Resource{"tango": pool, "uniform": pool},
			`gateway: add_actor: actor "fit": resources: holds derived property "uniform", which is computed and never set on a sheet`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, camp, dm := fitServer(t, derivedKeyRuleset())
			before := logHead(t, camp)
			r := s.handleCommand(dm, fitAddActor("fit", c.attributes, c.resources), nil)
			if r.GetOk() {
				t.Fatal("add_actor accepted an actor holding a derived key")
			}
			if r.GetError() != c.want {
				t.Errorf("error = %q, want %q", r.GetError(), c.want)
			}
			if after := logHead(t, camp); after != before {
				t.Errorf("the refused add_actor moved the log from %d to %d", before, after)
			}
		})
	}
}

// VTT-1201
func TestAddActorAcceptsASheetHoldingNoDerivedKey(t *testing.T) {
	s, camp, dm := fitServer(t, derivedKeyRuleset())
	r := s.handleCommand(dm, fitAddActor("fit", map[string]int32{"sierra": 1},
		map[string]*vttv1.Resource{"tango": {Current: 1, Max: 2}}), nil)
	if !r.GetOk() {
		t.Fatalf("add_actor refused a sheet holding no derived key: %s", r.GetError())
	}
	if _, added := camp.State().Actors["fit"]; !added {
		t.Error("the accepted actor was not appended")
	}
}
