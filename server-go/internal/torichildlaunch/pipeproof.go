package torichildlaunch

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
)

// Private, review-only protocol primitive. It has no launcher, application
// entrypoint, DB authority or release permit. A synthetic child test uses
// these exact frames over a private pipe and a parent-owned listener FD.
// Future native integration must prove the executable/stage ownership,
// inherited descriptor/handle policy, lifecycle and full dependency/DB
// readiness independently; a caller-supplied binding isn't provenance.
const pipeMaxFrame = 512

var errPipeProof = errors.New("Tori synthetic child handoff proof denied")

type pipeBinding struct {
	sourceCommit, stageDigest, target, version string
	parentPID, childPID, port                  int
}
type pipeState uint8

const (
	pipeFresh pipeState = iota
	pipeInitSent
	pipeReady
	pipeProbing
	pipeFinished
	pipeFailed
)

type pipeSession struct {
	mu                    sync.Mutex
	binding               pipeBinding
	secret, launch, probe [32]byte
	state                 pipeState
}

func validPipeBinding(b pipeBinding) bool {
	return commitPattern.MatchString(b.sourceCommit) && strings.Trim(b.sourceCommit, "0") != "" &&
		digestPattern.MatchString(b.stageDigest) && strings.Trim(b.stageDigest, "0") != "" &&
		validTarget(b.target) && validVersion(b.version) &&
		b.parentPID > 0 && b.parentPID <= 2147483647 && b.childPID > 0 && b.childPID <= 2147483647 && b.parentPID != b.childPID && b.port > 0 && b.port <= 65535
}
func newPipeSession(b pipeBinding) (*pipeSession, error) {
	if !validPipeBinding(b) {
		return nil, errPipeProof
	}
	s := &pipeSession{binding: b}
	if _, err := rand.Read(s.secret[:]); err != nil {
		return nil, errPipeProof
	}
	if _, err := rand.Read(s.launch[:]); err != nil {
		clear(s.secret[:])
		return nil, errPipeProof
	}
	if s.secret == [32]byte{} || s.launch == [32]byte{} {
		clear(s.secret[:])
		return nil, errPipeProof
	}
	return s, nil
}
func (s *pipeSession) fields() []string {
	b := s.binding
	return []string{b.sourceCommit, b.stageDigest, b.target, b.version, strconv.Itoa(b.parentPID), strconv.Itoa(b.childPID), strconv.Itoa(b.port)}
}
func (s *pipeSession) initFrame() ([]byte, error) {
	if s == nil {
		return nil, errPipeProof
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != pipeFresh || s.secret == [32]byte{} || !validPipeBinding(s.binding) {
		return nil, errPipeProof
	}
	// This single-use frame contains the secret. Only an already-owned
	// anonymous pipe may carry it; never argv, environment, HTTP or logs.
	f := append([]string{"TORI_PIPE_INIT_V1", hex.EncodeToString(s.secret[:]), hex.EncodeToString(s.launch[:])}, s.fields()...)
	raw := []byte(strings.Join(append(f, ""), "\n"))
	if len(raw) > pipeMaxFrame {
		s.failLocked()
		return nil, errPipeProof
	}
	s.state = pipeInitSent
	return raw, nil
}
func (s *pipeSession) expectedLocked(purpose, nonce, marker string) []byte {
	f := append([]string{"TORI_PIPE_PROOF_V1", purpose}, s.fields()...)
	f = append(f, hex.EncodeToString(s.launch[:]), nonce, "")
	mac := hmac.New(sha256.New, s.secret[:])
	_, _ = mac.Write([]byte(strings.Join(f, "\n")))
	return []byte(marker + " " + strconv.Itoa(s.binding.childPID) + " " + strconv.Itoa(s.binding.port) + " " + hex.EncodeToString(mac.Sum(nil)) + "\n")
}
func (s *pipeSession) failLocked() { s.state = pipeFailed; clear(s.secret[:]) }
func (s *pipeSession) verifyReady(frame []byte) error {
	if s == nil {
		return errPipeProof
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != pipeInitSent {
		return errPipeProof
	}
	if len(frame) > pipeMaxFrame || !hmac.Equal(frame, s.expectedLocked("ready", "-", "TORI_PIPE_READY_V1")) {
		s.failLocked()
		return errPipeProof
	}
	s.state = pipeReady
	return nil
}
func (s *pipeSession) newProbe() (string, error) {
	if s == nil {
		return "", errPipeProof
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != pipeReady {
		return "", errPipeProof
	}
	if _, err := rand.Read(s.probe[:]); err != nil || s.probe == [32]byte{} || s.probe == s.launch {
		s.failLocked()
		return "", errPipeProof
	}
	s.state = pipeProbing
	return hex.EncodeToString(s.probe[:]), nil
}
func (s *pipeSession) verifyProbe(frame []byte) error {
	if s == nil {
		return errPipeProof
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != pipeProbing {
		return errPipeProof
	}
	if len(frame) > pipeMaxFrame || !hmac.Equal(frame, s.expectedLocked("probe", hex.EncodeToString(s.probe[:]), "TORI_PIPE_PROBE_V1")) {
		s.failLocked()
		return errPipeProof
	}
	s.state = pipeFinished
	clear(s.secret[:])
	return nil
}
