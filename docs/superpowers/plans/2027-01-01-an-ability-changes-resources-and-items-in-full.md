# Plan: an ability changes resources and items in full

- **Ticket:**
  `docs/superpowers/specs/2027-01-01-an-ability-changes-resources-and-items-in-full-design.md`.
- **Base:** `ace4f67`. **Branch:** `feat/effects`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** passes with gaps, read by an agent that did not write the
  ticket, under the dev-cycle `verify-ticket` skill.
- **Run:** searches for every path, symbol and test the ticket names, and
  `go test -run` with three of the named tests, which found none to run.
  **Not run:** `task check`, `task build:client`, `task generate:contract`,
  `requirement-id`, any mutation tool, any end-to-end test. Every other
  statement about the tree below was read or searched for.
- **The owner's word:** the four rulings of 2027-01-01 stand in the ticket and
  are not reopened. The spellings below are the plan's and wait for sign-off.
  The one question put to the owner is answered, under "The owner's answer".

## The verdict

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command | Every path exists; the `view/` files are under `client/src`. `kindFields`, `EffectStep`, `applyDelta`, `handleReferenceChange` and `handleRemoveReference` stand where named. In MapTool the three functions exist, no Java file holds "inventory" or "equipment", and `RE_modifyProperty.mts` takes temporary hit points first and keeps `absorbed` apart from `dealt`. |
| 2. Done is an observation | by command, then reading | No test the ticket names exists. No contract field, loader word or fold arm holds a minimum, an item's number or an item change, so items 1 to 13 and 15 cannot pass today. Item 14 is a guard, as the ticket says. |
| 3. Rules are breakable | by reading | Each rule has an item's test behind it. |
| 4. Scope | by command, then reading | Gap G1. |
| 5. Recorded decisions | by reading | Gaps G2 to G5. |
| 6. Specifications moved | by command, then reading | The section is present and its paths resolve. Gap G6. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | Consumers not listed: `cmd/vtt/serve_compose.go` (`sheetsFit` asks the same faults), `internal/gateway/metadata.go` (the ruleset route), `internal/mcp` (`get_ruleset`'s description), `contract/gen/tools/tools.json`, `client/src/metadata.ts`, `player.ts`, `view/spectator.ts` and `view/naming.ts`, and every test ruleset that writes `format_version` or `places`. | Tasks 1, 3, 4 and 6 |
| G2 | **Item 12 cannot hold on today's forwarding, and the ticket does not say so.** `classify` forwards an `AbilityUsed` and a `UseAsked` to every log that saw the user and the targets. A character robbed in plain sight is one. Its log would hold the ability, the question's wording and the outcome. | D12 |
| G3 | `cutQuestion` leaves `UseAsked.given` whole. A later question of the same use would carry the item chosen earlier to every log that holds it. | D13 |
| G4 | Item 12 says the robbed log names no item. When the thief is a party member in sight, that log is also sent the thief's sheet with the item on it. The ticket's last paragraph allows it ("the sheets it may hold change, and nothing else says so"). The two are read together: no entry says the item was taken. | D12 |
| G5 | Item 4 asks that a blow be read from the batch without the ruleset. What was asked and what it came to are not enough: a spill repeats part of what was asked, and a buffer's share does not. | D2 |
| G6 | SPEC-013, SPEC-018 and SPEC-021 are not named, and each holds text this makes false or short. | Task 8 |
| G7 | Requirement rows besides VTT-1440 go false as worded. | "The requirement rows" |
| G8 | Item 9 lets a place that does not take the item's form refuse the use. With D8 the files always tell it, so that arm of item 9 is a refusal at load. | D8 |
| G9 | An item moved to a sheet that already holds its reference id is not mentioned. Both folds refuse such an addition. | D9 |
| G10 | `resourceFrames` corrects a large difference by passing through zero, which a minimum below zero breaks. | D4 |

Items 1 to 16 do not contradict each other once G4 and G8 are read as above.

The verdict is of the ticket as first written. The ticket's writer has since put
G1, G2, G4, G6, G8 and G9 into it, with the owner's fourth ruling.

## The owner's answer

Asked whether a character in an open fight sees that it was disarmed, the owner
answered on 2027-01-01 that the ruleset says so for each ability. It is ruling 4
of the ticket. D12 carries it.

## Constraints that bind every task

- CLAUDE.md rules 2 to 5 and 8 to 10. No row of `tools/comment-ceilings.txt`
  goes up.
- Rule 9 is answered in the ticket. Nothing further is borrowed.
- The contract grows by new fields alone (ADR-007). No field changes meaning.
- Refusals are chains of `if`, never a `switch` (`tools/mutation-scope.md`).
- No game vocabulary in Go, proto or client: fixtures keep their neutral words.
- No homonyms (2026-11-30). The new words are `buffer` and `spills_into`,
  ADR-012's own notions; `tally`, an item's own number; `noticed`; and `untold`. None
  names a contract message or field today. `warningTally`, a type private to
  `internal/mapdef`, counts repeated warnings; no ruleset, log or person sees it.
  `number`, `count`, `left`, `charges` and `quantity` were rejected: the first
  three are taken in the step format, the fourth is a game's word, and the last
  reads as how many copies there are.
- No default stands in for what a person leaves out (2026-11-08).
- No code for old rulesets or logs (2026-11-28), and none for a nearly
  theoretical case (2026-10-21).
- Refusals a participant reads are in plain words.
- Tests first; each check is seen red by its named break, undone by the inverse
  edit.
- After a change under `client/src`, `task build:client`.
- Requirement ids are allocated by the dispenser after sign-off.

## Decisions

### Resources

**D1. A resource states `buffer` and `spills_into`, each a resource's key.**
Lowering a resource first takes from its buffer, down to the buffer's minimum,
then from the resource. A buffer may have a buffer, which goes first. Raising
touches no buffer. What is left at a bound goes to `spills_into` with its sign
kept, as a change of that resource in full, so its own buffer and spill apply.
Forced by items 1 and 2.

- A rest spills only when its sign is that of the change. A sheet whose current
  already stands above its maximum is pulled down to it by a change of −1, and
  nothing spills.
- A buffer the sheet does not hold takes nothing. A spill with something to
  hand on to a resource the sheet does not hold refuses the use.
- Buffers and spills are the edges of one graph. An edge to nothing declared as
  a resource, and a cycle, its own key included, are refused at load with the
  file and the field. `reached` in `internal/rules/load.go` walks it.
- The cost goes through neither. It is affordable when the current less the
  minimum is at least the cost.

**D2. `ResourceChanged` gains three fields.** `delta` stays what was asked of
this resource, and `new_value` what it stands at.

- `optional int32 changed`: what it changed by. Each fold refuses an entry that
  states it when it is not the difference between the two values.
- `string buffer_of`: on a buffer's share, the resource it was taken for.
- `string spilled_from`: on a spill, the resource whose bound it passed.

Forced by item 4 with items 5 and 14, and by additive evolution. A blow is the
`delta` of the resource struck plus the shares marked `buffer_of` it. A spill
repeats what the entry it came from could not take. What no entry took was
lost. Redefining `delta` was rejected: VTT-1355 and every golden read it as the
amount asked. One field for both ties was rejected by G5.

A use always states `changed`. The projection's corrections never do: nobody
asked for them. The order is buffers, the resource, spills. A buffer that gives
nothing has no entry. The resource the step names always has one, as today.

**D3. A minimum is `int32 min` on `Resource`, zero when not stated.** Forced by
item 3: the maximum is stated the same way, and the ticket gives the unstated
value. Every copy of a `Resource` carries it: the `ResourceAdded` and
`ResourceChanged` arms of both folds, `heldResource`, `actorValues` in
`internal/adventure` and both builders in the conformance suite. An adventure
refuses a current below a stated minimum, beside its refusal of one above the
maximum. The DM's console states it through the raw paste alone; the value
fields beside an added ability stay two (a preference).

**D4. A correction removes and adds where a change cannot land.** That is when
the minimum or the maximum differs, when the present value lies outside them,
or when the difference does not fit `int32`. The two-step path through zero
goes. Forced by G10: with a minimum below zero, a frame of `delta` 0 and
`new_value` 0 is refused by both folds.

### Items

**D5. The number belongs to the form, and is called a tally.** A form may hold
`"tally": {"name": "Charges", "description": "..."}`. Forced by item 8: an
item keeps its number on the way to another place or sheet, and a number that
was the place's would be lost there. It settles the ticket's first open point.

- `Reference`, `ReferenceChanged` and `ChangeReference` gain `optional int32
  tally`, so that 0 is told apart from nothing stated.
- `ReferenceFault` refuses, after the state: an item of a form with a tally that
  states none, one of a form without that states one, a tally below zero, and a
  tally on a reference to an ability. So `add_actor`, `add_reference`,
  `change_reference`, `adventure.Load` and `vtt serve` all refuse it.
- `ReferenceChanged` sets the tally to what it carries, none included, as it
  does the place and the state. A change is sent whole.
- The folds judge no tally, as they judge no place.

**D6. An expression reads `#item.tally`.** `#` reads what a sheet holds now and
`@item.<key>` what an entry says, so no form's key can collide. Any other
`#item` read is refused as today. It is refused at load when the item's form has
no tally. The value is the one the use has left so far. Its operand has the
item's scope and the kind `KIND_CURRENT`, so the projection's cut holds as it
is.

**D7. `"usage": {"tally": {"cost": 1}}` spends it.** The ability must name an
item whose form has a tally, and the cost is a whole number of at least one.
The use appends a `ReferenceChanged` where a resource's cost is appended. A
sheet section shows such abilities under `"tally"`, beside `"at_will"` and
`{"spends": ...}`, since a declared sheet must show every usage (VTT-828).

**D8. Four effects change items.**

| `effect` | Fields |
|---|---|
| `change_item` | `item`, and at least one of `place`, `state`, `by` |
| `move_item` | `item`, `to` (`caster` or `target`), `place`, `state` |
| `remove_item` | `item` |
| `add_item` | `entry`, `place`, `state`, `tally`, `on` |

- `item` is `"used"`, the item the use goes through, or the name an input bound.
  `used` cannot be bound. Nothing is assumed when `item` is left out.
- `state` is required where the place named has states and refused where it has
  none. `tally` on `add_item` likewise follows the form. `by` and `tally` are
  expressions without dice.
- The compiler knows the forms an item can have: the used item's, or those the
  input may offer (D10). Every one of them must be a form `place` holds, and
  must have a tally where `by` is written. Otherwise the ruleset does not load.
- A `state` alone must be one that some place holding such a form names.
- None of these names a place that holds abilities.
- While the use runs, a second copy, a state the present place does not name, a
  tally below zero and an item already gone each refuse the use.
- A change that changes nothing appends nothing, as a condition already set does
  (a preference, for likeness).

`move_item` appends a `ReferenceRemoved` and then a `ReferenceAdded` in the
batch of the use; to the sheet the item is on already, one `ReferenceChanged`.

**D9. A moved or added item takes the first free id.** It keeps its id when the
receiving sheet, as the use has left it, does not hold it. Otherwise it is that
id followed by `-2`, `-3` and on. An added item starts from its entry's id.
Forced by G9 and by `Continue`, which runs the steps again: a random id would
differ between two runs of one use.

`resolveState` lays each actor's references over the state's, as it does
resources. `sheetOf` reads the overlay, so sums, derived values and thresholds
follow (item 10); `holding.references` is replaced, never written into. An item
is known by the sheet and id it had when the use began, and the overlay holds
where it is now, so a name bound before a move still finds it. `apart` clones
the overlay, and `CallStep.run` gives a called procedure no chosen item, as it
gives it no chosen target.

Thresholds are still asked only of resources the use changed. The entry's own
values stay readable after the used item is gone; `#item.tally` is not.

### The question

**D10. Choosing an item is a seventh kind of input, `item`.** It holds `ask`,
`question`, `sheet` (`caster` or `target`), `places`, `as`, and may hold
`forms`. Forced by the format: what `one` binds is a label known at load, and a
`branch` must have an arm for each. An item offered is known only at the table.
It settles the ticket's second open point.

- `places` names places of items, each once. `forms`, when written, leaves out
  items of other forms; each must be one that some place named holds. It is
  there so that an ability drawing a weapon does not offer armour it cannot draw
  (a preference, small, and what makes D8's check at load useful).
- A chosen actor's sheet is reached with `"sheet": "target"` in an `each` over
  `chosen`.
- The name bound holds an item. Any other use of it is refused at load.
- With nothing to offer it asks nothing, and a step on that name does nothing,
  as an `each` over nobody runs no lap.

**D11. What is offered.** Each place of items states `others_may_choose`, true
or false. Left out it is refused, and a place that holds abilities must not
state it. Asked of a party member about another's sheet, only places that say
true are offered, and nothing when that character does not perceive the other.
Asked of the sheet's own character, of the DM or of any other actor, all is
offered. Forced by item 11. The rule goes by who is asked, never by who replies,
so the DM replying for a player's character is offered what the character is.

`Question` gains `KIND_ITEM`, `sheet_actor_id` and `items`, each with the
reference id, the entry id, the entry's name and the place. It states no tally
and no state: ruling 3 shows nobody more of another's sheet. `Given` gains
`optional string reference_id`. The server writes the name into
`chosen_names`. A reply naming anything not offered, whether or not it exists,
is answered "That is not one of the choices." A recorded reply is not judged
again, as a target is not.

### Who is told

**D12. An ability that lets another choose from the target's sheet states
`noticed`, and an unnoticed use is not told to the target's log.** Forced by
ruling 4, item 12 and G2. The projection judges each entry by itself, and
the `AbilityUsed` comes before the `ReferenceRemoved`, so the entry must say it.

- `noticed` is `true` or `false` in the ability's file. It is required of an
  ability that holds, in its own steps or a called procedure's, an `item` input
  on the target's sheet not asked of the target, and refused of any other, with
  the file and the field. No value is assumed.
- Where it is `true`, nothing below applies: the use is sent as any other, and
  D13 alone cuts the items.
- Every `AbilityUsed` of an ability whose `noticed` is `false`, in a `UseAsked`
  too, carries `untold_actor_ids`: each actor the use names but its user.
- A log whose eyes are one of them is withheld the `AbilityUsed`, and the
  `UseAsked` unless it is the one asked. It then holds no question, so the reply
  and the breaking off are withheld by today's rule. `questionTransitions` asks
  the same before it tells a question late.
- A `UseReplied` carries `untold_actor_ids` too, the actor it chooses among them.
  A log of one of them that holds the question, asked before the use named it, is
  told the question closed and not the reply, unless it is the one asked.
- The projection clears the field from every frame, so no character log learns
  that somebody is not told.

The mark is the ability's and not the outcome's. A mark set only on a loss would
let an earlier question, or a failed try, name the theft.

The changes of the sheets are forwarded as today (G4), with the reference id a
fold needs. They gain no cause. Nothing is drawn of them in the Story
(VTT-1154), and no watchable set changes (VTT-1107).

When the target is itself chosen in a question, that first question names nobody
robbed yet and is sent as today; the reply that names it is not.

**D13. Items are cut from every log but the asked one's.** `cutQuestion` clears
`items` and `sheet_actor_id` for a log that is not the asked character's. A
`UseReplied` loses `reference_id` and `chosen_names` when the question held was
an item's and the log is not the asked one's. In `UseAsked.given` both are
cleared from every item reply, whoever was asked: a `Given` does not say, and
the one asked was sent its own reply. Forced by item 12 and G3.

An item given through the use's own reference is named to those who see it by
`AbilityUsed.entry_id`, as today (VTT-1248).

### The rest

**D14. The ruleset format becomes `"7"`.** Every place of items must say
something new. No old format is read.

**D15. The smoke pass meets each form.** Its fixture is built for one ability at
a time, so that a place holding each entry once is not filled by another
ability's needs. The caster holds the used item, and each sheet an item input
reads holds one item of each entry it can offer. Each form with a tally gets
`fixtureResourceFallbackMax`. `picks` gives each item offered, and none. In a
rehearsal alone, an item change that does not fit the fixture's sheet does
nothing, and the steps after it still run: whether a sheet has room is the
table's.

Goldens gain `min` on a resource, `tally` on a reference, `reference_id` on a
reply and the three reference events. A `ResourceChanged` in a golden may state
`changed`, `buffer_of` and `spilled_from`. One that leaves `changed` out wants
it equal to `delta`, and one that leaves a tie out wants none, so the shipped
goldens hold item 14 unedited.

## The words of the refusals

| When | What is said |
|---|---|
| Too little left | `<Item> has <n> <tally's name> left, and <Ability> takes <cost>.` |
| No room, or a state not taken there | `<Item> cannot be put there.` |
| Gone | `<Item> is no longer there.` |
| A tally below zero | `<Item> does not have that much left.` |
| Not offered | `That is not one of the choices.` |
| Another kind's field | `This question asks for an item.` |

"Cannot be put there" says no more on purpose: the receiving sheet may be one
the player has not seen. `add_reference` and the other sheet refusals keep
SPEC-028's shape: `reference "<id>" states no tally, and form "<form>" has one`.

## The requirement rows

**Withdrawn, false as worded:**

| Row | Why | Succeeded by |
|---|---|---|
| VTT-1440 | an input is one of seven kinds | L |
| VTT-1431 | the format is `"7"` | P |
| VTT-1083 | `#item.tally` is read | H |
| VTT-1026 | a change sets the tally too | G |
| VTT-1080 | a reference is also refused for its tally | F |
| VTT-780 | a minimum that differs renews a resource too | D |
| VTT-796 | no path through zero, and a minimum is a bound | D |
| VTT-1456 | a log not told of the use is not told late | O |

**Kept, and read again by Task 8:** VTT-769, VTT-782, VTT-993, VTT-1004,
VTT-1015, VTT-1052, VTT-1077, VTT-1457 and VTT-1464 stay true and say less than
the whole. The register withdraws a row narrower than its rule, so Task 8 rules
on each. VTT-1455 stands: a log never told of a question holds none.

**New:**

- **A.** A step that lowers a resource takes from its buffer first, and one that
  raises it, or an ability's cost, leaves the buffer as it was.
- **B.** What a change cannot take at a bound is asked of the resource it spills
  into, and a use spilling into one the sheet does not hold appends nothing.
- **C.** A ruleset whose buffers and spills name no resource, or come back to
  where they began, does not load, and the refusal names the file and the field.
- **D.** VTT-780's and VTT-796's statement with the minimum beside the maximum,
  and a removal and an addition wherever a change cannot land.
- **E.** Both folds stop a resource at its sheet's minimum, zero when none is
  stated, and refuse a change whose stated difference is not the one made; every
  change a use makes states what was asked, what it came to, and whose buffer or
  spill it was.
- **F.** VTT-1080's statement with the tally: stated exactly where the form has
  one, and never below zero.
- **G.** VTT-1026's statement with the tally.
- **H.** An expression reads the tally of the used item as the use has left it,
  and no other `#item`.
- **I.** A use that takes more than its item has left appends nothing and says so
  in plain words.
- **J.** An ability changes an item's place, state or tally, removes it, adds
  one, or moves it to another sheet with its tally, in the batch of the use; one
  that does not fit leaves the whole use unwritten.
- **K.** A later step, a derived value and a threshold read the items as the use
  has left them.
- **L.** VTT-1440's statement with seven kinds.
- **M.** A place of items that does not say whether others may choose there does
  not load.
- **N.** A party member asked about another's sheet is offered only items in
  places that allow it, and only of an actor it perceives; everyone else asked
  is offered every item in the places named.
- **O.** An unnoticed use, its questions and its end are sent to no log of an
  actor it is used on, but a question asked of that actor, or asked before the
  use names it, and the end of either.
- **S.** An ability in which another chooses from the target's sheet and that
  does not state `noticed`, or one that states it where no other chooses, does
  not load, and the refusal names the file and the field.
- **P.** VTT-1431's statement with format `"7"`.
- **Q.** Which items a question offered, and which was chosen, reach no character
  log but that of the character asked.
- **R.** A window shows an item's tally under its form's name, and the items a
  question offers to whoever may reply.

**The ids**, allocated after sign-off on 2027-01-01. E is three rows and J is
two, one rule each; T is VTT-1456's successor, which O alone does not state.

| Rule | Id |
|---|---|
| A | VTT-1489 |
| B | VTT-1490 |
| C | VTT-1491 |
| D | VTT-1492 |
| E1 | VTT-1493 |
| E2 | VTT-1494 |
| E3 | VTT-1495 |
| F | VTT-1496 |
| G | VTT-1497 |
| H | VTT-1498 |
| I | VTT-1499 |
| J1 | VTT-1500 |
| J2 | VTT-1501 |
| K | VTT-1502 |
| L | VTT-1503 |
| M | VTT-1504 |
| N | VTT-1505 |
| O | VTT-1506 |
| P | VTT-1507 |
| Q | VTT-1508 |
| R | VTT-1509 |
| S | VTT-1510 |
| T | VTT-1511 |

## Tasks

Each task is one commit and leaves the tree green.

### Task 0: sign-off and ids

The owner signs. The dispenser allocates ids for A to S. Files: this plan.

### Task 1: the contract, the folds and who is sent what (D2 to D5, D12, D13)

Files: `contract/vtt/v1/events.proto`, `commands.proto`, `contract/gen`,
`contract/testdata` (`expected_tools.json` and the dumps among it),
`contract/roundtrip_test.go`; `tools/toolgen/main.go` and `cmd/vtt/tools.json`,
which change with the contract; `internal/engine/apply.go`, and `state.go` if
the dump names its fields; `internal/gateway/convert.go`;
`internal/perceive/projection.go`; `internal/eventgen/model.go`, so that drawn
logs hold a minimum, a tally and `changed`; `client/src/fold.ts`, `state.ts`;
`cmd/vtt/webdist`.

Tests first: `TestAResourceStopsAtItsMinimum` in `internal/engine` and its
client twin, over one committed log and one dump; both folds refuse a `changed`
that disagrees; `TestANoticedDisarmingIsToldWithoutTheItem` and
`TestAnUnnoticedTheftIsNotToldToTheOneRobbed` in `internal/perceive`, over
entries built by hand, with a creature as the thief. The second reads every frame the
robbed log is sent for an ability, a question, a reply, a second question and an
end. It also reads the log of the one asked and of a party member looking on, a
log that opens while the question is open, and the spectator's perch moving to
the one robbed.
Corrections: a minimum that differs, a value below zero within a minimum, and a
difference past `int32`, each folded by the real fold.

True when done: they pass, and every other projection test is unchanged. Breaks:
drop `Min` in the `ResourceChanged` arm; drop `Tally` in the `ReferenceChanged`
arm and in `heldAs`; skip the `changed` check; skip the `untold` test in
`classify`, and then in `questionTransitions`; leave `given` uncut; leave
`untold_actor_ids` uncleared; restore the path through zero.

### Task 2: resources in a use (D1, D2, D3)

Files: `internal/rules/format.go`, `load.go`, `resolve.go`, `steps.go`,
`schema/ruleset.schema.json`; `internal/rules/conformance/conformance.go` for a
golden's new fields and both its sheets' minimum;
`internal/adventure/format.go`, `load.go` and `compile.go` for the minimum (D3);
`client/src/view/spectator.ts` and `cmd/vtt/webdist`, so the Events panel says
what was asked and what it came to.

`applyDelta` becomes the one place a change is split, and answers the entries it
made. The cost calls the plain change beneath it.

Tests first: `TestABufferIsEmptiedFirst`, `TestAChangePastABoundSpillsOver`,
`TestAResourceStopsAtItsMinimum` and
`TestAChangeSaysWhatWasAskedAndWhatItCameTo` in `internal/rules`, and
`TestATieBetweenResourcesIsChecked`. Each batch is also folded by
`engine.Apply`, which holds the two to one arithmetic. Cases: a buffer of a
buffer; one that takes all; a raise; a cost; a chain of three; a rest of the
other sign; a spill with nothing left into a resource not held. In
`internal/adventure`, `TestAnAdventuresResourceCarriesItsMinimum`: the compiled
actor holds it, and a current below it is refused.

True when done: they pass, and every shipped golden is unchanged but for its
compiled dump if the dump gains a line. Breaks: take from the buffer on a raise;
send the cost through the buffer; spill when the signs differ; lose the chain's
third link; drop the minimum in an adventure's actor and in a golden's; skip its
refusal; read only spills in the cycle check; swap `buffer_of` and
`spilled_from`.

### Task 3: forms, places and sheets (D5, D11's field, D14)

Files: `internal/rules/format.go`, `load.go`, `sheet.go`, `ruleset.schema.json`;
`internal/gateway/reference_change.go`, `metadata.go`; `internal/adventure`
(`format.go`, `load.go`, `compile.go`) and its conformance dump;
`cmd/vtt/serve_compose.go` if its words change; `internal/mcp` for
`get_ruleset`'s description; `tools/toolgen/main.go`, whose texts for
`add_actor`, `add_reference` and `change_reference` say when the tally is
required; `internal/rules/conformance/conformance.go` for fixtures with a tally;
both shipped rulesets' `ruleset.json`; every test ruleset. `add_actor` needs no
code: `sheetFault` asks `SheetReferenceFault`.

Tests first: `TestAnItemEntersWithItsNumber` in `internal/gateway`, by every
command and for an addition with 0; its twin for an adventure's actor and for
`vtt serve`; a form's and a place's new fields refused and kept;
`TestAnItemHoldsItsOwnNumber`'s half about sheets; the route serves a form's
tally and a place's `othersMayChoose`, and no such field of a place that holds
abilities.

True when done: they pass, and no ruleset in the tree states format `"6"`.
Breaks: read a missing tally as 0; judge the tally in `add_reference` only;
default `others_may_choose` to false; let `referenceSheetFault` build its
reference without the tally.

### Task 4: an ability changes items (D6 to D9)

Files: `internal/rules/procedure.go`, `compile.go`, `expr.go`, `steps.go`,
`resolve.go`, `derived.go`, `reads.go`, `sheet.go`, `load.go` for the usage and
the sheet's section, `schema/ability.schema.json`, `procedure.schema.json` and
`ruleset.schema.json`; a new `internal/rules/items.go` for the overlay and the
four effects; `internal/rules/conformance/conformance.go` (the compiled dump,
the smoke pass, the golden events); `internal/gateway/metadata.go` for the
usage.

Tests first: `TestAUseSpendsItsItem`, `TestAnAbilityChangesItems` and
`TestALaterStepReadsTheChangedItems` in `internal/rules`, over the used item;
the rest of `TestAnItemHoldsItsOwnNumber`;
`TestAnItemChangeThatDoesNotFitWritesNothing` in `internal/gateway`, which reads
the log's head before and after. Cases: a move to a sheet holding that id, and
holding that id and its `-2`; a move and then a change through the same name; a
removal and then a read of the tally; an arm not taken that removes the item,
which must leave it for the arm taken.

True when done: they pass, and each batch folds in `engine.Apply`. Breaks: write
into the state's map instead of the overlay; leave the overlay out of `apart`;
let `sheetOf` read the state's references; always keep the id; skip `CopyFault`;
append the addition before the removal.

### Task 5: a question offers items (D10 to D13, D15)

Files: `internal/rules/input.go`, `procedure.go` and `format.go` (`noticed`
among them), `resolve.go` (the `untold` mark), `schema/procedure.schema.json`,
`schema/ability.schema.json`;
`internal/rules/conformance/conformance.go`; `tools/toolgen/main.go` and
`cmd/vtt/tools.json` for `reply_to_question` and `get_state`;
`internal/rules/testdata/proving-grounds`, which gains every new form, with
`TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps`, which pins it.

Tests first: `TestAQuestionOffersItemsByPlace`, for a party member, its own
sheet, the DM, a creature, an unseen target, and the DM replying for a party
member; the chosen-item halves of Task 4's tests; a reply after a restart moves
the item under the id a rerun gives; a use with two item questions; the smoke
pass takes every item and none; `noticed` left out, and written where nobody
else chooses, each refused, also through a called procedure. `internal/gateway`
gains one test that runs an unnoticed theft and a noticed disarming through the
real commands and reads all the logs, so Task 1's hand-built
entries and the resolver's are held to each other.

True when done: they pass. Breaks: offer by who replies; skip sight; skip the
place's word; tell apart an item not offered and one that does not exist; judge a
recorded item again by sight; write no `untold_actor_ids` on a `UseAsked`, and then on a `UseReplied`; read a
missing `noticed` as false; look for the input in the ability's own steps alone.

### Task 6: the browser (D5, D7, D10)

Files: `client/src/metadata.ts`, `player.ts`, `commands.ts`, `view/player.ts`,
`view/dm.ts`, `view/question.ts`, `view/spectator.ts`, `view/naming.ts`,
`view/feed.ts` if its closed lists must name something new; `cmd/vtt/webdist`.

- The sheet and a button's title show the tally under its form's name. A button
  whose item has too little left reads as one that cannot be paid does today.
- The console has a tally field when adding an item whose form has one, empty,
  and in the row of a held one, with its present value. Nothing typed, or no
  whole number, sends nothing and says so. A change sends the tally whole.
- A question's items are buttons: the item's name and its place's, and on the
  asked character's own sheet its tally, which the window holds already.
- The Events panel names the item, the two sheets, the tally, the buffer and the
  spill, and the item chosen. A character's Story names no item chosen by
  another.

Tests first, under `client/test`: each line above; a reply sends
`referenceId`; a refused reply keeps what was chosen; what is typed in a tally
field stays over a repaint; the Story of a log without the item names shows
none. Breaks: send 0 for an empty field; draw the key for the name; leave the
tally out of a change of place.

### Task 7: shipped content, guides and a scenario (items 15 and 14)

Files: `rulesets/dnd45e-minimal` (its `version` goes up), its goldens, compiled
dumps and guide; `rulesets/tavern-brawl/guide.md`; the `adventures` that should
show it, with their goldens; `cmd/vtt/scenario_goldens_test.go`'s scenario;
`client/e2e` for one draw.

- `temp_hp` is `hp`'s buffer. A sheet without it is as before, so no statblock
  must change.
- `draw-weapon` asks the user which weapon of `carried`, by the two weapon forms,
  and puts it in `wielded`.
- `disarm` rolls, and on a hit asks the user which weapon of the target's
  `wielded`, and moves it to the user's `carried`. No item lies on a floor here.
- `wielded` lets others choose. `worn` and `carried` do not.
- The guides say how each form is written. Every example in them loads, by the
  tests that hold the guides today. Both say
  what `noticed` decides. `disarm` is noticed; the unnoticed form stands in
  `proving-grounds` and in the guides.

True when done: conformance passes for both, and no golden that was there before
is edited but for the compiled dumps. Breaks: drop `buffer` from `hp`; set
`wielded` to false; write a wrong `changed` in a golden.

### Task 8: the register, the records and the gate

Files: `docs/requirements.md`; the specifications the ticket lists; and

- **SPEC-013**: what `referenceSheetFault` refuses, and the sentence that only
  the DM and the agent change what a sheet refers to. They alone command it; an
  ability may do it.
- **SPEC-018**: its table of what holds each text gains `buffer_of`,
  `spilled_from`, `untold_actor_ids`, the question's items and
  `Given.reference_id`, and its searches are run again. A reference id may now
  come from `Resolve`.
- **SPEC-021**: a log that opens or resumes while a question is open is told it
  by O, not by VTT-1456.

Sentences in the listed ones that go false, found by reading: SPEC-028's "A
reference carries no number", its "no player changes" and its account of where
reference events come from; SPEC-035's "six forms" and its statement that a menu
made from a sheet cannot be written; SPEC-032's list of effects; SPEC-024's
format and its refusal of `#item`; SPEC-016's path through zero and what
`heldReference` holds. SPEC-016 also records that one who sees a use may be sent
none of it, and why.

The task writes the implementation report and runs `task check`, whole. Breaks:
none; the chain's own gates hold the rows.

## Settled without a question

- **The party member looking on is told of the use**, without the item, when it
  saw both. Sight decides, as for every use.
- **A failed unnoticed theft is as silent as one that succeeds** (ruling 4).
- **Looking is enough.** An ability that lets another choose from a sheet and
  then only changes that item's state states `noticed` too. One rule is kept
  rather than two.
- **Several targets.** When one unnoticed use may take from several, none of
  them is told of it, the ones not robbed included.

## For Phase 4a

- Rob a character watched by a spectator, by its player and by its player's other
  character; open and close each window while the question is open.
- Move an item back and forth between two sheets that hold its id.
- Steal the armour a derived value sums, then attack in the same use.
- Spend the last of an item, then use it again; spend it and remove it in one use.
- Restart the server between the question and the reply.
- Lower a resource from above its maximum, and raise one from below its minimum.

## What could not be established

- Which entries of `tools/mutation-equivalents.txt` sit on code this moves; the
  whole mutation run alone sees them go stale.
- Whether `internal/eventgen`'s own tests need the new effects, or only the new
  fields. Task 1 finds out.
- Whether the fixture built per ability changes what today's smoke pass reaches
  in a ruleset whose derived values sum a place. Task 4 compares both shipped
  rulesets before and after.
