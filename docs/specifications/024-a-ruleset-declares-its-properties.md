# SPEC-024: A ruleset declares its properties, each by key, type and the table's words

## Status

Accepted. Implemented by `internal/rules/format.go` (`Property`,
`PropertyNumber`, `PropertyResource`, `PropertyDerived`, `ResourceDef`,
`Ruleset.Version`,
`Ruleset.Properties`,
`Ruleset.Property`, `Ruleset.Sheet`, `SheetPage`, `SheetSection`,
`ShownUsage`, `Ruleset.FreeUsageName`, `CompiledPower.Description`),
`internal/rules/load.go` (`formatVersion`,
`formatVersionWant`, `checkFormatVersion`, `loadManifest`, `decodeStrict`,
`checkPropertyKey`, `reservedScopeWords`, `loadConditions`, `loadProperty`,
`loadResourceDef`, `itemRefIn`, `hasScopedRef`, `maxNameBytes`,
`checkManifestBounds`, `propertyTypes`, `checkPropertyRef`,
`checkExprRefs`, `crossValidateResources`, `noDerivedRead`, `maxRefIn`,
`checkPartRefs`, `checkSum`, `sumOutsideAPart`, `nameOutsideAStep`,
`checkSheet`, `sheetShown`, `checkSection`,
`ShownUsage.UnmarshalJSON`),
`internal/rules/procedure.go` (`loadAbility`, `compiler.ability`,
`compiler.expr`, `compiler.ref`, `compiler.effect`, `compiler.parameter`,
`compiler.exprParameter`),
`internal/rules/expr.go` (`Parse`, `Eval`, `scopedResolver`, `EvalContext`,
`Scope`, `parseScopeName`, `parseName`, `notEvaluated`, `funcArity`,
`sumName`, `countName`, `aggregates`, `parseReading`, `maxExprDepth`,
`minDiceCount`, `maxDiceCount`, `minDiceSides`, `maxDiceSides`,
`Expr.Scopes`, `Expr.ScopedRefs`, `Expr.MaxRefs`, `Expr.Sums`, `SumRef`,
`Expr.Names`, `Expr.HasDice`), `internal/rules/resolve.go`
(`resolveState.evalScoped`, `absentRead`)
and the schemas `internal/rules/schema/ruleset.schema.json` and
`ability.schema.json`. Pinned by
`internal/rules/property_test.go`,
`internal/rules/qa_property_format_test.go`, `internal/rules/load_test.go`,
`internal/rules/expr_test.go`, `internal/rules/expr_fuzz_test.go`,
`internal/rules/maximum_and_sum_test.go`,
`internal/rules/qa_maximum_and_sum_test.go`,
`internal/rules/derived_property_test.go`'s
`TestAnUnknownPropertyTypeIsRefusedNamingTheTypesWanted` and
`TestADerivedPropertyIsRefusedForEachFaultOfItsParts`,
`internal/rules/derived_in_use_test.go`'s
`TestAnAbilityReadingADerivedValueCompiles`,
`internal/rules/compile_test.go`'s `TestCompileDeterministic`,
`internal/rules/bound_name_test.go`,
`internal/rules/procedure_internal_test.go`'s
`TestAStepsExpressionIsHeldToWhatTheRulesetDeclares` and
`TestAParameterIsHeldToItsKind`, `internal/rules/ability_item_test.go`'s
`TestAPropertyKeyThatIsAScopeWordIsRefused` and
`TestAConditionWhoseIDIsAScopeWordIsRefused`,
`internal/rules/qa_ability_item_test.go`,
`internal/rules/schema_test.go`, `internal/rules/declared_sheet_test.go`,
`internal/rules/qa_declared_sheet_test.go`,
`internal/rules/ruleset_version_test.go`,
`internal/rules/qa_ruleset_version_test.go`,
`internal/rules/ability_description_test.go`,
`internal/rules/qa_ability_description_test.go`,
`internal/rules/forms_test.go` and `internal/rules/qa_forms_test.go` for a
form's fields, `internal/rules/places_test.go`,
`internal/rules/qa_places_test.go`,
`internal/rules/places_holding_abilities_test.go` and
`internal/rules/qa_ability_places_test.go` for a place's fields and a
section of places,
`internal/rules/conformance/conformance_test.go`,
`internal/rules/conformance/qa_shipped_descriptions_test.go` and
`internal/rules/conformance/qa_shipped_catalogue_test.go`'s
`TestQASCShippedAbilityDescriptionsHoldNoDigit`.
Every ruleset under
`rulesets/` is written in this format. How a character's sheet is read
against the properties is SPEC-025, a ruleset's forms and its catalogue
of entries are SPEC-027's, its places and an ability's item SPEC-028's,
a derived property's parts and its value SPEC-029's, and how an ability's
procedure is written, checked and run SPEC-032's.

## Principles served

Principles 13, 23, 24, 25, 27, 28 and 35 of `docs/blueprint.md`:

- **13.** Every property has a display name and an explanation, so whoever is
  shown it can be told it in the table's words.
- **23.** A property is declared by its ruleset, never by the engine, which
  knows a property only as a `number`, a `resource` or a `derived` value and
  nothing of any game system's; how a character's sheet is laid out is the
  ruleset's too, and so is the word for an ability that spends no resource.
- **24.** A property is a `number`, a `resource` or `derived`, and a ruleset
  declares no other kind; an expression is read in one closed grammar, and
  an ability's procedure holds steps of one closed list (SPEC-032), so a
  ruleset runs nothing the engine does not define.
- **25.** A key a ruleset reads that no property declares, or reads as
  another type than a position admits, is refused when the ruleset loads,
  with the file, the field and the key named, and so is a declared `sheet`
  that does not fit the ruleset, and a manifest whose id, version or name
  the log could not carry.
- **27.** A declared `sheet`'s sections name property keys, usages and
  places, never an ability or an entry, so an ability the ruleset adds
  stands in its usage's section.
- **28.** Every ruleset declares its own version, which the log names before
  the outcomes the ruleset decides (SPEC-026).
- **35.** Each property carries its own explanation, which is served to
  every participant, and an ability may carry the ruleset's description of
  it, which is served with the ability (SPEC-012).

## How it works

**The manifest.** A ruleset's `ruleset.json` holds `id`, `name`,
`format_version`, `version`, `properties` and, optionally, `sheet`,
`free_usage_name`, `forms`, `places` and `aim_by_team`; the forms, and the
entries `rules.Load` reads from the ruleset's `catalogue/`, are SPEC-027's,
the places SPEC-028's, and `aim_by_team`, with the `aim_at` it makes every
ability file state, SPEC-031's. `loadManifest` decodes it with `decodeStrict`,
which
refuses a field the format does not know, in the manifest, in a property,
in the sheet, in a form or in a place, as
`rules: <path>: json: unknown field "<field>"`, in a usage after `invalid
shown usage object: `; `encoding/json` matches a field's name
without regard to case, so a case variant of a defined field is read as it
(VTT-1018).
Every other refusal of a ruleset below has the form `rules: <path>: field
"<field>": <message>`, which `fieldErr` writes. `<path>` is the file's path
as it was loaded, except that `crossValidateResources`' refusals name
`ruleset.json` alone.

**The format version, read first.** Before the strict decode,
`loadManifest` reads
`format_version` alone, when the whole file parses as one JSON object or as
`null`, through `checkFormatVersion`; a file that is `null` reads as one with
no `format_version`, and any other file is left to `decodeStrict`.
`checkFormatVersion` refuses anything but the string `"4"` on that field, a
`format_version` written as `null` among it: an absent field
with `is absent: ` and `formatVersionWant`, any other value with
`unsupported value `, the value as written, `: ` and `formatVersionWant`.
`formatVersionWant` says that this loader reads format `"4"`, which declares
every property under `properties` and writes every ability as a `targeting`
and a `procedure` of steps, and names `docs/adr/012-the-rules-contract.md`
(VTT-1374).

**The ruleset's id, name and version.** `id` and `name` are the ruleset's
id and display name, and `version` is the ruleset's own version, not the
format's: free text its author declares and keeps true. After the strict
decode `loadManifest` refuses each of the three absent, `null` or empty, in
that order, as `field "<field>": must not be empty`, and `rules.Load` keeps
them as written as `Ruleset.ID`, `Ruleset.Name` and `Ruleset.Version`
(VTT-970, VTT-971). `checkManifestBounds` then refuses an `id` or a
`version` longer than `maxIDBytes` and a `name` longer than `maxNameBytes`,
in that order, each as `field "<field>": must be at most <bound> bytes, got
<length>`, before it reads a property key (VTT-972); the bounds are the
ones the log's entry naming the ruleset has (SPEC-018, SPEC-026).
`ruleset.schema.json` lists `version` as required, a string of at least one
character whose description states its bound (VTT-986), and the
descriptions of `id` and `name` state theirs (VTT-1022 for the id).
Both shipped rulesets declare one. What the log makes of the version
is SPEC-026's.

**A property.** Each entry of `properties` holds `key`, `type`, `name` and
`description`. `rules.Ruleset.Properties` keeps them in the order the file
declares them, each a `rules.Property`, and `Ruleset.Property(key)` returns
the one under a key, or nil.
- **`key`** is what an expression reads. `checkPropertyKey` refuses one that
  is empty, that does not match `^[A-Za-z_][A-Za-z0-9_]*$`, that is a scope
  word, `caster`, `target` or `item` (`reservedScopeWords`), as `property
  key "<key>" is a reserved scope word (caster/target/item): "@<key>.x"
  would read <key> as a scope`, or that an earlier property declares,
  whatever either's type (VTT-612, VTT-1085). `loadConditions` refuses a
  condition whose id is a scope word, naming the condition's file and `id`
  (VTT-1086), so a condition's id spliced in for a parameter cannot stand
  in a reference's scope. `checkManifestBounds` bounds a key at `maxIDBytes`
  (SPEC-018).
- **`type`** is `number` (`PropertyNumber`), `resource`
  (`PropertyResource`) or `derived` (`PropertyDerived`); `loadProperty`
  refuses a type that is absent or any other string, as `property "<key>":
  unknown type "<type>" (want "number", "resource" or "derived")`
  (VTT-1207). What a derived property carries, its `parts`, is SPEC-029's.
- **`name`** is the display name and **`description`** what the property
  means at the table; `loadProperty` refuses either absent or empty (VTT-610).
  Neither has a length bound (SPEC-018).

**What a resource carries.** A `resource` property may hold
`default_max_expr` and `thresholds`, which `loadResourceDef` parses into the
property's `Resource`, a `*rules.ResourceDef`; `Resource` is set exactly when
the type is `resource`. A threshold requires `when`, `apply_condition` and
`remove_when_false` (VTT-628), and its `apply_condition` names a declared
condition (VTT-1373). Neither `default_max_expr` nor a threshold's `when`
holds a sum, a bound name, dice or a scoped reference (VTT-1347, VTT-1350),
and a `default_max_expr` reads no maximum (VTT-1174): `loadResourceDef`
refuses, after the expression parses, a sum, as `holds sum(<place>, <key>),
and only a derived property's part holds a sum`, then a bound name, as
`reads $<name>, and only a step of a procedure reads a bound name`, then,
in a `default_max_expr`, a `^` reference, bare or scoped, as `reads <ref>,
and a default maximum reads no maximum`, then dice, in words that open `must
not contain dice`, then a reference to the item, as `reads <ref>, and
<field> is a single-actor position, which reads no item`, and then any
other scoped reference, in words that open `must not contain a scoped
reference`, each naming the field. A `number` property that holds either
field is refused, naming the field (VTT-615), and so is a derived one
(SPEC-029); on a property of any type, `default_max_expr`, `thresholds` or
`parts` present as `null` reads as absent.

**Where a value lives.** A number property's value is an entry of an actor's
`attributes`, a resource property's current value and maximum an entry of its
`resources`, each under the property's key, but for a `number` property a
form lists, whose value is what a catalogue entry of that form holds under
its key in `values` (SPEC-027) and never a sheet's: it is declared in
`properties` as any other, so an expression may read it, and a sheet holding
it under `attributes` is refused where it enters (SPEC-025). A derived
property's value lives on no sheet: it is computed for its holder at each
read (SPEC-029), and a sheet holding its key is refused where it enters
(SPEC-025). An expression reads a number property, or a derived one, as
`@key`, a resource property's current value as `#key` and its maximum as
`^key` (VTT-1173): bare in a single-actor position, a resource's
`default_max_expr`, a threshold's `when` and a derived property's part, and
scoped as `@caster.key`, `@target.key`, `#caster.key`, `#target.key`,
`^caster.key` or `^target.key` in a two-actor one, an expression of a step of
an ability's procedure (SPEC-032), where `compiler.ref` refuses a bare
reference, in words that open `bare reference <ref> not allowed here: this is
a two-actor position` (VTT-1347). In a two-actor position of an ability that
names an item, an expression also reads a value of the item as `@item.key`,
the value the entry of the use's reference holds; what an ability may read of
its item, and what is refused, is SPEC-028's. Which keys a sheet may hold,
and where it is read against the ruleset, is SPEC-025.

**Where a key is checked.** `propertyTypes` maps each declared key to its
type, and `checkPropertyRef` is asked for a key as a `number` or as a
`resource`: `@` asks for a number, and `#` and `^` each for a resource. It
refuses a key no property declares (`references undeclared property "<key>"`,
VTT-1345) and one declared as another type than the one asked for (`reads
<type> property "<key>" as a <type>`, VTT-1346), naming the file and the
field, and it passes a derived property where a number is asked for
(VTT-1351), so a derived key is refused where a resource is, as `reads
derived property "<key>" as a resource`. It is called at these places, and
`git grep -nE 'checkPropertyRef\(|checkExprRefs\(' -- internal/rules
':!*_test.go'` finds no other: `checkPartRefs`, for each part of a derived
property (VTT-1199, SPEC-029); `crossValidateResources` through
`checkExprRefs`, for a resource's `default_max_expr` and a threshold's
`when`; `compiler.ability`, for an ability's cost, `usage.limited.resource`,
which names a resource; `compiler.parameter`, for a value a `call` hands a
parameter of kind `number` or `resource`; and, in each step an ability runs,
its own or a called procedure's with that call's values spliced in,
`compiler.ref` for every `caster` and `target` reference of the step's
expression, and `compiler.effect` for an effect's `resource`. So `^` naming a
key no property declares, a number or a derived property is refused in a
part, in a threshold's `when` and in a step's expression as its ability runs
it (VTT-1199, VTT-1352). Before `checkExprRefs` reads a `default_max_expr`,
`crossValidateResources` runs `noDerivedRead` over it, which refuses a `@`
reference to a derived property, as `reads derived property "<key>", and a
default maximum reads only what a sheet holds` (VTT-1174): of the positions
that read a number, it is the one that reads no derived value. A fault in a
step of a called procedure is named against the ability's file, with the path
through its calls. A procedure no ability calls is never compiled (SPEC-032),
and a value handed an `expr` parameter that no step of its procedure reads is
parsed, refused for a sum or a bound name, and nothing more, so a key named
only there is not checked.

**Where a sum is checked.** Only a derived property's part holds a sum
(VTT-1350). `sumOutsideAPart` refuses one, as `holds sum(<place>, <key>), and
only a derived property's part holds a sum`, naming the first the expression
holds: in a resource's `default_max_expr` and a threshold's `when` (above),
and, as its ability runs it, in a value a `call` hands an `expr` parameter,
on the value's own field `<step>.with.<param>`, and in a step's expression.
`git grep -n 'sumOutsideAPart(' -- internal/rules ':!*_test.go'` finds those
callers and no other, and `git grep -n -E '[^a-zA-Z.]Parse\(' -- internal
':!*_test.go'` finds, beside `Parse` itself, every place an expression is
parsed: a part's, in `loadParts`, and theirs.
In a part,
`checkPartRefs` hands each sum to `checkSum`, which refuses, under the
part's `expression` field, a place the ruleset does not declare, as `sums
over place "<place>", which the ruleset does not declare`, a place that
holds abilities, as `sums over place "<place>", which holds abilities`,
and a property that no form the place holds lists, as `sums property
"<key>" over place "<place>", and no form that place holds lists it`
(VTT-1177). So a sum names a `number` property a form lists (SPEC-027),
which a part reads in no other way (SPEC-029).

**A procedure's parameters.** A procedure's parameters, their kinds and what
a `call` may hand each are SPEC-032's. A value handed a `number` or a
`resource` parameter is a key checked as above, and one handed a `condition`
parameter names a declared condition (VTT-1373).

**An expression.** `rules.Parse` reads an expression in this closed
grammar, and refuses anything else as a `ParseError` naming the position:

    expr    := term (('+'|'-') term)*
    term    := factor (('*'|'/') factor)*
    factor  := primary ('d' primary)?
    primary := INT | DICE | ref | name | func | sum | '(' expr ')'
    DICE    := INT 'd' INT
    ref     := ('@'|'#'|'^') (scope '.')? IDENT
    name    := '$' IDENT
    scope   := 'caster' | 'target' | 'item'
    func    := ('floor'|'max'|'min'|'half') '(' expr (',' expr)* ')'
    sum     := 'sum' '(' IDENT ',' IDENT ')'
    IDENT   := [A-Za-z_][A-Za-z0-9_]*

- **References.** `@` reads a number or a derived value, `#` a resource's
  current value and `^` a resource's maximum (VTT-1173). A reference with no
  scope is bare. An identifier a `.` follows is a scope only when it is
  exactly `caster`, `target` or `item`, and any other is refused, as
  `unknown scope "<word>" (valid scopes: caster, target, item)`; a `.` with
  no identifier after it is refused, and `@caster` with no `.` is a bare
  reference to a number named `caster`, which no property may be. `Parse`
  reads a bare or a scoped reference in any position, `#item.key` and
  `^item.key` among them, and checks no name against a ruleset: `Scope`
  records each reference's scope, `ScopeNone` for a bare one, `Expr.Scopes`
  and `Expr.ScopedRefs` answer them, `Expr.Refs` the `@` and the `#` names
  and `Expr.MaxRefs` the `^` names, and the loader refuses what a position
  does not allow and a name the ruleset does not declare (above), `^item` in
  every position (SPEC-028).
- **A bound name.** `$name` is a `$` and an identifier, with no scope and
  no key. `parseName` refuses a `$` no identifier follows, as `expected
  identifier after '$'`, and a `.` after the name, as `a bound name is
  written $<name>, with no scope and no key`. `Expr.Names` answers each
  name once, in the order first written, and a bound name is no reference:
  `Expr.Refs`, `Expr.MaxRefs`, `Expr.ScopedRefs` and `Expr.Scopes` answer
  none of it. `Parse` reads one in any position, and the loader refuses it,
  as `reads $<name>, and only a step of a procedure reads a bound name`
  (`nameOutsideAStep`), in a resource's `default_max_expr`, a threshold's
  `when` and a derived property's part
  (`TestLoadRefusesABoundNameOutsideAStep`). What a bound name holds, and
  where a step may read one, is SPEC-032's.
- **A sum.** `sum(place, key)` is the word `sum` and two bare identifiers,
  a place's key and a property's, neither an expression. After `sum(`,
  `parseSum` reads four tokens and refuses at the first that is not what
  it expects: an identifier, else `sum expects a place's key, found
  <token>`; a `,`, else `expected ',' after sum's place, found <token>`; an
  identifier, else `sum expects a property's key, found <token>`; and a
  `)`, else `expected ')', found <token>`. So `sum(a+1, b)` is refused at
  its `+` for the missing `,`, and `sum(a, b+1)` at its `+` for the missing
  `)` (VTT-1403). A `sum(` that a `$` follows is a reading, below.
  `Expr.Sums` answers each as a `SumRef` of its `Place` and `Key`, in the
  order written. A sum is no reference: `Expr.Refs`, `Expr.MaxRefs`,
  `Expr.ScopedRefs` and `Expr.Scopes` answer none of it. `Parse` reads one
  in any position, and the loader refuses it anywhere but a derived
  property's part (above).
- **A reading.** `sum`, `count`, `max` or `min`, a `(`, one `$name`, then
  either `)` or `where`, a subject, a comparison, an expression and `)`:
  `count($pool where face at_least 5)`. The subject is `face` or `rank`
  and the comparison one of `at_least`, `more_than`, `at_most`, `less_than`
  and `equal`; `where`, `face` and `rank` are words only there, so a roll
  may bear any of them as its name. `max(` and `min(` open a reading when
  one `$name` and then `)` or `where` follow, and the function otherwise,
  so `max($a, 1)` is the function. `parseFuncCall` and `parseReading`
  refuse a `count(` no `$` follows, as `count expects a roll's name, written
  $name, found <token>`; a `sum(` or a `count(` whose name neither `)` nor
  `where` follows, as `expected ')' or 'where', found <token>`; another
  subject, as `a reading's condition is on face or rank, found <token>`;
  and another
  comparison, as `unknown comparison <token>: must be one of` and the five
  (VTT-1401). `Expr.Names` answers a reading's roll among the names, and
  the references of its condition's right side are answered as any other.
  `Parse` reads one in any position; where a step may hold one, and what it
  comes to, is SPEC-032's. Outside a step the loader refuses it for its
  name, as a bound name. `Eval` refuses one (`notEvaluated`), as `rules:
  expr: <reading> is a reading of a roll's dice, which is not evaluated
  here`; a step's expression reads it (SPEC-032).
- **Dice.** `d` binds tighter than `*` and `/`, which bind tighter than `+`
  and `-`, so `1d6+2` is `(1d6)+2` and `2*3d6` is `2*(3d6)`. A die's count
  and its sides may each be any primary, so `(@caster.n)d(@item.sides)` and
  `1d(@caster.faces)` are dice. A count or sides that is itself a die not
  written in parentheses is refused, as `ambiguous dice chain: parenthesize
  (e.g. (2d3)d4 or 2d(3d4))`, whether written `2d3d4` or `2 d 3 d 4`, and
  `(2d3)d4` and `2d(3d4)` are read as written. A count lies within
  `minDiceCount` and `maxDiceCount` and a side count within `minDiceSides`
  and `maxDiceSides`: an operand written as an integer is checked when the
  expression parses, any other when it is evaluated, naming the value.
- **Tokenizing `d`.** Digits followed at once by `d` and a digit are one
  die (`2d6`). Otherwise `d` starts an identifier, and right after a
  complete primary an identifier that is `d`, or `d` and digits alone, is
  the dice operator; anywhere else it is an ordinary identifier, so `@d6` is
  a reference to `d6`, and a bare identifier not followed by `(` is refused,
  as `unexpected identifier "<word>" (bare identifiers are only valid as
  function calls: floor/max/min/half/sum/count)`.
- **Functions.** `max` and `min` take two arguments or more, and `floor`
  and `half` exactly one (`funcArity`); any other name but `sum`
  (`sumName`) and `count` (`countName`), which are no functions of an
  expression, is refused, as `unknown function "<name>"`.
- **Numbers.** Arithmetic is on integers alone. `/` divides rounding down,
  so `-7/2` is `-4`; `half(x)` is `floor(x/2)` and `floor(x)` is `x`.
  There is no unary `-` or `+`. An integer literal Go's `int` cannot hold
  is refused when the expression parses, and nesting deeper than
  `maxExprDepth` as `expression nested too deeply (max <maxExprDepth>)`.
  Division by zero is an error of the evaluation.
- **Evaluation.** An actor's values are handed in as an `EvalContext`:
  `Attrs`, read by `@`, `Resources`, the current values, read by `#`, and
  `Maxima`, read by `^`, which holds no key for a resource held with no
  maximum. `rules.Eval(e, held, roller)` evaluates a single-actor position
  against one `EvalContext`, and refuses a scoped reference. A step's
  expression, a two-actor position, is evaluated by
  `resolveState.evalScoped`, whose `scopedResolver` refuses a bare reference,
  reads a `caster` or `target` reference from that actor's `EvalContext` and
  an `item` reference from the values of the item the ability is used with,
  and refuses `#item` and `^item`. A reference to a value the values handed
  in do not hold is an error naming it; for `^key` it says `resource "<key>"
  has no maximum` when `Resources` holds the key and `unknown resource
  "<key>"` when it does not; before `scopedResolver` is asked, `absentRead`
  refuses, in its own words, a derived value, a number or a maximum a use's
  actor lacks (SPEC-028). Neither evaluator computes a derived value: each
  reads under `@` what `Attrs` holds, and `sheetOf` puts the totals there
  for a use (SPEC-028). Neither reads a sum: `notEvaluated` refuses one for
  both, as `rules: expr: sum(<place>, <key>) is a sum over a place, which is
  not evaluated here` (`TestEvalRefusesASumInWords`), and a part's sum is
  read by the reader SPEC-029 states. `Eval` refuses a bound name, as `rules:
  expr: $<name> is a bound name, which is not evaluated here`
  (`TestEvalRefusesABoundName`); a step's expression reads what an earlier
  step bound (SPEC-032). Dice roll through the `Roller` handed in, and
  `Parse` rolls none. The loader refuses dice where no roll is recorded, a
  resource's `default_max_expr`, a threshold's `when` (above) and a derived
  property's part (SPEC-029), and in every expression of a step but a `roll`
  step's (SPEC-032), so dice stand in a `roll` step alone, which
  `AbilityUsed` records with its dice and what it read. In
  `rulesets/dnd45e-minimal`, the threshold of `hp` that applies `bloodied`
  reads `^hp`.

**An ability's procedure.** How an ability's `targeting` and `procedure` are
written, checked when the ruleset loads and run at a use is SPEC-032's; a
reach taken from the item is SPEC-028's.

**The sheet.** `sheet` is how a character's sheet is laid out: a list of
pages, each with a `name` and its `sections`, each section with a `name`
and exactly one of `values`, a list of property keys, `conditions`, which
is `true`, `abilities`, a list of usages, each the string `"at_will"`
or an object `{"spends": "<key>"}`, and `places`, a list of place keys
(SPEC-028). `rules.Load` returns it as
`Ruleset.Sheet`, a `[]SheetPage` whose sections are `SheetSection` and
their usages `ShownUsage`, in the order declared, and nil for a manifest
without `sheet` or with `"sheet": null`
(VTT-824). In a usage, `ShownUsage.UnmarshalJSON` refuses any other
string, naming the string, a field other than `spends`, naming the field,
and an object without `spends`; none of these refusals names where in the
sheet the usage stands. A section's kind present as `null` reads as absent,
and a kind of another JSON type is refused by the decode. `checkSheet` runs
after the abilities compile, so every refusal above keeps its message and
its order, and refuses, itself or through `checkSection` for a
section's own faults, naming
the field by its path from `sheet`, as
`sheet[<i>].sections[<j>].values[<k>]`:
- a sheet with no page, a page with an empty name, the name of a page
  before it or no section, a section with an empty name, showing none or
  more than one of `values`, `conditions`, `abilities` and `places`, with
  `conditions` `false`, or with an empty list (VTT-1019);
- a key under `values` no property declares, and a `spends` of a key no
  resource property declares, an empty key among them (VTT-826), and a key
  under `places` no place declares (VTT-1060), and one naming a place that
  holds abilities (VTT-1078, SPEC-028);
- a key named more than once among the sections' `values`, a usage more
  than once among their `abilities`, and the conditions in more than one
  section (VTT-827), and a place more than once among their `places`
  (VTT-1060);
- on the field `sheet`, naming the ability, an ability of the ruleset whose
  usage no section names, the first in id order (VTT-828), and then, naming
  the place, a place of the ruleset that holds no abilities and that no
  section shows, the first in declared order (VTT-1079): a place that holds
  abilities stands in no section, its abilities shown by their usages.

A key may stand both as a value and in the usage that spends it, a property
need not stand at all, a `spends` of a resource no ability spends loads,
and a ruleset that declares places and no `sheet` loads.
`ruleset.schema.json` describes `sheet` and every field it holds (VTT-829).
`sheet` is optional, and `format_version` is `"4"` either way.
`rulesets/dnd45e-minimal` declares a sheet; `rulesets/tavern-brawl` declares
none. `GET /api/ruleset` and `get_ruleset` serve it (SPEC-012), and
the browser client's panel draws it (SPEC-022).

**An ability's words.** An `abilities/*.json` may hold `description`, the
ruleset's own words for what the ability does. `loadAbility` refuses
one present and empty, as `field "description": must not be empty`
(VTT-848), and `compiler.ability` keeps it as `CompiledPower.Description`, none
for an ability that declares none or declares it `null` (VTT-847).
`rules.Load` checks nothing of what it says beyond its being non-empty,
`rules.Resolve` does not read it, and `compiledPowerDump` has no field for
it, so the compiled goldens do not carry it. `ability.schema.json` describes
it as an optional string of at least one character (VTT-849). A
`ruleset.json` may hold `free_usage_name`, what the table calls an ability
that spends no resource: `loadManifest` refuses one present and empty, as
`field "free_usage_name": must not be empty` (VTT-857), and `rules.Load`
keeps it as `Ruleset.FreeUsageName`, none when it is absent or `null`
(VTT-856); `ruleset.schema.json` describes it as an optional string of at
least one character (VTT-858). Every ability under `rulesets/` declares a
description with no digit, so its words stay true whatever figures its
procedure holds (VTT-850). A digit is a rune `unicode.IsDigit` reports, a
decimal digit of any script: `checkShippedDescriptions`, which
`TestEveryShippedAbilityCarriesADescriptionWithNoDigit` runs over the files
under `rulesets/*/abilities/`, refuses the ASCII digits, and
`TestQASCShippedAbilityDescriptionsHoldNoDigit`, in the loaded
descriptions, and `TestQAShippedAbilityDescriptionsNonEmptyNoDigit`, in
each ability file's, refuse any; a number spelled out, and a numeral that
is no decimal digit, such as `²`, passes every one of them, and each fails
when it finds nothing to read. `rulesets/dnd45e-minimal` names an ability
that spends no resource "At will"; `rulesets/tavern-brawl` names none. `GET
/api/ruleset` and `get_ruleset` serve both (SPEC-012), and the browser
client's panel titles an ability's button by them (SPEC-022).

**Where a property's meaning is read.** A property's `description` says what
it means at the table. `GET /api/ruleset` and the MCP tool `get_ruleset`
serve every property's key, type, name and description, and a derived
property's parts (SPEC-012), and each guide under `rulesets/` points to
`get_ruleset` for them.

## Consequences

- A `ruleset.json` that parses as one JSON object in another format is
  refused on its `format_version` before any other field is read, so its
  author is told which format this loader reads rather than which field is
  unknown.
- A `ruleset.json` without a `version` is refused, so every ruleset an
  operator serves names one; a correction its author makes without
  changing it is served as the same version (SPEC-026).
- A new type of property needs a change to `loadProperty` and the schema,
  and a new field on a property, a visibility among them, a change to the
  loader and the schema, since the strict decode refuses a field it does not
  know. ADR-012 gives a property a visibility; the format has no such field,
  so every participant is served every property.
- A new kind of section needs a change to the loader, the schema, the
  route's answer (SPEC-012) and the client, where `sheetFor` fails the
  typecheck until it handles the kind `SheetSection` names (SPEC-022).
- A ruleset that declares a sheet shows every ability's usage and every
  place of entries in a section, so one that adds an ability of a new
  usage, or a place of entries, names it in a section.
- `caster`, `target` and `item` are words of the grammar, so a ruleset
  names no property and no condition with one, and a new scope is a change
  to `parseScopeName`, `reservedScopeWords`, every position check that
  reads a scope, and `ruleset.schema.json`'s description of a property
  key, which names `caster`, `target` and `item` and which no check holds
  to `reservedScopeWords`.
- A ruleset declares, as a property of the type it is read as, a derived
  property counting as a number wherever one is read but in a
  `default_max_expr`, every property key it reads in a derived property's
  part, a resource's `default_max_expr` or a threshold's `when`, a cost, a
  value a `call` hands a `number` or `resource` parameter, or a step an
  ability runs.
- `git grep -n -E '\.Sigil|\.Refs\(\)|MaxRefs\(\)' -- '*.go' ':!*_test.go'`
  finds, beside `MaxRefs`' own definition, every place that tells one sigil
  from another. At load:
  `checkExprRefs` and `checkPartRefs`, which ask for a number under `@`
  and for a resource under `#` and under `^`; `checkDerived`, which
  follows a part's `@`; `noDerivedRead`, which refuses a derived property
  under `@` in a default maximum, and `maxRefIn`, which finds a `^` there;
  `compiler.ref`, which asks for a resource under every sigil but `@`; and
  `itemScope.read` and `itemRefIn`, which refuse the item under every
  sigil but `@`. At a use: `absentRead`, which reads `@` as a derived value
  or a number and `^` as a maximum (SPEC-028). In the conformance run:
  `unheldRead`, which reads `@`.
- `rules.Resolve`'s refusals of a use name a step by its word and a
  property by its key; they are not in the table's words.
- An ability's description is not read against its procedure, so a stat, a
  defense or a condition it names is a word a change to the procedure must
  carry along, and nothing goes red if it does not.

## Requirements

VTT-610, VTT-612, VTT-615, VTT-1374, VTT-628, VTT-824, VTT-826, VTT-827,
VTT-828, VTT-829, VTT-847, VTT-848, VTT-849, VTT-850, VTT-856, VTT-857,
VTT-858, VTT-970, VTT-971, VTT-972, VTT-986, VTT-1018, VTT-1019, VTT-1022,
VTT-1060, VTT-1078, VTT-1079, VTT-1085, VTT-1086, VTT-1173, VTT-1174,
VTT-1177, VTT-1199, VTT-1207, VTT-1345, VTT-1346, VTT-1347,
VTT-1350, VTT-1351, VTT-1352, VTT-1373, VTT-1401, VTT-1403.
