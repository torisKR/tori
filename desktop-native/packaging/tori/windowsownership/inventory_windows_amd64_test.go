//go:build windows && amd64

package windowsownership

// This is a read-only observation of NEW synthetic fixture objects, not a
// broker or a payload admission. The single-component NtCreateFile, strict
// owner ACL and FileIdInfo patterns derive from the independently reviewed
// server-go/internal/torifts/windows_boundary_windows.go. No install target,
// registry key, user profile data or caller-supplied install path is opened.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

var errFixture = errors.New("unverified native ownership fixture")

type fixtureID struct {
	Volume uint64
	ID     [16]byte
}
type fixtureSnapshot struct {
	id                 fixtureID
	attr, links        uint32
	size               int64
	creation, modified windows.Filetime
}
type fixtureHeld struct {
	h       windows.Handle
	path    string
	snap    fixtureSnapshot
	dir     bool
	parent  windows.Handle
	name    string
	private bool
}

func observeFixtureHandle(h windows.Handle, path string, dir bool, phase *string) (fixtureSnapshot, error) {
	*phase = "handle-type-and-file-metadata"
	var out fixtureSnapshot
	typ, e := windows.GetFileType(h)
	var info windows.ByHandleFileInformation
	if e != nil || typ != windows.FILE_TYPE_DISK || windows.GetFileInformationByHandle(h, &info) != nil ||
		(info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != dir ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) != 0 ||
		(!dir && info.NumberOfLinks != 1) {
		return out, errFixture
	}
	*phase = "handle-file-id-info"
	var id fixtureID
	if windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&id)), uint32(unsafe.Sizeof(id))) != nil || id.Volume == 0 || id.ID == [16]byte{} {
		return out, errFixture
	}
	*phase = "handle-final-canonical-path"
	var buf [32768]uint16
	n, e := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if e != nil || n == 0 || n >= uint32(len(buf)) || windows.UTF16ToString(buf[:n]) != `\\?\`+path {
		return out, errFixture
	}
	return fixtureSnapshot{id, info.FileAttributes, info.NumberOfLinks, int64(uint64(info.FileSizeHigh)<<32 | uint64(info.FileSizeLow)), info.CreationTime, info.LastWriteTime}, nil
}
func openFixtureVolume(volume string, phase *string) (windows.Handle, error) {
	*phase = "fixed-volume-type"
	w, e := windows.UTF16PtrFromString(volume)
	if e != nil || windows.GetDriveType(w) != windows.DRIVE_FIXED {
		return 0, errFixture
	}
	*phase = "fixed-volume-open"
	h, e := windows.CreateFile(w, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return 0, errFixture
	}
	*phase = "fixed-volume-filesystem"
	var fs [64]uint16
	if windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))) != nil || windows.UTF16ToString(fs[:]) != "NTFS" {
		windows.CloseHandle(h)
		return 0, errFixture
	}
	return h, nil
}
func openFixtureRelative(parent windows.Handle, name string, dir, private bool) (windows.Handle, error) {
	// Caller already validated one component from the exact fixture plan or
	// canonical fixture root; no absolute path/NT prefix/multi-component open.
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `\/:<>"|?*`) {
		return 0, errFixture
	}
	n, e := windows.NewNTUnicodeString(name)
	if e != nil {
		return 0, errFixture
	}
	a := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: parent, ObjectName: n, Attributes: windows.OBJ_DONT_REPARSE}
	access := uint32(windows.READ_CONTROL | windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE)
	opt := uint32(windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT)
	share := uint32(windows.FILE_SHARE_READ)
	if dir {
		access |= windows.FILE_LIST_DIRECTORY
		opt |= windows.FILE_DIRECTORY_FILE
		if !private {
			share |= windows.FILE_SHARE_WRITE
		}
	} else {
		access |= windows.FILE_READ_DATA
		opt |= windows.FILE_NON_DIRECTORY_FILE
	}
	var h windows.Handle
	var ioStatus windows.IO_STATUS_BLOCK
	if e = windows.NtCreateFile(&h, access, &a, &ioStatus, nil, 0, share, windows.FILE_OPEN, opt, 0, 0); e != nil {
		return 0, errFixture
	}
	return h, nil
}
func fixtureOwner() (*windows.SID, error) {
	var token windows.Token
	e := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if e == nil {
		token.Close()
		return nil, errFixture
	}
	if !errors.Is(e, windows.ERROR_NO_TOKEN) {
		return nil, errFixture
	}
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil || u == nil || u.User.Sid == nil || !u.User.Sid.IsValid() || u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) {
		return nil, errFixture
	}
	return u.User.Sid.Copy()
}
func observeFixtureACL(h windows.Handle, owner *windows.SID, dir bool) bool {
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
	var entries []fixtureACE
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var a *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &a) != nil || a == nil || a.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		size := int(a.Header.AceSize)
		if size < 16 || size > 76 || size%4 != 0 {
			return false
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(a)), size)
		sub := int(b[9])
		if b[8] != 1 || sub > 15 || size != 16+4*sub {
			return false
		}
		asid := (*windows.SID)(unsafe.Pointer(&a.SidStart))
		if !asid.IsValid() {
			return false
		}
		who := ""
		switch {
		case asid.Equals(owner):
			who = "owner"
		case asid.IsWellKnown(windows.WinLocalSystemSid):
			who = "system"
		case asid.IsWellKnown(windows.WinBuiltinAdministratorsSid):
			who = "administrators"
		default:
			return false
		}
		entries = append(entries, fixtureACE{who, a.Header.AceFlags, uint32(a.Mask)})
	}
	ok := exactFixtureACL(sid.Equals(owner), ctrl&windows.SE_DACL_PRESENT != 0, ctrl&windows.SE_DACL_PROTECTED != 0, defaulted, dir, entries)
	runtime.KeepAlive(sd)
	return ok
}
func exactFixtureChildren(h windows.Handle, want map[string]bool, phase *string) bool {
	*phase = "directory-duplicate-held-descriptor"
	// Duplicate only the freshly opened descriptor. Go's ReadDir returns
	// names; unknown children are never opened/read nor printed. Independent
	// second pass uses a new relative handle with same FileIdInfo identity.
	var dup windows.Handle
	if windows.DuplicateHandle(windows.CurrentProcess(), h, windows.CurrentProcess(), &dup, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
		return false
	}
	f := os.NewFile(uintptr(dup), "synthetic fixture directory")
	if f == nil {
		windows.CloseHandle(dup)
		return false
	}
	defer f.Close()
	*phase = "directory-read-exact-count"
	rows, e := f.ReadDir(len(want) + 1)
	if e != nil && !errors.Is(e, io.EOF) || len(rows) != len(want) {
		return false
	}
	*phase = "directory-exact-child-inventory"
	seen := map[string]bool{}
	for _, row := range rows {
		name := row.Name()
		d, ok := want[name]
		if !ok || seen[name] || row.IsDir() != d || row.Type()&os.ModeSymlink != 0 {
			return false
		}
		seen[name] = true
	}
	// A bounded native EOF check is required even with exact count.
	*phase = "directory-end-of-inventory"
	more, e := f.ReadDir(1)
	return len(more) == 0 && errors.Is(e, io.EOF)
}
func fixtureUnnamedStream(h windows.Handle, size int64, phase *string) bool {
	*phase = "file-native-stream-query"
	var words [128]uint64
	if windows.GetFileInformationByHandleEx(h, windows.FileStreamInfo, (*byte)(unsafe.Pointer(&words[0])), uint32(unsafe.Sizeof(words))) != nil {
		return false
	}
	*phase = "file-exact-unnamed-stream"
	return singleFixtureStream(unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), int(unsafe.Sizeof(words))), size)
}
func exactFixtureBody(h windows.Handle, row fixtureFile, snap fixtureSnapshot, phase *string) bool {
	*phase = "file-expected-size"
	if snap.size != row.size || !fixtureUnnamedStream(h, row.size, phase) {
		return false
	}
	*phase = "file-held-content-read"
	d := sha256.New()
	left := row.size
	var buf [4096]byte
	for left > 0 {
		n := int64(len(buf))
		if n > left {
			n = left
		}
		var got uint32
		if e := windows.ReadFile(h, buf[:n], &got, nil); e != nil || got == 0 || int64(got) > n {
			return false
		}
		left -= int64(got)
		d.Write(buf[:got])
	}
	var got uint32
	*phase = "file-end-of-content"
	e := windows.ReadFile(h, buf[:1], &got, nil)
	if got != 0 || (e != nil && !errors.Is(e, windows.ERROR_HANDLE_EOF)) {
		return false
	}
	*phase = "file-exact-content-digest"
	return hex.EncodeToString(d.Sum(nil)) == row.sha
}

// Only tests call this read-only fixture helper. No handles are returned;
// even positive observation confers no future installation authority.
func verifyFixtureInventory(root string, rows []fixtureFile) bool {
	var phase string
	return verifyFixtureInventoryPhase(root, rows, &phase)
}

// Only constant operation labels are retained. No OS error, name, path,
// file bytes, security descriptor, owner SID or environment value is logged.
func verifyFixtureInventoryPhase(root string, rows []fixtureFile, phase *string) bool {
	*phase = "fixture-plan"
	p, ok := planFixture(rows)
	if !ok {
		return false
	}
	*phase = "fixture-root-spelling"
	volume, parts, ok := fixtureRootParts(root)
	if !ok {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	*phase = "fixture-owner-token"
	owner, e := fixtureOwner()
	if e != nil {
		return false
	}
	h, e := openFixtureVolume(volume, phase)
	if e != nil {
		return false
	}
	var held []fixtureHeld
	defer func() {
		for i := len(held) - 1; i >= 0; i-- {
			windows.CloseHandle(held[i].h)
		}
	}()
	rootSnap, e := observeFixtureHandle(h, volume, true, phase)
	if e != nil {
		windows.CloseHandle(h)
		return false
	}
	held = append(held, fixtureHeld{h: h, path: volume, snap: rootSnap, dir: true})
	seen := map[fixtureID]bool{rootSnap.id: true}
	retain := func(parent fixtureHeld, name string, dir, priv bool) (fixtureHeld, bool) {
		path := filepath.Join(parent.path, name)
		*phase = "relative-held-directory-open"
		if !dir {
			*phase = "relative-held-file-open"
		}
		h, e := openFixtureRelative(parent.h, name, dir, priv)
		if e != nil {
			return fixtureHeld{}, false
		}
		s, e := observeFixtureHandle(h, path, dir, phase)
		if e != nil {
			windows.CloseHandle(h)
			return fixtureHeld{}, false
		}
		*phase = "relative-unique-volume-file-id"
		if s.id.Volume != rootSnap.id.Volume || seen[s.id] {
			windows.CloseHandle(h)
			return fixtureHeld{}, false
		}
		*phase = "relative-protected-owner-acl"
		if priv && !observeFixtureACL(h, owner, dir) {
			windows.CloseHandle(h)
			return fixtureHeld{}, false
		}
		seen[s.id] = true
		x := fixtureHeld{h, path, s, dir, parent.h, name, priv}
		held = append(held, x)
		return x, true
	}
	for i, name := range parts {
		// The new scratch parent and payload root are both protected and
		// owner-controlled; earlier local NTFS ancestors are held no-delete.
		_, ok := retain(held[len(held)-1], name, true, i >= len(parts)-2)
		if !ok {
			return false
		}
	}
	*phase = "fixture-exact-root-identity"
	r := held[len(held)-1]
	if r.path != root {
		return false
	}
	dirNodes := map[string]fixtureHeld{".": r}
	var visit func(string, fixtureHeld) bool
	visit = func(rel string, dir fixtureHeld) bool {
		want := p.dirs[rel]
		if !exactFixtureChildren(dir.h, want, phase) {
			return false
		}
		for name, isdir := range want {
			v, ok := retain(dir, name, isdir, true)
			if !ok {
				return false
			}
			n := name
			if rel != "." {
				n = rel + "/" + name
			}
			if isdir {
				dirNodes[n] = v
				if !visit(n, v) {
					return false
				}
			} else if !exactFixtureBody(v.h, p.files[n], v.snap, phase) {
				return false
			}
		}
		return true
	}
	if !visit(".", r) {
		return false
	}
	// Re-enumerate each private directory by opening a fresh relative
	// descriptor while the original remains held. Bind exact ID/metadata.
	for rel, d := range dirNodes {
		*phase = "directory-repeat-relative-open"
		again, e := openFixtureRelative(d.parent, d.name, true, true)
		if e != nil {
			return false
		}
		s, e := observeFixtureHandle(again, d.path, true, phase)
		if e != nil {
			windows.CloseHandle(again)
			return false
		}
		*phase = "directory-repeat-snapshot"
		ok := s == d.snap && exactFixtureChildren(again, p.dirs[rel], phase)
		windows.CloseHandle(again)
		if !ok {
			return false
		}
	}
	for _, x := range held {
		s, e := observeFixtureHandle(x.h, x.path, x.dir, phase)
		if e != nil {
			return false
		}
		// Nonfixture ancestors may legitimately receive unrelated children.
		// They must retain their identity/path and non-reparse directory.
		*phase = "retained-handle-snapshot"
		if s.id != x.snap.id || (x.private && s != x.snap) {
			return false
		}
		*phase = "retained-protected-owner-acl"
		if x.private && !observeFixtureACL(x.h, owner, x.dir) {
			return false
		}
		if x.private && !x.dir && !fixtureUnnamedStream(x.h, x.snap.size, phase) {
			return false
		}
	}
	*phase = "supported"
	return true
}

func requireFixtureInventory(t *testing.T, root string, rows []fixtureFile) {
	t.Helper()
	var phase string
	if !verifyFixtureInventoryPhase(root, rows, &phase) {
		t.Fatalf("actual strict Windows native fixture inventory unavailable phase=%s", phase)
	}
}

func requireFixtureBase(t *testing.T) string {
	t.Helper()
	explicit := os.Getenv("TORI_WINDOWS_OWNERSHIP_FIXTURE")
	if explicit == "" {
		t.Skip("native ownership fixture not requested")
	}
	runner := os.Getenv("RUNNER_TEMP")
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("GITHUB_REPOSITORY") != "torisKR/tori" || os.Getenv("GITHUB_REPOSITORY_ID") != "1518362903" || os.Getenv("RUNNER_OS") != "Windows" || os.Getenv("RUNNER_ARCH") != "X64" || runtime.Version() != "go1.27.3" || explicit != runner || !filepath.IsAbs(runner) || filepath.Clean(runner) != runner {
		t.Fatal("native fixture runner identity unavailable")
	}
	p, e := filepath.EvalSymlinks(runner)
	if e != nil || !filepath.IsAbs(p) || filepath.Clean(p) != p || filepath.Dir(p) == p {
		t.Fatal("native fixture temp root unavailable")
	}
	// Check future generated path spelling before writing anything.
	if _, _, ok := fixtureRootParts(filepath.Join(p, "tori-win-ownership-fixture-00000000000000000000000000000000", "payload")); !ok {
		t.Fatal("native fixture canonical path unavailable")
	}
	return p
}
func fixtureAttributes(t *testing.T, owner *windows.SID, dir bool, foreign bool) (windows.SecurityAttributes, *windows.SECURITY_DESCRIPTOR) {
	t.Helper()
	sid := owner.String()
	flags := ""
	if dir {
		flags = "OICI"
	}
	sddl := "O:" + sid + "D:P(A;" + flags + ";FA;;;" + sid + ")(A;" + flags + ";FA;;;SY)(A;" + flags + ";FA;;;BA)"
	if foreign {
		sddl += "(A;" + flags + ";FR;;;WD)"
	}
	sd, e := windows.SecurityDescriptorFromString(sddl)
	if e != nil || sd == nil || !sd.IsValid() {
		t.Fatal("fixture ACL unavailable")
	}
	return windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}, sd
}
func createFixtureDir(t *testing.T, p string, owner *windows.SID) {
	t.Helper()
	a, sd := fixtureAttributes(t, owner, true, false)
	w, e := windows.UTF16PtrFromString(p)
	if e != nil || windows.CreateDirectory(w, &a) != nil {
		t.Fatal("cannot create fresh fixture directory")
	}
	runtime.KeepAlive(sd)
	t.Cleanup(func() {
		if os.Remove(p) != nil {
			t.Error("exact synthetic directory cleanup refused")
		}
	})
}
func createFixtureFile(t *testing.T, p string, raw []byte, owner *windows.SID, foreign bool) {
	t.Helper()
	a, sd := fixtureAttributes(t, owner, false, foreign)
	w, e := windows.UTF16PtrFromString(p)
	if e != nil {
		t.Fatal("fixture file path unavailable")
	}
	h, e := windows.CreateFile(w, windows.GENERIC_WRITE, 0, &a, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	runtime.KeepAlive(sd)
	if e != nil {
		t.Fatal("cannot create fresh fixture file")
	}
	t.Cleanup(func() {
		if os.Remove(p) != nil {
			t.Error("exact synthetic file cleanup refused")
		}
	})
	var wrote uint32
	e = windows.WriteFile(h, raw, &wrote, nil)
	ce := windows.CloseHandle(h)
	if e != nil || ce != nil || int(wrote) != len(raw) {
		t.Fatal("synthetic write failed")
	}
}
func TestWindowsAMD64NativeOwnershipInventory(t *testing.T) {
	base := requireFixtureBase(t)
	runtime.LockOSThread()
	owner, e := fixtureOwner()
	runtime.UnlockOSThread()
	if e != nil {
		t.Fatal("fixture account owner unavailable")
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		t.Fatal("fixture random name unavailable")
	}
	parent := filepath.Join(base, "tori-win-ownership-fixture-"+hex.EncodeToString(nonce[:]))
	createFixtureDir(t, parent, owner)
	root := filepath.Join(parent, "payload")
	createFixtureDir(t, root, owner)
	bin := filepath.Join(root, "bin")
	createFixtureDir(t, bin, owner)
	a, b := []byte("synthetic alpha"), []byte("synthetic beta")
	pa, pb := filepath.Join(root, "A.txt"), filepath.Join(bin, "B.txt")
	createFixtureFile(t, pa, a, owner, false)
	createFixtureFile(t, pb, b, owner, false)
	rows := []fixtureFile{{"A.txt", int64(len(a)), fixtureDigest(a)}, {"bin/B.txt", int64(len(b)), fixtureDigest(b)}}
	requireFixtureInventory(t, root, rows)
	if verifyFixtureInventory(root, []fixtureFile{rows[0]}) {
		t.Fatal("unknown directory accepted")
	}
	wrong := append([]fixtureFile(nil), rows...)
	wrong[1].sha = fixtureDigest(a)
	if verifyFixtureInventory(root, wrong) {
		t.Fatal("wrong hash accepted")
	}
	wrong = append([]fixtureFile(nil), rows...)
	wrong[0].path = "a.txt"
	if verifyFixtureInventory(root, wrong) {
		t.Fatal("case alias accepted")
	}
	// Actual same-file hardlink outside expected inventory, inside the
	// newly created fixture parent. Must decline even though bytes match.
	link := filepath.Join(parent, "other.txt")
	if e = os.Link(pa, link); e != nil {
		t.Fatal("actual synthetic hardlink unavailable")
	}
	linkExists := true
	t.Cleanup(func() {
		if linkExists && os.Remove(link) != nil {
			t.Error("exact synthetic hardlink cleanup refused")
		}
	})
	if verifyFixtureInventory(root, rows) {
		t.Fatal("hardlink accepted")
	}
	if os.Remove(link) != nil {
		t.Fatal("synthetic hardlink cleanup refused")
	}
	linkExists = false
	requireFixtureInventory(t, root, rows)
	// Create directory/file reparse object as a known expected entry (not
	// just an unknown extra). The target is another dummy fixture file.
	reparse := filepath.Join(root, "reparse.txt")
	if e = os.Symlink(pa, reparse); e != nil {
		t.Fatal("actual synthetic reparse fixture unavailable")
	}
	reparseExists := true
	t.Cleanup(func() {
		if reparseExists && os.Remove(reparse) != nil {
			t.Error("exact synthetic reparse cleanup refused")
		}
	})
	if verifyFixtureInventory(root, append(append([]fixtureFile(nil), rows...), fixtureFile{"reparse.txt", int64(len(a)), fixtureDigest(a)})) {
		t.Fatal("reparse link accepted")
	}
	if os.Remove(reparse) != nil {
		t.Fatal("synthetic reparse cleanup refused")
	}
	reparseExists = false
	requireFixtureInventory(t, root, rows)
	foreign := filepath.Join(root, "foreign.txt")
	createFixtureFile(t, foreign, a, owner, true)
	if verifyFixtureInventory(root, append(append([]fixtureFile(nil), rows...), fixtureFile{"foreign.txt", int64(len(a)), fixtureDigest(a)})) {
		t.Fatal("foreign ACL accepted")
	}
	// No mutation by verifier; both original dummy files still exact.
	for p, want := range map[string][]byte{pa: a, pb: b} {
		got, e := os.ReadFile(p)
		if e != nil || string(got) != string(want) {
			t.Fatal("fixture input mutated")
		}
	}
	t.Log("TORI_WINDOWS_OWNERSHIP_OBSERVATION status=supported target=windows-x64 fixed_ntfs=true held_relative_ids=true protected_owner_acl=true exact_inventory_and_hash=true hardlink_denied=true reparse_denied=true foreign_acl_denied=true install_authorized=false package_ready=false release_ready=false")
}
