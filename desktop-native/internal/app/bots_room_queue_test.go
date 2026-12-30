package app

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func TestBotRoomQueueStatusIsSeparateFromThinking(t *testing.T) {
	const thread = "th_queue_status"
	a := New()
	t.Cleanup(a.Close)
	old := i18n.Tag()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(old) })
	a.botsEnsureMaps()
	a.bots.rooms = []api.BotRoom{{
		ThreadID: thread, Title: "Room", Mode: "group",
		Members: []api.BotRoomMember{
			{BotID: "alpha", Name: "Alpha", Enabled: true},
			{BotID: "beta", Name: "Beta", Enabled: true},
			{BotID: "gamma", Name: "Gamma", Enabled: true},
			{BotID: "off", Name: "Disabled", Enabled: false},
		},
	}}
	room := a.botRoomFor(thread)
	room.Runtime.ThinkingBotIDs = []string{}
	room.Runtime.QueuedBotIDs = []string{"beta", "ghost", "beta", "off"}
	p := theme.Light()
	ts := &threadState{id: thread}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Background(p.Background).Children(func() {
			a.botTypingBanner(c, p, ts)
		})
	}, 760, 150)
	clock := regexp.MustCompile(`^\d+:\d\d$`)
	assert := func(when, waiting, thinking string, clocks int) {
		t.Helper()
		tt.Invalidate()
		tt.Frame()
		if waiting != "" && !tt.HasText(waiting) {
			t.Errorf("%s: queue label %q absent: %q", when, waiting, tt.Texts())
		}
		if waiting == "" {
			for _, s := range tt.Texts() {
				if regexp.MustCompile(`^Queued \(\d+\):`).MatchString(s) {
					t.Errorf("%s: stale queue label %q", when, s)
				}
			}
		}
		if thinking != "" && !tt.HasText(thinking) {
			t.Errorf("%s: active label %q absent: %q", when, thinking, tt.Texts())
		}
		n := 0
		for _, s := range tt.Texts() {
			if clock.MatchString(s) {
				n++
			}
			if s == "+2" {
				t.Errorf("%s: obsolete queue button", when)
			}
		}
		if n != clocks {
			t.Errorf("%s: clocks = %d, want %d: %q", when, n, clocks, tt.Texts())
		}
		if clocks == 0 && tt.HasText("Working") {
			t.Errorf("%s: waiting must not show the active spinner", when)
		}
	}
	event := func(data string) {
		a.botsOnEvent(api.Event{Type: "room_state_changed", Data: json.RawMessage(data)})
	}
	assert("REST queue only", "Queued (1): Beta", "", 0)
	// Events are unsequenced and may be stale. They trigger a coalesced
	// read; only the room as read determines waiting. Thinking still uses
	// the newest compatible event as before.
	event(`{"threadId":"th_queue_status","thinkingBotIds":["alpha"],"queuedBotIds":["gamma","beta","gamma","alpha"]}`)
	assert("mixed event before read", "Queued (1): Beta", "Alpha is thinking", 1)
	room.Runtime.QueuedBotIDs = []string{"gamma", "beta", "gamma", "alpha"}
	assert("mixed confirmed read", "Queued (2): Gamma, Beta", "Alpha is thinking", 1)
	event(`{"threadId":"th_queue_status","thinkingBotIds":["alpha"]}`)
	assert("older host shape omits queue", "Queued (2): Gamma, Beta", "Alpha is thinking", 1)
	event(`{"threadId":"th_queue_status","thinkingBotIds":["alpha"],"queuedBotIds":[]}`)
	assert("unsequenced clear before read", "Queued (2): Gamma, Beta", "Alpha is thinking", 1)
	room.Runtime.QueuedBotIDs = []string{}
	assert("confirmed empty read", "", "Alpha is thinking", 1)
	event(`{"threadId":"th_queue_status","thinkingBotIds":[],"queuedBotIds":["gamma"]}`)
	assert("stale nonempty event", "", "", 0)
	room.Runtime.QueuedBotIDs = []string{"gamma"}
	assert("waiting again as read", "Queued (1): Gamma", "", 0)
	room.Paused = true
	assert("paused room", "", "", 0)
	room.Paused = false
	assert("resumed room as read", "Queued (1): Gamma", "", 0)
	a.bots.rooms = nil
	assert("deleted room", "", "", 0)
}

// The existing generic agent queue label is available in all concrete
// catalogs and their common regional aliases, without adding new strings.
func TestBotRoomQueueLabelLocales(t *testing.T) {
	old := i18n.Tag()
	t.Cleanup(func() { i18n.SetLanguage(old) })
	var a App
	room := &api.BotRoom{ThreadID: "r", Members: []api.BotRoomMember{{BotID: "a", Name: "Alpha", Enabled: true}}}
	room.Runtime.QueuedBotIDs = []string{"a"}
	room.Runtime.ThinkingBotIDs = []string{}
	for _, tc := range []struct{ tag, label string }{
		{"en", "Queued"}, {"en-US", "Queued"},
		{"ja-JP", "キュー中"}, {"ko-KR", "큐에서 대기 중"},
		{"ru-RU", "В очереди"}, {"tr-TR", "Kuyruklu"}, {"vi-VN", "Trong hàng đợi"},
		{"zh-CN", "排队中"}, {"zh-Hans", "排队中"}, {"zh-TW", "排隊中"},
		{"zh-HK", "排隊中"}, {"zh-Hant", "排隊中"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			i18n.SetLanguage(tc.tag)
			if got, want := a.botRoomQueueLabel(room), tc.label+" (1): Alpha"; got != want {
				t.Fatalf("queue label = %q, want %q", got, want)
			}
		})
	}
}
