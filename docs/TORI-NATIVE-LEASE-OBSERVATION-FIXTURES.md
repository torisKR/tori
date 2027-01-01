# Native lease observation fixture plan (not executed yet)

Three test-only files, selected on macOS ARM64 or Windows AMD64. They do
not change the platform lease factories, app startup or any persisted
schema. No user DB, home directory contents, addon/vec0, application,
installer, release, credentials or network access is required.

## Host prerequisites and observed status

Use an actual macOS ARM64 host with a local APFS runner temp (for example
macos-15), or an actual Windows AMD64 host with a fixed local NTFS runner
temp (for example windows-2022). Use the exact, independently verified
native Go 1.26.0 distribution and already reviewed pinned Go module
cache, including the checked-in ncruces replacement. No cross-target
test runner or emulator is an OS observation. No broad build/package
scripts are invoked. Set TORI_NATIVE_FIXTURE_ROOT explicitly to this
job's RUNNER_TEMP. The fixture resolves that exact temp, creates only
an independently named new child directory and its synthetic Tori root,
and does not enumerate or modify existing runner files. Existing home/
product root paths are refused; cleanup uses only nonrecursive removal
of the known test-created empty directories.

Unset opt-in yields a test skip with status=not-requested. On an opted-in
host, an unavailable strict contract yields status=unsupported and an
actual test failure. Any false authority, contested acquisition,
unexpected data/fixture change or child-process ambiguity fails. A host
is observed only when both the exact targeted test passes (including
cleanup) and emits its platform-specific status=supported
TORI_NATIVE_OBSERVATION line. A successful compile, skipped test,
unsupported status, or absent marker is **not** a positive receipt.

## macOS fixture

Create a new owner 0700 parent and Tori root. Check the actual relative
directory descriptors, local APFS/device identity, and explicit
extended no-ACL evidence from the existing strict Darwin parser. An
omitted/unsupported ACL record is not proof of no ACL: the fixture
requires the review factory to deny and emits an unsupported failure.
No ACL removal or repair is attempted to force a pass. If actual native
metadata satisfies the contract, acquire the opaque reviewed directory
flock, then run only the same focused synthetic Go test binary as a
separate process. That child independently checks the same temporary
owned root and verifies that the actual kernel's nonblocking exclusive
flock returns a lock-contention error; the review factory must also deny.
Close/reacquire after the competing child exits. Root stays empty;
no SQLite or DB initialization. This proves the narrow participating
review lock observation, not same-user/ancestor/mount resistance,
journal ACL inheritance, production writer handoff, native installer,
actual application startup or performance.

## Windows fixture

Create new synthetic parent/root directory objects with an explicit
protected owner ACL at creation, never edit an existing ACL or file.
Observe the prior read-only descriptor/ACL boundary and the separate
zero-share directory-handle probe. The latter must observe the actual
denial of an incompatible final-root reopen while held and release all
descriptors. A separately held existing read/list directory handle
must cause the zero-share probe to deny; after closure the observation
can be repeated. An independently created synthetic unexpected child
directory must cause refusal and stay untouched. No DB/file content
writes are attempted: only creating and removing known empty fixture
directories is test setup. Windows review lease acquisition must remain
unavailable even with all external evidence flags. The result does not
prove child-file exclusion, crash semantics, native ACL/write handoff,
or authorize any Windows bootstrap.

## Focused commands for later reviewed actual native execution

Run from the exact candidate server-go module. On native macOS ARM64:

    export TORI_NATIVE_FIXTURE_ROOT="$RUNNER_TEMP"
    export GOTOOLCHAIN=local GOENV=off GOWORK=off GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOMAXPROCS=2 GOFLAGS=-buildvcs=false
    "$TORI_TEST_GO" test -json -mod=readonly -p 2 -count=1 -run '^TestDarwinARM64NativeFreshLeaseObservation$' ./internal/torifts

On native Windows AMD64 PowerShell:

    $env:TORI_NATIVE_FIXTURE_ROOT = $env:RUNNER_TEMP
    $env:GOTOOLCHAIN = 'local'
    $env:GOENV = 'off'
    $env:GOWORK = 'off'
    $env:GOPROXY = 'off'
    $env:GOSUMDB = 'off'
    $env:CGO_ENABLED = '0'
    $env:GOMAXPROCS = '2'
    $env:GOFLAGS = '-buildvcs=false'
    & $env:TORI_TEST_GO test -json -mod=readonly -p 2 -count=1 -run '^TestWindowsAMD64NativeExclusiveBoundaryObservation$' ./internal/torifts
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Configure the verified native compiler/module/cache paths separately;
no automatic dependency acquisition or public CI/release change is
authorized by this document. Keep native evidence clearly scoped;
the hard application preview/lease/installer gates stay unchanged.
