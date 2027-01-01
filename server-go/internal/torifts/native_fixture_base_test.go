//go:build (darwin && arm64) || (windows && amd64)

package torifts

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The native fixture is explicitly opted into AND pinned to the runner's
// temporary directory. It never discovers a user/app root. An unset opt-in
// means not tested, not a positive native readiness receipt.
func nativeReviewFixtureBase(t *testing.T) string {
	t.Helper()
	explicit := os.Getenv("TORI_NATIVE_FIXTURE_ROOT")
	if explicit == "" {
		t.Skip("TORI_NATIVE_OBSERVATION status=not-requested; explicit ephemeral runner fixture required")
	}
	runner := os.Getenv("RUNNER_TEMP")
	if runtime.Version() != "go1.26.0" || runner == "" || !filepath.IsAbs(explicit) || !filepath.IsAbs(runner) ||
		filepath.Clean(explicit) != explicit || filepath.Clean(runner) != runner {
		t.Fatal("TORI_NATIVE_OBSERVATION status=unsupported reason=unverified-compiler-or-runner-temp app_ready=false")
	}
	base, e := filepath.EvalSymlinks(explicit)
	runnerBase, re := filepath.EvalSymlinks(runner)
	if e != nil || re != nil || base != runnerBase || !filepath.IsAbs(base) || filepath.Clean(base) != base || filepath.Dir(base) == base {
		t.Fatal("TORI_NATIVE_OBSERVATION status=unsupported reason=fixture-not-exact-runner-temp app_ready=false")
	}
	if home, e := os.UserHomeDir(); e == nil && strings.EqualFold(filepath.Clean(home), base) {
		t.Fatal("TORI_NATIVE_OBSERVATION status=unsupported reason=fixture-is-home-root app_ready=false")
	}
	// Only an explicit runner temp is examined, never app data names.
	for p := base; filepath.Dir(p) != p; p = filepath.Dir(p) {
		switch strings.ToLower(filepath.Base(p)) {
		case "tori", "alma", ".tori", ".alma":
			t.Fatal("TORI_NATIVE_OBSERVATION status=unsupported reason=fixture-is-product-path app_ready=false")
		}
	}
	st, e := os.Lstat(base)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		t.Fatal("TORI_NATIVE_OBSERVATION status=unsupported reason=runner-temp-not-directory app_ready=false")
	}
	return base
}

const nativeReviewFixturePrefix = "tori-native-observation-"

func nativeReviewFixtureEmpty(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=synthetic-fixture-not-empty app_ready=false")
	}
}

// Remove only the exact empty test-created directory. Never delete a tree,
// unknown contents, user DB, or pre-existing path.
func nativeReviewFixtureCleanup(t *testing.T, path string) {
	t.Helper()
	t.Cleanup(func() {
		if os.Remove(path) != nil {
			t.Error("TORI_NATIVE_OBSERVATION status=failed reason=fixture-cleanup-refused")
		}
	})
}
