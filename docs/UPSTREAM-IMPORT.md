# Alma provenance and import boundary

Tori's first local source slice is a deliberately small derivative, not a
complete desktop/mobile application or a wholesale Alma mirror. Original
source: [yetone/alma at pinned commit](https://github.com/yetone/alma/tree/4d1aee9d12f1e716472a132b5aed1176fd628243).
The original [MIT license](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/LICENSE)
is copied without modification. The inherited parser and selected helper/test
functions use only Go's standard library; the reduced profile and validation
wrapper do not import Alma persistence or networking.

## What is inherited

| Output | Upstream source |
|---|---|
| `LICENSE` | complete, identical |
| `internal/bots/mentions.go` | complete `server-go/internal/bots/mentions.go`, identical |
| `internal/bots/mention_helpers.go` | `registry.go` lines 1604–1654, pure helpers, package/import heading added |
| `internal/bots/mentions_upstream_test.go` | `mentions_test.go` lines 1–110, four pure unit tests; database-backed integration test omitted; three alignment spaces added for Go 1.26 gofmt |
| `internal/bots/mention_test_helpers_test.go` | `orchestrator.go` lines 890–896, pure test utility, package heading added |

See [UPSTREAM-IMPORT.json](UPSTREAM-IMPORT.json) for the exact Git object IDs,
SHA-256 digests, and transformation details.

`PlanMentionDispatch` is a Tori-specific validation layer: explicit mentions
only, maximum six selected bots per call, no more than 128 candidates, 16,384
UTF-8 message bytes and 128 bytes per identifier/name. It rejects duplicate IDs
and never starts processes, contacts providers, or executes a task. Execution
must have its own authorization, admission, timeout and cleanup rules.
Alma's original `ExtractMentionedBots` is preserved inside the package for
provenance and behavior testing, not presented as a hardened external endpoint.

## Reconstruct or verify

The verifier has a fixed five-path allowlist with size, Git blob, and SHA-256
checks; it never executes upstream files. Offline (preferred) with source
files already obtained and verified:

```sh
python3 scripts/import_alma.py --source-dir /path/to/reviewed-source
```

With explicit consent to retrieve those five pinned text files:

```sh
python3 scripts/import_alma.py --fetch
```

Use `--materialize` only to create missing imported files. It refuses to
overwrite different files, and rejects symlink destinations. Updating the
upstream pin or file list requires reviewing the new source and hashes first.
It does not run a Git clone, download audio/visual assets, install dependencies,
execute hooks, deploy anything, or publish code.

```sh
go version   # Go 1.26.0 pinned to match the Alma server's declared toolchain
GOTOOLCHAIN=local GOPROXY=off go test ./...
```

## Explicitly excluded (not silently redistributed or re-licensed)

- All audio, video, voice samples, music/notation/arrangement code (including
  mobile Christmas music and live-coding/Strudel), model data and unreviewed
  binary assets. No audio assets were fetched for the import.
- Logos/icons, sponsor/referral material, trademarks, provider imagery, fonts
  and other third-party visual assets. New Tori branding is independent.
- Components requiring distinct license review: upstream's
  [third-party notices](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/desktop-native/THIRD_PARTY_NOTICES.md)
  identify Strudel (AGPL-3.0-or-later), elkjs (EPL-2.0), Twemoji graphics
  (CC-BY-4.0), Apache-2.0, MIT, BSD and Unicode-licensed components.
  The MIT root does not change those licenses.
- Desktop/mobile GUI, server persistence/services, herdr runtime, relay,
  share-server, original update and release mechanisms; they have not been
  imported or built in this slice.
- Upstream release/deploy/AI postmortem workflows, sponsor, signing,
  Firebase/APNS/keychain identities, cloud configuration and other live
  third-party service identifiers. No upstream service credentials or endpoints
  are enabled. Future imports need independently configured, authorized
  infrastructure and a tested local-only default.

This record is engineering provenance, not a legal warranty. Before expanding
the import or distributing binaries, audit each addition's rights,
notice/source obligations, assets, dependency versions, and runtime data
flows. Keep upstream attribution clear.
