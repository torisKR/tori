# Native fresh-root lease review boundary

Review-only extension of the ordinary80 + FTS core initializer. No complete
marker, production startup/writer authority, migration, user data access,
installer, Node child handoff or release is enabled by this work.

## macOS

The Darwin implementation requires an already created, canonical, symlink-free
Tori directory. It holds an owner-controlled parent directory descriptor and
its child opened relative to that descriptor with no-follow flags, both on
the same local APFS device. The child must be owner mode 0700. The ordinary
review lease uses a nonblocking exclusive advisory flock on that directory,
checks descriptor/path identities and owner/mode/extended security before
use, before/after transactions, and checks new main/journal files relative
to the held root. The lease remains one use across copies. Closing the
lease releases descriptors only, not data.

Darwin file mode is not proof of ACL absence. The strict review parser accepts
only an explicit, exact extended security record with a valid returned bitmap,
file-security magic, no-ACL sentinel and zero flags; it separately requires
no security extended attribute. Omitted, unsupported, truncated, noncanonical,
unknown or malformed results deny. This is intentionally restrictive, not
a universal APFS parser: systems that omit the extended attribute rather
than returning the explicit sentinel will be refused. No native macOS
runtime evidence yet establishes that normal newly owned roots pass or
that Go/Node writer handoff is safe. The system metadata function is resolved
from the fixed system libSystem path, never a caller-selected library.

The package has a real Darwin source implementation but no native API,
lock, ACL inheritance, SQLite, or adversarial filesystem behavior has been
executed on macOS. This advisory lock is for cooperating review processes,
not a sandbox against a hostile same-user process, changed ancestor, mount,
or path-based SQLite TOCTOU. A production launcher must enforce a verified
ownership and transaction capability throughout Go and Node access.

## Windows

The Windows factory remains unavailable. The separate read-only boundary
probe accepts only a narrow canonical drive-letter path ending in Tori on
local fixed NTFS, no UNC, ADS, device names, reparse points, alternate path
spellings, or mount/volume changes. It opens single validated components
relative to descriptor-held ancestors using NtCreateFile, refuses reparse
traversal, holds directory descriptors without delete sharing, and checks
exact normalized final path plus volume/file identity. It requires the
current non-impersonating process user to own the root and parent, with
non-defaulted protected DACLs whose simple allowed ACEs grant only the
owner, SYSTEM or Administrators. It checks a bounded empty-directory
enumeration and reopens the final descriptor for identity/ACL/empty
rechecks. Unknown or ambiguous evidence is refused.

This is a metadata observation, not a cooperating exclusive bootstrap lease.
The returned report cannot authorize initialization even when it observes
an empty owner-controlled boundary; all descriptors close on return. No
directory, lock, DB or ACL is created/altered and no existing file content
is read. Windows named-object/lock-file selection, owner/security and
cross-process lifetime, sharing semantics, handle-relative content creation,
sidecar checks and Node/Go transaction handoff need native proof before an
opaque review lease can be issued. No use of path-only locks or caller
booleans as authority. The Windows APIs have not been executed on Windows.

## Separate Windows zero-share descriptor observation (review only)

The additional native source probe opens the final validated root component
with zero sharing and read-only list/metadata/security rights, under the
same descriptor-relative local-NTFS and owner/protected-DACL policy. It
observes whether a second incompatible root-directory/list open is denied
with the exact sharing-violation status while the first descriptor is held.
A successful second open, ambiguous error, reparse, unknown metadata, or
changed descriptor denies. It restarts bounded kernel directory enumeration
on the held descriptor before and after the incompatible-open observation,
and permits only literal dot entries followed by native end of enumeration;
nonempty, duplicate, malformed, or unknown entries deny. It rechecks all
ancestor/root descriptor identity and parent/root ACLs. No file content is
opened or changed. All descriptors close on return.

This is **not** a Windows write lease. Even hypothetical native success only
observes one incompatible root reopen denied, not exclusion of child-file
opens, all metadata writers, held handles in another process, privileged
callers, ACL changes, or crash/reparse/mount races. It cannot authorize a
bootstrap, returns no lease, and the existing acquisition factory remains
unavailable. Actual native Windows sharing, directory enumeration, ACL,
handle-relative exclusive creation and durable writes still must be tested
on a disposable owner-private NTFS root before any product caller. Linux
portable parser fixtures and Windows package cross-compilation are source
evidence only. There is no production or application change.

Primary Microsoft API contracts: [NtCreateFile sharing and relative opens](https://learn.microsoft.com/en-us/windows/win32/api/winternl/nf-winternl-ntcreatefile),
[FILE_FULL_DIR_INFO](https://learn.microsoft.com/en-us/windows/win32/api/winbase/ns-winbase-file_full_dir_info),
[FILE_INFO_BY_HANDLE_CLASS](https://learn.microsoft.com/en-us/windows/win32/api/minwinbase/ne-minwinbase-file_info_by_handle_class)
and [GetFileInformationByHandleEx](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-getfileinformationbyhandleex).

## Evidence and native test prerequisites

Portable synthetic tests enforce explicit Darwin no-ACL record parsing and
strict Windows path/ACL policy. Linux synthetic ordinary-lease regressions
continue to exercise actual cooperating cross-process flock, copied-lease
denial and no-mutation refusal. Cross-compilation is type/source evidence
only, never OS behavior. Native macOS/Windows CI must test with disposable
review-owned roots: no ACL vs explicit inherited/foreign ACL, link/reparse
and directory replacement, volume/mount changes, parent changes,
foreign/stale lock owner, second cooperating process, process crash,
journal creation ACL/identity, rollback and committed-but-unverified
handling. Do not use actual user databases, GUI startup, vec0, native
addons, source corpus or inherited migration routines. Preserve raw
existing databases and reject all nonempty roots before any write.

Reference API contracts (not additional provenance or behavioral proof):

- Apple XNU [getattrlist(2)](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/man/man2/getattrlist.2),
  [file-security record](https://github.com/apple/darwin-xnu/blob/main/bsd/sys/kauth.h) and
  [attribute definitions](https://github.com/apple/darwin-xnu/blob/main/bsd/sys/attr.h).
- Microsoft [NtCreateFile](https://learn.microsoft.com/en-us/windows-hardware/drivers/ddi/wdm/nf-wdm-ntcreatefile),
  [GetSecurityInfo](https://learn.microsoft.com/en-us/windows/win32/api/aclapi/nf-aclapi-getsecurityinfo),
  [FILE_ID_INFO](https://learn.microsoft.com/en-us/windows/desktop/api/winbase/ns-winbase-file_id_info)
  and [reparse points](https://learn.microsoft.com/en-us/windows/win32/fileio/reparse-point-operations).
