package gateway

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

const tangoManifest = `{
  "id": %q, "name": "Tango Table", "format_version": "3", "version": %q,
  "properties": [
    {"key": "quebec", "type": "number", "name": "Quebec", "description": "A number both forms list."},
    {"key": "romeo", "type": "number", "name": "Romeo", "description": "Another number both forms list."},
    {"key": "sierra", "type": "number", "name": "Sierra", "description": "A number no form lists."},
    {"key": "tango", "type": "resource", "name": "Tango", "description": "What india and juliet spend.",
     "default_max_expr": "2", "thresholds": []}
  ],
  "forms": [
    {"key": "zulu", "name": "Zulu", "description": "The first form.", "properties": ["quebec", "romeo"]},
    {"key": "yankee", "name": "Yankee", "description": "The second form.", "properties": ["quebec", "romeo"]}
  ],
  "places": [
    {"key": "mike", "name": "Mike", "description": "Holds either form, more than once.",
     "forms": ["zulu", "yankee"], "copies": true},
    {"key": "kilo", "name": "Kilo", "description": "Holds a yankee once.", "forms": ["yankee"], "states": ["lima"]},
    {"key": "november", "name": "November", "description": "Holds abilities.", "abilities": true}
  ]
}`

var tangoFiles = map[string]string{
	"atoms/reach.json": `{"id": "reach", "params": [{"name": "reach", "kind": "int"}],
  "provides": ["reach"], "consumes": [],
  "contributes": [{"kind": "targeting", "range": "{reach}", "max_targets": 1}]}`,
	"atoms/nudge.json": `{"id": "nudge", "params": [{"name": "amount", "kind": "expr"}],
  "provides": [], "consumes": [],
  "contributes": [{"kind": "outcome", "key": null, "branch": "always",
    "effects": [{"resource_change": {"resource": "tango", "delta_expr": "{amount}"}}]}]}`,
	"abilities/golf.json": `{"id": "golf", "name": "Golf", "usage": "at_will",
  "item": {"place": "mike", "form": "zulu"},
  "compose": [{"atom": "reach", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "@item.quebec"}}]}`,
	"abilities/hotel.json": `{"id": "hotel", "name": "Hotel", "usage": "at_will",
  "compose": [{"atom": "reach", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "1"}}]}`,
	"abilities/india.json": `{"id": "india", "name": "India", "usage": {"limited": {"resource": "tango", "cost": 1}},
  "item": {"place": "kilo", "form": "yankee"},
  "compose": [{"atom": "reach", "bind": {"reach": 1}}, {"atom": "nudge", "bind": {"amount": "@item.romeo"}}]}`,
	"abilities/juliet.json": `{"id": "juliet", "name": "Juliet", "usage": {"limited": {"resource": "tango", "cost": 1}},
  "item": {"place": "mike", "form": "zulu"},
  "compose": [{"atom": "reach", "bind": {"reach": "@item.romeo"}}, {"atom": "nudge", "bind": {"amount": "1"}}]}`,
	"catalogue/echo.json": `{"id": "echo", "name": "Echo", "description": "A zulu.", "form": "zulu",
  "values": {"quebec": 2, "romeo": 6}}`,
	"catalogue/foxtrot.json": `{"id": "foxtrot", "name": "Foxtrot", "description": "A zulu extending echo.",
  "form": "zulu", "extends": "echo", "values": {"romeo": 8}}`,
	"catalogue/delta.json": `{"id": "delta", "name": "Delta", "description": "A yankee.", "form": "yankee",
  "values": {"quebec": 1, "romeo": 4}}`,
	"guide.md": "guide",
}

// Keep india and juliet spending tango and golf and hotel spending none: a
// removal keeps a resource another ability the sheet holds spends.
func tangoRuleset(t *testing.T, id, version string) *rules.Ruleset {
	t.Helper()
	dir := t.TempDir()
	files := maps.Clone(tangoFiles)
	files["ruleset.json"] = fmt.Sprintf(tangoManifest, id, version)
	for name, body := range files {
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

func servedTango(t *testing.T) *rules.Ruleset {
	t.Helper()
	return tangoRuleset(t, "tango-table", "1")
}

func tangoNamed(id, version string) *vttv1.RulesetNamed {
	return &vttv1.RulesetNamed{RulesetId: id, Version: version, Name: "Tango Table"}
}

func abilityRef(id string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: id, Place: "november"}
}

// tangoActor is fit: sierra 3, delta in kilo as k, echo in mike as a, more
// besides, and tango at value when value is not nil.
func tangoActor(id string, more map[string]*vttv1.Reference, value *vttv1.Resource) *vttv1.Actor {
	refs := map[string]*vttv1.Reference{"k": reference("delta", "kilo", "lima"), "a": reference("echo", "mike", "")}
	maps.Copy(refs, more)
	a := &vttv1.Actor{ActorId: id, Name: id, Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY,
		Attributes: map[string]int32{"sierra": 3}, References: refs}
	if value != nil {
		a.Resources = map[string]*vttv1.Resource{"tango": value}
	}
	return a
}

// tangoTable serves rs, or none when nil, over a log holding named, when not
// nil, and then actors, none read against rs on its way in.
func tangoTable(t *testing.T, rs *rules.Ruleset, named *vttv1.RulesetNamed, actors ...*vttv1.Actor) (*Server,
	*campaign.Campaign, *identity.Participant) {
	t.Helper()
	s, camp, dm := fitServer(t, rs)
	if named != nil {
		tangoAppend(t, camp, &vttv1.Envelope{Payload: &vttv1.Envelope_RulesetNamed{RulesetNamed: named}})
	}
	for _, a := range actors {
		tangoAppend(t, camp, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: a}}})
	}
	return s, camp, dm
}

func tangoAppend(t *testing.T, camp *campaign.Campaign, env *vttv1.Envelope) {
	t.Helper()
	env.EventId = fmt.Sprintf("tango-%d", logHead(t, camp)+1)
	if _, err := camp.Append(env); err != nil {
		t.Fatalf("append %v: %v", env, err)
	}
}

func addCarrying(actorID, id string, r *vttv1.Reference, resources map[string]*vttv1.Resource) *vttv1.ClientCommand {
	cmd := sheetAddReference(actorID, id, r)
	cmd.GetAddReference().Resources = resources
	return cmd
}

func tango(current, maxValue int32) map[string]*vttv1.Resource {
	return map[string]*vttv1.Resource{"tango": {Current: current, Max: maxValue}}
}

// logAfter answers every event the log holds after sequence after.
func logAfter(t *testing.T, camp *campaign.Campaign, after int64) []*vttv1.Envelope {
	t.Helper()
	events, unsubscribe, head, err := camp.Subscribe(after, 1<<12)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribe()
	out := make([]*vttv1.Envelope, 0, head-after)
	for range head - after {
		out = append(out, <-events)
	}
	return out
}

// issueBatch sends cmd as p, wants it accepted answering the first sequence of
// what it appended, each event of it stamped as p's, and returns that batch.
func issueBatch(t *testing.T, s *Server, camp *campaign.Campaign, p *identity.Participant,
	cmd *vttv1.ClientCommand) []*vttv1.Envelope {
	t.Helper()
	head := logHead(t, camp)
	r := s.handleCommand(p, cmd, nil)
	if !r.GetOk() {
		t.Fatalf("%v answered %+v, want it accepted", cmd.GetCommand(), r)
	}
	batch := logAfter(t, camp, head)
	if len(batch) == 0 || r.GetSequence() != batch[0].GetSequence() || r.GetSequence() != head+1 {
		t.Fatalf("%v answered sequence %d after head %d, appending %v: want the batch's first", cmd.GetCommand(),
			r.GetSequence(), head, batch)
	}
	ids := map[string]bool{}
	for _, env := range batch {
		if env.GetParticipantId() != p.ID || env.GetActorRole() != string(p.Role) || env.GetEventId() == "" ||
			ids[env.GetEventId()] || env.GetOccurredAt() == nil {
			t.Errorf("%v appended %v, want each event its own id, a time, and participant %q as %q", cmd.GetCommand(),
				env, p.ID, p.Role)
		}
		ids[env.GetEventId()] = true
	}
	return batch
}

func referenceAddedEnv(actorID, id string, r *vttv1.Reference) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{ReferenceAdded: &vttv1.ReferenceAdded{
		ActorId: actorID, ReferenceId: id, Reference: r}}}
}

func referenceRemovedEnv(actorID, id string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceRemoved{ReferenceRemoved: &vttv1.ReferenceRemoved{
		ActorId: actorID, ReferenceId: id}}}
}

func resourceAddedEnv(actorID, name string, v *vttv1.Resource) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceAdded{ResourceAdded: &vttv1.ResourceAdded{
		ActorId: actorID, Resource: name, Value: v}}}
}

func resourceRemovedEnv(actorID, name string) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ResourceRemoved{ResourceRemoved: &vttv1.ResourceRemoved{
		ActorId: actorID, Resource: name}}}
}

func rulesetNamedEnv(named *vttv1.RulesetNamed) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_RulesetNamed{RulesetNamed: named}}
}

// batchIs wants batch to carry want's payloads, in want's order, and nothing else.
func batchIs(t *testing.T, what string, batch []*vttv1.Envelope, want ...*vttv1.Envelope) {
	t.Helper()
	if len(batch) != len(want) {
		t.Fatalf("%s appended %v, want %v", what, batch, want)
	}
	for i := range want {
		if !proto.Equal(&vttv1.Envelope{Payload: batch[i].GetPayload()}, want[i]) {
			t.Fatalf("%s appended %v at %d, want %v", what, batch[i].GetPayload(), i, want[i].GetPayload())
		}
	}
}

// sheetNow wants fit's sheet now to hold refs and tango at value, or none when
// value is nil, and the rest of it as before.
func sheetNow(t *testing.T, camp *campaign.Campaign, before *vttv1.Actor, refs map[string]*vttv1.Reference,
	value *vttv1.Resource) {
	t.Helper()
	want := proto.Clone(before).(*vttv1.Actor)
	want.References = refs
	want.Resources = nil
	if value != nil {
		want.Resources = map[string]*vttv1.Resource{"tango": value}
	}
	if got := camp.State().Actors[before.GetActorId()]; !proto.Equal(got, want) {
		t.Fatalf("actor %q is %v, want %v", before.GetActorId(), got, want)
	}
}

func withRefs(refs map[string]*vttv1.Reference, id string, r *vttv1.Reference) map[string]*vttv1.Reference {
	out := maps.Clone(refs)
	if r == nil {
		delete(out, id)
		return out
	}
	out[id] = r
	return out
}

// Keep the log naming another version of the served ruleset in one case: an
// addition names no ruleset whatever the log names.
// VTT-1126 VTT-1135 VTT-1149 VTT-1150
func TestAnAdditionCarryingTheResourceItsAbilitySpendsAppendsTheReferenceThenTheResource(t *testing.T) {
	for _, named := range []*vttv1.RulesetNamed{nil, tangoNamed("tango-table", "0")} {
		for _, value := range []*vttv1.Resource{{Current: 1, Max: 2}, {Current: 0, Max: 2}, {Current: 3}} {
			for _, who := range []string{"dm", "agent"} {
				t.Run(fmt.Sprintf("%s/%v/%s", named.GetVersion(), value, who), func(t *testing.T) {
					fit := tangoActor("fit", nil, nil)
					s, camp, dm := tangoTable(t, servedTango(t), named, fit)
					cmd := addCarrying("fit", "r-india", abilityRef("india"), map[string]*vttv1.Resource{"tango": value})
					batchIs(t, "the addition", issueBatch(t, s, camp, issuerFor(who, dm), cmd),
						referenceAddedEnv("fit", "r-india", abilityRef("india")), resourceAddedEnv("fit", "tango", value))
					sheetNow(t, camp, fit, withRefs(fit.GetReferences(), "r-india", abilityRef("india")), value)
				})
			}
		}
	}
}

// VTT-1127 VTT-1131
func TestAnAdditionOfALimitedAbilityWhoseResourceTheSheetLacksCarryingNoneIsRefused(t *testing.T) {
	for _, ability := range []string{"india", "juliet"} {
		for _, who := range []string{"dm", "agent"} {
			t.Run(ability+"/"+who, func(t *testing.T) {
				fit := tangoActor("fit", nil, nil)
				s, camp, dm := tangoTable(t, servedTango(t), nil, fit)
				issueRefused(t, s, camp, issuerFor(who, dm), sheetAddReference("fit", "r", abilityRef(ability)),
					`gateway: add_reference: actor "fit": resources: ability "`+ability+
						`" spends resource "tango", which the sheet does not hold: add it with its value`)
				sheetNow(t, camp, fit, fit.GetReferences(), nil)
			})
		}
	}
}

// VTT-1128 VTT-1131
func TestAnAdditionCarryingAResourceTheSheetHoldsIsRefusedAndLeavesItAtItsValue(t *testing.T) {
	for _, who := range []string{"dm", "agent"} {
		t.Run(who, func(t *testing.T) {
			held := &vttv1.Resource{Current: 1, Max: 2}
			fit := tangoActor("fit", map[string]*vttv1.Reference{"r-juliet": abilityRef("juliet")}, held)
			s, camp, dm := tangoTable(t, servedTango(t), nil, fit)
			p := issuerFor(who, dm)
			issueRefused(t, s, camp, p, addCarrying("fit", "r-india", abilityRef("india"), tango(5, 5)),
				`gateway: add_reference: actor "fit": resources: the sheet holds resource "tango" already`)
			sheetNow(t, camp, fit, fit.GetReferences(), held)
			batchIs(t, "the addition carrying none", issueBatch(t, s, camp, p,
				sheetAddReference("fit", "r-india", abilityRef("india"))),
				referenceAddedEnv("fit", "r-india", abilityRef("india")))
			sheetNow(t, camp, fit, withRefs(fit.GetReferences(), "r-india", abilityRef("india")), held)
		})
	}
}

// Keep each refused key one the ruleset declares or none: the key is read
// against the ability alone.
// VTT-1129
func TestAnAdditionCarryingAKeyItsReferencedAbilityDoesNotSpendIsRefused(t *testing.T) {
	v := &vttv1.Resource{Current: 1, Max: 2}
	cases := []struct {
		name, id  string
		r         *vttv1.Reference
		resources map[string]*vttv1.Resource
		key       string
	}{
		{"an ability that spends none", "r-hotel", abilityRef("hotel"), tango(1, 2), "tango"},
		{"an ability that spends none, a key the ruleset does not declare", "r-golf", abilityRef("golf"),
			map[string]*vttv1.Resource{"uniform": v}, "uniform"},
		{"an ability that spends none, an empty key", "r-hotel", abilityRef("hotel"),
			map[string]*vttv1.Resource{"": v}, ""},
		{"a catalogue entry", "b", reference("echo", "mike", ""), tango(1, 2), "tango"},
		{"a catalogue entry, a number's key", "b", reference("foxtrot", "mike", ""),
			map[string]*vttv1.Resource{"sierra": v}, "sierra"},
		{"another key than the one it spends", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"sierra": v}, "sierra"},
		{"another key beside the one it spends, after it in byte order", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"tango": v, "uniform": v}, "uniform"},
		{"another key beside the one it spends, before it in byte order", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"quebec": v, "tango": v}, "quebec"},
	}
	for _, c := range cases {
		for _, who := range []string{"dm", "agent"} {
			t.Run(c.name+"/"+who, func(t *testing.T) {
				fit := tangoActor("fit", nil, nil)
				s, camp, dm := tangoTable(t, servedTango(t), nil, fit)
				issueRefused(t, s, camp, issuerFor(who, dm), addCarrying("fit", c.id, c.r, c.resources),
					`gateway: add_reference: actor "fit": resources: reference "`+c.id+
						`" names no ability that spends resource "`+c.key+`"`)
			})
		}
	}
}

// VTT-1130
func TestWithNoRulesetAnAdditionCarryingAnyResourceIsRefused(t *testing.T) {
	v := &vttv1.Resource{Current: 1, Max: 2}
	cases := []struct {
		actor, id string
		r         *vttv1.Reference
		resources map[string]*vttv1.Resource
		key       string
	}{
		{"fit", "r-india", abilityRef("india"), tango(1, 2), "tango"},
		{"fit", "b", reference("echo", "mike", ""), tango(0, 0), "tango"},
		{"fit", "b", reference("victor", "whiskey", "papa"), map[string]*vttv1.Resource{"uniform": v}, "uniform"},
		{"fit", "r-india", abilityRef("india"), map[string]*vttv1.Resource{"uniform": v, "tango": v}, "tango"},
		{"ghost", "r-india", abilityRef("india"), tango(1, 2), "tango"},
	}
	for _, c := range cases {
		for _, who := range []string{"dm", "agent"} {
			t.Run(c.actor+"/"+c.key+"/"+who, func(t *testing.T) {
				fit := tangoActor("fit", nil, nil)
				s, camp, dm := tangoTable(t, nil, nil, fit)
				issueRefused(t, s, camp, issuerFor(who, dm), addCarrying(c.actor, c.id, c.r, c.resources),
					`gateway: add_reference: actor "`+c.actor+`": resources: carries resource "`+c.key+
						`", and no ruleset is served to say what the ability spends`)
				sheetNow(t, camp, fit, fit.GetReferences(), nil)
			})
		}
	}
}

// VTT-1131
func TestAnAdditionCarryingNoResourceAppendsOneReferenceAdded(t *testing.T) {
	cases := []struct {
		name  string
		rs    func(*testing.T) *rules.Ruleset
		value *vttv1.Resource
		id    string
		r     *vttv1.Reference
	}{
		{"an ability that spends none", servedTango, nil, "r-hotel", abilityRef("hotel")},
		{"an ability that draws an item and spends none", servedTango, nil, "r-golf", abilityRef("golf")},
		{"a limited ability whose resource the sheet holds", servedTango, &vttv1.Resource{Current: 2, Max: 2},
			"r-india", abilityRef("india")},
		{"a limited ability with no ruleset served", func(*testing.T) *rules.Ruleset { return nil }, nil,
			"r-india", abilityRef("india")},
	}
	for _, c := range cases {
		for _, who := range []string{"dm", "agent"} {
			t.Run(c.name+"/"+who, func(t *testing.T) {
				fit := tangoActor("fit", nil, c.value)
				s, camp, dm := tangoTable(t, c.rs(t), nil, fit)
				batchIs(t, "the addition", issueBatch(t, s, camp, issuerFor(who, dm), sheetAddReference("fit", c.id, c.r)),
					referenceAddedEnv("fit", c.id, c.r))
				sheetNow(t, camp, fit, withRefs(fit.GetReferences(), c.id, c.r), c.value)
			})
		}
	}
}

// Keep each case holding the fault it names and the one after it in the order:
// the first is the one refused. lean holds no tango; fit holds it.
// VTT-1147
func TestAnAdditionIsRefusedForTheFirstFaultInOrder(t *testing.T) {
	v := &vttv1.Resource{Current: 1, Max: 2}
	unspent := func(actor string) string {
		return `gateway: add_reference: actor "` + actor +
			`": resources: reference "r-india" names no ability that spends resource "quebec"`
	}
	cases := []struct {
		name, actor, id string
		r               *vttv1.Reference
		resources       map[string]*vttv1.Resource
		want            string
	}{
		{"a misfit before an id the sheet holds", "fit", "a", reference("delta", "kilo", ""), nil,
			`gateway: add_reference: actor "fit": references: reference "a" names no state, and place "kilo" names its states`},
		{"an id the sheet holds before a copy", "fit", "a", reference("delta", "kilo", "lima"), nil,
			`engine: actor "fit" already holds reference "a"`},
		{"an id the sheet holds before an unspent key", "fit", "a", abilityRef("india"),
			map[string]*vttv1.Resource{"quebec": v}, `engine: actor "fit" already holds reference "a"`},
		{"an id the sheet holds before a resource the sheet holds", "fit", "a", abilityRef("india"),
			tango(1, 2), `engine: actor "fit" already holds reference "a"`},
		{"a misfit before a copy", "fit", "b", reference("delta", "kilo", ""), nil,
			`gateway: add_reference: actor "fit": references: reference "b" names no state, and place "kilo" names its states`},
		{"a copy before an unspent key", "fit", "b", reference("delta", "kilo", "lima"), tango(1, 2),
			`gateway: add_reference: actor "fit": references: reference "b" names entry "delta", which reference "k" ` +
				`holds in place "kilo" already, and that place holds an entry once`},
		{"an unspent key before a resource the sheet holds", "fit", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"quebec": v, "tango": v}, unspent("fit")},
		{"an unspent key before a resource the sheet lacks", "lean", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"quebec": v}, unspent("lean")},
		{"an unspent key before the fold", "ghost", "r-india", abilityRef("india"),
			map[string]*vttv1.Resource{"quebec": v}, unspent("ghost")},
		{"the fold for an actor the campaign does not hold, carrying none", "ghost", "r-india", abilityRef("india"), nil,
			`engine: reference_added names unknown actor "ghost"`},
		{"the fold for an actor the campaign does not hold, carrying its resource", "ghost", "r-india",
			abilityRef("india"), tango(1, 2), `engine: reference_added names unknown actor "ghost"`},
		{"an id the sheet holds before a resource the sheet lacks", "lean", "a", abilityRef("india"), nil,
			`engine: actor "lean" already holds reference "a"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fit := tangoActor("fit", map[string]*vttv1.Reference{"r-juliet": abilityRef("juliet")},
				&vttv1.Resource{Current: 1, Max: 2})
			s, camp, dm := tangoTable(t, servedTango(t), nil, fit, tangoActor("lean", nil, nil))
			issueRefused(t, s, camp, dm, addCarrying(c.actor, c.id, c.r, c.resources), c.want)
		})
	}
}

// Keep the value empty: a resource carried is not one the sheet lacks,
// whatever its value, and it is added at 0 of 0.
// VTT-1147 VTT-1126
func TestAnAdditionCarryingItsResourceWithAnEmptyValueAddsItAtZero(t *testing.T) {
	fit := tangoActor("fit", nil, nil)
	s, camp, dm := tangoTable(t, servedTango(t), nil, fit)
	cmd := addCarrying("fit", "r-india", abilityRef("india"), map[string]*vttv1.Resource{"tango": {}})
	batchIs(t, "the addition", issueBatch(t, s, camp, dm, cmd),
		referenceAddedEnv("fit", "r-india", abilityRef("india")), resourceAddedEnv("fit", "tango", &vttv1.Resource{}))
	sheetNow(t, camp, fit, withRefs(fit.GetReferences(), "r-india", abilityRef("india")), &vttv1.Resource{})
}

// VTT-1132 VTT-1149 VTT-1150
func TestARemovalOfAnAbilityTakesTheResourceNoAbilityItsSheetStillHoldsSpends(t *testing.T) {
	for _, who := range []string{"dm", "agent"} {
		t.Run(who, func(t *testing.T) {
			value := &vttv1.Resource{Current: 1, Max: 2}
			fit := tangoActor("fit", map[string]*vttv1.Reference{"r-india": abilityRef("india"),
				"r-juliet": abilityRef("juliet"), "r-hotel": abilityRef("hotel")}, value)
			s, camp, dm := tangoTable(t, servedTango(t), tangoNamed("tango-table", "1"), fit)
			p := issuerFor(who, dm)
			refs := fit.GetReferences()
			for _, step := range []struct {
				id    string
				left  *vttv1.Resource
				extra []*vttv1.Envelope
			}{
				{"r-hotel", value, nil},
				{"a", value, nil},
				{"r-india", value, nil},
				{"r-juliet", nil, []*vttv1.Envelope{resourceRemovedEnv("fit", "tango")}},
			} {
				batchIs(t, "the removal of "+step.id, issueBatch(t, s, camp, p, sheetRemoveReference("fit", step.id)),
					append([]*vttv1.Envelope{referenceRemovedEnv("fit", step.id)}, step.extra...)...)
				refs = withRefs(refs, step.id, nil)
				sheetNow(t, camp, fit, refs, step.left)
			}
		})
	}
}

// Keep fit holding no tango and lone one spent by no ability it holds: a
// removal takes the one resource its ability spends, and only from a sheet
// holding it.
// VTT-1132
func TestARemovalOfAnAbilityTakesNoResourceItsSheetDoesNotHold(t *testing.T) {
	fit := tangoActor("fit", map[string]*vttv1.Reference{"r-india": abilityRef("india")}, nil)
	lone := tangoActor("lone", map[string]*vttv1.Reference{"r-hotel": abilityRef("hotel")}, &vttv1.Resource{Current: 2})
	s, camp, dm := tangoTable(t, servedTango(t), tangoNamed("tango-table", "1"), fit, lone)
	batchIs(t, "the removal", issueBatch(t, s, camp, dm, sheetRemoveReference("fit", "r-india")),
		referenceRemovedEnv("fit", "r-india"))
	sheetNow(t, camp, fit, withRefs(fit.GetReferences(), "r-india", nil), nil)
	batchIs(t, "the removal", issueBatch(t, s, camp, dm, sheetRemoveReference("lone", "r-hotel")),
		referenceRemovedEnv("lone", "r-hotel"))
	sheetNow(t, camp, lone, withRefs(lone.GetReferences(), "r-hotel", nil), &vttv1.Resource{Current: 2})
}

// VTT-1133 VTT-1149 VTT-1150
func TestARemovalOfAnAbilityNamesTheServedRulesetFirstWhenTheLogNamesNoneOrAnother(t *testing.T) {
	served := tangoNamed("tango-table", "1")
	for _, c := range []struct {
		name  string
		named *vttv1.RulesetNamed
	}{
		{"the log names none", nil},
		{"the log names another version", tangoNamed("tango-table", "0")},
		{"the log names another id at the version served", tangoNamed("other-table", "1")},
	} {
		for _, who := range []string{"dm", "agent"} {
			t.Run(c.name+"/"+who, func(t *testing.T) {
				fit := tangoActor("fit", map[string]*vttv1.Reference{"r-india": abilityRef("india"),
					"r-hotel": abilityRef("hotel")}, &vttv1.Resource{Current: 1, Max: 2})
				s, camp, dm := tangoTable(t, servedTango(t), c.named, fit)
				batchIs(t, "the removal of a limited ability", issueBatch(t, s, camp, issuerFor(who, dm),
					sheetRemoveReference("fit", "r-india")),
					rulesetNamedEnv(served), referenceRemovedEnv("fit", "r-india"), resourceRemovedEnv("fit", "tango"))
				sheetNow(t, camp, fit, withRefs(fit.GetReferences(), "r-india", nil), nil)
			})
			t.Run(c.name+"/an ability that spends none/"+who, func(t *testing.T) {
				lean := tangoActor("lean", map[string]*vttv1.Reference{"r-hotel": abilityRef("hotel")}, nil)
				s, camp, dm := tangoTable(t, servedTango(t), c.named, lean)
				batchIs(t, "the removal of an ability that spends none", issueBatch(t, s, camp, issuerFor(who, dm),
					sheetRemoveReference("lean", "r-hotel")),
					rulesetNamedEnv(served), referenceRemovedEnv("lean", "r-hotel"))
			})
		}
	}
}

// VTT-1148
func TestARemovalOfAnAbilityUnderTheRulesetTheLogLastNamesAppendsNoRulesetNamed(t *testing.T) {
	fit := tangoActor("fit", map[string]*vttv1.Reference{"r-india": abilityRef("india"),
		"r-hotel": abilityRef("hotel")}, &vttv1.Resource{Current: 1, Max: 2})
	s, camp, dm := tangoTable(t, servedTango(t), tangoNamed("tango-table", "0"), fit)
	tangoAppend(t, camp, rulesetNamedEnv(tangoNamed("tango-table", "1")))
	batchIs(t, "the removal", issueBatch(t, s, camp, dm, sheetRemoveReference("fit", "r-india")),
		referenceRemovedEnv("fit", "r-india"), resourceRemovedEnv("fit", "tango"))

	s, camp, dm = tangoTable(t, servedTango(t), nil, fit)
	batchIs(t, "the first removal", issueBatch(t, s, camp, dm, sheetRemoveReference("fit", "r-india")),
		rulesetNamedEnv(tangoNamed("tango-table", "1")), referenceRemovedEnv("fit", "r-india"),
		resourceRemovedEnv("fit", "tango"))
	batchIs(t, "the second removal", issueBatch(t, s, camp, dm, sheetRemoveReference("fit", "r-hotel")),
		referenceRemovedEnv("fit", "r-hotel"))
}

// Keep the log naming no ruleset: no other removal appends one even then.
// VTT-1134 VTT-1135
func TestARemovalWithNoRulesetServedOrOfACatalogueEntryAppendsOneReferenceRemoved(t *testing.T) {
	for _, c := range []struct {
		name string
		rs   func(*testing.T) *rules.Ruleset
		id   string
	}{
		{"no ruleset served, a limited ability", func(*testing.T) *rules.Ruleset { return nil }, "r-india"},
		{"no ruleset served, an ability that spends none", func(*testing.T) *rules.Ruleset { return nil }, "r-hotel"},
		{"a ruleset served, a catalogue entry", servedTango, "a"},
		{"a ruleset served, a catalogue entry in a place holding it once", servedTango, "k"},
	} {
		for _, who := range []string{"dm", "agent"} {
			t.Run(c.name+"/"+who, func(t *testing.T) {
				value := &vttv1.Resource{Current: 1, Max: 2}
				fit := tangoActor("fit", map[string]*vttv1.Reference{"r-india": abilityRef("india"),
					"r-hotel": abilityRef("hotel")}, value)
				s, camp, dm := tangoTable(t, c.rs(t), nil, fit)
				batchIs(t, "the removal", issueBatch(t, s, camp, issuerFor(who, dm), sheetRemoveReference("fit", c.id)),
					referenceRemovedEnv("fit", c.id))
				sheetNow(t, camp, fit, withRefs(fit.GetReferences(), c.id, nil), value)
			})
		}
	}
}

// Keep the log naming no ruleset: every command here would otherwise name it.
// VTT-1135
func TestNoAdditionOrChangeOfAnAbilityAppendsARulesetNamed(t *testing.T) {
	fit := tangoActor("fit", map[string]*vttv1.Reference{"r-hotel": abilityRef("hotel")}, nil)
	s, camp, dm := tangoTable(t, servedTango(t), nil, fit)
	for _, c := range []struct {
		cmd  *vttv1.ClientCommand
		want []*vttv1.Envelope
	}{
		{addCarrying("fit", "r-india", abilityRef("india"), tango(1, 2)), []*vttv1.Envelope{
			referenceAddedEnv("fit", "r-india", abilityRef("india")), resourceAddedEnv("fit", "tango", tango(1, 2)["tango"])}},
		{sheetAddReference("fit", "r-juliet", abilityRef("juliet")),
			[]*vttv1.Envelope{referenceAddedEnv("fit", "r-juliet", abilityRef("juliet"))}},
		{sheetChangeReference("fit", "r-hotel", "november", ""), []*vttv1.Envelope{{Payload: &vttv1.Envelope_ReferenceChanged{
			ReferenceChanged: &vttv1.ReferenceChanged{ActorId: "fit", ReferenceId: "r-hotel", Place: "november"}}}}},
	} {
		batchIs(t, "the command", issueBatch(t, s, camp, dm, c.cmd), c.want...)
	}
	if camp.State().RulesetID != "" {
		t.Fatalf("the log names ruleset %q", camp.State().RulesetID)
	}
}
