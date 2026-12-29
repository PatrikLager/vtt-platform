# Test Ruleset

A minimal ruleset fixture used to exercise the `internal/rules`
loader and interpreter in tests. Not a real game system.

## Procedures

- **strike-roll** (`attack_stat`: number) - rolls `1d20 + attack_stat`
  against `guard` and answers `hit` or `miss`.
- **strike-damage** (`power`: expr) - spends `power` points of the
  target's `pool_a`.
- **apply-guarded** / **remove-guarded** - apply and remove `guarded`.

## Abilities

- **Strike** — an at-will attack roll against `guard`; on hit, spends 1
  point of `pool_a`.
- **Guard Stance** — a limited-use ability (costs 1 `pool_a`) that applies
  the `guarded` condition.
- **Stand Down** — an at-will ability that removes `guarded`.

## Resources

- **pool_a** — defaults to `10 + brawn`; while non-zero, the actor is
  `guarded`.
