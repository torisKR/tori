package bots

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRoomSemCanceledBeforeAcquire(t *testing.T) {
	s := make(roomSem, 2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	accepted := 0
	for range 512 {
		if err := s.acquire(ctx); err == nil {
			accepted++
			s.release()
		} else if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
	}
	if accepted > 0 {
		t.Fatalf("accepted %d pre-cancelled acquisitions; want zero", accepted)
	}
	if got := len(s); got != 0 {
		t.Fatalf("leaked %d tokens after cancellation", got)
	}
}

func TestRoomProfiles(t *testing.T) {
	cases := []struct {
		input  string
		limits RoomLimits
	}{
		{"", RoomLimits{Thinking: 6, Triage: 8}},
		{"balanced", RoomLimits{Thinking: 6, Triage: 8}},
		{"eco", RoomLimits{Thinking: 2, Triage: 2}},
		{"focus", RoomLimits{Thinking: 1, Triage: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			p, err := ParseRoomProfile(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			a, err := NewRoomAdmission(p)
			if err != nil {
				t.Fatal(err)
			}
			if got := a.Limits(); got != tc.limits {
				t.Fatalf("limits = %+v; want %+v", got, tc.limits)
			}
		})
	}
}

func TestInvalidRoomProfilesReject(t *testing.T) {
	for _, bad := range []string{"Eco", " eco", "eco ", "0", "unlimited", "eco\nfocus", "unknown"} {
		t.Run(bad, func(t *testing.T) {
			if _, err := ParseRoomProfile(bad); err == nil {
				t.Fatal("accepted invalid profile")
			}
			if a, err := NewRoomAdmission(RoomProfile(bad)); err == nil || a != nil {
				t.Fatal("constructed invalid profile")
			}
		})
	}
}

func newAdmissionForTest(t *testing.T, p RoomProfile) *RoomAdmission {
	t.Helper()
	a, err := NewRoomAdmission(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func receiveRelease(t *testing.T, got <-chan func()) func() {
	t.Helper()
	select {
	case release := <-got:
		if release == nil {
			t.Fatal("worker returned a nil release")
		}
		return release
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not receive a slot")
		return nil
	}
}

// One admission object is shared by all simulated room workers. Start more
// work than slots, drain one at a time, and verify both peak and completion.
func TestSharedRoomAdmissionBoundsEveryWorker(t *testing.T) {
	for _, p := range []RoomProfile{RoomProfileBalanced, RoomProfileEco, RoomProfileFocus} {
		t.Run(string(p), func(t *testing.T) {
			a := newAdmissionForTest(t, p)
			for _, pool := range []struct {
				name    string
				n       int
				acquire func(context.Context) (func(), error)
			}{
				{"thinking", a.Limits().Thinking, a.AcquireThinking},
				{"triage", a.Limits().Triage, a.AcquireTriage},
			} {
				t.Run(pool.name, func(t *testing.T) {
					const workers = 18
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					got := make(chan func(), workers)
					errs := make(chan error, workers)
					var active, peak atomic.Int32
					for range workers {
						go func() {
							release, err := pool.acquire(ctx)
							if err != nil {
								errs <- err
								return
							}
							cur := active.Add(1)
							for old := peak.Load(); cur > old && !peak.CompareAndSwap(old, cur); old = peak.Load() {
							}
							got <- func() {
								active.Add(-1)
								release()
							}
						}()
					}
					held := make([]func(), pool.n)
					defer func() {
						for _, release := range held {
							if release != nil {
								release()
							}
						}
					}()
					for i := range held {
						held[i] = receiveRelease(t, got)
					}
					for i := pool.n; i < workers; i++ {
						slot := i % len(held)
						held[slot]()
						held[slot] = nil
						held[slot] = receiveRelease(t, got)
					}
					for i := range held {
						held[i]()
						held[i] = nil
					}
					select {
					case err := <-errs:
						t.Fatalf("a queued worker failed: %v", err)
					default:
					}
					if got := peak.Load(); got != int32(pool.n) {
						t.Fatalf("peak = %d; want %d", got, pool.n)
					}
					if got := active.Load(); got != 0 {
						t.Fatalf("still active: %d", got)
					}
				})
			}
		})
	}
}

func TestRoomAdmissionCanceledWaiterDoesNotStealSlot(t *testing.T) {
	a := newAdmissionForTest(t, RoomProfileFocus)
	ctx, cancelTest := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelTest()
	release, err := a.AcquireThinking(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	waitCtx, cancelWait := context.WithCancel(ctx)
	defer cancelWait()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		rel, err := a.AcquireThinking(waitCtx)
		if rel != nil {
			rel()
		}
		done <- err
	}()
	<-started
	cancelWait()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want canceled, got %v", err)
		}
	case <-ctx.Done():
		t.Fatal("queued cancellation did not return")
	}
	if got := len(a.thinking); got != 1 {
		t.Fatalf("canceled waiter changed occupied slot count to %d", got)
	}
	release()
	next, err := a.AcquireThinking(ctx)
	if err != nil {
		t.Fatal(err)
	}
	next()
}

func TestRoomAdmissionPoolsIndependentAndReleaseIdempotent(t *testing.T) {
	a := newAdmissionForTest(t, RoomProfileFocus)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	thinking, err := a.AcquireThinking(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer thinking()
	triage, err := a.AcquireTriage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer triage()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			thinking()
			triage()
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("release was not idempotent")
	}
	for _, acquire := range []func(context.Context) (func(), error){a.AcquireThinking, a.AcquireTriage} {
		release, err := acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
}
