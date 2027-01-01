# Independent Tori release checks (stable metadata only)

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
signed stable installed identity refuses before accessing a network.
Preview update support is explicitly deferred until its own signed
identity/opt-in/ordering contract is reviewed.

The checker validates the distinct signed final release envelope against
the exact repository ID, official release ID, stable tag/peeled lightweight
commit, official commit tree, and complete signed asset inventory and
digest metadata. An update candidate must increase both numeric base
version and authoritative release sequence from the trusted installed
build, and originate from a different source commit. “Current” means all
signed build fields shared by the installed pre-package identity and the
final release manifest match exactly. In-memory observations bind the
exact installed payload digest/key/target and final signed payload digest;
a later check cannot regress an earlier observation in this app process.
The About state survives closing and reopening Settings, including a
failed subsequent check. There is no durable high-water persistence;
actual installation/rollback enforcement must be independently verified.

A successful candidate still has `InstallReady()==false`. The bounded
byte-verification helper is a separate prerequisite, not a download or
install action. No credentials, ambient proxy configuration, external
redirect, opaque signing scheme, user data, native installer or
background polling is used by today's production preview. The test-only
deterministic synthetic fixture keys and loopback metadata are not trusted
production inputs.
