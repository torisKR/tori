package app

import "testing"

func TestPausedChoiceGuard(t *testing.T) {
	const scope = "local\x00claude\x00a1"
	for _, x := range []struct {
		name, id, scope, manual                 string
		same, known, stale, found, paused, want bool
	}{
		{"remembered paused", "a1", scope, "", false, true, false, true, true, false},
		{"explicit paused", "a1", scope, scope, true, true, false, true, true, true},
		{"store replaced", "a1", scope, scope, false, true, false, true, true, false},
		{"provider changed", "a1", "local\x00codex\x00a1", scope, true, true, false, true, true, false},
		{"host changed", "a1", "0123456789abcdef\x00claude\x00a1", scope, true, true, false, true, true, false},
		{"disconnected", "a1", scope, scope, true, false, true, true, true, false},
		{"removed", "a1", scope, scope, true, true, false, false, true, false},
		{"unknown scope", "a1", "", scope, true, true, false, true, true, false},
		{"legacy no metadata", "a1", scope, "", false, false, false, true, false, true},
		{"normal unpaused", "a1", scope, "", false, true, false, true, false, true},
	} {
		t.Run(x.name, func(t *testing.T) {
			if got := hdsAccountChoiceAllowed(x.id, x.scope, x.manual, x.same, x.known, x.stale, x.found, x.paused); got != x.want {
				t.Fatalf("got %v want %v", got, x.want)
			}
		})
	}
}

func TestToriAccountStartNoSilentFallback(t *testing.T) {
	for _, x := range []struct {
		name, id, resolved, manual string
		known, stale, want         bool
	}{
		{"legacy unchanged", "a1", "", "", false, false, true},
		{"selected removed", "a1", "", "", true, false, false},
		{"selected valid", "a1", "a1", "", true, false, true},
		{"explicit default", "", "", "", true, false, true},
		{"stale selected", "a1", "", "", false, true, false},
		{"manual selected", "a1", "a1", "manual", true, false, true},
		{"manual changed", "", "", "manual", true, false, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			if got := hdsAccountStartAllowed(x.id, x.resolved, x.manual, x.known, x.stale); got != x.want {
				t.Fatalf("got %v want %v", got, x.want)
			}
		})
	}
}
