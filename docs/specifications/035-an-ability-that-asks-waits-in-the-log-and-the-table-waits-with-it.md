# SPEC-035: An ability that asks waits in the log, and the table waits with it

## Status

Accepted. Implemented by `internal/rules/input.go` (`ResolveSeen`, `Continue`,
`ErrUnfinishable`, `InputStep.run` and the methods it calls,
`EachStep.overChosen`), `internal/rules/format.go` (`InputStep`, `InputOption`,
`Comparison`), `internal/rules/procedure.go` (`stepFields`, `kindFields`),
`internal/rules/resolve.go` (`resolve`, `Rehearse`),
`internal/engine/waiting.go` (`MayLandWhileWaiting`, `ErrWaiting`) with
`State.Waiting`, `internal/campaign/campaign.go` (`appendLocked`),
`internal/gateway/reply.go` (`whileWaiting`, `mayReply`, `handleReply`,
`handleBreakOff`), `internal/perceive/projection.go` (`questionTransitions`,
`cutQuestion`, `cutItem`, `toldUse`, `toldEnd`), `client/src/fold.ts` and
`client/src/view/question.ts`. Pinned by
`internal/rules/input_internal_test.go`,
`internal/rules/input_run_internal_test.go`, `internal/engine/waiting_test.go`,
`internal/gateway/reply_internal_test.go`,
`internal/perceive/question_test.go`,
`internal/perceive/qa_untold_use_test.go`,
`internal/rules/item_question_test.go`,
`internal/gateway/item_question_internal_test.go`,
`cmd/vtt/open_question_restart_test.go`, `client/test/question.test.ts` and the
`qa_input_*`, `qa_question_*`, `qa_reply_*`, `qa_item_question_*`,
`qa-question-form` and `qa-item-question` tests beside them.

What a step, a label and a bound name are is SPEC-032's; the fields of the
messages SPEC-007's; which role may send which command SPEC-013's; what a log
is sent of a use SPEC-016's; which teams an ability may be aimed at SPEC-031's;
the bounds on texts SPEC-018's; the browser's form SPEC-022's.

## Principles served

4, 7, 9, 13, 19, 20, 22, 23, 24, 25 and 29. Whether an ability asks, whom and
what is written in its ruleset (23), in seven forms the engine knows (24) and
checks when the ruleset loads (25). A use's effects land in one batch or not at
all (9). Whoever plays the character when the reply arrives may reply (7), so
the question outlives a lost connection (22). Every entry is judged against the
open question where the record is kept (4). A character of a player's is
offered only whom it perceives (20), what a log may not know of a question is
left out of it (19), and a refusal is in the table's words (13). The record
holds each die, each reply and what each figure of a question read (29).

Two principles give way, by the owner's ruling that an open question holds the
table until it has its reply. No map is loaded while a question is open, so
the table does stop for one (15). And a player whose character perceived
nothing of the use is told, on trying to act, that an ability is not finished
(17). What that costs is the sentence and nothing more: it names nobody.

## How it works

**An `input` step.** It holds `input`, one of `one`, `several`, `number`,
`target`, `ruling`, `text` and `item`; `ask`, one of `caster`, `target` and
`dm`; `question`, the words the table reads; and the fields of its kind.
`target` is asked only where a lap has a target, and a `ruling` asks `dm` and
nobody else. A ruleset whose input lacks a field, holds another, or holds a
word outside these lists does not load, and the refusal names the file and the
field (VTT-1503).

- `one` and `ruling` hold `options`, each a `label` and a `name`, and `as`. The
  label given is bound to `as`.
- `several` holds `budget` and `options`, each an `as`, a `name` and a `cost`.
  Under each option's `as` it binds `chosen` or `left`.
- `number` holds `at_least`, `at_most` and `as`, and binds the number given, as
  one that holds no dice.
- `target` holds `range`, `among`, `as` and, under a ruleset that sorts aim by
  team, `aim_at`. `range` is written as an ability's is and measured from the
  caster's token. `among` is `others`, neither the caster nor a target the use
  names, or `any` (VTT-1467). The actor chosen is read by an `each` over
  `chosen` and by nothing else.
- `text` holds `as`. No step reads what is typed: a read of it does not load
  (VTT-1471).
- `item` holds `sheet`, `caster` or `target`, whose items are offered;
  `places`, one or more places that hold items; `forms`, where only items of
  some forms are; and `as`. The item chosen is named by an effect that changes
  items (SPEC-032) and read by nothing else. No item is bound to the name
  `used`, which is the item the use goes through.

An option may hold `if`, one comparison of two expressions, and is offered when
it holds (VTT-1445). The budget, the costs, the bounds and both sides of an
`if` hold no die and no reading. They are worked out when the step is reached,
from the sheets as the use has left them by then, its own cost taken: a number
up to what the caster has left to spend is what is left after the ability's own
cost. A cost is worked out only for an option offered, so a condition may guard
one that could not be computed.

**When there is nothing to offer** the input asks nothing and the use goes on
(VTT-1446): `one` and `ruling` bind `none`, `several` binds every option as
left, `number` binds its `none`, an `each` over the chosen of a `target` runs
no lap, and an effect on the item of an `item` changes nothing. `none` is
required exactly where that can happen: for `one` and `ruling` when every
option has an `if`, for `number` when a bound reads anything. No other default
exists. A `several` whose every option costs more than its budget still asks.

**An `each` over `chosen`.** It holds `from`, the name a `target` bound, and
`steps`. It runs them once with the actor chosen as the lap's target
(VTT-1466), and may stand inside an `each` over targets.

**A use that asks.** `ResolveSeen` runs the ability's steps. An input with
something to offer and no reply ends the run there, and the answer is one
`UseAsked` in place of the `AbilityUsed`, the cost and the effects (VTT-1441):
the use's id, the use so far with every die, and the question with what is
offered. `handleUseAbility` stamps the id at random, and appends. `Resolve` is
the same run with every target in sight.

**A reply runs the steps again from the first.** `Continue` hands each `roll`
its recorded faces and each input its recorded reply, in order, until the open
question, binds the new reply there, and rolls fresh dice after it. So a die
rolled before a question shows one face in every entry of the use (VTT-1443),
and a server that restarted needs nothing but the log. It answers a
`UseReplied`, followed by a further `UseAsked` or by the batch a use that asks
nothing appends, which is the one place its cost and effects are written
(VTT-1442). An input is known by its `ordinal`, which counts every input the
run reaches, one that asked nothing included.

**What refuses a reply.** Nothing is appended and the question stays open
(VTT-1444) when

- the reply is another kind's, names an option or an item not offered or an
  option twice, costs more than the budget, lies outside the range, or is a
  text that is blank or over its bound;
- the target is out of the input's reach, or of a team it may not be aimed at;
- a step after it refuses the use, in that step's words;
- the served ruleset's id or version is not the one the log names
  (`rulesetNamed`, VTT-1452), since other steps could read the same dice as
  another outcome;
- a recorded die or reply does not fit the step that reads it
  (`ErrUnfinishable`), as it may not when one version is served with different
  files. A change that still fits is not seen.

The names a recorded reply holds are the question's, whatever the command held
(VTT-1482).

**Whom a target input offers.** Asked of a player's character, only actors that
character perceives, and a reply naming another is answered as an id no actor
has (VTT-1468). That holds whoever plays the character, the DM included. Asked
of a creature or of the DM, sight leaves nobody out. Where aim is sorted by
team, the DM and a creature are offered the actors whose relation to the caster
is in `aim_at`; a player's character of the caster's team is sorted by own team
alone; and one of another team is offered nobody less for a team, because a
name left out would tell how that team stands (VTT-1469, VTT-1470). What the DM
or the agent replies is accepted by the relation, whoever is asked, so an actor
the question offers may be refused.

**Which items a question offers.** Each item that stands on the sheet in one of
the input's places, by place as the input lists them and then by id, and of one
of its `forms` where it lists any. Asked of a player's character about
another's sheet, only an item in a place whose ruleset says that others may
choose there (`others_may_choose`, SPEC-028), and none of an actor that
character does not perceive. Asked of a creature, of the DM or about the
character's own sheet, neither leaves anything out (VTT-1505). As for a target,
it goes by who is asked and not by who replies. An item is offered by its name,
its entry's id, its place and its own id on the sheet.

**Whether the one it is used on notices.** An ability in which another than the
target chooses from the target's sheet states `noticed`, `true` or `false`, and
no other ability does; one that lacks it, or states it without such a choice,
does not load (VTT-1510). Where it is `false`, the log of an actor it is used
on, other than its user, is not told of the use, whether it succeeds or not
(VTT-1506); what that log is still sent is SPEC-016's. Where it is `true`, that
actor's log is sent the use as any use of an ability. With either value the log
does not say which item another chose; the actor's own sheet shows that.

**The open question is state.** `State.Waiting` holds the `UseAsked` from its
entry until a `UseReplied`, a `UseBrokenOff` or, in a character log, a
`QuestionClosed` naming it. `Apply` refuses a second question while one is
open and an end of any but the open one (VTT-1461, VTT-1462), and `fold.ts`
does the same. Of two replies sent at once the second is therefore refused.

**The table waits.** `MayLandWhileWaiting` lists what may be appended while a
question is open: a session's start and end, narration, whispers, notes,
control given and taken, and the end of the question. `appendLocked` asks it of
each entry before the entry is applied, so a change judged before the question
opened and appended after it is refused too (VTT-1447). It is no part of
`Apply`, since a character log may be sent a hidden token or a withdrawal while
a question is open. Before that, `handleCommand` reads `whileWaiting`, which
says of every command whether it is carried out, and refuses the rest in one
sentence that names nobody, for the DM and the agent as for a player
(VTT-1479). What is carried out is VTT-1480's list. A command missing from the
table fails `TestTheTableWaitsForTheReply`.

**Who replies.** To a question asked of a character: a player who controls that
character when the reply arrives, the DM and the agent (VTT-1448). To one asked
of the DM: the DM and the agent (VTT-1449). Every other player gets one
sentence, the same whether no question is open or whose it is (VTT-1481).
Control may be given while the question is open, which is how a table goes on
when a player does not come back.

**Breaking off.** `break_off_use`, the DM's and the agent's, appends a
`UseBrokenOff`. The dice stay in the log and no effect is written, the
ability's own cost included (VTT-1450, VTT-1451). It asks nothing of the
ruleset, so it is open when a reply is not.

**Who is sent it.** A question goes to each log that saw the actor, every
target and every actor chosen before it (VTT-1453), cut as the use is. Beyond
that, a figure read from a sheet that is no party member's, and the options
when a condition read one, go to the log of the character asked alone among the
character logs, save that a reply still names the option chosen (VTT-1454), and
so do the actors offered and whether an enemy is among those it may be aimed at
(VTT-1464), and the items offered and the one chosen (VTT-1508). The end of the
question goes to every log that holds it, also when the use's last entry does
not (VTT-1455). A log that opens or resumes while a question is open is told it
by the same rule (VTT-1511); one that held a question closed while it was
paused is first sent a `QuestionClosed`, which the projection alone writes and
no window shows.

**Proof.** A golden states `replies`, a list in the order asked, each holding
`option`, `options`, `number`, `target_id`, `text` or `reference_id`; its
`want_events` are the last batch without the `UseReplied`. A golden with a
reply too many or too few fails. It may state `stances` and, on an actor,
`team`, for a ruleset that sorts aim by team, and `chosen_target_ids` of an
`AbilityUsed`. The smoke pass runs a use once for each option of the input with
the most of them, a range's two ends, each item offered, a `none`, no item and
several with nothing chosen counted as options (VTT-1457). Its sheets hold, for
the ability run, one of each entry each of its `item` inputs can offer, in each
place.

**The shipped rulesets.** In `rulesets/tavern-brawl` the ability `tackle` asks
its user after a hit which of two results the target suffers, with a golden for
each. In `rulesets/dnd45e-minimal` `draw-weapon` asks its user which carried
weapon to draw, and `disarm`, which its target notices, asks after a hit which
wielded weapon the target loses. Both guides say how each kind is written, and
`TestShippedGuidesSayHowAnInputIsWritten` loads what they show.

## Consequences

- One use waits at a time, and with it the whole table. Nothing tells anyone
  that a reply is awaited, by the owner's ruling: the table is people playing
  together.
- A reply does the work of the steps before it again.
- A reply sent in the moment its character is taken from the player may still
  land, as a use may.
- An order among several things, a question put to a side, to everyone or to
  whoever an earlier step gave, a menu made from a sheet's keys, its items
  apart, and a condition joined by `all`, `any` or `not` cannot be written.
- An item is chosen one at a time, and how much of its tally a use takes is
  asked by a `number` input of its own.
- A player who controls two characters reads a question asked of the one they
  do not watch through by changing viewpoint.
- Who replied is in the world's log and in no character's.

## Requirements

VTT-1441, VTT-1442, VTT-1443, VTT-1444, VTT-1445, VTT-1446, VTT-1447, VTT-1448,
VTT-1449, VTT-1450, VTT-1451, VTT-1452, VTT-1453, VTT-1454, VTT-1455, VTT-1457,
VTT-1461, VTT-1462, VTT-1464, VTT-1465, VTT-1466, VTT-1467, VTT-1468, VTT-1469,
VTT-1470, VTT-1471, VTT-1479, VTT-1480, VTT-1481, VTT-1482, VTT-1503, VTT-1505,
VTT-1506, VTT-1508, VTT-1510, VTT-1511.
