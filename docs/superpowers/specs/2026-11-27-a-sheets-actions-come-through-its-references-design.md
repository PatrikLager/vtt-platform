# A sheet's actions come through its references, and an ability reads the item it is used with

## The problem

**An ability binds its weapon's numbers and reads no item.**
`rulesets/dnd45e-minimal/abilities/longsword-strike.json` binds `prof` to 3
and `damage_expr` to `1d8 + @caster.str`, the numbers
`rulesets/dnd45e-minimal/catalogue/longsword.json` holds as `proficiency`,
`damage_dice` and `damage_die`. An ability's bindings are compiled by
`compilePower` (`internal/rules/compile.go`) into expressions whose
references name the scope `caster` or `target` (`parseScopeName` in
`internal/rules/expr.go`), so no expression reads an entry's values.
`UseAbility` (`contract/vtt/v1/commands.proto`) carries an actor, an ability
and its targets, and names no reference; `rules.Resolve`
(`internal/rules/resolve.go`) reads none.

**What a sheet is offered does not follow what it holds.** `rules.Offers`
(`internal/rules/sheet.go`) answers whether an actor's `ability_ids` names an
ability. The refusal of a use (`handleUseAbility` in
`internal/gateway/ruleset.go`) and a player's read of `/api/ruleset`
(`abilitiesReadBy` in `internal/gateway/metadata.go`) ask it, and the
player's panel asks its mirror (`offered` in `client/src/player.ts`).
`adventures/goblin-ambush/actors/act-fighter.json` names `longsword-strike`
and `crossbow-shot` and holds a longsword in `wielded` and a crossbow in
`carried`. A `remove_reference` of the longsword, or a `change_reference`
moving it to `carried`, leaves both abilities offered and their uses
resolved.

**A sheet's abilities are a list of their own.** `Actor.ability_ids` (field
10 of `vtt.v1.Actor` in `contract/vtt/v1/events.proto`) names the ruleset's
abilities an actor has (SPEC-025). `give_ability` and `take_ability` change it
through `AbilityGiven` and `AbilityTaken`, which `engine.Apply`
(`internal/engine/apply.go`) folds. A give of a limited ability carries the
value of the resource it spends, and a take removes a resource that no
ability left on the sheet spends (`handleGiveAbility` and `handleTakeAbility`
in `internal/gateway/ability_change.go`). `Ruleset.SheetAbilityFault` and
`Ruleset.SheetSpendFault` read the list where a sheet enters
(`internal/gateway/add_actor_validate.go`, `internal/adventure/load.go`, and
`sheetsFit`'s check in `cmd/vtt/serve_compose.go`). A sheet's references are
a second list, `Actor.references`, changed by `add_reference`,
`change_reference` and `remove_reference` (SPEC-028). `Ruleset.ReferenceFault`
reads a reference as naming a catalogue entry in a place that holds the
entry's form, so no reference names an ability.

**Who is told.** A player who controls a party member is told when an ability
is given to it or taken from it: the `WatchableChanged` frame carries each
controlled party member's `ability_ids` (`watchable` in
`internal/gateway/viewpoint.go`), and `sheetChanges` in
`client/src/session.ts` turns a change of them into a message (VTT-733).
No player is told when a sheet's references change (the owner, 2026-11-25).

**What MapTool does.** A MapTool token carries its macros, each a copy of its
script. The owner's rule framework for MapTool keeps the weapon a character
holds in a token property of fixed name, `EquippedWeapon`, a copy of the
weapon's numbers. An ability whose templates include `WeaponDamage`, as
`~/dev/RPTool/rule-framework/data/abilities/basicMeleeAttack.json`'s do, rolls
the die it finds there (`execResolveWeaponDice` in
`~/dev/RPTool/rule-framework/src/RuleEngine.ts`), and `1d4` when the property
gives none. This ticket borrows the shape: an ability reads the item it is
used with. It does not borrow the copy (principle 27), the property's fixed
name (principle 23), or the fallback die (the owner, 2026-11-08: no value the
DM did not write).

**What ADR-012 says.** An entry with a procedure is an action, and a sheet is
offered the actions it reaches through its references, its sets, its slots
and the conditions it holds or is the source of (§3). An expression refers to
the actor, the target, the holder, the source and `this` (§5). The first
ticket of item 5 put entries, abilities and conditions in one id namespace
(`checkOneNamespace` in `internal/rules/load.go`, SPEC-027), so that a
reference can name an ability without naming two things.

**What the owner ruled.** On 2026-11-24 the owner split ADR-012 step 1
item 5 into three tickets. This is the third: the actions a sheet reaches
through its references, in place of `Actor.ability_ids`. Only the DM and the
agent change what a sheet carries, and the platform reads and uses any form,
key and value as data, so this ticket is tested with keys no shipped ruleset
uses. On 2026-11-27: an ability reads its item. It names the place and the
form it draws an item from, reads that item's values, and is offered only
while such an item is there, and a use names which item, so a stolen or
stowed sword stops the attack. An ability that uses no item is unchanged.
On the same day he chose one ticket, its tasks committed separately. On
2026-11-25: no player is told that their character gained or lost an item.
On 2026-09-04: no migration.

**Not this ticket.** An item that offers an action of its own, such as a
magic item's power, which is §3's other direction. Procedures, and an
ability that uses two items at once (step 2). Actions reached through sets,
slots or conditions. Equipping as an action with a cost (step 2, ADR-012 §9).
Derived properties (step 1 item 6).

## Done looks like

1. **An ability names where its item comes from.** An ability may name the
   place it draws its item from and the form that item has, and its
   expressions may then read the item's values. `rules.Load` keeps both and
   refuses, naming the file and the field: a place the ruleset does not
   declare; a form that place does not hold; an expression that reads the
   item in an ability that names none; and a key of the item that the form
   does not list. An `internal/rules` test of each fails on today's tree,
   where an expression has no scope for an item.
2. **A use names its item, and the resolution reads it.** A use of an ability
   that names an item names one of the actor's references, and the
   resolution reads that reference's entry's values, after what the entry
   extends, so one ability used through two entries whose die values differ
   rolls each entry's die. With a ruleset served, these are refused and append nothing: a use
   of such an ability naming no reference; naming a reference the sheet does
   not hold; naming one in another place, or one whose entry has another
   form; and a use of an ability that names no item naming a reference. Tests
   in `internal/rules` and `internal/gateway`, with forms and keys of their
   own, fail on today's tree.
3. **What a sheet is offered follows what it holds.** An ability that names
   an item is offered for each reference the sheet holds in that place whose
   entry has that form, and for no other. That holds for the refusal of a
   use and the player's panel; a player's `/api/ruleset` answers the
   abilities the sheets they control hold, whether or not an ability's item
   is there, since following items there would tell a player of a theft
   (the owner, 2026-11-25). After the
   reference is removed, or moved to a place the ability does not draw from,
   the ability is not offered for it, and a use through it is refused. A
   test of each fails on today's tree.
4. **A sheet's abilities are its references.** A sheet names the abilities
   it has by references, in a place the ruleset declares for them. An
   `add_actor`, an adventure's actor file and an `add_reference` naming an
   ability make it offered, and a `remove_reference` of it stops it being
   offered. No `ActorAdded` the server writes, and no event it writes in
   play, names an ability under `ability_ids`. Tests in `internal/gateway`,
   `internal/adventure` and `client/test` fail on today's tree.
5. **What an ability spends stays with the sheet.** The rules of 2026-11-15
   hold for an ability reached through a reference. Where a sheet enters, a
   reference to a limited ability whose resource the sheet does not hold is
   refused, and so is a resource that some ability of the ruleset spends
   and no ability the sheet holds spends. An addition of such an ability
   carries that resource's value, 0 included. The removal of one removes
   the resource it spends when no ability left on the sheet spends it, and
   nothing else. A test of each, through references, fails on
   today's tree.
6. **The panel and the console.** The player's panel offers an ability that
   names an item once for each reference it fits, naming that item, and a
   press of a target button sends that reference with the use. The DM console adds and removes
   a sheet's abilities as it adds and removes its other references. A client
   test of each fails on today's tree.
7. **The agent is told.** `use_ability`'s description says that a use of an
   ability naming an item names the reference, and what is refused.
   `get_ruleset`'s description says what an ability's item is.
   `add_actor`'s and `add_reference`'s descriptions say how a sheet holds an
   ability. Each ruleset's `guide.md` tells the agent how (principle 34). A
   test of each description fails on today's tree.
8. **The shipped rulesets use it.** In `rulesets/dnd45e-minimal`, each ability
   that attacks with a weapon reads the weapon's numbers, which then stand
   only in the catalogue's entries. The actors of `adventures/goblin-ambush`,
   and those of `adventures/cellar-rats` under `rulesets/tavern-brawl`, hold
   their abilities as references. The conformance suites,
   `internal/rules/conformance` and `internal/adventure/conformance`, load
   them, and each adventure's compiled golden names its actors' abilities
   among their references, which neither can on today's tree.
9. **The gate.** `task check` and `task e2e` are green.

## Rules this puts on the system

- An ability that names an item names a place the ruleset declares and a
  form that place holds, and reads only keys that form lists; any other
  ability is refused when the ruleset loads.
- A use of an ability that names an item names a reference the actor holds,
  in that place, to an entry of that form; any other use of it is refused
  and appends nothing.
- A use of an ability that names no item names no reference.
- A resolution through a reference reads that reference's entry's values,
  after what it extends.
- An ability that names an item is offered once for each reference it fits,
  and only while the sheet holds one.
- A sheet's abilities are reached through its references, and no other list
  on the sheet names them.
- A limited ability reached through a reference spends a resource the sheet
  holds; a sheet holding a resource that some ability of the ruleset spends
  and no ability on it spends is refused where it enters, and a removal
  takes the resource it spends when no remaining ability spends it.
- The tools' descriptions and the guides say how an ability's item is named.

## What it touches

In the order the change must reach them. The list crosses every component
from the format to the client; the owner chose one ticket for it, its tasks
committed separately (2026-11-27).

- The format and the resolver: `internal/rules/format.go`,
  `internal/rules/load.go`, `internal/rules/compile.go`,
  `internal/rules/expr.go`, `internal/rules/resolve.go`,
  `internal/rules/sheet.go` (`Offers`, `SheetAbilityFault`, `SheetSpendFault`,
  `Spends`, `ReferenceFault`), `internal/rules/schema/ability.schema.json`
  and `internal/rules/schema/ruleset.schema.json`.
- The contract: `contract/vtt/v1/commands.proto` (`UseAbility`, `GiveAbility`,
  `TakeAbility`) and `contract/vtt/v1/events.proto` (`Actor.ability_ids`,
  `AbilityGiven`, `AbilityTaken`), regenerated by `task generate:contract`
  into `contract/gen` and `cmd/vtt/tools.json`, with
  `contract/roundtrip_test.go`, `contract/events.test.ts` and
  `contract/testdata`.
- The folds: `internal/engine/apply.go` and `client/src/fold.ts`, and the
  models property tests draw from, `internal/eventgen/model.go` and
  `internal/harness/engine.go`.
- Where a sheet enters: `internal/adventure/load.go`,
  `internal/adventure/compile.go`,
  `internal/adventure/conformance/conformance.go`,
  `internal/gateway/add_actor_validate.go` and `cmd/vtt/serve_compose.go`.
- In play: `internal/gateway/ruleset.go`, `internal/gateway/ability_change.go`,
  `internal/gateway/ability_validate.go`, `internal/gateway/authz.go` and
  `internal/gateway/convert.go`.
- What a seat is sent: `internal/gateway/viewpoint.go`,
  `internal/gateway/metadata.go` and `internal/perceive/projection.go`.
- The tools: `tools/toolgen/main.go` and `internal/mcp/ruleset_tool.go`.
- The client: `client/src/commands.ts`, `client/src/player.ts`,
  `client/src/session.ts`, `client/src/state.ts`, `client/src/view/dm.ts`
  and `client/src/view/player.ts`, rebuilt into `cmd/vtt/webdist`.
- The content: `rulesets/dnd45e-minimal/` and `rulesets/tavern-brawl/`
  (their abilities, atoms, `ruleset.json` and `guide.md`),
  `adventures/goblin-ambush/actors/`, `adventures/cellar-rats/actors/`, and
  the goldens under each and under `scenarios/goldens/`.

## Specifications this moves

- docs/specifications/007-the-wire-contract.md
- docs/specifications/012-the-read-surface.md
- docs/specifications/013-authorization.md
- docs/specifications/015-the-seat-and-the-perch.md
- docs/specifications/016-the-projection.md
- docs/specifications/018-the-fold-bounds-free-text-in-bytes.md
- docs/specifications/021-each-party-member-keeps-its-own-log.md
- docs/specifications/022-a-client-holds-one-log.md
- docs/specifications/024-a-ruleset-declares-its-properties.md
- docs/specifications/025-a-sheets-values-fit-its-ruleset.md
- docs/specifications/026-the-log-names-its-ruleset.md
- docs/specifications/027-a-rulesets-catalogue-holds-entries-of-its-forms.md
- docs/specifications/028-a-sheet-refers-to-the-catalogue.md

## What could not be established

- **What a reference to an ability names.** One namespace lets a reference
  name an ability by its id. Whether an ability then has a form of the
  ruleset's own, or a place declares that it holds abilities, is the plan's
  to propose.
- **One place or several.** The fighter's crossbow is in `carried`.
  Whether an ability may draw from more than one place, so that a crossbow
  that is carried can be shot, or the DM moves it to `wielded` first, is the
  plan's to propose and the ruleset's content to choose.
- **Melee and ranged.** `dnd45e-minimal`'s form `weapon` holds both kinds.
  Whether a melee ability tells a sword from a bow by a form of its own or by
  a value is the ruleset's content, and the platform reads either as data.
- **Who is told.** A player is told when an ability is given or taken
  (VTT-733), and is not told when an item is (the owner, 2026-11-25). Which
  rule holds for an ability reached through a reference, and for one that
  stops being offered because its item left, is the owner's to decide at
  the plan's sign-off.
- **What the contract keeps.** The contract grows additively (CLAUDE.md
  rule 3, ADR-007), and the owner ruled out migrations (2026-09-04). What
  becomes of `ability_ids`, `GiveAbility`, `TakeAbility`, `AbilityGiven` and
  `AbilityTaken`, and of a log that holds them, is the plan's to propose and
  the owner's to decide. A copy of the alpha campaign's log
  (`~/dev/vtt-alpha/campaign/log.db`, outside the repository) names abilities
  by id. Whether it names them in an `ActorAdded`'s `ability_ids`, in an
  `AbilityGiven`, or only in an `AbilityUsed` is not established.
- **The name of the item in an expression.** ADR-012 §5's `this` is the copy
  an action is reached through. Whether the item an ability is used with is
  read as `this` or under a word of its own is the plan's to propose.
