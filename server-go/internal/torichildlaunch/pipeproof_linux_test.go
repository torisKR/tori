//go:build linux && amd64 && tori_pipe_fixture

package torichildlaunch

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const reviewedFixtureScriptSHA = "6831455fd47d9802f0bfe18fd45daaff10428c3424b52aede5acc60fa20bab21"

const reviewedFixtureNodeSHA = "33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f"

func exactSyntheticNode(t *testing.T) string {
	t.Helper()
	p := os.Getenv("TORI_TEST_NODE")
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		t.Fatal("explicit absolute reviewed Node binary required")
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil || resolved != p {
		t.Fatal("reviewed Node binary alias refused")
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal("reviewed Node binary unavailable")
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 256<<20 {
		f.Close()
		t.Fatal("reviewed Node binary shape")
	}
	h := sha256.New()
	n, e := io.Copy(h, f)
	closeErr := f.Close()
	if e != nil || closeErr != nil || n != st.Size() || hex.EncodeToString(h.Sum(nil)) != reviewedFixtureNodeSHA {
		t.Fatal("reviewed Node binary digest mismatch")
	}
	return p
}
func TestPipeProofActualSyntheticNodeHandoff(t *testing.T) {
	node := exactSyntheticNode(t)
	script, err := os.ReadFile("testdata/pipeproof-fixture.mjs")
	if err != nil || len(script) > 32<<10 {
		t.Fatal("synthetic fixture source unavailable")
	}
	scriptDigest := sha256.Sum256(script)
	if hex.EncodeToString(scriptDigest[:]) != reviewedFixtureScriptSHA {
		t.Fatal("synthetic fixture source digest mismatch")
	}
	stage := sha256.Sum256([]byte("TORI_SYNTHETIC_STAGE_V1\n" + reviewedFixtureNodeSHA + "\n" + hex.EncodeToString(scriptDigest[:]) + "\n"))
	home := t.TempDir()
	path := filepath.Join(home, "fixture.mjs")
	if err = os.WriteFile(path, script, 0600); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(path); e != nil || sha256.Sum256(b) != scriptDigest {
		t.Fatal("private synthetic fixture readback mismatch")
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	fd, err := listener.File()
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, path)
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "PATH=/nonexistent", "LANG=C"}
	cmd.ExtraFiles = []*os.File{fd} // fd 3, already bound by this parent
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		t.Fatal("synthetic Node start failed")
	}
	waited := false
	defer func() {
		if !waited {
			stdin.Close()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	// No second process can claim the port between selection and child bind:
	// close both parent descriptor copies only after successful inheritance.
	if err = fd.Close(); err != nil {
		t.Fatal(err)
	}
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := newPipeSession(pipeBinding{sourceCommit: strings.Repeat("a", 40), stageDigest: hex.EncodeToString(stage[:]), target: "linux-x64", version: "0.1.0-dev", parentPID: os.Getpid(), childPID: cmd.Process.Pid, port: port})
	if err != nil {
		t.Fatal(err)
	}
	init, err := s.initFrame()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := stdin.Write(init); err != nil || n != len(init) {
		clear(init)
		t.Fatal("private init frame write failed")
	}
	clear(init)
	type readResult struct {
		b []byte
		e error
	}
	ready := make(chan readResult, 1)
	go func() {
		r := bufio.NewReaderSize(stdout, pipeMaxFrame)
		b, e := r.ReadSlice('\n')
		if e == nil && r.Buffered() != 0 {
			e = errPipeProof
		}
		ready <- readResult{append([]byte(nil), b...), e}
	}()
	select {
	case r := <-ready:
		if r.e != nil || s.verifyReady(r.b) != nil {
			t.Fatal("private PID/port ready proof failed")
		}
	case <-ctx.Done():
		t.Fatal("synthetic readiness timed out")
	}
	if err = cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatal("owned child no longer live")
	}
	nonce, err := s.newProbe()
	if err != nil {
		t.Fatal(err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 4096, ResponseHeaderTimeout: time.Second, DialContext: func(c context.Context, _, destination string) (net.Conn, error) {
		if destination != addr {
			return nil, errPipeProof
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(c, "tcp4", addr)
	}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	probe := func(nonce string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/proof", nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("X-Tori-Handoff-Nonce", nonce) // public challenge, never secret key
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, pipeMaxFrame+1))
		if err != nil || len(b) > pipeMaxFrame {
			return 0, nil, errPipeProof
		}
		return resp.StatusCode, b, nil
	}
	if invalidCode, _, e := probe(strings.Repeat("0", 64)); e != nil || invalidCode != 400 {
		t.Fatal("malformed public challenge not refused")
	}
	code, b, err := probe(nonce)
	if err != nil || code != 200 || s.verifyProbe(b) != nil {
		t.Fatal("owned inherited listener same-session proof failed")
	}
	if err = cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatal("owned child exited before proof completion")
	}
	if code, _, err = probe(nonce); err != nil || code != 409 {
		t.Fatal("synthetic child accepted probe replay")
	}
	// Closing the private pipe is the only normal watchdog shutdown signal.
	if err = stdin.Close(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
		waited = true
		if err != nil {
			t.Fatal("synthetic watchdog did not exit successfully")
		}
	case <-time.After(2 * time.Second):
		cancel()
		<-done
		waited = true
		t.Fatal("watchdog EOF did not terminate owned synthetic child")
	}
	t.Log("actual reviewed Node child PID + inherited loopback descriptor + HMAC nonce binding + replay refusal + watchdog EOF verified; synthetic fixture only")
}
