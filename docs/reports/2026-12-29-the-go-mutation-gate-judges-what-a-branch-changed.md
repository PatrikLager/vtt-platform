# The Go mutation gate judges what a branch changed — report

Ticket: `docs/superpowers/specs/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed-design.md`.
Plan: `docs/superpowers/plans/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed.md`.
Branch `feat/diff-scoped-mutation-gate` from main `6641f11`. The work is two
commits. `ed62206` holds the ticket, the plan, the register rows and the
code. `0fb627f` holds what the whole run asked for: the stamp's reading of
the tree and the whole run's own disk floor. `0fb627f` is the last code
commit, and every code reference below is to it.

The owner's reason for the ticket, 2026-12-29: a gate that mutates the whole
program at every `task check` has a ceiling in disk and in hours, and both
were in sight. He chose that `task check` mutates what the branch changed and
that the whole program is mutated when he asks.

MapTool was read first (CLAUDE.md rule 9). `~/dev/RPTool` names no mutation
tool in its build files, so there was nothing to borrow; the ticket records
that.

## Done looks like

Numbered as the ticket numbers them.

1. `[x]` A branch that touches no gated Go starts no gremlins run, says so
   in one line with the commit it compared against, and passes.
   `test_a_branch_that_changed_no_gated_go_mutates_nothing` in
   `tools/check_mutation_test.py`. On the real tree: `task check` on
   `ed62206` printed "no line of gated, non-test Go was added or changed
   since 6641f11c6f8c, the merge base with origin/main, so nothing was
   mutated." and passed.
2. `[x]` Only mutants on lines the branch added or changed are judged,
   uncommitted changes included. `test_only_mutants_on_changed_lines_are_judged`.
   By hand: `float64(x + 1)` written as `float64(1 + x)` in `square` of
   `internal/sight/sight.go`, uncommitted, then `task check:mutation`. It
   ended in 42 seconds, of which the step's two self-test files take about
   25, with "1 package(s) hold lines changed since 6641f11c6f8c … zero
   unadjudicated survivors on those lines." In the whole run four of that
   package's mutants ran to their deadline.
3. `[x]` An unclaimed survivor on a changed line fails the step with the
   entry ready to paste. `test_an_unadjudicated_survivor_on_a_changed_line_fails`.
   By hand: `> 1` for `>= 2` in `stepWord` of `internal/rules/procedure.go`,
   then `task check:mutation`. Red in 78 seconds, naming
   `CONDITIONALS_BOUNDARY` on `if len(held) > 1 {` with the entry's header
   and its `code:` line. Undone by the inverse edit.
4. `[x]` An entry on a line the branch did not change does not fail the step
   and is not called stale.
   `test_an_entry_on_unchanged_code_is_not_called_stale`.
5. `[~]` A scoped run in which gremlins skipped a mutant on a changed line
   fails, which is what a scope that matched no file looks like.
   `test_a_scope_that_matched_no_file_is_not_a_clean_run`. The ticket's "no
   runnable mutant" is wider than that: a mutant on a changed line that no
   test covers is reported not covered, is not run, and fails nothing, in
   this run as in a whole one.
6. `[x]` An empty diff mutates nothing. `test_an_empty_diff_mutates_nothing`.
7. `[x]` The whole run is one named task and no step of `task check`.
   `test_task_check_starts_no_whole_run`. One whole run was made, on
   `ed62206`, through `task check:mutation:full`: every package of
   `PACKAGES`, zero unadjudicated survivors, no stale entry, in 2 hours 8
   minutes. Free space was 39 GiB before it, 22 GiB at its lowest and 41 GiB
   after it. "One package's worth at a time" holds: each package's build
   cache is removed when its run ends (`run_in_private_cache`), and nothing
   was left under the temporary directory afterwards.
8. `[~]` The ticket says "the last whole run on this machine". The stamp is
   `reports/mutation-whole-run.json` under the work tree, so the step says
   "in this work tree": a second work tree of the same clone has no stamp of
   the first one's run. `test_the_step_names_the_commit_the_last_whole_run_measured`,
   `test_no_stamp_says_no_whole_run_has_been_made_and_passes`. On the real
   tree: "no whole run has been made in this work tree." before the whole
   run, and its commit, `ed6220630823`, after.
9. `[~]` `CLAUDE.md`'s paragraph on the gate and `tools/mutation-scope.md`
   say what the two runs judge, in `ed62206`. SPEC-020 and SPEC-023 are
   moved by the specifications commit that follows this report, with a new
   specification for the two runs. Held by the reading reviews.

## What the rules became

| The ticket's rule | Became |
|---|---|
| `task check` mutates only lines of gated Go that differ from the merge base | VTT-1377 |
| An unclaimed survivor on such a line fails `task check` | VTT-1377, whose row holds the survivor's test too |
| An adjudication on an unchanged line is not judged | VTT-1376 |
| A scoped run that could not match its lines to mutants fails | VTT-1379 |
| A branch with no changed gated Go mutates nothing and says so | VTT-1378 |
| The whole run happens when the owner asks | VTT-1382 |
| Only the whole run calls an adjudication stale | VTT-1376, succeeding VTT-301, which is withdrawn |
| `task check` names the commit the last whole run measured | VTT-1384 |

The plan added rules, and each earned a row: an untracked Go file in a gated
package fails the step (VTT-1380), a base that does not resolve fails it
(VTT-1381), a whole run with a skipped mutant fails (VTT-1383), a refused or
incomplete whole run writes no stamp (VTT-1385), and the command line names
one of the two runs (VTT-1386).

## Deviations

| Intended | What happened | Why |
|---|---|---|
| The stamp is per machine (ticket item 8, D15) | It is per work tree, and the step says so | The file sits under the work tree's ignored `reports/`. A line saying "this machine" would have been false in a second work tree. |
| `clear_test_cache` stays (Task 6) | Deleted with its tests | Every gremlins run now compiles into a build cache of its own, so clearing the machine's test cache no longer reached what gremlins measures. |
| Git is given four settings (D2) | Five: `diff.renames` is false as well, and the step's own reading detects no rename | With renames on, a file moved into a gated package read as changed nowhere, and its lines could not pass the cross-check of VTT-1379. |
| One gremlins run at a time was assumed | A lock (`run_lock`) refuses a second run in the same work tree | Two runs would each remove the other's build cache, and gremlins scores the `go test` that then fails to build as a kill. |
| "Never fewer lines than the true base" (D4) | A stale `origin/main` can also hide a line | A line the branch changed back to what a stale `origin/main` holds reads as unchanged. Recorded in the plan under "Changed in review". |
| One code commit (D17) | Two | The whole run showed two things only it could show; see below. |
| The floor's constants rise together if the whole run needs it (D16) | The whole run got a floor of its own, `WHOLE_RUN_MIN_FREE_BYTES`; `MIN_FREE_BYTES` is unchanged | See below. |
| `added_lines` in `tools/check-new-prose.py` is used as it was | It passes `--no-color --text --no-textconv` and decodes with replacement | A coloured diff, a file marked `-diff` or a textconv filter each made the diff read as nothing changed; `--text` then made a changed binary file raise on decoding. |

### What the whole run asked for

The stamp said the tree had uncommitted changes when it had none.
`task check:mutation:full` runs the gate's two self-test files before the
whole run, python left `tools/__pycache__` untracked, and `tree_state` read
any line of `git status` as a difference. `tree_state` now passes over an
untracked file under a `__pycache__` directory and nothing else;
`test_the_bytecode_python_leaves_behind_is_no_uncommitted_change`. The stamp
written by the one whole run was written before that repair, so the step's
line in this work tree reads "on a tree with uncommitted changes" until the
next whole run. The tree was clean: `git status --short` was empty when the
run was started.

The whole run took about 17 GiB of free space at its lowest, and the floor
that lets a run start was 16 GiB. A whole run started just above the floor
could have filled the volume, which is the failure the floor exists for. The
plan's D16, which the owner signed, has the floor rise if the whole run
shows the need. It rose for the whole run alone, to 24 GiB:
`task check` runs gremlins over a branch's lines in one package at a time and
has shown no such cost, and raising its floor would refuse runs that have
room. `test_a_whole_run_needs_more_room_than_a_run_over_changed_lines`. The
figure is one run's, read from the volume's free space every half minute,
with nothing else of weight running.

## Measurements

All on the owner's machine, 2026-12-29.

| | |
|---|---|
| `task check`, whole, on `ed62206` | green in 21.5 minutes; free space 41 GiB before, 39 GiB after |
| `task check`, whole, on `0fb627f` | green in 21.5 minutes |
| The last `task check` before the ticket | about 2.5 hours; free space fell to 10 GiB |
| `task check:mutation:full` on `ed62206` | green in 2 hours 8 minutes; 39 GiB free before, 22 GiB at the lowest |
| Its adjudicated survivors | 33 across seven packages, every one claimed by an entry |
| Its mutants that ran to their deadline | 8: four in `internal/sight`, two in `internal/rules`, one each in `internal/perceive` and `internal/mcp` |
| The package's build cache, seen during it | 3.4 GiB while `internal/gateway` ran, 8.1 GiB while `internal/rules` ran |
| `internal/gateway`'s baseline, machine cache and private prewarmed cache | about 109 seconds under each |
| One changed line in `internal/gateway`, scoped by hand | 230 seconds |
| The prewarm of one package's cache | 10 to 14 seconds |
| One changed line in `internal/sight`, through `task check:mutation` | 42 seconds |
| The `stepWord` break, through `task check:mutation` | red in 78 seconds |

The verifier's runs of gremlins v0.6.0, which the plan's decisions stand on:
a run from the module root was rejected, because its baseline is every test
of the module and it walks ungated code; a run per package with `--diff`
skipped every mutant until git was told to answer relative to the package;
and at git's default context `newChanges` took the first of two nearby
changed lines and skipped the second.

One cost to know. A mutant that cannot terminate runs to its deadline, which
is the package's baseline times `TIMEOUT_COEFFICIENT`. In `internal/gateway`
that is about 54 minutes for one mutant, so a branch that changes a line
holding such a mutant there pays it at every `task check`.

## What `task check` no longer sees

Until the next whole run: a mutant on an unchanged line that a changed or
removed test stopped killing; a mutant on an unchanged line kept alive by
changed code it calls; an adjudication gone stale; and whatever a branch that
only removes lines left alive, since such a branch mutates nothing. The
ticket's "What this is NOT for" names the first two as the cost the owner
accepted.

## QA adjudications

One agent wrote its cases from the ticket, the plan's rules and the tool's
signatures, without the source or the tests. Four of its tests failed on
first run; the rest passed. Its cases are the last classes of
`tools/check_mutation_qa_test.py`.

- QA finding 1: spec ambiguity — `entry_faults`'s docstring said the entries
  are checked "before any mutation run", and QA read that as the run not
  starting — the code is right, a fault is printed and the packages are still
  measured — the docstring now says the faults are read from the tree alone,
  and the tests assert the fault and the measurement.
- QA finding 2: spec ambiguity — whether a whole run that ends red writes a
  stamp — it does, with `passed` false, by the owner's ruling on the plan's
  open point 4 — the test that expected none was removed and its companion
  made strict.
- QA finding 3: spec ambiguity — a stamp lacking a field — it cannot be
  read, and the step says so and passes — the docstring of `last_whole_run`
  says it, and the QA test was rewritten to that.

## What could not be established

- What a whole run takes of disk beyond the one sample. The lowest free
  space was read every half minute over the whole volume, in whole GiB.
- Which package the lowest point fell in. It came after `internal/rules`
  had started.
- Whether the scoped run's cap on timeouts ever fails a correct branch in
  practice. More than half of what ran timing out fails a package, and a
  changed line that holds only a loop counter, as four in `internal/sight`
  do, would meet it. The owner left the cap as it is (open point 1); the
  specification records the case.
- The client's stored mutation report is out of date, so `check:ts-mutation`
  judged nothing in the gate runs above. That is SPEC-023 working as written
  and no part of the ticket.

## Deliberately left out

- Mutating a package whole because its tests changed: the ticket's first
  non-goal, the owner's decision.
- `audit:mutation` is untouched (open point 6).
- The floor of `task check`'s own run is not lowered and not skipped when
  the step mutates nothing: a step with nothing to mutate is still refused
  under the floor, and still warned. Changing that narrows a gate, which is
  a decision of its own (CLAUDE.md rule 2); it is put to the owner.
- The older dated sections of `tools/mutation-scope.md` are kept as the
  history they are, and one of them still names the deleted
  `clear_test_cache`.
- `reports/mutation-skip-cache.json`, the deleted skip cache's file, may
  still lie in a work tree. It is ignored by git and read by nothing.
- A line of a binary file that holds a lone carriage return can be counted
  as more than one changed line. It adds lines to the scope and never
  removes one, and no gated package holds such a file: no code.
