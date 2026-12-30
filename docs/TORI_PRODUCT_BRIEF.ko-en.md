# Tori — 한 대의 컴퓨터, 여러 프로젝트 / One machine, many projects

> 설계 초안 · 미구현 / Design proposal · not shipped.
> 기준 소스 / Source baseline: [Alma at 4d1aee9](https://github.com/yetone/alma/tree/4d1aee9d12f1e716472a132b5aed1176fd628243).
> Tori는 독립 저장소로 개발되는 Alma 기반 파생 프로젝트이며, 원본 및 적용되는 제3자 라이선스·저작권·출처를 유지합니다. / Tori is an independently hosted derivative of Alma; upstream and applicable third-party notices, licenses and provenance are retained.

## 문제 / Why Tori

앱·게임을 여러 개 관리하는 개발자는 팀 역할을 많이 만들어 놓더라도 **모든 역할을 항상 실행**할 이유가 없습니다. 내 작업을 계속하면서 명시적으로 필요한 봇만 실행하도록 제한하고, 어떤 일이 진행 중이고 어떤 일이 대기 중인지 한눈에 확인하는 것이 첫 목표입니다.

Developers managing multiple apps or games need many configured roles, not many always-running processes. Tori's first goal is selective, bounded work with understandable activity and waiting states.

### 실제 수요 / Evidence of demand (public reports, not our users)

- [Alma #296](https://github.com/yetone/alma/issues/296), open: asks for strict lead/mention-only dispatch and a review–rework–handoff loop; the stated acceptance case is eight members with only the lead called when nobody is mentioned.
- [Alma #1137](https://github.com/yetone/alma/issues/1137), open: a reporter with nine project rooms and ten-member rosters requests a room-level activity indicator without opening each room.
- [Alma #701](https://github.com/yetone/alma/issues/701), open: reports expensive wake-all fanout and interrupted work in an older build. The pinned source already contains a deterministic leading-mention path and a safer timeout fallback, so do **not** advertise that specific bug as unfixed or fixed by Tori.
- [Herdr #5194](https://github.com/herdrdev/herdr/issues/5194) and [#5289](https://github.com/herdrdev/herdr/issues/5289), open: report CPU scaling in specific Herdr configurations; they motivate an event-driven UI and measurement, not a claim Tori solves upstream CPU bugs.
- [Alma #337](https://github.com/yetone/alma/issues/337), open: externally managed tmux sessions may have been interrupted in prior versions; the reporter explicitly has not reproduced the issue on a current build. Never quit, kill, or suspend externally owned agent processes to achieve Tori's budget.

These reports establish a use case; they are neither proof of Tori adoption nor measured Tori results.

## 첫 제품 차별점 / First differentiator

**저부하 프로필 / Low-resource profile** — opt-in, explicit configuration.

Alma already has bot profiles, rooms, a global six-thinking/eight-triage semaphore, an adaptive pacer, daily cost budgets and room goal tasks. Tori extends that model; it does not duplicate bots or mislabel existing functionality as new.

- 프로필 선택 / Profile choice: standard (unchanged upstream behavior), low-resource (proposed global caps of two admitted room thinking turns and two triage calls). Display actual effective limits, never a hard CPU/RAM limit; these count logical room work, not all local OS processes or provider inference. Prefer validated initialization-time settings first; no unsafe live semaphore resizing.
- 선택적 호출 / Selective wake (next distinct slice if not in first patch): optional lead-only room routing when no recognized explicit member mention; recognized named members only; no model router in strict mode, including timeout fallback. Unknown/disabled targets or absent lead require explicit visible user action, not group broadcast. Use existing mention parsing and exclude quoted/code/email false positives; explicit group broadcast is disabled or separately confirmed in strict mode. Standard mode unchanged. Cover bot-to-bot handoffs and follow-up behavior separately; do not call this end-to-end hard routing until every path is covered.
- 실제 상태 / Honest status: derive static text/badges from server state changes (not per-room timers or endlessly animating icons). “Thinking” = acquired active thinking slot, “Waiting for capacity” only when server records pending admission; “Paused” distinguished from “Idle”; failed/unknown/disconnected distinct from completed. Do not map an old client's missing queue state to “0 pending.”
- 자원 표시 / Resource display: existing machine sysinfo has memory and normalized load, NOT per-bot CPU. Its Windows load is a placeholder in the baseline; display missing/unavailable instead. AlmaVitals simulates fatigue/mood and cannot be used as CPU or memory. Actual process-tree CPU/RSS will be labeled by sample boundary and age only once implemented and independently measured.

## 처음 5분: 게임 업데이트 검수 / First five minutes: review a game update

1. 프로젝트 선택 / Choose an existing local git workspace. For the example, use an offline synthetic mobile-game sample. No proprietary assets, store credentials, live GitHub mutation, simulator build or external provider needed for the dry-run demo.
2. 팀 설정 / Configure three roles: coordinator, feature reviewer, QA reviewer. Saving profiles alone need not start workers in the proposed low-resource flow.
3. 저부하 프로필 / Select low-resource profile (default in the example; UI/API or documented startup option once actually present). See two logical room thinking slots across rooms.
4. 작업 작성 / Write: “Check changed reward logic and identify missing error-path tests. Return file+line evidence; do not change files.” Strict routing, when implemented, should wake only the nominated coordinator; it can explicitly delegate to reviewers as permitted.
5. 결과 확인 / Inspect status and the evidence. The demo fixture should show a third eligible synthetic turn waiting when two are admitted. Completion/cancellation releases exactly one slot, so eligible work proceeds; no user-visible completion until the result is recorded. Review any proposed changes separately.

The first runnable demonstration must match the shipped slice: if only startup profile/cap exists, demonstrate that cap with a fake runner and documented commands, not a pretend end-to-end UI, actual SDK/device run or store approval. A follow-up can add true scoped routing, a visible room sidebar status and review handoff.

## 화면 개념 / Screen sketch (not implementation)

```
Tori / Projects                    Low-resource / 저부하
Game release check / 게임 업데이트 검사
Active room turns / 진행 2 / 2      Waiting / 대기 1
Memory / 메모리 — unavailable / 미측정      sampled at / 측정 시각 —
 ├ Coordinator     Working / 진행 중
 ├ Feature check   Working / 진행 중
 └ QA review       Waiting for capacity / 실행 슬롯 대기
 View evidence / 근거 보기         Pause room / 일시 정지
```

Use text and shape, not color alone. Respect reduced-motion settings. Do not run an additional background animation/tick for idle room rows. Older servers get “Status unavailable” where the required field is absent.

## Candidate acceptance gates / 검증 기준

| Scenario | Proposed pass condition |
|---|---|
| Baseline and low-resource configurations | Standard limits unchanged; low-resource bounds respected across rooms, no live channel replacement; invalid profile rejected |
| Concurrent fake turns | Third eligible turn waits at cap two; cancel before admission leaves no acquired slot; success, error, timeout and cancellation release once; another room is not starved |
| Idle | 50 configured synthetic bots, no tasks: no new worker children attributable to Tori, no per-bot polling; do not mistake an already-running upstream process for a Tori worker |
| Strict routing (follow-up) | One explicitly named bot → one intended dispatch, no router call; no mention → only enabled configured lead; no accidental broadcast from malformed/unknown/code/quoted input; ordinary standard-room behavior retained |
| Safety | Keep existing pause/cost-limit/permissions; no process killing of unmanaged sessions; no secrets, private project paths or external service calls in fixtures |
| Measurements | Same upstream commit, OS/build flags, warmed workload and sample window; report process tree versus daemon separately, elapsed interval, CPU seconds, mean/peak RSS and logical child/turn counts; repeat and disclose variance. No absolute promises before measurement. |
| First-run and documentation | Fresh setup with a synthetic workload and one documented reproducible command; bilingual examples, provenance preserved, clear untested boundaries; native platforms only labeled verified when actually run |

## 72-hour slice order / 72시간 작업 순서

1. Independent import: provenance/licensing and service isolation, no upstream update/relay/publish credentials; establish actual baseline build evidence.
2. Minimal low-resource admission profile: test-first logical cap and lifecycle; no new background service. Use one bounded queue/admission path rather than a second scheduler; existing caps in `server-go/internal/bots/room_lanes.go` and `orchestrator.go`.
3. Add queue/state surfaces only after wire semantics confirmed. Desktop: `desktop-native/internal/app/bots_state.go`, `bots_room_header.go`, `desktop-native/internal/api/bots.go`. Existing event `room_state_changed` carries thinking members. Its current queue field is always empty. Extend wire model, test event order, disconnect and stale states; then iOS `ios-native/Alma/Personal/BotsAPI.swift` + `BotsModel.swift`, Android `android-native/app/src/main/java/me/yetone/alma/personal/BotsApi.kt` + `BotsModel.kt`.
4. Separate opt-in strict routing (existing `routeRoomMessage` already partially deterministic) and coordinator review handoff only if exact tests and review pass; preserve unmanaged process ownership and upstream compatibility. Do not merge a speculative full redesign without passing gates.
5. Publish verified guides and evidence alongside reviewed PRs. External usage, benchmarks, native compatibility and releases remain unverified until evidence exists.
