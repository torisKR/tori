# Tori room admission: scope and provenance

Historical evidence from the initial standalone phase follows. The actual
Alma-derived server has since been imported and compiled; see the current
[queue semantics and synthetic measurements](ROOM-QUEUE.md) for the later
integration and its limitations.

Upstream: [Alma, exact commit 4d1aee9d12f1e716472a132b5aed1176fd628243](https://github.com/yetone/alma/tree/4d1aee9d12f1e716472a132b5aed1176fd628243). The native Go backend already orchestrates rooms with per-bot hidden lane threads, debounced wakes, coalesced pending work, triage, a shared model-call pacer, cancellation, lane rotation, and fixed semaphore pools. Tori's first change is explicit immutable admission profiles instead of another bot engine.

## Files

- Standalone tested candidate: `internal/bots/room_admission.go`, `room_admission_test.go`.
- Upstream code borrowed: [room_lanes.go, fixed defaults lines 43–48](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/server-go/internal/bots/room_lanes.go#L43-L48) and [room semaphore lines 262–274](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/server-go/internal/bots/room_lanes.go#L262-L274). Exact full source SHA-256 6087c556a4e02c2dc4854d62ae273f36414595fa8f38c5cf2ee622e2029207b6, Git blob 9c7eb28a880881f4fabe2c57d832ed81ef9c4790. The source comments credit the Cumora bigBrainSem/triageSem concept. Preserve Alma MIT copyright notice and third-party notices as applicable.
- Modifications: validate profile, construct independent bounded channel pools, fix canceled acquire race (precheck/postcheck and return token), provide public idempotent release API, tests.
- Proposed future full Alma integration, **not included, built, or tested as a whole application**. The patch moves original cap constants/semaphore into the new file, adds a constructor choosing semaphores before callbacks, and reads `TORI_BOT_PROFILE` during Go server bot startup. Unset/balanced preserves 6/8, eco limits 2/2, focus 1/1. Standalone API rejects invalid values; proposed full server startup safely warns and picks focus on invalid configuration rather than restarting/crashing or silently granting default 6/8. No public integration claim until licensed full tree, actual build, and end-to-end tests.

Two pools are **independent** and limits are process-wide only when a single admission object is shared. Balanced (6/8) can admit 14 calls across both pools, eco 4, focus 2, not one combined maximum. Work queued outside the cap still occupies caller memory/goroutine stack; no queue-length cap in this change. Constructor starts no worker, timer, model call, socket, or process. Cancellation is checked before and after taking a token, not a guarantee that no cancellation can occur immediately after a successful return. Callers must propagate the same context and release each successful permit; the public callback is idempotent and concurrency-safe.

## Evidence

Go 1.26.0 linux/amd64, official archive SHA-256 aac1b08a0fb0c4e0a7c1555beb7b59180b05dfc5a3d62e40e9de90cd42f88235, verified against go.dev/dl metadata. Dependency-free standalone tests run with GOPROXY=off and GOTOOLCHAIN=local.
- Actual upstream semaphore RED: 251 of 512 already-canceled requests unexpectedly acquired a free slot. GREEN: zero accepted after the fix.
- Profile API tests first failed to compile because the API was absent; then all 6 top-level tests and subtests passed. Do not present this as an assertion RED for profile API.
- 18 synthetic worker requests per pool/profile, all finish; exact peak equal to each cap; independent pools; invalid profile rejection; queued waiter cancellation; repeated/idempotent release.
- go vet ./..., go test -race ./... -count=50, go test ./... -count=250 all succeeded for standalone.
- Full Alma server/desktop/mobile/real provider/ACP process-tree not built/tested here.
- Real CPU/RSS reduction on a user's computer is **not established**. Lower admission cap bounds concurrent calls at this particular gate, not process/child-process memory or runtime CPU. Actual lane creation currently occurs before the big semaphore; moving creation later, adding bounded queue, ensuring cancellation and process exit acknowledgement are separate measured features.

## Demand: public reproducible issues

- [Alma #805](https://github.com/yetone/alma/issues/805), open Dec 28: reported idle ACP reaper skipped helper-only sessions, 39 deferred sessions and 155 reported blockers, macOS attributed 42.39 GB. Attribution caveat in report: no pre-reboot per-process breakdown. Profile does NOT solve helper reaping; prioritize safe owner-verified process lifecycle separately.
- [Alma #267](https://github.com/yetone/alma/issues/267), open Dec 26: high refresh Linux UI CPU under load, separate desktop rendering issue.
- [Alma #442](https://github.com/yetone/alma/issues/442), open Dec 26: high GPU power and request for performance diagnosis. Not a scheduler fix.
- [Alma #515](https://github.com/yetone/alma/issues/515), open Dec 27: asks visibility of which bots are executing/thinking to enable intervention. Later expose queued/active admission state from actual scheduler and UI without polling.
- [Alma #525](https://github.com/yetone/alma/issues/525), open Dec 27: room conversational turn cap does not honor setting, goal-task completion messages can exhaust it. Separate behavior and possible silent drop risk.
- [Upstream postmortem 773](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/postmortem/773-the-bot-that-started-after-stop.md) describes existing STOP/timer races; preserve tests and avoid claiming semaphore cancellation eliminates late starts in all host paths.
