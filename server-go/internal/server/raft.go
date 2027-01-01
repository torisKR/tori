package server

import (
	"strings"

	"github.com/yetone/alma/server-go/internal/router"
)

// The optional Raft integration is excluded from this independent build.
// Remove inherited ownership switches rather than exposing a legacy path to
// the removed Node SDK or the unlinked Go bridge.
func raftChildEnv(env []string, _ *router.Registry) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "ALMA_GO_RAFT_OWNED=") && !strings.HasPrefix(kv, "ALMA_NODE_RAFT_BOT=") {
			out = append(out, kv)
		}
	}
	return out
}

// Keep the old lazy-service argument explicit: this product never owns Raft.
func (s *Server) raftGo() bool { return false }
