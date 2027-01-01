# Signed installed build identity (future native producer; blocked)

A final signed release manifest contains the SHA256 of the finished installer and
actual GitHub release/asset IDs assigned after upload. It cannot be embedded into
that same installer: changing embedded bytes changes the installer digest, and
GitHub assigns the IDs only after packaging. Do not invent a placeholder digest,
embed a mutable receipt, infer the installed channel from a numeric OS version,
or load a caller-provided identity/key from environment, user files or network.

## Prepack envelope

Before packaging, the future independently reviewed native producer signs one
identity per target and embeds its exact bytes into the immutable native build.
The envelope has exactly the final manifest's four fields (`schema_version:1`,
`key_id`, `payload`, `signature`) with canonical standard padded Base64 payload
and signature, lowercase SHA256 of the reviewed raw 32-byte Ed25519 public key,
strict bounded JSON parsing, and a **different** signature domain:

```
TORI-INSTALLED-BUILD-IDENTITY-V1\0 || exact decoded raw UTF-8 payload bytes
```

The `\0` is one literal NUL byte, not two characters. No JSON reserialization.
Exact payload fields are:

- `schema_version`: 1
- `repository`: `torisKR/tori`; `repository_id`: `1518362903`
- `product_name`: `Tori`; `app_id`: `com.toris.tori.native`
- `target`: `macos-arm64`, `macos-x86_64`, `windows-x64`, or `windows-arm64`
- `channel`: `stable` or explicit `preview`
- `version`, `build_version`, `tag`: numeric base version and immutable full
  build version/tag according to the final manifest contract (preview suffix
  `-preview.g<full-source-commit>`; stable exactly the numeric base)
- `source_commit`, `source_tree`: exact nonzero lowercase 40-hex Git identities
- `source_ci_run_id`, `source_ci_run_attempt`, `release_sequence` (official
  source CI run number), `build_run_id`: same exact authoritative identities as
  the final manifest; ID/sequence canonical positive decimal, max 2^53−1;
  attempt integer 1..1000.

There are intentionally no future artifact hashes, sizes, evidence digests,
release or asset IDs. The independently reviewed future native producer must
bind the embedded identity to the actual build and platform-signed installer
and verify embedding before release. The final installer hash then covers those
embedded bytes; no cyclic hash dependency. After exact installer upload,
`MatchInstalledBuild` compares all common signed fields and target against the
final signed release. A subsequent external signed final release receipt can be
stored separately only after independently verified download/installation;
it is not the immutable installed identity or a fallback for missing identity.

The native runtime must verify its build-embedded identity using an independently
reviewed compiled-in trust anchor, actual binary target (`GOOS/GOARCH`), and no
ambient fallback. A preview build may have numeric OS version `X.Y.Z`, so its
numeric version alone cannot prove a stable update channel. Stable updates
require same signed channel, different full source and strictly greater signed
sequence and numeric version. Preview update metadata policy additionally
requires explicit preview context and nondecreasing numeric base; the first
native UI may intentionally support only stable and refuse preview. A local
identity is not proof that an arbitrary caller-provided byte string actually
came from the running binary; production embedding/OS signing is a distinct
required gate.

`VerifyInstalledReleaseUpdate` is data-only: it verifies both envelopes, exact
independent official release/CI/source metadata and update ordering. It never
downloads, installs, executes or authorizes packaging/publication. A future
native updater still needs the actual platform signature, downloaded byte hash
and ownership checks. Production signer/trust anchor, installer producer,
embedding and actual native release remain unavailable. No release-ready or
signing capability is activated by this contract. Tests use only synthetic
in-memory Ed25519 keys and metadata; no real signing key or native installer.
