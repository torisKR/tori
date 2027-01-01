# Native Node addon source gate (read-only)

**The native installer remains unavailable.** This prerequisite verifies exact
selected source inputs against the reviewed dependency lock and signed Node
headers. It does not run npm, lifecycle hooks, compiler commands, native
addons, a shell, terminal, app, or installer. It cannot authorize CD.

The current reviewed lock SHA-256 and selected-source pins are stored in
`tools/tori_native_addon_source_pins.json`. The pin file is hash-bound by
the verifier; a lock or pin change requires a separate review. Its metadata
comes from the immutable upstream commits, earlier verified npm integrity
and package source, two independent CDN file inventories, and the verified
Node release-signature/header archive evidence. It is not an assertion of
archive membership based merely on CDN metadata.

- **better-sqlite3 12.2.0**: exact 29-member lock-integrity archive matched
  the immutable upstream source; the ten actual compile input/license/GYP
  files are pinned. The compiler source recipe uses the exact reviewed
  SQLite amalgamation defines including FTS5; it excludes test extensions,
  lifecycle code and prebuilt packages.
- **node-pty 1.1.0-beta43**: 29 selected source/text members matched both CDN
  member inventories and the pinned upstream source, plus its original
  source manifest and eight Node-Addon-API 7.1.1 files. Publisher source
  manifest version 1.0.0 was rewritten to the exact published beta43
  manifest; that does not prove the complete published tarball is
  reproducible. The publisher incorporated opaque prebuilds; the archive
  was not downloaded. The prior local TypeScript wrapper output matched
  0/13 published JS files. A separate curated text-only review subsequently
  verified all 13 actual published production JavaScript files (54,873
  bytes), each matching **both** reviewed CDN metadata hashes and sizes.
  The original MIT notice was retained; 28 literal runtime imports were
  resolved to reviewed relative files or Node builtins. Five native
  module edges, one dynamic native loader, a Darwin spawn helper, Windows
  worker/fork paths, and 13 source-map references were identified; no
  native payload or source map was fetched or executed. The raw per-file
  hashes, sizes and curated review digest are pinned as metadata only.
  Matching the published JS text does not reproduce the source transpile,
  prove signed npm archive inclusion, admit the curated component into a
  runtime materializer, or verify any native ABI/runtime. Neither the
  original source nor the curated text may silently replace the locked
  package. The source-only plan remains incomplete, including the missing
  legacy Windows WinPTY closure and optional vendor ConPTY DLL/OpenConsole
  inputs.
- **Node v24.24.0**: signed header archive, all 2,810 selected header
  inventory rows and exact ABI header (module ABI 137, N-API maximum 10)
  are pinned. Official [v24.24.0 build requirements](https://github.com/nodejs/node/blob/v24.24.0/BUILDING.md)
  identify macOS 13.5+ and Xcode 16.1+; Windows x64 official binaries are
  built with Visual Studio 2022. Exact target-native toolchain, SDK,
  linker, and Windows Node import-library/CRT pins are **not** present.

## Read-only source/target checks

```sh
python3 -B tools/tori_native_addon_source_gate.py verify-source \
 --component sqlite --lock <absolute-exact-pnpm-lock> \
 --source-root <absolute-existing-selected-source-directory> \
 --headers-root <absolute-existing-reviewed-Node-headers>
python3 -B tools/tori_native_addon_source_gate.py plan \
 --component pty --target macos-arm64 --lock <absolute-exact-pnpm-lock>
```

Use `sqlite` or `pty`, and `macos-arm64` or `windows-x64`. All four
prospective build plans contain fixed compiler/linker argument vectors
rather than shell commands. Tool IDs and `@verified-...` tokens are reserved
for a future independently reviewed pinned-tool executor, not ambient PATH
or environment lookup. Relative paths denote an independently allocated
private workspace. No current executor resolves or runs them.

For macOS the expected PTY outputs include both `pty.node` and
`spawn-helper`, with executable mode required only in a future reviewed
native install. The candidate bundle uses Node's unresolved dynamic symbol
linking, no Linux-only libutil, and requires the exact ARM64/Mach-O,
registration symbols, N-API version and OS target checks before admission.
On Windows only the two modern ConPTY source targets are planned;
`node-pty`'s legacy fallback and optional vendor DLL path are not proven safe
to omit. No vendor binary is in the plan. Windows direct C/C++ compilation
uses a consistent candidate CRT policy; this is not a verified equivalent
of the upstream GYP artifact. A verified exact Node import library, CRT and
SDK plus independent PE export and runtime validation are necessary.

A source recheck refuses unknown/extra/case-aliased paths, empty extra
directories, symlinks, hardlinks, oversized inputs, changing file identities,
or lock/ABI/hash drift. It assumes stable owner-controlled inputs, not a
malicious concurrent directory replacement or platform-native ACL proof.

`recheck-linux --component ... --lock ... --artifact <absolute-existing-prior-addon>`
only rechecks exact known prior Linux compile-only binary bytes and ELF64
x86-64 shared-object header against the recorded earlier static proof.
For better-sqlite3 the prior registration symbol required module ABI 137;
for PTY the prior static N-API return was 10. This is not new symbol
disassembly, native loading or Linux distribution eligibility. A different
ABI-target binary cannot be substituted.

The `readiness`, `build`, and `verify-release-candidate` commands
unconditionally fail before flags or path access. A signed npm source archive,
matching source inputs, prior compile-only bytes, compiler argv plan, or
shape-only receipt cannot authorize the missing full native closure,
actual platform-signed installer, runtime/installation proof, or release.

```sh
python3 -B -m unittest discover -s tools -p test_tori_native_addon_source_gate.py
```
