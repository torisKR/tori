//go:build js

package sidecar

import "os"

// JS/WASM cannot establish the local filesystem boundary. This is not a
// platform on which the source-preview desktop backend may launch.
func previewOrdinaryPath(os.FileInfo) bool { return false }
func previewPrivateRoot(os.FileInfo) bool  { return false }
func previewSingleFile(os.FileInfo) bool   { return false }
