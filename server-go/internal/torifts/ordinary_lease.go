package torifts

import (
	"context"
	"errors"
	"os"
	"sync"
)

// This deliberately incomplete profile is never the production "complete"
// generation. Memory vec0, actual runtime/writers, cross-language access and
// actual target lease handoff still must be verified.
const OrdinaryReviewScope = "ordinary80-plus-fts-core-review-only"
const OrdinaryReviewGeneration = "ordinary80-fts-core-candidate"
const OrdinaryReviewMemoryState = "vector-required-unavailable"

var ErrFreshOrdinaryLeaseUnavailable = errors.New("Tori fresh ordinary review lease unavailable")

// FreshOrdinaryLease binds the owner-private directory FD/inode to one
// synthetic/review bootstrap, not app/Node authorization. The actual
// advisory OS lock is verified on Linux only; Darwin review source is
// unverified on a native host and refuses ambiguous ACL evidence. A caller
// cannot fabricate its unexported descriptor with boolean assertions.
type FreshOrdinaryLease struct{ *ordinaryLeaseState }
type ordinaryLeaseState struct {
	mu                   sync.Mutex
	rootPath             string
	file                 *os.File
	rootInfo, parentInfo os.FileInfo
	platform             any // native descriptor state, never caller input
	used, closed         bool
}

type OrdinaryReviewResult struct {
	CandidateInitialized bool
	Committed            bool
	ReadyForApp          bool // always false
	Reason               string
	Blockers             []string
}

func ordinaryReviewResult(r CoreInitResult) OrdinaryReviewResult {
	return OrdinaryReviewResult{
		CandidateInitialized: r.Action == CoreCandidateInitialized && r.Reason == OrdinaryReviewGeneration,
		Committed:            r.Committed, ReadyForApp: false, Reason: r.Reason,
		Blockers: []string{"required-memory-embeddings-vec0-unverified", "actual-runtime-and-native-closure-unverified", "cross-language-writer-lease-and-gates-unverified", "lazy-title-ocr-fts-unverified"},
	}
}

// InitializeFreshOrdinaryReview consumes one held ordinary-review lease.
// It is not wired into any startup. It never accepts existing databases and
// does not produce a full-app marker even after a successful transaction.
func InitializeFreshOrdinaryReview(ctx context.Context, lease *FreshOrdinaryLease) OrdinaryReviewResult {
	return initializeOrdinaryReview(ctx, lease, nil)
}
func initializeOrdinaryReview(ctx context.Context, lease *FreshOrdinaryLease, fault func(string) error) OrdinaryReviewResult {
	if lease == nil || lease.ordinaryLeaseState == nil {
		return ordinaryReviewResult(coreUnavailable("review-lease-unavailable", false))
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.used || lease.closed || !lease.freshLocked(ctx) {
		return ordinaryReviewResult(coreUnavailable("review-lease-or-fresh-root-unverified", false))
	}
	lease.used = true
	// The ordinary branch derives fresh-only permission from the actual held
	// review descriptor, not Evidence.CrossLanguageGatesVerified; that proof
	// does not exist and is never implied by this partial creation.
	r := initializeFreshCandidate(ctx, Evidence{Root: lease.rootPath}, fault, lease)
	if !lease.stableLocked() {
		return ordinaryReviewResult(coreUnavailable("review-lease-state-changed", r.Committed))
	}
	return ordinaryReviewResult(r)
}

// Close releases the review-only descriptor. Never deletes the root, main
// file, failed placeholder, journals or unrelated data.
func (l *FreshOrdinaryLease) Close() error {
	if l == nil || l.ordinaryLeaseState == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	return l.releaseLocked()
}
