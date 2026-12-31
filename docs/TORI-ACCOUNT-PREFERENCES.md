# Account and usage management (preview)

Tori builds on Alma's native agent-account picker, Settings > General > Agent accounts, and the quota panel. The panel already has an authenticated paired-host transport and the server's existing source/cache implementation. The existing usage GET can schedule source reads, including its established SSH/WSL probes when due; it is not a passive cache-only read. This preview adds no probe or polling traffic. Managed account metadata is not a credential store.

## Preview boundaries

- Controller priority/pause controls are supported for the current connected local Store only in this preview (not paired-remote profiles); metadata is scoped to that Store and provider and kept in memory. Reordering does not change the server's physical account list or transcript/session ownership. They reset when the controller exits or the local Store is replaced. An observed disconnect invalidates an outstanding manual paused choice; durable storage must wait for an isolated Tori-owned preferences path.
- User-paused is an application preference, not a provider's account or subscription state. It is not an entitlement check. A user can deliberately choose a paused registered profile for a new task where the existing native client supports that selection. A remembered default or priority recommendation must not silently choose a user-paused profile. Do not override an existing session's account, auto-resume on another account, transfer credential files, pool usage, or rotate accounts on quota exhaustion, 429, auth expiry, or connectivity failure.
- A provider's own login, logout, workspace restrictions, account membership, authentication and billing limits remain authoritative. Automatic account switching is not enabled by this preview.
- Quota information is observational and may be stale or unavailable. A missing measurement is not zero usage, and the passing of an advertised reset time is not evidence of a replenished balance. A connection arriving from another machine does not imply authentication there.
- Do not send a login token, cookie, API key, original session transcript or authorization file through the relay. Do not launch an agent or perform a new remote shell probe to discover usage by default. No new remote account mutation API is introduced. Existing inherited account-list reads and ordinary nonpaused local explicit selection remain as before; the new preference controls add no credential access or persisted writes.

## Provider capabilities and limits

| Agent | Official interface | Tori scope |
| --- | --- | --- |
| Claude Code | [Separate work/personal configs and native login](https://code.claude.com/docs/en/authentication#log-in-with-multiple-accounts), [authentication and credential terms](https://code.claude.com/docs/en/legal-and-compliance) | Existing supported explicit new-chat profile selection; controller-only preference metadata. No third-party sign-in/credential copy. |
| Codex | [App-server account and rate limits; experimental account sessions](https://github.com/openai/codex/blob/main/codex-rs/app-server/README.md#saved-accounts-and-workspace-switching-experimental) | Existing supported explicit new-chat profile selection, not silent cross-user rotation. Current experimental workspace switch does not establish cross-user switching. |
| Antigravity | [Official usage](https://antigravity.google/docs/cli/commands/usage/), [terms](https://antigravity.google/terms/) | Existing supported quota source. Do not transfer OAuth records or use entitlement outside the official runtime. Multiple authenticated profile switching requires a verified supported adapter. |
| Kiro | [CLI commands](https://kiro.dev/docs/reference/cli-commands/), [interactive usage](https://kiro.dev/docs/reference/slash-commands/), [native authentication](https://kiro.dev/docs/getting-started/authentication/) | Usage unavailable; installation and sign-in not checked. No invented percentages, automatic login or cross-account switching. A supported bounded usage adapter still needs verification. |

Remote SSH/WSL workspaces cannot select a local registered account. The preview does not remove that boundary. A paired Tori host is distinct from a nested remote machine.

한국어: 각 컴퓨터별로 확인된 사용량과 사용자 지정 계정 순서를 구분합니다. 일시 중지는 Tori의 사용자 지정 상태이며 공급자의 제한과 다릅니다. 현재 실행 중인 대화나 인증 정보를 자동으로 다른 계정으로 옮기지 않습니다. 선택 가능한 계정과 사용량은 각 공급자가 지원하는 방식에서만 표시하고, 알 수 없는 값은 추측하지 않습니다.
