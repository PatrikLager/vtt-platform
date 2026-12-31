# A chart is read as data by whoever its ruleset lets

## The problem

`GET /api/ruleset` answers a chart with its `id`, `name` and `description`
and with nothing else. `handleRuleset` in `internal/gateway/metadata.go`
fills `chartJSON` from those three fields of `rules.Chart`, for every role
alike, and `get_ruleset` in `internal/mcp/ruleset_tool.go` relays that
answer. A chart's keys, its rows and its answers are served by no route:
`rules.Chart` keeps its rows in the unexported `chartRows`, which `Lookup`
alone reads, and what the DM and the agent know of them is what a ruleset's
`guide.md` happens to say. A player and a spectator are told nothing.

Principle 35 of `docs/blueprint.md` says every table in a ruleset can be
fetched through the interface as data, by whoever may see it. SPEC-034
records that a chart meets it in part. Two things are missing: the data,
and a way for a ruleset to say who may see it. A ruleset cannot state today
that one chart is the players' to read, as a chart of what a weapon does by
its wielder's size is, and another the DM's alone, as a chart of what
wanders the corridors is. `chartJSON` in `internal/rules/chart.go` has no
field for it.

**How MapTool does it (rule 9).** `LookupTable` in
`~/dev/RPTool/maptool/src/main/java/net/rptools/maptool/model/LookupTable.java`
holds a `visible` flag per table, set by the GM, that says whether players
see the table. That is borrowed: who reads a chart is stated per chart.
Two things are not borrowed. `visible` defaults to true, and this platform
gives a ruleset no automatic default, so a chart states it or does not
load. And MapTool sends every client every table and hides one in the
interface; here a chart's rows that a participant may not read are not
sent to them (SPEC-016's premise).

**The owner's ruling, 2026-12-30.** The ruleset states, per chart, whether
players may read its rows. The DM and the agent read every chart whole.

## Done looks like

Every test named in items 1 to 6 is new and fails on today's tree, because
none of the fields exists. Item 7's three tests exist and gain what they
hold. Item 8 is a guard that is green today and stays green.

1. **A chart states who reads it, or does not load.** A chart file holds
   `"visibility"`, one of `"seen"` and `"dm"`: the words ADR-012 §2 gives a
   visibility, without `owner`, which a chart has none of. A chart with no
   `visibility`, with `null`, and with any other word is refused at load by
   an error naming the file and the field, in the loader's own words. One
   of another JSON type is refused by the strict decode, as every other
   mistyped field of a chart is.
   `TestAChartStatesItsVisibilityOrIsRefused` in
   `internal/rules/chart_test.go`.
2. **The format version is `"6"`.** A ruleset that writes `"5"` is refused
   with a text that says what `"6"` holds. `TestLoadReadsFormatVersionSix`
   in `internal/rules/ruleset_version_test.go`, in place of
   `TestLoadReadsFormatVersionFive`.
3. **The DM and the agent are answered every chart whole.** For each of
   the two roles, `GET /api/ruleset` answers every chart in the shape its
   file is written in: `visibility`; `keys`, each with its `name` and one
   of `number`, `category` and `words`; `answer`, with `word` and
   `numbers`; and `rows` as the file writes them, each row's `up_to` or
   `is`, the open last row with neither, the nested `answers` of a chart of
   two keys, and each answer's word and its numbers as the expressions the
   file wrote.
   `TestTheDMAndTheAgentAreAnsweredEveryChartWhole` in
   `internal/gateway`, over a chart seen and a chart the DM's.
4. **A player and a spectator are answered a seen chart whole and a DM's
   chart by name.** For each of the two roles the answer holds a seen chart
   exactly as the DM's does, and a chart of visibility `dm` with its `id`,
   `name`, `description` and `visibility` and with `keys`, `answer` and
   `rows` absent.
   `TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart` in
   `internal/gateway`. Its fixture's DM chart is keyed by a number and by
   words of its own, and writes key names, bounds, answer words and number
   expressions that no other field of the ruleset holds; the test asserts
   that none of them occurs in the body and that the seen chart's rows
   do.
5. **What is served is what is looked up.** A reader written in the test
   answers from the served rows alone, working an answer's number out of
   its served expression and the key's value. For the shipped `shoving` and for
   fixture charts that between them hold a chart of one key, a key of the
   chart's own words and rows written with `is`, it gives the answer
   `(*Chart).Lookup` gives at every bound of a number key, one past each
   and beyond the last, for every value of every other key.
   `TestTheServedRowsAnswerAsTheChartDoes` in `internal/gateway`.
6. **The tool says it.** `getRulesetDescription` says what a chart is
   answered with and for whom.
   `TestGetRulesetSaysWhoReadsAChartsRows` in `internal/mcp`.
7. **The shipped rulesets state it.** The chart
   `rulesets/tavern-brawl/charts/shoving.json` states
   `"visibility": "seen"`, both shipped guides say how a chart states who
   reads it, and of the test rulesets under `internal/rules/testdata` one
   chart states `"seen"` and one `"dm"`.
   `TestShippedGuidesSayHowACategoryAndAChartAreWritten` holds the new
   sentence in both guides, and
   `TestTheGuideCheckSeesAChartSentenceDropped` sees it dropped;
   `TestQACHBothShippedGuidesSayHowTheFormsAreWritten`, which reads both
   guides and the format version, moves with them.
8. **The client still names a lookup.** `ChartDef` in
   `client/src/metadata.ts` holds the new fields as optional, and
   `client/test/category.test.ts` still names a lookup from a chart
   answered by name alone.
9. `task check` exits 0.

## Rules this puts on the system

- A chart states its visibility, `seen` or `dm`, or its ruleset does not
  load.
- `GET /api/ruleset` answers the DM and the agent every chart with its
  keys, the shape of its answer and its rows.
- `GET /api/ruleset` answers a player and a spectator the keys, the answer
  shape and the rows of a seen chart, and of a DM's chart nothing beyond
  its id, name, description and visibility.
- The rows served of a chart answer every combination of its keys' values
  as a lookup of it does.

Two rows of `docs/requirements.md` are made false as worded and are
withdrawn for successors. VTT-1428 states the format version as `"5"`. VTT-1413
says a chart loads when it holds its keys and answers, which no longer
suffices; its successor carries the first rule above.

## What it touches

In the order they change:

1. `internal/rules`: `load.go` (`formatVersion`, `formatVersionWant`),
   `schema/ruleset.schema.json`, and every test ruleset, fixture and test
   string that writes a ruleset's `format_version`, under
   `internal/rules`, `internal/gateway`, `internal/adventure` and
   `cmd/vtt`. Five test files enumerate versions or hold the refusal text
   and are edited by hand: `ruleset_version_test.go`,
   `qa_charts_format_test.go`, `qa_property_format_test.go`,
   `property_test.go` and `load_test.go`. The `format_version` of a map,
   an adventure, an art sidecar and a campaign's configuration is another
   format's and is not touched.
2. `internal/rules`: `chart.go` (`chartJSON`, `chartLoader`, and the rows
   kept as written), `format.go` (`Chart`), `schema/chart.schema.json`,
   and every chart a test or a fixture writes, among them
   `testdata/valid/charts/tiering.json` and
   `testdata/proving-grounds/charts/standing.json`.
3. `internal/gateway/metadata.go` (`chartJSON`, `handleRuleset`), which
   judges a participant by `runsTheTable` in `internal/gateway/grantee.go`,
   and `internal/gateway/category_route_test.go`, whose
   `TestRulesetEndpointGivesACategoryItsValues` compares the charts
   served.
4. `internal/mcp/ruleset_tool.go` (`getRulesetDescription`). `get_ruleset`
   is registered in Go and is not in `cmd/vtt/tools.json`.
5. `client/src/metadata.ts` (`ChartDef`) and the built `cmd/vtt/webdist`.
6. `rulesets/tavern-brawl` (`ruleset.json`, `charts/shoving.json`,
   `guide.md`) and `rulesets/dnd45e-minimal` (`ruleset.json`, `guide.md`),
   with `internal/rules/conformance/shipped_guides_say_how_a_chart_test.go`.

This crosses more than two components. It is one rule seen from the file
to the route, and its parts have no use apart.

## Specifications this moves

docs/specifications/012-the-read-surface.md
docs/specifications/024-a-ruleset-declares-its-properties.md
docs/specifications/027-a-rulesets-catalogue-holds-entries-of-its-forms.md
docs/specifications/034-a-rulesets-charts-answer-a-lookup-by-their-keys.md

## What this is NOT for

- Showing a chart in the browser client. A person at the table reads a
  seen chart's rows through the interface and not on a panel; where a
  chart is shown, and how a chart of two keys is drawn, is a ticket of its
  own.
- What a log is sent of one lookup. A use that looks a DM's chart up
  still sends a player the lookup it made, by SPEC-016's rule over its
  keys' operands, and an `outcome` may still state its word. One answer is
  not the chart.
- Hiding a chart's name or description. They go to every role, because a
  lookup in a participant's log is named by them.
- Changing who reads a chart during play. Visibility is the ruleset's, read
  at load.
- Visibility for any other part of a ruleset. ADR-012 §2 gives one to a
  property and a form; neither is built here.
- The client's stored mutation report. `client/src` is among its inputs, so
  it goes out of date and `task check` judges nothing of it until the owner
  asks for the full run.

## What could not be established

- Whether a ruleset kept outside the repository writes format `"5"`. One
  that does stops loading and is rewritten by hand.
