package torifts

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"github.com/yetone/alma/server-go/internal/toritokenizer"
)

func newOrdinaryRoot(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "Tori")
	if err = os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	return p
}
func reviewEvidence(p string) Evidence {
	return Evidence{Root: p, RootValidated: true, FreshCreationAuthorized: true}
}
func reviewLease(t *testing.T, p string) *FreshOrdinaryLease {
	t.Helper()
	l, err := AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}
func TestOrdinaryFreshReviewActualAtomicCandidate(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	r := InitializeFreshOrdinaryReview(context.Background(), l)
	if !r.CandidateInitialized || !r.Committed || r.ReadyForApp || r.Reason != OrdinaryReviewGeneration || len(r.Blockers) != 4 {
		t.Fatalf("unexpected result %+v", r)
	}
	path := filepath.Join(p, DBFile)
	if !observeOrdinaryReviewFile(context.Background(), path) {
		t.Fatal("exact immutable candidate observation failed")
	}
	db, err := ncdriver.Open(immutableURI(path), fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	for name, want := range map[string]int{
		"memory_embeddings": 0, "messages_fts": 1, "activity_ocr_fts": 0, "chat_threads_title_fts": 0, "messages_fts_map": 0, "messages_fts_new": 0,
	} {
		if err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name=?", name).Scan(&n); err != nil || n != want {
			t.Fatalf("candidate object %s %d %v", name, n, err)
		}
	}
	for key, want := range map[string]string{"version": Version, "tori_message_tokenizer_profile": Profile, "tori_message_fts_generation": OrdinaryReviewGeneration} {
		var v string
		if err = db.QueryRow("SELECT value FROM fts_metadata WHERE key=?", key).Scan(&v); err != nil || v != want {
			t.Fatalf("unexpected marker %s %q %v", key, v, err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before := fingerprints(t, p)
	e := reviewEvidence(p)
	e.ExclusiveAccess = true
	e.CrossLanguageGatesVerified = true
	decision := Inspect(context.Background(), e)
	if decision.Action != Unavailable || decision.Reason != "reindex-required" {
		t.Fatalf("partial profile incorrectly admitted %+v", decision)
	}
	if again := InitializeFreshOrdinaryReview(context.Background(), l); again.CandidateInitialized || again.Committed || again.ReadyForApp {
		t.Fatalf("lease reused %+v", again)
	}
	if _, err = AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p)); err == nil {
		t.Fatal("existing profile accepted")
	}
	if !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("refusal changed review candidate")
	}
}
func TestOrdinaryFreshReviewRefusesOldAndUnsafeRoot(t *testing.T) {
	for _, kind := range []string{"old-v6", "zero", "sidecar", "unknown", "symlink", "writable-root", "writable-parent", "unverified"} {
		t.Run(kind, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			e := reviewEvidence(p)
			switch kind {
			case "old-v6":
				// Synthetic old v6 marker and original chat payload, never migrated.
				db, err := ncdriver.Open(filepath.Join(p, DBFile))
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.Exec("CREATE TABLE chat_messages(id TEXT PRIMARY KEY,message TEXT); INSERT INTO chat_messages VALUES ('original','keep'); CREATE TABLE fts_metadata(key TEXT PRIMARY KEY,value TEXT); INSERT INTO fts_metadata VALUES ('version','6')"); err != nil {
					t.Fatal(err)
				}
				if err = db.Close(); err != nil {
					t.Fatal(err)
				}
			case "zero":
				if err := os.WriteFile(filepath.Join(p, DBFile), nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "sidecar":
				if err := os.WriteFile(filepath.Join(p, DBFile+"-wal"), []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				if err := os.WriteFile(filepath.Join(p, "other"), []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(filepath.Join(p, "missing"), filepath.Join(p, DBFile)); err != nil {
					t.Fatal(err)
				}
			case "writable-root":
				if err := os.Chmod(p, 0770); err != nil {
					t.Fatal(err)
				}
			case "writable-parent":
				if err := os.Chmod(filepath.Dir(p), 0777); err != nil {
					t.Fatal(err)
				}
			case "unverified":
				e.FreshCreationAuthorized = false
			}
			before := fingerprints(t, p)
			if l, err := AcquireFreshOrdinaryReviewLease(context.Background(), e); err == nil || l != nil {
				t.Fatalf("unsafe root accepted %s", kind)
			}
			if !reflect.DeepEqual(before, fingerprints(t, p)) {
				t.Fatal("old/unsafe root changed")
			}
		})
	}
}
func TestOrdinaryLeaseEnforcesCooperatingCrossProcessExclusion(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	if other, err := AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p)); err == nil || other != nil {
		t.Fatal("same-process second independent FD acquired flock")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestOrdinaryLeaseChildFixture$")
	cmd.Env = []string{"TORI_ORDINARY_LEASE_TEST_ROOT=" + p}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child fixture: %v %s", err, out)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	l2, err := AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p))
	if err != nil {
		t.Fatal("released lease cannot be reacquired on still-empty fixture")
	}
	if err = l2.Close(); err != nil {
		t.Fatal(err)
	}
}
func TestOrdinaryLeaseChildFixture(t *testing.T) {
	// No app process and no user directory: this test binary runs only to
	// attempt the exact advisory lock on the parent's synthetic temp root.
	p := os.Getenv("TORI_ORDINARY_LEASE_TEST_ROOT")
	if p == "" {
		return
	}
	if l, err := AcquireFreshOrdinaryReviewLease(context.Background(), reviewEvidence(p)); err == nil || l != nil {
		t.Fatal("cooperating child acquired held lease")
	}
}
func TestOrdinaryRollbackAndExclusiveCreate(t *testing.T) {
	for _, at := range []string{"after-exclusive-create", "after-base-schema", "after-fts-schema", "after-profile-markers", "before-commit"} {
		t.Run(at, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			r := initializeOrdinaryReview(context.Background(), l, func(stage string) error {
				if stage == at {
					return errors.New("synthetic failure")
				}
				return nil
			})
			if r.CandidateInitialized || r.Committed || r.ReadyForApp {
				t.Fatalf("failure accepted %+v", r)
			}
			path := filepath.Join(p, DBFile)
			info, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() > 0 {
				db, err := ncdriver.Open(immutableURI(path))
				if err != nil {
					t.Fatal(err)
				}
				var n int
				if err = db.QueryRow("SELECT count(*) FROM sqlite_schema").Scan(&n); err != nil || n != 0 {
					t.Fatalf("rollback leaked schema %d %v", n, err)
				}
				if err = db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			before := fingerprints(t, p)
			if again := InitializeFreshOrdinaryReview(context.Background(), l); again.CandidateInitialized || again.Committed || again.ReadyForApp {
				t.Fatal("retry accepted")
			}
			if !reflect.DeepEqual(before, fingerprints(t, p)) {
				t.Fatal("failure retry changed files")
			}
		})
	}
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	sentinel := []byte("competing original fixture")
	r := initializeOrdinaryReview(context.Background(), l, func(stage string) error {
		if stage == "before-exclusive-create" {
			return os.WriteFile(filepath.Join(p, DBFile), sentinel, 0600)
		}
		return nil
	})
	b, err := os.ReadFile(filepath.Join(p, DBFile))
	if err != nil || !reflect.DeepEqual(b, sentinel) || r.CandidateInitialized || r.Committed {
		t.Fatal("exclusive create replaced competing file")
	}
}
func TestOrdinaryPostCommitObserverRefusesUnexpectedMutation(t *testing.T) {
	for _, q := range []string{
		"DROP INDEX idx_memories_user_updated",
		"CREATE TABLE unexpected_fixture(id TEXT)",
		"INSERT INTO memories(id,content,metadata,created_at,updated_at) VALUES ('a','unexpected','{}','','')",
		"INSERT INTO tori_database_identity VALUES ('unexpected','marker')",
		"INSERT INTO messages_fts VALUES ('unexpected','thread','fixture')",
	} {
		t.Run(q, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			r := initializeOrdinaryReview(context.Background(), l, func(stage string) error {
				if stage != "after-commit" {
					return nil
				}
				d, err := ncdriver.Open(coreRWURI(filepath.Join(p, DBFile)), fts5.Register)
				if err != nil {
					return err
				}
				_, err = d.Exec(q)
				return errors.Join(err, d.Close())
			})
			if r.CandidateInitialized || !r.Committed || r.ReadyForApp {
				t.Fatalf("post-commit mutation accepted %+v", r)
			}
		})
	}
}

func TestOrdinaryReviewLeaseCopyCannotReauthorize(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	copied := *l
	if err := copied.Close(); err != nil {
		t.Fatal(err)
	}
	if r := InitializeFreshOrdinaryReview(context.Background(), l); r.CandidateInitialized || r.Committed || r.ReadyForApp {
		t.Fatal("copied descriptor did not close shared lease")
	}
	if _, err := os.Lstat(filepath.Join(p, DBFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("closed lease created database")
	}
	var zero FreshOrdinaryLease
	if r := InitializeFreshOrdinaryReview(context.Background(), &zero); r.CandidateInitialized || r.Committed {
		t.Fatal("zero lease accepted")
	}
}
func TestOrdinaryReviewDeniesWritableTransientJournal(t *testing.T) {
	p := newOrdinaryRoot(t)
	l := reviewLease(t, p)
	mutated := false
	r := initializeOrdinaryReview(context.Background(), l, func(stage string) error {
		if stage != "before-commit" {
			return nil
		}
		if err := os.Chmod(filepath.Join(p, DBFile+"-journal"), 0666); err != nil {
			return err
		}
		mutated = true
		return nil
	})
	if !mutated || r.CandidateInitialized || r.Committed || r.ReadyForApp {
		t.Fatalf("writable journal accepted %+v", r)
	}
}

// This test-only SQLite transaction demonstrates that the exact full ordinary
// schema supports the proposed bound raw/derived query shape. It explicitly
// does not promote the persisted generation or authorize an application write.
func TestOrdinaryReviewFullSchemaScopedRawFTSFixture(t *testing.T) {
	ctx := context.Background()
	db, err := ncdriver.Open(":memory:", fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if !applyOrdinary80(ctx, tx) || !applyReviewMarkersAndFTS(ctx, tx) || !observeOrdinaryReview(ctx, tx) {
		tx.Rollback()
		t.Fatal("full fixture schema")
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, v := range [][3]string{{"a", "red", "東京駅"}, {"b", "blue", "東京駅"}} {
		if _, err = db.Exec("INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES (?,'fixture','','')", v[1]); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES (?,?,?,'','','')", v[0], v[1], v[2]); err != nil {
			t.Fatal(err)
		}
		content, err := toritokenizer.PrepareIndex(v[2])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO messages_fts VALUES (?,?,?)", v[0], v[1], content); err != nil {
			t.Fatal(err)
		}
	}
	q, err := toritokenizer.LiteralMatch("東京", "all")
	if err != nil {
		t.Fatal(err)
	}
	query := "SELECT messages_fts.message_id FROM messages_fts JOIN chat_messages m ON m.id=messages_fts.message_id AND m.thread_id=messages_fts.thread_id WHERE messages_fts MATCH ? AND messages_fts.thread_id=?"
	var id string
	if err = db.QueryRow(query, q, "red").Scan(&id); err != nil || id != "a" {
		t.Fatal("full-schema scoped MATCH")
	}
	// Inject failure after derived deletion, then rollback; raw and index remain.
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM messages_fts WHERE message_id='a' AND thread_id='red'"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("INSERT INTO nonexistent_fixture VALUES (1)"); err == nil {
		t.Fatal("missing injected failure")
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(query, q, "red").Scan(&id); err != nil || id != "a" {
		t.Fatal("full-schema derived rollback failed")
	}
	// Raw reference triggers and derived scoped deletion can share transaction.
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM messages_fts WHERE thread_id='red'"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("DELETE FROM chat_threads WHERE id='red'"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(query, q, "red").Scan(&id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("deleted thread returned FTS hit")
	}
	if err = db.QueryRow(query, q, "blue").Scan(&id); err != nil || id != "b" {
		t.Fatal("unrelated thread changed")
	}
	var generation string
	if err = db.QueryRow("SELECT value FROM fts_metadata WHERE key='tori_message_fts_generation'").Scan(&generation); err != nil || generation != OrdinaryReviewGeneration {
		t.Fatal("fixture promoted marker")
	}
}

func TestOrdinaryLeaseRefusesRootReplacementBeforeAnyCreate(t *testing.T) {
	for _, at := range []string{"before-review-root-open", "before-exclusive-create"} {
		t.Run(at, func(t *testing.T) {
			p := newOrdinaryRoot(t)
			l := reviewLease(t, p)
			moved := p + "-held"
			swapped := false
			r := initializeOrdinaryReview(context.Background(), l, func(stage string) error {
				if stage != at {
					return nil
				}
				if err := os.Rename(p, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(p, 0700); err != nil {
					t.Fatal(err)
				}
				swapped = true
				return nil
			})
			if !swapped {
				t.Fatal("synthetic adversarial seam not reached")
			}
			if r.CandidateInitialized || r.Committed || r.ReadyForApp {
				t.Fatalf("replacement accepted %+v", r)
			}
			for _, root := range []string{p, moved} {
				entries, err := os.ReadDir(root)
				if err != nil || len(entries) != 0 {
					t.Fatalf("exclusive create changed a root after replacement: %s entries=%d err=%v", root, len(entries), err)
				}
			}
		})
	}
}
