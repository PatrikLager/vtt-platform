# A later step reads the dice a roll showed

## The problem

A `roll` step evaluates its expression and binds one number, the total
(`RollStep.run` in `internal/rules/steps.go`: `r.numbers[s.As] = total`). The
dice it showed go to the use's record (`evaluation.results` and `sides`,
through `recordingRoller` in `internal/rules/resolve.go`) and to nothing a
later step can read: `$name` in an expression is a `nodeName` that
`evalTree` in `internal/rules/expr.go` answers with that one number. So a
ruleset can say "when this is used, eight six-sided dice are rolled", and
cannot say what its game then does with them: count those that show five or
more, or add up the three highest of four. The only thing a ruleset can do
with a roll is add its dice together.

The owner's rulings, 2026-12-29:

1. A roll is free. The ruleset says which dice are rolled and how many, they
   are rolled when the ability is used, and every selection, plus and minus
   is a rule applied afterwards. What ADR-012 §7 lists as dice forms, keeping
   the highest or lowest and a pool counting hits, are such rules over an
   ordinary roll.
2. A `roll` step stays as it is written today, dice and numbers in one
   expression. What is added is reading single dice out of a roll.
3. The engine does not roll again on its own. Dice that explode or are
   open-ended are rolled again by the player, who is told to; that waits for
   a use that can stop and ask (ADR-012 §8), and is not built here.
4. In an `opposed` step the defender's player rolls the defender's dice.
   That waits for the same, and is not built here.
5. How a game reads its dice is written in its ruleset. The engine gives
   what a rule is built from and no finished rule: a roll is a list of dice,
   each with what it shows and its place among them, and `sum`, `count`,
   `max` and `min` run over the list, each over the dice a condition picks.
   A dice rule a game has that no other has then needs no work on the
   engine.
6. There is no word for a mean. A ruleset divides a sum by a count, and so
   says itself which way it rounds.
7. A reading's condition is one comparison, spelled with the words a
   `compare` step has, of what a die shows or of its rank from the highest.
   What it is compared with may be a number the procedure bound; a reading
   that read one is in the world's log alone.
8. An outcome may be stated from a number bound from a reading, whatever
   the reading was counted against. What such a number lets a log work out
   is decided with ADR-012 §16's visibility, and nothing is refused for it
   here.

MapTool was read first (CLAUDE.md rule 9). A macro rolls into a variable and
computes on it afterwards, which is the owner's first ruling and is
borrowed. Its dice library also writes selection inside the roll itself, as
suffixes its `ExpressionParser.DICE_PATTERNS` rewrites to functions (`4d6k3`,
`8d6s5`); that is not borrowed, since it makes the selection part of the
roll. Its `Result.getRolled` answers a flat list of dice with no sizes, and
its chat shows a roll's subtotal, listing single dice only for a few forms
(`explodingSuccessDice`, `openTestDice`); the record here already holds
each die and its size. It has no opposed roll. Its dice that explode stop
only at a limit the roll itself writes (`DiceHelper.explodeDice`).

## Done looks like

Each test below does not exist and fails on today's tree, where `sum` takes
a place and a property and nothing else, `max` and `min` take two numbers
or more, and `count` is an unknown function. The readings are written here
as `sum($pool where rank <= 3)`; the plan settles the written form, and the
tests follow it.

1. A ruleset in which a step after `{"roll": "4d6", "as": "pool"}` reads
   `sum($pool)`, `count($pool)`, `max($pool)`, `min($pool)`, or any of them
   over the dice a condition picks, loads. A condition compares `face`, what
   a die shows, or `rank`, its place among the roll's dice from the highest
   at 1, with a number.
   `TestARulesetReadingTheDiceOfARollLoads` in
   `internal/rules/dice_reading_test.go`.
2. With the dice 6, 2, 5, 3 rolled for `4d6 + 2`: `sum($pool)` is 16,
   `count($pool)` is 4, `max($pool)` is 6, `min($pool)` is 2,
   `count($pool where face >= 5)` is 2, `sum($pool where rank <= 3)` is 14,
   `count($pool where face = 1)` is 0, and `$pool` is 18 as today.
   `TestAReadingAnswersFromTheDiceTheRollShowed`.
3. Two dice that show the same have different ranks, so with 5, 5, 2 the
   two highest sum to 10 and the highest alone to 5.
   `TestDiceThatShowTheSameAreRankedApart`.
4. A reading over the dice of a condition no die meets is 0, and a sum
   divided by such a count refuses the use, as a division by zero does
   today. `TestAReadingOverNoDiceIsZero`. A roll whose count of dice comes
   to 0 refuses the use today (`minDiceCount`, SPEC-024) and still does.
5. A reading of a name no `roll` step bound on its path, of a name a `let`
   or a `call` bound, or of a label does not load, and the refusal names the
   file, the field and the name.
   `TestAReadingOfANameThatHoldsNoDiceIsRefused`.
6. A reading stands in a `let`, in an effect's `by` and in a count's
   `times`, and nowhere else: one in a `roll` step's expression, in an
   `against`, or in an expression outside a step does not load.
   `TestAReadingStandsOnlyInALetAByOrATimes`.
7. A ruleset names a dice rule once: a procedure that is handed a roll,
   reads its dice and hands back a number, called by two abilities.
   `TestAProcedureReadsTheDiceOfARollItIsHanded`.
8. The use's `AbilityUsed` holds each reading a step made: what was read,
   of which roll, and the value. `TestAUseRecordsEachReadingOfItsDice`.
9. An `outcome` may state its label from a number a `let` bound from a
   reading. A log that is sent the roll's dice is sent a reading that read
   dice and literals alone; a reading that read a value SPEC-016 withholds
   from a log, or a number the procedure bound, is withheld from it.
   `TestAnOutcomeIsStatedFromAReading` in `internal/rules` and
   `TestALogSentARollsDiceIsSentWhatWasReadOfThem` in `internal/perceive`.
10. `rulesets/tavern-brawl` holds an ability that rolls a pool and counts
    what it shows through a procedure of its own, its golden and its guide
    say so, and the conformance suite runs it.
    `TestTheShippedPoolAbilityCountsItsDice` in
    `internal/rules/conformance`.
11. Where the client shows a roll of a use (`rollLine` in
    `client/src/view/spectator.ts`, drawn on the Events panel), it shows
    what was read of it. A player's line of a use (`abilityLine`) states an
    outcome's number as today, which is now the reading's where the
    outcome was stated from one.
    `a roll's line says what was read of its dice` in
    `client/test/dice-reading.test.ts`.
12. Still refused: a die outside a `roll` step (VTT-1322), a `roll` step
    with no die (VTT-1323), an `against` that reads a `$name` (VTT-1356),
    and each of `input`, `opposed`, `lookup`, `emit`, `delayed`, `commit`
    and `area` as a step this loader does not run.

## Rules this puts on the system

- A reading answers from the dice its roll showed, as recorded, and rolls
  nothing.
- A reading names a number a `roll` step bound on its own path, or a roll a
  procedure was handed; any other name does not load.
- A reading stands in a `let`, a `by` or a `times`, and in no other field.
- A reading over dice no die of which meets its condition is 0.
- Dice that show the same are ranked apart.
- Each reading a use made is in its record with its value.
- A log is sent a reading exactly when it is sent that roll's dice and
  every value the reading read.
- An `outcome` is stated from a rolled number or from a number bound from
  a reading, and from no other.

## What it touches

In this order:

- `contract/vtt/v1/events.proto` and `contract/gen` (an added field, rule 3)
- `internal/rules/expr.go`
- `internal/rules/procedure.go`
- `internal/rules/steps.go`
- `internal/rules/resolve.go`
- `internal/rules/format.go`
- `internal/rules/schema/procedure.schema.json`
- `internal/rules/conformance/conformance.go`
- `internal/perceive/projection.go`
- `rulesets/tavern-brawl` (an ability, its golden, `guide.md`)
- `rulesets/dnd45e-minimal/guide.md`
- `client/src/view/spectator.ts`
- `cmd/vtt/webdist` (the committed bundle, rebuilt)
- `docs/requirements.md`

This crosses the contract, the rules engine, the projection and the client.
It is kept as one ticket because a reading that is recorded and shown
nowhere is not usable at a table, and no part stands without the others.

## Specifications this moves

- `docs/specifications/032-an-ability-runs-a-procedure-of-steps.md`
- `docs/specifications/024-a-ruleset-declares-its-properties.md`
- `docs/specifications/016-the-projection.md`
- `docs/specifications/007-the-wire-contract.md`
- `docs/specifications/018-the-fold-bounds-free-text-in-bytes.md`
- `docs/specifications/022-a-client-holds-one-log.md`

## What could not be established

- What a log may work out from an outcome's number when the number was
  counted against a value the log is not sent. The owner left it to
  ADR-012 §16's visibility, which is not built.
- What a log may work out from how many readings of a roll it is sent,
  when a lap or an arm that a withheld value chose made them. A roll in such
  a lap says the same today; left with the item above.
- Whether VTT-1328, which holds an `outcome` to a number a `roll` step
  bound, is withdrawn for a wider row or stands beside a new one. The plan
  decides.
