# Windows x64 ConPTY source compile and export observation

This is a bounded **component fixture**, not an installer or terminal runtime.
Neither the source-only gate nor full release admission is changed.

## Exact source and target contract

- Existing lock SHA256: `b807ad943760472c8d367ceb24e13e9b565a2a57bc1f117cfaccbdc21d582c68`.
  `node-pty@1.1.0-beta43` remains an unresolved, non-archive-equivalent
  production component. The immutable tagged source is
  [microsoft/node-pty c1ee2b16225439e1a62851f23e3b19c1c13afedb](https://github.com/microsoft/node-pty/tree/c1ee2b16225439e1a62851f23e3b19c1c13afedb).
  Its source manifest declares version 1.0.0; the existing receipt records
  the exact publisher version rewrite. This fixture never rewrites that source
  manifest, runs its scripts, or claims a complete locked package.
- Exact `node-addon-api@7.1.1` MIT headers:
  [nodejs/node-addon-api 5e96a5460f2538a06f87e592d6aa349a7f08b04a](https://github.com/nodejs/node-addon-api/tree/5e96a5460f2538a06f87e592d6aa349a7f08b04a).
  Existing source pins are rehashed before use. All 13 selected raw source,
  header, MIT notice and inert build/package metadata members are fetched
  from their immutable official commit URLs, checked against exact size,
  SHA256 and Git blob SHA1, and retained only in new disposable runner
  storage. No archive, source map, prebuilt, bundled DLL, OpenConsole,
  WinPTY, vendor payload, package-manager or lifecycle acquisition.
- Existing independently reviewed Node 24.24.0, signed release manifest
  pins, Windows x64 executable, Node.lib and headers are reused through the
  exact hash-bound ABI fixture helper. Existing strict Win32 file reader
  observes materialized source and retains read-only, no-write/no-delete
  sharing handles across the isolated export-only native initialization.
  The observed hosted VS2022 compiler/linker/SDK and explicit kernel32.lib
  and shlwapi.lib provide **component evidence**, not a production toolchain
  attestation.
- Build precisely `conpty.node` from `conpty.cc` + `path_util.cc` and
  `conpty_console_list.node` from its one translation unit. No `binding.gyp`
  execution. Assert expressions are retained (`/UNDEBUG`). Read the two
  exact held AMD64 PE32+ DLL images without a display-text or loader
  fallback. Validate section/RVA ranges, exactly two distinct named
  executable non-forwarded Node-API exports, ordinary import descriptors
  and bounded thunks, including the explicit official `node.exe` import.
  Reject malformed/aliased/bound/delay imports and unexpected library
  basenames. Only then load the same exact two privately built files
  through the exact official Node process. The owned probe observes only exported function names and
  JS function types: no function invocation, published wrapper, child
  console/process, pipe operation, resize, clear, kill, attach, shell command
  or application. The workflow writes no uploaded artifacts or releases.
- Read-only owned-repository PR/push/dispatch jobs, exact source checkout,
  pinned Actions, old worktree line endings preserved. The actual runner
  must produce a fresh success receipt. The first hosted Windows fixture
  reached native PE inspection after all five compile/link commands, then
  refused the grouped display-text observation (run 53197798208/job
  164737738412). The exact failing export/import sub-check was not logged.
  This correction observes the raw held PE bytes and reports separate,
  bounded component/inspection phases; it is not a claim that a subsequent
  hosted run has succeeded. No local native compilation, Windows process
  or artifact creation is claimed by this private candidate.

## Why terminal runtime remains on HOLD

The reviewed upstream source includes optional bundled ConPTY and WinPTY
branches; reproducing a compile is not proof that Tori safely excludes those
routes. The existing JS loader tries debug/prebuild and alternate relative
locations, and terminal cleanup enumerates numeric console PIDs before
signaling. These require separate exact owned-path and process-ownership
review. The upstream native `conpty.cc` line 108 has the side-effecting
`assert(remove_pty_baton(baton->id))`, which disappears in an NDEBUG build.
The vector of batons is also accessed from both the main and process-exit
threads without an explicit shared synchronization/ownership boundary.
The fixture leaves these paths untouched and does not call them.

A future reviewed source derivative needs target-supported system ConPTY
admission with supplier branches explicitly excluded, exact native binding
paths, synchronized owned handle cleanup without stale PID signaling,
proper error/pipe/terminal lifecycle behavior, and actual isolated
spawn/write/resize/exit tests. Then normal package resolution, application
integration, closure, native install/sign/launch, and release gates remain
separate. The current fixture cannot serve as any of those proofs.
