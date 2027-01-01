# Native Tori CD: exact-source preflight, then private native evidence

**Blocked native release / 설치 파일 배포는 아직 차단됨.** The source-preview
prerelease is not a desktop installer. Its generated GitHub source archives
do not contain a tested installable app. No Homebrew, WinGet or npm
installation is enabled by this change.

This extends the [distribution design](TORI-RELEASE-CD.md) with a read-only
manual workflow, [`tori-native-release-preflight.yml`](../.github/workflows/tori-native-release-preflight.yml). The
workflow is deliberately named **Native release preflight (blocked)**; it
cannot create a tag, upload a binary, sign, publish or deploy. It does not
pretend to build a native installer from incomplete components.

## Exact entrypoint

A future operator dispatches this workflow only from `torisKR/tori`'s main
branch, with three mandatory inputs:

| Input | Required |
| --- | --- |
| `release_tag` | An already existing stable tag `vX.Y.Z`, neither `v0.0.0` nor prerelease/dev; numeric components ≤ 65535 |
| `source_commit` | Full reviewed lowercase 40-character commit; equals the dispatch SHA and tag's peeled commit |
| `source_ci_run_id` | Explicit exact main-push `Source verification` run ID for that commit |

The workflow checks the local origin/main ancestry, clean checkout and
committed root `package.json` name/version, not a changed working-tree
version or latest tag. No implicit fallback to main tip after input
validation. `v0.1.0-preview` is refused; current root package
`0.1.0-dev` cannot be labeled a stable package simply by adding a tag.
Do not create or dispatch a new stable tag now to try the gate. The
current native path is intentionally unavailable.

After exact source selection, the workflow reruns the import inventory,
palette generator check and palette tests and generates the held source
metadata report. It requires the exact reviewed hold inventory: zero
original held blobs, zero unreviewed occupied held paths, and all 91
approved exceptions matching the pinned objects. A zero process exit
from the metadata report by itself is not clearance. This source-level
check does not establish that later build outputs lack held material.

The next step reads the selected source workflow run and its exact
attempt's job receipts via GitHub's read-only API. It requires the
explicit `check.yml` main-push run and the same commit/attempt on all three
source jobs. Every reported step must have succeeded; the set of current
explicitly named required steps must be present without duplication.
Adding or renaming required source steps must update the checked policy.
An explicit CI run is not proof of native runtime behavior, approval,
branch protection or future continued integrity. The workflow has no
remote write access, no checkout credential persistence and no signing
credentials. The API token is used only in the receipt-reading step.

Even after every check, `scripts/tori_release_gate.py final` exits 2 with
`release_ready: false`. There is no release permission or secret to
configure, no override flag, no way to substitute an operator JSON report,
no upload path or publish job. The hosted GitHub workflow and real API
response were not run by the offline tests. Local tests use synthetic Git
commits and synthetic receipt fixtures; they do not certify native bytes.

## Why packaging still cannot run

The current isolated Go builder
[`tori_stage_go.py`](../scripts/tori_stage_go.py) produces an actual Go
backend component from reviewed source, pinned toolchain and module cache.
Its verifier is intentionally an **incomplete** stage verifier. A directory
with `bin/tori-server` and a self-asserted manifest cannot supply the four
missing roles: Node runtime, Node server, Node workers, native
dependencies. The actual native, Go and Node executable entrypoints
refuse the unresolved two-sided backend stage; no environment variable
or instance ID should override these gates.

The following retained paths are not release entrypoints:

- `scripts/build-server.ts` writes a Node server and seven worker bundles;
  it still needs verified lockfile/offline dependency preparation,
  explicit external/native dependency inventory and per-target Node ABI
  evidence. Its `alma-version` banner is inherited metadata, not an
  independent Tori installed identity.
- `desktop-native/cmd/almapack/main.go` retains the old
  update-feed default `https://updates.alma.now/`; its preview command guard
  rejects native packaging, signing and release. The inherited stage,
  sign, publishing and Windows takeover paths are not safe alternatives.
- `desktop-native/mygo.json` declares `Tori` /
  `com.toris.tori.native`; the independent identity draft requires matching
  app payload, installer and installed identifiers. Its Windows NSIS
  identity include stops compilation unconditionally. The original Alma
  NSIS integration guard refuses a different product identity. Neither
  guard should be removed until a standalone implementation is reviewed.
- `tools/prepare_tori_distribution.py` checks supplied final file
  sizes, hashes, exact filenames/URLs, coarse file markers and consistent
  operator report fields. Every output is explicitly a blocked draft,
  not authenticated signing, provenance or release evidence.

## Required implementation order for a *real* native CD

These are executable acceptance requirements, not current actions or
available install commands.

1. **Independent complete backend stage.** Materialize reviewed source,
   no working-copy drift, using approved pinned toolchain, lockfile and
   dependency cache. Produce the actual Go server and a fixed Node runtime
   with server bundle, the reviewed enabled workers and target-native
   dependencies in a new private `tori-server` directory. Independently
   verify a complete versioned manifest: every role/path, type, platform,
   architecture, digest, byte count, dependency license and source
   inventory; exact allowed members only, no path aliases/reparse
   points, missing roles, unexpected executable or held asset. Review
   both backend process entrypoints and native resolver before enabling
   any actual launch. Demonstrate idle shutdown and a same-instance Go
   room/bot operation plus an actual Node-backed operation and worker on
   an isolated synthetic host, including correct failure when Node is
   absent. Keep the existing deny until this works.

2. **Native target matrix, separately built on each native host.** Start
   with macOS arm64 and Windows x64. Add macOS x86_64/Windows arm64 only
   if independent native tests and build support exist. Do not substitute
   Linux cross-compiles for native host evidence. Build Tori-only
   `Tori.app` + DMG or user-scope `Tori.exe` + independent NSIS installer
   from the verified stage; use only the new Tori identity, no original
   feed/signer/config/credential migration, app association, service,
   registry or uninstall takeover. Pin reviewed source, toolchain,
   builder, dependencies and runner image. Validate actual bundle
   identifier, executable architecture and installed version rather
   than filename. Audit build-produced components for held assets,
   third-party licenses, SBOM and unknown binaries.

3. **Isolated install, sign and launch.** Use restricted native disposable
   hosts with synthetic home/config, no mounted user credentials,
   no user keychain or external provider connections, controlled IPC
   and network policy. Test the final signed bytes: expected first
   window, no unexpected egress, same-instance backend operation,
   clean shutdown, process ownership and bounded resources, clean
   install, reinstall, upgrade from supported previous version,
   uninstall preserving existing Tori data and existing Alma install.
   Use exclusively approved Toris-owned signing identities under
   separate protected review environment. Require recursive macOS
   signature verification, approved Developer ID, notarization,
   stapled ticket and Gatekeeper assessment; require Windows signed
   installer/payload Authenticode signer, trusted timestamp,
   independent silent/user-scope install and uninstall tests. Fail if
   any target lacks a passing native minimum-OS check or signed-byte
   test. Never disable OS security checks to obtain a passing result.

4. **Bind every final byte.** Preserve the complete private stage
   inventory, native test records, toolchain and dependency evidence,
   signer verification results and SBOM. Independently review one
   target-specific final artifact per approved target, hashed only
   after signing/stapling: `Tori-X.Y.Z-macos-arm64.dmg`,
   `Tori-X.Y.Z-windows-x64.exe`, optional independently supported
   architecture equivalents. Require an exact artifact manifest
   (names, size, SHA-256, installation identity, code/source SHA,
   version, tag, build workflow/run/attempt, native receipts and
   provenance IDs). Pin the expected manifest digest separately
   from the untrusted copy. Verify every receipt's authenticity and
   artifact binding, not merely booleans in uploaded JSON. Include
   a separately reviewed checksum file for exactly the final files.
   Reject extra, missing, duplicated, relocated or post-sign
   modified files, untrusted/different source workflow,
   unstable tag, and unexpected commit/target. Never use public
   Actions artifacts as private staging; only approved public
   evidence/bytes may be shared.

5. **Separate future publication workflow.** Only after successful
   implementation and independent review of all previous gates,
   verify protected-main/tag policy, immutable releases, exact
   final approval and tag/source immutability. A real native CD
   may then add isolated build, native verification and provenance
   jobs, read-only tokens by default and private transfer of
   approved evidence. Only the final reviewed release job should
   have `contents: write`, within a separately confirmed protected
   release environment, and require every prerequisite job
   genuinely succeeded. If artifact attestations are generated,
   use a separately authorized minimal `id-token: write` /
   `attestations: write` job tied to the actual production of the
   final signed bytes, not a rewrap or untrusted downloaded copy.
   Recheck the immutable version/tag and exact artifact bytes,
   create a reviewed draft and verify every attached artifact against
   independent expectations before publication. Never overwrite a
   previously published version or expose a draft to package-manager
   users. These privileged jobs are **not present**: adding one while
   the stage, signer, native receipts and transfer path remain
   unavailable would create a misleading/dormant promotion surface.

6. **Package managers consume, not rebuild.** Use only the one verified
   immutable GitHub Release's exact versioned URL and final SHA-256
   for Homebrew cask and WinGet manifests. Independently validate
   current official tooling/schema, actual catalog acceptance,
   downloaded bytes, installation, upgrade/uninstall. Namespace/tap
   availability and approval are independent checks. npm distribution
   is excluded for this desktop application.

Local offline test, requiring no network, credentials or native toolchain:

```sh
python3 -B -m unittest discover -s scripts -p test_tori_release_gate.py -v
```

This test exercises the real preflight CLI against a synthetic stable Git
checkout and synthetic matching receipts: source intent can pass, but
publication always exits 2. It separately tests prerelease rejection,
mismatched source/tag/CI, missing/skipped jobs and steps, held-source
inconsistency, and the workflow's read-only policy. It does not execute
GitHub Actions, download dependencies, install or start Tori.
