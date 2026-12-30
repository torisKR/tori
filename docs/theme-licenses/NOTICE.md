# NvChad / Base16 theme provenance and notices

Tori retains two generated theme-data files from the pinned Alma source
(`4d1aee9d12f1e716472a132b5aed1176fd628243`):

| Path | Original Git blob (unchanged in Tori at this review) |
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
No generated theme data, converter, or runtime behavior is changed here.
