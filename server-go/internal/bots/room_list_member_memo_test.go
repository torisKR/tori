package bots

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3"
	ncdriver "github.com/ncruces/go-sqlite3/driver"
)

func toriRoomListFixture(tb testing.TB, shared bool) (*Orchestrator, *sql.DB, *int) {
	tb.Helper()
	dir := tb.TempDir()
	reads := new(int)
	db, err := ncdriver.Open(filepath.Join(dir, "rooms.db"), func(c *sqlite3.Conn) error {
		if err := c.Exec("PRAGMA foreign_keys=ON"); err != nil {
			return err
		}
		return c.Trace(sqlite3.TRACE_STMT, func(_ sqlite3.TraceEvent, _, q any) error {
			if s, ok := q.(string); ok && strings.Contains(s, "WHERE id = ? OR lower(slug) = lower(?)") {
				*reads++
			}
			return nil
		})
	})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		tb.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			tb.Fatal(err)
		}
	}
	exec("CREATE TABLE workspaces(id TEXT PRIMARY KEY)")
	exec("CREATE TABLE chat_threads(id TEXT PRIMARY KEY, title TEXT NOT NULL, metadata TEXT)")
	reg := NewRegistry(func() *sql.DB { return db }, dir)
	if _, err := reg.db(context.Background()); err != nil {
		tb.Fatal(err)
	}
	for i := range 90 {
		id := fmt.Sprintf("bot-%d", i)
		exec("INSERT INTO bots(id,slug,name,avatar,color,description,soul_path,enabled,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)", id, id, id, "f:star:calm", "", "description", "/fixture", i%2, "1", "1")
	}
	for r := range 9 {
		id := fmt.Sprintf("room-%d", r)
		exec("INSERT INTO chat_threads VALUES(?,?,?)", id, id, "{}")
		exec("INSERT INTO bot_rooms(thread_id,title,created_at,updated_at) VALUES(?,?,?,?)", id, id, "1", fmt.Sprint(r))
		for i := range 10 {
			b := i
			if !shared {
				b += r * 10
			}
			role := []string{"member", "reviewer", "bad-role"}[i%3]
			exec("INSERT INTO bot_room_members(room_thread_id,bot_id,role,joined_at) VALUES(?,?,?,?)", id, fmt.Sprintf("bot-%d", b), role, fmt.Sprint(i/3))
		}
	}
	*reads = 0
	return NewOrchestrator(reg), db, reads
}

func TestToriListRoomsResolvesRepeatedDisplayProfilesOnce(t *testing.T) {
	ctx := context.Background()
	o, db, reads := toriRoomListFixture(t, true)
	rooms, err := o.ListRooms(ctx)
	if err != nil || len(rooms) != 9 {
		t.Fatalf("rooms=%d err=%v", len(rooms), err)
	}
	if *reads != 10 {
		t.Errorf("exact GetBot profile SQL statements = %d, want 10 for 90 members with 10 distinct profiles", *reads)
	}
	for _, r := range rooms {
		want, err := o.GetRoom(ctx, r.ThreadID)
		if err != nil || want == nil || !reflect.DeepEqual(r, *want) {
			t.Fatalf("room changed relative to uncached GetRoom: %v err=%v", r.ThreadID, err)
		}
	}
	*rooms[0].Members[0].Avatar = "modified by caller"
	if *rooms[1].Members[0].Avatar != "f:star:calm" {
		t.Fatal("member avatar pointer aliases between rooms")
	}
	if _, err = db.Exec("UPDATE bots SET name='changed', enabled=0 WHERE id='bot-1'"); err != nil {
		t.Fatal(err)
	}
	*reads = 0
	rooms, err = o.ListRooms(ctx)
	if err != nil || len(rooms) != 9 || *reads != 10 {
		t.Fatalf("second request: %d rooms, %d reads, err=%v", len(rooms), *reads, err)
	}
	for _, r := range rooms {
		if r.Members[1].Name != "changed" || r.Members[1].Enabled {
			t.Fatalf("stale profile: %+v", r.Members[1])
		}
	}
}

func TestToriListRoomsDisjointAndMalformedProfiles(t *testing.T) {
	ctx := context.Background()
	o, _, reads := toriRoomListFixture(t, false)
	rooms, err := o.ListRooms(ctx)
	if err != nil || len(rooms) != 9 || *reads != 90 {
		t.Fatalf("disjoint: %d rooms, %d reads, err=%v", len(rooms), *reads, err)
	}
	o, db, reads := toriRoomListFixture(t, true)
	if _, err = db.Exec("UPDATE bots SET enabled='invalid' WHERE id='bot-0'"); err != nil {
		t.Fatal(err)
	}
	rooms, err = o.ListRooms(ctx)
	if err != nil || len(rooms) != 9 {
		t.Fatalf("bad profile: %d rooms, err=%v", len(rooms), err)
	}
	// A failed resolution is not cached and remains skipped, as GetRoom did.
	if *reads != 18 {
		t.Errorf("failed resolution must be retried for each room: reads=%d want 18", *reads)
	}
	for _, r := range rooms {
		if len(r.Members) != 9 {
			t.Fatalf("bad row not skipped: %d", len(r.Members))
		}
	}
}

func BenchmarkToriListRoomsShared(b *testing.B) {
	o, _, reads := toriRoomListFixture(b, true)
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if rooms, err := o.ListRooms(ctx); err != nil || len(rooms) != 9 {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(*reads)/float64(b.N), "profile-sql/op")
}

func TestToriListRoomsCancelledContextCannotUseCachedMember(t *testing.T) {
	o, _, reads := toriRoomListFixture(t, true)
	cache := map[string]BotRoomMemberView{"bot-1": {BotID: "bot-1", Name: "cached"}}
	if got, ok := o.roomMemberDisplay(context.Background(), "bot-1", cache); !ok || got.Name != "cached" || *reads != 0 {
		t.Fatalf("valid cache hit: %+v ok=%v reads=%d", got, ok, *reads)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, ok := o.roomMemberDisplay(ctx, "bot-1", cache); ok {
		t.Fatalf("cancelled context returned cached profile: %+v", got)
	}
}

func BenchmarkToriListRoomsDisjoint(b *testing.B) {
	o, _, reads := toriRoomListFixture(b, false)
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if rooms, err := o.ListRooms(ctx); err != nil || len(rooms) != 9 {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(*reads)/float64(b.N), "profile-sql/op")
}
