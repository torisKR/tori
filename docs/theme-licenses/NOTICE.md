# Tori palettes: original shared catalog and native-only legacy HOLD

## Current source status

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
