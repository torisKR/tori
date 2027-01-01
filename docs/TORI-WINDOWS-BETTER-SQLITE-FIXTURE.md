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
Only the 10 reviewed compiler/license input files and 13 reviewed production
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
lookup path. No filesystem database, extension loading, client app,
agent/provider account, credentials or inherited data is used.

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
```

Windows hosted execution is selected by the workflow, not a command for
a user's real computer. The script refuses any other environment before
network or file staging. Failure preserves the release hold.
