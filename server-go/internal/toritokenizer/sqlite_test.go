package toritokenizer

import (
	"database/sql"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"reflect"
	"strings"
	"testing"
)

func openMemory(t *testing.T) *sql.DB {
	t.Helper()
	db, err := ncdriver.Open(":memory:", fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, q := range []string{
		"CREATE TABLE raw(id TEXT PRIMARY KEY,text TEXT NOT NULL)",
		"CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)",
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var ver string
	if err = db.QueryRow("SELECT sqlite_version()").Scan(&ver); err != nil {
		t.Fatal(err)
	}
	t.Log("actual Go SQLite", ver)
	return db
}
func insertFixture(t *testing.T, db *sql.DB, id, text string) {
	t.Helper()
	p, err := PrepareIndex(text)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, v := range []struct {
		q string
		a []any
	}{
		{"INSERT INTO raw VALUES (?,?)", []any{id, text}},
		{"INSERT INTO messages_fts(message_id,thread_id,content) VALUES (?,?,?)", []any{id, "fixture", p}},
	} {
		if _, err = tx.Exec(v.q, v.a...); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
func queryIDs(t *testing.T, db *sql.DB, query, mode string) []string {
	t.Helper()
	match, err := LiteralMatch(query, mode)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT message_id FROM messages_fts WHERE messages_fts MATCH ? ORDER BY message_id", match)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}
func TestSQLiteQueryVectors(t *testing.T) {
	d := openMemory(t)
	f := vectors(t)
	for _, v := range f.Documents {
		insertFixture(t, d, v.ID, v.Text)
	}
	for _, v := range f.Queries {
		t.Run(v.Mode+"/"+v.Text, func(t *testing.T) {
			got := queryIDs(t, d, v.Text, v.Mode)
			if v.Expected == nil {
				t.Fatal("fixture missing exact expected result")
			}
			if !reflect.DeepEqual(got, v.Expected) {
				t.Errorf("got %v want %v", got, v.Expected)
			}
		})
	}
}
func TestSQLiteSyntheticDeleteReplaceReindex(t *testing.T) {
	d := openMemory(t)
	insertFixture(t, d, "a", "東京駅")
	insertFixture(t, d, "b", "한글 검색")
	want := func(text string, ids ...string) {
		t.Helper()
		got := queryIDs(t, d, text, "phrase")
		if strings.Join(got, ",") != strings.Join(ids, ",") {
			t.Fatalf("%s → %v want %v", text, got, ids)
		}
	}
	want("東京", "a")
	// Failed preparation happens before any raw/derived mutation.
	if _, err := PrepareIndex("x\x00y"); err == nil {
		t.Fatal("invalid replacement accepted")
	}
	want("東京", "a")
	replacement, err := PrepareIndex("京都工具")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, v := range []struct {
		q string
		a []any
	}{
		{"UPDATE raw SET text=? WHERE id='a'", []any{"京都工具"}},
		{"DELETE FROM messages_fts WHERE message_id='a'", nil},
		{"INSERT INTO messages_fts(message_id,thread_id,content) VALUES ('a','fixture',?)", []any{replacement}},
	} {
		if _, err = tx.Exec(v.q, v.a...); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	want("東京")
	want("京都", "a")
	want("한글", "b")
	var n int
	if err = d.QueryRow("SELECT count(*) FROM messages_fts WHERE message_id='a'").Scan(&n); err != nil || n != 1 {
		t.Fatal("duplicate derived row")
	}
	// Synthetic same-profile rebuild: prepare from all RAW rows before write.
	rows, err := d.Query("SELECT id,text FROM raw ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	var prepared [][2]string
	for rows.Next() {
		var id, text string
		if err = rows.Scan(&id, &text); err != nil {
			t.Fatal(err)
		}
		p, err := PrepareIndex(text)
		if err != nil {
			t.Fatal(err)
		}
		prepared = append(prepared, [2]string{id, p})
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	for _, fail := range []bool{true, false} {
		tx, err = d.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec("DELETE FROM messages_fts"); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		for i, p := range prepared {
			if _, err = tx.Exec("INSERT INTO messages_fts VALUES (?,'fixture',?)", p[0], p[1]); err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			if fail && i == 0 {
				break
			}
		}
		if fail {
			err = tx.Rollback()
		} else {
			err = tx.Commit()
		}
		if err != nil {
			t.Fatal(err)
		}
		want("京都", "a")
		want("한글", "b")
		want("東京")
	}
	tx, err = d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM messages_fts WHERE message_id='a'"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM raw WHERE id='a'"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	want("京都")
	want("한글", "b")
	if err = d.QueryRow("SELECT count(*) FROM raw").Scan(&n); err != nil || n != 1 {
		t.Fatal("raw unrelated fixture mutated")
	}
}

// Exercise the largest admitted term count against the actual FTS parser.
// This is an input-complexity bound, not a global query-latency guarantee.
func TestSQLiteAdmittedQueryBoundary(t *testing.T) {
	d := openMemory(t)
	latin := strings.TrimSpace(strings.Repeat("alpha ", MaxQueryTerms))
	han := strings.Repeat("中", 64)
	insertFixture(t, d, "a", latin)
	insertFixture(t, d, "b", han)
	for _, v := range []struct{ text, id string }{{latin, "a"}, {han, "b"}} {
		for _, mode := range []string{"all", "phrase"} {
			if got := queryIDs(t, d, v.text, mode); len(got) != 1 || got[0] != v.id {
				t.Fatalf("admitted boundary %s %d → %v", mode, len(v.text), got)
			}
		}
	}
}
