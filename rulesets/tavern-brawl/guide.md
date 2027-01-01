# Tavern Brawl

A minimal, deliberately silly ruleset for a bar fight. It exists to exercise
every feature of the ruleset format (P4: the platform is provably generic
across game systems) — not to be a serious combat system. Run it exactly
like any other ruleset: load it, add actors with the stats it declares, and
resolve `use_ability` commands against it.

Every ability below is a targeting and a procedure: the steps a use runs, in
the order they are written. The steps abilities share stand in this
ruleset's OWN `procedures/`, borrowed from no other ruleset. See "Procedures"
below for what a step is and for the two this ruleset shares; see
"Abilities" for what each ability runs.

## Properties

Every property this ruleset declares is in `ruleset.json` with its key, its
type, what the table calls it and what it means. Read them with
`get_ruleset`, which answers what `GET /api/ruleset` answers: the
descriptions there are this ruleset's own account of each property, and this
guide does not repeat them. In `add_actor` and in a statblock, a number
property goes in `attributes` and a resource property in `resources`, with
its current value and maximum, a category property in `categories` by the
key of one of its values, as a patron's `build` is `slight`, `sturdy` or
`hulking` (see "Categories and charts" below), and the actor's abilities are
its `references` in `moves`, each naming its ability by its id as its `entryId`
(`get_ruleset` lists them), the reference's id the ability's id:
`use_ability` refuses an actor any ability its sheet does not hold by
reference in `moves`, so an actor that holds none can use none.

Every `add_actor` also names a `teamId`: the id of a team this campaign
holds. A team belongs to a campaign, not to this ruleset: `get_state` lists
them under `Teams` and `add_team` adds one, each team after the first
stating how it stands toward every team held.

## Conditions

- **dazed-by-ale** — stumbling, slow, easy to rattle. Purely a DM-narrated
  marker (conditions carry no mechanical enforcement of their own); applied
  automatically once `drink` goes non-zero, and directly by `chair-swing` on
  a solid hit and by `tackle` when its user chooses `rattle` (getting clocked
  with a chair is disorienting all by itself, independent of anything it
  happens to spill on you).

## Procedures

An ability's `targeting` says how far it reaches and how many it may be aimed
at. Its `procedure` is a list of steps, run top to bottom. A `roll` rolls an
expression and keeps the total under a name; a `compare` holds a kept number
against another and keeps the label of the side it fell on; an `outcome` puts
that label on record for the target; a `branch` runs the steps under the label
a comparison kept and no others; an `effect` changes a resource or an item, or
puts on or takes off a condition; `each` runs its steps once for every target;
a `call` runs a shared procedure with the values the ability hands it. A later
step reads a kept total as `$name`, except under a `compare`'s `against`: what
a number is compared against reads a sheet's numbers and literals only, and a
ruleset in which an ability runs an `against` that reads a `$name`, in its own
steps or in a procedure it calls, does not load. A procedure no ability calls
is checked for the shape of its steps, its `{placeholders}`, its calls being
declared and its calls making no cycle, and for nothing else: what its
expressions hold, whether they parse included, is checked as an ability runs
them.

A `roll` also keeps its dice, and a later step reads them with a reading:
`sum`, `count`, `max` or `min` of the roll's name, over every die or over
those a condition picks, as `count($mugs where face at_least 5)`. The
condition is one comparison, spelled with a `compare`'s words (`at_least`,
`more_than`, `at_most`, `less_than`, `equal`), of `face`, what a die shows, or
of `rank`, a die's place among the dice of its roll, the highest at 1 and dice
that show the same in the order rolled. What it is compared with reads
literals, a sheet's numbers, the item's values, a `$name` and other readings.
A reading rolls nothing, and one over no die is 0. A roll's dice are every die
its expression rolled, one that sets how many dice are rolled or their size
included, and a reading reads what each die shows, whatever the expression
adds to it, takes from it or multiplies it by; `$name` reads the total. It
stands in a `let`, which keeps the value of an expression that rolls nothing
under a name, in an effect's `by` and in an `each`'s `times`, and nowhere
else. A use records each reading under its roll. A player's log is sent a
reading that read dice, literals and the sheets that log is sent, and no
reading that read a `$name`. A procedure is handed a roll through a parameter
of kind `roll`: the call writes, bare, the name its own `roll` step kept or
that it was itself handed, and the procedure reads the total as `$<parameter>`
and the dice in a reading. An `outcome` states its number from a roll's total
or from a `let` that holds a reading. `bands` keeps the label of the first
band a kept number falls in, each band an `up_to` and a label, the last with
no `up_to`.

This ruleset shares two procedures, and every name in them models THIS
ruleset's own drink-brawl idea in its own words.

- **footing-contest** (`attack_stat`: number) — the swing against balance:
  rolls `1d20 + @caster.<attack_stat>`, compares the total against the
  target's `footing`, and records `hit` when it is at least that and `miss`
  otherwise. Its result is that label, which the ability calling it
  branches on.
- **mugs-landed** (`thrown`: roll) — how many of a fistful of mugs land: it
  is handed a roll and counts its dice that show 5 or more, as
  `count($thrown where face at_least 5)`. Its result is that count.

## Categories and charts

This ruleset declares one category, `build`, and one chart, `shoving`, and
**Barge** looks the chart up. This section says how each form is written, with
this ruleset's own files as its examples where it has them; `soak`, `spill`,
`reach`, `die` and `heft` are no properties of this ruleset and show forms it
does not use.

A `category` property holds one word of a list, where a number property holds
a number. `ruleset.json` declares it with its `values`, each a `key` and the
`name` the table reads, and with `ordered`, written `true` or `false`: when it
is `true` the values run from the first written to the last, and a step may
ask whether one stands before another.

```json
{ "key": "build", "type": "category", "ordered": true,
  "name": "Build",
  "description": "How much patron there is to move, from slight through sturdy to hulking. A barge is looked up by it.",
  "values": [
    { "key": "slight", "name": "Slight" },
    { "key": "sturdy", "name": "Sturdy" },
    { "key": "hulking", "name": "Hulking" } ] }
```

A sheet holds a category under `categories`, by the key of one of its values:
in `add_actor`, `"categories": { "build": "sturdy" }`, and the same in an
adventure's actor file. A catalogue entry holds one under `values`, as a
string, when its form lists the property; a category a form lists is its
entries' and no sheet's. A log that is sent an actor's `attributes` is sent
its `categories` with them.

A `number` property is written per value of a category by naming the category
as its `per`. It is then one number for each value of that category and never
one number alone.

```json
{ "key": "soak", "type": "number", "per": "spill",
  "name": "Soak", "description": "How much of each kind of spill a patron shrugs off." }
```

A sheet holds such a number under `perValue` in `add_actor`, one number for
every value of the category under `numbers`, as `"perValue": { "soak": {
"numbers": { "ale": 2, "water": 0 } } }`; an adventure's actor file writes
`per_value`, with the numbers directly under the property's key. A log is
sent it with the actor's `attributes`, as it is sent a category. A catalogue
entry whose form lists the property writes it under `values`: an object
holding one number for each value or, over an ordered category, a list of
bands, each an `up_to` naming a value and a `value`, the last band with no
`up_to`.

```json
{ "values": {
    "reach": 1,
    "spill": "ale",
    "die": { "slight": 6, "sturdy": 8, "hulking": 12 },
    "heft": [ { "up_to": "sturdy", "value": 1 }, { "value": 3 } ] } }
```

An expression reads a category with `~`, as `~target.build`, and a number
written per value with a word in brackets after its `@` read: one of the
category's values, as `@target.soak[ale]`, or a `~` read of that category, as
`@item.die[~target.build]`, the item's die for the build the target holds. In
a step both are written with `caster.`, `target.` or `item.`; in a part of a
derived property they are bare, as `~build` and `@soak[ale]`. A category is no
number: a `~` read stands in brackets, as a key of a lookup and in a `compare`
step, and nowhere else. Neither read stands in a `default_max_expr` or in a
threshold's `when`. A use whose step reads a category or a number per value
that the actor's sheet does not hold is refused, naming the actor and the
property.

A `compare` step reads a category when its `compare` begins with `~`. Its
`against` is then one value of that category, written as the word it is, and
the step keeps `then` or `else` as it does for a number. Over an ordered
category the five words of `is` go by the values' places in the list, so
`at_least` against `sturdy` holds for `sturdy` and for `hulking`; over one
that is not ordered only `equal` loads.

```json
{ "compare": "~target.build", "is": "at_least", "against": "sturdy",
  "then": "solid", "else": "light", "as": "frame" }
```

A chart is a file `charts/<id>.json` that says what one or two `keys` come
to. Each key has a `name` and is of one kind: `"number": true`, `"category"`
naming a category property, or `"words"`, a list of words the chart writes
itself. `answer` says what every answer holds: `word`, `true` or `false`, and
`numbers`, the names of its numbers. `rows` is written by the first key. Over
a number key each row has an `up_to`, ascending, and the last row has none and
takes everything above. Over a category or the chart's own words each row
names one value with `is`, every value once; over an ordered category the
rows may instead reach `up_to` a value, the last with none. A row of a chart
of one key holds the answer itself, and a row of a chart of two holds
`answers`, written by the second key in the same way. So every combination of
the keys' values has one answer, and a chart that leaves one out or gives one
twice does not load.

```json
{ "id": "shoving", "name": "Shoving",
  "description": "What a shove does, by how hard it lands and how much patron it lands on.",
  "visibility": "seen",
  "keys": [
    { "name": "push", "number": true },
    { "name": "build", "category": "build" } ],
  "answer": { "word": true, "numbers": ["spilled"] },
  "rows": [
    { "up_to": 9, "answers": [
        { "word": "held", "spilled": "0" } ] },
    { "up_to": 15, "answers": [
        { "up_to": "slight", "word": "sprawled", "spilled": "2" },
        { "word": "held", "spilled": "0" } ] },
    { "answers": [
        { "up_to": "sturdy", "word": "sprawled", "spilled": "$push - 14" },
        { "word": "staggered", "spilled": "1" } ] } ] }
```

A chart states who reads it, under `visibility`, as one of two words and
with no default: a chart that states neither does not load. `"seen"` is every
participant's: `get_ruleset` answers its `keys`, its `answer` and its `rows`
to a player and a spectator as it does to the DM and the agent. `"dm"` is
answered to the DM and the agent alone: a player and a spectator are answered
such a chart's id, name, description and visibility, with its keys, its
answer and its rows absent. A chart's name and description go to every
participant whichever word it states, and a lookup of it answers the same
either way. What a player's or a spectator's log is sent of a lookup does not
change with the word either.

An answer holds `word` exactly when the chart states one, and a string for
each of its `numbers`. The string is an expression of the chart's number
keys, each read as `$<key's name>`, and it reads nothing else: no die, no
sheet and no other chart. An open last row that reads its key, as `$push -
14` above, is how a chart says what lies beyond its last bound.

A `lookup` step looks a chart up. Its `keys` gives every key of the chart by
its name: a number key an expression that rolls nothing and holds no reading,
which may read a `$name`; a category key a `~` read of that category; a key
of the chart's own words the bare name of a label an earlier step kept.
`word` names what the answer's word is kept under, a label a `branch` or an
`outcome` then reads, and is written exactly when the chart states a word.
`numbers` names, for each number of the answer the step takes, what it is
kept under, read afterwards as `$name`; it may take none. An `outcome` does not
state its number from one a lookup kept.

```json
{ "lookup": "shoving",
  "keys": { "push": "$shove", "build": "~target.build" },
  "word": "result",
  "numbers": { "spilled": "spill" } }
```

An expression reads one number of an answer as `lookup(<chart>, <number>,
<key>: <value>, ...)`: the chart's id, the number's name, then every key with
its value, a number key an expression, a category key a `~` read and a key of
the chart's own words one of those words, as `lookup(shoving, spilled, push:
@caster.brawn + 10, build: ~target.build)`. It stands in a step's expression,
as in a `roll`, a `let` or an `each`'s `times`, and in a part of a derived
property, where its reads are bare; it stands in no `default_max_expr` and no
threshold's `when`.

A use records each `lookup` step it ran under `lookups`, in the order run:
the chart, each key with the value it was given and what that value read, the
answer's word, every number of the answer and, inside `each`, the target of
the lap. A `lookup(...)` in an expression adds none. A player's or a
spectator's log is sent a lookup only when every value its keys read is a
category or a sheet's number that log is sent, and none whose key read a
`$name` or was given by a label: a lookup keyed by a number the procedure
kept, a roll's total among them, or by a label a step bound, is shown to the
DM and the agent alone.

This ruleset holds one chart.

- **shoving** (`push`: number, `build`: the category `build`) — what a shove
  does, by how hard it lands and how much patron it lands on. A `push` of 9
  or less is `held` and spills nothing, whatever the build. One of 10 to 15
  leaves a `slight` patron `sprawled`, spilling 2, and is `held` against a
  `sturdy` or a `hulking` one. One of 16 or more leaves a `slight` or a
  `sturdy` patron `sprawled`, spilling the push less 14, and a `hulking` one
  `staggered`, spilling 1.

## Questions

An `input` step stops a use and asks. It states `ask`, whom it asks: the
`caster`, the `target` of its lap or the `dm`, and `question`, the words the
table reads. The use then waits in the log with every die it has rolled and
no change of a sheet, not even its own cost. The reply carries it on from
there, no die is rolled again, and the changes land together when the last
question has its reply. What an `input` reads of a sheet it reads as the
use's own cost and earlier steps will have left it, as any step does, though
`get_state` shows the sheet unchanged until then. An `input` is one of seven
kinds.

`one` is a choice of one of its `options`. Its `as` keeps the `label` of the
one chosen, which a `branch` or a `lookup` reads. An option may hold an `if`,
one comparison whose `is` is one of a `compare`'s words and whose `value` and
`against` are expressions, either of which may read a kept `$name`, and
neither is a category on its own. An option whose `if` is false is not
offered. When every option holds an `if`, `none` is the label kept when none
is offered:

```json
{ "input": "one", "ask": "caster", "question": "What does the blow do?",
  "options": [
    { "label": "down", "name": "Knock them down" },
    { "label": "spill", "name": "Spill more of their drink",
      "if": { "value": "#target.drink", "is": "at_least", "against": "1" } }
  ], "as": "followed" }
```

`several` is any number of its options, none included, whose `cost`s are
together at most its `budget`. Each option has an `as` of its own, which
keeps `chosen` or `left` for a `branch`, and may hold an `if` as above. A
reply names the chosen ones in `options` by their `as`, which the question
shows as `label`, and leaves `options` out when it chooses none:

```json
{ "input": "several", "ask": "caster", "question": "Spend up to three.",
  "budget": "3",
  "options": [
    { "as": "push", "name": "Push them", "cost": "1" },
    { "as": "daze", "name": "Daze them", "cost": "2" }
  ] }
```

`number` is a whole number from `at_least` to `at_most`, read as `$name`.
`none` is the number kept when that range is empty, and it is required when a
bound reads anything:

```json
{ "input": "number", "ask": "caster", "question": "How much stamina?",
  "at_least": "0", "at_most": "#caster.stamina", "none": 0, "as": "spent" }
```

`target` is an actor on the board within `range` squares of the one using the
ability. `among` is `others`, which leaves out the user and every target the
use named, or `any`. `aim_at` is a list as an ability's is, of how an actor
stands to the one using the ability, whoever is asked. It holds as written
for a question asked of a creature or of the DM. A player's character on that
one's team is offered actors by whether they are on that team and by nothing
more, and one on another team is offered any actor in reach. A reply of the
DM's or the agent's for a player's character is held to the whole list, so an
actor the question offers may be refused. A question asked of a player's
character offers nobody that character does not perceive, whoever replies;
one asked of a creature or of the DM is not held to sight:

```json
{ "input": "target", "ask": "caster", "question": "Who is next?",
  "range": 1, "among": "others", "aim_at": ["enemy"], "as": "second" }
```

What it keeps is read by an `each` over `chosen`, whose lap has the chosen
one as its target:

```json
{ "each": "chosen", "from": "second", "steps": [
  { "effect": "resource_change", "resource": "drink", "by": "1",
    "on": "target" }
] }
```

`ruling` is the DM's decision between its options, and asks nobody else. It
is otherwise as `one` is:

```json
{ "input": "ruling", "ask": "dm", "question": "Is there cover?",
  "options": [
    { "label": "covered", "name": "Yes" },
    { "label": "open", "name": "No" }
  ], "as": "shelter" }
```

`text` is typed text. The table reads it in the log, and no step reads it:

```json
{ "input": "text", "ask": "target", "question": "What do you shout?",
  "as": "shout" }
```

`item` is an item on the `sheet` of the `caster` or the `target`, in one of
`places` and, when `forms` is written, of one of those forms. What its `as`
keeps is read by an effect that changes items alone. Asked of a player's
character about another's sheet, it offers only what lies in a place others may
choose from, and nothing when that character does not perceive the other. Its
place and its form here are the ones "Buffers, spills and items" declares:

```json
{ "input": "item", "ask": "caster", "question": "Which flask do you grab?",
  "sheet": "target", "places": ["satchel"], "forms": ["flask"], "as": "grabbed" }
```

No expression of an `input` holds a die or a reading. An `input` with nothing
to offer asks nothing, and the use goes on: `one`, `ruling` and `number` keep
their `none`, every option of a `several` keeps `left`, an `each` over the
`chosen` of a `target` runs no lap, and an effect on the item of an `item`
changes nothing. A `several` whose every offered option
costs more than its budget still asks.

While a question is open the table waits: no command changes the board or a
sheet, yours included. Talk, notes, sessions and who plays whom go on.
`get_state` holds the open use under `Waiting`, with its `use_id` and the
question with its `ordinal`, and `reply_to_question` names both, in `useId` and
in `given`, beside the one field the question asks for: `option`, `options`,
`number`, `targetId`, `text` or `referenceId`. A reply after which a later step
refuses the use is refused, and the question stays open. A question asked of a
character is replied to by a player who controls it, by the DM or by the agent,
and one asked of the DM by the DM or the agent. `break_off_use` ends the use
with nothing changed.

One ability of this ruleset asks: **Tackle** asks its user, on a hit, which
of two results the target suffers.

## Buffers, spills and items

No resource of this ruleset has a buffer or a spill, and no sheet of it holds
items. The format holds both, and this section says how they are written. Its
examples are no shipped ruleset's.

A resource may name another as its `buffer` and another as what it
`spills_into`, each by its key. A lowering of a resource takes from its buffer
first, down to the buffer's minimum, and the rest from the resource; a raising
and an ability's cost leave the buffer alone. What a change cannot take at the
resource's minimum or maximum is asked of the one it spills into, as a change
of its own. A buffer a sheet does not hold takes nothing, and a use that would
spill into a resource the sheet does not hold is refused. A resource's minimum
is 0 unless a sheet states another as `min`, beside its `current` and `max`.

```json
[ { "key": "vigor", "type": "resource", "name": "Vigor",
    "description": "How much a creature can take.",
    "buffer": "ward", "spills_into": "strain", "thresholds": [] },
  { "key": "ward", "type": "resource", "name": "Ward",
    "description": "What is lost before any vigor is.", "thresholds": [] },
  { "key": "strain", "type": "resource", "name": "Strain",
    "description": "What is lost once no vigor is left.", "thresholds": [] },
  { "key": "burn", "type": "number", "name": "Burn",
    "description": "How hard what a flask holds burns." } ]
```

A use's `resourceChanged` states as `delta` what was asked of that resource and
as `changed` what it came to. One that took from a buffer names the resource it
was taken for as `bufferOf`, and one that spilled over names the resource it
came from as `spilledFrom`. The resource a step names is always stated, with a
`delta` of 0 when its buffer took all of it.

A form may keep a `tally`: a number each item of it holds of its own on a
sheet, such as how many gulps a flask has left. Every reference to an entry of
such a form states its tally wherever it enters a sheet, 0 included, and a
reference to any other states none. An ability's `usage` may spend the tally of
the item it is used through, and a use the item has too little left for is
refused. Its steps read what that item has left as `#item.tally`.

```json
{ "key": "flask", "name": "Flask",
  "description": "Something drunk from or thrown.",
  "properties": ["burn"],
  "tally": { "name": "Gulps", "description": "How many gulps it has left." } }
```

```json
{ "id": "firewater", "name": "Firewater",
  "description": "A flask of something that should not be drunk.",
  "form": "flask", "values": { "burn": 2 } }
```

A place of items states `others_may_choose`, `true` or `false`, and has no
default. It settles one thing: whether a player's character may be asked to
choose among what lies there on another's sheet. The sheet's own character, the
DM and a creature the DM plays choose among all of it.

```json
{ "key": "satchel", "name": "Satchel",
  "description": "What a creature has within reach.",
  "forms": ["flask"], "copies": true, "others_may_choose": true }
```

Four effects change items. `change_item` puts one in a `place` of its sheet,
sets its `state` or adds `by` to its tally. `move_item` puts one on the sheet
of the `caster` or the `target`, in a `place`, with the tally it has.
`remove_item` takes one away. `add_item` puts a new one of an `entry` on a
sheet, with a `tally` where its form keeps one. The `item` the first three
change is `used`, the one the use goes through, or the name an `item` input
keeps. A change that does not fit the sheet it lands on, as a second copy in a
place that holds each once, refuses the whole use. An added item's reference id
is its entry's. An item that lands on a sheet already holding its id gets that
id followed by `-2`, or the next number free.

```json
{ "id": "top-up", "name": "Top Up", "description": "Fill a flask by a gulp.",
  "usage": "at_will", "item": { "place": "satchel", "form": "flask" },
  "aim_at": ["own_team"], "targeting": { "range": 0, "max_targets": 1 },
  "procedure": [ { "effect": "change_item", "item": "used", "by": "1" } ] }
```

```json
{ "id": "hurl", "name": "Hurl", "description": "Throw a flask, and all it holds.",
  "usage": { "tally": { "cost": 1 } },
  "item": { "place": "satchel", "form": "flask" },
  "aim_at": ["enemy"], "targeting": { "range": 3, "max_targets": 1 },
  "procedure": [
    { "each": "target", "steps": [
      { "effect": "resource_change", "resource": "vigor",
        "by": "0 - @item.burn * (#item.tally + 1)", "on": "target" },
      { "effect": "add_item", "entry": "firewater", "place": "satchel",
        "tally": "1", "on": "target" } ] },
    { "effect": "remove_item", "item": "used" } ] }
```

An ability in which anyone but its target chooses from the target's sheet
states `noticed`, and no other ability does. `true` tells the one it is used on
of the use as of any other. `false` sends that one's log nothing of it, whether
it succeeds or fails: only the sheet changes. But a question asked of that one,
or asked before a reply names it, is sent to it, and so is that question's end.
Either way the question and its reply say which item was chosen to the DM, the
agent and the one asked alone. A member of the party is sent the sheet of each
other member it sees, and so what one of them has taken. Say more yourself if
the table should know.

```json
{ "id": "filch", "name": "Filch",
  "description": "Take something from a creature's satchel, unseen.",
  "usage": "at_will", "noticed": false,
  "aim_at": ["neutral", "enemy"], "targeting": { "range": 1, "max_targets": 1 },
  "procedure": [ { "each": "target", "steps": [
    { "input": "item", "ask": "caster", "question": "What do you take?",
      "sheet": "target", "places": ["satchel"], "as": "taken" },
    { "effect": "move_item", "item": "taken", "to": "caster",
      "place": "satchel" } ] } ] }
```

## Abilities

Every ability reaches 1 square and one target unless it says otherwise.

- **Fists** — calls `footing-contest` with `brawn`: an at-will attack. On a
  hit, splashes one point of `drink` onto the target (getting punched near
  a full mug rarely ends cleanly). A miss does nothing.
- **Chair Swing** — calls `footing-contest` with `brawn`: a limited-use
  attack (costs 1 `stamina`). On a hit, rolls `1 + 1d4`, splashes that many
  points of `drink` on the target AND applies `dazed-by-ale` directly — a
  good hit dazes on its own, whether or not the `drink` threshold would
  have caught it too (it won't double up: the condition is idempotent, see
  below). A miss rolls no splash.
- **Mug Volley** — an at-will ability that reaches 3 squares: rolls `4d6`,
  one die a mug, and calls `mugs-landed` with the roll. No mug landing is
  `wide` and does nothing; one or more is `soaked`, and splashes one point
  of `drink` on the target for each mug that landed. Its outcome states how
  many landed, so its line reads `soaked, rolled 2` for two mugs.
- **Barge** — an at-will ability: rolls `1d20 + @caster.brawn` and looks
  `shoving` up by the total and the target's `build`. `sprawled` and
  `staggered` each splash on the target the points of `drink` the chart
  gives; `held` does nothing. Its outcome states the roll, so its line reads
  `sprawled, rolled 18`. A target whose sheet holds no `build` cannot be
  barged: the use is refused, naming the target and the property. The lookup
  is keyed by the roll, so it is shown to the DM and the agent alone.
- **Tackle** — calls `footing-contest` with `brawn`: an at-will attack. On a
  hit it asks its user what the tackle does: `soak` splashes two points of
  `drink` on the target, and `rattle` applies `dazed-by-ale` directly. A miss
  asks nothing and does nothing.
- **Sober Up** — no roll: an at-will, self-targeting (range 0) ability
  that drains the caster's own `drink` to exactly zero, clearing
  `dazed-by-ale` if the threshold had applied it.
- **Splash of Water** — no roll: an at-will ability that removes
  `dazed-by-ale` from a target directly, independent of their `drink`
  level (a friend snapping you out of it, not the ale itself running out).

### Whom an ability may be aimed at

This ruleset sorts aim by team (`aim_by_team` in `ruleset.json`), so every
ability states `aim_at`: the relations it may be aimed at, by how the
target's team stands to the team of the one using it. `own_team` is the
user itself and anyone on its team; `allied`, `neutral` and `enemy` are
anyone on another team, as the two teams stand. `get_ruleset` answers the
list as each ability's `aimAt`.

- **Fists**, **Chair Swing**, **Mug Volley**, **Barge**, **Tackle** and
  **Splash of Water** may be aimed at all four: a brawl is among friends as
  much as strangers.
- **Sober Up** may be aimed at `own_team` and `allied`.

A DM's or an agent's use at any other target is refused, and the refusal
says how the two stand. So is one at another creature while either is on no
team: put it on one with `set_actor_team` first.

A player's use is judged only by whether its target is on the acting
creature's own team, since a player is told of no other team, and its
refusal names no creature and no team. A use outside the own team goes
through whenever the ability may be aimed anywhere outside it, and whether
that patron was fair game is yours to rule at the table.

## A worked example

A patron with `brawn: 3` swings a chair (`chair-swing`) at a target with
`footing: 10` and `drink: 0`. `footing-contest`'s roll is
`1d20 + @caster.brawn`; suppose it comes up 19 (hit). The batch:
`AbilityUsed` (testimony: under `rolls` the attack roll and the `1 + 1d4`
splash roll, each as written with the total it came to; under `compared`
the target's `footing`, the number the attack was held against; under
`outcomes` the target with `hit`), a `ResourceChanged` spending 1 `stamina`
from the caster, a `ResourceChanged` raising the target's `drink` by the
splash rolled, and a `ConditionApplied` for `dazed-by-ale` (from the
ability's own effect step — since the target wasn't already dazed, the
`drink` threshold's own apply check is then a no-op, not a duplicate
event). A change that rolls no dice, like Fists' one point of `drink`, is
in no roll: its `ResourceChanged` alone states it.
