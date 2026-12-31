# Plan: a chart is read as data by whoever its ruleset lets

- **Ticket:**
  `docs/superpowers/specs/2026-12-30-a-chart-is-read-as-data-by-whoever-its-ruleset-lets-design.md`.
- **Base:** `5eaceb5`. **Branch:** `feat/chart-rows-as-data`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** returned once, then passes with gaps, read by an agent that did
  not write the ticket, under the dev-cycle `verify-ticket` skill.
- **Run:** `go test -run 'TestLoadReadsFormatVersionFive$' ./internal/rules/`,
  which passes on the base. **Not run:** `go build`, `task check`,
  `task build:client`, `requirement-id`, any mutation tool. Every other
  statement about the tree below was read or searched for.
- **The owner's word:** the ruling of 2026-12-30 stands in the ticket's "The
  problem" and is not reopened. The spellings below are the plan's and wait
  for his sign-off; the preferences are marked and listed under "For the
  owner".

## The verdict

The first reading returned the ticket for three failures, each found by
command. The writer revised it, and the second reading checked those three and
nothing else, as the skill has it.

- **F1, fixed.** The ticket said `cmd/vtt/tools.json` carries
  `getRulesetDescription`. `get_ruleset` is registered in Go, and
  `TestQARRGetRulesetIsListedAndTakesNoArguments` in
  `cmd/vtt/qa_get_ruleset_test.go` fails if the manifest names it. The ticket
  now says so and lists neither `tools.json` nor `tools/toolgen`.
- **F2, fixed.** `rulesets/dnd45e-minimal/guide.md` and
  `internal/rules/schema/ruleset.schema.json` must change and were unlisted.
  Both are listed.
- **F3, fixed.** Item 8 named no test and was true already. It is now stated as
  a guard that stays green, over `client/test/category.test.ts`.

How each check was settled on the first reading:

- **1. Paths and symbols:** by command. Every path exists and every symbol
  resolves where named. Of the tests named as new, none exists;
  `TestLoadReadsFormatVersionFive` exists and passes.
- **2. Done is an observation:** by command, then reading. Items 1 to 6 name
  tests that cannot pass today; item 7's three tests exist and gain what they
  hold.
- **3. Rules are breakable:** by reading. Each of the four rules has an item's
  test behind it.
- **4. Scope:** by command, then reading. The counts are under D1 and D4.
- **5. Recorded decisions:** by reading SPEC-012, SPEC-013, SPEC-016, SPEC-024,
  SPEC-034 and ADR-012 §2 and §4. Nothing is overturned silently. SPEC-012 and
  SPEC-034 say a chart's rows are served by no route, and both are named as
  moved. Nothing in SPEC-012, SPEC-013 or SPEC-016 withholds a ruleset's data
  from a spectator: conditions, properties, the catalogue and the charts are
  every role's already.
- **6. Specifications moved:** by command, then reading. The section is
  present and its three paths resolve. A search of every specification for
  `chart`, `format_version`, `"5"`, `chartJSON`, `ChartDef` and `get_ruleset`
  found none unnamed. The reading review later found one: SPEC-027 cites
  VTT-1413, and the ticket names it since.

Gaps that travel into the plan:

- **G1.** `encoding/json` is believed to compact a `json.RawMessage` when it
  encodes one. It was not run. Task 4's tests compare decoded values, so they
  hold either way.
- **G2.** Whether `task build:client` changes a byte of `cmd/vtt/webdist` for a
  change of types alone was not established. Task 7 rebuilds regardless.
- **G3.** Which entries of `tools/mutation-equivalents.txt` sit on code of
  `chartLoader.load` or `handleRuleset` that moves was not read. SPEC-020 names
  a mutant by the code it sits on, so an entry on a line that is edited goes
  stale and is seen by the whole run alone.
- **G4.** A ruleset kept outside the repository, the alpha campaign's among
  them, that writes `format_version` `"5"` stops loading. None was looked for.

## Constraints that bind every task

- CLAUDE.md rule 2: no gate is weakened. A row of `tools/comment-ceilings.txt`
  only goes down: `internal/gateway/metadata.go` stands at 8.9,
  `internal/rules/chart.go` at 7.0 and `internal/mcp/ruleset_tool.go` at 0.0,
  so that last file takes no comment at all.
- Rule 3: the protobuf contract is not touched. `GET /api/ruleset` gains
  fields and loses none.
- Rule 4: nothing here changes state; no event is added.
- Rule 5: `visibility`, `seen` and `dm` are words about the form. Fixtures in
  Go keep the neutral words the existing ones use (`golf`, `kilo`, `sierra`,
  `tango`). "Shoving" stands under `rulesets/` alone, and in the tests that
  already read the shipped ruleset.
- Rule 8: prose cites names, never a line number.
- Rule 9: the ticket's "How MapTool does it" is the answer. `LookupTable`
  holds one `visible` flag per table; the per-chart statement is borrowed, its
  default of true and its sending of every table to every client are not.
- Rule 10: a comment added is a warning or a pointer, one line where it can
  be.
- Tests come first, and each new check is seen red by its named break before
  it is trusted. A break is undone by its inverse edit, never by
  `git checkout --`.
- A new Go file that is not a test, in a gated package, is `git add -N`ed
  before the gate runs. The plan adds none; the constraint binds if the
  implementer does.
- After a change under `client/src`, `task build:client` rebuilds
  `cmd/vtt/webdist`, or `check:drift` fails at push.
- Requirement ids are the dispenser's, allocated by `requirement-id` after
  sign-off and never by hand. Until then the rows go by the letters under
  "The requirement rows".
- No name added opens an existing comment or names an existing function:
  `check:doc-owner` reads a comment's first word as its owner. The names under
  D3 and D6 were searched for and collide with nothing.
- One Go test run at a time, started with `/bin/sh`.

## Decisions

Each names what forced it. A decision with no forcing reason is marked a
preference.

**D1. The format is `"6"`.** `formatVersion` becomes `"6"`, and
`formatVersionWant` reads:

    this loader reads format_version "6", which declares every property under
    "properties", a "category" among their types, writes every ability as a
    "targeting" and a "procedure" of steps, keeps its charts under "charts",
    and has each chart state its "visibility"
    (docs/adr/012-the-rules-contract.md)

written as one line. Forced by the ticket's item 2 and the ruling that there
is no backward compatibility. Measured: a search for a ruleset's
`format_version` `"5"` finds 105 tracked files, 68 under `internal/rules`, 21
under `internal/gateway`, 10 under `internal/adventure`, 4 under `cmd/vtt` and
the two shipped manifests. Five test files are not a blind replacement,
because they enumerate versions or hold the refusal's text, and two of them
list `"6"` among the versions refused: `ruleset_version_test.go`,
`qa_charts_format_test.go` (`TestQACHLoadReadsFormatFiveAndRefusesEveryOther`),
`qa_property_format_test.go` (`qaPFTail` and its table of versions),
`property_test.go` and `load_test.go`. The `format_version` of a map, an art
sidecar and a campaign's configuration is the number `1`, and an adventure's
is `"1"`; none is touched.

**D2. The rows served are the file's rows, kept verbatim.** `chartLoader.load`
holds them as `raw.Rows`, a `[]json.RawMessage`, and drops them today. Forced
by two facts. First, the compiled `chartRows` cannot give the file back:
`byBands` and `byValue` both fill the one map `at`, so a row written `up_to`
over an ordered category and rows written `is` are the same afterwards.
Second, an answer's numbers are fields the chart names itself (`"spilled":
"0"`), so a typed row would need a marshaller written by hand, a second writer
of the file's form. The loader already refuses, at every depth, a row holding a
field it does not know, a field twice, and a bound or a word of the wrong
type, so what is kept is exactly what was checked.

**D3. The names in `internal/rules`.** In `format.go`, `Chart` gains
`Visibility string` and `RowsWritten []json.RawMessage`, and the constants
`ChartSeen = "seen"` and `ChartDM = "dm"` stand beside it. In `chart.go`,
`chartJSON` gains `Visibility *string` with the tag `visibility`, a pointer
because nothing of a chart has a default. Forced by the ticket's item 1 for
the words. `RowsWritten` rather than `Rows` is a preference: `rows` is the
compiled field already and a method of `chartLoader`, and one word for two
things in one struct is what the owner's ruling on homonyms is against.

**D4. Where visibility is checked, and in what words.** In
`chartLoader.load`, after `description` and before `keys`, the order a chart's
file writes them. Two refusals, each through `fieldErr` with the field
`visibility`:

- absent or `null`: `must be set, "seen" or "dm": a chart states who reads its
  rows`
- any other word: `must be "seen" or "dm", got "<word>"`, the word written
  with `%q`

A value of another JSON type is `decodeStrict`'s to refuse, as the ticket has
it. Written as two `if`s, never a `switch` (`tools/mutation-scope.md`). Forced
by item 1; the place in the order is a preference, and it costs this: every
chart a test writes that is refused for a later field must state a visibility
or it is refused for this one first. The writers, by search: the three chart
files (`shoving.json`, `tiering.json`, `standing.json`); in
`internal/rules`, `sierraChart`, `oneKeyChart` and one literal in
`chart_test.go`, two helpers in `lookup_test.go`, `qachChart` and the six
literals of the written-wrong table in `qa_charts_chart_test.go`, and the copy
of `shoving` in `qa_charts_format_test.go`; in `internal/rules/conformance`,
`lookup_golden_test.go` and `qa_charts_golden_test.go`; in
`internal/gateway`, the two charts of `category_route_test.go`.
`lookup_internal_test.go` builds a `Chart` in Go and needs nothing.

**D5. The wire shape is the file's shape.** A chart answered whole holds the
fields its file holds, under the file's names. For `shoving`:

    { "id": "shoving", "name": "Shoving",
      "description": "What a shove does, by how hard it lands and how much
                      patron it lands on.",
      "visibility": "seen",
      "keys": [ { "name": "push", "number": true },
                { "name": "build", "category": "build" } ],
      "answer": { "word": true, "numbers": ["spilled"] },
      "rows": [
        { "up_to": 9, "answers": [ { "word": "held", "spilled": "0" } ] },
        { "up_to": 15, "answers": [
            { "up_to": "slight", "word": "sprawled", "spilled": "2" },
            { "word": "held", "spilled": "0" } ] },
        { "answers": [
            { "up_to": "sturdy", "word": "sprawled", "spilled": "$push - 14" },
            { "word": "staggered", "spilled": "1" } ] } ] }

A chart answered by name holds `id`, `name`, `description` and `visibility`,
and `keys`, `answer` and `rows` are absent, not `null` and not `[]`. Forced by
the ticket's items 3 and 4. `up_to` stands in an answer whose other fields are
camelCase; that follows from "as the file writes them" and is said in
SPEC-012. It gives item 3 its strongest test: the chart served, decoded, is
the chart's file, decoded.

**D6. The names in `internal/gateway/metadata.go`.** `chartJSON` gains
`Visibility string` (`visibility`), `Keys []chartKeyJSON` (`keys,omitempty`),
`Answer *chartAnswerJSON` (`answer,omitempty`) and `Rows []json.RawMessage`
(`rows,omitempty`). `chartKeyJSON` holds `Name` (`name`), `Number bool`
(`number,omitempty`), `Category string` (`category,omitempty`) and `Words
[]string` (`words,omitempty`). `chartAnswerJSON` holds `Word bool` (`word`) and
`Numbers []string` (`numbers`), which is `[]` and never `null` for a chart of
no number, as the file writes it. One function builds a chart's answer:
`servedChart(c *rules.Chart, whole bool) chartJSON`. The two type names exist
in `internal/rules` and not in the gateway; `servedChart` exists nowhere.
Forced by D5.

**D7. The cut is the handler's.** In `handleRuleset`, a chart is whole when
`runsTheTable(who.Role) || c.Visibility == rules.ChartSeen`. Forced by three
things: `internal/rules` does not import identity; `abilitiesReadBy` already
judges the same participant by the stored role through `runsTheTable`, and
`roleIn` only tells a player from a spectator, whom the cut treats alike; and
written this way a word the gateway does not know is answered by name, so a
mistake fails closed.

**D8. Which charts state which word.** `shoving` is `seen`, by the ticket's
item 7. Under `internal/rules/testdata`, `tiering` in `valid` is `seen` and
`standing` in `proving-grounds` is `dm`: `standing` is looked up by
`standing-check`, so a use that looks a DM's chart up stays under the
conformance run, and `tiering` is the schema tests' exemplar. In the gateway's
fixture `tiering` stays `seen` and `banding` becomes the DM's chart. A
preference, with those reasons.

**D9. The gateway's fixtures.** `categoryRouteCharts` keeps its two charts and
`TestRulesetEndpointGivesACategoryItsValues` no longer compares `charts`,
which the new tests hold. The new tests use a fixture of their own in a new
test file, `internal/gateway/chart_route_test.go`, with:

- a DM's chart whose key names, bounds, answer words and number expressions
  occur nowhere else in the ruleset, as the ticket's item 4 has it. Its keys
  are a number and words of its own, never a category, whose key a property
  serves. Its bounds are numbers of several digits that no other field
  holds, since a bound of `9` is in a body by accident.
- seen charts that between them hold a chart of one key, a key of the chart's
  own words, rows written `is` over a category in no order, and rows written
  `up_to` over an ordered one.

Forced by items 4 and 5.

**D10. The reader in the test.** `TestTheServedRowsAnswerAsTheChartDoes` reads
the body a player is answered, and for each chart walks `rows` with a reader
written in the test: by `up_to` over a number, the first row whose bound is at
least the value, else the open row; by `up_to` over an ordered category, the
same over the places of the values as `properties` serves them; by `is`, the
row that names the value. A number of an answer is an expression's text. The
reader writes each number key's value in place of its `$name` and hands the
text to `rules.Parse` and `rules.Eval` with an empty `EvalContext`: a second
evaluator of expressions is not what is under test, and `Eval` itself reads no
`$name`. That `Eval` computes such a text was not run; if it does not, the
fixture's expressions are kept to a constant and to `$name` plus or minus a
constant, which the reader computes itself. The values tried are every
bound, one past each and one far beyond the last, for every value of every
other key. Forced by item 5.

**D11. The tool's sentence.** In `getRulesetDescription`, the clause
"`charts` (each chart's id, its name and what it is for)" becomes:

    its `charts` (each chart's id, its name, what it is for and its
    `visibility`, `seen` or `dm`; and its `keys`, its `answer` and its `rows`,
    as the chart's file writes them, of every chart for the DM and the agent
    and of a `seen` chart for a player and a spectator, who are answered a
    `dm` chart with all three absent)

`TestGetRulesetSaysWhoReadsAChartsRows` holds `` `visibility` ``, `` `seen`
``, `` `dm` ``, `` `rows` `` and "all three absent" through `listedTool` and
`requireSays`. Forced by item 6.

**D12. The client.** `ChartDef` gains `visibility?: "seen" | "dm"`, `keys?`,
`answer?` and `rows?`, all optional. Forced by the two literals of three
fields in `client/test/app.test.ts` and `client/test/category.test.ts`, which
must still typecheck, and by item 8. Nothing reads the new fields.

**D13. The guides.** Each shipped guide gains one paragraph in "Categories and
charts" that holds `` `visibility` ``, `` `"seen"` `` and `` `"dm"` `` and says
who is answered a chart's rows, and its example of `shoving` states
`"visibility": "seen"`. `guideWordSentences` gains `{"who reads a chart's
rows", ...}` with those three words, and
`TestTheGuideCheckSeesAChartSentenceDropped` gains the drop of
`` `visibility` ``. The backticked word stands in that one paragraph of each
guide, so that the drop removes the sentence and nothing else holds it up.
Forced by item 7.

**D14. The register.** Two rows are withdrawn, by the ticket: VTT-1428 and
VTT-1413. VTT-1425 stays: it says `charts` answers each chart's id, name and
description, which is still true, and only what its test expects changes
(D9). `TestRulesetEndpointGivesACategoryItsValues` stays cited by it for the
properties and the catalogue. Forced by a reading of each row against the
change.

## The requirement rows

Ids are the dispenser's, allocated after sign-off. Each row keeps its letter
until then.

- **VTT-1431 (A), succeeds VTT-1428.** A `ruleset.json` whose `format_version`
  is not `"6"` is refused when it loads, by an error naming the file, the field
  and the value and saying what format `"6"` holds. Goes red:
  `TestLoadReadsFormatVersionSix`, and the six other tests VTT-1428 cites,
  rewritten for `"6"`.
- **VTT-1432 (B), succeeds VTT-1413.** A chart loads when it states its
  visibility, `seen` or `dm`, and holds one or two keys, each a number, a
  declared category or words of its own, and one answer for every combination of
  their values, each holding exactly the word and the numbers the chart states;
  its id is no other chart's, entry's, ability's or condition's. Goes red:
  `TestAChartStatesItsVisibilityOrIsRefused`, and the tests VTT-1413 cites.
- **VTT-1433 (C).** `GET /api/ruleset` answers the DM and the agent every chart
  with its visibility, its keys, the shape of its answer and its rows as its
  file writes them. Goes red: `TestTheDMAndTheAgentAreAnsweredEveryChartWhole`.
- **VTT-1434 (D).** `GET /api/ruleset` answers a player and a spectator the
  keys, the answer shape and the rows of a `seen` chart, and of a `dm` chart its
  id, name, description and visibility alone. Goes red:
  `TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart`.
- **VTT-1435 (E).** The rows served of a chart answer every combination of its
  keys' values as a lookup of it does. Goes red:
  `TestTheServedRowsAnswerAsTheChartDoes`.

**Withdrawn:** VTT-1428, false once the format is `"6"`, succeeded by A.
VTT-1413, false as worded once a chart that holds its keys and answers and no
visibility does not load, succeeded by B.

## Tasks

In dependency order. Each new check is seen red by the named break before it
is trusted.

### Task 0: sign-off, the ids

The owner signs the plan and rules the points under "For the owner".
`requirement-id` allocates five ids, and the letters here and in the tests are
replaced. Files: this plan.

### Task 1: the format version and every fixture (D1; item 2)

Files: `internal/rules/load.go` (`formatVersion`, `formatVersionWant`, and the
two comments that cite VTT-1428), `internal/rules/schema/ruleset.schema.json`
(the enum and its description), every file the search of D1 finds, and the
five test files of D1 by hand.

Tests first: `TestLoadReadsFormatVersionSix` in
`internal/rules/ruleset_version_test.go` replaces
`TestLoadReadsFormatVersionFive`: `"6"` loads, and `"5"` is refused in the
exact words of D1. `TestQACHLoadReadsFormatFiveAndRefusesEveryOther` is
renamed for six, with `"5"` among the refused and `"6"` out of them; the table
in `qa_property_format_test.go` likewise.

True when done: the tests of `internal/rules`, `internal/gateway`,
`internal/adventure` and `cmd/vtt` pass as before with every ruleset at
`"6"`; `TestSchemaFormatVersionEnumMatchesLoader` passes; and a search for a
ruleset's `format_version` `"5"` over `*.go` and `*.json` finds the refused
example alone. Break: `formatVersion` back to `"5"`, and the new test goes
red.

### Task 2: a chart states its visibility (D3, D4, D8; items 1 and 7 in part)

Files: `internal/rules/chart.go` (`chartJSON`, `chartLoader.load`),
`internal/rules/format.go` (`Chart.Visibility`, `ChartSeen`, `ChartDM`),
`internal/rules/schema/chart.schema.json` (`visibility` among `required` and
`properties`, an enum of the two words, and the description), the three chart
files, and every writer of a chart D4 lists.

Tests first: `TestAChartStatesItsVisibilityOrIsRefused` in
`internal/rules/chart_test.go`, through `loadChart` and `refuseChart`: each of
the two words loads and is what `Chart.Visibility` holds; a chart with no
`visibility` and one with `null` are refused in the first words of D4; one
with `"public"`, one with `""` and one with `"Seen"` in the second; one with
`true` is refused by an error that names the file.

True when done: every existing test of charts passes with a visibility
stated; `TestSchemaPropertiesCoverFixtureFields` and
`TestSchemaRequiredFieldsMatchLoaderEnforcement` pass over `tiering.json`;
both shipped rulesets load. Breaks, each alone: remove the refusal of an
absent visibility; remove the refusal of another word; each goes red in the
new test.

### Task 3: the rows are kept as written (D2, D3)

Files: `internal/rules/chart.go` (`chartLoader.load`),
`internal/rules/format.go` (`Chart.RowsWritten`).

Tests first: in `TestAChartStatesItsVisibilityOrIsRefused`'s file, a check in
`TestAChartLoadsWithItsKeysAndAnswers` that `RowsWritten` of `sierraChart`,
decoded, is the `rows` the chart was written with.

True when done: that check passes, and `Lookup` is unchanged. Break: keep
`raw.Rows[:1]`, and it goes red.

### Task 4: the route (D5, D6, D7, D9, D10; items 3, 4 and 5)

Files: `internal/gateway/metadata.go` (`chartJSON`, `chartKeyJSON`,
`chartAnswerJSON`, `servedChart`, `handleRuleset`),
`internal/gateway/chart_route_test.go` (new, a test file),
`internal/gateway/category_route_test.go` (D9).

Tests first, over `qaRRStart` and `qaRRRoles`:

- `TestTheDMAndTheAgentAreAnsweredEveryChartWhole`: for the DM and the agent,
  each chart of the fixture, the DM's among them, decoded, is its file,
  decoded.
- `TestAPlayerAndASpectatorAreAnsweredNoRowOfADMsChart`: for a player and a
  spectator, each seen chart is its file; the DM's chart holds exactly `id`,
  `name`, `description` and `visibility`; and no key name, bound, answer word
  or number expression of the DM's chart occurs in the body.
- `TestTheServedRowsAnswerAsTheChartDoes`: D10, over the fixture's seen charts
  and over `shoving` from `../../rulesets/tavern-brawl`.

True when done: the three pass, `TestNoChartsAreAnEmptyListForEveryRole`
passes unchanged, and the charts are still sorted by id. Breaks, each alone:
`servedChart` called with `true` for everyone, and the second test goes red;
the `==` of the cut made `!=`, and the second goes red on the seen charts;
`Rows` left out of `servedChart`, and the first goes red; `c.RowsWritten[:1]`
served, and the third goes red.

### Task 5: the tool (D11; item 6)

Files: `internal/mcp/ruleset_tool.go`, and a test in `internal/mcp`, beside
`listedTool` and `requireSays` in `derived_tool_test.go`.

Tests first: `TestGetRulesetSaysWhoReadsAChartsRows`.

True when done: it passes, and `cmd/vtt/tools.json` is unchanged. Break:
"all three absent" struck from the sentence, and it goes red.

### Task 6: the guides (D13; item 7)

Files: `rulesets/tavern-brawl/guide.md`, `rulesets/dnd45e-minimal/guide.md`,
`internal/rules/conformance/shipped_guides_say_how_a_chart_test.go`, and
`internal/rules/qa_charts_format_test.go`
(`TestQACHBothShippedGuidesSayHowTheFormsAreWritten`'s list, and the copy of
`shoving` if Task 2 left it differing from the guides' example).

Tests first: the new entry of `guideWordSentences` and the new drop in
`TestTheGuideCheckSeesAChartSentenceDropped`, red against both guides until
the paragraph is written.

True when done: both conformance tests pass for both shipped rulesets, and
each guide's example of `shoving` is the file `shoving.json` holds, field for
field.

### Task 7: the client (D12; item 8)

Files: `client/src/metadata.ts` (`ChartDef`), `cmd/vtt/webdist` by
`task build:client`.

True when done: `task build:client` and the client's typecheck pass, and
"a lookup is shown with its chart and its answer" in
`client/test/category.test.ts` passes unchanged. No test is new: the fields
are types and nothing reads them.

### Task 8: the register, the specifications, the report, the gate

Files: `docs/requirements.md` (rows A to E and VTT-1436 to VTT-1438, VTT-1428
and VTT-1413 withdrawn, VTT-1425's tests as D14 has them),
`docs/specifications/012`, `024`, `027` and `034`
by the `specification` skill, the implementation report under
`docs/reports/`, and `tools/comment-ceilings.txt` by `--write-ledger`, run
last.

What each specification must come to say:

- SPEC-012: what `chartJSON` holds, the cut and where it is made, that
  `keys`, `answer` and `rows` are absent and not `[]` for a chart answered by
  name, that `rows` keeps the file's `up_to`, and what `get_ruleset`'s
  description says of a chart.
- SPEC-024: the format version `"6"`, in the three places it states `"5"`,
  and what `formatVersionWant` says.
- SPEC-027: VTT-1432 in place of VTT-1413, in the two places it cites it.
- SPEC-034: a chart's `visibility` and its two refusals, the refusal of a
  field written twice or spelled otherwise (VTT-1436), `RowsWritten`, the
  "Principles served" paragraph, whose claim that rows are served by no route
  is now false, and the limit that says the same.

True when done: the review record matches the tree, `task check` exits 0 with
`go clean -cache` before and after, and the report states each "Done looks
like" item with what shows it.

## What the mutation gate asks

`check:mutation` mutates the changed lines of gated packages; the implementer
confirms in `tools/mutation-scope.md` which of `internal/rules`,
`internal/gateway` and `internal/mcp` are gated.

- The two refusals of D4 are `if`s. `ChartSeen` and `ChartDM` each need a
  chart that loads with it, and a third word a chart refused for it, or a
  `!=` survives as `==`.
- The cut of D7 is one line with `||` and `==`. The DM reading the DM's chart
  whole kills `&&`; a player reading a seen chart whole kills `!=`.
- `chartAnswerJSON.Numbers` is made `[]` for a chart of no number. The
  fixture needs such a chart, compared whole against its file, or the line
  that makes it so survives.
- The sort of `out.Charts` is untouched, and the fixture keeps its files out
  of id order.

## For the owner

- **The place of the check** (D4): after `description`. Any place works; this
  one costs the edits D4 lists.
- **`RowsWritten`** (D3), over `Rows`.
- **`standing` is the DM's chart** (D8), over `tiering`.
- **`up_to` in a camelCase answer** (D5): it follows from the ticket's "as the
  file writes them", and the catalogue beside it is served in a compiled form
  under `perValue`. Said here so that it is ruled once.
- **VTT-1425 stays** (D14), with one of its two tests no longer comparing
  charts.

## For Phase 4a

- Read a DM's chart as a player by every route there is, not by
  `GET /api/ruleset` alone: `get_ruleset` as a player's session,
  `/api/ruleset/guide`, and the log of a use that looks the chart up.
- Write a chart whose `visibility` is a word in another case, a number, a
  list and an empty string, and one that states it twice.
- Ask whether a chart's answer changes with its visibility. It must not.

## For Phase 4b

- The guides' new paragraph against `handleRuleset`: who is answered what.
- `getRulesetDescription` against the same.
- Every comment added, against rule 10 and the three ceilings.

## What could not be established

G1 to G4 above, and:

- Whether any test outside the files D4 lists writes a chart through a helper
  the search for `"rows"` and `"keys"` did not find. Task 2 is done when the
  whole of `internal/rules`, `internal/gateway`, `internal/adventure` and
  `cmd/vtt` passes, which finds one if there is.
- Whether `editedGuide` replaces every occurrence of a word or the first. D13
  keeps `` `visibility` `` to one paragraph so that it does not matter.

## What the reviews added

Found by the independent QA and the reading review, and built:

- A chart file that writes a top-level field twice, or under a name spelled
  otherwise than the format spells it, is refused. `encoding/json` takes the
  last of two and matches a name whatever its case, so a file reading `"dm"`
  could load as `"seen"`. That is a third and a fourth refusal beside D4's
  two, and VTT-1436.
- VTT-1437: a lookup answers the same whichever visibility its chart states.
- VTT-1438: what `get_ruleset`'s description says of a chart, which
  `TestGetRulesetSaysWhoReadsAChartsRows` holds, in place of the two route
  rows D11's test first cited.
- VTT-1425 gains the two tests of `chart_route_test.go` as evidence, since
  `TestRulesetEndpointGivesACategoryItsValues` no longer compares charts.
- Task 8 moves SPEC-027 with the other three.
