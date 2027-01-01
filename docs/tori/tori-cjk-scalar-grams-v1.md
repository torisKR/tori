# Independent Tori message FTS tokenizer candidate

**Review only, not app-ready.** This component does not replace the currently
wired tokenizers, modify a database schema/version/marker, execute an app,
or authorize migration, index rebuilding, installation, or distribution.
It must not be used on an existing Alma or version-6 Tori database.

## Exact scalar profile

The unchanged original specification is
[`tori-cjk-scalar-grams-v1.json`](tori-cjk-scalar-grams-v1.json).
SHA-256 `2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc`.
The pure Go and TypeScript implementations use the same fixed ranges and rules,
not Jieba, ICU, dictionary, model, locale, NFC or NFKC. Suffix marks attach to
a preceding CJK unit; supplementary scalars are units, not UTF-16 halves.
East Asian (Han/Kana) and Hangul families never form cross-family bigrams.
Duplicate terms and plain spans are preserved. Every accepted text is encoded
with the identical profile when indexing and preparing a query.

This is intentionally not equivalent to Jieba segmentation, Korean
morphological analysis, language detection, normalization or old ranking.

## Proposed bounded API

- `Tokenize` / `tokenize`: exact profile for valid scalar text up to 1 MiB UTF-8.
  The size limit is admission policy, not truncation or a new profile identity.
  Invalid UTF-8/unpaired UTF-16 surrogates and oversized text fail explicitly.
- `PrepareIndex` / `prepareIndex`: same profile, additionally deny embedded NUL
  (SQLite FTS ambiguity). A future caller must fail the derived-index operation
  explicitly; do not skip, truncate, discard raw messages or fall back to an
  inherited profile.
- `LiteralMatch` / `literalMatch`: at most 4096 UTF-8 input bytes and 128
  whitespace-separated emitted terms. Fixed ECMAScript whitespace set. Unknown
  modes, empty/whitespace-only input, NUL, invalid or oversized input fail.
  Quotes are escaped; the returned string is only for a **bound** MATCH
  parameter, never SQL source. No raw FTS operator, column, wildcard, prefix,
  or user-executable expression mode is supported.
- `all` requires all quoted emitted terms (may match separate contexts).
  `phrase` requires their emitted order/adjacency according to SQLite Unicode61.
  It is **not** a raw substring guarantee: punctuation/spacing may collapse,
  Latin terms match whole tokens rather than prefixes, and CJK run boundaries
  or modifier sequences can change adjacency. Punctuation-only literals can
  legitimately match no rows. FTS5 still controls its own tokenization.

The implementation is linear in the accepted input with fixed range tests.
Every input byte occurs at most three times in unigrams/bigrams (plain bytes
once), plus separators. Each CJK base scalar is at least three UTF-8 bytes,
and each nonempty plain span contributes at least one input byte; therefore
output is bounded by four times the input UTF-8 byte count. The streaming
algorithm retains at most two pending CJK units and a plain span; the JS
output chunks and the Go output buffer are proportional to bounded output.
No unbounded suffix concatenation. This bounds preprocessing and MATCH input,
not database size, ranking, worst-case query latency, or app CPU/RSS.

## Synthetic proof and integration gates

The shared fixtures cover Korean, Japanese, Chinese, Latin, mixed script,
supplementary Han and Kana, dakuten/variation modifiers, punctuation, literal
quotes, CJK partial and emitted phrase matches, and whole-token Latin.
Real SQLite tests cover exact expected result sets and a synthetic contentful
FTS table with explicit raw+derived replace/delete, failed preparation and
same-profile rebuild transaction rollback. No migration code, app or user
database is invoked.

The Go tests use the repository's pinned SQLite driver. The optional
Node 24 built-in `node:sqlite` tests require FTS5; they are not proof of the
application's separate better-sqlite3 native module or target distributions.
Run from the repository with an explicitly selected reviewed Go and Node
toolchain; the differential script is synthetic and forces module proxy off:

```sh
(cd server-go && "$TORI_TEST_GO" test -mod=readonly ./internal/toritokenizer)
"$TORI_TEST_NODE" --test tests/tori-tokenizer/tokenizer.test.mjs
python3 tests/tori-tokenizer/differential.py
```

Before any production integration:

1. Establish independently owned, fresh Tori schema, exact marker/profile and
   cross-process exclusion; existing/mismatched DB reports unavailable.
2. Integrate the identical bounded API into **every** Go and Node raw/FTS
   write, update, delete, rebuild and query path; explicit errors, transaction
   and restart semantics, no automatic migration or legacy fallback. The
   proposed SQL tests are fixtures, not production write adapters.
3. Validate the actual packaged native SQLite/FTS5 engines, schema and complete
   indexing/search path on supported targets, including broader language and
   ranking, storage/performance, restart and concurrency.
4. Review and remove/exclude inherited dictionary/model payloads and rewrite
   the exact dependency lock/build graph only after both implementations are
   safely wired. Existing binaries and locks do **not** become corpus-free
   merely because this unhooked component exists.

No partial schema or FTS marker may be represented as application readiness.
