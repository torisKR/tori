package torifts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

func TestFreshCoreCandidateAtomicMarkersAndNoAppReadiness(t *testing.T) {
	p := root(t)
	e := verified(p)
	r := InitializeFreshCoreCandidate(context.Background(), e)
	if r.Action != CoreCandidateInitialized || !r.Committed || r.ReadyForApp {
		t.Fatalf("unexpected initialization result %+v", r)
	}
	if sidecars(filepath.Join(p, DBFile)) {
		t.Fatal("unexpected sidecars")
	}
	file := filepath.Join(p, DBFile)
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() {
		t.Fatalf("candidate file not regular: %v", err)
	}
	db, err := ncdriver.Open(immutableURI(file), fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	var generation, profile, version, scope, product string
	for key, out := range map[string]*string{"version": &version, "tori_message_tokenizer_profile": &profile, "tori_message_fts_generation": &generation} {
		if err = db.QueryRow("SELECT value FROM fts_metadata WHERE key=?", key).Scan(out); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.QueryRow("SELECT value FROM tori_database_identity WHERE key='product'").Scan(&product); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT value FROM tori_database_identity WHERE key='bootstrap_scope'").Scan(&scope); err != nil {
		t.Fatal(err)
	}
	if version != Version || profile != Profile || generation != "core-candidate-complete" || scope != "fts-core-candidate-only" || product != "Tori" {
		t.Fatalf("bad candidate markers %q %q %q %q %q", version, profile, generation, scope, product)
	}
	for _, table := range []string{"chat_threads", "chat_messages", "messages_fts"} {
		var n int
		if err = db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("core table %s not empty: %d %v", table, n, err)
		}
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM pragma_foreign_key_list('chat_messages') WHERE \"table\"='chat_threads' AND \"from\"='thread_id' AND \"to\"='id' AND on_delete='CASCADE'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("core foreign key mismatch: %d %v", n, err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	before := fingerprints(t, p)
	// Core-only generation is deliberately NOT a profile that may start an app.
	checked(t, e, Unavailable, "reindex-required")
	again := InitializeFreshCoreCandidate(context.Background(), e)
	if again.Action != CoreInitializationUnavailable || again.Committed || again.ReadyForApp {
		t.Fatalf("second invocation modified state %+v", again)
	}
	if !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("second invocation mutated core candidate")
	}
}

func TestFreshCoreRefusesExistingAndUnverifiedWithoutMutation(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(*testing.T, string)
		modify  func(*Evidence)
	}{
		{"legacy v6", func(t *testing.T, p string) { fixture(t, p, "6", "", "", true, true, false) }, nil},
		{"existing zero", func(t *testing.T, p string) {
			if err := os.WriteFile(filepath.Join(p, DBFile), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"orphan sidecar", func(t *testing.T, p string) {
			if err := os.WriteFile(filepath.Join(p, DBFile+"-wal"), []byte("synthetic wal"), 0600); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"nonempty root", func(t *testing.T, p string) {
			if err := os.WriteFile(filepath.Join(p, "sentinel"), []byte("unchanged"), 0600); err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"unverified ownership", nil, func(e *Evidence) { e.RootValidated = false }},
		{"unverified exclusion", nil, func(e *Evidence) { e.ExclusiveAccess = false }},
		{"unknown cross-language gates", nil, func(e *Evidence) { e.CrossLanguageGatesVerified = false }},
		{"unauthorized fresh creation", nil, func(e *Evidence) { e.FreshCreationAuthorized = false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := root(t)
			if c.prepare != nil {
				c.prepare(t, p)
			}
			e := verified(p)
			if c.modify != nil {
				c.modify(&e)
			}
			before := fingerprints(t, p)
			r := InitializeFreshCoreCandidate(context.Background(), e)
			if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
				t.Fatalf("got %+v", r)
			}
			if !reflect.DeepEqual(before, fingerprints(t, p)) {
				t.Fatal("denied initialization changed files")
			}
		})
	}
}

func assertNoCommittedCore(t *testing.T, p string) {
	t.Helper()
	file := filepath.Join(p, DBFile)
	st, err := os.Lstat(file)
	if err != nil {
		t.Fatalf("fresh failure placeholder unavailable: %v", err)
	}
	if sidecars(file) {
		t.Fatal("rollback left unexpected sidecars")
	}
	if st.Size() > 0 {
		db, err := ncdriver.Open(immutableURI(file))
		if err != nil {
			t.Fatal(err)
		}
		var n int
		err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('chat_threads','chat_messages','messages_fts','fts_metadata','tori_database_identity')").Scan(&n)
		closeErr := db.Close()
		if err != nil || closeErr != nil || n != 0 {
			t.Fatalf("partial schema committed: count=%d query=%v close=%v", n, err, closeErr)
		}
	}
	before := fingerprints(t, p)
	checked(t, verified(p), Unavailable, "reindex-required")
	r := InitializeFreshCoreCandidate(context.Background(), verified(p))
	if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
		t.Fatalf("failure silently retried %+v", r)
	}
	if !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("failure retry mutated placeholder")
	}
}

func TestFreshCoreRollbackAtEveryStage(t *testing.T) {
	for _, step := range []string{"after-exclusive-create", "after-base-schema", "after-fts-schema", "after-profile-markers", "before-commit"} {
		t.Run(step, func(t *testing.T) {
			p := root(t)
			hit := false
			r := initializeFreshCoreCandidate(context.Background(), verified(p), func(at string) error {
				if at == step {
					hit = true
					return errors.New("synthetic private injected failure")
				}
				return nil
			})
			if !hit || r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
				t.Fatalf("step %s result %+v hit=%v", step, r, hit)
			}
			assertNoCommittedCore(t, p)
		})
	}
}

func TestFreshCoreExclusiveCreateRefusesRaceAndSymlink(t *testing.T) {
	t.Run("competitor file", func(t *testing.T) {
		p := root(t)
		file := filepath.Join(p, DBFile)
		r := initializeFreshCoreCandidate(context.Background(), verified(p), func(step string) error {
			if step == "before-exclusive-create" {
				return os.WriteFile(file, []byte("synthetic competitor file"), 0600)
			}
			return nil
		})
		if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
			t.Fatalf("race accepted %+v", r)
		}
		b, err := os.ReadFile(file)
		if err != nil || string(b) != "synthetic competitor file" {
			t.Fatalf("competitor overwritten: %q %v", b, err)
		}
	})
	t.Run("competitor symlink", func(t *testing.T) {
		p := root(t)
		other := root(t)
		target := filepath.Join(other, "sentinel")
		if err := os.WriteFile(target, []byte("synthetic protected target"), 0600); err != nil {
			t.Fatal(err)
		}
		before := fingerprints(t, other)
		if err := os.Symlink(target, filepath.Join(p, "permission-probe")); err != nil {
			t.Skip(err)
		}
		if err := os.Remove(filepath.Join(p, "permission-probe")); err != nil {
			t.Fatal(err)
		}
		r := initializeFreshCoreCandidate(context.Background(), verified(p), func(step string) error {
			if step == "before-exclusive-create" {
				return os.Symlink(target, filepath.Join(p, DBFile))
			}
			return nil
		})
		if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
			t.Fatalf("symlink race accepted %+v", r)
		}
		if !reflect.DeepEqual(before, fingerprints(t, other)) {
			t.Fatal("external target changed")
		}
		if st, err := os.Lstat(filepath.Join(p, DBFile)); err != nil || st.Mode()&os.ModeSymlink == 0 {
			t.Fatal("competitor symlink changed")
		}
	})
	t.Run("sidecar inserted after creation", func(t *testing.T) {
		p := root(t)
		side := filepath.Join(p, DBFile+"-wal")
		r := initializeFreshCoreCandidate(context.Background(), verified(p), func(step string) error {
			if step == "after-exclusive-create" {
				return os.WriteFile(side, []byte("synthetic new sidecar"), 0600)
			}
			return nil
		})
		if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
			t.Fatalf("sidecar race accepted %+v", r)
		}
		b, err := os.ReadFile(side)
		if err != nil || string(b) != "synthetic new sidecar" {
			t.Fatal("sidecar changed")
		}
		st, err := os.Stat(filepath.Join(p, DBFile))
		if err != nil || st.Size() != 0 {
			t.Fatalf("DB written despite sidecar: %v", err)
		}
	})
}

func TestFreshCoreCancellationLeavesNoCompleteMarker(t *testing.T) {
	p := root(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := initializeFreshCoreCandidate(ctx, verified(p), func(step string) error {
		if step == "after-fts-schema" {
			cancel()
		}
		return nil
	})
	if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
		t.Fatalf("cancelled result %+v", r)
	}
	assertNoCommittedCore(t, p)
}

func TestUnexpectedArtifactsBeforeCommitDenyWithoutCompleteMarker(t *testing.T) {
	for _, name := range []string{DBFile + "-wal", "synthetic-foreign-file"} {
		t.Run(name, func(t *testing.T) {
			p := root(t)
			foreign := filepath.Join(p, name)
			r := initializeFreshCoreCandidate(context.Background(), verified(p), func(step string) error {
				if step == "before-commit" {
					return os.WriteFile(foreign, []byte("synthetic foreign artifact"), 0600)
				}
				return nil
			})
			if r.Action != CoreInitializationUnavailable || r.Committed || r.ReadyForApp {
				t.Fatalf("unexpected artifact committed %+v", r)
			}
			b, err := os.ReadFile(foreign)
			if err != nil || string(b) != "synthetic foreign artifact" {
				t.Fatal("foreign artifact changed")
			}
			file := filepath.Join(p, DBFile)
			st, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if st.Size() != 0 {
				db, err := ncdriver.Open(immutableURI(file))
				if err != nil {
					t.Fatal(err)
				}
				var n int
				err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('fts_metadata','tori_database_identity','messages_fts')").Scan(&n)
				closeErr := db.Close()
				if err != nil || closeErr != nil || n != 0 {
					t.Fatalf("marker persisted: %d %v %v", n, err, closeErr)
				}
			}
		})
	}
}

func TestCommittedButUnverifiedCoreMustNotRetryOrBecomeAppReady(t *testing.T) {
	p := root(t)
	r := initializeFreshCoreCandidate(context.Background(), verified(p), func(step string) error {
		if step == "after-commit" {
			return errors.New("synthetic post-commit observation failure")
		}
		return nil
	})
	if r.Action != CoreInitializationUnavailable || !r.Committed || r.ReadyForApp {
		t.Fatalf("committed-but-unverified outcome %+v", r)
	}
	before := fingerprints(t, p)
	checked(t, verified(p), Unavailable, "reindex-required")
	again := InitializeFreshCoreCandidate(context.Background(), verified(p))
	if again.Action != CoreInitializationUnavailable || again.Committed || again.ReadyForApp || !reflect.DeepEqual(before, fingerprints(t, p)) {
		t.Fatal("committed-but-unverified core was retried/promoted")
	}
}
