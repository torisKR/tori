# Tori

**An independent Alma-derived AI agent workspace for indie app and game developers.**

Tori is being developed from the actual [Alma](https://github.com/yetone/alma)
desktop, server and mobile source architecture, not rebuilt as an unrelated
bot library. This is an independent repository, not the official Alma product.

## Application source

| Component | Source directory |
|---|---|
| Desktop native client (Go/MyGo) | `desktop-native/` |
| Go backend and bot orchestration | `server-go/` |
| Node backend / sidecar | `electron/` |
| SwiftUI iPhone and iPad client | `ios-native/` |
| Kotlin/Compose Android client | `android-native/` |
| Shared API contracts and locales | `shared/` |
| Website and separate service source | `website/`, `relay-server/`, `share-server/` |

This source migration preserves Alma's real application structure at a pinned
commit. It changes the welcome screen, neutral brand assets, source-level
runtime identity and selected service/packaging boundaries, and adds the
room admission profiles directly to the existing Go bot orchestrator. It
intentionally omits protected music, existing branding, unreviewed assets
and fixtures, operational workflows and service identities. **It is a
development source snapshot, not an installable release.** The Go backend and native desktop Go frontend have both compiled on Linux (amd64). The application is not launched or packaged; full native/runtime isolation and real device performance have not yet been established. Default preview launch and packaging aliases are disabled.

## Room admission

| Profile | Concurrent thinking admissions | Concurrent triage admissions |
|---|---:|---:|
| balanced (upstream default) | 6 | 8 |
| eco | 2 | 2 |
| focus | 1 | 1 |

These are independent logical room work slots. They do not cap OS process
count, CPU percentage or RSS. The actual room queue defers hidden lane
allocation until admission; see [queue semantics and synthetic measurements](docs/ROOM-QUEUE.md). Tori's initial actual backend integration
uses `TORI_BOT_PROFILE` at startup; no live resizing. The isolated Tori desktop preview selects eco by default when no explicit profile is configured; the backend core retains balanced for an unset profile. No real model or
provider call is needed for the synthetic tests. The original mention
parser's output is a lexical plan, never authorization to execute work.

The earlier [offline demo](docs/DEMO.ko-en.md) and
[Linux resource sampler](tools/resource-sampler/README.md) remain separate
experimental tools. Their synthetic results are not application-level
performance benchmarks.

## Source checks

Go 1.26.0 for the Go backend and first experimental CLI; the desktop
module declares Go 1.27.3. Node and mobile targets have their own tooling
and resource requirements. These checks are intentionally scoped:

```sh
go test -race ./...
go vet ./...
go run ./cmd/tori-demo --profile eco --lang ko
python3 tools/verify_alma_app_import.py
```

Do not run the source-preview or release until the specific runtime checks
in [TORI_SOURCE_PREVIEW.md](TORI_SOURCE_PREVIEW.md) and the actual build
requirements have been verified. The current [source preview preflight](docs/TORI-PREVIEW-PREFLIGHT.md)
checks a synthetic Linux directory in focused tests; it is not a launcher or
proof of isolation. For the project-wide migration boundary, see
[Alma application import](docs/ALMA-APP-IMPORT.md).

## 한국어

Tori는 Alma 앱의 네이티브 데스크톱·백엔드·모바일 소스를 유지하며,
앱/게임 개발자가 여러 봇을 저부하로 운용하는 방향으로 발전시키는
독립 오픈소스입니다. 첫 번째 오프라인 도구는 검증 보조 용도로 남기고,
실제 룸 봇 실행 구조에 경량 프로필을 통합합니다. Linux에서 실제 Go 백엔드와 네이티브 데스크톱 컴파일을 확인했습니다. 아직 통합 앱 설치·실행, Node sidecar, macOS/iOS/Android 빌드, 실제 CPU/RAM 절감 실측은 완료하지 않았습니다.

## Attribution

[Alma source provenance](docs/ALMA-APP-IMPORT.md) ·
[Source manifest](docs/alma-import/summary.json) ·
[Original Tori brand assets](docs/ALMA-BRAND-ASSETS.md) ·
[NOTICE](NOTICE) · [MIT license](LICENSE)

Original Alma copyright and applicable adjacent third-party license notices
remain intact. The native desktop's third-party notices describe original
bundled components; not every original asset is present in Tori. No
affiliation or endorsement is implied. No upstream service or release
configuration is authorized by this repository.
