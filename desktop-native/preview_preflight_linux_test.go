//go:build linux

package main

import (
	"syscall"
	"testing"
)

func TestToriPreviewPrivateLeafSyntheticOwnershipAndMode(t *testing.T) {
	const uid uint32 = 4321
	for _, tc := range []struct {
		name string
		uid  uint32
		mode uint32
		want bool
	}{
		{"private owner directory", uid, syscall.S_IFDIR | 0700, true},
		{"different owner", uid + 1, syscall.S_IFDIR | 0700, false},
		{"world execute", uid, syscall.S_IFDIR | 0701, false},
		{"setgid", uid, syscall.S_IFDIR | 02700, false},
		{"setuid", uid, syscall.S_IFDIR | 04700, false},
		{"sticky", uid, syscall.S_IFDIR | 01700, false},
		{"file", uid, syscall.S_IFREG | 0700, false},
		{"symlink", uid, syscall.S_IFLNK | 0700, false},
		{"permission too restrictive", uid, syscall.S_IFDIR | 0600, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No ownership changes to real files are necessary.
			if toriPreviewPrivateLeaf(tc.uid, tc.mode, uid) != tc.want {
				t.Fatal("unexpected mode/owner predicate result")
			}
		})
	}
}
