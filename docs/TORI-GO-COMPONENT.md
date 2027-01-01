# Private Tori Go backend component stage

This is a **compile-only** path to one real component of Tori's backend, not
an installer or a replacement for the complete desktop app. Tori's Go server
owns bots/rooms, but relies on the Node child for other functions. A successful
Go build, or even a healthy Go process, cannot establish a complete Tori install.

## Inputs

The Linux host must already have an approved Git checkout of Tori, the **exact
approved commit** checked out, a separately approved regular Git executable and
a verified official Go distribution archive for that host. The Go distribution
is extracted into temporary private scratch, then its exact executable is used.
No checkout build scripts run. The supplied Go module cache must already have
the modules for that commit and requested target; prepare and verify that
cache separately from trusted dependency sources. The stage code never fetches
packages/toolchains, runs install scripts, or executes the backend.

Use explicit, absolute, canonical paths and independently recorded SHA-256
digests. Do not derive an approval merely by hashing an untrusted download.
The stage directory must not exist and must be outside the checkout and module
cache; its existing parent must be controlled by the build user and not writable
by other users. Run only against reviewed source/toolchain/cache inputs in a
trusted workspace, not concurrent hostile filesystem writers.

Example (shell variables are independently recorded inputs; never use
credential-bearing paths or upstream Alma installations):

```sh
python3 -B scripts/tori_stage_go.py \
  --source "$APPROVED_CHECKOUT" \
  --source-commit "$APPROVED_COMMIT" \
  --git "$APPROVED_GIT_BINARY" \
  --git-sha256 "$APPROVED_GIT_SHA256" \
  --go-archive "$APPROVED_GO_ARCHIVE" \
  --go-archive-sha256 "$APPROVED_GO_ARCHIVE_SHA256" \
  --module-cache "$VERIFIED_MODULE_CACHE" \
  --stage "$NEW_PRIVATE_STAGE" \
  --version 0.1.0-dev --target linux-x64
```

The approved commit's root package record must identify Tori and the exact
provided version. The builder verifies the approved Git commit and its root/
selected subtree objects, binds and hashes each tracked blob, and materializes
only the root package record and tracked `server-go/` subtree in scratch. Dirty
working-tree bytes and untracked files cannot affect the build. Source SHA-1
identities are Git's identity format; the source inventory and files are also
bound in the emitted build evidence.

The backend is compiled via the extracted Go toolchain with `CGO_ENABLED=0`,
`-mod=readonly`, `-trimpath`, `-buildvcs=false`, a private build cache, an empty
ambient PATH and a scrubbed environment. The temporary build home has Go
telemetry disabled, and compiler/list parallelism is capped at two (
`GOMAXPROCS=2`, `-p 2`). The selected dependency graph, pinned
`go.sum` checksums (including cached module ZIP/hash and Go module-file hashes),
the single expected local vendored module replacement, and `go mod verify`
are checked before and after the build. The output's header architecture and
static Go build-info are checked without launching it. The explicit compiler
version stamp is a build input, **not** an independently read version from the
binary (trimpath build-info omits linker flags).

## Outputs and limits

The stage contains only `bin/tori-server` (or `bin/tori-server.exe`) plus
`backend-manifest.json`, with precise byte size/SHA-256, commit, target, and
version declaration. Status is always **incomplete**, `release_ready: false`.
The stdout JSON is separate private build evidence. Preserve it independently
of the stage manifest. It is not a signed provenance attestation.

Supported target labels: `linux-x64`, `linux-arm64`, `macos-x86_64`,
`macos-arm64`, `windows-x64`, and `windows-arm64`. Cross-compiled binaries
are not native-platform smoke tests.

Missing components are the staged Node runtime, Node server, Node workers and
native dependencies. No existing Alma data migration, updater, installer,
signing, publication or account operations are performed. No inherited
resources, media assets, vendor installers or runtime handles are staged.
The file is not proof of a safe or usable backend: no app startup, no Go
bots/rooms interaction, no Node-backed operation on the same instance, no
native PTY/worker/ABI or device validation has been run. The offline stage
verifier must use an expected SHA obtained from the independently preserved
build evidence, not trust the digest in a manifest next to the candidate file.
