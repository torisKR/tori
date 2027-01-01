package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/heartbeat"
	"github.com/yetone/alma/server-go/internal/herdr"
	"github.com/yetone/alma/server-go/internal/routetest"
)

// Test only the boot decision and local temp-file probes; deliberately do
// not construct/start the server or child. The fixture belongs to Tori.
func TestToriPreviewBackgroundBootNeed(t *testing.T) {
	t.Setenv("ALMA_NODE_GEN_PLUGIN_SET", "1")
	s := &Server{}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if got := s.lazyBootNeed(context.Background(), nil); got != "" {
		t.Errorf("preview boot requested Node for inherited startup work: %q", got)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	if got := s.lazyBootNeed(context.Background(), nil); got != "plugins (G1 kill switch)" {
		t.Errorf("ordinary boot need changed: %q", got)
	}
}

func TestToriPreviewBackgroundCronProbe(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ALMA_USER_DATA_DIR", dir)
	cronDir := filepath.Join(dir, "cron")
	if err := os.Mkdir(cronDir, 0o700); err != nil {
		t.Fatal(err)
	}
	jobs := filepath.Join(cronDir, "jobs.json")
	toriPreviewWrite(t, jobs, `[{"id":"fixture","enabled":true}]`)
	db := routetest.DB(t, "CREATE TABLE cron_jobs(id); INSERT INTO cron_jobs VALUES ('fixture');")
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if got := cronJobsNeed(db); got != "" {
		t.Errorf("preview cron probe: %q", got)
	}
	toriPreviewAssertFile(t, jobs, `[{"id":"fixture","enabled":true}]`)
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if got := cronJobsNeed(db); got != "cron jobs" {
		t.Errorf("ordinary cron probe: %q", got)
	}
	// The legacy table is another wake path even when jobs.json is absent.
	t.Setenv("ALMA_USER_DATA_DIR", t.TempDir())
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if got := cronJobsNeed(db); got != "" {
		t.Errorf("preview cron table probe: %q", got)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if got := cronJobsNeed(db); got != "cron jobs (legacy table)" {
		t.Errorf("ordinary cron table probe: %q", got)
	}
}

func TestToriPreviewBackgroundHeartbeatAndSkillNeeds(t *testing.T) {
	t.Setenv("ALMA_NODE_GEN_LAZY_HEARTBEATBOOT", "")
	t.Setenv(herdrSkillsKill, "1")
	s := &Server{Heartbeat: &heartbeat.Service{}}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if s.heartbeatSelfStarts() {
		t.Error("preview heartbeat can self-start")
	}
	if got := s.herdrSkillsNeed(context.Background(), nil); got != "" {
		t.Errorf("preview skill probe: %q", got)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if !s.heartbeatSelfStarts() {
		t.Error("ordinary heartbeat self-start changed")
	}
	if got := s.herdrSkillsNeed(context.Background(), nil); got != "herdr skills (no HOME)" {
		t.Errorf("ordinary skill probe: %q", got)
	}
}

func TestToriPreviewBackgroundLegacyTaskFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALMA_NODE_TASK_STORE", "")
	old := filepath.Join(home, ".config", "alma", "tasks")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(old, "tasks.json")
	toriPreviewWrite(t, fixture, `[{"id":"fixture","status":"running"}]`)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if dir := tasksStoreDir(); dir != "" {
		t.Errorf("preview task mirror writes to %q", dir)
	}
	if _, err := idleTaskFile(); err == nil {
		t.Error("preview uses inherited task file")
	}
	if _, ok, err := settleTaskZombies(time.Unix(0, 0)); err != nil || ok {
		t.Errorf("preview zombie cleanup attempted fixture: ok=%v err=%v", ok, err)
	}
	toriPreviewAssertFile(t, fixture, `[{"id":"fixture","status":"running"}]`)
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if dir := tasksStoreDir(); dir != old {
		t.Errorf("ordinary task mirror: %q", dir)
	}
	if got, err := idleTaskFile(); err != nil || got != fixture {
		t.Errorf("ordinary task file: %q, %v", got, err)
	}
}

func TestToriPreviewBackgroundHerdrConstructorNoSharedState(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	t.Setenv("ALMA_GO_HERDR", "1")
	home := t.TempDir()
	own := t.TempDir()
	// No actual Herdr sockets, accounts, processes or user data. The runtime
	// builder must return before even consulting a supplied fixture resolver.
	s := &Server{herdrSvc: &herdr.Service{}}
	rt := s.herdrGoRuntime(herdr.RuntimeOptions{Home: home, DataDir: own, Getenv: func(key string) string {
		t.Fatalf("preview constructor consulted environment for %q", key)
		return ""
	}})
	if rt != nil {
		t.Fatal("preview constructed inherited runtime")
	}
	for _, dir := range []string{home, own} {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("preview constructor touched fixture directory: %d entries, %v", len(entries), err)
		}
	}
}
