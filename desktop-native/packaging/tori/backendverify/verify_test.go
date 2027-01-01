package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fixtureCommit = "22a2601e75943c616af283e25bbc1232e34b133a"
const fixtureVersion = "0.1.0-dev"

func fixtureTarget(t *testing.T) string {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		return "linux-x64"
	case "linux/arm64":
		return "linux-arm64"
	case "darwin/amd64":
		return "macos-x86_64"
	case "darwin/arm64":
		return "macos-arm64"
	case "windows/amd64":
		return "windows-x64"
	case "windows/arm64":
		return "windows-arm64"
	default:
		t.Skip("unsupported stage verifier host")
	}
	return ""
}

func fixtureGo(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "alma-server"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/yetone/alma/server-go\ngo 1.26.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "alma-server", "main.go"), []byte("package main\nvar buildVersion string\nfunc main(){panic(buildVersion)}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	exe := "go"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	output := filepath.Join(dir, "fixture.exe")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", exe), "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w -X main.buildVersion="+fixtureVersion, "-o", output, "./cmd/alma-server")
	cmd.Dir = dir
	// Explicitly disable all module/network resolution. Only a tiny stdlib
	// executable is compiled; it is never started.
	names := map[string]string{"GO111MODULE": "on", "CGO_ENABLED": "0", "GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH, "GOTOOLCHAIN": "local", "GOENV": "off", "GOWORK": "off", "GOPROXY": "off", "GOSUMDB": "off", "GOFLAGS": ""}
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if _, ok := names[strings.ToUpper(k)]; !ok {
			cmd.Env = append(cmd.Env, e)
		}
	}
	for k, v := range names {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture compile: %v %s", err, b)
	}
	b, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFixture(t *testing.T, binary []byte, target string) (string, string, string, map[string]any) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Match the builder's explicitly private stage directory, rather than
	// depending on the Go test runner's nested TempDir default mode.
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	name := "tori-server"
	if strings.HasPrefix(target, "windows-") {
		name += ".exe"
	}
	path := filepath.Join(dir, "bin", name)
	if err := os.WriteFile(path, binary, 0700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(binary)
	digest := hex.EncodeToString(sum[:])
	m := map[string]any{
		"schema_version": 1, "status": "incomplete", "release_ready": false, "target": target,
		"version": fixtureVersion, "source_commit": fixtureCommit,
		"files":   []map[string]any{{"role": "go-backend", "path": "bin/" + name, "sha256": digest, "size": len(binary)}},
		"missing": []string{"node-runtime", "node-server", "node-workers", "native-dependencies"},
	}
	writeManifest(t, dir, m)
	return dir, path, digest, m
}

func writeManifest(t *testing.T, dir string, m map[string]any) {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backend-manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestStageContract(t *testing.T) {
	target := fixtureTarget(t)
	binary := fixtureGo(t)
	t.Run("valid Go-only component is still incomplete", func(t *testing.T) {
		dir, _, digest, _ := writeFixture(t, binary, target)
		var out bytes.Buffer
		if err := run([]string{dir, target, fixtureVersion, fixtureCommit, digest}, &out); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Status                  string   `json:"status"`
			StageVerified           bool     `json:"stage_verified"`
			ReleaseReady            bool     `json:"release_ready"`
			RuntimeVerified         bool     `json:"runtime_verified"`
			EmbeddedVersionVerified bool     `json:"embedded_version_verified"`
			Missing                 []string `json:"missing"`
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Status != "incomplete" || !got.StageVerified || got.ReleaseReady || got.RuntimeVerified || got.EmbeddedVersionVerified || len(got.Missing) != 4 {
			t.Fatalf("unsafe report: %s", out.String())
		}
	})
	cases := []struct {
		name   string
		tamper func(*testing.T, string, string, map[string]any) string
	}{
		{"wrong source commit", func(t *testing.T, d, p string, m map[string]any) string {
			m["source_commit"] = strings.Repeat("a", 40)
			writeManifest(t, d, m)
			return ""
		}},
		{"wrong version", func(t *testing.T, d, p string, m map[string]any) string {
			m["version"] = "9.9.9-dev"
			writeManifest(t, d, m)
			return ""
		}},
		{"false release ready", func(t *testing.T, d, p string, m map[string]any) string {
			m["release_ready"] = true
			writeManifest(t, d, m)
			return ""
		}},
		{"false completed status", func(t *testing.T, d, p string, m map[string]any) string {
			m["status"] = "ready"
			writeManifest(t, d, m)
			return ""
		}},
		{"missing nodes obscured", func(t *testing.T, d, p string, m map[string]any) string {
			m["missing"] = []string{"node-workers", "native-dependencies"}
			writeManifest(t, d, m)
			return ""
		}},
		{"unavailable worker omitted", func(t *testing.T, d, p string, m map[string]any) string {
			m["missing"] = []string{"node-runtime", "node-server", "native-dependencies"}
			writeManifest(t, d, m)
			return ""
		}},
		{"duplicate missing role", func(t *testing.T, d, p string, m map[string]any) string {
			m["missing"] = []string{"node-runtime", "node-runtime", "node-workers", "native-dependencies"}
			writeManifest(t, d, m)
			return ""
		}},
		{"unexpected file", func(t *testing.T, d, p string, m map[string]any) string {
			if e := os.WriteFile(filepath.Join(d, "bin", "extra"), []byte("not staged"), 0600); e != nil {
				t.Fatal(e)
			}
			return ""
		}},
		{"unexpected root file", func(t *testing.T, d, p string, m map[string]any) string {
			if e := os.WriteFile(filepath.Join(d, "secret"), []byte("not staged"), 0600); e != nil {
				t.Fatal(e)
			}
			return ""
		}},
		{"unexpected empty directory", func(t *testing.T, d, p string, m map[string]any) string {
			if e := os.Mkdir(filepath.Join(d, "unused"), 0700); e != nil {
				t.Fatal(e)
			}
			return ""
		}},
		{"path traversal", func(t *testing.T, d, p string, m map[string]any) string {
			m["files"].([]map[string]any)[0]["path"] = "bin/../bin/" + filepath.Base(p)
			writeManifest(t, d, m)
			return ""
		}},
		{"wrong role", func(t *testing.T, d, p string, m map[string]any) string {
			m["files"].([]map[string]any)[0]["role"] = "node-runtime"
			writeManifest(t, d, m)
			return ""
		}},
		{"Go health green cannot approve unavailable Node", func(t *testing.T, d, p string, m map[string]any) string {
			m["status"] = "ready"
			m["release_ready"] = true
			m["go_health"] = "green"
			writeManifest(t, d, m)
			return ""
		}},
		{"case alias schema field", func(t *testing.T, d, p string, m map[string]any) string {
			m["Target"] = m["target"]
			delete(m, "target")
			writeManifest(t, d, m)
			return ""
		}},
		{"unknown field", func(t *testing.T, d, p string, m map[string]any) string {
			m["health_ready"] = true
			writeManifest(t, d, m)
			return ""
		}},
		{"duplicate key", func(t *testing.T, d, p string, m map[string]any) string {
			b, e := os.ReadFile(filepath.Join(d, "backend-manifest.json"))
			if e != nil {
				t.Fatal(e)
			}
			b = append([]byte(`{"version":"0.1.0-dev",`), b[1:]...)
			if e = os.WriteFile(filepath.Join(d, "backend-manifest.json"), b, 0600); e != nil {
				t.Fatal(e)
			}
			return ""
		}},
		{"trailing JSON", func(t *testing.T, d, p string, m map[string]any) string {
			f, e := os.OpenFile(filepath.Join(d, "backend-manifest.json"), os.O_WRONLY|os.O_APPEND, 0600)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if _, e = f.WriteString("{}"); e != nil {
				t.Fatal(e)
			}
			return ""
		}},
		{"digest tampering", func(t *testing.T, d, p string, m map[string]any) string {
			m["files"].([]map[string]any)[0]["sha256"] = strings.Repeat("a", 64)
			writeManifest(t, d, m)
			return ""
		}},
		{"actual tampering with updated manifest", func(t *testing.T, d, p string, m map[string]any) string {
			b := []byte("tampered")
			if e := os.WriteFile(p, b, 0700); e != nil {
				t.Fatal(e)
			}
			s := sha256.Sum256(b)
			m["files"].([]map[string]any)[0]["sha256"] = hex.EncodeToString(s[:])
			m["files"].([]map[string]any)[0]["size"] = len(b)
			writeManifest(t, d, m)
			return ""
		}},
		{"non-executable bytes with valid hash", func(t *testing.T, d, p string, m map[string]any) string {
			b := []byte("not an executable")
			if e := os.WriteFile(p, b, 0700); e != nil {
				t.Fatal(e)
			}
			s := sha256.Sum256(b)
			v := hex.EncodeToString(s[:])
			m["files"].([]map[string]any)[0]["sha256"] = v
			m["files"].([]map[string]any)[0]["size"] = len(b)
			writeManifest(t, d, m)
			return v
		}},
		{"manifest symlink", func(t *testing.T, d, p string, m map[string]any) string {
			path := filepath.Join(d, "backend-manifest.json")
			outside := filepath.Join(t.TempDir(), "manifest")
			if e := os.Rename(path, outside); e != nil {
				t.Fatal(e)
			}
			if e := os.Symlink(outside, path); e != nil {
				t.Skipf("symlink unavailable: %v", e)
			}
			return ""
		}},
		{"binary symlink", func(t *testing.T, d, p string, m map[string]any) string {
			outside := filepath.Join(t.TempDir(), "bin")
			if e := os.Rename(p, outside); e != nil {
				t.Fatal(e)
			}
			if e := os.Symlink(outside, p); e != nil {
				t.Skipf("symlink unavailable: %v", e)
			}
			return ""
		}},
		{"bin directory symlink", func(t *testing.T, d, p string, m map[string]any) string {
			outside := filepath.Join(t.TempDir(), "bin")
			if e := os.Rename(filepath.Join(d, "bin"), outside); e != nil {
				t.Fatal(e)
			}
			if e := os.Symlink(outside, filepath.Join(d, "bin")); e != nil {
				t.Skipf("symlink unavailable: %v", e)
			}
			return ""
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, path, digest, m := writeFixture(t, binary, target)
			replacement := c.tamper(t, dir, path, m)
			if replacement != "" {
				digest = replacement
			}
			var out bytes.Buffer
			if err := run([]string{dir, target, fixtureVersion, fixtureCommit, digest}, &out); err == nil {
				t.Fatalf("accepted unsafe stage: %s", out.String())
			}
		})
	}
	t.Run("architecture differs from declared expected target", func(t *testing.T) {
		other := map[string]string{"linux-x64": "linux-arm64", "linux-arm64": "linux-x64", "macos-x86_64": "macos-arm64", "macos-arm64": "macos-x86_64", "windows-x64": "windows-arm64", "windows-arm64": "windows-x64"}[target]
		dir, _, digest, _ := writeFixture(t, binary, other)
		if err := run([]string{dir, other, fixtureVersion, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
			t.Fatal("accepted wrong architecture")
		}
	})
	t.Run("absolute stage root alias refused", func(t *testing.T) {
		dir, _, digest, _ := writeFixture(t, binary, target)
		alias := filepath.Join(t.TempDir(), "linked")
		if err := os.Symlink(dir, alias); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if err := run([]string{alias, target, fixtureVersion, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
			t.Fatal("accepted stage root alias")
		}
	})
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		t.Run("non-private root permissions rejected", func(t *testing.T) {
			dir, _, digest, _ := writeFixture(t, binary, target)
			if err := os.Chmod(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := run([]string{dir, target, fixtureVersion, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
				t.Fatal("accepted accessible non-private stage directory")
			}
		})
		t.Run("external hardlink rejected", func(t *testing.T) {
			dir, path, digest, _ := writeFixture(t, binary, target)
			outside := filepath.Join(t.TempDir(), "outside")
			if err := os.Link(path, outside); err != nil {
				t.Fatal(err)
			}
			if err := run([]string{dir, target, fixtureVersion, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
				t.Fatal("accepted hardlinked stage component")
			}
		})
		t.Run("non-executable file mode rejected", func(t *testing.T) {
			dir, path, digest, _ := writeFixture(t, binary, target)
			if err := os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
			if err := run([]string{dir, target, fixtureVersion, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
				t.Fatal("accepted non-executable stage component")
			}
		})
	}
	t.Run("version must meet builder candidate bounds", func(t *testing.T) {
		for _, version := range []string{"0.0.0", "65536.1.0", "0.1.0-preview", "00.1.0"} {
			dir, _, digest, m := writeFixture(t, binary, target)
			m["version"] = version
			writeManifest(t, dir, m)
			if err := run([]string{dir, target, version, fixtureCommit, digest}, &bytes.Buffer{}); err == nil {
				t.Errorf("accepted invalid candidate version %q", version)
			}
		}
	})
	t.Run("wrong input evidence", func(t *testing.T) {
		dir, _, digest, _ := writeFixture(t, binary, target)
		for _, args := range [][]string{
			{dir, target, fixtureVersion, fixtureCommit, strings.Repeat("f", 64)},
			{dir, target, fixtureVersion, fixtureCommit, digest, "extra"},
			{".", target, fixtureVersion, fixtureCommit, digest},
			{dir, "unsupported", fixtureVersion, fixtureCommit, digest},
		} {
			if err := run(args, &bytes.Buffer{}); err == nil {
				t.Fatal(fmt.Sprintf("accepted args: %v", args))
			}
		}
	})
}
