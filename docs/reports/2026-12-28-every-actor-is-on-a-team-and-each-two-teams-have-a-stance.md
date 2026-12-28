# Every actor is on a team and each two teams have a stance — report

Ticket: `docs/superpowers/specs/2026-12-28-every-actor-is-on-a-team-and-each-two-teams-have-a-stance-design.md`.
Plan: `docs/superpowers/plans/2026-12-28-every-actor-is-on-a-team-and-each-two-teams-have-a-stance.md`.
Branch `feat/friend-and-foe` from main `e7f6a8f`. The work is in `249b32e`,
which holds the ticket, the plan, the register rows and the code; three
small commits follow it, each an answer to a red gate (see Deviations). The
last code commit is `63dd9f9`, and every code reference below is to it.

The work is ADR-012's section 15, the first of its two tickets: who is on
which side, and how two sides stand. Whom an ability may be aimed at by team
is the next ticket. No rule of play reads a stance; only `set_stance` does,
to refuse the stance a pair already has.

MapTool was read first (CLAUDE.md rule 9). Its tokens carry a PC or NPC type
and an owner list and nothing of sides or stances, so nothing was borrowed;
the ticket records that.

## Done looks like

The ticket's items, in its numbering.

1. **A team is added.** `[x]` The fold:
   `internal/engine/team_test.go#TestATeamAddedIsHeldUnderItsIDAndNameAndChangesNothingElse`,
   `#TestATeamAddedUnderAHeldIDIsRefused`,
   `#TestATeamAddedWhoseIDOrNameIsEmptyOrPastItsBoundIsRefusedNamingTheField`,
   `#TestATeamAddedThatLeavesAHeldTeamWithoutAStanceIsRefused`,
   `#TestATeamAddedNamingAStanceTowardATeamNotHeldIsRefused`,
   `#TestATeamAddedNamingOneTeamInTwoStancesIsRefused`,
   `#TestATeamAddedNamingAnUnspecifiedOrUnknownStanceIsRefused`. The command:
   `internal/gateway/team_test.go#TestADMsAndAnAgentsAddTeamIsFoldedWithItsStances`,
   `#TestAnAddTeamThatWouldLeaveAPairWithoutAStanceIsRefusedInPlainWords`.
   VTT-1252 to VTT-1259.
2. **A stance is changed.** `[x]`
   `internal/engine/team_test.go#TestAStanceChangedReplacesItsPairsStanceWhicheverTeamIsNamedFirst`,
   `#TestAStanceChangedNamingATeamNotHeldIsRefused`,
   `#TestAStanceChangedNamingOneTeamTwiceIsRefused`,
   `#TestAStanceChangedNamingAnUnspecifiedOrUnknownStanceIsRefused`;
   `internal/gateway/team_test.go#TestASetStanceIsFoldedForItsPairWhicheverTeamIsNamedFirst`,
   `#TestASetStanceThatChangesNothingOrNamesNoPairIsRefusedInPlainWords`.
   VTT-1260 to VTT-1265.
3. **Every pair of teams the fold holds has a stance.** `[x]`
   `internal/engine/team_test.go#TestEachPairOfTeamsHasTheStanceItsLaterTeamNamedReadEitherWay`;
   across commands with a load among them,
   `internal/gateway/qa_team_test.go#TestQATMNoSequenceOfAcceptedCommandsLeavesTwoTeamsWithoutAStance`
   and
   `internal/gateway/team_adventure_test.go#TestALoadedAdventuresTeamsAreFoldedAndASecondAdventuresAreRefusedUntilAdded`.
4. **Creating an actor states its team.** `[x]`
   `internal/gateway/team_test.go#TestAnAddActorMustNameATeamTheCampaignHolds`,
   which also holds the answer about `kind` for an actor naming neither;
   `#TestAnAddActorWithNoIDIsAnsweredAboutItsIDWhateverTeamItNames`;
   `internal/engine/team_test.go#TestAnActorAddedFoldsTheTeamItNamesHeldOrNot`.
   VTT-1266 to VTT-1268.
5. **Only the DM changes an actor's team.** `[x]`
   `internal/gateway/team_test.go#TestASetActorTeamPutsAnActorOnATeamTheCampaignHoldsAndIsNotAlreadyOn`,
   `#TestAPlayersAndASpectatorsSetActorTeamAppendsNothingEvenForTheirOwnActor`,
   `#TestOnlyTheDMAndTheAgentMayAddATeamSetAStanceOrSetAnActorsTeam`;
   `internal/engine/team_test.go#TestAnActorTeamChangedReplacesTheActorsTeamAndChangesNothingElse`,
   `#TestAnActorTeamChangedForAnActorNotHeldIsRefused`. VTT-1269 to VTT-1275.
6. **An adventure states teams, stances and each actor's team.** `[x]`
   `internal/adventure/team_test.go#TestAnAdventuresTeamsAndStancesAreLoadedInTheManifestsOrder`,
   `#TestAManifestWhoseTeamsAndStancesDoNotAddUpIsRefusedNamingTheField`,
   `#TestAnActorFileMustNameOneOfItsAdventuresTeams`,
   `#TestAnActorFilesKindIsAskedBeforeItsTeamAndItsTeamBeforeItsSheet`,
   `#TestAnActorOfAnAdventureListingNoTeamIsRefusedSayingSo`.
   The format's version is `"1"` in every shipped manifest, and in every
   fixture but `format-version-bad`, which exists to be refused.
   VTT-1276 to VTT-1281.
7. **Loading an adventure adds its teams.** `[x]`
   `internal/adventure/team_test.go#TestCompileAddsEachTeamBeforeTheActorsNamingEveryTeamHeldByThen`,
   `#TestCompileAddsNoTeamTheCampaignHoldsByItsIDAndName`,
   `#TestCompileRefusesALoadThatWouldLeaveANewTeamWithoutAStanceTowardAHeldOne`,
   `#TestCompileRefusesATeamTheCampaignHoldsUnderAnotherName`; through the
   gateway, the two tests of `internal/gateway/team_adventure_test.go`.
   VTT-1282 to VTT-1285.
8. **The DM and the agent are sent all of it.** `[x]`
   `internal/gateway/team_test.go#TestATeamAndAStanceAreSentToTheDMAndTheAgentAsLoggedAndToNoPlayerOrSpectator`;
   for an actor's change of team,
   `internal/gateway/team_seat_test.go#TestAPlayersSeatIsSentItsOwnTeamAloneAndTheDMsEachChangeAsLogged`.
   VTT-1293.
9. **A character log is sent a team only as its own.** `[x]`
   `internal/perceive/team_log_internal_test.go#TestALogHoldsATeamOnlyOnTheActorsOfItsOwn`,
   `#TestAnOpeningIntroducesThePartyUnseenWithTheLogsTeamAlone`;
   `internal/perceive/team_internal_test.go#TestNoLogIsSentATeamOrAStanceWhateverItsEyesSee`;
   through the campaign,
   `internal/campaign/team_log_test.go#TestACharacterLogOpensAndStaysHoldingItsOwnTeamAlone`.
   VTT-1286 to VTT-1289.
10. **A change of team reaches a character log by sight.** `[x]`
    `internal/perceive/team_log_internal_test.go#TestAnActorInSightThatJoinsOrLeavesTheLogsTeamIsToldAtOnce`,
    `#TestAChangeOfTeamOutOfSightIsToldWhenItsActorIsNextSeen`,
    `#TestTheLogsOwnActorChangingTeamBringsEachActorInSightToTheNewTeam`,
    `#TestALogResumedHoldingAStaleTeamIsBroughtToThePresent`; through a seat,
    `internal/gateway/team_seat_test.go#TestAPlayersSeatIsSentItsOwnTeamAloneAndTheDMsEachChangeAsLogged`;
    across a restart,
    `internal/gateway/qa_actor_team_test.go#TestQAATAResumeAStartAndARestartAreSentTheSameFrames`.
    VTT-1290 to VTT-1292.
11. **The DM's window shows and sets them.** `[~]` The DM's half is met as
    written: every test of `client/test/dm-teams.test.ts`. VTT-1295, VTT-1296.
    The player's half is met for the Story, the board and the panel:
    `client/test/player-teams.test.ts#a player's and a spectator's window draws a log that carries teams as the same log without them`.
    It is not met as written for the Events panel, and cannot be: the app
    draws that panel for a DM and an agent alone (`ticker: isDM` in
    `client/src/app.ts`), so a player's window has none to compare. What
    holds instead is that the panel, drawn over a player's log, names no
    team: the tests of `client/test/qa-actor-teams.test.ts` titled by the
    template `an Events panel over a ${role}'s log names no team`.
    VTT-1294.
12. **The aim question is unchanged.** `[~]` The tests VTT-1224 and VTT-1225
    name pass with every assertion as it was. Their fixtures were edited:
    `client/src/state.ts`'s `Actor` gained the required `teamId`, so the actor
    literals in `client/test/aim-by-click.test.ts`,
    `client/test/qa-aim-by-click.test.ts` and
    `client/test/qa-ability-target.test.ts` gained `teamId: ""`, and
    `client/test/app.test.ts` gained rows for `teamAdded` and
    `stanceChanged`. Shown by
    `env -u CLAUDECODE bun test client/test`.
13. **Every shipped actor states a team.** `[~]` Met for `adventures/` and
    `scenarios/`:
    `internal/harness/corpus_actor_team_test.go#TestEveryActorTheCorpusAddsIsOnATeamAddedBeforeIt`
    and
    `internal/adventure/qa_shipped_actor_team_test.go#TestQAATEveryShippedAdventureActorNamesAListedTeam`,
    `#TestQAATEveryScenarioAddActorNamesATeam`. Met for `client/e2e/`:
    `task e2e` passes, and the server refuses an actor on no team. Changed for
    the guides: a team belongs to a campaign and not to a ruleset, so no
    statblock in `rulesets/dnd45e-minimal/guide.md` sets `teamId`; the guide
    says the field is required, that the caller adds it, and puts `add_team`
    before `add_actor` in its setup sequence. No check holds the guide's
    wording; the Phase 4b review of the second half read it.
14. **The gate.** `[x]` `task check` exits 0 on `63dd9f9`. `check:breaking`
    reports, as it does before a release, and lists no objection. The
    client's stored mutation report was out of date and judged nothing.

Still refused afterwards, as today: the gateway's existing `add_actor`,
`grant_actor_control` and `load_adventure` tests pass with their refusal
texts unedited; the sweep gave their accepted inputs a team and shifted
counts and sequences for the seeded team, and the second review read the
removed lines for a loosened assertion and found none.

## What the rules became

Each rule of the ticket earned the id beside it. The rows the sort added from
items 1, 2, 4, 5, 6, 7, 10 and 11 follow them.

| Rule | Id |
|---|---|
| The fold holds a team under its id and name | VTT-1252 |
| A `TeamAdded` for a held id is refused | VTT-1253 |
| An empty or over-long id or name is refused | VTT-1254, VTT-1255 |
| A `TeamAdded` leaving a held team without a stance is refused | VTT-1256 |
| A stance toward a team not held is refused | VTT-1257 |
| A stance holds whichever team is named first | VTT-1260 |
| An accepted `StanceChanged` replaces the pair's stance | VTT-1261 |
| `add_actor` is refused for an actor naming no team | VTT-1266 |
| `add_actor` is refused for a team not held | VTT-1268 |
| `set_actor_team` is refused for a team not held | VTT-1269 |
| `add_team`, `set_stance`, `set_actor_team` are the DM's and the agent's | VTT-1273, VTT-1274, VTT-1275 |
| An adventure whose actor names no team, or an unlisted one, does not load | VTT-1276, VTT-1277 |
| A pair of an adventure's teams without exactly one stance does not load | VTT-1279 |
| A loaded adventure's teams precede its actors | VTT-1282 |
| A load leaving two held teams without a stance appends nothing | VTT-1284 |
| A load naming a held id under another name appends nothing | VTT-1285 |
| A character log is sent no `TeamAdded`, no `StanceChanged` | VTT-1286, VTT-1287 |
| A frame carries an actor's team when it is the log's, and no other | VTT-1288, VTT-1289 |
| Told at once in sight, on sight otherwise | VTT-1290, VTT-1291 |
| A DM's and an agent's frame equals the world log's | VTT-1293 |
| A player's or a spectator's window draws nothing of a team | VTT-1294 |

Added by the sort: VTT-1258 and VTT-1259 (one team named twice, an
unspecified stance, in a `TeamAdded`); VTT-1262 to VTT-1264 (a team not held,
one team named twice, an unspecified stance, in a `StanceChanged`); VTT-1265 (`set_stance` to the stance held);
VTT-1267 (neither kind nor team is answered about the kind); VTT-1270
(`set_actor_team` to the team held); VTT-1271 and VTT-1272 (the fold of an
`ActorTeamChanged`); VTT-1278, VTT-1280, VTT-1281 (a duplicate team id, a
stance naming an unlisted team or one team twice, an unknown stance word);
VTT-1283 (a load adds no team already held); VTT-1292 (the log's own actor
changes team); VTT-1295 and VTT-1296 (the DM's window).

## Deviations

| Intended | What happened | Why |
|---|---|---|
| D3: two maps in the state, teams and stances | One map, `State.Teams`, each team holding its stance toward every other, a pair's stance under both | A stance is read from either team's side, and a second map keyed by an ordered pair needed a rule for the order that every reader and both folds would have had to share |
| D8: classify an `ActorTeamChanged` by sight and rewrite it in `Event` | `classify` withholds the logged event; `transitions` and `statusFrames` in `internal/perceive/projection.go` synthesize the frame from what the log holds and what it may hold | The frame owed depends on the log's belief, not on the event: a change out of sight is owed later, and the log's own change owes a frame for every actor in sight. The functions that already correct a log on sight and at a resume were the one place that knows both |
| Two code commits, one per half | One | `TestEveryClientCommandHasRoleCells` requires a role cell, `client/test/command-surface.test.ts` a human surface and `TestManifestCoversAllCommandMessages` a tool, for every command the contract holds, so the contract could not land ahead of `set_actor_team`'s handling. The halves were still read apart: a blind QA pass and a reading review on a snapshot of the first, and a second of each on the diff from it |
| Task 2: `eventgen`'s model draws teams | First built as an `env` arm alone; the draws were added when the first review found the arm unused | The walks reshuffle when a band is added, and that was put off until a reviewer showed the property tests never met a team |
| Item 13: the guides' statblocks name a team | They do not; the guide tells the caller to add it | See item 13 |
| The Add actor form | Sends an unchosen team as none and lets the server refuse | Add team and Set stance already send an unchosen stance that way, and a local refusal would have been a second wording of the server's |
| The gate green on the code commit | Three more commits, one per red run | `a303051`: three client test files named a fixture team by a word `check:no-pack` refuses as an identifier; renamed. `caefd93`: the mutation gate left three mutants alive in `internal/adventure`; two sat on an ordering nothing observes, removed by sorting the pair without a branch, and one was a missing test of an adventure that lists no team. `63dd9f9`: the Teams group repeated a line of `client/src/view/dm.ts` that a mutation adjudication records as standing once; the new loop walks sorted keys instead. Each was read by a reviewer before its commit |

The shipped `cellar-rats` adventure has two party members and no creature.
Each was put on a team of its own, `hollis-corner` and `mara-corner`, enemies
of each other, since the adventure is a fight between them and a stance must
be stated. Each scenario that adds an actor adds one team, `cast`; the
gateway's fixture holds one, `heroes`.

Comments that moved out. `Compile`'s and `Load`'s doc comments in
`internal/adventure` and `add_actor`'s override comment in
`tools/toolgen/main.go` were longer than the bound of SPEC-010 and had to be
touched, so each was cut to what warns or points. What `Compile`'s said and
no longer says: the envelopes carry payloads alone, and whatever calls
`campaign.AppendBatch` stamps sequence, session, participant, event id and
role; the second return is every warning `mapdef.BuildSceneCreated` produced,
each prefixed with its scene, which `handleLoadAdventure` puts on its
`CommandResult` as `handleLoadMap` does.

## QA adjudications

First pass (teams and stances), on a snapshot of the first half, before
`249b32e`: every test passed. Where a line below says SPEC-030 states
something, that record follows this report and is written to state it.

- QA finding 1: spec ambiguity — the bounds of an id and a name are SPEC-018's
  and the ticket did not repeat them — SPEC-030 states it.
- QA finding 2: spec ambiguity — item 6 does not list an empty or over-long
  team id or name in a manifest among its refusals — they are refused by the
  same bounds; SPEC-030 states it.
- QA finding 3: spec ambiguity — a stance's `between` with other than two
  entries — refused as a pair that is not one; SPEC-030 states it.
- QA finding 4: spec ambiguity — two teams with one name — allowed; a team is
  its id. SPEC-030 states it.
- QA finding 5: spec ambiguity — the order of teams and stances — manifest
  order, held by `TestAnAdventuresTeamsAndStancesAreLoadedInTheManifestsOrder`.
- QA finding 6: spec ambiguity — refusal wording is unstated — the texts are
  the tests', and no specification quotes them.
- QA finding 7: spec ambiguity — an unchosen stance or team in the DM's
  window — sent as none, the server refuses; see Deviations.

Second pass (an actor's team), on the whole tree before `249b32e`: every Go
test passed; two client tests failed.

- QA finding 8: spec ambiguity — "the Events panel" of item 11 for a player's
  window — the app never draws one there; the two tests were kept as "names
  no team". See item 11.
- QA finding 9: spec ambiguity — the order of frames when the log's own actor
  changes team — by actor id, not asserted, and no specification promises an order.
- QA finding 10: spec ambiguity — a change between two teams neither of which
  is the log's — nothing is sent, held by
  `TestQAATAChangeBetweenTwoOtherTeamsSendsTheLogNothing`, which cites no id;
  the rule it is a case of is VTT-1289.
- QA finding 11: spec ambiguity — "where it lists actors" — the Teams group
  names each actor's team; the control list does not. SPEC-022 states it.
- QA finding 12: spec ambiguity — the DM's Events panel writes "is now on a
  team" without the team's name when the window does not hold the team —
  it names the team when it holds it (`client/test/spectator-view.test.ts`).

The sentences QA listed as needing an id were read against the register:
each is a case of a row above (the fold's acceptance under VTT-1271, the
resume and restart under VTT-1291, the shipped data under VTT-1276 and
VTT-1277), and none earned a row of its own.

No defect escaped a gate, so `docs/verification-debt.md` gained no recipe.

## What could not be established

- Whether the thinner narration in the early part of a property walk matters.
  The second review noted that until a walk holds a token, draws that used to
  fall through to narration now add teams. No test fails, and
  `TestAWalkDrawsEveryKind` still requires narration; how much anchored
  narration a walk now carries was not measured.
- The randomised probe the second review ran produced few team frames for
  actors other than the log's own, so those rules rest on the unit tests and
  the seat test rather than on the walks.
- The client's stored mutation report predates this ticket. `task check`
  judged nothing of it; a full run happens when the owner asks (SPEC-023).

## Deliberately left out

- Whom an ability may be aimed at by team, and the question before aiming at
  one's own: the next ticket (ADR-012 section 15).
- Removing or renaming a team: not in this ticket by the owner's ruling;
  nothing removes a team today.
- A campaign whose log predates teams folds with its actors on no team, and
  its DM adds teams and sets each actor's. No migration, by the standing
  ruling on backward compatibility.
- Rounds, turns and how far a character moves: step 3 of the build order.
