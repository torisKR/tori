//go:build windows

package torifts

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsDirectoryIdentity struct {
	volume uint64
	id     [16]byte
}
type windowsDirectoryHandle struct {
	h        windows.Handle
	path     string
	identity windowsDirectoryIdentity
}

func windowsDirectoryInfo(h windows.Handle, path string) (windowsDirectoryIdentity, bool) {
	var out windowsDirectoryIdentity
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 ||
		info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return out, false
	}
	// FILE_ID_INFO: volume serial (ULONGLONG), FILE_ID_128. Local NTFS only.
	var v struct {
		Volume uint64
		ID     [16]byte
	}
	if err := windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&v)), uint32(unsafe.Sizeof(v))); err != nil || v.Volume == 0 || v.ID == [16]byte{} {
		return out, false
	}
	var buf [32768]uint16
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil || n == 0 || n >= uint32(len(buf)) || windows.UTF16ToString(buf[:n]) != `\\?\`+path {
		return out, false
	}
	return windowsDirectoryIdentity{v.Volume, v.ID}, true
}
func openWindowsVolume(path string) (windows.Handle, error) {
	w, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, e
	}
	if windows.GetDriveType(w) != windows.DRIVE_FIXED {
		return 0, ErrFreshOrdinaryLeaseUnavailable
	}
	// No DELETE sharing: retain directory identity, not a file-content lock.
	h, e := windows.CreateFile(w, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return 0, e
	}
	var format [64]uint16
	if e = windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &format[0], uint32(len(format))); e != nil || windows.UTF16ToString(format[:]) != "NTFS" {
		_ = windows.CloseHandle(h)
		return 0, ErrFreshOrdinaryLeaseUnavailable
	}
	return h, nil
}
func openWindowsRelativeDir(parent windows.Handle, name string) (windows.Handle, error) {
	return openWindowsRelativeDirSharing(parent, name, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE)
}
func openWindowsRelativeDirSharing(parent windows.Handle, name string, share uint32) (windows.Handle, error) {
	// Only a validated SINGLE component; no PATH, absolute or NT prefix.
	n, e := windows.NewNTUnicodeString(name)
	if e != nil {
		return 0, e
	}
	attrs := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: parent, ObjectName: n, Attributes: windows.OBJ_DONT_REPARSE}
	var h windows.Handle
	var ioStatus windows.IO_STATUS_BLOCK
	e = windows.NtCreateFile(&h, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY|windows.SYNCHRONIZE, &attrs, &ioStatus, nil, 0,
		share, windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if e != nil {
		return 0, e
	}
	return h, nil
}
func currentWindowsOwnerSID() (*windows.SID, error) {
	// Do not infer an owner from a process token while impersonating a caller.
	// Entire probe pins its OS thread, so this check applies to native opens.
	var thread windows.Token
	e := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &thread)
	if e == nil {
		_ = thread.Close()
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	if !errors.Is(e, windows.ERROR_NO_TOKEN) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil || u == nil || u.User.Sid == nil || !u.User.Sid.IsValid() || u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) {
		return nil, ErrFreshOrdinaryLeaseUnavailable
	}
	return u.User.Sid.Copy()
}
func windowsOwnerACL(h windows.Handle, owner *windows.SID) bool {
	sd, e := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil || sd == nil || !sd.IsValid() {
		return false
	}
	ctrl, revision, e := sd.Control()
	if e != nil || revision != 1 {
		return false
	}
	sid, ownerDefault, e := sd.Owner()
	if e != nil || sid == nil || !sid.IsValid() || ownerDefault {
		return false
	}
	acl, defaulted, e := sd.DACL()
	if e != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 16 {
		return false
	}
	var entries []windowsACEReview
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var a *windows.ACCESS_ALLOWED_ACE
		if e = windows.GetAce(acl, i, &a); e != nil || a == nil || a.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		// Validate the simple ACE's entire SID length before calling SID APIs.
		size := int(a.Header.AceSize)
		if size < 16 || size > 76 || size%4 != 0 {
			return false
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(a)), size)
		sub := int(b[9])
		if b[8] != 1 || sub > 15 || size != 16+4*sub {
			return false
		}
		aceSID := (*windows.SID)(unsafe.Pointer(&a.SidStart))
		if !aceSID.IsValid() {
			return false
		}
		principal := ""
		switch {
		case aceSID.Equals(owner):
			principal = "owner"
		case aceSID.IsWellKnown(windows.WinLocalSystemSid):
			principal = "system"
		case aceSID.IsWellKnown(windows.WinBuiltinAdministratorsSid):
			principal = "administrators"
		default:
			return false
		}
		entries = append(entries, windowsACEReview{principal, a.Header.AceFlags, uint32(a.Mask)})
	}
	result := strictWindowsRootACL(sid.Equals(owner), defaulted, ctrl&windows.SE_DACL_PRESENT != 0, ctrl&windows.SE_DACL_PROTECTED != 0, entries)
	runtime.KeepAlive(sd)
	return result
}
func windowsEmptyDescriptor(h windows.Handle) bool {
	// Duplicate the already opened descriptor, not a pathname. Do not inspect
	// any existing file; only a bounded one-entry directory enumeration.
	var dup windows.Handle
	if e := windows.DuplicateHandle(windows.CurrentProcess(), h, windows.CurrentProcess(), &dup, 0, false, windows.DUPLICATE_SAME_ACCESS); e != nil {
		return false
	}
	f := os.NewFile(uintptr(dup), "Tori-review-directory")
	if f == nil {
		_ = windows.CloseHandle(dup)
		return false
	}
	defer f.Close()
	entries, e := f.ReadDir(1)
	return len(entries) == 0 && errors.Is(e, io.EOF)
}

// Restart the native enumeration on the already held directory descriptor.
// The second and later calls resume, and success requires exact native end
// of enumeration. A fresh zeroed naturally aligned buffer every time.
func windowsRestartEmptyDescriptor(h windows.Handle) bool {
	class := uint32(windows.FileFullDirectoryRestartInfo)
	var seen uint8
	for i := 0; i < 4; i++ {
		var words [512]uint64
		err := windows.GetFileInformationByHandleEx(h, class, (*byte)(unsafe.Pointer(&words[0])), uint32(unsafe.Sizeof(words)))
		if err != nil {
			return errors.Is(err, windows.ERROR_NO_MORE_FILES)
		}
		raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), int(unsafe.Sizeof(words)))
		next, ok := windowsEmptyDirectoryRecords(raw, seen)
		if !ok {
			return false
		}
		seen = next
		class = windows.FileFullDirectoryInfo
	}
	return false
}

// InspectFreshOrdinaryWindowsBoundary is a read-only native descriptor/ACL
// precursor. It does NOT acquire a bootstrap lease, named mutex, lock file,
// open SQLite, write/repair ACLs, create a directory or authorize any launch.
// Actual Windows OS behavior and secure Node writer handoff are unverified.
// Even if all metadata checks pass, the public acquisition remains blocked.
func InspectFreshOrdinaryWindowsBoundary(ctx context.Context, e Evidence) WindowsFreshBoundary {
	return inspectFreshOrdinaryWindowsBoundary(ctx, e, false)
}

// Observe whether a read-only, zero-share root descriptor rejects a second
// incompatible root open while it is held. Returns no descriptor or lease;
// a directory share check does not prove child-file exclusion, write,
// SQLite crash safety, cross-process lifecycle, or native application readiness.
func InspectFreshOrdinaryWindowsExclusiveBoundary(ctx context.Context, e Evidence) WindowsFreshBoundary {
	return inspectFreshOrdinaryWindowsBoundary(ctx, e, true)
}

func inspectFreshOrdinaryWindowsBoundary(ctx context.Context, e Evidence, exclusive bool) WindowsFreshBoundary {
	deny := windowsBoundaryUnavailable()
	if ctx == nil || ctx.Err() != nil || !e.RootValidated || !e.FreshCreationAuthorized {
		return deny
	}
	volume, parts, ok := windowsFreshComponents(e.Root)
	if !ok {
		return deny
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, err := currentWindowsOwnerSID()
	if err != nil {
		return deny
	}
	h, err := openWindowsVolume(volume)
	if err != nil {
		return deny
	}
	var held []windowsDirectoryHandle
	defer func() {
		for i := len(held) - 1; i >= 0; i-- {
			_ = windows.CloseHandle(held[i].h)
		}
	}()
	id, ok := windowsDirectoryInfo(h, volume)
	if !ok {
		_ = windows.CloseHandle(h)
		return deny
	}
	held = append(held, windowsDirectoryHandle{h, volume, id})
	seen := map[windowsDirectoryIdentity]bool{id: true}
	path := volume
	for i, part := range parts {
		if ctx.Err() != nil {
			return deny
		}
		if exclusive && i == len(parts)-1 {
			h, err = openWindowsRelativeDirSharing(held[len(held)-1].h, part, 0)
		} else {
			h, err = openWindowsRelativeDir(held[len(held)-1].h, part)
		}
		if err != nil {
			return deny
		}
		if strings.HasSuffix(path, `\`) {
			path += part
		} else {
			path += `\` + part
		}
		next, ok := windowsDirectoryInfo(h, path)
		if !ok || next.volume != id.volume || seen[next] {
			_ = windows.CloseHandle(h)
			return deny
		}
		seen[next] = true
		held = append(held, windowsDirectoryHandle{h, path, next})
	}
	parent, root := held[len(held)-2], held[len(held)-1]
	if path != e.Root || !windowsOwnerACL(parent.h, owner) || !windowsOwnerACL(root.h, owner) {
		return deny
	}
	var exclusiveObserved bool
	if exclusive {
		if !windowsRestartEmptyDescriptor(root.h) {
			return deny
		}
		// This second root-directory/list open must fail due to a sharing
		// violation, not a generic ACL, missing path, or reparse error.
		again, err := openWindowsRelativeDir(parent.h, parts[len(parts)-1])
		if err == nil {
			_ = windows.CloseHandle(again)
			return deny
		}
		if !errors.Is(err, windows.STATUS_SHARING_VIOLATION) || !windowsRestartEmptyDescriptor(root.h) || !windowsOwnerACL(parent.h, owner) || !windowsOwnerACL(root.h, owner) {
			return deny
		}
		exclusiveObserved = true
	} else {
		if !windowsEmptyDescriptor(root.h) {
			return deny
		}
		// Reopen final relative component during the nonexclusive metadata
		// probe; each descriptor has a fresh enumeration.
		again, err := openWindowsRelativeDir(parent.h, parts[len(parts)-1])
		if err != nil {
			return deny
		}
		defer windows.CloseHandle(again)
		actual, ok := windowsDirectoryInfo(again, e.Root)
		if !ok || actual != root.identity || !windowsOwnerACL(again, owner) || !windowsOwnerACL(parent.h, owner) || !windowsOwnerACL(root.h, owner) || !windowsEmptyDescriptor(again) {
			return deny
		}
	}
	for _, v := range held {
		now, ok := windowsDirectoryInfo(v.h, v.path)
		if !ok || now != v.identity {
			return deny
		}
	}
	if ctx.Err() != nil {
		return deny
	}
	return WindowsFreshBoundary{OwnerAndProtectedACLObserved: true, DescriptorChainObserved: true, FreshEmptyObserved: true,
		ExclusiveRootReopenDeniedObserved: exclusiveObserved, ExclusiveLeaseHeld: false, BootstrapAuthorized: false, Reason: "windows-cooperating-lease-and-writing-handoff-unverified"}
}
