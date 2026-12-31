package app

import (
	"context"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
)

func TestToriKiroTerminalObservation(t *testing.T) {
	const host = "paired"
	base := func() herdr.State {
		return herdr.State{Connected: true, Live: true, Snapshot: herdr.Snapshot{
			Workspaces: []herdr.Workspace{{ID: "hc:local"}, {ID: "hc:foreign", Machine: "another"}},
			Panes: []herdr.Pane{{ID: "hc:t1", WorkspaceID: "hc:local", Agent: "kiro"}},
		}}
	}
	for _, tc := range []struct {
		name   string
		change func(*herdr.State)
		want   int
	}{
		{"reported", func(*herdr.State) {}, 1},
		{"disconnected", func(s *herdr.State) { s.Connected = false }, 0},
		{"cached", func(s *herdr.State) { s.Live = false }, 0},
		{"other agent", func(s *herdr.State) { s.Snapshot.Panes[0].Agent = "Kiro" }, 0},
		{"sleeping", func(s *herdr.State) { s.Snapshot.Panes[0].Sleeping = true }, 0},
		{"exited", func(s *herdr.State) { s.Snapshot.Panes[0].Disconnected = &herdr.PaneDisconnected{} }, 0},
		{"foreign workspace", func(s *herdr.State) { s.Snapshot.Panes[0].WorkspaceID = "hc:foreign" }, 0},
		{"missing workspace", func(s *herdr.State) { s.Snapshot.Panes[0].WorkspaceID = "hc:missing" }, 0},
		{"empty workspace", func(s *herdr.State) { s.Snapshot.Panes[0].WorkspaceID = "" }, 0},
		{"folded workspace", func(s *herdr.State) { s.Snapshot.Workspaces[0].Also = []string{"hc:other"}; s.Snapshot.Panes[0].WorkspaceID = "hc:other" }, 0},
		{"ambiguous workspace", func(s *herdr.State) { s.Snapshot.Workspaces = append(s.Snapshot.Workspaces, herdr.Workspace{ID: "hc:local"}) }, 0},
		{"foreign terminal", func(s *herdr.State) { s.Snapshot.Panes[0].ID = "hc:other/t1" }, 0},
		{"empty address", func(s *herdr.State) { s.Snapshot.Panes[0].ID = "hc:" }, 0},
		{"non-hc", func(s *herdr.State) { s.Snapshot.Panes[0].ID = "t1" }, 0},
		{"conflicting duplicate agent", func(s *herdr.State) { s.Snapshot.Panes = append(s.Snapshot.Panes, herdr.Pane{ID: "hc:t1", WorkspaceID: "hc:local", Agent: "codex"}) }, 0},
		{"conflicting duplicate workspace", func(s *herdr.State) { s.Snapshot.Workspaces = append(s.Snapshot.Workspaces, herdr.Workspace{ID: "hc:local2"}); s.Snapshot.Panes = append(s.Snapshot.Panes, herdr.Pane{ID: "hc:t1", WorkspaceID: "hc:local2", Agent: "kiro"}) }, 0},
		{"duplicate pane", func(s *herdr.State) { s.Snapshot.Panes = append(s.Snapshot.Panes, s.Snapshot.Panes[0]) }, 1},
		{"two panes", func(s *herdr.State) { s.Snapshot.Panes = append(s.Snapshot.Panes, herdr.Pane{ID: "hc:t2", WorkspaceID: "hc:local", Agent: "kiro"}) }, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := base()
			tc.change(&state)
			if got := quotaKiroTerminalCount(host, host, state); got != tc.want {
				t.Fatalf("count = %d, want %d", got, tc.want)
			}
		})
	}
	for _, selected := range []string{"", "another"} {
		if got := quotaKiroTerminalCount(selected, host, base()); got != 0 {
			t.Fatalf("unselected host counted %d", got)
		}
	}
	if got := quotaKiroSelected(hdsSel{}); got != 0 {
		t.Fatalf("no selected snapshot counted %d", got)
	}
}

func TestToriPairedQuotaStatusOnly(t *testing.T) {
	ask := func(context.Context, bool) (api.QuotaReply, bool, error) {
		t.Fatal("unexpected request")
		return api.QuotaReply{}, false, nil
	}
	for _, tc := range []struct {
		name         string
		f            *quotaFrom
		panel, fetch bool
	}{
		{"nil", nil, false, false},
		{"local legacy", &quotaFrom{off: true, ask: ask}, false, false},
		{"paired denied", &quotaFrom{remote: true, off: true, ask: ask}, true, false},
		{"paired connected", &quotaFrom{remote: true, ask: ask}, true, true},
		{"paired disconnected", &quotaFrom{remote: true, disconnected: true, ask: ask}, true, false},
		{"paired busy", &quotaFrom{remote: true, busy: true, ask: ask}, true, false},
		{"paired no request", &quotaFrom{remote: true}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.f.quotaPanelAvailable(); got != tc.panel {
				t.Fatalf("panel = %v, want %v", got, tc.panel)
			}
			if got := tc.f.quotaCanFetch(); got != tc.fetch {
				t.Fatalf("fetch = %v, want %v", got, tc.fetch)
			}
		})
	}
	denied := &quotaFrom{remote: true, busy: true, ask: ask}
	if repaint := denied.quotaComplete(api.QuotaReply{}, true, errQuotaStatus, time.Now(), 0); !repaint || !denied.quotaPanelAvailable() || denied.quotaCanFetch() {
		t.Fatal("first denied response did not update status-only panel")
	}
	f := &quotaFrom{remote: true, kiroReported: 2, ask: ask}
	f.quotaDisconnect()
	if f.kiroReported != 0 || f.quotaCanFetch() {
		t.Fatal("disconnected report/request retained")
	}
}
