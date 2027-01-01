package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func toriPreviewOrdinaryDirectory(path string, info os.FileInfo) bool {
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || attrs.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	// Go normalizes case and expands long names on Windows. Reject any
	// non-case alias (such as an 8.3 short name hiding an Alma ancestor).
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && strings.EqualFold(path, resolved)
}

// Windows ownership and ACL validation remain installer/runtime gates.
func toriPreviewPrivateRoot(_ os.FileInfo) bool { return true }
