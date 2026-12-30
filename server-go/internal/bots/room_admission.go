// Room admission is derived from Alma's bounded room scheduler:
// https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/server-go/internal/bots/room_lanes.go
// The original MIT notice is retained in the repository LICENSE.
package bots

import (
	"context"
	"fmt"
	"sync"
)

const (
	// roomBigBrainSlots bounds bot turns running at once, across rooms
	// (Cumora bigBrainSem).
	roomBigBrainSlots = 6
	// roomTriageSlots bounds triage calls running at once (Cumora triageSem).
	roomTriageSlots = 8
)

// roomSem is a counting semaphore. A successful acquire owns one token.
type roomSem chan struct{}

func (s roomSem) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s <- struct{}{}:
		// A slot and cancellation can become ready simultaneously. Return
		// the token before returning an error when cancellation wins here.
		if err := ctx.Err(); err != nil {
			s.release()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// tryAcquire does not register or wait for a permit. Its cancellation
// contract is the same as acquire; a canceled acquire owns no token.
func (s roomSem) tryAcquire(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	select {
	case s <- struct{}{}:
		if err := ctx.Err(); err != nil {
			s.release()
			return false, err
		}
		return true, nil
	default:
		return false, nil
	}
}

func (s roomSem) release() { <-s }

// RoomProfile selects immutable concurrent room-work limits. These are
// admission caps, not CPU/RSS bounds, process limits, or provider rate limits.
type RoomProfile string

const (
	RoomProfileBalanced RoomProfile = "balanced"
	RoomProfileEco      RoomProfile = "eco"
	RoomProfileFocus    RoomProfile = "focus"
)

// ParseRoomProfile treats an unset value as the upstream default. Unknown
// values are rejected instead of silently falling back to a higher limit.
func ParseRoomProfile(value string) (RoomProfile, error) {
	switch RoomProfile(value) {
	case "", RoomProfileBalanced:
		return RoomProfileBalanced, nil
	case RoomProfileEco:
		return RoomProfileEco, nil
	case RoomProfileFocus:
		return RoomProfileFocus, nil
	default:
		return "", fmt.Errorf("room profile must be balanced, eco, or focus")
	}
}

// RoomLimits is the maximum number of simultaneous admitted jobs in each
// of the independent thinking and triage pools.
type RoomLimits struct {
	Thinking int
	Triage   int
}

// RoomAdmission is shared across rooms, not instantiated per bot. No timer,
// worker goroutine, provider call or process is started by construction.
// Its limits are immutable for the lifetime of the admission object.
type RoomAdmission struct {
	thinking roomSem
	triage   roomSem
}

// NewRoomAdmission validates a profile before allocating its two pools.
// The zero-value profile preserves upstream limits.
func NewRoomAdmission(profile RoomProfile) (*RoomAdmission, error) {
	p, err := ParseRoomProfile(string(profile))
	if err != nil {
		return nil, err
	}
	limits := RoomLimits{Thinking: roomBigBrainSlots, Triage: roomTriageSlots}
	switch p {
	case RoomProfileEco:
		limits = RoomLimits{Thinking: 2, Triage: 2}
	case RoomProfileFocus:
		limits = RoomLimits{Thinking: 1, Triage: 1}
	}
	return &RoomAdmission{
		thinking: make(roomSem, limits.Thinking),
		triage:   make(roomSem, limits.Triage),
	}, nil
}

// Limits returns the immutable pool capacities.
func (a *RoomAdmission) Limits() RoomLimits {
	return RoomLimits{Thinking: cap(a.thinking), Triage: cap(a.triage)}
}

// AcquireThinking waits for one thinking slot or context cancellation.
// On success, the caller must release the slot, preferably with defer,
// and continue to use ctx for its work. The release function is idempotent.
func (a *RoomAdmission) AcquireThinking(ctx context.Context) (func(), error) {
	return acquireRoomPermit(ctx, a.thinking)
}

// AcquireTriage is the same contract for the independent triage pool.
func (a *RoomAdmission) AcquireTriage(ctx context.Context) (func(), error) {
	return acquireRoomPermit(ctx, a.triage)
}

func acquireRoomPermit(ctx context.Context, s roomSem) (func(), error) {
	if err := s.acquire(ctx); err != nil {
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(s.release) }, nil
}
