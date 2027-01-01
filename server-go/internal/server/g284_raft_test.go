package server

import (
	"reflect"
	"testing"

	"github.com/yetone/alma/server-go/internal/router"
)

// Old ownership switches cannot activate a removed SDK, Go bridge or wake
// the Node runtime; unrelated child options are left intact.
func TestG284RaftOwned(t *testing.T) {
	for _, preview := range []string{"", "0", "1"} {
		t.Setenv("TORI_SOURCE_PREVIEW", preview)
		for _, legacy := range []string{"", "1", "0"} {
			t.Setenv("ALMA_NODE_RAFT_BOT", legacy)
			t.Setenv("ALMA_GO_RAFT_OWNED", legacy)
			reg := router.New("")
			if got := raftChildEnv([]string{"A=1", "ALMA_GO_RAFT_OWNED=" + legacy,
				"ALMA_NODE_RAFT_BOT=" + legacy, "B=2"}, reg); !reflect.DeepEqual(got, []string{"A=1", "B=2"}) {
				t.Fatalf("ownership env leaked: %v", got)
			}
			if (&Server{}).raftGo() {
				t.Fatal("Raft ownership is unavailable in independent Tori")
			}
		}
	}
}
