# Windows reviewed JS source readback — component fixture only

This workflow does not produce or authorize a Windows backend stage, installer
or release. It keeps the Linux producer's original target, exact source commit,
tree, lock and source version (including the dev suffix when present). Current
Linux-only stage admission is unchanged.

## What is transferred

The owned-repository, exact-head Linux job uses the existing reviewed compiler
with the two pinned MIT compiler inputs and exact Node 24.24 host digest. It
compiles twice in independent new runner-owned directories and verifies the
complete source/graph/provenance bytes, exact output files and actual role
inventory. The source-import verifier, palette check and exact held-source
report must pass before any transfer; missing/changed held policy exceptions
are refusal, not permission to supply a dependency. The packet has only:
the exact reviewed public-source-derived UTF-8 server, seven workers and chunks;
their compile receipt, compiler provenance and static traversal; and the exact
public project, upstream, palette, icons, ACP and retained non-audio license/
notice texts. All paths are canonical fixed roles or exact reviewed chunk
name shape, no extras, casefold collisions, binary packages, source maps,
private data, user environment/credentials, installers or held assets.

A GitHub Actions artifact in a **public repository is not confidential**:
people with repository read access may download it. The fixture explicitly
transfers only reviewed public-source text, in a single bounded JSON packet,
for one day. Do not repurpose it for a private payload or native artifact.
Its exact payload SHA-256 is passed through the same run job outputs;
the pinned download action selects only one validated numeric artifact ID
from the producer. The consumer demands the same repository/run/attempt,
exact checked-out commit/tree/lock/version, complete packet inventory, every
file digest/size and exact source notices. A rerun of only the consumer with
a stale earlier-attempt packet is intentionally refused; rerun the whole
fixture to obtain matching evidence.

## What Windows actually observes

On the owned Windows x64 hosted runner, the fixture verifies the exact signed
Node 24.24.0 release checksum manifest and Windows node.exe bytes using the
independently reviewed #55 helper pins and PE inventory. It uses strict
FileIdInfo128 held file identity (no reparse point or hardlink aliases) to
read the received packet and every newly materialized text member. The
packet remains inert; no package manager, native addon loading or module
resolution. The trusted parse driver receives already digest-checked text
via stdin. Native Node constructs SourceTextModule objects and reads static
module requests only, comparing exact local/builtin/external static records
to the Linux compiler traversal. It never links or evaluates those modules,
calls a dynamic import, loads a third-party package, or starts Tori. The
executable and trusted parser read handles stay open without write/delete
sharing during the child; this is a controlled hosted fixture, not proof
against an administrator or arbitrary same-user process.

A successful result would be a Windows native syntax/static graph observation,
not a target-native compiler build, module resolution, dynamic import execution,
application or release receipt. Platform-specific code semantics and full exact
Windows lock closure, addon loading, Tori-only fresh database ownership and
same-instance Go+Node runtime, installed build identity and genuine signed
installer remain distinct unmet gates. Current dev source cannot be relabeled
as stable 0.1.0, and Linux producer receipt cannot be relabeled as Windows.
The private pre-release source review and independent future signing/install
validation remain required. No source gate, CD or updater state is changed by
this fixture.
