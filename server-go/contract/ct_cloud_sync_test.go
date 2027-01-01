//go:build contract

package contract

import "testing"

// Independent Tori does not import, modify or synchronize the inherited cloud
// configuration or settings. Preview requests can be refused earlier.
func TestCtCloudSync(t *testing.T) {
	c := newClient(t)
	want := obj{"error": "Cloud sync is unavailable in this independent Tori build.", "code": "cloud_sync_unavailable"}
	assertShape(t, "state", c.get("/api/cloud-sync/state").Want(503).Obj(), want)
	assertShape(t, "enable", c.post("/api/cloud-sync/enable", map[string]any{"syncDir": "synthetic"}).Want(503).Obj(), want)
	assertShape(t, "disable", c.post("/api/cloud-sync/disable", nil).Want(503).Obj(), want)
	assertShape(t, "push", c.post("/api/cloud-sync/push-snapshot", nil).Want(503).Obj(), want)
}
