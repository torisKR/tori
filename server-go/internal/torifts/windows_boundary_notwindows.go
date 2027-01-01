//go:build !windows

package torifts

import "context"

// Native Windows checks cannot be substituted by POSIX uid/mode or a fixture.
func InspectFreshOrdinaryWindowsBoundary(context.Context, Evidence) WindowsFreshBoundary {
	return windowsBoundaryUnavailable()
}

// The Windows exclusive-handle review probe is unavailable on other targets.
func InspectFreshOrdinaryWindowsExclusiveBoundary(context.Context, Evidence) WindowsFreshBoundary {
	return windowsBoundaryUnavailable()
}
