//go:build !linux && !darwin

package torifts

import (
	"context"
	"os"
)

// The native Windows/other owner/lease/Node handoff is not implemented;
// never fall back to caller flags, an unlocked directory or legacy startup.
func AcquireFreshOrdinaryReviewLease(context.Context, Evidence) (*FreshOrdinaryLease, error) {
	return nil, ErrFreshOrdinaryLeaseUnavailable
}
func (*FreshOrdinaryLease) stableLocked() bool                        { return false }
func (*FreshOrdinaryLease) freshLocked(context.Context) bool          { return false }
func (*FreshOrdinaryLease) privateCreated(*os.Root, os.FileInfo) bool { return false }
func (*FreshOrdinaryLease) commitPrivateLocked(*os.Root) bool         { return false }
func (*FreshOrdinaryLease) committedPrivateLocked(*os.Root) bool      { return false }
func (*FreshOrdinaryLease) releaseLocked() error                      { return nil }
