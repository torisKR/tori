//go:build e2e

package app

import "time"

// Tori preserves the settings page but never visits or submits to the
// upstream support service from the native E2E scenario.
func init() {
	aboutVersion = func() string { return "0.4.230" }
	aboutUpdatesEnabled = func() bool { return false }
	g6Extras["about"] = func(x *g6Ctx) {
		x.settle(300 * time.Millisecond)
		for _, removed := range []string{"Start a chat", "Send feedback", "Join Discord"} {
			if _, exists := x.tt.Find(removed); exists {
				x.t.Errorf("upstream service control still present: %s", removed)
			}
		}
		x.shot("about-local-only")
	}
}
