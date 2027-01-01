//go:build contract

package contract

import "testing"

// route: GET /api/themes
func TestCtThemesCatalog(t *testing.T) {
	c := newClient(t)
	b := c.get("/api/themes").Want(200).Obj()
	assertShape(t, "themes", b, obj{"themes": arr{obj{"id": "string", "name": "string", "type": "string"}}})
	themes := b["themes"].([]any)
	// The bundled base46 catalog: four original Tori themes, two of them light.
	if len(themes) != 4 {
		t.Fatalf("got %d themes, want the four original Tori themes", len(themes))
	}
	seen := map[string]map[string]any{}
	light := 0
	for _, x := range themes {
		m := x.(map[string]any)
		if m["type"] != "dark" && m["type"] != "light" {
			t.Fatalf("theme type %v", m)
		}
		if m["type"] == "light" {
			light++
		}
		if seen[str(m["id"])] != nil {
			t.Fatalf("duplicate theme id %v", m["id"])
		}
		seen[str(m["id"])] = m
	}
	if light != 2 {
		t.Fatalf("got %d light themes, want 2", light)
	}
	for id, typ := range map[string]string{"tori-harbor": "dark", "tori-orbit": "dark", "tori-daybreak": "light", "tori-glacier": "light"} {
		assertShape(t, id, seen[id], obj{"id": id, "name": id, "type": typ})
	}
	// Custom themes are not part of the catalog.
	th := ctCreateCustomTheme(t, c, ctCustomThemeBody(uniq("ct-catalog")))
	for _, x := range c.get("/api/themes").Want(200).Obj()["themes"].([]any) {
		if m := x.(map[string]any); m["id"] == th["id"] || m["id"] == th["name"] {
			t.Fatalf("custom theme listed in the catalog: %v", m)
		}
	}
}
