# Plan: a closed identity handle opens no connection

- **Ticket:**
  `docs/superpowers/specs/2026-12-27-a-closed-identity-handle-opens-no-connection-design.md`.
- **Verdict:** passes, with gaps (below).
  - Verified 2026-12-27 with the dev-cycle `verify-ticket` skill against
    `77ca400`, on the branch `fix/a-closed-handle-opens-no-connection` in the
    worktree `vtt-platform-visibility`, with the ticket untracked. The
    verifier did not write the ticket and did not edit it; its faults are
    listed under "Faults in the ticket" for the writer.
  - The verifier also wrote this plan, as the skill directs.
  - Not run: `task check`, Docker, Stryker, gremlins and `requirement-id`.
  - Every probe ran as files handed to `go test` through `-overlay` from the
    session's scratchpad, so no file entered the tree. `git status`
    afterwards showed the ticket and this plan and nothing else.
- **Base:** `77ca400`. **Branch:** `fix/a-closed-handle-opens-no-connection`.
- **Owner's rulings taken in:**
  - 2026-12-27, "ja, låt handtagen vänta själva": the handle waits; no test
    table drains its handlers.
  - 2026-12-27: the failure is removed, not recorded as a known one.
  - 2026-10-15: the gap "A WebSocket connection can outlive `Shutdown`" in
    `docs/verification-debt.md` stays as it is.
  - Standing: no counts or measured figures in lasting prose; a code comment
    is a warning or a pointer (rule 10).
- **Signed off:** by the owner's ruling of 2026-12-27, "ja, låt handtagen
  vänta själva", which chose this approach over draining every test table;
  the plan's detail was not put to him.
- **After the verdict:** the writer took F1 to F4 into the ticket, so the
  sentences quoted under "Faults in the ticket" are the ticket's as
  verified, not as committed. The sort kept R1 as VTT-1235 and R2 as
  VTT-1236: R2's observation, the driver's `Open` reached after a close,
  is not VTT-070's, which is the answer a closed handle gives.
- **Ids:** the `R` labels below are this plan's own until `requirement-id`
  has allocated.

## The verdict, check by check

1. **Every path resolves. By command.** `internal/identity/identity.go`,
   `internal/gateway/server.go`, `internal/store/store.go`,
   `internal/gateway/qa_grantee_test.go`, `docs/verification-debt.md`,
   `docs/requirements.md`, the report of 2026-11-27 and
   `docs/specifications/009-identity-and-joining.md` exist. `identity.DB`,
   its `Close`, `Lookup`, `Server.revoked`, `Store.mu`, `Store.Close`,
   `TestQAGRAPlayersOrSpectatorsGrantIsRefusedByTheTableWhateverItNames`,
   the row VTT-070, the debt heading and the report's heading are each
   where the ticket says.
2. **"Done" is an observation. By command.** Probe P1 held a `Lookup`
   inside the driver's `Open` on the base: `Close` returned nil while it was
   held; after the unlink the held `Lookup` came back with `no such table:
   participants`, `log.db` existed again with no bytes, and removing the
   directory was refused with `directory not empty`. That is items 1 and 2
   red today, and the same remains the failed gate run left. Item 3: the
   tests VTT-070 cites pass on the base and pass with the fix applied
   (P3). Item 4 is the gate and was not run.
3. **The rule is breakable. A reading, then tried.** Its first half goes
   red in the trial test of P2 when any one operation stops holding the
   handle (P4, one row red) and when `Close` holds it shared (P4, every
   row red). Its second half, "an operation begun after the close opens no
   connection", is already true on the base (P1: `sql: database is
   closed`, and the wrapping driver saw no `Open`); it is a pin, and the
   observation that breaks it is a `Close` that returns without closing
   the pool.
4. **The scope matches the claim. By command, then a reading.**
   - `grep` for `sql.Open` outside test files under `internal/`, `cmd/` and
     `tools/` finds `identity.Open`, `store.Open` and the `init` of
     `internal/testdb`, which opens `:memory:` and no file. `store.Open`
     has one caller outside tests, `campaign.Open`; `takeHold` opens the
     directory, not the file.
   - Every use of `Store.db` sits in `appendLocked`, `readAfterLocked`,
     `readCharactersLocked` or `Close`. Each caller of the three helpers
     takes `Store.mu` first: `AppendBatch`, `ReadAfter`,
     `ReadCharacterAfter`, `ReadCharacterLogs`,
     `SubscribeWithNoProgressTimeout` and `SubscribeCharacter`, whose
     `startSubscriber` reads before it starts the pump. The store needs no
     change.
   - No exported method of `identity.DB` calls another exported method:
     `JoinSecret` calls `ensureJoinRow`, `JoinAdmits` and `CreateInvite`
     call `nameHeld`, and `migrate` runs inside `Open` on the bare
     `*sql.DB` before a `DB` exists. No caller copies a `DB` by value.
   - `Server.revoked` is reached when a connection leaves: `serve` defers
     `leavePresence`, which calls `announceDeparture` when the
     participant's last connection is gone, and that calls `revoked`.
   - With the fix applied through the overlay, `internal/identity` (with
     `-race`, on one and two processors), `internal/gateway`, `cmd/vtt`,
     `internal/mcp` and `internal/harness` pass (P3). Nothing deadlocks.
5. **No recorded decision is overturned. A reading.** The debt entry "A
   WebSocket connection can outlive `Shutdown`" and its ruling of
   2026-10-15 read as the ticket says, and each outcome the ruling lists
   still holds with the fix. The report of 2026-11-27 names the first
   sighting under "Failures seen once and not isolated" and promises a
   debt entry or a fix on recurrence; this is the fix. No ADR speaks of how
   a handle closes.
6. **The records moved are named and reachable. By command, then a
   reading.** The section is present and its one path resolves. SPEC-011's
   paragraph "Process shutdown does not wait for connections" also
   describes `closeFn` closing the identity handle; its sentences stay
   true, so it is not moved (gap G3).

## Faults in the ticket

- **F1, the caller of `revoked`.** "A handler whose neighbour has just left
  asks `Lookup` for every connected participant." The asker is the leaving
  connection's own handler: `leavePresence` in `serve` calls
  `announceDeparture`, which calls `Server.revoked`, and that looks up
  every participant still connected. Correction: "A handler whose own
  connection is leaving asks `Lookup` for every participant still
  connected."
- **F2, what `sql.DB.Close` leaves running.** "`sql.DB.Close`, which closes
  the connections the pool holds and does not wait for a `Connect` already
  started." True and incomplete: it closes the idle connections only, and
  it does not wait for a statement running on a connection in use either
  (P1's second mode: `Close` returned nil under open rows). Correction:
  add "nor for a statement running on a connection in use". It matters to
  the fix: the hold must span the whole call, not the connect alone.
- **F3, item 1 names one operation.** "Done" item 1 holds a `Lookup`; the
  rule says "every operation". The plan tests every exported operation
  (D4). Correction: "holds each operation in turn".
- **F4, items 1 and 2 are one observation.** On a tree where `Close`
  waits, item 2 cannot go red; it is red only where item 1 already is. And
  no item observes the rule's second half, which is true today. The plan
  adds that observation as a pin (Task 1).

## The gaps this plan inherits

- **G1.** Whether both sightings had this cause and no other. The probe
  leaves exactly what the failed run of 2026-12-27 left, whose directory
  is still in `$TMPDIR`; the directory of the 2026-11-27 sighting is gone.
- **G2.** Test files that open the campaign file with a raw `sql.Open`
  were listed, not read. Each such handle is opened and closed by the
  test's own goroutine.
- **G3.** `closeFn` in `composeServer` now waits for an identity operation
  under way, as `Campaign.Close` already waits for an append. SPEC-011 and
  the debt entry stay true as written; Task 4 rereads both and changes
  neither unless a sentence has turned false.
- **G4.** The trial test does not fail when a multi-statement operation
  lets go of the handle between its statements: it holds the first connect
  of each call. `defer` at the top of each method is what keeps it. The
  reading review, 2026-12-27, let `CreateInvite` go after `nameHeld` and
  saw Phase 4a's
  `TestQACLCloseBesideEachOperationLeavesTheDirectoryRemovable` go red on
  it, by racing and not by construction; `JoinAdmits` and `ensureJoinRow`
  were not tried.

## What the probes showed

- **P1.** A driver registered under its own name wraps the SQLite driver
  and blocks in `Open` when armed; `driverName` points `identity.Open` at
  it. Results under check 2 and check 3. `database/sql`'s source agrees:
  `DB.conn` calls `Connect` outside its lock and does not read `closed`
  again afterwards.
- **P2.** A trial of Task 1's test, one row per exported operation: every
  row red on the base, repeated on one and two processors; every row
  green with the fix.
- **P3.** The fix applied through the overlay: the packages under check 4
  pass.
- **P4.** Two breaks of the fix: `Revoke` without the hold turns the
  `Revoke` row red and no other; `Close` holding shared turns every row
  red.

## Constraints that bind every task

- CLAUDE.md rule 2: the gate is `task check`, whole, and is not weakened.
- Rule 8: prose cites names, never a line.
- Rule 10: a comment is a warning or a pointer; `check:comments` holds
  `internal/identity/identity.go` to its row in
  `tools/comment-ceilings.txt`.
- Rule 9: answered by the ticket; MapTool has nothing to compare.
- VTT-070 and the tests it cites stay as they are.
- The ticket's non-goals: no drain of connections, no change to a test
  table, no change to `store.Store`.
- No counts or measured figures in the specification or the report.

## Decisions

- **D1. `identity.DB` holds a `sync.RWMutex`; every exported operation
  holds it shared from its first line to its return, by `defer`; `Close`
  holds it exclusively around `sql.DB.Close`.** Forced by P1 and the
  owner's ruling of 2026-12-27.
- **D2. `nameHeld` and `ensureJoinRow` take no lock, and no exported
  method may call another.** Forced by `sync.RWMutex`: a reader that asks
  again while a `Close` waits never gets it, and the reader `Close` waits
  for is that same call. Today's tree has no such call (check 4). The
  fault would stay silent until a `Close` raced it, so the field carries
  the warning as its comment.
- **D3. Shared for operations, not exclusive.** Forced by SPEC-009: the
  gateway re-resolves through `Lookup` on every command and delivery, and
  the console's poll must not queue behind a write that is waiting out
  `busy_timeout`.
- **D4. The test has a row for every exported operation and compares its
  rows with the method set of `*DB`.** Forced by the rule's "every
  operation" and by P4: a row is what turns one unguarded method red, and
  the comparison is what turns a method added later red.
- **D5. "Has not returned" is a bounded wait.** Nothing outside the handle
  can see that `Close` is parked. The wait can pass a broken tree only if
  that tree's `Close` outlasts it, and can never fail a sound one. A test
  that asked the mutex directly would not compile on the base, so it could
  not be seen red for its own reason. The bound is one named constant in
  the test file.
- **D6. The holding driver lives in the new test file.** A preference:
  `internal/testdb` fails a statement, and this window is in `Open`;
  widening a shared package for one test buys nothing. As written it wraps
  a `sqlite.Driver` of its own.
- **D7. `closeFn` and `serve` are not touched.** `Close` now waits as
  long as the operation under way does. `busy_timeout` bounds each wait
  for the file's lock and an operation may wait more than once, so the
  wait has no bound of its own. SPEC-009 says so (Task 4).

**The approach, challenged.** No fault found: check 4 shows no exported
method calling another, `migrate` runs before the handle exists, and P3
ran the callers. What the approach leaves open is G4 and the silent
hazard D2 names.

## Candidate requirements

- **R1.** `Close` on the identity store returns only once every operation
  under way on it has returned. Red: a row of
  `TestCloseWaitsForEveryOperationUnderWay` reports that `Close` returned
  while its operation was opening a connection, and the directory is not
  empty afterwards.
- **R2.** An operation begun after the identity store has closed opens no
  connection. Red: `TestAnOperationAfterCloseOpensNoConnection` sees the
  driver's `Open` called.

The `requirements` sort decides whether R2 stands alone or VTT-070 already
says it; search the register before asking `requirement-id` for either.

## Tasks

### Task 0: sign-off and the ids

The owner signs this plan. The `requirements` skill sorts R1 and R2 and
`requirement-id` allocates. True when done: each surviving row has an id.

### Task 1: the test, seen red (R1, R2; D4 to D6; items 1, 2)

- **File:** new, `internal/identity/close_internal_test.go`, package
  `identity`.
- A driver that wraps SQLite's and, when armed, signals and blocks in
  `Open` until released, and counts its `Open` calls. Restore `driverName`
  in a cleanup, and do not run the file's tests in parallel, as
  `fault_internal_test.go` warns.
- `TestCloseWaitsForEveryOperationUnderWay`: per operation, open a handle
  in a directory of the test's own, mint one participant, leave the pool
  no idle connection, arm the driver, start the operation and wait until
  it is inside `Open` (fail at once if it returns instead). Start `Close`
  beside it. If `Close` returns within the bound, report it, unlink the
  file, release, and remove the directory; otherwise release, wait for
  both, unlink and remove. The removal must succeed on both paths. Before
  the rows, compare the table's names with `*DB`'s method set less
  `Close`.
- `TestAnOperationAfterCloseOpensNoConnection`: after `Close`, each
  operation leaves the driver's `Open` count where it was.
- **True when done:** on the base every row of the first test is red with
  "Close returned while", on one and two processors; the second is green
  and is proven in Task 3.

### Task 2: the handle waits (D1 to D3; items 1 to 3)

- **File:** `internal/identity/identity.go`.
- The field, the shared hold in `JoinOpen`, `SetJoinOpen`, `JoinBudget`,
  `JoinSecret`, `JoinAdmits`, `RotateJoinSecret`, `CreateInvite`,
  `Verify`, `Lookup`, `List` and `Revoke`, the exclusive hold in `Close`.
  One warning comment, on the field: an exported method never calls
  another, and a helper takes no lock.
- **True when done:** Task 1's tests are green with `-race` on one and two
  processors; the tests VTT-070 cites pass unchanged; `go test
  ./internal/gateway/ ./cmd/vtt/` passes.

### Task 3: a deliberate break per check

Each break is undone by its inverse edit, never by `git checkout`, and a
`grep` shows the broken text gone.

- Drop the hold from one operation: its row alone goes red.
- Make `Close` hold shared: every row goes red.
- Make `Close` return nil under its hold without closing the pool:
  `TestAnOperationAfterCloseOpensNoConnection` and
  `TestOperationsFailAfterClose` go red.
- Drop a row from the table: the method-set comparison goes red.

**True when done:** each break was seen red and the tree is back.

### Task 4: the row and SPEC-009

- `docs/requirements.md`: the rows from Task 0, each naming its test; the
  tests cite the ids.
- `docs/specifications/009-identity-and-joining.md`: in "How it works",
  that closing the handle waits for the operations under way and that one
  begun afterwards is refused before it connects; the new test file under
  Status; the ids under Requirements.
- Reread SPEC-011's "Process shutdown does not wait for connections" and
  the debt entry (G3).
- **True when done:** `check:requirements-chain` and `check-new-prose` pass
  on the changed files.

### Task 5: the gate, then the report

`python3 tools/check-comments.py --write-ledger` last, then `task check`
whole, started from `/bin/sh`. The report goes to `docs/reports/`, against
the ticket's four items, with F1 to F4 and G1 to G4 answered; the report
of 2026-11-27 is not edited.

## For Phase 4a

`go doc ./internal/identity` is the surface. The question to break: is
there an operation on `*DB`, or an order of `Close` and an operation, that
leaves a file in the campaign directory after `Close` has returned?
