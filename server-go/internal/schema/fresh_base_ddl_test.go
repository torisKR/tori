package schema

// Review-only tests bind fixed Go DDL to the actual Node declarations and
// execute only the shared ordinary base in an in-memory SQLite database.
// No DatabaseService, migration, FTS/vec0, app, file database or provider runs.
import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/yetone/alma/server-go/internal/torifts"
)

func freshRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func nodeFreshBase(t *testing.T, node string) ([]string, []string) {
	t.Helper()
	from := strings.Index(node, "    private createTables(): void {")
	if from < 0 {
		t.Fatal("Node createTables missing")
	}
	s := node[from:]
	boundary := strings.Index(s, "        // References (")
	if boundary < 0 {
		t.Fatal("base statement boundary missing")
	}
	s = s[:boundary]
	declarations := regexp.MustCompile("(?ms)^        const (create[A-Za-z]+Table) = `([^\x60]+)`;$").FindAllStringSubmatch(s, -1)
	defs := map[string]string{}
	for _, d := range declarations {
		if _, ok := defs[d[1]]; ok {
			t.Fatalf("duplicate Node table declaration %s", d[1])
		}
		defs[d[1]] = strings.TrimSpace(d[2])
	}
	if len(defs) != 41 {
		t.Fatalf("reviewed Node base-table declaration count changed: %d", len(defs))
	}
	indexesStart := strings.Index(s, "        const createBaseIndexes = [\n")
	if indexesStart < 0 {
		t.Fatal("Node base index block missing")
	}
	idxTail := s[indexesStart+len("        const createBaseIndexes = [\n"):]
	idxEnd := strings.Index(idxTail, "        ];")
	if idxEnd < 0 {
		t.Fatal("Node base index end missing")
	}
	var indexes []string
	for _, line := range strings.Split(idxTail[:idxEnd], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if !strings.HasPrefix(line, "'CREATE ") || !strings.HasSuffix(line, "',") {
			t.Fatalf("unreviewed Node index declaration: %q", line)
		}
		indexes = append(indexes, line[1:len(line)-2])
	}
	if len(indexes) != 66 {
		t.Fatalf("reviewed Node base-index declaration count changed: %d", len(indexes))
	}
	execs := idxTail[idxEnd+len("        ];"):]
	// Reject new control flow, extra arguments, dynamic SQL or hidden calls
	// rather than extracting the subset that happens to match.
	calls := regexp.MustCompile("(?s)this\\.sqlite\\.exec\\((`[^\x60]+`|'[^']+'|create[A-Za-z]+Table)\\);")
	left := calls.ReplaceAllString(execs, "")
	if strings.TrimSpace(left) != "" {
		t.Fatalf("unreviewed Node base execution text: %q", left)
	}
	seen := map[string]bool{}
	var initial []string
	for _, m := range calls.FindAllStringSubmatch(execs, -1) {
		arg := m[1]
		if arg[0] == '\x60' || arg[0] == '\'' {
			initial = append(initial, strings.TrimSpace(arg[1:len(arg)-1]))
		} else {
			q, ok := defs[arg]
			if !ok || seen[arg] {
				t.Fatalf("unreviewed repeated Node table execution: %s", arg)
			}
			seen[arg] = true
			initial = append(initial, q)
		}
	}
	if len(seen) != len(defs) || len(initial) != 44 {
		t.Fatal("Node base execution sequence changed")
	}
	return initial, indexes
}
func trimDDL(s []string) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = strings.TrimSpace(x)
	}
	return out
}
func checkBaseDDL(t *testing.T) ([]string, []string) {
	t.Helper()
	wantStatements, wantIndexes := nodeFreshBase(t, freshRead(t, "../../../electron/database-sqlite.ts"))
	initial, indexes := freshBaseSchemaDDL()
	if !slices.Equal(trimDDL(initial), wantStatements) {
		t.Fatalf("Go ordinary base execution differs from Node: %d Go / %d Node statements", len(initial), len(wantStatements))
	}
	if !slices.Equal(trimDDL(indexes), wantIndexes) {
		t.Fatalf("Go ordinary base indexes differ from Node: %d Go / %d Node", len(indexes), len(wantIndexes))
	}
	return initial, indexes
}
func TestToriFreshBaseDDLMatchesNodeSource(t *testing.T) {
	checkBaseDDL(t)
}
func freshInMemoryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := ncdriver.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	return db
}
func applyBaseFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	statements, indexes := checkBaseDDL(t)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range append(statements, indexes...) {
		if _, err = tx.Exec(q); err != nil {
			t.Fatalf("ordinary base statement rejected: %v", err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
func actualObjects(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query("SELECT name,type FROM main.sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var a, b string
		if err = rows.Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		if _, ok := out[a]; ok {
			t.Fatal("duplicate object")
		}
		out[a] = b
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

var freshTableDecl = regexp.MustCompile("(?i)\\bCREATE\\s+(VIRTUAL\\s+)?TABLE\\s+(?:IF NOT EXISTS\\s+)?([a-z_][a-z_0-9]*)\\s*(?:\\(|USING\\s+)")
var freshIndexDecl = regexp.MustCompile("(?i)\\bCREATE\\s+(?:UNIQUE\\s+)?INDEX\\s+(?:IF NOT EXISTS\\s+)?([a-z_][a-z_0-9]*)\\s+ON\\s+")
var freshColumnDecl = regexp.MustCompile("(?i)\\bALTER\\s+TABLE\\s+([a-z_][a-z_0-9]*)\\s+ADD\\s+COLUMN\\s+([a-z_][a-z_0-9]*)\\s+")

func freshSet(rx *regexp.Regexp, group int, sources ...string) map[string]bool {
	out := map[string]bool{}
	for _, s := range sources {
		for _, m := range rx.FindAllStringSubmatch(s, -1) {
			out[strings.ToLower(m[group])] = true
		}
	}
	return out
}
func freshSorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for x := range set {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}
func freshMissing(want map[string]bool, actual map[string]string, kind string) []string {
	var diff []string
	for name := range want {
		if actual[name] != kind {
			diff = append(diff, name)
		}
	}
	sort.Strings(diff)
	return diff
}
func TestToriFreshBaseActualInventoryAndCoverage(t *testing.T) {
	db := freshInMemoryDB(t)
	applyBaseFixture(t, db)
	actual := actualObjects(t, db)
	initial, indexes := checkBaseDDL(t)
	ddl := strings.Join(append(initial, indexes...), "\n")
	wantTables := freshSet(freshTableDecl, 2, ddl)
	wantIndexes := freshSet(freshIndexDecl, 1, ddl)
	if len(wantTables) != 42 || len(wantIndexes) != 68 {
		t.Fatalf("reviewed ordinary plan changed: %d tables/%d indexes", len(wantTables), len(wantIndexes))
	}
	if len(actual) != 110 || len(freshMissing(wantTables, actual, "table")) != 0 || len(freshMissing(wantIndexes, actual, "index")) != 0 {
		t.Fatalf("unexpected materialized inventory: %d real objects", len(actual))
	}
	// SQLite strips optional IF NOT EXISTS in sqlite_schema.sql. Beyond
	// that known engine normalization, expect the exact declaration, so
	// every ordinary column, constraint, partial predicate and index order
	// is actually present, not merely a same-named object.
	for _, q := range append(initial, indexes...) {
		name := ""
		if m := freshTableDecl.FindStringSubmatch(q); m != nil {
			name = m[2]
		}
		if m := freshIndexDecl.FindStringSubmatch(q); m != nil {
			name = m[1]
		}
		if name == "" {
			t.Fatal("unexpected ordinary statement")
		}
		var stored string
		if err := db.QueryRow("SELECT sql FROM main.sqlite_schema WHERE name=?", name).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(strings.TrimSpace(q), " IF NOT EXISTS", "", 1)
		if strings.TrimSpace(stored) != want {
			t.Fatalf("actual SQLite DDL mismatch: %s", name)
		}
	}
	// Nothing is seeded, including secret/provider/settings/migration rows.
	for _, name := range freshSorted(wantTables) {
		if !regexp.MustCompile("^[a-z_][a-z_0-9]*$").MatchString(name) {
			t.Fatal("unsafe fixture identifier")
		}
		var rows int
		if err := db.QueryRow("SELECT count(*) FROM main." + name).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("nonempty base table %s", name)
		}
	}
	// Source declarations are an inventory, NOT permission to execute them.
	// These include guarded, lazy and old migration scratch objects. The
	// base-only candidate must never satisfy full bootstrap/launch readiness.
	node := freshRead(t, "../../../electron/database-sqlite.ts")
	memory := freshRead(t, "../../../electron/memory-service.ts")
	goTables := freshRead(t, "tables.go")
	goMigrations := freshRead(t, "migrations.go")
	goMemory := freshRead(t, "memory.go")
	nodeTables := freshSet(freshTableDecl, 2, node, memory)
	goAll := freshSet(freshTableDecl, 2, ddl, goTables, goMigrations, goMemory)
	var nodeOnly []string
	for name := range nodeTables {
		if !goAll[name] {
			nodeOnly = append(nodeOnly, name)
		}
	}
	sort.Strings(nodeOnly)
	missingTables := freshMissing(nodeTables, actual, "table")
	missingIndexes := freshMissing(freshSet(freshIndexDecl, 1, node, memory), actual, "index")
	if len(missingTables) == 0 || len(missingIndexes) == 0 {
		t.Fatal("partial base cannot be treated as complete")
	}
	// Specific review blockers are intentionally not added to ordinary base.
	for _, name := range []string{"bots", "bot_rooms", "preview_servers", "memories", "memory_embeddings", "fts_metadata", "messages_fts", "messages_fts_map", "messages_fts_new", "activity_ocr_fts", "chat_threads_title_fts"} {
		if !slices.Contains(missingTables, name) {
			t.Fatalf("expected later or explicitly deferred declaration missing from report: %s", name)
		}
	}
	var absentCols []string
	seen := map[string]bool{}
	for _, src := range []string{node, memory} {
		for _, m := range freshColumnDecl.FindAllStringSubmatch(src, -1) {
			table, col := strings.ToLower(m[1]), strings.ToLower(m[2])
			key := table + "." + col
			if actual[table] != "table" || seen[key] {
				continue
			}
			seen[key] = true
			var n int
			if err := db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name=?", table, col).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				absentCols = append(absentCols, key)
			}
		}
	}
	sort.Strings(absentCols)
	if !slices.Contains(absentCols, "chat_threads.fast_mode") || !slices.Contains(absentCols, "providers.acp_env") {
		t.Fatal("base needs expected later columns")
	}
	if actual["tori_database_identity"] != "" || actual["fts_metadata"] != "" {
		t.Fatal("base minted an identity/profile marker")
	}
	t.Logf("NOT APP READY: actual ordinary base tables=%d indexes=%d; source-declared table names=%d Go=%d, missing Node names=%d, index declarations absent=%d, later literal columns absent from present tables=%d", len(wantTables), len(wantIndexes), len(nodeTables), len(goAll), len(missingTables), len(missingIndexes), len(absentCols))
	t.Logf("Node-only direct literal declarations (including deferred/lazy): %s", strings.Join(nodeOnly, ","))
	t.Logf("Absent Node table declarations (NOT all necessarily required at fresh startup): %s", strings.Join(missingTables, ","))
	t.Logf("Absent Node index declarations (NOT all necessarily required at fresh startup): %s", strings.Join(missingIndexes, ","))
	t.Logf("Absent literal added columns on materialized tables: %s", strings.Join(absentCols, ","))
}
func TestToriFreshBaseDDLAtomicRollback(t *testing.T) {
	db := freshInMemoryDB(t)
	initial, indexes := checkBaseDDL(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range append(initial, indexes...) {
		if _, err = tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Force a late invalid statement; the whole reviewed base is rolled back.
	if _, err = tx.Exec("CREATE INDEX forced_failure ON nonexistent_table(id)"); err == nil {
		t.Fatal("late failure not reproduced")
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if len(actualObjects(t, db)) != 0 {
		t.Fatal("transaction leaked schema on failure")
	}
}
func TestToriFreshBaseConstraints(t *testing.T) {
	db := freshInMemoryDB(t)
	applyBaseFixture(t, db)
	// Exercise actual NOT NULL, foreign-key, cascade and UNIQUE rules in
	// synthetic rows only; no provider/account data is used.
	run := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	deny := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err == nil {
			t.Fatal("constraint failed open")
		}
	}
	deny("INSERT INTO chat_threads(id,created_at,updated_at) VALUES ('t','','')")
	deny("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m','unknown','{}','','','')")
	run("INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES ('t','fixture','','')")
	run("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m','t','{}','','','')")
	run("INSERT INTO agent_missions(id,thread_id,root_message_id,title,objective,created_at,updated_at) VALUES ('a','t','m','fixture','fixture','','')")
	deny("INSERT INTO agent_missions(id,thread_id,root_message_id,title,objective,created_at,updated_at) VALUES ('b','t','m','fixture','fixture','','')")
	run("DELETE FROM chat_threads WHERE id='t'")
	for _, name := range []string{"chat_messages", "agent_missions"} {
		var n int
		if err := db.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s", name)).Scan(&n); err != nil || n != 0 {
			t.Fatalf("cascade %s", name)
		}
	}
	var bad string
	if err := db.QueryRow("PRAGMA foreign_key_check").Scan(&bad); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign key integrity: %v", err)
	}
}

// Prove that the actual existing prospective profile gate rejects a materialized
// base-only candidate even if the caller supplies every trusted evidence bit.
// The file is an exclusively created synthetic fixture, never a user database.
func TestToriFreshBaseRefusedByExistingProfileGate(t *testing.T) {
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
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	u.RawQuery = "mode=rw"
	db, err := ncdriver.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	applyBaseFixture(t, db)
	if len(actualObjects(t, db)) != 110 {
		db.Close()
		t.Fatal("partial base fixture is incomplete even as a base")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil || len(before) == 0 {
		t.Fatal("missing actual base fixture")
	}
	decision := torifts.Inspect(context.Background(), torifts.Evidence{
		Root: root, RootValidated: true, ExclusiveAccess: true, CrossLanguageGatesVerified: true, FreshCreationAuthorized: true,
	})
	if decision.Action != torifts.Unavailable || decision.Reason != "reindex-required" {
		t.Fatalf("base-only fixture gate accepted: %+v", decision)
	}
	after, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("read-only refusal changed the synthetic file")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != torifts.DBFile {
		t.Fatal("read-only refusal changed synthetic root entries")
	}
}
