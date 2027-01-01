//go:build darwin && arm64

package torifts

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func darwinFixtureXattrReason(e error) string {
	switch {
	case e == nil:
		return "present"
	case errors.Is(e, unix.ENOATTR):
		return "absent"
	case errors.Is(e, unix.ENOTSUP):
		return "unsupported"
	case errors.Is(e, unix.EACCES) || errors.Is(e, unix.EPERM):
		return "access-denied"
	default:
		return "other-error"
	}
}

// ACL_TYPE_EXTENDED=0x100 in Apple's sys/acl.h. The archived man page
// and open Apple Libc source show NULL/ENOENT is ambiguous: missing
// filesec property and a true no-ACL sentinel collapse to the same result.
// Never use this diagnostic as acceptance proof.
func darwinFixtureACLGetterReason(g *darwinReviewGuard, f *os.File) (reason string) {
	reason = "getter-unavailable"
	defer func() {
		if recover() != nil {
			reason = "getter-unavailable"
		}
	}()
	getSym, e := purego.Dlsym(g.lib, "acl_get_fd_np")
	if e != nil || getSym == 0 {
		return reason
	}
	freeSym, e := purego.Dlsym(g.lib, "acl_free")
	if e != nil || freeSym == 0 {
		return reason
	}
	errSym, e := purego.Dlsym(g.lib, "__error")
	if e != nil || errSym == 0 {
		return reason
	}
	var get func(int32, int32) unsafe.Pointer
	var free func(unsafe.Pointer) int32
	var errptr func() *int32
	purego.RegisterFunc(&get, getSym)
	purego.RegisterFunc(&free, freeSym)
	purego.RegisterFunc(&errptr, errSym)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	acl := get(int32(f.Fd()), 0x100)
	if acl != nil {
		if free(acl) != 0 {
			return "object-release-failed"
		}
		return "object-returned-not-absence-proof"
	}
	p := errptr()
	if p == nil {
		return "null-errno-unavailable"
	}
	switch unix.Errno(*p) {
	case unix.ENOENT:
		return "null-enoent-ambiguous"
	case unix.ENOTSUP:
		return "null-unsupported"
	case unix.EACCES, unix.EPERM:
		return "null-access-denied"
	default:
		return "null-other-error"
	}
}

func darwinLogFixtureACLDiagnostic(t *testing.T, g *darwinReviewGuard, f *os.File, role string) {
	t.Helper()
	defer func() {
		if recover() != nil {
			t.Logf("TORI_NATIVE_ACL_DIAGNOSTIC role=%s repeated_same_fd=true attr=diagnostic-unavailable xattr=not-evaluated getter=not-evaluated authority=false", role)
		}
	}()
	// Repeat on the same held synthetic descriptor only. No pathname, ACL
	// payload/GUID/owner values, xattr payload, or actual user data is logged.
	var words [1024]uint32
	a := unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY}
	rc := g.getattr(int32(f.Fd()), &a, unsafe.Pointer(&words[0]), unsafe.Sizeof(words), uintptr(unix.FSOPT_REPORT_FULLSIZE))
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), int(unsafe.Sizeof(words)))
	attr := darwinACLRecordDiagnostic(raw, rc)
	_, e := unix.Fgetxattr(int(f.Fd()), "com.apple.system.Security", nil)
	getter := darwinFixtureACLGetterReason(g, f)
	runtime.KeepAlive(f)
	runtime.KeepAlive(&a)
	runtime.KeepAlive(&words)
	t.Logf("TORI_NATIVE_ACL_DIAGNOSTIC role=%s repeated_same_fd=true attr=%s xattr=%s getter=%s authority=false", role, attr, darwinFixtureXattrReason(e), getter)
}
