# Plan: an ability stops to ask, and the table waits for the reply

- **Ticket:**
  `docs/superpowers/specs/2026-12-31-an-ability-stops-to-ask-and-the-table-waits-design.md`.
- **Base:** `20fd163`. **Branch:** `feat/inputs`, in the worktree
  `vtt-platform-visibility`.
- **Verdict:** passes with gaps, read by an agent that did not write the
  ticket, under the dev-cycle `verify-ticket` skill.
- **Run:** `go test -run 'TestAStepThatIsNotOneOfTheTenIsRefused'
  ./internal/rules/`, which passes on the base and holds that `input` is
  refused today. **Not run:** `task check`, `task build:client`,
  `task generate:contract`, `requirement-id`, any mutation tool. Every other
  statement about the tree below was read or searched for.
- **The owner's word:** the five rulings of 2026-12-31 stand in the ticket and
  are not reopened. The spellings below are the plan's and wait for sign-off.

## The verdict

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command, the symbols by reading | Every path exists and every symbol stands where named. MapTool's `InputFunction` holds `TEXT`, `LIST`, `CHECK`, `RADIO` and `LABEL`, as the ticket says, and `PROPS` and `TAB`, which it does not mention. |
| 2. Done is an observation | by command, then reading | No test the ticket names exists. `input` is refused by the loader today, so items 1, 3 to 12, 15 and 16 cannot pass. Items 2 and 14's last clause are guards, as the ticket says. |
| 3. Rules are breakable | by reading | Each rule has an item's test behind it. |
| 4. Scope | by command, then reading | Gaps G1 and G2. |
| 5. Recorded decisions | by reading | Gaps G3 to G5. |
| 6. Specifications moved | by command, then reading | The section is present and its paths resolve. Gap G1. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | SPEC-021 is not named. A character log can open or resume while a question is open, because a grant is carried out and may make a creature a party member. That log must be told the question. | D10, Tasks 1 and 6 |
| G2 | Consumers not listed: `internal/campaign/campaign.go`, `internal/harness/soak.go` (`statesEqual`), `internal/eventgen`, `contract/testdata` (`expected_tools.json` among it), `contract/roundtrip_test.go`, `contract/gen/tools/tools.json`, `cmd/vtt/scenario_goldens_test.go` and `client/e2e`. | Tasks 1, 3, 4 and 5 |
| G3 | Blueprint 17 is broken and the ticket does not name it. The refusal in item 8 tells a player whose character perceived nothing that an ability is in progress. | The ticket, now; Task 6 |
| G4 | Blueprint 15 says a map is brought in without stopping the table. While a question is open `load_map` is refused. It follows from ruling 1. | Task 6 records it |
| G5 | ADR-012 §8's budget, ranges and conditions are met; its `ruling` with a default is overruled by ruling 4, which the ticket states. §16's "party" is a word the code already uses for the players' characters. | D4 |
| G6 | Item 12 says a log is sent the entries "exactly when the use's own entry would". When a question is asked nobody knows whether a target chosen later will be seen. A log that was sent the question must be told it is closed even when the final entry is withheld. | D9 |
| G7 | The ticket does not say what happens when a step after an accepted reply refuses the use, as a count over its ceiling does. | D7 |
| G8 | Item 12 can be read as cutting only a budget or a bound. An option left out because of a condition on an unseen sheet tells as much. | D9 |
| G9 | Item 1 says every input states one name it binds. Several choices bind one name for each option. | D3 |

**The writer's own choices, tested.**

- *The DM and the agent may reply for any character.* Sound: both already use
  an ability as any actor, and ruling 2 needs it.
- *Breaking off writes no cost.* Sound: ADR-012 §19 writes one batch at the
  end, and takes a cost early only for a duration. Its point 2 keeps the dice.
- *Typed text is a kind.* Sound, and the only reading that gives ruling 4 its
  sixth kind.
- *One ticket.* Sound, landed as the commits below.

**A command judged before the question and appended after it.** It can happen
today: `handleCommand` judges a snapshot and `campaign.Append` folds later.
Nothing but the campaign's own append can refuse it (D6).

## Constraints that bind every task

- CLAUDE.md rules 2 to 5 and 8 to 10. No row of `tools/comment-ceilings.txt`
  goes up.
- Rule 9 is answered in the ticket. Nothing further is borrowed.
- Refusals are chains of `if`, never a `switch` (`tools/mutation-scope.md`).
- No game vocabulary in Go, proto or client: fixtures keep their neutral words.
- No homonyms (the owner, 2026-11-30). `answer` is a chart's. `party` is the
  players' characters. `hold` is the campaign directory's. The new words are
  `question`, `reply`, `given` and `offered`; none names a message, a field or
  an exported Go name today.
- No default stands in for what a ruleset leaves out (the owner, 2026-11-08).
- No code for a logs-written-before case (the owner, 2026-11-28), and none for
  a nearly theoretical one (the owner, 2026-10-21).
- Tests first; each check is seen red by its named break, undone by the
  inverse edit.
- After a change under `client/src`, `task build:client`.
- Requirement ids are allocated by the dispenser after sign-off.

## Decisions

**D1. The steps run again from the start, on recorded dice and replies.** The
log keeps the use, every die rolled and every reply given. A reply runs the
procedure from its first step: a `roll` takes its recorded faces until they are
used up and then rolls, and an input takes its recorded reply until they are
used up and then asks.

Forced by three things.

- The result is the same. Steps read the state, the command, the dice and the
  replies, and nothing else. The state cannot change while the table waits
  (D6), and the ruleset is held to be the same (D8).
- The alternative needs the place in the program. An input may stand inside a
  `call` inside an arm inside a lap. Bound names alone do not say which lap is
  running, which names the caller had, or which changes are not yet written.
  Keeping all that puts a second form of `resolveState` in the contract for
  ever (blueprint 5).
- Rerunning adds no way to compute a value, so a restart needs no code of its
  own.

What it costs: a reply does again the work of the steps before it. One check is
needed: a recorded die is handed out only for a die of the size recorded.
Otherwise the reply is refused in the words of D8.

A board change that lands between `use_ability`'s snapshot and its append is
the race every use has today. It gets no code: the rerun reads the board as it
stands, and the size check catches the one case where the dice no longer fit.

**D2. `rules.Resolve` keeps its signature.** For a use that asks it answers a
batch of one entry, `UseAsked`. A new function carries on:

    func ResolveSeen(rs *Ruleset, st *engine.State, cmd *vttv1.UseAbility,
        rng Roller, sees Sees) ([]*vttv1.Envelope, error)
    func Continue(rs *Ruleset, st *engine.State, waiting *vttv1.UseAsked,
        given *vttv1.Given, rng Roller, sees Sees, ownTeamAlone bool,
    ) ([]*vttv1.Envelope, error)
    type Sees func(askedID, targetID string) bool

`Resolve` is `ResolveSeen` with a nil `Sees`, which sees everything, and
`conformance` calls it. The gateway calls `ResolveSeen`. `Continue` answers
`UseReplied` followed by either a new `UseAsked` or the batch a use appends
today. Forced by the many tests that call `Resolve`, and because
`internal/rules` may not import `internal/perceive`. Inside, an input with no
reply left ends the run with one unexported error that `resolve` turns into the
`UseAsked`. The new code stands in a new file, `internal/rules/input.go`.

**D3. The form of an input.** Every kind holds `ask` (`"caster"`, `"target"`
or `"dm"`) and `question`, a non-empty text within the engine's name bound.
`"target"` stands only in a lap that has a target.

One choice:

    { "input": "one", "ask": "caster", "question": "What does the blow do?",
      "options": [
        { "label": "down",  "name": "Knock them down" },
        { "label": "spill", "name": "Spill their drink",
          "if": { "value": "#target.drink", "is": "at_least",
                  "against": "1" } } ],
      "as": "followed" }

Several choices within a budget:

    { "input": "several", "ask": "caster", "question": "Spend up to three.",
      "budget": "3",
      "options": [
        { "as": "push",  "name": "Push them",  "cost": "1" },
        { "as": "daze",  "name": "Daze them",  "cost": "2" } ] }

A number:

    { "input": "number", "ask": "caster", "question": "How much do you spend?",
      "at_least": "0", "at_most": "#caster.stamina", "none": 0, "as": "spent" }

A target:

    { "input": "target", "ask": "caster", "question": "Who is next?",
      "range": 1, "among": "others", "aim_at": ["enemy"], "as": "second" }

A ruling:

    { "input": "ruling", "ask": "dm", "question": "Is there cover?",
      "options": [ { "label": "cover", "name": "Yes" },
                   { "label": "open",  "name": "No" } ],
      "as": "shelter" }

Typed text:

    { "input": "text", "ask": "target", "question": "What do you shout?",
      "as": "shout" }

What the form is held to:

- `label` is held by `checkLabel`, and no label is written twice. `name` is
  what the table reads and is required.
- `if` holds one comparison: two expressions and one of `comparisonWords`. An
  object is chosen over a string of its own grammar, so `expr.go` does not
  change. It may stand on an option of `one`, `several` and `ruling`.
- `budget`, `cost`, `at_least`, `at_most` and both sides of an `if` are
  expressions with no die and no reading. The cost of an option
  offered refuses the use when it is below zero.
- `none` on `one` and `ruling` is the label bound when no option is offered. It
  is required when every option has an `if` and refused otherwise. On `number`
  it is the whole number bound when the range is empty, required when a bound
  reads a value and refused otherwise. Two bounds that read none and make an
  empty range do not load.
- `range` is a whole number or `@item.<key>`, measured from the caster's token.
  `aim_at` is required exactly when the ruleset sorts aim by team. `among` is
  `"others"`, neither the caster nor a target the use named, or `"any"`.
- A ruling asks `"dm"` and nothing else.

Forced by ticket items 1, 5 and 7. The spellings are preferences. The fields
fit `kindFields` as `effect` and `each` do.

**D4. How later steps read what was given.**

| Kind | Binds | Read by |
|---|---|---|
| `one`, `ruling` | a label | `branch`, a lookup's key |
| `several` | under each option's `as`, the label `chosen` or `left` | `branch` |
| `number` | a number, not a rolled one | `$name`, `compare`, `bands` |
| `target` | a chosen target | a new `each` |
| `text` | nothing a step may read | none; a read does not load |

The new `each` is the only way to land something on a chosen target:

    { "each": "chosen", "from": "second", "steps": [
        { "effect": "resource_change", "resource": "drink", "by": "1",
          "on": "target" } ] }

Its lap's target is the one chosen, so `@target`, `"on": "target"`, `outcome`
and `"ask": "target"` work as they do. It runs no lap when nothing was asked.
It may stand inside an `each` over targets, since `overTargets` already keeps
and restores the outer one. Forced by item 5; the alternative, a scope for each
chosen name, changes the grammar and every operand on the wire.

**D5. The contract.** All additive.

`commands.proto`, in `ClientCommand`:

    ReplyToQuestion reply_to_question = 45;
    BreakOffUse     break_off_use     = 46;

    message ReplyToQuestion { string use_id = 1; Given given = 2; }
    message BreakOffUse     { string use_id = 1; }

`events.proto`, in `Envelope.payload`:

    UseAsked     use_asked      = 47;
    UseReplied   use_replied    = 48;
    UseBrokenOff use_broken_off = 49;
    QuestionClosed question_closed = 50;  // only the projection issues it

    message Given {
      int32 ordinal = 1;               // the question's
      string name = 2;                 // the server writes it
      optional string option = 3;      // one, ruling: a label
      repeated string options = 4;     // several: each option's as
      optional int32 number = 5;
      optional string target_id = 6;
      optional string text = 7;
      repeated string chosen_names = 8; // the server writes them
    }
    message Question {
      enum Kind { KIND_UNSPECIFIED = 0; KIND_ONE = 1; KIND_SEVERAL = 2;
        KIND_NUMBER = 3; KIND_TARGET = 4; KIND_RULING = 5; KIND_TEXT = 6; }
      message Figure { int32 value = 1;
        repeated AbilityUsed.Operand operands = 2; }
      message Option { string label = 1; string name = 2; Figure cost = 3; }
      int32 ordinal = 1;               // counts each input reached, asked or not
      string name = 2;                 // empty for several
      Kind kind = 3;
      string wording = 4;
      string asked_actor_id = 5;       // empty for a question to the DM
      repeated Option options = 6;     // those offered, and no other
      repeated AbilityUsed.Operand conditions = 7;  // what every if read
      Figure budget = 8;
      Figure at_least = 9;
      Figure at_most = 10;
      repeated string target_ids = 11; // those offered
      string about_target_id = 12;     // the lap's target
    }
    message UseAsked { string use_id = 1; AbilityUsed so_far = 2;
      repeated Given given = 3; Question question = 4; }
    message UseReplied { string use_id = 1; Given given = 2; }
    message UseBrokenOff { string use_id = 1; }
    message QuestionClosed { string use_id = 1; }

`AbilityUsed` gains `string use_id = 11` and
`repeated string chosen_target_ids = 12`, both empty for a use that asked
nothing. The enum's spelling follows what `buf lint` holds the file to.

`Given` is flat with `optional` fields because `tools/toolgen` marks every
member of a real `oneof` as required. The use's id is random, stamped by the
gateway as an event id is: the world's sequence cannot name the use, since a
character log numbers its own entries. `so_far` reuses `AbilityUsed`, so one
cut serves both (D9).

The batches: `[RulesetNamed?, UseAsked]`; `[UseReplied, UseAsked]`;
`[UseReplied, AbilityUsed, cost, effects, thresholds]`; `[UseBrokenOff]`.

**D6. The fold holds one open use, and the campaign refuses what would move the
board.** `engine.State` gains `Waiting *vttv1.UseAsked`, tagged to be left out
when empty and copied in `Snapshot`. `UseAsked` sets it and is refused when one
stands. `UseReplied`, `UseBrokenOff` and `QuestionClosed` clear it, and are
refused when their use, or the reply's ordinal, is not the open one. So the
second of two replies is refused, and an effect after its reply meets no open
question.

`engine.MayLandWhileWaiting(st, env) error` lists the payloads that may be
appended while `Waiting` is set: a session's start and end, narration,
whispers, notes, control granted and revoked, `UseReplied` and `UseBrokenOff`.
Every other payload, and any added later, answers `engine.ErrWaiting`.
`Campaign.appendLocked` calls it on its evolving snapshot before each `Apply`.

It is not in `Apply`. A character log is folded by the same `Apply`, and while
a question is open such a log may be sent a withdrawal, an introduction or a
`TokenHidden`, after a grant that changes an actor's kind. It is no second
fold: it applies nothing (rule 4). `foldEvents` does not call it, since a
written log was judged when it was written.

In the gateway, `whileWaiting` is a table keyed as `commandRoles` is, saying of
each command whether it is carried out. `handleCommand` reads it right after
`authorize`, so a command its sender may not issue is refused as today.

- Refused: `move_token`, `add_actor`, `place_token`, `describe_token`,
  `remove_token`, `remove_actor`, `use_ability`, `remove_condition`,
  `add_reference`, `change_reference`, `remove_reference`, `load_adventure`,
  `load_map`, `add_team`, `set_stance`, `set_actor_team`, `open_door`,
  `close_door`.
- Carried out: `start_session`, `end_session`, `add_narration`, `add_whisper`,
  `upsert_note`, `delete_note`, `grant_actor_control`, `revoke_actor_control`,
  `promote_participant`, `remove_participant`, `set_join_door`,
  `rotate_join_link`, `set_viewpoint`, and the two new ones.

Forced by item 8 and blueprint 4.

**D7. Who replies, and what refuses a reply.** `handleReply` and
`handleBreakOff` stand in a new file, `internal/gateway/reply.go`. In
`commandRoles` a reply is the DM's, the agent's and a player's, and breaking
off the DM's and the agent's. A player's rule: `Waiting` names an actor asked
and the player controls it in the snapshot. Any other player, whether there is
no question, another's or the DM's, is answered with one sentence, so a refusal
tells nobody which it was.

Offered targets are worked out when the question is asked: in reach, `among`,
and

- for a character of the players', those it perceives, and of the teams a
  player may be told of (`ownTeamFault`). Offering a player only enemies would
  tell how two teams stand, which SPEC-031 withholds. Asked by an ability of
  another team, its character is offered everyone it perceives, and its player
  refused nobody for a team: a name left out would tell who stands with the one
  using it;
- for the DM or a creature, every one whose relation is in `aim_at`.

`Sees` answers `perceive.SeesActor` through the asked character's own eyes for
a party member, and true for anyone else. A reply by the DM for a player's
character is also judged by the full relation, as the DM's use is.

A step after an accepted reply may still refuse the use. The reply is then
refused in that step's words, nothing is appended, the question stays open, and
another reply or a break-off is open to the table. Forced by blueprint 9.

**D8. The ruleset must be the one it began under.** `handleReply` refuses when
`rulesetNamed` would write an entry, that is, when the served id or version is
not the log's. This is enough: the question's batch names the ruleset, and
nothing names another while the table waits. Two servings with one version but
different files are caught when a recorded die, or a recorded reply's name,
does not fit the step that reads it.

**D9. Who is sent what.**

- `UseAsked` is forwarded as `AbilityUsed` is: the log saw the actor, every
  target and every chosen target before the event. `so_far` goes through
  `cutUse`.
- The question is cut by its operands, with `operandWithheld`, unless the log
  is the asked character's own. A `Figure` with a withheld operand is dropped.
  When an operand of `conditions` is withheld, `options` is emptied as well,
  since what is missing from it tells the value. `conditions` itself is sent to
  no log but the asked character's, and so is `target_ids`, without those its
  character does not see: who is offered tells how two teams stand.
- `UseReplied` and `UseBrokenOff` go to every log that holds the question, read
  from the log's own fold, and to no other. A chosen target the log does not
  see is cut from `given`. A later `UseAsked` names every chosen target in
  `so_far.chosen_target_ids` and so reaches no log that does not see one.
- The final `AbilityUsed` is judged on `target_ids` and `chosen_target_ids`. A
  log that held the question and did not see the chosen target is told that the
  question closed and is not sent the use.
- `forwardable` clears the sender, as for every entry. The world's log keeps
  who replied.

Forced by item 12 and G6. An event `classify` does not know stays unrecognised.

**D10. A log that opens or resumes mid-question is told it.** `transitions`
sends the world's open question when the log's fold holds none, or another, the
log sees those involved, and the event in hand is not that `UseAsked`. A log
whose fold holds a question that closed while the log was paused is sent a
`QuestionClosed` first. That entry is the projection's alone, as `TokenHidden`
is: the log was not told whether a reply came or the use was broken off, and
neither of the other two entries would be true to send. No window draws it.
Neither carries an event id, as nothing `transitions` writes does. Forced by
G1.

**D11. The smoke pass takes every option.** `Rehearse` runs a use once for each
option of the input that has the most of them, each other input taking its own
in turn and then its last. A label's `none`, a number's two ends and its `none`,
and several with nothing chosen are options there. An input evaluates every
`if`, bound and budget, and the cost of each option whose `if` holds. A chosen
target is the fixture's target. A golden gains `team` on an actor, `stances`,
and `replies`, a list of objects holding `option`, `options`, `number`,
`target_id` or `text`; its `want_events` are the last
batch, without `UseReplied`. A golden with a reply too few or too many fails.

**D12. The client.** The fold mirrors D6's `Waiting` and refusals. The player's
window shows the question when the character it watches is the one asked; the
DM's and the agent's console always. Offered targets use the marks an armed
ability uses (`aimableTokens`, `aimedAt`), and a target of the character's own
team is asked about under VTT-1310's condition. The Story draws
`UseAsked`, `UseReplied` and `UseBrokenOff`. Nothing says that a reply is
awaited, by ruling 5.

## The words of the refusals

| When | Words |
|---|---|
| A command the table waits with | `An ability is not finished, and the table waits for it.` |
| A player with no question to reply to; a late reply | `There is no question for you to reply to.` |
| Breaking off a use that does not wait | `That ability is not waiting.` |
| An option not offered | `That is not one of the choices.` |
| An option twice | `A choice can be made once.` |
| Over the budget | `That costs more than there is to spend.` |
| A number outside | `Choose a number from <low> to <high>.` |
| A target outside `range` or `among` | `That target cannot be chosen.` |
| A target not seen, or no actor | `rules.UnknownTarget`'s |
| A target of a wrong team | `AimFault`'s, by the asker's role |
| Text empty, or over the bound | `Write something.`, `That text is too long.` |
| Another kind's field | `This question asks for <one of its choices / choices / a number / a target / text>.` |
| Another ruleset | `The ruleset has changed since this ability was used. The DM can break it off.` |
| Dice or replies that do not fit | `This ability can no longer be finished as it began. The DM can break it off.` |

Typed text is bounded by `maxTextBytes`, in the fold and its mirror.

## The requirement rows

**Withdrawn:** VTT-1415, false once `input` is an eleventh step, succeeded by
A. VTT-984, whose list of what the Story shows lacks the new entries, succeeded
by P.

- **A.** A ruleset holding a step that holds none of the eleven step words does
  not load, and the refusal names the file and the step.
- **B.** An `input` is one of six kinds and states its question, whom it asks
  and what it binds, or its ruleset does not load.
- **C.** A use that reaches an input appends its dice and the question, and no
  change of a sheet or a condition.
- **D.** A use's effects are appended in one batch, after the reply to its last
  question.
- **E.** A die rolled before a question keeps its face and is not rolled again.
- **F.** A reply the question does not allow appends nothing and leaves the
  question open.
- **G.** An option whose condition is false is not offered, and an input with
  nothing to offer asks nothing.
- **H.** While a question is open no command changes the board or a sheet,
  whoever sends it and whenever it was judged.
- **I.** A question asked of a character is replied to by a player who controls
  it when the reply arrives, by the DM or by the agent, and by nobody else.
- **J.** A question asked of the DM is replied to by the DM or the agent.
- **K.** The DM and the agent may break off a waiting use; its dice stay and no
  effect of it, its cost included, is written.
- **L.** A reply is refused when the served ruleset's id or version is not the
  one the use began under.
- **M.** The question of a use reaches a character log only when that log saw
  everyone the use names, and a figure read from a sheet that is no party
  member's reaches the asked character's log alone among them.
- **N.** A log that holds a question is told when it closes, and a log that
  opens or resumes while one is open is told it when it sees those involved.
- **O.** The smoke pass runs what follows every option of every input.
- **P.** VTT-984's statement with `useAsked`, `useReplied` and `useBrokenOff`
  added.
- **Q.** A window shows a question's choices to whoever watches through the
  character asked, and every question to the DM and the agent.

VTT-158 and VTT-379 say onto which squares the DM and the agent may move a
token. They stand: H says when. The task that writes the rows rules on it.

## Tasks

Each task is one commit and leaves the tree green.

### Task 0: sign-off and ids

The owner signs. The dispenser allocates ids
for A to Q. Files: this plan.

### Task 1: the entries, the fold and who is sent them (D5, D6, D9, D10)

Files: `contract/vtt/v1/events.proto`, `contract/gen`, `contract/testdata`,
`contract/roundtrip_test.go`, `contract/events.test.ts`;
`internal/engine/state.go`, `apply.go` and a new `waiting.go`;
`internal/campaign/campaign.go`; `internal/perceive/projection.go`;
`internal/harness/soak.go`; `internal/eventgen/model.go` if its model lists
every payload; `client/src/fold.ts`, `state.ts`, `view/feed.ts`,
`view/spectator.ts`; `cmd/vtt/webdist`.

Tests first: `TestAQuestionIsSentBySight` with its cases (an unseen target; a
withheld budget, for the asked log and another; a condition on an unseen sheet;
a chosen target unseen; a log opened by a grant; a log paused across the end);
fold tests of each refusal in D6, on both sides, through the shared corpora; a
campaign test that a move is refused beside an open question.

True when done: `TestEveryEnvelopePayloadArmHasAnExplicitRuling`, the fold
corpora and every existing test pass, and no server writes a new entry yet.
Breaks, each alone: take one held payload into `MayLandWhileWaiting`'s list;
drop the asked-log exception; forward `UseReplied` to every log; leave
`Waiting` out of `Snapshot`; leave the late send out of `transitions`.

### Task 2: the step (D1 to D4, D7's offers, D11)

Files: `internal/rules/procedure.go`, `format.go`, `steps.go`, `resolve.go`,
`aim.go`, `reads.go`, new `input.go`, `schema/procedure.schema.json`;
`internal/rules/conformance/conformance.go`;
the tests that list `input` as a later step. `testdata/proving-grounds` gains no
ability: `TestLoadCompilesEachProvingGroundsAbilityIntoItsSteps` pins what it
holds, so the tests of this task and the next write rulesets of their own.

Tests first: the five the ticket names in `internal/rules`,
`TestASmokePassTakesEveryOption`, and three more: a rerun hands out recorded
faces and then rolls; a recorded die of another size is refused; an input
inside a `call` inside a lap goes on where it stopped.

True when done: they pass, and every shipped golden, compiled dumps included,
is unchanged. Breaks: offer an option whose `if` is false; hand every roll to
the live roller; sum costs from the first option only; run `Rehearse` once;
let `$name` read a text.

### Task 3: the commands (D6 to D8)

Files: `contract/vtt/v1/commands.proto`, `contract/gen`, `contract/testdata`
(`expected_tools.json` among it), `cmd/vtt/tools.json`,
`tools/toolgen/main.go`; `internal/gateway/authz.go`, `server.go`,
`ruleset.go`, new `reply.go`; `internal/mcp` where it lists the tools;
`internal/harness/engine.go` (`isBatchCommand`).

`use_ability`'s description gains: a use may stop at a question; the call is
then answered ok and nothing has changed yet; the question stands in
`get_state`'s `Waiting`; `reply_to_question` carries it on and `break_off_use`
ends it. Blueprint 9 and 34 force the middle clause.

Tests first: the eight the ticket names in `internal/gateway`, and
`TestAnOpenQuestionSurvivesARestart` in `cmd/vtt`, over rulesets they write.
`TestNoChangeSlipsInBesideAnOpenQuestion` appends through the campaign after
judging against a snapshot taken before the question.

True when done: they pass, with `TestEveryClientCommandHasRoleCells`,
`TestEveryPlayerCommandHasARule` and `TestAuthorizeTableAllCommandsAllRoles`
extended. Breaks: skip `MayLandWhileWaiting` in `appendLocked`; drop a row of
`whileWaiting`; judge control by who used the ability; write the cost with
`UseBrokenOff`; skip the ruleset check.

### Task 4: the browser (D12)

Files: `client/src/commands.ts`, `view/player.ts`, `view/dm.ts`,
`view/spectator.ts`, `view/feed.ts`, `app.ts`, new `view/question.ts`,
`cmd/vtt/webdist`; tests under `client/test`.

True when done: for each kind, a window may reply when it should and shows no
way to when it should not; the DM's console shows the question and a button
that breaks it off, which asks first; the events panel says what was asked and
given, in names. Breaks: show the form to every player; send with no question
about an own-team target; name a target by its id.

### Task 5: a shipped ability, the guides and a scenario

Files: a new ability in `rulesets/tavern-brawl/abilities` that rolls
`footing-contest` and on a hit asks `one` of its user, its two goldens and its
compiled golden; both `guide.md`; the conformance test of what the guides say;
`internal/harness/scenario.go` and `engine.go`, where `{{use}}` in a step's
command stands for the open use's id; a new scenario with its golden stream;
`cmd/vtt/scenario_goldens_test.go`, which masks the use's id; one case in
`client/e2e`.

The scenario is a new one, so the existing golden streams stand. Its actors'
numbers make the blow land on every face of the die, as `toy-brawl`'s do.

True when done: `conformance.Run` passes for both rulesets, the scenario runs a
question and its reply, and each guide shows all six forms as D3 has them.
Breaks: swap the two arms; drop the guide's paragraph.

### Task 6: the register, the records and the gate

Files: `docs/requirements.md`; the specifications the ticket names; the new
one; the report under `docs/reports/`; `tools/comment-ceilings.txt`, last.

The new specification states D1, D6, D8 and D10, names blueprint 15 and 17 as
the principles the waiting breaks, what each costs, and that the owner decided
it. SPEC-032 no longer says that a use is one call and one batch in every case.

True when done: `task check` exits 0, and the report answers each item of the
ticket.

## Two points settled without a question

**The waiting sentence reaches a player who saw nothing.** The owner was told
so when ruling that nothing announces a wait, and went on. The principle it
gives way on is named in the ticket and in the new specification.

**A player whose character cannot see the only target in reach is asked
nothing.** Blueprint 20 decides it: what the character does not perceive is
answered as if it did not exist. The cost is that the DM, replying for that
character, cannot choose the hidden one either.

## Settled since the plan

- `Question` carries `aims_at_enemy`: whether the ruleset lets a target
  question be aimed at an enemy of who uses the ability. A window asks first
  about another of the asked character's own team when it is set, so VTT-1310's
  condition holds for a question too. It goes with `target_ids`, to the log of
  the character asked alone.
- An open target question takes the board: it marks whom it offers, and a click
  on the square of exactly one offered token replies. Whatever ability was
  armed is disarmed, since no use is taken while the question is open. Every
  other click keeps its meaning. VTT-1223 and VTT-1226 are false as worded, and
  VTT-1472 and VTT-1473 succeed them. Armed doors take the board back.
- What is written for a reply belongs to its own question. A repaint and a
  refusal keep it, and the next question starts empty.
- A question is replied to once from a window, and again only after a refusal
  or a lost connection. The result of a reply may arrive after the next
  question, and then it touches neither that question nor what is written for
  it.
- A lap over a chosen actor has a target, and the summary of a use names each
  chosen actor after the ones the use named. VTT-1329, VTT-1357 and VTT-1368
  are false as worded, and VTT-1485, VTT-1486 and VTT-1487 succeed them. What a
  player is asked before a reply goes by the team held, so VTT-1488 succeeds
  VTT-1314.

## For Phase 4a

- Reply twice at once, from two windows; reply from a player who lost the
  character a moment ago; reply to the first question after the second opened.
- Read, as every role and by every route, a question whose budget comes from a
  creature's sheet.
- Give a creature to a player while its question is open.
- Stop and start the server between each two questions of one use.

## What could not be established

- Whether `internal/eventgen`'s model must know the new entries for its own
  tests to pass. Task 1 finds out.
- Which entries of `tools/mutation-equivalents.txt` sit on code this moves; the
  whole mutation run alone sees them go stale.
- Whether a rerun of a long procedure is ever slow enough to notice. Nothing
  measured it.
