# Private backend stage verifier (source preview)

This checker intentionally accepts **only an incomplete Go component stage**:
the standalone Go backend built from the Alma-derived server source, not an
installer, runnable bundle, or release. It uses standard-library static
inspection and never starts a process from the stage, runs its helper, follows
an inherited install path, changes app data, or talks to a service.

Pass the exact canonical absolute **private** stage root, target, candidate
version, approved source commit and **independently recorded** Go SHA-256 from
the corresponding build receipt:

```sh
go run ./packaging/tori/backendverify "$stage_root" linux-x64 \
  "$declared_version" "$approved_source_commit" "$go_sha256"
```

Run from `desktop-native` using your approved Go toolchain. Do not obtain the
expected digest by copying an untrusted manifest alongside the binary. A zero
exit means the partial stage matches the supplied evidence, not that install,
launch, sign, notarize, publish, or release is approved. Output remains
`status: incomplete`, `release_ready: false`, `runtime_verified: false` and
`embedded_version_verified: false`.

Supported target/header pairs are Linux amd64/arm64, macOS amd64/arm64 and
Windows amd64/arm64. Cross-compiled files are static evidence, not a claim of
native execution.

## Exact version-1 stage layout

The root contains only:

- `backend-manifest.json` (one exact schema object, no duplicate keys)
- `bin/tori-server` (`bin/tori-server.exe` for Windows)

The manifest binds a declared source commit and version, target, role
`go-backend`, exact path, size and SHA-256, and the four missing roles in
canonical order: `node-runtime`, `node-server`, `node-workers`,
`native-dependencies`. Every other entry, including an empty directory,
unexpected helper, fake readiness field, or attempted full stage, is rejected.

Static inspection checks the independently expected byte digest, header
format/architecture, Go build info for the expected inherited server module
and package, exe build mode, gc compiler, trimpath, CGO disabled, target OS and
arch, and reports the actual Go toolchain. Go's trimpath build info does
**not** retain the version-stamping linker flag. Declared version and source
commit are checked against inputs independently supplied by the trusted
builder; this is not a proof of the embedded runtime version or source
provenance against a malicious builder.

The checker requires an exclusively owned, stable private staging directory.
It refuses ordinary symlinks and exact path aliases, uses a directory-scoped
file handle, bounds the manifest/binary sizes, and on Linux/macOS requires
an effective-user-owned 0700 stage root and single-link regular files. Windows ACLs, all reparse tags/hardlinks,
bind-mount/path races, hostile binary parser input, signatures and executable
behavior are outside this static trust boundary.

## Gates for a later complete backend schema

Version 1 cannot be promoted to ready. A future independently reviewed schema
must bind each artifact to a stage-owned exact path/hash, without searching
PATH, prior Alma installs or development checkout markers. In addition to
the Go binary:

- Node runtime, its platform/architecture/ABI and distinct server bundle
  `lib/server.mjs`; actual package provenance and target-specific runtime
  dependencies must be reviewed.
- All supported Node workers must be declared explicitly:
  `messageScan.worker.js`, `embedding.worker.js`, `whisper.worker.js`,
  `jpegEncoder.worker.js`, `presentationCompiler.worker.js`,
  `presentationRenderer.worker.js`, `presentationMaterialExtractor.worker.js`.
  Unsupported capabilities must be explicit; missing or corrupt supported
  worker files cannot silently pass.
- Native modules and optional platform dependencies require in-stage ABI/load
  checks; the Darwin PTY spawn-helper executable mode must be validated.

A later isolated launch test must prove the expected reported version, a
Go-owned bots/rooms read, and one credential-free Node-owned operation through
the **same instance**. Add a negative scenario in which Node is unavailable
while Go health remains green; a healthy Go status alone must never satisfy
the backend readiness contract. Node syntax alone is also insufficient.
Native install/signing/launch tests and egress/data isolation review are
separate gates. None is claimed by this verifier.
