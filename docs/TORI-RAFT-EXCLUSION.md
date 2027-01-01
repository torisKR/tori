# Raft integration excluded from independent Tori
**Raft는 독립 Tori 빌드에서 사용할 수 없습니다.** This is an optional
external-agent integration, not Tori's own bots, room admission, or
multi-agent teamwork. The latter features remain separate.

The upstream Alma source is under MIT; the imported package dependency
`@botiverse/raft-sdk@0.42.0` has custom SPDX metadata
`LicenseRef-Raft-License`. A separately reviewed upstream [license at
Raft source commit 7745d783](https://github.com/botiverse/raft-source/blob/7745d78334d74597ab0ac28996898be0036bf9a9/LICENSE)
had SHA-256
`e63f849188ad291bae89b18013f062a5b569355d69274517df7ebb3bef8f39fa`
and includes non-competing and server deployment/service restrictions.
Do not treat it as an ordinary permissive MIT dependency. No exact registry
Git revision/attestation or package-only license was independently
established. This is a conservative exclusion of a rights-uncertain
dependency, not a legal determination of infringement. No SDK tarball,
SDK code, provider credential or external Raft service was fetched,
installed or executed for this change.

## Scope of removal

- Node has no Raft SDK import, bridge construction, boot/start, settings
  restart listener, shutdown or ownership fallback. The old module
  retains only three pure historical-message formatting helpers from the
  upstream MIT source; it imports nothing and does not call a service.
  The root package's direct Raft SDK dependency and only its exact
  importer, package and snapshot lock entries are removed. Unrelated
  dependency metadata is unchanged. No package-manager install or lock
  regeneration was performed.
- The Go product server no longer links/imports the inherited optional
  `internal/raftbridge` package, constructs a bridge, reads its home or
  config for its own service, registers a settings callback, boots or
  stops it. Persisted `raft` settings are not a Node lazy-wake reason.
  Inherited Go/Node Raft ownership variables are stripped rather than
  reactivating it. Historical upstream MIT Go protocol implementation
  and its unit-test source, and the old standalone Node status-reporter
  source, remain unlinked to the product. They are not alternative
  integration entrypoints or a method to bypass Raft's license.
- Direct Node and Go status handlers and known-channel listing for the
  Raft platform return HTTP 503, error code `raft_unavailable`, instead
  of reporting a disconnected agent or reading historical mappings.
  The existing source-preview HTTP policy continues to deny the whole
  `/api/raft` prefix earlier with its generic 403 response; it is
  deliberately not weakened. An unavailable route never starts an
  external agent. Existing unrelated routes and preview denials remain.
- The native Raft settings tab shows an unavailable notice rather than
  a credential field, provider link, toggle, polling, model or
  binding controls. Existing settings, credentials and historical
  mappings are not deleted, migrated or rewritten by this change.
  Existing general preview settings restrictions remain. This does not
  establish a new secure storage or credential-redaction guarantee.

## Verification boundary

Run the source tests without importing the app or an SDK, contacting a
provider, or installing dependencies:

```sh
node --test tools/test_tori_raft_exclusion.mjs tools/test_tori_node_*.mjs
```

The selected synthetic Go tests can check the unsupported status, legacy
ownership variables, lazy wake behavior, and channel-list rejection
before database access. Use only the reviewed offline Go module cache
and a synthetic HOME, never a live server or user database.

This is a source and dependency-resolution exclusion. Regenerate and
independently review the exact Node compile source/edge and dependency
inventories after applying this change to the reviewed main source.
Require that neither Raft SDK nor its bridge/status reporter enter the
runtime bundle or native package, and that the Go product dependency
graph excludes its legacy service implementation. Existing independently
blocked backend, install, signing and publication gates remain blocked.
There is no claim of actual installability, Raft functionality, or full
redistribution clearance for other dependencies.
