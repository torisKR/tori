package server

import (
	"net/http"

	"github.com/yetone/alma/server-go/internal/httpx"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/router"
)

func (s *Server) registerRaftIdle(r *router.Registry) {
	r.Handle(http.MethodGet, "/api/raft/status", g22IdleGroup, false, s.raftStatusIdle)
}

// Always answer locally when this route is selected, without checking an
// old bridge instance, settings, Node readiness, or ownership switches.
func (s *Server) raftStatusIdle(w http.ResponseWriter, r *http.Request, _ []byte, _ bool) error {
	o := jsonx.NewObject()
	o.Set("error", "Raft is unavailable in this independent Tori build.")
	o.Set("code", "raft_unavailable")
	httpx.JSON(w, r, http.StatusServiceUnavailable, o)
	return nil
}
