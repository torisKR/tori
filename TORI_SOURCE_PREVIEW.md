# Tori full-source preview identity and local runtime boundary

This is a source development snapshot, not a release or security certification.
The independent Tori desktop identity and default local port (23171) and data
folders do not target the original Alma account/app. Source module references
may still retain the upstream project path for build compatibility and attribution.
Do not migrate an installed Alma application, its settings, chat database,
keychain, credentials, remote clients, or signing account into this source.

The intended desktop/headless entrypoints force the Tori source-preview marker,
disable inherited native/server updater, telemetry, relay pairing, phone push
and selected external login/team routes, and refuse native packaging/signing.
The sidecar does not attach to or reap a previously started service. Actual
backend launch is now disabled until a complete independent Go-plus-Node stage
is verified. The historical per-launch health identity is a correlation marker,
not an authorization token or a substitute for validating both backend halves.
No tools are automatically granted permissive approval by a Tori entrypoint.

Scope: these changes are a source-level local preview boundary, NOT a full
egress firewall, process sandbox, access-control guarantee, privacy audit,
or completed native build. All source imports, builds and further integrations
must be verified before distributing a runnable binary. Existing third-party
provider and tool integration code must be reviewed before using real workspace
data or provider credentials. Do not test any live external service by default.
The separate standalone Tori demo and admission tests are the actual verified
offline entrypoint until the full application build and runtime are tested.

**Do not launch the actual native app, backend or inherited self-test against
a real user home.** Static review found inherited startup paths that can read
and migrate old `~/.config/alma` data, execute old hooks, access the OS
credential store, and prewarm external model catalogs. Arbitrary data-dir
overrides are now refused at the selected entrypoints, but nested paths and
concurrent filesystem changes are not fully isolated. A canonical synthetic
data root plus environment, process, IPC and network isolation must be proven
before executing the actual app. Merely setting the preview marker is not a
sufficient sandbox.

The first isolation phase has a [read-only preview preflight and scoped
startup guards](docs/TORI-PREVIEW-PREFLIGHT.md). It disables the inherited
legacy native self-test, selected old leads/legion migration, and automatic
Go and Node app-ready hook/plugin startup paths. It does not make the normal
launch safe, or attest to package initializers that run before native `main`.
Only the focused synthetic tests and compile gates are in scope here.

The HTTP preview also refuses selected credential-bearing API families before
request dispatch, including read access. This intentionally makes provider and
account configuration, settings, secret management, plugins/MCP configuration,
remote-host administration, credential-bearing import/export and selected
messaging integrations unavailable in the source preview. The legacy raw
settings WebSocket handshake is also denied. It is not a
redacted settings or account projection. The Go entrypoint no longer invokes
the inherited SSH password helper, and the desktop no longer automatically
registers the inherited launch/CPU/heap profiling hooks. These are additional
scoped denials, not authorization or evidence that the remaining startup,
local WebSocket/IPC, bridge, OS key storage, provider execution, or direct
store access is isolated. See the [specific limitations](docs/TORI-PREVIEW-PREFLIGHT.md).

A subsequent source-only step removes native secure-store startup prewarming
and refuses selected inherited keychain/mirror, remembered-host and server-side
credential storage paths. The source-preview child and direct server entry
must not receive the original secure-store keys. The selected Go and Node
storage methods do not fall back to reversible or plaintext credentials when
a key is missing, and the preview denies access even if a key is present.
Selected automatic Node email, provider catalog, capability and MCP
initializations are also suppressed. These restrictions deliberately make the
affected account, provider, OAuth, and persisted remote-host features
unavailable in the source preview; the configured model list is intentionally
empty while credential storage is disabled; a real credential-bearing workflow has not
been validated. No real keychain, account, full application runtime, installer,
or external service was exercised. Other storage, tool, background execution,
and network paths are still release blockers.

The preview now also checks the effective database before the Go public
listener or server construction, and again in the schema and Node writable
database entrypoints. Selected populated inherited credential tables and
interrupted copy remnants are refused using schema metadata and row-existence
queries, not credential values. Selected automatic messaging and catalog
startup paths are denied. This does not prove an arbitrary data directory,
concurrent database writers, other credentials or the remainder of runtime
startup are isolated. Do not use an existing user profile.

The selected native, Go and Node preview startup paths now agree on a single
platform-config `Tori` directory: `~/.config/Tori` (or the absolute
`XDG_CONFIG_HOME/Tori`) on Linux, `~/Library/Application Support/Tori` on macOS,
and `%APPDATA%\Tori` on Windows. An explicit data-dir flag or inherited
selector may only match that exact root; arbitrary paths and legacy-name
components are refused. Existing directory components are checked without
following symbolic links; the POSIX final directory must belong to the
effective user with mode 0700. Exact directory checks and selected native log
checks are snapshots, not protection from every reparse tag, bind mount,
hardlink, nested path, concurrent writer, or replacement race. No automatic
migration or permission repair is performed. Existing incompatible preview
roots are not moved. Do not point this source at an old profile.

Native preview startup no longer resolves the inherited bundled Alma backend,
repairs its runtime hard-link, prunes older bundle assets, rewrites inherited
Windows shortcut IDs, or synchronizes OS app icons. Source preview also refuses
the former PATH-selected Node/ancestor-marker development discovery, before
probing the backend port. A Node-only checkout or an incomplete Go component
stage cannot substitute for a verified Go-plus-Node backend. Several local
preference-path helpers no longer fall back to Alma
or a relative stamp path when the data root is unavailable. Native raw
settings prefetch and direct SQL settings access are disabled before database
or legacy helper access. Go informational commands do not spawn Node; direct
serve is refused before the data-root, credential database and listener.
The [private Go component stage](docs/TORI-GO-COMPONENT.md) builds actual
backend source without executing it; its independent verifier must report
`incomplete` and `release_ready=false`. The Node runtime, server bundle,
workers and native dependency inputs remain missing. None of these changes
authorizes a real launch. Historical helper, scheduler, plugin, raw
store, IPC, credential and egress paths still need review.

The Node entrypoint also refuses serve before root selection and dynamic server
import. Its known literal source graph no longer depends on intentionally held
voice/cloning modules: speech generation and related requests are explicitly
unavailable, with text replies preserved. This is not a built Node bundle;
third-party packages, computed imports, runtime ABI and workers still need
independent validation. Selected cron/heartbeat, automatic recovery,
legacy task/skill/plugin paths, notification/helper startup and Herdr shared
state construction are guarded in source preview. They are layered source
protections, not evidence of general egress or filesystem isolation.

Next gates: review all remaining inherited app/server endpoints, plugin
installers/providers, notification and platform push integrations, process and
daemon ownership, OS credentials, runtime asset downloads, file paths/symlinks,
and mobile/debug signing; validate local networking and process lifetime in
isolated synthetic native builds. Release, store and public deployment remain
disabled until separately authorized and reviewed.

Distribution planning does not lift this boundary. The packager's explicit
web-only mode rejects mixed legacy packaging, signing and release flags before
dispatch; this is not a sandbox or approval to run an inherited web build.
The retained macOS/Windows takeover and installer-hook configuration helpers
also refuse a Tori or ambiguous identifier before writing their legacy hooks.
This is a denial boundary, not a new independent installer. The separate
[blocked packaging identity draft](desktop-native/packaging/tori/README.md)
reserves Tori-only application, bundle and registry names, but it creates no
package or stage and cannot register a service, URL or installer.
The [offline distribution draft](docs/TORI-DISTRIBUTION-DRAFT.md) and
[release CD plan](docs/TORI-RELEASE-CD.md) require independently reviewed native
artifacts and separate publication approval before GitHub Releases, Homebrew
or WinGet distribution can be enabled. No executable installer or publication
workflow is provided by those documents.
