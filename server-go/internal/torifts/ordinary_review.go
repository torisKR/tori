package torifts

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"github.com/yetone/alma/server-go/internal/torischema"
	"github.com/yetone/alma/server-go/internal/toritokenizer"
)

type ordinaryExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func applyOrdinary80(ctx context.Context, q ordinaryExecer) bool {
	if ctx == nil || ctx.Err() != nil || Profile != toritokenizer.Profile {
		return false
	}
	for _, s := range torischema.FreshOrdinary80DDL() {
		if _, err := q.ExecContext(ctx, s); err != nil {
			return false
		}
	}
	return true
}

// OrdinaryReviewStatement is literal evidence only, never an executor or
// permission. The candidate DDL export makes the independent Node engine
// parity fixture consume this same reviewed single-source plan.
type OrdinaryReviewStatement struct {
	SQL  string   `json:"sql"`
	Args []string `json:"args"`
}

func ordinaryReviewFTSStatements() []OrdinaryReviewStatement {
	return []OrdinaryReviewStatement{
		{contentfulDDL, []string{}}, {identityDDL, []string{}}, {metadataDDL, []string{}},
		{"INSERT INTO tori_database_identity(key,value) VALUES ('product',?),('bootstrap_scope',?)", []string{"Tori", OrdinaryReviewScope}},
		{"INSERT INTO fts_metadata(key,value) VALUES ('version',?),('tori_message_tokenizer_profile',?),('tori_message_fts_generation',?)", []string{Version, Profile, OrdinaryReviewGeneration}},
		{"INSERT INTO tori_database_identity(key,value) VALUES ('memory_state',?)", []string{OrdinaryReviewMemoryState}},
	}
}
func FreshOrdinaryReviewStatements() []OrdinaryReviewStatement {
	var result []OrdinaryReviewStatement
	for _, q := range torischema.FreshOrdinary80DDL() {
		result = append(result, OrdinaryReviewStatement{q, []string{}})
	}
	return append(result, ordinaryReviewFTSStatements()...)
}
func applyOrdinaryReviewStatements(ctx context.Context, q ordinaryExecer, statements []OrdinaryReviewStatement) bool {
	for _, s := range statements {
		args := make([]any, len(s.Args))
		for i, v := range s.Args {
			args[i] = v
		}
		if _, err := q.ExecContext(ctx, s.SQL, args...); err != nil {
			return false
		}
	}
	return true
}
func applyReviewMarkersAndFTS(ctx context.Context, q ordinaryExecer) bool {
	return applyOrdinaryReviewStatements(ctx, q, ordinaryReviewFTSStatements())
}

type catalogRow struct{ Kind, Name, Table, SQL string }

func ordinaryCatalog(ctx context.Context, q rowQuery) ([]catalogRow, bool) {
	// Exact expected catalog is bounded; refuse excess schema, including views
	// and hidden extra trigger/index names. No candidate data values read here.
	rows, err := q.QueryContext(ctx, `SELECT type,name,tbl_name,CASE WHEN length(COALESCE(sql,''))<=65536 THEN COALESCE(sql,'') END FROM main.sqlite_schema ORDER BY type,name LIMIT 513`)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var result []catalogRow
	for rows.Next() {
		var r catalogRow
		if len(result) == 512 || rows.Scan(&r.Kind, &r.Name, &r.Table, &r.SQL) != nil {
			return nil, false
		}
		result = append(result, r)
	}
	return result, rows.Err() == nil
}

var safeReviewTable = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func ordinaryInventoryValid(rows []catalogRow) bool {
	tables, indexes, triggers := 0, 0, 0
	for _, r := range rows {
		switch r.Kind {
		case "table":
			if strings.HasPrefix(r.Name, "sqlite_") {
				if r.Name != "sqlite_sequence" {
					return false
				}
				continue
			}
			tables++
			if !safeReviewTable.MatchString(r.Name) {
				return false
			}
			if r.Name == "memory_embeddings" || r.Name == "messages_fts_map" || r.Name == "messages_fts_new" || r.Name == "activity_ocr_fts" || r.Name == "chat_threads_title_fts" || r.Name == "providers_new" || r.Name == "mcp_oauth_tokens_new" {
				return false
			}
		case "index":
			if strings.HasPrefix(r.Name, "sqlite_autoindex_") {
				continue
			}
			indexes++
		case "trigger":
			triggers++
		default:
			return false
		}
	}
	// 80 reviewed ordinary tables, two markers + six FTS5 virtual/shadow
	// tables. The 132 named indexes and eight reference triggers are exact.
	return tables == 88 && indexes == 132 && triggers == 8
}
func reviewMarkerRows(ctx context.Context, q rowQuery, table string, want map[string]string) bool {
	var sql string
	switch table {
	case "tori_database_identity":
		sql = `SELECT CASE WHEN length(key)<=1024 THEN key END,CASE WHEN length(value)<=1024 THEN value END,typeof(key),typeof(value) FROM main.tori_database_identity ORDER BY key LIMIT 5`
	case "fts_metadata":
		sql = `SELECT CASE WHEN length(key)<=1024 THEN key END,CASE WHEN length(value)<=1024 THEN value END,typeof(key),typeof(value) FROM main.fts_metadata ORDER BY key LIMIT 5`
	default:
		return false
	}
	rows, err := q.QueryContext(ctx, sql)
	if err != nil {
		return false
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var k, v, kt, vt string
		if rows.Scan(&k, &v, &kt, &vt) != nil || kt != "text" || vt != "text" || seen[k] {
			return false
		}
		w, ok := want[k]
		if !ok || v != w {
			return false
		}
		seen[k] = true
	}
	return rows.Err() == nil && len(seen) == len(want)
}
func emptyOrdinaryRows(ctx context.Context, q rowQuery, reference []catalogRow) bool {
	// Only exact same-engine reference table names enter this SQL. Never use
	// a novel candidate name or read any content value.
	for _, r := range reference {
		if r.Kind != "table" || strings.HasPrefix(r.Name, "messages_fts") || r.Name == "tori_database_identity" || r.Name == "fts_metadata" {
			continue
		}
		if !safeReviewTable.MatchString(r.Name) {
			return false
		}
		var n int
		if err := q.QueryRowContext(ctx, `SELECT 1 FROM main."`+r.Name+`" LIMIT 1`).Scan(&n); !errors.Is(err, sql.ErrNoRows) {
			return false
		}
	}
	return true
}

// Require in-memory temporary storage on reviewed reference connections.
func reviewMemoryTemp(ctx context.Context, db interface {
	ordinaryExecer
	rowQuery
}) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if _, err := db.ExecContext(ctx, "PRAGMA temp_store=MEMORY"); err != nil {
		return false
	}
	var value int
	return db.QueryRowContext(ctx, "PRAGMA temp_store").Scan(&value) == nil && value == 2
}

// Observe against an exact same-engine, in-memory reference of the full
// reviewed ordinary/FTS core. Called both inside the fresh transaction before
// commit and after immutable close. Still NOT app-schema/vector readiness.
func observeOrdinaryReview(ctx context.Context, candidate rowQuery) (ok bool) {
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
	if _, err = reference.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
		return false
	}
	if !applyOrdinary80(ctx, reference) || !applyReviewMarkersAndFTS(ctx, reference) {
		return false
	}
	expected, ok := ordinaryCatalog(ctx, reference)
	if !ok || !ordinaryInventoryValid(expected) {
		return false
	}
	actual, ok := ordinaryCatalog(ctx, candidate)
	if !ok || !slices.Equal(expected, actual) {
		return false
	}
	if !emptyOrdinaryRows(ctx, candidate, expected) ||
		!reviewMarkerRows(ctx, candidate, "tori_database_identity", map[string]string{"product": "Tori", "bootstrap_scope": OrdinaryReviewScope, "memory_state": OrdinaryReviewMemoryState}) ||
		!reviewMarkerRows(ctx, candidate, "fts_metadata", map[string]string{"version": Version, "tori_message_tokenizer_profile": Profile, "tori_message_fts_generation": OrdinaryReviewGeneration}) ||
		!observeFreshFTS(ctx, candidate) {
		return false
	}
	// SQLite returns a row only for a violated FK. No raw user data read.
	var violation string
	if err = candidate.QueryRowContext(ctx, "PRAGMA foreign_key_check").Scan(&violation); !errors.Is(err, sql.ErrNoRows) {
		return false
	}
	var integrity string
	if err = candidate.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&integrity); err != nil || integrity != "ok" {
		return false
	}
	return ctx.Err() == nil
}
func observeOrdinaryReviewFile(ctx context.Context, path string) bool {
	if ctx == nil || ctx.Err() != nil || sidecars(path) {
		return false
	}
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
	ok := observeOrdinaryReview(ctx, tx)
	rollbackErr := tx.Rollback()
	closeErr := db.Close()
	return ok && rollbackErr == nil && closeErr == nil
}
