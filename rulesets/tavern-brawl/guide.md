# Tavern Brawl

A minimal, deliberately silly ruleset for a bar fight. It exists to exercise
every feature of the ruleset format (P4: the platform is provably generic
across game systems) — not to be a serious combat system. Run it exactly
like any other ruleset: load it, add actors with the stats it declares, and
resolve `use_ability` commands against it.

Every ability below is a targeting and a procedure: the steps a use runs, in
the order they are written. The steps abilities share stand in this
ruleset's OWN `procedures/`, borrowed from no other ruleset. See "Procedures"
below for what a step is and for the one this ruleset shares; see
"Abilities" for what each ability runs.

## Properties

Every property this ruleset declares is in `ruleset.json` with its key, its
type, what the table calls it and what it means. Read them with
`get_ruleset`, which answers what `GET /api/ruleset` answers: the
descriptions there are this ruleset's own account of each property, and this
guide does not repeat them. In `add_actor` and in a statblock, a number
property goes in `attributes` and a resource property in `resources`, with
its current value and maximum, and the actor's abilities are its
`references` in `moves`, each naming its ability by its id as its `entryId`
(`get_ruleset` lists them), the reference's id the ability's id:
`use_ability` refuses an actor any ability its sheet does not hold by
reference in `moves`, so an actor that holds none can use none.

Every `add_actor` also names a `teamId`: the id of a team this campaign
holds. A team belongs to a campaign, not to this ruleset: `get_state` lists
them under `Teams` and `add_team` adds one, each team after the first
stating how it stands toward every team held.

## Conditions

- **dazed-by-ale** — stumbling, slow, easy to rattle. Purely a DM-narrated
  marker (conditions carry no mechanical enforcement of their own);
  applied automatically once `drink` goes non-zero, and directly by
  `chair-swing` on a solid hit (getting clocked with a chair is
  disorienting all by itself, independent of anything it happens to spill
  on you).

## Procedures

An ability's `targeting` says how far it reaches and how many it may be aimed
at. Its `procedure` is a list of steps, run top to bottom. A `roll` rolls an
expression and keeps the total under a name; a `compare` holds a kept number
against another and keeps the label of the side it fell on; an `outcome` puts
that label on record for the target; a `branch` runs the steps under the label
a comparison kept and no others; an `effect` changes a resource or puts on or
takes off a condition; `each` runs its steps once for every target; a `call`
runs a shared procedure with the values the ability hands it. A later step
reads a kept total as `$name`, except under a `compare`'s `against`: what a
number is compared against reads a sheet's numbers and literals only, and a
ruleset in which an ability runs an `against` that reads a `$name`, in its own
steps or in a procedure it calls, does not load. A procedure no ability calls
is checked for the shape of its steps, its `{placeholders}`, its calls being
declared and its calls making no cycle, and for nothing else: what its
expressions hold, whether they parse included, is checked as an ability runs
them.

This ruleset shares one procedure, and every name in it models THIS
ruleset's own drink-brawl idea in its own words.

- **footing-contest** (`attack_stat`: number) — the swing against balance:
  rolls `1d20 + @caster.<attack_stat>`, compares the total against the
  target's `footing`, and records `hit` when it is at least that and `miss`
  otherwise. Its result is that label, which the ability calling it
  branches on.

## Abilities

Every ability reaches 1 square and one target unless it says otherwise.

- **Fists** — calls `footing-contest` with `brawn`: an at-will attack. On a
  hit, splashes one point of `drink` onto the target (getting punched near
  a full mug rarely ends cleanly). A miss does nothing.
- **Chair Swing** — calls `footing-contest` with `brawn`: a limited-use
  attack (costs 1 `stamina`). On a hit, rolls `1 + 1d4`, splashes that many
  points of `drink` on the target AND applies `dazed-by-ale` directly — a
  good hit dazes on its own, whether or not the `drink` threshold would
  have caught it too (it won't double up: the condition is idempotent, see
  below). A miss rolls no splash.
- **Sober Up** — no roll: an at-will, self-targeting (range 0) ability
  that drains the caster's own `drink` to exactly zero, clearing
  `dazed-by-ale` if the threshold had applied it.
- **Splash of Water** — no roll: an at-will ability that removes
  `dazed-by-ale` from a target directly, independent of their `drink`
  level (a friend snapping you out of it, not the ale itself running out).

### Whom an ability may be aimed at

This ruleset sorts aim by team (`aim_by_team` in `ruleset.json`), so every
ability states `aim_at`: the relations it may be aimed at, by how the
target's team stands to the team of the one using it. `own_team` is the
user itself and anyone on its team; `allied`, `neutral` and `enemy` are
anyone on another team, as the two teams stand. `get_ruleset` answers the
list as each ability's `aimAt`.

- **Fists**, **Chair Swing** and **Splash of Water** may be aimed at all
  four: a brawl is among friends as much as strangers.
- **Sober Up** may be aimed at `own_team` and `allied`.

A DM's or an agent's use at any other target is refused, and the refusal
says how the two stand. So is one at another creature while either is on no
team: put it on one with `set_actor_team` first.

A player's use is judged only by whether its target is on the acting
creature's own team, since a player is told of no other team, and its
refusal names no creature and no team. A use outside the own team goes
through whenever the ability may be aimed anywhere outside it, and whether
that patron was fair game is yours to rule at the table.

## A worked example

A patron with `brawn: 3` swings a chair (`chair-swing`) at a target with
`footing: 10` and `drink: 0`. `footing-contest`'s roll is
`1d20 + @caster.brawn`; suppose it comes up 19 (hit). The batch:
`AbilityUsed` (testimony: under `rolls` the attack roll and the `1 + 1d4`
splash roll, each as written with the total it came to; under `compared`
the target's `footing`, the number the attack was held against; under
`outcomes` the target with `hit`), a `ResourceChanged` spending 1 `stamina`
from the caster, a `ResourceChanged` raising the target's `drink` by the
splash rolled, and a `ConditionApplied` for `dazed-by-ale` (from the
ability's own effect step — since the target wasn't already dazed, the
`drink` threshold's own apply check is then a no-op, not a duplicate
event). A change that rolls no dice, like Fists' one point of `drink`, is
in no roll: its `ResourceChanged` alone states it.
