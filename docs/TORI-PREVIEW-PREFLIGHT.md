# Native source preview: read-only preflight, not a launcher

Tori retains the actual Alma-derived desktop and backend code. This phase is
preparation for a future isolated GUI experiment, not a packaged application,
a sandbox, or approval to start the full runtime. The previously verified
standalone demo remains the offline entrypoint. See
[the source-preview boundary](../TORI_SOURCE_PREVIEW.md) and
[the pinned source migration](ALMA-APP-IMPORT.md).

## What is being checked

The native main function recognizes the exclusive option
`--tori-preview-preflight ABS_EMPTY_DIR` before its normal startup body. The
option takes exactly one explicit directory and no other argument visible to
`main`, not a launch plan or an environment file. This does not attest to the
original process arguments; for example, MyGo package initialization can
remove its open-at-login argument before `main` starts. Its Linux
implementation checks an absolute, lexically canonical path:
all opened components must be directories without symbolic-link traversal;
the opened final directory must belong to the effective user, have mode 0700,
and contain no entries. The checker refuses inherited Alma/Tori overrides and
unsafe path/argument forms; it fails closed on unsupported operating systems.
The check additionally rejects the environment-reported home and its
ancestors, plus path components named `alma` or `.alma` (case-insensitive).
These lexical checks neither discover every possible old data directory nor
prove that HOME accurately identifies the account’s real home.

It does not make, populate, delete, or repair the directory, start the server,
request a single-instance lock, or continue into the GUI. A completed passing
check exits 0; a denied or malformed request exits 2. The diagnostic omits
paths, environment values and discovered filenames. Directory metadata and the
presence of entries are read, not file contents. The result only describes the
opened directory at the time of the check. It is not an authorization credential
or a guarantee against a later rename, mount, path change, or race.

The older `--self-test` modes (including dev, update and Windows application
identity options) are refused: the inherited implementation was not an
isolation mechanism. It could use externally specified data/report paths and
start a child server. Do not use an old executable to bypass this guard.

For now, validate the preflight through the focused, pure named-file Go tests
in `desktop-native` on Linux with the pinned Go 1.27.3 toolchain and an already
populated cache, using fresh synthetic test directories:

```sh
GOTOOLCHAIN=local GOPROXY=off go test -mod=readonly -count=1 \
  preview_preflight.go preview_preflight_linux.go \
  preview_preflight_test.go preview_preflight_linux_test.go
```

These files do not import the application. The full desktop
binary includes package initializers which run **before** `main`; the source
check cannot attest to those initializers, and native/Go/Node application
executables have not been launched for this phase. Do not run the desktop binary
(even with the preflight option), server, or inherited self-test on a real
user's home or account. A test of the checker is not a test of GUI execution.

## Narrow startup changes in this phase

- The Go preview prevents the inherited leads/legion migration from reading and
  renaming old Alma configuration, and no longer lets the inherited `ALMA_USER_DATA_DIR` or
  `ALMA_DATA_DIR` override the leads/legion path calculation in source
  preview. An explicit server data directory takes precedence, followed by
  `TORI_DATA_DIR` and the platform default. The path calculation is not
  confinement, and callers such as the idle lead lookup without a server
  data-directory parameter can still reach the default Tori location; do
  not run with real data or home paths.
- The Go preview skips automatic app-ready file hook planning/execution and
  the old hook-file startup probe. The Node startup likewise suppresses the
  inherited file hook initialization, startup plugin discovery/activation, and
  app-ready dispatch in source preview, including the path where the Go-side
  hook gate would leave plugin callbacks to Node. The plugin-boot settled
  notification remains so Go waiters are not left pending. Non-preview behavior
  remains separate; these are scoped guards, not global hook or plugin sandboxing.

- Native source preview skips the inherited login-shell PATH lookup at its
  prewarm, merge and direct lookup entrypoints. A pending ordinary prewarm
  is canceled/discarded rather than taken by a preview backend start.
  Native main refuses inherited `ELECTRON_RUN_AS_NODE` and nonempty
  `TORI_SERVER_CMD` before normal startup setup; direct preview backend starts
  refuse these inputs before resolving an executable. These changes are
  exercised with synthetic sentinel/process fixtures and source-order tests,
  not a real login profile, app launch, Node helper or user credential.
  Other inherited executable-selection, direct helper, PATH and environment
  paths are still unreviewed; this is not an execution sandbox.

- Native desktop no longer automatically imports Alma's remembered pairing
  links or invokes the historical migration's safeStorage unsealer; the
  original source parser is retained for synthetic tests. Native preview
  refuses the managed background daemon settings and direct handoff methods
  before controller status, credential, configuration, install or uninstall
  callbacks. The desktop log path no longer implicitly falls back to Alma's
  directory or automatically moves/removes historical Herdr log files.
  Preview ignores the old `ALMA_DATA_DIR` override in this log-path selector,
  and an empty data root cannot become a relative zoom preference path.
  These source guards and synthetic callbacks do not establish safe
  ownership of `TORI_DATA_DIR`, other preference roots, existing native
  remembered-host storage, or OS credential access. The preview marker is
  established at startup, not a supported live mode switch.

## Selected credential and startup boundaries

- Before routing, the Go preview HTTP wrapper and the Node preview middleware
  deny both reads and mutations for these path families: `/api/secrets`,
  `/api/providers`, `/api/mcp-servers`, `/api/settings`, `/api/data/import`,
  `/api/data/export`, `/api/email`, `/api/weixin`, `/api/webhooks`,
  `/api/remote-hosts`, `/api/herdr/accounts`, `/api/feishu`, and `/api/plugins`.
  The prefix checks include descendants. Existing preview denials remain in
  place. The settings WebSocket handshake is also denied on `/ws/settings`;
  its legacy resync carries raw stored settings. Go's source-preview transport
  is unconditional; the Node boundary applies when `TORI_SOURCE_PREVIEW=1`. The new restrictions intentionally
  disable ordinary provider/account, settings and plugin configuration along
  with their credential-bearing features until a reviewed, authenticated,
  redacted API can be provided. They are not a substitute for authentication.
- The Go server's entrypoint refuses inherited SSH askpass invocation markers
  before dispatch, no longer invoking the legacy helper that could dial an
  inherited address and return a password. The native desktop no longer
  registers the inherited automatic launch profiling and SIGUSR2 heap-dump
  hooks; normal read-only CPU/memory observations are not the same thing as
  profiling writes. These scoped changes do not attest to other package
  initializers, inherited process environment or all helper paths.
- The HTTP denial is not a credential-storage redesign. A direct in-process
  store call, other startup or tool/provider execution, other WebSocket/IPC
  paths or the Go/Node bridge may still reach credentials or use existing configuration.
  OS keychain access is still unverified; keyless storage can fall back to
  reversible/plain encodings, and existing provider key and OAuth persistence
  must be reviewed separately. Do not enter real credentials or launch against
  real data. The tests use synthetic handlers and source inspection, not live
  accounts, network calls, actual SSH prompts or actual profile dumps.

## Remaining gates before a runnable preview

| Remaining path or capability | Required evidence before executing the real app |
| --- | --- |
| Desktop startup, package initialization and filesystem identity | A dedicated fresh, canonical owner-controlled directory and synthetic HOME/XDG paths; no user mounts, legacy database or settings; no unsafe aliases, symlinks or inherited paths; test actual import initialization inside a constrained process. |
| OS credentials | `SafeStorageEnv` can still call the system credential store. First deny access or replace it with synthetic keys and prove that no system keychain, Secret Service, or existing credential store can be read or modified. A missing key must not trigger plaintext secret storage. The existing native remembered-host sealer and server credential/provider storage still need validation. Never enter real credentials. |
| Shell / helpers / executable selection | Login-shell prewarm and the arbitrary `TORI_SERVER_CMD` / legacy Electron helper override are now denied in source preview. Other Node selection, inherited PATH/environment and helper entrypoints still need early validation and an allowlist of known, hashed executables. No real shell/profile, agent socket, or arbitrary command override. |
| Old config, hooks, tasks, plugins and MCP | Other Go config helpers still refer to `~/.config/alma`; boot may initialize mail, MCP and skills or watch Herdr. Node module imports and plugin activation initiated outside the guarded boot chain can still execute other callbacks; explicit hooks and other plugin entrypoints are not comprehensively disabled. Each side effect needs a scoped synthetic substitute or a deny-by-default guard. |
| Egress and IPC | Backend run can prewarm model catalogs and other providers; local route deny lists do not provide a network firewall or authorization boundary. Use a private process identity/mount namespace and verified no-egress or specifically isolated loopback networking, private IPC/display, no host credential sockets, and no live service/provider connections. |
| Functional verification and resource claims | Only after the isolation gates pass, launch the actual app against empty synthetic state, check clean process ownership, bounded shutdown and a real first window. Measure idle and active CPU/RSS on equivalent workloads. Linux checks cannot validate macOS, Windows, mobile, or production packaging. |

A private synthetic preview is not transferable to a normal user's machine by
setting an environment variable. A read-only preflight cannot reserve a path,
lock the whole filesystem, validate a credential, or guarantee the process will
remain isolated. Packaging, signing, remote infrastructure, and deployment
remain out of scope of this phase. Keep the upstream MIT license and applicable
third-party notices intact; do not restore held assets or fetch unreviewed
binary or protected media material to make an entrypoint run.
