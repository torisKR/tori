//go:build !linux && !darwin

package main

import "os"

// Windows link counts are not established by this static verifier. The
// accepted stage must reside in an exclusively owned private workspace.
func singleLink(_ os.FileInfo) bool { return true }

// The verifier does not establish Windows owner or ACL permissions.
func privateRoot(info os.FileInfo) bool { return info.IsDir() }
