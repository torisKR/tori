package quotas

import (
	"context"
	"testing"
	"time"
)

var toriQuotaNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func toriQuotaTime(d time.Duration) string { return toriQuotaNow.Add(d).Format(time.RFC3339Nano) }

func toriQuotaAccount(provider, account, login, machine, dir, window string, used float64, reset, asOf string) Account {
	return Account{Provider: provider, Name: provider, Account: account, login: login, machine: machine, dir: dir, Label: machine, own: true,
		Windows: []Window{{Name: window, Used: used, ResetsAt: reset}}, AsOf: asOf}
}

func toriQuotaGateway(a Account) Account {
	a.own = false
	return a
}

func toriQuotaRows(t *testing.T, rows ...Account) []Account {
	t.Helper()
	s := Service{Now: func() time.Time { return toriQuotaNow }, Sources: []Source{{Name: "synthetic", Every: time.Hour,
		Read: func(context.Context, bool) ([]Account, bool) { return rows, true },
	}}}
	got, pending := s.Accounts(context.Background(), false)
	if pending {
		t.Fatal("unexpected pending synthetic observation")
	}
	return got
}

func TestToriRemoteQuotaIdentity(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	local := func(provider, account, login, window string) Account {
		return toriQuotaAccount(provider, account, login, "", "", window, 31, reset, "")
	}
	remote := func(provider, account, login, window string) Account {
		return toriQuotaAccount(provider, account, login, "Far", "machine:far", window, 42, reset, "")
	}
	for _, c := range []struct {
		name string
		a, b Account
		want int
	}{
		{"case-folded email", local("claude", "a@example.invalid", "", "5 hours"), remote("claude", "A@example.invalid", "", "5 hours"), 1},
		{"explicit account ID", local("codex", "", "id", "5 hours"), remote("codex", "", "id", "7 days"), 1},
		{"different explicit email", local("claude", "a@example.invalid", "", "5 hours"), remote("claude", "b@example.invalid", "", "5 hours"), 2},
		{"different explicit ID", local("codex", "", "id-a", "5 hours"), remote("codex", "", "id-b", "5 hours"), 2},
		{"same email but contradictory IDs", local("codex", "a@example.invalid", "id-a", "5 hours"), remote("codex", "a@example.invalid", "id-b", "5 hours"), 2},
		{"same ID but contradictory emails", local("codex", "a@example.invalid", "id-a", "5 hours"), remote("codex", "b@example.invalid", "id-a", "5 hours"), 2},
		{"known and anonymous", local("codex", "", "id-a", "5 hours"), remote("codex", "", "", "5 hours"), 2},
		{"anonymous across devices", local("codex", "", "", "5 hours"), remote("codex", "", "", "5 hours"), 2},
		{"anonymous across windows", local("codex", "", "", "5 hours"), remote("codex", "", "", "7 days"), 2},
		{"unrelated unsupported providers", local("provider-a", "", "", "5 hours"), remote("provider-b", "", "", "5 hours"), 2},
		{"gateway is not a local reading", toriQuotaGateway(local("claude", "a@example.invalid", "", "5 hours")), remote("claude", "a@example.invalid", "", "5 hours"), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := besides([]Account{c.a, c.b}); len(got) != c.want {
				t.Fatalf("got %d rows, want %d: %+v", len(got), c.want, got)
			}
		})
	}
	t.Run("remote followed by local explicit email", func(t *testing.T) {
		a := local("claude", "a@example.invalid", "", "5 hours")
		b := remote("claude", "A@example.invalid", "", "5 hours")
		if got := besides([]Account{b, a}); len(got) != 1 || got[0].machine != "" {
			t.Fatalf("source order created duplicate explicit account: %+v", got)
		}
	})

	t.Run("unnamed remote can match explicit email", func(t *testing.T) {
		a := local("claude", "a@example.invalid", "", "5 hours")
		b := remote("claude", "A@example.invalid", "", "5 hours")
		b.Label, b.machine = "", ""
		if got := besides([]Account{a, b}); len(got) != 1 {
			t.Fatalf("expected one explicit account, got %+v", got)
		}
	})
}

func TestToriRemoteQuotaWholeSample(t *testing.T) {
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, toriQuotaTime(time.Hour), toriQuotaTime(-2*time.Hour))
	b := toriQuotaAccount("claude", "A@example.invalid", "", "Far", "machine:far", "5 hours", 42, toriQuotaTime(time.Hour), toriQuotaTime(-time.Hour))
	a.Plan, a.Balance = "earlier", "$1"
	b.Plan, b.Balance = "later", "$2"
	for _, newer := range []string{toriQuotaTime(-time.Hour), ""} {
		b.AsOf = newer
		got := besidesAt([]Account{a, b}, toriQuotaNow)
		if len(got) != 1 || got[0].Plan != b.Plan || got[0].Balance != b.Balance || got[0].Windows[0].Used != b.Windows[0].Used || got[0].AsOf != b.AsOf || got[0].machine != a.machine || got[0].Account != a.Account {
			t.Fatalf("later whole observation in first display place, got %+v", got)
		}
	}
	a.AsOf, b.AsOf = "", toriQuotaTime(-time.Hour)
	got := besidesAt([]Account{a, b}, toriQuotaNow)
	if len(got) != 1 || got[0].Plan != a.Plan || got[0].Windows[0].Used != a.Windows[0].Used {
		t.Fatalf("dated remote overwrote undated reading: %+v", got)
	}
}

func TestToriGatewayQuotaIdentity(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, reset, "")
	for _, c := range []struct {
		name    string
		own, gw Account
		want    int
	}{
		{"same explicit account", a, toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 42, reset, "")), 1},
		{"different explicit account", a, toriQuotaGateway(toriQuotaAccount("claude", "b@example.invalid", "", "", "", "5 hours", 42, reset, "")), 2},
		{"unknown vendor", toriQuotaAccount("provider-a", "a@example.invalid", "", "", "", "5 hours", 31, reset, ""), toriQuotaGateway(toriQuotaAccount("provider-b", "a@example.invalid", "", "", "", "5 hours", 42, reset, "")), 2},
		{"legacy anonymous own, same named window", toriQuotaAccount("codex", "", "", "", "", "7 days", 31, reset, ""), toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "7 days", 42, toriQuotaTime(time.Hour+20*time.Second), "")), 1},
		{"anonymous across unrelated windows", toriQuotaAccount("codex", "", "", "", "", "5 hours", 31, reset, ""), toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "7 days", 42, reset, "")), 2},
		{"known ID versus ambiguous alias", toriQuotaAccount("codex", "", "id-a", "", "", "5 hours", 31, reset, ""), toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "5 hours", 42, reset, "")), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, rows := range [][]Account{{c.own, c.gw}, {c.gw, c.own}} {
				if got := toriQuotaRows(t, rows...); len(got) != c.want {
					t.Fatalf("got %d rows, want %d: %+v", len(got), c.want, got)
				}
			}
		})
	}
}

func TestToriGatewayQuotaDoesNotHideAnonymousRemote(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	own := toriQuotaAccount("codex", "", "", "Far", "machine:far", "7 days", 31, reset, "")
	gw := toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "7 days", 42, reset, ""))
	for _, rows := range [][]Account{{own, gw}, {gw, own}} {
		if got := toriQuotaRows(t, rows...); len(got) != 2 {
			t.Fatalf("reset-only gateway erased an anonymous remote report: %+v", got)
		}
	}
}

func TestToriGatewayQuotaDoesNotHideUsefulDirect(t *testing.T) {
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, toriQuotaTime(time.Hour), "")
	old := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 99, toriQuotaTime(-8*24*time.Hour), toriQuotaTime(-9*24*time.Hour)))
	words := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "Plan", 0, "", ""))
	words.Windows[0].Text = "Pro"
	expired := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 99, toriQuotaTime(-time.Minute), ""))
	dated := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 99, toriQuotaTime(time.Hour), toriQuotaTime(-time.Hour)))
	malformed := dated
	malformed.AsOf = "invalid"
	future := dated
	future.AsOf = toriQuotaTime(time.Hour)
	for _, c := range []struct {
		name string
		gw   Account
	}{
		{"forgotten gateway", old}, {"word-only gateway", words}, {"elapsed gateway", expired}, {"dated gateway", dated}, {"malformed gateway timestamp", malformed}, {"future gateway timestamp", future},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, rows := range [][]Account{{a, c.gw}, {c.gw, a}} {
				got := toriQuotaRows(t, rows...)
				found := false
				for _, x := range got {
					if x.own && len(x.Windows) == 1 && x.Windows[0].Used == 31 && x.Windows[0].Text == "" {
						found = true
					}
				}
				if !found || len(got) != 1 {
					t.Fatalf("gateway erased or duplicated useful direct allowance: %+v", got)
				}
			}
		})
	}
}

func TestToriGatewayQuotaDoesNotHideOtherDirectWindow(t *testing.T) {
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, toriQuotaTime(time.Hour), "")
	a.Windows = append(a.Windows, Window{Name: "7 days", Used: 42, ResetsAt: toriQuotaTime(time.Hour)})
	gw := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "7 days", 99, toriQuotaTime(time.Hour), ""))
	for _, rows := range [][]Account{{a, gw}, {gw, a}} {
		got := toriQuotaRows(t, rows...)
		if len(got) != 1 || !got[0].own || len(got[0].Windows) != 2 {
			t.Fatalf("gateway hid direct window or duplicated exact identity: %+v", got)
		}
	}
}

func TestToriGatewayQuotaAmbiguousCandidates(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	ownA := toriQuotaAccount("claude", "a@example.invalid", "id-a", "", "", "5 hours", 31, reset, "")
	ownB := toriQuotaAccount("claude", "a@example.invalid", "id-b", "Far", "machine:far", "7 days", 42, reset, "")
	gw := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 99, reset, ""))
	for _, rows := range [][]Account{{ownA, ownB, gw}, {gw, ownB, ownA}, {ownB, gw, ownA}} {
		if got := toriQuotaRows(t, rows...); len(got) != 3 {
			t.Fatalf("ambiguous gateway selected from several direct readings: %+v", got)
		}
	}
	// Conversely, two gateway cards cannot each suppress one direct row.
	gw2 := gw
	gw2.Windows = []Window{{Name: "5 hours", Used: 88, ResetsAt: reset}}
	if got := toriQuotaRows(t, ownA, gw, gw2); len(got) != 3 {
		t.Fatalf("ambiguous direct selected from several gateways: %+v", got)
	}
	// Two anonymous local rows with the same matching reset are ambiguous;
	// a single legacy gateway card is only a weak, one-to-one clue.
	anonA := toriQuotaAccount("codex", "", "", "", "", "7 days", 31, reset, "")
	anonB := toriQuotaAccount("codex", "", "", "", "", "7 days", 42, reset, "")
	anonGW := toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "7 days", 99, reset, ""))
	if got := toriQuotaRows(t, anonA, anonB, anonGW); len(got) != 3 {
		t.Fatalf("ambiguous reset-only gateway erased multiple reports: %+v", got)
	}
}

func TestToriRemoteQuotaFutureDateDoesNotReplace(t *testing.T) {
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, toriQuotaTime(2*time.Hour), toriQuotaTime(-time.Hour))
	b := toriQuotaAccount("claude", "A@example.invalid", "", "Far", "machine:far", "5 hours", 99, toriQuotaTime(2*time.Hour), toriQuotaTime(time.Hour))
	a.Plan, b.Plan = "valid", "future"
	got := toriQuotaRows(t, a, b)
	if len(got) != 1 || got[0].Windows[0].Used != 31 || got[0].Plan != a.Plan {
		t.Fatalf("future-dated remote replaced a direct observation: %+v", got)
	}
}

func TestToriRemoteQuotaAmbiguousPartialIdentity(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	a := toriQuotaAccount("codex", "a@example.invalid", "", "", "", "5 hours", 31, reset, "")
	b := toriQuotaAccount("codex", "A@example.invalid", "alpha", "Far", "machine:far", "5 hours", 42, reset, "")
	c := toriQuotaAccount("codex", "a@example.invalid", "beta", "Other", "machine:other", "5 hours", 93, reset, "")
	for _, rows := range [][]Account{{a, b, c}, {a, c, b}, {b, a, c}, {b, c, a}, {c, a, b}, {c, b, a}} {
		if got := besidesAt(rows, toriQuotaNow); len(got) != 3 {
			t.Fatalf("partial identity bridged contradictory direct logins: %+v", got)
		}
	}
	a.Account, a.login = "", "same"
	b.login, c.login = "same", "same"
	c.Account = "b@example.invalid"
	if got := besidesAt([]Account{a, b, c}, toriQuotaNow); len(got) != 3 {
		t.Fatalf("partial ID bridged contradictory direct emails: %+v", got)
	}
}

func TestToriRemoteQuotaPartialOrElapsedLaterSample(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	a := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, reset, toriQuotaTime(-2*time.Hour))
	a.Windows = append(a.Windows, Window{Name: "7 days", Used: 22, ResetsAt: reset})
	partial := toriQuotaAccount("claude", "A@example.invalid", "", "Far", "machine:far", "5 hours", 99, reset, toriQuotaTime(-time.Hour))
	elapsed := partial
	elapsed.Windows = []Window{{Name: "5 hours", Used: 99, ResetsAt: toriQuotaTime(-time.Minute)}, {Name: "7 days", Used: 99, ResetsAt: reset}}
	for _, b := range []Account{partial, elapsed} {
		got := toriQuotaRows(t, a, b)
		if len(got) != 1 || len(got[0].Windows) != 2 || got[0].Windows[0].Used != 31 || got[0].Windows[0].Text != "" {
			t.Fatalf("later partial/elapsed observation hid useful direct readings: %+v", got)
		}
	}
}

func TestToriGatewayQuotaRemoteAmbiguity(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	local := toriQuotaAccount("codex", "", "", "", "", "7 days", 31, reset, "")
	remote := toriQuotaAccount("codex", "", "", "Far", "machine:far", "7 days", 42, reset, "")
	gw := toriQuotaGateway(toriQuotaAccount("codex", "Work", "", "", "", "7 days", 99, reset, ""))
	if got := toriQuotaRows(t, local, remote, gw); len(got) != 3 {
		t.Fatalf("anonymous remote reset made local gateway clue ambiguous: %+v", got)
	}
}

func TestToriGatewayQuotaInvisibleCardIsNotAmbiguity(t *testing.T) {
	reset := toriQuotaTime(time.Hour)
	own := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 31, reset, "")
	gw := toriQuotaGateway(toriQuotaAccount("claude", "A@example.invalid", "", "", "", "5 hours", 99, reset, ""))
	invisible := gw
	invisible.Windows = []Window{{Name: "Plan", Text: "Pro"}}
	got := toriQuotaRows(t, own, gw, invisible)
	if len(got) != 1 || got[0].own {
		t.Fatalf("invisible gateway made a single visible match ambiguous: %+v", got)
	}
}
