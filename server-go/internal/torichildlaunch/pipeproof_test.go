package torichildlaunch

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func testPipeBinding() pipeBinding {
	return pipeBinding{sourceCommit: strings.Repeat("a", 40), stageDigest: strings.Repeat("b", 64), target: "linux-x64", version: "0.1.0-dev", parentPID: 123, childPID: 456, port: 40123}
}

// Independent synthetic MAC oracle: no stage execution or proof of a real
// product instance is implied. The actual child fixture uses Node crypto.
func oraclePipeReply(s *pipeSession, purpose, nonce, marker string) []byte {
	b := s.binding
	msg := strings.Join([]string{"TORI_PIPE_PROOF_V1", purpose, b.sourceCommit, b.stageDigest, b.target, b.version, "123", "456", "40123", hex.EncodeToString(s.launch[:]), nonce, ""}, "\n")
	m := hmac.New(sha256.New, s.secret[:])
	m.Write([]byte(msg))
	return []byte(marker + " 456 40123 " + hex.EncodeToString(m.Sum(nil)) + "\n")
}
func TestPipeProofOneUseAndBinding(t *testing.T) {
	s, err := newPipeSession(testPipeBinding())
	if err != nil || s == nil {
		t.Fatalf("new session: %v", err)
	}
	if _, err = s.newProbe(); err == nil {
		t.Fatal("probe permitted before ready")
	}
	frame, err := s.initFrame()
	if err != nil || len(frame) > 512 || !bytes.HasPrefix(frame, []byte("TORI_PIPE_INIT_V1\n")) {
		t.Fatal("invalid init")
	}
	if _, err = s.initFrame(); err == nil {
		t.Fatal("secret init repeated")
	}
	ready := oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")
	if err = s.verifyReady(ready); err != nil {
		t.Fatal("valid independently generated ready rejected")
	}
	if err = s.verifyReady(ready); err == nil {
		t.Fatal("ready replay")
	}
	nonce, err := s.newProbe()
	if err != nil || len(nonce) != 64 {
		t.Fatal("probe challenge")
	}
	if _, err = s.newProbe(); err == nil {
		t.Fatal("second challenge")
	}
	reply := oraclePipeReply(s, "probe", nonce, "TORI_PIPE_PROBE_V1")
	if err = s.verifyProbe(reply); err != nil {
		t.Fatal("valid independently generated probe rejected")
	}
	if err = s.verifyProbe(reply); err == nil {
		t.Fatal("probe replay")
	}
}
func TestPipeProofRejectsWrongPIDPortDigestMACAndMalformed(t *testing.T) {
	for _, kind := range []string{"pid", "port", "commit", "stage", "nonce", "oversize", "trailing", "mac"} {
		t.Run(kind, func(t *testing.T) {
			s, err := newPipeSession(testPipeBinding())
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.initFrame(); err != nil {
				t.Fatal(err)
			}
			good := oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")
			bad := append([]byte(nil), good...)
			switch kind {
			case "pid":
				bad = bytes.Replace(bad, []byte(" 456 "), []byte(" 457 "), 1)
			case "port":
				bad = bytes.Replace(bad, []byte(" 40123 "), []byte(" 40124 "), 1)
			case "commit":
				orig := s.binding.sourceCommit
				s.binding.sourceCommit = strings.Repeat("c", 40)
				bad = oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")
				s.binding.sourceCommit = orig
			case "stage":
				orig := s.binding.stageDigest
				s.binding.stageDigest = strings.Repeat("d", 64)
				bad = oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")
				s.binding.stageDigest = orig
			case "nonce":
				s.launch[0] ^= 1
				bad = oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")
				s.launch[0] ^= 1
			case "oversize":
				bad = bytes.Repeat([]byte{'x'}, 1025)
			case "trailing":
				bad = append(bad, 'x')
			case "mac":
				bad[len(bad)-2] ^= 1
			}
			if s.verifyReady(bad) == nil {
				t.Fatal("bad ready accepted")
			}
			if s.verifyReady(good) == nil {
				t.Fatal("failure reopened session")
			}
			if _, err = s.newProbe(); err == nil {
				t.Fatal("failed session probed")
			}
		})
	}
}
func TestPipeProofBindingInvalid(t *testing.T) {
	for _, change := range []func(*pipeBinding){
		func(b *pipeBinding) { b.sourceCommit = "foreign" },
		func(b *pipeBinding) { b.stageDigest = strings.Repeat("0", 64) },
		func(b *pipeBinding) { b.target = "unknown" },
		func(b *pipeBinding) { b.version = "0.0.0" },
		func(b *pipeBinding) { b.parentPID = 0 },
		func(b *pipeBinding) { b.childPID = b.parentPID },
		func(b *pipeBinding) { b.port = 65536 },
	} {
		b := testPipeBinding()
		change(&b)
		if s, e := newPipeSession(b); e == nil || s != nil {
			t.Fatal("invalid binding accepted")
		}
	}
}
func TestPipeProofWrongProbeDoesNotReopen(t *testing.T) {
	s, _ := newPipeSession(testPipeBinding())
	_, _ = s.initFrame()
	if err := s.verifyReady(oraclePipeReply(s, "ready", "-", "TORI_PIPE_READY_V1")); err != nil {
		t.Fatal(err)
	}
	nonce, e := s.newProbe()
	if e != nil {
		t.Fatal(e)
	}
	good := oraclePipeReply(s, "probe", nonce, "TORI_PIPE_PROBE_V1")
	bad := oraclePipeReply(s, "probe", strings.Repeat("f", 64), "TORI_PIPE_PROBE_V1")
	if s.verifyProbe(bad) == nil || s.verifyProbe(good) == nil {
		t.Fatal("wrong probe/retry accepted")
	}
}

func TestPipeProofCrossSessionReadyDenied(t *testing.T) {
	a, e := newPipeSession(testPipeBinding())
	if e != nil {
		t.Fatal(e)
	}
	b, e := newPipeSession(testPipeBinding())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.initFrame(); e != nil {
		t.Fatal(e)
	}
	if _, e = b.initFrame(); e != nil {
		t.Fatal(e)
	}
	if b.verifyReady(oraclePipeReply(a, "ready", "-", "TORI_PIPE_READY_V1")) == nil {
		t.Fatal("stale different-session proof accepted")
	}
	if _, e = b.newProbe(); e == nil {
		t.Fatal("failed cross-session proof reopened")
	}
}
