# SPEC-031: An ability says which teams it may be aimed at, when its ruleset sorts aim by team

## Status

Accepted. Implemented by `internal/rules/format.go` (`Ruleset.AimByTeam`,
`Targeting.AimAt`), `internal/rules/load.go` (`loadAimAt`),
`internal/rules/aim.go` (`Relation`, `RelationOf`, `AimFault`),
`internal/rules/schema/ruleset.schema.json` and `ability.schema.json`,
`internal/rules/conformance/conformance.go` (`targetingDump`),
`internal/gateway/ruleset.go` (`handleUseAbility`),
`internal/gateway/metadata.go` (`rulesetJSON.AimByTeam`, `abilityJSON.AimAt`)
and, in the client, `client/src/metadata.ts` (`Relation`, `Ability.aimAt`).
`compiler.ability` in `internal/rules/procedure.go` carries the list into
the compiled targeting, and `internal/mcp/ruleset_tool.go` and
`tools/toolgen/main.go` hold the tools' descriptions. Teams and stances are
SPEC-030's; what a ruleset file holds is SPEC-024's, and an ability file's
`targeting` and `procedure` SPEC-032's; who may issue `use_ability`, and the sight
gate a player's use passes first, are SPEC-013's; what the ruleset route
answers is SPEC-012's; the windows are SPEC-022's.
Pinned by `internal/rules/aim_at_test.go`, `internal/rules/aim_test.go`,
`internal/rules/conformance/aim_at_test.go`, `internal/gateway/aim_test.go`
and the `qa_aim_by_team_test.go` beside each.

## Principles served

13, 16, 20, 23, 25 and 35. Whether aim is sorted by team at all is the
ruleset's to say (23), and a ruleset that says so is refused whole when an
ability states no list (25). A refusal is in the table's words (13). A
player is judged, and told, only by what their one character knows, its own
team, and what would show another team's stance is not shown (16, 20).
The route answers the rule to every reader, and the list of each ability
that reader is served (35).

## How it works

**The ruleset chooses.** A ruleset's manifest may say `"aim_by_team":
true`; `false`, or no such field, means it does not sort aim by team.
`Ruleset.AimByTeam` holds the answer.

**The list.** Under a ruleset that sorts aim by team every ability file
states `aim_at`: one or more of `own_team`, `allied`, `neutral` and `enemy`,
each once. `loadAimAt` refuses a ruleset where an ability's list is absent
or empty, names another word, or names one twice. Under a ruleset that does
not, `loadAimAt` refuses any `aim_at`, an empty one included; a `null` reads as
absent under either. Every refusal
names the file and the field. `Targeting.AimAt` holds the list in the one
order above whatever order the file wrote, and is empty without the rule.
The conformance dump writes it when it is not empty. The schema describes
the field's shape; that the manifest decides whether it must be there is the
loader's alone.

**The relation.** `RelationOf` answers how a target stands to the acting
actor in the world's fold: `own_team` for the acting actor itself, whatever
team it is on or none, and for another actor on its team; otherwise
`allied`, `neutral` or `enemy`, as `State.Stance` answers for the two teams.
An acting actor on no team has no relation to any other actor, and neither
has a target on none.

**The check.** `handleUseAbility` calls `AimFault` after the sheet's check
and before the resolver, with the world's fold. It answers nothing under a
ruleset that does not sort aim by team, for an ability the ruleset does not
hold, or for an acting actor the fold does not hold. It passes over a target
the fold does not hold, which the resolver refuses when no other target is
refused here. It
judges each target by the ability's one list and answers the first refused.
A refused use appends nothing.

A DM's and an agent's use is judged in full: the target's relation must be
in the list, and a target with no relation is refused. The refusal says how
the two stand: that the target is the one using it, that one of them, named,
is on no team (the acting one when both are), that both are on a team,
named, or how the two teams, named, stand.

A player's use is judged only by whether the target is of the acting actor's
own team. At the own team it is refused when the list lacks `own_team`:
"<Ability> may not be aimed at your own team." Outside it, it is refused
when the list holds `own_team` alone: "<Ability> may not be aimed outside
your own team." Otherwise it passes, whatever the two teams' stance and
whether or not the target is on a team. The two sentences name no target and
no team.

A player's use at a target the eyes judging their moves do not see never
reaches the check: SPEC-013's sight gate answers it first, as a target id
that names no actor (VTT-1307).

**An actor chosen by a question.** A `target` input states its own `aim_at`
under a ruleset that sorts aim by team, held by `loadAimAt` as an ability's is.
Whom it offers is judged by the same two rules: the relation for the DM and a
creature, the own team alone for a player's character of the caster's team. A
player's character of another team is offered every actor in reach it perceives
and its player refused none for a team, since a name left out would tell how
that team stands to the caster's (VTT-1469, VTT-1470, SPEC-035). What the DM or
the agent replies is accepted by the relation, whoever is asked.

**The read surface.** The ruleset route answers `aimByTeam`, true or false,
and `aimAt` for each ability it answers under a ruleset that sorts aim by
team (VTT-1308); no ability answers one otherwise. The `get_ruleset` tool hands
that on, and the
`use_ability` tool's description says how each role's use is judged.

**The windows.** The client holds no `aimByTeam`; it goes by whether the
armed ability holds an `aimAt`. What a player's window offers and asks by it
is SPEC-022's: the target buttons, reach marks and click leave out the
tokens the player's check would refuse, and the question before a use
follows the own team and whether the list holds `enemy`.

**The shipped rulesets.** Both sort aim by team. Their guides list each
ability's relations under "Whom an ability may be aimed at".

## Consequences

- A ruleset either sorts aim by team for every ability or for none. A
  ruleset that wants an ability aimed at anyone on a team gives it all four
  relations; a DM's or an agent's use between two actors is still refused
  while either is on no team.
- A player cannot learn another team's stance from a refusal or from a use
  that passes: both depend on the own team alone. Whether a creature outside
  the own team was fair game is the DM's to rule at the table.
- A player's window does show which actors in sight it holds on the acting
  actor's team, by which buttons an armed ability draws and by the question
  before a use. Moving a
  player's character onto a team other actors are on shows that player those
  actors.
- Under a sorting ruleset a DM's or an agent's use between two actors is
  refused while either is on no team, until `set_actor_team` puts it on one.
  A log whose actors were added naming no team needs its teams set before
  such a use.
- A new relation is a new `Relation` constant that `RelationOf` answers, and
  a new word in `relationOrder`, `relationWords`, `ability.schema.json`'s
  `enum`, `fullFault`'s words and the client's `Relation`.
- A change to which uses a shipped ruleset accepts moves its version, which
  a log names (SPEC-026).

## Requirements

VTT-1297, VTT-1298, VTT-1299, VTT-1300, VTT-1301, VTT-1302, VTT-1303, VTT-1304,
VTT-1305, VTT-1306, VTT-1307, VTT-1308, VTT-1315, VTT-1316, VTT-1469, VTT-1470.
