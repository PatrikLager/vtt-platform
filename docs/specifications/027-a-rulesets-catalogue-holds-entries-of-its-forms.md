# SPEC-027: A ruleset's catalogue holds entries of the forms it declares

## Status

Accepted. Implemented by `internal/rules/format.go` (`Form`, `Entry`,
`Ruleset.Forms`, `Ruleset.Catalogue`), `internal/rules/load.go`
(`manifestJSON.Forms`, `formJSON`, `loadManifest`, `loadForms`,
`checkManifestBounds`, `Load`, `loadConditions`, `entryJSON`,
`loadCatalogue`, `entryValues`, `entryInt`, `entryPerValue`,
`perValueObject`, `perValueBands`, `valueBand`, `resolveExtends`, `inherit`,
`cycleErr`, `checkOneNamespace`) and the schemas
`internal/rules/schema/ruleset.schema.json` and `entry.schema.json`; served
by `handleRuleset` (SPEC-012) and typed for the browser client by
`client/src/metadata.ts` (`FormDef`, `CatalogueEntry`);
`rulesets/dnd45e-minimal` declares forms in its `ruleset.json` and entries
under its `catalogue/`. Pinned by `internal/rules/forms_test.go`,
`internal/rules/qa_forms_test.go`, `internal/rules/catalogue_test.go`,
`internal/rules/qa_catalogue_test.go`, `internal/rules/qa_extends_test.go`,
`internal/rules/category_test.go`,
`internal/rules/qa_charts_category_test.go`,
`internal/rules/schema_test.go`'s `TestSchemaPropertiesCoverFixtureFields`
over the top level of `internal/rules/testdata/valid/ruleset.json` and its
`catalogue/plain-crate.json`, and
`TestSchemaRequiredFieldsMatchLoaderEnforcement` over its form and its
entries,
`internal/rules/conformance/conformance_test.go`'s
`TestConformanceOverRulesetsGlob` and
`TestEveryShippedCatalogueEntryCarriesADescriptionWithNoDigit`, and
`internal/rules/conformance/qa_shipped_catalogue_test.go`.

## Principles served

Principles 13, 23, 24, 25, 27 and 35 of `docs/blueprint.md`:

- **13.** Every form and every entry has a display name and a description,
  so whoever is shown one can be told it in the table's words.
- **23.** Forms and entries are the ruleset's: `internal/rules` knows a
  form only as a key listing `number` and `category` properties and an
  entry only as integers, and values of the categories its ruleset
  declares, under those keys, so `melee_weapon`, `ranged_weapon` and `armor`
  are `rulesets/dnd45e-minimal`'s words, and no non-test Go under
  `internal/` or `cmd/` holds any of them (`git grep -n -i -E
  'weapon|armou?r' -- internal cmd ':!*_test.go'` prints nothing).
- **24.** An entry holds integers and a category's values under keys its
  form lists and nothing a
  ruleset runs, and `extends` is resolved when the ruleset loads, a cycle
  refused, so no chain of entries makes the loader loop.
- **25.** A form or an entry that names what its ruleset does not declare,
  a value out of its bounds, a word that is no value of its category, a
  number per value that leaves a value of its category without a number,
  an `extends` that names nothing or closes a cycle, and an id two of an
  entry, an ability, a condition and a chart declare, are
  refused when the ruleset loads, with the file and the field named.
- **27.** An entry is declared once, in the ruleset, and one that extends
  another names it, its values resolved at each load, so a correction to an
  entry reaches every entry that extends it, every sheet that refers to it
  by its id, and every use of an ability made through such a reference
  (SPEC-028).
- **35.** Every form and every entry is served as data, with its
  description, to every role (SPEC-012).

## How it works

**A form.** `ruleset.json` may hold `forms`, each a `key`, a `name`, a
`description` and, optionally, `properties`, the keys of the properties an
entry of the form carries, and `tally`, a `name` and a `description` for a
number that each item of the form keeps for itself on the sheet that holds it,
such as what a thing that runs out has left (SPEC-028). `loadManifest` reads
them through `loadForms` once every property has loaded, and `rules.Load` keeps
them as `Ruleset.Forms`, each a `rules.Form` as written, in declared order, and
nil when `forms` is absent, `null` or `[]` (VTT-1527); a form whose
`properties` is absent or `null` lists none. Naming `ruleset.json` and the
field as `forms[<i>].<field>`, `loadForms` refuses, form by form: a `key`,
`name` or `description` that is empty, absent and `null` read as empty, in that
order; a key an earlier form declares (VTT-994); then, key by key, as
`forms[<i>].properties[<j>]`, a key no property declares, one the form lists
already, and one whose property is neither a `number` nor a `category`, as
`names <type> property "<key>"; a form lists number and category properties
only` (VTT-1407); and a `tally` whose `name` or `description` is absent or
empty, as `forms[<i>].tally.name` or `forms[<i>].tally.description` (VTT-1513).
`Form.Tally` keeps it, nil for a form that keeps none. No expression reads a
tally by its name, and an entry holds none. A `number` a form lists may state
`per` (SPEC-024). Before any property is read, and after the property keys'
bound, `checkManifestBounds` refuses a form key longer than `maxIDBytes`
(VTT-994, SPEC-018). `loadForms` and `checkManifestBounds` check nothing else
of a key: its characters are free, and it may equal a property's key or an
entry's id. The strict decode refuses a field a form does not define (VTT-1018,
SPEC-024).

**An entry.** Each `*.json` directly under a ruleset's `catalogue/` is one
entry. `loadCatalogue` reads them through `jsonFilesIn`, in byte order of
their paths, so a subdirectory or a file of another extension is no entry,
and decodes each with `decodeStrict`: `id`, `name`, `description` and
`form`, its form's key, and, optionally, `extends`, another entry's id, and
`values`, an object from a property key to what the entry holds for that
property (below). `rules.Load` keeps
them as `Ruleset.Catalogue`, a map from id to `*rules.Entry`, empty and
never nil for a ruleset with no `catalogue/` (VTT-997). Naming the entry's
file and the field, file by file, it refuses: a field the entry format does
not define, a case variant of a defined one being read as it, as for a
manifest (SPEC-024); an `id`, `name`, `description` or `form` that is
empty, absent and `null` read as empty, in that order; an `id` longer than
`maxIDBytes`; an `id` an earlier file declares, as `duplicate entry id
"<id>", declared by <path>`; a `form` no form declares (VTT-998); then,
through `entryValues`, the values in byte order of their keys, under
`values.<key>`: a key the entry's form does not list, a value written
`null`, and a value that is not what its property takes (below)
(VTT-1408). `"values": null` holds none. `loadCatalogue` checks nothing else
of an id, and `checkOneNamespace` only that no ability, condition or chart
holds it (below).

**A value by its property.** `entryValues` reads each value as the
property under its key is declared (SPEC-024), and keeps it in one of
three maps of `rules.Entry`, each keyed by the property's key.
- A `number` that states no `per` takes an integer within `int32`, the
  type of `Actor.attributes`' values, kept in `Entry.Values`; `entryInt`
  refuses any other, `1.0`, `1e2` and a quoted number among them, as `must
  be an integer from <lowest> to <highest>, got <the value>`.
- A `category` takes the key of one of its values, kept in
  `Entry.Categories`: a value that is no string is refused as `must be one
  of the values of category property "<key>", got <the value>`, and a word
  the category does not list as `"<word>" is no value of category property
  "<key>"`.
- A `number` that states `per` takes one number for each value of that
  category, kept in `Entry.PerValue` as a map from each value's key to its
  number, and is written in one of two ways; `entryPerValue` refuses a
  value that is neither an object nor a list as `must hold one number for
  each value of category "<category>", or bands of them, got <the value>`.
  An object, through `perValueObject`, holds a number under each value's
  key: a word written twice is refused under `values.<key>.<word>` (`is
  written twice: a value holds one number`), then, the words in byte
  order, a word that is no value of the category and a number `entryInt`
  refuses, then, the category's values in their order, the first the
  object gives no number (`holds no number for value "<value>" of category
  "<category>"`). A list, through `perValueBands`, holds bands over an
  ordered category, each an object of `value`, its number, and `up_to`,
  the last value it reaches: each band gives its number to every value
  after those the band before it reached, up to and including its `up_to`,
  and the last band, which writes no `up_to`, to every value left, none
  when the band before it reached the category's last value. It refuses a
  list for a category that is not ordered (`writes bands, and category
  "<category>" is not ordered`) and a list of no band, then, band by band
  under `values.<key>[<i>]`: through `valueBand`, a band that is no
  object, a field written twice, a field that is neither `up_to` nor
  `value`, and an `up_to` that is no string, `null` among them; an `up_to`
  on the last band and its absence on any other; a `value` that is absent
  or that `entryInt` refuses; then an `up_to` that is no value of the
  category, and one that is not after the value the band before reached.

**What an entry holds.** An entry need not hold a value for every property
its form lists, and holds no key for one that neither it nor an entry along
its `extends` sets (VTT-1000); `Entry.Values` is empty, never nil, for an
entry that holds no plain number, and `Entry.Categories` and
`Entry.PerValue` are nil for one that holds none of theirs. An entry that
names another in `extends` holds every
value that entry holds, after its own `extends`, that it does not set
itself, so along a chain the nearest value is the one held (VTT-1002);
`inherit` gives each of the three maps so, key by key, and a key whole:
an entry that sets a number per value holds its own number for every
value and none of the extended entry's for that key (VTT-1408).
`"extends": null` is no `extends`. `resolveExtends` reads each chain from
the values its entries set themselves, so what an entry holds does not
depend on the order of the files or their names, and `Entry` keeps no
`extends`. Once every file has loaded, `resolveExtends` refuses, in byte
order of the ids of the entries that extend, on the extending entry's file
and the field `extends`: one written empty, one naming an id the catalogue
does not hold, and one naming an entry of another form. Then it walks each
chain, in the same order, with a visited set, and `cycleErr` refuses the
first cycle a walk meets, on the file of the lowest id in it, as `is in a
cycle of entries extending each other: ` and every id in the cycle in byte
order, naming no entry that reaches the cycle from outside it (VTT-1003).

**One id namespace.** Once the catalogue has loaded, `checkOneNamespace`
refuses an id two of an entry, an ability, a condition and a chart
(SPEC-034) declare: the
first such id in byte order, on the field `id` of the second file that
declares it in byte order of their paths, naming the first, as `"<id>" is
declared by <the first file's path> too; an entry, an ability, a condition
and a chart never share an id`
(VTT-1001, VTT-1432). It runs whether or not the ruleset has a catalogue,
so an ability, a condition and a chart share no id among them either. Form
keys, property keys and the keys of a category's values are not in it.

**Case.** Ids, form keys and property keys are compared byte for byte, each as
a map's key: an entry's `form`, its `extends` and its value keys name a form,
an entry and a listed property only in their exact case, `a` and `A` are two
entries, and `crate` and `Crate` two forms.

**The order of the refusals.** `rules.Load` stops at the first. The forms'
come within the manifest's, before any condition, procedure or ability is
read: a form key's bound in `checkManifestBounds`, the rest in `loadForms`
after the properties' (SPEC-024) and the charts' (SPEC-034). The catalogue
is read last in `Load`, after
`checkSheet`, so a ruleset without one meets every other refusal in its
order; within the catalogue, each file's refusals come in the order of the
files, then the links' of `extends`, then a cycle's, then the namespace's.

**An entry's words.** An entry's `description` is its explanation in the
ruleset's words, as a property's and a condition's are, and is served with
it to every role (SPEC-012). It is not the text ADR-012 §18 says a
catalogue entry offers the DM and never sends a player by itself: the
format gives an entry no field for that text.

**The schemas.** `ruleset.schema.json` describes `forms` and every field of
a form, and `entry.schema.json` every field of an entry, each with its
required fields, and the descriptions of a form's key and an entry's id
state their bound (VTT-1008, SPEC-018). Each types an optional field by
what it holds, so neither admits the `null` the loader reads as absent for
`forms`, a form's `properties`, `extends` and `values`. `entry.schema.json`
types a value as one of an integer, a string, an object of integers and a
list of bands, and does not hold one to its property's type or a word to
its category's values, which the loader does.

**The shipped rulesets.** `rulesets/dnd45e-minimal` declares the forms
`melee_weapon`, `ranged_weapon` and `armor`, each over `number` properties it
declares for them, a melee weapon's listing its `reach` and a ranged
weapon's its `range`, and a catalogue of its weapons and armor, no entry
extending another (`git grep -n extends -- rulesets/` prints nothing);
`rulesets/tavern-brawl` declares no form and has no `catalogue/`. No
shipped entry holds a category's value or a number per value:
`rulesets/dnd45e-minimal` declares no `category` property and no `per`
(`git grep -n -E '"(category|per)"' --
rulesets/dnd45e-minimal/ruleset.json` prints nothing). The places
`rulesets/dnd45e-minimal` declares for its weapons and armor, the references
the actors of `adventures/goblin-ambush` hold to its entries, and the
abilities that read the weapon they are made with, are SPEC-028's.
`TestConformanceOverRulesetsGlob` loads every ruleset under `rulesets/`. A
shipped entry's description holds no digit, in the sense SPEC-024 states for
an ability's (VTT-1007): `checkShippedDescriptions`, which
`TestEveryShippedCatalogueEntryCarriesADescriptionWithNoDigit` runs over the
files under `rulesets/*/catalogue/`, refuses the ASCII digits, and
`TestQASCShippedEntryDescriptionsHoldNoDigit`, in the loaded descriptions, any
rune `unicode.IsDigit` reports. Each fails when it finds nothing to read.

## Consequences

- An ability that names an item reads the values of the entry its use's
  reference names, after what the entry extends (SPEC-028), so an entry's
  values decide the outcomes of the uses made through it, and an ability that
  names no item reads an entry only through a derived value, a part of which
  sums a value over the entries a sheet's references name in a place
  (SPEC-029). `rulesets/dnd45e-minimal`'s attacks read their attack bonus,
  their reach and, where they change a resource, their damage dice from the
  weapon they are made with, so those numbers stand in its entries alone
  (VTT-1519): `git grep -n -E '"prof": [0-9]|1d[0-9]+ *\+' --
  rulesets/dnd45e-minimal/abilities` prints only Rally's recovery, and `git
  grep -n -E '"range": [0-9]' -- rulesets/dnd45e-minimal/abilities` only the
  reach of Rally and of Draw Weapon, which name no item. Outside
  `internal/rules/load.go`, `handleRuleset` reads `Ruleset.Forms` and
  `Ruleset.Catalogue`, `formKeyFault`, `itemScopeOf`, `Ruleset.form` (for a
  form's tally) and the suite's `fixtureReference` read `Ruleset.Forms`, and
  `ReferenceFault`, `ItemFault`, `Resolve`, `reader.sum`, for a derived value's
  sum, the steps that offer, add or change an item (SPEC-032, SPEC-035) and the
  conformance suite's smoke pass read `Ruleset.Catalogue` (`git grep -n -E
  '\.(Catalogue|Forms)([^A-Za-z]|$)' -- '*.go' ':!*_test.go'`, which also
  prints each read of a place's `Forms` and of an `item` input's).
- A ruleset whose ability names an item ships an entry of the item's form,
  and every entry of that form holds each key the ability reads, after what
  it extends; an entry corrected to drop one refuses the ruleset at its
  next load (SPEC-028).
- A property a form lists is a key no sheet holds: a sheet holding one
  under `attributes`, `categories` or `per_value` is refused where it
  enters (SPEC-025). A derived
  property's part does not read it with `@` or `~`, and reads a number of
  it that states no `per` as a sum over a place that holds its form
  (SPEC-024, SPEC-029).
- The format gives a form no visibility, so every participant is served
  every form and every entry (SPEC-012); ADR-012 gives a visibility per
  property or per form.
- An entry carries integers, values of categories and numbers per value
  of a category alone, so what is none of them is written as several, a
  damage of dice among them: dnd45e-minimal's
  `damage_dice` and `damage_die`. A value of another type needs a change to
  `loadForms`, `entryValues`, `rules.Entry`, both schemas, the route's
  `entryJSON`, `getRulesetDescription` and `client/src/metadata.ts`'s
  `CatalogueEntry`.
- An ability, a condition or a chart a ruleset adds takes an id no entry
  holds, and an entry an id none of them holds.
- `extends` is resolved when the ruleset loads and not kept, so no reader
  can tell a value an entry sets from one it inherits, and a correction to
  an entry reaches the entries that extend it at the ruleset's next load.
- A directory the loader does not read, a misspelled `catalogue/` among
  them, loads as no catalogue, and nothing refuses it.
- The loader is the authority, as each schema's description says: a
  document a schema refuses may load, a `null` above or a case variant of a
  field's name, and one it admits may be refused, a value written `1.0` or
  `1e2`, which a JSON Schema `integer` admits, among them.
- The browser client types both lists and reads the catalogue alone: it
  names an entry a sheet refers to by it on the panel's sheet, in the
  Events panel and in the DM console, which offers its entries for an
  addition, the panel titles one by its entry's description, and an offer
  of an ability used through a reference reads its entry's form, its name
  and, for a reach taken from the item, its value (SPEC-022); nothing in
  `client/src` reads the ruleset's list of forms (`git grep -n -w forms
  -- client/src` prints only the `forms` of `RulesetMeta` and of `PlaceDef`
  and a comment of `client/src/view/dm.ts` on the console's forms).

## Requirements

VTT-994, VTT-997, VTT-998, VTT-1000, VTT-1001, VTT-1002, VTT-1003, VTT-1007,
VTT-1008, VTT-1407, VTT-1408, VTT-1432, VTT-1513, VTT-1519, VTT-1527.
