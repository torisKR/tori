//go:build !linux

package main

import "github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"

// Existing exact inert verifier is Linux-only. Do not approximate native
// ownership, reparse/symlink semantics or signed bundle modes on another OS.
func assembleInert(payloadverify.Request, string, string) (payloadverify.Report, error) {
	return payloadverify.Report{}, errPreview
}
