# An ability use records how each total was reached — report

Ticket: `docs/superpowers/specs/2026-12-27-an-ability-use-records-how-it-was-reached-design.md`.
Plan: `docs/superpowers/plans/2026-12-27-an-ability-use-records-how-it-was-reached.md`.
Branch `feat/testimony-with-sources` from main `f512b27`. One code commit,
`2b3efb7`, which holds the ticket, the plan, the register rows and the code.
Every code reference below is to `2b3efb7`.

The work is ADR-012's step 1, item 7, under blueprint principle 29: an
outcome a ruleset computes says what it was made of. Before it an
`AbilityUsed` held each roll's expression, dice and total, and one sentence
that printed the total a roll was compared with to every seat.

## Done looks like

The ticket's items, in its numbering.

1. **Each roll names its target and each die's size.** `[x]`
   `internal/rules/use_record_test.go#TestEachRollNamesItsTargetAndEachDiesSize`;
   through the gateway,
   `internal/gateway/ability_record_test.go#TestTheDMAndTheAgentAreSentAUsesWholeRecord`.
   VTT-1237, VTT-1239.
2. **Each roll carries the values its expression read.** `[x]`
   `use_record_test.go#TestARollCarriesEachValueItsExpressionReadInOrder`,
   which also holds the operands to the order `Expr.ScopedRefs` walks;
   `#TestARollReadingNothingCarriesNoOperand`;
   `#TestAChangeThatRollsNoDiceRecordsARoll`. VTT-1240, VTT-1238.
3. **A derived value read carries its parts.** `[x]`
   `#TestAnOperandOfADerivedValueCarriesItsPartsAndNoOtherDoes`,
   `#TestAnOperandsPartsAreAsTheUsesChangesSoFarLeftThem` and
   `#TestAUseWhoseOperandOrPartIsOutsideTheWireRangeIsRefused`. VTT-1241.
4. **What a roll was compared with is recorded, with how it was reached.**
   `[x]` `#TestEachTargetOfAResolutionHasWhatItsRollWasComparedWith` and
   `#TestAnAbilityWithNoResolutionRecordsNothingCompared`;
   `internal/rules/resolve_v2_test.go#TestResolveV2VsExpressionWithDiceRecordsInOrder`
   for a compared expression that rolls. VTT-1242, VTT-1243.
5. **`Outcome` is unchanged.** `[x]` The tests VTT-473 names, green, and
   `check:breaking` (below).
6. **The summary line carries no compared total.** `[x]`
   `#TestTheSummaryNamesEachBranchAndRollAndNothingCompared` and
   `internal/rules/qa_ability_outcomes_test.go#TestQAASTheOutcomeSummaryCarriesNoComparedValue`,
   the test that until this ticket asserted the opposite. VTT-1244.
7. **The event names the item.** `[x]`
   `#TestAUseThroughAnItemNamesTheReferenceAndTheEntry` and
   `#TestAUseOfAnAbilityThatDrawsNoItemNamesNeither`. VTT-1245.
8. **The world log, the DM and the agent hold the whole record.** `[x]`
   `ability_record_test.go#TestTheDMAndTheAgentAreSentAUsesWholeRecord`,
   which reads the world log and holds each seat's frame equal to it.
   The use in that test draws no item and reads no derived value, so items
   3 and 7 are shown present only in `internal/rules`; at the gateway they
   rest on each seat's frame being equal to the log's.
9. **A player is sent no compared total.** `[x]`
   `internal/perceive/ability_cut_internal_test.go#TestNoLogIsSentWhatARollWasComparedWith`;
   `ability_record_test.go#TestAPlayerIsSentAPartyMembersUseWithoutWhatItWasComparedWith`
   for the live frame and
   `#TestACharactersLogHoldsACreaturesUseWithoutItsValues` for the
   character's log read through a catch-up. VTT-1246.
10. **A player is sent a party member's values and no creature's.** `[x]`
    `ability_cut_internal_test.go#TestALogIsSentAnOperandOnlyOfAPartyMembersSheet`,
    `#TestALogIsSentNoDicelessRollAnOperandWasCutFrom` and
    `#TestALogIsSentNoDieSizeOfARollAnOperandWasCutFrom`. VTT-1247,
    VTT-1250, VTT-1251. The item changed during review; see "The reading
    reviews".
11. **A player is sent a party member's item and no creature's.** `[x]`
    `#TestALogIsSentTheItemOnlyOfAPartyMembersUse`. VTT-1248.
12. **Cutting a copy cuts nothing else.** `[x]`
    `#TestACutUseKeepsEveryOtherFieldAndTheEventItWasCutFrom`.
13. **The Events panel shows the breakdown.** `[x]`
    `client/test/use-breakdown.test.ts`, its tests, and
    `client/test/qa-use-breakdown.test.ts`. VTT-1249.
14. **The Story is unchanged.** `[x]` The tests VTT-1232 named before this
    ticket, green and unedited; the row gained one, in
    `client/test/qa-use-breakdown.test.ts`.
    `use-breakdown.test.ts#the Events panel writes a use's breakdown after
    its line` also holds the Story's line to `describe`'s.
15. **The gate.** `[x]` `task check` on `2b3efb7` ended 0, and
    `check:breaking` listed no objection under its heading. See "The gate".

## What the rules became

The ticket listed thirteen rules, VTT-1237 to VTT-1249, allocated after the
owner's sign-off. Two more were allocated during the reading review, each
for a way a player's copy still stated a creature's value:

- VTT-1250: a player or a spectator is sent no roll that rolled no dice and
  from which an operand was withheld.
- VTT-1251: a player or a spectator is sent no die's size of a roll from
  which an operand was withheld.

VTT-1238's wording narrowed from "every change" to "every resource change":
applying or removing a condition records no roll, and never did.

## The owner's answers

All of 2026-12-27.

- The log stores the whole record. The DM and the agent are sent all of it.
  A player or a spectator is sent the parts of a party member's rolls, never
  a creature's values, and never what a compared total consists of.
- The compared total stops being sent to players.
- The record is new fields on `AbilityUsed`; `AttackRolled` is untouched.
- The DM's and the agent's Events panel shows the breakdown; a player's
  window and the Story do not change.
- The event names the item.
- The message for a value read is named `Operand`.
- A resource change that rolls no dice is recorded as a roll; a threshold's
  `when` stays outside.
- The summary line reads `<ability> on <target>: <branch>, rolled <total>`.
- It stays one ticket.

## Rule 9

MapTool's `Result` (`maptool/dicelib`, `expression/Result.java`) holds an
expression, a detail expression, a value and what was rolled, and no source
per term. Its `gt`/`gmtt` and `st`/`selftt` roll options
(`OptionInfo.java`, `MapToolLineParser.java`) limit who is shown a roll's
tooltip, and the limit is applied by the client that received the whole
message. The first gave nothing to borrow for "which sheet did this number
come from"; the second is the distribution model this platform does not
take, so the cut is made in the projection before anything is sent.

## Deviations

- The plan's D2 said `sides` and `results` are always the same length. They
  are as recorded; VTT-1251 empties `sides` in a player's copy of a roll
  that lost an operand, and the contract's comment on the field says so.
- Tasks 1 to 6 landed as one commit, not one per task. Task 2's cut was
  written and broken before Task 3's recorder, as the plan orders. What
  that cut still let through is under "The reading reviews".

## Phase 4a adjudications

QA wrote `internal/rules/qa_use_record_test.go`,
`internal/perceive/qa_use_cut_test.go` and
`client/test/qa-use-breakdown.test.ts` from the ticket, the register rows
and the exported surface alone. Every test passed on first run.

- QA finding 1: spec ambiguity — a derived value's kind was not stated — the
  ticket's item 2 now says a derived value is read as a number.
- QA finding 2: spec ambiguity — whether the summary names ability and
  target by id or name, and how targets are joined — left as the code and
  VTT-1244's own tests hold it (the ability's name, the target's id, `; `),
  which is what the line did before this ticket.
- QA finding 3: spec ambiguity — the breakdown's format is not in VTT-1249 —
  left: the row lists content, and `use-breakdown.test.ts` holds the format.
- QA finding 4: spec ambiguity — an operand of no scope in a player's copy —
  `Resolve` writes none (`scopedResolver` refuses a bare reference), and the
  cut drops one if it meets it.
- QA finding 5: a gate finding outside its files — one comment line in
  `internal/rules/expr.go` over the column band — shortened.
- After VTT-1251, `qaucCheckRoll` in `qa_use_cut_test.go` was changed to
  expect sizes only on a roll that lost no operand. QA had derived "sizes in
  every copy" from item 10 as it then read; the item changed, so the test
  follows it.

QA could not reach a DM's or an agent's seat from `internal/perceive`
(`Eyes` has no such seat), so item 8 and the character-log half of item 9 rest
on the gateway tests above, which QA did not write.

## The reading reviews

One reviewer, three readings.

**First reading.** One finding that changed the design. Recording a resource
change that rolls no dice (the owner's answer) gave a player the change's
expression and total, where before the change recorded no roll and a
creature's `ResourceChanged` is not sent. For `0 - #target.x` on a creature
the total is the creature's value, so the copy stated outright what
VTT-1247 had withheld. The reviewer showed it by projecting a shipped
ability through a player's eyes. Fixed by VTT-1250. Also: `qaduRollTotals` had lost its count of rolls when it was
re-pointed, and holds it again; four sentences in the plan, the register
and `conformance.go`'s package comment were corrected.

**Second reading.** `sides`, new in this ticket, stated the size of a die
whose size an expression read from a creature's item
(`(@item.a)d(@item.b)`), beside an expression naming the key. Fixed by
VTT-1251. The reading also found that a resolution's roll with no die is
dropped by VTT-1250 while its total still travels in `outcomes` and the
summary; that is as it was before the ticket, and the ticket now names it.

**Third reading.** No code finding. The contract's comment on `sides` and
the plan's D2 were false of a player's copy and were corrected; the ticket
and the plan gained a sentence saying the number of dice a creature rolled
is still sent.

What the first two findings share: each was a new field, or a newly
recorded roll, that restated a value the operand cut had just withheld. The
ticket's item 10 was written as "what is cut", and both escaped it because
they were things added. `docs/verification-debt.md` holds no recipe for
them: neither reached a commit.

## What was tried and abandoned

- A guard in `evaluation.note` that gave parts only to an `@` read. Removed
  as dead: `Load` refuses a `#` or `^` read of a derived key, so no other
  read can name one. A test written to show the guard was needed failed at
  `Load`, which is how the refusal was found.
- An assertion in `TestQAASAPlayersTargetInSightAndInRangeIsResolved` that
  the summary did not contain the guard's number. It failed when the die
  made the roll's total that number. Replaced by an exact line.
- Doc comments on the test helpers this ticket rewrote. Seven files rose
  over their comment ceilings; the helpers' comments were removed and no
  ceiling was raised.

## Deliberate breaks

Listed in `2b3efb7`'s message, by the check that spoke. Some breaks spoke
through no test when first made, and each changed the work:

- An operand's value left unchecked against the 32-bit range: the range
  test's two cases both tripped the part check first. The cases now name
  the refusal each expects, one of a part and one of an operand.
- Parts given to an operand of any kind: no test could reach it, which led
  to the removed guard above.
- In the conformance comparison, skipping `compared`'s target or its count:
  `TestQADCAGoldenHoldsTheRunToWhatARollWasComparedWith` was written and
  the four breaks of that comparison repeated against it.

## The gate

`task check` ran whole on `2b3efb7`, from a clean tree, and ended 0.

- `check:breaking` printed its pre-release heading and nothing under it:
  buf objected to no change, so every field `AbilityUsed` had keeps its
  number and its name.
- `check:mutation` ended with zero unadjudicated survivors in every
  package, and no row of `tools/mutation-equivalents.txt` was added or
  moved for this ticket. It reported mutants as timed out and not
  evaluated in `internal/perceive` (a loop in `objectInSight`),
  `internal/sight` (loops in `Blockers` and `VisibleFrom`), `internal/rules`
  (the ordering loop in `checkDerived`) and `internal/mcp` (the dial's
  error check in `Server.Run`). The ticket's diff holds none of those
  lines; none is in `cutUse`, `Resolve` or `evaluation`.
- `check:ts-mutation` judged nothing: the stored report measured `77ca400`
  and the report's inputs had changed since, so it named that commit and
  the tickets added since, and passed. The client's full mutation run was not
  run; the owner asks for it (SPEC-023).
- `task e2e` on the same commit ended 0, with the one test skipped that
  the suite skips by its own mark, in `client/e2e/handover.spec.ts`.

## What could not be established

- A player who is sent a creature's roll that rolled dice can subtract the
  dice from the total, and can count the dice. Both were so before this
  ticket and both are named in the ticket.
- A resolution's roll with no die: its total reaches a player in `outcomes`
  and the summary. No shipped ruleset has one.
- Whether a DM's window and an agent's differ in the Events panel cannot be
  tested at `renderSpectator`: `ViewExtras` carries `dm` and `ticker` and
  no role.
- `rollLine` in `client/src/view/spectator.ts` indexes `sides` by
  `results`. Its one caller's caller is `renderTicker`, and `ticker` is
  set for a DM or an agent, whose copies are not cut.

## What was deliberately left out

- A threshold's `when` records nothing of what it read.
- A player's window shows none of the record; the owner's answer.
- `AttackRolled` is untouched.
- `engine.Apply` bounds none of the new fields (the plan's D9): `Resolve`
  writes them from a ruleset's own keys and names, from the use's targets,
  and from a reference the user's sheet holds. The rows that say so in SPEC-018
  are the plan's Task 8 and are not in `2b3efb7`.
- The old summary line in fixtures that nothing resolves:
  `contract/testdata/ability_used_with_outcomes_envelope.json`, which only
  the round-trip tests read, and `client/test/token-card.test.ts` and
  `client/test/qa-what-a-window-shows.test.ts`, which feed a renderer.

## Code comments this report makes unnecessary

The comment in `Resolve` that explained why a compared expression was
recorded in `rolls` only when it rolled is gone with that rule.
`evalRecordingScoped` is gone; its warning never to wrap a nil roller moved
to `evalScoped`. `recordingRoller`'s comment was cut to what it does. Among
the new warnings are to record the compared roll in `compared` and never
in `rolls`, and to hand `cutUse` the clone.
