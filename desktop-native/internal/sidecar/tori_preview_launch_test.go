package sidecar

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	toriHelperRefusal   = "Tori source preview: ELECTRON_RUN_AS_NODE helper is disabled"
	toriOverrideRefusal = "Tori source preview: TORI_SERVER_CMD override is disabled"
)

// The fixture has no runtime or executable, including on the old source.
// Capturing actual diagnostics distinguishes the early refusal from a
// later missing-Node error without launching any test or legacy process.
func toriPreviewHelper(t *testing.T, marker, legacy string) (int, bool, string) {
	t.Helper()
	t.Setenv("TORI_SOURCE_PREVIEW", marker)
	t.Setenv("TORI_SERVER_CMD", "")
	t.Setenv("ELECTRON_RUN_AS_NODE", legacy)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	old := os.Stderr
	defer func() {
		os.Stderr = old
		w.Close()
	}()
	os.Stderr = w
	code, handled := Z1RunAsNode(filepath.Join(t.TempDir(), "missing-app"), []string{"--synthetic-private-argument"})
	w.Close()
	os.Stderr = old
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return code, handled, strings.TrimSpace(string(out))
}

func TestToriPreviewLegacyHelperRejected(t *testing.T) {
	for _, legacy := range []string{"1", "0", " "} {
		t.Run(legacy, func(t *testing.T) {
			code, handled, diagnostic := toriPreviewHelper(t, "1", legacy)
			if code != 1 || !handled || diagnostic != toriHelperRefusal {
				t.Fatalf("helper result %d/%t/%q; expected early preview refusal", code, handled, diagnostic)
			}
			if got := os.Getenv("ELECTRON_RUN_AS_NODE"); got != legacy {
				t.Fatalf("preview refusal changed the inherited flag: %q", got)
			}
		})
	}
}

func TestToriLegacyHelperOffAndNonPreviewPreserved(t *testing.T) {
	if code, handled, diagnostic := toriPreviewHelper(t, "1", ""); code != 0 || handled || diagnostic != "" {
		t.Fatalf("no helper request: %d/%t/%q", code, handled, diagnostic)
	}
	for _, marker := range []string{"", "0"} {
		t.Run("non-preview-"+marker, func(t *testing.T) {
			code, handled, diagnostic := toriPreviewHelper(t, marker, "1")
			if code != 1 || !handled || !strings.Contains(diagnostic, "no bundled Node") {
				t.Fatalf("expected old missing-runtime path without execution: %d/%t/%q", code, handled, diagnostic)
			}
			if got := os.Getenv("ELECTRON_RUN_AS_NODE"); got != "" {
				t.Fatalf("legacy non-preview flag not cleared: %q", got)
			}
		})
	}
}

func TestToriPreviewOverrideRejectedByResolvers(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	t.Setenv("ELECTRON_RUN_AS_NODE", "")
	// This is inert text; no file or executable is created.
	t.Setenv("TORI_SERVER_CMD", "  synthetic-command  synthetic-private-arg.js  ")
	l, err := Resolve()
	if l != nil || err == nil || err.Error() != toriOverrideRefusal {
		t.Fatalf("Resolve returned %+v, %v; expected fixed preview refusal", l, err)
	}
	n, err := Gd1ResolveNode()
	if n != nil || err == nil || err.Error() != toriOverrideRefusal {
		t.Fatalf("Gd1ResolveNode returned %+v, %v; expected the same refusal", n, err)
	}
}

func TestToriNonPreviewOverrideResolutionPreserved(t *testing.T) {
	for _, marker := range []string{"", "0"} {
		t.Run("marker-"+marker, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", marker)
			t.Setenv("ELECTRON_RUN_AS_NODE", "")
			t.Setenv("TORI_SERVER_CMD", "  synthetic-command\t --flag  synthetic.js  ")
			l, err := Resolve()
			if err != nil || l == nil || l.Name != "synthetic-command" || l.Source != "TORI_SERVER_CMD" ||
				!reflect.DeepEqual(l.Args, []string{"--flag", "synthetic.js"}) {
				t.Fatalf("non-preview launch resolution changed: %+v, %v", l, err)
			}
		})
	}
}

func TestToriPreviewStartRejectsBeforeResolution(t *testing.T) {
	// StartWith constructs a preview backend even for a direct caller with
	// no marker. In the old code the safe stub is reached; it can NEVER
	// launch a process. Invalid port and disabled PATH fix avoid all shell
	// calls and an actual connection for the baseline test too.
	for _, marker := range []string{"1", "", "0"} {
		for _, input := range []struct{ name, helper, override, want string }{
			{"override", "", "synthetic-command --flag", toriOverrideRefusal},
			{"helper", "1", "", toriHelperRefusal},
			{"both", " ", "synthetic-command --flag", toriHelperRefusal},
		} {
			t.Run("marker-"+marker+"/"+input.name, func(t *testing.T) {
				t.Setenv("TORI_SOURCE_PREVIEW", marker)
				t.Setenv("ELECTRON_RUN_AS_NODE", input.helper)
				t.Setenv("TORI_SERVER_CMD", input.override)
				t.Setenv("ALMA_FA6_NO_FIXPATH", "1")
				called, envLater := false, false
				saved := resolveLaunch
				t.Cleanup(func() { resolveLaunch = saved })
				resolveLaunch = func() (*Launch, error) {
					called = true
					return nil, errors.New("synthetic resolver called; no process launched")
				}
				server, err := StartWith(context.Background(), Options{Port: -1, EnvLater: func() []string {
					envLater = true
					return nil
				}})
				if called || envLater || server != nil || err == nil || err.Error() != input.want {
					t.Fatalf("StartWith reached resolver=%t envLater=%t server=%v err=%v", called, envLater, server, err)
				}
			})
		}
	}
}

func TestToriPreviewLaunchEnvExactMarkerAndEmpty(t *testing.T) {
	for _, test := range []struct{ name, marker, helper, override, want string }{
		{"empty", "1", "", "", ""},
		{"whitespace override is empty", "1", "", "  \t ", ""},
		{"helper whitespace is a request", "1", " ", "", toriHelperRefusal},
		{"both flags", "1", "1", "synthetic-command", toriHelperRefusal},
		{"override", "1", "", "synthetic-command", toriOverrideRefusal},
		{"nonpreview missing marker", "", "1", "synthetic-command", ""},
		{"nonpreview zero", "0", "1", "synthetic-command", ""},
		{"nonpreview nonexact marker", "1 ", "1", "synthetic-command", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", test.marker)
			t.Setenv("ELECTRON_RUN_AS_NODE", test.helper)
			t.Setenv("TORI_SERVER_CMD", test.override)
			err := PreviewLaunchEnvError()
			if test.want == "" {
				if err != nil {
					t.Fatalf("unexpected refusal: %v", err)
				}
			} else if err == nil || err.Error() != test.want {
				t.Fatalf("expected fixed refusal %q, got %v", test.want, err)
			}
		})
	}
}
