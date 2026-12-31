# Tori: AI agent workspace for indie app and game development

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori is an independent open-source project derived from [Alma](https://github.com/yetone/alma). It preserves the actual native desktop, backend and mobile application source rather than replacing it with a standalone bot library. Current work focuses on bounded logical room admission, offline verification and transparent resource and usage status.

한국어: Tori는 Alma 기반의 독립 오픈소스 AI 에이전트 작업공간으로, 앱·게임 개발자를 위한 논리적 동시 작업 제한과 오프라인 검증 도구를 개발합니다.

> **Development source snapshot, not an installable release.** The Go backend and native Go desktop have compiled on Linux (amd64). Neither actual executable has been launched or packaged. Node bundling, macOS/Windows/iOS/Android builds, full runtime isolation and actual CPU/RAM savings remain unverified.

**Distribution is not available yet.** GitHub Releases, Homebrew (macOS) and WinGet (Windows) will share the same reviewed release artifacts. [Distribution draft and release gates](docs/TORI-DISTRIBUTION-DRAFT.md).

## Quick start: offline demo

Run from the root of a reviewed source checkout with Go 1.26.0 or a compatible later version already installed. No third-party Go module or credentials are needed.

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

The standalone CLI text is available in English and Korean; its language-neutral JSON is marked `synthetic: true`. It uses fixed synthetic roles for mention planning and slot checks. It does not start an agent or model, call a provider, read a private project or change GitHub. This is not a report of running bots, a security boundary or an application performance benchmark. [First-run guide and expected output](docs/DEMO.ko-en.md).

## Application source

| Component | Source directory |
| --- | --- |
| Native desktop client (Go/MyGo) | [`desktop-native/`](desktop-native/) |
| Go backend and bot orchestration source | [`server-go/`](server-go/) |
| Node backend / sidecar | [`electron/`](electron/) |
| SwiftUI iPhone/iPad client | [`ios-native/`](ios-native/) |
| Kotlin/Compose Android client | [`android-native/`](android-native/) |
| Shared API contracts and locales | [`shared/`](shared/) |
| Website and separate service source | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

The pinned Alma source migration changes the welcome screen, Tori's neutral brand assets, runtime identity and selected service/packaging boundaries. It intentionally omits protected music, upstream branding, unreviewed assets and fixtures, operational workflows and service identities. [Application source migration and provenance](docs/ALMA-APP-IMPORT.md).

## Current scope and limits

| Profile | Concurrent thinking slots | Concurrent triage slots |
| --- | ---: | ---: |
| `balanced` (upstream default) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

These are independent logical room-work admission slots, not caps on OS process count, CPU or RSS. `TORI_BOT_PROFILE` is read at startup, with no live resizing. The unset backend profile is `balanced`; the desktop source-preview configuration selects `eco` by default. The actual room queue defers hidden lane allocation until admission; only synthetic checks are established here. The mention parser returns a lexical plan, not authorization to execute work. [Room queue and synthetic checks](docs/ROOM-QUEUE.md).

- Claude/Codex controller-local preview preferences are in memory only; no automatic account switching, credential transfer or provider-account state changes. The inherited usage path may schedule source reads and is not a passive cache-only read; this preview adds no new probes or polling. Missing or stale usage is unknown, not zero; the reported server aggregate is not necessarily one device's allowance. Kiro terminal observation does not verify installation, sign-in or usage; unavailable paired quota has no fallback. [Account and usage preview limits](docs/TORI-ACCOUNT-PREFERENCES.md).
- The separate Linux resource sampler observes synthetic test workloads. Its sampled CPU/RSS results are not actual Tori app performance measurements or resource-enforcement guarantees. [Linux resource sampler](tools/resource-sampler/README.md).
- The focused preflight checks a synthetic Linux directory, not a launcher or proof of isolation. **Until the documented runtime isolation and build requirements are independently verified, do not launch the actual native app, backend, preflight executable or inherited self-test, and do not package or release it.** Only the standalone offline demo and scoped synthetic tests are currently verified for execution. Never test against a real user home or reuse Alma data, credentials or service identities. Default preview launch and packaging aliases remain disabled. [Source preview preflight](docs/TORI-PREVIEW-PREFLIGHT.md) · [Source preview boundaries](TORI_SOURCE_PREVIEW.md).

## Source checks

The root Go module and Go backend declare Go 1.26.0; the native desktop declares Go 1.27.3. Node and mobile targets have their own tooling. Run the root Go-module checks and source inventory verifier from the repository root. The Go commands do not test nested app modules:

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

The import verifier requires a complete reviewed source checkout. Existing CI also compiles the actual Linux Go backend and native desktop without launching them.

## Attribution and contributing

Original Alma copyright and the original MIT license remain intact; applicable adjacent third-party notices still apply. Not every original bundled asset is present, and theme provenance is not fully cleared for distribution. Tori is not the official Alma product and implies no affiliation or endorsement. No upstream service or release configuration is authorized by this repository.

[Alma source provenance](docs/ALMA-APP-IMPORT.md) · [Source manifest](docs/alma-import/summary.json) · [Original Tori brand assets](docs/ALMA-BRAND-ASSETS.md) · [Theme notices](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [MIT license](LICENSE)

Read the contribution and security policies before opening an issue. Do not post credentials, private logs or personal data.

[Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md) · [GitHub issues](https://github.com/torisKR/tori/issues)
