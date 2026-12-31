package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/daemon"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
)

// Canaries stand in for every controller callback. No status, resolver,
// credential, service manager, filesystem or real process is touched.
func previewDaemonCanaries(calls *atomic.Int32, refusal error) daemonController {
	called := func() { calls.Add(1) }
	return daemonController{
		supported:      func() bool { called(); return true },
		managerName:    func() string { called(); return "mock" },
		status:         func() daemon.Info { called(); return daemon.Info{} },
		checkAvailable: func() error { called(); return refusal },
		buildSpec:      func(int, string, string) (daemon.Spec, error) { called(); return daemon.Spec{}, refusal },
		writeConfig:    func(daemon.Spec) (string, error) { called(); return "", refusal },
		install:        func(daemon.Spec) error { called(); return refusal },
		uninstall:      func() error { called(); return refusal },
		waitPortFree:   func(int, time.Duration) bool { called(); return false },
		waitDaemonHealthy: func(context.Context, string, string) (sidecar.HealthInfo, bool) {
			called()
			return sidecar.HealthInfo{}, false
		},
		startOwned: func(context.Context, int, func(*sidecar.Server)) (*sidecar.Server, error) {
			called()
			return nil, refusal
		},
		ensureSafeStorageKey: func() []string { called(); return nil },
		appVersion:           func() string { called(); return "mock" },
		keychainService:      func() string { called(); return "mock" },
	}
}

func TestToriPreviewDaemonEntryPoints(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	t.Run("row-and-search", func(t *testing.T) {
		var calls atomic.Int32
		stubDaemonOps(t, previewDaemonCanaries(&calls, errors.New("test refusal")))
		a := &App{}
		if a.daemonRowShown() {
			t.Error("preview exposed background daemon setting")
		} else {
			// The hidden row returns without touching UI or managerName.
			a.settingsDaemonRow(nil, nil)
		}
		if n := calls.Load(); n != 0 {
			t.Fatalf("preview called %d daemon callbacks", n)
		}
	})

	for _, tc := range []struct {
		name string
		call func(*App)
	}{
		{"refresh", func(a *App) { a.daemonRefresh(true) }},
		{"toggle-on", func(a *App) { a.daemonSetEnabled(true) }},
		{"toggle-off", func(a *App) { a.daemonSetEnabled(false) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			stubDaemonOps(t, previewDaemonCanaries(&calls, errors.New("test refusal")))
			posted := make(chan struct{}, 1)
			// Never execute the App's UI callback on a regression: observe
			// the post only. This avoids unrelated app/power-state code.
			a := &App{post: func(func()) { posted <- struct{}{} }}
			t.Cleanup(func() { daemonAppStates.Delete(a) })
			tc.call(a)
			if _, ok := daemonAppStates.Load(a); ok {
				// If the entrypoint regressed, wait for its synthetic worker
				// before restoring daemonOps or the marker.
				select {
				case <-posted:
				case <-time.After(2 * time.Second):
					t.Fatal("preview unexpectedly allocated daemon state; fake worker did not finish")
				}
				t.Error("preview unexpectedly allocated daemon state")
			}
			if n := calls.Load(); n != 0 {
				t.Fatalf("preview called %d daemon callbacks", n)
			}
		})
	}

	for _, enable := range []bool{true, false} {
		name := "direct-disable"
		if enable {
			name = "direct-enable"
		}
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			ops := previewDaemonCanaries(&calls, errors.New("test refusal"))
			a := &App{}
			initial := &sidecar.Server{BaseURL: "http://127.0.0.1:1", Port: 1, Owned: true}
			var holder atomic.Pointer[sidecar.Server]
			holder.Store(initial)
			var err error
			if enable {
				err = a.daemonEnableHandoff(ops, &holder, 1, initial.BaseURL)
			} else {
				err = a.daemonDisableHandoff(ops, &holder, 1, initial.BaseURL)
			}
			if err == nil || err.Error() != "background daemon unavailable in Tori source preview" {
				t.Errorf("preview returned %v, want explicit preview refusal", err)
			}
			if n := calls.Load(); n != 0 {
				t.Errorf("preview called %d daemon callbacks", n)
			}
			if holder.Load() != initial {
				t.Error("preview modified the sidecar holder")
			}
		})
	}
}

func TestToriPreviewDaemonMarkerExact(t *testing.T) {
	for _, marker := range []string{"", "0", "true", " 1", "1 "} {
		t.Run("marker="+marker, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", marker)
			var calls atomic.Int32
			refusal := errors.New("test refusal")
			ops := previewDaemonCanaries(&calls, refusal)
			stubDaemonOps(t, ops)
			a := &App{}
			if !webBuild && !a.daemonRowShown() {
				t.Fatal("nonpreview row unexpectedly hidden")
			}
			// Scripts stop at fake build/uninstall failure, so this verifies
			// ordinary entrypoints still reach callbacks, not real OS actions.
			if err := a.daemonEnableHandoff(ops, nil, 1, ""); !errors.Is(err, refusal) {
				t.Errorf("ordinary enable returned %v, want synthetic build refusal", err)
			}
			if err := a.daemonDisableHandoff(ops, nil, 1, ""); !errors.Is(err, refusal) {
				t.Errorf("ordinary disable returned %v, want synthetic uninstall refusal", err)
			}
			if n := calls.Load(); n < 5 {
				t.Errorf("nonpreview callbacks=%d, want at least 5", n)
			}
		})
	}
}
