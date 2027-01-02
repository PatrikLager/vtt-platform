# SPEC-025: A character sheet's values fit its ruleset

## Status

Accepted. Implemented by `contract/vtt/v1/events.proto` (`ResourceAdded`,
`ResourceRemoved`), `internal/engine/apply.go` (`Apply`'s `ResourceAdded`
and `ResourceRemoved` arms), `internal/rules/sheet.go` (`SheetFault`,
`Ruleset.SheetKeyFault`, `keyFault`, `formKeyFault`, `perKeyFault`,
`derivedKeyFault`, `Ruleset.SheetCategoryFault`, `Ruleset.SheetSpendFault`,
`Ruleset.Spends`, `Ruleset.AbilitiesOf`), `internal/rules/resolve.go`
(`Resolve`'s refusal of a resource the caster does not hold),
`internal/rules/conformance/conformance.go` (`buildFixtureState`,
`fixtureWords`, `unheldRead`), `internal/adventure/load.go` (`actorJSON`,
`resourceValJSON`, `loadActors`, `actorValues`, `wirePerValue`,
`actorPerValue`), `internal/adventure/format.go`
(`AdventureActor`), `internal/adventure/compile.go` (`buildActor`),
`internal/adventure/conformance/conformance.go` (`toActorAddedDump`),
`internal/gateway/add_actor_validate.go` (`validateAddActorWith`,
`validateAddActorSheet`, `sheetFault`), `internal/gateway/server.go`
(`validateForm`), `internal/gateway/convert.go` (`ToEvent`),
`cmd/vtt/serve_compose.go` (`sheetsFit`), `internal/mcp/resource_current.go`
(`refuseValuelessCurrent`), `client/src/commands.ts` (`valuelessCurrent`)
and `tools/toolgen/main.go` (`add_actor`'s docs and `resourceOverride`,
`vtt.v1.Resource`'s override), with `getRulesetDescription` in
`internal/mcp/ruleset_tool.go` for a key a catalogue form lists. An
addition and a removal of a reference to an ability keep the spend rule
in `internal/gateway/reference_change.go` (SPEC-028). Pinned by
`internal/rules/sheet_test.go`, `internal/rules/qa_sheet_key_test.go`,
`internal/rules/spends_test.go`, `internal/rules/spend_fault_test.go`,
`internal/rules/qa_spend_fault_test.go`,
`internal/rules/qa_spend_by_reference_test.go`,
`internal/adventure/load_test.go`,
`internal/adventure/actor_spend_test.go`,
`internal/adventure/qa_actor_spend_test.go`,
`internal/adventure/actor_ability_references_test.go`,
`internal/adventure/qa_actor_spend_by_reference_test.go`,
`internal/adventure/actor_abilities_test.go`,
`internal/adventure/qa_actor_abilities_test.go`,
`internal/adventure/actor_references_test.go`,
`internal/adventure/qa_actor_references_test.go`,
`internal/adventure/conformance/conformance_test.go`,
`internal/adventure/statblock_type_test.go`,
`internal/adventure/qa_statblock_property_test.go`,
`internal/adventure/actor_value_test.go`,
`internal/adventure/qa_actor_value_test.go`,
`internal/engine/resource_change_test.go`,
`internal/engine/qa_resource_change_test.go`,
`internal/gateway/add_actor_fit_internal_test.go`,
`internal/gateway/qa_add_actor_keys_test.go`,
`internal/gateway/add_actor_abilities_internal_test.go`,
`internal/gateway/qa_add_actor_abilities_test.go`,
`internal/gateway/add_actor_references_internal_test.go`,
`internal/gateway/qa_add_actor_references_test.go`,
`internal/gateway/add_actor_spend_test.go`,
`internal/gateway/qa_add_actor_spend_test.go`,
`internal/gateway/add_actor_by_reference_test.go`,
`internal/gateway/qa_add_actor_spend_by_reference_test.go`,
`internal/gateway/use_by_reference_test.go`,
`internal/gateway/qa_use_by_reference_test.go`,
`internal/gateway/qa_ruleset_named_use_test.go`,
`internal/mcp/resource_current_internal_test.go`,
`internal/mcp/qa_add_actor_current_test.go`,
`internal/mcp/qa_add_reference_current_test.go`,
`cmd/vtt/mcp_reference_resource_e2e_test.go`,
`contract/roundtrip_test.go`, `client/test/commands.test.ts`,
`client/test/qa-add-actor-paste.test.ts`,
`client/test/fold-resources.test.ts`,
`client/test/qa-resource-change.test.ts`,
`client/test/dm-reference-abilities.test.ts`, `cmd/vtt/campaign_fit_test.go`,
`cmd/vtt/qa_campaign_fit_test.go`, `cmd/vtt/campaign_reference_fit_test.go`,
`cmd/vtt/campaign_ability_references_fit_test.go`,
`cmd/vtt/qa_campaign_abilities_fit_test.go`,
`cmd/vtt/campaign_spend_fit_test.go`, `cmd/vtt/qa_serve_spend_test.go`,
`tools/toolgen/main_test.go`, `tools/toolgen/qa_add_actor_schema_test.go`
and `tools/toolgen/qa_add_actor_abilities_doc_test.go`, and, for a key a
catalogue form lists, by `internal/rules/sheet_item_value_test.go`,
`internal/rules/qa_item_value_test.go`,
`internal/gateway/add_actor_item_value_internal_test.go`,
`internal/gateway/qa_add_actor_item_value_test.go`,
`internal/adventure/actor_item_value_test.go`,
`internal/adventure/qa_item_value_test.go`,
`cmd/vtt/campaign_item_value_fit_test.go`,
`internal/rules/conformance/form_listed_property_test.go`,
`internal/rules/conformance/qa_form_listed_property_test.go`,
`internal/rules/conformance/qa_item_conformance_test.go`,
`internal/mcp/qa_item_value_description_test.go`,
`internal/mcp/qa_places_description_test.go` and
`internal/mcp/ruleset_tool_test.go`, and, for a derived property's key, by
`internal/rules/sheet_derived_key_test.go`,
`internal/rules/qa_sheet_derived_key_test.go`,
`internal/gateway/add_actor_derived_key_internal_test.go`,
`internal/gateway/qa_derived_route_test.go`'s
`TestQADR8AnActorHoldingADerivedKeyIsRefused`,
`internal/adventure/actor_derived_key_test.go`,
`internal/adventure/qa_actor_derived_key_test.go` and
`cmd/vtt/campaign_derived_key_fit_test.go`, and, for a category and a
number written per value of one, by `internal/rules/sheet_category_test.go`,
`internal/rules/qa_charts_category_test.go`,
`internal/gateway/add_actor_category_internal_test.go`,
`internal/adventure/actor_category_test.go`,
`internal/adventure/qa_charts_actor_test.go` and
`cmd/vtt/campaign_category_fit_test.go`.

## Principles served

Principles 26, 27 and 34 of `docs/blueprint.md`:

- **26.** An actor that gives a key the ruleset does not declare, or under
  the other type's map, that holds under `attributes`, `categories` or
  `per_value` a key a catalogue form lists, that holds a derived property's
  key under `attributes` or `resources`, that holds a category as a word
  that is none of its values, that holds a number written per value of a
  category as one number or without a number for each value, that holds by
  reference a limited ability without the
  resource it spends, or that holds a resource some ability of the ruleset
  spends while no ability it holds spends it, is refused when an adventure
  holding it is loaded and when `add_actor` adds it with a ruleset served,
  and a campaign holding one is not served with that ruleset; each refusal
  names the key or the reference, and the actor or its file. How a
  reference is read for its fit, and how an addition and a removal of an
  ability keep the spend rule, is SPEC-028's.
- **27.** A sheet holds an ability by a reference naming its id and holds
  nothing else of it (SPEC-028), and it holds no value a catalogue form
  lists, which is that form's entries'; a character is offered only the
  abilities its sheet holds by reference: a use of any other is refused
  (`Ruleset.UseFault`, SPEC-013), a player's read of the ruleset answers
  those of the sheets they control (`abilitiesReadBy`, SPEC-012), both
  through `Ruleset.AbilitiesOf`, and the panel offers those (`offersFor`,
  SPEC-022).
- **34.** `add_actor`'s description says what it refuses in a sheet, a key the
  served ruleset does not declare or declares as the other type and a resource
  whose `current` is null or left out (VTT-680), and a key a catalogue form
  lists, as `get_ruleset`'s description says too (VTT-1014); how a sheet holds
  a category, under `categories`, and a number written per value of one, under
  `perValue`, and what it refuses in either (VTT-1406, VTT-1412,
  `TestAddActorSaysHowASheetHoldsACategory`); that a sheet holds an ability as
  a reference in a place that holds abilities, and that with a ruleset served
  such a reference naming an ability the ruleset does not hold refuses the
  command (VTT-1119); that `use_ability` refuses an actor any ability its sheet
  holds by no reference, so an actor holding none can use none until one is
  added, and that `add_reference` and `remove_reference` change them in play
  (VTT-1145); and that with a ruleset served an actor holding by reference a
  limited ability without the resource it spends, or holding a resource some
  ability of the ruleset spends while no ability it holds spends it, refuses
  the command (VTT-1146); its schema requires a resource's `current` and not
  its `max` (VTT-674) or its `min`. What `add_reference`'s and
  `remove_reference`'s descriptions say of an ability's resource is SPEC-028's
  and SPEC-007's.

## How it works

**A sheet's values.** What this record reads of a character sheet is its
values: an actor's `attributes`, each a number under a property's key; its
`resources`, each a `current`, a `max` if it has one and a `min`, the value it
stops at going down, zero where none is stated, under a property's key; its
`categories`, each the key of one value of a category property under that
property's key; and its `per_value`, each a `PerValue` holding one number under
each value's key of a category, under the key of a number property that states
that category by `per` (SPEC-024, SPEC-007); and, for the spend rule, the
abilities its references name. Which keys fit, and when a sheet's abilities and
resources fit each other, is below. The sheet SPEC-016 sends a character log
also holds the actor's module data and conditions, which this record does not
read, and its references, whose fit SPEC-028 reads. How an expression reads a
value is SPEC-024's.

**A sheet's abilities.** A sheet holds an ability by a reference in a
place that holds abilities, naming the ability by its id in the ruleset's
`Compiled`, and holds nothing else of it, so what a use resolves is the
ruleset's ability (SPEC-028). `vtt.v1.Actor` holds no other list of
abilities: its field 10 is reserved (SPEC-007), and `actorJSON` declares
no field for one, so the strict decode refuses an actor file writing
`ability_ids` as an unknown field
(`TestAnActorFileHoldingAbilityIdsIsRefusedAsAnUnknownField`).
`Ruleset.AbilitiesOf(refs)` answers the ids that references in places
holding abilities name, in byte order, each once, and nil when they name
none. Which abilities a sheet holds changes in play by an `add_reference`
or a `remove_reference` of such a reference, the DM's and the agent's
(SPEC-028, SPEC-013).

**A sheet's resources in play.** An actor's `resources` arrive with its
`ActorAdded` and change in play by two events, each naming one actor and one
resource: `ResourceAdded`, which carries the resource's value, and
`ResourceRemoved` (SPEC-007). `engine.Apply`'s `ResourceAdded` arm refuses a
resource name that is empty or longer than 128 bytes (SPEC-018), then an event
with no value (`engine: resource_added requires a value`), then an actor the
state does not hold (`engine: resource_added names unknown actor "<actor>"`),
then a resource the actor already holds (`engine: actor "<actor>" already holds
resource "<resource>"`) (VTT-770), and otherwise writes the actor's resources
as a new map holding the resource at the event's current, max and min
(VTT-1526, VTT-792), whatever their numbers, a current above its max or below
its min included (VTT-791). Its `ResourceRemoved` arm refuses an actor the
state does not hold (`engine: resource_removed names unknown actor "<actor>"`),
then a resource the actor does not hold (`engine: actor "<actor>" does not hold
resource "<resource>"`) (VTT-772), and otherwise writes a new map without it
(VTT-771, VTT-792). Neither arm changes anything else of the actor or of the
state (VTT-773), and the client's fold refuses and changes what this one does
(SPEC-022). `ResourceChanged` refuses a resource the actor does not hold, so a
resource's value changes in play only while the sheet holds it. It adds its
`delta` to the current, stops at the sheet's min and at a max above zero
(VTT-1493), and refuses a `new_value` other than the result and, where the
event states one, a `changed` other than what the current moved by (VTT-1494).
It changes neither bound.

**What an ability spends.** `Ruleset.Spends` answers the resource a limited
ability the ruleset holds spends, its `usage`'s `limited` resource, and
nothing for an at-will ability or an id the ruleset does not hold.
`Ruleset.SheetSpendFault(refs, resources)` reads a sheet's references in
byte order of their ids and, of those in a place that holds abilities,
answers the first naming a limited ability whose resource is not among
the sheet's resources, as a `SheetFault` with the field `references`, the
reference's id, and the reason `reference "<id>" names ability
"<ability>", which spends resource "<resource>" the sheet does not hold`;
then its resources in byte order, and answers the first that some ability
of the ruleset spends and no ability its references name in such a place
spends, with the field `resources`, the key, and the reason `holds
resource "<key>", which no ability the sheet holds spends`, a reason that
names no ability, since several may spend the resource; and otherwise nil
(VTT-1114, VTT-1117, VTT-1118). It does not read a reference in any other
place or in a place the ruleset does not declare, and reads a reference
naming an id the ruleset holds no ability under as naming no limited
ability; every caller below refuses such a reference first, as one that
does not fit (SPEC-028). It reads from sorted copies that leave its
caller's map and list as they are. A resource no ability of the ruleset
spends, such as `hp` in `dnd45e-minimal` or `drink` in `tavern-brawl`, is
the character's own counter, and neither half reads it.

**A sheet's keys.** `Ruleset.SheetKeyFault` answers a sheet's first
misfit as a `SheetFault`, the map that holds the key, the key, and the
reason, in the passes below, each reading keys in byte order from a sorted
copy that leaves its caller's keys in their order. First, through `keyFault`,
the `attributes` keys and then the `resources` keys: `references undeclared
property "<key>"` for a key no property declares (VTT-617) or `gives <type>
property "<key>" a <type>'s value` for a `number` property's key under
`resources` or a `resource` property's under `attributes` (VTT-618); this
pass lets a derived property's key through under either map. When it
answers nothing, the `attributes` keys again, through `formKeyFault`: the
first that a catalogue form lists, a value that is the form's entries' and
never a sheet's, with the field `attributes`, the key, `SheetFault.Form`,
the first form in declared order that lists it, and the reason `holds
property "<key>", which form "<form>" lists for its entries` (VTT-1010). It
reads no `resources` key for it: a form lists `number` and `category`
properties alone (SPEC-027), so such a key under `resources` is already
answered as a key under the other type's map. When that answers nothing,
the `attributes` keys again, through `perKeyFault`: the first that the
ruleset writes per value of a category, with the field `attributes`, the
key, and the reason `holds property "<key>" as one number, and it is
written per value of category "<category>"` (VTT-1412). When that answers
nothing either, through
`derivedKeyFault`, the `attributes` keys and then the `resources` keys: the
first that the ruleset declares as a derived property, with the map that
holds it, the key, and the reason `holds derived property "<key>", which is
computed and never set on a sheet` (VTT-1215, SPEC-029). So a derived key
is answered last: a sheet holding one beside another misfit is refused for
the other key, and the derived key is named when it is the sheet's one
misfit.

**A sheet's categories.** `Ruleset.SheetCategoryFault` answers the first
misfit of a sheet's `categories`, and when none, of its `per_value`, as a
`SheetFault` whose field is `categories` or `per_value`, each map read in
byte order of its keys and each key held to the checks below in their
order before the next key is read. A key of `categories`: `references
undeclared property "<key>"` for a key no property declares; `gives <type>
property "<key>" a category's value` for a property that is no category;
through `formKeyFault`, the reason and the `SheetFault.Form` of a key a
catalogue form lists; then `gives category property "<key>" the value
"<word>", which is none of its values` (VTT-1406). A key of `per_value`:
the same refusal of an undeclared key; `holds <type> property "<key>" per
value of a category, and it states none` for a property that states no
`per`; the refusal of a key a form lists; then, the words it holds read in
byte order, `gives property "<key>" a number for "<word>", which is no
value of category "<category>"`; then, the category's values read in the
order the ruleset lists them, `gives property "<key>" no number for value
"<value>" of category "<category>"` (VTT-1412). It reads no number: what a
number may be is the wire's and, in an adventure, `actorPerValue`'s
(below).

**Where a sheet is read.** `SheetKeyFault`, `SheetCategoryFault` and
`SheetSpendFault` have the callers below, and `git grep -nE
'Sheet(Key|Category|Spend)Fault\(' -- '*.go' ':!*_test.go'` finds no other
beside their definitions but `buildFixtureState`'s and `fixtureWords`'s
(Consequences). Where a caller reads a whole sheet
it asks for the keys first, for its categories and its numbers per value
only when every key fits, for its references only when those fit
(SPEC-028), and for the spend rule only when every reference fits, so a
sheet is refused for its first fault, and a reference naming no ability
of the ruleset is refused as that reference before the spend rule reads
it. Where a sheet enters the campaign, by `add_actor`, with a ruleset
served or none, or by `adventure.Load`, which always reads against one, a
reference whose id is empty is refused in words of its own before any
reference is read against a ruleset:
- `adventure.Load`, through `loadActors`, for each actor file, after its
  refusals of the actor's id, name and kind: its keys, as
  `adventure: <path>: field "<map>": <reason>`, a key a catalogue form
  lists (VTT-1063) and a derived property's key (VTT-1202) among them; then
  its categories and its numbers per value, in the same words (VTT-1406,
  VTT-1412); then its values (below); then its
  references, an empty id first (VTT-1115, VTT-1116, SPEC-028); then the
  spend rule, as `adventure: <path>: field "<field>": <reason>`, the field
  being `references` or `resources` (VTT-1117). `adventure.Load` always
  reads against a ruleset: it compares the adventure's declared ruleset
  with the one it is handed before it reads an actor.
- `handleCommand`, for an `add_actor`, through `validateForm`,
  `validateAddActorWith`, `validateAddActorSheet` and `sheetFault`, after
  `validateAddActor`'s refusals (SPEC-013) and only for an actor with an
  id, as `gateway: add_actor: actor "<id>": <field>: <reason>`: with a
  ruleset served, its keys, the field being the map (VTT-677), a key a
  catalogue form lists (VTT-1062) and a derived property's key (VTT-1201)
  among them, then its categories and its numbers per value, the field
  being `categories` or `per_value` (VTT-1406, VTT-1412); then, with a
  ruleset served
  or none, a reference whose id is empty, with the field `references` and
  the reason `must not hold an empty id` (VTT-1111); then, with a ruleset
  served, its references (VTT-1112, VTT-1113, SPEC-028); then the spend
  rule (VTT-1114). With none, neither a key, nor a category or a number
  per value, nor a reference but for an empty id, nor an ability against a
  resource is read against one (VTT-675, VTT-1163, SPEC-028).
- `composeServer`, through `sheetsFit`, when it is handed a ruleset, as
  `vtt serve --ruleset` hands it one: right after the ruleset loads and
  before any adventure, it reads every actor `campaign.Campaign.Actors`
  holds and, when any does not fit, closes the identity store and the
  campaign and refuses the boot with
  `vtt serve: ruleset <dir>: the campaign's actors do not fit it: ` and,
  joined by `; `, `actor "<id>": <field>: <reason>` for every actor that
  does not fit, each with its first fault, its keys, a key a catalogue form
  lists (VTT-1064) and a derived property's key (VTT-1203) among them, then
  its categories and its numbers per value (VTT-1406, VTT-1412), then its
  references (SPEC-028), then the
  spend rule (VTT-1118), in byte order of their ids (VTT-1065, VTT-681).
  With no ruleset, nothing is read (VTT-676, VTT-1163). `composeServer`
  reads no ruleset id from the log, so a campaign whose log names a
  ruleset of another id is served when its sheets fit, and its next use,
  or its next removal of a reference to an ability, records the switch
  (SPEC-026, VTT-977).

**In play.** With a ruleset served, an `add_reference` of a limited
ability whose resource the sheet does not hold carries that resource's
value, 0 included, and is refused without it, and a `remove_reference` of
a reference to an ability takes the resource it spends when no ability
left on the sheet spends it, and nothing else; how each is read and what
each appends is SPEC-028's. The gateway reads no `current`: an addition
copies the value it carries whole, as `add_actor` copies an actor's.

**A sheet's values in an adventure.** `actorJSON` and `resourceValJSON` decode
an actor file's numbers and resources through pointers, the numbers of
`per_value` among them, so `actorValues` and `actorPerValue` see what was
written; `categories` decodes as a word under each key. `SheetCategoryFault` is
handed the file's `per_value` through `wirePerValue`, which keeps each key and
word and no number. After the key check and the check of the categories,
`actorValues` reads `attributes` and then `resources`, each in byte order, and
refuses a number written `null` (field `attributes.<key>`, `must be a number, 0
included, not null`), a resource written `null` (`resources.<key>`, `must be an
object giving its current, not null`), and a resource whose `current` is
written `null` or left out (`resources.<key>.current`, `must be a number, 0
included; a resource gives its current`), naming the file (VTT-670). A value of
`0` loads, a `max` left out or written `null` is no maximum (VTT-679), a `min`
left out or written `null` is zero, and a `current` over a `max` above `0` or
under the `min` is refused. `"attributes": null` or `"resources": null` loads
as a sheet holding nothing in that map. Then `actorPerValue` reads `per_value`,
its keys and each key's words in byte order, and refuses a number written
`null` (field `per_value.<key>.<word>`, `must be a number, 0 included, not
null`) (VTT-1412). `buildActor` writes the actor's `categories` and `per_value`
into its `ActorAdded` as the file holds them.

**Where a `current` with no value is refused.** Where it is written: in an
adventure (above), in the MCP tools `add_actor` and `add_reference`, in the
DM console's paste of an actor and in its addition of an ability with its
resource. The gateway does not read it (`git grep -nE
'GetCurrent\(\)|\.Current([^A-Za-z0-9_]|$)' -- internal/gateway
':!*_test.go'` finds nothing), since the browser and the MCP server both
leave a `current` of `0` out of the command they send, so in a command a
`current` left out is a `0`.
- `commandFromArgs` runs `refuseValuelessCurrent` over a tool's arguments
  once `protojson` has accepted them. It walks them by the command's
  descriptor, never into a `google.protobuf` message, and refuses the first
  `vtt.v1.Resource`, map entries in byte order of their keys, whose
  `current` is `null` or left out, with `mcp: invalid arguments for
  <command>: actor "<id>": resources.<key>.current must be a number, 0
  included; a resource gives its current`, the command being `add_actor` or
  `add_reference` and the actor the `actor_id` of the `vtt.v1.Actor` or the
  `vtt.v1.AddReference` that holds the resource, before any command is sent
  (VTT-671, VTT-1137). It runs before the gateway's refusals, and names an
  actor with no id `actor ""`. A resource written `null` is refused by
  `protojson`, in its own words.
- `parseActorJSON` runs `valuelessCurrent` over the paste as written, after
  its refusals of a missing id, a controller and a missing kind, and refuses
  the first resource, in UTF-16 code-unit order of its keys, whose `current`
  is `null` or left out, naming the actor and the key, before any command is
  built (VTT-672).
- The DM console's addition to a place that holds abilities refuses a
  current that is empty or not an integer before it sends anything
  (VTT-1157, SPEC-022).
- A `current` of `0` passes each, and a `max` left out or written `null` is
  no maximum (VTT-679). `add_actor`'s schema requires a resource's `current`
  and not its `max` (VTT-674, SPEC-007), and its description says what it
  refuses in a sheet (VTT-680).

## Consequences

- An actor gives only the keys its ruleset declares as a `number`, a
  `resource` or a `category`, each in its type's map, a number that states
  `per` under `per_value` and never under `attributes`, and none that a
  catalogue form lists, and none of a derived property, whose value is
  computed (SPEC-029); it holds a category only as one of the values its
  ruleset lists for it, and a number per value only as one number for
  every value of its category and for no other word; and it holds
  by reference only abilities its ruleset holds (SPEC-028), whether it
  comes from an adventure or through `add_actor`, or has one added by
  `add_reference`, and a campaign served with a ruleset holds no other.
  With a ruleset served, it holds by reference a limited ability only
  beside the resource that ability spends, and holds a resource some
  ability of the ruleset spends only beside an ability it holds that
  spends it, wherever it enters, and an addition and a removal keep it so,
  save two writers at once (below). The adventures under the
  repository's `adventures` directory load against the rulesets they name
  (VTT-802). `git grep -n
  'Envelope_ActorAdded{' -- '*.go' ':!*_test.go' ':!contract/gen'` finds
  every writer of an `ActorAdded`; of them, `adventure.Compile`, for an
  adventure loaded against the ruleset, and `ToEvent`, for an `add_actor`
  the gateway has read, write to a campaign, while `internal/eventgen`
  draws histories for property tests and `perceive` writes a character
  log. A campaign served with no ruleset is read against none, so its
  actors may hold any keys and any references, and it is refused when it
  is next served with a ruleset they do not fit.
- No command changes an actor's attributes, its categories or its numbers
  per value (`git grep -nE 'Categories|PerValue' -- internal/engine
  ':!*_test.go'` finds `ActorAdded`'s bounds, SPEC-018, and no write), and
  only an `add_reference`
  carrying a resource and a `remove_reference` of a reference to an
  ability change which resources it holds: in `engine.Apply` an actor's
  keys arrive with its `ActorAdded`, its resources change by a
  `ResourceAdded` or a `ResourceRemoved`, and `ResourceChanged` refuses a
  resource the actor does not hold (`git grep -nE 'Attributes\[|Resources\['
  -- internal/engine ':!*_test.go'` finds that arm alone, `git grep -nE
  '\.Resources *=' -- internal/engine ':!*_test.go'` finds the
  `ResourceAdded` and `ResourceRemoved` arms alone, and `git grep -nE
  'Actors\[[^]]+\] *=' -- internal/engine ':!*_test.go'` finds
  `ActorAdded`'s store and `State.Snapshot`'s clone). Which abilities a
  sheet holds changes with its references alone (SPEC-028). In the world
  the resource events come from the DM's and the agent's reference
  commands (SPEC-013): `git grep -nE 'Envelope_Resource(Added|Removed)\{'
  -- '*.go' ':!*_test.go' ':!contract/gen'` finds `handleReferenceChange`'s
  and `removalBatch`'s, the projection's correction (SPEC-016) and
  `internal/eventgen`'s draws for property tests.
- The DM brings a refused campaign up to date by serving it with a ruleset
  it fits, or by serving it with none and removing with `remove_reference`
  a reference that does not fit or one to a limited ability whose resource
  the sheet does not hold, or adding with `add_reference` a reference to an
  ability that spends a resource the sheet holds and no ability it holds
  spends, or by removing an actor that does not fit and adding a corrected
  one under a new id (VTT-390).
- A sheet need not hold a value for every property its ruleset declares,
  nor any ability; but for the spend rule, what it holds is the DM's. A
  character whose sheet holds no ability by reference can use none
  (SPEC-013) until one is added (SPEC-028).
- A `number` or a `category` property a form lists (SPEC-027) is declared
  in `properties` as any other, so an expression may read it and a `values`
  section of a sheet may name it (SPEC-024), but no sheet holds a value
  under it: every reader under **Where a sheet is read** refuses one under
  `attributes`, `categories` and `per_value`, and `add_actor`'s
  descriptions of those fields say so, as `get_ruleset`'s does of a number
  (VTT-1014). An expression that reads such a key from an actor reads a key
  no sheet holds, so `Resolve` refuses a use that evaluates it, as it does
  any key the actor's sheet does not hold. `conformance.Run`'s
  smoke pass, whose `buildFixtureState` gives its fixture actors only the
  number properties stating no `per` that `SheetKeyFault` accepts alone
  and, through `fixtureWords`, the first value of each category and a
  number under every value of each number per value that
  `SheetCategoryFault` accepts alone, fails a ruleset an ability of
  which reads one from its caster or its target in any expression of its
  procedure, those of each arm and of each procedure it calls among them
  (`CompiledPower.Reads`, SPEC-032), naming the first such ability in byte
  order of ids when no ability before it fails the smoke pass (VTT-1066).
- A removal never takes a resource no ability of the ruleset spends, nor,
  save two writers at once (below), one another ability the sheet still
  holds spends: `orphanedBy` reads only the resource the removed ability
  spends, and keeps it while the sheet's other references name an ability
  that spends it.
- Two writers at once can leave a sheet out of the spend rule: two
  removals of references to abilities that share a resource, each read
  before the other lands, each leave it; an addition carrying no value can
  land beside the removal that takes the resource its ability spends; and
  so can an addition carrying no value that lands just after the
  `add_actor` of an actor its read did not hold. The next `vtt serve
  --ruleset` refuses the campaign, naming the actor. By the owner's ruling
  of 2026-10-21 on a near-theoretical edge case, this has no code, no test
  and no debt entry.
- `Resolve` refuses a use of a limited ability by an actor whose sheet
  holds it by reference and does not hold the resource it spends, once the
  earlier refusals let it through, naming the actor, the resource and the
  ability (VTT-1110), since two writers at once can leave such a sheet
  (above), and `Resolve` decides from the snapshot it is handed.
- A correction to an ability in the ruleset reaches every sheet that holds
  it by reference, since a reference holds the ability's id and nothing
  else of it.
- A command that reaches the gateway with a resource's `current` left out
  or `null` holds a `0`, whoever wrote it: a `current` with no value is
  refused by the writer or not at all. `vtt client run`'s scenarios write
  commands without that check.
- What a party member's sheet shows, its references included, and to
  whom, is the projection's (SPEC-016), not this record's.

## Requirements

VTT-617, VTT-618, VTT-670, VTT-671, VTT-672, VTT-674, VTT-675, VTT-676,
VTT-677, VTT-679, VTT-680, VTT-681, VTT-770, VTT-771, VTT-772, VTT-773,
VTT-791, VTT-792, VTT-802, VTT-977, VTT-1010, VTT-1014, VTT-1062, VTT-1063,
VTT-1064, VTT-1065, VTT-1066, VTT-1110, VTT-1111, VTT-1112, VTT-1113, VTT-1114,
VTT-1115, VTT-1116, VTT-1117, VTT-1118, VTT-1119, VTT-1137, VTT-1145, VTT-1146,
VTT-1157, VTT-1163, VTT-1201, VTT-1202, VTT-1203, VTT-1215, VTT-1406, VTT-1412,
VTT-1493, VTT-1494, VTT-1526.
