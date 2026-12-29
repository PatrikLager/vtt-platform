# Proving Grounds

A minimal ruleset fixture used to exercise how `internal/rules` loads an
ability's procedure and the procedures it calls. Not a real game system:
`vim`/`vigor`/`brace`/`focus` are generic invented vocabulary.

## Abilities

- **Quick Jab** - an at-will clash at reach 1: `1d20 + vim + 2` against
  `brace`. On a `connect`, the target's `focus` drops by
  `caster vigor + 3`.
- **Rally** - a limited-use ability (costs 1 `focus`) that raises the
  target's `focus` by 5.

## Resources

- **focus** - defaults to `10 + vim`; while non-zero, the actor is
  `winded`.
