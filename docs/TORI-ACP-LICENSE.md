# MCPC ACP implementation: license and source attribution

**Source attribution, not installation or release clearance.** Tori
retains portions of an ACP implementation inherited via Alma, including
the Go tool-proxy runtime. The MCPC upstream MIT license is separate
from the original Alma MIT license and is now preserved in
[`MCPC-ACP-AI-PROVIDER-MIT.txt`](acp-licenses/MCPC-ACP-AI-PROVIDER-MIT.txt).
Keep that notice whenever distributing the derived Go code or the
reviewed ACP source/package. This does not assert endorsement by MCPC.

## Exact reviewed source

- Upstream repository: [mcpc-tech/mcpc at the exact reviewed
  commit](https://github.com/mcpc-tech/mcpc/tree/abd8d50fef101dd7b930bc612f7131baa8151738).
- [Original MIT LICENSE](https://github.com/mcpc-tech/mcpc/blob/abd8d50fef101dd7b930bc612f7131baa8151738/LICENSE):
  Copyright (c) 2025 mcpc.tech; 1,066 bytes, SHA-256
  `aff38e155e1eeb850cacb4617936c7caba9b4adad0a0e581e68d7af183324505`.
- [JSR version 0.2.8 of @mcpc/acp-ai-provider](https://jsr.io/@mcpc/acp-ai-provider@0.2.8)
  declares MIT. The exact upstream
  [conversion configuration](https://github.com/mcpc-tech/mcpc/blob/abd8d50fef101dd7b930bc612f7131baa8151738/jsr2npm.config.json)
  maps that JSR package to the npm name `@mcpc-tech/acp-ai-provider`.
- A private review selected 14 text source/config files (entry module,
  package config and source modules, compared to their exact JSR-version
  copies), excluding examples, models and media. Six were byte-identical;
  eight matched exactly after reversing 15 published npm import-version
  specifier rewrites. The original source tree and JSR listing include
  a demonstration GIF; it was not downloaded, copied or included.

## Go derivative already in Tori source

The existing
[`server-go/ai/acp/runtime_code.go`](../server-go/ai/acp/runtime_code.go)
states its origin in the MCPC ACP tool-proxy implementation. It matches
the runtime string from the reviewed upstream
[`tool-proxy-runtime.ts`](https://github.com/mcpc-tech/mcpc/blob/abd8d50fef101dd7b930bc612f7131baa8151738/packages/acp-ai-provider/src/tool-proxy/tool-proxy-runtime.ts)
byte-for-byte after accounting for the single documented token field
added by the Go adaptation. The comparison evaluated no JavaScript.

The upstream source file SHA-256 is
`602cdf1dbddd51aa8dadf572c7c8c1e654ffa8b09b6008b9e7f4632c84346a56`.
The reviewed Tori Go file SHA-256 is
`d2a623f0a259e73c6adf7cd747d0489accdb9dd7e66d3426f6e7478a2f7d661c`.
The derived Go code is therefore explicitly attributed in the root
`NOTICE` even if the separate npm dependency is never bundled. The
original Alma copyright, notice and root `LICENSE` remain preserved.
No Go or Node runtime code was changed by this attribution patch.

## Exact npm package review and limits

The selected npm version is
[`@mcpc-tech/acp-ai-provider@0.2.8`](https://registry.npmjs.org/@mcpc-tech%2facp-ai-provider/0.2.8).
Its registry license field was missing, but the private exact archive
review found its included MIT license to match the immutable source
and JSR license byte-for-byte. The lock SHA-512 integrity, registry
SHA-1 and current registry signing key signature matched the reviewed
archive. Its SHA-256 is
`fb5d9e19ce1a1ad585a90ebf355cbea02992fe387ab6cae8c584eba215a6ab26`.

All 17 regular UTF-8 archive members (129,318 unpacked bytes) matched
the reviewed exact file metadata; no binary, media or model member was
present. The package had no lifecycle scripts. Its README matches
the exact source Git blob and the six declaration maps point to
reviewed source files. The provenance statement binds this archive to
the publisher's named workflow and source commit; its envelope
signature was checked relative to the supplied leaf certificate.
Full certificate-chain/transparency-log trust was **not** established.
The publisher's conversion workflow also uses an unpinned converter
version, so the generated npm JavaScript was **not** independently
reproduced byte-for-byte.

The [bounded source evidence record](acp-licenses/MCPC-ACP-PROVENANCE.json)
records these checks for review. Neither a valid local MIT notice nor
an exact package checksum establishes the licensing of every
transitive dependency, native ABI compatibility, safe execution,
credential isolation, or a distribution-ready installer. The actual
Node and Go launch, package-manager install, signing and native release
gates remain blocked. No application, SDK runtime, package-manager
install or external ACP service was executed during this review.

## 배포 시 주의 사항

MCPC 원본 MIT 저작권 및 라이선스 전문을 유지합니다. 독립 Tori 소스의
Go ACP 파생 코드에도 적용되며, npm 패키지를 제외하더라도 해당 고지를
보존해야 합니다. 위 검증은 해당 소스·패키지의 제한된 범위에만 해당합니다.
전체 의존성, 실제 앱 실행, 서명·설치 및 배포 승인을 증명하지 않습니다.
