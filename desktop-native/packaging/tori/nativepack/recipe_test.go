package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/yetone/alma/desktop-native/packaging/tori/payloadverify"
	"github.com/yetone/alma/desktop-native/packaging/tori/stageidentity"
)

const commit = "1234567890abcdef1234567890abcdef12345678"
const tree = "abcdef1234567890abcdef1234567890abcdef12"

func d(ch string) string { return strings.Repeat(ch, 64) }
func reqFor(t *testing.T, target string) payloadverify.Request {
	t.Helper()
	id, err := stageidentity.New(target, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	return payloadverify.Request{Identity: id, SourceCommit: commit, BackendReceiptSHA256: d("a"), NativeEvidenceSHA256: d("b")}
}
func reportFor(t *testing.T, target string) (payloadverify.Request, payloadverify.Report) {
	t.Helper()
	q := reqFor(t, target)
	files := []payloadverify.FileEvidence{
		{Role: "desktop-executable", Path: q.Identity.Executable, SHA256: d("c"), Size: 16, Mode: "0600"},
	}
	ext, prefix := "", ""
	if q.Identity.MacOS != nil {
		prefix = "Tori.app/Contents/Resources/"
		files = append(files, payloadverify.FileEvidence{Role: "info-plist", Path: q.Identity.MacOS.InfoPlistPath, SHA256: d("d"), Size: 12, Mode: "0600"})
	} else {
		ext = ".exe"
	}
	for _, x := range [][2]string{{"go-backend", q.Identity.BackendDirectory + "/bin/tori-server" + ext}, {"node-runtime", q.Identity.BackendDirectory + "/bin/node" + ext}, {"node-license", q.Identity.BackendDirectory + "/licenses/node/LICENSE"}, {"source-license", prefix + "LICENSE"}, {"third-party-notices", prefix + "THIRD_PARTY_NOTICES.md"}, {"sbom", prefix + "SBOM.json"}} {
		files = append(files, payloadverify.FileEvidence{Role: x[0], Path: x[1], SHA256: d("e"), Size: 12, Mode: "0600"})
	}
	for i := 0; i < len(files); i++ {
		for j := i + 1; j < len(files); j++ {
			if files[i].Path > files[j].Path {
				files[i], files[j] = files[j], files[i]
			}
		}
	}
	var own payloadverify.OwnershipPlan
	if q.Identity.MacOS != nil {
		own.InstallRoot = q.Identity.MacOS.InstallLocation
		own.PreserveDataRoot = q.Identity.MacOS.DataRoot
	} else {
		own.InstallRoot = q.Identity.Windows.InstallRoot
		own.PreserveDataRoot = q.Identity.Windows.DataRoot
	}
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "Tori.app/")
		own.OwnedFiles = append(own.OwnedFiles, payloadverify.OwnedFile{Source: f.Path, InstallRelative: rel})
		own.UninstallOwnedLeaves = append(own.UninstallOwnedLeaves, rel)
	}
	return q, payloadverify.Report{SchemaVersion: 1, Status: "blocked-incomplete-payload", PayloadVerified: true, Target: target, Version: q.Identity.Version, SourceCommit: commit, BackendReceiptSHA256: q.BackendReceiptSHA256, NativeEvidenceSHA256: q.NativeEvidenceSHA256, Files: files, Ownership: own, MissingBackend: []string{"dependency-closure", "installation-validation", "native-dependencies", "native-desktop-app", "node-compile-inventory", "node-server", "node-workers", "redistribution-review", "release-approval", "runtime-validation", "signing-notarization"}, Unverified: []string{"runtime/signature unverified"}}
}
func TestToriNativeRecipeExactPlans(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			q, r := reportFor(t, target)
			version := "0.1.0-preview.g" + commit
			p, e := planVerified(q, r, version)
			if e != nil {
				t.Fatal(e)
			}
			ext := ".dmg"
			if target == "windows-x64" {
				ext = ".exe"
			}
			if p.Status != "blocked-incomplete-native-recipe" || p.ReleaseReady || p.BuildAuthorized || p.OutputCreated || p.Artifact != "Tori-"+version+"-"+target+ext || len(p.Files) != len(r.Files) {
				t.Fatalf("bad plan %+v", p)
			}
			want := []command{}
			if target == "macos-arm64" {
				want = []command{
					{Tool: "/usr/bin/codesign", Args: []string{"--verify", "--deep", "--strict", "--verbose=2", "payload/Tori.app"}},
					{Tool: "/usr/bin/hdiutil", Args: []string{"create", "-format", "UDZO", "-volname", "Tori", "-srcfolder", "payload", "out/" + p.Artifact}},
					{Tool: "/usr/bin/hdiutil", Args: []string{"verify", "out/" + p.Artifact}},
				}
				if p.NSISBlueprint != "" {
					t.Fatal("wrong platform script")
				}
			} else {
				for _, f := range r.Files {
					if strings.HasSuffix(f.Path, ".exe") {
						want = append(want, command{Tool: "pinned-windows-signtool", Args: []string{"verify", "/pa", "/all", "payload/" + f.Path}})
					}
				}
				want = append(want, command{Tool: "pinned-windows-makensis", Args: []string{"/V2", "/WX", "/NOCD", "installer.nsi"}})
				if !strings.HasPrefix(p.NSISBlueprint, "!error ") || strings.Contains(p.NSISBlueprint, "File /r") || strings.Contains(p.NSISBlueprint, "RMDir") || strings.Contains(p.NSISBlueprint, "Delete ") || strings.Contains(p.NSISBlueprint, "WriteReg") || strings.Contains(p.NSISBlueprint, "Exec ") {
					t.Fatalf("unsafe blueprint %s", p.NSISBlueprint)
				}
			}
			if !reflect.DeepEqual(p.Commands, want) {
				t.Fatalf("commands got %#v want %#v", p.Commands, want)
			}
			raw, _ := json.Marshal(p)
			p2, e := planVerified(q, r, version)
			raw2, _ := json.Marshal(p2)
			if e != nil || !bytes.Equal(raw, raw2) {
				t.Fatal("not deterministic")
			}
		})
	}
}
func TestToriNativeRecipeRejectsForgedReport(t *testing.T) {
	for _, target := range []string{"macos-arm64", "windows-x64"} {
		for _, x := range []struct {
			name string
			mut  func(*payloadverify.Report)
		}{
			{"no verified", func(r *payloadverify.Report) { r.PayloadVerified = false }},
			{"green package", func(r *payloadverify.Report) { r.PackageReady = true }},
			{"green runtime", func(r *payloadverify.Report) { r.RuntimeVerified = true }},
			{"green release", func(r *payloadverify.Report) { r.ReleaseReady = true }},
			{"missing gate gone", func(r *payloadverify.Report) { r.MissingBackend = nil }},
			{"wrong source", func(r *payloadverify.Report) { r.SourceCommit = tree }},
			{"wrong hash", func(r *payloadverify.Report) { r.NativeEvidenceSHA256 = d("1") }},
			{"wrong root", func(r *payloadverify.Report) { r.Ownership.InstallRoot = "%APPDATA%\\Alma" }},
			{"wrong data", func(r *payloadverify.Report) { r.Ownership.PreserveDataRoot = "~/Library/Application Support/Alma" }},
			{"remove", func(r *payloadverify.Report) { r.Ownership.RemoveUserData = true }},
			{"remove dir", func(r *payloadverify.Report) { r.Ownership.RemoveDirectories = true }},
			{"install", func(r *payloadverify.Report) { r.Ownership.InstallEnabled = true }},
			{"update", func(r *payloadverify.Report) { r.Ownership.UpdateEnabled = true }},
			{"omitted leaf", func(r *payloadverify.Report) { r.Files = r.Files[:len(r.Files)-1] }},
			{"leaf alias", func(r *payloadverify.Report) { r.Files[0].Path = "tori.exe" }},
			{"legacy", func(r *payloadverify.Report) { r.Files[0].Path = "Alma.exe" }},
			{"traversal", func(r *payloadverify.Report) { r.Files[0].Path = "../other" }},
			{"mode", func(r *payloadverify.Report) { r.Files[0].Mode = "0755" }},
			{"size", func(r *payloadverify.Report) { r.Files[0].Size = 0 }},
			{"role", func(r *payloadverify.Report) { r.Files[0].Role = "unknown" }},
			{"ownership path", func(r *payloadverify.Report) { r.Ownership.OwnedFiles[0].InstallRelative = "../private" }},
			{"duplicate owned", func(r *payloadverify.Report) {
				r.Ownership.UninstallOwnedLeaves = append(r.Ownership.UninstallOwnedLeaves, r.Ownership.UninstallOwnedLeaves[0])
			}},
		} {
			t.Run(target+"/"+x.name, func(t *testing.T) {
				q, r := reportFor(t, target)
				x.mut(&r)
				if _, err := planVerified(q, r, "0.1.0"); err == nil {
					t.Fatal("accepted forged report")
				}
			})
		}
	}
}
func TestToriNativeRecipeVersionAndPath(t *testing.T) {
	q, r := reportFor(t, "windows-x64")
	for _, v := range []string{"0.1.1", "0.1.0-preview", "0.1.0-preview.g" + tree, "0.1.0-preview.g" + commit + "/evil", "0.1.0\n", "0.1.0$INSTDIR", "0.1.0.exe"} {
		if _, e := planVerified(q, r, v); e == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	for _, p := range []string{"/Tori", "../Tori", "a/../b", "a\\b", "a:b", "a//b", "a/.", "a/CON.txt", "a/NUL", "file.", "file ", "a|b", "x\x00", "a/$INSTDIR", "a/..", "a/COM1"} {
		if safeLeaf(p) {
			t.Fatalf("accepted path %q", p)
		}
	}
	for _, p := range []string{"Tori.exe", "tori-server/bin/node.exe", "Tori.app/Contents/MacOS/Tori", "a/@scope/pkg/index.js"} {
		if !safeLeaf(p) {
			t.Fatalf("rejected %q", p)
		}
	}
}
func TestToriNativeRecipeHardDenied(t *testing.T) {
	for _, arg := range [][]string{{"build"}, {"build", "--output", "/not/a/path", "--target", "macos-arm64"}, {"build", "--unsafe", "true"}, {"readiness"}, {"readiness", "--force"}, {"build", "--output", "%APPDATA%\\Alma"}} {
		var b bytes.Buffer
		if err := run(arg, &b); !errors.Is(err, errPreview) || b.Len() != 0 {
			t.Fatalf("not hard denied %v %v %q", arg, err, b.String())
		}
	}
	for _, arg := range [][]string{{"plan", "--target", "macos-arm64", "--target", "windows-x64"}, {"plan", "--output", "/old/app"}, nil, {"--help"}} {
		if err := run(arg, io.Discard); err == nil {
			t.Fatalf("unexpected successful mode %q", arg)
		}
	}
}
