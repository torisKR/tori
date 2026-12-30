package bots

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// The real room runner, using the existing fake host and SQLite registry,
// must not allocate hidden threads just to wait for its global permit.
func TestRoomAdmissionQueueVisibleAndLanesDeferred(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	room := rooms[0]
	if err := o.bigSem.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	permitHeld := true
	defer func() {
		if permitHeld {
			o.bigSem.release()
		}
	}()
	release := make(chan struct{})
	defer close(release)
	host.mu.Lock()
	host.turnFn = func(_ StartBotTurnOpts, stop <-chan struct{}) (string, string) {
		select {
		case <-release:
		case <-stop:
		}
		return "(no output)", ""
	}
	host.mu.Unlock()
	host.clearEvents()

	profileWake(t, o, host, room)
	want := append([]string{}, bots...)
	slices.Sort(want)
	waitForCondition(t, 3*time.Second, func() bool {
		return slices.Equal(o.roomRuntime(room).QueuedBotIDs, want)
	})
	gotRoom, err := o.GetRoom(context.Background(), room)
	if err != nil || gotRoom == nil {
		t.Fatalf("room summary: %v, %v", gotRoom, err)
	}
	if rt := gotRoom.Runtime; !slices.Equal(rt.QueuedBotIDs, want) || len(rt.ThinkingBotIDs) != 0 || len(rt.SpeakingBotIDs) != 0 || rt.SpeakingBotID != nil {
		t.Fatalf("room summary while waiting: %+v", rt)
	}
	if n := len(host.RoomLanes(context.Background(), room)); n != 0 {
		t.Fatalf("created %d hidden lanes before admission; want zero", n)
	}
	if len(profileStarted(host)) != 0 {
		t.Fatal("model started without the sole permit")
	}
	sawQueue := func() bool {
		host.evMu.Lock()
		defer host.evMu.Unlock()
		for _, e := range host.events {
			if m, ok := e.data.(map[string]any); ok && e.typ == "room_state_changed" && m["threadId"] == room {
				q, ok := m["queuedBotIds"].([]string)
				thinking, thinkingOK := m["thinkingBotIds"].([]string)
				if ok && thinkingOK && slices.Equal(q, want) && len(thinking) == 0 {
					return true
				}
			}
		}
		return false
	}
	waitForCondition(t, 3*time.Second, sawQueue)

	o.bigSem.release()
	permitHeld = false
	waitForCondition(t, 3*time.Second, func() bool {
		rt := o.roomRuntime(room)
		return len(profileStarted(host)) == 1 && len(rt.ThinkingBotIDs) == 1 && len(rt.QueuedBotIDs) == len(bots)-1
	})
	rt := o.roomRuntime(room)
	started := profileStarted(host)[0]
	if rt.ThinkingBotIDs[0] != started.BotID || slices.Contains(rt.QueuedBotIDs, started.BotID) || !slices.Equal(rt.SpeakingBotIDs, rt.ThinkingBotIDs) {
		t.Fatalf("admission did not move %s from queue to thinking: %+v", started.BotID, rt)
	}
	lanes := host.RoomLanes(context.Background(), room)
	if len(lanes) != 1 || lanes[started.BotID] == "" {
		t.Fatalf("hidden lanes while one admitted: %v", lanes)
	}
	if got := cap(o.bigSem); got != 1 {
		t.Fatalf("thinking cap is %d", got)
	}
}

func TestRoomAdmissionQueueStopWithoutCreatingLanes(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	room := rooms[1]
	if err := o.bigSem.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer o.bigSem.release()
	profileWake(t, o, host, room)
	waitForCondition(t, 3*time.Second, func() bool {
		return len(o.roomRuntime(room).QueuedBotIDs) == len(bots)
	})
	if stopped := o.StopRoom(room); stopped != len(bots) {
		t.Fatalf("stopped %d; want %d", stopped, len(bots))
	}
	if rt := o.roomRuntime(room); len(rt.QueuedBotIDs) != 0 {
		t.Fatalf("stopped bots still queued: %v", rt.QueuedBotIDs)
	}
	if !roomsIdle(o, 3*time.Second) {
		t.Fatal("stopped queue did not leave its admission wait")
	}
	if len(host.RoomLanes(context.Background(), room)) != 0 || len(profileStarted(host)) != 0 {
		t.Fatal("canceled queue created a hidden lane or started a turn")
	}
	if got := len(o.bigSem); got != 1 {
		t.Fatalf("canceled wait changed the externally held permit: %d", got)
	}
}

// Hold only the first queue notification until the test lets it through.
// Existing synchronous notifications of admitted turns remain available.
type blockedQueueHost struct {
	*fakeHost
	blocked  atomic.Bool
	deadline atomic.Bool
	started  chan struct{}
	unblock  chan struct{}
	exited   chan struct{}
}

func (h *blockedQueueHost) Broadcast(ctx context.Context, typ string, data any) {
	if m, ok := data.(map[string]any); ok && typ == "room_state_changed" {
		if q, _ := m["queuedBotIds"].([]string); len(q) != 0 && h.blocked.CompareAndSwap(false, true) {
			_, deadline := ctx.Deadline()
			h.deadline.Store(deadline)
			close(h.started)
			<-h.unblock
			defer close(h.exited)
		}
	}
	h.fakeHost.Broadcast(ctx, typ, data)
}

func TestRoomAdmissionQueueNotificationDoesNotBlockAdmission(t *testing.T) {
	o, host, rooms, _ := newProfileRooms(t, RoomProfileFocus)
	room := rooms[0]
	wrapper := &blockedQueueHost{
		fakeHost: host,
		started:  make(chan struct{}),
		unblock:  make(chan struct{}),
		exited:   make(chan struct{}),
	}
	o.Attach(wrapper)
	blocked := true
	defer func() {
		if blocked {
			close(wrapper.unblock)
		}
	}()
	if err := o.bigSem.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	permitHeld := true
	defer func() {
		if permitHeld {
			o.bigSem.release()
		}
	}()
	release := make(chan struct{})
	defer close(release)
	host.mu.Lock()
	host.turnFn = func(_ StartBotTurnOpts, stop <-chan struct{}) (string, string) {
		select {
		case <-release:
		case <-stop:
		}
		return "(no output)", ""
	}
	host.mu.Unlock()
	profileWake(t, o, host, room)
	select {
	case <-wrapper.started:
	case <-time.After(3 * time.Second):
		t.Fatal("no queue notification reached the host")
	}
	o.bigSem.release()
	permitHeld = false
	waitForCondition(t, 3*time.Second, func() bool {
		return len(profileStarted(host)) == 1
	})
	// The admitted turn can start while the earlier queue broadcast is held.
	close(wrapper.unblock)
	blocked = false
	select {
	case <-wrapper.exited:
	case <-time.After(3 * time.Second):
		t.Fatal("queue broadcast did not leave")
	}
	o.StopRoom(room)
	if !roomsIdle(o, 3*time.Second) {
		t.Fatal("stopping the room did not drain its work")
	}
	waitForCondition(t, 3*time.Second, func() bool {
		host.evMu.Lock()
		defer host.evMu.Unlock()
		for i := len(host.events) - 1; i >= 0; i-- {
			e := host.events[i]
			if m, ok := e.data.(map[string]any); ok && e.typ == "room_state_changed" && m["threadId"] == room {
				q, qOK := m["queuedBotIds"].([]string)
				thinking, tOK := m["thinkingBotIds"].([]string)
				return qOK && tOK && len(q) == 0 && len(thinking) == 0
			}
		}
		return false
	})
}

// Queue notifications must not impose a new short deadline on the shared
// WebSocket. A timed out write can close the entire upstream bridge.
func TestRoomAdmissionQueueNotificationNoTransportDeadline(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	room := rooms[0]
	wrapper := &blockedQueueHost{
		fakeHost: host, started: make(chan struct{}),
		unblock: make(chan struct{}), exited: make(chan struct{}),
	}
	o.Attach(wrapper)
	defer close(wrapper.unblock)
	if err := o.bigSem.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer o.bigSem.release()
	host.human("Check release")
	o.wakeRunner(room, bots[0]) // no routing-context broadcast
	select {
	case <-wrapper.started:
	case <-time.After(3 * time.Second):
		t.Fatal("no queue notification reached the host")
	}
	if wrapper.deadline.Load() {
		t.Fatal("queue notifier imposed a deadline on the shared transport")
	}
	o.StopRoom(room)
}

// If the room disappears while an advisory queue event is in flight, the
// older event must not be the final snapshot seen by the client.
func TestRoomAdmissionQueueNotificationAfterRoomDeleted(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	room := rooms[0]
	wrapper := &blockedQueueHost{
		fakeHost: host, started: make(chan struct{}),
		unblock: make(chan struct{}), exited: make(chan struct{}),
	}
	o.Attach(wrapper)
	blocked := true
	defer func() {
		if blocked {
			close(wrapper.unblock)
		}
	}()
	if err := o.bigSem.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer o.bigSem.release()
	host.human("Delete me")
	o.wakeRunner(room, bots[0])
	select {
	case <-wrapper.started:
	case <-time.After(3 * time.Second):
		t.Fatal("no queue notification reached the host")
	}
	if err := o.DeleteRoom(context.Background(), room, false); err != nil {
		t.Fatal(err)
	}
	close(wrapper.unblock)
	blocked = false
	select {
	case <-wrapper.exited:
	case <-time.After(3 * time.Second):
		t.Fatal("old queue event did not return")
	}
	waitForCondition(t, 3*time.Second, func() bool {
		host.evMu.Lock()
		defer host.evMu.Unlock()
		for i := len(host.events) - 1; i >= 0; i-- {
			e := host.events[i]
			if m, ok := e.data.(map[string]any); ok && e.typ == "room_state_changed" && m["threadId"] == room {
				q, qOK := m["queuedBotIds"].([]string)
				thinking, tOK := m["thinkingBotIds"].([]string)
				return qOK && tOK && len(q) == 0 && len(thinking) == 0
			}
		}
		return false
	})
	if rt := o.roomRuntime(room); len(rt.QueuedBotIDs) != 0 || len(rt.ThinkingBotIDs) != 0 {
		t.Fatalf("deleted room runtime: %+v", rt)
	}
	if len(host.RoomLanes(context.Background(), room)) != 0 || len(profileStarted(host)) != 0 {
		t.Fatal("deleted queued room allocated a lane or started a turn")
	}
}
