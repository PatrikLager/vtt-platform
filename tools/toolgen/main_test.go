package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

func TestToolsMatchGolden(t *testing.T) {
	raw, err := os.ReadFile("../../contract/testdata/expected_tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(buildTools())
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(gotJSON, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("tools mismatch:\nwant %v\ngot  %v", want, got)
	}
}

// Every command message must have a manifest entry — forgetting one means the
// LLM silently loses a capability. Two registries are checked: legacy
// "Request"-suffixed messages (pre-ClientCommand convention), and every
// message that appears as a ClientCommand oneof variant — the latter IS the
// command registry now that commands are imperative-named (RemoveToken, not
// RemoveTokenRequest) and dispatched through ClientCommand's oneof.
//
// The sentence above exists to say the "Request" suffix is NOT how a command is
// named, so the name it contrasts with must NOT resolve to anything.
// tools/check-citations.py cannot tell a deliberate negative from a
// fabrication, which is what the hatch below adjudicates. It sits last because
// gofmt moves a directive comment there.
//
//citations:ok RemoveTokenRequest is a counter-example and must not exist
func TestManifestCoversAllCommandMessages(t *testing.T) {
	msgs := vttv1.File_vtt_v1_commands_proto.Messages()
	for i := 0; i < msgs.Len(); i++ {
		name := string(msgs.Get(i).FullName())
		if !strings.HasSuffix(name, "Request") {
			continue
		}
		requireManifestEntry(t, name)
	}

	cc := (&vttv1.ClientCommand{}).ProtoReflect().Descriptor()
	fields := cc.Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		oo := f.ContainingOneof()
		if oo == nil || oo.IsSynthetic() {
			continue // not a command oneof variant (e.g. request_id)
		}
		requireManifestEntry(t, string(f.Message().FullName()))
	}
}

func requireManifestEntry(t *testing.T, message string) {
	t.Helper()
	for _, spec := range manifest {
		if spec.message == message {
			return
		}
	}
	t.Fatalf("command message %s has no toolgen manifest entry", message)
}

// TestSchemaForProducesArrayItemsForRepeatedMessageField covers the
// array/items shape itself (main.go's schemaFor, IsList branch):
// AbilityUsed.rolls ([]AbilityUsed.Roll) is the ruleset-interpreter
// contract's repeated-message field this path exercises — a NESTED message
// type (declared inside AbilityUsed itself) whose own fields include a
// repeated SCALAR (results, []int32), so this single assertion covers both
// "repeated message produces array/items of a full nested object schema"
// and "that nested object schema itself correctly renders a repeated
// scalar field" in one recursive pass. AbilityUsed is an event, not a
// command, so it has no toolgen manifest entry: this path is otherwise
// entirely unexercised by TestToolsMatchGolden. (Formerly exercised via
// AttackRolled.rolls — swapped to AbilityUsed.rolls now that it exists, so
// the newest production repeated-message field is the one load-bearing
// here; AttackRolled.rolls remains structurally identical and untouched.)
func TestSchemaForProducesArrayItemsForRepeatedMessageField(t *testing.T) {
	got := schemaFor((&vttv1.AbilityUsed{}).ProtoReflect().Descriptor())
	props, ok := got["properties"].(map[string]any)
	if !ok {
		t.Fatalf("want a properties map, got %#v", got["properties"])
	}
	rolls, ok := props["rolls"].(map[string]any)
	if !ok {
		t.Fatalf("want a \"rolls\" property, got %#v", props)
	}
	operands := map[string]any{"type": "array", "items": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"scope":     map[string]any{"type": "string", "enum": []any{"SCOPE_CASTER", "SCOPE_TARGET", "SCOPE_ITEM"}},
			"kind":      map[string]any{"type": "string", "enum": []any{"KIND_NUMBER", "KIND_CURRENT", "KIND_MAXIMUM", "KIND_CATEGORY"}},
			"word":      map[string]any{"type": "string"},
			"wordScope": map[string]any{"type": "string", "enum": []any{"SCOPE_CASTER", "SCOPE_TARGET", "SCOPE_ITEM"}},
			"key":       map[string]any{"type": "string"},
			"value":     map[string]any{"type": "integer"},
			"parts": map[string]any{"type": "array", "items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string"},
					"value": map[string]any{"type": "integer"},
				},
				"required": []any{"name", "value"},
			}},
		},
		"required": []any{"scope", "kind", "key", "value", "parts", "word", "wordScope"},
	}}
	want := map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"expression": map[string]any{"type": "string"},
				"results":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"total":      map[string]any{"type": "integer"},
				"sides":      map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"targetId":   map[string]any{"type": "string"},
				"operands":   operands,
				"readings": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"expression": map[string]any{"type": "string"},
						"value":      map[string]any{"type": "integer"},
						"targetId":   map[string]any{"type": "string"},
						"operands":   operands,
					},
					"required": []any{"expression", "value", "targetId", "operands"},
				}},
			},
			"required": []any{"expression", "results", "total", "sides", "targetId", "operands", "readings"},
		},
	}
	if !reflect.DeepEqual(rolls, want) {
		t.Fatalf("rolls schema mismatch:\nwant %v\ngot  %v", want, rolls)
	}
}

// TestStructSpecialCaseFiresOnNestedValue covers the Struct special case
// (main.go's valueSchema, google.protobuf.Struct branch) firing during
// recursive descent, not just for a schema's own top-level fields:
// Actor.module_data is a google.protobuf.Struct field on a message (Actor)
// that only appears NESTED inside another message's schema —
// AddActor.actor — so building it requires schemaFor to recurse from
// AddActor into Actor before reaching module_data. The special case must
// still emit a bare {"type":"object"} there, rather than expanding Struct's
// own `fields` map (which would recurse into google.protobuf.Value and hit
// the same unrelated gap TestListValueValuesFieldIsRecognizedAsList's
// comment documents).
// findTool returns the buildTools() entry named name, or fails the test —
// shared lookup for the requiredOverride/fieldDocs tests below, which check
// specific nested schema nodes rather than a whole-output golden diff.
func findTool(t *testing.T, name string) map[string]any {
	t.Helper()
	for _, tl := range buildTools() {
		if tl["name"] == name {
			return tl
		}
	}
	t.Fatalf("buildTools: no tool named %q", name)
	return nil
}

// TestAddActorRequiredOverrideReplacesDerivedList covers the add_actor
// fabrication-trap fix (final review Fix 2): proto3 marks none of Actor's
// fields `optional` (ADR-007's synthetic-oneof annotation), so schemaFor's
// derived required list would otherwise force every one of them —
// including controllerId/moduleId/attributes/resources/moduleData, fields
// an LLM caller should almost always OMIT rather than invent a value for.
// The manifest's requiredOverride on add_actor must replace that derived
// list entirely, down to exactly the two fields a caller genuinely must
// supply: the id, and WHAT THE ACTOR IS.
//
// kind joined the list at actor-kind Task 7. It is not a fabrication risk —
// it is the opposite one. There are exactly two values, the caller inventing
// an actor always knows which applies, and the server REFUSES the command
// without it (gateway validateAddActor), so a schema that left it optional
// would teach an LLM to omit the one field that gets its command bounced.
func TestAddActorRequiredOverrideReplacesDerivedList(t *testing.T) {
	tool := findTool(t, "add_actor")
	schema, ok := tool["inputSchema"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor: inputSchema missing or not an object: %#v", tool["inputSchema"])
	}
	actorSchema, ok := schema["properties"].(map[string]any)["actor"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor: properties.actor missing or not an object: %#v", schema["properties"])
	}
	got := actorSchema["required"]
	want := []any{"actorId", "kind", "teamId"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("add_actor actor.required = %v, want %v", got, want)
	}
}

// TestAddActorFieldDocsNameOptionalFieldsAgainstFabrication covers the
// per-field guidance half of the same fix: every field the required
// override demoted to optional must carry a "description" steering the LLM
// away from fabricating a value, and actorId, which stayed required, must
// state the fold's bound and say nothing of being optional.
func TestAddActorFieldDocsNameOptionalFieldsAgainstFabrication(t *testing.T) {
	tool := findTool(t, "add_actor")
	schema := tool["inputSchema"].(map[string]any)
	actorSchema := schema["properties"].(map[string]any)["actor"].(map[string]any)
	props, ok := actorSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor: actor.properties missing or not an object: %#v", actorSchema["properties"])
	}

	wantSubstr := map[string]string{
		"name": "Optional",
		// controllerId/controllerIds are the two fields this tool does not
		// merely leave optional — it REFUSES them (visibility spec §5.1,
		// gateway validateAddActor), so their guidance must send the caller to
		// the command that does confer control rather than describe a value
		// they might pick. An LLM told "omit or empty" reads that as an
		// invitation to fill it in when it has an id to hand.
		"controllerId":  "grant_actor_control",
		"controllerIds": "grant_actor_control",
		"moduleId":      "opaque",
		"attributes":    "only the properties this actor has",
		"resources":     "only the properties this actor has",
		"moduleData":    "opaque",
	}
	for field, substr := range wantSubstr {
		prop, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("add_actor actor.properties[%q] missing or not an object: %#v", field, props[field])
		}
		desc, _ := prop["description"].(string)
		if !strings.Contains(desc, substr) {
			t.Fatalf("add_actor actor.properties[%q].description = %q, want it to contain %q", field, desc, substr)
		}
	}

	actorIDProp, ok := props["actorId"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor actor.properties[\"actorId\"] missing or not an object: %#v", props["actorId"])
	}
	if desc, _ := actorIDProp["description"].(string); !strings.Contains(desc, "At most 128 bytes") || strings.Contains(desc, "Optional") {
		t.Fatalf("add_actor actor.properties[\"actorId\"].description = %q, want the id bound and no word of it being optional", desc)
	}

	// kind is required too, and it carries a steer. The steer it needs is not
	// "do not fabricate a value" but "this is not a question about who controls
	// the actor", which is the confusion this whole arc was made of: a character
	// whose player is away is still a party member, and a monster the agent runs
	// is still a monster.
	kindProp, ok := props["kind"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor actor.properties[\"kind\"] missing or not an object: %#v", props["kind"])
	}
	kindDoc, _ := kindProp["description"].(string)
	for _, want := range []string{"ACTOR_KIND_PARTY_MEMBER", "ACTOR_KIND_NON_PARTY", "not about who controls"} {
		if !strings.Contains(kindDoc, want) {
			t.Fatalf("add_actor actor.properties[\"kind\"].description = %q, want it to contain %q", kindDoc, want)
		}
	}
	// And it must not still tell the caller that omitting it is safe: it is
	// refused. That sentence was true for one day and is the exact shape of a
	// doc outliving its decision.
	if strings.Contains(kindDoc, "Omitting it is safe") {
		t.Fatalf("add_actor kind guidance still says omitting is safe, and the server refuses it: %q", kindDoc)
	}
}

// VTT-931
func TestGrantActorControlSaysACreatureAPlayerRunsIsAPartyMember(t *testing.T) {
	tool := findTool(t, "grant_actor_control")
	props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	prop, ok := props["kind"].(map[string]any)
	if !ok {
		t.Fatalf("grant_actor_control properties[\"kind\"] missing or not an object: %#v", props["kind"])
	}
	desc, _ := prop["description"].(string)
	for _, want := range []string{
		"ACTOR_KIND_PARTY_MEMBER when you are assigning a character to the player who will run it, " +
			"and when you are handing a player a creature to run for a while",
		"while a player runs it, it is a party member",
		"summoned",
		"possessed",
		"charmed into their service",
		"when a player's run of a creature ends",
		"revoke_actor_control them first and then grant it to yourself with ACTOR_KIND_NON_PARTY, or remove_actor it",
		"a non-party grant of an actor a player controls is refused",
		"Revoking alone leaves it a party member",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("grant_actor_control kind description = %q, want it to contain %q", desc, want)
		}
	}
	if strings.Contains(desc, "for someone to operate") {
		t.Fatalf("grant_actor_control kind description still offers ACTOR_KIND_NON_PARTY for a creature "+
			"handed to someone to operate: %q", desc)
	}
}

// VTT-909
func TestRevokeActorControlSaysItEndsAPlayersRunOfACreature(t *testing.T) {
	desc, _ := findTool(t, "revoke_actor_control")["description"].(string)
	for _, want := range []string{
		"to take a creature back when a player's run of it ends: revoke them first, then grant it to yourself with ACTOR_KIND_NON_PARTY",
		"revoking alone leaves it a party member",
		"A player whose last actor is revoked is a spectator.",
		"Never used to let the DM act",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("revoke_actor_control description = %q, want it to contain %q", desc, want)
		}
	}
}

// VTT-908
func TestGrantActorControlSaysAGrantMakesAPlayerOfAPartyMemberOnly(t *testing.T) {
	desc, _ := findTool(t, "grant_actor_control")["description"].(string)
	for _, want := range []string{
		"A grant makes a spectator a player",
		"Such a participant may be granted only a party member",
		"A grant naming a participant the table does not hold, or has removed, is refused.",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("grant_actor_control description = %q, want it to contain %q", desc, want)
		}
	}
}

// VTT-910
func TestPromoteParticipantSaysItMakesAPlayerASpectator(t *testing.T) {
	desc, _ := findTool(t, "promote_participant")["description"].(string)
	for _, want := range []string{
		"Make a player a spectator: it revokes their control of every actor they control, one actor-control revocation per actor",
		"role accepts ONLY \"spectator\"",
		"A participant becomes a player when granted an actor",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("promote_participant description = %q, want it to contain %q", desc, want)
		}
	}
	for _, gone := range []string{"writes no event", "promote them to \"player\""} {
		if strings.Contains(desc, gone) {
			t.Fatalf("promote_participant description = %q, still says %q", desc, gone)
		}
	}
}

// VTT-567
func TestRemoveParticipantSaysItIsPermanentAndTakesTheirActors(t *testing.T) {
	desc, _ := findTool(t, "remove_participant")["description"].(string)
	for _, want := range []string{"cannot be undone", "revokes their control of every actor they control"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("remove_participant description = %q, want it to contain %q", desc, want)
		}
	}
}

// VTT-591
func TestAddWhisperSaysWhomItReachesAndHowToAnswer(t *testing.T) {
	tool := findTool(t, "add_whisper")
	desc, _ := tool["description"].(string)
	for _, want := range []string{
		"into the world log and into the log of each party member it names and no other",
		"to whisper to a player, name every party member they control",
		"Answer a party member's whisper to the DM with add_whisper, never add_narration",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("add_whisper description = %q, want it to contain %q", desc, want)
		}
	}
	if got, want := tool["inputSchema"].(map[string]any)["required"], []any{"text", "toActorIds"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("add_whisper required = %v, want %v", got, want)
	}
}

// VTT-390
func TestAddActorSaysAnIDIsNeverReused(t *testing.T) {
	tool := findTool(t, "add_actor")
	actor := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	props, ok := actor["properties"].(map[string]any)
	if !ok {
		t.Fatalf("add_actor: actor.properties missing or not an object: %#v", actor["properties"])
	}
	describe := func(field string) string {
		prop, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("add_actor actor.properties[%q] missing or not an object: %#v", field, props[field])
		}
		desc, _ := prop["description"].(string)
		return desc
	}
	id := describe("actorId")
	for _, want := range []string{"Never reuse the id of an actor this campaign has had", "continues the earlier actor's log"} {
		if !strings.Contains(id, want) {
			t.Fatalf("add_actor actorId description = %q, want it to contain %q", id, want)
		}
	}
	kind := describe("kind")
	if strings.Contains(kind, "charm") {
		t.Fatalf("add_actor kind description still speaks of charm: %q", kind)
	}
	if want := "a creature a player is to run for a while is made a party member there"; !strings.Contains(kind, want) {
		t.Fatalf("add_actor kind description = %q, want it to contain %q", kind, want)
	}
}

// TestAddNarrationRequiredOverrideReplacesDerivedList covers the
// add_narration fabrication-trap fix (final review Fix — same shape as
// add_actor's, see TestAddActorRequiredOverrideReplacesDerivedList's own
// doc comment): none of AddNarration's fields are proto3 `optional`
// (ADR-007's synthetic-oneof annotation), so schemaFor's derived required
// list would otherwise force every field alongside `text`, though each is
// optional for some seat (an empty `as` is plain narration; 0/0 anchors
// are unanchored), so an LLM caller obeying the derived schema has no way
// to omit them and fabricates values instead.
// The manifest's requiredOverride on add_narration must replace the
// derived list entirely, down to exactly "text" — unlike add_actor's
// override (keyed on the nested "vtt.v1.Actor" message reached via
// AddActor.actor), AddNarration's fields are direct fields on AddNarration
// itself, so the override here is keyed on "vtt.v1.AddNarration".
func TestAddNarrationRequiredOverrideReplacesDerivedList(t *testing.T) {
	tool := findTool(t, "add_narration")
	schema, ok := tool["inputSchema"].(map[string]any)
	if !ok {
		t.Fatalf("add_narration: inputSchema missing or not an object: %#v", tool["inputSchema"])
	}
	got := schema["required"]
	want := []any{"text"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("add_narration required = %v, want %v", got, want)
	}
}

// TestAddNarrationFieldDocsNameOptionalFieldsAgainstFabrication covers the
// per-field guidance half of the same fix: every field demoted from
// required to optional must carry a "description" steering the LLM away
// from fabricating a value (whose speaker, omit-when-unanchored), and text
// (the one field that stayed required) must carry none.
func TestAddNarrationFieldDocsNameOptionalFieldsAgainstFabrication(t *testing.T) {
	tool := findTool(t, "add_narration")
	schema := tool["inputSchema"].(map[string]any)
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("add_narration: properties missing or not an object: %#v", schema["properties"])
	}

	wantSubstr := map[string]string{
		"as":             "voice an NPC",
		"actorId":        "party member they control",
		"outOfCharacter": "your own display name",
		"anchorFromSeq":  "unanchored",
		"anchorToSeq":    "unanchored",
	}
	for field, substr := range wantSubstr {
		prop, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("add_narration properties[%q] missing or not an object: %#v", field, props[field])
		}
		desc, _ := prop["description"].(string)
		if !strings.Contains(desc, substr) {
			t.Fatalf("add_narration properties[%q].description = %q, want it to contain %q", field, desc, substr)
		}
	}

	textProp, ok := props["text"].(map[string]any)
	if !ok {
		t.Fatalf(`add_narration properties["text"] missing or not an object: %#v`, props["text"])
	}
	if _, hasDoc := textProp["description"]; hasDoc {
		t.Fatalf(`add_narration properties["text"] has a description, want none (it's the one field that stayed required)`)
	}
}

// TestUpsertNoteRequiredOverrideReplacesDerivedList covers the analogous,
// lower-stakes fabrication trap the same review flagged: none of
// UpsertNote's fields are proto3 `optional` either, so the derived list
// would force `title` alongside key/text even though empty title is
// adjudicated-legal (spec-permitted "may be empty" ruling, engine only
// enforces a max — internal/engine/apply.go's NoteUpserted case). The
// override replaces the derived list with exactly ["key", "text",
// "visibility"]: an unstated visibility is refused (SPEC-007).
// VTT-232
func TestUpsertNoteRequiredOverrideReplacesDerivedList(t *testing.T) {
	tool := findTool(t, "upsert_note")
	schema, ok := tool["inputSchema"].(map[string]any)
	if !ok {
		t.Fatalf("upsert_note: inputSchema missing or not an object: %#v", tool["inputSchema"])
	}
	got := schema["required"]
	want := []any{"key", "text", "visibility"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("upsert_note required = %v, want %v", got, want)
	}

	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("upsert_note: properties missing or not an object: %#v", schema["properties"])
	}
	titleProp, ok := props["title"].(map[string]any)
	if !ok {
		t.Fatalf(`upsert_note properties["title"] missing or not an object: %#v`, props["title"])
	}
	if desc, _ := titleProp["description"].(string); !strings.Contains(desc, "may be empty") {
		t.Fatalf(`upsert_note properties["title"].description = %q, want it to contain "may be empty"`, desc)
	}
}

func TestStructSpecialCaseFiresOnNestedValue(t *testing.T) {
	got := schemaFor((&vttv1.AddActor{}).ProtoReflect().Descriptor())
	props, ok := got["properties"].(map[string]any)
	if !ok {
		t.Fatalf("want a properties map, got %#v", got["properties"])
	}
	actor, ok := props["actor"].(map[string]any)
	if !ok {
		t.Fatalf("want an \"actor\" property, got %#v", props)
	}
	actorProps, ok := actor["properties"].(map[string]any)
	if !ok {
		t.Fatalf("want actor.properties, got %#v", actor["properties"])
	}
	moduleData, ok := actorProps["moduleData"]
	if !ok {
		t.Fatalf("want a nested \"moduleData\" property, got %#v", actorProps)
	}
	want := map[string]any{"type": "object"}
	if !reflect.DeepEqual(moduleData, want) {
		t.Fatalf("moduleData special-case mismatch:\nwant %v\ngot  %v", want, moduleData)
	}
}

// TestEnumFieldOffersOnlyTheChoicesThatCanSucceed pins the schema for the
// first ENUM ever to appear in a ClientCommand (SetJoinDoor.door).
//
// toolgen PANICKED on it rather than guessing — "unhandled kind enum" — which
// is the right instinct and is why this is a test rather than a bug report: a
// generator that invented a plausible schema for a kind it had never seen
// would have advertised something no server accepts.
//
// The zero value is left OUT. JOIN_DOOR_UNSPECIFIED exists so the wire can
// tell "shut the door" from "forgot to say", and the server refuses it — so
// offering it to a model is offering a choice that can only fail. It is
// dropped only when it is BOTH number 0 and named _UNSPECIFIED, so an enum
// with a meaningful zero would still be advertised in full rather than
// silently losing a value.
func TestEnumFieldOffersOnlyTheChoicesThatCanSucceed(t *testing.T) {
	schema := schemaFor((&vttv1.SetJoinDoor{}).ProtoReflect().Descriptor())

	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("no properties in %#v", schema)
	}
	door, ok := props["door"].(map[string]any)
	if !ok {
		t.Fatalf("no door property in %#v", props)
	}
	if door["type"] != "string" {
		t.Fatalf("door type = %v, want string — protojson carries enum VALUES as names", door["type"])
	}
	got, ok := door["enum"].([]any)
	if !ok {
		t.Fatalf("door has no enum list: %#v", door)
	}
	want := []any{"JOIN_DOOR_OPEN", "JOIN_DOOR_CLOSED"}
	if len(got) != len(want) {
		t.Fatalf("enum = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("enum = %v, want %v", got, want)
		}
	}
}

// VTT-265
func TestMoveTokenReasonSaysOnlyTheDMAndTheAgentReadIt(t *testing.T) {
	tool := findTool(t, "move_token")
	props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	prop, ok := props["reason"].(map[string]any)
	if !ok {
		t.Fatalf("move_token properties[\"reason\"] missing or not an object: %#v", props["reason"])
	}
	desc, _ := prop["description"].(string)
	for _, want := range []string{"Optional", "Only the DM and the agent read it", "At most 256 bytes"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("move_token reason description = %q, want it to contain %q", desc, want)
		}
	}
}

// VTT-437
func TestUseAbilitySaysItsTargetsAreActors(t *testing.T) {
	tool := findTool(t, "use_ability")
	props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	prop, ok := props["targetIds"].(map[string]any)
	if !ok {
		t.Fatalf("use_ability properties[\"targetIds\"] missing or not an object: %#v", props["targetIds"])
	}
	desc, _ := prop["description"].(string)
	for _, want := range []string{"ACTOR ids", "never a token's id", "names no actor is refused"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("use_ability targetIds description = %q, want it to contain %q", desc, want)
		}
	}
}

// VTT-276
func TestAddActorAndStartSessionStateTheNameBound(t *testing.T) {
	props := func(tool map[string]any) map[string]any {
		return tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	}
	actor, ok := props(findTool(t, "add_actor"))["actor"].(map[string]any)
	if !ok {
		t.Fatal("add_actor has no actor property")
	}
	for tool, prop := range map[string]any{
		"add_actor":     actor["properties"].(map[string]any)["name"],
		"start_session": props(findTool(t, "start_session"))["name"],
	} {
		p, ok := prop.(map[string]any)
		if !ok {
			t.Fatalf("%s has no name property: %#v", tool, prop)
		}
		if desc, _ := p["description"].(string); !strings.Contains(desc, "At most 256 bytes") {
			t.Fatalf("%s name description = %q, want it to state the bound", tool, desc)
		}
	}
}

// VTT-281
func TestAddActorAndPlaceTokenStateTheIDBound(t *testing.T) {
	props := func(tool map[string]any) map[string]any {
		return tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	}
	actor, ok := props(findTool(t, "add_actor"))["actor"].(map[string]any)
	if !ok {
		t.Fatal("add_actor has no actor property")
	}
	for tool, prop := range map[string]any{
		"add_actor":   actor["properties"].(map[string]any)["actorId"],
		"place_token": props(findTool(t, "place_token"))["tokenId"],
	} {
		p, ok := prop.(map[string]any)
		if !ok {
			t.Fatalf("%s has no id property: %#v", tool, prop)
		}
		if desc, _ := p["description"].(string); !strings.Contains(desc, "At most 128 bytes") {
			t.Fatalf("%s id description = %q, want it to state the bound", tool, desc)
		}
	}
}

// VTT-296
func TestAddActorStatesTheBoundOnItsModuleAndKeys(t *testing.T) {
	actor, ok := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	if !ok {
		t.Fatal("add_actor has no actor property")
	}
	props := actor["properties"].(map[string]any)
	for _, field := range []string{"moduleId", "attributes", "resources"} {
		p, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("add_actor has no %s property", field)
		}
		if desc, _ := p["description"].(string); !strings.Contains(desc, "At most 128 bytes") {
			t.Fatalf("add_actor %s description = %q, want it to state the bound", field, desc)
		}
	}
}

// VTT-674
func TestAddActorRequiresAResourcesCurrentAndNotItsMax(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	pool, ok := actor["properties"].(map[string]any)["resources"].(map[string]any)["additionalProperties"].(map[string]any)
	if !ok {
		t.Fatal("add_actor's resources hold no schema for a resource")
	}
	if got, want := pool["required"], []any{"current"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a resource's required = %v, want %v", got, want)
	}
}

// VTT-680
func TestAddActorSaysWhatItRefusesInASheet(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	props := actor["properties"].(map[string]any)
	for field, wants := range map[string][]string{
		"attributes": {"get_ruleset", "does not declare", "declares as a resource"},
		"resources":  {"get_ruleset", "does not declare", "declares as a number", "current is null or left out"},
	} {
		desc, _ := props[field].(map[string]any)["description"].(string)
		for _, want := range wants {
			if !strings.Contains(desc, want) {
				t.Errorf("add_actor's %s description = %q, want it to say %q", field, desc, want)
			}
		}
	}
	pool := props["resources"].(map[string]any)["additionalProperties"].(map[string]any)["properties"].(map[string]any)
	for field, want := range map[string]string{"current": "0 included", "max": "it has none"} {
		if desc, _ := pool[field].(map[string]any)["description"].(string); !strings.Contains(desc, want) {
			t.Errorf("a resource's %s description = %q, want it to say %q", field, desc, want)
		}
	}
}

// VTT-1119
func TestAddActorSaysASheetHoldsAnAbilityAsAReference(t *testing.T) {
	props := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)["properties"].(map[string]any)
	refs, _ := props["references"].(map[string]any)["description"].(string)
	for _, want := range []string{"references to catalogue entries and abilities",
		"A sheet holds an ability as a reference in a place that holds abilities (get_ruleset's places), naming the ability by its id in the served ruleset as its entryId",
		"or, in a place that holds abilities, an ability the ruleset does not hold"} {
		if !strings.Contains(refs, want) {
			t.Errorf("add_actor's references description = %q, want it to say %q", refs, want)
		}
	}
}

// VTT-1145
func TestAddActorSaysAnActorUsesOnlyTheAbilitiesItsSheetHoldsByReference(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	desc, _ := actor["properties"].(map[string]any)["references"].(map[string]any)["description"].(string)
	for _, want := range []string{
		"use_ability refuses an actor any ability its sheet holds by no reference, so an actor holding none can use none until one is added",
		"add_reference and remove_reference change them in play",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("add_actor's references description = %q, want it to say %q", desc, want)
		}
	}
}

// VTT-1205
func TestAddActorSaysADerivedValueIsComputedAndNeverSetOnASheet(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	for _, field := range []string{"attributes", "resources"} {
		desc, _ := actor["properties"].(map[string]any)[field].(map[string]any)["description"].(string)
		for _, want := range []string{
			"A derived property's value is computed and is never set on a sheet",
			"with a ruleset served, a key it declares as derived refuses the whole command",
		} {
			if !strings.Contains(desc, want) {
				t.Errorf("add_actor's %s description = %q, want it to say %q", field, desc, want)
			}
		}
	}
}

// VTT-1108
func TestUseAbilitySaysAUseTheSheetDoesNotHoldByReferenceIsRefusedAndWhatItsReferenceRefuses(t *testing.T) {
	desc, _ := findTool(t, "use_ability")["description"].(string)
	for _, want := range []string{
		"the acting actor's sheet holds by reference, in a place that holds abilities",
		"A use of an ability the sheet does not hold by reference is refused, whatever your role",
		"names, as referenceId, the reference on the sheet it goes through, whose entry is that item",
		"naming no reference, a reference the sheet does not hold, one in another place than the ability draws from, " +
			"or one whose entry is of another form than it draws",
		"a reference named for an ability that draws none",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("use_ability's description = %q, want it to say %q", desc, want)
		}
	}
	for _, gone := range []string{"abilityIds", "sheet names"} {
		if strings.Contains(desc, gone) {
			t.Errorf("use_ability's description = %q, still saying %q", desc, gone)
		}
	}
	props := findTool(t, "use_ability")["inputSchema"].(map[string]any)["properties"].(map[string]any)
	targets, _ := props["targetIds"].(map[string]any)["description"].(string)
	if want := "within the ability's range, which for an ability whose range is its item's is the value that " +
		"item holds"; !strings.Contains(targets, want) {
		t.Errorf("use_ability targetIds description = %q, want it to say %q", targets, want)
	}
}

// TestPlaceTokenOffersTheFourTextsAsOptional pins place_token's required list
// to the four of a bare placement, and has each text say who is sent it.
func TestPlaceTokenOffersTheFourTextsAsOptional(t *testing.T) {
	schema := findTool(t, "place_token")["inputSchema"].(map[string]any)
	want := []any{"tokenId", "sceneId", "actorId", "position"}
	if got := schema["required"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("place_token required = %v, want %v", got, want)
	}
	props := schema["properties"].(map[string]any)
	for field, wants := range map[string][]string{
		"name":    {"Optional", "every participant whose watched character"},
		"notes":   {"Optional", "what they are told of it"},
		"gmName":  {"Optional", "no player or spectator is ever sent it"},
		"gmNotes": {"Optional", "no player or spectator is ever sent it"},
	} {
		p, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("place_token has no %s property", field)
		}
		desc, _ := p["description"].(string)
		for _, w := range wants {
			if !strings.Contains(desc, w) {
				t.Fatalf("place_token %s description = %q, want it to contain %q", field, desc, w)
			}
		}
	}
}

// TestDescribeTokenStatesAllFourAtOnce pins describe_token's whole-description
// shape: every field required, and an empty one said to clear.
func TestDescribeTokenStatesAllFourAtOnce(t *testing.T) {
	tool := findTool(t, "describe_token")
	want := []any{"tokenId", "name", "notes", "gmName", "gmNotes"}
	if got := tool["inputSchema"].(map[string]any)["required"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("describe_token required = %v, want %v", got, want)
	}
	desc, _ := tool["description"].(string)
	for _, w := range []string{"all four at once", "a field sent empty is cleared", "DM/agent only"} {
		if !strings.Contains(desc, w) {
			t.Fatalf("describe_token description = %q, want it to contain %q", desc, w)
		}
	}
}

// TestUseAbilitySaysAPlayersTargetMustBeSeen pins the sight gate's sentence in
// use_ability's targetIds doc.
func TestUseAbilitySaysAPlayersTargetMustBeSeen(t *testing.T) {
	props := findTool(t, "use_ability")["inputSchema"].(map[string]any)["properties"].(map[string]any)
	desc, _ := props["targetIds"].(map[string]any)["description"].(string)
	for _, w := range []string{"A player's every target must be an actor the character judging their moves sees", "exactly as an id that names no actor is"} {
		if !strings.Contains(desc, w) {
			t.Fatalf("use_ability targetIds description = %q, want it to contain %q", desc, w)
		}
	}
}

// VTT-1092
func TestUseAbilityDocumentsItsReferenceAndDoesNotRequireIt(t *testing.T) {
	schema := findTool(t, "use_ability")["inputSchema"].(map[string]any)
	if got, want := schema["required"], []any{"actorId", "abilityId", "targetIds"}; !reflect.DeepEqual(got, want) {
		t.Errorf("use_ability required = %v, want %v", got, want)
	}
	prop, _ := schema["properties"].(map[string]any)["referenceId"].(map[string]any)
	if prop["type"] != "string" {
		t.Fatalf("use_ability referenceId = %v, want a string", prop)
	}
	desc, _ := prop["description"].(string)
	for _, want := range []string{
		"Optional. Only for an ability that draws an item",
		"the id of the reference on the acting actor's sheet whose entry is that item",
		"Leave it out for an ability that draws none",
		"through a reference the sheet does not hold",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("use_ability referenceId description = %q, want it to say %q", desc, want)
		}
	}
}

// VTT-1146
func TestAddActorSaysASpentResourceIsHeldExactlyWhileAnAbilitySpendingItIsHeldByReference(t *testing.T) {
	props := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)["properties"].(map[string]any)
	for field, want := range map[string]string{
		"references": "With a ruleset served, an actor holding by reference a limited ability without the resource it spends refuses the whole command: give the actor that resource too",
		"resources":  "with a ruleset served, so does a resource some ability of the ruleset spends while no ability the actor holds by reference spends it",
	} {
		if desc, _ := props[field].(map[string]any)["description"].(string); !strings.Contains(desc, want) {
			t.Errorf("add_actor's %s description = %q, want it to say %q", field, desc, want)
		}
	}
}

// VTT-877
func TestTheDoorToolsOfferAnActorWithoutRequiringIt(t *testing.T) {
	for _, name := range []string{"open_door", "close_door"} {
		schema := findTool(t, name)["inputSchema"].(map[string]any)
		if got, want := schema["required"], []any{"sceneId", "at"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s required = %v, want %v", name, got, want)
		}
		if _, ok := schema["properties"].(map[string]any)["actorId"].(map[string]any); !ok {
			t.Errorf("%s has no actorId property", name)
		}
	}
}

// VTT-878
func TestTheDoorToolsSayWhomTheirActorMayName(t *testing.T) {
	for name, verb := range map[string]string{"open_door": "opens", "close_door": "closes"} {
		tool := findTool(t, name)
		desc, _ := tool["description"].(string)
		if strings.Contains(desc, "Story") {
			t.Errorf("%s description = %q, which promises a Story line no row holds", name, desc)
		}
		for _, want := range []string{"actorId names the actor that " + verb + " it", "any actor the campaign holds, or none",
			"An actor the campaign does not hold is refused"} {
			if !strings.Contains(desc, want) {
				t.Errorf("%s description = %q, want it to contain %q", name, desc, want)
			}
		}
		props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
		actorID, ok := props["actorId"].(map[string]any)
		if !ok {
			t.Fatalf("%s has no actorId property", name)
		}
		doc, _ := actorID["description"].(string)
		for _, want := range []string{"Optional; omit for none", "any actor the campaign holds, wherever its tokens stand",
			"An actor the campaign does not hold refuses the command"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s actorId description = %q, want it to contain %q", name, doc, want)
			}
		}
	}
}

// VTT-1014
func TestAddActorSaysAKeyACatalogueFormListsIsRefusedOnASheet(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	desc, _ := actor["properties"].(map[string]any)["attributes"].(map[string]any)["description"].(string)
	var sentence string
	for _, s := range strings.Split(desc, ". ") {
		if strings.Contains(s, "a key a catalogue form lists") {
			sentence = s
		}
	}
	if sentence == "" {
		t.Fatalf("add_actor's attributes description = %q, want a sentence naming a key a catalogue form lists", desc)
	}
	for _, want := range []string{"With a ruleset served", "refuses the whole command", "never a sheet's"} {
		if !strings.Contains(sentence, want) {
			t.Errorf("add_actor's sentence on a key a form lists = %q, want it to say %q", sentence, want)
		}
	}
}

func TestAddActorSaysWhatASheetsReferencesAre(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	refs, ok := actor["properties"].(map[string]any)["references"].(map[string]any)
	if !ok {
		t.Fatal("add_actor's actor has no references property")
	}
	desc, _ := refs["description"].(string)
	for _, want := range []string{"Optional", "references to catalogue entries", "a reference id you give it",
		"two sheets may use one id", "its entry", "the place on the sheet", "its state", "get_ruleset"} {
		if !strings.Contains(desc, want) {
			t.Errorf("add_actor's references description = %q, want it to say %q", desc, want)
		}
	}
}

func TestAReferenceRequiresItsEntryAndItsPlaceAndNotItsState(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	refs, _ := actor["properties"].(map[string]any)["references"].(map[string]any)
	ref, ok := refs["additionalProperties"].(map[string]any)
	if !ok {
		t.Fatal("add_actor's references hold no schema for a reference")
	}
	if got, want := ref["required"], []any{"entryId", "place"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a reference's required = %v, want %v", got, want)
	}
	props := ref["properties"].(map[string]any)
	for field, want := range map[string]string{"entryId": "REQUIRED", "place": "REQUIRED", "state": "Optional"} {
		if desc, _ := props[field].(map[string]any)["description"].(string); !strings.HasPrefix(desc, want) {
			t.Errorf("a reference's %s description = %q, want it to begin %q", field, desc, want)
		}
	}
}

// VTT-1136
func TestAddActorSaysWhatAReferenceRefuses(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	desc, _ := actor["properties"].(map[string]any)["references"].(map[string]any)["description"].(string)
	for _, want := range []string{
		"With a ruleset served, a reference refuses the whole command when it names",
		"an entry the catalogue does not hold", "a place the ruleset does not declare",
		"an entry of a form its place does not hold", "no state in a place that names its states",
		"a state its place does not name", "any state in a place that names none",
		"no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, or a tally below 0",
		"an entry another reference names in the same place, unless that place holds copies",
		"A reference whose id is empty refuses the whole command, with a ruleset served or none",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("add_actor's references description = %q, want it to say %q", desc, want)
		}
	}
}

// VTT-1136
func TestTheReferenceToolsSayWhatTheyChangeWhatTheyRefuseAndWhoMayUseThem(t *testing.T) {
	told := "No player is sent a message of a change to a reference to a catalogue entry"
	sees := "whoever is sent the sheet sees the change there."
	for name, wants := range map[string][]string{
		"add_reference": {"Add one reference to an actor's sheet", "under a reference id you give it",
			"or an ability, by its id in the served ruleset, in a place that holds abilities",
			"Only the sheet's references change", "Refused, appending nothing", "an actor the campaign does not hold",
			"a reference id the sheet holds already", "an empty reference id", "a reference left out",
			"with a ruleset served, an entry the catalogue does not hold", "a place the ruleset does not declare",
			"an entry of a form its place does not hold",
			"in a place that holds abilities, an ability the ruleset does not hold",
			"no state in a place that names its states",
			"a state its place does not name", "any state in a place that names none",
			"no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, a tally below 0",
			"an entry another of the sheet's references names in the same place, unless that place holds copies",
			"a resource under resources the referenced ability does not spend, any for an entry or for an ability " +
				"that spends none", "a resource the sheet already holds",
			"an ability added without the value of a resource it spends that the sheet does not hold",
			"with no ruleset served, any resources, and nothing else: the entry, the place, the state and the tally are not read"},
		"change_reference": {"Move a reference on an actor's sheet to a place, or set its state in the place it is in",
			"send the place, the state and the item's own number whole", "the place and the number even when they stay",
			"The reference keeps its entry: to make it name another entry, remove it and add one",
			"Only that reference's place, state and number change", "Refused, appending nothing",
			"an actor the campaign does not hold", "a reference id the sheet does not hold",
			"with a ruleset served, a place the ruleset does not declare", "a place that does not hold the entry's form",
			"no state in a place that names its states", "a state its place does not name",
			"any state in a place that names none",
			"no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, a tally below 0",
			"a place that holds an entry once and holds the reference's entry already under another reference id",
			"with no ruleset served, nothing else: the place, the state and the tally are not read",
			"with a ruleset served a change cannot add or remove an ability",
			"nor of any other change this tool makes"},
		"remove_reference": {"Take one reference off an actor's sheet", "Only the sheet's references change",
			"Refused, appending nothing, with a ruleset served or none", "an actor the campaign does not hold",
			"a reference id the sheet does not hold", "nothing else is read for a refusal"},
	} {
		desc, _ := findTool(t, name)["description"].(string)
		for _, want := range append(wants, told, sees, "DM/agent only.") {
			if !strings.Contains(desc, want) {
				t.Errorf("%s's description = %q, want it to say %q", name, desc, want)
			}
		}
	}
}

func TestTheReferenceToolsRequireWhatTheyCannotDoWithout(t *testing.T) {
	for name, want := range map[string][]any{
		"add_reference":    {"actorId", "referenceId", "reference"},
		"change_reference": {"actorId", "referenceId", "place"},
		"remove_reference": {"actorId", "referenceId"},
	} {
		schema := findTool(t, name)["inputSchema"].(map[string]any)
		if got := schema["required"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s required = %v, want %v", name, got, want)
		}
		props := schema["properties"].(map[string]any)
		if desc, _ := props["actorId"].(map[string]any)["description"].(string); desc != "The id of the actor whose sheet changes." {
			t.Errorf("%s's actorId description = %q", name, desc)
		}
	}
	change := findTool(t, "change_reference")["inputSchema"].(map[string]any)["properties"].(map[string]any)
	for field, want := range map[string]string{"place": "REQUIRED", "state": "Optional"} {
		if desc, _ := change[field].(map[string]any)["description"].(string); !strings.HasPrefix(desc, want) {
			t.Errorf("change_reference's %s description = %q, want it to begin %q", field, desc, want)
		}
	}
	ref := findTool(t, "add_reference")["inputSchema"].(map[string]any)["properties"].(map[string]any)["reference"].(map[string]any)
	if got, want := ref["required"], []any{"entryId", "place"}; !reflect.DeepEqual(got, want) {
		t.Errorf("add_reference's reference required = %v, want %v", got, want)
	}
	if desc, _ := ref["properties"].(map[string]any)["state"].(map[string]any)["description"].(string); !strings.HasPrefix(desc, "Optional") {
		t.Errorf("add_reference's reference state description = %q, want it to begin %q", desc, "Optional")
	}
}

// VTT-1136
func TestAddAndRemoveReferenceSayHowAnAbilityComesAndGoesWithItsResource(t *testing.T) {
	told := "With a ruleset served, each player who controls the actor while it is a party member is told when " +
		"an ability is added or removed."
	for name, wants := range map[string][]string{
		"add_reference": {told, "nothing else about the actor changes",
			"An ability that spends a resource the sheet does not hold is added with that resource's value under " +
				"resources, its current required, 0 included, and its max and min optional: the sheet then holds that resource too",
			"with a ruleset served, remove_reference takes it with the ability when no other ability the sheet " +
				"holds by reference spends it"},
		"remove_reference": {told, "nothing else about the actor changes",
			"With a ruleset served, a reference to an ability takes with it the resource that ability spends, when " +
				"the sheet holds it and no ability the sheet still holds by reference spends it",
			"no other resource leaves, and with no ruleset served none does",
			"add_reference adds the ability again with that resource's value under resources"},
	} {
		desc, _ := findTool(t, name)["description"].(string)
		for _, want := range wants {
			if !strings.Contains(desc, want) {
				t.Errorf("%s's description = %q, want it to say %q", name, desc, want)
			}
		}
	}
	if desc, _ := findTool(t, "change_reference")["description"].(string); strings.Contains(desc, "is told") {
		t.Errorf("change_reference's description = %q, which tells a player of a change it cannot make", desc)
	}
}

// VTT-1138
func TestAddReferenceDocumentsItsResourcesAndDoesNotRequireThem(t *testing.T) {
	schema := findTool(t, "add_reference")["inputSchema"].(map[string]any)
	if got, want := schema["required"], []any{"actorId", "referenceId", "reference"}; !reflect.DeepEqual(got, want) {
		t.Errorf("add_reference required = %v, want %v", got, want)
	}
	res, ok := schema["properties"].(map[string]any)["resources"].(map[string]any)
	if !ok {
		t.Fatal("add_reference's schema holds no resources")
	}
	desc, _ := res["description"].(string)
	for _, want := range []string{"Optional. Only for a reference to an ability that spends a resource the sheet " +
		"does not hold, and then required", "with its current, 0 included, its max if it has one and its min",
		"Any other resource refuses the whole command", "so does any with no ruleset served",
		"a current null or left out"} {
		if !strings.Contains(desc, want) {
			t.Errorf("add_reference's resources description = %q, want it to say %q", desc, want)
		}
	}
	value, _ := res["additionalProperties"].(map[string]any)
	if got, want := value["required"], []any{"current"}; !reflect.DeepEqual(got, want) {
		t.Errorf("add_reference's resource requires %v, want %v", got, want)
	}
}

// VTT-1406, VTT-1412
func TestAddActorSaysHowASheetHoldsACategory(t *testing.T) {
	actor := findTool(t, "add_actor")["inputSchema"].(map[string]any)["properties"].(map[string]any)["actor"].(map[string]any)
	props := actor["properties"].(map[string]any)
	for field, wants := range map[string][]string{
		"categories": {"get_ruleset", "does not declare", "one of the values", "a key a catalogue form lists",
			"a sheet holds only the properties this actor has", "At most 128 bytes"},
		"perValue": {"get_ruleset", "does not declare", "one number for every value", "a key a catalogue form lists",
			"never as one number under attributes", "At most 128 bytes"},
	} {
		desc, _ := props[field].(map[string]any)["description"].(string)
		for _, want := range wants {
			if !strings.Contains(desc, want) {
				t.Errorf("add_actor's %s description = %q, want it to say %q", field, desc, want)
			}
		}
	}
	numbers := props["perValue"].(map[string]any)["additionalProperties"].(map[string]any)["properties"].(map[string]any)
	if desc, _ := numbers["numbers"].(map[string]any)["description"].(string); !strings.Contains(desc, "under the key of each value") {
		t.Errorf("a per-value property's numbers description = %q, want it to say how they are keyed", desc)
	}
}
