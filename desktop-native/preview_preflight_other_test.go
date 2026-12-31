//go:build !linux && !js

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestToriPreviewPreflightUnsupportedPlatformNeverPasses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh")
	home := filepath.Join(t.TempDir(), "fake-home")
	handled, code, out, errOut := dispatchPreviewTest([]string{"--tori-preview-preflight", dir}, nil, home)
	if !handled || code != 2 || out != "" || !strings.Contains(errOut, "Linux only") {
		t.Fatalf("unsupported platform was not denied: %v %d %q %q", handled, code, out, errOut)
	}
}
