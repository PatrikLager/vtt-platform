# SPEC-007: The wire contract between server and client

## Status

Accepted. The schemas are authored as protobuf in `contract/vtt/v1/`, package
`vtt.v1`, as a buf module rooted at `contract/`. Generated output is committed
under `contract/gen/go` and `contract/gen/ts`, and the MCP tool definitions
under `contract/gen/tools`.

Held by `contract/contract_test.go`, `contract/roundtrip_test.go`,
`contract/events.test.ts` and the fixtures in `contract/testdata/`; that a
perch appends nothing, by `internal/gateway/server_visibility_test.go` and
`qa_seat_test.go` (VTT-184); that an empty set arrives with its flag, by
`TestQACNAnEmptySetSaysOnTheWireThatTheyControlNone` in
`internal/gateway/qa_controls_none_test.go`; the door commands' and events'
actor, by `TestOpenDoorCommandRoundTrip` and `TestDoorOpenedEnvelopeRoundTrip`
in `contract/roundtrip_test.go` and
`TestQADoorMessagesWriteActorIdOnTheWireAndOmitAnEmptyOne` in
`internal/gateway/qa_door_opener_test.go`, and its tools by
`TestTheDoorToolsOfferAnActorWithoutRequiringIt` and
`TestTheDoorToolsSayWhomTheirActorMayName` in `tools/toolgen/main_test.go`,
`tools/toolgen/qa_door_tools_test.go` and `qa_door_tool_texts_test.go`
(VTT-877, VTT-878); that a player's result names the
world event, by `TestThreeRoleExitScenarioOverLiveWebSockets` in
`internal/gateway/scenario_test.go`; the `upsert_note` tool's schema, by
`tools/toolgen/main_test.go` (VTT-232); that `add_actor`'s schema requires a
resource's `current` and not its `max`, by
`TestAddActorRequiresAResourcesCurrentAndNotItsMax` in the same file and by
`tools/toolgen/qa_add_actor_schema_test.go` (VTT-674); that the contract
holds no ability list, no give and no take, and reserves their numbers, by
`TestTheContractHoldsNoAbilityListOrItsEventsAndReservesTheirNumbers` and
`TestTheContractHoldsNoGiveOrTakeAndReservesTheirNumbers` in
`contract/contract_test.go` (VTT-1141, VTT-1102); a use naming its
reference, by `TestUseAbilityNamingAReferenceRoundTrips` in
`contract/roundtrip_test.go` and "a use_ability naming a reference
round-trips with it" in `contract/events.test.ts` (VTT-1091), and its tool
by `TestUseAbilityDocumentsItsReferenceAndDoesNotRequireIt` and
`TestUseAbilitySaysAUseTheSheetDoesNotHoldByReferenceIsRefusedAndWhatItsReferenceRefuses`
in `tools/toolgen/main_test.go` and by
`tools/toolgen/qa_use_ability_reference_test.go` (VTT-1092, VTT-1108); the
abilities a sheet holds by reference, in `add_actor`'s schema, by
`TestAddActorSaysASheetHoldsAnAbilityAsAReference` and
`TestAddActorSaysAnActorUsesOnlyTheAbilitiesItsSheetHoldsByReference` in
`tools/toolgen/main_test.go`, by
`tools/toolgen/qa_add_actor_abilities_doc_test.go`, and, for the texts
`vtt mcp` serves, by `cmd/vtt/qa_campaign_abilities_fit_test.go` and
`cmd/vtt/qa_use_unnamed_test.go` (VTT-1119, VTT-1145); the spend rule in
`add_actor`'s schema, by
`TestAddActorSaysASpentResourceIsHeldExactlyWhileAnAbilitySpendingItIsHeldByReference`
in `tools/toolgen/main_test.go` and
`TestQASFAddActorToolSaysWhatTheSpendRuleRefuses` in
`cmd/vtt/qa_serve_spend_test.go` (VTT-1146); the resource events, by
`TestResourceAddedEnvelopeRoundTrip` and
`TestResourceRemovedEnvelopeRoundTrip` in `contract/roundtrip_test.go`, and
the batches of an addition and a removal of an ability that carry them, by
`internal/gateway/reference_resource_internal_test.go` (VTT-1149,
VTT-1150); the abilities a set carries, by
`TestServerFrameWatchableChangedWithAbilityIdsRoundTrip` in
`contract/roundtrip_test.go` and by
`internal/gateway/qa_watchable_abilities_test.go`; a token's
texts, the rewrite and an ability's outcomes, by
`TestTokenPlacedWithTextEnvelopeRoundTrip`,
`TestTokenDescribedEnvelopeRoundTrip`, `TestDescribeTokenCommandRoundTrip`,
`TestAbilityUsedWithOutcomesEnvelopeRoundTrip` and
`TestAbilityUsedWithOperandsEnvelopeRoundTrip` in
`contract/roundtrip_test.go`, and their tools by
`TestPlaceTokenOffersTheFourTextsAsOptional`,
`TestDescribeTokenStatesAllFourAtOnce` and
`TestUseAbilitySaysAPlayersTargetMustBeSeen` in `tools/toolgen/main_test.go`;
whom a line speaks as, by `TestAddNarrationCommandRoundTrip`,
`TestAddNarrationOutOfCharacterCommandRoundTrip`,
`TestNarrationOutOfCharacterEnvelopeRoundTrip` in `contract/roundtrip_test.go`,
that a `NarrationAdded` carries no actor id, is not proto3 `optional` and
reads as in character without field 5 by `TestQANarrEventHasNoActorId`,
`TestQANarrNewFieldsAreNotProto3Optional` and
`TestQANarrOldMessagesDecodeAsNotOutOfCharacter` there and "qaNarr: the
event has no actor id" in `contract/qa-narration-fields.test.ts` (VTT-505);
and its tool by `TestAddNarrationRequiredOverrideReplacesDerivedList` and
`TestAddNarrationFieldDocsNameOptionalFieldsAgainstFabrication`;
`remove_participant`, by `TestRemoveParticipantCommandRoundTrip` in
`contract/roundtrip_test.go`, its tool by
`TestRemoveParticipantSaysItIsPermanentAndTakesTheirActors` (VTT-567), and
its batch by `TestARemovalRevokesEveryControlTheParticipantHolds` and
`TestARemovalOfSomebodyWhoControlsNothingAppendsNothing` in
`internal/gateway/remove_participant_test.go`; whom a whisper is to and from,
by `TestAddWhisperCommandRoundTrip` and `TestWhisperAddedEnvelopeRoundTrip` in
`contract/roundtrip_test.go`, and its tool by
`TestAddWhisperSaysWhomItReachesAndHowToAnswer` (VTT-591); the ruleset the
log names, by `TestRulesetNamedEnvelopeRoundTrip` in
`contract/roundtrip_test.go`, and the batch of a removal of an ability
opening with it, by
`TestARemovalOfAnAbilityNamesTheServedRulesetFirstWhenTheLogNamesNoneOrAnother`
in `internal/gateway/reference_resource_internal_test.go` (VTT-1133); a
sheet's
references, by `TestActorWithReferencesRoundTrip`,
`TestReferenceAddedEnvelopeRoundTrip`,
`TestReferenceRemovedEnvelopeRoundTrip` and
`TestReferenceChangedEnvelopeRoundTrip` in `contract/roundtrip_test.go` and
by `contract/qa_reference_roundtrip_test.go` (VTT-1027), their tools' texts
by `TestAddActorSaysWhatASheetsReferencesAre`,
`TestAddActorSaysWhatAReferenceRefuses`,
`TestTheReferenceToolsSayWhatTheyChangeWhatTheyRefuseAndWhoMayUseThem` and
`TestAddAndRemoveReferenceSayHowAnAbilityComesAndGoesWithItsResource` in
`tools/toolgen/main_test.go` and by
`internal/gateway/qa_reference_commands_test.go` (VTT-1136), what the tools
require by `TestAReferenceRequiresItsEntryAndItsPlaceAndNotItsState`,
`TestTheReferenceToolsRequireWhatTheyCannotDoWithout` and
`TestAddReferenceDocumentsItsResourcesAndDoesNotRequireThem` there
(VTT-1138), and what they send by `internal/mcp/reference_tools_test.go`,
`TestAddReferenceArgumentsRefuseACurrentWithNoValueNamingTheActor` in
`internal/mcp/resource_current_internal_test.go` (VTT-1137),
`cmd/vtt/mcp_reference_change_e2e_test.go` and
`cmd/vtt/mcp_reference_resource_e2e_test.go`; and that `add_actor`'s
`attributes` says a key a catalogue form lists is refused, by
`TestAddActorSaysAKeyACatalogueFormListsIsRefusedOnASheet` in
`tools/toolgen/main_test.go` and by
`internal/mcp/qa_item_value_description_test.go` (VTT-1014).
Gated by `task check:drift` and `task check:breaking`, both inside `task
check`.

Both generator plugins are local, run through `buf.gen.yaml`, and pinned
outside it: `protoc-gen-go` by go.mod's tool directive, `protoc-gen-es` by
package.json and bun.lock. `ClientCommand.command` holds no arm numbered
11, 16, 37 or 38, and `Envelope.payload` none numbered 17, 36 or 37;
`ClientCommand` reserves 37 and 38 and `Envelope` 36 and 37, and `Actor`
reserves 10, each by number and with no name, and no `reserved` statement
marks 11, 16 or 17 (Evolution, below).

What a client holds and offers, its window included, is SPEC-022's.

THIS RECORD IS WHERE THE WIRE CONVENTIONS LIVE. `contract/README.md` points
here, and the proto files keep only what warns whoever edits the line. ADR-007
is frozen and holds the road to the decision — the three formats compared, the
scorecard, and why protobuf was chosen.

## Principles served

Principles 2, 5, 14 and 33 of `docs/blueprint.md`:

- **2.** The contract offers no command that retracts or rewrites what the log
  already holds.
- **5.** Evolution is by addition only, held by `check:breaking` from the day
  `contract/RELEASED` exists; until then a removal is reported and allowed,
  and the number of what is removed is reserved (Evolution, below).
- **14.** Choosing whose eyes to look through, `set_viewpoint`, appends
  nothing.
- **33.** The WebSocket's commands, events and frames, and the MCP tools
  generated from them, come from the one set of schemas; the HTTP read surface
  (SPEC-012) and the tools `GoRegisteredToolNames` lists are described apart
  from it.

## How it works

**Protobuf is the single authored source of truth.** `.proto` files under
`contract/` are authored; Go, TypeScript and the MCP tool definitions are
generated from them and committed. A consumer never authors a type that
crosses the boundary. The files sit under `contract/vtt/v1/` because buf's
`PACKAGE_DIRECTORY_MATCH` lint rule requires the package path in the directory
path.

### The wire conventions a consumer must know

**int64 serializes as a JSON string.** `Envelope.sequence` is `"42"`, not `42`.
Generated consumers handle it; hand-rolled ones must.

**The event envelope has no `type` field.** The `oneof payload` inlines one key
per variant — `{"tokenMoved": {...}}`. Generated consumers get compiler-checked
discrimination: a Go type switch, a TypeScript `case`/`value` pair. Hand-rolled
consumers switch on presence of one key among N. `contract/testdata/` holds the
executable form.

**`Actor.module_data` is an opaque `google.protobuf.Struct`.** The contract
never inspects it. Rule modules own its shape and validate it with their own
content schemas. Go access walks `structpb.Value`.

**proto3 `optional` is the optionality annotation.** A field marked `optional`
is an optional parameter in the derived MCP tool; an unannotated field is
required. proto3 cannot express caller-facing optionality on its own, so this
annotation is what `tools/toolgen` reads, unless its manifest replaces a
message's `required` list for one tool, wherever that tool's schema reaches the
message (`fieldOverride.requiredOverride`). `add_actor`'s `vtt.v1.Resource`
requires `current` alone, so a resource's `max` may be left out for none
(VTT-674) and its `min` for 0, in `add_actor` and `add_reference`.
`referenceOverride` makes a `vtt.v1.Reference` require `entryId` and `place`
alone, in `add_actor` and `add_reference`, and `change_reference` requires
`actorId`, `referenceId` and `place`, so a reference's `state` and `tally` may
be left out for none; the descriptions say when a ruleset served requires them.
`use_ability` requires `actorId`, `abilityId` and `targetIds`, so `referenceId`
may be left out (VTT-1092), and `add_reference` requires `actorId`,
`referenceId` and `reference`, so `resources` may be left out (VTT-1138).

### A token's texts and an ability's outcomes

`PlaceToken` and `TokenPlaced` carry a token's `name`, `notes`, `gm_name` and
`gm_notes` (fields 5 to 8). The name and notes are what a player or a
spectator whose character sees the token is told it is, and told of it; the GM
name and GM notes are sent to the DM and the agent alone (SPEC-016, by the
owner's rulings A-6, B-5 and K-1 of 2026-10-22). `place_token`'s tool keeps
the four optional, and none is bounded in bytes (SPEC-018).

`DescribeToken` and `TokenDescribed`, arm 34 of `ClientCommand.command` and of
`Envelope.payload`, rewrite a placed token's four texts at once, each with the
value it carries, so an empty one clears its text (VTT-479; "Ja, ett eget
kommando", the owner's ruling of 2026-10-24). An omitted text and an emptied
one are the same bytes, so `describe_token`'s tool requires all five fields.

`AbilityUsed.outcomes` (field 6) holds one `Outcome` for each `outcome` step a
use ran, in the order run: the target it was run for, the label the step's name
holds and the number it was stated from, and nothing of what that number was
compared with (VTT-1344). A use that runs no such step carries none.
`outcome_summary` is written beside it from the same outcomes: for each target
in the use's order and then each actor chosen by a reply that the use did not
name, joined by `; `, `<ability> on <target>: <label>, rolled <number>` for
each outcome stated for it, or `<ability> on <target>` for a target with none,
the ability by its display name and the target by its id. It holds nothing of
what a number was compared with (VTT-1486, by the owner's ruling of
2026-12-27).

`AbilityUsed` also records how each total was reached. A `Roll` carries `sides`
(field 4), the size of the die that showed each of its `results`; `target_id`
(field 5), the target it was made for, empty for one made outside a lap that
has a target (SPEC-032); `operands` (field 6); and `readings` (field 7), one
`Reading` for each reading of its dice a step made: its `expression` as the
ruleset wrote it with a call's values spliced in, its `value`, the `target_id`
of the lap it was made in, empty outside a lap that has a target, and the
`operands` its condition read. An `Operand` is one value an expression read:
its `scope` (the caster's sheet, the target's or the item's, or none of them
for a number an earlier step of the use bound and for the label a lookup's key
was given by), its `kind` (a number, a resource's current value or its maximum,
a category, or none for such a bound number and such a label), its `key`, its
`value` and, for a derived value alone, its `parts`, each a `name` and a
`value`. Its `word` (field 6) is the value a category held, the value a number
written per value of a category was read for, or the label a lookup's key was
given by, and its `word_scope` (field 7) is the scope that word was read from
when a category read gave it, and none otherwise. `compared` (field 7) holds a
`Roll` for each number a `let` step bound, for each number a `compare` step
compared against and for each category a `compare` step read, none of them with
a die. `reference_id` (field 8) and `entry_id` (field 9) name the reference a
use drew and the catalogue entry it named, both empty for an ability that draws
none. `lookups` (field 10) holds one `Lookup` for each `lookup` step a use ran,
in the order run (VTT-1419): its `chart`, its `keys`, its `word`, its
`numbers`, each a `name` and a `value`, every number of the answer in the
chart's order, and its `target_id`, the lap's target, empty outside a lap. A
`Key` carries its `name`, its `number` for a number key and its `word` for any
other, and the `operands` it read, in the order read. Which step of a use
writes what in `rolls`, `outcomes` and `compared` is SPEC-032's, what a
`lookup` step writes SPEC-034's, what `Resolve` writes of the reference is
SPEC-028's, and what a player or a spectator is sent of them is SPEC-016's.

A use that asked carries `use_id` (field 11), the id every entry of it shares,
and `chosen_target_ids` (field 12), each actor chosen by a reply, in the order
chosen; both are empty for a use that asked nothing. `untold_actor_ids` (field
13) names the actors whose own logs are not told of the use, for an ability
that goes unnoticed; the projection reads it and clears it from every copy a
log is sent (SPEC-016).

### A use that asks

`UseAsked`, `UseReplied`, `UseBrokenOff` and `QuestionClosed`, arms 47 to 50 of
`Envelope.payload`, are the life of a question (SPEC-035); the last is the
projection's alone. `UseAsked` carries `use_id` (field 1), `so_far` (field 2),
an `AbilityUsed` holding who uses what on whom, every roll so far and each
actor chosen, and no comparison, outcome or lookup, `given` (field 3), each
reply so far, and `question` (field 4). `UseReplied` carries `use_id`, `given`
and `untold_actor_ids` (field 3), as the use's, and the other two `use_id`.

A `Question` carries its `ordinal`, its `name`, empty for several options, its
`kind`, its `wording`, `asked_actor_id`, empty for one asked of the DM, the
`options` offered and no other, each a `label`, a `name` and, where it has one,
a `cost`, `conditions`, the operands every option's condition read, `budget`,
`at_least` and `at_most`, `target_ids`, the actors offered, `about_target_id`,
the lap's target, `aims_at_enemy`, and, for an item, `sheet_actor_id` (field
14), whose sheet holds the items, and `items` (field 15), each a
`reference_id`, an `entry_id`, a `name` and a `place`. A cost, a budget and a
bound is a `Figure`: a `value` and the operands it was worked out from.

`ReplyToQuestion` and `BreakOffUse`, arms 45 and 46 of `ClientCommand.command`,
name the use, and a reply its `given`: the question's `ordinal` and the one of
`option`, `options`, `number`, `target_id`, `text` and `reference_id` its kind
asks for. `Given` is flat, with no `oneof`, since a tool requires every member
of one. Its `name` and `chosen_names` are the server's to write (VTT-1482).
`reply_to_question`'s tool says which field each kind takes, and `get_state`'s
which number stands for each kind (VTT-1484).

A `Resource` carries `current`, `max` and `min` (field 3), the value a change
stops at going down. `ResourceChanged` carries the `delta` asked and the
`new_value` it came to, and `changed` (field 6), what the value moved by, which
both folds check where it is stated (VTT-1494); a use states it on every change
it makes, and a correction of sight on none. `buffer_of` (field 7) is the key
of the resource this one was taken for, and `spilled_from` (field 8) the key of
the one whose rest this is, each empty for neither (SPEC-032).

### The abilities a sheet holds

`Actor` carries no list of abilities: a sheet holds an ability as a
reference in a place that holds abilities, naming the ability by its id in
the reference's `entry_id` (SPEC-028). An `add_actor` carries a sheet's
abilities among its references, and in play `add_reference` and
`remove_reference` add and remove them (below); with a ruleset served, a
`change_reference` cannot (SPEC-028). Where a sheet's abilities are read
against the ruleset, and what a use, a read of the ruleset and the panel
make of them, are SPEC-025's, SPEC-028's, SPEC-013's, SPEC-012's and
SPEC-022's.

`add_actor`'s tool documents, under `references`, that a sheet holds an
ability as a reference in a place that holds abilities, naming the ability
by its id in the served ruleset as its `entryId`, and that with a ruleset
served such a reference naming an ability the ruleset does not hold refuses
the whole command (VTT-1119); that `use_ability` refuses an actor any
ability its sheet holds by no reference, so an actor holding none can use
none until one is added, and that `add_reference` and `remove_reference`
change them in play (VTT-1145); and, with a ruleset served, that an actor
holding by reference a limited ability without the resource it spends
refuses the whole command, as its `resources` says of a resource some
ability of the ruleset spends while no ability the actor holds by reference
spends it (VTT-1146).

### A use and the reference it goes through

`UseAbility` carries `actor_id` (field 1), `ability_id` (field 2),
`target_ids` (field 3) and `reference_id` (field 4): the id of the
reference on the actor's sheet whose entry is the item the ability draws,
empty for an ability that draws none. What a use of each refuses, and how
a use reads the reference's entry, are SPEC-028's and SPEC-013's;
the `AbilityUsed` names the same reference in its own `reference_id`
(above). `use_ability`'s tool says it uses an
ability the acting actor's sheet holds by reference, in a place that holds
abilities, that a use of any other is refused whatever the caller's role,
that a use of an ability that draws an item names as `referenceId` the
reference it goes through, and what is refused of that reference, appending
nothing (VTT-1108); it documents `referenceId` as only for an ability that
draws an item, and does not require it (VTT-1092).

### A sheet's references

`Actor` carries `references` (field 11), a `map<string, Reference>` keyed by
each reference's id, and `Reference` carries `entry_id` (field 1), `place`
(field 2), `state` (field 3) and `tally` (field 4), the item's own number,
`optional` so that 0 is told apart from none. `AddReference`, `RemoveReference`
and `ChangeReference`, arms 39, 40 and 41 of `ClientCommand.command`, and
`ReferenceAdded`, `ReferenceRemoved` and `ReferenceChanged`, arms 41, 42 and 43
of `Envelope.payload`, each carry an `actor_id` (field 1) and a `reference_id`
(field 2); an addition also carries a `reference` (field 3), and a change a
`place` (field 3), a `state` (field 4) and an `optional` `tally` (field 5), and
no entry. `AddReference` also carries `resources` (field 4), a `map<string,
Resource>` keyed as `Actor.resources` is: the resources an ability added
brings. `ResourceAdded` and `ResourceRemoved`, arms 38 and 39 of
`Envelope.payload`, each carry an `actor_id` (field 1) and a `resource` (field
2), the resource's name, and `ResourceAdded` a `value` (field 3), its current,
max and min. `ToEvent` (`internal/gateway/convert.go`) makes each reference
command its event, copying every field but an addition's `resources`, which
`ReferenceAdded` does not carry.

Each reference command appends one batch through `campaign.AppendBatch`.
`handleReferenceChange` appends an addition's `ReferenceAdded` and then
one `ResourceAdded` per resource it carries, in byte order of the names, at
the value it carries, and a change's `ReferenceChanged` alone.
`handleRemoveReference` appends the `ReferenceRemoved` in the batch
`removalBatch` makes: with a ruleset served, for a reference to an ability,
it opens with a `RulesetNamed` when SPEC-026 says one opens it (VTT-1133)
and ends with a `ResourceRemoved` of the resource SPEC-028 says leaves with
the ability (VTT-1132). Each event of a batch carries its own event id, one
time and the issuer's participant id and role, the reference event before
the resource event (VTT-1149), and the result carries the batch's first
sequence, the entry's when one opens it (VTT-1150). What a reference is,
where a sheet's references are read against the ruleset, and what each
command appends and refuses are SPEC-028's; who may send each,
SPEC-013's; what each event does to a sheet, SPEC-028's and SPEC-025's;
what a character log is sent of each, SPEC-016's; what a client holds and
shows of them, SPEC-022's.

`add_actor`'s tool documents `references` as optional: the sheet's references
to catalogue entries and abilities, each under a reference id the caller gives
it, the sheet's own, so two sheets may use one id, each naming its entry by its
id in the served ruleset's catalogue, the place on the sheet that holds it, its
state there and, where its form keeps one, its tally, and an ability as the
section above says. It says which references refuse the whole command with a
ruleset served, and that an empty reference id refuses it with a ruleset served
or none (VTT-1136). Its `attributes` says that, with a ruleset served, a key a
catalogue form lists refuses the whole command (VTT-1014).

### A sheet's categories

`Actor` carries `categories` (field 13), a `map<string, string>` from a
category property's key to the key of one of its values, and `per_value`
(field 14), a `map<string, PerValue>` keyed by the key of a number property
written per value of a category; a `PerValue` carries `numbers` (field 1), a
`map<string, int32>` from a value's key to its number. What a sheet may hold
in them is SPEC-025's, the bound on their keys and words SPEC-018's, and what
a player or a spectator is sent of them SPEC-016's. `add_actor`'s tool
documents `categories` and `perValue` as optional and says what each holds
and what of each refuses the whole command with a ruleset served
(`TestAddActorSaysHowASheetHoldsACategory` in `tools/toolgen/main_test.go`),
and its `attributes` says that a key the ruleset declares as a number written
per value of a category refuses the whole command, `perValue` holding those.

The `add_reference`, `change_reference` and `remove_reference` tools each say
what changes and that nothing else does, what each refuses with a ruleset
served and with none, appending nothing, that no player is sent a message of a
change to a reference to a catalogue entry and that whoever is sent the sheet
sees it there, and that each is the DM's and the agent's alone.
`add_reference`'s and `remove_reference`'s also say that, with a ruleset
served, each player who controls the actor while it is a party member is told
when an ability is added or removed, which `WatchableChanged` carries (below)
and SPEC-022's window shows; that an ability spending a resource the sheet does
not hold is added with that resource's value under `resources`, its current
required, 0 included, and its max and min optional; which resource leaves with
an ability removed; and that nothing else about the actor changes (VTT-1136).
`add_reference`'s `resources` says it is only for a reference to an ability
that spends a resource the sheet does not hold, and then required, and that any
other resource, any with no ruleset served, and a current null or left out
refuse the whole command; the MCP server refuses a current null or left out
before it sends any command, naming the actor and the key, and passes a current
of 0 (VTT-1137). `change_reference` says to send the place, the state and the
tally whole, the place and the tally even when they stay, that a reference
keeps its entry, so naming another entry is a removal and an addition, and that
with a ruleset served a change cannot add or remove an ability.

### The ruleset the log names

`RulesetNamed`, arm 40 of `Envelope.payload`, carries `ruleset_id`
(field 1), `version` (field 2) and `name` (field 3): a ruleset's id, its
version and its display name, as its manifest declares them (SPEC-024). No
command carries it: `commands.proto` names no `RulesetNamed`. The server
writes it first in the batch of a `use_ability` or of a `remove_reference`
of a reference to an ability, and into a character log's opening and
resume; when it is written, what the fold holds after it and who is sent
it are SPEC-026's, and the bounds on its fields SPEC-018's.

### Teams and stances

`Stance` is an enum of `STANCE_UNSPECIFIED` (0), `STANCE_ENEMY` (1),
`STANCE_NEUTRAL` (2) and `STANCE_ALLIED` (3). `TeamStance` carries `team_id`
(field 1) and `stance` (field 2). `TeamAdded`, arm 44 of `Envelope.payload`,
carries `team_id` (field 1), `name` (field 2) and `stances` (field 3), a
repeated `TeamStance`; `StanceChanged`, arm 45, carries `team_a` (field 1),
`team_b` (field 2) and `stance` (field 3); `ActorTeamChanged`, arm 46,
carries `actor_id` (field 1) and `team_id` (field 2). `Actor` carries
`team_id` (field 12). `AddTeam`, `SetStance` and `SetActorTeam`, arms 42, 43
and 44 of `ClientCommand.command`, carry the fields of the event each
becomes. None of these fields is proto3 `optional`, so an actor on no team
and an `ActorTeamChanged` to no team omit `team_id`. What the fold holds of
them and what is refused are SPEC-030's, who may issue the commands
SPEC-013's, and what a character log is sent SPEC-016's. The round trips
are held by `TestTeamAddedEnvelopeRoundTrip`,
`TestStanceChangedEnvelopeRoundTrip`,
`TestActorTeamChangedEnvelopeRoundTrip`, `TestAddTeamCommandRoundTrip`,
`TestSetStanceCommandRoundTrip`, `TestSetActorTeamCommandRoundTrip` and
`TestActorWithATeamRoundTrip` in `contract/roundtrip_test.go`.

### Whom a line speaks as

`AddNarration` carries `actor_id` (field 5), the party member a player's line
speaks as, and `out_of_character` (field 6); `NarrationAdded` carries
`out_of_character` (field 5) beside `as`. The server writes `as` for a
player's line in character, from the actor's name, and for any line out of
character, from the sender's display name; the DM's and the agent's line in
character keeps the `as` it gave (SPEC-013). The event carries no actor id
(VTT-505); `as` is the only speaker it names. None of the three fields is
proto3 `optional`, so a false mark is omitted, and a `NarrationAdded` without
field 5 reads as not out of character. `add_narration`'s tool
keeps every field but `text` optional, and its docs say what each seat sends.

### Whom a whisper is addressed to

`AddWhisper` and `WhisperAdded`, arm 36 of `ClientCommand.command` and arm 35
of `Envelope.payload`, carry a `text` (field 1), `to_actor_ids` (field 2) and
`from_actor_id` (field 3), and no `as` and no anchor. Which is set says the
direction: the DM's and the agent's whisper names the party members it is
for, a player's names the party member who whispers to the DM, and never both
(SPEC-013). Both name actors by id alone, so a whisper to a player is sent as
that player's party members (SPEC-022). The event carries the command's three
fields as they came; a character log's copy names only its own character
among `to_actor_ids` (SPEC-016). `add_whisper`'s tool requires `text` and
`toActorIds`, and says whom a whisper reaches and that a party member's
whisper to the DM is answered with `add_whisper`, never `add_narration`.

### Who works a door

`OpenDoor` and `CloseDoor`, arms 28 and 29 of `ClientCommand.command`, and
`DoorOpened` and `DoorClosed`, arms 28 and 29 of `Envelope.payload`, carry a
`scene_id` (field 1), a square `at` (field 2) and an `actor_id` (field 3), the
actor that opens or closes the door, a plain string that is empty for none and
not proto3 `optional`. The event carries the command's actor as it came
(VTT-503). A player's window names the character the player watches, and a
DM's and an agent's window none (SPEC-022); the server accepts any actor the
campaign holds, or none, and refuses one it does not hold (SPEC-013).
`open_door`'s and `close_door`'s tools require `sceneId` and `at` and not
`actorId` (VTT-877), and say that `actorId` names the actor that opens or
closes the door, any actor the campaign holds, or none, that a player's door
command needs a token of a character of theirs beside the door, and that an
actor the campaign does not hold is refused (VTT-878).

### The ordering contract

Frames are delivered in one order per connection, and events are ordered among
THEMSELVES by sequence, within one log; a player's or a spectator's run
restarts at each switch (below).

A `CommandResult` is NOT ordered against the `Envelope`s that same command
produced. The result is enqueued by the command loop and the events by the
broadcast pump — two independent producers. Either can arrive first, and which
one wins varies with load.

SO A CLIENT MUST NOT CORRELATE BY ARRIVAL POSITION. Correlate a result by its
`request_id` and events by their sequence; a result's `sequence` field names the
first world event that command produced, on every connection, a player's
included (the owner's ruling "Bara fönstret", 2026-10-19), and for a
`use_ability` or a `remove_reference` whose batch opens with a
`RulesetNamed` that is the entry's (SPEC-026). A player's or a
spectator's events are numbered by the character log they watch, so their
sequences are that log's and never the world's, and each later
`ViewpointChanged` restarts them at the new log's first entry. On a player's
connection, then, a result's `sequence` is a world sequence arriving among a
character log's sequences, and may equal the sequence of an unrelated entry in
that log: a player's client correlates a result by `request_id` alone, and
`client/src/wire.ts` matches every result to its command that way. Only the
successful result of a command that appends carries a sequence;
`grep -rn 'CommandResult{.*Sequence:' internal --include='*.go' | grep -v _test.go`
finds every result built with one. A refusal carries none, and neither does a
command that appends nothing (below), `set_viewpoint` among them, a
spectator's only command (SPEC-013).

The one exception is `catch_up_head`, positional by definition: always the first
frame on a connection. `frameQueue` in `internal/gateway/server_test.go` is the
shape a correct reader takes — demultiplex the kinds, never discard the one you
were not currently asking for.

**A sequence is for correlating and tracing, not for showing.** A client
resumes by the sequences it is sent (`client/src/wire.ts`), and groups a
narration with the events it is anchored to by them
(`client/src/view/feed.ts`); the store keeps every log's sequences, and the
wire carries them, `Envelope.sequence`, `CatchUpHead.head_sequence` and
`CommandResult.sequence` among them, so a problem can be traced. What the
window a client draws shows of them is SPEC-022's (VTT-393).

### What the connection opens with

A connection is opened at `/ws` with `token`, `after`, the cursor, and
`log`, the id of the actor whose character log that cursor was read from.
The DM and the agent are sent the world and ignore `log`. Which log a player
or a spectator opens on, and what moves it, is SPEC-015's.

`CatchUpHead` is sent once, first, carrying the last sequence THIS SEAT's
catch-up will deliver: for the DM and the agent the last sequence queued as
catch-up, or `after` itself when the log holds nothing newer; for a player or
a spectator the last sequence queued from the character log they opened on,
or the cursor they opened after when that log holds nothing newer, in that
log's sequence, and 0 when they watch nobody (SPEC-011). A client wanting a
point-in-time snapshot reads until it has seen `head_sequence`, or until a
`ViewpointChanged` after the first, since a switch means the head will not
be sent; one wanting a live tail ignores the frame.

`PresenceSnapshot` follows immediately, sent unconditionally INCLUDING WHEN
EMPTY, so a joining client never infers who is online from silence.

`ViewpointChanged` comes after the `PresenceSnapshot` on every connection of a
player or a spectator, not necessarily next, and before any event, naming the
actor whose log the connection is sent. An empty `actor_id` means nobody:
protojson omits the field then, so the frame arrives as
`{"viewpointChanged":{}}` and the arm's presence is the switch. A connection
that watches nobody is sent no event. Every later switch is one more
`ViewpointChanged`, whatever moved the seat (SPEC-015), and the new log follows
it from its first entry; what a client does at one is SPEC-022's. The opening
`ViewpointChanged` does not say whether the log follows after the cursor or
from its first entry; the first entry's sequence does. The DM and the agent
are sent none.

`WatchableChanged` names whom a player or a spectator may watch: one
`WatchableActor` for each party member `MayWatch` accepts for the participant,
carrying the actor's id and name, in id order (SPEC-015), and, for a party
member the participant controls, the ids of the abilities its sheet holds
by reference, in byte order, as `ability_ids` (field 3), which is empty
when no ruleset is served and for every other actor (VTT-1106), by the
owner's ruling OD-3 of 2026-11-14. Its `controls_no_party_member`
says whether the participant controls no party member, by the owner's ruling
"Field on the list" of 2026-10-23. No grant leaves a player holding an actor
that is not a party member, save two grants racing (SPEC-013), so the flag is
true for every spectator and, save that race, for no player; a client perches
by the role it reads, not by the flag (SPEC-022). It comes after the
`PresenceSnapshot` and before the opening `ViewpointChanged`, including when it
names none. protojson omits an empty list, an actor's empty `ability_ids` and a
false flag. A list is empty only with the flag true, since a party member the
participant controls is one `MayWatch` accepts for them, so an empty set
arrives as `{"watchableChanged":{"controlsNoPartyMember":true}}`. Each later
one replaces the last whole, is sent when SPEC-015 says, and comes before the
`ViewpointChanged` of the same change, if it moves the seat, and before any
entry of the append that changed it. It is a frame, never an `Envelope`, and
the DM and the agent are sent none.

### What appends to the log, and what does not

The log only goes forward. Nothing retracts, and nothing rewrites what is
already in it.

These commands APPEND NOTHING: `set_viewpoint`, `set_join_door`,
`rotate_join_link`. A viewpoint is a choice of which character's log a
connection is sent, and a door is operational state — neither is a fact about
the campaign, and a replay must not reconstruct them. No event payload names a
role (`git grep -n -i role -- 'contract/vtt/v1/*.proto'` finds, beside
comments, `Envelope.actor_role`, outside the payload, and
`PromoteParticipant.role`, a command's):
whether a participant who is neither the DM nor the agent is a player is read
from the control the log records (SPEC-013).

`PresenceChanged` and `PresenceSnapshot` are FRAMES, never Envelopes. Who
happened to be online is not campaign history.

`DISCONNECTED` is emitted when a participant's LAST connection goes, not their
first: invite tokens are reusable, so one participant may hold two.

### What a command refuses

`grant_actor_control` REQUIRES `kind`, and a grant that omits it is refused
rather than defaulted. proto3 cannot mark a field required, so an omitted enum
arrives as UNSPECIFIED — indistinguishable from a caller that deliberately said
nothing — and either default is wrong in a way that matters.

`upsert_note` REQUIRES `visibility`, and one that omits it is refused rather
than defaulted, for the reason `grant_actor_control`'s `kind` is: an omitted
enum arrives as `NOTE_VISIBILITY_UNSPECIFIED`, and a default to public
publishes a note nobody chose to publish. Its MCP tool lists `visibility` as
required.

`revoke_actor_control` requires both `actor_id` and `participant_id`.

`describe_token` naming no token the world holds is refused by both folds and
appends nothing (VTT-480).

`set_join_door` carries `admit_limit`: how many people THIS OPENING may admit.
A non-positive value means `identity.DefaultAdmitLimit`, because absent and 0
arrive identically under protojson and "admit nobody" is undebuggable rather
than dangerous. On a close it is stored, and `GET /api/join-link` reports it as
the limit; a shut door admits nobody whatever it says.

`promote_participant` accepts ONLY "spectator". One naming "player" is
refused, since a grant makes a player, and so is one naming any other role
(VTT-899, VTT-900; SPEC-013 states the texts): a shared join link mints
spectators, and letting promotion reach "dm" or "agent" would make that link a
path to full authority in two steps.

`grant_actor_control` naming a participant the table does not hold, or has
removed, is refused (VTT-894, VTT-895). One stating a kind other than party
member is refused unless it names the DM or the agent (VTT-913), and, naming
either, when a participant the table holds, not removed, who is neither
controls the actor (VTT-926); SPEC-013 states the texts. Each refusal appends
nothing.

`remove_participant` refuses a target who is a dm, an agent, unknown or
already revoked, and a removal refused for its target revokes nobody and
appends nothing (VTT-564, SPEC-009).

`add_reference`, `change_reference` and `remove_reference` are refused for
what SPEC-028 states, and a refusal appends nothing: the gateway's names
the command, the actor and the field, `reference_id`, `references` or
`resources`, and the fold's is `engine.Apply`'s text (SPEC-013).

A frame naming a command the contract does not hold, `giveAbility` and
`takeAbility` among them, is no command: `DecodeCommand`
(`internal/gateway/codec.go`) reads it with `protojson.Unmarshal`, which
refuses an unknown field, and the read loop closes the connection with
`StatusPolicyViolation` and `gateway: malformed frame`, sending no
`CommandResult` (SPEC-011). Through the MCP server neither is a tool: it
registers the tools `tools.json` lists and those `GoRegisteredToolNames`
names, and the MCP SDK answers a call naming any other `unknown tool`.

`set_join_door`, `grant_actor_control`, `promote_participant` and
`remove_participant` are DM and agent only. `revoke_actor_control` is open to a
player as well, who may revoke only control they themselves hold
(`authorizeSelfRevoke`).

### The commands that yield a batch

`remove_actor`, `load_map`, `remove_participant` and `promote_participant` each
produce an ordered batch, accepted or rejected atomically through
`campaign.AppendBatch`; so do `use_ability` and `load_adventure`, whose batches
are SPEC-012's, `reply_to_question`, whose batch is SPEC-035's, and
`add_reference`, `change_reference` and `remove_reference`, whose batches are
above.

`remove_actor` emits one `TokenRemoved` per token of that actor, in token-id
order, then the `ActorRemoved`. This is a correctness requirement rather than a
convenience: both folds refuse a token whose actor they do not know, so an
`ActorRemoved` that left this actor's tokens standing would leave a world whose
own introductions no longer fold.

`load_map` emits one `SceneCreated` carrying resolved terrain and objects, then
one `TokenPlaced` per declared placement. A map never creates actors; a
placement's `actor_id` must already exist in campaign state or the whole batch
is rejected.

`remove_participant` emits one `ActorControlRevoked` naming the removed
participant for each actor whose controllers include them, in actor-id
order, and no other event (VTT-559); every other controller of those actors
stays (VTT-560). Each carries the participant id and the role of whoever
issued the removal (VTT-562), and the result carries the batch's first
sequence (VTT-563). A removal of a participant who controls no actor appends
nothing (VTT-561), and its ok result carries no sequence. The participant's
own revocation is a write to identity, not an event (SPEC-009).

`promote_participant`, "Make spectator", emits the same revocations for its
target: one `ActorControlRevoked` naming them for each actor whose controllers
include them, in actor-id order, and no other event (VTT-896), each carrying
the participant id and the role of whoever issued it (VTT-897). Its result
carries the batch's first sequence, and no sequence when the target controls
no actor and nothing is appended (VTT-898). It writes nothing to identity
(SPEC-009).

### Evolution

Additive changes only: new fields with new numbers, new messages, new oneof
variants. Renames, deletions, and number or type changes are breaking.

A retired field number is never reused. `ClientCommand` reserves 37 and 38,
`Envelope` 36 and 37 and `Actor` 10, by number and with no name, so the
compiler refuses a field added under one of them (VTT-1102, VTT-1141). NOTHING
ENFORCES THIS FOR THE OTHER GAPS: `ClientCommand.command` has gaps at 11 and 16
and `Envelope.payload` at 17, no `reserved` statement marks them, so `buf`
cannot object if a future addition takes one of them. What those gaps were is
not recorded in the schema.

Before `contract/RELEASED` exists nothing keeps a removed command or event
readable as a rule: by the owner's ruling of 2026-11-28 the platform keeps
no backward compatibility before release, and a removed command is refused
as a frame that does not decode (What a command refuses, above).

`task check:breaking` runs `buf breaking` against `main` using FILE rules. It is
triggered by `contract/RELEASED`: absent, it reports what `buf breaking` would
have objected to and exits 0; present, it enforces. Creating that file is a
deliberate commit of its own — it is the moment additive-only turns on for good.

`task check:drift` regenerates and requires an empty diff. A committed `gen/` is
what makes that gate real.

### The losing formats

`contract-spike/` holds the three prototypes ADR-007 compared. It is retained as
evidence, excluded from coverage gates, and never imported by production code.
Its Taskfile targets — `generate:proto`, `generate:jsonschema`,
`generate:openapi` — exist to reproduce the evidence and stay outside
`task check`.

JSON Schema is present too, as toolgen's OUTPUT format, because MCP
`inputSchema` is JSON Schema. Protobuf is the single AUTHORED source of truth,
not the only format in the architecture.

## Consequences

**A consumer that reads this record needs nothing else to decode the wire.**
int64-as-string, the oneof key and `Struct` on module data are the three
things a hand-rolled consumer gets wrong, and they are here rather than spread
across a README, a comment and a decision record.

**The drift gate reads every diff as real**, because both plugin versions are
pinned by lockfiles: a regenerate differs only when the schema or a pinned
version changes.

**`check:breaking` reports rather than enforces today**, because
`contract/RELEASED` does not exist. Every breaking change until that file is
created is permitted, and the gate's output is advice.

**The proto files still carry doc comments, and that is deliberate.** What
remains there warns whoever edits the line — why an enum is not a bool, why a
validation cannot live in `ToEvent`, why `TokenHidden` is not `RemoveToken`.
Those readers are not reading this record.

## Requirements

VTT-184, VTT-232, VTT-479, VTT-480, VTT-505, VTT-559, VTT-560, VTT-561,
VTT-562, VTT-563, VTT-567, VTT-591, VTT-674, VTT-877, VTT-878, VTT-894,
VTT-895, VTT-896, VTT-897, VTT-898, VTT-899, VTT-900, VTT-913, VTT-926,
VTT-1014, VTT-1027, VTT-1091, VTT-1092, VTT-1102, VTT-1106, VTT-1108, VTT-1119,
VTT-1132, VTT-1133, VTT-1136, VTT-1137, VTT-1138, VTT-1141, VTT-1145, VTT-1146,
VTT-1149, VTT-1150, VTT-1344, VTT-1419, VTT-1482, VTT-1483, VTT-1484, VTT-1486,
VTT-1494.
