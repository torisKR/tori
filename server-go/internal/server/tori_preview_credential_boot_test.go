package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/routetest"
	"github.com/yetone/alma/server-go/internal/schema"
	"github.com/yetone/alma/server-go/internal/store"
)

// No real credential, path, subprocess, network request or listener is
// used in these tests. A preview-disabled external service must not wake
// Node just because an inherited setting mentions it.
func TestToriPreviewCredentialBootNodeWakeReasons(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
	}{
		{"telegram", `{"telegram":{"enabled":true,"botToken":"fixture"}}`},
		{"discord", `{"discord":{"enabled":true,"botToken":"fixture"}}`},
		{"feishu", `{"feishu":{"enabled":true}}`},
		{"lark", `{"lark":{"enabled":true}}`},
		{"weixin", `{"weixin":{"enabled":true}}`},
		{"raft", `{"raft":{"enabled":true,"credential":"fixture"}}`},
		{"mobileRelay", `{"mobileRelay":{"enabled":true,"serverUrl":"https://example.invalid","connectCode":"fixture"}}`},
		{"team host", `{"team":{"host":{"enabled":true}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := jsonx.Parse([]byte(tc.settings))
			if err != nil {
				t.Fatal(err)
			}
			st, ok := jsonx.AsObject(value)
			if !ok {
				t.Fatal("fixture is not an object")
			}
			t.Setenv("TORI_SOURCE_PREVIEW", "1")
			if got := nodeServiceReason(st, false, false, false, false, false, false, false, false); got != "" {
				t.Fatalf("disabled preview service wakes Node: %q", got)
			}
			for _, nonPreview := range []string{"", "0", "yes"} {
				t.Setenv("TORI_SOURCE_PREVIEW", nonPreview)
				want := tc.name
				if tc.name == "raft" {
					want = "" // excluded even without the source-preview marker
				}
				if got := nodeServiceReason(st, false, false, false, false, false, false, false, false); got != want {
					t.Fatalf("ordinary wake reason %q, want %q", got, want)
				}
			}
		})
	}
}

func TestToriPreviewCredentialBootRetainsRecorderReason(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	value, err := jsonx.Parse([]byte(`{"activityRecorder":{"enabled":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	st, _ := jsonx.AsObject(value)
	if got := nodeServiceReason(st, true, false, false, false, false, false, false, false); got != "activityRecorder" {
		t.Fatalf("unrelated recorder wake reason changed to %q", got)
	}
}

func TestToriPreviewCredentialBootRefsReadIsEmptyWithoutMCPInitialization(t *testing.T) {
	// The absence of a configured MCP service normally causes deferral to
	// Node. Preview must return an authoritative empty local list instead,
	// since the source preview disallows loading MCP servers on boot.
	s := &Server{}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if got, local := s.refsMCPIdle(context.Background()); !local || got == nil || len(got) != 0 {
		t.Fatalf("preview MCP references were not answered with local empty list: %v, local=%v", got, local)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if got, local := s.refsMCPIdle(context.Background()); local || got != nil {
		t.Fatalf("ordinary MCP deferral changed: %v, local=%v", got, local)
	}
}

func TestToriPreviewSchemaBootPreflightPreservesMarker(t *testing.T) {
	for _, disabled := range []string{"1", ""} {
		t.Run("schemaSwitch="+disabled, func(t *testing.T) {
			t.Setenv("TORI_SOURCE_PREVIEW", "1")
			t.Setenv("ALMA_NODE_GEN_SCHEMA", disabled)
			t.Setenv("ALMA_NODE_GEN_OWNER", "")
			t.Setenv("ALMA_NODE_GEN_REGISTRY", "")
			dir := t.TempDir()
			f := filepath.Join(dir, store.DBFile)
			marker := filepath.Join(dir, goStartupDoneFile)
			const malformed = "not a database / fixture only"
			const unfinished = "existing marker / fixture only"
			toriPreviewWrite(t, f, malformed)
			toriPreviewWrite(t, marker, unfinished)
			s := &Server{cfg: Config{DataDir: dir}}

			// Calling the method, rather than Run, isolates the preflight.
			// The old implementation removed the marker before checking
			// the DB, even for the Node-owned schema switch.
			s.migrateSchema(context.Background())
			toriPreviewAssertFile(t, f, malformed)
			toriPreviewAssertFile(t, marker, unfinished)
			if s.DB() != nil || s.early.Load() {
				t.Fatal("invalid fixture was opened or advertised ready")
			}
		})
	}
}

func TestToriPreviewSchemaBootRetainsOrdinarySwitch(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	t.Setenv("ALMA_NODE_GEN_SCHEMA", "1")
	dir := t.TempDir()
	marker := filepath.Join(dir, goStartupDoneFile)
	toriPreviewWrite(t, marker, "old marker")
	s := &Server{cfg: Config{DataDir: dir}}
	s.migrateSchema(context.Background())
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("ordinary schema switch did not clear marker: %v", err)
	}
	if s.earlyWhy != "schema off" || s.DB() != nil || s.early.Load() {
		t.Fatal("ordinary Node-owned schema path changed")
	}
}

// Run must use the fail-closed return, not silently defer the rejection to
// an eager or lazy Node child. A zero-wired Server is deliberate: this test
// exercises only the preflight error path and cannot start any service.
func TestToriPreviewSchemaBootRunRejectsBeforeServices(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	t.Setenv("ALMA_NODE_GEN_SCHEMA", "1")
	dir := t.TempDir()
	path := filepath.Join(dir, store.DBFile)
	marker := filepath.Join(dir, goStartupDoneFile)
	toriPreviewWrite(t, path, "invalid preview fixture")
	toriPreviewWrite(t, marker, "fixture marker")
	s := &Server{cfg: Config{DataDir: dir}}
	if err := s.Run(context.Background()); !errors.Is(err, schema.ErrPreviewLegacyCredentials) {
		t.Fatalf("preview Run must propagate preflight denial, got %v", err)
	}
	toriPreviewAssertFile(t, path, "invalid preview fixture")
	toriPreviewAssertFile(t, marker, "fixture marker")
	if s.DB() != nil || s.early.Load() {
		t.Fatal("rejected run became ready")
	}
}

func TestToriPreviewSchemaBootDisallowsNodeSchemaSwitch(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	for _, flag := range []string{"ALMA_NODE_GEN_SCHEMA", "ALMA_NODE_GEN_OWNER", "ALMA_NODE_GEN_REGISTRY"} {
		t.Run(flag, func(t *testing.T) {
			t.Setenv("ALMA_NODE_GEN_SCHEMA", "")
			t.Setenv("ALMA_NODE_GEN_OWNER", "")
			t.Setenv("ALMA_NODE_GEN_REGISTRY", "")
			t.Setenv(flag, "1")
			dir := t.TempDir()
			marker := filepath.Join(dir, goStartupDoneFile)
			toriPreviewWrite(t, marker, "fixture marker")
			s := &Server{cfg: Config{DataDir: dir}}
			if err := s.Run(context.Background()); err == nil || err.Error() != "Tori source preview requires Go-owned schema migration" {
				t.Fatalf("%s bypassed required Go schema: %v", flag, err)
			}
			toriPreviewAssertFile(t, marker, "fixture marker")
			if _, err := os.Lstat(filepath.Join(dir, store.DBFile)); !os.IsNotExist(err) {
				t.Fatalf("unexpected preview database creation: %v", err)
			}
		})
	}
}

func TestToriPreviewCredentialBootTeamMemberDoesNotWakeNode(t *testing.T) {
	db := routetest.DB(t, `
CREATE TABLE team_membership (
	id INTEGER PRIMARY KEY CHECK (id = 1), host_url TEXT NOT NULL, token TEXT NOT NULL,
	member_id TEXT NOT NULL, name TEXT NOT NULL, email TEXT NOT NULL DEFAULT '', avatar TEXT,
	team_name TEXT NOT NULL DEFAULT '', joined_at TEXT NOT NULL
);
INSERT INTO team_membership (id, host_url, token, member_id, name, joined_at)
VALUES (1, 'https://example.invalid/fixture', 'fixture-not-a-token', 'm', 'fixture', 'j');
`)
	t.Setenv("ALMA_NODE_GEN_LAZY_TEAMMEMBER", "1")
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	s := &Server{db: db}
	if got := s.teamMemberBootNeed(context.Background(), db, nil); got != "" {
		t.Fatalf("preview membership woke Node: %q", got)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if got := s.teamMemberBootNeed(context.Background(), db, nil); got != "team membership" {
		t.Fatalf("ordinary membership wake behavior changed: %q", got)
	}
}
