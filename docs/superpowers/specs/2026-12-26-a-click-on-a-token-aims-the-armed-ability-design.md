# A click on a token aims the armed ability, and the board shows what it can reach

## The problem

**Two targets a window cannot name are one word.** With an ability armed,
`renderPlayerPanel` (`client/src/view/player.ts`) draws one button per token
`targetableTokens` (`client/src/player.ts`) answers, labelled by
`names.token`. For a player that is the token's player-facing name, and for a
creature the table has not named it is `UNNAMED` (`namer` in
`client/src/view/naming.ts`). Two such creatures within reach are two buttons
reading the same, in the order of their token ids, which the window never
shows. Nothing on the board says which button is which token.

**The board ignores the click a player reaches for.** `moveCommandFor`
(`client/src/view/player.ts`) answers no command for a board click while an
offered pair is armed (VTT-1162), so a click on the token one means to aim at
does nothing. `playerClickFor` runs before it and turns a click on another
party member's square into `setViewpoint`, armed or not, so an ability aimed
at an ally by a click changes whose eyes the window looks through instead.

**The panel does not say what comes next.** With nothing armed and a token on
the board it draws the hint "Click the board to move."; with a pair armed it
draws the heading "Targets (range N)" and the buttons, and no sentence. That
an ability is chosen first and its target second is written nowhere in the
window.

**Another creature's ability is written by its id.** `abilityLine`
(`client/src/view/spectator.ts`) names the ability through `names.ability`,
which is `nameIn`: the name the window's ruleset list gives that id, or the
id. `abilitiesReadBy` (`internal/gateway/metadata.go`, VTT-1105) serves a
player only the abilities their own actors hold, so the list a player's
window has never holds a hostile creature's ability and the Story reads
"a creature used goblin-scimitar on Tobbe: hit, rolled 23". The line withholds
the creature's name and prints an identifier that describes it. That
fallback is a recorded decision: VTT-734 and SPEC-022 say a window names by
its id an ability no answer since it loaded held (the owner's ruling OD-5 of
2026-11-14). This ticket overturns it for the Story's line of a use, on the
owner's ruling of 2026-12-26 ("inget namn"), and leaves it standing for the
toast `sheetNews` writes and for the DM console's Catalogue group
(VTT-1140).

### How MapTool does this

Read in `~/dev/RPTool/maptool` before this was written (rule 9).

MapTool has no target. A token is selected on the map (`PointerTool`,
`SelectionModel`), and a macro reads the selection (`getSelected` in
`FindTokenFunctions`); the owner's own framework does the same in
`useAbility.mts`, where the target is whatever was selected before the
ability was pressed. The selection is local to one window and is drawn as a
border around the token's footprint (`SelectionRenderer.drawSelectBorder`),
in one colour for a token the viewer owns and another for one it does not. A
token the viewer can see can be selected whether or not it is owned
(`SelectionModel.isSelectable`). Duplicated tokens are told apart by a number
appended to the name (`MapToolUtil.nextTokenId`).

**Borrowed:** a border around the token's square as the mark; that the mark
is the window's own and never reaches the server; that what can be seen can
be aimed at, and ownership decides only who may act.

**Not borrowed: the selection as the target.** There one set means "who
acts" in one macro and "who is acted on" in the next, and a selection left
over from earlier is attacked. This client already has the explicit step,
arming an ability, and the click is read only while one is armed.

**Not borrowed: numbering.** A number is part of a name, and here the server
withholds a creature's name and sends a window only the tokens its character
sees. A number given per window would differ between two players at one
table, and one given by the server would show a gap where an unseen creature
stands.

## Done looks like

Each item but the last is held by tests in `client/test/`, new unless the
item says it is a guard, on a board
with an acting token and two tokens the window cannot name within the armed
ability's reach.

1. **A click aims.** With a pair armed, a board click on a square holding
   one token within reach sends one `use_ability` naming the acting actor,
   the armed ability, that token's actor and the armed reference, and
   disarms. On today's tree the same click sends nothing.
2. **A click on an ally aims too.** The same click on the square of another
   party member the window may watch sends that `use_ability` and no
   `setViewpoint`. On today's tree it sends `setViewpoint`. A click on the
   acting actor's own square, whose token is always within reach, aims at
   the acting actor; today it sends nothing.
3. **A player is asked before aiming at another party member.** In a
   player's window, a click or a button press that aims the armed ability at
   a party member other than the acting one first asks "Use <ability> on
   <name>?". Answered yes, it sends the use and disarms; answered no, it
   sends nothing and the pair stays armed. Aiming at the acting actor
   itself, or at any other token, asks nothing, and a DM's or an agent's
   window asks nothing. On today's tree the button sends at once.
4. **A click elsewhere still sends nothing.** With a pair armed, a click on a
   square holding no token within reach, or on a square the window's
   `Scene.Visible` omits, sends no command and leaves the pair armed, and a
   click with the door tool armed does what it does today. These hold on
   today's tree and are kept as guards, with one exception: a click on the
   seen square of a watchable party member who is out of reach sends
   `setViewpoint` today and sends nothing after this. Also new: a click on a
   square holding more than one token within reach sends nothing.
5. **The board marks what can be reached.** With a pair armed and the door
   tool not armed, exactly the
   token elements the board draws for tokens the panel draws target buttons
   for carry the mark; with nothing armed, a pair the sheet no longer
   offers, or the door tool armed, none does. A token the panel has a button for and the board does
   not draw, because its square is not seen now, has no element to mark.
6. **A button and its token point at each other.** While the pointer is over
   a target button, the token element whose token that button aims at, and
   no other, carries a second mark; while the pointer is over a marked token,
   its button and no other carries one.
7. **The panel says the next step.** With nothing armed and an ability
   button drawn, the panel's hint says that an ability is chosen and then its
   target; with a pair armed, a reach and the door tool not armed, the panel
   says to click a marked token or a button.
8. **A use the window cannot name carries no id.** The Story line for an
   `abilityUsed` whose ability no ruleset list the window has read since it
   loaded holds reads
   "<actor> used an ability on <target>: <result>, rolled <total>", and
   holds the ability's id nowhere, in a player's window and in a DM's alike.
   A use of an ability some such list holds reads as it does today, and so
   do the toast and the console's Catalogue group.
9. **`task check` is green**, and `task e2e` passes.

## Rules this puts on the system

- With an offered pair armed and the door tool not armed, a board click on a
  seen square holding exactly one token within the armed reach sends the use
  a press of that token's target button sends, and disarms; it sends neither
  a move nor a change of viewpoint.
- In a player's window, a use aimed at a party member other than the acting
  one is sent only after the player has answered yes to a question naming
  the ability and the target; no other use is asked about.
- With an offered pair armed and the door tool not armed, a board click on
  any other square sends nothing and leaves the pair armed. VTT-1162 stays true as worded, since an armed
  click still sends no move.
- The board marks a token it draws as reachable exactly when the panel draws
  a target button for it and the door tool is not armed.
- Pointing at a target button marks its one token, and pointing at a
  reachable token marks its one button.
- The panel's hint names the two steps while nothing is armed and an ability
  button is drawn, and names the click and the buttons while a pair with a
  reach is armed and the door tool is not.
- The Story writes an ability's use without the ability's id when no
  ruleset list the window has read since it loaded holds that ability.

Rows this makes false or narrower, each to be withdrawn with a successor
when ids are allocated: **VTT-940**, which sends `set_viewpoint` for a click
on a watchable party member's square with no word about an armed ability;
**VTT-734**, which names the Story beside the message as writing the id;
**VTT-477**, whose "names the ability" becomes "names it when a list holds
it"; **VTT-1123**, whose press of a target button sends at once, which a
player's press at another party member no longer does. VTT-888, VTT-935,
VTT-936, VTT-938, VTT-939 and VTT-1140 are read and stand.

No rule is put on the server: which abilities a participant is served
(VTT-1105) and what `use_ability` accepts are unchanged.

The question is asked of every ability alike, because nothing a window holds
says whom an ability is for or whether it harms: `Targeting`
(`internal/rules/format.go`) carries a range and a number of targets. The
owner's ruling of 2026-12-26: whom an ability may be aimed at is the
ruleset's to say, and until it can, a player is asked. ADR-012's groups are
where that is said; this ticket adds nothing to the ruleset format.

## What it touches

One component, the client, in this order:

- `client/src/view/spectator.ts`: `abilityLine`; `renderDisc` and the board's
  extras, for the two marks.
- `client/src/view/naming.ts`: a way for `abilityLine` to learn that no
  list holds an ability. `Namer.ability` keeps its answer, because
  `client/src/view/dm.ts` reads it for the Catalogue group (VTT-1140), and
  `dm.ts` is not touched.
- `client/src/player.ts`: the one place that says which tokens an armed pair
  reaches, read by both the panel and the board.
- `client/src/view/player.ts`: `moveCommandFor`, `playerClickFor`, the target
  buttons and the hint in `renderPlayerPanel`.
- `client/src/app.ts`: the `onCell` wiring and what `paint` hands the board.
- `client/src/style.css`: the two marks.
- `client/test/`: new tests; every test that cites VTT-940, found by a
  search for the id under `client/test`, `player.test.ts`,
  `qa-switch.test.ts` and `app.test.ts` among them; the tests in
  `qa-ability-target.test.ts` in which a player presses a party member's
  target button; the test in `spectator-view.test.ts` that expects the hint
  "Click the board to move." with an ability offered; and each test whose expected Story
  line holds an ability's id for an ability its fixture's list does not
  hold, to be found among `qa-what-a-window-shows.test.ts`,
  `qa-story-mechanical.test.ts`, `app.test.ts`, `spectator-view.test.ts`,
  `sheet-news.test.ts` and `naming.test.ts`.
- `tools/ts-mutation-equivalents.txt`: the adjudications that rest on
  `moveCommandFor` and `onCell`, re-read against the changed code.
- `cmd/vtt/webdist/`: rebuilt by `task build:client`.
- `docs/requirements.md`.

## Specifications this moves

- `docs/specifications/022-a-client-holds-one-log.md`: its sections on the
  panel's targets, the board click and the naming of an ability, and its
  principle 14, which says a player's click on the watched one's own square
  sends nothing.

## What could not be established

- **Several ability targets.** An ability whose `maxTargets` is above one is
  aimed at one target by a button today and by a click after this. Choosing
  several, and every area form, is left to its own work by the owner's ruling
  of 2026-12-26.
- **Two tokens on one square.** Whether that may happen at all is the
  ruleset's to say (the owner, 2026-12-26). Until it does, a click on such a
  square sends nothing and the buttons remain the way to aim there; the two
  buttons can then be told apart by neither mark.
- **A button for a token the board does not draw.** `targetableTokens`
  filters by scene and distance and never by `Scene.Visible`, so the panel
  can offer a button for a token the window remembers on a square it does
  not see now. Whether that button should exist is not this ticket's.
- **The pointer in the test environment.** The client's tests run on
  happy-dom; no test dispatches a pointer-over event yet, and item 6 is the first to need one.
- **A use with no outcomes.** `abilityLine` has a second shape, for a use
  that resolved no outcome; item 8 covers both, but no session has shown the
  second in a player's window.
