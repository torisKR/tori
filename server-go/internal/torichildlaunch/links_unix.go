//go:build unix

package torichildlaunch

import (
	"os"
	"syscall"
)

func singleLink(f *os.File) bool {
	st, err := f.Stat()
	if err != nil {
		return false
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && s.Nlink == 1
}
