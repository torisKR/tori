# Independent Tori release checks (stable UI; explicit preview prerequisite)

The About page performs a user-initiated metadata check only. The inherited
Alma updater, automatic check, local host registration, legacy feed/self-test,
download, restart-to-install and restore-on-update paths remain disabled.
There is no production trust key or verified installed-identity producer in
source preview. Neither a numeric OS bundle version nor an environment
variable can make an immutable preview a stable release.

The future approved native producer must bind a signed pre-package
`TORI-INSTALLED-BUILD-IDENTITY-V1\x00` envelope to the actual installed
executable and platform signature. Its exact fields identify the repository
and application, target, channel, numeric version, immutable build label,
tag, release sequence (authoritative source CI run number), source commit
and tree, source CI run/attempt, and build run. It cannot contain the
final installer bytes/hash or assigned GitHub asset/release IDs: the
installer does not yet exist when its embedded identity is signed.
The independent final `TORI-RELEASE-MANIFEST-V1\x00` envelope is signed
after building and verifying the artifact and assigning GitHub IDs. A
reviewed installer could separately retain a verified final receipt after
installation; it must not embed a self-referential final envelope inside
the artifact it hashes.

No unverified local file, package metadata field, preference, environment
value or caller-provided trust key is a runtime source for the installed
identity. `ReviewedInstalledBuildIdentity` remains empty and must not be
changed without independently reviewed native build/installation ownership
and trust-anchor integration. Even with a future key, an absent or invalid
signed installed identity for the explicitly requested channel refuses before accessing a network.
The actual About UI remains stable-only and explicitly says preview updates
are unavailable. The pure preview discovery prerequisite below is not yet
connected to that UI or to an installed identity producer.

The checker validates the distinct signed final release envelope against
the exact repository ID, official release ID, exact stable or immutable preview tag/peeled lightweight
commit, official commit tree, and complete signed asset inventory and
digest metadata. A stable candidate must increase both numeric base
version and authoritative release sequence from the trusted installed
build, and originate from a different source commit. “Current” means all
signed build fields shared by the installed pre-package identity and the
final release manifest match exactly. In-memory observations bind the
exact installed payload digest/key/target and final signed payload digest;
a later check cannot regress an earlier observation in this app process.
The About state survives closing and reopening Settings, including a
failed subsequent check. There is no durable high-water persistence;
actual installation/rollback enforcement must be independently verified.

### Explicit preview metadata discovery prerequisite

The checker now supports a separate, **explicit** `LocalBuild.PreviewOptIn`
request for a signed installed identity whose channel is already
`preview`. False requests stable only; true does not switch a stable
installation's channel. The signed pre-package build identity is verified
before HTTP, including the exact target, base version, immutable
`X.Y.Z-preview.g<full-source-commit>` build label, tag and sequence. The
OS's numeric version, environment and arbitrary URL cannot select preview.
There is no persistent preference, automatic polling, download or install,
and current production cannot access the network because both the reviewed
key and installed-identity producer remain absent.

Stable keeps the exact `/releases/latest` path and strict version increase.
Preview uses fixed anonymous official repository release-list pages (20
rows per page, at most five pages including a required terminal empty
page, at most 16 native preview candidates). It never follows pagination
links or redirects. It checks the link's official shape but constructs its
own next fixed URL. Advertised next pages must be nonempty, a known last
page must be consistent and immediately precede the terminal empty page,
and Link assertions must agree across both scans. Contradictory or changing
pagination metadata fails closed. An incomplete list, malformed/unverified immutable
preview release, duplicate tag/ID/source/asset/sequence, sequence-version
regression or changing list produces verification failure, never an older
fallback. The sole non-native exception is the known historical source-only
`v0.1.0-preview` tag with draft=false, prerelease=true, zero uploaded
assets and the official exact lightweight commit
`60caaf4e408475f30a18d87b241944eb53db9bb3`; it cannot become a candidate.
Other unknown prerelease tags fail closed.

All native preview manifests in the bounded complete list must verify,
including exact signed same-channel tag/source/sequence, official release
ID and all uploaded native asset IDs, names, sizes and SHA-256 digests.
Selection orders by **signed source CI sequence**, not release-list order,
semantic version alone or publication timestamp. The whole projected
list is checked again, then the selected release is fetched by its exact
official ID and its tag/commit/tree independently checked. A newest release
without the local target fails, rather than offering a prior release.
A preview candidate must have a strictly higher sequence, different source
commit and a numeric base version no lower than the trusted installed
build (or a prior verified observation). This permits a new main-merge
preview at the same base version. Exact shared signed build fields mean
Current; preview result versions expose the full immutable build label.
The repeated checks detect observable list changes, not an atomic GitHub
snapshot or durable rollback proof. Once the repository exceeds the
bounded complete-verification budget, a separately signed and reviewed
latest-preview index or other complete proof is needed; do not silently
truncate or presume the first API page is authoritative.

A successful candidate still has `InstallReady()==false`. The bounded
byte-verification helper is a separate prerequisite, not a download or
install action. No credentials, ambient proxy configuration, external
redirect, opaque signing scheme, user data, native installer or
background polling is used by today's production preview. The test-only
deterministic synthetic fixture keys and loopback metadata are not trusted
production inputs.
