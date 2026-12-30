# A ruleset declares categories and charts, and a step looks a chart up

## The problem

A ruleset's property is a `number`, a `resource` or `derived`
(`PropertyNumber`, `PropertyResource`, `PropertyDerived` in
`internal/rules/format.go`), and `loadProperty` in `internal/rules/load.go`
refuses any other type. An actor holds whole numbers and resources
(`Actor.attributes` and `Actor.resources` in `contract/vtt/v1/events.proto`),
and a catalogue entry's `values` are whole numbers (`entryValues` in
`internal/rules/load.go`). So nothing in a game can hold a word: a creature
cannot be `large`, a suit of armour cannot be `chain`, and a weapon cannot say
that it rolls one die against a creature up to `medium` and another against a
larger one. A ruleset that needs any of them writes a number and remembers
itself what the number stands for.

A procedure can sort one number into bands and get a word (`BandsStep` in
`internal/rules/steps.go`), written inside the one procedure that uses it and
keyed by that one number. It cannot look a result up by two keys, cannot keep
a lookup in one place for several abilities, and gets no number back. A step
holding `lookup` is refused as a step the loader does not run
(`laterStepWords` in `internal/rules/procedure.go`). So a game whose attack
is "roll, then read the row of the roll and the column of the target's
armour" cannot be written.

The owner's rulings, 2026-12-30:

1. What a lookup gives back is values and nothing else: one word and named
   numbers. What the game then does with them is written as ordinary steps
   after the lookup. A result that itself carries effects, each with its own
   condition, and text offered to the DM (ADR-012 §4) waits for the effect
   and condition forms, and is not built here.
2. Categories are built here and not later. A lookup keyed by a word is of
   no use while nothing in the game can hold the word.
3. All of it is the ruleset's. The engine knows the forms, a category, a
   list that is ordered, a lookup, and no value of any of them. When a
   creature is large, it is the weapon that says which die it rolls against
   it.
4. A ruleset may state that a category is ordered, the order being the one
   its list stands in. An ordered category can be compared with the words a
   `compare` step has and written in bands; one that is not ordered can only
   be told equal or not.
5. A number written per value of a category is held by a catalogue entry
   and by an actor's own sheet alike: a weapon's die by the target's size,
   a creature's resistance by the kind of harm.
6. Names. In this system `table` means the people playing ("the table's
   words", an option a table switches on), and `cell` means a square of a
   map. One word names one thing, so the structure ADR-012 §4 calls a table
   is a **chart** here, what a lookup of it gives back is its **answer**, and
   the step keeps ADR-012's word, `lookup`. `chart` replaces §4's "table"
   the way `site` replaces §10's "place".

Two things follow from ADR-012 and were told to the owner with those
rulings: a number in an answer may be an expression, which is how a chart
says what lies beyond its last row (§4, "clamped or given by an
expression"); and an expression may read an answer's number without a step
of its own (§4, "an expression reads a cell"), so a derived value can come
from a chart.

MapTool was read first (CLAUDE.md rule 9). Its `LookupTable` is a named list
of entries, each a lowest and a highest whole number and a text
(`LookupTable.LookupEntry`), looked up by a number from a macro
(`LookupTableFunction`), and a number outside every entry is moved to the
nearest end (`LookupTable.constrainRoll`). Borrowed: a named lookup kept
apart from what uses it, rows that are ranges of whole numbers, a read from
inside an expression, and an end that takes everything beyond it. Not
borrowed: an answer that is free text the macro takes apart, since the
answer here is a word and numbers the loader has checked; one key only;
ranges that may overlap, resolved by scanning from the last entry
(`LookupTable.getEntryByRollResult`), since rows here cannot overlap as they
are written; a roll the table itself supplies (`getStandardDefaultRoll`),
since the roll is the procedure's; and entries that are used up as they are
picked (`getPickOnceLookup`), which is state a campaign holds and no part of
a ruleset. MapTool has no category: a token's property is a string of any
content, and the one closed list it has, a token's size, is the program's
own (`TokenFootprint`), which is the opposite of ruling 3.

## Done looks like

Each test below does not exist and fails on today's tree, where a property
of type `category` does not load, a ruleset directory's `charts` is not read
and a `lookup` step is refused. The test rulesets are built by the tests.

**A category**

1. `TestACategoryPropertyLoadsWithItsValues`: a property of type `category`
   holding `ordered`, true or false, and `values`, a list of at least one
   value each with a key and a name, loads, and the loaded ruleset answers
   the values in the order written. One lacking `ordered`, one with no
   value, one with two values of one key, one whose value lacks a name and
   a property of another type that holds `ordered` or `values` do not load,
   each named in the refusal.
2. `TestASheetHoldsACategoryByItsValue`: an actor added with a category the
   ruleset declares, holding one of its values, is added; one holding a key
   the ruleset does not declare as a category, or a word that is no value of
   it, is refused in words that name the property and the word. An
   adventure whose actor holds either does not load.
3. `TestAnEntryHoldsACategoryByItsValue`: a catalogue entry whose form lists
   a category property writes one of its values and loads; one writing a
   word that is no value of it, or a number, does not load.
4. `TestACompareReadsACategory`: a `compare` step compares a category an
   actor or the item holds with a value of that category the step writes.
   Over an ordered category each of the five words answers by the values'
   order; over one not ordered `equal` answers and each other word does not
   load. A value the category does not have does not load.
5. `TestAUseThatReadsACategoryNotHeldIsRefused`: a use whose step reads a
   category its actor does not hold is refused, in words that name the
   actor and the property, and appends nothing.

**A number written per value of a category**

6. `TestAnEntryWritesANumberPerValueOfACategory`: a number property that
   states the category it is written by is written, on a catalogue entry,
   as one number for each value of that category, and for an ordered
   category may be written as bands of its values with an open last band.
   An expression reads it by giving the word, as the item's number for the
   target's category. An entry that leaves a value of the category without
   a number, or names a value twice, does not load; neither does an
   expression that reads such a property with no word, or a property not
   written so with one.
7. `TestASheetHoldsANumberPerValueOfACategory`: an actor holds such a
   property as one number for each value of its category, and an
   expression reads it with a word as it reads an entry's. An actor added
   holding it for a word that is no value of the category, or lacking a
   value's number, or holding it as one plain number, is refused in words
   that name the property and the word, and an adventure whose actor does
   so does not load. A seat is sent these numbers exactly when it is sent
   that actor's other numbers, and the player's panel shows each beside
   the name of its value.

**A chart**

8. `TestAChartLoadsWithItsKeysAndAnswers`: a file of `charts/` holds an id,
   one or two keys and the answers. A key is a whole number, written as
   bands with an open last band; a category the ruleset declares, written
   as its values, or as bands of them when it is ordered; or a list of
   words the chart writes itself. The chart states whether an answer holds
   a word and which named numbers it holds, and every answer holds exactly
   those. A chart with no key or three, with a row that leaves a value of
   its key without an answer or gives one two, with an answer lacking a
   number the chart states or holding one it does not, with an id another
   chart, entry, ability or condition has, or with a field the form does
   not have, does not load.
9. `TestAnAnswersNumberIsAnExpressionOfTheKeys`: a number in an answer is
   an expression that may read the chart's own number keys and nothing
   else; one that reads a sheet, a bound name or a die does not load. A
   lookup of a number beyond the last band's start gives what the open
   band's expression gives for that number.
10. `TestALookupStepBindsTheAnswer`: a `lookup` step names a chart, gives a
   value for each of its keys and a name for the word and for each number
   it takes, and binds them: the word as a label a `branch` and an
   `outcome` read, each number as a number a later expression reads. A
   number key is given by an expression; a category key by a category an
   actor or the item holds; a key of the chart's own words by a label an
   earlier step bound. A step naming a chart the ruleset does not have, a
   key the chart does not have, a key twice or not at all, a category other
   than the key's, or a label that can hold a word the key does not list,
   does not load.
11. `TestAnExpressionReadsAnAnswersNumber`: an expression reads one named
    number of a chart's answer by the chart, the number's name and a value
    for each key, in a step's expression and in a part of a derived
    property. A key of the chart's own words is given there by
    the word itself, written in the expression. A derived value so written is computed from the actor's own
    values and is absent, with its reason, when one is not held.
12. `TestALookupIsRecordedInTheUse`: a use that ran a `lookup` step holds
    one entry for it in `AbilityUsed`, in the order the steps ran: the
    chart, each key with the value given and the sheet values it read, the
    word and the numbers, and the lap's target. `rules.Resolve` writes it, and a golden whose
    `want_events` holds a lookup is compared on it (`compareOneEvent` in
    `internal/rules/conformance/conformance.go`): a golden stating another
    answer than the use gave fails.

**What a seat is sent, and sees**

13. `TestACategoryIsSentAsThatActorsNumbersAre` (in `internal/perceive`):
    a seat is sent an actor's categories exactly when it is sent that
    actor's numbers, and a change of one alone is a change of the actor.
14. `TestALookupIsCutWithTheValuesItRead` (in `internal/perceive`): a
    lookup is removed from a seat's copy of a use when a value it read
    would be withheld from that seat, and stands otherwise.
15. `GET /api/ruleset` gives each category property its values, key and
    name, and whether it is ordered
    (`TestRulesetEndpointGivesACategoryItsValues`), and the player's panel
    shows a category by its value's name
    (`a category is shown by the name of its value` in
    `client/test/category.test.ts`). The spectator's line for a use shows
    what a lookup gave (`a lookup is shown with its chart and its answer`
    in the same file).

**The format and the shipped rulesets**

16. `TestLoadReadsFormatVersionFive`: `Load` reads `format_version` `"5"`
    and refuses `"4"`, in words that say what the format now holds.
17. `rulesets/tavern-brawl` declares an ordered category its creatures
    hold and a chart of two keys, a roll and that category, and holds an
    ability whose procedure looks the chart up and branches on the word;
    its goldens include a use for two different answers
    (`TestShippedTavernBrawlLooksAChartUp`). Both shipped guides say how a
    category, a number written per value and a chart are written, and
    `TestShippedGuidesSayHowACategoryAndAChartAreWritten` reads them for
    it.

Still refused afterwards: a step holding `input`, `opposed`, `emit`,
`delayed`, `commit` or `area`; a `bands` step and a `compare` of a bound
number load and run as they do today.

## Rules this puts on the system

- A category property states whether it is ordered and lists its values;
  a ruleset whose category does neither does not load.
- An actor, and a catalogue entry, hold a category only as one of the
  values the ruleset lists for it.
- A category is compared by order only when its ruleset states it ordered.
- A number written per value of a category, on an entry or on a sheet,
  has a number for every value, and is read only with a word.
- A chart answers every combination of its keys' values with exactly the
  word and the numbers it states.
- A number in an answer is computed from the chart's number keys alone.
- A lookup of a key by a label loads only when every word the label can
  hold is one the key lists.
- A use records each lookup it ran: the chart, the keys' values and what
  they read, and the answer.
- A seat is sent an actor's categories, and its numbers per value of a
  category, exactly when it is sent that actor's numbers.
- A seat's copy of a use holds a lookup only when no value it read is
  withheld from that seat.
- The engine's code and the contract name no category, no value of one and
  no chart.

## What it touches

In the order they change:

1. `contract/vtt/v1/events.proto`, additively: the categories an `Actor`
   holds, the numbers it holds per value of a category, and a lookup in
   `AbilityUsed`; the generated Go and TypeScript
   under `contract/gen`, and `cmd/vtt/tools.json` through
   `tools/toolgen`.
2. `internal/rules`: `format.go` (the property type, the chart),
   `load.go` (`loadProperty`, `entryValues`, `Load`, the format version),
   `sheet.go` (`SheetKeyFault`), `expr.go` (a number read with a word, a
   read of an answer), `procedure.go` (`laterStepWords`, the `lookup` and
   `compare` steps in `compiler`), `steps.go`, `resolve.go`, `derived.go`,
   `compile.go` (`itemScope`), and `schema/ruleset.schema.json`,
   `schema/entry.schema.json`, `schema/procedure.schema.json`,
   `schema/ability.schema.json`, with a new schema for a chart.
3. `internal/engine/apply.go`, for the bound the fold holds the new
   keys and words to, as it holds an attribute's name (`keyLength`).
4. `internal/rules/conformance/conformance.go` (`buildFixtureState`
   among it), and `internal/adventure/load.go` and
   `internal/adventure/compile.go` for an actor's categories and its
   numbers per value.
5. `internal/gateway/add_actor_validate.go`,
   `internal/gateway/metadata.go` (`handleRuleset`, `propertyJSON`) and
   `cmd/vtt/serve_compose.go` (`sheetsFit`), which checks a campaign's
   actors at start.
6. `internal/perceive/projection.go` (the comparison of two actors, and
   `cutUse`).
7. `client/src/metadata.ts`, `client/src/state.ts`, `client/src/fold.ts`,
   `client/src/app.ts`, `client/src/player.ts`,
   `client/src/view/dm.ts`, `client/src/view/spectator.ts`, and the built
   `cmd/vtt/webdist`.
8. `rulesets/tavern-brawl` and `rulesets/dnd45e-minimal` (the format
   version, the guides, and for tavern-brawl the category, the chart, the
   ability and its goldens), `adventures/cellar-rats`, whose actors play
   tavern-brawl and so hold its category, and every test ruleset and
   fixture that writes `format_version`.

This crosses more than two components and names more than ten files. It is
kept as one ticket by the owner's ruling 2 above: the parts have no use
apart.

## Specifications this moves

docs/specifications/007-the-wire-contract.md
docs/specifications/012-the-read-surface.md
docs/specifications/013-authorization.md
docs/specifications/016-the-projection.md
docs/specifications/018-the-fold-bounds-free-text-in-bytes.md
docs/specifications/022-a-client-holds-one-log.md
docs/specifications/024-a-ruleset-declares-its-properties.md
docs/specifications/025-a-sheets-values-fit-its-ruleset.md
docs/specifications/027-a-rulesets-catalogue-holds-entries-of-its-forms.md
docs/specifications/028-a-sheet-refers-to-the-catalogue.md
docs/specifications/029-a-ruleset-declares-derived-values-computed-when-read.md
docs/specifications/032-an-ability-runs-a-procedure-of-steps.md
New: a ruleset's charts, their keys and answers, and how a step and an expression look one up

## What this is NOT for

- An answer that carries effects, conditions on them, or text offered to
  the DM (ruling 1).
- Changing a category an actor holds after it is added. No command changes
  an actor's number today either; both come with the effect forms.
- The other property types of ADR-012 §2: `tags`, `set`, `dice`, `ref`,
  `text`.
- Shifting a chart's key by a contribution (ADR-012 §10), and the DM
  picking a value from a scale (ADR-012 §13 g).
- A chart whose entries are used up as they are drawn.

## What could not be established

- Whether a shipped ruleset should hold a number written per value of a
  category. `rulesets/tavern-brawl` has no catalogue, and the game
  `rulesets/dnd45e-minimal` follows does not size its weapons' dice by the
  target. Items 6 and 7 are proven on rulesets the tests build, and both guides
  describe it.
- A lookup whose key is a number the procedure bound, a roll among them,
  is in the world's log alone, since a value of no scope is withheld from
  every other seat (VTT-1402). A player is still sent the dice and the
  outcome. Whether that is what a table wants is decided with ADR-012
  §16's visibility.
- The rule that the engine's code and the contract name no category, no
  value and no chart is held by a reading, the review of each change; the
  vocabulary gate matches a fixed list of words and cannot see it.
- How the words are spelled in a ruleset file, the fields of a chart and
  the form of a read with a word, is the plan's to decide and the owner's
  to sign off.
