# SPEC-016: What each character log is written of an event is decided by the projection

## Status

Accepted. Implemented by `internal/perceive/projection.go` (`Eyes`,
`Projection`, `New`, `Resume`, `Event`, `Perch`, `Opening`, `CanSee`,
`SeesActor`, `logTeam`, `teamShown`, `teamFrame`, `recall`, `sameIncarnation`,
`kindMovesList`, `shownAs`, `unseenAs`, `shownWith`, `trueKeys`, `sightView`,
`look`, `eyes`, `transitions`, `sceneSeenFor`, `objectInSight`, `verdict`,
`passIf`, `classify`, `sheetActor`, `canSeeSquare`, `doorAct`,
`doorTransitions`, `doorSubject`, `squareAt`, `squareKey`, `sortedSet`,
`sortedSceneIDs`, `sortedSceneIDsUnion`, `noteTransitions`, `introduce`,
`hideTokensOf`, `withdraw`, `actorBelief`, `heldResource`, `heldReference`,
`heldAs`, `beliefOf`, `correct`, `statusFrames`, `resourceFrames`,
`referenceFrames`, `sameSet`, `forwardable`, `cutUse`, `cutQuestion`,
`cutItem`, `untold`, `questionUntold`, `toldUse`, `toldEnd`,
`questionTransitions`), over `internal/sight`'s `VisibleFrom` and
`engine.IsPartyMember`; called from `internal/campaign/fanout.go`
(`loadCharacterLogsLocked`, `fanOutLocked`, `restartDecisionsLocked`,
`opening`; SPEC-021) for the character logs, from `internal/gateway/seat.go`'s
`canSee` for the move gate (SPEC-015), and from `internal/gateway/server.go`'s
`handleCommand` for the sight gate (SPEC-013); pinned by
`internal/perceive/board_test.go`, `roster_test.go`, `status_test.go`,
`history_test.go`, `unseen_test.go`, `resume_from_fold_test.go`,
`deps_test.go`, `projection_internal_test.go`, `whisper_internal_test.go`,
`companion_sheet_test.go`, `sheet_log_internal_test.go`,
`qa_testimony_eyes_test.go`, `qa_creature_shown_test.go`,
`qa_companion_sheet_test.go`, `qa_added_again_test.go`,
`resource_event_internal_test.go`, `resource_correction_test.go`,
`qa_resource_forward_test.go`, `qa_resource_correction_test.go`,
`qa_sees_actor_test.go`, `door_opener_test.go`, `qa_door_opener_test.go`,
`ruleset_named_internal_test.go`, `qa_ruleset_named_test.go`,
`reference_event_internal_test.go`, `qa_reference_events_test.go`,
`reference_correction_test.go`, `qa_reference_corrections_test.go`,
`team_internal_test.go`, `team_log_internal_test.go`, `qa_team_test.go` and
`qa_actor_team_test.go`, through the harness in `viewer_test.go`, by
`internal/campaign/character_log_oracle_test.go`, `every_log_told_test.go`,
`whisper_test.go`, `qa_whisper_test.go`, `qa_append_watch_test.go`,
`qa_character_log_test.go`, `qa_creature_shown_test.go`,
`qa_companion_sheet_test.go`, `resource_reopen_test.go`,
`qa_reference_reopen_test.go` and `team_log_test.go`, and by
`internal/gateway/server_visibility_test.go`, `qa_move_reason_test.go`,
`qa_issuer_test.go`, `token_text_test.go`, `qa_creature_shown_test.go`,
`companion_sheet_test.go`, `team_seat_test.go` and `qa_actor_team_test.go`.
`cutUse` is held by `internal/perceive/ability_cut_internal_test.go` and
`qa_use_cut_test.go`, and through a seat by
`internal/gateway/ability_record_test.go`; what a log is sent of a question, by
`internal/perceive/question_test.go`, `qa_question_sent_test.go` and
`qa_untold_use_test.go`.

## Principles served

Principles 16, 17 and 19 of `docs/blueprint.md`:

- **16.** A character's log is written of each event only what its eyes see,
  its party members seen or not, each one's sheet only after its eyes have
  seen it, and what the table is told, decided on the server.
- **17.** An ability reaches a character's log only when the character saw
  every actor it names, and not the log of one it is used on when its ruleset
  says that one does not notice; a change to a party member's resource reaches
  it on the same test, without its reason, and so does a resource added to or
  removed from a party member, and a reference added to, changed on or taken
  off one, a reference to an ability included.
- **19.** An event `classify` answers `unrecognised` sends nothing at all, and
  `TestEveryEnvelopePayloadArmHasAnExplicitRuling` fails on a payload it
  answers so.

## How it works

**What `Event` answers.** `Event` is handed a viewer's eyes, an event, the
viewer's fold and the world after the event; which logs it is asked for, and
with what, is SPEC-021's. It rebuilds its memory from the viewer's fold
(`recall`), computes `look` over the state and asks `classify` for a
verdict. For `unrecognised` it sends nothing at all, `transitions`' frames
included, since it cannot tell what the event did to the world; for
`withheld` it sends `transitions`' frames; for `forwarded`, those frames and
then `forwardable`'s answer: a copy of the event with its `participant_id`
and `actor_role` cleared, a `TokenMoved`'s or a `ResourceChanged`'s
`reason`, a `ConditionApplied`'s `source`, a `ConditionRemoved`'s `reason`,
and a `TokenDescribed`'s `gm_name` and `gm_notes` cleared, and every other
field as the event has it, an `AbilityUsed`'s `outcome_summary` included
(VTT-488). Of an `AbilityUsed`'s copy, `Event` then keeps what `cutUse`
leaves (below). Of a `WhisperAdded`'s copy, it keeps only the `to_actor_ids`
the look's `eyes` hold, in the event's order, so no log is written who else
heard the same whisper (VTT-584). No envelope `Event` returns carries its
own `participant_id` or `actor_role`, which name who issued the event; a
control event's `participant_id` is its subject and is sent. Presence names
every connected participant (SPEC-011). `Event` writes to none of the event,
the viewer's fold and the state, and every frame it builds is new (each
`&vttv1.Envelope{`, each element of a `[]*vttv1.Envelope{{` literal, and
`forwardable`'s `proto.Clone`, in `projection.go`): one appended event is
one envelope, handed to the decision of every log.

**Whose eyes a viewer has.** `eyes` gives a `Controller` every actor in
`st.Actors` whose `ControllerIds` holds it, sorted. Without one, it gives a
`Shoulder` the actor it names when `st.Actors` holds it and
`engine.IsPartyMember` accepts it, and otherwise none, the empty shoulder
included. The fan-out's `eyesOf` and the gateway's `canSee` pass a
`Shoulder`, and the fan-out's `opening` passes no eyes at all; no production
caller sets `Controller`, which `perceive`'s own tests hold (`grep -rn
'Eyes{Controller' --include='*.go' internal cmd` finds test files only).
`MayWatch` refuses a non-party viewpoint before the gateway asks (SPEC-015),
and `eyes` refuses it again with the same predicate. `perceive` knows no
role: it does not import `internal/identity` (VTT-311).

**What a look sees.** `look` walks each eye's tokens that stand in a scene
`st` holds. Each such scene gets an entry whether or not anything is visible
from there, so standing in a scene is what earns its board. Its squares are
the union, over those tokens, of `sight.VisibleFrom(scene, x, y,
sightRangeNotSupplied, toleranceNotSupplied)`; both are 0, which
`internal/sight` reads as unlimited range and a tolerance of one sample point.
The look's tokens are every token of `st` on one of those squares in its
scene, and its actors are the viewer's eyes, those tokens' actors and every
actor `engine.IsPartyMember` accepts, seen or not, so a log is introduced to
its own character and to every party member, with a token in sight or none;
a party member its eyes do not see is introduced without its sheet (below).
Its `sees` are the viewer's eyes and those tokens' actors, the party members
no eye sees left out, and its `party` the actors `engine.IsPartyMember`
accepts. Its `eyes` field holds the actors `eyes` gave. `look` runs on
every call, keeps no memo, and writes nothing to `st`.
`canSeeSquare` answers whether one square of one scene is in a look, and false
for a missing position. `CanSee` asks it of a fresh `Projection`'s look, and
`SeesActor` asks whether an actor is in such a look's `sees`, so neither
records anything; the gateway's move gate asks the first and its sight gate
for a player's `use_ability` the second (SPEC-013).

**What a log may hold of an actor.** `shownAs` gives a party member whole and
any other actor as its id, module id, kind, `controller_id` and
`controller_ids` alone (`shownWith`), so a character log holds a creature
without its name, attributes, categories, numbers per value of a category,
resources, module data or references (VTT-465, VTT-1033, by the owner's
rulings A-6 of 2026-10-22 and "Inget hp" of 2026-10-24). `unseenAs` gives a
party member as `shownWith` gives a creature, with its name: its id, name,
module id, kind, `controller_id` and `controller_ids`. `introduce` sends an
actor the look `sees` as `shownAs` gives it, and one the look does not see as
`unseenAs` gives it, with no condition behind it. So a party member is
introduced whole, its references included, when the log's eyes see it, and
otherwise without its sheet: its attributes, categories, numbers per value,
resources, module data, references and conditions (VTT-658, VTT-1033), by the
owner's ruling of 2026-11-06 that a player whose character does not see a
companion cannot see its character sheet; its name is not part of its sheet,
by the owner's sign-off "ok, kör" of the same day. A log is so sent an
actor's `categories` and `per_value` exactly when it is sent that actor's
`attributes` (VTT-1423). `look` writes an actor to `actors` as an eye or a visible
token's actor, each also written to `sees`, or as a party member. So an actor
that is not a party member is in `actors` only when it is in `sees`, and
`introduce` gives `unseenAs`'s form to party members alone. In the frames of
the event at which a log's eyes see a party member, the log comes to hold it
at its name, attributes, categories, numbers per value, resources and module
data, by an introduction or by a correction (VTT-793), and at its references
(VTT-1164).

**An actor's team.** The team in a form above is never sent: `teamShown`
alone gives the one a frame carries. The log's team is the team the world holds
for the actor the eyes'
shoulder names (`logTeam`), and, in a projection `Opening` built, the team
`Opening` was handed. `teamShown` gives an actor's team when it equals the
log's team and no team otherwise, for a party member and a creature alike, in
sight or not (VTT-1288, VTT-1289). `introduce` writes it over the `team_id`
of the copy it sends, and `statusFrames` is handed it beside the form. A team
reaches a frame by no other way: `teamFrame`, which builds an
`ActorTeamChanged` of an actor's id and a team, is called by `transitions`
and `statusFrames` alone, each with `teamShown`'s answer (`grep -n
'teamFrame(\|TeamId' internal/perceive/projection.go`). A log is so sent no
other team's id, and of an actor on another team than its own exactly what it
is sent of an actor on none.

**A change of team.** `transitions`, for an actor the fold holds that the
look `sees` and `sighted` held, sends a `teamFrame` when the belief's team
differs from `teamShown`'s answer: at the event that moves an actor in sight
onto or off the log's team, and, at the event that moves the log's own actor,
for that actor and for each other actor in sight whose membership of the
log's team so changes, each in the walk by actor id (VTT-1290, VTT-1292). An
actor out of sight is sent nothing; when it is next seen, `statusFrames`
sends the `teamFrame` first among the correction's frames, when the belief
still differs (VTT-1291), and where the correction instead withdraws and
introduces the actor, or the actor is reshaped, the `ActorAdded` carries
`teamShown`'s answer; so a change undone before the actor is seen again
sends nothing, and a change between two teams neither of which is the log's
sends nothing at any time. `Resume` answers a fold that holds an actor in
sight at another team than `teamShown` gives as it answers any other lag, by
starting empty.

**What the projection remembers.** The caller hands `Event` and `Perch` the
viewer's fold at every call, which for a character log is the fold of that
log's entries (SPEC-021); that fold is the projection's memory. `Event` and
`Perch` start with `recall`, which rebuilds every map but `sighted` from it:
`scenes` holds its scenes; `seen`, per scene, the squares its `Visible` marks,
a scene with none left out; `doors`, per scene, the squares its `OpenDoors`
marks open; `tokens` its tokens, with each one's actor (`tokenActor`) and its
name and notes (`tokenText`); `notes` its notes' keys; `actors` its actors; and
`belief`, per actor, `beliefOf`'s `actorBelief`: the current value, the max and
the minimum of each resource (`heldResource`), the entry, place, state and
tally of each reference, by its id (`heldReference`, `heldAs`), its condition
ids and its controllers in the order the fold holds them, its kind and its
team: what an event can change of an actor, since `ActorAdded` alone writes its
name, module id, attributes, categories, numbers per value and module data.
`recall` marks `gone` each actor the fold holds that `st` holds as another: one
that differs, in a field only `ActorAdded` writes, both from `st`'s actor shown
under the held actor's own kind (`shownWith`) and from `unseenAs` of it; the
viewer never saw it removed. `sameIncarnation` is that comparison: name, module
id, module data, attribute keys and values, categories and their values, and
the numbers held per value of a category; it compares no resources, which a
`ResourceAdded` and a `ResourceRemoved` change, and no references, which a
`ReferenceAdded`, a `ReferenceRemoved` and a `ReferenceChanged` change
(VTT-1525, VTT-1524, VTT-1069). `recall` marks `reshaped` each other held actor
that `sameIncarnation` does not match with `shownAs` of `st`'s, or whose kind
differs from `st`'s while it or `shownAs` of `st`'s holds a resource or a
reference (`kindMovesList`): a kind change altered what the log may hold of it
(VTT-468), or the fold holds a party member with no attributes, categories,
numbers per value or module data while `st`'s has some, as `introduce` leaves
one its eyes did not see (VTT-1152). A reshaped actor is withdrawn and
introduced afresh only in sight (`transitions`), so a party member held so
stays reshaped until the first event since the world last added it at which the
log's eyes see it, and that event's frames bring it to what `shownAs` gives of
the world's: its sheet while it is a party member (VTT-664, VTT-1152), a
creature's form once it has been made one (VTT-481). A party member held with
no attributes, categories, numbers per value or module data whose world's sheet
has none either is the same incarnation and is not reshaped, whatever resources
and references either holds: at its first sight `correct` brings it its
resources as `ResourceAdded` frames and its references as `ReferenceAdded`
frames (VTT-1152, VTT-1492, VTT-1164). Within one call, `transitions` forgets
an actor the fold holds and `st` does not when `sighted` holds it, since
`classify` forwarded its `ActorRemoved`, and marks every other such actor gone;
`withdraw` takes an actor out of `actors`, `belief` and `gone`, and `introduce`
puts one into `actors`, as each sends. So an actor no eye sees keeps, in the
fold, the status it had when the viewer last saw it, or, never seen, the one it
was introduced with (VTT-660), and an actor removed while the viewer did not
see it stays there until `withdraw` sends its bare `ActorRemoved`, which
happens only before its id is introduced again; when `st` adds it again as the
same actor, it is not gone, and when it comes into sight it is corrected, or,
reshaped, withdrawn and introduced afresh. `sighted` alone is carried from call
to call: the look's `sees` as the last `transitions` left it, by an event or by
a perch. `New` starts it empty, or, handed a world, with the `sees` of a look
at that world. `Resume`, handed the viewer's fold and a world, starts it as
`New` does with that world when the fold holds every actor in that look's
`sees` as `shownAs` makes it of the world, the same incarnation and one for
which `statusFrames` answers no frame and true, and empty otherwise, so a fold
that holds each party member in sight at the resource names, minima, maxima and
currents the world's sheet holds, and with the references it holds, each at its
entry, place, state and tally, resumes, and one that differs in any of those
resources or references starts empty (VTT-1520, VTT-1035): a fold that lags the
world for an actor in sight is then corrected, or, reshaped, withdrawn and
introduced afresh, rather than forwarded what it would refuse, which a
character log relies on after a dropped frame set, a failed write and a reopen
(SPEC-021). So what a projection sends is a function of the viewer's fold, the
world, the eyes and the last look's `sees`, and a `Projection` built by `New`
from the world at any prefix of the log, and handed the fold of the frames sent
to that point, sends from then on what one fed from the first event sends
(VTT-312). When a character log's decision starts with `New` and when with
`Resume` is SPEC-021's.

**When a log's frames do not fold.** `perceive` folds nothing it returns;
what its caller writes when they do not fold is SPEC-021's (VTT-320).

**What `transitions` sends, in order.** `transitions` first forgets each actor
`actors` holds that `st` does not and `sighted` does, and marks gone each
other one `st` does not hold, sending nothing for either. Then, walking each
set by sorted id, it sends: for each scene in the look not yet introduced, a
`SceneCreated` of its id, name, width and height, with no tile and no object;
`doorTransitions`' frames; for each actor in the look that is gone, or
reshaped and in the look's `sees`, `hideTokensOf`'s frames, a `TokenHidden`
for each of its tokens on the board, by id, each forgotten, then `withdraw`'s
bare `ActorRemoved`, carrying the actor's id and the event's sequence and
nothing else, and then, as for each actor in the look not yet introduced,
`introduce`'s frames: an `ActorAdded` of a copy of `shownAs` of it when the
look `sees` it and of `unseenAs` of it when the look does not, with
`ControllerId` and `ControllerIds` cleared, then one `ActorControlGranted` per
controller, in the actor's order, carrying the actor's kind, then, only when
the look `sees` it, one `ConditionApplied` per condition `st` holds for it,
carrying its id and no source; for each actor in `actors` that the look
`sees` and `sighted` does not, `correct`'s frames, below, and for each that
the look `sees` and `sighted` does, a `teamFrame` when its team as the log
may hold it has changed (above); a `TokenHidden` for
each token on the board that is not in the look; a `TokenPlaced` of scene,
actor, position, name and
notes, never the GM name or GM notes, for each token in the look that is not
on the board (VTT-478, VTT-462); and a `SceneSeen` for each scene
in `seen` or in the look whose visible set differs from the one last sent,
nothing sent counting as empty (`sameSet`). `sceneSeenFor` builds that
`SceneSeen`: the visible squares, sorted; the tile of each visible square that
has one; and every object of the scene any square of whose footprint is
visible, so an object is sent whole, and one with a width or height below one
is never sent, as `sight.Blockers` casts no shadow for it. A scene no eye
stands in any more is sent an empty `SceneSeen` and leaves `seen`, so it is
reported dark once; a scene whose last set sent was empty is not in `seen`,
which `recall` leaves it out of, so nothing is sent. Each scene therefore
precedes the doors, tokens
and `SceneSeen` in it, and each actor its grants, conditions and tokens, the
order `engine.Apply` and `client/src/fold.ts` both require. A token's
departure precedes any arrival, which no fold requires, so the board never
holds a departing token and an arriving one at once. Every walk that emits
frames is over a sorted set or a slice, so one log projects to one stream of
frames. Last, `noteTransitions` walks `notes` by key: a key whose note `st` no
longer holds, or holds with any visibility but `NOTE_VISIBILITY_PUBLIC`, is
forgotten and sent as a `NoteDeleted` carrying that key and the event's
sequence and nothing else. A `NoteUpserted` `classify` forwards reaches
`notes` through the viewer's fold at the next call. A perch changes no note,
so it sends no note frame.

**The correction on sight.** `correct` hands `statusFrames` the actor's belief,
`shownAs` of its present state and `teamShown`'s answer, and sends what it
returns, each frame carrying the event's sequence and nothing else of an
envelope, no event id, time, role, participant or session, and no reason or
source. First a `teamFrame` when the belief's team differs from that answer.
Then `resourceFrames`, walking the names the belief holds and the names the
sheet `shownAs` gives holds, in byte order: a `ResourceRemoved` of a name the
belief holds and the sheet does not, or holds at another max or minimum, then a
`ResourceAdded` at the sheet's current, max and minimum of a name the sheet
holds and the belief does not, or holds at another max or minimum. A name held
at the same max and minimum at another current is sent a `ResourceRemoved` and
a `ResourceAdded` when no one `ResourceChanged` can land on the sheet's
current: when it is below the minimum or above a max that is above zero, where
the fold's `ResourceChanged` arm stops, or when the difference does not fit
`int32`; and otherwise one `ResourceChanged`, with `delta` the difference and
`new_value` the present value, and no `changed`, since nobody asked for that
change (VTT-1492). A creature's form holds no resource. Then one
`ConditionRemoved` per condition the belief holds and `st` does not, in the
order the viewer's fold holds them. Then one `ConditionApplied` per condition
`st` holds and the belief does not, in `st`'s order. Then `referenceFrames`,
walking the reference ids the belief holds and the sheet `shownAs` gives holds,
in byte order, sends for each a `ReferenceRemoved` when the belief holds it and
the sheet does not, or holds it naming another entry; then a `ReferenceAdded`
of the sheet's entry, place, state and tally when the sheet holds it and the
belief does not, or holds it naming another entry; and otherwise, when both
hold it naming one entry at another place, state or tally, one
`ReferenceChanged` of the sheet's place, state and tally. So one id's frames
stand together, a removal before an addition (VTT-1164), and a creature's form
holds no reference. Then one `ActorControlGranted` per controller `st` holds
and the belief does not, in `st`'s order, carrying the present kind, and, when
the kind differs and no such grant is sent, one re-stating the first controller
the viewer's fold holds, with the present kind. Then one `ActorControlRevoked`
per controller the belief holds and `st` does not, in the fold's order.
Conditions and controllers are compared as sets, and references by id and what
each holds, so a change undone while the viewer did not see it sends nothing, a
reference taken off and added back as it was included, and the viewer's fold
can hold an actor's conditions and controllers, and so the first controller
`engine.Apply` mirrors into `controller_id`, in another order than `st` holds
them. When the kind differs, no grant carries it, and the belief holds no
controller or the present kind is unspecified, `statusFrames` answers false,
and `correct` sends `hideTokensOf`'s frames, `withdraw`'s bare `ActorRemoved`
and then `introduce`'s frames instead, those of an actor the look sees, since
`correct` runs only in sight; both folds accept the removal, since
`hideTokensOf` has taken the actor's tokens off the board first.

**Doors.** For each scene in the look, by id, and each visible square, by key,
where `OpenDoors` in `st` differs from the viewer's belief, `doorTransitions`
sends a `DoorOpened` or a `DoorClosed` at that square and records the new
belief. `Event` passes the event as the cause only when `classify` forwards
it, so the square of a forwarded door event is recorded and sent no frame, and
eyes that see the square of a door event withheld for its actor are sent the
door's new state there when it changed, with no event id (VTT-870). A perch
has no causing event, so `doorSubject` reports no square and every such square
is sent. A key `squareAt` cannot read as two whole integers is skipped. A door
the viewer does not see keeps the viewer's belief, as its terrain does.
`OpenDoors` travels in neither the introduced `SceneCreated` nor `SceneSeen`,
so these frames are how a door opened before a viewer had eyes reaches its
board. `squareKey` builds the key `sight.VisibleFrom` builds, column then row.

**How each payload is ruled.** `classify` runs before `transitions`, so the
board, roster and `sighted` it reads are the viewer's before the event, and the
look is the one after it. It forwards `SessionStarted`, `SessionEnded`,
`RulesetNamed` and `NarrationAdded` whatever the eyes see, so every active
character log is written them (VTT-362, VTT-363, VTT-980); which ruleset the
log names is told to the table, by the owner's ruling of 2026-11-23 (SPEC-026);
narration is addressed to the table, and `add_narration` is open to the player,
the DM and the agent (SPEC-013). A line out of character names its sender in
`as`, by display name and never by participant id, so every active character
log is sent who said it, by the owner's ruling "Namn: (( text ))" of
2026-10-26; a player's line in character names the party member it speaks as,
and the DM's and the agent's carries the `as` they gave, empty for plain
narration. It forwards a `WhisperAdded` when the look's `eyes` hold its
`from_actor_id` or one of its `to_actor_ids`, and withholds it otherwise, so a
whisper is written into the character logs it names and no other character log
(VTT-582, VTT-583), by the owner's ruling B-2 of 2026-10-22; who may append one
is SPEC-013's. It withholds `SceneCreated`, `ActorAdded` and `TokenPlaced`,
which `transitions` introduces; `TokenRemoved`, since `transitions` sends a
viewer that held the token a `TokenHidden` once `st` no longer has it;
`TokenHidden` and `SceneSeen`, which no command appends to the world (`grep -rn
'Envelope_TokenHidden{\|Envelope_SceneSeen{'` over the non-test Go under
`internal/` and `cmd/` prints `projection.go` and, for a resume's
`TokenHidden`, `internal/campaign/fanout.go`); `AdventureLoaded`, a no-op for
`engine.Apply` whose batch's events are each projected on their own; and
`TeamAdded`, `StanceChanged` and the logged `ActorTeamChanged`, so a log is
sent no team and no stance, and holds none (VTT-1286, VTT-1287; SPEC-030), and
learns of a change of team from `transitions` alone. It forwards `NoteUpserted`
when its visibility is `NOTE_VISIBILITY_PUBLIC` and withholds it for every
other value, `NOTE_VISIBILITY_UNSPECIFIED` included, so a note recorded without
a visibility is DM-only. It withholds `NoteDeleted`: `noteTransitions` sends a
viewer that holds the note the same bare `NoteDeleted` a note made secret gets,
and a viewer that does not hold it nothing, since its fold would refuse the
deletion and a key the viewer does not hold is the DM's. It forwards
`TokenMoved` when the token was on the board before the event and is in the
look after it, since a move names both its ends. What `Event` sends of it
carries no `reason` (`forwardable`), which its issuer wrote and the DM and the
agent read in the log. It forwards `DoorOpened` and `DoorClosed` when
`canSeeSquare` finds the square in the look and the actor the event names, if
any, is in `sighted` (`doorAct`, VTT-869). It forwards `AttackRolled` (attacker
and target), `AbilityUsed` (actor, targets and chosen actors, and none of its
`untold_actor_ids` the viewer's own, below), `ActorControlGranted`,
`ActorControlRevoked`, `ConditionApplied` and `ConditionRemoved` when every
non-empty actor id named is in `sighted`, so when the viewer saw each of them
before the event; what an event brings into sight arrives by introduction or by
correction instead. It forwards a `ResourceChanged`, a `ResourceAdded`, a
`ResourceRemoved`, a `ReferenceAdded`, a `ReferenceRemoved` and a
`ReferenceChanged` on that test only when the look's `party` holds the actor it
names (`sheetActor`), so a log is written no creature's sheet change, a log
whose eyes see the creature included (VTT-466, VTT-486, VTT-779, VTT-1032). So
the changed party member's own log is forwarded each of its reference events, a
reference to an ability included, and the resource event that comes in one
batch with an ability's addition or removal (SPEC-028), as is a log whose eyes
saw it before the event, unless that log's decision starts empty at the event,
and a log that did not see it is forwarded none and is brought to its resources
and its references by a correction at its next sight (VTT-779, VTT-1492,
VTT-1164). A use's own batch is forwarded event by event on these tests, so a
change a use makes to a party member's resource or item reaches a log that is
not sent the use. It forwards a `TokenDescribed` when the token was on the
board before the event, is in the look after it, and its name or notes differ
from what the viewer's fold holds of it (`tokenText`); a rewrite of a token out
of sight reaches the viewer as the token's present name and notes when it next
comes into sight (VTT-467). What `Event` sends of a `ResourceChanged`, a
`ConditionApplied` or a `ConditionRemoved` carries no `reason` or `source`
(`forwardable`): the cause names an ability, a threshold or a hand, and an
ability's user may be an actor the viewer does not see. It forwards
`ActorRemoved` when the actor it names is in `sighted`, so when the viewer saw
the actor before the event; a viewer that did not see it keeps it, gone, and a
fold that never held it would refuse its removal. Every other payload, and an
envelope with none, is `unrecognised`;
`TestEveryEnvelopePayloadArmHasAnExplicitRuling` walks the envelope's oneof and
fails on a payload `classify` answers `unrecognised`.

**What a log holds of a use.** `Event` hands `cutUse` the copy `forwardable`
made of an `AbilityUsed`, and the look's `party`. `cutUse` empties `compared`,
so no log is written what a roll was compared with (VTT-1246), and
`untold_actor_ids`, so no log is written that a use goes unnoticed. It clears
`reference_id` and `entry_id` unless the party holds the event's actor
(VTT-1248). `operandWithheld` judges an operand by its `scope` and, when it
carries one, by its `word_scope` as well, and withholds it when `scopeWithheld`
withholds either: the caster's or the item's scope unless the party holds the
event's actor, the target's scope unless the party holds the `target_id` the
operand is judged by, and no scope always. So an operand holding a number read
for a word a category gave is withheld whenever an operand of the scope that
category was read from would be (VTT-1430). From each roll `cutUse` removes
each operand so withheld, judged by the roll's `target_id` (VTT-1402). From
each roll it removes a reading any operand of which is so withheld, judged by
the reading's own `target_id` and not the roll's (VTT-1398); a reading that
read dice and literals alone is sent with its roll, and a roll is not otherwise
changed by its readings. A roll that lost an operand of its own loses its
`sides` too, since a die's size can be a value read from the sheet withheld
(VTT-1251), and is removed whole when it rolled no dice, since its total then
states that value (VTT-1250). A roll that lost neither an operand nor a reading
is sent as recorded. It removes from `lookups` each `Lookup` any operand of any
key of which is so withheld, judged by the lookup's own `target_id`, and sends
every other as recorded (VTT-1424); a key given by a number an earlier step
bound, and a key given by a label, each hold an operand of no scope, so a
lookup with such a key reaches no player and no spectator. What a `Lookup`
holds is SPEC-007's and what writes it SPEC-034's. `cutUse` changes nothing
else of the copy and nothing of the event it was copied from
(`TestACutUseKeepsEveryOtherFieldAndTheEventItWasCutFrom`). The world log holds
the whole record, and a DM and an agent are sent it
(`TestTheDMAndTheAgentAreSentAUsesWholeRecord`, SPEC-015).

**A use its target does not notice.** An ability may state that the one it is
used on does not notice (SPEC-035), and `Resolve` and `Continue` then write in
the use's `untold_actor_ids` every actor the use names but its user. `toldUse`
withholds such an `AbilityUsed`, and such a `UseAsked` by its `so_far`, from a
log whose own character is among them, whatever that character sees, save a
question asked of that very character, which has to reply (`questionUntold`).
It is withheld whether the use succeeded or not, by the owner's ruling of
2027-01-01, and every other log that saw the actors is sent it as any use.
`toldEnd` withholds a `UseReplied` the same way, by its own `untold_actor_ids`,
from a log that holds the question and whose character was not the one asked;
`questionTransitions` then tells that log only that its question closed. So a
use that first names a character by a reply leaves in that character's log the
questions asked before it was named, and their end (VTT-1506). What the use
changed on that character's sheet reaches its log as any change does, and no
entry says what caused it.

**What a log holds of a question.** `classify` forwards a `UseAsked` as it does
an `AbilityUsed`, on the actor, the targets and every actor chosen so far
(VTT-1453), and a `UseReplied` and a `UseBrokenOff` to a log whose fold holds
that use's question and to no other, whatever it sees (VTT-1455), a
`UseReplied` save where its character is not told of the use (above). A reply's
chosen actor the log does not see is cut from it. A reply names the option
chosen also to a log that was not sent the options. `cutQuestion` gives
`so_far` to `cutUse` and leaves the question whole for the log of the character
asked, but for offered actors it does not see. From any other log it cuts the
actors offered and `aims_at_enemy` (VTT-1464), the items offered and the actor
whose sheet holds them (VTT-1508), `conditions`, each figure with an operand
`operandWithheld` withholds, and every option when a condition has such an
operand, since what is missing among them tells its value (VTT-1454). A reply
that chose an item is sent with the item and its name to the log of the
character asked and without both to every other, and `cutItem` cuts both from
each earlier reply a question carries whoever reads it, since an earlier reply
does not say whom it was asked of (VTT-1508). `classify` withholds a
`QuestionClosed`, which no command appends to the world.

After a cause of any kind `questionTransitions` brings a log's question to the
world's. A log that holds one the world no longer waits on, and is not being
told its end by that cause, is sent a `QuestionClosed`, and so is one that
holds the open question when its character is not told of the use; a log that
sees everyone the open use names, whose character is told of it and that does
not hold its question is sent that `UseAsked`, cut the same way (VTT-1511).

**A perch.** `Perch` moves the projection to the eyes it is handed, rebuilds
its memory from the viewer's fold as `Event` does, and returns `transitions`
with no causing event against a fresh look of the state. So what the new eyes
see that the viewer's fold lacks is introduced, a held actor they see that
`sighted` does not hold, the new shoulder itself included, is corrected, or,
reshaped, withdrawn and introduced afresh, a token they do not see leaves the
board as a `TokenHidden`, a scene no eye stands in any more is reported dark,
and no terrain is withdrawn, since no frame withdraws it. What the fold never
held is served in full whenever it comes into sight. Its one production caller
is `Opening` (`grep -rn '\.Perch(' --include='*.go' internal cmd | grep -v
_test.go` prints only `projection.go`), which the fan-out's `opening` calls
with the world before the event and the team the log's actor is on after it.
`Opening` perches a fresh projection through no eyes onto an empty fold at
sequence 0 and so introduces exactly the party, each party member as
`unseenAs` gives it, on that team when it is the member's own and on no team
otherwise, with its controllers behind it and no condition (VTT-658, VTT-981,
VTT-1288; SPEC-021). So a log that opens for an actor already a party member
before its event holds its own character, until that event's frames, as it
holds a party member its eyes do not see, and those frames, through the log's
own eyes, bring it whole: by a withdrawal and an introduction when it has
attributes, categories, numbers per value or module data, and by a correction
otherwise, which brings its resources as `ResourceAdded` frames and its
references as `ReferenceAdded` frames. When a log opens so is SPEC-021's. In
every other opening (SPEC-021) the actor becomes a party member at that event,
whose frames introduce it whole as its own eye. A connection's switch calls no
`Perch`: it is sent the new log from its first entry (SPEC-015).

**The sequence every frame carries.** `Event` hands `transitions` the
event's sequence, and every frame it builds carries it, as the forwarded event
does: one event's frames share one sequence, and a condition an introduction
carries, or a change a correction carries, bears that frame's sequence, not
the one it was applied at. `Perch`'s frames carry the sequence it is handed.
A character log numbers every entry with its own sequence before it writes it
(SPEC-021).

**What this record does not decide.** Which logs are decided for, when, with
which fold and state, and what an entry carries are SPEC-021's; what a
connection is sent of a log, and `canSee`, are SPEC-015's. What a square can
see (walls, closed doors, objects that block sight, range and tolerance) is
`internal/sight`'s, which has no record. The payloads and their fields are
SPEC-007's; delivery is SPEC-011's; who may issue each command, the move gate,
the sight gate for a player's `use_ability`, and the refusal of an
`upsert_note` that names no visibility are SPEC-013's; what a party member is,
is `engine.IsPartyMember`'s; what each fold refuses is `engine.Apply`'s and
`client/src/fold.ts`'s.

## Consequences

A client author, and whoever changes the code, are bound by these:

- A roll in a log that is not the world's may hold no `sides` beside its
  `results`, so a client indexes `sides` only in a DM's or an agent's
  window.
- A log is still written, of a creature's roll that rolled dice, the
  expression, each die and the total, so a reader can subtract the dice
  from the total and count them; and of an outcome, the number it was
  stated from in `outcomes` and `outcome_summary`; and of a change a
  creature's use makes to a party member, its `delta`.
- A log is sent each reading that read dice and literals alone, so where
  a value it is not sent chose how many laps a count ran, or which arm of
  a `branch` ran, the number of readings under a roll says so, as the
  number of rolls made in such a lap does.
- What a `compare` step compared a number against is in `compared` and in
  no entry of `rolls`: its `against` holds no die and reads no bound name
  (SPEC-032, VTT-1322, VTT-1356). The category a `compare` step read is in
  `compared` too, and in no log but the world's.
- A lookup a log is sent that stands in an arm of a `branch` shows by its
  presence which arm ran, as a roll made in an arm does.
- A log is written an outcome's label whether or not it is sent the lookup
  whose word that label is: an `outcome` may state a lookup's word although
  the lookup is withheld, as it states a label a `compare` step bound.
- A character log folds in the order it is written, and one event can write
  several of its entries.
- A viewer learns of a scene, an actor or a token only from the projection's
  introductions, and is never introduced to one it holds; both folds refuse a
  second. A token that leaves sight is placed again when it returns.
- An actor the world adds again is introduced afresh when the viewer no longer
  holds its id, or holds one that differs from what it may be sent of the new
  actor in a field only `ActorAdded` writes: of a party member its name, module
  id, attributes, categories, numbers per value or module data, and not its
  resource names, minima, maxima or references, which are corrected, of any
  other actor its module id alone, and, against a party member the viewer holds
  with no attributes, categories, numbers per value or module data, whatever
  resources and references it holds, its name and module id alone (VTT-1152).
  It is corrected otherwise (VTT-1525), save a party member held so while the
  world's is a party member with attributes, categories, numbers per value or
  module data, which is withdrawn and introduced whole at its first sight
  (VTT-664). An id the world adds again as another is an actor the viewer never
  saw: a party member so added is introduced at once, without its sheet while
  no eye sees it, whatever the viewer saw of the actor that held the id before
  (VTT-658). A new party member is introduced at once, seen or not, since it is
  on every roster, without its sheet while no eye sees it, and a new creature
  when the viewer sees it. An id added again under the other kind with the same
  module id differs only as a kind change does, in either direction, so a new
  party member over a creature the viewer holds under that module id waits for
  sight like one (VTT-481).
- A character log holds a creature it has seen as one as its id, module id
  and kind, its controllers and its conditions, and is written no
  `ResourceChanged`, `ResourceAdded`, `ResourceRemoved`, `ReferenceAdded`,
  `ReferenceRemoved` or `ReferenceChanged` of it; a party member
  made a creature out of its sight is held as the log held it, whole when the
  log saw it and without its sheet when it never did, until the log next sees
  it (VTT-481, VTT-660). A token reaches it with its name and notes, and never
  its GM name or GM notes; a rewrite reaches it only in sight and only when
  the name or notes changed.
- A scene once introduced is never withdrawn, and its terrain arrives only as
  it is seen.
- The newest `SceneSeen` of a scene is the viewer's visible set there; an
  empty one means dark and forgets no terrain.
- A party member is on every character log's roster, seen or not, with the
  status it had when the viewer last saw it, or, when the viewer never saw
  it, as it was introduced: without its sheet, at the controllers and kind it
  had then (VTT-660).
- A kind change that alters what a log may hold of an actor, a creature made a
  party member or the reverse, re-introduces the actor at that event while it
  is in the log's sight: its tokens on the board are hidden, a bare
  `ActorRemoved` and the introduction follow, the tokens are placed again, and
  the forwarded grant comes last. Out of sight the log holds the actor as it
  last saw it, or as it was introduced when it never saw it, and the
  re-introduction waits until it next comes into sight (VTT-468, VTT-481, by
  the owner's ruling B-1 of 2026-10-22: event data follows sight strictly).
  What a log may hold of a party member includes its resources and references,
  which a creature's form lacks, so a kind change re-introduces an actor whose
  held form, or whose form at its new kind, holds a resource or a reference
  (`kindMovesList`); a log that saw, before the event, an actor with no name,
  attributes, categories, numbers per value, resources, module data or
  references is sent no withdrawal or introduction of it when the event
  changes its kind, and holds it at its new kind by the forwarded grant alone
  (VTT-1153). Any other kind change is status like the rest, corrected on
  sight, while an actor that becomes a party member is introduced to every
  viewer that does not hold it: with its present status and controllers when
  the viewer's eyes see it, and otherwise without its sheet, with its present
  controllers (VTT-658). Two viewers' rosters can therefore differ; whom a
  connection may watch is not a roster's but `WatchableChanged`'s (SPEC-015).
- A condition an introduction carries bears the introduction's sequence.
- A viewer hears of a resource, a condition, a control change, an attack, an
  ability's use, a reference added, changed or taken off, or a door opened or
  closed by an actor only while it sees every actor it names; of a use its
  character does not notice, only a question asked of that character or asked
  before the use named it; and of a resource changed, added or removed, or a
  reference added, changed or taken off, only of a party member; what changed
  meanwhile arrives as one correction when the actor comes into sight, or in
  its re-introduction when it is reshaped.
- No character log is sent an `ActorRemoved` or an `ActorAdded` of an actor
  because its resource names, minima or maxima differ from the world's while
  its kind does not change (VTT-1524): a `ResourceAdded` and a
  `ResourceRemoved`, those an ability's addition and removal carry included,
  reach a log forwarded, or as a correction's resource frames at sight, and a
  party member a log holds without its sheet, whose world's sheet has no
  attributes, categories, numbers per value or module data, is brought to its
  resources by a correction.
- No character log is sent an `ActorRemoved` or an `ActorAdded` of an actor
  because its references differ from the world's while its kind does not
  change (VTT-1069): a reference event reaches a log forwarded, or as a
  correction's reference frames at sight, or in the references an introduction
  made for another cause carries, and a party member a log holds without its
  sheet, whose world's sheet has no attributes, categories, numbers per value
  or module data, is brought to its references by a correction.
- In a character log, an entry with no event id is the projection's own (an
  introduction and the bare `ActorRemoved` before one, a correction, a token's
  departure or arrival, a door's correction, a `SceneSeen`, a note's bare
  `NoteDeleted`, a `QuestionClosed` or a `UseAsked` sent late) or an opening's
  or a resume's entry (SPEC-021); one with an event id is the event less its
  issuer and its cause, a whisper's other recipients, what `cutUse` removes of
  a use and `cutQuestion` of a question, and of a reply the chosen actor the
  log does not see, the item chosen by another, and whom the use is not told
  to.
- A change undone while the viewer did not see the actor sends nothing when
  it comes into sight.
- A party member removed while a log's character did not see it stays on that
  log's roster; `MayWatch` refuses a perch on it as an absent actor
  (SPEC-015).
- A forwarded `ActorRemoved` reaches only a viewer whose eye the actor is: a
  fold refuses the removal of an actor with a token on the board, so
  `remove_actor` takes the tokens first, and an actor no token stands for is
  seen only as an eye. A character log's one eye is its own character, whose
  removal pauses that log (SPEC-021), so no character log is written a
  forwarded `ActorRemoved`.
- An actor removed while the viewer did not see it stays in the viewer's fold,
  with the status it had when last seen, or as it was introduced when never
  seen. When the world adds its id again as another actor, a bare
  `ActorRemoved` precedes the introduction; added again as the same actor, it
  is corrected when it comes into sight, or, reshaped, withdrawn and
  introduced afresh. A bare `ActorRemoved` is sent only before that
  introduction, before a correction's re-introduction and before a reshaped
  actor's re-introduction (`withdraw`'s callers are `transitions`' actor walk
  and `correct`), which is also how a party member held with no attributes,
  categories, numbers per value or module data while the world's has some is
  brought at its first sight to the world's as `shownAs` gives it (VTT-1152);
  each time a `TokenHidden` for each of the actor's tokens on the board
  precedes it.
- A viewer's fold need not hold an actor's conditions and controllers, nor
  so its `controller_id`, in the server's order, and a
  corrected condition carries no source.
- A character log's fold holds no note whose visibility is not
  `NOTE_VISIBILITY_PUBLIC`; a public note made or changed while the log was
  paused is held as the log last had it, or not at all (SPEC-021). A note
  that stops being public and a note that is deleted reach it as the same
  bare `NoteDeleted`, so a player or a spectator cannot tell the two apart.
- A payload added to the contract needs an arm in `classify`, or no character
  log is written it and its event derives nothing there.
- Nothing may write to an envelope `Event` is handed: one appended event is
  one envelope, handed to every log's decision. Nor to the fold or the state
  it reads.
- The fold a caller hands `Event` stands for what the viewer holds, and is
  the projection's memory: it must be the fold of exactly what the viewer was
  written.
- A projection can be started at any prefix of the log from the world and the
  fold of what its viewer was sent, and sends what one fed from the first
  event sends.
- A whisper is written only into the character logs it names, and the world
  log, and each copy names its own character alone among the recipients.
  Whoever watches through that character, its player or anyone perched on it,
  reads it, an earlier one included, by the owner's ruling "Alla som ser genom
  Tobbe" of 2026-11-01.
- No file of `internal/perceive`, test files included, imports a package of
  this module but its own, `contract`, `engine` and `sight`;
  `.go-arch-lint.yml`'s `perceive` component allows the same.
- No envelope a player or a spectator is sent carries its own
  `participant_id` or `actor_role`, no `TokenMoved`, `ResourceChanged`,
  `ConditionApplied` or `ConditionRemoved` it is sent carries a `reason` or a
  `source`, and no `TokenDescribed` a `gm_name` or `gm_notes`; the DM and the
  agent are sent each event as the world log holds it.
- Sight range and tolerance are not supplied. A ruleset that supplies them
  passes them as arguments to `sight.VisibleFrom`; read off
  `Actor.Attributes`, they would be game-system vocabulary in platform code.

## Requirements

VTT-195, VTT-196, VTT-197, VTT-198, VTT-199, VTT-200, VTT-201, VTT-202,
VTT-203, VTT-204, VTT-205, VTT-206, VTT-209, VTT-210, VTT-212, VTT-213,
VTT-214, VTT-215, VTT-218, VTT-219, VTT-220, VTT-221, VTT-222, VTT-223,
VTT-224, VTT-227, VTT-233, VTT-235, VTT-236, VTT-237, VTT-238, VTT-239,
VTT-242, VTT-243, VTT-244, VTT-245, VTT-249, VTT-250, VTT-251, VTT-252,
VTT-262, VTT-272, VTT-273, VTT-311, VTT-312, VTT-361, VTT-362, VTT-363,
VTT-364, VTT-365, VTT-462, VTT-465, VTT-466, VTT-467, VTT-468, VTT-469,
VTT-478, VTT-481, VTT-486, VTT-488, VTT-582, VTT-583, VTT-584, VTT-658,
VTT-660, VTT-664, VTT-779, VTT-793, VTT-869, VTT-870, VTT-980, VTT-1032,
VTT-1033, VTT-1035, VTT-1069, VTT-1152, VTT-1153, VTT-1164, VTT-1246, VTT-1248,
VTT-1250, VTT-1251, VTT-1286, VTT-1287, VTT-1288, VTT-1289, VTT-1290, VTT-1291,
VTT-1292, VTT-1398, VTT-1402, VTT-1423, VTT-1424, VTT-1430, VTT-1453, VTT-1454,
VTT-1455, VTT-1464, VTT-1492, VTT-1506, VTT-1508, VTT-1511, VTT-1520, VTT-1524,
VTT-1525.
