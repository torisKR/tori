# Tori palettes: original shared catalog, legacy exclusion and remaining HOLD

## Current source status

The ordinary generated shared palette catalog was replaced by four independently authored Tori
palettes: **Tori Harbor**, **Tori Orbit** (dark), **Tori Daybreak**, **Tori Glacier** (light).
These are newly authored role color values, not sampled, copied, or transformed from a third-party
theme. Their complete Base30/Base16 tables live in `shared/themes/base46/themes.json`. They are
the sole ordinary catalog data returned by the Go and Node catalog paths and the source of the
generated iOS and Android terminal palette tables. Native Tori includes the same four records plus three independently authored native-only
presets from merged PR #41: **Tori Studio Light**, **Tori Studio Dark** and
**Tori Grid Dark**. Their complete Base30/Base16 values are retained exactly
from commit `150de56cc4cffd8a150b37a81dde3a59f004b225`. The modern renderer
provides independent square/flat controls by default; explicit saved styles
can replace them. The old POI/Windows chrome mechanics are not enabled.
These three palettes are not in the shared or mobile catalogs.
A removed, unknown ordinary saved theme ID falls back to the stock appearance without rewriting
the stored setting; no unrelated new palette is masquerading as an old theme. Custom and plugin
configuration remains separate.

The former seven native-only special records (`poi-light`, `poi-machine`,
`poi-samaritan`, `win98`, `winxp`, `longhorn`, and `longhorn-dark`)
are removed from the native embedded table and picker. The native renderer
also no longer selects special chrome (including when an existing user
style names it), POI-specific colors, custom classic controls, or retro
GenUI CSS. The legacy CSS-derived SVG data, inherited themed Minesweeper
sprite payloads and its direct action registration have been removed.
An existing saved ID falls back to the stock appearance without rewriting
the setting, and an independent square-corner/font preference remains
supported with an ordinary scheme. The independent Studio/Grid square UI
keeps the composer edge static and the companion sidebar card size stable
without using inherited retro geometry. No new fonts, logos, or assets were
fetched. Residual inactive legacy renderer helpers are not a source-rights
clearance or an assertion that every original-app asset has been reviewed.

The named native syntax/terminal fallback tables have also been replaced
with roles from the original Tori Harbor (dark) and Tori Daybreak (light)
records. Desktop Go code/Markdown and incomplete-custom Base16 fallbacks
read those roles locally; the stock terminal resolves to the same original
palette, while explicit custom/plugin surfaces are retained. iOS and
Android default terminal choices alias the same generated original records
without rewriting historical preference IDs; their syntax role values match
the original catalog. The iOS native tokenizer still highlights supported
grammars, while an unsupported grammar displays readable plain code instead
of invoking the historical named highlight.js themes. This is a source
change only; native mobile build/rendering has not been established.

Shared TypeScript GenUI no longer includes the inherited legacy retro
CSS or its embedded control SVG payloads. A snapshot with a retired chrome
flag (or another non-empty unsupported retro ID) falls back to the
original Tori mode, without mutating the snapshot or its stored IDs. A
modern host snapshot can override only the declared literal color values;
it cannot add selectors, stylesheet/markup delimiters, URLs or nested CSS
functions. Stock widget variables and the nine retained SVG ramp class
names use original Daybreak/Harbor role colors and locally calculated
blends. The generated Go HTTP document and native stock CSS/ramp source
match this shared input. The TypeScript and Go OAuth-result pages likewise
use the original Tori colors; the relay result page no longer loads the
former community logo or font resources. Existing OAuth flow state, token
checks, callback endpoints and result-message escaping are unchanged.

Remaining unreviewed application-wide colors/assets, including the
native custom-theme editor seed tables (`desktop-native/internal/app/settings_themeconfig_data.go`),
native auxiliary window backgrounds, mobile launcher/background colors,
other retained graphical or service/provider assets, and dependency
resource/notice obligations (including the iOS Highlightr package's bundled
resource inventory) remain a **distribution HOLD** pending review. The
named paths above no longer select the held visual/color data; this is
not a claim those materials are absent from every dependency bundle or
older release. The embedded widget bridge still has its existing remote
morphdom script URL and is not an egress/runtime certification. Removal
from the working source and the scoped offline tests do not retroactively
change previously published artifacts, certify a packaged binary, or
establish distribution rights.

Verify the locally authored palette source and all generated catalogs with:

```sh
python3 ios-native/scripts/gen-terminal-schemes.py --check
python3 -B -m unittest discover -s tools -p test_tori_palette_generator.py -v
python3 -B -m unittest discover -s tools -p test_tori_default_palettes.py -v
node --experimental-transform-types --test tools/test_tori_genui_palettes.mjs
sh server-go/scripts/gen-genui-template.sh --check
```

After an explicitly reviewed local source edit, the same script's
`--write` flag regenerates the derived local tables (the native explicit
picker list must match). The generator requires complete original schema,
validates selected role contrast, rejects extra native records, and performs
no network requests. A successful generator or CI test verifies source
parity, not distribution rights or rendered native accessibility. The
original upstream license and adjacent third-party notices remain.

## Historical NvChad / Base16 provenance and notices

Tori historically retained two generated theme-data files from the pinned Alma source
(`4d1aee9d12f1e716472a132b5aed1176fd628243`):

| Path | Original Git blob (before Tori original palette migration) |
| --- | --- |
| `shared/themes/base46/themes.json` | `4cbbee0ac25eb9e16110aa3c8c79a582d50dd0ef` |
| `desktop-native/internal/app/settings_themeconfig_themes.json` | `f2cc6772801fb967fa0bac93da7789b6c321e39e` |

The pinned Alma [conversion script](https://github.com/yetone/alma/blob/4d1aee9d12f1e716472a132b5aed1176fd628243/scripts/convert-base46-themes.ts)
identifies NvChad/base46 and fetches Lua theme files from the floating
`refs/heads/v2.5` branch; its output is the first JSON file above.
The second file has the corresponding theme records. The script does not
record the historical upstream input commit, so this notice does not assert
that today's upstream branch exactly reproduces either generated file.

The official [NvChad/base46 v2.5 source tree](https://github.com/NvChad/base46/tree/fde7a2cd54599e148d376f82980407c2d24b0fa2)
was checked at commit `fde7a2cd54599e148d376f82980407c2d24b0fa2`
(2025-01-17). The following upstream notices are copied byte-for-byte:

- [LICENSE](LICENSE), [official source](https://github.com/NvChad/base46/blob/fde7a2cd54599e148d376f82980407c2d24b0fa2/LICENSE),
  Git blob `f80bb5d1eefa8a19324b1b655e8c228e056119db`: nvim-base16.lua,
  Copyright © 2019 Ashkan Kiani, MIT-style license.
- [base16-LICENSE](base16-LICENSE), [official source](https://github.com/NvChad/base46/blob/fde7a2cd54599e148d376f82980407c2d24b0fa2/base16-LICENSE),
  Git blob `470d0c88b8eb00b79a546f0377c71ec411031e57`: Base16 Vim,
  Copyright (C) 2012 Chris Kempson, MIT license.

These notices are additional to Alma's original MIT license and applicable
third-party notices; they do not replace them. No affiliation or endorsement
is implied.

Individual themes may derive from other projects or have separate credits
and terms. For example, the upstream
[aquarium theme source](https://github.com/NvChad/base46/blob/fde7a2cd54599e148d376f82980407c2d24b0fa2/lua/base46/themes/aquarium.lua)
credits aquarium-vim. The historical converter input and individual theme
origins and grants have not been fully verified. Preserving the above
notices is an attribution correction, not a finding that every palette is
cleared for redistribution, not a legal opinion, and not permission to fetch
or incorporate other media or assets. Keep affected theme data out of any
distribution release until a separate theme provenance and rights review
establishes the applicable terms, or replace it with original palettes.
This historical notice records the initial attribution correction. The current migration and remaining HOLD are described above.

## Historical POI special schemes: attribution, not full clearance

The previously retained native POI-specific rendering source credited pseudoyu's
[poi-theme](https://github.com/pseudoyu/poi-theme), and the native table
retained three POI special schemes. For the historical source provenance
we preserve the full upstream [MIT LICENSE](POI-LICENSE) and
[NOTICE](POI-NOTICE), copied byte-for-byte from the independently pinned
POI commit [435a8a81f9876b86b21a840d186dc2286f552cc5](https://github.com/pseudoyu/poi-theme/tree/435a8a81f9876b86b21a840d186dc2286f552cc5).
The corresponding upstream Git blob IDs are:

- LICENSE: `eeba174130137ccfb2a1c43e32c77282f96da4ba`.
- NOTICE: `2deabf2e50f2e62b9b2bfd967f7fe24190055a87`.

The scope of the source correspondence check at Tori
`88e39ea170238c9dc92a6e5a049a47ce6aac0cb8` is deliberately limited.
Comparing keyed RGB values without regard to hexadecimal letter case:

- The official [Machine Alma port table](https://github.com/pseudoyu/poi-theme/blob/435a8a81f9876b86b21a840d186dc2286f552cc5/themes/alma/machine/poi-machine.json)
  (blob `332c8196e3068c0690eb13a72679082d0af92169`) and
  [Samaritan Alma port table](https://github.com/pseudoyu/poi-theme/blob/435a8a81f9876b86b21a840d186dc2286f552cc5/themes/alma/samaritan/poi-samaritan.json)
  (blob `523e8e0695e5cb22dfe730306e6cab475815cbec`) each correspond
  to 27 of 30 Base30 roles and all 16 Base16 roles of the same named
  retained native scheme. The three differing Base30 keys in each table
  are `one_bg`, `red`, and `blue`. This compares data values, not
  complete file identities.
- Of the 26 keyed roles in the retained native
  `poiColors["poi-light"]` map in
  `desktop-native/internal/app/poi_theme.go`, 23 correspond exactly
  to keyed roles in the official [POI Light Alma plugin manifest](https://github.com/pseudoyu/poi-theme/blob/435a8a81f9876b86b21a840d186dc2286f552cc5/themes/alma/machine/plugins/poi-light/manifest.json)
  (blob `1de823bc1fb7653325d332fde6de9d1a2a900b02`).
  The `card` and `secondaryForeground` values differ and the native
  `codeBlockBg` key has no corresponding key in that upstream map.
  This is not a comparison of the separate native POI Light Base30/Base16
  record or of the POI chrome.
- The retained native table and POI rendering source in this review
  are blobs `6b5c245718a11c88a92456ef092d200d119f8700` and
  `653350dbd246b31aeab12aba8821571ec7f802f0`, respectively.

The pinned official POI license and these comparisons establish an
attribution link for the matching portions, not proof of the exact
historical source commit used by Alma or of the rights to all altered
values or separate chrome. The full upstream NOTICE describes scoped
third-party exceptions (including the Telegram and KDE ports, icons,
and fonts); preserving it here does not assert that those materials
are included in Tori or that their rights are cleared.
No affiliation or endorsement is implied. The historical notice was an
attribution correction only, not clearance of those schemes. The current
exclusion, named native default fallback migration and other assets HOLD
are stated above. No packaging, installation, or release clearance is
asserted.

## Vendored MyGo optional terminal catalog

Tori's vendored optional terminal package formerly carried 617 generated
Ghostty/iTerm2-Color-Schemes entries in `desktop-native/third_party/mygo/plugins/terminal/ghostty_themes.go`
(original blob `d96dbc3a3771f8d6d8706bd2eb8142b160b07d9f`). The inherited
generator identified Ghostty commit
[`befcdfd2c3a1cb24d9ec886e93c95b2b5daa7028`](https://github.com/ghostty-org/ghostty/blob/befcdfd2c3a1cb24d9ec886e93c95b2b5daa7028/build.zig.zon)
and iTerm2 collection archive revision
[`0b55a9e609daa0727be7d0d4705616dbe8d08fed`](https://github.com/mbadolato/iTerm2-Color-Schemes/blob/0b55a9e609daa0727be7d0d4705616dbe8d08fed/LICENSE).
The collection MIT permission notice (upstream license blob
`a2c3ef2f64e68834e81644decad8961184535cd7`) expressly leaves individual
theme rights with their respective authors. The historical collection
notice remains in the generated source and retired generator adapter.

The current generated catalog instead contains only Tori Harbor, Tori
Orbit, Tori Daybreak and Tori Glacier, derived deterministically from the
four original palettes already in `shared/themes/base46/themes.json`.
The original local generator validates the exact role schema and selected
terminal text/selection contrast. `GhosttyTheme`, `GhosttyThemes` and
`ParseGhosttyTheme` retain their user-file handling and the existing
file precedence. Former bundled external names are no longer carried;
they can resolve only if supplied as a local theme file. No external
theme data is downloaded or copied by the current generator.

Verify from the repository root:

```sh
python3 tools/generate_tori_mygo_terminal_catalog.py --check
```

The same script with `--write` regenerates the local table after a
reviewed source edit. The existing optional vendored `-themes`
generation entrypoint now invokes that local script instead of
fetching an external theme archive. Library build instructions remain
separate; neither library builds nor terminal launch are needed to
check the catalog.

This removes the former 617-row generated payload from the current
tracked optional catalog, not from project history or any external
copy. Subsequent PR #45 replaced the named native custom-theme editor
seed tables, the dedicated share-window background, and Android light
and dark launcher background resources with original roles. This is
limited to the reviewed named source paths, not all auxiliary windows,
launcher or widget resources. The optional terminal package's stock ANSI tables now also use the original
Tori Harbor and Tori Daybreak generated records directly (dark/light),
instead of the inherited named VS Code-style 16-color tables. Host UI
background and foreground, optional cursor/selection/search defaults,
mode selection, and partial user theme/file precedence remain unchanged.
No stock default reads a user theme file. Selected ANSI role contrast on
the current host defaults is checked; dark ANSI black intentionally sits
near the background, not a claim of full-terminal accessibility.
Remaining unreviewed application-wide colors and assets, other dependency
resource and notice obligations, and vendored terminal library assets
remain separate HOLD items. Native
dependency/linking and distribution rights still require separate
review. Source parity or compile-only
tests do not authorize actual runtime launch, packaging, signing,
installation or any binary release. All prior distribution HOLD
conditions remain in force.
