//go:build !windows && !js

package sidecar

import (
	"os"
	"syscall"
)

func previewOrdinaryPath(st os.FileInfo) bool {
	return st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

func previewPrivateRoot(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() &&
		st.Mode()&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == 0o700
}

func previewSingleFile(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
