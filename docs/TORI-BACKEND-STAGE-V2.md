# Tori backend stage v2: real components, not an installer

This stage joins the reviewed Go backend component, a separately verified
official Node runtime, and split server/worker compiler outputs under one
independently checked private file inventory. It is an intermediate build
milestone; **it cannot run, install, sign or publish Tori**.

## 1. Split compilation on Linux x64

Start in a trusted checkout at its exact reviewed Git commit. Use an
independently reviewed Node 24.24.0 Linux x64 executable and the official
esbuild 0.27.2 API and Linux-x64 compiler archives for the committed
`pnpm-lock.yaml` pins. Prepare the archives, exact registry metadata and
SLSA provenance statements out of band; the compiler does not fetch packages.
The six expected filenames are `esbuild.tgz`, `esbuild.metadata.json`,
`esbuild.attestations.json` and the corresponding `esbuild-linux-x64.*`.
The checked-in CI uses those two fixed MIT packages only, without npm
installation or package lifecycle scripts.

```sh
python3 -B scripts/tori_stage_node_compile.py \
  --source-commit "$REVIEWED_COMMIT" \
  --compiler-dir "$VERIFIED_COMPILER_INPUTS" \
  --node "$VERIFIED_NODE_EXECUTABLE" --node-sha256 "$VERIFIED_NODE_SHA256" \
  --output "$NEW_PRIVATE_COMPILED_ROOT" --evidence "$NEW_PRIVATE_COMPILE_EVIDENCE"
```

The reviewed source manifest constrains the exact sources and literal local
graph; checked-out driver and manifest bytes must be bound to the commit.
For locally reviewed tooling not in that commit, the explicit independent
tooling SHA-256 options must be provided. Do not derive an approval by hashing
an untrusted binary or script. The compiler checks the lockfile archive
integrities and registry provenance-subject consistency; that is not Sigstore
signature authentication. Node itself must match the independently verified
official binary digest before it executes the compiler tools.

The output is a real ESM split server, chunks and seven workers, parsed but
never linked or evaluated. The guard's initial static dependency closure
must not eagerly import a third-party package or the guarded server chunk.
All third-party specifiers remain unresolved until a separate dependency
and redistribution review. The compile receipt cannot mark release-ready.

## 2. Assemble and independently verify an inert stage

First produce the [Go component](TORI-GO-COMPONENT.md) for the same commit
and declared version. The separate Node-input receipt must record the
official archive and platform executable, license, checksum and signature
verification. The v2 script binds externally reviewed receipt hashes and
validates file bytes, mode, architecture and exact inventory; it does not
independently authenticate signatures or prove native runtime compatibility.

```sh
python3 -B scripts/tori_stage_v2.py assemble \
  --stage-root "$NEW_PRIVATE_STAGE" --target linux-x64 \
  --version "$DECLARED_VERSION" --commit "$REVIEWED_COMMIT" \
  --go-root "$GO_COMPONENT" --go-receipt "$GO_RECEIPT" --go-sha "$GO_RECEIPT_SHA" \
  --node-root "$NODE_COMPONENT" --node-receipt "$NODE_RECEIPT" --node-sha "$NODE_RECEIPT_SHA" \
  --compile-root "$COMPILED_COMPONENT" --compile-receipt "$COMPILE_RECEIPT" --compile-sha "$COMPILE_RECEIPT_SHA"
```

Run the same command with `verify` replacing `assemble` to independently
verify the staged bytes against the inputs. Input roots must be separate
from the output; no existing stage is overwritten. All payload files are
mode 0600 and directories 0700. Never change these modes merely to start
the app from this directory. The manifest records missing roles and
`runtime_verified: false`, `release_ready: false`. A macOS ARM64 or Windows
x64 partial Go+Node stage uses its matching target and receipt, without
the Linux-only compiler arguments; cross-target runtime verification is
not implied.

## 3. Before distributing a native build

Resolve lockfile-bound package/native-addon and license closure without
unreviewed lifecycle or vendor/model downloads. Verify same-instance
Go-owned bots/rooms and a credential-free Node operation in an isolated
runner; check that a Node-down/Go-green process is not accepted as healthy.
Then build and test platform-native desktop artifacts, signature and
notarization, install/upgrade/uninstall ownership and data preservation.
Inherited Alma takeover and update endpoints are not a release route.

The [native release preflight](tori-native-cd.md) remains read-only and
blocked until those facts exist. Neither a published source archive nor
a successfully assembled partial backend is a desktop release. Review
the remaining distribution HOLD entries before creating any new archive
or installer, preserve the original MIT and applicable third-party notices,
and do not advertise Homebrew or WinGet commands without real artifacts.
