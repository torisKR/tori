package secrets

import (
	"context"
	"testing"

	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestToriPreviewStoredCredentials(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	db, reg, drops := setupG332(t, g332Key)
	if _, err := db.Exec("UPDATE secrets SET encrypted_value='plain:YWJj' WHERE name='GH'"); err != nil {
		t.Fatal(err)
	}
	key := Key(g332Key)
	for _, k := range [][]byte{nil, key} {
		if v, err := sealValue(k, "dummy-new"); v != "" || err == nil {
			t.Error("preview sealed a credential")
		}
		for _, s := range []string{"plain:YWJj", g332Node, "dummy-raw"} {
			if v, _ := OpenKey(k, s); v != "" {
				t.Error("preview opened stored credential")
			}
		}
		if v := SealKey(k, "dummy-new"); v != "" {
			t.Error("preview produced key material")
		}
		if got, why := Values(db, k); len(got) != 0 || why != "" {
			t.Error("preview exposed stored values or requested fallback")
		}
		if n, err := SealPlain(context.Background(), db, k); n != 0 || err != nil {
			t.Error("preview attempted legacy migration")
		}
	}
	if rows, err := List(db); len(rows) != 0 || err != nil {
		t.Error("preview scanned secret metadata")
	}
	// Direct registered write routes, bypassing external transport, may not defer.
	routetest.Want(t, reg, "POST", "/api/secrets", `{"name":"NEW","value":"dummy-new"}`, 403)
	routetest.Want(t, reg, "POST", "/api/secrets", `{"name":"GH","env":true}`, 403)
	routetest.Want(t, reg, "DELETE", "/api/secrets/GH", "", 403)
	var enc string
	var env int
	if err := db.QueryRow("SELECT encrypted_value,env FROM secrets WHERE name='GH'").Scan(&enc, &env); err != nil || enc != "plain:YWJj" || env != 0 || *drops != 0 {
		t.Fatal("preview changed fixture")
	}
}

func TestToriPreviewDaemonKeyNoLookup(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	oldLookup, oldFallback := daemonKeyLookup, daemonKeyFallback
	defer func() { daemonKeyLookup, daemonKeyFallback = oldLookup, oldFallback }()
	calls := 0
	daemonKeyLookup = func(context.Context, string, string) (string, error) { calls++; return g332Key, nil }
	daemonKeyFallback = func(string) (string, error) { calls++; return g332Key, nil }
	if key, src, err := LoadDaemonKey(context.Background(), "dummy", t.TempDir()); key != "" || src != "" || err == nil || calls != 0 {
		t.Error("preview consulted credential store")
	}
}

func TestToriPreviewSecretsNonPreviewControl(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "yes")
	if v, e := sealValue(nil, "abc"); v != "plain:YWJj" || e != nil {
		t.Fatal("nonpreview behavior changed")
	}
	if v, e := OpenKey(nil, "plain:YWJj"); v != "abc" || e != nil {
		t.Fatal("nonpreview decode changed")
	}
}
