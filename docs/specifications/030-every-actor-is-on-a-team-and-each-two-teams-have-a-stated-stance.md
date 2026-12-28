# SPEC-030: Every actor is on a team, and each two teams have a stated stance

## Status

Accepted. Implemented by `contract/vtt/v1` (`Stance`, `TeamStance`,
`TeamAdded`, `StanceChanged`, `ActorTeamChanged`, `Actor.team_id`, `AddTeam`,
`SetStance`, `SetActorTeam`), `internal/engine/state.go` (`Team`,
`State.Teams`, `State.Stance`), `internal/engine/apply.go` (`addTeam`,
`IsStance`, and `Apply`'s arms for `StanceChanged` and `ActorTeamChanged`),
`internal/gateway/team.go` (`teamRefusal`, `addTeamFault`, `setStanceFault`,
`setActorTeamFault`), `internal/gateway/add_actor_validate.go`
(`validateAddActor`), `internal/adventure/format.go` (`Team`,
`Adventure.Teams`, `Adventure.Stance`, `AdventureActor`),
`internal/adventure/load.go` (`manifestTeams`, `actorTeamFault`,
`stanceWords`, `pairOf`), `internal/adventure/compile.go` (`teamsToAdd`) and
the client's fold in `client/src/fold.ts`. The messages are SPEC-007's; who
may issue the three commands is SPEC-013's; what a character log is sent of
a team is SPEC-016's and SPEC-021's; the bounds of an id and a name are
SPEC-018's; the windows are SPEC-022's. Pinned by
`internal/engine/team_test.go`, `internal/gateway/team_test.go`,
`internal/gateway/team_adventure_test.go`, `internal/adventure/team_test.go`,
`internal/adventure/conformance/team_dump_test.go`,
`internal/harness/corpus_actor_team_test.go` and
`client/test/fold-teams.test.ts`.

One rule of play reads a team and a stance: under a ruleset that sorts aim
by team, a use of an ability is judged by how its target stands to the
acting actor (SPEC-031). The projection reads an actor's
team to decide what a log is sent (SPEC-016), the commands, a load and
the console read teams and stances to refuse, add and show them, and a
player's window reads an actor's team to offer targets and ask before a use
(SPEC-022).

## Principles served

4, 7, 13, 16 and 19. A team event is judged by the one fold against the
record before it (4); the three commands are judged per issue (7) and refused
in words that name a team by its name, or by the id typed when the campaign
holds none by it (13); a player learns of teams through their one character
and only that character's own (16), and what cannot be shown as the
character's own is not shown (19).

## How it works

**What the campaign holds.** `State.Teams` maps a team's id to its name and
its stance toward every other team held. A stance is enemy, neutral or
allied. It belongs to the pair: `addTeam` and the `StanceChanged` arm write
it under both teams, and `State.Stance(a, b)` answers the same for either
order. A team is its id; two teams may share a name. Nothing removes or
renames a team.

**Every pair has a stance, and it is stated.** A `TeamAdded` names a stance
toward each team already held, and `addTeam` refuses one that leaves a held
team out, names a team not held, names one team twice, or names the
unspecified stance. The first team of a campaign names none. There is no
stance a pair has by default. A `StanceChanged` names two different held
teams and a stance, and replaces the pair's.

**An actor's team.** `Actor.team_id` names it. The fold stores what an
`ActorAdded` or an `ActorTeamChanged` names and checks nothing about the
team: a character log folds through the same `engine.Apply`, holds no teams
(SPEC-016), and is sent actors whose team is withheld. `Apply` refuses an
`ActorTeamChanged` only for an actor it does not hold.

**The commands.** `add_team`, `set_stance` and `set_actor_team` are the DM's
and the agent's (SPEC-013). `teamRefusal` runs after authorization and
before anything is appended, and answers in plain words what the fold would
refuse and these that the fold accepts: a `set_stance` to the stance the
pair has; a `set_actor_team` naming no team, a team the campaign does not
hold, or the team the actor is on; and an `add_actor` naming a team the
campaign does not hold, one with no actor id left to the fold's refusal of
the id. `validateAddActor` refuses an `add_actor` naming no team, after its
question about `kind`, so an actor naming neither is answered about its kind.
A refused command appends nothing. A DM's and an agent's seat is sent each
`TeamAdded`, `StanceChanged` and `ActorTeamChanged` as the world's log holds
it (VTT-1293); a player's and a spectator's is sent what SPEC-016 gives a
character log.

**An adventure.** Its manifest lists `teams`, each an `id` and a `name`, and
`stances`, each a `between` of two listed teams and a `stance` of `enemy`,
`neutral` or `allied`. `manifestTeams` refuses a duplicate id, an id or name
that is empty or past SPEC-018's bounds, a `between` that is not two
different listed teams, an unknown word, and a pair with no stance or with
two. Teams are held in the manifest's order, stances by pair. Each actor file
names its `team`; `loadActors` refuses a missing or unlisted one
(`actorTeamFault`), asking the kind first and the sheet after. The refusal
names the file and the field, and the teams the adventure lists.

**Loading one.** `teamsToAdd` puts, ahead of the actors, a `TeamAdded` for
each of the adventure's teams the campaign does not hold, in manifest order,
each naming its stance toward every team held by then. A team held under the
same id and name is the same team and is not added; two such teams keep the
campaign's stance. The load is refused, appending nothing, when a team is
held under that id by another name, and when a team to be added has no
stance toward a held team because the adventure does not list that team. The
second refusal names both teams; the DM's `add_team` of the adventure's
team, by its id and name, before the load is the remedy.

## Consequences

- A campaign that holds no team accepts no `add_actor` until an `add_team` or
  a load gives it one. A log whose actors name no team folds, its actors on
  no team.
- A load that must add a team is refused while the campaign holds a team the
  adventure does not list, until the DM or the agent has added the
  adventure's teams with stances toward the held ones.
- Whatever adds an actor through `add_actor` adds a team first, unless the
  campaign holds one.
- Code that needs to know how two actors stand reads `State.Stance` of their
  teams from the world's fold, or `rules.RelationOf`, which also answers for
  one actor, one team and no team (SPEC-031). A character log's fold cannot
  answer it, and a
  client other than the DM's and the agent's cannot either.
- A new stance is a contract change and a new value in `IsStance`,
  `stanceWords`, `setStanceFault`'s words, and the client's `isStance` in
  `fold.ts`, `STANCE_WORDS` in `naming.ts` and `STANCES` in `dm.ts`.

## Requirements

VTT-1252, VTT-1253, VTT-1254, VTT-1255, VTT-1256, VTT-1257, VTT-1258,
VTT-1259, VTT-1260, VTT-1261, VTT-1262, VTT-1263, VTT-1264, VTT-1265,
VTT-1266, VTT-1267, VTT-1268, VTT-1269, VTT-1270, VTT-1271, VTT-1272,
VTT-1273, VTT-1274, VTT-1275, VTT-1276, VTT-1277, VTT-1278, VTT-1279,
VTT-1280, VTT-1281, VTT-1282, VTT-1283, VTT-1284, VTT-1285, VTT-1293.
