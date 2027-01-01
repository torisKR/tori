//go:build darwin

package torifts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// Source-reviewed Darwin adapter, not native-host verified. The strict ACL
// evidence query may reject ordinary APFS objects when the extended security
// attribute is omitted. Never use that omission/ENOENT as proof of no ACL.
type darwinReviewGuard struct {
	parent  *os.File
	lib     uintptr
	getattr func(int32, *unix.Attrlist, unsafe.Pointer, uintptr, uintptr) int32
}

func openDarwinSecurity() (g *darwinReviewGuard, err error) {
	h, e := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if e != nil {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	defer func() {
		if recover() != nil {
			_ = purego.Dlclose(h)
			g = nil
			err = ErrFreshOrdinaryLeaseUnavailable
		}
	}()
	sym, e := purego.Dlsym(h, "fgetattrlist")
	if e != nil || sym == 0 {
		_ = purego.Dlclose(h)
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	g = &darwinReviewGuard{lib: h}
	purego.RegisterFunc(&g.getattr, sym)
	return g, nil
}
func darwinOwnerDir(st os.FileInfo, private bool) bool {
	if st == nil || !st.IsDir() || st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return false
	}
	if private {
		if st.Mode() != os.ModeDir|0700 {
			return false
		}
	} else if st.Mode().Perm()&0022 != 0 {
		return false
	}
	raw, ok := st.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid())
}
func darwinOwnerFile(st os.FileInfo, journal bool) bool {
	if st == nil {
		return false
	}
	if journal {
		if st.Mode() != 0600 && st.Mode() != 0644 {
			return false
		}
	} else if st.Mode() != 0600 {
		return false
	}
	raw, ok := st.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid()) && raw.Nlink == 1
}
func darwinSameDevice(a, b os.FileInfo) bool {
	x, ok1 := a.Sys().(*syscall.Stat_t)
	y, ok2 := b.Sys().(*syscall.Stat_t)
	return ok1 && ok2 && x.Dev == y.Dev
}
func localDarwinAPFS(f *os.File) bool {
	if f == nil {
		return false
	}
	var st unix.Statfs_t
	if err := unix.Fstatfs(int(f.Fd()), &st); err != nil {
		return false
	}
	return unix.ByteSliceToString(st.Fstypename[:]) == "apfs" && st.Flags&unix.MNT_LOCAL != 0
}
func (g *darwinReviewGuard) descriptorNoACL(f *os.File) (ok bool) {
	if g == nil || g.getattr == nil || f == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	// The buffer is naturally aligned; request returned-attribute validity
	// and security only, with explicit full size and NO invalid packing.
	var words [1024]uint32
	a := unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY}
	rc := g.getattr(int32(f.Fd()), &a, unsafe.Pointer(&words[0]), unsafe.Sizeof(words), uintptr(unix.FSOPT_REPORT_FULLSIZE))
	runtime.KeepAlive(f)
	runtime.KeepAlive(&a)
	runtime.KeepAlive(&words)
	if rc != 0 {
		return false
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), int(unsafe.Sizeof(words)))
	if !explicitDarwinNoACL(raw) {
		return false
	}
	// A separate security xattr, ambiguous error or unavailable metadata
	// is also a denial. Do not fetch or mutate any ACL/xattr payload.
	_, e := unix.Fgetxattr(int(f.Fd()), "com.apple.system.Security", nil)
	return errors.Is(e, unix.ENOATTR)
}
func openDarwinDirectory(path string, relative *os.File) (*os.File, error) {
	flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
	var fd int
	var e error
	if relative == nil {
		fd, e = unix.Open(path, flags, 0)
	} else {
		fd, e = unix.Openat(int(relative.Fd()), path, flags, 0)
	}
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	if f == nil {
		_ = unix.Close(fd)
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	return f, nil
}

// Same review-only API as Linux, with a real Darwin descriptor-relative
// advisory-lock source path and stricter ACL proof. No production caller,
// cross-language lease handoff or actual Darwin runtime proof exists.
func AcquireFreshOrdinaryReviewLease(ctx context.Context, e Evidence) (*FreshOrdinaryLease, error) {
	if ctx == nil || ctx.Err() != nil || !e.RootValidated || !e.FreshCreationAuthorized {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	info, ok := safeRoot(e.Root)
	if !ok || !darwinOwnerDir(info, true) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	parentPath := filepath.Dir(e.Root)
	parentInfo, err := os.Lstat(parentPath)
	canonical, ce := filepath.EvalSymlinks(parentPath)
	if err != nil || ce != nil || canonical != parentPath || !darwinOwnerDir(parentInfo, false) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}

	guard, err := openDarwinSecurity()
	if err != nil {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	lease := &FreshOrdinaryLease{&ordinaryLeaseState{rootPath: e.Root, rootInfo: info, parentInfo: parentInfo, platform: guard}}
	deny := func() (*FreshOrdinaryLease, error) {
		_ = lease.releaseLocked()
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	guard.parent, err = openDarwinDirectory(parentPath, nil)
	if err != nil {
		return deny()
	}
	actualParent, err := guard.parent.Stat()
	if err != nil || !darwinOwnerDir(actualParent, false) || !os.SameFile(parentInfo, actualParent) || !localDarwinAPFS(guard.parent) || !guard.descriptorNoACL(guard.parent) {
		return deny()
	}
	lease.file, err = openDarwinDirectory(filepath.Base(e.Root), guard.parent)
	if err != nil {
		return deny()
	}
	actual, err := lease.file.Stat()
	if err != nil || !darwinOwnerDir(actual, true) || !os.SameFile(info, actual) || !darwinSameDevice(actualParent, actual) || !localDarwinAPFS(lease.file) || !guard.descriptorNoACL(lease.file) {
		return deny()
	}
	if err = unix.Flock(int(lease.file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return deny()
	}
	if !lease.freshLocked(ctx) {
		return deny()
	}
	return lease, nil
}
func (l *FreshOrdinaryLease) darwin() *darwinReviewGuard {
	if l == nil || l.ordinaryLeaseState == nil {
		return nil
	}
	g, _ := l.platform.(*darwinReviewGuard)
	return g
}
func (l *FreshOrdinaryLease) stableLocked() bool {
	if l == nil || l.ordinaryLeaseState == nil || l.closed || l.file == nil {
		return false
	}
	g := l.darwin()
	if g == nil || g.parent == nil {
		return false
	}
	actual, err := l.file.Stat()
	named, ok := safeRoot(l.rootPath)
	parentPath := filepath.Dir(l.rootPath)
	p, pe := os.Lstat(parentPath)
	pv, pve := g.parent.Stat()
	canonical, ce := filepath.EvalSymlinks(parentPath)
	return err == nil && ok && pe == nil && pve == nil && ce == nil && canonical == parentPath &&
		darwinOwnerDir(actual, true) && darwinOwnerDir(named, true) && darwinOwnerDir(p, false) && darwinOwnerDir(pv, false) &&
		os.SameFile(l.rootInfo, actual) && os.SameFile(actual, named) && os.SameFile(l.parentInfo, p) && os.SameFile(p, pv) &&
		darwinSameDevice(actual, pv) && localDarwinAPFS(l.file) && localDarwinAPFS(g.parent) && g.descriptorNoACL(l.file) && g.descriptorNoACL(g.parent)
}
func (l *FreshOrdinaryLease) freshLocked(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || !l.stableLocked() {
		return false
	}
	entries, err := os.ReadDir(l.rootPath)
	return err == nil && len(entries) == 0 && !sidecars(filepath.Join(l.rootPath, DBFile)) && l.stableLocked()
}
func (l *FreshOrdinaryLease) darwinEntryPrivate(root *os.Root, name string, before os.FileInfo, journal bool) bool {
	if !l.stableLocked() || !darwinOwnerFile(before, journal) {
		return false
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	actual, err := f.Stat()
	named, e := root.Lstat(name)
	g := l.darwin()
	return err == nil && e == nil && g != nil && darwinOwnerFile(actual, journal) && darwinOwnerFile(named, journal) &&
		os.SameFile(before, actual) && os.SameFile(actual, named) && darwinSameDevice(l.rootInfo, actual) && localDarwinAPFS(f) && g.descriptorNoACL(f)
}
func (l *FreshOrdinaryLease) privateCreated(root *os.Root, st os.FileInfo) bool {
	return l.darwinEntryPrivate(root, DBFile, st, false)
}
func (l *FreshOrdinaryLease) commitPrivateLocked(root *os.Root) bool {
	f, err := root.Lstat(DBFile)
	if err != nil || !l.darwinEntryPrivate(root, DBFile, f, false) {
		return false
	}
	j, err := root.Lstat(DBFile + "-journal")
	return errors.Is(err, os.ErrNotExist) || err == nil && l.darwinEntryPrivate(root, DBFile+"-journal", j, true)
}
func (l *FreshOrdinaryLease) committedPrivateLocked(root *os.Root) bool {
	f, err := root.Lstat(DBFile)
	return err == nil && l.darwinEntryPrivate(root, DBFile, f, false)
}
func (l *FreshOrdinaryLease) releaseLocked() error {
	if l == nil || l.ordinaryLeaseState == nil {
		return nil
	}
	var errs error
	if f := l.file; f != nil {
		l.file = nil
		errs = errors.Join(unix.Flock(int(f.Fd()), unix.LOCK_UN), f.Close())
	}
	if g := l.darwin(); g != nil {
		l.platform = nil
		if g.parent != nil {
			errs = errors.Join(errs, g.parent.Close())
			g.parent = nil
		}
		if g.lib != 0 {
			errs = errors.Join(errs, purego.Dlclose(g.lib))
			g.lib = 0
		}
	}
	return errs
}
