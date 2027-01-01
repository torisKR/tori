package sidecar

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
)

// Build the actual child command but never start it. Every input is an
// inert synthetic value; diagnostics contain variable names, never the
// process's environment.
func TestToriPreviewCredentialEnvRejectsAllInputs(t *testing.T) {
	for _, source := range []string{"inherited", "launch", "options", "combined"} {
		t.Run(source, func(t *testing.T) {
			for _, marker := range []string{"", "0", "1"} {
				t.Run("marker-"+marker, func(t *testing.T) {
					_, root := toriRootFixture(t)
					t.Setenv("TORI_SOURCE_PREVIEW", marker)
					const fixture = "synthetic-only"
					forbidden := []string{
						"ALMA_SAFE_STORAGE_KEY",
						"ALMA_SAFE_STORAGE_ELECTRON_KEY",
						"ALMA_SAFE_STORAGE_ELECTRON_CBC_KEY",
						"ALMA_KEYCHAIN_SERVICE",
						"ALMA_NATIVE_IDENTIFIER",
						"ALMA_DAEMON",
						"__CFBundleIdentifier",
						"TORI_INSTANCE_ID",
					}
					pinned := map[string]string{
						"TORI_SOURCE_PREVIEW":     "1",
						"ALMA_DAEMON_NO_KEYCHAIN": "1",
						"ALMA_AUTO_UPDATE":        "0",
						"ALMA_TOOL_APPROVAL":      "ask",
					}
					var fixtureEnv []string
					for _, key := range forbidden {
						fixtureEnv = append(fixtureEnv, key+"="+fixture, strings.ToLower(key)+"="+fixture, key+"=")
					}
					for key := range pinned {
						fixtureEnv = append(fixtureEnv, key+"="+fixture, strings.ToLower(key)+"="+fixture, key+"=")
					}
					if source == "inherited" || source == "combined" {
						// os.Environ cannot retain duplicate exact keys; the
						// raw launch and options fixtures below also exercise
						// duplicate and conflicting case aliases.
						for i := 0; i < len(fixtureEnv); i += 3 {
							key, value, _ := strings.Cut(fixtureEnv[i+1], "=")
							t.Setenv(key, value)
							key, value, _ = strings.Cut(fixtureEnv[i], "=")
							t.Setenv(key, value)
						}
					}
					t.Setenv("TORI_PREVIEW_TEST_USER_ENV", fixture)
					t.Setenv("TORI_BOT_PROFILE", "balanced")
					l := &Launch{Env: []string{
						"ALMA_NODE_BIN=synthetic-node",
						"ALMA_NODE_SERVER=synthetic-server.mjs",
						"ALMA_RESOURCES_PATH=synthetic-resources",
					}}
					opts := Options{DataDir: root, Env: []string{"TORI_PREVIEW_TEST_OPTION=1"}}
					if source == "launch" || source == "combined" {
						l.Env = append(l.Env, fixtureEnv...)
					}
					if source == "options" || source == "combined" {
						opts.Env = append(opts.Env, fixtureEnv...)
					}
					cmd := command(l, 23001, opts)
					got := make(map[string][]string)
					for _, entry := range cmd.Env {
						key, value, ok := strings.Cut(entry, "=")
						if ok {
							key = strings.ToUpper(key)
							got[key] = append(got[key], value)
						}
					}
					for _, key := range forbidden {
						if len(got[strings.ToUpper(key)]) != 0 {
							t.Errorf("%s reached preview child environment", key)
						}
					}
					for key, value := range pinned {
						if !reflect.DeepEqual(got[key], []string{value}) {
							t.Errorf("%s was not set exactly once to the pinned value", key)
						}
					}
					for key, value := range map[string]string{
						"ALMA_NODE_BIN":              "synthetic-node",
						"ALMA_NODE_SERVER":           "synthetic-server.mjs",
						"ALMA_RESOURCES_PATH":        "synthetic-resources",
						"ALMA_PORT":                  "23001",
						"ALMA_DATA_DIR":              opts.DataDir,
						"TORI_PREVIEW_TEST_USER_ENV": fixture,
						"TORI_PREVIEW_TEST_OPTION":   "1",
						"TORI_BOT_PROFILE":           "balanced",
					} {
						if !reflect.DeepEqual(got[key], []string{value}) {
							t.Errorf("%s was not preserved in preview child environment", key)
						}
					}
				})
			}
		})
	}
}

func TestToriPreviewCredentialEnvNeverCallsLateLookup(t *testing.T) {
	for _, marker := range []string{"", "0", "1"} {
		t.Run("marker-"+marker, func(t *testing.T) {
			_, root := toriRootFixture(t)
			t.Setenv("TORI_SOURCE_PREVIEW", marker)
			t.Setenv("TORI_SERVER_CMD", "")
			t.Setenv("ELECTRON_RUN_AS_NODE", "")
			called, lookedUp := false, false
			saved := resolveLaunch
			t.Cleanup(func() { resolveLaunch = saved })
			resolveLaunch = func() (*Launch, error) {
				called = true
				// An empty executable name is rejected by os/exec
				// before it can start any process, even on Windows.
				return &Launch{Source: "synthetic empty executable"}, nil
			}
			server, err := StartWith(context.Background(), Options{
				Port: -1, DataDir: root, Output: io.Discard,
				EnvLater: func() []string {
					lookedUp = true
					return []string{"ALMA_SAFE_STORAGE_KEY=synthetic-only"}
				},
			})
			if !called || server != nil || err == nil || !strings.Contains(err.Error(), "start alma-server") {
				t.Fatal("expected the inert launch fixture to reach the command builder and fail before executing a process")
			}
			if lookedUp {
				t.Fatal("source preview invoked the legacy late credential lookup")
			}
		})
	}
}

// The internally generated instance marker is kept for the supervisor's
// health check; rejecting external markers must not accidentally erase it.
func TestToriPreviewCredentialEnvOwnedMarker(t *testing.T) {
	_, root := toriRootFixture(t)
	t.Setenv("TORI_INSTANCE_ID", "synthetic-inherited")
	launchEnv := []string{"TORI_INSTANCE_ID=synthetic-launch", "tori_instance_id=synthetic-alias"}
	optionEnv := []string{"TORI_INSTANCE_ID=synthetic-option", "tori_instance_id=synthetic-lower"}
	cmd := command(&Launch{Env: launchEnv}, 23001, Options{
		DataDir: root, Env: optionEnv, previewInstance: "synthetic-owned",
	})
	var markers []string
	for _, kv := range cmd.Env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && strings.EqualFold(k, "TORI_INSTANCE_ID") {
			markers = append(markers, v)
		}
	}
	if !reflect.DeepEqual(markers, []string{"synthetic-owned"}) {
		t.Fatal("the preview instance marker was missing, duplicated, or overridden")
	}
	if !reflect.DeepEqual(launchEnv, []string{"TORI_INSTANCE_ID=synthetic-launch", "tori_instance_id=synthetic-alias"}) ||
		!reflect.DeepEqual(optionEnv, []string{"TORI_INSTANCE_ID=synthetic-option", "tori_instance_id=synthetic-lower"}) {
		t.Fatal("building the child command mutated the caller's environment slices")
	}
}
