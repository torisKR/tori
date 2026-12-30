# Tori

**A lightweight, local-first bot-workspace foundation for indie app and game developers.**

Tori is an independently hosted, partial derivative of [Alma](https://github.com/yetone/alma), not a complete Alma desktop/mobile distribution or an official Alma product. The initial source slice combines Alma's actual mention parser with bounded planning and an opt-in admission profile. It does not start an AI provider, command, or agent process.

## What is available in this source slice

| Profile | Concurrent thinking admissions | Concurrent triage admissions |
|---|---:|---:|
| balanced (upstream defaults) | 6 | 8 |
| eco | 2 | 2 |
| focus | 1 | 1 |

The pools are independent; these are logical work slots shared by users of one admission instance, **not** hard operating-system CPU or memory limits. Construct `RoomAdmission` with `NewRoomAdmission`; its zero value is not usable. Callers release a permit exactly once (the returned release function is idempotent), keep using their cancellation context and implement their own execution authorization, bounded queues, timeouts and cleanup. No automatic process polling or idle workers are started by the constructor.

`PlanMentionDispatch` selects up to six enabled bots from an explicitly supplied synthetic roster (maximum 128), using a bounded UTF-8 message. It returns a plan, not permission to execute. The inherited lexical matcher includes `@all`, collisions, and mentions inside quoted or code text; certain non-ASCII email strings can also match. Do not treat raw message text as trusted authorization or claim it implements safe strict lead-only routing. Actual execution integration is not shipped.

## Quick check

Go 1.26.0 and Python 3.11+; no third-party Go or Python packages.

```sh
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
go test -race ./...
go vet ./...
cd tools/resource-sampler
python3 -m unittest -v test_resource_sample.py
python3 smoke_resource_sample.py
```

The [offline quick demo](docs/DEMO.ko-en.md) uses the actual planner and admission pools with synthetic roles; it runs no agent or model.

The Linux sampler reads a separately selected PID and descendant process snapshots; see its [protocol and limitations](tools/resource-sampler/README.md). Synthetic fixture results are not Alma or Tori app benchmarks. Mac and Windows desktop/mobile apps have not been built.

## 한국어

Tori는 Alma의 기존 봇 기능을 기반으로, 앱·게임 개발자가 필요한 봇만 제한적으로 실행하도록 설계하는 독립 프로젝트입니다. 현재 첫 단계는 멘션 선택과 동시 실행 허용량을 검증하는 로컬 Go 소스이며, 실제 모델 호출/GUI/앱 배포는 아직 포함하지 않습니다.

- 기본: thinking 6 / triage 8 (원본 기본값)
- 저부하 eco: 2 / 2
- 최소 focus: 1 / 1
- Linux CPU 및 RSS 측정 하네스: 합성 프로세스 검증만 완료, 앱 전체 실측 전
- [제품 기획 및 첫 사용 흐름](docs/TORI_PRODUCT_BRIEF.ko-en.md)

## Development and attribution

See [Alma source provenance](docs/UPSTREAM-IMPORT.md), [admission design](docs/ROOM-ADMISSION.md) and [NOTICE](NOTICE). The original MIT license and copyright notice are preserved verbatim. Third-party components, original branding/assets, music/voice/media, deployment workflows, signing and production service identities are not imported. Tori-specific additions are MIT-licensed. No affiliation or endorsement is implied.
