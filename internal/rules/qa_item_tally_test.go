package rules_test

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaitForm = `{"key": "zulu", "name": "Zulu", "description": "Keeps one."TALLY}`

const qaitTally = `, "tally": {"name": "Left", "description": "What is left."}`

const qaitPlace = `{"key": "mike", "name": "Mike", "description": "Holds copies.",
 "forms": ["zulu", "yankee"], "copies": true, "states": ["lima"]MORE}`

const qaitManifest = `{
 "id": "qa-it", "name": "QA IT", "format_version": "7", "version": "1",
 "properties": [
  {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number."}
 ],
 "forms": [FORM,
  {"key": "yankee", "name": "Yankee", "description": "Keeps none."}
 ],
 "places": [PLACE,
  {"key": "kilo", "name": "Kilo", "description": "Holds each once.",
   "forms": ["zulu", "yankee"], "others_may_choose": true},
  {"key": "papa", "name": "Papa", "description": "Holds the yankee form.",
   "forms": ["yankee"], "others_may_choose": false},
  {"key": "november", "name": "November", "description": "Holds abilities.",
   "abilities": true, "copies": true}
 ]
}`

func qaitManifestWith(form, place string) string {
	return strings.NewReplacer("FORM", form, "PLACE", place).Replace(qaitManifest)
}

func qaitFormWith(tally string) string { return strings.Replace(qaitForm, "TALLY", tally, 1) }

func qaitPlaceWith(more string) string { return strings.Replace(qaitPlace, "MORE", more, 1) }

func qaitGood() string {
	return qaitManifestWith(qaitFormWith(qaitTally), qaitPlaceWith(`, "others_may_choose": false`))
}

func qaitLoad(t *testing.T, manifest string, entries bool) (*rules.Ruleset, error) {
	t.Helper()
	dir := t.TempDir()
	qaRF2Write(t, dir+"/ruleset.json", manifest)
	qaRF2Write(t, dir+"/guide.md", "# QA IT\n")
	if entries {
		for _, sub := range []string{"catalogue", "abilities"} {
			qaRF2CopyDir(t, t.TempDir(), dir+"/"+sub)
		}
		for id, form := range map[string]string{"echo": "zulu", "golf": "zulu", "delta": "yankee"} {
			qaRF2Write(t, dir+"/catalogue/"+id+".json", `{"id": "`+id+
				`", "name": "N", "description": "An entry.", "form": "`+form+`"}`)
		}
		qaRF2Write(t, dir+"/abilities/stay.json", `{"id": "stay", "name": "Stay",
 "usage": "at_will", "targeting": {"range": 0, "max_targets": 1},
 "procedure": [{"let": "0", "as": "kilo"}]}`)
	}
	return rules.Load(dir)
}

func qaitMust(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := qaitLoad(t, qaitGood(), true)
	if err != nil {
		t.Fatalf("the fixture ruleset does not load: %v", err)
	}
	return rs
}

func qaitN(n int32) *int32 { return &n }

func qaitRef(entry, place, state string, tally *int32) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state, Tally: tally}
}

func qaitSays(tally *int32) string {
	if tally == nil {
		return "none"
	}
	return fmt.Sprint(*tally)
}

var qaitTallies = []*int32{nil, qaitN(0), qaitN(1), qaitN(math.MaxInt32),
	qaitN(-1), qaitN(math.MinInt32)}

// VTT-1496
func TestQAITATallyIsStatedExactlyWhereTheFormKeepsOne(t *testing.T) {
	rs := qaitMust(t)
	cases := []struct {
		entry, place, state string
		keeps               bool
	}{
		{"echo", "mike", "lima", true}, {"echo", "kilo", "", true}, {"golf", "kilo", "", true},
		{"delta", "mike", "lima", false}, {"delta", "kilo", "", false}, {"delta", "papa", "", false},
		{"stay", "november", "", false},
	}
	for _, c := range cases {
		for _, n := range qaitTallies {
			t.Run(c.entry+" in "+c.place+" with "+qaitSays(n), func(t *testing.T) {
				want := n == nil
				if c.keeps {
					want = n != nil && *n >= 0
				}
				r := qaitRef(c.entry, c.place, c.state, n)
				one := rs.ReferenceFault("romeo", r)
				whole := rs.SheetReferenceFault(map[string]*vttv1.Reference{"romeo": r})
				if want {
					if one != nil || whole != nil {
						t.Errorf("refused: %+v, %+v", one, whole)
					}
					return
				}
				qaRF2Want(t, one, "romeo", nil, nil)
				qaRF2Want(t, whole, "romeo", nil, nil)
				if one.Key != "romeo" || *one != *whole {
					t.Errorf("faults differ or name another key: %+v, %+v", *one, *whole)
				}
			})
		}
	}
}

// VTT-1496
func TestQAITEveryOtherFaultOfAReferenceIsAnsweredBeforeItsTally(t *testing.T) {
	rs := qaitMust(t)
	for name, r := range map[string][3]string{
		"entry":              {"xray", "mike", "lima"},
		"place":              {"echo", "quebec", ""},
		"place of no tally":  {"delta", "quebec", ""},
		"form":               {"echo", "papa", ""},
		"state missing":      {"echo", "mike", ""},
		"state unknown":      {"delta", "mike", "oscar"},
		"state where none":   {"echo", "kilo", "lima"},
		"entry for ability":  {"echo", "november", ""},
		"unknown ability":    {"xray", "november", ""},
		"ability for entry":  {"stay", "kilo", ""},
		"state of abilities": {"stay", "november", "lima"},
	} {
		t.Run(name, func(t *testing.T) {
			reasons := map[string]bool{}
			for _, n := range qaitTallies {
				f := rs.ReferenceFault("romeo", qaitRef(r[0], r[1], r[2], n))
				qaRF2Want(t, f, "romeo", nil, nil)
				reasons[f.Reason] = true
			}
			if len(reasons) != 1 {
				t.Errorf("the answer follows the tally: %v", reasons)
			}
		})
	}
}

// VTT-1496 VTT-1038
func TestQAITTheTallyIsReadPerReferenceAndBeforeCopies(t *testing.T) {
	rs := qaitMust(t)
	for name, c := range map[string]struct {
		refs map[string]*vttv1.Reference
		want string
	}{
		"each item of a form its own": {map[string]*vttv1.Reference{
			"a": qaitRef("echo", "mike", "lima", qaitN(3)),
			"b": qaitRef("echo", "mike", "lima", qaitN(0)),
			"c": qaitRef("golf", "mike", "lima", qaitN(3)),
		}, ""},
		"the second lacks its own": {map[string]*vttv1.Reference{
			"a": qaitRef("echo", "mike", "lima", qaitN(3)),
			"b": qaitRef("echo", "mike", "lima", nil),
		}, "b"},
		"byte order of ids": {map[string]*vttv1.Reference{
			"alpha": qaitRef("echo", "mike", "lima", nil),
			"Zed":   qaitRef("delta", "kilo", "", qaitN(0)),
		}, "Zed"},
		"copies apart in tally alone": {map[string]*vttv1.Reference{
			"a": qaitRef("echo", "kilo", "", qaitN(1)),
			"b": qaitRef("echo", "kilo", "", qaitN(2)),
		}, "b"},
		"a late tally before an early copy": {map[string]*vttv1.Reference{
			"a": qaitRef("echo", "kilo", "", qaitN(1)),
			"b": qaitRef("echo", "kilo", "", qaitN(2)),
			"c": qaitRef("golf", "kilo", "", nil),
		}, "c"},
	} {
		t.Run(name, func(t *testing.T) {
			for range 20 {
				f := rs.SheetReferenceFault(c.refs)
				if c.want == "" {
					if f != nil {
						t.Fatalf("refused: %+v", *f)
					}
					continue
				}
				qaRF2Want(t, f, c.want, nil, nil)
				if t.Failed() {
					return
				}
			}
		})
	}
}

// VTT-1527 VTT-1528
func TestQAITLoadKeepsATallyAndWhoMayChooseAsWritten(t *testing.T) {
	rs := qaitMust(t)
	if f := rs.Forms[0]; f.Tally == nil ||
		*f.Tally != (rules.FormTally{Name: "Left", Description: "What is left."}) {
		t.Errorf("form %s: tally %+v", f.Key, f.Tally)
	}
	if f := rs.Forms[1]; f.Tally != nil {
		t.Errorf("form %s holds a tally it does not write: %+v", f.Key, *f.Tally)
	}
	want := map[string]bool{"mike": false, "kilo": true, "papa": false, "november": false}
	for _, p := range rs.Places {
		if p.OthersMayChoose != want[p.Key] {
			t.Errorf("place %s: others may choose = %v", p.Key, p.OthersMayChoose)
		}
	}
}

func qaitSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := rules.Schemas.ReadFile("schema/ruleset.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	delete(s, "$schema")
	delete(s, "$id")
	return s
}

// VTT-1504 VTT-1527
func TestQAITTheSchemaAndLoadAgree(t *testing.T) {
	schema := qaitSchema(t)
	tally := func(v string) string {
		return qaitManifestWith(qaitFormWith(v), qaitPlaceWith(`, "others_may_choose": false`))
	}
	place := func(v string) string { return qaitManifestWith(qaitFormWith(qaitTally), qaitPlaceWith(v)) }
	abilities := func(v string) string {
		return strings.Replace(qaitGood(), `"abilities": true`, `"abilities": true`+v, 1)
	}
	tf, pf := `"tally`, "others_may_choose"
	cases := []struct {
		name, body, field string
		want              bool
	}{
		{"tally", tally(qaitTally), "", true},
		{"no tally", tally(``), "", true},
		{"tally empty object", tally(`, "tally": {}`), tf, false},
		{"tally a string", tally(`, "tally": "Left"`), tf, false},
		{"tally a list", tally(`, "tally": [{"name": "L", "description": "D"}]`), tf, false},
		{"tally a bool", tally(`, "tally": true`), tf, false},
		{"tally a number", tally(`, "tally": 0`), tf, false},
		{"tally no name", tally(`, "tally": {"description": "D"}`), tf, false},
		{"tally no description", tally(`, "tally": {"name": "L"}`), tf, false},
		{"tally name empty", tally(`, "tally": {"name": "", "description": "D"}`), tf, false},
		{"tally description empty", tally(`, "tally": {"name": "L", "description": ""}`), tf, false},
		{"tally name null", tally(`, "tally": {"name": null, "description": "D"}`), tf, false},
		{"tally description null", tally(`, "tally": {"name": "L", "description": null}`), tf, false},
		{"tally name a number", tally(`, "tally": {"name": 1, "description": "D"}`), tf, false},
		{"tally name a space", tally(`, "tally": {"name": " ", "description": "D"}`), "", true},
		{"tally unknown key", tally(`, "tally": {"name": "L", "description": "D", "most": 3}`), tf, false},
		{"tally key", tally(`, "tally": {"name": "L", "description": "D", "key": "l"}`), tf, false},
		{"others true", place(`, "others_may_choose": true`), "", true},
		{"others false", place(`, "others_may_choose": false`), "", true},
		{"others beside abilities false",
			place(`, "abilities": false, "others_may_choose": true`), "", true},
		{"others left out beside abilities false", place(`, "abilities": false`), pf, false},
		{"others left out", place(``), pf, false},
		{"others null", place(`, "others_may_choose": null`), pf, false},
		{"others a string", place(`, "others_may_choose": "true"`), pf, false},
		{"others a number", place(`, "others_may_choose": 1`), pf, false},
		{"others an object", place(`, "others_may_choose": {}`), pf, false},
		{"others in camel case", place(`, "othersMayChoose": true`), "", false},
		{"abilities with others true", abilities(`, "others_may_choose": true`), pf, false},
		{"abilities with others false", abilities(`, "others_may_choose": false`), pf, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(c.body), &doc); err != nil {
				t.Fatalf("the case is not JSON: %v", err)
			}
			if got := qaapValid(t, schema, doc); got != c.want {
				t.Errorf("the schema admits it: %v, want %v", got, c.want)
			}
			_, err := qaitLoad(t, c.body, false)
			if got := err == nil; got != c.want {
				t.Errorf("Load admits it: %v (%v), want %v", got, err, c.want)
			}
			if c.field == "" || err == nil {
				return
			}
			for _, w := range []string{"ruleset.json", strings.Trim(c.field, `"`)} {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("refusal %q does not name %q", err, w)
				}
			}
		})
	}
}

// VTT-1507
func TestQAITTheFormatIsReadBeforeEveryOtherFault(t *testing.T) {
	bodies := map[string]string{
		"sound":              qaitGood(),
		"no who may choose":  qaitManifestWith(qaitFormWith(qaitTally), qaitPlaceWith("")),
		"tally a string":     qaitManifestWith(qaitFormWith(`, "tally": "Left"`), qaitPlaceWith("")),
		"unknown field":      strings.Replace(qaitGood(), `"version": "1",`, `"version": "1", "zz": 1,`, 1),
		"name a number":      strings.Replace(qaitGood(), `"name": "QA IT"`, `"name": 4`, 1),
		"no id":              strings.Replace(qaitGood(), `"id": "qa-it",`, "", 1),
		"places an object":   `{"places": {}, "format_version": "7"}`,
		"unknown field only": `{"zz": [], "format_version": "7"}`,
	}
	for name, body := range bodies {
		for _, v := range []string{`"6"`, `"8"`, `7`, `null`, `["7"]`} {
			t.Run(name+" "+v, func(t *testing.T) {
				bad := strings.Replace(body, `"format_version": "7"`, `"format_version": `+v, 1)
				_, err := qaitLoad(t, bad, false)
				if err == nil {
					t.Fatal("loaded")
				}
				for _, w := range []string{"ruleset.json", "format_version", v, `"7"`, "others_may_choose"} {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("refusal %q does not hold %q", err, w)
					}
				}
			})
		}
	}
}
