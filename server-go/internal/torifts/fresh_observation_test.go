package torifts

import (
	"context"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"path/filepath"
	"reflect"
	"testing"
)

// Simulated post-commit local corruption confined to the synthetic freshly-created
// candidate. The fault hook is package-private and is not a production attack path.
func TestIndependentPostCommitMissingFTSShadowRefused(t *testing.T) {
	p := root(t)
	r := initializeFreshCoreCandidate(context.Background(), verified(p), func(at string) error {
		if at != "after-commit" {
			return nil
		}
		db, err := ncdriver.Open(coreRWURI(filepath.Join(p, DBFile)), fts5.Register)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		_, err = db.Exec("DROP TABLE messages_fts_data")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if r.Action != CoreInitializationUnavailable || r.Reason != "committed-observation-unverified" || !r.Committed || r.ReadyForApp {
		t.Errorf("missing required FTS shadow not rejected: %+v", r)
	}
	assertCommittedObserverDenialPreserved(t, p)
}
func TestIndependentPostCommitUnexpectedFTSRowsRefused(t *testing.T) {
	p := root(t)
	r := initializeFreshCoreCandidate(context.Background(), verified(p), func(at string) error {
		if at != "after-commit" {
			return nil
		}
		db, err := ncdriver.Open(coreRWURI(filepath.Join(p, DBFile)), fts5.Register)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		_, err = db.Exec("INSERT INTO messages_fts VALUES (?,?,?)", "synthetic-id", "synthetic-thread", "synthetic unexpected terms")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if r.Action != CoreInitializationUnavailable || r.Reason != "committed-observation-unverified" || !r.Committed || r.ReadyForApp {
		t.Errorf("nonempty FTS not rejected: %+v", r)
	}
	assertCommittedObserverDenialPreserved(t, p)
}

func TestIndependentPostCommitShadowIntegrityAndRowids(t *testing.T) {
	for _, tc := range []struct{ name, query string }{
		{"unexpected-shadow-name", `CREATE TABLE messages_fts_unexpected (id INTEGER)`},
		{"changed-shadow-schema", `ALTER TABLE messages_fts_data ADD COLUMN unexpected TEXT`},
		{"orphan-docsize-rowid", `INSERT INTO messages_fts_docsize(id,sz) VALUES (42,x'01')`},
		{"orphan-index-key", `INSERT INTO messages_fts_idx(segid,term,pgno) VALUES (5,x'01',2)`},
		{"changed-internal-data", `UPDATE messages_fts_data SET block=x'01020304' WHERE id=1`},
		{"unexpected-internal-config", `INSERT INTO messages_fts_config(k,v) VALUES ('synthetic-unsupported',1)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := root(t)
			r := initializeFreshCoreCandidate(context.Background(), verified(p), func(at string) error {
				if at != "after-commit" {
					return nil
				}
				db, err := ncdriver.Open(coreRWURI(filepath.Join(p, DBFile)), fts5.Register)
				if err != nil {
					t.Fatal(err)
				}
				db.SetMaxOpenConns(1)
				if _, err = db.Exec(tc.query); err != nil {
					t.Fatal(err)
				}
				if err = db.Close(); err != nil {
					t.Fatal(err)
				}
				return nil
			})
			if r.Action != CoreInitializationUnavailable || r.Reason != "committed-observation-unverified" || !r.Committed || r.ReadyForApp {
				t.Errorf("invalid FTS state accepted: %+v", r)
			}
			assertCommittedObserverDenialPreserved(t, p)
		})
	}
}

func assertCommittedObserverDenialPreserved(t *testing.T, p string) {
	t.Helper()
	before := fingerprints(t, p)
	checked(t, verified(p), Unavailable, "reindex-required")
	again := InitializeFreshCoreCandidate(context.Background(), verified(p))
	if again.Action != CoreInitializationUnavailable || again.Committed || again.ReadyForApp {
		t.Errorf("invalid committed state retried: %+v", again)
	}
	if !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("denied read/retry modified committed candidate")
	}
}

func TestFreshObserverReferenceDoesNotChangeCandidate(t *testing.T) {
	p := root(t)
	result := InitializeFreshCoreCandidate(context.Background(), verified(p))
	if result.Action != CoreCandidateInitialized || !result.Committed || result.ReadyForApp {
		t.Fatalf("unexpected fresh core result %+v", result)
	}
	before := fingerprints(t, p)
	file := filepath.Join(p, DBFile)
	if !observeCoreCandidate(context.Background(), file) || sidecars(file) {
		t.Fatal("fresh reference comparison failed or produced a sidecar")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if observeCoreCandidate(ctx, file) {
		t.Fatal("canceled observation falsely succeeded")
	}
	if !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("observer mutated committed candidate")
	}
}
