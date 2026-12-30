# Tori first run / 첫 실행

Tori's first slice is an offline, Alma-derived Go library and synthetic CLI demo for explicit mention planning and bounded logical room-work admission. It is **not** a complete port of Alma or an integrated desktop/mobile bot runtime.

Tori의 첫 버전 범위는 Alma 기반의 Go 라이브러리와 오프라인 CLI 데모입니다. 명시적 봇 호출 계획과 동시 실행 슬롯 제한만 검사합니다. 전체 Alma 앱이나 데스크톱·모바일 봇 실행 시스템은 아닙니다.

## Quick start / 빠른 시작

Prerequisite / 준비: Go 1.26.0 or compatible later version. Run from the Tori repository root. No third-party Go module, model key, GitHub token, device, external service, or private project is needed.

```sh
go run ./cmd/tori-demo --profile eco --lang ko
```

The default profile is `eco` in this demo; default output is English. The library's unset profile remains `balanced` to preserve upstream admission limits.

데모 기본 프로필은 `eco`, 기본 언어는 영어입니다. 라이브러리에 프로필을 설정하지 않으면 기존 상한을 유지하는 `balanced`가 적용됩니다.

| Profile / 프로필 | Thinking slots / 실행 | Triage slots / 분류 |
|---|---:|---:|
| `focus` | 1 | 1 |
| `eco` | 2 | 2 |
| `balanced` | 6 | 8 |

The Korean run should print the selected profile, synthetic roles, `@qa`'s selection, and `2/2` in both pools. Each pool must actually reject an extra acquisition by timeout while full and admit another acquisition once a permit returns.

한국어 실행 결과에 프로필, 합성 역할, `@qa` 호출 계획, 두 풀의 `2/2` 확인 결과가 나타납니다. 가득 찬 상태에서 추가 슬롯 요청이 제한 시간 내에 승인되지 않고, 슬롯 반납 후 새 요청이 승인되는지를 실제 코드로 검증합니다.

## Alternative profiles and machine-readable output / 프로필 변경 및 JSON

```sh
go run ./cmd/tori-demo --profile focus
go run ./cmd/tori-demo --profile balanced --json
go test ./...
```

The JSON output has language-neutral fields. `synthetic: true` labels the scope. Each pool records its effective capacity, actual admitted count at capacity, whether an additional acquisition timed out, and whether a returned permit enabled another acquisition. This is not a persistent queue length or a report of running bots.

JSON은 언어에 독립적인 필드와 `synthetic: true` 표시를 제공합니다. 풀의 상한, 실제 확보한 실행 슬롯 수, 추가 요청의 제한 시간 초과, 슬롯을 반납한 뒤 새 요청의 승인 여부를 기록합니다. 실제 봇 실행 현황이나 지속적인 대기열 길이를 표시하지 않습니다.

The demo plans a fixed synthetic game-update review message with the real mention planner: only `qa` is selected when named; the unmentioned request returns an empty plan. It separately exercises the real admission pools. No provider, agent process, GitHub mutation, code modification, store submission, or game SDK action takes place.

실제 호출 계획 함수에 합성 게임 업데이트 검수 메시지를 넣어 `@qa`만 선택되고 미지정 메시지는 빈 계획을 반환하는지 확인합니다. 실행 슬롯 검증은 이 메시지의 모델 호출이 아니라 별도의 모의 작업입니다. AI 모델 호출, 에이전트 프로세스 실행, GitHub·코드 변경, 앱 마켓 접근, 게임 SDK 실행이 없습니다.

**What this proves / 검증 범위:** the library's logical permit admission behavior in an offline fixture. It does not prove global application resource control, CPU/RSS reduction, live agent orchestration, actual permission enforcement outside the library, platform-specific native integration, or third-party adoption. Actual measurements and app integration are future work.
