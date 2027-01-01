//go:build unix

package main

import (
	"os"
	"syscall"
)

func toriPreviewOrdinaryDirectory(_ string, _ os.FileInfo) bool { return true }

func toriPreviewPrivateRoot(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && uint64(stat.Uid) == uint64(os.Geteuid()) && info.Mode().Perm() == 0o700 &&
		info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == 0
}
