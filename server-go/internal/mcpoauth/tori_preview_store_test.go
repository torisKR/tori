package mcpoauth

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestToriPreviewMCPOAuthStorage(t *testing.T) {
	db := routetest.DB(t, `CREATE TABLE mcp_oauth_tokens (id TEXT PRIMARY KEY, server_id TEXT NOT NULL, client_id TEXT, client_secret TEXT, access_token TEXT, refresh_token TEXT, scope TEXT, code_verifier TEXT, last_error TEXT, expires_at INTEGER, created_at TEXT, updated_at TEXT); INSERT INTO mcp_oauth_tokens VALUES ('r','s','cid','dummy-secret','YWJj','ZGVm','scope','verifier',NULL,NULL,'c','u');`)
	s := store{db: func() *sql.DB { return db }}
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	if v, ok := AccessToken(db, "s"); !ok || v != "abc" {
		t.Fatal("nonpreview token fixture")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if v, ok := AccessToken(db, "s"); !ok || v != "" {
		t.Error("preview exposed token or deferred")
	}
	if v, ok := PrepareState(db, "s", time.Now()); !ok || v != "no_token" {
		t.Error("preview reported usable token or deferred")
	}
	if has, ok := HasRow(db, "s"); !ok || has {
		t.Error("preview exposed row")
	}
	if row, e := s.get("s"); row != nil || e != nil {
		t.Error("preview exposed row")
	}
	if err := s.save("new", []col{{"access_token", "dummy-new"}}); err == nil {
		t.Error("preview saved row")
	}
	if err := s.update("s", []col{{"access_token", "dummy-new"}}); err == nil {
		t.Error("preview updated row")
	}
	if err := s.remove("s"); err == nil {
		t.Error("preview removed row")
	}
	var tok string
	var n int
	if err := db.QueryRow("SELECT access_token FROM mcp_oauth_tokens WHERE server_id='s'").Scan(&tok); err != nil || tok != "YWJj" {
		t.Error("preview mutated original")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM mcp_oauth_tokens").Scan(&n); err != nil || n != 1 {
		t.Error("preview changed row count")
	}
}

func TestToriPreviewMCPOAuthDirectFlows(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	m := &Manager{DB: func() *sql.DB {
		t.Fatal("preview tried to open the OAuth store")
		return nil
	}}
	const url = "https://synthetic.invalid/mcp"
	if state, ok := m.Refresh(context.Background(), "s", url); state != "needs_reauth" || !ok {
		t.Error("preview refresh not stopped")
	}
	if result, ok, err := m.ConnAuth(context.Background(), "s", url, nil, "", ""); result != "" || !ok || err == nil {
		t.Error("preview connection OAuth not denied")
	}
	u, ok := parseURL(url)
	if !ok {
		t.Fatal("invalid test URL")
	}
	if success, why := m.startOAuth(context.Background(), "s", u, false); success || why == "" {
		t.Error("preview interactive OAuth not denied")
	}
}
