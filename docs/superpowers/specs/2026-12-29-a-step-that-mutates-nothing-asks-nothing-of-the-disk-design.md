# A step that mutates nothing asks nothing of the disk

## The problem

`_run` in `tools/check-mutation.py` reads the free space and holds it to
`MIN_FREE_BYTES` before it reads the entries, and warns under
`CACHE_WARN_FREE_BYTES`. It does so also when `chosen_packages` answers no
package, which is every `task check` on a branch that changed no line of
gated, non-test Go. Such a step starts no gremlins run, copies no tree and
builds nothing, so it spends no disk; yet under the floor it fails, and under
the warning mark it prints at every run that the disk is "heading for" a
floor it cannot reach. A refusal that protects nothing is a red gate with no
defect behind it, and a warning printed at every run is one nobody reads the
day it matters.

MapTool is not a precedent here (CLAUDE.md rule 9): `~/dev/RPTool` runs no
mutation testing, so there is no design to borrow or to turn down.

The owner's ruling, 2026-12-29: the floor and the warning are passed over
when the step mutates nothing. This changes a gate, and is that reviewed
decision (CLAUDE.md rule 2). What the floor guards is a run that fills the
volume; where no run starts, nothing is given up.

## Done looks like

1. A run over changed lines that holds no changed line, started with less
   free space than `MIN_FREE_BYTES`, passes and prints no line about the
   disk. `test_a_step_that_mutates_nothing_asks_nothing_of_the_disk` in
   `tools/check_mutation_test.py`, which fails on today's tree.
2. The same step started between the floor and `CACHE_WARN_FREE_BYTES`
   prints no warning. The same test.
3. The same step does not read the free space at all. The same test, with
   `_free` replaced by a function that raises.
4. A run over changed lines that holds a changed line is still refused under
   `MIN_FREE_BYTES` and still warned under `CACHE_WARN_FREE_BYTES`, and the
   whole run under its own floor.
   `test_a_whole_run_needs_more_room_than_a_run_over_changed_lines`, green
   before and after, and `test_a_step_that_mutates_a_line_is_held_to_the_disk`,
   which pins it from the tree to the verdict.
5. A step that mutates nothing still fails on an entry the tree refutes, and
   still names its commit.
   `test_a_step_that_mutates_nothing_and_fails_still_names_its_commit`.

## Rules this puts on the system

- The Go mutation gate's run over changed lines, where no gated package
  holds a changed line, neither fails nor warns for free disk, and does not
  read it.

## What it touches

- `tools/check-mutation.py` (`_run`)
- `tools/check_mutation_test.py`
- `tools/check_mutation_qa_test.py`
- `tools/mutation-scope.md`
- `docs/requirements.md`

## Specifications this moves

- `docs/specifications/033-the-go-mutation-gate-judges-what-a-branch-changed.md`

## What could not be established

Nothing.
