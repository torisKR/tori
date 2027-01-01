# Standalone Tori package identity draft

**Blocked source preview / 배포 차단 상태.** This is an offline, stdout-only
identity contract for future native packaging. It is neither a builder nor an
installer. It does not execute `almapack`, write stage files, launch an app,
touch user data or registry, register a URL or service, acquire signing
credentials, download assets, or publish.

Use the checked-in desktop-native Go module to inspect the draft:

```sh
# Run these only from desktop-native. They produce a JSON draft, not a build.
go run ./packaging/tori macos-arm64 0.1.0
go run ./packaging/tori windows-x64 0.1.0
go test ./packaging/tori
```

The other recognized *planning targets* are `macos-x86_64` and
`windows-arm64`. The version must be three numeric components, each at most
65535, without leading zeroes (except zero itself) and not `0.0.0`. This is a
conservative shared input constraint, not confirmation of platform-specific
version acceptance. Output is deterministic; no input paths, environment
overrides or packager flags are accepted. Target support, artifact bytes and
release availability are not implied.

## Proposed independent installed identity

| Contract | macOS | Windows |
| --- | --- | --- |
| Product / versioned artifact | Tori / `Tori-X.Y.Z-macos-<arch>.dmg` | Tori / `Tori-X.Y.Z-windows-<arch>.exe` |
| App identity | `com.toris.tori.native` | `com.toris.tori.native` (proposed AppUserModelID) |
| App files | `Tori.app/Contents/MacOS/Tori` | `Tori.exe` |
| Private backend directory in app stage | `Tori.app/Contents/Resources/tori-server` | `tori-server` |
| Proposed per-user destination | `~/Applications/Tori.app` | `%LOCALAPPDATA%\Programs\TorisKR\Tori` |
| Default app data root | `~/Library/Application Support/Tori` | `%APPDATA%\Tori` |
| Proposed package manager identifier | `toriskr-tori` (cask token) | `TorisKR.Tori` |
| Installer-owned registry | none | HKCU only; `Software\TorisKR\Tori`, `Software\Microsoft\Windows\CurrentVersion\Uninstall\TorisKR.Tori` |
| Uninstaller | ordinary app removal only | `Uninstall Tori.exe` (planned name) |

The identity test checks the product and app identifier against
`desktop-native/mygo.json`. The candidate artifact names agree with
`tools/prepare_tori_distribution.py`. The unique proposed URL scheme
`toriskr-tori` and Windows service name `TorisKRToriServer` are reserved in
the draft; neither is registered, and service installation remains disabled.
There is no update feed, legacy takeover, install or uninstall hook, or
configuration granting elevation. Preserving ordinary user data on uninstall
is a requirement, not a tested installer behavior.

The returned macOS plist is *identity metadata only*, not a complete app
bundle. It deliberately omits permissions, URL registrations, file associations,
helper identities, entitlements and minimum OS claims pending native review.
The proposed per-user macOS destination is not a tested Homebrew destination.
The Windows NSIS identity include begins with an unconditional
`!error` directive so consuming it cannot build an installer. It contains only
identity defines, no section, registry mutation, runtime command, file
operations or hooks.

## Remaining work before native installation

An initial [private Go backend component builder](../../../docs/TORI-GO-COMPONENT.md)
and [independent verifier](backendverify/README.md) now stage only the actual
Go server executable and its manifest. This does not produce a desktop app:
the stage is intentionally incomplete, launch is refused, and no artifact
is uploaded. The Node runtime, server bundle, workers and native dependencies
must be independently built and verified before considering a runnable package.

- Make actual native packaging and sidecar resolution agree on these names
  and independently resolve startup, credential, egress and file boundaries.
  Preview refuses the legacy backend bundle; the proposed independent backend
  directory is a target layout only, not a realized or verified native package.
- Verify runtime process identity, single-instance lock, preferences, helpers,
  URL handling and uninstall ownership on each native platform, including
  path alias/reparse-point behavior and preservation of existing installations.
  The draft does not alter or enable those mechanisms.
- Establish the target-native minimum OS, real package layout and dependencies,
  package signatures, notarization/Authenticode and clean install, test,
  upgrade and data-preserving uninstall evidence. These do not follow from a
  deterministic JSON or plist.
- Keep the source-preview packager guard in force. Follow the independently
  reviewed [release-CD plan](../../../docs/TORI-RELEASE-CD.md) and
  [distribution evidence draft](../../../docs/TORI-DISTRIBUTION-DRAFT.md).
  Publication, package-manager submission and verified install commands
  remain separate approved milestones.

현재 이 명령으로 설치 파일이 생성되지 않습니다. 독립 패키지 식별자와 설치
범위 초안만 출력하며, 기존 앱이나 사용자 데이터에 접근하지 않습니다.
