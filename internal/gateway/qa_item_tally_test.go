package gateway_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaitManifest = `{
  "id": "qa-it", "name": "QA IT", "format_version": "7", "version": "1",
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "Keeps one.",
     "tally": {"name": "Left", "description": "What is left."}},
    {"key": "yankee", "name": "Yankee", "description": "Keeps none."}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Holds copies.",
     "forms": ["zulu", "yankee"], "copies": true, "states": ["lima"],
     "others_may_choose": true},
    {"key": "kilo", "name": "Kilo", "description": "Holds each once.",
     "forms": ["zulu", "yankee"], "others_may_choose": false},
    {"key": "november", "name": "November", "description": "Holds abilities.",
     "abilities": true}
  ]
}`

func qaitRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	files := qarc2RulesetFiles("1")
	files["ruleset.json"] = qaitManifest
	for id, form := range map[string]string{"echo": "zulu", "delta": "yankee"} {
		files["catalogue/"+id+".json"] = `{"id": "` + id +
			`", "name": "N", "description": "An entry.", "form": "` + form + `"}`
	}
	qaitWrite(t, dir, files)
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func qaitN(n int32) *int32 { return &n }

func qaitSays(tally *int32) string {
	if tally == nil {
		return "none"
	}
	return fmt.Sprint(*tally)
}

func qaitRef(entry, place, state string, tally *int32) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state, Tally: tally}
}

func qaitChange(id, place, state string, tally *int32) *vttv1.ClientCommand {
	cmd := qarc2Change("pc", id, place, state)
	cmd.GetChangeReference().Tally = tally
	return cmd
}

func qaitActor(id string, refs map[string]*vttv1.Reference) *vttv1.Actor {
	return &vttv1.Actor{ActorId: id, Name: "Actor " + id, TeamId: seedTeam,
		Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, References: refs}
}

// Keep pc added through the server serving none: ref-odd lacks its tally.
func qaitSetup(t *testing.T) *qarc2Table {
	t.Helper()
	tb := qarc2Open(t)
	tb.serve(t, "rs", qaitRuleset(t))
	dm := tb.dial(t, "none", "dm")
	res := dm.send(t, qarc2AddActor(qaitActor("pc", map[string]*vttv1.Reference{
		"ref-one":  qaitRef("echo", "mike", "lima", qaitN(3)),
		"ref-two":  qaitRef("echo", "mike", "lima", qaitN(7)),
		"ref-none": qaitRef("delta", "mike", "lima", nil),
		"ref-stay": qaitRef("stay", "november", "", nil),
		"ref-odd":  qaitRef("echo", "mike", "lima", nil),
	})))
	if !res.GetOk() {
		t.Fatalf("add_actor: %s", res.GetError())
	}
	return tb
}

var qaitTallies = []*int32{nil, qaitN(0), qaitN(4), qaitN(math.MaxInt32),
	qaitN(-1), qaitN(math.MinInt32)}

type qaitCase struct {
	entry, place, state string
	keeps               bool
}

var qaitCases = []qaitCase{
	{"echo", "mike", "lima", true}, {"echo", "kilo", "", true},
	{"delta", "mike", "lima", false}, {"delta", "kilo", "", false},
	{"stay", "november", "", false},
}

func (c qaitCase) fits(n *int32) bool {
	if c.keeps {
		return n != nil && *n >= 0
	}
	return n == nil
}

// VTT-1496
func TestQAITAddReferenceJudgesTheTally(t *testing.T) {
	tb := qaitSetup(t)
	dm := tb.dial(t, "rs", "dm")
	for _, c := range qaitCases {
		for i, n := range qaitTallies {
			id := fmt.Sprintf("added-%s-%d", c.place, i)
			if c.entry == "delta" {
				id += "-d"
			}
			r := qaitRef(c.entry, c.place, c.state, n)
			actor := "pc"
			if c.place != "mike" && c.fits(n) {
				actor = id
				if res := dm.send(t, qarc2AddActor(qaitActor(id, nil))); !res.GetOk() {
					t.Fatalf("add_actor: %s", res.GetError())
				}
			}
			if !c.fits(n) {
				msg := qarc2Refused(t, tb, dm, qarc2Add(actor, id, r))
				qarc2Contains(t, msg, id, c.entry+" with "+qaitSays(n))
				continue
			}
			env, before := qarc2Accepted(t, tb, dm, "dm", qarc2Add(actor, id, r))
			if !proto.Equal(env.GetReferenceAdded().GetReference(), r) {
				t.Errorf("appended %v, want %v", env, r)
			}
			qarc2SheetIs(t, tb, before, actor, qarc2With(qarc2Refs(before, actor), id, r))
		}
	}
}

// VTT-1496
func TestQAITAddActorJudgesTheTally(t *testing.T) {
	tb := qaitSetup(t)
	agent := tb.dial(t, "rs", "agent")
	for i, c := range qaitCases {
		for j, n := range qaitTallies {
			id := fmt.Sprintf("actor-%d-%d", i, j)
			r := qaitRef(c.entry, c.place, c.state, n)
			a := qaitActor(id, map[string]*vttv1.Reference{
				"fine": qaitRef("echo", "mike", "lima", qaitN(2)), "judged": r})
			if !c.fits(n) {
				msg := qarc2Refused(t, tb, agent, qarc2AddActor(a))
				qarc2Contains(t, msg, "judged", c.entry+" with "+qaitSays(n))
				continue
			}
			if res := agent.send(t, qarc2AddActor(a)); !res.GetOk() {
				t.Errorf("%s in %s with %s refused: %s", c.entry, c.place, qaitSays(n), res.GetError())
				continue
			}
			if got := qarc2Refs(tb.c.State(), id)["judged"]; !proto.Equal(got, r) {
				t.Errorf("the sheet holds %v, want %v", got, r)
			}
		}
	}
}

// VTT-1496
func TestQAITChangeReferenceIsJudgedWhole(t *testing.T) {
	tb := qaitSetup(t)
	dm := tb.dial(t, "rs", "dm")
	for _, c := range []struct {
		id, entry, place, state string
		tally                   *int32
		ok                      bool
	}{
		{"ref-one", "echo", "kilo", "", nil, false},
		{"ref-one", "echo", "mike", "lima", nil, false},
		{"ref-one", "echo", "kilo", "", qaitN(-1), false},
		{"ref-one", "echo", "kilo", "", qaitN(math.MinInt32), false},
		{"ref-one", "echo", "kilo", "", qaitN(3), true},
		{"ref-one", "echo", "kilo", "", qaitN(0), true},
		{"ref-one", "echo", "mike", "lima", qaitN(math.MaxInt32), true},
		{"ref-two", "echo", "mike", "lima", qaitN(6), true},
		{"ref-none", "delta", "kilo", "", qaitN(0), false},
		{"ref-none", "delta", "mike", "lima", qaitN(1), false},
		{"ref-none", "delta", "kilo", "", nil, true},
		{"ref-stay", "stay", "november", "", qaitN(0), false},
		{"ref-stay", "stay", "november", "", nil, true},
		{"ref-odd", "echo", "mike", "lima", nil, false},
		{"ref-odd", "echo", "mike", "lima", qaitN(1), true},
	} {
		cmd := qaitChange(c.id, c.place, c.state, c.tally)
		if !c.ok {
			msg := qarc2Refused(t, tb, dm, cmd)
			qarc2Contains(t, msg, c.id, "a change with "+qaitSays(c.tally))
			continue
		}
		env, before := qarc2Accepted(t, tb, dm, "dm", cmd)
		want := &vttv1.ReferenceChanged{ActorId: "pc", ReferenceId: c.id,
			Place: c.place, State: c.state, Tally: c.tally}
		if !proto.Equal(env.GetReferenceChanged(), want) {
			t.Errorf("appended %v, want %v", env, want)
		}
		r := qaitRef(c.entry, c.place, c.state, c.tally)
		qarc2SheetIs(t, tb, before, "pc", qarc2With(qarc2Refs(before, "pc"), c.id, r))
	}
}

// VTT-1496
func TestQAITACommandAnswersAnotherFaultBeforeTheTally(t *testing.T) {
	tb := qaitSetup(t)
	dm := tb.dial(t, "rs", "dm")
	for _, r := range [][3]string{
		{"xray", "mike", "lima"}, {"echo", "quebec", ""}, {"echo", "mike", ""},
		{"delta", "kilo", "lima"}, {"xray", "november", ""},
	} {
		answers := map[string]bool{}
		for _, n := range qaitTallies {
			ref := qaitRef(r[0], r[1], r[2], n)
			answers[qarc2Refused(t, tb, dm, qarc2Add("pc", "new", ref))] = true
		}
		if len(answers) != 1 {
			t.Errorf("add of %v: the answer follows the tally: %v", r, answers)
		}
	}
	answers := map[string]bool{}
	for _, n := range qaitTallies {
		answers[qarc2Refused(t, tb, dm, qaitChange("ref-one", "kilo", "lima", n))] = true
	}
	if len(answers) != 1 {
		t.Errorf("change: the answer follows the tally: %v", answers)
	}
}

// VTT-1496
func TestQAITWithNoRulesetNoTallyIsJudged(t *testing.T) {
	tb := qaitSetup(t)
	dm := tb.dial(t, "none", "dm")
	for i, n := range qaitTallies {
		for _, entry := range []string{"echo", "delta", "stay"} {
			id := fmt.Sprintf("%s-%d", entry, i)
			r := qaitRef(entry, "mike", "lima", n)
			_, before := qarc2Accepted(t, tb, dm, "dm", qarc2Add("pc", id, r))
			qarc2SheetIs(t, tb, before, "pc", qarc2With(qarc2Refs(before, "pc"), id, r))
		}
		_, before := qarc2Accepted(t, tb, dm, "dm", qaitChange("ref-none", "kilo", "", n))
		r := qaitRef("delta", "kilo", "", n)
		qarc2SheetIs(t, tb, before, "pc", qarc2With(qarc2Refs(before, "pc"), "ref-none", r))
		a := qaitActor(fmt.Sprintf("free-%d", i), map[string]*vttv1.Reference{"r": r})
		if res := dm.send(t, qarc2AddActor(a)); !res.GetOk() {
			t.Errorf("add_actor with %s refused: %s", qaitSays(n), res.GetError())
		}
	}
}

// VTT-1496
func TestQAITACommandsJSONTally(t *testing.T) {
	for raw, want := range map[string]*int32{
		`0`: qaitN(0), `12`: qaitN(12), `null`: nil, `-1`: qaitN(-1),
		`2147483647`: qaitN(math.MaxInt32),
	} {
		cmd, err := gateway.DecodeCommand([]byte(`{"addReference": {"actorId": "pc",
 "referenceId": "r", "reference": {"entryId": "echo", "place": "kilo", "tally": ` + raw + `}}}`))
		if err != nil {
			t.Errorf("tally %s: %v", raw, err)
			continue
		}
		got := cmd.GetAddReference().GetReference().Tally
		if qaitSays(got) != qaitSays(want) {
			t.Errorf("tally %s decodes as %s", raw, qaitSays(got))
		}
	}
	for _, raw := range []string{`1.5`, `2147483648`, `true`, `{}`, `[1]`, `"x"`, `""`} {
		_, err := gateway.DecodeCommand([]byte(`{"changeReference": {"actorId": "pc",
 "referenceId": "r", "place": "kilo", "tally": ` + raw + `}}`))
		if err == nil {
			t.Errorf("tally %s decodes", raw)
		}
	}
}

// VTT-1512
func TestQAITTheRouteServesTalliesAndWhoMayChooseToEveryRole(t *testing.T) {
	tab := qaprServe(t, qaitRuleset(t))
	for _, role := range qaprRoles {
		top := qaprTop(t, tab, role)
		var forms, places []map[string]any
		if err := json.Unmarshal(top["forms"], &forms); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(top["places"], &places); err != nil {
			t.Fatal(err)
		}
		if len(forms) != 2 || len(places) != 3 {
			t.Fatalf("%s reads %d forms and %d places", role, len(forms), len(places))
		}
		want := map[string]any{"name": "Left", "description": "What is left."}
		if !reflect.DeepEqual(forms[0]["tally"], want) {
			t.Errorf("%s reads zulu's tally as %v", role, forms[0]["tally"])
		}
		if v, held := forms[1]["tally"]; held {
			t.Errorf("%s reads a tally on yankee: %v", role, v)
		}
		for i, w := range []any{true, false} {
			if got := places[i]["othersMayChoose"]; got != w {
				t.Errorf("%s reads %v's othersMayChoose as %v, want %v", role, places[i]["key"], got, w)
			}
		}
		for k := range places[2] {
			if strings.EqualFold(strings.ReplaceAll(k, "_", ""), "othersMayChoose") {
				t.Errorf("%s reads %s on the place of abilities", role, k)
			}
		}
	}
}

func qaitWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
