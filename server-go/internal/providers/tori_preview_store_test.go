package providers

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestToriPreviewProviderReadDisabled(t *testing.T) {
	cols := make([]string, len(columns))
	for i, c := range columns {
		cols[i] = c.name
	}
	db := routetest.DB(t, `CREATE TABLE providers (`+strings.Join(cols, ",")+`); INSERT INTO providers (id,name,type,api_key,custom_headers,acp_env,acp_args,key_routes) VALUES ('p','display','custom','dummy-key','dummy-header','{"dummy":"env"}','["dummy-arg"]','[]');`)
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	row, err := ByID(context.Background(), db, "p")
	if err != nil || row == nil || row.Val("apiKey") != "dummy-key" {
		t.Fatal("nonpreview fixture")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	row, err = ByID(context.Background(), db, "p")
	if err != nil || row != nil {
		t.Error("preview read a provider row that might contain credentials in arbitrary fields")
	}
	if rows, err := allProviders(context.Background(), db); err != nil || len(rows) != 0 {
		t.Error("preview read provider list")
	}
	if val, err := ModelAPIKey("dummy-key", sql.NullString{}, "any"); val != "" || err == nil {
		t.Error("raw primary key returned")
	}
	if val := KeyRoutesOf(db, "p"); val.Valid {
		t.Error("read raw key route")
	}
	// A closed database proves neither helper asks it to execute a query.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if row, err := ByID(context.Background(), db, "p"); err != nil || row != nil {
		t.Error("preview tried to query closed DB")
	}
}

func TestToriPreviewProviderWrites(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	called := 0
	s := &Service{DB: func() *sql.DB { called++; return nil }}
	for _, c := range []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request, []byte, bool) error
	}{
		{"create", s.Create}, {"update", s.Update}, {"delete", s.Delete},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/providers", nil)
		if err := c.fn(w, r, []byte(`{"id":"p","name":"display","type":"custom","apiKey":"dummy-secret"}`), false); err != nil || w.Code != 403 {
			t.Errorf("%s did not deny explicitly", c.name)
		}
	}
	if called != 0 {
		t.Error("preview accessed provider database")
	}
}

func TestToriPreviewProviderKeyRoutesNoSeal(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	old := KeyRoutesKey
	defer func() { KeyRoutesKey = old }()
	KeyRoutesKey = func() string { t.Error("preview requested key"); return "" }
	posted, err := jsonx.Parse([]byte(`[{"id":"r","apiKey":"dummy","models":["x"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := sealedKeyRoutes(posted, nil); value != nil || ok {
		t.Error("preview accepted provider key-route storage")
	}
}

func TestToriPreviewProviderModelEndpoints(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	called := 0
	s := &Service{DB: func() *sql.DB { called++; return nil }}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/models", nil)
	if err := s.Models(w, r, nil, false); err != nil || w.Code != 200 || strings.TrimSpace(w.Body.String()) != "{\"data\":[]}" {
		t.Errorf("preview /api/models result was not the empty catalog: status=%d err=%v body=%q", w.Code, err, w.Body.String())
	}
	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/api/providers", nil)
	if err := s.List(w, r, nil, false); err != nil || w.Code != 403 {
		t.Error("preview direct provider list did not deny explicitly")
	}
	if called != 0 {
		t.Error("preview tried to access DB before disabled endpoint result")
	}
}
