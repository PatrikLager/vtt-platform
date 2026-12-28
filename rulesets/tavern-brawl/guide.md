# Tavern Brawl

A minimal, deliberately silly ruleset for a bar fight. It exists to exercise
every feature of the ruleset format (P4: the platform is provably generic
across game systems) — not to be a serious combat system. Run it exactly
like any other ruleset: load it, add actors with the stats it declares, and
resolve `use_ability` commands against it.

Every ability below is built from this ruleset's OWN atomic statements under
`atoms/` — no borrowed vocabulary, no shared atom with any other ruleset.
See "Atoms" below for what each one does; see "Abilities" for how they're
composed.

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

## Atoms

Six small, tavern-flavored statements, composed into the four abilities
below. None of these names, shapes, or mechanics are shared with any
other ruleset — they exist to model THIS ruleset's own drink-brawl idea in
its own words.

- **brawl-reach** (`reach`: int) — contributes targeting: how far a swing,
  a splash, or a moment of self-control reaches. Every ability composes
  this, bound to whatever range fits it.
- **footing-contest** (`attack_stat`: number) — the swing-vs-balance
  roll: `1d20 + attack_stat` against the target's `footing`, labeled
  `hit`/`miss`.
- **drink-soak** (`amount`: expr) — on a `footing-contest` hit, splashes
  `amount` points of `drink` onto the target. The amount is an ability's
  own choice: a flat splash for a bare fist, a sloppier `1 + 1d4` for a
  swung chair.
- **stagger-from-drink** — on a `footing-contest` hit, applies
  `dazed-by-ale` directly (getting hit by furniture is disorienting on its
  own, independent of anything it spills).
- **sober-swig** — unconditionally drains the ability's target's own
  `drink` to exactly zero.
- **towel-off** — unconditionally removes `dazed-by-ale` from the target.

## Abilities

- **Fists** — `brawl-reach(1)` + `footing-contest(brawn)` +
  `drink-soak(1)`: an at-will attack. On a hit, splashes one point of
  `drink` onto the target (getting punched near a full mug rarely ends
  cleanly).
- **Chair Swing** — `brawl-reach(1)` + `footing-contest(brawn)` +
  `drink-soak(1 + 1d4)` + `stagger-from-drink`: a limited-use attack
  (costs 1 `stamina`). On a hit, splashes `1 + 1d4` points of `drink` on
  the target AND applies `dazed-by-ale` directly — a good hit daze on its
  own, whether or not the `drink` threshold would have caught it too (it
  won't double up: the condition is idempotent, see below).
- **Sober Up** — `brawl-reach(0)` + `sober-swig`: an at-will,
  self-targeting (range 0) ability that drains the caster's own `drink` to
  exactly zero, clearing `dazed-by-ale` if the threshold had applied it.
- **Splash of Water** — `brawl-reach(1)` + `towel-off`: an at-will ability
  (range 1) that removes `dazed-by-ale` from a target directly,
  independent of their `drink` level (a friend snapping you out of it, not
  the ale itself running out).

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
`AbilityUsed` (testimony, with both the attack roll and `drink-soak`'s
`(1 + 1d4)` damage roll recorded — the parentheses are the composition
splice: `chair-swing` binds `drink-soak`'s `amount` param to the
expression `1 + 1d4`, and an `expr`-kind binding always splices in as a
parenthesized subtree, the format's hygiene guarantee), a `ResourceChanged`
spending 1 `stamina` from the caster, a `ResourceChanged` raising the
target's `drink`, and a `ConditionApplied` for `dazed-by-ale` (from
`stagger-from-drink` — since the target wasn't already dazed, the `drink`
threshold's own apply check is then a no-op, not a duplicate event).
