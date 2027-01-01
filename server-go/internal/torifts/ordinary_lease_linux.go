//go:build linux

package torifts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func ownerPrivateOrdinaryDir(st os.FileInfo) bool {
	if st == nil || !st.IsDir() || st.Mode() != os.ModeDir|0700 {
		return false
	}
	raw, ok := st.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid())
}
func ownerControlledOrdinaryParent(st os.FileInfo) bool {
	if st == nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
		return false
	}
	raw, ok := st.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid())
}
func privateOrdinaryFile(st os.FileInfo) bool {
	if st == nil || st.Mode() != 0600 {
		return false
	}
	raw, ok := st.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid()) && raw.Nlink == 1
}

// AcquireFreshOrdinaryReviewLease is deliberately a Linux-only cooperative
// directory flock for reviewed fresh creation. The caller must explicitly
// designate a new independently owned root, never a legacy/existing DB.
// All existing profiles/sidecars/unknown entries are denied without reading
// their contents. A same-user nonparticipating writer, mutable ancestor,
// mount alias or actual Node/native Windows handoff is NOT attested.
func AcquireFreshOrdinaryReviewLease(ctx context.Context, e Evidence) (*FreshOrdinaryLease, error) {
	if ctx == nil || ctx.Err() != nil || !e.RootValidated || !e.FreshCreationAuthorized {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	info, ok := safeRoot(e.Root)
	if !ok || !ownerPrivateOrdinaryDir(info) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	p := filepath.Dir(e.Root)
	parent, err := os.Lstat(p)
	resolved, resolveErr := filepath.EvalSymlinks(p)
	if err != nil || resolveErr != nil || resolved != p || !ownerControlledOrdinaryParent(parent) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	fd, err := syscall.Open(e.Root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	f := os.NewFile(uintptr(fd), e.Root)
	if f == nil {
		_ = syscall.Close(fd)
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	lease := &FreshOrdinaryLease{&ordinaryLeaseState{rootPath: e.Root, file: f, rootInfo: info, parentInfo: parent}}
	if !lease.freshLocked(ctx) {
		_ = lease.releaseLocked()
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	return lease, nil
}
func (l *FreshOrdinaryLease) stableLocked() bool {
	if l == nil || l.ordinaryLeaseState == nil || l.closed || l.file == nil {
		return false
	}
	actual, err := l.file.Stat()
	named, ok := safeRoot(l.rootPath)
	parent, e := os.Lstat(filepath.Dir(l.rootPath))
	return err == nil && ok && e == nil && ownerPrivateOrdinaryDir(actual) && ownerPrivateOrdinaryDir(named) &&
		ownerControlledOrdinaryParent(parent) && os.SameFile(l.rootInfo, actual) && os.SameFile(actual, named) && os.SameFile(l.parentInfo, parent)
}
func (l *FreshOrdinaryLease) freshLocked(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || !l.stableLocked() {
		return false
	}
	entries, err := os.ReadDir(l.rootPath)
	return err == nil && len(entries) == 0 && !sidecars(filepath.Join(l.rootPath, DBFile)) && l.stableLocked()
}
func (l *FreshOrdinaryLease) privateCreated(_ *os.Root, st os.FileInfo) bool {
	return l.stableLocked() && privateOrdinaryFile(st)
}
func (l *FreshOrdinaryLease) commitPrivateLocked(root *os.Root) bool {
	if !l.stableLocked() {
		return false
	}
	f, err := root.Lstat(DBFile)
	if err != nil || !privateOrdinaryFile(f) {
		return false
	}
	// The pinned SQLite VFS creates the transient rollback journal as
	// 0644 under the default umask. It is confined to the verified 0700
	// directory and may contain only this empty fresh bootstrap. Never
	// accept group/other writable, executable, linked or foreign journals;
	// a future real-user runtime needs separate journal mode validation.
	j, err := root.Lstat(DBFile + "-journal")
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil || j == nil || (j.Mode() != 0600 && j.Mode() != 0644) {
		return false
	}
	raw, ok := j.Sys().(*syscall.Stat_t)
	return ok && raw.Uid == uint32(os.Geteuid()) && raw.Nlink == 1
}
func (l *FreshOrdinaryLease) committedPrivateLocked(root *os.Root) bool {
	if !l.stableLocked() {
		return false
	}
	f, err := root.Lstat(DBFile)
	return err == nil && privateOrdinaryFile(f)
}
func (l *FreshOrdinaryLease) releaseLocked() error {
	if l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return errors.Join(syscall.Flock(int(f.Fd()), syscall.LOCK_UN), f.Close())
}
