# Tori desktop distribution · 배포 준비

**Status: source preview, not installable through a package manager.**
**현재 상태: 소스 프리뷰입니다. 패키지 매니저 설치는 아직 지원하지 않습니다.**

Tori plans to distribute one reviewed set of immutable GitHub Release assets
through Homebrew (macOS) and WinGet (Windows). The commands below are proposed
future targets, not instructions to run now. The tap, namespace, installer
availability and acceptance have not been established.

| Target | Proposed command, **not currently runnable** |
| --- | --- |
| macOS | `brew install --cask toriskr/tori/toriskr-tori` (proposed tap: `toriskr/homebrew-tori`) |
| Windows | `winget install --id TorisKR.Tori --exact --source winget` |

Neither command should appear as an available install method in the README
until the corresponding catalog entry and its exact installer have been
independently verified.

## 1. Review gates before release / 출시 전 필수 검증

The existing [source-preview boundary](../TORI_SOURCE_PREVIEW.md) remains in
force. The native packager still deliberately rejects packaging, release and
signing in the preview. An offline draft tool **does not bypass this guard**.
The imported packing code still contains Alma product/install identities and
takeover logic; `com.toris.tori.native` is the proposed future standalone
identity, not a claim that a native installer already has it.

Before release, independently review the exact source commit, build isolation,
artifact provenance, software bill of materials, all third-party notices and
excluded/held assets; eliminate upstream service/signing/feed and takeover
paths; verify standalone product and installer identities.

On isolated native runners with synthetic data, test the actual installed
application, upgrade, uninstall, architecture, version and resource behavior.
For macOS, verify Developer ID signatures and required notarization on each
DMG. For Windows, verify Authenticode and actual Nullsoft installer behavior,
including supported silent install/uninstall. No native platform may be
claimed from compile-only Linux checks. Separate approval is required for
building with release credentials, publishing, modifying release settings,
or submitting external catalog changes.

The intended release flow is one trusted source commit → native artifacts →
reviewed exact bytes + SHA-256 → approved GitHub Release → download and
independently recheck the same bytes → reviewed Homebrew cask / WinGet manifest
candidate → isolated manager-specific install/upgrade/uninstall tests → catalog
approval. A versioned URL is not proof of immutable bytes: enable release
immutability only after approval, and never replace an existing version's
installer to work around a hash mismatch. See the future
[release CD plan](TORI-RELEASE-CD.md).

## 2. Offline draft preflight / 오프라인 매니페스트 초안

Only after obtaining **real, independently reviewed** local installer bytes,
prepare the following private evidence directory. Do not create dummy files
to advertise an install method; test fixtures in this repository are
synthetic and intentionally non-installable.

```text
private-evidence/
  evidence.json
  <exact filename>
  <exact filename>.review.json
```

The tool accepts a trusted directory, not arbitrary paths within evidence.
It reads bounded regular files only (no direct symlinks, reparse points or
special files). The directory and its ancestors must be controlled by the
operator; this is not a malicious-filesystem sandbox. There is no unpacking,
installer execution, network access or file output.

Evidence schema v1:

| Field | Required value |
| --- | --- |
| `schema_version` | Integer `1` |
| `version` | Stable numeric `X.Y.Z`, no prefix, prerelease or leading zero |
| `source_commit` | Independently reviewed full 40-character lowercase Git commit SHA |
| `artifacts` | Array of 1–4 distinct target records; see below |

Each artifact record has exactly these fields:

- `platform`: `macos` or `windows`.
- `architecture`: macOS `arm64` / `x86_64`; Windows `arm64` / `x64`.
  A target is emitted only if an artifact is supplied for it.
- `filename`: `Tori-<version>-<platform>-<architecture>.dmg` for macOS,
  `Tori-<version>-<platform>-<architecture>.exe` for Windows. Universal
  packages and other formats are intentionally outside this first draft.
- `size`: reviewed positive byte count (maximum 4 GiB).
- `sha256`: independently recorded lowercase 64-character artifact digest.
  Do not derive the expected digest from the untrusted received copy.
- `release_url`: exact separately reviewed release URL, with pattern
  `https://github.com/torisKR/tori/releases/download/v<version>/<exact filename>`.
  This pattern is not a download link, and URL availability/content is not
  checked. No latest links, mirrors, query strings, percent-encoding or
  embedded credentials are accepted.
- `review_report_sha256`: independently recorded lowercase SHA-256 of the
  corresponding structured operator review report.

Each `<exact filename>.review.json` is a structured summary prepared by the
authorized native reviewer, not the raw signing log. It has exactly the
fields `schema_version` (integer 1), `source_commit`, `artifact_sha256`,
`version`, `platform`, `architecture`, `product_name` (`Tori`),
`installed_identity` (`com.toris.tori.native`, proposed), `artifact_type`
(`dmg` or `nullsoft`) and `checks`. Values must agree with the reviewed
artifact record. The `checks` object requires literal JSON `true` for each:

- `source_isolation_reviewed`
- `artifact_provenance_sbom_and_held_assets_reviewed`
- `source_and_licenses_reviewed`
- `isolated_install_launch_upgrade_uninstall`
- `no_alma_takeover_or_shared_data`
- `native_signature_reviewed`
- exactly one platform-specific key: `macos_notarization_reviewed` or
  `windows_silent_install_uninstall`

Record actual review evidence and keep original logs privately. A report's
booleans, commit reference and hash are **operator-supplied claims**; they
do not authenticate the reviewer, signatures, source, license review,
installed identity, architecture, or the installer type. Keep the independent
expected digests separate from the received installers.

From a reviewed source checkout with Python 3, run the local tool only
(replace the path with the real private evidence directory):

```sh
python3 tools/prepare_tori_distribution.py --evidence-root "/path/to/private-evidence"
```

The tool prints JSON to stdout only after all records pass local consistency,
size, content-marker and SHA-256 checks. It returns code 2 with no partial
output if evidence is incomplete or mismatched. Code 0 means only a
`blocked-draft` with `release_ready: false` and
`operator_claims_unverified: true` was emitted. There is no release-ready
mode. Draft projections use a proposed Cask token and versioned WinGet
manifest fields; there are no executable Ruby casks, YAML files, uploads,
or live installer commands. The declared WinGet schema version and all
fields must be reviewed and validated with the actual native package tools
before submission. A filename, hash or DMG/PE marker is not proof of
authenticity or successful native installation. Never use this result alone
to promote or publish a release.

Run the synthetic CLI suite without installing anything:

```sh
python3 -B -m unittest discover -s tools -p test_prepare_tori_distribution.py -v
```

## 한국어 요약

현재 실제 macOS/Windows 배포본, 공식 tap·WinGet 등록, 네이티브 설치 검증은
완료되지 않았습니다. 위 설치 명령은 승인된 GitHub Release 및 등록 이후의 목표일
뿐 지금 실행할 명령이 아닙니다. 실제 앱 실행과 패키징을 제한하는 소스 프리뷰 정책은
변경하지 않습니다.

먼저 Alma의 기존 설치본 또는 저장 데이터에 영향을 주지 않는 독립 앱 이름·ID와
실제 플랫폼 빌드를 검증해야 합니다. macOS는 Developer ID 서명과 공증, Windows는
Authenticode 서명과 검증된 Nullsoft 설치 동작(무인 설치·삭제 포함), 각 플랫폼의 설치·
실행·업그레이드·삭제를 합성 환경에서 확인해야 합니다. 원본·서드파티 라이선스와 보류
자산, 공급망 및 SBOM도 독립 검토합니다. 서명 자격증명 사용, 실제 릴리스, 설정 변경,
외부 카탈로그 등록은 별도 승인 후 진행합니다.

이 도구는 해당 검토 기록과 실제 파일이 생겼을 때만 파일의 크기, SHA-256, 단순
형식 표시 및 기록 간 일치 여부를 확인해 **공개할 수 없는 JSON 초안**을 생성합니다.
운영자 검토문서에 `true`라고 적는 것만으로 서명·공증·설치·출처·원격 URL이 검증되는
것은 아닙니다. 테스트 파일은 실제 앱 배포본이 아닙니다. 오류가 하나라도 있으면
부분 초안 없이 종료하고, 성공해도 `release_ready: false`입니다. 실제 Cask/YAML
작성·업로드·설치 실행은 하지 않습니다.

## Official references / 공식 안내

- [Homebrew Cask Cookbook](https://docs.brew.sh/Cask-Cookbook) and [SHA-256 requirements](https://docs.brew.sh/Checksum-Requirements)
- [Apple Developer ID distribution signing](https://developer.apple.com/documentation/xcode/creating-distribution-signed-code-for-the-mac/) and [notarization](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)
- [Microsoft WinGet manifest](https://learn.microsoft.com/windows/package-manager/package/manifest), [validation](https://learn.microsoft.com/windows/package-manager/winget/validate), and [submission](https://learn.microsoft.com/windows/package-manager/package/winget-validation)
- [GitHub immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases)
