# Mac ARM64 explicit restrictive ACL observation (fixture only)

The existing ordinary no-ACL lease contract remains unchanged and refused
on the observed Mac host: a missing packed security attribute, a protected
system xattr refusal and a null ACL getter are not positive no-ACL evidence.
This separate experiment does not reinterpret any of those outcomes.

The proposed alternative **adds no access grants**. On an actual, non-root
owned local APFS scratch object with exact BSD mode 0700 (directory) or
0600 (file), the entire explicit ACL is exactly one deny ACE for the
actual owner's public Membership UUID. The restrictive ACE denies change
owner and write extended attributes. It grants nothing, has no inherited
ACE flags or other principal, and uses no ancestor ACL grants. Unresolved
ordinary permissions remain subject to the BSD mode policy. This is not
protection from a privileged administrator, an impersonating process,
or a hostile process already acting as the same user.

Apple documents sequential deny/allow evaluation and BSD fallback in the
[File System Programming Guide](https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemDetails/FileSystemDetails.html).
Apple's public [Membership UUID API](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man3/mbr_uid_to_uuid.3.html)
binds the current owning EUID without displaying identities. The public
ACL and filesec APIs create the new objects with ACL_FLAG_NO_INHERIT, before
any fixture data is written. The Apple kernel's published
[creation inheritance implementation](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/kern/kern_authorization.c)
explains the flag and why it is useful at creation. Its persistence is not
assumed; exactly the two constructed opaque representations (with the
creation flag or with no ACL-level flags) are allowed. In either case every
ACE byte must match the reviewed one-entry deny policy; no unknown flags,
additional entries, grants, principals, or truncated evidence are accepted.
We do not assert that published XNU source is the exact binary installed on
the hosted runner.

The fixture obtains a positive non-null
[descriptor ACL](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man3/acl_get_fd_np.3.html),
checks the public entry tag, UUID, permission and inheritance bits and
compares the complete opaque public acl_size/acl_copy_ext_native result
to the separately constructed exact expected ACL. A null, unavailable,
wrong-length or different result denies; no private structure or xattr
access to system security metadata is used.

On two newly created dummy files with the same private mode and EUID,
the control ACL denies ownership changes only; the restrictive ACL
additionally denies writing extended attributes. Ordinary synthetic file
content must roundtrip under both. Creating a one-byte, non-system fixture
attribute must succeed on the control and be denied on the restrictive
file (access refusal only, not unsupported or missing object evidence).
The refused file's ordinary marker must remain absent. This provides a
specific actual same-user restriction beyond a mere metadata comparison.
The initial and final native ACL/identity checks use held descriptors;
the process uses the known hosted runner scratch, a random exclusive
new directory and exclusive new dummy leaves, never a path selected by
the app or user. Cleanup is limited to the exact created objects after
name/held-object identity and ownership checks, without recursive removal,
ACL repair, privilege changes, or touching pre-existing data. Failure logs
only a fixed phase label, not raw metadata or identities.

All three synthetic objects are then independently reopened using descriptor-
relative openat calls with no follow, no file creation and no write access.
Held and reopened same-object identity, UID/mode/link count, GID, size,
flags and modification/change timestamps must agree, and the exact ACL,
read-only file bytes and ordinary marker state are rechecked. Two distinct
root open descriptions (not dup or inherited handles) must demonstrate an
exclusive nonblocking BSD advisory-lock conflict, then successful reacquire
after the original holder is closed. The held contender's exact identity
and policy must still agree before its descriptor is closed. The three original
held snapshots must also match their pre-lock state. This demonstrates
only same-process distinct-descriptor cooperative lock observation on the
synthetic host. Cross-process or cross-language lease handoff, an app/database
write lease, mandatory exclusion, and safety against a hostile same-user
mutator are not verified. Apple's [flock contract](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man2/flock.2.html)
describes the advisory semantics and duplicated-descriptor limitation.

The owned-repository workflow builds this test-only tool with the existing
reviewed macOS 15 ARM64 / Xcode 16.4 environment, no secrets and read-only
repository permissions. No installer, application, real database, user
profile inspection, system ACL edit, protected xattr, or publication is
part of the experiment. Linux portable blob comparison tests are not
native proof. Even an actual positive explicit ACL observation would be
one new prerequisite under a different, independently reviewed future
policy. It conveys **zero authority** to acquire the existing no-ACL
lease, bootstrap, install, update, or release; all such gates are unchanged.
