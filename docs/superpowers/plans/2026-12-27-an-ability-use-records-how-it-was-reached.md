# Plan: an ability use records how each total was reached

- **Ticket:**
  `docs/superpowers/specs/2026-12-27-an-ability-use-records-how-it-was-reached-design.md`.
- **Base:** `f512b27`. **Branch:** `feat/testimony-with-sources`, in the
  worktree `vtt-platform-visibility`.
- **Verdict:** the ticket went back. An agent that did not write it checked
  it with the dev-cycle `verify-ticket` skill; its findings are under "The
  verdict". This plan was written against the ticket as it would read once
  F1 to F7 were corrected, and they since have been. The owner signed the
  ticket and this plan on 2026-12-27, answering D1's name (`Operand`), D8's
  line and D14 (a change that rolls no dice is recorded).
- **Not run:** `task check`, `task e2e`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker, `buf lint`.

## The verdict

| Finding | What the ticket needs |
|---|---|
| F1. Item 5 says the tests VTT-473 names stay green untouched. Two of them assert the compared total in the summary: `TestQAASTheOutcomeSummaryStillCarriesTheComparedValue` and `TestQAASAPlayersTargetInSightAndInRangeIsResolved` (the second is VTT-488's too). Item 6 turns both red | Name the two tests, say what each becomes, and say which rows are edited |
| F2. `Resolve` appends the vs to `rolls` when the vs rolled dice (`TestResolveV2VsExpressionWithDiceRecordsInOrder`). The ticket does not say what becomes of that roll. Left there, a player is sent the compared total's dice and total, against items 9 and 10 | A rule: the compared record is in no entry of `rolls` |
| F3. "Of each it keeps an `AbilityUsed.Roll`" is false: a vs and a change that roll no dice keep none (`applyOutcomes`, `if len(dice) > 0`). The ticket never says whether a change that rolls no dice, or a threshold's `when`, records what it read | Correct the sentence, and list both under "Not in this ticket" or add an item |
| F4. "Specifications this moves" omits SPEC-028, which says `AbilityUsed` names no reference and states which rolls are recorded | Add it |
| F5. "What it touches" omits the shipped rulesets' goldens under `rulesets/`, the tests whose observation of a compared total is the summary line, `tools/toolgen/main_test.go`, `internal/gateway/qa_ability_sight_test.go` and the rebuilt `cmd/vtt/webdist`. `contract/README.md` does not describe `AbilityUsed` | List them; drop the README |
| F6. Item 3 compares with what `Ruleset.Derived` answers "at that point of the use". `Derived` reads the state and knows no point of a use | Say against which state the parts are compared |
| F7. Item 13 puts the breakdown "in the ability's line", and "What it touches" names `describe`. VTT-1232's tests call `describe` with a DM's namer and compare the whole line, so item 14 holds only if `describe` does not change | Say the Events panel adds the breakdown after `describe`'s line |

Checked and standing: every path and symbol resolves except as F5 says; the
problem statements are true of the tree except as F3 says (by reading
`Resolve`, `applyOutcomes`, `readingOf`, `EvalScoped`, `forwardable` and
`abilityLine`); the fields the new tests read do not exist; the MapTool
section's claims about `Result`, `GMTT` and `SELFTT` hold in its source;
no recorded decision is overturned beyond the two the ticket names.

## Constraints that bind every task

- CLAUDE.md rule 3: `AbilityUsed`, `Roll` and `Outcome` keep every field,
  name and number. `task generate:contract`, and the output committed.
- Rule 4: `engine.Apply` gains no state from the new fields.
- Rule 5: no game-system word in the contract or in platform Go. The words
  used are the expression grammar's own (SPEC-024).
- Rule 8 and rule 10 for every comment and citation written.
- No homonyms (the owner, 2026-11-30): "contribution", "reading", "lookup"
  and "input" are taken (ADR-012 §10, `resolve.go`, §6, §8).
- No compatibility layer and no test of an older log (the owner,
  2026-11-28).
- `Outcome` is untouched:
  `TestQAASAnOutcomeCarriesTheTargetTheBranchAndTheTotalAndNothingElse`
  reads its descriptor.
- A deleted or rewritten test keeps what it held: an assertion that read a
  compared total from the summary is re-pointed, never dropped.
- A test added under `client/test/` reads only hashed paths
  (`ts_mutation_inputs_test`); `check-new-prose` before each commit.
- Stryker's full run only on the owner's word. This plan schedules none.
- Tests cite the ids the ticket's "Rules" section lists, VTT-1237 to
  VTT-1251; where a task below says "rule 11" it is VTT-1243.

## Decisions

- **D1. The wire shape.** On `AbilityUsed.Roll`: `repeated int32 sides = 4`,
  `string target_id = 5`, `repeated Operand operands = 6`. On `AbilityUsed`:
  `repeated Roll compared = 7`, `string reference_id = 8`,
  `string entry_id = 9`. New, nested in `AbilityUsed`:

  ```proto
  message Operand {
    enum Scope {
      SCOPE_UNSPECIFIED = 0;
      SCOPE_CASTER = 1;
      SCOPE_TARGET = 2;
      SCOPE_ITEM = 3;
    }
    enum Kind {
      KIND_UNSPECIFIED = 0;
      KIND_NUMBER = 1;
      KIND_CURRENT = 2;
      KIND_MAXIMUM = 3;
    }
    message Part {
      string name = 1;
      int32 value = 2;
    }
    Scope scope = 1;
    Kind kind = 2;
    string key = 3;
    int32 value = 4;
    repeated Part parts = 5;
  }
  ```

  Forced by rule 3 (new numbers only) and by the ticket's "structured,
  because the agent and the projection both have to read it". `Scope` is
  `rules.Scope` and its three words are the grammar's, already on the wire
  inside `Roll.expression`; `Kind` is the three sigils `@`, `#`, `^`; `Part`
  is `rules.PartValue`. No actor id is repeated on an operand: the caster is
  `AbilityUsed.actor_id` and the target is the roll's `target_id`.
  THE NAME `Operand` IS A PREFERENCE, the one thing here the owner should
  look at before sign-off, since rule 3 makes it permanent. It is the
  ordinary sense SPEC-024 already uses the word in. Weighed and refused:
  `Ref` (beside `reference_id` it reads as a sheet's reference), `Source`
  (a contribution's attribute in §10), `Term` (a grammar production).
- **D2. Die sizes ride beside `results`.** `sides[i]` is the size of the
  die whose value is `results[i]`; as recorded the two are the same length.
  Forced by rule 3 (`results` stays) and by "a single source" (the owner,
  2026-09-23): a `Die` message with size and value would give a die's value
  two homes. `recordingRoller.Roll` is already handed `sides`.
- **D3. The evaluator reports through its resolver.** `EvalScoped`'s closure
  becomes `scopedResolver(caster, target, item) refResolver`, and the nil
  check with the call to `evalTree` becomes `evalRefs(e, resolve, roller)`.
  `EvalScoped` is those two. `resolveState.evalScoped` wraps the same resolver
  in one that notes each ref it answered and the value, as `recordingRoller`
  wraps the `Roller`. Forced by "no second evaluation path": `evalTree` and
  the one resolver stay the only code that reads a value. `evalTree` walks
  in the order `ScopedRefs` does and skips nothing, so the notes are in the
  expression's order, once per place.
- **D4. Parts come from the reading that fed the evaluation.** For an `@`
  operand of the caster or the target, `evalScoped` attaches
  `reading.derived[key].Parts` when the reading holds that key. Forced by
  item 3: the parts recorded are the ones `readingOf` computed for that
  evaluation, not a second `derive`.
- **D5. The compared record is `compared`, and nowhere else.** One `Roll`
  per target of an ability with a resolution, in target order, each with
  its `target_id`; it reuses `Roll` because item 4 asks for "the same
  record a roll has". A vs that rolled dice is no longer appended to
  `rolls` (F2). Forced by VTT-473 (`Outcome` cannot hold it) and by item 9:
  one field the projection clears whole.
- **D6. The item is `reference_id` and `entry_id`,** the names
  `UseAbility` and `Reference` already give them, set only when the ability
  draws an item.
- **D7. The projection cuts in `Event`, on `forwardable`'s clone, with the
  look's `party`.** A function beside the whisper's cut clears `compared`;
  clears `reference_id` and `entry_id` unless `party` holds the user; and
  keeps an operand only when its scope is the caster's or the item's and
  `party` holds the user, or the target's and `party` holds the roll's
  `target_id`. An operand of any other scope is dropped. A roll that lost
  an operand loses its `sides` (VTT-1251), since a size can be the value
  cut, and when it rolled no dice it is dropped whole (VTT-1250), since its
  total alone would state the value; before this ticket a resource change
  that rolled no dice recorded no roll. Forced by the
  whisper's precedent (`forwardable` reads no state; `Event` holds `now`)
  and by one predicate for "party member": `classify`'s sheet arm reads
  `now.party` already.
- **D8. The summary line reads `<ability> on <target>: <branch>, rolled
  <total>`,** joined by `; ` as today; an ability with no resolution reads
  as today. The roll's total stays because `outcomes` already sends it to
  everyone, and the words are the Story line's (SPEC-022). A preference
  within the owner's ruling 2.
- **D9. `engine.Apply` bounds none of the new fields.** SPEC-018 bounds
  text a commander chose. A key and an entry id are bounded by
  `internal/rules/load.go`; `reference_id` names a reference the sheet
  holds or `ItemFault` refuses the use; a part's name is unbounded by any
  loader, as a display name and an expression are today. Each gets a row in
  SPEC-018's "what holds it" table. The series of bounds is closed (the
  owner, 2026-10-09).
- **D10. A conformance golden compares `compared`, and no other new
  field.** `goldenEvent` gains `compared`, a list of `target_id` and
  `total`, compared whole and always. Forced by rule 2: the summary is the
  one place a golden pins a compared total today (`armor-carried-hit`,
  `armor-worn-miss`), and dropping it without a successor weakens the gate.
  Targets, sizes, operands and the item are pinned by `internal/rules`'
  tests, as `outcomes` is today.
- **D11. `maskDice` masks `value` only inside an `operands` element,** its
  `parts` included. `results` and `total` already cover `compared`. `sides`
  is not masked. Forced by rule 2: `value` is a key of other payloads, and
  masking it everywhere would stop checking them.
- **D12. The Events panel appends; `describe` does not change** (F7). A
  new exported function answers the breakdown of a use, empty for a use
  that carries none, and `renderTicker` writes it after `describe`'s line:
  ` | through <entry>` for an item, as `Namer.entry` names it; then per
  roll ` | <target>: <expression> = <total> [<dice>; <operands>]`; then per
  compared record the same, opened by ` | vs <target>:`. A die is
  `d<sides> <value>`. An operand is the ref as the expression writes it and
  its value, `@caster.str 4`, with a derived value's parts after it,
  `(base 13, worn 2)`. Empty brackets are not written. Forced by item 14.
- **D13. An operand's or a part's value outside the 32-bit range refuses
  the use,** through `int32Checked`, as a total does today.
- **D14. Every resource change an outcome makes records a roll, dice or
  none** (F3; the owner, 2026-12-27). `applyOutcomes` drops its `len(dice) > 0`
  condition. A roll with no die has empty `results` and `sides`. A
  threshold's `when` records nothing; the ticket puts it outside. Forced by
  principle 29: a change whose amount came from a sheet is an outcome whose
  record has to say so. Conformance goldens state `rolls` whole, so each
  golden whose ability makes a diceless change gains that roll in Task 3.

## Tasks

Each task: failing tests first, the code, one deliberate break per new
check, blind QA, one reviewer, the review record, the commit. A break is
undone by its inverse edit.

### Task 0: the ticket corrected, sign-off, the sort, the ids

The writer corrects F1 to F7; the ticket is verified again against those
alone. The owner signs the ticket and this plan. The rules are sorted, the
ids allocated by `requirement-id`, and the placeholders replaced. Before
any id: a search of `docs/requirements.md` for a row the work makes false.
Found so far: none is false as worded; VTT-473 and VTT-488 each lose or
change a test (F1), re-pointed in Task 4's commit.

### Task 1: the contract (D1, D2, D5, D6)

`contract/vtt/v1/events.proto`; `task generate:contract`;
`contract/testdata/ability_used_with_operands_envelope.json`;
`contract/roundtrip_test.go`; `contract/events.test.ts`;
`tools/toolgen/main_test.go`
(`TestSchemaForProducesArrayItemsForRepeatedMessageField` states `Roll`'s
schema whole); then `task build:client`, since the generated TypeScript is
in the bundle.

First, red: a round-trip test over the new testdata file, in Go and in
TypeScript, refused as unknown fields until the proto holds them.
True when done: the file round-trips with every new field read back;
`check:breaking`'s report names nothing.
Breaks: drop `sides` from the testdata; swap two enum values in it.

### Task 2: a player's copy is cut (items 9 to 12; D7)

`internal/perceive/projection.go` and a new test file beside
`qa_testimony_eyes_test.go`, on events built by hand. Before Task 3, so
that no commit sends a creature's sheet to a player.

First, red: a party member's use on a creature and a creature's use on a
party member, each projected to a player and to a spectator, read for
`compared`, each operand by scope, `reference_id` and `entry_id`; and after
each projection the event handed in is `proto.Equal` to a clone taken
before.
True when done: items 9 to 12 as the ticket states them; a roll's
`expression`, `results`, `target_id` and `total` are in every copy that
holds the roll, and its `sides` in every copy it lost no operand in.
Breaks: do not clear `compared`; keep a target's operand whoever the
target is; keep an item's operand whoever the user is; read `sighted` in
place of `party`; cut the event in place of the clone; keep an operand of
no scope; keep the sizes of a roll that lost an operand; keep a roll with
no die that lost one; drop a roll with dice that lost one.

### Task 3: what each roll was for and made of (items 1 to 3, 7; D2 to D4, D6, D13)

`internal/rules/expr.go` (`scopedResolver`, `evalRefs`, `EvalScoped`),
`internal/rules/resolve.go` (`recordingRoller`, `evalRecordingScoped`,
`evalScoped`, `applyOutcomes`, `Resolve`), new tests in `internal/rules`.

First, red: item 1's two sizes against two targets; item 2's five refs,
compared with `Expr.ScopedRefs` for order and count, and a roll that reads
nothing; item 3's derived read, its parts equal to `Ruleset.Derived` on the
state as the use found it, and again with a cost that moves a part,
against a state built with the resource as the cost left it; a part beyond
the 32-bit range refused; item 7 with an item and with none.
True when done: those; every existing `EvalScoped` test green untouched.
Breaks: record `sides` once per call in place of once per die; note a ref
before it resolves; drop the item's scope; attach parts to a `#` operand;
take parts from the opening reading; name the command's reference without
the entry.
If the scenario capture differs, `stream.json` is re-recorded here by the
corpus README's procedure; `state.json` does not move.

### Task 4: the compared record and the line (items 4 to 6; D5, D8, D10, D11)

`internal/rules/resolve.go`; `internal/rules/conformance/conformance.go`
and its header; every golden under `internal/rules/conformance/testdata/`
and `rulesets/` that holds a resolution; `cmd/vtt/scenario_goldens_test.go`
(`maskDice`), `scenarios/goldens/README.md` and the re-recorded streams.

Re-pointed in the same commit, each keeping what it held: the tests of
`internal/rules` and `internal/rules/conformance` whose expected summary
holds a compared total, of which those in `derived_in_use_test.go`,
`use_through_item_test.go`, `qa_ability_item_test.go` and
`qa_derived_run_test.go` read that total AS THEIR OBSERVATION and now read
`compared`; `TestResolveV2VsExpressionWithDiceRecordsInOrder`, whose vs
roll moves to `compared`; `TestQAASTheOutcomeSummaryStillCarriesTheComparedValue`,
which becomes rule 6's test; and
`TestQAASAPlayersTargetInSightAndInRangeIsResolved`, which now holds that a
player's summary equals the world log's and that neither names the total.

First, red: item 4's two targets with differing compared values, with and
without dice in the vs, and an ability with no resolution; rule 11, that no
entry of `rolls` carries the vs's expression's record; item 6's branch each
way, on a fixture whose compared total's digits appear in no name and no
roll total; a golden whose `compared` total is wrong fails conformance.
True when done: those; VTT-473's other tests green untouched (item 5).
Breaks: record `compared` only when the vs rolled; append the vs to
`rolls` as well; write the first target's record for every target; put
the compared total back in the line; make conformance skip `compared`;
mask `value` everywhere and watch a non-dice field stop failing the drift
test.

### Task 5: the DM, the agent and the logs (item 8; item 9's last sentence)

New tests in `internal/gateway`, which reads a character's log through a
player's catch-up; no production code expected.

First: a use as the DM, read back as the DM, as the agent and from the
world log, with items 1 to 4 and 7 present in each; the same use as a
player's seat receives it and as that character's log holds it, with
Task 2's cuts. These are green on arrival if Tasks 2 to 4 are right, so
each is shown red by a break.
Breaks: take the cut out of `Event`; clear `compared` in `Resolve`.

### Task 6: the Events panel shows the breakdown (items 13, 14; D12)

`client/src/view/spectator.ts` (`renderTicker` and the new function), a
new file under `client/test/`, then `task build:client`.

First, red: a DM's and an agent's window drawing a use with two sizes, an
operand of each scope, a derived operand with parts, an item and a
compared record, read from the ticker's line for each; a use with no new
field draws `describe`'s line alone.
True when done: those; VTT-1232's and VTT-445's tests green untouched.
`client/test/qa-window-number.test.ts` draws a use with `rolls` in a
ticker and searches the window for sequence numbers: read it before the
code, since the breakdown prints dice there.
Breaks: omit the sizes; omit the parts; omit the compared record; name the
entry by its id; write the breakdown from `describe`.

### Task 7: the gate (item 15)

`task check` whole, started detached under `/bin/sh`, with the machine's
load read first; `task e2e`. `check:breaking`'s output is read, since it
reports and exits zero before release. The Go mutation adjudications that
sit on `Resolve`, `EvalScoped` and `forwardable` are re-read and re-pointed
last.

### Task 8: the report, then the specifications

One report under `docs/reports/`, against the ticket's items, with the QA
adjudications under their own heading. Then, each with its own reading
review and commit: SPEC-007 (the fields, and "stays whole"), SPEC-016
(`Event`'s cut, and VTT-488's sentence), SPEC-018 (D9's rows), SPEC-022
(the Events panel's line), SPEC-024 (the scopes on the wire), SPEC-028
(which rolls are recorded, and that the event names the item), SPEC-029
(a derived value's parts reach the record).

## Gaps that travel

- A threshold's `when` records nothing of what it read (the ticket's
  "Not in this ticket").
- A player sent a creature's roll that rolled dice can still subtract its
  dice from its total. The ticket names this and leaves it.
- The number of dice a creature's roll rolled is still sent, as before, and
  states a count the expression read from the creature or its item.
- A resolution's roll with no die that read a creature's value is dropped
  from a player's copy, and its total still travels in `outcomes` and the
  summary line.
- A ruleset kept outside the repository fails conformance after Task 4
  until its goldens gain `compared` and lose the old line.

## For Phase 4a

The QA agent gets the ticket's "Done looks like" and "Rules", the proto's
`AbilityUsed` as written, `go doc` of `internal/rules`, `internal/perceive`
and `contract/gen/go/vtt/v1`'s `AbilityUsed`, the signatures exported by
`client/src/view/spectator.ts`, and the names of `go-arch-lint` and
`semgrep` as gates its tests must pass. No diff, no source, no existing
test.

## For Phase 4b

The reviewer verifies by command: that `evalTree` has no caller that reads
a value by another resolver (a search for `evalTree(`); that no code but
`Event`'s cut writes to a forwarded `AbilityUsed` (a search for
`.Compared`, `.Operands`, `.Sides` and `.Rolls` under `internal/`); that
the summary's format string holds one number; that `describe`'s `abilityUsed` arm is as it was
(`git diff` of `abilityLine`); and each sentence of D7 against the cut.
