# Plan: an ability runs a procedure of steps

- **Ticket:**
  `docs/superpowers/specs/2026-12-28-an-ability-runs-a-procedure-of-steps-design.md`.
- **Base:** `d1cb115`. **Branch:** `feat/procedures-and-steps`, in the
  worktree `vtt-platform-visibility`.
- **Verdict:** passes with gaps, read by an agent that did not write the
  ticket, under the dev-cycle `verify-ticket` skill. The gaps are under
  "The verdict" and each is carried by a task below.
- **Amended after the verdict:** the owner ruled the open points on
  2026-12-28: a called procedure has its own names and hands back a
  result (D5), `steps` stands in both places (D21), `format_version`
  becomes `"4"` (D22, Task 9), and `outcome.from` reads a rolled number
  alone until ADR-012 §16's visibility is built (D10). The ticket's writer
  corrected the ticket for G1, G3 to G7 and the two halves check 3 found;
  the verdict below is as it was given, against the ticket before that.
  No second agent verified either change; Phase 4b reads them.
- **Not run:** `task check`, `task e2e`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker. Nothing was built;
  every statement about the tree below was read or searched for.

## The verdict

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command | Every path the ticket names exists. `compileCompositions`, `CompiledPower`, `Resolve`, `handleRuleset` and `TestScenarioLibraryRunsSelfContained` each resolve in the file named. `delta_expr` stands in `rulesets/dnd45e-minimal/atoms/`. Gap G1. |
| 2. Done is an observation | by reading | Items 1 to 8 name tests that cannot pass today: `decodeStrict` refuses `procedure` as an unknown field and `loadCompositions` refuses an ability without `compose`. Item 9 states what must stay true, and its last clause is false against item 8 (gap G7). Item 10's route half holds today; its guide half does not. No named test exists yet, so none was run. |
| 3. Rules are breakable | by reading | Each of the fifteen names an observation. Two are compound and have no item under "Done" that holds their second half: a `call` that leaves a parameter unbound or binds an undeclared one, and a count that evaluates below zero. Task 3 and Task 2 carry a test for each half. |
| 4. Scope | by command, then reading | Gaps G1 to G6 and G8. |
| 5. Recorded decisions | by command and reading | Nothing is overturned unsaid beyond gap G6. ADR-012 §6's "every step may have a condition" is left unbuilt in the ticket's own words. SPEC-024's composition validity matrix and SPEC-028's order of a use are in the ticket's list. |
| 6. Specifications moved | by command, then reading | The section is present and every path resolves. Gap G6. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | The ticket names `internal/harness` and `internal/adventure/testdata/ruleset` as places that write atoms. A search for `"compose"`, `"atom"` and `atoms/` finds none in `internal/harness`, and the adventure fixture holds no ability, only a sentence in its `guide.md`. The search does find `internal/mcp/world_layer_e2e_test.go`, which the ticket does not name. | Task 8 |
| G2 | Go tests that build a `CompiledPower` literal, or read `Resolution`, `BranchOutcomes` or `Effects` of one, under `internal/rules`, `internal/rules/conformance`, `internal/adventure` and `internal/gateway`. Found by `grep -rlE 'CompiledPower\{\|CompiledResolution\{\|BranchOutcomes\|rules\.Outcome\{\|\.Resolution\b' --include='*_test.go' internal cmd`. | Tasks 6 to 8 |
| G3 | `contract/vtt/v1/events.proto`: the comments on `AbilityUsed.outcomes` and `AbilityUsed.compared` say "one per target of an ability with a resolution". Both become false. The fields do not change. | Task 10 |
| G4 | `scenarios/goldens/toy-brawl/stream.json`, `door-watch/stream.json` and `adventure-night/stream.json` each record one use with its roll expressions, and `TestScenarioGoldenStreamsHaveNotDrifted` compares `expression` and the number of `rolls` unmasked. No scenario definition writes an expression. | Task 8 |
| G5 | Records the work moves that the ticket does not name: `docs/requirements.md` (rows worded in atoms, and rows whose test is deleted or renamed), `tools/mutation-equivalents.txt`, `tools/comment-ceilings.txt`, and the client's stored mutation report, which goes out of date because `rulesets/dnd45e-minimal/ruleset.json` is one of its inputs (`tools/ts-mutation-inputs.py`). | Tasks 0, 11, 12 |
| G6 | Three specifications describe behaviour this moves and are not in the ticket's list: SPEC-007 (what `outcomes`, `outcome_summary` and `compared` hold), SPEC-016 (what a log holds of a use, and its consequence on "a resolution"), SPEC-025 (the smoke pass's walk of "its resolution's roll or `vs` or a resource change of either branch or of its effects"). | Task 13 |
| G7 | Item 9 says "only the recorded rolls' expressions and the compiled dumps differ". Under item 8 more differs: see D17. | D17, Task 5 |
| G8 | `conformance.go` is more than a dump. `branchReads`, `unheldRead` and `unevaluableOutcome` walk the fixed shape and evaluate one branch's outcome by itself, which a step that reads a bound name cannot be. | D15, Task 4 |

**Found false in what I was told, not in the ticket.** The scenario library
runs no seeded roller: `gateway.Server` rolls through
`rules.NewCryptoRoller`, and the library's probes read resources and
conditions that hold whatever the dice show. No scenario expects a hit or a
miss. The fixed dice are in each ruleset's `goldens/*.json`, which
`conformance.Run` replays through `tableRoller`, one scripted entry per dice
term in the order evaluated. D17 answers the dice question against those.

## Constraints that bind every task

- CLAUDE.md rule 2: no gate is weakened. A ceiling in
  `tools/comment-ceilings.txt` only goes down.
- Rule 3: the proto's fields, messages and enum values do not change. Task 10
  changes two comments and regenerates.
- Rule 4: `rules.Resolve` reads the fold and answers a batch. No event is
  added and nothing but `engine.Apply` changes state.
- Rule 5: the step words (`roll`, `let`, `compare`, `bands`, `outcome`,
  `effect`, `branch`, `each`, `call`) are ADR-012 §6's, not a game system's.
  Found: the one rule of `.semgrep/vocabulary.yml` holds none of them. Every
  test fixture in Go keeps the neutral words the existing fixtures use
  (`golf`, `quebec`, `zulu`); `hit`, `miss`, `dazed` and `hp` stand only
  under `rulesets/`.
- Rule 9: answered in the ticket. MapTool's macros are not borrowed.
- Rules 8 and 10 for every citation and comment. The deleted headers of
  `compile.go` and `format.go` are history and are not carried over.
- No backward compatibility (the owner, 2026-11-28). No code reads the old
  format, and no test loads one to show it is refused, beyond the two
  refusals the ticket states as rules (`compose`, `atoms/`).
- No automatic defaults (the owner, 2026-11-08): every field below is
  required unless marked optional, and an optional one is optional today.
- No homonyms (the owner, 2026-11-30). Found by search over `internal`,
  `cmd`, `contract/vtt`, `client/src`, `rulesets` and `scenarios`:
  `procedure`, `procedures`, `up_to`, `"with"`, `"on"`, `"of"`, `"is"`,
  `"then"` occur nowhere outside comments; `label` is already the word for
  what a comparison answers (`reservedBranchLabels`); `targeting`, `range`
  and `max_targets` keep the sense they have in `Targeting` and on the
  ruleset route; `caster` and `target` keep the sense the expression
  grammar and `AbilityUsed.Operand.Scope` give them. One collision stands by
  the owner's ruling (D21): `steps`.
  `places`, `forms`, `condition`, `properties` and `name` keep their one
  sense: a parameter and a bound name are never written under `name`.
- `pack` is no identifier (`check:no-pack`).
- A refusal at load is `fieldErr`'s form, `rules: <path>: field "<field>":
  <message>`, the field written as its path from the file's root, as
  `procedure[0].steps[2].arms.hit[1].by`.
- A chain of refusals is written as `if`s, never a `switch`
  (`tools/mutation-scope.md`): the mutation tool skips a `case`.

## Decisions

Each names what forced it. A decision with no forcing reason is marked a
preference.

**D1. One call, one batch, the same `AbilityUsed`.** The proposal holds.
`Resolve` keeps its signature; `handleUseAbility` does not change. Every
field of `AbilityUsed` can be filled from a procedure of the nine steps
(D12). A roll made outside an `each` over targets has an empty
`Roll.target_id`; `cutUse` reads `party[""]` as false, and D7 lets no
target-scoped operand stand there, so nothing is withheld wrongly. No
additive change is needed. Forced by: the ticket's non-goals.

**D2. The compiled ability keeps its name and its three read fields.**
`Ruleset.Compiled` stays a map of `*CompiledPower`, and `ID`, `Name`,
`Description`, `Usage`, `Targeting` and `Item` stay. `Resolution`,
`BranchOutcomes`, `Effects`, `CompiledResolution`, `Outcome` and its three
kinds, `AtomDef`, `ParamDef`, `Contribution`, `EffectTemplate` and
`Ruleset.Atoms` are deleted; `Procedure []Step` is added. Forced by: the
search for readers. `internal/gateway/metadata.go`, `Ruleset.AimFault`,
`Ruleset.ItemFault`, `Ruleset.Spends` and `checkSheet` read only the kept
fields, so none of them changes and item 10's route half needs no code.

**D3. The ability file.** `id`, `name`, `description`, `usage`, `item` and
`aim_at` are as today. `compose` is gone. Two fields are new and required:

    "targeting": { "range": 1, "max_targets": 2 }
    "targeting": { "range": "@item.range", "max_targets": 1 }
    "procedure": [ <step>, ... ]

`range` is a non-negative integer, or the string `@item.<key>` in an
ability that names an item, kept as `Targeting.RangeFrom`. `max_targets`
is an integer of at least one. Forced by: the ticket's item 1 and its
non-goal "targets beyond what an ability says today". The words are the
ones `Targeting` and the route already use, so nothing is renamed.

**D4. A procedure file.** `procedures/<id>.json`:

    { "id": "golf", "params": { "quebec": "number", "amount": "expr" },
      "steps": [ <step>, ... ], "result": "kilo" }

`params` is required and may be `{}`. `result` is optional as ADR-012 §6
has it, and is absent or a name: no default stands in for one. A
parameter's kind is `expr`, `number`, `resource` or `condition`. The kind
`int` is gone with the targeting atom that used it. Parameters are spliced
as text, by the rules `substTemplate` already keeps: an `expr` parses whole
and is spliced in parentheses, a name is one identifier, and no placeholder
stands in a reference's scope position. Forced by: SPEC-016. `cutUse`
withholds an operand by its scope, so a roll must record that it read
`@caster.str`, not a number handed in. A parameter passed as a value would
lose where it was read. An ability's own `procedure` has no parameters,
and a placeholder there is refused.

**D5. A called procedure has its own names and hands back one result.**
The owner's ruling, 2026-12-28, on ADR-012 §6: "a procedure has
parameters, steps and an optional result", and one procedure must be
callable twice on one path.

- **Its own names.** A procedure's steps start with no name bound. They
  read no name of the caller and the caller reads none of theirs. What a
  procedure knows of its caller is its parameters. So an `expr` handed to
  a parameter may not read `$name`: spliced in, it would read a name of
  the procedure's. It is refused at the call, as `reads $<name>, and a
  procedure reads none of its caller's names`. Open point 1 follows from
  this.
- **The result.** `result` names one name the procedure's steps bind on
  every path, outside any `each`. Its kind is that name's: a number, a
  rolled number, or a label with the labels it can hold. The loader knows
  the kind, and for a label every label, when it compiles the call, so a
  `branch` on it is checked like any other (D11) and a rolled result may
  stand in `outcome.from` (D10).
- **One result suffices.** `weapon-attack` yields a label and a rolled
  number today. Its `outcome` step stands inside the procedure, where both
  are in reach, and the caller needs the label alone. A procedure that
  must hand back two things is two procedures or is written in place.
- **The call binds it.** `"as"` on a `call` binds the result in the
  caller's names. A call to a procedure with a result must hold `as`, and
  a call to one without must not: each is refused, naming the procedure.
  The name under `as` is bound once on the path like any other, so two
  calls of one procedure on one path bind two names.
- **At load and at the run.** `Load` still compiles the callee's steps at
  each call site, with that site's parameters spliced in, because one
  procedure is bound differently by many abilities. What it keeps is a
  `CallStep`: the compiled steps, the result's name and the name it is
  bound as. The run gives a `CallStep` a fresh set of names, runs its
  steps, and binds the result in the caller's set. The resources and
  conditions the use has changed are one state through every call (D13).
- **The target.** A call site inside an `each` over targets compiles the
  procedure with a target; one outside compiles it with none. So D7's
  refusals fall on the procedure's steps per call site, named against the
  ability's file with the path through the call: a procedure that reads
  `@target`, writes `"on": "target"` or holds an `outcome` loads when
  every call of it stands inside an `each` over targets, and a procedure
  holding an `each` over targets loads when no call of it does.
- **The reason.** An effect inside a called procedure names the innermost
  arm around it, the procedure's own first and else the caller's (D12).

**D6. The nine steps.** A step is a JSON object holding exactly one of the
nine step words; every other key it holds must belong to that step.

| Step | Fields | Binds |
|---|---|---|
| `roll` | `"roll": <expression>`, `"as": <name>` | a number, marked as rolled |
| `let` | `"let": <expression>`, `"as": <name>` | a number |
| `compare` | `"compare": <name of a number>`, `"is"`: `at_least`, `more_than`, `at_most`, `less_than` or `equal`, `"against": <expression>`, `"then": <label>`, `"else": <label>`, `"as": <name>` | a label, one of the two |
| `bands` | `"bands": [ {"up_to": <integer>, "label": <label>}, ..., {"label": <label>} ]`, `"of": <name of a number>`, `"as": <name>` | a label, the first band whose `up_to` is at least the number |
| `outcome` | `"outcome": <name of a label>`, `"from": <name of a rolled number>` | nothing |
| `effect` | `"effect": "resource_change"`, `"resource": <key>`, `"by": <expression>`, `"on"`: `caster` or `target`; or `"effect": "apply_condition"` or `"remove_condition"`, `"condition": <id>`, `"on"` | nothing |
| `branch` | `"branch": <name of a label>`, `"arms": { <label>: [ <step>, ... ], ... }` | what every arm binds |
| `each` | `"each": "target"`, `"steps": [...]`; or `"each": "count"`, `"times": <expression>`, `"ceiling": <integer>`, `"steps": [...]` | nothing that outlives a lap |
| `call` | `"call": <procedure id>`, `"with": { <param>: <string>, ... }`, and `"as": <name>` exactly when the procedure has a `result` | the procedure's result, of its kind |

A field that names a bound name holds the bare name. An expression reads a
bound number as `$name` (D8). `compare`, `bands`, `outcome` and `branch`
take a name, never an expression. Forced by: ADR-012 §19 point 6, "what
was compared". With a name on the left, both sides of a comparison are
already in the record: the name where it was bound, the `against` where it
is compared (D12). `on` uses `caster` and `target` because those are the
words every expression and the wire already use for the two sheets.

**D7. The target.** `@target`, `#target`, `^target`, `"on": "target"` and
`outcome` stand only inside an `each` over targets, and an `each` over
targets stands in no other. Outside one they are refused at load, in a
procedure's steps at each call site (D5). Forced
by: `AbilityUsed.Outcome.target_id` and `ResourceChanged.actor_id` need one
actor, and today's `Resolve` supplies it by looping; the loop is now the
ruleset's to write.

**D8. `$name` in the grammar.** `ref` gains `'$' IDENT`, with no scope.
`Parse` reads it in any position; `Expr.Names` answers the names an
expression reads; `Eval` and `EvalScoped` refuse one in the words
`notEvaluated` uses for a sum; the loader refuses one in a
`default_max_expr`, a threshold's `when` and a derived property's part,
through one helper beside `sumOutsideAPart`. Forced by: the grammar has no
bare identifier (`unexpected identifier ... bare identifiers are only valid
as function calls`), and `@`, `#` and `^` each already mean a kind of
sheet value. A preference within that: `$` over a fourth scope word.

**D9. Dice stand in `roll` alone, and a `roll` holds a die.** After
parameters are spliced, `Expr.HasDice` refuses a die in `let`, `against`,
`by` and `times`, as `holds dice, and only a roll step rolls`, and refuses
a `roll` with no dice term, as `holds no die: write let`. Forced by: item
3 for the first half. For the second: a `roll` is written to `rolls`,
which every log is sent, and a `let` to `compared`, which none but the
world's is; a diceless `roll` would be a `let` that publishes its value.

**D10. `outcome.from` names a rolled number.** A number bound by `let` is
refused there; a call's result that is a rolled number is accepted.
Decided by the ticket's writer on 2026-12-28, to stand until ADR-012 §16's
visibility is built. Forced by: VTT-1244, `outcome_summary` and `outcomes` hold
"nothing of what a roll was compared with", and both are forwarded whole.
ADR-012 §16's visibility per binding is not built, so the loader keeps a
number that may hold a target's value out of the one step that publishes.

**D11. A `branch` lists every label its name can hold, and no other.** An
arm that does nothing is written `[]`. Forced by: no automatic defaults.
The ticket refuses a label the name cannot hold; this adds the other
direction, so a ruleset says what a miss does.

**D12. What the run records**, in the order the steps run:

- `roll`: one `Roll` appended to `rolls`: `expression` is the step's
  spliced source, `results` and `sides` every die in order, `total` the
  value, `target_id` the lap's target or empty, `operands` as `evaluation`
  records them today.
- `let`: one `Roll` appended to `compared`, the same fields, no dice.
- `compare`: one `Roll` appended to `compared`, of the `against`
  expression: its source, its value, its operands, the lap's target. For
  the shipped attacks this is the entry `compared` holds today.
- `outcome`: one `Outcome` appended to `outcomes`: the target, the label,
  the rolled number.
- `bands`, `branch`, `each`, `effect`: nothing in `AbilityUsed`. An
  effect's amount is no longer a `Roll`; `ResourceChanged.delta` holds it.
- A `$name` read is one `Operand` with no scope and no kind, `key` the
  name, `value` what it held. `cutUse` already removes an operand of no
  scope from every copy but the world's, and clears that roll's `sides`
  (VTT-1247, VTT-1251), so a bound number that came from a target's sheet
  is not forwarded as an operand. The DM's Events pane writes it `@name`;
  the client is not this ticket's.
- `outcome_summary`: for each target in the use's order, joined by `; `,
  one part per outcome stated for it, `<name> on <target>: <label>, rolled
  <number>`, or `<name> on <target>` for a target with none. For today's
  abilities this is today's string.
- `ResourceChanged.reason`, `ConditionApplied.source` and
  `ConditionRemoved.reason`: `ability:<id>:<label>` for an effect inside a
  branch's arm, the label of the innermost arm, a called procedure's own before its
  caller's, and
  `ability:<id>:effect` outside any arm. The cost stays
  `ability:<id>:usage`. So `usage` and `effect` stay reserved labels
  (`reservedBranchLabels`), and `always` is no longer reserved.

Forced by: item 8, and item 9's "the same results, hit points and
conditions", which the goldens hold together with each reason.

**D13. A step reads the state as the use has left it.** `resolveState`
stays: `running`, `changedOrder`, `condOverride`, `applyDelta`,
`readingOf`, `absentRead`, `evalScoped`, `hasCondition`, `setCondition`
and `evalThresholds` are kept as they are. The run adds the bound names
and the records to it. Every expression is evaluated against
`readingOf(caster)` and `readingOf(target)` taken at that step, as
`applyOutcomes` does today, so a later step and a later lap read what an
earlier one changed. Thresholds are still evaluated once, after the
procedure. Forced by: item 7, and no reason to move what works.

**D14. A sheet's missing number is refused where a step reads it.**
Today's opening check (`checkAttrScopedRefs`) reads the one roll and the
one `vs` before the cost. A procedure has no one roll, and a number an arm
reads must not refuse a use that never takes the arm (SPEC-028,
`TestQADUAnAbsentDerivedValueNoStepReadsRefusesNothing`). `absentRead`
gains the case: an `@` reference to a number the actor's sheet does not
hold, as `actor "<actor>" has no value for number property "<key>": its
sheet does not hold it`. Forced by: the shape no longer names a roll to
check first. D18 lists where each refusal lives.

**D15. Conformance walks every arm by running it.** `rules.Rehearse(rs,
st, cmd, rng) error` shares `Resolve`'s whole path and, at each `branch`,
also runs every arm not taken on a copy of the use's state and discards
what it did, answering the first refusal. The smoke pass calls it in place
of `Resolve`. `unevaluableOutcome`, `branchReads` and `spending` are
deleted; `unheldRead` keeps its static walk over
`CompiledPower.Reads()`, which answers each expression of the procedure
with the words of the step it stands in. Forced by: VTT-1156, an arm the
smoke roll does not take is still evaluated through each entry, and an
arm's step can no longer be evaluated alone because it reads names earlier
steps bound.

**D16. Steps are exported types with one unexported method.** `Step` is an
interface whose only method is unexported; `RollStep`, `LetStep`,
`CompareStep`, `BandsStep`, `OutcomeStep`, `EffectStep`, `BranchStep`,
`EachStep` and `CallStep` hold exported fields. Forced by: `conformance` is another
package and writes the dump, and `tools/mutation-scope.md`: the run
dispatches by method, not by a `switch` the mutation tool cannot enter.

**D17. What changes in the goldens, and what does not.** The dice of a
use are the same dice in the same order. `tableRoller` hands out one
scripted entry per dice term evaluated. Today a use of an attack
evaluates, for each target, the attack's term and then the one damage
term of the branch taken; the rewrite (below) evaluates, for each target,
the attack's `roll` and then one damage `roll`. Every golden's `rolls`
input, `want_error`, `outcome_summary`, `compared`, every
`ResourceChanged` with its `delta`, `new_value` and `reason`, and every
condition event stay as written. What differs in `want_events`'
`AbilityUsed.rolls`:

- an expression loses the parentheses the atom splice added, as
  `1d20 + @caster.dex + (@item.proficiency)` becomes
  `1d20 + @caster.dex + @item.proficiency`;
- a damage roll is recorded as rolled, not as the change made: in
  `hunters-flurry-two-targets` the entries `total: -7` and `total: -4`
  become `7` and `8`, and the changes stay `-7` and `-4`;
- an amount with no die is no entry: `fists`' `(1)`, and `sober-up`'s
  `0 - #target.drink`.

So item 9's last clause is true of results, hit points and conditions and
false of "only the expressions". The compiled goldens are rewritten whole.

**D18. Where each refusal of a use lives.**

| Refusal | Where after | Words |
|---|---|---|
| unknown ability, unknown actor | `Resolve`, first | unchanged |
| the use's reference | `Ruleset.ItemFault` | unchanged |
| no target, too many, a duplicate, an unknown one | `Resolve`, before the cost | unchanged |
| a limited ability's resource not held, or too little | `Resolve`, before the range | unchanged |
| no token, a target with none in the scene, out of range | `Resolve`, last before the run | unchanged |
| a number the caster's or a target's sheet lacks | the step that reads it (D14) | moved: `missing attribute` and `missing defense` are gone |
| an absent derived value, a missing maximum | the step that reads it, through `absentRead` | the reason unchanged, the prefix moved |
| a resource an effect's actor does not hold | the `effect` step | unchanged |
| a value outside the 32-bit range | the step that made it | unchanged but for the prefix |
| a count above its ceiling or below zero | the `each` step | new |

A refusal from a step opens `rules: resolve: ability "<id>" `, then the
step: `roll "<as>": `, `let "<as>": `, `compare "<as>": `, `each count: `
or, as today, `resource_change on "<resource>": `. A refused use still
answers no events, whatever step refused it: the run builds its batch in
memory and `Resolve` returns it or the error. The one observable move in
order: a number a sheet lacks is now refused after the cost and the range
are checked, where it was refused before them.

**D19. The loader refuses the old format in two places and no more.**
`decodeStrict` already refuses `compose` as `json: unknown field
"compose"`, naming the file. `Load` refuses a ruleset directory that holds
`atoms`, naming that path. No other code knows the old format. Forced by:
the ticket's two rules and the ruling of 2026-11-28.

**D20. The sweep keeps a test by its subject.** A test whose subject is
the atom machinery (the provides and consumes graph, the phases, the
targeting contribution, an atom's parameters) is deleted with it. A test
whose subject survives (a two-actor expression, an item read, a reach from
the item, a derived value in a use, the record of a use, aim, places, a
sheet's fit, a route) keeps its assertions and gets a fixture written as a
procedure. The implementation report lists every deleted test with what it
held. Forced by: "no old-format tests kept", and the standing finding that
a deleted test deletes coverage nobody named.

**D21. `steps` stands in both places.** A procedure's and an `each`'s
field is `steps`, ADR-012 §6's word, and a scenario file's `steps` under
`scenarios/` is left as it is. Forced by: the owner's ruling, 2026-12-28.

**D22. `format_version` is `"4"`.** `formatVersion` and
`formatVersionWant` change, the second to say what format `"4"` holds.
`checkFormatVersion` is already general: it refuses every value but
`formatVersion`, `"3"` now among them, before any other field is read, so
no check is added and no fixture is written to show `"3"` refused beyond
the ones that already hold "another value". Forced by: the owner's
ruling, 2026-12-28, and SPEC-024's reason for the field.

## The format, shown on the shipped abilities

`rulesets/dnd45e-minimal/procedures/weapon-attack.json`. It states the
target's result itself and hands back the label:

    { "id": "weapon-attack",
      "params": { "attack_stat": "number", "defense": "number" },
      "steps": [
        { "roll": "1d20 + @caster.{attack_stat} + @item.proficiency", "as": "attack" },
        { "compare": "attack", "is": "at_least", "against": "@target.{defense}",
          "then": "hit", "else": "miss", "as": "struck" },
        { "outcome": "struck", "from": "attack" }
      ],
      "result": "struck" }

`rulesets/dnd45e-minimal/procedures/weapon-damage.json`, with no result:

    { "id": "weapon-damage",
      "params": { "amount": "expr" },
      "steps": [
        { "roll": "{amount}", "as": "damage" },
        { "effect": "resource_change", "resource": "hp", "by": "0 - $damage", "on": "target" }
      ] }

`hunters-flurry`, after its unchanged `id` to `aim_at`. One damage roll is
made before the branch and both arms read it, which is what "a miss grazes
for part of it" says. The damage is rolled in the ability, not in
`weapon-damage`, because both arms read it and a procedure hands its
caller nothing but its result:

    "targeting": { "range": "@item.range", "max_targets": 2 },
    "procedure": [
      { "each": "target", "steps": [
        { "call": "weapon-attack", "with": { "attack_stat": "dex", "defense": "ac" },
          "as": "strike" },
        { "roll": "(@item.damage_dice)d(@item.damage_die) + @caster.dex", "as": "damage" },
        { "branch": "strike", "arms": {
          "hit":  [ { "effect": "resource_change", "resource": "hp", "by": "0 - $damage", "on": "target" } ],
          "miss": [ { "effect": "resource_change", "resource": "hp", "by": "0 - half($damage)", "on": "target" } ]
        } }
      ] }
    ]

Against `hunters-flurry-two-targets`, with its dice `13, 5, 3, 6`: the
cutter's attack is 17 against 15, a hit, damage 5 + 2, hit points 8 to 1;
the archer's attack is 7 against 14, a miss, damage 6 + 2, half of it 4,
hit points 6 to 2. Both are today's. The roll could instead stand in each
arm; the dice and every result would be the same, and the ruleset would
say twice what it says once.

`staggering-blow`:

    "targeting": { "range": "@item.reach", "max_targets": 1 },
    "procedure": [
      { "each": "target", "steps": [
        { "call": "weapon-attack", "with": { "attack_stat": "str", "defense": "fort" },
          "as": "strike" },
        { "branch": "strike", "arms": {
          "hit": [
            { "call": "weapon-damage",
              "with": { "amount": "(@item.damage_dice)d(@item.damage_die) + @caster.str" } },
            { "effect": "apply_condition", "condition": "dazed", "on": "target" }
          ],
          "miss": []
        } }
      ] }
    ]

`longsword-strike`, `crossbow-shot`, `goblin-scimitar` and
`goblin-shortbow` are `staggering-blow` without the condition, each with
its own stat, defense and amount.

No shipped ability calls one procedure twice on a path. The owner's
example, a power that attacks one target twice, is written so, and is a
fixture of Tasks 2 and 3 in neutral words:

    { "call": "weapon-attack", "with": { ... }, "as": "first" },
    { "call": "weapon-attack", "with": { ... }, "as": "second" }

Each call rolls, compares and states an outcome with its own names, so the
target has two entries in `outcomes` and two parts in `outcome_summary`.

`rally`:

    "targeting": { "range": 1, "max_targets": 1 },
    "procedure": [
      { "each": "target", "steps": [
        { "roll": "1d6 + @target.con", "as": "mend" },
        { "effect": "resource_change", "resource": "hp", "by": "$mend", "on": "target" }
      ] }
    ]

`rulesets/tavern-brawl/procedures/footing-contest.json`:

    { "id": "footing-contest",
      "params": { "attack_stat": "number" },
      "steps": [
        { "roll": "1d20 + @caster.{attack_stat}", "as": "attack" },
        { "compare": "attack", "is": "at_least", "against": "@target.footing",
          "then": "hit", "else": "miss", "as": "landed" },
        { "outcome": "landed", "from": "attack" }
      ],
      "result": "landed" }

`chair-swing`:

    "targeting": { "range": 1, "max_targets": 1 },
    "procedure": [
      { "each": "target", "steps": [
        { "call": "footing-contest", "with": { "attack_stat": "brawn" }, "as": "swing" },
        { "branch": "swing", "arms": {
          "hit": [
            { "roll": "1 + 1d4", "as": "spill" },
            { "effect": "resource_change", "resource": "drink", "by": "$spill", "on": "target" },
            { "effect": "apply_condition", "condition": "dazed-by-ale", "on": "target" }
          ],
          "miss": []
        } }
      ] }
    ]

Against `chair-swing-hit`, dice `16, 2`: attack 19 against 10, a hit, spill
3, drink 0 to 3, the condition with source `ability:chair-swing:hit`. All
today's; the second roll's expression loses its outer parentheses.

`fists` is `chair-swing` whose hit arm is one effect, `"by": "1"`.
`sober-up` is one `each` over targets holding one effect, `"by": "0 -
#target.drink"`; `splash-of-water` one holding `remove_condition`.

The shipped rulesets do not use `let`, `bands` or an `each` over a count.
Each has its tests in `internal/rules` (Tasks 2 and 3).

## What is checked at load

In this order for one ability. A call's steps are compiled where the call
stands, with its parameters spliced in and a set of names of their own
(D5). Each refusal names the ability's file and the field's path, through a call
as `...steps[1].call(weapon-damage).steps[0].roll`.

0. **The format.** `checkFormatVersion` refuses a manifest whose
   `format_version` is not `"4"`, before anything else is read (D22).
1. **Shape.** `targeting` and `procedure` present, `procedure` not empty.
   Each step holds one step word of the nine. One of ADR-012 §6's other
   seven is refused as `holds step "<word>", which this loader does not
   run`; anything else as `holds no step: a step is one of roll, let,
   compare, bands, outcome, effect, branch, each, call`. A key the step
   does not have, and a required one missing, are each refused by name.
2. **Procedures, before any ability.** Each `procedures/*.json` decodes
   strictly; a `result`, when present, is a non-empty name; its id is
   non-empty, bounded by `maxIDBytes` and unique; each
   parameter's kind is one of the four; every placeholder in its steps
   names a declared parameter and none stands in a scope position
   (`checkPlaceholders`, `checkNoScopePositionPlaceholder`, both kept).
3. **The call graph.** Every `call` names a declared procedure. A depth-
   first walk from each procedure, in id order, refuses one that reaches
   itself, naming the chain as `cycleErr` does for `extends`. This runs on
   the files as written, so a procedure no ability calls is checked too.
4. **Parameters.** At each call: a parameter the procedure does not
   declare, then one it declares that is not bound, each by name; an
   `expr` that does not parse, holds a sum or reads a `$name` (D5); a
   `number` or `resource` that is no property of that type; a `condition`
   the ruleset does not declare. `bindAtom`'s checks, kept without `int`.
   Then the result: `as` on a call to a procedure with no `result`, as
   `binds "<as>", and procedure "<id>" hands back no result`; no `as` on
   a call to one with a result, as `must bind the result of procedure
   "<id>"`.
5. **Names, one path at a time.** The loader walks the steps in order
   with the set of names bound so far, each with its type: a number, a
   rolled number, or a label with the labels it can hold.
   - A step that binds refuses a name already in the set, bound or not on
     every path.
   - A step that reads refuses a name not in the set, a name bound on some
     path only, and a name of the wrong type: a label where a number is
     read, a number where a label is, a number not rolled in `from`.
   - After a `branch`, a name every arm bound with one type is bound; a
     label's set is the union of the arms'. A name some arm bound and
     another did not is kept as bound on some path only, so it can be
     neither read nor bound again.
   - A name bound inside an `each` is bound once in each lap and ends with
     the lap: after the `each` it is kept as bound on some path only.
   - `branch` refuses a name that holds no label, an arm for a label the
     name cannot hold, and a label it can hold with no arm (D11).
   - A `call` starts its procedure's steps with an empty set, so a name
     the caller bound is refused there as not bound, and the same name may
     be bound on both sides. When the steps end, `result` must be in the
     procedure's set as bound on every path, else it is refused as
     `result "<name>" is not bound on every path of procedure "<id>"`.
     The caller's set then gains the name under `as`, with the result's
     kind and labels, under the rule for any step that binds.
   - A label is non-empty and not reserved; `then` and `else` differ. A
     name matches the identifier pattern the grammar reads after `$`.
6. **Expressions**, after the splice: each parses; holds no sum; dice by
   D9; a bare `@`, `#` or `^` reference is refused as today; a target
   reference by D7; an item reference through `itemScope.read`, kept; any
   other reference through `checkPropertyRef`, kept. An effect's
   `resource` is a resource property and its `condition` a declared one.
7. **Repetition.** An `each` over a count holds `ceiling` as a JSON
   integer of at least one; a string, an expression or a missing field is
   refused as `must be a whole number written in the file`.
8. **The item's entries**, `checkItemEntries`, unchanged, now fed the reads
   the walk above recorded, and the reach from `targeting.range`.

## Tasks

Tests are written before the code they hold, and each is then broken on
purpose, per the process. Tasks 1 to 3 leave every test in the tree green.
**Task 4 cannot**: it replaces the format, so from its start until Task 8
ends, test files that build the deleted types do not compile and fixtures
written with atoms do not load. Within that stretch each task says which
packages it brings back.

### Task 0: sign-off, the ids

The owner rules open point 1. Each rule of the ticket, and each rule D7,
D9, D10, D11 and D14 adds, gets its row from `requirement-id`, tried first
on a copy of the register. A new row names the search that bounds it.

### Task 1: a bound name in the grammar (D8)

Files: `internal/rules/expr.go`, `expr_test.go`, `expr_fuzz_test.go`,
`load.go`, a new test file for the three positions that refuse a name.

True when done: `Parse` reads `$name` and refuses `$name.key`;
`Expr.Names` answers the names in order; `Eval` and `EvalScoped` refuse
one; `Load` refuses one in a `default_max_expr`, a `when` and a part. The
adjudicated lines of `expr.go` are untouched and each still stands
once, or twice where its entry says so. Both shipped rulesets load.

### Task 2: the steps and the run (D6, D12, D13, D14, D16; items 2, 6, 7, 8)

Files: `internal/rules/format.go` (the `Step` types, beside the old shape
for now), a new `internal/rules/steps.go` (each type's run, the use's
names and records), `resolve.go` (`absentRead`'s new case), new test
files in package `rules` that build a procedure as Go values.

True when done, each shown by a test that runs a hand-built procedure
against a fixed roller: a `roll` binds its total and appends one `Roll`; a
`let` appends to `compared`; `compare` answers each of its five
comparisons at, above and below the boundary; `bands` answers the first
band at each `up_to` and one above it; `outcome` appends one `Outcome`;
each of the three effects lands on the caster and on the target and names
its arm's label as its reason; a `CallStep` runs its steps with names of
their own and binds its result, and one procedure's steps called twice on
one path, under two names, run twice and leave two outcomes; `branch` runs the arm of the label held and
no other; `each` runs once per target in the use's order, and `times`
laps for a count; a count above its ceiling, and one below zero, answers
an error and no events; a later step reads a resource an earlier one
changed; a second lap reads what the first did; a `$name` read is an
operand with no scope. `Resolve` is not yet wired to any of it.

### Task 3: reading and checking a procedure (D3 to D5, D7, D9 to D11, D21; items 1, 3, 4, 5)

Files: a new `internal/rules/procedure.go` (decoding steps, the procedure
files, the call graph, the expansion, the walk over names), new test
files. `compile.go`'s `itemScope`, `itemScopeOf`, `checkItemEntries` and
`substTemplate`, and `load.go`'s placeholder checks, are called as they
are.

True when done: a test compiles a procedure holding each of the nine
steps into the Task 2 types, and one test per refusal of "What is checked
at load" sees its words, its file and its field. Among them the two
halves check 3 found without an item: a call that leaves a parameter
unbound, and one that binds an undeclared one. And D5's: a call binds a
label result and a `branch` on it is held to its labels; a call binds a
rolled result and an `outcome` reads it; `as` with no result, a result
with no `as`, a `result` not bound on every path or bound in a lap, a
procedure's step reading a caller's name, an `expr` parameter reading
`$name`, a procedure reading `@target` called outside an `each` over
targets, and one procedure called twice on one path under two names,
which loads. Nothing calls the new code from `Load` yet.

### Task 4: the swap, in the code (items 1, 9; D1, D2, D15, D19)

Files: `internal/rules/load.go`, `compile.go`, `format.go`, `resolve.go`,
`sheet.go` if a comment names the old shape, `schema/ability.schema.json`,
a new `schema/procedure.schema.json`, `schema/atom.schema.json` deleted,
`internal/rules/conformance/conformance.go`.

True when done: `Load` reads `procedures/`, refuses `atoms`, decodes an
ability's `targeting` and `procedure`, and fills `Compiled` through Task
3's code. `loadAtoms`, the contribution decoders, `loadCompositions`'
compose half, `compilePower`, `bindAtom`'s `int` arm, `buildAndSortDAG`,
the phase functions, `compileTargeting`, `compileResolution`,
`compileEffects`, `itemReachKey`, `bindReach` and `placeholderUses` are
gone, with every type D2 deletes. `Resolve` keeps its checks in D18's
order, drops `checkAttrScopedRefs`, spends the cost, runs the procedure,
evaluates thresholds and builds `AbilityUsed` by D12. `Rehearse` exists.
`conformance.go` dumps a compiled ability as its targeting and its
steps in the format's own words, a call as its procedure's id, its `as`
and the steps compiled for that site, arms in the order of the name's
labels, and its smoke pass follows D15. `go build ./...` passes. No test
package under `internal/rules` is expected to pass yet.

### Task 5: the shipped rulesets (item 9; D17)

Files: under `rulesets/dnd45e-minimal/` and `rulesets/tavern-brawl/`:
`abilities/*.json`, `procedures/` new, `atoms/` deleted, `goldens/*.json`,
`goldens/compiled/*.json`, `ruleset.json` (`version`).

True when done: each compiled golden is derived by hand from the ability
file first, then checked against the dump, never generated (ADR-009, and
`scenarios/goldens/README.md`'s rule). Each golden's diff is confined to
`AbilityUsed.rolls` and is one of D17's three kinds; a diff anywhere else
is a defect in Task 2 or 4, not a golden to update. `conformance.Run`
passes on both directories.

### Task 6: the tests of `internal/rules` (D20; G2)

Files: every `*_test.go` and `testdata/` directory under `internal/rules`
that `grep -rlE '"compose"|"atom"|atoms/|CompiledPower\{|BranchOutcomes|\.Resolution\b'`
finds, `schema_test.go` among them.

True when done: `testdata/valid-v2`, `invalid-v2` and the `atoms/`
directories under `testdata/valid` and `testdata/invalid` are gone or
rewritten by D20, and renamed where a name says `v2`. Every surviving
test's fixture is a procedure and its assertion is the one it had, but for
the words D14 and D18 move. `schema_test.go` holds the two schemas to the
loader as it holds them today. `go test ./internal/rules/` passes.

### Task 7: the tests of conformance (D15, D20; G8)

Files: `internal/rules/conformance/*_test.go` and `testdata/`.

True when done: each fixture ruleset is a procedure; the tests of the
smoke pass's refusals (`form_listed_property_test.go`,
`item_outcome_walk_test.go` and their `qa_` twins) hold the same faults
under the step's words; `shipped_guides_say_how_test.go` and
`shipped_attacks_read_items_test.go` read the new shape.
`go test ./internal/rules/...` passes.

### Task 8: every other fixture (G1, G2, G4)

Files: the tests under `internal/gateway`, `internal/adventure`,
`internal/mcp` and `cmd/vtt` that the Task 6 search finds, and the three
`stream.json` files G4 names.

True when done: each inline ruleset is a procedure. In each `stream.json`
the one `abilityUsed` payload is edited by hand to what D12 records,
keeping its dice, and `TestScenarioGoldenStreamsHaveNotDrifted` then
agrees with a fresh run; `state.json` does not change, and
`TestFoldGoldenCorpus` passes. `go vet ./...` and `task check:fast` pass.
`ability_record_test.go` and `qa_ability_sight_test.go` in
`internal/gateway` pair a roll with an outcome by position; each is read
against D12 before it is changed.

### Task 9: the format's version (D22)

Files: `internal/rules/load.go` (`formatVersion`, `formatVersionWant`),
`internal/rules/schema/ruleset.schema.json`, and every `ruleset.json` and
inline manifest that `grep -rlE 'format_version' internal cmd tools
scenarios rulesets client` finds.

True when done: the diff of this task is one string per manifest, plus
the two constants, the schema and the tests that state the version the
loader reads. The fixtures that exist to be refused for their version
(`testdata/invalid/bad-format-version`, `format-version-1`) keep the value
they refuse. `go test ./...` passes as it did after Task 8.

### Task 10: a reader is told (item 10; G3)

Files: both `guide.md`, `contract/vtt/v1/events.proto` (two comments),
the generated code through `task generate:contract`, `cmd/vtt/webdist`
through `task build:client` if the generated TypeScript moved it.

True when done: each guide's section on how an ability is written
describes `targeting`, the steps the ruleset uses and its procedures, with
no word of atoms, and the tests of the guides pass. The two proto comments
say what D12 says. `check:breaking` reports nothing.

### Task 11: the adjudications and the ledger (G5)

`grep -n 'internal/rules' tools/mutation-equivalents.txt` names these
entries. What happens to each:

| Entry's code | File | After |
|---|---|---|
| `if v > math.MaxInt32 {` | `conformance.go` | kept: `buildFixtureState` is not rewritten |
| `if scene == "" {` | `conformance.go` | kept: `runGolden` is not rewritten |
| `if v > m {`, `if v < m {`, both `if a%b != 0 && ...`, `if p.depth > maxExprDepth {`, `if len(text) > 1 && text[0] == 'd' {`, `if arity.min > 0 && len(args) < arity.min {` | `expr.go` | kept: Task 1 adds beside them and repeats none of the lines |
| `if len(ability.Effects) > 0 {` | `resolve.go` | deleted with the line |
| `if nv < 0 {`, `if upper := r.maxResource(actorID, name); upper > 0 && nv > upper {` | `resolve.go` | kept: `applyDelta` stays in `resolve.go`, unchanged; the count's own check is written in other words so the line still stands once |
| `if dx < 0 {`, `if dy < 0 {`, `if dx > dy {` | `resolve.go` | kept: `chebyshevDistance` stays, unchanged |
| `if p := contributionPhase(c); p > phase {`, `... p < phase {` | `compile.go` | deleted with `producePhaseForKey` and `consumePhaseForAtom` |

The comment over the `internal/rules` block states how many entries it
holds; it is rewritten to state none. A survivor in the new code is
killed by a test. One that cannot be is adjudicated by SPEC-020's rule,
mutated by hand first. `python3 tools/check-comments.py --write-ledger`
runs last, once the review is settled.

### Task 12: the register (G5)

True when done: every row whose words name an atom, a composition, a
resolution, a `vs` or a `delta_expr` is withdrawn in the register's own
form and names its successor from Task 0; every row whose evidence names a
test this work deleted or renamed names one that exists. Found by `grep -n
'atom\|compos\|resolution\|delta_expr' docs/requirements.md` and by
`check:requirements-chain`.

### Task 13: Phase 4a, Phase 4b, the commit, the gate, the report, the specifications

`task check` whole, started with `/bin/sh`, then `task e2e` (item 11). The
client's stored mutation report is out of date after Task 5; `task check`
names it and passes, and a full run is the owner's to ask for (SPEC-023).
The report lists D20's deleted tests. Then the specifications: the six the
ticket names, the new one, and SPEC-007, SPEC-016 and SPEC-025 (G6).

## Open points for the owner

1. **Handing a bound number to a procedure.** With names of its own (D5),
   a procedure cannot be given a number its caller rolled or computed: a
   parameter is spliced text, and `$name` in it is refused. So "roll once,
   then call a procedure that applies it" cannot be written, and
   `hunters-flurry` writes its two effects in place. A fifth parameter
   kind, a bound number handed in by value, would allow it. No shipped
   ability needs it. Recommendation: not now; add the kind when a ruleset
   does.

## For Phase 4a

The agent reads `go doc ./internal/rules` and the two schemas, not the
source. It is told that `go-arch-lint` and semgrep bind its tests, and is
given the tree's hash. Worth breaking: a name bound in one arm and read
after; a label set through nested branches; a procedure calling a
procedure with a parameter passed through; one procedure called twice on
a path; a result bound in one arm only; a name the caller and the
procedure both bind; a count of zero; an effect on
the caster inside an `each` over targets; a `$name` in a roll seen from a
player's log (`perceive`); a use refused at its last step after earlier
effects.

## For Phase 4b

Read against the final tree: every sentence of D12, D17 and D18; the
table of Task 11 against `tools/mutation-equivalents.txt`; each guide
against its ruleset; that no comment added says what the code used to do.
