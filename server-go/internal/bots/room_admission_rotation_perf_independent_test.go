//go:build linux && tori_admission_bench

package bots

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// Same-workload observational comparison. Old lane histories are synthetic
// fakeHost slice entries, not real conversations or actual DB thread rows.
func TestToriAdmissionRotationPerfIndependent(t *testing.T) {
	o, base, rooms, bots := newProfileRooms(t, RoomProfileFocus)
	host := &perfAdmissionHost{fakeHost: base}
	old := map[string]string{}
	for _, bot := range bots {
		id, err := base.CreateRoomLane(context.Background(), rooms[1], bot, "synthetic-old", "p:m")
		if err != nil {
			t.Fatal(err)
		}
		old[bot] = id
		base.mu.Lock()
		if base.laneTexts == nil {
			base.laneTexts = map[string][]string{}
		}
		base.laneTexts[id] = make([]string, roomLaneRotateAt+1)
		base.mu.Unlock()
	}
	o.Attach(host)
	release := make(chan struct{})
	closed := false
	free := func() {
		if !closed {
			close(release)
			closed = true
		}
	}
	t.Cleanup(free)
	base.mu.Lock()
	base.turnFn = func(_ StartBotTurnOpts, stop <-chan struct{}) (string, string) {
		select {
		case <-release:
		case <-stop:
		}
		return "(no output)", ""
	}
	base.mu.Unlock()
	originals := func() int {
		n := 0
		for _, bot := range bots {
			if base.laneOf(rooms[1], bot) == old[bot] {
				n++
			}
		}
		return n
	}
	buf := make([]byte, 512*1024)
	began := time.Now()
	initial := perfSampleAdmission(t, o, host, rooms, began)
	if originals() != len(bots) {
		t.Fatal("invalid old lane fixture")
	}
	profileWake(t, o, base, rooms[0])
	waitForCondition(t, 5*time.Second, func() bool { return len(profileStarted(base)) == 1 })
	profileWake(t, o, base, rooms[1])
	waitForCondition(t, 5*time.Second, func() bool {
		n, ok := perfBlockedRunners(buf)
		return ok && n == len(bots)*2-1 && perfBusy(o, rooms) == len(bots)*2
	})
	saturated := perfSampleAdmission(t, o, host, rooms, began)
	origSaturated := originals()
	if got := o.StopRoom(rooms[1]); got != len(bots) {
		t.Fatalf("stopped %d", got)
	}
	waitForCondition(t, 5*time.Second, func() bool { return perfQuiet(o, rooms[1:]) })
	stopped := perfSampleAdmission(t, o, host, rooms, began)
	origStopped := originals()
	if saturated.Starts != 1 || stopped.Starts != 1 {
		t.Fatal("canceled room admitted pre-release")
	}
	free()
	waitForCondition(t, 5*time.Second, func() bool { return perfQuiet(o, rooms) })
	beforeRewake := perfSampleAdmission(t, o, host, rooms, began)
	origBeforeRewake := originals()
	if len(profileStarted(base)) != len(bots) {
		t.Fatal("active room failed to drain once")
	}
	profileWake(t, o, base, rooms[1])
	waitForCondition(t, 5*time.Second, func() bool { return perfQuiet(o, rooms) && len(profileStarted(base)) == len(bots)*2 })
	final := perfSampleAdmission(t, o, host, rooms, began)
	seen := map[[2]string]int{}
	for _, turn := range profileStarted(base) {
		seen[[2]string{turn.RoomThreadID, turn.BotID}]++
	}
	for _, room := range rooms {
		for _, bot := range bots {
			if seen[[2]string{room, bot}] != 1 {
				t.Fatal("missing or duplicate model turn")
			}
		}
	}
	if final.Deletes != uint64(len(bots)) || originals() != 0 || final.Created != uint64(len(bots)*2) ||
		final.StoredLanes != len(bots)*2 || final.Thinking != 0 || final.Queued != 0 || final.Slots != 0 {
		t.Fatal(fmt.Sprintf("unexpected final metrics %+v; old retained %d", final, originals()))
	}
	for _, bot := range bots {
		newID := base.laneOf(rooms[1], bot)
		if newID == "" || newID == old[bot] {
			t.Fatal("later admitted wake failed replacement")
		}
	}
	report := map[string]any{"profile": "focus", "mode": "rotate-cancel-rewake", "old_initial": len(bots),
		"old_saturated": origSaturated, "old_stopped": origStopped, "old_before_rewake": origBeforeRewake,
		"old_final": originals(), "lane_rotate_at": roomLaneRotateAt, "old_fake_message_count": roomLaneRotateAt + 1,
		"initial": initial, "saturated": saturated, "stopped": stopped, "before_rewake": beforeRewake, "final": final}
	b, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("TORI_ADMISSION_ROTATION_JSON %s", b)
}
