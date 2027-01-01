//go:build darwin && arm64

package torifts

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Independently characterize why the *actual* native metadata contract is
// unavailable before asserting lease success. No ACL repair, no inherited
// fallback, no database initialization. The factory must still agree.
func darwinNativeFixtureSupport(t *testing.T, root string) string {
	t.Helper()
	info, ok := safeRoot(root)
	if !ok || !darwinOwnerDir(info, true) {
		return "root-not-owner-private-canonical"
	}
	parent := filepath.Dir(root)
	pinfo, e := os.Lstat(parent)
	if e != nil || !darwinOwnerDir(pinfo, false) {
		return "parent-not-owner-controlled"
	}
	guard, e := openDarwinSecurity()
	if e != nil {
		return "native-security-api-unavailable"
	}
	defer func() { _ = closeDarwinFixtureSecurity(guard) }()
	p, e := openDarwinDirectory(parent, nil)
	if e != nil {
		return "parent-descriptor-unavailable"
	}
	defer p.Close()
	r, e := openDarwinDirectory(filepath.Base(root), p)
	if e != nil {
		return "relative-root-descriptor-unavailable"
	}
	defer r.Close()
	ps, pe := p.Stat()
	rs, re := r.Stat()
	if pe != nil || re != nil || !os.SameFile(info, rs) || !os.SameFile(pinfo, ps) ||
		!darwinOwnerDir(rs, true) || !darwinOwnerDir(ps, false) || !darwinSameDevice(ps, rs) {
		return "descriptor-owner-or-identity-mismatch"
	}
	if !localDarwinAPFS(p) || !localDarwinAPFS(r) {
		return "same-local-apfs-unavailable"
	}
	if !guard.descriptorNoACL(p) {
		darwinLogFixtureACLDiagnostic(t, guard, p, "parent")
		darwinLogFixtureACLDiagnostic(t, guard, r, "root")
		return "parent-explicit-no-acl-evidence-unavailable"
	}
	if !guard.descriptorNoACL(r) {
		darwinLogFixtureACLDiagnostic(t, guard, r, "root")
		return "root-explicit-no-acl-evidence-unavailable"
	}
	return ""
}

// Reuse the native guard's own close routine; no separate dlopen lifetime.
func closeDarwinFixtureSecurity(g *darwinReviewGuard) error {
	l := &FreshOrdinaryLease{&ordinaryLeaseState{platform: g}}
	return l.releaseLocked()
}

// Cooperating child uses only the parent's just-created empty fixture and
// proves the same target directory kernel lock, not an arbitrary 200/result.
func darwinNativeFixtureChild(t *testing.T, base, root string) {
	t.Helper()
	parent := filepath.Dir(root)
	if filepath.Base(root) != "Tori" || filepath.Dir(parent) != base || !strings.HasPrefix(filepath.Base(parent), nativeReviewFixturePrefix) ||
		filepath.Clean(root) != root {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=child-fixture-path")
	}
	if reason := darwinNativeFixtureSupport(t, root); reason != "" {
		t.Fatalf("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=failed reason=child-%s app_ready=false", reason)
	}
	f, e := openDarwinDirectory(root, nil)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=child-open")
	}
	defer f.Close()
	e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if e == nil {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=competing-flock-acquired")
	}
	if !errors.Is(e, unix.EWOULDBLOCK) && !errors.Is(e, unix.EAGAIN) {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=competing-flock-ambiguous")
	}
	l, e := AcquireFreshOrdinaryReviewLease(context.Background(), Evidence{Root: root, RootValidated: true, FreshCreationAuthorized: true})
	if l != nil {
		_ = l.Close()
	}
	if l != nil || !errors.Is(e, ErrFreshOrdinaryLeaseUnavailable) {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=competing-factory-unexpected")
	}
	t.Log("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=competing-flock-denied app_ready=false")
}

func TestDarwinARM64NativeFreshLeaseObservation(t *testing.T) {
	base := nativeReviewFixtureBase(t)
	if child := os.Getenv("TORI_NATIVE_FIXTURE_CHILD_ROOT"); child != "" {
		darwinNativeFixtureChild(t, base, child)
		return
	}
	parent, e := os.MkdirTemp(base, nativeReviewFixturePrefix)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=unsupported reason=parent-create app_ready=false")
	}
	nativeReviewFixtureCleanup(t, parent)
	root := filepath.Join(parent, "Tori")
	if os.Mkdir(root, 0700) != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=unsupported reason=root-create app_ready=false")
	}
	nativeReviewFixtureCleanup(t, root)
	nativeReviewFixtureEmpty(t, root)
	evidence := Evidence{Root: root, RootValidated: true, FreshCreationAuthorized: true}
	if reason := darwinNativeFixtureSupport(t, root); reason != "" {
		// The real public review factory must also refuse unsupported metadata.
		l, e := AcquireFreshOrdinaryReviewLease(context.Background(), evidence)
		if l != nil {
			_ = l.Close()
		}
		if l != nil || !errors.Is(e, ErrFreshOrdinaryLeaseUnavailable) {
			t.Fatalf("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=failed reason=ambiguous-native-evidence-accepted-%s app_ready=false", reason)
		}
		nativeReviewFixtureEmpty(t, root)
		// Explicit opt-in means an unsupported positive native contract is
		// a failed observation, NOT a skipped/green target-ready test.
		t.Fatalf("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=unsupported reason=%s app_ready=false", reason)
	}
	lease, e := AcquireFreshOrdinaryReviewLease(context.Background(), evidence)
	if e != nil || lease == nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=failed reason=verified-metadata-but-factory-denied app_ready=false")
	}
	defer lease.Close()
	if !lease.freshLocked(context.Background()) {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=failed reason=lease-no-longer-fresh")
	}
	// A separate process runs this same focused test fixture binary. No
	// application, shell, remote network, DB or user environment.
	bin, e := os.Executable()
	if e != nil || !filepath.IsAbs(bin) {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=test-binary-unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-test.run", "^TestDarwinARM64NativeFreshLeaseObservation$", "-test.v")
	cmd.Dir = parent
	cmd.Env = []string{"RUNNER_TEMP=" + base, "TORI_NATIVE_FIXTURE_ROOT=" + base, "TORI_NATIVE_FIXTURE_CHILD_ROOT=" + root, "HOME=" + parent, "TMPDIR=" + parent, "PATH="}
	out, e := cmd.CombinedOutput()
	if e != nil || !strings.Contains(string(out), "status=competing-flock-denied app_ready=false") {
		t.Fatalf("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=failed reason=competing-child-unverified (%v)", e)
	}
	if e = lease.Close(); e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=lease-close")
	}
	again, e := AcquireFreshOrdinaryReviewLease(context.Background(), evidence)
	if e != nil || again == nil {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=reacquire-after-close")
	}
	if e = again.Close(); e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=reacquired-close")
	}
	nativeReviewFixtureEmpty(t, root)
	t.Log("TORI_NATIVE_OBSERVATION platform=darwin-arm64 status=supported local_apfs=true explicit_no_acl=true competing_process_denied=true reacquire_after_close=true db_created=false app_ready=false")
}
