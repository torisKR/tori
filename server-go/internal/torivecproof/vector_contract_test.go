package torivecproof

// Synthetic ordinary SQLite only. No sqlitevec/FTS registration, Node,
// external extension loading, user DB or application startup.
import (
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("../../..", p))
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func literal(t *testing.T, s, pattern string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindAllStringSubmatch(s, -1)
	if len(m) != 1 || len(m[0]) != 2 {
		t.Fatalf("expected exact one source literal, got %d: %s", len(m), pattern)
	}
	return strings.TrimSpace(m[0][1])
}
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }
func open(t *testing.T) *sql.DB {
	t.Helper()
	db, e := ncdriver.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, e := db.Exec(q, args...); e != nil {
		t.Fatal(e)
	}
}
func wantErr(t *testing.T, db *sql.DB, q, detail string, args ...any) {
	t.Helper()
	_, e := db.Exec(q, args...)
	if e == nil || !strings.Contains(strings.ToLower(e.Error()), strings.ToLower(detail)) {
		t.Fatalf("expected %q failure, got %v", detail, e)
	}
}
func nodeVecDDL(t *testing.T) string {
	n := read(t, "electron/memory-service.ts")
	if len(regexp.MustCompile("(?m)^const DEFAULT_EMBEDDING_DIMENSIONS = 1536;$").FindAllString(n, -1)) != 1 {
		t.Fatal("Node actual default declaration changed")
	}
	start, end := strings.Index(n, "    private createTables(): void {"), strings.Index(n, "    // Ensure the vector table has the correct dimensions")
	if start < 0 || end <= start {
		t.Fatal("Node createTables boundary changed")
	}
	body := n[start:end]
	q := literal(t, body, "(?s)const createVectorTable = `([^`]+)`;")
	if strings.Count(body, "this.sqlite.exec(createVectorTable);") != 1 {
		t.Fatal("Node createVectorTable execution changed")
	}
	return strings.ReplaceAll(q, "${DEFAULT_EMBEDDING_DIMENSIONS}", "1536")
}
func goVecDDL(t *testing.T) string {
	g := read(t, "server-go/internal/schema/memory.go")
	f, e := parser.ParseFile(token.NewFileSet(), "memory.go", g, 0)
	if e != nil {
		t.Fatal(e)
	}
	constCount := 0
	var active *ast.FuncDecl
	for _, decl := range f.Decls {
		if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.CONST {
			for _, spec := range d.Specs {
				v, ok := spec.(*ast.ValueSpec)
				if !ok || len(v.Names) != 1 || v.Names[0].Name != "defaultEmbeddingDimensions" || len(v.Values) != 1 {
					continue
				}
				lit, ok := v.Values[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.INT || lit.Value != "1536" {
					t.Fatal("Go actual default dimension changed")
				}
				constCount++
			}
		}
		if d, ok := decl.(*ast.FuncDecl); ok && d.Name.Name == "createMemoryTables" {
			if active != nil {
				t.Fatal("duplicate Go createMemoryTables")
			}
			active = d
		}
	}
	if constCount != 1 || active == nil {
		t.Fatal("Go actual dimension/create function missing")
	}
	var list []string
	ast.Inspect(active.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		outer, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || outer.Sel.Name != "must" {
			return true
		}
		fmtCall, ok := call.Args[0].(*ast.CallExpr)
		if !ok || len(fmtCall.Args) != 2 {
			return true
		}
		sel, ok := fmtCall.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Sprintf" {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || ident.Name != "fmt" {
			return true
		}
		lit, ok := fmtCall.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		q, e := strconv.Unquote(lit.Value)
		if e != nil || !strings.Contains(q, "CREATE VIRTUAL TABLE IF NOT EXISTS memory_embeddings USING vec0") {
			return true
		}
		dim, ok := fmtCall.Args[1].(*ast.Ident)
		if !ok || dim.Name != "defaultEmbeddingDimensions" {
			t.Fatal("Go vec0 actual dimensions argument changed")
		}
		list = append(list, strings.TrimSpace(q))
		return true
	})
	if len(list) != 1 || strings.Count(list[0], "%d") != 1 {
		t.Fatal("Go exact vec0 create call changed")
	}
	return strings.ReplaceAll(list[0], "%d", "1536")
}

func TestToriVectorActualFreshDDLRequiresModule(t *testing.T) {
	n, g := nodeVecDDL(t), goVecDDL(t)
	if flat(n) != flat(g) || !strings.Contains(flat(n), "embedding FLOAT[1536]") {
		t.Fatalf("Node/Go exact DDL drift: %s != %s", n, g)
	}
	for _, q := range []string{n, g} {
		db := open(t)
		wantErr(t, db, q, "no such module: vec0")
	}
	db := open(t)
	var v, id string
	if e := db.QueryRow("SELECT sqlite_version(),sqlite_source_id()").Scan(&v, &id); e != nil {
		t.Fatal(e)
	}
	t.Log("approved pure-Go fixture SQLite", v, id)
}
func TestToriVectorOrdinaryBlobNotAReplacementForJSONWriter(t *testing.T) {
	node := read(t, "electron/memory-service.ts")
	goWrites := read(t, "server-go/internal/memories/writes.go")
	q := "INSERT INTO memory_embeddings (memory_id, embedding) VALUES (?, ?)"
	if !strings.Contains(node, ".prepare('"+q+"').run(id, JSON.stringify(embedding))") || !strings.Contains(goWrites, "`"+q+"`, id, emb.JSON") {
		t.Fatal("actual common JSON writer literal changed")
	}
	db := open(t)
	mustExec(t, db, "CREATE TABLE memory_embeddings(memory_id TEXT PRIMARY KEY, embedding BLOB NOT NULL)")
	// Both inherited writer boundaries pass JSON text, not a float32 BLOB.
	for _, id := range []string{"node", "go"} {
		mustExec(t, db, q, id, "[1,0]")
	}
	var typ string
	var stored []byte
	if e := db.QueryRow("SELECT typeof(embedding),embedding FROM memory_embeddings WHERE memory_id='node'").Scan(&typ, &stored); e != nil {
		t.Fatal(e)
	}
	if typ != "text" || string(stored) != "[1,0]" || len(stored) == 2*4 {
		t.Fatalf("unexpected ordinary SQLite coercion: %s %q", typ, stored)
	}
	if !strings.Contains(read(t, "server-go/internal/memories/search.go"), "len(stored) != 4*len(vec)") {
		t.Fatal("Go vector dimension guard changed")
	}
	// STRICT/check constraint cannot preserve the existing JSON write API.
	strict := open(t)
	mustExec(t, strict, "CREATE TABLE memory_embeddings(memory_id TEXT PRIMARY KEY, embedding BLOB NOT NULL CHECK(typeof(embedding)='blob' AND length(embedding)=8)) STRICT")
	wantErr(t, strict, q, "blob", "n", "[1,0]")
	mustExec(t, strict, q, "n", []byte{0, 0, 128, 63, 0, 0, 0, 0}) // exact little-endian f32(1,0)
	var n int
	if e := strict.QueryRow("SELECT count(*) FROM memory_embeddings").Scan(&n); e != nil || n != 1 {
		t.Fatal("positive strict BLOB control", n, e)
	}
}
func TestToriVectorOrdinaryNameOnlyReadinessFalsePositive(t *testing.T) {
	lazy := read(t, "server-go/internal/server/lazy.go")
	q := "SELECT 1 FROM sqlite_master WHERE name = 'memory_embeddings'"
	if !strings.Contains(lazy, "\""+q+"\"") {
		t.Fatal("actual readiness query changed")
	}
	db := open(t)
	mustExec(t, db, "CREATE TABLE memory_embeddings(memory_id TEXT PRIMARY KEY, embedding BLOB NOT NULL)")
	var ready int
	if e := db.QueryRow(q).Scan(&ready); e != nil || ready != 1 {
		t.Fatal("name-only query no longer demonstrates false-positive", ready, e)
	}
	// Real search and optimized Go shadow reads fail even while name probe is true.
	node := read(t, "electron/memory-service.ts")
	if !strings.Contains(node, "1 - vec_distance_cosine(embedding, ?) as score") {
		t.Fatal("Node query changed")
	}
	wantErr(t, db, "SELECT 1 - vec_distance_cosine(embedding, ?) AS score FROM memory_embeddings", "no such function", "[1,0]")
	goScan := read(t, "server-go/internal/memories/embed_scan.go")
	for _, q := range []string{"SELECT chunk_id, size, validity, rowids FROM memory_embeddings_chunks ORDER BY chunk_id", "SELECT vectors FROM memory_embeddings_vector_chunks00 WHERE rowid = ?", "SELECT rowid, id FROM memory_embeddings_rowids"} {
		if !strings.Contains(goScan, "`"+q+"`") {
			t.Fatal("Go real shadow query changed", q)
		}
		if strings.Contains(q, "?") {
			wantErr(t, db, q, "no such table", 1)
		} else {
			wantErr(t, db, q, "no such table")
		}
	}
	// Rebuild/dimension changes actually DROP then recreate vec0, not ordinary BLOB.
	mustExec(t, db, "DROP TABLE memory_embeddings")
	wantErr(t, db, nodeVecDDL(t), "no such module")
}
