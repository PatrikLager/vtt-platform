# SPEC-013: Who may issue a command is decided on the server, per command, against the fold

## Status

Accepted. Implemented by `internal/gateway/authz.go` (`commandRoles`,
`Authorize`, `mayVoice`, `mayWhisper`, `authorizePlayer`, `playerRules`,
`errUndecided`, `unrestricted`, `mayWorkDoor`, `authorizeTokenOwnership`,
`authorizeActorOwnership`, `controls`, `authorizeSelfRevoke`,
`authorizePromotionTarget`, `roleIn`, `commandName`, `referenceCommandName`,
`ErrUnauthorized`,
`plainRefusal`),
`internal/gateway/viewpoint.go` (`ownPartyMember`),
`internal/gateway/grantee.go` (`granteeRefusal`, `runsTheTable`),
`internal/gateway/grant_validate.go`
(`validateGrantActorControl`), `internal/gateway/add_actor_validate.go`
(`validateAddActor`, `validateAddActorWith`, `validateAddActorSheet`,
`sheetFault`), `internal/gateway/note_validate.go` (`validateUpsertNote`),
`internal/gateway/convert.go` (`ToEvent`, `voice`),
`internal/gateway/ruleset.go` (`handleUseAbility`'s refusal of a use the
sheet does not hold by reference, and `rulesetNamed`),
`internal/gateway/reply.go` (`whileWaiting`, `mayReply`, `handleReply`,
`handleBreakOff`),
`internal/gateway/reference_change.go` (`validateAddReference`,
`handleReferenceChange`, `handleRemoveReference`, `removalBatch`,
`orphanedBy`, `abilityOf`, `appendChange`, `referenceSheetFault`,
`addResourcesFault`, `referenceChangeFault`) and
`internal/gateway/server.go` (`answerCommand`, `authorize`,
`handleSetViewpoint`, `handleCommand`, `handleSheetChange`, `validateForm`,
`describeBlockage`, `doorSquare`, `reannounceControlChange`),
with `perceive.SeesActor` and `rules.UnknownTarget` for the sight gate,
`rules.Ruleset.SheetKeyFault`, `rules.Ruleset.SheetCategoryFault`,
`rules.Ruleset.SheetReferenceFault` and `rules.Ruleset.SheetSpendFault` for
`add_actor`'s sheet,
`rules.Ruleset.ReferenceFault`, `rules.Ruleset.CopyFault`,
`rules.Ruleset.AbilitiesOf` and `rules.Ruleset.Spends` for an addition, a
change and a removal of a reference,
`rules.Ruleset.UseFault` and `rules.Ruleset.ItemFault` for the sheet's
refusal of a use, `rules.Ruleset.AimFault` for a use's targets by team
(SPEC-031) and
`engine.State.IsDoor` for the door gate, against `internal/engine`'s
`State`; pinned by `internal/gateway/authz_test.go`,
`grant_validate_test.go`, `add_actor_validate_test.go`,
`add_actor_fit_internal_test.go`, `qa_add_actor_keys_test.go`,
`add_actor_abilities_internal_test.go`, `qa_add_actor_abilities_test.go`,
`ruleset_named_test.go`, `qa_ruleset_named_use_test.go`,
`add_actor_spend_test.go`, `qa_add_actor_spend_test.go`,
`add_actor_by_reference_test.go`,
`qa_add_actor_spend_by_reference_test.go`,
`add_actor_item_value_internal_test.go`, `qa_add_actor_item_value_test.go`,
`add_actor_references_internal_test.go`, `qa_add_actor_references_test.go`,
`reference_change_test.go`, `reference_change_internal_test.go`,
`qa_reference_commands_test.go`, `reference_resource_internal_test.go`,
`qa_reference_resource_test.go`,
`use_ability_sheet_test.go`, `qa_use_unnamed_test.go`,
`use_by_reference_test.go`, `qa_use_by_reference_test.go`,
`note_validate_test.go`, `convert_test.go`, `server_test.go`,
`server_visibility_test.go`, `server_internal_test.go`, `watch_test.go`,
`seat_internal_test.go`, `viewpoint_test.go`, `qa_seat_test.go`,
`qa_move_gate_test.go`, `qa_describe_token_test.go`,
`qa_ability_sight_test.go`, `narration_test.go`, `qa_speaking_test.go`,
`remove_participant_test.go`, `qa_removal_test.go`,
`qa_remove_roles_test.go`, `whisper_test.go`, `qa_whisper_test.go`,
`plain_refusal_test.go`, `qa_plain_refusal_test.go`, `role_internal_test.go`,
`qa_role_from_log_test.go`, `grantee_test.go`, `grantee_internal_test.go`,
`qa_grantee_test.go`, `reannounce_test.go`, `door_square_test.go`
`qa_door_square_test.go`, `door_opener_test.go`, `qa_door_opener_gate_test.go`,
`qa_door_tool_claims_test.go` and `qa_door_opener_test.go`, and by
`internal/engine/terrain_test.go` and
`cmd/vtt/scenario_goldens_test.go`; the wait and a reply by
`internal/gateway/reply_internal_test.go` and `qa_reply_test.go`.

## Principles served

Principles 6, 7, 10, 13, 20, 27 and 34 of `docs/blueprint.md`:

- **6.** A command is judged on the server, never by the window that sent it.
- **7.** It is judged per command, against the fold as it stands when the
  command arrives.
- **10.** A player speaks only as a party member they control, or out of
  character.
- **13.** The move gate's and the door gate's refusals name no package and
  no id, and the two that refuse a party member with no name name no package
  (VTT-601 to VTT-603, VTT-608, VTT-868); this record bounds no other
  refusal's text.
- **20.** A player's move onto a square their party member cannot see is
  refused, and so is an ability aimed at an actor it does not see.
- **27.** A use of an ability its actor's sheet does not hold by reference,
  and a use whose reference does not fit the item its ability draws, are
  refused, for the DM, the agent and a player alike.
- **34.** The door tools say a door command is refused unless the square's
  tile is a door, and the door gate refuses it so, for every role.

## How it works

**One function, one table.** `Authorize` decides whether a participant may
issue a command, against a snapshot of the fold, and `authorize` in
`server.go` is its one production caller (`grep -rn 'Authorize(' internal
cmd` outside the test files). `commandName` maps the `ClientCommand` oneof's
set arm to that field's proto name, through `referenceCommandName` for
`add_reference`, `change_reference` and `remove_reference`, and answers `""`
for an unset command.
`commandRoles` is keyed by that name and holds, per command, the roles that
may issue it:

| Command | dm | agent | player | spectator |
|---|---|---|---|---|
| `move_token` | yes | yes | `authorizeTokenOwnership` | no |
| `add_actor` | yes | yes | no | no |
| `place_token` | yes | yes | no | no |
| `describe_token` | yes | yes | no | no |
| `remove_token` | yes | yes | no | no |
| `remove_actor` | yes | yes | no | no |
| `start_session` | yes | yes | no | no |
| `end_session` | yes | yes | no | no |
| `use_ability` | yes | yes | `authorizeActorOwnership` | no |
| `remove_condition` | yes | yes | `authorizeActorOwnership` | no |
| `add_reference` | yes | yes | no | no |
| `change_reference` | yes | yes | no | no |
| `remove_reference` | yes | yes | no | no |
| `add_narration` | yes | yes | `unrestricted` | no |
| `add_whisper` | yes | yes | `unrestricted` | no |
| `upsert_note` | yes | yes | no | no |
| `delete_note` | yes | yes | no | no |
| `load_adventure` | yes | yes | no | no |
| `load_map` | yes | yes | no | no |
| `grant_actor_control` | yes | yes | no | no |
| `revoke_actor_control` | yes | yes | `authorizeSelfRevoke` | no |
| `promote_participant` | yes | yes | no | no |
| `remove_participant` | yes | yes | no | no |
| `set_join_door` | yes | yes | no | no |
| `rotate_join_link` | yes | yes | no | no |
| `open_door` | yes | yes | `mayWorkDoor` | no |
| `close_door` | yes | yes | `mayWorkDoor` | no |
| `set_viewpoint` | no | no | `unrestricted` | yes |
| `add_team` | yes | yes | no | no |
| `set_stance` | yes | yes | no | no |
| `set_actor_team` | yes | yes | no | no |
| `reply_to_question` | yes | yes | `mayReply` | no |
| `break_off_use` | yes | yes | no | no |

A player cell names the `playerRules` entry that decides it; every other "yes"
is the whole of the role's answer from the table. The DM and the agent hold
every row but `set_viewpoint`, since they are sent the world and watch no
character log (SPEC-015); `set_viewpoint` is the spectator's only cell and one
of the player's. Removal authors the board and the cast, so `remove_token`
holds `place_token`'s cells and `remove_actor` holds `add_actor`'s: a player
may remove neither a token nor an actor they control. `describe_token` holds
`place_token`'s cells too: what a token is called and what its notes say are
the DM's and the agent's to write (VTT-463; "Ja, ett eget kommando", the
owner's ruling of 2026-10-24). `add_reference`, `change_reference` and
`remove_reference` change what a sheet refers to, the abilities it holds among
it, so what a character can do, and are the DM's and the agent's alone, though
an ability a player uses may change items on a sheet (SPEC-032): a player is
refused any of them, an actor they control included, by the table before any
player rule is asked, and `playerRules` holds no entry for any of them
(VTT-1049, SPEC-028). Granting control, promotion, removing a participant and
the join door are the DM's and the agent's alone, since each confers or takes
away standing at a table whose shared link admits spectators (SPEC-009,
VTT-028, VTT-565). Every refusal `Authorize` returns wraps `ErrUnauthorized`:
every `fmt.Errorf` in `authz.go` and `viewpoint.go` wraps it with `%w`, and
`plainRefusal`, a refusal whose text names no package, returns it from
`Unwrap`. `TestEveryClientCommandHasRoleCells` walks the oneof and requires
every arm to resolve through `commandName` to a name with a row, and
`TestAuthorizeTableAllCommandsAllRoles` asserts every cell of the table above.
The role maps the HTTP routes consult are not cells of this table (SPEC-012).

**The role is the log's.** `Authorize` first judges the participant's role
through `roleIn` against the snapshot's actors. A participant stored as the DM
or the agent keeps that role; anyone else is a player while an actor of the
snapshot counts them among its controllers, and a spectator otherwise
(VTT-891). Every cell, check and rule below reads the role so judged, and
`authorize` hands `handleCommand` the participant with that role, so its
gates, its handlers and `ToEvent`'s `actor_role` read it too (VTT-892).

**The wait.** While the snapshot holds an open question, a command
`whileWaiting` in `internal/gateway/reply.go` does not carry out is refused
with `engine.ErrWaiting`'s one sentence, whoever sends it. It is read right
after `authorize`, so a command its sender's role may not issue is refused as
that (VTT-1479). Which commands go on, and what the campaign refuses beside it,
are SPEC-035's.

**A reply.** `mayReply` passes a player who controls the actor the open
question asks. To every other player it answers one sentence, whether no
question is open, another's is or the DM's is, so a refusal tells nobody which
(VTT-1481). `handleReply` and `handleBreakOff` then judge what is given as
SPEC-035 states.

**Refusal by default.** `Authorize` refuses when `commandRoles` holds no row
for the name or the row holds no cell for the participant's role
(`!known || !roles[p.Role]`), and the message names the role and the command.
A command added to the oneof and not to the table, and an unset command, are
refused for every role the same way.

**Four checks for every role.** After the table and before the player half,
`Authorize` runs `authorizePromotionTarget` for `promote_participant`, which
accepts a target role of spectator alone, refusing player with `A participant
becomes a player when given a character.` and any other role as unauthorized,
for the DM's promotions as for anyone's (VTT-899, VTT-900); SPEC-009 states
`handlePromotion`'s bound on the target's stored role. For `set_viewpoint`
it runs `MayWatch` against the snapshot's actors, whose rule is SPEC-015's.
For `add_narration` it runs `mayVoice` against the snapshot's actors, which
decides whom a line may speak as:
- a line out of character that names an actor is refused, for every role;
- any other line out of character is accepted (VTT-495, VTT-497);
- the DM and the agent name no actor (VTT-499), and voice anyone by `as`;
- a player's line in character must name, in `actor_id`, a party member the
  player controls (`ownPartyMember`), and is refused with one text whether the
  id is absent, not theirs, or not a party member (VTT-506), then refused if
  that party member has no name (VTT-495), with a `plainRefusal` whose text
  is `This character has no name. Ask the DM for one, or speak out of
  character with /ooc.` (VTT-603).

For `add_whisper` it runs `mayWhisper` against the snapshot's actors, which
decides whom a whisper is to and from, by the owner's ruling B-2 of
2026-10-22:
- the DM's and the agent's names party members in `to_actor_ids`, at least
  one, and no `from_actor_id`; one that names no actor, an actor that is not
  a party member, or a whisperer is refused (VTT-587);
- a player's names no `to_actor_ids`, and names in `from_actor_id` a party
  member the player controls (`ownPartyMember`), refused with one text
  whether the id is empty, absent, not theirs, or not a party member
  (VTT-589), then refused if that party member has no name (VTT-588), with
  a `plainRefusal` whose text is `This character has no name. Ask the DM for
  one with /ooc, then whisper.` (VTT-603).

All four run for every role, so the DM is bound by promotion's bound, by
`mayVoice` and by `mayWhisper`, and a spectator, whom the player half never
reaches, is bound by `MayWatch`; a spectator has no `add_whisper` cell
(VTT-590).

**The player half.** For every role but player, `Authorize` returns after
those four checks. For a player it calls `authorizePlayer` with the name it
derived and the command together, and a mismatched pair would judge a command
by another's rule; `Authorize` is its one production caller (`grep -rn
'authorizePlayer(' internal`). `authorizePlayer` looks the name up in
`playerRules`, a table keyed like `commandRoles` whose entries are
`playerRule` functions run against the participant, the command and the
snapshot. A player cell with no entry is refused by `errUndecided`, whose
message names the command. `unrestricted` is the entry for `add_narration`,
whose rule `mayVoice` has already applied, for `add_whisper`, whose rule
`mayWhisper` has, and for `set_viewpoint`, whose rule
`MayWatch` has, so a command that needs no rule here says so in the table
rather than by its absence. `TestEveryPlayerCommandHasARule` holds that every
player cell has an entry and every entry a player cell; while the two agree no
command reaches the missing-rule arm through `Authorize`, and
`AuthorizeUndecidedForTest` in `export_test.go` reaches it directly.

**The rules.** Each reads the snapshot's `Tokens` and `Actors`, and `mayReply`
its `Waiting`, and nothing else, and `Authorize` performs no I/O: `authz.go`
and `viewpoint.go` reach `internal/identity` for its types and role constants
and `internal/engine` for `State` and `IsPartyMember`, and call nothing that
reads a file, the network or the identity database.

- `move_token`: `authorizeTokenOwnership` refuses a token the snapshot does
  not hold, and a token whose actor the snapshot does not hold or whose actor
  the player does not `controls`.
- `use_ability` and `remove_condition`: `authorizeActorOwnership` on the
  command's `actor_id` refuses unless the snapshot holds that actor and the
  player `controls` it.
- `revoke_actor_control`: `authorizeSelfRevoke` refuses a `participant_id`
  other than the player's own, then asks `authorizeActorOwnership`, so a
  player revokes only control they hold, and a revoke of control never held
  is refused here rather than appended by the fold as a change to nothing.
- `reply_to_question`: `mayReply`, above.
- `open_door` and `close_door`: `mayWorkDoor` accepts when a token on the
  command's scene, whose actor the player `controls`, stands at most one
  square from the door on each axis (`abs(dx) <= 1 && abs(dy) <= 1`), so the
  eight neighbouring squares count and a token on another scene does not. It
  asks where a controlled token stands and nothing about reach, movement cost
  or a ruleset.
- `add_narration`: `unrestricted` accepts what `mayVoice` accepted.
- `add_whisper`: `unrestricted` accepts what `mayWhisper` accepted.

**Control is membership.** `controls` answers whether the participant id is
among the actor's `controller_ids`, through `GetControllerIds()`, and never
reads the `controller_id` mirror, which carries one controller of several. An
actor whose set is empty is controlled by nobody, so no player rule that
asks about an actor accepts it, and it is the DM's and the agent's alone. An
empty participant id controls nothing: `controls` answers false for it before
reading the set, and on the revoke path, where `authorizeSelfRevoke`'s
comparison of two empty ids passes, that guard is the refusal. Control is an
`ActorControlGranted` in the log (SPEC-009); an `add_actor` confers none
(below).

**What the DM and the agent are free of.** No player rule runs for them:
`Authorize` returns before `authorizePlayer`, `mayWorkDoor` returns nil for
every role but player, and `handleCommand`'s move gate and sight gate run for
a player only. They act on, and grant and revoke control of, an actor a player
controls, and acting on it leaves its `controller_ids` as they were; they
work a door from anywhere, though only a door, naming any actor the state
holds or none (VTT-867); they move a token onto any
square, a wall and a square no player can see included (VTT-158, VTT-379);
they aim an ability at an actor no character sees (VTT-482). The table's
cells, the checks `Authorize` runs for every role, the door gate, the
validators and the sheet's refusal of a use bind them: they use, for any
actor, only an ability its sheet holds by reference, and an ability that
draws an item only through a reference that fits it (VTT-1103, VTT-1090).

**The command path.** `serve`'s read loop decodes each frame, re-resolves the
participant through `identity.Lookup` (SPEC-009) and hands the command to
`answerCommand` (SPEC-011 owns the loop). A frame that does not decode,
one naming a command the contract does not hold among them, reaches no
handler: the loop closes the connection as a malformed frame (SPEC-007,
SPEC-011). `answerCommand` has three arms: a
lookup error that is not a revocation refuses the command with `gateway:
identity unavailable` (SPEC-009); `set_viewpoint` goes to
`handleSetViewpoint`; every other command goes to `handleCommand`.
`answerCommand` queues no frame: it returns the result, and the read loop
queues it. `authorize`, which both handlers call first, takes
`campaign.State()` once and refuses with `gateway: campaign unavailable` when
it is nil, which it is for a poisoned campaign; otherwise it asks `Authorize`
against that snapshot and refuses with the error's text. `handleCommand` then
runs, in this order, and stops at the first refusal:

1. while a question is open, the wait above, and then, for a player's
   `move_token` whose token the snapshot holds, the move gate below;
2. for a player's `use_ability`, the sight gate below;
3. for an `open_door` or a `close_door`, from any role, the door gate below;
4. `validateForm`, the validators below, one switch on the command's arm:
   `validateGrantActorControl` for a `grant_actor_control`;
   `validateAddActorWith` for an `add_actor`, which runs `validateAddActor`
   and then, in `validateAddActorSheet`, the actor's keys against the served
   ruleset, its categories and its numbers per value of a category against
   it, an empty reference id with a ruleset served or none, its
   references against the served ruleset, and the abilities they hold
   against the resources it holds; `validateAddReference` for an
   `add_reference`, its reference id, and with a ruleset served its
   reference against the ruleset, with none any resources it carries;
   `validateUpsertNote` for an `upsert_note`; and nothing for any other
   command;
5. for a `grant_actor_control`, the grantee step below (`granteeRefusal`);
   then `teamRefusal`, which answers an `add_team`, a `set_stance`, a
   `set_actor_team` and an `add_actor` whose teams the campaign refuses
   (SPEC-030), and nothing for any other command;
6. the dispatch of `use_ability`, `reply_to_question` and `break_off_use`,
   through `handleUse`; of `add_reference`, `change_reference`
   and `remove_reference`, through `handleSheetChange`; and of
   `load_adventure`, `load_map`, `remove_actor`, `remove_participant`,
   `promote_participant`, `set_join_door` and `rotate_join_link`, to their
   handlers, where `handleUseAbility` refuses a use with no ruleset served
   and then the sheet's refusal below runs, `handleReferenceChange` reads an
   addition or a change of a reference against the actor's sheet, and
   `handleRemoveReference` makes a removal's batch (below);
7. `ToEvent`, which makes every other command one envelope stamped with the
   participant's id and role;
8. for a `TokenMoved`, the backfill of `SceneId` and `From` from the
   snapshot's token; for a `NarrationAdded`, `voice`, which writes `as`: the
   named actor's name from the same snapshot for a player's line in character
   (VTT-496), and the sender's display name for any line out of character
   (VTT-497); otherwise it leaves the `as` the DM or the agent gave
   (VTT-498);
9. `campaign.Append`, which folds a clone of the envelope and returns the
   fold's refusal before anything is persisted;
10. for a `grant_actor_control` or a `revoke_actor_control` the append
    accepted, `reannounceControlChange`, which re-announces the participant
    the command names (SPEC-011, VTT-906); a refusal at any step before it
    announces nothing (VTT-924);
11. an ok=true result carrying the sequence `campaign.Append` assigned.

Every refusal is an ok=false `CommandResult` whose `Error` is the refusal's
text. The read loop queues it on the issuing connection and reads the next
command: no refusal on this path closes the connection, and a refused command
appends nothing, so no other connection sees it. `handleCommand` never closes
the connection or writes to the wire: neither it nor `answerCommand` is
handed the connection.

**The player's move gate.** For a player's `move_token` whose token
`st.Tokens` holds, `handleCommand` first asks `canSee(sub.judgedBy(p,
st.Actors), st, tok.SceneID, to)`, through the eyes of the character
SPEC-015 says the move is judged by, and when it answers false, it refuses
with `You cannot move there: you cannot see that square.`, whatever stands on
the square (VTT-601). Only then does it ask `st.Blocked(tok.SceneID, x, y)`,
and refuses a blocked square with `You cannot move there: `, then
`describeBlockage(why)`, then `.` (VTT-602). A square off the grid is one
`canSee` answers false for, since `sight.VisibleFrom` walks the grid's
squares alone, and the move gate is `Blocked`'s one caller outside the tests,
so a player's move refusal never reads `outside the grid`
(`TestQAPRPlainASquareOffTheGridIsRefusedInPlainWords`).
`engine.State.Blocked` answers for every square of a scene, seen or not, so
the order is what keeps an unseen square's refusal one string that names no
wall, door or scenery. A square out of the player's sight
is refused even when they remember its terrain. A token the snapshot does not
hold never reaches the gate, since
`authorizeTokenOwnership` has refused it. `canSee` and `judgedBy` are
SPEC-015's; what a character sees is SPEC-016's.

**The player's sight gate.** For a player's `use_ability`, `handleCommand`
asks of each target id, in the command's order,
`perceive.SeesActor(perceive.Eyes{Shoulder: sub.judgedBy(p, st.Actors)}, st,
id)`, and at the first it answers false refuses with
`rules.UnknownTarget(id).Error()`, the answer `Resolve` gives a target id that
names no actor, and appends nothing (VTT-472; A-10 in
`docs/superpowers/notes/2026-10-22-alpha-one-findings.md`). It runs before
`Resolve`, and an absent id is not seen either, so an unseen target and an
absent one get the same answer whatever else the command carries: an unknown
ability, an ability the actor's sheet does not hold by reference, a
reference that does not fit the ability's item, a target named twice, more
targets than the ability allows
(`TestAPlayersUseAtAnUnseenTargetIsAnsweredBySightBeforeTheSheet`). A
command whose every target is seen goes on to `handleUseAbility` (VTT-487),
which answers the sheet's refusal below before `Resolve`. The eyes
are the ones the move gate judges by, so a party member of the player's out of
that character's sight cannot be aimed at, not even by itself as caster.

**The sheet's refusal of a use.** `handleUseAbility` first refuses a use
with no ruleset served (SPEC-012). Then, when the snapshot `authorize` took
holds the command's actor, it asks `Ruleset.UseFault` of the actor and the
command, and refuses with its error and appends nothing, for the DM, the
agent and a player alike. Next it asks `Ruleset.AimFault`, which under a
ruleset that sorts aim by team judges each target by how it stands to the
acting actor, a player's use by the own team alone (SPEC-031), and refuses
likewise; only then does
it call `rules.ResolveSeen`.
`UseFault` answers, first, a use of an ability the actor's sheet holds by
no reference in a place that holds abilities (`AbilitiesOf` of its
references), as `gateway: use_ability: actor "<id>" does not name ability
"<ability>"` (VTT-1103); then `ItemFault`'s answer, for an ability that
draws an item, a use naming no reference, a reference the sheet does not
hold, one in another place than the item's and one whose entry is of
another form, and, for an ability that draws none, a use naming a
reference, each in words opening `rules: resolve: actor "<id>" uses
ability "<ability>"` (VTT-1090, SPEC-028). A use refused here may so answer
under either prefix. An actor the snapshot does not hold is left to
`Resolve`, whose refusal names the unknown actor
(`TestAUseByAnActorTheCampaignDoesNotHoldIsLeftToResolve`). `AbilitiesOf`
compares ids byte for byte, so a use of any id the sheet holds by no such
reference, an id the ruleset does not hold and an empty id among them, by
an actor the snapshot holds is answered with the first refusal and not
`Resolve`'s. `Resolve` asks `ItemFault` again, right after it finds the
caster, and refuses a use of a limited ability whose resource the sheet
does not hold, naming the actor, the resource and the ability (VTT-1110,
SPEC-028). The refusal runs after `Authorize`, and for a player after the
sight gate, so a player's use through an actor they do not control is
answered by `authorizeActorOwnership`, and one at an unseen target as an
absent target, whatever the sheet holds.

**The door gate.** For an `open_door` or a `close_door` that `Authorize`
accepts, from any role, `handleCommand` takes the command's scene id and
square from `doorSquare` and asks `engine.State.IsDoor` of them, against the
snapshot `authorize` took. `IsDoor` answers whether the tile at that square,
in a scene the state holds, has the kind `door`; it reads the tile and never
`OpenDoors`, so a door open or closed is a door. Where it answers false (a
wall, a floor, a square with no tile, a square off the grid, a scene the
state does not hold) the gate refuses with `There is no door there.`, for
every role, and appends nothing (VTT-608). It runs after `Authorize`, so a
player's command that `mayWorkDoor` refuses never reaches it and is answered
with `mayWorkDoor`'s text, one text whatever the square is (VTT-609), and
whatever actor the command names (VTT-880). Where the square is a door, a
command whose `actor_id` is not empty and names no actor the snapshot holds
is refused with `There is no such character.`, for every role, and appends
nothing (VTT-868). It asks nothing about sight, and nothing of a player's
named actor but that it exists: `mayWorkDoor` asks whether any token of a
character the player controls stands beside the square, so a player whose
token stands beside a door may name another's character, or learn whether
an id names an actor (the owner's ruling of 2026-11-19, a case only a
command sent by hand reaches). `engine.Apply`'s door arms refuse a scene the
state does not hold, a missing position and an actor it has not folded
(SPEC-018), so the gate is what holds a door command to a door.

**`describeBlockage`.** It rewrites the reason `engine.State.Blocked` gives.
`scenery: <kind>` becomes `something (a <kind>) is in the way`, the kind
passed through `artlib.Clip` at `artlib.MaxFragment`; a reason beginning
`unknown scene ` becomes `that destination is not part of any scene this
table has created`, naming no id; every other reason, each a literal
`Blocked` writes (`a wall`, `a closed door`, `outside the grid`), passes
through unchanged. The scenery kind is a map object's `kind`, free text from
the map file, and the one author-written string `describeBlockage` renders.

**The three validators.** They run after `Authorize`, for every role, before
anything is written, and their refusals do not wrap `ErrUnauthorized`: they
refuse a command's form, not its issuer. `validateGrantActorControl` refuses
a grant whose `kind` is `ACTOR_KIND_UNSPECIFIED` and accepts every other
value, so the enum may grow without a grant being refused by the form check;
SPEC-007 states
the requirement as the wire's promise. `engine.Apply` accepts an
`ActorControlGranted` with no kind and leaves the actor's kind as it was, so
this refusal too exists at the command boundary alone. `validateAddActor`
first refuses an actor that names a controller, by a non-empty
`controller_id` or by any entry in `controller_ids`, an empty string
included, with a message naming `grant_actor_control`; then leaves an
`add_actor` with no actor or no `actor_id` to the fold, whose refusal says
the id is missing; then refuses a `kind` of `ACTOR_KIND_UNSPECIFIED` and
accepts every other value, so an `add_actor` may declare a party member that
nobody controls yet; then refuses an actor that names no team (SPEC-030). A
command wrong in both the controller and the kind is told about the
controller, and one wrong in both the kind and the team about the kind.
`validateAddActorWith` runs `validateAddActor`
and then `validateAddActorSheet`, which reads an actor with an id: with a
ruleset served, it refuses the sheet's first key that does not fit, naming
the actor, the map and the key (VTT-677), in the order and the words
SPEC-025 states; then, with a ruleset served, `SheetCategoryFault`'s fault,
the first of its categories and then of its numbers per value of a category
that does not fit, naming the actor, the map and what is wrong with the key
or the word (VTT-1406, VTT-1412), in the order and the words SPEC-025 states;
then, with a ruleset served or none, a reference whose id is empty (VTT-1111); then,
with a ruleset served, each reference against the served ruleset and the
copies rule (VTT-1112, VTT-1113), in the order and the words SPEC-028
states; then, with a ruleset served, `SheetSpendFault`'s fault: a reference
in a place that holds abilities naming a limited ability whose resource the
sheet does not hold, under `references`, or a resource it holds that some
ability of the ruleset spends and no ability it holds by reference spends,
under `resources`, naming the actor, the field and the reference or the
key, references before resources, each in byte order (VTT-1114, SPEC-025).
With none served it reads no key, no category and no number per value, reads
no reference against a ruleset and reads no ability against a resource
(VTT-675, VTT-1041, VTT-1163).
`engine.Apply` refuses an `ActorAdded` that names a controller as well, and
accepts one with no kind, which on a recorded event reads as not a party
member; the kind refusal exists at the command boundary alone.
`validateUpsertNote` refuses an `upsert_note` whose `visibility` is
`NOTE_VISIBILITY_UNSPECIFIED`, with a message naming `visibility`, and accepts
every other value, so the enum may grow without a note being refused.
`engine.Apply` accepts a `NoteUpserted` with no visibility, which the
projection writes to no character log (SPEC-016), so this refusal too
exists at the command boundary alone.

**The grantee step.** For a `grant_actor_control` that `Authorize` and its
form check accepted, `granteeRefusal` looks the named participant up through
`identity.Lookup` (VTT-928). A grant naming a participant identity does not
hold, or holds revoked, is refused with `There is no such participant.`
(VTT-894, VTT-895), and one whose lookup fails otherwise with the error's text.
A grant whose kind is party member is then accepted. A grant of any other kind
is refused with `<name> can only be given a party member.`, the grantee by
display name, when the grantee is neither the DM nor the agent
(`runsTheTable`; VTT-913, VTT-915). To the DM or the agent it is refused when
the actor's `controller_ids` include a participant identity holds, not
revoked, who is neither, with `<names> controls <actor>: revoke it from them
before you make it a non-party actor.`, `control` when there are several, the
players by display name in `controller_ids` order joined by ` and `, and the
actor by its name, or by its id when it has none (VTT-926, VTT-927). A
refusal appends nothing. The step runs after `Authorize`, so a player, whom
the table refuses every grant, learns from it nothing of which ids identity
holds.

**No grant leaves a player holding a creature in its own snapshot.** The
grant arm of
`engine.Apply` is the one place an actor's kind changes (`git grep -n '\.Kind
= ' -- internal/engine ':!*_test.go'`), and the grantee step judges each grant
against its command's snapshot, so no grant leaves a player, in that
snapshot, holding an actor that is not a party member: a creature is taken
back from a player by a revocation first (VTT-926). Two grants from two
connections, each judged before the other lands, can leave one; a player who
then holds no party member watches nobody (SPEC-015).

**An addition, a change and a removal of a reference.**
`validateAddReference` runs where the three validators do, and its
refusals do not wrap `ErrUnauthorized` either; it reads nothing of the
snapshot, and a `change_reference` and a `remove_reference` have no
validator. With no ruleset served it refuses an empty reference id and then
any `resources` an addition carries (VTT-1130), and reads nothing else
(VTT-1061). `handleSheetChange` hands an `add_reference` and a
`change_reference` to `handleReferenceChange`, which first asks
`referenceSheetFault` of the snapshot `authorize` took, then appends, in
one batch through `appendChange` and `campaign.AppendBatch`, the envelope
`ToEvent` makes and, for an addition, one `ResourceAdded` per resource it
carries, and no `RulesetNamed` (VTT-1135). It hands a `remove_reference` to
`handleRemoveReference`, which appends the `ReferenceRemoved` `ToEvent`
makes in the batch `removalBatch` makes: with a ruleset served, for a
reference the sheet holds in a place that holds abilities, any
`RulesetNamed` SPEC-026 puts first, then the `ReferenceRemoved`, then a
`ResourceRemoved` of the resource the ability spends when the sheet holds it
and no ability the sheet still holds by reference spends it (`orphanedBy`,
VTT-1132); otherwise the `ReferenceRemoved` alone (VTT-1134). Each answers
its refusal, the fold's among them, as an ok=false result carrying its
text, appending nothing, and otherwise ok=true with the batch's first
sequence (VTT-1150). With a ruleset served, an addition from the DM or the
agent whose reference id is not empty is refused for the first of these
that holds: a reference that does not fit; a reference id the sheet already
holds, which the fold refuses; a second reference to one entry in a place
that holds an entry once; a key under `resources` the referenced ability
does not spend; a resource the sheet already holds; a limited ability whose
resource the sheet does not hold, not carried; and an actor the campaign
does not hold, which the fold refuses (VTT-1147). What the validator and
`referenceSheetFault` read, in what words, and what each leaves to the
fold, are SPEC-028's.

**What is dispatched, and what becomes one envelope.** `use_ability`
(`handleUseAbility`), the sheet's refusal above aside, and `load_adventure`
(`handleLoadAdventure`) are SPEC-012's; `reply_to_question` (`handleReply`) and
`break_off_use` (`handleBreakOff`) are SPEC-035's; `load_map` (`handleLoadMap`) is
SPEC-014's; `remove_actor` (`handleRemoveActor`) is SPEC-017's;
`remove_participant` (`handleRemoval`) is SPEC-009's; `add_reference` and
`change_reference` (`handleReferenceChange`) and `remove_reference`
(`handleRemoveReference`) are above; and SPEC-007 states what the
`load_map`, `remove_actor`, `remove_participant` and reference commands'
batches carry. Each of those handlers appends a whole batch through
`campaign.AppendBatch`, but a removal of a participant who controls no actor
appends nothing, and its ok=true result carries no sequence.
`promote_participant` (`handlePromotion`) is SPEC-009's and appends a batch
of revocations the same way, or nothing when its target controls no actor,
and then its ok=true result carries no sequence. `set_join_door`
(`handleJoinDoor`) and `rotate_join_link` (`handleRotateJoinLink`) are
SPEC-009's and append nothing (SPEC-007), so their ok=true result carries no
sequence. Every other command reaches
`ToEvent` and becomes one envelope, carrying every field of the command that
the event also has, a grant's `kind` and a move's `reason` included, but a
narration's `as` where `voice` writes it (VTT-503); a move that gave no
`reason` records none, and `AddNarration.actor_id` has no field in the
event. For a `TokenMoved`, `handleCommand` sets
`SceneId` and `From` from the snapshot's token before `campaign.Append`, so
the log records the scene and the square the token left; `engine.Apply`'s
`TokenMoved` arm reads `TokenId`, `To` and the lengths of `Reason` and
`SceneId` (SPEC-018), and never `From`.

**`set_viewpoint`.** `answerCommand` routes it to `handleSetViewpoint`, which
runs `authorize` (the cell and `MayWatch`), hands the choice to the pump with
`perches.set(actorID)` without waiting, and answers ok=true; what the pump
does with it is SPEC-015's. It appends nothing (SPEC-007). An ok result means
the choice is recorded, not that the switch is sent. `serve` makes `perches`
per connection, so a choice ends with its connection.

**What this record does not decide.** The target a promotion may act upon and
the re-resolution before every command are SPEC-009's; who may watch whom, the
viewpoint the move gate judges by, and what a seat is sent are SPEC-015's;
the other batch handlers are SPEC-012's, SPEC-014's
and SPEC-017's; the join door and promotion handlers are
SPEC-009's; what a sheet's references are, and what each reference command
refuses and why, are SPEC-028's; what the fold refuses is `engine.Apply`'s,
and its byte bounds SPEC-018's.

## Consequences

A client or tool author is bound by these:

- A participant who is neither the DM nor the agent is judged a player from
  the first command after a grant to them, and a spectator from the first
  command after their last actor is revoked or removed. Every read of
  `.Role` in `internal/gateway` outside its tests (`git grep -n '\.Role\b' --
  internal/gateway ':!*_test.go'`) reads a role `roleIn` judged, or tells the
  DM and the agent apart.
- A spectator's only command is `set_viewpoint`, by which they choose the
  party member they watch; a player chooses by it which of their party
  members they watch (SPEC-015). The DM and the agent may not issue it.
- A grant names a participant the table holds. Only the DM and the agent are
  granted an actor as anything but a party member, and only an actor no
  player controls.
- A player acts only through an actor that counts them among its
  controllers; an actor nobody controls is the DM's and the agent's.
- A door command names a door: an `open_door` or a `close_door` at a square
  whose tile is not a door, or in a scene the table has not created, is
  refused for every role, the DM's and the agent's included.
- A door command names an actor the table holds, or none; the DM and the
  agent may name any, and so may a player, whose command the door rule
  judges by whether a token of theirs stands beside the door, never by the
  actor it names.
- A player works a door from a controlled token on it or beside it, and moves
  only onto a square the party member SPEC-015 judges the move by can see now;
  a square they remember and cannot see is refused.
- A player aims an ability only at actors that party member sees; a target it
  does not see is answered as a target that names no actor.
- An actor uses only the abilities its sheet holds by reference: a
  `use_ability` naming any other is refused for every role, the DM's and
  the agent's included, and an actor whose sheet holds none can use none
  until one is added. An ability that draws an item is used only through a
  reference the sheet holds in the item's place to an entry of its form,
  and one that draws none through no reference.
- Only the DM and the agent command a change of what a sheet refers to, the
  abilities it holds among it, and an ability changes items alone:
  `add_reference`, `change_reference` and `remove_reference` hold `no` in the
  player and spectator cells above, and each appends one batch or nothing
  (SPEC-028). With a ruleset served, an addition of an ability the ruleset does
  not hold is refused, an addition of a limited ability whose resource the
  sheet does not hold is refused unless it carries that resource's value, and a
  removal of an ability takes the resource it spends when no ability left on
  the sheet spends it, save two writers at once (SPEC-028); with none, an
  addition carrying resources is refused, and a removal takes no resource.
- An `add_actor` whose `references` holds an empty id is refused, with a
  ruleset served or none; with a ruleset served, so is one whose sheet holds
  a key a catalogue form lists, holds a reference that does not fit the
  ruleset, holds by reference a limited ability without the resource it
  spends, or holds a resource some ability of the ruleset spends that no
  ability it holds by reference spends (SPEC-025, SPEC-028).
- A token's texts are written by the DM and the agent alone.
- A player speaks as a named party member they control, or out of
  character; the server writes the name either line is shown under. The DM
  and the agent voice anyone in character by `as`, name no actor by id, and
  out of character are shown under their display name.
- A refusal is an ok=false result on a connection that stays open, seen by
  the issuer alone. A move refusal's text names nothing the character the
  move was judged by has not seen (VTT-156, VTT-159), and a player's
  `use_ability` at a target that character does not see is answered with the
  text an absent id gets (VTT-472), and a player's line in character naming an
  actor that is absent, not theirs, or not a party member is answered with
  one text (VTT-506), as is a player's whisper from an actor that is absent,
  not theirs, or not a party member (VTT-589), and a player's door command
  that `mayWorkDoor` refuses, whatever its square (VTT-609) or actor
  (VTT-880). The move gate's
  two texts name no package and no id (VTT-601, VTT-602), and the two a party
  member with no name is refused with begin `This character has no name.` and
  name no package (VTT-603). The door gate's text, `There is no door there.`,
  names no package and no id (VTT-608), and so does `There is no such
  character.` (VTT-868); no other refusal's text is bounded by this record.
- A `grant_actor_control` and an `add_actor` state what the actor is; an
  `add_actor` never confers control, and control is granted afterwards.
- An `upsert_note` states who may read the note.
- A player whispers to the DM alone, from a named party member they
  control; the DM and the agent whisper to party members alone, never from
  an actor. No command whispers to a participant: a whisper to a player
  names that player's party members, which the DM's console finds from a
  name (SPEC-022) and the agent names itself, as `add_whisper`'s tool tells
  it (SPEC-007).
- The DM and the agent are bound by the table's cells, by promotion's bound,
  by `mayVoice`, by `mayWhisper`, by the door gate, by the validators, by the
  grantee step and by the sheet's refusal of a use, and by no player rule.
- What a reconnect opens on is SPEC-015's.

And whoever changes the code:

- A command added to the contract needs a row in `commandRoles`, and a player
  cell needs a `playerRules` entry, or the command is refused.
- A `Blocked` reason that interpolates text from a map file needs the clip
  `describeBlockage` gives the scenery kind.

## Requirements

VTT-138, VTT-139, VTT-140, VTT-142, VTT-143, VTT-144, VTT-145, VTT-146,
VTT-147, VTT-148, VTT-149, VTT-150, VTT-152, VTT-153, VTT-154, VTT-156,
VTT-157, VTT-158, VTT-159, VTT-160, VTT-161, VTT-162, VTT-231, VTT-261,
VTT-344, VTT-379, VTT-463, VTT-472, VTT-482, VTT-487, VTT-495, VTT-496,
VTT-497, VTT-498, VTT-499, VTT-503, VTT-506, VTT-565, VTT-587, VTT-588,
VTT-589, VTT-590, VTT-601, VTT-602, VTT-603, VTT-608, VTT-609, VTT-675,
VTT-677, VTT-867, VTT-868, VTT-880, VTT-891, VTT-892, VTT-894, VTT-895,
VTT-899, VTT-900, VTT-906, VTT-913, VTT-915, VTT-924, VTT-925, VTT-926,
VTT-927, VTT-928, VTT-1049, VTT-1090, VTT-1103, VTT-1110, VTT-1111,
VTT-1112, VTT-1113, VTT-1114, VTT-1127, VTT-1128, VTT-1129, VTT-1130,
VTT-1132, VTT-1133, VTT-1134, VTT-1135, VTT-1147, VTT-1148, VTT-1150, VTT-1163,
VTT-1273, VTT-1274, VTT-1275, VTT-1406, VTT-1412, VTT-1448, VTT-1449, VTT-1450,
VTT-1479, VTT-1481.
