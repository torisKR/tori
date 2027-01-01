package torifts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixtureProfile = "tori-cjk-scalar-grams-v1:2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc"
const fixtureIdentity = "CREATE TABLE tori_database_identity (key TEXT PRIMARY KEY, value TEXT NOT NULL)"
const fixtureMetadata = "CREATE TABLE fts_metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL)"
const fixtureFTS = "CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)"

func canonicalTemp(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func root(t *testing.T) string {
	t.Helper()
	p := filepath.Join(canonicalTemp(t), "Tori")
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	return p
}
func verified(root string) Evidence {
	return Evidence{Root: root, RootValidated: true, ExclusiveAccess: true, CrossLanguageGatesVerified: true, FreshCreationAuthorized: true}
}
func fixture(t *testing.T, root, version, profile, generation string, owner, messages, wal bool, extra ...string) string {
	t.Helper()
	p := filepath.Join(root, "chat_threads.db")
	uriPath := filepath.ToSlash(p)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	db, err := ncdriver.Open(u.String(), fts5.Register)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatalf("fixture SQL: %v", e)
		}
	}
	if wal {
		exec("PRAGMA journal_mode=WAL")
	}
	exec("CREATE TABLE chat_messages (id TEXT PRIMARY KEY, message TEXT NOT NULL)")
	if messages {
		exec("INSERT INTO chat_messages VALUES (?,?)", "synthetic-id", "synthetic original chat; never query this value")
	}
	if owner {
		exec(fixtureIdentity)
		exec("INSERT INTO tori_database_identity VALUES (?,?)", "product", "Tori")
	}
	exec(fixtureMetadata)
	for key, value := range map[string]string{"version": version, "tori_message_tokenizer_profile": profile, "tori_message_fts_generation": generation} {
		if value != "" {
			exec("INSERT INTO fts_metadata VALUES (?,?)", key, value)
		}
	}
	exec(fixtureFTS)
	if messages {
		exec("INSERT INTO messages_fts VALUES (?,?,?)", "synthetic-id", "synthetic-thread", "synthetic cached terms")
	}
	for _, q := range extra {
		exec(q)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}
func fingerprints(t *testing.T, dir string) map[string]string {
	t.Helper()
	r := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if d.Type()&os.ModeSymlink != 0 {
			target, e := os.Readlink(p)
			if e != nil {
				return e
			}
			r[rel] = "symlink:" + target
			return nil
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		h := sha256.Sum256(b)
		r[rel] = hex.EncodeToString(h[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func checked(t *testing.T, e Evidence, want Action, wantReason string) Result {
	t.Helper()
	before := fingerprints(t, e.Root)
	r := Inspect(context.Background(), e)
	after := fingerprints(t, e.Root)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("preflight changed files: %v -> %v", before, after)
	}
	if r.Action != want || r.Reason != wantReason {
		t.Fatalf("got %+v, want %v/%s", r, want, wantReason)
	}
	return r
}
func TestFreshRequiresExclusiveVerifiedEmptyRoot(t *testing.T) {
	p := root(t)
	e := verified(p)
	checked(t, e, InitializeEmpty, "fresh-owned-empty")
	if _, err := os.Lstat(filepath.Join(p, "chat_threads.db")); !os.IsNotExist(err) {
		t.Fatal("missing database created")
	}
	e.FreshCreationAuthorized = false
	checked(t, e, Unavailable, "fresh-creation-unverified")
	e = verified(p)
	e.RootValidated = false
	checked(t, e, Unavailable, "ownership-unverified")
	e = verified(p)
	e.ExclusiveAccess = false
	checked(t, e, Unavailable, "exclusive-access-unverified")
	e = verified(p)
	e.CrossLanguageGatesVerified = false
	checked(t, e, Unavailable, "cross-language-gate-unverified")
	if err := os.WriteFile(filepath.Join(p, "legacy-config.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	checked(t, verified(p), Unavailable, "root-not-fresh")
}
func TestLegacyAndPartialDatabasesAreNeverMutated(t *testing.T) {
	cases := []struct {
		name, version, profile, generation string
		owner, messages                    bool
		extra                              []string
	}{{"v6 populated", "6", "", "", true, true, nil}, {"v6 empty", "6", "", "", true, false, nil}, {"unowned", "7", fixtureProfile, "complete", false, true, nil}, {"no profile", "7", "", "complete", true, true, nil}, {"wrong profile", "7", "other", "complete", true, true, nil}, {"partial generation", "7", fixtureProfile, "incomplete", true, true, nil}, {"unrecognized version", "8", fixtureProfile, "complete", true, true, nil}, {"orphan map", "7", fixtureProfile, "complete", true, true, []string{"CREATE TABLE messages_fts_map(message_id TEXT PRIMARY KEY,thread_id TEXT,fts_rowid INTEGER)"}}, {"pending rebuild", "7", fixtureProfile, "complete", true, true, []string{"CREATE TABLE messages_fts_new(x TEXT)"}}, {"legacy map flag", "7", fixtureProfile, "complete", true, true, []string{"INSERT INTO fts_metadata VALUES ('fts_map_v1','1')"}}, {"metadata view", "7", fixtureProfile, "complete", true, true, []string{"DROP TABLE fts_metadata", "CREATE VIEW fts_metadata AS SELECT 'version' AS key,'7' AS value"}}, {"metadata trigger", "7", fixtureProfile, "complete", true, true, []string{"CREATE TRIGGER forbidden AFTER UPDATE ON fts_metadata BEGIN SELECT 1; END"}}, {"wrong virtual tokenizer", "7", fixtureProfile, "complete", true, true, []string{"DROP TABLE messages_fts", "CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED,thread_id UNINDEXED,content,tokenize='porter')"}}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := root(t)
			fixture(t, p, c.version, c.profile, c.generation, c.owner, c.messages, false, c.extra...)
			checked(t, verified(p), Unavailable, "reindex-required")
		})
	}
}
func TestReadyExistingExactProfileAndNoFileChanges(t *testing.T) {
	for _, wal := range []bool{false, true} {
		t.Run(fmt.Sprintf("wal-mode-%v", wal), func(t *testing.T) {
			p := root(t)
			fixture(t, p, "7", fixtureProfile, "complete", true, true, wal)
			checked(t, verified(p), Ready, "verified-current-generation")
		})
	}
}
func TestRejectZeroByteSidecarsAndSymlinks(t *testing.T) {
	t.Run("zero byte", func(t *testing.T) {
		p := root(t)
		if e := os.WriteFile(filepath.Join(p, "chat_threads.db"), nil, 0600); e != nil {
			t.Fatal(e)
		}
		checked(t, verified(p), Unavailable, "reindex-required")
	})
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		t.Run("orphan "+suffix, func(t *testing.T) {
			p := root(t)
			if e := os.WriteFile(filepath.Join(p, "chat_threads.db"+suffix), []byte("synthetic orphan"), 0600); e != nil {
				t.Fatal(e)
			}
			checked(t, verified(p), Unavailable, "sidecars-present")
		})
	}
	t.Run("existing regular sidecar", func(t *testing.T) {
		p := root(t)
		fixture(t, p, "7", fixtureProfile, "complete", true, false, false)
		if e := os.WriteFile(filepath.Join(p, "chat_threads.db-wal"), []byte("synthetic orphan"), 0600); e != nil {
			t.Fatal(e)
		}
		checked(t, verified(p), Unavailable, "sidecars-present")
	})
	t.Run("symlink DB", func(t *testing.T) {
		p := root(t)
		other := root(t)
		target := fixture(t, other, "6", "", "", true, true, false)
		before := fingerprints(t, other)
		if err := os.Symlink(target, filepath.Join(p, "chat_threads.db")); err != nil {
			t.Skip(err)
		}
		checked(t, verified(p), Unavailable, "unsafe-path")
		if !reflect.DeepEqual(before, fingerprints(t, other)) {
			t.Fatal("symlink target changed")
		}
	})
	t.Run("symlink sidecar", func(t *testing.T) {
		p := root(t)
		other := root(t)
		target := filepath.Join(other, "sidecar")
		if err := os.WriteFile(target, []byte("synthetic target"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(p, "chat_threads.db-wal")); err != nil {
			t.Skip(err)
		}
		checked(t, verified(p), Unavailable, "sidecars-present")
	})
	t.Run("symlink ancestor root", func(t *testing.T) {
		p := root(t)
		tmp := t.TempDir()
		link := filepath.Join(tmp, "alias")
		if err := os.Symlink(filepath.Dir(p), link); err != nil {
			t.Skip(err)
		}
		real := fingerprints(t, p)
		r := Inspect(context.Background(), verified(filepath.Join(link, "Tori")))
		if r.Action != Unavailable || r.Reason != "unsafe-path" {
			t.Fatalf("got %+v", r)
		}
		if !reflect.DeepEqual(real, fingerprints(t, p)) {
			t.Fatal("ancestor target changed")
		}
	})
}
func TestContextAndMalformedReadAreSafe(t *testing.T) {
	p := root(t)
	if err := os.WriteFile(filepath.Join(p, "chat_threads.db"), []byte("not sqlite"), 0600); err != nil {
		t.Fatal(err)
	}
	r := checked(t, verified(p), Unavailable, "inspection-failed")
	if r.Message() == "" || strings.Contains(r.Message(), p) || strings.Contains(r.Message(), "not sqlite") {
		t.Fatal("unsafe diagnostic")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = Inspect(ctx, verified(p))
	if r.Action != Unavailable || r.Reason != "inspection-failed" {
		t.Fatalf("cancel: %+v", r)
	}
}

func TestMarkerTypeAndURIEncoding(t *testing.T) {
	t.Run("blob profile is not a text marker", func(t *testing.T) {
		p := root(t)
		fixture(t, p, "7", fixtureProfile, "complete", true, true, false, "UPDATE fts_metadata SET value=CAST(value AS BLOB) WHERE key='tori_message_tokenizer_profile'")
		checked(t, verified(p), Unavailable, "reindex-required")
	})
	t.Run("reserved URI path characters", func(t *testing.T) {
		base := filepath.Join(canonicalTemp(t), "space # question ?")
		if err := os.Mkdir(base, 0700); err != nil {
			t.Skip(err)
		}
		p := filepath.Join(base, "Tori")
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
		fixture(t, p, "7", fixtureProfile, "complete", true, true, false)
		checked(t, verified(p), Ready, "verified-current-generation")
	})
}
