# Tori's ACP idle-sweep process index

The idle reaper already protected in-flight prompts and live background
workers. It now constructs a single lookup index for the process-table
snapshot from a sweep, instead of rebuilding the full process-table lookup
for each idle session and each discovered background root. The index is
discarded after the sweep; later sweeps always read a fresh snapshot.

The same process classification, traversal ordering, cancellation,
disposal, and session parking behavior remain. In particular, this is
**not** a fix for upstream Alma issue #805 (a separate helper
classification/ownership problem), and it does not kill additional
processes when trying to reclaim memory.

## Reproducible synthetic measurement

The benchmark calls the actual Go backend `Manager.ReapIdle` with synthetic
process rows, four independent background roots per session and many
unrelated, distinct parent IDs. All sessions must remain alive. It uses
in-memory fake process listing and panic-on-dispose callbacks, not real
agents, provider credentials, process inspection, or signals.

The before files in Tori commit
`c9aea2272c93e4a7aa301b5af0286db0b273030b` are byte-identical to the
respective files in the pinned Alma commit
`4d1aee9d12f1e716472a132b5aed1176fd628243`. Benchmarking the same fixture
and Go 1.26.0 toolchain on a Linux amd64 test host (GOMAXPROCS=2;
100 ms × 3 repeats) produced these medians for a synthetic 4,000-row table:

| Sessions | Before B/op | After B/op | Before allocs/op | After allocs/op |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 4,012,656 | 1,276,434 | 20,283 | 4,107 |
| 5 | 20,068,744 | 1,285,436 | 101,298 | 4,276 |
| 10 | 40,147,144 | 1,296,490 | 202,131 | 4,478 |
| 40 | 160,428,680 | 1,360,766 | 796,865 | 5,682 |

Independent alternating before/after runs (fixed 3 iterations × 5 rounds
on the same synthetic 10-session fixture) found
40,147,325 → 1,296,418 B/op (96.77% less allocation traffic) and
202,131 → 4,478 allocations/op. Timing was highly variable on the shared
host; this comparison does not establish a full-application speed,
CPU, RSS, retained heap, or macOS/Windows runtime improvement.

From `server-go`, after verifying the pinned Go dependencies in an isolated
environment without provider access:

```sh
GOMAXPROCS=2 GOPROXY=off go test ./internal/acpsession \
  -run '^$' -bench '^BenchmarkReapIdleWideSnapshot$' \
  -benchmem -benchtime=100ms -count=3
```

To reproduce the before result, use the same
`internal/acpsession/process_index_test.go` fixture in a separate checkout
of the identified Tori baseline and run the same benchmark (normal tests
are disabled by `-run '^$'`).

The allocation-budget regression failed before the change (202,116
allocations per sweep versus the generous 8,000-object bound), then passed
afterward. Other scoped tests protect duplicate/cyclic input order,
Windows node command-line lookup behavior, and the existing idle/active
session lifecycle. The broader package has two known missing held fixtures
(`TestProcessFullStreamGolden` and `TestG279c2fStartupText`); they are
explicitly listed in the reviewed import inventory and were not fetched.
