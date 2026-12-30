# Room queue and deferred lane allocation

The room API distinguishes `queuedBotIds` (a contended shared thinking
permit, including HELD re-admission) from `thinkingBotIds`. The two lists
are disjoint. The queue is sorted by bot ID, not a promised FIFO position.
Triage, pacer, rate-limit backoff and debounce are not counted as queued.
Desktop shows the member names and count from the last successful room
read, with no extra periodic polling, timer, spinner or control. Existing
room-change refreshes are reused; short waits can be coalesced and failed
reads can leave a stale last-known display. The Android and iOS clients
already decode the field but this change does not add mobile queue UI.

Hidden lane lookup, creation and rotation are deferred until the thinking
permit and pacer admit the work. Canceling a wait before admission avoids
creating or rotating a lane. A detached runner that was removed during an
in-flight creation is not registered and does not start a model. The prior
physical orphan possibility if a host creates despite cancellation is not
reclaimed here: a replacement may own that lane, so there is no new
permanent deletion path. Queue notifications are advisory: a transient
coalesced worker per changed room sends snapshots over the existing
transport policy without delaying permit acquisition. They have no global
worker-count bound, delivery guarantee, new write deadline or extra
periodic check; a non-cooperative host can retain its worker. The existing
refresh fanout can still add work.

## Reproducible synthetic observation (Linux)

From `server-go/` with the pinned Go 1.26.0 toolchain and downloaded,
verified dependencies, run the opt-in real Orchestrator fake-host tests:

```sh
GOTOOLCHAIN=local GOPROXY=off GOMAXPROCS=2 go test -mod=readonly -p 2 -tags tori_admission_bench ./internal/bots -run '^TestToriAdmission(Perf|RotationPerf)Independent$' -count=1 -v
```

They use synthetic SQLite, in-memory fake lane records and inert fake
turns, not the application, real persistent chat lanes or provider calls.
Each scenario logs JSON metrics. For a same-workload comparison, copy the
two opt-in `room_admission_perf_independent_test.go` and
`room_admission_rotation_perf_independent_test.go` files into a separate
checkout of the exact baseline `83367d5a4c05d96f27a94c4b804df1e481279371`,
build the test binary there with the same tag and run the same individual
subtests in separate Linux processes. Do not mix the baseline and candidate
source or use an installed app's data. This is an observational harness;
no CPU or RSS threshold is asserted.

Five alternating processes per baseline/candidate scenario produced the
following structural counts under saturation (three bots per synthetic
room, eight extra waiting rooms). Legitimate starts and final admitted
work were the same in the two versions. The canceled case stops 24 waiting
bots before releasing the saturated pool.

| Profile | Hidden lane creations before release, old → new | Queued IDs, old → new | Canceled case final hidden lanes, old → new |
|---|---:|---:|---:|
| focus | 27 → 1 | 0 → 26 | 27 → 3 |
| eco | 27 → 2 | 0 → 25 | 27 → 3 |
| balanced | 30 → 6 | 0 → 24 | 30 → 6 |

If all work drains, the same lanes and turns are eventually created;
allocation has just been deferred. A separate rotation scenario shows
three synthetic existing long lanes preserved during a canceled wait and
rotated once only after a later admitted wake. These are structural counts
from a synthetic test host, not actual app memory savings. Test-process
CPU/RSS observations were mixed, with overlapping ranges and no demonstrated
reduction; whole-app CPU,
RSS, provider use, real lane database cost and native runtime remain unmeasured.

Related upstream request: [Alma #515](https://github.com/yetone/alma/issues/515)
asks for visibility into robot work; these queued/active indicators cover
only the admission-state part, not detailed thought/tool activity or new
interrupt controls. [Alma #805](https://github.com/yetone/alma/issues/805)
reports a different ACP helper-process problem, not solved by this change.
