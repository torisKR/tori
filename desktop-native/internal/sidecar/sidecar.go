// Package sidecar finds or starts the Alma backend (the Node server the
// Electron app runs in its main process, shipped headless as alma-server).
//
// The native client never reimplements the backend: it talks to the same
// HTTP/WebSocket API on 127.0.0.1:<port> that the Electron renderer and the
// iOS app use. If a server already answers (the Electron app, or an
// alma-server the user runs), the client attaches to it; otherwise it
// starts one and stops it on exit.
package sidecar

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultPort = 23171

// Server is a running backend.
type Server struct {
	BaseURL string
	Port    int
	// Owned is true when this process started the server.
	Owned bool
	// Tori launch marker distinguishes our owned backend, not an authentication secret.
	toriInstance string
	// Daemon is true when attached to a managed background daemon (ALMA_DAEMON=1).
	Daemon bool

	// Problem is what an update left undone (sidecar_version.go), set by the
	// time StartWith returns.
	Problem Problem

	mu       sync.Mutex
	cmd      *exec.Cmd
	stopping bool
	settled  bool    // StartWith returned: BaseURL is in use (fa6_claim.go)
	fa6      fa6Proc // fa6_supervise.go: exit, job object
}

// Healthy reports whether a backend answers on base.
func Healthy(ctx context.Context, base string) bool {
	return toriHealthy(ctx, base, "")
}

func toriHealthy(ctx context.Context, base, instance string) bool {
	ctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/health", nil)
	if err != nil {
		return false
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK && resp.Header.Get("X-Tori-Source-Preview") == "1" && (instance == "" || resp.Header.Get("X-Tori-Instance") == instance)
}

// Port returns the port to use: ALMA_PORT, or the default.
func Port() int {
	if p, err := strconv.Atoi(os.Getenv("TORI_PORT")); err == nil && p > 0 && p < 65536 {
		return p
	}
	return DefaultPort
}

// DataDir is Tori's configuration directory. The preview main validates
// and pins it before app startup; never reselect an inherited product path.
func DataDir() string {
	if os.Getenv("TORI_SOURCE_PREVIEW") == "1" {
		if dir := previewPreparedDir.Load(); dir != nil {
			return *dir
		}
		dir, _ := previewDataDir("")
		return dir
	}
	if v := os.Getenv("TORI_DATA_DIR"); v != "" {
		return v
	}
	// UserConfigDir is platform specific; keep Tori separate from Alma.
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Tori")
}

// Start attaches to a healthy backend or starts one, waiting until it
// answers.
func Start(ctx context.Context) (*Server, error) {
	return StartWith(ctx, Options{Attach: true})
}

// StartWith starts a backend as opts say (sidecar_launch.go), waiting until
// it answers. A server the app started (opts.Attach) is supervised: it is
// started again when it dies (fa6_supervise.go).
func StartWith(ctx context.Context, opts Options) (*Server, error) {
	// This Tori preview never takes a pending login-shell PATH lookup.
	fa6DropPathJob()
	// This path always forces the preview marker on its child, even for
	// direct callers. Refuse launch overrides before ports or path lookup.
	if err := previewLaunchEnvError(); err != nil {
		return nil, err
	}
	dir, err := previewDataDir(opts.DataDir)
	if err != nil {
		return nil, err
	}
	opts.DataDir = dir
	// Reject an unverified package before even probing a local port. Tests
	// use an inert resolver seam; source preview has no launcher fallback.
	l, err := resolveLaunch()
	if err != nil {
		return nil, err
	}
	port := opts.Port
	if port == 0 {
		port = Port()
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	// Source preview will not attach to or reap existing Alma/Tori services.
	// A port conflict fails closed instead of touching an unrelated process.
	if fa6Held(port) {
		return nil, fmt.Errorf("Tori port %d already in use; choose a different TORI_PORT", port)
	}
	var marker [16]byte
	if _, err := rand.Read(marker[:]); err != nil {
		return nil, err
	}
	instance := hex.EncodeToString(marker[:])
	// Preview never acquires a legacy credential by running EnvLater.
	// Carry the generated instance marker separately from caller-controlled
	// environment inputs, including across supervised restarts.
	opts.EnvLater = nil
	opts.previewInstance = instance
	s := &Server{BaseURL: base, Port: port, Owned: true, toriInstance: instance}
	exited, err := s.fa6Spawn(l, opts)
	if err != nil {
		return nil, err
	}
	if opts.OnSpawn != nil {
		opts.OnSpawn(s)
	}
	if err := s.fa6WaitHealthy(ctx, exited); err != nil {
		return nil, err
	}
	// Do not negotiate inherited updater or mismatched backend versions in preview.
	s.mu.Lock()
	s.settled = true
	s.mu.Unlock()
	if opts.Attach {
		go s.fa6Supervise(l, opts, exited)
	}
	return s, nil
}

// sidecarEnv strips Alma's macOS LaunchServices bundle identifier from the
// sidecar's environment so unbundled helpers, shells, and scripts spawned by
// the server never check in as extra Alma Dock icons on macOS 27+.
func sidecarEnv(base []string) []string {
	out := make([]string, 0, len(base))
	for _, kv := range base {
		if !strings.HasPrefix(kv, "__CFBundleIdentifier=") && !toriInheritedEnv(kv) {
			out = append(out, kv)
		}
	}
	return out
}

// Drop inherited product-specific wiring and legacy secrets. The bundled
// runtime paths are supplied separately by Resolve; preview's final child
// environment must additionally discard credential inputs from all sources.
func toriInheritedEnv(kv string) bool {
	key, _, _ := strings.Cut(kv, "=")
	key = strings.ToUpper(key)
	if strings.HasPrefix(key, "ALMA_") || strings.HasPrefix(key, "VITE_PUBLIC_POSTHOG_") || strings.HasPrefix(key, "SENTRY_") {
		return true
	}
	return key == "TORI_INSTANCE_ID" || key == "TORI_SOURCE_PREVIEW"
}

// previewChildEnv removes credential-store inputs, daemon activation,
// and duplicate preview-policy variables from the fully assembled
// environment (not only os.Environ). Fold case on every platform so an
// alias cannot survive a platform's case-insensitive environment handling.
func previewChildEnv(env []string, instance, dataDir string) []string {
	out := env[:0]
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if previewRootKey(key) || previewRootAnchor(key) {
			continue
		}
		switch strings.ToUpper(key) {
		case "ALMA_SAFE_STORAGE_KEY", "ALMA_SAFE_STORAGE_ELECTRON_KEY",
			"ALMA_SAFE_STORAGE_ELECTRON_CBC_KEY", "ALMA_KEYCHAIN_SERVICE",
			"ALMA_NATIVE_IDENTIFIER", "__CFBUNDLEIDENTIFIER", "ALMA_DAEMON",
			"TORI_INSTANCE_ID", "TORI_SOURCE_PREVIEW", "ALMA_AUTO_UPDATE",
			"ALMA_TOOL_APPROVAL", "ALMA_DAEMON_NO_KEYCHAIN":
			continue
		}
		out = append(out, kv)
	}
	// Do not let Launch.Env or Options.Env change the canonical config
	// location from which the backend independently derives its root.
	for _, key := range previewRootAnchors {
		if value, ok := os.LookupEnv(key); ok {
			out = append(out, key+"="+value)
		}
	}
	for _, key := range previewRootKeys {
		out = append(out, key+"="+dataDir)
	}
	if instance != "" {
		out = append(out, "TORI_INSTANCE_ID="+instance)
	}
	return append(out, "TORI_SOURCE_PREVIEW=1", "ALMA_AUTO_UPDATE=0", "ALMA_TOOL_APPROVAL=ask", "ALMA_DAEMON_NO_KEYCHAIN=1")
}

// command is the server's process for l.
func command(l *Launch, port int, opts Options) *exec.Cmd {
	cmd := exec.Command(l.Name, l.Args...)
	cmd.Dir = workDir()
	cmd.Env = append(append(sidecarEnv(os.Environ()), l.Env...), "ALMA_PORT="+strconv.Itoa(port), "TORI_PORT="+strconv.Itoa(port))
	dir := opts.DataDir // validated by fa6Spawn; command itself never starts it
	if dir == "" {
		dir, _ = expectedPreviewDataDir()
	}
	cmd.Env = append(cmd.Env, opts.Env...)
	cmd.Env = previewChildEnv(cmd.Env, opts.previewInstance, dir)
	cmd.Env = previewBotProfileEnv(cmd.Env)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	fa6HideConsole(cmd)
	if opts.Output != nil {
		cmd.Stdout, cmd.Stderr = opts.Output, opts.Output
	}
	return cmd
}

// workDir is where the server starts: the app's own working directory
// while it still exists, else the home folder. The Linux package updater
// relaunches the app from its work dir and then removes that dir, and a
// server started in a removed directory dies on Node's process.cwd()
// (ENOENT uv_cwd) before it listens (Discord: 3wann).
func workDir() string {
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(wd); err == nil {
			return ""
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if st, err := os.Stat(home); err == nil && st.IsDir() {
			return home
		}
	}
	return string(filepath.Separator)
}

// fa6WaitHealthy waits until the server just started answers. A server
// that is still running is never given up on: origin's Electron window
// waits for its in-process server however long startup blocks (a busy
// machine's herdr process scan has held it for two minutes), and killing
// it at a deadline only left the app with no backend at all.
func (s *Server) fa6WaitHealthy(ctx context.Context, exited <-chan struct{}) error {
	slow := time.Now().Add(60 * time.Second)
	for {
		select {
		case <-exited:
			if out := s.fa6ExitOutput(); out != "" {
				return fmt.Errorf("alma-server exited during startup: %v\n\n%s", s.fa6ExitErr(), out)
			}
			return fmt.Errorf("alma-server exited during startup: %v", s.fa6ExitErr())
		case <-ctx.Done():
			s.Stop()
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		if toriHealthy(ctx, s.base(), s.toriInstance) {
			return nil
		}
		if !slow.IsZero() && time.Now().After(slow) {
			slow = time.Time{}
			log.Printf("backend: alma-server has not answered in 60s; still waiting")
		}
	}
}

// Stop stops a server this process started, with the processes it started
// (fa6_supervise.go).
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = true
	if s.cmd == nil || s.cmd.Process == nil {
		return
	}
	s.fa6Stop()
	s.cmd = nil
}
