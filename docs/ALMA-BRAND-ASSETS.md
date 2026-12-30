# Original Tori brand assets

The original Alma and third-party logos were not brought into this source
snapshot. The new dark navy/teal Tori mark, alternate amber mark, tray marks,
and neutral generic integration glyphs were generated from original geometry
by `tools/generate_tori_brand.py` (Pillow). No original artwork or audio was
read or sampled. Some legacy filenames remain solely for code compatibility;
they contain these new assets, not the original logos. Neutral glyphs imply
no association or endorsement by the integrations. The opt-in generator
writes to a separate output directory, not to installed or tracked app files.

The fallback code handles other intentionally excluded optional visual/media
resources; native rendering/packaging still requires actual device verification.

The original generated file-icon artwork was omitted; `desktop-native/internal/fileicon/icons_gen.go` is a new, source-native generic category mapping (no copied logos).

A separate reviewed supplement contains 73 **generic** Lucide vector-only Go sources with [full ISC and Feather MIT notices](lucide-licenses/NOTICE.md) and [exact provenance](lucide-supplement.json). No original provider logos or audio/media were restored.
