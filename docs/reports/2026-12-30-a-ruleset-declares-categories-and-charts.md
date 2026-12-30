# Report: a ruleset declares categories and charts, and a step looks a chart up

The ticket is
`docs/superpowers/specs/2026-12-30-a-ruleset-declares-categories-and-charts-design.md`
and its plan
`docs/superpowers/plans/2026-12-30-a-ruleset-declares-categories-and-charts.md`.
The work is two code commits on `a019750`, `49c5bbe` and `e5ca8a6`, and
every name below is found in the tree of `e5ca8a6`, the last of them. Between
them they changed 284 files, most of them a ruleset fixture moved to
`format_version` `"5"` or a client test's actor given its two new maps.
`task check` passed on `e5ca8a6`, its mutation step leaving no mutant alive
in the eight gated packages the branch changed. It had failed on `49c5bbe`, on the
three mutants the second commit answers.

## Done looks like

The ticket's items, in its numbering.

1. `[x]` `TestACategoryPropertyLoadsWithItsValues` in
   `internal/rules/category_test.go`, and QA's
   `TestQACHACategoryWrittenWrongDoesNotLoad`.
2. `[x]` `TestASheetHoldsACategoryByItsValue`, under that one name in
   `internal/gateway/add_actor_category_internal_test.go` for `add_actor`
   and in `internal/adventure/actor_category_test.go` for an actor file; a
   campaign's actors at start by
   `TestACampaignWhoseActorHoldsAWordThatIsNoValueIsNotServed` in
   `cmd/vtt/campaign_category_fit_test.go`.
3. `[x]` `TestAnEntryHoldsACategoryByItsValue`.
4. `[x]` `TestACompareReadsACategory` in `internal/rules/lookup_test.go`,
   its run in `compareRuns` of `lookup_run_test.go`, and QA's
   `TestQACHACompareOverAnOrderedCategoryGoesByTheListAtEachWord`, whose
   category lists its values against their byte order.
5. `[x]` `TestAUseThatReadsACategoryNotHeldIsRefused`.
6. `[x]` `TestAnEntryWritesANumberPerValueOfACategory`.
7. `[x]` `TestASheetHoldsANumberPerValueOfACategory`, in `internal/rules`
   for the read, in `internal/gateway` and `internal/adventure` for the
   sheet; what a seat is sent by `TestACategoryIsSentAsThatActorsNumbersAre`
   in `internal/perceive/category_internal_test.go`; the panel by `a number
   per value is shown beside each value's name` in
   `client/test/category.test.ts`.
8. `[x]` `TestAChartLoadsWithItsKeysAndAnswers` in
   `internal/rules/chart_test.go`.
9. `[x]` `TestAnAnswersNumberIsAnExpressionOfTheKeys`.
10. `[x]` `TestALookupStepBindsTheAnswer`.
11. `[x]` `TestAnExpressionReadsAnAnswersNumber`.
12. `[~]` `TestALookupIsRecordedInTheUse` holds the record as the item
    states it, with one addition the reading review forced: a key given by
    a label records that label as an operand of no scope (see "What the
    reading review found"). The golden comparison is narrower than the
    item's sentence may be read: `compareLookups` in
    `internal/rules/conformance/conformance.go` compares each lookup's
    chart, word and numbers, and no key, operand or target, which is what
    the plan's D22 decided. `TestAGoldenStatingAnotherAnswerFails` holds
    it, and VTT-1420 is worded so.
13. `[x]` `TestACategoryIsSentAsThatActorsNumbersAre`.
14. `[x]` `TestALookupIsCutWithTheValuesItRead` in
    `internal/perceive/ability_cut_internal_test.go`.
15. `[x]` `TestRulesetEndpointGivesACategoryItsValues` in
    `internal/gateway/category_route_test.go`; `a category is shown by the
    name of its value` and `a lookup is shown with its chart and its
    answer` in `client/test/category.test.ts`.
16. `[x]` `TestLoadReadsFormatVersionFive` in
    `internal/rules/ruleset_version_test.go`.
17. `[x]` `TestShippedTavernBrawlLooksAChartUp` and
    `TestShippedGuidesSayHowACategoryAndAChartAreWritten` in
    `internal/rules/conformance`. The ability is `barge`, the chart
    `shoving`, the category `build`, with three goldens: a shove of 18
    against a `sturdy` patron answers `sprawled` and spills 4, the same
    against a `hulking` one answers `staggered` and spills 1, and a shove of
    8 answers `held`.

Still refused, as the ticket asks: `TestQACHAStepTheLoaderDoesNotRunIsStillRefused`.

## What the rules became

| Rule | Requirement |
|---|---|
| A category states whether it is ordered and lists its values | VTT-1405, and VTT-1404, which succeeds VTT-1207 |
| An actor and an entry hold a category only as one of its values | VTT-1406, VTT-1407 (succeeds VTT-995), VTT-1408 (succeeds VTT-999) |
| A category is compared by order only when stated ordered | VTT-1409 |
| A number written per value has a number for every value and is read only with a word | VTT-1408, VTT-1411, VTT-1412 |
| A chart answers every combination of its keys' values | VTT-1413 |
| A number in an answer is computed from the chart's number keys alone | VTT-1414 |
| A lookup by a label loads only when every word it can hold is listed | VTT-1416 |
| A use records each lookup it ran | VTT-1419, VTT-1420 |
| A seat is sent an actor's categories exactly with its numbers | VTT-1423, and VTT-1422, which succeeds VTT-1151 |
| A seat's copy holds a lookup only when no value it read is withheld | VTT-1424, VTT-1430 |
| The engine's code and the contract name no category, value or chart | Refused by the sort: CLAUDE.md rule 5 already, held by the reading review of each change |

Rows the plan added beside the ticket's rules: VTT-1410 (a read of what a
sheet does not hold refuses the use), VTT-1415 (ten step words, succeeds
VTT-1318), VTT-1417 (an expression reads an answer), VTT-1418 (no word read
in a `default_max_expr` or a threshold), VTT-1421 (both folds bound the new
keys and words), VTT-1425 (the endpoint), VTT-1426 and VTT-1427 (the panel
and the Events line), VTT-1428 (format `"5"`, succeeds VTT-1374), VTT-1429
(the shipped ability).

## Deviations

| Intended | What happened | Why |
|---|---|---|
| A key given by a label holds no operand (D15) | It holds one of no scope, the label in `word` | The reading review showed a player was sent a lookup keyed by a label a withheld `compare` of the target's category had bound |
| No new rule in `operandWithheld` (D15) | `Operand` gained `word_scope = 7`, and an operand is withheld when its own scope or that one would be; VTT-1430 | The reading review showed `@item.die[~target.build]` left the item's operand, holding the target's value as its word, in a player's copy |
| An exported answer function of `Chart` (Task 6), first written as `Chart.Answer` | `Chart.Lookup` | `check:doc-owner` reads a comment that opens with a function's name as that function's, and comments in `internal/gateway` open with the word "Answer" |
| VTT-1422 says a party member added again with other categories is a new incarnation | It carries the whole rule VTT-1151 held, with the two maps added | The tests of VTT-1151 hold the whole rule and would have stood under no row |
| Rows D, E, L and Y worded as the plan's table has them | VTT-1407, VTT-1408, VTT-1415 and VTT-1428 reworded to carry everything the rows they succeed held | The reading review: the narrower words dropped refusals the tests still hold |
| "A golden's lookups are compared whole" (row Q) | VTT-1420 says chart, word and numbers | It is what D22 built; "whole" was false of it |
| `internal/adventure/conformance/conformance.go` not touched | Its dump of an added actor gained the two maps | The adventure's golden refuses unknown fields, so an actor's `build` could not be pinned without it |
| `client/src/view/dm.ts` gains a placeholder (Task 11) | Not edited | D19 says the add-actor box names no category, and no test or typecheck asked for it |
| A deliberate break: `apart` does not clone the lookups | It stays green | `apart` restores the whole record by value; the breaks that speak are a rehearsal keeping its lookups and an untaken arm run without `apart`, both red in `TestARehearsedLookupLeavesTheRecordAsItWas` |
| Each test before its code | The run of Task 8 and the client's fold were written before their tests | An error of order; each test was then seen red by restoring the stub or by the break |
| `sum(place, key)` untouched | `summedPlain` refuses a sum over a category or a number written per value | QA: such a sum loaded and read 0 |
| The guide's bare-read example `@soak[~spill]` (D5) | `~build` and `@soak[ale]` | The entry example beside it has a form listing `spill`, and no sheet holds a category a form lists |
| `get_ruleset`'s description untouched | It names categories, numbers per value and charts | The tool text for `add_actor` already sent an agent there for them |
| `unheldRead` in the rules conformance untouched | It answers an error in words where it dereferenced a nil fault | Found while breaking the fixture on purpose; no loadable ruleset reaches it, and `TestAReadNoFixtureSheetHoldsAndNoFormListsIsRefusedInWords` calls it directly |

Refusals the plan did not spell out and the loader has: a chart's number
named `up_to`, `is`, `word` or `answers`; an answer's word that is `usage` or
`effect`; a chart's rows by `up_to` over a key that is no ordered category;
a `targeting.range` naming a category or a number written per value; an
item's category read as a number and its number read as a category; a band
of an entry with a field twice, a field of no band or `up_to` written
`null`. The refusal `an item holds number values only` reads `an item holds
no resource`, since an item now holds a category.

## Deliberate breaks

The commit messages of `49c5bbe` and `e5ca8a6` list the breaks by kind and
the test that spoke. Where one check guards several sites the messages name
the kind once, and each site was broken: `SheetCategoryFault` not asked, in
each of its three callers; each of the four bounds removed from each fold;
each new field dropped from the endpoint. Two things are in neither message:
an untaken arm run without `apart`, red in
`TestARehearsedLookupLeavesTheRecordAsItWas`, and QA's own breaks: its
report counts 134 faults put into the code, each seen red by one of its
tests.

Three mutants outlived the tests of `49c5bbe`, each a boundary no test
stood on: a chart's name of exactly the bound's length, a chart key naming
the property a ruleset declares first, and an adventure's actor file writing
its categories empty against a golden holding no such field. The first
answer to the third was to remove the condition as one that decided nothing,
and the reading review showed that false by running it: such a file then
failed its golden with a refusal whose two sides print alike. The condition
stands, and `TestAnActorFileWritingNoCategoryMatchesAGoldenWithNoField` and
`TestAChartLoadsAtTheEdgesOfWhatItMayName` hold the three.

## QA adjudications

- A `sum(place, key)` over a number written per value, or over a category,
  loads and reads 0: a behaviour defect, fixed by `summedPlain` in
  `internal/rules/load.go`; `TestQACHANumberPerValueIsReadNowhereWithoutAWord`.
- A sheet holding a number per value but no number for the word read
  refuses the use without naming the actor: a specification ambiguity on a
  sheet `SheetCategoryFault` refuses, so one no added actor has. The test
  holds the refusal and that nothing is appended, and no code was written
  (the owner, 2026-10-21, on near-theoretical edges).
- How the first got as far as QA: the plan's D5 holds every `@` read to
  its property's `per`, and a sum names its property with no `@`, so the
  walk that checks reads did not pass it. No gate before QA runs a ruleset
  nobody wrote, so none should have caught it, and
  `docs/verification-debt.md` gains no recipe.

QA's gaps, none of them built on: a category a form lists, read off a sheet
in a step, loads and is refused at each use, where the same read in a
derived part is refused at load; a golden cannot state a lookup's keys; a
chart file's name is not held to its `id`; bands up to a category's last
value leave the open band holding nothing, and load; a refusal names an
actor by its id; an answer's number past 32 bits refuses the use when a
`lookup` step gives it.

## What the reading review found

One reviewer, two readings.

- Two Musts, both a hidden creature's category reaching a player: the
  operand of a number read for a word the target's category gave, and a
  lookup keyed by a label. Fixed as the deviations table says;
  `TestANumberReadForAWordIsCutWithTheScopeTheWordWasReadFrom`,
  `TestANumberReadForACategorysWordRecordsItsScope`, and the label case of
  `TestALookupIsCutWithTheValuesItRead`. The reviewer's probes, a ruleset
  resolved and its use cut for a party of the user alone, sent nothing of
  the target's on the second reading.
- Shoulds: the guides said "the DM alone" where the agent is sent the
  record too; four successor rows and VTT-1420 (above); an entry's band
  accepted a field twice; a chart's refusal named `up_to` where no row
  wrote it; four texts called a chart a lookup; a guide misstated where its
  examples come from.
- The second reading found three nits and no more: tests citing a row and
  missing from its evidence, `up_to` written `null`, and a doc sentence
  that defined a word by itself.
- The rename of `Chart.Answer` to `Chart.Lookup` and the answers to the
  three mutants were read in two further readings, which found the false
  equivalence above and test messages naming the old method.

## What could not be established

- A lookup keyed by a number or a label the procedure bound is in the
  DM's and the agent's logs alone, `barge`'s among them: a player is sent
  the die and the outcome. Two things a player's log can still work out,
  both as `main` already allows for a roll: that a lookup stands in an arm
  shows which arm ran, and an `outcome` states a lookup's word. Left to
  ADR-012 §16's visibility, as the ticket says.
- No test resolves a use through `rules.Resolve` and then cuts it through
  `internal/perceive` for a lookup: `internal/perceive` may not import
  `internal/rules`, so each half is held on its own side, by hand-built
  uses in `internal/perceive`. The reviewer's probe did both, outside the
  tree.
- The key by which `readDerivedIfStale` in `client/src/app.ts` reads an
  actor's derived values again holds the two maps, and no test holds that:
  no event changes them on a standing actor.
- `TestQACreatureAnActorAddedAgainUnderItsIdContinuesItsLog` in
  `internal/gateway` failed once in a run of every package while the
  first stage was being built, and passed alone and in every whole run
  after. It was not looked into.
- The client's stored mutation report is out of date, as `task check`
  says; the client's full mutation run is run when the owner asks.

## Deliberately left out

- An answer carrying effects, conditions or text for the DM; changing a
  category an actor holds; `tags`, `set`, `dice`, `ref` and `text`
  properties; a key shifted by a contribution; a chart whose entries are
  used up. Each is in the ticket's "What this is NOT for", for the effect,
  condition and contribution tickets of ADR-012's second step.
- No shipped ruleset holds a number written per value: `tavern-brawl` has
  no catalogue and the game `dnd45e-minimal` follows does not size a
  weapon's die by its target. It is held on rulesets the tests build.
- The Events line writes a key's value by its key, `side kilo`, where the
  panel writes a value by its name. The line is the DM's and the agent's
  and speaks in the expression's own words.
- These tests are evidence of no row in the register: the three of
  `internal/adventure/conformance/categories_dump_test.go`;
  `TestAGoldensActorHoldsACategoryAndANumberPerValue`,
  `TestACompiledGoldenHoldsALookupAndACategoryCompare`,
  `TestAReadNoFixtureSheetHoldsAndNoFormListsIsRefusedInWords` and the two
  tests of `shipped_guides_say_how_a_chart_test.go` in
  `internal/rules/conformance`;
  `TestTheSmokePassReadsACategoryAndANumberPerValueOffItsFixtureActors`,
  which cites VTT-1066 and is missing from that row's evidence; and the
  client's `an operand says the value a category held and the value a number
  was read for`. No row states what a golden or a dump holds of an actor's
  categories and numbers per value, or that a guide says how a category and
  a chart are written.
