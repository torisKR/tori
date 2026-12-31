# Tori: 인디 앱·게임 개발자를 위한 AI 에이전트 작업공간

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori는 [Alma](https://github.com/yetone/alma)에서 파생된 독립 오픈소스 프로젝트입니다. 별도의 봇 라이브러리로 대체하지 않고 실제 네이티브 데스크톱, 백엔드, 모바일 앱 소스 구조를 유지합니다. 현재는 룸 작업의 논리적 동시 실행 제한, 오프라인 검증, 리소스와 사용량 상태의 투명한 표시를 개발하고 있습니다.

> **설치 가능한 릴리스가 아닌 개발 소스 스냅샷입니다.** Linux(amd64)에서 Go 백엔드와 네이티브 Go 데스크톱 컴파일을 확인했습니다. 실제 실행 파일을 실행하거나 패키징하지 않았습니다. Node 번들링, macOS/Windows/iOS/Android 빌드, 완전한 런타임 격리, 실제 CPU/RAM 절감은 아직 검증되지 않았습니다.

**설치 배포는 아직 제공되지 않습니다.** GitHub Releases, Homebrew(macOS), WinGet(Windows)는 동일하게 검증된 릴리스 산출물을 사용하도록 준비 중입니다. [배포 초안 및 릴리스 검증 기준](docs/TORI-DISTRIBUTION-DRAFT.md).

## 빠른 시작: 오프라인 데모

검토된 소스 체크아웃의 루트에서 실행합니다. Go 1.26.0 또는 호환되는 이후 버전이 설치되어 있어야 합니다. 타사 Go 모듈이나 인증 정보는 필요하지 않습니다.

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

독립 CLI의 텍스트 출력은 영어와 한국어를 지원하며, 언어에 독립적인 JSON에는 `synthetic: true`가 표시됩니다. 고정된 합성 역할로 멘션 계획과 슬롯을 검사합니다. 실제 에이전트·모델 실행, 공급자 호출, 비공개 프로젝트 읽기, GitHub 변경은 일어나지 않습니다. 실제 봇 실행 현황이나 보안 경계, 앱 성능 벤치마크가 아닙니다. [첫 실행 안내와 예상 결과](docs/DEMO.ko-en.md).

## 앱 소스 구조

| 구성 요소 | 소스 디렉터리 |
| --- | --- |
| 네이티브 데스크톱 클라이언트(Go/MyGo) | [`desktop-native/`](desktop-native/) |
| Go 백엔드 및 봇 오케스트레이션 소스 | [`server-go/`](server-go/) |
| Node 백엔드 / 사이드카 | [`electron/`](electron/) |
| SwiftUI iPhone/iPad 클라이언트 | [`ios-native/`](ios-native/) |
| Kotlin/Compose Android 클라이언트 | [`android-native/`](android-native/) |
| 공유 API 계약 및 번역 리소스 | [`shared/`](shared/) |
| 웹사이트 및 별도 서비스 소스 | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

고정된 Alma 소스 이전에서는 환영 화면, 중립적인 Tori 브랜드 자산, 런타임 식별자 및 일부 서비스·패키징 경계를 변경했습니다. 저작권 보호 음악, 원본 브랜드, 미검토 자산과 테스트 픽스처, 운영 워크플로 및 서비스 식별자는 의도적으로 제외했습니다. [앱 소스 이전 및 출처](docs/ALMA-APP-IMPORT.md).

## 현재 범위와 제한

| 프로필 | 동시 추론 슬롯 | 동시 분류 슬롯 |
| --- | ---: | ---: |
| `balanced` (업스트림 기본값) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

각각 독립적인 논리적 룸 작업 승인 슬롯이며, OS 프로세스 수나 CPU, RSS의 상한이 아닙니다. `TORI_BOT_PROFILE`은 시작 시 읽으며 실행 중 크기를 변경하지 않습니다. 백엔드 미설정 기본값은 `balanced`, 데스크톱 소스 미리보기 설정의 기본값은 `eco`입니다. 실제 룸 대기열은 슬롯 승인 때까지 숨은 레인 할당을 미루며, 여기서 확인된 것은 합성 검증뿐입니다. 멘션 파서는 어휘 기반 계획을 반환할 뿐 실행 권한을 부여하지 않습니다. [룸 대기열과 합성 검증](docs/ROOM-QUEUE.md).

- Claude/Codex의 컨트롤러 로컬 미리보기 설정은 메모리에만 유지되며 자동 계정 전환, 인증 정보 전송, 공급자 계정 상태 변경은 없습니다. 기존 사용량 경로는 상속된 소스 읽기를 예약할 수 있어 수동적 캐시 전용 읽기가 아니며, 이 미리보기는 새 프로브나 폴링을 추가하지 않습니다. 없거나 오래된 사용량은 0이 아니라 미확인이고, 보고 서버의 집계가 반드시 특정 기기만의 할당량을 뜻하지는 않습니다. Kiro 터미널 관찰은 설치·로그인·사용량을 검증하지 않으며, 페어링된 기기의 할당량을 사용할 수 없을 때 대체 조회도 하지 않습니다. [계정 및 사용량 미리보기 제한](docs/TORI-ACCOUNT-PREFERENCES.md).
- 별도의 Linux 리소스 샘플러는 합성 테스트 작업을 관찰합니다. 샘플링한 CPU/RSS 결과는 실제 Tori 앱의 성능 실측이나 리소스 제한 보장이 아닙니다. [Linux 리소스 샘플러](tools/resource-sampler/README.md).
- 집중 사전 검사는 합성 Linux 디렉터리를 검사하며 런처나 격리 증명이 아닙니다. **문서화된 런타임 격리 및 빌드 요구사항을 독립적으로 검증하기 전에는 실제 네이티브 앱, 백엔드, 사전 검사 실행 파일이나 상속된 자체 테스트를 실행하거나 패키징·릴리스하지 마세요.** 현재 실행이 검증된 것은 독립 오프라인 데모와 범위가 제한된 합성 테스트뿐입니다. 실제 사용자 홈에서 테스트하거나 Alma 데이터·인증 정보·서비스 식별자를 재사용하지 마세요. 기본 미리보기 실행 및 패키징 별칭은 계속 비활성화되어 있습니다. [소스 미리보기 사전 검사](docs/TORI-PREVIEW-PREFLIGHT.md) · [소스 미리보기 경계](TORI_SOURCE_PREVIEW.md).

## 소스 검증

루트 Go 모듈과 Go 백엔드는 Go 1.26.0, 네이티브 데스크톱은 Go 1.27.3을 선언합니다. Node와 모바일 대상은 자체 도구가 필요합니다. 저장소 루트에서 루트 Go 모듈 검사와 소스 목록 검증기를 실행합니다. Go 명령은 중첩 앱 모듈을 검사하지 않습니다.

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

소스 이전 검증기는 검토된 전체 소스 체크아웃이 필요합니다. 기존 CI에서도 실제 Linux Go 백엔드와 네이티브 데스크톱을 컴파일하되 실행하지 않습니다.

## 출처 및 기여 안내

원본 Alma 저작권과 MIT 라이선스를 그대로 유지하며, 해당 인접 타사 고지도 적용됩니다. 원본 번들 자산이 모두 포함된 것은 아니며 테마 출처도 배포 가능 상태로 완전히 확인되지 않았습니다. Tori는 공식 Alma 제품이 아니며 제휴나 보증을 뜻하지 않습니다. 이 저장소는 업스트림 서비스나 릴리스 설정의 사용을 허가하지 않습니다.

[Alma 소스 출처](docs/ALMA-APP-IMPORT.md) · [소스 매니페스트](docs/alma-import/summary.json) · [Tori 자체 브랜드 자산](docs/ALMA-BRAND-ASSETS.md) · [테마 고지](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [MIT 라이선스](LICENSE)

이슈를 열기 전에 기여 및 보안 정책을 읽어 주세요. 인증 정보, 비공개 로그, 개인정보를 게시하지 마세요.

[기여 안내](CONTRIBUTING.md) · [보안 정책](SECURITY.md) · [GitHub 이슈](https://github.com/torisKR/tori/issues)
