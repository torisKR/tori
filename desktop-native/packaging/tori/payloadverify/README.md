# Private native payload identity check (blocked)

This is the next **read-only prerequisite**, not a native package builder.
It reuses the independently reviewed [Tori stage identity](../README.md)
and the output of the existing [backend stage v2 verifier](../../../../docs/TORI-BACKEND-STAGE-V2.md).
It does not create a payload, sign, generate an installer, change modes,
launch an executable, connect to a provider, remove files, or publish.

## Exact evidence and layout

Call `payloadverify.Verify(Request{...})` on Linux with:

- the exact `stageidentity.New(target, stableVersion)` identity and externally
  reviewed full source commit;
- a separate, independently pinned SHA-256 of the **verified** stage-v2
  receipt bytes, and the path to that receipt;
- a separate, independently pinned SHA-256 of canonical JSON
  `NativeEvidence` bytes and its path;
- a disjoint explicit absolute private payload directory, never an existing
  installation or data directory.

This currently understands only the actual stage-v2 **partial** native
targets `macos-arm64` and `windows-x64`. Stage-v2 currently verifies only
the matching Go binary, official Node binary and Node LICENSE on these
targets, with Node server/workers, dependency closure and runtime missing.
It binds the exact status, target, stable version, commit, file paths, modes,
receipt hashes and all missing roles. An older `0.1.0-dev` or different-commit
stage cannot be relabeled a native release candidate. macOS x86_64/Windows
ARM64 and any future full backend receipt need explicit new reviewed
support; this verifier does not infer that evidence.

The exact inert leaf layout is:

| Role | macOS ARM64 | Windows x64 |
| --- | --- | --- |
| Desktop executable | `Tori.app/Contents/MacOS/Tori` | `Tori.exe` |
| Identity-only plist | `Tori.app/Contents/Info.plist` | none |
| Go backend | `Tori.app/Contents/Resources/tori-server/bin/tori-server` | `tori-server/bin/tori-server.exe` |
| Node runtime | `Tori.app/Contents/Resources/tori-server/bin/node` | `tori-server/bin/node.exe` |
| Node license | `Tori.app/Contents/Resources/tori-server/licenses/node/LICENSE` | `tori-server/licenses/node/LICENSE` |
| Source license | `Tori.app/Contents/Resources/LICENSE` | `LICENSE` |
| Third-party notices | `Tori.app/Contents/Resources/THIRD_PARTY_NOTICES.md` | `THIRD_PARTY_NOTICES.md` |
| SBOM | `Tori.app/Contents/Resources/SBOM.json` | `SBOM.json` |

`NativeEvidence` is the narrow Go struct in `plan.go`; encode with
`json.Marshal` (optional whitespace only). It requires schema 1,
`status:"private-inert-payload-inputs"`, `release_ready:false`, exact target,
version, commit and backend receipt digest. Its sorted `files` contain
**only** the desktop executable, identity plist (Mac), source license,
third-party notices and SBOM, with exact canonical paths, roles,
independently expected SHA-256, sizes and inert mode `0600`.
Backend rows are derived from the pinned stage-v2 receipt, never supplied
as new native-file claims. No arbitrary config/command fields are allowed.
A pinned SBOM must be a bounded nonempty JSON object; notice/license files
must be bounded nonempty UTF-8. This is **not** proof of completeness,
license compliance or SBOM contents.

`OwnershipPlan` must equal the derived exact list of all payload leaves,
in sorted order. Its install root and preserved data root are the symbolic
Tori-only values in `stageidentity`; macOS leaves strip the single
`Tori.app/` prefix, Windows leaves keep their relative paths. The proposed
uninstall ownership list is exactly those same relative leaves. Every
install/update/uninstall/remove flag is false. No absolute, legacy, data
root, recursive removal, unknown or adjacent-install operation is accepted
or performed.

## Verification boundary

The directory and receipt paths must be canonical, disjoint, owner
controlled and not linked, including each immediate containing directory
(owner-owned, not group/other-writable). The payload directories are `0700`, all leaves
and receipts `0600`, no symlinks, hardlinks, devices, case/extra aliases,
unexpected directories, executable modes, or unknown inventory. The
verifier reads only expected leaves, validates size/hash and bounded
target executable headers, checks the exact identity-only Mac plist
(no URL/update/helper configuration, extra/split key/value text or non-XML
layout whitespace), and compares input parent/root/file/directory
snapshots before/after. It assumes a stable owner-controlled Linux input;
it is not a hostile ancestor/same-user race, mount, Windows reparse-point or native
installer attestation.

The synthetic test fixtures use only tiny fabricated headers and ordinary
text, no real app/backend, package, media, signing state, user home or native
tools. Run from the desktop-native Go module:

```sh
go test -mod=readonly ./packaging/tori/payloadverify
```

A matching inventory reports `payload_verified:true` with
`status:"blocked-incomplete-payload"`. **Package-ready, runtime-verified and
release-ready remain false**. All backend missing gates remain listed.
External receipt authenticity, compiler/source provenance, actual native
desktop/backend/runtime and complete dependency closure, SBOM/license/held
asset rights, target signature/notarization, clean install/update/uninstall
ownership enforcement, and release approval remain unverified. The existing
source-preview packager and native release CD gates remain unchanged.
