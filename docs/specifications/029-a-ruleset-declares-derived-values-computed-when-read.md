# SPEC-029: A ruleset declares derived values, each computed from its parts when it is read

## Status

Accepted. Implemented by `internal/rules/format.go` (`PropertyDerived`,
`Part`, `Property.Parts`, `Ruleset.DerivedOrder`), `internal/rules/load.go`
(`propertyJSON.Parts`, `partJSON`, `loadProperty`, `loadParts`,
`checkPartRefs`, `partWordReads`, `summedPlain`, `checkDerived`, `reached`,
`loadManifest`), `internal/rules/reads.go` (`declared.wordReads`),
`internal/rules/derived.go` (`DerivedValue`, `DerivedValue.Absent`,
`DerivedValue.Why`, `PartValue`, `Ruleset.Derived`, `holding`, `holdingOf`,
`reader`, `missingError`, `faultError`, `absent`) and the schema
`internal/rules/schema/ruleset.schema.json`. `rulesets/dnd45e-minimal`
declares the derived property `ac`, and `rulesets/tavern-brawl` none. The
grammar a part is written in, and where the key it reads is checked, is
SPEC-024's; a sheet holding a derived key is refused by SPEC-025; a use, a
threshold and the conformance run read a derived value as SPEC-028 states;
the route and the tool that answer one are SPEC-012's, and the panel that
draws one SPEC-022's. Pinned by `internal/rules/derived_property_test.go`,
`internal/rules/qa_derived_property_test.go`,
`internal/rules/derived_ring_test.go`,
`internal/rules/qa_derived_ring_test.go`,
`internal/rules/derived_value_test.go`,
`internal/rules/qa_derived_value_test.go`,
`internal/rules/derived_in_use_test.go`'s
`TestAUseOfADerivedValueLeavesNoDerivedKeyOnASheet`,
`internal/rules/shipped_no_copied_maximum_test.go`,
`internal/rules/conformance/conformance_test.go`'s
`TestConformanceOverRulesetsGlob` and, for a part that reads a category, a
number per value or a chart, `internal/rules/lookup_test.go`,
`internal/rules/qa_charts_lookup_test.go` and
`internal/rules/qa_charts_edges_test.go`.

## Principles served

Principles 3, 13, 23, 24, 25, 27 and 35 of `docs/blueprint.md`:

- **3.** No sheet holds a derived value, and the folded state holds one only
  as an open question recorded it: each read computes it from the
  sheet the fold holds and the served ruleset's parts and catalogue, so it
  is explained by the entries that made that sheet together with the
  ruleset, which the log names by id and version at a use (SPEC-026); an
  `AbilityUsed` and a `UseAsked` record the one they read, as testimony (below).
- **13.** A derived property has a display name and a description as any
  property has, and each of its parts a name, so a total that computes is
  shown with what it is made of in the ruleset's words. Why a value is
  absent is not said so (Consequences).
- **23.** What a derived value is made of is the ruleset's: `internal/rules`
  knows a part only as a name and an expression, so `ac`, "Base" and "Armor"
  are `rulesets/dnd45e-minimal`'s words.
- **24.** A part is an expression of the one closed grammar, with no dice,
  and derived properties that read each other are refused, so no ruleset
  makes a read loop.
- **25.** A derived property with no part, a part without a name or with a
  name the property uses already, an expression that does not parse or
  reads what a part may not, and properties that read each other, are
  refused when the ruleset loads, with the file and the field named.
- **27.** A total that sums over a place reads, at each read, the values of
  the catalogue entries the holder's references name there, so a sheet holds
  no copy of a number its entries decide.
- **35.** A derived property's parts are served as data with the property,
  and a holder's totals with each part's value (SPEC-012).

## How it works

**A derived property.** A property whose `type` is `derived`
(`PropertyDerived`) holds `parts`, a list in which each part is a `name` and
an `expression`; its `key`, `name` and `description` are any property's
(SPEC-024). `loadProperty` reads the parts through `loadParts`, and
`rules.Load` keeps them as `Property.Parts`, each a `rules.Part` of its
`Name`, its parsed `Expression` and its text as written, `ExpressionSrc`, in
the order the manifest writes them (VTT-1166). `Parts` is set exactly when
the type is `derived`. A part's name is free text: one of a single space
loads, names are compared byte for byte, and two derived properties may use
one name (`TestQADPTwoDerivedPropertiesMayShareAPartName`). The strict
decode refuses a field a part does not define
(`TestQADPPartWithAFieldTheFormatDoesNotKnowIsRefused`).

**What `loadProperty` refuses.** Each refusal names the manifest's path and
the field, in the form SPEC-024 states, and opens `property "<key>"`:
- under `properties[<i>].parts`, `parts` on a `number`, a `resource` or a
  `category` property, an empty list among them, as `is a number; only a
  derived property carries this field`, or `is a resource; ...`, or `is a
  category; ...` (VTT-1167);
- on a derived property, the fields only a category or a number carries
  (SPEC-024), and then, under `properties[<i>].default_max_expr` or
  `properties[<i>].thresholds`,
  either field, as `is derived; only a resource
  carries this field` (VTT-1198);
- under `properties[<i>].parts`, a derived property whose `parts` is
  absent, `null`, which reads as absent (SPEC-024), or an empty list, as `:
  a derived property carries at least one part` (VTT-1168);
- then part by part in the order written, under
  `properties[<i>].parts[<j>].name`, a name that is empty, as `: must not be
  empty`, and a name an earlier part of the property has, as `: duplicate
  part name "<name>"` (VTT-1168); and under
  `properties[<i>].parts[<j>].expression`, an expression that does not
  parse, an absent one among them, in `Parse`'s words (VTT-1208), then one
  holding dice, as `: must not contain dice (a part is evaluated without
  recording its rolls)`, then one reading the item, as `: reads <ref>, and a
  part is a single-actor position, which reads no item`, then one holding
  any other scoped reference, as `: must not contain a scoped reference
  (@caster.x / @target.x): a part is a single-actor position, write a bare
  reference instead` (VTT-1169).

`loadForms` refuses a form that lists a derived property, as it
does any property that is neither a `number` nor a `category` (SPEC-027); a
`values` section of
a declared `sheet` may name one (SPEC-024).

**What a part reads.** A part is a single-actor position, read against the
one actor that holds the property, its holder. With a bare reference it
reads `@key`, a `number` property no form lists or another derived
property of the same holder (VTT-1180); `#key`, a resource's current value;
and `^key`, a resource's maximum; and it reads `sum(place, key)`, which
only a part holds. A `number` that states `per` it reads with a word in
brackets, `@key[<word>]` or `@key[~category]`, the holder's own category
giving the word (VTT-1411, SPEC-024), and it reads one number of a chart's
answer with `lookup(...)`, each key given by an expression of the holder's
values, by `~category`, the holder's own, or by a word written out
(VTT-1417, SPEC-034). It rolls no dice and names no second actor and no
item (above). Once the charts, the forms and the places have loaded,
`loadManifest` runs
`checkPartRefs` over every part, property by property and part by part,
under the field `properties[<i>].parts[<j>].expression`, and refuses, in
this order: of the keys read with `@`, a key
no property declares or one that is no number, as SPEC-024 states for
every position, and, for a `number` a form lists, `reads number property
"<key>", which form "<form>" lists: no sheet holds it`, the form being the
first in declared order that lists it (VTT-1170); of the keys read with `#`
and `^`, one that is no resource; then, through `partWordReads`, of the
keys read with `~`, one no property declares or one that is no category,
and a category a form lists, as `reads category property "<key>", which
form "<form>" lists: no sheet holds it`; then, through
`declared.wordReads`, a number read against its property's `per`
(SPEC-024) and a `lookup(...)` that does not fit its chart (SPEC-034);
then a sum whose place or property does not fit, a category and a number
that states `per` among them (SPEC-024).

**Derived properties that read each other.** After `checkPartRefs`,
`loadManifest` runs `checkDerived`, which reads, for each derived property,
the derived keys its parts name with `@`. A group is the derived properties
that each read every other of them, directly or through others, a property
that reads itself being a group of one; the refusal's text calls a group a
cycle, and the requirement rows and the tests a ring. `checkDerived` walks
the derived keys in byte order and refuses the first that its own reads
lead back to, on the field `properties`, as `property "<key>": is in a
cycle of derived properties reading each other: ` and the keys of its group
in byte order, each quoted, between brackets and separated by a space
(VTT-1171). The key named first is its group's lowest, and of several
groups the one holding the lowest key is refused. A key the group reads
that reads nothing back, and one that reads the group from outside it, is
not named. The refusal names no position, so its text is the same whatever
order the manifest declares the properties in (VTT-1172). A part's other
faults are refused before a group, and a group before a resource's
`default_max_expr` that reads a derived property (SPEC-024), which
`rules.Load` checks after the manifest has loaded.

**The kept order.** With no group, `checkDerived` answers the derived keys
in the order they are computed in, which `rules.Load` keeps as
`Ruleset.DerivedOrder`: each derived key once, after every derived key its
parts read, the next always the earliest-declared key whose derived reads
are all placed, and nil for a ruleset that declares no derived property
(VTT-1211).

**The value, for one holder.** `Ruleset.Derived(st, actorID)` answers nil when
`st` holds no such actor, and otherwise one `DerivedValue` for each derived
property, in the order the properties are declared, whatever reads what
(`TestDerivedAnswersInDeclaredOrderWhateverReadsWhat`); for a ruleset declaring
none it answers nil. `holdingOf` takes the actor's sheet as `st` holds it: its
attributes, each resource's current value, each resource's maximum when that is
above zero, its references, its categories and its numbers per value of a
category; a use hands it the references as its earlier steps have left them
(VTT-1502); a resource held with a maximum that is not above zero has no
maximum. `Ruleset.derive` computes the properties in `DerivedOrder`, each
through `reader.value`, which evaluates the property's parts in the order
declared, with no roller. A value that computes holds its `Key`, its `Parts`,
each a `PartValue` of the part's `Name` and the `Value` it evaluated to, in the
parts' order, and its `Total`, their sum (VTT-1179), so a part below zero
lowers it. A part reads through `reader.resolve`:
- `#key` is the holder's current value of the resource, and `^key` its
  maximum;
- `@key` is the total of the derived value under that key when the ruleset
  declares one, computed earlier in `DerivedOrder`, and otherwise the
  holder's attribute; a number the sheet itself holds under a derived key
  is not read;
- `@key[<word>]` is the number the holder's `per_value` holds under `key`
  for that word, and `@key[~category]` the one it holds for the value its
  `categories` hold under `category` (`reader.perValue`, `reader.word`);
- `lookup(...)` is the number of that name in the answer of its chart
  (`lookedUp`, SPEC-034), a key given by an expression read through
  `reader.resolve`, as a part is, one given by `~category` being the value
  the holder's `categories` hold, and one given by a word that word;
- `sum(place, key)` adds, over the holder's references, the value under `key`
  of the catalogue entry each reference in `place` names, after what the entry
  extends (SPEC-027). Each reference is counted once, so two references to one
  entry add its value twice (VTT-1175); an entry holding no value under the key
  adds nothing, and so does a reference naming an entry the catalogue does not
  hold; a reference's state is not read, nor its tally: a part adds what an
  entry holds, once per reference, however much of the item is left. With no
  reference in the place the sum is zero, and the value is not absent for it
  (VTT-1176).

**A value its holder cannot compute is absent.** `reader.value` stops at
the first part that cannot be evaluated, and answers a `DerivedValue` whose
`Absent` is true, holding its `Key`, no `Parts` and a `Total` of zero that
no reader reads as a total:
- `Missing` names the key the holder lacks: a number or a resource the
  sheet does not hold, a category the sheet does not hold, in brackets or
  as a key of a `lookup(...)`, a number per value the sheet does not hold
  for the word it is read with, by the number's key (VTT-1417,
  `TestQACHADerivedValueIsAbsentWhenTheSheetLacksTheWordsNumber`,
  `TestQACHADerivedPartReadsAChartAndIsAbsentWithItsReason`), or a
  resource whose maximum a part reads and the
  sheet does not have (VTT-1181), with `NoMaximum` true when the sheet
  holds that resource with no maximum and false when it does not hold it
  (`TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey`).
  Of several keys the holder lacks, the one named is the first read: parts
  in their order, and within a part the left of an operator before its
  right and a function's arguments in order.
- A part that reads an absent derived value makes its own value absent
  with that value's `Missing` and `NoMaximum`, never with the key of the
  value it read (VTT-1182).
- `Fault` holds any other failure of the evaluation, a division by zero,
  in the part or in a number of a chart's answer, among them: `part
  "<part>" of "<key>": ` and the evaluator's words, naming
  the part and the property the failure arose in. Such a value names no
  missing key, and a value that reads it is absent with the same `Fault`,
  unchanged (VTT-1212, VTT-1214).

`DerivedValue.Why` words an absence for a refusal: `the sheet's resource
"<key>" has no maximum` when `NoMaximum` is true, `the sheet holds no
"<key>"` for any other missing key, and the `Fault` otherwise. `Parse`
reads a division by a literal zero, so a part holding one loads, and its
value is absent for every holder.

**Integers.** `DerivedValue.Total` and `PartValue.Value` are Go `int`s.
Neither the evaluator's `+`, `-` and `*`, nor `reader.sum`'s addition of
the entries' values, nor `reader.value`'s sum of the parts checks for
overflow.

**Computed when read, held on no sheet.** `Ruleset.Derived` builds a `reader`
for each call, changes nothing of the state it is handed
(`TestDerivedWritesNothingToTheState`) and keeps nothing on the `Ruleset`. `git
grep -nE '\.Derived\(|\.derive\(' -- '*.go' ':!*_test.go'` finds every reader:
`handleDerived`, the read route (SPEC-012), `resolveState.sheetOf`, by which a
use and a threshold read one at each point of a use (SPEC-028), the conformance
run's `derivedIn` (SPEC-028), and `Ruleset.Derived`'s own call. Two events
carry a derived value, an `AbilityUsed` and a `UseAsked`: where a roll, a
reading of its dice, or a figure or condition of a question read one, its
`Operand` holds the total and each part as they were when read (SPEC-028). The
folds keep a `UseAsked` while its question is open (SPEC-035), and nothing
computes a value from the derived value it recorded. A use that reads one
leaves no derived property's key on any actor's `attributes` (VTT-1188), and a
sheet holding a derived property's key enters no campaign served with that
ruleset (SPEC-025). The browser client holds a read's answer beside its layout
and never in the folded state (SPEC-022).

**The schema.** `ruleset.schema.json` lists `derived` among a property's
types and describes `parts` and the `name` and the `expression` each part
holds (VTT-1204); every type it lists loads
(`TestEveryPropertyTypeTheSchemaListsLoads`).

**The shipped rulesets.** `rulesets/dnd45e-minimal` declares `ac`, "Armor
Class", derived, of the parts "Base", `@base_ac`, and "Armor", `sum(worn,
armor_bonus)`, which abilities of it hand to the `defense` parameter of the
procedure `weapon-attack` (SPEC-032); it declares no `number` property that
copies a resource's maximum
(`TestTheShippedRulesetDeclaresNoCopyOfAMaximum`).
`rulesets/tavern-brawl`
declares no derived property.

## Consequences

- A derived value moves only when what its parts read moves: a number or a
  resource of the holder's sheet, a reference added to, removed from or
  moved between places, or the ruleset's entries and charts at its next
  load. Nothing sets one, and no command changes a sheet's number, its
  category or its number per value in play (SPEC-025).
- A reader is told an absent value from a zero one: `Absent` is true for
  the first and false for a total of zero, and no reader named above uses
  the `Total` of an absent value.
- A sheet need not hold what a part reads: the value is then absent for
  that holder alone, a use that reads it is refused (SPEC-028), the route
  answers why (SPEC-012), and the panel draws no row for it (SPEC-022).
- A derived property has one list of parts for every holder. The format
  gives it no parameter and no expression per key, nothing outside the
  property contributes a part to it, and a catalogue entry holds no
  derived value of its own (SPEC-027), all of which
  `docs/adr/012-the-rules-contract.md` describes; the strict decode refuses
  a field for any of them.
- A resource's maximum is a number of the sheet and is not computed: a
  `default_max_expr` reads no derived property and no maximum (SPEC-024).
- A part reads no condition, so no part holds only while a condition does.
- Why a value is absent is not in the table's words: `DerivedValue.Why`
  names the missing number or resource by its key, never by its display
  name, and a `Fault` carries the evaluator's words with their `rules:
  expr:` prefix. Both reach a participant, through `/api/derived`
  (SPEC-012) and through the refusal of a use (SPEC-028).
- For a derived property whose key `DerivedOrder` lacks, `Ruleset.Derived`
  answers a `DerivedValue` with no key, no parts and a total of zero, which
  `Absent` reports as not absent; `rules.Load` gives every derived key its
  place in the order (VTT-1211).

## Requirements

VTT-1166, VTT-1167, VTT-1168, VTT-1169, VTT-1170, VTT-1171, VTT-1172, VTT-1175,
VTT-1176, VTT-1179, VTT-1180, VTT-1181, VTT-1182, VTT-1188, VTT-1198, VTT-1204,
VTT-1208, VTT-1211, VTT-1212, VTT-1214, VTT-1411, VTT-1417, VTT-1502.
