# Independent Tori native packaging recipe (blocked)

**Source preview: no install file is produced.** This command is separate from
the inherited Alma packager, launcher and update hooks. It uses the independently
reviewed [stage identity](../stageidentity/identity.go) and
[partial native payload verifier](../payloadverify/README.md). No switch or
environment override enables a native build.

From the desktop-native module:

```sh
go run -mod=readonly ./packaging/tori/nativepack readiness
go run -mod=readonly ./packaging/tori/nativepack build \
  --target macos-arm64 --source-commit <exact-full-commit> \
  --version 0.1.0 --build-version 0.1.0-preview.g<exact-full-commit> \
  --output <new-private-CI-output-directory>
go test -mod=readonly ./packaging/tori/nativepack
```

Both commands above refuse before parsing flags, resolving paths, reading an
environment value or creating any output. The program exits 2; `go run`
normally reports a wrapper error and exits nonzero. Readiness does **not**
emit success JSON. This is also the intended entry point for the main-merge
native CD job, not permission to run native tools on a pull request.

Read-only inspection succeeds only for an **independently pinned, exact
partial inert payload** (currently Linux inspection of macOS ARM64 or Windows
x64 layout). Supply the reviewed receipt SHA-256s from an independent source,
not a digest freshly calculated from an untrusted file:

```sh
go run -mod=readonly ./packaging/tori/nativepack plan \
 --target macos-arm64 --version 0.1.0 \
 --build-version 0.1.0-preview.g<exact-full-commit> \
 --source-commit <exact-full-commit> \
 --payload-root <absolute-private-payload-directory> \
 --backend-receipt <absolute-stage-v2-receipt> \
 --backend-sha256 <independent-stage-v2-sha256> \
 --native-evidence <absolute-native-evidence> \
 --native-sha256 <independent-native-evidence-sha256>
```

The output is deterministic JSON with exact owned relative leaves, their
reviewed inert mode/size/hash, missing backend gates, and prospective literal
tool argv. It says `blocked-incomplete-native-recipe` with
`build_authorized:false`, `release_ready:false`, `output_created:false`.
No arbitrary output paths, script, installer destination, signing identities,
commands, flags, or external downloads are accepted by plan.

## Package targets and ownership

* macOS: build version names the immutable DMG, while the numeric version
  remains the bundle version. A future private native work root has exactly
  `payload/Tori.app` and an independently owned, initially empty `out/`.
  Verify the already signed bundle using the OS codesign tool; create an
  ordinary read-only UDZO DMG with hdiutil from the single exact Tori bundle
  (no legacy takeover, background assets, helper processes, Applications
  symlink, mounting or overwrite flag); then verify the DMG. A separately
  reviewed native adapter must preserve all signed bytes, executable modes,
  relevant native metadata, and independently verify the final Developer ID
  signature and notarization/staple as well as actual install/launch.
* Windows: proposed first safe install is side-by-side, into the exact
  Tori-only version directory under the approved per-user install root,
  `%LOCALAPPDATA%\Programs\TorisKR\Tori\versions\<build-version>`. A
  stable update would be a new signed version, never deletion or overwrite
  of existing Alma/Tori data. No automatic migration, registry, URL/service
  registration, app launching, shortcut replacement, uninstaller, or
  installer hooks are approved. The NSIS blueprint starts with an
  unconditional `!error` and contains only **commented explicit** private
  extraction directives (never wildcard/file recursion). It cannot install
  anything. A separately reviewed signed Windows broker must use trusted OS
  known-folder resolution and handle-relative fresh-directory operations,
  refuse directory/file reparse points, hardlinks, existing/aliased installs
  and unsafe ACLs, verify exact file digests and Authenticode, and prove
  update/rollback and data preservation. The actual NSIS script, broker,
  pinned NSIS/SignTool paths and native tool behavior remain unimplemented;
  the proposed compile argv has no shell, arbitrary defines or /D overwrite
  destination. WinGet is **not** installable from this draft.

The expected artifact filenames are
`Tori-<build-version>-macos-arm64.dmg` and
`Tori-<build-version>-windows-x64.exe`. A stable build version is exactly the
numeric version; immutable previews use `X.Y.Z-preview.g<full source SHA>`.
The app's native identity remains `com.toris.tori.native`. No npm install
or packaging is used.

## Bounded assembly and future native driver

The Linux-only private `assembleInert` prerequisite is **unhooked** and used
only by tests. It independently re-verifies the original partial payload,
requires a canonical existing owner-private disjoint scratch parent and an
absent `payload/` child, uses exclusive creation and explicit relative leaves,
checks source identities before/after each copy and the exact SHA-256/size,
then runs the existing independent verifier on both original and copy. All
copied files remain private **0600** and directories **0700**. Any failure
leaves a quarantined private partial output, never recursively deletes an
input or existing directory. It is not an app assembler: it only copies
synthetic inert fixture headers/text under test. Non-Linux assembly
unconditionally refuses. This scope assumes stable owner-controlled Linux
parents, not a malicious same-user ancestor/mount race or native reparse
attestation.

The separate `runAdmitted` is an unhooked production **orchestration
contract** with no production implementing admission verifier or executor.
Future admission must verify the actual full backend/native manifest,
complete dependency/worker/native closure, legal redistribution and held
assets, SBOM, platform-signed payload and native layout, exact source commit
and tree, independently approved toolchain, installer policy, signed
prebuild authorization, and a freshly allocated owned CI workspace. These
checks are *not* satisfied by digest-shaped fields, a partial report or a
successful test. The private interface has only test implementations.
It independently checks complete inventory/identity/required roles, logical
ownership, in-memory inventory and canonical fixed command/ownership plan
digests before preparation. Windows complete admission is bound to the
immutable per-version install root (unlike the inactive partial report's
base root); its logical operations remain disabled. The prepared workspace
must match the admitted allocation, manifest/inventory, source tree/commit,
target/version, native-layout, toolchain, payload-signature and exact NSIS
script review (empty on macOS), plus both fixed plan digests before any
tool invocation. Digest equality alone is not a proof of tool identity,
OS signature, installer ownership or actual reviewed execution. An
actual native adapter must retain and independently verify the private root
and payload at use time, pin executable tool binaries, prepare native modes
and metadata, verify signed content, and refuse output conflict. No
adapter resolves a tool path or executes external processes today. The
unhooked assembly is deliberately **not** reused as the full native driver.

An injected test driver proves only sequence, stop-on-first-failure,
admission/workspace/manifest identity checks and exact final artifact
receipt binding. Production must separately sign, notarize/verify platform
signatures and verify actual target install, update, runtime, and SBOM. It
cannot use this receipt's hash fields as OS proof. Final artifact signing and
the independent signed GitHub release manifest occur after creation and
verification, not circularly as a prerequisite to building the artifact.
The returned orchestration candidate remains `release_ready:false`. No
production trusted signer, private key, installer, uploaded artifact, or
native runtime validation is provided.

The proof is deliberately bounded to the current reviewed partial targets
and safe relative ASCII components, exact sorted unique paths, 50,000
members, 256MiB per leaf and 512MiB total. A future complete larger or
platform-specific inventory needs independent scope review. No alias,
legacy, arbitrary role, unsafe path, missing evidence, stale version,
duplicate ownership or positive readiness claims are silently normalized.

현재는 실제 DMG/EXE 생성이 차단되어 있습니다. 독립된 완전한 런타임과
플랫폼 서명, 설치·업데이트 검증을 모두 갖춘 뒤 같은 명령을 실제 CD에
연결해야 합니다. 기존 Alma 설치나 사용자 데이터, 서명 키에 접근하지
않습니다.
