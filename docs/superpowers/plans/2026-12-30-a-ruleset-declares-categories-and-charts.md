# Plan: a ruleset declares categories and charts, and a step looks a chart up

- **Ticket:**
  `docs/superpowers/specs/2026-12-30-a-ruleset-declares-categories-and-charts-design.md`.
- **Base:** `a019750`. **Branch:** `feat/tables`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** returned once, then passes with gaps, read by an agent that
  did not write the ticket, under the dev-cycle `verify-ticket` skill. The
  gaps are under "The verdict" and each is carried by a task below.
- **Not run:** `go test`, `go build`, `task check`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker. Nothing was built;
  every statement about the tree below was read or searched for.
- **The owner's word:** his six rulings stand in the ticket's "The problem"
  and are not reopened. The spellings below are this plan's and wait for
  his sign-off; those that are preferences are marked and listed under
  "For the owner".

## The verdict

The first reading returned the ticket for one failure. The writer revised
it, and the second reading checked that failure and nothing else, as the
skill has it. The writer also closed five gaps of the first reading in the
same revision; those were read as they now stand.

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command (`test -e` on each path, `grep` for each symbol, the MapTool names in `LookupTable.java` among them) | Every path exists and every symbol resolves where named. First reading: `ResolveAbility` exists nowhere in the tree or its history (F1). Fixed: item 12 names `rules.Resolve` and `compareOneEvent`, and both resolve. |
| 2. Done is an observation | by command (`grep -rl` for each named test: none exists, nor does `client/test/category.test.ts`), then reading | Each item names a test that cannot pass today: `loadProperty` refuses `category`, no code reads `charts/`, and `lookup` is a word of `laterStepWords`. First reading: item 12's last clause named nothing that could show it, since `Rehearse` answers an error and no record (F1). Fixed. No named test exists, so none was run. |
| 3. Rules are breakable | by reading | Ten of the eleven name an observation through an item's test. The eleventh is held by a reading alone, and the ticket now says so (gap G3). |
| 4. Scope | by command (`grep` for the callers of `SheetKeyFault`, for every reader of `attributes` in Go and TypeScript, for every writer of `format_version` `"4"`), then reading | First reading: five files a search found were unlisted. Fixed in the revision. Gaps G1, G4 and G5 remain. |
| 5. Recorded decisions | by reading ADR-012 §2, §4, §5 and §6, SPEC-024, SPEC-025, SPEC-027, SPEC-032, SPEC-016 and SPEC-018, and `docs/requirements.md` | Nothing is overturned silently. The ticket renames ADR-012 §4's "table" and "cell" and says so (ruling 6). It builds a number per value where §2 has a `dice` type chosen by a category, by ruling 5, and lists `dice` under what it is not for. Rows of the register that become false as worded are gap G1. |
| 6. Specifications moved | by command (the section is present, each path resolves, one `New:` line), then reading (a search of every specification for `SheetKeyFault`, `sheetsFit`, `format_version`, `lookup`, `sameIncarnation`, `entryValues` and `loadForms`) | First reading: SPEC-013 cites `SheetKeyFault` as `add_actor`'s check and was unnamed. Fixed. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | Six rows of the register become false as worded: VTT-1207 (the types a property may have), VTT-995 (a form lists numbers only), VTT-999 (an entry's value is an integer), VTT-1374 (the format is `"4"`), VTT-1318 (a step is one of nine) and VTT-1151 (what makes an actor a new incarnation). | D20, Task 12 |
| G2 | The client's stored mutation report goes out of date: `client/src` and `contract/gen/ts` are inputs of `tools/ts-mutation-inputs.py`. `task check` then judges nothing of it and passes, naming the commit it measured. | Task 13 |
| G3 | The rule that the engine's code and the contract name no category, no value and no chart has no command behind it: `.semgrep/vocabulary.yml` matches a fixed list of words. | "For Phase 4b" |
| G4 | The ticket lists `client/src/view/dm.ts`. A search for `attributes` there finds one line, the placeholder of the add-actor box, and no drawing of an actor's numbers. This plan edits that placeholder and nothing else in the file. | Task 11 |
| G5 | Adding an ability to `rulesets/tavern-brawl` reaches tests outside the ruleset, and a category on `adventures/cellar-rats`'s actors changes `adventures/cellar-rats/goldens/compiled-batch.json`. Which tests list every ability was not read. | Task 10 |
| G6 | A lookup keyed by a bound number is in the world's log alone. The ticket states it under "What could not be established"; `rulesets/tavern-brawl`'s shipped lookup is such a one. | D15, "For the owner" |

## Constraints that bind every task

- CLAUDE.md rule 2: no gate is weakened. A row of
  `tools/comment-ceilings.txt` only goes down.
- Rule 3: the contract change is two fields and one message on `Actor`'s
  side, one message, one field and one enum value on `AbilityUsed`'s (D8,
  D15). No field, message or enum value changes or is renumbered.
  `check:breaking` reports and does not refuse before release, so the rule
  binds by itself.
- Rule 4: a lookup is computed inside `rules.Resolve` and stands in the
  `AbilityUsed` it answers. No event is added and nothing but
  `engine.Apply` changes state.
- Rule 5: `category`, `value`, `ordered`, `chart`, `key`, `answer`,
  `lookup` and `per` are words about the forms, not about a game. Test
  fixtures in Go keep the neutral words the existing ones use (`golf`,
  `kilo`, `quebec`). "Build", "sturdy", "shoving" and "sprawled" stand
  under `rulesets/` and `adventures/` alone. Never read a category off an
  `Actor` in `internal/perceive` to decide anything: the warning at
  `sightRangeNotSupplied` in `internal/perceive/projection.go` stands for
  the new maps as it does for `Actor.Attributes`.
- Rule 8 for every citation and rule 10 for every comment. A comment added
  is a warning or a pointer to a specification or a requirement id.
- Rule 9: answered in the ticket's problem section and in D11 below.
- No backward compatibility (the owner, 2026-11-28): the format moves to
  `"5"`, every fixture is rewritten, and no test holds an old refusal.
- No automatic defaults (the owner, 2026-11-08): `ordered` is written,
  true or false; an answer's every number is written; nothing below has a
  default.
- No homonyms (the owner, 2026-11-30): `table` and `cell` name no new
  thing; `by` keeps its one sense, an effect's amount (D3).
- A refusal at load is `fieldErr`'s form and names the file and the field
  as its path from the file's root. A refusal of a use names the actor and
  the property by what the ruleset calls them.
- A near-theoretical edge case gets no code (the owner, 2026-10-21): no
  chart of three keys, no chart reading a chart, no bands on a sheet.
- `pack` is no identifier (`check:no-pack`).
- A chain of refusals is written as `if`s, never a `switch`
  (`tools/mutation-scope.md`).

## Decisions

Each names what forced it. A decision with no forcing reason is marked a
preference.

**D1. The format is `"5"`.** `formatVersion` becomes `"5"` and
`formatVersionWant` says what format `"5"` holds beside what it says now:
that a property may be a `category`, and that lookups stand in `charts/`.
Every file a search for `format_version` `"4"` finds is rewritten: the two
shipped rulesets, `internal/rules/testdata`, `internal/rules/conformance/testdata`,
`internal/adventure/testdata/ruleset`, and the test files of
`internal/rules`, `internal/gateway`, `internal/adventure` and `cmd/vtt`
that build a ruleset. Forced by: the no-compatibility ruling and the
ticket's item 16.

**D2. A category property.** In `ruleset.json`:

    { "key": "build", "type": "category", "ordered": true,
      "name": "Build", "description": "How much patron there is to move.",
      "values": [
        { "key": "slight",  "name": "Slight" },
        { "key": "sturdy",  "name": "Sturdy" },
        { "key": "hulking", "name": "Hulking" } ] }

`ordered` is required, written `true` or `false`; the order is the list's.
A value's `key` matches the expression grammar's IDENT, since an
expression writes it (D5, D14), is at most `maxIDBytes`, and is written
once in its list. `values` holds at least one. `ordered` or `values` on a
property of another type is refused as `default_max_expr` on a number is
today. `Property` gains `Ordered bool` and `Values []CategoryValue`;
`PropertyCategory` is the fourth constant. Forced by: the ticket's item 1
and ruling 4.

**D3. A number written per value of a category.** A `number` property
states the category with `per`:

    { "key": "soak", "type": "number", "per": "spill",
      "name": "Soak", "description": "How much of each kind of spill a patron shrugs off." }

`per` names a category property the ruleset declares, before or after it.
The word is `per` and not `by`: `by` is an effect's amount in an ability
file, and one word names one thing. `per` on a property that is not a
`number` is refused. `Property` gains `Per string`. Forced by: the
ticket's item 6 and the no-homonyms ruling.

**D4. A category is read behind its own sigil, `~`.** PREFERENCE, the
character alone. The grammar reads a number behind `@`, a resource's
current behind `#`, its maximum behind `^` and a bound name behind `$`,
and tells them apart by that one character. A category is a fifth kind of
thing read, so it takes a fifth sigil: `~target.build`, `~caster.build`,
`~item.spill`, and bare `~build` in a single-actor position. The lexer
refuses `~` today as an unexpected character, so no expression that loads
changes meaning. A `~` read is no number: `parsePrimary` refuses one
standing where a number is wanted, as `a category is no number: it stands
in [ ], as a key of a lookup, or in a compare step`. It stands in three
places only: inside the brackets of a per-value read (D5), as a key's
value in a lookup (D13, D14), and as a `compare` step's `compare` (D12).
Forced by: a `@` read reinterpreted by position would be answered by
`Expr.Refs` as a number property, and `checkExprRefs` would refuse it as
`reads category property "build" as a number`. What is forced is a kind of
its own; `~` rather than `%` or `&` is the preference.

**D5. A number per value is read with a word in brackets.**

    @item.die[~target.build]      the item's number for the target's category
    @target.soak[ale]             the target's number for the value written
    @soak[~spill]                 in a single-actor position

`[` and `]` are characters the lexer refuses today. Between them stands
one of two things and no expression: a `~` read, or one bare word. The
parser tells them apart by the first token, `~` or an identifier, and
refuses anything else by name. The node stays a number ref, `nodeAttrRef`,
with its index beside it, and `Node.children` answers a `~` index, so
`Refs`, `ScopedRefs`, `Scopes` and `MaxRefs` see what they see today and
the read is checked as a `number` property with no new walk. The loader
then holds every `@` read to its property's `per`: a property with `per`
read with no brackets, one without read with them, a `~` index of another
category than `per` names, and a word that is no value of it, are each
refused by name. A `#` or `^` read takes no brackets. Forced by: the
ticket's items 6 and 7; the owner's two examples, a weapon's die by the
target's size and a creature's resistance by the kind of harm, are the
first two lines.

**D6. What a catalogue entry writes.** A form may list a category
property and a number written per value; an entry then writes, under
`values`:

    "values": {
      "reach": 1,
      "spill": "ale",
      "die":   { "slight": 6, "sturdy": 8, "hulking": 12 },
      "heft":  [ { "up_to": "sturdy", "value": 1 }, { "value": 3 } ] }

The JSON type says which: a number is a plain number, a string is a
category's value, an object is one number for each value, and a list is
bands of an ordered category, each `up_to` a value later in the order than
the one before and the last band open, as a `bands` step's last band is.
`entryValues` holds each to its property: a string under a number, a
number under a category, an object or a list under a property with no
`per`, a list under a category that is not ordered, an object lacking a
value or holding a word that is none, and bands naming a value twice or
out of order, are each refused by the entry's file and `values.<key>`.
Bands are resolved at load: `Entry` gains `Categories map[string]string`
and `PerValue map[string]map[string]int`, each number of the second under
its value's key. `extends` gives a key whole. `loadForms` lists a
`number`, with `per` or without, and a `category`, and still refuses a
resource and a derived property. Forced by: the ticket's items 3 and 6.

**D7. A property a form lists is still no sheet's.** `formKeyFault`
refuses a number a form lists on a sheet today (VTT-1010), and
`checkPartRefs` refuses a part that reads one. The same holds for a
category and a per-value number a form lists. So a ruleset that wants a
creature's size and a weapon's die by size declares the category once, the
sheet holds it, and the form lists the die alone. Forced by: SPEC-027's
rule, which the ticket does not overturn.

**D8. What an actor holds, on the wire.** `Actor` gains, additively:

    message PerValue {
      map<string, int32> numbers = 1;
    }
    // in Actor:
    map<string, string> categories = 13;
    map<string, PerValue> per_value = 14;

`categories` holds a category property's key and the key of one of its
values. `per_value` holds a per-value property's key and one number under
each value's key. Field 10 is reserved and 11 and 12 are taken; 13 and 14
are free. An adventure's actor file mirrors the wire:

    "categories": { "build": "sturdy" },
    "per_value":  { "soak": { "ale": 2, "water": 0 } }

A sheet writes no bands: the ticket's item 7 gives a sheet one number for
each value, and bands on the wire would be a second shape for one fact.
Forced by: the ticket's "What it touches" line 1, and rule 3.

**D9. A sheet is checked by a second function beside `SheetKeyFault`.**
`SheetKeyFault(attributes, resources)` keeps its signature, and through
`keyFault` already refuses a category under `attributes` as `gives
category property "build" a number's value`. It gains one refusal, after
`formKeyFault`: a key under `attributes` whose property states `per`, as
`holds property "soak" as one number, and it is written per value of
category "spill"`. A new `Ruleset.SheetCategoryFault(categories
map[string]string, perValue map[string]*vttv1.PerValue) *SheetFault`
answers, each in byte order of keys: under `categories`, a key no property
declares, a key of a property that is no category, a key a form lists, and
a word that is no value of it; under `per_value`, a key no property
declares, a key of a property that states no `per`, a key a form lists, a
word that is no value of the category, and a value of the category with no
number. Its `Field` is `categories` or `per_value` and its `Reason` names
the property and the word. It is called after `SheetKeyFault` and before
`SheetReferenceFault` in the three places that call the first:
`sheetFault` in `internal/gateway/add_actor_validate.go`, `sheetsFit` in
`cmd/vtt/serve_compose.go` and `loadActors` in
`internal/adventure/load.go`. A sheet that holds no category is no fault:
a sheet holds only what its actor has, and a use that reads one refuses
(D16). Forced by: the ticket's items 2 and 7. A second function rather
than a wider `SheetKeyFault` is a preference: it leaves the tests of
VTT-617 to VTT-1215 as they are.

**D10. Both folds bound the new keys and words.** `engine.Apply` refuses
an `ActorAdded` whose `categories` holds a key or a word that is empty or
over `maxIDBytes`, and whose `per_value` holds an outer or an inner key
that is, each through `keyLength` and in the words it has for an attribute
name. `client/src/fold.ts` refuses the same through `checkKeys`.
`copyActor` copies both maps, and `actorJSON` writes `categories` and
`per_value` after `team_id`, in Go's field order, so the dump stays
byte-equal. Forced by: SPEC-018, whose rule is that the fold bounds what
no ruleset need be served to check, and `client/test/fold-parity.test.ts`.

**D11. A chart file.** `charts/<id>.json`, for a chart of two keys:

    { "id": "shoving", "name": "Shoving",
      "description": "What a shove does, by how hard it lands and how much patron it lands on.",
      "keys": [
        { "name": "push",  "number": true },
        { "name": "build", "category": "build" } ],
      "answer": { "word": true, "numbers": ["spilled"] },
      "rows": [
        { "up_to": 9,  "answers": [
            { "word": "held", "spilled": "0" } ] },
        { "up_to": 15, "answers": [
            { "up_to": "slight", "word": "sprawled", "spilled": "2" },
            { "word": "held", "spilled": "0" } ] },
        { "answers": [
            { "up_to": "sturdy", "word": "sprawled", "spilled": "$push - 14" },
            { "word": "staggered", "spilled": "1" } ] } ] }

- `id` matches IDENT, since an expression names a chart (D14), is at most
  `maxIDBytes`, and is in the one namespace of entries, abilities and
  conditions: `checkOneNamespace` is handed the charts' files too. `name`
  and `description` are required, as an entry's are.
- `keys` holds one or two. A key has a `name`, an IDENT written once in
  the chart, and exactly one of `"number": true`, `"category": "<a
  category the ruleset declares>"` and `"words": [ ... ]`, a list of at
  least one word the chart writes itself, each an IDENT written once.
- `answer` states `word`, true or false, and `numbers`, the names of the
  numbers every answer holds, which may be none; a chart whose answer
  holds neither a word nor a number is refused.
- `rows` is written by the first key. A row says which of that key's
  values it is for: `up_to` a whole number for a number key, ascending,
  the last row with none; `is` one value for a category or a words key,
  every value once; or, for an ordered category, `up_to` a value,
  ascending in the category's order, the last row with none. A list is
  written one way throughout: `is` and `up_to` in one list are refused.
- A row of a chart of one key holds the answer itself. A row of a chart of
  two holds `answers`, written by the second key in the same way, each
  holding its answer.
- An answer holds `word` exactly when the chart states one, and a string
  for each name of `numbers` and for no other. The string is an expression
  (D11a).

A missing value, a value twice, an `up_to` not above the one before, a
last row with an `up_to`, and a field the form does not have are refused
by the chart's file and the field's path. So rows cannot overlap as they
are written, and every combination of the keys' values has one answer.
`Ruleset` gains `Charts map[string]*Chart`. The charts are read after the
properties and before anything that holds an expression: `loadManifest`
reads them between its properties and `checkPartRefs`, since a part may
read one. Forced by: the ticket's item 8, and MapTool's `LookupTable`,
from which the ascending ranges and the end that takes everything beyond
it are borrowed, and the overlap its `getEntryByRollResult` resolves by
scanning is not. A row written by its first key, with `answers` inside,
rather than a flat list of answers each naming both keys, is a preference:
the flat list can leave a combination out or give one twice, and the
nested one cannot.

**D11a. A number in an answer.** It is an expression that reads the
chart's number keys as `$<key's name>` and nothing else:

    "spilled": "$push - 14"

`$name` is the grammar's read of a name bound for the run at hand, which
inside a chart is a key of the lookup being made; no grammar is added. The
loader refuses an answer's expression that holds a die, a reading, a sum,
a `@`, `#`, `^` or `~` read, a lookup, or a `$name` that is no number key
of the chart. An open last row whose expression reads its key is how a
chart says what lies beyond it. Forced by: the ticket's item 9. A chart
reading a chart is refused and not built: nothing asks for it, and it
would need a ring check.

**D12. `compare` reads a category.** The step's `compare` field holds a
bare name today, a bound number. When it begins with `~` it is a category
read, and `against` is then one value of that category, written as the
word it is, and no expression:

    { "compare": "~target.build", "is": "at_least", "against": "sturdy",
      "then": "solid", "else": "light", "as": "frame" }

The compiler tells the two by the first character of `compare`: an IDENT
cannot begin with `~`. Over an ordered category each of the five words of
`is` answers by the values' places in the list; over one that is not
ordered `equal` loads and each other word is refused, as `compares
category "spill" by order, and the ruleset does not state it ordered`. A
word that is no value of the category is refused. `~item.<key>` reads the
item's, where the ability names an item whose form lists the category.
The step records one entry of `compared`, whose `expression` is the read
as written and whose one operand is the category read (D15); `compared` is
in the world's log alone (VTT-1246). `CompareStep` keeps its fields and
gains three, set exactly when it compares a category: the scope read, the
property's key and the value compared with. Forced by: the
ticket's item 4 and ruling 4.

**D13. The `lookup` step.**

    { "lookup": "shoving",
      "keys": { "push": "$shove", "build": "~target.build" },
      "word": "result",
      "numbers": { "spilled": "spill" } }

- `lookup` names a chart the ruleset has.
- `keys` holds one string for each key of the chart, by the key's name,
  and no other. The chart says how each is read, so no string is guessed
  at: for a number key it is an expression, held to what an `against`
  may hold plus a bound number, with no die and no reading; for a category
  key it is a `~` read, of that category and no other; for a key of the
  chart's own words it is the bare name of a label an earlier step bound,
  every label of which is a word the key lists.
- `word` is the name the answer's word is bound to, as a label whose
  labels are every word any answer of the chart holds. It is required
  exactly when the chart states a word.
- `numbers` is required and holds, for each of the answer's numbers the
  step takes, the name it is bound to; it may hold none and may leave a
  number out.

`stepWords` gains `lookup`, tenth, and `laterStepWords` loses it.
`stepFields` gains `"lookup": {required: ["keys", "numbers"], optional:
["word"]}`, and `stepDef.decodeField` reads `keys` and `numbers` as it
reads `with`, an object of strings with no key twice. A number so bound is
a number a `let` bound: `outcome.from` does not take it (VTT-1397), and an
outcome of a lookup is stated from the roll that keyed it. `LookupStep` is
the tenth type of `Step`. Forced by: the ticket's item 10.

**D14. An expression reads an answer's number.**

    lookup(shoving, spilled, push: @caster.brawn + 10, build: ~target.build)
    lookup(saves, target, level: @level, against: breath)

`lookup` is a word `parseFuncCall` reads before `funcArity`, as it reads
`sum` and `count`, and it is kept out of `funcArity`. After `(` stand the
chart's id and the number's name, two bare identifiers, then one `<key>:
<value>` for each key. `:` is a character the lexer refuses today. A value
is told by its first token: `~` opens a category read; an identifier that
no `(` follows is a word, for a key of the chart's own words; anything
else is an expression. The parser keeps one token of lookahead and reads
one further at this one place, by a copy of the lexer, to tell the word
`breath` from the call `max(`. The loader holds the read to its chart: the
chart and the number exist, every key is given once and no other, and each
value is of its key's kind. `Node.children` answers each value, so a
property read inside one is checked and walked as any other. A read stands
wherever a number does in a step's expression, and in a part of a derived
property, where its reads are bare. It is refused in a `default_max_expr`
and in a threshold's `when`, as a sum is today (`sumOutsideAPart`,
VTT-1350), and so are a `~` read and a per-value read: `Eval` is handed a
single actor's numbers and resources and no more, and `notEvaluated`
refuses the three by name. Forced by: the ticket's item 11, and the
one-token parser. `lookup` as the function's word, the same as the step's,
is one word for one thing, looking a chart up.

**D15. What a use records.** `AbilityUsed` gains:

    // in Operand:
    string word = 6;
    // in Operand.Kind:
    KIND_CATEGORY = 4;

    message Lookup {
      message Key {
        string name = 1;
        int32 number = 2;
        string word = 3;
        repeated Operand operands = 4;
      }
      message Number {
        string name = 1;
        int32 value = 2;
      }
      string chart = 1;
      repeated Key keys = 2;
      string word = 3;
      repeated Number numbers = 4;
      string target_id = 5;
    }
    repeated Lookup lookups = 10;

A `lookup` step appends one `Lookup`, in the order the steps ran. Each key
holds its name, the value given, `number` for a number key and `word`
otherwise, and each value its string read, in the order read: a sheet's or
an item's number as today; a category read as an operand of
`KIND_CATEGORY` with its scope, its property's key and, in `word`, the
value held; a per-value number as an operand of `KIND_NUMBER` with, in
`word`, the value it was read for; a bound number as an operand of no
scope, as a reading's condition records one. `numbers` holds every number
of the answer, taken or not, in the chart's order. `target_id` is the
lap's target, empty outside a lap. A key given by a label holds no
operand: a label is no sheet's value. A read of a chart inside an
expression (D14) appends no `Lookup`: what it read is among the operands
of the roll or the `compared` entry its expression belongs to, which is
where a category read in any expression is recorded. Forced by: the
ticket's item 12. An operand for a category read, rather than a message of
its own, is forced by `cutUse`: `operandWithheld` then judges it by its
scope with no new rule (D17).

**D16. A read of what a sheet does not hold refuses the use.** A step
that reads `~target.build` of an actor whose sheet holds no `build`
refuses, as `actor "<id>" has no value for category property "build": its
sheet does not hold it`, in `actorSheet.noNumber`'s form, and appends
nothing. So does a per-value read of a property the sheet does not hold.
`absentRead` gains both. In a derived property's part the same read makes
the value absent, `Missing` naming the key, by `missingError` as a number
not held does. `holding` and `EvalContext` gain the two maps, and the
item a use reads becomes its `*Entry`. Forced by: the ticket's items 5 and
11.

**D17. What a log is sent.** Of an actor: `shownWith` builds what a log
holds of an actor it is not sent whole from five named fields, so the two
new maps go exactly where `attributes` goes, with no edit there.
`sameIncarnation` compares `categories` and `per_value` beside
`attributes`, so a party member added again holding another category is a
new incarnation. Of a use: `cutUse` removes a `Lookup` when
`operandWithheld` would withhold any operand of any of its keys, judged by
the use's actor and the lookup's own `target_id`, and keeps it whole
otherwise. A category operand in a roll's operands is cut as any operand
is. Forced by: the ticket's items 7, 13 and 14. What follows, and the
ticket says: a lookup keyed by `$name` holds an operand of no scope and is
in the world's log alone (G6).

**D18. What `GET /api/ruleset` adds.** A category property is served with
`ordered` and `values`, each a `key` and a `name`; a number property that
states one with `per`; each catalogue entry with `categories` and
`perValue` beside `values`, after what it extends; and `charts`, each
chart's `id`, `name` and `description`, sorted by id, `[]` when there are
none. The chart's rows are not served: the guide is where a ruleset tells
its DM what a chart holds. `client/src/metadata.ts`'s `Property` gains
`category` among its types, with `ordered`, `values` and `per`. Forced by:
the ticket's item 15 for the property; the entries' words and the charts'
names are a preference, taken so that a served entry lacks nothing its
file writes and the Events panel names a chart by its name (D19).

**D19. What the client shows.** The player's panel shows a category the
sheet holds as the property's display name and the name of its value,
titled by the property's description; by the value's key when the window's
ruleset does not list it, and by the property's key when it does not
declare it, as `shownValue` falls back today. It shows a per-value number
as the property's display name with one part for each value the ruleset
lists, in the category's order, each the value's name and its number, in
the list a derived value's parts are drawn in. With no sheet declared,
both follow the numbers in the list `client/src/player.ts` builds from the
properties. `useBreakdown` writes, after the rolls and before the
`compared` entries, one part for each lookup: `<chart's name>: <key> <value>,
... = <word>, <number's name> <value>, ...`, for the target the namer
names. `client/src/app.ts`'s redraw key holds the two maps beside
`attributes`. The add-actor box's placeholder in `client/src/view/dm.ts`
is not given a category: it names no ruleset. Forced by: the ticket's
items 7 and 15. The line's punctuation and the use of a value's parts are
a preference.

**D20. Six rows of the register are withdrawn for wider ones.** A row is
never edited once landed (SPEC-008). VTT-1207, VTT-995, VTT-999,
VTT-1374, VTT-1318 and VTT-1151 are each marked withdrawn and succeeded
by the row under "The requirement rows" that says what is now true.
VTT-1010, VTT-1001, VTT-1336, VTT-1356, VTT-1246 and VTT-1217 stay true as
worded and stand. Forced by: gap G1.

**D21. What `rulesets/tavern-brawl` ships.** The category `build` of D2,
which its patrons hold; the chart `shoving` of D11; and the ability
`barge`:

    abilities/barge.json
    "name": "Barge",
    "description": "Put a shoulder into a patron within reach; how far they go depends on how much of them there is.",
    "usage": "at_will",
    "aim_at": ["own_team", "allied", "neutral", "enemy"],
    "targeting": { "range": 1, "max_targets": 1 },
    "procedure": [
      { "each": "target", "steps": [
        { "roll": "1d20 + @caster.brawn", "as": "shove" },
        { "lookup": "shoving",
          "keys": { "push": "$shove", "build": "~target.build" },
          "word": "result", "numbers": { "spilled": "spill" } },
        { "outcome": "result", "from": "shove" },
        { "branch": "result", "arms": {
          "sprawled":  [ { "effect": "resource_change", "resource": "drink", "by": "$spill", "on": "target" } ],
          "staggered": [ { "effect": "resource_change", "resource": "drink", "by": "$spill", "on": "target" } ],
          "held": [] } }
      ] }
    ]

Three goldens: `barge-sprawled`, a shove that comes to 18 against a
`sturdy` patron, spilling 4; `barge-staggered`, the same shove against a
`hulking` one, spilling 1; and `barge-held`, a shove that comes to 8,
spilling nothing. The ticket asks for two answers; the third holds the
arm that does nothing. The
compiled golden `goldens/compiled/barge.json` is added.
`adventures/cellar-rats`'s two actors hold a `build`, a reference to
`barge` in `moves`, and its compiled batch is regenerated.
`rulesets/dnd45e-minimal` gains nothing but the format version and its
guide's section. No shipped ruleset holds a number per value: the ticket
leaves that open and proves items 6 and 7 on rulesets the tests build.
Forced by: the ticket's item 17. The names and the numbers are a
preference.

**D22. Conformance.** `goldenActor` gains `categories` and `per_value`.
`goldenEvent` gains `lookups`, each a `chart`, a `word` and `numbers` by
name, compared whole and always by `compareOneEvent`: a golden that lists
none wants none. `stepDump` gains `lookup`, `keys`, `word` and `numbers`,
omitted when empty, so no compiled golden that stands today changes.
`buildFixtureState` gives both fixture actors the first value of every
category a sheet may hold and `fixturePlaceholder` under every value of
every per-value number a sheet may hold, as it gives every number, so the
smoke pass can read them; what a form lists it leaves out, as today.
Forced by: the ticket's item 12, and a smoke pass that would otherwise
refuse `barge` for want of a `build`.

## The requirement rows

Ids are the dispenser's, allocated after sign-off (Task 0); each row keeps
the letter the decisions and tasks name it by.

| Row, id | Rule | Goes red when |
|---|---|---|
| A, VTT-1404 | A ruleset in which a property's `type` is absent or a string other than `number`, `resource`, `derived` and `category` does not load, by an error naming the file, the key, the field and the type. Succeeds VTT-1207. | The existing tests of VTT-1207, their example of an unknown type changed. |
| B, VTT-1405 | A `category` property loads with `ordered` and its values in the order written; one lacking `ordered`, holding no value, a value's key twice or a value with no name, and a property of another type holding `ordered` or `values`, does not load. | `TestACategoryPropertyLoadsWithItsValues`. |
| C, VTT-1406 | An actor is added, and an adventure's actor loads, holding a category only under a key the ruleset declares as one no form lists, and as one of its values; the refusal names the property and the word. | `TestASheetHoldsACategoryByItsValue`. |
| D, VTT-1407 | A form lists `number` and `category` properties and no other. Succeeds VTT-995. | The existing tests of VTT-995, and `TestAnEntryHoldsACategoryByItsValue`. |
| E, VTT-1408 | A catalogue entry's value is an integer for a number, one of its values for a category, and one number for each value, or bands of them, for a number written per value; any other does not load, by the entry's file and the value's key. Succeeds VTT-999. | `TestAnEntryHoldsACategoryByItsValue`, `TestAnEntryWritesANumberPerValueOfACategory`. |
| F, VTT-1409 | A `compare` step whose `compare` is a category read binds `then` or `else` by the values' order when the category is ordered and by `equal` alone otherwise; another word of `is` over one not ordered, and an `against` that is no value of it, do not load. | `TestACompareReadsACategory`. |
| G, VTT-1410 | A use whose step reads a category, or a number per value, that the actor's sheet does not hold is refused naming the actor and the property, and appends nothing. | `TestAUseThatReadsACategoryNotHeldIsRefused`. |
| H, VTT-1411 | An expression reads a property that states `per` only with a word in brackets, a `~` read of that category or one of its values, and reads no other property so. | `TestAnEntryWritesANumberPerValueOfACategory`. |
| I, VTT-1412 | An actor is added, and an adventure's actor loads, holding a number per value only as one number for every value of its category and for no other word, and never as one plain number. | `TestASheetHoldsANumberPerValueOfACategory`. |
| J, VTT-1413 | A chart loads when it holds one or two keys, each a number, a declared category or words of its own, and one answer for every combination of their values, each holding exactly the word and the numbers the chart states; its id is no other chart's, entry's, ability's or condition's. | `TestAChartLoadsWithItsKeysAndAnswers`. |
| K, VTT-1414 | A number in an answer is an expression of the chart's number keys alone, and a lookup beyond the last row gives what that row's expression gives. | `TestAnAnswersNumberIsAnExpressionOfTheKeys`. |
| L, VTT-1415 | A ruleset holding a step that holds none of the ten step words does not load. Succeeds VTT-1318. | `TestAStepThatIsNotOneOfTheNineIsRefused`, renamed for ten. |
| M, VTT-1416 | A `lookup` step binds the answer's word as a label and each number it takes as a number; one naming no chart of the ruleset, a key the chart lacks, a key twice or not at all, a category other than the key's, or a label that can hold a word the key does not list, does not load. | `TestALookupStepBindsTheAnswer`. |
| N, VTT-1417 | An expression reads one number of a chart's answer in a step and in a part of a derived property, and a derived value so written is absent, with its reason, when the sheet lacks a value a key reads. | `TestAnExpressionReadsAnAnswersNumber`. |
| O, VTT-1418 | A `default_max_expr` and a threshold's `when` holding a `~` read, a per-value read or a lookup do not load. | `TestASingleActorPositionOutsideAPartReadsNoWord`, new. |
| P, VTT-1419 | A use holds one `Lookup` for each `lookup` step it ran, in the order run, with the chart, each key's value and what it read, the word, every number and the lap's target. | `TestALookupIsRecordedInTheUse`. |
| Q, VTT-1420 | A golden's `want_events` is compared on its lookups, whole and always. | `TestAGoldenStatingAnotherAnswerFails`, new in `internal/rules/conformance`. |
| R, VTT-1421 | `engine.Apply` and the client's fold refuse an `ActorAdded` whose `categories` or `per_value` holds a key or a word that is empty or longer than 128 bytes. | `TestAnActorsCategoriesAreBounded`, and `the fold bounds a category's key and word`. |
| S, VTT-1422 | A party member added again is a new incarnation when its categories or its numbers per value differ. Succeeds VTT-1151. | `TestACategoryIsSentAsThatActorsNumbersAre`. |
| T, VTT-1423 | A player or a spectator is sent an actor's `categories` and `per_value` exactly when it is sent that actor's `attributes`. | `TestACategoryIsSentAsThatActorsNumbersAre`. |
| U, VTT-1424 | A player or a spectator is sent a `Lookup` exactly when it would be sent every operand of every key of it. | `TestALookupIsCutWithTheValuesItRead`. |
| V, VTT-1425 | `GET /api/ruleset` answers a category property with `ordered` and its values, a number written per value with `per`, each entry with its categories and numbers per value, and `charts` with each chart's id, name and description. | `TestRulesetEndpointGivesACategoryItsValues`. |
| W, VTT-1426 | The player panel draws a category the sheet holds by its value's name and a number per value as each value's name beside its number. | `a category is shown by the name of its value`, `a number per value is shown beside each value's name`. |
| X, VTT-1427 | The Events panel writes, for each lookup of a use, the chart, the keys' values and the answer. | `a lookup is shown with its chart and its answer`. |
| Y, VTT-1428 | A `ruleset.json` whose `format_version` is not `"5"` does not load, and the refusal says what format `"5"` holds. Succeeds VTT-1374. | `TestLoadReadsFormatVersionFive`. |
| Z, VTT-1429 | `rulesets/tavern-brawl`'s `barge` records a lookup of `shoving` and branches on its word, for two answers. | `TestShippedTavernBrawlLooksAChartUp`. |

Candidates the sort refuses:

- "The engine's code and the contract name no category, no value and no
  chart": CLAUDE.md rule 5 already; no command can hold it (G3).
- "The guides say so": `TestShippedGuidesSayHowACategoryAndAChartAreWritten`
  holds that each guide names the forms; whether what it says is true is
  Phase 4b's reading against the ruleset.
- "A `bands` step and a `compare` of a bound number run as today": no rule
  changes; VTT-1336 and VTT-1337 hold them.
- "A step holding `input`, `opposed`, `emit`, `delayed`, `commit` or
  `area` is refused": `laterStepWords` keeps them and the existing test
  holds it.
- "A chart may not read a chart", "a sheet writes no bands": absent forms,
  refused by the checks rows K and I already state.

## Tasks

In dependency order. Each new check is seen red by the named break before
it is trusted, and the break is undone by its inverse edit.

### Task 0: sign-off, the ids

The owner signs the plan and rules the points under "For the owner".
`requirement-id` allocates the ids, and the letters here and in the tests
are replaced. Files: this plan.

### Task 1: the contract (D8, D15)

Files: `contract/vtt/v1/events.proto`, `contract/gen` by
`task generate:contract`, `tools/toolgen/main.go` (the descriptions of
`add_actor`'s `categories` and `perValue`, in the form `attributes` has),
`cmd/vtt/tools.json` by the generator.

True when done: `go build ./...` and `task build:client` pass,
`check:breaking` reports nothing, and the tool definitions' own test
passes. Nothing writes the fields yet.

### Task 2: the format version and every fixture (D1; item 16)

Files: `internal/rules/load.go` (`formatVersion`, `formatVersionWant`),
`internal/rules/schema/ruleset.schema.json` (the enum), and every file a
search for `format_version` `"4"` finds.

Tests first: `TestLoadReadsFormatVersionFive` in
`internal/rules/ruleset_version_test.go`; the existing tests of VTT-1374
are rewritten for `"5"`.

True when done: `go test ./...` passes as before with every ruleset at
`"5"`, and `grep -rl 'format_version[\\]*": *[\\]*"4'` over `*.go` and
`*.json` finds nothing. Break: `formatVersion` back to `"4"`, and the new
test goes red.

### Task 3: the category, on a property, a form and an entry (D2, D3, D6, D7; items 1, 3, and the load half of 6)

Files: `internal/rules/format.go`, `internal/rules/load.go`
(`propertyJSON`, `loadProperty`, `loadForms`, `entryJSON`, `entryValues`,
`resolveExtends`), `internal/rules/schema/ruleset.schema.json`,
`internal/rules/schema/entry.schema.json`, a new
`internal/rules/category_test.go`, and
`internal/rules/property_test.go`, whose example of an unknown type is
`category` today.

Tests first: `TestACategoryPropertyLoadsWithItsValues`;
`TestAnEntryHoldsACategoryByItsValue`; the load half of
`TestAnEntryWritesANumberPerValueOfACategory` (one number for each value,
bands with an open last band, a value left out, a value twice, bands over
a category not ordered, a `per` naming no category, `per` on a resource).

Breaks: `loadProperty` accepts a category with no `ordered`, and the first
test goes red; the bands are resolved with `<` for `<=`, and the entry
that reads the boundary value goes red; `entryValues` accepts an object
lacking a value, and the third goes red.

### Task 4: a sheet holds them (D8, D9, D10; items 2 and 7, without what a seat is sent)

Files: `internal/rules/sheet.go`, `internal/engine/apply.go`,
`internal/gateway/add_actor_validate.go`, `cmd/vtt/serve_compose.go`,
`internal/adventure/format.go`, `internal/adventure/load.go`
(`actorJSON`, `loadActors`, `actorValues`), `internal/adventure/compile.go`,
and tests beside each.

Tests first: `TestASheetHoldsACategoryByItsValue` and
`TestASheetHoldsANumberPerValueOfACategory`, each in `internal/gateway`
for `add_actor` and under the same name in `internal/adventure` for an
actor file; unit tests of `SheetCategoryFault`'s order in
`internal/rules`; `TestAnActorsCategoriesAreBounded` in `internal/engine`;
a test in `cmd/vtt` that a campaign whose actor holds a word that is no
value does not start, beside `campaign_item_value_fit_test.go`.

Breaks: `sheetFault` does not call `SheetCategoryFault`, and the gateway
tests go red; `SheetCategoryFault` accepts a `per_value` lacking a value,
and the second goes red; `engine.Apply` bounds the keys and not the words,
and the engine's test goes red.

### Task 5: the grammar (D4, D5, D14)

Files: `internal/rules/expr.go`, `internal/rules/expr_test.go`,
`internal/rules/expr_fuzz_test.go` (seeds for `~`, `[`, `]` and `:`).

Tests first: `TestParseACategoryRead`, `TestParseANumberReadWithAWord`,
`TestParseALookup` (one key and two, each kind of value, the word
`breath` against the call `max(1, 2)`), `TestParseRefusesAWordOutOfPlace`
(a `~` read as a number, `#drink[ale]`, an expression in brackets, a key
with no `:`), `TestTheNewNodesAreWalked` (`Refs`, `ScopedRefs`, `Scopes`,
`Names` and `HasDice` each answer what an index and a key's value hold),
`TestEvalRefusesAWordRead`.

Breaks: `Node.children` answers nothing for a lookup's values, and the
walk test goes red; the lexer copy is not restored after the further
token, and `TestParseALookup` goes red on `max(1, 2)`.

### Task 6: the charts (D11, D11a; items 8 and 9)

Files: a new `internal/rules/chart.go` (`git add -N` it before any gate),
`internal/rules/format.go` (`Chart`, `Ruleset.Charts`),
`internal/rules/load.go` (`Load`, `loadManifest`, `checkOneNamespace`'s
call), a new `internal/rules/schema/chart.schema.json`,
`internal/rules/schema.go` and `internal/rules/schema_test.go` for it, a
new `internal/rules/chart_test.go`.

Tests first: `TestAChartLoadsWithItsKeysAndAnswers`, one case for each
refusal the item lists and each of D11's; `TestAnAnswersNumberIsAnExpressionOfTheKeys`,
its lookup half through an exported answer function of `Chart` that Task 7
also calls.

Breaks: the second key's values are not checked for cover, and a chart
leaving one out loads; the open row's expression is evaluated with the
last `up_to` and not the number given, and the second test goes red; the
charts' files are left out of `checkOneNamespace`, and the id case goes
red.

### Task 7: the steps and the reads at load (D5, D12, D13, D14; items 4, 10, the load halves of 6, 7 and 11)

Files: `internal/rules/procedure.go` (`stepWords`, `laterStepWords`,
`stepFields`, `stepDef`, `decodeField`, `compiler.expr`, `compiler.ref`,
`compiler.compare`, a new `compiler.lookup`), `internal/rules/compile.go`
(`itemScope.read`, `itemScope.fits`), `internal/rules/load.go`
(`loadParts`, `checkPartRefs`, `loadResourceDef`),
`internal/rules/format.go` (`LookupStep`, `CompareStep`),
`internal/rules/schema/procedure.schema.json`,
`internal/rules/schema/ability.schema.json`, a new
`internal/rules/lookup_test.go`.

Tests first: the load halves of `TestACompareReadsACategory`,
`TestALookupStepBindsTheAnswer` and `TestAnExpressionReadsAnAnswersNumber`;
`TestASingleActorPositionOutsideAPartReadsNoWord`; the read half of
`TestAnEntryWritesANumberPerValueOfACategory` (no brackets, brackets on a
plain number, another category's read, a word that is no value); a lookup
after a `branch` whose arms each bound the label it keys by, and after one
where one arm did; the test of VTT-1318 renamed for ten words. A test
holds the schema's step words to `stepWords`.

Breaks: `compiler.lookup` binds the word with the labels of the first
answer alone, and a `branch` on it with an arm for another goes red;
`compiler.compare` accepts `at_least` over a category not ordered, and the
first goes red; a words key accepts a label one of whose labels the key
lacks, and the second goes red.

### Task 8: the run and the record (D12, D15, D16; items 4, 5, 6, 7, 9, 10, 11, 12)

Files: `internal/rules/steps.go`, `internal/rules/resolve.go`
(`resolveState.item`, `actorSheet`, `sheetOf`, `absentRead`, `evalScoped`,
`operandKinds`, `evaluation.note`, `record`, `apart`),
`internal/rules/derived.go` (`holding`, `holdingOf`, `reader.resolve`),
`internal/rules/expr.go` (`EvalContext`, `scopedResolver`, `itemValue`,
`evalTree`), `internal/rules/lookup_test.go`.

Tests first: the run halves of `TestACompareReadsACategory` (each of the
five words over an ordered category, by the list's order and not the
keys' bytes), `TestAUseThatReadsACategoryNotHeldIsRefused`,
`TestAnEntryWritesANumberPerValueOfACategory`,
`TestASheetHoldsANumberPerValueOfACategory`,
`TestALookupStepBindsTheAnswer`, `TestAnExpressionReadsAnAnswersNumber`
and `TestALookupIsRecordedInTheUse`, the last with two lookups in one use,
one in each lap of two targets, and a key that read a sheet's number. A
rehearsal of an arm that looks a chart up leaves the use's lookups as they
were (`apart`).

Breaks: the order of a category is read from its keys sorted, and the
compare test goes red; `apart` does not clone the lookups, and the
rehearsal test goes red; the lookup's `target_id` is left empty in a lap,
and the record test goes red; `absentRead` skips a `~` read, and the
refusal test goes red.

### Task 9: the projection (D17; items 7, 13, 14)

Files: `internal/perceive/projection.go` (`sameIncarnation`, `cutUse`),
`internal/perceive/ability_cut_internal_test.go`, a new
`internal/perceive/category_internal_test.go`.

Tests first: `TestACategoryIsSentAsThatActorsNumbersAre`: a party member
whole with both maps; a creature seen, with neither; a party member added
again with another category, introduced afresh, and with another number
per value, the same. `TestALookupIsCutWithTheValuesItRead`: a lookup that
read a party target's category, kept; a creature target's, removed; a
bound number, removed; two lookups for a party and a creature target, one
kept and one removed; the event the copy was cut from unchanged. The
existing test of what a cut leaves unchanged gains a lookup.

Breaks: `cutUse` judges a lookup by the use's first target, and the
two-target case goes red; `sameIncarnation` compares `categories` and not
`per_value`, and the second added-again case goes red.

### Task 10: conformance and the shipped content (D21, D22; item 17; G5)

Files: `internal/rules/conformance/conformance.go` (`buildFixtureState`,
`goldenActor`, `goldenEvent`, `compareOneEvent`, `stepDump`,
`toStepDump`), tests in `internal/rules/conformance`; under
`rulesets/tavern-brawl`: `ruleset.json`, `charts/shoving.json`,
`abilities/barge.json`, `goldens/barge-sprawled.json`,
`goldens/barge-staggered.json`, `goldens/barge-held.json`,
`goldens/compiled/barge.json`, `guide.md`;
`rulesets/dnd45e-minimal/guide.md`; `adventures/cellar-rats/actors`, its
guide and `goldens/compiled-batch.json`; and each test a search for
`mug-volley` finds that lists every ability of the ruleset.

Tests first: `TestShippedTavernBrawlLooksAChartUp`,
`TestAGoldenStatingAnotherAnswerFails`,
`TestShippedGuidesSayHowACategoryAndAChartAreWritten`.

True when done: `conformance.Run` passes on both rulesets and the
adventure conformance on both adventures; each guide says how a category,
a number written per value and a chart are written, how `compare` and
`lookup` read them, and that a lookup keyed by a bound number is shown to
the DM alone; tavern-brawl's lists `build`, `shoving` and `barge`.

Breaks: `compareOneEvent` skips a use's lookups, and a copy of the golden
stating `held` passes; `buildFixtureState` gives no category, and the
smoke pass refuses `barge`.

### Task 11: the read surface and the client (D10, D18, D19; items 7 and 15; G4)

Files: `internal/gateway/metadata.go` (`propertyJSON`, `entryJSON`,
`rulesetJSON`, `handleRuleset`) and its tests; `client/src/metadata.ts`,
`client/src/state.ts`, `client/src/fold.ts`, `client/src/app.ts`,
`client/src/player.ts`, `client/src/view/spectator.ts`,
`client/src/view/dm.ts` (the placeholder, G4), a new
`client/test/category.test.ts`, `cmd/vtt/webdist` by `task build:client`.

Tests first: `TestRulesetEndpointGivesACategoryItsValues`; in
`client/test/category.test.ts`, `a category is shown by the name of its
value`, `a number per value is shown beside each value's name`, `a lookup
is shown with its chart and its answer` and `the fold bounds a category's
key and word`; `client/test/fold-parity.test.ts` and
`client/test/fold-dump.test.ts` gain an actor holding both maps.

True when done: the client tests pass, run as `env -u CLAUDECODE bun test
test` from `client/`; a use with no lookup is written as
`client/test/use-breakdown.test.ts` holds it; the new test reads only
paths `tools/ts-mutation-inputs.py` hashes; `task build:client` has
rebuilt `cmd/vtt/webdist`.

Breaks: `actorJSON` writes `per_value` before `categories`, and the dump's
parity goes red; the panel shows a value's key where the ruleset names it,
and the first client test goes red; `useBreakdown` writes the first lookup
alone.

### Task 12: the register (D20; G1)

Files: `docs/requirements.md`. Rows A to Z under their ids; VTT-1207,
VTT-995, VTT-999, VTT-1374, VTT-1318 and VTT-1151 withdrawn and
succeeded. `check:requirements-chain` passes.

### Task 13: Phase 4a, Phase 4b, the commit, the gate, the report, the specifications (G2, G3)

`task check`, started with `/bin/sh`; Python tools as `python3 -B`, and
no `tools/__pycache__` is left. The report goes to `docs/reports/` and
says that the client's stored mutation report is out of date (G2). The
specifications: a new one for a ruleset's charts, their keys and answers,
the `lookup` step and the read in an expression; SPEC-024 (the fourth
type, `per`, the `~` sigil, the brackets, the format version); SPEC-025
(`SheetCategoryFault` and its order); SPEC-027 (what a form lists and an
entry writes); SPEC-028 (a use's refusal of a read not held, the item as
an entry); SPEC-029 (a part reading a category and a chart, and its
absence); SPEC-032 (ten steps, `compare` of a category, what a use
records); SPEC-016 (an actor's two maps, a lookup's cut); SPEC-007 (the
fields and messages); SPEC-018 (rows for the two maps' keys and words, and
for `Lookup`'s strings); SPEC-012 (`GET /api/ruleset`); SPEC-013
(`SheetCategoryFault` among `add_actor`'s checks); SPEC-022 (the panel and
the Events line), which is the specification that holds the player's panel
showing a sheet's value: it says "the player panel is the character's
sheet, laid out" and cites VTT-1217, and SPEC-012 holds the endpoint
alone.

## What the mutation gate asks

`check:mutation` mutates the changed lines of gated packages. This work
changes lines in `internal/rules`, `internal/rules/conformance`,
`internal/perceive`, `internal/engine`, `internal/gateway` and
`internal/adventure`; the implementer confirms which are gated in
`tools/mutation-scope.md`.

- `internal/rules/chart.go` is a new Go file that is not a test: `git add
  -N` it before `task check`, or the step fails by name (VTT-1380). The
  same for any other the implementer adds.
- `loadProperty` chooses by a `switch` on the type, and gremlins skips a
  `case`: the category's checks are written as `if`s before it, as every
  chain of refusals here is.
- The comparison of two category values reads `comparisons`, the map the
  number comparison reads, over the values' places: no second set of five
  functions.
- A row's cover of an ordered key is checked by walking the list once
  with a strictly-greater test on places; each boundary has a test on the
  value at it and the value after it, or `>` survives as `>=`.
- Each kind of key is chosen by an `if` on which of `number`, `category`
  and `words` the chart wrote, and each has a chart in the tests that only
  it accepts.
- `cutUse`'s test over a lookup's keys needs a lookup whose second key
  alone holds the withheld operand, or a loop that stops at the first key
  survives.
- Run `go clean -cache` before and after the gate.

## For the owner

The points this plan decided by preference, each of which he may rule
otherwise without moving a task:

1. **D4:** the sigil of a category read is `~`. That a category takes a
   sigil of its own is forced; the character is not.
2. **D9:** a second function, `SheetCategoryFault`, rather than a wider
   `SheetKeyFault`.
3. **D11:** a chart's rows are written by the first key with the second
   key's `answers` inside each, rather than as a flat list of answers each
   naming both keys; and a chart has a `name` and a `description`.
4. **D18:** `GET /api/ruleset` serves each entry's categories and numbers
   per value and each chart's id, name and description, and not a chart's
   rows.
5. **D19:** the Events line's punctuation, and a number per value drawn
   in the list a derived value's parts are drawn in.
6. **D21:** the names and numbers of `build`, `shoving` and `barge`, and
   three goldens rather than two.

And one point that is not a preference and that he should know before he
signs: by D17 and VTT-1402, `barge`'s lookup is keyed by `$shove` and so
reaches the DM's and the agent's logs alone; a player is sent the die and
the outcome (G6). The ticket leaves this to ADR-012 §16.

## For Phase 4a

The agent reads `go doc ./internal/rules`, the schemas and the guides, not
the source. It is told that `go-arch-lint` and semgrep bind its tests, and
is given the tree's hash. Worth breaking: a chart whose second key's rows
differ in order between two first-key rows; an open last row on both keys
at once; a lookup inside a lap keyed by the target's category when one
target of two holds none; a label keyed into a words key after a branch
that bound it in one arm; a per-value read whose `~` index reads the item
while the number is the target's; a derived part reading a chart whose key
reads another derived value that is absent; an entry extending one that
wrote bands; an actor added with `per_value` under a key a form lists; a
category held by a creature a player has never seen, read off that
player's log; `lookup(` with a key named `lookup`; a value key that is
also a function's word, `max`, `floor` or `count`.

## For Phase 4b

Read against the final tree: every sentence of D5, D11, D13, D14, D15 and
D17; D21's three goldens against a run; each guide against its ruleset;
row U against `cutUse`; that no Go file and no `.proto` names a category,
a value of one or a chart (G3); that no comment added says what the code
used to do.
