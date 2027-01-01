package rules_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const qaCVFormatWant = `this loader reads format_version "7", which declares every property under ` +
	`"properties", a "category" among their types, writes every ability as a ` +
	`"targeting" and a "procedure" of steps, keeps its charts under "charts", ` +
	`has each chart state its "visibility", and has each place of items state "others_may_choose" ` +
	`(docs/adr/012-the-rules-contract.md)`

const qaCVUnset = `must be set, "seen" or "dm": a chart states who reads its rows`

const qaCVChartFile = "ledger.json"

var qaCVRows = []string{
	`{ "up_to": 12,   "word": "low",  "over": "0" }`,
	`{"up_to":40,"over":"$load - 12","word":"mid"}`,
	`{ "word": "high", "over": "$load - 40" }`,
}

func qaCVManifest(version string) string {
	return `{
  "id": "qa-cv",
  "name": "QA CV",
  "format_version": ` + version + `,
  "version": "1",
  "properties": [
    { "key": "heft", "type": "number", "name": "Heft", "description": "The fixture's heft." }
  ]
}`
}

// The visibility argument is the whole member, comma included, or nothing.
func qaCVChart(visibility string) string {
	return `{
  "id": "ledger",
  "name": "Ledger",
  "description": "The fixture's ledger: what a load comes to.",
  ` + visibility + `
  "keys": [ { "name": "load", "number": true } ],
  "answer": { "word": true, "numbers": ["over"] },
  "rows": [
    ` + strings.Join(qaCVRows, ",\n    ") + `
  ]
}`
}

func qaCVWrite(t *testing.T, version, chart string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qa-cv")
	if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	files := map[string]string{
		"ruleset.json": qaCVManifest(version),
		"guide.md":     "# QA CV\n",
	}
	if chart != "" {
		files[filepath.Join("charts", qaCVChartFile)] = chart
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func qaCVLoadChart(t *testing.T, visibility string) *rules.Chart {
	t.Helper()
	rs, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(visibility)))
	if err != nil {
		t.Fatalf("Load with %s: %v", visibility, err)
	}
	c := rs.Charts["ledger"]
	if c == nil {
		t.Fatalf("Load with %s: no chart ledger among %d", visibility, len(rs.Charts))
	}
	return c
}

// VTT-1432
func TestQACVAChartHoldsTheVisibilityItStates(t *testing.T) {
	if rules.ChartSeen != "seen" || rules.ChartDM != "dm" {
		t.Fatalf("ChartSeen, ChartDM = %q, %q; want seen, dm", rules.ChartSeen, rules.ChartDM)
	}
	for _, word := range []string{"seen", "dm"} {
		c := qaCVLoadChart(t, `"visibility": "`+word+`",`)
		if c.Visibility != word {
			t.Errorf("chart written %q: Visibility = %q", word, c.Visibility)
		}
	}
}

// VTT-1432
func TestQACVAChartWithNoVisibilityIsRefused(t *testing.T) {
	cases := map[string]struct{ member, want string }{
		"absent":       {``, qaCVUnset},
		"null":         {`"visibility": null,`, qaCVUnset},
		"another word": {`"visibility": "owner",`, `must be "seen" or "dm", got "owner"`},
		"players":      {`"visibility": "players",`, `must be "seen" or "dm", got "players"`},
		"title case":   {`"visibility": "Seen",`, `must be "seen" or "dm", got "Seen"`},
		"upper case":   {`"visibility": "DM",`, `must be "seen" or "dm", got "DM"`},
		"padded":       {`"visibility": " dm",`, `must be "seen" or "dm", got " dm"`},
		"empty":        {`"visibility": "",`, `must be "seen" or "dm", got ""`},
		"quoted":       {`"visibility": "se\"en",`, `must be "seen" or "dm", got "se\"en"`},
	}
	for name, tc := range cases {
		rs, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(tc.member)))
		if err == nil {
			t.Errorf("%s: loaded, Visibility %q; want a refusal", name, rs.Charts["ledger"].Visibility)
			continue
		}
		msg := err.Error()
		for _, part := range []string{qaCVChartFile, "visibility", tc.want} {
			if !strings.Contains(msg, part) {
				t.Errorf("%s: refusal lacks %q: %s", name, part, msg)
			}
		}
		if tc.want != qaCVUnset && strings.Contains(msg, "must be set") {
			t.Errorf("%s: refusal of a word says it is unset: %s", name, msg)
		}
	}
}

// VTT-1432
func TestQACVAVisibilityOfAnotherTypeIsRefused(t *testing.T) {
	cases := map[string]string{
		"number": `"visibility": 1,`,
		"zero":   `"visibility": 0,`,
		"list":   `"visibility": ["seen"],`,
		"true":   `"visibility": true,`,
		"false":  `"visibility": false,`,
		"object": `"visibility": { "seen": true },`,
	}
	for name, member := range cases {
		rs, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(member)))
		if err == nil {
			t.Errorf("%s: loaded, Visibility %q; want a refusal", name, rs.Charts["ledger"].Visibility)
			continue
		}
		if !strings.Contains(err.Error(), qaCVChartFile) {
			t.Errorf("%s: refusal does not name %s: %v", name, qaCVChartFile, err)
		}
	}
}

// VTT-1437
func TestQACVALookupAnswersTheSameWhoeverReadsTheChart(t *testing.T) {
	seen := qaCVLoadChart(t, `"visibility": "seen",`)
	dm := qaCVLoadChart(t, `"visibility": "dm",`)
	want := map[int]rules.Answer{
		3:      {Word: "low", Numbers: []int{0}},
		12:     {Word: "low", Numbers: []int{0}},
		13:     {Word: "mid", Numbers: []int{1}},
		40:     {Word: "mid", Numbers: []int{28}},
		41:     {Word: "high", Numbers: []int{1}},
		700040: {Word: "high", Numbers: []int{700000}},
	}
	for n, w := range want {
		given := []rules.KeyValue{{Number: n}}
		a, errA := seen.Lookup(given)
		b, errB := dm.Lookup(given)
		if errA != nil || errB != nil {
			t.Errorf("Lookup(%d): errors %v, %v", n, errA, errB)
			continue
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("Lookup(%d): seen %+v, dm %+v", n, a, b)
		}
		if a.Word != w.Word || !slices.Equal(a.Numbers, w.Numbers) {
			t.Errorf("Lookup(%d) = %+v, want %+v", n, a, w)
		}
	}
}

// VTT-1433
func TestQACVRowsWrittenAreTheRowsAsTheFileWritesThem(t *testing.T) {
	for _, word := range []string{"seen", "dm"} {
		c := qaCVLoadChart(t, `"visibility": "`+word+`",`)
		if len(c.RowsWritten) != len(qaCVRows) {
			t.Fatalf("%s: RowsWritten holds %d rows, the file writes %d", word, len(c.RowsWritten), len(qaCVRows))
		}
		for i, raw := range c.RowsWritten {
			var got, want any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("%s: RowsWritten[%d] is no JSON: %v", word, i, err)
			}
			if err := json.Unmarshal([]byte(qaCVRows[i]), &want); err != nil {
				t.Fatalf("fixture row %d: %v", i, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: RowsWritten[%d] = %s, the file writes %s", word, i, raw, qaCVRows[i])
			}
			if !bytes.Equal(bytes.TrimSpace(raw), []byte(qaCVRows[i])) {
				t.Errorf("%s: RowsWritten[%d] = %q, not verbatim %q", word, i, raw, qaCVRows[i])
			}
		}
	}
}

// VTT-1507
func TestQACVFormatFiveIsRefusedInTheWordsOfSeven(t *testing.T) {
	for _, chart := range []string{"", qaCVChart(`"visibility": "seen",`)} {
		_, err := rules.Load(qaCVWrite(t, `"5"`, chart))
		if err == nil {
			t.Fatalf("format 5 loaded, want a refusal")
		}
		msg := err.Error()
		for _, part := range []string{qaCVFormatWant, "ruleset.json", "format_version", `"5"`} {
			if !strings.Contains(msg, part) {
				t.Errorf("refusal of format 5 lacks %q: %s", part, msg)
			}
		}
	}
}

// VTT-1507
func TestQACVFormatSevenLoads(t *testing.T) {
	for _, chart := range []string{"", qaCVChart(`"visibility": "dm",`)} {
		rs, err := rules.Load(qaCVWrite(t, `"7"`, chart))
		if err != nil {
			t.Fatalf("format 7: %v", err)
		}
		if rs.FormatVersion != "7" {
			t.Errorf("FormatVersion = %q, want 7", rs.FormatVersion)
		}
	}
}

// VTT-1507
func TestQACVEveryOtherFormatIsRefused(t *testing.T) {
	worded := []string{`"8"`, `"6"`, `"07"`, `"7.0"`, `" 7"`, `"4"`, `"1"`, `""`, `"seven"`}
	for _, version := range worded {
		_, err := rules.Load(qaCVWrite(t, version, ""))
		if err == nil {
			t.Errorf("format_version %s loaded, want a refusal", version)
			continue
		}
		for _, part := range []string{qaCVFormatWant, "ruleset.json"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("format_version %s: refusal lacks %q: %v", version, part, err)
			}
		}
	}
	for _, version := range []string{`7`, `5`, `null`, `["7"]`, `true`} {
		_, err := rules.Load(qaCVWrite(t, version, ""))
		if err == nil {
			t.Errorf("format_version %s loaded, want a refusal", version)
			continue
		}
		if !strings.Contains(err.Error(), "ruleset.json") {
			t.Errorf("format_version %s: refusal does not name ruleset.json: %v", version, err)
		}
	}
}

// VTT-1436
func TestQACVAVisibilityWrittenTwiceIsRefused(t *testing.T) {
	cases := map[string]string{
		"seen then dm": `"visibility": "seen", "visibility": "dm",`,
		"dm then seen": `"visibility": "dm", "visibility": "seen",`,
		"twice alike":  `"visibility": "seen", "visibility": "seen",`,
	}
	for name, member := range cases {
		rs, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(member)))
		if err == nil {
			t.Errorf("%s: loaded, Visibility %q; want a refusal", name, rs.Charts["ledger"].Visibility)
			continue
		}
		if !strings.Contains(err.Error(), qaCVChartFile) {
			t.Errorf("%s: refusal does not name %s: %v", name, qaCVChartFile, err)
		}
		const want = `field "visibility": is written twice: a chart holds a field once`
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: refusal %q does not say %q", name, err, want)
		}
	}
}

// VTT-1436
func TestQACVAFieldSpelledOtherwiseIsRefused(t *testing.T) {
	const holds = `is not a field of a chart, which holds "id", "name", ` +
		`"description", "visibility", "keys", "answer" and "rows"`
	cases := map[string]string{
		"Visibility": `"visibility": "dm", "Visibility": "seen",`,
		"VISIBILITY": `"VISIBILITY": "seen",`,
		"Name":       `"visibility": "dm", "Name": "Other",`,
	}
	for field, member := range cases {
		for _, after := range []string{"", " }"} {
			_, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(member)+after))
			want := `field "` + field + `": ` + holds
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s, then %q: got %v, want %q", field, after, err, want)
			}
		}
		_, err := rules.Load(qaCVWrite(t, `"7"`, qaCVChart(member)))
		want := `field "` + field + `": ` + holds
		if err == nil || !strings.Contains(err.Error(), qaCVChartFile) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want a refusal of %s saying %q", field, err, qaCVChartFile, want)
		}
	}
}
