package quotas

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func gatewayWindowFixture(used any, present bool) *jsonx.Object {
	w := jsonx.NewObject()
	w.Set("name", "5 hours")
	w.Set("resetsAt", toriQuotaTime(time.Hour))
	if present {
		w.Set("used", used)
	}
	return w
}

func gatewayCardFixture(windows ...any) *jsonx.Object {
	c := jsonx.NewObject()
	c.Set("provider", "claude")
	c.Set("name", "Claude Code")
	c.Set("account", "A@example.invalid")
	c.Set("windows", windows)
	return c
}

func readGatewayWindowFixture(t *testing.T, card *jsonx.Object) Account {
	t.Helper()
	src := Magpie(func(context.Context, bool) ([]any, bool) {
		return []any{card}, true
	})
	rows, ok := src.Read(t.Context(), false)
	if !ok || len(rows) != 1 {
		t.Fatalf("expected one card, got %v %+v", ok, rows)
	}
	return rows[0]
}

func TestToriGatewayQuotaRejectsInvalidWindowUsage(t *testing.T) {
	direct := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 42, toriQuotaTime(time.Hour), "")
	for _, tc := range []struct {
		name    string
		value   any
		present bool
	}{
		{"missing", nil, false},
		{"null", nil, true},
		{"numeric string", "0", true},
		{"empty string", "", true},
		{"bool", false, true},
		{"object", jsonx.NewObject(), true},
		{"array", []any{}, true},
		{"negative", -1.0, true},
		{"above normalized range", 101.0, true},
		{"nan", math.NaN(), true},
		{"positive infinity", math.Inf(1), true},
		{"negative infinity", math.Inf(-1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readGatewayWindowFixture(t, gatewayCardFixture(gatewayWindowFixture(tc.value, tc.present)))
			if len(got.Windows) != 0 || got.tells() {
				t.Errorf("invalid window became an observation: %+v", got)
			}
			for _, rows := range [][]Account{{direct, got}, {got, direct}} {
				out := toriQuotaRows(t, rows...)
				if len(out) != 1 || !out[0].own || len(out[0].Windows) != 1 || out[0].Windows[0].Used != 42 {
					t.Errorf("invalid gateway replaced real direct usage: %+v", out)
				}
			}
		})
	}
	t.Run("nonobject and unnamed rows", func(t *testing.T) {
		unnamed := jsonx.NewObject()
		unnamed.Set("used", 23)
		got := readGatewayWindowFixture(t, gatewayCardFixture(nil, false, "bad", unnamed))
		if len(got.Windows) != 0 || got.tells() {
			t.Fatal("nonobject or unnamed window produced numeric observation", got)
		}
	})
}

func TestToriGatewayQuotaRetainsValidWindowKinds(t *testing.T) {
	// Exercise supported runtime representations of actual numbers as well as
	// text and unlimited windows that intentionally have no percentage.
	textWindow := gatewayWindowFixture(nil, false)
	textWindow.Set("name", "Credits")
	textWindow.Set("text", "12 left")
	textWindow.Set("used", true)
	unlimitedWindow := gatewayWindowFixture(nil, false)
	unlimitedWindow.Set("name", "On-demand")
	unlimitedWindow.Set("unlimited", true)
	unlimitedWindow.Set("display", "Unlimited")
	valid := gatewayCardFixture(
		gatewayWindowFixture(float64(0), true),
		gatewayWindowFixture(int(17), true),
		gatewayWindowFixture(int64(45), true),
		gatewayWindowFixture(float64(100), true),
		textWindow, unlimitedWindow,
	)
	a := readGatewayWindowFixture(t, valid)
	if len(a.Windows) != 6 || !a.tells() || !a.hasUsable() ||
		a.Windows[0].Used != 0 || a.Windows[1].Used != 17 || a.Windows[2].Used != 45 ||
		a.Windows[3].Used != 100 || a.Windows[4].Text != "12 left" ||
		!a.Windows[5].Unlimited || a.Windows[5].Display != "Unlimited" {
		t.Fatalf("valid usage or existing text/unlimited semantics lost: %+v", a)
	}
	direct := toriQuotaAccount("claude", "a@example.invalid", "", "", "", "5 hours", 42, toriQuotaTime(time.Hour), "")
	zero := readGatewayWindowFixture(t, gatewayCardFixture(gatewayWindowFixture(float64(0), true)))
	if got := toriQuotaRows(t, direct, zero); len(got) != 1 || got[0].own || got[0].Windows[0].Used != 0 {
		t.Fatalf("explicit numeric zero should still be a gateway observation: %+v", got)
	}
	// An empty/missing numeric window is discarded, not converted to a
	// duplicate "0%", while another real window remains available.
	grouped := gatewayWindowFixture(float64(68), true)
	grouped.Set("name", "7 days")
	grouped.Set("group", "shared")
	got := readGatewayWindowFixture(t, gatewayCardFixture(gatewayWindowFixture(nil, false), grouped))
	if len(got.Windows) != 1 || got.Windows[0].Used != 68 || got.Windows[0].Group != "shared" {
		t.Fatalf("valid sibling window lost: %+v", got)
	}
}

func TestToriGatewayQuotaOverflowJSONIsNotZero(t *testing.T) {
	v, err := jsonx.Parse([]byte(`{"provider":"claude","name":"Claude Code","account":"A@example.invalid","windows":[{"name":"5 hours","used":1e309},{"name":"7 days","used":-1e309},{"name":"Month","used":0}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := readGatewayWindowFixture(t, obj(v))
	if len(got.Windows) != 1 || got.Windows[0].Name != "Month" || got.Windows[0].Used != 0 {
		t.Fatalf("nonfinite parsed JSON usage accepted or real zero lost: %+v", got)
	}
}
