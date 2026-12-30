package toripreview

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalOnlyDisabledRoutes(t *testing.T) {
	for _, p := range []string{
		"/api/mobile-relay/enable", "/api/mobile/push-devices", "/API/TEAM",
		"/api/update/install", "/api/cloud-sync/push-snapshot", "/api/chrome-relay/launch-chrome",
		"/api/plugins/updates", "/api/claude-subscription/status", "/api/copilot/tokens",
		"/api/mcp-servers/a/oauth/start", "/api/providers/x/authenticate", "/api/plugin-sign-in/prompts/x",
		"/api/relay", "/api/auth", "/api/share", "/api/daemon", "/api//team/../team/a",
		"/api/%6dobile-relay/enable", "/api/mobile-relay%2fconnect-account",
		"/api/team%252fhost", "/api/team%5chost",
	} {
		t.Run(p, func(t *testing.T) {
			called := false
			h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(200) }), "fixture-only")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("POST", p, nil))
			if called || w.Code != http.StatusForbidden {
				t.Fatalf("blocked %q: downstream=%v status=%d", p, called, w.Code)
			}
		})
	}
}
func TestLocalPreviewHealthAndAllowed(t *testing.T) {
	h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), "fixture-only")
	for _, p := range []string{"/api/health", "/api/threads", "/api/settings", "/api/bots", "/api/rooms/abc", "/api/workspaces/x"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 || w.Header().Get(ProductHeader) != "1" {
			t.Fatalf("allowed %q: status=%d marker=%q", p, w.Code, w.Header().Get(ProductHeader))
		}
		want := ""
		if p == "/api/health" {
			want = "fixture-only"
		}
		if w.Header().Get(InstanceHeader) != want {
			t.Fatalf("unexpected instance header for %s", p)
		}
	}
}
