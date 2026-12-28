# Plan: an ability says which teams it may be aimed at

- **Ticket:**
  `docs/superpowers/specs/2026-12-28-an-ability-says-which-teams-it-may-be-aimed-at-design.md`.
- **Base:** `010142b`. **Branch:** `feat/aim-by-team`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** passes with gaps, read by an agent that did not write the
  ticket, under the dev-cycle `verify-ticket` skill. The gaps are under
  "The verdict" and each is carried by a task below.
- **Amended after the verdict:** the owner ruled at sign-off, 2026-12-28,
  that a ruleset says in its manifest whether aim is sorted by team. The
  ticket's writer changed the ticket and D1 to D3, D5, D8, D9, D12 and
  Tasks 1 to 3 and 5 to 7 to it. No second agent verified the change;
  Phase 4b reads it. Item numbers below are the amended ticket's.
- **Not run:** `task check`, `task e2e`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker.

## The verdict

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command | Every path exists; `Targeting`, `Resolve`, `handleUseAbility`, `abilityJSON`, `sendAimed`, `State.Stance` each resolve once. "The compiled goldens under `internal/rules/`" are under `internal/rules/conformance/testdata/*/goldens/compiled`. |
| 2. Done is an observation | by reading | Items 1 to 8 fail today: `decodeStrict` refuses `aim_at` as an unknown field, so no fixture of theirs loads. Item 5 states what holds today; its test fails today only because its ruleset does not load. |
| 3. Rules are breakable | by reading | Each of the twelve names one observation; none is compound. |
| 4. Scope | by command | Gaps G1 to G5. |
| 5. Recorded decisions | by command and reading | Gap G6. Nothing else is overturned unsaid: SPEC-022's "asked of every ability" and SPEC-030's "no rule of play reads a stance" are in the ticket's list, and ADR-012 §15 is what the ticket carries out. |
| 6. Specifications moved | by command | Gap G7. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | Fixtures whose actors share one team and use a shipped attack: `scenarios/goblin-fight.json` (it has no golden; the other scenarios' uses are `fists` and `rally` at its user, which pass), `client/e2e/conditions.spec.ts`, `client/e2e/table.spec.ts`, and the tests under `internal/gateway`, `internal/mcp`, `internal/harness`, `cmd/vtt` and `tools/toolgen` that issue a `use_ability` against a shipped ruleset. Each such use is refused once the shipped attacks state `enemy` and `neutral`. | Task 7 |
| G2 | `tools/toolgen/main.go`: the `use_ability` tool's description says nothing of the team refusal an agent now meets. Its change moves `cmd/vtt/tools.json` and `contract/testdata/expected_tools.json`. | Task 5 |
| G3 | `client/src/player.ts` (`armedAim`, `Aim`) is where the reachable tokens are computed; the ticket names `client/src/view/player.ts` alone. `cmd/vtt/webdist` is rebuilt. | Task 6 |
| G4 | Every `Ability` literal in `client/test/` and every `CompiledPower` literal in the Go tests, once the field is required of each. | Tasks 2 and 6 |
| G5 | The comment in `renderPlayerPanel` that the acting token is always listed stops being true for a player. | Task 6, open point 3 |
| G6 | VTT-1233 cites "any question VTT-1224 puts". With VTT-1224 withdrawn it cites a withdrawn row. | D11 |
| G7 | `docs/specifications/024-a-ruleset-declares-its-properties.md` records what an ability file and a targeting hold, and is not in the ticket's list. | Task 10 |

## Constraints that bind every task

- CLAUDE.md rule 2: no gate is weakened. A ceiling in
  `tools/comment-ceilings.txt` only goes down.
- Rule 3: the proto does not change. A refusal is a `CommandResult`'s
  `error`, and the list is ruleset data on the HTTP route.
  `task generate:contract` runs once, for `cmd/vtt/tools.json` (Task 5).
- Rule 4: the check reads the fold and writes nothing. No event is added.
- Rule 5: `own_team`, `allied`, `neutral` and `enemy` are relations between
  the campaign's teams (ADR-012 §15, SPEC-030), not a game system's words.
  Found: the one rule of `.semgrep/vocabulary.yml`,
  `no-game-system-vocabulary-in-engine`, holds none of them, and
  `enemy`, `neutral` and `allied` already stand in `internal/adventure`
  (`stanceWords`) and `internal/gateway` (`setStanceFault`).
- Rule 9: answered in the ticket. MapTool restricts no target.
- Rules 8 and 10 for every citation and comment.
- No homonyms (the owner, 2026-11-30). Found by search: `aim_at`, `aimAt`
  and `own_team` occur nowhere in the tree; `Relation` names no type in Go,
  the proto or `client/src`. `aim` already means a use directed at a target
  (`Aim`, `aimedAt`, `sendAimed`), which is the sense kept. The three
  stance words keep the sense SPEC-030 gave them. `ally`, the local in
  `sendAimed`, is deleted with the question it served.
- No compatibility and no test of an older format (the owner, 2026-11-28):
  under a ruleset that sorts aim by team an ability with no `aim_at` does
  not load, and nothing reads one as "any".
- No default (the owner, 2026-11-08): no list is assumed for an ability,
  no relation for an actor on no team. A manifest with no `aim_by_team`
  is a ruleset without the rule, as one with no `sheet` is a ruleset
  without a layout; it is not a list assumed.
- Refusals in plain words, naming an ability, an actor and a team by name
  (the owner, 2026-11-02). A player's names no team, no stance and no
  target (the ticket, item 5).
- A rewritten test keeps what it held. A fixture changed by the sweep still
  fails, or passes, for its own reason.
- A test added under `client/test/` reads only hashed paths;
  `check-new-prose` before each commit; `--write-ledger` last before the
  gate.
- Stryker's full run only on the owner's word. This plan schedules none.

## Decisions

- **D1. Where the list lives in the format.** `aim_at` is a field of the
  ability file, beside `usage`, and not of an atom's targeting
  contribution. Forced by the atoms: one targeting atom is composed by
  many abilities, and the ticket's shipped data gives `rally` and
  `longsword-strike` different lists.
- **D2. Where it lives compiled.** `Targeting.AimAt`, a slice of
  `rules.Relation`, in the fixed order `own_team`, `allied`, `neutral`,
  `enemy` whatever order the file wrote. Forced by the compiled goldens,
  which compare with `reflect.DeepEqual`, and by the route, whose answer
  must not vary with an author's order. `compositionAbility` carries it
  from `loadCompositions` to `compilePower`.
- **D3. What the manifest says and the loader refuses.** `ruleset.json`
  may carry `aim_by_team`, a boolean, optional as `sheet` and `forms` are;
  `Ruleset.AimByTeam` holds it. In `loadCompositions`, after `usage` and
  before `compose`, under a ruleset that says true: a missing or empty
  `aim_at`, a word outside the four, a word twice. Under one that does
  not: an `aim_at` at all, with a sentence naming `aim_by_team` as what
  the manifest lacks. Each through `fieldErr` with the file and the field
  `aim_at`. `ability.schema.json` lists `aim_at` as optional, `minItems`
  1, `uniqueItems`, the four words as its `enum`; the schema cannot hold
  the tie to the manifest, which is the loader's alone.
- **D4. The relation.** In a new file `internal/rules/aim.go`:
  `type Relation string` with `OwnTeam`, `Allied`, `Neutral`, `Enemy`, and
  `func RelationOf(st *engine.State, actingID, targetID string) (Relation, bool)`.
  The same id is `OwnTeam`; two actors naming one non-empty team are
  `OwnTeam`; two naming different teams get `st.Stance` of the two, as the
  matching relation; an actor naming no team, or a pair whose stance is
  unspecified, answers false. Forced by `.go-arch-lint.yml`: `rules` may
  import `engine` and `contract` and nothing else, `engine` may import
  neither `rules` nor `identity`, and the ability is known to `rules`
  alone.
- **D5. The check.**
  `func (rs *Ruleset) AimFault(st *engine.State, cmd *vttv1.UseAbility, ownTeamAlone bool) error`
  in the same file. It answers nil when `rs.AimByTeam` is false, for an
  ability `rs` does not hold and
  for an acting actor or a target `st` does not hold, which `Resolve`
  answers as today. It judges the targets in the command's order and
  answers the first fault. With `ownTeamAlone` it asks only whether the
  relation is `OwnTeam`: a target of the own team needs `own_team` in the
  list, any other needs one word besides `own_team`. Without it, it needs
  the relation in the list, and a relation at all. The role is a bool
  because `rules` may not import `identity`.
- **D6. Where it runs.** In `handleUseAbility`, after `UseFault` and
  before `rules.Resolve`, with `p.Role == identity.RolePlayer` as
  `ownTeamAlone`. So it runs after `authorize` and, for a player, after
  the sight gate in `handleCommand` (item 6), and after the sheet's
  refusal, so a use of an ability the sheet does not hold is answered as
  today. `st` is the snapshot `authorize` took of the world's fold; no
  character log's fold is read, since none holds a stance (SPEC-030).
  `rules.Resolve` is unchanged, so the conformance runs, which hold no
  team, are unchanged. A use that is both out of range and at a wrong team
  is answered about the team (open point 1).
- **D7. The sentences.** Ability, actor and team by name, an actor by its
  id when it has no name, as `setActorTeamFault` does.
  - A player, own team, list lacks `own_team`:
    `<Ability> may not be aimed at your own team.`
  - A player, outside, list is `own_team` alone:
    `<Ability> may not be aimed outside your own team.`
  - A DM or an agent, the acting actor itself:
    `<Ability> may not be aimed at <Target>, the one using it.`
  - One team: `<Ability> may not be aimed at <Target>: <Actor> and <Target>
    are both on <Team>.`
  - Two teams: `<Ability> may not be aimed at <Target>: <Team A> and
    <Team B> are enemies.`, or `neutral`, or `allied`, the words
    `setStanceFault` uses, the acting actor's team first.
  - No relation: `<Ability> may not be aimed at <Target>: <Actor> is on no
    team.`, naming the acting actor when it is on none, else the target.
- **D8. The read surface.** The route's ruleset answer gains `aimByTeam`,
  never omitted. `abilityJSON` gains `AimAt []string` as `aimAt`, in D2's
  order, omitted under a ruleset that does not sort aim by team and never
  under one that does. `getRulesetDescription` says what
  the four words mean and points at `use_ability` for how a use is judged.
- **D9. The client's one predicate.** `Ability.aimAt` is optional in
  `client/src/metadata.ts`, and an ability without it is filtered by
  nothing and asks nothing (item 2). In `client/src/player.ts`,
  `onOwnTeam(st, actingId, targetActorId)` is true for the same id and for
  two held actors whose `teamId` is equal and not empty, and
  `armedAim` takes `ownTeamAlone` and filters `Aim.tokens` by D5's player
  rule. The panel's buttons, `aimableTokens` and `aimedAt` all read
  `Aim.tokens`, so the three cannot disagree (VTT-1226 stands as worded).
  `renderPlayerPanel`, `windowAim` pass `me.role === "player"`. A DM's and
  an agent's window passes false and is unchanged.
- **D10. What a player's window knows.** A character log is sent an
  actor's `team_id` only when it is the log's own team (SPEC-016, "An
  actor's team"), and a player's window holds the log of the character it
  acts as (SPEC-022). So equality of two non-empty `teamId`s in the window
  is exactly D4's `OwnTeam` for that character, and the client's answer
  and the server's agree. A player's second character on another team
  reads in the window as outside the own team, and the server judges it
  so. `sendAimed` asks when `me.role` is `player`, the target is not the
  acting actor, `onOwnTeam` holds, and the list holds `enemy`.
- **D11. The requirement rows.** VTT-1224, VTT-1225 and VTT-1233 are
  withdrawn in the form the register uses: the text prefixed
  `WITHDRAWN 2026-12-28:`, then "False as worded once the question follows
  the team and the ability", then `Succeeded by` the new id, and the third
  column `**READING — Task 0 of` this plan`; withdrawn, held by nothing**`.
  New ids carry item 9's asking, its not asking, and VTT-1233's press. The
  tests keep their files and are cited by the new rows. VTT-1226 stands.
  Ids come from `requirement-id`. The reading review found two more rows
  the work makes false, and they are withdrawn the same way: VTT-1125,
  false once a player's panel leaves out the tokens the check by own team
  would refuse, and VTT-1294, false once a player's target buttons, reach
  marks and question follow the teams the window holds.
- **D12. No sweep.** The test rulesets under `internal/rules/testdata`
  and `internal/rules/conformance/testdata`, the abilities a test writes
  and the `CompiledPower` literals state nothing and are unchanged: they
  are rulesets without the rule, and every use a test
  makes between actors of one team passes as today. Both shipped rulesets
  say `aim_by_team` and get the ticket's lists. The conformance dump
  writes `aim_at` only when the compiled list is not empty, so no golden
  of a test ruleset moves.
- **D13. Fixtures that use a shipped attack get an enemy.** Each gains a
  second team, enemy to the first, for the actors that are struck; `rally`
  at its user needs nothing. Forced by G1.
- **D14. One code commit.** The format without the check is a field
  nothing reads. One Phase 4a, one Phase 4b, the gate once.

## Tasks

Each task: the failing tests first, the code, then one deliberate break per
new check with its repair by the inverse edit, noted for the commit message.

### Task 0: sign-off, the sort, the ids

The owner signs the ticket, this plan and the open points. The
`requirements` sort runs over the ticket's rules and D11's successors.
`requirement-id` allocates; the rows D11 names are withdrawn.

### Task 1: a ruleset says so and an ability states its list (item 1; D1 to D3)

Files: `internal/rules/format.go`, `load.go`, `compile.go`,
`schema/ability.schema.json`, `schema/ruleset.schema.json`,
and a new `aim_at_test.go`, whose rulesets are copies of
`internal/rules/testdata/valid` written into a temporary directory, one
per fault.
True when done: a ruleset that says true loads with `Targeting.AimAt` in
D2's order from any written order; each of the four faults refuses the
load naming the file and `aim_at`; a ruleset that does not say true and
holds an `aim_at` is refused the same way; one that says nothing loads
with every list empty.
Breaks: drop the empty check; drop the duplicate check; drop the ordering;
drop the refusal of a list under a ruleset without the rule; read a
missing `aim_by_team` as true.

### Task 2: withdrawn

It was the sweep of test data, which D12 no longer makes. The number is
kept so that the others stand.

### Task 3: the conformance dump (item 1)

Files: `internal/rules/conformance/conformance.go` (`targetingDump`,
`toCompiledPowerDump`), its tests, the `goldens/compiled/*.json` of the
two shipped rulesets (with Task 7).
No command regenerates a compiled golden: `DumpCompiledPower` is the
helper, with no command around it. A test-only program in the scratchpad
loads each shipped ruleset and writes `DumpCompiledPower` of each ability.
Break: leave `aim_at` out of `toCompiledPowerDump`.

### Task 4: the relation and the check (items 2 to 6; D4 to D7)

Files: new `internal/rules/aim.go` and `aim_test.go`;
`internal/gateway/ruleset.go`; a new `internal/gateway/aim_test.go`.
`RelationOf` first, as a table over the same actor, one team, each stance,
and each side on no team. Then `AimFault` for both modes with D7's
sentences whole. Then through a seat: a DM's, an agent's and a player's
use, each refusal with the log's head unchanged; the same three uses
under a ruleset without the rule, each passing (item 2); a player's
enemy-only use at a neutral team's actor passing; a player's use at an
unseen target answered by `rules.UnknownTarget` whatever the list; a use
of an ability the sheet does not hold answered by `UseFault`.
Breaks: judge a player in full; judge a DM by own team alone; judge under
a ruleset without the rule; move the call above `UseFault`; answer true
for an actor on no team; swap the two
player sentences.

### Task 5: a reader is told (item 7; G2)

Files: `internal/gateway/metadata.go` and its route tests;
`internal/mcp/ruleset_tool.go`; `tools/toolgen/main.go` and
`contract/testdata/expected_tools.json`; then `task generate:contract`,
which rewrites `cmd/vtt/tools.json` and no generated proto code.
Breaks: omit the field for an ability; answer `aimByTeam` false for a
ruleset that says true.

### Task 6: the client (items 2, 8, 9; D9, D10; G3 to G5)

Files: `client/src/metadata.ts`, `client/src/player.ts`,
`client/src/view/player.ts`, `client/src/app.ts` if a signature reaches
it; `client/test/aim-by-click.test.ts`, `qa-aim-by-click.test.ts`,
`app.test.ts`, `qa-switch.test.ts` rewritten to item 9, keeping the
question's wording, its "no" and its "yes"; a new test for item 8 over the
button, the reach mark and the click; a test that an ability with no list
is offered every token in reach and asks nothing.
`ts_mutation_inputs_test` before the
commit, then `task build:client` and `cmd/vtt/webdist` committed with it.
Breaks: ask whatever the list holds; ask about the acting actor; drop the
filter for the reach mark alone; filter an ability with no list.

### Task 7: the shipped data and what uses it (D13; G1)

Files: both `rulesets/*/ruleset.json` with `aim_by_team`, every
`rulesets/*/abilities/*.json` with the ticket's lists and their compiled
goldens; both `guide.md`, with one paragraph on the four
words; `scenarios/goblin-fight.json`, which has no golden under
`scenarios/goldens/`, so none is re-derived; the Go tests G1 names;
`client/e2e/conditions.spec.ts`, whose striker moves to the adventure's
other team. `client/e2e/table.spec.ts`, which G1 names, needs nothing: its
fighter and goblin are on enemy teams already.
True when done: `qa_shipped_*` and `shipped_guides_say_how_test.go` pass,
and no fixture was made to pass by widening a shipped list.

### Task 8: Phase 4a, Phase 4b, the commit

### Task 9: the gate (item 10)

`go clean -cache`; `task check` whole, started detached under `/bin/sh`;
`task e2e`; `check:breaking`'s report read, expecting no change.

### Task 10: the report, then the specifications

The report against the ticket's ten items, with Phase 4a's adjudications.
A new specification for the aim; SPEC-013 (the command path's step 6, "What
the DM and the agent are free of", the consequences), SPEC-012 (the
route's `aimAt`), SPEC-022 (the question, the buttons, the marks), SPEC-030
("No rule of play reads" and its consequence), SPEC-024 (the manifest's
and the ability file's fields, G7). Each with its own reading review and commit.

## Open points for the owner

1. **Team before range.** D6 answers a use that is out of range and at a
   wrong team about the team. The other order needs the check inside
   `Resolve`, which then must be told the role. Recommended: as D6.
2. **Both actors on no team, for a DM.** D7 names the acting actor alone.
   Recommended: as D7; the DM fixes one and is told of the other next.
3. **A player's armed ability with nothing to aim at.** The target list can
   now be empty. Recommended: draw the heading and no button, and add no
   sentence, until play shows it is missed.
4. **The alpha campaign.** Its actors are on no team, so every DM's and
   agent's use there is refused until teams are set. Recommended: set them
   by hand before the next session; no code.

## For Phase 4a

The QA agent gets the ticket's "Done looks like" and "Rules", D7's
sentences, `go doc` of `internal/rules`, `internal/engine` and
`internal/gateway`, the exported signatures of `client/src/player.ts` and
`client/src/view/player.ts`, the schema, and the names of `go-arch-lint`
and `semgrep` as gates its tests must pass. No diff, no source, no
existing test.

## For Phase 4b

The reviewer verifies by command: that `AimFault` is called once, in
`handleUseAbility`, after `UseFault` (a search for `AimFault(`); that
nothing in `internal/rules` imports `identity`; that every read of a
stance in `aim.go` goes through `State.Stance`; that a player's two
sentences hold no `%s` but the ability's; that `Aim.tokens` is the one
source of the buttons, the marks and the click (a search for `.tokens` in
`client/src`); and each sentence of D4 to D7 and D10 against the code.
