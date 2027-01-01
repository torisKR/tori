# Hosted native sqlite-vec standalone fixture (not a Tori runtime)

This fixture is the next independent source/component prerequisite after
[TORI-SQLITE-VEC-SOURCE](TORI-SQLITE-VEC-SOURCE.md). It does not enable the
Tori package, native child, updater, application launch or release gates.

## Trigger and isolation

`.github/workflows/tori-native-vec-fixture.yml` runs only the owned
`torisKR/tori` PR targeting main, or main pushes/manual runs. PR and push
are path-filtered to the fixture/source/dependency inputs; the exact
requested checkout commit is verified. Checkout is pinned and does not
persist credentials. GitHub permissions are read-only. The job and driver also require the exact official repository ID
`1518362903`. Per-process Git configuration disables checkout CRLF
conversion and specifies LF before checkout, without mutating global
Git settings. Exact-byte verification still refuses any drift. The two matrix
targets are the ordinary `macos-15` ARM64 and `windows-2022` x64 hosted
runners; no large paid runner, release job, secrets, cache/install
action, artifact upload or external package manager is used.

The driver explicitly requires the matching GitHub-hosted runner OS,
architecture, owned repository and main-bound event. It allocates a fresh
runner-temp directory, disjoint from checkout, and passes a minimal fixed
toolchain environment with fresh HOME/TEMP directories to the compiler
and standalone test host. It uses no user machine, credentials, backend,
model, provider, app, Node runtime or existing database. The runner's
disposable workspace assumptions are not a hostile same-user/reparse
sandbox or production installer ownership attestation.

## Immutable source inputs

The fixed source inventory comes from the prior exact source
materializer. Its frozen 18,928-byte SHA-256
`ced287dfb91f9463e56f3bbae96d14f91db5f8726c752505057cc65e34295444`
is checked before evaluating those exact vetted helper bytes; ambient
imports/caches and changed source rules are refused. The driver fetches only direct raw HTTPS **text file**
URLs at immutable commits, with no proxy, redirect, credentials, opaque
archive or package-manager resolution. Each file is independently checked
against exact byte length, SHA-256, and Git blob hash before any compiler
command. The original notices, generated header/template relationship,
SQLite 3.50.2 headers, and exact audited Tori lock/package and notice pins
must match. The separate original host fixture's bytes are pinned too.

To compile a standalone SQLite host, use the already reviewed exact
public-domain SQLite amalgamation in better-sqlite3's immutable source:

- [sqlite3.c at 0380025df4ba3547a24c3d340263131c07179cdf](https://github.com/WiseLibs/better-sqlite3/blob/0380025df4ba3547a24c3d340263131c07179cdf/deps/sqlite3/sqlite3.c):
  9,282,307 bytes, Git blob `2ca832be073afd45958760cf9cc7d485ff90c050`,
  SHA-256 `a913223215ca54cd5957c46bbc2d1b3d480e1d4e166553f65998df148c82cc55`.
- Its existing reviewed `sqlite3.h` and `sqlite3ext.h` are the exact
  SQLite 3.50.2 host extension API, not the Node module ABI.
- sqlite-vec C/header and original MIT/Apache notices retain the source
  pins documented in the prerequisite. No npm platform DLL/dylib is fetched.

The actual current hosted software must match the fixed target and tool
roots. The [macOS 15 ARM64 runner image](https://github.com/actions/runner-images/blob/main/images/macos/macos-15-arm64-Readme.md)
documents Xcode 16.4; the fixture selects that explicit developer root
and records exact compiler/SDK/helper hashes. The
[Windows Server 2022 runner image](https://github.com/actions/runner-images/blob/main/images/windows/Windows2022-Readme.md)
documents GCC, and its
[MinGW setup source](https://api.github.com/repos/actions/runner-images/git/blobs/00164b45989e7934b3d551dea7f8b8f1bc3b15c3)
installs under `C:\mingw64`. No installer invocation or current PATH
fallback is used; a missing/changing toolchain fails. These are observed
fixture tool identities, not independently approved release compilers or a
minimum-OS/deployment SDK claim.

## Actual target fixture when the workflow runs

After exact source verification, the driver compiles the reviewed
loadable `vec0.dylib` or `vec0.dll` with the upstream Makefile flags,
explicit target SDK/architecture for macOS ARM64, and Mac ARM64 NEON.
It does not use `SQLITE_CORE`, `SQLITE_VEC_STATIC`, or link a separate
system SQLite. It compiles an independent executable from the exact
SQLite3.50.2 C amalgamation and original synthetic C host, without
building better-sqlite3 or an app.

Both outputs must match architecture/native format; the extension's
`sqlite3_vec_init` export and both binaries' dynamic dependencies are
checked, including refusal of ambient system SQLite linkage. The host
loads the exact just-built, digest-verified absolute extension with the
explicit entrypoint on an in-memory SQLite database, then disables
extension loading. Tests verify:

- exact SQLite3.50.2/source ID and sqlite-vec version/commit/build flags;
- exact fresh vec0 FLOAT[1536] schema/shadows and empty dimension recreation;
- existing JSON input converted to exact little-endian float32 BLOB;
- dimension mismatch rejection, cosine/threshold ordering and zero-norm
  NULL, update/delete, transactional rollback and shadow row-ID state;
- fresh database integrity and exact fixture success marker.

Only JSON **metadata** is logged: exact source hashes, observed runner
toolchain hashes/versions, actual argv, native output hashes, inspected
dependencies/export and standalone fixture status. No binary or installer
is uploaded or published. A pass is a target-native standalone SQLite
component proof, **not** the better-sqlite3 addon built for Node 24.24.0
ABI 137, actual Node memory initialization, shared Go/Node interoperability,
platform signature, production readiness or installation evidence. Those
remain false in the receipt and require independent subsequent review.

The local unit suite exercises malformed inputs, fixed official source
URLs and no-redirect behavior, target/runner refusal, isolated environment,
synthetic binary headers, source pin/harness and workflow topology,
export/dependency checks with fake outputs, and no-system-SQLite denial.
It does not run any compiler or native extension:

```sh
cd scripts
python3 -B -m unittest -v test_tori_native_vec_fixture
```

The real hosted fixture is not claimed successful by these unit tests.

### Windows file identity observation

The first exact hosted run (PR #55, run 53168795513, commit
`8f52c656a6fe99733e20d49261baae329678012f`) passed on macOS ARM64,
but Windows refused during local file observation (`local input changed on
open`). Both runners passed the original pure fixture tests. The old reader
compared all POSIX-style path/CRT-descriptor stat fields, which do not constitute
a portable Windows handle identity; the log did not identify the exact leaf.
The correction does not waive or mask the failed check.

The fixed Windows reader is bound by exact source SHA before evaluation. It
opens only a canonical runner-owned file via `CreateFileW` with
`FILE_FLAG_OPEN_REPARSE_POINT`, `OPEN_EXISTING`, `GENERIC_READ` and
`FILE_SHARE_READ` (no write/delete share). The actual disk handle must be regular,
non-reparse, single-linked and identified by nonzero full 64-bit volume serial / 128-bit file ID via
`GetFileInformationByHandleEx(FileIdInfo)`. The legacy `GetFileInformationByHandle`
64-bit file index is not guaranteed unique on ReFS and is never used as a
fallback; its attributes, link count, size and timestamps remain checked.
Bounded `ReadFile` bytes and handle metadata must be unchanged. A second
no-follow path handle must identify the same file while the first remains open;
canonical path and ancestor checks are repeated. All content pins and exact
binary checks still apply, and POSIX observation is unchanged. The small
non-executable bootstrap itself is still read using the original strict reader
with exact source hash before evaluation; refusal has no fallback.

The inert executable-suffix tests do not execute any program. Actual hosted
Windows success requires another exact run; the correction is not an installer,
Node/addon, interop or runtime proof.

The generic reader remains bounded to 64 MiB. An independent, explicitly
called Node link-member method admits only the exact previously reviewed
Node 24.24.0 Windows `node.exe` and `node.lib` name/size/SHA256 tuples under
a 128 MiB cap. No generic caller-selected larger read is available; Node's
signed manifest must still be verified independently. This fixture does not
call that method. No actual Node link member was read by these tests.

### Windows PE export observation

The next exact hosted run 53170152163 at commit
`b481f5bc96dcd6510b6631700f30b131c3f7d8e5` passed all 23 pure/held-file
fixture checks on Windows and reached native extension inspection. It refused
with `missing or ambiguous PE named export table`: the actual `objdump`
display heading was not captured, so it is not a verified export failure or
a reason to weaken the required entrypoint.

The replacement reads the exact already observed DLL size/SHA through the
existing held-file reader, parses the x64 PE32+ export directory from those
immutable bytes, requires a unique exact `sqlite3_vec_init` named export with
a valid ordinal and nonforwarded, raw-backed executable section address, and
refuses truncated, overlapping, out-of-range or inconsistent headers, sections,
arrays and strings. At that revision, dynamic import observations from `objdump` were retained,
as were the pre/post-load artifact SHA, architecture, and real standalone
in-memory loader/operation tests. No display-heading fallback is used.
Synthetic parser fixtures are inert and never executed.

Only superseded runs of the same PR number or main ref cancel each other;
this workflow has its own concurrency namespace. This is not a release or
installer readiness change.

### Windows PE import observation and bounded diagnostics

The next exact Windows run at commit
`f73ed98a808a0a5b19a8d3e889bd545db2cbfcc0` (run 53170859175) passed all
24 pure/held-file checks but then refused with `native tool output exceeds
fixture bound`. The old diagnostic does not identify the precise command.
`objdump -p` on PE images can print unrelated unwind/relocation data as
well as imports, so simply raising the subprocess output cap would not
make this a better import proof.

Windows DLL and standalone EXE import observations now use the exact held
binary size/SHA and the common bounded PE32+ section layout parser. Every
ordinary descriptor requires a simple library basename, bounded null
descriptor, coherent raw-backed null-terminated lookup/address tables,
valid import-by-name or ordinal values; the parser refuses malformed ranges,
aliases, duplicate DLL names, inconsistent initial IATs, delay/bound imports
and any existing disallowed dependency. The original separate extension and
host DLL allowlists, observed MinGW runtime DLL digests, architecture, exact
pre/post load SHA and actual standalone loader/operation tests remain. This
is static direct import evidence, not a transitive runtime DLL or app audit.

The fixed 256 KiB subprocess output cap is unchanged; explicit phases identify
source/toolchain/extension compile/host compile/inspection/load/integrity
refusals without dumping environment or arbitrary tool output. macOS retains
its existing native `nm`/`otool` checks. Windows no longer calls `objdump -p`
for export/import evidence. The runner toolchain observation still records
the bundled tool identities; it does not execute the Windows display tool.
