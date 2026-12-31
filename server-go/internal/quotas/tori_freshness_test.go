package quotas

import (
	"context"
	"errors"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"strings"
	"testing"
	"time"
)

func TestToriElapsedResetIsNotZero(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	a := Account{Provider: "codex", Windows: []Window{{Name: "5 hours", Used: 78, Display: "78%", ResetsAt: now.Format(time.RFC3339)}}}
	got := a.at(now)
	if !got.tells() || len(got.Windows) != 1 || got.Windows[0].Text != "Reset passed; usage unknown" {
		t.Fatalf("%+v", got)
	}
	wire := string(jsonx.Marshal(got.object()))
	if strings.Contains(wire, `"used"`) || !strings.Contains(wire, `"text":"Reset passed; usage unknown"`) {
		t.Fatal(wire)
	}
	if a.Windows[0].Text != "" || a.Windows[0].Used != 78 {
		t.Fatal("cache mutated")
	}
	a.Windows[0].Used = 0
	a.Windows[0].ResetsAt = now.Add(time.Hour).Format(time.RFC3339)
	got = a.at(now)
	wire = string(jsonx.Marshal(got.object()))
	if !strings.Contains(wire, `"used":0`) || got.Windows[0].Text != "" {
		t.Fatal(wire)
	}
}

func TestToriMachineOfflineRowsAreDated(t *testing.T) {
	now := time.Now()
	box := []Machine{{Name: "m", Label: "Machine", Up: true}}
	calls := 0
	failed := false
	src := Machines(func() ([]Machine, bool) { return box, true }, func(_, _ string, _ int) ([]byte, error) {
		calls++
		if failed {
			return nil, errors.New("synthetic")
		}
		return []byte(machineMark + "codex-login test-id\n" + machineMark + "codex " + strings.TrimSpace(limits(now, "codex", 78, 34, now.Add(time.Hour))) + "\n" + machineMark + "end\n"), nil
	})
	got, ok := src.Read(context.Background(), false)
	if !ok || len(got) != 1 || got[0].AsOf != "" || calls != 1 {
		t.Fatalf("initial %+v %v %d", got, ok, calls)
	}
	failed = true
	got, ok = src.Read(context.Background(), false)
	if !ok || len(got) != 1 || got[0].AsOf == "" || calls != 2 {
		t.Fatalf("failed %+v %v %d", got, ok, calls)
	}
	box[0].Up = false
	got, ok = src.Read(context.Background(), false)
	if !ok || len(got) != 1 || got[0].AsOf == "" || calls != 2 {
		t.Fatalf("offline %+v %v %d", got, ok, calls)
	}
}
