# A ruleset declares values computed from a sheet, and the sheet shows their parts

## The problem

**Every value on a sheet is typed in.** A ruleset's property is a `number` or
a `resource` (`PropertyNumber` and `PropertyResource` in
`internal/rules/format.go`), and `loadProperty` (`internal/rules/load.go`)
refuses any other type. A number's value is whatever the sheet holds under its
key in `vtt.v1.Actor.attributes` (SPEC-025). Nothing computes one value from
others, so a total that the rules define as a sum is a number somebody worked
out by hand and wrote down.

**The shipped ruleset shows what that costs.** In
`rulesets/dnd45e-minimal/ruleset.json`, `ac` is a number each statblock sets,
and `armor_bonus`, which the `armor` form lists, says in its own description
that "nothing adds it yet": a creature that puts on a suit of armor keeps the
Armor Class it had. `max_hp` is a number whose description calls it "a copy of
the hit points' maximum, which no expression can read", kept so that the
`bloodied` threshold has something to read, and
`rulesets/dnd45e-minimal/guide.md` carries a section, "The max_hp duplication
rule", telling the agent to change both by hand.

**The expression language cannot read what a total needs.** An expression
reads a number with `@key` and a resource's current value with `#key`
(`Parse` and `Eval` in `internal/rules/expr.go`, SPEC-024). No form reads a
resource's maximum, and none reads the entries a sheet refers to in a place;
`@item.key` reads only the one item an ability is used with (`EvalScoped`).
Expressions are evaluated only when an ability resolves (`Resolve` in
`internal/rules/resolve.go`) and in the conformance run (`buildFixtureState`
and `unevaluableOutcome` in `internal/rules/conformance/conformance.go`), and
`checkExprRefs` (`internal/rules/load.go`)
and the parameter check in `internal/rules/compile.go` accept a `@` reference
only to a property of type `number`.

**A sheet shows a number and nothing about where it came from.** The player's
panel draws each section's `values` through `sheetFor` and `shownValue`
(`client/src/player.ts`), which read the actor's `attributes` and `resources`
and leave out a key the actor does not hold. `/api/ruleset` (`handleRuleset`
in `internal/gateway/metadata.go`) serves a property's key, type, name and
description, and `get_ruleset` (`getRulesetDescription` in
`internal/mcp/ruleset_tool.go`) gives the agent the same.

**What the owner's table needs.** The owner's own character sheet for the
system this ruleset is growing toward, read on 2026-11-30, is a form on which
nearly every figure is a sum of named parts printed beside it: a defense is
ten and a quarter of the level, the better of two ability modifiers, a class
bonus, a feat bonus, an enhancement bonus and a miscellaneous bonus; a skill
is an ability modifier and a quarter of the level, a training bonus, an armor
penalty and a miscellaneous bonus; the load carried is the weight of what is
in each container. Only the ability scores, the level and the miscellaneous
bonuses are set by hand. The same sheet shows the hand-kept totals drifting:
a container's stated use and its own total disagree, and the load carried is
not the sum of the containers.

**What MapTool does.** A MapTool token property may carry a default value
that is an expression (`TokenProperty.defaultValue`), evaluated every time
the property is read (`Token.getEvaluatedProperty`, with
`MapToolVariableResolver.getVariable` resolving the names inside it). A value
typed on the token replaces the expression. Nothing detects a cycle: the
evaluation gives up at a fixed depth and shows the expression's text. Nothing
orders dependencies, and nothing reports which part of a total came from
where. The owner's own rule framework for MapTool
(`~/dev/RPTool/rule-framework`) declares no computed property: totals are
typed on the token, modifiers are worked out per ability use, and armor and
weight are never read. This ticket borrows one thing, that a computed value
is worked out when it is read and is never stored. It does not borrow the
silent fallback on a fault, since a ruleset's faults are refused when it
loads, and it does not borrow a typed value replacing the expression, since a
sheet could then no longer say how a figure was reached.

**What this ticket leaves out.** ADR-012 gives a `derived` property
parameters, one expression per key, contributions from elsewhere, and a
catalogue entry derived values of its own. None of those is here; they are the
ADR's second step. Also out: a bonus that holds only while a condition does;
a command that changes a sheet's number in play; a container that is both an
item and a place; a number that is not an integer; free text on a sheet; a
resource's maximum being itself computed; and showing an ability's attack
total before it is used.

## Done looks like

1. **A ruleset declares a derived property.** `rules.Load` accepts a property
   of type `derived` that carries a list of parts, each with a name and an
   expression, and `Ruleset.Property` answers it with its parts in the order
   written. A test that does not exist yet loads such a ruleset; on today's
   tree the strict decode refuses the `parts` field as unknown, and
   `loadProperty` refuses the type on a property written without it.
2. **Load refuses a malformed one**, naming the file, the field and the key:
   a derived property with no part; a part with an empty name; two parts of
   one property sharing a name; a part whose expression does not parse, rolls
   dice, or carries a scoped reference; a part reading a key no property
   declares; a number or a resource carrying parts; a derived property
   carrying `default_max_expr` or `thresholds`; a form listing a derived
   property.
3. **Load refuses a cycle.** A ruleset in which derived properties read each
   other in a ring, or one reads itself, is refused with every key of the
   ring named, in one order on every load.
4. **A part reads a resource's maximum.** A part can read the maximum of a
   resource the holder carries, and a threshold's `when` can too. A test
   evaluates one against a sheet whose resource has a current value different
   from its maximum and gets the maximum.
5. **A part sums over a place.** A part can read, for a place and a number
   property a form lists, the sum of that value over the catalogue entries the
   holder's references name in that place. A reference counts once; an entry
   that carries no value under the property adds nothing; a place holding no
   reference sums to zero. Load refuses a part naming a place the ruleset does
   not declare, a property that no form the place holds lists, or a place that holds
   abilities.
6. **The value is the sum of its parts, for one holder.** A function of
   `internal/rules` that does not exist yet answers, for a ruleset, a state
   and an actor, a derived property's total and each part's name and value,
   reading the actor's numbers, resources, references and its other derived
   values. A test checks a property whose parts read each of those.
7. **A value that cannot be computed is absent.** When a part reads a number
   or a resource the holder does not carry, the same function answers that the
   value is absent and names the key that is missing; it does not answer zero.
8. **An ability reads a derived value as it reads a number.** An ability whose
   expression reads `@caster.k` or `@target.k`, or that binds an atom's number
   parameter to `k`, compiles when `k` is derived and resolves against the
   computed value of the caster or the target. A threshold's `when` reads a
   derived value of the resource's holder. A test uses an ability against a
   target whose derived defense depends on a referenced entry, moves the
   reference out of the place, and sees the roll's outcome change. On today's
   tree the ability does not compile.
9. **An ability reading an absent value fails as it does for an unheld
   number today.** Today `Resolve` refuses an unheld number read by a
   resolution's roll or vs before anything is rolled, naming the actor, the
   key and the ability (its `checkAttrScopedRefs` guard), and the gateway
   answers that text as the command's refusal (`handleUseAbility`). An
   unheld number read by an outcome's expression or a threshold's `when` is
   refused where it is evaluated, in the evaluator's words, which name the
   key and not the actor (`EvalScoped` and `Eval`). An absent derived value
   is refused at the same points, and its refusal names the key that is
   missing; in a roll or a vs it names the actor too.
10. **A sheet cannot hold a derived value.** `Ruleset.SheetKeyFault` answers a
    fault for a derived key under `attributes` or `resources`, and so
    `add_actor` with a ruleset served, `adventure.Load` and
    `vtt serve --ruleset` each refuse such a sheet in plain words naming the
    key. After any sequence of commands no actor's `attributes` holds a derived
    key.
11. **A section shows a derived value with its parts.** A sheet section's
    `values` may name a derived property. The player's panel shows its name
    and total, and each part's name and value, in the parts' order; it shows a
    resource and a number as it does today. When the value is absent the panel
    leaves the row out, as it does for a number the character does not hold.
    When a reference moves into or out of a place a part sums over, the total
    on an open panel changes without a reload.
12. **The agent can read it.** Through the tools the agent has, it can learn a
    derived property's parts as the ruleset wrote them, and a character's
    total with each part's value. `getRulesetDescription` and `add_actor`'s
    description say that a derived value is computed and is never set on a
    sheet.
13. **The shipped ruleset uses it.** In `rulesets/dnd45e-minimal`, Armor Class
    is derived from a base number the statblock sets and the `armor_bonus` of
    what is worn; `max_hp` is gone and `bloodied` reads the hit points'
    maximum; the guide's section on the duplication is gone; the ruleset's
    conformance run and every adventure and fixture that used the old keys
    pass. `rulesets/tavern-brawl` still loads and passes its run unchanged.
14. **`task check` is green**, and the ruleset schema
    (`internal/rules/schema/ruleset.schema.json`) accepts what `rules.Load`
    accepts for a derived property and refuses what it refuses, as
    `schema_test.go` holds for the other types.

## Rules this puts on the system

- A property is a number, a resource or a derived value, and only a derived
  value carries parts.
- A derived value is the sum of its parts, each a named expression read
  against one holder.
- A part rolls no dice and names no second actor.
- A part may read the holder's numbers, its resources' current values and
  maximums, its other derived values, and the sum of a form's number property
  over the entries it refers to in one place.
- Derived values that read each other in a ring are refused when the ruleset
  loads.
- A derived value is computed when it is read and is stored nowhere: no sheet
  holds one and no event sets one on a sheet.
- A derived value the holder cannot compute is absent, never zero.
- Wherever an expression or an atom's parameter reads a number of an actor, it
  reads a derived value the same way, except in a resource's default
  maximum, which reads none.
- A sheet that shows a derived value shows its parts by name.

## What it touches

In the order they must change.

The ruleset format and its checks:

- `internal/rules/format.go`
- `internal/rules/load.go`
- `internal/rules/schema/ruleset.schema.json`
- `internal/rules/expr.go`
- `internal/rules/compile.go`
- `internal/rules/sheet.go`
- a new file in `internal/rules` for the computation

Evaluation:

- `internal/rules/resolve.go`
- `internal/rules/conformance/conformance.go`

What a table reads:

- `internal/gateway/metadata.go`
- `internal/gateway/server.go`
- `internal/mcp/ruleset_tool.go`
- `internal/mcp/read_tools.go`
- `cmd/vtt/state_dump.go`
- `cmd/vtt/tools.json`
- `internal/engine/state.go`
- `internal/harness/fold_test.go`
- `tools/toolgen/main.go`
- `client/src/metadata.ts`
- `client/src/player.ts`
- `client/src/view/player.ts`
- `client/src/app.ts`
- `client/src/fold.ts`
- `client/src/session.ts`
- `client/src/style.css`
- the embedded bundle under `cmd/vtt/webdist`

Content:

- `rulesets/dnd45e-minimal/ruleset.json`
- `rulesets/dnd45e-minimal/guide.md`
- the abilities, goldens and adventure fixtures that name `ac` or `max_hp`

Records:

- `docs/requirements.md`

This crosses the rules package, the gateway, the agent's tools, the client and
the shipped content. It is kept as one ticket because none of it can be
observed at a table without the others; the plan orders its tasks along the
groups above, the first two landing before anything a table reads.

## Specifications this moves

docs/specifications/024-a-ruleset-declares-its-properties.md
docs/specifications/025-a-sheets-values-fit-its-ruleset.md
docs/specifications/012-the-read-surface.md
docs/specifications/022-a-client-holds-one-log.md
docs/specifications/028-a-sheet-refers-to-the-catalogue.md
New: how a derived value is declared, what its parts may read, when it is computed and how a sheet shows it

## What could not be established

- **Where the total is computed for a reader.** The resolver computes inside
  the server. Whether the player's panel and the agent receive totals the
  server worked out, or receive the parts and work them out from the state
  they hold, is the plan's decision; items 11 and 12 hold either way. It bears
  on SPEC-016: a seat that does not see an actor's references could not
  compute a total that sums over them, and a seat sent a total learns
  something about what the actor wears.
- **How the two new forms are written** in the expression language, a
  resource's maximum and a sum over a place. The plan chooses the spelling.
- **Whether `format_version` moves.** `formatVersionWant`
  (`internal/rules/load.go`) describes what version "3" declares; the project
  keeps no compatibility with earlier logs or rulesets.
- **Whether a reference's state changes what a sum counts.** A place may
  declare states (`Place` in `internal/rules/format.go`); this ticket sums
  every reference in the place whatever its state.
- **Some figures on the owner's sheet** could not be reconstructed from the
  sheet alone: the healing surge value, the armor-or-ability figure in Armor
  Class, a constant in each lore row, and the load limits. They bear on a
  later ruleset, not on this ticket.
