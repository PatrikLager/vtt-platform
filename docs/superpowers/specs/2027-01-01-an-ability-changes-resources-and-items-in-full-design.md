# An ability changes resources and items in full

## The problem

An `effect` step does one of three things: `resource_change`,
`apply_condition` or `remove_condition` (`kindFields` and `EffectStep` in
`internal/rules`). ADR-012 §9 lists more, and two groups of them could be
written today if the loader knew them.

**Resources.** `resolveState.applyDelta` adds a number and stops at zero and
at the maximum. So a ruleset cannot write hit points a blow takes first, as
temporary hit points are, nor harm that spills from one resource into
another, nor a resource that goes below zero, as the hit points of a dying
character do. `ResourceChanged` holds the change asked for and the value left,
so a blow of 9 against 2 left reads as a change of −9, and no entry says what
the change came to.

**Items.** What a sheet carries changes only by the DM's and the agent's
commands (`handleReferenceChange`, `handleRemoveReference` in
`internal/gateway/reference_change.go`). An ability cannot draw a weapon, put
on armour, use up a potion, knock a weapon out of a hand or steal one. A
`Reference` holds an entry, a place and a state and no number, so nothing
counts what is left in one wand of two. And no question can offer what a
sheet carries: an `input` offers options written in the file, or actors.

**How MapTool does it (rule 9).** `setProperty`, `setBar` and `setState` in
`~/dev/RPTool/maptool/src/main/java/net/rptools/maptool/client/functions`
each set one value on a token, whatever it was. Nothing there is a buffer, a
spill or a bound: a macro works them out. A search of its Java source for
inventory or equipment finds nothing, so there is no item to borrow. The
owner's own framework on top of it,
`~/dev/RPTool/rule-framework/library/mtscript/public/lib/RE_modifyProperty.mts`,
takes temporary hit points first and the rest from the hit points, and keeps
what was absorbed apart from what was dealt. That order and that distinction
are borrowed. Its game words inside the engine are not.

**The owner's rulings, 2027-01-01.**

1. Moving a piece (push, pull, teleport) waits for step 3, as ADR-012 places
   it.
2. An ability may move an item from one character to another, in one write:
   a theft, a disarming, a gift. Whoever loses it is not told, by the ruling
   of 2026-11-25.
3. A ruleset states for each place whether others may choose among what lies
   there. It binds the choice in a question and shows nobody more of another's
   sheet than they see today.
4. A ruleset states, for each ability that lets another choose among a
   character's items, whether the one it is used on notices. An unnoticed
   theft leaves nothing in that character's log, whether it succeeds or not. A
   disarming that is noticed is told as any attack is. Which item went is told
   in neither case.

## Done looks like

Every test named here is new and fails on today's tree, but for the guard in
item 14. A test's package is where it runs; the plan names files.

1. **A buffer is emptied first.** A resource may name another as its buffer.
   A step that lowers the first takes from the buffer as far as it goes and
   the rest from the resource; a step that raises it leaves the buffer alone.
   A sheet that does not hold the buffer has nothing in it. An ability's own
   cost is taken from the resource it names and from no buffer.
   `TestABufferIsEmptiedFirst` in `internal/rules`.
2. **What does not fit spills over.** A resource may name another that takes
   what is left when a change passes its bound, and that one may name a third.
   A use that would spill into a resource the sheet does not hold is refused,
   as one that changes such a resource is. Without a spill the change stops
   at the bound. `TestAChangePastABoundSpillsOver` in `internal/rules`.
3. **A resource may have a minimum other than zero**, stated on the sheet as
   its maximum is, and a change stops there. Both folds hold it. A sheet that
   states none has zero, as every sheet has today.
   `TestAResourceStopsAtItsMinimum` in `internal/rules` and in
   `internal/engine`, and a client test of the same.
4. **The log says what a change came to.** Every change of a resource by a
   use says what was asked of that resource and what it changed by. A blow
   that a buffer took, in part or whole, is read from the use's batch without
   the ruleset. `TestAChangeSaysWhatWasAskedAndWhatItCameTo` in
   `internal/rules`, and both folds refuse an entry whose figures disagree.
5. **A faulty tie does not load.** A buffer or a spill naming no resource,
   and a chain of them that comes back to itself, are refused with the file
   and the field. `TestATieBetweenResourcesIsChecked` in `internal/rules`.
6. **An item may hold a number of its own.** A ruleset says which items do,
   and what the number is called. Each reference to such an item states its
   number wherever it enters a sheet, and a command or an adventure that
   leaves it out is refused: none is filled in. Two wands of one kind count
   apart. An expression reads the number of the item a use goes through.
   `TestAnItemHoldsItsOwnNumber` in `internal/rules`, and
   `TestAnItemEntersWithItsNumber` in `internal/gateway`.
7. **An ability may spend it.** An ability's `usage` may be the number of the
   item it goes through. A use the item has too little left for is refused in
   plain words and appends nothing. `TestAUseSpendsItsItem` in
   `internal/rules`.
8. **An ability changes items.** A step moves an item to another place on its
   sheet, changes its state or its number, takes it away, adds one the file
   names, or moves it to another actor's sheet with its number kept. The item
   is the one the use goes through or one chosen in a question; the actor is
   the caster, the lap's target or a chosen one.
   `TestAnAbilityChangesItems` in `internal/rules`.
9. **An item change fits the sheet or nothing happens.** A state the place
   does not name and a second copy in a place that holds each once refuse the
   use, and nothing of it is written. What can be told from the files, as a
   place that does not take the item's form, is refused when they load. An
   item moved to a sheet that already holds its reference id is moved all the
   same.
   `TestAnItemChangeThatDoesNotFitWritesNothing` in `internal/gateway`.
10. **Later steps see it.** A second attack after the target's armour was
    taken rolls against the defense without it, and a threshold reads the
    sheets as the whole use left them.
    `TestALaterStepReadsTheChangedItems` in `internal/rules`.
11. **A question offers items.** An input offers what a sheet carries in the
    places it names. Each place of items states whether others may choose
    there, and a ruleset with a place that does not say so does not load.
    Asked of a player's character about another's sheet, only the places that
    allow it are offered, and only when that character perceives the other; a
    reply naming anything else is answered as one that names nothing. The
    character whose sheet it is, the DM and a creature the DM plays are
    offered all of it. With nothing to offer it asks nothing, as every input.
    `TestAQuestionOffersItemsByPlace` in `internal/rules`.
12. **The ruleset says whether the one it is used on notices.** An ability in
    which another chooses among the target's items states it, and one that does
    not say does not load. Where it is unnoticed, the target's log is sent
    nothing of the use, a failed try and its questions included; only the sheet
    changes. Where it is noticed, that log is sent the use as it is sent any
    other. In both, the items a question offered and the one chosen are sent,
    among the character logs, to that of the character asked alone, and no
    entry tells a character that an item was taken from it. The DM's log holds
    all of it. A creature's sheet reaches no character log, as today.
    `TestAnUnnoticedTheftIsNotToldToTheOneRobbed` and
    `TestANoticedDisarmingIsToldWithoutTheItem` in `internal/perceive`.
13. **People and the agent see and use it.** The browser draws an item's
    number on the sheet, offers the items of a question to whoever may reply,
    and the DM's console and the agent's tools state the number when adding
    or changing an item. The events panel tells the DM what was asked, what a
    change came to and which item went where, in names. New tests under
    `client/test` and in `tools/toolgen`.
14. **Nothing else moves.** An ability that uses none of this appends the
    events it does today, but for what item 4 adds to a resource's change.
15. **Shipped rulesets use it, and say how.** `rulesets/dnd45e-minimal` has
    temporary hit points, an ability that draws a weapon and one that disarms,
    with goldens; a test ruleset holds every new form; both shipped guides say
    how the forms are written, and what the guides show loads.
16. `task check` exits 0.

## Rules this puts on the system

- A change that lowers a resource empties its buffer first.
- What passes a resource's bound goes to the resource it spills into, or is
  lost where it names none.
- A resource's value stops at its sheet's minimum.
- A resource's change by a use records what was asked and what it came to.
- A tie between resources that names none or comes back to itself does not
  load.
- An item whose ruleset gives it a number enters a sheet with that number
  stated, or not at all.
- A use that spends more than its item has left appends nothing.
- An item change that does not fit the sheet it lands on leaves the whole use
  unwritten.
- An item moved to another's sheet leaves the first in the same batch.
- A later step of a use reads the items as the earlier ones left them.
- A place of items states whether others may choose among what lies there,
  or its ruleset does not load.
- A player's character is offered of another's items only those in places
  that allow it, and only of an actor it perceives.
- An ability in which another chooses among a target's items states whether
  the target notices, or its ruleset does not load.
- An unnoticed use, and every question of it, reaches no log of a target it
  did not ask. A question asked before the use names its target is told as any
  other, and the reply that names it reaches that target, unless it was
  the one asked, only as a question closed.
- Which items a question offered, and which was chosen, reach no character
  log but that of the character asked.

The plan names the requirement rows these make false as worded.

## What it touches

In the order they change:

1. `contract/vtt/v1/events.proto` and `commands.proto`, additively (ADR-007),
   and the generated code.
2. `internal/engine` (`apply.go`, `state.go`) and `client/src/fold.ts`: the
   minimum, the figures of a change and an item's number, in both folds.
3. `internal/rules`: `load.go`, `format.go`, `procedure.go`, `steps.go`,
   `resolve.go`, `input.go`, `sheet.go`, `reads.go`, `derived.go` and the
   schemas under `schema`.
4. `internal/rules/conformance/conformance.go`: goldens, the smoke pass and
   the compiled dump.
5. `internal/gateway`: `reference_change.go`, `add_actor_validate.go`,
   `convert.go`, `ruleset.go`, `metadata.go`; `cmd/vtt/serve_compose.go`;
   `internal/mcp`; `internal/adventure` (`load.go`, `format.go`,
   `compile.go`).
6. `internal/perceive/projection.go`.
7. `tools/toolgen/main.go`, `cmd/vtt/tools.json`, `internal/harness`,
   `internal/eventgen`, `contract/testdata`.
8. `client/src`: `state.ts`, `commands.ts`, `metadata.ts`, `player.ts`, and
   under `view` `feed.ts`, `player.ts`, `dm.ts`, `question.ts`, `spectator.ts`
   and `naming.ts`; and the built `cmd/vtt/webdist`.
9. `rulesets/dnd45e-minimal`, `rulesets/tavern-brawl`, their guides,
   `adventures`, and `internal/rules/testdata/proving-grounds`.

This crosses most components and is one ticket on purpose: an item's number
that no one can state, or a question no one can see, is no use at a table.
The plan may land it as several commits.

The ruleset format changes, since every place of items must now say who may
choose there. No old format is read (the owner, 2026-11-28).

## Specifications this moves

docs/specifications/007-the-wire-contract.md
docs/specifications/012-the-read-surface.md
docs/specifications/013-authorization.md
docs/specifications/016-the-projection.md
docs/specifications/018-the-fold-bounds-free-text-in-bytes.md
docs/specifications/021-each-party-member-keeps-its-own-log.md
docs/specifications/022-a-client-holds-one-log.md
docs/specifications/024-a-ruleset-declares-its-properties.md
docs/specifications/025-a-sheets-values-fit-its-ruleset.md
docs/specifications/027-a-rulesets-catalogue-holds-entries-of-its-forms.md
docs/specifications/028-a-sheet-refers-to-the-catalogue.md
docs/specifications/029-a-ruleset-declares-derived-values-computed-when-read.md
docs/specifications/032-an-ability-runs-a-procedure-of-steps.md
docs/specifications/035-an-ability-that-asks-waits-in-the-log-and-the-table-waits-with-it.md

## What this is NOT for

- Moving a piece. Step 3 (ruling 1). Until then the DM moves it by hand.
- A value inside a condition, and turning one condition into another. They
  need conditions that hold values, which is the conditions' ticket.
- The turn's budget and a place in the turn order. They need turns, step 3.
- Creating or removing a thing that is not on the board. The campaign holds
  no such things yet.
- An ability that gives or takes an ability. A given ability brings the
  resource it spends with its value, and the player is told; an ability lent
  by a condition is the conditions'.
- Resources with keys (slots per spell level), a refill at a rest or a turn,
  and a threshold that starts a procedure. The first is a form of its own;
  the others need the clock and reactions.
- Damage types, resistance and vulnerability. They are contributions, the
  next ticket.
- An item that lies on the floor. An item is on a sheet or nowhere.
- A limit on how much a place holds. What a character can carry is the DM's
  to judge (the owner, 2026-11-25).

## What could not be established

- Whether an item's number belongs to its form or to the place that holds it.
  Both can meet items 6 and 7. The plan decides.
- Whether the choice of an item is a seventh kind of input or a way for `one`
  to get its options. Both can meet item 11. The plan decides.
- A party member who sees the thief may be sent the thief's sheet with the
  item on it, if the thief is of the party too. That is sight, and stays.
- How a log that perceives both sides of a gift should read it. This ticket
  sends it no more than a theft: the sheets it may hold change, and nothing
  else says so.
