package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// The native refresh uses these four sequential read endpoints. Each gate
// observes actual request-context cancellation on a loopback HTTP server;
// no production hosts, accounts, models, or short client timeouts are used.
var toriBotsRefreshPaths = []string{"/api/bots", "/api/rooms", "/api/bots/templates", "/api/groups/targets"}

type toriBotsRefreshGate struct {
	path     string
	at       int
	started  chan struct{}
	canceled chan struct{}
	release  chan struct{}
}

func toriBotsRefreshHold(path string, at int) *toriBotsRefreshGate {
	return &toriBotsRefreshGate{
		path: path, at: at, started: make(chan struct{}),
		canceled: make(chan struct{}), release: make(chan struct{}),
	}
}

type toriBotsRefreshBackend struct {
	mu     sync.Mutex
	counts map[string]int
	client *api.Client
}

func toriBotsRefreshServe(t *testing.T, marker string, gates ...*toriBotsRefreshGate) *toriBotsRefreshBackend {
	t.Helper()
	b := &toriBotsRefreshBackend{counts: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.counts[r.URL.Path]++
		n := b.counts[r.URL.Path]
		b.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("unexpected test request method: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected method", 405)
			return
		}
		for _, g := range gates {
			if g.path != r.URL.Path || g.at != n {
				continue
			}
			close(g.started)
			select {
			case <-r.Context().Done():
				close(g.canceled)
				return
			case <-g.release:
			}
		}
		tag := fmt.Sprintf("%s-%d", marker, n)
		w.Header().Set("Content-Type", "application/json")
		encode := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch r.URL.Path {
		case "/api/bots":
			if r.URL.Query().Get("all") != "1" {
				t.Errorf("refresh lost disabled bots query")
			}
			arranged := marker == "old"
			encode(api.BotsListResponse{
				Bots:      []api.BotProfile{{ID: tag, Name: tag, Enabled: true}},
				Proposals: []api.BotProposal{{ID: tag}},
				Arranged:  &arranged,
			})
		case "/api/rooms":
			room := sidebarRoomFixture("same-room")
			room.Title = tag
			encode(map[string]any{"rooms": []api.BotRoom{room}})
		case "/api/bots/templates":
			encode(map[string]any{"templates": []api.BotTemplate{{ID: tag, Name: tag}}})
		case "/api/groups/targets":
			encode(api.GroupTargetsResponse{
				Targets:     []api.GroupTarget{{TargetID: tag}},
				Memberships: []api.BotGroupMembership{{ID: tag}},
				Bindings:    []api.BotChannelBinding{{ChatID: tag}},
			})
		default:
			t.Errorf("unexpected test request path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	b.client = api.NewClient(srv.URL)
	// Keep the production client's 60s timeout. The test's bounded
	// channel wait below must not depend on that timeout elapsing.
	return b
}

func toriBotsRefreshAwait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out awaiting %s", what)
	}
}

func toriBotsRefreshCounts(t *testing.T, b *toriBotsRefreshBackend, want ...int) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, path := range toriBotsRefreshPaths {
		if got := b.counts[path]; got != want[i] {
			t.Errorf("request count %s = %d; want %d (all: %v)", path, got, want[i], b.counts)
		}
	}
}

func toriBotsRefreshApp() (*App, chan func()) {
	a := New()
	post := make(chan func(), 32)
	a.post = func(f func()) { post <- f }
	return a, post
}

func toriBotsRefreshConnect(t *testing.T, a *App, b *toriBotsRefreshBackend) *toriRoomQARoomSocket {
	t.Helper()
	a.client = b.client
	q := toriRoomQARoomSocketNew(t)
	a.socket = q.sock
	if !a.botsRoomSocketConnected(a.client, q.sock, toriRoomQAUp(t, q)) {
		t.Fatal("test socket not accepted")
	}
	return q
}

func toriBotsRefreshPending(t *testing.T, a *App, dirty bool) {
	t.Helper()
	if !a.bots.loading || a.bots.dirty != dirty {
		t.Fatalf("pending refresh loading=%v dirty=%v, want true,%v", a.bots.loading, a.bots.dirty, dirty)
	}
}

func toriBotsRefreshInstalled(t *testing.T, a *App, marker string, n int, fresh bool) {
	t.Helper()
	s := &a.bots
	tag := fmt.Sprintf("%s-%d", marker, n)
	if !s.loaded || s.failure != "" || s.loadedAt.IsZero() ||
		len(s.bots) != 1 || s.bots[0].ID != tag ||
		len(s.proposals) != 1 || s.proposals[0].ID != tag ||
		len(s.templates) != 1 || s.templates[0].ID != tag ||
		len(s.rooms) != 1 || s.rooms[0].Title != tag ||
		len(s.groupTargets) != 1 || s.groupTargets[0].TargetID != tag ||
		len(s.groupMemberships) != 1 || s.groupMemberships[0].ID != tag ||
		len(s.channelBindings) != 1 || s.channelBindings[0].ChatID != tag ||
		s.order.arranged == nil || *s.order.arranged != (marker == "old") {
		t.Fatalf("snapshot did not exclusively install %s: bots=%v rooms=%v templates=%v targets=%v loaded=%v failure=%q", tag, s.bots, s.rooms, s.templates, s.groupTargets, s.loaded, s.failure)
	}
	want := roomSidebarStatus{Known: fresh}
	toriRoomQAStatus(t, a, "same-room", want)
}

func TestToriBotsRefreshCancelEveryObsoleteRead(t *testing.T) {
	for i, path := range toriBotsRefreshPaths {
		t.Run(path, func(t *testing.T) {
			oldHold := toriBotsRefreshHold(path, 1)
			old := toriBotsRefreshServe(t, "old", oldHold)
			newHold := toriBotsRefreshHold("/api/bots", 1)
			next := toriBotsRefreshServe(t, "new", newHold)
			a, post := toriBotsRefreshApp()
			defer a.cancel()
			toriBotsRefreshConnect(t, a, old)
			a.botsRefresh()
			toriBotsRefreshAwait(t, oldHold.started, "old HTTP request")
			toriBotsRefreshPending(t, a, false)

			// Do not respond to the old request. Change client then accept
			// the replacement socket and start the new read immediately.
			a.botsRoomClientChanged()
			toriBotsRefreshConnect(t, a, next)
			a.botsRefresh()
			toriBotsRefreshAwait(t, newHold.started, "new client read without waiting on old client")
			toriBotsRefreshAwait(t, oldHold.canceled, "obsolete request context cancellation")
			toriBotsRefreshPending(t, a, false)

			// New work stays blocked while the obsolete completion reaches
			// the UI. It cannot finish the new read, install fetched old
			// partial data, report a cancellation failure, or request again.
			toriRoomQAUI(t, post)
			toriBotsRefreshPending(t, a, false)
			if a.bots.loaded || a.bots.failure != "" || len(a.bots.rooms)+len(a.bots.bots)+len(a.bots.proposals)+len(a.bots.templates)+len(a.bots.groupTargets)+len(a.bots.groupMemberships)+len(a.bots.channelBindings) != 0 {
				t.Fatal("obsolete completion changed the replacement client snapshot")
			}
			want := make([]int, len(toriBotsRefreshPaths))
			for j := 0; j <= i; j++ {
				want[j] = 1
			}
			toriBotsRefreshCounts(t, old, want...)
			toriBotsRefreshCounts(t, next, 1, 0, 0, 0)

			close(newHold.release)
			toriRoomQAUI(t, post)
			if a.bots.loading || a.bots.dirty {
				t.Fatal("new read did not settle")
			}
			toriBotsRefreshInstalled(t, a, "new", 1, true)
			toriBotsRefreshCounts(t, next, 1, 1, 1, 1)
		})
	}
}

func TestToriBotsRefreshLateSuccessPreservesNewDirtyWork(t *testing.T) {
	old := toriBotsRefreshServe(t, "old")
	first := toriBotsRefreshHold("/api/bots", 1)
	second := toriBotsRefreshHold("/api/bots", 2)
	next := toriBotsRefreshServe(t, "new", first, second)
	a, post := toriBotsRefreshApp()
	defer a.cancel()
	toriBotsRefreshConnect(t, a, old)
	a.botsRefresh()
	// Wait until all old reads actually succeeded and marshaled their
	// completion, but deliberately leave its callback unprocessed.
	var oldFinish func()
	select {
	case oldFinish = <-post:
	case <-time.After(5 * time.Second):
		t.Fatal("old successful read did not reach the UI queue")
	}
	toriBotsRefreshCounts(t, old, 1, 1, 1, 1)
	a.botsRoomClientChanged()
	toriBotsRefreshConnect(t, a, next)
	a.botsRefresh()
	toriBotsRefreshAwait(t, first.started, "new read while successful old callback queued")

	// Multiple same-scope events only mark one dirty follow-up. A stale
	// successful callback must not clear either loading or dirty.
	for range 8 {
		a.botsOnEvent(api.Event{Type: "bot_state_changed"})
	}
	toriBotsRefreshPending(t, a, true)
	oldFinish()
	toriBotsRefreshPending(t, a, true)
	if a.bots.loaded || a.bots.failure != "" || len(a.bots.rooms) != 0 || a.bots.order.arranged != nil {
		t.Fatal("queued successful old snapshot escaped its source")
	}
	toriBotsRefreshCounts(t, next, 1, 0, 0, 0)

	close(first.release)
	toriRoomQAUI(t, post)
	toriBotsRefreshAwait(t, second.started, "one dirty follow-up")
	toriBotsRefreshPending(t, a, false)
	toriBotsRefreshInstalled(t, a, "new", 1, true)
	// A normal refresh call (not a change event) coalesces with the
	// already running follow-up and does not itself dirty it.
	for range 8 {
		a.botsRefresh()
	}
	toriBotsRefreshPending(t, a, false)
	close(second.release)
	toriRoomQAUI(t, post)
	toriBotsRefreshInstalled(t, a, "new", 2, true)
	if a.bots.loading || a.bots.dirty {
		t.Fatal("dirty follow-up did not settle")
	}
	toriBotsRefreshCounts(t, next, 2, 2, 2, 2)
}

func TestToriBotsRefreshTransportGenerationBeforeUIAccept(t *testing.T) {
	oldHold := toriBotsRefreshHold("/api/rooms", 1)
	nextHold := toriBotsRefreshHold("/api/bots", 2)
	backend := toriBotsRefreshServe(t, "same", oldHold, nextHold)
	a, post := toriBotsRefreshApp()
	defer a.cancel()
	q := toriBotsRefreshConnect(t, a, backend)
	s1 := q.sock.Session()
	a.botsRefresh()
	toriBotsRefreshAwait(t, oldHold.started, "old session room read")
	// Leave both the old room event and the transport-close UI notification
	// unprocessed until the actual socket has reconnected.
	a.botsRoomSocketEvent(a.client, q.sock, api.Event{
		Type: "room_state_changed", Data: json.RawMessage(`{"threadId":"same-room","thinkingBotIds":["a"]}`),
	})
	q.sock.Kick()
	toriBotsRefreshAwait(t, q.down, "old socket transport closure")
	if q.sock.Session() != 0 {
		t.Fatal("reconnect gate did not hold")
	}
	q.allowReconnect <- struct{}{}
	s2 := toriRoomQAUp(t, q)
	if s2 == s1 {
		t.Fatal("transport did not create a new generation")
	}
	// A UI request can run before OnConnect is processed. It must not
	// start a chain against an unaccepted generation or keep the old
	// loading token when refreshAll accepts the new generation.
	a.botsRefresh()
	toriBotsRefreshCounts(t, backend, 1, 1, 0, 0)
	if !a.botsRoomSocketConnected(a.client, q.sock, s2) {
		t.Fatal("new generation rejected")
	}
	a.botsRefresh()
	toriBotsRefreshAwait(t, nextHold.started, "new generation without old room response")
	toriBotsRefreshAwait(t, oldHold.canceled, "old session request canceled")
	toriRoomQAUI(t, post) // stale WS event
	toriRoomQAUI(t, post) // canceled old read completion
	toriBotsRefreshPending(t, a, false)
	if len(a.bots.thinking) != 0 || len(a.bots.rooms) != 0 {
		t.Fatal("obsolete session data escaped")
	}
	a.botsRoomSocketClosed(a.client, q.sock) // queued late close is stale
	toriBotsRefreshPending(t, a, false)
	close(nextHold.release)
	toriRoomQAUI(t, post)
	if a.bots.loading || a.bots.dirty {
		t.Fatal("reconnected read not settled")
	}
	// Per-route counters differ because the old read was aborted during
	// ListRooms; only the new complete response may certify a room.
	if len(a.bots.rooms) != 1 || a.bots.rooms[0].Title != "same-2" ||
		len(a.bots.bots) != 1 || a.bots.bots[0].ID != "same-2" ||
		len(a.bots.templates) != 1 || a.bots.templates[0].ID != "same-1" {
		t.Fatal("reconnected read did not install its own snapshot")
	}
	toriRoomQAStatus(t, a, "same-room", roomSidebarStatus{Known: true})
	toriBotsRefreshCounts(t, backend, 2, 2, 1, 1)
}

func TestToriBotsRefreshBootstrapAndLocalMutation(t *testing.T) {
	held := toriBotsRefreshHold("/api/bots", 2)
	follow := toriBotsRefreshHold("/api/bots", 3)
	backend := toriBotsRefreshServe(t, "boot", held, follow)
	a, post := toriBotsRefreshApp()
	defer a.cancel()
	// A bootstrap may read ordinary bot/settings data before a websocket
	// is available, but its room activity must remain unverified.
	a.client = backend.client
	a.botsRefresh()
	toriRoomQAUI(t, post)
	toriBotsRefreshInstalled(t, a, "boot", 1, false)

	toriBotsRefreshConnect(t, a, backend)
	a.botsRefresh()
	toriBotsRefreshAwait(t, held.started, "connected roster read")
	// User mutation while an older list is in flight must still discard
	// that list and issue the follow-up rather than overriding local data.
	a.botsChanged()
	toriBotsRefreshPending(t, a, true)
	close(held.release)
	toriRoomQAUI(t, post)
	toriBotsRefreshAwait(t, follow.started, "post-mutation follow-up")
	if a.bots.rooms[0].Title != "boot-1" {
		t.Fatalf("pre-mutation roster installed: %q", a.bots.rooms[0].Title)
	}
	toriRoomQAStatus(t, a, "same-room", roomSidebarStatus{})
	close(follow.release)
	toriRoomQAUI(t, post)
	toriBotsRefreshInstalled(t, a, "boot", 3, true)
	if a.bots.loading || a.bots.dirty {
		t.Fatal("mutation reread not settled")
	}
	toriBotsRefreshCounts(t, backend, 3, 3, 3, 3)
}

func TestToriBotsRefreshAppShutdown(t *testing.T) {
	t.Run("held dirty read", func(t *testing.T) {
		g := toriBotsRefreshHold("/api/bots", 1)
		b := toriBotsRefreshServe(t, "shutdown", g)
		a, post := toriBotsRefreshApp()
		defer a.cancel()
		toriBotsRefreshConnect(t, a, b)
		a.botsRefresh()
		toriBotsRefreshAwait(t, g.started, "application's held read")
		a.botsOnEvent(api.Event{Type: "bot_state_changed"})
		toriBotsRefreshPending(t, a, true)
		a.cancel()
		toriBotsRefreshAwait(t, g.canceled, "application cancellation reaches HTTP")
		toriRoomQAUI(t, post)
		if a.bots.loading || a.bots.loaded || a.bots.failure != "" || len(a.bots.rooms)+len(a.bots.bots) != 0 {
			t.Fatal("shutdown installed data, an error, or started a dirty follow-up")
		}
		a.botsRefresh()
		if a.bots.loading {
			t.Fatal("read started after App context cancellation")
		}
		toriBotsRefreshCounts(t, b, 1, 0, 0, 0)
	})
	t.Run("successful callback queued before shutdown", func(t *testing.T) {
		b := toriBotsRefreshServe(t, "shutdown")
		a, post := toriBotsRefreshApp()
		defer a.cancel()
		toriBotsRefreshConnect(t, a, b)
		a.botsRefresh()
		var done func()
		select {
		case done = <-post:
		case <-time.After(5 * time.Second):
			t.Fatal("successful HTTP callback not queued")
		}
		a.cancel()
		done()
		if a.bots.loading || a.bots.loaded || a.bots.failure != "" || len(a.bots.rooms)+len(a.bots.bots) != 0 {
			t.Fatal("successful callback installed its snapshot after shutdown")
		}
		a.botsRefresh()
		if a.bots.loading {
			t.Fatal("read started after App context cancellation")
		}
		toriBotsRefreshCounts(t, b, 1, 1, 1, 1)
	})
}
