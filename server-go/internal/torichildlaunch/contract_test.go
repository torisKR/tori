package torichildlaunch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func hexSHA(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func writeFixture(t *testing.T, p string, b []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(p, b, mode); err != nil {
		t.Fatal(err)
	}
}
func makeStage(t *testing.T) (string, Expected, map[string]any) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "stage")
	for _, p := range []string{root, filepath.Join(root, "bin"), filepath.Join(root, "lib")} {
		if e := os.Mkdir(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	target := "linux-x64"
	nodeRel := "bin/node"
	goRel := "bin/tori-server"
	scriptRel := "lib/server.mjs"
	node := []byte("synthetic node identity only; never executed")
	script := []byte("// synthetic script identity only\n")
	goBytes := []byte("synthetic parent identity only")
	writeFixture(t, filepath.Join(root, filepath.FromSlash(nodeRel)), node, 0700)
	writeFixture(t, filepath.Join(root, filepath.FromSlash(scriptRel)), script, 0600)
	writeFixture(t, filepath.Join(root, filepath.FromSlash(goRel)), goBytes, 0700)
	file := func(role, p string, b []byte) map[string]any {
		return map[string]any{"role": role, "path": p, "sha256": hexSHA(b), "size": len(b)}
	}
	commit := strings.Repeat("a", 40)
	version := "0.1.0-dev"
	backend := map[string]any{"schema_version": 1, "status": "incomplete", "release_ready": false, "target": target, "version": version, "source_commit": commit, "files": []any{file("go-backend", goRel, goBytes)}, "missing": []string{"node-runtime", "node-server", "node-workers", "native-dependencies"}}
	bb, _ := json.Marshal(backend)
	writeFixture(t, filepath.Join(root, "backend-manifest.json"), bb, 0600)
	e := Expected{ContractSHA256: "", BackendManifestSHA256: hexSHA(bb), SourceCommit: commit, Target: target, Version: version}
	m := map[string]any{"schema_version": 1, "kind": "tori-node-launch-evidence", "status": "review-only", "release_ready": false, "source_commit": commit, "target": target, "version": version, "backend_manifest_sha256": e.BackendManifestSHA256, "files": []any{file("node-runtime", nodeRel, node), file("node-server", scriptRel, script)}}
	saveContract(t, root, &e, m)
	return root, e, m
}
func saveContract(t *testing.T, root string, e *Expected, m map[string]any) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, "node-launch-evidence.json"), b, 0600)
	e.ContractSHA256 = hexSHA(b)
}
func TestStageEvidenceCanonicalAbsoluteNonAuthorizing(t *testing.T) {
	root, e, _ := makeStage(t)
	v, err := Validate(root, e)
	if err != nil {
		t.Fatal(err)
	}
	if v.LaunchAuthorized || v.Node != filepath.Join(root, "bin", "node") || v.Script != filepath.Join(root, "lib", "server.mjs") || v.Target != "linux-x64" {
		t.Fatalf("unexpected review evidence %+v", v)
	}
}
func TestStageEvidenceRejectsMutationAndFallback(t *testing.T) {
	cases := []struct {
		name   string
		change func(*testing.T, string, *Expected, map[string]any)
	}{
		{"missing expected digest", func(t *testing.T, r string, e *Expected, m map[string]any) { e.ContractSHA256 = "" }},
		{"wrong contract digest", func(t *testing.T, r string, e *Expected, m map[string]any) {
			e.ContractSHA256 = strings.Repeat("0", 64)
		}},
		{"wrong backend digest", func(t *testing.T, r string, e *Expected, m map[string]any) {
			writeFixture(t, filepath.Join(r, "backend-manifest.json"), []byte("other"), 0600)
		}},
		{"wrong node bytes", func(t *testing.T, r string, e *Expected, m map[string]any) {
			writeFixture(t, filepath.Join(r, "bin", "node"), []byte("bad"), 0700)
		}},
		{"wrong script bytes", func(t *testing.T, r string, e *Expected, m map[string]any) {
			writeFixture(t, filepath.Join(r, "lib", "server.mjs"), []byte("bad"), 0600)
		}},
		{"missing node", func(t *testing.T, r string, e *Expected, m map[string]any) {
			if x := os.Remove(filepath.Join(r, "bin", "node")); x != nil {
				t.Fatal(x)
			}
		}},
		{"bare PATH fallback", func(t *testing.T, r string, e *Expected, m map[string]any) {
			m["files"].([]any)[0].(map[string]any)["path"] = "node"
			saveContract(t, r, e, m)
		}},
		{"relative script fallback", func(t *testing.T, r string, e *Expected, m map[string]any) {
			m["files"].([]any)[1].(map[string]any)["path"] = "bin/server.mjs"
			saveContract(t, r, e, m)
		}},
		{"source mismatch", func(t *testing.T, r string, e *Expected, m map[string]any) { e.SourceCommit = strings.Repeat("b", 40) }},
		{"target mismatch", func(t *testing.T, r string, e *Expected, m map[string]any) { e.Target = "windows-x64" }},
		{"ready spoof", func(t *testing.T, r string, e *Expected, m map[string]any) {
			m["release_ready"] = true
			saveContract(t, r, e, m)
		}},
		{"unknown manifest key", func(t *testing.T, r string, e *Expected, m map[string]any) {
			m["execute"] = true
			saveContract(t, r, e, m)
		}},
		{"duplicate JSON key", func(t *testing.T, r string, e *Expected, m map[string]any) {
			p := filepath.Join(r, "node-launch-evidence.json")
			b, _ := os.ReadFile(p)
			b = append([]byte(`{"schema_version":1,`), b[1:]...)
			writeFixture(t, p, b, 0600)
			e.ContractSHA256 = hexSHA(b)
		}},
		{"node symlink", func(t *testing.T, r string, e *Expected, m map[string]any) {
			p := filepath.Join(r, "bin", "node")
			target := filepath.Join(r, "outside")
			b, _ := os.ReadFile(p)
			writeFixture(t, target, b, 0700)
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, p); err != nil {
				t.Skip(err)
			}
		}},
		{"symlink parent", func(t *testing.T, r string, e *Expected, m map[string]any) {
			p := filepath.Join(r, "lib")
			q := filepath.Join(r, "real-lib")
			if err := os.Rename(p, q); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(q, p); err != nil {
				t.Skip(err)
			}
		}},
		{"hardlinked node", func(t *testing.T, r string, e *Expected, m map[string]any) {
			if err := os.Link(filepath.Join(r, "bin", "node"), filepath.Join(r, "outside-link")); err != nil {
				t.Skip(err)
			}
		}},
		{"node nonexec", func(t *testing.T, r string, e *Expected, m map[string]any) {
			if runtime.GOOS == "windows" {
				t.Skip("POSIX mode test")
			}
			if err := os.Chmod(filepath.Join(r, "bin", "node"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, e, m := makeStage(t)
			c.change(t, r, &e, m)
			v, err := Validate(r, e)
			if err == nil || v.LaunchAuthorized {
				t.Fatalf("accepted %s: %+v %v", c.name, v, err)
			}
		})
	}
	t.Run("root alias", func(t *testing.T) {
		r, e, _ := makeStage(t)
		link := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(r, link); err != nil {
			t.Skip(err)
		}
		if _, err := Validate(link, e); err == nil {
			t.Fatal("accepted stage root symlink")
		}
	})
}
func portOf(t *testing.T, s *httptest.Server) int {
	t.Helper()
	_, p, err := net.SplitHostPort(s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
func TestProbeMatchingInstanceOnly(t *testing.T) {
	challenge, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	stale, err := NewChallenge()
	if err != nil || challenge.Marker() == stale.Marker() {
		t.Fatal("not fresh")
	}
	cases := []struct {
		name    string
		status  int
		headers map[string][]string
		body    string
		want    bool
	}{
		{"matching", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json; charset=utf-8"}}, `{"status":"ok","name":"synthetic"}`, true},
		{"foreign wrong 200", 200, map[string][]string{"Content-Type": {"application/json"}}, `{"status":"ok"}`, false},
		{"stale instance 200", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {stale.Marker()}, "Content-Type": {"application/json"}}, `{"status":"ok"}`, false},
		{"duplicate token", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker(), challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"ok"}`, false},
		{"wrong product", 200, map[string][]string{"X-Tori-Source-Preview": {"0"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"ok"}`, false},
		{"wrong body", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"error"}`, false},
		{"duplicate status", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"error","status":"ok"}`, false},
		{"oversize", 200, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"ok","x":"` + strings.Repeat("x", 40000) + `"}`, false},
		{"non200", 503, map[string][]string{"X-Tori-Source-Preview": {"1"}, "X-Tori-Instance": {challenge.Marker()}, "Content-Type": {"application/json"}}, `{"status":"ok"}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/health" || r.Header.Get("X-Tori-Instance") != "" {
					t.Error("probe sent challenge or wrong path")
				}
				for k, vs := range c.headers {
					for _, v := range vs {
						w.Header().Add(k, v)
					}
				}
				w.WriteHeader(c.status)
				w.Write([]byte(c.body))
			}))
			defer s.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			err := ProbeHealth(ctx, portOf(t, s), challenge)
			if (err == nil) != c.want {
				t.Fatalf("got %v want match=%v", err, c.want)
			}
		})
	}
	t.Run("redirect not followed", func(t *testing.T) {
		var hits atomic.Int32
		dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.Header().Set("X-Tori-Source-Preview", "1")
			w.Header().Set("X-Tori-Instance", challenge.Marker())
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"status":"ok"}`))
		}))
		defer dst.Close()
		src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dst.URL+"/api/health", 302) }))
		defer src.Close()
		if err := ProbeHealth(context.Background(), portOf(t, src), challenge); err == nil || hits.Load() != 0 {
			t.Fatal("followed foreign redirect")
		}
	})
	if err := ProbeHealth(context.Background(), 0, Challenge{}); err == nil {
		t.Fatal("missing token/port accepted")
	}
}

func TestIndependentBackendReceiptCannotAuthorizeChild(t *testing.T) {
	t.Run("incomplete receipt tampered to ready", func(t *testing.T) {
		r, e, m := makeStage(t)
		p := filepath.Join(r, "backend-manifest.json")
		raw, _ := os.ReadFile(p)
		var b map[string]any
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatal(err)
		}
		b["status"] = "complete"
		b["release_ready"] = true
		newB, _ := json.Marshal(b)
		writeFixture(t, p, newB, 0600)
		e.BackendManifestSHA256 = hexSHA(newB)
		m["backend_manifest_sha256"] = e.BackendManifestSHA256
		saveContract(t, r, &e, m)
		if v, err := Validate(r, e); err == nil || v.LaunchAuthorized {
			t.Fatal("unreviewed completed receipt accepted")
		}
	})
	t.Run("Go bytes changed", func(t *testing.T) {
		r, e, _ := makeStage(t)
		writeFixture(t, filepath.Join(r, "bin", "tori-server"), []byte("mutated synthetic backend"), 0700)
		if _, err := Validate(r, e); err == nil {
			t.Fatal("changed Go evidence accepted")
		}
	})
	t.Run("oversize evidence", func(t *testing.T) {
		r, e, _ := makeStage(t)
		raw := []byte(strings.Repeat(" ", 17000) + "{}")
		writeFixture(t, filepath.Join(r, "node-launch-evidence.json"), raw, 0600)
		e.ContractSHA256 = hexSHA(raw)
		if _, err := Validate(r, e); err == nil {
			t.Fatal("oversize evidence accepted")
		}
	})
}
func TestCorrelationOverlayDoesNotInheritAmbientPath(t *testing.T) {
	t.Setenv("PATH", "synthetic-untrusted-path")
	t.Setenv("TORI_INSTANCE_ID", "synthetic-untrusted-marker")
	c, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	env, err := c.CorrelationEnv(12345)
	if err != nil || len(env) != 4 || env[0] != "TORI_INSTANCE_ID="+c.Marker() || env[1] != "TORI_SOURCE_PREVIEW=1" || env[2] != "ALMA_LISTEN_PORT=12345" || env[3] != "ALMA_STDIN_WATCHDOG=1" {
		t.Fatalf("incorrect overlay: %v", err)
	}
	if _, err = (Challenge{}).CorrelationEnv(12345); err == nil {
		t.Fatal("empty challenge accepted")
	}
	if _, err = c.CorrelationEnv(0); err == nil {
		t.Fatal("missing port accepted")
	}
}
func TestProbeRejectsCompressedAndMalformedContent(t *testing.T) {
	c, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ name, encoding, contentType, body string }{{"gzip", "gzip", "application/json", `{"status":"ok"}`}, {"wrong type", "", "text/html", `{"status":"ok"}`}, {"trailing json", "", "application/json", `{"status":"ok"}{}`}} {
		t.Run(x.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Tori-Source-Preview", "1")
				w.Header().Set("X-Tori-Instance", c.Marker())
				w.Header().Set("Content-Type", x.contentType)
				if x.encoding != "" {
					w.Header().Set("Content-Encoding", x.encoding)
				}
				w.Write([]byte(x.body))
			}))
			defer s.Close()
			if err := ProbeHealth(context.Background(), portOf(t, s), c); err == nil {
				t.Fatal("unexpected health acceptance")
			}
		})
	}
}
