package toriftsop

import (
	"database/sql"
	"errors"
	"fmt"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"reflect"
	"strings"
	"testing"
)

func memory(t *testing.T) *sql.DB {
	t.Helper()
	d, err := ncdriver.Open(":memory:", fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	for _, q := range []string{
		"CREATE TABLE chat_messages(id TEXT PRIMARY KEY, thread_id TEXT, message TEXT NOT NULL)",
		"CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)",
	} {
		if _, err = d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var v string
	if err = d.QueryRow("SELECT sqlite_version()").Scan(&v); err != nil {
		t.Fatal(err)
	}
	t.Log("synthetic Go SQLite", v)
	return d
}
func rawRows(t *testing.T, d *sql.DB) [][3]string {
	t.Helper()
	rows, err := d.Query("SELECT id,thread_id,message FROM chat_messages ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := [][3]string{}
	for rows.Next() {
		var v [3]string
		if err = rows.Scan(&v[0], &v[1], &v[2]); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
func derivedRows(t *testing.T, d *sql.DB) [][3]string {
	t.Helper()
	rows, err := d.Query("SELECT message_id,thread_id,content FROM messages_fts ORDER BY message_id,thread_id,content")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := [][3]string{}
	for rows.Next() {
		var v [3]string
		if err = rows.Scan(&v[0], &v[1], &v[2]); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
func mustPlan(t *testing.T, r Request) Plan {
	t.Helper()
	p, err := CompileReview(abstractReviewSnapshot(), r)
	if err != nil || p.ExecutionAuthorized() {
		t.Fatalf("review-only specimen invalid %v", err)
	}
	return p
}

// Synthetic test interpreter only. Not package code, not runtime authority.
// A real adapter must independently bind verified owner/generation/lease,
// raw text and scope authorization to the SAME transaction before checks.
func fixtureApply(d *sql.DB, p Plan, failAfterFirst bool) error {
	if p.ExecutionAuthorized() || p.Status() != "blocked-review-plan" || !p.RequiresSameTransaction() {
		return errors.New("fixture wrong status")
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range p.Checks() {
		var n int
		if err = tx.QueryRow(c.Statement.SQL, c.Statement.Args...).Scan(&n); err != nil {
			return err
		}
		if n != c.ExpectCount {
			return fmt.Errorf("precondition mismatch: %d != %d", n, c.ExpectCount)
		}
	}
	for i, w := range p.Writes() {
		if _, err = tx.Exec(w.SQL, w.Args...); err != nil {
			return err
		}
		if failAfterFirst && i == 0 {
			return errors.New("synthetic forced failure")
		}
	}
	return tx.Commit()
}
func fixtureSearch(t *testing.T, d *sql.DB, p Plan) []string {
	t.Helper()
	if p.ExecutionAuthorized() || len(p.Writes()) != 0 {
		t.Fatal("fixture invalid")
	}
	q, ok := p.Query()
	if !ok {
		t.Fatal("missing query")
	}
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := tx.Query(q.SQL, q.Args...)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return out
}
func TestSyntheticScopedChecksRawPreservationAndRollback(t *testing.T) {
	d := memory(t)
	// Original synthetic text only. No ownership, generation or complete marker
	// is created in this DB; hypothetical snapshots compile inert test specimens.
	for _, v := range [][3]string{{"a", "red", "東京駅"}, {"b", "blue", "東京駅"}, {"c", "red", "한글 검색"}} {
		if _, err := d.Exec("INSERT INTO chat_messages VALUES (?,?,?)", v[0], v[1], v[2]); err != nil {
			t.Fatal(err)
		}
		if err := fixtureApply(d, mustPlan(t, Request{Operation: Replace, MessageID: v[0], ThreadID: v[1], Text: v[2]}), false); err != nil {
			t.Fatal(err)
		}
	}
	rawBefore := rawRows(t, d)
	before := derivedRows(t, d)
	noChange := func() {
		t.Helper()
		if !reflect.DeepEqual(rawRows(t, d), rawBefore) || !reflect.DeepEqual(derivedRows(t, d), before) {
			t.Fatal("failed operation changed raw or derived rows")
		}
	}
	for _, r := range []Request{
		{Operation: Replace, MessageID: "a", ThreadID: "blue", Text: "invalid-scope"},
		{Operation: Replace, MessageID: "missing", ThreadID: "red", Text: "invalid-missing-raw"},
		{Operation: DeleteMessage, MessageID: "b", ThreadID: "red"},
	} {
		if err := fixtureApply(d, mustPlan(t, r), false); err == nil {
			t.Fatal("wrong raw scope accepted")
		}
		noChange()
	}
	if err := fixtureApply(d, mustPlan(t, Request{Operation: Replace, MessageID: "a", ThreadID: "red", Text: "京都"}), true); err == nil {
		t.Fatal("injected write failure absent")
	}
	noChange()
	for _, snapshot := range []Snapshot{{}, func() Snapshot { s := abstractReviewSnapshot(); s.Version = "6"; return s }(), func() Snapshot { s := abstractReviewSnapshot(); s.Generation = "core-candidate-complete"; return s }()} {
		p, err := CompileReview(snapshot, Request{Operation: DeleteThread, ThreadID: "red"})
		if err == nil || p.ExecutionAuthorized() || len(p.Writes()) != 0 {
			t.Fatal("unsupported generation emitted SQL")
		}
		noChange()
	}
	if _, err := d.Exec("INSERT INTO messages_fts VALUES ('a','blue','stale')"); err != nil {
		t.Fatal(err)
	}
	before = derivedRows(t, d)
	if err := fixtureApply(d, mustPlan(t, Request{Operation: Replace, MessageID: "a", ThreadID: "red", Text: "東京駅"}), false); err == nil {
		t.Fatal("cross-thread derived row accepted")
	}
	noChange()
	// Same ID wrong-thread delete also denied. Remove only the injected test
	// fault explicitly, not through an unsafe automatic healing operation.
	if err := fixtureApply(d, mustPlan(t, Request{Operation: DeleteMessage, MessageID: "a", ThreadID: "red"}), false); err == nil {
		t.Fatal("cross-thread derived delete accepted")
	}
	noChange()
	if _, err := d.Exec("DELETE FROM messages_fts WHERE message_id='a' AND thread_id='blue'"); err != nil {
		t.Fatal(err)
	}
	// Orphan and wrong-thread derived search rows must not escape raw join.
	if _, err := d.Exec("INSERT INTO messages_fts VALUES ('orphan','red','東 東京 京'),('b','red','東 東京 京')"); err != nil {
		t.Fatal(err)
	}
	want := func(thread, q string, ids ...string) {
		t.Helper()
		got := fixtureSearch(t, d, mustPlan(t, Request{Operation: SearchThread, ThreadID: thread, Query: q, Mode: "all", Limit: 50}))
		if strings.Join(got, ",") != strings.Join(ids, ",") {
			t.Fatalf("search scope %q: %v want %v", thread, got, ids)
		}
	}
	want("red", "東京", "a")
	want("blue", "東京", "b")
	want("red", "東京 OR *")
	// Empty text deletes only the derived row. The raw fixture remains.
	if err := fixtureApply(d, mustPlan(t, Request{Operation: Replace, MessageID: "c", ThreadID: "red", Text: ""}), false); err != nil {
		t.Fatal(err)
	}
	want("red", "한글")
	if err := fixtureApply(d, mustPlan(t, Request{Operation: DeleteMessage, MessageID: "a", ThreadID: "red"}), false); err != nil {
		t.Fatal(err)
	}
	want("red", "東京")
	if err := fixtureApply(d, mustPlan(t, Request{Operation: DeleteThread, ThreadID: "red"}), false); err != nil {
		t.Fatal(err)
	}
	want("blue", "東京", "b")
	if !reflect.DeepEqual(rawRows(t, d), rawBefore) {
		t.Fatal("compiled operations changed raw messages")
	}
	if got := derivedRows(t, d); len(got) != 1 || got[0][0] != "b" || got[0][1] != "blue" {
		t.Fatal("thread delete escaped scope")
	}
	var n int
	if err := d.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('fts_metadata','tori_database_identity')").Scan(&n); err != nil || n != 0 {
		t.Fatal("fixture minted generation marker")
	}
}

// FTS5 UNINDEXED columns can retain INTEGER/REAL/BLOB storage, unlike
// raw TEXT affinity. The exact logical ID must not evade the corruption
// guard simply because an unindexed comparison has no affinity.
func TestSyntheticLogicalIDStorageAliasesRejected(t *testing.T) {
	for _, tc := range []struct{ name, id, thread, insert string }{
		{"integer-message", "123", "red", "INSERT INTO messages_fts VALUES (123,'blue','stale')"},
		{"real-message", "123.0", "red", "INSERT INTO messages_fts VALUES (123.0,'blue','stale')"},
		{"blob-message", "123", "red", "INSERT INTO messages_fts VALUES (CAST('123' AS BLOB),'red','stale')"},
		{"blob-raw", "123", "red", "INSERT INTO chat_messages VALUES(CAST('123' AS BLOB),'blue','stale')"},
		{"numeric-thread", "m", "456", "INSERT INTO messages_fts VALUES ('m',456,'stale')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := memory(t)
			if _, err := d.Exec("INSERT INTO chat_messages VALUES(?,?,?)", tc.id, tc.thread, "raw"); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Exec(tc.insert); err != nil {
				t.Fatal(err)
			}
			before := typedAliasSnapshot(t, d)
			for _, op := range []Operation{Replace, DeleteMessage} {
				r := Request{Operation: op, MessageID: tc.id, ThreadID: tc.thread}
				if op == Replace {
					r.Text = "fixture"
				}
				if err := fixtureApply(d, mustPlan(t, r), false); err == nil {
					t.Fatalf("%s accepted malformed storage alias", op)
				}
				if !reflect.DeepEqual(before, typedAliasSnapshot(t, d)) {
					t.Fatal("failed check mutated synthetic DB")
				}
			}
			// The alias must not authorize a thread-wide derived delete either.
			if tc.name == "numeric-thread" || tc.name == "blob-message" {
				if err := fixtureApply(d, mustPlan(t, Request{Operation: DeleteThread, ThreadID: tc.thread}), false); err == nil {
					t.Fatal("malformed in-scope alias accepted by thread delete")
				}
				if !reflect.DeepEqual(before, typedAliasSnapshot(t, d)) {
					t.Fatal("thread deletion changed synthetic DB")
				}
			}
		})
	}
	d := memory(t)
	if _, err := d.Exec("INSERT INTO chat_messages VALUES('123','456','raw')"); err != nil {
		t.Fatal(err)
	}
	if err := fixtureApply(d, mustPlan(t, Request{Operation: Replace, MessageID: "123", ThreadID: "456", Text: "fixture"}), false); err != nil {
		t.Fatal(err)
	}
	if got := fixtureSearch(t, d, mustPlan(t, Request{Operation: SearchThread, ThreadID: "456", Query: "fixture", Mode: "all", Limit: 3})); !reflect.DeepEqual(got, []string{"123"}) {
		t.Fatalf("legitimate text ID lost: %v", got)
	}
	// Type-explicit joins must never return a malformed ID, even if a future
	// SQLite engine changes coercion/planner behavior.
	if _, err := d.Exec("INSERT INTO messages_fts VALUES(123,'456','fixture')"); err != nil {
		t.Fatal(err)
	}
	if got := fixtureSearch(t, d, mustPlan(t, Request{Operation: SearchThread, ThreadID: "456", Query: "fixture", Mode: "all", Limit: 3})); !reflect.DeepEqual(got, []string{"123"}) {
		t.Fatalf("malformed search hit or duplicate: %v", got)
	}
	if _, err := d.Exec("DELETE FROM messages_fts WHERE typeof(message_id)='integer'"); err != nil {
		t.Fatal(err)
	}
	if err := fixtureApply(d, mustPlan(t, Request{Operation: DeleteMessage, MessageID: "123", ThreadID: "456"}), false); err != nil {
		t.Fatal(err)
	}
	if got := fixtureSearch(t, d, mustPlan(t, Request{Operation: SearchThread, ThreadID: "456", Query: "fixture", Mode: "all", Limit: 3})); len(got) != 0 {
		t.Fatal(got)
	}
	if len(rawRows(t, d)) != 1 {
		t.Fatal("derived removal touched raw fixture")
	}
}
func typedAliasSnapshot(t *testing.T, d *sql.DB) []string {
	t.Helper()
	out := []string{}
	for _, q := range []string{
		"SELECT typeof(id)||':'||hex(id)||':'||typeof(thread_id)||':'||hex(thread_id)||':'||hex(message) FROM chat_messages ORDER BY rowid",
		"SELECT typeof(message_id)||':'||hex(message_id)||':'||typeof(thread_id)||':'||hex(thread_id)||':'||hex(content) FROM messages_fts ORDER BY rowid",
	} {
		rows, err := d.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var v string
			if err = rows.Scan(&v); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			out = append(out, v)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
	}
	return out
}
