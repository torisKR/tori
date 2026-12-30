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

Next gates: review all remaining inherited app/server endpoints, plugin
installers/providers, notification and platform push integrations, process and
daemon ownership, OS credentials, runtime asset downloads, file paths/symlinks,
and mobile/debug signing; validate local networking and process lifetime in
isolated synthetic native builds. Release, store and public deployment remain
disabled until separately authorized and reviewed.
