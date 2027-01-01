package schema

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/yetone/alma/server-go/internal/torifts"
)

type freshMemoryNodePlan struct{ tables, addColumns, indexes, alreadyPresent []string }

// Extract actual Go string literals, not comments or arbitrary source snippets.
func memoryGoSourceLiterals(t *testing.T, paths ...string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, path := range paths {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				q, e := strconv.Unquote(lit.Value)
				if e != nil {
					t.Fatal(e)
				}
				out[strings.TrimSpace(q)] = true
			}
			return true
		})
	}
	return out
}
func memoryNodeLiteral(t *testing.T, source, name string) string {
	t.Helper()
	r := regexp.MustCompile("(?s)const "+name+" = `([^\x60]+)`;").FindAllStringSubmatch(source, -1)
	if len(r) != 1 {
		t.Fatalf("unreviewed memory literal %s", name)
	}
	return strings.TrimSpace(r[0][1])
}
func bindFreshMemory(t *testing.T) freshMemoryNodePlan {
	t.Helper()
	p := freshMemorySchemaDDL()
	if len(p.tables) != 4 || len(p.addColumns) != 1 || len(p.indexes) != 9 {
		t.Fatalf("unexpected memory ordinary plan: %d/%d/%d", len(p.tables), len(p.addColumns), len(p.indexes))
	}
	node := freshRead(t, "../../../electron/memory-service.ts")
	start := strings.Index(node, "    private createTables(): void {")
	end := strings.Index(node, "    // Ensure the vector table has the correct dimensions")
	if start < 0 || end <= start {
		t.Fatal("memory source literal boundary missing")
	}
	body := node[start:end]
	// The only reviewed static memory CREATE declarations: four ordinary plus
	// the required virtual table, whose DDL is NOT part of the executable plan.
	names := []string{"createMemoriesTable", "createMetadataTable", "createArchiveTable", "createSleepRunsTable"}
	var np freshMemoryNodePlan
	for _, name := range names {
		np.tables = append(np.tables, memoryNodeLiteral(t, body, name))
	}
	if !reflect.DeepEqual(trimDDL(p.tables), np.tables) {
		t.Fatal("ordinary memory table literals differ")
	}
	virtual := memoryNodeLiteral(t, body, "createVectorTable")
	if !strings.Contains(node, "const DEFAULT_EMBEDDING_DIMENSIONS = 1536;") || !strings.Contains(freshRead(t, "memory.go"), "const defaultEmbeddingDimensions = 1536") {
		t.Fatal("required vector dimension changed")
	}
	virtual = strings.ReplaceAll(virtual, "${DEFAULT_EMBEDDING_DIMENSIONS}", "1536")
	if strings.TrimSpace(freshMemoryRequiredVectorDDL) != virtual || !strings.Contains(virtual, "USING vec0(") {
		t.Fatal("required unresolved virtual table DDL differs")
	}
	goSQL := memoryGoSourceLiterals(t, "memory.go", "../startup/fts_indexes.go")
	goVirtual := strings.Replace(virtual, "FLOAT[1536]", "FLOAT[%d]", 1)
	if !goSQL[goVirtual] {
		t.Fatal("Go exact unresolved vector declaration differs")
	}
	for _, q := range np.tables {
		if !goSQL[q] {
			t.Fatal("ordinary memory table missing actual Go declaration")
		}
	}
	// Pinned Node execution sequence includes vec0 between the first and next
	// ordinary CREATE; compare static order but never execute it. Fresh memory
	// must still refuse service readiness without the independent vec0 proof.
	execCalls := regexp.MustCompile(`this\.sqlite\.exec\((create[A-Za-z]+Table)\);`).FindAllStringSubmatch(body, -1)
	var order []string
	for _, x := range execCalls {
		order = append(order, x[1])
	}
	if !slices.Equal(order, []string{"createMemoriesTable", "createVectorTable", "createMetadataTable", "createArchiveTable", "createSleepRunsTable"}) {
		t.Fatal("unreviewed memory source creation order")
	}
	indexBlock := regexp.MustCompile("(?s)const createIndexes = \\[([^\\]]+)\\];").FindAllStringSubmatch(body, -1)
	if len(indexBlock) != 1 {
		t.Fatal("memory index literal block missing")
	}
	for _, line := range strings.Split(indexBlock[0][1], "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "'CREATE INDEX IF NOT EXISTS ") || !strings.HasSuffix(line, "',") {
			t.Fatal("unreviewed memory index statement")
		}
		np.indexes = append(np.indexes, line[1:len(line)-2])
	}
	if len(np.indexes) != 7 {
		t.Fatal("memory base key count changed")
	}
	var cols []string
	for _, x := range regexp.MustCompile(`this\.sqlite\.exec\('(ALTER TABLE [^'\n]+)'\);`).FindAllStringSubmatch(body, -1) {
		cols = append(cols, x[1])
	}
	for _, q := range cols {
		if !goSQL[q] {
			t.Fatal("memory ALTER differs from Go source")
		}
		if strings.HasPrefix(q, "ALTER TABLE memory_sleep_runs ADD COLUMN ") {
			np.alreadyPresent = append(np.alreadyPresent, q)
		} else {
			np.addColumns = append(np.addColumns, q)
		}
	}
	if !slices.Equal(np.alreadyPresent, []string{"ALTER TABLE memory_sleep_runs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0", "ALTER TABLE memory_sleep_runs ADD COLUMN output_tokens INTEGER NOT NULL DEFAULT 0"}) || !slices.Equal(np.addColumns, []string{"ALTER TABLE memories ADD COLUMN user_id TEXT"}) || !slices.Equal(trimDDL(p.addColumns), np.addColumns) {
		t.Fatal("fresh vs already-present memory ADD scope differs")
	}
	userIndex := "CREATE INDEX IF NOT EXISTS idx_memories_user_id ON memories(user_id)"
	if strings.Count(body, "this.sqlite.exec('"+userIndex+"');") != 1 {
		t.Fatal("user_id index source changed")
	}
	np.indexes = append(np.indexes, userIndex)
	// Ordinary performance index is source-shared, but deferred in the old
	// startup methods. Fresh empty plan creates it without invoking those methods.
	perfIndex := "CREATE INDEX IF NOT EXISTS idx_memories_user_updated ON memories(user_id, updated_at)"
	if strings.Count(freshRead(t, "../../../electron/database-sqlite.ts"), "['memories', '"+perfIndex+"']") != 1 {
		t.Fatal("memory performance index changed")
	}
	np.indexes = append(np.indexes, perfIndex)
	if !slices.Equal(trimDDL(p.indexes), np.indexes) {
		t.Fatal("memory indexes differ")
	}
	for _, q := range np.indexes {
		if !goSQL[q] {
			t.Fatal("memory index missing actual Go literal")
		}
	}
	// The exact currently reviewed createTables block contains no second
	// ordinary DDL outside the explicit four, three ADDs and eight indexes.
	// The ninth index is the separately sourced ordinary deferred index.
	wanted := append(append(append(append([]string{}, np.tables...), np.addColumns...), np.alreadyPresent...), np.indexes[:8]...)
	got := ordinaryNodeLiterals(body)
	slices.Sort(wanted)
	slices.Sort(got)
	if !slices.Equal(got, wanted) {
		t.Fatal("memory ordinary source declaration inventory changed")
	}
	for _, q := range append(append(append([]string{}, p.tables...), p.addColumns...), p.indexes...) {
		if strings.Contains(q, ";") || strings.Contains(strings.ToLower(q), "vec0") || strings.Contains(q, "memory_embeddings") || strings.Contains(q, "fts_metadata") {
			t.Fatal("unreviewed SQL in ordinary memory plan")
		}
	}
	return np
}
func TestToriFreshMemoryOrdinarySourceParity(t *testing.T) {
	bindFreshMemory(t)
	if err := freshMemoryBootstrapGate(); !errors.Is(err, errFreshMemoryVectorUnavailable) || !strings.Contains(err.Error(), "memory_embeddings vec0") {
		t.Fatal("ordinary memory plan did not explain required unavailable vector runtime")
	}
}

// Test-only, single fresh synthetic transaction for the reviewed ordinary76
// and four ordinary memory tables. Reuses the approved ordinary Go plan;
// the memory extension is independently sourced from Go or Node literals.
func applyFreshOrdinaryAndMemoryFixture(t *testing.T, db *sql.DB, node bool, rollback bool) {
	t.Helper()
	np := bindFreshMemory(t)
	bindOrdinaryNodePlan(t)
	base, baseIdx := checkBaseDDL(t)
	ordinary := freshOrdinarySchemaDDL()
	memory := freshMemorySchemaDDL()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ordinaryExec(t, tx, base)
	ordinaryExec(t, tx, ordinary.laterTables)
	ordinaryExec(t, tx, ordinary.referenceDDL)
	for _, q := range ordinary.addColumns {
		if ordinaryColumnPresent(t, tx, q) {
			t.Fatal("duplicate ordinary add")
		}
		ordinaryExec(t, tx, []string{q})
	}
	ordinaryExec(t, tx, baseIdx)
	ordinaryExec(t, tx, ordinary.extraIndexes)
	tables, columns, indexes := memory.tables, memory.addColumns, memory.indexes
	if node {
		tables, columns, indexes = np.tables, np.addColumns, np.indexes
	}
	ordinaryExec(t, tx, tables)
	for _, q := range np.alreadyPresent {
		if !ordinaryColumnPresent(t, tx, q) {
			t.Fatal("expected fresh sleep token column missing")
		}
	}
	for _, q := range columns {
		if ordinaryColumnPresent(t, tx, q) {
			t.Fatal("unexpectedly existing memory user_id")
		}
		ordinaryExec(t, tx, []string{q})
	}
	ordinaryExec(t, tx, indexes)
	if rollback {
		if _, err = tx.Exec("CREATE INDEX failed_memory_final ON nonexistent_table(id)"); err == nil {
			t.Fatal("late synthetic DDL did not fail")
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
func TestToriFreshMemoryActualOrdinaryParity(t *testing.T) {
	goDB, nodeDB := freshInMemoryDB(t), freshInMemoryDB(t)
	applyFreshOrdinaryAndMemoryFixture(t, goDB, false, false)
	applyFreshOrdinaryAndMemoryFixture(t, nodeDB, true, false)
	if !reflect.DeepEqual(schemaSQLRows(t, goDB), schemaSQLRows(t, nodeDB)) {
		t.Fatal("actual memory schema parity fails")
	}
	objects := actualObjects(t, goDB)
	counts := map[string]int{}
	for name, kind := range objects {
		counts[kind]++
		if kind == "table" {
			if !regexp.MustCompile(`^[a-z_][a-z_0-9]*$`).MatchString(name) {
				t.Fatal("unexpected fixture identifier")
			}
			var n int
			if err := goDB.QueryRow("SELECT count(*) FROM main." + name).Scan(&n); err != nil || n != 0 {
				t.Fatalf("nonempty table %s", name)
			}
		}
		if strings.HasPrefix(name, "memory_embeddings") || strings.HasPrefix(name, "messages_fts") || strings.HasPrefix(name, "activity_ocr_fts") || strings.HasPrefix(name, "chat_threads_title_fts") || name == "fts_metadata" || name == "tori_database_identity" || name == "providers_new" || name == "mcp_oauth_tokens_new" {
			t.Fatalf("forbidden schema object %s", name)
		}
	}
	if len(objects) != 220 || counts["table"] != 80 || counts["index"] != 132 || counts["trigger"] != 8 {
		t.Fatalf("unexpected ordinary+memory scope: %v", counts)
	}
	for _, table := range []string{"memories", "memory_metadata", "memory_archive", "memory_sleep_runs"} {
		if objects[table] != "table" {
			t.Fatal("missing ordinary memory table")
		}
	}
	var n int
	if err := goDB.QueryRow("SELECT count(*) FROM memory_metadata").Scan(&n); err != nil || n != 0 {
		t.Fatal("embedding metadata was seeded")
	}
	if freshMemoryBootstrapGate() == nil {
		t.Fatal("ordinary plan falsely made memory ready")
	}
}
func TestToriFreshMemoryAtomicRollback(t *testing.T) {
	for _, node := range []bool{false, true} {
		t.Run(fmt.Sprint(node), func(t *testing.T) {
			db := freshInMemoryDB(t)
			applyFreshOrdinaryAndMemoryFixture(t, db, node, true)
			if len(schemaSQLRows(t, db)) != 0 {
				t.Fatal("late memory failure leaked earlier schema")
			}
		})
	}
}
func TestToriFreshMemoryOrdinaryConstraints(t *testing.T) {
	db := freshInMemoryDB(t)
	applyFreshOrdinaryAndMemoryFixture(t, db, false, false)
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES ('t','synthetic','','')")
	exec("INSERT INTO memories(id,content,metadata,thread_id,user_id,created_at,updated_at) VALUES ('m','synthetic','{}','t','u','','')")
	exec("INSERT INTO memory_archive(id,original_id,content,metadata,thread_id,original_created_at,original_updated_at,archived_at,archived_reason,archived_by) VALUES ('a','m','synthetic','{}','t','','','','fixture','fixture')")
	exec("DELETE FROM chat_threads WHERE id='t'")
	var thread, user sql.NullString
	if err := db.QueryRow("SELECT thread_id,user_id FROM memories WHERE id='m'").Scan(&thread, &user); err != nil || thread.Valid || !user.Valid || user.String != "u" {
		t.Fatalf("memory FK SET NULL/user scope: %v %v %v", thread, user, err)
	}
	if err := db.QueryRow("SELECT thread_id FROM memory_archive WHERE id='a'").Scan(&thread); err != nil || !thread.Valid || thread.String != "t" {
		t.Fatal("archive original plain thread id not retained")
	}
	if _, err := db.Exec("INSERT INTO memories(id,content,metadata,created_at,updated_at) VALUES ('bad',NULL,'{}','','')"); err == nil {
		t.Fatal("required memory content accepted NULL")
	}
	exec("INSERT INTO memory_sleep_runs(id,started_at,status,trigger) VALUES ('r','','queued','fixture')")
	var d [8]int
	if err := db.QueryRow("SELECT examined,archived_exact,archived_expired,archived_orphan,archived_similarity,archived_llm,input_tokens,output_tokens FROM memory_sleep_runs WHERE id='r'").Scan(&d[0], &d[1], &d[2], &d[3], &d[4], &d[5], &d[6], &d[7]); err != nil || d != ([8]int{}) {
		t.Fatalf("sleep defaults: %v %v", d, err)
	}
	exec("INSERT INTO memory_metadata(key,value) VALUES ('synthetic','fixture')")
	if _, err := db.Exec("INSERT INTO memory_metadata(key,value) VALUES ('synthetic','duplicate')"); err == nil {
		t.Fatal("memory metadata primary key duplicate accepted")
	}
	rows, err := db.Query("SELECT name FROM pragma_index_info('idx_memories_user_updated') ORDER BY seqno")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err = rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if err = rows.Err(); err != nil || !slices.Equal(keys, []string{"user_id", "updated_at"}) {
		t.Fatalf("memory user/update index keys %v %v", keys, err)
	}
	var bad string
	if err = db.QueryRow("PRAGMA foreign_key_check").Scan(&bad); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign integrity: %v", err)
	}
}
func TestToriFreshMemoryOrdinaryOnlyProfileRefused(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "Tori")
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, torifts.DBFile)
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.ToSlash(file)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=rw"}
	db, err := ncdriver.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	applyFreshOrdinaryAndMemoryFixture(t, db, false, false)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil || len(before) == 0 {
		t.Fatal("fixture absent")
	}
	result := torifts.Inspect(context.Background(), torifts.Evidence{Root: root, RootValidated: true, ExclusiveAccess: true, CrossLanguageGatesVerified: true, FreshCreationAuthorized: true})
	if result.Action != torifts.Unavailable || result.Reason != "reindex-required" {
		t.Fatalf("ordinary memory-only fixture accepted: %+v", result)
	}
	if freshMemoryBootstrapGate() == nil {
		t.Fatal("memory gate bypassed")
	}
	after, err := os.ReadFile(file)
	if err != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("refusal mutated profile fixture")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != torifts.DBFile {
		t.Fatal("refusal created sidecar")
	}
}
