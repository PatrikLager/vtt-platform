# Report: an ability stops to ask, and the table waits for the reply

The ticket is
`docs/superpowers/specs/2026-12-31-an-ability-stops-to-ask-and-the-table-waits-design.md`
and its plan
`docs/superpowers/plans/2026-12-31-an-ability-stops-to-ask-and-the-table-waits.md`.
The work is eight commits on `20fd163`: `bfe63b7` (the log and both folds),
`10235cf` (the engine), `7e2a1fe` (the commands), `2bce2f1` (the browser),
`3c07ed8` (a shipped ability, the guides and a scenario), `0aec704` (a coverage
floor for the new client file), `e1bd4be` (two tests the mutation step asked
for) and `90fcd2c` (four requirement rows and what cites them). Every name
below is found in the tree of `90fcd2c`. `task check` passed on it, its
mutation step leaving no mutant alive on the lines the branch changed.

## Done looks like

The ticket's items, in its numbering.

1. `[x]` `TestAnInputOfEachKindLoads` and
   `TestAnInputTheFormDoesNotHoldIsRefused` in
   `internal/rules/input_internal_test.go`, and QA's
   `internal/rules/qa_input_form_test.go`.
2. `[x]` `TestConformanceOverRulesetsGlob` in `internal/rules/conformance`
   passes over goldens of which none that stood before was changed;
   `git diff --stat 20fd163 90fcd2c -- 'rulesets/*/goldens'` lists only the three
   files of the new ability.
3. `[~]` The ticket names `TestAUseThatAsksStopsAtTheQuestion` in
   `internal/gateway`. It was not written under that name. What it was to show
   is held by `TestAUseStopsAtItsQuestionWithItsDiceAndNoChange` in
   `internal/rules/input_run_internal_test.go` and, through the gateway, by the
   first part of `TestAReplyCarriesTheUseToItsEnd`.
4. `[x]` `TestAReplyCarriesTheUseToItsEnd` and
   `TestDiceRolledBeforeAQuestionStand` in
   `internal/gateway/reply_internal_test.go`.
5. `[x]` `TestLaterStepsReadWhatWasGiven` in `internal/rules`.
6. `[x]` `TestAReplyOutsideTheQuestionIsRefused` and
   `TestAStepAfterTheReplyLeavesTheQuestionOpen` in `internal/gateway`, and
   `TestAReplyOutsideTheQuestionIsRefusedInPlainWords` in `internal/rules`.
7. `[x]` `TestAnOptionWhoseConditionIsFalseIsNotOffered` and
   `TestAnInputWithNothingToOfferAsksNothing` in `internal/rules`.
8. `[x]` `TestTheTableWaitsForTheReply` and
   `TestNoChangeSlipsInBesideAnOpenQuestion` in `internal/gateway`, and QA's
   `TestQAREEveryCommandIsHeldOrCarriedOutWhileAQuestionIsOpen`.
9. `[x]` `TestTheQuestionFollowsTheCharacter` in `internal/gateway`.
10. `[x]` `TestTheDMBreaksOffAWaitingUse` in `internal/gateway`.
11. `[x]` `TestAnOpenQuestionSurvivesARestart` in `cmd/vtt`, and QA's
    `TestQAREAUseOutlivesARestartBetweenEachTwoQuestions` in `internal/gateway`.
12. `[x]` `TestAQuestionIsSentBySight` and `TestALateQuestionIsCutAsAnyOther`
    in `internal/perceive`, and QA's `qa_question_sent_test.go` there.
13. `[x]` `client/test/question.test.ts`, the tests of `client/test/app.test.ts`
    that cite VTT-1459, VTT-1460, VTT-1472 and VTT-1474, `feed.test.ts` for the
    Story, QA's `client/test/qa-question-form.test.ts`, and
    `client/e2e/questions.spec.ts` in a browser.
14. `[x]` `TestToolsMatchGolden` in `tools/toolgen`,
    `TestTheQuestionToolsReachTheWireCarryingTheirArguments` in
    `internal/mcp/question_tools_test.go`.
15. `[x]` `TestASmokePassTakesEveryOption` in `internal/rules/conformance`.
16. `[~]` `rulesets/tavern-brawl/abilities/tackle.json` with the goldens
    `tackle-soak` and `tackle-rattle`, and
    `TestShippedGuidesSayHowAnInputIsWritten`. The test ruleset the item ends
    with was not added to `internal/rules/testdata/proving-grounds`: the tests
    write their own rulesets, and the guide check loads all six kinds, asked of
    all three parties, from both guides.
17. `[x]` `task check` exited 0 on `90fcd2c`. Two whole runs before it did not: the
    first wanted a coverage floor for `client/src/view/question.ts`, the second
    found two mutants alive, an id's bound in `openQuestion` and the budget
    held against a reply of nothing in `judgeOptions`. Each has its test.

## What the rules became

- An `input` step is one of six kinds: VTT-1440. Two that came of it: a name
  read as another kind than it holds does not load, VTT-1471; what was given is
  read under the name bound, VTT-1465.
- A use that reaches an input appends its dice and the question alone: VTT-1441.
- Effects in one batch with the last reply: VTT-1442.
- A die rolled before a question stands: VTT-1443.
- A reply the question does not allow appends nothing: VTT-1444. "Leaves it
  open" was refused as a rule of its own: what appends nothing changes nothing.
- An input with nothing to offer asks nothing: VTT-1446; an option by its
  condition: VTT-1445.
- No command changes the board while a question is open: VTT-1447. Its words,
  VTT-1479, and what goes on, VTT-1480.
- Who replies: VTT-1448 and VTT-1449; one sentence to everyone else, VTT-1481.
- Breaking off: VTT-1450 and VTT-1451. "The dice stay in the log" was refused:
  the log only grows, and no edit could break it.
- Another ruleset: VTT-1452.
- Who is sent it: VTT-1453, VTT-1454 and VTT-1464. "Cut as the use's own entry"
  was refused, since the use's rows hold that cut.
- Told when it closes, and told late: VTT-1455 and VTT-1456.
- VTT-1415, which listed the steps, is withdrawn for VTT-1439, and VTT-984,
  which listed what the Story shows, for VTT-1458. A board click that replies
  made VTT-1223 false as worded, succeeded by VTT-1472, and the marks on whom a
  question offers VTT-1226, by VTT-1473.
- Four more were found false by the review of the specifications, after the
  code was done: VTT-1329, VTT-1357 and VTT-1368, which knew no lap over a
  chosen actor, and VTT-1314, which knew no question before a reply. VTT-1485
  to VTT-1488 succeed them.
- "Typed text is read by no step" has no row of its own: VTT-1471 refuses a
  read of it.

The rest came of the plan's decisions and the reviews: the smoke pass, VTT-1457;
the folds, VTT-1461 to VTT-1463; a lap over a chosen target and who may be
chosen, VTT-1466 to VTT-1470; the window, VTT-1459, VTT-1460 and VTT-1474 to
VTT-1478; the names a recorded reply holds, VTT-1482; the agent's tools,
VTT-1483 and VTT-1484. VTT-158, VTT-319, VTT-379, VTT-975 and VTT-982 were read
against the change and stand.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| `Given` of seven fields | An eighth, `chosen_names` | The Story says what was chosen in names, and a log that was not sent the options cannot look a label up. |
| `ordinal` counts the questions asked | It counts every input reached, silent ones too | A rerun must know which inputs asked nothing. Counting the asked alone, it could not tell a silent input from one whose reply is missing. |
| A question's offered targets go to every log that sees them | To the log of the character asked alone, VTT-1464 | Who is offered tells how two teams stand, which SPEC-031 withholds. |
| A player's character is offered targets by own team | One of another team than the caster's is offered everyone it perceives, VTT-1469 | A name left out told that player who stands with the one using the ability. |
| The question carries no word of aim | `Question.aims_at_enemy` | VTT-1310 asks a player first only when an enemy could be meant, and a window cannot read that from the actors offered. |
| An armed ability and an open question share the board | The ability is disarmed | Its marks showed a use the server would refuse. |
| A golden states `replies` | Also `team`, `stances` and `chosen_target_ids` | A target input under a ruleset that sorts aim by team offers nobody without them. |
| `none` on a number whose range can be empty | Required whenever a bound reads a value | Whether such a range is ever empty cannot be told when the ruleset loads. |
| The shipped ruleset's version moves | `tavern-brawl` stays at its version | An ability added changes no use already in a log, as when `barge` was added. |
| `internal/eventgen` moves | Unchanged | It makes no entry of a use's. |
| The scenario names the open use by a written id | The runner's `{{use}}` | The server mints the id as the use is made. |
| Five tasks' tests under the ticket's names | One under another name, item 3 | The batch a use answers is made in `internal/rules`, and is tested there. |

## Deliberate breaks

Each was applied by a script that asserts the old text stands once, writes the
break, runs the test and writes the inverse edit. The commits of Tasks 1 to 5
name what was broken; every one went red in the end. Two checks were found too
weak by their own break and were mended before they were committed:

- "a lost connection frees nothing", in `client/src/view/question.ts`, stayed
  green; "a reply whose connection failed may be sent again" was written for
  it.
- `get_state`'s description with `"Waiting"` struck stayed green, since the
  word stands in it twice; the test now looks for the sentence.

## QA adjudications

One independent QA for each task, given the ticket, the plan's decisions on
words and shapes and the exported surface, and not the code.

- Task 1, the log: no behaviour defect. A batch of a reply, a second question
  and a move is refused, and that is right: the move stands beside the second
  question. One of its tests was dropped, since the brief had misstated the
  rule.
- Task 2, the engine: spec ambiguity — when `none` is required on a number. The
  plan's D3 was amended.
- Task 3, the commands: no behaviour defect. F1, a test that imported
  `internal/engine` where the architecture check forbids it: fixed. G1, a reply
  racing the revocation of its character may land after it: accepted, as
  `use_ability` does today. G3, a question reads the sheet with the use's cost
  taken: right, and written down. G5, VTT-1470 did not say that what the DM
  replies for a character is judged by the relation: amended. G2 and G4, words
  that are the platform's own: they stand. VTT-1479 to VTT-1482 were allocated
  for rules its tests held and no row did.
- Task 4, the browser: behaviour defect F1 — the acceptance of one reply,
  arriving after the next question, wiped what was written for that question.
  Fixed: a draft and a sent reply are kept by use and ordinal. F2, the same use
  id and ordinal asked twice, cannot occur, since the server mints the id: its
  test was dropped. O1, an armed ability beside an open question: disarmed.
- Task 5, the guides, by a cold read: an agent with the guides alone wrote
  abilities of all six kinds, and each loaded at the first attempt. One false
  sentence, in both guides: that an input with nothing to offer goes on with
  its `none`, which two kinds do not have. Its six gaps are each now a sentence. Two
  messages it found unclear are left: a wrong ordinal is answered as no question
  at all, which VTT-1481 wants, and a dice count of zero, which is SPEC-024's.

## What the reading reviews found

One reviewer for each task, each reading the final text again before its
commit.

- Task 3: no Must. `get_state` did not say how the question it sends the agent
  to is written; four rows cited tests that do not hold them; two comments
  cited the wrong row.
- Task 4: no Must. A button named and linked an actor's token on another scene
  than the one drawn; VTT-1472's new clause had no evidence; the reason given
  for withdrawing VTT-1226 was VTT-1223's; a comment called offered tokens the
  armed pair's.
- Task 5: no Must. Neither guide said who is offered by team, nor that a DM's
  reply for a player's character may be refused an actor the question offers;
  the entry of `dazed-by-ale` did not name `tackle`; "neither a category" was
  false of a category that is a chart's key.

## What could not be established

- Whether a player who watches through one of their two characters will notice
  a question asked of the other. It is in the other's log, and by the owner's
  ruling nothing tells them.
- Whether two servings of a ruleset with one version and different files are
  always told apart. A recorded die or reply that does not fit is refused; a
  changed bound or label that still fits is not seen.
- How a table takes to waiting. No game has been played with a question in it.

## Deliberately left out

By the ticket's "What this is NOT for": an order, a question to a side or to
anyone, a menu made from a set, `all`, `any` and `not`, a die the player rolls,
reactions, a question only the one asked can see, and any notice that a reply
is awaited. Rerolls and `opposed` come next on this waiting and have a ticket
each.

The client's stored mutation report measured `77ca400` and is out of date;
`task check` judged nothing of it and said so.
