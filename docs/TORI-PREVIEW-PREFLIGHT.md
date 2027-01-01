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

## Shared preview data-root selection

The desktop native, Go and Node preview entrypoints now select the same
platform-config `Tori` directory. On Linux that means an absolute
`XDG_CONFIG_HOME/Tori` or `~/.config/Tori`, not `XDG_DATA_HOME/Tori`. On macOS
and Windows the corresponding defaults are `~/Library/Application Support/Tori`
and `%APPDATA%\Tori`. Nonempty `TORI_DATA_DIR`, `ALMA_DATA_DIR`, and
`ALMA_USER_DATA_DIR` inputs must match that path exactly; explicit CLI flags
cannot override it. These legacy variable names remain only as internal
compatibility selectors for the checked root. Duplicate or conflicting
selectors are rejected or removed before forwarding. Existing directory
components are inspected; a symlink, non-directory, unsafe lexical component,
or non-private POSIX leaf is refused. Missing roots can be created with
private permissions by the selected startup path, then rechecked; an
existing improperly owned or permissive directory is not repaired. The
separate read-only `--tori-preview-preflight` diagnostic remains unchanged.

Native checks selected log files and their rotations before startup; these
are focused checks, and the three entrypoints do not protect the complete
contents of the selected root. POSIX ownership/mode and path checks do not
protect against filesystem changes after validation, mounted aliases, all
hardlinks or pre-main package initializers. Windows ACL and all reparse tags
have not been tested on real Windows; Node uses lstat/realpath checks that do
not expose every reparse type. No migration between the former Linux data
root and new config root is performed. Other inherited storage paths,
background cron execution, helpers, IPC and network behavior remain blockers.

The source-preview sidecar no longer selects inherited bundled backends,
including the Windows runtime relinker; the actual independent Tori bundled
resolver and complete stage are not enabled. Inherited web-bundle pruning,
shortcut/AUMID mutation and operating-system app-icon synchronization are
refused in preview mode. Scoped native preference helpers return no fallback
path when the checked root is unavailable rather than reaching older Alma
preferences or relative icon stamps. Native launch no longer prefetches raw
settings through the inherited direct SQL helper; its direct read/write
entrypoint refuses preview before database or Node helper access. Go help
and version output are local and do not start a child or create a data root.
Tests use synthetic files, extracted
leaf path helpers and source-order checks only. No native launch, installation,
credential store, registry, shortcut, or OS icon change was exercised.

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
- The source preview now refuses selected native secure-storage and
  remembered-host methods instead of reading or creating an OS credential,
  importing the original Electron key, or falling back to a temporary pairing
  file. Native startup no longer prewarms these keys or detects the inherited
  credential service. The desktop child environment and direct Go/Node
  entrypoints discard the selected original-app secure-store key variables
  rather than trusting an instance marker. The marker is not authentication.
- In preview mode the selected Go and Node storage methods deny encryption,
  decryption and credential mutation (including with an ambient key), with
  empty or redacted credential reads where required for boot. This avoids
  keyless reversible/plain credential fallback in those methods, not all
  direct database or file access. The selected provider, MCP OAuth and
  subscription credential methods are intentionally unavailable. Configured
  model listing returns an empty data list without consulting stored providers
  or the plugin model registry. Non-preview
  library behavior remains outside the source-preview guarantee.
- The Node startup path also skips automatic email runners, model capability
  and gateway refresh, AIHubMix catalog and bundled MCP registration/client
  initialization, and the selected Telegram, Discord, Feishu/Lark, Weixin,
  Raft, heartbeat and team synchronization startup paths. Local team table
  initialization remains separate. In source preview the Go command checks
  the effective database before accepting HTTP or constructing the server,
  the Go migration path checks before write access, and Node independently
  checks before its writable database constructor. The selected protected
  tables are `providers`, `providers_new`, `mcp_oauth_tokens`,
  `mcp_oauth_tokens_new` and `secrets`: populated tables or unsupported
  schema objects are refused, without selecting credential values. Existing
  protected-table triggers, unsafe final file entries, or orphan sidecars are
  refused. Fresh and supported empty databases can be prepared; the two Go
  inherited raw-copy paths recheck under a write lock and skip copying
  credentials in preview. Go will not hand a rejected or incomplete preview
  schema off to Node. These scoped checks do not
  reserve the path against concurrent mutation or cover all credential
  stores, file aliases or application settings. Selected Go boot paths
  for the separate webhook listener, model catalogs, gateway limits, plugin
  updates, email runners, MCP, computer use and messaging bridges are gated,
  as are selected settings-change callbacks and team membership watchers.
  The Go and Node HTTP guards also deny the direct Dingtalk, Discord, Raft,
  Telegram and Lark namespaces (the latter two are reserved aliases). This
  does not deny all generic chat, group, channel or internal bridge routes.
  Remaining provider, tool and scheduler paths still require review. No live
  network, OS credential backend, real account, actual user database, full
  application launch, or installer was tested. No
  credential-bearing runtime is approved, and no real credentials should be
  entered. Other WebSocket/IPC, bridge, raw SQL, file, package initialization
  and environment paths are still unverified.

## Remaining gates before a runnable preview

| Remaining path or capability | Required evidence before executing the real app |
| --- | --- |
| Desktop startup, package initialization and filesystem identity | A dedicated fresh, canonical owner-controlled directory and synthetic HOME/XDG paths; no user mounts, legacy database or settings; no unsafe aliases, symlinks or inherited paths; test actual import initialization inside a constrained process. |
| OS credentials | Selected preview keychain, remembered-host and direct credential storage operations now deny instead of falling back to plaintext. Verify actual OS secure-store isolation in constrained macOS/Windows/Linux processes; review residual raw SQL, file/settings, provider, plugin, OAuth and other in-process routes. Establish an independent Tori-owned durable secure store before restoring any credential feature. Never enter real credentials. |
| Shell / helpers / executable selection | Login-shell prewarm and the arbitrary `TORI_SERVER_CMD` / legacy Electron helper override are now denied in source preview. Other Node selection, inherited PATH/environment and helper entrypoints still need early validation and an allowlist of known, hashed executables. No real shell/profile, agent socket, or arbitrary command override. |
| Old config, hooks, tasks, plugins and MCP | Other Go config helpers still refer to `~/.config/alma`; remaining boot paths may start messaging, webhook and skill integrations or watch Herdr. Node module imports and plugin activation initiated outside the guarded boot chain can still execute other callbacks; explicit hooks and other plugin entrypoints are not comprehensively disabled. Each side effect needs a scoped synthetic substitute or a deny-by-default guard. |
| Egress and IPC | The Go backend and other unreviewed startup or explicit paths can still prewarm catalogs or use providers; local route deny lists do not provide a network firewall or authorization boundary. Use a private process identity/mount namespace and verified no-egress or specifically isolated loopback networking, private IPC/display, no host credential sockets, and no live service/provider connections. |
| Functional verification and resource claims | Only after the isolation gates pass, launch the actual app against empty synthetic state, check clean process ownership, bounded shutdown and a real first window. Measure idle and active CPU/RSS on equivalent workloads. Linux checks cannot validate macOS, Windows, mobile, or production packaging. |

A private synthetic preview is not transferable to a normal user's machine by
setting an environment variable. A read-only preflight cannot reserve a path,
lock the whole filesystem, validate a credential, or guarantee the process will
remain isolated. Packaging, signing, remote infrastructure, and deployment
remain out of scope of this phase. Keep the upstream MIT license and applicable
third-party notices intact; do not restore held assets or fetch unreviewed
binary or protected media material to make an entrypoint run.
