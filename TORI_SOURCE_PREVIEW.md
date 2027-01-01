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
The sidecar does not attach to or reap a previously started service. It starts
its own backend on the selected loopback port or fails on a port conflict, and
matches a per-launch health identity; this marker is not an authorization token.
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
overrides and symlink paths are not fully isolated. A new canonical synthetic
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

Next gates: review all remaining inherited app/server endpoints, plugin
installers/providers, notification and platform push integrations, process and
daemon ownership, OS credentials, runtime asset downloads, file paths/symlinks,
and mobile/debug signing; validate local networking and process lifetime in
isolated synthetic native builds. Release, store and public deployment remain
disabled until separately authorized and reviewed.

Distribution planning does not lift this boundary. The packager's explicit
web-only mode rejects mixed legacy packaging, signing and release flags before
dispatch; this is not a sandbox or approval to run an inherited web build.
The [offline distribution draft](docs/TORI-DISTRIBUTION-DRAFT.md) and
[release CD plan](docs/TORI-RELEASE-CD.md) require independently reviewed native
artifacts and separate publication approval before GitHub Releases, Homebrew
or WinGet distribution can be enabled. No executable installer or publication
workflow is provided by those documents.
