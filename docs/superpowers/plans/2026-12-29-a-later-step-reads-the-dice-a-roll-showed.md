# Plan: a later step reads the dice a roll showed

- **Ticket:**
  `docs/superpowers/specs/2026-12-29-a-later-step-reads-the-dice-a-roll-showed-design.md`.
- **Base:** `f318923`. **Branch:** `feat/dice-steps`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** returned once, then passes with gaps, read by an agent that
  did not write the ticket, under the dev-cycle `verify-ticket` skill. The
  gaps are under "The verdict" and each is carried by a task below.
- **Not run:** `go test`, `task check`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker. Nothing was built;
  every statement about the tree below was read or searched for.
- **The owner's word:** he ruled the six open points, 2026-12-29, and they
  stand under "The owner's rulings on the open points". D4, D11 and D14 are
  written as he ruled, which is not what was first recommended for them.

## The verdict

The first reading returned the ticket for five failures. The writer revised
it, and the second reading checked those five and nothing else, as the skill
has it.

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command (`test -e` on each path, `grep` for each symbol) | Every path exists. `RollStep.run`, `evaluation`, `recordingRoller`, `nodeName`, `evalTree`, `rollLine`, `abilityLine`, `laterStepWords`, `minDiceCount`, `DiceHelper.explodeDice`, `ExpressionParser.DICE_PATTERNS` and `Result.getRolled` each resolve where named. |
| 2. Done is an observation | by command (`grep -rl` for each named test: none exists), then reading | Each of items 1 to 11 names a test that cannot pass today: `count` is no word of `funcArity`, `parseSum` refuses a `$`, and `max` of one argument is an arity error. Item 12 names rows that hold today. No named test exists, so none was run. |
| 3. Rules are breakable | by reading | Each of the eight names an observation. First reading: the rule on where a reading stands contradicted item 6 (F2). Fixed. |
| 4. Scope | by command (`grep` for the callers of `Names`, `Sums`, `funcArity`, `AbilityUsed_Roll`, `rolls`), then reading | First reading: F4. Fixed. Gaps G1 to G4 remain, each from a decision of this plan or a file a search found. |
| 5. Recorded decisions | by reading SPEC-024, SPEC-032, SPEC-016 and ADR-012 §5 to §7 | First reading: item 4 assumed a roll of no dice, which `TestEvalDiceEvalTimeBounds` and SPEC-024 refuse (F1). Fixed: the count's lower bound stands. The ticket overturns ADR-012 §7's "keep" and "pool" as dice forms, and says so (ruling 1). |
| 6. Specifications moved | by command (each path resolves), then reading | First reading: SPEC-018 and SPEC-022 were moved and unnamed (F3). Fixed. Gap G1. |

Also fixed on return (F5): two statements about MapTool's dice library.

| Gap | What it is | Carried by |
|---|---|---|
| G1 | D13 renames the unexported type `reading` and the method `readingOf` in `internal/rules/resolve.go`. SPEC-028 and SPEC-029 cite `readingOf` by name and are not in the ticket's list; SPEC-024 does and is. | Tasks 1, 10 |
| G2 | `internal/rules/schema/ability.schema.json` describes what a step's expression may read and is not in "What it touches". Its sentence on `$name` gains the reading. | Task 4 |
| G3 | Adding an ability to `rulesets/tavern-brawl` reaches tests outside the ruleset. `grep -rl 'splash-of-water'` finds files under `cmd/vtt`, `internal/rules`, `internal/rules/conformance`, `internal/gateway` and `internal/adventure`, and `adventures/cellar-rats`. Whether any of them lists every ability was not read. | Task 7 |
| G4 | The client's stored mutation report goes out of date: `client/src/view/spectator.ts` and `contract/gen/ts` are inputs of `tools/ts-mutation-inputs.py`. `task check` then judges nothing of it and passes, naming the commit it measured. | Task 10 |

## Constraints that bind every task

- CLAUDE.md rule 2: no gate is weakened. A row of
  `tools/comment-ceilings.txt` only goes down.
- Rule 3: the contract change is one added message and one added field
  (D12). No field, message or enum value changes or is renumbered.
  `check:breaking` reports and does not refuse before release, so the rule
  binds by itself.
- Rule 4: a reading is computed inside `rules.Resolve` and stands in the
  `AbilityUsed` it answers. No event is added and nothing but `engine.Apply`
  changes state.
- Rule 5: `face`, `rank`, `where`, `count`, `reading` and `roll` are words
  about dice, not about a game. Test fixtures in Go keep the neutral words
  the existing ones use (`golf`, `kilo`, `quebec`). "Mug", "landed" and
  "soaked" stand under `rulesets/` alone.
- Rule 8 for every citation and rule 10 for every comment. A comment added
  is a warning or a pointer to SPEC-032, SPEC-024 or a requirement id.
- Rule 9: answered in the ticket's problem section and in D3 below.
- No backward compatibility (the owner, 2026-11-28). `max($golf)`, an arity
  error today, becomes a reading; no test holds the old error.
- No automatic defaults (the owner, 2026-11-08): a reading with no `where`
  reads every die because it says so, and no field below has a default.
- No homonyms (the owner, 2026-11-30): D5 for the grammar's words, D13 for
  the Go names.
- A refusal at load is `fieldErr`'s form and names the file and the field as
  its path from the file's root.
- A near-theoretical edge case gets no code (the owner, 2026-10-21): no
  condition on a die's size, no `rank` among dice of one size only.
- `pack` is no identifier (`check:no-pack`).
- A chain of refusals is written as `if`s, never a `switch`
  (`tools/mutation-scope.md`).

## Decisions

Each names what forced it. A decision with no forcing reason is marked a
preference.

**D1. The grammar of a reading.** `primary` gains one alternative:

    primary  := INT | DICE | ref | name | func | reading | '(' expr ')'
    reading  := AGG '(' '$' IDENT ( 'where' test )? ')'
    AGG      := 'sum' | 'count' | 'max' | 'min'
    test     := SUBJECT IS expr
    SUBJECT  := 'face' | 'rank'
    IS       := 'at_least' | 'more_than' | 'at_most' | 'less_than' | 'equal'

`face` is what a die shows. `rank` is its place among the dice of its roll,
the highest at 1 (D3). `where`, `face`, `rank` and the five comparison words
are identifiers the parser reads only at these places: a bare identifier is
refused everywhere else today (`parseFuncCall`), and a property of the same
key is written behind a sigil, so none of them is taken from an author.
Forced by: the owner's ruling 5, and the ticket's item 1.

Five readings, with the dice 6, 2, 5, 3 under `pool`:

    count($pool where face at_least 5)                      2
    sum($pool where rank at_most 3)                         14
    max($pool)                                              6
    sum($pool where rank more_than count($pool) - 3)        10
    sum($pool where rank equal 2)                           5

The fourth is the sum of the lowest three: of four dice, those ranked
below the first. A mean is `sum($pool) / count($pool)`, by ruling 6.

**D2. A comparison is spelled with `compare`'s words.** `comparisonWords`
and the `comparisons` map already hold the five and what each means; a
reading's `test` reads the same map. Forced by: one comparison would
otherwise have two spellings in one ruleset file, and the lexer would gain
five tokens (`<`, `>`, `=`, `<=`, `>=`) it refuses today as unexpected
characters. The owner's first ruling.

**D3. Rank, and why no result depends on which equal die is picked.** A
die's rank is one more than the number of dice of its roll that show more
than it, or show the same and were rolled before it. Dice that show the
same so have different ranks, in the order rolled. Every aggregate reads
faces alone, and two dice that show the same contribute the same face, so
whichever of them a condition on `rank` picks, the sum, the count, the
greatest and the least are the same number. MapTool's `DiceHelper.dropDice`
sorts the faces and adds them, with the same indifference. There is no word
for rank from the lowest: `rank more_than count($pool) - k` picks the lowest
k (D4). Forced by: the ticket's item 3 and the owner's fourth ruling.

**D4. One comparison, and what stands on its right.** A reading holds one
`test` or none; there is no `and`, `any` or `not`. The right side is an
expression. As a step compiles it, it may hold a literal, arithmetic, the
functions, a reference to a sheet or the item (`@caster.x`, `#target.y`,
`@item.z`), a `$name` read as a number, and another reading of the same or
another roll. It may hold no die and no `sum(place, key)`. It is evaluated
once for the reading, not once for each die. Forced by:

- No combining: ADR-012 §5 gives the condition language `all`, `any` and
  `not`; that language is not built, and a first combinator here would take
  its words. The owner's second ruling says what this leaves unwritten.
- A `$name` as a number: the owner's third ruling. `cutUse` removes an
  operand of no scope from every log but the world's (VTT-1402), since a
  bound number may hold a value read from a sheet a log is not sent, so a
  reading that read one is in the world's log alone (D14).
- No die and no `sum(place, key)`: VTT-1322 and VTT-1350 stand.

**D5. How a reading parses beside `sum(place, key)`, `max(a, b)` and
`min(a, b)`.** After an aggregate word and its `(`:

- `sum`: a `$` begins a reading; an identifier begins the sum over a place,
  as `parseSum` reads it today.
- `count`: a `$` begins a reading; anything else is a `ParseError` naming
  the token.
- `max`, `min`: the argument is parsed as today. When the `(` was followed
  at once by `$`, the argument is that one bound name, and the next token is
  `)` or `where`, it is a reading. Otherwise it is the function of two
  arguments or more, with today's arity error for one.

The parser keeps one token of lookahead. `max($golf)` is therefore a
reading; whether `golf` holds dice is the loader's (D7).

On the words: ADR-012 §5 names `sum`, `max`, `min` and `count` as
aggregates that "run over a set", each with a filter, each 0 over nothing.
`sum` over a place's entries and `sum` over a roll's dice is one word with
one meaning, the total of what a set holds, the set named by the first
argument. `max` and `min` answer the greatest and the least of the numbers
they are given, given as a written list or as a roll's dice. No word here
means two things. `count` is new and has the one sense. Forced by: the
no-homonyms ruling, and ADR-012 §5.

**D6. Where a reading stands.** `compiler.expr` is told what its field may
hold: a die (a `roll`), a reading (a `let`, an effect's `by`, a count's
`times`) or neither (an `against`). The `rolls bool` parameter becomes that
three-way value. A reading in a `roll` or an `against` is refused, as
`holds <reading>, and a reading stands in a let, a by or a times`. Outside a
step nothing changes: `Expr.Names` answers a reading's roll name (D8), so
`nameOutsideAStep` refuses a reading in a `default_max_expr`, a threshold's
`when` and a derived property's part, and `compiler.exprParameter` refuses
one in a value handed to an `expr` parameter. `internal/rules/load.go` is
not edited. Forced by: the ticket's item 6.

**D7. How the compiler knows a name holds dice.** `boundName` gains two
fields beside `kind`:

- `dice`: the name holds the dice of one roll. `compiler.roll` sets it, and
  `compiler.call` sets it on a `roll` parameter's name inside the procedure
  (D9).
- `fromReading`: the name is a number a `let` bound from an expression
  that holds a reading (D11).

They are fields and not new kinds. A new kind would make a name bound by a
`roll` in one arm of a `branch` and by a call's rolled result in the other
"bound as different kinds" (`joinedName`), and refuse an `effect` after the
branch that loads today. `joinedName` keeps each flag only when every arm
set it. In a lap of an `each`, a name bound in the lap holds its dice in the
lap and is refused after it, by `somePath`, as today.

A reading's name is read through `compiler.read` as a number, which gives
the refusals for an unbound name, a name some path did not bind and a label
their present words. A name that passes and has no `dice` is refused, as
`reads the dice of "<name>", and it holds none: a roll step binds a roll's
dice, and a procedure is handed them`. Forced by: the ticket's item 5.

**D8. The four hand-written walks.** `Expr.MaxRefs`, `Expr.Sums` and
`Expr.Names` walk through `Expr.walk` and `Node.children`. `Expr.Refs`,
`Expr.Scopes`, `Expr.ScopedRefs` and `Expr.HasDice` each walk by a `switch` of
their own, and a node kind they do not list is not entered. A reading's right
side missed by `ScopedRefs` would let a condition read a property the ruleset
does not declare, and one missed by `HasDice` would let a `let` roll. So
`Node.children` answers a reading's right side, and the four are rewritten on
`Expr.walk`. `Expr.Names` answers a `$name` read as a number and a reading's
roll name alike, each once; a new unexported walk, `readings`, answers the
reading nodes for the compiler, which reads every name `Names` answers as a
number and then each reading's name for its dice. `notEvaluated` refuses a
reading in `Eval`, as `rules: expr: <reading> is a reading of a roll's dice,
which is not evaluated here`. Forced by: the search for walks in `expr.go`.

**D9. A procedure is handed a roll by a parameter of kind `roll`.**
`paramKinds` gains `roll`. A call writes the caller's name bare, as
`compare`, `of` and `from` write a name:

    { "call": "golf", "with": { "thrown": "kilo" }, "as": "lima" }

The name must hold dice at the call (D7), or the ruleset does not load. Inside
the procedure the parameter is read as a name of the procedure's own:
`$thrown` is the roll's total, and `count($thrown where ...)` reads its dice.
It is handed by value: `CallStep` holds which caller's name each `roll`
parameter takes, and `CallStep.run` puts that roll under the parameter's name
among the procedure's fresh names. Nothing is spliced. A `{thrown}`
placeholder naming a `roll` parameter is refused when the procedure file is
decoded, as `holds {thrown}, which names a roll, and a roll handed in is read
as $thrown`. A step of the procedure that binds the parameter's name is
refused by `compiler.bind` as a name bound already. A procedure may hand its
roll on to a procedure it calls.

A `result` stays a number or a label: `compiler.call` binds it with `dice`
unset, so a reading of a name a call bound does not load, and
`fromReading` passes through as the procedure set it. Forced by: VTT-1335 gives a
procedure names of its own, and the model plan's open point 1 foresaw a
value handed in. A spliced name would read a caller's name from inside.

**D10. How a reading is evaluated.** `resolveState` gains `dice`, the place in
the use's recorded rolls of the roll each name holds: `RollStep.run` puts it
there, beside the total in `numbers`. A reading is appended to a copy of its
roll that takes the roll's place, never to the roll itself, which a rehearsal
shares. `perform` and `CallStep.run` give it fresh, and `apart` clones it, as
each does `numbers`. The resolver `evalScoped` hands `evalTree` answers a
reading node: it evaluates the right side through the same resolver and with
no roller, takes the roll's `results`, ranks them (D3), keeps the dice the
test holds for, and answers the aggregate of their faces, 0 for none. A
reading with no `where` keeps every die. A roll's dice are every die its
expression rolled, in the order rolled, whatever their sizes. The value is
computed in `int32`, as `results` holds them, with `slices.Max` and
`slices.Min`. Forced by: the rule that a reading rolls nothing, and item 8
under "What the mutation gate asks".

**D11. `outcome.from` may name a number bound from a reading.**
`compiler.let` sets `fromReading` when the `let`'s own expression holds a
reading, whatever else it holds and whatever the reading's right side
reads. `compiler.outcome` accepts a rolled number, as today, or a number
with `fromReading`; a `let` that holds no reading is refused as today, one
that only reads such a name included. Forced by: the owner's fifth ruling.
An outcome's `total` is sent to every log the event reaches (SPEC-016), so
an outcome stated from a count made against a target's number tells a log
the count beside the dice; that is left to ADR-012 §16.

**D12. The record.** `AbilityUsed` gains a message, and `Roll` a field:

    message Reading {
      string expression = 1;
      int32 value = 2;
      string target_id = 3;
      repeated Operand operands = 4;
    }
    // in Roll:
    repeated Reading readings = 7;

A reading is an entry of the roll whose dice it read, in the order the
readings of that roll were made. `expression` is the reading as written,
parameters spliced in, from its aggregate word to its `)`; the parser keeps
that text on the node. `target_id` is the lap's target when the reading was
made, empty outside a lap, which may differ from the roll's: one roll may be
read once for each target. `operands` holds each sheet or item value and each
bound number the right side read, a nested reading's among them, in the order
read. The entry is appended when the reading is evaluated, so a reading in a
`by` or a `times`, whose own value is recorded nowhere else, is recorded too.
A `let` is one entry of `compared` as today (VTT-1342), with the operands its
readings read. Forced by: the ticket's item 8. Holding the entry inside its
roll says "of which roll" with no index, and an index into `rolls` would be
wrong in a projected copy the day `cutUse` removes a roll.

**D13. The Go names.** The ticket's word for the new thing is "reading",
and it keeps it: `AbilityUsed.Reading` in the contract, `nodeReading` in
`expr.go`. The unexported type `reading` in `resolve.go` is one actor's
sheet as a use has left it, and gives the word up: the type becomes
`actorSheet`, the method `readingOf` becomes `sheetOf`, and variables named
for it follow. Its methods `absent`, `noNumber` and `noMaximum` keep their
names. Found: `tools/mutation-equivalents.txt` holds no entry whose code
says `reading`; `export_test.go` builds the type on two lines. Forced by: the
no-homonyms ruling. `Read` and `CompiledPower.Reads` are another word and
stay.

**D14. What a log is sent of a reading.** `cutUse` removes a reading from a
roll it keeps when it would remove any operand of that reading, by the rule
it has for a roll's operands: one of the caster's or the item's scope
unless the party holds the event's actor, one of the target's scope unless
the party holds the reading's `target_id`, and one of no scope, which a
bound number is, always. A reading it keeps is sent as recorded. A reading
that read no sheet and no bound number has no operand and is sent with its
roll to every log the roll goes to. So a player whose character throws
`4d6` and counts those showing 5 or more against the literal is sent the
four dice and `count($thrown where face at_least 5)` with its value; and of
a creature's roll counted against the creature's own number, the dice and
not the reading. `compared` is emptied as today, so the `let` that bound a
reading is in the world's log alone; the number reaches a log through the
reading's entry and through an outcome's `total`. Forced by: the ticket's
rule "a log is sent a reading exactly when it is sent that roll's dice and
every value the reading read".

**D15. The shipped ability.** `rulesets/tavern-brawl` gains the ability
`mug-volley` and the procedure `mugs-landed`:

    procedures/mugs-landed.json
    { "id": "mugs-landed", "params": { "thrown": "roll" },
      "steps": [
        { "let": "count($thrown where face at_least 5)", "as": "landed" }
      ],
      "result": "landed" }

    abilities/mug-volley.json
    "usage": "at_will",
    "aim_at": ["own_team", "allied", "neutral", "enemy"],
    "targeting": { "range": 3, "max_targets": 1 },
    "procedure": [
      { "each": "target", "steps": [
        { "roll": "4d6", "as": "mugs" },
        { "call": "mugs-landed", "with": { "thrown": "mugs" }, "as": "landed" },
        { "bands": [ { "up_to": 0, "label": "wide" }, { "label": "soaked" } ],
          "of": "landed", "as": "volley" },
        { "outcome": "volley", "from": "landed" },
        { "branch": "volley", "arms": {
          "soaked": [
            { "effect": "resource_change", "resource": "drink",
              "by": "$landed", "on": "target" } ],
          "wide": [] } }
      ] }
    ]

Four mugs are thrown; each die showing 5 or more lands; every mug that
lands spills one Drink. The pool is written `4d6` and not a count read from
a sheet: a count that comes to 0 refuses the use (the ticket's item 4), and
conformance's fixture actor is not the plan's to set. Forced by: the
ticket's item 10. The name, the reach and the numbers are a preference the
owner's sixth ruling took.

**D16. Conformance.** `goldenEventRoll` gains `readings`, each an
`expression` and a `value`, compared whole and always: a golden roll that
lists none wants none. `stepDump` gains `with`, which a call's dump holds
for its `roll` parameters and omits when it has none, so the four compiled
goldens of each shipped ruleset do not change. The smoke pass needs no
change: `smokeRoller` shows 1 on every die, `mug-volley` then binds `wide`,
and `Rehearse` runs the `soaked` arm apart. Forced by: `compareOneEvent`
compares a roll by three fields and would pass a use that recorded no
reading.

**D17. What the client shows.** `rollLine` writes, after the dice and
operands it writes today, each reading of the roll: ` {` and `}` around them
joined by `; `, a reading as `<expression> = <value>` and, when it holds
operands, ` (` and `)` around them joined by `, `, each in the form
`rollLine` gives an operand. A roll with no reading is written as today.
`abilityLine` is not edited: it states an outcome's number as `rolled
<total>`, which for `mug-volley` is the count. Forced by: the ticket's item
11. The brace form is a preference.

**D18. VTT-1328 is withdrawn for a wider row.** It says an `outcome` whose
`from` "names a number no `roll` step bound does not load". Under D11 that is
false as worded. A row is never edited once landed, so it is marked withdrawn
and succeeded by VTT-1397, which cites
`TestAnOutcomeFromANumberThatWasNotRolledIsRefused` and
`TestAnOutcomeIsStatedFromAReading`. VTT-1249, VTT-1333, VTT-1340 and VTT-1342
stay true as worded and stand. Phase 4b found two more rows false as worded:
VTT-1247, since a reading holds operands and is sent by its own target,
succeeded by VTT-1402; and VTT-1209, since `sum($name)` parses, succeeded by
VTT-1403. Forced by: SPEC-008.

## The requirement rows

Ids are the dispenser's.

| Id | Rule | Goes red when |
|---|---|---|
| VTT-1388 | A ruleset in which a `let`, a `by` or a `times` holds a reading of a name a `roll` step bound on its path loads. | `TestARulesetReadingTheDiceOfARollLoads`: the reading is refused. |
| VTT-1389 | A reading answers the sum, the count, the greatest or the least of the faces its condition picks among the dice its roll recorded, and rolls nothing. | `TestAReadingAnswersFromTheDiceTheRollShowed`: a value differs, or the roller is asked again. |
| VTT-1390 | Dice of one roll that show the same have different ranks, in the order rolled. | `TestDiceThatShowTheSameAreRankedApart`: the highest alone of 5, 5, 2 is not 5. |
| VTT-1391 | A reading whose condition no die meets is 0. | `TestAReadingOverNoDiceIsZero`. |
| VTT-1392 | A ruleset holding a reading of a name that holds no dice, as its ability runs it, does not load, and the refusal names the file, the field and the name. | `TestAReadingOfANameThatHoldsNoDiceIsRefused`: a `let`'s or a call's name loads. |
| VTT-1393 | A ruleset holding a reading in a `roll` step's expression, in an `against` or in an expression outside a step does not load. | `TestAReadingStandsOnlyInALetAByOrATimes`. |
| VTT-1394 | A ruleset holding a reading whose condition holds a die, a `sum(place, key)` or a property the ruleset does not declare does not load, and the refusal names the file and the field. | `TestAReadingsConditionReadsSheetsNumbersAndReadings`, new in `dice_reading_test.go`: one of the three loads, or a condition reading a sheet, a bound number or a reading is refused. |
| VTT-1395 | A call hands a `roll` parameter the dice and the total of the name its `with` writes, and a ruleset whose `with` writes for one a name that holds no dice does not load. | `TestAProcedureReadsTheDiceOfARollItIsHanded`. |
| VTT-1396 | Each reading a use makes is one entry of the `readings` of the roll it read, in the order made, with its expression, its value, the lap's target and each value its condition read. | `TestAUseRecordsEachReadingOfItsDice`. |
| VTT-1397 | A ruleset holding an `outcome` whose `from`, as its ability runs it, names a number that no `roll` step bound and no `let` holding a reading bound does not load, and the refusal names the file, the field and the name. | `TestAnOutcomeIsStatedFromAReading`: a `let` holding no reading is accepted, or a `let` of a reading is refused. |
| VTT-1398 | A player or a spectator is sent a reading of a roll it is sent exactly when it would be sent every operand of that reading. | `TestALogSentARollsDiceIsSentWhatWasReadOfThem`. |
| VTT-1399 | `rulesets/tavern-brawl`'s `mug-volley` records, for the dice 6, 2, 5, 3, a reading of 2 and changes the target's `drink` by 2. | `TestTheShippedPoolAbilityCountsItsDice`. |
| VTT-1400 | In a DM's or an agent's window the Events panel writes, after a roll's dice and operands, each reading of the roll with its value and its operands. | `a roll's line says what was read of its dice`. |
| VTT-1401 | An expression that writes a reading with a subject other than `face` or `rank`, a comparison outside the five words, or `count(` with no `$name` after it does not parse, and the error names the word. | `TestParseRefusesAMalformedReading`, new in `expr_test.go`. |

Candidates the sort refuses:

- "A roll whose count comes to 0 still refuses": no rule changes, and
  `TestEvalDiceEvalTimeBounds` holds it.
- Item 12's refusals: VTT-1322, VTT-1323 and VTT-1356 hold them already.
- "`abilityLine` states an outcome's number as today": no rule changes;
  VTT-1230 and VTT-1232 hold the line.
- "There is no word for a mean": `funcArity` refuses any unknown function
  already, and an absent word is no rule of its own.
- "The engine does not roll again" and "the defender's player rolls": nothing
  is built for either.
- "The guide says so": prose, held by Phase 4b's reading against the
  ruleset.
- "A reading with no `where` reads every die": one case of VTT-1389, whose
  test holds it.

## Tasks

In dependency order. Each new check is seen red by the named break before
it is trusted, and the break is undone by its inverse edit.

### Task 0: sign-off, the ids

The owner signs the plan. `requirement-id` allocates the ids,
and the placeholders here and in the tests are replaced. Files: this plan.

### Task 1: the sheet gives up the word (D13; G1)

Files: `internal/rules/resolve.go`, `internal/rules/steps.go`, and
`internal/rules/export_test.go`, whose two lines a search for `reading{`
finds.

True when done: `grep -nw 'reading\|readingOf' internal/rules/*.go` finds no
identifier, `go test ./internal/rules/...` passes as before, and no
behaviour changed. No new check, so no break.

### Task 2: the contract (D12)

Files: `contract/vtt/v1/events.proto`, `contract/gen` by
`task generate:contract`.

True when done: `go build ./...` and `task build:client` pass, and
`check:breaking` reports nothing. Nothing writes the field yet; Tasks 5 and
6 bring its checks.

### Task 3: the grammar (D1 to D5, D8)

Files: `internal/rules/expr.go`, `internal/rules/expr_test.go`.

Tests: `TestParseAReading` (each aggregate, with and without `where`, each
subject, each comparison word, a nested reading, and `max($golf, 1)` still
the function), `TestParseRefusesAMalformedReading`,
`TestAReadingsConditionIsWalked` (`Refs`, `Scopes`, `ScopedRefs`,
`HasDice`, `Sums` and `Names` each answer what a right side holds),
`TestEvalRefusesAReading`. The existing tests of the four rewritten walks
pass unchanged.

Breaks: `Node.children` answers nothing for a reading, and
`TestAReadingsConditionIsWalked` goes red; `count` is added to `funcArity`,
and `TestParseRefusesAMalformedReading` goes red on `count(1, 2)`.

### Task 4: the loader (D6, D7, D9, D11; items 1, 5, 6, and the load half of 7 and 9; G2)

Files: `internal/rules/procedure.go`,
`internal/rules/schema/procedure.schema.json` (the `params` enum gains
`roll`; the description of `params`, of `with` and of an expression),
`internal/rules/schema/ability.schema.json` (the description of a
procedure's names), a new `internal/rules/dice_reading_test.go`.

Tests: `TestARulesetReadingTheDiceOfARollLoads`,
`TestAReadingOfANameThatHoldsNoDiceIsRefused`,
`TestAReadingStandsOnlyInALetAByOrATimes`,
`TestAReadingsConditionReadsSheetsNumbersAndReadings`, the load half of
`TestAProcedureReadsTheDiceOfARollItIsHanded` (a `with` naming a `let`'s
name, an unbound name, a `{thrown}` placeholder of a `roll` parameter, a
roll handed on to a second procedure), the load half of
`TestAnOutcomeIsStatedFromAReading`, and a reading after a `branch` whose
arms each rolled the name, after one where one arm did, inside a lap and
after it. A test holds the schema's `params` enum to `paramKinds`.

Breaks: `compiler.call` keeps `dice` on a result, and the call case of
`TestAReadingOfANameThatHoldsNoDiceIsRefused` goes red; `joinedName` keeps
`fromReading` when one arm set it, and `TestAnOutcomeIsStatedFromAReading` goes
red; `compiler.roll` is told its field may hold a reading, and
`TestAReadingStandsOnlyInALetAByOrATimes` goes red.

### Task 5: the run and the record (D10, D12; items 2, 3, 4, 7, 8, 9)

Files: `internal/rules/steps.go`, `internal/rules/resolve.go`,
`internal/rules/format.go` (`CallStep` holds its `roll` parameters),
`internal/rules/dice_reading_test.go`.

Tests: `TestAReadingAnswersFromTheDiceTheRollShowed`, with a roller that
counts what it is asked; `TestDiceThatShowTheSameAreRankedApart`;
`TestAReadingOverNoDiceIsZero`, with the division refused;
`TestAProcedureReadsTheDiceOfARollItIsHanded`, two abilities calling one
procedure; `TestAUseRecordsEachReadingOfItsDice`, with a reading in a `by`,
one roll read once for each of two targets, and a nested reading's
operands; the run half of `TestAnOutcomeIsStatedFromAReading`. A rehearsal
of an arm that rolls under a name leaves the name as it was (`apart`).

Breaks: the rank counts a die against itself, and
`TestDiceThatShowTheSameAreRankedApart` goes red; the reading is not
appended when made in a `by`, and `TestAUseRecordsEachReadingOfItsDice`
goes red; `CallStep.run` hands the procedure the caller's whole `dice`, and
a test that a procedure reads no caller's roll it was not handed goes red.

### Task 6: the projection (D14; item 9)

Files: `internal/perceive/projection.go`,
`internal/perceive/ability_cut_internal_test.go`.

Tests: `TestALogSentARollsDiceIsSentWhatWasReadOfThem`: a party member's roll
read against a literal, kept; a creature's roll read against the creature's
number, removed with the dice kept; a party member's roll read against a bound
number, removed with the dice kept; one roll read for a party target and a
creature target, one kept and one removed; the event the copy was cut from
unchanged. The existing test of what a cut leaves unchanged gains a reading.

Break: `cutUse` judges a reading's target operand by the roll's `target_id`,
and the two-target case goes red.

### Task 7: conformance and the shipped ruleset (D15, D16; item 10; G3)

Files: `internal/rules/conformance/conformance.go`, a new test in
`internal/rules/conformance`, and under `rulesets/tavern-brawl`:
`abilities/mug-volley.json`, `procedures/mugs-landed.json`,
`goldens/mug-volley-soaked.json`,
`goldens/mug-volley-wide.json`, `goldens/compiled/mug-volley.json` and
`guide.md`. Also `rulesets/dnd45e-minimal/guide.md`, and
each test G3's search finds that lists every ability of the ruleset.

True when done: `TestTheShippedPoolAbilityCountsItsDice` passes;
`conformance.Run` passes on both rulesets; each guide's "Procedures" says
what a reading is, where it stands and how a procedure is handed a roll,
and tavern-brawl's lists `mugs-landed` and `mug-volley`. The guide of
`dnd45e-minimal` ships no reading and says none of its abilities uses one.

Break: `compareOneEvent` skips a roll's readings, and a copy of the golden
that says the reading is 3 passes; with the comparison back it is refused
by name.

### Task 8: the client (D17; item 11)

Files: `client/src/view/spectator.ts`, a new
`client/test/dice-reading.test.ts`, `cmd/vtt/webdist` by
`task build:client`.

True when done: `a roll's line says what was read of its dice` passes, a
roll with no reading is written as `client/test/use-breakdown.test.ts`
holds it, and the test reads only paths `tools/ts-mutation-inputs.py`
hashes. Break: `rollLine` writes the first reading alone.

### Task 9: the register (D18)

Files: `docs/requirements.md`. The rows; VTT-1328 withdrawn and
succeeded. `check:requirements-chain` passes.

### Task 10: Phase 4a, Phase 4b, the commit, the gate, the report, the specifications (G1, G4)

`task check`, started with `/bin/sh`. The report goes to `docs/reports/`.
The specifications: SPEC-032 (the reading, the `roll` parameter,
`outcome.from`, what a use records), SPEC-024 (the grammar, the walks,
`sheetOf`), SPEC-016 (what a log holds of a reading), SPEC-007 (the
message and the field), SPEC-018 (a row for `Reading.expression` and
`Reading.target_id`), SPEC-022 (`rollLine`'s words), and SPEC-028 and
SPEC-029 for the renamed `sheetOf` alone.

## What the mutation gate asks

`check:mutation` mutates the changed lines of gated packages. This work
changes lines in `internal/rules`, `internal/rules/conformance` and
`internal/perceive`, all three gated.

- The plan adds no Go file that is not a test. If the implementer adds one,
  `git add -N` it before `task check`, or the step fails by name
  (VTT-1380).
- Task 1 changes every line that names the renamed type. Each mutant there
  is one the existing tests met in the last whole run; a survivor is judged
  as SPEC-020 says and is not excused for being a rename.
- The rank is written as a count over the dice, with no sort: a comparator
  under a stable sort has a boundary mutant no test can see.
- The greatest and the least are `slices.Max` and `slices.Min`: a
  hand-written `if v < m` has a boundary mutant that ties make equivalent.
- The aggregate is chosen from a map of functions, as `comparisons` is, and
  each refusal is an `if`: gremlins skips a `case`.
- Each of D7's flags needs a test where one arm sets it and one does not,
  or `joinedName`'s `&&` survives as `||`. Task 4 names both.
- Run `go clean -cache` before and after the gate.

## The owner's rulings on the open points

Ruled 2026-12-29, each on a question of its own:

1. A condition's comparison is spelled with `compare`'s words.
2. A reading holds one comparison, until ADR-012 §5's `all`, `any` and
   `not` are built for every condition. "Of the three highest dice, count
   those showing 5 or more" is `min(3, count($pool where face at_least 5))`;
   a range of faces is one count less another.
3. The right side reads a literal, a sheet, another reading and a bound
   number. A reading that read a bound number is in the world's log alone
   (D14).
4. There is one word for rank, counted from the highest. "Keep the lowest
   two" is `sum($pool where rank more_than count($pool) - 2)`.
5. An outcome may be stated from a number bound from a reading, whatever
   the reading was counted against. Nothing is refused for what the number
   lets a log work out; ADR-012 §16's visibility is where that is decided.
6. `mug-volley` ships as D15 writes it.

## For Phase 4a

The agent reads `go doc ./internal/rules`, the two schemas and the guides,
not the source. It is told that `go-arch-lint` and semgrep bind its tests,
and is given the tree's hash. Worth breaking: a reading of a roll bound in
one arm and read after the branch; a roll rebound in each lap and read in
the lap; one roll read for two targets from a player's log; a nested
reading whose inner condition reads the target; a handed roll handed on; a
procedure binding its own `roll` parameter's name; `max($golf)` where
`golf` is a `let`; a reading in a `times` above its ceiling; a use refused
after a reading was made; dice of two sizes in one roll.

## For Phase 4b

Read against the final tree: every sentence of D4, D10, D12 and D14; the
five worked readings against a run; each guide against its ruleset; the
row for VTT-1398 against `cutUse`; that no comment added says what the
code used to do.
