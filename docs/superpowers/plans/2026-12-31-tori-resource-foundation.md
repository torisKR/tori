# Tori source foundation and incremental integration

**Goal:** A permission-aware, low-overhead bot workspace for indie app and game projects, derived from Alma with clear provenance.

**Architecture:** Start with a small, standard-library, real upstream-derived source slice. Make admission and measurement reproducible before importing GUI or running real providers. An independent instance owns shared room admission; the planner returns bounded lexical selections only.

**Spec:** [Product proposal](../../TORI_PRODUCT_BRIEF.ko-en.md) and [admission design](../../ROOM-ADMISSION.md).

## Gates
- Preserve the original MIT license, pinned text source manifest, and separate future asset notices.
- No upstream service identities, music, external providers, secrets, or deployments in the initial slice.
- Only synthetic first-run fixtures until source, identity, authorization and runtime boundaries are reviewed.
- Exact checkout, unit and race tests, vet, format, verified import, Linux sampler fixtures. Independently review all changes before merging a tested PR.

## Initial scope
- [x] Audit original source and third-party notices; reproduce pinned text import.
- [x] Add bounded mention planning and explicit per-instance admission profiles; test cancellation and contention.
- [x] Implement Linux process-tree sampled measurement and verify failure/inconclusive cases on disposable fixtures.
- [x] Assemble actual first-run synthetic CLI; independent combined source tests and review are required before publishing.
- [ ] Publish to independently created public repo, open PR, verify exact-head hosted CI, review, then merge only when all gates pass.

## Follow-up slices
- [ ] Bring in only further reviewed runtime source, build locally with unique data/service identities, test actual bot lifecycle without provider calls.
- [ ] Add finite pending-work bounds, queued status, cancellation acknowledgment and measured cleanup; no silently lost work.
- [ ] Add optional strict lead/mention-only routing with explicit authorization; test unknown/ambiguous/quoted/group cases.
- [ ] Render static, accessible status UI backed by real lifecycle events, not per-row polling. Do not claim full app until native build verified.
- [ ] Compare actual CPU/RSS under the same workload and versions; investigate #805 helper-only lifetime independently.
