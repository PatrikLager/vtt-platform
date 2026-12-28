# D&D 4.5e (Minimal)

Patrik's 4.5e house-rules conventions, demo-minimal slice: a goblin fight's
worth of content — enough to run a real skirmish through `use_ability`, not
a full 4.5e character-building system. `1d20 + attack stat + proficiency`
vs a named defense; NO half-level bonus anywhere (it's stripped from both
attacks and defenses in this house system, since they cancel out); bloodied
at half hp. The proficiency bonus is the weapon's, and this slice has no
enhancement bonus. The catalogue lists the weapons and armor with their
numbers, and a sheet refers to the entries a creature wields, wears and
carries (see "Equipment" below). Every attack is made with a weapon the
creature wields and reads that weapon's numbers: its proficiency bonus, its
damage dice and how far it reaches (see "Attacking with a weapon" below).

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
its current value and maximum. A property a form lists is a weapon's or an
armor's, held by its catalogue entry: `add_actor` refuses a creature whose
`attributes` hold one, and an adventure whose statblock holds one does not
load. A derived property is computed and goes in neither: Armor Class,
`ac`, is the one here (see "Armor Class" below).

### Equipment

A creature's weapons and armor are references on its sheet. Each names a
catalogue entry by its id and the place on the sheet that holds it:
`wielded` holds the weapons it has ready, `worn` its armor, and `carried`
the weapons and armor it has with it but is not using. `get_ruleset` lists
the places and the catalogue, and a player's sheet lists what the three
hold under "Equipment" on its "Character" page, each line naming its place,
as "Longsword (Wielded)". A reference copies nothing of its entry: a
longsword's numbers stay the catalogue's, and an attack made with it reads
them there. Where a reference is decides which attacks a creature can make:
an attack is made only with a weapon in `wielded`, so a crossbow moved to
`carried` is not shot until it is drawn into `wielded` again. Move it when
the fiction does. It decides Armor Class too: a suit of armor in `worn`
adds its armor bonus, and the same suit in `carried` adds nothing.

A place holds as many references as you put there. `wielded` and `carried`
hold one entry more than once (a goblin with two scimitars wields both, each
under its own reference id); `worn` holds each entry once, so a second
reference to chainmail a creature already wears is refused. None of the
three names a state, so a reference here carries none: leave `state` out,
or the command is refused.

- **Adding.** `add_actor`'s `references` gives a new creature its
  equipment, each reference under an id you choose, which is the sheet's
  own: two sheets may use one id (both goblins' statblocks below hold
  their armor under the id `leather-armor`, its entry's id, as every
  statblock here names a reference). `add_reference` adds one
  to a creature already in play.
- **Changing.** `change_reference` moves a reference to another place: send
  the place it moves to, as a crossbow drawn from `carried` into `wielded`. The
  reference keeps its entry; to swap a longsword for a scimitar,
  `remove_reference` the one and `add_reference` the other.
- **Removing.** `remove_reference` takes one off the sheet.

No player is sent a message of any of these changes: whoever is sent the
sheet sees it there, once you make it. Narrate it if the table should know.

### Attacking with a weapon

Each attack draws the weapon it is made with from `wielded`:
`longsword-strike`, `staggering-blow` and `goblin-scimitar` a
`melee_weapon`, and `crossbow-shot`, `goblin-shortbow` and `hunters-flurry`
a `ranged_weapon`. `rally` draws none. `get_ruleset` answers, for each
ability, the place and the form of the item it draws.

A `use_ability` of an attack names, as `referenceId`, the reference on the
caster's sheet to the weapon it is made with: one in `wielded` whose entry
is of the form the attack draws, such as the fighter's `longsword` for
`longsword-strike`. The attack then rolls `1d20`, the caster's stat and that
weapon's proficiency bonus, deals the weapon's damage dice and what the
power adds, and reaches as far as the weapon does: a melee weapon its
`reach`, a ranged one its `range`. `use_ability` refuses, appending nothing,
an attack that names no reference, a reference the sheet does not hold, one
in another place, or one whose entry is of the other form, and a `rally`
that names a reference at all. A creature wielding two weapons of one form
makes the attack with whichever one the use names.

### Armor Class

Armor Class, `ac`, is computed: a creature's `base_ac`, the number its
statblock sets, plus the `armor_bonus` of each suit of armor its sheet
holds in `worn`. The fighter's `base_ac` of 11 and its chainmail's bonus
of 6 make an Armor Class of 17, and with the chainmail moved to `carried`
it is 11. `ac` is never set on a sheet: `add_actor` with `ac` among its
`attributes` is refused, and an adventure whose statblock holds it does
not load. A creature's `base_ac` is set when it is added and no command
changes it afterwards; in play its Armor Class moves with what it wears,
which `add_reference`, `change_reference` and `remove_reference` change.
`get_derived_values` answers a creature's Armor Class with its
two parts, "Base" and "Armor", and a player's sheet draws the same under
"Defenses".

## Conditions

- **bloodied** — at or below half hp; a pure marker (some 4.5e powers key
  off it, none in this slice do yet). Applied/removed automatically by the
  `hp` resource's threshold.
- **dying** — at 0 hp, unconscious and failing; needs stabilizing or
  healing. Applied/removed automatically by the `hp` resource's threshold.
- **dazed** — can act only once per turn, grants combat advantage, no
  opportunity actions. Applied directly by `staggering-blow` on a hit (not
  threshold-driven — it's a mechanical result of the attack, not a hp
  level). Remove it manually (`remove_condition`) when the DM judges the
  effect has run its course — this ruleset's conditions carry no automatic
  duration or save-ends timer of their own (conditions are DM-narrated
  markers; the platform tracks structurally only).

**Conditions are narration, not enforcement.** The engine tracks which
conditions are on which actor, and fires `bloodied`/`dying` automatically
off the `hp` resource's thresholds — but it never READS a condition
anywhere inside `use_ability`'s resolution. A `dying` (0 hp) or `dazed`
actor can still be the caster of any ability its sheet holds, OR the
target of any ability, with no rejection, no penalty, nothing: the
platform will happily let a creature at 0 hp swing a weapon, or let a
`dazed` actor act as many times as the DM calls `use_ability` for it.
"Unconscious and failing" (`dying`) and "can act only once per turn"
(`dazed`) describe what the FICTION says that creature can do, not a rule
the engine enforces. Stopping a dying goblin from striking back, or
capping a dazed fighter at one action, is entirely on the DM's narration
at the table — the same call a human DM would make, just without any
engine backup.

## Atoms

Seven small, D&D-flavored statements, composed into the seven abilities
below. None of these names, shapes, or mechanics are shared with any other
ruleset — they model THIS ruleset's own attack-roll-vs-defense idea in its
own words.

- **melee-delivery** (`reach`: int) — contributes targeting for a
  hand-to-hand ability: range `reach`, one target. Composed by every melee
  ability, each binding `reach` to `@item.reach`, its weapon's reach, and
  by `rally` too, which binds it to 1 (its "self or adjacent" range is the
  same shape as a melee reach).
- **ranged-delivery** (`distance`: int, `targets`: int) — contributes
  targeting for a ranged ability: range `distance`, up to `targets`
  simultaneous targets. Every ranged ability binds `distance` to
  `@item.range`, its weapon's range. `hunters-flurry` is the one ability in
  this slice that binds `targets` above 1 — everything else binds it to 1.
- **weapon-attack-roll** (`attack_stat`: number, `prof`: expr, `defense`:
  number) — the universal attack roll: `1d20 + attack_stat + prof` against
  the target's named `defense`, labeled `hit`/`miss`. Every attack in this
  slice — all six of goblin-scimitar, goblin-shortbow, longsword-strike,
  crossbow-shot, hunters-flurry, and staggering-blow — composes this SAME
  atom and binds `prof` to `@item.proficiency`, the bonus of the weapon it
  is made with, so they differ only in which stat and which defense they
  bind. This is the ruleset's biggest single piece of reuse: one roll
  shape, six abilities.
- **weapon-damage** (`damage_expr`: expr) — on a `weapon-attack-roll` hit,
  subtracts `damage_expr` points from the target's `hp`. Composed by all
  six attacking abilities, each binding the dice of the weapon it is made
  with, `(@item.damage_dice)d(@item.damage_die)`, plus what the power adds
  (a flat `+ 2` for a goblin's baked-in damage bonus, a caster-scoped
  `+ @caster.str` for a PC's weapon swing, and so on).
- **graze-damage** (`damage_expr`: expr) — on a `weapon-attack-roll` MISS,
  subtracts `half(damage_expr)` points from the target's `hp`. Composed
  ONLY by `hunters-flurry`, bound to the exact same `damage_expr` its own
  `weapon-damage` composition uses — Hunter's Flurry is the one power in
  this slice whose arrows still graze on a miss.
- **condition-rider** (`condition`: condition) — on a `weapon-attack-roll`
  hit, applies `condition` to the target directly (independent of any hp
  threshold). Composed ONLY by `staggering-blow`, bound to `dazed` — the
  daze is the blow's own mechanical result, not a side effect of hp loss.
- **recovery** (`amount`: expr) — unconditionally raises the ability's
  target's `hp` by `amount`. Composed ONLY by `rally`, bound to
  `1d6 + @target.con` — the recipient's OWN constitution drives how much
  they rally back, whether that recipient is the caster themselves or an
  ally standing next to them. This is a raw positive `hp` change, not a
  healing-surge system (out of scope for this slice) — just morale
  recovery that can push a bloodied or dying creature back over those
  thresholds, removing the condition automatically.

### Caster vs. target scoping

Every two-actor expression in this ruleset (every `weapon-attack-roll`
roll/vs, every `weapon-damage`/`graze-damage` delta, `recovery`'s amount)
must name which actor a ref reads from, or read the weapon the attack is
made with as `@item.<key>`, the value its catalogue entry holds. The rule of
thumb this ruleset follows throughout: **whoever's stat drives the number is
who it's scoped to.** Weapon damage flows attacker → victim, so the
attacker's stat is `@caster.str`/`@caster.dex` even though the `hp` resource
that actually changes belongs to the target. Rally's recovery is scaled off
the RECIPIENT's own toughness, so its `con` ref is `@target.con` — the same
whether you rally yourself or shout encouragement to an ally standing next
to you (target and caster happen to be the same actor for a self-cast, but
the expression is written from the recipient's point of view either way).
Thresholds (`bloodied`/`dying`) stay bare, unscoped refs — they're a
single-actor position (the resource's own owner).

## Abilities

Below, `dice` stands for `(@item.damage_dice)d(@item.damage_die)`, the
damage dice of the weapon the attack is made with.

- **Goblin Scimitar** — `melee-delivery(@item.reach)` +
  `weapon-attack-roll(dex, @item.proficiency, ac)` + `weapon-damage(dice +
  2)`: a goblin's melee basic attack, made with a `melee_weapon` it
  wields. With its scimitar it reaches 1 square and, on a hit, deals
  `1d6 + 2` damage (the `+2` is the goblin's own baked-in damage bonus, not
  a stat and not its scimitar's — goblins don't carry a damage-relevant
  `str`/`dex` bonus here).
- **Goblin Shortbow** — `ranged-delivery(@item.range, 1)` +
  `weapon-attack-roll(dex, @item.proficiency, ac)` + `weapon-damage(dice)`:
  a goblin's ranged basic attack, made with a `ranged_weapon` it wields.
  With its shortbow it reaches 10 squares and, on a hit, deals flat `1d8`
  damage.
- **Longsword Strike** — `melee-delivery(@item.reach)` +
  `weapon-attack-roll(str, @item.proficiency, ac)` + `weapon-damage(dice +
  @caster.str)`: the fighter's melee basic attack, made with a
  `melee_weapon` it wields. With its longsword it rolls `+ 3` to hit,
  reaches 1 square and, on a hit, deals `1d8` plus the fighter's OWN `str`
  modifier.
- **Crossbow Shot** — `ranged-delivery(@item.range, 1)` +
  `weapon-attack-roll(dex, @item.proficiency, ac)` + `weapon-damage(dice)`:
  the fighter's ranged basic attack, made with a `ranged_weapon` it
  wields. With its crossbow it reaches 15 squares and, on a hit, deals flat
  `1d8` damage.
- **Hunter's Flurry** — `ranged-delivery(@item.range, 2)` +
  `weapon-attack-roll(dex, @item.proficiency, ac)` + `weapon-damage(dice +
  @caster.dex)` + `graze-damage(dice + @caster.dex)`: the fighter's one
  encounter power (costs 1 `flurry_uses`), made with a `ranged_weapon` it
  wields, up to two simultaneous targets within that weapon's range, 15
  squares with its crossbow. On a hit, the weapon's dice `+ dex` damage
  (`1d8 + dex` with the crossbow); on a MISS, still `half` of it — the
  damage die is rolled and recorded even on a miss (every roll an ability
  makes is recorded on `AbilityUsed`, hit or miss — the platform's
  testimony contract).
- **Staggering Blow** — `melee-delivery(@item.reach)` +
  `weapon-attack-roll(str, @item.proficiency, fort)` +
  `weapon-damage(dice + @caster.str)` + `condition-rider(dazed)`: the
  fighter's melee attack against Fortitude instead of AC, made with a
  `melee_weapon` it wields. On a hit, the weapon's dice `+ str` damage
  (`1d8 + str` with its longsword) AND applies `dazed` directly — the daze
  is the attack's own effect, independent of whatever the
  `bloodied`/`dying` thresholds do to that same hit's damage.
- **Rally** — `melee-delivery(1)` + `recovery(1d6 + @target.con)`: a
  non-attack power (range 1, self or an adjacent creature); no attack roll, no
  hit/miss. Unconditionally heals `1d6` plus the recipient's own `con`
  modifier. Not a healing-surge system — just morale recovery that can
  push a bloodied or dying creature back over those thresholds, removing
  the condition automatically.

### Whom an ability may be aimed at

This ruleset sorts aim by team (`aim_by_team` in `ruleset.json`), so every
ability states `aim_at`: the relations it may be aimed at, by how the
target's team stands to the team of the one using it. `own_team` is the
user itself and anyone on its team; `allied`, `neutral` and `enemy` are
anyone on another team, as the two teams stand. `get_ruleset` answers the
list as each ability's `aimAt`.

- Every attack above may be aimed at `enemy` and `neutral`.
- **Rally** may be aimed at `own_team` and `allied`.

A DM's or an agent's use at any other target is refused, and the refusal
says how the two stand. So is one at another creature while either is on no
team: put it on one with `set_actor_team` first. To have a charmed fighter
strike a friend, put the fighter on a team made for it (`add_team`) that is
enemy to its friends' team. Moving it onto a team other creatures are on
shows its player which creatures in sight are on that team.

A player's use is judged only by whether its target is on the acting
creature's own team, since a player is told of no other team, and its
refusal names no creature and no team. An attack at anyone outside the own
team goes through, and whether that creature was fair game is yours to rule
at the table.

## A worked example

The fighter (`str: 4`) swings `longsword-strike` with its longsword
(`"referenceId": "longsword"`, a proficiency bonus of 3) at the goblin
cutter (`base_ac: 13` and leather armor worn, so an Armor Class of 15;
`hp: 8/8`). `weapon-attack-roll`'s roll is
`1d20 + @caster.str + (@item.proficiency)`; suppose it comes up 9 (total 16,
a hit against 15). The batch: `AbilityUsed` (testimony, carrying both the
attack roll and `weapon-damage`'s
`0 - ((@item.damage_dice)d(@item.damage_die) + @caster.str)` damage roll,
each recorded as written, `@item` keys and all, with the total it came to —
the parentheses around `(@item.proficiency)` and around the damage
expression are the composition splice: an `int`- or `expr`-kind param
binding always splices in as a parenthesized subtree, the format's hygiene
guarantee — see the compiled-form goldens under `goldens/compiled/` for
exactly what each ability flattens to), a `ResourceChanged` lowering the
goblin's `hp`, and — if that hit brought the goblin to or below half hp — a
`ConditionApplied` for `bloodied`, fired automatically by the `hp`
resource's own threshold, not by the ability itself.

## Suggested turn flow

This slice has no initiative/turn engine (platform non-goal) — the DM
narrates turn order and calls `use_ability` for whichever token acts next:

1. Goblins open with their basic attacks (`goblin-scimitar` if adjacent,
   `goblin-shortbow` at range).
2. The fighter answers with `longsword-strike` in melee or `crossbow-shot`
   at range; save `hunters-flurry` for when both goblins stand within the
   crossbow's 15 squares of the fighter (it's the one power that can hit
   both at once).
3. `staggering-blow` is a good opener against a dangerous single target —
   the `dazed` condition buys the party a round.
4. If the fighter (or an ally) drops toward `bloodied` or `dying`, `rally`
   can pull them back — narrate it as a shout of encouragement, a
   second wind, whatever fits the table.
5. Thresholds fire on their own — the DM never needs to manually apply or
   remove `bloodied`/`dying`; the engine does it every time `hp` changes.
   `dazed` (and any other narrated condition) IS the DM's job to clear with
   `remove_condition` once the effect has run its course.

## Reference statblocks

Each JSON block below is the `actor` argument to pass to `add_actor` but
for its `teamId`, which you add — copy the rest verbatim, wire field for
wire field, INCLUDING `kind`.

`add_actor`'s wire schema holds `actorId`/`kind`/`teamId`/`name`/
`attributes`/`resources`/`references` (plus the opaque `moduleId`/
`moduleData` pair this slice doesn't use). Some of those fields are not
optional in the way the rest are:

- **`actorId` and `kind` are REQUIRED.** `kind` is `ACTOR_KIND_PARTY_MEMBER`
  for a player's character and `ACTOR_KIND_NON_PARTY` for every monster, NPC
  and creature the party must DISCOVER by seeing it. There is no default;
  omitting it is refused outright, because an unstated kind cannot be told
  from a deliberate one. It decides whether the whole party is told the
  actor exists, so getting it wrong on a monster spoils the ambush.
- **`teamId` is REQUIRED, and no statblock below sets it.** It is the id of
  a team THIS campaign holds, and a team belongs to a campaign, not to this
  ruleset: `get_state` lists them under `Teams`, `add_team` adds one, and
  `load_adventure` adds the adventure's own. An `add_actor` that names no
  team, or one the campaign does not hold, is refused. `set_actor_team`
  moves a creature to another team afterwards.
- **`controllerId` and `controllerIds` exist on the wire but you must NOT
  set them.** A request that does is REFUSED whatever else it contains.
  Control is conferred afterwards by `grant_actor_control` — add first, then
  grant, two calls, always.

There is NO `x`/`y` field, and the MCP layer rejects unknown fields
outright (`mcp: invalid arguments for add_actor: ...`). Positioning is a
SEPARATE call, `place_token`, made AFTER `add_actor` — see "Combat setup
sequence" below. The actor's abilities are its `references` in `powers`,
each naming its ability by its id in this ruleset as its `entryId`, the
reference's id the ability's id; `use_ability` reads only those, and with
this ruleset served a reference in `powers` naming an id under which it
holds no ability refuses the whole command.

(The statblocks below carried no `kind` from 2026-07-26, when they were
written (`298f677`), until 2026-09-02. `kind` became mandatory at `8f130c8`
on 2026-08-24, so every `add_actor` in this runbook was refused for the nine
days between those two dates.)

Armor Class is computed from `base_ac` and the armor a statblock holds in
`worn` (see "Armor Class" above), so each statblock below sets `base_ac`
and none sets `ac`: an `add_actor` that sets it is refused. Read a
creature's totals with `get_derived_values`.
`base_ac`/`fort`/`ref`/`will` are numbers, so they live directly IN the
`attributes` map, alongside `str`/`dex`/`con` — there is no separate
defenses object. A creature's maximum hit points are its `hp` resource's
`max` and nothing else.

### Goblin cutter

```json
{
  "actorId": "act-cutter",
  "kind": "ACTOR_KIND_NON_PARTY",
  "name": "Goblin Cutter",
  "attributes": {"str": 1, "dex": 3, "con": 1,
                 "base_ac": 13, "fort": 12, "ref": 14, "will": 11},
  "resources": {"hp": {"current": 8, "max": 8}},
  "references": {"scimitar": {"entryId": "scimitar", "place": "wielded"},
                 "leather-armor": {"entryId": "leather-armor", "place": "worn"},
                 "goblin-scimitar": {"entryId": "goblin-scimitar", "place": "powers"}}
}
```

**Ability lists:** the statblock's `references` hold goblin-scimitar in
`powers`; `use_ability` refuses it any ability its sheet does not hold by
reference in `powers`, whoever calls it.

### Goblin archer

```json
{
  "actorId": "act-archer",
  "kind": "ACTOR_KIND_NON_PARTY",
  "name": "Goblin Archer",
  "attributes": {"str": 0, "dex": 4, "con": 1,
                 "base_ac": 12, "fort": 11, "ref": 15, "will": 11},
  "resources": {"hp": {"current": 6, "max": 6}},
  "references": {"shortbow": {"entryId": "shortbow", "place": "wielded"},
                 "leather-armor": {"entryId": "leather-armor", "place": "worn"},
                 "scimitar": {"entryId": "scimitar", "place": "wielded"},
                 "goblin-scimitar": {"entryId": "goblin-scimitar", "place": "powers"},
                 "goblin-shortbow": {"entryId": "goblin-shortbow", "place": "powers"}}
}
```

**Ability lists:** the statblock holds goblin-scimitar and goblin-shortbow
by reference in `powers`; `use_ability` refuses it any other. It wields its
shortbow and its scimitar, so it makes `goblin-shortbow` through
`shortbow` and `goblin-scimitar` through `scimitar`.

### Human fighter

```json
{
  "actorId": "act-fighter",
  "kind": "ACTOR_KIND_PARTY_MEMBER",
  "name": "Human Fighter",
  "attributes": {"str": 4, "dex": 2, "con": 3,
                 "base_ac": 11, "fort": 15, "ref": 13, "will": 12},
  "resources": {"hp": {"current": 28, "max": 28},
                "flurry_uses": {"current": 1, "max": 1}},
  "references": {"longsword": {"entryId": "longsword", "place": "wielded"},
                 "chainmail": {"entryId": "chainmail", "place": "worn"},
                 "crossbow": {"entryId": "crossbow", "place": "wielded"},
                 "crossbow-shot": {"entryId": "crossbow-shot", "place": "powers"},
                 "hunters-flurry": {"entryId": "hunters-flurry", "place": "powers"},
                 "longsword-strike": {"entryId": "longsword-strike", "place": "powers"},
                 "rally": {"entryId": "rally", "place": "powers"},
                 "staggering-blow": {"entryId": "staggering-blow", "place": "powers"}}
}
```

**Ability lists:** the statblock holds crossbow-shot, hunters-flurry,
longsword-strike, rally and staggering-blow by reference in `powers`;
`use_ability` refuses it any other. It wields its longsword and its
crossbow: `longsword-strike` and `staggering-blow` go through `longsword`,
`crossbow-shot` and `hunters-flurry` through `crossbow`, and `rally` through
none. The `flurry_uses` **resource** is what `hunters-flurry` actually
spends, and a sheet holds it exactly while it holds `hunters-flurry` by
reference in `powers`: `add_actor` refuses a sheet holding either without
the other. The Human Fighter above is the only statblock in this guide that
needs it; neither goblin statblock carries `flurry_uses`.

## Combat setup sequence

`use_ability` hard-requires a placed token for the caster AND for every
target — range resolution reads token positions, and an actor with no
token anywhere fails outright (`rules: resolve: actor "..." has no token
placed (cannot determine range)`). The wire order that gets every
combatant to a usable state, every time:

1. `load_map` — once, for the encounter map. You do not build a place; you
   bring one in. A map is a FILE the campaign already holds under its
   `maps/`, named by its own id. Every scene comes from a FILE now, by one
   of exactly TWO commands in your tool list: `load_map` brings in a
   standalone map, and `load_adventure` brings in a whole adventure
   including its own scenes. This sequence uses `load_map`, because it wants
   a room and nothing else. (`create_scene` left the platform on 2026-09-02:
   authoring terrain is iterative work and a one-shot command could not
   edit what it made.) If `load_map` answers "unknown map", the file is not
   installed yet — that is an act outside the platform, not another call.
2. `add_team` — once per side, unless the campaign holds the team
   already. Each team after the first states how it stands toward every
   team held: `STANCE_ENEMY`, `STANCE_NEUTRAL` or `STANCE_ALLIED`.
3. `add_actor` — once per combatant, using the statblocks above with the
   `teamId` of its side.
4. `place_token` — once per combatant, in that scene, at a starting
   position. Positioning happens HERE, not in `add_actor` (which has no
   `x`/`y` field — see "Reference statblocks" above).
5. THEN, and only then, `use_ability` — call it before every combatant has
   a placed token and the very first attack fails with "no token placed".

Range is Chebyshev distance between the two tokens (diagonals cost the same
as orthogonal moves — a king's-move metric), checked against the ability's
range, which for an attack is that of the weapon it is made with: a melee
weapon's `reach` or a ranged weapon's `range`. This slice's weapons: the
longsword and the scimitar reach 1 square, the shortbow 10 and the crossbow
15, so the fighter's `crossbow-shot` and `hunters-flurry`, made with its
crossbow, reach 15 and the archer's `goblin-shortbow` 10; `rally` reaches 1
of its own. Place the goblins within melee/shortbow reach of the fighter
(both within 15 squares of it, the crossbow's range, if you want
`hunters-flurry` to catch both at once) — not out past crossbow range, or
even the fighter's opening melee attack will be out of range.

## Wire quick reference

Every argument shape below is copied field-for-field from
`cmd/vtt/tools.json` — the MCP layer rejects unknown fields outright, so a
guessed shape is a wasted round trip, not a warning. Required fields are
exactly what the schema marks required, not inferred from what "feels"
required.

### load_map

`mapId` — the only field, and it is the map file's own id:

```json
{"mapId": "scn-goblin-fight"}
```

The scene it creates takes that same id, so `place_token`'s `sceneId` below
is the id you loaded. This repository ships `scn-goblin-fight` (a 31x3
forest trail) under `scenarios/maps/`; a campaign started elsewhere needs
its own map file installed under `<campaign>/maps/<id>.json` first.

### add_actor

Already documented — see "Reference statblocks" above; each JSON block
there is the `actor` argument but for its `teamId`, which you add.

### place_token

`tokenId`/`sceneId`/`actorId`/`position` — all four required. `tokenId` is
never minted for you: always supply your own chosen id explicitly
(omitting it is a rejected call, not an auto-generated one):

```json
{"tokenId": "tok-cutter", "sceneId": "scn-goblin-fight", "actorId": "act-cutter", "position": {"x": 1, "y": 0}}
```

### move_token

`tokenId`/`to` required, `to` holding `{x, y}`; `reason` is an optional
string. The field is `to`, NOT `position` — `place_token` and `move_token`
name the same `{x, y}` shape differently, and the wrong key is a rejected
call, not a hint at the right one:

```json
{"tokenId": "tok-archer", "to": {"x": 30, "y": 0}}
```

### use_ability

`actorId`/`abilityId`/`targetIds` all required; `targetIds` is always an
array, even for a single target or a self-cast (`rally` on the caster is
still `"targetIds": ["act-fighter"]`, not a bare string). `referenceId` is
optional in the schema and an attack needs it: the reference to the weapon
it is made with (see "Attacking with a weapon" above); leave it out for
`rally`:

```json
{"actorId": "act-fighter", "abilityId": "longsword-strike", "referenceId": "longsword", "targetIds": ["act-cutter"]}
```

### remove_condition

`actorId`/`conditionId` both required:

```json
{"actorId": "act-archer", "conditionId": "dazed"}
```

### get_state

No arguments at all — call it with an empty object:

```json
{}
```

### get_events_since

`afterSequence` required, `limit` optional (default 50, max 200 — values
above 200 are clamped, not rejected). Both are plain JSON numbers — see
"Reading the event log" below for why that matters when the value you're
passing came from a `use_ability` result:

```json
{"afterSequence": 12, "limit": 50}
```

## Reading the event log

A fresh connection — including the one every `vtt mcp` process opens on
launch — replays this campaign's ENTIRE event log from sequence 0, not
from "now," and does not block your first tool call while it catches up.
Read `get_state`/`get_events_since` right after connecting and you can
race that replay: the response is honest about how far THIS connection
has folded (`get_state`'s top-level `headSequence`), not a claim that
nothing more recent exists elsewhere. If `headSequence` looks behind what
you expect, wait and re-read — do not treat a low `headSequence` as
"nothing has happened yet."

`use_ability`'s own result carries a `sequence` too — the new batch's
FIRST event, but as a protojson STRING (`"sequence": "42"`), not the plain
number `get_events_since`'s `afterSequence` argument wants; convert it
before you pass it on. And because `afterSequence` is exclusive
(strictly-greater-than, not "starting at"), passing that sequence value
straight through SKIPS the batch's own first event — call
`get_events_since` with `afterSequence` one LESS than the returned
sequence to read the batch from its true start. Expect the whole batch
back together (the default `limit` of 50 comfortably covers a single
ability's handful of events): the testimony event first (`AbilityUsed`,
carrying the rolls), then its `ResourceChanged`/`ConditionApplied`
effects — the same order "A worked example" above walks through.

## Demo runbook

To run this ruleset live:

1. Start a fresh campaign server pointed at this ruleset, and give the
   campaign the encounter map the setup sequence loads. A campaign is a
   DIRECTORY that owns its maps, and installing one is a filesystem act
   outside the platform — the server finds it whether it was there at boot
   or appeared afterwards:
   ```
   mkdir -p <fresh>/maps
   cp scenarios/maps/scn-goblin-fight.json <fresh>/maps/
   vtt serve --campaign <fresh> --addr :8443 --ruleset rulesets/dnd45e-minimal
   ```
2. Invite the DMing agent — `--campaign` must be the exact SAME directory
   `serve` opened in step 1 (`<fresh>` above), because that is where the
   invite is written and where `serve` will look for it; `--name` is any
   label for this participant:
   ```
   vtt invite --campaign <fresh> --name claude-dm --role agent
   ```
   This prints the token exactly once — capture it now, it cannot be
   recovered later:
   ```
   participant id: <id>
   token (shown once — store it now, it cannot be recovered): <token>
   ```
3. In the SAME shell you are about to launch Claude Code from, capture
   that token into the environment without it ever landing in shell
   history:
   ```
   read -s VTT_TOKEN && export VTT_TOKEN
   ```
   (prompts silently, nothing echoed, nothing to scroll back through — or
   set `HISTIGNORE='export VTT_TOKEN=*'` first if you'd rather type it
   directly). Do this BEFORE opening Claude Code: a subprocess only
   inherits the environment of the shell it was launched from, and `vtt
   mcp` reads `VTT_TOKEN` from its own process environment
   (`resolveMCPToken`'s env fallback; see also the top-level README's
   "Claude Code" section) — no token value is ever written to `.mcp.json`
   itself.
4. Point the agent's `.mcp.json` at the running gateway AND this ruleset:
   ```json
   {
     "mcpServers": {
       "vtt": {
         "command": "vtt",
         "args": ["mcp", "--server", "ws://localhost:8443/ws", "--ruleset", "rulesets/dnd45e-minimal"]
       }
     }
   }
   ```
   `--server` must match the `--addr` `serve` used in step 1; `--ruleset`
   is what makes `get_ruleset_guide` serve this document.
5. Open Claude Code from that SAME shell (so the subprocess inherits
   `VTT_TOKEN`) with this repo's `.mcp.json` in scope.
6. Suggested opening prompt for the DMing agent:
   > Read the ruleset guide with `get_ruleset_guide`. Then follow the
   > "Combat setup sequence" it describes: `load_map`, then `add_team` for
   > each side, then `add_actor` for the fighter and two goblins from the
   > reference statblocks, each with its side's `teamId`, then
   > `place_token` for all three — positioned so the goblins start within
   > the fighter's melee/shortbow range, not out at crossbow range. Only
   > once every combatant has a placed token, run the fight turn by turn
   > with `use_ability`, naming, as its `referenceId`, the reference to the
   > weapon each attack is made with, narrating each roll's outcome,
   > applying `staggering-blow`'s `dazed` narratively when it lands, and
   > calling `remove_condition` when a narrated effect ends. Remember: the
   > engine never stops a dying or dazed actor from acting — that
   > enforcement is entirely yours as narrator. Let the automatic
   > `bloodied`/`dying` thresholds speak for themselves in your narration.

Patrik watches the fight live; his acceptance of the session is the merge
gate for this ruleset.
