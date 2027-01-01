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

// Test both reads and writes before dispatch: a deferred downstream Go
// handler may proxy to Node, which is not a safe substitute for this boundary.
func TestCredentialRoutesDeniedInPreview(t *testing.T) {
	paths := []string{
		"/api/secrets", "/api/secrets/", "/api/secrets/FIXTURE",
		"/api/providers", "/api/providers/x", "/api/providers/x/accounts", "/api/providers/x/models/fetch",
		"/api/mcp-servers", "/api/mcp-servers/x", "/api/mcp-servers/x/oauth/status",
		"/api/email/accounts", "/api/email/accounts/x/check", "/api/email/inbox/x/send",
		"/api/weixin/qrcode", "/api/weixin/status",
		"/api/webhooks", "/api/webhooks/x/secret", "/api/webhooks/x/rotate",
		"/api/remote-hosts", "/api/remote-hosts/ssh-config", "/api/remote-hosts/x/test",
		"/api/herdr/accounts", "/api/herdr/accounts/x",
		"/api/settings", "/api/settings/test-proxy", "/api/settings/test-telegram",
		"/api/data/export?providers=true", "/api/data/import",
		"/api/feishu/connect/start", "/api/feishu/connect/state",
		"/api/dingtalk", "/api/dingtalk/restart", "/api/DINGTALK/chats/x/send",
		"/api/discord", "/api/discord/servers", "/api/discord/channels/x/send", "/api/discord/dm",
		"/api/telegram", "/api/telegram/", "/api/telegram/send", "/api/%74elegram/status",
		"/api/raft", "/api/raft/status", "/api/raft%2fstatus", "/api/lark", "/api/lark/connect/start",
		"/api/plugins", "/api/plugins/x/settings", "/api/plugins/x",
		"/ws/settings", "/ws/settings/", "/WS/SETTINGS", "/ws/%73ettings",
		"/API/PrOvIdErS/x", "/api/%73ecrets/FIXTURE", "/api/providers%2fx",
		"/api/mcp-servers%252fx", "/api/settings%5ctest-proxy", "/api/settings%00",
		"/api/x/../settings", "/api/x/%2e%2e/settings", "/api//secrets",
	}
	for _, method := range []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions,
	} {
		for _, p := range paths {
			t.Run(method+" "+p, func(t *testing.T) {
				calls := 0
				h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls++
					w.WriteHeader(http.StatusOK)
				}), "fixture-only")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, p, nil))
				if calls != 0 || w.Code != http.StatusForbidden {
					t.Fatalf("blocked %q: downstream=%d status=%d", p, calls, w.Code)
				}
				if got := w.Header().Get("Content-Type"); got != "application/json" {
					t.Fatalf("unexpected content type %q", got)
				}
				if got := w.Header().Get(InstanceHeader); got != "" {
					t.Fatalf("instance header disclosed: %q", got)
				}
				if got := w.Body.String(); got != "{\"error\":\"Unavailable in Tori local source preview\"}\n" {
					t.Fatalf("unexpected response %q", got)
				}
			})
		}
	}

	t.Run("settings websocket upgrade", func(t *testing.T) {
		h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("credential-bearing settings upgrade reached downstream")
		}), "fixture-only")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ws/settings", nil)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("Sec-WebSocket-Version", "13")
		req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("settings upgrade status=%d", w.Code)
		}
	})
}

func TestLocalPreviewHealthAndAllowed(t *testing.T) {
	h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), "fixture-only")
	for _, p := range []string{"/api/health", "/api/threads", "/api/bots", "/api/rooms/abc", "/api/workspaces/x", "/api/data/reclaim", "/api/providers-extra", "/api/herdr/archive", "/api/threads?q=/api/secrets", "/ws/threads", "/api/telegram-extra", "/api/discordance", "/api/raft-local", "/api/dingtalk-extra", "/api/lark-local"} {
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
