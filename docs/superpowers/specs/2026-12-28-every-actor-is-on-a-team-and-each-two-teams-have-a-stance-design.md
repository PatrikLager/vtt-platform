# Every actor is on a team, and each two teams have a stance

ADR-012's Decision §15, "friend and foe", which its build order places in
step 1 as campaign data. The ADR's word is "group"; this ticket's is
`team`, because "group" names four other things in the same ADR (an end
group, a stacking group, a simultaneous group, an exclusive group) and one
word names one thing here (the owner's ruling of 2026-11-30).

## The problem

**The campaign cannot say who stands with whom.** An actor carries what it
is, `Actor.kind` (`contract/vtt/v1/events.proto`, `ActorKind`), and who may
act as it, `controller_ids`. Neither says whose side it is on.
`engine.IsPartyMember` (`internal/engine/actorkind.go`) answers whether the
party always knows of an actor, which decides rosters and sheets
(SPEC-016), and it is the only thing in the fold a reader could mistake for
an answer: a hired guard the party cannot see the sheet of, a charmed
character and a bystander are each on a side that `kind` does not state.

**Nothing holds a side to belong to.** `engine.State`
(`internal/engine/state.go`) holds scenes, actors, tokens, sessions,
conditions, notes and the ruleset's name. It holds no set of sides and
nothing of how two sides stand to each other, so "an enemy", "an ally" and
"neither" have no meaning the rules engine could read (ADR-012 §15: "the
rules engine reads group, ally and enemy and never writes them").

**An adventure cannot say it in advance.** An adventure's actor file
declares `kind` and is refused without it (`loadActors` in
`internal/adventure/load.go`); `manifestJSON` and `actorJSON` hold nothing
of a side, and `decodeStrict` refuses a key they do not declare.

**The one place that asks "is this an ally" answers with `kind`.**
`sendAimed` in `client/src/view/player.ts` asks a player before a use at
another party member (VTT-1224) and asks nothing otherwise (VTT-1225). An
allied actor that is no party member is aimed at with no question, and a
party member who has gone over to the other side is still asked about.

### How MapTool does this

MapTool (`~/dev/RPTool/maptool`) holds no side. `Token.Type` in
`net/rptools/maptool/model/Token.java` is `PC` or `NPC`, and what reads it
sorts tokens: `InitiativeListModel` can hide NPCs from players, and `Zone`
picks the player tokens out. A search of its Java source for a faction, a
disposition, an ally, an enemy or a hostile token finds none; a table
marks hostility by hand with a halo or a state. ADR-012 already records the
consequence: asking whether a token is a player character cannot express an
allied NPC. Nothing is borrowed. What it confirms is that PC-or-NPC, which
is `kind` here, is a different fact from a side and stays one.

### Rulings this stands on

The owner's, all of 2026-12-28 unless dated:

- There are several teams, and two teams stand to each other as enemies, as
  neutral or as allied. This replaces ADR-012's "another group is an enemy;
  there are no neutral parties, to begin with" (2026-11-04). The ADR is
  frozen and is not rewritten; the specification this ticket moves says
  what it replaces.
- How two teams stand must be stated. There is no stance by default.
- The word is `team`.
- The actor states which team it is on, and only the DM changes it (a
  charmed character is the example). This also replaces ADR-012 §15's "a
  player's character joins the players' group when it is made": there is no
  players' team the platform knows, and no actor joins a team unsaid.
- It is not open to the table: "du känner endast till ditt eget lag". A
  player knows their own team and nothing of any other, so the DM can play
  an infiltrator. An ally, a character or not, is on the team.
- Which targets an ability may be aimed at, by team, is the next ticket,
  not this one.
- ADR-012 §15, kept: a team is the campaign's information; the DM sets it
  and an adventure may set it in advance; a change is the DM's and is in
  the log; the rules engine reads it and never writes it.

Proposed here and the owner's to confirm at sign-off:

- A stance is mutual: one stance per pair of teams, the same read from
  either. A one-sided change of heart is a change of team.
- "Only the DM" admits the agent, as every DM command does (SPEC-013).
- A `set_stance` to the stance the pair has, and a `set_actor_team` to the
  team the actor is on, are refused and append nothing.
- A character's knowledge of its team follows its sight, as its knowledge
  of everything else does (blueprint principle 17): a change it did not see
  reaches it when it next sees the actor.

Not in this ticket: removing or renaming a team.

## Done looks like

Items 1 to 11 and 13 are each a test that does not exist today or a refusal
that is not made today. Item 12 is a test that passes today and must still.
Item 14 is the gate.

Where a refusal is made matters, and is the same throughout: the gateway
refuses a command, and `engine.Apply` refuses a `TeamAdded` or a
`StanceChanged` that breaks items 1 to 3. A `StanceChanged` to the stance
the pair has folds; only the gateway refuses the command for it.
`engine.Apply` refuses nothing of an actor's team: a character log folds
through the same `engine.Apply` (`trial` in `internal/campaign/fanout.go`),
is sent no `TeamAdded`, and is sent actors whose team is withheld, so the
fold accepts an actor naming no team and one naming a team it does not hold.
The client's fold likewise.

1. **A team is added.** A DM's or an agent's `add_team`, naming an id, a
   name and a stance toward every team the campaign holds, appends one
   `TeamAdded`, and the fold holds the team and those stances. Refused,
   appending nothing: an id the campaign holds, an empty or over-long id or
   name, a stance toward a team the campaign does not hold, the same team
   named twice, a stance that is unspecified, and a team the campaign holds
   left without a stance. The first team of a campaign names none.
2. **A stance is changed.** A DM's or an agent's `set_stance` naming two
   teams and a stance appends one `StanceChanged`, and the fold holds the
   new stance for the pair, read the same in either order. Refused: a team
   the campaign does not hold, a team paired with itself, an unspecified
   stance, the stance the pair already has.
3. **Every pair of teams the fold holds has a stance.** No sequence of
   accepted commands, a `load_adventure` among them, leaves the fold
   holding two teams and no stance for them.
4. **Creating an actor states its team.** An `add_actor` whose actor names
   no team is refused, in words that say why, as one naming no `kind` is;
   one naming a team the campaign does not hold is refused. An actor naming
   neither is answered about its `kind`, as today. An accepted one folds
   the team with the actor.
5. **Only the DM changes an actor's team.** A DM's or an agent's
   `set_actor_team` naming an actor and a team the campaign holds appends
   one `ActorTeamChanged`, and the fold holds the new team. A player's and
   a spectator's are refused as unauthorized. Refused for anyone: an actor
   or a team the campaign does not hold, and the team the actor is on.
6. **An adventure states teams, stances and each actor's team.** An
   adventure's manifest lists its teams and one stance for every pair of
   them, and each actor file names a team the manifest lists. Refused at
   load, naming the file and the field: an actor naming no team or an
   unlisted one, a duplicate team id, a pair with no stance or with two, a
   stance naming an unlisted team or a team with itself, an unknown stance
   word. The format's version stays `"1"`.
7. **Loading an adventure adds its teams.** `load_adventure` appends, before
   the actors that name them, a `TeamAdded` for each of the adventure's
   teams the campaign does not hold, each with its stance toward every team
   held when it is added. A team the campaign already holds by that id and
   name is the same team and is not added again, and two such teams keep the
   stance the campaign has for them, regardless of the adventure's.
   Refused, appending nothing: a team held by that id under another name;
   and a load in which a team to be added has no stance toward a team the
   campaign holds, because the adventure does not list that team. The
   refusal names the two teams, and its remedy is the DM's `add_team` of
   the adventure's team, by the adventure's id and name, before the load.
8. **The DM and the agent are sent all of it.** The world log holds every
   team, stance and actor's team, and a DM's and an agent's frame equals
   the log's.
9. **A character log is sent a team only as its own.** A character log is
   one party member's (`eyesOf` in `internal/campaign/fanout.go`); call
   that actor's team, as the world holds it after the event a frame is
   written for, the log's team. Every frame that carries an actor to a character log
   carries the actor's team when it is the log's team and no team when it
   is not: an unseen party member at an opening, a party member in sight,
   whose sheet is otherwise sent whole, and a creature in sight. A
   character log is sent no `TeamAdded` and no `StanceChanged`, at an
   opening, at a resume or at any other time.
10. **A change of team reaches a character log by sight.** When an actor
    the log holds joins or leaves the log's team, the log is sent an
    `ActorTeamChanged` naming the actor and the log's team, or naming the
    actor and no team: at once when the actor is in sight, and otherwise
    when it next comes into sight. When the log's own actor changes team,
    the log is sent that change at once, and each other actor it holds is
    brought to the new team's membership the same way, in sight at once and
    out of sight on sight. A log that resumes, or is rebuilt after a
    restart, is brought to the present by the same frames. Until an actor
    is seen again the log keeps what it was last sent of it.
11. **The DM's window shows and sets them.** A DM's or an agent's window
    lists the teams and the stance of each pair, names each actor's team
    where it lists actors, and offers add team, set stance and set an
    actor's team. A player's and a spectator's window draws a log that
    carries teams exactly as it draws the same log with every team
    removed: the Story, the Events panel, the board and the panel.
12. **The aim question is unchanged.** The tests VTT-1224 and VTT-1225
    name pass unedited.
13. **Every shipped actor states a team.** Every actor file under
    `adventures/`, every `add_actor` in `scenarios/`, in `client/e2e/` and
    in each ruleset's `guide.md` names a team, and every adventure lists
    its teams and stances.
14. **The gate.** `task check` is green; `check:breaking` reports no
    breaking change.

Still refused afterwards, as today: every refusal `add_actor`,
`grant_actor_control` and `load_adventure` answer now, with the same words.

## Rules this puts on the system

Stated in their own words; ids are allocated after sign-off.

- The fold holds a team under the id and the name its `TeamAdded` gave it.
- A `TeamAdded` for an id the fold holds is refused.
- A `TeamAdded` with an empty or over-long id or name is refused.
- A `TeamAdded` that leaves a held team without a stance is refused.
- A `TeamAdded` naming a stance toward a team the fold does not hold is
  refused.
- A stance holds for a pair of teams whichever of the two is named first.
- An accepted `StanceChanged` replaces the stance of the pair it names.
- `add_actor` is refused for an actor that names no team.
- `add_actor` is refused for a team the campaign does not hold.
- `set_actor_team` is refused for a team the campaign does not hold.
- `add_team` is a DM's and an agent's alone.
- `set_stance` is a DM's and an agent's alone.
- `set_actor_team` is a DM's and an agent's alone.
- An adventure whose actor names no team, or one its manifest does not
  list, does not load.
- An adventure that leaves a pair of its teams without exactly one stance
  does not load.
- A loaded adventure's teams precede its actors in the batch.
- A load that would leave two held teams without a stance appends nothing.
- A load naming a held team's id under another name appends nothing.
- A character log is sent no `TeamAdded`.
- A character log is sent no `StanceChanged`.
- A frame carrying an actor to a character log carries the actor's team
  when it is the log's team.
- A frame carrying an actor to a character log carries no team that is not
  the log's team.
- A character log is told at once when an actor in its sight joins or
  leaves its team.
- A character log is told on sight of a change of team it did not see.
- A DM's and an agent's frame of a team, a stance and an actor's team
  equals the world log's.
- A player's or a spectator's window draws nothing of a team.

The refusals items 1, 2, 5, 6 and 7 list beyond these, the fold of an
actor's team, and the DM's window are sorted into rules, or refused as
rules, at the requirements step after sign-off.

## What it touches

In the order it must change.

1. `contract/vtt/v1/events.proto`, `contract/vtt/v1/commands.proto`, and
   what `task generate:contract` writes from them (`contract/gen/`,
   `cmd/vtt/tools.json`); `tools/toolgen/main.go` and
   `contract/testdata/expected_tools.json`; `contract/roundtrip_test.go`
   and `contract/events.test.ts`. The `ActorKind` comment in
   `events.proto` that foresees "a neutral" as a kind loses that example.
2. `internal/engine/state.go`, `internal/engine/apply.go`;
   `.semgrep/event-sourcing.yml`, which lists the state's maps that only
   the fold may write.
3. `internal/gateway/authz.go`, `internal/gateway/convert.go`,
   `internal/gateway/server.go`, `internal/gateway/add_actor_validate.go`,
   and a new file there for the three commands' form checks.
4. `internal/adventure/format.go`, `load.go`, `compile.go`;
   `internal/adventure/conformance/conformance.go`;
   `internal/gateway/adventure.go`.
5. `internal/perceive/projection.go`; `internal/campaign/fanout.go`.
6. `internal/mcp` (`server.go`, the tool registrations and their tests);
   `internal/harness/soak.go`, `internal/harness/engine.go`,
   `internal/harness/scenario.go`, `internal/eventgen/model.go`.
7. `client/src/state.ts`, `fold.ts`, `commands.ts`, `view/dm.ts`,
   `view/spectator.ts`, `view/feed.ts`; `cmd/vtt/webdist`;
   `client/test/command-surface.test.ts`.
8. Data: `adventures/*/adventure.json` and `adventures/*/actors/*.json`
   with their `goldens/`; `scenarios/*.json` and `scenarios/goldens/*`,
   its `README.md` among them;
   `internal/adventure/testdata/` and
   `internal/adventure/conformance/testdata/`; `contract/testdata/`;
   `rulesets/dnd45e-minimal/guide.md` and `rulesets/tavern-brawl/guide.md`;
   the `client/e2e/*.spec.ts` and `cmd/vtt/*_e2e_test.go` that issue
   `add_actor`.
9. Every existing test that issues `add_actor` through the gateway: item 4
   refuses each until its campaign holds a team and its actor names it.

This crosses more than two components and far more than ten files. The
owner's choice is one ticket; the plan lands it as two code commits, teams
and stances first, then the actor's team, each reviewed on its own.

## Specifications this moves

- `docs/specifications/007-the-wire-contract.md`
- `docs/specifications/013-authorization.md`
- `docs/specifications/016-the-projection.md`
- `docs/specifications/018-the-fold-bounds-free-text-in-bytes.md`
- `docs/specifications/021-each-party-member-keeps-its-own-log.md`
- `docs/specifications/022-a-client-holds-one-log.md`
- New: a team, an actor's team and the stance of two teams: what the
  campaign holds, who sets them, what an adventure states and what replaces
  ADR-012 §15's "no neutral parties".

## What could not be established

- No specification owns the adventure format; the ticket
  `docs/superpowers/specs/2026-07-26-adventure-format-design.md` is the
  only whole account. The new specification states what an adventure says
  of teams and does not become the format's record.
- Whether a player should be told their own team's name. This ticket sends
  the id on the actors that are on it and no name, since a player's window
  draws nothing of a team yet.
- A party member in sight that carries no team, among companions that carry
  the log's, reads on the wire as "not on my team". So an infiltrator is
  hidden only while the DM keeps it on the party's team, and the moment the
  DM changes it, a log that sees it is told. Hiding the change is the DM's,
  by not making it until the story shows it.
- A player whose own character changes team is sent the change and their
  window draws nothing of it; the DM's story carries it.
