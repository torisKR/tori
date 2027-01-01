package payloadverify

import (
	"bytes"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"

	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

// Tiny synthetic executable headers only: no real binary, installer,
// third-party payload, runtime or native build tool is acquired or invoked.
func executableHeader(t *testing.T, target string) []byte {
	t.Helper()
	var b bytes.Buffer
	if target == "macos-arm64" {
		_ = binary.Write(&b, binary.LittleEndian, macho.FileHeader{Magic: macho.Magic64, Cpu: macho.CpuArm64, Type: macho.TypeExec})
		_ = binary.Write(&b, binary.LittleEndian, uint32(0))
	} else {
		dos := make([]byte, 64)
		copy(dos, "MZ")
		binary.LittleEndian.PutUint32(dos[60:], 64)
		b.Write(dos)
		b.WriteString("PE\x00\x00")
		opt := pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}
		h := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64,
			Characteristics: pe.IMAGE_FILE_EXECUTABLE_IMAGE, SizeOfOptionalHeader: uint16(binary.Size(opt))}
		_ = binary.Write(&b, binary.LittleEndian, h)
		_ = binary.Write(&b, binary.LittleEndian, opt)
	}
	return b.Bytes()
}

type fixture struct {
	req     Request
	backend backendReceipt
	native  NativeEvidence
	content map[string][]byte
}

func writeFile(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func evidence(role, p string, b []byte) FileEvidence {
	return FileEvidence{Role: role, Path: p, SHA256: sum(b), Size: int64(len(b)), Mode: "0600"}
}

func (f *fixture) writeNative(t *testing.T) {
	t.Helper()
	raw := marshal(t, f.native)
	f.req.NativeEvidenceSHA256 = sum(raw)
	writeFile(t, f.req.NativeEvidencePath, raw)
}

func (f *fixture) writeBackendRaw(t *testing.T, raw []byte) {
	t.Helper()
	f.req.BackendReceiptSHA256 = sum(raw)
	f.native.BackendReceiptSHA256 = f.req.BackendReceiptSHA256
	writeFile(t, f.req.BackendReceiptPath, raw)
	f.writeNative(t)
}

func sample(t *testing.T, target string) *fixture {
	t.Helper()
	d := t.TempDir()
	id, err := stageidentity.New(target, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{req: Request{Identity: id, SourceCommit: strings.Repeat("a", 40),
		PayloadRoot: filepath.Join(d, "payload"), BackendReceiptPath: filepath.Join(d, "backend-v2.json"), NativeEvidencePath: filepath.Join(d, "native.json")},
		content: map[string][]byte{}}
	if err := os.Mkdir(f.req.PayloadRoot, 0700); err != nil {
		t.Fatal(err)
	}
	b := executableHeader(t, target)
	ext := ""
	if target == "windows-x64" {
		ext = ".exe"
	}
	v := false
	f.backend = backendReceipt{
		SchemaVersion: 2, Status: "incomplete", ReleaseReady: &v, RuntimeVerified: &v, EmbeddedVersionVerified: &v,
		Target: target, Version: id.Version, SourceCommit: f.req.SourceCommit, Missing: append([]string(nil), partialMissing...),
		Receipts:          map[string]string{"go": strings.Repeat("b", 64), "node_input": strings.Repeat("c", 64)},
		DependencyClosure: json.RawMessage("null"),
	}
	f.backend.NodeInput.Version, f.backend.NodeInput.ABI = "24.24.0", 137
	f.backend.NodeInput.SourceCommit, f.backend.NodeInput.ArchiveSHA256 = strings.Repeat("d", 40), strings.Repeat("e", 64)
	nodeLicense := []byte("synthetic node license fixture\n")
	for _, row := range []FileEvidence{
		evidence("node-runtime", "bin/node"+ext, b),
		evidence("go-backend", "bin/tori-server"+ext, b),
		evidence("node-license", "licenses/node/LICENSE", nodeLicense),
	} {
		f.backend.Files = append(f.backend.Files, row)
		data := b
		if row.Role == "node-license" {
			data = nodeLicense
		}
		f.content[id.BackendDirectory+"/"+row.Path] = data
	}
	f.native = NativeEvidence{
		SchemaVersion: 1, Status: "private-inert-payload-inputs", Target: target, Version: id.Version, SourceCommit: f.req.SourceCommit,
	}
	add := func(role, p string, content []byte) {
		f.native.Files = append(f.native.Files, evidence(role, p, content))
		f.content[p] = content
	}
	add("desktop-executable", id.Executable, b)
	prefix := ""
	if target == "macos-arm64" {
		prefix = "Tori.app/Contents/Resources/"
		add("info-plist", "Tori.app/Contents/Info.plist", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Tori</string>
<key>CFBundleDisplayName</key><string>Tori</string>
<key>CFBundleIdentifier</key><string>com.toris.tori.native</string>
<key>CFBundleExecutable</key><string>Tori</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>0.1.0</string>
<key>CFBundleVersion</key><string>0.1.0</string>
</dict></plist>
`))
	}
	add("source-license", prefix+"LICENSE", []byte("synthetic source license fixture\n"))
	add("third-party-notices", prefix+"THIRD_PARTY_NOTICES.md", []byte("synthetic notices fixture\n"))
	add("sbom", prefix+"SBOM.json", []byte(`{"fixture":"synthetic only"}`))
	sort.Slice(f.native.Files, func(i, j int) bool { return f.native.Files[i].Path < f.native.Files[j].Path })
	paths := make([]string, 0, len(f.content))
	for p, data := range f.content {
		paths = append(paths, p)
		writeFile(t, filepath.Join(f.req.PayloadRoot, filepath.FromSlash(p)), data)
	}
	sort.Strings(paths)
	if target == "macos-arm64" {
		f.native.Ownership.InstallRoot = "~/Applications/Tori.app"
		f.native.Ownership.PreserveDataRoot = "~/Library/Application Support/Tori"
	} else {
		f.native.Ownership.InstallRoot = `%LOCALAPPDATA%\Programs\TorisKR\Tori`
		f.native.Ownership.PreserveDataRoot = `%APPDATA%\Tori`
	}
	for _, p := range paths {
		rel := strings.TrimPrefix(p, "Tori.app/")
		f.native.Ownership.OwnedFiles = append(f.native.Ownership.OwnedFiles, OwnedFile{p, rel})
		f.native.Ownership.UninstallOwnedLeaves = append(f.native.Ownership.UninstallOwnedLeaves, rel)
	}
	f.writeBackendRaw(t, marshal(t, f.backend))
	return f
}

func leafPath(f *fixture, p string) string {
	return filepath.Join(f.req.PayloadRoot, filepath.FromSlash(p))
}

func refused(t *testing.T, f *fixture) {
	t.Helper()
	r, err := Verify(f.req)
	if err == nil || r.PayloadVerified || r.PackageReady || r.ReleaseReady || r.RuntimeVerified || len(r.Files) > 0 {
		t.Fatalf("invalid native payload/evidence not refused: %+v, %v", r, err)
	}
}

func TestToriNativePayloadExactPartialReadOnly(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			f := sample(t, target)
			r, err := Verify(f.req)
			if err != nil {
				t.Fatal(err)
			}
			if !r.PayloadVerified || r.PackageReady || r.ReleaseReady || r.RuntimeVerified ||
				r.Target != target || len(r.Files) != len(f.content) ||
				!reflectOwnership(r.Ownership, f.native.Ownership) ||
				!bytes.Equal(marshal(t, r.MissingBackend), marshal(t, partialMissing)) {
				t.Fatalf("unexpected verification report: %+v", r)
			}
			for name, want := range f.content {
				p := leafPath(f, name)
				b, err := os.ReadFile(p)
				info, statErr := os.Lstat(p)
				if err != nil || statErr != nil || !bytes.Equal(b, want) || info.Mode() != 0600 {
					t.Fatalf("payload changed or executed: %s", name)
				}
			}
		})
	}
}

func reflectOwnership(a, b OwnershipPlan) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func TestToriNativePayloadRejectsEvidenceAndOwnership(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(*testing.T, *fixture)
	}{
		{"wrong independent backend hash", func(t *testing.T, f *fixture) { f.req.BackendReceiptSHA256 = strings.Repeat("1", 64) }},
		{"wrong independent native hash", func(t *testing.T, f *fixture) { f.req.NativeEvidenceSHA256 = strings.Repeat("1", 64) }},
		{"wrong source commit", func(t *testing.T, f *fixture) { f.req.SourceCommit = strings.Repeat("1", 40) }},
		{"unsupported native x86 mac", func(t *testing.T, f *fixture) { f.req.Identity, _ = stageidentity.New("macos-x86_64", "0.1.0") }},
		{"old stage dev version", func(t *testing.T, f *fixture) {
			f.backend.Version = "0.1.0-dev"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"old stage target", func(t *testing.T, f *fixture) {
			f.backend.Target = "linux-x64"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"complete backend claim", func(t *testing.T, f *fixture) {
			f.backend.Status = "complete"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"release-ready backend claim", func(t *testing.T, f *fixture) {
			yes := true
			f.backend.ReleaseReady = &yes
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"runtime-verified backend claim", func(t *testing.T, f *fixture) {
			yes := true
			f.backend.RuntimeVerified = &yes
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"missing embedded-version claim", func(t *testing.T, f *fixture) {
			f.backend.EmbeddedVersionVerified = nil
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"omitted backend missing roles", func(t *testing.T, f *fixture) { f.backend.Missing = nil; f.writeBackendRaw(t, marshal(t, f.backend)) }},
		{"dependency closure invented", func(t *testing.T, f *fixture) {
			f.backend.DependencyClosure = json.RawMessage(`{"resolution_complete":true}`)
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"backend old executable alias", func(t *testing.T, f *fixture) {
			f.backend.Files[1].Path = "bin/alma-server.exe"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"backend leaf traversal", func(t *testing.T, f *fixture) {
			f.backend.Files[1].Path = "bin/../Alma.exe"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"backend absolute path", func(t *testing.T, f *fixture) {
			f.backend.Files[1].Path = "/Alma.exe"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"backend executable mode", func(t *testing.T, f *fixture) {
			f.backend.Files[1].Mode = "0700"
			f.writeBackendRaw(t, marshal(t, f.backend))
		}},
		{"backend unknown key", func(t *testing.T, f *fixture) {
			f.writeBackendRaw(t, bytes.Replace(marshal(t, f.backend), []byte(`"runtime_verified":false`), []byte(`"runtime_verified":false,"remove":"Alma"`), 1))
		}},
		{"backend duplicate key", func(t *testing.T, f *fixture) {
			f.writeBackendRaw(t, bytes.Replace(marshal(t, f.backend), []byte(`"runtime_verified":false`), []byte(`"runtime_verified":true,"runtime_verified":false`), 1))
		}},
		{"native missing license/notice/SBOM", func(t *testing.T, f *fixture) {
			f.native.Files = f.native.Files[:len(f.native.Files)-1]
			f.writeNative(t)
		}},
		{"native unknown role/leaf", func(t *testing.T, f *fixture) {
			f.native.Files[0].Role = ""
			f.native.Files[0].Path = "Unknown"
			f.writeNative(t)
		}},
		{"native installer ready", func(t *testing.T, f *fixture) { f.native.ReleaseReady = true; f.writeNative(t) }},
		{"native legacy install", func(t *testing.T, f *fixture) {
			f.native.Ownership.InstallRoot = `%LOCALAPPDATA%\Programs\Alma`
			f.writeNative(t)
		}},
		{"native wrong data root", func(t *testing.T, f *fixture) {
			f.native.Ownership.PreserveDataRoot = `%APPDATA%\alma`
			f.writeNative(t)
		}},
		{"remove absolute previous install", func(t *testing.T, f *fixture) {
			f.native.Ownership.UninstallOwnedLeaves[0] = `C:\Program Files\Alma`
			f.writeNative(t)
		}},
		{"remove directory recursively", func(t *testing.T, f *fixture) { f.native.Ownership.RemoveDirectories = true; f.writeNative(t) }},
		{"remove prior install", func(t *testing.T, f *fixture) { f.native.Ownership.RemovePriorInstall = true; f.writeNative(t) }},
		{"remove user data", func(t *testing.T, f *fixture) { f.native.Ownership.RemoveUserData = true; f.writeNative(t) }},
		{"enable updater", func(t *testing.T, f *fixture) { f.native.Ownership.UpdateEnabled = true; f.writeNative(t) }},
		{"enable installer", func(t *testing.T, f *fixture) { f.native.Ownership.InstallEnabled = true; f.writeNative(t) }},
		{"enable uninstaller", func(t *testing.T, f *fixture) { f.native.Ownership.UninstallEnabled = true; f.writeNative(t) }},
		{"unexpected owned traversal", func(t *testing.T, f *fixture) {
			f.native.Ownership.OwnedFiles[0].InstallRelative = "../Alma"
			f.writeNative(t)
		}},
		{"extra uninstall leaf", func(t *testing.T, f *fixture) {
			f.native.Ownership.UninstallOwnedLeaves = append(f.native.Ownership.UninstallOwnedLeaves, "Alma.exe")
			f.writeNative(t)
		}},
		{"unknown uninstall command", func(t *testing.T, f *fixture) {
			raw := bytes.Replace(marshal(t, f.native), []byte(`"remove_prior_install":false`), []byte(`"remove_prior_install":false,"remove_cmd":"Alma"`), 1)
			f.req.NativeEvidenceSHA256 = sum(raw)
			writeFile(t, f.req.NativeEvidencePath, raw)
		}},
		{"omitted native flag", func(t *testing.T, f *fixture) {
			raw := bytes.Replace(marshal(t, f.native), []byte(`"remove_user_data":false`), []byte(`"remove_user_data":null`), 1)
			f.req.NativeEvidenceSHA256 = sum(raw)
			writeFile(t, f.req.NativeEvidencePath, raw)
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := sample(t, "windows-x64")
			row.change(t, f)
			refused(t, f)
		})
	}
}

func TestToriNativePayloadRejectsFilesystemAliasesAndUnknowns(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(*testing.T, *fixture) error
	}{
		{"extra Alma.exe", func(t *testing.T, f *fixture) error {
			return os.WriteFile(leafPath(f, "Alma.exe"), []byte("synthetic"), 0600)
		}},
		{"extra dir", func(t *testing.T, f *fixture) error { return os.Mkdir(leafPath(f, "Alma"), 0700) }},
		{"case-aliased exe", func(t *testing.T, f *fixture) error {
			return os.Rename(leafPath(f, "Tori.exe"), leafPath(f, "tori.exe"))
		}},
		{"wrong private mode", func(t *testing.T, f *fixture) error { return os.Chmod(leafPath(f, "Tori.exe"), 0700) }},
		{"wrong root mode", func(t *testing.T, f *fixture) error { return os.Chmod(f.req.PayloadRoot, 0755) }},
		{"payload hash mismatch", func(t *testing.T, f *fixture) error {
			b := append([]byte(nil), f.content["Tori.exe"]...)
			b[len(b)-1] ^= 1
			return os.WriteFile(leafPath(f, "Tori.exe"), b, 0600)
		}},
		{"missing node runtime", func(t *testing.T, f *fixture) error { return os.Remove(leafPath(f, "tori-server/bin/node.exe")) }},
		{"symlink executable", func(t *testing.T, f *fixture) error {
			p := leafPath(f, "Tori.exe")
			if err := os.Remove(p); err != nil {
				return err
			}
			return os.Symlink(f.req.NativeEvidencePath, p)
		}},
		{"hardlink executable", func(t *testing.T, f *fixture) error {
			return os.Link(leafPath(f, "Tori.exe"), filepath.Join(filepath.Dir(f.req.PayloadRoot), "outside"))
		}},
		{"symlink backend ancestor", func(t *testing.T, f *fixture) error {
			p := leafPath(f, "tori-server")
			old := filepath.Join(filepath.Dir(f.req.PayloadRoot), "backend")
			if err := os.Rename(p, old); err != nil {
				return err
			}
			return os.Symlink(old, p)
		}},
		{"symlink payload root", func(t *testing.T, f *fixture) error {
			alias := filepath.Join(filepath.Dir(f.req.PayloadRoot), "alias")
			if err := os.Symlink(f.req.PayloadRoot, alias); err != nil {
				return err
			}
			f.req.PayloadRoot = alias
			return nil
		}},
		{"absolute lexical alias", func(t *testing.T, f *fixture) error { f.req.PayloadRoot += "/../payload"; return nil }},
		{"FIFO leaf", func(t *testing.T, f *fixture) error {
			p := leafPath(f, "Tori.exe")
			if err := os.Remove(p); err != nil {
				return err
			}
			return syscall.Mkfifo(p, 0600)
		}},
		{"receipt inside root", func(t *testing.T, f *fixture) error {
			p := leafPath(f, "backend.json")
			if err := os.Rename(f.req.BackendReceiptPath, p); err != nil {
				return err
			}
			f.req.BackendReceiptPath = p
			return nil
		}},
		{"hardlink receipt", func(t *testing.T, f *fixture) error {
			return os.Link(f.req.NativeEvidencePath, filepath.Join(filepath.Dir(f.req.PayloadRoot), "alias"))
		}},
		{"symlink receipt", func(t *testing.T, f *fixture) error {
			p := f.req.NativeEvidencePath + ".alias"
			if err := os.Symlink(f.req.NativeEvidencePath, p); err != nil {
				return err
			}
			f.req.NativeEvidencePath = p
			return nil
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := sample(t, "windows-x64")
			if err := row.change(t, f); err != nil {
				t.Fatal(err)
			}
			refused(t, f)
		})
	}
}

func TestToriNativePayloadChecksContentEvenWithMatchingDigest(t *testing.T) {
	for _, row := range []struct {
		target, name, p string
		data            func(*fixture) []byte
	}{
		{"windows-x64", "wrong desktop header", "Tori.exe", func(f *fixture) []byte { return []byte("synthetic wrong header") }},
		{"windows-x64", "non-JSON SBOM", "SBOM.json", func(f *fixture) []byte { return []byte("not json") }},
		{"windows-x64", "duplicate SBOM key", "SBOM.json", func(f *fixture) []byte { return []byte(`{"a":1,"a":2}`) }},
		{"windows-x64", "binary notice", "THIRD_PARTY_NOTICES.md", func(f *fixture) []byte { return []byte{0, 0xff} }},
		{"macos-arm64", "old Info.plist identity", "Tori.app/Contents/Info.plist", func(f *fixture) []byte {
			return bytes.Replace(f.content["Tori.app/Contents/Info.plist"], []byte("com.toris.tori.native"), []byte("com.yetone.alma"), 1)
		}},
		{"macos-arm64", "extra URL registration", "Tori.app/Contents/Info.plist", func(f *fixture) []byte {
			return bytes.Replace(f.content["Tori.app/Contents/Info.plist"], []byte("</dict>"), []byte("<key>CFBundleURLTypes</key><string>alma</string></dict>"), 1)
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := sample(t, row.target)
			data := row.data(f)
			for i, r := range f.native.Files {
				if r.Path == row.p {
					f.native.Files[i] = evidence(r.Role, r.Path, data)
				}
			}
			writeFile(t, leafPath(f, row.p), data)
			f.writeNative(t)
			refused(t, f)
		})
	}
}

func TestToriNativePayloadRejectsBackendHeaderEvenWithMatchingReceipt(t *testing.T) {
	for _, role := range []string{"go-backend", "node-runtime"} {
		t.Run(role, func(t *testing.T) {
			f := sample(t, "windows-x64")
			for i, row := range f.backend.Files {
				if row.Role == role {
					// A wrong-target but otherwise plausible synthetic
					// Mach-O header and exact matching receipt digest.
					bad := executableHeader(t, "macos-arm64")
					f.backend.Files[i] = evidence(row.Role, row.Path, bad)
					writeFile(t, leafPath(f, f.req.Identity.BackendDirectory+"/"+row.Path), bad)
				}
			}
			f.writeBackendRaw(t, marshal(t, f.backend))
			refused(t, f)
		})
	}
}

func TestToriNativePayloadRefusesMalformedHeaderBounds(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			f := sample(t, target)
			p := f.req.Identity.Executable
			b := append([]byte(nil), f.content[p]...)
			if target == "macos-arm64" {
				binary.LittleEndian.PutUint32(b[20:24], 0xffffffff)
			} else {
				binary.LittleEndian.PutUint16(b[64+20:64+22], 0xffff)
			}
			for i, row := range f.native.Files {
				if row.Path == p {
					f.native.Files[i] = evidence(row.Role, p, b)
				}
			}
			writeFile(t, leafPath(f, p), b)
			f.writeNative(t)
			refused(t, f)
		})
	}
}
