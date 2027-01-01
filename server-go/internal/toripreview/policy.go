// Package toripreview implements a deliberately narrow, local source-preview
// HTTP boundary. It is not a complete authorization or network sandbox.
package toripreview

import (
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

const ProductHeader = "X-Tori-Source-Preview"
const InstanceHeader = "X-Tori-Instance"

// BackgroundDisabled applies only to Tori's local source preview. The command
// entrypoint sets the marker unconditionally; an ordinary library caller can
// retain the inherited scheduler behavior outside the source preview.
func BackgroundDisabled() bool { return os.Getenv("TORI_SOURCE_PREVIEW") == "1" }

var blocked = []string{
	"/api/mobile-relay", "/api/mobile", "/api/team", "/api/update",
	"/api/cloud-sync", "/api/chrome-relay", "/api/plugins/updates",
	"/api/claude-subscription", "/api/copilot", "/api/relay", "/api/auth",
	"/api/plugin-sign-in", "/api/share", "/api/daemon",
	"/api/poppy", "/api/support", "/api/cards/share", "/api/cards/shares", "/api/browser-relay",
	// These families expose or mutate credentials, or manage credential-backed
	// external connections. Deny the whole family before Go can dispatch or
	// defer to Node: GET may expose stored values and mutation methods may
	// persist values even without secure storage. Keep in sync with the
	// Tori preview middleware in electron/server.ts.
	"/api/secrets", "/api/providers", "/api/mcp-servers", "/api/settings",
	"/api/data/import", "/api/data/export", "/api/email", "/api/weixin",
	"/api/webhooks", "/api/remote-hosts", "/api/herdr/accounts", "/api/feishu", "/api/plugins",
	"/api/dingtalk", "/api/discord", "/api/telegram", "/api/raft", "/api/lark",
	// The source preview must not resume existing automated jobs or open
	// unverified personal, recorder, plugin, skill and speech resources.
	"/api/cron", "/api/heartbeat", "/api/personal", "/api/activity-recorder",
	"/api/skills", "/api/skills-path", "/api/plugins-path", "/api/tts", "/api/loops",
	// Settings resync broadcasts stored settings over upgraded HTTP.
	"/ws/settings",
}

// BlockedPath handles decoded URL.Path (net/http already URL-decoded it).
// Normalize case; reject repeated separators, ambiguous encoding or
// Windows separator forms. These are local preview-disabled API surfaces,
// not a claim that all other APIs are safe or publicly exposed.
func BlockedPath(p string) bool {
	if strings.ContainsAny(p, "%\\\x00") {
		return true
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	if strings.Contains(p, "//") {
		return true
	}
	p = strings.ToLower(path.Clean(p))
	if blockedThreadAutomationSegments(strings.Split(strings.TrimPrefix(p, "/"), "/")) {
		return true
	}
	for _, prefix := range blocked {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "oauth" || segment == "authenticate" || segment == "sign-in" {
			return true
		}
	}
	return false
}

// Express can decode a slash in an otherwise single path parameter. Check the
// originally separated segments as well as the decoded Go path, so a request
// with an encoded slash in the thread id cannot reach either router's
// inherited loop/scheduled-send handlers. This is not an authorization check.
func blockedThreadAutomationSegments(parts []string) bool {
	return len(parts) >= 4 && strings.EqualFold(parts[0], "api") &&
		strings.EqualFold(parts[1], "threads") && parts[2] != "" &&
		(strings.EqualFold(parts[3], "loop") || strings.EqualFold(parts[3], "scheduled-send"))
}

func blockedEscapedThreadAutomation(u *url.URL) bool {
	parts := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil {
			return true
		}
		parts[i] = decoded
	}
	return blockedThreadAutomationSegments(parts)
}

// Wrap disables selected remote, update, login and credential routes before
// an API handler.
// The marker is for matching an owned local process during startup, not a
// secret credential; only advertise it on health responses.
func Wrap(next http.Handler, instance string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if BlockedPath(r.URL.Path) || blockedEscapedThreadAutomation(r.URL) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("{\"error\":\"Unavailable in Tori local source preview\"}\n"))
			return
		}
		w.Header().Set(ProductHeader, "1")
		if r.URL.Path == "/api/health" && instance != "" {
			w.Header().Set(InstanceHeader, instance)
		}
		next.ServeHTTP(w, r)
	})
}
