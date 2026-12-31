//go:build !linux && !js

package main

// Until equivalent platform-specific ownership and reparse/symlink checks
// exist, never treat a non-Linux directory as passing this diagnostic.
func toriPreviewInspectDirectory(string) error { return errToriPreviewUnsupported }
