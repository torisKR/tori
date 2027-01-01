package channels

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/router"
)

func TestToriRaftChannelListUnavailableBeforeDatabase(t *testing.T) {
	reg := router.New("")
	Register(reg, func() *sql.DB {
		t.Fatal("excluded platform read historical mappings")
		return nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/channels/raft", nil)
	route := reg.Lookup(req)
	if route == nil {
		t.Fatal("missing route")
	}
	w := httptest.NewRecorder()
	if err := route.Handler(w, req, nil, false); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusServiceUnavailable ||
		strings.TrimSpace(w.Body.String()) != `{"error":"Raft is unavailable in this independent Tori build.","code":"raft_unavailable"}` {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
