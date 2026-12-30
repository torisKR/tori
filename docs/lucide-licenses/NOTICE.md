# Generic icon source supplement

Alma source pin: https://github.com/yetone/alma/tree/4d1aee9d12f1e716472a132b5aed1176fd628243

Alma's desktop-native/scripts/genlucide.py derives generic SVG fragments from Lucide React icon nodes. The accepted files contain only generated Go variable declarations calling the existing lucide/lucideStroke wrappers with primitive vector fragments. Each file's original byte length, Git blob SHA-1 and SHA-256 and declared variable names are recorded in [the supplement receipt](../lucide-supplement.json). Original Alma MIT license and attribution remain required.

Lucide's source license for 0.539.0 is in [LUCIDE-0.539.0-ISC-FEATHER-MIT.txt](LUCIDE-0.539.0-ISC-FEATHER-MIT.txt) (official repository tag). The full Feather MIT text is in [FEATHER-MIT.txt](FEATHER-MIT.txt) (official v4.29.2 tag). These notices apply in addition to the original Alma license. Preserve both in redistributed source and corresponding release packages.

The 73 accepted exact Go source files provide 909 generic vector definitions, including 805 of 815 previously undefined desktop symbols. The review rejects nonprimitive SVG, external references, media payloads, unexpected executable declarations and brand/provider-like identifiers (the generic CodeXml icon is not a Codex product mark). It does not include Alma or provider logos, Material Icon Theme package, original file-icon bundle, Strudel/Christmas or any audio/voice/music asset or implementation. No use of upstream accounts or provider services.

The integration tree contains only the accepted source paths from the supplement receipt, the two notices, and this provenance record; no rejected entries were restored. This is a source/license review, not native runtime/rendering verification.
