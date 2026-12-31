# Tori desktop recorder tray polling

The desktop tray previously read both recorder status and a full rich
activity digest every ten seconds even when the tray icon was absent.
The digest can read up to 200 recent session rows, up to 500 of today's
session rows, per-session events and OCR excerpts; the tray discarded the
markdown and only needed its availability. Those request paths are
unchanged when the tray is present. A missing tray now makes no recorder
HTTP requests, an in-flight poll is retired when its tray is removed,
and a new tray requests fresh status on creation. Same-scope polls do
not overlap; obsolete responses do not change the current tray.

Activity recording is an explicit action. Its Start or Stop command is
bound to the observed tray, client, and status displayed by its menu.
Missing, null, malformed or failed status is not treated as stopped.
An unavailable status has a disabled action and localized label. A
stale Stop click cannot become Start, and a stale digest click cannot
query a replacement client. There are no new endpoints or remote
fallbacks. The existing visible-tray refresh interval is retained; no
claim is made that all idle timers are removed.

## Synthetic verification

The pinned Alma commit `4d1aee9d12f1e716472a132b5aed1176fd628243`
and Tori baseline `c9aea2272c93e4a7aa301b5af0286db0b273030b` contain
identical `menusTrayTicker` and `menusPollRecorder` implementations.
In an offline, isolated Go 1.26.0 fixture using those actual production
polling methods and API methods, a synthetic, in-process HTTP transport
observed the following:

| Six simulated ten-second turns | Before | Candidate |
| --- | ---: | ---: |
| Tray absent HTTP GETs | 12 | 0 |
| Tray present HTTP GETs | 12 | 12 |

An alternating synthetic request-path microbenchmark (three 250 ms runs
before and after, GOMAXPROCS=2, fixed status JSON and 64-line mock digest)
found 10,280 → 168 bytes allocated per hidden polling turn and 77 → 3
allocations per turn. These are allocations of the isolated test path,
**not** app retained memory, native CPU, RSS, latency or runtime
performance. The mock transport did not contact a service, open a GUI,
start a recorder, or use provider credentials. Timing varied on the
shared test host.

The scoped regression fixture passed 19 leaf scenarios, including
hidden/visible polling, stale observations and menu actions, malformed
status, cancellation, and one explicit mock Start followed by refresh;
30 repeated runs, vet and 10 race runs passed in the headless extracted
fixture. Native dispatch and dialogs were not exercised by that fixture.

The existing Linux production-file CI step includes
`menus_recorder_poll_test.go` and `menus_tray_test.go`, compiling the
actual platform-selected native Go files and these scoped tests without
launching the app or a real recording service. A local Go 1.27.3 run
selected 1,328 production files but was intentionally interrupted
before a test result to avoid contention with other native builds.
The actual production-file CI result and physical-device CPU/RSS,
window behavior, and recording checks are separate from this evidence.
