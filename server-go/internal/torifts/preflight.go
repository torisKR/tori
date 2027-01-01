// Package torifts contains unhooked first-release preflight and fresh review
// candidates. Inspect is immutable read-only metadata inspection. Separate
// reviewed core/ordinary-only creators may exclusively create a fresh DB;
// no function repairs sidecars, migrates an existing profile or reads chat text.
// The incomplete ordinary review candidate uses a Linux advisory lease, not
// an application/Node authorization or target installer/launch proof.
//
// It MUST NOT be hooked into one startup path in isolation. The caller must
// provide already verified Tori root ownership and exclusive launch access,
// and must revalidate under that same access before any writable open. See
// the integration audit: all Go and Node boot/write/search gates are required.
package torifts

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
)

const Profile = "tori-cjk-scalar-grams-v1:2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc"
const Version = "7"
const DBFile = "chat_threads.db"

// Exact prospective first-release layout; future bootstrap must create
// these atomically. Intentionally no deferred map/contentless conversion
// is accepted until an independently reviewed layout is specified.
const identityDDL = "CREATE TABLE tori_database_identity (key TEXT PRIMARY KEY, value TEXT NOT NULL)"
const metadataDDL = "CREATE TABLE fts_metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL)"
const contentfulDDL = "CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)"

// Evidence is not user input, a persisted flag or an environment switch.
// Integration must establish it from the trusted independent Tori data-root
// guard and exclusive process ownership, and prove both language gates.
// FreshCreationAuthorized must designate this newly/exclusively owned empty
// root (the library additionally verifies emptiness and absence of DB files).
type Evidence struct {
	Root                       string
	RootValidated              bool
	ExclusiveAccess            bool
	CrossLanguageGatesVerified bool
	FreshCreationAuthorized    bool
}

type Action string

const (
	Unavailable     Action = "unavailable"
	InitializeEmpty Action = "initialize-empty" // authorization for reviewed initialization, NOT ready
	Ready           Action = "ready"            // read-only matching generation evidence, NOT a write lease
)

type Result struct {
	Action Action
	Reason string
}

func deny(reason string) Result { return Result{Unavailable, reason} }
func (r Result) Message() string {
	switch r.Action {
	case InitializeEmpty:
		return "Tori FTS: verified empty new profile; reviewed initialization required"
	case Ready:
		return "Tori FTS: matching profile observed read-only; revalidate before opening"
	default:
		if r.Reason == "reindex-required" {
			return "Tori FTS/bootstrap unavailable: compatible Tori tokenizer profile/layout not found; explicit reindex/recovery review required, no automatic migration"
		}
		return "Tori FTS/bootstrap unavailable: use a verified independent Tori profile or review reindex/recovery; no automatic migration"
	}
}

// Inspect is deliberately strict: existing v6, unknown/partial profile,
// zero-byte existing DB, orphan or live sidecars, symlink components, and
// unsupported layout are refused. The read-only URI uses immutable=1 only
// under the caller's exclusive/quiescent evidence and absence of sidecars.
// The filesystem checks are defense-in-depth, not a cross-process lock;
// external writers can still race. No diagnostic includes path/SQL values.
func Inspect(ctx context.Context, e Evidence) Result {
	if !e.RootValidated {
		return deny("ownership-unverified")
	}
	if !e.ExclusiveAccess {
		return deny("exclusive-access-unverified")
	}
	if !e.CrossLanguageGatesVerified {
		return deny("cross-language-gate-unverified")
	}
	if ctx == nil || ctx.Err() != nil {
		return deny("inspection-failed")
	}
	rootInfo, ok := safeRoot(e.Root)
	if !ok {
		return deny("unsafe-path")
	}
	path := filepath.Join(e.Root, DBFile)
	if sidecars(path) {
		return deny("sidecars-present")
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if !e.FreshCreationAuthorized {
			return deny("fresh-creation-unverified")
		}
		entries, err := os.ReadDir(e.Root)
		if err != nil {
			return deny("inspection-failed")
		}
		if len(entries) != 0 {
			return deny("root-not-fresh")
		}
		current, ok := safeRoot(e.Root)
		if !ok || !unchanged(rootInfo, current) || sidecars(path) {
			return deny("state-changed")
		}
		if _, err = os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return deny("state-changed")
		}
		if ctx.Err() != nil {
			return deny("inspection-failed")
		}
		return Result{InitializeEmpty, "fresh-owned-empty"}
	}
	if err != nil || !info.Mode().IsRegular() {
		return deny("unsafe-path")
	}
	if info.Size() == 0 {
		return deny("reindex-required")
	}
	// Recheck the direct database path to avoid following a symlink discovered
	// between directory and file inspection. Do not normalize to a target.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return deny("unsafe-path")
	}
	decision := inspectImmutable(ctx, path)
	if ctx.Err() != nil {
		return deny("inspection-failed")
	}
	currentRoot, ok := safeRoot(e.Root)
	current, err := os.Lstat(path)
	if !ok || err != nil || !current.Mode().IsRegular() || !unchanged(rootInfo, currentRoot) || !unchanged(info, current) || sidecars(path) {
		return deny("state-changed")
	}
	return decision
}
func safeRoot(path string) (os.FileInfo, bool) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != "Tori" || strings.HasPrefix(path, "\\\\") || strings.HasPrefix(path, "//") {
		return nil, false
	}
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, false
	}
	return st, true
}
func sidecars(path string) bool {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			return true
		}
	}
	return false
}
func unchanged(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode()
}

func immutableURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Set("immutable", "1")
	q.Set("_pragma", "query_only(1)")
	q.Set("_timefmt", "sqlite")
	u.RawQuery = q.Encode()
	return u.String()
}
func inspectImmutable(ctx context.Context, path string) Result {
	// The verified pure-Go SQLite wrapper only. No store.Open, native addon,
	// FTS module loading, journaling pragma or external extension here. Schema
	// metadata suffices; never execute MATCH or SELECT any virtual table.
	db, err := ncdriver.Open(immutableURI(path))
	if err != nil {
		return deny("inspection-failed")
	}
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = db.Close()
		return deny("inspection-failed")
	}
	decision := inspectSchema(ctx, tx)
	rollbackErr := tx.Rollback()
	closeErr := db.Close()
	if rollbackErr != nil || closeErr != nil {
		return deny("inspection-failed")
	}
	return decision
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func normalizedDDL(s string) string { return strings.Join(strings.Fields(s), " ") }
func schema(ctx context.Context, q rowQuery, name string) (kind, ddl string, ok bool, err error) {
	var actual string
	err = q.QueryRowContext(ctx, `SELECT name,type,COALESCE(sql,'') FROM main.sqlite_schema WHERE name=? COLLATE NOCASE`, name).Scan(&actual, &kind, &ddl)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	if actual != name {
		return "", "", false, nil
	}
	return kind, normalizedDDL(ddl), true, nil
}
func expectedDDL(ctx context.Context, q rowQuery, name, ddl string) (bool, error) {
	kind, got, ok, err := schema(ctx, q, name)
	return ok && kind == "table" && got == ddl, err
}
func matchesMarker(ctx context.Context, q rowQuery, table, key, want string) (bool, error) {
	// table is selected only by trusted fixed branches, never external input.
	query := ""
	switch table {
	case "tori_database_identity":
		query = `SELECT value FROM main.tori_database_identity WHERE key=? AND typeof(key)='text' AND typeof(value)='text'`
	case "fts_metadata":
		query = `SELECT value FROM main.fts_metadata WHERE key=? AND typeof(key)='text' AND typeof(value)='text'`
	default:
		return false, errors.New("unsupported marker table")
	}
	var value string
	err := q.QueryRowContext(ctx, query, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && value == want, err
}
func inspectSchema(ctx context.Context, q rowQuery) Result {
	// Only ordinary marker tables with exact prospective first-release DDL;
	// views and unknown owners are denied before reading their values.
	for _, x := range []struct{ name, ddl string }{{"tori_database_identity", identityDDL}, {"fts_metadata", metadataDDL}} {
		ok, err := expectedDDL(ctx, q, x.name, x.ddl)
		if err != nil {
			return deny("inspection-failed")
		}
		if !ok {
			return deny("reindex-required")
		}
	}
	var found int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM main.sqlite_schema WHERE type='trigger' AND lower(tbl_name) IN ('tori_database_identity','fts_metadata','chat_messages','messages_fts','messages_fts_map') LIMIT 1`).Scan(&found)
	if err == nil {
		return deny("reindex-required")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return deny("inspection-failed")
	}
	for _, x := range []struct{ table, key, value string }{{"tori_database_identity", "product", "Tori"}, {"fts_metadata", "version", Version}, {"fts_metadata", "tori_message_tokenizer_profile", Profile}, {"fts_metadata", "tori_message_fts_generation", "complete"}} {
		ok, err := matchesMarker(ctx, q, x.table, x.key, x.value)
		if err != nil {
			return deny("inspection-failed")
		}
		if !ok {
			return deny("reindex-required")
		}
	}
	// First release accepts only exact contentful layout; optional map or
	// contentless migration and orphan artifacts are intentionally refused.
	ok, err := expectedDDL(ctx, q, "messages_fts", contentfulDDL)
	if err != nil {
		return deny("inspection-failed")
	}
	if !ok {
		return deny("reindex-required")
	}
	err = q.QueryRowContext(ctx, `SELECT 1 FROM main.fts_metadata WHERE key IN ('fts_map_v1','messages_fts_contentless') LIMIT 1`).Scan(&found)
	if err == nil {
		return deny("reindex-required")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return deny("inspection-failed")
	}
	allowed := map[string]bool{"messages_fts": false, "messages_fts_data": false, "messages_fts_idx": false, "messages_fts_content": false, "messages_fts_docsize": false, "messages_fts_config": false}
	rows, err := q.QueryContext(ctx, `SELECT name,type FROM main.sqlite_schema WHERE substr(lower(name),1,length('messages_fts'))='messages_fts'`)
	if err != nil {
		return deny("inspection-failed")
	}
	for rows.Next() {
		var name, kind string
		if err = rows.Scan(&name, &kind); err != nil {
			rows.Close()
			return deny("inspection-failed")
		}
		seen, known := allowed[name]
		if !known || seen || kind != "table" {
			rows.Close()
			return deny("reindex-required")
		}
		allowed[name] = true
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil || closeErr != nil {
		return deny("inspection-failed")
	}
	for _, seen := range allowed {
		if !seen {
			return deny("reindex-required")
		}
	}
	// Existence only: never select id, content, JSON, or any raw user value.
	kind, ddl, ok, err := schema(ctx, q, "chat_messages")
	if err != nil {
		return deny("inspection-failed")
	}
	if !ok || kind != "table" || !strings.HasPrefix(strings.ToUpper(ddl), "CREATE TABLE ") {
		return deny("reindex-required")
	}
	err = q.QueryRowContext(ctx, `SELECT 1 FROM main.chat_messages LIMIT 1`).Scan(&found)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return deny("inspection-failed")
	}
	// Atomic complete generation marker is required, but consistency of rows
	// and tokenizer implementation must be established by the future bootstrap
	// and exact guarded write paths; this library alone is never release proof.
	return Result{Ready, "verified-current-generation"}
}
