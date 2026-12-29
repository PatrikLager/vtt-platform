# SPEC-033: The Go mutation gate judges what a branch changed

## Status

Accepted. Implemented by `tools/check-mutation.py` (`changed_lines`,
`invocation`, `off_scope`, `run`, `run_lock`, `run_in_private_cache`,
`tree_state`, `write_stamp`, `last_whole_run`, `main`), by `added_lines` of
`tools/check-new-prose.py`, and by `Taskfile.yml`'s `check:mutation`, a step
of `task check`, and `check:mutation:full`, which is not one; pinned by
`tools/check_mutation_test.py`, and by QA's `tools/check_mutation_qa_test.py`,
derived from the ticket, the requirement rows and the plan's decisions.

This record replaces ADR-010's decision 5, the owner's ruling of 2026-07-28
that every `task check` mutates every gated package whole.

## Principles served

The blueprint covers the product alone (`CLAUDE.md`, "Where the blueprint
is"), so no principle of it is named here. The one this record would serve is
not the product's: a gate says what it measured and what it did not.

## How it works

**The gate has two runs, and its command line names one** (VTT-1386).
`check-mutation.py changed <entries>` is the run over a branch's changed
lines, and `check:mutation` starts it. `check-mutation.py whole <entries>` is
the whole run, and `check:mutation:full` starts it. A command line that names
neither is refused. No step of `task check` starts the whole run (VTT-1382):
it is run when the owner asks.

**The run over changed lines mutates only what the branch added or changed**
(VTT-1377). `changed_lines` reads `git diff` against the merge base with
`origin/main`, uncommitted changes to tracked files included, and keeps the
lines of Go in a gated package of `PACKAGES`, test files left out. A file
under a gated child package belongs to the child and not to its parent. A
moved or renamed file is every line of it: neither reading of the diff
detects a rename. A removed line is no line of the new file, so it is in no
scope.

**Only a package that holds a changed line is run.** For each one gremlins is
started in the package's own directory with `--diff origin/main`, and git is
told through the process's environment to answer relative to that directory,
with no context lines and no rename detection (`SCOPED_GIT_SETTINGS`).
gremlins runs the mutants on the changed lines that a test covers and
reports those on every unchanged line as skipped.

**The gate checks gremlins' scope against its own** (VTT-1379). A mutant
that ran on a line `changed_lines` did not answer, or was skipped on a line
it did, fails the run. A mutant on a changed line that no test covers is
reported not covered: it is not run, and it fails nothing here.

**A tree with no changed gated Go starts no mutation run** (VTT-1378). The
step says in one line that nothing was mutated and names the commit it
compared against. It spends no disk, so the free space is not read and
neither the floor nor the disk warning applies (VTT-1387). Every other check
that precedes a mutant still applies: the checks of package names and of
symlinks, and the reading and the static check of the entries. The step
passes if they do.

**Two things are refused before any mutant runs.** An untracked Go file in a
gated package that is no test file and that git does not ignore fails the
step by name (VTT-1380): git's diff does not hold it, and `git add -N` puts
it there. A base that does not resolve, or a diff git could not produce,
fails the step and is never read as nothing changed (VTT-1381).

**A survivor on a changed line is judged as in a whole run.** One that no
entry of `tools/mutation-equivalents.txt` claims fails the step and is
printed as an entry ready to paste (SPEC-020). An entry whose code stands on
a line the branch did not change is not matched against the run and excuses
nothing there. This run calls no entry stale, whichever line its code stands
on (VTT-1376). The static check of every entry against the tree runs in both
runs.

**The whole run mutates every package of `PACKAGES` whole.** It judges
survivors, timed-out mutants and stale entries as SPEC-020 says. It fails if
gremlins reports a mutant skipped (VTT-1383), since a whole run that skipped
one did not measure it.

**Each gremlins run compiles into a build cache of its own.**
`run_in_private_cache` makes the directory, fills it with what gremlins'
baseline compiles, and removes it when the package's run ends, whatever the
outcome. The directory is one per work tree under the temporary directory.
No verdict and no build cache is kept between runs: a package is measured
every time it is run.

**One run at a time in a work tree.** A run that starts gremlins holds a lock
beside that directory from before its first package to its end, and a second
run in the same work tree is refused and removes nothing. A step that mutates
nothing takes no lock.

**Each run has a disk floor, and the whole run's is higher.** Under
`MIN_FREE_BYTES` a run over changed lines that holds a changed line starts
nothing; under `WHOLE_RUN_MIN_FREE_BYTES` the whole run starts nothing. The
refusal names the free space and the floor. Under `CACHE_WARN_FREE_BYTES` a
run that starts prints a warning and goes on.

**The whole run leaves a stamp, and `task check` reads it** (VTT-1384). A
whole run that measured every package writes `reports/mutation-whole-run.json`
under the work tree: the commit checked out when it began, whether the tree
equalled that commit, untracked files under a `__pycache__` directory aside,
and whether the run passed. It is written when the run ends red too. A run
that was refused, or that did not measure every package, writes none
(VTT-1385). Where the run over changed lines reaches a verdict, it prints one
line from it: the commit the last whole run in this work tree measured, with
"on a tree with uncommitted changes" or "and failed" where the stamp says so;
or that no whole run has been made here; or that the stamp cannot be read. Its
verdict does not depend on which.

## Consequences

- A green `task check` says that no unadjudicated mutant survives on the
  lines the branch changed. It says nothing of the rest of the program
  beyond naming the commit the last whole run measured.
- What the whole run would find gathers between whole runs: a mutant on an
  unchanged line that a changed or removed test no longer kills, one kept
  alive by changed code it calls, and an entry gone stale.
- A branch that only removes lines mutates nothing.
- The base is `origin/main` as the clone last fetched it. When the branch
  stands on commits of main newer than that, the scope holds those commits'
  lines too, and can lack a line the branch changed back to what the stale
  base holds.
- The stamp is local to the work tree and ignored by git. A second work tree
  of the same clone, and a fresh clone, have made no whole run.
- A changed line whose mutant cannot terminate costs that mutant's deadline
  at every `task check` of the branch: the package's baseline times
  `TIMEOUT_COEFFICIENT`.
- The cap on timeouts (`MAX_TIMEOUT_FRACTION`) counts over the mutants that
  ran. In a run over changed lines those can be few, so a branch whose
  changed lines hold mostly mutants that cannot terminate fails the step,
  and no adjudication excuses it: an entry can claim a timed-out mutant but
  does not lower the count.
- A new Go file in a gated package that is no test file is added to git's
  index before `task check`, or the step refuses.
- Narrowing what either run judges, or lowering either floor, is a gate
  change and its own reviewed decision (`CLAUDE.md` rule 2).

## Requirements

VTT-1376, VTT-1377, VTT-1378, VTT-1379, VTT-1380, VTT-1381, VTT-1382,
VTT-1383, VTT-1384, VTT-1385, VTT-1386, VTT-1387.
