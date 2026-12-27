# A closed identity handle opens no connection

## The problem

**An operation on `identity.DB` that is under way when `Close` returns can
open a new SQLite connection afterwards.** `identity.DB` in
`internal/identity/identity.go` holds one `*sql.DB` and no lock. `Close` calls
`sql.DB.Close`, which closes the pool's idle connections and waits neither
for a `Connect` already started nor for a statement running on a connection
in use. An operation that has passed the pool's own
closed check and is opening a connection therefore finishes after `Close` has
returned, and SQLite creates the file it opens when that file is gone.

**It shows as a gateway test that fails in its cleanup.** A test table opens
a campaign in `t.TempDir()`, serves `gateway.New(...).Handler()` from an
`httptest.Server` and dials WebSocket connections. `httptest.Server.Close`
does not wait for hijacked connections, so their handlers still run when the
test's cleanups close the identity handle and the campaign. A handler whose
own connection is leaving asks `Lookup` for every participant still
connected (`revoked` in `internal/gateway/server.go`, reached from `serve`
through `leavePresence` and `announceDeparture`). When one such `Lookup` opens its
connection between the cleanup's unlink of `log.db` and its removal of the
directory, the file comes back empty and the test fails with `TempDir
RemoveAll cleanup: directory not empty`, its own assertions having passed.
Seen in `task check` on `77ca400`
(`internal/gateway/qa_grantee_test.go#TestQAGRAPlayersOrSpectatorsGrantIsRefusedByTheTableWhateverItNames`),
which left a `log.db` of no bytes, and once before on a different gateway
test, recorded in
`docs/reports/2026-11-27-a-sheets-actions-come-through-its-references.md`
under "Failures seen once and not isolated".

**The store is not open to the same thing.** Every method of `store.Store`
that touches its `*sql.DB` holds `Store.mu`, and so does `Store.Close`
(`internal/store/store.go`): an operation under way ends before the handle
closes, and one begun afterwards is refused by `database/sql` before it
connects.

**At a table this cannot happen.** No table's campaign file is removed while
its server runs. One shipped path does remove a campaign straight after
closing its handles: the close func `bootSelfContained` returns in
`cmd/vtt/harness_boot.go`, behind `vtt client run` and `vtt client soak`,
closes its server and its handles and then removes its temporary campaign
directory, so it has the window the test tables have; it was read, not seen
to fail. At a table the nearest case, `vtt serve` stopped with clients
connected, is the gap `docs/verification-debt.md` records under "A WebSocket connection can
outlive `Shutdown`", closed by the owner's ruling of 2026-10-15; this ticket
does not reopen it and drains no connection.

**The owner's rulings, 2026-12-27.** Shown the mechanism and two fixes, the
handle waiting or every test table draining its handlers: "ja, låt handtagen
vänta själva". Shown that a known test failure still costs a whole gate run:
the failure is removed, not recorded.

**What MapTool does.** Nothing to compare: how a Go handle closes its SQLite
pool is not a tabletop question.

**What this is not.** A drain of WebSocket connections at shutdown. A change
to any test table. A change to `store.Store`.

## Done looks like

1. **`Close` waits.** A new test in `internal/identity` holds each exported
   operation in turn inside the driver's `Open` and calls `Close` beside it:
   `Close` has not returned while the operation is held, and returns once it
   is let go; the campaign file and its directory are then removed without
   error. On today's tree `Close` returns while the operation is held, the
   held operation creates `log.db` again and the removal is refused.
2. **Nothing is opened afterwards.** An operation begun after `Close` has
   returned reaches the driver's `Open` not at all. Today's tree already
   behaves so; the test pins it, and a deliberate break shows it can go red.
3. **A closed handle still answers as VTT-070 says.** The tests cited by
   VTT-070 pass unchanged.
4. **The gate.** `task check` is green.

## Rules this puts on the system

- Closing the identity store waits for every operation under way on it, and
  an operation begun after the close opens no connection.

## What it touches

- `internal/identity/identity.go`
- a new test file in `internal/identity`
- `docs/requirements.md`

One component.

## Specifications this moves

docs/specifications/009-identity-and-joining.md

## What could not be established

- **Whether the two sightings had this cause and no other.** The mechanism is
  shown in isolation and leaves exactly what the failed test left, an empty
  `log.db`; the first sighting's directory no longer exists.
- **Whether `cmd/vtt` or `internal/mcp` tests open a handle some other way
  that has the same window.** Their tables go through `identity.Open` and
  `campaign.Open`, the only openers `internal/` and `cmd/` have outside
  tests; test files that open the file with a raw `sql.Open` were not read.
