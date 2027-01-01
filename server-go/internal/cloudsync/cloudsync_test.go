package cloudsync

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/alma/server-go/internal/router"
	"github.com/yetone/alma/server-go/internal/toripreview"
)

func TestCloudSyncUnavailableNoLegacyWritesOrDisclosure(t *testing.T) {
	for _, present := range []bool{false, true} {
		name := "absent"
		if present {
			name = "existing"
		}
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			config := filepath.Join(home, ".config", "alma", "cloud-sync.json")
			target := filepath.Join(home, "synthetic-cloud")
			snapshot := filepath.Join(target, "snapshot.json")
			original := []byte("{\"enabled\":true,\"syncDir\":\"synthetic-secret-marker\"}")
			originalSnapshot := []byte("synthetic snapshot sentinel")
			if present {
				if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(config, original, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(target, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(snapshot, originalSnapshot, 0600); err != nil {
					t.Fatal(err)
				}
			}
			reg := router.New("")
			Register(reg, func() *sql.DB { t.Fatal("DB callback invoked"); return nil })
			cases := []struct{ method, route string }{
				{http.MethodGet, "/api/cloud-sync/state"},
				{http.MethodPost, "/api/cloud-sync/enable"},
				{http.MethodPost, "/api/cloud-sync/disable"},
				{http.MethodPost, "/api/cloud-sync/push-snapshot"},
			}
			for _, tc := range cases {
				for _, malformed := range []bool{false, true} {
					req := httptest.NewRequest(tc.method, tc.route, nil)
					rt := reg.Lookup(req)
					if rt == nil {
						t.Fatalf("missing route %s", tc.route)
					}
					w := httptest.NewRecorder()
					var payload []byte
					if malformed {
						payload = []byte("{invalid secret")
					} else {
						payload = []byte(`{"syncDir":"synthetic-marker"}`)
					}
					if err := rt.Handler(w, req, payload, malformed); err != nil {
						t.Fatalf("unexpected defer/error: %v", err)
					}
					want := `{"error":"Cloud sync is unavailable in this independent Tori build.","code":"cloud_sync_unavailable"}`
					if w.Code != 503 || w.Body.String() != want {
						t.Fatalf("%s: %d %s", tc.route, w.Code, w.Body)
					}
				}
			}
			if present {
				b, err := os.ReadFile(config)
				if err != nil || !bytes.Equal(b, original) {
					t.Fatal("legacy fixture config modified")
				}
				b, err = os.ReadFile(snapshot)
				if err != nil || !bytes.Equal(b, originalSnapshot) {
					t.Fatal("legacy fixture snapshot modified")
				}
			} else {
				entries, err := os.ReadDir(home)
				if err != nil || len(entries) != 0 {
					t.Fatal("unexpected files created")
				}
			}
		})
	}
}

func TestCloudSyncPreviewDenialBeforeDispatch(t *testing.T) {
	for _, route := range []string{"state", "enable", "disable", "push-snapshot"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			t.Run(method+"/"+route, func(t *testing.T) {
				h := toripreview.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Fatal("preview request reached downstream cloud sync handler")
				}), "fixture-only")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, "/api/cloud-sync/"+route, nil))
				if w.Code != http.StatusForbidden || w.Body.String() != "{\"error\":\"Unavailable in Tori local source preview\"}\n" {
					t.Fatalf("preview refusal changed: %d %s", w.Code, w.Body)
				}
			})
		}
	}
}
