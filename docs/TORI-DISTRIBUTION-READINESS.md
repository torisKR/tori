# Homebrew / WinGet distribution readiness (HOLD)

Tori is a development **source preview, not an installable release**. The
independent [source-preview restrictions](../TORI_SOURCE_PREVIEW.md) and
[preflight gates](TORI-PREVIEW-PREFLIGHT.md) remain in force. Do not invoke
the inherited Alma packaging/signing/self-test paths, publish artifacts,
or install this source snapshot. Linux compilation does not establish
macOS or Windows distribution readiness.

## Offline evidence collection now

From a reviewed source checkout with Python 3.11+ already installed:

```sh
python3 tools/distribution_readiness.py
```

This prints a report with the local Tori source version and outstanding
manual gates. Exit **1** means HOLD (including when a hash is computed);
exit **2** means invalid input. The tool intentionally has no ready state,
manager recipe, package manifest, URL option, upload or install action.
It neither downloads nor runs anything.

When legitimate independently reviewed artifacts exist in a later release
checkout, the same report can record evidence for **one** explicitly
selected local file. Supply all seven options together:

| Option | Local evidence convention (not manager schema) |
| --- | --- |
| `--manager` | `homebrew` or `winget` |
| `--platform` | `macos` for Homebrew Cask; `windows` for WinGet |
| `--arch` | `x64` or `arm64` (declared; not inferred from bytes) |
| `--artifact-type` | `dmg` or `zip` for Cask; `exe` for WinGet |
| `--version` | declared stable numeric major.minor.patch, no prerelease |
| `--source-commit` | declared complete nonzero lowercase 40-hex Git commit |
| `--artifact` | exact local regular file, with type-matching extension |

These deliberately narrow input rules reflect the starter review path,
not all formats that the managers support. A matching filename extension,
declared architecture, version and commit do **not** prove the actual
format, platform or build provenance. The current development version does
not match a stable release declaration. The report does not resolve Git
history or verify a declaration against a release, URL, signature or
registry. It exposes only the local byte count and SHA-256, not the local
file path. Hashing is streaming and capped at 2 GiB; empty files, final
symlinks/reparse points, special files, observed identity/size changes,
URLs and UNC/device inputs are refused. Select an owner-controlled,
ordinary local filesystem path; the tool cannot attest to the mount or
eliminate all possible file changes. It never unpacks a file.

한국어: 현재는 설치할 수 있는 배포판이 아닙니다. 위 명령은 배포 가능
여부가 아니라 검토해야 할 차단 조건을 보여줍니다. 나중에 검증된 실제
릴리스 파일의 로컬 SHA-256을 기록할 수 있지만, 상태는 계속 HOLD입니다.
공개 설치 명령이나 패키지 매니페스트는 생성하지 않습니다.

## Release gates before a distribution request

- **Tori review:** independently clear runtime/build isolation and the
  full redistribution obligations, including retained notices and the
  [held palette rights](theme-licenses/NOTICE.md). A root MIT license or
  green CI alone cannot settle them. Verify Tori-specific bundle/package
  identity, data paths and safe installation, upgrade and removal separate
  from Alma. Never reuse inherited release feeds, identities or credentials.
- **Artifact and GitHub Releases:** a separately reviewed future CD process
  must produce the actual stable release for each target OS/architecture,
  bind it to the exact reviewed source, and publish immutable publisher
  release assets after authorization. Establish platform signing
  (and macOS notarization) and verify publisher identity. Independently
  compare the digest of the exact published download bytes against the
  local reviewed artifact; this offline tool cannot prove availability,
  authenticity, rights, signatures or that bytes are safe.
- **Homebrew Cask:** after those gates, choose a distinct available cask
  token and reviewed tap distribution path. Check the current Cask
  Cookbook, checksum rules and acceptance policy; independently validate
  the actual signed/notarized artifact and installation/removal on
  supported physical macOS targets. Inclusion in the official catalog
  is a separate review and not guaranteed.
- **WinGet:** after those gates, verify availability of a unique
  publisher/package identity and accurate package/version/platform
  metadata, actual silent installation and clean upgrade/uninstall on
  supported Windows targets. Independently validate the future manifest
  and submitted exact publisher download/hash; Microsoft then reviews
  the submission. Catalog acceptance is not guaranteed.

Official references consulted:
[Homebrew Cask Cookbook](https://docs.brew.sh/Cask-Cookbook),
[checksum requirements](https://docs.brew.sh/Checksum-Requirements),
[acceptable casks](https://docs.brew.sh/Acceptable-Casks), and Microsoft
Learn's [package manifest](https://learn.microsoft.com/en-us/windows/package-manager/package/manifest),
[local installer hash](https://learn.microsoft.com/en-us/windows/package-manager/winget/hash),
and [submission/validation](https://learn.microsoft.com/en-us/windows/package-manager/package/repository).
Recheck current requirements when an authorized release actually exists.
