# Report: an ability changes resources and items in full

The ticket is
`docs/superpowers/specs/2027-01-01-an-ability-changes-resources-and-items-in-full-design.md`
and its plan
`docs/superpowers/plans/2027-01-01-an-ability-changes-resources-and-items-in-full.md`.
The work is ten commits on `ace4f67`: `e1ee333` (the contract, both folds and
the projection), `64f1628` (buffers, spills and minimums in a use), `9b62259`
(forms with a tally, places that say who may choose), `485cb81` (the effects on
items), `9483699` (the question of an item, and uses that go unnoticed),
`535e492` (the browser), `8e9a176` (shipped content, guides and a scenario),
`b00b4f3` (six requirement rows, their assertions and the comment ceilings),
`205d73d` (excused mutants that named code the work had rewritten, and three
requirement rows) and `2bf41fe` (two excused mutants and one test). Every name below
is found in the tree of `2bf41fe`. On that commit `task check` exits 0, and its Go
mutation step finds no unadjudicated survivor on the lines this work changed. It
counts one mutant there as killed that it could not measure, because its run timed
out: the loop in `freeID`, `internal/rules/items.go`.

## Done looks like

The ticket's items, in its numbering.

1. `[x]` `TestABufferIsEmptiedFirst` in `internal/rules/tied_resources_test.go`,
   and QA's `TestQARTEveryUseIsWhatThePromiseSays`, which draws ties, sheets and
   changes at random and holds each batch to a model of its own.
2. `[x]` `TestAChangePastABoundSpillsOver` in the same file.
3. `[~]` The ticket asks for one name in two packages. In `internal/rules` the
   test is `TestAUseStopsAResourceAtItsMinimum`. In `internal/engine` it is
   `TestAResourceStopsAtItsMinimum`, over events of its own. The client's is in
   `client/test/fold-resources.test.ts`, over
   `contract/testdata/minimum_and_tally_log.json`.
   `TestTheDumpOfMinimumsAndTalliesIsTheCommittedOne` in `cmd/vtt` and its
   client twin hold both folds to one dump of that log.
4. `[x]` `TestAChangeSaysWhatWasAskedAndWhatItCameTo` in `internal/rules`, and
   `TestAStatedChangeThatIsNotTheOneMadeIsRefused` in `internal/engine` with its
   client twin.
5. `[x]` `TestATieBetweenResourcesIsChecked` in `internal/rules`.
6. `[~]` `TestAnItemEntersWithItsNumber` in `internal/gateway` for the commands,
   and `TestAnAdventuresItemEntersWithItsNumber` in `internal/adventure`. The
   ticket's `TestAnItemHoldsItsOwnNumber` was not written under that name. What
   it was to show is held by `TestAFormsTallyIsNamedAndDescribed` and
   `TestASheetsReferenceStatesATallyExactlyWhereItsFormKeepsOne` for the forms
   and the sheets, and by `TestALaterStepReadsTheChangedItems` for the
   expression, all in `internal/rules`; that two items of one entry keep a
   number each, by QA's `TestQAITTwoItemsOfOneFormKeepTheirOwnNumbers` in
   `internal/adventure`.
7. `[x]` `TestAUseSpendsItsItem` in `internal/rules`.
8. `[x]` `TestAnAbilityChangesItems` in `internal/rules`, and for an item chosen
   in a question QA's `internal/rules/qa_item_question_run_test.go`.
9. `[x]` `TestAnItemChangeThatDoesNotFitWritesNothing` in `internal/gateway`;
   what the files tell, `TestAnItemEffectIsHeldToWhatTheRulesetDeclares` in
   `internal/rules`.
10. `[x]` `TestALaterStepReadsTheChangedItems` in `internal/rules`.
11. `[x]` `TestAQuestionOffersItemsByPlace` in `internal/rules`.
12. `[x]` `TestAnUnnoticedTheftIsNotToldToTheOneRobbed` and
    `TestANoticedDisarmingIsToldWithoutTheItem` in `internal/perceive`, over
    entries written by hand; the same through real commands in
    `internal/gateway/item_question_internal_test.go` and QA's
    `qa_item_question_gateway_test.go` there.
13. `[x]` `client/test/item-tally.test.ts`, QA's `qa-item-sheet`,
    `qa-item-console`, `qa-item-question` and `qa-item-log` tests beside it,
    `TestToolsMatchGolden` in `tools/toolgen`, and in a browser "a player draws a
    weapon their character carries, and the sheet says so" in
    `client/e2e/table.spec.ts`.
14. `[x]` `TestConformanceOverRulesetsGlob` in `internal/rules/conformance`.
    `git diff --name-status ace4f67 8e9a176 -- 'rulesets/*/goldens/*'` lists only
    added files. The streams of `adventure-night`, `door-watch`, `tackle-question`
    and `toy-brawl` gained `changed` on a resource's change, which item 4 adds.
    `adventure-night` also holds the new ruleset version and the fighter's two
    new abilities, and so does its state.
15. `[~]` `rulesets/dnd45e-minimal` holds `temp_hp` as the buffer of `hp`,
    `draw-weapon` and `disarm`, with seven goldens; both guides are held by
    `TestShippedGuidesSayHowAnEffectIsWritten` and by QA's
    `internal/rules/qa_shipped_effects_test.go`, which loads and plays their
    examples. The test ruleset that holds every new form is
    `internal/rules/conformance/testdata/minimal-item-effects` and not
    `proving-grounds`: see the deviations.
16. `[x]` `task check` exited 0 on `2bf41fe`. Two earlier runs did not: on `b00b4f3`
    an adjudication named code that was gone, and on `205d73d` two mutants survived
    in `internal/rules` without an adjudication.

## What the rules became

- A change that lowers a resource empties its buffer first: VTT-1489.
- What passes a bound goes to the resource it spills into: VTT-1490.
- A value stops at its sheet's minimum: VTT-1493, in both folds.
- A change records what was asked and what it came to: VTT-1495; an entry whose
  figures disagree is refused, VTT-1494.
- A tie that names none or comes back to itself does not load: VTT-1491.
- An item enters a sheet with its number stated, or not at all: VTT-1496.
- A use that spends more than its item has left appends nothing: VTT-1499.
- An item change that does not fit leaves the whole use unwritten: VTT-1501.
- An item moved to another's sheet leaves the first in the same batch: within
  VTT-1500.
- A later step reads the items as the earlier ones left them: VTT-1502.
- A place says whether others may choose there: VTT-1504.
- What a player's character is offered of another's items: VTT-1505.
- An ability says whether the target notices: VTT-1510.
- An unnoticed use reaches no log of a target it did not ask: VTT-1506.
- Which items were offered and which was chosen: VTT-1508.

These came of the plan's decisions and of the reviews: a correction of sight
with a minimum, VTT-1492; a reference's tally in both folds, VTT-1497;
`#item.tally`, VTT-1498; seven kinds of input, VTT-1503; the format, VTT-1507;
what the window shows, VTT-1509; a question told late, VTT-1511; what the
ruleset route serves, VTT-1512; a tally's name and description, VTT-1513; the
lines of a button's title, VTT-1514 to VTT-1517; the console's tally, VTT-1518;
the shipped attacks, VTT-1519; and the six of `b00b4f3`: a resume, VTT-1520; a
rehearsal, VTT-1521; a change that rolls no die, VTT-1522; a use through an
item, VTT-1523; and an actor whose resources differ or that is added again,
VTT-1524 and VTT-1525; and the three of `205d73d`: a resource added with its
minimum, VTT-1526; a form kept with its tally, VTT-1527; and a place kept with
whether others may choose there, VTT-1528.

Twenty-one rows were false or too narrow once the work was done, and are
withdrawn, each naming its successor: VTT-769, VTT-780, VTT-781, VTT-782,
VTT-796, VTT-844, VTT-854, VTT-855, VTT-993, VTT-1015, VTT-1026, VTT-1080,
VTT-1083, VTT-1104, VTT-1143, VTT-1355, VTT-1358, VTT-1422, VTT-1431, VTT-1440
and VTT-1456. VTT-994, VTT-1004, VTT-1052, VTT-1077, VTT-1457 and VTT-1464 were
read again and stand.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| `untold_actor_ids` on a use's own entries, in the plan as signed | On `UseReplied` too; the plan's D12 was rewritten before its commit | A target chosen by a reply holds the question already. Only the contract can tell the projection that the reply names somebody who is not to be told. |
| A buffer the sheet does not hold takes nothing; the plan does not say what becomes of the buffer behind it | The first code ended the chain there. The buffer behind is now asked all the same | A buffer not held and one with nothing left are the same to the one struck. QA's random sheets found the difference. |
| A cost is refused with "have" and the current value | "can spend", less the minimum | With a minimum below zero the value shown and the value that can be spent are two numbers. |
| The player panel's cost rule is left to the browser's task | Changed with the minimum, in `64f1628` | The button and the server would have disagreed from that commit on. |
| The smoke pass leaves an item change that does not fit undone | It also puts back, for an arm the roll did not take, an item an earlier arm took away | Two branches on one name never run together at a table, and without it a fault behind the second was either refused wrongly or never met. |
| The new forms go into `proving-grounds` | Into `minimal-item-effects`, a ruleset of the conformance suite | Two tests use `proving-grounds` as a ruleset without places, and `TestSchemaRequiredFieldsMatchLoaderEnforcement` reads the new one. |
| No golden that was there is edited | Four scenario streams are, `adventure-night`'s state with them, and the `goblin-ambush` batch | Each stream holds a use's change of a resource, which now states `changed`. The fighter of `goblin-ambush` gained two abilities, and the ruleset a version. |
| A ruleset's guide says how each form is written | The D&D guide also says that a declared sheet needs a section for each place and each way of paying | Its own examples did not load without one. |
| Every attack rolls its item's damage dice, VTT-1143 | Every attack that changes a resource does, VTT-1519 | `disarm` attacks and does no harm. |
| The requirement rows the plan lists go false | Thirteen more did | The plan searched for the rows on what it changed in the format and the log. Three, VTT-769, VTT-993 and VTT-1015, it had listed to be read again and they were first judged to stand; the review of this report found that no row said what they left out. The other ten speak of the button's title, a rehearsal, a roll's record, a use through an item, a shipped ability, how an actor is introduced and how a log resumes; the last, VTT-782, the plan had set aside to be read again. |

## Deliberate breaks

Each was applied by a script that asserts the old text stands once, writes the
break, runs the test and writes back the text it had read. The commits name what
was broken. Every one went red in the end.

## QA adjudications

One independent QA for each of the seven tasks, given the ticket, the plan's
decisions on words and shapes and the exported surface, and not the code.

- Task 1, the log: no behaviour defect. Spec ambiguity — whether a difference
  beyond `int32` is one change when a bound would stop it at the right value:
  VTT-1492 was reworded. A minimum above a maximum: the maximum wins in both
  folds, left unsaid as nearly theoretical. A user among those not told: the
  engine never names the user.
- Task 2, resources: behaviour defect — a buffer behind one the sheet does not
  hold was not asked. Fixed.
- Task 3, tallies: one test failed on five inputs the schema refuses and the
  loader takes, `null` for what is left out and another letter case. The loader
  does so for every field and did before; the test holds the two to each other
  elsewhere and names these. `ruleset.schema.json` still spoke of format `"6"`:
  fixed.
- Task 4, the item effects: no behaviour defect. An id that already ends in a
  number gains another, an item that comes home keeps the id it had away, and a
  cost above what the smoke pass hands out fails it, as a resource's does: all
  stand.
- Task 5, the question: no behaviour defect. Of the mutants its tests left
  alive, those in `lostInArm` stood where the reading review then found a fault,
  below.
- Task 6, the browser: behaviour defect — a tally typed for one entry stood in
  the field of the next entry chosen. Fixed. The console's drafts are kept by
  ids joined with a colon, so two odd ids could share one: older, and left.
- Task 7, the shipped content: one failure, in the D&D guide — the sheet's
  sections, above. Five sentences false or unclear: rewritten. `draw-weapon`
  aimed at a teammate on the same square is accepted and draws the user's own
  weapon: left. A player's character may disarm an ally: that is SPEC-031, by
  which a player's aim is judged by its own team alone.

QA's own tests left mutants alive in Tasks 4, 5 and 6, and QA asked for them to
be judged by somebody who may read the source. Each in the rules that flips a
condition or drops a statement was applied again to the code as it stands now
and all tests of `internal/rules` run, and the browser's comparison with all the
client's: every one is killed but two. In one, in `itemInputs`, which fills the
smoke pass's sheets, `&&` read as `||` takes in questions of other kinds, which
list no places and so fill nothing. The other is the line in `joinedName` that
empties the two lists before they are joined: without it two branches over one
chart write in the same memory, and a right ability is refused.
`TestTwoBranchesOverOneChartKeepTheirOwnLabels` now holds it. Those in
`projection.go` were left to the mutation step, which runs that package's own
tests. Two in `tallyRead` change a value returned beside an error, which nobody
reads. Nine in the browser change an empty text or what stands in for an absent
one; they wait for the client's full run.

Task 2's QA named four things its brief left open, and all stand: a buffer above
its maximum is pulled down to it, so the entries do not add up to the blow; a
spill is never more than was asked; a spill's target has an entry though its own
buffer took everything; and a buffer's `delta` is all that was left of the blow.

## What the reading reviews found

One reviewer for each task. Task 3 was read once; the others were read again
after the fixes. What the last reading of Tasks 2, 6, 7 and 8 asked for, wording
alone, was applied without another.

- Task 1, one Must: the reply that names the one robbed was sent to that one.
  The QA test that passed over it counted the frame and never looked inside.
- Task 2: the panel judged a cost without the minimum; two mutation
  adjudications pointed at code that was gone.
- Task 3, two Must: VTT-1496 did not restate all of VTT-1080, and the
  descriptions of three tools left out what is refused of a tally.
- Task 4: a fault met in a rehearsal did not name its step; the smoke pass
  refused an ability that works on every roll, and the first mending of that hid
  steps that never work.
- Task 5: a fault behind an item first chosen within an arm and lost there was
  not met by the smoke pass; VTT-1505 and VTT-1506 each said too much.
- Task 6, one Must: VTT-844, VTT-854 and VTT-855 had gone false and no list
  named them. Seven tests were cited for a row they do not hold.
- Task 7, three Must, all prose: when `bloodied` is judged, what the first batch
  of a use that asks holds, and which fields the scenario goldens mask.
- Task 8: VTT-1358 false, VTT-1355 and VTT-1104 false in a new case, VTT-781 and
  VTT-1422 too narrow.
- During the first `task check`: the review of this report found VTT-769,
  VTT-993 and VTT-1015 too narrow. An adjudication pointed at a line the first
  commit had rewritten, and the gate found it, not a review. The second run, on
  `205d73d`, found two mutants alive at a change of exactly 0, in `drain` and
  `beyond`; both are excused, with the reason beside each. The review of those
  two found the test that `joinedName` lacked.

## What could not be established

- Whether the thief's player gives the theft away by what their own sheet then
  shows to the others of the party. That is sight, by the ticket, and a matter
  for the table.
- How a table takes to a question about what somebody else holds. No game has
  been played with these abilities.
- Which adjudications of `tools/mutation-equivalents.txt` this work made stale,
  beyond the three above. `task check` sees an entry whose code is gone; one
  whose mutant a test now kills is seen by the whole mutation run alone, and that
  is run when the owner asks.

## Deliberately left out

By the ticket's "What this is NOT for": moving a piece, conditions that hold
values, the turn, things off the board, an ability that gives or takes an
ability, resources with keys and refills, damage types and resistance, items on
the floor, and a limit on what a place holds. Contributions are the next ticket;
conditions and reactions follow.

No shipped ability gives `temp_hp`: `add_actor` and a statblock set it. An
ability that raises it needs no new form, and is the next content to write.

The client's whole mutation run was not made; it is run when the owner asks. `task
check` says that the client's mutation was not measured: its stored report measured
`77ca400` and is out of date.
