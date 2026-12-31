package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yetone/alma/desktop-native/internal/api"
)

func sidebarRoomFixture(id string) api.BotRoom {
	room := api.BotRoom{ThreadID: id, Members: []api.BotRoomMember{
		{BotID: "a", Enabled: true}, {BotID: "b", Enabled: true}, {BotID: "c", Enabled: true},
		{BotID: "x", Enabled: false},
	}}
	room.Runtime.ThinkingBotIDs = []string{}
	room.Runtime.QueuedBotIDs = []string{}
	return room
}

// toriRoomSidebarTestConnected uses a loopback socket only, with a real
// nonzero api.Socket.Session. No production nil-socket test seam.
func toriRoomSidebarTestConnected(t testing.TB, a *App) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		_, _, _ = c.Read(ctx)
	}))
	sock := &api.Socket{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	up := make(chan struct{}, 1)
	done := make(chan struct{})
	sock.OnConnect = func() {
		select {
		case up <- struct{}{}:
		default:
		}
	}
	t.Cleanup(func() {
		cancel()
		sock.Close()
		<-done
		srv.Close()
	})
	go func() {
		defer close(done)
		sock.Run(ctx)
	}()
	select {
	case <-up:
	case <-time.After(5 * time.Second):
		t.Fatal("loopback room socket did not connect")
	}
	if sock.Session() == 0 {
		t.Fatal("loopback room socket has no session")
	}
	a.socket = sock
	if !a.botsRoomSocketConnected(a.client, sock, sock.Session()) {
		t.Fatal("loopback room socket was not accepted")
	}
}

func markSidebarRoomsFresh(a *App) {
	a.bots.roomsFresh = true
	a.bots.roomsFreshClient = a.client
	a.bots.roomsFreshEpoch = a.bots.roomEpoch
	a.bots.roomsFreshSession = a.socket.Session()
}

func TestToriRoomSidebarProjection(t *testing.T) {
	a := New()
	t.Cleanup(a.cancel)
	a.botsEnsureMaps()
	room := sidebarRoomFixture("room")
	a.client = api.NewClient("http://127.0.0.1:1")
	toriRoomSidebarTestConnected(t, a)
	markSidebarRoomsFresh(a)
	room.Runtime.ThinkingBotIDs = []string{"a", "a", "x", "missing", ""}
	room.Runtime.QueuedBotIDs = []string{"a", "b", "b", "x", "missing", ""}
	assert := func(want roomSidebarStatus) {
		t.Helper()
		if got := a.roomSidebarStatus(&room); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	assert(roomSidebarStatus{Known: true, Working: 1, Queued: 1})
	// Explicit empty thinking overrides an older nonempty REST snapshot.
	a.bots.thinking[room.ThreadID] = []string{}
	assert(roomSidebarStatus{Known: true, Queued: 2})
	a.bots.thinking[room.ThreadID] = []string{"b"}
	assert(roomSidebarStatus{Known: true, Working: 1, Queued: 1})
	room.Paused = true
	assert(roomSidebarStatus{Known: true, Working: 1, Paused: true})
	room.Paused = false
	delete(a.bots.thinking, room.ThreadID)
	room.Runtime.ThinkingBotIDs = nil
	assert(roomSidebarStatus{}) // missing legacy evidence is not idle
	legacy := "c"
	room.Runtime.SpeakingBotID = &legacy
	assert(roomSidebarStatus{Known: true, Working: 1, Queued: 2})
	room.Runtime.QueuedBotIDs = nil
	assert(roomSidebarStatus{}) // unknown queue, not numeric zero
	room.Runtime.QueuedBotIDs = []string{}
	room.Runtime.ThinkingBotIDs = []string{}
	assert(roomSidebarStatus{Known: true}) // modern known empty is idle
	a.botsRoomInvalidate()
	assert(roomSidebarStatus{})
	if !a.botsRoomSocketConnected(a.client, a.socket, a.socket.Session()) {
		t.Fatal("could not accept current socket")
	}
	markSidebarRoomsFresh(a)
	assert(roomSidebarStatus{Known: true})
	a.client = api.NewClient("http://127.0.0.1:2")
	assert(roomSidebarStatus{})
}

func TestToriRoomSidebarEventAndInvalidation(t *testing.T) {
	a := New()
	t.Cleanup(a.cancel)
	a.botsEnsureMaps()
	for _, id := range []string{"r1", "r2", "r3"} {
		a.bots.rooms = append(a.bots.rooms, sidebarRoomFixture(id))
	}
	// No actual request in this unit exercise.
	a.bots.loading = true
	a.client = api.NewClient("http://127.0.0.1:1")
	toriRoomSidebarTestConnected(t, a)
	markSidebarRoomsFresh(a)
	oldVer := a.sb.ver
	a.botsOnEvent(api.Event{Type: "room_state_changed", Data: json.RawMessage(`{"threadId":"r2","thinkingBotIds":["a"],"queuedBotIds":["b"]}`)})
	if a.sb.ver == oldVer {
		t.Fatal("offscreen event did not touch sidebar")
	}
	if got := a.roomSidebarStatus(&a.bots.rooms[1]); got != (roomSidebarStatus{Known: true, Working: 1}) {
		t.Fatalf("offscreen r2: %+v", got)
	}
	for _, i := range []int{0, 2} {
		if got := a.roomSidebarStatus(&a.bots.rooms[i]); got != (roomSidebarStatus{Known: true}) {
			t.Fatalf("other room: %+v", got)
		}
	}
	a.botsOnEvent(api.Event{Type: "room_state_changed", Data: json.RawMessage(`{"threadId":"r2","thinkingBotIds":[]}`)})
	if got := a.roomSidebarStatus(&a.bots.rooms[1]); got != (roomSidebarStatus{Known: true}) {
		t.Fatalf("explicit clear: %+v", got)
	}
	a.bots.thinkingAt["r2"] = time.Now()
	a.botsRoomInvalidate()
	if len(a.bots.thinking) != 0 || len(a.bots.thinkingAt) != 0 {
		t.Fatal("old overlay retained")
	}
	if got := a.roomSidebarStatus(&a.bots.rooms[1]); got != (roomSidebarStatus{}) {
		t.Fatalf("stale after epoch: %+v", got)
	}
	// Local optimistic state remains unknown until a ListRooms succeeds.
	if !a.botsRoomSocketConnected(a.client, a.socket, a.socket.Session()) {
		t.Fatal("could not accept current socket")
	}
	markSidebarRoomsFresh(a)
	a.botsChanged()
	if got := a.roomSidebarStatus(&a.bots.rooms[1]); got != (roomSidebarStatus{}) {
		t.Fatalf("local optimistic row certified: %+v", got)
	}
	// A drag, dialog or member popover from the old host must not issue
	// operations using an old bot/room ID through the replacement client.
	arranged := true
	a.bots.order = botsOrder{arranged: &arranged, dragged: "a", initial: []string{"a"}, local: []string{"a"}, saving: []string{"a"}, over: "b", sawOver: true}
	a.bots.del = botDeleteConfirm{id: "a", name: "bot", pres: presence{was: true}}
	a.bots.roomMemberAddOpen, a.bots.roomMembersFor = "r1", "r1"
	a.bots.roomMembersPres = presence{was: true}
	a.botsRoomClientChanged()
	if len(a.bots.rooms) != 0 || a.connected {
		t.Fatal("client swap retained old room list/connection")
	}
	o := a.bots.order
	if o.arranged != nil || o.dragged != "" || len(o.initial)+len(o.local)+len(o.saving) != 0 || o.over != "" || o.sawOver {
		t.Fatal("client swap retained old bot reorder")
	}
	if a.bots.del != (botDeleteConfirm{}) || a.bots.roomMemberAddOpen != "" || a.bots.roomMembersFor != "" || a.bots.roomMembersPres != (presence{}) {
		t.Fatal("client swap retained old bot/room dialog controls")
	}
}
