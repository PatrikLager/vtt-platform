# Report: a chart is read as data by whoever its ruleset lets

The ticket is
`docs/superpowers/specs/2026-12-30-a-chart-is-read-as-data-by-whoever-its-ruleset-lets-design.md`
and its plan
`docs/superpowers/plans/2026-12-30-a-chart-is-read-as-data-by-whoever-its-ruleset-lets.md`.
The work is one code commit on `5eaceb5`, `ecd88ee`, and every name below is
found in its tree, but for the two tests item 2 says were replaced and
renamed, which stand in `5eaceb5`. It changed 131 files, about a hundred of
them a ruleset fixture or a test string moved to `format_version` `"6"`. `task
check` passed on `ecd88ee`, its mutation step leaving no mutant alive on the
lines the branch changed in `internal/rules`, `internal/gateway` and
`internal/mcp`.

## Done looks like

The ticket's items, in its numbering.

1. `[x]` `TestAChartStatesItsVisibilityOrIsRefused` in
   `internal/rules/chart_test.go`, and QA's
   `TestQACVAChartHoldsTheVisibilityItStates`,
   `TestQACVAChartWithNoVisibilityIsRefused` and
   `TestQACVAVisibilityOfAnotherTypeIsRefused` in
   `internal/rules/qa_chart_visibility_test.go`.
2. `[x]` `TestLoadReadsFormatVersionSix` in
   `internal/rules/ruleset_version_test.go`, and QA's
   `TestQACVFormatFiveIsRefusedInTheWordsOfSix` and
   `TestQACVEveryOtherFormatIsRefused`. `TestLoadReadsFormatVersionSix`
   replaces `TestLoadReadsFormatVersionFive`, and
   `TestQACHLoadReadsFormatFiveAndRefusesEveryOther` is renamed
   `TestQACHLoadReadsFormatSixAndRefusesEveryOther`.
3. `[x]` `TestTheDMAndTheAgentAreAnsweredEveryChartWhole` in
   `internal/gateway/chart_route_test.go`, and QA's
   `TestQACREveryRoleIsAnsweredEachChartAsItsFileOrByName` in
   `internal/gateway/qa_chart_rows_route_test.go`.
4. `[x]` `TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart`, and QA's
   test of that name with the prefix `TestQACR` and its
   `TestQACRTheWordAChartStatesDecidesWhatAPlayerIsAnswered`.
5. `[x]` `TestTheServedRowsAnswerAsTheChartDoes`, and QA's
   `TestQACRTheServedRowsAnswerAsALookupDoes` and
   `TestQACRTheShippedChartsRowsAnswerAsALookupDoes`, each with a reader of
   its own. The first reads an answer's number through `rules.Parse` and
   `rules.Eval`, each `$name` written as its value.
6. `[x]` `TestGetRulesetSaysWhoReadsAChartsRows` in
   `internal/mcp/derived_tool_test.go`.
7. `[x]` `TestShippedGuidesSayHowACategoryAndAChartAreWritten` and
   `TestTheGuideCheckSeesAChartSentenceDropped` in
   `internal/rules/conformance/shipped_guides_say_how_a_chart_test.go`, and
   `TestQACHBothShippedGuidesSayHowTheFormsAreWritten`. `shoving` and
   `tiering` state `seen`; `standing` in `testdata/proving-grounds` states
   `dm`.
8. `[x]` "a lookup is shown with its chart and its answer" in
   `client/test/category.test.ts`, unchanged and green; the client's
   typecheck passes with `ChartDef`'s new fields optional.
9. `[x]` `task check` exited 0 on `ecd88ee`.

## What the rules became

The ticket's four rules, the format version's row, which the ticket
withdraws for a successor, and three rows the reviews added.

- A chart states its visibility or does not load: VTT-1432, which succeeds
  VTT-1413 and carries its text.
- The DM and the agent are answered every chart whole: VTT-1433.
- A player and a spectator are answered a seen chart whole and a DM's chart
  by name: VTT-1434.
- The rows served answer as a lookup does: VTT-1435.
- The format version is `"6"`: VTT-1431, which succeeds VTT-1428. The same
  rule with a new value.
- A chart file writes each top-level field once and as the format spells
  it: VTT-1436. Added after QA's finding 1 and the reading review.
- A lookup answers the same whichever visibility its chart states:
  VTT-1437. It was held by a QA test with no row behind it.
- What `get_ruleset`'s description says of a chart: VTT-1438. Its test
  first cited the two route rows, which a description cannot hold.

VTT-1425 is kept. Its test `TestRulesetEndpointGivesACategoryItsValues` no
longer compares charts, and the two tests of `chart_route_test.go` are
cited by it for a chart's id, name and description.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| The words `public` and `secret` (the ticket as first written) | `seen` and `dm` | ADR-012 §2 already gives a visibility the words `seen`, `owner` and `dm`; a second pair for the same thing would be two vocabularies. Changed in the ticket before the plan was written. |
| Two refusals of a chart's visibility (plan D4) | Two more: a top-level field written twice, and one spelled otherwise | `encoding/json` takes the last of a field written twice and matches a field's name whatever its case, so a file that read `"dm"` could load as `"seen"`. |
| `cmd/vtt/tools.json` carries the tool's sentence (the ticket as first written) | Not touched | `get_ruleset` is registered in Go and is not in the manifest; the verification found it. |
| `TestGetRulesetSaysWhoReadsAChartsRows` under the route's rows | Under a row of its own, VTT-1438 | It reads a description and stays green if the route leaks. |
| The break "remove the refusal of an absent visibility" (plan Task 2) | "read an absent visibility as seen" | Removing the refusal dereferences nil, and a panic shows less than an assertion. |
| `cmd/vtt/webdist` rebuilt (plan Task 7) | No byte changed | `ChartDef`'s new fields are types alone. |
| Five requirement rows (plan Task 0) | Eight | The reviews added VTT-1436 to VTT-1438. |

## Deliberate breaks

Each was applied by a script that asserts the old text stands once, writes
the break, asserts it landed, runs the test, and writes the inverse edit.

| Break | Went red |
|---|---|
| `formatVersion` back to `"5"` | `TestLoadReadsFormatVersionSix` |
| An absent visibility read as `seen` | `TestAChartStatesItsVisibilityOrIsRefused` |
| The refusal of another word removed | the same |
| `raw.Rows[:1]` kept as `RowsWritten` | `TestAChartLoadsWithItsKeysAndAnswers` |
| `servedChart` whole for everyone | `TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart` |
| The cut's `==` made `!=` | the same, and `TestTheServedRowsAnswerAsTheChartDoes` by a panic |
| The cut's `\|\|` made `&&` | the three route tests |
| `Rows` left out of `servedChart` | `TestTheDMAndTheAgentAreAnsweredEveryChartWhole` |
| `Numbers` left nil for a chart of no number | the same |
| `RowsWritten[:1]` served | `TestTheServedRowsAnswerAsTheChartDoes` |
| "with all three absent" struck from the tool's sentence | `TestGetRulesetSaysWhoReadsAChartsRows` |
| `` `"dm"` `` struck from a guide's paragraph | `TestShippedGuidesSayHowACategoryAndAChartAreWritten` |
| The spelling check disabled | `TestQACVAFieldSpelledOtherwiseIsRefused` |
| The spelling check's decode made `json.Unmarshal` | the same, on its cases with data after the object |

The refusal of a field written twice was not broken by hand: QA's
`TestQACVAVisibilityWrittenTwiceIsRefused` was red before the refusal
existed.

## QA adjudications

The independent QA was given the ticket and the plan's decisions on words
and shapes, the exported surface of `internal/rules`, and one helper file
of the gateway's tests. It wrote `internal/rules/qa_chart_visibility_test.go`
and `internal/gateway/qa_chart_rows_route_test.go`.

- QA finding 1: spec ambiguity, ruled a defect — a chart that wrote
  `visibility` twice loaded with the last word, so a file reading `"dm"` at
  its top could be served to players — `chartLoader.load` refuses a
  top-level field written twice, and VTT-1436 states it.

QA named these as left undetermined by the ticket, and none was acted on:
that charts are served sorted by id (they are, and VTT-1425's tests hold
it); what a mistyped `visibility` is refused in the words of; lookups of a
number at or below zero.

## What the reading review found

One reviewer, three readings. Four Musts on the first:

- Both guides called a `dm` chart "the DM's and the agent's alone", which
  is false of a log: `cutUse` in `internal/perceive/projection.go` cuts a
  lookup by its keys' operands and reads no visibility. The paragraph now
  says who is answered the chart, and that a log's lookups do not change.
- The ticket said every test of items 1 to 7 was new, and the plan that
  none could pass on the base; item 7's three exist there.
- The plan carried a gap about the ticket that the ticket no longer held.
- VTT-1425 cited tests that no longer held its last clause.

Of its Shoulds: a field's name in another case passed the new duplicate
check and failed open, which the spelling check answers; SPEC-027 cites
VTT-1413 and was not named as moved; four tests were cited by rows they do
not hold; no row stated the refusal of a field written twice, which
VTT-1436 now does; the second read of the chart's file discarded its error.
The second reading found the spelling check skipped for a file with data
after its closing brace, `json.Unmarshal` refusing what a `Decoder` reads;
the third found it closed, over eleven altered charts with six endings
each.

Left as they are: `TestQACRNoGuessedRouteAnswersAPlayerADMsRows` tries
routes it guesses, and was renamed to say so; it has no positive control;
`visibility` is optional in the client's `ChartDef` although the server
always sends it, because two test literals of three fields must typecheck.

## What could not be established

- Whether a ruleset kept outside the repository writes `"5"`. None stands
  under `~/dev/vtt-alpha` by a search for `ruleset.json`.
- Whether the two error returns of `chartLoader.load` after the second read
  and the second decode can be reached. `decodeStrict` has read and decoded
  the same file just before; no test reaches either. The mutation step says
  nothing of them: it does not fail on a line no test covers.
- A chart file that changes between the loader's two reads is judged on
  other bytes than were decoded. Not built against.
- The reviewer saw two paths it did not call findings: `handleUseAbility`
  returns the resolver's error text to a player, which for a number beyond
  an int32 would name a DM's chart's number and its value; and
  `get_ruleset_guide` in `internal/mcp` serves the local guide with no role
  check, as it did before.
- A key inside a `keys` entry or inside `answer` written twice, or in
  another case, still loads with the last one read. What is served of those
  two is the parsed form, so it is what a lookup uses.

## Deliberately left out

By the ticket's "What this is NOT for":

- Showing a chart in the browser client. No ticket holds it yet.
- What a log is sent of one lookup of a DM's chart. It is as SPEC-016 has
  it, and both guides now say so.
- The client's stored mutation report, which measured `77ca400` and is out
  of date; `task check` judged nothing of it and said so.
- Hiding a chart's name or description: they go to every role.
- Changing who reads a chart during play: visibility is read at load.
- Visibility for a property or a form, ADR-012 §2's.
