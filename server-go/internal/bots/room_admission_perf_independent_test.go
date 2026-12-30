//go:build linux && tori_admission_bench

package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Instrument the actual Orchestrator's RoomHost calls. Only fakeHost,
// synthetic SQLite and in-process goroutines run; no provider or app.
type perfAdmissionHost struct {
	*fakeHost
	creates, created, lookups, deletes, messageCounts atomic.Uint64
}

func (h *perfAdmissionHost) CreateRoomLane(ctx context.Context, room, botID, title, model string) (string, error) {
	h.creates.Add(1)
	id, err := h.fakeHost.CreateRoomLane(ctx, room, botID, title, model)
	if err == nil {
		h.created.Add(1)
	}
	return id, err
}

func (h *perfAdmissionHost) RoomLanes(ctx context.Context, room string) map[string]string {
	h.lookups.Add(1)
	return h.fakeHost.RoomLanes(ctx, room)
}

func (h *perfAdmissionHost) DeleteThread(ctx context.Context, id string) error {
	h.deletes.Add(1)
	return h.fakeHost.DeleteThread(ctx, id)
}

func (h *perfAdmissionHost) ThreadMessageCount(ctx context.Context, id string) int {
	h.messageCounts.Add(1)
	return h.fakeHost.ThreadMessageCount(ctx, id)
}

type perfAdmissionSample struct {
	LaneCreates   uint64 `json:"lane_create_calls"`
	Created       uint64 `json:"lane_created"`
	Lookups       uint64 `json:"lane_lookup_calls"`
	Deletes       uint64 `json:"delete_calls"`
	MessageCounts uint64 `json:"lane_message_count_calls"`
	StoredLanes   int    `json:"fake_stored_lanes"`
	Owners        int    `json:"orchestrator_lane_owners"`
	Starts        int    `json:"fake_model_starts"`
	Events        int    `json:"fake_broadcasts"`
	Busy          int    `json:"busy_runners"`
	Queued        int    `json:"runtime_queued_ids"`
	Thinking      int    `json:"runtime_thinking_ids"`
	Slots         int    `json:"occupied_thinking_slots"`
	SmallCalls    int    `json:"fake_small_calls"`
	Goroutines    int    `json:"go_goroutines"`
	HeapAlloc     uint64 `json:"go_heap_alloc_bytes"`
	TotalAlloc    uint64 `json:"go_total_alloc_bytes"`
	CPUUS         int64  `json:"process_cpu_us"`
	PeakRSSKiB    int64  `json:"process_peak_rss_kib"`
	ElapsedUS     int64  `json:"elapsed_us"`
}

// Observe a real blocked acquire stack rather than assume a busy runner has
// reached the thinking pool. Candidate keeps roomSem.acquire on blocking path.
func perfBlockedRunners(buf []byte) (int, bool) {
	n := runtime.Stack(buf, true)
	if n == len(buf) {
		return 0, false
	}
	count := 0
	for _, stack := range bytes.Split(buf[:n], []byte("\n\n")) {
		if bytes.Contains(stack, []byte("roomSem.acquire(")) &&
			bytes.Contains(stack, []byte("runLane(")) {
			count++
		}
	}
	return count, true
}

func perfBusy(o *Orchestrator, rooms []string) int {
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
	return n
}

func perfQuiet(o *Orchestrator, rooms []string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, room := range rooms {
		if st := o.rooms[room]; st != nil {
			for _, r := range st.runners {
				if r.busy || r.pending || r.timer != nil || r.retry != nil {
					return false
				}
			}
		}
	}
	return true
}

func perfSampleAdmission(t *testing.T, o *Orchestrator, host *perfAdmissionHost, rooms []string, start time.Time) perfAdmissionSample {
	t.Helper()
	s := perfAdmissionSample{
		LaneCreates: host.creates.Load(), Created: host.created.Load(),
		Lookups: host.lookups.Load(), Deletes: host.deletes.Load(), MessageCounts: host.messageCounts.Load(),
		Slots: len(o.bigSem), Busy: perfBusy(o, rooms),
		ElapsedUS: time.Since(start).Microseconds(),
	}
	host.mu.Lock()
	s.StoredLanes, s.Starts, s.SmallCalls = len(host.lanes), len(host.startedTurns), host.smallCalls
	host.mu.Unlock()
	host.evMu.Lock()
	s.Events = len(host.events)
	host.evMu.Unlock()
	o.mu.Lock()
	s.Owners = len(o.laneOwners)
	o.mu.Unlock()
	for _, room := range rooms {
		rt := o.roomRuntime(room)
		s.Queued += len(rt.QueuedBotIDs)
		s.Thinking += len(rt.ThinkingBotIDs)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	s.HeapAlloc, s.TotalAlloc = m.HeapAlloc, m.TotalAlloc
	s.Goroutines = runtime.NumGoroutine()
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		t.Fatalf("getrusage: %v", err)
	}
	s.CPUUS = r.Utime.Sec*1000000 + r.Utime.Usec + r.Stime.Sec*1000000 + r.Stime.Usec
	s.PeakRSSKiB = r.Maxrss
	return s
}

func TestToriAdmissionPerfIndependent(t *testing.T) {
	for _, profile := range []RoomProfile{RoomProfileFocus, RoomProfileEco, RoomProfileBalanced} {
		for _, mode := range []string{"cancel", "drain"} {
			t.Run(fmt.Sprintf("%s-%s", profile, mode), func(t *testing.T) {
				o, base, rooms, bots := newProfileRooms(t, profile)
				host := &perfAdmissionHost{fakeHost: base}
				o.Attach(host)
				// A real fake-model turn in each admitted slot stays blocked,
				// not an artificially reserved semaphore. 8 extra rooms are
				// independently woken while the global pool is saturated.
				capacity := cap(o.bigSem)
				activeN := (capacity + len(bots) - 1) / len(bots)
				const waitingRooms = 8
				for len(rooms) < activeN+waitingRooms {
					r, err := o.CreateRoom(context.Background(), CreateRoomInput{MemberBotIDs: bots})
					if err != nil {
						t.Fatal(err)
					}
					rooms = append(rooms, r.ThreadID)
				}
				release := make(chan struct{})
				var once sync.Once
				free := func() { once.Do(func() { close(release) }) }
				t.Cleanup(free)
				host.mu.Lock()
				host.turnFn = func(_ StartBotTurnOpts, stop <-chan struct{}) (string, string) {
					select {
					case <-release:
					case <-stop:
					}
					return "(no output)", ""
				}
				host.mu.Unlock()
				// Avoid profiling synthetic log I/O; Broadcast events are still
				// counted by the test host. No network or OS child processes.
				out := log.Writer()
				log.SetOutput(io.Discard)
				t.Cleanup(func() { log.SetOutput(out) })
				buf := make([]byte, 512*1024)
				start := time.Now()
				initial := perfSampleAdmission(t, o, host, rooms, start)
				for _, room := range rooms[:activeN] {
					profileWake(t, o, base, room)
				}
				waitForCondition(t, 5*time.Second, func() bool { return len(profileStarted(base)) == capacity })
				for _, room := range rooms[activeN:] {
					profileWake(t, o, base, room)
				}
				wantTotal := len(rooms) * len(bots)
				waitForCondition(t, 8*time.Second, func() bool {
					if perfBusy(o, rooms) != wantTotal || len(profileStarted(base)) != capacity {
						return false
					}
					n, ok := perfBlockedRunners(buf)
					return ok && n == wantTotal-capacity
				})
				blocked := perfSampleAdmission(t, o, host, rooms, start)
				if blocked.Starts != capacity || blocked.Slots != capacity || blocked.Busy != wantTotal {
					t.Fatalf("incorrect saturation: %+v", blocked)
				}
				if blocked.Thinking != capacity {
					t.Fatalf("incorrect active thinking IDs: %+v", blocked)
				}
				stopCount := 0
				expectedStarts := wantTotal
				if mode == "cancel" {
					for _, room := range rooms[activeN:] {
						stopCount += o.StopRoom(room)
					}
					if stopCount != waitingRooms*len(bots) {
						t.Fatalf("unexpected stop count %d", stopCount)
					}
					waitForCondition(t, 5*time.Second, func() bool { return perfQuiet(o, rooms[activeN:]) })
					expectedStarts = activeN * len(bots)
					if len(profileStarted(base)) != capacity {
						t.Fatal("a waiting room ran before permit release")
					}
				}
				afterStop := perfSampleAdmission(t, o, host, rooms, start)
				free()
				waitForCondition(t, 8*time.Second, func() bool { return perfQuiet(o, rooms) })
				if len(o.bigSem) != 0 {
					t.Fatal("thinking permit leaked")
				}
				final := perfSampleAdmission(t, o, host, rooms, start)
				turns := profileStarted(base)
				if len(turns) != expectedStarts {
					t.Fatalf("started %d; expected %d", len(turns), expectedStarts)
				}
				wantRooms := rooms
				if mode == "cancel" {
					wantRooms = rooms[:activeN]
				}
				seen := map[[2]string]int{}
				for _, turn := range turns {
					seen[[2]string{turn.RoomThreadID, turn.BotID}]++
				}
				for _, room := range wantRooms {
					for _, bot := range bots {
						if seen[[2]string{room, bot}] != 1 {
							t.Fatalf("lost or duplicate turn")
						}
					}
				}
				if len(seen) != expectedStarts || final.Thinking != 0 || final.Queued != 0 || final.Busy != 0 || final.SmallCalls != 0 {
					t.Fatalf("unexpected final activity: %+v", final)
				}
				report := map[string]any{"profile": profile, "mode": mode, "rooms": len(rooms), "bots_per_room": len(bots),
					"capacity": capacity, "blocked_callers_proven": wantTotal - capacity, "cancelled_waiting": stopCount,
					"expected_model_starts": expectedStarts, "initial": initial, "saturated": blocked, "after_stop": afterStop, "final": final}
				b, err := json.Marshal(report)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("TORI_ADMISSION_PERF_JSON %s", b)
			})
		}
	}
}
