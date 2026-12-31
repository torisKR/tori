package herdr

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func accountPrefTestRows(agent AgentKind, ids ...string) []AgentAccount {
	out := make([]AgentAccount, len(ids))
	for i, id := range ids {
		out[i] = AgentAccount{ID: id, Name: "name-" + id, Agent: string(agent)}
	}
	return out
}

func TestAccountPreferencesScope(t *testing.T) {
	a, ok := AccountPreferencesKey(LocalHostID, "claude")
	if !ok {
		t.Fatal("local scope")
	}
	b, ok := AccountPreferencesKey("0123456789abcdef", "claude")
	if !ok || a == b {
		t.Fatal("remote scope")
	}
	c, ok := AccountPreferencesKey(LocalHostID, "codex")
	if !ok || a == c || b == c {
		t.Fatal("provider scope")
	}
	for _, s := range []struct {
		host  string
		agent AgentKind
	}{{"", "claude"}, {"Office Mac", "claude"}, {"https://private", "claude"}, {"0123456789ABCDEf", "claude"}, {LocalHostID, "agy"}, {LocalHostID, "kiro"}, {LocalHostID, ""}} {
		if k, ok := AccountPreferencesKey(s.host, s.agent); ok || k != "" {
			t.Errorf("unexpected key for %+v: %q", s, k)
		}
	}
}

func TestAccountPreferencesReconcileAndPause(t *testing.T) {
	rows := accountPrefTestRows("claude", "a", "b", "new")
	old := AccountPreferences{HostID: LocalHostID, Agent: "claude", OrderedIDs: []string{"gone", "b", "a"}, PausedIDs: []string{"gone", "a"}}
	p, ok := ReconcileAccountPreferences(LocalHostID, "claude", rows, old)
	if !ok || !slices.Equal(p.OrderedIDs, []string{"b", "a", "new"}) || !slices.Equal(p.PausedIDs, []string{"a"}) {
		t.Fatalf("%+v %v", p, ok)
	}
	if !p.IsPaused("a") || p.AllowsRemembered("a") || p.IsPaused("gone") || p.AllowsRemembered("gone") || !p.AllowsRemembered("b") || p.AllowsRemembered("") {
		t.Fatal("remembered or paused eligibility")
	}
	got := p.Ordered(rows)
	if len(got) != 3 || got[0].ID != "b" || got[1].ID != "a" || got[2].ID != "new" {
		t.Fatalf("%+v", got)
	}
	got[0].Name = "other"
	p.OrderedIDs[0] = "edited"
	if rows[1].Name != "name-b" || old.OrderedIDs[1] != "b" {
		t.Fatal("mutation of input")
	}
	if _, ok := ReconcileAccountPreferences("0123456789abcdef", "claude", rows, old); ok {
		t.Fatal("cross-host scope")
	}
	if _, ok := ReconcileAccountPreferences(LocalHostID, "codex", accountPrefTestRows("codex", "a"), old); ok {
		t.Fatal("cross-provider scope")
	}
	fresh, ok := ReconcileAccountPreferences("0123456789abcdef", "claude", rows, AccountPreferences{})
	if !ok || !slices.Equal(fresh.OrderedIDs, []string{"a", "b", "new"}) || len(fresh.PausedIDs) != 0 {
		t.Fatalf("fresh %+v %v", fresh, ok)
	}
}

func TestAccountPreferencesInvalidAndBounds(t *testing.T) {
	rows := accountPrefTestRows("claude", "a", "b")
	for _, saved := range []AccountPreferences{
		{OrderedIDs: []string{"a"}},
		{HostID: LocalHostID, Agent: "claude", OrderedIDs: []string{"a", "a"}},
		{HostID: LocalHostID, Agent: "claude", OrderedIDs: []string{"a"}, PausedIDs: []string{"b"}},
		{HostID: LocalHostID, Agent: "claude", OrderedIDs: []string{"a"}, PausedIDs: []string{"a", "a"}},
		{HostID: LocalHostID, Agent: "claude", OrderedIDs: []string{"path/secret"}},
	} {
		if _, ok := ReconcileAccountPreferences(LocalHostID, "claude", rows, saved); ok {
			t.Errorf("accepted %+v", saved)
		}
	}
	for _, got := range [][]AgentAccount{accountPrefTestRows("claude", "a", "a"), accountPrefTestRows("codex", "a"), accountPrefTestRows("claude", ""), accountPrefTestRows("claude", "path/secret"), accountPrefTestRows("claude", "é"), accountPrefTestRows("claude", "newline\n")} {
		if _, ok := ReconcileAccountPreferences(LocalHostID, "claude", got, AccountPreferences{}); ok {
			t.Errorf("accepted %+v", got)
		}
	}
	big := make([]AgentAccount, 257)
	for i := range big {
		big[i] = AgentAccount{ID: fmt.Sprintf("id%d", i), Agent: "claude"}
	}
	if _, ok := ReconcileAccountPreferences(LocalHostID, "claude", big, AccountPreferences{}); ok {
		t.Fatal("too many")
	}
	p, ok := ReconcileAccountPreferences(LocalHostID, "claude", nil, AccountPreferences{})
	if !ok || p.AllowsRemembered("a") || len(p.OrderedIDs) != 0 {
		t.Fatal("empty current")
	}
}

func TestAccountPreferencesUpdateExact(t *testing.T) {
	rows := accountPrefTestRows("codex", "a", "b", "c")
	p, ok := ReconcileAccountPreferences(LocalHostID, "codex", rows, AccountPreferences{})
	if !ok {
		t.Fatal("reconcile")
	}
	before := AccountPreferences{HostID: p.HostID, Agent: p.Agent, OrderedIDs: slices.Clone(p.OrderedIDs), PausedIDs: slices.Clone(p.PausedIDs)}
	for _, test := range []struct{ order, paused []string }{
		{[]string{"a", "b"}, nil}, {[]string{"a", "b", "b"}, nil}, {[]string{"a", "b", "foreign"}, nil}, {[]string{"a", "b", "c", "d"}, nil},
		{[]string{"a", "b", "c"}, []string{"unknown"}}, {[]string{"a", "b", "c"}, []string{"b", "b"}}, {[]string{"a", "b", "c"}, []string{""}},
	} {
		if _, ok := UpdateAccountPreferences(p, test.order, test.paused); ok {
			t.Errorf("accepted %+v", test)
		}
	}
	order, paused := []string{"c", "a", "b"}, []string{"b", "c"}
	u, ok := UpdateAccountPreferences(p, order, paused)
	if !ok || !slices.Equal(u.OrderedIDs, order) || !slices.Equal(u.PausedIDs, []string{"c", "b"}) || !reflect.DeepEqual(before, p) {
		t.Fatalf("%+v %v", u, ok)
	}
	order[0] = "mutate"
	paused[0] = "mutate"
	if u.OrderedIDs[0] != "c" || !u.IsPaused("b") {
		t.Fatal("not copied")
	}
	if u.AllowsRemembered("b") || !u.AllowsRemembered("a") {
		t.Fatal("paused remembered selection")
	}
	if got := u.Ordered(rows[:2]); got != nil {
		t.Fatal("stale inventory accepted")
	}
	if got := u.Ordered(accountPrefTestRows("claude", "a", "b", "c")); got != nil {
		t.Fatal("foreign provider accepted")
	}
	got := u.Ordered(rows)
	if len(got) != 3 || got[0].ID != "c" || got[2].ID != "b" {
		t.Fatalf("manual list %+v", got)
	}
}
