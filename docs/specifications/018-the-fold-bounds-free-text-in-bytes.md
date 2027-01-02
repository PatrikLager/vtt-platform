# SPEC-018: The fold bounds an event's free text and ids in bytes

## Status

Accepted. Implemented by `internal/engine/apply.go` (the const block with
`maxNoteKeyBytes`, `maxNoteTitleBytes`, `maxTextBytes`, `maxNarrationAsBytes`,
`maxMoveReasonBytes`, `maxNameBytes` and `maxIDBytes`, and `Apply`'s
`SessionStarted`, `SceneCreated`, `ActorAdded`, `TokenPlaced`, `TokenMoved`,
`NarrationAdded`, `WhisperAdded`, `NoteUpserted`, `AdventureLoaded`,
`RulesetNamed`, `AbilityUsed`, `ConditionApplied`, `ResourceAdded`,
`ActorControlGranted` and `ActorControlRevoked` arms, the last two through
`controlTarget`, `keyLength` for an actor's keys and, through `categoryWords`
and `perValueWords`, for the words its categories and its numbers per value
hold, and the `ReferenceAdded`, `ReferenceRemoved` and `ReferenceChanged`
arms, which bound no field of a reference), `internal/engine/waiting.go`
(`openQuestion`, for a question and its use, and `replyToQuestion`, for a reply's
text) and its TypeScript mirror
`client/src/fold.ts` (`checkLen`, `checkKeys` for an actor's keys and
`checkWords` for the words its categories and its numbers per value hold, the
same arms, the control arms through `requireControlTarget`, and the
`referenceAdded`, `referenceRemoved` and `referenceChanged` arms); mirrored
for an adventure's notes, opening narration, names and ids by
`internal/adventure/load.go`'s constants and for a map's name and ids by
`internal/mapdef/load.go`'s `maxNameBytes` and `maxIDBytes`, for a map's and
an adventure's scene objects' ids by `internal/mapdef`'s `CheckObjectIDs`,
which both loaders call, and for a ruleset's ability, condition and catalogue
entry ids, property keys, form keys, place keys and places' states by
`internal/rules/load.go`'s `maxIDBytes`, and for its procedure ids and its
steps' labels by the same constant in `internal/rules/procedure.go`
(`loadProcedure`, `checkLabel`), which the ruleset schemas in
`internal/rules/schema/` state, and for a ruleset's manifest id, version and
name by its `checkManifestBounds`, with `maxIDBytes` and `maxNameBytes`;
stated to an agent by `tools/toolgen/main.go`'s `manifest` for `move_token`'s
`reason`, `add_actor`'s actor `name`, `actorId`, `moduleId`, `attributes`,
`categories`, `perValue` and `resources`, `start_session`'s `name`,
`place_token`'s `tokenId` and `add_whisper`'s `text`.
`internal/engine/qa_reference_fold_test.go`'s
`TestQARFReferenceAddedBoundsNoLength` holds that the server's fold keeps a
reference whose id, entry, place and state are each longer than `maxIDBytes`,
and `internal/gateway/qa_reference_commands_test.go`'s
`TestQARC2WithNoRulesetAnEntryPlaceAndStateAreNotRead` that, with no ruleset
served, `add_reference` appends a reference whose entry, place and state are
each past that bound and one whose id is, and `change_reference` a place and a
state past it; no test holds the client fold's half. Pinned by
`internal/engine/apply_test.go`, `apply_boundary_test.go`,
`move_reason_internal_test.go`, `name_bound_internal_test.go`,
`id_bound_internal_test.go`, `resource_change_test.go`,
`qa_resource_change_test.go`, `internal/campaign/qa_id_bound_test.go`,
`internal/gateway/server_test.go`, `qa_move_reason_bound_test.go`,
`qa_name_bound_test.go`, `qa_id_bound_test.go`,
`client/test/fold-rejections.test.ts`, `fold-resources.test.ts`,
`qa-resource-change.test.ts`, `qa-move-reason-bound.test.ts`,
`qa-name-bound.test.ts`, `qa-id-bound.test.ts`,
`internal/adventure/format_test.go`, `load_test.go`, `qa_name_bound_test.go`,
`qa_id_bound_test.go`, `internal/mapdef/load_test.go`, `installed_test.go`,
`qa_name_bound_test.go`, `qa_id_bound_test.go`, `internal/rules/load_test.go`,
`resolve_test.go`, `id_bound_internal_test.go`, `qa_ruleset_bound_test.go`,
`qa_property_format_test.go`, `forms_test.go`, `qa_forms_test.go`,
`catalogue_test.go`, `qa_catalogue_test.go`, `places_test.go`,
`qa_places_test.go`, `internal/engine/qa_ruleset_bound_test.go`,
`internal/engine/door_opener_test.go`,
`internal/engine/qa_door_opener_test.go`,
`client/test/qa-door-opener-fold.test.ts`,
`internal/gateway/qa_ruleset_bound_test.go`,
`internal/campaign/qa_ruleset_bound_test.go`,
`client/test/qa-ruleset-bound.test.ts`,
`internal/engine/ruleset_named_test.go`,
`internal/engine/qa_ruleset_named_test.go`,
`internal/rules/ruleset_version_test.go`,
`internal/rules/qa_ruleset_version_test.go`,
`cmd/vtt/ruleset_named_dump_test.go`, `client/test/qa-ruleset-named.test.ts`,
`internal/engine/qa_cmd_id_bound_test.go`,
`internal/gateway/qa_cmd_id_bound_test.go`,
`internal/mapdef/qa_cmd_id_bound_test.go`,
`internal/adventure/qa_cmd_id_bound_test.go`,
`internal/campaign/qa_cmd_id_bound_test.go`,
`client/test/qa-cmd-id-bound.test.ts`, `internal/campaign/qa_whisper_test.go`,
`internal/gateway/qa_whisper_test.go`, `client/test/qa-whisper.test.ts` and
`tools/toolgen/main_test.go`.

## Principles served

Principle 5 of `docs/blueprint.md`: a bound may be raised and never lowered,
and a field the log can already hold gains one only on one of the two
tests in How it works, since a bound added later refuses every log that
already holds a longer value; a field whose value becomes a key the table
already bounds carries that bound from the change that adds the field, and
so does a field whose value is copied from a file whose loader holds the
same bound.

## How it works

**The fields in this table are bounded, each in UTF-8 bytes, inclusive.**

| Field | Bound | May be empty |
|---|---|---|
| `NoteUpserted.key` | 128 (`maxNoteKeyBytes`) | no |
| `NoteUpserted.title` | 256 (`maxNoteTitleBytes`) | yes |
| `NoteUpserted.text` | 8192 (`maxTextBytes`) | no |
| `NarrationAdded.text` | 8192 (`maxTextBytes`) | no |
| `NarrationAdded.as` | 256 (`maxNarrationAsBytes`) | yes |
| `WhisperAdded.text` | 8192 (`maxTextBytes`) | no |
| `UseReplied`'s `Given.text` | 8192 (`maxTextBytes`) | yes |
| `UseAsked`'s `Question.wording` | 256 (`maxNameBytes`) | no |
| `UseAsked`'s `Question.Option.name` | 256 (`maxNameBytes`) | yes |
| `UseAsked`'s `Question.Option.label` | 128 (`maxIDBytes`) | yes |
| `UseAsked.use_id` | 128 (`maxIDBytes`) | no |
| `UseAsked`'s `AbilityUsed.ability_id` | 128 (`maxIDBytes`) | no |
| `TokenMoved.reason` | 256 (`maxMoveReasonBytes`) | yes |
| `SessionStarted.name` | 256 (`maxNameBytes`) | yes |
| `SceneCreated.name` | 256 (`maxNameBytes`) | yes |
| `ActorAdded`'s `Actor.name` | 256 (`maxNameBytes`) | yes |
| `AdventureLoaded.name` | 256 (`maxNameBytes`) | yes |
| `RulesetNamed.name` | 256 (`maxNameBytes`) | no |
| `TeamAdded.name` | 256 (`maxNameBytes`) | no |
| `SceneCreated.scene_id` | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.actor_id` | 128 (`maxIDBytes`) | no |
| `TokenPlaced.token_id` | 128 (`maxIDBytes`) | no |
| `AdventureLoaded.adventure_id` | 128 (`maxIDBytes`) | no |
| `RulesetNamed.ruleset_id` | 128 (`maxIDBytes`) | no |
| `TeamAdded.team_id` | 128 (`maxIDBytes`) | no |
| `RulesetNamed.version` | 128 (`maxIDBytes`) | no |
| `ConditionApplied.condition_id` | 128 (`maxIDBytes`) | no |
| `AbilityUsed.ability_id` | 128 (`maxIDBytes`) | no |
| `ActorControlGranted.participant_id` | 128 (`maxIDBytes`) | no |
| `ActorControlRevoked.participant_id` | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.module_id` | 128 (`maxIDBytes`) | yes |
| `ActorAdded`'s `Actor.resources` keys | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.attributes` keys | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.categories` keys | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.categories` values | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `Actor.per_value` keys | 128 (`maxIDBytes`) | no |
| `ActorAdded`'s `PerValue.numbers` keys | 128 (`maxIDBytes`) | no |
| `ResourceAdded.resource` | 128 (`maxIDBytes`) | no |
| `SceneCreated`'s `SceneObject.object_id` | 128 (`maxIDBytes`) | no |
| `SessionStarted`'s `Envelope.session_id` | 128 (`maxIDBytes`) | no |
| `TokenMoved.scene_id` | 128 (`maxIDBytes`) | no |

`engine.Apply` measures each with `len`, which counts bytes, and refuses a
field over its bound, or empty where it may not be, with an error naming the
field, the bound and the length (`engine: move reason must be at most 256
bytes, got 257`; `engine: note key must be 1-128 bytes, got 0`), except an
`ActorAdded` whose actor id is empty, which is refused as `engine: actor_added
requires an actor with an id`, a control event whose participant id is empty,
refused as `engine: actor_control_granted requires a participant id` or its
`actor_control_revoked` twin, and a key of an actor's `resources`,
`attributes`, `categories` or `per_value`, a value its `categories` hold and a
key of a `PerValue`'s `numbers`, each of whose refusals names the longest such
key's or word's length, or 0 when any is empty, however long the others are. A
`TokenMoved` is checked for a known token, then for a destination at all, then
its reason, then its scene id. A `SceneCreated` is checked for its id, then a
duplicate, then its name, then each object in turn, its id's length and then
whether an earlier object has the same id, a repeat refused as `engine: object
"<id>" appears twice in scene "<scene>"`; an `ActorAdded` for an actor with an
id, then the id's length, a duplicate and a declared controller, then its
name, then its module id, its resource names, its attribute names, its
category names, the values its categories hold, the names of its numbers per
value and the words those numbers stand under (VTT-1421), and then whether a
reference's id is empty (SPEC-028); a `TokenPlaced` for its id, then a
duplicate, a known scene, a known actor and a position; an `AdventureLoaded`
for its id, then its name; a `RulesetNamed` for its ruleset id, then its
version, then its name, each refused empty as it is past its bound (`engine:
ruleset name must be 1-256 bytes, got 0`); a `ConditionApplied` for its
condition id, then a known actor, then a duplicate; a `ResourceAdded` for its
resource name, refused as `engine: resource name must be 1-128 bytes, got
<n>`, then a value, then a known actor, then a resource the actor already
holds; an `AbilityUsed` for its ability id alone; a `WhisperAdded` for its
text, then each of its `to_actor_ids` and then its `from_actor_id`, when it
has one, for a known actor, refused as `engine: whisper names unknown actor
"<id>"`; a `SessionStarted` for an open session, then its name, then its
session id; a control event for a participant id, then its length, then a
known actor. `ResourceAdded.resource` becomes a key of the actor's
`resources`, so it has the bound `ActorAdded`'s resource keys have. The fields
of the table are the only texts `apply.go` bounds above; beyond them it
requires a scene's object ids to be distinct and a reference's id to be
non-empty in an `ActorAdded`'s actor and in a `ReferenceAdded` (SPEC-028),
each with no bound on its length. Every other text has no bound of its own in
the fold, and what holds each is below.

**A text outside the table has no bound of its own, by decision.** A field
joins the table when one of two things is shown. The first is that a role other
than the DM and the agent can put text it chose into the field in the log,
other than an id that `engine.Apply` or `Resolve` requires to name something
already folded or declared by the loaded ruleset, or an option's label the open
question offers. The second is, by a test or a recipe, that a value of the
field written for play rather than built to reach a limit, by a command or a
file, breaks a frame, a view or a refusal that a participant other than its
writer receives; a file's writer is whoever installs it. The DM, the agent and
whoever installs a file are trusted with a text's length as they are with its
content. A field whose value becomes a key of a field the table bounds carries
that bound, without either test, from the change that adds the field:
`ResourceAdded.resource` becomes a key of `Actor.resources`, and were it longer
than an `ActorAdded` lets those keys be, the world could hold an actor whose
`ActorAdded`, carrying the whole sheet into a character log, both folds refuse.
A field whose value the server copies from a file whose loader holds the same
bound carries that bound, without either test, from the change that adds the
field's event: `RulesetNamed`'s ruleset id, version and name are copied from
the served ruleset's manifest, which `checkManifestBounds` holds to
`maxIDBytes`, `maxIDBytes` and `maxNameBytes` (SPEC-024), so the entry naming a
served ruleset folds (SPEC-026). No field outside the table meets the first:
each of SPEC-013's player cells puts text it chose into the log only as a field
of the table or as an id or an option's label that `engine.Apply`, `Resolve` or
`Continue` looks up, `add_whisper`'s text as a field of the table and its
whisperer as such an id, also where `Resolve` copies that id into another field
of `AbilityUsed` or a reason, and the spectator's one cell, `set_viewpoint`,
appends nothing. What holds each text instead:

| Field | What holds it |
|---|---|
| `TokenMoved.token_id`, `TokenPlaced.scene_id`, `TokenPlaced.actor_id`, `TokenRemoved.token_id`, `ActorRemoved.actor_id`, `DoorOpened.scene_id`, `DoorClosed.scene_id`, `DoorOpened.actor_id` when not empty, `DoorClosed.actor_id` when not empty, `ResourceChanged.actor_id`, `ResourceChanged.resource`, `ResourceAdded.actor_id`, `ResourceRemoved.actor_id`, `ResourceRemoved.resource`, `ConditionApplied.actor_id`, `ConditionRemoved.actor_id`, `ConditionRemoved.condition_id`, `NoteDeleted.key`, `ActorControlGranted.actor_id`, `ActorControlRevoked.actor_id`, `TokenDescribed.token_id`, `WhisperAdded.to_actor_ids`, `WhisperAdded.from_actor_id`, `ReferenceAdded.actor_id`, `ReferenceRemoved.actor_id`, `ReferenceChanged.actor_id`, `TeamAdded`'s `TeamStance.team_id`, `StanceChanged.team_a`, `StanceChanged.team_b`, `ActorTeamChanged.actor_id` | `engine.Apply` refuses a value that names nothing it has folded, so each equals an id or a name the table bounds |
| `Actor.team_id`, `ActorTeamChanged.team_id` | `engine.Apply` refuses no value of either (SPEC-030); `teamRefusal` refuses an `add_actor` and a `set_actor_team` naming a team the campaign does not hold, and `Compile` writes a team its adventure's manifest lists, so on the world's log each is empty or equals a team id the table bounds |
| `Actor.controller_id`, `Actor.controller_ids` | `engine.Apply` refuses an `ActorAdded` that declares either, and fills them from `ActorControlGranted.participant_id` |
| `AbilityUsed.actor_id`, `AbilityUsed.target_ids`, `AbilityUsed.Outcome.target_id` | `Resolve` refuses a value that names no folded actor |
| `ResourceChanged.buffer_of`, `ResourceChanged.spilled_from` | `Resolve` writes each from a resource property's key, which `internal/rules/load.go` bounds at `maxIDBytes`, or none |
| `AbilityUsed.untold_actor_ids`, `UseReplied.untold_actor_ids` | `Resolve` and `Continue` write each from the actors the use names, which the fold holds |
| `AbilityUsed.Outcome.result` | `Resolve` writes a label a step of the ruleset binds, which `checkLabel` in `internal/rules/procedure.go` bounds at `maxIDBytes` |
| `ConditionApplied.source`, `ResourceChanged.reason`, `ConditionRemoved.reason` | `Resolve` writes each as `ability:` followed by an ability id and the label of a branch's arm, `effect` or `usage`, or as `threshold:` followed by a resource property's key; `loadAbility` and `checkLabel` in `internal/rules/procedure.go` bound the id and the label, and `internal/rules/load.go` the key; `ToEvent` writes a `remove_condition`'s reason as `manual` |
| `AbilityUsed.outcome_summary`, `AbilityUsed.Roll.expression`, `AbilityUsed.Reading.expression` | `Resolve` writes the first from an ability's display name, each target's id and, for each outcome stated for that target, its label and its number, and the second from the expressions of the ruleset's compiled steps, in `rolls` and in `compared`, and the third from a reading as a compiled step holds it; no loader bounds a display name or an expression |
| `AbilityUsed.Roll.target_id`, `AbilityUsed.Reading.target_id` | `Resolve` writes the id of a target it has found among the folded actors, or none |
| `AbilityUsed.Operand.key`, `AbilityUsed.Operand.Part.name` | `Resolve` writes the first from a key a compiled expression reads, or from a name a step bound, and the second from a derived property's part name, all the ruleset's; `internal/rules/load.go` bounds a property's key at `maxIDBytes`, and no loader bounds a bound name or a part's name |
| `AbilityUsed.Operand.word` | `Resolve` writes a category's value as a sheet or a catalogue entry holds it, the value a number written per value was read for, or the label a lookup's key was given by; both folds bound a sheet's category values and per-value words at `maxIDBytes`, `internal/rules/load.go` bounds a category's value keys there, and `checkLabel` a label |
| `AbilityUsed.Lookup.chart`, `AbilityUsed.Lookup.Key.name`, `AbilityUsed.Lookup.Key.word`, `AbilityUsed.Lookup.word`, `AbilityUsed.Lookup.Number.name`, `AbilityUsed.Lookup.target_id` | `Resolve` writes the chart's id, each key's name and each number's name as the chart declares them, which `writtenName` in `internal/rules/chart.go` bounds at `maxIDBytes`; a key's word as the first row says of an operand's, or as one of the chart's own words, which `writtenName` bounds; the answer's word, which `checkLabel` bounds; and the lap's target, the id of a folded actor, or none |
| `AbilityUsed.reference_id`, `AbilityUsed.entry_id` | `Resolve` writes the first only when the acting actor's sheet holds a reference of that id, and the second from that reference's entry, which it requires the catalogue to hold; so the first has the bounds of the `Actor.references` keys' row, and `internal/rules/load.go` bounds the second at `maxIDBytes` |
| `UseReplied.use_id`, `UseBrokenOff.use_id`, `QuestionClosed.use_id`, `AbilityUsed.use_id` | the folds refuse an end of any but the open question, so each of the first three equals a `UseAsked.use_id`; `Continue` copies the last from it |
| `Given.option`, `Given.options`, `Given.name`, `Given.chosen_names`, `Given.target_id`, `Given.reference_id`, `AbilityUsed.chosen_target_ids` | `Continue` accepts an option or an item the question offers and an actor the fold holds, and writes the names from the question (SPEC-035) |
| `Question.name`, `Question.asked_actor_id`, `Question.about_target_id`, `Question.target_ids`, `Question.sheet_actor_id` | `ResolveSeen` and `Continue` write the first from the name a compiled step binds, which no loader bounds, and the others from folded actors |
| `Question.Item.reference_id`, `Question.Item.entry_id`, `Question.Item.place`, `Question.Item.name` | `ResolveSeen` and `Continue` write the first three from a reference on a folded actor's sheet, so each has the bounds of its row below, and the last from the catalogue entry's name, which no loader bounds |
| `TileRef.kind`, `TileRef.material` | `BuildSceneCreated` writes them from `StandardTile`'s vocabulary |
| `TileRef.art`, `SceneObject.art` | `BuildSceneCreated` writes an art id only when `internal/artlib` resolves it, and `isArtID` refuses one longer than `maxArtIDLen` |
| `SceneCreated.tiles` keys | `BuildSceneCreated` writes a key only for a square of the grid |
| `TokenHidden.token_id`, `SceneSeen.scene_id`, `SceneSeen.tiles`, `SceneSeen.visible` | none reaches the log: `internal/perceive/projection.go` builds them for one viewer from folded state, and `internal/campaign/fanout.go`'s `resume` a `TokenHidden` for each token a resuming log holds (SPEC-016, SPEC-021) |
| `Envelope.event_id`, `Envelope.participant_id`, `Envelope.actor_role`, and `Envelope.session_id` but a `SessionStarted`'s | the server writes them: `newEventID`, the issuing participant's id and role, and `stampSessionIDAgainst`, which writes the open session's id or none |
| `AttackRolled.attacker_id`, `AttackRolled.target_id`, `AttackRolled.expression`, `AttackRolled.versus`, `AttackRolled.outcome`, `Modifier.source` | nothing in production writes an `AttackRolled`, and `engine.Apply` reads none of it |
| `SceneObject.kind` | nothing: it is a map's or an adventure's object `kind`, which no loader checks, and the fold keeps it; `describeBlockage` clips it where a player's move refusal names it (SPEC-013) |
| `TokenPlaced.name`, `TokenPlaced.notes`, `TokenPlaced.gm_name`, `TokenPlaced.gm_notes`, and the same four on `TokenDescribed` | the WebSocket frame alone (`maxWSFrameBytes`, SPEC-011) for `place_token` and `describe_token`, commands of the DM and the agent, and nothing for a placement in a map or an adventure file, which no loader bounds; the fold keeps each |
| `Actor.module_data` | the WebSocket frame alone (`maxWSFrameBytes`, SPEC-011): `add_actor`, a command of the DM and the agent, is its one writer, and the fold keeps it; its shape is a rule module's (SPEC-007) |
| `Actor.references` keys, `ReferenceAdded.reference_id` | both folds refuse an empty one, and so do `add_actor` and `add_reference`, with a ruleset served or none, and `adventure.Load` (SPEC-028); otherwise the WebSocket frame alone (`maxWSFrameBytes`, SPEC-011), for `add_actor` and `add_reference`, commands of the DM and the agent, and nothing for an adventure's actor file, whose loader does not bound one; an ability that adds an item or moves one to another sheet writes the entry's id or the id the item had, and a number after it where the sheet holds that id (`resolveState.freeID`); neither fold bounds its length, and each keeps it |
| `Reference.entry_id`, `Reference.place`, `Reference.state`, `ReferenceChanged.place`, `ReferenceChanged.state` | with a ruleset served, `add_actor`, `adventure.Load`, `add_reference` and `change_reference` refuse an entry the catalogue does not hold, or in a place that holds abilities an ability the ruleset does not hold, a place the ruleset does not declare and a state its place does not name (SPEC-028), and `internal/rules/load.go` bounds an entry id, a place key and a state, and `internal/rules/procedure.go` an ability id, at `maxIDBytes`; with none, the WebSocket frame alone (`maxWSFrameBytes`, SPEC-011), for `add_actor`, `add_reference` and `change_reference`, commands of the DM and the agent, since `vtt serve` loads no adventure without a ruleset; a use writes an entry, a place and a state its ruleset declares; neither fold bounds any of them, and each keeps them |
| `ReferenceRemoved.reference_id`, `ReferenceChanged.reference_id` | both folds refuse an id the actor's sheet does not hold, so it equals a key of that actor's `Actor.references` and has that row's bounds |

The cells that say nothing or none rest on these searches, each a `git grep`
over `'*.go' ':!*_test.go' ':!contract/gen' ':!contract-spike'`: `-E
'TokenHidden\{|SceneSeen\{'` prints only `internal/perceive/projection.go` and,
for a resume's `TokenHidden`, `internal/campaign/fanout.go`'s `resume`;
`'AttackRolled{'` prints nothing; `-E 'ModuleData *(:|=)[^=]'` prints nothing,
so a `module_data` reaches the log only inside an `add_actor`'s actor, which
`ToEvent` copies whole; and `-E 'o\.Kind|obj\.Kind' -- internal/mapdef
internal/adventure ':!*_test.go'` prints only the loader's and
`BuildSceneCreated`'s copies of an object's `kind`. `grep -n -E
'len\([^)]*(Name|Expr|Src|Description)[^)]*\) >' internal/rules/load.go` prints
only `checkManifestBounds`' bound on the manifest's `name`; and `-E
'len\([^)]*(Name|Notes)[^)]*\) >' -- internal/mapdef internal/adventure
internal/engine ':!*_test.go' ':!*/testdata/*'` prints only the bounds on a
session's, a scene's, an actor's, an adventure's and a map's name, none on a
token's text. `Reference -- internal/engine ':!*_test.go'` prints only
`ActorAdded`'s refusal of a reference with an empty id and lines of the
`ReferenceAdded`, `ReferenceRemoved` and `ReferenceChanged` arms, none of which
measures a length, and `grep -n -E
'checkLen\("[^"]*(reference|entry|place|state)' client/src/fold.ts` prints
nothing, so neither fold bounds a field of a reference. `-E
'Envelope_Reference(Added|Removed|Changed)\{'` prints `ToEvent`'s, for
`add_reference`, `remove_reference` and `change_reference`, those of a use that
changes an item, in `internal/rules/items.go` (SPEC-032), the projection's
correction, which copies a reference of the world's sheet into a character log
(SPEC-016), and `internal/eventgen`'s draws for property tests.

A string a map, an adventure or a ruleset file carries and its loader does not
bound is under the same decision: a ruleset's display names, descriptions, an
ability's, a form's, its tally's, a place's and a catalogue entry's among them,
the names of a derived property's parts, expressions, a part's among them, a
procedure's parameter names and the names its steps bind, its manifest's
`free_usage_name`, its sheet's page and section names, and its guide; a map's
or an adventure's `overrides` values and objects' `kind` and `art`; a map's or
an adventure's placement `name`, `notes`, `gm_name` and `gm_notes`; and a map's
placement `actor_id`. Where one reaches the log, it is only as a field of the
tables above. A ruleset's manifest id, version and name are not among them:
each reaches the log as a field of `RulesetNamed` in the first table
(SPEC-026), and `checkManifestBounds` refuses a manifest whose id or version is
longer than `maxIDBytes` or whose name is longer than `maxNameBytes`
(SPEC-024). Through `/api/ruleset` (SPEC-012), a ruleset's manifest
`free_usage_name`, its conditions', properties', forms', tallies', places' and
catalogue entries' display names and descriptions, its sheet's page and section
names and each derived property's parts' names and expressions reach every
participant, and an ability's display name and description reach the DM, the
agent and a player who controls an actor whose sheet holds it by reference; its
guide reaches the DM and the agent through `/api/ruleset/guide`. Through
`/api/derived` (SPEC-012), a part's name reaches the DM, the agent and whoever
controls the actor asked about, beside the part's value or in the words of a
fault (SPEC-029). Through an `AbilityUsed`'s operands it reaches also each log
that is sent one (SPEC-016). `checkManifestBounds` reads no part, and
`loadParts` bounds neither a part's name nor its expression; `Parse` holds an
expression's nesting to `maxExprDepth` and not its length (SPEC-024). A refusal
that quotes such a value, or an id a command gave that names nothing, goes to
the issuer of the command that met it (SPEC-013), or, when a file is refused at
boot, to whoever starts the server.

**The refusal reaches the issuer.** `campaign.Append` folds the envelope
before it persists anything and returns the fold's error, so a command whose
event exceeds a bound is answered ok=false with that text and appends nothing
(SPEC-013's command path, VTT-161, VTT-162). A log that already holds such an
event does not fold, so `campaign.Open` refuses it.

**The client's fold mirrors every bound.** `fold.ts` calls `checkLen(what, s,
min, max)` for each field of the first table, an actor's resource and
attribute names one by one and, through `checkKeys` and `checkWords`, its
category names, the values its categories hold, the names of its numbers per
value and the words those stand under (VTT-1421), with the same numbers as
literals, in the same order within each arm; `checkLen` counts UTF-8 bytes
with `TextEncoder`, as Go's `len` does, and throws `FoldError` reading
`<field> exceeds <max> bytes` or `<field> is shorter than <min> bytes`.
Nothing ties a literal to its Go constant but each side's tests.

**Other mirrors.** `internal/adventure/load.go` holds its own copies of
`maxNoteKeyBytes`, `maxNoteTitleBytes` and `maxTextBytes`, which
`TestSizeCapsMirrorEngine` pins to the literals 128, 256 and 8192, and of
`maxNameBytes`, which `TestTheNameBoundMirrorsEngine` pins to 256, and of
`maxIDBytes`, for an adventure's id, its scenes', actors' and teams' ids and
its placements' token ids, which `TestTheIDBoundMirrorsEngine` pins to 128;
`internal/mapdef/load.go` holds its own `maxNameBytes` and `maxIDBytes`, the
second for a map's id and its placements' token ids, held by
`TestInvalidMapsAreRefusedWithAUsefulReason`,
`TestAMapNameOfExactlyTheBoundLoads` and `TestAMapIDOfExactlyTheBoundLoads`,
and through `CheckObjectIDs` a map's and an adventure's scene objects' ids,
held by the `object-id-too-long` rows, `TestAnObjectIDOfExactlyTheBoundLoads`
and `TestLoadAcceptsValuesExactlyOnEveryLimit`; `internal/rules/load.go` holds
its own `maxIDBytes`, for a ruleset's ability, condition, procedure and
catalogue entry ids, its property keys, its form keys, its place keys, its
places' states and its steps' labels (VTT-1343), which
`TestTheIDBoundMirrorsEngine` pins to 128, and the ruleset schemas state it,
which `TestTheSchemasStateTheIDBound` requires; a form key, an entry id, a
place key and a state past it are refused, and one exactly at it loads
(VTT-994, VTT-998, VTT-1016, VTT-1077); with it and its own `maxNameBytes`,
`checkManifestBounds` holds a manifest's id and version to 128 bytes and its
name to 256, which `TestARulesetWhoseIDVersionOrNameIsPastItsBoundIsRefused`
and `TestARulesetWhoseIDVersionAndNameAreAtTheirBoundsLoads` pin, and
`ruleset.schema.json`'s descriptions state the three, the id's required by
`TestQAPFSchemasStateTheBoundsLoadEnforces`, the version's by
`TestTheRulesetSchemaDescribesARequiredVersion` and the name's by no test;
`internal/gateway/team.go` holds its own `maxTeamIDBytes` and
`maxTeamNameBytes`, by which `addTeamFault` refuses an `add_team` in plain
words before the fold would, held by
`TestAnAddTeamThatWouldLeaveAPairWithoutAStanceIsRefusedInPlainWords`, and the
`add_team` tool describes its id and name with the same numbers; nothing
compares any copy with the engine's constants. A map, an adventure or a
ruleset over one of them is refused at load rather than at the fold, by an
error naming the file and the field. The MCP `move_token` tool describes its
`reason` field as at most 256 bytes of UTF-8 (`manifest`'s `fieldDocs`), and
`TestTheMoveToolStatesTheFoldsReasonBound` requires the generated
`contract/gen/tools/tools.json` to state `maxMoveReasonBytes`; the `add_actor`
and `start_session` tools describe their name the same way, and
`TestTheToolsStateTheFoldsNameBound` requires it to state `maxNameBytes`;
`add_actor` describes its actor id and `place_token` its token id the same
way, and `TestTheToolsStateTheFoldsIDBound` requires them to state
`maxIDBytes`; `add_actor` describes its module id, attributes and resources
the same way, and `TestTheToolsStateTheFoldsBoundOnAnActorsModuleAndKeys`
requires them to state it too; its `categories` and `perValue` state the bound
per key and per value's key, and `TestAddActorSaysHowASheetHoldsACategory`
requires it. The `add_whisper` tool describes its `text` as 1 to 8192 bytes,
and no test requires it.

## Consequences

- A bound may be raised and never lowered: a log that folded under the old
  bound would stop folding.
- Changing a bound changes its mirrors in the same change: `fold.ts`'s
  literal, `internal/adventure`'s, `internal/mapdef`'s and `internal/rules`'
  copy where there is one, the ruleset schemas' statement of the id bound and
  `ruleset.schema.json`'s of the manifest's version and name, for a move's
  reason the tool's description, for a name the `add_actor` and
  `start_session` descriptions, and for an id the `add_actor` and
  `place_token` descriptions and `add_actor`'s module id, attribute, category,
  per-value and resource descriptions, and for a whisper's text the
  `add_whisper` description.
- A field added to an event without a bound here is bounded by no fold: by the
  WebSocket frame when a command carries it, by nothing when a map, adventure
  or ruleset file does. It goes into the second table above, with what holds
  it, in the same change. Nothing checks that the second table is complete.
- No field joins the first table unless one of the two tests in How it works
  is met, or it is added with the bound of a key its value becomes, as
  `ResourceAdded.resource` became a key of `Actor.resources` (D2 of
  `docs/superpowers/plans/2026-11-15-an-ability-is-given-with-its-value.md`),
  or it is added with its event, its value copied from a file whose loader
  holds the same bound, as `RulesetNamed`'s fields are (D2 of
  `docs/superpowers/plans/2026-11-23-the-log-names-its-ruleset.md`).
  A change that takes away what holds a text in the second table, or
  that lets a role other than the DM and the agent write one, puts that text
  to the tests again.
- A bound added to a field later refuses every log that already holds a
  longer value, as a lowered bound does; that cost is why a field joins the
  first table only on one of the two tests or as the mirror of a bounded
  key, or as a copy of a value its loader holds to the same bound.

## Requirements

VTT-264, VTT-265, VTT-266, VTT-274, VTT-275, VTT-276, VTT-277, VTT-278,
VTT-279, VTT-281, VTT-282, VTT-285, VTT-286, VTT-289, VTT-290, VTT-291,
VTT-292, VTT-293, VTT-294, VTT-296, VTT-297, VTT-585, VTT-586, VTT-624,
VTT-770, VTT-866, VTT-972, VTT-974, VTT-1022, VTT-1343, VTT-1421, VTT-1463.
