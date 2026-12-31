# Tori native usage cockpit (preview)

The desktop quota popover now uses an opaque, bordered panel instead of
the inherited frosted-menu backdrop. The server/host label, quota title,
reporting provenance, last server response and incomplete or unavailable
states are easier to distinguish. The existing window percentages still
mean **remaining quota**, not percent used. Five-DIP meters and flexible
label/reset columns adapt to the viewport; the panel remains scrollable.
Static Tori meter colors appear on the stock light, dark and soft-dark
popover surfaces; other surface colors retain their previous meter behavior.

The quota source may aggregate other computers: the heading is not a
verified physical-device or account identity. Last server response means
transport response time, **not** a provider's observation time; the
existing per-row `AsOf` remains separate. Cached, disconnected, pending and
denied states retain their meanings. Kiro terminal status does not establish
installation, sign-in or usage, and no unsupported Kiro percentages are
introduced. The existing account/window pins, refresh, visibility and remote
permission boundaries are retained. This change adds no source fetch, poll,
background timer, credential access, route, account-switch control, persistence
or continuous animation. Existing polling, event-driven tooltips and popover
lifecycle remain.

## Synthetic native-renderer evidence

A local isolated Go 1.27.3 run at exact Tori baseline
`c9aea2272c93e4a7aa301b5af0286db0b273030b` and the visual candidate
compiled the actual platform-selected desktop production Go files with
Mygo headless UI tests, using synthetic observations and the existing local
HTTP fixture. No real provider, credential or recording service was used.
The earlier `menuPanel` implementation in `overlays.go` is byte-identical
to the pinned Alma import (`4d1aee9d12f1e716472a132b5aed1176fd628243`).

| Headless renderer measure | Before | Visual candidate |
| --- | ---: | ---: |
| Quota panel backdrop-reading scene effects (light and dark) | 1 | 0 |
| Light provenance text / sampled background luminance contrast | 3.63:1 | 7.66:1 |
| Dark candidate provenance text / sampled background contrast | — | 7.02:1 |
| Scoped top-level tests passing (all selected, including known Kimi failure) | 10/12 | 12/13 |

The comparison used 2400 × 1640 synthetic full-window images rendered
at 1200 × 820 logical DIPs. The legacy 460-DIP sheet clipped the final
balance row from the viewport; the original `TestQuotaGlance` failed its
hover-pin step. The viewport-bounded candidate exposes that row and
passes the existing full integration test (including refresh, account and
window pins, Escape, narrow/wide footer, Herdr, Chinese dark theme,
Turn off/Undo and hidden state). The additional light/dark focused
`TestToriQuotaCockpitPresentation` passes, including narrow Korean,
Japanese and Russian labels/percent bounds, pending/stale/disconnected/
denied states, independent Kiro evidence and a settled panel with no
pending render frame or additional mock request. All 27 leaf cases in
the scoped candidate run passed.

The full scoped run is **not** completely green: `TestQuotaBrand` has the
same Kimi-icon failure in both baseline and candidate. The CI quota
selector therefore omits only that known failing quota test and includes
the balance-pin integration. The unmodified synthetic Herdr fixture also
logged caught zero-grid HTTP handler errors while its integration test
passed; these are not a production crash result and are not suppressed.
Full desktop package test setup still references a held import dependency
(`internal/herdr/herdrsynth`). The Linux CI step compiles actual selected
Go files and these scoped UI tests without launching a real app.

These are headless scene counts, rendered pixel contrast samples and
test outcomes, **not** a measured improvement in app CPU, RSS, native
frame latency, retained memory, physical-device rendering or whole-app
performance compared with Alma. Native macOS/Windows GUI, arbitrary
custom-theme contrast, 200% text scaling and physical screen readers
remain unverified. Existing hover-only account pin visibility and numeric
button accessibility labels are not redesigned; Escape and the existing
controls are covered by the synthetic integration. No public screenshot
asset or hardware benchmark is introduced by this source-only change.
