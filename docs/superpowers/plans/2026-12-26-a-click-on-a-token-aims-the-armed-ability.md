# Plan: a click on a token aims the armed ability, and the board shows what it can reach

- **Ticket:**
  `docs/superpowers/specs/2026-12-26-a-click-on-a-token-aims-the-armed-ability-design.md`.
- **Base:** `f2c505d`. **Branch:** `aim-an-ability`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** went back once, then corrected. An agent that did not write
  the ticket checked it with the dev-cycle `verify-ticket` skill and wrote no
  plan. Its findings and what became of each are under "The verdict". A
  reading review of the ticket, this plan and the rows then found that
  VTT-1123 and SPEC-022's principle 14 were made false without being named,
  and that four rows were worded wider or narrower than what they hold; each
  is corrected in place, and VTT-1233 was allocated as VTT-1123's successor.
- **Not run:** `task check`, `task e2e`, `task build:client`,
  `requirement-id`.

## The verdict

| Finding | What became of it |
|---|---|
| The Story's line overturns VTT-734 and the ruling OD-5 without saying so | The ticket now names the ruling, the owner's ruling that overturns it, and what is left standing (the toast, the console) |
| VTT-940 becomes false and is not named; VTT-1162 stays true | Named under the ticket's rules; the sentence about VTT-1162 corrected |
| A token on an unseen square has a button, so "marks what has a button" and "an unseen click sends nothing" disagree | The mark is on tokens the board DRAWS; the button for an undrawn token is listed as not this ticket's |
| `Namer.ability` is read by the DM console | `Namer.ability` keeps its answer; `abilityLine` learns "no list holds it" another way |
| Tests with an id in an expected Story line, VTT-940's tests and the mutation adjudications were not listed | Listed |
| The item on a click elsewhere holds today | Marked as a guard, with the one new case named |
| No test dispatches a pointer-over event | Listed as not established; D3 below is built so that the test needs only a bubbling event |

Checked and standing: every path and symbol resolves; the four problem
statements are true of the tree (two by a throwaway test, one by the gateway's
own tests, one by reading); SPEC-022 is the one specification that moves; the
MapTool claims spot-checked in its source.

## Constraints that bind every task

- The client alone changes. No contract, gateway, engine or ruleset file.
- Rule 10: a comment is a warning or a pointer. Rule 8: citations name
  symbols, tests and ids.
- A test added under `client/test/` reads only hashed paths
  (`ts_mutation_inputs_test`), and `check-new-prose` runs before each commit.
- The drift gate cannot pass before the commit that holds the rebuilt
  `cmd/vtt/webdist`, so the rebuild rides the last code task.
- Stryker's full run only on the owner's word.

## Decisions

- **D1. One answer to "what does the armed pair reach".** A function in
  `client/src/player.ts` answers the armed offer and its tokens for a window;
  the panel's buttons, the board's marks and the click all read it. Forced by
  the rule that the board marks exactly what has a button: two computations
  would be two places for that to stop being true.
- **D2. The click is read before the switch and before the move.** A new
  function answers the use for a cell, or nothing; `playerClickFor` asks it
  after the `Scene.Visible` check and before the viewpoint switch, for a
  token on the scene the board draws, and the
  DM's and agent's path asks it after the door tool. `moveCommandFor` keeps
  answering nothing while a pair is armed. The caller in `app.ts` disarms
  when a use was sent, as the button does (VTT-1233). Alternative weighed:
  a click handler on the token element. Rejected: the board already resolves
  a click to a cell through the camera, and a second path would have to
  repeat the sight check.
- **D3. Two classes, and the pointer kept in the window's state.**
  `aimable` on a drawn token the pair reaches; `aim` on the token and the
  button the pointer is over. One listener on the window's root reads
  bubbling `mouseover` and `mouseout`, writes the token id into the UI state
  and sets the class on the two elements without a repaint; `paint` applies
  the same state when it rebuilds, so a repaint under a resting pointer does
  not drop the mark. A token element carries `data-token-id` already; a
  target button carries
  `data-target-token`, a different attribute, so that a selector written for
  the one does not find the other. With the door tool armed the function of
  D1 still answers the tokens, so the buttons stay (VTT-1125), but the board
  draws no reach mark and the sentence of D5 is not drawn (a pointed button
  still marks its drawn token, as VTT-1227 says; corrected in Task 3), since the click then
  works a door (VTT-888). Alternative weighed: a repaint per pointer move.
  Rejected:
  it rebuilds the element under the pointer.
- **D4. The namer says whether it knows an ability.** `Namer` gains one
  method answering whether any list it was handed holds an id;
  `abilityLine` writes "an ability" when it does not. `Namer.ability` is
  unchanged. Alternative weighed: compare `names.ability(id)` with the id.
  Rejected: a held ability with an empty name also answers its id.
- **D5. The words.** Nothing armed, an ability button drawn: "Click the board to
  move. Choose an ability, then its target." Nothing armed, none offered:
  as today. Armed with a reach: "Click a marked token, or a button below."
  Unknown use: "<actor> used an ability on <target>: <result>, rolled
  <total>".
- **D6. Colour.** One border colour for `aimable`, a stronger one for `aim`,
  drawn as an outline so the token's box does not move. MapTool's split by
  ownership is not taken: here the mark means "within reach", which is the
  same for an ally and a stranger.

- **D7. The question is `window.confirm`, asked in one place.** The click
  and the button send through one function that asks when the window's role
  is `player` and the target is a party member other than the acting actor.
  `window.confirm` is what the console's removals use, handed in as a
  parameter so a test answers it. Forced by the owner's ruling of
  2026-12-26. Alternative weighed: ask only for an ability that harms.
  Not available: no window holds what an ability does.

## The sort

Run after sign-off, over the ticket's rules and items.

| Id | Rule, in short | The observation that goes red |
|---|---|---|
| VTT-1221 | An armed click on a seen square with one reachable token does what its button does | The click sends no use, or sends a move or a viewpoint |
| VTT-1222 | An armed click on a square with none or several sends nothing, stays armed | A command is sent, or the pair is disarmed |
| VTT-1223 | Successor of VTT-940: the switch by click, with no pair armed | An unarmed click on an ally's square sends no `set_viewpoint` |
| VTT-1224 | A player is asked before a use at another party member | The use is sent before the answer, or after a no |
| VTT-1225 | No question for oneself, a stranger, or in a DM's or agent's window | A question is asked there |
| VTT-1226 | The reach mark is on exactly the drawn tokens that have a button | A marked token without a button, or the reverse |
| VTT-1227 | The pointer over a button marks its token, and the reverse | The wrong element, or a second one, is marked |
| VTT-1228 | The hint with nothing armed names the two steps | The text is absent with an ability offered |
| VTT-1229 | The sentence beside the target buttons | The text is absent with a pair armed |
| VTT-1234 | Successor of VTT-1229, withdrawn in Task 4: the same, with a token of the acting actor on the board | The text is absent with a pair armed and a token |
| VTT-1230 | An unknown ability's use reads "an ability", with no id | The id appears in the line |
| VTT-1231 | Successor of VTT-734: the message by name else id; the Story for a held ability | The toast loses the id, or a held ability its name |
| VTT-1232 | Successor of VTT-477: targets, results and totals, never the compared total | The compared total appears |
| VTT-1233 | Successor of VTT-1123: a target button's press, once any question is answered yes | The press sends a different use, or stays armed |

Refused, with the reason:

- One function answers what the pair reaches (D1): how. VTT-1226 holds what
  it is for.
- The click is read before the switch (D2): how. VTT-1221 holds the outcome.
- The pointer's state survives a repaint (D3): a consequence of VTT-1227,
  tested under it, not a second rule.
- The marks' colours (D6): nothing to observe but a style value.
- "No rule is put on the server": an absence of work, not a rule.
- The door tool wins an armed click: already VTT-888 and VTT-938; the new
  rows say "the door tool not armed" and add nothing to them.
- The hint with no ability offered stays as it is: existing behaviour this
  work does not change.
- What MapTool does, and what is borrowed: a reason.
- `task check` is green: the gate, not a rule of the system.
- A button for a token the board does not draw: not this ticket's.

## Tasks

Each task: failing tests first, the code, one deliberate break per new
check, blind QA, one reviewer, the review record, the commit.

### Task 0: sign-off, the sort, the ids

The owner signed the ticket and this plan on 2026-12-26. The sort is above;
its rows are in `docs/requirements.md`, open. Committed with the ticket and
the plan. A row is withdrawn in the task that makes it false, in the same
commit that re-points its tests: VTT-734 and VTT-477 in Task 1, VTT-940
and VTT-1123 in Task 2.

### Task 1: a use the window cannot name carries no id (item 8; D4, D5)

`naming.ts`, `spectator.ts`, and the tests whose expected line changes.
Breaks: make the new method answer true always; make `abilityLine` ignore
it.

### Task 2: a click aims, and a player is asked about a party member (items 1 to 4; D1, D2, D7)

`player.ts`, `view/player.ts`, `app.ts`. The panel's buttons move onto D1's
function in the same task, so the two cannot drift. Breaks: ask after the
switch instead of before; aim at a square holding two; do not disarm; skip
the sight check; ask in a DM's window; send on a no; ask about the acting
actor.

### Task 3: the board marks, and the pointer links (items 5, 6; D3, D6)

`view/spectator.ts`, `view/player.ts`, `app.ts`, `style.css`. Breaks: mark
every drawn token; mark with nothing armed; link the wrong button; drop the
state on repaint.

### Task 4: the panel says the next step (item 7; D5)

`view/player.ts`. Then `task build:client`, so the commit holds the rebuilt
`cmd/vtt/webdist`. Breaks: each of the three hint states shown in another's
place.

### Task 5: the gate (item 9)

`task check` whole, started detached under `/bin/sh`, and `task e2e`. The
mutation adjudications resting on `moveCommandFor` and `onCell` are re-read
here and re-pointed last.

### Task 6: the report, then SPEC-022

One report under `docs/reports/`, against the ticket's own items. Then
SPEC-022's sections on the targets, the board click and the naming of an
ability, and its principle 14, each with its own reading review and commit.

## For Phase 4a

The QA agent gets the ticket's "Done looks like" and "Rules", SPEC-022's
sections on the panel's targets and the Story's naming, the exported surface
of `client/src/player.ts` and `client/src/view/*.ts` as signatures, and the
names of `go-arch-lint` and `semgrep` as gates its tests must pass. It gets
no diff, no source and no existing test.

## For Phase 4b

The reviewer verifies by command: that the buttons and the marks come from
one function (a search for a second caller of the distance filter); that no
Story line can hold an unknown ability's id (a search for `names.ability` in
`spectator.ts`); and each sentence of the hint against the state that draws
it.
