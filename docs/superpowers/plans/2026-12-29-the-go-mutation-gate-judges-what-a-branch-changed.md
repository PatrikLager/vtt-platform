# Plan: the Go mutation gate judges what a branch changed

- **Ticket:**
  `docs/superpowers/specs/2026-12-29-the-go-mutation-gate-judges-what-a-branch-changed-design.md`.
- **Base:** `6641f11`. **Branch:** `feat/diff-scoped-mutation-gate`, in the
  worktree `vtt-platform-visibility`.
- **Verdict:** passes with gaps, read by an agent that did not write the
  ticket, under the dev-cycle `verify-ticket` skill. The gaps are under
  "The verdict" and each is carried by a decision or a task below.
- **Run for this plan:** gremlins over `internal/campaigncfg` whole, scoped
  from the package's directory, and under a private build cache; scoped
  over `internal/rules` with `stepWord`'s comparison rewritten; scoped once
  from the module root. Each scratch edit was undone by its inverse and the
  two files hash as they did before.
- **Not run:** `task check`, a whole mutation run, `requirement-id`,
  Stryker, any package heavier than `internal/rules`, a scoped run of a
  mutant that cannot terminate.

## The verdict

| Check | Settled | Result |
|---|---|---|
| 1. Paths and symbols | by command | Every path exists. `run`, `gremlins_args`, `default_runner`, `main`, `package_fingerprint`, `reusable_result`, `SKIP_CACHE_PATH`, `MIN_FREE_BYTES` and `PACKAGES` each resolve in `tools/check-mutation.py`; `stepWord` and its `len(held) >= 2` in `internal/rules/procedure.go`; VTT-301 in the register. None of the seven tests the ticket names exists. |
| 2. Done is an observation | by command and reading | Items 1 to 8 each name a test or a run. By command: item 5's trap (a run over one package directory with `--diff` skips every mutant), item 6's (an empty diff leaves every mutant runnable) and item 3's break (the rewritten comparison leaves one boundary mutant alive) all reproduce. By reading: items 1, 4, 7 and 8 fail on today's tree. Item 9 is a reading by its own word. |
| 3. Rules are breakable | by reading | Each of the eight names one observation. "Not judged at all" is read in D8. |
| 4. Scope | by command | Gaps G1 to G4. |
| 5. Recorded decisions | by command and reading | The ticket names VTT-301 and SPEC-023's last consequence. It overturns one more without naming it: gap G5. |
| 6. Specifications moved | by command, then reading | The section is there, both paths resolve, one is `New:`. No other specification describes what this changes: SPEC-021's one sentence on the mutation gate stays true. |

| Gap | What it is | Carried by |
|---|---|---|
| G1 | VTT-301 is the client gate's row too. Its evidence names three tests of `tools/check_ts_mutation_test.py`, and its id stands in `tools/check-ts-mutation.py`, `tools/check_ts_mutation_test.py`, `tools/check_ts_mutation_qa_test.py` and SPEC-020. The ticket lists none of the three files and says the work is not for the client's gate. | D12, Task 0, Task 9 |
| G2 | The skip cache's `FINGERPRINT_SKIP_DIRS` is pointed at by comments in `tools/check-no-create-scene.py`, `tools/check-no-pack.py` and `tools/check-no-retraction.py`. | D10, Task 2 |
| G3 | `run_package`, `claims` and `clear_test_cache` change or are relied on, and the ticket's list holds none of them. `tools/check-new-prose.py` is read by the new code (D3). | Tasks 3 to 5 |
| G4 | `.github/workflows/ci.yml` gives a duration for `check:mutation` in a comment, and its checkout may hold no `origin/main`. | D4; no task, by the owner's standing ruling that nothing is designed around that workflow |
| G5 | ADR-010's decision 5, the owner's ruling of 2026-07-28 that the gate runs inside `task check` whatever it costs, and the `desc` of `check:mutation` that quotes it. The ruling of 2026-12-29 overturns it for every line a branch did not change. The ticket cites the new ruling and not the one it replaces. | Task 8 (the `desc`), Task 12 (the new specification says which ruling it replaces); the ADR is frozen and is not rewritten |
| G6 | The ticket's four unknowns. Two are settled here (D1, D2), one is decided (D10), one stays open until the whole run of Task 11. | as named |

Claims of the ticket that were checked and hold: the generated contract is
in the test closure of every gated package but `internal/artlib` and
`internal/campaigncfg` (`go list -deps -test`, per package); gremlins runs
`git diff --merge-base`, so uncommitted changes to tracked files count;
`~/dev/RPTool` names no mutation tool in its build files.

One claim is narrower than written. Item 2 says "uncommitted changes
included". An untracked file is not in `git diff`, staged with
`git add -N` it is: D5.

## What the gremlins runs showed

The figures go in the implementation report. What they establish:

- **From the module root, test targets resolve and verdicts match.** The
  same mutants got the same verdicts as in a run over their package,
  the surviving one included. `pkgName` walks up from the file for a
  directory named as the package clause, whatever directory the run
  started in.
- **From the module root, the baseline is the whole module's.**
  `scanPath` answers `./...` when the calling directory is the root, so
  the coverage run that sets every mutant's deadline is every test in the
  module: minutes, where a package's own is under a second to some tens of
  seconds. Each deadline is that times `TIMEOUT_COEFFICIENT`, so one mutant
  that cannot terminate costs hours, and the step pays the whole suite
  before its first mutant.
- **From the module root, every `.go` file is walked.** `cmd/vtt`,
  `internal/harness`, `internal/eventgen`, `tools/toolgen`,
  `tools/genmappack`, `contract/gen` and `contract-spike` were listed. A
  changed line in any of them would be mutated, two of them by the route
  `unresolvable_packages` exists to refuse.
- **From the package's own directory, with git told to answer relative to
  it, the scope matches and nothing else moves.** The calling directory,
  the baseline, the test target, the `--exclude-files` anchoring and the
  file names in the output are those of today's run.
- **`newChanges` is wrong at git's default context and exact at none.** Two
  changed lines a few lines apart come as one fragment; gremlins took the
  first and skipped the second. With no context lines every fragment is
  one run of added lines and the range is exact.
- **A cold private build cache inflates the baseline; a prewarmed one does
  not.** Measured on the lightest package only.

## Constraints that bind every task

- CLAUDE.md rule 2. This ticket is the reviewed decision; "What each run
  stops and keeps judging" below is its whole extent. No threshold, floor
  or exemption moves beyond that table.
- Rule 8 for every citation; rule 10 for every comment the work adds, in
  `tools/` as under `internal/`.
- Rule 9: answered in the ticket.
- No compatibility layer (the owner, 2026-11-28) and the old solution
  deleted first (2026-09-04): no flag, variable or default keeps the old
  invocation alive.
- No count or measurement in lasting prose (the owner): a constant's
  comment points at the report that holds its measurement.
- One source (the owner, 2026-09-23): D3.
- No new suite for the gate's tests: cases go in
  `tools/check_mutation_test.py` and `tools/check_mutation_qa_test.py`.
- The gate is never started while the tree is edited, and a scratch edit
  is undone by its inverse.
- `requirement-id` runs after sign-off and not before.
- A rewritten test keeps what it held; a deleted test is named with what
  it held (D10).
- Fault injection into these tools runs `python3 -B`
  (`tools/mutation-scope.md`, "A methodology trap worth keeping").

## What each run stops and keeps judging

| | `task check` (`check:mutation`) | the whole run |
|---|---|---|
| Mutants | on lines of gated Go that differ from the merge base with `origin/main` | every mutant of every package in `PACKAGES` |
| An unadjudicated survivor | fails | fails |
| A survivor whose line cannot be read (VTT-304) | fails | fails |
| The static check of every entry (VTT-302) | runs over every entry | runs over every entry |
| A stale entry | not looked for | fails |
| An entry on code the branch did not change | matched against nothing | matched |
| A run gremlins could not apply or restore, or whose summary does not add up | fails | fails |
| The majority-timeout cap | as today, over the mutants run (open point 1) | as today |
| `unresolvable_packages`, `dropped_symlinks`, the disk floor | as today | as today |
| A reused verdict | none | none |
| New | fails when the lines gremlins ran are not the lines the step computed; fails on an untracked gated Go file; fails when the base does not resolve | fails when gremlins skipped a mutant |

What `task check` no longer sees, and the whole run still does: a mutant
on an unchanged line that a changed test stopped killing, or that changed
code it calls keeps alive, and an entry gone stale.

## Decisions

- **D1. Scoped runs are per package, started in the package's own
  directory.** Not one run from the module root. Forced by the baseline
  and the walk measured above: a root run changes what a timeout means and
  mutates ungated code, and both are outside what the ticket may change.
  The scoped invocation is `gremlins_args`' with no path argument, plus
  `--diff origin/main`, with the process started in the package's
  directory.
- **D2. gremlins does the skipping, and git is told how to answer it.**
  The alternative, the tool judging only mutants on changed lines of a
  whole-package run, costs what today's run costs, since gremlins would
  still execute every mutant. gremlins' `git diff` cannot be given
  arguments, so the scoped runner sets them through git's
  `GIT_CONFIG_COUNT` environment: `diff.relative` true, `diff.context` 0,
  `diff.noprefix` and `diff.mnemonicPrefix` false, and removes
  `GIT_EXTERNAL_DIFF`. Forced by item 5's trap and by `newChanges`.
- **D3. The step computes the changed lines itself, through
  `added_lines` of `tools/check-new-prose.py`**, loaded as
  `tools/check-comments.py` loads it. Forced by item 1 (the step must know
  that nothing changed without starting gremlins), by item 6 (gremlins
  cannot be handed an empty diff) and by the one-source ruling: that
  function already carries the refusals a diff reader needs. A test holds
  that its `in_scope` admits a file of every package in `PACKAGES`, so a
  skip added there cannot narrow this gate unseen.
- **D4. The base is `origin/main`, spelled so.** Not `resolve_base`'s
  ladder, which prefers a local `main`: a local `main` ahead of
  `origin/main` would move the merge base past commits nobody mutated.
  Forced by the ruling's own words. The step does not fetch. A ref that
  does not resolve fails the step and names `git fetch origin main`; a
  stale one gives an older merge base and more mutants, never fewer.
- **D5. An untracked `.go` file under a gated package fails the step
  before any run**, naming the file and `git add -N`. Forced by gremlins:
  its diff cannot be made to hold a file git does not track, and a file
  the step counts and gremlins skips is D6's failure after the cost
  instead of before it. Open point 2.
- **D6. A scoped run is checked against the step's own lines.** gremlins
  prints every mutant with its status, the skipped ones too. A mutant
  that ran on a line the step did not compute, or was skipped on one it
  did, fails the step. This is item 5's check, and it is what an empty or
  unparsed diff inside gremlins, a `diff.external` in the developer's git
  configuration, and a tree edited between the step's reading and
  gremlins' all end as. A package is run only when its own non-test Go,
  its gated children's left out, holds a changed line; one whose changed
  lines hold nothing gremlins mutates passes with every mutant skipped.
- **D7. The changed lines and the package's source are read before
  gremlins starts**, as VTT-303 has the source read.
- **D8. "Not judged at all" means not matched against a run.** In the
  scoped run no entry is called stale, whichever line it is on, and
  entries of packages that were not run are not looked at by the match.
  The static check still runs over every entry: it reads the tree and no
  run, it is what catches a branch that adds a second copy of an
  adjudicated line, and VTT-302 and the entry's key are outside the
  ticket. Open point 3.
- **D9. One judge, two scopes.** `run` keeps its body and gains the
  scope as a parameter; with none it is the whole run. Forced by item 3
  ("the line `run` prints today") and item 7 ("exactly as `run` does
  today"): two functions would be two definitions of a survivor.
  `run_package` hands back every printed mutant with its status beside
  the survivors and the timeouts.
- **D10. The skip cache is deleted, for both runs.** `package_fingerprint`,
  `load_skip_cache`, `save_skip_cache`, `reusable_result`,
  `SKIP_CACHE_PATH`, `FINGERPRINT_SKIP_DIRS`, `VTT_MUTATION_NO_SKIP` and
  `SkipCacheTest`. Forced twice: a scoped run has no package verdict to
  store, and a whole run that reuses one did not measure the commit its
  stamp names. `SkipCacheTest` held the reuse and its refusals and nothing
  else; the two properties a reader might think it held are held
  elsewhere, a reused survivor facing its entry by
  `test_adjudicated_survivor_passes` and a failing run by
  `test_unadjudicated_survivor_fails`.
- **D11. Each gremlins run gets a build cache of its own, prewarmed and
  removed.** `GOCACHE` is set to a directory made under the temporary
  directory for that package, filled by compiling the package's tests
  without running them, and removed when the package is done, in a
  `finally`; a leftover from a killed run is removed at the next start.
  For the whole run this is item 7's "one package's worth at a time". For
  the scoped run it is not forced by the ticket: it is chosen because the
  deadline then no longer moves with what the machine's cache happened to
  hold, which `TIMEOUT_COEFFICIENT`'s own comment records as the cause of
  timeouts that came and went over identical code, and because the gate
  then adds nothing to the machine's cache. Task 1 measures it on a heavy
  package before anything is built on it.
- **D12. VTT-301's successor keeps the client's tests.** The row is
  withdrawn and succeeded at Task 0; the successor's evidence holds the
  three `check_ts_mutation_test.py` tests with the Go ones, and every
  `VTT-301` tag in the six files G1 names becomes the successor's. No
  line of the client's gate changes but those tags. Forced by G1 and by
  `check:requirements-chain`.
- **D13. The whole run refuses a skipped mutant.** gremlins binds its
  flags through viper, so a `GREMLINS_UNLEASH_DIFF` in the environment or
  a `.gremlins.yaml` up the tree would scope the whole run in silence.
  Forced by the hole `gremlins_args` already records for
  `--output-statuses`; it mattered less before a diff was in play.
- **D14. The command line names its run.** `check-mutation.py changed
  <equivalents-file>` and `check-mutation.py whole <equivalents-file>`;
  neither is a default. The whole run's task is `check:mutation:full`,
  as the client's is `check:ts-mutation:full`. `audit:mutation` is left
  as it stands (open point 6).
- **D15. The stamp.** `reports/mutation-whole-run.json`, under the
  ignored `reports/`, written whole through a temporary file and a rename
  when a whole run has measured every package: the commit checked out
  when it began, whether `git status` was clean then, and whether the run
  passed. A run that was refused or that gremlins did not complete writes
  none. The scoped step prints the stamp's commit, "on a tree with
  uncommitted changes" when that was so, and "and failed" when that was
  so; or that no whole run has been made on this machine; or that the
  stamp cannot be read. It exits on the scoped verdict alone. Forced by
  item 8; the two extra fields by SPEC-023's stamp, which found a commit
  alone to be a claim the tree may not have matched. Open point 4.
- **D16. The floor is not lowered here.** `MIN_FREE_BYTES` and
  `RUN_COST_BYTES` keep their values unless Task 11's whole run bottoms
  out nearer the floor than one package's measured cost, in which case
  they rise. Their comments become one pointer each to the report. The
  refusal and the warning say the free space and the floor, computed, and
  no figure from an earlier run. `_disk_targets` keeps both volumes:
  narrowing what the floor reads is a gate change nobody asked for.
  Forced by rule 2 (a lower floor is its own decision) and by the ruling
  on figures. Open point 5.
- **D17. One code commit, then the report, then the specifications.** The
  scoped step without the whole run's task is a gate that has stopped
  judging what nothing else yet judges.

## Tasks

Each task: the failing tests first, the code, then one deliberate break per
new check with its repair by the inverse edit, noted for the commit message.

### Task 0: sign-off, the sort, the ids

The owner signs the ticket, this plan and the open points. The
`requirements` sort runs over the ticket's eight rules and over D5, D6 and
D13, which are rules the plan adds. `requirement-id` allocates; VTT-301 is
withdrawn and succeeded (D12).

### Task 1: the private cache, measured on a heavy package (D11)

No file changes. On a clean tree, one scratch line in `internal/gateway`,
scoped by hand as D1 and D2 say, twice: under the machine's cache after
`go clean -testcache`, and under a private cache prewarmed with
`go test -cover -run '^$'` over the package's pattern. Recorded for the
report: both baselines, the prewarm's time, the private cache's size, and
whether `go tool gremlins` rebuilds gremlins itself into the private
cache, which the one cold run made for this plan suggests it does. If so
the runner resolves the built tool once, under the machine's cache, and
starts that binary under the private one.
True when done: the two baselines agree to within what two runs of one
state differ by. If they do not, D11 holds for the whole run alone and the
owner is told before Task 6.

### Task 2: the skip cache goes (D10; G2)

Files: `tools/check-mutation.py`, `tools/check_mutation_test.py`, the
three comments G2 names, which come to name the prune where it now
stands or nothing.
True when done: none of D10's names is in the tree outside `docs/`; `run`
takes neither `fingerprint` nor `skip_cache_path`; every other test of
both files passes unchanged.
No break: nothing is added.

### Task 3: the changed lines (items 1 and 6; D3 to D5, D7)

Files: `tools/check-mutation.py`, `tools/check_mutation_test.py`.
A function from a base ref to the merge base's commit and, per gated
package, per file named from the package, the changed lines; gated
children's files and `_test.go` files left out. Tests over a real
temporary repository, not a canned diff.
True when done: a tree equal to its base answers no package; a change to
a test file alone, to an ungated package alone, or under a gated child
alone answers nothing for the parent; an untracked gated `.go` file is
refused by name; a base that does not resolve is refused; `added_lines`
answering `None` is refused; every package of `PACKAGES` passes
`in_scope`.
Breaks: keep `_test.go` files; attribute a gated child's file to its
parent; read an unresolved base as "nothing changed"; drop the untracked
refusal; read `None` as an empty scope.

### Task 4: the scoped invocation (D1, D2, D9)

Files: `tools/check-mutation.py`, both test files.
The scoped arguments and runner, and `run_package` handing back every
mutant line.
True when done: the scoped argv holds no path, holds `--diff origin/main`
and every flag `gremlins_args` pins, the gated-child exclusions included;
the runner's directory is the package's; its environment carries D2's
four settings after any the caller's already holds, and no
`GIT_EXTERNAL_DIFF`. The tests assert the argv, the directory and the
environment; that gremlins honours them is Task 11's run, as
`gremlins_args` already says of its own.
Breaks: pass the path; drop `diff.context`; drop `diff.relative`; start
in the root.

### Task 5: the scoped judge (items 1 to 6; D6, D8)

Files: `tools/check-mutation.py`, both test files.
The ticket's six tests, by the names it gives, and beside them:
`test_a_mutant_run_outside_the_changed_lines_fails`,
`test_a_changed_line_with_nothing_to_mutate_passes`,
`test_a_scoped_run_calls_no_entry_stale_on_a_changed_line`,
`test_a_scoped_run_still_refuses_an_entry_the_tree_refutes`.
True when done: with no package in scope the runner is not called and one
line names the merge base's commit and says nothing was mutated; with one
in scope only that package is run; a survivor on a changed line fails
with today's line and passes when an entry claims it; an entry anywhere
is never called stale; a skipped mutant on a computed line and a run
mutant off one each fail, naming the file and the line by its code.
Breaks, one per test: call the runner for every package; judge a survivor
gremlins reported off the changed lines as clean; let a scoped survivor
pass unclaimed (the ticket's own break, `> 1` for `>= 2` in `stepWord`, is
Task 11's by hand); restore the stale pass in the scoped run; accept
all-skipped over a changed line that holds a mutant; hand gremlins the
package when the scope is empty; drop the static check in the scoped run.

### Task 6: the private cache and the whole run's refusals (item 7; D11, D13, D16)

Files: `tools/check-mutation.py`, both test files.
True when done: each runner call gets a cache directory that exists and
is prewarmed before gremlins starts and is gone after it, when the run
raises too; a leftover is removed at start; a whole run in which gremlins
printed a skipped mutant fails; the refusal and the warning hold no
figure but the two they compute; `clear_test_cache` still runs before the
first package.
Breaks: leave the directory when the run raises; skip the prewarm; accept
a skipped mutant in a whole run.

### Task 7: the stamp and its line (item 8; D14, D15)

Files: `tools/check-mutation.py`, both test files.
`test_the_step_names_the_commit_the_last_whole_run_measured`, and beside
it one test each for no stamp, an unreadable stamp, a stamp from a failed
run, a refused whole run writing none, and `main` refusing a command line
that names no run.
Breaks: fail the step on a missing stamp; write the stamp from a run that
was refused; print `HEAD` in place of the stamp's commit; let a bare
`<equivalents-file>` mean one of the two.

### Task 8: the Taskfile (item 7; G5)

Files: `Taskfile.yml`, `tools/check_mutation_test.py`.
`check:mutation` runs the gate's two test files and then `changed`;
`check:mutation:full` runs them and then `whole`, and is no step of
`check`. `check:mutation`'s `desc` says what it judges and names the
ruling it replaces; `check:fast`'s list is unchanged, since the step
keeps its name. A test reads `task --dry`, as `TheTaskfile` in
`tools/ts_mutation_report_test.py` does.
Breaks: name the full task among `check`'s steps; have `check:mutation`
pass `whole`.

### Task 9: the prose and the tags (item 9; D12)

Files: `CLAUDE.md` ("The gate"); `tools/mutation-scope.md` ("What one run
costs in DISK", "Verdicts are now REUSED", and one new section on the two
runs); the header and the comments of `tools/check-mutation.py` that
describe the skip cache or one run's cost; the `VTT-301` tags of D12.
Earlier sections of `tools/mutation-scope.md` are dated history and stay.

### Task 10: Phase 4a, Phase 4b, the commit

### Task 11: the gate, and the runs by hand (items 2, 3, 7, 8)

This branch changes no gated Go, so its own `task check` shows item 1 on
the real tree and nothing else. That is why it is the right gate and not
a sufficient one, and why three runs by hand follow it. In order, each
started only once the one before has ended, under `/bin/sh`, detached:

1. `task check` whole on the committed tree. Expected: the one line of
   item 1 and "no whole run has been made". The free space before and
   after is recorded, since the run no longer needs what a whole run
   needs.
2. `task check:mutation:full`, once. It is item 7's run and the first
   real proof of D11 and D13. Recorded: its time, the free space it
   bottomed at, the largest private cache. Its verdict is expected to be
   the last whole gate's, since no gated Go changed; a survivor it finds
   is a finding to adjudicate and not a reason to edit the gate.
3. `task check:mutation` again: the line names step 2's commit (item 8).
4. One scratch line in `internal/sight`, then `task check:mutation`
   (item 2); undone by its inverse.
5. `> 1` for `>= 2` in `stepWord`, then `task check:mutation`: red, with
   the entry ready to paste (item 3); undone by its inverse.
6. `git status --short` is empty and the two files hash as at the commit.

D16's constants are settled from step 2. If they rise, that is a second
commit with its own reading review.

### Task 12: the report, then the specifications

The report against the ticket's nine items, with every figure this plan
left out, Task 1's and Task 11's measurements, and Phase 4a's
adjudications. Then the new specification, what the Go mutation gate
judges at `task check` and what the whole run judges, which names the
ruling of 2026-07-28 as the one it replaces (G5) and states the cost under
"What this is NOT for" as a consequence; SPEC-020 (its Status, "A stale
entry", the sentence on a stored verdict being reused, its requirement
list); SPEC-023 (its last consequence). Each with its own reading review
and commit.

## Open points for the owner

1. **A scoped run whose few mutants mostly time out.** The cap fails a
   package when more than half of what ran timed out. Over a whole package
   that marks a broken measurement; over one changed line that holds a
   loop counter, such as the four in `internal/sight` that cannot
   terminate, it fails a correct branch, and the branch has no edit that
   passes. The ticket puts how a timeout counts out of scope. Recommended:
   leave the cap as it is in this ticket, record the case in the new
   specification, and decide it when a branch first meets it. The other
   road is a rule: in a scoped run a timed-out mutant counts against the
   cap only when no entry claims it.
2. **An untracked Go file fails the step** (D5). Recommended: as D5; the
   step usually runs on a committed tree.
3. **The static check stays whole in `task check`** (D8). It is the one
   place where an entry on an unchanged line can still fail the step.
   Recommended: as D8.
4. **The stamp says clean and passed** (D15), and a whole run that ends
   red still writes it. Recommended: as D15.
5. **The floor stays where it is** (D16) even if the whole run shows it
   could be lower. Recommended: as D16; lowering it is a ticket.
6. **`audit:mutation`** is an older whole run over five packages with its
   own flags, one of them ungated. Recommended: leave it; delete it in a
   ticket of its own if it is no longer used.
7. **The private cache in `task check`** (D11) costs one compile of the
   package's dependencies per changed package and is not forced by the
   ticket. Recommended: as D11, subject to Task 1.

## Changed in review

What Phase 4a and Phase 4b moved after the sign-off. The sections above
stand as signed; where one disagrees with this list, this list holds.

- D2 and Task 4: git is given a fifth setting, `diff.renames` false, and
  the step's own reading detects no rename either. A file moved into a
  gated package is every line of it in both readings.
- D4: a stale `origin/main` can also hide a line the branch changed back
  to what `origin/main` had, so "never fewer" does not hold.
- D5: the refusal covers an untracked Go file that is no test file and
  that git does not ignore.
- D11: the cache directory is one per work tree, and a lock held for the
  whole of a run refuses a second run in the same work tree.
- D15, and the ticket's item 8: the stamp is local to the work tree, and
  the step's line says so. A stamp lacking a field cannot be read.
- Task 6: `clear_test_cache` is deleted. Every run has a build cache of
  its own, so the call no longer reached what gremlins measures.
- The step's line for a branch that mutates nothing is printed before the
  disk floor and the entries are read, so it is there when one of them
  fails the step.
- A branch that only removes lines mutates nothing; only the whole run
  sees what a removal left alive.

## For Phase 4a

The QA agent gets the ticket's "Done looks like" and "Rules", the table
"What each run stops and keeps judging", D5, D6, D8, D13 and D15 as
rules, the signatures of `tools/check-mutation.py` without bodies, the
shape of gremlins' output lines and summary, and the rows allocated at
Task 0. No diff, no source, no existing test. Its cases go in
`tools/check_mutation_qa_test.py`.

## For Phase 4b

The reviewer verifies by command: that no name of D10 is left in the tree
outside `docs/`; that `added_lines` is called and no second reader of
`git diff` exists in `tools/check-mutation.py` (a search for `"diff"`);
that `task --dry check` names neither `check:mutation:full` nor `whole`;
that the stale pass is reached only with no scope; that every `VTT-301`
outside `docs/superpowers`, `docs/reports` and the withdrawn row is gone;
that no comment added holds a figure or a date; and each row of "What
each run stops and keeps judging" against the code.
