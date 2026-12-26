# A click on a token aims the armed ability, and the board shows what it can reach — report

Ticket: `docs/superpowers/specs/2026-12-26-a-click-on-a-token-aims-the-armed-ability-design.md`.
Plan: `docs/superpowers/plans/2026-12-26-a-click-on-a-token-aims-the-armed-ability.md`.
Branch `aim-an-ability` from main `f2c505d`. Commits: `73346c9` (Task 0: the
ticket, the plan, the register), `a30b363` (Task 1: a use the window cannot
name), `a5cf31d` (Task 2: the click, and the question), `1085098` (Task 3:
the marks and the pointer), `f4d5951` (Task 4: the panel's sentences, and
the rebuilt `cmd/vtt/webdist`) and `25f57ac` (the prose of two mutation
adjudications).

The last code commit is `f4d5951`. `25f57ac` changes
`tools/ts-mutation-equivalents.txt` alone, so the product code the gate ran
on at `25f57ac` is the code `f4d5951` left. Every code reference below is to
`f4d5951`.

The work answers the second alpha test of 2026-12-26, in which the owner
played two characters against an agent running the table: two creatures his
window could not name were one word in the target list, a click on the token
he meant did nothing, he had to ask how an ability is used, and a hostile
creature's ability was written by its id.

## Done looks like

The ticket's items, in its numbering.

1. **A click aims.** `[x]`
   `client/test/aim-by-click.test.ts#an armed click on a seen square holding
   one reachable token sends what that token's button sends, and disarms`,
   for a player, a DM and an agent; and, as a player, `#an armed click aims
   through the armed reference`. Through the booted window:
   `client/test/app.test.ts#a player's armed click on a party member's
   token, and a press of their button, ask, then send the use and disarm`
   and its neighbours. VTT-1221.
2. **A click on an ally aims too.** `[x]`
   `client/test/qa-switch.test.ts`, whose test of an armed click on a party
   member in range now expects the question, one `use_ability` and no
   `set_viewpoint`; and `client/test/aim-by-click.test.ts#an armed click on
   the acting actor's own square aims at the acting actor`. VTT-1221.
3. **A player is asked before aiming at another party member.** `[x]`
   `client/test/aim-by-click.test.ts#a player is asked before a use at
   another party member, by the button and by the click alike`, `#the
   question is answered before anything is sent`, and `#no question is asked
   for the acting actor, for an actor that is no party member, or in a DM's
   or an agent's window`. The question is `Use <ability> on <name>?`: the
   ability by its display name, or its id when that is empty, without its
   item; the target as the player's window names that token. VTT-1224,
   VTT-1225.
4. **A click elsewhere still sends nothing.** `[x]`
   `client/test/aim-by-click.test.ts#an armed click on a square with no
   reachable token, or with two, sends nothing and leaves the pair armed`
   `#an armed click on a square the window does not see sends nothing and
   leaves the pair armed`, and `#a player's armed click on the seen square
   of a watchable party member out of reach switches nothing`. The door tool:
   `client/test/qa-aim-by-click.test.ts`, the tests under VTT-888. VTT-1222.
5. **The board marks what can be reached.** `[x]`
   `client/test/app.test.ts#the board marks as reachable exactly the tokens
   it draws that the panel draws a target button for`, `#with the door
   tool armed in a DM's window no token carries the reach mark, and the
   target buttons remain`, and `#a pair the sheet no longer offers marks no
   token`. The class is `aimable`. VTT-1226.
6. **A button and its token point at each other.** `[x]`
   `client/test/app.test.ts#the pointer over a target button marks that
   button and its one token, and leaving clears both`, `#the pointer over a
   reachable token marks that token and its one button, and leaving clears
   both`, and `#the aim mark survives a repaint under a resting pointer, on
   a button and on a token`. The class is `aim`. VTT-1227.
7. **The panel says the next step.** `[~]`
   Both sentences are drawn only when the acting actor has a token on the
   board, a condition the ticket's item does not name: without a token
   there is no board click to invite and no target button for a sentence to
   stand beside. Nothing armed:
   `client/test/spectator-view.test.ts#with nothing armed and an ability
   button drawn, the hint names the two steps` (VTT-1228). A pair armed:
   `client/test/spectator-view.test.ts#with a pair armed that has a reach,
   the panel says to click a marked token or a button` (VTT-1234).
8. **A use the window cannot name carries no id.** `[x]`
   `client/test/spectator-view.test.ts#a use of an ability no list holds
   reads an ability, with outcomes and without, and holds its id nowhere`
   and `#the Story and the Events panel write an ability for a use no list
   holds, and the name of one a list holds, for a player and a DM`
   (VTT-1230). The toast reads as before:
   `client/test/qa-unknown-ability-line.test.ts#the toast names an unheld
   ability by its id` (VTT-1231). `Namer.ability` and
   `client/src/view/dm.ts` are unchanged, so the console's Catalogue group
   names an ability as it did.
9. **`task check` is green, and `task e2e` passes.** `[x]` `task check`,
   whole, exited 0 on `25f57ac`, and `task e2e` exited 0 on the same commit
   ("The gate").

## What the rules became

| The ticket's rule | Became |
|---|---|
| An armed click on a seen square with exactly one reachable token sends what its button sends, and disarms | VTT-1221 |
| A player's use at another party member is sent only after a yes | VTT-1224; its other half, that no other use is asked about, VTT-1225 |
| An armed click on any other square sends nothing and stays armed | VTT-1222 |
| The board marks a token it draws exactly when the panel has a button for it and the door tool is not armed | VTT-1226 |
| Pointing at a button marks its token, and the reverse | VTT-1227 |
| The hint names the two steps, and names the click and the buttons while a pair is armed | VTT-1228 and VTT-1234 |
| The Story writes a use without the id when no list holds the ability | VTT-1230 |

Five rows were withdrawn, each with a successor, in the commit that made it
false: VTT-734 for VTT-1231 and VTT-477 for VTT-1232 (Task 1), VTT-940 for
VTT-1223 and VTT-1123 for VTT-1233 (Task 2), and VTT-1229, one of this
ticket's own rows, for VTT-1234 (Task 4). The plan's section "The sort"
lists what was refused an id and why.

## The owner's answers

All of 2026-12-26.

- A click fires at once; there is no second step to confirm.
- A use the window cannot name is written with no name and no id.
- Several targets, and every area form, are left to later work, together.
- Whom an ability may be aimed at is the ruleset's to say. Until it can, a
  player is asked before any ability is aimed at another party member.
- Narration reaches everyone at the table, as at a real one; nothing is
  built to send it by sight.
- Whether two tokens may share a square is the ruleset's to say.

## Rule 9

The ticket's section "How MapTool does this" is the written answer. Taken:
a border on the token as the mark, a mark that belongs to one window and
never reaches the server, and that what is seen can be aimed at. Not taken:
the selection as the target, and numbering same-named tokens.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| Task 0 allocates the rows once | VTT-1233 was added before Task 0's commit, and VTT-1234 in Task 4 | The reading review of the ticket found VTT-1123 made false without being named. Task 4's review found VTT-1229 false with a pair armed and no token on the board |
| D3: with the door tool armed the board draws no mark | It draws no reach mark; a pointed target button still marks its drawn token | VTT-1227, already committed, says a pointed button marks its token and names no door condition. Blind QA and the reviewer both found the code narrower than the row, and the code was made to match the row |
| D2: `moveCommandFor` keeps answering nothing while a pair is armed, and `playerClickFor` asks the aim | `playerClickFor` answers nothing whenever a pair is armed, and `onCell` in `client/src/app.ts` asks `aimedAt` first | The question needs the window's `confirm` and a repaint, which the pure click functions do not have; `sendAimed` takes both, and the button and the click both call it |
| The plan's Task 4 changes `view/player.ts` | It also changed `client/test/spectator-view.test.ts#with a token present the panel invites a board click instead` to hand in no ability, as the ticket's "What it touches" lists | That test asserted the old sentence with an ability offered, which is the state whose sentence changed |

## Phase 4a adjudications

One line per finding. Each task had one blind QA agent, given the rows, the
ticket's items and the exported signatures.

- Task 1: no failure. Its tests are `client/test/qa-unknown-ability-line.test.ts`.
- Task 2: no failure. Its tests are `client/test/qa-aim-by-click.test.ts`. It could not drive the booted window; the reviewer read `onCell` for that reason.
- Task 3: one failure, `VTT-1227: over a target button, its token carries the aim mark`, with the door tool armed. Adjudicated a behaviour defect: `markAim` in `client/src/view/player.ts` now looks a pointed button's token up among the drawn tokens. Its tests are `client/test/qa-aim-marks.test.ts`.
- Task 4: no failure. Its tests are `client/test/qa-panel-next-step.test.ts`.

## The reading reviews

- **The ticket.** Verified by an agent that did not write it; it went back
  once. It overturned the owner's ruling OD-5 of 2026-11-14 for the Story's
  line without saying so, made VTT-940 false unnamed, and said the board
  marks what has a button while a button can exist for a token the board
  does not draw.
- **The ticket, the plan and the rows.** Two musts: VTT-1123 and SPEC-022's
  principle 14 made false without being named. Four rows reworded before
  their first commit.
- **Task 1.** No must, no should.
- **Task 2.** No must. One should: two mutation adjudications listed fewer
  readers than the code now has; none was false. `25f57ac` completes them.
- **Task 3.** No must. One should, the same defect blind QA found.
- **Task 4.** No must. One should: VTT-1229 too wide, withdrawn for
  VTT-1234.

## What was tried and abandoned

- **The ally click as a plain aim.** The ticket first let a click on a party
  member aim like any other. The owner pointed out that which abilities may
  reach an ally is a rule of the game, and that a use that could hurt one
  should be asked about. Three ways were weighed: ask always, wait for the
  ruleset's groups, or add a field to the ruleset now. The first was taken;
  the third would have reached past the client into the ruleset format ahead
  of ADR-012's build order.
- **Narrowing VTT-1227 instead of changing `markAim`.** The reviewer's own
  proposal. Not taken, because the row was committed and the wider behaviour
  is the more useful one: a button says which token it is in every state.

## Deliberate breaks

Each commit's message names breaks that were made and the test file that
went red under each: all of them for Tasks 1 and 4, and for Tasks 2 and 3
the ones their messages list, which are fewer than the implementers
reported making. One test of Task 3, `the pointer over a token out of
reach, over the board, or over any token with nothing armed marks nothing`,
went red under none of the implementer's breaks; the reviewer found an edit
that turns it red, in `watchAim`, and that its other two assertions are
each guarded twice. The report's own reviewer found a second, in `markAim`:
its clearing loop moved below its return for nothing pointed at.

## The gate

The controller's account of its own runs, at the commit named.

- **`task check`, whole and detached, on `25f57ac`: exit 0,** on its first
  run. The Go mutation gate ended with no unadjudicated survivor. It
  counted as killed the mutants that timed out, which it lists and does
  not measure.
- **The client's mutation was not measured.** `check:ts-mutation` printed
  that the stored report is out of date: it measured `06e5eca`, and this
  ticket and the one before it were added since. The step judges nothing
  in that state and passes (SPEC-023).
- **`task e2e` on `25f57ac`: exit 0.** Every test ran and passed but
  `a network drop while the table plays on ends in a Reconnect` in
  `client/e2e/handover.spec.ts`, which that file skips by `test.skip` and
  which this arc did not touch.

## What could not be established

- **The look in a browser.** No test asserts how the marks look.
  `task e2e` arms an ability in a real browser, in
  `client/e2e/table.spec.ts#a player's ability reaches the creature they aim
  it at`, but asserts nothing about the marks and takes no screenshot while
  a pair is armed. The outlines, and whether a browser sends a `mouseover`
  after a repaint under a resting pointer, are unseen.
- **Stacked listeners.** `watchAim` is called once per window by the
  structure of `startSession`; no test counts the listeners on the root.
- **The booted window for every case of the armed click.** For VTT-1221
  and VTT-1222, the cases of a square the window does not see, two tokens
  on one square and a token on another scene are held by tests of the
  exported functions, not through `boot`. No test boots an agent's window
  with a pair armed, for the click or for the marks.
- **Three of the ticket's own five**, unchanged: several targets, two
  tokens on one square, and a use with no outcomes in a player's window.
  The pointer in the test environment was settled by the tests of VTT-1227;
  the button for a token the board does not draw is under "What was
  deliberately left out".

## What was deliberately left out

- **Whom an ability may be aimed at.** The ruleset's, with ADR-012's groups.
  Until then a player is asked about every ability aimed at another party
  member, a heal included.
- **Several targets and areas.** The owner's ruling; later work.
- **Rounds, a movement limit, and whether a square may be shared.** The
  ruleset's. ADR-012's step 3 names the clock; the other two are placed
  with it by `~/dev/vtt-alpha/findings.md`, C-9 and C-2 of the second alpha
  test, which is outside this repository.
- **A button for a token the board does not draw.** Named in the ticket;
  nothing changed it.
- **The client's full mutation run.** Only on the owner's word (SPEC-023).
  The stored report measured `06e5eca`.

## Code comments this report makes unnecessary

No comment of history or argument was written. The comments added under
`client/src` are requirement ids, one-line doc sentences and warnings to
the next editor.
