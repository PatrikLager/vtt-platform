# An ability says which teams it may be aimed at — report

Ticket: `docs/superpowers/specs/2026-12-28-an-ability-says-which-teams-it-may-be-aimed-at-design.md`.
Plan: `docs/superpowers/plans/2026-12-28-an-ability-says-which-teams-it-may-be-aimed-at.md`.
Branch `feat/aim-by-team` from main `010142b`. The work is two commits:
`a6740a7`, which holds the ticket, the plan, the register rows and the code,
and `50787d6`, which re-points one mutation adjudication (see Deviations).
`50787d6` is the last code commit, and every code reference below is to it.

The work is ADR-012's section 15, the second of its two tickets: the first
gave every actor a team and each two teams a stance, and this one is the
first rule of play that reads them.

MapTool was read first (CLAUDE.md rule 9). It has no teams and restricts no
target, so nothing was borrowed; the ticket records that.

## Done looks like

The ticket's items, in its numbering.

1. **A ruleset says whether it sorts aim by team, and then every ability
   states its list.** `[x]`
   `internal/rules/aim_at_test.go#TestAnAbilityStatingNoRelationIsRefusedUnderARulesetThatSortsAimByTeam`,
   `#TestAnAbilityNamingAnUnknownOrARepeatedRelationIsRefused`,
   `#TestAnAbilityStatingARelationIsRefusedUnderARulesetThatDoesNotSortAimByTeam`,
   `#TestARulesetThatDoesNotSortAimByTeamLoadsWithNoAbilityHoldingARelation`,
   `#TestAnAbilityKeepsItsRelationsInOneOrderWhateverOrderItWroteThem`,
   `#TestTheSchemasDescribeAimByTeamAndAimAt`; the dump,
   `internal/rules/conformance/aim_at_test.go#TestTheDumpOfACompiledAbilityWritesTheRelationsItMayBeAimedAt`.
   VTT-1297 to VTT-1299, VTT-1315, VTT-1316.
2. **A ruleset that does not sort aim by team is judged by none.** `[x]`
   `internal/rules/aim_test.go#TestNoUseIsJudgedByTeamUnderARulesetThatDoesNotSortAimByTeam`,
   `internal/gateway/aim_test.go#TestNoRolesUseIsJudgedByTeamUnderARulesetThatDoesNotSortAimByTeam`;
   in the window,
   `client/test/aim-by-team.test.ts#a player is offered, by button, by mark and by click alike, only the tokens the check by own team would pass`
   and
   `#a player is asked nothing about the acting actor, an actor outside the own team, or an ability that lacks enemy or has no list`,
   each of which holds an ability with no list. VTT-1300.
3. **The relation of a use to its target.** `[x]`
   `internal/rules/aim_test.go#TestTheRelationOfAUseToItsTarget`.
4. **A DM's and an agent's use is judged in full.** `[x]`
   `internal/rules/aim_test.go#TestAUseJudgedInFullIsRefusedOutsideTheAbilitysRelations`,
   `internal/gateway/aim_test.go#TestADMsAndAnAgentsUseIsJudgedByTheRelationOfItsTarget`.
   VTT-1301 to VTT-1303.
5. **A player's use is judged by own team or not.** `[x]`
   `internal/rules/aim_test.go#TestAUseJudgedByOwnTeamAloneIsRefusedOnlyForOwnTeamOrNot`,
   `internal/gateway/aim_test.go#TestAPlayersUseIsJudgedOnlyByWhetherItsTargetIsOfTheOwnTeam`.
   VTT-1304 to VTT-1306.
6. **The check comes after sight.** `[~]` The item said "a target the acting
   actor does not see", whoever issues the use. That was false for a DM and
   an agent, whose uses no sight gate judges, and it named the wrong eyes.
   It now reads: a player's use at a target that the eyes judging the
   player's moves do not see is answered as naming no actor.
   `internal/gateway/aim_test.go#TestAUseIsJudgedByTeamAfterSightAndAfterTheSheet`.
   VTT-1307.
7. **A ruleset's reader is told.** `[x]`
   `internal/gateway/aim_test.go#TestTheRulesetRouteAnswersWhetherAimIsSortedByTeamAndEachAbilitysRelations`.
   The `get_ruleset` tool hands the route's answer on unread, and its
   description is `getRulesetDescription` in `internal/mcp/ruleset_tool.go`.
   VTT-1308.
8. **A player is offered only targets the check would pass.** `[x]`
   `client/test/aim-by-team.test.ts#a player is offered, by button, by mark and by click alike, only the tokens the check by own team would pass`,
   `#a player whose armed ability passes no token in reach is drawn the heading and no target button`,
   `#a DM's and an agent's window offers every token in reach whatever the armed ability's list`,
   `#the window holds as of the own team the acting actor, and an actor of the acting actor's named team`,
   `#a use at the own team needs own_team, a use outside it any other relation, and an ability with no list passes both`.
   VTT-1309.
9. **The question follows the team and the ability.** `[x]`
   `client/test/aim-by-team.test.ts#a player is asked before a use at another actor of the own team, party member or not, with an ability that may be aimed at an enemy`
   and
   `#a player is asked nothing about the acting actor, an actor outside the own team, or an ability that lacks enemy or has no list`;
   the tests VTT-1224 and VTT-1225 named, and those that cited them, keep
   their files, in
   `client/test/aim-by-click.test.ts`, `qa-aim-by-click.test.ts`,
   `app.test.ts`, `qa-ability-target.test.ts` and `qa-switch.test.ts`, and
   cite the new rows. VTT-1310 to VTT-1312.
10. **The gate.** `[x]` `task check` is green on `50787d6`. The browser
    tests, which the gate does not run, pass on the same tree (`task e2e`).

## What the rules became

| The ticket's rule | Became |
|---|---|
| A sorting ruleset whose ability states no relation does not load | VTT-1297 |
| An unknown relation, or one twice, does not load | VTT-1298 |
| A ruleset that does not sort, whose ability states a relation, does not load | VTT-1299 |
| Without the rule no use is refused for a team or a stance | VTT-1300 |
| Without the rule a player is asked nothing | Folded into VTT-1311, whose "an ability that has none" is this rule. |
| A DM's or an agent's use outside the list appends nothing | VTT-1301 |
| A DM's or an agent's use with no relation appends nothing | VTT-1302 |
| A player's use at the own team, list without it, appends nothing | VTT-1304 |
| A player's use outside, list of own team alone, appends nothing | VTT-1305 |
| A player's use is never refused for a stance | VTT-1306 |
| A player's refusal names no team, no stance and no target | Refused as a row of its own: VTT-1304 and VTT-1305 state the two sentences whole, and a sentence compared whole names nothing else. |
| The route answers the rule and each list | VTT-1308 |
| A player's panel offers no target the check would refuse | VTT-1309 |
| A player is asked before a use at the own team with an ability that may be aimed at an enemy | VTT-1310 |
| A player is asked nothing before any other use | VTT-1311 |

Rows the sort added: VTT-1303, the acting actor is of its own team whatever
team it is on; VTT-1307, item 6; VTT-1312, the press that sends, which
succeeds VTT-1233. Rows the reading review added: VTT-1315, the one order of
a compiled list, and VTT-1316, the dump; and VTT-1313 and VTT-1314, which
succeed the two further rows it found false.

The sort refused: `RelationOf` and the compiled field as rows of their own
(how, not what; the review later asked for the order and the dump, which are
observable, and they got rows); "the panel and the marks agree" (VTT-1226
stands and says it); the gate.

Five rows are withdrawn, each marked in the register with its reason and its
successor: VTT-1224 by VTT-1310, VTT-1225 by VTT-1311, VTT-1233 by VTT-1312,
VTT-1125 by VTT-1313 and VTT-1294 by VTT-1314.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| Every ability of every ruleset states its list, and a ruleset where one does not fails to load. | The ruleset says once, in its manifest, whether it sorts aim by team. Under one that does, every ability states a list; under one that does not, none may, no use is judged by team and no question is asked. | The owner's ruling when the plan was presented: many rulesets make no such distinction, and the ruleset decides whether the rule exists. A list left optional per ability, meaning anyone, was turned down as a default nobody chose. The ticket and the plan were rewritten before any code. |
| The plan's Task 2 swept every test ruleset and every ability a test writes, to give each a list. | Withdrawn. The test rulesets say nothing in their manifests and are rulesets without the rule. | The manifest switch made the sweep unnecessary. Of the builders that stood before this ticket and copy a shipped ruleset, those that now strip the key and the lists are the callers of `stripAimAt` in `internal/rules/aim_at_test.go`, and `qaIRRulesetDir` in `internal/gateway/qa_ability_item_route_test.go` by itself. |
| The amended plan was to be verified as the first was. | No second agent verified the amendment; the reading review read it with the code. | The amendment was the owner's ruling applied to a verified plan. The review found it wrong in several sentences, all corrected in `a6740a7`. |
| Three rows withdrawn. | Five. | The reading review showed by the new tests that VTT-1125 (one target button per token in reach) and VTT-1294 (a player's window draws a log with teams as one without) are false once a player's panel filters by team. Their old tests stayed green because none armed an ability with a list. |
| Item 6 for every issuer. | For a player. | See item 6. |
| The shipped rulesets' versions were not mentioned. | `dnd45e-minimal` moved from "3" to "4" and `tavern-brawl` from "1" to "2". | Which uses are accepted changed, and a log names the ruleset version it was played under (SPEC-026). The scenario goldens moved by that line alone. |
| `client/e2e/table.spec.ts` gains an enemy team. | Unchanged. | Its fighter and goblin are on the adventure's two teams, enemies already. `conditions.spec.ts` moved its striker to the other team. |
| The gate green on the code commit. | Red once, on `a6740a7`, in its last step; green on `50787d6`. | `a6740a7` renamed the list `armedAim` in `client/src/player.ts` reads its reach into, so an entry of `tools/ts-mutation-equivalents.txt` named a line the file no longer held, and `test_every_real_adjudication_still_points_at_its_mutant` in `tools/check_ts_mutation_test.py` spoke. Only `task check` runs that test. `50787d6` names the line as it stands; a reviewer read the mutant as still equivalent. |
| VTT-1302 as first allocated spoke of a stance left unspecified. | Reworded before the commit to name the acting actor when both are on no team. | In the world's fold two held teams always have a stance (SPEC-030), so the first wording described a state that cannot be reached. The row had not landed. |

## QA adjudications

One agent, given the ticket's items and rules, the refusal sentences, the
exported surface and the schemas, and neither the source nor the tests. Its
tests are `qa_aim_by_team_test.go` in `internal/rules`,
`internal/rules/conformance` and `internal/gateway`, and
`client/test/qa-aim-by-team.test.ts`. Every test passed on first run.

- QA finding 1: spec ambiguity — the order of a compiled list when the file
  writes another — one fixed order, held by VTT-1315; SPEC-031 states it.
- QA finding 2: spec ambiguity — item 6 did not say whether sight binds a
  DM's use — it does not; item 6 and VTT-1307 now say "a player's".
- QA finding 3: spec ambiguity — the client holds no `aimByTeam` — by
  design: it goes by each ability's `aimAt` being there or not; SPEC-031
  states it.
- QA finding 4: spec ambiguity — how a table comes to hold an actor on no
  team — only from a log whose actors were added naming none, as the alpha
  campaign's were: such a log folds, while an adventure, `add_actor` and
  `set_actor_team` each refuse to name no team (SPEC-030). The no-relation
  refusals are live for such an actor.
- QA finding 5: spec ambiguity — a team with no name in a refusal — cannot
  be held: the fold refuses a team whose name is empty (SPEC-018).
- QA finding 6: not covered by QA — the `get_ruleset` tool — it hands the
  route's answer on unread; left to the route's test.
- QA finding 7: process — two of QA's files imported packages their
  component may not (`go-arch-lint`); the brief named the rule for one
  package only. QA rewrote both itself. Nothing escaped: the architecture
  gate caught it before the commit.

## What could not be established

- Whether an ability with several targets needs a relation per target. Each
  target is judged by the one list, and the first refused ends the use. One
  shipped ability takes two targets, `hunters-flurry`, and both are of one
  kind. A use at two targets that passes runs through the gateway in
  `scenarios/goblin-fight.json`; a refusal by team among several targets is
  held only by the tests of `internal/rules`.
- The client's stored mutation report predates this ticket. `task check`
  judged nothing of it; a full run happens when the owner asks (SPEC-023).
- The reviewer's last corrections to the plan's prose were applied as it
  worded them and not read again by it.

## Deliberately left out

- Areas and "each enemy in the burst" read the same relation and belong to
  later steps of ADR-012's build order, not to this ticket.
- A relation per target of one ability: no shipped ability needs it.
- A sentence in the panel for a player whose armed ability passes no token
  in reach: the owner's ruling is the heading and no button. The hint
  "Click a marked token, or a button below." still shows there (VTT-1234).
- The alpha campaign's actors are on no team. Until its DM sets teams by
  hand, a DM's and an agent's use there at any actor but the acting one is
  refused, and a player's is judged as outside the own team, which every
  shipped list lets through. A use at the acting actor itself is judged as
  at its own team. No code, by the owner's ruling.
