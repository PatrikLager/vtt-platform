# Plan: every actor is on a team, and each two teams have a stance

- **Ticket:**
  `docs/superpowers/specs/2026-12-28-every-actor-is-on-a-team-and-each-two-teams-have-a-stance-design.md`.
- **Base:** `e7f6a8f`. **Branch:** `feat/friend-and-foe`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** the ticket went back once and passed on its second reading,
  by an agent that did not write it, under the dev-cycle `verify-ticket`
  skill. What the first reading found is under "The verdict", and the
  ticket as committed holds the corrections.
- **Not run:** `task check`, `task e2e`, `task build:client`,
  `task generate:contract`, `requirement-id`, Stryker.

## The verdict

| Finding | What the ticket gained |
|---|---|
| F1. A character log is one party member's (`eyesOf` answers `Eyes{Shoulder}`), so "an actor the log's eyes hold" and the gap about a participant with two actors were false | Items 9 and 10 and the rules speak of a character log and the log's team |
| F2. Item 9 gave only an upper bound; a log sent no team at all passed it | The positive half, for an unseen party member, a party member in sight and a creature in sight |
| F3. Item 10 left the leaving frame, the log's own actor changing team, a resume and a restart undefined | Each is stated; a log keeps what it was last sent until it sees the actor again |
| F4. Where each refusal is made was unstated, and a character log folds through `engine.Apply` (`trial`) without ever being sent a team | The paragraph at the head of "Done looks like" |
| F5. Item 7 read two ways for two held teams, and its refusal had no stated remedy | The campaign's stance stays; the remedy is `add_team` before the load |
| F6. ADR-012 §15's "a player's character joins the players' group when it is made" was overturned unsaid | Named under the rulings |
| F7. Scope: `.semgrep/event-sourcing.yml`, `internal/harness/scenario.go`, `internal/mcp/server.go`, the second ruleset's guide, the e2e files, the contract's own tests, and every test that issues `add_actor` | Listed |
| F8. VTT-1224 is the asking and VTT-1225 the not asking | Both cited |
| F9. Compound rules, and items with no rule | Split; the rest goes to the sort |

Checked and standing: every path and symbol resolves; each paragraph of
"The problem" is true of the tree; the MapTool section holds in its source;
`team` and `stance` are free of another sense in the contract, platform Go,
`client/src` and the specifications.

## Constraints that bind every task

- CLAUDE.md rule 3: every message keeps its fields, names and numbers. New
  fields and arms take the next free numbers; `task generate:contract`, and
  the output committed.
- Rule 4: `engine.Apply` alone writes the new state.
  `.semgrep/event-sourcing.yml` lists the new maps in the same commit that
  adds them.
- Rule 5: no game-system word. `team`, `stance`, `enemy`, `neutral` and
  `allied` are the campaign's own facts (ADR-012 §15, the ticket's
  rulings), and `.semgrep/vocabulary.yml` holds none of them.
- Rules 8 and 10 for every comment and citation.
- No homonyms: `group`, `side`, `faction` and `party` are taken; `ally` is
  a local in `sendAimed` and stays untouched until the aim ticket.
- No compatibility layer and no test of an older log (the owner,
  2026-11-28). An adventure without teams does not load.
- No default: no stance, and no actor's team, is ever inferred (the owner,
  2026-12-28 and 2026-11-08).
- Refusals a person reads are in plain words, naming a team by its name
  and an actor by its name (the owner, 2026-11-02).
- `engine.Apply` refuses nothing about an actor's team, and the client's
  fold likewise: `trial` folds a character log that holds no team.
- A rewritten test keeps what it held.
- A test added under `client/test/` reads only hashed paths;
  `check-new-prose` before each commit; `--write-ledger` last before the
  gate.
- Stryker's full run only on the owner's word. This plan schedules none.

## Decisions

- **D1. The wire shape.** In `events.proto`: `enum Stance` with
  `STANCE_UNSPECIFIED`, `STANCE_ENEMY`, `STANCE_NEUTRAL`, `STANCE_ALLIED`;
  `TeamAdded {team_id, name, repeated TeamStance stances}` with
  `TeamStance {team_id, stance}`; `StanceChanged {team_a, team_b, stance}`;
  `ActorTeamChanged {actor_id, team_id}`; `Actor.team_id`, the next free
  field of `Actor`. Three arms on `Envelope.payload` and three on
  `ClientCommand.command`, `AddTeam`, `SetStance` and `SetActorTeam`, each
  mirroring its event. Forced by rule 3 and by the pattern every other
  campaign fact follows: a command, an event of the same fields.
- **D2. A stance is an enum, not a number.** A third stance joined the
  first two within a day of the ADR; an enum grows additively and an
  unknown value is refused where a number would be read as a degree.
- **D3. The fold's state.** `State.Teams`, id to name, and `State.Stances`,
  keyed by the pair with the lesser id first, so one entry holds a pair and
  either order reads it through one helper. Both `omitempty` in the dump,
  written in `NewState`, copied in `Snapshot`, compared in the harness's
  `statesEqual`. Forced by item 2's "read the same in either order" and by
  the three places that list the state's fields by hand.
- **D4. What the fold refuses.** Of a `TeamAdded`: a held id, an id or a
  name outside SPEC-018's bounds, a stance that is unspecified or unknown,
  a named team that is not held or is named twice, a held team left
  unnamed. Of a `StanceChanged`: a team not held, a team with itself, a
  stance unspecified or unknown. Nothing of `Actor.team_id` or of an
  `ActorTeamChanged` beyond the actor being held. Forced by item 3 on one
  side and by `trial` on the other.
- **D5. What only the gateway refuses.** An `add_actor` naming no team or
  one not held; a `set_actor_team` for a team not held or the actor's own;
  a `set_stance` to the pair's stance. Each reads the fold as
  `granteeRefusal` does, after `authorize`, so a player learns nothing from
  the words. The no-team refusal of `add_actor` sits in `validateAddActor`
  after the `kind` refusal and wraps no `ErrUnauthorized`, as that one does
  not.
- **D6. The adventure's format.** `adventure.json` gains `teams`, each an
  `id` and a `name`, and `stances`, each `between` two ids and a `stance`
  of `enemy`, `neutral` or `allied`; an actor file gains `team`. An
  adventure with one team lists no stance. `format_version` stays `"1"`.
- **D7. Loading.** `Compile` is handed the state already and emits a
  `TeamAdded` for each listed team the state does not hold, in the
  manifest's order, each naming every team held by then. It answers the
  ticket's two refusals before it emits anything. The conformance dump
  gains an arm for `TeamAdded`. Forced by item 7 and by the fold's own
  strictness (D4): the batch must fold event by event.
- **D8. What a character log is sent.** The projection learns the log's
  team from the world after the event, through `Shoulder`. `shownWith` and
  `unseenAs` take it and set the actor's team to it or to none.
  `actorBelief` gains the team as the log was sent it, `statusFrames`
  gains an `ActorTeamChanged` frame, and `Resume` compares through the
  same. `classify` withholds `TeamAdded` and `StanceChanged` and rules an
  `ActorTeamChanged` by sight of its actor; `Event` rewrites the forwarded
  copy to the log's team or none, as `cutUse` rewrites a use. When the
  event changes the log's own actor's team, `transitions` corrects each
  actor in sight. `opening` is handed the log's team, since it perches
  through empty eyes. Forced by items 9 and 10 and by the machinery
  `kind` already uses.
- **D9. The DM's window.** A "Teams" group in the DM's console: the teams,
  one row per pair with its stance, add team, set stance; the actor rows
  name the team and offer the change; Add actor gains the team among its
  choices. `describe` words the three events for the Events panel, and
  `STORY` holds all three false, so no Story draws one. A player's panel
  and board read no team. Forced by item 11 and by the typecheck, which
  fails until each payload is worded.
- **D10. The shipped data's teams.** Each adventure names its own: the
  party's team and one per opposing band. No id is known to the platform.
  Scenarios issue `add_team` before their first `add_actor`.
- **D11. The fixtures.** The tests that issue `add_actor` are changed at
  their constructors first: one helper per package that opens a campaign
  holding a team, and the actor literals name it. The sweep is its own
  task so that its diff holds nothing else.
- **D12. Two code commits.** The first carries the contract, teams and
  stances end to end. The second carries the actor's team. Each has its own
  QA and its own reading review. The gate runs once, after the second.
  Forced by the reviewer's attention: one diff of both is not readable.
- **D13. The fold bounds nothing new by itself.** A team's id and name are
  bounded in `engine.Apply` at `maxIDBytes` and `maxNameBytes`; an actor's
  `team_id` is held by D5's refusals and is listed in SPEC-018's second
  table with what holds it.

## Tasks

Each task: the failing tests first, the code, then one deliberate break per
check with its repair, noted for the commit message.

### Task 0: sign-off, the sort, the ids

The owner signs the ticket and this plan. The `requirements` sort runs over
the ticket's rules and the refusals it left to the sort; what it refuses is
reported. `requirement-id` allocates the rows.

### Task 1: the contract (D1, D2)

The proto messages, arms and enum; `task generate:contract`; the toolgen
manifest with docs for the three tools and `teamId` among `add_actor`'s
required fields; `expected_tools.json`; round trips in
`contract/roundtrip_test.go` and `contract/events.test.ts`; the `ActorKind`
comment's example.

### Task 2: the fold holds teams and stances (items 1 to 3; D3, D4)

`engine.Apply`'s two arms and their refusals; `NewState`, `Snapshot`; the
semgrep rule; `statesEqual`; `eventgen`'s model and its `env` arm.

### Task 3: the DM's two commands (items 1, 2; D5)

`commandRoles`, `commandName`, `ToEvent`, the form checks, the same-stance
refusal; the MCP registrations; the authorization table's cases.

### Task 4: an adventure states its teams (items 6, 7 without the actor; D6, D7)

`manifestJSON`, the load refusals, `Compile`, the conformance dump, the
shipped adventures' manifests and their goldens.

### Task 5: who is sent a team and a stance (items 8, 9, 11; D8, D9)

Of item 9 its last sentence, and of item 11 what concerns teams and
stances.

`classify`'s two arms; nothing at an opening or a resume; the client's fold,
state and dump; the Teams group; `describe` and `STORY`; `webdist`.
Then Phase 4a, Phase 4b, the first commit.

### Task 6: an actor states its team (items 4, 5; D5)

`Actor.team_id` through `add_actor` with its refusals; `set_actor_team`
end to end; the fold's `ActorTeamChanged` arm; the adventure's actor field
and `buildActor`.

### Task 7: the fixtures (item 13; D10, D11)

The helpers and literals in every package's tests; the scenarios and their
goldens, by hand; the adventure testdata, the invalid cases included so
each still fails for its own reason; the guides; the e2e files; a corpus
test that every scenario's `add_actor` names a team, after
`TestTheCorpusNeverConfersControlAtCreationNorGrantsInSilence`.

### Task 8: a character log's team (items 9, 10; D8)

`shownWith`, `unseenAs`, `actorBelief`, `statusFrames`, `classify`, the
rewrite in `Event`, `transitions` for the log's own actor, `opening`,
`Resume`. Proved in `internal/perceive` first, then through a seat in
`internal/gateway`.

### Task 9: the DM's window names and sets an actor's team (items 11, 12; D9)

The client's fold of the field and the event; the actor rows; Add actor;
the test that a player's window draws a log with teams as it draws the same
log without; `webdist`. Then Phase 4a, Phase 4b, the second commit.

### Task 10: the gate (item 14)

`task check` whole, started detached; `task e2e`; `check:breaking`'s
report read.

### Task 11: the report, then the specifications

The report against the ticket's fourteen items; the new specification and
the six the ticket lists, each with its own reading review and commit.

## Gaps that travel

- A player is not told their own team's name, and their window draws
  nothing of a team.
- A party member in sight that carries no team reads on the wire as not on
  the log's team.
- A log keeps a former team's id on an actor it has not seen since the
  change.
- A held team's id under another name in an adventure refuses the load,
  and nothing renames a team.
- An adventure or a ruleset guide kept outside the repository does not
  load, or is wrong, until it states teams.
- Nothing reads a stance yet. The aim ticket and step 2 do.

## For Phase 4a

Each QA agent gets the ticket's "Done looks like" and "Rules" for its
commit's items, the proto as written, `go doc` of `internal/engine`,
`internal/gateway`, `internal/adventure`, `internal/perceive` and the
generated messages, the signatures exported by the client files touched,
and the names of `go-arch-lint` and `semgrep` as gates its tests must pass.
No diff, no source, no existing test.

## For Phase 4b

The reviewer verifies by command: that nothing but `engine.Apply` writes
`Teams` or `Stances` (a search for both under `internal/` and `cmd/`); that
every read of a stance goes through the one helper (a search for
`.Stances[`); that no frame built in `internal/perceive` or
`internal/campaign/fanout.go` carries a `TeamAdded` or a `StanceChanged`
(a search for both type names there); that every place an `Actor` is built
for a character log passes through the function that sets its team (a
search for `shownWith(`, `unseenAs(` and `proto.Clone` in `projection.go`);
and each sentence of D4, D5 and D8 against the code.
