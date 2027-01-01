package heartbeat

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func TestToriPreviewHeartbeatNeverStarts(t *testing.T) {
	const stored = `{"heartbeat":{"enabled":true,"intervalMinutes":15}}`
	for _, kind := range []string{"Start", "SelfStart", "NodeOp", "PutConfig"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", "1")
			s, fs, nl := newService(t, stored)
			switch kind {
			case "Start":
				s.Start()
			case "SelfStart":
				s.SelfStart()
			case "NodeOp":
				s.ServeNode(httptest.NewRecorder(), httptest.NewRequest("POST", NodeBridgePath, strings.NewReader(`{"op":"start"}`)))
			case "PutConfig":
				w := httptest.NewRecorder()
				r := httptest.NewRequest("PUT", "/api/heartbeat/config", nil)
				if err := s.putConfig(w, r, []byte(`{"intervalMinutes":2}`), false); err != nil {
					t.Fatal(err)
				}
				if w.Code != 403 {
					t.Errorf("preview heartbeat PUT: %d", w.Code)
				}
			}
			if s.Started() || s.stopT != nil {
				t.Error("preview heartbeat timer started")
			}
			if nl.count("configure") != 0 {
				t.Error("preview heartbeat configured Node")
			}
			v, _ := fs.Stored(context.Background())
			if got := jsonx.MarshalString(v); got != stored {
				t.Errorf("preview heartbeat changed stored config: %s", got)
			}
		})
	}
}

func TestToriPreviewHeartbeatNonPreviewStarts(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	s, _, _ := newService(t, `{"heartbeat":{"enabled":true,"intervalMinutes":15}}`)
	s.Start()
	if !s.Started() || s.stopT == nil {
		t.Error("ordinary heartbeat start changed")
	}
}
