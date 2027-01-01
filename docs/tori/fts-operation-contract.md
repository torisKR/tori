# Scoped review plans for a future fresh Tori message FTS generation

**No execution authority.** These Go and TypeScript compilers expose no
connection, transaction, database open, launcher, lease issuer or executor.
A caller's descriptive snapshot (even an exact version/profile/complete
assertion) only produces a blocked-review-plan specimen with
execution_authorized false. An empty/wrong/legacy/core-only generation,
map/contentless layout, unverified cross-language profile or missing lease
assertion returns an explicit unavailable error before any SQL is emitted.
No current production generation is accepted or created by this patch.

This is a precursor to the independently reviewed fresh ordinary schema,
shared scalar tokenizer and memory/schema work, not a substitute for them.
See [exact profile](tori-cjk-scalar-grams-v1.md) and
[exact #47 direct-text source inventory](fts-operation-callsite-inventory.json).
The latter is a 30-source/259-matched-line audit of known literal references
(including comments and review-only libraries), not an exhaustive dynamic
call graph. All code/line evidence is bound to the exact pre-change tree and
must be refreshed after integration.

## What can be planned

- **replace-message** (also per-message settle/reindex): accept bounded valid
  message/thread IDs and the exact extracted raw text; prepare the new profile
  **before** a derived delete. Require the matching raw ID/thread row and no
  same message ID under another thread in FTS. Delete only the exact ID/thread,
  then insert when text is nonempty. Empty extracted text intentionally clears
  its derived row, not its raw data. Corrupt cross-thread derived rows explicitly
  fail; no automatic repair, broad delete or fallback.
- **delete-message:** check no raw or derived same-ID row in another thread;
  delete only the exact ID/thread. The future caller must already be authorized
  to delete the raw message or derived row, including when raw is already absent.
- **delete-thread:** only fixed thread-scoped derived deletion, no raw mutation
  or global wipe. Future caller must prove the authorized raw thread identity
  and combine raw and derived work/error policy in the same transaction.
- **search-thread:** bounded literal MATCH from the shared tokenizer, bound
  verified thread ID and limit (1–50), exact raw ID/thread join to exclude
  orphans and mismatched derived rows. The caller still must verify thread
  visibility/access (incognito, bot lane, workspace, credential scope).
  Not a global search API or replacement for existing relevance/recency,
  title, snippet, pagination and access filters.

All caller text is bound separately, never interpolated into SQL. The plan
checks MUST run before writes in the same transaction, exact integer count,
not best effort. A failed precondition, tokenization, SQL step or commit must
roll back the entire derived operation; never return normal empty/success on
an unsupported profile. No raw data changes are compiled. The Go outputs
return copied args and Node outputs are frozen; neither is a security lease.
Node snapshots capture own enumerable data fields once, refusing getters,
unknown hidden/symbol fields and inherited properties; an accessor cannot
change the message ID between validation, preconditions and writes.

There is intentionally **no** rebuild-all/delete-all, v6 migration, contentless
or map converter, global MATCH, raw SQL, raw message write, FTS marker write,
or legacy fallback branch. Whole-profile rebuild, if later proven, requires
the independently verified fresh owner, complete exact raw inventory and
all-or-nothing generation state; a bounded per-message replacement is not a
bulk migration. Never route a refusal to inherited Node or Go.

## Production integration sequence, not performed

1. **Own the database before opening any writer.** Existing preview hard gate
   in Go cmd/alma-server/main.go:325, direct cmd/alma-schema/main.go:34,42,
   internal/server/server.go:2723–2832, schema/schema.go:68,83,
   store/store.go:105,125, Node database-sqlite.ts:444–538,2304 and
   server.ts:36787 must converge on one independent Tori owner/open contract.
   Existing torifts.Inspect is immutable read-only preliminary profile
   evidence; it is not an application-schema proof or process lock. Maintain
   a real externally held cross-process exclusive ownership lease, canonical
   root identity, DB file identity and revalidation of the exact opened
   connection. Fail before legacy migration, writable open, setup, cleanup,
   or sidecar creation for any old/unknown/partial database. New ownership,
   full ordinary/memory/FTS schema and generation marker must be created
   atomically by one authoritative writer, not separately by Node. No
   automatic reindex, import or deletion of existing v6 DB/raw chats.

2. **Validate the exact generation within the actual transaction.** Future
   Go and Node adapters must run matching strict marker/layout/namespace
   checks on the same connection/transaction as writes or scoped reads,
   bound to that externally verified DB identity and current lease (not a
   caller bool, string, cached stale snapshot, filename or path prefix).
   Guard ownership, version 7, exact profile digest, full generation
   complete, exact contentful layout, expected shadow tables, no triggers,
   map/contentless/orphan/pending conversion, correct runtime profile and
   both-language guards. Revalidate across restart/reconnect. A complete
   profile alone does not certify full application schema or raw/derived
   consistency. A future permit issuer needs separate review. The plan
   compiler remains a pure specimen until then.

3. **Replace every raw mutation/derived caller together.** Go
   msgindex.WriteFTS/DeleteFTS/Reindex/Tokenize, turn settle (turns/reindex.go,
   runner.go), server row/trash callbacks (server.go:760,1053,1167),
   Discord/Telegram bridges, startup recovery and strip-item IDs must stop
   using the legacy bool/ErrNode fallback on profile denial. Refactor to
   typed FTS unavailable distinct from backend deferral, preserve reference
   link/raw message semantics, and pass original extracted text/IDs from
   the same authorized raw transaction. Current WriteFTS can delete then
   insert outside a transaction; do not merely change its tokenizer import.
   Direct Go threadshttp/b31.go message/thread deletes,
   dedupe_replies.go batch deletes, schema/g444_nooutput.go recovery
   deletion and startup/fixture.go are separate paths; eliminate direct
   map/contentless/unguarded SQL or keep fixture entry disabled. Bulk delete
   must prove each raw ID/thread scope, not concatenate unchecked IN clauses
   or silently ignore failures.

4. **Remove old initialization and deferred schema writes from the new
   path.** Go schema/migrations.go:18–192 performs v6 drop/rebuild/recovery
   purge, and startup/fts_indexes.go creates/backfills map, systematically
   reaps orphan FTS rows and converts contentless. server.go:2990 launches
   deferred FTS. In Node, database-sqlite.ts:3118–3310 init/rebuild,
   3361–3609 map checks/cache/write/delete/thread delete, 6087–6194
   deferred map/contentless and server.ts:37308–37321 must not run those
   paths for the proposed profile. Preserve unrelated title/OCR/memory
   indexing separately; do not blindly disable all deferred schema work.
   No legacy map/contentless fallback, no DROPs, and no automatic repair.
   Shared schema and preflight must remain consistent across both languages.

5. **Node raw mutations and settlement.** database-sqlite.ts:2556,3542–3559,
   5390,5499,5858,5931,6511,6540–6591,7318,7354 are direct derived callers
   (deletes, imports, insert/update/restore/trash and settle). server.ts
   raw stream updates use skipFtsIndex and later reindex. Preserve
   that intentional batching only with explicit index consistency/error
   state; no pretend successful search of stale data, no silent skip or catch
   that hides profile refusal. Future writes must take the verified profile,
   exact derived plan preconditions and same transaction; raw JSON parsing
   and text extraction parity (including malformed/lone-surrogate handling),
   references, message IDs and lifecycle semantics need independent QA.

6. **Search privacy and fallback.** Go threadshttp/search.go and
   messagesearch.go legacy CJK conditional/tokenizer.ForIndex, including
   ftsTerms fallback and ALMA_NODE_SEARCH_CJK, must use the same literal
   profile for all accepted text, not just BMP CJK. Node searchThreads
   database-sqlite.ts:8109–8134 and downstream consumers must match.
   Preserve existing workspace, incognito, bot-lane, permissions,
   title/snippet/ranking/pagination logic in a separately reviewed global
   route; this scoped specimen alone cannot stand in for it. Unsupported
   generation is explicit unavailable/reindex-required, e.g. 503, not an
   empty result or fallback. Keep title/OCR search modes distinct.

7. **Only after both paths are safe, exclude inherited corpus from release.**
   Go internal/tokenizer/tokenizer.go imports internal/jieba, carries
   JiebaEnv=ALMA_NODE_JIEBA, and returns a legacy bool that can route work
   to Node. Replace all its production callers and old fallbacks with the
   shared typed preparation/query contract and review the exact go list
   -deps and source build inventory. The old embedded dict.txt.gz and
   hmm.model.gz Git blob IDs/sizes are in the inventory; no corpus bytes
   are required for this proof. Do not treat earlier Go binaries as
   data-free. Node electron/tokenizer.ts is the old jieba-wasm import;
   remove only after all callsites use the new profile. Recompute the lock:
   root package.json dependency, importer lines 173–175,
   jieba-wasm@2.4.0 package 4587–4588 and snapshot 11664; verify no remaining
   references and no unrelated lock changes. No package tarball/embedded data
   need be acquired. Any source/asset removal needs separate rights/scope
   review. No dependency/lock/payload change is part of this patch.

8. **Release gate.** Verify actual complete schema and runtime profile in
   the packaged native SQLite/Node/Go engines, same-transaction raw/derived
   rollback/crash/restart, cross-process lock and TOCTOU, full message
   extraction/query parity and access controls, resource limits, no corpus
   graph, actual native deps and license review. Keep all existing
   source-preview/installer/CD gates disabled until full evidence.

## Synthetic testing only

The shared exact vectors bind both compilers' fixed SQL, checks, bound
parameters, errors and non-executable status. Separate test-only SQLite
interpreters exercise those inert specimens in a transaction to prove wrong
raw/cross-thread derived IDs reject before mutation, injected failure after
delete rolls back, unsupported snapshots emit no operations, orphan or
mismatched-thread hits don't escape the scoped raw join, and derived clearing
and delete do not change any raw fixture row. No FTS profile/generation marker
or production permit is ever minted. The Node test uses the official
Node 24 built-in node:sqlite, not the actual application's better-sqlite3
addon. The Go test uses the pinned repository SQLite driver. Neither test
runs the app, user data, raw migration, native addon or installer.

Run after the separately reviewed shared tokenizer files are present:

    (cd server-go && "$TORI_TEST_GO" test -mod=readonly ./internal/toriftsop)
    "$TORI_TEST_NODE" --test tests/tori-fts-op/plan.test.mjs

### Typed logical-ID alias guard (review-only)

SQLite FTS5 UNINDEXED columns do not inherit the raw table's TEXT affinity.
In synthetic actual Go/Node SQLite, a derived INTEGER `123` with an old
thread survived a text-ID `"123"` replacement when only `message_id = ?`
was checked. The scoped check now compares `CAST(message_id AS TEXT)` for
the requested logical ID, requiring TEXT storage and exact thread before
writing. The ordinary raw TEXT primary key is checked by both the exact
TEXT ID and exact BLOB bytes (indexable probes, no full raw-table CAST).
Replacement checks both the required raw row and absence of raw aliases.
Thread deletion refuses malformed storage in the requested logical thread.
Scoped MATCH additionally requires TEXT on both sides of the raw/derived
join; it does not heal, coerce, migrate or delete a malformed row.

These checks are not a global consistency scan. The future complete-generation
initializer/writer must establish a global typed-ID and uniqueness invariant,
review all raw/derived scopes, and preserve it in the same transaction under
the actual DB-bound lease. FTS UNINDEXED scoped predicates already traverse
index rows; CAST narrows the logical check, not a promise of indexed lookup
or measured runtime performance. Unrelated malformed rows cannot authorize
repair or a release. All plans remain blocked and inert.
