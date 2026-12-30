# SPEC-029: A ruleset declares derived values, each computed from its parts when it is read

## Status

Accepted. Implemented by `internal/rules/format.go` (`PropertyDerived`,
`Part`, `Property.Parts`, `Ruleset.DerivedOrder`), `internal/rules/load.go`
(`propertyJSON.Parts`, `partJSON`, `loadProperty`, `loadParts`,
`checkPartRefs`, `checkDerived`, `reached`, `loadManifest`),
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
`internal/rules/shipped_no_copied_maximum_test.go` and
`internal/rules/conformance/conformance_test.go`'s
`TestConformanceOverRulesetsGlob`.

## Principles served

Principles 3, 13, 23, 24, 25, 27 and 35 of `docs/blueprint.md`:

- **3.** No sheet and no folded state holds a derived value: each read
  computes it from the
  sheet the fold holds and the served ruleset's parts and catalogue, so it
  is explained by the entries that made that sheet together with the
  ruleset, which the log names by id and version at a use (SPEC-026); an
  `AbilityUsed` records the one a roll read, as testimony (below).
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
- under `properties[<i>].parts`, `parts` on a `number` or a `resource`
  property, an empty list among them, as `is a number; only a derived
  property carries this field`, or `is a resource; ...` (VTT-1167);
- under `properties[<i>].default_max_expr` or `properties[<i>].thresholds`,
  either field on a derived property, as `is derived; only a resource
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
does any property that is not a `number` (SPEC-027); a `values` section of
a declared `sheet` may name one (SPEC-024).

**What a part reads.** A part is a single-actor position, read against the
one actor that holds the property, its holder. With a bare reference it
reads `@key`, a `number` property no form lists or another derived
property of the same holder (VTT-1180); `#key`, a resource's current value;
and `^key`, a resource's maximum; and it reads `sum(place, key)`, which
only a part holds. It rolls no dice and names no second actor and no item
(above). Once the forms and the places have loaded, `loadManifest` runs
`checkPartRefs` over every part, property by property and part by part,
under the field `properties[<i>].parts[<j>].expression`: it refuses a key
no property declares or one read with the sigil of another type, and a sum
whose place or property does not fit, as SPEC-024 states for every
position, and, for a `number` a form lists, `reads number property
"<key>", which form "<form>" lists: no sheet holds it`, the form being the
first in declared order that lists it (VTT-1170).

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

**The value, for one holder.** `Ruleset.Derived(st, actorID)` answers nil
when `st` holds no such actor, and otherwise one `DerivedValue` for each
derived property, in the order the properties are declared, whatever reads
what (`TestDerivedAnswersInDeclaredOrderWhateverReadsWhat`); for a ruleset
declaring none it answers nil. `holdingOf`
takes the actor's sheet as `st` holds it: its attributes, each resource's
current value, each resource's maximum when that is above zero, and its
references; a resource held with a maximum that is not above zero has no
maximum.
`Ruleset.derive` computes the properties in `DerivedOrder`, each through
`reader.value`, which evaluates the property's parts in the order declared,
with no roller. A value that computes holds its `Key`, its `Parts`, each a
`PartValue` of the part's `Name` and the `Value` it evaluated to, in the
parts' order, and its `Total`, their sum (VTT-1179), so a part below zero
lowers it.
A part reads through `reader.resolve`:
- `#key` is the holder's current value of the resource, and `^key` its
  maximum;
- `@key` is the total of the derived value under that key when the ruleset
  declares one, computed earlier in `DerivedOrder`, and otherwise the
  holder's attribute; a number the sheet itself holds under a derived key
  is not read;
- `sum(place, key)` adds, over the holder's references, the value under
  `key` of the catalogue entry each reference in `place` names, after what
  the entry extends (SPEC-027). Each reference is counted once, so two
  references to one entry add its value twice (VTT-1175); an entry holding
  no value under the key adds nothing, and so does a reference naming an
  entry the catalogue does not hold; a reference's state is not read. With
  no reference in the place the sum is zero, and the value is not absent
  for it (VTT-1176).

**A value its holder cannot compute is absent.** `reader.value` stops at
the first part that cannot be evaluated, and answers a `DerivedValue` whose
`Absent` is true, holding its `Key`, no `Parts` and a `Total` of zero that
no reader reads as a total:
- `Missing` names the key the holder lacks: a number or a resource the
  sheet does not hold, or a resource whose maximum a part reads and the
  sheet does not have (VTT-1181), with `NoMaximum` true when the sheet
  holds that resource with no maximum and false when it does not hold it
  (`TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey`).
  Of several keys the holder lacks, the one named is the first read: parts
  in their order, and within a part the left of an operator before its
  right and a function's arguments in order.
- A part that reads an absent derived value makes its own value absent
  with that value's `Missing` and `NoMaximum`, never with the key of the
  value it read (VTT-1182).
- `Fault` holds any other failure of the evaluation, a division by zero
  among them: `part "<part>" of "<key>": ` and the evaluator's words, naming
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

**Computed when read, held in no state.** `Ruleset.Derived` builds a `reader`
for each call, changes nothing of the state it is handed
(`TestDerivedWritesNothingToTheState`) and keeps nothing on the `Ruleset`.
`git grep -nE '\.Derived\(|\.derive\(' -- '*.go' ':!*_test.go'` finds every
reader: `handleDerived`, the read route (SPEC-012), `resolveState.sheetOf`, by
which a use and a threshold read one at each point of a use (SPEC-028), the
conformance run's `derivedIn` (SPEC-028), and `Ruleset.Derived`'s own call.
One event carries a derived value: an `AbilityUsed` whose roll, or a reading
of whose dice, read one holds, in that `Operand`, the total and each part as
they were when read (SPEC-028), and no fold reads them back. A use that reads
one leaves no derived property's key on any actor's `attributes` (VTT-1188),
and a sheet holding a derived property's key enters no campaign served with
that ruleset (SPEC-025). The browser client holds a read's answer beside its
layout and never in the folded state (SPEC-022).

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
  moved between places, or the ruleset's entries at its next load. Nothing
  sets one, and no command changes a sheet's number in play (SPEC-025).
- A reader is told an absent value from a zero one: `Absent` is true for
  the first and false for a total of zero, and no reader named above uses
  the `Total` of an absent value.
- A sheet need not hold what a part reads: the value is then absent for
  that holder alone, a use that reads it is refused (SPEC-028), the route
  answers why (SPEC-012), and the panel draws no row for it (SPEC-022).
- A derived property has one list of parts for every holder. The format
  gives it no parameter and no expression per key, nothing outside the
  property contributes a part to it, and a catalogue entry holds integers
  alone and no derived value of its own (SPEC-027), all of which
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

VTT-1166, VTT-1167, VTT-1168, VTT-1169, VTT-1170, VTT-1171, VTT-1172,
VTT-1175, VTT-1176, VTT-1179, VTT-1180, VTT-1181, VTT-1182, VTT-1188,
VTT-1198, VTT-1204, VTT-1208, VTT-1211, VTT-1212, VTT-1214.
