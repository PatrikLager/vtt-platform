# SPEC-034: A ruleset's charts answer a lookup by their keys

## Status

Accepted. Implemented by `internal/rules/chart.go` (`loadCharts`,
`chartLoader`, `chartFields`, `chartRows`, `(*Chart).Lookup`),
`internal/rules/format.go` (`Ruleset.Charts`, `Chart`, `ChartSeen`,
`ChartDM`, `ChartKey`, `KeyValue`, `Answer`, `LookupStep`,
`LookupKey`), `internal/rules/load.go` (`loadManifest`, which reads the charts,
and `checkOneNamespace`), `internal/rules/procedure.go` (`compiler.lookup`,
`compiler.lookupKey`, `compiler.bindAnswer`), `internal/rules/steps.go`
(`LookupStep.run`, `LookupKey.given`), `internal/rules/expr.go`
(`parseLookup`, `parseLookupKey`, `lookedUp`, `lookupKey.given`),
`internal/rules/reads.go` (`declared.lookup`, `lookupKey.fits`,
`wordOutsideAPart`), `internal/rules/schema/chart.schema.json` and
`procedure.schema.json`, and `internal/rules/conformance/conformance.go`
(`compareLookups`, `goldenLookup`, `toStepDump`). Pinned by
`internal/rules/chart_test.go`, `internal/rules/lookup_test.go`,
`internal/rules/lookup_run_test.go`, `internal/rules/lookup_internal_test.go`,
`internal/rules/qa_charts_chart_test.go`,
`internal/rules/qa_charts_lookup_test.go`,
`internal/rules/qa_charts_edges_test.go`,
`internal/rules/qa_charts_format_test.go`,
`internal/rules/qa_chart_visibility_test.go`, `internal/rules/schema_test.go`,
`internal/rules/conformance/lookup_golden_test.go`,
`internal/rules/conformance/shipped_chart_test.go`,
`internal/rules/conformance/shipped_guides_say_how_a_chart_test.go` and
`internal/rules/conformance/qa_charts_golden_test.go`.

A category, its values and its order, a number written per value of one and
the grammar an expression is read in are SPEC-024's; what a sheet holds of
them SPEC-025's and an entry SPEC-027's; a step, a bound name and a label
SPEC-032's; the fields of `AbilityUsed.Lookup` SPEC-007's; what a player or a
spectator is sent of a lookup SPEC-016's; what `GET /api/ruleset` answers of a
chart SPEC-012's.

## Principles served

13, 23, 24, 25, 29 and 35. What a game looks up, by what and with
what result is written in its ruleset: the engine knows a chart, a key and an
answer, and no chart, no value of a key and no word of an answer (23). A
chart is data and no code: an answer's number is an expression of the closed
grammar that reads the chart's own number keys alone, and a lookup gives back
values and does nothing (24). A chart that leaves a combination of its keys'
values without an answer, and a lookup that names what its chart does not
have, are found when the ruleset loads, with the file and the field named
(25, 13). A use's record holds each lookup a step made, with what each key
was given and what that read (29). A chart states who reads it, and is
served as data to whoever that lets: its id, name, description and
visibility to every participant, and its keys, the shape of its answer and
its rows to the DM and the agent, and to a player and a spectator when it
states `seen` (35). The route that serves it is SPEC-012's.

## How it works

**A chart file.** Each `.json` file directly under a ruleset's `charts/` is
one chart; a ruleset with no such directory holds none. `loadManifest` reads
them through `loadCharts` once every property is read, and `Load` keeps them
as `Ruleset.Charts`, keyed by id. A file is decoded strictly, so a field the
form does not have is refused, and holds `id`, `name`, `description`,
`visibility`, `keys`, `answer` and `rows`, the fields `chartFields` lists.
`chartLoader.load` reads the file a second time for what a strict decode
lets through: a top-level field written twice is refused with `is written
twice: a chart holds a field once`, and one under a name spelled otherwise
than `chartFields` spells it, which `encoding/json` would match whatever its
case, with `is not a field of a chart, which holds ` and the seven names
(VTT-1436). The `id` is what a lookup names: it matches
`^[A-Za-z_][A-Za-z0-9_]*$`, since an expression writes it, and is held to the
id bound (SPEC-018). `name` and `description` are the table's words for the
chart and are not empty. Two files of one id do not load, and an id an entry,
an ability or a condition declares is refused by `checkOneNamespace`
(SPEC-027, VTT-1432). Every refusal of a chart file names that file, and,
for a file that is one JSON object, the field.

**Who reads it.** `visibility` is `"seen"` or `"dm"`, the constants
`ChartSeen` and `ChartDM`, and `Chart.Visibility` holds it. It has no
default: an absent `visibility`, or `null`, is refused with `must be set,
"seen" or "dm": a chart states who reads its rows`, and any other word with
`must be "seen" or "dm", got ` and the word quoted; a value of another JSON
type is the strict decode's to refuse (VTT-1432). It decides what
`GET /api/ruleset` answers of the chart and to whom (SPEC-012), and nothing
else: `Lookup` reads no visibility, so a lookup answers the same whichever
word the chart states (VTT-1437), and what a log is sent of a lookup does not
change with it (SPEC-016). `Chart.RowsWritten` keeps `rows` as the file
writes it, for that route to serve.

**Its keys.** `keys` holds one key or two. Each has a `name`, written as an
id is and no other key's, and states exactly one of three kinds
(`chartLoader.key`):

- `"number": true`, a whole number;
- `"category"`, the key of a category property the ruleset declares, whose
  values are the key's values;
- `"words"`, a list of at least one word of the chart's own, each written as
  an id is and once.

A key stating none of them, two of them, `"number": false`, or a `category`
that no property declares or that is no category, does not load.

**What an answer holds.** `answer` states it for the whole chart: `word`,
`true` or `false`, whether an answer holds a word, and `numbers`, the names
of the numbers it holds, `[]` for none. Both are written; a chart whose
answer holds neither a word nor a number does not load. A number's name is
written as an id is, once, and is none of `up_to`, `is`, `word` and `answers`
(`rowWords`), which are the fields of a row.

**Rows.** `rows` is entered by the first key. In a chart of one key each row
holds the answer itself; in a chart of two each row holds `answers`, a list
entered by the second key in the same way, whose rows hold the answers. A
list holds at least one row, and a row holds each field once and no field
that is not its own: `up_to`, `is` or, in an open last row, neither, and
beside it `answers` or the answer's `word` and numbers (`chartLoader.rows`).
How a list is entered depends on its key (`chartLoader.entered`):

- A number key's rows each hold `up_to`, a whole number above the one before
  it, but the last, which holds none and is open (`byNumber`). A row written
  by `is` does not load.
- A key of a category its ruleset states ordered, in a list where no row
  writes `is`, is written the same way over the category's values
  (`byBands`): each row holds `up_to`, a value of the category later in its
  order than the one before reached, and the last row holds none and takes
  every value left.
- Any other list, over a category or over the chart's own words, holds one
  row for each value, naming it by `is` (`byValue`). A value with no row, a
  value given two rows, a word that is no value of the key, and a row holding
  `up_to` beside `is` or in such a list, do not load.

So every combination of the keys' values has exactly one answer when the
chart loads (VTT-1432).

**An answer.** An answer holds `word` exactly when the chart states one, and
one field for each number the chart names, and nothing else. The word is a
label, held to what `checkLabel` holds any label to (SPEC-032), and
`Chart.Labels` keeps every word the chart's answers hold, in the order first
written. A number is written as a string holding an expression
(`chartLoader.number`): it parses in the grammar of SPEC-024 and reads the
chart's number keys, each as `$<key's name>`, and nothing else. One that
holds a die, a sum, a reading or a lookup, reads a reference of any sigil, or
reads a `$name` that is no number key of the chart, does not load, each in
words ending `an answer's number reads the chart's number keys, as $name, and
nothing else` (VTT-1414).

**Looking a chart up.** `(*Chart).Lookup` takes one `KeyValue` for each key,
in the chart's order, a `Number` for a number key and a `Word` for any other,
and answers an `Answer`: the word, and the numbers in the order `Chart.Numbers`
names them. For a number key the row is the first whose `up_to` is at least
the number, and the open last row when none is; for any other key it is the
row of the word (`chartRows.row`). Each number of the answer is then computed
from the number keys' values given. So what lies beyond a chart's last bound
is what the open row's expression gives for the number looked up (VTT-1414).
`Lookup` answers an error for another count of values than the chart has
keys, and for a word that is no value of its key; `Load` lets neither be
written, and a sheet or an entry holds a category only as one of its values
(SPEC-025, SPEC-027). It also answers an error for a number whose expression
cannot be computed for the values given, a division by zero, which `Load`
does not find.

**The `lookup` step.** A step holding `lookup`, the id of a chart, holds
`keys` and `numbers`, both required, and `word` (`stepFields`).
`compiler.lookup` holds it to its chart when an ability runs the step
(VTT-1416):

- `lookup` names a chart of the ruleset.
- `keys` is an object giving every key of the chart, by its name, a string,
  and no other key. What the string is depends on the key
  (`compiler.lookupKey`). A number key is given an expression, held to what
  SPEC-032 holds a step's expression to, that holds no die and no reading. A
  category key is given one category read and nothing beside it, `~caster.key`,
  `~target.key` or `~item.key`, of the key's own category. A key of the
  chart's own words is given the bare name of a label an earlier step on the
  path bound, and every word that label can hold is one the key lists.
- `word` is written exactly when the chart's answers hold a word, and is the
  name the step binds the answer's word to, as a label that can hold every
  word of `Chart.Labels`.
- `numbers` is an object, `{}` for none, from the name of a number of the
  answer to the name the step binds it to, as a number that holds no dice.
  It may take some of the answer's numbers and not others.

A step naming no chart of the ruleset, a key the chart lacks, a key twice or
not at all, a category other than the key's, a label that can hold a word
the key does not list, a `word` the chart does not answer or lacking one it
does, or a number the chart's answers do not hold, does not load. The names
it binds follow the rules of any bound name (SPEC-032): a `branch` on the
word lists exactly the chart's words.

**The step at a use.** `LookupStep.run` gives each key its value in the
chart's order (`LookupKey.given`): the number its expression comes to for the
caster and the lap's target, the value the category read holds, or the word
the label holds. It then looks the chart up, binds the word and the numbers
the step takes, and appends one `Lookup` to the use's record. A category the
actor read does not hold refuses the use, as SPEC-032 states, and so do a
number key's value and a number of the answer outside the 32-bit range, in
the words SPEC-032 states for a total, the step named `lookup "<chart>"` and
the value `key "<name>"` or `number "<name>"`, and so does such a number of
the answer as cannot be computed for the values given.

**The `lookup(...)` read.** An expression reads one number of a chart's
answer as `lookup(<chart>, <number>, <key>: <value>, ...)`: the chart's id,
the name of a number its answers hold, and then every key with its value
(`parseLookup`). A value is told by how it opens (`parseLookupKey`): `~`
opens a category read; an identifier no `(` follows is a word, written as it
is; anything else is an expression. A `lookup(` with no key, or lacking a
`,`, a `:` or its `)`, is refused where the expression parses. `Parse` checks
nothing against a ruleset, and `declared.lookup` then refuses, where the
expression is held to its ruleset (SPEC-024), a chart the ruleset does not
have, as `looks up chart "<id>", which the ruleset does not have`; a number
the chart's answers do not hold; a key given twice, a key the chart lacks and
a key given no value; and a value that is not of its key's kind
(`lookupKey.fits`): a number key takes an expression, a category key a read
of that category, and a key of the chart's own words one of those words
(VTT-1417).

A step's expression and a part of a derived property hold the read, and no
other position does: `wordOutsideAPart` refuses it in a resource's
`default_max_expr` and a threshold's `when` (SPEC-024, VTT-1418),
`chartLoader.number` in an answer's number, and `Eval` evaluates none
(`notEvaluated`). `git grep -n 'lookedUp(' -- internal ':!*_test.go'` finds,
beside its definition, `stepRead.number` and `reader.resolve` and no other.
In a step, `stepRead.number` gives each key its
value through the step's own reads, so what the keys read is noted among the
operands of that expression (SPEC-028), and the read appends no `Lookup`: only
a `lookup` step does. In a part, `reader.resolve` reads the keys from the
holder's own sheet, and the derived value is absent, with its reason, when
the sheet lacks a value a key reads (SPEC-029).

**What a use records.** `LookupStep.run` appends one `Lookup` each time a
`lookup` step runs, and `Resolve` writes them as `AbilityUsed.lookups`, in
the order run (VTT-1419); its fields are SPEC-007's. It records every number
of the answer, whether or not the step took it, and for each key the operands
its value read: a number key's are those its expression read, and a category
key's one operand is the category read, with the value held in `word`. A key
given by a label holds one operand of no scope and no kind,
under the label's name, with the label's word in `word` and no number, as a
read of a bound name is recorded (SPEC-032). A rehearsal's arm not taken
leaves the use's lookups as they were (`apart`,
`TestARehearsedLookupLeavesTheRecordAsItWas`).

**A golden.** A golden's `want_events` states, for an `AbilityUsed`,
`lookups`: each a `chart`, a `word` and `numbers`, by name. `compareLookups`
holds the use's lookups to them always and in the order run, on the chart,
the word and the numbers, so a golden that lists none wants none; it compares
no key, no operand and no target (VTT-1420). `DumpCompiledPower` writes a
`lookup` step with its chart, each key and what it is given, its `word` and
its `numbers`.

**The shipped rulesets.** `rulesets/tavern-brawl` holds one chart, `shoving`,
of two keys, a number and its category `build`, and its ability `barge` looks
it up in a step and branches on the word; its goldens state the lookup of a
use for each word the chart answers (VTT-1429). `rulesets/dnd45e-minimal`
holds no `charts/`. Each guide says how a chart, a `lookup` step and the read
are written (`TestShippedGuidesSayHowACategoryAndAChartAreWritten`).

## Consequences

- A chart gives back values and nothing else. What the game does with an
  answer is written as steps after the lookup: a `branch` on the word, an
  effect that reads a number.
- A chart has one key or two. A result that depends on a third value is two
  charts, or a chart whose answer's number is computed further in a step.
- An answer's number reads no sheet. A number that depends on the caster or
  the target is given to the chart as a number key, or added in the step
  that reads the answer.
- A chart's own words are held by nothing: a key of them is given by a label
  in a step, and by the word written out in an expression. A value an actor
  or an item holds is a category (SPEC-024).
- A category key is written in bands only when its ruleset states the
  category ordered, and a list holding one row written by `is` is written by
  `is` throughout.
- Bands that reach a category's last value before the last row leave the
  open row no value, and the chart loads.
- A chart file's name is not held to its `id`; the id is the one a lookup
  names.
- A key given by a number a step bound, or by a label, is an operand of no
  scope, so its lookup is in the DM's and the agent's logs alone; a player
  is still sent the roll and the outcome (SPEC-016).
- A golden cannot state what a lookup's keys were given: it holds the answer
  and not the way to it.
- A `lookup(...)` read is in no `lookups` of a use. A ruleset that wants a
  lookup shown as one writes the step.
- `GET /api/ruleset` answers each chart's id, name, description and
  visibility to every role, and its keys, answer shape and rows to the DM
  and the agent, and to a player and a spectator when the chart states
  `seen` (SPEC-012).
- A `dm` chart is not hidden from a log. A player or a spectator whose log
  is sent a use is sent its lookup of one unless SPEC-016's cut over its
  keys' operands takes it out, and an `outcome` may state its word.
- A field written twice, or in another case, inside an entry of `keys` or
  inside `answer` is not refused for being so, and the last value written is
  the one read, `null` apart; the duplicate and spelling checks hold a
  chart's top level and, by `chartLoader.rows`, its rows.
- The browser client shows no chart's rows: of a chart it reads the `id` and
  the `name` alone.

## Requirements

VTT-1414, VTT-1416, VTT-1417, VTT-1419, VTT-1420, VTT-1429, VTT-1432,
VTT-1436, VTT-1437.
