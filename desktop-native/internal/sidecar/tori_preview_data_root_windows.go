//go:build windows

package sidecar

import (
	"os"
	"syscall"
)

func previewOrdinaryPath(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Win32FileAttributeData)
	// Reject all reparse points, including directory junctions and unknown
	// tags, not only the subset represented as ModeSymlink by os.Lstat.
	return ok && stat.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0 &&
		st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

// The directory inherits its parent ACL. Do not infer a verified Windows
// ACL/owner or hardlink count from emulated POSIX permission bits.
func previewPrivateRoot(os.FileInfo) bool { return true }
func previewSingleFile(os.FileInfo) bool  { return true }
