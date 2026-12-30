package rules

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// VTT-1349, VTT-1419
func TestARehearsedLookupLeavesTheRecordAsItWas(t *testing.T) {
	r := stepUse(t, nil)
	r.rehearsing = true
	r.rs.Charts = map[string]*Chart{"tango": {ID: "tango", Keys: []ChartKey{{Name: "push", Number: true}},
		Word: true, rows: chartRows{answers: []chartAnswer{{word: "far"}}}}}
	look := func(push string) LookupStep {
		return LookupStep{Chart: "tango", Keys: []LookupKey{{Name: "push", Number: ex(t, push)}}}
	}
	steps := append([]Step{look("1")}, labelled(t, "3", "golf")...)
	steps = append(steps, BranchStep{Branch: "golf", Arms: []Arm{
		{Label: "none", Steps: []Step{look("2"), look("3")}},
		{Label: "some", Steps: []Step{look("4")}},
	}}, look("5"))
	done := performed(t, r, steps...)
	var want []*vttv1.AbilityUsed_Lookup
	for _, push := range []int32{1, 4, 5} {
		want = append(want, &vttv1.AbilityUsed_Lookup{Chart: "tango", Word: "far",
			Keys: []*vttv1.AbilityUsed_Lookup_Key{{Name: "push", Number: push}}})
	}
	if len(done.lookups) != len(want) {
		t.Fatalf("the use recorded %d lookups %v, want the %d it made", len(done.lookups), done.lookups, len(want))
	}
	for i := range want {
		if !proto.Equal(done.lookups[i], want[i]) {
			t.Errorf("lookups[%d] = %v, want %v", i, done.lookups[i], want[i])
		}
	}
}
