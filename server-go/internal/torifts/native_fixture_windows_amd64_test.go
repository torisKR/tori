//go:build windows && amd64

package torifts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Test setup creates NEW directory objects with the exact strict owner DACL
// from the start. Never edit/repair any ACL on a pre-existing path. These
// directories are disposable fixture setup, not a Windows DB/write lease.
func windowsNativeFixtureDirectory(t *testing.T, path string, owner *windows.SID) {
	t.Helper()
	s := owner.String()
	sd, e := windows.SecurityDescriptorFromString("O:" + s + "D:P(A;OICI;FA;;;" + s + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if e != nil || sd == nil || !sd.IsValid() {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=fixture-security-descriptor app_ready=false")
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=fixture-path app_ready=false")
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	e = windows.CreateDirectory(name, &attr)
	runtime.KeepAlive(sd)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=exclusive-new-fixture-directory app_ready=false")
	}
	nativeReviewFixtureCleanup(t, path)
}

func windowsNativeObserved(r WindowsFreshBoundary) bool {
	return r.OwnerAndProtectedACLObserved && r.DescriptorChainObserved && r.FreshEmptyObserved &&
		r.ExclusiveRootReopenDeniedObserved && !r.ExclusiveLeaseHeld && !r.BootstrapAuthorized
}
func windowsNativeNoAuthority(r WindowsFreshBoundary) bool {
	return !r.OwnerAndProtectedACLObserved && !r.DescriptorChainObserved && !r.FreshEmptyObserved &&
		!r.ExclusiveRootReopenDeniedObserved && !r.ExclusiveLeaseHeld && !r.BootstrapAuthorized
}

func TestWindowsAMD64NativeExclusiveBoundaryObservation(t *testing.T) {
	base := nativeReviewFixtureBase(t)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, e := currentWindowsOwnerSID()
	if e != nil || owner == nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=owner-token app_ready=false")
	}
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=fixture-nonce app_ready=false")
	}
	parent := filepath.Join(base, nativeReviewFixturePrefix+hex.EncodeToString(random[:]))
	windowsNativeFixtureDirectory(t, parent, owner)
	root := filepath.Join(parent, "Tori")
	windowsNativeFixtureDirectory(t, root, owner)
	nativeReviewFixtureEmpty(t, root)
	// Exact inherently read-only observation; no persistent/returned lease.
	ctx := context.Background()
	evidence := Evidence{Root: root, RootValidated: true, FreshCreationAuthorized: true}
	volume, _, ok := windowsFreshComponents(root)
	if !ok {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=canonical-dos-local-path app_ready=false")
	}
	v, e := openWindowsVolume(volume)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=fixed-ntfs-volume app_ready=false")
	}
	_ = windows.CloseHandle(v)
	ordinary := InspectFreshOrdinaryWindowsBoundary(ctx, evidence)
	if ordinary.ExclusiveRootReopenDeniedObserved || ordinary.ExclusiveLeaseHeld || ordinary.BootstrapAuthorized {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=unexpected-ordinary-windows-authority app_ready=false")
	}
	if !ordinary.OwnerAndProtectedACLObserved || !ordinary.DescriptorChainObserved || !ordinary.FreshEmptyObserved {
		nativeReviewFixtureEmpty(t, root)
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=strict-ntfs-descriptor-acl-or-empty-observation-unavailable app_ready=false")
	}
	exclusive := InspectFreshOrdinaryWindowsExclusiveBoundary(ctx, evidence)
	if exclusive.ExclusiveLeaseHeld || exclusive.BootstrapAuthorized {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=unexpected-windows-authority app_ready=false")
	}
	if !windowsNativeObserved(exclusive) {
		nativeReviewFixtureEmpty(t, root)
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=unsupported reason=zero-share-or-native-restart-observation-unavailable app_ready=false")
	}
	// Hold an independent, pre-existing read/list handle to the exact
	// fixture directory. The zero-share observer must refuse while it exists.
	name, e := windows.UTF16PtrFromString(root)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION status=failed reason=fixture-path")
	}
	h, e := windows.CreateFile(name, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=competing-read-handle")
	}
	contended := InspectFreshOrdinaryWindowsExclusiveBoundary(ctx, evidence)
	closeErr := windows.CloseHandle(h)
	if closeErr != nil || !windowsNativeNoAuthority(contended) {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=contended-root-accepted")
	}
	if !windowsNativeObserved(InspectFreshOrdinaryWindowsExclusiveBoundary(ctx, evidence)) {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=no-reacquire-observation")
	}
	// Nonempty directory is synthetic setup only; no DB or file contents.
	unexpected := filepath.Join(root, "unexpected")
	windowsNativeFixtureDirectory(t, unexpected, owner)
	if !windowsNativeNoAuthority(InspectFreshOrdinaryWindowsExclusiveBoundary(ctx, evidence)) {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=nonempty-root-accepted")
	}
	if st, e := os.Lstat(unexpected); e != nil || !st.IsDir() {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=synthetic-child-mutated")
	}
	if entries, e := os.ReadDir(root); e != nil || len(entries) != 1 || entries[0].Name() != "unexpected" || !entries[0].IsDir() {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=fixture-inventory-mutated")
	}
	// The existing Windows factory is still a hard denial even with every
	// metadata/external boolean. Never attempt a database write.
	evidence.ExclusiveAccess, evidence.CrossLanguageGatesVerified = true, true
	lease, e := AcquireFreshOrdinaryReviewLease(ctx, evidence)
	if lease != nil {
		_ = lease.Close()
	}
	if lease != nil || !errors.Is(e, ErrFreshOrdinaryLeaseUnavailable) {
		t.Fatal("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=failed reason=windows-factory-authority")
	}
	t.Log("TORI_NATIVE_OBSERVATION platform=windows-amd64 status=supported fixed_ntfs=true protected_owner_dacl=true incompatible_root_reopen_denied=true preexisting_read_handle_denied=true nonempty_root_denied=true lease_held=false bootstrap_authorized=false db_created=false app_ready=false")
}
