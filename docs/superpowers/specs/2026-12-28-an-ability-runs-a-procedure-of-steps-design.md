# An ability runs a procedure of steps

ADR-012's step 2, the first of its tickets: procedures and their steps
(Decision §6). The owner ruled its scope on 2026-12-28.

## The problem

An ability is a list of atoms (`compose` in an `abilities/*.json`), and
`compileCompositions` in `internal/rules/compile.go` flattens every such list
into one fixed shape, `CompiledPower` in `internal/rules/format.go`: a
targeting, at most one resolution, and the effects of each of its two
branches. `Resolve` in `internal/rules/resolve.go` runs that one shape: for
each target it evaluates the resolution's roll and its `vs`, takes the first
branch when the roll is at least the `vs` and the second otherwise, and
applies that branch's effects.

So a ruleset can say only what the shape holds. An ability cannot roll twice,
cannot compare in another direction than "at least", cannot name more than
two results, cannot sort a number into bands, cannot repeat a part a stated
number of times, and cannot do one thing to its targets and another to its
user in an order it chooses. A die may stand in any expression, an effect's
amount among them (`delta_expr` in `rulesets/dnd45e-minimal/atoms/`), so a
roll is not a step anything can name or read afterwards.

ADR-012 replaces format v2 outright (its Consequences) and makes an action's
body a procedure: parameters and steps from a closed list (§6), with dice in
the roll step alone (§5).

**MapTool first (CLAUDE.md rule 9).** MapTool's answer to "what does an
ability do" is a macro in a free scripting language, which a ruleset author
writes and the client runs. That is the opposite of a closed list of forms
the engine runs (blueprint principle 24), and nothing of it is borrowed here.
ADR-012 records what was taken from its rule framework, under "RPTool, per
CLAUDE.md rule 9"; none of it concerns the steps of a procedure.

## What this is NOT for

- The seven other steps of §6. Each has a home: `input` in the inputs
  ticket, `opposed` in the dice ticket, `lookup` in the tables ticket, and
  `emit`, `delayed`, `commit` and `area` in step 3. A ruleset that writes one
  of them does not load.
- New dice forms (§7), new effects (§9), contributions (§10), what a
  condition does (§11), reactions (§12). Each is a later ticket of step 2.
  The effects stay the three there are: change a resource, apply a
  condition, remove a condition.
- A condition on a step (§6: "every step may have a condition"). §5's closed
  list of conditions is not built, and this ticket builds none of it. A
  procedure decides by `branch` on a label.
- Waiting. A use is still resolved in one call and written as one batch.
- The wire contract. `AbilityUsed` keeps its fields.
- The client.
- Targets beyond what an ability says today: a reach and how many.

## Done looks like

1. **An ability holds a procedure.** An `abilities/*.json` states its
   targets (a reach, which may be its item's, and how many) and a
   `procedure`, a list of steps. A new test loads a ruleset whose ability
   holds each of the nine steps, and one that refuses an ability with
   `compose`, an `atoms/` directory, and a step outside the nine, each
   naming the file and the field.
2. **The nine steps do what §6 says.** New tests, one per step, each failing
   on today's tree because the format does not exist:
   - `roll` rolls dice, binds its total to a name, and is recorded as one
     roll of the use;
   - `let` binds a number that holds no die;
   - `compare` binds one of two labels the step names, by a comparison the
     step names: at least, more than, at most, less than, or equal;
   - `bands` binds the label of the first band a number falls in, the bands
     ascending and the last unbounded;
   - `outcome` states a target's result: a label and the number it came
     from;
   - `effect` changes a resource of, applies a condition to, or removes one
     from, the target or the user;
   - `branch` runs the steps listed under the label a name holds;
   - `each` runs its steps once per target, or a stated number of times;
   - `call` runs a procedure of the ruleset's `procedures/`, with its
     parameters bound.
3. **Dice stand in `roll` alone.** A test loads a ruleset whose `let`,
   `compare`, `effect` or count of an `each` holds a die, and is refused.
4. **A name is bound once on each path, and read only where it is bound.**
   Tests refuse at load: a name bound twice on one path; a name read that no
   earlier step on the path bound; a name read after a `branch` that not
   every branch bound; a `branch` on a name that is not a label; a `branch`
   listing a label its name cannot hold.
5. **Repetition is bounded at load.** Tests refuse: an `each` over a count
   with no ceiling written as a literal number; a count ceiling below one;
   a `call` to a procedure that is not declared; a `call` that reaches
   itself, directly or through others; a `call` that leaves a parameter
   unbound or binds one the procedure does not declare.
6. **A count above its ceiling refuses the use.** A test uses an ability
   whose count evaluates above its ceiling, and one whose count evaluates
   below zero, and sees each use refused and nothing appended.
7. **A step sees what the use has done so far.** A test uses an ability
   that changes a resource and then reads it in a later step, and sees the
   changed value, and one whose second lap of an `each` reads what the first
   did.
8. **The record of a use.** `AbilityUsed` holds, in the order the steps ran:
   one entry of `rolls` per `roll` step run, with its dice and operands as
   today; one entry of `outcomes` per `outcome` step run; one entry of
   `compared` per `let` and per `compare` run, so that what a roll was
   measured against is held from a player as today (SPEC-016). A
   `compare`'s `against` reads no bound name, so no roll of the use is what
   a comparison was measured against; a test refuses one that does at load.
   Tests hold each. The projection's own tests pass unchanged.
9. **The shipped rulesets say what they said.** Both are rewritten as
   procedures, with no atom. The scenario library
   (`TestScenarioLibraryRunsSelfContained` in `cmd/vtt/library_test.go`)
   passes with every expected hit, miss, resource value and condition
   unchanged, and each ruleset's goldens under `goldens/` hold the same
   results, hit points, conditions and dice as before. What differs is the
   record item 8 changes: a roll's expression, a damage roll recorded as
   the number rolled where it was recorded as the change it made, an amount
   with no die no longer among the rolls, and the compiled dumps.
10. **A reader is told.** The ruleset route still answers each ability's
    `range` or `rangeFrom` and `maxTargets` (`handleRuleset`,
    `internal/gateway/metadata.go`), and each guide's text on how an ability
    is written describes procedures.
11. **The gate.** `task check` is green, and `task e2e` passes.

## Rules this puts on the system

- A ruleset whose ability holds no procedure, or a step that is not one of
  the nine, does not load.
- A ruleset with an `atoms/` directory or an ability with `compose` does not
  load.
- A die outside a `roll` step does not load.
- A name bound twice on one path does not load.
- A name read where not every path to it bound it does not load.
- A `branch` on a name that holds no label, or listing a label the name
  cannot hold, does not load.
- An `each` over a count without a literal ceiling of at least one does not
  load.
- A `call` to an undeclared procedure, or one that reaches itself, does not
  load.
- A `call` that leaves a parameter unbound, or binds one the procedure does
  not declare, does not load.
- A use whose count evaluates above its ceiling, or below zero, appends
  nothing.
- A step reads the state as the use has left it so far.
- Each `roll` step run is one entry of the use's `rolls`, in the order run.
- Each `outcome` step run is one entry of the use's `outcomes`, in the order
  run.
- Each `let` and `compare` run is one entry of the use's `compared`.
- A refused use appends nothing, whatever step refused it.
- A `compare` whose `against` reads a bound name does not load.

## What it touches

In this order:

1. `internal/rules/format.go`, `load.go`, `compile.go`, `expr.go`,
   `resolve.go`: the format, its loading and checking, and the run.
   `internal/rules/schema/ability.schema.json`, a new
   `procedure.schema.json`, and `atom.schema.json` removed, with
   `schema.go` and `schema_test.go`.
2. `internal/rules/conformance/conformance.go` and its `testdata/`: the
   dump of a compiled ability.
3. `rulesets/dnd45e-minimal/` and `rulesets/tavern-brawl/`: `abilities/`,
   `atoms/` removed, `procedures/` new, `goldens/`, `guide.md`,
   `ruleset.json` (the version).
4. `internal/gateway/metadata.go`, if what it reads of a compiled ability
   moves.
5. Every test that writes a ruleset with atoms: under `internal/rules`,
   `internal/rules/conformance`, `internal/gateway`, `internal/adventure`,
   `internal/mcp` and `cmd/vtt`, and every Go test that builds a
   `CompiledPower` by hand or reads its `Resolution`, `BranchOutcomes` or
   `Effects`.
6. `scenarios/goldens/`, where a stream records a roll's expression.
7. `contract/vtt/v1/events.proto`: the comments on `outcomes` and
   `compared`, whose fields do not change, and the generated code.
8. `docs/requirements.md`, `tools/mutation-equivalents.txt` and
   `tools/comment-ceilings.txt`. The client's stored mutation report goes
   out of date, since a shipped ruleset's manifest is one of its inputs.

This crosses more than two components and far more than ten files. It is
kept as one ticket because the old format is removed in the same change that
adds the new one (the owner, 2026-11-28: no compatibility layer), and a tree
holding half of each does not load its own rulesets.

## Specifications this moves

- `docs/specifications/024-a-ruleset-declares-its-properties.md`
- `docs/specifications/028-a-sheet-refers-to-the-catalogue.md`
- `docs/specifications/012-the-read-surface.md`
- `docs/specifications/031-an-ability-says-which-teams-it-may-be-aimed-at.md`
- `docs/specifications/027-a-rulesets-catalogue-holds-entries-of-its-forms.md`
- `docs/specifications/029-a-ruleset-declares-derived-values-computed-when-read.md`
- `docs/specifications/007-the-wire-contract.md`
- `docs/specifications/016-the-projection.md`
- `docs/specifications/025-a-sheets-values-fit-its-ruleset.md`
- `docs/specifications/018-the-fold-bounds-free-text-in-bytes.md`
- New: how an ability's procedure is written, checked at load and run.

## What could not be established

- Whether `AbilityUsed` can hold every procedure's record without a new
  field. It can for the shipped abilities. A roll made for the user and no
  target has no target to name, and `Roll.target_id` is then empty; whether
  a reader needs more is for the plan to show, and a new field would be an
  addition (CLAUDE.md rule 3).
- Whether a `let` belongs in `compared`. It keeps a number read from a
  target's sheet from a player, which is today's rule for a `vs`; §16's
  visibility per binding would let a ruleset say otherwise, and is not
  built.
- ADR-012 uses "condition" for two things: §5's test that is true or false,
  and §11's state a creature is in. The format already holds the second.
  When §5's list is built it needs another word (the owner, 2026-11-30: no
  homonyms). No word is chosen here.
- How many tests write atoms by hand was not counted file by file; the
  search for `atoms` and `"compose"` under `internal`, `cmd` and `tools`
  bounds them.
