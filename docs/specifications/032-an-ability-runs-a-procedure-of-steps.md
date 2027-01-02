# SPEC-032: An ability runs a procedure of steps

## Status

Accepted. Implemented by `internal/rules/procedure.go` (`loadProcedures`,
`loadAbilities`, `decodeStep`, `checkLabel`, `duplicateKey`, `checkCalls`,
`compileProcedures`, `compiler`), `internal/rules/format.go` (`CompiledPower`,
`Targeting`, `Step` and the step types, `Read`), `internal/rules/steps.go`
(each step's `run` and `reads`, `perform`, `apart`), `internal/rules/items.go`
(the effects that change items), `internal/rules/resolve.go` (`Resolve`,
`Rehearse`, `resolve`, `summaryOf`, `resolveState`, `resolveState.change`,
`resolveState.diceRead`, `resolveState.evalWord`, `ranks`),
`internal/rules/load.go` (`Load`, which refuses an `atoms` directory and calls
`compileProcedures`), `internal/rules/schema/procedure.schema.json` and
`ability.schema.json`, and `internal/rules/conformance/conformance.go`
(`smokeUse`, `unheldRead`, `DumpCompiledPower`, `runCompiledGoldens`). The
format version and a ruleset's properties and expressions are SPEC-024's; an
ability's item and a reach read from it are SPEC-028's; the fields of
`AbilityUsed` are SPEC-007's; what a player or a spectator is sent of a use is
SPEC-016's; whom an ability may be aimed at is SPEC-031's; the byte bound on an
id is SPEC-018's; a chart, and what a `lookup` step gives it and takes of its
answer, are SPEC-034's. Pinned by `internal/rules/procedure_internal_test.go`,
`internal/rules/steps_internal_test.go`, `internal/rules/rehearse_test.go`,
`internal/rules/atoms_refused_test.go`, `internal/rules/bound_name_test.go`,
`internal/rules/qa_procedure_steps_test.go`, `internal/rules/schema_test.go`,
`internal/rules/dice_reading_test.go`,
`internal/rules/qa_dice_reading_test.go`, `internal/rules/lookup_test.go`,
`internal/rules/lookup_run_test.go`,
`internal/rules/qa_charts_category_test.go`,
`internal/rules/tied_resources_test.go`,
`internal/rules/qa_resource_ties_test.go`,
`internal/rules/item_effects_test.go`,
`internal/rules/qa_item_effects_load_test.go`,
`internal/rules/qa_item_effects_run_test.go`,
`internal/rules/conformance/dice_reading_test.go`,
`internal/rules/conformance/item_effects_test.go` and
`internal/rules/conformance/item_outcome_walk_test.go`; and through the gateway
by `internal/gateway/item_effects_internal_test.go` and
`internal/gateway/qa_item_effects_gateway_test.go`.

## Principles served

9, 13, 19, 23, 24, 25 and 29. What an ability does is written in its
ruleset and nowhere else (23), as steps from a closed list the engine runs:
no step loops without a ceiling the file writes, keeps a name beyond its
path, or calls what the ruleset does not declare (24). Every rule below that
says "does not load" is found when the ruleset loads and names its file and
field (25, 13). A use is carried out whole or refused whole (9). Its record
holds each die, each value read and what a number was compared against
(29), and what a number was compared against is kept where a player's log is
not sent it (19).

## How it works

**An ability file.** Beside its `id`, its words, its `usage`, and its `item`,
`aim_at` and `noticed` (SPEC-035) where it has them, a file of `abilities/`
holds `targeting` and `procedure`, both required (`loadAbility`). `targeting`
holds `range`, a whole number of squares not below zero or `"@item.<key>"`
(SPEC-028), and `max_targets`, at least 1; it holds no other field. `procedure`
is a list of at least one step. A ruleset holding an ability with no
`targeting`, or with no `procedure` or an empty one, does not load (VTT-1321,
VTT-1317). An ability file is decoded strictly, so one that holds `compose` is
refused as holding an unknown field (VTT-1319), and `Load` refuses a ruleset
whose directory holds `atoms`, naming that path, once it has read the manifest
and before it reads a condition, a procedure or an ability (VTT-1320).

**A procedure file.** A file of `procedures/` holds `id`, `params`, `steps`
and, when it hands a result back, `result` (`loadProcedure`). `params` is
required, `{}` for none, and gives each parameter's name its kind: `expr`,
`number`, `resource`, `condition` or `roll`. `steps` holds at least one step.
`result` is the name, bound on every path of the steps, whose number, label,
chosen actor or chosen item a call binds for its caller. Two files with one id
do not load, and an id is held to the id bound (SPEC-018).

**A parameter.** A step of a procedure writes a parameter as `{name}`. A
placeholder that names no parameter the file declares does not load, and
neither does one standing between a reference's sigil and its `.`
(`checkTemplates`). An ability's own steps declare no parameter, so any
placeholder in them is refused. A parameter's value is spliced in a step's
expression, in an effect's expressions, its `resource` and its `condition`, and
in a value a `call` hands on (`substTemplate`). A `roll` parameter is the one
kind not spliced: a step reads it as `$name` and its dice by a reading, and a
file that writes its `{name}` does not load (`procedureDef.noRollSpliced`).

**A step.** A step is an object holding exactly one of `roll`, `let`,
`compare`, `bands`, `outcome`, `effect`, `branch`, `each`, `call`, `lookup` and
`input` (`stepWords`), and the fields of that word and no other (`stepFields`,
`kindFields`). One holding none of those words, two of them or a field its word
does not have does not load (VTT-1439, VTT-1363), and neither does one lacking
a field its word requires (`checkFields`). The other steps the rules contract
names, `opposed`, `emit`, `delayed`, `commit` and `area` (`laterStepWords`),
are not built: a step holding one is refused as a step this loader does not
run. A ruleset whose ability holds each word of `stepWords` but `lookup` and
`input` loads (VTT-1360), and so does one whose step looks a chart up
(VTT-1416) and one that asks (VTT-1503).

- `roll` holds an expression and `as`. It evaluates the expression, binds
  the total to the name as a rolled number, and is one entry of the use's
  `rolls`.
- `let` holds an expression and `as`. It binds the value to the name and is
  one entry of the use's `compared`.
- `compare` holds the name of a bound number, `is`, `against`, `then`,
  `else` and `as`. `is` is one of `at_least`, `more_than`, `at_most`,
  `less_than` and `equal`. It evaluates `against`, records it as one entry of
  `compared`, and binds `then` to the name when the number is so to it and
  `else` otherwise (VTT-1336). `then` and `else` differ. A `compare` whose
  `compare` opens with `~` compares a category instead (below).
- `bands` holds a list of bands, `of` and `as`. Each band but the last holds
  `up_to`, a whole number the file writes, above the one before it, and
  `label`; the last holds `label` alone (VTT-1361). It binds the label of the
  first band whose `up_to` is at least the number `of` names, and the last
  band's when none is (VTT-1337). It records nothing.
- `outcome` holds the name of a label and `from`, the name of a rolled
  number or of a number a `let` holding a reading bound. It is one entry of
  the use's `outcomes`: the lap's target, the label and the number. A
  `from` that names any other number does not load (VTT-1397).
- `effect` is `resource_change`, with `resource`, `by` and `on`,
  `apply_condition` or `remove_condition`, with `condition` and `on`, or one of
  the four that change items (below). `on` is `caster` or `target`. A change of
  a resource evaluates `by` and appends what the resource and those tied to it
  came to (below); a condition already as the step asks appends nothing, and
  otherwise a `ConditionApplied` or a `ConditionRemoved` is appended. A change
  of a resource its actor does not hold refuses the use.
- `branch` holds the name of a label and `arms`, a list of steps, which may
  be empty, for each label. It runs the arm of the label the name holds and
  no other.
- `each` is `target`, with `steps`, `chosen`, with `from` and `steps`
  (SPEC-035), or `count`, with `times`, `ceiling` and
  `steps`. `steps` holds at least one step.
- `call` holds the id of a procedure, `with` and, for a procedure that
  states a `result`, `as`.
- `lookup` holds the id of a chart, `keys`, `numbers` and, for a chart whose
  answers hold a word, `word`. It looks the chart up, binds the answer's word
  as a label and each number it takes as a number, and is one entry of the
  use's `lookups` (SPEC-034).
- `input` stops the use and asks; its kinds and fields are SPEC-035's.

A word a closed list does not hold, in `is`, `effect`, `on` or `to`, does not
load (VTT-1362), and neither does an `each` that is none of `target`, `chosen`
and `count`.

**A bound name.** The grammar's `$name` (SPEC-024) reads, in a step's
expression, a number an earlier step bound; where a field names a number or a
label (`compare`, `of`, `from`, `outcome`, `branch`, and a `lookup`'s key of
the chart's own words) the name is written bare. A name matches
`^[A-Za-z_][A-Za-z0-9_]*$`. `compiler.bind` refuses a step that binds a name an
earlier step on its path bound (VTT-1324), and `compiler.read` refuses a read
of a name no earlier step on the path bound, of a label where a number is read,
and of a number where a label is read (VTT-1325, VTT-1326). After a `branch`, a
name every arm bound as one kind is bound, holding every label any arm gave it;
a name only some arm bound is refused when read, as is one the arms bound as
different kinds, in words of its own (`joinedName`). A name bound in a lap of
an `each` is read in that lap only. A `branch` lists exactly the labels its
name can hold: an arm for any other label, or a label with no arm, does not
load (VTT-1327). What an `input` binds, and that the actor a `target` input
chose, the item an `item` input chose and a typed text are read by no
expression, is SPEC-035's (VTT-1465, VTT-1471).

**A label.** A label is written as it is: in `then` and `else`, in a band's
`label`, as a key of `arms`, as the word of a chart's answer (SPEC-034) and as
an input's option and its `none` (SPEC-035). `checkLabel` refuses one that is
empty, over the id bound (VTT-1343, SPEC-018), `usage` or `effect`, which a
use's reasons hold (VTT-1364), or holding a `{placeholder}` (VTT-1371).

**A die.** A die stands in a `roll` step's expression and in no other of a
step: `compiler.expr` refuses one in a `let`, an `against`, a `by`, a `times`
or an `add_item`'s `tally` (VTT-1322), and refuses a `roll` whose expression
holds none (VTT-1323). A band holds whole numbers, not an expression. Dice
elsewhere in a ruleset are SPEC-024's.

**A reading of a roll's dice.** A `roll` step keeps, beside the total its
name reads, the dice it showed: every die its expression rolled, in the
order rolled, one that sets how many dice are rolled or their size
included. A reading, written as SPEC-024 states, answers from them and
rolls nothing (VTT-1388, VTT-1389): the `sum`, the `count`, the `max` or the
`min` of the faces of the dice its condition picks, or of all of them
where it has none, and 0 over no die (VTT-1391). A condition compares each
die's `face`, what it shows, or its `rank` with what its right side comes
to. A die's rank is one more than the number of dice of the roll that show
more, or show the same and were rolled before it (`ranks`), so the ranks of
a roll's dice are each of 1 to their number once (VTT-1390).

A reading stands in a `let`, in an effect's `by` and in a count's `times`:
`compiler.expr` refuses one in a `roll` step's expression, in an `against` and
in an `add_item`'s `tally`, as `holds <reading>, and a reading stands in a let,
a by or a times` (VTT-1393); outside a step it is refused as a bound name is
(SPEC-024). `compiler.readDice` refuses a reading of a number that holds no
dice, one a `let` or a `call` bound, as `reads the dice of "<name>", and it
holds none: a roll step binds a roll's dice, and a procedure is handed them`; a
reading of a label or of a name the path did not bind is refused in the words
`compiler.read` has for a read of it (VTT-1392). After a `branch`, a name holds
dice when every arm bound it with a `roll`. A condition's right side reads what
a `let` reads, a die and a `sum` over a place apart: literals, a sheet's and
the item's values, a bound number and another reading (VTT-1394).

A procedure reads a roll of its caller only through a parameter of kind `roll`.
The call's `with` writes for it the bare name of a number that holds dice, the
caller's own or one it was handed, and the steps read that roll's total as
`$<parameter>` and its dice by a reading (VTT-1395); `compiler.bound` refuses a
value that is no bare name, as `hands a roll as "<value>", and a roll is handed
by the bare name that holds it`, and `CallStep.run` refuses a name that holds
none. A call's `result` holds a number, a label, a chosen actor or a chosen
item, never dice and never a typed text.

**A change of a resource.** A change is asked of one resource and answered by
`resolveState.change`. Lowered, a resource whose property names a `buffer`
(SPEC-024) first takes from that buffer, and the buffer from its own before it,
each down to its minimum; a buffer the sheet does not hold is passed over and
the one behind it is asked. Raised, it leaves the buffer as it was, and so does
an ability's cost (VTT-1489). The resource then changes by what is left, and
stops at its minimum and at a maximum above zero. What it could not take goes
on to the resource its property names under `spills_into`, as a change of its
own with a buffer and a spill of its own (VTT-1490), and is lost where it names
none. A buffer's own `spills_into` is not followed while it acts as a buffer.
Every resource the change reaches has one `ResourceChanged` in that order, the
one asked included when its buffer took all, and a buffer already at its
minimum has none: `delta` is what was asked of it, `changed` what it came to,
`buffer_of` the resource it was taken for and `spilled_from` the one whose rest
it is (VTT-1495). A spill into a resource the sheet does not hold refuses the
use.

**An effect on an item.** `item` names an item: `used`, the one the use goes
through, or a name an `item` input bound (SPEC-035). `change_item` holds at
least one of `place`, `state` and `by`, and `by` changes the tally (SPEC-028)
by what it evaluates to. `move_item` holds `to`, `caster` or `target`, `place`
and, where the place names states, `state`; the item leaves the one sheet and
enters the other with its tally, and moved to the sheet it stands on it is
changed there. `remove_item` takes it off. `add_item` holds `entry`, `place`,
`on`, `state` where the place names states and `tally` where the entry's form
keeps one (VTT-1500). Each appends a `ReferenceChanged`, a `ReferenceRemoved`,
a `ReferenceAdded` or, for a move between two sheets, a `ReferenceRemoved` and
then a `ReferenceAdded`, and a change that leaves the item as it was appends
nothing. An added item has the entry's id for its own, a moved one the id it
had, each with `-2`, `-3` and on where the sheet holds that id.

A place the ruleset does not declare, that holds abilities or that does not
hold every form the item can have, a state the place does not name, a place
that names states with none given, a state with no place that no place holding
the item's form names, an entry the catalogue does not hold, an `add_item` that
lacks the tally its entry's form keeps or states one the form does not keep,
and a `by` on an item whose form keeps no tally do not load
(`compiler.putting`, `compiler.stateSomewhere`, `compiler.checkAdded`). What a
sheet decides is decided at the use: an item that is gone, a place that holds
each entry once and holds this one already, a state the place the item stands
in does not name, or a tally that would go below zero refuses the use in words
that name the item and no id (VTT-1501). A later step, a derived value and a
threshold read each sheet's items as the use has left them (VTT-1502), and
every name for one item follows it.

**The target.** `@target`, `#target`, `^target` and `~target` in an expression
or a category read, `"on": "target"`, `"to": "target"`, `"sheet": "target"` and
`outcome` stand inside an `each` over targets or over a chosen actor and
nowhere else (VTT-1485), a called procedure's steps counting as standing where
the call does. An `each` over targets stands in neither, and runs its steps
once for each target of the use, in the order the use names them (VTT-1366).

**A count.** An `each` over a count evaluates `times` when it is reached and
runs its steps that many times, none for zero (VTT-1367). `ceiling` is a
whole number of at least 1 that the file writes, not an expression
(VTT-1330). A count below zero or above the ceiling refuses the use
(VTT-1338); the refusal states the ceiling and does not state the count,
which may be read from a target's sheet.

**A call.** `compiler.call` compiles the procedure's steps anew for each
call an ability runs, with the call's values spliced in and with names of
their own: the steps read none of the caller's names and the caller none of
theirs, but the `result`, which the call binds under `as` with the kind it
has (VTT-1335). `with` binds exactly the parameters the procedure declares
(VTT-1333). A value for an `expr` parameter is an expression that parses,
holds no `sum` and reads no `$name`, and is spliced as a parenthesized
whole, so a recorded expression shows it in parentheses (VTT-1365); a value
for a `number` parameter is a number property or a derived one, one for a
`resource` parameter a resource property and one for a `condition` a
declared condition (SPEC-024). A call holds `as` exactly
when its procedure states a `result` (VTT-1334), and a `result` not bound on
every path of the procedure's steps does not load (VTT-1369). A call of a
procedure the ruleset does not declare does not load (VTT-1331), nor does a
procedure whose calls reach itself, the refusal naming the ring (VTT-1332,
`checkCalls`). A refusal inside a called procedure names the calling
ability's file and the step through the call, as
`procedure[0].call(<id>).steps[0].let`.

**What is checked when.** The shape of every step, its labels and its
placeholders are checked of every file when it is decoded, and a
procedure's calls being declared and making no ring once every procedure
file is decoded (`checkCalls`). What an expression holds,
whether it parses included, and the name rules, the target rule, a call's
`with` and `as` and a property's type are checked as an ability runs the
step, for each call. So a procedure no ability calls is checked for the
first list only (VTT-1370).

**A key written twice.** A step that writes one of its fields twice, a
`branch` whose `arms` write one label twice, a band that writes a field
twice and a `with` that writes a parameter twice do not load
(`duplicateKey`, VTT-1372), and neither does a `lookup` whose `keys` or
`numbers` writes a key twice (`stringsField`, VTT-1416).

**What `against` reads.** A `compare`'s `against` reads what a sheet and
an item hold and literals: it holds no die, and `compiler.compare` refuses one that
reads a `$name` (VTT-1356). So what a number was compared against is
evaluated in that step and recorded in `compared` alone, which SPEC-016
keeps from every log but the world's.

**A compare of a category.** A `compare` step whose `compare` opens with `~`
reads a category in place of a bound number (`compiler.compareCategory`): its
`compare` is one category read and nothing beside it (`parseCategory`,
SPEC-024), of the caster, the lap's target or the item, and its `against` is
the key of one of that category's values, written as it is and no expression.
Over a category its ruleset states ordered, `is` is any of the five words and
the step compares the place of the value held with the place of the value
written, in the order the category lists its values (`CompareStep.byPlace`),
never the keys themselves; over one not ordered `is` is `equal`. Another word
of `is` over a category not ordered does not load, as `compares category
"<key>" by order, and the ruleset does not state it ordered`, and neither does
an `against` that is no value of the category, a read of a key that is no
category, or a read of the item's by an ability that names none (VTT-1409,
SPEC-028). The step computes no number: it is one entry of `compared` holding
the read as written, the lap's target and one operand, the category's scope,
its key and, in `word`, the value held, and it binds `then` or `else` as any
`compare` does.

**The order of a use.** `resolve` refuses a use for its item, its targets, its
cost and its reach, in the order and the words SPEC-028 states, and only then
spends the cost and runs a step: a use that cannot pay its cost or reach a
target runs none (VTT-1359). A step is evaluated against the caster and the
lap's target as the use has left them: the cost, each earlier step and each
earlier lap (VTT-1339). A step whose expression cannot be evaluated, and a
count outside its bounds, refuse the use as `rules: resolve: ability
"<ability>" <step>: ` and the reason (`refused`), the step in the words
`Read.Where` holds for one with an expression: `roll "<as>"`, `let "<as>"`,
`compare "<as>"`, `lookup "<chart>"`, `input "<question>"`, `resource_change on
"<resource>"`, an item effect's word with its item's name or its entry's id in
quotes, and `each count`. A refusal written for whoever sent the use, as that
of an item change that does not fit is, is given without the ability and the
step; a rehearsal puts both before it. The total of a `roll`, a `let` or an
`against`, and a change's `delta`, `changed`, new value and new tally, outside
the 32-bit range refuse it as `rules: resolve: ability "<ability>" <step>
<what> value <n> is outside the int32 wire range` and the range
(`int32Checked`). A change of a resource its actor does not hold refuses it in
the words SPEC-028 states. A number property a step reads that the actor's
sheet does not hold refuses the use at that step, as `actor "<actor>" has no
value for number property "<key>": its sheet does not hold it` (`absentRead`),
a number written per value among them, and a category it does not hold as
`actor "<actor>" has no value for category property "<key>": its sheet does not
hold it` (VTT-1410); the other absent reads are SPEC-028's. Whatever refuses
it, a refused use answers an error and no event (VTT-162).

**What a use records.** For a use that asks nothing `Resolve` answers one
batch; what one that asks appends is SPEC-035's. The batch is the
`AbilityUsed`, the cost's `ResourceChanged`, or its `ReferenceChanged` for a
cost in the item's tally (VTT-1499, SPEC-028), when the ability has one, each
effect's events in the order the steps ran, and then the events of the
thresholds the use crossed (SPEC-024). The `AbilityUsed` holds, each in the
order the steps ran, one entry of `rolls` for each `roll` step (VTT-1340), one
of `outcomes` for each `outcome` step (VTT-1341), one of `compared` for each
`let` and each `compare` (VTT-1342), and one of `lookups` for each `lookup`
step (VTT-1419, SPEC-034). Each reading a step evaluated is one entry of
`readings` of the roll it read, in the order evaluated: the reading as written
with a call's values spliced in, its value, the lap's target and each operand
its condition's right side read, a nested reading's among them (VTT-1396). A
`let` that holds a reading also has its entry of `compared`, with those
operands. The amount of a change that rolls no die is in the `ResourceChanged`
entries it makes and in no entry of `rolls` (VTT-1522). An entry made outside
both an `each` over targets and one over a chosen actor carries an empty
`target_id` (VTT-1487). A read of a bound name is an operand with no scope and
no kind, under the name as its key, and so is the label a `lookup` step's key
was given by, which holds the label's word in `word` and no number (SPEC-034);
the other operands, a roll's `sides` and a use's `reference_id` and `entry_id`
are SPEC-028's. `outcome_summary` is written by `summaryOf` from the outcomes,
in the form SPEC-007 states.

**Reasons.** A resource's or a condition's event carries
`ability:<id>:<label>`, the label of the innermost arm of a `branch` the step
runs in, an arm around a `call` counting for the steps called, or
`ability:<id>:effect` for a step in no arm (`reason`). The `ResourceChanged` of
a cost carries `ability:<id>:usage`. An item's event has no field for a reason.

**A rehearsal.** `rules.Rehearse` runs a use as `Resolve` does, once for each
option of its widest input (SPEC-035), and answers only its error. At each
`branch` it also runs every arm the use does not take, each on a copy of what
the use has done so far (`apart`), and then the arm it takes; a reading made in
an arm not taken is written to a copy of its roll and leaves the use's record
as it was (`diceRead`); inside an arm of a `branch` on a name it runs only that
arm of a further `branch` on the same name (VTT-1521). In a rehearsal an item
change that does not fit is left undone and is no error, since whether a sheet
has room is the table's to say and the fixture's sheet says nothing of it. An
arm the use does not take also runs with each item an earlier arm took away put
back as it was (`lostInArm`, `putBack`), since a use that takes the one need
not have taken the other. Conformance's smoke pass uses every ability through
`smokeUse`, which calls `Rehearse`, so a step on an arm no roll of the smoke
pass takes is still run, and the steps of a count that comes to zero there are
not; which entries it uses an ability through is SPEC-028's. `unheldRead` reads
every expression of an ability with the words of its step from
`CompiledPower.Reads`, and the category each `compare` of one reads from
`comparedCategories`, since that step holds no expression.

**The dump.** `DumpCompiledPower` writes a compiled ability's targeting and
steps, a call with the steps compiled for it and its `result`, and
`runCompiledGoldens` holds each file of a ruleset's `goldens/compiled/` to
it.

**The shipped rulesets.** Both write every ability as a `targeting` and a
`procedure`, and each holds a `procedures/` directory. Each guide describes
the steps under "Procedures".

## Consequences

- A ruleset author who wants what was a rolled opposition, one roll compared
  against another, cannot write it as one `compare`: `against` reads no rolled
  name. The `opposed` step is where it belongs, and it is not built.
- A roll a `let` reads is a roll like any other and stands among `rolls`.
  A ruleset that rolls twice, binds the difference with a `let` and
  compares that against a literal has both rolls in every log SPEC-016
  sends a roll to.
- A die has one place. An amount that rolls is a `roll` step followed by an
  effect that reads its name.
- A rule about single dice, the highest of a roll or how many show enough,
  is a reading the ruleset writes; the engine holds no such rule by name. A
  mean is a `sum` divided by a `count`. A condition holds one comparison.
- A die that sets how many dice a roll rolls is one of that roll's dice. A
  ruleset that wants it apart rolls it in a step of its own.
- A reading is evaluated at the step that holds it, against the lap's
  target where its condition reads one, so one roll read in a lap over
  targets has a reading for each.
- A fault in what a procedure's expression holds, in its names, in where
  it reads the target or in a property's type shows only once an ability
  calls it, and it is named in that ability's file. A procedure nothing
  calls may hold an expression that does not parse.
- A `ceiling` and the depth of calls have no bound beyond their form, a
  whole number of at least 1 and no ring: only a DM installs a ruleset.
- The sender of a refused use is told the refusal's words, so the refusal
  of a count states the ceiling, which the ruleset writes, and no number
  evaluated from a sheet.
- One `resource_change` can write several `ResourceChanged` entries. The first
  holds the whole that was asked, and each says by `buffer_of` and
  `spilled_from` which other resource it belongs to.
- Nothing moves a piece on the board: no effect names a token.
- A new step is a new word in `stepWords`, its fields in `stepFields` or
  `kindFields`, a type with `run` and `reads`, a method of `compiler`, an arm
  of `toStepDump` and a definition in `procedure.schema.json`.

## Requirements

VTT-1317, VTT-1319, VTT-1320, VTT-1321, VTT-1322, VTT-1323, VTT-1324, VTT-1325,
VTT-1326, VTT-1327, VTT-1330, VTT-1331, VTT-1332, VTT-1333, VTT-1334, VTT-1335,
VTT-1336, VTT-1337, VTT-1338, VTT-1339, VTT-1340, VTT-1341, VTT-1342, VTT-1356,
VTT-1359, VTT-1360, VTT-1361, VTT-1362, VTT-1363, VTT-1364, VTT-1365, VTT-1366,
VTT-1367, VTT-1369, VTT-1370, VTT-1371, VTT-1372, VTT-1388, VTT-1389, VTT-1390,
VTT-1391, VTT-1392, VTT-1393, VTT-1394, VTT-1395, VTT-1396, VTT-1397, VTT-1399,
VTT-1409, VTT-1410, VTT-1416, VTT-1419, VTT-1439, VTT-1465, VTT-1471, VTT-1485,
VTT-1487, VTT-1489, VTT-1490, VTT-1495, VTT-1499, VTT-1500, VTT-1501, VTT-1502,
VTT-1503, VTT-1521, VTT-1522.
