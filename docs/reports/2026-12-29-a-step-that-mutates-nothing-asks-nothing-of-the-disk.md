# Report: a step that mutates nothing asks nothing of the disk

Ticket:
`docs/superpowers/specs/2026-12-29-a-step-that-mutates-nothing-asks-nothing-of-the-disk-design.md`.
Plan:
`docs/superpowers/plans/2026-12-29-a-step-that-mutates-nothing-asks-nothing-of-the-disk.md`.
The ticket's one code commit is `b80e33e`, and every name below is as it
stands there.

MapTool was looked at first (CLAUDE.md rule 9): `~/dev/RPTool` runs no
mutation testing, so there was nothing to borrow; the ticket records it.

## Done looks like

1. `[x]` A run over changed lines that holds no changed line, started under
   `MIN_FREE_BYTES`, passes and prints no line about the disk.
   `test_a_step_that_mutates_nothing_asks_nothing_of_the_disk` in
   `tools/check_mutation_test.py`, seen red before `_room` existed.
2. `[x]` The same step between the floor and `CACHE_WARN_FREE_BYTES` prints
   no warning. The same test. In the `task check` on `b80e33e`, which was
   green, the step printed its "nothing was mutated" line and no line about
   the disk, on a volume with less free space than the warning mark; the
   gate runs of the ticket before this one printed the warning from the same
   step at about the same free space.
3. `[x]` The same step does not read the free space. The same test, with
   `_free` replaced by a function that raises.
4. `[x]` A run that holds a changed line is still refused under
   `MIN_FREE_BYTES` and still warned under `CACHE_WARN_FREE_BYTES`, and the
   whole run under its own floor.
   `test_a_whole_run_needs_more_room_than_a_run_over_changed_lines` and
   `test_a_step_that_mutates_a_line_is_held_to_the_disk`.
5. `[x]` A step that mutates nothing still fails on an entry the tree
   refutes, and still names its commit.
   `test_a_step_that_mutates_nothing_and_fails_still_names_its_commit`.

## What the rule became

| Rule | Requirement |
|---|---|
| The run over changed lines, where no gated package holds a changed line, neither fails nor warns for free disk, and does not read it | VTT-1387 |

The sort refused nothing: the ticket states one rule.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| The rule as the ticket first worded it: "a step that starts no mutation run" | Worded as the run over changed lines where no gated package holds a changed line | A run refused by the floor also starts no mutation run, so the first wording was false of the very refusal it leaves in place. The reading review of `b80e33e` found it before the row landed. |
| The ticket's fourth item named `test_the_disk_floor_refuses_before_any_run` as its second observation | It names `test_a_step_that_mutates_a_line_is_held_to_the_disk`, written with the change | The new test holds both the refusal and the warning; the older one holds only the refusal. |

## Deliberate breaks

Each was undone by its inverse edit.

- `_room` called for every step:
  `test_a_step_that_mutates_nothing_asks_nothing_of_the_disk` went red in
  each of its three cases.
- `_room` never called:
  `test_a_step_that_mutates_a_line_is_held_to_the_disk` went red, and with
  it the tests of the floor and of the warning that were there before.

## QA adjudications

An agent that saw neither the source, the tests nor the diff derived tests
from VTT-1387 as first worded and the specification's text. All passed; they are the three
`Disk…Test` classes in `tools/check_mutation_qa_test.py`.

- "Names the commit" read as the abbreviated hash: as built, no change.
- "Says in one line that nothing was mutated", while the step prints the
  whole run's stamp line after it: no defect; the stamp line is VTT-1384's
  and says nothing of what was mutated.
- "Under the floor" read as strictly under: as built.
- A whole run needs a git work tree before it reaches the disk check: as
  built, and the brief was wrong to leave it out.

## What could not be established

Nothing was left unsettled.

## Deliberately left out

- A whole run handed an empty list of packages now also passes the disk
  check by and goes on to write a passing stamp. Nothing reaches it: `main`
  hands `run` no list, and `PACKAGES` is a literal. It was found by the
  reading review and left as it is.
- Both floors, the warning mark and the volumes they are read on are
  unchanged.
- The report of the ticket before this one says the floor is not skipped
  when the step mutates nothing. That was true of its tree and it is not
  revised.
