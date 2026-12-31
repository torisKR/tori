package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// These tests use the actual native avatar request path (including
// ArtFetchBytes, HTTP context cancellation and UI completion), a loopback
// backend, and original synthetic square PNGs. They do not connect to
// any developer account, remote host, real picture, or model.
const toriPicQAWorkers = 4

type toriPicQAFixture struct {
	id, avatar string
	png        []byte
}

func toriPicQAFixtures(t *testing.T, n int) []toriPicQAFixture {
	t.Helper()
	out := make([]toriPicQAFixture, n)
	for i := range out {
		img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		for y := range 8 {
			for x := range 8 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(i + 1), uint8(x + y), 212, 255})
			}
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		s := sha256.Sum256(b.Bytes())
		id := hex.EncodeToString(s[:16])
		out[i] = toriPicQAFixture{id, "f:cloud:happy:" + id, b.Bytes()}
	}
	return out
}

func toriPicQARoster(fixtures []toriPicQAFixture) []api.BotProfile {
	out := make([]api.BotProfile, 0, len(fixtures)*2)
	for i, f := range fixtures {
		av := f.avatar
		out = append(out, api.BotProfile{ID: fmt.Sprintf("pic-%d", i), Avatar: &av, Enabled: true})
		// Include a duplicate avatar on a different bot, deliberately.
		if i%5 == 0 {
			out = append(out, api.BotProfile{ID: fmt.Sprintf("dup-%d", i), Avatar: &av, Enabled: true})
		}
	}
	return out
}

type toriPicQAGate struct {
	id      string
	release chan struct{}
}

type toriPicQAServer struct {
	client            *api.Client
	starts            chan toriPicQAGate
	canceled          chan string
	mu                sync.Mutex
	counts            map[string]int
	active, peak, all int
}

func toriPicQAServe(t *testing.T, fixtures []toriPicQAFixture, failedID string) *toriPicQAServer {
	t.Helper()
	images := make(map[string][]byte)
	for _, f := range fixtures {
		images[f.id] = f.png
	}
	b := &toriPicQAServer{starts: make(chan toriPicQAGate, 256), canceled: make(chan string, 256), counts: make(map[string]int)}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, "/api/bots/pictures/")
		raw, exists := images[id]
		if r.Method != http.MethodGet || !ok || !exists {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		b.mu.Lock()
		b.active++
		b.peak = max(b.peak, b.active)
		b.counts[id]++
		b.all++
		b.mu.Unlock()

		g := toriPicQAGate{id, make(chan struct{})}
		b.starts <- g
		select {
		case <-r.Context().Done():
			b.mu.Lock()
			b.active--
			b.mu.Unlock()
			b.canceled <- id
			return
		case <-g.release:
		}

		// Mark the server read complete before the response can reach the
		// client; otherwise scheduler order around net/http flush could add
		// a spurious peak after a truly completed response.
		b.mu.Lock()
		b.active--
		b.mu.Unlock()
		if id == failedID {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(raw)
	}))
	b.client = api.NewClient(s.URL)
	t.Cleanup(func() {
		s.CloseClientConnections()
		s.Close()
	})
	return b
}

func (b *toriPicQAServer) snapshot() (all, peak, active int, counts map[string]int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	counts = make(map[string]int, len(b.counts))
	for id, n := range b.counts {
		counts[id] = n
	}
	return b.all, b.peak, b.active, counts
}

func toriPicQAApp(t *testing.T, client *api.Client) (*App, chan func()) {
	t.Helper()
	// Keep compatibility with pre-existing botPicsForget without linking
	// the large settings harness needed by its own test file.
	reset := func() {
		botPics.Lock()
		defer botPics.Unlock()
		botPics.img, botPics.loading = nil, nil
	}
	reset()
	t.Cleanup(reset)
	a := New()
	post := make(chan func(), 256)
	a.post = func(f func()) { post <- f }
	a.client = client
	t.Cleanup(a.cancel)
	return a, post
}

func toriPicQAStart(t *testing.T, b *toriPicQAServer) toriPicQAGate {
	t.Helper()
	select {
	case g := <-b.starts:
		return g
	case <-time.After(5 * time.Second):
		t.Fatal("picture HTTP request did not start")
		return toriPicQAGate{}
	}
}

func toriPicQANoExtra(t *testing.T, b *toriPicQAServer) {
	t.Helper()
	select {
	case g := <-b.starts:
		t.Fatalf("unexpected extra HTTP request for %s (bound or dedup violated)", g.id)
	case <-time.After(100 * time.Millisecond):
	}
}

func toriPicQAUI(t *testing.T, post <-chan func()) {
	t.Helper()
	select {
	case f := <-post:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("no UI picture completion")
	}
}

func toriPicQADrive(t *testing.T, post <-chan func(), done func() bool) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(end) {
			t.Fatal("picture work did not settle")
		}
		select {
		case f := <-post:
			f()
		case <-time.After(time.Millisecond):
		}
	}
}

func TestToriBotPictureBoundedRosterAndFailureFallback(t *testing.T) {
	// More than the bounded direct-need FIFO: if eager roster work is
	// dropped at the FIFO cap, later pictures will never complete here.
	fixtures := toriPicQAFixtures(t, 41)
	fail := fixtures[4].id
	b := toriPicQAServe(t, fixtures, fail)
	a, post := toriPicQAApp(t, b.client)
	a.bots.bots = toriPicQARoster(fixtures)
	a.botPicNeedAll(a.bots.bots)

	// All four slots must fill with held GETs, but a fifth must not
	// start until a previous response and its UI callback complete.
	wave := make([]toriPicQAGate, 0, toriPicQAWorkers)
	for range toriPicQAWorkers {
		wave = append(wave, toriPicQAStart(t, b))
	}
	for _, g := range wave {
		if img, coming := botPicture(g.id); img != nil || !coming {
			t.Errorf("active picture must be visibly loading: %s", g.id)
		}
	}
	// Repeated full refresh and direct render requests for the same
	// picture must not create another HTTP request or queue member.
	a.botPicNeedAll(a.bots.bots)
	for _, f := range fixtures {
		av := f.avatar
		a.botPicNeed(&av)
	}
	toriPicQANoExtra(t, b)

	finished := 0
	for len(wave) > 0 {
		for _, g := range wave {
			close(g.release)
		}
		for range wave {
			toriPicQAUI(t, post)
			finished++
		}
		remaining := len(fixtures) - finished
		wave = wave[:0]
		for range min(toriPicQAWorkers, remaining) {
			wave = append(wave, toriPicQAStart(t, b))
		}
	}
	all, peak, active, counts := b.snapshot()
	if all != len(fixtures) || peak != toriPicQAWorkers || active != 0 {
		t.Fatalf("picture request all/peak/active=%d/%d/%d; want %d/%d/0", all, peak, active, len(fixtures), toriPicQAWorkers)
	}
	for _, f := range fixtures {
		img, coming := botPicture(f.id)
		if counts[f.id] != 1 || coming || (img == nil) != (f.id == fail) {
			t.Errorf("picture %s counts=%d loaded=%v coming=%v", f.id, counts[f.id], img != nil, coming)
		}
	}
	// A failed avatar must return the actual renderer's false branch
	// (the face stands in), not a permanent empty placeholder.
	checkPictureView := func(f toriPicQAFixture, want bool) {
		t.Helper()
		spec := resolveBotAvatar(&f.avatar, "pic")
		var used bool
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Size(100, 100).Children(func() {
				_, used = botPictureView(c.Key("avatar"), theme.Light(), spec, 32, botMoodIdle)
				if !used {
					botAvatarLive(c.Key("face"), theme.Light(), &f.avatar, "#ec4899", "pic", 32, botMoodIdle, "tori-pic-qa", false)
				}
			})
		}, 100, 100)
		tt.Frame()
		if used != want {
			t.Errorf("renderer used picture=%v for id %s, want %v", used, f.id, want)
		}
	}
	checkPictureView(fixtures[0], true)
	checkPictureView(fixtures[4], false)
	// The renderer may ask again immediately; a failure still observes
	// the existing minute retry cooldown. Cached successes need no GET.
	a.botPicNeedAll(a.bots.bots)
	a.botPicNeed(&fixtures[4].avatar)
	toriPicQANoExtra(t, b)
	t.Logf("native loopback 41 unique avatars, %d actual GETs, peak %d (41 fits without dropping roster work)", all, peak)
}

func TestToriBotPictureObsoleteScopeRetiresQueue(t *testing.T) {
	fixtures := toriPicQAFixtures(t, 15)
	old := toriPicQAServe(t, fixtures, "")
	next := toriPicQAServe(t, fixtures, "")
	a, post := toriPicQAApp(t, old.client)
	a.bots.bots = toriPicQARoster(fixtures[:12])
	a.botPicNeedAll(a.bots.bots)
	held := make(map[string]bool)
	for range toriPicQAWorkers {
		g := toriPicQAStart(t, old)
		held[g.id] = true
	}
	toriPicQANoExtra(t, old)

	// Use the very same ID from an actually held old request on the
	// replacement client. Also request a new ID; neither should be
	// delayed by old scope's retry map or obsolete roster queue.
	var shared toriPicQAFixture
	for _, f := range fixtures {
		if held[f.id] {
			shared = f
			break
		}
	}
	replacement := []toriPicQAFixture{shared, fixtures[14]}
	a.botsRoomClientChanged()
	a.client = next.client
	a.bots.bots = toriPicQARoster(replacement)
	a.botPicNeedAll(a.bots.bots)

	// Old requests are not released by the test. Observe actual request
	// context cancellation (not merely an app flag) and drain obsolete
	// UI callbacks so per-app occupied slots may be retired.
	for range toriPicQAWorkers {
		select {
		case id := <-old.canceled:
			if !held[id] {
				t.Errorf("obsolete queued request started: %s", id)
			}
			delete(held, id)
		case <-time.After(5 * time.Second):
			t.Fatal("obsolete avatar HTTP request did not cancel")
		}
	}
	for range toriPicQAWorkers {
		toriPicQAUI(t, post)
	}
	gotNext := make(map[string]bool)
	for range replacement {
		g := toriPicQAStart(t, next)
		gotNext[g.id] = true
		close(g.release)
	}
	if !gotNext[shared.id] || !gotNext[fixtures[14].id] {
		t.Fatalf("replacement didn't get both pictures: %v", gotNext)
	}
	for range replacement {
		toriPicQAUI(t, post)
	}
	for _, f := range replacement {
		if img, coming := botPicture(f.id); img == nil || coming {
			t.Errorf("replacement picture %s did not become visible", f.id)
		}
	}
	toriPicQANoExtra(t, old)
	all, peak, active, _ := old.snapshot()
	if all != toriPicQAWorkers || peak != toriPicQAWorkers || active != 0 {
		t.Fatalf("old scope requests %d peak %d active %d, obsolete suffix leaked", all, peak, active)
	}
	if n, _, active, _ := next.snapshot(); n != len(replacement) || active != 0 {
		t.Fatalf("replacement requests=%d active=%d", n, active)
	}
}

func TestToriBotPictureLateSuccessCannotInstallObsoleteImage(t *testing.T) {
	fixtures := toriPicQAFixtures(t, 1)
	f := fixtures[0]
	old := toriPicQAServe(t, fixtures, "")
	next := toriPicQAServe(t, fixtures, "")
	a, post := toriPicQAApp(t, old.client)
	a.botPicNeed(&f.avatar)
	g := toriPicQAStart(t, old)
	close(g.release)

	// An old successful callback is queued on UI, but not applied.
	var oldUI func()
	select {
	case oldUI = <-post:
	case <-time.After(5 * time.Second):
		t.Fatal("old response never reached the UI queue")
	}
	a.botsRoomClientChanged()
	a.client = next.client
	a.botPicNeed(&f.avatar)
	oldUI()
	if img, _ := botPicture(f.id); img != nil {
		t.Fatal("obsolete successful image reached replacement state")
	}
	n := toriPicQAStart(t, next)
	if n.id != f.id {
		t.Fatalf("replacement requested %s rather than %s", n.id, f.id)
	}
	if img, coming := botPicture(f.id); img != nil || !coming {
		t.Fatal("old completion disturbed replacement loading")
	}
	close(n.release)
	toriPicQADrive(t, post, func() bool {
		img, coming := botPicture(f.id)
		return img != nil && !coming
	})
	toriPicQANoExtra(t, old)
	toriPicQANoExtra(t, next)
}
