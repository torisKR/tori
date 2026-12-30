package bots

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// Exercise the real upstream Orchestrator and room wake path using its existing
// SQLite test registry and fake model host; no model API or CLI is launched.
func newProfileRooms(t *testing.T, profile RoomProfile) (*Orchestrator, *fakeHost, []string, []string) {
	t.Helper()
	ctx := context.Background()
	db, dir := openTestDB(t)
	reg := NewRegistry(func() *sql.DB { return db }, dir)
	if _, err := reg.EnsureDefaultBot(ctx, ""); err != nil {
		t.Fatal(err)
	}
	des, err := reg.CreateBotFromTemplate(ctx, "designer", CreateBotInput{})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := reg.CreateBotFromTemplate(ctx, "developer", CreateBotInput{})
	if err != nil {
		t.Fatal(err)
	}
	bots := []string{DefaultBotID, des.ID, dev.ID}
	o, err := NewOrchestratorWithRoomProfile(reg, profile)
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{db: db, msgTexts: map[string]string{}, orch: o}
	o.Attach(host)
	fastRoomTiming(t, o)
	var rooms []string
	for range 2 {
		room, err := o.CreateRoom(ctx, CreateRoomInput{MemberBotIDs: bots})
		if err != nil {
			t.Fatal(err)
		}
		rooms = append(rooms, room.ThreadID)
	}
	return o, host, rooms, bots
}

func profileWake(t *testing.T, o *Orchestrator, host *fakeHost, room string) {
	t.Helper()
	const text = "Prepare the release plan"
	host.human(text)
	if err := o.OnUserMessage(context.Background(), room, "", text); err != nil {
		t.Fatal(err)
	}
}

func profileStarted(host *fakeHost) []StartBotTurnOpts {
	host.mu.Lock()
	defer host.mu.Unlock()
	return append([]StartBotTurnOpts(nil), host.startedTurns...)
}

func profileWaitBusy(t *testing.T, o *Orchestrator, rooms []string, count int) {
	t.Helper()
	waitForCondition(t, 3*time.Second, func() bool {
		o.mu.Lock()
		defer o.mu.Unlock()
		n := 0
		for _, room := range rooms {
			if st := o.rooms[room]; st != nil {
				for _, r := range st.runners {
					if r.busy {
						n++
					}
				}
			}
		}
		return n == count
	})
}

func TestRoomProfileConstructorPreservesDefaultAndRejectsInvalid(t *testing.T) {
	o := NewOrchestrator(nil)
	if cap(o.bigSem) != 6 || cap(o.triageSem) != 8 {
		t.Fatalf("legacy constructor caps: %d/%d", cap(o.bigSem), cap(o.triageSem))
	}
	for _, tc := range []struct {
		p             RoomProfile
		think, triage int
	}{
		{RoomProfileBalanced, 6, 8},
		{RoomProfileEco, 2, 2},
		{RoomProfileFocus, 1, 1},
	} {
		o, err := NewOrchestratorWithRoomProfile(nil, tc.p)
		if err != nil {
			t.Fatal(err)
		}
		if cap(o.bigSem) != tc.think || cap(o.triageSem) != tc.triage {
			t.Fatalf("%s caps: %d/%d; want %d/%d", tc.p, cap(o.bigSem), cap(o.triageSem), tc.think, tc.triage)
		}
	}
	if o, err := NewOrchestratorWithRoomProfile(nil, RoomProfile("invalid")); o != nil || err == nil {
		t.Fatalf("invalid profile constructed: %v, %v", o, err)
	}
}

func TestRoomEcoProfileSharesThinkingCapAcrossActualRoomWakes(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileEco)
	release := make(chan struct{}, 1)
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
	for _, room := range rooms {
		profileWake(t, o, host, room)
	}
	want := len(rooms) * len(bots)
	profileWaitBusy(t, o, rooms, want)
	waitForCondition(t, 3*time.Second, func() bool { return len(profileStarted(host)) >= 2 })
	if got := len(profileStarted(host)); got != 2 || len(o.bigSem) != 2 {
		t.Fatalf("eco shared cap: %d starts, %d occupied; want 2/2", got, len(o.bigSem))
	}
	for n := 3; n <= want; n++ {
		release <- struct{}{}
		waitForCondition(t, 3*time.Second, func() bool { return len(profileStarted(host)) >= n })
		if got := len(profileStarted(host)); got != n {
			t.Fatalf("started %d; exactly %d permits should have been admitted", got, n)
		}
	}
	for range 2 {
		release <- struct{}{}
	}
	if !roomsIdle(o, 3*time.Second) {
		t.Fatal("room runs did not finish")
	}
	seen := map[[2]string]int{}
	for _, turn := range profileStarted(host) {
		seen[[2]string{turn.RoomThreadID, turn.BotID}]++
	}
	for _, room := range rooms {
		for _, id := range bots {
			if seen[[2]string{room, id}] != 1 {
				t.Fatalf("room/bot %s/%s ran %d times; want exactly once", room, id, seen[[2]string{room, id}])
			}
		}
	}
	if len(o.bigSem) != 0 {
		t.Fatalf("thinking slot leak: %d", len(o.bigSem))
	}
}

func TestRoomFocusStopCancelsQueuedRoomWhileAnotherHoldsSlot(t *testing.T) {
	o, host, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	release := make(chan struct{})
	host.mu.Lock()
	host.turnFn = func(_ StartBotTurnOpts, stop <-chan struct{}) (string, string) {
		select {
		case <-release:
		case <-stop:
		}
		return "(no output)", ""
	}
	host.mu.Unlock()
	profileWake(t, o, host, rooms[0])
	waitForCondition(t, 3*time.Second, func() bool { return len(profileStarted(host)) == 1 })
	profileWake(t, o, host, rooms[1])
	profileWaitBusy(t, o, rooms, len(rooms)*len(bots))
	if got := len(profileStarted(host)); got != 1 {
		t.Fatalf("focus admitted %d models before slot released", got)
	}
	if got := o.StopRoom(rooms[1]); got != len(bots) {
		t.Fatalf("stopped %d queued members; want %d", got, len(bots))
	}
	// Ensure the canceled room leaves the admission wait while first room
	// is still holding the sole slot.
	profileWaitBusy(t, o, rooms[0:1], len(bots))
	waitForCondition(t, 3*time.Second, func() bool {
		o.mu.Lock()
		defer o.mu.Unlock()
		st := o.rooms[rooms[1]]
		for _, r := range st.runners {
			if r.busy || r.timer != nil || r.pending {
				return false
			}
		}
		return true
	})
	close(release)
	if !roomsIdle(o, 3*time.Second) {
		t.Fatal("room runs did not finish")
	}
	turns := profileStarted(host)
	if len(turns) != len(bots) {
		t.Fatalf("got %d starts; want only %d in first room", len(turns), len(bots))
	}
	for _, tr := range turns {
		if tr.RoomThreadID != rooms[0] {
			t.Fatalf("canceled room started %q", tr.RoomThreadID)
		}
	}
	if len(o.bigSem) != 0 {
		t.Fatalf("thinking slot leak: %d", len(o.bigSem))
	}
}
