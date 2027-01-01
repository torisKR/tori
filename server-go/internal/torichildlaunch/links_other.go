//go:build !unix && !windows

package torichildlaunch

import "os"

func singleLink(*os.File) bool { return false }
