package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/router"
)

// No server, listener, credentials, home or child is required to answer.
func TestG189RaftStatusIdle(t *testing.T) {
	for _, preview := range []string{"", "0", "1"} {
		t.Setenv("TORI_SOURCE_PREVIEW", preview)
		for _, lazy := range []string{"", "1"} {
			t.Setenv("ALMA_NODE_GEN_LAZY_RAFT", lazy)
			s := &Server{}
			reg := router.New("")
			s.registerRaftIdle(reg)
			req := httptest.NewRequest(http.MethodGet, "/api/raft/status", nil)
			w := httptest.NewRecorder()
			if err := reg.Lookup(req).Handler(w, req, nil, false); err != nil {
				t.Fatalf("unexpected deferral: %v", err)
			}
			if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusServiceUnavailable ||
				got != `{"error":"Raft is unavailable in this independent Tori build.","code":"raft_unavailable"}` {
				t.Fatalf("status=%d body=%s", w.Code, got)
			}
		}
	}
}
