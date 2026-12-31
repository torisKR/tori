package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/yetone/alma/desktop-native/internal/api"
)

type trayPollRoundTrip func(*http.Request) (*http.Response, error)

func (f trayPollRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func trayPollResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func trayPollClient(f trayPollRoundTrip) *api.Client {
	cl := api.NewClient("http://127.0.0.1:1")
	cl.HTTP.Transport = f
	return cl
}

func TestMenusRecorderPollHidden(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	var calls int
	a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/api/activity-recorder/status" {
			return trayPollResponse(200, `{"running":false}`), nil
		}
		return trayPollResponse(503, `{"error":"not initialized"}`), nil
	})
	for range 6 {
		a.menusPollRecorder()
	}
	if calls != 0 {
		t.Fatalf("hidden tray: got %d HTTP requests in six ticks; want zero", calls)
	}
}

func TestMenusRecorderPollVisible(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	a.menus.sys.tray = new(mygo.Tray)
	var paths []string
	a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.Method+" "+r.URL.RequestURI())
		if r.URL.Path == "/api/activity-recorder/status" {
			return trayPollResponse(200, `{"running":true}`), nil
		}
		return trayPollResponse(200, "available"), nil
	})
	for range 6 {
		a.menusPollRecorder()
	}
	if len(paths) != 12 {
		t.Fatalf("visible tray: got %d HTTP requests; want 12", len(paths))
	}
	for i := 0; i < len(paths); i += 2 {
		if paths[i] != "GET /api/activity-recorder/status" || paths[i+1] != "GET /api/activity-recorder/digest?lookbackMin=5&maxAnalyzed=1" {
			t.Fatalf("tick %d: unexpected requests %v", i/2, paths[i:i+2])
		}
	}
	if !a.menus.sys.recOn || !a.menus.sys.recStore {
		t.Fatal("visible tray did not receive running/store status")
	}
}

func TestMenusRecorderPollDropsRetiredSnapshots(t *testing.T) {
	for _, kind := range []string{"hidden", "recreated", "client changed", "app canceled"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &App{ctx: ctx}
			var mu sync.Mutex
			a.post = func(f func()) { mu.Lock(); defer mu.Unlock(); f() }
			a.menus.sys.tray = new(mygo.Tray)
			started := make(chan struct{})
			release := make(chan struct{})
			old := trayPollClient(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/api/activity-recorder/status" {
					close(started)
					<-release
					return trayPollResponse(200, `{"running":true}`), nil
				}
				return trayPollResponse(200, "old store"), nil
			})
			a.client = old
			done := make(chan struct{})
			go func() { a.menusPollRecorder(); close(done) }()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("poll never started")
			}
			a.post(func() {
				switch kind {
				case "hidden":
					a.menus.sys.tray = nil
				case "recreated":
					a.menus.sys.tray = new(mygo.Tray)
				case "client changed":
					a.client = api.NewClient("http://127.0.0.1:2")
				case "app canceled":
					cancel()
				}
			})
			close(release)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("poll did not finish")
			}
			if a.menus.sys.recOn || a.menus.sys.recStore {
				t.Fatalf("retired %s snapshot changed current status", kind)
			}
		})
	}
}

func TestMenusRecorderPollSameScopeNoOverlap(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	var mu sync.Mutex
	a.post = func(f func()) { mu.Lock(); defer mu.Unlock(); f() }
	a.menus.sys.tray = new(mygo.Tray)
	started, release := make(chan struct{}), make(chan struct{})
	var statusCalls atomic.Int32
	var digestCalls atomic.Int32
	a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/activity-recorder/status":
			if statusCalls.Add(1) == 1 {
				close(started)
				<-release
			}
			return trayPollResponse(200, `{"running":true}`), nil
		default:
			digestCalls.Add(1)
			return trayPollResponse(200, "store"), nil
		}
	})
	done := make(chan struct{})
	go func() { a.menusPollRecorder(); close(done) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first request not started")
	}
	a.menusPollRecorder()
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("poll did not finish")
	}
	if statusCalls.Load() != 1 || digestCalls.Load() != 1 {
		t.Fatalf("overlap: status %d, digest %d; want one round only", statusCalls.Load(), digestCalls.Load())
	}
}

func TestMenusRecorderOldMenuCannotInvertOrCrossClient(t *testing.T) {
	for _, kind := range []string{"state changed", "client changed", "tray recreated"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &App{ctx: ctx}
			var mu sync.Mutex
			a.post = func(f func()) { mu.Lock(); defer mu.Unlock(); f() }
			a.menus.sys.tray = new(mygo.Tray)
			posts := make(chan string, 2)
			var running atomic.Bool
			running.Store(true)
			transport := func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					posts <- r.URL.String()
					return trayPollResponse(200, "{}"), nil
				}
				if r.URL.Path == "/api/activity-recorder/status" {
					if running.Load() {
						return trayPollResponse(200, `{"running":true}`), nil
					}
					return trayPollResponse(200, `{"running":false}`), nil
				}
				return trayPollResponse(200, "available"), nil
			}
			a.client = trayPollClient(transport)
			a.menusPollRecorder()
			old := a.menusTrayItems("recorder", "Stop recording")[3].Submenu[0]
			a.post(func() {
				switch kind {
				case "client changed":
					a.client = trayPollClient(transport)
				case "tray recreated":
					a.menus.sys.tray = new(mygo.Tray)
				}
			})
			if kind == "state changed" {
				running.Store(false)
			}
			a.menusPollRecorder()
			old.Click(old, nil)
			select {
			case post := <-posts:
				t.Fatalf("old Stop recording menu issued %s after %s", post, kind)
			case <-time.After(100 * time.Millisecond):
			}
		})
	}
}

func TestMenusRecorderMalformedStatusCannotEnableStart(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"server error", 503, "{}"},
		{"missing running", 200, "{}"},
		{"null document", 200, "null"},
		{"null running", 200, `{"running":null}`},
		{"wrong type", 200, `{"running":"false"}`},
		{"empty body", 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &App{ctx: ctx}
			a.menus.sys.tray = new(mygo.Tray)
			a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/api/activity-recorder/status" {
					return trayPollResponse(tc.code, tc.body), nil
				}
				return trayPollResponse(200, "available"), nil
			})
			a.menusPollRecorder()
			item := a.menusTrayItems("recorder", "Start recording")[3].Submenu[0]
			if !item.Disabled || item.Label == "Start recording" {
				t.Fatal("unknown recorder state displayed or enabled Start recording")
			}
		})
	}
}

func TestMenusRecorderPollRetireCancelsInFlight(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	var mu sync.Mutex
	a.post = func(f func()) { mu.Lock(); defer mu.Unlock(); f() }
	a.menus.sys.tray = new(mygo.Tray)
	started := make(chan struct{})
	var digests atomic.Int32
	a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/activity-recorder/status" {
			close(started)
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		digests.Add(1)
		return trayPollResponse(200, "available"), nil
	})
	done := make(chan struct{})
	go func() { a.menusPollRecorder(); close(done) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request never started")
	}
	a.post(func() {
		a.menusRecorderRetire()
		a.menus.sys.tray = nil
	})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("retired tray did not cancel the active request")
	}
	if digests.Load() != 0 {
		t.Fatal("retired tray still requested the digest")
	}
}

func TestMenusRecorderExplicitStartOnceAndRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	var mu sync.Mutex
	refreshed := make(chan struct{})
	a.post = func(f func()) {
		mu.Lock()
		defer mu.Unlock()
		f()
		if a.menus.sys.recKnown && a.menus.sys.recOn && a.menus.sys.recAction == nil {
			select {
			case <-refreshed:
			default:
				close(refreshed)
			}
		}
	}
	a.menus.sys.tray = new(mygo.Tray)
	started, release := make(chan struct{}), make(chan struct{})
	var posts, statuses atomic.Int32
	postedPath := make(chan string, 2)
	var running atomic.Bool
	a.client = trayPollClient(func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/activity-recorder/start", "POST /api/activity-recorder/stop":
			postedPath <- r.URL.Path
			if posts.Add(1) == 1 {
				close(started)
				<-release
				running.Store(true)
			}
			return trayPollResponse(200, "{}"), nil
		case "GET /api/activity-recorder/status":
			statuses.Add(1)
			if running.Load() {
				return trayPollResponse(200, `{"running":true}`), nil
			}
			return trayPollResponse(200, `{"running":false}`), nil
		default:
			return trayPollResponse(200, "available"), nil
		}
	})
	a.menusPollRecorder()
	item := a.menusTrayItems("recorder", "Start recording")[3].Submenu[0]
	if item.Disabled {
		t.Fatal("confirmed stopped recorder cannot be started")
	}
	item.Click(item, nil)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("valid Start did not issue POST")
	}
	item.Click(item, nil)
	// A normal tick during the action must not race an outdated status
	// into the menu or create a second request.
	a.menusPollRecorder()
	close(release)
	select {
	case <-refreshed:
	case <-time.After(time.Second):
		t.Fatal("completed Start did not refresh recorder state")
	}
	if posts.Load() != 1 || statuses.Load() != 2 {
		t.Fatalf("got %d action POSTs and %d status reads; want 1 and 2", posts.Load(), statuses.Load())
	}
	if got := <-postedPath; got != "/api/activity-recorder/start" {
		t.Fatalf("wrong explicit action: %s", got)
	}
}

func TestMenusRecorderOldDigestMenuNeverQueriesReplacement(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx}
	var mu sync.Mutex
	a.post = func(f func()) { mu.Lock(); defer mu.Unlock(); f() }
	a.menus.sys.tray = new(mygo.Tray)
	requests := make(chan string, 2)
	transport := func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/activity-recorder/status" {
			return trayPollResponse(200, `{"running":false}`), nil
		}
		if r.URL.Query().Get("lookbackMin") == "60" {
			requests <- r.URL.String()
		}
		return trayPollResponse(200, "available"), nil
	}
	a.client = trayPollClient(transport)
	a.menusPollRecorder()
	old := a.menusTrayItems("recorder", "Start recording")[3].Submenu[1]
	if old.Disabled {
		t.Fatal("available digest disabled")
	}
	a.post(func() { a.client = trayPollClient(transport) })
	a.menusPollRecorder()
	old.Click(old, nil)
	select {
	case u := <-requests:
		t.Fatalf("old digest menu fetched %s", u)
	case <-time.After(100 * time.Millisecond):
	}
}
