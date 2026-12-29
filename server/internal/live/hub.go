package live

// hub.go: the connections of this server, presence, and the delivery of events to the
// connections.
//
// Numbered events are kept in the database (events.go). This server delivers the new ones of each workspace
// that has a connection here, in order (deliverNew).
//
// Locking rule: the hub's state mutex is never held across a database call. A writer that must publish in
// commit order takes WriteLock before it begins its database transaction.

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
)

const (
	// QueuedFrames is how many frames may wait for one connection. A connection that falls further behind is
	// closed; it reconnects and gets a replay.
	QueuedFrames = 256
	// How long a member stays online after the last connection closed, so a page reload does not show as
	// offline and online again.
	offlineGrace = 10 * time.Second
	// Heartbeat is how often the socket pings a connection; a live one answers each ping.
	Heartbeat = 25 * time.Second
	// How long after a connection was last heard from the user can still be at its tab.
	heardWindow = 35 * time.Second
	// The newest signals a tab holds for TakeHeld; the older ones go.
	heldSignals = 20
	// How long a server that stops waits for its connections to send their close frames.
	closeWait = 5 * time.Second
	// Access checks that may wait for the sockets; one that falls behind checks at once.
	queuedRevalidations = 64
)

// Frame is a frame for a connection. Events have their number, so a connection can skip the ones its replay
// already had; signals have Seq 0.
type Frame struct {
	Seq  uint64
	Text string
}

// Hub is the live hub of one database (LiveHub).
type Hub struct {
	database *db.Database

	mu         sync.Mutex
	workspaces map[id.ID]*workspace

	// The write lock of each workspace that has a write now.
	writeLocks keyedLocks
	// One delivery at a time for each workspace, so its events go out in order.
	deliveryLocks keyedLocks

	nextConnection atomic.Uint64
	offlineGrace   time.Duration
	heardWindow    time.Duration

	// Closed when the server stops: every connection closes with 1012.
	stopping     chan struct{}
	stopOnce     sync.Once
	serving      sync.WaitGroup
	revalidateMu sync.Mutex
	revalidate   map[chan *id.ID]struct{}
}

type workspace struct {
	connections map[uint64]*connection
	// Members whose last connection here closed a moment ago; still online. The value is that connection, so
	// only its own timer takes the member offline.
	leaving map[id.ID]uint64
	// What each online member set for themselves.
	statuses map[id.ID]UserStatus
	// The number of the last event delivered here; nil while no connection here needs them.
	delivered *uint64
}

func newWorkspace() *workspace {
	return &workspace{
		connections: map[uint64]*connection{},
		leaving:     map[id.ID]uint64{},
		statuses:    map[id.ID]UserStatus{},
	}
}

type connection struct {
	userID id.ID
	// The member was a guest when it connected; the socket closes (and the client reconnects) when the role
	// changes.
	guest  bool
	frames chan Frame
	// The tab had no input for a while.
	idle bool
	// The window of the tab has been out of focus for a while.
	away bool
	// When the client last sent something (a frame, or the answer to a ping).
	heard time.Time
	// The held signals the tab got, oldest first.
	held []heldSignal
}

// heldSignal is a signal a tab got while the user was at it, and when.
type heldSignal struct {
	at    time.Time
	event json.RawMessage
}

func (c *connection) active(window time.Duration) bool {
	return !c.idle && !c.away && time.Since(c.heard) <= window
}

// Shown is what the others see of a member who does not show as offline.
type Shown struct {
	UserID id.ID `json:"user_id"`
	// online, idle or dnd.
	Status    string            `json:"status"`
	Emoji     *string           `json:"emoji"`
	Text      *string           `json:"text"`
	ExpiresAt *timestamp.Millis `json:"expires_at"`
}

func (s *Shown) equal(o *Shown) bool {
	if s == nil || o == nil {
		return s == o
	}
	return s.UserID == o.UserID && s.Status == o.Status && eqPtr(s.Emoji, o.Emoji) && eqPtr(s.Text, o.Text) &&
		eqPtr(s.ExpiresAt, o.ExpiresAt)
}

// Attached is a new connection: its frames, and the members who show as online when it connected.
type Attached struct {
	ID     uint64
	Frames <-chan Frame
	// Presence is sorted by user id; empty for a guest.
	Presence []Shown
}

func (w *workspace) onlineHere(userID id.ID) bool {
	if _, ok := w.leaving[userID]; ok {
		return true
	}
	for _, c := range w.connections {
		if c.userID == userID {
			return true
		}
	}
	return false
}

func (w *workspace) isOnline(userID id.ID) bool {
	return w.onlineHere(userID)
}

func (w *workspace) online() []id.ID {
	seen := map[id.ID]struct{}{}
	for _, c := range w.connections {
		seen[c.userID] = struct{}{}
	}
	for u := range w.leaving {
		seen[u] = struct{}{}
	}
	return sortedIDs(seen)
}

func sortedIDs(set map[id.ID]struct{}) []id.ID {
	users := make([]id.ID, 0, len(set))
	for u := range set {
		users = append(users, u)
	}
	slices.SortFunc(users, func(a, b id.ID) int { return compareIDs(a, b) })
	return users
}

func compareIDs(a, b id.ID) int {
	x, y := a.Bytes(), b.Bytes()
	for i := range x {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// deliver queues a frame for every connection of a recipient. A connection whose queue is full is dropped and
// its queue closed: its socket sees the closed queue and ends.
func (w *workspace) deliver(recipients Recipients, frame Frame) {
	for key, c := range w.connections {
		if !recipients.Includes(c.userID, c.guest) {
			continue
		}
		select {
		case c.frames <- frame:
		default:
			delete(w.connections, key)
			close(c.frames)
		}
	}
}

func (w *workspace) signal(recipients Recipients, text string) {
	w.deliver(recipients, Frame{Text: text})
}

// shown is what the others see of a member; nil for offline and for invisible.
func (w *workspace) shown(userID id.ID) *Shown {
	stored, ok := w.statuses[userID]
	if !ok {
		return nil
	}
	// A custom status that ended is not shown, also when it ended while the member was connected.
	status := stored.At(timestamp.Now())
	var all, idle uint32
	for _, c := range w.connections {
		if c.userID == userID {
			all++
			if c.idle {
				idle++
			}
		}
	}
	// A member is idle when every tab is. One whose last tab closed a moment ago is not.
	allIdle := all > 0 && idle == all
	var shown string
	switch status.Presence {
	case PresenceInvisible:
		return nil
	case PresenceDnd:
		shown = "dnd"
	case PresenceIdle:
		shown = "idle"
	default:
		shown = "online"
		if allIdle {
			shown = "idle"
		}
	}
	return &Shown{UserID: userID, Status: shown, Emoji: status.Emoji, Text: status.Text, ExpiresAt: status.ExpiresAt}
}

// allShown is everybody who does not show as offline.
func (w *workspace) allShown() []Shown {
	shown := []Shown{}
	for userID := range w.statuses {
		if s := w.shown(userID); s != nil {
			shown = append(shown, *s)
		}
	}
	slices.SortFunc(shown, func(a, b Shown) int { return compareIDs(a.UserID, b.UserID) })
	return shown
}

func presenceEvent(userID id.ID, shown *Shown) any {
	if shown == nil {
		return map[string]any{"type": "presence", "user_id": userID, "status": "offline"}
	}
	return struct {
		Shown
		Type string `json:"type"`
	}{*shown, "presence"}
}

var hubs sync.Map // *db.Database → *Hub

// Of is the hub of this database (one for each open database; made on first use).
func Of(database *db.Database) *Hub { return with(database, offlineGrace, heardWindow) }

// WithOfflineGrace is Of with another offline delay, if the database has no hub yet (tests).
func WithOfflineGrace(database *db.Database, grace time.Duration) *Hub {
	return with(database, grace, heardWindow)
}

// WithHeardWindow is Of with another time for which a silent connection still counts as active, if the
// database has no hub yet (tests).
func WithHeardWindow(database *db.Database, window time.Duration) *Hub {
	return with(database, offlineGrace, window)
}

// Existing is the hub of this database, if anything made one; else nil.
func Existing(database *db.Database) *Hub {
	if h, ok := hubs.Load(database); ok {
		return h.(*Hub)
	}
	return nil
}

func with(database *db.Database, grace, window time.Duration) *Hub {
	if h, ok := hubs.Load(database); ok {
		return h.(*Hub)
	}
	h := &Hub{
		database:     database,
		workspaces:   map[id.ID]*workspace{},
		offlineGrace: grace,
		heardWindow:  window,
		stopping:     make(chan struct{}),
		revalidate:   map[chan *id.ID]struct{}{},
	}
	h.nextConnection.Store(1)
	actual, loaded := hubs.LoadOrStore(database, h)
	if loaded {
		return actual.(*Hub)
	}
	return h
}

// change changes something about a member: this server's connections are told when what they see of the
// member changed. Call with h.mu held.
func (h *Hub) change(workspaceID id.ID, w *workspace, userID id.ID, change func(*workspace)) {
	before := w.shown(userID)
	change(w)
	after := w.shown(userID)
	if !before.equal(after) {
		w.signal(Workspace(), frameText("presence", presenceEvent(userID, after)))
	}
}

func (h *Hub) applyStatus(userID id.ID, status UserStatus, tellOwnTabs bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for workspaceID, w := range h.workspaces {
		if _, ok := w.statuses[userID]; !ok {
			continue
		}
		h.change(workspaceID, w, userID, func(w *workspace) { w.statuses[userID] = status })
		if tellOwnTabs {
			w.signal(Users(userID), frameText("presence", map[string]any{"type": "self"}))
		}
	}
}

func (h *Hub) signalUserHere(userID id.ID, activeOnly, hold bool, text string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	reached := false
	for _, w := range h.workspaces {
		for key, c := range w.connections {
			if c.userID != userID || (activeOnly && !c.active(h.heardWindow)) {
				continue
			}
			select {
			case c.frames <- Frame{Text: text}:
				reached = true
				if hold {
					var frame struct {
						Event json.RawMessage `json:"event"`
					}
					if json.Unmarshal([]byte(text), &frame) == nil {
						c.held = append(c.held, heldSignal{at: time.Now(), event: frame.Event})
						c.held = c.held[max(0, len(c.held)-heldSignals):]
					}
				}
			default:
				delete(w.connections, key)
				close(c.frames)
			}
		}
	}
	return reached
}

// Stopping is closed when the server stops; the connection then closes with 1012.
func (h *Hub) Stopping() <-chan struct{} { return h.stopping }

// RevalidateHere tells this server's /live and /events sockets of the workspace (all workspaces with nil) to
// check their access now. hooks.RevalidateDocs (collab) calls it.
func (h *Hub) RevalidateHere(workspaceID *id.ID) {
	h.revalidateMu.Lock()
	defer h.revalidateMu.Unlock()
	for ch := range h.revalidate {
		select {
		case ch <- workspaceID:
		default:
			// The socket fell behind: it checks at once (nil is every workspace).
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- nil:
			default:
			}
		}
	}
}

// Revalidations are the access checks for a socket: each received workspace (nil: every one) means "check now"
// when it is the socket's workspace. Call stop when the socket ends.
func (h *Hub) Revalidations() (checks <-chan *id.ID, stop func()) {
	ch := make(chan *id.ID, queuedRevalidations)
	h.revalidateMu.Lock()
	h.revalidate[ch] = struct{}{}
	h.revalidateMu.Unlock()
	return ch, func() {
		h.revalidateMu.Lock()
		delete(h.revalidate, ch)
		h.revalidateMu.Unlock()
	}
}

// Serving is held while a connection is served, until its close frame is sent: call done then.
func (h *Hub) Serving() (done func()) {
	h.serving.Add(1)
	return h.serving.Done
}

// Shutdown closes every connection with 1012 (service restart), so the clients reconnect at once to another
// server or to this one when it is back, and waits a moment for the close frames to go out.
func (h *Hub) Shutdown() {
	h.stopOnce.Do(func() { close(h.stopping) })
	done := make(chan struct{})
	go func() {
		h.serving.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(closeWait):
		slog.Warn("live sockets did not close in time")
	}
}

// WriteLock is held from before a write's transaction until its events are published, so the events of a
// workspace go out in commit order. Call the returned unlock when done.
func (h *Hub) WriteLock(ctx context.Context, workspaceID id.ID) (unlock func(), err error) {
	return h.writeLocks.lock(ctx, workspaceID)
}

// Publish numbers and keeps events, and sends them to the recipients who are connected to any server. It
// returns the number of the last one; with no events, the newest number.
func (h *Hub) Publish(ctx context.Context, workspaceID id.ID, events []NewEvent) (uint64, error) {
	seq, err := appendEvents(ctx, h.database, workspaceID, events)
	if err != nil {
		return 0, err
	}
	if len(events) > 0 {
		h.DeliverNew(ctx, workspaceID)
	}
	return seq, nil
}

// DeliverNew delivers the events of a workspace that this server has not delivered yet, in order.
func (h *Hub) DeliverNew(ctx context.Context, workspaceID id.ID) {
	unlock, err := h.deliveryLocks.lock(context.WithoutCancel(ctx), workspaceID)
	if err != nil {
		return
	}
	defer unlock()
	h.mu.Lock()
	var after *uint64
	if w := h.workspaces[workspaceID]; w != nil && w.delivered != nil {
		v := *w.delivered
		after = &v
	}
	h.mu.Unlock()
	if after == nil {
		return
	}
	stored, err := After(context.WithoutCancel(ctx), h.database.Pool(), workspaceID, *after)
	if err != nil {
		slog.Warn("live events", "error", err.Error())
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.workspaces[workspaceID]
	if w == nil || w.delivered == nil {
		return
	}
	delivered := *w.delivered
	for _, event := range stored {
		if event.Seq <= delivered {
			continue
		}
		w.deliver(event.Recipients, Frame{Seq: event.Seq, Text: event.Frame})
		delivered = event.Seq
	}
	w.delivered = &delivered
}

// StartDelivery: a connection of the workspace starts after event newest: from now on this server delivers the
// events after it (if it does not already), and the ones that are there.
func (h *Hub) StartDelivery(ctx context.Context, workspaceID id.ID, newest uint64) {
	h.mu.Lock()
	if w := h.workspaces[workspaceID]; w != nil && len(w.connections) > 0 && w.delivered == nil {
		v := newest
		w.delivered = &v
	}
	h.mu.Unlock()
	h.DeliverNew(ctx, workspaceID)
}

// Signal sends a signal that is not numbered and not kept (typing).
func (h *Hub) Signal(workspaceID id.ID, recipients Recipients, topic string, event any) {
	text := frameText(topic, event)
	h.mu.Lock()
	if w := h.workspaces[workspaceID]; w != nil {
		w.signal(recipients, text)
	}
	h.mu.Unlock()
}

// Online is the members with a connection to any server (or one that closed a moment ago), sorted.
func (h *Hub) Online(workspaceID id.ID) []id.ID {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.workspaces[workspaceID]; w != nil {
		return w.online()
	}
	return []id.ID{}
}

// SetStatus: the user changed their presence or custom status. Every workspace where they are online shows
// it, and their own tabs read the status again.
func (h *Hub) SetStatus(userID id.ID, status UserStatus) {
	h.applyStatus(userID, status, true)
}

// CorrectStatus is SetStatus for a status the user's tabs already read: they are not told to read it again.
// The socket uses it when the status changed while it connected.
func (h *Hub) CorrectStatus(userID id.ID, status UserStatus) { h.applyStatus(userID, status, false) }

// SignalUser sends a signal to the tabs of a user in every workspace, on every server: with activeOnly, to the
// tabs the user is at. It returns false when it reached no tab.
func (h *Hub) SignalUser(userID id.ID, activeOnly bool, topic string, event any) bool {
	return h.signalUser(userID, activeOnly, false, topic, event)
}

// SignalActiveAndHold is SignalUser to the tabs the user is at, and each of them holds the event until the user
// leaves the tab: TakeHeld then gives the events that came after the user left.
func (h *Hub) SignalActiveAndHold(userID id.ID, topic string, event any) bool {
	return h.signalUser(userID, true, true, topic, event)
}

func (h *Hub) signalUser(userID id.ID, activeOnly, hold bool, topic string, event any) bool {
	text := frameText(topic, event)
	reached := h.signalUserHere(userID, activeOnly, hold, text)
	return reached
}

// Active is whether the user is at a tab, on any server.
func (h *Hub) Active(userID id.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range h.workspaces {
		for _, c := range w.connections {
			if c.userID == userID && c.active(h.heardWindow) {
				return true
			}
		}
	}
	return false
}

// TakeHeld is the events a tab holds that came at since or later, oldest first; the tab holds none after it.
func (h *Hub) TakeHeld(workspaceID id.ID, connectionID uint64, since time.Time) []json.RawMessage {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.workspaces[workspaceID]
	if w == nil || w.connections[connectionID] == nil {
		return nil
	}
	c := w.connections[connectionID]
	var events []json.RawMessage
	for _, held := range c.held {
		if !held.at.Before(since) {
			events = append(events, held.event)
		}
	}
	c.held = nil
	return events
}

// Heard: the client of a connection sent something; its network is alive.
func (h *Hub) Heard(workspaceID id.ID, connectionID uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.workspaces[workspaceID]; w != nil {
		if c := w.connections[connectionID]; c != nil {
			c.heard = time.Now()
		}
	}
}

// SetAway: a tab reports that its window has been out of focus for a while, or is in focus again.
func (h *Hub) SetAway(workspaceID id.ID, connectionID uint64, userID id.ID, away bool) {
	h.setConnection(workspaceID, connectionID, userID, func(c *connection) { c.away = away })
}

// SetIdle: a tab reports that it has had no input for a while, or that it has input again.
func (h *Hub) SetIdle(workspaceID id.ID, connectionID uint64, userID id.ID, idle bool) {
	h.setConnection(workspaceID, connectionID, userID, func(c *connection) { c.idle = idle })
}

func (h *Hub) setConnection(workspaceID id.ID, connectionID uint64, userID id.ID, set func(*connection)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.workspaces[workspaceID]; w != nil {
		h.change(workspaceID, w, userID, func(w *workspace) {
			if c := w.connections[connectionID]; c != nil {
				set(c)
			}
		})
	}
}

// Connect adds a connection. status is what the user set for themselves. A guest gets no presence list: it
// must not see who is in the workspace.
func (h *Hub) Connect(workspaceID, userID id.ID, guest bool, status UserStatus) *Attached {
	frames := make(chan Frame, QueuedFrames)
	connectionID := h.nextConnection.Add(1) - 1
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.workspaces[workspaceID]
	if w == nil {
		w = newWorkspace()
		h.workspaces[workspaceID] = w
	}
	// The new connection is not there yet: it learns about itself from the presence list.
	h.change(workspaceID, w, userID, func(w *workspace) {
		delete(w.leaving, userID)
		w.statuses[userID] = status
	})
	h.change(workspaceID, w, userID, func(w *workspace) {
		w.connections[connectionID] = &connection{userID: userID, guest: guest, frames: frames, heard: time.Now()}
	})
	presence := []Shown{}
	if !guest {
		presence = w.allShown()
	}
	return &Attached{ID: connectionID, Frames: frames, Presence: presence}
}

// Disconnect removes a connection. The member goes offline a moment later, unless it connects again.
func (h *Hub) Disconnect(workspaceID id.ID, connectionID uint64, userID id.ID) {
	h.mu.Lock()
	w := h.workspaces[workspaceID]
	if w == nil {
		h.mu.Unlock()
		return
	}
	// One change, so other servers never hear "no tabs" before "leaving". The tabs that stay can all be idle.
	leaving := false
	h.change(workspaceID, w, userID, func(w *workspace) {
		delete(w.connections, connectionID)
		if len(w.connections) == 0 {
			w.delivered = nil
		}
		if !w.onlineHere(userID) {
			w.leaving[userID] = connectionID
			leaving = true
		}
	})
	h.mu.Unlock()
	if !leaving {
		return
	}
	time.AfterFunc(h.offlineGrace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		w := h.workspaces[workspaceID]
		if w == nil {
			return
		}
		if leaving, ok := w.leaving[userID]; ok && leaving == connectionID {
			h.change(workspaceID, w, userID, func(w *workspace) {
				delete(w.leaving, userID)
				if !w.isOnline(userID) {
					delete(w.statuses, userID)
				}
			})
		}
	})
}

// keyedLocks are locks by id that leave no entry behind once nobody holds or waits for them.
type keyedLocks struct {
	mu    sync.Mutex
	locks map[id.ID]*keyedLock
}

type keyedLock struct {
	// A one-slot channel: holding the lock is having put a value in.
	slot chan struct{}
	refs int
}

func (k *keyedLocks) lock(ctx context.Context, key id.ID) (func(), error) {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = map[id.ID]*keyedLock{}
	}
	l := k.locks[key]
	if l == nil {
		l = &keyedLock{slot: make(chan struct{}, 1)}
		k.locks[key] = l
	}
	l.refs++
	k.mu.Unlock()
	release := func() {
		k.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
	select {
	case l.slot <- struct{}{}:
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
	return func() {
		<-l.slot
		release()
	}, nil
}

func (k *keyedLocks) len() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.locks)
}
