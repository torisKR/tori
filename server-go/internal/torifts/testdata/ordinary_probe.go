// Standalone synthetic bootstrap proof. Never a production launcher.
package main

import (
	"context"
	"encoding/json"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"github.com/yetone/alma/server-go/internal/torifts"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func run() error {
	temp, err := os.MkdirTemp("", "tori-bootstrap-fixture-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp) // exclusively owned synthetic temporary fixture only
	root := filepath.Join(temp, "Tori")
	if err = os.Mkdir(root, 0700); err != nil {
		return err
	}
	ctx := context.Background()
	lease, err := torifts.AcquireFreshOrdinaryReviewLease(ctx, torifts.Evidence{Root: root, RootValidated: true, FreshCreationAuthorized: true})
	if err != nil {
		return err
	}
	defer lease.Close()
	result := torifts.InitializeFreshOrdinaryReview(ctx, lease)
	if !result.CandidateInitialized || !result.Committed || result.ReadyForApp {
		return torifts.ErrFreshOrdinaryLeaseUnavailable
	}
	p := filepath.ToSlash(filepath.Join(root, torifts.DBFile))
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&immutable=1"}
	db, err := ncdriver.Open(u.String(), fts5.Register)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var version string
	if err = db.QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
		return err
	}
	rows, err := db.Query("SELECT type,name,tbl_name,COALESCE(sql,'') FROM sqlite_schema ORDER BY type,name")
	if err != nil {
		return err
	}
	var catalog [][4]string
	for rows.Next() {
		var v [4]string
		if err = rows.Scan(&v[0], &v[1], &v[2], &v[3]); err != nil {
			rows.Close()
			return err
		}
		catalog = append(catalog, v)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"sqlite_version": version, "catalog": catalog, "statements": torifts.FreshOrdinaryReviewStatements(), "result": result})
}
func main() {
	if err := run(); err != nil {
		panic(err)
	}
}
