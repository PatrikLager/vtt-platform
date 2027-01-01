package adventure_test

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaitZulu = `{"key": "zulu", "name": "Zulu", "description": "A form.", "properties": []}`

func qaitLoad(t *testing.T, refs string) (*adventure.Adventure, error) {
	t.Helper()
	files := map[string]string{}
	for name, body := range qaarRulesetFiles {
		files[name] = body
	}
	if strings.Count(qaarRulesetJSON, qaitZulu) != 1 {
		t.Fatal("the fixture's zulu form moved")
	}
	files["ruleset.json"] = strings.Replace(qaarRulesetJSON, qaitZulu,
		`{"key": "zulu", "name": "Zulu", "description": "A form.",
  "tally": {"name": "Left", "description": "What is left."}}`, 1)
	files["abilities/stay.json"] = `{"id": "stay", "name": "Stay", "usage": "at_will",
  "targeting": {"range": 0, "max_targets": 1},
  "procedure": [{"let": "0", "as": "kilo"}]}`
	dir := filepath.Join(t.TempDir(), "qa-ar-rules")
	qaarWrite(t, dir, files)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("the fixture ruleset does not load: %v", err)
	}
	return adventure.Load(qaarAdventureDir(t, map[string]string{
		"x.json": qaarActor("x", `, "references": {`+refs+`}`)}), rs)
}

func qaitSays(n *int32) string {
	if n == nil {
		return "none"
	}
	return fmt.Sprint(*n)
}

// VTT-1496 VTT-1115
func TestQAITLoadJudgesEachReferencesTally(t *testing.T) {
	const keeps, none = true, false
	zero, most := int32(0), int32(math.MaxInt32)
	for _, form := range []struct {
		ref   string
		keeps bool
	}{
		{`"entry_id": "echo", "place": "mike", "state": "lima"`, keeps},
		{`"entry_id": "echo", "place": "kilo"`, keeps},
		{`"entry_id": "delta", "place": "kilo"`, none},
		{`"entry_id": "stay", "place": "uniform"`, none},
	} {
		for _, c := range []struct {
			tally string
			n     *int32
			bad   bool
		}{
			{"", nil, false}, {`, "tally": null`, nil, false},
			{`, "tally": 0`, &zero, false}, {`, "tally": 2147483647`, &most, false},
			{`, "tally": -1`, nil, true}, {`, "tally": -2147483648`, nil, true},
			{`, "tally": 2147483648`, nil, true}, {`, "tally": 1.5`, nil, true},
			{`, "tally": "3"`, nil, true}, {`, "tally": true`, nil, true}, {`, "tally": {}`, nil, true},
		} {
			t.Run(form.ref+c.tally, func(t *testing.T) {
				adv, err := qaitLoad(t, `"romeo": {`+form.ref+c.tally+`}`)
				if c.bad || (c.n != nil) != form.keeps {
					wants := []string{filepath.Join("actors", "x.json"), "references"}
					if c.tally == "" || strings.HasSuffix(c.tally, "null") ||
						strings.Contains(c.tally, ": -") || !c.bad {
						wants = append(wants, `"romeo"`)
					}
					qaarMustRefuse(t, err, wants...)
					return
				}
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				got := qaarLoadedActor(t, adv, "x").References["romeo"].Tally
				if qaitSays(got) != qaitSays(c.n) {
					t.Errorf("Load holds %s, want %s", qaitSays(got), qaitSays(c.n))
				}
				sent := qaarActorAdded(t, adv, "x").GetReferences()["romeo"].Tally
				if qaitSays(sent) != qaitSays(c.n) {
					t.Errorf("Compile sends %s, want %s", qaitSays(sent), qaitSays(c.n))
				}
			})
		}
	}
}

// VTT-1496 VTT-1042
func TestQAITTwoItemsOfOneFormKeepTheirOwnNumbers(t *testing.T) {
	adv, err := qaitLoad(t, `
  "a": {"entry_id": "echo", "place": "mike", "state": "lima", "tally": 5},
  "b": {"entry_id": "echo", "place": "mike", "state": "lima", "tally": 0},
  "c": {"entry_id": "delta", "place": "kilo"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	five, zero := int32(5), int32(0)
	got := qaarActorAdded(t, adv, "x").GetReferences()
	for id, want := range map[string]*vttv1.Reference{
		"a": {EntryId: "echo", Place: "mike", State: "lima", Tally: &five},
		"b": {EntryId: "echo", Place: "mike", State: "lima", Tally: &zero},
		"c": {EntryId: "delta", Place: "kilo"},
	} {
		if !proto.Equal(got[id], want) {
			t.Errorf("reference %q = %v, want %v", id, got[id], want)
		}
	}
}

// VTT-1496
func TestQAITAnotherFaultOfAReferenceIsAnsweredBeforeItsTally(t *testing.T) {
	for _, ref := range []string{
		`"entry_id": "xray", "place": "kilo"`, `"entry_id": "echo", "place": "quebec"`,
		`"entry_id": "delta", "place": "mike", "state": "lima"`,
		`"entry_id": "echo", "place": "mike"`, `"entry_id": "echo", "place": "kilo", "state": "lima"`,
		`"entry_id": "xray", "place": "uniform"`,
	} {
		answers := map[string]bool{}
		for _, tally := range []string{"", `, "tally": 0`, `, "tally": -1`} {
			_, err := qaitLoad(t, `"romeo": {`+ref+tally+`}`)
			qaarMustRefuse(t, err, `"romeo"`)
			if err != nil {
				_, said, _ := strings.Cut(err.Error(), "x.json")
				answers[said] = true
			}
		}
		if len(answers) != 1 {
			t.Errorf("%s: the answer follows the tally: %v", ref, answers)
		}
	}
}
