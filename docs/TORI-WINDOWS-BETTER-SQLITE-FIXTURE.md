# Windows locked better-sqlite3 source fixture

This isolated, read-only owned-repository CI job addresses **one native runtime
prerequisite**, not production release. It follows the existing native Node ABI
fixture on its exact Windows x64 host. It builds the locked
`better-sqlite3@12.2.0` source candidate directly with the observed VS2022
x64 toolset and SDK, then exercises the exact published CommonJS wrapper with
an explicit absolute binding in one temporary in-memory database.

Source pins bind the prior independent archive review: the 29-member,
text-only npm lock archive (SHA-512 lock integrity and SHA-256), immutable
upstream source commit, original MIT license, embedded public-domain SQLite
3.50.2, and all exact source/member byte hashes including Git blob IDs.
In the native compile / explicit smoke stage, only the 10 reviewed compiler/license input files and 13 reviewed production
wrapper JS files plus the inert published package manifest are materialized
in private scratch after verification. No archive extraction into a user
directory, npm install, or node-gyp occurs. The exact text archive includes
unused test-extension C and download/copy script sources; these are verified
as inert archive members, never materialized, evaluated or executed.
No opaque prebuild, source-map file or vendor DLL is acquired or executed.

The fixture rebinds the reviewed hosted ABI driver/helper byte hashes before
evaluating them. It uses the same pinned official Node v24.24.0 release
checksums (headers, win-x64 node.exe and node.lib), exact ABI137 export check,
SDK/compiler observation and isolated environment. Fixed MSVC argv is
source-build-only: consistent dynamic CRT, C11 SQLite amalgamation,
C++20/V8 headers with `/Zc:__cplusplus`, exact SQLite compile definitions,
and explicit rechecked SDK `kernel32.lib` for SQLite Win32 calls.
This is **not** asserted to reproduce the upstream npm binary or CRT policy.
The real fixture will refuse target mismatch and source/lock/checksum drift
rather than use an ambient compiler or binary.

The owned smoke checks actual Windows x64 Node/module ABI, SQLite version,
explicit in-memory database, FTS5 indexed match, transaction rollback and
foreign-key setting. It deliberately selects the documented explicit
`nativeBinding` path rather than the unresolved general bindings/package
lookup path. The separate non-evaluating path observation below does not change that smoke. No filesystem database, extension loading, client app,
agent/provider account, credentials or inherited data is used.

## Separate normal CJS path observation (without evaluation)

The actual earlier Windows source-build/explicit in-memory component passed
in run 53189963922, job 164712809351. That proof remains distinct. After the
same job builds and uses the explicit binding successfully, a second owned
resolver child observes exact paths without calling a package function.

- Existing lock snapshot: `better-sqlite3@12.2.0` depends on
  `bindings@1.5.0` and `prebuild-install@7.1.3`; the last is an explicitly
  omitted install-only dependency. `bindings@1.5.0` depends exactly on
  `file-uri-to-path@1.0.0`, which declares no runtime dependency.
- Both tiny MIT text archives were already independently matched to their
  immutable public source and lock SHA-512, SHA-256 and original notices:
  [bindings bcdc7cadf839ef84c9bd9e21c697f2a727b2b1d3](https://github.com/TooTallNate/node-bindings/tree/bcdc7cadf839ef84c9bd9e21c697f2a727b2b1d3)
  (4 members / 4,174 compressed bytes) and
  [file-uri-to-path db012b4db2c9da9f6eeb5202b4a493450482e0e4](https://github.com/TooTallNate/file-uri-to-path/tree/db012b4db2c9da9f6eeb5202b4a493450482e0e4)
  (10 members / 3,549 compressed bytes). The new pin file preserves exact
  integrity and every archive member/source blob; the fixture reuses the
  existing strict archive validator and does not install or evaluate them.
- Stage only the 22 exact required files (15 CJS source leaves, three original
  manifests and three notices, plus the **same-job** source-built
  `better_sqlite3.node`). Strict held Windows identities, size/hash and exact
  directory inventories are observed before/after. No symlinks, alternate
  native candidates, host module roots or downloaded prebuilt addon.
- The exact official Node 24.24.0 child uses only `createRequire().resolve()`,
  builtins and inert reviewed source-text inspection: entry
  `better-sqlite3/lib/index.js`, all 31 distinct per-caller literal CJS edges,
  and the 13 exact source-backed default binding search candidates for the
  known caller package. The first two default locations are absent and the
  third resolves the exact source-built `build/Release/better_sqlite3.node`;
  all other candidates are absent. No actual stack-based root discovery,
  `bindings()` invocation, `require()` of a package or native load occurs in
  this resolver child. The original explicit in-memory smoke is separate.
- Report `normal_binding_non_evaluating_path_observation` only. The original
  `normal_binding_resolution_verified` remains false because dynamic
  invocation of the normal binding has not been observed. ESM app entry,
  other package/peer/lazy dependencies, full runtime/installer/release all
  remain unverified.

The added source and offline tests do not claim a new hosted Windows success;
a new actual job must bind the source-built addon, exact archives and target
observations. Inert local Node tests verify throw-bearing fixture modules and
an invalid native placeholder are never evaluated, and prior Linux selected
files can be resolved without loading them; that is not Windows runtime
evidence.

CI is limited to same-repository pull requests to main, push to main with
the relevant paths, and main-only dispatch. Pinned checkout/setup-python,
read-only permissions, exact commit, no credentials persisted, no artifact
uploads, no release mutation. On successful hosted execution its JSON is
component-only evidence; no assertion of full toolchain provenance,
runtime dependency closure, installer, signing, build admission or release.
The existing native release gate remains blocked. Full Windows payload,
Go/Node application launch and data isolation, PTY/vendor source closure,
target installer and independent platform signature/release trust still
require separate verified evidence. The production app is not launched.

Offline structural tests (without downloading/executing native code):
```sh
python3 -B -m unittest discover -s tools -p test_tori_windows_better_sqlite_fixture.py
python3 -B -m unittest discover -s tools -p test_tori_windows_sqlite_resolution.py
node --test tools/native-better-sqlite-fixture/resolve.test.cjs
```

Windows hosted execution is selected by the workflow, not a command for
a user's real computer. The script refuses any other environment before
network or file staging. Failure preserves the release hold.
