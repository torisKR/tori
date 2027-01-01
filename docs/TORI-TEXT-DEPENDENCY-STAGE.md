# Tori private lock-snapshot text materializer (review only)

This scratch tool is not an installer or a runnable Node runtime. It does not
download, execute, import or resolve package code. It reads only caller-reviewed
receipt files and exact local archive bytes, checks the caller-approved exact
Git-bound lock and matching actual compile/closure proof, then writes inert
UTF-8 copies. The initial evidence below is historical, not the current lock.

Layout:
- manifest.json: exact source and lock, approval receipt digests, declared root
  bindings (present or missing), conditional undeclared root choices kept
  unbound, every selected snapshot and exact required/optional dependency
  edge. Edge state is materialized, known-but-not-materialized, or platform
  excluded. Unknown snapshot/ref or required platform incompatibility fails.
- snapshots/<sha256(full snapshot ID)>/package/<path>: exact reviewed files
  separately copied per peer-context snapshot, even when tarball bytes match.
- notices/<snapshot-id>/<sha256>-<name>: separately reviewed supplemental
  copyright/license texts. These are explicitly NOT represented as original
  archive members and never enter executable package directories.
- No node_modules, symlinks, hardlinks, native binary, host path link, package
  manager expansion, downloads, lifecycle execution or fake dependency stubs.

Every stage directory is 0700, every file regular single-link 0400. Paths
must be explicit absolute, canonical, and symlink-free. A new output must
be disjoint from the source repository, closure evidence directory,
compile-proof directory, reviewed tool directory, receipt roots, archives,
license and other approved material/evidence roots: equal, child, and
ancestor paths are refused before tooling runs or any stage write. The
same checks run again immediately before stage creation. No existing
review inputs are modified. Independent
static readback verifies exact file/directory inventory, per-file digest/size,
full snapshot identity and edge state. Manifest is private and incomplete;
runtime_executed=false, node_resolution_executed=false, release_ready=false,
resolution_complete=false. Local main/module/types/exports path existence
is conservative static evidence only, NOT actual Node resolution or code
link/evaluation. Conditional exports/platform/peer behavior remains unverified.
An optional dry strict closure check rejects selected missing snapshots or
undeclared roots before writing any output. Known missing packages remain
explicit in normal partial proof; no unknown/unresolved version guess.

Reproducible tests:
    python3 -B -m unittest discover -s scripts -p test_tori_lock_snapshot_materializer.py

The synthetic tests use only the Python standard library and do not import
PyYAML, Node, package-manager or application dependencies. The actual lock
materialization CLI requires existing separately reviewed host parsing tooling
PyYAML exactly **6.0.3** (not an application/runtime dependency). Provide its
approved package directory explicitly with --pyyaml-root and the reviewed
aggregate source inventory SHA256
fdbb0a32a42f2cc0130d95b1083513c8f684fc147e3ab4455a9f542ca48043df
using --pyyaml-source-sha256. The script verifies every one of the 17 .py
source files before importing a private pure-Python copy; no ambient YAML
import, no native libyaml extension or native wrapper executes. No pip
install is performed and synthetic CI tests use only the standard library.
The hash is a pin of the separately reviewed local source tool, not an
assertion of complete package-publisher attestation. The candidate's Git
verification helper must match the exact separately approved SHA256; the
materializer executes verified helper bytes (not a mutable file path), then
checks its raw Git blob against the exact source commit. Use a trusted
Python interpreter, preferably isolated (-I -B), for the CLI.

Run against exact candidate using CLI flags explicitly shown by
`python3 -I -B scripts/tori_lock_snapshot_materializer.py --help`. To independently
recheck an existing inert stage with its already approved expected digest:

    python3 -I -B scripts/tori_lock_snapshot_materializer.py verify --stage /absolute/private/stage --manifest-sha256 <approved_sha256>

 CLI
requires exact reviewed Git commit, closure and compile proof digest. Historical
79c78cf lock SHA64d6047e... and actual compile proof0522e71e... bind only
the historical graph and lock. Later direct-pin changes for provider-utils
and domino require regenerating exact current lock/closure/compile proof
and rebinding each package review to unchanged exact snapshots, archive
integrity and members. Old plan/receipt lock digests fail closed; historical
conditional-root counts are not statements about current declarations. Package review receipts may predate the current commit if current exact
lock resolution / peer snapshot matches; receipt source commit and current
source commit recorded separately. Registry/provenance fields are retained
from caller-approved receipts; script re-verifies lock/archive/member SHA and
source snapshot, not independently all registry or repository signatures.
No license/legal clearance implied.

ACP optional review (full-conditional scope) prior exact 17 regular textual
members, 129318 bytes, original MIT notice. 1/469 snapshots selected and five
required exact dependency edges still missing. SQLite native separately
verified component is not eligible for this text-only materializer. No user DB,
real OAuth, bots or tools accessed. Eager receipt subset only from independently approved exact receipt, not all
potentially available packages on Internet. The historical first eager proof at 79c78cf
was 11/277 snapshots, 266 missing, 1,859 exact package files (16,515,632
bytes), 10 supplemental notice files (59,550 bytes), plus the manifest:
1,870 verified regular files. Of outgoing edges of the 11 packages, 12
point to present exact instances and 34 to known absent ones. Seven
declared eager roots had a logical instance; at that historical snapshot
provider-utils was an undeclared conditional root. Subsequent direct root
pin changes must be evaluated against the newly reviewed current lock, not
inferred from this older proof. No actual
runtime root links exist. OpenAI package archive was not acquired because
preflight identified an MP3 member. For the separately approved ai@7.0.30
documentation only, the five verified data-URI markers are literal
truncated PNG header examples followed by ellipsis or a dynamic template
placeholder, not an encoded media payload. No actual media is copied;
other data media markers and opaque runs are rejected. A documented
prepublishOnly script in one reviewed package is preserved inert, never
executed; installation/lifecycle hooks remain disallowed.

A future runtime stage must explicitly review missing snapshots and source
assets, verify current direct root declarations against the exact approved
lock and current compile evidence, preserve full
peer-context resolution, stage target-native ABI verified dependencies and
runtime, test actual isolated Go+Node readiness and wrong/missing child
negative cases, and native signing/installation before release. This layout
does not allow actual Node runtime package search and cannot be used to claim
a usable installation. Do not enable launch/prod guard from this proof.
