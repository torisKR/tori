# Tori palettes: original catalog and remaining retro HOLD

## Current source status

The three former POI native-only palette records and the separate POI-specific
role/color overrides and chrome color tables have now been replaced with three
independently authored native-only presets: **Tori Studio Light**, **Tori Studio Dark**
and **Tori Grid Dark**. They use complete original Base30/Base16 tables in the native
palette source; the square frame and flat control functions derive colors from those
records. No POI-specific imported color table, plugin or asset is added by this change.
The original four shared Tori palettes, Go metadata and iOS/Android generated terminal
catalogs are unchanged. The three new native-only presets are not mobile or shared
catalog entries. Removed POI IDs (like other retired ordinary names) fall back to the
stock appearance without rewriting stored preferences; custom/plugin and explicit style
preferences remain separate.

The four retained legacy native retro palette records, and **reachable inherited retro
chrome, CSS and SVG/control imagery**, remain a separate **distribution HOLD**. The
new studio/grid presets use existing square-frame integration (including its inherited
retro mechanics), not an independent reimplementation of all retro graphics. Existing
stock syntax/terminal fallback colors also remain held. This removes the former
three POI palette/role/chrome color payloads, not all third-party assets or rights
requirements. No source, binary, native installation or release clearance is claimed.
The exact POI upstream LICENSE and NOTICE as well as the historical comparison and
other third-party notices below are retained as attribution history.

## Historical original-shared migration status (before studio/grid replacement)

The ordinary generated shared palette catalog was replaced by four independently authored Tori
palettes: **Tori Harbor**, **Tori Orbit** (dark), **Tori Daybreak**, **Tori Glacier** (light).
These are newly authored role color values, not sampled, copied, or transformed from a third-party
theme. Their complete Base30/Base16 tables live in `shared/themes/base46/themes.json`. They are
the sole ordinary catalog data returned by the Go and Node catalog paths and the source of the
generated iOS and Android terminal palette tables. Native Tori includes the same four records.
A removed, unknown ordinary saved theme ID falls back to the stock appearance without rewriting
the stored setting; no unrelated new palette is masquerading as an old theme. Custom and plugin
configuration remains separate.

The native table deliberately retains seven unmodified special records: `poi-light`,
`poi-machine`, `poi-samaritan`, `win98`, `winxp`, `longhorn`, and `longhorn-dark`.
These records are not in the mobile catalog; an unknown mobile scheme uses the existing stock fallback.
Their special chrome, palette values, and behavior remain a **distribution HOLD** pending
independent review of their applicable provenance, rights and platform branding. The native
POI/retro-specific code and existing default syntax/terminal fallback color tables also remain
unchanged. These are separate from the four original shared palettes; the current change is not
a clearance of those assets or of the binary. No binary release, packaging, signing,
native launch, or public installation is authorized by this change.

The historical floating upstream fetch converter is retired. Verify the local
palette source, generated catalogs and retained-special record identities with:

```sh
python3 ios-native/scripts/gen-terminal-schemes.py --check
```

After an explicitly reviewed local source edit, the same script's `--write` flag regenerates
the derived local tables; the native explicit picker list must be updated when the catalog changes.
The generator requires complete original schema, validates selected role contrast, rejects
unexpected native records and altered held entries, and performs no network requests.
A successful generator or CI test verifies source parity, not distribution rights or rendered
native accessibility. The original upstream license and adjacent third-party notices remain.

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

## Historical retained POI special schemes: attribution, not full clearance

The native POI-specific rendering source credits pseudoyu's
[poi-theme](https://github.com/pseudoyu/poi-theme), and the native table
still retains three POI special schemes. For those retained paths we now
also preserve the full upstream [MIT LICENSE](POI-LICENSE) and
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
No affiliation or endorsement is implied. The earlier native special
scheme and default syntax/terminal color **distribution HOLD** remains
in force. This correction adds notices only; it changes no theme data,
rendering, or runtime behavior and does not authorize packaging,
installation, or binary release.
