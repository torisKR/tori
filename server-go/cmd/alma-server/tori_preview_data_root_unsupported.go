//go:build !unix && !windows

package main

import "os"

// A platform without the directory checks is not a supported preview target.
func toriPreviewOrdinaryDirectory(_ string, _ os.FileInfo) bool { return false }
func toriPreviewPrivateRoot(_ os.FileInfo) bool                 { return false }
