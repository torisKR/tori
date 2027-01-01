# Tori desktop distribution · GitHub Releases → Homebrew / WinGet

**Automatic source qualification is implemented; native publication remains
blocked.** This is the continuous delivery path for the actual Tori desktop
application, not another CLI or a working installer. No verified installable
Tori binary release or installation command has been established. See the
[source-preview boundary](../TORI_SOURCE_PREVIEW.md),
[native preview gates](TORI-PREVIEW-PREFLIGHT.md), and
[offline distribution draft tool](TORI-DISTRIBUTION-DRAFT.md).
The implemented automatic stage checks source evidence only; it creates no
installer, update manifest, tag, release or attestation.

**현재 단계 / Current stage:** 검증된 설치 파일이 있을 때만 매니페스트 초안을
생성합니다. GitHub Releases, Homebrew, WinGet의 실제 배포 및 설치는 각각 검증과
승인이 필요합니다. 공개 설치가 가능한 상태처럼 광고하지 않습니다.

## Implemented: exact main CI → source qualification, not publication

The repository workflow
[`.github/workflows/tori-main-release-coordination.yml`](../.github/workflows/tori-main-release-coordination.yml)
runs a test-only job on ordinary pull requests targeting main. That job
checks out the exact PR head, uses only `contents: read`, and runs synthetic
receipt tests without an API token, signing credentials, artifact/cache transfer
or live qualification. The separate qualification job is activated by
`workflow_run` when the **Source verification** workflow completes, once this
workflow exists on the default branch. It accepts only a successful main push from this repository, not a pull request
or fork. It checks out the trusted default-branch workflow revision using the
pinned checkout action, not an arbitrary upstream run payload or artifact.
The source run SHA, actual checked-out SHA and workflow SHA must agree.

With only `contents: read` and `actions: read`, the stage independently reads
GitHub's current main ref, the named workflow identity, the exact source run
and attempt-specific jobs. It requires the exact three existing source jobs,
every previously required step and every named step in the checked-out source
workflow to be completed successfully. A changed main ref, changed attempt,
missing, skipped, mismatched or failed step fails closed; main and the run
attempt are checked again immediately before reporting qualification. No
upstream artifacts, cache, mutable branch input, signing credentials or
publication permissions are used. It runs lightweight synthetic receipt
tests, not another heavyweight native compile. The PR check does not prove
live activation; the automatic qualification must be observed on an eligible
main push after merge.

The resulting Actions job summary and structured status state
`source-ci-qualified-publication-blocked`, `release_ready: false` and
`deployment_artifacts_created: 0`. A failed qualification is `blocked`.
This is the automatic first link after an eligible main merge, not a release
job succeeded message. It does not automatically assign a stable version or
create installers. The separate
[manual native release preflight](../.github/workflows/tori-native-release-preflight.yml)
still requires an existing exact stable tag/version and retains its
intentional native-release HOLD. The automatic coordination stage reuses its
source CI receipt checks but never invokes or bypasses its stable-tag intent
or final native-release denial.

Future native CD will need a separately reviewed target-native candidate
build and protected promotion implementation. A release-eligible merge must
have an explicit, unique, monotonically increasing **committed** application
version with matching native/package metadata; a GitHub run number or a
filename alone is not a release version. Recheck the actual main commit,
release/tag existence and exact final byte receipts at promotion time, even
if an earlier source qualification passed. Never overwrite a published
version or old installer. A successful previous run is not a promotion
credential. The future updater must use only independently reviewed Tori
identities and versioned signed release metadata, with verified architecture,
signature and digest, no inherited Alma updater feed or insecure fallback.
Homebrew and WinGet must consume the same final verified bytes; npm is not
a desktop app installation path. No package-manager publication or app update
is enabled by this source stage.

Do not assume a release created with the ordinary workflow token causes a
separate downstream release event workflow to run. Future separately
authorized promotion needs verified same-release evidence in the reviewed
pipeline or explicit authorized dispatch, not a broad token workaround.

Official GitHub references:
- [workflow_run event and its security boundary](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_run)
- [REST workflow run receipts](https://docs.github.com/en/rest/actions/workflow-runs)
- [attempt-specific workflow jobs](https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt)
- [workflow token event behavior](https://docs.github.com/en/actions/how-tos/writing-workflows/choosing-when-your-workflow-runs/triggering-a-workflow#triggering-a-workflow-from-a-workflow)

## Why distribution is not enabled yet

Native CI in `.github/workflows/check.yml` tests selected Linux code and
cross-compiles desktop source for macOS ARM64 and Windows x64 on Linux. This
is a compile-only gate, not a native build, installer, security check or
certification, and the executables are not uploaded as artifacts. `desktop-native/cmd/almapack/main.go` deliberately rejects native
package, signing and release operation in source preview. Keep the preview
boundary fail-closed. The exclusive web-only mode rejects conflicting legacy
flags before any retained release/signing dispatch. This is only a command-mode
boundary; the inherited web build and its output replacement still require
separate filesystem/runtime review before use.

The inherited packer still has Alma product naming, URL schemes, an original
update feed, vendor downloads, and installer takeover logic. Source preview
now refuses that bundled backend path. An isolated [blocked identity draft](../desktop-native/packaging/tori/README.md) specifies future Tori-only app and
installation identifiers, metadata and reserved names. Its NSIS include is
intentionally non-compilable; it creates neither a stage nor a package. In particular,
the source desktop metadata uses `com.toris.tori.native`, while the inherited
generated packaging metadata is not aligned with that identity. Do not run
or reuse it as a Tori release pipeline. A build must not install over Alma,
migrate its data, use upstream deployment or telemetry credentials, or fetch
held assets. Reconcile the full artifact identity (including helpers, running
processes, file associations, installer/update/uninstall entries, and Tori's
own data directory) through independent review. Maintain the source notices,
license and positive/held import checks, and review bundled dependency rights.

## One release, one version, one byte identity

Plan one stable application version `X.Y.Z`, one exact reviewed 40-character
source commit on the protected main branch, and one GitHub release tag
`vX.Y.Z` for that version. Match the installed application's version and
identity with actual metadata; a filename is not evidence. Proposed asset
names (matching the draft tool):

| Target | Asset | Acceptance |
| --- | --- | --- |
| macOS Apple Silicon | `Tori-X.Y.Z-macos-arm64.dmg` | Real arm64 bundle, signature, notarization and install tests |
| macOS Intel (only when supported) | `Tori-X.Y.Z-macos-x86_64.dmg` | Independent actual Intel build and tests |
| Windows x64 | `Tori-X.Y.Z-windows-x64.exe` | Actual Tori-only signed installer and install tests |
| Windows Arm64 (only when supported) | `Tori-X.Y.Z-windows-arm64.exe` | Independent actual Arm64 installer and tests |

No universal package or unsupported architecture is implied. Advertise only
the target set that completes its platform checks.
The release contents, source/version, byte size and SHA-256 of every **final**
asset (after all signing/stapling), and a digest-bound independent test receipt
must agree. Record build workflow/run/attempt, OS, architecture, pinned
toolchain, dependency inventory and reviewer evidence. Attest the actual final
assets; do not reuse an attestation for an unsigned precursor or a transport ZIP.

The future public URLs are pinned to the repository and exact tag:

`https://github.com/torisKR/tori/releases/download/vX.Y.Z/<asset-name>`

Never use a moving latest/head URL, replace a file under an existing published
version, derive an expected digest from unreviewed downloaded bytes, or skip
checksum validation. A SHA-256 equality check does not prove safety, signing,
or provenance.

## Staged CD gates (release publication not implemented)

The [private Go backend component](TORI-GO-COMPONENT.md) is an initial
compile-only source-readiness check. Its separately verified static stage
contains the actual Go server and manifest, explicitly lacks Node runtime,
server, worker and native dependency roles, and is never uploaded. It does not
advance to candidate installer, native test, signing or publication gates.

| Stage | Required before progressing |
| --- | --- |
| **0 — Source readiness** | Review remaining startup/credential/egress/plugin isolation, packaging configuration, updater and uninstall boundaries, dependencies/licenses and Tori identity. Reproduce safe synthetic startup, clean shutdown and expected first window without real home/accounts. Maintain the existing disabled release boundary until this dedicated implementation succeeds. |
| **1 — Select release intent** | Later, explicitly request the reviewed stable version and exact protected-main commit; confirm its full existing CI is successful, including all required jobs/steps for that SHA. Fail on missing, skipped, cancelled, stale, or mismatched evidence. Use reviewed workflow revision, pin actions/dependencies, and exclude untrusted PR code from privileged workflow runs. |
| **2 — Build candidates** | On separately isolated platform-native runners, build advertised architectures from the exact commit (never a default branch after verification). Establish architecture and bundle/installer identity from contents, not names. Verify provenance and that inputs are approved. Keep build results in authorized private staging, not GitHub Releases. Public repository Actions artifacts and logs are not a private staging area; do not upload unreviewed executables, logs containing secrets or private workspace data there. |
| **3 — Sign and test final candidates** | Use only approved Toris-owned signing identities in an explicitly approved protected environment. Check final package signatures, notarization where applicable, and test the signed bytes on disposable native hosts: clean install, launch with synthetic empty data, quit, same-version reinstall, upgrade from the previous supported Tori build, uninstall, no old Alma interference or data deletion, and no unexpected external connections. Test every declared architecture/OS and its actual minimum OS. |
| **4 — Assemble release evidence** | Calculate independent final byte digests and sizes, verify exact source/run provenance and platform reports, and independently review each artifact. Generate the offline draft (see linked guide); validate the cask and WinGet manifests against official tooling on native machines. Do not treat a locally asserted review JSON or generator success as evidence of signing, official validation, or publication readiness. |
| **5 — Draft then publish one release** | Stop for explicit owner approval of the exact version, source, target matrix and final byte digests. Only a separately reviewed publication workflow may create the tag and draft release, attach the verified assets, digest/inventory records, release notes, and attestations. Independently re-check every draft asset before publishing. No manager manifests should expose the draft as an installable release. |
| **6 — Promote package managers** | After publication, verify the immutable release and downloaded asset bytes (including expected repository, commit, tag and digest), then obtain any required approval before creating/updating the tap and WinGet submission. Verify package-manager acceptance plus actual download, install and update at the public exact version. A missing or rejected manager submission is pending, not complete. |

Future publication workflow design: initially use an explicit manual dispatch
on protected source, separate from automatic source qualification. Never
publish on pull-request events or CI success alone. Default token privileges to read-only; separate the
native build, signing, provenance and publication jobs. Only the reviewed
provenance job needs `id-token: write` / `attestations: write` plus source
read; only the approved publication job needs release write access. Protect
signing and publication with distinct required-review environments, prevention of
self-approval where configured, restricted refs and serialized version-specific
promotion. Verify environment policy and actual required reviewer protection
before approval or secret access. Environments alone are not a host sandbox.
Do not enable a fallback to unsigned assets, skipped gates, automatic tag
replacement, or provider/credential reuse.

For macOS, verify recursive code signatures with the configured Toris Developer
ID, scrutinize notarization logs and validate a stapled ticket and Gatekeeper
assessment of the actual distribution. For Windows, verify the signed installer
and nested executable identity, correct user-scope install and uninstall
registration, authenticode signer and timestamp, and real silent install/upgrade
behavior before asserting those switches in manifests. No Gatekeeper, SmartScreen,
signature or quarantine bypass. No live production account, existing user
keychain, or real workspace is needed for a synthetic acceptance test.

## GitHub Releases is the single download source

After owner approval, configure and independently verify GitHub immutable
releases for this repository; it is not assumed enabled. The release draft
must contain every intended asset before it becomes immutable. Record an
artifact provenance attestation from the exact reviewed workflow that actually
produced the final signed bytes. If signing occurs elsewhere, review the real
chain separately; do not label a downloaded/rewrapped artifact as produced
from source by the attestation job. Public repository attestations are public
metadata, so obtain the corresponding publication approval before emitting them.
GitHub release attestations bind the immutable release's tag, source commit
and assets; independently verify those bindings as well as the per-asset
build attestation, signer, certificate/notarization evidence and hashes.
Neither kind of attestation replaces the native runtime/license/security gates.

Future verification in an explicitly reviewed repository checkout, **only
once an actual approved release exists** (placeholders are not release
identifiers):

```sh
gh release verify RELEASE_TAG
gh release verify-asset RELEASE_TAG VERIFIED_LOCAL_ARTIFACT
gh attestation verify VERIFIED_LOCAL_ARTIFACT --repo torisKR/tori
```

Use a current trusted GitHub CLI, and check the verified attestation's exact
reviewed source SHA, workflow and repository identity against the prior
release record. Do not publish because a command merely accepts the repository
name. GitHub's generated source ZIP/tarball is not the signed app installer.

## Package manager promotion

- Homebrew: future tap `torisKR/homebrew-tori`, cask
  `Casks/toriskr-tori.rb`; use the exact versioned GitHub release URL and
  final per-architecture SHA-256, the independently verified minimum macOS
  requirement and `app "Tori.app"`. Restrict unsupported architectures, use
  declarative install only and preserve user data on ordinary uninstall.
  Test online audit and install/upgrade before announcing availability.
  Future command: `brew install --cask toriskr/tori/toriskr-tori`
  (not available now). Prefer fully-qualified single-cask trust; do not disable
  tap trust or platform security.
- WinGet: proposed ID `TorisKR.Tori`; generate version, installer and locale
  manifests with the same GitHub release version, URL and final installer SHA.
  Validate against the current official schema and WinGet tooling; submit to
  the community repository only after approved real installer evidence and
  separate authorization. Test public source discovery and exact installed
  identity. Future command: `winget install --id TorisKR.Tori --exact --source winget`
  (not available now).

Update all manager definitions from the same published immutable release
metadata, not from a new build. Do not claim `brew` or `winget` distribution
until their real install paths are usable. A security or compatibility
problem requires a newly reviewed release/version; do not silently overwrite
published files or force users to disable checks.

## Official references

- [GitHub immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases)
  and [verify release integrity](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/verify-release-integrity).
- [GitHub deployment protection and environment approvals](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments),
  [artifact attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations),
  and [secure-use reference](https://docs.github.com/en/actions/reference/security/secure-use).
- [Apple packaging](https://developer.apple.com/documentation/xcode/packaging-mac-software-for-distribution)
  and [notarization](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).
- [Homebrew Cask Cookbook](https://docs.brew.sh/Cask-Cookbook),
  [Tap Trust](https://docs.brew.sh/Tap-Trust) and
  [Acceptable Casks](https://docs.brew.sh/Acceptable-Casks).
- [WinGet manifests](https://learn.microsoft.com/en-us/windows/package-manager/package/manifest)
  and [package repository submission](https://learn.microsoft.com/en-us/windows/package-manager/package/repository).
