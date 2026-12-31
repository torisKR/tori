package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// A closed App can discard all posted callbacks. The shared indicator must
// still stop loading once its context is canceled; other windows use it too.
func TestToriBotPictureShutdownReleaseWithoutUICallback(t *testing.T) {
	id := strings.Repeat("c", 32)
	avatar := "f:cloud:happy:" + id
	started, canceled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	a := New()
	defer a.cancel()
	a.client = api.NewClient(server.URL)
	post := make(chan func(), 4)
	a.post = func(fn func()) { post <- fn }
	a.botPicNeed(&avatar)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("avatar GET did not start")
	}
	if _, coming := botPicture(id); !coming {
		t.Fatal("active picture not loading")
	}
	a.cancel()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("avatar GET did not cancel")
	}
	// Deliberately never invoke a.post callbacks here.
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		if img, coming := botPicture(id); img != nil || !coming {
			if img != nil {
				t.Fatal("canceled request stored an image")
			}
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("discarded UI callback stranded global picture loading")
		case <-tick.C:
		}
	}
}

func TestToriBotPictureAdmissionBoundedRetryMetadata(t *testing.T) {
	a := New()
	defer a.cancel()
	for i := range 1000 {
		// Simulate old records to exercise bounded replacement without
		// evicting a still-fresh production retry stamp.
		a.botPicRemember(fmt.Sprintf("%032x", i), time.Now().Add(-2*botPicAgain))
	}
	if len(a.bots.picAsked) > botPicRetryLimit {
		t.Fatalf("retry metadata has %d entries, limit %d", len(a.bots.picAsked), botPicRetryLimit)
	}
	if _, ok := a.bots.picAsked[fmt.Sprintf("%032x", 999)]; !ok {
		t.Fatal("latest retry stamp lost")
	}
	a.botPicInvalidate()
	if len(a.bots.picAsked) != 0 {
		t.Fatal("source invalidation retained old retry metadata")
	}
	// A canceled or missing App context never admits a request.
	a.client = api.NewClient("http://127.0.0.1:1")
	a.ctx = nil
	av := "f:cloud:happy:" + strings.Repeat("a", 32)
	a.botPicNeed(&av)
	if len(a.bots.picFetch.active) != 0 {
		t.Fatal("missing context admitted a request")
	}
}

func TestToriBotPictureRetryBackpressureKeepsPending(t *testing.T) {
	a := New()
	defer a.cancel()
	now := time.Now()
	for i := range botPicRetryLimit {
		a.botPicRemember(fmt.Sprintf("%032x", i), now)
	}
	id := strings.Repeat("d", 32)
	av := "f:cloud:happy:" + id
	a.bots.picFetch.direct = []string{id}
	a.bots.picFetch.roster = []api.BotProfile{{Avatar: &av}}
	a.bots.picFetch.rosterRemaining = 1
	if got := a.botPicTakeDirect(); got != "" || len(a.bots.picFetch.direct) != 1 {
		t.Fatal("saturated direct demand should wait without consuming the ID")
	}
	blockedUntil := a.bots.picFetch.retryBlockedUntil
	if got := a.botPicTakeRoster(); got != "" || a.bots.picFetch.rosterRemaining != 1 {
		t.Fatal("saturated roster should wait without advancing the cursor")
	}
	if got := a.bots.picFetch.retryBlockedUntil; got != blockedUntil {
		t.Fatal("blocked demand extended cooldown")
	}
	if len(a.bots.picAsked) != botPicRetryLimit {
		t.Fatal("saturation discarded recent stamp")
	}
	// Age all stamps and the cached earliest expiration without waiting
	// a minute. The next ordinary demand can advance, without any timer.
	for k := range a.bots.picAsked {
		a.bots.picAsked[k] = now.Add(-2 * botPicAgain)
	}
	a.bots.picFetch.retryBlockedUntil = now.Add(-botPicAgain)
	if got := a.botPicTakeRoster(); got != id || a.bots.picFetch.rosterRemaining != 0 {
		t.Fatal("roster demand did not resume after cooldown")
	}
	a.botPicRemember(id, now)
	if len(a.bots.picAsked) != botPicRetryLimit {
		t.Fatal("expired replacement was not bounded")
	}
}
