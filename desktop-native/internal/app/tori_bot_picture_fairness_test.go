package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// The same real loopback session is kept deliberately busy with both
// roster and directly rendered avatars. A response is released at a time,
// so the test controls the instant when the next slot is admitted; the
// relative order of the initial four network requests is immaterial.
func TestToriBotPictureDirectRosterFairnessAcrossRefresh(t *testing.T) {
	fixtures := toriPicQAFixtures(t, 15)
	b := toriPicQAServe(t, fixtures, "")
	a, post := toriPicQAApp(t, b.client)
	roster := fixtures[:12]
	direct := fixtures[12:]
	a.bots.bots = toriPicQARoster(roster)
	a.botPicNeedAll(a.bots.bots)

	held := make([]toriPicQAGate, 0, toriPicQAWorkers)
	for range toriPicQAWorkers {
		held = append(held, toriPicQAStart(t, b))
	}
	directIDs := make(map[string]bool)
	for _, f := range direct {
		directIDs[f.id] = true
		a.botPicNeed(&f.avatar)
	}
	toriPicQANoExtra(t, b)

	started := len(held)
	for completed := 0; completed < len(fixtures); completed++ {
		// Model a fresh, equivalent successful same-scope roster read
		// before every completion and direct demands on repeated UI
		// renders. Do not rely on the backing slice identity being stable.
		a.bots.bots = append([]api.BotProfile(nil), toriPicQARoster(roster)...)
		a.botPicNeedAll(a.bots.bots)
		for _, f := range direct {
			a.botPicNeed(&f.avatar)
		}
		if len(held) == 0 {
			t.Fatal("render/roster refresh starved a pending picture")
		}
		g := held[0]
		held = held[1:]
		close(g.release)
		toriPicQAUI(t, post)

		if started == len(fixtures) {
			continue
		}
		replacement := toriPicQAStart(t, b)
		held = append(held, replacement)
		started++
		// All three visible (non-roster) demands should alternate
		// with hidden roster work when both have pending requests.
		// Assert category, not TCP arrival order or exact roster ID.
		wantDirect := completed < 2*len(direct) && completed%2 == 0
		if directIDs[replacement.id] != wantDirect {
			t.Fatalf("replacement slot %d direct=%v, want %v", completed, directIDs[replacement.id], wantDirect)
		}
	}
	all, peak, active, counts := b.snapshot()
	if all != len(fixtures) || peak != toriPicQAWorkers || active != 0 {
		t.Fatalf("requests/peak/active=%d/%d/%d, want %d/%d/0", all, peak, active, len(fixtures), toriPicQAWorkers)
	}
	for _, f := range fixtures {
		img, coming := botPicture(f.id)
		if counts[f.id] != 1 || img == nil || coming {
			t.Fatalf("picture %s count=%d visible=%v loading=%v", f.id, counts[f.id], img != nil, coming)
		}
	}
	toriPicQANoExtra(t, b)
}

// This is a controlled metadata saturation test, not 256 live failures.
// Fill the exact bookkeeping limit with fresh synthetic failure stamps,
// then use the actual render-to-GET path on a new avatar. Advance the
// bookkeeping timestamps, not the wall clock, and verify a real request
// can resume when the cooldown window has expired.
func TestToriBotPictureRetryOverflowBackpressure(t *testing.T) {
	f := toriPicQAFixtures(t, 1)[0]
	b := toriPicQAServe(t, []toriPicQAFixture{f}, "")
	a, post := toriPicQAApp(t, b.client)
	if !a.botPicPrepare() {
		t.Fatal("test source was not accepted")
	}
	a.bots.picAsked = make(map[string]time.Time)
	now := time.Now()
	for i := range botPicRetryLimit {
		a.bots.picAsked[fmt.Sprintf("%032x", i)] = now
	}
	a.botPicNeed(&f.avatar)
	toriPicQANoExtra(t, b)
	if len(a.bots.picAsked) != botPicRetryLimit {
		t.Fatalf("recent stamps evicted or unbounded: %d", len(a.bots.picAsked))
	}
	for k := range a.bots.picAsked {
		a.bots.picAsked[k] = now.Add(-2 * botPicAgain)
	}
	a.bots.picFetch.retryBlockedUntil = now.Add(-2 * botPicAgain)
	a.botPicNeed(&f.avatar)
	g := toriPicQAStart(t, b)
	if g.id != f.id {
		t.Fatalf("unexpected retry %s", g.id)
	}
	close(g.release)
	toriPicQAUI(t, post)
	if img, coming := botPicture(f.id); img == nil || coming {
		t.Fatal("expired retry budget did not permit valid picture")
	}
	toriPicQANoExtra(t, b)
	if all, _, _, _ := b.snapshot(); all != 1 {
		t.Fatalf("retry request count %d want 1", all)
	}
}
