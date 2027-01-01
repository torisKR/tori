// Package cloudsync keeps the inherited routes unavailable in independent
// Tori. Never inspect a legacy home, configuration, cloud folder or settings DB.
package cloudsync

import (
	"database/sql"
	"net/http"

	"github.com/yetone/alma/server-go/internal/httpx"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/router"
)

// Group is the route group's kill-switch name.
const Group = "cloud-sync"

// Register reserves the existing API routes without using the former DB
// callback or accepting request data. Generic source-preview refusal remains
// an earlier policy gate; direct dispatch is independently unavailable.
func Register(r *router.Registry, _ func() *sql.DB) {
	r.Handle(http.MethodGet, "/api/cloud-sync/state", Group, false, unavailable)
	r.Handle(http.MethodPost, "/api/cloud-sync/enable", Group, false, unavailable)
	r.Handle(http.MethodPost, "/api/cloud-sync/disable", Group, false, unavailable)
	r.Handle(http.MethodPost, "/api/cloud-sync/push-snapshot", Group, false, unavailable)
}

func unavailable(w http.ResponseWriter, r *http.Request, _ []byte, _ bool) error {
	o := jsonx.NewObject()
	o.Set("error", "Cloud sync is unavailable in this independent Tori build.")
	o.Set("code", "cloud_sync_unavailable")
	httpx.JSON(w, r, http.StatusServiceUnavailable, o)
	return nil
}
