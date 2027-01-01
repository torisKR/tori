package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The retained upstream service launcher previously adopted the newest
// downloaded Alma server, including legacy versions directories. That is
// not a Tori source-preview operation. Verify its entry refusal without
// running the historical launcher body or a real updater/child process.
func TestToriLegacyLauncherRefusesBeforeDownloadedCopy(t *testing.T) {
	raw, err := os.ReadFile("../../../electron/headless/alma-server-launcher.sh")
	if err != nil {
		t.Fatal(err)
	}
	const message = "Tori source preview: legacy Alma server launcher is disabled."
	const bodyPrefix = "#|"
	const prefix = "command printf '%s\\n' '" + message + "' >&2\ncommand exit 2\ncase 'tori-preview-disabled' in\n    'legacy-alma-body-unreachable')\n"
	const suffix = "        ;;\nesac\n"
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	for len(lines) > 0 && (strings.TrimSpace(lines[0]) == "" || strings.HasPrefix(strings.TrimSpace(lines[0]), "#")) {
		lines = lines[1:]
	}
	if len(lines) < 7 || !strings.HasPrefix(string(raw), "#!/bin/sh -p\n") || !strings.HasPrefix(strings.Join(lines, "\n")+"\n", prefix) || !strings.HasSuffix(strings.Join(lines, "\n")+"\n", suffix) {
		t.Fatal("legacy launcher does not unconditionally refuse before path resolution")
	}
	for _, line := range lines[4 : len(lines)-2] {
		if !strings.HasPrefix(line, bodyPrefix) {
			t.Fatal("legacy launcher contains executable historical text")
		}
	}

	for _, supervised := range []string{"", "1"} {
		t.Run("supervised="+supervised, func(t *testing.T) {
			tmp := t.TempDir()
			legacy := filepath.Join(tmp, "legacy-data")
			version := filepath.Join(legacy, "server", "versions", "0.4.1200", "VERSION")
			if err := os.MkdirAll(filepath.Dir(version), 0o700); err != nil {
				t.Fatal(err)
			}
			want := []byte("synthetic downloaded version\n")
			if err := os.WriteFile(version, want, 0o600); err != nil {
				t.Fatal(err)
			}
			ran := filepath.Join(tmp, "legacy-child-ran")
			fixture := filepath.Join(tmp, "guard.sh")
			// Only the verified source prefix and a synthetic marker body.
			body := prefix + bodyPrefix + "printf 'legacy child ran\\n' > \"$SENTINEL\"\n" + suffix
			if err := os.WriteFile(fixture, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "/bin/sh", fixture, "serve", "--data-dir", legacy)
			cmd.Dir = tmp
			cmd.Env = []string{"PATH=/nonexistent", "HOME=" + tmp, "XDG_DATA_HOME=" + tmp,
				"ALMA_DATA_DIR=" + legacy, "ALMA_SERVER_SUPERVISED=" + supervised,
				"ALMA_GO_SERVER=0", "ALMA_SERVER_HOME=" + legacy, "SENTINEL=" + ran}
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 || string(out) != message+"\n" {
				t.Fatalf("unexpected launcher refusal: %v, %q", err, out)
			}
			if _, err := os.Lstat(ran); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("synthetic child was reached: %v", err)
			}
			got, err := os.ReadFile(version)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("synthetic downloaded version changed: %v, %q", err, got)
			}
		})
	}
}
