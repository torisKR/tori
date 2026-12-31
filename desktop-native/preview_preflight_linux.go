//go:build linux

package main

import (
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
)

// Traverse each component relative to an open directory descriptor. An
// O_NOFOLLOW check on the leaf alone would still allow a symlinked parent.
// The result concerns the opened directory only: a later path lookup, mount
// change or concurrent rename is not covered, and no descriptor is retained
// for a later launch.
func toriPreviewInspectDirectory(dir string) error {
	flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	fd, err := syscall.Open("/", flags, 0)
	if err != nil {
		return errToriPreviewDirectory
	}
	defer func() {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	}()
	for _, component := range strings.Split(strings.TrimPrefix(dir, "/"), "/") {
		next, err := syscall.Openat(fd, component, flags, 0)
		if err != nil {
			return errToriPreviewDirectory
		}
		_ = syscall.Close(fd)
		fd = next
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return errToriPreviewDirectory
	}
	if !toriPreviewPrivateLeaf(stat.Uid, uint32(stat.Mode), uint32(os.Geteuid())) {
		return errToriPreviewPrivate
	}

	// Read at most one name through the already-opened leaf (never pathname
	// reopen). No file contents are read, and even hidden entries reject it.
	leaf := os.NewFile(uintptr(fd), "preview-root")
	if leaf == nil {
		return errToriPreviewDirectory
	}
	fd = -1 // leaf now owns the descriptor.
	defer leaf.Close()
	names, err := leaf.Readdirnames(1)
	if len(names) != 0 || !errors.Is(err, io.EOF) {
		return errToriPreviewEmpty
	}
	return nil
}

func toriPreviewPrivateLeaf(owner, mode, uid uint32) bool {
	return owner == uid && mode&syscall.S_IFMT == syscall.S_IFDIR && mode&07777 == 0700
}
