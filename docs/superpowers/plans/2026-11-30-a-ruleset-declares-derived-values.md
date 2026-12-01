# Plan: a ruleset declares values computed from a sheet, and the sheet shows their parts

- **Ticket:** `docs/superpowers/specs/2026-11-30-a-ruleset-declares-derived-values-design.md`
  (blueprint principles 1, 3, 6, 11, 13, 16, 23 to 27, 34 and 35; ADR-012
  §2, §3, §5 and "Build order", step 1 item 6, "Derived properties").
- **Verdict:** passes, with gaps (below).
  - Verified 2026-11-30 with the dev-cycle `verify-ticket` skill against
    `06e5eca`, on the branch `derived-properties` in the worktree
    `vtt-platform-visibility`, with the ticket untracked. The verifier did
    not write the ticket.
  - The verifier also wrote this plan, as the skill directs.
  - **The verifier corrected the ticket in four places**, on the
    dispatching brief's instruction that small factual faults be corrected
    and listed. The skill itself says a verifier does not edit what it
    checks; the four corrections are listed under "Corrections made to the
    ticket" so that the writer and the owner can take them back.
  - Not run: `task check`, `task e2e`, Stryker, gremlins, `task
    build:client`, Docker and `requirement-id`.
  - Probe P1 ran as one test file handed to `go test` through `-overlay`
    from the session's scratchpad, so no file entered the tree.
  - `git status` afterwards showed the ticket and this plan and nothing
    else.
- **To be committed as:** `docs/superpowers/plans/2026-11-30-a-ruleset-declares-derived-values.md`.
- **Base:** `06e5eca`. **Branch:** `derived-properties`.
- **Owner's rulings taken in:**
  - 2026-11-30, "no homonyms in the system": one word names one thing
    across format, wire, code and specifications. OD-3 settles two words
    the ticket first chose.
  - 2026-11-28: no users, no backward compatibility, no test of an old
    log or an old ruleset.
  - 2026-11-08: the DM owns the fit; no automatic default the DM did not
    write. An absent value is absent, never a zero the engine invented.
  - 2026-11-06: sight decides; no visibility per property.
  - 2026-11-02: refusals in plain words, naming a name where one exists.
  - 2026-10-24, "Inget hp": a character log holds a creature without its
    sheet.
  - 2026-10-21: what is almost certainly theoretical gets no code, no test
    and no debt.
  - 2026-09-23: one source per fact; point at the source, never copy it.
  - Standing: no counts or measured figures in prose meant to last; a code
    comment is a warning or a pointer (rule 10); the client's full mutation
    run happens only when the owner asks; push and merge happen on his
    word.
- **Signed off:** by the owner, 2026-11-30, with the answers under "The
  owner's answers".
- **Ids:** the `R` labels below are this plan's own. The rows that survived
  the `requirements` sort, and the ids allocated to them, are under "The
  sort".

## The verdict, check by check

1. **Every path resolves. By command.**
   - A loop of `test -e` over every path the ticket names finds each one:
     the files of the format, `resolve.go`, `conformance.go`, the
     gateway and MCP files, `tools/toolgen/main.go`, the client
     files, the shipped ruleset's manifest and guide, `docs/requirements.md`
     and the specifications first named.
   - One `grep` per symbol finds each where the ticket says:
     `PropertyNumber`, `PropertyResource`, `Ruleset.Property` and `Place` in
     `format.go`; `loadProperty`, `checkExprRefs`, `formatVersionWant` in
     `load.go`; `Parse`, `Eval`, `EvalScoped` in `expr.go`; `Resolve` in
     `resolve.go`; `Ruleset.SheetKeyFault` in `sheet.go`; `sheetFor` and
     `shownValue` in `client/src/player.ts`; `handleRuleset` in
     `internal/gateway/metadata.go`; `getRulesetDescription` in
     `internal/mcp/ruleset_tool.go`; `buildFixtureState` in
     `internal/rules/conformance/conformance.go`.
   - In `~/dev/RPTool/maptool`, `TokenProperty` holds the field
     `defaultValue`, `Token` holds `getEvaluatedProperty`, and
     `MapToolVariableResolver` holds `getVariable`, each in the file of
     its name.
   - The two quoted descriptions are in the shipped `ruleset.json`, and
     the guide's heading "The max_hp duplication rule" is in `guide.md`.
2. **"Done" is an observation. By command for items 1, 4, 5 and 10, by
   reading for the rest.** The ticket names no test by name. P1 shows why
   a test of each probed item fails today.
   - **Item 1:** a property written `"type": "derived"` with `parts` is
     refused as `json: unknown field "parts"`, and one written without
     `parts` as `unknown type "derived" (want "number" or "resource")`.
     The ticket named only the second; corrected (C2).
   - **Item 2:** by reading. Every ruleset it lists is refused today, and
     for a reason that names neither the field nor the key the item
     requires, so an assertion on the refusal's words is red.
   - **Item 3:** by reading; no derived property loads, so no ring can.
   - **Items 4 and 5:** `Parse` refuses `^pool_a` as `unexpected character
     "^"`, `#pool_a.max` as `unknown scope "pool_a"`, and `sum(...)` as
     `unknown function "sum"`. Whichever spelling is chosen is red today.
   - **Items 6 and 7:** by command, `git grep -n -i 'derived' --
     internal/rules` finds the word only in a comment of `compile.go`, a
     test and a schema description, none of them a function of that
     kind.
   - **Items 8 and 9:** by reading; an ability that reads a derived key
     cannot compile while no derived key loads.
   - **Item 10:** P1 built a `Ruleset` in memory holding a property of a
     third type. `SheetKeyFault` refuses it already, as `gives derived
     property "ac" a number's value` under `attributes` and `gives derived
     property "ac" a resource's value` under `resources`. So the refusal
     needs no new code, and its words tell a DM to give the value another
     way, which is false. D10 gives it words of its own.
   - **Item 11:** by command, `git grep -n '"number"\|"resource"' --
     client/src` shows `Property.type` and `shownValue` hold those two
     types only.
   - **Item 12:** by reading `getRulesetDescription` and `add_actor`'s
     `attributes` doc in `tools/toolgen/main.go`; neither says a value is
     computed.
   - **Item 13:** by command; the searches are under "The shipped
     ruleset's change".
   - **Item 14:** its first half is the gate and is not red today. Its
     second half is red by reading: the schema's `type` enum holds
     `number` and `resource`.
3. **Each rule is breakable. A reading.** Every rule the ticket states has
   an observation under "Candidate requirements", in the column "Red
   under".
4. **The scope matches the claim. By command, then a reading.**
   - `git grep -nE 'checkPropertyRef\(|checkExprRefs\(' -- internal/rules
     ':!*_test.go'` finds the sites SPEC-024 lists and no other.
   - `git grep -nE 'Sheet(Key|Spend)Fault\(' -- '*.go' ':!*_test.go'`
     finds `adventure.Load`'s, `sheetFault`'s, `sheetsFit`'s and
     `buildFixtureState`'s calls.
   - A search for `Eval(` and `EvalScoped(` outside tests and `expr.go`
     finds `Resolve`'s two wrappers, `evalThresholds`, and the conformance
     run's `buildFixtureState` and `unevaluableOutcome`. The ticket said
     expressions are evaluated only when an ability resolves; corrected
     (C1).
   - A search for the two type constants and the two type strings finds
     every site a third type must be read at: `loadProperty`, `loadForms`,
     `checkSection`, `validParamKinds` and `bindAtom`,
     `compileTwoActorExpr`, `keyFault`, `evalThresholds`, `handleRuleset`,
     `buildFixtureState`, and in the client `Property`, `shownValue`,
     `heldValues` and `sheetFor`'s default page.
   - The ticket's file list is short by what D1 adds, which the ticket
     left open: `internal/gateway/server.go` (the route), a new tool file
     and `GoRegisteredToolNames` in `internal/mcp`, and
     `client/src/app.ts`. Gap G3.
5. **No recorded decision is contradicted silently. A reading.**
   - SPEC-024 says a property is a `number` or a `resource` and that no
     expression reads a resource's maximum. The ticket overturns both and
     names SPEC-024.
   - SPEC-025's `keyFault` wording stays for a number under `resources`
     and a resource under `attributes`.
   - SPEC-016 is not moved: D1 sends no frame and reads no log.
   - ADR-012 §2 gives `derived` parameters, keyed expressions and
     contributions. The ticket leaves them to step 2 and says so.
   - Blueprint 24 stands: a new type is a change to the engine.
6. **The records the work moves are named. By command, then a reading.**
   The section is present and its paths resolve. The reading found two
   records the work moves that it did not name: SPEC-028, which records
   what `Resolve` refuses and how it evaluates a threshold, and SPEC-022,
   which records the panel `sheetFor` draws. Added (C4).

## Corrections made to the ticket

- **C1.** "The expression language" paragraph: expressions are also
  evaluated in the conformance run (`buildFixtureState`,
  `unevaluableOutcome`).
- **C2.** Item 1: today the strict decode refuses `parts` as an unknown
  field, and `loadProperty` refuses the type on a property written
  without it.
- **C3.** Item 9 said an unheld number is refused "naming the actor and
  the key". That holds for a `@` reference in a resolution's roll or vs
  (`Resolve`'s `checkAttrScopedRefs` guard), and the gateway answers the
  text unchanged (`handleUseAbility`). In an outcome's expression or a
  threshold's `when` the refusal is the evaluator's and names the key and
  not the actor. The item now says both and holds a derived value to the
  same two shapes.
- **C4.** "Specifications this moves" gained SPEC-022 and SPEC-028.

## Edits after sign-off

Made 2026-11-30 by the session that dispatched the verifier, and read by
the reading review of 2026-11-30, a `code-reviewer` agent handed these
three files, in two passes.

- The ticket and this plan say `parts` where they said `terms` (OD-3).
- The ticket's "What it touches" gained what D1 and OD-3 add:
  `internal/gateway/server.go`, `internal/mcp/read_tools.go`,
  `cmd/vtt/state_dump.go`, `cmd/vtt/tools.json`, `client/src/app.ts`,
  `client/src/fold.ts`, `client/src/session.ts`, `client/src/style.css`,
  `internal/engine/state.go`, `internal/harness/fold_test.go`, the
  embedded bundle and a new file for the computation.
- The ticket's item 2, item 5 and item 8 were reworded to say what D3 and
  D5 say; its item 10 and sixth rule no longer say that no event carries a
  derived value (see R25 under "The sort"); its eighth rule names the
  default maximum's exception (D5).
- Two decisions of this plan changed after sign-off, and were reported to
  the owner: D4 refuses a ring on the field `properties`, naming no
  position, since a position would make the refusal depend on the file's
  order; and D5 gained the default maximum's exception, which answers a
  question the ticket had left open.
- D1's answer for an absent value changed in Task 8: where it said one
  field, `missing`, held the key or the fault, the route answers `why`
  with either `missing` and `noMaximum` or `fault`, and writes no `total`
  and no `parts` key, so that an absent value cannot be read as a zero.
- D10 changed in Task 6, on its review's finding. It first answered a
  derived key where `keyFault`'s type check answers, which put it ahead of
  a form-listed key and among the undeclared ones, against VTT-677,
  VTT-1010, VTT-1062, VTT-1063 and VTT-1065. It is now answered last.
  VTT-1187, which said only that a derived key is answered, is withdrawn
  for VTT-1215, which states when.
- D11 gained an order in Task 7, on the same review: the fixture's derived
  values are checked after every ability has passed, so that the run still
  names the first ability that fails (VTT-1066). VTT-1189, which promised
  the derived failure whatever else failed, is withdrawn for VTT-1216.
- D7 gained a clause after Task 6 and Task 7's QA: a fault names the part
  and the property it arose in, `part "<part>" of "<key>": <words>`, and
  what reads the value carries that text unchanged (VTT-1214). Task 5's
  pinned refusal texts for a fault moved with it.
- Task 5 refuses a missing maximum in `Resolve` before the evaluator
  runs, naming the actor and saying whether it holds the resource at all,
  where its section said "as an unheld resource is"; the evaluator's own
  words are reached only by a direct caller.
- Task 4 left to Task 5 what its section first claimed of R9: a maximum
  read in a threshold's `when` and in a two-actor position, which need
  `Resolve`'s contexts.
- D4 changed again in Task 3, on its review's finding. It first refused the
  first ring a depth-first walk closed, in declared order. Properties that
  read each other in more than one ring then met a refusal whose text
  moved with the file's order and left members unnamed, against VTT-1171
  and VTT-1172. It now refuses the whole group, chosen by its lowest key.
- Rows this work makes false are withdrawn, each with a successor, in the
  task that changes the code: VTT-611 in Task 1, since `derived` becomes
  a type; VTT-841 and VTT-1124 in Task 9, since the panel then draws a
  value no sheet holds.

## The gaps this plan inherits

- **G1. Two words collide with words the system already uses.** `terms`,
  the ticket's first word for a derived value's parts, is also the
  grammar's `term` (SPEC-024's `term := factor ...`,
  `parseTerm`), and `derived` is also what `get_state`'s description and
  `vtt state dump` call the fold's result ("derived state"). The ruling of
  2026-11-30 makes each a design question. Answered under OD-3.
- **G2. A resource with no maximum.** `vtt.v1.Resource.max` is a number
  whose zero means no maximum (`applyDelta`'s cap). The ticket does not
  say what reading that maximum answers. D6, OD-5.
- **G3. The file list** lacked what D1 adds (check 4). Added after
  sign-off; see "Edits after sign-off".
- **G4. A part that cannot be evaluated for a reason other than a missing
  key,** a division by zero, is not in the ticket. D7, OD-8.
- **G5. The owner's rule framework.** The ticket says it declares no
  computed property, works modifiers out per ability use and never reads
  armor or weight. Established only that `mts_properties.json` declares
  no property at all; the rest was not read.
- **G6. The ticket's figures on the owner's sheet** were not checked;
  they bear on a later ruleset.
- **G7. `unheldRead` in the conformance run** dereferences the fault it
  looks up for a key the fixture does not hold. By reading, a derived key
  an ability reads is not in that map, so the shipped ruleset's run would
  panic once Armor Class is derived unless Task 7 lands first. Not run.

## What the probes showed

- **P1.** One test file, overlaid on `internal/rules`, at `06e5eca`:
  - the load refusals quoted under item 1. The probe ran before OD-3 and
    wrote the field as `terms`, so the refusal it printed named that word;
    the quote carries the field's name as it now is;
  - the parse refusals quoted under items 4 and 5;
  - `SheetKeyFault`'s answers quoted under item 10;
  - `EvalScoped` on `0 - @target.grit` with nothing held: `rules: expr:
    unknown attribute "grit" for target`.
  - `TestResolveMissingAttackAttribute` and
    `TestResolveMissingDefenseStat` pass beside it, and pin `missing
    attribute "<key>"` and `missing defense "<key>"`.
- **P2. What a seat that is not the DM holds of another actor.** Read in
  `shownAs`, `unseenAs` and `shownWith` in `internal/perceive/projection.go`
  and SPEC-016's "What a log may hold of an actor"; not run.
  - Its own character: whole, and current.
  - A party member its eyes have seen: whole, with attributes, resources
    and references, brought up to date only while seen and corrected at
    the next sight.
  - A party member its eyes never saw: id, name, kind and controllers.
  - Any other actor: id, module, kind and controllers, never a name, an
    attribute, a resource or a reference.
- **P3. The agent's tools cannot compute.** `.go-arch-lint.yml` lets
  `mcp` depend on `harness`, `engine`, `contract` and itself, and
  `mcp.Config`'s doc says the package never imports `internal/rules`. By
  command (`grep` of the `deps` row).
- **P4. A read route knows a token, not a viewpoint.** `authed` answers a
  participant; the character a seat follows is the connection's (`seat`).
  By reading.
- **P5. The panel draws one sheet.** `renderPlayerPanel` draws the sheet
  of the actor a player watches or a DM has selected, and a spectator is
  handed no panel (`app.ts`). By reading.
- **P6. The client already re-reads a route when its inputs move.**
  `rereadIfStale` reads `/api/ruleset` again when `watchKey` changes, and
  `readRuleset` lets only the newest answer set what the panel shows. By
  reading.

## Constraints that bind every task

- **CLAUDE.md rules:**
  - **2.** No gate moves. A test whose assertion changes does so because a
    decision here changed the rule, and the task names that decision.
  - **3.** The contract does not change: `git diff 06e5eca -- contract/vtt`
    prints nothing at every task. No event and no command gains a field
    for a derived value.
  - **4.** One fold. A computed value is never written to `engine.State`
    or to the client's `State`, and no event sets one on a sheet. `engine.Apply`
    is not touched.
  - **5.** No game word goes into Go under `internal/` or `cmd/`, tests
    included. Every new test uses the invented keys under "For Phase 4a".
  - **8 and 10.** Cite names, never line numbers. A new comment is a
    warning or a pointer.
  - **9.** See "Rule 9" below.
- **Principles:** 1 and 33 (one read for the window and the agent), 3 and
  11 (no second derivation), 6, 13 (refusals in the table's words), 16
  (what a seat is sent), 24 and 25 (closed forms, checked at load), 26,
  34 and 35.
- **The order of refusals.** Every refusal a ruleset or a sheet meets
  today keeps its message and its place, except the two messages D5
  changes and names.
- **The mechanical gates,** as the plan
  `docs/superpowers/plans/2026-11-25-a-sheet-refers-to-the-catalogue.md`
  lists them under its constraints: mutation `PACKAGES`; `cmd/vtt/webdist`
  rebuilt with each client change; `env -u CLAUDECODE` for `bun test`;
  `tools/ts_mutation_inputs_test.py` before a commit that adds a client
  test; `tools/check-new-prose` and `python3 tools/check-comments.py`
  before each commit; stage and commit in separate calls; a new test
  after a closing brace.
- **Goldens are derived by hand** (ADR-009, and the warning in
  `cmd/vtt/scenario_goldens_test.go`): no update flag is added.
- **No new gate** (apparatus work is paused, 2026-08-27).

## Rule 9: how MapTool does this

Read in `~/dev/RPTool/maptool` on 2026-11-30.

- **What it has.** A token property may carry a default value that is an
  expression (`TokenProperty.defaultValue`). `Token.getEvaluatedProperty`
  reads the value typed on the token and, when there is none, the default,
  and evaluates it on every read; `MapToolVariableResolver.getVariable`
  resolves the names inside it and falls back to the same default. A value
  typed on the token replaces the expression.
- **What it lacks.** Nothing detects a cycle: the line parser stops at a
  fixed recursion depth, `Token.evaluateProperty` catches the failure and
  answers the expression's own text. Nothing orders dependencies, and
  nothing reports which part of a total came from where.
- **The owner's rule framework** (`~/dev/RPTool/rule-framework`) declares
  no property in `mts_properties.json`. That totals are typed on the token
  there is the ticket's reading (G5).
- **Borrowed:** a computed value is worked out when it is read and is
  stored nowhere.
- **Not borrowed:**
  - the silent fallback on a fault: a ruleset's faults are refused when it
    loads (D3, D4), and a value a holder cannot compute is absent with the
    missing key named (D7);
  - a typed value replacing the expression: a sheet could then not say how
    a figure was reached, so a sheet holding a derived key is refused
    (D10);
  - evaluation where the token is displayed: MapTool evaluates in every
    client, each holding the whole campaign. This platform's seats hold
    different things, which is half of D1.

## Decisions

1. **D1. The server computes a reader's totals, and one read route serves
   the window and the agent.**
   - **The shape.**
     - `GET /api/ruleset` answers, on each derived property, its `parts`
       as the ruleset wrote them: each part's `name` and `expression`, in
       order. Every role reads them, as it reads every property.
     - `GET /api/derived?actor=<id>` answers, for one actor, every derived
       property the ruleset declares, in declared order: its `key`, and
       either its `total` and its `parts`, each a `name` and a `value`, or,
       with no `total` and no `parts` key at all, `why`, the reason in
       words, with `missing`, the key the sheet lacks, and `noMaximum`
       when the sheet holds that resource with no maximum, or with
       `fault`, the part that could not be evaluated (D7). It computes
       from `campaign.State()` at each request through `Ruleset.Derived`
       (D8) and keeps nothing.
     - The DM and the agent may ask about any actor. Anyone else may ask
       about an actor they control (`controls`), which is `abilitiesReadBy`'s
       rule (VTT-1105). An actor the caller may not ask about is answered
       exactly as an actor that does not exist (principle 20). OD-2.
     - The MCP tool `get_derived_values` takes `actorId` and returns the
       route's answer verbatim through `readMetadata`, as `get_ruleset`
       does.
     - The panel reads the route for the one actor it draws, again
       whenever that actor's attributes, resources or references change in
       the fold, keyed and guarded as `rereadIfStale` and `readRuleset`
       are (P6). The answer is held beside `layout` in `app.ts`, never in
       `State`. A read that fails, or answers for an older key, shows no
       derived row.
   - **Forced by:**
     - P3. The agent cannot compute: `internal/mcp` may not import
       `internal/rules`, and an agent adding parts by itself would state a
       wrong total with full confidence (principle 34). So a server read
       exists whichever way the panel goes.
     - Principles 1 and 33. With the read built, a window that used it
       shows the number the agent is told, from one evaluator.
     - Rule 4. The total is computed at the read and written nowhere.
   - **SPEC-016, weighed.** P2 and P5 together: the panel draws only the
     reader's own character or, for the DM, an actor of the world. An
     actor's world sheet is what its own log holds of it, so the route
     tells a player nothing a switch to that character would not. A
     creature's total is never answered to a player, so "Inget hp" holds
     for Armor Class too. The one thing a player gains is the totals of a
     character they control and do not currently follow, which
     `/api/ruleset` already does for abilities; P4 is why the route cannot
     be narrowed to the followed character without a new mechanism.
   - **On an open panel when a reference moves.** The frame folds, the
     watched sheet's key changes, the route is read again and the panel
     repaints with the answer. Between the frame and the answer the row
     shows nothing rather than the old total.
   - **What the other way would have cost.** The client and the agent
     computing from served expressions:
     - a second evaluator in TypeScript, with either a second parser or
       the parsed tree served as JSON;
     - a shared corpus of expressions and expected values to hold the two
       equal, which proves them equal only where it looks, and JavaScript
       numbers that differ from Go's integers on a large product;
     - more client code under the client's mutation run;
     - and still the server read, because of P3.
     What it would have bought: a total that changes in the same paint as
     the frame, and a seat that computes exactly from what SPEC-016 sent
     it, a seen companion included. No panel draws a companion's sheet
     today (P5). A later one that does would need the route to answer
     from the reader's own log, and that is the cost this decision defers.
2. **D2. The two new forms are `^key` and `sum(place, key)`.**
   - **The grammar matched** (SPEC-024, `parseRef`, `funcArity`):

         ref     := ('@'|'#') (scope '.')? IDENT
         scope   := 'caster' | 'target' | 'item'
         func    := ('floor'|'max'|'min'|'half') '(' expr (',' expr)* ')'

     `@` reads a number and `#` a resource's current value; the sigil
     says what of a property is read, and the word before a `.` says
     whose.
   - **A resource's maximum is `^key`:** a third sigil in `ref`. It is
     bare in a single-actor position and `^caster.key` or `^target.key` in
     a two-actor one, with no new rule; `^item.key` is refused as
     `#item.key` is. It is legal wherever `#` is, except a resource's
     `default_max_expr`, where load refuses it: a default maximum cannot
     read a maximum.
   - **A sum over a place is `sum(place, key)`:** ADR-012 §5's name for
     the aggregate, in the shape of a function call. Its two arguments are
     bare identifiers, a place's key and a property's key, because neither
     is a value of the holder: `@key` there would say "the holder's
     number", which is exactly what is not read. It is legal in a part
     only (D3), since everywhere else a derived value carries it.
   - **Forced by** item 4, item 5 and the grammar above.
     - `#key.max` would turn the `.` around (the word before it is a scope
       today, and `Parse` refuses any other), need a third segment in a
       two-actor position, and make `max` both a function and a piece of a
       reference, against the 2026-11-30 ruling.
     - A function over a reference, `cap(#key)`, would take an argument
       that is not an expression, so it is a new production either way and
       reads as a function of the current value.
     - `@place.key` would hide the sum, make every place key a scope word,
       and move `Parse`'s `unknown scope` refusal to the loader.
   - **What it costs.** `Parse`'s refusal of a bare identifier lists the
     function names; it gains `sum` (D5 names the tests). A place whose
     key is not an identifier cannot be named by a sum and is refused by
     `Parse`; no place key is tightened. `scopePositionPlaceholderRe` and
     `refDisplay` learn the third sigil.
   - **Preference:** the character `^`. OD-4.
3. **D3. A derived property and its parts.**
   - `"type": "derived"` (`PropertyDerived`) with `"parts"`, a list of
     `{"name", "expression"}`. `Property.Parts` keeps them in order, each a
     `Part` with its name, its parsed expression and its source text.
   - `loadProperty` refuses, naming the file, the field and the key: no
     part; a part with an empty name; a name another part of the property
     has; an expression that does not parse, holds dice, reads the item or
     carries any scope, in `loadResourceDef`'s order and words for a
     single-actor position; `default_max_expr` or `thresholds` on a
     derived property; `parts` on a number or a resource.
   - After every property is read, a part's references are checked: `@`
     names a number or a derived property, `#` and `^` a resource, in
     `checkPropertyRef`'s words; `@` naming a number a form lists is
     refused, since no sheet holds it (SPEC-025) and the part would be
     absent for every holder; a `sum` names a declared place that holds
     entries and a property a form that place holds lists. OD-6 is the
     last clause, which is stricter than the ticket's "a property no form
     lists".
   - `loadForms` already refuses a form listing a property that is not a
     number, in words that name the type; a test holds it for `derived`.
   - **Forced by** items 1, 2 and 5 and principle 25.
4. **D4. Derived values that read each other.**
   - A part reads another derived value as `@key`, as it reads a number.
   - **The cycle, at load.** What is refused is a whole group of derived
     properties that read each other, directly or through others, a
     property reading itself being a group of one. `checkDerived` tries
     the derived keys in byte order and refuses the first that reaches
     itself along reads; its group is every key it reaches that also
     reaches it. So the group refused is the one holding the lowest key,
     and neither the file's order nor the order of parts decides anything.
     It refuses on the field `properties`, which names no position in the
     file, as `property "<key>": is in a cycle of derived properties
     reading each other: [<keys>]`, `<key>` the group's lowest and the
     keys sorted in byte order, which is how `cycleErr` names a cycle of
     `extends` (VTT-1003). A property that reads into a group and is not
     read back is no member, and neither is one the group reads that reads
     nothing back.
   - **The order, at load.** With no ring, `Load` keeps the derived keys
     in an order in which each comes after every derived key it reads,
     ties in declared order. `Ruleset.Derived` computes in that order, so
     a read of another derived value finds it computed or absent.
   - **Forced by** item 3. Trying the keys in byte order and naming the
     group sorted are what make the refusal the same on every load.
5. **D5. An expression that reads a number reads a derived value the same
   way.**
   - `checkPropertyRef` asked for a number accepts a derived key where it
     is called for a read: `bindAtom`'s `number` parameter,
     `compileTwoActorExpr`'s `@`, and `checkExprRefs`'s `@` in a
     threshold's `when` and in a part. A derived key
     named where a resource is wanted is refused in today's words.
   - `Resolve` gives each expression the actor's attributes together with
     its derived totals, computed from the values as they stand at that
     point of the use, a resource's running value included, so a
     threshold's `when` reads a derived value after every change.
   - A sheet that holds a derived key under `attributes`, which only a
     campaign served with no ruleset can, has it ignored: the computed
     value is read.
   - **A default maximum is the exception.** Load refuses a derived key
     in a resource's `default_max_expr`, as it refuses `^` there (D2). A
     default maximum then reads only what a sheet holds, the fixture's
     evaluation of it does not change, and no ring can pass through a
     maximum. This answers the question the ticket left open.
   - **The two changed messages.** `loadProperty`'s refusal of an unknown
     type names `derived` among the types it wants. `Parse`'s bare-identifier refusal names
     `floor/max/min/half/sum`. `git grep -n 'floor/max/min/half'` finds the
     old list in `expr.go` and SPEC-024 alone, and a search of the test
     files for the message's other words finds nothing, so no test moves;
     Task 2 adds one that pins the new list.
   - **Forced by** item 8 and the ticket's eighth rule.
6. **D6. A maximum that is not there.** `^key` of a resource the holder
   does not carry, or carries with no maximum, is a missing value naming
   the key, not zero. **Forced by** the ticket's seventh rule and the
   2026-11-08 ruling. OD-5.
7. **D7. Absent.**
   - A part that reads a number, a resource or a maximum the holder does
     not have makes its property absent, and the answer names that key. A
     property reading an absent one is absent with the same key, so the
     name is always something the DM can add to the sheet.
   - A part that cannot be evaluated for another reason, a division by
     zero, makes its property absent with, in place of a key, the part and
     the property the fault arose in and then the evaluator's words:
     `part "<part>" of "<key>": <words>`. What reads the value carries
     that text unchanged (G4, OD-8, VTT-1214).
   - A `sum` is never absent: no reference in the place is zero (item 5).
   - In `Resolve`, an absent derived value read by a roll or a vs is
     refused by the existing guard, naming the actor, the derived key, the
     missing key and the ability; read by an outcome or a threshold it is
     refused where it is evaluated, naming the derived key and the missing
     key. Today's messages for a plain number do not change.
   - **Forced by** items 7 and 9 as corrected.
8. **D8. The function.** `Ruleset.Derived(st, actorID)` answers every
   derived property for one actor in declared order, each a
   `DerivedValue`: its key, its total and its parts' names and values, or
   what is missing. `Resolve`, the route and the conformance run all
   compute through the one unexported evaluation it wraps. **Forced by**
   item 6 and one source per fact.
9. **D9. `format_version` stays `"3"`.**
   - Everything here adds to the format: every ruleset that loads today
     loads unchanged, and `formatVersionWant`'s sentence stays true.
   - A new version would protect a reader that does not exist. The
     project keeps no older loader and no older ruleset (2026-11-28), and
     forms, places and the catalogue each arrived under `"3"`.
   - Moving it would touch every fixture and test that writes the field,
     for no observation that changes.
   - **Forced by** the 2026-11-28 ruling. The shipped ruleset's own
     `version` does move (D12), because its rules change (principle 28).
10. **D10. A sheet cannot hold a derived key.** `SheetKeyFault` answers
    a derived key last: after the first key the ruleset does not declare
    or declares as the other of number and resource, and after the first
    key a form lists, each exactly as before, it answers the first derived
    key of `attributes`, then of `resources`, each in byte order, as
    `holds derived property "<key>", which is computed and never set on a
    sheet`, in the shape of `formKeyFault`'s words. The entries,
    `add_actor`, `adventure.Load` and `sheetsFit`, carry it unchanged. The
    rows that say which key a misfitting sheet is answered for (VTT-677,
    VTT-1010, VTT-1062 to VTT-1065) stay true as worded, since a derived
    key is a new refusal behind every one they state. **Forced by** item
    10, P1's finding that today's words mislead, and those rows.
11. **D11. The conformance run.** `buildFixtureState` still gives a
    fixture actor every number a sheet may hold and no derived key;
    `unheldRead` and `evalContextOf` read a derived key through
    `Ruleset.Derived`; once every ability has passed, a derived
    property absent on the fixture fails the run naming the property and
    what makes it absent. **Forced by** G7.
12. **D12. The shipped ruleset.** See "The shipped ruleset's change".
13. **D13. The panel's row.** A `values` section naming a derived property
    draws its name, its total and, beneath, each part's name and value in
    order; the description stays the row's title. An absent value draws no
    row. With no sheet declared, the default page draws derived
    properties after the held values, in declared order. **Forced by**
    item 11.

## The owner's answers

Given 2026-11-30. OD-1 to OD-3 were put to the owner as design questions;
the rest were decided as this plan recommends and reported to him with them.

- **OD-1. Where a reader's total is computed:** the server (D1).
- **OD-2. Who may read `/api/derived` about whom:** the DM and the agent any
  actor, anyone else an actor they control (`abilitiesReadBy`'s rule).
- **OD-3. Two words (G1).**
  - The parts of a derived value are `parts`, each a `Part`; the grammar
    keeps `term` for its own production. This plan and the ticket were
    written with `terms` and were reworded throughout.
  - The type keeps ADR-012's word, `derived`, and the tool is
    `get_derived_values`. The fold's result stops being called "derived
    state": Task 8 rewords `getStateDescription`
    (`internal/mcp/read_tools.go`), the two `Short` strings of
    `cmd/vtt/state_dump.go`, and the comments that use the phrase in
    `client/src/fold.ts`, `client/src/session.ts` and
    `internal/harness/fold_test.go`, as "folded state"; the package
    comment of `internal/engine/state.go`, which calls it "the derived
    game state"; and the field `derived` of `client/src/session.ts`,
    which holds the fold's result and is renamed. "Hand-derived", said
    of a golden worked out by hand, is a different word and stays.
- **OD-4. The spellings:** `^key` and `sum(place, key)` (D2).
- **OD-5. The maximum of a resource with no maximum** is a missing value
  (D6).
- **OD-6. A `sum` over a place none of whose forms lists the property** is
  refused at load (D3).
- **OD-7. The shipped keys and version:** `base_ac`, and
  `dnd45e-minimal`'s `version` moves (D12).
- **OD-8. A part that divides by zero** makes its value absent with the
  evaluator's words (D7).

## The shipped ruleset's change

- **In `rulesets/dnd45e-minimal/ruleset.json`:**
  - `ac` becomes derived, with two parts: a base that reads a new number,
    `base_ac`, and an armor part, `sum(worn, armor_bonus)`.
  - `base_ac` is a number each statblock sets. Each statblock's value is
    its old `ac` less the `armor_bonus` of what it wears, so every total,
    and so every golden's outcome, stands.
  - `max_hp` is removed. The `bloodied` threshold's `when` reads `^hp`
    where it read `@max_hp`.
  - `armor_bonus`'s description loses "nothing adds it yet", and `ac`'s
    says what it is the sum of.
  - `version` moves, since Armor Class is now decided differently
    (principle 28).
- **Abilities.** Those that bind `"defense": "ac"` (`crossbow-shot`,
  `goblin-scimitar`, `goblin-shortbow`, `hunters-flurry`,
  `longsword-strike`) are unchanged: the key stays, and D5 lets a number
  parameter name it. Their compiled goldens under `goldens/compiled/`
  should not move; a diff there is a finding.
- **Files that name `max_hp` or the `ac` key**, by `git grep -lw 'max_hp'`
  and `git grep -lE '"ac"|[@.]ac\b'` outside `docs`:
  - the actors of `adventures/goblin-ambush/actors/`, and
    `adventures/goblin-ambush/goldens/compiled-batch.json`;
  - under `rulesets/dnd45e-minimal/goldens/`: `bloodied-crossing`,
    `bloodied-removed`, `crossbow-shot-hit`, `dying-crossing`,
    `goblin-scimitar-hit`, `goblin-shortbow-hit`,
    `hunters-flurry-two-targets`, `hunters-flurry-usage-exhausted`,
    `longsword-strike-hit`, `longsword-strike-miss`,
    `out-of-range-rejection`, `rally-heals` and `staggering-blow-dazed`;
  - `scenarios/goblin-fight.json` and
    `scenarios/goldens/adventure-night/state.json` and `stream.json`;
  - `client/e2e/board-clicks.spec.ts`, `conditions.spec.ts` and
    `doors.spec.ts`, which write the two keys in their actors;
  - `internal/gateway/server_visibility_test.go` and
    `internal/rules/qa_ability_outcomes_test.go`, which set `ac` on an
    actor used with the shipped ruleset.
- **The guide** (`rulesets/dnd45e-minimal/guide.md`): the section "The
  max_hp duplication rule" goes; the paragraph before the reference
  statblocks that recalls it is rewritten to say Armor Class is computed
  and a statblock sets `base_ac`; the reference statblocks and the
  demo runbook's actors change with the adventure's;
  `shipped_guides_say_how_test.go` is read for what it pins.
- **Tests that load the shipped ruleset** and may pin a property, a
  version or a section, found with `git grep -l 'dnd45e-minimal' -- '*.go'
  '*.ts'`: each is run in Task 10, and one that changes names D12.
- **`rulesets/tavern-brawl`** is not edited, and its run passes unchanged.
- **Docs.** Earlier plans, tickets and reports that name `max_hp` are
  history and are not edited.

## Candidate requirements

Proposed, not allocated. One row per rule the ticket states, then the
rows the decisions add. Task 0 runs the `requirements` sort and allocates.

| R | From | Rule (in short) | Red under |
|---|---|---|---|
| R1 | rule 1, item 1 | `rules.Load` keeps a derived property's parts, each its name and expression, in the order written | a part lost or reordered |
| R2 | rule 1, item 2 | Only a derived property carries parts: `parts` on a number or a resource, and `default_max_expr` or `thresholds` on a derived property, are refused naming the file, the field and the key | loads |
| R3 | item 2 | A derived property with no part, a part with an empty name, and two parts of one property sharing a name are refused, naming the field and the key | loads |
| R4 | rule 3, item 2 | A part holding dice, a scope or an item reference is refused in the words of a single-actor position | loads |
| R5 | item 2 | A part reading a key no property declares, a resource as a number, or a number a form lists is refused | loads |
| R6 | item 2 | A form listing a derived property is refused, naming the type | loads |
| R7 | rule 5, item 3 | Derived properties reading each other in a ring, a ring of one included, are refused naming every key of the ring | loads, or a key of the ring unnamed |
| R8 | item 3 | The refusal of a ring is byte-identical over repeated loads and whatever order the file declares the ring's members in | two loads differ |
| R9 | rule 4, item 4 | `^key` reads a resource's maximum, bare in a single-actor position and scoped in a two-actor one; a threshold's `when` may hold it | the current value answered, or refused |
| R10 | D2 | `^item.key`, and `^` in `default_max_expr`, are refused at load | loads |
| R11 | rule 4, item 5 | `sum(place, key)` is the sum of that value over the entries the holder's references name in that place, each reference once | a reference counted twice or skipped |
| R12 | item 5 | An entry with no value under the key adds nothing, and a place holding no reference sums to zero | absent, or an error |
| R13 | item 5, D3 | A `sum` naming an undeclared place, a place that holds abilities, or a property no form the place holds lists is refused; a `sum` outside a part is refused | loads |
| R14 | rule 2, item 6 | A derived value is the sum of its parts, and `Ruleset.Derived` answers the total and each part's name and value for one holder | a total that is not the parts' sum |
| R15 | rule 4, item 6 | A part reads the holder's numbers, its resources' current values, and its other derived values | one of them not read |
| R16 | rule 7, item 7 | A value whose part reads a number, a resource or a maximum the holder lacks is absent and names that key; it is never zero | zero answered, or the key unnamed |
| R17 | D7 | A value reading an absent derived value is absent and names the same missing key | the derived key named in its place |
| R18 | rule 8, item 8 | An ability whose roll, vs or outcome reads `@caster.k` or `@target.k`, or binds a number parameter to `k`, compiles when `k` is derived | refused |
| R19 | rule 8, item 8 | `Resolve` reads the computed value, so moving a reference out of a place a part sums over changes the outcome of the same roll | the outcome unchanged |
| R20 | item 8 | A threshold's `when` reads a derived value of the resource's holder after the use's changes | the opening value read |
| R21 | item 9 | A use whose roll or vs reads an absent derived value is refused, appending nothing, naming the actor, the derived key and the missing key | resolves, or a name missing |
| R22 | item 9 | A use whose outcome or threshold reads one is refused naming the derived key and the missing key | resolves |
| R23 | rule 6, item 10 | `SheetKeyFault` refuses a derived key under `attributes` and under `resources`, in D10's words | nil, or today's words |
| R24 | rule 6, item 10 | `add_actor` with a ruleset served, `adventure.Load` and `vtt serve --ruleset` each refuse such a sheet, naming the key | accepted |
| R25 | rule 6 | No event of a use that reads a derived value carries the key, and the contract is unchanged | a field or an event added |
| R26 | D5 | A sheet holding a derived key under `attributes` has the computed value read | the sheet's value read |
| R27 | D11 | The conformance run reads a derived key through `Ruleset.Derived`, and fails a ruleset whose derived property is absent on the fixture, naming it | passes, or panics |
| R28 | item 12 | `/api/ruleset` answers a derived property's parts, name and expression in order, to every role | absent or reordered |
| R29 | item 12, D1 | `/api/derived` answers each derived property's total and part values, or what is missing, in declared order | a wrong total, or an absent value given a number |
| R30 | D1, OD-2 | It answers the DM and the agent about any actor and anyone else about an actor they control, and answers an actor the caller may not read as one that does not exist | a creature's total answered to a player, or the two answers differ |
| R31 | item 12 | `get_derived_values` returns the route's answer, and refuses an unknown argument | a second computation, or a silent default |
| R32 | item 12 | `get_ruleset`'s and `add_actor`'s descriptions say a derived value is computed and never set on a sheet | unsaid |
| R33 | rule 9, item 11 | The panel draws a derived property's name and total and each part's name and value, in the parts' order | a part missing or out of order |
| R34 | item 11 | A number and a resource are drawn as today, and an absent derived value draws no row | a row changed, or an empty row |
| R35 | item 11 | A reference moving into or out of a summed place changes the total on an open panel without a reload | the old total stands |
| R36 | D1 | A read that fails, or answers an older key, draws no derived row | a stale total drawn |
| R37 | item 13 | The shipped Armor Class is its base and the `armor_bonus` of what is worn, `max_hp` is gone and `bloodied` reads the hit points' maximum | a golden's outcome moves |
| R38 | item 14 | The ruleset schema accepts `derived` with `parts` and describes both, as `schema_test.go` holds for the other types | undescribed |

## The sort

Run 2026-11-30 after sign-off, with the `requirements` skill, over R1 to
R38, and corrected the same day by the reading review of this plan, which
found rows that overclaimed and refusals that cited rows not saying what
was claimed. A candidate keeps a row by being one breakable rule that no
existing row states.

**Allocated**, each row open until its task's test cites it:

| R | Id | Note |
|---|---|---|
| R1 | VTT-1166 | |
| R2 | VTT-1167 | `parts` on a number or a resource |
| R2 | VTT-1198 | `default_max_expr` or `thresholds` on a derived property; VTT-615 states it for a number only |
| R3 | VTT-1168 | |
| R4 | VTT-1169 | without "in the words of a single-actor position", which is how |
| R5 | VTT-1170 | a number a form lists |
| R5 | VTT-1199 | an undeclared key or the wrong type for the sigil; VTT-613 and VTT-614 list their positions and a part is not among them |
| R7 | VTT-1171 | |
| R8 | VTT-1172 | |
| R9 | VTT-1173 | |
| R10 | VTT-1174 | `default_max_expr`, widened by D5 to a derived key there |
| R10 | VTT-1200 | `^item`; VTT-1083 refuses `#item` and does not cover it, so Task 2 adds the refusal |
| R11 | VTT-1175 | |
| R12 | VTT-1176 | |
| R13 | VTT-1177 | a `sum`'s place and property |
| R13 | VTT-1178 | a `sum` outside a part, in the positions `Parse` is called for |
| R14 | VTT-1179 | |
| R15 | VTT-1180 | another derived value |
| R16 | VTT-1181 | |
| R17 | VTT-1182 | |
| R18 | VTT-1183 | |
| R19 | VTT-1184 | |
| R20 | VTT-1185 | |
| R21, R22 | VTT-1186 | one rule: the use is refused wherever the read is, the actor named for a roll or a vs |
| R23 | VTT-1187 | |
| R24 | VTT-1201, VTT-1202, VTT-1203 | one row an entry, as VTT-1062, VTT-1063 and VTT-1064 are for a form-listed key |
| R25 | VTT-1188 | a different rule from R25's: see below |
| R27 | VTT-1189 | names what makes the value absent; on the fixture that is never a missing key |
| R28 | VTT-1190 | without "to every role": who reads the route is not this ticket's to restate |
| R29 | VTT-1191 | |
| R30 | VTT-1192 | |
| R31 | VTT-1193 | without "refuses an unknown argument", which Task 8's test holds without a row |
| R32 | VTT-1205, VTT-1206 | one row a description, as VTT-1145 is |
| R33 | VTT-1194 | |
| R34 | VTT-1195 | an absent value |
| R35 | VTT-1196 | |
| R36 | VTT-1197 | |
| R38 | VTT-1204 | the schema's rows are written a field at a time, as VTT-829 is |

**Refused**, each with its reason. The task named still writes the test.

- **R6,** a form listing a derived property: VTT-995 refuses a form that
  lists a property that is not a number. Task 1's test cites it.
- **R15's other halves,** a part reading a number or a current value: these
  are what VTT-1179's observation checks, not rules of their own.
- **R25 as written,** "no event of a use carries the key": false, and so
  not a rule. A recorded roll carries its expression's text, which names
  the key it read. What must hold is that no sheet is given the value,
  which is VTT-1188. The ticket's item 10 and its sixth rule were reworded
  to say so.
- **R25's other half,** the contract unchanged: rule 3 of `CLAUDE.md`,
  held at each task by `git diff 06e5eca -- contract/vtt` printing nothing
  and read in Phase 4b. `check:breaking` does not hold it.
- **R26,** a sheet holding a derived key having the computed value read: a
  campaign served with a ruleset is refused such a sheet (`sheetsFit`), so
  no table can reach it. Not a rule.
- **R27's first half,** the run reading a derived key through
  `Ruleset.Derived`: how, not what.
- **R34's other half,** a number and a resource drawn as today: VTT-841
  states it, and its successor in Task 9 keeps that half.
- **R37,** the shipped ruleset's content: content, not a rule on the
  system; its goldens hold it.

## Tasks

The rules package and evaluation land first (Tasks 1 to 7). Nothing a
table reads changes before Task 8.

### Task 0: sign-off, the records, the ids

- **Do:** the owner answers OD-1 to OD-8 and approves the rest; run the
  `requirements` sort over R1 to R38; allocate with `requirement-id`;
  write the rows; commit the ticket, this plan and `docs/requirements.md`.
  Done but for the commit: see "The owner's answers" and "The sort".
- **True when:** `git status` is clean and the requirements chain passes.

### Task 1: a derived property and its parts load (R1 to R6, R38; D3; items 1, 2, 14)

- **Files:** `internal/rules/format.go` (`PropertyDerived`, `Part`,
  `Property.Parts`); `load.go` (`propertyJSON`, `loadProperty`, the check
  of a part's references after the properties are read);
  `schema/ruleset.schema.json`; a new test file; `schema_test.go`'s rows
  for the type.
- **Tests first:**
  `TestADerivedPropertyKeepsItsPartsInTheOrderWritten`,
  `TestOnlyADerivedPropertyCarriesParts`,
  `TestADerivedPropertyIsRefusedForEachFaultOfItsParts` (a table over D3's
  refusals) and `TestAFormListingADerivedPropertyIsRefused`. Each fails at
  `06e5eca` as P1 shows.
- **True when:** they pass; `go test ./internal/rules/...` passes with no
  other test changed.
- **Deliberate breaks:** keep the parts in a map; accept `parts` on a
  number; drop each refusal in turn; let a part read a number a form
  lists.
- **Closes:** items 1 and 2 but for the two new forms, and item 14's
  schema half.

### Task 2: the maximum and the sum are read by the grammar and the loader (R9's load half, R10, R13; D2; items 4, 5)

- **Files:** `expr.go` (the sigil in the lexer and `parseRef`, the `sum`
  form in `parseFuncCall`, `Refs`, `ScopedRefs`, `refDisplay`, the
  bare-identifier message); `load.go` (`scopePositionPlaceholderRe`,
  `loadResourceDef`'s refusal in `default_max_expr`, the checks of a
  `sum`'s place and property, the refusal of a `sum` outside a part);
  `compile.go` (`compileTwoActorExpr` reads `^` as a resource and refuses
  a `sum`, and `bindAtom` refuses a `sum` in an `expr` binding whether or
  not the atom splices it); the schema's description of an expression; tests.
- **Tests first:** `TestParseReadsAMaximumBareAndScoped`,
  `TestParseReadsASumOverAPlace`,
  `TestAMaximumIsRefusedWhereNoneCanBeRead` and
  `TestASumIsRefusedForEachFaultOfItsPlaceAndProperty`; the fuzz target
  gains both forms in its seeds.
  `TestADerivedPropertyIsRefusedForEachFaultOfItsParts` gains a part
  reading a number and a part reading a derived property with `^`, which
  is the half of VTT-1199 that Task 1 could hold only through `Parse`.
- **True when:** they pass, the row pinning the bare-identifier message's
  new list among them.
- **Deliberate breaks:** read `^` as the current value's kind in `Refs`;
  accept `^item`; accept a `sum` over a place that holds abilities; accept
  a `sum` in a threshold; leave the sigil out of
  `scopePositionPlaceholderRe` and see `TestCompileHygienicSplice`'s new
  row fail.
- **Closes:** the load halves of items 4 and 5.

### Task 3: a ring is refused, and the order is kept (R7, R8; D4; item 3)

- **Files:** `load.go` (`checkDerived`); `format.go` (the kept order);
  tests.
- **Tests first:** `TestDerivedPropertiesInARingAreRefusedNamingEachKey`
  (a ring of one, of two and of three, and a property that reads a ring
  without being in it) and
  `TestARingsRefusalIsTheSameHoweverTheFileOrdersIt`.
- **True when:** they pass.
- **Deliberate breaks:** drop the memory of what a walk has met; name the
  group unsorted; try the keys in declared order instead of byte order;
  name only the first cycle closed; and, for the order, compute in declared order and see
  Task 4's chained test fail.
- **Closes:** item 3.

### Task 4: the value is computed for one holder (R9's value half, R11, R12, R14 to R17; D6 to D8; items 4 to 7)

- **Files:** a new `internal/rules/derived.go` (`DerivedValue`,
  `Ruleset.Derived`, the one evaluation); `expr.go` (the evaluator reads a
  maximum and a sum through its resolver); tests.
- **Tests first:**
  `TestADerivedValueIsTheSumOfItsPartsReadAgainstOneHolder` (parts reading
  a number, a current value, a maximum, a sum and another derived value),
  `TestAMaximumIsNotTheCurrentValue`,
  `TestASumCountsEachReferenceOnceAndAnEmptyPlaceIsZero`,
  `TestAValueItsHolderCannotComputeIsAbsentAndNamesTheMissingKey` and
  `TestAnAbsentValueCarriesItsMissingKeyThroughWhatReadsIt`.
  `Eval` and `EvalScoped` are handed nothing to read a maximum or a sum
  from, so they go on refusing both, and
  `TestEvalRefusesAMaximumAndASumInWords` stands until Task 5 gives a
  threshold's `when` and a two-actor position their maxima. VTT-1173's evidence stays open until
  then: this task holds only a maximum read bare in a part, in
  `TestAMaximumIsNotTheCurrentValue` and the two tests of
  `qa_derived_value_test.go` that cite the row.
- **True when:** they pass.
- **Deliberate breaks:** answer zero for a missing key; read the current
  value for `^`; treat a maximum of zero as a value; count an entry once
  however many references name it; add an entry's value from another
  place; name the derived key where the missing key belongs.
- **Closes:** items 4 to 7.

### Task 5: an ability and a threshold read a derived value (R9's remainder, R18 to R22, R25, R26; D5, D7; items 4, 8, 9)

- **R9's remainder.** `Eval` reads `^key` in a threshold's `when` and
  `EvalScoped` reads `^caster.key` and `^target.key`, each from the
  maxima `Resolve` hands it; a maximum the actor lacks is refused as an
  unheld resource is. VTT-1173's evidence is filled here, with Task 2's
  load tests, Task 4's value tests and this task's two.
  `TestEvalRefusesAMaximumAndASumInWords` keeps only its half about a
  sum, which neither evaluator reads, and is renamed
  `TestEvalRefusesASumInWords`.
- **Files:** `load.go` (`checkPropertyRef`'s read of a number);
  `compile.go` (`bindAtom`); `resolve.go` (`attributesOf`,
  `checkAttrScopedRefs`, `evalThresholds`, the contexts handed to
  `EvalScoped`); `expr.go` (`EvalContext`); tests.
- **Tests first:**
  `TestAnAbilityReadingADerivedValueCompiles`,
  `TestMovingAReferenceOutOfASummedPlaceChangesTheOutcome` (item 8's own
  test: one roll, the reference in and then out),
  `TestAThresholdReadsADerivedValueAfterTheUsesChanges`,
  `TestAUseReadingAnAbsentDerivedValueIsRefusedNamingWhatIsMissing` (roll,
  vs, outcome and threshold) and
  `TestAUseOfADerivedValueLeavesNoDerivedKeyOnASheet`.
- **True when:** they pass; `TestResolveMissingAttackAttribute` and
  `TestResolveMissingDefenseStat` pass unchanged; `git diff 06e5eca --
  contract/vtt` prints nothing.
- **Deliberate breaks:** compute the derived values once before the cost
  is spent; read a sheet's own value under a derived key; let an absent
  value through the guard as zero; accept a derived key as a resource.
- **Closes:** items 8 and 9.

### Task 6: a sheet cannot hold a derived key (R23, R24; D10; item 10)

- **Files:** `sheet.go` (`keyFault`); tests in `internal/rules`,
  `internal/gateway`, `internal/adventure` and `cmd/vtt`, beside the ones
  that hold a form-listed key there.
- **Tests first:** `TestSheetKeyFaultRefusesADerivedKeyUnderEitherMap`,
  `TestAddActorRefusesASheetHoldingADerivedKey`,
  `TestAnActorFileHoldingADerivedKeyIsRefused` and
  `TestACampaignHoldingADerivedKeyIsNotServed`.
- **True when:** they pass; `sheet_test.go` and `qa_sheet_key_test.go`
  pass unchanged.
- **Deliberate breaks:** remove the new arm and see the first test fail on
  today's words; move it after the type check; answer it for `attributes`
  only.
- **Closes:** item 10.

### Task 7: the conformance run reads derived values (R27; D11; items 13, 14)

- **Maxima too.** `evalContextOf` hands the fixture's maxima, so an
  item-reading branch outcome that reads `^caster.k` or `^target.k` is
  evaluated, where Task 5 left it failing as a resource with no maximum.
  Until this task an ability that reads a derived key makes the run panic
  in `unheldRead` (G7); no shipped ruleset holds one before Task 10.
- **Files:** `internal/rules/conformance/conformance.go` (`unheldRead`,
  `evalContextOf`, the smoke pass's check of the fixture's derived
  values); tests beside `form_listed_property_test.go`.
- **Tests first:**
  `TestTheSmokePassResolvesAnAbilityReadingADerivedValue` and
  `TestTheSmokePassFailsARulesetWhoseDerivedValueIsAbsentOnTheFixture`.
- **True when:** they pass; both shipped rulesets' runs pass, the shipped
  content still unchanged.
- **Deliberate breaks:** leave `unheldRead` as it is and see the first
  test panic (G7); skip the fixture's absent check.
- **Closes:** the conformance half of item 13.

### Task 8: the read surface (R28 to R32; D1; item 12)

- **Files:** `internal/gateway/metadata.go` (`propertyJSON`'s parts, the
  new handler); `internal/gateway/server.go` (the route);
  `internal/mcp/ruleset_tool.go` (`getRulesetDescription`); a new tool
  file in `internal/mcp` and `GoRegisteredToolNames`;
  `tools/toolgen/main.go` (`add_actor`'s `attributes` doc) and the
  regenerated `cmd/vtt/tools.json`; the rewording OD-3 names in Go, in
  `internal/mcp/read_tools.go`, `cmd/vtt/state_dump.go`,
  `internal/engine/state.go` and `internal/harness/fold_test.go`; tests.
  The client's half of that rewording is Task 9's, where the bundle is
  rebuilt.
- **Tests first:** `TestTheRulesetRouteAnswersADerivedPropertysParts`,
  `TestTheDerivedRouteAnswersTotalsPartsAndWhatIsMissing`,
  `TestTheDerivedRouteAnswersAPlayerOnlyAboutAnActorTheyControl` (a
  creature, a companion, an unknown id and a controlled actor, the first
  three answered alike),
  `TestTheDerivedRouteFollowsAReferenceAddedAndRemoved`,
  `TestGetDerivedValuesReturnsTheRoutesAnswer` and the description tests
  beside `qa_item_value_description_test.go`.
- **True when:** they pass; the tool-list test that holds
  `GoRegisteredToolNames` passes.
- **Deliberate breaks:** compute from a state kept between requests;
  answer a creature to a player; answer an unreadable actor differently
  from an unknown one; serve an absent value as zero; drop the sentence
  from each description.
- **Closes:** item 12.

### Task 9: the panel (R33 to R36; D1, D13; item 11)

- **Files:** `client/src/metadata.ts` (`Property`'s third type and parts,
  `fetchDerived`); `client/src/player.ts` (`ShownValue`'s parts,
  `shownValue`, `heldValues`, `sheetFor`); `client/src/view/player.ts`
  (the row); `client/src/app.ts` (the keyed read); `client/src/fold.ts` and `client/src/session.ts` (OD-3's
  rewording, the field `derived` renamed); `client/src/style.css`;
  tests under `client/test`.
- **`task build:client` regenerates the embedded bundle** under
  `cmd/vtt/webdist`, and the rebuilt bundle is committed with Task 9.
- **Tests first:** `sheetFor shows a derived value with its parts in
  order`, `sheetFor leaves out a derived value that is absent`, `sheetFor
  shows a number and a resource as before`, `the panel reads derived
  values again when a reference moves` and `a failed or older read draws
  no derived row`.
- **True when:** they pass under `env -u CLAUDECODE bun test`;
  `client:typecheck` passes; `tools/ts_mutation_inputs_test.py` passes.
- **Deliberate breaks:** sort the parts; draw an absent value as an empty
  row; key the read on the actor's id alone, so a moved reference reads
  nothing; let an older answer overwrite a newer one; keep the last answer
  after a failed read.
- **Closes:** item 11.

### Task 10: the shipped ruleset uses it (R37; D12; item 13)

- **Files:** every file under "The shipped ruleset's change".
- **Tests first:** a golden in `rulesets/dnd45e-minimal/goldens/` in which
  a target wearing armor is hit by a roll that misses once the armor is
  worn and hits with it carried, derived by hand; and
  `TestTheShippedRulesetDeclaresNoCopyOfAMaximum` beside
  `qa_shipped_items_test.go`.
- **True when:** both shipped rulesets' conformance runs pass; the
  adventure's conformance run passes; `cmd/vtt`'s scenario goldens pass
  with the hand-edited files; the compiled goldens are unchanged;
  `rulesets/tavern-brawl` has no diff.
- **Deliberate breaks:** leave one statblock's base at its old `ac` and
  see its golden's outcome move; restore `@max_hp` in the threshold and
  see the ruleset refused.
- **Closes:** item 13.

### Task 11: the gate (item 14)

As the 2026-11-27 plan's Task 13: `python3 tools/check-comments.py main`,
and `--write-ledger` once, last; `go clean -cache`, then check free space
and the load; `task check` whole, detached under `/bin/sh`, requiring its
completion line; `task e2e`; tell the owner what `task check` judged of
the client's stored mutation report (SPEC-023).

### Task 12: the report, then the specifications

- **The report:** `docs/reports/2026-11-30-a-ruleset-declares-derived-values.md`,
  with the `implementation-report` skill: each Done item and its
  observation, each R and what turned it red, rule 9, G1 to G7, each OD's
  answer, Phase 4a's adjudications, the gate.
- **The specifications,** with the `specification` skill, from the
  report: SPEC-024 (the type, the grammar's two forms, where a key is
  checked), SPEC-025 (`keyFault`'s new arm), SPEC-012 (the parts, the
  route, the tool), SPEC-022 (the panel's row and its read), SPEC-028
  (what `Resolve` reads and refuses), and the new record the ticket
  names. Each changed sentence is re-run by someone other than its
  writer.
- Push and merge on the owner's word.

## For Phase 4a

- **What each QA agent is handed:** its task's rows and the specification
  drafts; `go doc ./internal/rules` (`Load`, `Ruleset`, `Property`,
  `Part`, `DerivedValue`, `Parse`, `Eval`, `EvalScoped`, `Resolve`,
  `SheetKeyFault`); the schemas; `/api/ruleset` and `/api/derived` as the
  SPEC-012 draft states them; the tools' descriptions.
- **What it is told:** never run `task check`, `task e2e`, Stryker or
  gremlins; write new `qa_` files only; semgrep bans game words in Go,
  tests included; go-arch-lint holds the imports; the tree is hashed
  before and after.
- **Invented keys only:** numbers `alfa` and `bravo`, and `quebec`, which
  a form lists; resource `tango`; derived `uniform` (parts over `alfa`,
  `^tango` and `sum(mike, quebec)`) and `victor` (a part reading
  `uniform`); form `zulu` listing `quebec`; places `mike` (`zulu`, copies)
  and `november` (abilities); entries `echo` and `foxtrot` of `zulu`, one
  of them with no `quebec`; an ability `golf` whose vs reads
  `@target.uniform`.
- **Known, and not findings:** a recorded roll shows the expression, not
  the derived value's parts (testimony with sources is step 1 item 7); a
  reference's state does not change what a sum counts; a place whose key
  is not an identifier cannot be summed over.

## For Phase 4b

Hand the reviewer `git diff HEAD` and tell it to check:
- that each scope claim ("every", "only", "never") names the search that
  bounds it, D5's sites above all;
- that no computed value is written to either fold's state, and that
  `git diff 06e5eca -- contract/vtt` prints nothing;
- that every refusal a ruleset or a sheet meets today keeps its message
  and order, except D5's two messages;
- that `/api/derived` answers an unreadable actor and an unknown one
  byte for byte alike;
- that the ring's refusal is the same over repeated loads;
- that each comment under `internal/`, `cmd/` and `client/src` is a
  warning or a pointer;
- that `git grep -n -i -E 'weapon|armou?r' -- internal cmd ':!*_test.go'`
  prints nothing;
- that `cmd/vtt/webdist` is rebuilt with the client change;
- that the words OD-3 settled are used in one sense throughout.
