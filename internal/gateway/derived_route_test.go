package gateway_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Keep victor declared before uniform, which it reads, and each list of parts
// out of name order: a sort or an evaluation order must show as a wrong answer.
const derivedReadManifest = `{
  "id": "derived-read", "name": "Derived Read", "format_version": "7", "version": "1",
  "properties": [
    {"key": "alfa", "type": "number", "name": "Alfa", "description": "A number no form lists."},
    {"key": "bravo", "type": "number", "name": "Bravo", "description": "What whiskey divides by."},
    {"key": "quebec", "type": "number", "name": "Quebec", "description": "A number zulu lists."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "A resource.",
     "default_max_expr": "2", "thresholds": []},
    {"key": "victor", "type": "derived", "name": "Victor", "description": "Reads uniform.",
     "parts": [{"name": "Twice", "expression": "@uniform * 2"}]},
    {"key": "uniform", "type": "derived", "name": "Uniform", "description": "Reads the sheet.",
     "parts": [{"name": "Base", "expression": "@alfa"}, {"name": "Reserve", "expression": "^tango"},
       {"name": "Carried", "expression": "sum(mike,  quebec)"}]},
    {"key": "whiskey", "type": "derived", "name": "Whiskey", "description": "Divides.",
     "parts": [{"name": "Share", "expression": "@alfa / @bravo"}]}
  ],
  "forms": [{"key": "zulu", "name": "Zulu", "description": "A form.", "properties": ["quebec"]}],
  "places": [{"key": "mike", "name": "Mike", "description": "Holds copies of zulu.",
    "forms": ["zulu"], "copies": true, "others_may_choose": false}]
}`

func derivedReadRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"ruleset.json": derivedReadManifest,
		"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
  "values": {"quebec": 2}}`,
		"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot", "description": "A zulu holding no quebec.",
  "form": "zulu"}`,
		"guide.md": "guide",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func inMike(entry string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: "mike"}
}

// derivedActor is an actor of kind holding alfa and bravo, tango at 1 of ceiling,
// and refs.
func derivedActor(id string, kind vttv1.ActorKind, alfa, bravo, ceiling int32, refs map[string]*vttv1.Reference) *vttv1.ActorAdded {
	return &vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: id, Name: id, Kind: kind,
		Attributes: map[string]int32{"alfa": alfa, "bravo": bravo},
		Resources:  map[string]*vttv1.Resource{"tango": {Current: 1, Max: ceiling}}, References: refs}}
}

// derivedTable serves derivedReadRuleset over a creature b1, c1, which another
// participant controls, and d1, the player's, each holding the same sheet.
func derivedTable(t *testing.T, extra ...proto.Message) *gwFixture {
	t.Helper()
	f := newGWFixtureServing(t, derivedReadRuleset(t))
	_, otherID := f.invite(t, "Kai", identity.RoleSpectator)
	party, creature := vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER, vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	refs := func() map[string]*vttv1.Reference {
		return map[string]*vttv1.Reference{"r1": inMike("echo"), "r2": inMike("foxtrot"), "r3": inMike("echo")}
	}
	appendEvents(t, f.campaign, append([]proto.Message{
		derivedActor("b1", creature, 3, 0, 9, refs()),
		derivedActor("c1", party, 3, 0, 9, refs()),
		&vttv1.ActorControlGranted{ActorId: "c1", ParticipantId: otherID, Kind: party},
		derivedActor("d1", party, 3, 0, 9, refs()),
		&vttv1.ActorControlGranted{ActorId: "d1", ParticipantId: f.playerID, Kind: party},
	}, extra...)...)
	return f
}

type derivedAnswer struct {
	status int
	body   string
	kind   string
}

func (f *gwFixture) derived(t *testing.T, token, query string) derivedAnswer {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, f.srv.URL+"/api/derived"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return derivedAnswer{resp.StatusCode, string(body), resp.Header.Get("Content-Type")}
}

const (
	wholeSheet = `{"key":"victor","total":32,"parts":[{"name":"Twice","value":32}]},` +
		`{"key":"uniform","total":16,"parts":[{"name":"Base","value":3},{"name":"Reserve","value":9},` +
		`{"name":"Carried","value":4}]},` +
		`{"key":"whiskey","why":"part \"Share\" of \"whiskey\": rules: expr: division by zero",` +
		`"fault":"part \"Share\" of \"whiskey\": rules: expr: division by zero"}`
	noSuchActor = "gateway: no such actor\n"
)

func derivedBody(actor, values string) string {
	return `{"actor":"` + actor + `","derived":[` + values + `]}` + "\n"
}

// VTT-1190
func TestTheRulesetRouteAnswersADerivedPropertysParts(t *testing.T) {
	f := derivedTable(t)
	var manifest struct {
		Properties []map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal([]byte(derivedReadManifest), &manifest); err != nil {
		t.Fatal(err)
	}
	type part struct{ Name, Expression string }
	want := map[string][]part{}
	for _, p := range manifest.Properties {
		if raw, declared := p["parts"]; declared {
			var key string
			var parts []part
			if json.Unmarshal(p["key"], &key) != nil || json.Unmarshal(raw, &parts) != nil {
				t.Fatalf("fixture: property %s", p["key"])
			}
			want[key] = parts
		}
	}
	if len(want["uniform"]) != 3 || want["uniform"][2].Expression != "sum(mike,  quebec)" {
		t.Fatalf("fixture: uniform's parts are %+v", want["uniform"])
	}
	plain := map[string]string{
		"alfa":   `{"key":"alfa","type":"number","name":"Alfa","description":"A number no form lists."}`,
		"tango":  `{"key":"tango","type":"resource","name":"Tango","description":"A resource."}`,
		"quebec": `{"key":"quebec","type":"number","name":"Quebec","description":"A number zulu lists."}`,
	}
	for _, who := range []string{f.dmToken, f.agentToken, f.playerToken, f.spectatorToken} {
		req, err := http.NewRequest(http.MethodGet, f.srv.URL+"/api/ruleset", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+who)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Properties []json.RawMessage `json:"properties"`
		}
		err = json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("/api/ruleset: status %d, %v", resp.StatusCode, err)
		}
		seen := 0
		for _, raw := range got.Properties {
			var p struct {
				Key   string
				Type  string
				Parts []part
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			if p.Type != rules.PropertyDerived {
				if as, held := plain[p.Key]; held && string(raw) != as {
					t.Errorf("%s is answered as %s, want it as before, %s", p.Key, raw, as)
				}
				continue
			}
			seen++
			if !slices.Equal(p.Parts, want[p.Key]) {
				t.Errorf("%s's parts = %+v, want the manifest's, in its order, %+v", p.Key, p.Parts, want[p.Key])
			}
		}
		if seen != len(want) {
			t.Errorf("the route answered %d derived properties, want %d", seen, len(want))
		}
	}
}

// VTT-1191
func TestTheDerivedRouteAnswersTotalsPartsAndWhatIsMissing(t *testing.T) {
	creature := vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	f := derivedTable(t,
		&vttv1.ActorAdded{Actor: &vttv1.Actor{ActorId: "e1", Name: "e1", Kind: creature,
			Attributes: map[string]int32{"bravo": 1}}},
		derivedActor("g1", creature, 4, 2, 0, nil),
		derivedActor("h1", creature, -9, 1, 9, nil))
	cases := []struct{ name, actor, want string }{
		{"a total, its parts and a fault", "b1", wholeSheet},
		{"a missing key, carried by what reads it", "e1",
			`{"key":"victor","why":"the sheet holds no \"alfa\"","missing":"alfa"},` +
				`{"key":"uniform","why":"the sheet holds no \"alfa\"","missing":"alfa"},` +
				`{"key":"whiskey","why":"the sheet holds no \"alfa\"","missing":"alfa"}`},
		{"a resource with no maximum", "g1",
			`{"key":"victor","why":"the sheet's resource \"tango\" has no maximum","missing":"tango","noMaximum":true},` +
				`{"key":"uniform","why":"the sheet's resource \"tango\" has no maximum","missing":"tango","noMaximum":true},` +
				`{"key":"whiskey","total":2,"parts":[{"name":"Share","value":2}]}`},
		{"a total of zero", "h1",
			`{"key":"victor","total":0,"parts":[{"name":"Twice","value":0}]},` +
				`{"key":"uniform","total":0,"parts":[{"name":"Base","value":-9},{"name":"Reserve","value":9},` +
				`{"name":"Carried","value":0}]},` +
				`{"key":"whiskey","total":-9,"parts":[{"name":"Share","value":-9}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := f.derived(t, f.dmToken, "?actor="+c.actor)
			if got.status != http.StatusOK || got.kind != "application/json" {
				t.Fatalf("status %d, content type %q: %s", got.status, got.kind, got.body)
			}
			if want := derivedBody(c.actor, c.want); got.body != want {
				t.Fatalf("the route answered\n %s\nwant\n %s", got.body, want)
			}
			var decoded struct {
				Derived []map[string]json.RawMessage `json:"derived"`
			}
			if err := json.Unmarshal([]byte(got.body), &decoded); err != nil {
				t.Fatal(err)
			}
			for _, v := range decoded.Derived {
				_, total := v["total"]
				_, parts := v["parts"]
				_, why := v["why"]
				if total == why || parts == why {
					t.Errorf("%s carries total %v, parts %v and why %v: want a total with its parts, or why alone",
						v["key"], total, parts, why)
				}
			}
		})
	}
}

// VTT-1192
func TestTheDerivedRouteAnswersAPlayerOnlyAboutAnActorTheyControl(t *testing.T) {
	f := derivedTable(t)
	unknown := f.derived(t, f.playerToken, "?actor=nobody")
	if unknown.status != http.StatusNotFound || unknown.body != noSuchActor {
		t.Fatalf("an unknown actor is answered %+v, want 404 and %q", unknown, noSuchActor)
	}
	for _, actor := range []string{"b1", "c1"} {
		if got := f.derived(t, f.playerToken, "?actor="+actor); got != unknown {
			t.Errorf("the player is answered %+v about %s, want exactly the unknown actor's %+v", got, actor, unknown)
		}
	}
	if got := f.derived(t, f.playerToken, "?actor=d1"); got.status != http.StatusOK || got.body != derivedBody("d1", wholeSheet) {
		t.Errorf("the player is answered %+v about d1, which they control", got)
	}
	for _, token := range []string{f.spectatorToken, f.otherPlayerToken} {
		for _, actor := range []string{"b1", "c1", "d1"} {
			if got := f.derived(t, token, "?actor="+actor); got != unknown {
				t.Errorf("one who controls none of them is answered %+v about %s, want %+v", got, actor, unknown)
			}
		}
	}
	for role, token := range map[string]string{"DM": f.dmToken, "agent": f.agentToken} {
		for _, actor := range []string{"b1", "c1", "d1"} {
			if got := f.derived(t, token, "?actor="+actor); got.status != http.StatusOK || got.body != derivedBody(actor, wholeSheet) {
				t.Errorf("the %s is answered %+v about %s", role, got, actor)
			}
		}
		if got := f.derived(t, token, "?actor=nobody"); got != unknown {
			t.Errorf("the %s is answered %+v about an unknown actor, want %+v", role, got, unknown)
		}
	}
}

// VTT-1191
func TestTheDerivedRouteFollowsAReferenceAddedAndRemoved(t *testing.T) {
	f := derivedTable(t)
	uniform := func() int {
		t.Helper()
		got := f.derived(t, f.playerToken, "?actor=d1")
		var decoded struct {
			Derived []struct {
				Key   string
				Total *int
			}
		}
		if err := json.Unmarshal([]byte(got.body), &decoded); err != nil || got.status != http.StatusOK {
			t.Fatalf("status %d, %v: %s", got.status, err, got.body)
		}
		for _, v := range decoded.Derived {
			if v.Key == "uniform" && v.Total != nil {
				return *v.Total
			}
		}
		t.Fatalf("no total for uniform in %s", got.body)
		return 0
	}
	if got := uniform(); got != 16 {
		t.Fatalf("before the reference uniform is %d, want 16", got)
	}
	dm := f.dial(f.dmToken, 0)
	if r := byRefSend(t, dm, addReferenceCmd("d1", "r4", "echo", "mike", "")); !r.GetOk() {
		t.Fatalf("add_reference: %+v", r)
	}
	if got := uniform(); got != 18 {
		t.Errorf("after the reference is added uniform is %d, want 18", got)
	}
	for _, id := range []string{"r4", "r1"} {
		if r := byRefSend(t, dm, removeReferenceCmd("d1", id)); !r.GetOk() {
			t.Fatalf("remove_reference %s: %+v", id, r)
		}
	}
	if got := uniform(); got != 14 {
		t.Errorf("after two references are removed uniform is %d, want 14", got)
	}
}

func TestTheDerivedRouteAnswersNoActorNamedAsAnUnknownOne(t *testing.T) {
	f := derivedTable(t)
	unknown := f.derived(t, f.dmToken, "?actor=nobody")
	for _, token := range []string{f.dmToken, f.playerToken} {
		for _, query := range []string{"", "?actor=", "?other=d1"} {
			if got := f.derived(t, token, query); got != unknown || got.body != noSuchActor {
				t.Errorf("%q is answered %+v, want the unknown actor's %+v", query, got, unknown)
			}
		}
	}
}

func TestTheDerivedRouteRefusesACallerWithoutAValidToken(t *testing.T) {
	f := derivedTable(t)
	for _, token := range []string{"", "not-a-token"} {
		got := f.derived(t, token, "?actor=d1")
		if got.status != http.StatusUnauthorized || got.body != "gateway: unauthorized\n" {
			t.Errorf("token %q is answered %+v, want 401 and the one body", token, got)
		}
	}
}

func TestTheDerivedRouteAnswersNoValuesWhenNoneIsDeclaredOrNoRulesetIsServed(t *testing.T) {
	for name, rs := range map[string]*rules.Ruleset{"no ruleset": nil, "none declared": byRefRuleset(t)} {
		f := newGWFixtureServing(t, rs)
		if got := f.derived(t, f.playerToken, "?actor=a1"); got.status != http.StatusOK || got.body != derivedBody("a1", "") {
			t.Errorf("%s: a1 is answered %+v, want 200 and an empty list", name, got)
		}
		if got := f.derived(t, f.playerToken, "?actor=nobody"); got.status != http.StatusNotFound || got.body != noSuchActor {
			t.Errorf("%s: an unknown actor is answered %+v", name, got)
		}
	}
}
