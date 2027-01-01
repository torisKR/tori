package schema

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/store"
)

// Synthetic pre-constraint schemas, never a real account or database.
const previewOldProviders = `CREATE TABLE providers (
 id TEXT PRIMARY KEY, name TEXT NOT NULL,
 type TEXT NOT NULL CHECK (type IN ('openai', 'anthropic', 'custom')),
 api_key TEXT NOT NULL, models TEXT NOT NULL, base_url TEXT,
 enabled BOOLEAN NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`
const previewMCPServers = `CREATE TABLE mcp_servers (
 id TEXT PRIMARY KEY, registry_id TEXT, name TEXT NOT NULL,
 description TEXT, config TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1,
 status TEXT NOT NULL DEFAULT 'disconnected', last_error TEXT,
 installed_at TEXT NOT NULL, updated_at TEXT NOT NULL)`
const previewOldOAuth = `CREATE TABLE mcp_oauth_tokens (
 id TEXT PRIMARY KEY, server_id TEXT NOT NULL REFERENCES mcp_servers(id),
 authorization_server_url TEXT, resource_url TEXT, client_id TEXT, client_secret TEXT,
 client_id_issued_at INTEGER, client_secret_expires_at INTEGER,
 access_token TEXT, refresh_token TEXT, token_type TEXT, expires_at INTEGER,
 scope TEXT, code_verifier TEXT, last_refresh_at TEXT, last_error_at TEXT,
 last_error TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`
const previewFixtureKey = "synthetic-preview-fixture-value-not-a-credential"

func createPreviewFixture(t *testing.T, path string, queries ...string) {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range queries {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
}

func previewFixtureBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestToriPreviewSchemaRefusesExistingCredentialRowsBeforeDDL(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	fixtures := map[string][]string{
		"old_provider":             {previewOldProviders, `INSERT INTO providers VALUES ('p', 'test', 'custom', '` + previewFixtureKey + `', '[]', NULL, 1, '', '')`},
		"blank_key_provider":       {previewOldProviders, `INSERT INTO providers VALUES ('p', 'test', 'custom', '', '[]', NULL, 1, '', '')`},
		"old_oauth":                {previewMCPServers, `INSERT INTO mcp_servers (id,name,config,installed_at,updated_at) VALUES ('m','t','{}','','')`, previewOldOAuth, `INSERT INTO mcp_oauth_tokens (id,server_id,client_secret,access_token,created_at,updated_at) VALUES ('t','m','` + previewFixtureKey + `','` + previewFixtureKey + `','','')`},
		"mixed_case":               {strings.Replace(previewOldProviders, "providers", `"PrOvIdErS"`, 1), `INSERT INTO "PrOvIdErS" VALUES ('p', 'test', 'custom', '', '[]', NULL, 1, '', '')`},
		"provider_rebuild_remnant": {`CREATE TABLE providers_new (api_key TEXT)`, `INSERT INTO providers_new VALUES ('` + previewFixtureKey + `')`},
		"oauth_rebuild_remnant":    {`CREATE TABLE mcp_oauth_tokens_new (refresh_token TEXT)`, `INSERT INTO mcp_oauth_tokens_new VALUES ('` + previewFixtureKey + `')`},
		"secrets":                  {`CREATE TABLE secrets (encrypted_value TEXT)`, `INSERT INTO secrets VALUES ('` + previewFixtureKey + `')`},
		"named_view":               {`CREATE VIEW providers AS SELECT '' AS api_key WHERE 0`},
		"named_virtual":            {`CREATE VIRTUAL TABLE providers USING fts5(api_key)`},
		"protected_trigger":        {previewOldProviders, `CREATE TRIGGER provider_probe AFTER INSERT ON providers BEGIN SELECT 1; END`},
	}
	for name, queries := range fixtures {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "chat_threads.db")
			createPreviewFixture(t, path, queries...)
			before := previewFixtureBytes(t, path)
			res, err := Migrate(context.Background(), path)
			if !errors.Is(err, ErrPreviewLegacyCredentials) {
				t.Errorf("expected fatal preview migration denial, got %v", err)
			}
			if err != nil && strings.Contains(err.Error(), previewFixtureKey) {
				t.Error("fixture credential value leaked into error")
			}
			if len(res.Pending) != 0 || res.New {
				t.Errorf("unexpected partial migration result: %+v", res)
			}
			if !bytes.Equal(before, previewFixtureBytes(t, path)) {
				t.Error("database changed before rejected migration")
			}
		})
	}
}

func TestToriPreviewSchemaFreshAndEmptyLegacyMigrations(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	for _, legacy := range []bool{false, true} {
		name := "fresh"
		if legacy {
			name = "empty_legacy"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "chat_threads.db")
			if legacy {
				createPreviewFixture(t, path, previewMCPServers, previewOldProviders, previewOldOAuth)
			}
			// Two starts ensure current empty schema remains usable after migration.
			for i := 0; i < 2; i++ {
				res, err := Migrate(context.Background(), path)
				if err != nil {
					t.Fatal(err)
				}
				if len(res.Pending) > 0 {
					t.Fatalf("pending: %v", res.Pending)
				}
				if res.New != (!legacy && i == 0) {
					t.Fatalf("unexpected new flag: %+v", res)
				}
			}
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM providers`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("providers count %d: %v", n, err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM mcp_oauth_tokens`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("OAuth count %d: %v", n, err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_list('mcp_oauth_tokens')`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("OAuth foreign keys %d: %v", n, err)
			}
			if _, err := db.Exec(`INSERT INTO providers (id,name,type,api_key,models,enabled,created_at,updated_at) VALUES ('p','t','new_unknown_type','','[]',1,'','')`); err != nil {
				t.Fatalf("provider constraint still present: %v", err)
			}
		})
	}
}

func TestToriPreviewSchemaNonPreviewLegacyRetainsValues(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	path := filepath.Join(t.TempDir(), "chat_threads.db")
	createPreviewFixture(t, path, previewMCPServers, `INSERT INTO mcp_servers (id,name,config,installed_at,updated_at) VALUES ('m','t','{}','','')`, previewOldProviders, `INSERT INTO providers VALUES ('p','test','custom','`+previewFixtureKey+`','[]',NULL,1,'','')`, previewOldOAuth, `INSERT INTO mcp_oauth_tokens (id,server_id,access_token,refresh_token,created_at,updated_at) VALUES ('t','m','`+previewFixtureKey+`','`+previewFixtureKey+`','','')`)
	if _, err := Migrate(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var api, access, refresh string
	if err := db.QueryRow(`SELECT api_key FROM providers WHERE id='p'`).Scan(&api); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT access_token,refresh_token FROM mcp_oauth_tokens WHERE id='t'`).Scan(&access, &refresh); err != nil {
		t.Fatal(err)
	}
	if api != previewFixtureKey || access != previewFixtureKey || refresh != previewFixtureKey {
		t.Fatal("non-preview legacy synthetic rows were not preserved")
	}
}

func TestToriPreviewSchemaLegacyCopiesGuardedAtMigrationEntry(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	cases := []struct {
		name             string
		queries          []string
		migrate          func(*migrator)
		oldTable         string
		replacementTable string
	}{
		{"provider", []string{previewOldProviders, `INSERT INTO providers VALUES ('p','test','custom','` + previewFixtureKey + `','[]',NULL,1,'','')`}, (*migrator).migrateProvidersTableRemoveTypeConstraint, "providers", "providers_new"},
		{"oauth", []string{previewMCPServers, `INSERT INTO mcp_servers (id,name,config,installed_at,updated_at) VALUES ('m','t','{}','','')`, previewOldOAuth, `INSERT INTO mcp_oauth_tokens(id,server_id,access_token,created_at,updated_at) VALUES ('t','m','` + previewFixtureKey + `','','')`}, (*migrator).migrateMCPOAuthTokensRemoveForeignKey, "mcp_oauth_tokens", "mcp_oauth_tokens_new"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "chat_threads.db")
			createPreviewFixture(t, path, tc.queries...)
			before := previewFixtureBytes(t, path)
			ctx := context.Background()
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := db.Conn(ctx)
			if err != nil {
				db.Close()
				t.Fatal(err)
			}
			m := &migrator{ctx: ctx, conn: conn}
			err = m.run(func() { tc.migrate(m) })
			if !errors.Is(err, ErrPreviewLegacyCredentials) {
				t.Errorf("credential-copy migration was not denied: %v", err)
			}
			if err != nil && strings.Contains(err.Error(), previewFixtureKey) {
				t.Error("fixture credential value leaked into error")
			}
			var n int
			if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM `+tc.oldTable).Scan(&n); err != nil || n != 1 {
				t.Errorf("old rows %d: %v", n, err)
			}
			if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, tc.replacementTable).Scan(&n); err != nil || n != 0 {
				t.Errorf("replacement table count %d: %v", n, err)
			}
			if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
				t.Errorf("transaction was not restored: %v", err)
			} else {
				_, _ = conn.ExecContext(ctx, `ROLLBACK`)
			}
			conn.Close()
			db.Close()
			if !bytes.Equal(before, previewFixtureBytes(t, path)) {
				t.Error("database changed at credential-copy migration entry")
			}
		})
	}
}

func TestToriPreviewSchemaBadFilesDoNotStartMigration(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		t.Run("orphan"+suffix, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "chat_threads.db")
			side := path + suffix
			if err := os.WriteFile(side, []byte("synthetic orphan sidecar"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Migrate(context.Background(), path); err == nil {
				t.Error("migration accepted orphan sidecar")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("main database created or stat failed: %v", err)
			}
			if got := string(previewFixtureBytes(t, side)); got != "synthetic orphan sidecar" {
				t.Error("orphan sidecar changed")
			}
		})
	}
	t.Run("invalid_database", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "chat_threads.db")
		before := []byte("synthetic invalid SQLite file")
		if err := os.WriteFile(path, before, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Migrate(context.Background(), path); err == nil {
			t.Error("migration accepted invalid database")
		}
		if !bytes.Equal(before, previewFixtureBytes(t, path)) {
			t.Error("invalid file changed")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target.db")
		path := filepath.Join(dir, "chat_threads.db")
		createPreviewFixture(t, target, `CREATE TABLE ordinary (id TEXT)`)
		before := previewFixtureBytes(t, target)
		if err := os.Symlink(target, path); err != nil {
			t.Skip("symlink unavailable")
		}
		if _, err := Migrate(context.Background(), path); err == nil {
			t.Error("migration accepted database symlink")
		}
		if !bytes.Equal(before, previewFixtureBytes(t, target)) {
			t.Error("symlink target changed")
		}
	})
}

func TestToriPreviewSchemaReadOnlyCheckSeesUncheckpointedWAL(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chat_threads.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`CREATE TABLE providers (api_key TEXT)`, `PRAGMA wal_checkpoint(TRUNCATE)`, `PRAGMA wal_autocheckpoint=0`, `INSERT INTO providers(api_key) VALUES ('` + previewFixtureKey + `')`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	wal, err := os.Stat(path + "-wal")
	if err != nil || wal.Size() == 0 {
		t.Fatalf("missing uncheckpointed WAL: %v", err)
	}
	mainOnly := filepath.Join(t.TempDir(), "main-only.db")
	if err := os.WriteFile(mainOnly, previewFixtureBytes(t, path), 0o600); err != nil {
		t.Fatal(err)
	}
	// The copied main file has no credential-bearing rows yet; the actual
	// database plus WAL must be denied.
	if err := CheckPreviewDatabase(ctx, mainOnly); err != nil {
		t.Fatalf("checkpointed main-only control: %v", err)
	}
	if err := CheckPreviewDatabase(ctx, path); !errors.Is(err, ErrPreviewLegacyCredentials) {
		t.Errorf("WAL row not denied: %v", err)
	}
}

func TestToriPreviewSchemaCheckDoesNotCreateOrMigrateOnCanceledContext(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := filepath.Join(t.TempDir(), "not-created")
	path := filepath.Join(dir, "chat_threads.db")
	if err := CheckPreviewDatabase(ctx, path); !errors.Is(err, ErrPreviewLegacyCredentials) {
		t.Errorf("canceled preflight result: %v", err)
	}
	if _, err := Migrate(ctx, path); !errors.Is(err, ErrPreviewLegacyCredentials) {
		t.Errorf("canceled migration result: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("canceled migration created parent directory: %v", err)
	}
}
