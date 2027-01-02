# SPEC-021: Each party member's experience is a log of its own, written when the event is appended

## Status

Accepted. Implemented by `internal/campaign/fanout.go`
(`CharacterEntry`, `characterLog`, `causedEntry`, `CharacterLog`, `eyesOf`,
`isPartyMember`, `loadCharacterLogsLocked`, `fanOutLocked`, `logIDs`,
`trial`, `appendEntries`, `reanchor`, `record`, `resume`, `resumeScan`,
`resumesOf`, `observe`, `restartDecisionsLocked`, `opening`, `rulesetNamed`,
`openSession`)
and `internal/campaign/campaign.go` (`rebuildLocked`, `foldEvents`,
`Campaign.appendLocked`, `Campaign.SubscribeCharacter`,
`Campaign.WatchAppends`, `Campaign.Actors`, `Campaign.Close`),
over `internal/store/store.go`'s `character_events` table, `Entry`,
`CharacterEntry`, `AppendBatch`, `ReadCharacterAfter`, `readCharacterLocked`,
`ReadCharacterLogs`, `Store.chars` and `Close`,
`internal/store/subscribe.go`'s `subscriber` (`enqueue`, `pump`),
`SubscribeCharacter`, `NotifyCharacter`, `startSubscriber` and `enqueueAll`,
and over `perceive`'s `New`, `Resume`, `Event` and `Opening` (SPEC-016).
`internal/engine/apply.go`'s `Apply` writes and keeps an actor's kind in its
`ActorControlGranted` and `ActorControlRevoked` arms, and the descriptions of
`add_actor`, `grant_actor_control` and `revoke_actor_control` in
`tools/toolgen/main.go` tell the agent how a creature a player runs is
granted and taken back, and `internal/gateway/grantee.go`'s `granteeRefusal`
refuses a non-party grant to anyone who is neither the DM nor the agent, or
of an actor a player controls.
Pinned by `internal/store/character_log_test.go`,
`character_subscribe_test.go`, `qa_character_subscribe_test.go` and
`store_failure_test.go`,
`internal/campaign/character_log_test.go`,
`character_log_property_test.go`, `qa_character_log_test.go`,
`qa_companion_sheet_test.go`, `qa_pause_resume_test.go`, `property_test.go`,
`character_subscribe_test.go`, `qa_character_subscribe_test.go`,
`append_watch_test.go`, `qa_append_watch_test.go`,
`every_log_told_test.go`, `character_log_oracle_test.go`,
`resource_reopen_test.go`, `reference_reopen_test.go`,
`qa_reference_reopen_test.go`, `ruleset_named_log_test.go`,
`qa_ruleset_named_log_test.go` and `poison_internal_test.go`, by
`internal/perceive/resume_from_fold_test.go`, and, for a creature a player
runs, by `internal/gateway/creature_test.go`, `qa_creature_test.go`,
`grantee_test.go` and `qa_grantee_test.go`, `tools/toolgen/main_test.go` and
`internal/engine/actor_control_test.go`.

## Principles served

Principle 18 of `docs/blueprint.md`: a character's entries are written at the
event's append, the event's frames from the world after it and an opening's
or a resume's from the world before it, and no entry is changed or removed
once written.

## How it works

**What a character log is.** A party member (`engine.IsPartyMember`) gets a
log of its own in `character_events`, beside the world's `events`, from the
first event after which it is one; a campaign written before the table
existed opens each party member's log at its next append. Each entry carries
the log's own sequence, from 1, without gaps (VTT-321), and `world_seq`, the
world event at whose append it was written, or 0 for an entry no event
caused: an opening's or a resume's. `event_id` is not unique there. An entry
forwarded from the world keeps the world event's `event_id`, `session_id`
and `occurred_at`, so one world event seen by four characters is four
entries with one id. Every other entry carries none of the three, except
the `SessionStarted` of an opening or a resume, which carries the open
session's id. `Campaign.CharacterLog` reads one log from the store at every
call, so what it returns is the caller's.

**When a log is written.** `Campaign.appendLocked` validates the batch,
then `fanOutLocked` folds each envelope onto its own copy of the
world and walks, by id, every actor that has a log or is a party member after
the envelope. Nothing is written to an actor that is not a party member after
the event (VTT-316). For the others it writes, in order, any opening or
resume entries, then the frames `perceive.Projection.Event` gives through the
eyes `Eyes{Shoulder: id}`, handed the log's own fold after those entries and
the world after the envelope (VTT-319). The world rows and every entry go to
the store in one `AppendBatch`, one transaction, or none of them does
(VTT-315). The working copies of the logs are committed only once the store
holds the entries; a failed write leaves them as they were and resumes every
active decision from its log and the world it is in
(`restartDecisionsLocked`, VTT-325).

**The opening.** A log opens before the frames of the first event after which
its actor is a party member while its log is empty (VTT-981). It opens with
the present as the world stood before that event: the open session's
`SessionStarted`, with that session's id and name; then, when that world
names a ruleset, a `RulesetNamed` of the id, version and name it last names
(SPEC-026), the opening's first entry when no session is open; then each
party member, as `perceive.Opening` introduces it through no eyes, on the
team the log's actor is on after the event when that is the member's own and
on no team otherwise (SPEC-016, VTT-658, VTT-1288, VTT-1289); then a
`NoteUpserted` for each public note, by key. Nothing appended earlier is
forwarded into it. Its decision starts from nothing seen
(`perceive.New(eyes, nil)`), so the event's frames bring whole each party
member the log's eyes see (SPEC-016). An opening whose entries do not fold is
not written, and the log opens at the next event after which its actor is a
party member (`fanOutLocked` deletes it from its working copy). So a log
opens for an actor already a party member before its event only while the
store holds no entry of its log: for a campaign written before the
`character_events` table existed, after such an opening, and, after a reopen,
for a log whose opening event's frames did not fold either (VTT-320).
`c.logs` gains a log only from `loadCharacterLogsLocked`, which reads the
stored logs, and from a landed append (`Campaign.appendLocked`).

**A pause and a resume.** A log whose actor is not a party member after an
event, through a grant of another kind or the actor's removal, is paused: it
keeps what it has and is written nothing. When the actor is a party member
again, the log resumes without a second opening (VTT-982). Its first entries
end the session it holds open if the world, before the resuming event, holds
another or none, and start the world's open session, with its id and name, if
the log holds none or another; sessions that opened and closed during the pause
are not in the log. Then, when that world names a ruleset and the log's fold
names none or another id or version, a `RulesetNamed` of the world's
(SPEC-026); a fold that names the world's id and version is written none, and
keeps the name it holds. Then a `TokenHidden` for every token the log holds, by
id. Its decision starts from nothing seen, so the frames for the resuming event
place what it sees on its present square and correct each held actor in sight,
or withdraw and introduce afresh one that is reshaped (SPEC-016). A new actor
added under an old id continues that id's log, and is withdrawn and introduced
afresh, or corrected, by the comparison SPEC-016 states (VTT-1525, VTT-1152). A
question that closed during the pause is closed in the log, and one the world
waits on is told it, by the rule of SPEC-016 (VTT-1455, VTT-1511).

**A creature a player runs.** By the owner's rulings, of 2026-08-23 for a
creature charmed into a player's service and of 2026-10-19 for one they summon
or possess, a creature a player runs for a while is granted
`ACTOR_KIND_PARTY_MEMBER` for the run, and `ActorKind` in
`contract/vtt/v1/events.proto` has no other value for it: its values are
`ACTOR_KIND_UNSPECIFIED`, `ACTOR_KIND_PARTY_MEMBER` and `ACTOR_KIND_NON_PARTY`.
When the run ends the player's control is revoked and the creature is then
granted `ACTOR_KIND_NON_PARTY`, or it is removed: a player is granted only a
party member, and a non-party grant of an actor a player controls is refused
(VTT-913, VTT-926), so no grant leaves a player holding a creature, save two
grants racing (SPEC-013). Nothing in the code tells such a creature from any
other actor: its kind is the last one stated for it, by its `ActorAdded` or by
a grant, which writes it even when the participant already controls the actor
(VTT-391), and a revocation alone leaves a party member a party member
(VTT-392). Its log is therefore a party member's: it opens at the first event
after which the creature is a party member (VTT-981), is paused by an event
after which it is not, the non-party grant or the removal (VTT-316), and
resumes without a second opening when it is one again (VTT-982).
`grant_actor_control`'s `kind` tells the agent to grant such a creature
`ACTOR_KIND_PARTY_MEMBER`, and to end the run by revoking the player before
making it non-party (VTT-931); `revoke_actor_control`'s description tells it to
revoke the player first, since revoking alone leaves the creature a party
member (VTT-909); and `add_actor`'s tells it never to reuse an actor's id
(VTT-390). Either grant changes what every other log may hold of the creature,
its name, with its statblock once the log's eyes see it, or its id, module and
kind alone, so a log that sees it then is sent it again, and one that does not
is sent it again when it next sees it (SPEC-016, VTT-468, VTT-481).

**Frames that would not fold.** Each actor's frames are folded first onto a
copy of its log, each stamped with the sequence it will have. A set that does
not fold is not written, whole, while the world event and every other log
land; the decision then resumes from the log and the world after the event
(`perceive.Resume`), and `slog.Error` names the actor and the world sequence
(VTT-320).

**An anchored narration.** A `NarrationAdded` names its anchor in world
sequences. In a log, `reanchor` rewrites it onto the first and the last entry
of that log that a world event in the range caused, leaving out entries no
event caused; when none did, the narration is unanchored (VTT-322). When the
range spans a resume of the log, it names only what events at or after the
latest resume in the range caused, the resuming event's own frames included
(VTT-328). A resume's boundary is the world event that resumed the log. The
fan-out records it as it happens, and `Open` finds it with `resumeScan`, an
observer handed to the world's one fold, which records each event after
which a stored log's actor turns party member, the first included. A
reopened log therefore holds more resumes than the fan-out recorded, all at
or before its first caused entry, where none moves an anchor.

**The memory, and Open.** What the campaign holds of a log is its fold, its
last sequence, the decision that writes it (nil while paused), and the caused
entries and resumes the anchors are rewritten against. `Open` reads every
stored log, folds it, and refuses a log that does not fold, naming the actor
(VTT-327). An active log's decision resumes as `perceive.Resume(eyes, fold,
world)` (SPEC-016), so a reopen introduces nothing the log holds (VTT-324), a
log written while a party member's resources were added and removed
included
(`TestACampaignReopenedAfterResourcesAddedAndRemovedResumesEveryLog`), and
one written while a party member's references were added, changed and taken
off
(`TestACampaignReopenedAfterReferencesAddedChangedAndRemovedResumesEveryLog`,
`TestQARCACampaignReopenedAfterReferenceChangesResumesEveryLog`, VTT-1036). No
entry is changed or removed once written (VTT-326): `grep -rln
'character_events' --include='*.go' . | grep -v _test.go` prints only
`internal/store/store.go`, whose statements on the table are its `CREATE
TABLE`, the next-sequence query and the `INSERT` in `Store.appendLocked`, and
the two reads; none updates or deletes. Every log folds standalone at every
prefix (VTT-323).

**Following a log.** `Campaign.SubscribeCharacter(actorID, afterSeq,
buffer, noProgress)` follows one actor's log from a cursor in that log's own
sequence, as `SubscribeWithNoProgressTimeout` follows the world's, and
refuses while the campaign is poisoned (VTT-334). It holds the campaign's
mutex across `store.Store.SubscribeCharacter`, which reads the entries after
the cursor and registers the subscriber under one hold of the store's lock,
in a registry per actor beside the world's (`Store.chars`), so a
subscriber's dedupe compares the sequences of one log only (VTT-330). It
delivers the history, then each later entry, once and in order (VTT-329).
Its catch-up head is the last entry it queued before it returned, or the
cursor when it queued none (VTT-331); the cursor is taken unclamped, as the
world's subscription takes it. Any actor id can be followed, one with no
entries included. `appendLocked` delivers each entry it wrote through
`NotifyCharacter`, in the fan-out's order, after the world's envelopes and
after the live apply; a refused, failed or poisoning append delivers none
(VTT-332), and the mutex keeps a catch-up out of the window between the
store's commit and the live apply (VTT-333). An entry is accepted once the
subscriber's hand-off channel takes it; a subscription that leaves a waiting
entry unaccepted for its no-progress budget is closed, alone (VTT-336,
VTT-337), and each subscription has a budget of its own. Closing the
campaign closes the store, which ends every character subscription
(VTT-335). The world's subscription and this one share `startSubscriber` and
`enqueueAll`, which ignores an envelope of sequence 0.

**Watching appends.** `Campaign.WatchAppends` registers a channel of
capacity one in `c.watches` and returns it with a `stop` that removes it.
`appendLocked`, after the live apply and before both notify loops, sends each
watch a signal without blocking, so one waiting signal stands for any number
of appends (VTT-353, VTT-355); a refused, failed or poisoning append returns
before that loop and wakes nothing (VTT-354). `Close` closes every watch's
channel and clears the set (VTT-356); `stop` closes nothing. A poisoned
campaign refuses a watch (VTT-357), and so does a closed one (VTT-373).
`Campaign.Actors` returns a copy of the live actors, or nil while poisoned:
a reader that needs who is a party member and who controls whom takes it
without cloning the whole state. The gateway's log seats and their pumps
are the readers of both (SPEC-015).

**What this record does not decide.** What the decision gives an event is
SPEC-016's. The world's append, its validation and its poison contract are
`internal/campaign`'s, and one writer per campaign directory is SPEC-019's.
Which connection follows which log, and when it switches, is SPEC-015's:
outside `internal/campaign` and `internal/store`, `grep -rn
'CharacterLog(\|ReadCharacter\|SubscribeCharacter\|WatchAppends' --include='*.go'
internal cmd | grep -v _test.go` prints only `internal/gateway/seat.go`.

## Consequences

Whoever works on the campaign, the store or a reader of character logs is
bound by these:

- A character log is never rebuilt from the world. A fan-out defect is
  permanent for the logs it touched, so the decision fails closed: when its
  frames would not fold, the character misses them.
- After a drop, the next event that lands corrects what came into or left
  sight, the visible squares, the doors in sight and the status of each actor
  in sight, withdrawing and introducing afresh one that is reshaped
  (SPEC-016). A token that stays in sight keeps the square the log last held
  until its next forwarded move, nothing resends a note or a narration, and
  the next event can drop again while what the log lacks stays in sight.
- A session the log holds open after a drop, which the world has ended, makes
  the log miss the next `SessionStarted`: its fold keeps the old session open
  through the new one's events, though each of them carries the new
  session's id.
- A paused log misses every narration and every public note made during the
  pause, and every session that opened and closed in it; of the rulesets the
  world named during it, its resume brings the last one alone, and none when
  its fold already names that one's id and version.
- A creature possessed a second time resumes the log of the first
  possession (VTT-982).
- A creature added under the id of an earlier, removed actor continues that
  actor's log, if it had one, once it is a party member (VTT-982). Of an id
  an actor has had, `engine.Apply` and `adventure.Compile` refuse only one a
  live actor holds (`grep -rn 'already exists", a.ActorId\|collides with an
  existing actor' --include='*.go' internal cmd tools | grep -v _test.go`):
  `add_actor`'s description tells the agent never to reuse one (VTT-390), and
  an adventure's actor ids are checked against the live actors alone.
- Revoking a creature's last controller leaves it a party member, and its
  log is written on (VTT-392, VTT-319).
- A creature is made non-party only once no player controls it, save two grants
  racing: the agent revokes the player before the non-party grant, which is
  refused while a player controls it (VTT-926, SPEC-013). While a player runs
  it, it is moved as any party member of theirs is, by the move gate
  (SPEC-013), through the eyes SPEC-015 names.
- Entries of one log share `event_id`s with the world and with other logs;
  nothing may treat `character_events.event_id` as unique.
- An entry's `world_seq` is provenance and the anchors' key, never folded and
  never sent on the wire.
- Every append runs the decision once per party member and envelope, under
  the campaign's mutex; the owner accepted that cost on 2026-10-16.
- A character subscription waits for an append in progress, its fan-out
  included, and an append, `State` and `CharacterLog` wait for a
  subscription's catch-up, read under the campaign's mutex.
- A watcher woken is told only that something was appended: it reads what
  changed, and a wake raised while it was busy is the same wake as the one
  waiting.
- The store keeps a registry key, until it closes, for every actor id it
  subscribed and every actor id `NotifyCharacter` was called with; a call
  after `Close` makes one again.
- The mutation gate does not reach the registry per actor: one registry
  shared by every log is no mutant it makes, so VTT-330 is held by the tests
  in its row and nothing else.

## Requirements

VTT-315, VTT-316, VTT-319, VTT-320, VTT-321, VTT-322, VTT-323, VTT-324,
VTT-325, VTT-326, VTT-327, VTT-328, VTT-329, VTT-330, VTT-331, VTT-332,
VTT-333, VTT-334, VTT-335, VTT-336, VTT-337, VTT-353, VTT-354, VTT-355,
VTT-356, VTT-357, VTT-371, VTT-372, VTT-373, VTT-390, VTT-391, VTT-392,
VTT-909, VTT-931, VTT-980, VTT-981, VTT-982, VTT-1036, VTT-1288, VTT-1289,
VTT-1455, VTT-1511, VTT-1525.
