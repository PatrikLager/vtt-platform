# Report: a later step reads the dice a roll showed

Ticket:
`docs/superpowers/specs/2026-12-29-a-later-step-reads-the-dice-a-roll-showed-design.md`.
Plan:
`docs/superpowers/plans/2026-12-29-a-later-step-reads-the-dice-a-roll-showed.md`.
The ticket's one code commit is `d2c7c28`, and every name below is as it
stands there. `task check` on `d2c7c28` was green.

MapTool was looked at first (CLAUDE.md rule 9); the ticket records what its
dice library does and what was borrowed: a roll is made once and every
selection is read from it afterwards.

## Done looks like

The ticket writes its examples with signs (`rank <= 3`) and leaves the
written form to the plan. The owner ruled for the words of `compare`, so the
tests read `rank at_most 3`.

1. `[x]` A ruleset whose later step reads `sum`, `count`, `max` or `min` of
   a roll's dice, with or without a condition on `face` or `rank`, loads.
   `TestARulesetReadingTheDiceOfARollLoads` in
   `internal/rules/dice_reading_test.go`; `TestParseAReading` in
   `internal/rules/expr_test.go`.
2. `[x]` With 6, 2, 5, 3 rolled for `4d6 + 2`, each reading answers as the
   ticket lists and `$pool` is 18. `TestAReadingAnswersFromTheDiceTheRollShowed`;
   `TestQADRDAReadingReadsTheDiceAndTheNameReadsTheTotal` in
   `internal/rules/qa_dice_reading_test.go`.
3. `[x]` Dice that show the same are ranked apart.
   `TestDiceThatShowTheSameAreRankedApart`.
4. `[x]` A reading over no die is 0, and a division by such a count refuses
   the use. `TestAReadingOverNoDiceIsZero`;
   `TestQADRDDividingByACountOfNoDiceRefusesTheUse`.
5. `[x]` A reading of a name that holds no dice does not load, and the
   refusal names file, field and name.
   `TestAReadingOfANameThatHoldsNoDiceIsRefused`.
6. `[x]` A reading stands in a `let`, a `by` and a `times` and nowhere else.
   `TestAReadingStandsOnlyInALetAByOrATimes`,
   `TestAReadingOutsideAStepIsRefused`,
   `TestQADRDAReadingStandsNowhereElse`.
7. `[x]` A procedure is handed a roll, reads its dice and hands back a
   number, and two abilities call it.
   `TestQADRDTwoAbilitiesHandOneProcedureTheirRolls`,
   `TestAProcedureReadsTheDiceOfARollItIsHanded`,
   `TestAProcedureReadsNoRollOfItsCallersItWasNotHanded`.
8. `[x]` The use's `AbilityUsed` holds each reading under its roll.
   `TestAUseRecordsEachReadingOfItsDice`,
   `TestARehearsedReadingLeavesTheRecordAsItWas`.
9. `[x]` An outcome is stated from a number a `let` bound from a reading,
   and a reading is sent to a log only when every value it read is; one
   that read a bound number goes to the world's log alone.
   `TestAnOutcomeIsStatedFromAReading`;
   `TestALogSentARollsDiceIsSentWhatWasReadOfThem` in
   `internal/perceive/ability_cut_internal_test.go`;
   `TestQADRDAReadingOfDiceAloneIsSentAndOneOfABoundNumberNever` in
   `internal/perceive/qa_dice_reading_test.go`.
10. `[x]` `rulesets/tavern-brawl` ships `mug-volley`, which rolls a pool and
    counts it through its procedure `mugs-landed`; its goldens and guide say
    so. `TestTheShippedPoolAbilityCountsItsDice` in
    `internal/rules/conformance/dice_reading_test.go`.
11. `[x]` The client's line of a roll says what was read of it.
    `a roll's line says what was read of its dice` in
    `client/test/dice-reading.test.ts`.
12. `[x]` What was refused is refused still.
    `TestQADRDWhatWasRefusedBeforeIsRefusedStill`, and
    `TestAStepThatIsNotOneOfTheNineIsRefused` for the step words this
    loader does not run.

## What the rules became

| Rule | Requirement |
|---|---|
| A reading answers from the dice its roll showed and rolls nothing | VTT-1388, VTT-1389 |
| Dice that show the same are ranked apart | VTT-1390 |
| A reading over no die is 0 | VTT-1391 |
| A reading names a roll bound on its path or handed in | VTT-1392, VTT-1395 |
| A reading stands in a `let`, a `by` or a `times` | VTT-1393 |
| What a condition is compared with | VTT-1394 |
| Each reading a use made is in its record | VTT-1396 |
| An outcome is stated from a rolled number or one bound from a reading | VTT-1397, which succeeds VTT-1328 |
| A log is sent a reading exactly when it is sent every value it read | VTT-1398 |
| The shipped ability, the client's line, the parse refusals | VTT-1399, VTT-1400, VTT-1401 |

The reading review found two older rows false as worded once readings
existed. VTT-1247 is withdrawn for VTT-1402, which is about a roll's own
operands; VTT-1209 is withdrawn for VTT-1403, which is about a `sum` that
opens with no `$name`. The sort refused the ticket's sentences that explain
rather than bind; the plan lists them.

## Deviations

The ticket and the plan were amended by the owner's rulings before the work
began: the comparison's words, a bound number on a condition's right side,
and an outcome from any `let` holding a reading. Those are the ticket's own
and no deviation.

| Intended | What happened | Why |
|---|---|---|
| `resolveState.dice` holds the recorded roll | It holds the roll's place in the use's rolls, and a reading is written to a copy that takes that place | A rehearsed arm shares the roll with the use; writing into it put a rehearsal's reading in the record. `TestARehearsedReadingLeavesTheRecordAsItWas` was strengthened until it saw this |
| The roll parameters of a call in a field of their own name | `CallStep.With` | It is what the ruleset file calls it |
| The hand-written lists of the shipped abilities untouched | `mug-volley` added to each, and the pinned tool schema gained `readings` | The lists and the pin are whole by design |
| The perceive and client tests written before their code | Written in the same step | An error of order; each was then seen red by a deliberate break |

## Deliberate breaks

Each was undone by its inverse edit, and each turned its named test red.

- `children` answering nothing for a reading: `TestAReadingsConditionIsWalked`.
- `count(` accepted with no name: `TestParseRefusesAMalformedReading`.
- A call's result keeping its dice, and the dice and reading flags of two
  arms joined with or: `TestAReadingOfANameThatHoldsNoDiceIsRefused`,
  `TestAnOutcomeIsStatedFromAReading`.
- The place check and the dice check removed:
  `TestAReadingStandsOnlyInALetAByOrATimes`,
  `TestAReadingOfANameThatHoldsNoDiceIsRefused`.
- The outcome check removed: `TestAnOutcomeIsStatedFromAReading`.
- A tie ranked together: `TestDiceThatShowTheSameAreRankedApart`.
- A reading not recorded, and one written into the shared roll:
  `TestAUseRecordsEachReadingOfItsDice`,
  `TestARehearsedReadingLeavesTheRecordAsItWas`.
- A rehearsal sharing its dice, and a call handed every roll of its caller:
  `TestARehearsedReadingLeavesTheRecordAsItWas`,
  `TestAProcedureReadsNoRollOfItsCallersItWasNotHanded`.
- A reading judged by its roll's target, and one never withheld:
  `TestALogSentARollsDiceIsSentWhatWasReadOfThem`.
- The golden comparison of readings skipped:
  `TestTheShippedPoolAbilityCountsItsDice`.
- The client's line showing the first reading alone, dropping operands, and
  with its empty check inverted: `a roll's line says what was read of its
  dice`.

## QA adjudications

An agent that saw neither the source, the diff, the plan nor the tests
derived tests from the ticket, the requirement rows, the schemas and the
guides. All passed; they are the `TestQADRD` tests in `internal/rules` and
`internal/perceive`.

- A `with` naming a roll with its sigil was refused as an unbound name:
  defect in the refusal's words, fixed; it now says a roll is handed by the
  bare name that holds it.
- A die that sets how many dice are rolled is among the dice read, and a
  reading reads faces whatever the expression adds or multiplies: as built;
  the guides and the schema now say so.
- "In the order rolled" cannot be told from outside, since a reading shows
  only face and rank: no defect.
- A reading in an `expr` argument, a `default_max_expr`, a threshold or a
  derived part is refused with the words about bound names and not the
  words about where a reading stands: as built.
- The prefix asked for was taken by an older file; the tests are named
  `TestQADRD`.

## What the reading review found

One reviewer, two readings. Beside the two withdrawn rows above: a `rank`
condition computed every die's rank once per die, measured by the reviewer
at about a second for one reading of a thousand dice on the uncommitted
tree it first read, before `d2c7c28`, and computed once per reading in
`d2c7c28`; the guides and schema left out the item's values
and a roll handed on; the plan described `dice`, the walk and one refusal
other than as built. All fixed before the commit.

## What could not be established

- What a log may work out from an outcome's number counted against a value
  it is not sent, and from how many readings of a roll it is sent when a lap
  or an arm a withheld value chose made them. Both are left to ADR-012 §16.
- Whether a pool whose size is itself rolled should count the size die. As
  built it does; a ruleset that wants otherwise rolls the size in a step of
  its own. Put to the owner.

## Deliberately left out

- Rerolls and `opposed`: after the inputs ticket, by the owner's ruling.
- `avg`: a sum divided by a count.
- More than one comparison in a condition: with ADR-012 §5.
- A guarded mean still fails a rehearsal when the count is 0 in the arm not
  taken, as VTT-1349 has it. Not changed.
- The client's stored mutation report is out of date and was not re-run; the
  gate says so and passes, and the full run is the owner's to ask for.
- The scenario and adventure goldens name no ability of `tavern-brawl` that
  changed; none was regenerated.
