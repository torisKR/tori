package acpsession

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// All PIDs belong to a synthetic snapshot. Never launch, inspect, or signal
// any actual process. Each session has several fresh independent background
// roots, so the ReapIdle call must leave all sessions alive.
func indexedReapFixture(nSessions, nRows, nRoots int) (*Manager, time.Time, *int) {
	now := time.Unix(1700000000, 0)
	table := make([]ProcessInfo, 0, nRows)
	reads := new(int)
	m := &Manager{
		sessions: make(map[string]*Session, nSessions),
		d: ManagerDeps{
			Host:           Host{GOOS: "linux"},
			ListProcesses:  func() []ProcessInfo { *reads++; return table },
			Log:            func(string, ...any) {},
			Dispose:        func(*Session, bool) { panic("background session must not be disposed") },
			RemoveTurnFile: func(string) { panic("unexpected disposal") },
		},
	}
	for i := range nSessions {
		pid := 1000 + 100*i
		key := fmt.Sprintf("s%d:p", i)
		baseDone := make(chan struct{})
		close(baseDone)
		table = append(table,
			ProcessInfo{Pid: pid, Ppid: 1, Pgid: pid, Comm: "codex-acp"},
			ProcessInfo{Pid: pid + 1, Ppid: pid, Pgid: pid, Comm: "codex"},
		)
		for j := range nRoots {
			root := pid + 2 + 3*j
			table = append(table,
				ProcessInfo{Pid: root, Ppid: pid + 1, Pgid: root, Comm: "bash"},
				ProcessInfo{Pid: root + 1, Ppid: root, Pgid: root, Comm: "node"},
				ProcessInfo{Pid: root + 2, Ppid: root + 1, Pgid: root, Comm: "sleep"},
			)
		}
		m.sessions[key] = &Session{
			Key:             key,
			Agent:           &mgrAgent{pid: pid},
			CreatedAt:       now.Add(-2 * AcpIdleTTL),
			lastActiveAt:    now.Add(-2 * AcpIdleTTL),
			sessionBaseline: &baselineRead{done: baseDone, tree: map[int]bool{pid: true, pid + 1: true}},
		}
	}
	// Wide synthetic process table, including rows with distinct irrelevant
	// parents. Their count must not multiply by sessions or worker roots.
	for i := len(table); i < nRows; i++ {
		table = append(table, ProcessInfo{Pid: 100000 + i, Ppid: 200000 + i, Pgid: 1, Comm: "unrelated"})
	}
	return m, now, reads
}

func TestReapIdleSnapshotAllocationBudget(t *testing.T) {
	const nSessions, nRows, nRoots = 10, 4000, 4
	m, now, reads := indexedReapFixture(nSessions, nRows, nRoots)
	const runs = 3
	allocs := testing.AllocsPerRun(runs, func() {
		if got := m.ReapIdle(now); len(got) != 0 {
			t.Fatalf("background sessions reaped: %v", got)
		}
	})
	// Generous architecture-independent bound: approximately one full-table
	// set of child slices, plus ample room for per-subtree work and Go map
	// internals. The old repeated indexing allocates hundreds of thousands.
	if allocs > 2*nRows {
		t.Fatalf("reap allocated %.0f objects, want <= %d for one wide snapshot", allocs, 2*nRows)
	}
	if *reads != runs+1 || len(m.sessions) != nSessions {
		t.Fatalf("reads=%d sessions=%d; expected one snapshot per sweep and no disposals", *reads, len(m.sessions))
	}
}

func BenchmarkReapIdleWideSnapshot(b *testing.B) {
	for _, nSessions := range []int{1, 5, 10, 40} {
		for _, nRows := range []int{1000, 4000} {
			b.Run(fmt.Sprintf("sessions=%d/rows=%d", nSessions, nRows), func(b *testing.B) {
				m, now, _ := indexedReapFixture(nSessions, nRows, 4)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if got := m.ReapIdle(now); len(got) != 0 {
						b.Fatalf("unexpected reaped sessions: %v", got)
					}
				}
			})
		}
	}
}

// Duplicate process rows preserve their input order in BFS while the last
// row for each PID is the classification record. Self-parent rows and a
// reachable cycle must not cause an infinite traversal or duplicate roots.
func TestBackgroundProcessesSnapshotKeepsOrder(t *testing.T) {
	table := []ProcessInfo{
		{Pid: 1, Ppid: 1, Pgid: 1, Comm: "codex-acp"},
		{Pid: 2, Ppid: 1, Pgid: 1, Comm: "codex"},
		{Pid: 3, Ppid: 2, Pgid: 3, Comm: "bash"},
		{Pid: 4, Ppid: 3, Pgid: 3, Comm: "node"},
		{Pid: 5, Ppid: 2, Pgid: 1, Comm: "node"},
		{Pid: 3, Ppid: 4, Pgid: 3, Comm: "sh", CmdLine: "latest row"},
		{Pid: 7, Ppid: 4, Pgid: 3, Comm: "sleep"},
		{Pid: 5, Ppid: 2, Pgid: 5, Comm: "bash"},
		{Pid: 6, Ppid: 6, Pgid: 6, Comm: "bash"},
	}
	want := []ProcessInfo{
		{Pid: 3, Ppid: 4, Pgid: 3, Comm: "sh", CmdLine: "latest row"},
		{Pid: 5, Ppid: 2, Pgid: 5, Comm: "bash"},
	}
	if got := BackgroundProcesses("linux", 1, map[int]bool{1: true, 2: true, 4: true}, table); !reflect.DeepEqual(got, want) {
		t.Fatalf("roots = %+v; want %+v", got, want)
	}
}

func TestBackgroundProcessesSnapshotWindowsQueryOrder(t *testing.T) {
	table := []ProcessInfo{
		{Pid: 200, Ppid: 1, Comm: "codex-acp.exe"},
		{Pid: 301, Ppid: 200, Comm: "node.exe"},
		{Pid: 302, Ppid: 200, Comm: "node.exe"},
		{Pid: 303, Ppid: 302, Comm: "node.exe"},
		{Pid: 304, Ppid: 200, Comm: "node.exe", CmdLine: "node_repl"},
	}
	var queried []int
	got := backgroundProcessesWithCmdLine("windows", 200, map[int]bool{200: true}, table, func(pid int) string {
		queried = append(queried, pid)
		if pid == 301 {
			return "node_repl"
		}
		return "user-job"
	})
	if !reflect.DeepEqual(got, []ProcessInfo{{Pid: 302, Ppid: 200, Comm: "node.exe"}}) {
		t.Fatalf("roots = %+v", got)
	}
	if !reflect.DeepEqual(queried, []int{301, 302}) {
		t.Fatalf("queries = %v; want only unresolved, uncovered node rows in BFS order", queried)
	}
}
