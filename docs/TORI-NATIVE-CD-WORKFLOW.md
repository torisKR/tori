# Native CD automatic trigger and release contract

**Current status: automatic source admission is implemented; native release is
blocked.** No installer or update feed is available from this workflow yet.

Every completed, successful `Source verification` push to the exact
`torisKR/tori` main branch (repository ID 1518362903) can trigger
[`Tori native release CD`](../.github/workflows/tori-native-cd.yml). Admission
checks the full source commit/tree, committed package version, exact original
CI run/attempt and required successful jobs, and the independently reviewed
held source inventory. Fork/PR receipts and stale main commits are refused.
Existing [manual native preflight](../.github/workflows/tori-native-release-preflight.yml)
is unchanged.

## Execution order

1. A Linux read-only admission runner checks source provenance. The existing
   hard native release gate must pass, then both the independent native pack
   recipe and release-manifest verifier must report reviewed production
   readiness. Today the hard gate refuses, and those readiness commands also
   refuse. The workflow records that fact without queuing native build jobs.
2. Only after admission, two target-native jobs would use the separately
   reviewed `desktop-native/packaging/tori/nativepack` recipe and independent
   installer verifier for macOS ARM64 and Windows x64. They must produce the
   actual signed installer and actual build, runtime, install, platform
   signature and SBOM evidence. The source preview does not implement these
   complete producers. A source ZIP, component executable, draft metadata,
   or a fake receipt is not a candidate. Artifact transfers are pinned actions
   restricted to the current CD run and attempt, not upstream workflow
   artifacts.
3. Only if both build jobs succeed does the promotion job obtain repository
   contents-write permission. It revalidates source, production readiness
   and every exact candidate independently. It refuses an existing release
   or draft instead of adopting/overwriting it, confirms the remote main
   and immutable exact tag, creates an empty draft, uploads the two real
   installers by draft ID, and checks exact API asset IDs, uploaded state,
   size, SHA-256 and versioned HTTPS URL. It requires a separately reviewed
   manifest signer and independent signature/intent verifier before uploading
   `tori-release-manifest.json`. It verifies exact draft contents and
   rechecks main and tag before publication, then verifies published metadata.
   There is no automatic overwrite, retry, tag movement, rollback deletion,
   or promotion of old attempts. A failed/uncertain mutation leaves its draft
   for human inspection; a subsequent run does not adopt it.

The promotion adapter's future CLI result states are intentionally stricter
than exit status: the native recipe must report exact allowed targets and
actual candidate production, and the verifier must attest independent
candidate, signer and published-verification readiness without claiming an
already-published release. Current unavailable commands emit a blocked result
or refuse; there is no production key, credentials setup, bypass flag,
installer/signing execution or updater trust activation here. These adapter
commands are a contract for **future reviewed implementations**, not evidence
that the current source preview can produce native installers.

## Version and update channel policy

- A committed development version such as `0.1.0-dev` makes a prospective
  per-commit **prerelease** tag `v0.1.0-preview.g<full-source-sha>`, not a
  stable release. Its installer name includes that exact full build version
  and target. The source CI run number is a signed release sequence.
- A committed numerical version `X.Y.Z` makes a stable tag `vX.Y.Z`. A
  pre-existing tag pointing elsewhere is refused, so each subsequent stable
  release requires a version bump. Stable is never inferred from a dev
  version, and the existing source-preview tag is not reused.
- The future official updater uses the separately verified signed manifest
  and exact versioned installer assets. No prior Alma update infrastructure,
  unversioned latest-asset URL, automatic installation or unsigned manifest
  is introduced by this workflow. Preview is an explicit update channel,
  never an implicit stable update.

The existing distribution-draft generator remains a separate offline,
stable-only metadata utility. It cannot make a candidate publishable and is
not invoked to fabricate native or install evidence. Only after a genuinely
verified stable release can independently reviewed Homebrew/WinGet metadata
be prepared using the same immutable installer names/sha256 values.
No npm distribution or package-manager submission occurs here.

## Offline verification

```sh
python3 -B -m unittest discover -s scripts -p test_tori_native_cd.py
python3 -B -m unittest discover -s scripts -p test_tori_release_gate.py
```

Tests run only small synthetic Git repositories, tiny inert bytes and a
fake in-memory release transport. Successful synthetic sequencing is not
proof of a production signature, install, actual GitHub deployment, or
native application launch.
