# Tori child handoff: synthetic same-instance evidence only

The exact Tori source-preview gates are still closed. The desktop resolver
cannot select a runnable backend; Go's serve gate and child target provider
return static errors before DB/listener setup; Node's source entrypoint
refuses serve before the dynamic server graph. Do not replace any of these
with an environment flag, a receipt's own assertion, a health response or
this test proof.

## Evidence versus permission

| Condition | Evidence so far | Missing production proof |
|---|---|---|
| Stage files | Independent exact source/build receipts and static hash/size/path checks; split Node compile only | Complete native/dependency closure, actual target executable identity and immutable stage ownership |
| Child identity | Existing health instance marker correlates a response, not a PID. The fixture below uses actual process + inherited socket + one-time HMAC | Real native process-handle policy, immutable executable/script before exec, same-generation Go/Node startup, no inherited ambient credentials |
| DB | Separate fresh ordinary80-review bootstrap and cooperative lease, incomplete marker denied | Full owned schema including real vector capability or reviewed all-path disabled mode; actual scoped writer/search gates and retained cross-language DB ownership throughout boot |
| Runtime | Syntax/static compiler proof plus isolated component fixtures | Actual target linked ABI/native runtime and sandboxed end-to-end boot, stable shutdown/no legacy access |
| Distribution | Signed-manifest/asset contract and held packaging guards | Actual platform installers, ownership, signing/notarization, final smoke and approved published artifacts |

## Actual synthetic child handoff fixture

The private `torichildlaunch` protocol helper opens no process or socket and
never grants launch permission. Its isolated opt-in Linux test starts only
a pinned official Node 24.24.0 executable with the exact reviewed synthetic
script. No environment discovery, app entrypoint, provider, native addon,
user-data path, package manager or public network is used.

The Go parent binds a real IPv4 loopback listener before spawning the exact
child, passes the listening socket as inherited FD 3, and closes the
parent's descriptor copies only after successful start. There is no
find-free-port/close/rebind gap. The parent supplies a per-session random
HMAC key and launch nonce once over inherited stdin, not argv, environment
or HTTP. The fixture verifies its actual PID/parent PID, listener address and
port, own script and reviewed synthetic-stage digest. A bounded ready MAC
binds the exact synthetic source/stage/version/target, parent and child PIDs,
port and launch nonce. On its own listener, the child accepts one fresh
public challenge and returns a second domain-separated MAC. The parent
checks the exact frame with its retained process handle before and after
the request. Malformed challenge and replay are refused. Closing only
the parent stdin pipe causes watchdog EOF and verified child exit.

The HMAC key is synthetic ephemeral session material; it is not a signing
key, credential, installer permission, proof of arbitrary code behavior, or
a substitute for independently approved source/filesystem ownership.
Observing an authenticated fixture proves possession of the private pipe
material and control of the inherited listening socket in this test, not
hostile same-user process/mount/ptrace resistance, a real production PID
reuse guarantee or an app deployment. The private path-to-exec check still
has TOCTOU limitations. No macOS/Windows inherited handle implementation or
native OS test is supplied. Future production integration must bind the
same real DB lease, executable/stage ownership, exact target identity and
verified child lifecycle in one reviewed supervisor generation; immutable
pending metadata alone cannot open either entrypoint.

The ordinary stdlib Go tests use no process. The actual synthetic Node test
is intentionally opt-in and fails if the exact reviewed host Node binary is
not supplied, rather than using PATH or claiming a skipped runtime proof.

    cd server-go
    go test -mod=readonly ./internal/torichildlaunch
    TORI_TEST_NODE=/absolute/reviewed/node go test -mod=readonly -tags tori_pipe_fixture ./internal/torichildlaunch -run '^TestPipeProofActualSyntheticNodeHandoff$'

The second command is Linux x64 only and checks the reviewed Node executable
SHA-256 before spawning; no production readiness follows from it.
