package torichildlaunch

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStrictMissingRoleListSeparatorAmbiguity(t *testing.T) {
	root, e, m := makeStage(t)
	p := filepath.Join(root, "backend-manifest.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var b map[string]any
	if err = json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	b["missing"] = []string{"node-runtime|node-server|node-workers|native-dependencies"}
	raw, err = json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, p, raw, 0600)
	e.BackendManifestSHA256 = hexSHA(raw)
	m["backend_manifest_sha256"] = e.BackendManifestSHA256
	saveContract(t, root, &e, m)
	v, err := Validate(root, e)
	if err == nil {
		t.Errorf("ambiguous missing role array accepted, review target %+v", v)
	}
	if v.LaunchAuthorized {
		t.Fatal("launch authorized")
	}
}
func TestStrictMalformedHealthEncoding(t *testing.T) {
	c, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ name, contentType, body string }{
		{"invalid-utf8", "application/json; charset=utf-8", "{\"status\":\"ok\",\"name\":\"\xff\"}"},
		{"wrong-charset", "application/json; charset=utf-16", `{"status":"ok"}`},
		{"duplicate-charset", "application/json; charset=utf-8; charset=utf-8", `{"status":"ok"}`},
		{"surplus-param", "application/json; charset=utf-8; profile=other", `{"status":"ok"}`},
		{"extended-charset", "application/json; charset*=UTF-8''utf-8", `{"status":"ok"}`},
	} {
		t.Run(x.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Tori-Source-Preview", "1")
				w.Header().Set("X-Tori-Instance", c.Marker())
				w.Header().Set("Content-Type", x.contentType)
				_, _ = w.Write([]byte(x.body))
			}))
			defer s.Close()
			if err := ProbeHealth(context.Background(), portOf(t, s), c); err == nil {
				t.Errorf("malformed health encoding accepted: %s", x.name)
			}
		})
	}
}
func TestStrictConflictingInstanceTrailer(t *testing.T) {
	for _, x := range []struct{ name, declaration, field string }{
		{"declared marker", "Trailer: X-Tori-Instance\r\n", "X-Tori-Instance: conflicting-stale-marker"},
		{"undeclared marker", "", "X-Tori-Instance: conflicting-stale-marker"},
		{"declared unrelated", "Trailer: X-Other\r\n", "X-Other: unexpected-trailer"},
	} {
		t.Run(x.name, func(t *testing.T) { testRejectedTrailer(t, x.declaration, x.field) })
	}
}
func testRejectedTrailer(t *testing.T, declaration, field string) {
	t.Helper()
	c, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan error, 1)
	go func() {
		con, err := l.Accept()
		if err != nil {
			done <- err
			return
		}
		defer con.Close()
		_ = con.SetDeadline(time.Now().Add(time.Second))
		r, err := http.ReadRequest(bufio.NewReader(con))
		if err != nil {
			done <- err
			return
		}
		if r.Header.Get("X-Tori-Instance") != "" {
			done <- fmt.Errorf("probe leaked marker")
			return
		}
		_ = r.Body.Close()
		b := `{"status":"ok"}`
		_, err = fmt.Fprintf(con, "HTTP/1.1 200 OK\r\nX-Tori-Source-Preview: 1\r\nX-Tori-Instance: %s\r\nContent-Type: application/json\r\nTransfer-Encoding: chunked\r\n%sConnection: close\r\n\r\n%x\r\n%s\r\n0\r\n%s\r\n\r\n", c.Marker(), declaration, len(b), b, field)
		done <- err
	}()
	port := l.Addr().(*net.TCPAddr).Port
	if err := ProbeHealth(context.Background(), port, c); err == nil {
		t.Error("conflicting instance trailer accepted")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStrictValidJSONContentTypeAndUnicode(t *testing.T) {
	c, err := NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	for _, media := range []string{"application/json", "application/json; charset=utf-8", "application/json; charset=\"UTF-8\""} {
		t.Run(media, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Tori-Instance") != "" {
					t.Error("probe leaked marker")
				}
				w.Header().Set("X-Tori-Source-Preview", "1")
				w.Header().Set("X-Tori-Instance", c.Marker())
				w.Header().Set("Content-Type", media)
				_, _ = w.Write([]byte(`{"status":"ok","name":"Synthetic 가나다"}`))
			}))
			defer s.Close()
			if err := ProbeHealth(context.Background(), portOf(t, s), c); err != nil {
				t.Fatalf("valid health refused: %v", err)
			}
		})
	}
}
