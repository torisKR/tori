# Tori signed release contract (not enabled)

**Current status: blocked.** This code verifies signed metadata and checks the
structure and exact bytes of a candidate. It does not publish, sign, download,
install, start or authenticate native binaries. There is no reviewed native
installer/evidence producer, complete native runtime, production Ed25519 public
key, Apple Developer ID/notarization or Windows Authenticode proof in the source
preview. All production CLI operations exit 2 before reading inputs. The
existing native release gate remains unchanged and blocked. An independently
reviewed implementation of the actual evidence producer/verifier and compiled-in
trust anchor is required before anyone may enable publication.

## Immutable identity

Only repository `torisKR/tori` (GitHub numeric ID `1518362903`), product `Tori`,
app ID `com.toris.tori.native`. Source commit and tree are exact nonzero
lowercase 40-hex Git identities. The release sequence is the positive official
main-source CI run number, not a local clock. The verified CI source run ID,
run attempt, build run ID and source tree are separately bound. Release/asset
IDs and run/sequence IDs are canonical decimal strings in 1..9007199254740991.

A stable release has numeric version `X.Y.Z` (each component 0..65535, no leading
zeros, not 0.0.0), equal build version, and exact tag `vX.Y.Z`. A preview has the
same numeric base plus immutable `-preview.g<full-source-commit>` build version
and tag `v<build-version>`; no floating tags, truncated commit, implicit channel
switch or reuse of versioned filenames. Preview source package may carry `-dev`.
Stable update requires strictly greater numeric base and release sequence. Preview
metadata ordering additionally requires a different source and a strictly newer
sequence with nondecreasing base; the first native update UI is stable-only.

Required installer targets are `macos-arm64` DMG and `windows-x64` EXE. Optional
`macos-x86_64` and `windows-arm64` need the same independent evidence. Filenames
are `Tori-<build-version>-<target>.<dmg|exe>`, size in 1..4 GiB, SHA256, platform
signature policy `apple-developer-id-notarized` or `windows-authenticode`. Merely
using an extension, magic bytes or a claimed signing string proves nothing.

## Before any tag, draft or assets exist

`Candidate` and `CandidateIntent` in `internal/torirelease/candidate.go` define
a pre-draft structural contract without invented release/asset IDs. The exact
candidate metadata fields are the signed payload's fields below except
`release_id` and the per-asset `asset_id` and `release_url`. The candidate intent
must come from separately authenticated official main/source CI and build runs.
The supplied artifact root must be an owner-controlled canonical absolute
path with exactly the installer files and one directory per listed target.
Its immediate parent, root, target directories, artifact and receipt files
must be owned by the effective user and not group/other-writable. Unsupported
host file ownership/change-time metadata fails closed.
Each target directory contains exactly these five digest-bound JSON binding
headers: `build.json`, `runtime-smoke.json`, `install-smoke.json`,
`platform-signature.json`, `sbom.json`. A binding header has exact fields:
`schema_version`, `kind` (matching basename), `repository_id`, `source_commit`,
`source_tree`, `source_ci_run_id`, `source_ci_run_attempt`, `build_run_id`,
`release_sequence`, `version`, `build_version`, `tag`, `channel`, `target`,
`artifact_sha256`, `artifact_size_bytes`, `proof_sha256`.

`VerifyCandidateStructure` verifies these identity and byte bindings, exact file
inventory, bounded owner-controlled regular single-link files, same-device
nonaliased inode identities, and before/read/after snapshots including mode,
owner, mtime and change-time for each file/directory and the parent/root. No
root aliases. The checks assume a stable owner-controlled input; they are not
a hostile ancestor/same-user race, mount or native installer attestation.
It performs no native execution or installer/signature
verification. `proof_sha256` refers to an independent proof transcript; the
reviewed producer and verifier for the transcript are intentionally absent.
Even a matching file and receipt set yields `native_producer_verified=false`,
`release_ready=false`. The tests use ordinary synthetic bytes, not installers.
A future actual producer must supply and independently validate the full native
artifact, OS-signature/notarization, clean runtime/install smoke, SBOM, and trusted
CI provenance. None can be replaced by a claimed Boolean or matching digest alone.

## Signed envelope after independently approved draft upload (future)

Manifest file `tori-release-manifest.json` has exact fields:

```
{"schema_version":1,"key_id":"<sha256(raw-32-byte-public-key)>",
 "payload":"<canonical-standard-padded-base64(raw-UTF8-JSON)>",
 "signature":"<canonical-standard-padded-base64(64-byte-ed25519-signature)>"}
```

Signature input is literal bytes `TORI-RELEASE-MANIFEST-V1` followed by a NUL,
followed by the decoded exact payload bytes (do not reserialize JSON). Envelope
and payload are separately bounded to 128 KiB; duplicate, unknown, missing or
case-folded keys, trailing values, noncanonical Base64 and invalid typed fields
are rejected. Production trust must be a reviewed independently generated compiled-in key
anchor, never an environment, manifest, file or command-line key. Reject
noncanonical Ed25519 encoded public-key coordinates and all pure low-order
points (including the identity, which could otherwise verify arbitrary messages
without a signer). This is not a full subgroup proof or substitute for
independently reviewed key provenance. Test keys are synthetic only.

Payload exact fields: `schema_version`, `repository`, `repository_id`,
`product_name`, `app_id`, `channel`, `version`, `build_version`, `tag`,
`release_sequence`, `source_commit`, `source_tree`, `source_ci_run_id`,
`source_ci_run_attempt`, `build_run_id`, `release_id`, `assets`. Each asset has
`target`, `role` (`native-installer`), `filename`, `size_bytes`, `sha256`,
`asset_id`, `release_url`, `platform_signing`, `evidence`. Evidence keys are
`build_sha256`, `runtime_smoke_sha256`, `install_smoke_sha256`,
`platform_signature_sha256`, `sbom_sha256`; exact nonzero lowercase 64-hex.
All URLs are exactly
`https://github.com/torisKR/tori/releases/download/<tag>/<filename>`.

`VerifyRelease` checks the envelope signature, independently obtained intent
(source version, main exact commit/tree, peeled tag commit, authoritative CI
run/attempt/sequence, build-run ID, assigned release ID and tag/channel), plus
independently obtained official GitHub release metadata. The normalized release
is `repository`, `repository_id`, `id`, `tag`, `peeled_commit`, `draft`,
`prerelease`, `assets`, where each uploaded asset is `id`, `name`, `size_bytes`,
`sha256` (normalized official `sha256:` digest), `state` (`uploaded`),
`download_url`. Exact installer asset IDs, bytes/digests and versioned URLs must
match; the separate manifest asset digest must match raw envelope bytes. Extra
or absent assets, duplicate IDs/names, wrong draft/prerelease/channel, wrong
repository/peeled tag or incomplete digest fail. Automatic GitHub source
archives are not release assets. The public updater must not accept drafts.

Redirect helper allows at most one exact own repository versioned GitHub release
URL to a recognized HTTPS GitHub release-asset CDN route scoped to repository ID
1518362903; all others fail closed, including external hosts, userinfo, ports,
fragments and follow-on redirects. Live CDN behavior is not verified. No
credentials/cookies should be forwarded. Artifact download must independently
verify exact bytes, signed hash and platform ownership/signing before any launch.

## Gate and tests

`go run -mod=readonly ./cmd/tori-release-verify readiness` emits all three
capability booleans (`candidate_verification_ready`, `manifest_signing_ready`,
`published_verification_ready`) false, `release_ready` false, and `status` blocked.
The compiled command exits 2 (Go run wraps nonzero exit). `verify-candidate`,
`verify-intent`, `sign-draft`, `verify-release`, and `verify-published` have no
current admitting path. Workflow must stop before tag/draft/assets/signing or
publication. This hard stop is independent of the old Python release gate.

Tests: `go test -mod=readonly ./internal/torirelease ./cmd/tori-release-verify`.
The signature positives use a deterministic in-memory test key; no real release
key is generated or loaded. Neither synthetic metadata nor the source preview
is an installer release.
