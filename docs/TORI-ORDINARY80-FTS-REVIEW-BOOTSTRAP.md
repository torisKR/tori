# Fresh ordinary80 + message FTS review bootstrap (still blocked)

This candidate forms a real **new, explicitly owned review database**,
not an app database, migration, production write lease, or release.
It preserves the existing core-only initializer and hard preview gates.
The 42 + 34 + 4 ordinary table declarations now have one corpus-free literal
source in server-go/internal/torischema. Legacy schema wrappers and the
three reference constants delegate to exactly the same statement bytes;
legacy createTables execution order is unchanged. The independent
bootstrap does not import legacy schema, msgindex or Jieba.

## Exact candidate transaction

- Linux review lease: caller explicitly designates a freshly owned absolute
  canonical symlink-free root named Tori; root must be owned by the effective
  user and mode 0700, immediate parent also owner-controlled (not group/other
  writable). The actual directory FD is locked using nonblocking advisory
  flock and checked against the named root/parent. The opaque shared lease
  state is one-use; copies cannot duplicate authority, close invalidates all
  copies. No directory is created implicitly, no existing DB/sidecar/unknown
  entry is read or migrated. A second cooperating process cannot acquire the
  same held lock. A strict Darwin descriptor/flock/ACL source candidate is
  available for independent native review (no native OS evidence); Windows
  acquisition remains unavailable, with an explicitly nonauthorizing
  read-only boundary precursor. See [native lease review](TORI-NATIVE-FRESH-LEASE-REVIEW.md).
- Exclusive O_EXCL creation of the new main database (regular, owner mode
  0600, one link). The existing reviewed mode=rw, immediate transaction,
  foreign_keys ON, FULL synchronous, DELETE-journal path is used under the
  held descriptor; exact root/file identity repeatedly checked. The pinned
  SQLite VFS creates its temporary rollback journal 0644 with default umask:
  only 0600 or 0644 owner-owned single-link regular journal is accepted inside
  this verified 0700 root, containing only the fresh empty review bootstrap.
  Group/other writable, linked, foreign or unexpected sidecars are refused.
  Actual populated runtime journal policy is **not** verified by this.
- One transaction applies the reviewed ordinary order: 80 ordinary tables,
  132 named indexes, eight reference triggers and additive columns. Create
  the exact contentful message FTS5 table and its five engine-owned shadows,
  no map/contentless conversion or old v6 rebuild. Insert only the isolated
  Tori identity/profile markers (version 7 and the exact shared scalar digest,
  generation ordinary80-fts-core-candidate, bootstrap scope
  ordinary80-plus-fts-core-review-only, memory_state vector-required-unavailable).
  This is **not** the production generation complete marker.
- Before commit, compare the entire catalog (including internal autoindexes
  and sqlite_sequence) with exact same-engine independently instantiated
  in-memory reference, verify exact ordinary/FTS namespace/counts and
  marker rows, all ordinary rows empty, FTS shadow/internal metadata empty
  shape, foreign key and integrity checks. After commit and close, observe
  again with immutable read-only connection; any discrepancy returns
  committed-but-unverified (never app ready). If a failure occurs before
  commit, rollback schema and marker together. Leave failed placeholders,
  committed partial or sidecar evidence untouched; never auto-retry/repair or
  delete. The unchanged current Inspect gate refuses this review marker even
  with all hypothetical external evidence flags.

## What remains blocking

- memory_embeddings is a required vec0 virtual table, including when no
  embedding provider is set (memory search/write/delete/archive/sleep and
  startup assume it). The four ordinary memory tables are present; no fake
  plain table, vector extension, native addon, embedding model or provider
  has been loaded. Before a complete app schema, either verify the exact
  vector implementation and dimension/layout, or separately prove a
  disabled-memory capability that guards every actual Go/Node API, tool,
  background turn, settings and import/export path. Absence of a provider
  is not sufficient. See the [memory review](TORI-FRESH-MEMORY-ORDINARY.md).
- Distinct activity OCR and thread-title trigram FTS indexes have separate
  lazy markers and callers, not silently ready here; map/contentless FTS
  and legacy migration scratch tables are deliberately excluded. Do not run
  the inherited deferred startup index converter wholesale.
- The Linux advisory flock is real for participating processes but does
  not attest hostile same-user/ancestor/mount race resistance, actual
  SQLite opened-FD identity under a noncooperating writer, or Node/macOS/
  Windows lease handoff. The SQLite path open still requires an externally
  controlled stable root. A real launcher must retain an independently
  verified DB-bound ownership lease through every Go/Node open and
  transaction; a Node child needs authenticated capability/ownership
  handshake or single-authority DB writer architecture. Do not release
  this review lease and infer continued app ownership from a persisted
  partial marker. No production complete marker can be minted by this API.
- Both actual Go/Node boot, read/write/search/delete/rebuild callsites and
  same-transaction profile/lease checks remain unhooked. The scoped
  operation review contract does not execute SQL or grant authority. Keep
  raw JSON and extracted text consistent, preserve raw data and scope,
  reject old profiles and no automatic fallback/migration. Native packaged
  SQLite/worker/dependency closure, actual app startup and installer safety
  remain unverified. Do not present ordinary schema parity as release readiness.

## Synthetic tests only

The Go tests use newly created private temporary Tori roots, actual
cooperating child test-binary lock denial, O_EXCL race refusal, old-v6 and
unknown/unsafe root refusal, rollback at transaction boundaries, and
postcommit wrong schema/row/FTS/marker tamper refusal. Actual Go SQLite and
official Node built-in SQLite compare the same literal source catalog and
empty/constraint/rollback behavior at version 3.54.1. A separate fixture
demonstrates shared-tokenizer scoped raw/index queries on the full ordinary
schema without promoting the marker. No user data, app, legacy corpus,
native addon/vec0, model, installer or release action is used. The Node
probe invokes only the explicitly selected Go test fixture executable via
go run, with module proxy off; it creates only its own temporary synthetic
root, never an application/user path. Actual better-sqlite3 target behavior
remains unverified.

    (cd server-go && "$TORI_TEST_GO" test -mod=readonly ./internal/torifts)
    "$TORI_TEST_NODE" --test tests/tori-bootstrap/ordinary80.test.mjs

The Node test also requires TORI_TEST_GO and the already reviewed local
module cache. No actual runtime lease or application startup is established.
