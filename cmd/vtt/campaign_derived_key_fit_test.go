package main

import (
	"os"
	"path/filepath"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func derivedKeyRulesetDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	manifest := `{"id":"derived-keys","name":"Derived Keys","format_version":"3","version":"1","properties":[
	{"key":"sierra","type":"number","name":"Sierra","description":"A number."},
	{"key":"tango","type":"resource","name":"Tango","description":"A resource."},
	{"key":"uniform","type":"derived","name":"Uniform","description":"A computed value.",
	 "parts":[{"name":"Sierra","expression":"@sierra"}]}]}`
	for name, body := range map[string]string{"ruleset.json": manifest, "guide.md": "# Derived Keys\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// VTT-1203
func TestACampaignHoldingADerivedKeyIsNotServed(t *testing.T) {
	pool := &vttv1.Resource{Current: 1, Max: 2}
	dir := writeFitCampaign(t,
		&vttv1.Actor{ActorId: "zed", Attributes: map[string]int32{"sierra": 1},
			Resources: map[string]*vttv1.Resource{"tango": pool, "uniform": pool}},
		&vttv1.Actor{ActorId: "fit", Attributes: map[string]int32{"sierra": 2},
			Resources: map[string]*vttv1.Resource{"tango": pool}},
		&vttv1.Actor{ActorId: "abe", Attributes: map[string]int32{"sierra": 1, "uniform": 3}},
	)
	ruleset := derivedKeyRulesetDir(t)
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", ruleset, "")
	if err == nil {
		if closeErr := closeFn(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("a campaign whose actors hold a derived key was served")
	}
	want := `vtt serve: ruleset ` + ruleset + `: the campaign's actors do not fit it: ` +
		`actor "abe": attributes: holds derived property "uniform", which is computed and never set on a sheet; ` +
		`actor "zed": resources: holds derived property "uniform", which is computed and never set on a sheet`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

// VTT-1203
func TestACampaignHoldingNoDerivedKeyIsServed(t *testing.T) {
	dir := writeFitCampaign(t, &vttv1.Actor{ActorId: "fit", Attributes: map[string]int32{"sierra": 2},
		Resources: map[string]*vttv1.Resource{"tango": {Current: 1, Max: 2}}})
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", derivedKeyRulesetDir(t), "")
	if err != nil {
		t.Fatalf("a campaign whose sheets hold no derived key was refused: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
}
