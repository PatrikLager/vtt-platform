# The Go mutation gate judges what a branch changed

## The problem

`task check` runs `check:mutation`, and `run` in `tools/check-mutation.py`
hands every package in `PACKAGES` to gremlins whole: every mutant of every
line, each one a build of its own and a run of the package's tests. The one
thing that lets a package off is the skip cache (`package_fingerprint`,
`reusable_result`), which reuses a package's last passing verdict when no
file in the closure of its tests differs. That closure holds the generated
contract for every gated package but `internal/artlib` and
`internal/campaigncfg`, so a branch that adds one contract field has every
other package mutated again from its first line, and a branch that edits
`internal/rules` has every package whose tests import it mutated again too.

So what the gate costs follows the size of the program and not the size of
the work. It grows with every ticket, in hours and in disk, since each mutant
is a distinct binary in the Go build cache; the owner's ruling of 2026-12-29
is that a gate with that shape has a ceiling and is to stop having one.
`MIN_FREE_BYTES` and the figures in the refusal `run` prints were measured
when a whole run cost a fraction of what it costs now, so the floor no longer
keeps a run from starting that cannot finish.

The client's gate already has the other shape (SPEC-023): `task check` judges
a stored report and the whole run happens when the owner asks. SPEC-023's
last consequence says Go mutants are judged at every `task check`, which is
the sentence this work makes false.

MapTool is not a precedent here (CLAUDE.md rule 9): `~/dev/RPTool` runs no
mutation testing in any of its builds, so there is no design to borrow or to
turn down.

The owner's rulings, 2026-12-29:

1. `task check` mutates only the code a branch changed against `origin/main`.
2. The whole run is a command of its own, run when the owner asks for it.

## Done looks like

1. On a branch whose changes against `origin/main` touch no line of Go in a
   gated package, `check:mutation` starts no gremlins run, says in one line
   that nothing was mutated and against which commit it compared, and
   passes. Shown by a test in `tools/check_mutation_test.py` that does not
   exist yet, `test_a_branch_that_changed_no_gated_go_mutates_nothing`: it
   fails today, when the runner is called once per package.
2. On a branch that changes lines in one gated package, the only mutants the
   step judges sit on lines the branch added or changed, uncommitted changes
   included. Shown by `test_only_mutants_on_changed_lines_are_judged`, new,
   and by a run by hand recorded in the report: a one-line change to
   `internal/sight` ends in the time that package's tests take a few times
   over, where today it re-measures the package whole.
3. A mutant on a changed line that survives and that no entry of
   `tools/mutation-equivalents.txt` claims fails the step with the line
   `run` prints today, entry ready to paste. Shown by
   `test_an_unadjudicated_survivor_on_a_changed_line_fails`, new. The
   deliberate break: restore `> 1` for `>= 2` in `stepWord`'s `len(held)`
   comparison on a branch that touches that line and see the step go red.
4. An entry of `tools/mutation-equivalents.txt` whose code sits on a line the
   branch did not change does not fail the step and is not called stale.
   Shown by `test_an_entry_on_unchanged_code_is_not_called_stale`, new: it
   fails today by construction, since VTT-301 fails every entry that claims
   no mutant of the run.
5. A scoped run in which gremlins reports no runnable mutant for a package
   whose changed lines hold code it mutates fails, and does not pass as "no
   survivors". Shown by
   `test_a_scope_that_matched_no_file_is_not_a_clean_run`, new. This is a
   measured trap and not a guess: gremlins v0.6.0 run over one package
   directory with `--diff` skips every mutant, because the diff names files
   from the module root and the run names them from the package.
6. An empty diff mutates nothing. Shown by
   `test_an_empty_diff_mutates_nothing`, new: gremlins' own `IsChanged`
   answers true for every position when the diff is empty, so handing it one
   mutates the whole program.
7. The whole run is one named task, not a step of `task check`. It mutates
   every package in `PACKAGES` whole, judges survivors and stale entries
   exactly as `run` does today, and keeps its disk use to one package's
   worth at a time. Shown by a test over `Taskfile.yml` that the task exists
   and that `check`'s steps do not name it, and by one whole run recorded in
   the report with the free space it bottomed at.
8. `task check` says which commit the last whole run on this machine
   measured, or that there has been none, and passes either way. Shown by
   `test_the_step_names_the_commit_the_last_whole_run_measured`, new.
9. `CLAUDE.md`'s paragraph on the gate, SPEC-020, SPEC-023's last
   consequence and `tools/mutation-scope.md` say what the two runs judge.
   Held by the reading review.

## Rules this puts on the system

- `task check` mutates only lines of gated Go that differ from the merge
  base with `origin/main`.
- A survivor on such a line that no adjudication claims fails `task check`.
- In `task check`, an adjudication on a line the branch did not change is
  not judged at all: it excuses nothing and it is not stale.
- A scoped run that could not match its changed lines to mutants fails and
  never reads as clean.
- A branch with no changed gated Go mutates nothing and says so.
- The whole run happens when the owner asks and at no other time.
- Only the whole run calls an adjudication stale. This narrows VTT-301,
  which is false as worded once a scoped run exists; it is withdrawn and
  succeeded when the ids are allocated.
- `task check` names the commit the last whole run measured.

## What this is NOT for

- Mutating a package whole because its tests changed. A removed or weakened
  test can let a mutant on an untouched line live, and so can changed code
  an untouched line calls; both are seen at the next whole run and not
  before. That is the cost the owner accepted on 2026-12-29, and SPEC-023
  already states the same cost for the client.
- Any change to which packages are gated, to the mutators, to how a timeout
  counts or to how an adjudication is keyed (SPEC-020).
- A committed record of the whole run. The stamp is machine-local, as the
  skip cache is, for the reason written beside `SKIP_CACHE_PATH`.
- The client's gate.
- A new suite that tests the gate's own tests. New cases go in the two test
  files that exist.

## What it touches

In this order:

1. `tools/check-mutation.py`: `run`, `gremlins_args`, `default_runner`,
   `main`, the stale-entry pass, `MIN_FREE_BYTES` and the refusal's figures,
   the skip cache (`package_fingerprint`, `reusable_result`,
   `SKIP_CACHE_PATH`).
2. `tools/check_mutation_test.py` and `tools/check_mutation_qa_test.py`.
3. `Taskfile.yml`: `check:mutation`, and the new task for the whole run.
4. `tools/mutation-scope.md`, `CLAUDE.md` ("The gate").
5. `docs/requirements.md`.

## Specifications this moves

docs/specifications/020-a-mutation-adjudication-names-the-code-it-excuses.md
docs/specifications/023-the-clients-full-mutation-run-happens-when-the-owner-asks.md
New: what the Go mutation gate judges at `task check` and what the whole run judges

## What could not be established

- Whether gremlins, run once from the module root with `--diff`, picks each
  mutant's test target and its timeout baseline the way a run over one
  package does. A dry run from the root matched the changed files and listed
  mutants only in them; no mutant was executed that way. `gremlins_args`
  records that the pinned version's behaviour is to be re-verified, and
  `unresolvable_packages` records how a wrong test target scores every
  mutant killed.
- How exactly gremlins' `newChanges` bounds a changed region. It reads one
  range per diff fragment from the fragment's added-line count, so a
  fragment with unchanged lines between two additions may be read short or
  long. Whether the step computes the changed lines itself and only uses
  gremlins to run them is the plan's to decide.
- What the skip cache is for once `task check` is scoped: nothing, or the
  whole run only.
- How long and how much disk a whole run takes when the build cache is
  emptied between packages. Not measured.
