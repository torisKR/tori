//go:build linux

package payloadverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

type snapshot struct {
	dev, ino uint64
	uid      uint32
	nlink    uint64
	mode     os.FileMode
	size     int64
	mtime    syscall.Timespec
	ctime    syscall.Timespec
}

func statSnapshot(info os.FileInfo) (snapshot, bool) {
	if info == nil {
		return snapshot{}, false
	}
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return snapshot{}, false
	}
	return snapshot{dev: s.Dev, ino: s.Ino, uid: s.Uid, nlink: uint64(s.Nlink), mode: info.Mode(), size: info.Size(), mtime: s.Mtim, ctime: s.Ctim}, true
}

func privateDirectory(info os.FileInfo) bool {
	s, ok := statSnapshot(info)
	return ok && s.uid == uint32(os.Geteuid()) && info.IsDir() && s.mode == os.ModeDir|0700
}

// The immediate containing directory of each input must be controlled by
// the effective user, not replaceable by a group/other writable parent.
func ownerControlledDirectory(info os.FileInfo) bool {
	s, ok := statSnapshot(info)
	return ok && info.IsDir() && s.uid == uint32(os.Geteuid()) && s.mode.Perm()&0o022 == 0
}

func privateFile(info os.FileInfo, bound int64) bool {
	s, ok := statSnapshot(info)
	return ok && s.uid == uint32(os.Geteuid()) && s.nlink == 1 && s.mode == 0600 && s.size > 0 && s.size <= bound
}

func same(before, after os.FileInfo) bool {
	a, okA := statSnapshot(before)
	b, okB := statSnapshot(after)
	return okA && okB && a == b
}

// Explicit stable owner-controlled Linux roots only. No implicit user home,
// PATH, installer destination or environment-resolved path is ever read.
func canonicalAbsolute(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && !strings.HasPrefix(p, "//") && p != "/"
}

func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func exactPath(p string) bool {
	if !canonicalAbsolute(p) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(p)
	return err == nil && resolved == p
}

// Read out-of-stage independently pinned receipt data, never a link or
// special file. Root-relative O_NOFOLLOW and snapshots bind the read; this
// assumes a stable owner-controlled input, not a hostile same-user writer.
func readReceipt(p string, expected string) ([]byte, os.FileInfo, error) {
	if !exactPath(p) {
		return nil, nil, errors.New("receipt path is aliased or inaccessible")
	}
	parent, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return nil, nil, errors.New("receipt parent unreadable")
	}
	defer parent.Close()
	parentInfo, err := parent.Lstat(".")
	if err != nil || !ownerControlledDirectory(parentInfo) {
		return nil, nil, errors.New("receipt parent is not owner-controlled")
	}
	name := filepath.Base(p)
	before, err := parent.Lstat(name)
	if err != nil || !privateFile(before, maxReceipt) {
		return nil, nil, errors.New("receipt requires a private single-link regular file")
	}
	f, err := parent.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, errors.New("receipt unreadable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !same(before, opened) {
		return nil, nil, errors.New("receipt changed on open")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxReceipt+1))
	after, e1 := f.Stat()
	current, e2 := parent.Lstat(name)
	if err != nil || e1 != nil || e2 != nil || int64(len(raw)) != before.Size() || !same(before, after) || !same(before, current) || sum(raw) != expected {
		return nil, nil, errors.New("receipt bytes or snapshot differ from independently pinned evidence")
	}
	// Parent identity and mode are part of the same stable snapshot.
	parentAfter, e3 := parent.Lstat(".")
	parentPathInfo, e4 := os.Lstat(filepath.Dir(p))
	if e3 != nil || e4 != nil || !exactPath(filepath.Dir(p)) || !same(parentInfo, parentAfter) || !same(parentInfo, parentPathInfo) {
		return nil, nil, errors.New("receipt parent changed during verification")
	}
	return raw, before, nil
}

func exactInventory(root *os.Root, files []FileEvidence) (map[string]os.FileInfo, error) {
	children := map[string][]string{".": {}}
	leaf := map[string]FileEvidence{}
	for _, row := range files {
		leaf[row.Path] = row
		for current := row.Path; current != "."; current = path.Dir(current) {
			parent, name := path.Dir(current), path.Base(current)
			if !slices.Contains(children[parent], name) {
				children[parent] = append(children[parent], name)
			}
		}
	}
	all := map[string]os.FileInfo{}
	for dir, names := range children {
		info, err := root.Lstat(dir)
		if err != nil || !privateDirectory(info) {
			return nil, errors.New("payload directory missing, linked or not owner-private")
		}
		all[dir] = info
		f, err := root.OpenFile(dir, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return nil, errors.New("payload directory unreadable")
		}
		opened, e1 := f.Stat()
		entries, e2 := f.ReadDir(len(names) + 1)
		after, e3 := f.Stat()
		f.Close()
		if e1 != nil || !same(info, opened) || (e2 != nil && e2 != io.EOF) || e3 != nil || !same(info, after) || len(entries) != len(names) {
			return nil, errors.New("payload directory changed or unexpected/missing entry")
		}
		for _, entry := range entries {
			if !slices.Contains(names, entry.Name()) {
				return nil, errors.New("unknown or case-aliased payload entry")
			}
		}
	}
	for name, row := range leaf {
		info, err := root.Lstat(name)
		if err != nil || !privateFile(info, maxFile) || info.Size() != row.Size {
			return nil, errors.New("payload leaf missing, linked, non-private, nonregular or wrong size")
		}
		all[name] = info
	}
	// The private stage must stay on one device with no repeated inodes.
	// This is not a mount/reparse-point attestation for an actual installer.
	rootStat, ok := statSnapshot(all["."])
	if !ok {
		return nil, errors.New("payload root identity unavailable")
	}
	inodes := map[uint64]bool{}
	for _, info := range all {
		s, ok := statSnapshot(info)
		if !ok || s.dev != rootStat.dev || inodes[s.ino] {
			return nil, errors.New("payload device or inode alias")
		}
		inodes[s.ino] = true
	}
	return all, nil
}

// Only bounded Mach-O and PE headers, as the stage-v2 checks. Do not
// parse arbitrary symbols/sections or infer signing, build identity or ABI.
func checkExecutable(f *os.File, id stageidentity.Identity) error {
	var h [64]byte
	info, err := f.Stat()
	if err != nil {
		return errors.New("payload executable size unavailable")
	}
	n, _ := f.ReadAt(h[:], 0)
	switch id.Target {
	case "macos-arm64":
		if n >= 32 && bytes.Equal(h[:4], []byte{0xcf, 0xfa, 0xed, 0xfe}) &&
			binary.LittleEndian.Uint32(h[4:8]) == 0x0100000c &&
			binary.LittleEndian.Uint32(h[12:16]) == 2 &&
			int64(binary.LittleEndian.Uint32(h[20:24])) <= info.Size()-32 &&
			binary.LittleEndian.Uint32(h[16:20]) <= binary.LittleEndian.Uint32(h[20:24])/8 {
			return nil
		}
	case "windows-x64":
		if n != len(h) || !bytes.Equal(h[:2], []byte("MZ")) {
			break
		}
		off := int64(binary.LittleEndian.Uint32(h[60:64]))
		var p [26]byte
		if off < 64 || off > 1024*1024 {
			break
		}
		if n, err := f.ReadAt(p[:], off); err != nil || n != len(p) {
			break
		}
		characteristics := binary.LittleEndian.Uint16(p[22:24])
		optionalSize := int64(binary.LittleEndian.Uint16(p[20:22]))
		if bytes.Equal(p[:4], []byte("PE\x00\x00")) &&
			binary.LittleEndian.Uint16(p[4:6]) == 0x8664 &&
			optionalSize >= 112 && off+24+optionalSize <= info.Size() &&
			binary.LittleEndian.Uint16(p[24:26]) == 0x20b &&
			characteristics&0x0002 != 0 && characteristics&0x2000 == 0 {
			return nil
		}
	}
	return errors.New("payload executable header does not match exact native target")
}

func nextXML(d *xml.Decoder) (xml.Token, error) {
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		// XML layout whitespace is only U+0020, TAB, CR and LF. Unicode
		// TrimSpace would silently ignore non-XML text such as NBSP.
		if ch, ok := t.(xml.CharData); ok && len(bytes.Trim(ch, " \t\r\n")) == 0 {
			continue
		}
		return t, nil
	}
}

func startXML(d *xml.Decoder, name string, attr ...xml.Attr) error {
	t, err := nextXML(d)
	s, ok := t.(xml.StartElement)
	if err != nil || !ok || s.Name.Space != "" || s.Name.Local != name || !slices.Equal(s.Attr, attr) {
		return errors.New("unexpected plist element")
	}
	return nil
}

func endXML(d *xml.Decoder, name string) error {
	t, err := nextXML(d)
	e, ok := t.(xml.EndElement)
	if err != nil || !ok || e.Name.Space != "" || e.Name.Local != name {
		return errors.New("unexpected plist end")
	}
	return nil
}

func valueXML(d *xml.Decoder, name string) (string, error) {
	if err := startXML(d, name); err != nil {
		return "", err
	}
	t, err := d.Token()
	ch, ok := t.(xml.CharData)
	if err != nil || !ok {
		return "", errors.New("plist key/value must be text")
	}
	value := string(ch)
	// This is literal value content, not inter-element layout; skipping
	// whitespace here would accept an extra CDATA text node in a key/value.
	t, err = d.Token()
	end, ok := t.(xml.EndElement)
	if err != nil || !ok || end.Name.Space != "" || end.Name.Local != name {
		return "", errors.New("plist key/value must be exactly one text node")
	}
	return value, nil
}

// Only the reviewed identity-only plist, not a general/native plist parser.
// No URL registrations, entitlement, updater, permission or helper config.
func checkPlist(raw []byte, id stageidentity.Identity) error {
	d := xml.NewDecoder(bytes.NewReader(raw))
	header, err := nextXML(d)
	h, ok := header.(xml.ProcInst)
	if err != nil || !ok || h.Target != "xml" || string(h.Inst) != `version="1.0" encoding="UTF-8"` {
		return errors.New("expected reviewed identity plist XML header")
	}
	if err := startXML(d, "plist", xml.Attr{Name: xml.Name{Local: "version"}, Value: "1.0"}); err != nil {
		return err
	}
	if err := startXML(d, "dict"); err != nil {
		return err
	}
	want := map[string]string{
		"CFBundleName": id.Name, "CFBundleDisplayName": id.Name, "CFBundleIdentifier": id.Identifier,
		"CFBundleExecutable": path.Base(id.Executable), "CFBundlePackageType": "APPL",
		"CFBundleShortVersionString": id.Version, "CFBundleVersion": id.Version,
	}
	for len(want) > 0 {
		k, err := valueXML(d, "key")
		if err != nil {
			return err
		}
		v, err := valueXML(d, "string")
		w, found := want[k]
		if err != nil || !found || v != w {
			return errors.New("unreviewed or mismatched plist identity")
		}
		delete(want, k)
	}
	if err := endXML(d, "dict"); err != nil {
		return err
	}
	if err := endXML(d, "plist"); err != nil {
		return err
	}
	if _, err := nextXML(d); err != io.EOF {
		return errors.New("trailing plist configuration")
	}
	return nil
}

func checkLeaf(root *os.Root, row FileEvidence, before os.FileInfo, id stageidentity.Identity) error {
	f, err := root.OpenFile(row.Path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return errors.New("payload leaf unreadable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !same(before, opened) {
		return errors.New("payload leaf changed on open")
	}
	h := sha256.New()
	isExecutable := row.Role == "desktop-executable" || row.Role == "go-backend" || row.Role == "node-runtime"
	var text bytes.Buffer
	var writer io.Writer = h
	if !isExecutable {
		if row.Size > maxText {
			return errors.New("text payload exceeds bound")
		}
		writer = io.MultiWriter(h, &text)
	}
	n, err := io.Copy(writer, io.LimitReader(f, row.Size+1))
	if err != nil || n != row.Size || hex.EncodeToString(h.Sum(nil)) != row.SHA256 {
		return errors.New("payload leaf hash or size mismatch")
	}
	if isExecutable {
		if err := checkExecutable(f, id); err != nil {
			return err
		}
	} else {
		raw := text.Bytes()
		if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) || len(bytes.TrimSpace(raw)) == 0 {
			return errors.New("notice/license/SBOM/plist must be nonempty UTF-8 text")
		}
		switch row.Role {
		case "info-plist":
			if err := checkPlist(raw, id); err != nil {
				return err
			}
		case "sbom":
			var obj map[string]json.RawMessage
			if noDuplicates(raw) != nil || json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
				return errors.New("SBOM must be a nonempty bounded JSON object")
			}
		}
	}
	after, e1 := f.Stat()
	current, e2 := root.Lstat(row.Path)
	if e1 != nil || e2 != nil || !same(before, after) || !same(before, current) {
		return errors.New("payload leaf changed during inspection")
	}
	return nil
}

// Verify binds exact independently reviewed receipt bytes to a private inert
// target-native payload directory. It never creates, writes, copies, chmods,
// installs, runs or removes anything, and every release/runtime flag stays
// false. Linux-only inspection is not native macOS/Windows validation.
func Verify(req Request) (Report, error) {
	var none Report
	if err := validateRequest(req); err != nil {
		return none, err
	}
	for _, p := range []string{req.PayloadRoot, req.BackendReceiptPath, req.NativeEvidencePath} {
		if !canonicalAbsolute(p) {
			return none, errors.New("explicit canonical absolute input paths required")
		}
	}
	paths := []string{req.PayloadRoot, req.BackendReceiptPath, req.NativeEvidencePath}
	for i := range paths {
		for j := i + 1; j < len(paths); j++ {
			if within(paths[i], paths[j]) || within(paths[j], paths[i]) {
				return none, errors.New("payload and receipt paths must be disjoint")
			}
		}
	}
	backend, bInfo, err := readReceipt(req.BackendReceiptPath, req.BackendReceiptSHA256)
	if err != nil {
		return none, err
	}
	native, nInfo, err := readReceipt(req.NativeEvidencePath, req.NativeEvidenceSHA256)
	if err != nil {
		return none, err
	}
	out, err := plan(req, backend, native)
	if err != nil {
		return none, err
	}
	if !exactPath(req.PayloadRoot) {
		return none, errors.New("payload root aliased or inaccessible")
	}
	// Bind the root through the same owner-controlled immediate parent
	// boundary as receipts, and keep both descriptors throughout inspection.
	parentPath, name := filepath.Dir(req.PayloadRoot), filepath.Base(req.PayloadRoot)
	if !exactPath(parentPath) {
		return none, errors.New("payload parent path is aliased or inaccessible")
	}
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		return none, errors.New("payload parent unreadable")
	}
	defer parent.Close()
	parentBefore, err := parent.Lstat(".")
	if err != nil || !ownerControlledDirectory(parentBefore) {
		return none, errors.New("payload parent is not owner-controlled")
	}
	rootBefore, err := parent.Lstat(name)
	if err != nil || !privateDirectory(rootBefore) {
		return none, errors.New("payload root is not owner-private")
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return none, errors.New("payload root unreadable")
	}
	defer root.Close()
	before, err := exactInventory(root, out.Files)
	if err != nil {
		return none, err
	}
	if !same(rootBefore, before["."]) {
		return none, errors.New("payload root changed on open")
	}
	for _, row := range out.Files {
		if err := checkLeaf(root, row, before[row.Path], req.Identity); err != nil {
			return none, err
		}
	}
	after, err := exactInventory(root, out.Files)
	if err != nil || len(before) != len(after) {
		return none, errors.New("payload inventory changed")
	}
	for name, info := range before {
		if !same(info, after[name]) {
			return none, errors.New("payload changed after verification")
		}
	}
	for _, x := range []struct {
		p    string
		info os.FileInfo
	}{{req.PayloadRoot, before["."]}, {req.BackendReceiptPath, bInfo}, {req.NativeEvidencePath, nInfo}} {
		info, err := os.Lstat(x.p)
		if err != nil || !exactPath(x.p) || !same(x.info, info) {
			return none, errors.New("explicit input path changed during verification")
		}
	}
	parentAfter, e1 := parent.Lstat(".")
	rootAfter, e2 := parent.Lstat(name)
	absoluteParent, e3 := os.Lstat(parentPath)
	if e1 != nil || e2 != nil || e3 != nil || !same(parentBefore, parentAfter) || !same(parentBefore, absoluteParent) || !exactPath(parentPath) || !same(rootBefore, rootAfter) {
		return none, errors.New("payload parent/root changed during verification")
	}
	out.PayloadVerified = true
	return out, nil
}
