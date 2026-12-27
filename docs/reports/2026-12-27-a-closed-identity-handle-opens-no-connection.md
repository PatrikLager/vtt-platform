# A closed identity handle opens no connection — report

Ticket: `docs/superpowers/specs/2026-12-27-a-closed-identity-handle-opens-no-connection-design.md`.
Plan: `docs/superpowers/plans/2026-12-27-a-closed-identity-handle-opens-no-connection.md`.
Branch `fix/a-closed-handle-opens-no-connection` from main `77ca400`.
Commits: `e11f52f` (the ticket, the plan, the rows, the change and its
tests) and `4dc17da` (two failure messages in `qa_close_test.go` and two
sentences of the plan; the last code commit). Every code reference below is
to `4dc17da`.

## Done looks like

1. [x] **`Close` waits.**
   `internal/identity/close_internal_test.go#TestCloseWaitsForEveryOperationUnderWay`
   holds each exported operation of `identity.DB` in turn inside the
   driver's `Open`, calls `Close` beside it, and then removes `log.db` and
   its directory. With `identity.go` as `77ca400` has it, every row reports
   `Close returned (<nil>) while <operation> was opening a connection` and
   `the campaign directory is not empty after Close`, on one processor and
   on two. On `4dc17da` every row passes, with the race detector on.
2. [x] **Nothing is opened afterwards.**
   `internal/identity/close_internal_test.go#TestAnOperationAfterCloseOpensNoConnection`
   closes a handle that keeps no idle connection and sees the driver's
   `Open` count unmoved by each operation. It passes on `77ca400`'s
   `identity.go` too, as the ticket says; it was seen red under the third
   break below.
3. [x] **A closed handle still answers as VTT-070 says.** The tests VTT-070
   cited before this ticket are unchanged (`git diff 77ca400..4dc17da --stat
   -- internal/identity` names `identity.go` and the two new test files) and
   pass.
4. [x] **The gate.** `task check` is green on the tree `e11f52f` commits,
   run before the commit; `4dc17da` changes the words of two failure messages
   and no gate was run again for them. Its Go mutation gate reports no unadjudicated
   survivor in the packages it measures and no survivor in
   `internal/identity`; it judges the client's stored mutation report, which
   measured `77ca400` and is current, since nothing that report hashes
   changed.

## What the rule became

- **VTT-1235.** Closing the identity store returns only once every
  operation under way on it has returned. Held by
  `TestCloseWaitsForEveryOperationUnderWay` and
  `internal/identity/qa_close_test.go#TestQACLCloseBesideEachOperationLeavesTheDirectoryRemovable`.
- **VTT-1236.** An operation begun after the identity store has closed
  opens no connection. Held by `TestAnOperationAfterCloseOpensNoConnection`
  and `qa_close_test.go#TestQACLOperationAfterCloseCreatesNoFile`.
- **VTT-070**, an existing row, gained
  `qa_close_test.go#TestQACLOperationAfterCloseFailsWithNoResult` and
  `qa_close_test.go#TestQACLCloseAfterCloseReturns`.

The ticket wrote them as one rule joined by "and"; the sort split it,
because the second half has its own observation, the driver's `Open` reached
after a close, which is not VTT-070's (the answer a closed handle gives).
Refused by the sort: "`store.Store` needs no change" (a fact about today's
tree, shown in the ticket); "at a table this cannot happen" (an account, not
a rule); "a gateway test's cleanup removes its directory" (what VTT-1235
brings about in tests that do not themselves observe it).

## What was built

`identity.DB` holds a `sync.RWMutex`, `underWay`. Each exported operation
takes it shared at its first line and lets go by `defer`; `Close` takes it
alone around `sql.DB.Close`. `nameHeld` and `ensureJoinRow`, the helpers,
take nothing, and no exported method calls another: Go's `RWMutex` parks a
second shared hold behind a waiting `Close`, and the field's comment says
so. `migrate` runs inside `Open`, before a `DB` exists.

`store.Store` is unchanged: every use of its `*sql.DB` is under `Store.mu`,
which `Store.Close` also takes.

## How the cause was found

The failed test's directory was still in `$TMPDIR` after the red gate run
and held one file, `log.db`, of no bytes. The report of 2026-11-27 had
guessed at a late journal write; an empty database file is what SQLite
leaves when it opens a path that does not exist and runs a statement that
fails. Running the `TestQAGR` tests repeatedly under processor load, with
`TMPDIR` pointed at a directory of its own, produced no failure. A
throwaway test in `internal/identity`, deleted again, registered a driver
that blocks in `Open`, held a `Lookup` there, called `Close`, unlinked
`log.db`, let the `Lookup` go and called `rmdir`: `Close` answered nil, the
`Lookup` answered `no such table: participants`, `rmdir` answered `directory
not empty`, and `log.db` was back with no bytes. Whether the sighting of
2026-11-27 had this cause cannot be established: its directory is gone.

The owner was shown that the campaign file of a table is never removed
under its server, and that a known failure still costs a whole gate run
because `task check` stops at its first failing step; he chose the fix in
the handle over draining every test table's connections.

## Rule 9

Nothing to compare: how a Go handle closes its SQLite pool is not a
tabletop question.

## Deviations

| Intended | What happened | Why |
|---|---|---|
| D6 as first written, corrected in the committed plan: the holding driver reaches SQLite's driver as `internal/testdb`'s `init` does | It wraps a `sqlite.Driver` value of its own | Shorter, and the package registers no function, collation or hook the registered driver would carry |
| Task 1: the after-close test as first written | It now leaves the pool no idle connection before `Close` | The third break showed it could not go red: a `Close` that closed nothing left an idle connection for every operation to reuse |
| Phase 4a's tests are committed as written | One of its five was removed, and its deadlines lengthened | Below, under the adjudications |
| The plan's constraint: no counts or measured figures in the report | The adjudications and the breaks carry run counts | They are why one race test was removed and how far the other can be trusted; each is what was seen on this machine on 2026-12-27 |

## The deliberate breaks

Each was applied by an exact replacement, the tests run, and the
replacement inverted; a search for the marker each carried found nothing
afterwards.

- `Revoke` without its hold: the `Revoke` row of
  `TestCloseWaitsForEveryOperationUnderWay` went red, alone.
- `Close` holding shared: every row went red.
- `Close` returning nil without closing the pool:
  `TestAnOperationAfterCloseOpensNoConnection` (once it left no idle
  connection) and `identity_failure_test.go#TestOperationsFailAfterClose`
  went red.
- The `List` row taken out of the operations table: the comparison with
  `*DB`'s method set went red.
- `Close` without its hold:
  `TestQACLCloseBesideEachOperationLeavesTheDirectoryRemovable` went red on
  each of the writer's six runs. It is a race and can miss: the reading
  review of this report saw it red on most runs at the machine's own
  processor count and on few at one processor.
  `TestCloseWaitsForEveryOperationUnderWay` is the check that does not
  depend on timing.

## Phase 4a adjudications

One agent, given the ticket, the three requirement sentences and `go doc
-all ./internal/identity`, and no source, test, plan or diff. Its tests
passed; no behaviour defect.

- **`TestQACLCloseBesideEveryOperationLeavesTheDirectoryRemovable` was
  removed.** It raced every operation at once. Against a `Close` without
  its hold it went red on four runs of six at four rounds, one of six at
  two and none of four at one, and four rounds cost most of the package's
  run. The per-operation race went red on six of the writer's six runs,
  with the limit stated under the breaks, and the writer's test holds the
  rule by construction.
- **Its deadlines were lengthened** from the length of `busy_timeout` to
  several times it (a finding of the reading review): a sound `Close` may
  wait out an operation that waits that long. The messages that named the
  old length were reworded in `4dc17da`.
- **Spec gap, left open:** what an operation under way when `Close` is
  called returns is not stated; it returns whatever it would have.
- **Spec gap, answered by the writer's test:** "opens no connection" is not
  observable from the exported surface; the agent pinned its consequence, no
  file created, and the internal test counts the driver's `Open`.
- **Spec gap, left open:** `Close`'s own answer, first or repeated, is not
  a rule; a second `Close` answered nil.

## The reading review

One reviewer; no must. Three corrections to prose, all taken: the ticket's
"nothing removes a campaign's file while a server runs" missed the close
func `bootSelfContained` returns in `cmd/vtt/harness_boot.go`, which closes
its server and handles and then removes its temporary campaign, behind `vtt
client run` and `vtt client soak` (read, not seen to fail; the identity
handle was the one that had the window, and this change closes it); the
plan's G4 and D6 were false as first written. The reviewer let `CreateInvite` go between its statements and saw
the per-operation race go red, which the writer's test does not see. It
found no path to a deadlock, no copy of a `DB` by value (`go vet
-copylocks`), and no sentence of SPEC-011's "Process shutdown does not wait
for connections" or of the debt entry "A WebSocket connection can outlive
`Shutdown`" made false.

## The plan's faults and gaps

- **F1 to F4** were taken into the ticket before the code was written.
- **G1.** Open. The residue of the 2026-12-27 sighting is what this
  mechanism leaves, which is consistent with it and does not exclude
  another. The directory of the 2026-11-27 sighting is gone.
- **G2.** Open: test files that open the campaign file with a raw
  `sql.Open` were not read.
- **G3.** The close func `composeServer` returns now waits for an identity
  operation under way before the handle closes. The owner's ruling of
  2026-10-15 stands as written: no connection is drained.
- **G4.** Answered by the reading review, as above, for `CreateInvite`;
  `JoinAdmits` and `ensureJoinRow` were not tried.

## Not done

- No WebSocket connection is drained at shutdown, and no test table was
  changed.
- `task e2e` was not run: nothing under `client/` changed.
- The report of 2026-11-27 is not edited.
