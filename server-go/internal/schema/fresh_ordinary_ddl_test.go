package schema

// Prospective ordinary schema proof only. This never invokes legacy migrations,
// startup hooks, Node application code, FTS, vec0, an installed app or a user DB.
import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/yetone/alma/server-go/internal/torifts"
)

type ordinaryNodePlan struct {
	tables, columns, indexes, references []string
}

// Only static literal SQL at known source paths is inspected. Match literal
// boundaries, not mere substrings of arbitrary TypeScript. No source is executed.
// A later proof explicitly refuses every literal not present in the fixed plan,
// except duplicate/no-op old ALTER declarations confirmed already present.
func ordinaryNodeLiterals(s string) []string {
	type piece struct {
		at int
		q  string
	}
	var found []piece
	start := "(?:CREATE TABLE IF NOT EXISTS |CREATE (?:UNIQUE )?INDEX IF NOT EXISTS |ALTER TABLE [a-z_][a-z_0-9]* ADD COLUMN )"
	for _, pattern := range []string{
		"(?s)`\\s*(" + start + "[^\x60]*)`",
		"'(" + start + "[^'\\n]*)'",
		"\"(" + start + "[^\\\"\\n]*)\"",
	} {
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatchIndex(s, -1) {
			found = append(found, piece{m[0], strings.TrimSpace(s[m[2]:m[3]])})
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].at < found[j].at })
	out := make([]string, len(found))
	for i, p := range found {
		out[i] = p.q
	}
	return out
}

var ordinaryAddRE = regexp.MustCompile("(?i)^ALTER TABLE ([a-z_][a-z_0-9]*) ADD COLUMN ([a-z_][a-z_0-9]*)\\s+")
var ordinaryIndexRE = regexp.MustCompile("(?i)^CREATE (?:UNIQUE )?INDEX IF NOT EXISTS ([a-z_][a-z_0-9]*) ON ([a-z_][a-z_0-9]*)\\s*\\(")

func ordinaryTable(q string) string {
	m := freshTableDecl.FindStringSubmatch(q)
	if m == nil || m[1] != "" || !strings.HasPrefix(q, "CREATE TABLE IF NOT EXISTS ") {
		return ""
	}
	return m[2]
}
func ordinaryRefLiterals(t *testing.T) []string {
	t.Helper()
	var result []string
	// These reviewed multi-statement constants include trigger bodies. Both
	// implementations must match the independently reviewed exact bytes;
	// never evaluate a newly edited multi-statement literal just because Go
	// and TypeScript happen to agree. A changed digest needs review.
	for _, x := range []struct{ file, name, sha string }{
		{"temporalIndex", "TEMPORAL_INDEX_MIGRATION", "159d31496e262c9f50bb212d591bbaec21ee9c0ed8818eed379f2db0c86db04c"},
		{"timeClues", "TIME_CLUES_MIGRATION", "6d6e8d9a5bfcde898309c18804786439ce19feaec4ec1a67af560ec12792452d"},
		{"teamTimeClues", "TEAM_TIME_CLUES_MIGRATION", "d0aa0dda3187857ebd4bdf0fed4f139d5db1b9f5869532935557d43b9a856352"},
	} {
		s := freshRead(t, "../../../electron/references/"+x.file+".ts")
		r := regexp.MustCompile("(?s)export const "+x.name+" = `([^\x60]+)`;").FindAllStringSubmatch(s, -1)
		if len(r) != 1 {
			t.Fatalf("missing/ambiguous reference DDL literal %s", x.name)
		}
		digest := sha256.Sum256([]byte(r[0][1]))
		if hex.EncodeToString(digest[:]) != x.sha {
			t.Fatalf("unreviewed reference multi-statement DDL: %s", x.name)
		}
		result = append(result, r[0][1])
	}
	return result
}
func ordinaryGoLiteralSet(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	// The compiled base plan is already bound to Node's exact declaration
	// and execution sequence by checkBaseDDL. Do not depend on filesystem
	// visibility of a compiled source file (e.g. a Go review overlay).
	initial, indexes := checkBaseDDL(t)
	for _, q := range append(initial, indexes...) {
		out[strings.TrimSpace(q)] = true
	}
	for _, p := range []string{"tables.go", "migrations.go", "../torischema/references.go", "../startup/fts_indexes.go"} {
		s := freshRead(t, p)
		for _, r := range regexp.MustCompile("`([^\x60]+)`").FindAllStringSubmatch(s, -1) {
			out[strings.TrimSpace(r[1])] = true
		}
	}
	return out
}
func ordinaryNameMap(t *testing.T, qs []string, key func(string) string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, raw := range qs {
		q := strings.TrimSpace(raw)
		name := key(q)
		if name == "" {
			t.Fatalf("unreviewed plan statement %q", q)
		}
		if old, ok := m[name]; ok && old != q {
			t.Fatalf("conflicting source declaration %s", name)
		} else if ok {
			t.Fatalf("duplicate plan declaration %s", name)
		}
		m[name] = q
	}
	return m
}
func indexName(q string) string {
	m := ordinaryIndexRE.FindStringSubmatch(q)
	if m == nil {
		return ""
	}
	return m[1]
}
func addName(q string) string {
	m := ordinaryAddRE.FindStringSubmatch(q)
	if m == nil {
		return ""
	}
	return m[1] + "." + m[2]
}

func bindOrdinaryNodePlan(t *testing.T) ordinaryNodePlan {
	t.Helper()
	p := freshOrdinarySchemaDDL()
	if len(p.laterTables) != 27 || len(p.addColumns) != 67 || len(p.extraIndexes) != 45 || len(p.referenceDDL) != 3 {
		t.Fatalf("ordinary plan incomplete: later=%d columns=%d extra-indexes=%d reference-literals=%d", len(p.laterTables), len(p.addColumns), len(p.extraIndexes), len(p.referenceDDL))
	}
	initial, baseIndexes := checkBaseDDL(t)
	baseTables := map[string]bool{}
	var baseIndexSQL []string
	for _, raw := range initial {
		q := strings.TrimSpace(raw)
		if name := ordinaryTable(q); name != "" {
			baseTables[name] = true
		} else {
			baseIndexSQL = append(baseIndexSQL, q)
		}
	}
	baseIndexSQL = append(baseIndexSQL, trimDDL(baseIndexes)...)
	later := ordinaryNameMap(t, p.laterTables, ordinaryTable)
	additions := ordinaryNameMap(t, p.addColumns, addName)
	indexes := ordinaryNameMap(t, append(baseIndexSQL, trimDDL(p.extraIndexes)...), indexName)
	if len(indexes) != 113 {
		t.Fatal("ordinary direct index count mismatch")
	}
	refs := ordinaryRefLiterals(t)
	if !slices.Equal(p.referenceDDL, refs) {
		t.Fatal("reference Go and Node DDL literal bytes differ")
	}
	refTables := freshSet(freshTableDecl, 2, refs...)
	refIndexes := freshSet(freshIndexDecl, 1, refs...)
	triggerRE := regexp.MustCompile("(?i)\\bCREATE TRIGGER IF NOT EXISTS ([a-z_][a-z_0-9]*)")
	refTriggers := freshSet(triggerRE, 1, refs...)
	if len(refTables) != 7 || len(refIndexes) != 10 || len(refTriggers) != 8 {
		t.Fatal("reference schema scope changed")
	}
	ordinary := map[string]bool{}
	for name := range baseTables {
		ordinary[name] = true
	}
	for name := range later {
		if ordinary[name] {
			t.Fatal("later table duplicates base")
		}
		ordinary[name] = true
	}
	for name := range refTables {
		if ordinary[name] {
			t.Fatal("reference duplicates ordinary table")
		}
		ordinary[name] = true
	}
	if len(ordinary) != 76 {
		t.Fatal("ordinary table scope changed")
	}
	node := freshRead(t, "../../../electron/database-sqlite.ts")
	memory := freshRead(t, "../../../electron/memory-service.ts")
	// Precise intentionally absent source-declared table names; they are not
	// permission to use the old FTS profile or memory/native extension.
	excluded := []string{"activity_ocr_fts", "chat_threads_title_fts", "fts_metadata", "mcp_oauth_tokens_new", "memories", "memory_archive", "memory_embeddings", "memory_metadata", "memory_sleep_runs", "messages_fts", "messages_fts_map", "messages_fts_new", "providers_new"}
	direct := freshSet(freshTableDecl, 2, node, memory)
	var absent []string
	for name := range direct {
		if !ordinary[name] {
			absent = append(absent, name)
		}
	}
	sort.Strings(absent)
	if !slices.Equal(absent, excluded) {
		t.Fatalf("unreviewed Node table inventory delta %v", absent)
	}
	for name := range ordinary {
		if !direct[name] && !refTables[name] {
			t.Fatalf("ordinary table has no Node source: %s", name)
		}
	}
	goLiterals := ordinaryGoLiteralSet(t)
	for _, q := range append(append(trimDDL(p.laterTables), trimDDL(p.addColumns)...), trimDDL(p.extraIndexes)...) {
		if !goLiterals[q] {
			t.Fatal("plan contains statement not declared in reviewed Go sources")
		}
		if strings.Contains(q, ";") {
			t.Fatal("unexpected multi-statement ordinary literal")
		}
	}
	for _, q := range refs {
		if !goLiterals[strings.TrimSpace(q)] {
			t.Fatal("reference DDL not declared in Go source")
		}
	}
	// Build the second fixture from Node literal order, only after checking
	// every selected statement is exact and present in the approved Go plan.
	// Already-present legacy ALTERs are retained as proof obligations, not run.
	result := ordinaryNodePlan{references: refs}
	gotLater, gotColumns, gotIndexes := map[string]string{}, map[string]string{}, map[string]string{}
	for _, q := range ordinaryNodeLiterals(node) {
		if name := ordinaryTable(q); later[name] != "" {
			if q != later[name] {
				t.Fatalf("later table DDL diverged for %s", name)
			}
			if gotLater[name] == "" {
				gotLater[name] = q
				result.tables = append(result.tables, q)
			}
		}
		if m := ordinaryAddRE.FindStringSubmatch(q); m != nil && ordinary[m[1]] {
			key := m[1] + "." + m[2]
			if !goLiterals[q] {
				t.Fatalf("unmatched Node ALTER %s", key)
			}
			if want, ok := additions[key]; ok && want != q {
				t.Fatalf("ALTER differs for %s", key)
			}
			if old := gotColumns[key]; old != "" {
				if old != q {
					t.Fatalf("conflicting Node ALTER %s", key)
				}
				continue
			}
			gotColumns[key] = q
			result.columns = append(result.columns, q)
		}
		if m := ordinaryIndexRE.FindStringSubmatch(q); m != nil && ordinary[m[2]] {
			name := m[1]
			if indexes[name] != q {
				t.Fatalf("unreviewed ordinary index %s", name)
			}
			if gotIndexes[name] == "" {
				gotIndexes[name] = q
				result.indexes = append(result.indexes, q)
			}
		}
	}
	if !reflect.DeepEqual(gotLater, later) || len(gotColumns) != 92 || !reflect.DeepEqual(gotIndexes, indexes) {
		t.Fatalf("missing literal coverage: %d/%d tables; %d ALTERs; %d/%d indexes", len(gotLater), len(later), len(gotColumns), len(gotIndexes), len(indexes))
	}
	for key, q := range additions {
		if gotColumns[key] != q {
			t.Fatalf("planned ALTER absent from Node %s", key)
		}
	}
	t.Logf("exact current source: 76 candidate ordinary tables, 113 direct indexes + 10 reference indexes, 8 reference triggers, 92 ALTER declarations (25 already-present/67 additive), excluded %v", excluded)
	return result
}

func TestToriFreshOrdinaryDDLSourceParity(t *testing.T) { bindOrdinaryNodePlan(t) }

func schemaSQLRows(t *testing.T, db *sql.DB) []struct {
	Kind, Name, Table string
	SQL               sql.NullString
} {
	t.Helper()
	rows, err := db.Query("SELECT type,name,tbl_name,sql FROM main.sqlite_schema ORDER BY type,name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []struct {
		Kind, Name, Table string
		SQL               sql.NullString
	}
	for rows.Next() {
		var r struct {
			Kind, Name, Table string
			SQL               sql.NullString
		}
		if err = rows.Scan(&r.Kind, &r.Name, &r.Table, &r.SQL); err != nil {
			t.Fatal(err)
		}
		all = append(all, r)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return all
}
func ordinaryExec(t *testing.T, tx *sql.Tx, qs []string) {
	t.Helper()
	for _, q := range qs {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("ordinary DDL failed: %v", err)
		}
	}
}
func ordinaryColumnPresent(t *testing.T, tx *sql.Tx, q string) bool {
	t.Helper()
	m := ordinaryAddRE.FindStringSubmatch(q)
	if m == nil {
		t.Fatal("unreviewed ALTER statement")
	}
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name=?", m[1], m[2]).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n > 1 {
		t.Fatal("duplicate column")
	}
	return n == 1
}
func applyOrdinaryFixture(t *testing.T, db *sql.DB, node bool, rollback bool) {
	t.Helper()
	np := bindOrdinaryNodePlan(t)
	source, baseIdx := checkBaseDDL(t)
	p := freshOrdinarySchemaDDL()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if node {
		initial, _ := nodeFreshBase(t, freshRead(t, "../../../electron/database-sqlite.ts"))
		ordinaryExec(t, tx, initial)
		ordinaryExec(t, tx, np.tables)
		ordinaryExec(t, tx, np.references)
		// Node source has 25 legacy ADD branches whose columns already exist
		// in the fresh CREATE statements, including gallery_images.thread_title
		// with its existing NOT NULL/no default. Duplicate ALTERs are not run.
		approved := ordinaryNameMap(t, p.addColumns, addName)
		var used, skipped int
		for _, q := range np.columns {
			key := addName(q)
			if ordinaryColumnPresent(t, tx, q) {
				if approved[key] != "" {
					t.Fatalf("expected additive column already exists: %s", key)
				}
				skipped++
				continue
			}
			if approved[key] != q || strings.Contains(q, ";") {
				t.Fatalf("unreviewed source-only ALTER must not execute: %s", key)
			}
			ordinaryExec(t, tx, []string{q})
			used++
		}
		if used != 67 || skipped != 25 {
			t.Fatalf("Node literal ADD disposition %d/%d", used, skipped)
		}
		ordinaryExec(t, tx, np.indexes)
	} else {
		ordinaryExec(t, tx, source)
		ordinaryExec(t, tx, p.laterTables)
		ordinaryExec(t, tx, p.referenceDDL)
		for _, q := range p.addColumns {
			if ordinaryColumnPresent(t, tx, q) {
				t.Fatal("plan reruns old duplicate ALTER")
			}
			ordinaryExec(t, tx, []string{q})
		}
		ordinaryExec(t, tx, baseIdx)
		ordinaryExec(t, tx, p.extraIndexes)
		for _, q := range np.columns {
			if !ordinaryColumnPresent(t, tx, q) {
				t.Fatal("ordinary source column missing after plan")
			}
		}
	}
	if rollback {
		if _, err = tx.Exec("CREATE INDEX failed_final_stage ON nonexistent_table(id)"); err == nil {
			t.Fatal("late failure did not fail")
		}
		if err = tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestToriFreshOrdinaryActualSchemaParity(t *testing.T) {
	db := freshInMemoryDB(t)
	node := freshInMemoryDB(t)
	applyOrdinaryFixture(t, db, false, false)
	applyOrdinaryFixture(t, node, true, false)
	// Exact actual SQLite schema equality, including every column/default,
	// check/FK/unique constraint, partial index/expression and trigger SQL;
	// include internal autoindex names and sqlite_sequence in the comparison.
	left, right := schemaSQLRows(t, db), schemaSQLRows(t, node)
	if !reflect.DeepEqual(left, right) {
		if len(left) == len(right) {
			for i, r := range left {
				if !reflect.DeepEqual(r, right[i]) {
					t.Fatalf("source-derived actual SQLite schema differs for %s", r.Name)
				}
			}
		}
		t.Fatalf("actual schema lengths differ %d/%d", len(left), len(right))
	}
	objects := actualObjects(t, db)
	var tables, indexes, triggers int
	for name, kind := range objects {
		switch kind {
		case "table":
			tables++
			if !regexp.MustCompile("^[a-z_][a-z_0-9]*$").MatchString(name) {
				t.Fatal("unknown fixture identifier")
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM main." + name).Scan(&count); err != nil || count != 0 {
				t.Fatalf("nonempty fixture table %s", name)
			}
			// No FK points to a deferred/missing relation.
			rows, err := db.Query("SELECT \"table\" FROM pragma_foreign_key_list(?)", name)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var target string
				if err = rows.Scan(&target); err != nil || objects[target] != "table" {
					rows.Close()
					t.Fatalf("unmaterialized FK target from %s", name)
				}
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			if err = rows.Close(); err != nil {
				t.Fatal(err)
			}
		case "index":
			indexes++
		case "trigger":
			triggers++
		default:
			t.Fatalf("unexpected schema object kind %s", kind)
		}
	}
	if tables != 76 || indexes != 123 || triggers != 8 || len(objects) != 207 {
		t.Fatalf("ordinary scope mismatch: %d/%d/%d", tables, indexes, triggers)
	}
	var defaultValue sql.NullString
	if err := db.QueryRow("SELECT dflt_value FROM pragma_table_info('gallery_images') WHERE name='thread_title'").Scan(&defaultValue); err != nil || defaultValue.Valid {
		t.Fatal("historical fresh gallery column default was rewritten")
	}
	if err := db.QueryRow("SELECT dflt_value FROM pragma_table_info('providers') WHERE name='available_models'").Scan(&defaultValue); err != nil || !defaultValue.Valid || defaultValue.String != "'[]'" {
		t.Fatal("provider available_models default absent")
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_sequence").Scan(&n); err != nil || n != 0 {
		t.Fatal("sequence seeded unexpectedly")
	}
	var bad string
	if err := db.QueryRow("PRAGMA foreign_key_check").Scan(&bad); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign key integrity %v", err)
	}
	for _, name := range []string{"tori_database_identity", "fts_metadata", "messages_fts", "messages_fts_map", "messages_fts_new", "activity_ocr_fts", "chat_threads_title_fts", "memory_embeddings", "providers_new", "mcp_oauth_tokens_new"} {
		if objects[name] != "" {
			t.Fatalf("deferred object %s created", name)
		}
	}
	t.Logf("ordinary schema only: %d tables, %d indexes, %d triggers; two Go SQLite fixtures from independently ordered Go & Node literals have byte-equal stored schema; no Node execution or application readiness", tables, indexes, triggers)
}
func TestToriFreshOrdinaryRollback(t *testing.T) {
	db := freshInMemoryDB(t)
	applyOrdinaryFixture(t, db, false, true)
	if len(schemaSQLRows(t, db)) != 0 {
		t.Fatal("late failure leaked ordinary schema")
	}
}
func TestToriFreshOrdinaryReferenceTriggersAndConstraints(t *testing.T) {
	db := freshInMemoryDB(t)
	applyOrdinaryFixture(t, db, false, false)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s count %d, want %d", table, got, want)
		}
	}
	exec("INSERT INTO workspaces(id,path,name,created_at,updated_at) VALUES ('w','/synthetic','fixture','','')")
	exec("INSERT INTO chat_threads(id,title,created_at,updated_at,workspace_id,artifact_workspace_id) VALUES ('t','fixture','','','w','w')")
	exec("DELETE FROM workspaces WHERE id='w'")
	var a, b sql.NullString
	if err := db.QueryRow("SELECT workspace_id,artifact_workspace_id FROM chat_threads WHERE id='t'").Scan(&a, &b); err != nil || a.Valid || b.Valid {
		t.Fatal("added workspace FK not enforced")
	}
	for _, id := range []string{"m", "other"} {
		exec("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES (?,'t','{}','','','')", id)
		exec("INSERT INTO temporal_message_chunks(message_id,source_hash,chunk_offset,text_length,thread_id,facts) VALUES (?,'hash',0,0,'t','[]')", id)
		exec("INSERT INTO temporal_fact_rows(id,message_id,chunk_offset,fact) VALUES (?,?,0,'{}')", id, id)
		exec("INSERT INTO message_time_clues(id,message_id,thread_id,clue) VALUES (?,?,'t','{}')", id, id)
		exec("INSERT INTO time_clue_seen(day,clue_id) VALUES ('fixture',?)", id)
		exec("INSERT INTO time_clue_index_state(message_id,source_hash,parser) VALUES (?,'hash','fixture')", id)
	}
	exec("UPDATE chat_messages SET message='{\"synthetic\":true}' WHERE id='m'")
	for _, table := range []string{"temporal_message_chunks", "temporal_fact_rows", "message_time_clues", "time_clue_seen", "time_clue_index_state"} {
		count(table, 1)
	}
	exec("DELETE FROM chat_threads WHERE id='t'")
	for _, table := range []string{"temporal_message_chunks", "temporal_fact_rows", "message_time_clues", "time_clue_seen", "time_clue_index_state"} {
		count(table, 0)
	}
	exec("INSERT INTO reference_links(from_uri,to_uri,to_kind,source,created_at) VALUES ('a','b','fixture','message','')")
	exec("INSERT INTO reference_links(from_uri,to_uri,to_kind,source,created_at) VALUES ('a','b','fixture','manual','')")
	if _, err := db.Exec("INSERT INTO reference_links(from_uri,to_uri,to_kind,source,created_at) VALUES ('a','b','fixture','message','')"); err == nil {
		t.Fatal("final unique reference index failed open")
	}
}
func TestToriFreshOrdinaryRefusedByProfileGate(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "Tori")
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, torifts.DBFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	pathURI := filepath.ToSlash(path)
	if !strings.HasPrefix(pathURI, "/") {
		pathURI = "/" + pathURI
	}
	u := url.URL{Scheme: "file", Path: pathURI, RawQuery: "mode=rw"}
	db, err := ncdriver.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	applyOrdinaryFixture(t, db, false, false)
	if len(actualObjects(t, db)) != 207 {
		db.Close()
		t.Fatal("ordinary fixture incomplete")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil || len(before) == 0 {
		t.Fatal("synthetic fixture absent")
	}
	decision := torifts.Inspect(context.Background(), torifts.Evidence{Root: root, RootValidated: true, ExclusiveAccess: true, CrossLanguageGatesVerified: true, FreshCreationAuthorized: true})
	if decision.Action != torifts.Unavailable || decision.Reason != "reindex-required" {
		t.Fatalf("ordinary-only candidate accepted: %+v", decision)
	}
	after, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("profile refusal rewrote synthetic DB")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != torifts.DBFile {
		t.Fatal("profile refusal created sidecars or other files")
	}
}
