# Fresh ordinary80 + FTS image: descriptor-only review experiment

This Linux-only, private/unhooked source candidate complements the earlier
path-based review bootstrap. It is not a migration, release, app bootstrap
API, cross-language lease, or fix for populated DB writers. No one should
invoke it on a user database or promote its incomplete marker.

## Why a different fresh-only approach

The exact reviewed server module uses vendored ncruces go-sqlite3 v0.37.0,
go-sqlite3-wasm/v6 v6.5.35401; the driver exposes the reviewed serdes slice
VFS through its Serialize/Deserialize helpers. The old mode=rw SQLite open
and immutable observation reopen a path after checking metadata. A same-user
rename/replacement between check and open may cause path-based IO to reach
an unrelated inode. A general writable SQLite VFS would also need safe
journal creation/unlink, locking and directory fsync semantics on every
target. An fd-specific portable wrapper is not provided by the observed
default VFS.

This alternative eliminates named paths from SQLite for the **fixed fresh
empty schema** only. It does not claim an on-disk transaction is crash-atomic.

1. Consume the same verified owner-private, one-use advisory Linux review
   lease. Refuse nonempty, old, symlink/sidecar/unsafe/changed roots; no future
   caller can bypass the opaque descriptor using booleans.
2. Build the exact fixed ordinary80 plus message FTS schema in a dedicated
   SQLite :memory: connection; verify temp_store=MEMORY, memory journal and
   foreign keys. Reference connections also require memory temp storage.
   Commit only after existing complete catalog, empty ordinary rows, FTS
   internal state, exact incomplete marker and integrity/FK validation.
3. Bound exact page count/size to 16MiB *before* Serialize. Require serialized
   length, SQLite magic, power-of-two page size, page count and rollback
   format header. Deserialize solely into a new in-memory database and
   repeat the exact same validation. No arbitrary source DB or caller SQL.
4. Revalidate the specific leased root, open os.Root, bind its identity to
   the already held directory inode, and create only the new DBFile with
   O_EXCL. Hold this same actual owner 0600 single-link descriptor through
   all writes, reads, and fsync. No pathname is passed to SQLite and no
   second descriptor opens the file. Check exact root/file identity, bounded
   descriptor-relative inventory and expected size before each 64KiB write.
   No journal creation/deletion, rename, chmod, cleanup or truncation.
5. Sync the file and the already held directory FD. Read the exact length
   through the original file descriptor, compare all bytes, verify in-memory
   again, and repeat whole-image byte and owner/inode/size checks after
   semantic observation. Return a candidate result only if all pass.
6. The fixed markers remain ordinary80-fts-core-candidate,
   ordinary80-plus-fts-core-review-only, vector-required-unavailable, and
   the exact version-7 proposed tokenizer profile. ReadyForApp is always false.

A write or crash can leave an empty/partial/full image that cannot be retried
because the root is now nonempty; the existing Inspect gate refuses this
partial profile. Leave the artifact untouched (no repair or implicit delete).
File+directory fsync success is evidence of a sync call, not proof of atomic
crash publication or continued identity after observation. Same-user file
content writers, mutable ancestor/mount namespaces, filesystem/device
durability semantics, and all actual Go/Node writer/reader handoff remain
outside this review. This method has no support for updating populated
databases or for unsupported Windows/macOS write leases. The vendored
serdes helpers use a package-global slice VFS; the private path serializes
its own operations, but whole-app concurrent VFS registration/other callers
and process failure recovery need separate review before any product wiring.

## Reproducible synthetic tests

Only disposable owner-private roots and original synthetic failure bytes.
No application, native addon/vec0, legacy corpus, existing DB access or
network use. Run the normal package tests with explicit pinned compiler and
already reviewed module cache. Linux x64 optional detached Node probe uses
only the exact verified official v24.24.0 binary; it requires
TORI_TEST_NODE=absolute-canonical-path and verifies its exact SHA-256 before
execution. The probe reads the synthetic image bytes through stdin, not a
DB pathname, deserializes into built-in SQLite :memory:, independently
creates the reviewed reference catalog, compares exact SQL, marker rows,
empty FTS shadows, integrity/FKs and reports readiness false. Its actual built-in SQLite is 3.54.1, not the application's pinned
better-sqlite3 SQLite 3.50.2. Detached equivalence cannot
authorize that native addon, workers, vec0, any installed runtime,
platform lease or actual startup.

    cd server-go
    "$TORI_TEST_GO" test -mod=readonly ./internal/torifts
    TORI_TEST_NODE=/absolute/verified/node "$TORI_TEST_GO" test -mod=readonly ./internal/torifts -run '^TestOrdinaryImageReviewNodeDetached$' -v
