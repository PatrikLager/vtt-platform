# Plan: a step that mutates nothing asks nothing of the disk

Ticket:
`docs/superpowers/specs/2026-12-29-a-step-that-mutates-nothing-asks-nothing-of-the-disk-design.md`.

## Constraints

- CLAUDE.md rule 2: the change is the owner's ruling of 2026-12-29 and
  reaches no run that starts gremlins.
- CLAUDE.md rule 10 for the comments in `tools/check-mutation.py`.

## Decisions

- D1. The disk check moves out of `_run` into `_room`, and `_run` calls it
  only when `chosen_packages` answered a package. Forced by the ticket's
  third item: the free space is not to be read, so the guard stands before
  the reading and not around the two prints.
- D2. The test of the disk floor leaves
  `test_a_step_that_mutates_nothing_and_fails_still_names_its_commit`, which
  held the behaviour the ruling withdraws. Its refuted-entry half stays.

## Tasks

1. `test_a_step_that_mutates_nothing_asks_nothing_of_the_disk` and
   `test_a_step_that_mutates_a_line_is_held_to_the_disk` in
   `tools/check_mutation_test.py`, the first seen red.
2. `_room` in `tools/check-mutation.py`; both suites green; the guard broken
   both ways, each break seen red.
3. The requirement row, and `tools/mutation-scope.md`.
4. The implementation report, then SPEC-033.
