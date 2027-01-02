# SPEC-022: A client holds one log

## Status

Accepted. The browser client implements it in `client/src/wire.ts`,
`client/src/session.ts`, `client/src/app.ts`, `client/src/metadata.ts`,
`client/src/view/spectator.ts`, `client/src/view/feed.ts`,
`client/src/view/player.ts`, `client/src/view/naming.ts`,
`client/src/view/grid.ts`, `client/src/view/dm.ts`, `client/src/view/focus.ts`,
`client/src/view/join.ts`, `client/src/view/doors.ts`,
`client/src/view/terrain.ts`, `client/src/view/question.ts`,
`client/src/commands.ts`, `client/src/player.ts`, `client/src/fold.ts`,
`client/src/state.ts` and `client/src/style.css`; the Go readers in
`internal/harness/client.go`, `internal/harness/engine.go`,
`internal/harness/soak.go`, `cmd/vtt/client_run.go`'s `dialerFor`,
`internal/mcp/server.go`, `internal/mcp/read_tools.go` and
`cmd/vtt/state_dump.go`. That the browser client's window shows no sequence
outside the reason it gives for a log it cannot fold is held by
`client/test/app.test.ts`'s "no role's window shows a log sequence number",
`client/test/spectator-view.test.ts`, `client/test/qa-window-number.test.ts`
and `client/e2e/table.spec.ts` (VTT-393); that it holds one log and a redial
names it, by `client/test/wire.test.ts`, `client/test/session.test.ts`,
`client/test/app.test.ts`, `client/test/qa-one-log.test.ts`,
`client/test/qa-switch.test.ts`, `client/test/qa-remembered-log.test.ts` and
`client/test/qa-reload-viewpoint.test.ts` (VTT-394 to VTT-398, VTT-407); that
until its first `ViewpointChanged` a page names the actor the last one sent to
a page in its tab under its token named, and no `log` when none was, whatever
another token's or another tab's pages were sent, by
`client/test/wire.test.ts`, `client/test/app.test.ts`,
`client/test/qa-remembered-log.test.ts` and
`client/test/qa-reload-viewpoint.test.ts` (VTT-443, VTT-444, VTT-579); that
only a DM's and an agent's window shows the Events panel, the newest entries of
the log it holds, newest first and bounded, while every role's window shows in
the Story the entries of the log it holds of the kinds `STORY` marks drawn, a
door only with an event id, but the runs that withdraw and introduce again one
actor, both outside the reason it gives for a log it cannot fold, by
`client/test/app.test.ts`, `client/test/spectator-view.test.ts`,
`client/test/feed.test.ts`, `client/test/qa-events-panel.test.ts`,
`client/test/qa-companion-first-sight.test.ts`,
`client/test/qa-story-mechanical.test.ts`,
`client/test/qa-reference-events-panel.test.ts`,
`client/test/sheet-news.test.ts` and `client/test/qa-sheet-news.test.ts`
(VTT-445 to VTT-448, VTT-810, VTT-812, VTT-818, VTT-820, VTT-823, VTT-1458,
VTT-1154), and that the Events panel labels a move with its reason, by
`client/test/spectator-view.test.ts`, `client/test/qa-move-reason.test.ts` and
`client/test/qa-events-panel.test.ts` (VTT-821); that a player and a spectator
are offered the party members a `WatchableChanged` names and switch between
them, by `client/test/app.test.ts`, `client/test/player.test.ts`,
`client/test/spectator-view.test.ts` and `client/test/qa-switch.test.ts`
(VTT-403 to VTT-405, VTT-408, VTT-918, VTT-1472); that a window perches exactly
while the role the page last read is `spectator`, and a player's is drawn the
panel whatever its set says, by `client/test/app.test.ts`,
`client/test/qa-perched-player.test.ts`, `client/test/qa-console-perch.test.ts`
and `client/test/qa-refusal-words.test.ts` (VTT-917); that a spectator chooses
a shoulder and a player switches in the browser, and that a reload keeps
either, by `client/e2e/table.spec.ts` (VTT-394, VTT-403, VTT-405, VTT-444,
VTT-579) and `client/e2e/handover.spec.ts` (VTT-579); that a player whose last
character the DM takes back is a spectator, keeps watching it with the perch,
chooses nobody by "No shoulder" and then another shoulder, and that one the DM
makes a spectator perches, by `client/e2e/handover.spec.ts`, and that a
spectator given a character is drawn the player panel, by
`client/e2e/joining.spec.ts` (VTT-917); and that a player's and a spectator's
page shows no Events panel and a DM's does, by `client/e2e/table.spec.ts`
(VTT-445, VTT-446); that a window names what it shows by its role's chain and
never a token or actor by its id, shows a token's card, and words every
payload, by `client/test/naming.test.ts`, `client/test/token-card.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/app.test.ts`,
`client/test/qa-ability-target.test.ts`,
`client/test/qa-what-a-window-shows.test.ts` and `client/e2e/table.spec.ts`
(VTT-474 to VTT-476, VTT-1232, VTT-483, VTT-484, VTT-489, VTT-490); and the
console's rewrite, by `client/test/dm-view.test.ts` and
`client/test/qa-describe-token.test.ts` (VTT-464); and that a repaint gives the
box being typed in its focus and selection back, focuses nothing else and
leaves the page scrolled where it was, and that the Say boxes keep what was
typed, `say-text` until the server accepts a line and the console's `say-as`
until it is changed, by `client/test/focus.test.ts`, `client/test/app.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/dm-view.test.ts`,
`client/test/qa-repaint-focus.test.ts`, `client/test/qa-say-boxes.test.ts`,
`client/test/qa-speaking.test.ts`, `client/test/qa-refused-line.test.ts`,
`client/test/qa-console-say.test.ts`, `client/test/qa-panel-say.test.ts`,
`client/e2e/typing.spec.ts`, `client/e2e/qa-repaint.spec.ts` and
`client/e2e/refusals.spec.ts` (VTT-491, VTT-492, VTT-494, VTT-518, VTT-520 to
VTT-522, VTT-534); and that a console field keeps what was typed until the
server accepts the command it fed, that a press of one of the console's
controls that clear a field, Send and Enter in the console's `say-text` among
them, of its Delete note or a Remove condition button, or of a player's panel's
Send or Enter in `say-text`, whose command is unanswered sends nothing, that
such a command holds back no other console control, the console's Send and
Enter counting as one, that a press of one of them that sends changes nothing
drawn until its answer, that at a refusal of what one of those controls sent
neither the console nor the panel asks for a repaint of its own, and that such
a send whose promise rejects clears nothing and frees its control, by
`client/test/dm-view.test.ts`, `client/test/app.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/qa-refused-command.test.ts`,
`client/test/qa-refused-line.test.ts`, `client/test/qa-say-boxes.test.ts`,
`client/test/qa-console-say.test.ts`, `client/test/qa-panel-say.test.ts`,
`client/test/qa-delete-note-asks-first.test.ts`,
`client/test/qa-remove-condition-asks-first.test.ts` and
`client/e2e/refusals.spec.ts` (VTT-517, VTT-523, VTT-524, VTT-526, VTT-533,
VTT-535, VTT-536, VTT-537, VTT-538, VTT-541, VTT-960 to VTT-963, VTT-966 to
VTT-969); and that the DM console draws a Say whatever its DM or agent
controls, that the player panel draws one for a player alone and no trace of
one for a DM or an agent, that both line boxes name `/ooc`, that a player's
line speaks as their party member and the console's as what `say-as` holds,
that `/ooc` steps out of character, and that a line out of character is drawn
under its speaker in `(( ))`, by `client/test/dm-view.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/app.test.ts`,
`client/test/player.test.ts`, `client/test/commands.test.ts`,
`client/test/feed.test.ts`, `client/test/qa-speaking.test.ts`,
`client/test/qa-console-say.test.ts`, `client/test/qa-panel-say.test.ts`,
`client/e2e/refusals.spec.ts` and `client/e2e/speaking.spec.ts` (VTT-500 to
VTT-502, VTT-527, VTT-528, VTT-530 to VTT-532, VTT-540, VTT-600); and that a
window the gateway closes for a dead credential, or whose first read of
`/api/me` is answered 401, says it was removed in place of Reconnect, forgets
its own stored credential and its tab's viewpoint and keeps another window's
credential, that any other close, and a first read of `/api/me` that fails
other than with 401, forget nothing, and that the share link then opens the
join form, by `client/test/wire.test.ts`, `client/test/app.test.ts`,
`client/test/qa-removed-window.test.ts` and `client/e2e/booting.spec.ts`
(VTT-572 to VTT-577, VTT-580); and that `readLine` reads a whisper after `/w`,
`/whisper`, `/dm`, `/gm` or `/togm`, that the console whispers to a party
member or to a participant's party members and tells what it cannot, that a
player's panel whispers to the DM, says no `/w` line aloud and tells nothing
for a blank line or a bare `/ooc`, and that the Story and the Events panel draw
a whisper, by `client/test/player.test.ts`, `client/test/dm-view.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/app.test.ts`,
`client/test/commands.test.ts`, `client/test/qa-whisper.test.ts`,
`client/test/qa-whisper-say.test.ts`, `client/test/qa-survivor-rules.test.ts`
and `client/e2e/whispering.spec.ts` (VTT-593 to VTT-597, VTT-599, VTT-600,
VTT-666, VTT-668); and that a window shows a refusal as the server words it,
tells a player each party member a set stops naming as controlled, and nothing
at any other set or in any other window, by `client/test/app.test.ts`,
`client/test/session.test.ts`, `client/test/qa-refusal-words.test.ts` and
`client/e2e/handover.spec.ts` (VTT-604 to VTT-606); and that the console's
"Make spectator" asks first, sends one promotion to spectator and reads the
roster again once it is answered, that no row offers a promotion to player, and
that a grant, a revocation and a removal of an actor read the roster again once
accepted and a Say, an Add actor and a Place at no answer, by
`client/test/dm-view.test.ts`, `client/test/qa-console-perch.test.ts` and
`client/e2e/handover.spec.ts` (VTT-901 to VTT-905, VTT-932, VTT-933). That the
console's Remove actor asks the DM first, naming the actor, sends nothing and
leaves its field as typed on a no, sends one `remove_actor` on a yes, and asks
nothing for a blank field, is held by `client/test/dm-view.test.ts` and
`client/test/qa-remove-asks-first.test.ts` (VTT-947, VTT-948, VTT-950,
VTT-951). That the console's Remove token asks the DM first, naming the token,
sends nothing and leaves its field as typed on a no, sends one `remove_token`
on a yes, and asks nothing for a blank field, is held by
`client/test/dm-view.test.ts` and
`client/test/qa-remove-token-asks-first.test.ts` (VTT-952 to VTT-955). That the
console's Delete note asks the DM first, naming the note, sends nothing and
leaves its key as typed on a no, sends one `delete_note` on a yes, and asks
nothing for a blank key, is held by `client/test/dm-view.test.ts` and
`client/test/qa-delete-note-asks-first.test.ts` (VTT-956 to VTT-959). That a
button of the console's "Remove condition" group asks the DM first, naming the
actor and the condition as the button does, sends nothing on a no and one
`remove_condition` on a yes, is held by `client/test/dm-view.test.ts`,
`client/test/qa-remove-condition-asks-first.test.ts` and
`client/e2e/conditions.spec.ts` (VTT-964, VTT-965). That the panel offers, for
the actor it acts as, each ability of the window's list that the actor's sheet
holds by reference, once, or, for one that names an item, once for each
reference the sheet holds in the item's place to an entry of the item's form,
and no other, in a player's, a DM's and an agent's window, is held by
`client/test/panel-item-offers.test.ts`, `client/test/panel-offers.test.ts`,
`client/test/qa-window-offers.test.ts`,
`client/test/qa-ability-target.test.ts`, `client/test/qa-panel-say.test.ts`,
`client/test/qa-panel-by-reference.test.ts`, `client/test/sheet-news.test.ts`,
`client/test/qa-sheet-news.test.ts` and `client/test/spectator-view.test.ts`
(VTT-1120); that a target press, once any question is answered yes, sends the
armed ability through the reference its button was drawn for and disarms, and
that the targets reach as far as the ability's range or the armed reference's
entry's value, by `client/test/panel-item-offers.test.ts`,
`client/test/qa-ability-target.test.ts`,
`client/test/qa-panel-by-reference.test.ts` and `client/test/commands.test.ts`
(VTT-1312, VTT-1313); that a board click with an offered pair armed and the
door tool not armed aims it at the one reachable token of a seen square and
else sends nothing, and that a player is asked before a use at another actor of
the acting actor's team with an ability that may be aimed at an enemy, by
`client/test/aim-by-click.test.ts`, `client/test/qa-aim-by-click.test.ts`,
`client/test/app.test.ts`, `client/test/qa-switch.test.ts` and
`client/test/aim-by-team.test.ts` (VTT-1221, VTT-1222, VTT-1310, VTT-1311);
that a player's panel, reach marks and click leave out the tokens the check of
a player's use would refuse, by `client/test/aim-by-team.test.ts` and
`client/test/qa-aim-by-team.test.ts` (VTT-1309); that the board marks the
tokens an armed pair reaches, and that a target button and its token mark each
other under the pointer, by `client/test/app.test.ts` and
`client/test/qa-aim-marks.test.ts` (VTT-1473, VTT-1227); that the panel says
the next step, by `client/test/spectator-view.test.ts` and
`client/test/qa-panel-next-step.test.ts` (VTT-1228, VTT-1234); that a use of an
ability no list read since load holds is written with no name and no id, by
`client/test/naming.test.ts`, `client/test/spectator-view.test.ts`,
`client/test/qa-unknown-ability-line.test.ts` and
`client/test/qa-what-a-window-shows.test.ts` (VTT-1230); that a board click
with an offered pair armed sends no move, and moves once the pair is disarmed
or no longer offered, by `client/test/app.test.ts`,
`client/test/panel-item-offers.test.ts`, `client/test/panel-offers.test.ts`,
`client/test/player.test.ts` and `client/test/qa-panel-by-reference.test.ts`
(VTT-1162); that a window reads `/api/ruleset` again when a player's set
changes, or when a change of role makes it a player's window or stops it being
one, and that its panel offers from its newest read's answer, by
`client/test/app.test.ts`, `client/test/qa-console-perch.test.ts` and
`client/test/qa-window-reread.test.ts` (VTT-712, VTT-753, VTT-920). That the
fold adds and removes a resource as `engine.Apply` does, refusals included, and
that a log of them dumps as `vtt state dump` prints it, by
`client/test/fold-resources.test.ts`, `client/test/qa-resource-change.test.ts`
and `client/test/fold-parity.test.ts`, beside
`internal/engine/resource_change_test.go`,
`internal/engine/qa_resource_change_test.go`,
`cmd/vtt/resource_change_dump_test.go` and
`cmd/vtt/qa_resource_change_dump_test.go` (VTT-1526 and VTT-770 to VTT-774);
that the fold keeps, adds, removes and changes a sheet's references as
`engine.Apply` does, refusals included, and that a log of them dumps as `vtt
state dump` prints it, every map in the byte order of its keys' UTF-8, by
`client/test/fold-references.test.ts` and
`client/test/qa-reference-fold.test.ts`, beside
`internal/engine/reference_change_test.go`,
`internal/engine/qa_reference_fold_test.go` and
`cmd/vtt/reference_change_dump_test.go` (VTT-1023 to VTT-1025, VTT-1497,
VTT-1028), and that it stops a resource at its minimum and checks what a change
states it came to, by `client/test/fold-resources.test.ts` and
`client/test/qa-minimum-and-tally.test.ts` (VTT-1493, VTT-1494); that the fold
names the ruleset a `rulesetNamed` names as `engine.Apply` does, refusals
included, and that a log of them dumps as `vtt state dump` prints it, by
`client/test/fold-ruleset-named.test.ts`,
`client/test/qa-ruleset-named.test.ts`, `client/test/fold-rejections.test.ts`
and `client/test/fold-parity.test.ts`, beside
`internal/engine/ruleset_named_test.go`, `cmd/vtt/ruleset_named_dump_test.go`
and `internal/harness/fold_golden_test.go` (VTT-974, VTT-979, VTT-983,
VTT-987), and that the Story and the Events panel word it by the ruleset's name
and its version, by `client/test/spectator-view.test.ts` and
`client/test/app.test.ts` (VTT-985); that the Events panel words a resource
added and removed, by `client/test/spectator-view.test.ts` and
`client/test/qa-resource-change.test.ts` (VTT-814); that the DM console's
Catalogue group offers the window's abilities for a place that holds abilities,
shows a reference to one as its ability and asks before its removal, by
`client/test/dm-reference-abilities.test.ts` and
`client/test/qa-console-ability.test.ts` (VTT-1140), and shows, checks and
sends the value of the resource a chosen ability spends that the sheet does not
hold, by `client/test/dm-reference-abilities.test.ts`,
`client/test/qa-console-ability.test.ts` and `client/test/commands.test.ts`
(VTT-1139, VTT-1157 to VTT-1161), and draws an actor's addition row with the
place before the entry or ability and each value field labelled by its
resource, by `client/test/dm-reference-abilities.test.ts` and
`client/test/qa-console-row.test.ts` (VTT-1159, VTT-1165); that the Events
panel words a reference added, removed and changed, naming its entry and its
place as of its event, by `client/test/events-panel-references.test.ts`,
`client/test/app.test.ts` and `client/test/qa-reference-events-panel.test.ts`
(VTT-1030); that the DM console adds, changes and removes a sheet's references,
asking before a removal, by `client/test/dm-references.test.ts`,
`client/test/dm-reference-abilities.test.ts`,
`client/test/qa-reference-console.test.ts` and `client/test/app.test.ts`
(VTT-1057, VTT-1058), and that an accepted command of the console clears no
field of another of its forms, by `client/test/dm-view.test.ts`,
`client/test/qa-remove-condition-asks-first.test.ts`,
`client/test/dm-references.test.ts`, `client/test/qa-reference-console.test.ts`
and `client/test/qa-console-ability.test.ts` (VTT-1074); and that a player's
window reads `/api/ruleset` again when a set changes a party member's ability
ids and tells the player what changed, naming each ability by every list read
since load, while no other window does either, by
`client/test/sheet-news.test.ts`, `client/test/qa-sheet-news.test.ts`,
`client/test/session.test.ts` and `client/test/naming.test.ts` (VTT-732,
VTT-733, VTT-1231, VTT-752). That an older read's answer arriving after the
newest's names an ability in the Story at once, by the name it gives, while the
player panel's ability button keeps naming the resource it spends by the name
the newest gave it, and that a read with no change to tell leaves the message
standing, is held by `client/test/sheet-news.test.ts` and
`client/test/qa-older-answer.test.ts` (VTT-1231, VTT-758, VTT-759, VTT-817).
That a window names a resource its ruleset declares by the property's display
name and any other by its key is held by `client/test/naming.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/app.test.ts` and
`client/test/qa-property-names.test.ts` (VTT-815, VTT-816). That the console's
paste refuses a resource whose `current` has no value, and passes a `current`
of `0` and a resource with no maximum, is held by
`client/test/commands.test.ts` and `client/test/qa-add-actor-paste.test.ts`
(VTT-672, VTT-679). Every `client/e2e/` file runs outside `task check`.

That `internal/harness`'s client hands its reader every entry and each switch
and that a dial names a log is held by `internal/harness/client_switch_test.go`
and `internal/harness/qa_client_switch_test.go` (VTT-409, VTT-410, VTT-427);
that the scenario engine holds one log per character seat and its reconnect
names it, by `internal/harness/one_log_test.go`,
`internal/harness/qa_one_log_test.go`, `internal/harness/qa_log_seat_test.go`
and `internal/harness/engine_test.go`, and against a gateway by
`scenarios/a-player-switches-and-reconnects.json` in
`TestScenarioLibraryRunsSelfContained` (VTT-411 to VTT-415); that the soak
compares each character seat's fold with a fresh dial of its log, by
`internal/harness/soak_log_seat_test.go` and
`internal/harness/qa_soak_log_test.go` (VTT-411, VTT-416, VTT-428 to VTT-431);
that `vtt mcp` holds the log it is sent and names it, by
`internal/mcp/one_log_test.go`, `internal/mcp/qa_one_log_test.go` and
`cmd/vtt/mcp_player_e2e_test.go` (VTT-418 to VTT-422); and that `vtt state
dump` folds one log and names it, by `cmd/vtt/state_dump_switch_test.go` and
`cmd/vtt/qa_state_dump_switch_test.go` (VTT-423 to VTT-426, VTT-432 to
VTT-435). That `vtt events tail` prints no switch is held by no row. That a
disc's resource chips are drawn in a DM's and an agent's window alone and its
condition dots in every window is held by `client/test/grid.test.ts`,
`client/test/app.test.ts`, `client/test/qa-chips-by-role.test.ts`,
`client/test/qa-companion-first-sight.test.ts` and `client/e2e/table.spec.ts`
(VTT-834, VTT-835); that the player panel is the character's sheet, laid out as
the window's ruleset declares, by `client/test/panel-sheet.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/qa-panel-sheet.test.ts`,
`client/test/sheet.test.ts`, `client/test/qa-sheet-model.test.ts`,
`client/test/sheet-place-names.test.ts`,
`client/test/qa-reference-panel.test.ts`,
`client/test/qa-reference-place-names.test.ts`,
`client/test/panel-item-offers.test.ts`,
`client/test/qa-panel-by-reference.test.ts`,
`client/test/qa-ability-title.test.ts`, `client/test/app.test.ts` and
`client/e2e/table.spec.ts` (VTT-836 to VTT-839, VTT-842, VTT-1514, VTT-845,
VTT-1055, VTT-1075, VTT-1121, VTT-1122, VTT-1217, VTT-1218); that the panel
draws a derived value with its parts and no row for an absent one, and reads
`/api/derived` again as the drawn actor's sheet changes, one read in flight, by
`client/test/sheet-derived.test.ts`, `client/test/panel-derived.test.ts`,
`client/test/app-derived.test.ts`, `client/test/fetch-derived.test.ts`,
`client/test/qa-derived-sheet.test.ts` and
`client/test/qa-derived-read.test.ts` (VTT-1194 to VTT-1197, VTT-1218,
VTT-1219); that a condition is named in its ruleset's words on a disc's dot, in
the Story's and the Events panel's lines and on the DM console's removal
buttons, by the newest read's list, by `client/test/naming.test.ts`,
`client/test/grid.test.ts`, list, by `client/test/naming.test.ts`,
`client/test/grid.test.ts`, `client/test/spectator-view.test.ts`,
`client/test/dm-view.test.ts`, `client/test/app.test.ts`,
`client/test/qa-condition-names.test.ts`,
`client/test/qa-console-condition-names.test.ts`,
`client/test/qa-condition-window.test.ts` and `client/e2e/conditions.spec.ts`
(VTT-862 to VTT-865); that a door's line names its opener, by
`client/test/spectator-view.test.ts`, `client/test/app.test.ts`,
`client/test/qa-door-lines.test.ts` and `client/e2e/doors.spec.ts` (VTT-871,
VTT-872); that a player works a door by its button and a board click of theirs
never works one, and that a DM's or an agent's click with the door tool armed
works a door naming no actor, by `client/test/doors.test.ts`,
`client/test/player.test.ts`, `client/test/app.test.ts`,
`client/test/commands.test.ts`, `client/test/qa-door-window.test.ts`,
`client/test/qa-door-buttons.test.ts`, `client/test/qa-door-mode.test.ts`,
`client/test/qa-switch.test.ts` and `client/e2e/doors.spec.ts` (VTT-876,
VTT-881 to VTT-883, VTT-885 to VTT-888, VTT-938); that a board click beside the
grid sends nothing in any window, by `client/test/grid.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/app.test.ts`,
`client/test/qa-click-off-grid.test.ts` and `client/e2e/board-margin.spec.ts`
(VTT-934); that a player's click sends nothing on a square the window does not
see, moves nothing onto one it holds blocked, and moves onto a seen open one,
by `client/test/player.test.ts`, `client/test/app.test.ts`,
`client/test/qa-door-mode.test.ts`, `client/test/qa-seen-open-square.test.ts`
and `client/e2e/board-clicks.spec.ts` (VTT-935, VTT-936, VTT-939); that the
client's reading of a blocked square and the server's answer one fixture alike,
by `client/test/terrain.test.ts`, `client/test/qa-seen-open-square.test.ts` and
`internal/engine/terrain_test.go` (VTT-937); that the fold refuses a door event
naming an actor it does not hold, by `client/test/fold-rejections.test.ts` and
`client/test/qa-door-opener-fold.test.ts` (VTT-866); and that an ability's
button is titled by its description and its cost line, by
`client/test/panel-sheet.test.ts`, `client/test/app.test.ts`,
`client/test/spectator-view.test.ts`, `client/test/qa-panel-sheet.test.ts`,
`client/test/qa-ability-title.test.ts`, `client/test/item-tally.test.ts` and
`client/e2e/table.spec.ts` (VTT-1515 to VTT-1517); that a window shows an
item's tally, that the console sends it and that a question offers items, by
`client/test/item-tally.test.ts`, `client/test/qa-item-sheet.test.ts`,
`client/test/qa-item-console.test.ts`, `client/test/qa-item-question.test.ts`
and `client/test/qa-item-log.test.ts` (VTT-1509, VTT-1518); and that the Events
panel writes a use's breakdown, by `client/test/use-breakdown.test.ts` and
`client/test/qa-use-breakdown.test.ts` (VTT-1249), and what was read of a
roll's dice, by `client/test/dice-reading.test.ts` (VTT-1400).

## Principles served

Principles 7, 11, 12, 13, 14, 20, 22, 23, 27 and 35 of `docs/blueprint.md`:

- **7.** A grant, a revocation, a change of role, and an ability added to
  or removed from a party member's sheet, reach the abilities a player's
  window offers without a reload.
- **11.** A reader folds one log, from its first entry, and never splices two.
- **12.** A player is told when a party member stops being theirs, and,
  with a ruleset served, when an ability is added to or removed from the
  sheet of a party member they control.
- **13.** `namer` never shows a token or an actor by its id, names a
  resource, a condition, a catalogue entry and a place its ruleset declares
  by its display name, and `describe` words every payload (VTT-474 to
  VTT-476, VTT-1232, VTT-815, VTT-862, VTT-863, VTT-1030).
- **14.** With no pair armed, and no token there offered by an open question, a
  player's click on a cell holding the watched one's token and no other listed
  member's sends nothing. The reach mark
  and the aim mark are classes on one window's own elements, and the
  pointer that sets the aim mark sends nothing (VTT-1473, VTT-1227). A
  player's use aimed at another actor of the acting actor's team, with an
  ability that may be aimed at an enemy, is sent only once the player has
  answered a question yes (VTT-1310), and so is a player's reply
  that chooses another actor of the asked character's team where an enemy could
  be chosen (VTT-1475). Breaking off a use asks first (VTT-1478).
- **20.** A player's board click on a square the `Visible` their window
  holds for the scene does not name sends nothing, whatever stands on it.
- **22.** A reload keeps the viewpoint.
- **23.** With a sheet declared, the panel draws a character's sheet as the
  window's ruleset lays it out, and invents no grouping of its own; with a
  sheet or without, it writes no word of its own for an ability that spends
  no resource.
- **27.** The panel offers a character only the abilities its sheet holds
  by reference, an ability that names an item once for each reference the
  sheet holds in the item's place to an entry of the item's form, and shows
  each catalogue entry its sheet refers to by the window's catalogue, which
  the sheet names by id and never copies.
- **35.** An ability's button is titled by the ruleset's description of
  it, so a player can read what an ability does where they choose it, and a
  reference on the sheet by its entry's description; a derived value is
  drawn with the parts it is the sum of, each by its name.

## How it works

**What this record does not decide.** What the wire carries,
`ViewpointChanged`'s and `WatchableChanged`'s shapes among it, is SPEC-007's;
when the gateway sends either is SPEC-015's.

### What the window shows

The window a client draws, `renderSpectator` in
`client/src/view/spectator.ts` and what `client/src/app.ts` adds to it per
role, shows what happened as text and no sequence, to any role, except in the
reason it gives for a log it cannot fold (VTT-393; the owner's rulings of
2026-10-19). Why the wire carries sequences at all is SPEC-007's.

Every role's window shows the Story, which `renderSpectator` draws with
`renderFeed` from `buildFeed` (`client/src/view/feed.ts`): the entries of the
log the window holds that `told` keeps, but the runs `reintroductions` names,
below (VTT-1458).
Only a DM's and an agent's window shows the
Events panel, by the owner's ruling B-3 of 2026-10-22, and the agent counts as
the DM there, as it does for the DM's console, by the owner's ruling "Ja, som
DM-konsolen" of 2026-10-23. The panel, `renderTicker`, draws one row per entry,
`describe`'s text, for the newest entries of the log the window holds, the
newest first (VTT-447), and no more rows than the fixed number `renderTicker`
keeps (VTT-448). `paint` in `startSession` asks `renderSpectator` for the panel
through `ViewExtras.ticker`, which it sets to `isDM`, true when the role the
page last read from `/api/me` is `dm` or `agent`, the predicate the console is
drawn by. So a page draws no panel until `/api/me` has answered one of those
two: neither a player's, nor a spectator's, nor one that read any other role or
none, nor one whose first read has not answered or has failed (VTT-445). A page
whose last read answered `dm` or `agent` draws it (VTT-446). The page reads its
role when its session starts (`startSession`) and again at a presence frame
naming its own participant, once a first read has answered; while a re-read is
pending, and after one fails, it keeps the role last read. The gateway sends
such a frame after each accepted grant or revocation naming the participant,
each accepted removal of an actor they control and each promotion of theirs
that appends (SPEC-011, VTT-906), and `/api/me` answers a player's or a
spectator's role from the actors they control (SPEC-012, VTT-889), so the
role the page reads follows control. While the window
gives the reason it cannot fold its log, that reason is all `paint` draws, so
neither the Story nor the panel is shown (VTT-446, VTT-1458).

The Story is the game's story, and what is mechanical goes to the Events
panel, by the owner's rulings of 2026-11-16. `told` reads `STORY` in
`client/src/view/feed.ts`, a table over every case of `Envelope.payload`, so
a payload added to the contract fails `task client:typecheck` until the
table says whether the Story draws it. The Story draws a `sessionStarted`, a
`sessionEnded`, an `actorAdded`, an `actorRemoved`, a `conditionApplied`, a
`conditionRemoved`, an `abilityUsed`, an `attackRolled`, a `narrationAdded`,
a `whisperAdded`, a `rulesetNamed`, a `useAsked`, a `useReplied`, a
`useBrokenOff` (VTT-1458) and an envelope with no payload, and no
`questionClosed`; a `rulesetNamed` with no event id is an opening's or a resume's
(SPEC-021), and the Story draws it too, by the owner's ruling OD-2 of
2026-11-23, so a player's window shows which ruleset its log names
(SPEC-026). It draws no
`resourceChanged`, `resourceAdded`, `resourceRemoved`, `referenceAdded`,
`referenceRemoved` or `referenceChanged` (VTT-1154), no
`actorControlGranted` or
`actorControlRevoked` (VTT-810), no `tokenPlaced`, `tokenMoved`,
`tokenRemoved`, `tokenDescribed`, `sceneCreated`, `sceneSeen`,
`noteUpserted`, `noteDeleted` or `adventureLoaded` (VTT-818), and no
`tokenHidden` (VTT-823), with an event id or none. It draws a `doorOpened`
or a `doorClosed` only when the entry carries an event id (VTT-820): one with
none is the projection's correction of a door the log believed otherwise
(SPEC-016). Of the writers
`git grep -n 'Envelope_DoorOpened{\|Envelope_DoorClosed{' -- internal cmd`
finds, `doorTransitions` in `internal/perceive/projection.go` is the one that
sets no event id.

`buildFeed` leaves out, before it groups, each run `reintroductions` names,
found in the whole log, and then each entry `told` refuses. A run is an
`actorRemoved` with no event id that the `actorAdded` of the same actor
directly follows, that `actorAdded`, and each of that actor's
`actorControlGranted` and `conditionApplied` entries with no event id behind
it, up to the first entry that is not one: the order in which `introduce`
writes an introduction's grants and conditions (SPEC-016). In a character log
such a run opens with the projection's own withdrawal and introduction again of
one actor, never a removal the log's character saw: a bare `ActorRemoved` is
sent only directly before an introduction of the same id (VTT-252), and no
character log is written a forwarded `ActorRemoved` (SPEC-016). So at a
companion's first sight, at a kind change, at a correction that re-introduces
and at an id the world adds again as another, the Story draws none of the run's
lines: neither "<actor> left" nor "<actor> is in the party" nor "<actor> comes
into sight" nor its conditions' lines. It draws the entries around it that
`told` keeps. Since the runs are found before `told` leaves an entry out, a
correction's sheet frames behind a run end it, and the bare conditions behind
them are drawn. Every entry of the world log carries an event id:
`Store.appendLocked` in `internal/store/store.go` is the only writer of the
`events` table outside tests, only `Store.AppendBatch` calls it, and
`AppendBatch` refuses an envelope without one. So the Story of a window that
holds the world log leaves out no run and no door, only the kinds `STORY`
refuses. A narration anchored only to entries the Story leaves out is drawn in
a beat of its own, at its own place in the log (VTT-812). The fold, the namer
and the Events panel are handed the whole log.

### What the browser client holds, and what it offers

The browser client holds one log (`client/src/wire.ts`,
`client/src/session.ts`): the world for the DM and the agent, otherwise the log
of the actor the last `ViewpointChanged` named, and none for nobody or before
the first one. A `ViewpointChanged` naming another actor than the one whose log
it holds, or nobody while it holds one, discards what it folded and folds what
follows (VTT-394); one naming the actor whose log it holds keeps it (VTT-396).
An entry of sequence 1, once it has been sent an entry of its log since it last
discarded, discards what it folded and folds from that entry (VTT-395), so a
redial the gateway opens on the held log from its first entry is folded afresh.
Its cursor is the highest sequence it has been sent of that log since it last
discarded: an entry above it raises it, a discard returns it to 0, and nothing
else moves it, `CatchUpHead` included (VTT-398). A redial dials `after` at that
cursor. For the world it names no `log`, since a DM's or an agent's connection
is sent no `ViewpointChanged` (SPEC-015) and no promotion makes a participant a
DM or an agent (SPEC-009), so nothing is remembered under its token; once a
`ViewpointChanged` has arrived, it names in `log` the actor whose log it holds,
and no `log` for nobody (VTT-397). A discard clears the reason the window gives
for a log it could not fold, and keeps the last `WatchableChanged`. The window
shows as watched the actor the last `ViewpointChanged` named, whatever a
command's result said (VTT-407).

A tab remembers, per token, whose eyes its pages last looked through (the
owner's ruling of 2026-10-22). `startSession` in `client/src/app.ts` writes the
actor each `ViewpointChanged` names, `""` for nobody, to its tab's
`sessionStorage` under `vtt.viewpoint.` followed by its token
(`Session.onViewpoint`), and hands what it finds there to the page's `Session`.
Until the page's first `ViewpointChanged`, every dial, a reconnect included,
names that actor in `log` with `after` 0, and no `log` when it is nobody or
the tab has forgotten it (VTT-579). The 0 is the cursor's: a player's or a
spectator's connection is
sent its `ViewpointChanged` before any entry (SPEC-015). Until its first
`ViewpointChanged`, a page none of whose earlier pages in its tab under its
token was sent one names no `log`, whatever a page under another token in its
tab (VTT-443) or a page under its token in another tab (VTT-444) was sent.
Until its first `ViewpointChanged` a page shows nobody as watched, not the
remembered actor either (VTT-407). Whether the named log is opened is the
gateway's (SPEC-015).

A window learns two ways that its participant was removed. `Wire` compares
each close with `CREDENTIAL_GONE` in `client/src/wire.ts`, the code 1008 and
the reason `gateway: credential no longer valid` both, and on a match calls
what `Session.onCredentialGone` was handed; that pair is the one
`contract/testdata/credential_close.json` holds, and tests on both sides of
the wire hold their constants to it (SPEC-011). And the chain `startSession`
runs at load, `/api/me` and then the ruleset, the adventures and the maps,
ends in a catch that acts on a 401 from any of them and on nothing else.
Either way `forget` in `startSession` runs: it clears the stored credential
(`Auth.clear`) only while it is still the window's own token, since another
window of the browser may have stored its own since (VTT-574); removes the
tab's `vtt.viewpoint.` key under that token (VTT-575); and sets `removed`,
which makes `renderStatus` in `client/src/view/spectator.ts` draw "You were
removed from this table. To join again, open the link your DM sent you." in
place of Reconnect (VTT-572, VTT-573). The board, the Story and the panels
stay as last drawn. A close with any other code or reason, and a failure of
the chain other than a 401, forget nothing and draw no removal (VTT-576,
VTT-580). With no credential stored, the share link opens the join form
(VTT-577).

A window perches exactly while the role the page last read is `spectator`,
whatever its last `WatchableChanged` says, except while it shows the reason it
cannot fold its log, which `paint` draws in place of everything else
(`mayPerch` in `client/src/app.ts`, VTT-917, by the owner's ruling OD-4 of
2026-11-20). A perching window is
drawn the perch and no player panel (VTT-403, VTT-917). The DM's, the
agent's and a player's windows never perch.

A player's window is drawn the panel, which offers a chip for each party
member the last `WatchableChanged` names, in its order, and marks the one
they watch (VTT-918). While it offers none it reads "You do not control an
actor yet.", as it does before the client is sent a set. The perch offers a
button for each party member the set names, and "No shoulder" for nobody
(VTT-403). Its buttons are ordered by label and then by id, each compared by
`<`, which is UTF-16 code unit order rather than a locale's. It reads "No
party members yet." for a set naming none, and "Perched on: " with the
watched one's name from the set, its id when the set gives no name or does
not name it, and "nobody" for nobody. A chip or a button is labelled by the
name the set gives it, or by its id when that name is empty (VTT-404). A
click sends `set_viewpoint` naming its party member, the watched one
included, or nobody for "No shoulder" (VTT-405); the gateway
applies nothing for the one already shown (SPEC-015). `switchTo` shows a
refusal of it as the toast of its error, with nothing before it (VTT-604).

When a `WatchableChanged` stops naming as controlled some party members the
previous set named so, the `Session` in `client/src/session.ts`, comparing by
id, hands them as the previous set names them, in its order, to each handler
`onPartyMembersLeft` registered, before the set is replaced. A set names party
members as controlled only when it does not say the participant controls none,
so a page's first set, an equal set and a renamed one hand over nobody, and,
since a discard keeps the last set, so does a redial sent the same one. A
window whose role the page last read is `player` then shows the toast "You no
longer play " and their names joined by " and ", each "an unnamed character"
when its name is empty, and "." (VTT-605, VTT-606; the owner's ruling "Toast +
rad i perch-vyn" of 2026-11-02). Any other window is told nothing.

A `WatchableChanged` carries, as a controlled party member's ability ids,
the abilities its sheet holds by reference, and none with no ruleset
served (SPEC-015). When one changes the
ability ids of party members the previous set also names, the `Session`
hands each handler `onSheetChanged` registered one `SheetChange` per such
party member, in the new set's order
(`sheetChanges`): its id, the name the new set gives it, the ids the new set
names that the previous did not, in the new set's order, and those the
previous named that the new does not, in the previous set's order, each id
once. It hands them after `onPartyMembersLeft`'s handlers and before the
set is replaced, and hands nothing when either set says the participant
controls no party member. So a page's first set, an equal set, a renamed
one, a set whose ids differ from the last only in their order and a set
beside a true flag hand over nothing, and, since a discard keeps the last
set, a redial sent a set that changed meanwhile hands over the change
(VTT-733). A window whose role the page last read is `player` keeps each
change until the `/api/ruleset` read the set issues (below) has answered or
failed, and then shows as the toast what `sheetNews` in
`client/src/view/naming.ts` writes of them: per change, in order, "<Name>
can now use <A>." for the ids given and "<Name> can no longer use <B>."
for the ids taken, several abilities joined by " and " and the sentences by
a space, the name the new set gives, else "An unnamed character", and each
ability by the display name some answer since the page loaded gave it,
else by its id (VTT-733, VTT-1231; the owner's rulings OD-3 and OD-5 of
2026-11-14). Any other window shows nothing for such a set and issues no
read for it (VTT-752).

The fold, `client/src/fold.ts`, holds a sheet's abilities as its references
(SPEC-028), which it keeps as below; its `Actor` has no other field naming an
ability. Its `resourceAdded` arm refuses a resource name shorter than 1 or
longer than 128 bytes (SPEC-018), then an event with no value, then an actor
the fold does not hold, then a resource the actor already holds, and otherwise
sets the actor's resources to a new map holding the resource at the event's
current, max and min, whatever their numbers; its `resourceRemoved` arm refuses
an actor the fold does not hold, then a resource the actor does not hold, and
otherwise sets them to a new map without it (`withResources`). Each refusal is
a `FoldError` in the client's own words, and the two arms refuse and change
what `engine.Apply`'s do (SPEC-025), nothing else of the actor or the state
included (VTT-1526 and VTT-770 to VTT-773), so the client's fold of a log of
resources added and removed dumps as `vtt state dump` prints it, its refusals
included (VTT-774).

Its `actorAdded` arm refuses, after its other checks, an actor holding a
reference whose id is empty, and otherwise keeps the actor's references whole,
in a new map of new references, empty for an actor added with none
(`copyActor`). It keeps the actor's `categories` and `per_value` the same way,
as `Actor.categories`, a word under each key, and `Actor.perValue`, a new map
of numbers under each key, both empty for an actor added with neither, after
refusing a key or a word of either that is out of its bound (SPEC-018,
VTT-1421); `foldToDumpJSON` writes them as `categories` and `per_value`, after
the actor's `team_id`, each number map under `numbers`, and writes neither for
an actor holding none, as `vtt state dump` does
(`client/test/fold-dump.test.ts`'s "an actor's categories and numbers per value
are dumped after its team, and omitted when it holds none"). Its
`referenceAdded` arm refuses an empty reference id, then an event with no
reference, then an actor the fold does not hold, then a reference id the
actor's sheet holds already, and otherwise sets the actor's references to a new
map holding the reference at the event's entry, place, state and tally; its
`referenceRemoved` arm refuses an actor the fold does not hold, then a
reference id the sheet does not hold, and otherwise sets them to a new map
without it; and its `referenceChanged` arm refuses the same two, in that order,
and otherwise sets them to a new map holding the reference at the entry it held
and the event's place, state and tally (`withReferences`). Each of these
refusals of a reference, unlike the resource arms' refusals, is a `FoldError`
in `engine.Apply`'s words less their `engine: ` prefix, an id quoted as written
where Go's `%q` escapes it; the three arms, and the `actorAdded` arm in what it
refuses and keeps of a reference, refuse and change what `engine.Apply`'s do
(SPEC-028), nothing else of the actor or the state included (VTT-1023 to
VTT-1025, VTT-1497). `foldToDumpJSON` writes an actor's references as
`references`, after its `kind`, each with its `entry_id`, `place` and `state`,
each left out when empty, and its `tally` when it has one, and no `references`
for an actor holding none, as `vtt state dump` does, so the client's fold of a
log of references added, removed and changed dumps as `vtt state dump` prints
it, its refusals included (VTT-1028).

`foldToDumpJSON` writes every map of the state, its actors,
conditions, notes, scenes and tokens, a scene's tiles, open doors and
explored and visible squares, and an actor's attributes, resources,
references, categories, numbers per value and the numbers under each of
those, in the byte order of its keys' UTF-8, as `encoding/json` writes a
map (`git grep -n 'sortedMap(' -- client/src/fold.ts` finds each):
`sortedMap` sorts a map's keys with `byUTF8`, which compares them by code
point, and hands `encode` a `Sorted` of its entries in that order
(VTT-1028). `encode` writes what `JSON.stringify(v, null, 2)` writes, a
field whose value is undefined left out, but a `Sorted` in its entries'
order; `goEscape` then escapes each `<`, `>`, `&`, U+2028 and U+2029 as
`encoding/json` does.

Its `rulesetNamed` arm refuses a ruleset id, then a version, then a name
that is empty or longer than its bound, 128, 128 and 256 bytes (SPEC-018),
and otherwise sets the state's `RulesetID`, `RulesetVersion` and
`RulesetName` to the entry's, replacing what they held and changing nothing
else, as `engine.Apply`'s does (SPEC-026, VTT-974, VTT-979). The three are
optional fields of `State`, absent until a `rulesetNamed` folds.
`foldToDumpJSON` writes them under `RulesetID`, `RulesetName` and
`RulesetVersion`, between `Notes` and `Scenes`, and `encode` leaves out
each that is absent, as Go's `omitempty` leaves out an empty one, so a
log with no `rulesetNamed` dumps nothing of a ruleset (VTT-987) and the
client's fold of a log naming rulesets dumps as `vtt state dump` prints it,
its refusals included (VTT-983).

Its `doorOpened` and `doorClosed` arms refuse a scene the fold does not hold,
then an event with no position, then a non-empty `actorId` naming an actor
the fold does not hold, as `engine.Apply`'s do (VTT-866).

The panel offers abilities for the actor it acts as: a player's the party
member they watch, a DM's and an agent's the actor its chip selects.
`offersFor` in `client/src/player.ts` answers what it offers, each an `Offer`
of an ability and a reference id, from the window's list, the actor's sheet
as the fold holds it, and the places and the catalogue of `layout` (below),
in a player's, a DM's and an agent's window alike, by principle 27 and the
owner's rulings of 2026-11-05 and 2026-11-27 (VTT-1120). An ability of the
list is offered while a reference of the sheet, in a place the window's
places mark as holding abilities (`holdsAbilities`), names its id (SPEC-028):
one that names no item once, with no reference, and one that names an item
once for each reference the sheet holds in the item's place whose entry the
window's catalogue gives the item's form, through that reference, and not for
a reference to an entry the catalogue does not hold. The offers follow the
list's order and, for one ability, the reference ids in UTF-16 code unit
order (VTT-1121). No other ability is offered, so a window that knows no
place to hold abilities, before its first answer or with no ruleset served,
offers none, and a reference removed, or moved out of the item's place, stops
its offer once the fold holds the removal or the move. Where each button
stands is the sheet's (below): with a sheet declared, on the page whose
section names its usage, ordered by section and then in the offers' order;
with none declared, in the "Abilities" section, in the offers' order. With
none offered it draws no "Abilities" heading. The window's list is the last
one `/api/ruleset` gave the window's participant in answer to what was then
the window's newest read (SPEC-012): every ability for a DM and an agent, and
for a player those the sheets of the actors they control hold by reference.

A press of an offer's button arms its ability and its reference, kept in
`PlayerUIState.selectedAbilityId` and `selectedReferenceId`, and a press of
the armed one disarms it; the armed button is drawn `sel`. `armedOffer`
answers the offer whose ability and reference the selection names, a
selection with no reference read as one naming none, and nothing else: a pair
the panel does not offer the acting actor, one whose reference was removed or
moved among them, arms nothing (VTT-1162). `armedAim` in
`client/src/player.ts` is the one answer to what an armed pair reaches: the
offer, its reach and the tokens within it. The panel's target buttons, the
board's reach marks and an armed board click all read it. While it answers
an offer and the
acting actor has a token, the panel draws "Targets (range <reach>)" and one
target button per token on the acting token's scene at a Chebyshev distance
of at most the reach, the acting token included, in a player's window less
those left out below, by token id
(`targetableTokens`), each named as the panel's namer names a token. The
reach is `reachOf`'s: the ability's `range`, or, for an ability whose
`rangeFrom` names a key of its item, the value the armed reference's entry
holds under that key in the window's catalogue, when that value is a number
(VTT-1313, SPEC-012). With no reach it draws neither the heading nor a target
button, and the button stays armed.

In a window whose role the page last read is `player`, `armedAim` in
`client/src/player.ts` leaves out of those tokens each one the server's
check of a player's use would refuse (SPEC-031). `onOwnTeam` holds as of
the own team the acting actor itself, and an actor whose team the window
holds and holds as the acting actor's; a player's log carries an actor's
team only when it is the log's own (SPEC-016). `mayAim` passes a token of
the own team when the armed ability's `aimAt` holds `own_team`, and any
other token when it holds a word besides `own_team`. An ability with no
`aimAt`, which is every ability of a ruleset that does not sort aim by
team, passes every token, and a DM's and an agent's window leaves none out
(VTT-1309). The reach marks and the board click read the same `armedAim`,
so all three leave out the same tokens. When the filter leaves none, the
panel draws the heading, and the hint when the door tool is not armed, and
no target button.

A press of a target button, once any question below is answered yes, sends
one `use_ability` as the acting actor, the selected one, else the first the
chips
list, naming the armed ability, the target's actor and the armed reference,
and disarms (VTT-1312); `useAbility` in `client/src/commands.ts` takes the
reference id, and an ability that names no item is sent the empty one, which
the wire carries as no `reference_id` (SPEC-007).

Every aimed use, a button's and a board click's, goes through `sendAimed`
in `client/src/view/player.ts`. In a window whose role the page last read
is `player`, a use aimed at an actor other than the acting one that
`onOwnTeam` holds as of the acting actor's team, with an ability whose
`aimAt` holds `enemy`, first asks "Use <ability> on <name>?" through the
browser's own
confirm: the ability by its display name, else its id, without its item,
and the target as a player's window names that token. Answered yes, the
use is sent and the pair disarms; answered no, nothing is sent and the pair
stays armed (VTT-1310). A use aimed at the acting actor, or at an actor the
window does not hold on the acting actor's team, or with an ability whose
`aimAt` lacks `enemy` or that has none, and every use in a DM's or an
agent's window, asks nothing (VTT-1311). Being a party member decides
nothing here: a party member on another team is asked nothing about, and a
creature on the acting actor's team is asked about.

**The form of a question.** While the log the window holds has an open
question, `renderQuestion` in `client/src/view/question.ts` draws it first in
the panel of a player who watches through the actor asked (VTT-1459) and first
in the console of the DM and the agent, whoever is asked (VTT-1460); no other
window shows a way to reply. It says who uses what, whom the question is about,
its words, and a button for each option, offered actor or offered item, a
number field with the range, or a text field. An item's button reads its name
and, in parentheses, its place, and its tally when the items lie on the sheet
of the character asked. Several options are chosen, their costs told, and sent
together. The console also draws "Break off", which asks first (VTT-1478).

An open question for a target takes the board when the door tool is not armed.
The elements marked are those of the actors offered (VTT-1473), an armed
ability is disarmed, and a click on a seen square holding exactly one offered
token replies with its actor (VTT-1474). Every other click keeps its meaning,
and the server refuses a move in words. In a player's window, choosing another
of the asked character's own team asks first when the question may be aimed at
an enemy (VTT-1475).

What is written or chosen is kept for its own question over a repaint and a
refusal, in `PlayerUIState.reply`, and the next question starts empty
(VTT-1476). A question is replied to once from a window, and again after a
refusal or a lost connection; `PlayerUIState.replied` names it by use and
ordinal, so a late result touches no later question (VTT-1477).

While a pair is armed and the door tool is not, the board's element for
each token `armedAim` reaches carries the reach mark, the class `aimable`,
and no other
token element does (`aimableTokens`, handed to the board as
`ViewExtras.aimable`; VTT-1473). A target button exists for a reachable
token the board does not draw, and that token has no element to mark.
`watchAim`, called once for the window's root, keeps what the pointer is
over in `PlayerUIState.pointed`, and `markAim`, run after every repaint,
sets the aim mark, the class `aim`, from it: over a target button, on that button and on
the element of its token; over a token element that carries the reach
mark, on that element and on its target button; over anything else, on
nothing (VTT-1227). Neither mark is sent anywhere.

`startSession` reads `/api/ruleset` in its start-up chain, after `/api/me`
(`readRuleset`), and again through `rereadIfStale`, which it runs at every
change of its session's state and after each read of `/api/me` that a
presence frame naming its participant starts. `rereadIfStale` reads again
when the window's key differs from the key it held when it issued its
newest read: for a window whose role the page last read is `player`, each
actor of the last `WatchableChanged` set, in its order, by its id and the
ability ids the set gives it, in their order; for any other window, the
empty key. So a player's window reads again when a set changes which party
members it names (VTT-920), or the ability ids of a party member it names
(VTT-732), as at an addition or a removal of a reference to an ability on
the sheet of a party member the player controls (SPEC-015), and a window
reads again when the role `/api/me` answers makes it a player's window or
stops it being one (VTT-712); an equal set, a renamed set and a redial
sent the same set issue no read, a set whose ids
differ from the last only in their order issues one, and a window that is
not a player's reads once, at start-up, until a grant makes it one, a set
that changes ability ids included (VTT-752). An ability added to or
removed from the sheet of an actor that is not a party member changes
neither the set nor its flag, so it issues no read and tells nothing; no
grant leaves a player holding such an actor, save two grants racing
(SPEC-013), so, save that race, with a ruleset served an ability added to
or removed from a sheet a player controls changes their set (SPEC-015).
The newest read's answer sets the window's abilities, from which the panel
offers and the console's Catalogue group offers additions, and its
properties, and an answer to an older read arriving after it sets neither
(VTT-753). Every answer, an older read's included, adds the abilities it gives
to `everRead` in `client/src/app.ts`, kept by id, an answer arriving later
replacing an earlier one's entry, by which the Story, the Events panel and the
toast name an ability (below); a reload forgets it. So an older read's
answer arriving after the newest's replaces, in the Story, the name the newest
gave an ability both name (VTT-759), and leaves the window's properties, by
which the player panel's ability button names the resource it spends, as the
newest set them (VTT-817). The window
draws itself again at every answer and every failure of a read, so a name an
older read's answer adds reaches the Story at once (VTT-1231). A read the window
issued for no change of ability ids has nothing to tell and sets no message,
so its answer or failure leaves the message the window shows standing
(VTT-758). A read `rereadIfStale`
issued that fails keeps the window's lists and forgets nothing, a 401
included, and no read is issued again until the key changes; of the ruleset's
reads, only the start-up chain's, through that chain's catch, forgets the
credential on a
401 (above), since `grep -n 'readRuleset()' client/src/app.ts` finds the
chain's call and `rereadIfStale`'s, which catches every failure.

A board click beside the drawn grid sends nothing, in any window, with doors
armed or not: `cellFromPoint` in `client/src/view/grid.ts` answers no square
for a point whose column or row lies outside the scene's grid, and
`renderGrid`'s click handler in `client/src/view/spectator.ts`, which alone
calls it (`git grep -n 'cellFromPoint(' client/src`) and alone calls the
board's `onCell` (`git grep -n 'onCell(' client/src`), hands `onCell` only a
square (VTT-934). A perching window's board click sends nothing (the owner's
ruling "Bara knappar", 2026-10-20; `a spectator's clicks on the board send
nothing` in `client/test/app.test.ts`), and its board shows no door tool armed:
`paint` hands the board `ui.doorsArmed` as its doors bit, whose one writer is
`toggleDoors` (`grep -rn 'doorsArmed =' client/src`), which `paint` hands to
`renderDMConsole` alone, drawn in a DM's or an agent's window, which `mayPerch`
never perches. The current scene is the scene whose id sorts greatest
(`currentSceneId` in `client/src/view/doors.ts`). `onCell` in
`client/src/app.ts` first asks `offeredAt`, for an open question (above), and
then `aimedAt` in `client/src/view/player.ts`, in a player's, a DM's and an
agent's window alike. With an offered pair armed and the door tool not armed, a
click on a square of the current scene that the window sees and that holds
exactly one token `armedAim` reaches is sent through `sendAimed` as a press of
that token's button is, and sends no move and no `set_viewpoint` (VTT-1221).
That token may be the acting actor's own, or, in a player's window, a listed
party member's. With such a pair armed and the door tool not armed, a click on
a square the window does not see, or holding no such token, or more than one,
sends nothing and leaves the pair armed (VTT-1222).

In a player's window, `playerClickFor` in
`client/src/view/player.ts` answers a board click that replies to no question, with
no pair armed, on a square of the current scene, in this order. A click on a
square the window
does not see, one the
`Scene.Visible` it holds for that scene does not name, remembered or never
seen, sends nothing (VTT-935). A scene the window holds no `Visible` for
reads as every square seen, as the board draws it (VTT-939, VTT-1472). A
click on a seen square holding a token of a listed party member other than
the one they watch sends `set_viewpoint` naming the lowest such id, a wall,
a door or scenery on that square notwithstanding
(VTT-1472). Else a click on a square holding the watched one's token sends
nothing, and so does one on a square the window holds as a wall, as a door
its `OpenDoors` does not hold open, or as covered by an object whose
`BlocksMove` is set (`blocksMove` in `client/src/view/terrain.ts`;
VTT-936). Any other click moves the watched one's token, if it has one, to
that square (VTT-408, VTT-939). `moveCommandFor` answers no move while
`armedOffer` answers an offer of the
panel's for the acting actor (VTT-1162). A selection the panel does not
offer the watched one, one whose reference was removed or moved among them,
is not armed, so such a click moves
(`client/test/panel-item-offers.test.ts`'s "a pair the sheet does not hold
arms nothing: no target is drawn and a board click moves",
`client/test/qa-window-offers.test.ts`'s "a player's board click with a
carried-over ability the sheet does not hold moves the watched token"). A
DM's and an agent's board click that aims nothing, with no door tool armed,
goes to `moveCommandFor` too, which moves the acting actor's token by the same
rule (VTT-1162). A click that sends nothing draws nothing either: no
command reaches the server, so no refusal comes back. A player's board click
never sends `open_door` or `close_door`, whatever the window's arming bit
holds: `onCell` hands it to `offeredAt`, whose token `replyWith` replies with,
then to `aimedAt`, whose use `sendAimed` sends, and else
to `playerClickFor` alone, which answers nothing,
`set_viewpoint` or `moveCommandFor`'s `move_token`; a seen open door
answers as a square with no door does and a closed one is a square it moves
nothing onto (VTT-938), and a player's panel draws no
arm-doors toggle (VTT-885). `blocksMove` repeats `engine.State.Blocked`'s
arms inside the grid (`internal/engine/terrain.go`), rotation unread as
there; both answer every square `contract/testdata/blocked_squares.json`
lists, on the scene `blocked_squares_log.json` folds to, as that file says
(VTT-937), and a warning in each points at the other and the fixture. With
doors armed in a DM's or an agent's window, a board click on a door of the
current scene sends `open_door` for a closed door and `close_door` for an open
one, naming no actor, and a click on any other square sends nothing
(`doorCommandFor`; VTT-876, VTT-888); the console offers the arming whatever
the scene holds.

A player works a door by its button (`doorButtonsFor` and `doorDirection` in
`client/src/view/doors.ts`). The panel draws one `work-door` button for each
door of the current scene that a token on that scene of the character they
watch, one whose actor they control, stands at most one square from on each
axis, its own square included (VTT-881), in the board's reading order, by row,
then by column (VTT-887). A button reads "Open door" for a door the window
holds closed and "Close door" for one it holds open, then in parentheses the
door's direction from that token, one of north, north-east, east, south-east,
south, south-west, west and north-west, north toward the top of the board, or
"here" for the square the token stands on (VTT-882). A click sends `open_door`
for a closed door and `close_door` for an open one, at that door's square,
naming the watched character, built at the click, so each click carries its
own request id (VTT-883). Where two tokens of that character stand beside one
door, the direction is measured from the first in `State.Tokens`' order. A
DM's or an agent's window draws no `work-door` button, whatever actor its
chips select (VTT-886).

A player's selected actor follows the `ViewpointChanged`, and a switch
disarms their armed ability. A DM's and an
agent's chips select which of the actors granted them a board click moves and
whose abilities the panel offers, and send nothing.

The client rebuilds the tree it draws at every paint, and the box being typed
in keeps its focus and its selection (the owner's rulings "Återställ fokus",
"Konsol, Say och join", "Ja, preventScroll", "Lägg till overflow-anchor: none"
and "Ja, via activeElement", 2026-10-25). `renderSpectator` for the table and
`renderJoinView` for the join form end in `replaceKeepingFocus` in
`client/src/view/focus.ts`. A box is an input or a textarea carrying a
`data-field`. Every input and textarea the console, the join form and the
player panel draw carries one, and no select or button does. When a box of the
root is `document.activeElement`, in a tab in front or behind, the repaint
gives the new tree's box with the same `data-field` the focus, with
`preventScroll`, and the old box's selection start, end and direction, unless
its type has no selection (VTT-491), and focuses nothing else (VTT-492). The
page stays scrolled where it was, whether the box is above, in or below the
viewport (VTT-494): `preventScroll` keeps the focus from scrolling to the box,
and `#app`'s `overflow-anchor: none` keeps scroll anchoring from moving the
page when the tree is replaced. What a box shows after a repaint comes from
outside the tree: the console's from `draft` in `client/src/view/dm.ts`, or,
for a box with no draft, from the world and the join link the console is drawn
from, or nothing; the join form's from `JoinViewState.name`; and a player's
panel's `say-text` from `PlayerUIState.sayText`. The console's Say keeps both
its boxes in `draft` (the owner's ruling "Ja, båda" of 2026-10-30):
`say-text` shows what was typed in it since the server
last accepted a line from the console (VTT-534), and `say-as` what was last
typed in it, which no Send and no answer changes (VTT-522). `sayText` holds
what was typed in the panel's `say-text` since the server last accepted a
line from the panel (VTT-522). A focused select or button loses the focus at
a repaint, and so does a box when `paint` draws the reason it cannot fold a
log in its place.

**Saying something.** The DM console, which `paint` draws for the DM and the
agent (`isDM`), draws a Say first, under its "DM console" heading and above
Session, whatever its DM or agent controls (VTT-527; the owner's rulings "I
konsolen, alltid" and "Först, över Session" of 2026-10-30). The group,
headed "Say something", holds a speaker box `say-as`, in which the DM and
the agent name any speaker (the owner's rulings of 2026-10-26, "Ja för DM"
and "Ja, som DM"), a line box `say-text` whose placeholder reads "say or
narrate, /ooc to step out of character, /w Name to whisper", and Send
(`add-narration`);
the three keep the panel's names by the owner's ruling "Ja, båda" of
2026-10-30. The player panel draws a Say for a player alone: one line box,
`say-text`, whose placeholder reads "say something, /ooc to step out of
character, /dm to whisper to the DM", Send (`add-narration`), and no box for
a speaker (VTT-500,
VTT-528, VTT-532). `renderPlayerPanel` returns before its Say for any role but
`player`, so a DM's or an agent's panel draws no Say heading, no line box, no
speaker box, no Send, and no line pointing to the console's Say (VTT-540; the
owner's ruling "Inget" of 2026-10-30).

Send, and Enter in `say-text`, read the line with `readLine` in
`client/src/player.ts`, in the console and in a player's panel alike, as one
of four kinds. A line whose first word is exactly `/ooc` goes out of
character, with the rest of the line, trimmed, as its text, and nothing is
sent when the rest is empty, nor for an empty line in character (VTT-501,
VTT-530, VTT-531); a player's panel tells the player nothing for either
(VTT-666). A line whose first word is `/w` or `/whisper`, in any case, is a
whisper to the next word, with the rest of the line, trimmed, as its text;
when that word opens with a double quote, to what stands between that quote
and the next one, trimmed, with what follows the closing quote, trimmed, as
its text, and when no later quote closes it, to what follows the opening
quote, trimmed, with no text. One whose first word is `/dm`, `/gm` or
`/togm`, in any case, is a whisper to the DM (VTT-668, VTT-599; the owner's
rulings "/w och /dm i Say-rutan" and "Ja, som alias" of 2026-11-01). Any
other line goes in character: a player's by `speakAs`, as the party member
the panel acts as, the viewpoint (VTT-500); the console's by `addNarration`,
naming no actor, with what `say-as` holds, trimmed, as `as`, and no `as` when
it is blank (VTT-600). A line out of character goes by
`speakOutOfCharacter`, carrying `say-as` the same way from the console, and
no `as` from a player's panel. Send, or Enter in the console's `say-text`,
leaves `say-as` holding what it held, refused or accepted, so the next line
carries the same `as` until `say-as` is changed (VTT-521; the owner's ruling
"Ja, behåll namnet" of 2026-10-29). The server writes the name a player's
line in character and every line out of character is shown under, over any
`as` the console sent with it; the console's line in character keeps its
`as` (SPEC-013). The Story draws a line out of character as its `as`, `: `
and its text between `(( ` and ` ))`, with the class `ooc`, and `describe`
writes the same for the Events panel (VTT-502).

**Whispering.** The console's Say sends a whisper with `addWhisper`, and never
reads `say-as` for it, so a whisper always comes from the DM (the owner's
answer (a) to the plan's Q1, at its sign-off of 2026-11-01). `whisperTargets`
in `client/src/view/dm.ts` resolves the name: to the party member whose name
equals it without regard to case; else to every party member controlled by the
participant whose name equals it so, as the console knows the participants for
the grant select, the roster and presence together, in actor-id order
(VTT-593). An unknown name, a name two party members share, a participant who
controls no party member, a whisper with no name or no text, and a whisper to
the DM are told through `DMDeps.notify`, send nothing and leave `say-text` as
typed (VTT-594). A player's panel sends a `/dm` line with text after it as a
whisper to the DM from the party member the panel acts as (VTT-595), and tells
the player of a `/w` line or an empty `/dm` line through `renderPlayerPanel`'s
optional `notify`, to which `paint` passes the same `notify` it hands the
console, which sets the toast and repaints, sending nothing and leaving
`say-text` as typed (VTT-596). A whisper takes the Say's lock, and is kept and
cleared as a line is.

**Adding an actor from JSON.** Add from JSON hands the paste to
`parseActorJSON` in `client/src/commands.ts`, which returns an `addActor`
command or an error that the console tells through `DMDeps.notify`,
sending nothing. It refuses, in this order, a paste that is not JSON, an
actor `fromJson` refuses, and an actor with no `actorId`, one that names a
controller and one with no `kind`, which the server refuses too (SPEC-013);
then one holding a resource whose `current` is written `null`
or left out, naming the actor and the key (VTT-672, SPEC-025).
`valuelessCurrent` reads that from the paste as written, since `fromJson`
reads such a `current` as `0`. A `current` of `0` passes, and a `max` left
out or written `null` is no maximum (VTT-679).

**What a command's answer leaves typed** (the owner's rulings "Ja, Say och
alla formulär" and "Töm ändå", 2026-10-29). The console's controls that
clear a field, Start session, Add actor, Remove actor, Add from JSON, Place
token, Remove token, a row's Describe, Save note, a row's Grant, a
Catalogue row's Add, a reference's Change, a pair of teams' Set, an actor's
Set team and Add team, and the Say's Send and Enter
in its `say-text`, each send through `sending` in `client/src/view/dm.ts`,
and so do Delete note, a Remove condition button and a reference's Remove,
which clear nothing. A
player's panel's Send, and Enter in its `say-text`, send through `submit` in
`renderPlayerPanel`. Both are handed `act` from `client/src/app.ts` as `send`:
it resolves to the command's `CommandResult`, shows a refusal as the toast of
its error, with nothing before it (VTT-604), and paints at every answer before
the console's or the panel's own handling of that answer runs. Until the
answer, what was typed for the command stays in its field and in `draft` or
`PlayerUIState`. When the server accepts it (`ok`):
- the console clears the drafts of the fields that fed the command, Save
  note's key, title and text, Delete note's key and the Say's `say-as`
  excepted, and, for a Catalogue row's Add, both its value fields whether
  or not they fed it, and asks for a repaint through `DMDeps.rerender`, which
  `app.ts` sets to `paint`. It empties no box on the page itself: the repaint
  draws each of those fields anew, as with nothing typed: empty, the blank
  option, for a Describe box the token's present text, for a reference's
  Change its present place and state, or for a pair of teams' choice the
  stance the campaign holds (VTT-533). Remove actor is fed by
  `actor-id` alone and Remove token by `token-id` alone, so the rest of
  their forms stays as typed, and an accepted command clears no field of
  another of the console's forms (VTT-1074);
- the panel empties `PlayerUIState.sayText` and the `say-text` box it read
  the line from, and asks for a repaint through its `rerender`, which
  `app.ts` sets to `paint` (VTT-520).

Text typed into a field that is cleared, after the command was sent, is
cleared with it. Any other answer clears nothing and asks for no repaint of
its own: a refusal, and the `ok: false` that `Wire.send` gives a command on a
socket that is not open or that closes before the result arrives, alike
(VTT-517, VTT-518, VTT-538, VTT-963, VTT-969). A refusal is not logged:
`git grep -n 'console\.' client/src` finds only the handlers of a rejected
send, in `sending` and in `submit`.

**One press, one command** (VTT-523, VTT-535, VTT-960, VTT-966). While a
command one of those console controls sent is unanswered, pressing that
control again sends nothing; while a line the console's Say or a player's
panel sent is unanswered, its Send and Enter in its `say-text` send nothing.
The console keeps its locks in `unanswered`, beside `draft`, so they last
across paints, one per control: keyed by the control's action, by the action
and the row's token or actor id for a Describe or a Grant, by the action, the
actor's id and the condition's id for a Remove condition button, by the
action and the actor's id for a Catalogue row's Add, by the action, the
actor's id and the reference's id for a reference's Change or Remove, by the
action and the two teams' ids for a pair's Set, by the action and the
actor's id for Set team, and by `actor-json` for Add from JSON; the Say's Send
and Enter share one, keyed
`add-narration`. So a command one of them sent holds back no other, another
row's Describe or Grant, Remove actor beside Add actor and Delete note beside
Save note included, though Add and Remove actor share `actor-id`, and Save and
Delete note `note-key`, and a removal of a condition holds back only that
actor's button for that condition, and an addition, a change or a removal
of a reference only itself; the Say's Send and Enter count as one (VTT-541).
The panel's lock is `PlayerUIState.saying`, one for Send and Enter. A press
the console's own checks refuse, or a line in which `readLine` finds nothing
to send, in the console's Say or a player's panel, sends nothing and takes no
lock. A lock is taken when the command is sent and freed at its answer,
whatever it is, a socket's close included, or when the send's promise
rejects.

**A press of one of those controls that sends draws nothing new before its
answer** (VTT-524, VTT-536, VTT-961, VTT-967; the owner's ruling "Nej,
osynligt lås" of 2026-10-29). A press of one of them that sends neither
clears, nor disables, nor repaints anything, and a press a lock stops shows no
notice and asks for no repaint. The toast, or the cleared field, follows the
answer.

**A send of one of those controls whose promise rejects** clears nothing,
asks for no repaint, frees the control that sent it, and passes its error to
`console.error` (VTT-526, VTT-537, VTT-962, VTT-968; the owner's ruling
"console.error(e)" of 2026-10-29).

**The panel is the character's sheet.** The panel is headed by the name of the
character it shows, as its chip names it, else by the fold's name, else by its
id, and draws no heading while it shows none (VTT-836). Below the chips it
draws the sheet `sheetFor` (`client/src/player.ts`) computes for that character
from the window's abilities and properties and the sheet, conditions, catalogue
and places the window's newest `/api/ruleset` answer gave (`layout` in
`startSession`; an answer without one of them reads as none), and an answer to
an older read arriving after it changes none of them (VTT-845), and from the
derived values the window holds for that character's sheet as it stands (**The
panel's derived values**, below). It keeps that answer's `freeUsageName` and
its forms in `layout` beside them in the same way, an answer without them read
as none (VTT-1516).
- **Pages.** With a sheet of more than one page it draws one `.tab` per
  page in `.tabs`, named and ordered as declared, and shows the first page
  until a tab is clicked; it keeps the page shown in `PlayerUIState.page`,
  by its name, across a repaint, a switch of character and a new answer,
  and shows the first page when the sheet no longer declares that name; a
  sheet of one page draws no tab (VTT-837, VTT-838).
- **Sections.** In `.sheet` it draws the page's sections in their order, each
  an `h3` of its name, and leaves out a section with nothing to show for the
  character (VTT-839). A values section draws its values in the order it names
  them, each a `.value` reading the name, a space and the value, a number as
  itself and a resource as `current/max`, named by the display name of the
  property declaring its key as that type and titled by its description, else
  by its key with no title; a key held both as an attribute and as a resource
  draws both, the attribute first, and it draws no number and no resource for a
  key the sheet does not hold as that type (VTT-1217). For a key the
  character's `categories` hold it draws, after those, a `.value` reading the
  name of the property declaring that key, else the key, a space and the name
  that property's `values` give the word held, else the word; and for a key its
  `perValue` holds, a `.value.derived` whose `.total` reads the property's name
  alone, else its key, and after it a `.part` for each word the character holds
  a number under, reading the name the values of the property's `per` category
  give the word, else the word, a space and the number, the words in that
  category's order and then every other in key order; each is titled by its
  property's description when that is not empty (`categoryValue`,
  `perValueNumber`; VTT-1426). For a key the window's properties declare as
  derived it draws, after anything else under that key, the value the window's
  derived values hold for the key, when that value has a total: a
  `.value.derived` holding a `.total` that reads the property's name, else its
  key, a space and the total, a total of zero as `0`, and after it a `.part`
  for each part, in the answer's order, reading the part's name, a space and
  its value, the whole titled by the property's description when that is not
  empty (VTT-1194). It draws no row for a value the answer gives as absent, for
  a key the answer does not hold, or while the window holds no answer
  (VTT-1195). A conditions section draws the character's conditions in the
  order the fold applied them, each a `.condition` named and titled by the
  ruleset, else named by its id with no title (VTT-842). An abilities section
  draws a `.row` of a button for each offer whose ability's usage one of its
  usages names, in the offers' order, the window's list order and then by
  reference id (VTT-1121), each labelled by `offerLabel` in
  `client/src/view/player.ts`: the ability's name, else its id, and, for an
  offer through a reference, then " — " and the name the window's catalogue
  gives the reference's entry, else the entry's id, an empty name read as none
  (VTT-1122). A places section draws the references the character's sheet holds
  in the places it lists, in the order it lists them and then by reference id,
  compared with `<`, each a `.reference` reading its entry's name in the
  window's catalogue, else its entry's id, an empty name read as none, then, in
  parentheses and joined by ", ", its place's name in the window's places, else
  its key, when the section lists more than one place (VTT-1075, the owner's
  ruling of 2026-11-26), its state when it has one, as written, and its tally
  when it has one: "<entry> (<place>, <state>, <tally>)", each part left out
  where there is none, or "<entry>". A tally reads the name its entry's form
  gives it, else "tally", a space and the number (`tallyText`, VTT-1509). It is
  titled by its entry's description when that is not empty, and untitled
  otherwise (VTT-1055).
- **No sheet declared.** With no sheet, or an empty one, it draws no tab
  and one page of the sections "Values", "Conditions" and "Abilities", in
  that order, its values the numbers and the resources of the window's
  properties in their order, then every key no property declares as that
  type, in key order, an attribute before a resource of one key, then each
  category the character holds and after them each number it holds per
  value, both in the order of the window's properties and then every other
  key in key order (VTT-1426), then each derived property whose value is
  not absent, in the order of the window's properties, and after the three
  a section for each
  place that holds one of the character's references and that the window's
  places do not mark as holding abilities, the window's places in their
  order and then each other place by key, named by the place's name in the
  window's places, else its key, and drawn as a places section listing that
  place alone; each section is left out when empty (VTT-1218). A window
  that knows no place to hold abilities, with no ruleset served or before
  its first answer, draws a place of abilities as any other, by its key. A
  declared sheet shows no place that holds abilities (SPEC-028).
- **Outside the page.** The target buttons, or the hint, the door buttons
  and the Say form are drawn below the page on every page, so an ability
  armed on one page keeps its targets on another. With no pair armed and a
  token of the acting actor on the board, the hint reads "Click the board
  to move.", and, when the panel drew at least one ability button, "Click
  the board to move. Choose an ability, then its target." (VTT-1228). With
  a pair armed that has a reach, such a token on the board and the door
  tool not armed, "Click a marked token, or a button below." stands between
  the targets' heading and their buttons (VTT-1234).

**The panel's derived values.** A window computes no derived value: it
reads the drawn actor's from `/api/derived` (SPEC-012). `startSession`
holds the answer in `derived`, beside `layout`, and hands it to
`renderPlayerPanel`; it is in no `State`, not in the session's log, and in
no browser storage (`client/test/app-derived.test.ts`'s "a read's answer is
kept out of the folded state, the session's store and the browser's").
Every `paint` that draws a board runs `readDerivedIfStale` with
`drawnActor`, the actor the panel draws, the selected one, else the first
the panel lists, and with none for a window that draws no panel, so a
spectator's window issues no read. The read's key is the drawn actor's
id, attributes, resources, references, categories and numbers per value as
the folded state holds them, whole, and the empty key when no actor is
drawn or the state holds no such actor. When the key differs from the one
held, the window drops the answer
it holds, so the panel draws no derived row until an answer for the sheet
as it stands arrives, renews `derivedSheet`, and, when the
key is not empty and no read is in flight, issues one read, `fetchDerived`
in `client/src/metadata.ts`, for that actor. So a reference of the drawn
actor added, removed or moved to another place issues a read, and its
answer is drawn without a reload (VTT-1196); so does a change of a
reference's state alone, a change of a resource, and a change of the actor
drawn, which never shows the earlier actor's values; an event that leaves
the drawn actor's sheet as it was, another actor's among them, issues
none. At most one read is in flight (VTT-1219): a change of the key while
one is in flight issues none, and when that read settles, answered or
failed, with `derivedSheet` no longer what it was when the read was sent,
its answer is dropped and, while the key is not empty, exactly one read is
issued for the sheet as it then stands; a sheet that changes and returns
to what it was while a read is held drops that read too. A read that
settles for the sheet as it stands sets the window's answer and repaints.
A failed read leaves the window with no answer, so the panel draws no
derived row (VTT-1197), and it is not issued again: the next read is the
one the next change of the key issues. `fetchDerived` throws nothing and
answers no values for a status other than 200, a 401 and a 404 among
them, for a request that fails, for a read that outlasts
`DERIVED_READ_LIMIT_MS`, for an answer whose `actor` is not the one asked
for or whose `derived` is no list, and for a malformed answer: an entry is
well formed with a string `key` and either a string `why` and no `total`,
or a finite `total` and a list of `parts` each of a string `name` and a
finite `value`, and one entry that is not makes the whole answer none
(`client/test/fetch-derived.test.ts`'s "one malformed entry among well
formed ones makes the whole answer no answer").
So a 401 to this read forgets no credential.

### How the window names what it shows

`namer` in `client/src/view/naming.ts` names each token and actor the window
shows, except where the paragraph after the list below says, and a resource
as below. `renderSpectator` builds one per paint, from the fold, the log,
`ViewExtras.dm`, `ViewExtras.abilities`, `ViewExtras.properties`,
`ViewExtras.conditions`, `ViewExtras.catalogue`, `ViewExtras.places` and
`ViewExtras.charts`, for a disc's initial, its native `title`, its
resource chips and its condition dots, its card, and the Story and the
Events panel; `paint` in `startSession` sets `dm` to `isDM`, `properties`
to the list the newest `/api/ruleset` read answered, `conditions` to that
answer's condition list (VTT-865), `catalogue`, `places` and `charts` to
that answer's catalogue, places and charts, and `abilities` to every ability
`everRead` holds, those every answer since the page loaded gave (above),
for every role. Every role's answer carries every condition the ruleset
declares (SPEC-012) and a server keeps one ruleset for its life, so no
earlier answer names a condition the newest does not. `renderPlayerPanel`
builds its own for its target buttons and its abilities' costs, from the
fold, the abilities and the properties with no log, by the role `/api/me`
last gave (VTT-475, VTT-484, by the owner's rulings A-6 and K-1 of
2026-10-22).
- **A window that is not a DM's or an agent's** names a token by its `Name`,
  else its actor's name when the actor is a party member, else `a creature`
  (`UNNAMED`).
- **A DM's or an agent's window** names a token by its `GMName`, else its
  actor's name, else `a creature`.
- **An actor** is named by the first of its tokens, in id order, that its
  window's chain names by the token's own field, else as above. The tokens
  read are those the fold holds and those the window's log placed.
- **What the fold no longer holds** is named as the newest `tokenPlaced`,
  `tokenDescribed` or `actorAdded` entry of the log that named it, so a Story
  line keeps naming what the window was told (VTT-489).
- **The initial** is the naming's first character in upper case, and `?` for
  `a creature`. An ability is named by the display name the abilities the
  namer is handed give it, else by its id: for the Story and the Events panel,
  every ability an answer since the page loaded gave, so a window names by
  its name an ability that a later answer does not hold (VTT-1231). The
  toast names one no answer held by its id (the owner's ruling OD-5 of
  2026-11-14).
  `Namer.knowsAbility` answers whether those abilities hold an id, named or
  not, and the line of a use asks it before it names anything (below).
- **A resource** is named by `Namer.resource`: by the display name of the
  property `/api/ruleset` gives under its key as a `resource`, else by its key,
  and by its key while the window has no properties; a `number` property names
  no resource (VTT-815, VTT-816). The value fields of the console's Catalogue
  addition are named so, by a namer `renderDMConsole` builds from the fold, the
  abilities, the properties, the conditions, the catalogue and the places
  `DMDeps` hands it, with no log (VTT-1159). A disc's resource chip, which
  `tokensOnScene` gives a disc only in a DM's and an agent's window (VTT-834),
  shows `current/max` and is titled so (`ResourceChip.label`, which
  `tokensOnScene` sets), and a token's chips stay sorted by key. The Events
  panel's line of a `resourceChanged` reads the actor, the resource so named, `
  → ` and the new value, and, for a change that states what it came to, in
  parentheses that amount with its sign, what was asked where it differs, and
  the resource it was taken for or spilled from. On the panel, an ability's
  button is titled by its non-empty description, its non-empty cost line and
  the tally of the item it uses where the cost line does not state it, each on
  a line of its own in that order, and is untitled with none of them
  (`buttonTitle`, VTT-1515); a description's own line breaks stand as written.
  A resource ability's cost line is the resource so named, a space and its
  `current/max` on the acting actor's sheet when the sheet holds it, `, costs `
  and the cost, and ` — not enough` when the actor cannot afford it, its
  current less its minimum being under the cost (VTT-1514); that of an ability
  that spends its item's tally is the tally, `, costs ` and the cost, with the
  same ending (VTT-1517); the cost line of an ability used at will is the
  `freeUsageName` of `layout`, and none when it is absent or empty, so the
  panel writes no word of its own for it (VTT-1516).
- **A condition.** Every window draws a disc's condition dots, in the
  order the fold applied them (VTT-835). `Namer.condition` names a
  condition with `nameIn`, the lookup that names an ability: by the name
  the window's condition list gives it, else, when the list gives it no
  name or an empty one, by its id, and by its id while the window holds no
  list. A disc's dot is titled by `ConditionDot.label`, which
  `tokensOnScene` sets from `Namer.conditionTitle`: the condition so named,
  then, when the list gives it a non-empty description, a line break and
  the description as written (VTT-862).
- **A catalogue entry and a place.** `Namer.entry` names an entry with
  `nameIn`, by the name the window's catalogue gives it, else by its id, and
  `Namer.place` names a place by the name the window's places give it, else
  by its key; for both an empty name is none (VTT-1030). `Namer.chart`
  names a chart (SPEC-034) with `nameIn`, by the name the window's charts
  give it, else by its id (VTT-1427). `Namer.held`
  answers, for a `referenceRemoved` or a `referenceChanged` of the log the
  namer walked, the entry and the place its reference held just before it:
  the namer walks the log from its first entry, taking each `actorAdded`'s
  and `referenceAdded`'s references and each `referenceChanged`'s place, so
  a line names what its reference held when its event was written, though
  its id is added again later as another entry. It answers nothing for an
  entry of another log, nor for one whose reference no earlier entry of the
  log held (VTT-1030).

A player's chips and the perch's buttons name a party member as the
`WatchableChanged` set names it, and a DM's or an agent's chips an actor as
the fold holds it, each by its id when that name is empty (VTT-404); the
panel's heading names its character as its chip does, else by the fold's
name, else by its id (VTT-836). The naming above does not reach them, nor
the actor of the console's Catalogue rows and removal buttons, which the
fold names (below), nor a condition or a reference on the panel's sheet,
which `sheetFor` names (VTT-842, VTT-1055), nor the entry an offer's button
names, which `offerLabel` names (VTT-1122).

**The card.** Each disc carries a `.token-card`: the naming, then, in a DM's
or an agent's window, "players see: " and what a player's window names the
token (`Namer.shown`, VTT-490), then the token's notes, then, in a DM's or an
agent's window, its GM notes, each only when non-empty (VTT-474, VTT-483).
`client/src/style.css` shows it on `.token:hover` and on `.token.pinned`, with
`pointer-events: none`, so a left click still reaches the board's handler and
answers as a click on the square under the pointer does (VTT-408; the owner's
ruling "Ja, som i dag" of 2026-10-24). A
disc in the right or the bottom half of its scene opens its card toward the
middle (`card-left`, `card-up`), since `.grid` clips what crosses its edge. A
right-click on a disc is prevented and hands its token's id to
`ViewExtras.onCardPin`; `paint` keeps the pinned id across paints, and a
right-click on the pinned disc unpins it.

**The lines.** `describe` in `client/src/view/spectator.ts` words every case of
`Envelope.payload`, and an envelope with none as "something happened"; it has
no `default`, so a payload added to the contract fails `task client:typecheck`
until it is worded (VTT-476). The Events panel's rows are `describe`'s words,
and for a use, and for a question over what the use has done so far,
`useBreakdown`'s after them (below). The Story draws each entry it keeps with
`tell`, which words a door naming an actor "<actor> opened a door" or "<actor>
closed a door", the actor named as the window names one, and one naming none "a
door opened" or "a door closed", naming no square (VTT-871), and every other
entry as `describe` does. An actor's arrival reads "<actor> is in the party" or
"<actor> comes into sight", and a door on the Events panel as the Story words
it, then " at x,y" (VTT-872). A token's placement reads "<token> is at x,y",
and a move "<token> moved to x,y", with " — " and its reason when it has one
(VTT-821), on the Events panel alone. An ability's line is "<actor> used
<ability>", then, for each of its `outcomes` in order, " on <target>: <result>,
rolled <total>", joined by ";", and with no outcomes " on " and its targets
joined by ", ". For an ability no list the window has read since it loaded
holds, `abilityLine` writes "an ability" in place of the ability, in both
shapes, and the line holds that ability's id nowhere (VTT-1230; the owner's
ruling of 2026-12-26). One a list holds with an empty name is written by its id
(VTT-1231). It never reads `outcome_summary`, `rolls`, `lookups` or `compared`,
so it shows what was rolled and never the total that roll was compared with
(VTT-1232, by the owner's ruling of 2026-10-24 on the ability's line). On the
Events panel alone, which a DM's and an agent's window draw, `useBreakdown`
writes after that line, each led by " | ": "through <entry>" when the use names
an entry, the entry as `Namer.entry` names it; then each of `rolls` as
"<target>: <expression> = <total>", the target as the window names an actor,
and, when the roll holds a die or an operand, " [" and "]" around them joined
by "; ", a die as "d<size> <result>" and an operand as its sigil ("#" for a
current value, "^" for a maximum, "~" for a category, else "@"), its scope
("caster.", "target." or "item."), its key, then, for an operand that is no
category and holds a word, "[<word>]", then a space and its value, a category's
being the word it holds, with a derived value's parts after it as " (<name>
<value>, …)", and an operand with no scope and no kind, which a read of a bound
name is (SPEC-032), as "@", its key and its value (`operandText`); then, when
the roll holds a reading, " {" and "}" around its readings joined by "; ", each
as its expression, " = " and its value, with its operands after it, " (" and
")" around them, joined by ", " (`rollLine`, VTT-1400); then each of `lookups`
as "<chart>: <keys> = <answer>", the chart as `Namer.chart` names it, the keys
joined by ", ", each its name, a space and the word it was given, else, when
that is empty, its number, and the answer its word, when it has one, then each
of its numbers as its name, a space and its value, joined by ", ", the whole
led by "<target>: " when the lookup names a target, the target as the window
names an actor (`lookupLine`, VTT-1427), and it writes none of a key's
operands; then each of `compared` the same way as a roll after "vs "
(VTT-1249). The Story writes none of it. On the Events panel alone, a resource
added reads "<actor> now has <resource> at <current>" and a resource removed
"<actor> no longer has <resource>", the resource as `Namer.resource` names it
(VTT-814), and a reference added reads "<actor> now holds <entry> in <place>",
a reference removed "<actor> no longer holds <entry> in <place>" and a
reference changed "<actor>'s <entry> is now in <place>", the entry as
`Namer.entry` names it and the place as `Namer.place` does, then, for an
addition or a change whose state is not empty, " (<state>)", the state as
written, and, for one that states a tally, ", " and the tally under the name
its form gives it (VTT-1509). An addition names the reference it carries, a
removal the entry and the place `Namer.held` answers for it, and a change the
entry `Namer.held` answers and the place the change sets; an addition carrying
no reference and a removal `Namer.held` answers nothing for read the
reference's id in place of "<entry> in <place>", its state and its tally, and a
change `Namer.held` answers nothing for reads it in place of "<entry>"
(VTT-1030): the Story writes nothing from a sheet, by the owner's rulings of
2026-11-16. A reference to an ability is worded the same way, its ability named
by its id, since `Namer.entry` looks it up in the window's catalogue, where no
entry shares an ability's id (SPEC-027). A whisper reads "The DM whispers to ",
its `to_actor_ids` named as the window names actors and joined by ", ", then ":
" and its text, or its `from_actor_id` so named, " whispers to the DM: " and
its text, and the Story draws it with the class `whisper` (VTT-597). A note's
key and an adventure's id are shown as the entry names them, a resource as
`Namer.resource` names it, and a condition as `Namer.condition` names it: a
`conditionApplied` line reads the actor, ` gained ` and the condition, and a
`conditionRemoved` line ` lost ` in its place (VTT-863). A `rulesetNamed` reads
"rules: <name>, version <version>", the ruleset's display name and its version
as the entry carries them, in the Story and on the Events panel alike
(VTT-985).

A use's first question reads as the use's line does, " — ", then "<actor> is
asked: " and its words, "the DM" for one asked of the DM; a later one the same
without the use (`askedLine`). A reply reads "the reply: " and the chosen
options' names or the chosen item's, the number, the actor chosen or the text,
or "a reply was given" when the log holds none of them (`repliedLine`).

**The console's rewrite.** `renderDMConsole` in `client/src/view/dm.ts` draws,
when the world holds a token, a "Describe tokens" group with one row per token
of the world, by id, each with the token's id and boxes for its name, notes,
GM name and GM notes, the two notes as textareas. A box with no draft shows
the token's present text. "Describe" sends `describeToken` with the four as
typed, empty ones included (VTT-464; "Ja, en kontroll i konsolen", the owner's
ruling of 2026-10-24). Once the server accepts it, the console clears that
row's drafts and no other row's, so the row's boxes are drawn as with no
draft (VTT-533).

**The console's catalogue.** `renderDMConsole` draws, after "Notes" and before
"Remove condition", a "Catalogue" group of rows (`reference-actor`,
`data-actor` the actor's id), by actor id compared with `<`: one for each actor
of the world whose sheet holds a reference, and, while an addition is offered,
which is while the window's catalogue holds an entry and its places a place, or
its list an ability and its places one that holds abilities, one for every
actor of the world; with no row it draws no group. A row is headed by the
actor's name in the fold, else its id, and holds, for each reference its sheet
holds, by id compared with `<`, a line (`data-reference` the id) labelled
"<id>: <entry> in <place>", then " (<state>)" when its state is not empty and
", " and its tally when it has one, the entry and the place as the console's
namer names them (above), and, for a reference in a place the window's places
mark as holding abilities, its ability in place of the entry, as the namer
names an ability (VTT-1140), so two copies of one entry in one place and state
are told apart by their ids. The line holds a select of the window's places, in
their order, each labelled as the namer names it, and the reference's own place
by its key after them when the window's places do not hold it, showing that
place until another is chosen; a state box showing the reference's state until
another is typed; for an entry whose form keeps a tally, or a reference that
holds one, a box showing it until another is typed; Change (`data-action`
`change-reference`), which sends `changeReference` of the place chosen, the
state trimmed and that tally, whole; and Remove (`data-action`
`remove-reference`). While an addition is offered, the row then holds, in this
order, a reference id box; a select of the window's places after a first option
of no value labelled "choose a place"; a select of what the chosen place holds;
a state box; a tally box, in a `label` (`reference-tally`) naming it, shown
exactly while the entry chosen is of a form that keeps one and emptied when
another is chosen; a current box and a max box, each inside a `label`
(`reference-resource`) whose text, before the box, names what the box asks for;
and Add (`data-action` `add-reference`) (VTT-1165). The select of what the
place holds offers, for a place the window's places mark as holding abilities,
every ability of the window's list, in the list's order, one the sheet holds
included, each labelled as the namer names an ability, after a first option of
no value labelled "choose an ability" (VTT-1140), and for any other place, or
none chosen, the window's entries, in the catalogue's order, each labelled as
the namer names it, after one labelled "choose an entry"; a change of the place
fills it again. The current box and the max box are shown exactly while the
chosen place holds abilities and the chosen ability's `usage` spends a resource
the actor's sheet, as the fold holds it, does not hold, and hidden otherwise,
each with its label; they follow each change of the place and of the choice
without a repaint. Each label reads the resource as `Namer.resource` names it,
then " now" or " max", and stays shown beside its box whatever is typed in it;
neither box has a placeholder (VTT-1139, VTT-1159). Add with the trimmed id
empty, or nothing chosen in either select, tells "a reference needs an id, an
entry and a place", "an ability" in place of "an entry" while the chosen place
holds abilities, through `DMDeps.notify` and sends nothing. With the value
boxes shown, Add then reads each trimmed, an integer being an optional sign and
digits that a 32-bit signed field can hold: a current that is not one, an empty
one included, tells "Give <resource> a current value that is a whole number
from -2147483648 to 2147483647.", and then a max that is neither empty nor one
"Give <resource> a max that is a whole number from -2147483648 to 2147483647,
or leave it empty for none.", each sending nothing (VTT-1157, VTT-1158,
VTT-1161). With a tally box shown, Add and Change tell "Give <tally> a value
that is a whole number from 0 to 2147483647." for anything else, an empty box
included, and send nothing (VTT-1518). Otherwise Add sends `addReference` of
the trimmed id, the entry or the ability chosen, the place, the trimmed state,
an empty one included, the tally where its box is shown, and, with the value
boxes shown, that resource under `resources` at the current and the max, an
empty max as 0, none (VTT-1057, VTT-1139); with them hidden it sends no
resources, whatever was typed for an earlier choice (VTT-1160); `addReference`
in `client/src/commands.ts` takes the resources, none when it is handed none.
What each of a row's boxes and selects holds is kept in `draft` under a key
naming its field and the actor's id, and for a reference's line that
reference's id too, and each box carries that key as its `data-field`. Remove
asks first, through `DMDeps.confirm` and inside the press `sending` runs:
"Remove <id>: <entry> in <place> from <actor>? Its id and state go with it.",
"id, state and tally" for one that keeps a tally, named as the row names them,
a reference to an ability by its ability; a no sends nothing, and a yes sends
one `removeReference` naming the actor and the reference, and clears nothing
(VTT-1058, VTT-1140). `app.ts` hands `DMDeps.catalogue`, `DMDeps.places` and
`DMDeps.forms` the catalogue, the places and the forms of the newest
`/api/ruleset` read's answer, `DMDeps.abilities` its abilities, every ability
the served ruleset holds for the DM and the agent (SPEC-012), and
`DMDeps.properties` its properties, so with no ruleset served the group offers
no ability. Whether the server accepts any of these, and what an addition's
resources and a removal of a reference to an ability append, is SPEC-013's and
SPEC-028's.

**The console's conditions.** `renderDMConsole` draws a "Remove condition"
group whenever an actor of the world holds a condition: one button per
condition each actor holds (`data-action` `remove-condition`), labelled the
actor's name in the fold, else its id, `: `, the condition as
`Namer.condition` names it, and ` ✕`, which asks first (below) and on a
yes sends `removeCondition` with the actor's and the condition's ids
(VTT-864, VTT-965). Its namer is the Catalogue group's (above), and
`app.ts` hands `DMDeps.conditions` the conditions of the newest
`/api/ruleset` read's answer (VTT-865).

**The console's Remove actor asks first.** While no `remove_actor` it sent
is unanswered, Remove actor pressed with an actor id that is not blank asks
the DM through `DMDeps.confirm`: "Remove <actor>? Nothing brings it back,
and its tokens leave the board.", the actor shown by its name in the
console's fold for the trimmed id, else by the id (VTT-950); pressed with
`actor-id` empty or white space, it shows `name the actor to remove`, asks
nothing and sends nothing (VTT-951). A no sends nothing and leaves
`actor-id` as typed (VTT-948); a yes sends one `remove_actor` naming the
trimmed id (VTT-947). The question and the notice sit inside the press
`sending` runs, so a press its lock holds back shows, asks and sends
nothing.

**The console's Remove token asks first.** While no `remove_token` it sent
is unanswered, Remove token pressed with a token id that is not blank asks
the DM through `DMDeps.confirm`: "Remove <token> from the board? Its place,
names and notes go with it.", the token shown by its GM name in the
console's fold for the trimmed id, else its actor's name, as a DM's board titles a token
(VTT-484), else its name, else the trimmed id (VTT-952); pressed with
`token-id` empty or white space, it shows `name the token to remove`, asks
nothing and sends nothing (VTT-955). A no sends nothing and leaves
`token-id` as typed (VTT-954); a yes sends one `remove_token` naming the
trimmed id (VTT-953). As for Remove actor, a press its lock holds back
shows, asks and sends nothing.

**The console's Delete note asks first.** While no `delete_note` it sent is
unanswered, Delete note pressed with a key in `note-key` that is not blank
asks the DM through `DMDeps.confirm`: `Delete the note "<note>"? Its title
and text go with it.`, the note shown by its title in the console's fold for
the trimmed key, as `renderNotes` in `client/src/view/spectator.ts` heads a
note, else by the trimmed key (VTT-956); pressed with `note-key` empty or
white space, it shows `name the note to delete`, asks nothing and sends
nothing (VTT-959). A no sends nothing and leaves `note-key` as typed
(VTT-958); a yes sends one `delete_note` naming the trimmed key (VTT-957),
and `note-key` stays as typed after its answer, whatever it is (VTT-517,
VTT-533, VTT-962). A key the fold holds no note of is asked by that key and
sent; the server refuses a `delete_note` naming a key its own state holds no
note of (`engine.Apply`). As for Remove actor, a press its lock holds back
shows, asks and sends nothing.

**The console's Remove condition asks first.** While no `remove_condition` it
sent is unanswered, a button of the "Remove condition" group asks the DM
through `DMDeps.confirm`: `Remove <condition> from <actor>? Nothing in the
console puts it back.`, the condition and the actor named by the two strings
the button's label shows (VTT-964). A no sends nothing; a yes sends one
`remove_condition` naming the actor's id and the condition's id (VTT-965), and
clears nothing. The console sends no `use_ability`, the command through which
a ruleset applies a condition (`git grep -n useAbility client/src/view` finds
it in `player.ts` alone, whose panel a DM's window also draws). As for Remove
actor, a press its lock holds back shows, asks and sends nothing.

**The console's teams.** `renderDMConsole` draws a "Teams" group in every
DM's and agent's console (VTT-1295, VTT-1296; SPEC-030). It holds each team's
name; for each pair of teams, once, a row labelled with the two names and
the stance the campaign holds, a choice of the three stances starting at
the held one, and "Set", which sends `setStance` with the pair and the
stance chosen; for each actor, by id, a row saying the team it is on, "no
team" for an actor on none and "a team" for one on a team the window does
not hold, a choice of the held teams starting blank, and "Set team", which
sends `setActorTeam` with the actor and the team chosen, a blank choice as
no team; and boxes for a team's id and name, one choice per held team of the
stance toward it, starting blank, and "Add team", which sends `addTeam` with
the id, the name and each stance chosen, a blank choice left out. "Add
actor" holds a choice of the held teams, starting blank, and sends the one
chosen as the actor's `teamId`, a blank choice as none. The console refuses
no team and no stance itself: what the server refuses, it shows (SPEC-030).
These rows are where the console lists actors with their teams (VTT-1296);
the control list under "Who controls what" names no team. Held by
`client/test/dm-teams.test.ts`.

**A team in the other views.** `describe` words a `teamAdded` as "team"
followed by its name and "added"; a `stanceChanged` as the two teams' names,
"and" between them, followed by "are now" and "enemies", "neutral" or "allied";
and an `actorTeamChanged` as the actor's naming followed by "is now on" and the
team's name, or by "left the team" when it names none, a team the window does
not hold being "a team". The Story holds none of the three (`feed.ts`). A
player's and a spectator's log holds no team and no stance, and names an
actor's team only when it is the log's own (SPEC-016). A spectator's window
draws a log that carries teams as it draws the same log with every team
removed: the Story, the board and the panel. So does a player's, apart from the
target buttons, the reach marks and the question of an armed ability that holds
an `aimAt`, and the question before a reply (VTT-1475, VTT-1488,
`client/test/player-teams.test.ts`). The Events panel is drawn for a DM and an
agent alone.

**The console's roster.** `renderDMConsole` draws "Who may do what" whenever
the roster was read: one row per participant `/api/participants` answered,
with their name and the role it answered (SPEC-009). A player's row offers
"Make spectator", which asks the DM first through `DMDeps.confirm`: "Make
<name> a spectator? They no longer control <actors>.", each actor the
console's fold counts the player among the controllers of shown by its name,
else its id, sorted, and joined by " and " (VTT-901, VTT-902). A no sends
nothing; a yes sends one `promoteParticipant`, which names `spectator`
(`client/src/commands.ts`, VTT-903), and reads the roster again once it is
answered (VTT-904). No row offers a promotion to player: a grant makes one
(VTT-905). Boot is SPEC-009's. Since a role follows control, a Grant on a
"Who controls what" row and a removal of an actor, both sent through
`sending`, read the roster again once the server accepts them, and a held
actor's revoke button once its revocation is answered; none reads it when its
command is sent (VTT-933). Of the commands sent through `sending`, only those
two set `rereads` (`git grep -n 'rereads' -- client/src`): a Say, an Add actor
and a Place read it at no answer (VTT-932).

### What a Go reader holds

`internal/harness`'s `Client` hands its reader on `Events()`, a `Delivery`
each, every entry it is sent, whatever its sequence or event id (VTT-427),
and each `ViewpointChanged`, nobody's included, in the order the connection
was sent them (VTT-409). It hands nothing else there: a result answers its
command, `CatchUpHead` is read through `CatchUpHead`, and `Client.readLoop`
drops the other arms, `WatchableChanged` and the presence frames among them.
`Dial` given a log names it in the handshake's `log` beside `after`, and
given none sends no `log` (VTT-410).

The scenario engine (`RunScenario` in `internal/harness/engine.go`) keeps each
seat's history as what it was sent, switches included. A seat holds the log its
last switch names (`heldLog`), and before any switch it holds none. Its current
run (`currentRun`) starts at its last entry of sequence 1 after its last switch
to another log than the one it held, or straight after that switch when no such
entry follows; a seat never told starts it at its last entry of sequence 1, and
has none without one. A character seat whose first entry after a switch to
another log is not of sequence 1 fails the step that drained it (VTT-411,
`logBreak`). A reconnect step drains a character seat's old connection, then
redials through the `Dialer`, which `dialerFor` in `cmd/vtt/client_run.go`
builds, naming in `log` the actor whose log the seat holds, and no `log` when
it holds nobody or was never told (VTT-414). It expects the current run's
entries above the step's cursor when the seat holds an actor's log, and the
whole current run otherwise, since the gateway ignores the cursor of a dial
that names no `log` (VTT-349, `replayWanted`). It fails a redial told another
log when the seat held an actor's log (VTT-412), and compares a character
seat's replay entry by entry, whole (VTT-413), and a world seat's by event id
and sequence, which a world event's unique id allows (VTT-382). A character
seat's history then becomes what it held before its current run, followed, when
the redial names an actor's log, by the run's switches and its entries at or
below the cursor, and then by what the redial sent; a world seat's becomes what
it held at or below the cursor, followed by the replay. An accepted command
step whose result names no sequence waits for no world seat and drains the
character seats (VTT-415). The probes fold the first participant's log
(`probeLog`): its current run when it is a character seat, and its every entry
when it is a world seat.

The soak (`RunSoak` in `internal/harness/soak.go`) keeps what each seat was
sent, switches included. It counts only entries as a leak (`leakedBelow`,
`grewSince`) and when it waits for a sequence (`waitFor`), while `settle` waits
for a seat's whole history, switches included, to stop growing. A checkpoint
fails when a character seat's stream, since the last checkpoint, breaks its
log, a first entry after a switch to another log that is not of sequence 1
included (VTT-359, VTT-411), and that seat is not compared at that checkpoint
or at any later one. After the observer's comparison, `checkLogSeat` takes each
character seat whose stream has not broken its log: it dials the seat naming
the log it holds, or no `log` for nobody or a seat never told (VTT-428), reads
to the highest sequence of the seat's current run, and resumes an overflow with
the same log. The checkpoint fails when the fold of the current run differs
from the fresh dial's (VTT-416), when either does not fold (VTT-431), when the
fresh dial ends short of that sequence (VTT-430), or when the seat was told a
log and the fresh dial is told another, nobody included (VTT-429).

`vtt mcp` (`Server` in `internal/mcp/server.go`) holds the log its connection
was last told: none for a world connection or one never told, `""` for nobody,
an actor's id otherwise. At a `ViewpointChanged` naming another log, the first
included, it discards its history and its cursor (VTT-418); at one naming the
log it holds, it keeps them (VTT-419); both are `recordSwitch`. Its cursor is
the highest sequence it has been sent of that log since it last discarded, and
`recordEvent` keeps no entry at or below it. A redial names in `log` the actor
whose log it holds, and no `log` for the world or nobody (VTT-420), with
`after` at the cursor (VTT-421). `get_state` and `get_events_since` read one
copy of the history, its head and its log (`readSnapshot`), and name the log in
`"log"`: the actor's id, `""` for nobody, and no key while it holds none, as on
a world connection (VTT-422). Their `headSequence` counts within that log, and
is 0 after a discard until an entry of the new log arrives: `get_state`'s
description tells the agent to compare a `headSequence` only with one answered
under the same log, and `get_events_since`'s to page again from `afterSequence`
0 when the log differs from the one its last answer named.

`vtt state dump` (`newStateDumpCmd` and `drainToHead` in
`cmd/vtt/state_dump.go`) dials with `after` 0 and names no `log` (VTT-432), so
it opens on the world for a DM or an agent, and on the seat's default log
otherwise (SPEC-015). It remembers the log the first `ViewpointChanged` names,
and any later `ViewpointChanged` ends its read (SPEC-007), one naming the log
it holds included (VTT-435), since every later `ViewpointChanged` is followed
by its log from the first entry, or by none, for nobody. At one before its
catch-up has reached its head, the dump refuses: it prints no state and exits
non-zero (VTT-423), and its error, which wraps `errMovedBeforeHead`, names the
log it held and the one the seat was moved to, or nobody (VTT-424). At one
after its head, it prints the fold of the log it held (VTT-425). A
`PresenceSnapshot`, `PresenceChanged` or `WatchableChanged` neither ends its
read nor enters its fold (VTT-433). It prints the fold with `headSequence`, the
highest sequence it folded, entries sent after its head included (VTT-434), and
with `"log"` as `get_state` does: none when it read no `ViewpointChanged`, as
on a world connection (VTT-426).

`vtt events tail` (`cmd/vtt/events_tail.go`) dials naming no `log` and prints
each entry it is sent, and no switch.

## Consequences

- A window that is not a DM's or an agent's names no actor or token by its id
  on a disc, a card, a target button or a Story line; the chips, the perch
  and the panel's heading name an unnamed party member by its id (VTT-404,
  VTT-836). The frames it is sent
  still carry the ids, and `outcome_summary` (SPEC-007).
- A player's and a spectator's board shows no resource value: a player
  reads their character's values on the panel's sheet, and a seen
  companion's nowhere, by the owner's ruling of 2026-11-17.
- A kind of sheet section the route adds, once `SheetSection` in
  `client/src/metadata.ts` names it, fails `task client:typecheck` at
  `sheetFor`'s switch until the client handles it.
- A payload added to the contract needs a line in `describe`, and an answer
  in `STORY` whether the Story draws it, before the client typechecks.
- A map added to the dump goes through `sortedMap`: built as an object, it
  writes its integer-like keys first, while Go writes every key in the byte
  order of its UTF-8.
- An input or a textarea added to a view needs a `data-field` unique in the
  tree it is drawn in, or a repaint takes its focus, or hands the focus to the
  first box in tree order with the same field.
- Text a box must keep across a repaint needs a home outside the tree, as
  `draft`, `JoinViewState` and `PlayerUIState` are; a box keeps none itself.
- The console's Say and a player's panel's Say share the field `say-text`
  and the action `add-narration`. No window draws both: a player's window
  draws no console, and a DM's or an agent's panel draws no Say (VTT-532).
- `draft` and `unanswered` belong to the module, not to one console: they
  last as long as the page, or the bun process that runs the client's tests.
  A test that types into the console's Say empties both its boxes when it
  ends (as `forgetTheSay` in `client/test/support/say.ts` does), and a test
  that holds a line unanswered answers it before it ends. Otherwise a later
  test in that process finds the text in its console, or its Send sending
  nothing.
- A view handed `act` that changes what it draws at an answer asks for its
  own repaint: `act`'s paint runs before the view's handling of the answer.
- A command whose answer never comes holds the control that sent it:
  nothing in `client/src` times a command out (`git grep -n
  'setTimeout\|setInterval' client/src` prints nothing). The one read the
  client bounds in time is `/api/derived`'s: `git grep -n 'AbortSignal'
  client/src` prints the `signal` parameter of `getJSON` and
  `fetchDerived`'s `AbortSignal.timeout(DERIVED_READ_LIMIT_MS)`, the one
  signal any read is handed.
- A derived row is as new as the window's last answered read: between a
  change of the drawn actor's sheet and that read's answer the panel draws
  no derived row, and after a failed read it draws none until the sheet
  next changes or the page is loaded again.

- The Events panel is no boundary and leaves out no kind and no run: it
  shows only entries of the log the window holds, the newest of them
  (VTT-448), and a window that draws it holds the world log, which holds no
  run, so that window's Story shows each entry `told` keeps. What a
  connection is sent is SPEC-015's.
- A correction's grants and applied conditions of a run's actor, written
  directly behind the run at a later event with nothing between, are left out
  with it, as when the world adds an id again as another, out of sight, as a
  party member with no attributes, categories, numbers per value, resources
  or module data; `add_actor`'s description tells the agent never to add an
  actor under an id the campaign has had (VTT-390). A
  `resourceAdded`, a `resourceRemoved`, a `referenceAdded`, a
  `referenceRemoved` or a `referenceChanged` is no part of a run, so where
  such a correction sends some, they end it:
  the conditions behind them are drawn, and they and the grants are not.
- A party member whose sheet holds no attributes, categories, numbers per
  value or module data, corrected at
  its first sight in a log that held it unseen, or in its own log when that
  log opens for it already a party member (SPEC-021, SPEC-016), draws no line
  of its resources, its references, the abilities among them, or its
  control; each condition it holds is a bare `conditionApplied` and is
  drawn, unless the correction sits directly
  behind a run of the same actor (above). A run at a companion's first sight
  draws no line, and its token's arrival is a `tokenPlaced`: the board draws
  it, and the Story does not.
- A token going out of sight draws no line, nor do the `tokenHidden` entries
  by which a log that resumes hides every token it holds before the
  projection places what its character sees (SPEC-021).
- A player learns of a grant of control by the window offering the
  character: nothing in the Story says it (the owner's ruling of
  2026-11-16). A taking back is told by the toast "You no longer play …"
  (`onPartyMembersLeft` in `client/src/app.ts`).
- A page opened after an ability was added to or removed from a sheet is
  told nothing of it, since its first set hands over nothing (VTT-733), and
  a reload forgets the names earlier answers gave.
- No player's or spectator's window is told of a change to a reference to
  a catalogue entry: no set changes for it (VTT-1107, SPEC-015) and the
  Story draws no line of it, so no toast or line tells it, and a player
  sees it on the panel's sheet of the character they look through once its
  log is sent the change, the panel then offering, or no longer offering,
  an ability through that reference (above). With a ruleset served, an
  addition or a removal of a reference that changes the abilities a party
  member holds changes the set of each player who controls it, whose
  window tells them (above, SPEC-015). Only the DM's and the agent's Events
  panel words either (above).
- A creature made a party member in a character log's sight is drawn no
  "<actor> is in the party" line, though the log held it as a creature until
  then: the run that introduces it whole is left out, and so is the
  forwarded grant behind it.
- A live window can draw "<actor> left" for a moment: it folds and paints
  each entry as it arrives (`Session.ingest`, then `paint`), and a bare
  `actorRemoved` that is the log's last entry is not yet a run, so it is drawn
  until the `actorAdded` behind it arrives.
- A page whose first read of `/api/me` fails is not read again until it is
  loaded again, so a DM's or an agent's page whose first read fails shows no
  Events panel until it is loaded again. A 401 from that read, or from a
  later step of the chain, says the window's participant was removed, though
  a token stored for another campaign served on the same address is answered
  401 too (the owner's ruling of 2026-10-31); any other failure forgets
  nothing, since the read surface answers an identity store that cannot
  answer with 503 (SPEC-012).
- A client that holds a character's log names it on a redial: the gateway
  ignores the cursor of a dial that names no `log` and opens on the default,
  from its first entry (SPEC-015).
- A reload under the same token keeps the viewpoint: a page loaded afresh in
  a tab opens on the actor the last `ViewpointChanged` sent to a page in that
  tab under its token named, while the participant may still watch it
  (SPEC-015). Nothing promises it outlives the tab (VTT-444), and a
  duplicated or restored tab, which a browser may give a copy of the tab's
  storage, is neither promised it nor refused it.
- The browser client's one logout is `forget`, the only call of `Auth.clear`
  (`git grep -n 'Auth.clear\|auth.clear' client/src` finds it and the warning
  above the key in `startSession`), and it runs only when the gateway has
  declared the credential dead; nothing in the window logs out by choice.
  The key carries the token, so `forget` removes the key with the token, and
  a page under that token in that tab then names no `log` (VTT-579).
- Whom a connection may watch is the gateway's to decide. The browser client
  offers a switch only to a party member the last `WatchableChanged` names, or
  to nobody on the perch: every `set_viewpoint` it sends goes through
  `switchTo` in `client/src/app.ts`, which the chips and the perch are handed
  with that set, or through `playerClickFor` in `client/src/view/player.ts`,
  which filters by it (`git grep -n 'setViewpoint(' client/src`). A refused
  `set_viewpoint` changes neither what it holds (VTT-394 to VTT-396) nor whom
  it shows as watched (VTT-407). `vtt mcp`'s `set_viewpoint` tool takes any
  id, and the gateway refuses a perch the participant may not watch
  (SPEC-015).
- A player's window answers a board click by the last `SceneSeen` it
  folded for the scene, not by what the server sees now: between a move the
  server accepts and the frames that follow it, a click on a square just
  seen sends nothing, and a move onto a square no longer seen reaches the
  server, which refuses it (VTT-601, SPEC-013).
- An arm added to `engine.State.Blocked` inside the grid needs the same arm
  in `blocksMove` and a square of `contract/testdata/blocked_squares.json`
  that it decides; added to one side alone, no test holds the two alike
  until the fixture holds such a square.
- VTT-394 to VTT-398 are the browser client's, held by its tests. A Go
  reader's rules are rows of their own; those this record carries are listed
  below.
- The scenario engine compares a character seat's replay whole, not by event id
  and sequence alone as it does a world seat's: a log's own entries carry no
  event id, and the entries forwarded from the world share its ids (SPEC-021).
  The soak compares a character seat's folds rather than its entries.
- A dump never prints the fold of more than one log: one moved before its
  head refuses rather than splice two logs, and the caller can dial again.
- Each soak checkpoint dials afresh every character seat whose stream has
  not broken its log, beside the observer's fresh dial.

## Requirements

VTT-393, VTT-394, VTT-395, VTT-396, VTT-397, VTT-398, VTT-403, VTT-404,
VTT-405, VTT-407, VTT-408, VTT-409, VTT-410, VTT-411, VTT-412, VTT-413,
VTT-414, VTT-415, VTT-416, VTT-418, VTT-419, VTT-420, VTT-421, VTT-422,
VTT-423, VTT-424, VTT-425, VTT-426, VTT-427, VTT-428, VTT-429, VTT-430,
VTT-431, VTT-432, VTT-433, VTT-434, VTT-435, VTT-443, VTT-444, VTT-445,
VTT-446, VTT-447, VTT-448, VTT-464, VTT-474, VTT-475, VTT-476, VTT-483,
VTT-484, VTT-489, VTT-490, VTT-491, VTT-492, VTT-494, VTT-500, VTT-501,
VTT-502, VTT-517, VTT-518, VTT-520, VTT-521, VTT-522, VTT-523, VTT-524,
VTT-526, VTT-527, VTT-528, VTT-530, VTT-531, VTT-532, VTT-533, VTT-534,
VTT-535, VTT-536, VTT-537, VTT-538, VTT-540, VTT-541, VTT-572, VTT-573,
VTT-574, VTT-575, VTT-576, VTT-577, VTT-579, VTT-580, VTT-593, VTT-594,
VTT-595, VTT-596, VTT-597, VTT-599, VTT-600, VTT-604, VTT-605, VTT-606,
VTT-666, VTT-668, VTT-672, VTT-679, VTT-712, VTT-732, VTT-733, VTT-752,
VTT-753, VTT-758, VTT-759, VTT-770, VTT-771, VTT-772, VTT-773, VTT-774,
VTT-810, VTT-812, VTT-814, VTT-815, VTT-816, VTT-817, VTT-818, VTT-820,
VTT-821, VTT-823, VTT-834, VTT-835, VTT-836, VTT-837, VTT-838, VTT-839,
VTT-842, VTT-845, VTT-862, VTT-863, VTT-864, VTT-865, VTT-866, VTT-871,
VTT-872, VTT-876, VTT-881, VTT-882, VTT-883, VTT-885, VTT-886, VTT-887,
VTT-888, VTT-901, VTT-902, VTT-903, VTT-904, VTT-905, VTT-917, VTT-918,
VTT-920, VTT-932, VTT-933, VTT-934, VTT-935, VTT-936, VTT-937, VTT-938,
VTT-939, VTT-947, VTT-948, VTT-950, VTT-951, VTT-952, VTT-953, VTT-954,
VTT-955, VTT-956, VTT-957, VTT-958, VTT-959, VTT-960, VTT-961, VTT-962,
VTT-963, VTT-964, VTT-965, VTT-966, VTT-967, VTT-968, VTT-969, VTT-974,
VTT-979, VTT-983, VTT-985, VTT-987, VTT-1023, VTT-1024, VTT-1025, VTT-1028,
VTT-1030, VTT-1055, VTT-1057, VTT-1058, VTT-1074, VTT-1075, VTT-1120, VTT-1121,
VTT-1122, VTT-1139, VTT-1140, VTT-1154, VTT-1157, VTT-1158, VTT-1159, VTT-1160,
VTT-1161, VTT-1162, VTT-1165, VTT-1194, VTT-1195, VTT-1196, VTT-1197, VTT-1217,
VTT-1218, VTT-1219, VTT-1221, VTT-1222, VTT-1227, VTT-1228, VTT-1230, VTT-1231,
VTT-1232, VTT-1234, VTT-1249, VTT-1295, VTT-1296, VTT-1309, VTT-1310, VTT-1311,
VTT-1312, VTT-1313, VTT-1400, VTT-1421, VTT-1426, VTT-1427, VTT-1458, VTT-1459,
VTT-1460, VTT-1472, VTT-1473, VTT-1474, VTT-1475, VTT-1476, VTT-1477, VTT-1478,
VTT-1488, VTT-1493, VTT-1494, VTT-1497, VTT-1509, VTT-1514, VTT-1515, VTT-1516,
VTT-1517, VTT-1518, VTT-1526.
