//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
)

func fixtureHash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func fixtureWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func fakeHeader(target string) []byte {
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
		h := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, Characteristics: pe.IMAGE_FILE_EXECUTABLE_IMAGE, SizeOfOptionalHeader: uint16(binary.Size(opt))}
		_ = binary.Write(&b, binary.LittleEndian, h)
		_ = binary.Write(&b, binary.LittleEndian, opt)
	}
	return b.Bytes()
}
func exactFixture(t *testing.T, target string) (payloadverify.Request, payloadverify.Report, map[string][]byte, string) {
	t.Helper()
	q, r := reportFor(t, target)
	d := t.TempDir()
	q.PayloadRoot = filepath.Join(d, "payload")
	q.BackendReceiptPath = filepath.Join(d, "backend.json")
	q.NativeEvidencePath = filepath.Join(d, "native.json")
	scratch := t.TempDir()
	if e := os.Chmod(scratch, 0700); e != nil {
		t.Fatal(e)
	}
	content := map[string][]byte{}
	byRole := map[string]payloadverify.FileEvidence{}
	for i, f := range r.Files {
		data := []byte("synthetic fixture " + f.Role)
		switch f.Role {
		case "desktop-executable", "go-backend", "node-runtime":
			data = fakeHeader(target)
		case "sbom":
			data = []byte("{\"fixture\":\"synthetic only\"}")
		case "info-plist":
			data = []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict><key>CFBundleName</key><string>Tori</string><key>CFBundleDisplayName</key><string>Tori</string><key>CFBundleIdentifier</key><string>com.toris.tori.native</string><key>CFBundleExecutable</key><string>Tori</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>0.1.0</string><key>CFBundleVersion</key><string>0.1.0</string></dict></plist>")
		}
		f.Size = int64(len(data))
		f.SHA256 = fixtureHash(data)
		r.Files[i] = f
		byRole[f.Role] = f
		content[f.Path] = data
		fixtureWrite(t, filepath.Join(q.PayloadRoot, f.Path), data)
	}
	var back, native []payloadverify.FileEvidence
	for _, role := range []string{"node-runtime", "go-backend", "node-license"} {
		f := byRole[role]
		f.Path = strings.TrimPrefix(f.Path, q.Identity.BackendDirectory+"/")
		back = append(back, f)
	}
	for _, f := range r.Files {
		if !strings.HasPrefix(f.Path, q.Identity.BackendDirectory+"/") {
			native = append(native, f)
		}
	}
	backend := map[string]any{"schema_version": 2, "status": "incomplete", "release_ready": false, "runtime_verified": false, "embedded_version_verified": false, "target": target, "version": q.Identity.Version, "source_commit": q.SourceCommit, "files": back, "missing": r.MissingBackend, "receipts": map[string]string{"go": strings.Repeat("b", 64), "node_input": strings.Repeat("c", 64)}, "node_input": map[string]any{"node_version": "24.24.0", "declared_node_module_abi": 137, "node_source_commit": strings.Repeat("d", 40), "node_archive_sha256": strings.Repeat("e", 64)}, "dependency_closure": nil}
	raw, e := json.Marshal(backend)
	if e != nil {
		t.Fatal(e)
	}
	q.BackendReceiptSHA256 = fixtureHash(raw)
	fixtureWrite(t, q.BackendReceiptPath, raw)
	nr := payloadverify.NativeEvidence{SchemaVersion: 1, Status: "private-inert-payload-inputs", Target: target, Version: q.Identity.Version, SourceCommit: q.SourceCommit, BackendReceiptSHA256: q.BackendReceiptSHA256, Files: native, Ownership: r.Ownership}
	raw, e = json.Marshal(nr)
	if e != nil {
		t.Fatal(e)
	}
	q.NativeEvidenceSHA256 = fixtureHash(raw)
	fixtureWrite(t, q.NativeEvidencePath, raw)
	verified, e := payloadverify.Verify(q)
	if e != nil {
		t.Fatal(e)
	}
	return q, verified, content, scratch
}
func checkInert(t *testing.T, root string, content map[string][]byte) {
	t.Helper()
	for p, want := range content {
		b, e := os.ReadFile(filepath.Join(root, p))
		if e != nil || !bytes.Equal(b, want) {
			t.Fatal("copy/source bytes differ", p, e)
		}
		i, e := os.Lstat(filepath.Join(root, p))
		if e != nil || i.Mode() != 0600 {
			t.Fatal("non-inert file", p, e)
		}
	}
}
func TestToriNativeRecipeActualPartialVerificationAndCopy(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			q, r, content, scratch := exactFixture(t, target)
			var stdout bytes.Buffer
			args := []string{"plan", "--target", target, "--version", "0.1.0", "--build-version", "0.1.0-preview.g" + commit, "--source-commit", commit, "--payload-root", q.PayloadRoot, "--backend-receipt", q.BackendReceiptPath, "--backend-sha256", q.BackendReceiptSHA256, "--native-evidence", q.NativeEvidencePath, "--native-sha256", q.NativeEvidenceSHA256}
			if e := run(args, &stdout); e != nil {
				t.Fatal(e)
			}
			var p recipe
			if e := json.Unmarshal(stdout.Bytes(), &p); e != nil || p.BuildAuthorized || p.ReleaseReady || p.OutputCreated || p.Status != "blocked-incomplete-native-recipe" {
				t.Fatal("bad CLI plan", e)
			}
			checkInert(t, q.PayloadRoot, content)
			// Public build path cannot stage even with complete-looking arguments.
			stdout.Reset()
			if e := run([]string{"build", "--target", target, "--output", scratch}, &stdout); e != errPreview || stdout.Len() != 0 {
				t.Fatal("build refusal absent")
			}
			entries, e := os.ReadDir(scratch)
			if e != nil || len(entries) != 0 {
				t.Fatal("preview created output")
			}
			observed, e := assembleInert(q, "0.1.0", scratch)
			if e != nil || !reflect.DeepEqual(observed, r) {
				t.Fatalf("copy verification mismatch %v", e)
			}
			checkInert(t, filepath.Join(scratch, "payload"), content)
			checkInert(t, q.PayloadRoot, content)
			if _, e := assembleInert(q, "0.1.0", scratch); e == nil {
				t.Fatal("overwrote existing payload")
			}
			checkInert(t, filepath.Join(scratch, "payload"), content)
		})
	}
}
func TestToriNativeRecipeAssemblyRefusesUnsafeInputs(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		for _, caseName := range []string{"tamper", "unknown input", "source-link", "source-hardlink", "output-link", "output-hardlink", "parent-link", "world-writable parent", "overlap", "wrong build version", "wrong receipt"} {
			t.Run(target+"/"+caseName, func(t *testing.T) {
				q, _, content, scratch := exactFixture(t, target)
				origScratch := scratch
				exe := filepath.Join(q.PayloadRoot, q.Identity.Executable)
				switch caseName {
				case "tamper":
					fixtureWrite(t, exe, []byte("changed"))
				case "unknown input":
					fixtureWrite(t, filepath.Join(q.PayloadRoot, "unknown"), []byte("unreviewed"))
				case "source-link":
					p := filepath.Join(t.TempDir(), "external")
					fixtureWrite(t, p, content[q.Identity.Executable])
					if e := os.Remove(exe); e != nil {
						t.Fatal(e)
					}
					if e := os.Symlink(p, exe); e != nil {
						t.Fatal(e)
					}
				case "source-hardlink":
					if e := os.Link(exe, filepath.Join(t.TempDir(), "alias")); e != nil {
						t.Fatal(e)
					}
				case "output-link":
					if e := os.Symlink(q.PayloadRoot, filepath.Join(scratch, "payload")); e != nil {
						t.Fatal(e)
					}
				case "output-hardlink":
					if e := os.Link(exe, filepath.Join(scratch, "payload")); e != nil {
						t.Fatal(e)
					}
				case "parent-link":
					p := filepath.Join(t.TempDir(), "alias")
					if e := os.Symlink(scratch, p); e != nil {
						t.Fatal(e)
					}
					scratch = p
				case "world-writable parent":
					if e := os.Chmod(scratch, 0777); e != nil {
						t.Fatal(e)
					}
				case "overlap":
					scratch = filepath.Dir(q.PayloadRoot)
				case "wrong receipt":
					q.NativeEvidenceSHA256 = strings.Repeat("f", 64)
				}
				version := "0.1.0"
				if caseName == "wrong build version" {
					version = "0.1.1"
				}
				if _, e := assembleInert(q, version, scratch); e == nil {
					t.Fatal("unsafe input accepted")
				}
				if caseName != "output-link" && caseName != "output-hardlink" {
					entries, e := os.ReadDir(origScratch)
					if e != nil || len(entries) != 0 {
						t.Fatalf("failure wrote output: %v", e)
					}
				}
			})
		}
	}
}
