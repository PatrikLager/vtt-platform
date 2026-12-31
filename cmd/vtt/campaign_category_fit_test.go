package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func categoryRulesetDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	manifest := `{"id":"words","name":"Words","format_version":"6","version":"1","properties":[
	{"key":"golf","type":"category","ordered":true,"name":"Golf","description":"A category.","values":[
		{"key":"charlie","name":"Charlie"},{"key":"alfa","name":"Alfa"},{"key":"bravo","name":"Bravo"}]},
	{"key":"quebec","type":"number","per":"golf","name":"Quebec","description":"A number per value of golf."},
	{"key":"sierra","type":"number","name":"Sierra","description":"A plain number."}]}`
	for name, body := range map[string]string{"ruleset.json": manifest, "guide.md": "# Words\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func wholeQuebec() map[string]*vttv1.PerValue {
	return map[string]*vttv1.PerValue{"quebec": {Numbers: map[string]int32{"charlie": 1, "alfa": 2, "bravo": 3}}}
}

// VTT-1406, VTT-1412
func TestACampaignWhoseActorHoldsAWordThatIsNoValueIsNotServed(t *testing.T) {
	dir := writeFitCampaign(t,
		&vttv1.Actor{ActorId: "zed", Categories: map[string]string{"golf": "alfa"},
			PerValue: map[string]*vttv1.PerValue{"quebec": {Numbers: map[string]int32{"charlie": 1, "alfa": 2}}}},
		&vttv1.Actor{ActorId: "fit", Categories: map[string]string{"golf": "bravo"}, PerValue: wholeQuebec()},
		&vttv1.Actor{ActorId: "abe", Categories: map[string]string{"golf": "lima"}},
		&vttv1.Actor{ActorId: "moe", Attributes: map[string]int32{"nope": 1}, Categories: map[string]string{"golf": "lima"}},
		&vttv1.Actor{ActorId: "ned", Categories: map[string]string{"golf": "lima"},
			References: map[string]*vttv1.Reference{"r1": {EntryId: "nope", Place: "nope"}}},
	)
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", categoryRulesetDir(t), "")
	if err == nil {
		if closeErr := closeFn(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("a campaign whose actor holds a word that is no value was served")
	}
	msg := err.Error()
	at := -1
	for _, want := range []string{
		`actor "abe": categories: gives category property "golf" the value "lima", which is none of its values`,
		`actor "moe": attributes: references undeclared property "nope"`,
		`actor "ned": categories: gives category property "golf" the value "lima", which is none of its values`,
		`actor "zed": per_value: gives property "quebec" no number for value "bravo" of category "golf"`,
	} {
		next := strings.Index(msg, want)
		if next <= at {
			t.Fatalf("error = %q, want %q in its place", msg, want)
		}
		at = next
	}
	if strings.Contains(msg, `"fit"`) {
		t.Errorf("error = %q, names the fitting actor", msg)
	}
}

// VTT-1406, VTT-1412
func TestACampaignWhoseActorsHoldValuesOfTheirCategoriesIsServed(t *testing.T) {
	dir := writeFitCampaign(t, &vttv1.Actor{ActorId: "fit", Attributes: map[string]int32{"sierra": 2},
		Categories: map[string]string{"golf": "bravo"}, PerValue: wholeQuebec()})
	_, closeFn, err := composeServer(dir, "127.0.0.1:0", categoryRulesetDir(t), "")
	if err != nil {
		t.Fatalf("a campaign whose sheets fit was refused: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
}
