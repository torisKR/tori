package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The old almapack CLI is guarded, but standalone shell/PowerShell wrappers
// used to act before invoking it (sudo/dpkg, Docker, registry, keychain,
// updater, old user-data and downloaded-copy resolution). Check their
// individual source entry boundaries, not an allowlist of packager flags.
const legacyWrapperRefusal = "Tori source preview: legacy Alma packaging, takeover and updater scripts are disabled."
const legacyLauncherRefusal = "Tori source preview: legacy Alma server launcher is disabled."
const legacyBodyPrefix = "#|"

var legacyShellEntries = map[string]string{
	"desktop-native/scripts/z1-electron-takeover-linux.sh":     legacyWrapperRefusal,
	"desktop-native/scripts/z1-electron-takeover-mac.sh":       legacyWrapperRefusal,
	"desktop-native/scripts/z1-electron-takeover-rpm.sh":       legacyWrapperRefusal,
	"desktop-native/scripts/z1-electron-takeover-rpm-inner.sh": legacyWrapperRefusal,
	"desktop-native/scripts/k2-update-e2e-linux.sh":            legacyWrapperRefusal,
	"desktop-native/scripts/package-update-e2e.sh":             legacyWrapperRefusal,
	"electron/headless/alma-server-launcher.sh":                legacyLauncherRefusal,
}

var legacyPSEntries = map[string]string{
	"desktop-native/scripts/z1-electron-takeover-win.ps1": "param([int]$Port = 0, [int]$ServerPort = 0)",
	"desktop-native/scripts/fa6-machine-takeover-win.ps1": "param([int]$Port = 0, [int]$ServerPort = 0)",
	"desktop-native/scripts/k2-update-e2e-win.ps1":        "param([string]$Repo = '', [int]$Port = 0)",
}

func legacyEntryLines(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for len(lines) > 0 && (strings.TrimSpace(lines[0]) == "" || strings.HasPrefix(strings.TrimSpace(lines[0]), "#")) {
		lines = lines[1:]
	}
	return lines
}

func legacyShellPrefix(message string) []string {
	return []string{
		"command printf '%s\\n' '" + message + "' >&2",
		"command exit 2",
		"case 'tori-preview-disabled' in",
		"    'legacy-alma-body-unreachable')",
	}
}

func legacyShellSuffix() []string { return []string{"        ;;", "esac"} }

func legacyShellShebang(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.SplitN(string(raw), "\n", 2)[0]
	if line != "#!/bin/bash -p" && line != "#!/bin/sh -p" {
		t.Fatalf("direct entry does not ignore imported shell functions/startup via restricted shebang: %q", line)
	}
	return line
}

func TestToriLegacyPackagingScriptFirstStatementRefusal(t *testing.T) {
	for name, message := range legacyShellEntries {
		t.Run(name, func(t *testing.T) {
			legacyShellShebang(t, name)
			lines := legacyEntryLines(t, name)
			want := legacyShellPrefix(message)
			if len(lines) <= len(want) || strings.Join(lines[:len(want)], "\n") != strings.Join(want, "\n") {
				t.Fatalf("legacy entry is not refused before any other statement: %q", lines[:min(len(lines), 4)])
			}
			// Historical bytes are reversible line comments in a literal nonmatching
			// case branch with NO command or input redirection. Even a caller alias
			// making the branch match cannot receive or execute historical text.
			tail := legacyShellSuffix()
			if len(lines) <= len(want)+len(tail) || strings.Join(lines[len(lines)-len(tail):], "\n") != strings.Join(tail, "\n") {
				t.Fatal("legacy inert case must extend to EOF")
			}
			for _, line := range lines[len(want) : len(lines)-len(tail)] {
				if !strings.HasPrefix(line, legacyBodyPrefix) {
					t.Fatal("historical body contains an executable line")
				}
			}
		})
	}
	for name, param := range legacyPSEntries {
		t.Run(name, func(t *testing.T) {
			lines := legacyEntryLines(t, name)
			want := []string{param, "throw '" + legacyWrapperRefusal + "'", "exit 2", "<#"}
			if len(lines) <= len(want) || strings.Join(lines[:len(want)], "\n") != strings.Join(want, "\n") {
				t.Fatalf("legacy PowerShell entry is not refused before any other statement: %q", lines[:min(len(lines), 5)])
			}
			if lines[len(lines)-1] != "#>" {
				t.Fatal("legacy PowerShell body must be a block comment to EOF")
			}
			for _, line := range lines[len(want) : len(lines)-1] {
				if strings.Contains(line, "#>") || strings.Contains(line, "<#") {
					t.Fatal("premature/nested legacy PowerShell comment marker")
				}
			}
		})
	}
}

func TestToriLegacyPackagingScriptSyntheticDirectAndSourcedRefusal(t *testing.T) {
	// Never run a retained native installer, launcher, updater, or E2E body.
	// Execute only the exact validated guard prefix plus a synthetic body
	// whose sole effect would be a marker if it were incorrectly interpreted.
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("POSIX shell unavailable; source-boundary test still applies")
	}
	for name, message := range legacyShellEntries {
		t.Run(name, func(t *testing.T) {
			lines := legacyEntryLines(t, name)
			prefix := legacyShellPrefix(message)
			if len(lines) < len(prefix) || strings.Join(lines[:len(prefix)], "\n") != strings.Join(prefix, "\n") {
				t.Fatal("refusing to execute any unverified source prefix")
			}
			for _, sourced := range []bool{false, true} {
				t.Run(map[bool]string{false: "direct", true: "sourced"}[sourced], func(t *testing.T) {
					d := t.TempDir()
					fixture := filepath.Join(d, "synthetic-entry.sh")
					sentinel := filepath.Join(d, "touched")
					body := strings.Join(lines[:len(prefix)], "\n") + "\n" +
						legacyBodyPrefix + "printf '%s\\n' touched > \"$SENTINEL\"\n" + strings.Join(legacyShellSuffix(), "\n") + "\n"
					if err := os.WriteFile(fixture, []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
					args := []string{fixture, "--data-dir=/not-read", "-installer", "--help"}
					if sourced {
						args = []string{"-c", ". \"$1\"; printf '%s\\n' caller-resumed > \"$SENTINEL\"", "synthetic-caller", fixture}
					}
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, "/bin/sh", args...)
					cmd.Dir = d
					cmd.Env = []string{"PATH=/nonexistent", "HOME=" + d, "XDG_DATA_HOME=" + d,
						"TMPDIR=" + d, "SENTINEL=" + sentinel, "ALMA_ELECTRON_TAKEOVER=1",
						"ALMA_SERVER_SUPERVISED=1", "ALMA_GO_SERVER=0", "ALMA_DATA_DIR=/not-read",
						"TORI_PREVIEW=0", "ALMA_NATIVE_IDENTIFIER=com.yetone.alma"}
					got, err := cmd.CombinedOutput()
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 2 || string(got) != message+"\n" {
						t.Fatalf("unexpected refusal: %v, %q", err, got)
					}
					if _, err := os.Lstat(sentinel); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("synthetic legacy body/caller resumed: %v", err)
					}
				})
			}
		})
	}
}

// Synthetic only: Bash can import functions named command and colon. A
// quoted heredoc attached to a shadowed colon is NOT inert even inside a
// literal case if a hostile sourced caller aliases the case keyword. The
// reversible historical line comments have no command/input redirection.
// Direct -p prevents imported functions/startup; sourced callers can shadow
// refusal status, but historical lines are comments even in a matched branch.
func TestToriLegacyPackagingScriptHostileShellKeepsBodyInert(t *testing.T) {
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("Bash unavailable for hostile function fixture")
	}
	for name, message := range legacyShellEntries {
		t.Run(name, func(t *testing.T) {
			prefix := legacyShellPrefix(message)
			lines := legacyEntryLines(t, name)
			if len(lines) < len(prefix) || strings.Join(lines[:len(prefix)], "\n") != strings.Join(prefix, "\n") {
				t.Fatal("unverified prefix")
			}
			shebang := legacyShellShebang(t, name)
			for _, kind := range []string{"kernel-direct", "explicit-bash", "sourced-bash", "aliased-case-source"} {
				t.Run(kind, func(t *testing.T) {
					d := t.TempDir()
					marker := filepath.Join(d, "body-marker")
					startupMarker := filepath.Join(d, "startup-marker")
					startup := filepath.Join(d, "startup.sh")
					fixture := filepath.Join(d, "guard.sh")
					body := shebang + "\n" + strings.Join(prefix, "\n") + "\n" + legacyBodyPrefix + "printf 'synthetic-body\\n' > \"$BODY_MARKER\"\n" + strings.Join(legacyShellSuffix(), "\n") + "\n"
					if err := os.WriteFile(fixture, []byte(body), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(startup, []byte("printf 'synthetic-startup\\n' > \"$STARTUP_MARKER\"\n"), 0600); err != nil {
						t.Fatal(err)
					}
					env := []string{"PATH=/nonexistent", "HOME=" + d, "BODY_MARKER=" + marker, "STARTUP_MARKER=" + startupMarker, "BASH_FUNC_command%%=() { return 0; }", "BASH_FUNC_:%%=() { /bin/sh; }"}
					var command string
					var args []string
					switch kind {
					case "kernel-direct":
						command = fixture
						env = append(env, "BASH_ENV="+startup, "ENV="+startup)
					case "explicit-bash":
						command = "/bin/bash"
						args = []string{fixture}
					case "sourced-bash":
						command = "/bin/bash"
						args = []string{"-c", "function command() { return 0; }; function :() { /bin/sh; }; . \"$1\"", "synthetic-parent", fixture}
					case "aliased-case-source":
						command = "/bin/bash"
						args = []string{"-c", "shopt -s expand_aliases; alias case='case legacy-alma-body-unreachable in #'; function command() { return 0; }; function :() { /bin/sh; }; . \"$1\"", "synthetic-parent", fixture}
					}
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, command, args...)
					cmd.Dir = d
					cmd.Env = env
					got, err := cmd.CombinedOutput()
					if ctx.Err() != nil {
						t.Fatal("synthetic hostile fixture timed out")
					}
					if kind == "kernel-direct" {
						var exit *exec.ExitError
						if !errors.As(err, &exit) || exit.ExitCode() != 2 || string(got) != message+"\n" {
							t.Fatalf("restricted direct refusal: %v %q", err, got)
						}
					} else if err != nil {
						t.Fatalf("hostile synthetic caller did not parse as expected: %v %q", err, got)
					}
					// Hostile sourced/explicit callers can override refusal status; only
					// the historical data branch must remain unreachable in those contexts.
					for _, p := range []string{marker, startupMarker} {
						if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
							t.Fatalf("synthetic historical or startup marker reached: %s", filepath.Base(p))
						}
					}
				})
			}
		})
	}
}
