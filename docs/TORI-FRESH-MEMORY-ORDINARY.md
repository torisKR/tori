# Fresh ordinary memory schema review (not runtime-ready)

This prospective fragment was reviewed against the exact #47 source tree
`76e6ae484779a34059b3391d490c68f099ae3e2b` (private readback commit
`defd15f0984a9f9207a3b6bb6f08dd2f8d376eea`; same tree as merged main
`8dc64ab`). It is cumulative **test evidence** on the independently reviewed
76-table ordinary candidate, not an active migration, application startup,
release flag, or a usable memory database. No current production caller
uses `freshMemorySchemaDDL` or `freshMemoryBootstrapGate`.

## Exact ordinary fragment, and the missing required vector runtime

`server-go/internal/schema/memory.go:16–96` and
`electron/memory-service.ts:224–339` declare four ordinary tables:
`memories`, `memory_metadata`, `memory_archive`, `memory_sleep_runs`.
The existing fresh `memory_sleep_runs` definition already contains
`input_tokens` and `output_tokens`, so their two conditional legacy ADDs
must not run on a fresh profile. The shared `memories.user_id` ADD and its
index are applied once. Seven initial memory indexes plus that user index
and the shared ordinary deferred `idx_memories_user_updated` index
(`server-go/internal/startup/fts_indexes.go:157`,
`electron/database-sqlite.ts:6042`) give nine named memory indexes. The last
index is created in the fresh empty plan, not by invoking the inherited
background optimization or ANALYZE paths.

The actual source also requires **`memory_embeddings` using `vec0`,
`memory_id TEXT PRIMARY KEY`, `embedding FLOAT[1536]`**. That exact default
virtual-table declaration is preserved as source-comparison evidence only,
not in the executable ordinary SQL slices. It was not created, queried,
emulated, loaded, downloaded, or used as a normal table. Its actual ABI,
shadow layout, dimension changes, driver and cross-language behavior are
not proven by ordinary SQLite. An absent embedding provider does not mean
the virtual table is optional: Go's existing no-embedder contract test
(`server-go/contract/ct_memory_without_embedder_test.go:48,82`) still
expects real `memory_embeddings_rowids`; write/delete/restore/search
and sleep own both sets of rows. The prospective gate therefore returns
an explicit unavailable error until the required independent vector runtime
and full owned schema are reviewed. It does not turn off memory or unrelated
core features in production or introduce a substitute search mechanism.

The isolated actual pure-Go SQLite fixtures create the approved 76 ordinary
tables plus these four ordinary memory tables in one synthetic transaction,
with all 132 named indexes and eight existing reference triggers. Candidate
memory literals are independently bound to the actual Go AST strings and
Node source literals. Both fresh fixtures' complete stored SQLite schema
matches; no rows or metadata are seeded, no FTS/vec0/production completion
marker appears, and an injected late failure rolls back the entire schema
in both memory-literal orders. Tests check the memory thread `SET NULL` FK,
nullable user ID, archive's original non-FK thread ID, required fields,
zero sleep counters, metadata primary key, and ordered user/update index.
A new explicit temporary `Tori/chat_threads.db` with only this ordinary
schema is rejected by the existing immutable profile preflight without
changing its bytes or creating sidecars. There is **no user DB, provider,
embedding, account, network, Node application, native addon, or app launch**.

## Required future integration gates (observed at this exact source)

The following are actual existing callsites, not operations performed by
this patch. The current direct Go/Node/native hard launch gates must remain
closed until a complete independent bootstrap and process stage are proven.
If a future design explicitly permits a running profile with a temporarily
unavailable memory subsystem, it must propagate that state rather than
pretend memory is ready, empty, or successfully rebuilt. These gates are
not implemented by this ordinary-only proof.

| Existing callsite | Required integration behavior |
|---|---|
| `server-go/internal/schema/schema.go:58–85`, `internal/store/store.go:105–138`, `internal/store/driver.go:39–50` | The inherited schema path opens via `store.Open`/`CreateIncremental`; `newConnector` registers sqlitevec and FTS5 on every connection. Do not call this as a fresh-memory fallback or open a legacy DB. Establish owned exclusive fresh root, exact schema and independently verified vector implementation before writable open; retain original data otherwise. `createMemoryTables` executes the old vector DDL between the first and subsequent ordinary table CREATEs and catches errors, so the ordinary table inventory or migration success code alone cannot certify memory readiness. |
| `electron/database-sqlite.ts:525–555`, `electron/memory-service.ts:189–222` | Delayed `initializeMemoryAndEmbeddings` calls `MemoryService.initialize`, sets sqlite/Drizzle references before sqlite-vec load and catches availability failure. On failed memory initialization, local embedding service initialization still runs; its `initialize` at `electron/local-embedding-service.ts:282–286` creates an embedding-model cache directory. Gate each independently **before** any addon load, writable handle, scheduler, cache or model operation; no import of legacy paths. |
| `server-go/internal/server/lazy.go:712–721`, `internal/memories/readiness.go:56–87` | Go lazy `memoryState` presently reports initialized based on name-existence of `memory_embeddings` in `sqlite_master`, and otherwise bridges to Node. `Readiness` caches successful status by child epoch. Replace name-only eligibility with the independently verified owned-profile/vector/runtime generation readiness, revalidate on child/DB change, and fail explicitly unavailable without waking or forwarding to an unverified child. Do not trust ambient kill switches as stage authority. |
| `server-go/internal/memories/memories.go:146–173`, `writes.go:64–69`, `retrieve.go:152–222`, `extract.go:100,166`, `words.go:232–287` | The Go memory HTTP handlers and turn retrieval/extraction use readiness/DB access; error paths may defer to Node or use lexical fallback after no embedding provider. Missing/unreviewed **runtime schema is different from no provider or an empty index**. Gate direct paths and fallbacks before SQL reads/writes, provider probes/warm/rewrites/dedup and background vector filling/extraction. Preserve established no-provider semantics only after the actual vector stage is valid. |
| `server-go/internal/memories/writes.go:248–266,424–455`, `rebuild.go:311–323`, `embed_scan.go:35,60,101`, `sleep.go:886,933,1591–1615`, `internal/server/server.go:2481–2525,3006` | Actual write/delete/rebuild/query/sleep paths and shadow accesses require vec0. No ordinary-table substitute, manual shadow manufacture, dimension recreation or rebuild fallback. Prevent scheduler construction/use and interrupted-run healing/provider activity while unavailable; preserve existing preview background denial. |
| `electron/server.ts:8990–9019,35841–35955,36034–36093,36280–36480`, `electron/memory-service.ts:416–432,826–856` | Not all Node memory handlers or methods check `isReady`; methods can see initialized sqlite/Drizzle handles even after native extension failure. `rebuildEmbeddings` on an empty memory table can set stored model and report success before requiring vectors. Explicit memory-unavailable status (`ready:false`, `initialized:false`, reason) is separate from ordinary empty rows. Gate the memory route group, read/write/rebuild/archive/sleep methods, direct REST local model list/download/delete/progress and native UI status/error interpretation. No model downloads or silent success. |
| `electron/server.ts:20938–20998`, `electron/go-b76-bridge.ts:23`, `server-go/internal/nodebridge/memories.go:14–44,103–132` | After existing bridge authentication, memory status must report truthful unavailable; embedding, rebuild-progress, sleep-node/LLM bridges must refuse while unavailable before provider lookup or text transmission. Do not forward through the generic Node fallback or infer authority from authenticated bridge alone. |
| `electron/server.ts:26584,26636,27329,27733`, `electron/tools/{recall.ts:158,operateMemory.ts:80}`, `electron/services/activityAnalyzer.ts:485`, `electron/memory-sleep-service.ts:318–319` | Turn automatic retrieval/extraction, tools, activity-derived memory and sleep need the same shared capability gate; ordinary rows do not imply provider or memory service readiness. No hidden background egress, fake empty result, or memory operation on existing user content. |
| `server-go/internal/settings/service.go:126–137`, `electron/memory-service.ts:400–410`, `internal/dataexport/dataexport.go:420–448`, `electron/server.ts:46506,46862` | Settings/model switch catches missing-table SQL as “no vectors”; data export can emit an empty `memories` array when readiness is false; Node import/export conditionally skips memories. Treat unavailable distinctly from verified zero rows/omission and preserve user data; require an explicit supported export/import contract, never let a partial schema silently change model settings or drop memory data. No automatic legacy import. |

The remaining *nine* source-declared tables outside this 80-table ordinary
candidate are not interchangeable with fresh ordinary DDL:

- **`memory_embeddings`** is the required vector virtual table discussed above.
- **`messages_fts`, `fts_metadata`** require the separately reviewed
  tokenizer/FTS profile, owned transaction and complete-generation gate;
  the corrected isolated FTS core is still `core-candidate-complete`, not a
  production marker. Inherited `server-go/internal/schema/migrations.go:22–71,125–154`
  and `electron/database-sqlite.ts:3118–3258` create/rebuild version-six FTS
  and touch markers; do not call them on a prospective version-seven profile.
- **`messages_fts_map`, `messages_fts_new`** belong to deferred map/contentless
  conversion (`server-go/internal/startup/fts_indexes.go:262,499–569`,
  `electron/database-sqlite.ts:6087,6152–6176`). They cannot be promoted as a
  substitute for the reviewed first-release contentful layout or auto-run
  after a new profile is created.
- **`activity_ocr_fts`, `chat_threads_title_fts`** are distinct lazy trigram
  FTS indexes with their own markers, write/read/purge and fallback paths
  (`startup/fts_indexes.go:586–691,782–843`,
  `electron/database-sqlite.ts:6207–6238,6327–6366`,
  `internal/activity/activity.go:547`, `activity/recorder/store.go:376`,
  `internal/threadshttp/search.go:392`). Their actual engine semantics,
  readiness flags and fallback behavior require separate review. Do not run
  `RunDeferredFTSIndexes` (or the Node equivalent) wholesale; other marker and
  activity snapshot-stat mutations are present too.
- **`providers_new`, `mcp_oauth_tokens_new`** are legacy migration scratch
  names (`schema/migrations.go:257,602`,
  `electron/database-sqlite.ts:2451,2951`), not fresh persisted schema.

No complete marker should be written until a single owned transaction and
actual Go/Node integrated behavior prove the full required fresh profile,
including vector and tokenizer work. The validated new ordinary SQL is a
small prerequisite, not permission to release an installer.
