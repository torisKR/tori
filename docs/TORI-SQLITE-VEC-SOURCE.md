# Exact SQLite vector extension source prerequisite (native build still blocked)

Tori's existing shared memory format requires **sqlite-vec 0.1.7-alpha.2**.
A plain BLOB column, pretending that memory is initialized, or disabling
memory silently is not a compatible replacement. This prerequisite changes
no production startup, database, feature or readiness gate.

## Source pins

The selected source was independently acquired as **text-only exact Git
blobs**, not npm binary packages/archives. The existing Tori
[non-audio supplement](non-audio-supplement.json) already records the Go
translation's C origin and original MIT/Apache notices. The same exact
305,219-byte C Git blob `3cc802f069f4a304d9580a40e651d7ec0a6fb32c`
is present in both immutable upstream source trees:

- [sqlite-vec v0.1.7-alpha.2 commit](https://github.com/asg017/sqlite-vec/tree/bdc336d1cf2a2222b6227784bd30c6631603279b):
  C SHA-256 `b01013b29c27981f4036286e7d1411a5bb8887fd6e1fd704023f96ddee091ab8`.
- [Go bindings v0.1.7-alpha.2 commit](https://github.com/asg017/sqlite-vec-go-bindings/tree/944dcafcb2324dc558af00b9336bcd22756a8ea9/cgo):
  exact generated header blob `16c6ad13b81a450f9846ce7f812e6a520f82d515`
  SHA-256 `23a6a4a22ece29e1ac96a84b9ce88ec2e8bd6a0e5e55e531852537e096f338d8`.
  It matches the upstream pinned header template with six exact version,
  date and commit metadata substitutions; preserve the original header,
  rather than generating it with a new date.
- Original upstream [MIT](https://github.com/asg017/sqlite-vec/blob/bdc336d1cf2a2222b6227784bd30c6631603279b/LICENSE-MIT)
  and [Apache](https://github.com/asg017/sqlite-vec/blob/bdc336d1cf2a2222b6227784bd30c6631603279b/LICENSE-APACHE)
  notice bytes match the existing reviewed Tori notices exactly. Preserve
  both. The Git source identities were observed, not upstream signature
  attestations. No claim is made that every Go binding repository file or
  opaque platform npm package shares this selected-material proof.
- [better-sqlite3 12.2.0 source commit](https://github.com/WiseLibs/better-sqlite3/tree/0380025df4ba3547a24c3d340263131c07179cdf):
  exact previously reviewed embedded public-domain SQLite 3.50.2 headers
  `sqlite3.h` and `sqlite3ext.h` (and original MIT license). This is the
  host SQLite extension API header version, not a Node addon ABI.

The exact lock's `sqlite-vec` wrapper metadata declares “MIT OR Apache”
and placeholder repository, without linked immutable gitHead. The wrapper's
platform-specific lock rows are optional dependency resolution entries, **not**
optional memory runtime requirements. This alternative builds reviewed
upstream source; it is not a lock-identical npm binary artifact claim.

## Read-only inputs, private source materialization

`scripts/tori_stage_sqlite_vec_source.py` materializes only exact pinned
UTF-8 source/headers/notices from separately provided reviewed source roots.
It acquires no package/archive and cannot invoke a compiler. On Linux use
canonical absolute disjoint roots and an existing owner-private output
parent; output must not exist. The exact audited Tori package/lock and
notices must also match. A later modified lock/package requires reviewed
re-binding, not a runtime override. The manifest records the audited
source tree, not proof that the current entire checkout was verified.

```sh
python3 -B scripts/tori_stage_sqlite_vec_source.py \
  --target macos-arm64 \
  --vec-root <reviewed-raw-upstream-text-root> \
  --sqlite-root <reviewed-better-sqlite3-source-root> \
  --tori-root <exact-audited-source-root> \
  --output <fresh-private-source-stage>
```

Windows x64 is the other recognized target. Owner-controlled source roots,
single-link regular files, exact SHA-256 and Git blob IDs, no symlink/mount
aliases, handle-relative traversal, exclusive output creation, original
notice preservation, exact header substitution and readback are checked.
No output is created before all inputs are verified. Any later failure leaves
a quarantined private partial directory rather than deleting existing data.
This assumes stable owner-controlled Linux roots, not a hostile same-user
ancestor/mount-race sandbox or native Windows reparse attestation.
The output is nine inert text files plus a source manifest. Its
`native_compiled`, `native_runtime_verified`, `release_ready` and
`planned_compile.compile_authorized` are always false. Synthetic test
injections cannot emit a production source-verified receipt.

## Actual runtime contract and why ordinary BLOB is not compatible

- Go [schema](../server-go/internal/schema/memory.go) and Node
  [memory service](../electron/memory-service.ts) create exactly
  `CREATE VIRTUAL TABLE ... memory_embeddings USING vec0(memory_id TEXT
  PRIMARY KEY, embedding FLOAT[1536])`. Initial empty-table dimension
  adjustment and full rebuild use the same vec0 DDL.
- Node memory create/update/rebuild and Go memory create/update/words/rebuild
  pass JSON vector text; vec0 converts that to little-endian float32 BLOB.
  The ordinary BLOB affinity stores the existing text unchanged. A strict
  BLOB schema rejects those existing inputs instead. Go search checks the
  actual stored length against `4*len(vec)`; Node sleep reads float32 bytes.
- Node search uses `1 - vec_distance_cosine(embedding, ?)` with threshold
  and user/activity scoping. Go's [optimized scan](../server-go/internal/memories/embed_scan.go)
  reads the exact vec0 chunk, validity, row-ID and vector chunk shadows,
  retaining score/tie order. Ordinary-table replacement loses that format.
  Go cosine preserves architecture-specific float32 contraction/rounding
  matching native vec0; a zero norm is NaN/SQLite NULL, not a hit.
- Shared writes include restore, update, delete/clear, sleep, auto-extraction,
  vector-fill and activity cleanup. Both processes share schema/transactions.
  Changing storage, dimension checks, model rebuild, float conversion and
  search order would require a separately tested two-language redesign,
  a new fresh profile and a real migration. Current no-embedder behavior
  is not permission to remove the vector table.
- The existing lazy Go name-only readiness check in
  [lazy.go](../server-go/internal/server/lazy.go) is insufficient:
  an ordinary table of that name makes the query succeed while vector
  search/shape are unavailable. Never use it as complete readiness proof.

The pure Go synthetic contract tests reproduce all three incompatibilities
without loading sqlite-vec, Node, FTS, an app, or a file database:

```sh
cd server-go
go test -mod=readonly ./internal/torivecproof
cd ../scripts
python3 -B -m unittest -v test_tori_stage_sqlite_vec_source
```

The separate Go sqlite-vec translation is already source-generated from the
same release, but its build strips mutex calls/adapts errno/destructor,
uses `SQLITE_CORE`/`SQLITE_VEC_OMIT_FS` and translates a Wasm side module.
Its approved generated `vec.dat` is not the native extension and cannot be
loaded into Node.

## Target-native source build and validation still required

Use the exact original text inputs and independently pinned compiler/SDK.
The upstream pinned Makefile loadable target uses
`-fPIC -shared -Wall -Wextra -Ivendor/ -O3`. The source-only plan translates
the include path to the exact reviewed host SQLite headers, with
`-mcpu=apple-m1 -DSQLITE_VEC_ENABLE_NEON` on macOS ARM64 as upstream;
Windows x64 uses the pinned target-native compiler without ARM flags.
Minimum OS/architecture/SDK/toolchain compatibility and floating-point
behavior need actual target proof. Do not use `-ffast-math`,
`SQLITE_CORE`, `SQLITE_VEC_STATIC`, an ambient system SQLite library or
the Go WASM rewrite. Do not execute the historical Makefile; it includes
other release/build actions.

Build target-native `vec0.dylib` or `vec0.dll`, verify executable format,
architecture, exact export `sqlite3_vec_init`, SQLite extension API
pointer-table linkage (no separate system SQLite), allowed dynamic
dependencies, exact digests, platform signature and ownership. The
better-sqlite3 12.2.0 C++ `JS_loadExtension` accepts an explicit second
entrypoint argument: a future independently reviewed Node loader should
use only the exact manifest-owned absolute leaf and
`sqlite.loadExtension(verifiedPath, 'sqlite3_vec_init')`, not ambient
`require.resolve`, app.asar, path search or fallback. The separate NumPy and
static-blob initialization entrypoints are not the memory module.

First test a fresh synthetic in-memory native SQLite host using the exact
SQLite 3.50.2 ABI, then independently test the actual target better-sqlite3
addon built for the official Node 24.24.0/ABI 137. Verify `sqlite_version()`,
`sqlite_source_id()`, `vec_version()`, `vec_debug()`, exact fresh vector
DDL/shadows, JSON→BLOB conversion, dimension mismatch, update/delete,
rollback and zero-norm/threshold/tie results. Then prove alternating and
concurrent Go/Node writes on a new owned synthetic DB, exact shared shadow
layout and bit-level cosine parity on each target architecture, scoped
memory operations, and actual startup/readiness. Existing upstream
interop tests reference a held fixture script; reconstruct a new synthetic
harness instead of fetching or executing held testdata. No corpus,
provider, user DB or credential is needed for these proofs.

No native binary, installer, update, package manager publication or
production memory readiness is authorized by the source materializer.
