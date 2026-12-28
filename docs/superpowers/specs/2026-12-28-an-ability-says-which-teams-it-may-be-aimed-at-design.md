# An ability says which teams it may be aimed at

## The problem

A campaign holds teams, each actor is on one, and each two teams stand to
each other as enemies, as neutral or as allied (SPEC-030). No rule of play
reads any of it. An ability's targeting (`Targeting` in `internal/rules/format.go`)
holds a range and a largest number of targets, and `rules.Resolve` accepts
any folded actor within that range: a healing word lands on the goblin and a
sword stroke on the friend beside you, and no ruleset can say otherwise.

The one place that tells friend from foe today is the client. `sendAimed` in
`client/src/view/player.ts` asks a player "really?" before a use aimed at a
party member's actor other than the acting one (VTT-1224), whatever the
ability and whatever team either is on. So a healing word asks, a stroke at
an NPC on the player's own team does not, and a stroke at a player character
who has been turned against the party does.

This is the second half of ADR-012 section 15, "the rules engine reads group,
ally and enemy and never writes them", under the owner's rulings of
2026-12-28:

1. An ability lists which of four relations it may be aimed at: its user's
   own team, a team allied to it, a neutral one, an enemy one. Whether aim
   is sorted by team at all is the ruleset's to say, once, in its manifest
   (the owner, 2026-12-28, at the plan's sign-off: many rule systems make no
   such distinction). In a ruleset that says so every ability states the
   list and nothing is assumed; in one that does not, no ability states one,
   no use is judged by team and no player is asked.
2. A player's use is judged only by what the player can know: whether the
   target is on the acting actor's own team or not. An ability that may be
   aimed at any team other than its user's own goes through against every
   actor outside that team, and the DM rules the rest at the table. A DM's
   and an agent's use is judged in full.
3. A player is asked before a use when its target is on the acting actor's
   own team and the ability may also be aimed at an enemy. An ability that
   may not be aimed at an enemy asks nothing. This replaces the question
   about another party member.

Ruling 2 is what keeps SPEC-030's promise: a player learns of no team but
their own, and a refusal that said "not the merchant" would tell them the
merchant is no enemy.

MapTool was read first (CLAUDE.md rule 9). It has no teams and restricts no
target: a macro acts on whatever tokens are selected or impersonated, and
friend and foe is a convention of each framework's macros. Nothing to borrow.

## Done looks like

Each item is a test that does not exist today or a refusal that is not made
today, except item 10, which is the gate.

1. **A ruleset says whether aim is sorted by team, and then every ability
   says how.** A manifest may carry `aim_by_team`, true or false; one that
   carries none says the same as false. In a ruleset whose manifest says
   true, an ability file carries `aim_at`, a list of one or more of
   `own_team`, `allied`, `neutral` and `enemy`, each at most once, and a
   ruleset holding an ability with no `aim_at`, an empty one, an unknown
   word or a repeated word does not load. In a ruleset whose manifest does
   not say true, a ruleset holding an ability with an `aim_at` does not
   load. Each refusal names the file and the field. The compiled ability
   holds the list, and the conformance dump of a compiled ability writes it
   when there is one.
2. **A ruleset that does not sort aim by team is judged by none.** Under
   such a ruleset a `use_ability` is answered as it is today whatever the
   teams of the two actors and whoever issues it, a player's panel offers
   every token in reach, and a player is asked nothing before a use.
   Items 4 to 9 are of a ruleset that sorts aim by team.
3. **The relation of a use to its target.** The acting actor is of its own
   team to itself, on a team or on none. Two actors on one team are of their
   own team to each other. Two actors on two teams stand as those teams'
   stance. An actor on no team has no relation to any other actor.
4. **A DM's and an agent's use is judged in full.** A `use_ability` issued
   by a DM or an agent is refused, appending nothing, when a target's
   relation to the acting actor is not in the ability's list, and when a
   target has no relation to it. The refusal names the ability, the target
   and, for two teams, both teams and their stance; for no relation, the
   actor that is on no team.
5. **A player's use is judged by own team or not.** A player's
   `use_ability` is refused, appending nothing, when the target is of the
   acting actor's own team and the list lacks `own_team`, and when the
   target is not of that team and the list holds `own_team` alone. Every
   other use passes this check, whatever the stance of the two teams and
   whether or not the target is on a team. The refusal names the ability
   and says "your own team" or "outside your own team"; it names no team,
   no stance and no target.
6. **The check comes after sight.** A player's use at a target that the
   eyes judging the player's moves do not see is answered as it is today, as
   naming no actor, whatever the ability's list.
7. **A ruleset's reader is told.** The ruleset route's answer, and the
   `get_ruleset` tool's, carry `aimByTeam` for the ruleset, true or false,
   and `aimAt` for each ability of a ruleset that sorts aim by team.
8. **A player is offered only targets the check would pass.** A player's
   panel draws a target button, and the board the reach mark, for a token in
   reach only when its actor is the acting one or of its own team and the
   armed ability's list holds `own_team`, or is neither and the list holds
   more than `own_team`. A DM's and an agent's window is unchanged.
9. **The question follows the team and the ability.** In a player's window
   a use aimed at an actor other than the acting one that the window holds
   on the acting actor's team, with an ability whose list holds `enemy`,
   asks one question naming the ability and the target before anything is
   sent; every other use is sent with no question. The tests VTT-1224 and
   VTT-1225 name are rewritten to this and keep what they held of the
   question's wording, its "no" and its "yes". VTT-1224, VTT-1225 and
   VTT-1233, which cites the first, are withdrawn and succeeded, and so are
   VTT-1125 and VTT-1294, which item 8 makes false as worded.
10. **The gate.** `task check` is green.

Both shipped rulesets sort aim by team, and their abilities state a list:
in `dnd45e-minimal`, `rally` `own_team` and `allied`, and each attack `enemy`
and `neutral`; in `tavern-brawl`, `sober-up` `own_team` and `allied`, and
`fists`, `chair-swing` and `splash-of-water` all four, a brawl being among
friends.

Still refused afterwards, as today, with the same words: every refusal
`use_ability` answers now.

## Rules this puts on the system

Stated in their own words; ids are allocated after sign-off.

- A ruleset that sorts aim by team and whose ability states no relation it
  may be aimed at does not load.
- A ruleset whose ability names an unknown relation, or one twice, does not
  load.
- A ruleset that does not sort aim by team and whose ability states a
  relation does not load.
- Under a ruleset that does not sort aim by team no use is refused for a
  team or a stance.
- Under a ruleset that does not sort aim by team a player is asked nothing
  before a use.
- A DM's or an agent's use at a target whose relation is not in the
  ability's list appends nothing.
- A DM's or an agent's use at a target with no relation to the acting actor
  appends nothing.
- A player's use at a target of the acting actor's own team, with an ability
  that may not be aimed at its own team, appends nothing.
- A player's use at a target outside the acting actor's own team, with an
  ability that may be aimed at its own team alone, appends nothing.
- A player's use is never refused for the stance of two teams.
- The refusal of a player's use by team names no team, no stance and no
  target.
- The ruleset route answers whether the ruleset sorts aim by team, and each
  ability's list when it does.
- A player's panel offers no target the check would refuse.
- A player is asked before a use at another actor of the acting actor's own
  team with an ability that may be aimed at an enemy.
- A player is asked nothing before any other use.

## What it touches

In this order: the ruleset format and its compiler; the check; the gateway;
the read surface; the client; the shipped data.

- `internal/rules/format.go`, `internal/rules/load.go`,
  `internal/rules/compile.go`, `internal/rules/schema/ability.schema.json`,
  `internal/rules/schema/ruleset.schema.json`
- `internal/rules/conformance/conformance.go` and the compiled goldens under
  `rulesets/` and `internal/rules/conformance/testdata/`
- a new file in `internal/rules` for the relation and the check
- `internal/gateway/ruleset.go` (`handleUseAbility`),
  `internal/gateway/metadata.go` (`abilityJSON`)
- `internal/mcp/ruleset_tool.go`, `tools/toolgen/main.go` (the `use_ability`
  description) and `contract/testdata/expected_tools.json`
- `client/src/metadata.ts`, `client/src/player.ts` (`armedAim`),
  `client/src/view/player.ts`, and the rebuilt `cmd/vtt/webdist`
- both `rulesets/*/ruleset.json` and every `abilities/*.json` under
  `rulesets/`; the test data of `internal/rules` states nothing and is
  unchanged, but for the new fixtures of item 1
- `scenarios/goblin-fight.json`, `client/e2e/conditions.spec.ts` and the Go
  fixtures that use a shipped attack between actors on one team, which gain
  an enemy team
- `rulesets/dnd45e-minimal/guide.md`, `rulesets/tavern-brawl/guide.md`

The list crosses more than two components. It is kept as one ticket: the
format's field is unread without the check, the check unreachable without
the gateway, and the question in the client is the third ruling.

## Specifications this moves

- `docs/specifications/013-authorization.md`
- `docs/specifications/012-the-read-surface.md`
- `docs/specifications/022-a-client-holds-one-log.md`
- `docs/specifications/024-a-ruleset-declares-its-properties.md`
- `docs/specifications/030-every-actor-is-on-a-team-and-each-two-teams-have-a-stated-stance.md`
- New: whom an ability may be aimed at, by team: what a ruleset states, how
  a use is judged for a DM and for a player, and what a player is asked.

## What could not be established

- Whether an ability with several targets needs a relation per target. No
  shipped ability names more than one kind of target; each target is judged
  by the one list.
- Areas, "each enemy in the burst", read the same relation and are step 2's
  forms, not this ticket's.
- The alpha campaign's actors are on no team. Until its DM sets teams, a DM's
  and an agent's use there is refused by item 4, and a player's passes item
  5 as outside the own team.
