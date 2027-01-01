# Native Node ABI fixture (actual target-host synthetic test)

This is a separate read-only CI workflow, not the native installer CD or a
production runtime. It compiles, links and executes **only two tiny original
owned fixtures** on macOS ARM64 and Windows x64, using the exact reviewed
official Node v24.24.0 runtime, headers and Windows import library.

The workflow runs for fixture-related changes on an owned-repository PR to
main, a corresponding main push or an explicit main workflow dispatch.
Third-party fork PRs, other branches, arbitrary refs and privileged PR
triggers are excluded. The checkout is the exact owned PR **head** or main
event SHA, not a PR merge revision. It uses GitHub-hosted standard
`macos-15` ARM64 and `windows-2022` x64 runners, a read-only repository
token, no credentials or environment secrets, no uploads, tags, releases or
package-manager operations.

## Actual evidence produced by a successful native run

- Exact previously signature-verified official release checksums are
  rechecked before using an input. The private bounded downloader accepts
  only the reviewed versioned Node origin and exact sizes/SHA-256s.
  The signed headers archive is selectively extracted and all 2,810
  header member hashes/sizes are checked against the pinned inventory.
  The macOS runtime archive extracts only the exact previously reviewed
  Node executable and original license; no npm, lifecycle or bundled
  sources are extracted. The Windows standalone executable and Node.lib
  are independently rechecked with the
  [exact Windows link input verifier](../tools/tori_windows_node_link_input.py).
  Its independently reviewed Python source digest is checked before scratch
  allocation, input acquisition or evaluation; the same verified byte
  buffer is evaluated without a name-based import or bytecode cache.
- The actual native target/host architecture, runner image version,
  compiler/linker/inspection-tool hashes, SDK version and selected
  CRT/SDK input hashes are reported. Mac uses explicit Xcode 16.4
  (16F6) / macOS SDK 15.5 with deployment target 13.5. Windows uses the
  documented Visual Studio 2022 Enterprise location, observed toolset
  version and exact Windows SDK 10.0.26100.0 directory. Both MSVC fixture
  compiles explicitly select C++20 and
  [`/Zc:__cplusplus`](https://learn.microsoft.com/en-us/cpp/build/reference/zc-cplusplus)
  so the exact V8 header observes the required C++ language-version macro.
  No ambient
  compiler lookup, package-manager installation or external addon build
  occurs. Missing/changed target tools fail this fixture; the observed
  tool list is not a complete production toolchain closure proof.
- The N-API fixture exposes registration for N-API version 10, checks the
  exact header ABI 137, and performs a synthetic integer round-trip.
  A **separate V8 module fixture** exercises `node_register_module_v137`
  and the same round-trip. This distinguishes stable Node-API registration
  from the actual V8 module ABI required by better-sqlite3. Native
  Mach-O/PE target-format and exported registration symbols are inspected
  before load. Only these exact newly compiled owned files are loaded by
  the exact official Node runtime, with a fresh isolated temporary home
  and runtime environment.
- The receipt binds source SHA, observed host/toolchain, exact runtime,
  header and owned fixture source digests, actual compiler/linker/
  inspection command exit results, synthetic output hashes and the actual
  ABI/version/round-trip result. No binary is uploaded or installed.

The official
[Node v24.24.0 target build requirements](https://github.com/nodejs/node/blob/v24.24.0/BUILDING.md)
and current GitHub
[macOS ARM64 image](https://github.com/actions/runner-images/blob/main/images/macos/macos-15-arm64-Readme.md)
and [Windows Server 2022 image](https://github.com/actions/runner-images/blob/main/images/windows/Windows2022-Readme.md)
document the intended runner/toolchain baseline. Image documentation does
not attest the actual runner or compiler bytes; the actual job observes
them and fails on unreviewed unsupported paths/versions.

A successful native fixture verifies this narrow compiler/linker/loader
boundary only; it **does not** validate node-pty, better-sqlite3, vec0,
a production backend or Tori app, platform signing, install/update/uninstall,
or release authority. The native CD hard gate is unchanged. Until a real
hosted job succeeds, even the synthetic target-native result remains
unverified. Offline source fixture tests and Linux source syntax checks
alone are not a target native pass.

```sh
python3 -B -m unittest discover -s tools -p test_tori_native_node_abi_fixture.py
```
