package gateway

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/artlib"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"github.com/PatrikLager/vtt-platform/internal/mapdef"
	"github.com/PatrikLager/vtt-platform/internal/perceive"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// Keep the drain on flush: it is what `for b := range out` gave for free, and
// nothing on the socket can observe its loss (SPEC-011).
func writeUntilFlushed(out <-chan []byte, flush <-chan struct{}, write func([]byte) bool) {
	for {
		select {
		case b := <-out:
			if !write(b) {
				return
			}
		case <-flush:
			for {
				select {
				case b := <-out:
					if !write(b) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

// Keep it slack for a bursty reader, never a limit on how far behind a connection
// may fall: the store drops a subscriber only on no progress (SPEC-011).
const gatewayBuffer = 256

// Keep it numerically in step with store.SubscriberNoProgressTimeout: gateway
// does not import store, and New gives writeTimeout the same figure (SPEC-011).
const gatewayNoProgress = 30 * time.Second

// Keep the read limit pinned in handleWS: the library's default is the same figure
// today and may move; every per-field cap in internal/engine is stricter (SPEC-011).
const maxWSFrameBytes = 32768

// Server is the WebSocket and HTTP gateway over one open Campaign and
// identity DB (SPEC-011).
type Server struct {
	campaign *campaign.Campaign
	ids      *identity.DB

	// Override only from this package's tests: New sets gatewayBuffer (SPEC-011).
	buffer int

	// Override only from this package's tests; zero means
	// store.SubscriberNoProgressTimeout (SPEC-011).
	noProgress time.Duration

	// Keep writeTimeout apart from noProgress: with one knob the write bound
	// fires first, and TestAWedgedConnectionIsTornDownAndOthersKeepServing
	// stops reaching the store's drop (SPEC-011).
	writeTimeout time.Duration

	// Override both only from this package's tests: New sets
	// gatewayPingInterval and gatewayPingTimeout (SPEC-011).
	pingInterval time.Duration
	pingTimeout  time.Duration

	// See EncodeFrame (SPEC-011).
	encodeFrame func(*vttv1.ServerFrame) ([]byte, error)

	// Never append presence to the log: who is online is not campaign history
	// (SPEC-007, SPEC-011).
	presence *presenceRegistry

	// Leave nil in production. TestAClientThatStopsReadingEntirelyIsTornDown
	// sets it to see a teardown its own client cannot.
	onServeDone func()

	// See WithRuleset (SPEC-012).
	ruleset *rules.Ruleset
	roller  rules.Roller

	// See WithAdventures (SPEC-012).
	adventures map[string]*adventure.Adventure

	// See WithAdventureGuides (SPEC-012).
	adventureGuides map[string]string

	// See WithStatic (SPEC-011).
	static fs.FS

	// Take mapsMu for every access once s serves; see WithMaps and mapByID
	// (SPEC-014).
	maps map[string]*mapdef.Map

	// See WithMapsDir (SPEC-014).
	mapsDir string

	// See WithArtDir (SPEC-014).
	artDir string

	// See WithCellPx (SPEC-012).
	cellPx int32

	// Guard maps with this and nothing else: mapsDir, artDir and cellPx are
	// written only before s serves (SPEC-014).
	mapsMu sync.RWMutex
}

// New constructs a Server over an already-open campaign and identity DB.
// Close both after it stops serving: the caller owns them (SPEC-011).
func New(c *campaign.Campaign, ids *identity.DB) *Server {
	return &Server{
		campaign: c, ids: ids,
		buffer: gatewayBuffer, noProgress: gatewayNoProgress, writeTimeout: gatewayNoProgress,
		pingInterval: gatewayPingInterval, pingTimeout: gatewayPingTimeout,
		presence:    newPresenceRegistry(),
		encodeFrame: EncodeFrame,
		cellPx:      DefaultCellPx,
	}
}

// WithRuleset configures s to resolve use_ability commands against rs with a
// crypto-seeded roller (SPEC-012). Do not call a With* method on a serving
// Server: they write without a lock.
func (s *Server) WithRuleset(rs *rules.Ruleset) *Server {
	s.ruleset = rs
	s.roller = rules.NewCryptoRoller()
	return s
}

// WithStatic serves fsys, the built web client, at /; without it the server is
// API-only. Take an fs.FS, not a path: cmd/vtt embeds the bundle, and go:embed
// cannot cross package directories (SPEC-011).
func (s *Server) WithStatic(fsys fs.FS) *Server {
	s.static = fsys
	return s
}

// WithAdventures configures s to serve advs via load_adventure, keyed by each
// adventure's own id (SPEC-012).
func (s *Server) WithAdventures(advs map[string]*adventure.Adventure) *Server {
	s.adventures = advs
	return s
}

// WithMaps sets the maps s starts with, keyed by each map's own id and
// validated by the caller (SPEC-014).
func (s *Server) WithMaps(m map[string]*mapdef.Map) *Server {
	s.maps = m
	return s
}

// WithMapsDir names the campaign's maps directory, where a load_map looks for a
// map s does not hold (SPEC-014).
func (s *Server) WithMapsDir(dir string) *Server {
	s.mapsDir = dir
	return s
}

// WithArtDir names the campaign's art directory, which every map load resolves
// art against (SPEC-014).
func (s *Server) WithArtDir(dir string) *Server {
	s.artDir = dir
	return s
}

// WithCellPx sets how many pixels one grid square of this campaign occupies
// (SPEC-012).
func (s *Server) WithCellPx(px int32) *Server {
	s.cellPx = px
	return s
}

// Handler returns the http.Handler for every route the gateway serves (SPEC-011).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handleHealthz)
	mux.HandleFunc("/ws", s.handleWS)
	// Keep the patterns method-qualified: a POST to a read route must be a 405.
	mux.HandleFunc("POST /join", s.handleJoin)

	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /api/ruleset", s.handleRuleset)
	mux.HandleFunc("GET /api/ruleset/guide", s.handleRulesetGuide)
	mux.HandleFunc("GET /api/derived", s.handleDerived)
	mux.HandleFunc("GET /api/join-link", s.handleJoinLink)
	mux.HandleFunc("GET /api/participants", s.handleParticipants)
	mux.HandleFunc("GET /api/adventures", s.handleAdventures)
	mux.HandleFunc("GET /api/adventures/{id}/guide", s.handleAdventureGuide)
	mux.HandleFunc("GET /api/maps", s.handleMaps)
	// Keep {file} single-segment: net/http's wildcard does not match across "/", and
	// art/ is flat (handleArtFile).
	mux.HandleFunc("GET /api/art/{file}", s.handleArtFile)

	// Keep the bundle last and at the bare "/": the most specific pattern wins, so no
	// API route falls into it. Unauthenticated on purpose: the program is public and
	// every route it calls is not (SPEC-011).
	if s.static != nil {
		mux.Handle("/", http.FileServerFS(s.static))
	}
	return mux
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// handleWS must verify the token before websocket.Accept: a refused credential
// gets an ordinary 401 and is never upgraded (SPEC-011).
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	after, err := parseAfter(r.URL.Query().Get("after"))
	if err != nil {
		http.Error(w, "gateway: invalid after parameter", http.StatusBadRequest)
		return
	}

	p, err := s.ids.Verify(r.URL.Query().Get("token"))
	if err != nil {
		http.Error(w, "gateway: unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has written the HTTP error; add nothing.
	}
	// Pin the read limit: the library's default is unpinned (SPEC-011).
	conn.SetReadLimit(maxWSFrameBytes)

	s.serve(r.Context(), conn, p, after, r.URL.Query().Get("log"))
}

func parseAfter(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	return strconv.ParseInt(raw, 10, 64)
}

// SPEC-011 holds this lifecycle. Keep every write on outCh: the read loop, the
// pump, the presence registry and the head frame hand bytes to one writer.
func (s *Server) serve(ctx context.Context, conn *websocket.Conn, p *identity.Participant, after int64, named string) {
	defer func() { _ = conn.CloseNow() }()
	if s.onServeDone != nil {
		defer s.onServeDone()
	}

	sub, catchUpHead, err := openSeat(s.campaign, s.ruleset, p, named, after, s.buffer, s.noProgress)
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "gateway: subscribe failed")
		return
	}

	outCh := make(chan []byte, s.buffer)
	// Never close outCh: presence sends outside the registry lock, and closing a
	// channel under a parked sender panics that goroutine. flush is the writer's
	// stop signal (SPEC-011).
	flush := make(chan struct{})
	writerDone := make(chan struct{})
	// Keep activity declared here: the pinger reads it from a third goroutine
	// (keepalive.go).
	var activity writeActivity
	go func() {
		defer close(writerDone)
		write := stampedWrite(&activity, func(b []byte) bool {
			// Keep this write bounded: a client that stops reading otherwise parks the
			// writer, the pump and the read loop forever, and shutdown waits on the pump,
			// which waits on this (SPEC-011).
			wctx, wcancel := context.WithTimeout(ctx, s.writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, b)
			wcancel()
			return err == nil
		})
		writeUntilFlushed(outCh, flush, write)
	}()

	// Queue the head first, before any entry, and unconditionally, head 0 included
	// (SPEC-007, SPEC-011).
	b, err := s.encodeFrame(&vttv1.ServerFrame{
		Frame: &vttv1.ServerFrame_CatchUpHead{CatchUpHead: &vttv1.CatchUpHead{HeadSequence: catchUpHead}},
	})
	if err != nil {
		// Fail closed: a connection that cannot announce its head hangs a caller with no
		// deadline (`vtt state dump`). Stop the writer first so it cannot outlive the
		// connection.
		sub.close()
		close(flush)
		<-writerDone
		_ = conn.Close(websocket.StatusInternalError, "gateway: encode catch-up head failed")
		return
	}
	select {
	case outCh <- b:
	case <-ctx.Done():
	}

	// Join presence after the head and before the pump, so the joiner is in its
	// own snapshot (SPEC-011).
	pc := &presenceConn{
		participantID: p.ID,
		displayName:   p.Name,
		out:           outCh,
		rejudge:       make(chan struct{}, 1),
		done:          make(chan struct{}),
	}
	// Keep the snapshot built and queued inside joinAndSend's critical section:
	// enqueued after, a delta can overtake it and leave a ghost.
	firstConnection := s.presence.joinAndSend(pc, func(present []*vttv1.PresenceChanged) []byte {
		b, err := s.encodeFrame(&vttv1.ServerFrame{
			Frame: &vttv1.ServerFrame_PresenceSnapshot{
				PresenceSnapshot: &vttv1.PresenceSnapshot{Present: present},
			},
		})
		if err != nil {
			return nil
		}
		return b
	})

	// Safe to reach twice: leave is idempotent and closes pc.done behind its own
	// membership check.
	leavePresence := func() {
		if last := s.presence.leave(pc); last {
			s.announceDeparture(pc)
		}
	}
	defer leavePresence()

	// closing tells the pump that its end is shutdown's doing, not the store's
	// no-progress drop or the campaign's close; set it before stopping the pump.
	var closing atomic.Bool

	// Keep the pump the only producer of this connection's entries and switches: a
	// switch applied from the command goroutine reorders them (handleSetViewpoint,
	// perchBox).
	perches := newPerchBox()
	stopPump := make(chan struct{})

	pumpDone := make(chan struct{})
	go func() {
		defer close(pumpDone)
		defer sub.close()
		s.pump(sub, p, perches, pc.rejudge, stopPump, outCh, writerDone, conn, &closing)
	}()

	// Announce after the pump is running, and synchronously: before it, N wedged
	// peers cost the joiner N budgets; in a goroutine, a fast disconnect lets
	// DISCONNECTED overtake CONNECTED (SPEC-011).
	if firstConnection {
		s.announcePresence(pc)
	}

	// Keep this order: leave presence, mark closing, stop the pump, drain it, flush
	// the writer. close(flush) has one caller per path; closing a channel twice
	// panics.
	shutdown := func() {
		// Leave first: pc.done lets a fan-out holding this connection abandon it
		// before the writer stops (SPEC-011).
		leavePresence()
		closing.Store(true)
		close(stopPump)
		<-pumpDone
		close(flush)
		<-writerDone
	}

	// Start the pinger after the hand-rolled teardowns above: a CloseNow from here
	// would pre-empt their reasoned Close (keepalive.go).
	stopPing := make(chan struct{})
	defer close(stopPing)
	go pingUntilStopped(ctx, s.pingInterval, s.pingTimeout, stopPing,
		activity.busy, conn.Ping, func() { _ = conn.CloseNow() })

	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			shutdown()
			return
		}

		cmd, err := DecodeCommand(raw)
		if err != nil {
			// Close only this connection, with a reason (SPEC-011).
			shutdown()
			_ = conn.Close(websocket.StatusPolicyViolation, "gateway: malformed frame")
			return
		}

		// Re-resolve on every command: a revoked credential ends here, not at the
		// reconnect (SPEC-009, VTT-032). The pump re-resolves on delivery for the
		// same reason; change both or neither.
		now, err := s.ids.Lookup(p.ID)
		if errors.Is(err, identity.ErrInvalidToken) {
			// Revoked or gone: close, there is nothing left this connection may do (VTT-032).
			shutdown()
			_ = conn.Close(websocket.StatusPolicyViolation, credentialGone)
			return
		}

		// Any other lookup error is operational: refuse the command and keep the
		// connection (VTT-033). A dead writer, seen on the result's writerDone arm,
		// costs the connection.
		result := s.answerCommand(now, err, cmd, perches, sub)
		b, err := EncodeFrame(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_Result{Result: result}})
		if err != nil {
			continue
		}
		select {
		case outCh <- b:
		case <-writerDone:
			shutdown()
			return
		}
	}
}

// pump is the one producer of a connection's entries, ViewpointChanged and
// WatchableChanged frames (SPEC-011). Return with the socket closed by reason,
// or let it fall through to CloseNow.
func (s *Server) pump(sub *seat, p *identity.Participant, perches *perchBox, rejudge <-chan struct{},
	stop <-chan struct{}, outCh chan<- []byte, writerDone <-chan struct{}, conn *websocket.Conn,
	closing *atomic.Bool) {
	ps := &pumpState{s: s, sub: sub, id: p.ID, lookup: s.ids.Lookup, outCh: outCh, writerDone: writerDone,
		conn: conn, closing: closing}
	if ps.revoked() {
		return
	}
	// Re-judge after the opening announcement, never before it (SPEC-007).
	if sub.wake != nil && (!ps.tell() || !ps.announce() || !ps.moved(sub.recheck())) {
		return
	}
	for {
		select {
		case <-stop:
			return
		case <-perches.wake:
			if actorID, ok := perches.take(); ok && !ps.onPerch(actorID) {
				return
			}
		case _, ok := <-sub.wake:
			if !ok || !ps.onWake() {
				ps.lostUnless(ok)
				return
			}
		case <-rejudge:
			if !ps.onWake() {
				return
			}
		// A closed events channel is the store's drop or the campaign's close (SPEC-011).
		case env, ok := <-sub.events:
			if !ok || !ps.onEntry(env) {
				ps.lostUnless(ok)
				return
			}
		}
	}
}

// pumpState is what one pump needs between frames; touch it from that pump alone.
type pumpState struct {
	s          *Server
	sub        *seat
	id         string
	lookup     func(id string) (*identity.Participant, error)
	outCh      chan<- []byte
	writerDone <-chan struct{}
	conn       *websocket.Conn
	closing    *atomic.Bool
	lastSet    *vttv1.WatchableChanged
}

// revoked re-resolves the participant, closing on a gone credential (SPEC-009,
// VTT-032). ErrInvalidToken only: an operational failure must not drop an entry.
func (ps *pumpState) revoked() bool {
	if _, err := ps.lookup(ps.id); !errors.Is(err, identity.ErrInvalidToken) {
		return false
	}
	// conn.Close, not shutdown: shutdown waits on this pump.
	if !ps.closing.Load() {
		_ = ps.conn.Close(websocket.StatusPolicyViolation, credentialGone)
	}
	return true
}

// lostUnless force-closes for a stream that ended (ok false); a pump that
// stopped for a reason has already closed or left it to serve.
func (ps *pumpState) lostUnless(ok bool) {
	if !ok {
		ps.s.lost(ps.conn, ps.closing)
	}
}

func (ps *pumpState) announce() bool {
	return ps.s.queueFrame(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_ViewpointChanged{
		ViewpointChanged: &vttv1.ViewpointChanged{ActorId: ps.sub.shown},
	}}, ps.outCh, ps.writerDone, ps.conn, ps.closing)
}

// Queue a set before the ViewpointChanged its judgment causes, and never to a
// world seat (SPEC-015, VTT-400, VTT-401).
func (ps *pumpState) tell() bool {
	set := ps.sub.watchable
	if ps.sub.wake == nil || (ps.lastSet != nil && proto.Equal(ps.lastSet, set)) {
		return true
	}
	ps.lastSet = set
	return ps.s.queueFrame(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_WatchableChanged{
		WatchableChanged: set,
	}}, ps.outCh, ps.writerDone, ps.conn, ps.closing)
}

// moved re-checks the credential once a switch may have taken further wakes.
func (ps *pumpState) moved(switched bool, err error) bool {
	if err != nil {
		ps.s.lost(ps.conn, ps.closing)
		return false
	}
	if switched && ps.revoked() {
		return false
	}
	return ps.tell() && (!switched || ps.announce())
}

// onWake re-judges the seat after an append or a removal (VTT-348, VTT-921).
func (ps *pumpState) onWake() bool {
	if ps.revoked() {
		return false
	}
	return ps.moved(ps.sub.recheck())
}

// Re-check the right at apply time: Authorize judged an older snapshot.
func (ps *pumpState) onPerch(actorID string) bool {
	if ps.revoked() {
		return false
	}
	if actorID == ps.sub.shown || MayWatch(ps.sub.p, actorID, ps.s.campaign.Actors()) != nil {
		return true
	}
	_, err := ps.sub.watch(actorID, 0)
	return ps.moved(true, err)
}

// Re-resolve before admit and after it, which may have taken the entry's wake
// (VTT-352).
func (ps *pumpState) onEntry(env *vttv1.Envelope) bool {
	if ps.revoked() {
		return false
	}
	send, moved, err := ps.sub.admit()
	if err == nil && ps.revoked() {
		return false
	}
	if !ps.moved(moved, err) {
		return false
	}
	return !send || deliver(ps.s.encodeFrame, []*vttv1.Envelope{env}, ps.outCh, ps.writerDone, ps.conn, ps.closing)
}

// lost force-closes a socket whose stream ended without shutdown, so conn.Read
// fails and the read loop runs shutdown (SPEC-011).
func (s *Server) lost(conn *websocket.Conn, closing *atomic.Bool) {
	if !closing.Load() {
		_ = conn.CloseNow()
	}
}

// queueFrame queues one of the pump's own frames (SPEC-007, VTT-342).
func (s *Server) queueFrame(frame *vttv1.ServerFrame, outCh chan<- []byte, writerDone <-chan struct{},
	conn *websocket.Conn, closing *atomic.Bool) bool {
	b, err := s.encodeFrame(frame)
	if err != nil {
		if !closing.Load() {
			_ = conn.Close(websocket.StatusInternalError, "gateway: encode failed")
		}
		return false
	}
	select {
	case outCh <- b:
		return true
	case <-writerDone:
		return false
	}
}

// Keep the kind clipped: it is the one author-written string this function
// renders, and a Blocked reason that interpolates a map file's text needs the
// same clip (SPEC-013).
func describeBlockage(why string) string {
	if kind, ok := strings.CutPrefix(why, "scenery: "); ok {
		return "something (a " + artlib.Clip(kind, artlib.MaxFragment) + ") is in the way"
	}
	if strings.HasPrefix(why, "unknown scene ") {
		return "that destination is not part of any scene this table has created"
	}
	return why
}

// Never enqueue a frame here: the pump is the only producer of a connection's
// envelopes (SPEC-011).
func (s *Server) answerCommand(p *identity.Participant, lookupErr error, cmd *vttv1.ClientCommand,
	perches *perchBox, sub *seat) *vttv1.CommandResult {
	switch sv, isPerch := cmd.GetCommand().(*vttv1.ClientCommand_SetViewpoint); {
	case lookupErr != nil:
		// Refuse this command and keep the connection (SPEC-009, VTT-033).
		return &vttv1.CommandResult{
			RequestId: cmd.GetRequestId(),
			Ok:        false,
			Error:     "gateway: identity unavailable",
		}

	case isPerch:
		// Keep the perch out of handleCommand: it appends nothing and its effect is
		// this connection's alone (SPEC-013).
		return s.handleSetViewpoint(p, cmd, sv.SetViewpoint, perches)

	default:
		return s.handleCommand(p, cmd, sub)
	}
}

// Refuse on a nil state: authorizing against no world decides from nothing
// (SPEC-013).
// authorize also answers p as st judges them, for every later step (VTT-892).
func (s *Server) authorize(p *identity.Participant, cmd *vttv1.ClientCommand) (*engine.State, *identity.Participant, *vttv1.CommandResult) {
	requestID := cmd.GetRequestId()
	st := s.campaign.State()
	if st == nil {
		return nil, p, &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: "gateway: campaign unavailable"}
	}
	if err := Authorize(p, cmd, st); err != nil {
		return nil, p, &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	return st, roleIn(p, st.Actors), nil
}

// Hand the perch to the pump and apply nothing here: a frame emitted from this
// goroutine can land among a log's entries, out of the order the seat changed
// in (SPEC-011, SPEC-015).
func (s *Server) handleSetViewpoint(p *identity.Participant, cmd *vttv1.ClientCommand,
	req *vttv1.SetViewpoint, perches *perchBox) *vttv1.CommandResult {
	if _, _, refusal := s.authorize(p, cmd); refusal != nil {
		return refusal
	}
	perches.set(req.GetActorId())
	return &vttv1.CommandResult{RequestId: cmd.GetRequestId(), Ok: true}
}

// handleCommand runs the command path SPEC-013 states, in its order. Never
// close the connection or write to the wire here: serve owns transport
// (SPEC-011).
func (s *Server) handleCommand(p *identity.Participant, cmd *vttv1.ClientCommand, sub *seat) *vttv1.CommandResult {
	requestID := cmd.GetRequestId()

	st, p, refusal := s.authorize(p, cmd)
	if refusal != nil {
		return refusal
	}

	// Keep this after authorize: a command its sender may not issue is refused
	// as that, waiting or not (VTT-1479).
	if st.Waiting != nil && !whileWaiting[commandName(cmd)] {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: engine.ErrWaiting.Error()}
	}

	if refusal := s.unseenRefusal(requestID, cmd, st, p, sub); refusal != nil {
		return refusal
	}

	// Keep this after authorize: before it, a player asks of any square of any
	// scene whether it is a door, or of any id whether it is an actor (SPEC-013).
	if sceneID, at, actorID, ok := doorSquare(cmd); ok {
		if !st.IsDoor(sceneID, at.GetX(), at.GetY()) {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: "There is no door there."}
		}
		if _, held := st.Actors[actorID]; actorID != "" && !held {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: "There is no such character."}
		}
	}

	// Keep the validators here, for every role, before anything is written: not
	// in Authorize, since they refuse a form and not an issuer; not in ToEvent
	// (TestEveryClientCommandConverts); not in the fold (SPEC-013).
	if err := validateForm(cmd, s.ruleset); err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	// Keep this after authorize and validateForm: a player learns no id (VTT-928).
	if refusal := s.granteeRefusal(requestID, cmd, st); refusal != nil {
		return refusal
	}
	if refusal := teamRefusal(requestID, cmd, st); refusal != nil {
		return refusal
	}

	// Dispatch these before ToEvent: each appends its events in one append, or
	// nothing (SPEC-012, SPEC-013).
	if r, dispatched := s.handleUse(requestID, cmd, st, p); dispatched {
		return r
	}
	if r, dispatched := s.handleSheetChange(requestID, cmd, st, p); dispatched {
		return r
	}
	if la, ok := cmd.GetCommand().(*vttv1.ClientCommand_LoadAdventure); ok {
		return s.handleLoadAdventure(requestID, la.LoadAdventure, st, p)
	}
	if lm, ok := cmd.GetCommand().(*vttv1.ClientCommand_LoadMap); ok {
		return s.handleLoadMap(requestID, lm.LoadMap, p)
	}
	if ra, ok := cmd.GetCommand().(*vttv1.ClientCommand_RemoveActor); ok {
		return s.handleRemoveActor(requestID, ra.RemoveActor, st, p)
	}
	if rp, ok := cmd.GetCommand().(*vttv1.ClientCommand_RemoveParticipant); ok {
		return s.handleRemoval(requestID, rp.RemoveParticipant, st, p)
	}
	if pp, ok := cmd.GetCommand().(*vttv1.ClientCommand_PromoteParticipant); ok {
		return s.handlePromotion(requestID, pp.PromoteParticipant, st, p)
	}
	// Answer these two without ToEvent: they append nothing (SPEC-007).
	if d, ok := cmd.GetCommand().(*vttv1.ClientCommand_SetJoinDoor); ok {
		return s.handleJoinDoor(requestID, d.SetJoinDoor)
	}
	if _, ok := cmd.GetCommand().(*vttv1.ClientCommand_RotateJoinLink); ok {
		return s.handleRotateJoinLink(requestID)
	}

	env, err := ToEvent(cmd, p)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}

	// Keep the backfill here: engine.Apply refuses a TokenMoved with no SceneId
	// and never reads From, and nothing after this point holds both the pre-move
	// token and the envelope (VTT-160).
	if tm, ok := env.Payload.(*vttv1.Envelope_TokenMoved); ok {
		if tok, ok := st.Tokens[tm.TokenMoved.GetTokenId()]; ok {
			tm.TokenMoved.SceneId = tok.SceneID
			tm.TokenMoved.From = &vttv1.GridPosition{X: tok.X, Y: tok.Y}
		}
	}
	voice(env, cmd, p, st)

	seq, err := s.campaign.Append(env)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	// After the append, never before: a refused change announces nothing (VTT-924).
	s.reannounceControlChange(cmd)
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: seq}
}

// unseenRefusal refuses a player what their character does not see. Keep it the
// player's alone: the DM and the agent author the world (SPEC-013).
func (s *Server) unseenRefusal(requestID string, cmd *vttv1.ClientCommand, st *engine.State,
	p *identity.Participant, sub *seat) *vttv1.CommandResult {
	if p.Role != identity.RolePlayer {
		return nil
	}
	if mt, ok := cmd.GetCommand().(*vttv1.ClientCommand_MoveToken); ok {
		if tok, known := st.Tokens[mt.MoveToken.GetTokenId()]; known {
			to := mt.MoveToken.GetTo()
			// Ask sight FIRST and answer with one string: a refusal that varies with
			// the occupant is a terrain oracle
			// (TestAPlayerCannotProbeTheDarkWithMoveCommands).
			if !canSee(sub.judgedBy(p, st.Actors), st, tok.SceneID, to) {
				return &vttv1.CommandResult{
					RequestId: requestID, Ok: false,
					Error: "You cannot move there: you cannot see that square.",
				}
			}
			// Name the obstruction only here, after sight: this player has been sent
			// this square's terrain (SPEC-013).
			if blocked, why := st.Blocked(tok.SceneID, to.GetX(), to.GetY()); blocked {
				return &vttv1.CommandResult{
					RequestId: requestID, Ok: false,
					Error: "You cannot move there: " + describeBlockage(why) + ".",
				}
			}
		}
	}
	// Answer a target these eyes do not see as one naming no actor, before
	// Resolve: any other answer tells the player that the id exists (VTT-472).
	if ua, ok := cmd.GetCommand().(*vttv1.ClientCommand_UseAbility); ok {
		eyes := perceive.Eyes{Shoulder: sub.judgedBy(p, st.Actors)}
		for _, tid := range ua.UseAbility.GetTargetIds() {
			if !perceive.SeesActor(eyes, st, tid) {
				return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: rules.UnknownTarget(tid).Error()}
			}
		}
	}
	return nil
}

func (s *Server) handleUse(requestID string, cmd *vttv1.ClientCommand, st *engine.State,
	p *identity.Participant) (*vttv1.CommandResult, bool) {
	if ua, ok := cmd.GetCommand().(*vttv1.ClientCommand_UseAbility); ok {
		return s.handleUseAbility(requestID, ua.UseAbility, st, p), true
	}
	if r, ok := cmd.GetCommand().(*vttv1.ClientCommand_ReplyToQuestion); ok {
		return s.handleReply(requestID, r.ReplyToQuestion, st, p), true
	}
	if b, ok := cmd.GetCommand().(*vttv1.ClientCommand_BreakOffUse); ok {
		return s.handleBreakOff(requestID, b.BreakOffUse, st, p), true
	}
	return nil, false
}

func (s *Server) handleSheetChange(requestID string, cmd *vttv1.ClientCommand, st *engine.State,
	p *identity.Participant) (*vttv1.CommandResult, bool) {
	if _, ok := cmd.GetCommand().(*vttv1.ClientCommand_AddReference); ok {
		return s.handleReferenceChange(requestID, cmd, st, p), true
	}
	if _, ok := cmd.GetCommand().(*vttv1.ClientCommand_ChangeReference); ok {
		return s.handleReferenceChange(requestID, cmd, st, p), true
	}
	if _, ok := cmd.GetCommand().(*vttv1.ClientCommand_RemoveReference); ok {
		return s.handleRemoveReference(requestID, cmd, st, p), true
	}
	return nil, false
}

// reannounceControlChange re-announces whom a grant or revocation names (VTT-906).
func (s *Server) reannounceControlChange(cmd *vttv1.ClientCommand) {
	if g, ok := cmd.GetCommand().(*vttv1.ClientCommand_GrantActorControl); ok {
		s.reannounce(g.GrantActorControl.GetParticipantId())
	}
	if r, ok := cmd.GetCommand().(*vttv1.ClientCommand_RevokeActorControl); ok {
		s.reannounce(r.RevokeActorControl.GetParticipantId())
	}
}

// Add each command's form validator here, for every role (SPEC-013).
func validateForm(cmd *vttv1.ClientCommand, rs *rules.Ruleset) error {
	switch c := cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_GrantActorControl:
		return validateGrantActorControl(c.GrantActorControl)
	case *vttv1.ClientCommand_AddActor:
		return validateAddActorWith(c.AddActor, rs)
	case *vttv1.ClientCommand_AddReference:
		return validateAddReference(c.AddReference, rs)
	case *vttv1.ClientCommand_UpsertNote:
		return validateUpsertNote(c.UpsertNote)
	}
	return nil
}

func doorSquare(cmd *vttv1.ClientCommand) (string, *vttv1.GridPosition, string, bool) {
	switch c := cmd.GetCommand().(type) {
	case *vttv1.ClientCommand_OpenDoor:
		return c.OpenDoor.GetSceneId(), c.OpenDoor.GetAt(), c.OpenDoor.GetActorId(), true
	case *vttv1.ClientCommand_CloseDoor:
		return c.CloseDoor.GetSceneId(), c.CloseDoor.GetAt(), c.CloseDoor.GetActorId(), true
	}
	return "", nil, "", false
}

// announcePresence tells every other connection that pc's participant arrived
// (SPEC-011). Drop the frame on an encode failure, never the connection:
// presence is repaired by the next snapshot.
func (s *Server) announcePresence(pc *presenceConn) {
	b, err := s.encodeFrame(&vttv1.ServerFrame{
		Frame: &vttv1.ServerFrame_PresenceChanged{
			PresenceChanged: &vttv1.PresenceChanged{
				ParticipantId: pc.participantID,
				DisplayName:   pc.displayName,
				State:         vttv1.PresenceState_PRESENCE_STATE_CONNECTED,
			},
		},
	})
	if err != nil {
		return
	}
	// Pass revoked(): presence does not run through the pump, so this is where a
	// revoked participant stops hearing it (SPEC-009, VTT-032).
	s.presence.broadcast(pc, b, s.revoked())
}

// announceDeparture announces pc's participant gone only while no connection
// of theirs remains (SPEC-011, announceIfAbsent).
func (s *Server) announceDeparture(pc *presenceConn) {
	// Resolve revoked here, before announceIfAbsent, even for a departure it
	// suppresses: an identity read inside it holds the registry's locks
	// (SPEC-011).
	deny := s.revoked()
	s.presence.announceIfAbsent(pc.participantID, deny, func() []byte {
		b, err := s.encodeFrame(&vttv1.ServerFrame{
			Frame: &vttv1.ServerFrame_PresenceChanged{
				PresenceChanged: &vttv1.PresenceChanged{
					ParticipantId: pc.participantID,
					DisplayName:   pc.displayName,
					State:         vttv1.PresenceState_PRESENCE_STATE_DISCONNECTED,
				},
			},
		})
		if err != nil {
			return nil
		}
		return b
	})
}

// revoked answers the connected participants whose Lookup is ErrInvalidToken
// (SPEC-009). Never call it under the registry's locks (SPEC-011).
func (s *Server) revoked() map[string]bool {
	var out map[string]bool
	for _, id := range s.presence.participantIDs() {
		if _, err := s.ids.Lookup(id); errors.Is(err, identity.ErrInvalidToken) {
			if out == nil {
				out = make(map[string]bool, 1)
			}
			out[id] = true
		}
	}
	return out
}

// reannounce re-announces a participant to every unrevoked connection, theirs
// included (SPEC-009, VTT-032, VTT-906).
func (s *Server) reannounce(participantID string) {
	// Resolve revoked out here, never under the registry's locks; resolve the name,
	// encode and send inside, or an unwinding connection leaves a ghost (SPEC-011).
	s.presence.announceIfPresent(participantID, s.revoked(), func(name string) []byte {
		b, err := s.encodeFrame(&vttv1.ServerFrame{
			Frame: &vttv1.ServerFrame_PresenceChanged{
				PresenceChanged: &vttv1.PresenceChanged{
					ParticipantId: participantID,
					DisplayName:   name,
					State:         vttv1.PresenceState_PRESENCE_STATE_CONNECTED,
				},
			},
		})
		if err != nil {
			return nil
		}
		return b
	})
}

// handleRemoveActor appends the batch SPEC-017 states. Check nothing here: the
// fold refuses an unknown actor and a token placed after st was read, and a
// refused batch appends nothing.
func (s *Server) handleRemoveActor(requestID string, cmd *vttv1.RemoveActor,
	st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	var tokenIDs []string
	for id, tok := range st.Tokens {
		if tok.ActorID == cmd.GetActorId() {
			tokenIDs = append(tokenIDs, id)
		}
	}
	sort.Strings(tokenIDs)

	envs := make([]*vttv1.Envelope, 0, len(tokenIDs)+1)
	for _, id := range tokenIDs {
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_TokenRemoved{
			TokenRemoved: &vttv1.TokenRemoved{TokenId: id}}})
	}
	envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorRemoved{
		ActorRemoved: &vttv1.ActorRemoved{ActorId: cmd.GetActorId()}}})

	// Stamp the four fields the batch leaves zero: store.AppendBatch requires an
	// EventId (SPEC-017).
	now := timestamppb.Now()
	for _, env := range envs {
		id, err := newEventID()
		if err != nil {
			return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
		}
		env.EventId = id
		env.ParticipantId = p.ID
		env.ActorRole = string(p.Role)
		env.OccurredAt = now
	}

	firstSeq, err := s.campaign.AppendBatch(envs)
	if err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	// Read st's controllers: the state after the append holds no actor (VTT-906).
	for _, id := range st.Actors[cmd.GetActorId()].GetControllerIds() {
		s.reannounce(id)
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: firstSeq}
}

// handleRemoval applies remove_participant (SPEC-009).
// Keep the order: revoke, signal, then append, so the removed participant's
// connections close before the batch can reach them (VTT-566), and a refused
// removal appends nothing (VTT-162).
func (s *Server) handleRemoval(requestID string, req *vttv1.RemoveParticipant,
	st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	refused := func(msg string) *vttv1.CommandResult {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: msg}
	}
	target, err := s.ids.Lookup(req.GetParticipantId())
	if err != nil {
		return refused(err.Error())
	}
	if target.Role == identity.RoleDM || target.Role == identity.RoleAgent {
		return refused("gateway: not authorized: a dm or an agent cannot be removed")
	}

	envs, err := controlRevocations(st, target.ID, p)
	if err != nil {
		return refused(err.Error())
	}

	if err := s.ids.Revoke(target.ID); err != nil {
		return refused(err.Error())
	}
	s.presence.rejudge(target.ID)
	if len(envs) == 0 {
		return &vttv1.CommandResult{RequestId: requestID, Ok: true}
	}
	firstSeq, err := s.campaign.AppendBatch(envs)
	if err != nil {
		return refused(err.Error())
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: firstSeq}
}

// handleJoinDoor applies set_join_door (SPEC-009).
func (s *Server) handleJoinDoor(requestID string, req *vttv1.SetJoinDoor) *vttv1.CommandResult {
	var open bool
	switch req.GetDoor() {
	case vttv1.JoinDoor_JOIN_DOOR_OPEN:
		open = true
	case vttv1.JoinDoor_JOIN_DOOR_CLOSED:
		open = false
	default:
		// Refuse, never default: guessing open admits strangers and guessing
		// closed locks the table out (SPEC-009, JoinDoor).
		return &vttv1.CommandResult{
			RequestId: requestID,
			Ok:        false,
			Error:     "gateway: set_join_door must say open or closed",
		}
	}
	// Pass the limit through as it came: SetJoinOpen owns the default (SPEC-009).
	if err := s.ids.SetJoinOpen(open, int(req.GetAdmitLimit())); err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	return &vttv1.CommandResult{RequestId: requestID, Ok: true}
}

// handleRotateJoinLink applies rotate_join_link (SPEC-009).
func (s *Server) handleRotateJoinLink(requestID string) *vttv1.CommandResult {
	if _, err := s.ids.RotateJoinSecret(); err != nil {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: err.Error()}
	}
	// Never return the secret here: a result travels the channel every
	// participant's frames use, and the DM reads it from GET /api/join-link
	// (SPEC-009).
	return &vttv1.CommandResult{RequestId: requestID, Ok: true}
}

// handlePromotion applies promote_participant: "Make spectator" (VTT-896).
func (s *Server) handlePromotion(requestID string, req *vttv1.PromoteParticipant,
	st *engine.State, p *identity.Participant) *vttv1.CommandResult {
	refused := func(msg string) *vttv1.CommandResult {
		return &vttv1.CommandResult{RequestId: requestID, Ok: false, Error: msg}
	}
	// Refuse a dm or agent target here: Authorize does no I/O and cannot read the
	// target's role (SPEC-009, VTT-026).
	target, err := s.ids.Lookup(req.GetParticipantId())
	if err != nil {
		return refused(err.Error())
	}
	if target.Role == identity.RoleDM || target.Role == identity.RoleAgent {
		return refused("gateway: not authorized: a dm or agent cannot be demoted by a promotion")
	}
	envs, err := controlRevocations(st, target.ID, p)
	if err != nil {
		return refused(err.Error())
	}
	if len(envs) == 0 {
		return &vttv1.CommandResult{RequestId: requestID, Ok: true}
	}
	firstSeq, err := s.campaign.AppendBatch(envs)
	if err != nil {
		return refused(err.Error())
	}
	s.reannounce(target.ID)
	return &vttv1.CommandResult{RequestId: requestID, Ok: true, Sequence: firstSeq}
}

// Keep removal and promotion on controlRevocations (VTT-896, VTT-897).
func controlRevocations(st *engine.State, targetID string, by *identity.Participant) ([]*vttv1.Envelope, error) {
	var actorIDs []string
	for id, a := range st.Actors {
		if slices.Contains(a.GetControllerIds(), targetID) {
			actorIDs = append(actorIDs, id)
		}
	}
	sort.Strings(actorIDs)
	envs := make([]*vttv1.Envelope, 0, len(actorIDs))
	now := timestamppb.Now()
	for _, actorID := range actorIDs {
		id, err := newEventID()
		if err != nil {
			return nil, err
		}
		envs = append(envs, &vttv1.Envelope{
			EventId: id, ParticipantId: by.ID, ActorRole: string(by.Role), OccurredAt: now,
			Payload: &vttv1.Envelope_ActorControlRevoked{ActorControlRevoked: &vttv1.ActorControlRevoked{
				ActorId: actorID, ParticipantId: targetID}},
		})
	}
	return envs, nil
}

// Keep credentialGone the reason contract/testdata/credential_close.json holds: a
// browser window reads it as its participant's removal (VTT-572).
const credentialGone = "gateway: credential no longer valid"

// Keep these two apart: deliver closes with a reason for errEncodeFrame alone
// (SPEC-011).
var (
	errEncodeFrame = errors.New("gateway: encode event frame")
	errWriterGone  = errors.New("gateway: writer stopped")
)

// Keep closing a pointer: it is serve's own atomic, and vet refuses a copy.
func deliver(encode func(*vttv1.ServerFrame) ([]byte, error), envs []*vttv1.Envelope,
	outCh chan<- []byte, writerDone <-chan struct{}, conn *websocket.Conn, closing *atomic.Bool) bool {
	err := enqueueEvents(encode, envs, outCh, writerDone)
	if err == nil {
		return true
	}
	// errWriterGone needs no close: serve's deferred CloseNow disposes of it.
	if errors.Is(err, errEncodeFrame) && !closing.Load() {
		_ = conn.Close(websocket.StatusInternalError, "gateway: encode failed")
	}
	return false
}

// Stop at the first failure, never skip: an envelope after a skipped one may not
// fold for the client (SPEC-011). Keep the encoder injected, or the error arm is
// unreachable by wiring.
func enqueueEvents(encode func(*vttv1.ServerFrame) ([]byte, error), envs []*vttv1.Envelope, outCh chan<- []byte, writerDone <-chan struct{}) error {
	for _, pe := range envs {
		b, err := encode(&vttv1.ServerFrame{Frame: &vttv1.ServerFrame_Event{Event: pe}})
		if err != nil {
			return fmt.Errorf("%w: sequence %d: %w", errEncodeFrame, pe.GetSequence(), err)
		}
		select {
		case outCh <- b:
		case <-writerDone:
			return errWriterGone
		}
	}
	return nil
}
