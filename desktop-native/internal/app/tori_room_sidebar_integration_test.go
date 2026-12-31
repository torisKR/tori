package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// These tests exercise the real native sidebar and guarded UI callbacks with
// synthetic rooms, an isolated fake HTTP backend, and a real loopback socket.
// They deliberately open no room, do not run models, and make no requests to
// a configured machine or account.
func toriRoomQARooms() []api.BotRoom {
	rooms := make([]api.BotRoom, 9)
	for i := range rooms {
		r := &rooms[i]
		r.ThreadID = fmt.Sprintf("r%d", i)
		r.Title = fmt.Sprintf("Room %d · %s", i, strings.Repeat("Long title ", 4))
		r.Mode = "group"
		r.Runtime.ThinkingBotIDs = []string{}
		r.Runtime.QueuedBotIDs = []string{}
		for j := 0; j < 10; j++ {
			r.Members = append(r.Members, api.BotRoomMember{
				BotID: fmt.Sprintf("r%dm%d", i, j), Name: fmt.Sprintf("Member %d", j), Enabled: j != 9,
			})
		}
	}
	rooms[1].Runtime.QueuedBotIDs = []string{"r1m1", "r1m1", "r1m2", "r1m9", "ghost", ""}
	rooms[2].Paused = true
	rooms[2].Runtime.ThinkingBotIDs = []string{"r2m1"}
	rooms[2].Runtime.QueuedBotIDs = []string{"r2m1", "r2m2"}
	rooms[3].Runtime.QueuedBotIDs = []string{"r3m1", "r3m2", "r3m3", "r3m3", "r3m9", "ghost"}
	rooms[4].Runtime.ThinkingBotIDs = []string{"r4m1"}
	return rooms
}

type toriRoomQASidebarBackend struct {
	rooms        []api.BotRoom
	mu           sync.Mutex
	requests     map[string]int
	failRooms    map[int]bool
	failBots     map[int]bool
	nextRoom     chan struct{}
	roomRead     chan int
	roomCanceled chan int
}

func toriRoomQASidebarNew(t *testing.T) (*toriRoomQASidebarBackend, *httptest.Server) {
	t.Helper()
	b := &toriRoomQASidebarBackend{rooms: toriRoomQARooms(), requests: make(map[string]int), failRooms: make(map[int]bool), failBots: make(map[int]bool), nextRoom: make(chan struct{}, 16), roomRead: make(chan int, 16), roomCanceled: make(chan int, 16)}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.requests[r.URL.Path]++
		n := b.requests[r.URL.Path]
		badBots := b.failBots[n]
		b.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/bots":
			if badBots {
				http.Error(w, "synthetic bot failure", 500)
				return
			}
			_, _ = w.Write([]byte(`{"bots":[],"proposals":[]}`))
		case "/api/rooms":
			b.roomRead <- n
			if n > 1 {
				select {
				case <-b.nextRoom:
				case <-r.Context().Done():
					b.roomCanceled <- n
					return
				}
			}
			b.mu.Lock()
			data, _ := json.Marshal(map[string]any{"rooms": b.rooms})
			badRooms := b.failRooms[n]
			b.mu.Unlock()
			if badRooms {
				http.Error(w, "synthetic room failure", 500)
				return
			}
			_, _ = w.Write(data)
		case "/api/bots/templates":
			_, _ = w.Write([]byte(`{"templates":[]}`))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(s.Close)
	return b, s
}

func (b *toriRoomQASidebarBackend) count(path string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.requests[path]
}
func toriRoomQARead(t *testing.T, b *toriRoomQASidebarBackend, want int) {
	t.Helper()
	select {
	case n := <-b.roomRead:
		if n != want {
			t.Fatalf("room request %d want %d", n, want)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("room request %d did not arrive", want)
	}
}

// The client may post a canceled completion before the HTTP server sees its
// context close. Wait for that handler to leave the shared release channel,
// so it cannot consume a release meant for the replacement read.
func toriRoomQACanceled(t *testing.T, b *toriRoomQASidebarBackend, want int) {
	t.Helper()
	select {
	case n := <-b.roomCanceled:
		if n != want {
			t.Fatalf("canceled room request %d want %d", n, want)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("room request %d cancellation did not reach server", want)
	}
}
func toriRoomQAUI(t *testing.T, post <-chan func()) {
	t.Helper()
	select {
	case f := <-post:
		f()
	case <-time.After(8 * time.Second):
		t.Fatal("no posted callback")
	}
}
func toriRoomQARender(a *App, w int, dark bool) *ui.Tester {
	p := theme.For(dark)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(p.UI())
		ui.Column(c).FillWidth().FillHeight().Background(p.Background).Children(func() { a.sbBotsGroups(c, p) })
	}, w, 700)
	tt.SetDark(dark)
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	return tt
}
func toriRoomQARenderSettle(tt *ui.Tester) {
	tt.Invalidate()
	tt.Frame()
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
}

func toriRoomQAImgCopy(tt *ui.Tester) *image.RGBA {
	im := tt.Image()
	copyIm := image.NewRGBA(im.Bounds())
	copy(copyIm.Pix, im.Pix)
	return copyIm
}

func toriRoomQADiffRow(t *testing.T, tt *ui.Tester, before *image.RGBA, after *image.RGBA, title string) int {
	t.Helper()
	// Row position is found by its original visible title, not the accessibility label (which may change).
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("room title missing: %q", title)
	}
	y0 := int(r.Y+r.H/2) - 14
	y1 := y0 + 28
	n := 0
	for y := max(y0, 0); y < min(y1, after.Bounds().Dy()); y++ {
		for x := 0; x < after.Bounds().Dx(); x++ {
			i := before.PixOffset(x, y)
			j := after.PixOffset(x, y)
			if !bytes.Equal(before.Pix[i:i+4], after.Pix[j:j+4]) {
				n++
			}
		}
	}
	return n
}

// Use the actual api.Socket with a local fake WS; never contact a real host.
// A reconnect cannot complete before the test releases its handshake gate.
type toriRoomQARoomSocket struct {
	sock           *api.Socket
	up             chan uint64
	down           chan struct{}
	allowReconnect chan struct{}
}

func toriRoomQARoomSocketNew(t *testing.T) *toriRoomQARoomSocket {
	t.Helper()
	q := &toriRoomQARoomSocket{
		up: make(chan uint64, 8), down: make(chan struct{}, 8),
		allowReconnect: make(chan struct{}, 8),
	}
	var n atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) > 1 {
			select {
			case <-q.allowReconnect:
			case <-ctx.Done():
				return
			case <-r.Context().Done():
				return
			}
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}))
	q.sock = &api.Socket{URL: "ws" + srv.URL[len("http"):]}
	q.sock.OnConnect = func() { q.up <- q.sock.Session() }
	q.sock.OnClose = func(error) {
		select {
		case q.down <- struct{}{}:
		default:
		}
	}
	go q.sock.Run(ctx)
	t.Cleanup(func() { cancel(); q.sock.Close(); srv.Close() })
	return q
}
func toriRoomQAUp(t *testing.T, q *toriRoomQARoomSocket) uint64 {
	t.Helper()
	select {
	case n := <-q.up:
		if n == 0 {
			t.Fatal("zero session")
		}
		return n
	case <-time.After(8 * time.Second):
		t.Fatal("loopback websocket did not connect")
	}
	return 0
}
func toriRoomQAStatus(t *testing.T, a *App, id string, want roomSidebarStatus) {
	t.Helper()
	room := a.botRoomFor(id)
	if room == nil {
		t.Fatalf("missing room %s", id)
	}
	if got := a.roomSidebarStatus(room); got != want {
		t.Fatalf("%s status %+v want %+v", id, got, want)
	}
}
func toriRoomQAContained(row, child ui.Rect) bool {
	return child.W > 0 && child.H > 0 && child.X >= row.X-.5 && child.Y >= row.Y-.5 && child.X+child.W <= row.X+row.W+.5 && child.Y+child.H <= row.Y+row.H+.5
}
func toriRoomQARowHas(tt *ui.Tester, title, label string) bool {
	row, ok := tt.Find(title)
	if !ok {
		return false
	}
	for _, r := range tt.FindAll(label) {
		if toriRoomQAContained(row, r) {
			return true
		}
	}
	return false
}
func toriRoomQATitleGeometry(t *testing.T, tt *ui.Tester, a *App, w int) {
	t.Helper()
	for i, r := range a.bots.rooms {
		rects := tt.FindAll(r.Title)
		if len(rects) < 2 || rects[0].W <= 0 || rects[0].X < 0 || rects[0].X+rects[0].W > float32(w)+.5 || !toriRoomQAContained(rects[0], rects[1]) || rects[1].W < 15 {
			t.Fatalf("room %d title/row clipped at %d: %+v", i, w, rects)
		}
		if !toriRoomQARowHas(tt, r.Title, "10") {
			t.Fatalf("room %d lost member count", i)
		}
	}
}

func TestToriRoomSidebarIntegrationOffscreen(t *testing.T) {
	old := i18n.Language()
	defer i18n.SetLanguage(old)
	b, s := toriRoomQASidebarNew(t)
	a := New()
	i18n.SetLanguage("en")
	defer a.cancel()
	post := make(chan func(), 32)
	a.post = func(f func()) { post <- f }
	a.client = api.NewClient(s.URL)
	q := toriRoomQARoomSocketNew(t)
	a.socket = q.sock
	session := toriRoomQAUp(t, q)
	if !a.botsRoomSocketConnected(a.client, q.sock, session) {
		t.Fatal("initial session rejected")
	}
	defer func() {
		for range 4 {
			b.nextRoom <- struct{}{}
		}
	}()
	a.botsRefresh()
	toriRoomQARead(t, b, 1)
	toriRoomQAUI(t, post)
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true})
	toriRoomQAStatus(t, a, "r1", roomSidebarStatus{Known: true, Queued: 2})
	toriRoomQAStatus(t, a, "r2", roomSidebarStatus{Known: true, Working: 1, Paused: true})
	toriRoomQAStatus(t, a, "r3", roomSidebarStatus{Known: true, Queued: 3})
	toriRoomQAStatus(t, a, "r4", roomSidebarStatus{Known: true, Working: 1})
	if a.current != "" || len(a.states) != 0 {
		t.Fatal("a room was opened")
	}
	type rendered struct {
		tt     *ui.Tester
		before *image.RGBA
		w      int
		dark   bool
	}
	var renders []rendered
	for _, dark := range []bool{false, true} {
		for _, w := range []int{200, 500} {
			tt := toriRoomQARender(a, w, dark)
			toriRoomQATitleGeometry(t, tt, a, w)
			renders = append(renders, rendered{tt: tt, before: toriRoomQAImgCopy(tt), w: w, dark: dark})
		}
	}
	// Use the actual event queue boundary, rather than directly modifying state.
	send := func(id string, ids []string) {
		data, _ := json.Marshal(map[string]any{"threadId": id, "thinkingBotIds": ids, "queuedBotIds": []string{"ghost"}})
		a.botsRoomSocketEvent(a.client, q.sock, api.Event{Type: "room_state_changed", Data: json.RawMessage(data)})
		toriRoomQAUI(t, post)
	}
	send("r3", []string{"r3m1", "r3m2", "r3m1", "ghost", "r3m9", ""})
	toriRoomQARead(t, b, 2)
	send("r4", []string{})
	toriRoomQAStatus(t, a, "r3", roomSidebarStatus{Known: true, Working: 2, Queued: 1})
	toriRoomQAStatus(t, a, "r4", roomSidebarStatus{Known: true})
	toriRoomQAStatus(t, a, "r1", roomSidebarStatus{Known: true, Queued: 2})
	toriRoomQAStatus(t, a, "r2", roomSidebarStatus{Known: true, Working: 1, Paused: true})
	for _, render := range renders {
		toriRoomQARenderSettle(render.tt)
		toriRoomQATitleGeometry(t, render.tt, a, render.w)
		changed := []int{}
		for i, r := range a.bots.rooms {
			if n := toriRoomQADiffRow(t, render.tt, render.before, render.tt.Image(), r.Title); n > 0 {
				changed = append(changed, i)
			}
		}
		if fmt.Sprint(changed) != "[3 4]" {
			t.Fatalf("width=%d dark=%v changed rows %+v want [3 4]", render.w, render.dark, changed)
		}
		if !toriRoomQARowHas(render.tt, a.bots.rooms[3].Title, "2") || !toriRoomQARowHas(render.tt, a.bots.rooms[3].Title, "1") {
			t.Fatalf("r3 status counts not visible at width=%d dark=%v", render.w, render.dark)
		}
		if !toriRoomQARowHas(render.tt, a.bots.rooms[4].Title, "0") || toriRoomQARowHas(render.tt, a.bots.rooms[4].Title, "1") {
			t.Fatalf("r4 stale runtime visible at width=%d dark=%v", render.w, render.dark)
		}
		if render.tt.FramePending() || render.tt.SceneBackdropEffects() != 0 {
			t.Fatalf("static renderer pending/effect width=%d dark=%v", render.w, render.dark)
		}
		t.Logf("actual candidate width=%d dark=%v changed=%v frame_pending=%v backdrop_effects=%d", render.w, render.dark, changed, render.tt.FramePending(), render.tt.SceneBackdropEffects())
	}
	if b.count("/api/rooms") != 2 {
		t.Fatalf("render started extra room reads during hold: %d", b.count("/api/rooms"))
	}
	// Server's authoritative read is now updated; event2 must survive the
	// read that began before it. One dirty follow-up, not polling.
	b.mu.Lock()
	b.rooms[3].Runtime.ThinkingBotIDs = []string{"r3m1", "r3m2"}
	b.rooms[4].Runtime.ThinkingBotIDs = []string{}
	b.mu.Unlock()
	b.nextRoom <- struct{}{}
	toriRoomQAUI(t, post)
	toriRoomQARead(t, b, 3)
	b.nextRoom <- struct{}{}
	toriRoomQAUI(t, post)
	for _, render := range renders {
		render.tt.SetRendering(false)
		for range 25 {
			render.tt.Invalidate()
			render.tt.Frame()
		}
	}
	if got := b.count("/api/rooms"); got != 3 {
		t.Fatalf("render made extra reads after coalescing: %d", got)
	}
	if a.current != "" || len(a.states) != 0 {
		t.Fatal("renderer opened a room")
	}
	t.Logf("actual requests initial+2 offscreen events: %d room reads; no more across 100 forced frames", b.count("/api/rooms"))
	// Device/app separation: same room id and different server cannot
	// inherit this App's read certification or event overlays.
	other := New()
	defer other.cancel()
	other.client = api.NewClient(s.URL)
	other.socket = q.sock
	other.connected = true
	other.bots.rooms = toriRoomQARooms()
	toriRoomQAStatus(t, other, "r3", roomSidebarStatus{})
}

func TestToriRoomSidebarIntegrationEpoch(t *testing.T) {
	b, s := toriRoomQASidebarNew(t)
	a := New()
	defer a.cancel()
	post := make(chan func(), 32)
	a.post = func(f func()) { post <- f }
	a.client = api.NewClient(s.URL)
	q := toriRoomQARoomSocketNew(t)
	a.socket = q.sock
	s1 := toriRoomQAUp(t, q)
	client := a.client
	if !a.botsRoomSocketConnected(client, q.sock, s1) {
		t.Fatal("first live session rejected")
	}
	defer func() {
		for range 4 {
			b.nextRoom <- struct{}{}
		}
	}()
	a.botsRefresh()
	toriRoomQARead(t, b, 1)
	toriRoomQAUI(t, post)
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true})
	// Hold room read in the previous session. Queue a real, valid old
	// event but do not process its posted UI closure yet.
	a.botsRefresh()
	toriRoomQARead(t, b, 2)
	a.botsRoomSocketEvent(client, q.sock, api.Event{Type: "room_state_changed", Data: json.RawMessage(`{"threadId":"r0","thinkingBotIds":["r0m1"]}`)})
	q.sock.Kick()
	select {
	case <-q.down:
	case <-time.After(8 * time.Second):
		t.Fatal("socket did not close")
	}
	if q.sock.Session() != 0 {
		t.Fatal("reconnect gate did not hold transport down")
	}
	// Even before the UI close callback, actual Session==0 is unknown.
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{})
	a.botsRoomSocketClosed(client, q.sock)
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{})
	q.allowReconnect <- struct{}{}
	s2 := toriRoomQAUp(t, q)
	if s2 == s1 || !a.botsRoomSocketConnected(client, q.sock, s2) {
		t.Fatalf("new session not bound: %d -> %d", s1, s2)
	}
	a.botsRefresh()       // starts in the accepted generation immediately
	toriRoomQAUI(t, post) // old queued WS event, now in wrong Session
	if _, ok := a.bots.thinking["r0"]; ok {
		t.Fatal("old event survived reconnect")
	}
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{})
	oldTitle := a.bots.rooms[0].Title
	toriRoomQARead(t, b, 3) // the previous held read was canceled, not released
	toriRoomQACanceled(t, b, 2)
	toriRoomQAUI(t, post) // canceled read's stale completion
	if !a.bots.loading || a.bots.rooms[0].Title != oldTitle {
		t.Fatal("old canceled HTTP finished or replaced the new read")
	}
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{})
	b.mu.Lock()
	b.rooms[0].Title = "FRESH SESSION RESPONSE"
	b.rooms[0].Runtime.ThinkingBotIDs = []string{"r0m3"}
	b.mu.Unlock()
	b.nextRoom <- struct{}{}
	toriRoomQAUI(t, post)
	if got := a.bots.rooms[0].Title; got != "FRESH SESSION RESPONSE" {
		t.Fatalf("fresh HTTP missing: %q", got)
	}
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true, Working: 1})
	// A replacement host can have the same room id. Clear old rows,
	// cancel the pending previous client's ListRooms, reject old events.
	a.botsRefresh()
	toriRoomQARead(t, b, 4)
	a.botsRoomSocketEvent(client, q.sock, api.Event{Type: "room_state_changed", Data: json.RawMessage(`{"threadId":"r0","thinkingBotIds":["r0m2"]}`)})
	b2, srv2 := toriRoomQASidebarNew(t)
	newClient := api.NewClient(srv2.URL)
	q2 := toriRoomQARoomSocketNew(t)
	a.botsRoomClientChanged()
	if len(a.bots.rooms) != 0 {
		t.Fatal("old room targets remain after client change")
	}
	a.client = newClient
	a.socket = q2.sock
	sNew := toriRoomQAUp(t, q2)
	if !a.botsRoomSocketConnected(newClient, q2.sock, sNew) {
		t.Fatal("replacement socket rejected")
	}
	toriRoomQAUI(t, post) // old-client event
	if len(a.bots.thinking) != 0 {
		t.Fatal("old client event leaked")
	}
	toriRoomQACanceled(t, b, 4)
	toriRoomQAUI(t, post) // canceled old-client completion
	a.botsRefresh()
	toriRoomQARead(t, b2, 1)
	toriRoomQAUI(t, post)
	if got := a.bots.rooms[0].Title; got == "FRESH SESSION RESPONSE" {
		t.Fatal("old client room leaked")
	}
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true})
	// A legacy/missing runtime field cannot be converted to numeric 0.
	r := a.botRoomFor("r0")
	r.Runtime.ThinkingBotIDs = nil
	r.Runtime.QueuedBotIDs = nil
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{})
	r.Runtime.ThinkingBotIDs = []string{}
	r.Runtime.QueuedBotIDs = []string{}
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true})
	a.botsRoomSocketClosed(client, q.sock) // stale client callback must do nothing
	toriRoomQAStatus(t, a, "r0", roomSidebarStatus{Known: true})
	t.Logf("actual socket session %d -> %d, old WS and HTTP evidence rejected; replacement same-id scope isolated", s1, s2)
}

func TestToriRoomSidebarIntegrationReadRecovery(t *testing.T) {
	old := i18n.Language()
	defer i18n.SetLanguage(old)
	b, s := toriRoomQASidebarNew(t)
	a := New()
	i18n.SetLanguage("en")
	defer a.cancel()
	post := make(chan func(), 32)
	a.post = func(f func()) { post <- f }
	a.client = api.NewClient(s.URL)
	q := toriRoomQARoomSocketNew(t)
	a.socket = q.sock
	if !a.botsRoomSocketConnected(a.client, q.sock, toriRoomQAUp(t, q)) {
		t.Fatal("first live session rejected")
	}
	defer func() {
		for range 4 {
			b.nextRoom <- struct{}{}
		}
	}()
	a.botsRefresh()
	toriRoomQARead(t, b, 1)
	toriRoomQAUI(t, post)
	toriRoomQAStatus(t, a, "r1", roomSidebarStatus{Known: true, Queued: 2})
	b.mu.Lock()
	b.failRooms[2] = true
	b.mu.Unlock()
	a.botsRefresh()
	toriRoomQARead(t, b, 2)
	b.nextRoom <- struct{}{}
	toriRoomQAUI(t, post)
	toriRoomQAStatus(t, a, "r1", roomSidebarStatus{})
	tt := toriRoomQARender(a, 200, false)
	if !toriRoomQARowHas(tt, a.bots.rooms[1].Title, "Unknown") || toriRoomQARowHas(tt, a.bots.rooms[1].Title, "0") || toriRoomQARowHas(tt, a.bots.rooms[1].Title, "2") {
		t.Fatalf("failed room read rendered false activity: %v", tt.Texts())
	}
	// A successful room read must not be confused with a failed bot
	// profile/list read. No previous room numbers are resurrected.
	b.mu.Lock()
	b.failBots[3] = true
	b.rooms[1].Runtime.QueuedBotIDs = []string{"r1m1"}
	b.mu.Unlock()
	a.botsRefresh()
	toriRoomQARead(t, b, 3)
	b.nextRoom <- struct{}{}
	toriRoomQAUI(t, post)
	toriRoomQAStatus(t, a, "r1", roomSidebarStatus{Known: true, Queued: 1})
	toriRoomQARenderSettle(tt)
	if !toriRoomQARowHas(tt, a.bots.rooms[1].Title, "1") || toriRoomQARowHas(tt, a.bots.rooms[1].Title, "Unknown") {
		t.Fatal("successful room read did not recover status")
	}
	t.Log("actual loopback room failure => Unknown, independently successful room list despite failed bot list => Queue 1")
}
