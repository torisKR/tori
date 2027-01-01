package schema

import (
	"context"
	"database/sql"
	"errors"
	"os"

	"github.com/yetone/alma/server-go/internal/store"
)

// ErrPreviewLegacyCredentials is a fatal preview preflight failure, not a
// request for Node to retry the migration. Avoid including file names, stored
// values, or untrusted SQLite error strings in the message.
var ErrPreviewLegacyCredentials = errors.New("Tori source preview cannot safely migrate this database; use an isolated empty credential store")

func previewCredentialsDisabled() bool { return os.Getenv("TORI_SOURCE_PREVIEW") == "1" }

// The statements are fixed, contain no credential columns, and return at
// most one constant row. A provider row with a blank API key can still carry
// custom headers, routes, command arguments or environment variables.
type previewCredentialTable struct {
	name, rowQuery string
}

var (
	previewProviders    = previewCredentialTable{"providers", `SELECT 1 FROM main.providers LIMIT 1`}
	previewProvidersNew = previewCredentialTable{"providers_new", `SELECT 1 FROM main.providers_new LIMIT 1`}
	previewOAuth        = previewCredentialTable{"mcp_oauth_tokens", `SELECT 1 FROM main.mcp_oauth_tokens LIMIT 1`}
	previewOAuthNew     = previewCredentialTable{"mcp_oauth_tokens_new", `SELECT 1 FROM main.mcp_oauth_tokens_new LIMIT 1`}
	previewSecrets      = previewCredentialTable{"secrets", `SELECT 1 FROM main.secrets LIMIT 1`}
)

// CheckPreviewDatabase is a scoped credential-table gate before creating or
// opening a read-write DB. It does not establish that the path belongs to
// Tori or that the rest of the database is safe, and cannot exclude a
// concurrent external writer or filesystem replacement after the check.
// SQLite read-only mode deliberately respects WAL data, not immutable mode.
func CheckPreviewDatabase(ctx context.Context, path string) error {
	if !previewCredentialsDisabled() {
		return nil
	}
	if ctx.Err() != nil {
		return ErrPreviewLegacyCredentials
	}
	st, err := os.Lstat(path)
	fresh := errors.Is(err, os.ErrNotExist)
	if !fresh {
		if err != nil || !st.Mode().IsRegular() {
			return ErrPreviewLegacyCredentials
		}
		fresh = st.Size() == 0
	}
	// SQLite might recover or delete these files on open. Do not treat a
	// missing/empty main file with leftover sidecars as a fresh database.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		st, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || fresh || !st.Mode().IsRegular() {
			return ErrPreviewLegacyCredentials
		}
	}
	if fresh {
		return nil
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		return ErrPreviewLegacyCredentials
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return ErrPreviewLegacyCredentials
	}
	defer conn.Close()
	// Read all the targeted tables against a single SQLite snapshot.
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ErrPreviewLegacyCredentials
	}
	defer tx.Rollback()
	for _, table := range []previewCredentialTable{previewProviders, previewProvidersNew, previewOAuth, previewOAuthNew, previewSecrets} {
		if err := checkPreviewCredentialTable(ctx, tx, table); err != nil {
			return ErrPreviewLegacyCredentials
		}
	}
	return nil
}

type previewRowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func checkPreviewCredentialTable(ctx context.Context, q previewRowQuerier, table previewCredentialTable) error {
	var kind string
	err := q.QueryRowContext(ctx, `SELECT type FROM pragma_table_list WHERE schema='main' AND name=? COLLATE NOCASE`, table.name).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || kind != "table" { // views, virtual/shadow tables are not ordinary legacy tables
		return ErrPreviewLegacyCredentials
	}
	var present int
	// The provider constraint probe inserts a temporary row; a legacy trigger
	// must not run on that row or on an empty-table rebuild. The imported
	// schema has no triggers on these tables.
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM main.sqlite_schema WHERE type='trigger' AND tbl_name=? COLLATE NOCASE LIMIT 1`, table.name).Scan(&present); !errors.Is(err, sql.ErrNoRows) {
		return ErrPreviewLegacyCredentials
	}
	if err := q.QueryRowContext(ctx, table.rowQuery).Scan(&present); !errors.Is(err, sql.ErrNoRows) {
		return ErrPreviewLegacyCredentials
	}
	return nil
}

// Recheck under SQLite's write lock at the two inherited raw-copy entry
// points. The preview must never issue the credential-bearing SELECTs, even
// when called directly or a concurrent writer populated a previously empty
// table after the read-only startup check. Ordinary migration code retains its
// original BEGIN statement.
func (m *migrator) beginCredentialMigration(normalBegin string, tables ...previewCredentialTable) {
	if !previewCredentialsDisabled() {
		m.must(normalBegin)
		return
	}
	if _, err := m.conn.ExecContext(m.ctx, `BEGIN IMMEDIATE`); err != nil {
		panic(migErr{ErrPreviewLegacyCredentials})
	}
	for _, table := range tables {
		if err := checkPreviewCredentialTable(m.ctx, m.conn, table); err != nil {
			_, _ = m.conn.ExecContext(context.Background(), `ROLLBACK`)
			panic(migErr{ErrPreviewLegacyCredentials})
		}
	}
}
