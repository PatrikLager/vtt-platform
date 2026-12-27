package gateway_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// shotRecord is what the world log holds of user's shot on target: the roll
// with its die's size and the knack it read, and the guard it was compared
// with.
func shotRecord(t *testing.T, logged *vttv1.AbilityUsed, target string) {
	t.Helper()
	rolls, compared := logged.GetRolls(), logged.GetCompared()
	if len(rolls) != 1 || len(compared) != 1 {
		t.Fatalf("the log holds %d rolls and %d compared, want one of each: %v",
			len(rolls), len(compared), logged)
	}
	knack := &vttv1.AbilityUsed_Operand{
		Scope: vttv1.AbilityUsed_Operand_SCOPE_CASTER,
		Kind:  vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "knack", Value: qaasKnack}
	guard := &vttv1.AbilityUsed_Operand{
		Scope: vttv1.AbilityUsed_Operand_SCOPE_TARGET,
		Kind:  vttv1.AbilityUsed_Operand_KIND_NUMBER, Key: "guard", Value: qaasGuard}
	r := rolls[0]
	if r.GetTargetId() != target || len(r.GetSides()) != 1 || r.GetSides()[0] != 20 ||
		len(r.GetOperands()) != 1 || !proto.Equal(r.GetOperands()[0], knack) {
		t.Errorf("the log's roll = %v, want one d20 for %s reading %v", r, target, knack)
	}
	want := &vttv1.AbilityUsed_Roll{Expression: "@target.guard", Total: qaasGuard,
		TargetId: target, Operands: []*vttv1.AbilityUsed_Operand{guard}}
	if !proto.Equal(compared[0], want) {
		t.Errorf("the log's compared = %v, want %v", compared[0], want)
	}
}

// VTT-1237 VTT-1239 VTT-1240 VTT-1242
func TestTheDMAndTheAgentAreSentAUsesWholeRecord(t *testing.T) {
	for _, who := range []string{"dm", "agent"} {
		for _, cmd := range []*vttv1.ClientCommand{
			qaasUse("pc-ash", "shot", "npc-near"),
			qaasUse("npc-pet", "shot", "pc-ash"),
		} {
			r := qaasIssue(t, nil, who, "", cmd)
			logged := qaasResolved(t, r, cmd)
			shotRecord(t, logged, cmd.GetUseAbility().GetTargetIds()[0])
			if sent := r.conn.waitAbilityUsed(); !proto.Equal(sent, logged) {
				t.Errorf("%s is sent %v, want the log's %v", who, sent, logged)
			}
		}
	}
}

// VTT-1246 VTT-1247
func TestAPlayerIsSentAPartyMembersUseWithoutWhatItWasComparedWith(t *testing.T) {
	cmd := qaasUse("pc-ash", "shot", "npc-near")
	r := qaasIssue(t, nil, "pat", "", cmd)
	logged := qaasResolved(t, r, cmd)
	shotRecord(t, logged, "npc-near")
	want := proto.Clone(logged).(*vttv1.AbilityUsed)
	want.Compared = nil
	if sent := r.conn.waitAbilityUsed(); !proto.Equal(sent, want) {
		t.Errorf("the player is sent %v, want the log's without compared: %v", sent, want)
	}
}

// VTT-1246 VTT-1247 VTT-1251
func TestACharactersLogHoldsACreaturesUseWithoutItsValues(t *testing.T) {
	cmd := qaasUse("npc-pet", "shot", "pc-ash")
	r := qaasIssue(t, nil, "dm", "", cmd)
	logged := qaasResolved(t, r, cmd)
	shotRecord(t, logged, "pc-ash")
	want := proto.Clone(logged).(*vttv1.AbilityUsed)
	want.Compared, want.Rolls[0].Operands, want.Rolls[0].Sides = nil, nil, nil
	held := qaasDial(t, r.tbl, "pat").waitAbilityUsed()
	if !proto.Equal(held, want) {
		t.Errorf("pat's catch-up holds %v, want the log's with no compared, operand or size: %v",
			held, want)
	}
}
