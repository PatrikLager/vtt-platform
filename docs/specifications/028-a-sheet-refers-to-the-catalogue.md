# SPEC-028: A sheet's references name catalogue entries or abilities, each in a place its ruleset declares

## Status

Accepted. Implemented by `internal/rules/format.go` (`Place`, `Ruleset.Places`,
`Ruleset.Place`, `AbilityItem`, `CompiledPower.Item`, `Targeting.RangeFrom`),
`internal/rules/load.go` (`manifestJSON.Places`, `placeJSON`, `loadManifest`,
`loadPlaces`, `checkManifestBounds`, `checkSheet`, `checkSection`,
`abilityItemJSON`, `Load`), `internal/rules/procedure.go` (`abilityJSON`,
`loadAbility`, `compiler.ability`, `compiler.targeting`, `compiler.ref`,
`itemScope.reach`), `internal/rules/compile.go` (`itemScopeOf`, `itemScope`,
`itemScope.read`, `checkItemEntries`, `itemScope.fits`),
`internal/rules/items.go` (`tallyUsage`, `resolveState.tallyLeft`,
`resolveState.spendTally`, `stepRead.tallyRead`), `internal/rules/expr.go`
(`ScopeItem`, `scopedReads`, `scopedOf`), `internal/rules/resolve.go`
(`Resolve`, `actorSheet`, `resolveState.sheetOf`, `absentRead`,
`resolveState.evalScoped`, `stepRead`, `wordOperand`) and the schemas
`internal/rules/schema/ruleset.schema.json` and `ability.schema.json`;
`internal/rules/sheet.go` (`SheetFault`, `Ruleset.ReferenceFault`,
`stateFault`, `tallyFault`, `Ruleset.SheetReferenceFault`,
`Ruleset.AbilitiesOf`, `copiesFault`, `Ruleset.CopyFault`, `copyFault`,
`referenceFault`, `Ruleset.UseFault`, `Ruleset.ItemFault`);
`internal/rules/conformance/conformance.go` (`smokeTest`, `smokeUse`,
`entriesOf`, `unheldRead`, `derivedIn`, `absentDerived`, `fixtureReferences`,
`goldenFile`, `goldenActor`, `compiledPowerDump`);
`contract/vtt/v1/events.proto` (`Actor.references`, `Reference`,
`ReferenceAdded`, `ReferenceRemoved`, `ReferenceChanged`) and
`contract/vtt/v1/commands.proto` (`AddReference`, `RemoveReference`,
`ChangeReference`, `UseAbility.reference_id`), numbered as SPEC-007 says;
`internal/engine/apply.go` (`Apply`'s `ActorAdded`, `ReferenceAdded`,
`ReferenceRemoved` and `ReferenceChanged` arms);
`internal/gateway/add_actor_validate.go` (`sheetFault`),
`internal/gateway/reference_change.go` (`validateAddReference`,
`handleReferenceChange`, `handleRemoveReference`, `removalBatch`, `orphanedBy`,
`abilityOf`, `appendChange`, `referenceSheetFault`, `addResourcesFault`,
`referenceChangeFault`), `internal/gateway/ruleset.go` (`handleUseAbility`,
`rulesetNamed`), `internal/gateway/server.go` (`validateForm`,
`handleSheetChange`), `internal/gateway/authz.go` (`commandRoles`,
`referenceCommandName`) and `internal/gateway/convert.go` (`ToEvent`);
`internal/adventure/load.go` (`actorJSON`, `referenceJSON`, `loadActors`,
`actorReferences`, `wireReferences`), `internal/adventure/format.go`
(`AdventureActor`, `Reference`), `internal/adventure/compile.go` (`buildActor`)
and `internal/adventure/conformance/conformance.go` (`toActorAddedDump`,
`referenceDump`); `cmd/vtt/serve_compose.go` (`sheetsFit`); and
`tools/toolgen/main.go` (`referenceOverride`, the `add_reference`,
`change_reference` and `remove_reference` entries and `add_actor`'s
`references`). `rulesets/dnd45e-minimal` and `rulesets/tavern-brawl` declare
places, and the actors of `adventures/goblin-ambush` and
`adventures/cellar-rats` hold references in them. The places, and each
ability's item and reach, are served by `handleRuleset` (SPEC-012), a party
member's references reach character logs through the projection (SPEC-016), and
the browser client folds, draws, offers and changes them (SPEC-022). Pinned by
`internal/rules/places_test.go`, `internal/rules/qa_places_test.go`,
`internal/rules/places_holding_abilities_test.go`,
`internal/rules/qa_ability_places_test.go`,
`internal/rules/declared_sheet_test.go`,
`internal/rules/qa_declared_sheet_test.go`,
`internal/rules/sheet_reference_test.go`,
`internal/rules/qa_reference_fit_test.go`,
`internal/rules/ability_item_test.go`,
`internal/rules/qa_ability_item_test.go`,
`internal/rules/procedure_internal_test.go`,
`internal/rules/use_through_item_test.go`, `internal/rules/use_fault_test.go`,
`internal/rules/derived_in_use_test.go`,
`internal/rules/qa_derived_in_use_test.go`,
`internal/rules/qa_shipped_items_test.go`,
`internal/rules/conformance/derived_value_test.go`,
`internal/rules/conformance/qa_derived_run_test.go`,
`internal/rules/conformance/item_ability_test.go`,
`internal/rules/conformance/fixture_references_test.go`,
`internal/rules/conformance/item_outcome_walk_test.go`,
`internal/rules/conformance/qa_item_conformance_test.go`,
`internal/rules/conformance/shipped_attacks_read_items_test.go`,
`internal/rules/conformance/shipped_guides_say_how_test.go`,
`internal/engine/reference_change_test.go`,
`internal/engine/qa_reference_fold_test.go`, `contract/roundtrip_test.go`,
`contract/qa_reference_roundtrip_test.go`,
`cmd/vtt/reference_change_dump_test.go`, `client/test/fold-references.test.ts`,
`client/test/qa-reference-fold.test.ts`,
`internal/gateway/add_actor_references_internal_test.go`,
`internal/gateway/qa_add_actor_references_test.go`,
`internal/gateway/add_actor_by_reference_test.go`,
`internal/gateway/reference_change_internal_test.go`,
`internal/gateway/reference_change_test.go`,
`internal/gateway/qa_reference_commands_test.go`,
`internal/gateway/reference_resource_internal_test.go`,
`internal/gateway/qa_reference_resource_test.go`,
`internal/gateway/use_by_reference_test.go`,
`internal/gateway/qa_use_by_reference_test.go`,
`cmd/vtt/mcp_reference_change_e2e_test.go`,
`cmd/vtt/mcp_reference_resource_e2e_test.go`,
`internal/adventure/actor_references_test.go`,
`internal/adventure/qa_actor_references_test.go`,
`internal/adventure/actor_ability_references_test.go`,
`internal/adventure/conformance/references_dump_test.go`,
`internal/adventure/conformance/qa_references_dump_test.go`,
`internal/adventure/conformance/qa_shipped_references_test.go`,
`internal/adventure/conformance/qa_data_abilities_test.go`'s
`TestQADataGuideStatblocksNameReferences` and
`TestQADataGuideStatblocksHoldAbilitiesByReference`,
`cmd/vtt/campaign_reference_fit_test.go` and `tools/toolgen/main_test.go`. What
a use records is held by `internal/rules/use_record_test.go`,
`internal/rules/qa_use_record_test.go` and, for a word an operand holds,
`internal/rules/lookup_run_test.go` and
`internal/rules/qa_charts_edges_test.go`, and is written by `Resolve` through
`resolveState.evalScoped`, `stepRead`, `evaluation` and `recordingRoller`.

## Principles served

Principles 9, 11, 13, 21, 23, 25, 26, 27, 28, 34 and 35 of
`docs/blueprint.md`:

- **9.** An addition of an ability that carries its resource, and a removal
  of one that takes the resource no ability left on the sheet spends,
  append their events as one batch or nothing (VTT-1126, VTT-1132).
- **11.** Both folds refuse the same reference events in the same order and
  hold the same references after the rest, and the committed log of
  reference events folds in each to the one committed dump (VTT-1028).
- **13.** Every place has a display name and a description, so whoever is
  shown one can be told it in the table's words.
- **21.** A reach an ability takes from its item is the value the entry of
  the use's reference holds, so the measure is the ruleset's catalogue's
  (VTT-1095).
- **23.** A place and an item are the ruleset's: `internal/rules` knows a
  place only as a key holding abilities, or references to entries of the
  forms it lists, once each or in copies, in the states it names, and an
  item only as a place and a form, so `wielded`, `worn`, `carried`,
  `powers` and `moves` are the shipped rulesets' words: no non-test Go
  under `internal/` or `cmd/` names a weapon, an armour, `wielded` or `worn`
  (`git grep -n -i -E 'weapon|armou?r|wield|worn' -- internal cmd
  ':!*_test.go'` prints nothing), nor holds `"carried"` (`git grep -n
  '"carried"' -- internal cmd ':!*_test.go'` prints nothing).
- **25.** A place with no key, name, description or form, one that holds
  abilities and names a form, a key another place declares, a form the ruleset
  does not declare, a form or a state it lists twice, an empty state, and a key
  or a state past the bound on an id, are refused when the ruleset loads, with
  the file and the field named; so is an ability whose item names a place or a
  form that does not fit, an expression reading the item that does not fit it,
  a reach bound to the item that does not fit, and an entry of an item's form
  lacking a value a use would read (VTT-1076, VTT-1082, VTT-1084, VTT-1087,
  VTT-1088, VTT-1094, VTT-1348, VTT-1498).
- **26.** A reference naming an entry the catalogue does not hold, an ability
  the ruleset does not hold in a place that holds abilities, a place the
  ruleset does not declare, an entry of a form its place does not hold, a state
  its place does not allow or a tally its entry's form does not, and a second
  reference to one entry or ability in a place that holds each once, are
  refused where a sheet enters, by `add_actor` with a ruleset served, by
  `adventure.Load` and, for a campaign holding one, by `vtt serve --ruleset`,
  and where it changes, by `add_reference` and `change_reference` with a
  ruleset served; each refusal names the reference and the actor or its file.
- **27.** A reference names its entry or its ability by id and holds
  nothing else of it, and a use of an ability that names an item reads the
  values of the entry its reference names, after what it extends, so a
  correction to an entry reaches every sheet that refers to it, and every
  use made through it, at the ruleset's next load (VTT-1089).
- **28.** A removal of an ability that a ruleset served judged opens its
  batch with the `RulesetNamed` SPEC-026's writer puts first when the log
  names another ruleset or none (VTT-1133).
- **34.** The descriptions of `add_reference`, `change_reference` and
  `remove_reference` say what each changes and what it refuses with a
  ruleset served and with none, how an ability comes and goes with its
  resource, and who may use it, and `add_actor`'s description of
  `references` says what it refuses (VTT-1136, SPEC-007); each shipped
  ruleset's guide says how a sheet holds an ability, and dnd45e-minimal's
  how a use names the weapon it is made with (VTT-1144).
- **35.** Every place is served as data, with its description and whether
  it holds abilities, and each ability with its item and where its reach
  comes from, to every role it is served to, and a sheet section of places
  names the places it shows (SPEC-012).

## How it works

**A place.** `ruleset.json` may hold `places`, each a `key`, a `name`, a
`description`, and either `forms`, the keys of the forms whose entries the
place holds, or `"abilities": true`, and, optionally, `copies`, whether it
holds one entry or ability more than once, absent meaning once, and `states`,
the states a reference in it may be in, one at a time. A place of entries also
holds `others_may_choose`, `true` or `false`: whether an ability may offer a
player's character what lies there on another's sheet (SPEC-035).
`loadManifest` reads them through `loadPlaces` once the forms have loaded, and
`rules.Load` keeps them as `Ruleset.Places`, each a `rules.Place` as written,
in declared order, and nil when `places` is absent, `null` or `[]` (VTT-1528);
`Ruleset.Place(key)` returns the place declared under a key, or nil. A place's
`Forms` keep the order they are written in, and are nil for a place that holds
abilities; its `States` are nil when it names none, `states` absent, `null` or
`[]` alike. Naming `ruleset.json` and the field as `places[<i>].<field>`,
`loadPlaces` refuses, place by place: a `key`, `name` or `description` that is
empty, absent and `null` read as empty, in that order; a key an earlier place
declares, as `duplicate place key "<key>"` (VTT-1016); for a place that holds
abilities, a `forms` that names a form, as `place "<key>": holds abilities and
must name no form` (VTT-1076), and for any other, a `forms` that is empty,
absent and `null` read as empty, as `place "<key>": must name a form`; then, as
`places[<i>].forms[<j>]`, a key no form declares, as `names "<key>", which no
form declares`, and one the place lists already; then, as
`places[<i>].states[<j>]`, an empty state and one the place lists already
(VTT-1077). A place of entries that does not state `others_may_choose`, and one
that holds abilities and states it, is refused on that field, after its `forms`
(VTT-1504); `Place.OthersMayChoose` keeps it, false for a place that holds
abilities. Before any property is read, and after the form keys' bound,
`checkManifestBounds` refuses, place by place, a key and then a state longer
than `maxIDBytes` (VTT-1016, VTT-1077, SPEC-018); `loadPlaces`' refusals come
within the manifest's, after the forms', so before any condition, procedure,
ability, sheet or catalogue refusal. Nothing else is checked of a key or a
state: their characters are free, keys and states are compared byte for byte,
and a place key may equal a property's or a form's key or an entry's, an
ability's, a condition's or a chart's id, since no expression reads it and
`checkOneNamespace` reads entries, abilities, conditions and charts alone
(SPEC-027). The strict decode refuses a field a place does not define
(VTT-1018, SPEC-024). `Place` has no field bounding how many references a place
holds, and no refusal below bounds how many a sheet or a place holds: the
copies rule refuses a second reference to one entry or ability, whatever the
number of others.

**A place that holds abilities.** `Place.Abilities` is true for a place
that declares `"abilities": true`; `false`, absent and `null` alike leave it
false, a place of entries. Such a place names no form, written `forms`
absent, `null` or `[]` alike, and holds the ruleset's abilities: a
reference in it names an ability by its id, in the reference's `entry_id`
(SPEC-027's one namespace keeps an ability's id apart from every entry's).
`copies` and `states` apply to it as to any place.
`Ruleset.AbilitiesOf(refs)` answers the ids that references in places
holding abilities name, in byte order, each once, and nil for none; a
reference in an undeclared place names none. It is what a sheet's
abilities are wherever the platform reads them: the refusal of a use
(below), the spend rule (SPEC-025), a player's read of `/api/ruleset`
(SPEC-012), the watchable set (SPEC-015) and the removal's batch (below)
each ask it.

**A sheet's section of places.** A declared `sheet` shows a sheet's
references in sections of the kind `places`, each listing place keys
(SPEC-024). `checkSection` refuses a key there naming a place that holds
abilities, as `names "<key>", which holds abilities, and a sheet shows
abilities by their usage`, naming the field
`sheet[<i>].sections[<j>].places[<k>]` (VTT-1078), and with a sheet declared
each place of entries stands in exactly one section, while a place that
holds abilities stands in none (VTT-1079): a declared sheet shows the
abilities a sheet holds in the sections of their usages. How the browser
client draws
a section, and what it draws for a place that holds abilities with no
sheet declared, is SPEC-022's.

**The schema.** `ruleset.schema.json` describes `places`, every field of a
place with `key`, `name` and `description` required, and a sheet section's
`places` (VTT-1021); a place is one of two shapes, a place of entries that
requires `forms` of at least one key and admits `abilities` only as
`false`, and a place holding abilities that requires `abilities` as `true`
and admits `forms` of no key, and the description of `abilities` says that
a place declaring it true names no form (VTT-1081). The descriptions of a
place's key and of its states state the bound on an id (VTT-1022,
SPEC-018). It types `places` and a place's `states` as arrays and
`abilities` as a boolean, so it admits no `null` there, which the loader
reads as none.

**A reference.** `vtt.v1.Reference` holds `entry_id`, the id of a catalogue
entry or, in a place that holds abilities, of an ability, `place`, the key of
the place that holds it, `state`, its state there, empty for none, and `tally`,
the item's own number, unset for none. `Actor.references` (`references` in
JSON; its field number is SPEC-007's) maps a reference's id to its `Reference`.
The id is the sheet's own, written by whoever adds the reference, the DM, the
agent, an adventure's author or a use that adds or moves an item (SPEC-032), so
two sheets may hold one id (`TestQARC2TwoSheetsMayUseOneReferenceId`), and two
references to one entry are told apart by theirs. A reference holds nothing of
its entry or its ability but the id. Its tally is its own, so two references to
one entry count apart. `protojson` refuses an `Actor` whose `references` writes
one id twice (`TestQARFOneReferenceIdWrittenTwiceIsRefused`), and the contract
round-trips an `Actor` holding references and each reference event, every field
kept (VTT-1027).

**A reference against its ruleset.** `Ruleset.ReferenceFault(id, r)` reads one
reference, `id` being its id, and answers its first fault as a `SheetFault`
with the field `references`, `id` as its key and a reason opening `reference
"<id>" `, or nil. It reads the reference's place first only to choose the
reading (VTT-1496). In a place that holds abilities: an id under which the
ruleset holds no ability, `names ability "<id>", which the ruleset does not
hold`, then its state. In any other place, a place the ruleset does not declare
among them: an entry the catalogue does not hold, `names entry "<entry>", which
the catalogue does not hold`; a place the ruleset does not declare, `is in
place "<place>", which the ruleset does not declare`; an entry whose form the
place does not list, `names entry "<entry>" of form "<form>", which place
"<place>" does not hold`; then its state. So an ability's id in a place of
entries is refused as an entry the catalogue does not hold. The state, in
either place: none where the place names states, `names no state, and place
"<place>" names its states`, one where it names none, `is in state "<state>",
and place "<place>" names none`, and one the place does not name, `is in state
"<state>", which place "<place>" does not name`. The tally comes last: one on a
reference to an ability, `states a tally, and place "<place>" holds abilities,
which have none`; one on an entry whose form keeps none, `states a tally, and
its entry's form keeps none`; none where the form keeps one, `states no tally,
and form "<form>" keeps one, "<name>": state it, 0 included`; and one below
zero, `states "<name>" as <tally>, and it is never below 0` (`tallyFault`). A
reference left out reads as one naming the entry `""`, which no catalogue
holds, since the loader refuses an entry whose id is empty (SPEC-027).
`Ruleset.SheetReferenceFault(refs)` asks `ReferenceFault` of every reference in
byte order of their ids and answers the first fault; when every reference fits,
it applies the copies rule in the same order, and answers the first reference
naming an entry or an ability an earlier one names in the same place, when that
place holds each once, with the reason `reference "<id>" names entry "<entry>",
which reference "<earlier>" holds in place "<place>" already, and that place
holds an entry once`, and in a place that holds abilities `ability` in place of
both `entry` words (VTT-1038, VTT-1155); and otherwise nil. The rule reads a
place and an id together, so one entry may be held once in each of two places,
and a place with `copies` holds one entry under any number of ids.
`Ruleset.CopyFault(refs, id, r)` asks the copies rule of `r`, under `id`,
against the other references of `refs`: for a place that holds each once, it
answers the first id but `id`, in byte order, holding `r`'s entry or ability in
`r`'s place, with the same reason naming `id`, and nil for a place that holds
copies or that the ruleset does not declare. It names the reference asked about
whatever the order of the ids, which `SheetReferenceFault` over the sheet with
that reference added does not
(`TestCopyFaultNamesTheReferenceAskedAboutAgainstTheOthersAlone`). `git grep -n
-E '(SheetReference|Reference|Copy)Fault\(' -- '*.go' ':!*_test.go'` finds,
beside the definitions and `SheetReferenceFault`'s own call, the callers below,
the steps of a use that change items, which ask `CopyFault` (SPEC-032), and no
other.

**An ability's item.** An `abilities/*.json` may hold `item`, an object of
`place` and `form`: the place it draws the item it is used with from, and
the form that item has. `loadAbility` decodes it strictly, so a field
the item does not define is refused, and `"item": null` reads as absent, an
ability drawing no item, while `ability.schema.json`, which types `item` as
an object requiring both fields, admits no `null`. `compiler.ability` reads
the item through `itemScopeOf` before the ability's usage, its targeting and
its steps, and refuses, naming the ability's file and the field, in this
order (VTT-1082): under `item.place`, a place that is empty, absent and
`null` read as empty, as `must not be empty`, one the ruleset does not
declare, as `names place "<place>", which the ruleset does not declare`,
and one that holds abilities, as `names place "<place>", which holds
abilities`; then under `item.form`, a form that is empty, as `must not be
empty`, and one the place does not hold, as `names form "<form>", which
place "<place>" does not hold`. `CompiledPower.Item` keeps the item as a
`rules.AbilityItem`, nil for an ability that draws none. An ability draws
its item from one place, and of one form.

**What an ability reads of its item.** An ability that names an item reads its
numbers as `@item.<key>` and its categories as `~item.<key>`, the `item` scope
of SPEC-024's grammar, in a two-actor position: an expression of a step of its
procedure, its own or one of a procedure it calls, after the call's values are
spliced in, and, for a category, a `compare` step's `compare` and a key of a
`lookup` step (SPEC-032, SPEC-034). `compiler.ref` hands each item reference to
the ability's `itemScope`, which refuses, naming the ability's file and the
field, in this order: any `@item`, `#item`, `^item` or `~item` in an ability
that names no item, as `reads <ref>, and the ability names no item`;
`#item.tally` where the item's form keeps no tally, as `reads #item.tally, and
form "<form>" keeps no tally`; any other `#item.<key>` and `^item.<key>`, as
`reads <ref>, and an item holds no resource`; a key the item's form does not
list, as `reads <ref>, which form "<form>" does not list` (VTT-1498, VTT-1084,
and VTT-1200 for `^item`); then, through `checkPropertyRef`, an `@item.<key>`
whose property is a category, as `reads category property "<key>" as a number`,
and a `~item.<key>` whose property is a number, as `reads number property
"<key>" as a category`. `#item.tally` reads the item's tally as the use has
left it (VTT-1498). A number the form lists that states `per` is read with a
word in brackets, `@item.<key>[<word>]` or `@item.<key>[~<scope>.<category>]`,
and no other number is; that rule is one for every scope and is SPEC-024's
(VTT-1411). An item reference in a step of a called procedure, one handed in
through an `expr` parameter among them, is named on the field of that step,
written through the call, while a sum in a value a call hands in is named on
the `with` value's own field (SPEC-024). So one procedure is read against the
item of each ability that calls it
(`TestAnAbilitysItemReadsAreHeldToEveryEntryOfItsForm`). A single-actor
position, a resource's `default_max_expr`, a threshold's `when` and a derived
property's part, reads no item, and refuses an item reference in its own words
before any other scoped one, except in a `default_max_expr` that holds a `^`
reference, `^item.<key>` among them, which is refused for the maximum first;
the order of those refusals is SPEC-024's, and a part's SPEC-029's. Once the
catalogue has loaded, after `checkOneNamespace`, `checkItemEntries` reads the
abilities that name an item in byte order of their ids, and for each the
entries of its item's form in byte order of theirs, and refuses, naming the
ability's file: a form no entry has, under `item.form`, as `names form
"<form>", which no catalogue entry has` (VTT-1087); then, through
`itemScope.fits`, an entry that holds, after what it extends, no value for a
key the ability reads, under the field that reads it, as `reads @item.<key>,
and entry "<entry>" of form "<form>" holds no value for it`, the read written
`~item.<key>` for a category (VTT-1088). It looks for a category's value in
`Entry.Categories`, for a number that states `per` in `Entry.PerValue`, where
an entry that holds the key holds a number for every value (SPEC-027), and for
any other number in `Entry.Values`. These are the last refusals `rules.Load`
makes, so a ruleset meets every other refusal first.

**A reach taken from the item.** An ability's `targeting` holds `range`
and `max_targets` (SPEC-032), and in an ability that names an item `range`
may be the string `"@item.<key>"` in place of a number.
`compiler.targeting` hands the key of such a range to the scope's `reach`,
which refuses, naming the ability's file and the field `targeting.range`
(VTT-1348): such a range in an ability that names no item, as `binds
@item.<key>, and the ability names no item`; a key the item's form does
not list, as `binds @item.<key>, which form "<form>" does not list`; and a
key whose property is a category or a number that states `per`, as `binds
@item.<key> as the reach, and property "<key>" is a category: a reach is
one plain number`, or `is a number written per value of category
"<category>"` in the category's place
(`TestAnEntryWritesANumberPerValueOfACategory`). It
then keeps the key as `Targeting.RangeFrom`, with `Range` 0, and reads no
number for it; any other targeting keeps its `Range` and no `RangeFrom`. A
string that is not `@item.` and an identifier after it, and a value that is
neither a string nor a whole number, is refused as `must be a whole number,
or "@item.<key>" in an ability that names an item`
(`TestARangeThatIsNeitherAWholeNumberNorAnItemsKeyIsRefused`).
`checkItemEntries` refuses, in the order the ability's reads are kept, an
entry of the item's form whose value for the reach's key is absent after
what it extends, in VTT-1088's words, or negative, as `binds @item.<key> as
the reach, and entry "<entry>" of form "<form>" holds <value> for it: a
reach must not be negative` (VTT-1094). Maximum targets is the ability's
own number. `ability.schema.json`'s description of a targeting's `range`
says that it may be the item's. The conformance suite's compiled dump
writes an ability's item as `item`, with `place` and `form`, and a reach
from it as the targeting's `range_from`, each only when the ability has
one.

**A use, and a use through a reference.** `UseAbility` carries
`reference_id`, the id of the reference on the acting actor's sheet the use
goes through, empty for none (SPEC-007). `rules.Resolve(rs, st, cmd, rng)`
answers the events a use appends, in order, with only their payloads set,
for one `campaign.AppendBatch`, or an error and no events; it takes the
ability from `rs.Compiled`, changes nothing of `st`, and answers the same
batch for the same rolls. It refuses, in this order:
- an ability `rs.Compiled` does not hold, as `rules: resolve: unknown
  ability "<id>"`, and an actor `st` does not hold, as `rules: resolve:
  unknown actor "<id>"`;
- then the use's reference, through `Ruleset.ItemFault`, before the
  targets, the resource and the range, since a reach may be the item's
  (VTT-1090). Each reason opens `rules: resolve: actor "<actor>" uses
  ability "<ability>"`. For an ability that names an item: a use naming no
  reference, `naming no reference, and the ability draws an item of form
  "<form>" from place "<place>"`; one naming a reference the sheet does not
  hold, `through reference "<id>", which the actor's sheet does not hold`;
  one in another place, `through reference "<id>", which is in place
  "<place>", not "<item's place>"`; and one whose entry is of another form,
  or is no entry the catalogue holds, `through reference "<id>", whose
  entry "<entry>" is not of form "<form>"`. For an ability that names none,
  a use naming a reference, `through reference "<id>", and the ability
  draws no item`;
- then the targets: none, more than the targeting's maximum, and then, id
  by id in the use's order, an id named twice and an id `st` does not hold
  (`UnknownTarget`);
- then, for a limited ability, a resource the caster does not hold (VTT-1110,
  SPEC-025), and a cost that would take the current below the resource's
  minimum; and for one whose `usage` is a `tally`, a tally below the cost, as
  `<item> has <tally> <the tally's name> left, and <ability> takes <cost>.`
  (VTT-1499);
- then the range: a caster with no token placed, a target with no token in
  the caster's token's scene, and a target farther from the caster, by
  Chebyshev distance, than the reach: the targeting's `Range`, or for one
  taken from the item, the value the use's reference's entry holds for
  `RangeFrom`'s key after what it extends (VTT-1095).

An ability's `usage` is `at_will`, `limited`, a resource and a cost, or
`tally`, a cost of at least 1 in the tally of the item it is used through,
which an ability that names no item or an item whose form keeps none may not
state. Once none of these refuses, the cost is spent and the ability's steps
run; what a step does and when one refuses the use is SPEC-032's, as is the
place of the cost and the range before the steps (VTT-1359). A step's
`resource_change` of a resource its actor does not hold refuses the use, as
`rules: resolve: actor "<actor>" has no resource "<resource>" required by
ability "<ability>"` (`resolveState.change`;
`TestResolveResourceChangeUnknownResourceOnActor`). Then each resource that
changed has its thresholds read, in the order the resources first changed and
then in declared order, each `when` evaluated against the actor's values after
every change of the use (`evalThresholds`): a `when` that is not zero applies
its `apply_condition` when the actor does not hold it, and a `when` that is
zero removes it, for a threshold with `remove_when_false`, when the actor holds
it (`TestResolveThresholdAppliesConditionOnCross`,
`TestResolveThresholdRemovesConditionWhenFalse`,
`TestResolveThresholdHoldsWithoutRemoveWhenFalse`). What each of those
expressions reads of an actor's sheet is below. Every `@item.<key>` and
`~item.<key>` of a step reads, through the `scopedReads` that `scopedOf`
answers, by which `resolveState.evalScoped` and `resolveState.evalWord` read
every reference, what the entry the use's reference names holds: `Entry.Values`
for a number, `Entry.PerValue` for a number read with a word, and
`Entry.Categories` for a category, each holding what the entry extends
(VTT-1089); an ability that names no item reads none. A condition a threshold
applies that the actor holds, or removes that it does not, appends nothing. The
batch opens with the `AbilityUsed`, then the cost's `ResourceChanged` or, for
one in the item's tally, its `ReferenceChanged`, then the steps' events in the
order the steps ran, then the thresholds'.

**What a use records.** Which entries an `AbilityUsed`'s `rolls`,
`compared` and `outcomes` hold is SPEC-032's. A threshold's `when` records
nothing, and neither does the cost's change. Each entry of `rolls` and of
`compared` carries in `sides` the size of each die in the order and number
of its `results` (VTT-1239), and one `Operand` for each place its
expression reads a value, in the expression's order: the scope, the kind,
the key and the value read (VTT-1240). An operand of a number read with a
word in brackets also holds that word in `word`, and, when a category read
gave the word, the scope that category was read from in `word_scope`
(VTT-1430, `evaluation.note`); the category read in the brackets is an
operand of its own, of the kind `KIND_CATEGORY`, holding the value read in
`word` and no number, and stands after the number's
(`stepRead.perValue`, `wordOperand`). A category read that gives a key of
a `lookup(...)` in the expression is such an operand too
(`stepRead.word`); what a `compare` of a category and a `lookup` step
record is SPEC-032's and SPEC-034's. An operand that
read a derived value carries that value's parts, each by name and value in
declared order, as the use's changes so far left them, and no other operand
carries any (VTT-1241); an operand's or a part's value outside the 32-bit
range refuses the use
(`TestAUseWhoseOperandOrPartIsOutsideTheWireRangeIsRefused`). For an ability
that draws an item the event names in `reference_id` the reference the
command named and in `entry_id` the entry that reference names, and for any
other ability neither (VTT-1245). The contract's fields are SPEC-007's, and
what a log that is not the world's holds of them is SPEC-016's.

**A use that asks.** The steps before a question run as above, on the sheets as
the use has left them, its cost taken, and the changes are written with the
last reply (SPEC-035). A reply reads the sheets again as they stand, which no
command has changed since.

**What a use reads of a sheet.** `Resolve` evaluates every expression of a use,
a step's and a threshold's `when`, against an `actorSheet` of each actor the
expression reads, which `resolveState.sheetOf` takes: of the caster, and inside
a lap that has a target of that target, at each step that evaluates an
expression (`evalStep`); and of the holder of each resource that changed, for
its thresholds. It reads the sheet in `st` directly, and no `actorSheet`, for
the rest: whether the caster holds the resource a limited ability spends, and
its current value less its minimum against the cost; whether the actor of a
step's `resource_change` holds the resource it changes; a resource's current
value, its minimum and its maximum where a change is applied and clamped
(`currentResource`, `minResource`, `maxResource`); and the use's reference. An
`actorSheet` is the actor's sheet as `st` holds it, with each resource's
current value and its references as the use has left them so far, the cost and
every earlier step included (VTT-1502), and its derived values computed from
that sheet as SPEC-029 states. It hands the evaluator an `EvalContext`
(SPEC-024) whose `Attrs` are the sheet's attributes with, under each derived
property's key, the computed total, and no key for one that is absent, so a
value the sheet itself holds under a derived key is not read
(`TestAUseReadsTheComputedValueNotASheetsOwnUnderADerivedKey`); whose
`Resources` are those current values; whose `Maxima` are the maxima `st` holds
that are above zero; and whose `Categories` and `PerValue` are the sheet's
categories and its numbers per value (`holdingOf`, SPEC-029). So a derived
value is computed again at each point of a use: one roll is decided against a
total that sums over a place by where the target's reference sits when the roll
is compared (VTT-1184); a step reads a derived value as the resources stand
after the cost and each earlier step (VTT-1353); and a threshold's `when` reads
one of the resource's holder as it stands after every change of the use
(VTT-1185). A `^` reference reads a maximum in a threshold's `when` and in a
step's expression (`TestAMaximumIsReadInAThresholdAndATwoActorExpression`).

Before each evaluation, `absentRead` walks the expression's references in the
order `Expr.ScopedRefs` answers them, a word in brackets and the keys of a
`lookup(...)` among them, and makes one refusal, for the first it
meets that the actor under its scope cannot answer (`actorSheet.lacks`): an
`@` reference to a
derived value that actor cannot compute, as `actor "<actor>" has no value for
derived property "<key>": <why>`, or a `^` reference to a maximum that actor
does not have, as `actor "<actor>" holds resource "<key>" with no maximum` for
a resource the sheet holds, or `actor "<actor>" holds no resource "<key>"`.
The refusal follows the prefix of the expression it arose in: `rules: resolve:
ability "<ability>" <step>: `, the step in SPEC-032's words, or `rules:
resolve: threshold <j> on resource "<resource>": `. So a use in which a step
or a threshold reads a derived value its actor cannot compute is refused,
appending nothing, naming the actor, by id, the derived property and why it
has no value, in `DerivedValue.Why`'s words (SPEC-029): the key the sheet
lacks, the resource it holds with no maximum, or the part that could not be
evaluated (VTT-1354). The refusal of a number property, a category or a
number per value a sheet does not hold, which `absentRead` makes in the
same walk, is SPEC-032's (VTT-1410). An item reference
has no `actorSheet` and is left to the evaluator. The refusal is the same
whether the value is absent when the use opens or becomes absent as the use
spends and changes resources
(`TestQADUADerivedValueTheCostMakesAbsentRefusesTheUse`). An absent derived
value that no expression the use evaluates reads refuses nothing
(`TestQADUAnAbsentDerivedValueNoStepReadsRefusesNothing`): no expression is
read before the step that holds it runs, and a step of an arm the use does not
take does not run. A derived property's key names no resource, so an ability
whose cost, `resource` parameter or `resource_change` names one is refused
when the ruleset loads (SPEC-024;
`TestQADUADerivedKeyIsRefusedWhereAResourceIsWanted`).

**Where a use is refused before it resolves.** With a ruleset served,
`handleUseAbility` asks `Ruleset.UseFault` of the acting actor, when the
campaign holds it, for every role and after authorization and a player's sight
gate (SPEC-013), then `Ruleset.AimFault`, which under a ruleset that sorts aim
by team judges the targets (SPEC-031), and then `Resolve`. `UseFault` refuses
an ability the actor's sheet holds by no reference in a place that holds
abilities, `AbilitiesOf` its references not holding it, as `gateway:
use_ability: actor "<actor>" does not name ability "<ability>"`, before any
refusal of its item (VTT-1103), and then answers `ItemFault`'s, so a use the
gateway refuses for its reference answers under `rules: resolve:`. So a use
resolves through each reference the sheet holds in the item's place to an entry
of its form, where the reference's tally covers what the ability spends of it,
and once a `remove_reference` removes that reference, or a `change_reference`
moves it to another place, a use through it is refused (VTT-1523). A refused
use appends nothing.

**Conformance.** `conformance.Run`'s smoke pass uses, in byte order of ability
ids, each ability as a fixture actor built from the ruleset alone (SPEC-025),
through `rules.Rehearse`, which refuses what `Resolve` refuses and also runs
the arms the use does not take (SPEC-032); for an ability that names an item
the fixture caster holds a reference in the item's place to each catalogue
entry of its form, and for each `item` input the fixture whose sheet it names
holds one to each entry it can offer, in each of its places, each reference in
the place's first state when it names states and with a tally large enough for
a use where the form keeps one; while an ability is used, no fixture holds an
item for another ability's sake. An ability that names an item is used through
each such reference, entry by entry in byte order of their ids, and fails
naming the ability and the first entry through which it does not resolve
(VTT-1096). So a step on an arm the smoke pass's own roll does not take,
whether or not it reads the item and unless it stands in a count that comes to
zero, is evaluated with each entry's values and the caster's resources after
the ability's cost, and one that cannot be evaluated, or changes a resource by
an amount outside the 32-bit range, fails the run, naming the ability, the
entry and the step (VTT-1349;
`TestTheSmokePassFailsAnUntakenArmThatReadsNoItem`). Such a step reads each
derived value as it stands after the cost
(`TestTheSmokePassWalksABranchWithTheDerivedValuesAfterTheCost`). An ability
that reads a derived value is used as any other, no fixture sheet holding a
derived key. Once every ability has passed, `absentDerived` computes every
derived property for the fixture caster and then for the fixture target, each
holding the items of every ability, through `Ruleset.Derived`, and the run
fails naming the first, in declared order, that the actor cannot compute, as
`derived property "<key>" has no value on the generated fixture <role>: <why>`
(VTT-1216); an ability that fails the smoke pass is named before it. A golden's
actor may hold `references`, each with `entry_id`, `place`, `state` and
`tally`, and its use may name `reference_id`, which `Resolve` reads as any
use's (VTT-1097).

**Where a sheet enters with references.** Each reads a sheet's references
before the spend rule, so a reference naming no ability of the ruleset, or
no entry, is refused as itself and not as a spend fault (SPEC-025), and
`add_actor`, with a ruleset served or none, and `adventure.Load` refuse an
empty reference id before any reference is read against a ruleset:
- `handleCommand`, for an `add_actor`, in `sheetFault`, for an actor with
  an id: after the keys with a ruleset served (SPEC-025), an actor holding
  a reference whose id is empty, as `gateway: add_actor: actor "<id>":
  references: must not hold an empty id` (VTT-1111); then, with a ruleset
  served, `SheetReferenceFault`, as `gateway: add_actor: actor "<id>":
  references: <reason>` (VTT-1112, VTT-1113), and then the spend rule. With
  none served, no reference is read for its entry, its ability, its place
  or its state (VTT-1041). A refused `add_actor` appends nothing
  (SPEC-013).
- `adventure.Load`, through `loadActors`: `actorJSON` decodes an actor file's
  `references` as a map from a reference's id to a pointer to a
  `referenceJSON`, with `entry_id`, `place`, `state` and `tally`, so a
  reference written `null` is seen; `references` absent or `null` holds none, a
  field of a reference written `null` reads as left out, and the strict decode
  refuses a field a reference does not define. After the keys and the values,
  `actorReferences` refuses an empty id, as `adventure: <path>: field
  "references": must not hold an empty id`, then the first reference in byte
  order of ids written `null`, as `adventure: <path>: field "references":
  reference "<id>" must be an object giving its entry_id and place, not null`
  (VTT-1073); then `SheetReferenceFault`, as `adventure: <path>: field
  "references": <reason>` (VTT-1115, VTT-1116), and then the spend rule. A file
  that writes one id twice holds the last, as for an attribute's key, since
  `encoding/json` keeps the last of a repeated key. `buildActor` copies each
  reference into a fresh `vtt.v1.Reference` through `wireReferences`, so the
  `ActorAdded` `Compile` gives for the actor holds them as written (VTT-1042),
  and `toActorAddedDump` writes them under `references`, each with its
  `entry_id`, its `place`, and its `state` and its `tally` when it has one,
  only for an actor holding some, so an adventure's compiled-batch golden pins
  each actor's references, its abilities among them, and an actor holding none
  writes no field there (VTT-1045).
- `composeServer`, through `sheetsFit`, when it is handed a ruleset: after
  the keys, `SheetReferenceFault`, its fault joining the refusal of the
  boot SPEC-025 states as `actor "<id>": references: <reason>` (VTT-1044,
  VTT-1071), and then the spend rule. It reads no empty id apart: both
  folds refuse an `ActorAdded` holding one and a `ReferenceAdded` naming
  one (below), so no campaign that opens holds one.

**The commands.** `add_reference`, `remove_reference` and `change_reference`:
`AddReference` carries `actor_id`, `reference_id`, a `Reference` and
`resources`, a map from a resource's key to its `vtt.v1.Resource`, and
`RemoveReference` `actor_id` and `reference_id`, and `ChangeReference`
`actor_id`, `reference_id`, `place`, `state` and `tally`. A change sends the
reference's place, state and tally whole and keeps its entry; to name another
entry or ability is to remove the reference and add one. `ToEvent` writes each
as one event of the same fields, `ReferenceAdded`, `ReferenceRemoved` and
`ReferenceChanged`, `ReferenceAdded` carrying no resources. `commandRoles`
gives the three to the DM and the agent alone, so a player's and a spectator's
are refused by the role table, a player's for an actor they control too, and
`playerRules` has no entry for them (VTT-1049). In `handleCommand`'s order
(SPEC-013):
- `validateForm` reads an `add_reference` through `validateAddReference`:
  an empty reference id, with a ruleset served or none, as `gateway:
  add_reference: actor "<actor>": reference_id: must not be empty`; then,
  with no ruleset served, any key under `resources`, the first in byte
  order, as `gateway: add_reference: actor "<actor>": resources: carries
  resource "<key>", and no ruleset is served to say what the ability
  spends` (VTT-1130); and with one served, `ReferenceFault` of its
  reference, as `gateway: add_reference: actor "<actor>": references:
  <reason>`, whether or not the campaign holds the actor. It reads no
  `change_reference` or `remove_reference`.
- `handleSheetChange` dispatches an `add_reference` and a
  `change_reference` to `handleReferenceChange`, and a `remove_reference`
  to `handleRemoveReference`.
- `handleReferenceChange` asks `referenceSheetFault` of the actor's sheet in
  the snapshot `authorize` took, with a ruleset served. For an addition whose
  id that sheet does not hold: `CopyFault` against the sheet's references, as
  `gateway: add_reference: actor "<actor>": references: <reason>`; then
  `addResourcesFault`, each as `gateway: add_reference: actor "<actor>":
  resources: <reason>`: a key under `resources` the referenced ability does not
  spend, the first in byte order, which is any key for a reference to an entry
  or to an ability that spends none, as `reference "<id>" names no ability that
  spends resource "<key>"`, read for an actor the snapshot does not hold too;
  and, for an actor it holds and a limited ability, the resource carried and
  held, as `the sheet holds resource "<key>" already`, and the resource neither
  held nor carried, as `ability "<ability>" spends resource "<key>", which the
  sheet does not hold: add it with its value` (VTT-1127 to VTT-1129, VTT-1147).
  For a change of a reference the sheet holds: `ReferenceFault` of the
  reference as it will be, its entry from the sheet and its place, state and
  tally from the command, and then `CopyFault` against the sheet's other
  references, as `gateway: change_reference: actor "<actor>": references:
  <reason>`. An actor the snapshot does not hold, an addition's id the sheet
  holds already and a change's id it does not hold are left to the fold, and
  with no ruleset served nothing is read. It then appends the event `ToEvent`
  makes and, for an addition, a `ResourceAdded` of each carried resource after
  it, in byte order of keys, each at the current, max and min it is carried
  with, 0 and an empty `Resource` included, as one batch with no `RulesetNamed`
  (VTT-1126, VTT-1131, VTT-1135).
- `handleRemoveReference` reads no ruleset to refuse anything. It appends
  the `ReferenceRemoved` `ToEvent` makes, and with a ruleset served, when
  the snapshot's sheet holds the reference in a place that holds abilities,
  `removalBatch` puts before it the `RulesetNamed` of the served ruleset
  when the log names none, or last names another id or version
  (`rulesetNamed`, SPEC-026; VTT-1133, VTT-1148), and after it a
  `ResourceRemoved` of the resource the ability spends, when the sheet holds
  it and no ability the sheet's other references hold spends it
  (`orphanedBy`; VTT-1132). With no ruleset served, for a reference to an
  entry, and for an id the sheet does not hold, which the fold refuses, the
  batch is the `ReferenceRemoved` alone (VTT-1134).

Each batch goes through `appendChange`, which stamps every event with its own
event id, one time and the issuer's participant id and role, and appends it
through `campaign.AppendBatch`; the result carries the batch's first sequence
(VTT-1149, VTT-1150). The fold then refuses, for an addition, a reference left
out, an actor the state does not hold and an id the sheet holds already, and
for a change or a removal, an actor the state does not hold and an id the sheet
does not hold (below). A refused command reaches its issuer and appends nothing
(VTT-1131, VTT-1047, VTT-1134, SPEC-013). No `add_reference` or
`change_reference`, and no `remove_reference` with no ruleset served or of a
reference to an entry, appends a `RulesetNamed` (VTT-1135). With no ruleset
served, an addition and a change are refused neither for an entry, an ability,
a place or a state nor by the copies rule (VTT-1061), so a change then sets
whatever place, state and tally it sends. The handler reads the new or changed
reference, and the copies rule against the others, and never the fit of the
sheet's other references, so a sheet holding a reference out of fit refuses no
change of another (`TestQARC2ASheetOutOfFitRefusesNoOtherReference`), and a
change that keeps a reference in a place that holds an entry once is not read
against itself
(`TestAChangeKeptInAPlaceHoldingAnEntryOnceIsNotReadAgainstItself`). With a
ruleset served, a change adds or removes no ability: it keeps the reference's
entry, and `ReferenceFault` refuses an ability's id moved into a place of
entries and an entry's moved into a place that holds abilities.

**Both folds.** `engine.Apply`'s `ActorAdded` arm keeps an actor's references
whole, and refuses, after its attribute names, an actor holding a reference
whose id is empty, as `engine: actor_added: actor "<id>" holds a reference with
an empty id` (VTT-1023). Its `ReferenceAdded` arm refuses an empty reference id
(`engine: reference_added requires a reference id`), then an event carrying no
reference (`engine: reference_added requires a reference`), then an actor the
state does not hold (`engine: reference_added names unknown actor "<actor>"`),
then an id the actor's sheet holds already (`engine: actor "<actor>" already
holds reference "<id>"`), and otherwise writes the actor's references as a new
map holding a new `Reference` of the event's (VTT-1024). Its `ReferenceRemoved`
arm refuses an actor the state does not hold (`engine: reference_removed names
unknown actor "<actor>"`), then an id the sheet does not hold (`engine: actor
"<actor>" does not hold reference "<id>"`), and otherwise writes a new map
without it (VTT-1025). Its `ReferenceChanged` arm refuses as the removal does,
naming itself in the first (`engine: reference_changed names unknown actor
"<actor>"`), and otherwise writes a new map holding a new `Reference` of the
held entry and the event's place, state and tally, whatever they are, a tally
it does not state being none (VTT-1497). No arm changes anything else of the
actor or of the state, bounds a field's length (SPEC-018) or reads a ruleset,
which `internal/engine` does not import, and the client's fold refuses and
changes what this one does (SPEC-022). The committed
`contract/testdata/reference_change_log.json` folds in both to
`contract/testdata/reference_change_dump.json`, and both refuse each envelope
of `contract/testdata/reference_change_refused.json` (VTT-1028).

**What a participant is told.** A reference to an ability changes the abilities
a sheet holds, so with a ruleset served the watchable set of each participant
who controls the party member changes with it and is sent again (SPEC-015), and
the player's window says which ability was added or removed (SPEC-022). No
`add_reference`, `change_reference` or `remove_reference` of a reference to a
catalogue entry sends a participant a new watchable set (VTT-1107), and the
Story draws no line for a reference event, while the DM's and the agent's
Events panel words each (SPEC-022). A use that changes an item appends the same
three events (SPEC-032), and by the owner's ruling of 2027-01-01 nothing tells
the one who loses an item that it did. Which character logs are sent a party
member's reference events, and its references at first sight and at a resume,
is SPEC-016's and SPEC-021's, and how the player's panel, the Events panel and
the DM console show, offer and change references SPEC-022's.

**Two writers at once.** `handleReferenceChange` reads the snapshot
`authorize` took, and the fold reads no ruleset, so the copies rule holds a
sheet only as it stood when each command was judged: two commands that
each bring one entry or ability into a place that holds it once, each
judged before the other lands, both append. The next `vtt serve --ruleset`
refuses the campaign, naming the actor and the later of the two references
in byte order of ids (VTT-1071), and a `remove_reference` of either, which
no ruleset refuses, brings the sheet back into fit. By the owner's ruling
of 2026-10-21 on a near-theoretical edge case, this has no code, no test
and no debt entry.

**The shipped content.** `rulesets/dnd45e-minimal` declares the places
`wielded`, of the forms `melee_weapon` and `ranged_weapon`, holding copies,
`worn`, of `armor`, holding each entry once, `carried`, of all three, holding
copies, none naming a state, and `powers`, holding abilities, each once; others
may choose what is `wielded` and not what is `worn` or `carried`; the section
"Equipment" of its page "Character" shows the three places of entries
(`TestQASRTheRulesetDeclaresD21sThreePlaces`,
`TestQASRTheSheetShowsThePlacesInOneSectionAfterItsPage`).
`rulesets/tavern-brawl` declares one place, `moves`, holding abilities, each
once, and no sheet. Each ability of dnd45e-minimal that attacks with a weapon
names its item, a `melee_weapon` or a `ranged_weapon` drawn from `wielded`, and
reads its attack bonus, its reach and, where it changes a resource, its damage
dice from the item's values (VTT-1519); Rally and Draw Weapon name none, and no
ability of tavern-brawl names one. The goldens `armor-worn-miss.json` and
`armor-carried-hit.json` under `rulesets/dnd45e-minimal/goldens/` hold one roll
of an attack against the derived `ac` (SPEC-029) of a target whose armor is in
`worn`, a miss, and in `carried`, a hit. Each actor of
`adventures/goblin-ambush` holds references to dnd45e-minimal's weapons and
armor in those places and to its abilities in `powers`, each under its entry's
or its ability's id, and every one fits
(`TestQASRTheAdventureLoadsAndEveryReferenceFits`); the actors of
`adventures/cellar-rats` hold their abilities in `moves`.
`scenarios/goldens/adventure-night`, whose scenario loads goblin-ambush,
carries them in its recorded `ActorAdded` entries
(`TestQASRTheScenarioGoldensAgreeWithCompileAndTheFold`). The statblocks of
`rulesets/dnd45e-minimal/guide.md` name the same references as the actor files
they describe (VTT-1059), and the guide says how to add, change and remove one
(`TestQASRTheGuideSaysHowToAddChangeAndRemoveAReference`); each shipped guide
says how a sheet holds an ability, and dnd45e-minimal's, under "Attacking with
a weapon", how a use names the reference to the weapon it is made with
(VTT-1144).

## Consequences

- `git grep -n -E 'GetReferences\(\)|\.References([^A-Za-z]|$)' --
  internal/rules ':!*_test.go'` finds every read of a sheet's references that
  `internal/rules` makes of an actor: `UseFault`'s, which hands them all to
  `AbilitiesOf` and so reads every reference's place, and the entry id of each
  in a place that holds abilities; `ItemFault`'s, of the reference the use
  names, its place and its entry id; `Resolve`'s, of that reference's entry id;
  `holdingOf`'s, for an actor's derived values, where `reader.sum` walks every
  reference, reads its place and its entry id, and adds for those in the place
  summed over (SPEC-029); and the conformance suite's building of a golden's
  actors, which copies each reference whole into the actor it builds; and
  `resolveState.referencesOf`'s, by which a use's steps offer and change items
  and read a tally, and its derived values sum over the items as the use has
  left them. No expression reads a reference's state. So where an item is
  decides which uses fit and what a total summed over its place comes to: a
  weapon removed or put away stops the attack through it, and the panel stops
  offering it (SPEC-022), and one roll misses or hits by the place the target's
  armor is in, as the two armor goldens hold (above).
- A sheet's abilities are its references in places that hold abilities, and
  no other list on a sheet names them: an actor holding none can use none
  until one is added, and the DM adds or removes one as any reference.
- An actor's references arrive with its `ActorAdded` and change by the
  reference events alone: `git grep -n -E '\.References *=' -- internal/engine
  ':!*_test.go'` finds the `ReferenceAdded`, `ReferenceRemoved` and
  `ReferenceChanged` arms and no other. In the world those events come from the
  DM's and the agent's commands and from a use whose ability changes an item:
  `git grep -n -E 'Envelope_Reference(Added|Removed|Changed)\{' -- '*.go'
  ':!*_test.go' ':!contract/gen'` finds `ToEvent`'s, those of
  `internal/rules/items.go`, the projection's correction of a character log
  (SPEC-016) and `internal/eventgen`'s draws for property tests. A player
  changes what a sheet refers to only by using an ability whose ruleset does
  so.
- A reference holds only its entry's or its ability's id, so a correction
  to an entry or an ability reaches every sheet that refers to it at the
  ruleset's next load, and an entry, an ability, a place or a state the
  ruleset no longer declares leaves the sheets that refer to it out of fit:
  the next `vtt serve --ruleset` refuses the campaign, naming each such
  actor (VTT-1044). The DM brings it up to date by serving it with a
  ruleset its references fit, or with none, under which no reference
  command reads a reference against a ruleset, and changing or removing
  what does not fit.
- A ruleset whose ability names an item must ship an entry of the item's
  form, every entry of it holding each key the ability reads, and a reach
  of 0 or more where the reach is the item's; a correction to an entry that
  drops such a value refuses the whole ruleset at its next load.
- A change sends its place, its state and its tally whole and keeps nothing of
  the old place: a tally it leaves out is none, which a ruleset served refuses
  for an item whose form keeps one; a state it leaves out is none, so with a
  ruleset served a move into a place that names states is refused unless it
  names one, and a move into a place that names none is refused if it does. A
  change keeps its entry, so a reference is made to name another entry by a
  removal and an addition.
- What an item has left is the tally on its reference, and a value its entry
  holds is the same for every reference to it. An ability spends a resource on
  the sheet (SPEC-025) or its item's tally, never both.
- Nothing limits how many references a sheet or a place holds: what a
  character can carry is the DM's to judge (the owner's ruling of
  2026-11-25).
- No message tells a player that a sheet's references to entries changed:
  a player learns of it only from a sheet the log they watch holds
  (SPEC-016), so a change to a character they are not looking through shows
  when they next look through it, a theft among them (the owner's ruling of
  2026-11-25). A use that stops resolving because its item left tells them
  nothing either.
- With no ruleset served, a sheet's references are read for their ids
  alone and an addition may carry no resource, so a campaign served with
  none may hold any entry, ability, place and state, and is refused when it
  is next served with a ruleset they do not fit.
- With a ruleset served, two writers at once can leave a sheet out of the
  copies rule (above), and the next boot under that ruleset refuses it.

## Requirements

VTT-1016, VTT-1021, VTT-1023, VTT-1024, VTT-1025, VTT-1028, VTT-1038, VTT-1041,
VTT-1042, VTT-1044, VTT-1045, VTT-1047, VTT-1049, VTT-1059, VTT-1061, VTT-1071,
VTT-1073, VTT-1076, VTT-1077, VTT-1078, VTT-1079, VTT-1081, VTT-1082, VTT-1084,
VTT-1087, VTT-1088, VTT-1089, VTT-1090, VTT-1094, VTT-1095, VTT-1096, VTT-1097,
VTT-1103, VTT-1107, VTT-1111, VTT-1112, VTT-1113, VTT-1115, VTT-1116, VTT-1126,
VTT-1127, VTT-1128, VTT-1129, VTT-1130, VTT-1131, VTT-1132, VTT-1133, VTT-1134,
VTT-1135, VTT-1136, VTT-1144, VTT-1147, VTT-1148, VTT-1149, VTT-1150, VTT-1155,
VTT-1184, VTT-1185, VTT-1200, VTT-1216, VTT-1239, VTT-1240, VTT-1241, VTT-1245,
VTT-1348, VTT-1349, VTT-1353, VTT-1354, VTT-1375, VTT-1411, VTT-1430, VTT-1496,
VTT-1497, VTT-1498, VTT-1499, VTT-1502, VTT-1504, VTT-1519, VTT-1523, VTT-1528.
