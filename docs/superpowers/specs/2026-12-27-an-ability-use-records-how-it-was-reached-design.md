# An ability use records how each total was reached

ADR-012's build order, step 1, item 7: testimony with sources (principle 29).

## The problem

**The record of a use drops what its totals were made of.** `Resolve`
(`internal/rules/resolve.go`) evaluates the resolution's roll and what it is
compared with through `evalScoped`, and each outcome's change through the
same. It keeps an `AbilityUsed.Roll` of the resolution's roll always, and of
the compared expression and of a change only when that one rolled dice
(`applyOutcomes`): the expression's source text, the values of the dice and
the total. The size of each die is not kept, so
`results` alone does not say which die showed which value when an expression
rolls dice of two sizes. The values the expression read are not kept either:
an attribute or a resource of the user, a value of the target, a value of the
item the use went through (`EvalScoped` in `internal/rules/expr.go` resolves
each and returns only the sum). A reader of the log has the total and cannot
say where it came from.

**A derived value is computed with its parts and the parts are thrown away.**
`readingOf` calls `Ruleset.derive`, which answers a `DerivedValue` with each
`PartValue` by name (`internal/rules/derived.go`, VTT-1179). `readingOf`
copies `Total` into the numbers the expression reads and nothing of `Parts`
reaches the event. A value the ruleset builds from several named parts
enters the record as one number.

**What a roll was compared with exists only inside a sentence.** `Resolve`
computes `vsTotal` for each target and writes it into `outcome_summary` as
text, `"… (17 vs 15)"`. It is recorded as a `Roll` only when the compared
expression itself rolled dice. `AbilityUsed.Outcome` carries the target, the
branch and the roll's total and nothing of the comparison (VTT-473). So the
one place the compared total is written is a line of prose no program can
read without parsing it, and how that total was reached is written nowhere.

**A roll does not say whom it was made for.** `rolls` is one flat list in
the order `Resolve` made them. With two targets, which roll belongs to which
target is known only by counting.

**The event does not name the item.** `UseAbility.reference_id` names the
reference a use draws (`ItemFault` in `internal/rules/sheet.go`), and
`Resolve` reads the catalogue entry's values from it. `AbilityUsed` names
neither the reference nor the entry, so the record of a use through an item
does not say which item.

**A player is sent the compared total.** `forwardable`
(`internal/perceive/projection.go`) clears nothing of an `AbilityUsed`, so
every seat that is forwarded the event receives `outcome_summary` whole
(VTT-488), the total a creature's defence came to included. No window draws
it (`abilityLine` in `client/src/view/spectator.ts` reads `outcomes`,
VTT-1232), but it is on the wire and in each character's log.

Principle 29 of `docs/blueprint.md` asks that the record of any outcome hold
each die and its value, each contribution and where it came from, and what
the total was compared against, and that which parts each participant is
sent be decided as for any other entry. Today the record holds the dice
values and the totals.

### How MapTool does this

`Result` (`maptool/dicelib/src/main/java/net/rptools/dicelib/expression/
Result.java` under `~/dev/RPTool`) holds a roll's `expression`, a
`detailExpression` (the expression with each term replaced by its number),
its `value` and the `rolled` dice. It holds no source for a term: where a
number came from is whatever the macro's author wrote into the text. That
confirms the split this ticket keeps, an expression's text beside its
evaluated values, and offers nothing for sources, which MapTool leaves to
macro text. Borrowed: recording the evaluated value of each term the
expression names beside the expression. Not borrowed: a detail string. Ours
is structured, because the agent and the projection both have to read it.

Who sees the detail is, in MapTool, a roll option: `GMTT` (`gt`) and
`SELFTT` (`st`) in `OptionInfo.java` and `MapToolLineParser.java` put the
detail in a tooltip only the GM or only the roller is shown. Every client
still receives the whole message and the option decides what is drawn. That
is the distribution model CLAUDE.md rule 9 says not to take: here the copy a
seat is sent is cut by the projection. What their options do suggest is the
grain: the total is for everyone, the breakdown is for some. This ticket
takes that grain.

### Rulings this stands on

The owner's answers of 2026-12-27, to five questions put to him:

1. The log stores the whole record. The DM and the agent are sent all of it.
   A player is sent the parts of what a party member rolls, and neither a
   creature's values nor what a compared total consists of. This narrows
   "sight decides, no visibility per detail" (2026-11-06) for this one
   record, in favour of "man visar att det har blivit träff, men inte
   'varför'" (2026-10-24) and of no creature's sheet reaching a player
   (2026-10-22).
2. The compared total stops being sent to a player once it has a field of
   its own. This changes "utfallsraden står" (2026-10-24): the line stands,
   without the compared total.
3. The record is new fields on `AbilityUsed`. `AttackRolled`, which nothing
   emits, is left as it is.
4. The DM's and the agent's Events panel shows the breakdown. A player's
   window is unchanged.
5. The event names the item a use went through.

And, the same day, to four questions the plan raised: the read value is
named `Operand`; a change that rolls no dice is recorded too; the summary
line reads `<ability> on <target>: <branch>, rolled <total>`; the work stays
one ticket.

## Done looks like

Every test named here is new and fails on today's tree, because the fields it
reads do not exist, unless the item says it holds today.

1. **Each roll names its target and each die's size.** A test in
   `internal/rules` resolves an ability whose change rolls dice of two sizes
   against two targets, and reads from each roll of the event the target it
   was made for and, for each die, its size beside its value.
2. **Each roll carries the values its expression read.** A test resolves an
   ability whose roll reads an attribute of the user, a current resource of
   the user, a resource's maximum, a value of the target and a value of the
   item. Each roll of the event lists every such value once per place the
   expression names it, in the expression's order: whose it is (the user's,
   the target's, the item's), which kind of value (a number, a resource's
   current value, a resource's maximum), its key and its value. A derived
   value is read as a number. A roll whose expression reads nothing lists
   none. A change that rolls no dice records
   a roll as one that rolls does, with no die: a second test resolves an
   ability whose change is a value of the user and finds that roll, its
   expression, its total and the value read. Today such a change records
   nothing (`applyOutcomes`).
3. **A derived value read carries its parts.** A test resolves an ability
   whose roll reads a derived property of the user. The read's entry carries
   the property's total as its value and each part's name and value in the
   parts' declared order: the parts of the value that evaluation read, which
   `readingOf` computed over the use's changes so far, so a part that moves
   with a resource the use has already changed shows the moved value. A
   read of a value that is not derived
   carries no part.
4. **What a roll was compared with is recorded, with how it was reached.** A
   test resolves an ability with a resolution against two targets whose
   compared value differs. For each target the event holds the compared
   total and the same record a roll has for it: the expression's text, each
   die with its size, each value read with its parts. It holds one whether
   or not the compared expression rolled dice, and no entry of `rolls` is
   the compared expression's, so
   `TestResolveV2VsExpressionWithDiceRecordsInOrder` is rewritten to find
   that record here. An ability with no resolution records none.
5. **`Outcome` is unchanged.**
   `TestQAASAnOutcomeCarriesTheTargetTheBranchAndTheTotalAndNothingElse`
   stays green untouched: an outcome carries the target, the branch and the
   roll's total, and the comparison's record is not on it.
6. **The summary line carries no compared total.** A test resolves a hit and
   a miss and reads `outcome_summary`: it names the ability, each target and
   each branch, and the compared total appears nowhere in it. The DM and the
   agent read that total from item 4's record. Two tests that hold today
   assert the opposite and are rewritten to assert this:
   `TestQAASTheOutcomeSummaryStillCarriesTheComparedValue`
   (`internal/rules/qa_ability_outcomes_test.go`) and the summary assertion
   of `TestQAASAPlayersTargetInSightAndInRangeIsResolved`
   (`internal/gateway/qa_ability_sight_test.go`). Every test that reads the
   compared total out of the summary line reads it from item 4's record
   instead.
7. **The event names the item.** A test resolves an ability that draws an
   item and reads from the event the reference id the command named and the
   catalogue entry that reference named when the use resolved. An ability
   that draws no item names neither.
8. **The world log, the DM and the agent hold the whole record.** A gateway
   test uses an ability as the DM and reads the event back as the DM, as the
   agent and from the world log: items 1 to 4 and 7 are all present in each.
9. **A player is sent no compared total.** A test in `internal/perceive`
   projects an `AbilityUsed` to a player's seat and to a spectator's: the
   copy holds nothing of item 4's record, whoever used the ability and
   whoever was its target. The same copy is what the character's log holds.
10. **A player is sent a party member's values and no creature's.** The same
    tests project a party member's use on a creature and a creature's use on
    a party member. In the copy, a value read is present when the sheet it
    was read from is a party member's, its parts included, and absent when
    it is a creature's; a value of the item is present when the user is a
    party member and absent otherwise. Each roll's expression, dice, target
    and total are present in both, as the dice and totals are today, with
    two exceptions for a roll that lost a value this way. Its dice's sizes
    are absent, since a size can be the value lost. And when it rolled no
    dice the roll is absent whole, since its total would state that value.
    A test projects a use whose changes rolled no dice and read the user,
    the target, both and nothing, each way round, and another reads the
    sizes of a roll that lost a value and of one that lost none.
11. **A player is sent a party member's item and no creature's.** In the
    same copies the reference and the entry of item 7 are present when the
    user is a party member and absent when it is a creature.
12. **Cutting a copy cuts nothing else.** After a player's copy is made, the
    event the world log holds and the copy the DM is sent still carry
    everything (a test that fails if `forwardable` clears the shared event
    rather than its clone).
13. **The Events panel shows the breakdown.** `describe` answers the line
    it answers today, since the Story reads it too; the panel
    (`renderTicker`) adds the breakdown after it. A client test draws the
    Events panel of a DM's and of an agent's window for a use and reads,
    after the ability's line, each roll's dice with their sizes, each value
    read named
    by its key with its value, a derived value's parts, and for each target
    the compared total with what it was made of. The item is named as the
    window names an entry.
14. **The Story is unchanged.** The tests VTT-1232 names stay green
    untouched: an ability's Story line names the target, the result and the
    roll's total in every role's window, and nothing of the breakdown.
15. **The gate.** `task check` is green. `check:breaking` reports no
    breaking change: every field number and name `AbilityUsed` has today is
    as it was.

Still refused afterwards, as today: every refusal `Resolve` answers, with
the same words; a use that is refused appends nothing, so it records
nothing.

Not in this ticket:

- What ADR-012 §19 item 6 lists beyond dice, read values and the comparison:
  values before a reroll, waves of dice, an application under "ignore", a
  condition an immunity stopped, a default a ruling took. Each belongs to a
  form of step 2 that does not exist yet.
- Who rolled a die (principle 30), which is step 3's.
- What a threshold's `when` read (`evalThresholds`). A threshold is not an
  outcome of the use's own; its record waits for step 2's conditions.
- Step 2's contributions (ADR-012 §10). What is recorded here is what an
  expression read. The word "contribution" is kept free for that form, and
  `reading` is already `Resolve`'s word for an actor's sheet at one point of
  a use, so the new record takes neither name (the owner's ruling of
  2026-11-30, no homonyms).
- `AttackRolled`, its `DieRoll` and its `Modifier`.
- A player's window, and any line of the Story.
- The reasons `forwardable` already clears on the events that follow a use.

## Rules this puts on the system

Allocated after sign-off; `docs/requirements.md` holds each rule's words.

- VTT-1237: a roll names the target it was made for.
- VTT-1238: every resource change an outcome makes records a roll, dice
  or none.
- VTT-1239: a roll records each die's size beside its value.
- VTT-1240: a roll records each value its expression read, in order.
- VTT-1241: a derived value read records its parts.
- VTT-1242: each target of a resolution has a record of what the roll was
  compared with.
- VTT-1243: no entry of `rolls` is the compared expression's.
- VTT-1244: `outcome_summary` carries nothing of what was compared.
- VTT-1245: a use through an item names the reference and the entry.
- VTT-1246: a player or a spectator is sent no compared record.
- VTT-1247: a player or a spectator is sent a value read only of a party
  member's sheet.
- VTT-1248: a player or a spectator is sent the item only of a party
  member's use.
- VTT-1249: the Events panel writes the breakdown after a use's line.
- VTT-1250: a player or a spectator is sent no roll that rolled no dice
  and from which a value read was withheld.
- VTT-1251: a player or a spectator is sent no die's size of a roll from
  which a value read was withheld.

Refused by the sort: that the DM, the agent and the world log hold the whole
record (it is what an unprojected seat already is, and item 8's test shows
it); that cutting a copy leaves the shared event whole (SPEC-016's rule for
`forwardable`, shown again by item 12); that the contract change is additive
(CLAUDE.md rule 3).

Existing rules this leaves standing: VTT-473 (an outcome carries nothing of
the comparison), VTT-488 (a player is sent `outcome_summary` as the world
log holds it, which now holds no compared total; one test in each of those
two rows changes what it asserts about the line, as item 6 says), VTT-1232
(the Story line),
VTT-445 (no Events panel outside the DM's and the agent's window).

## What it touches

In this order, since each depends on the one before:

1. `contract/vtt/v1/events.proto`, then `task generate:contract` for
   `contract/gen/go/vtt/v1/events.pb.go` and
   `contract/gen/ts/vtt/v1/events_pb.ts`; `contract/testdata/` for the new
   fields' wire form; `tools/toolgen/main_test.go`, whose
   `TestSchemaForProducesArrayItemsForRepeatedMessageField` compares `Roll`'s
   schema whole.
2. `internal/rules/expr.go` (the evaluator has to answer what it read) and
   `internal/rules/resolve.go` (`Resolve`, `evalScoped`,
   `evalRecordingScoped`, `applyOutcomes`, `readingOf`).
3. `internal/rules/conformance/conformance.go` and every golden that holds
   an `outcome_summary` with a compared total: those under
   `internal/rules/conformance/testdata/`, `rulesets/dnd45e-minimal/goldens/`
   and `rulesets/tavern-brawl/goldens/`. The tests in `internal/rules` and
   `internal/rules/conformance` that expect the old line, and those that
   read the compared total out of it (`derived_in_use_test.go`,
   `use_through_item_test.go`, `qa_ability_item_test.go`,
   `conformance/qa_derived_run_test.go`), which read the new record
   instead. `cmd/vtt/scenario_goldens_test.go` (the mask has to cover every
   new field a die decides), the corpus under `scenarios/goldens/` and its
   `README.md`, which lists what is masked.
4. `internal/perceive/projection.go` (`forwardable`, which today cuts
   without reading the state, and here has to know a party member from a
   creature).
5. `client/src/view/spectator.ts` (`renderTicker`; `describe` and
   `abilityLine` stay as they are), and `cmd/vtt/webdist`, rebuilt because
   the generated TypeScript is in the bundle.
6. `internal/gateway/qa_ability_sight_test.go` and a new gateway test for
   item 8.

That is four components (contract, rules, perceive, client). It is kept as
one ticket by the owner's ruling for item 6 ("håll det som ett ärende",
2026-11-30) and because no part is observable without the others: the
fields without `Resolve` are empty, `Resolve` without the projection sends a
creature's sheet to a player, and the panel is the only place a person reads
the result.

A ruleset kept outside this repository, the alpha campaign's among them,
carries conformance goldens with the old summary line; they are rewritten
when that campaign is next run and are not part of this ticket.

## Specifications this moves

- `docs/specifications/007-the-wire-contract.md`
- `docs/specifications/016-the-projection.md`
- `docs/specifications/018-the-fold-bounds-free-text-in-bytes.md`
- `docs/specifications/022-a-client-holds-one-log.md`
- `docs/specifications/024-a-ruleset-declares-its-properties.md`
- `docs/specifications/028-a-sheet-refers-to-the-catalogue.md`
- `docs/specifications/029-a-ruleset-declares-derived-values-computed-when-read.md`

## What could not be established

- Whether a bound belongs on the new fields. SPEC-018 bounds free text the
  fold accepts; the new record is written by `Resolve` from a ruleset's own
  keys and names, and whether `engine.Apply` should bound its sizes is for
  the plan to answer from SPEC-018.
- Whether the conformance goldens should compare the new fields or leave
  them, as they leave `outcomes` today.
- A player who is sent a creature's roll that rolled dice receives its dice
  and its total, as today, and so can subtract. The copy stops saying what
  the remainder was made of; it does not hide that there was one. Hiding it
  would mean not sending a creature's total, which VTT-473 and VTT-1232
  both rest on.
- The number of dice a creature's roll rolled still reaches a player, as
  today, and states a count the expression read from the creature or its
  item.
- A resolution's roll that rolls no dice is absent from a player's copy
  when it read a creature's value, and its total still reaches the player
  in `outcomes` and in the summary line, as today.
- The summary line could instead be cleared from a player's copy and left
  whole for the DM. That needs no golden rewritten and overturns VTT-488.
  This ticket takes the other road, one home for the compared total, and
  the plan may argue for the first if the rewrite proves larger than it
  looks.
