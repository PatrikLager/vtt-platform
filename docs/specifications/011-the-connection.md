# SPEC-011: A WebSocket connection to the gateway is one seat with one writer

## Status

Accepted. Implemented by `internal/gateway/server.go` (`handleWS`, `Handler`,
`serve`, `writeUntilFlushed`, `pump`, `pumpState`, `lost`, `queueFrame`,
`deliver`, `enqueueEvents`, `announcePresence`, `announceDeparture`,
`reannounce`, `revoked`), `internal/gateway/keepalive.go`,
`internal/gateway/presence.go`, `internal/gateway/codec.go`,
`internal/gateway/seat.go` (`openSeat`, `watch`) and
`cmd/vtt/serve_compose.go` (`composeServer`); pinned by
`internal/gateway/server_test.go`, `server_internal_test.go`,
`watch_test.go`, `seat_internal_test.go`, `qa_seat_test.go`,
`server_visibility_test.go`,
`presence_internal_test.go`, `keepalive_internal_test.go`,
`keepalive_conn_internal_test.go`, `static_test.go`,
`remove_participant_test.go`, `reannounce_test.go`,
`reannounce_internal_test.go`, `qa_reannounce_test.go` and
`cmd/vtt/serve_e2e_test.go`.

## Principles served

Principles 7 and 22 of `docs/blueprint.md`:

- **7.** Delivery re-resolves the credential, so a participant revoked while
  connected is refused on delivery, without a reconnect.
- **22.** A client that reconnects names its `after`, a player's or a
  spectator's also its `log`, and continues from there; which log it may
  continue in is SPEC-015's.

## How it works

**The handshake refuses before it upgrades.** `handleWS` reads three query
parameters from the plain HTTP request. `after`, parsed by `parseAfter`, is the
sequence the client has already seen, in the world or in the log `log` names;
absent it is 0, and one that is not an integer is answered 400 before the
token is looked at. `log` is handed to `serve` as it comes, and what it
selects is SPEC-015's. `token` is verified by
`identity.Verify`, and a token it refuses, unknown or revoked, is answered 401
with no upgrade. Only then does `websocket.Accept` run, the connection's read
limit is pinned to `maxWSFrameBytes`, and `serve` takes over with the request's
context. SPEC-009 owns what a credential is; this record owns where it is
checked.

**The routes.** `Handler` registers `/healthz`, which answers 200 and nothing
else, `/ws`, `POST /join`, and the read surface `GET /api/me`,
`GET /api/ruleset`, `GET /api/ruleset/guide`, `GET /api/derived`,
`GET /api/join-link`, `GET /api/participants`, `GET /api/adventures`,
`GET /api/adventures/{id}/guide`, `GET /api/maps` and `GET /api/art/{file}`.
The patterns are method-qualified, so a POST to a read route is 405. A
server given a bundle by `WithStatic` also registers `/`, last, and the mux's
most-specific-pattern rule keeps every route above out of the bundle's reach.
What each API route does is not this record's.

**One goroutine writes every frame, from a queue that is never closed.**
`serve` makes the connection's outbound queue, `outCh`, of `gatewayBuffer`
frames, and starts one writer goroutine running `writeUntilFlushed`. Every
frame the connection is sent goes through that queue: the catch-up head from
`serve` itself, results from the read loop, events, `WatchableChanged` and
`ViewpointChanged` frames from the pump through `deliver` and `queueFrame`, and
presence frames from `presenceRegistry.send`. The writer takes frames in queue
order and writes each with `conn.Write` under a context bounded by
`writeTimeout`; the first write that fails stops the writer. Nothing closes
`outCh`. The writer stops on `flush`, a separate signal closed once per
connection, and before stopping it writes what is still queued. A frame queued
after the writer has stopped stays in the buffer and is collected with the
connection; `enqueueEvents` notices a stopped writer through `writerDone` and
reports `errWriterGone` instead of parking. `stampedWrite` marks the writer
busy for exactly the duration of each write, which is what keepalive reads.

**The bounds.** `gatewayBuffer` is 256 frames, the size of `outCh` and of the
hand-off channel of the subscription the pump reads, the world's or a
character log's; it
is slack for a bursty reader, not a limit on how far behind a connection may
fall. `gatewayNoProgress` is 30 seconds, the store's per-subscriber budget: a
connection that leaves a waiting frame unaccepted for that long has its
subscription closed by the store, and the pump then force-closes the socket
with `CloseNow` so the read loop's `conn.Read` fails and the connection
unwinds; the store arms that timer only while a frame waits, so an idle
connection is never timed out this way, which is what the keepalive is for.
`New` sets `writeTimeout` to the same figure, the bound on one `conn.Write`; a
write that takes longer ends the writer and, through the library's failed
connection, the read loop. `maxWSFrameBytes` is 32768 bytes, the read limit on
every inbound frame; a larger frame fails the read and ends the connection. A
frame that reads but does not decode as a `ClientCommand` runs `shutdown` and
closes with `StatusPolicyViolation` and the reason `gateway: malformed frame`.
Each of these ends the one connection it happened on and no other.

**The catch-up head is the head of what the seat follows.** `openSeat`
decides what the connection follows and where it starts. The DM and the
agent subscribe to the world from `after`, and their head is the store's
catch-up head: the last sequence queued, or `after` itself when the log holds
nothing newer. Every other seat follows one character log (SPEC-015):
`watch` subscribes to it after the cursor its `log` was read at, or from its
first entry, and the head is that subscription's catch-up head, a sequence
of that log's own (SPEC-021); a seat that watches nobody is told 0.
`serve` encodes `CatchUpHead` with that number and queues it first. If the head
cannot be encoded the connection is refused rather than served: `serve`
unsubscribes, flushes the writer, and closes with `StatusInternalError` and the
reason `gateway: encode catch-up head failed`. What the head means to a client
is SPEC-007's.

**Delivery re-resolves the credential, and the pump moves the seat.** The pump
goroutine is the only producer of this connection's events, `WatchableChanged`
and `ViewpointChanged` frames. It re-resolves the participant through
`pumpState.revoked` on the schedule SPEC-009 states; a lookup that answers
`ErrInvalidToken` closes the connection with `StatusPolicyViolation` and the
reason `gateway: credential no longer valid` (`credentialGone`; with the
status, the pair `contract/testdata/credential_close.json` holds and the
browser client reads, SPEC-022), and any other lookup failure delivers
anyway. The rule that a revoked participant is refused on delivery is
SPEC-009's (VTT-032, VTT-033); this is where it runs. A log seat's pump also
queues the `WatchableChanged` and `ViewpointChanged` frames SPEC-015 describes,
a set before any entry of the append that changed it and a `ViewpointChanged`
before the entries of the log it names, so the order frames are sent in is the
order the seat changed in. `deliver` hands each envelope to `enqueueEvents`,
which encodes it as an event frame and queues it; an envelope that cannot be
encoded ends the connection, closed with `StatusInternalError` and the reason
`gateway: encode failed`, and nothing after it is sent, since an entry after a
skipped one may not fold for the client. `queueFrame` closes the connection the
same way when the frame it is handed cannot be encoded. `EncodeFrame` marshals
every frame. The head, the events, the `WatchableChanged` and
`ViewpointChanged` frames and the presence frames reach it through
`encodeFrame`, a field of `Server` and never a package variable, so a test that
swaps it cannot reach another server's connections; the read loop marshals a
`CommandResult` with `EncodeFrame` directly. When the subscription's channel or
a log seat's append wake closes, which the store's no-progress drop and the
campaign's `Close` do, or a switch cannot subscribe, the pump closes the socket
with `CloseNow` (`lost`) unless `shutdown` has set `closing`; a switch drops
its own subscription first, so the pump never reads that one closed.

**Keepalive.** `New` sets `pingInterval` to `gatewayPingInterval`, 20 seconds,
and `pingTimeout` to `gatewayPingTimeout`, 60 seconds. `serve` starts
`pingUntilStopped` on a goroutine of its own after the arrival announcement,
and stops it through `stopPing` when `serve` returns. `keepAlive` ticks every
interval; a tick while the writer is mid-frame is skipped, because a ping is a
control frame that contends for the library's frame lock and loses that race in
five seconds; otherwise it sends a ping and waits for the pong under a context
bounded by `pingTimeout`. Only that context's deadline is a verdict:
`pingUntilStopped` returns nil for a ping that could not be sent or a
connection already closed, and the loop tries again next tick. A ping that wins
the frame lock and then cannot be written within the library's five seconds has
the connection closed by the library itself, through `setupWriteTimeout`, with
no verdict of ours consulted; the busy skip makes that rarer and cannot prevent
it. A pong that does not arrive in time reaps the peer with `CloseNow`, no
close frame, and the read loop's failed read unwinds the connection through the
ordinary path, departure included. A reap that coincides with a reasoned
`Close` from the pump or the read loop costs the peer its reason: whichever
call takes the library's closing flag first writes its frame, and the other
returns `net.ErrClosed`. `gatewayPingTimeout` is at least three
`gatewayPingInterval`s, so a pong that arrives within three intervals of its
ping never reaps a peer; `TestThePongBudgetStaysAtLeastThreeIntervals` pins the
ratio. The heartbeat is server-side, the WebSocket stack answers a ping below
the application, and no client code takes part. The pinger also returns when
the connection's context ends.

**Presence is a per-participant count, announced after the joiner's own pump
runs.** `presenceRegistry` holds every live connection by pointer and a count
per participant id. `serve` registers the connection with `joinAndSend` after
the head frame and before the pump: under `mu` the registry adds the
connection, increments the count, builds a `PresenceSnapshot` of every present
participant once, the joiner included, and queues it, so no presence delta can
reach the wire ahead of the snapshot that describes the table. `joinAndSend`
reports whether this is the participant's first connection; only then, and only
after the pump goroutine is running, does `serve` call `announcePresence`
synchronously, which broadcasts `CONNECTED` to every other connection. A second
connection of the same participant is not an arrival. `leave` is idempotent,
closes the connection's `done`, decrements the count, and reports the last
connection gone; `announceDeparture` then runs `announceIfAbsent`, which under
`fanOut` and then `mu` checks that no connection of that participant exists,
takes its targets in the same critical section, and otherwise sends nothing; a
participant who reconnected before that check is never announced gone, and one
who reconnects after it is put right by their own `CONNECTED`, whose broadcast
queues behind this fan-out on `fanOut`. `reannounce` runs
`announceIfPresent`, one fan-out under `fanOut`, to every connection outside
its deny set, the named participant's own included, and sends nothing when
that participant has no connection. Its callers (`git grep -n 'reannounce('
-- internal/gateway ':!*_test.go'`) are an accepted grant or revocation of
control, naming the participant the command names; a `remove_actor`, once per
controller of the removed actor (SPEC-017); and a promotion that appended
(SPEC-009). Every fan-out takes
`fanOut` first and `mu` only to read the membership, so announcements reach
every connection in one order and a
joiner, who takes `mu` alone, never waits for a fan-out in progress.
`rejudge` takes `mu` alone and puts a signal on the `rejudge` channel,
capacity one, of each connection of the participant it names without
blocking on it, dropping it when one already waits; the pump re-resolves the
participant's credential on it. Its one caller (`git grep -n 'rejudge(' --
internal/gateway ':!*_test.go'`), a removal, revokes that credential first, so
the connection closes (SPEC-009). A connection that has
left is not in the registry, so no signal reaches it. `send`
hands a frame to a connection and waits at most `presenceSendBudget`, 3
seconds, or until that connection's `done`, then drops the frame for that
connection; presence is repaired by the next snapshot, never by the log.
A presence frame that cannot be encoded is sent to nobody, a joiner's snapshot
included, and ends no connection: `announcePresence` returns, and
`joinAndSend`, `announceIfPresent` and `announceIfAbsent` send nothing for a
nil frame. `broadcast` excludes by connection pointer, so a participant's other
devices receive what one of them caused. `broadcast`, `announceIfAbsent` and
`announceIfPresent` skip the participants in `revoked`, which
`announcePresence`, `announceDeparture` and `reannounce` resolve through
`identity.Lookup` before taking `fanOut`, so no identity read happens under the
registry's locks; a revocation written after that resolution and before the
sends is not seen by that announcement. SPEC-007 owns that
presence frames are not envelopes and that `DISCONNECTED` is per participant.

**Teardown runs in dependency order.** `shutdown` leaves presence first, so a
departure is announced before this connection's writer stops and a fan-out
holding this connection abandons it; then sets `closing`, closes `stopPump`
and waits for the pump to return, which closes the seat's subscription and
append watch on its way out (`seat.close`); then it closes `flush` and waits
for the writer. It runs when the read loop ends, whatever ended it: a failed
read, a malformed frame, a
revoked credential, or a result the writer could not take. The pump and the
pinger never call `shutdown`, since it waits on the pump; they close the socket
so the read fails. A deferred `CloseNow` backstops the returns before
`shutdown` exists; the deferred `leavePresence` follows the join with no return
between it and `shutdown`, so it backstops only a panic unwinding through
net/http.

**The static client.** `WithStatic` takes an `fs.FS`, the bundle `cmd/vtt`
embeds, and `Handler` serves it at `/` through `http.FileServerFS`, without
authentication: the program is public, and every route it then calls is
authenticated. A server without a bundle serves the API and answers `/` with
404.

**Process shutdown does not wait for connections.** `composeServer` returns
the server and a `closeFn` that closes the identity handle and then the
campaign. `vtt serve`'s `RunE`, on SIGINT or SIGTERM, calls `srv.Shutdown`
under `serveShutdownTimeout`, then `srv.Close`, then `closeFn`, whether or not
a connection is still unwinding. `http.Server.Shutdown` waits for HTTP
handlers and not for hijacked connections, which every WebSocket connection
is, so a connection mid-teardown can see its handles closed under it. The gap
is accepted by the owner's ruling of 2026-10-15, which closes its entry in
`docs/verification-debt.md`: the process exits once `RunE` returns, and
nothing the connection sends in the gap is half-written: it lands whole, is
refused, or is cut off by the exit before it reaches the log.
`cmd/vtt/serve_e2e_test.go` closes its one connection before `Shutdown`.

## Consequences

- A credential that does not verify is refused with 401 before any frame, so a
  client sees no partial connection.
- A malformed or oversized inbound frame ends the connection that sent it; a
  client that reconnects continues from its `after`, in the world, or in the
  log its `log` names while it may still watch it (SPEC-015).
- A pong not answered within the budget ends the connection with no close
  frame, and a ping is not a clock: nothing may be inferred from a ping that
  does not arrive while frames are flowing.
- A presence frame may be dropped for a connection that does not drain within
  the budget; the next snapshot repairs it, so a client applies snapshots as
  replacements and deltas in the order received.
- A player's or a spectator's head is a sequence of the character log it
  opened on, never the world's, and is the cursor when that log holds nothing
  newer; what a client waiting for it does at a switch is SPEC-007's.
- Every frame a connection receives was queued by one goroutine per source and
  written by one writer, so a client may rely on queue order and never on
  arrival timing across kinds (SPEC-007).
- A process shutdown may close the store under a connection still unwinding.
  `vtt serve` accepts that by the ruling above; any other caller of `closeFn`
  closes every connection first or accepts the race.

## Requirements

VTT-080, VTT-081, VTT-082, VTT-083, VTT-084, VTT-085, VTT-087,
VTT-088, VTT-089, VTT-090, VTT-091, VTT-092, VTT-093, VTT-094, VTT-095,
VTT-096, VTT-097, VTT-098, VTT-099, VTT-100, VTT-101, VTT-102, VTT-103,
VTT-104, VTT-105, VTT-106, VTT-107, VTT-108, VTT-109, VTT-110, VTT-378,
VTT-384, VTT-906, VTT-907, VTT-924.
