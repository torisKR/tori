package cron

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func TestToriPreviewCronServiceNeverStarts(t *testing.T) {
	for _, kind := range []string{"Start", "SelfStart", "NodeOp"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", "1")
			dir := filepath.Join(t.TempDir(), "never-create")
			s := &Service{} // no dial URL, DB, Node, auth, or user data
			t.Cleanup(s.Stop)
			switch kind {
			case "Start":
				s.Start(dir, "UTC")
			case "SelfStart":
				s.SelfStart(dir, "UTC")
			case "NodeOp":
				b := jsonx.NewObject()
				b.Set("dir", dir)
				b.Set("timezone", "UTC")
				s.nodeOp("start", b)
			}
			if s.Started() || s.ws != nil || s.wsHold() != nil || s.watchdog != nil {
				t.Error("preview cron armed scheduler or socket")
			}
			if _, err := os.Lstat(dir); !os.IsNotExist(err) {
				t.Errorf("preview cron touched fixture directory: %v", err)
			}
		})
	}
}

func TestToriPreviewCronNonPreviewStarts(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	s := &Service{}
	t.Cleanup(s.Stop)
	s.SelfStart(t.TempDir(), "UTC")
	if !s.Started() || s.watchdog == nil {
		t.Error("ordinary self-start behavior changed")
	}
}
