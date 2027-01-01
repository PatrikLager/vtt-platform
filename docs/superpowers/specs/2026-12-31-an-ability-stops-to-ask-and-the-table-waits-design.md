# An ability stops to ask, and the table waits for the reply

## The problem

An ability is decided in one call. `handleUseAbility` in
`internal/gateway/ruleset.go` calls `rules.Resolve`, which runs every step
and answers one batch, and the batch is appended. Nothing in it can stop and
ask a participant anything, so a ruleset cannot write "on a hit, the attacker
knocks the target down or takes its drink", "the target chooses", "put up to
three points into it", "then pick another enemy beside you", or "the DM says
whether there is anything to hide behind". `input` stands in
`laterStepWords` in `internal/rules/procedure.go`: a step holding it is
refused as one this loader does not run.

ADR-012 §8 states the inputs a ruleset may ask for, §16 who gives them and
§19 how a resolution that waits lives in the log. None of the three is built.
Two later pieces need the same waiting: a die the player rolls again and
`opposed`, where the defender's player rolls (the owner, 2026-12-29).

**How MapTool does it (rule 9).** `InputFunction` in
`~/dev/RPTool/maptool/src/main/java/net/rptools/maptool/client/functions/InputFunction.java`
opens a dialog on the machine that runs the macro, and the macro waits there.
Its field types are borrowed as a check on the list below: `LIST` and `RADIO`
are one choice, `CHECK` is several, `TEXT` is typed text and `LABEL` is text
shown. Three things are not borrowed. Its dialog asks only the person who ran
the macro. Nothing of the dialog is recorded, so a table cannot see what was
chosen or go on after a restart. And its fields fall back to a default, which
this platform does not give.

**The owner's rulings, 2026-12-31.**

1. An open question holds the table: the order is followed, and the table
   waits until the player is back.
2. The question belongs to the character. If the player does not come back,
   the character is given to another player, or the DM takes it over, and
   that person decides.
3. A question goes to the one using the ability, to the target or to the DM.
4. Six kinds are built. An order is not, and a ruling takes no default.
5. The table is people playing together, so nothing tells anyone that
   somebody has yet to reply. A log shows what its character perceives and
   nothing else.

## Done looks like

Every test named here is new and fails on today's tree, but for the guards
in items 2 and 14. A test's package is where it runs; the plan names files.

1. **A ruleset asks, in six kinds.** A step `input` loads in each kind: one
   option of a menu; several options of a menu within a budget, each option
   with its cost; a whole number in a range; a target; a ruling; and typed
   text. Every input states the question in words, whom it asks (the
   caster, the lap's target or the DM) and the name it binds, which for
   several options is one name for each. A ruling asks the DM and no other. An
   input that lacks one of these, holds a word outside the closed lists or
   offers no option does not load, and the error names the file and the field.
   `TestAnInputOfEachKindLoads` and `TestAnInputTheFormDoesNotHoldIsRefused`
   in `internal/rules`.
2. **An ability that asks nothing is untouched.** Its one command still
   appends the one batch it does today. The existing goldens of both shipped
   rulesets stay as they are, byte for byte.
3. **An ability that asks stops there.** `use_ability` on one appends an
   entry holding who uses which ability, on whom and with which item, every
   die rolled so far, and the question; and no change to any sheet or
   condition. The state the fold gives holds the open question.
   `TestAUseThatAsksStopsAtTheQuestion` in `internal/gateway`.
4. **The reply carries it on.** The reply is appended with who gave it, the
   steps after it run with what it bound, and a further question stops the
   use again. When no question is left, the entry a use appends today
   follows, with every die, comparison and outcome of the whole use, and
   every effect in one batch. No die rolled before a question is rolled
   again or shows another face.
   `TestAReplyCarriesTheUseToItsEnd` and
   `TestDiceRolledBeforeAQuestionStand` in `internal/gateway`.
5. **What was given is read by later steps.** An option is a label a
   `branch` reads, several options are each read as chosen or not, a number
   is read as a bound number is, and an effect falls on a chosen target.
   Typed text is shown and is read by no step.
   `TestLaterStepsReadWhatWasGiven` in `internal/rules`.
6. **A reply outside the question is refused.** An option not offered, one
   chosen twice, a sum of costs over the budget, a number outside the range,
   a target out of the input's reach or not of the teams it may be aimed
   at, and text over the byte bound are each refused in plain words. Nothing
   is appended and the question stays open. A player's target their
   character does not perceive is answered as one that does not exist.
   A step after an accepted reply may still refuse the use, as a count over
   its ceiling does. The reply is then refused in that step's words and the
   question stays open.
   `TestAReplyOutsideTheQuestionIsRefused` in `internal/gateway`.
7. **An option may have a condition.** One whose condition is false is not
   offered, and a reply naming it is refused. An input left with no option,
   or with no target in reach, asks nothing and the use goes on. A target
   the asked character does not perceive is not in reach, when that
   character is a player's (blueprint 20).
   `TestAnOptionWhoseConditionIsFalseIsNotOffered` and
   `TestAnInputWithNothingToOfferAsksNothing` in `internal/rules`.
8. **The table waits.** While a question is open, every command that changes
   what is on the board or on a sheet is refused, for the DM and the agent
   too, in one sentence that says an ability is not finished and names
   nobody. Narration, whispers, notes, viewpoints, the control of
   characters, admission, promotion, removing a participant and a session's
   start and end are carried out as before.
   `TestTheTableWaitsForTheReply` in `internal/gateway` reads
   `commandRoles`, so a command that nobody has placed on either side fails
   it. A command judged before the question opened and appended after it is
   refused as well: `TestNoChangeSlipsInBesideAnOpenQuestion`.
9. **Whoever plays the character replies.** A player replies for a character
   they control when the reply arrives, and for no other. After
   `grant_actor_control` and `revoke_actor_control` the new player's reply is
   taken and the old one's refused, with the question unchanged. The DM and
   the agent, who may use an ability as any character today, may reply for
   any. No player replies to a question asked of the DM, and no spectator to
   any. `TestTheQuestionFollowsTheCharacter` in `internal/gateway`.
10. **The DM may break it off.** A command of the DM's and the agent's ends
    the open use. The log says it was broken off, the dice rolled stay in it,
    and no effect is written, the ability's own cost included. The table then
    plays on. `TestTheDMBreaksOffAWaitingUse` in `internal/gateway`.
11. **It survives a restart.** A campaign closed with a question open and
    opened again holds the same question, and the reply gives the outcome it
    would have given. If the ruleset then served is not the one the use
    began under, the reply is refused and says so, and the DM may break the
    use off. `TestAnOpenQuestionSurvivesARestart` in `cmd/vtt`.
12. **Sight decides who is sent it.** A question reaches a log when the
    log's character perceives everyone the use then names, as the use's own
    entry does, and is cut as that one is. Any other log is sent no entry of
    it. A log that was sent the question is told when it closes, also when a
    target chosen later is one it does not perceive and the use's last entry
    is withheld. A log that opens or resumes while a question is open is told
    it by the same rule. A budget, a bound of a range or an option's
    condition read from a sheet that is no party member's is sent to the DM,
    to the agent and to the log of the character asked; a log that may not
    hold a condition's value is not sent which options were offered. Which
    targets were offered goes to the log of the character asked alone.
    `TestAQuestionIsSentBySight` in `internal/perceive`.
13. **A person can reply.** In the browser, the window of whoever may reply
    shows the question with its options, a number field, a text field or the
    targets marked on the board, and the DM's console shows every open
    question and a way to break the use off. A target of the character's own
    team is asked about first, as a use aimed at one is. The events panel
    says what was asked and what was given, in names.
    New tests under `client/test`.
14. **The agent can reply.** `cmd/vtt/tools.json` holds a tool to reply and
    one to break off, generated from the contract, and `use_ability` says
    that an ability may stop at a question. The generated file is still what
    `tools/toolgen` writes.
15. **A ruleset is proved with its questions.** A golden states the replies
    its use is given, and the smoke pass runs what follows every option of
    every input, so a fault behind an option no golden takes fails
    conformance. `TestASmokePassTakesEveryOption` in
    `internal/rules/conformance`.
16. **A shipped ability asks.** `rulesets/tavern-brawl` holds one ability
    that asks its user for one of two results after a hit, with a golden for
    each, and both shipped guides say how an input is written. A test ruleset
    holds all six kinds and all three parties.
17. `task check` exits 0.

## Rules this puts on the system

- An `input` step is one of six kinds and states its question, whom it asks
  and the name it binds, or its ruleset does not load.
- A use that reaches an input appends what it has rolled and the question,
  and no effect.
- A use's effects are appended in one batch when its last question has its
  reply.
- A die rolled before a question is not rolled again.
- A reply the question does not allow appends nothing and leaves it open.
- An input with nothing to offer asks nothing.
- While a question is open, no command changes the board or a sheet.
- A question asked of a character is replied to by a player who controls it
  when the reply arrives, by the DM or by the agent.
- A question asked of the DM is replied to by the DM or the agent.
- The DM and the agent may break off a use that waits, and no effect of it
  is written.
- A reply is refused when the served ruleset is not the one the use began
  under.
- A question is sent to the logs that perceive everyone the use names, and
  cut as the use's own entry is.
- A log that holds a question is told when it closes, and a log that opens
  or resumes while one is open is told it by the same rule.

VTT-1415 lists the ten steps by name and is made false as worded by an
eleventh. It is withdrawn for a successor that names `input` too.

## What it touches

In the order they change:

1. `contract/vtt/v1/commands.proto` and `events.proto`, additively (ADR-007),
   and the generated code: a command to reply, one to break off, and the
   entries of items 3, 4 and 10.
2. `internal/engine` (`state.go`, `apply.go`): the open use in the one fold,
   and its place in `Snapshot`.
3. `internal/rules`: `procedure.go` (`stepWords`, `laterStepWords`, the
   step's fields and names), `format.go`, `steps.go`, `resolve.go`
   (`Resolve`, `Rehearse`), `aim.go`, `reads.go` and
   `schema/procedure.schema.json`.
4. `internal/rules/conformance` (`conformance.go`): goldens with replies,
   the smoke pass and the compiled dump.
5. `internal/gateway`: `ruleset.go`, `authz.go` (`commandRoles`,
   `playerRules`, `commandName`) and `server.go` (`handleCommand`).
6. `internal/perceive/projection.go`: the new entries and `cutUse`.
7. `internal/harness` (`scenario.go`, `engine.go`), `tools/toolgen/main.go`,
   `cmd/vtt/tools.json` and `internal/mcp`.
8. `client/src`: `fold.ts`, `state.ts`, `commands.ts`, `view/feed.ts`,
   `view/player.ts`, `view/dm.ts`, `view/spectator.ts`, `app.ts`, and the
   built `cmd/vtt/webdist`.
9. `rulesets/tavern-brawl`, both shipped guides, and
   `internal/rules/testdata/proving-grounds`.

This crosses most components and is one ticket on purpose: a question that
loads and cannot be replied to, or that a person at the table cannot see, is
no use to anyone. The plan may land it as several commits.

Beside these, what reads every payload or command moves with them:
`internal/campaign/campaign.go`, whose append is the one place that can
refuse a change judged before the question; `internal/harness/soak.go`;
`internal/eventgen`; `contract/testdata`, `contract/roundtrip_test.go` and
`contract/gen/tools`; `cmd/vtt/scenario_goldens_test.go`; `client/e2e`.

Two principles of `docs/blueprint.md` give way to ruling 1. While a question
is open no map is loaded, so the table does stop for one (15). And a player
whose character perceived nothing is told, on trying to act, that an ability
is not finished (17). The sentence names nobody.

The word `answer` is a chart's (SPEC-034). What a participant gives to a
question has another name in the contract, the code and the guides.

## Specifications this moves

docs/specifications/007-the-wire-contract.md
docs/specifications/012-the-read-surface.md
docs/specifications/013-authorization.md
docs/specifications/016-the-projection.md
docs/specifications/018-the-fold-bounds-free-text-in-bytes.md
docs/specifications/021-each-party-member-keeps-its-own-log.md
docs/specifications/022-a-client-holds-one-log.md
docs/specifications/026-the-log-names-its-ruleset.md
docs/specifications/028-a-sheet-refers-to-the-catalogue.md
docs/specifications/031-an-ability-says-which-teams-it-may-be-aimed-at.md
docs/specifications/032-an-ability-runs-a-procedure-of-steps.md
New: an ability that asks waits in the log, and the table waits with it

## What this is NOT for

- An order ("in which order do you attack your three targets?"). It runs
  over lists a use collects, and those are not built. Targets are taken in
  the order the player named them, as today.
- Asking a side, anyone, the holder of a held action or a party an earlier
  step gave (ADR-012 §16). They come with reactions and turns. Until then a
  power cannot let an ally's player reply.
- A menu whose options come from a set, a resource's keys, active conditions
  or a party's actions (ADR-012 §8). A menu's options are written in the
  file.
- `all`, `any` and `not` in an option's condition. It is one comparison, as
  a reading's is, until conditions have their ticket.
- A player rolling dice: rerolls and `opposed` build on this waiting and
  have a ticket each.
- Reactions, held actions and points inside a use where others act.
- A question only the one asked can see. Sight decides.
- Any notice, timer or reminder that a reply is awaited.

## What could not be established

- Which exact shape carries the use across a question: the bound names and
  dice kept in the log, or the steps run again from the start on recorded
  dice. Both can meet items 4 and 11. The plan decides.
- Whether a player who controls two characters, and watches through one that
  does not perceive the other, will notice a question asked of the other. It
  is in the other's log, which they reach by changing viewpoint. By ruling 5
  nothing further tells them.
- ADR-012 §8 calls one input "free text that is only shown". This ticket
  reads it as text the participant types and no rule reads. The words a
  ruleset writes to explain a question belong to every input.
