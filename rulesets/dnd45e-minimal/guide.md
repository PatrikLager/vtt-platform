# D&D 4.5e (Minimal)

Patrik's 4.5e house-rules conventions, demo-minimal slice: a goblin fight's
worth of content — enough to run a real skirmish through `use_ability`, not
a full 4.5e character-building system. `1d20 + attack stat + proficiency`
vs a named defense; NO half-level bonus anywhere (it's stripped from both
attacks and defenses in this house system, since they cancel out); bloodied
at half hp. The proficiency bonus is the weapon's, and this slice has no
enhancement bonus. The catalogue lists the weapons and armor with their
numbers, and a sheet refers to the entries a creature wields, wears and
carries (see "Equipment" below). Every attack is made with a weapon the
creature wields and reads that weapon's numbers: its proficiency bonus, its
damage dice and how far it reaches (see "Attacking with a weapon" below).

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
its current value and maximum. A property a form lists is a weapon's or an
armor's, held by its catalogue entry: `add_actor` refuses a creature whose
`attributes` hold one, and an adventure whose statblock holds one does not
load. A derived property is computed and goes in neither: Armor Class,
`ac`, is the one here (see "Armor Class" below).

### Equipment

A creature's weapons and armor are references on its sheet. Each names a
catalogue entry by its id and the place on the sheet that holds it:
`wielded` holds the weapons it has ready, `worn` its armor, and `carried`
the weapons and armor it has with it but is not using. `get_ruleset` lists
the places and the catalogue, and a player's sheet lists what the three
hold under "Equipment" on its "Character" page, each line naming its place,
as "Longsword (Wielded)". A reference copies nothing of its entry: a
longsword's numbers stay the catalogue's, and an attack made with it reads
them there. Where a reference is decides which attacks a creature can make:
an attack is made only with a weapon in `wielded`, so a crossbow moved to
`carried` is not shot until it is drawn into `wielded` again. Move it when
the fiction does. It decides Armor Class too: a suit of armor in `worn`
adds its armor bonus, and the same suit in `carried` adds nothing.

A place holds as many references as you put there. `wielded` and `carried`
hold one entry more than once (a goblin with two scimitars wields both, each
under its own reference id); `worn` holds each entry once, so a second
reference to chainmail a creature already wears is refused. None of the
three names a state, so a reference here carries none: leave `state` out,
or the command is refused.

- **Adding.** `add_actor`'s `references` gives a new creature its
  equipment, each reference under an id you choose, which is the sheet's
  own: two sheets may use one id (both goblins' statblocks below hold
  their armor under the id `leather-armor`, its entry's id, as every
  statblock here names a reference). `add_reference` adds one
  to a creature already in play.
- **Changing.** `change_reference` moves a reference to another place: send
  the place it moves to, as a longsword from `wielded` into `carried`. The
  reference keeps its entry; to swap a longsword for a scimitar,
  `remove_reference` the one and `add_reference` the other.
- **Removing.** `remove_reference` takes one off the sheet.

Two abilities move a weapon in play: `draw-weapon` takes a weapon from
`carried` into `wielded`, and `disarm` takes one from the target's `wielded` to
the user's `carried`. Nothing here lies on a floor: a weapon is on somebody's
sheet or it is gone.

No player is sent a message of a reference you add, change or remove: whoever
is sent the sheet sees it there, once you make it. Narrate it if the table
should know. A use of `draw-weapon` or `disarm` is told as any use is; among
the players, which weapon is told to the one who chose it.

### Attacking with a weapon

Each attack draws the weapon it is made with from `wielded`:
`longsword-strike`, `staggering-blow`, `disarm` and `goblin-scimitar` a
`melee_weapon`, and `crossbow-shot`, `goblin-shortbow` and `hunters-flurry`
a `ranged_weapon`. `rally` draws none, and `draw-weapon`, which readies a
weapon, none. `get_ruleset` answers, for each
ability, the place and the form of the item it draws.

A `use_ability` of an attack names, as `referenceId`, the reference on the
caster's sheet to the weapon it is made with: one in `wielded` whose entry is
of the form the attack draws, such as the fighter's `longsword` for
`longsword-strike`. The attack then rolls `1d20`, the caster's stat and that
weapon's proficiency bonus, deals the weapon's damage dice and what the power
adds (a `disarm` deals no damage), and reaches as far as the weapon does: a
melee weapon its `reach`, a ranged one its `range`. `use_ability` refuses,
appending nothing, an attack that names no reference, a reference the sheet
does not hold, one in another place, or one whose entry is of the other form,
and a `rally` or a `draw-weapon` that names a reference at all. A creature
wielding two weapons of one form makes the attack with whichever one the use
names.

### Armor Class

Armor Class, `ac`, is computed: a creature's `base_ac`, the number its
statblock sets, plus the `armor_bonus` of each suit of armor its sheet
holds in `worn`. The fighter's `base_ac` of 11 and its chainmail's bonus
of 6 make an Armor Class of 17, and with the chainmail moved to `carried`
it is 11. `ac` is never set on a sheet: `add_actor` with `ac` among its
`attributes` is refused, and an adventure whose statblock holds it does
not load. A creature's `base_ac` is set when it is added and no command
changes it afterwards; in play its Armor Class moves with what it wears,
which `add_reference`, `change_reference` and `remove_reference` change.
`get_derived_values` answers a creature's Armor Class with its
two parts, "Base" and "Armor", and a player's sheet draws the same under
"Defenses".

### Temporary hit points

`temp_hp` stands before `hp`: a blow takes from it first and the rest from
`hp`, and a `rally` raises `hp` alone. `bloodied` and `dying` go by `hp` alone,
whatever `temp_hp` stands at. Nothing here gives any: a creature has them when
`add_actor` or its statblock puts them among its `resources`, as `"temp_hp":
{"current": 5, "max": 5}`, and none when its sheet holds no `temp_hp`.

## Conditions

- **bloodied** — at or below half hp; a pure marker (some 4.5e powers key
  off it, none in this slice do yet). Applied/removed automatically by the
  `hp` resource's threshold.
- **dying** — at 0 hp, unconscious and failing; needs stabilizing or
  healing. Applied/removed automatically by the `hp` resource's threshold.
- **dazed** — can act only once per turn, grants combat advantage, no
  opportunity actions. Applied directly by `staggering-blow` on a hit (not
  threshold-driven — it's a mechanical result of the attack, not a hp
  level). Remove it manually (`remove_condition`) when the DM judges the
  effect has run its course — this ruleset's conditions carry no automatic
  duration or save-ends timer of their own (conditions are DM-narrated
  markers; the platform tracks structurally only).

**Conditions are narration, not enforcement.** The engine tracks which
conditions are on which actor, and fires `bloodied`/`dying` automatically
off the `hp` resource's thresholds — but it never READS a condition
anywhere inside `use_ability`'s resolution. A `dying` (0 hp) or `dazed`
actor can still be the caster of any ability its sheet holds, OR the
target of any ability, with no rejection, no penalty, nothing: the
platform will happily let a creature at 0 hp swing a weapon, or let a
`dazed` actor act as many times as the DM calls `use_ability` for it.
"Unconscious and failing" (`dying`) and "can act only once per turn"
(`dazed`) describe what the FICTION says that creature can do, not a rule
the engine enforces. Stopping a dying goblin from striking back, or
capping a dazed fighter at one action, is entirely on the DM's narration
at the table — the same call a human DM would make, just without any
engine backup.

## Procedures

An ability's `targeting` says how far it reaches and how many it may be aimed
at; a weapon attack's range is `@item.reach` or `@item.range`, the reach or
range of the weapon it is made with. Its `procedure` is a list of steps, run
top to bottom. A `roll` rolls an expression and keeps the total under a name; a
`compare` holds a kept number against another and keeps the label of the side
it fell on; an `outcome` puts that label on record for the target; a `branch`
runs the steps under the label a comparison kept and no others; an `effect`
changes a resource or an item, or puts on or takes off a condition; `each` runs
its steps once for every target; a `call` runs a shared procedure with the
values the ability hands it. A later step reads a kept total as `$name`, except
under a `compare`'s `against`: what a number is compared against reads a
sheet's numbers and literals only, and a ruleset in which an ability runs an
`against` that reads a `$name`, in its own steps or in a procedure it calls,
does not load. A procedure no ability calls is checked for the shape of its
steps, its `{placeholders}`, its calls being declared and its calls making no
cycle, and for nothing else: what its expressions hold, whether they parse
included, is checked as an ability runs them.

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
or from a `let` that holds a reading. No ability of this ruleset reads its
dice.

This ruleset shares two procedures, and both model THIS ruleset's own
attack-roll-against-a-defense idea in its own words.

- **weapon-attack** (`attack_stat`: number, `defense`: number) — the
  universal attack roll: rolls
  `1d20 + @caster.<attack_stat> + @item.proficiency`, the proficiency bonus
  being that of the weapon the attack is made with, compares the total
  against the target's named `defense`, and records `hit` when it is at
  least that and `miss` otherwise. Its result is that label, which the
  ability calling it branches on. Every attack in this slice —
  goblin-scimitar, goblin-shortbow, longsword-strike, crossbow-shot,
  hunters-flurry, staggering-blow and disarm — calls this SAME procedure, so they
  differ only in which stat and which defense they hand it. This is the
  ruleset's biggest single piece of reuse: one roll shape for every attack.
- **weapon-damage** (`amount`: expr) — rolls `amount` and subtracts the total
  from the target's `hp`. Called under the `hit` label by every attack but
  `hunters-flurry` and `disarm`, each handing it the dice of the weapon it is
  made with, `(@item.damage_dice)d(@item.damage_die)`, plus what the power adds
  (a flat `+ 2` for a goblin's baked-in damage bonus, a caster-scoped `+
  @caster.str` for a PC's weapon swing, and so on).

Five abilities write steps of their own beside these. `hunters-flurry`
rolls its damage before it branches, so a hit subtracts the total and a
MISS still subtracts `half` of the same total — it is the one power in this
slice whose arrows still graze on a miss. `staggering-blow` applies `dazed`
to the target under `hit`, directly and independent of any hp threshold —
the daze is the blow's own mechanical result, not a side effect of hp loss.
`rally` rolls `1d6 + @target.con` and raises its target's `hp` by the
total, with no attack roll — the recipient's OWN constitution drives how
much they rally back, whether that recipient is the caster themselves or an
ally standing next to them. This is a raw positive `hp` change, not a
healing-surge system (out of scope for this slice) — just morale recovery
that can push a bloodied or dying creature back over those thresholds,
removing the condition automatically. `disarm` asks its user, under `hit`,
which weapon the target wields to take, and moves it; a target that wields
nothing loses nothing. `draw-weapon` asks its user which weapon to draw and
moves it to `wielded`, with no roll, and asks nothing of one who carries no
weapon.

### Caster vs. target scoping

Every two-actor expression in this ruleset (`weapon-attack`'s roll and the
defense it is compared against, every damage roll, `rally`'s roll)
must name which actor a ref reads from, or read the weapon the attack is
made with as `@item.<key>`, the value its catalogue entry holds. The rule of
thumb this ruleset follows throughout: **whoever's stat drives the number is
who it's scoped to.** Weapon damage flows attacker → victim, so the
attacker's stat is `@caster.str`/`@caster.dex` even though the `hp` resource
that actually changes belongs to the target. Rally's recovery is scaled off
the RECIPIENT's own toughness, so its `con` ref is `@target.con` — the same
whether you rally yourself or shout encouragement to an ally standing next
to you (target and caster happen to be the same actor for a self-cast, but
the expression is written from the recipient's point of view either way).
Thresholds (`bloodied`/`dying`) stay bare, unscoped refs — they're a
single-actor position (the resource's own owner).

## Categories and charts

This ruleset declares no category and no chart. The format holds both, and
this section says how they are written. Of its examples, `build` and `shoving`
are the tavern-brawl ruleset's, `soak`, `spill`, `die` and `heft` are no
shipped ruleset's, and `reach` is this ruleset's own.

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
    { "label": "shaken", "name": "Shake them" },
    { "label": "finished", "name": "Press a wounded foe",
      "if": { "value": "#target.hp", "is": "at_most", "against": "10" } }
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
{ "input": "number", "ask": "caster", "question": "How many hp do you give?",
  "at_least": "0", "at_most": "#caster.hp", "none": 0, "as": "given" }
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
  { "effect": "resource_change", "resource": "hp", "by": "0 - 1",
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

Two abilities of this ruleset ask, each its user: `draw-weapon` which weapon to
draw, and `disarm`, on a hit, which weapon to take.

## Buffers, spills and items

`hp` has `temp_hp` as its buffer, and `draw-weapon` and `disarm` change items.
The rest of this section says how the format writes them. Its examples are no
shipped ruleset's.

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

This ruleset declares a `sheet`, so each place of items, and each way an ability
is paid for, stands in a section of a page of it. A ruleset that leaves one out
does not load. For the examples here:

```json
{ "name": "Belongings", "sections": [
  { "name": "Within reach", "places": ["satchel"] },
  { "name": "Spends the flask", "abilities": ["tally"] } ] }
```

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

Below, `dice` stands for `(@item.damage_dice)d(@item.damage_die)`, the
damage dice of the weapon the attack is made with. Every ability takes one
target unless it says otherwise.

- **Goblin Scimitar** — range `@item.reach`; `weapon-attack` with `dex`
  against `ac`; on a hit, `weapon-damage` of `dice + 2`: a goblin's melee
  basic attack, made with a `melee_weapon` it wields. With its scimitar it
  reaches 1 square and, on a hit, deals `1d6 + 2` damage (the `+2` is the
  goblin's own baked-in damage bonus, not a stat and not its scimitar's —
  goblins don't carry a damage-relevant `str`/`dex` bonus here).
- **Goblin Shortbow** — range `@item.range`; `weapon-attack` with `dex`
  against `ac`; on a hit, `weapon-damage` of `dice`: a goblin's ranged
  basic attack, made with a `ranged_weapon` it wields. With its shortbow it
  reaches 10 squares and, on a hit, deals flat `1d8` damage.
- **Longsword Strike** — range `@item.reach`; `weapon-attack` with `str`
  against `ac`; on a hit, `weapon-damage` of `dice + @caster.str`: the
  fighter's melee basic attack, made with a `melee_weapon` it wields. With
  its longsword it rolls `+ 3` to hit, reaches 1 square and, on a hit,
  deals `1d8` plus the fighter's OWN `str` modifier.
- **Crossbow Shot** — range `@item.range`; `weapon-attack` with `dex`
  against `ac`; on a hit, `weapon-damage` of `dice`: the fighter's ranged
  basic attack, made with a `ranged_weapon` it wields. With its crossbow it
  reaches 15 squares and, on a hit, deals flat `1d8` damage.
- **Hunter's Flurry** — range `@item.range`, up to two targets;
  `weapon-attack` with `dex` against `ac` at each; a damage roll of
  `dice + @caster.dex` at each, hit or miss: the fighter's one encounter
  power (costs 1 `flurry_uses`), made with a `ranged_weapon` it wields, up
  to two simultaneous targets within that weapon's range, 15 squares with
  its crossbow. On a hit, the weapon's dice `+ dex` damage (`1d8 + dex`
  with the crossbow); on a MISS, still `half` of it — the damage die is
  rolled and recorded even on a miss (every roll an ability makes is
  recorded on `AbilityUsed`, hit or miss — the platform's testimony
  contract).
- **Staggering Blow** — range `@item.reach`; `weapon-attack` with `str`
  against `fort`; on a hit, `weapon-damage` of `dice + @caster.str` and
  `dazed`: the fighter's melee attack against Fortitude instead of AC, made
  with a `melee_weapon` it wields. On a hit, the weapon's dice `+ str`
  damage (`1d8 + str` with its longsword) AND applies `dazed` directly —
  the daze is the attack's own effect, independent of whatever the
  `bloodied`/`dying` thresholds do to that same hit's damage.
- **Rally** — range 1; a roll of `1d6 + @target.con`: a non-attack power
  (self or an adjacent creature); no attack roll, no hit/miss.
  Unconditionally heals `1d6` plus the recipient's own `con` modifier. Not
  a healing-surge system — just morale recovery that can push a bloodied or
  dying creature back over those thresholds, removing the condition
  automatically.
- **Disarm** — range `@item.reach`; `weapon-attack` with `str` against `ref`;
  on a hit, its user chooses a weapon the target wields and it goes to the
  user's `carried`: no damage. The one disarmed is told of the use as of any
  other (`noticed` is `true`), not which weapon went; its sheet shows that. It
  attacks with what it still wields.
- **Draw Weapon** — range 0, no roll: its user chooses a weapon it carries,
  which goes to `wielded`. A weapon taken by a `disarm` is drawn the same way.

### Whom an ability may be aimed at

This ruleset sorts aim by team (`aim_by_team` in `ruleset.json`), so every
ability states `aim_at`: the relations it may be aimed at, by how the
target's team stands to the team of the one using it. `own_team` is the
user itself and anyone on its team; `allied`, `neutral` and `enemy` are
anyone on another team, as the two teams stand. `get_ruleset` answers the
list as each ability's `aimAt`.

- Every attack above may be aimed at `enemy` and `neutral`.
- **Draw Weapon** may be aimed at `own_team`, and reaches 0 squares: aim it at
  its user.
- **Rally** may be aimed at `own_team` and `allied`.

A DM's or an agent's use at any other target is refused, and the refusal
says how the two stand. So is one at another creature while either is on no
team: put it on one with `set_actor_team` first. To have a charmed fighter
strike a friend, put the fighter on a team made for it (`add_team`) that is
enemy to its friends' team. Moving it onto a team other creatures are on
shows its player which creatures in sight are on that team.

A player's use is judged only by whether its target is on the acting
creature's own team, since a player is told of no other team, and its
refusal names no creature and no team. An attack at anyone outside the own
team goes through, and whether that creature was fair game is yours to rule
at the table.

## A worked example

The fighter (`str: 4`) swings `longsword-strike` with its longsword
(`"referenceId": "longsword"`, a proficiency bonus of 3) at the goblin
cutter (`base_ac: 13` and leather armor worn, so an Armor Class of 15;
`hp: 8/8`). `weapon-attack`'s roll is
`1d20 + @caster.str + @item.proficiency`; suppose it comes up 9 (total 16, a
hit against 15). The batch: `AbilityUsed` (testimony: under `rolls` the
attack roll and `weapon-damage`'s
`((@item.damage_dice)d(@item.damage_die) + @caster.str)` damage roll, each
recorded as written, `@item` keys and all, with the total it came to; under
`compared` the goblin's Armor Class, the number the attack was held against;
under `outcomes` the goblin with `hit` — the parentheses around the damage
expression are where the value the ability handed `weapon-damage` was put
in: an expression handed to a procedure always goes in as a parenthesized
whole — see the compiled-form goldens under `goldens/compiled/` for exactly
what each ability runs), a `ResourceChanged` lowering the goblin's `hp` by
the damage rolled, and — if that hit brought the goblin to or below half
hp — a `ConditionApplied` for `bloodied`, fired automatically by the `hp`
resource's own threshold, not by the ability itself.

## Suggested turn flow

This slice has no initiative/turn engine (platform non-goal) — the DM
narrates turn order and calls `use_ability` for whichever token acts next:

1. Goblins open with their basic attacks (`goblin-scimitar` if adjacent,
   `goblin-shortbow` at range).
2. The fighter answers with `longsword-strike` in melee or `crossbow-shot`
   at range; save `hunters-flurry` for when both goblins stand within the
   crossbow's 15 squares of the fighter (it's the one power that can hit
   both at once).
3. `staggering-blow` is a good opener against a dangerous single target —
   the `dazed` condition buys the party a round.
4. If the fighter (or an ally) drops toward `bloodied` or `dying`, `rally`
   can pull them back — narrate it as a shout of encouragement, a
   second wind, whatever fits the table.
5. Thresholds fire on their own — the DM never needs to manually apply or
   remove `bloodied`/`dying`; the engine does it every time `hp` changes.
   `dazed` (and any other narrated condition) IS the DM's job to clear with
   `remove_condition` once the effect has run its course.

## Reference statblocks

Each JSON block below is the `actor` argument to pass to `add_actor` but
for its `teamId`, which you add — copy the rest verbatim, wire field for
wire field, INCLUDING `kind`.

`add_actor`'s wire schema holds `actorId`/`kind`/`teamId`/`name`/
`attributes`/`resources`/`references` (plus the opaque `moduleId`/
`moduleData` pair this slice doesn't use). Some of those fields are not
optional in the way the rest are:

- **`actorId` and `kind` are REQUIRED.** `kind` is `ACTOR_KIND_PARTY_MEMBER`
  for a player's character and `ACTOR_KIND_NON_PARTY` for every monster, NPC
  and creature the party must DISCOVER by seeing it. There is no default;
  omitting it is refused outright, because an unstated kind cannot be told
  from a deliberate one. It decides whether the whole party is told the
  actor exists, so getting it wrong on a monster spoils the ambush.
- **`teamId` is REQUIRED, and no statblock below sets it.** It is the id of
  a team THIS campaign holds, and a team belongs to a campaign, not to this
  ruleset: `get_state` lists them under `Teams`, `add_team` adds one, and
  `load_adventure` adds the adventure's own. An `add_actor` that names no
  team, or one the campaign does not hold, is refused. `set_actor_team`
  moves a creature to another team afterwards.
- **`controllerId` and `controllerIds` exist on the wire but you must NOT
  set them.** A request that does is REFUSED whatever else it contains.
  Control is conferred afterwards by `grant_actor_control` — add first, then
  grant, two calls, always.

There is NO `x`/`y` field, and the MCP layer rejects unknown fields
outright (`mcp: invalid arguments for add_actor: ...`). Positioning is a
SEPARATE call, `place_token`, made AFTER `add_actor` — see "Combat setup
sequence" below. The actor's abilities are its `references` in `powers`,
each naming its ability by its id in this ruleset as its `entryId`, the
reference's id the ability's id; `use_ability` reads only those, and with
this ruleset served a reference in `powers` naming an id under which it
holds no ability refuses the whole command.

(The statblocks below carried no `kind` from 2026-07-26, when they were
written (`298f677`), until 2026-09-02. `kind` became mandatory at `8f130c8`
on 2026-08-24, so every `add_actor` in this runbook was refused for the nine
days between those two dates.)

Armor Class is computed from `base_ac` and the armor a statblock holds in
`worn` (see "Armor Class" above), so each statblock below sets `base_ac`
and none sets `ac`: an `add_actor` that sets it is refused. Read a
creature's totals with `get_derived_values`.
`base_ac`/`fort`/`ref`/`will` are numbers, so they live directly IN the
`attributes` map, alongside `str`/`dex`/`con` — there is no separate
defenses object. A creature's maximum hit points are its `hp` resource's
`max` and nothing else.

### Goblin cutter

```json
{
  "actorId": "act-cutter",
  "kind": "ACTOR_KIND_NON_PARTY",
  "name": "Goblin Cutter",
  "attributes": {"str": 1, "dex": 3, "con": 1,
                 "base_ac": 13, "fort": 12, "ref": 14, "will": 11},
  "resources": {"hp": {"current": 8, "max": 8}},
  "references": {"scimitar": {"entryId": "scimitar", "place": "wielded"},
                 "leather-armor": {"entryId": "leather-armor", "place": "worn"},
                 "goblin-scimitar": {"entryId": "goblin-scimitar", "place": "powers"}}
}
```

**Ability lists:** the statblock's `references` hold goblin-scimitar in
`powers`; `use_ability` refuses it any ability its sheet does not hold by
reference in `powers`, whoever calls it.

### Goblin archer

```json
{
  "actorId": "act-archer",
  "kind": "ACTOR_KIND_NON_PARTY",
  "name": "Goblin Archer",
  "attributes": {"str": 0, "dex": 4, "con": 1,
                 "base_ac": 12, "fort": 11, "ref": 15, "will": 11},
  "resources": {"hp": {"current": 6, "max": 6}},
  "references": {"shortbow": {"entryId": "shortbow", "place": "wielded"},
                 "leather-armor": {"entryId": "leather-armor", "place": "worn"},
                 "scimitar": {"entryId": "scimitar", "place": "wielded"},
                 "goblin-scimitar": {"entryId": "goblin-scimitar", "place": "powers"},
                 "goblin-shortbow": {"entryId": "goblin-shortbow", "place": "powers"}}
}
```

**Ability lists:** the statblock holds goblin-scimitar and goblin-shortbow
by reference in `powers`; `use_ability` refuses it any other. It wields its
shortbow and its scimitar, so it makes `goblin-shortbow` through
`shortbow` and `goblin-scimitar` through `scimitar`.

### Human fighter

```json
{
  "actorId": "act-fighter",
  "kind": "ACTOR_KIND_PARTY_MEMBER",
  "name": "Human Fighter",
  "attributes": {"str": 4, "dex": 2, "con": 3,
                 "base_ac": 11, "fort": 15, "ref": 13, "will": 12},
  "resources": {"hp": {"current": 28, "max": 28},
                "flurry_uses": {"current": 1, "max": 1}},
  "references": {"longsword": {"entryId": "longsword", "place": "wielded"},
                 "chainmail": {"entryId": "chainmail", "place": "worn"},
                 "crossbow": {"entryId": "crossbow", "place": "wielded"},
                 "crossbow-shot": {"entryId": "crossbow-shot", "place": "powers"},
                 "disarm": {"entryId": "disarm", "place": "powers"},
                 "draw-weapon": {"entryId": "draw-weapon", "place": "powers"},
                 "hunters-flurry": {"entryId": "hunters-flurry", "place": "powers"},
                 "longsword-strike": {"entryId": "longsword-strike", "place": "powers"},
                 "rally": {"entryId": "rally", "place": "powers"},
                 "staggering-blow": {"entryId": "staggering-blow", "place": "powers"}}
}
```

**Ability lists:** the statblock holds crossbow-shot, disarm, draw-weapon,
hunters-flurry, longsword-strike, rally and staggering-blow by reference in
`powers`; `use_ability` refuses it any other. It wields its longsword and its
crossbow: `longsword-strike`, `staggering-blow` and `disarm` go through
`longsword`, `crossbow-shot` and `hunters-flurry` through `crossbow`, and
`rally` and `draw-weapon` through none. The `flurry_uses` **resource** is what
`hunters-flurry` actually spends, and a sheet holds it exactly while it holds
`hunters-flurry` by reference in `powers`: `add_actor` refuses a sheet holding
either without the other. The Human Fighter above is the only statblock in this
guide that needs it; neither goblin statblock carries `flurry_uses`.

## Combat setup sequence

`use_ability` hard-requires a placed token for the caster AND for every
target — range resolution reads token positions, and an actor with no
token anywhere fails outright (`rules: resolve: actor "..." has no token
placed (cannot determine range)`). The wire order that gets every
combatant to a usable state, every time:

1. `load_map` — once, for the encounter map. You do not build a place; you
   bring one in. A map is a FILE the campaign already holds under its
   `maps/`, named by its own id. Every scene comes from a FILE now, by one
   of exactly TWO commands in your tool list: `load_map` brings in a
   standalone map, and `load_adventure` brings in a whole adventure
   including its own scenes. This sequence uses `load_map`, because it wants
   a room and nothing else. (`create_scene` left the platform on 2026-09-02:
   authoring terrain is iterative work and a one-shot command could not
   edit what it made.) If `load_map` answers "unknown map", the file is not
   installed yet — that is an act outside the platform, not another call.
2. `add_team` — once per side, unless the campaign holds the team
   already. Each team after the first states how it stands toward every
   team held: `STANCE_ENEMY`, `STANCE_NEUTRAL` or `STANCE_ALLIED`.
3. `add_actor` — once per combatant, using the statblocks above with the
   `teamId` of its side.
4. `place_token` — once per combatant, in that scene, at a starting
   position. Positioning happens HERE, not in `add_actor` (which has no
   `x`/`y` field — see "Reference statblocks" above).
5. THEN, and only then, `use_ability` — call it before every combatant has
   a placed token and the very first attack fails with "no token placed".

Range is Chebyshev distance between the two tokens (diagonals cost the same
as orthogonal moves — a king's-move metric), checked against the ability's
range, which for an attack is that of the weapon it is made with: a melee
weapon's `reach` or a ranged weapon's `range`. This slice's weapons: the
longsword and the scimitar reach 1 square, the shortbow 10 and the crossbow
15, so the fighter's `crossbow-shot` and `hunters-flurry`, made with its
crossbow, reach 15 and the archer's `goblin-shortbow` 10; `rally` reaches 1
of its own. Place the goblins within melee/shortbow reach of the fighter
(both within 15 squares of it, the crossbow's range, if you want
`hunters-flurry` to catch both at once) — not out past crossbow range, or
even the fighter's opening melee attack will be out of range.

## Wire quick reference

Every argument shape below is copied field-for-field from
`cmd/vtt/tools.json` — the MCP layer rejects unknown fields outright, so a
guessed shape is a wasted round trip, not a warning. Required fields are
exactly what the schema marks required, not inferred from what "feels"
required.

### load_map

`mapId` — the only field, and it is the map file's own id:

```json
{"mapId": "scn-goblin-fight"}
```

The scene it creates takes that same id, so `place_token`'s `sceneId` below
is the id you loaded. This repository ships `scn-goblin-fight` (a 31x3
forest trail) under `scenarios/maps/`; a campaign started elsewhere needs
its own map file installed under `<campaign>/maps/<id>.json` first.

### add_actor

Already documented — see "Reference statblocks" above; each JSON block
there is the `actor` argument but for its `teamId`, which you add.

### place_token

`tokenId`/`sceneId`/`actorId`/`position` — all four required. `tokenId` is
never minted for you: always supply your own chosen id explicitly
(omitting it is a rejected call, not an auto-generated one):

```json
{"tokenId": "tok-cutter", "sceneId": "scn-goblin-fight", "actorId": "act-cutter", "position": {"x": 1, "y": 0}}
```

### move_token

`tokenId`/`to` required, `to` holding `{x, y}`; `reason` is an optional
string. The field is `to`, NOT `position` — `place_token` and `move_token`
name the same `{x, y}` shape differently, and the wrong key is a rejected
call, not a hint at the right one:

```json
{"tokenId": "tok-archer", "to": {"x": 30, "y": 0}}
```

### use_ability

`actorId`/`abilityId`/`targetIds` all required; `targetIds` is always an
array, even for a single target or a self-cast (`rally` on the caster is
still `"targetIds": ["act-fighter"]`, not a bare string). `referenceId` is
optional in the schema and an attack needs it: the reference to the weapon
it is made with (see "Attacking with a weapon" above); leave it out for
`rally` and `draw-weapon`:

```json
{"actorId": "act-fighter", "abilityId": "longsword-strike", "referenceId": "longsword", "targetIds": ["act-cutter"]}
```

### reply_to_question

`useId` and `given` required. `given` holds the question's `ordinal` and the
one field the question asks for, as "Questions" lists them:

```json
{"useId": "<the open use's id>", "given": {"ordinal": 1, "referenceId": "crossbow"}}
```

### break_off_use

The DM's and the agent's alone. `useId` required:

```json
{"useId": "<the open use's id>"}
```

### remove_condition

`actorId`/`conditionId` both required:

```json
{"actorId": "act-archer", "conditionId": "dazed"}
```

### get_state

No arguments at all — call it with an empty object:

```json
{}
```

### get_events_since

`afterSequence` required, `limit` optional (default 50, max 200 — values
above 200 are clamped, not rejected). Both are plain JSON numbers — see
"Reading the event log" below for why that matters when the value you're
passing came from a `use_ability` result:

```json
{"afterSequence": 12, "limit": 50}
```

## Reading the event log

A fresh connection — including the one every `vtt mcp` process opens on
launch — replays this campaign's ENTIRE event log from sequence 0, not
from "now," and does not block your first tool call while it catches up.
Read `get_state`/`get_events_since` right after connecting and you can
race that replay: the response is honest about how far THIS connection
has folded (`get_state`'s top-level `headSequence`), not a claim that
nothing more recent exists elsewhere. If `headSequence` looks behind what
you expect, wait and re-read — do not treat a low `headSequence` as
"nothing has happened yet."

`use_ability`'s own result carries a `sequence` too — the new batch's FIRST
event, but as a protojson STRING (`"sequence": "42"`), not the plain number
`get_events_since`'s `afterSequence` argument wants; convert it before you pass
it on. And because `afterSequence` is exclusive (strictly-greater-than, not
"starting at"), passing that sequence value straight through SKIPS the batch's
own first event — call `get_events_since` with `afterSequence` one LESS than
the returned sequence to read the batch from its true start. Expect the whole
batch back together (the default `limit` of 50 comfortably covers a single
ability's handful of events): the testimony event first (`AbilityUsed`,
carrying the rolls), then its `ResourceChanged`/`ConditionApplied` effects —
the same order "A worked example" above walks through. A use that asks appends
a `UseAsked` and none of these. The first use under a ruleset, or a new version
of it, has a `RulesetNamed` before the rest. The reply that ends it appends
`UseReplied`, then `AbilityUsed` and its effects, an item's among them:
`ReferenceChanged`, `ReferenceRemoved`, `ReferenceAdded`.

## Demo runbook

To run this ruleset live:

1. Start a fresh campaign server pointed at this ruleset, and give the
   campaign the encounter map the setup sequence loads. A campaign is a
   DIRECTORY that owns its maps, and installing one is a filesystem act
   outside the platform — the server finds it whether it was there at boot
   or appeared afterwards:
   ```
   mkdir -p <fresh>/maps
   cp scenarios/maps/scn-goblin-fight.json <fresh>/maps/
   vtt serve --campaign <fresh> --addr :8443 --ruleset rulesets/dnd45e-minimal
   ```
2. Invite the DMing agent — `--campaign` must be the exact SAME directory
   `serve` opened in step 1 (`<fresh>` above), because that is where the
   invite is written and where `serve` will look for it; `--name` is any
   label for this participant:
   ```
   vtt invite --campaign <fresh> --name claude-dm --role agent
   ```
   This prints the token exactly once — capture it now, it cannot be
   recovered later:
   ```
   participant id: <id>
   token (shown once — store it now, it cannot be recovered): <token>
   ```
3. In the SAME shell you are about to launch Claude Code from, capture
   that token into the environment without it ever landing in shell
   history:
   ```
   read -s VTT_TOKEN && export VTT_TOKEN
   ```
   (prompts silently, nothing echoed, nothing to scroll back through — or
   set `HISTIGNORE='export VTT_TOKEN=*'` first if you'd rather type it
   directly). Do this BEFORE opening Claude Code: a subprocess only
   inherits the environment of the shell it was launched from, and `vtt
   mcp` reads `VTT_TOKEN` from its own process environment
   (`resolveMCPToken`'s env fallback; see also the top-level README's
   "Claude Code" section) — no token value is ever written to `.mcp.json`
   itself.
4. Point the agent's `.mcp.json` at the running gateway AND this ruleset:
   ```json
   {
     "mcpServers": {
       "vtt": {
         "command": "vtt",
         "args": ["mcp", "--server", "ws://localhost:8443/ws", "--ruleset", "rulesets/dnd45e-minimal"]
       }
     }
   }
   ```
   `--server` must match the `--addr` `serve` used in step 1; `--ruleset`
   is what makes `get_ruleset_guide` serve this document.
5. Open Claude Code from that SAME shell (so the subprocess inherits
   `VTT_TOKEN`) with this repo's `.mcp.json` in scope.
6. Suggested opening prompt for the DMing agent:
   > Read the ruleset guide with `get_ruleset_guide`. Then follow the
   > "Combat setup sequence" it describes: `load_map`, then `add_team` for
   > each side, then `add_actor` for the fighter and two goblins from the
   > reference statblocks, each with its side's `teamId`, then
   > `place_token` for all three — positioned so the goblins start within
   > the fighter's melee/shortbow range, not out at crossbow range. Only
   > once every combatant has a placed token, run the fight turn by turn
   > with `use_ability`, naming, as its `referenceId`, the reference to the
   > weapon each attack is made with, narrating each roll's outcome,
   > applying `staggering-blow`'s `dazed` narratively when it lands, and
   > calling `remove_condition` when a narrated effect ends. Remember: the
   > engine never stops a dying or dazed actor from acting — that
   > enforcement is entirely yours as narrator. Let the automatic
   > `bloodied`/`dying` thresholds speak for themselves in your narration.

Patrik watches the fight live; his acceptance of the session is the merge
gate for this ruleset.
