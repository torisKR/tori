package torifts

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

// CoreGeneration and CoreScope intentionally do NOT satisfy Inspect's
// production generation-complete condition. The core candidate is missing the
// full, independently reviewed application schema and Go+Node callsite gates.
// It may never be promoted or reused automatically as an app database.
const CoreGeneration = "core-candidate-complete"
const CoreScope = "fts-core-candidate-only"

type CoreInitAction string

const (
	CoreInitializationUnavailable CoreInitAction = "unavailable"
	CoreCandidateInitialized      CoreInitAction = "core-candidate-initialized"
)

type CoreInitResult struct {
	Action CoreInitAction
	Reason string
	// Committed is true only after the candidate transaction reported success.
	// A post-commit observation failure returns unavailable WITH Committed true.
	Committed   bool
	ReadyForApp bool // always false; explicit defense against treating core as app-ready
}

func coreUnavailable(reason string, committed bool) CoreInitResult {
	return CoreInitResult{Action: CoreInitializationUnavailable, Reason: reason, Committed: committed, ReadyForApp: false}
}

// Core chat tables retain exact column/foreign-key definitions from the
// reviewed baseline schema/tables.go. IF NOT EXISTS is deliberately omitted:
// this initializer accepts only a newly exclusively created empty file. This
// is NOT the full application's base schema or migration set.
const coreThreadsDDL = `CREATE TABLE chat_threads (
 id TEXT PRIMARY KEY,
 title TEXT NOT NULL,
 model TEXT,
 is_generating BOOLEAN DEFAULT FALSE,
 reasoning_effort TEXT DEFAULT 'medium',
 metadata TEXT DEFAULT '{}',
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
)`
const coreMessagesDDL = `CREATE TABLE chat_messages (
 id TEXT PRIMARY KEY,
 thread_id TEXT NOT NULL,
 parent_id TEXT,
 slot_id TEXT,
 depth INTEGER NOT NULL DEFAULT 0,
 message TEXT NOT NULL,
 timestamp TEXT NOT NULL,
 metadata TEXT DEFAULT '{}',
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 FOREIGN KEY (thread_id) REFERENCES chat_threads(id) ON DELETE CASCADE
)`

// InitializeFreshCoreCandidate is an UNHOOKED review library for a prospective
// isolated first-release bootstrap. It creates only a fresh, explicitly
// authorized empty Tori root's core candidate DB. It does not run existing
// schema.Migrate, import, reindex, or accept old/partial databases. It never
// deletes failed placeholders or sidecars. The trusted external exclusive
// access required by Evidence must remain held through this call. The
// descriptor-relative exclusive create plus identity checks are defense in
// depth; SQLite still opens a path, so this is not a substitute for the
// cross-process lock/TOCTOU review before production integration.
func InitializeFreshCoreCandidate(ctx context.Context, e Evidence) CoreInitResult {
	return initializeFreshCoreCandidate(ctx, e, nil)
}

// Only package tests can inject stage failures. No user-supplied callbacks,
// arbitrary SQL, schema migrations, or transaction objects cross the API.
func initializeFreshCoreCandidate(ctx context.Context, e Evidence, fault func(string) error) CoreInitResult {
	return initializeFreshCandidate(ctx, e, fault, nil)
}

// The ordinary80 branch is reachable only through the explicit advisory
// review lease API. Core behavior and the existing caller proof remain intact.
func initializeFreshCandidate(ctx context.Context, e Evidence, fault func(string) error, lease *FreshOrdinaryLease) (result CoreInitResult) {
	if lease == nil {
		pre := Inspect(ctx, e)
		if pre.Action != InitializeEmpty {
			return coreUnavailable("preflight-"+pre.Reason, false)
		}
	} else if !lease.freshLocked(ctx) || e.Root != lease.rootPath {
		return coreUnavailable("review-lease-or-fresh-root-unverified", false)
	}
	step := func(name string) bool {
		if ctx == nil || ctx.Err() != nil {
			return false
		}
		if fault != nil && fault(name) != nil {
			return false
		}
		return ctx.Err() == nil
	}
	// Private test seam: exercise replacement after the opaque lease check,
	// before opening the named root. Production callers cannot inject faults.
	if lease != nil && !step("before-review-root-open") {
		return coreUnavailable("state-changed", false)
	}
	rootInfo, ok := safeRoot(e.Root)
	if !ok {
		return coreUnavailable("state-changed", false)
	}
	root, err := os.OpenRoot(e.Root)
	if err != nil {
		return coreUnavailable("state-changed", false)
	}
	defer root.Close()
	actualRoot, err := root.Stat(".")
	if err != nil || !os.SameFile(rootInfo, actualRoot) {
		return coreUnavailable("state-changed", false)
	}
	// A new named-root observation and the descriptor opened from that path
	// must both be the exact inode already held by the one-use review lease.
	// Agreement with each other is insufficient after a pathname replacement.
	if lease != nil && (lease.rootInfo == nil || !os.SameFile(lease.rootInfo, rootInfo) || !os.SameFile(lease.rootInfo, actualRoot)) {
		return coreUnavailable("state-changed", false)
	}
	path := filepath.Join(e.Root, DBFile)
	entries, err := os.ReadDir(e.Root)
	if err != nil || len(entries) != 0 || sidecars(path) {
		return coreUnavailable("state-changed", false)
	}
	if !step("before-exclusive-create") {
		return coreUnavailable("initialization-failed", false)
	}
	// Recheck the held descriptor, exact named root and fresh empty state
	// immediately before the first mutation. os.Root remains bound to the
	// checked inode even if a later hostile same-user rename occurs; the
	// existing path-based SQLite open still needs production handoff proof.
	if lease != nil && !lease.freshLocked(ctx) {
		return coreUnavailable("state-changed", false)
	}
	// O_EXCL refuses an existing path, including a symlink placed after the
	// preflight. os.Root keeps creation relative to the verified directory.
	file, err := root.OpenFile(DBFile, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return coreUnavailable("exclusive-create-failed", false)
	}
	created, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil || closeErr != nil || !created.Mode().IsRegular() || lease != nil && !lease.privateCreated(root, created) {
		return coreUnavailable("state-changed", false)
	}
	if !step("after-exclusive-create") {
		return coreUnavailable("initialization-failed", false)
	}
	if !createdStable(e.Root, root, rootInfo, created, true) || lease != nil && !lease.stableLocked() {
		return coreUnavailable("state-changed", false)
	}
	// This is the newly-created file only. mode=rw will not create a missing
	// path; unlike the inherited store.Open it does not set WAL or migrate.
	db, err := ncdriver.Open(coreRWURI(path), fts5.Register)
	if err != nil {
		return coreUnavailable("initialization-failed", false)
	}
	db.SetMaxOpenConns(1)
	dbClosed := false
	defer func() {
		if dbClosed {
			return
		}
		if err := db.Close(); err != nil {
			result = coreUnavailable("close-unverified", result.Committed)
		}
	}()
	var journal string
	if err = db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal); err != nil || journal != "delete" {
		return coreUnavailable("initialization-failed", false)
	}
	if !createdStable(e.Root, root, rootInfo, created, true) || lease != nil && !lease.stableLocked() {
		return coreUnavailable("state-changed", false)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return coreUnavailable("initialization-failed", false)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	exec := func(q string, args ...any) bool { _, err := tx.ExecContext(ctx, q, args...); return err == nil }
	scope, generation := CoreScope, CoreGeneration
	if lease == nil {
		if !exec(coreThreadsDDL) || !exec(coreMessagesDDL) {
			return coreUnavailable("initialization-failed", false)
		}
	} else {
		scope, generation = OrdinaryReviewScope, OrdinaryReviewGeneration
		// Only the exact fixed ordinary declarations; never schema.Migrate.
		// Confirm both empty transaction and foreign-key enforcement.
		var n, fk int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&n); err != nil || n != 0 {
			return coreUnavailable("initialization-failed", false)
		}
		if err = tx.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
			return coreUnavailable("initialization-failed", false)
		}
		if !applyOrdinary80(ctx, tx) {
			return coreUnavailable("initialization-failed", false)
		}
	}
	if !step("after-base-schema") {
		return coreUnavailable("initialization-failed", false)
	}
	if lease == nil {
		if !exec(contentfulDDL) || !step("after-fts-schema") {
			return coreUnavailable("initialization-failed", false)
		}
		if !exec(identityDDL) || !exec(metadataDDL) || !exec(`INSERT INTO tori_database_identity(key,value) VALUES ('product',?),('bootstrap_scope',?)`, "Tori", scope) || !exec(`INSERT INTO fts_metadata(key,value) VALUES ('version',?),('tori_message_tokenizer_profile',?),('tori_message_fts_generation',?)`, Version, Profile, generation) {
			return coreUnavailable("initialization-failed", false)
		}
	} else {
		statements := ordinaryReviewFTSStatements()
		if !applyOrdinaryReviewStatements(ctx, tx, statements[:1]) || !step("after-fts-schema") || !applyOrdinaryReviewStatements(ctx, tx, statements[1:]) {
			return coreUnavailable("initialization-failed", false)
		}
	}
	if !step("after-profile-markers") || !step("before-commit") {
		return coreUnavailable("initialization-failed", false)
	}
	// Validate the entire fresh candidate inside the same transaction,
	// before a commit can expose even the deliberately incomplete marker.
	if lease != nil && !observeOrdinaryReview(ctx, tx) {
		return coreUnavailable("ordinary-schema-unverified", false)
	}
	// Verify the named main file/root still identify our creation before commit.
	// The transaction's own rollback journal is expected during this step.
	if !commitStateSafe(e.Root, root, rootInfo, created) || lease != nil && !lease.commitPrivateLocked(root) {
		return coreUnavailable("state-changed", false)
	}
	if err = tx.Commit(); err != nil {
		return coreUnavailable("commit-unverified", false)
	}
	committed = true
	dbClosed = true
	if err = db.Close(); err != nil {
		return coreUnavailable("close-unverified", true)
	}
	// The connection is closed before any immutable observation. A completed
	// CORE profile is deliberately refused by the full-app Inspect gate.
	if !step("after-commit") || !createdStable(e.Root, root, rootInfo, created, false) || lease != nil && !lease.committedPrivateLocked(root) {
		return coreUnavailable("committed-observation-unverified", true)
	}
	before, statErr := os.Lstat(path)
	beforeRoot, rootOK := safeRoot(e.Root)
	if statErr != nil || !rootOK {
		return coreUnavailable("committed-observation-unverified", true)
	}
	observed := false
	if lease == nil {
		observed = observeCoreCandidate(ctx, path)
	} else {
		observed = observeOrdinaryReviewFile(ctx, path)
	}
	if !observed {
		return coreUnavailable("committed-observation-unverified", true)
	}
	after, statErr := os.Lstat(path)
	afterRoot, rootOK := safeRoot(e.Root)
	if statErr != nil || !rootOK || !unchanged(before, after) || !unchanged(beforeRoot, afterRoot) || !createdStable(e.Root, root, rootInfo, created, false) || lease != nil && !lease.committedPrivateLocked(root) {
		return coreUnavailable("committed-observation-unverified", true)
	}
	return CoreInitResult{Action: CoreCandidateInitialized, Reason: generation, Committed: true, ReadyForApp: false}
}

func createdIdentityStable(rootPath string, root *os.Root, rootInfo, created os.FileInfo) bool {
	currentRoot, ok := safeRoot(rootPath)
	if !ok || !os.SameFile(rootInfo, currentRoot) {
		return false
	}
	byRoot, err := root.Lstat(DBFile)
	if err != nil || !byRoot.Mode().IsRegular() || !os.SameFile(created, byRoot) {
		return false
	}
	named, err := os.Lstat(filepath.Join(rootPath, DBFile))
	return err == nil && named.Mode().IsRegular() && os.SameFile(created, named)
}

// During our DELETE-journal transaction only the main file and its ordinary
// rollback journal may exist. WAL/SHM or unrelated root entries introduced
// after the initial check invalidate the candidate before commit. This is not
// proof that an arbitrary outside writer cannot race the final check.
func commitStateSafe(rootPath string, root *os.Root, rootInfo, created os.FileInfo) bool {
	if !createdIdentityStable(rootPath, root, rootInfo, created) {
		return false
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		return false
	}
	mainSeen := false
	for _, entry := range entries {
		switch entry.Name() {
		case DBFile:
			mainSeen = true
		case DBFile + "-journal":
			st, err := root.Lstat(entry.Name())
			if err != nil || !st.Mode().IsRegular() {
				return false
			}
		default:
			return false
		}
	}
	return mainSeen
}
func createdStable(rootPath string, root *os.Root, rootInfo, created os.FileInfo, requireZero bool) bool {
	if !createdIdentityStable(rootPath, root, rootInfo, created) || sidecars(filepath.Join(rootPath, DBFile)) {
		return false
	}
	file, err := root.Lstat(DBFile)
	if err != nil || requireZero && file.Size() != 0 {
		return false
	}
	entries, err := os.ReadDir(rootPath)
	return err == nil && len(entries) == 1 && entries[0].Name() == DBFile
}
func coreRWURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := url.Values{}
	q.Set("mode", "rw")
	q.Set("_txlock", "immediate")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(FULL)")
	q.Set("_timefmt", "sqlite")
	u.RawQuery = q.Encode()
	return u.String()
}
func observeCoreCandidate(ctx context.Context, path string) bool {
	if ctx == nil || ctx.Err() != nil || sidecars(path) {
		return false
	}
	// Only a candidate just committed by this fresh-only initializer reaches
	// this observer. FTS registration is not added to existing-profile Inspect.
	db, err := ncdriver.Open(immutableURI(path), fts5.Register)
	if err != nil {
		return false
	}
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = db.Close()
		return false
	}
	ok := true
	for _, x := range []struct{ name, ddl string }{{"chat_threads", normalizedDDL(coreThreadsDDL)}, {"chat_messages", normalizedDDL(coreMessagesDDL)}, {"messages_fts", contentfulDDL}, {"tori_database_identity", identityDDL}, {"fts_metadata", metadataDDL}} {
		matches, e := expectedDDL(ctx, tx, x.name, x.ddl)
		if e != nil || !matches {
			ok = false
			break
		}
	}
	if ok {
		for _, x := range []struct{ table, key, value string }{{"tori_database_identity", "product", "Tori"}, {"tori_database_identity", "bootstrap_scope", CoreScope}, {"fts_metadata", "version", Version}, {"fts_metadata", "tori_message_tokenizer_profile", Profile}, {"fts_metadata", "tori_message_fts_generation", CoreGeneration}} {
			matches, e := matchesMarker(ctx, tx, x.table, x.key, x.value)
			if e != nil || !matches {
				ok = false
				break
			}
		}
	}
	if ok {
		var found int
		for _, query := range []string{`SELECT 1 FROM main.chat_threads LIMIT 1`, `SELECT 1 FROM main.chat_messages LIMIT 1`} {
			if e := tx.QueryRowContext(ctx, query).Scan(&found); !errors.Is(e, sql.ErrNoRows) {
				ok = false
				break
			}
		}
	}
	if ok {
		ok = observeFreshFTS(ctx, tx)
	}
	rollbackErr := tx.Rollback()
	closeErr := db.Close()
	return ok && rollbackErr == nil && closeErr == nil
}

// The fresh FTS virtual table includes SQLite-owned shadow tables. Observing
// only its sqlite_schema entry and empty raw chat tables would accept a
// missing shadow or an unrelated indexed row. Compare the known exact FTS
// namespace and empty internal metadata with a tiny, entirely in-memory
// reference created by the same pinned driver and the same fixed DDL. This
// avoids freezing opaque FTS internals beyond the reviewed driver's version.
// It is still only fresh-core layout evidence, not arbitrary DB integrity,
// full-application schema, tokenizer behavior or a production write lease.
func observeFreshFTS(ctx context.Context, candidate rowQuery) (ok bool) {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	reference, err := ncdriver.Open(":memory:", fts5.Register)
	if err != nil {
		return false
	}
	reference.SetMaxOpenConns(1)
	defer func() {
		if reference.Close() != nil {
			ok = false
		}
	}()
	if !reviewMemoryTemp(ctx, reference) {
		return false
	}
	if _, err = reference.ExecContext(ctx, contentfulDDL); err != nil {
		return false
	}
	// Verify the known virtual table and five ordinary shadow tables, with
	// exact spelling, kind and DDL as built by the pinned reference. Reject
	// extra names in the FTS namespace rather than trusting a partial match.
	names := map[string]bool{
		"messages_fts": false, "messages_fts_data": false,
		"messages_fts_idx": false, "messages_fts_content": false,
		"messages_fts_docsize": false, "messages_fts_config": false,
	}
	rows, err := candidate.QueryContext(ctx, `SELECT name,type FROM main.sqlite_schema WHERE substr(lower(name),1,length('messages_fts'))='messages_fts'`)
	if err != nil {
		return false
	}
	for rows.Next() {
		var name, kind string
		if err = rows.Scan(&name, &kind); err != nil {
			_ = rows.Close()
			return false
		}
		seen, allowed := names[name]
		if !allowed || seen || kind != "table" {
			_ = rows.Close()
			return false
		}
		names[name] = true
	}
	rowsErr := rows.Err()
	closeErr := rows.Close()
	if rowsErr != nil || closeErr != nil {
		return false
	}
	for name, seen := range names {
		if !seen {
			return false
		}
		kind, ddl, exists, err := schema(ctx, reference, name)
		if err != nil || !exists || kind != "table" {
			return false
		}
		matches, err := expectedDDL(ctx, candidate, name, ddl)
		if err != nil || !matches {
			return false
		}
	}
	// No indexed row or orphan content/docsize/term key is allowed in a
	// genuinely fresh empty core. The only candidate values selected here
	// are existence/rowid checks and bounded SQLite-owned empty metadata,
	// never raw chat text. Existing-profile Inspect does not call this.
	for _, query := range []string{
		`SELECT rowid FROM main.messages_fts LIMIT 1`,
		`SELECT id FROM main.messages_fts_content LIMIT 1`,
		`SELECT id FROM main.messages_fts_docsize LIMIT 1`,
		`SELECT 1 FROM main.messages_fts_idx LIMIT 1`,
		`SELECT 1 FROM main.sqlite_schema WHERE type='trigger' AND substr(lower(tbl_name),1,length('messages_fts'))='messages_fts' LIMIT 1`,
	} {
		for _, q := range []rowQuery{reference, candidate} {
			var found int64
			if err := q.QueryRowContext(ctx, query).Scan(&found); !errors.Is(err, sql.ErrNoRows) {
				return false
			}
		}
	}
	// For a newly created empty FTS5 table, data/config have a tiny set of
	// engine-owned rows, unlike content/docsize/index. Compare all typed
	// values exactly against the reference, with a strict size/row bound so
	// corruption or an unexpected populated shadow cannot grow the check.
	for _, query := range []string{
		`SELECT typeof(id),quote(id),typeof(block),CASE WHEN length(block)<=4096 THEN quote(block) END FROM main.messages_fts_data ORDER BY id LIMIT 4`,
		`SELECT typeof(k),CASE WHEN length(k)<=4096 THEN quote(k) END,typeof(v),CASE WHEN length(v)<=4096 THEN quote(v) END FROM main.messages_fts_config ORDER BY k LIMIT 4`,
	} {
		want, ok := boundedFTSMetadata(ctx, reference, query)
		if !ok || len(want) == 0 {
			return false
		}
		got, ok := boundedFTSMetadata(ctx, candidate, query)
		if !ok || !slices.Equal(want, got) {
			return false
		}
	}
	return ctx.Err() == nil
}

// Each fixed query returns four bounded string fields. SQL NULL or a value
// above the bound is refused; the fourth row indicates an unexpected layout.
func boundedFTSMetadata(ctx context.Context, q rowQuery, query string) ([][4]string, bool) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, false
	}
	var values [][4]string
	for rows.Next() {
		var v [4]string
		if len(values) == 3 || rows.Scan(&v[0], &v[1], &v[2], &v[3]) != nil {
			_ = rows.Close()
			return nil, false
		}
		values = append(values, v)
	}
	rowsErr := rows.Err()
	closeErr := rows.Close()
	return values, rowsErr == nil && closeErr == nil
}
