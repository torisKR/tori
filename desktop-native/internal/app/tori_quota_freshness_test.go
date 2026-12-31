package app

import (
	"errors"
	"github.com/yetone/alma/desktop-native/internal/api"
	"testing"
	"time"
)

func TestToriQuotaFailureAndLateHostResponse(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	f := &quotaFrom{busy: true}
	other := &quotaFrom{busy: true}
	a := api.QuotaReply{Accounts: []api.QuotaAccount{{ID: "a"}}}
	b := api.QuotaReply{Accounts: []api.QuotaAccount{{ID: "b"}}}
	f.quotaComplete(a, false, nil, now, 0)
	other.quotaComplete(b, false, nil, now, 0)
	if f.cachedAt(now) || f.lastOK != now {
		t.Fatal("successful reply incorrectly stale")
	}
	f.quotaComplete(api.QuotaReply{}, false, errors.New("synthetic"), now.Add(time.Second), 0)
	if !f.cachedAt(now.Add(time.Second)) || f.lastOK != now || f.accounts[0].ID != "a" || other.accounts[0].ID != "b" {
		t.Fatal("failure erased freshness/provenance")
	}
	f.busy = true
	f.quotaDisconnect()
	f.quotaComplete(b, false, nil, now.Add(time.Minute), 0)
	if !f.disconnected || f.busy || f.accounts[0].ID != "a" {
		t.Fatal("late disconnected reply accepted")
	}
	f.disconnected = false
	f.quotaComplete(a, false, nil, now.Add(time.Minute), f.generation)
	if f.cachedAt(now.Add(time.Minute)) || !f.cachedAt(now.Add(4*time.Minute)) {
		t.Fatal("response freshness")
	}
}
