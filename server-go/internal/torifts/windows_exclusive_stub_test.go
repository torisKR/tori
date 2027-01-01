//go:build !windows

package torifts

import (
	"context"
	"testing"
)

func TestWindowsExclusiveBoundaryCannotAuthorizeOnOtherOS(t *testing.T) {
	e := Evidence{Root: "C:\\Owner\\Tori", RootValidated: true, FreshCreationAuthorized: true, ExclusiveAccess: true, CrossLanguageGatesVerified: true}
	r := InspectFreshOrdinaryWindowsExclusiveBoundary(context.Background(), e)
	if r.OwnerAndProtectedACLObserved || r.DescriptorChainObserved || r.FreshEmptyObserved || r.ExclusiveRootReopenDeniedObserved || r.ExclusiveLeaseHeld || r.BootstrapAuthorized {
		t.Fatalf("caller flags became Windows evidence %+v", r)
	}
}
