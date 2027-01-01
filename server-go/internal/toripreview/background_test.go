package toripreview

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestToriPreviewBackgroundRoutes(t *testing.T) {
	t.Run("ordinary threads routes", func(t *testing.T) {
		for _, p := range []string{"/api/threads", "/api/threads/fixture/messages", "/api/threads/fixture/loopish", "/api/tts-extra", "/api/cron-extra"} {
			if BlockedPath(p) {
				t.Errorf("blocked unrelated route %s", p)
			}
		}
	})
	for _, p := range []string{"/api/cron", "/api/cron/jobs/fixture", "/api/heartbeat/config", "/api/personal/state", "/api/activity-recorder/status", "/api/skills", "/api/skills-path", "/api/plugins-path", "/api/tts", "/api/tts/config", "/api/loops", "/api/threads/fixture/loop", "/API/THREADS/fixture/SCHEDULED-SEND", "/api/threads/fixture/loop/anything", "/api/threads/foo%2fbar/loop", "/api/threads/foo%2Fbar/scheduled-send"} {
		for _, m := range []string{"GET", "PUT", "POST", "DELETE"} {
			t.Run(m+" "+p, func(t *testing.T) {
				calls := 0
				h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }), "synthetic")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(m, p, nil))
				if calls != 0 || w.Code != 403 {
					t.Fatalf("downstream=%d, status=%d", calls, w.Code)
				}
			})
		}
	}
}
