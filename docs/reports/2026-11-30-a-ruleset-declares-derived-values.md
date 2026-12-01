# A ruleset declares values computed from a sheet, and the sheet shows their parts — report

Ticket: `docs/superpowers/specs/2026-11-30-a-ruleset-declares-derived-values-design.md`.
Plan: `docs/superpowers/plans/2026-11-30-a-ruleset-declares-derived-values.md`.
Branch `derived-properties` from main `06e5eca`. Commits: `5045605` (Task 0:
the ticket, the plan, the register), `db2595a` (Task 1: a derived property
and its parts load), `f7cc81e` (Task 2: the grammar's maximum and sum),
`f4a6f90` (Task 3: the ring and the kept order), `0d403f1` (Task 4: the value
for one holder), `589587f` (Task 5: an ability and a threshold read one),
`ace64fb` (Tasks 6 and 7: a sheet cannot hold one, and the conformance run
reads one), `975a4e6` (Task 8: the read surface), `109a7e7` (Task 9: the
panel), `a6b0510` (Task 10: the shipped ruleset), `c52eab7` (Task 11's
comment ledger and two open-debt entries), `e87e627` (a test helper renamed
for `check:no-pack`), `b4baa35` (a test answering the mutation gate) and
`75bee5c` (a comment removed from that test).

The last code commit is `75bee5c`. The three commits after `c52eab7` change
test files alone, `internal/rules/conformance/qa_derived_run_test.go` and
`internal/rules/conformance/derived_value_test.go`, so the product code at
`75bee5c` is the code `a6b0510` left, and the gate's green run is on
`75bee5c`. Every code reference below is to `75bee5c`.

This is ADR-012's "Build order", step 1 item 6. One specification is new,
the record the ticket names under "Specifications this moves"; it and the
moved ones are written from this report, in the plan's Task 12 (under "What
was deliberately left out").

The writer of this report ran neither `task check` nor `task e2e`. What is
said of them under item 14 is the controller's account of its own runs,
taken from its working notes, which are not in the repository.

## Done looks like

The marks: `[x]` met, `[~]` met otherwise than the ticket words it.

1. [x] **A ruleset declares a derived property.** `PropertyDerived`, `Part`
   and `Property.Parts` are in `internal/rules/format.go`; `loadProperty` and
   `loadParts` (`internal/rules/load.go`) read them.
   - Kept in the order written, each part its name, its parsed expression
     and its source text:
     `internal/rules/derived_property_test.go#TestADerivedPropertyKeepsItsPartsInTheOrderWritten`
     (VTT-1166).
   - Independently: `internal/rules/qa_derived_property_test.go`.
   - On `06e5eca` the plan's probe P1 measured the two refusals the item
     names: `json: unknown field` for the parts, and `unknown type "derived"
     (want "number" or "resource")` for the type written without them.
2. [x] **Load refuses a malformed one.** Each refusal is a row of
   `TestADerivedPropertyIsRefusedForEachFaultOfItsParts`, unless named
   otherwise.
   - No part, an empty name, a repeated name: VTT-1168.
   - Dice or a scoped reference: VTT-1169. An expression absent or that does
     not parse: VTT-1208, a row Phase 4a found missing.
   - A key no property declares, or of the wrong type for its sigil:
     VTT-1199. A number a form lists: VTT-1170.
   - Parts on a number or a resource (VTT-1167), and `default_max_expr` or
     `thresholds` on a derived property (VTT-1198):
     `TestOnlyADerivedPropertyCarriesParts`.
   - A form listing a derived property:
     `TestAFormListingADerivedPropertyIsRefused`, citing VTT-995, which
     already refuses a form listing a property that is not a number.
   - The unknown-type refusal now names three types:
     `TestAnUnknownPropertyTypeIsRefusedNamingTheTypesWanted` (VTT-1207,
     succeeding VTT-611).
3. [~] **Load refuses a cycle.** What is refused is not a ring but the whole
   group of derived properties that read each other, directly or through
   others, a property reading itself being a group of one (D4 as it now
   reads). `checkDerived` (`internal/rules/load.go`) refuses on the field
   `properties`, for the group's lowest key, naming every key of the group
   in byte order; of several groups the one holding the lowest key is
   refused.
   - `internal/rules/derived_ring_test.go#TestDerivedPropertiesInARingAreRefusedNamingEachKey`
     (VTT-1171) and `TestARingsRefusalIsTheSameHoweverTheFileOrdersIt`
     (VTT-1172).
   - Why it moved: for keys that sit in more than one ring, the first ring a
     walk closed depended on the file's order and left members unnamed, so
     both rows were false as first built. The two counterexamples are under
     "Decisions that changed after sign-off".
   - With no group, `Ruleset.DerivedOrder` keeps each derived key after
     every derived key it reads:
     `TestDerivedKeysAreKeptEachAfterTheDerivedKeysItReads` and
     `TestALadderOfDerivedPropertiesLoadsInItsOrder` (VTT-1211).
   - Independently: `internal/rules/qa_derived_ring_test.go`.
4. [x] **A part reads a resource's maximum.** `^key` is a third sigil
   (`Expr.MaxRefs`, `internal/rules/expr.go`).
   - The item's own test, a current value different from the maximum:
     `internal/rules/derived_value_test.go#TestAMaximumIsNotTheCurrentValue`.
   - Parsed bare and scoped, and loaded in a part, a threshold's `when` and
     a two-actor position:
     `internal/rules/maximum_and_sum_test.go#TestParseReadsAMaximumBareAndScoped`
     and `TestAMaximumLoadsInAPartAThresholdAndATwoActorPosition`.
   - Read in a threshold and a two-actor expression when an ability
     resolves:
     `internal/rules/derived_in_use_test.go#TestAMaximumIsReadInAThresholdAndATwoActorExpression`.
     All under VTT-1173.
   - Refused in a default maximum and of the item:
     `TestAMaximumIsRefusedWhereNoneCanBeRead` (VTT-1174, VTT-1200).
   - A maximum of no resource, in a threshold or an ability: VTT-1210, held
     by `internal/rules/qa_maximum_and_sum_test.go`.
5. [x] **A part sums over a place.** `sum(place, key)` (`Expr.Sums`,
   `SumRef`).
   - Each reference once, an entry with no value adding nothing, an empty
     place zero:
     `TestASumCountsEachReferenceOnceAndAnEmptyPlaceIsZero` (VTT-1175,
     VTT-1176).
   - Refused for an undeclared place, a place that holds abilities, a
     property no form of the place lists, and anywhere but a part:
     `TestASumIsRefusedForEachFaultOfItsPlaceAndProperty` (VTT-1177,
     VTT-1178). The grammar: `TestParseReadsASumOverAPlace` (VTT-1209).
   - The third refusal is OD-6's, stricter than the ticket's first wording;
     the ticket was reworded to it after sign-off.
6. [x] **The value is the sum of its parts, for one holder.**
   `Ruleset.Derived` (`internal/rules/derived.go`) answers a `DerivedValue`
   for each derived property in declared order.
   - Parts reading a number, a current value, a maximum, a sum and another
     derived value:
     `TestADerivedValueIsTheSumOfItsPartsReadAgainstOneHolder` (VTT-1179,
     VTT-1180); the order, `TestDerivedAnswersInDeclaredOrderWhateverReadsWhat`.
   - Independently: `internal/rules/qa_derived_value_test.go`, each total
     against a literal worked by hand.
7. [x] **A value that cannot be computed is absent.**
   - A missing number, resource or maximum, named, never zero:
     `TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey`
     (VTT-1181). Carried through what reads it:
     `TestAnAbsentValueCarriesItsMissingKeyThroughWhatReadsIt` (VTT-1182).
   - Beyond the item: a resource held with no maximum is told from one not
     held (`DerivedValue.NoMaximum`, OD-5), and a part that cannot be
     evaluated for another reason is absent with `DerivedValue.Fault`,
     which names the part and the property it arose in (VTT-1212, VTT-1214,
     OD-8).
8. [x] **An ability reads a derived value as it reads a number.**
   - Compiles: `TestAnAbilityReadingADerivedValueCompiles` (VTT-1183).
   - The item's own test, one roll with the reference in the summed place
     and then out of it:
     `TestMovingAReferenceOutOfASummedPlaceChangesTheOutcome` (VTT-1184).
   - A threshold after the use's changes:
     `TestAThresholdReadsADerivedValueAfterTheUsesChanges` (VTT-1185).
   - Computed from the sheet as the use has changed it so far:
     `TestADerivedValueMovesWithAResourceChangedEarlierInTheUse` (VTT-1213).
   - In the shipped content: the goldens `armor-worn-miss.json` and
     `armor-carried-hit.json` under `rulesets/dnd45e-minimal/goldens/`.
   - Independently: `internal/rules/qa_derived_in_use_test.go`.
9. [~] **An ability reading an absent value fails as it does for an unheld
   number.** It is refused at the same points with nothing appended, and the
   refusal names the derived key and what is missing. It differs from the
   item in one way: the refusal names the actor at every point, not only in
   a roll or a vs, and it is `Resolve`'s own (`reading.absent` in
   `internal/rules/resolve.go`), not the evaluator's:
   `actor "<id>" has no value for derived property "<key>": <reason>`.
   - `TestAUseReadingAnAbsentDerivedValueIsRefusedNamingWhatIsMissing`
     (VTT-1186), over a roll, a vs, an outcome and a threshold.
   - Why it moved: Phase 4a observed that an outcome's and a threshold's
     refusal named no actor, and one refusal path replaced the two (Task 5,
     under "Phase 4a adjudications").
   - Today's messages for a plain number are unchanged:
     `TestResolveMissingAttackAttribute` and `TestResolveMissingDefenseStat`
     pass unedited.
10. [~] **A sheet cannot hold a derived value.** `Ruleset.SheetKeyFault`
    answers a derived key last (`derivedKeyFault` in
    `internal/rules/sheet.go`), as `holds derived property "<key>", which is
    computed and never set on a sheet`. A sheet with another misfit is still
    refused, but for that other key; the derived key is named when it is the
    sheet's one misfit (D10 as it now reads).
    - `internal/rules/sheet_derived_key_test.go#TestSheetKeyFaultRefusesADerivedKeyUnderEitherMap`,
      `TestSheetKeyFaultAnswersADerivedKeyAfterEveryUndeclaredOrOtherTypeKey`
      and `TestSheetKeyFaultAnswersADerivedKeyAfterAKeyAFormLists`
      (VTT-1215, succeeding VTT-1187).
    - `add_actor`:
      `internal/gateway/add_actor_derived_key_internal_test.go#TestAddActorRefusesASheetHoldingADerivedKey`
      (VTT-1201). `adventure.Load`:
      `internal/adventure/actor_derived_key_test.go#TestAnActorFileHoldingADerivedKeyIsRefused`
      (VTT-1202). `vtt serve`:
      `cmd/vtt/campaign_derived_key_fit_test.go#TestACampaignHoldingADerivedKeyIsNotServed`
      (VTT-1203).
    - No sheet is given one by a use:
      `TestAUseOfADerivedValueLeavesNoDerivedKeyOnASheet` (VTT-1188).
    - "After any sequence of commands", bounded by search: `git grep -n -i
      attributes -- internal/engine ':!*_test.go'` finds one line, a bound
      on a key's length in `ActorAdded`'s arm of `internal/engine/apply.go`.
      The fold writes an actor's attributes only there, by storing a copy
      of the actor the event carries, and `add_actor` refuses a derived key
      with a ruleset served (VTT-1201), as `adventure.Load` refuses one in a
      statblock `load_adventure` would add (VTT-1202).
    - The ticket's first wording also said no event carries a derived
      value. That was false and was struck after sign-off: a recorded roll
      carries its expression's text, which names the key it read (the plan's
      "The sort", R25).
11. [x] **A section shows a derived value with its parts.**
    - The row, and the default page: `client/test/sheet-derived.test.ts`'s
      "sheetFor shows a derived value with its parts in order" and
      `client/test/panel-derived.test.ts`'s "a derived row draws its name
      and total, each part beneath in order, titled by the description"
      (VTT-1194).
    - Absent, no row: "sheetFor leaves out a derived value that is absent"
      (VTT-1195). A number and a resource as before: "sheetFor shows a
      number and a resource as before" (VTT-1217, succeeding VTT-841).
    - Without a reload: `client/test/app-derived.test.ts`'s "the panel
      reads derived values again when a reference moves" (VTT-1196) and "a
      failed or older read draws no derived row" (VTT-1197).
    - Independently: `client/test/qa-derived-sheet.test.ts` and
      `client/test/qa-derived-read.test.ts`.
    - The limit of the observation: these run the window against a
      stand-in for `/api/derived` and a fake socket (`FakeSocket` in
      `client/test/app-derived.test.ts`), so neither the route nor the
      server's projection is in the loop. No spec under `client/e2e` draws
      a derived row (`git grep -n -i derived -- client/e2e` prints
      nothing).
12. [x] **The agent can read it.**
    - The parts as written, on `/api/ruleset`:
      `internal/gateway/derived_route_test.go#TestTheRulesetRouteAnswersADerivedPropertysParts`
      (VTT-1190).
    - A character's totals and part values, on `GET /api/derived`:
      `TestTheDerivedRouteAnswersTotalsPartsAndWhatIsMissing` (VTT-1191);
      who may read whom,
      `TestTheDerivedRouteAnswersAPlayerOnlyAboutAnActorTheyControl`
      (VTT-1192).
    - The tool `get_derived_values`:
      `internal/mcp/derived_tool_test.go#TestGetDerivedValuesReturnsTheRoutesAnswer`
      (VTT-1193), against a stand-in route (an open debt, under "What was
      deliberately left out").
    - The two descriptions:
      `tools/toolgen/main_test.go#TestAddActorSaysADerivedValueIsComputedAndNeverSetOnASheet`
      (VTT-1205) and
      `internal/mcp/derived_tool_test.go#TestGetRulesetSaysADerivedValueIsComputedFromItsPartsAndNeverSetOnASheet`
      (VTT-1206).
    - Independently: `internal/gateway/qa_derived_route_test.go` and
      `internal/mcp/qa_derived_tool_test.go`.
13. [x] **The shipped ruleset uses it.** In
    `rulesets/dnd45e-minimal/ruleset.json` `ac` is derived, its parts "Base"
    (`@base_ac`) and "Armor" (`sum(worn, armor_bonus)`); `max_hp` is gone;
    `bloodied` reads `^hp`; the ruleset's `version` is 3.
    - `internal/rules/shipped_no_copied_maximum_test.go#TestTheShippedRulesetDeclaresNoCopyOfAMaximum`.
    - Both rulesets' runs:
      `internal/rules/conformance/conformance_test.go#TestConformanceOverRulesetsGlob`;
      the adventure's, `TestConformanceOverAdventuresGlob`; the scenario
      goldens, `cmd/vtt/scenario_goldens_test.go#TestScenarioGoldenStreamsHaveNotDrifted`.
    - `git grep -n max_hp -- rulesets adventures scenarios client/e2e`
      prints nothing, the guide's section included.
    - `git diff --stat 06e5eca..75bee5c -- rulesets/tavern-brawl` and the
      same for `rulesets/dnd45e-minimal/goldens/compiled` print nothing.
14. [x] **`task check` is green**, by the controller's account: its third
    run, on `75bee5c`, exited 0 (under "The gate"). The schema's half:
    `TestTheSchemaDescribesADerivedPropertyAndItsParts` and
    `TestEveryPropertyTypeTheSchemaListsLoads` (VTT-1204). One limit, noted
    by Task 1's review: `TestSchemaRequiredFieldsMatchLoaderEnforcement`
    does not walk a part's `name` and `expression`, which the schema
    requires and the loader refuses without.

## What the rules became

The ticket's rules, each with what it became:
- A property is a number, a resource or a derived value, and only a derived
  value carries parts: VTT-1207, VTT-1167, VTT-1198.
- A derived value is the sum of its parts, each read against one holder:
  VTT-1166, VTT-1179.
- A part rolls no dice and names no second actor: VTT-1169.
- What a part may read: VTT-1173 (a maximum), VTT-1175 to VTT-1178 (a sum),
  VTT-1180 (another derived value), VTT-1170 and VTT-1199 (what it may
  not). A number and a current value are what VTT-1179's observation
  checks; the sort refused them rows of their own.
- A ring is refused at load: VTT-1171, VTT-1172; the kept order, VTT-1211.
- Computed when read and stored nowhere: VTT-1188 (no sheet is given one),
  VTT-1215 and VTT-1201 to VTT-1203 (no sheet enters holding one). The
  contract unchanged is rule 3 of `CLAUDE.md`, held by `git diff
  06e5eca..75bee5c -- contract/vtt` printing nothing and by the reading
  reviews; no row.
- Absent, never zero: VTT-1181, VTT-1182, VTT-1212, VTT-1214; on the
  wire VTT-1191, and in the panel VTT-1195.
- Read wherever a number is, but in a default maximum: VTT-1183 to
  VTT-1186, VTT-1213, VTT-1174.
- A sheet that shows one shows its parts by name: VTT-1194, VTT-1190.

The sort's refusals stand as the plan's "The sort" lists them (R6, R15's
other halves, R25 as written, R25's other half (the contract unchanged),
R26, R27's first half, R34's other half, R37).

### The rows, and what the arc learned about them

- **Allocated at Task 0** (`5045605`), before any code: VTT-1166 to
  VTT-1206. The plan's "The sort" says the sort was corrected the same day
  by the reading review of the plan, which found rows that overclaimed and
  refusals that cited rows not saying what was claimed; its table gives
  each row's note.
- **Withdrawn, each for a successor, in the commit that made it false:**
  - VTT-611 for VTT-1207 (`db2595a`): `derived` became a type.
  - VTT-841 for VTT-1217 and VTT-1124 for VTT-1218 (`109a7e7`): the panel
    draws a value no sheet holds.
  - VTT-1187 for VTT-1215 (`ace64fb`): a derived key is answered only when
    every other key fits, which the first row did not say.
  - VTT-1189 for VTT-1216 (`ace64fb`): the fixture's derived values are
    checked only once every ability has passed.
- **Added during the work, each with what showed it missing:**
  - VTT-1208 (a part that does not parse), VTT-1209 (the grammar of `sum`),
    VTT-1210 (`^` of no resource outside a part), VTT-1211 (the kept
    order), VTT-1212 (a fault), VTT-1219 (one read in flight): Phase 4a's
    QA, which found behaviour no row stated.
  - VTT-1213 (a derived value follows the use's earlier changes): Task 5's
    review, which found VTT-1184's cell citing tests of a rule no row
    stated.
  - VTT-1214 (a fault names its part): Phase 4a's finding in Tasks 6 and 7
    that a failure named the property and not the part.
- **Reworded before their commit:** VTT-1214 gained "for a reason other
  than a missing key" in Tasks 6 and 7's second review.
- **The lesson.** Two rows allocated at Task 0, VTT-1187 and VTT-1189, were
  committed in `5045605` worded wider than the code turned out, and were
  withdrawn in `ace64fb`. They were made false by the controller's own remedy
  for other rows: answering a derived key last kept VTT-677, VTT-1010,
  VTT-1062, VTT-1063 and VTT-1065 true and made VTT-1187 false; checking
  derived values after the abilities kept VTT-1066 true and made VTT-1189
  false. A row written before its code states the rule without the conditions
  under which the code can hold it; those conditions were learned only when
  the neighbouring rows were read against the first implementation.

## The owner's answers

Given 2026-11-30; OD-1 to OD-3 as design questions, the rest decided as the
plan recommended and reported to him (the plan's "The owner's answers").
- **OD-1:** the server computes a reader's totals (D1).
- **OD-2:** the DM and the agent read any actor, anyone else an actor they
  control.
- **OD-3:** a derived value's components are `parts`; the type stays
  `derived` and the fold's result is the "folded state".
- **OD-4:** `^key` and `sum(place, key)`.
- **OD-5:** the maximum of a resource with none is a missing value.
- **OD-6:** a `sum` naming a property no form of the place lists is refused
  at load.
- **OD-7:** `base_ac`, and the shipped ruleset's `version` moves.
- **OD-8:** a part that divides by zero makes its value absent, with the
  evaluator's words.

## Rule 9

Restated from the plan's "Rule 9: how MapTool does this", read in
`~/dev/RPTool/maptool` on 2026-11-30.
- **What MapTool has.** A token property may carry a default value that is
  an expression (`TokenProperty.defaultValue`), evaluated on every read
  (`Token.getEvaluatedProperty`, `MapToolVariableResolver.getVariable`). A
  value typed on the token replaces it. Nothing detects a cycle, orders
  dependencies or reports which part of a total came from where.
- **Borrowed:** a computed value is worked out when it is read and stored
  nowhere.
- **Not borrowed:** the silent fallback on a fault (a ruleset's faults are
  refused at load, and a value a holder cannot compute is absent with its
  cause named); a typed value replacing the expression (a sheet holding a
  derived key is refused); evaluation in every client, each holding the
  whole campaign (the server computes, and a seat reads only an actor it
  may).

## Decisions that changed after sign-off

The plan's "Edits after sign-off" is the record; each change here with what
forced it.
- **The ticket's wording.** Its items 2, 5 and 8 were reworded to say what
  D3 and D5 say, its eighth rule gained the default maximum's exception,
  and its item 10 and sixth rule lost "no event carries a derived value"
  (item 10 above). The ticket's file list gained what D1 and OD-3 add.
- **D4, the refusal's field.** A ring is refused on the field `properties`,
  naming no position. A position would make the text depend on the file's
  order. Changed before Task 1, reported to the owner.
- **D4, the whole group.** First built as: roots in declared order, depth
  first, the first ring closed. Task 3's review gave two counterexamples by
  command. Two properties each reading itself and the other were refused
  naming one key alone, which one depending on the declared order. Four
  keys with two chords were refused naming one pair or the other, over the
  orders of declaring them. The implementer's argument for independence of
  order was wrong: a ring holding the root need not close at the root. D4
  now refuses the whole group, the one holding the lowest key.
- **D5, the default maximum.** Load refuses a derived key, and `^`, in a
  resource's `default_max_expr`. It answered a question the ticket left
  open; without it a ring could pass through a maximum. Reported to the
  owner.
- **D10, a derived key answered last.** First built as an arm inside
  `keyFault`'s pass, which answered a derived key ahead of a form-listed
  key and among the undeclared ones. Tasks 6 and 7's review found VTT-677,
  VTT-1010, VTT-1062, VTT-1063 and VTT-1065 false under it. The controller
  chose to change the code, not to withdraw those rows: the order in which
  a sheet's misfits are answered does not matter at a table, and the rows
  were true before the arc. VTT-1064 was never false: its precondition, a
  sheet holding only keys under their own type's map, already excluded a
  derived key.
- **D11, the order.** The fixture's derived values are checked after every
  ability has passed. Checked first, they made VTT-1066 false, since the
  run no longer named the first ability that fails.
- **D7, a fault names its part.** `part "<part>" of "<key>": <words>`.
  Phase 4a found that a conformance failure for a fault named the property
  and not which part, which neither a ruleset's author nor a DM can act on.
  Task 5's pinned texts moved with it.
- **D1, an absent value's shape.** The plan had one field, `missing`,
  holding the key or the fault. The route answers `why`, with `missing` and
  `noMaximum` or with `fault`, and no `total` and no `parts` key, so that an
  absent value cannot be read as zero. Task 8's review found the built
  shape differing from D1 and D1 was amended.
- **One read in flight, which the plan did not hold at all.** The first
  build issued one request for each replayed event that changed the drawn
  sheet. The controller had it bounded: one read in flight, and one
  follow-up for the sheet as it then stands (VTT-1219).
- **The generation in place of the key string.** A read's answer was
  compared by the sheet's key when it settled. Task 9's review drew a stale
  total with a sheet that went from one state to another and back while the
  read was held: the keys matched, though the server may have answered for
  the state between. `derivedSheet` in `client/src/app.ts` now counts every
  change of the key. The defect came from a rule the controller had itself
  asked for in the coalescing round, that a sheet returning to the held
  read's key uses that read's answer. As with the rows under "The lesson",
  the remedy for one fault made the next.
- **The time limit.** With one read in flight, a read that never settles
  blocked every later one. `DERIVED_READ_LIMIT_MS` in
  `client/src/metadata.ts` ends it as a failed read.
- **The fatal message.** The window's "Cannot derive state from the log"
  used the word in the sense OD-3 retired; it is now `Cannot fold the log:
  <failure>`.
- **Task 5's missing maximum.** `Resolve` refuses it before the evaluator
  runs, naming the actor and whether it holds the resource at all
  (`reading.noMaximum`), where the plan said "as an unheld resource is".

## Deviations

| Intended | What happened | Why |
|---|---|---|
| Task 4: the evaluator reads a maximum and a sum through its resolver | `Eval` and `EvalScoped` went on refusing both until Task 5; a sum is still refused by both (`TestEvalRefusesASumInWords`) | Their signatures carried no maxima and no references; `Resolve`'s contexts arrived in Task 5, and only a part holds a sum |
| Task 5: `Eval` as it was | `Eval` takes an `EvalContext`, which gained `Maxima` | A threshold's `when` reads `^key` |
| Task 6 before Task 7 | Done together, Task 7's code first, in one commit | Task 5's review: until `evalContextOf` handed maxima and `unheldRead` skipped a derived key, an ability reading one made the conformance run panic (G7) |
| Task 7: nothing about the cost | `unevaluableOutcome` spends the cost on a copy before computing, and words a value absent before the cost from its fault then (`TestTheSmokePassWordsAValueAbsentBeforeTheCostFromItsFaultThen`) | A use reads derived values after its cost; the second review found the walk could name the wrong part |
| Task 8's files | `contract/gen/tools/tools.json` and `contract/testdata/expected_tools.json` also changed | Regenerated with `cmd/vtt/tools.json`; `contract/vtt` itself has no diff |
| Task 9's files | `client/e2e/handover.spec.ts` and `client/e2e/table.spec.ts` changed | Their negative assertions pinned the fatal message's old words |
| Task 10's files | `internal/adventure/conformance/qa_shipped_references_test.go` and `internal/rules/qa_shipped_items_test.go` changed | Two subtests mutate the place `worn`, which `ac`'s sum now names (the helper `qasrDropSums`); the other pins the version |
| Task 10: Phase 4a | No blind QA; the reviewer re-derived the arithmetic | Content, with no behaviour to derive from a document |
| Task 11: one gate run | Three, and a fourth started in error and stopped | "The gate" |
| The comment ledger written once, last | The Task 2 implementer rewrote it mid-arc; the controller restored it before any commit, and it was written once in `c52eab7` | A lowered ceiling cannot be raised again |

`Parse`'s messages for input holding `^` or `sum(` changed with the grammar
(they were "unexpected character" and an unknown function); no test pinned
the old ones. With a ring and a default maximum reading a derived property
in one ruleset, the ring is refused first.

## Phase 4a adjudications

QA was blind to the source in each task that had it. It did not run for
Task 0 (prose), Task 10 (content), or the commits after it. The findings are
numbered as the controller's notes number them; Task 5's notes number only
its first defect, so its lines 2 to 5 carry this report's numbers. None of
the specifications has changed yet (`git diff --stat 06e5eca..75bee5c --
docs/specifications` prints nothing): a line ending "for ... to state" is
work for the specification task, listed under "What was deliberately left
out".

- QA finding 1 (Task 1): spec ambiguity — a part with no expression, or one that does not parse, had no row — VTT-1208 allocated.
- QA finding 2 (Task 1): spec ambiguity — a part name of one space loads, and names are compared byte for byte; not a rule — for the new specification to state.
- QA finding 3 (Task 1): spec ambiguity — `null` for `parts` on a number, and for the resource fields on a derived property, loads as absent; intended — for SPEC-024 to state.
- QA finding 4 (Task 1): spec ambiguity — VTT-1170's and VTT-1199's refusals name the key read, not the derived property's own; as D3 — nothing changed.
- QA finding 5 (Task 1): spec ambiguity — a default maximum reading a derived key is refused; intended (D5) — nothing changed.
- QA finding 6 (Task 1): spec ambiguity — a part reading itself loads; Task 3's — refused from `f4a6f90`.
- QA finding 7 (Task 1): spec ambiguity — "every ruleset that loaded before still loads" has no row; not a rule — the test kept without an id.
- QA finding 1 (Task 2): spec ambiguity — the grammar of `sum` had no row — VTT-1209 allocated.
- QA finding 2 (Task 2): spec ambiguity — `^` naming no resource in a threshold or a two-actor expression had no row — VTT-1210 allocated.
- QA finding 3 (Task 2): spec ambiguity — `Parse` accepts `^item.key` and `Load` refuses it, as for `#item` — for SPEC-024 to state.
- QA finding 4 (Task 2): spec ambiguity — `^item` through an `expr` binding is named on the spliced field, a `sum` on the bind field; both satisfy their rows — for SPEC-028 to state.
- QA finding 5 (Task 2): spec ambiguity — a bare `^` in a two-actor position and a scoped one in a single-actor position are refused by the existing rules — tests kept without an id.
- QA finding 6 (Task 2): spec ambiguity — `sum(..)d6` parses; a part with dice is refused anyway — nothing changed.
- QA finding 1 (Task 3): spec ambiguity — the kept order had no row — VTT-1211 allocated.
- QA finding 2 (Task 3): spec ambiguity — of rings sharing a key the first closed was named; ruled intended, and the ruling was wrong — overturned by the review, D4 rewritten.
- QA finding 3 (Task 3): spec ambiguity — a ring beside an undeclared read: the undeclared key is refused first; intended — the implementer's test pins it, no row.
- QA finding 4 (Task 3): spec ambiguity — a key the group reads that reads nothing back is not named; follows from the rule — nothing changed.
- QA finding 1 (Task 4): spec ambiguity — a fault had no row — VTT-1212 allocated.
- QA finding 2 (Task 4): spec ambiguity — of several missing keys the first read is named — for the new specification to state.
- QA finding 3 (Task 4): spec ambiguity — an absent value's total is zero by its doc comment alone, and a reference to an entry the catalogue lacks adds nothing — for the new specification to state.
- QA finding 4 (Task 4): spec ambiguity — "a reference's state changes nothing" stands under VTT-1175, which does not say it; it is the plan's "Known, and not findings" — the test stays there.
- QA finding 5 (Task 4): spec ambiguity — `#key` reads the current value of a resource with no maximum; intended — nothing changed.
- QA finding 1 (Task 5): behaviour defect — a derived value that became absent mid-use, read in the roll or the vs, was refused naming the role word `caster`, not the actor (VTT-1186) — one refusal path, `reading.absent`, for the guard and the evaluation.
- QA finding 2 (Task 5): behaviour defect — a resource the sheet holds with no maximum was refused as `the sheet holds no "<key>"`, which is untrue of that sheet — `DerivedValue.NoMaximum`, and the words `the sheet's resource "<key>" has no maximum`.
- QA finding 3 (Task 5): behaviour defect — a read in the vs was refused as a read in the roll — the refusal names the vs.
- QA finding 4 (Task 5): spec ambiguity — an outcome's and a threshold's refusal named no actor, which is what the ticket's item 9 and VTT-1186 ask; ruled that every refusal names the actor anyway, beyond both — every refusal names the actor (item 9 is met otherwise than worded).
- QA finding 5 (Task 5): spec ambiguity — a derived key where a resource is wanted, an unread absent value, and a stray sheet value have no rows; each follows from VTT-613, VTT-614, VTT-1184 or VTT-1186 — for SPEC-028 to state each.
- QA finding 1 (Tasks 6 and 7): spec ambiguity — the conformance failure named the property and not the part — the fault names its part, VTT-1214.
- QA finding 2 (Tasks 6 and 7): spec ambiguity — a literal division by zero in a part loads and fails only the conformance run; intended (OD-8) — nothing changed.
- QA finding 3 (Tasks 6 and 7): spec ambiguity — a passing run with derived values and maxima has no row; it is VTT-1184's and VTT-1173's behaviour seen through the run — tests kept, the maxima ones without an id.
- QA finding 1 (Task 8): spec ambiguity — the tool is not tested against the real route — an open-debt entry.
- QA finding 2 (Task 8): spec ambiguity — a fault's `why` carries the evaluator's package prefix and does not name the sheet value that is zero; every `Resolve` refusal carries such a prefix — left; for SPEC-012 to state.
- QA finding 3 (Task 8): spec ambiguity — no rows for the 401, the tool's description, the tool erring when the route refuses, a revocation ending a read; each is another family's or follows from VTT-1192 and VTT-1193 — tests kept without an id.
- QA finding 1 (Task 9): spec ambiguity — one read at a time had no row — VTT-1219 allocated.
- QA finding 2 (Task 9): spec ambiguity — a failed read is not retried, an event leaving the sheet as it was issues none, a reference's state alone changing issues one, a spectator issues none, the answer is stored nowhere, switching the drawn actor never shows the old actor's values — no rows; for SPEC-022 to state each.
- QA finding 3 (Task 9): spec ambiguity — an attribute changing after the actor is added cannot be driven, since no event does it — D1's re-read on an attribute change has no test, and no row states it.

**How the three defects reached QA.** For finding 1, the implementer's own
test of a value made absent mid-use asserted the text the implementer had
written, role word included, and so passed. The check that should have
stopped it is that test of VTT-1186: the row says the actor is named, and
an assertion taken from the row instead of from the output would have been
red. Phase 4a's `TestQADUADerivedValueTheCostMakesAbsentRefusesTheUse` was
written from the row and failed. How findings 2 and 3 got past the
implementer is not recorded: the notes call them QA's observations on the
wording, and Task 5's first pass was not committed. For finding 2, Task 4's
two rows for a resource held with no maximum, in
`TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey` at
`0d403f1`, expected a missing key without `NoMaximum`, and were changed
with the fix.

## The reading reviews

Each task had one reviewer who wrote none of it. Each Must and Should was
fixed in the task's commit unless the entry says otherwise.
- **Task 0:** one reviewer, two passes, over the ticket, the plan and the
  rows; the second pass's corrections were not re-read (`5045605`'s
  message).
- **Task 1:** no Must. A comment on `propertyJSON.Parts` gave a false
  reason and was reworded; a QA test wrongly tagged VTT-1018 lost the tag.
  The reviewer ran, in a scratch copy, the one break the implementer had
  skipped, the swallowed parse error, and saw it red.
- **Task 2:** VTT-1173's cell was filled though no test yet read a value;
  it was put back to open and filled in Task 5. Two schema descriptions
  corrected.
- **Task 3: found by reading alone.** VTT-1171 and VTT-1172 were false for
  keys in more than one ring (D4 above). No test, of the implementer's or
  of QA's, showed it, and QA had recorded the behaviour as intended. After
  the fix the reviewer checked the refusal against its own computation of
  the groups over random graphs and shuffled declarations and found no
  disagreement.
- **Task 4:** no Must. Two warnings added to fields: `holding.references`
  aliases the state's map, and a `Ruleset` built by hand without
  `DerivedOrder` answers nothing useful from `Derived`.
- **Task 5:** no Must. VTT-1213 allocated; the conformance run's missing
  maxima and its panic handed to Task 7.
- **Tasks 6 and 7: found by reading alone.** The first implementation made
  committed rows false: VTT-1066, and VTT-677, VTT-1010, VTT-1062, VTT-1063
  and VTT-1065 (D10 and D11 above). The second review then found the
  remedies had made VTT-1187 and VTT-1189 false, and that the outcome walk
  could name the after-cost part for a value absent before the cost. Four
  of Phase 4a's tests in `internal/rules/qa_sheet_derived_key_test.go` had
  been written against the order the controller first handed QA; their
  expectations were changed by the implementer on the controller's ruling.
  The last fixes were not re-read by the reviewer.
- **Task 8:** briefed to treat the route as a boundary. No Must, and no way
  found for a participant who is not the DM to learn anything of an actor
  it does not control. What keeps a creature's total from a player is that
  a player cannot control a creature (VTT-913); the route does not check
  kind.
- **Task 9: found by reading alone, two defects that matter at a table.**
  A stale total drawn after the sheet returned to an earlier state (the
  generation, above). And a malformed answer, such as a list holding
  `null`, threw in `sheetFor`; since the paint dies before the board is
  drawn, the whole window froze. `fetchDerived` now validates the whole
  body, and one bad entry makes it no answer ("a malformed answer draws no
  derived row and leaves the window painting").
- **Task 10: found by reading alone.** `scenarios/goblin-fight.json`'s
  three actors wear no armor and had been given the bases of the
  adventure's armored statblocks, which lowered their Armor Class. Nothing
  compared it: the scenario has no golden and its dice are not fixed.
  Corrected in `a6b0510`; the recipe is an open-debt entry. The guide told
  the agent to change a creature's `base_ac`, which no command can, and was
  reworded.

## What was tried and abandoned

- **The word `terms`** for a derived value's parts. It collided with the
  grammar's `term`; the ticket and the plan were reworded to `parts`
  (OD-3).
- **The first walk for rings**, the first ring closed (D4 above).
- **A mutation adjudication for `evalContextOf`'s guard.** The gate's second
  run left one survivor, `r.GetMax() > 0` read as at or above zero. The
  controller drafted an adjudication, that the fixture never holds a
  resource with no maximum, and had a reviewer check it. The argument was
  sound about every caller, but a direct call in the package tells the two
  apart. The adjudication was withdrawn before any commit and
  `TestEvalContextOfHandsNoMaximumForAResourceHeldWithNone` written
  (`b4baa35`), seen red under the mutant applied by hand.
- **A derived key answered inside `keyFault`'s pass**, and **the fixture's
  derived values checked first** (D10 and D11 above).

## Deliberate breaks

Each commit's body lists what was broken on purpose and which test spoke.
- **Survived at first:**
  - Task 3, two. Removing the break from the order's scan, and dropping the
    walk's memory, left the first tests green. Added: the case
    `TestDerivedKeysAreKeptEachAfterTheDerivedKeysItReads` holds of an
    earlier placing freeing a key, and
    `TestALadderOfDerivedPropertiesLoadsInItsOrder`; each break was then
    seen red.
  - Task 8, one. Dropping "add_actor refuses an actor holding one" from
    `get_ruleset`'s description stayed green, because the pin matched an
    older sentence; the pin was widened and the break seen red.
- **Never run, or not rerun:**
  - Task 1: the parse refusal alone, by the implementer; the reviewer ran
    it.
  - Task 2: the temporary evaluation errors, and `ScopedRefs` reporting a
    maximum as a current value; the reviewer ran the second.
  - Tasks 6 and 7: the first three breaks of Task 6 were run before a
    comment above the arm was removed, and not rerun after.
  - Task 8: the red of `TestTheDerivedRouteRefusesACallerWithoutAValidToken`
    was never observed; Phase 4a's
    `TestQADR8ARequestWithNoValidTokenIsUnauthorized` holds the same rule
    independently. The 404 for a campaign with no state is tested at
    `actorReadBy` and not over HTTP (`TestNoActorIsReadOfACampaignWithNoState`).
- **Checks that cannot fail,** found by review and left: the `e.String()`
  comparisons in the two parse tests of
  `internal/rules/maximum_and_sum_test.go`; a log line in
  `TestQADTGetDerivedValuesRefusesAnArgumentItDoesNotKnow`; the per-value
  loop in `TestTheDerivedRouteAnswersTotalsPartsAndWhatIsMissing`.

## The gate

The controller's account of its own runs of `task check`, each whole and
detached. The figures are what those runs printed, at the commit named.
- **Run 1, on `c52eab7`: red at `check:no-pack`.** The gate refused an
  identifier in Phase 4a's
  `internal/rules/conformance/qa_derived_run_test.go`. Renamed `qadcStowed`
  in `e87e627`.
- **Run 2, on `e87e627`: red at the Go mutation gate, with one survivor,**
  the guard in `evalContextOf` ("What was tried and abandoned"). Everything
  before it was green.
- **A run started on `b4baa35` in error and stopped.** `check:comments` had
  printed a finding for the new test's comment line, unread. The comment
  was removed in `75bee5c`.
- **Run 3, on `75bee5c`: exit 0,** after 2 h 12 min.
  - The Go mutation gate reported no unadjudicated survivor. It printed 8
    mutants as not evaluated, timed out and counted as killed. Two are new
    in this arc: both mutants of `for len(order) < len(keys)` in
    `checkDerived`, under which the loop that keeps the order never ends.
    The other six sit in `internal/mcp`, `internal/perceive` and
    `internal/sight`, in code the arc did not change.
  - The run did not reuse run 2's verdicts, since run 2 did not pass. It
    did reuse an earlier passing run's verdict for the packages its log
    marks "UNCHANGED since its last passing run": `internal/identity`,
    `internal/artlib`, `internal/campaigncfg`, `internal/mapdef` and
    `internal/store`. Those were not measured at `75bee5c`; the arc changed
    nothing in their dependency closure.
  - `check:ts-mutation` printed that the client's mutation was NOT
    measured: the stored report is out of date, and it measured `06e5eca`.
    It passes by SPEC-023. The full run happens when the owner asks.
- **`task e2e` on `75bee5c`: exit 0,** 41 passed and 1 skipped. It was the
  first run of the three specs whose actors moved to `base_ac` and of the
  two whose negative assertion moved to the new fatal message.

## The plan's gaps

- **G1:** answered by OD-3.
- **G2:** answered by OD-5 and `DerivedValue.NoMaximum`.
- **G3:** the file list, added after sign-off; what was touched beyond it
  is under "Deviations".
- **G4:** answered by OD-8, VTT-1212 and VTT-1214.
- **G5 and G6:** not established; under "What could not be established".
- **G7:** confirmed. The panic was reproduced as a red test before the fix,
  a nil dereference in `unheldRead`
  (`TestTheSmokePassResolvesAnAbilityReadingADerivedValue`).

## What could not be established

- **The ticket's open questions,** and where each went: where the total is
  computed (D1, OD-1); the spellings (D2, OD-4); `format_version` (D9, it
  stays `"3"`); a reference's state (no sum reads it,
  `TestQADVAReferencesStateChangesNoSum`). The figures on the owner's sheet
  (G6) and the owner's rule framework beyond its property file (G5) were
  not read further.
- **Whether a browser draws the row.** No Playwright spec asserts a derived
  row (item 11).
- **The mutation score of the client code this arc changed.** Not measured
  (the gate, above).
- **Whether the two timed-out mutants of the order loop would be killed by
  a test with a deadline.** They are counted as killed because they never
  end; no test names that.
- **Decided without the owner, to put to him:** D10's remedy, code changed
  in place of withdrawing VTT-677, VTT-1010, VTT-1062, VTT-1063 and
  VTT-1065; the coalescing of the panel's reads and
  its time limit. OD-4 to OD-8 were decided as the plan recommended and
  reported to him at sign-off.
- **Outside the repository:** the alpha campaign under `~/dev/vtt-alpha`
  sets `ac` and `max_hp` on its sheets, and version 3 of the ruleset
  refuses them until they are changed. The owner is to be told.
- **Corrections to the controller's notes,** where the tree disagreed and
  the tree is what this report says:
  - The notes say VTT-1196's clause about attributes is unheld. The row has
    no such clause; it speaks of a reference added, removed or moved. What
    is unheld is D1's re-read on an attribute change, which no row states.
  - The notes speak of six committed rows that D10's remedy kept, and
    elsewhere list VTT-677, VTT-1010, VTT-1062, VTT-1063 and VTT-1065. The
    first implementation made those five false. VTT-1064 was never false,
    and VTT-1066 belongs to D11's change, not D10's.

## What was deliberately left out

- **The ticket's "What this ticket leaves out":** parameters, one
  expression per key, contributions from elsewhere, and a catalogue entry's
  own derived values (ADR-012's step 2); a bonus that holds while a
  condition does; a command that changes a sheet's number in play; a
  container that is both an item and a place; non-integers; free text; a
  computed maximum; an ability's attack total shown before use.
- **Open debt,** in `docs/verification-debt.md` (`c52eab7`): "No check holds
  the sheets `scenarios/goblin-fight.json` gives its actors", and "The
  agent's `get_derived_values` is not run against the real route".
- **Unheld:** D1's re-read of `/api/derived` when an attribute of the drawn
  actor changes has no test, since no event changes an attribute, and no
  row states it. VTT-1196 speaks of references alone. The read is keyed on
  the whole sheet, attributes included (`derivedKey` in
  `client/src/app.ts`).
- **Known, and kept:**
  - A total is a 64-bit `int` in Go whose arithmetic is unchecked, and a
    window reads it as a double, so one beyond what a double holds exactly
    would be drawn rounded while the agent reads it exactly. Near-theoretical
    (the ruling of 2026-10-21): no code, no test, no debt.
  - A fault's words carry the evaluator's package prefix (`rules: expr:`).
  - Finding the groups costs more than the first walk did on a ruleset with
    thousands of derived keys in one chain; Task 3's reviewer measured it in
    a scratch copy on 2026-11-30. Of the shipped rulesets, `dnd45e-minimal`
    declares one derived property and `tavern-brawl` none, and `Load` reads
    a directory its operator supplies. The recursion in `reached` is as deep
    as the longest chain of reads.
  - `TestQACreatureASecondPartyGrantResumesTheOldLog` was reported as a flake
    during Task 10. By the reviewer's reading it is a race in the test that
    the arc did not touch: the test reads the session's id from a snapshot
    without waiting, and the result frame can overtake the event. The
    reviewer's repeated runs, with the race detector and on one processor,
    were all green.
  - `qa503Routes` in `internal/gateway/qa_me_503_test.go` does not list
    `/api/derived`.
  - No Go test reads the embedded bundle; `check:drift` is its only guard.
  - A property's types are listed in several places, with nothing holding
    them equal but `TestEveryPropertyTypeTheSchemaListsLoads` for the
    schema's enum: the constants in `internal/rules/format.go`;
    `loadProperty`'s cases and its unknown-type message; the enum and its
    description in `internal/rules/schema/ruleset.schema.json`; `Property`'s
    `type` in `client/src/metadata.ts`; and `getRulesetDescription` in
    `internal/mcp/ruleset_tool.go`.
  - No test holds that the caster's reading is rebuilt for each target when
    the caster is among the targets; it predates the arc.
- **The client's full mutation run,** the owner's to ask for (SPEC-023).
  The stored report is out of date from `109a7e7` on.
  `tools/ts-mutation-equivalents.txt` holds an adjudication whose prose
  cites the withdrawn VTT-1124; it is corrected with the next full run.
- **The specifications,** in the task that follows this report, each
  changed sentence re-run by someone other than its writer. None has
  changed yet.
  - SPEC-024: the type, the two forms and where a key is checked. It still
    cites VTT-611, and it states `"version": "2"` for
    `rulesets/dnd45e-minimal`, which is now 3. From Phase 4a: Task 1
    finding 3 and Task 2 finding 3.
  - SPEC-025: `SheetKeyFault`'s order, a derived key last.
  - SPEC-012: the parts, the route and the tool. Its last Consequence
    sentence, that nothing the surface answers is filtered per seat beyond
    the guides' role gates and `/api/ruleset`'s abilities, has been false
    since `975a4e6`. From Phase 4a: Task 8 finding 2.
  - SPEC-022: the panel's row and its read. It still cites VTT-841 and
    VTT-1124. From Phase 4a: Task 9 finding 2.
  - SPEC-028: what `Resolve` reads and refuses. From Phase 4a: Task 2
    finding 4 and Task 5 finding 5.
  - SPEC-011: its route list lacks `/api/derived`.
  - SPEC-026 names no version of the shipped ruleset and does not move.
  - The new record. From Phase 4a: Task 1 finding 2 and Task 4 findings 2
    and 3.
- **Left in the rules package,** each noted by a review and not changed:
  - `TestAMaximumIsRefusedWhereNoneCanBeRead` holds, under its `// VTT-1174`
    markers, threshold rows that are other rules': a scoped maximum and the
    item's maximum in a threshold's `when`, and a maximum of a number, of a
    derived property and of an undeclared key, which are VTT-1210's.
  - `checkPropertyKey`'s refusal in `internal/rules/load.go` still says a
    key is read as `'@'+key` or `'#'+key`.
  - In `internal/rules/schema/atom.schema.json` only `roll`'s description
    names the new forms.
  - `compileTwoActorExpr` types any sigil that is not `@` as a resource, so
    a fourth sigil would be typed without anyone deciding it.
  - The list of function names in `Parse`'s bare-identifier message is
    written by hand.
- **Left on the read surface:**
  - `getRulesetDescription` says "a character's totals" where the route
    answers any actor's to the DM and the agent.
  - No test would catch `Derived` being computed before the access check
    in `handleDerived`. The order is right at `75bee5c`; only timing would
    show the other.
- **The QA briefs** named go-arch-lint and semgrep and did not name
  `check:no-pack`. Run 1 was red on an identifier QA had not been told the
  gate refuses.

## Code comments this report makes unnecessary

None is named. The arc's comments under `internal/`, `cmd/` and
`client/src` were held to rule 10 by `check:comments` and each reading
review; the ledger, `tools/comment-ceilings.txt`, was written once, in
`c52eab7`, and only lowers. The history a comment might have carried, the
first walk for rings, the first order of `SheetKeyFault`'s answers and the
key string in the panel's read, is under "Decisions that changed after
sign-off".

## Corrected after the specifications were written

The reading review of the specifications found one more row of this ticket
false as worded, and this report names that row above as live.

- **VTT-1186 is withdrawn for VTT-1220.** VTT-1186 said a refused use names
  "the missing key". A derived value absent because a part cannot be
  evaluated has no missing key, and the row's own test,
  `TestAUseReadingAnAbsentDerivedValueIsRefusedNamingWhatIsMissing`, holds
  such cases; the row also named the actor for a roll or a vs only, where
  the code names it wherever the read is. VTT-1220 says what `reading.absent`
  does: the actor, the derived property and why it has no value. Wherever
  this report cites VTT-1186, VTT-1220 is the row that now carries the rule.
- **Three files changed after the gate's green run on `75bee5c`**, in
  comments alone: the `VTT-` citations in comments of `internal/rules/resolve.go`,
  `internal/rules/derived_in_use_test.go` and
  `internal/rules/qa_derived_in_use_test.go` name VTT-1220. `task check` was
  not run again for them; the pre-commit hook runs on the commit that
  carries them, and pre-push on its push.
- **The specifications follow this report** and are in the commit after it:
  SPEC-029 is new, and SPEC-011, SPEC-012, SPEC-013, SPEC-018, SPEC-022,
  SPEC-024, SPEC-025, SPEC-027 and SPEC-028 changed. Writing them found
  sentences in SPEC-013, SPEC-027 and SPEC-028 that this work had made
  false, and SPEC-018's list of what reaches every participant lacking a
  part's name and expression; the lists above name none of them.
