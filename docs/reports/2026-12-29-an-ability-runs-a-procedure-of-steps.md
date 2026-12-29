# An ability runs a procedure of steps — report

Ticket: `docs/superpowers/specs/2026-12-28-an-ability-runs-a-procedure-of-steps-design.md`.
Plan: `docs/superpowers/plans/2026-12-28-an-ability-runs-a-procedure-of-steps.md`.
Branch `feat/procedures-and-steps` from main `d1cb115`. The work is two
commits. `77174ce` holds the ticket, the plan, the register rows and the
code. `d1e1518` holds one test and one comparison, which the gate's first
run asked for. `d1e1518` is the last code commit, and every code reference
below is to it.

The work is the first ticket of ADR-012's step 2: procedures and their
steps (Decision §6). It replaces the format in which an ability was a list
of atoms flattened into one fixed shape.

MapTool was read first (CLAUDE.md rule 9). Its answer to what an ability
does is a macro in a free scripting language, which the ruleset's author
writes and the client runs. That is the opposite of a closed list of forms
the engine runs, so nothing was borrowed; the ticket records that.

## Done looks like

The ticket's items, in its numbering.

1. **An ability holds a procedure.** `[x]`
   `internal/rules/qa_procedure_steps_test.go#TestQAPSAnAbilityHoldingEachOfTheNineStepsLoads`;
   the refusals,
   `internal/rules/procedure_internal_test.go#TestAnAbilityWithNoProcedureIsRefused`,
   `#TestAStepThatIsNotOneOfTheNineIsRefused`,
   `#TestAnAbilityWithComposeIsRefused`,
   `#TestAnAbilityWithNoTargetingIsRefused`,
   `#TestATargetingIsHeldToAReachAndANumberOfTargets` and
   `internal/rules/atoms_refused_test.go#TestARulesetWhoseDirectoryHoldsAtomsIsRefusedNamingThePath`.
   VTT-1317 to VTT-1321, VTT-1360.
2. **The nine steps do what §6 says.** `[x]` In
   `internal/rules/steps_internal_test.go`:
   - `roll`: `#TestARollStepBindsItsTotalToItsName`,
     `#TestEachRollStepRunIsOneEntryOfRollsInTheOrderRun`;
   - `let`: `#TestEachLetAndEachCompareRunIsOneEntryOfComparedInTheOrderRun`;
   - `compare`: `#TestCompareBindsThenOrElseByEachOfItsFiveComparisons`;
   - `bands`: `#TestBandsBindsTheLabelOfTheFirstBandItsNumberFallsIn`, and at
     load
     `internal/rules/procedure_internal_test.go#TestBandsAreAscendingAndTheLastIsUnbounded`;
   - `outcome`: `#TestEachOutcomeStepRunIsOneEntryOfOutcomesInTheOrderRun`;
   - `effect`: `#TestEachEffectLandsOnTheCasterAndOnTheTarget`;
   - `branch`: `#TestABranchRunsTheArmOfTheLabelItsNameHoldsAndNoOther`;
   - `each`: `#TestAnEachOverTargetsRunsOncePerTargetInTheUsesOrder`,
     `#TestAnEachOverACountRunsItsStepsThatManyTimes`;
   - `call`: `#TestACalledProcedureRunsWithNamesOfItsOwnAndBindsItsResult`.

   VTT-1335 to VTT-1337, VTT-1340 to VTT-1342, VTT-1361, VTT-1366,
   VTT-1367.
3. **Dice stand in `roll` alone.** `[~]` The item first listed `bands` among
   the steps that may hold no die. A band holds whole numbers only, so
   there is no expression in it for a die to stand in. The item now names
   the four positions that hold an expression outside a `roll`: `let`,
   `compare`, `effect` and the count of an `each`.
   `internal/rules/procedure_internal_test.go#TestADieOutsideARollStepIsRefused`,
   whose case "a times" is the count. A `roll` that holds no die is refused
   too, `#TestARollStepHoldingNoDieIsRefused`. VTT-1322, VTT-1323.
4. **A name is bound once on each path, and read only where it is bound.**
   `[x]`
   `internal/rules/procedure_internal_test.go#TestANameBoundTwiceOnOnePathIsRefused`,
   `#TestANameReadWhereNotEveryPathBoundItIsRefused`,
   `#TestANameEveryArmBoundAsDifferentKindsSaysSoWhenRead`,
   `#TestABranchOnANameThatHoldsNoLabelIsRefused`,
   `#TestABranchWhoseArmsAreNotExactlyItsNamesLabelsIsRefused`.
   VTT-1324 to VTT-1327.
5. **Repetition is bounded at load.** `[x]`
   `internal/rules/procedure_internal_test.go#TestAnEachOverACountWithoutALiteralCeilingOfAtLeastOneIsRefused`,
   `#TestACallToAProcedureTheRulesetDoesNotDeclareIsRefused`,
   `#TestACallThatReachesItselfIsRefused`,
   `#TestACallMustBindExactlyTheParametersItsProcedureDeclares`.
   VTT-1330 to VTT-1333.
6. **A count above its ceiling refuses the use.** `[x]`
   `internal/rules/steps_internal_test.go#TestACountOutsideZeroToItsCeilingRefusesTheUse`
   and `#TestACountsRefusalDoesNotStateTheCountItRead`. VTT-1338.
7. **A step sees what the use has done so far.** `[x]`
   `internal/rules/steps_internal_test.go#TestALaterStepReadsWhatAnEarlierOneChanged`,
   `#TestASecondLapReadsWhatTheFirstDid`. VTT-1339, VTT-1353.
8. **The record of a use.** `[~]` The item gained one sentence while the
   work ran: a `compare`'s `against` reads no bound name, and one that does
   is refused at load. The review of the record found that a
   rolled opposition, bound by a `roll` and read under `against`, would
   stand among `rolls`, which a player's log is sent, where the format
   before kept what a roll was compared with from a player. The `opposed`
   step of the dice ticket decides how such a roll is recorded and shown.
   `internal/rules/steps_internal_test.go#TestEachRollStepRunIsOneEntryOfRollsInTheOrderRun`,
   `#TestEachOutcomeStepRunIsOneEntryOfOutcomesInTheOrderRun`,
   `#TestEachLetAndEachCompareRunIsOneEntryOfComparedInTheOrderRun`;
   the refusal,
   `internal/rules/procedure_internal_test.go#TestACompareWhoseAgainstReadsABoundNameIsRefused`.
   The projection's tests under `internal/perceive` were not edited.
   VTT-1340 to VTT-1342, VTT-1344, VTT-1355 to VTT-1357, VTT-1368.
9. **The shipped rulesets say what they said.** `[~]` Both are procedures
   with no atom, and `cmd/vtt/library_test.go#TestScenarioLibraryRunsSelfContained`
   and `internal/rules/conformance/conformance_test.go#TestConformanceOverRulesetsGlob`
   pass with every expected hit, miss, resource value and condition as
   before. One thing moved that the item does not name: the three scenario
   goldens, `toy-brawl`, `door-watch` and `adventure-night`, changed in the
   `RulesetVersion` line of `state.json` and the `version` line of
   `stream.json`, because the shipped rulesets' versions moved and a log
   names the version it was played under (SPEC-026).
   `cmd/vtt/scenario_goldens_test.go#TestScenarioGoldenStreamsHaveNotDrifted`
   holds the goldens as they stand.
10. **A reader is told.** `[x]`
    `internal/gateway/ability_item_route_test.go#TestAnAbilityWhoseRangeIsItsItemsAnswersRangeFromAndNoRange`,
    `internal/gateway/metadata_test.go#TestMetadataRulesetShapeMatchesTheContract`;
    the guides,
    `internal/rules/qa_shipped_items_test.go#TestQASIGuideUseAbilityExampleIsTheToolsAndTheServers`
    and
    `internal/rules/conformance/shipped_guides_say_how_test.go#TestEachShippedGuideSaysHowASheetHoldsAnAbilityAndHowAUseNamesItsItem`.
    Each shipped guide's section on how an ability is written is headed
    "Procedures". That half was observed by reading the two guides: neither
    test above would fail if a guide said nothing of procedures. The
    answered `maxTargets` is held by
    `internal/gateway/qa_ability_item_route_test.go#TestQAIRAnAbilityReachingFromItsItemKeepsItsMaxTargets`.
11. **The gate.** `[x]` `task check` ended with exit status 0 on `d1e1518`,
    started from an empty Go build cache, and `task e2e` passed on the same
    commit. The run on `77174ce` before it was red: see "The gate's first
    run" below.

## What the rules became

| The ticket's rule | Became |
|---|---|
| An ability with no procedure, or a step that is not one of the nine, does not load | VTT-1317, VTT-1318 |
| An `atoms/` directory or an ability with `compose` does not load | VTT-1320, VTT-1319 |
| A die outside a `roll` step does not load | VTT-1322 |
| A name bound twice on one path does not load | VTT-1324 |
| A name read where not every path to it bound it does not load | VTT-1325 |
| A `branch` on a name that holds no label, or listing a label the name cannot hold, does not load | VTT-1326, VTT-1327 |
| An `each` over a count without a literal ceiling of at least one does not load | VTT-1330 |
| A `call` to an undeclared procedure, or one that reaches itself, does not load | VTT-1331, VTT-1332 |
| A `call` that leaves a parameter unbound, or binds one not declared, does not load | VTT-1333 |
| A use whose count evaluates above its ceiling, or below zero, appends nothing | VTT-1338 |
| A step reads the state as the use has left it so far | VTT-1339 |
| Each `roll` step run is one entry of `rolls`, in the order run | VTT-1340 |
| Each `outcome` step run is one entry of `outcomes`, in the order run | VTT-1341 |
| Each `let` and `compare` run is one entry of `compared` | VTT-1342 |
| A refused use appends nothing, whatever step refused it | Refused as a row of its own: VTT-162 says it of every command. `internal/rules/qa_procedure_steps_test.go#TestQAPSARefusedUseAppendsNothingWhateverStepRefusedIt` holds it for a use. |
| A `compare` whose `against` reads a bound name does not load | VTT-1356 |

Rows the plan's decisions added beside the ticket's rules, allocated with
them: VTT-1321, an ability with no `targeting`; VTT-1323, a `roll` holds a
die; VTT-1328, an `outcome` is stated from a rolled number; VTT-1329, the
target is read only inside an `each` over targets; VTT-1334, a `call` holds
`as` exactly when its procedure states a `result`; VTT-1335, a called
procedure and its caller read none of each other's names; VTT-1336, the
five comparisons; VTT-1337, how `bands` picks its label.

Rows allocated to succeed a withdrawn row: VTT-1343 to VTT-1355, VTT-1357
and VTT-1373. The table below pairs each withdrawn row with what succeeds
it, and some of those successors are rows named elsewhere in this section:
VTT-1322, VTT-1341, VTT-1342, VTT-1356 and VTT-1358.

Rows for rules the work added: VTT-1356, the `against` rule; VTT-1358, what
`rules.Rehearse` runs; VTT-1359, cost, then reach, then the steps.

Rows QA's tests earned: VTT-1360 to VTT-1368, and VTT-1369, a `result`
bound on every path, which QA did not assert and a test that already stood
holds.

Rows the reading review added: VTT-1370, what is checked of a procedure no
ability calls; VTT-1371, a label holds no placeholder; VTT-1372, a key
written twice.

The sort refused two candidates. "A value a `call` hands in `with` reads
none of the caller's names" is VTT-1335. "Two outcomes for one target are
both recorded" is VTT-1341, whose words already say each `outcome` step run
is one entry.

The rows below are withdrawn, each marked in the register with its reason
and its successor.

| Withdrawn | Succeeded by |
|---|---|
| VTT-284 | VTT-1343 |
| VTT-473 | VTT-1344 and VTT-1341 |
| VTT-613 | VTT-1345 |
| VTT-614 | VTT-1346 |
| VTT-629 | VTT-1373 |
| VTT-630 | VTT-1347 |
| VTT-1093 | VTT-1348 |
| VTT-1156 | VTT-1349 and VTT-1358 |
| VTT-1178 | VTT-1350 |
| VTT-1183 | VTT-1351 |
| VTT-1210 | VTT-1352 |
| VTT-1213 | VTT-1353 |
| VTT-1220 | VTT-1354 |
| VTT-1238 | VTT-1355 |
| VTT-1242 | VTT-1342 |
| VTT-1243 | VTT-1322 and VTT-1356 |
| VTT-1244 | VTT-1357 |

Three rows the sweep read stand as they were: VTT-1094, true as worded;
VTT-1216, whose evidence names the renamed smoke-pass test; VTT-1240, which
lost one renamed test from its evidence, as VTT-1237 did.

Two landed rows the sweep left standing are false as worded at `d1e1518`,
and drafting the specifications is what found them. VTT-616 says a
`format_version` other than "3" is refused, and the loader refuses any other
than "4". VTT-1237 says each entry of `rolls` names its target, and a roll
run outside an `each` over targets names none (VTT-1368). Both are withdrawn,
each with a successor, in the specification commit.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| The plan's D14: `absentRead` refuses any `@` reference to a number the sheet does not hold. | Limited to a reference that names its actor, `@caster.k` or `@target.k`. A bare reference keeps the words it had. The refusal's words are `reading.noNumber`'s. | Unrestricted, it changes the words `TestAThresholdRefusalNamesItsPositionNotItsExpression` in `internal/rules` requires of a threshold, which this ticket does not own. |
| The plan's D16: `Step` has one unexported method. | It has two, `run` and `reads`. `CompiledPower.Reads` is the exported face. | Conformance needs every expression of an ability with the words of its step, and a `switch` over step kinds is what D16 forbids. |
| `loadV2` stays beside `Load`. | `Load` absorbed it. The `atoms` refusal is a check of `<dir>/atoms` right after the manifest. | One format is left, so one loader. |
| Compiled goldens compared as the dump writes them. | Compared by the re-marshalled bytes of the strictly decoded golden. The dump of a `call` step gained `result`. | A branch's arms are an ordered object, which a decode into a map loses. Without `result` no golden held `CallStep.Result`. |
| The smoke pass keeps its refusal words. | Its words are `rules.Rehearse`'s, which name the step. | The smoke pass now runs every arm through `Rehearse` (D15), and an arm has no outcome to name. |
| The schema test walks one schema file. | Its walker follows a `$ref` into another file and stops at the third nesting of one `$ref`. | A step holds steps, so the schema is recursive, and `ability.schema.json` points into `procedure.schema.json`. |
| `formatVersionWant` not mentioned. | It names format "4" and says an ability is a `targeting` and a `procedure` of steps. | The refusal of another format says what this one is. |
| `big-move` of the fixture `minimal-smoke-fail` not mentioned. | It holds one effect of amount zero. | A procedure may not be empty (VTT-1317). |
| The plan's D12: a `compare` records its `against`, which may read a rolled name. | `against` reads no bound name, and one that does is refused at load (VTT-1356). | The owner's ruling of 2026-12-27 is that what a roll was compared with is not sent to a player. A rolled opposition would stand among `rolls`, which a player's log is sent. The dice ticket's `opposed` step decides it. |
| `rules.EvalScoped` not mentioned. | Removed from the package. `internal/rules/export_test.go` holds a test-only entry of the same name that runs `resolveState.evalScoped`. The conformance probe in `shipped_attacks_read_items_test.go` goes through `rules.Resolve`. | It had no caller outside tests, and a step's expression is evaluated by `evalScoped`, which refuses an absent value first. |
| A rehearsal runs every arm of every branch. | Inside an arm of a branch on a name, a further branch on the same name runs only that arm (VTT-1358). | The other arms cannot be reached there by any use, and running them refused rulesets for a fault no use can meet. |
| A key written twice is read as its last value. | Refused in a step's own fields, a branch's `arms`, a band and a call's `with` (VTT-1372). | The JSON decoder keeps the last silently, so a second arm of one label replaced the first with nothing said. |
| A `with` value could carry a caller's bound number. | No parameter passes by value. A `with` value that reads `$name` is refused. | The owner's ruling: a called procedure has names of its own and hands back one result (VTT-1335). `TestACalledProceduresStepsAndItsCallersReadNoneOfEachOthersNames` holds the refusal. |
| A count's ceiling is bounded, and a procedure is compiled once. | A ceiling is any whole number of at least one, and a procedure is compiled at each call that runs it. | Left by decision in the reading review: only a DM installs a ruleset. |
| Every procedure is checked in full. | A procedure no ability calls is checked for the shape of its steps, its placeholders, its calls being declared and its calls making no cycle only (VTT-1370). | Its expressions are spliced with a call's values before they are read, so they are checked as an ability runs them. The rows say "as its ability runs it". |
| A label is any text within the bound. | A label holding a `{placeholder}` is refused (VTT-1371). | A placeholder is spliced in expressions and keys, never in a label, so one written there stood as its own letters. |
| A count's refusal states the count. | Above the ceiling it states the ceiling, below zero it says only that, and neither states the count read (VTT-1338). | The gateway hands a refusal's text to whoever sent the use, and the count may be read from a target's sheet. |
| The shipped rulesets' versions move once. | `dnd45e-minimal` is "5" and `tavern-brawl` is "3". | What a use records changed, and a log names the version it was played under. |
| The plan's Tasks 6 to 8 by one agent. | Split across copies of the implementing agent by files that do not overlap; the whole tree was run afterwards. | The sweep of test rulesets is wide and its parts do not touch. |

### The gate's first run

`task check` on `77174ce` was red on two mutants of
`internal/rules/procedure.go` that no test killed and no adjudication held.

- In `eachText`, the recursion into a branch's arms could drop its error:
  no test held a refused string inside an arm.
  `internal/rules/procedure_internal_test.go#TestAPlaceholderInAnArmsScopePositionIsRefused`
  holds one.
- In `stepWord`, the test for two step words read `> 1` after a count of
  one had already answered, so moving its boundary changed nothing. It
  reads `>= 2`, and `#TestAStepThatIsNotOneOfTheNineIsRefused` refuses that
  comparison's boundary moved.

Nothing was added to `tools/mutation-equivalents.txt`. Neither run
reported a surviving mutant in `resolveState.apart`.

That run took the volume from 39 GiB free to 10 GiB, most of it while
`internal/rules` was mutated; the second run, on `d1e1518`, did the same
from 42 GiB. The Go build cache was emptied before and after each.

### What a use records now

1. An effect's amount is only in `ResourceChanged.delta`. An amount that
   rolls no die is no entry of `rolls` (VTT-1355).
2. A damage roll is recorded as the number rolled. Where the record held
   `0 - (X)` with a total below zero, it holds `(X)` with the total above.
   The delta is as before.
3. `hunters-flurry` rolls its damage once, before it branches, and a miss
   takes `half` of that total. The changes it makes are as before.
4. A roll's expression loses the parentheses the old binding put around a
   value. An expression handed to an `expr` parameter keeps them
   (VTT-1365).
5. What a number is compared against is never a roll: `against` holds no
   die and reads no bound name (VTT-1322, VTT-1356). A `let` may read a
   bound name, and that read is one operand with no scope and no kind.
6. A number a sheet lacks is refused by the step that reads it, after cost
   and reach (VTT-1359). The words name the ability, the step, the actor
   and the property.
7. So a defence the target's sheet lacks is found after the attack die is
   rolled. The use is still refused whole.
8. A refusal names its step by word and bound name, `roll "<as>":` and
   `compare "<as>":`, where it said `resolution roll:` and `resolution vs:`.
9. A test ability that only had a targeting holds one `let` of zero, so
   each such use records one entry of `compared`.
10. The three scenario goldens moved by the `RulesetVersion` line of
    `state.json` and the `version` line of `stream.json`, beside what
    points 1 and 4 change in `stream.json`.
11. A target may have several outcomes, and `outcome_summary` states each
    (VTT-1341, VTT-1357).
12. A `roll` or a `let` run outside an `each` over targets is recorded with
    an empty `target_id` (VTT-1368).

### Tests deleted or renamed

`internal/rules/compile_test.go`:

- `TestLoadValidV2Fixture` is `TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps`.
  Its count of the ruleset's atoms is held by nothing, because a ruleset
  holds no atoms.
- `TestLoadInvalidV2Fixtures` is deleted. Its rows moved into
  `TestLoadInvalidFixtures` in `internal/rules/load_test.go` or were
  dropped:
  - `atom-unknown-param-kind` is the row `procedure-unknown-param-kind`;
    `atom-unknown-param-placeholder` is `procedure-unknown-placeholder`;
    `reserved-branch-label-effect` is `reserved-arm-label`;
    `undeclared-resource-in-contribution` is `effect-undeclared-resource`;
    `compose-missing-bind` is `call-missing-with`.
  - `binding-kind-mismatch`, `second-placeholder-unknown`,
    `scope-position-placeholder`, `reserved-scope-word-attribute`,
    `reserved-scope-word-condition`, `usage-undeclared-resource`,
    `bare-ref-two-actor-position`, `scoped-ref-single-actor-position`,
    `attribute-defense-name-collision` and `negative-targeting-range` keep
    their names.
  - `zero-targeting-atoms` is `TestAnAbilityWithNoTargetingIsRefused`.
  - `outcome-branch-not-in-labels` is
    `TestABranchWhoseArmsAreNotExactlyItsNamesLabelsIsRefused`.
  - `dependency-cycle`: nothing for provides and consumes, which are gone.
    A ring of calls is `TestACallThatReachesItselfIsRefused`.
  - `unsatisfied-consume`, `doubly-provided-key`, `duplicate-targeting`,
    `resolution-branch-count`, `always-outcome-nonnull-key`,
    `resolution-key-not-provided`, `outcome-key-not-consumed`,
    `resolution-key-consumed-at-targeting` and `cross-phase-edge-inverted`:
    nothing, because graph keys, phases and contribution kinds no longer
    exist.
  - `negative-int-binding`: nothing, because the int kind of parameter is
    gone.
- The helpers `diffCompiledPower` and `outcomesEqual` went with it.

`internal/rules/load_test.go`: the row `hit-without-attack` of
`TestLoadInvalidFixtures` is `TestABranchOnANameThatHoldsNoLabelIsRefused`.

`internal/rules/schema_test.go`:

- `TestSchemaPropertiesCoverV2FixtureFields` is folded into
  `TestSchemaPropertiesCoverFixtureFields`.
- `TestSchemaRequiredFieldsMatchLoaderEnforcementV2` is folded into
  `TestSchemaRequiredFieldsMatchLoaderEnforcement`.
- The subtests `zero_of_three` and `two_of_three` of
  `TestSchemaOutcomeOneOfMatchesLoader` are `no_kind_of_the_three` and
  `the_fields_of_two_kinds`.

`internal/rules/use_record_test.go`:

- `TestAChangeThatRollsNoDiceRecordsARoll` is
  `TestAChangeThatRollsNoDiceRecordsNoRoll`, the opposite statement
  (VTT-1355).
- The case of `TestEachTargetOfAResolutionHasWhatItsRollWasComparedWith` in
  which the compared side rolled a die: nothing, because `against` can
  hold no die and read no rolled name.

`internal/rules/qa_use_record_test.go`:

- `TestQAURAChangeThatRollsNoDiceRecordsARollWithNoDie` is
  `TestQAURAChangeThatRollsNoDiceRecordsNoRollAndStandsInItsDelta`. An
  entry with no die and with operands is still held for `compared` by
  `TestQAURAComparedExpressionWithNoDiceIsRecordedToo`; for `rolls` by
  nothing, because no such entry can be made.
- `TestQAURComparedHoldsOneRollForEachTargetAndRollsHoldsNone` is deleted.
  That a compared entry holds no die is held by
  `TestQAURAComparedExpressionWithNoDiceIsRecordedToo` and by VTT-1322;
  that each roll step is an entry of `rolls` by VTT-1340. In its place
  stands `TestQAURALetReadingARolledNameIsComparedWithAnOperandOfNoScope`.

`internal/rules/ability_item_test.go`:

- `TestTheAtomSchemaSaysATargetingRangeParamMayBeBoundToTheItem` is
  deleted. Its two positive assertions are in
  `TestTheAbilitySchemaDescribesAnItemAsAPlaceAndAForm`; its negative one,
  that a phrase was absent from the atom schema, is held by nothing,
  because that schema is gone.
- `TestAReachBoundToTheItemIsRefusedUnlessTheFormListsItAndOnlyTheRangeReadsIt`
  is `TestAReachReadFromTheItemIsRefusedUnlessTheAbilityNamesAnItemWhoseFormListsIt`.
  Six of its subtests, each about a parameter the range was bound through,
  are held by nothing, because a range is no longer a parameter. Its shape
  is `TestATargetingIsHeldToAReachAndANumberOfTargets` in
  `internal/rules/procedure_internal_test.go`.
- `TestAnyOtherIntBindingIsReadAsBefore` is
  `TestARangeThatIsNeitherAWholeNumberNorAnItemsKeyIsRefused`.

`internal/rules/qa_ability_item_test.go`: two subtests of
`TestQAAIAReachBoundToTheItemThatDoesNotFitIsRefused`, about a parameter no
targeting reads and one another field reads: nothing, for the same reason.

`internal/rules/qa_property_format_test.go`: the probe row "resolution key"
of `TestQAPFSchemasStateTheBoundsLoadEnforces`: nothing. It asserted
nothing and only logged.

Two tests were renamed during the work, before any commit held them, so
history shows only the second name of each. In
`internal/rules/bound_name_test.go`, `TestEvalRefusesABoundName` first held
the two-actor evaluator too; that half is held by nothing, because a step's
expression reads a bound name there. In
`internal/rules/qa_procedure_steps_test.go`,
`TestQAPSALapStatingTwoOutcomesRecordsBothInTheOrderRun` first asserted at
most one outcome for a target (QA finding 1).

The names of cases inside table tests moved with the format's words, such
as "atom id" to "procedure id" and "branch label" to "label", and are not
listed one by one.

`internal/rules/conformance`:

- `TestRunValidV2Ruleset` is `TestRunValidRuleset`.
- `TestEvalContextOfHandsNoMaximumForAResourceHeldWithNone`: nothing in
  conformance, because `evalContextOf` is gone and the smoke pass reads a
  sheet through `rules.Rehearse`.
- `TestTheSmokePassLeavesABranchsOutcomeThatReadsNoItemToResolve` is
  `TestTheSmokePassFailsAnUntakenArmThatReadsNoItem`, the opposite
  statement (VTT-1349).
- `TestTheSmokePassWordsAValueAbsentBeforeTheCostFromItsFaultThen` is
  `TestTheSmokePassWordsAnAbsentValueFromItsFaultWhenTheStepReadsIt`.

No test under `internal/gateway`, `internal/adventure`, `internal/mcp` or
`cmd/vtt` was deleted or renamed.

## QA adjudications

One agent wrote `internal/rules/qa_procedure_steps_test.go` without the
source. One of its tests failed on first run, finding 1; the rest passed.

- QA finding 1: spec ambiguity — the schema said of an `outcome` "At most
  one for each target" and the code records each one run — the code is
  right — the sentence left `procedure.schema.json`, and the QA test now
  holds that a lap stating two outcomes records both in the order run.
- QA finding 2: spec ambiguity — Done 3 listed `bands` among the steps that
  may hold no die — a band holds whole numbers only — the ticket's item was
  corrected; `TestADieOutsideARollStepIsRefused` holds the count of an
  `each`.
- QA finding 3: spec ambiguity — whether the `atoms` refusal names the
  path — no defect, the refusal names the directory's path —
  `TestQAPSARulesetWithAnAtomsDirectoryIsRefused` was tightened to assert
  the path.
- QA finding 4: spec ambiguity — rules QA tested that no row held — each
  got a row or was shown to be held — VTT-1360 to VTT-1369.

The reading review found no defect it ranked highest. What became of its
findings, first round:

- A count's refusal told the count read: fixed (VTT-1338).
- Unbounded ceilings and the cost of compiling at each call: left by
  decision.
- A procedure no ability calls is not checked in full: stated, not changed
  (VTT-1370), and the rows of that reach reworded.
- A label holding a placeholder: refused (VTT-1371).
- The schema let an `each` hold no step and a `with` value be empty: bound
  in `procedure.schema.json`, held by
  `internal/rules/schema_test.go#TestSchemaHoldsALapToAStepAndAWithValueToSomeText`.
- The contract's comment on `compared`, and `HasDice`'s doc: reworded.
- The order of cost and reach, and the label bound at each place a label
  is written: tests extended, `TestANumberASheetLacksIsRefusedAfterTheCostAndTheReach`
  and `TestALabelOverTheBoundIsRefusedWhereverALabelIsWritten`.
- `rules.EvalScoped` had no caller outside tests: removed.
- A name every arm bound as different kinds: the refusal says so.
- A rehearsal ran arms no use can reach: fixed (VTT-1358).
- A key written twice: refused (VTT-1372).
- An unreachable comparison in `compiler.targeting`: removed, after
  `TestATargetingRangeWrittenNullIsRefused` showed a null range refused
  before it.
- Two test names in the old format's words: renamed.
- VTT-1345 and VTT-1346 did not name `let` or the count of an `each`: both
  named, with cases.

Second round: VTT-1373's evidence was widened so each of its two checks has
a test of its own; two cases were added to
`TestARehearsalInsideAnArmRunsOnlyThatArmOfABranchOnTheSameName`; a bare
reference in a count was added under VTT-1347; a key written twice is
refused in a band and in a `with` too; two doc comments were made true.

## What could not be established

- Whether `AbilityUsed` can hold every procedure's record without a new
  field. It did for everything built here. A roll made for no target
  carries an empty `target_id` (VTT-1368), and no reader asked for more.
- Whether a `let` belongs in `compared`. It is there (VTT-1342). It keeps a
  number read from a target's sheet from a player, and visibility per
  binding is not built.
- The word for §5's condition. ADR-012 still uses "condition" for two
  things; no word is chosen.
- How many tests wrote atoms by hand was not counted. The search for
  `atoms` and `"compose"` bounded the sweep, and at `d1e1518` what is left
  is the refusal in `internal/rules/load.go`, the tests that hold the two
  refusals, and one row of `tools/comment-ceilings.txt` named after such a
  test's file.
- The client's stored mutation report predates this ticket, since a
  shipped ruleset's manifest is one of its inputs. A full run happens when
  the owner asks (SPEC-023).
- The specifications the ticket lists still describe the format before
  where they touch it, and SPEC-024 and SPEC-028 still name `EvalScoped`
  and tests this ticket renamed or deleted. They move in the specification
  commit.

## Deliberately left out

- The seven other steps of §6: `input` in the inputs ticket, `opposed` in
  the dice ticket, `lookup` in the tables ticket, and `emit`, `delayed`,
  `commit` and `area` in step 3. A ruleset that writes one does not load
  (VTT-1318).
- New dice forms, new effects, contributions, what a condition does, and
  reactions: later tickets of step 2. The effects are the three there
  were.
- A condition on a step. A procedure decides by `branch` on a label.
- Waiting. A use is resolved in one call and written as one batch.
- The wire contract's fields. Only comments on `AbilityUsed` moved.
- The client.
- Targets beyond a reach and how many.
- Old words in test names, such as `TestAnAbilityWithNoResolutionCarriesNoOutcome`
  and the file `internal/rules/resolve_v2_test.go`. Renaming them moves
  register citations for no change in what is held.
- `tools/mutation-scope.md`'s account of `internal/rules`. It is dated and
  written in the past tense; only two fixture names in it were re-pointed.
- Four earlier reports cite tests by names this ticket renamed or deleted:
  `docs/reports/2026-11-27-a-sheets-actions-come-through-its-references.md`,
  `docs/reports/2026-12-27-an-ability-use-records-how-it-was-reached.md`,
  `docs/reports/2026-11-30-a-ruleset-declares-derived-values.md` and
  `docs/reports/2026-11-05-a-ruleset-names-its-properties.md`. A report is
  not rewritten.
